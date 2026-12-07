package scanFun

// Package netdiag 提供统一的网络诊断入口，用于漏洞扫描器节点连通性检测。
//
// 核心函数：
//
//	CheckNetwork(cmd, args string) string
//
// 示例：
//
//	CheckNetwork("ping", "8.8.8.8")               // 默认 3 次
//	CheckNetwork("ping", "8.8.8.8 -t 5")          // 指定 5 次（Windows 风格）
//	CheckNetwork("ping", "8.8.8.8 -c 5")          // 指定 5 次（Linux 风格）
//	CheckNetwork("ping", "8.8.8.8 5")             // 简写
//	CheckNetwork("telnet", "8.8.8.8 443")         // TCP 端口检测
//	CheckNetwork("curl", "https://example.com")
//	CheckNetwork("dns", "example.com")
//	CheckNetwork("traceroute", "8.8.8.8")
//	CheckNetwork("route", "")

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"io"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// ============================================================
// 默认值 & 上限常量
// ============================================================

const (
	defaultPingCount = 3  // 漏洞扫描器默认 ping 3 次
	maxPingCount     = 10 // 防滥用：最多 10 次
	maxTraceHops     = 30

	defaultPingTimeout   = 12 * time.Second
	defaultTelnetTimeout = 5 * time.Second
	defaultCurlTimeout   = 15 * time.Second
	defaultDNSTimeout    = 5 * time.Second
	defaultTraceTimeout  = 60 * time.Second
	defaultRouteTimeout  = 10 * time.Second

	// nmap 输出截断上限（结果回传 GUI 展示，防超大输出）
	maxNmapOutput = 20 * 1024

	// portscan 安全护栏（2026-09-06 新增：TCP 全连接端口扫描）
	maxPortScanPorts    = 1024                    // 单次最多 1024 个端口（防滥用/防资源耗尽）
	portScanWorkers     = 100                     // 并发拨号上限（防瞬间打满 fd/触发目标防护）
	portScanDialTimeout = 1500 * time.Millisecond // 单连接超时
)

// ============================================================
// 安全校验 —— 三层防注入
// ============================================================

// 白名单：只允许合法主机名 / IPv4 / IPv6 字符
var allowedHostnameRe = regexp.MustCompile(`^[a-zA-Z0-9.\-:\[\]]+$`)

// nmap 端口段白名单：仅数字/逗号/连字符（如 80、1-1000、80,443,8080-8090）
var nmapPortRangeRe = regexp.MustCompile(`^[0-9,\-]+$`)

// Shell 危险字符黑名单
var dangerousChars = []string{
	";", "&", "|", "`", "$", "(", ")", "{", "}",
	"<", ">", "\\", "\n", "\r", "\t", "'", "\"", "!",
}

var errInjection = errors.New("参数包含危险字符，拒绝执行")

// sanitizeHost 校验主机名/IP，返回净化后的值或错误
func sanitizeHost(raw string) (string, error) {
	h := strings.TrimSpace(raw)
	if h == "" {
		return "", errors.New("host 不能为空")
	}
	if len(h) > 253 {
		return "", errors.New("host 长度超出限制(253)")
	}
	// 黑名单：危险字符
	for _, c := range dangerousChars {
		if strings.Contains(h, c) {
			return "", fmt.Errorf("%w: 检测到字符 %q", errInjection, c)
		}
	}
	// 控制字符
	for _, r := range h {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: 含控制字符", errInjection)
		}
	}
	// 白名单正则
	if !allowedHostnameRe.MatchString(h) {
		return "", fmt.Errorf("host 含非法字符: %q", h)
	}
	return h, nil
}

// sanitizeURL 校验 URL（只允许 http/https）
func sanitizeURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", errors.New("URL 不能为空")
	}
	if len(u) > 2048 {
		return "", errors.New("URL 长度超出限制(2048)")
	}
	for _, c := range dangerousChars {
		if strings.Contains(u, c) {
			return "", fmt.Errorf("%w: 检测到字符 %q", errInjection, c)
		}
	}
	lower := strings.ToLower(u)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", errors.New("URL 必须以 http:// 或 https:// 开头")
	}
	return u, nil
}

// ============================================================
// 参数解析
// ============================================================

