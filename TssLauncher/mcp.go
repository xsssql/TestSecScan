// mcp.go —— MCP 服务（stdio）：外部 AI 工具（Claude Code / Cursor / ZCode 等）操控启动器的桥。
//
// 形态是「无状态桥」：`TssLauncherConsole.exe mcp [--port 18799]` 由 MCP 客户端拉起，
// 通过 stdin/stdout 的逐行 JSON-RPC 2.0 与客户端通信，把工具调用转成启动器
// HTTP 控制面（127.0.0.1:port/api/*）的请求。不在启动器进程里再开监听端口——
// 启动器本身已在跑一个 HTTP 服务，MCP 只需要另一个入口，不需要第二套实现。
//
// 所以使用前提：TssLauncher.exe 必须已经在运行（桥启动时不做任何检查，连接失败时
// 每个工具都会返回"请先启动 TssLauncher.exe"的明确提示）。
//
// 协议实现范围（MCP 规范的子集，够用即可）：
//   - initialize / notifications/initialized / ping
//   - tools/list / tools/call
//
// 不支持 resources / prompts / 服务端主动通知（客户端按规范忽略未支持的能力即可）。
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	mcpServerName    = "tss-launcher"
	mcpServerVersion = "1.0.0"
	mcpProtoVersion  = "2025-06-18"
	mcpMaxMessage    = 16 << 20 // 单条 JSON-RPC 消息上限

	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
	rpcInternalError  = -32603
)

// mcpInstructions：写在 initialize 返回里，客户端会把它当作工具使用说明。
const mcpInstructions = "这是 TSS 开发启动器（TssLauncher）的 MCP 桥。所有工具都转发给本机已在运行的 " +
	"TssLauncher.exe（http://127.0.0.1:%d）。典型用法：launcher_info 确认连通 → status 看各运行配置状态 → " +
	"start/stop/restart/start_all/stop_all 控制 → log_tail 增量读运行日志（带 after_seq 长轮询，可 follow）→ " +
	"terminal_run 在某配置的内嵌终端里执行命令并拿到输出 → config_upsert/config_remove/config_save 增删改运行配置。" +
	"所有 id 都是运行配置的 id（见 config_get）。"

// ============================================================ 工具定义

type mcpProperty struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
}

type mcpTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

func newSchema(props map[string]mcpProperty, required ...string) map[string]interface{} {
	if props == nil {
		props = map[string]mcpProperty{}
	}
	pm := make(map[string]interface{}, len(props))
	for k, v := range props {
		pm[k] = v
	}
	schema := map[string]interface{}{"type": "object", "properties": pm}
	if len(required) > 0 {
		schema["required"] = required
	}
	schema["additionalProperties"] = false
	return schema
}

// ============================================================ 入口

// runMCP 运行 stdio MCP 服务直到 stdin 关闭；返回进程退出码。
// Key 优先级：--key 参数 > 环境变量 TSSLAUNCHER_API_KEY > 无（启动器设了 Key 时会被 401）。
func runMCP(port int, key string) int {
	log.SetFlags(log.Ltime | log.Lshortfile)
	log.SetOutput(os.Stderr) // stdout 是协议通道，任何日志都不能走 stdout
	if key == "" {
		key = os.Getenv(mcpKeyEnv)
	}
	srv := &mcpServer{cli: newLauncherClient(port, key), port: port}
	mcpClient = srv.cli // 工具实现（mcp_tools.go）通过它访问启动器
	srv.serve(os.Stdin, os.Stdout)
	return 0
}

// mcpKeyEnv：MCP 客户端配置里用 env 传 Key 时用的变量名（mcp-config 的输出与这里镜像）。
const mcpKeyEnv = "TSSLAUNCHER_API_KEY"

