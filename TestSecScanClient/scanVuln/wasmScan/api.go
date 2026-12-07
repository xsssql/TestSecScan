package wasmScan

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/TestSecScanClient/confType"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// ============================================================
// scan 主机模块（env 命名空间）— 提供给 WASM POC 的 API
//
// 每个 WASM POC 通过宿主注入的 env.scan_xxx 函数完成：
//   数据：当前流量包经 stdin(JSON) 传入（每包一次执行，对应 ForTaskStart 去重后的单个包）
//   HTTP：scan_http  发起一次 HTTP 请求（自动 Cookie 会话）
//   日志：scan_log   输出调试日志（GUI 调试面板可见）
//   上报：scan_report 上报漏洞发现（结构化 JSON）
//
// ABI 均为「指针+长度」i32 参数，任意支持 wasm 导入的语言（Go/Rust/C/C++/Zig/C# 等）都可调用。
// 完整文档见 wasmScan/README.md。
// ============================================================

// scanHTTPResponse scan_http 返回的响应 JSON
type scanHTTPResponse struct {
	StatusCode int               `json:"statusCode"`
	Body       string            `json:"body"`
	Headers    map[string]string `json:"headers"`
	Cookies    []string          `json:"cookies"`
	URL        string            `json:"url"`
	TimeMs     int64             `json:"timeMs"`
	Error      string            `json:"error"`
}

// wasmEnv 一次执行的运行时环境（HTTP 客户端 + 会话 Cookie + 结果收集）
type wasmEnv struct {
	mu         sync.Mutex
	client     *http.Client
	httpCount  int64
	logs       []string
	findings   []confType.GoVulnFinding
	setTimeout func(ms int64) // WASM 插件动态设置超时（BatchRunner 提供；单跑可为 nil）
	pluginID   string
	config     map[string]string
}

func newWasmEnv(proxy string, timeout time.Duration, setTimeout func(ms int64)) (*wasmEnv, error) {
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{}
	if strings.TrimSpace(proxy) != "" {
		if proxyURL, err := url.Parse(proxy); err == nil {
			tr.Proxy = http.ProxyURL(proxyURL)
		}
	}
	return &wasmEnv{
		client: &http.Client{
			Transport: tr,
			Timeout:   timeout,
			Jar:       jar,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
		setTimeout: setTimeout,
	}, nil
}

// reset 每个流量包执行前重置结果收集器（HTTP 计数/日志/漏洞发现）
func (e *wasmEnv) reset() {
	e.httpCount = 0
	e.logs = e.logs[:0]
	e.findings = e.findings[:0]
}

// registerHostFunctions 注册 env 命名空间的所有主机函数（闭包绑定本次执行环境）。
func registerHostFunctions(ctx context.Context, r wazero.Runtime, env *wasmEnv) error {
	_, err := r.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(hostScanHTTP(env)).Export("scan_http").
		NewFunctionBuilder().WithFunc(hostScanLog(env)).Export("scan_log").
		NewFunctionBuilder().WithFunc(hostScanReport(env)).Export("scan_report").
		NewFunctionBuilder().WithFunc(hostScanT(env)).Export("scan_t").
		NewFunctionBuilder().WithFunc(hostScanConfig(env)).Export("scan_config").
		NewFunctionBuilder().WithFunc(hostScanCall(env)).Export("scan_call").
		NewFunctionBuilder().WithFunc(hostScanSetTimeout(env)).Export("scan_set_timeout").
		Instantiate(ctx)
	return err
}

// ---- scan_config ----
// scan_config(keyPtr, keyLen, outPtr, outCap) uint32
// 获取当前插件的配置值。
func hostScanConfig(env *wasmEnv) func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
		key := readWasmString(m, kp, kl)
		val := ""
		if env.config != nil {
			val = env.config[key]
		}
		data := []byte(val)
		if uint32(len(data)) > oc {
			data = data[:oc]
		}
		writeWasmBytes(m, op, data)
		return uint32(len(data))
	}
}

// ---- scan_t ----
// scan_t(keyPtr, keyLen, outPtr, outCap) uint32
// 获取当前语言下当前插件的语言包文本；键空间为 <语言>.<插件ID>.<key>。
func hostScanT(env *wasmEnv) func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
		key := readWasmString(m, kp, kl)
		lang := confType.GConf.Language
		if lang == "" {
			lang = "cn"
		}
		text := confType.LangStr(lang+"."+env.pluginID+"."+key, key)
		data := []byte(text)
		if uint32(len(data)) > oc {
			data = data[:oc]
		}
		writeWasmBytes(m, op, data)
		return uint32(len(data))
	}
}

