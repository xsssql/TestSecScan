package aiAgent

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// netDialRaw 原始协议拨号，**遵循任务的安全测试代理设置**（2026-09-17 新增）。
//
// 为什么不能"代理不为空也直连"：有些目标只有经代理才可达（内网/白名单场景），
// 直连的失败会被 AI 误读成"端口关闭/服务不存在"，从而漏报或误判。
// 故本函数对**无法承载原始协议的代理类型**选择"明确报错"，而不是静默绕过：
//   - socks5://（含 socks5h://）→ SOCKS5 CONNECT 隧道（纯 Go，x/net/proxy）
//   - 其它（http/https）→ 返回可读错误，提示 AI 改用 http_request（它能走 HTTP 代理）
//   - UDP + 任意代理 → 返回可读错误（SOCKS5 的 UDP ASSOCIATE 不在本实现范围内）
func netDialRaw(ctx context.Context, proto, addr string, timeout time.Duration, proxyAddr string) (net.Conn, error) {
	p := strings.TrimSpace(proxyAddr)
	dialer := &net.Dialer{Timeout: timeout}
	if p == "" {
		return dialer.DialContext(ctx, proto, addr)
	}
	if proto == "udp" {
		return nil, fmt.Errorf("任务已配置安全测试代理（%s），但 UDP 原始协议无法经该代理发送（SOCKS5 UDP ASSOCIATE 未实现）——"+
			"为避免绕过代理直连，本次未发送；如需验证 UDP 服务，请改用经 HTTP 代理可达的目标或让管理员临时放开该任务代理", p)
	}
	if !isSocks5Proxy(p) {
		return nil, fmt.Errorf("任务已配置安全测试代理（%s），但它是 HTTP(S) 代理、无法承载 TCP 原始协议——"+
			"为避免绕过代理直连，本次未发送；请改用 http_request（走 HTTP 代理）或把任务代理改为 socks5://", p)
	}
	sd, err := proxy.SOCKS5("tcp", stripProxyScheme(p), nil, dialer)
	if err != nil {
		return nil, fmt.Errorf("SOCKS5 代理配置无效（%s）: %w", p, err)
	}
	cd, ok := sd.(proxy.ContextDialer)
	if !ok {
		return nil, fmt.Errorf("SOCKS5 拨号器不支持上下文（%s）", p)
	}
	return cd.DialContext(ctx, proto, addr)
}

// isSocks5Proxy 是否为 SOCKS5 代理地址
func isSocks5Proxy(p string) bool {
	l := strings.ToLower(p)
	return strings.HasPrefix(l, "socks5://") || strings.HasPrefix(l, "socks5h://")
}

// stripProxyScheme 去掉 scheme（x/net/proxy 的 SOCKS5 需要 "host:port" 形态）
func stripProxyScheme(p string) string {
	if i := strings.Index(p, "://"); i >= 0 {
		return p[i+3:]
	}
	return p
}

// ============================================================================
// tool_net —— 网络探测工具组（2026-09-01 新增）
// ============================================================================
// 用途：非 HTTP 协议的连通性探测与验证：
//   - tcp_request：TCP 连接测试 + 可选发送数据 + 读取响应（端口存活/横幅抓取/
//     自定义协议探测，如 Redis、SMTP、Memcached 未授权）；
//   - udp_send：UDP 发包并等待响应（SNMP、DNS、Memcached UDP 等探测）。
// 安全约束：
//   - 权限级别统一为高危提示（PermWarn）：执行前发 warn 红色高亮事件告知 GUI，
//     但不阻塞执行（探测属外发网络行为，不改目标状态）；
//   - 目标 host 必须通过任务白名单（CheckURLAllowed，同 HTTP 工具一套校验）；
//   - 超时/读取长度硬上限，防止会话被阻塞或响应刷爆上下文。
// ============================================================================

