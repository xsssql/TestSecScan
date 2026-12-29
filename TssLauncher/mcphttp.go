// mcphttp.go —— MCP 的 Streamable HTTP 端点：让客户端用 type: "http" 直接连启动器，
// 不必再经 TssLauncherConsole.exe mcp 这个 stdio 桥。两种接入方式共用 mcp.go 里的
// mcpServer.handle 与同一套工具，行为完全一致。
//
// 规则（与 mcpgate.go、README「MCP」一节镜像）：
//   - 路径：规范入口是 POST /mcp；客户端若把地址写成站点根（http://127.0.0.1:端口），
//     请求会打到 / 或 /api/* 之外的位置——只要 POST 正文是 JSON-RPC（含 "jsonrpc":"2.0"），
//     不看路径一律转到这里处理（见 isJSONRPCPost），这样两种写法都能连上。
//   - 无状态：不签发 Mcp-Session-Id，不区分会话；每个请求独立处理，工具调用之间共享的只有
//     启动器自身的状态（进程、日志、终端会话）。
//   - GET /mcp（服务端主动推送的 SSE 流）不提供，回 405；DELETE /mcp 回 200（无状态，无可终止）。
//   - 批量：正文是数组时逐条处理、按序返回数组；通知（无 id）不产生响应项，整批都是通知则回 202。
//   - 鉴权：与桥同一套「开关 + Key」（WebApp.mcpAuth）；拒绝时回纯文本中文原因。
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
)

const mcpHTTPPath = "/mcp"

// isJSONRPCPost 判断一个 POST 请求是否是发给 MCP 的 JSON-RPC（单条或批量）。
func isJSONRPCPost(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.Contains(ct, "json") && !strings.Contains(ct, "text/plain") {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil || len(strings.TrimSpace(string(body))) == 0 {
		return false
	}
	// 正文已读完，必须放回去给后续 handler
	r.Body.Close()
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	var probe struct {
		JSONRPC string `json:"jsonrpc"`
		Batch   []struct {
			JSONRPC string `json:"jsonrpc"`
		}
	}
	if json.Unmarshal(body, &probe) != nil {
		return false
	}
	if probe.JSONRPC == "2.0" {
		return true
	}
	if len(probe.Batch) == 0 {
		return false
	}
	for _, item := range probe.Batch {
		if item.JSONRPC != "2.0" {
			return false
		}
	}
	return true
}

// handleMCPHTTP 处理一个到达 MCP 端点的请求（/mcp，或被 isJSONRPCPost 识别出来的根路径 POST）。
func (a *WebApp) handleMCPHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.Header().Set("Allow", "POST, DELETE, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		// 规范允许服务端不提供 SSE 通道，客户端收到 405 即只走 POST
		w.Header().Set("Allow", "POST, DELETE, OPTIONS")
		http.Error(w, "本启动器只接受 POST /mcp（Streamable HTTP，无状态），不提供 SSE 推送流", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusOK) // 无状态：没有可终止的会话
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST, DELETE, OPTIONS")
		http.Error(w, "不支持的请求方法", http.StatusMethodNotAllowed)
		return
	}
	if code, reason := a.mcpAuth(r); code != 0 {
		if code == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Bearer realm="tss-launcher"`)
		}
		http.Error(w, reason, code)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, "读取请求正文失败", http.StatusBadRequest)
		return
	}
	srv := &mcpServer{cli: mcpClient, port: a.port}
	responses, noReply, rpcErr := dispatchMCPHTTP(srv, body)
	if rpcErr != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(jsonRPCResponse{JSONRPC: "2.0", Error: rpcErr})
		return
	}
	if noReply {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	// 客户端 Accept 里只有 text/event-stream 时按 SSE 事件回，否则直接回 JSON
	if wantsSSE(r) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for i, item := range responses {
			data, _ := json.Marshal(item)
			_, _ = w.Write([]byte("event: message\r\ndata: "))
			_, _ = w.Write(data)
			_, _ = w.Write([]byte("\r\n\r\n"))
			if f, ok := w.(http.Flusher); ok && i == len(responses)-1 {
				f.Flush()
			}
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if len(responses) == 1 {
		_ = json.NewEncoder(w).Encode(responses[0])
		return
	}
	_ = json.NewEncoder(w).Encode(responses)
}

// wantsSSE 判断客户端是否只接受 SSE 形式的响应。
func wantsSSE(r *http.Request) bool {
	acc := r.Header.Get("Accept")
	return strings.Contains(acc, "text/event-stream") && !strings.Contains(acc, "application/json")
}

// isNotification 判断请求是否是通知（无 id 或 id 为 null）——通知不产生响应。
func isNotification(req jsonRPCRequest) bool {
	return len(req.ID) == 0 || string(req.ID) == "null"
}

// dispatchMCPHTTP 处理一批请求，返回响应列表与「整批没有需要响应的项」标记；正文不是合法 JSON 时回协议错误。
// 与 stdio 桥不同：这里的解析错误也必须回一条响应（HTTP 请求总得有应答），id 取 null。
func dispatchMCPHTTP(srv *mcpServer, body []byte) (responses []*jsonRPCResponse, noReply bool, rpcErr *rpcError) {
	trim := strings.TrimSpace(string(body))
	if strings.HasPrefix(trim, "[") {
		var batch []jsonRPCRequest
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, false, &rpcError{rpcParseError, "JSON 解析失败: " + err.Error()}
		}
		if len(batch) == 0 {
			return nil, false, &rpcError{rpcInvalidRequest, "批量请求不能为空数组"}
		}
		for _, req := range batch {
			if isNotification(req) {
				continue
			}
			if bad := validateRPC(req); bad != nil { // 与 stdio 桥同一套合法性检查：单条坏不影响同批其它请求
				bad.ID = req.ID
				responses = append(responses, bad)
				continue
			}
			responses = append(responses, srv.handleOne(req))
		}
		return responses, len(responses) == 0, nil
	}
	var req jsonRPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, false, &rpcError{rpcParseError, "JSON 解析失败: " + err.Error()}
	}
	if isNotification(req) {
		return nil, true, nil
	}
	if bad := validateRPC(req); bad != nil {
		bad.ID = req.ID
		return []*jsonRPCResponse{bad}, false, nil
	}
	return []*jsonRPCResponse{srv.handleOne(req)}, false, nil
}

// validateRPC 检查一条请求是否是合法的 JSON-RPC 2.0（jsonrpc 必须为 2.0、method 不能为空）；
// 合法返回 nil，否则返回一条 Invalid Request 响应（id 由调用方补）。
func validateRPC(req jsonRPCRequest) *jsonRPCResponse {
	if req.JSONRPC == "2.0" && req.Method != "" {
		return nil
	}
	return &jsonRPCResponse{JSONRPC: "2.0", Error: &rpcError{rpcInvalidRequest, "无法解析的 JSON-RPC 消息（jsonrpc 必须为 2.0 且带 method）"}}
}

// newLoopbackClient 返回一个进程内直连的 REST 客户端：不发网络请求，直接把请求交给
// 启动器自己的路由链。不带 MCP 标记——闸门校验已在 /mcp 入口（mcpAuth）做过一次。
func newLoopbackClient(a *WebApp) *launcherClient {
	return &launcherClient{
		base: "http://127.0.0.1",
		loop: func(req *http.Request) (int, string) {
			rec := httptest.NewRecorder()
			a.handler.ServeHTTP(rec, req)
			return rec.Code, rec.Body.String()
		},
	}
}
