package scanFun

// SystemProxy.go —— 扫描节点「系统代理」自动探测（2026-10-15；2026-10-17 改为"只提示、不代填"）
//
// ============================================================================
// 为什么需要它
// ============================================================================
// 用户报障：扫描节点所在机器在系统环境变量里配了 `HTTP_PROXY`（或开了系统代理），
// 但 GUI 上的「被动流量代理设置」是空的 ⇒ 用户不知道下游请求到底走不走代理，
// 也不知道"安全测试"会不会一起走代理。这个歧义会导致：
//   - 抓包时以为流量是直连的，其实是经代理绕出去的；
//   - 或者反过来，以为会走代理，结果直连被防火墙拦了。
//
// 现在的口径（用户 2026-10-17 明确要求，**改了 2026-10-15 的做法**）：
//   1. 启动被动监听时**自动探测**扫描节点本机的系统代理；
//   2. **不再**把它自动写进「被动流量代理设置」输入框 ——
//      那个输入框表达的是"用户想让下游走哪个代理"，机器上碰巧存在的系统代理不是这个意图，
//      代填等于替用户做决定（旧做法见 mitmProxyClient.go 里的历史注释）；
//      ★更硬的理由（用户点名）★ 抓包时用户本来就应该把系统代理设成本 MITM 的 ip:端口，
//      此时代填 = MITM 的下游代理指向 MITM 自己 ⇒ **回环**；
//   3. 改为**提示**用户：「检测到您设置了系统代理或环境变量代理 HTTP_PROXY，
//      在 MITM 抓包过程中下游代理可能会走这个代理出口」；
//   4. 唯一的例外：探测到的代理端口**就是本任务 MITM 的监听端口**
//      ⇒ 那是抓包的**前提**（用户必须把浏览器/系统代理指向 MITM 才能抓到包），不提示。
//      判定见 IsOwnMitmPort。
//
// 为什么提示是必要的（而不是"可以不提示"）：go-mitmproxy 在 `Opts.Upstream` 为空时会回退到
// `http.ProxyFromEnvironment`（见 go-mitmproxy `proxy/proxy.go` 的 getUpstreamProxyUrl），
// 所以节点机器上的 HTTP_PROXY 会**静默**成为下游出口 —— 用户不提示就无从知晓。
//
// ============================================================================
// 探测顺序（环境变量优先，因为这是"用户明确在 shell / 服务里写入"的意图）
// ============================================================================
//   1. HTTP_PROXY / http_proxy    —— 用户报障里点名的那一个
//   2. HTTPS_PROXY / https_proxy
//   3. ALL_PROXY / all_proxy（socks）
//   4. Windows 注册表 Internet Settings（仅 Windows；见 systemProxyWindows）
//
// ⚠️ 只做**读取与上报**，绝不写回环境变量、绝不擅自改变扫描行为：
//     真正"要不要走代理"由用户填进 GUI 的 `CaptureDownProxyAddress` 决定
//     （见 mitmProxyClient.go 的 ParseProxyLoose 消费路径）。
//     本模块只把探测结果**上报给 GUI 提示**，不做任何代填。
// ============================================================================

import (
	"net/url"
	"os"
	"runtime"
	"strings"
)

// SystemProxyInfo 扫描节点本机系统代理的探测结果。
type SystemProxyInfo struct {
	// Address 规范化的代理地址（带协议前缀），如 http://127.0.0.1:8080；无代理时为空串。
	Address string `json:"Address"`
	// EnvName 命中的环境变量名（HTTP_PROXY / HTTPS_PROXY / ALL_PROXY 等）；来自注册表时为空。
	EnvName string `json:"EnvName"`
	// Source 来源："env"（环境变量）/ "windows-registry"（系统设置）/ ""（未探测到）。
	Source string `json:"Source"`
	// Raw 命中的原始值（未规范化），便于排障展示。
	Raw string `json:"Raw"`
}

// Found 是否探测到可用的系统代理。
func (s SystemProxyInfo) Found() bool { return strings.TrimSpace(s.Address) != "" }

// OwnMitmPortSpec 探测到的系统代理端口命中的那个「端口监听设置」原值；未命中返回空串。
//
// 为什么返回**原值**而不是 bool：日志要能说清"命中的是哪一个端口的配置"。若只回 bool，
// 命中 `ControllerProxyListenPort` 时日志里却只能打印 `ScanNodeMitmProxyPort`，排障会被误导。
//
// ⚠️ 已知限制：**只比端口、不比主机**。若节点机器上恰好有另一个真实代理监听在同一端口号上，
// 会被误判为"指向本 MITM"而不提示；这是刻意取舍（该场景极罕见，而误报的代价更高）。
func (s SystemProxyInfo) OwnMitmPortSpec(mitmPortSpecs ...string) string {
	p := ProxyPort(s.Address)
	if p == "" {
		return ""
	}
	for _, spec := range mitmPortSpecs {
		if mp := listenSpecPort(spec); mp != "" && mp == p {
			return spec
		}
	}
	return ""
}

