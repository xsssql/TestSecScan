package scanFun

// ============================================================================
// HostScanProbe.go —— 组件协议解析探针引擎（2026-10-24，主机漏洞模板）
//
// 单次探测 probeHostOnce：按模板 HostProbe 配置执行「连接（TCP/TLS/UDP）→ 多轮发包
// 步骤链（发送→读→Wait 续发条件）→ 拼接响应 → Identify 组件确认 → VersionExtract
// 版本提取」。两类消费方共用：
//   · scanFun/HostScan.go 主机扫描执行器（组件探测阶段 + UDP 段）；
//   · scan/TestHostProbe 指令（GUI「协议解析 > 测试」按钮，单发实测 + CVE 规则预演）。
//
// 能力边界：
//   · TCP：明文 / TLS（auto=先 TLS 握手失败回退明文；tls=强制；plain=强制明文）；
//   · UDP：DialUDP 伪连接直发（按模板建议端口，不做 UDP 端口扫描）；
//   · SSH 方言（2026-11-07）：步骤链含 SSHUser/SSHPassword/SSHRepeat/SSHExpect/SSHExec 时
//     由 probeHostOnceSSH 接管——SSH 握手后在加密通道内按模板脚本逐次密码认证 + exec 旁证，
//     认证结果记为 "SSH-AUTH:accepted/denied/skipped" 文本（见 HostScanProbeSSH.go）；
//   · 响应拼接：各步骤响应按序拼接后整体匹配 Identify/VersionExtract（RE2 对原始字节）；
//   · 原始字节链全程只读探测（不发任何写操作指令）；单步响应 8KB / 拼接 16KB（读到静默，
//     2026-10-26 重设计）。SSH 方言是主动认证探测（模板数据驱动，属例外并受护栏约束）。
// ============================================================================

import (
	"bytes"
	"crypto/tls"
	"encoding/hex"
	"net"
	"regexp"
	"sort"
	"strconv"
	"time"

	"encoding/json"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	"strings"
)

// probe 默认参数（2026-10-26 多步引擎重设计：读到静默 + 步前延迟 + 更大响应上限）
const (
	hostProbeDefaultReadTimeoutSec = 2
	// hostProbeStepMaxBytes 单步响应上限：TCP 分段/多行协议（EHLO、FTP 多行、MySQL 握手+命令）
	// 的完整响应常超旧值 2KB，截断会让 Wait/正则匹配断在半截
	hostProbeStepMaxBytes = 8192
	// hostProbeTotalMaxBytes 全链拼接上限（Identify/VersionExtract 的匹配输入 / 测试回显 RawHex）
	hostProbeTotalMaxBytes = 16384
	// hostProbeIdleWindow 静默窗口：首段数据到达后，窗口内无新数据即认为本步读完。
	// 取值权衡：比分步协议的回包间隔宽（慢服务器也收全），又不过分拖慢扫描吞吐
	//（每步最多多等一个窗口，对端口级并发可忽略）。
	hostProbeIdleWindow = 400 * time.Millisecond
	// hostProbeMaxStepDelayMs 步前延迟上限（防模板写个超长延迟把扫描挂死）
	hostProbeMaxStepDelayMs = 5000
	hostProbeDialTimeout    = 3 * time.Second
)

// ProbeOutcome 一次组件探测的结构化结果。
type ProbeOutcome struct {
	OK            bool   // 连接（含 TLS/UDP 伪连接）成功
	Network       string // 实际网络层 tcp/udp
	TLSUsed       bool
	Raw           []byte   // 全部步骤响应拼接（截断）
	StepResps     [][]byte // 各步骤响应（按步，2026-10-25；测试回显/按步匹配数据源）
	StepElapsedMs []int    // 各步骤耗时毫秒（与 StepResps 同序同长，2026-10-26）
	Identified    bool     // Identify 正则命中
	Component     string
	Version       string
	Err           string
}