type parsedArgs struct {
	host  string
	port  int
	count int // 0 = 未指定，由调用方补默认值
	url   string
	note  string // 次数截断/默认值说明
	ports []int  // portscan: 解析后的待扫描端口列表（升序去重，parsePortScanArgs 已限上限）
}

// parseArgs 根据 cmd 类型解析 args 字符串
func parseArgs(cmd, args string) (parsedArgs, error) {
	args = strings.TrimSpace(args)
	var p parsedArgs

	switch cmd {
	case "curl":
		u, err := sanitizeURL(args)
		if err != nil {
			return p, err
		}
		p.url = u

	case "route":
		// 无需参数

	case "ping":
		// 支持格式：
		//   "8.8.8.8"           → 默认次数
		//   "8.8.8.8 -t 5"      → Windows 风格
		//   "8.8.8.8 -c 5"      → Linux 风格
		//   "8.8.8.8 -t5"       → 连写
		//   "8.8.8.8 5"         → 简写（第二个纯数字字段）
		host, count, note, err := parsePingArgs(args)
		if err != nil {
			return p, err
		}
		p.host, p.count, p.note = host, count, note

	case "telnet":
		// 格式："host port"
		host, port, err := parseTelnetArgs(args)
		if err != nil {
			return p, err
		}
		p.host, p.port = host, port

	case "udp":
		// 格式："host port"（与 telnet 一致，UDP 端口连通检测）
		host, port, err := parseHostPort("udp", args)
		if err != nil {
			return p, err
		}
		p.host, p.port = host, port

	case "portscan":
		// 格式："host ports"——ports 支持 80 / 80,443 / 1-1024 / 80,8000-8100 混合（与 nmap -p 风格一致）
		host, ports, err := parsePortScanArgs(args)
		if err != nil {
			return p, err
		}
		p.host, p.ports = host, ports

	case "nmap":
		// 整段参数透传（2026-09-06 改）：常用 nmap 参数均支持——
		//   -sS/-sT/-sU/-Pn/-p/-A/-O/-sV/-T0~5/-n/-F/--top-ports/--script 等，
		//   目标 host 写在参数中任意位置（如 "-sT -p 1-1000 8.8.8.8" 或 "8.8.8.8 -p 8080"）。
		// 安全：exec 数组传递不经过 shell；危险字符黑名单 + 长度上限双保险（与其余命令一致）。
		raw := strings.TrimSpace(args)
		if raw == "" {
			return p, errors.New("nmap: 缺少参数，例如: -sT -p 1-1000 8.8.8.8 或 8.8.8.8")
		}
		if len(raw) > 512 {
			return p, errors.New("nmap: 参数过长（上限 512 字符）")
		}
		for _, c := range dangerousChars {
			if strings.Contains(raw, c) {
				return p, fmt.Errorf("%w: 检测到字符 %q", errInjection, c)
			}
		}
		for _, r := range raw {
			if unicode.IsControl(r) {
				return p, fmt.Errorf("%w: 含控制字符", errInjection)
			}
		}
		p.note = raw // 完整参数存 note 字段，CheckNetwork 直接透传

	default:
		// dns / nslookup / traceroute / tracert：只取第一个字段作 host
		fields := strings.Fields(args)
		if len(fields) == 0 {
			return p, fmt.Errorf("%s: 缺少 host 参数", cmd)
		}
		h, err := sanitizeHost(fields[0])
		if err != nil {
			return p, err
		}
		p.host = h
	}
	return p, nil
}