// IsOwnMitmPort 探测到的系统代理端口，是否就是本任务 MITM 的监听端口。
//
// 为什么要这个判定：用户为了抓包**必须**把浏览器/系统的代理指向本 MITM 的监听端口，
// 这是正常且必要的前提。若不加区分地提示"下游可能从系统代理出口发出"，
// 每次抓包都会被当成异常报警 —— 提示被淹没之后就等于没有提示。
//
// mitmPortSpecs 传入任务配置里的端口值（`ScanNodeMitmProxyPort` / `ControllerProxyListenPort`）；
// 这两个字段允许 "8891" 与 "0.0.0.0:8891" 两种写法，统一由 listenSpecPort 取端口号。
func (s SystemProxyInfo) IsOwnMitmPort(mitmPortSpecs ...string) bool {
	return s.OwnMitmPortSpec(mitmPortSpecs...) != ""
}

// ProxyPort 从 "scheme://host:port" 形态的代理地址里取出端口号；无端口 / 无法解析返回空串。
func ProxyPort(addr string) string {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw // 复用 normalizeProxyAddress 的宽松口径
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Port()
}

// listenSpecPort 从「端口监听设置」里填的值取出端口号。
// 支持 "8891" / "0.0.0.0:8891" / "127.0.0.1:8891"（与 NormalizeListenAddr 的宽松口径一致）。
func listenSpecPort(spec string) string {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return ""
	}
	if i := strings.LastIndex(spec, ":"); i >= 0 {
		return strings.TrimSpace(spec[i+1:])
	}
	return spec
}

// envProxyKeys 探测顺序：先 HTTP_PROXY（用户报障点名），再 HTTPS/ALL；
// 每个都同时接受大写与小写（Linux 通常大写，部分工具用小写）。
var envProxyKeys = []string{
	"HTTP_PROXY", "http_proxy",
	"HTTPS_PROXY", "https_proxy",
	"ALL_PROXY", "all_proxy",
}

// DetectSystemProxy 探测扫描节点本机的系统代理。
// 顺序：环境变量 → （Windows）注册表 Internet Settings。
// 返回值恒为可打印结构（未探测到时代码为空串），调用方据此决定是否提示用户。
func DetectSystemProxy() SystemProxyInfo {
	// ---- 1. 环境变量 ----
	for _, key := range envProxyKeys {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		addr := normalizeProxyAddress(raw)
		if addr == "" {
			continue // 值非法（如 "no" / 纯空白）⇒ 跳过，继续找下一个键
		}
		return SystemProxyInfo{Address: addr, EnvName: key, Source: "env", Raw: raw}
	}

	// ---- 2. Windows 注册表（控制面板 > Internet 选项 > 连接 > 局域网设置）----
	if runtime.GOOS == "windows" {
		if raw, ok := systemProxyWindows(); ok {
			if addr := normalizeProxyAddress(raw); addr != "" {
				return SystemProxyInfo{Address: addr, EnvName: "", Source: "windows-registry", Raw: raw}
			}
		}
	}

	return SystemProxyInfo{}
}

// normalizeProxyAddress 把环境变量/注册表里的代理值规范化成 "scheme://host:port"。
//
// 兼容的输入形态（用户机器上实际会遇到的）：
//   - "127.0.0.1:8080"            → http://127.0.0.1:8080
//   - "http://127.0.0.1:8080"     → 原样
//   - "socks5://127.0.0.1:1080"   → 原样
//   - "http://user:pass@host:port"→ 原样（保留认证信息）
//   - "host:port/" 结尾斜杠        → 去掉
//
// 非法/无意义的输入（"no"、"none"、空、无端口且非 URL）返回空串，交由调用方跳过。
func normalizeProxyAddress(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	// 常见的"显式关闭代理"写法：`HTTP_PROXY=no` / `none` / `off` / `0`
	switch strings.ToLower(input) {
	case "no", "none", "off", "0", "false":
		return ""
	}

	raw := input
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := u.Host
	if host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks4", "socks":
		// 允许
	default:
		// 未知协议：统一按 http 处理（与 ParseProxyLoose 的宽松口径一致）
		scheme = "http"
	}
	// 端口缺失：http/https 默认 8080（常见约定），socks 默认 1080
	if !strings.Contains(host, ":") {
		switch scheme {
		case "socks5", "socks4", "socks":
			host += ":1080"
		default:
			host += ":8080"
		}
	}

	out := scheme + "://" + host
	if u.User != nil {
		out = scheme + "://" + u.User.String() + "@" + host
	}
	return out
}