// hostComponentTemplates 返回当前启用的主机组件模板（ScanCategory=host 且 HostProbe 非空）。
// 数据源用 POC.GoPoc（节点全量内存 POC 库——AddZipVuln/SyncPocOnce 注册处，Web 扫描同源）。
// ⚠️ 2026-10-26 根修 1：原先读 POC.YamlPoc——该 map 在节点侧**没有任何写入点**（同步链路注册的
// 是 GoPoc），恒为空 ⇒ 主机扫描的组件探测自 2026-10-24 上线以来在任务链路从未执行过
// （GUI「测试」按钮可用是因探针对象由请求直传，不经此缓存）。
// ⚠️ 2026-10-26 根修 2：排序确定性——map 迭代随机，原先同一端口每次扫描认领的模板可能不同；
// 且通用模板（ServiceName=http，GET / 对一切 HTTP 服务都响应）必须**殿后**，否则会抢占
// elasticsearch/grafana 等专属 HTTP 组件模板（实测：ES 9200 被 http 模板认领，ES 规则漏判）。
// 排序规则：非 http 模板按 VulnIde 字典序优先，http 兜底模板最后。
func hostComponentTemplates() (tcpTpls, udpTpls []conf.VulnFormYaml) {
	conf.LTask.Lock()
	for _, p := range conf.GConf.POC.GoPoc {
		if !p.Enabled || p.HostProbe == nil {
			continue
		}
		if p.ScanCategory != conf.ScanCategoryHost {
			continue
		}
		if p.HostProbe.Network == conf.HostProbeNetUDP {
			udpTpls = append(udpTpls, p)
		} else {
			tcpTpls = append(tcpTpls, p)
		}
	}
	conf.LTask.Unlock()
	sort.SliceStable(tcpTpls, func(i, j int) bool {
		gi, gj := tcpTpls[i].HostProbe.ServiceName == "http", tcpTpls[j].HostProbe.ServiceName == "http"
		if gi != gj {
			return gj // http 通用模板排最后（专属模板优先认领）
		}
		return tcpTpls[i].VulnIde < tcpTpls[j].VulnIde
	})
	sort.SliceStable(udpTpls, func(i, j int) bool { return udpTpls[i].VulnIde < udpTpls[j].VulnIde })
	return
}