// ---- scan_http ----
// scan_http(methodPtr, methodLen, urlPtr, urlLen, bodyPtr, bodyLen, outPtr, outCap) uint32
// 发起 HTTP 请求，将响应 JSON 写入 out 缓冲区，返回写入字节数。
func hostScanHTTP(env *wasmEnv) func(ctx context.Context, m api.Module, mp, ml, up, ul, bp, bl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, mp, ml, up, ul, bp, bl, op, oc uint32) uint32 {
		method := readWasmString(m, mp, ml)
		u := readWasmString(m, up, ul)
		body := readWasmString(m, bp, bl)
		start := time.Now()
		env.mu.Lock()
		resp := env.doHTTP(method, u, body)
		env.mu.Unlock()
		resp.TimeMs = time.Since(start).Milliseconds()
		data, _ := json.Marshal(resp)
		if uint32(len(data)) > oc {
			data = data[:oc]
		}
		writeWasmBytes(m, op, data)
		return uint32(len(data))
	}
}

// ---- scan_log ----
// scan_log(ptr, len)  // 输出一条调试日志
func hostScanLog(env *wasmEnv) func(ctx context.Context, m api.Module, ptr, length uint32) {
	return func(ctx context.Context, m api.Module, ptr, length uint32) {
		msg := readWasmString(m, ptr, length)
		env.mu.Lock()
		env.logs = append(env.logs, msg)
		env.mu.Unlock()
	}
}

// ---- scan_report ----
// scan_report(ptr, len)  // 上报一条漏洞发现，内容为 GoVulnFinding 的 JSON
func hostScanReport(env *wasmEnv) func(ctx context.Context, m api.Module, ptr, length uint32) {
	return func(ctx context.Context, m api.Module, ptr, length uint32) {
		raw := readWasmString(m, ptr, length)
		var f confType.GoVulnFinding
		if err := json.Unmarshal([]byte(raw), &f); err == nil {
			env.mu.Lock()
			env.findings = append(env.findings, f)
			env.mu.Unlock()
		}
	}
}

// ---- scan_call ----
// scan_call(funcID, argsPtr, argsLen, outPtr, outCap) uint32
// 调用宿主内置工具函数（编码/解码/哈希/字符串/转换等），
// 参数为 JSON 数组（如 ["hello", true]），返回 JSON 字符串写入 out 缓冲区。
func hostScanCall(env *wasmEnv) func(ctx context.Context, m api.Module, id, ap, al, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, id, ap, al, op, oc uint32) uint32 {
		argsJSON := readWasmString(m, ap, al)
		var args []any
		_ = json.Unmarshal([]byte(argsJSON), &args)
		fn := builtinByID(int(id))
		var out []byte
		if fn == nil {
			out, _ = json.Marshal(map[string]string{"error": "未知的内置函数 ID"})
		} else {
			res, err := fn.Fn(args)
			if err != nil {
				out, _ = json.Marshal(map[string]string{"error": err.Error()})
			} else {
				out, _ = json.Marshal(res)
			}
		}
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- scan_set_timeout ----
// scan_set_timeout(ms)  // WASM 插件动态设置本插件执行超时（毫秒）；不调用则默认 30s
func hostScanSetTimeout(env *wasmEnv) func(ctx context.Context, m api.Module, ms uint32) {
	return func(ctx context.Context, m api.Module, ms uint32) {
		if env.setTimeout != nil && ms > 0 {
			env.setTimeout(int64(ms))
		}
	}
}

func (e *wasmEnv) doHTTP(method, u, body string) *scanHTTPResponse {
	e.httpCount++
	req, err := http.NewRequest(method, u, bytes.NewReader([]byte(body)))
	if err != nil {
		return &scanHTTPResponse{Error: err.Error()}
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return &scanHTTPResponse{Error: err.Error()}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	headers := map[string]string{}
	for k, v := range resp.Header {
		headers[strings.ToLower(k)] = strings.Join(v, ", ")
	}
	cookies := []string{}
	for _, c := range resp.Cookies() {
		cookies = append(cookies, c.String())
	}
	return &scanHTTPResponse{
		StatusCode: resp.StatusCode,
		Body:       string(respBody),
		Headers:    headers,
		Cookies:    cookies,
		URL:        resp.Request.URL.String(),
	}
}

// ============================================================
// wasm 内存读写辅助
// ============================================================

func readWasmString(m api.Module, ptr, length uint32) string {
	if length == 0 {
		return ""
	}
	data, ok := m.Memory().Read(ptr, length)
	if !ok {
		return ""
	}
	return string(data)
}

func writeWasmBytes(m api.Module, ptr uint32, data []byte) {
	if len(data) == 0 {
		return
	}
	_ = m.Memory().Write(ptr, data)
}