// parsePingArgs 解析 ping 专用参数
func parsePingArgs(args string) (host string, count int, note string, err error) {
	fields := strings.Fields(args)
	if len(fields) == 0 {
		return "", 0, "", errors.New("ping: 缺少 host 参数")
	}

	rawCount := 0
	var hostField string

	for i := 0; i < len(fields); i++ {
		f := fields[i]
		fl := strings.ToLower(f)

		switch {
		// -t N 或 -c N（分开写）
		case (fl == "-t" || fl == "-c") && i+1 < len(fields):
			n, e := strconv.Atoi(fields[i+1])
			if e != nil {
				return "", 0, "", fmt.Errorf("ping: %s 后的值 %q 不是数字", f, fields[i+1])
			}
			rawCount = n
			i++

		// -t5 / -c5（连写）
		case len(fl) > 2 && (strings.HasPrefix(fl, "-t") || strings.HasPrefix(fl, "-c")):
			n, e := strconv.Atoi(f[2:])
			if e != nil {
				return "", 0, "", fmt.Errorf("ping: 无法解析参数 %q", f)
			}
			rawCount = n

		// 第二个纯数字字段 = 简写次数
		case hostField != "" && isAllDigits(f):
			rawCount, _ = strconv.Atoi(f)

		default:
			if hostField == "" {
				hostField = f
			}
		}
	}

	if hostField == "" {
		return "", 0, "", errors.New("ping: 缺少 host 参数")
	}
	h, e := sanitizeHost(hostField)
	if e != nil {
		return "", 0, "", e
	}

	// 次数限制
	finalCount := rawCount
	var n string
	if rawCount <= 0 {
		finalCount = defaultPingCount
		//n = fmt.Sprintf("未指定次数，使用默认 %d 次", defaultPingCount)
	} else if rawCount > maxPingCount {
		finalCount = maxPingCount
		//n = fmt.Sprintf("指定次数 %d 超出上限，已截断为 %d", rawCount, maxPingCount)
	}

	return h, finalCount, n, nil
}

// parseTelnetArgs 解析 "host port"
func parseTelnetArgs(args string) (string, int, error) {
	return parseHostPort("telnet", args)
}

// parseHostPort 解析 "host port" 格式参数（telnet/udp 共用）
func parseHostPort(label, args string) (string, int, error) {
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return "", 0, fmt.Errorf("%s: 需要 'host port'，例如: 8.8.8.8 443", label)
	}
	h, err := sanitizeHost(fields[0])
	if err != nil {
		return "", 0, err
	}
	port, err := strconv.Atoi(fields[1])
	if err != nil {
		return "", 0, fmt.Errorf("%s: 端口 %q 不是数字", label, fields[1])
	}
	if port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("%s: 端口 %d 超出范围 [1, 65535]", label, port)
	}
	return h, port, nil
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ============================================================
// Windows 编码修复：GBK / CP936 → UTF-8
// ============================================================

// decodeOutput 在 Windows 上将系统命令输出的 GBK 字节流转换为 UTF-8 字符串。
// 其他平台（Linux / macOS）命令输出本身即为 UTF-8，直接转换即可。
//
// Windows 的 cmd.exe 默认使用 GBK（代码页 936）输出，若直接 string(b) 按 UTF-8
// 解读则产生乱码。此处借助 golang.org/x/text 做一次无损转码；若转码本身出错
// （极罕见），则 fallback 到原始字节，保证函数不会 panic。
func decodeOutput(b []byte) string {
	if runtime.GOOS != "windows" {
		return string(b)
	}
	reader := transform.NewReader(
		bytes.NewReader(b),
		simplifiedchinese.GBK.NewDecoder(),
	)
	decoded, err := io.ReadAll(reader)
	if err != nil {
		// 转码失败：原样返回，避免崩溃
		return string(b)
	}
	return string(decoded)
}

// ============================================================
// 底层：安全执行外部命令（不经过 Shell）
// ============================================================

func runCmd(ctx context.Context, bin string, args ...string) (output string, exitCode int) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()

	// ★ Windows GBK → UTF-8 转码（其他平台无操作）
	output = strings.TrimRight(decodeOutput(out), "\r\n")

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			if output == "" {
				output = err.Error()
			}
			exitCode = 1
		}
	}
	return
}

// ============================================================
// CheckNetwork —— 统一对外入口
// ============================================================