// probeHostOnce 对 host:port 执行一次组件探针（步骤链全流程）。
func probeHostOnce(host string, port int, probe *conf.HostProbe) ProbeOutcome {
	out := ProbeOutcome{Network: probeNetworkOf(probe)}
	if port <= 0 || port > 65535 {
		out.Err = "端口非法: " + strconv.Itoa(port)
		return out
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	// SSH 方言（2026-11-07）：步骤链含 SSH 认证/exec 步时由专用引擎接管（版本横幅 →
	// x/crypto/ssh 握手 → 同连接密码认证脚本 → exec 旁证），见 HostScanProbeSSH.go。
	if probeHasSSHSteps(probe) {
		return probeHostOnceSSH(host, port, probe)
	}

	// ── 连接（TCP/TLS/UDP）──
	var conn net.Conn
	switch out.Network {
	case conf.HostProbeNetUDP:
		c, err := net.DialTimeout("udp", addr, hostProbeDialTimeout)
		if err != nil {
			out.Err = "UDP 连接失败: " + err.Error()
			return out
		}
		conn = c
	default: // TCP（含 TLS）
		plain, err := net.DialTimeout("tcp", addr, hostProbeDialTimeout)
		if err != nil {
			out.Err = "TCP 连接失败: " + err.Error()
			return out
		}
		conn, out.TLSUsed, out.Err = probeWrapTLS(plain, host, probe.TLSMode)
		if conn == nil {
			return out
		}
	}
	defer conn.Close()
	out.OK = true

	// ── 步骤链（2026-10-26 重设计）：步前延迟 → 发送 → 读到静默 → Wait 续发条件 ──
	steps := probe.Steps
	if len(steps) == 0 {
		steps = []conf.HostProbeStep{{}} // 零步退化：只读 banner
	}
	var joined []byte
	stepResps := make([][]byte, 0, len(steps))
	stepElapsed := make([]int, 0, len(steps))
	for i, st := range steps {
		start := time.Now()
		// 步前延迟：适配服务器处理节奏（如 SMTP 分步、认证challenge），钳制上限防挂死
		if d := st.DelayMs; d > 0 {
			if d > hostProbeMaxStepDelayMs {
				d = hostProbeMaxStepDelayMs
			}
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
		if send := decodeHexOrEmpty(st.SendHex); len(send) > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(hostProbeDialTimeout))
			if _, err := conn.Write(send); err != nil {
				out.Err = "第 " + strconv.Itoa(i+1) + " 步发送失败: " + err.Error()
				stepResps = append(stepResps, nil)
				stepElapsed = append(stepElapsed, int(time.Since(start).Milliseconds()))
				break
			}
		}
		timeoutSec := st.ReadTimeout
		if timeoutSec <= 0 {
			timeoutSec = hostProbeDefaultReadTimeoutSec
		}
		resp := probeReadUntilIdle(conn, time.Duration(timeoutSec)*time.Second, hostProbeStepMaxBytes)
		stepResps = append(stepResps, resp)
		stepElapsed = append(stepElapsed, int(time.Since(start).Milliseconds()))
		joined = append(joined, resp...)
		if len(joined) > hostProbeTotalMaxBytes {
			joined = joined[:hostProbeTotalMaxBytes]
		}
		// Wait 续发条件：非空且不匹配**本步完整响应** → 终止链（后续步骤不发）。
		// 2026-10-26 起匹配对象是"读到静默"的完整拼接——半截响应不再误断链
		if st.Wait != "" {
			re, err := compileProbeRegex(st.Wait)
			if err != nil {
				out.Err = "Wait 正则非法: " + err.Error()
				break
			}
			if !re.MatchString(probeLatin1(resp)) {
				break // 回包不含关键内容：协议不符或服务器不续答，安静终止
			}
		}
	}
	out.Raw = joined
	out.StepResps = stepResps
	out.StepElapsedMs = stepElapsed

	// ── Identify / VersionExtract（匹配范围按 Step 配置：0=拼接；N=第 N 步响应）──
	identifyTarget := probeMatchTarget(joined, stepResps, probe.IdentifyStep)
	if probe.Identify != "" {
		if re, err := compileProbeRegex(probe.Identify); err != nil {
			out.Err = "Identify 正则非法: " + err.Error()
		} else if re.MatchString(probeLatin1(identifyTarget)) {
			out.Identified = true
			out.Component = probe.ServiceName
		}
	} else {
		// 无确认正则：视为命中（信任 SendHex 探针特异性）
		out.Identified = len(joined) > 0
		out.Component = probe.ServiceName
	}
	if out.Identified && probe.VersionExtract != "" {
		if re, err := compileProbeRegex(probe.VersionExtract); err == nil {
			target := probeMatchTarget(joined, stepResps, probe.VersionStep)
			if m := re.FindStringSubmatch(probeLatin1(target)); len(m) >= 2 {
				out.Version = string(m[1])
			}
		}
	}
	return out
}

// probeMatchTarget 按步选择正则匹配的响应范围：step<=0 或越界 → 全部拼接（宽容回退，
// 兼容旧模板与 GUI 越界配置）；N → 第 N 步响应（1 起）。
func probeMatchTarget(joined []byte, stepResps [][]byte, step int) []byte {
	if step <= 0 || step > len(stepResps) {
		return joined
	}
	return stepResps[step-1]
}

// compileProbeRegex 编译探针正则（字节级语义，Latin-1 视图）：Go regexp 不接受非 UTF-8 的
// pattern，而协议解析要对**原始字节**匹配。做法：pattern 中 ≥0x80 的 \xHH 展开为 rune(v)
// 的 UTF-8 编码；匹配输入同样做 Latin-1 重编码（probeLatin1）——每个原始字节对应一个 rune，
// 字节序完全保序，匹配语义严格等价按字节匹配（模板作者按直觉写 \xab 即匹配字节 0xab）。
func compileProbeRegex(pat string) (*regexp.Regexp, error) {
	var b bytes.Buffer
	for i := 0; i < len(pat); i++ {
		if pat[i] == 0x5c && i+3 < len(pat) && (pat[i+1] == 'x' || pat[i+1] == 'X') && isHexByte(pat[i+2], pat[i+3]) {
			v := hexVal(pat[i+2])<<4 | hexVal(pat[i+3])
			if v >= 0x80 {
				b.WriteString(string(rune(v)))
				i += 3
				continue
			}
		}
		b.WriteByte(pat[i])
	}
	return regexp.Compile(b.String())
}