const (
	// netProbeTimeoutSec 探测默认超时秒数
	netProbeTimeoutSec = 10
	// netMaxProbeTimeoutSec 探测超时上限秒数
	netMaxProbeTimeoutSec = 30
	// netMaxResponseBytes 探测响应读取上限（字节）
	netMaxResponseBytes = 4 * 1024
	// netMaxSendBytes 发送数据上限（字节）
	netMaxSendBytes = 64 * 1024
)

// netTools 网络探测工具组（注册进 buildToolRegistry）
func netTools() []*Tool {
	return []*Tool{
		{
			Name: "tcp_request",
			Description: "建立 TCP 连接到目标 `host:port`，可选发送数据并读取响应。\n" +
				"【用途】端口存活探测、服务横幅抓取（Banner Grabbing）、非 HTTP 协议漏洞验证：\n" +
				"  - Redis 未授权访问：连 6379 后发 `INFO\\r\\n`，若返回 redis_version 即未授权；\n" +
				"  - SMTP 用户枚举：连 25 后发 `VRFY root\\r\\n`，根据 252/550 判断用户存在；\n" +
				"  - MySQL 握手抓指纹：连 3306 只读横幅即可拿到 server_version；\n" +
				"  - Memcached 11211 UDP 转 TCP 探测、`memcached` stats 命令等。\n" +
				"【payload 格式】支持三种模式（优先级：payload_hex > payload_b64 > payload）：\n" +
				"  1) payload_hex='0x414243' / payload_hex='hex:414243' : 十六进制字节（推荐，完全避免转义问题）\n" +
				"  2) payload_b64='base64:SGVsbG8=' : base64 编码\n" +
				"  3) 普通文本 + `\\r \\n \\t \\\\ \\xHH` 转义（同 http_request body）\n" +
				"【白名单】目标 host 必须通过任务白名单（与 HTTP 工具同源）。\n" +
				"【权限】高危提示（执行前发 warn 事件，不阻塞——属外发网络行为但不修改目标状态）。\n" +
				"【上限】payload 64KB；响应 4KB；超时默认 10s（可调到 30s）。\n\n" +
				"【调用示例】\n" +
				"  端口存活（只连读横幅）：`{\"host\":\"target.com\",\"port\":6379}`\n" +
				"  Redis INFO（payload_hex 模式）：`{\"host\":\"target.com\",\"port\":6379,\"payload_hex\":\"0x494e464f0d0a\",\"timeoutSec\":5}`\n" +
				"  Redis INFO（普通文本转义）：`{\"host\":\"target.com\",\"port\":6379,\"payload\":\"INFO\\\\r\\\\n\",\"timeoutSec\":5}`\n" +
				"  SMTP VRFY：`{\"host\":\"target.com\",\"port\":25,\"payload\":\"VRFY root\\\\r\\\\n\"}`\n" +
				"  MySQL 握手：`{\"host\":\"target.com\",\"port\":3306}`（只读 Banner）\n" +
				"  发送二进制（含 NULL）：`{\"host\":\"target.com\",\"port\":9000,\"payload_hex\":\"0x0000000a\"}`" +
				ContentToolCallFallbackHint,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host":        map[string]any{"type": "string", "description": "目标主机（域名或 IP，不带端口）"},
					"port":        map[string]any{"type": "integer", "description": "目标端口（1-65535）"},
					"payload":     map[string]any{"type": "string", "description": "可选，连接后发送的数据；支持 `\\r \\n \\t \\\\ \\xHH` 转义；空=只连接读横幅；与 payload_hex/payload_b64 互斥（hex/b64 优先）"},
					"payload_hex": map[string]any{"type": "string", "description": "可选，payload 的十六进制字节编码（推荐，零转义问题）。支持 '0x' 或 'hex:' 前缀，如 '0x414243' = 'ABC'；优先级高于 payload"},
					"payload_b64": map[string]any{"type": "string", "description": "可选，payload 的 base64 编码。中文字符友好，前缀必须为 'base64:'；优先级低于 payload_hex"},
					"timeoutSec":  map[string]any{"type": "integer", "description": "可选，超时秒数（默认 10，上限 30）"},
				},
				"required": []string{"host", "port"},
			},
			Perm:    PermWarn,
			Execute: executeTCPRequest,
		},
		{
			Name: "udp_send",
			Description: "向目标 `host:port` 发送 UDP 数据包并等待响应。\n" +
				"【用途】UDP 协议服务探测：\n" +
				"  - SNMP 161：十六进制字节格式的公共字符串 GET；\n" +
				"  - DNS 53：标准 DNS 查询包（hex）；\n" +
				"  - Memcached UDP 11211：`stats\\r\\n`；\n" +
				"  - TFTP 69：读请求（hex）。\n" +
				"【payload 格式】支持三种模式（优先级：payload_hex > payload_b64 > payload）：\n" +
				"  1) payload_hex='0x414243' / payload_hex='hex:414243' : 十六进制字节（推荐，零转义问题）\n" +
				"  2) payload_b64='base64:SGVsbG8=' : base64 编码\n" +
				"  3) 普通文本 + `\\r \\n \\t \\\\ \\xHH` 转义\n" +
				"【白名单】目标 host 必须通过任务白名单。\n" +
				"【权限】高危提示（外发网络行为，不阻塞）。\n" +
				"【注意】UDP 无连接，无响应不代表服务不存在；可配合 OOB 工具确认。\n\n" +
				"【调用示例】\n" +
				"  Memcached UDP stats（hex，推荐）：`{\"host\":\"target.com\",\"port\":11211,\"payload_hex\":\"0x73746174730d0a\",\"timeoutSec\":3}`\n" +
				"  Memcached UDP stats（普通文本）：`{\"host\":\"target.com\",\"port\":11211,\"payload\":\"stats\\\\r\\\\n\",\"timeoutSec\":3}`\n" +
				"  SNMP 探测（hex，推荐）：`{\"host\":\"target.com\",\"port\":161,\"payload_hex\":\"0x3026\"}`" +
				ContentToolCallFallbackHint,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host":        map[string]any{"type": "string", "description": "目标主机（域名或 IP，不带端口）"},
					"port":        map[string]any{"type": "integer", "description": "目标端口（1-65535）"},
					"payload":     map[string]any{"type": "string", "description": "要发送的 UDP 数据；支持 `\\r \\n \\t \\\\ \\xHH` 转义；与 payload_hex/payload_b64 互斥（hex/b64 优先）"},
					"payload_hex": map[string]any{"type": "string", "description": "可选，payload 的十六进制字节编码（推荐）。支持 '0x' 或 'hex:' 前缀；优先级高于 payload"},
					"payload_b64": map[string]any{"type": "string", "description": "可选，payload 的 base64 编码。中文字符友好；优先级低于 payload_hex"},
					"timeoutSec":  map[string]any{"type": "integer", "description": "可选，等待响应超时秒数（默认 10，上限 30）"},
				},
				"required": []string{"host", "port", "payload"},
			},
			Perm:    PermWarn,
			Execute: executeUDPSend,
		},
	}
}