// printMCPConfig 打印可直接粘贴进 MCP 客户端配置的 JSON（命令用本 exe 的绝对路径）。
// 端口与 Key 取自启动器当前设置；Key 放在 env 里而不是命令行参数（命令行在进程列表里可见）。
func printMCPConfig(port int, key string) {
	exe, err := os.Executable()
	if err != nil {
		exe = "TssLauncherConsole.exe"
	}
	args := []string{"mcp"}
	if port != defaultPort {
		args = append(args, "--port", fmt.Sprint(port))
	}
	if key == "" {
		if s, err := newPlainClient(port).getSettings(); err == nil {
			if s.Mcp.ApiKey != "" {
				key = s.Mcp.ApiKey
			}
			if !s.Mcp.Enabled {
				fmt.Fprintln(os.Stderr, "提示：启动器的 MCP 服务当前未启用（设置 → MCP 服务），接入后调用会返回 403")
			}
		}
	}
	entry := map[string]interface{}{"command": exe, "args": args}
	if key != "" {
		entry["env"] = map[string]string{mcpKeyEnv: key}
	}
	cfg := map[string]interface{}{"mcpServers": map[string]interface{}{
		"tss-launcher":      entry,                          // stdio 桥
		"tss-launcher-http": mcpHTTPClientConfig(port, key), // HTTP 直连（与界面「用法」镜像）
	}}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(cfg)
}

// mcpHTTPClientConfig 生成 type:"http" 的客户端配置项（地址、请求头）。Key 走标准的
// Authorization: Bearer；没设 Key 时不带 headers。
func mcpHTTPClientConfig(port int, key string) map[string]interface{} {
	entry := map[string]interface{}{
		"type": "http",
		"url":  fmt.Sprintf("http://127.0.0.1:%d%s", port, mcpHTTPPath),
	}
	if key != "" {
		entry["headers"] = map[string]string{"Authorization": "Bearer " + key}
	}
	return entry
}

// getSettings 读取启动器设置。只给 mcp-config 用：那里用的是不带桥标记的客户端，不会被闸门拦。
func (c *launcherClient) getSettings() (Settings, error) {
	var s Settings
	err := c.get("/api/settings", &s)
	return s, err
}

// ============================================================ 服务循环

type mcpServer struct {
	cli  *launcherClient
	port int

	outMu sync.Mutex // stdout 只能整行串行写
	wg    sync.WaitGroup
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// handleOne 处理一条带 id 的请求并生成响应（通知不要调用）。stdio 桥与 HTTP 端点共用。
func (s *mcpServer) handleOne(req jsonRPCRequest) *jsonRPCResponse {
	result, err := s.handle(req.Method, req.Params)
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}
	if err != nil {
		resp.Error = err
		log.Printf("mcp %s 失败: %s", req.Method, err.Message)
	}
	resp.Result = result
	return &resp
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *mcpServer) serve(in io.Reader, out io.Writer) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), mcpMaxMessage)
	enc := json.NewEncoder(out)
	write := func(v interface{}) {
		s.outMu.Lock()
		defer s.outMu.Unlock()
		_ = enc.Encode(v) // Encoder.Encode 自带换行
	}

	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req jsonRPCRequest
		if err := json.Unmarshal(line, &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
			write(jsonRPCResponse{JSONRPC: "2.0", ID: req.ID,
				Error: &rpcError{rpcParseError, "无法解析的 JSON-RPC 消息（需逐行 JSON，jsonrpc 必须为 2.0）"}})
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			s.handleNotification(req.Method) // 通知无 id、不回包
			continue
		}
		// 每个请求一个 goroutine：长耗时的 tools/call（terminal_run / log_tail follow）不能堵住 ping
		s.wg.Add(1)
		go func(req jsonRPCRequest) {
			defer s.wg.Done()
			write(s.handleOne(req)) // 与 HTTP 端点（mcphttp.go）共用同一条处理路径
		}(req)
	}
	// stdin 关闭 = 客户端走了：等在途请求收尾（最多 5 秒），别把半截响应写进已关闭的管道
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

func (s *mcpServer) handleNotification(method string) {}