// probeLatin1 原始字节 → Latin-1 视图字符串（每字节一个 rune，与 compileProbeRegex 的
// pattern 处理配套；提取出的捕获组均为 ASCII 时无损）。
func probeLatin1(raw []byte) string {
	var sb strings.Builder
	sb.Grow(len(raw))
	for _, c := range raw {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

func isHexByte(a, b byte) bool { return hexVal(a) >= 0 && hexVal(b) >= 0 }

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// probeNetworkOf 网络层归一（空/未知=tcp）。
func probeNetworkOf(p *conf.HostProbe) string {
	if p != nil && p.Network == conf.HostProbeNetUDP {
		return conf.HostProbeNetUDP
	}
	return conf.HostProbeNetTCP
}

// probeWrapTLS 按 TLSMode 包装 TCP 连接。auto=先 TLS 失败回退明文；tls=强制；plain/空=明文。
//
// ⚠️ auto 回退**必须重新建连**（2026-10-25 根修）：TLS 握手已把 ClientHello 写给对端，
// 且对端在 TCP 建连时下发的 banner（mysql/ftp 等明文服务）已被 tls 层当握手数据消费——
// 复用该连接后续步骤链什么都读不到（真机实测：auto 模式探 127.0.0.1:3306 无任何响应）。
func probeWrapTLS(plain net.Conn, host, mode string) (net.Conn, bool, string) {
	wantTLS := mode == conf.HostProbeTLSTLS
	tryTLS := wantTLS || mode == "" || mode == conf.HostProbeTLSAuto
	if !tryTLS {
		return plain, false, ""
	}
	tlsConn := tls.Client(plain, &tls.Config{
		InsecureSkipVerify: true, // 探测场景只读握手，不校验证书
		ServerName:         host,
	})
	_ = tlsConn.SetDeadline(time.Now().Add(hostProbeDialTimeout))
	if err := tlsConn.Handshake(); err != nil {
		if wantTLS {
			_ = plain.Close()
			return nil, false, "TLS 握手失败: " + err.Error()
		}
		// auto：关闭被污染的连接，按原地址重新拨一条干净的明文连接
		addr := plain.RemoteAddr().String()
		_ = plain.Close()
		fresh, derr := net.DialTimeout("tcp", addr, hostProbeDialTimeout)
		if derr != nil {
			return nil, false, "明文回退重连失败: " + derr.Error()
		}
		return fresh, false, ""
	}
	_ = tlsConn.SetDeadline(time.Time{})
	return tlsConn, true, ""
}

// probeReadUntilIdle 分步读取（2026-10-26 重设计，替代单次 Read 的 probeReadResponse）：
// TCP 是字节流，服务器常把一步响应拆成多个 segment、多行协议逐行回——单次 Read 只能拿到
// 半截，Wait/正则匹配就断了。这里循环读：**首段未到时等满步读超时**（服务器可能慢），
// 收到数据后改用**静默窗口**（hostProbeIdleWindow）——窗口内无新数据即认为本步读完；
// 累计到 maxBytes 或步读超时同样结束。对 UDP 伪连接同样适用（每次 Read 一个数据报，
// 多包响应也能拼全）。
func probeReadUntilIdle(conn net.Conn, readTimeout time.Duration, maxBytes int) []byte {
	deadline := time.Now().Add(readTimeout)
	out := make([]byte, 0, 1024)
	buf := make([]byte, 4096)
	for len(out) < maxBytes {
		remain := time.Until(deadline)
		if remain <= 0 {
			return out
		}
		wait := hostProbeIdleWindow
		if len(out) == 0 && remain > wait {
			wait = remain // 首段未到：等满步读超时（"服务器不回包"场景保持原语义）
		}
		if remain < wait {
			wait = remain // 永不越过步读超时
		}
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		n, err := conn.Read(buf)
		if n > 0 {
			take := n
			if len(out)+take > maxBytes {
				take = maxBytes - len(out)
			}
			out = append(out, buf[:take]...)
		}
		if err != nil {
			return out // 静默窗口到期 / 对端关闭：本步读取结束
		}
	}
	return out
}

// decodeHexOrEmpty hex 字符串解码（非法/空返回空切片，调用方按"不发"处理）。
func decodeHexOrEmpty(s string) []byte {
	s = trimSpaceAll(s)
	if s == "" {
		return nil
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}

// trimSpaceAll 去全部空白（hex 输入常带换行/空格分组）。
func trimSpaceAll(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// printablePreview 原始字节的可打印预览（去控制字符，保留 \r\n\t；测试回显用）。
func printablePreview(raw []byte) string {
	var b bytes.Buffer
	for _, c := range raw {
		switch {
		case c == '\n' || c == '\r' || c == '\t':
			b.WriteByte(c)
		case c < 32 || c == 127:
			b.WriteByte('.')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// hostProbeTestRun 执行 GUI「测试」请求：单次探测 + CVE 规则预演。
func hostProbeTestRun(req conf.HostProbeTestReq) conf.HostProbeTestResult {
	out := probeHostOnce(req.Host, req.Port, &req.Probe)
	res := conf.HostProbeTestResult{
		OK: out.OK, Network: out.Network, TLSUsed: out.TLSUsed,
		Identified: out.Identified, Component: out.Component, Version: out.Version,
		RawHex: hex.EncodeToString(out.Raw), RawText: printablePreview(out.Raw),
		Err: out.Err,
	}
	// 分步响应回显（GUI 逐步 Hex 展示 + 选中生成正则的数据源；2026-10-26 附带每步耗时）
	for i, b := range out.StepResps {
		elapsed := 0
		if i < len(out.StepElapsedMs) {
			elapsed = out.StepElapsedMs[i]
		}
		res.StepResps = append(res.StepResps, conf.HostProbeStepResp{
			Index: i + 1, Hex: hex.EncodeToString(b), Text: printablePreview(b), ElapsedMs: elapsed,
		})
	}
	if len(res.RawHex) > hostProbeTotalMaxBytes*2 {
		res.RawHex = res.RawHex[:hostProbeTotalMaxBytes*2]
	}
	// CVE 规则预演（2026-10-26 口径对齐 matchHostCveRules）：无区间规则 = 识别+Match 命中即命中
	// （"组件存在即漏洞"——UNAUTH 类）；带区间规则才做版本区间判定（版本取不到不命中，保守不变）。
	// 此前把无区间规则也送进 VersionInRange：空版本恒 false → 预演永不命中而任务扫描会命中，误导排查。
	for _, r := range req.Rules {
		matchOK := r.Match == ""
		if !matchOK {
			if re, err := compileProbeRegex(r.Match); err == nil {
				matchOK = re.MatchString(probeLatin1(out.Raw))
			}
		}
		hit := out.Identified && matchOK
		if r.MinVer != "" || r.MaxVer != "" {
			hit = hit && scanVuln.VersionInRange(out.Version, r.MinVer, r.MaxVer)
		}
		res.RuleHits = append(res.RuleHits, conf.HostProbeRuleHit{
			CVEId: r.CVEId,
			Hit:   hit,
		})
	}
	return res
}

// hostProbeTestCmd 处理 scan/TestHostProbe：实测探针并把结果回控制器。
// 回信地址：控制器转发时把发起 GUI 的 UUID 放在 Command4Str（帧语义"回信给谁"）带过来，
// 这里必须用它作为回包的 command3（最终目标）。2026-10-25 根修：曾错用 Command3Str——
// 节点收到的 Command3Str 是控制器派单时的**本节点 UUID**，原样回填后控制器按它转发
// ToGuiVueData 又路由回扫描节点，结果被静默丢弃，GUI 永远收不到实测回包（界面表现为
// 点「测试」后毫无反应，15s 才解除按钮禁用）。
func hostProbeTestCmd(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.HostProbeTestReq
	// 2026-10-31 组件名不再必填（控制器同步放开）：用户实测时可能还不知道目标是什么组件；
	// ServiceName 只影响回显的 Component 字段，空值时识别/版本逻辑本就按空串处理。
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || req.Host == "" || req.Port <= 0 {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.HostScan-15"}, "", err)
		return
	}
	res := hostProbeTestRun(req)
	if conf.Call.SendTcpDataJson != nil {
		_ = conf.Call.SendTcpDataJson(nil, "scan", "HostProbeTestResult", tcpData.Command4Str, conf.GConf.UUID, "", res)
	}
}
