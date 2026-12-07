package wasmApp

// ============================================================
// plugin-sqlmap 关键行为护栏（用**真实插件产物**跑端到端，不读源码做静态断言）
//
// 覆盖三件曾经静默失效、用户侧完全看不出来的事（每一条都对应一次真机报障）：
//   ① 任务「安全测试代理」→ sqlmap options.proxy（2026-10-15 用户要求：
//      "如果用户设置了安全测试代理设置 那么也需要通过sqlmapapi的接口添加代理支持"）；
//   ② 目标 URL 组装：节点下发的 `flow.domain` **自带协议头**，不能再无条件加 `http://`
//      （现场拼出 `http://http://10.10.10.192:811/…`，主机名变成 "http" ⇒ sqlmap 连不上、
//       一个注入都测不出来，而插件侧毫无异常）；
//   ③ 状态**按任务隔离** + 收口只清本任务：此前是节点级单份状态，别的任务（或同一任务
//      上一次重跑）收口时的 clearState() 会把**正在跑的任务**清成 `{}` ⇒ 之后每个包都读到
//      全零状态（host=""/port=0）⇒ 提交打到 `http://:0/task/new` 必失败 ⇒ sqlmapapi 一个
//      任务都没收到（sqlmap.log 只有启动几行）、burp 无流量、漏洞全漏，而 drain 空转到 30 分钟。
//
// 做法：起一个**假 sqlmapapi**（httptest，记录 /scan/<id>/start 的请求体），把插件状态文件
// 预置成指向该 stub，再走真实宿主路径（TaskPacketHook / invoke(HookTaskEnd) for 收口）断言。
//
// 为什么预置状态：跨钩子状态外化在沙箱 `data/sqlmap-state-<taskId>.json`（wasm 无状态），而
// 应用_OnTaskStart 需要拉起真实 sqlmapapi（依赖外部工具授权 + python 环境）——测试里不具备，
// 因此直接把"任务启动后应有的状态"写进去，只测被测的那几段。
//
// 依赖控制器侧的插件产物（仓库内权威副本；缺失则跳过，不做假通过）。
// ============================================================

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// sqlmapWasmPath 控制器侧 plugin-sqlmap 的 scan 产物（仓库内权威副本）
func sqlmapWasmPath() string {
	return filepath.Join("..", "..", "..", "TestSecController", "CtlConfig", "plugins",
		"plugin-sqlmap", "Plugin", "scan", "plugin-sqlmap", "build", "plugin-sqlmap.wasm")
}

// sqlmapStub 假 sqlmapapi：**按自带 sqlmap 的路由表严格校验 HTTP 方法**，并记录 /scan/<id>/start 的请求体。
//
// 为什么必须严格校验方法：真机就栽在这里 —— 自带 sqlmap 的 `/task/new` 是 `@get`
// （tools/sqlmap/lib/utils/api.py:375），插件却用 POST ⇒ bottle 返回 **405**
// ⇒ 每个包都提交失败、全进待提交队列、sqlmapapi 一个任务都收不到（sqlmap.log 只有启动几行、
// burp 无流量、界面「待提交 N / 检测中 0」）。若假服务端"什么方法都收"，这条缺陷就永远测不出来。
type sqlmapStub struct {
	srv         *httptest.Server
	mu          sync.Mutex
	startBodies []string
	calls       []string // "METHOD path"，供失败时打印调用序列
	host        string
	port        int
	// statusBody / dataBody / logBody：/scan/<id>/status、/scan/<id>/data、/scan/<id>/log 的应答体，
	// 可在测试里覆盖。
	//
	// 默认值按**自带 sqlmap 的真实语义**给：status 只有 running/terminated/not running
	// （tools/sqlmap/lib/utils/api.py:557-577），成功与否看 `returncode`（0=成功）。
	// 旧插件只认 "succeeded"/"failed" ⇒ 每个包都被判"仍在跑"、从不收割
	// （见 sqlmapHarvestWiring_test.go 的护栏）。
	statusBody string
	dataBody   string
	logBody    string
}