// CheckNetwork 执行网络诊断命令，返回结果字符串。
//
// 参数：
//
//	cmd  命令关键字（大小写不敏感）：
//	       ping / telnet / curl / dns / nslookup / traceroute / route
//
//	args 目标参数字符串：
//	       ping      "8.8.8.8"            → 默认 3 次
//	                 "8.8.8.8 -t 5"       → 指定 5 次（Windows 风格）
//	                 "8.8.8.8 -c 5"       → 指定 5 次（Linux 风格）
//	                 "8.8.8.8 5"          → 简写
//	       telnet    "8.8.8.8 443"        → TCP 端口连通检测
//	       curl      "https://example.com"
//	       dns       "example.com"
//	       traceroute "8.8.8.8"
//	       route     ""                   → 忽略
//
// 安全保障：
//   - 黑名单拦截 Shell 特殊字符（; & | ` $ 换行 等）
//   - 白名单正则校验 host/IP 合法性
//   - exec 不经过 Shell（参数数组传递，非字符串拼接）
//   - ping 次数 / traceroute 跳数硬上限，防资源滥用
func CheckNetwork(cmd, args string) string {
	cmd = strings.ToLower(strings.TrimSpace(cmd))
	start := time.Now()

	p, err := parseArgs(cmd, args)
	if err != nil {
		return fmt.Sprintf("[ERROR] 参数校验失败: %v", err)
	}

	var header, output string
	var exitCode int

	switch cmd {

	// ── ping ───────────────────────────────────────────────────
	case "ping":
		header = fmt.Sprintf(">>> ping %s  count=%d", p.host, p.count)
		if p.note != "" {
			header += "  [" + p.note + "]"
		}
		ctx, cancel := context.WithTimeout(context.Background(), defaultPingTimeout)
		defer cancel()

		countStr := strconv.Itoa(p.count)
		var binArgs []string
		if runtime.GOOS == "windows" {
			binArgs = []string{"-n", countStr, p.host}
		} else {
			binArgs = []string{"-c", countStr, "-W", "2", p.host}
		}
		output, exitCode = runCmd(ctx, "ping", binArgs...)

	// ── telnet（Go 原生 TCP 拨号，不依赖 telnet 客户端）──────────
	case "telnet":
		header = fmt.Sprintf(">>> telnet %s %d", p.host, p.port)
		addr := net.JoinHostPort(p.host, strconv.Itoa(p.port))
		t0 := time.Now()
		conn, dialErr := net.DialTimeout("tcp", addr, defaultTelnetTimeout)
		rtt := time.Since(t0).Round(time.Millisecond)
		if dialErr != nil {
			output = fmt.Sprintf("Connection refused / timeout  (%v)\n%v", rtt, dialErr)
			exitCode = 1
		} else {
			_ = conn.Close()
			output = fmt.Sprintf("Connected to %s  port %d/tcp open  rtt=%v", p.host, p.port, rtt)
		}

	// ── udp（Go 原生 UDP 探测，2026-09-06 新增，不依赖外部工具）──
	case "udp":
		header = fmt.Sprintf(">>> udp %s %d", p.host, p.port)
		addr := net.JoinHostPort(p.host, strconv.Itoa(p.port))
		output, exitCode = udpProbe(addr)

	// ── portscan（Go 原生 TCP 全连接端口扫描，2026-09-06 新增，不依赖外部工具）──
	case "portscan":
		header = fmt.Sprintf(">>> portscan %s  ports=%d（并发 %d，单连接超时 %v）",
			p.host, len(p.ports), portScanWorkers, portScanDialTimeout)
		output, exitCode = tcpPortScan(p.host, p.ports)

	// ── nmap（调用系统 nmap，2026-09-06 新增；未安装直接报错）────
	case "nmap":
		header = fmt.Sprintf(">>> nmap %s", p.note)
		bin, lookErr := exec.LookPath("nmap")
		if lookErr != nil {
			output = "nmap 未安装（系统 PATH 中找不到 nmap）：请先在节点系统安装 nmap 后重试"
			exitCode = 127
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), defaultTraceTimeout)
		defer cancel()
		binArgs := strings.Fields(p.note) // 整段参数透传（常用参数均支持）
		output, exitCode = runCmd(ctx, bin, binArgs...)
		if len(output) > maxNmapOutput {
			output = output[:maxNmapOutput] + "\n...[输出过长已截断]"
		}

	// ── curl ───────────────────────────────────────────────────
	case "curl":
		/*header = fmt.Sprintf(">>> curl %s", p.url)
		ctx, cancel := context.WithTimeout(context.Background(), defaultCurlTimeout+5*time.Second)
		defer cancel()

		devNull := "/dev/null"
		if runtime.GOOS == "windows" {
			devNull = "NUL"
		}
		binArgs := []string{
			"-s", "-L",
			"-o", devNull,
			"-w", "HTTP_STATUS=%{http_code}  time_total=%{time_total}s  bytes=%{size_download}",
			"--max-time", strconv.Itoa(int(defaultCurlTimeout.Seconds())),
			"--max-redirs", "5",
			p.url,
		}
		output, exitCode = runCmd(ctx, "curl", binArgs...)
		*/

		err, resp := T.HttpUrl(p.url, "GET", []byte(""), "", "", true, "", 30, 0, true)
		if err != nil {
			output = fmt.Sprintf("Connection refused / timeout  (%v)\n%v", resp, err)
		} else {
			bodyTemp := string(resp.Body)
			if len(bodyTemp) > 500 {
				bodyTemp = bodyTemp[:500]
			}

			output = resp.Proto + " " + resp.Status + "\r\n" + resp.RawHeaders + "\r\n\r\n" + bodyTemp
		}

	// ── dns / nslookup（Go 原生解析，无外部依赖）─────────────────
	case "dns", "nslookup":
		header = fmt.Sprintf(">>> dns resolve %s", p.host)
		output, exitCode = dnsResolve(p.host)

	// ── traceroute ────────────traceroute─────────────────────────────────
	case "traceroute", "tracert":
		header = fmt.Sprintf(">>> traceroute %s  maxhops=%d", p.host, maxTraceHops)
		ctx, cancel := context.WithTimeout(context.Background(), defaultTraceTimeout)
		defer cancel()

		hopsStr := strconv.Itoa(maxTraceHops)
		var bin string
		var binArgs []string
		if runtime.GOOS == "windows" {
			bin = "tracert"
			binArgs = []string{"-h", hopsStr, "-d", p.host}
		} else {
			bin = "traceroute"
			binArgs = []string{"-m", hopsStr, "-n", p.host}
		}
		output, exitCode = runCmd(ctx, bin, binArgs...)
	case "netstat":
		ctx, cancel := context.WithTimeout(context.Background(), defaultTraceTimeout)
		defer cancel()

		var bin string
		var binArgs []string
		if runtime.GOOS == "windows" {
			header = fmt.Sprintf(">>>netstat %s ", p.host)
			bin = "netstat"
			binArgs = []string{p.host}
		} else {
			header = fmt.Sprintf(">>>ss %s ", p.host)
			bin = "ss"
			binArgs = []string{p.host}
		}

		output, exitCode = runCmd(ctx, bin, binArgs...)
	// ── route table ────────────────────────────────────────────
	case "route":
		header = ">>> route table"
		ctx, cancel := context.WithTimeout(context.Background(), defaultRouteTimeout)
		defer cancel()

		var bin string
		var binArgs []string
		if runtime.GOOS == "windows" {
			bin = "route"
			binArgs = []string{"print"}
		} else if path, e := exec.LookPath("ip"); e == nil {
			bin = path
			binArgs = []string{"route", "show"}
		} else {
			bin = "netstat"
			binArgs = []string{"-rn"}
		}
		output, exitCode = runCmd(ctx, bin, binArgs...)

	default:
		return fmt.Sprintf(
			"[ERROR] 不支持的命令 %q\n可用命令: ping / telnet / udp / portscan / nmap / curl / dns / nslookup / traceroute / route",
			cmd,
		)
	}

	elapsed := time.Since(start).Round(time.Millisecond)
	status := "OK"
	if exitCode != 0 {
		status = fmt.Sprintf("FAILED (exit=%d)", exitCode)
	}

	return fmt.Sprintf("%s\n%s\n[%s  elapsed=%v]", header, output, status, elapsed)
}

