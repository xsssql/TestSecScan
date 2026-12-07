package wasmScan

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/TestSecScanClient/confType"
)

// RunOpts WASM POC 执行选项
type RunOpts struct {
	Timeout    time.Duration
	Proxy      string
	TaskConfig map[string]string
}

// RunResult WASM POC 执行结果
type RunResult struct {
	Findings  []confType.GoVulnFinding
	Logs      []string
	HttpCount int64
	Error     string
}

// RunWasmPoc 执行一个 WASM POC。
//
// 被动扫描模型：每个去重后的流量包（flow）对应一次 POC 执行 ——
//   - 流量包以 JSON 写入 wasm 的 **stdin**（等价 gopoc 的 scan.Flow 注入），同时设置 SCAN_* 环境变量兜底；
//   - wasm 调用 env.scan_http / scan_log / scan_report 主机函数完成检测；
//   - 也解析 stdout 的 [LOG]/[FIND] 协议作为兜底。
func RunWasmPoc(poc *WasmPoc, flow confType.GoFlow, opts RunOpts) RunResult {
	// 兼容单包执行：内部复用 BatchRunner（加载一次编译，跑单个流量包后关闭）
	br, err := NewBatchRunner(poc, opts)
	if err != nil {
		return RunResult{Error: err.Error()}
	}
	defer br.Close()
	return br.RunFlow(flow)
}

// flowEnv 将扫描流量转换为 WASI 环境变量（兜底，主通道为 stdin JSON）
func flowEnv(flow confType.GoFlow) map[string]string {
	headersJSON, _ := json.Marshal(flow.Headers)
	return map[string]string{
		"SCAN_METHOD":     flow.Method,
		"SCAN_URL":        flow.URL,
		"SCAN_HOST":       flow.Host,
		"SCAN_SCHEME":     flow.Scheme,
		"SCAN_PATH":       flow.Path,
		"SCAN_QUERY":      flow.Query,
		"SCAN_HEADERS":    string(headersJSON),
		"SCAN_BODY":       flow.Body,
		"SCAN_RAWHEADERS": flow.RawHeaders,
	}
}

// parseFinding 解析 [FIND] JSON 行为漏洞发现（stdout 协议兜底）
func parseFinding(line string, result *RunResult) {
	payload := strings.TrimSpace(strings.TrimPrefix(line, "[FIND]"))
	var f confType.GoVulnFinding
	if err := json.Unmarshal([]byte(payload), &f); err != nil {
		return
	}
	result.Findings = append(result.Findings, f)
}