// sqlmapAllowedMethod 返回该路径在自带 sqlmap 里允许的方法（空 = 未定义该端点）。
// 取值来源：tools/sqlmap/lib/utils/api.py 的 @get/@post 声明。
func sqlmapAllowedMethod(path string) string {
	switch {
	case strings.HasSuffix(path, "/task/new"):
		return "GET"
	case strings.HasSuffix(path, "/delete"):
		return "GET"
	case strings.HasSuffix(path, "/start"):
		return "POST"
	case strings.HasSuffix(path, "/status"), strings.HasSuffix(path, "/data"),
		strings.HasSuffix(path, "/kill"), strings.HasSuffix(path, "/stop"):
		return "GET"
	case strings.HasSuffix(path, "/list"), strings.HasSuffix(path, "/flush"),
		strings.HasSuffix(path, "/log"), strings.HasSuffix(path, "/version"):
		return "GET"
	case strings.HasSuffix(path, "/get"), strings.HasSuffix(path, "/set"):
		return "POST"
	}
	return ""
}

func newSqlmapStub(t *testing.T) *sqlmapStub {
	t.Helper()
	s := &sqlmapStub{}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.calls = append(s.calls, r.Method+" "+r.URL.Path)
		s.mu.Unlock()

		// 与 bottle 同款：端点存在但方法不对 → 405（这正是真机那个 405 的来源）
		want := sqlmapAllowedMethod(r.URL.Path)
		if want != "" && r.Method != want {
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"error":["Method not allowed (want ` + want + `)"]}`))
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/start"):
			s.mu.Lock()
			s.startBodies = append(s.startBodies, string(body))
			s.mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true}`))
		case strings.HasSuffix(r.URL.Path, "/new"):
			s.mu.Lock()
			n := len(s.startBodies) + 1
			s.mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true,"taskid":"stub-` + strconv.Itoa(n) + `"}`))
		case strings.HasSuffix(r.URL.Path, "/status"):
			s.mu.Lock()
			body := s.statusBody
			s.mu.Unlock()
			_, _ = w.Write([]byte(body))
		case strings.HasSuffix(r.URL.Path, "/data"):
			s.mu.Lock()
			body := s.dataBody
			s.mu.Unlock()
			_, _ = w.Write([]byte(body))
		case strings.HasSuffix(r.URL.Path, "/log"):
			s.mu.Lock()
			body := s.logBody
			s.mu.Unlock()
			_, _ = w.Write([]byte(body))
		default:
			_, _ = w.Write([]byte(`{"success":true}`))
		}
	})
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	u, _ := url.Parse(s.srv.URL)
	s.host, _, _ = net.SplitHostPort(u.Host)
	_, portStr, _ := net.SplitHostPort(u.Host)
	s.port, _ = strconv.Atoi(portStr)
	// 默认应答：引擎已结束且退出码 0（真机 sqlmapapi 的实际取值）
	s.statusBody = `{"success":true,"status":"terminated","returncode":0}`
	s.dataBody = `{"success":true,"data":[],"error":[]}`
	s.logBody = `{"success":true,"log":[]}`
	return s
}

// setResponses 覆盖 /status 与 /data 的应答（测试并发下加锁）
func (s *sqlmapStub) setResponses(statusBody, dataBody string) {
	s.mu.Lock()
	s.statusBody = statusBody
	s.dataBody = dataBody
	s.mu.Unlock()
}

// setLogBody 覆盖 /scan/<id>/log 的应答（兜底解析用例）
func (s *sqlmapStub) setLogBody(logBody string) {
	s.mu.Lock()
	s.logBody = logBody
	s.mu.Unlock()
}

func (s *sqlmapStub) reset() {
	s.mu.Lock()
	s.startBodies = nil
	s.calls = nil
	s.mu.Unlock()
}

func (s *sqlmapStub) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.startBodies) == 0 {
		return ""
	}
	return s.startBodies[len(s.startBodies)-1]
}

// callTrace 已发生的调用序列（失败信息里带上，便于定位"哪一步 405"）
func (s *sqlmapStub) callTrace() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.calls, ", ")
}

// sqlmapPluginDir 把真实产物装进一个临时插件目录，并按需预置任务状态文件
func sqlmapPluginDir(t *testing.T, stub *sqlmapStub, states map[string]map[string]any) string {
	t.Helper()
	wasmPath := sqlmapWasmPath()
	b, err := os.ReadFile(wasmPath)
	if err != nil {
		t.Fatalf("读取插件产物失败（%s）: %v", wasmPath, err)
	}
	root := t.TempDir()
	pdir := filepath.Join(root, "plugin-sqlmap")
	if err := os.MkdirAll(filepath.Join(pdir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, "build", "plugin-sqlmap.wasm"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pdir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	for taskIde, extra := range states {
		st := map[string]any{
			"taskIde": taskIde, "host": stub.host, "port": stub.port, "token": "",
			"level": 1, "risk": 1, "technique": "", "threads": 1, "taskTimeout": 60,
			"maxConcurrent": 8,
			"tasks":         []any{}, "pending": []any{}, "queueCap": 8,
			"submitted": 0, "done": 0, "abandoned": 0, "failed": 0, "findings": 0, "recent": []any{},
		}
		for k, v := range extra {
			st[k] = v
		}
		sb, _ := json.Marshal(st)
		// 状态文件名契约：data/sqlmap-state-<任务号>.json（任务隔离）
		if err := os.WriteFile(filepath.Join(pdir, "data", "sqlmap-state-"+taskIde+".json"), sb, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func requireSqlmapPlugin(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(sqlmapWasmPath()); err != nil {
		t.Skipf("未找到控制器侧插件产物（%s），跳过：本组护栏要跑真实 wasm", sqlmapWasmPath())
	}
}

// ── ① 代理透传 ──────────────────────────────────────────────────────
func TestSqlmapProxyReachesScanOptions(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	submit := func(t *testing.T, proxy string) string {
		t.Helper()
		stub.reset()
		root := sqlmapPluginDir(t, stub, map[string]map[string]any{
			"t-proxy": {"proxy": proxy},
		})
		m := newTestManagerWithRoot(t, root)
		if loaded, skipped := m.LoadAll(); len(loaded) == 0 {
			t.Fatalf("插件未加载（loaded=%v skipped=%v）", loaded, skipped)
		}
		m.TaskPacketHook("t-proxy", "GET", "http://10.10.10.192:811/sqli/Less-11/?id=1",
			"10.10.10.192:811", "Host: t\r\n", "")
		if got := stub.last(); got == "" {
			t.Fatalf("假 sqlmapapi 未收到 /scan/<id>/start —— 数据包根本没提交上去。"+
				"调用序列: %s（注意 sqlmapapi 对方法不对的端点返回 405）", stub.callTrace())
		} else {
			return got
		}
		return ""
	}

	withProxy := submit(t, "http://127.0.0.1:8080")
	if !strings.Contains(withProxy, `"proxy":"http://127.0.0.1:8080"`) {
		t.Errorf("任务配了安全测试代理，但发给 sqlmapapi 的 options 里没有 proxy —— "+
			"sqlmap 不会走代理，burp/代理上看不到任何注入探测流量。实际 options: %s", withProxy)
	}
	withoutProxy := submit(t, "")
	if strings.Contains(withoutProxy, `"proxy"`) {
		t.Errorf("任务未配代理时不应出现 proxy 选项（恒定塞空 proxy 会干扰 sqlmap）。实际 options: %s", withoutProxy)
	}
}

// ── ② URL 组装（域名自带协议头时不得拼出 http://http://…） ──────────────
func TestSqlmapTargetURLIsAbsolute(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	cases := []struct {
		name, rawURL, domain, want string
	}{
		{"域名自带协议头 + 路径（真机现场）", "/search.php?q=1", "http://10.10.10.192:811", "http://10.10.10.192:811/search.php?q=1"},
		{"域名只有主机", "/search.php?q=1", "10.10.10.192:811", "http://10.10.10.192:811/search.php?q=1"},
		{"URL 已是绝对地址", "https://a.example/x?id=1", "http://b.example", "https://a.example/x?id=1"},
		{"畸形双层协议头（容错剥层）", "http://http://10.10.10.192:811/search.php?q=1", "http://10.10.10.192:811", "http://10.10.10.192:811/search.php?q=1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub.reset()
			root := sqlmapPluginDir(t, stub, map[string]map[string]any{"t-url": {}})
			m := newTestManagerWithRoot(t, root)
			if loaded, _ := m.LoadAll(); len(loaded) == 0 {
				t.Fatal("插件未加载")
			}
			m.TaskPacketHook("t-url", "GET", c.rawURL, c.domain, "", "")
			got := stub.last()
			if got == "" {
				t.Fatalf("未收到提交（URL=%q domain=%q）。调用序列: %s", c.rawURL, c.domain, stub.callTrace())
			}
			var opts map[string]any
			_ = json.Unmarshal([]byte(got), &opts)
			if u, _ := opts["url"].(string); u != c.want {
				t.Errorf("发给 sqlmap 的目标 URL 错误：got %q want %q（options=%s）", u, c.want, got)
			}
		})
	}
}

// ── ③ 状态按任务隔离：收口只清本任务，绝不抹掉别的任务 ──────────────────
func TestSqlmapTaskEndClearsOnlyOwnState(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	// 两个任务各有状态；t-mine 收口时 t-other 的状态必须原样保留
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-mine":  {},
		"t-other": {},
	})
	m := newTestManagerWithRoot(t, root)
	if loaded, _ := m.LoadAll(); len(loaded) == 0 {
		t.Fatal("插件未加载")
	}
	p := m.Plugins()[0]

	otherPath := filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-t-other.json")
	otherBefore, err := os.ReadFile(otherPath)
	if err != nil {
		t.Fatalf("预置状态文件读不到（%s）: %v", otherPath, err)
	}

	req, _ := json.Marshal(map[string]any{"taskIde": "t-mine", "cancelled": false, "phase": "close"})
	if _, err := m.invoke(p, HookTaskEnd, req); err != nil {
		t.Fatalf("收口调用失败: %v", err)
	}

	// 本任务状态被清（写成 {}），别的任务状态**逐字节不变**
	mine, _ := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-t-mine.json"))
	if strings.TrimSpace(string(mine)) != "{}" {
		t.Errorf("收口后本任务状态应被清空为 {}，实际: %s", strings.TrimSpace(string(mine)))
	}
	otherAfter, _ := os.ReadFile(otherPath)
	if string(otherAfter) != string(otherBefore) {
		t.Errorf("收口把我**别的任务**的状态文件改动了 —— 这正是" +
			"「提交打到 http://:0/task/new、sqlmapapi 一个任务都收不到」的根因（状态被跨任务清空）")
	}
}

// ── ④ 累计统计：任务收口后不归零、不重复计数 ─────────────────────────────
// 用户报障（2026-10-15）："检测完成之后 GUI 的 sqlmapApi 面板里面的统计数据会变成 0，
// 包含已完成都会变为 0"。原因：计数原本只存在任务级状态里，收口会清掉 ⇒ 下一轮上报全 0。
// 现在累计量落在 data/sqlmap-totals.json（收口不清），本护栏钉住"跨任务累计 + 幂等"。
func TestSqlmapTotalsSurviveTaskEnd(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	readTotals := func(root string) map[string]any {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-totals.json"))
		if err != nil {
			t.Fatalf("累计统计文件不存在（%s）: %v", "data/sqlmap-totals.json", err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("累计统计文件不是合法 JSON: %v（%s）", err, string(b))
		}
		return m
	}
	num := func(m map[string]any, k string) float64 {
		if v, ok := m[k].(float64); ok {
			return v
		}
		return 0
	}

	// 任务 A：提交 3 / 完成 2 / 发现 1
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-a": {"submitted": 3, "done": 2, "findings": 1},
	})
	m := newTestManagerWithRoot(t, root)
	if loaded, _ := m.LoadAll(); len(loaded) == 0 {
		t.Fatal("插件未加载")
	}
	p := m.Plugins()[0]
	closeReq, _ := json.Marshal(map[string]any{"taskIde": "t-a", "cancelled": false, "phase": "close"})
	if _, err := m.invoke(p, HookTaskEnd, closeReq); err != nil {
		t.Fatalf("任务 A 收口失败: %v", err)
	}

	tot := readTotals(root)
	if num(tot, "submitted") != 3 || num(tot, "done") != 2 || num(tot, "findings") != 1 || num(tot, "tasks") != 1 {
		t.Errorf("任务 A 收口后累计统计不对（应 submitted=3 done=2 findings=1 tasks=1）: %v", tot)
	}
	// 任务状态被清（任务隔离），但**累计统计必须留下** —— 面板"已完成"不该归零
	mine, _ := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-t-a.json"))
	if strings.TrimSpace(string(mine)) != "{}" {
		t.Errorf("收口后任务状态应清空为 {}，实际: %s", strings.TrimSpace(string(mine)))
	}
	// 幂等：再收口一次不得重复计数（状态已清 → loadState 为 nil → 提前返回）
	if _, err := m.invoke(p, HookTaskEnd, closeReq); err != nil {
		t.Fatalf("重复收口失败: %v", err)
	}
	if again := readTotals(root); num(again, "submitted") != 3 || num(again, "tasks") != 1 {
		t.Errorf("重复收口被重复计数（应仍为 submitted=3 tasks=1）: %v", again)
	}

	// 任务 B：累计应在 A 的基础上叠加（跨任务累计，不是各自归零）
	rootB := sqlmapPluginDir(t, stub, map[string]map[string]any{"t-b": {"submitted": 2}})
	// 把 A 的 totals 拷到 B 的场景目录，模拟"同一节点上的后续任务"
	bA, _ := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-totals.json"))
	if err := os.WriteFile(filepath.Join(rootB, "plugin-sqlmap", "data", "sqlmap-totals.json"), bA, 0o644); err != nil {
		t.Fatal(err)
	}
	mB := newTestManagerWithRoot(t, rootB)
	if loaded, _ := mB.LoadAll(); len(loaded) == 0 {
		t.Fatal("插件未加载（B）")
	}
	closeB, _ := json.Marshal(map[string]any{"taskIde": "t-b", "cancelled": false, "phase": "close"})
	if _, err := mB.invoke(mB.Plugins()[0], HookTaskEnd, closeB); err != nil {
		t.Fatalf("任务 B 收口失败: %v", err)
	}
	totB := readTotals(rootB)
	if num(totB, "submitted") != 5 || num(totB, "tasks") != 2 {
		t.Errorf("累计统计未跨任务叠加（应 submitted=5 tasks=2）: %v", totB)
	}
}

// ── ④ 静态资源过滤（2026-10-20 用户报障）────────────────────────────────
//
// 用户报障："sqlmapApi 扫描出来静态资源存在注入"，要求 js/css/png/jpeg/jpg/xlsx/xls/
// docx/doc/zip/html/rar/webp 等资源文件在**转发给 sqlmap 之前**就过滤掉。
// 这些 URL 不存在 SQL 注入点，提交只会白烧请求、拖慢扫描并产生误报。
//
// 护栏跑**真实插件产物**：静态资源一个 /scan/<id>/start 都不许发；非资源接口必须照常提交。
func TestSqlmapSkipsStaticResources(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{"t-static": {}})
	m := newTestManagerWithRoot(t, root)
	if loaded, skipped := m.LoadAll(); len(loaded) == 0 {
		t.Fatalf("插件未加载（loaded=%v skipped=%v）", loaded, skipped)
	}

	static := []string{
		"/static/app.js", "/static/app.js?v=2.0.1", "/static/site.css",
		"/img/logo.png", "/img/photo.JPEG", "/img/photo.jpg", "/img/bg.webp",
		"/download/report.xlsx", "/download/old.xls", "/doc/manual.docx", "/doc/manual.doc",
		"/download/pack.zip", "/download/pack.rar", "/index.html", "/index.html?ref=home",
		"/static/app.js;jsessionid=ABC123", "/fonts/icon.woff2", "/media/demo.mp4",
	}
	for _, p := range static {
		stub.reset()
		m.TaskPacketHook("t-static", "GET", "http://10.10.10.192:811"+p, "10.10.10.192:811", "", "")
		if got := stub.last(); got != "" {
			t.Fatalf("静态资源 %s 不应提交给 sqlmap，实际 options=%s（调用序列: %s）", p, got, stub.callTrace())
		}
		if len(stub.calls) != 0 {
			t.Fatalf("静态资源 %s 不应产生任何 sqlmapapi 调用，实际: %s", p, stub.callTrace())
		}
	}

	// 状态里要能看到跳过数（面板可观测，且不是静默丢包）
	raw, err := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-t-static.json"))
	if err != nil {
		t.Fatalf("读取任务状态失败: %v", err)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("任务状态不是合法 JSON: %v", err)
	}
	if n, _ := st["skippedStatic"].(float64); int(n) != len(static) {
		t.Errorf("skippedStatic 应为 %d，实际 %v（状态: %s）", len(static), st["skippedStatic"], string(raw))
	}

	// 对照组：动态接口（含查询参数）不得被误杀
	dynamic := []string{
		"/api/user?id=1",
		"/search.php?q=1",
		"/index.jsp?id=2",
		"/app.do?action=list",
	}
	for _, p := range dynamic {
		stub.reset()
		m.TaskPacketHook("t-static", "GET", "http://10.10.10.192:811"+p, "10.10.10.192:811", "", "")
		if got := stub.last(); got == "" {
			t.Fatalf("动态接口 %s 被误当成静态资源、没有提交给 sqlmap（调用序列: %s）", p, stub.callTrace())
		}
	}
}

// ── ⑤ 自适应并发同步（2026-10-20 用户要求）──────────────────────────────
//
// 节点任务健康监测器降并发/挂起时，sqlmap 插件必须同步：
//   - 降并发：MaxConcurrent 调到不高于节点给的值（且不超过插件自身配置）；
//   - 暂停/挂起：MaxConcurrent=0，新包只进待提交队列；
//   - 恢复：回到节点给的并发（仍不超过插件配置）。
func TestSqlmapTaskThrottleHook(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{"t-throttle": {"baseMaxConcurrent": 8}})
	m := newTestManagerWithRoot(t, root)
	if loaded, skipped := m.LoadAll(); len(loaded) == 0 {
		t.Fatalf("插件未加载（loaded=%v skipped=%v）", loaded, skipped)
	}
	statePath := filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-t-throttle.json")
	readState := func(t *testing.T) map[string]any {
		t.Helper()
		raw, err := os.ReadFile(statePath)
		if err != nil {
			t.Fatalf("读取插件状态失败: %v", err)
		}
		var st map[string]any
		if err := json.Unmarshal(raw, &st); err != nil {
			t.Fatalf("插件状态不是合法 JSON: %v", err)
		}
		return st
	}

	// ① 降并发 + 60 秒冷却：暂停提交（MaxConcurrent=0）
	m.TaskThrottleHook("t-throttle", 3, true, false, "连续请求失败")
	st := readState(t)
	if got := int(st["maxConcurrent"].(float64)); got != 0 {
		t.Fatalf("冷却期 maxConcurrent 应为 0（暂停提交），实际 %d（状态: %v）", got, st)
	}
	if paused, _ := st["throttlePaused"].(bool); !paused {
		t.Fatalf("冷却期 throttlePaused 应为 true（状态: %v）", st)
	}

	// ② 暂停期间新包只进待提交队列，不发 /scan/<id>/start
	stub.reset()
	m.TaskPacketHook("t-throttle", "GET", "http://10.10.10.192:811/login.php?id=1", "10.10.10.192:811", "", "")
	if got := stub.last(); got != "" {
		t.Fatalf("冷却期不应提交给 sqlmap，实际 options=%s", got)
	}
	st = readState(t)
	if pending, _ := st["pending"].([]any); len(pending) == 0 {
		t.Fatalf("冷却期的包必须进待提交队列（不丢包），状态: %v", st)
	}

	// ③ 冷却结束：恢复到节点给定的并发（3），随后补提交队列
	m.TaskThrottleHook("t-throttle", 3, false, false, "冷却结束")
	st = readState(t)
	if got := int(st["maxConcurrent"].(float64)); got != 3 {
		t.Fatalf("恢复后 maxConcurrent 应为 3，实际 %d（状态: %v）", got, st)
	}
	if paused, _ := st["throttlePaused"].(bool); paused {
		t.Fatalf("恢复后 throttlePaused 应为 false（状态: %v）", st)
	}
	m.TaskPacketHook("t-throttle", "GET", "http://10.10.10.192:811/login.php?id=2", "10.10.10.192:811", "", "")
	if got := stub.last(); got == "" {
		t.Fatalf("恢复后应重新提交给 sqlmap（调用序列: %s）", stub.callTrace())
	}

	// ④ 挂起：并发置 0；即使节点给的并发是 0 也不能误判为"无限制"
	m.TaskThrottleHook("t-throttle", 0, true, true, "任务挂起")
	st = readState(t)
	if got := int(st["maxConcurrent"].(float64)); got != 0 {
		t.Fatalf("挂起时 maxConcurrent 应为 0，实际 %d", got)
	}
	stub.reset()
	m.TaskPacketHook("t-throttle", "GET", "http://10.10.10.192:811/login.php?id=3", "10.10.10.192:811", "", "")
	if got := stub.last(); got != "" {
		t.Fatalf("挂起时不应提交给 sqlmap，实际 options=%s", got)
	}

	// ⑤ 节点给的并发大于插件配置时，不得超过插件自身 MaxConcurrent（防止放大）
	m.TaskThrottleHook("t-throttle", 999, false, false, "恢复")
	st = readState(t)
	base := int(st["baseMaxConcurrent"].(float64))
	if got := int(st["maxConcurrent"].(float64)); got != base {
		t.Fatalf("恢复并发不得超过插件配置 %d，实际 %d", base, got)
	}
}