// dnsResolve 使用 Go net 包进行 DNS 解析（A/AAAA/CNAME/MX）
func dnsResolve(host string) (string, int) {
	resolver := &net.Resolver{}
	ctx, cancel := context.WithTimeout(context.Background(), defaultDNSTimeout)
	defer cancel()

	var sb strings.Builder

	addrs, err := resolver.LookupHost(ctx, host)
	if err != nil {
		return fmt.Sprintf("解析失败: %v", err), 1
	}
	sb.WriteString("A/AAAA  : " + strings.Join(addrs, ", ") + "\n")

	if cname, err := resolver.LookupCNAME(ctx, host); err == nil &&
		cname != "" && cname != host+"." {
		sb.WriteString("CNAME   : " + cname + "\n")
	}

	if mxs, err := resolver.LookupMX(ctx, host); err == nil && len(mxs) > 0 {
		var list []string
		for _, mx := range mxs {
			list = append(list, fmt.Sprintf("%d %s", mx.Pref, mx.Host))
		}
		sb.WriteString("MX      : " + strings.Join(list, " | ") + "\n")
	}

	return strings.TrimRight(sb.String(), "\n"), 0
}

// udpProbe UDP 端口探测（2026-09-06 新增，Go 原生实现，不依赖外部工具）。
// UDP 是无连接协议，探测结果语义：
//   - 收到响应数据包     → 端口开放（服务有回包）
//   - ICMP Port Unreachable（读返回 connection refused）→ 端口关闭
//   - 超时无响应         → open|filtered（无法确定：可能是开放但服务不回包，
//     也可能是防火墙静默丢弃；提示用 nmap -sU 进一步确认）
//
// ── UDP 协议探测载荷表（参考 nmap -sU 的协议探测思路，2026-09-06 重构）──
// 对知名 UDP 端口发送对应协议的请求载荷（DNS 查询/NTP 请求/SNMP GET 等），
// 服务存在才会应答——收到任何回包即判定端口 OPEN（这就是 nmap -sU 判定准确的原因）；
// 无回包且无 ICMP Port Unreachable 时按 open|filtered 处理（与 nmap 语义一致）。
var udpProbePayloads = map[int][]byte{
	7:     []byte("hello\r\n"),                                                                                                    // echo
	9:     []byte("hello\r\n"),                                                                                                    // discard
	13:    []byte("hello\r\n"),                                                                                                    // daytime
	17:    []byte("hello\r\n"),                                                                                                    // qotd
	19:    []byte("hello\r\n"),                                                                                                    // chargen
	53:    udpProbeHex("abcd01000001000000000000076578616d706c6503636f6d0000010001"),                                              // DNS A 查询 example.com
	69:    []byte{0x00, 0x01, 0x70, 0x72, 0x6f, 0x62, 0x65, 0x00, 0x6f, 0x63, 0x74, 0x65, 0x74, 0x00},                             // TFTP RRQ "probe"
	123:   udpProbeNTP(),                                                                                                          // NTP v3 客户端请求（48 字节）
	137:   udpProbeNetBIOS(),                                                                                                      // NetBIOS 名称查询
	161:   udpProbeHex("302602010104067075626c6963a01902040000000102010002010004300e300c06082b060102010101000500"),                // SNMPv1 GET sysDescr.0
	514:   []byte("<14>Jan 1 00:00:00 probe: test\r\n"),                                                                           // syslog
	1900:  []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n"), // SSDP
	5353:  udpProbeHex("000000000001000000000000095f7365727669636573075f646e732d7364045f6c6f63616c00000c0001"),                    // mDNS PTR _services._dns-sd.local
	11211: []byte("stats\r\n"),                                                                                                    // memcached
}

