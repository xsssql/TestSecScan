//go:build wasm

// scan —— WASM POC 插件开发 SDK（Go 版本）
//
// 用户插件 `import "scan"` 后即可使用全部内置函数与主机 API；
// 内置函数（编码/解码/哈希/字符串/转换/JSON/时间/随机）由扫描节点主程序实现，
// 插件只做参数传递，因此编译体积更小、行为一致。
//
// 安全提示：插件只能调用本包暴露的函数，无法访问宿主文件系统/进程/任意网络；
// HTTP 统一走 scan.HTTP（经扫描代理、限时、响应大小限制）。
package scan

import (
	"encoding/json"
	"io"
	"os"
	"unsafe"
)

// Flow 当前流量包（被动扫描模型：一次执行对应一个去重后的流量包，stdin JSON 注入）
type Flow struct {
	URL        string            `json:"url"`
	Method     string            `json:"method"`
	Host       string            `json:"host"`
	Scheme     string            `json:"scheme"`
	Path       string            `json:"path"`
	Query      string            `json:"query"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	RawHeaders string            `json:"rawHeaders"`
}

// HTTPResponse scan.HTTP 返回的响应结构
type HTTPResponse struct {
	StatusCode int               `json:"statusCode"`
	Body       string            `json:"body"`
	Headers    map[string]string `json:"headers"`
	Cookies    []string          `json:"cookies"`
	URL        string            `json:"url"`
	TimeMs     int64             `json:"timeMs"`
	Error      string            `json:"error"`
}

// VulnFinding 漏洞发现上报结构
type VulnFinding struct {
	Name     string `json:"name"`
	Detail   string `json:"detail"`
	Evidence string `json:"evidence"`
	Level    string `json:"level"`
	URL      string `json:"url"`
	CVEId    string `json:"cveId"`
	Request  string `json:"request"`
	Response string `json:"response"`

	// 敏感信息高亮（vuln-000007 专用，GUI 纯文本查看器按关键字高亮）
	SensitiveText      string   `json:"sensitiveText"`      // 原始文本片段（命中内容前后各 200 字符）
	SensitiveKeywords  []string `json:"sensitiveKeywords"`  // 实际命中的关键字列表（GUI 高亮用）
	SensitiveMatchRule string   `json:"sensitiveMatchRule"` // 实际匹配的公式/规则
}

// Flow 当前流量包（main 中先调用 scan.LoadFlow() 初始化）
var Flow Flow

// LoadFlow 从 stdin 读取当前流量包 JSON 并填充全局 Flow，必须在使用 Flow 前调用
func LoadFlow() {
	data, _ := io.ReadAll(os.Stdin)
	_ = json.Unmarshal(data, &Flow)
}

// ============================================================
// 主机函数（env 命名空间，由扫描节点实现）
// ============================================================

//go:wasmimport env scan_http
func scanHTTP(method, url, body string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env scan_log
func scanLog(msg string)

//go:wasmimport env scan_report
func scanReport(finding string)

//go:wasmimport env scan_t
func scanT(key string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env scan_config
func scanConfig(key string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env scan_call
func scanCall(funcID uint32, args string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env scan_set_timeout
func scanSetTimeout(ms uint32)

// ============================================================
// 主机 API 封装
// ============================================================

// SetTimeout 设置本插件执行超时（毫秒）；不调用则默认 30s。
// 建议在 main 开头调用，例如 scan.SetTimeout(60000) 表示本插件最多运行 60s。
func SetTimeout(ms int64) { scanSetTimeout(uint32(ms)) }

// T 获取当前语言下当前插件的语言包文本。
// 开发者只传 key，宿主自动解析为 <当前语言>.<插件ID>.<key>。
func T(key string) string {
	var out [4096]byte
	n := scanT(key, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// ConfigGet 获取当前插件的配置值。
func ConfigGet(key string) string {
	var out [4096]byte
	n := scanConfig(key, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// HTTP 发起一次 HTTP 请求（自动 Cookie 会话），返回响应结构
func HTTP(method, url, body string) HTTPResponse {
	var out [65536]byte
	n := scanHTTP(method, url, body, unsafe.Pointer(&out[0]), uint32(len(out)))
	var resp HTTPResponse
	_ = json.Unmarshal(out[:n], &resp)
	return resp
}

// HTTPGet GET 请求
func HTTPGet(url string) HTTPResponse { return HTTP("GET", url, "") }

// HTTPPost POST 请求
func HTTPPost(url, body string) HTTPResponse { return HTTP("POST", url, body) }

// HTTPJSONPost POST JSON 请求（自动加 Content-Type: application/json）
func HTTPJSONPost(url, body string) HTTPResponse { return HTTP("POST", url, body) }

// Log 输出调试日志（GUI 调试面板可见）
func Log(msg string) { scanLog(msg) }

// Report 上报漏洞发现
func Report(f VulnFinding) {
	b, _ := json.Marshal(f)
	scanReport(string(b))
}

// ============================================================
// 内置工具函数（scan_call 统一入口封装）
// 全部由扫描节点主程序实现（github.com/xsssql/tools/tools 安全函数子集）
// ============================================================

// callFunc 调用内置函数：argsJSON 为 JSON 数组，返回 JSON 字符串（失败返回 ""）
func callFunc(id uint32, argsJSON string) (string, bool) {
	var out [65536]byte
	n := scanCall(id, argsJSON, unsafe.Pointer(&out[0]), uint32(len(out)))
	if n == 0 {
		return "", false
	}
	var s string
	if err := json.Unmarshal(out[:n], &s); err != nil {
		return "", false
	}
	return s, true
}

// callArgs 构造内置函数参数 JSON 数组
func callArgs(vals ...any) string {
	b, _ := json.Marshal(vals)
	return string(b)
}

// —— 编码/解码 ——

// Base64Encode Base64 编码
func Base64Encode(data string) string { s, _ := callFunc(10, callArgs(data)); return s }

// Base64Decode Base64 解码
func Base64Decode(data string) string { s, _ := callFunc(11, callArgs(data)); return s }

// HexEncode 字节转十六进制
func HexEncode(data string) string { s, _ := callFunc(12, callArgs(data)); return s }

// HexDecode 十六进制转字节串
func HexDecode(hex string) string { s, _ := callFunc(13, callArgs(hex)); return s }

// URLEncode URL 编码
func URLEncode(input string) string { s, _ := callFunc(14, callArgs(input)); return s }

// URLDecode URL 解码
func URLDecode(input string) string { s, _ := callFunc(15, callArgs(input)); return s }

// HTMLEncode HTML 实体编码
func HTMLEncode(data string) string { s, _ := callFunc(16, callArgs(data)); return s }

// HTMLDecode HTML 实体解码
func HTMLDecode(data string) string { s, _ := callFunc(17, callArgs(data)); return s }

// CharsetConvert 字符编码转换（如 "GBK"→"UTF-8"，autoDetect 自动识别）
func CharsetConvert(data, targetEncoding string, autoDetect bool) string {
	s, _ := callFunc(18, callArgs(data, targetEncoding, autoDetect))
	return s
}

// —— 哈希 ——

// MD5 MD5 哈希（十六进制小写）
func MD5(data string) string { s, _ := callFunc(20, callArgs(data)); return s }

// SHA1 SHA1 哈希
func SHA1(data string) string { s, _ := callFunc(21, callArgs(data)); return s }

// SHA224 SHA224 哈希
func SHA224(data string) string { s, _ := callFunc(22, callArgs(data)); return s }

// SHA256 SHA256 哈希
func SHA256(data string) string { s, _ := callFunc(23, callArgs(data)); return s }

// SHA384 SHA384 哈希
func SHA384(data string) string { s, _ := callFunc(24, callArgs(data)); return s }

// SHA512 SHA512 哈希
func SHA512(data string) string { s, _ := callFunc(25, callArgs(data)); return s }

// CRC32 CRC32 校验（十六进制）
func CRC32(data string) string { s, _ := callFunc(26, callArgs(data)); return s }

// CRC64 CRC64 校验（十六进制）
func CRC64(data string) string { s, _ := callFunc(27, callArgs(data)); return s }

// —— 随机/字符串 ——

// RandStr 随机字符串：mode 位标志 1小写/2数字/4大写/8特殊（可组合），length 长度
func RandStr(mode, length int) string { s, _ := callFunc(30, callArgs(mode, length)); return s }

// LeftOf 取分隔符左侧内容
func LeftOf(s, sep string) string { r, _ := callFunc(40, callArgs(s, sep)); return r }

// RightOf 取分隔符右侧内容
func RightOf(s, sep string) string { r, _ := callFunc(41, callArgs(s, sep)); return r }

// MiddleOf 取左右标记之间的内容
func MiddleOf(s, left, right string) string { r, _ := callFunc(42, callArgs(s, left, right)); return r }

// TextBetween 取两个文本之间的内容，返回 {pos, text}
func TextBetween(source, start, end string, startPosition int, offset string, fallback bool) (int, string) {
	r, _ := callFunc(43, callArgs(source, start, end, startPosition, offset, fallback))
	var out struct {
		Pos  int    `json:"pos"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal([]byte(r), &out)
	return out.Pos, out.Text
}

// —— JSON ——

// JSONGet 按路径读取 JSON 值（路径如 "a.b[0].c"）
func JSONGet(data []byte, path string) string {
	r, _ := callFunc(50, callArgs(string(data), path))
	return r
}

// JSONGetRaw 按路径读取 JSON 原始值
func JSONGetRaw(data []byte, path string) string {
	r, _ := callFunc(51, callArgs(string(data), path))
	return r
}

// —— 时间 ——

// TimeToTimestamp 时间字符串转时间戳（isMilli 是否毫秒）
func TimeToTimestamp(timeStr string, isMilli bool) int64 {
	r, _ := callFunc(60, callArgs(timeStr, isMilli))
	var n int64
	_ = json.Unmarshal([]byte(r), &n)
	return n
}

// TimestampToStr 时间戳转时间字符串
func TimestampToStr(ts int64, isMilli bool) string {
	r, _ := callFunc(61, callArgs(ts, isMilli))
	return r
}

// FormatTime 时间偏移计算（param 语义见 tools.GetFormatTimeByParam）
func FormatTime(now string, param int) string { r, _ := callFunc(62, callArgs(now, param)); return r }