// netUnescapePayload 还原 payload 中的转义序列（\r \n \t \\ 与 \xHH 十六进制）
// 模型经常写 "GET / HTTP/1.0\r\n\r\n" 字面转义，这里统一还原为真实字节。
func netUnescapePayload(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			sb.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case 'r':
			sb.WriteByte('\r')
			i++
		case 'n':
			sb.WriteByte('\n')
			i++
		case 't':
			sb.WriteByte('\t')
			i++
		case '\\':
			sb.WriteByte('\\')
			i++
		case 'x', 'X': // \xHH 十六进制字节
			if i+3 < len(s) {
				if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
					sb.WriteByte(byte(v))
					i += 3
					continue
				}
			}
			sb.WriteByte(s[i])
		default:
			sb.WriteByte(s[i])
		}
	}
	return sb.String()
}

// netProbeTimeout 解析并钳制超时秒数
func netProbeTimeout(args map[string]any) time.Duration {
	sec := argsGetInt(args, "timeoutSec", netProbeTimeoutSec)
	if sec <= 0 {
		sec = netProbeTimeoutSec
	}
	if sec > netMaxProbeTimeoutSec {
		sec = netMaxProbeTimeoutSec
	}
	return time.Duration(sec) * time.Second
}

// netCheckScope 探测目标的白名单校验（host 复用 HTTP 工具同一套 TargetScope 校验）
func netCheckScope(host string, s *Session) error {
	// 复用 CheckURLAllowed：给 host 拼一个占位 scheme 让 extractHost 正常解析
	return CheckURLAllowed("tcp://"+host, s.Task.TargetScope)
}