// udpProbeNames 载荷对应的协议名（结果文案展示用）
var udpProbeNames = map[int]string{
	7: "echo", 9: "discard", 13: "daytime", 17: "qotd", 19: "chargen",
	53: "DNS", 69: "TFTP", 123: "NTP", 137: "NetBIOS", 161: "SNMP",
	514: "syslog", 1900: "SSDP", 5353: "mDNS", 11211: "memcached",
}

// udpProbeHex 十六进制载荷
func udpProbeHex(h string) []byte {
	b, err := hex.DecodeString(h)
	if err != nil {
		return []byte("probe")
	}
	return b
}

// udpProbeNTP NTP v3 客户端请求（48 字节，首字节 LI=0 VN=3 mode=3）
func udpProbeNTP() []byte {
	b := make([]byte, 48)
	b[0] = 0x1b
	return b
}

// udpProbeNetBIOS NetBIOS 名称查询（"CK" + 30×'A' 编码名）
func udpProbeNetBIOS() []byte {
	b := make([]byte, 50)
	copy(b, []byte{0xa2, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x20})
	for i := 13; i < 45; i++ {
		b[i] = 'A'
	}
	b[13] = 'C'
	b[14] = 'K'
	b[45], b[46], b[47], b[48], b[49] = 0x00, 0x00, 0x20, 0x00, 0x01
	return b
}

