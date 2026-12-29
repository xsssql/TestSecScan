// webapi.go —— HTTP REST 控制面 + WebSocket 数据面（日志流 / 终端双向流）。
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type WebApp struct {
	pm         *ProcManager
	tm         *TerminalManager
	buildStamp string
	port       int          // 本次运行实际监听的端口（设置页 / 闸门 / build-info 用）
	handler    http.Handler // 完整路由链（含中间件）；/mcp 在进程内复用它调用 /api/*
}

func NewWebApp(pm *ProcManager, tm *TerminalManager, stamp string, port int) *WebApp {
	return &WebApp{pm: pm, tm: tm, buildStamp: stamp, port: port, handler: http.NotFoundHandler()}
}

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true }, // 本机工具，放开同源限制
}

// ---- 路由 ----

func (a *WebApp) routes(dist embed.FS) http.Handler {
	sub, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		logFatal("内嵌资源错误: %v", err)
	}
	fileServer := http.FileServer(http.FS(sub))

	mux := http.NewServeMux()
	mux.Handle("/", fileServer) // 静态资源（Vue3 构建产物，"/" 自动 serve index.html）

	mux.HandleFunc("/api/config", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return a.pm.Config(), nil
	}, http.MethodGet))
	// 目录浏览器（编辑弹窗"项目目录"用）：只列子目录，不暴露文件；path 为空 ⇒ 列盘符
	mux.HandleFunc("/api/fs/dirs", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return listDirs(r.URL.Query().Get("path"), a.pm.ExeDir())
	}, http.MethodGet))
	// 文件浏览器（"运行种类=文件"选 .go 文件用）：目录 + 指定扩展名的文件
	mux.HandleFunc("/api/fs/entries", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return listEntries(r.URL.Query().Get("path"), a.pm.ExeDir(), r.URL.Query().Get("ext"))
	}, http.MethodGet))
	mux.HandleFunc("/api/config-path", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return map[string]string{"path": a.pm.CfgPath()}, nil
	}, http.MethodGet))
	mux.HandleFunc("/api/build-info", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return map[string]interface{}{"build": a.buildStamp, "port": a.port}, nil
	}, http.MethodGet))
	// 设置（端口 / MCP 服务）。只有浏览器界面能读写：带 MCP 标记的请求被 mcpGate 拦在 403。
	// 同一路径只能向 ServeMux 注册一次（重复注册会 panic），所以 GET / POST 在这里按方法分发。
	settingsHandler := a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return a.pm.GetSettings(a.port), nil
	}, http.MethodGet)
	settingsSave := a.jsonHandler(func(r *http.Request) (interface{}, error) {
		var body struct {
			Port int       `json:"port"`
			Mcp  McpConfig `json:"mcp"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil, err
		}
		if err := a.pm.SetSettings(body.Port, body.Mcp); err != nil {
			return nil, err
		}
		return a.pm.GetSettings(a.port), nil
	}, http.MethodPost)
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			settingsSave(w, r)
			return
		}
		settingsHandler(w, r)
	})
	mux.HandleFunc("/api/save", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		var body struct {
			Components []*Component `json:"components"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil, err
		}
		if len(body.Components) == 0 {
			return nil, errors.New("组件列表不能为空")
		}
		// 只替换运行配置列表；端口 / MCP 设置保持原值（它们有专门的 /api/settings）
		s := a.pm.GetSettings(a.port)
		if err := a.pm.SaveCfg(&Config{Port: s.Port, Components: body.Components, Mcp: &s.Mcp}); err != nil {
			return nil, err
		}
		return map[string]string{"message": "配置已保存"}, nil
	}, http.MethodPost))
	mux.HandleFunc("/api/status", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		type row struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			ProcState
		}
		st := a.pm.States()
		rows := make([]row, 0, len(a.pm.Comps()))
		for _, c := range a.pm.Comps() {
			s := st[c.ID]
			if s.Status == "" {
				s.Status = "stopped"
			}
			rows = append(rows, row{ID: c.ID, Name: c.Name, ProcState: s})
		}
		return rows, nil
	}, http.MethodGet))
	// 日志积压 / 增量拉取：after=上次拿到的最大 seq（只返回更大的行）；
	// waitMs=没有新行时最多挂起等待的毫秒数（长轮询，0=立即返回）。MCP 的 log_tail 走这里。
	mux.HandleFunc("/api/logbacklog", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		id := r.URL.Query().Get("id")
		hub := a.pm.Hub(id)
		if hub == nil {
			return []LogLine{}, nil
		}
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		if after < 0 {
			after = 0
		}
		waitMs, _ := strconv.Atoi(r.URL.Query().Get("waitMs"))
		if waitMs < 0 {
			waitMs = 0
		}
		if waitMs > 30000 {
			waitMs = 30000
		}
		lines := hub.BacklogAfter(after)
		deadline := time.Now().Add(time.Duration(waitMs) * time.Millisecond)
		for len(lines) == 0 && time.Now().Before(deadline) {
			select {
			case <-r.Context().Done():
				return []LogLine{}, nil
			case <-time.After(100 * time.Millisecond):
			}
			lines = hub.BacklogAfter(after)
		}
		return lines, nil
	}, http.MethodGet))
	mux.HandleFunc("/api/start", a.idAction(func(id string) (string, error) { return a.pm.Start(id) }))
	mux.HandleFunc("/api/stop", a.idAction(func(id string) (string, error) { return a.pm.Stop(id) }))
	mux.HandleFunc("/api/restart", a.idAction(func(id string) (string, error) { return a.pm.Restart(id) }))
	mux.HandleFunc("/api/startall", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return map[string]string{"message": a.pm.StartAll()}, nil
	}, http.MethodPost))
	mux.HandleFunc("/api/stopall", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return map[string]string{"message": a.pm.StopAll()}, nil
	}, http.MethodPost))
	mux.HandleFunc("/api/openterminal", a.idAction(func(id string) (string, error) {
		return a.openExternalTerminal(id)
	}))

	// 终端会话
	mux.HandleFunc("/api/term/ensure", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		id, err := idFromBody(r)
		if err != nil {
			return nil, err
		}
		comp := a.pm.Comp(id)
		if comp == nil {
			return nil, fmt.Errorf("配置 %q 不存在", id)
		}
		if err := a.tm.Ensure(id, comp.Name, comp.WorkDir, comp.Env, comp.Shell); err != nil {
			return nil, err
		}
		return map[string]string{"backlog": a.tm.Backlog(id)}, nil
	}, http.MethodPost))
	// 原始击键写入（equivalent xterm onData：data 可含 \r 回车、\u0003 Ctrl+C）
	mux.HandleFunc("/api/term/write", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		var body struct {
			ID   string `json:"id"`
			Data string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return nil, err
		}
		if err := a.tm.Write(body.ID, body.Data); err != nil {
			return nil, err
		}
		return map[string]string{"message": "已写入"}, nil
	}, http.MethodPost))
	mux.HandleFunc("/api/term/resize", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		return map[string]string{"message": "ok"}, nil // 管道实现的 shell 不感知尺寸，无需处理
	}, http.MethodPost))
	// 在内嵌终端里执行一条命令并收集输出（MCP terminal_run 用）
	mux.HandleFunc("/api/term/run", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		var req termRunRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		return a.runInTerminal(r.Context(), req)
	}, http.MethodPost))
	mux.HandleFunc("/api/term/stop", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		id, err := idFromBody(r)
		if err != nil {
			return nil, err
		}
		a.tm.Stop(id)
		return map[string]string{"message": "终端已关闭"}, nil
	}, http.MethodPost))

	// WebSocket 数据面
	mux.HandleFunc("/api/ws/log", a.handleLogWS)
	mux.HandleFunc("/api/ws/term", a.handleTermWS)

	mux.HandleFunc("/api/debug", a.jsonHandler(func(r *http.Request) (interface{}, error) {
		var body struct {
			Msg string `json:"msg"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		dbgFile(a.pm.ExeDir(), body.Msg)
		return map[string]string{"message": "ok"}, nil
	}, http.MethodPost))

	a.handler = logRequests(a.gated(mux))
	if mcpClient == nil { // HTTP 端点的工具调用在进程内直达 /api/*（mcphttp.go）
		mcpClient = newLoopbackClient(a)
	}
	return a.handler
}

// gated 给 /api/* 套上 MCP 闸门：被拒时按 jsonHandler 的口径回纯文本错误（桥会把原因原样带给客户端）。
func (a *WebApp) gated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// MCP 的 HTTP 直连：规范入口是 /mcp；客户端把地址写成站点根时 POST 会落到别的路径，
		// 只要正文是 JSON-RPC 就同样交给 MCP 端点（/api/* 除外，那是启动器自己的 REST）
		if r.URL.Path == mcpHTTPPath || (!strings.HasPrefix(r.URL.Path, "/api/") && isJSONRPCPost(r)) {
			a.handleMCPHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if code, reason := a.mcpGate(r); code != 0 {
				http.Error(w, reason, code)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method == http.MethodPost {
			log.Printf("%s %s", r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

// ---- 通用 handler 工具 ----

func (a *WebApp) jsonHandler(h func(r *http.Request) (interface{}, error), method string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		v, err := h(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(v)
	}
}

func (a *WebApp) idAction(fn func(id string) (string, error)) http.HandlerFunc {
	return a.jsonHandler(func(r *http.Request) (interface{}, error) {
		id, err := idFromBody(r)
		if err != nil {
			return nil, err
		}
		msg, err := fn(id)
		if err != nil {
			return nil, err
		}
		return map[string]string{"message": msg}, nil
	}, http.MethodPost)
}

func idFromBody(r *http.Request) (string, error) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return "", err
	}
	if body.ID == "" {
		return "", errors.New("缺少 id")
	}
	return body.ID, nil
}

// ---- WebSocket：运行日志流 ----

func (a *WebApp) handleLogWS(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	hub := a.pm.Hub(id)
	if hub == nil {
		http.Error(w, "配置不存在", http.StatusNotFound)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	sub := hub.Subscribe()
	defer hub.Unsubscribe(sub)

	// 先回放积压，再实时推
	for _, line := range hub.Backlog() {
		if err := conn.WriteJSON(line); err != nil {
			return
		}
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case line, ok := <-sub:
			if !ok {
				return
			}
			if err := conn.WriteJSON(line); err != nil {
				return
			}
		}
	}
}

// ---- WebSocket：终端双向流 ----
// 服务端 → 客户端：ConPTY 输出块（原样 VT 序列）
// 客户端 → 服务端：{"type":"input","data":"..."} 或 {"type":"resize","cols":N,"rows":N}

func (a *WebApp) handleTermWS(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	comp := a.pm.Comp(id)
	if comp == nil {
		http.Error(w, "配置不存在", http.StatusNotFound)
		return
	}
	if err := a.tm.Ensure(id, comp.Name, comp.WorkDir, comp.Env, comp.Shell); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	sub, ok := a.tm.Subscribe(id)
	if !ok {
		return
	}
	defer sub.unsub()

	// 回放积压（与订阅同锁快照：之间不丢块、不重块）
	if sub.backlog != "" {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteMessage(websocket.TextMessage, []byte(sub.backlog)); err != nil {
			return
		}
		_ = conn.SetWriteDeadline(time.Time{})
	}

	done := make(chan struct{})
	// 读：客户端输入/resize
	go func() {
		defer close(done)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg struct {
				Type string `json:"type"`
				Data string `json:"data"`
				Cols int    `json:"cols"`
				Rows int    `json:"rows"`
			}
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			switch msg.Type {
			case "input":
				_ = a.tm.Write(id, msg.Data)
			case "resize":
				_ = a.tm.Resize(id, msg.Cols, msg.Rows)
			}
		}
	}()
	// 写：ConPTY 输出
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-sub.done:
			// shell 退出（用户敲 exit / 进程被杀）：关闭连接；前端自动重连 ⇒ Ensure 新建会话
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			_ = conn.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, "shell exited"))
			return
		case chunk, ok := <-sub.C:
			if !ok {
				// 订阅缓冲溢出（页面被挂起/卡死）：断开让前端重连并重放积压
				_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
				_ = conn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "overflow, replay"))
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, []byte(chunk)); err != nil {
				return
			}
		}
	}
}

// ---- 外部终端（保留：独立窗口） ----

func (a *WebApp) openExternalTerminal(id string) (string, error) {
	comp := a.pm.Comp(id)
	if comp == nil {
		return "", fmt.Errorf("配置 %q 不存在", id)
	}
	workDir := comp.WorkDir
	if strings.TrimSpace(workDir) == "" {
		workDir = a.pm.ExeDir()
	}
	if st, err := os.Stat(workDir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("工作目录不存在: %s", workDir)
	}
	env := mergeEnv(os.Environ(), comp.Env)

	switch strings.ToLower(strings.TrimSpace(comp.Shell)) {
	case "powershell":
		cmd := exec.Command("powershell.exe", "-NoLogo", "-NoExit",
			"-Command", "Set-Location -LiteralPath '"+workDir+"'")
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			return "", err
		}
		return "已打开 PowerShell 窗口: " + workDir, nil
	case "pwsh":
		cmd := exec.Command("pwsh.exe", "-NoLogo", "-NoExit",
			"-Command", "Set-Location -LiteralPath '"+workDir+"'")
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			return "", err
		}
		return "已打开 pwsh 窗口: " + workDir, nil
	default:
		cmd := exec.Command("cmd", "/c", "start", "TSS - "+comp.Name, "/D", workDir, "cmd", "/k")
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			return "", err
		}
		return "已在新窗口打开终端: " + workDir, nil
	}
}

type fsItem struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Drive bool   `json:"drive,omitempty"` // 盘符根级条目
	File  bool   `json:"file,omitempty"`  // 文件模式下的文件条目
}

type fsResult struct {
	Path   string   `json:"path"`
	Parent string   `json:"parent"`
	Dirs   []fsItem `json:"dirs"`
}

// listDirs 列出 path 下的子目录（编辑弹窗"项目目录/工作目录"用：只能选目录，不暴露文件）。
func listDirs(path, fallback string) (interface{}, error) {
	return listImpl(path, fallback, "")
}

// listEntries 列出 path 下的子目录 + 指定扩展名的文件（"运行种类=文件"选 .go 文件用）。
func listEntries(path, fallback, ext string) (interface{}, error) {
	return listImpl(path, fallback, ext)
}

// listImpl 目录浏览。path 为空时返回本机全部盘符（作为可进入的目录项）。
// 相对路径按 exe 目录补全；不存在的路径报错。
func listImpl(path, fallback, ext string) (interface{}, error) {
	if strings.TrimSpace(path) == "" {
		out := fsResult{Dirs: []fsItem{}}
		for c := 'A'; c <= 'Z'; c++ {
			root := string(c) + `:\`
			if st, err := os.Stat(root); err == nil && st.IsDir() {
				out.Dirs = append(out.Dirs, fsItem{Name: root, Path: root, Drive: true})
			}
		}
		return out, nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(fallback, path)
	}
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("目录不存在: %s", path)
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取目录 %s: %v", path, err)
	}
	res := fsResult{Path: path, Dirs: []fsItem{}}
	if parent := filepath.Dir(path); parent != path {
		res.Parent = parent
	}
	for _, e := range ents { // 目录在前
		if e.IsDir() {
			res.Dirs = append(res.Dirs, fsItem{Name: e.Name(), Path: filepath.Join(path, e.Name())})
		}
	}
	if ext != "" {
		for _, e := range ents { // 文件在后，只列指定扩展名
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ext) {
				res.Dirs = append(res.Dirs, fsItem{Name: e.Name(), Path: filepath.Join(path, e.Name()), File: true})
			}
		}
	}
	return res, nil
}

// dbgFile 前端联调埋点落盘。
func dbgFile(exeDir, msg string) {
	f, err := os.OpenFile(filepath.Join(exeDir, "debug.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(time.Now().Format("15:04:05.000") + " " + msg + "\n")
	_ = f.Close()
}