// netParsePort 解析并校验端口
func netParsePort(args map[string]any) (int, error) {
	port := argsGetInt(args, "port", 0)
	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("port 参数无效（1-65535）")
	}
	return port, nil
}

// netParsePayload 解析 payload 字段，优先级：payload_hex > payload_b64 > payload。
// 模式选择由字段是否存在（trim 后非空）自动判断；解析失败返回错误。
func netParsePayload(args map[string]any) (string, error) {
	if hexStr := strings.TrimSpace(argsGetString(args, "payload_hex")); hexStr != "" {
		decoded, ok := ParseHexOrBase64(hexStr)
		if !ok {
			return "", fmt.Errorf("payload_hex 格式无效（必须以 0x 或 hex: 开头，且为偶数长度十六进制）")
		}
		return decoded, nil
	}
	if b64Str := strings.TrimSpace(argsGetString(args, "payload_b64")); b64Str != "" {
		decoded, ok := ParseHexOrBase64(b64Str)
		if !ok {
			return "", fmt.Errorf("payload_b64 格式无效（必须以 base64: 开头，且为合法 base64 字符串）")
		}
		return decoded, nil
	}
	raw := argsGetString(args, "payload")
	return netUnescapePayload(raw), nil
}

// executeTCPRequest tcp_request 工具
func executeTCPRequest(ctx context.Context, args map[string]any, s *Session) ToolResult {
	host := strings.TrimSpace(argsGetString(args, "host"))
	if host == "" {
		return ToolResult{Success: false, Output: "错误: host 参数为空"}
	}
	port, err := netParsePort(args)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	if err := netCheckScope(host, s); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}

	// 可选发送数据并读响应（2026-09-02 v2：支持 payload_hex / payload_b64 / payload 三模式）
	payload, perr := netParsePayload(args)
	if perr != nil {
		return ToolResult{Success: false, Output: "错误: " + perr.Error()}
	}
	if len(payload) > netMaxSendBytes {
		return ToolResult{Success: false, Output: fmt.Sprintf("错误: payload 过大（%d 字节 > %d 上限）", len(payload), netMaxSendBytes)}
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	// 2026-09-16：dial/横幅/收发逻辑收敛到 netSendRaw（与代码审计 POC 链路共用同一原语）
	r := netSendRaw(ctx, "tcp", addr, []byte(payload), netProbeTimeout(args), netMaxResponseBytes, s.Task.TaskProxy)
	if r.Err != nil {
		return ToolResult{Success: false, Output: fmt.Sprintf("TCP 连接失败 %s: %v", addr, r.Err), URL: addr}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("TCP 连接成功: %s\n", addr))
	if r.Banner != "" {
		sb.WriteString("服务横幅: " + truncateText(r.Banner, netMaxResponseBytes) + "\n")
	}
	if strings.TrimSpace(payload) != "" {
		if !r.SentOK {
			sb.WriteString("发送数据失败\n")
		} else {
			sb.WriteString(fmt.Sprintf("已发送 %d 字节\n", len(r.Sent)))
			// 发送内容以 hex 回显（2026-09-16）：据此上报扫描结果时 report_vuln 需
			// protocol="tcp" + request=hex（扫描结果强制要求可复现报文），直接复制本行即可
			sb.WriteString("发送内容(hex): " + hex.EncodeToString(r.Sent) + "\n")
			if r.Response != "" {
				sb.WriteString("响应:\n" + truncateText(r.Response, maxObservationBody))
			} else {
				sb.WriteString("(超时内无响应)")
			}
		}
	}
	sb.WriteString("\n[上报提示] 若据此确认漏洞需写入扫描结果，请调用 report_vuln 并传 protocol=\"tcp\"、" +
		"request=\"发送内容(hex)\" 那一行的 hex、url=\"tcp://" + addr + "\"（扫描结果只收录带真实报文的发现）。")
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n"), URL: addr}
}