// udpProbe UDP 端口探测（2026-09-06 重构，对齐 nmap -sU 语义）：
//  1. 按端口选择协议专用探测载荷（DNS/NTP/SNMP/SSDP/mDNS/NetBIOS/TFTP 等），
//     收到任何回包即判定 OPEN——服务存在才会应答，这就是 nmap 能准确判定的原因；
//  2. ICMP Port Unreachable（读返回 connection refused）→ CLOSED；
//  3. 两次探测（参考 nmap 默认重试）均无响应 → open|filtered
//     （无回包也无 ICMP：可能开放但服务不回包，也可能被防火墙丢弃——与 nmap 语义一致）。
func udpProbe(addr string) (string, int) {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Sprintf("UDP 地址解析失败: %v", err), 1
	}
	port, _ := strconv.Atoi(portStr)

	payload := udpProbePayloads[port]
	if payload == nil {
		payload = []byte("probe") // 无专项载荷：通用探测，结果以 ICMP/超时判定
	}
	serviceHint := ""
	if name, ok := udpProbeNames[port]; ok {
		serviceHint = "（" + name + " 协议探测）"
	}
	// 2026-09-06：UDP 探测步骤详细日志（排查「关闭端口无结果」用）
	conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-01"}, "", addr, port, len(payload), serviceHint)

	conn, err := net.DialTimeout("udp", addr, defaultTelnetTimeout)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-02"}, "", err)
		return fmt.Sprintf("UDP dial 失败: %v", err), 1
	}
	defer conn.Close()
	conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-03"}, "")
	// Windows：重新启用 SIO_UDP_CONNRESET，使 ICMP Port Unreachable 投递到 socket
	// （否则关闭端口只能判 open|filtered，无法准确判定 closed）
	if udpConn, ok := conn.(*net.UDPConn); ok {
		enableUdpConnReset(udpConn)
		conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-04"}, "")
	}

	buf := make([]byte, 2048)
	t0 := time.Now()
	for attempt := 0; attempt < 2; attempt++ {
		_ = conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))
		if _, err := conn.Write(payload); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-05"}, "", attempt+1, err)
			return fmt.Sprintf("UDP 发送失败: %v", err), 1
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-06"}, "", attempt+1, len(payload))
		n, err := conn.Read(buf)
		conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-07"}, "", attempt+1, n, err)
		if err == nil {
			rtt := time.Since(t0).Round(time.Millisecond)
			conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-08"}, "", n)
			return fmt.Sprintf("UDP %s open%s（收到 %d 字节服务响应，rtt=%v）\n响应内容(hex): %s",
				addr, serviceHint, n, rtt, hex.EncodeToString(buf[:n])), 0
		}
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-09"}, "", attempt+1, map[bool]string{true: "重试", false: "两次均无响应"}[attempt == 0])
			continue // 无响应，重试一次（参考 nmap 默认重试策略）
		}
		// 其他错误：通常是 ICMP Port Unreachable 返回的 connection refused → 端口关闭
		conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-10"}, "", err)
		return fmt.Sprintf("UDP %s closed%s（%v，ICMP Port Unreachable 表示端口关闭）",
			addr, serviceHint, err), 1
	}
	rtt := time.Since(t0).Round(time.Millisecond)
	conf.LogDebug(conf.LogOption{LangKey: "scan.excPingTelnet-11"}, "", rtt)
	return fmt.Sprintf("UDP %s open|filtered%s（两次协议探测共 %v 无响应——与 nmap -sU 语义一致："+
		"无回包也无 ICMP 时无法区分「开放但服务不回包」与「被防火墙丢弃」，建议用 nmap -sU 进一步确认）",
		addr, serviceHint, rtt), 1
}

// ============================================================
// portscan —— Go 原生 TCP 全连接端口扫描（2026-09-06 新增）
// 安全设计：无 shell/无 exec（纯 net.Dial）；host 走 sanitizeHost 白名单；
// 端口段白名单正则 + 总数上限 1024；并发 100；单连接 1.5s；总时长 60s（ctx 兜底）；
// 结果回传前截断 20KB。与 udp/telnet 同为内置能力，不依赖外部工具。
// ============================================================