// handle 处理一个请求；返回 *rpcError 表示协议级错误。
func (s *mcpServer) handle(method string, params json.RawMessage) (interface{}, *rpcError) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		proto := mcpProtoVersion
		if p.ProtocolVersion != "" {
			proto = p.ProtocolVersion // 回显客户端版本：本实现只用到各版本一致的稳定子集
		}
		return map[string]interface{}{
			"protocolVersion": proto,
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{"listChanged": false}},
			"serverInfo":      map[string]interface{}{"name": mcpServerName, "version": mcpServerVersion},
			"instructions":    fmt.Sprintf(mcpInstructions, s.port),
		}, nil
	case "ping":
		return map[string]interface{}{}, nil
	case "tools/list":
		return map[string]interface{}{"tools": mcpTools}, nil
	case "tools/call":
		var p struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
			return nil, &rpcError{rpcInvalidParams, "tools/call 缺少 name"}
		}
		tool := lookupMCPTool(p.Name)
		if tool == nil {
			return nil, &rpcError{rpcInvalidParams, "未知工具: " + p.Name}
		}
		text, callErr := tool.Fn(p.Arguments)
		if callErr != nil {
			// 业务失败（启动器没开 / 配置不存在…）走 isError，不是协议错误；原因必须回给客户端
			log.Printf("mcp tools/call %s 失败: %v", p.Name, callErr)
			msg := callErr.Error()
			if text != "" {
				msg = text + "\n" + msg
			}
			return map[string]interface{}{
				"content": []map[string]string{{"type": "text", "text": msg}},
				"isError": true,
			}, nil
		}
		return map[string]interface{}{
			"content": []map[string]string{{"type": "text", "text": text}},
		}, nil
	}
	return nil, &rpcError{rpcMethodNotFound, "未实现的方法: " + method}
}

// ============================================================ 启动器 REST 客户端

type launcherClient struct {
	base string
	hc   *http.Client
	key  string // MCP API Key（启动器设置里为空 = 不校验）
	mcp  bool   // true = 以 MCP 桥身份发请求：带 X-Tss-Client: mcp，受闸门约束

	// loop 非 nil 时不发网络请求，直接交给启动器自己的路由链（HTTP 端点在进程内调用 /api/*）
	loop func(req *http.Request) (int, string)
}

func newLauncherClient(port int, key string) *launcherClient {
	return &launcherClient{
		base: fmt.Sprintf("http://127.0.0.1:%d", port),
		hc:   &http.Client{Timeout: 150 * time.Second}, // 终端代执行最长 120 秒
		key:  key,
		mcp:  true,
	}
}

// newPlainClient 不带 MCP 标记的客户端，只给 `mcp-config` 读设置用（闸门不允许 MCP 身份读 /api/settings）。
func newPlainClient(port int) *launcherClient {
	return &launcherClient{base: fmt.Sprintf("http://127.0.0.1:%d", port), hc: &http.Client{Timeout: 10 * time.Second}}
}

// do 发请求并把 JSON 响应解到 out（可为 nil）；启动器没开时给出明确提示。
func (c *launcherClient) do(method, path string, body interface{}, out interface{}) error {
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.mcp {
		req.Header.Set(mcpClientHeader, mcpClientID) // 与 mcpgate.go 镜像
		if c.key != "" {
			req.Header.Set("Authorization", "Bearer "+c.key)
		}
	}
	if c.loop != nil {
		code, text := c.loop(req)
		if code != http.StatusOK {
			return fmt.Errorf("启动器返回 %d: %s", code, strings.TrimSpace(text))
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal([]byte(text), out)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接启动器 %s（请先启动 TssLauncher.exe；端口不同请用 mcp --port 指定）: %v", c.base, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode != http.StatusOK {
		// 401 / 403 是闸门给的，正文已是完整的中文说明，不再套「启动器返回 N」
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%s", strings.TrimSpace(string(data)))
		}
		return fmt.Errorf("启动器返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (c *launcherClient) get(path string, out interface{}) error {
	return c.do(http.MethodGet, path, nil, out)
}

func (c *launcherClient) post(path string, body, out interface{}) error {
	return c.do(http.MethodPost, path, body, out)
}