// executeUDPSend udp_send 工具
func executeUDPSend(ctx context.Context, args map[string]any, s *Session) ToolResult {
	host := strings.TrimSpace(argsGetString(args, "host"))
	if host == "" {
		return ToolResult{Success: false, Output: "错误: host 参数为空"}
	}
	port, err := netParsePort(args)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	if err := netCheckScope(host, s); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	// 2026-09-02 v2：支持 payload_hex / payload_b64 / payload 三模式（hex > b64 > text）
	payload, perr := netParsePayload(args)
	if perr != nil {
		return ToolResult{Success: false, Output: "错误: " + perr.Error()}
	}
	if strings.TrimSpace(payload) == "" {
		return ToolResult{Success: false, Output: "错误: payload 参数为空（UDP 无连接，必须带发送数据）"}
	}
	if len(payload) > netMaxSendBytes {
		return ToolResult{Success: false, Output: fmt.Sprintf("错误: payload 过大（%d 字节 > %d 上限）", len(payload), netMaxSendBytes)}
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	// 2026-09-16：与 tcp_request 共用 netSendRaw（UDP 无连接语义 → 无横幅，直接发/收）
	r := netSendRaw(ctx, "udp", addr, []byte(payload), netProbeTimeout(args), netMaxResponseBytes, s.Task.TaskProxy)
	if r.Err != nil {
		return ToolResult{Success: false, Output: fmt.Sprintf("UDP 发送失败 %s: %v", addr, r.Err), URL: addr}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("UDP 已发送 %d 字节到 %s\n", len(r.Sent), addr))
	// 发送内容以 hex 回显（2026-09-16）：上报扫描结果时 report_vuln 需 protocol="udp" + request=hex
	sb.WriteString("发送内容(hex): " + hex.EncodeToString(r.Sent) + "\n")
	if r.Response != "" {
		sb.WriteString("响应:\n" + truncateText(r.Response, maxObservationBody))
	} else {
		sb.WriteString("(超时内无响应；UDP 无连接，无响应不代表服务不存在)")
	}
	sb.WriteString("\n[上报提示] 若据此确认漏洞需写入扫描结果，请调用 report_vuln 并传 protocol=\"udp\"、" +
		"request=\"发送内容(hex)\" 那一行的 hex、url=\"udp://" + addr + "\"（扫描结果只收录带真实报文的发现）。")
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n"), URL: addr}
}

// ============================================================================
// netSendRaw —— 原始协议（TCP/UDP）一次收发的共享原语（2026-09-16）
// ============================================================================
// 提取动机：dial / 横幅窗口 / 读写 deadline / 读取上限这一套逻辑此前只存在于
// tcp_request、udp_send 两个工具里；2026-09-16 代码审计「AI 构建 POC」也要真发 TCP/UDP
// （见 caVerifyPoc.go），复制第二份必然漂移（超时/上限/横幅窗口不一致）。故收敛成本函数：
//   - 工具层（tcp_request/udp_send）→ 取字段渲染为文本给 LLM 看；
//   - POC 层（verifyFindingWithPoc）→ 取结构化字段（Sent 的 hex、Response）落库与判定。
//
// 语义约定：
//   - TCP：连接成功 → 短窗口读横幅（很多服务连上即推，如 FTP/SMTP/Redis）→ 写载荷 → 读响应；
//   - UDP：无连接语义，不读横幅，直接「写 → 读」（写失败才算 Err）；
//   - **无响应不是错误**（NoResp=true），连接/写失败才置 Err —— UDP 尤其如此。
type netRawResult struct {
	Addr     string // host:port
	Banner   string // TCP 连接后短窗口读到的横幅（UDP 恒空）
	Sent     []byte // 实际发送的载荷
	Response string // 响应（受 readLimit 上限约束，未做展示层截断）
	SentOK   bool   // 载荷是否写成功
	NoResp   bool   // 超时内无响应
	Err      error  // 连接失败 / 写失败（无响应不算错）
}

// netSendRaw 原始协议一次收发。proto 仅接受 "tcp"/"udp"（其它值按 tcp 处理）。
// timeout 同时用于 dial、写 deadline 与读 deadline；readLimit 限制单次读取字节数
// （横幅读取固定用 netMaxResponseBytes，与工具层展示口径一致）。
//
// proxy 为任务"安全测试代理设置"（2026-09-17 新增，用户硬性要求：跟任务有关的所有网络请求
// 必须走它，因为有些地址只有经代理才可达）。**绝不静默直连**：
//   - 空 = 该任务未配代理 → 直连（正常路径）
//   - socks5:// = 经 SOCKS5 隧道拨号（TCP 支持；UDP 依赖 UDP ASSOCIATE，本实现未支持 → 明确报错）
//   - http(s):// = HTTP 代理无法承载原始协议 → 明确报错（而不是绕过代理直连）
func netSendRaw(ctx context.Context, proto, addr string, payload []byte, timeout time.Duration, readLimit int, proxy string) netRawResult {
	res := netRawResult{Addr: addr}
	if proto != "udp" {
		proto = "tcp"
	}
	if timeout <= 0 {
		timeout = time.Duration(netProbeTimeoutSec) * time.Second
	}
	if readLimit <= 0 {
		readLimit = netMaxResponseBytes
	}

	conn, err := netDialRaw(ctx, proto, addr, timeout, proxy)
	if err != nil {
		res.Err = err
		return res
	}
	defer conn.Close()

	// 横幅：仅 TCP（连接即推横幅的服务，如 FTP/SMTP/Redis）
	if proto == "tcp" {
		res.Banner = netReadAvailable(conn, 500*time.Millisecond)
	}

	if len(payload) > 0 {
		_ = conn.SetWriteDeadline(time.Now().Add(timeout))
		if _, werr := conn.Write(payload); werr != nil {
			res.Err = werr
			return res
		}
		res.SentOK = true
		res.Sent = payload

		_ = conn.SetReadDeadline(time.Now().Add(timeout))
		resp := netReadAll(conn, readLimit)
		if resp == "" {
			res.NoResp = true
		} else {
			res.Response = resp
		}
	}
	return res
}

// netReadAvailable 短窗口读取当前已到达的数据（横幅抓取：无数据不等待也不报错）
func netReadAvailable(conn net.Conn, wait time.Duration) string {
	_ = conn.SetReadDeadline(time.Now().Add(wait))
	buf := make([]byte, netMaxResponseBytes)
	n, err := conn.Read(buf)
	if err != nil || n <= 0 {
		return ""
	}
	return string(buf[:n])
}

// netReadAll 循环读取直到超时或达到上限
func netReadAll(conn net.Conn, limit int) string {
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			sb.Write(buf[:n])
			if sb.Len() >= limit {
				break
			}
		}
		if err != nil {
			break // 超时/对端关闭即结束
		}
	}
	return sb.String()
}