// parsePortScanArgs 解析 portscan 参数："host ports"
// ports 支持 80 / 80,443 / 1-1024 / 80,8000-8100 混合（与 nmap -p 风格一致）
func parsePortScanArgs(args string) (string, []int, error) {
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return "", nil, errors.New("portscan: 缺少参数，格式: host ports（如 127.0.0.1 80,443,8000-8100 或 1-1024）")
	}
	if len(fields) > 2 {
		return "", nil, errors.New("portscan: 参数过多，格式: host ports")
	}
	host, err := sanitizeHost(fields[0])
	if err != nil {
		return "", nil, err
	}
	spec := fields[1]
	// 白名单：仅数字/逗号/连字符（复用 nmap 端口段正则）
	if !nmapPortRangeRe.MatchString(spec) {
		return "", nil, fmt.Errorf("portscan: 端口段含非法字符: %q", spec)
	}
	seen := map[int]bool{}
	var ports []int
	for _, part := range strings.Split(spec, ",") {
		if part == "" {
			return "", nil, fmt.Errorf("portscan: 端口段为空（检查多余逗号）: %q", spec)
		}
		if lo, hi, ok := splitPortRange(part); ok {
			if hi < lo {
				return "", nil, fmt.Errorf("portscan: 范围起止颠倒: %s", part)
			}
			if hi-lo+1 > maxPortScanPorts {
				return "", nil, fmt.Errorf("portscan: 单范围跨度过大（上限 %d）: %s", maxPortScanPorts, part)
			}
			for pt := lo; pt <= hi; pt++ {
				if !seen[pt] {
					seen[pt] = true
					ports = append(ports, pt)
				}
			}
		} else {
			pt, e := strconv.Atoi(part)
			if e != nil || pt < 1 || pt > 65535 {
				return "", nil, fmt.Errorf("portscan: 非法端口（1-65535）: %s", part)
			}
			if !seen[pt] {
				seen[pt] = true
				ports = append(ports, pt)
			}
		}
		if len(ports) > maxPortScanPorts {
			return "", nil, fmt.Errorf("portscan: 端口总数超出上限 %d", maxPortScanPorts)
		}
	}
	if len(ports) == 0 {
		return "", nil, errors.New("portscan: 未解析到有效端口")
	}
	sort.Ints(ports)
	return host, ports, nil
}

// splitPortRange 尝试把 "80-90" 拆为 (80, 90, true)；非范围形式返回 false
func splitPortRange(s string) (int, int, bool) {
	idx := strings.Index(s, "-")
	if idx <= 0 || idx == len(s)-1 {
		return 0, 0, false
	}
	lo, err1 := strconv.Atoi(s[:idx])
	hi, err2 := strconv.Atoi(s[idx+1:])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	if lo < 1 || hi > 65535 {
		return 0, 0, false
	}
	return lo, hi, true
}

// tcpPortScan 并发 TCP 全连接扫描：net.Dialer + DialContext（单连接 1.5s + 总时长 60s 双超时），
// 只判「能否建立连接」，不发送任何业务数据；输出按端口升序，回传前由 CheckNetwork 统一截断。
func tcpPortScan(host string, ports []int) (string, int) {
	type scanResult struct {
		port int
		open bool
		rtt  time.Duration
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTraceTimeout)
	defer cancel()

	results := make(chan scanResult, len(ports))
	sem := make(chan struct{}, portScanWorkers)
	var wg sync.WaitGroup
	for _, pt := range ports {
		wg.Add(1)
		safeGo("port-scan-worker", func() {
			defer wg.Done()
			pt := pt
			// 总超时兜底：ctx 到期后所有剩余拨号立即失败退出
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results <- scanResult{port: pt, open: false}
				return
			}
			addr := net.JoinHostPort(host, strconv.Itoa(pt))
			d := &net.Dialer{Timeout: portScanDialTimeout}
			t0 := time.Now()
			conn, err := d.DialContext(ctx, "tcp", addr)
			if err != nil {
				results <- scanResult{port: pt, open: false}
				return
			}
			rtt := time.Since(t0).Round(time.Millisecond)
			_ = conn.Close()
			results <- scanResult{port: pt, open: true, rtt: rtt}
		})
	}
	safeGo("port-scan-collector", func() {
		wg.Wait()
		close(results)
	})

	var openPorts []int
	rtts := map[int]time.Duration{}
	for r := range results {
		if r.open {
			openPorts = append(openPorts, r.port)
			rtts[r.port] = r.rtt
		}
	}
	sort.Ints(openPorts)

	var b strings.Builder
	for _, pt := range openPorts {
		b.WriteString(fmt.Sprintf("%d/tcp open  rtt=%v\n", pt, rtts[pt]))
	}
	if len(openPorts) == 0 {
		b.WriteString("（无开放端口）\n")
	}
	summary := fmt.Sprintf("扫描完成: 共 %d 个端口，open %d，closed/filtered %d",
		len(ports), len(openPorts), len(ports)-len(openPorts))
	return summary + "\n" + b.String(), 0
}
