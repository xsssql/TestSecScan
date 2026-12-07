package scanFun

// ============================================================================
// HostScanProbeSSH.go —— 组件探针 SSH 方言（2026-11-07，主机漏洞模板能力扩展）
//
// 背景：SSH 的用户认证请求只能出现在 KEX 加密通道内（RFC 4252），原始字节步骤链
// （SendHex/Wait）无法表达"密码认证"类检测。本文件给探针引擎增加**通用 SSH 协议原语**：
// 版本横幅捕获 → SSH 握手（x/crypto/ssh）→ 同一连接上按模板步骤顺序执行
// 「密码认证脚本（逐次供给不同密码）→ exec 旁证命令」。
//
// ⚠️ 检测逻辑全部在模板数据里（SSHUser/SSHPassword/SSHRepeat/SSHExpect/SSHExec），
// 节点只内置协议原语——新增认证类 CVE 只需改模板，不改代码（纯模板实现约束）。
//
// 执行语义（probeHostOnceSSH，由 probeHostOnce 在步骤链含 SSH 字段时接管）：
//   1. TCP 明文连接（SSH 不跑 TLS；TLSMode 被忽略），读取服务端版本横幅 = 第 1 步响应
//      （IdentifyStep/VersionStep=1 即对横幅匹配）；
//   2. 横幅不是 "SSH-" 前缀 → 提前返回（Identify 不命中，零握手开销）；
//   3. 收集认证步（SSHUser 非空，全链用户必须一致，上限 sshProbeMaxAuthAttempts），
//      经 RetryableAuthMethod+PasswordCallback 在**同一连接**上逐次发送：
//      服务端拒绝 → 回调取下一个密码继续；脚本用尽 → 握手以认证失败结束；
//   4. 认证步响应记为文本 "SSH-AUTH:accepted/denied/skipped"（正则可匹配）；
//      SSHExpect=deny/accept 与实际不符时终止整条链（同 Wait 语义）；空=不判定；
//   5. SSHExec 步：握手认证成功后开 session 执行命令，输出=本步响应（上限 8KB）；
//      未认证则记 "SSH-EXEC:skipped" 并终止链。
//
// 认证失败不是探测错误（非漏洞主机的预期结果）：out.Err 只承载连接/横幅层失败，
// 认证与 exec 的结果全部落在分步响应里——版本区间规则在认证失败的主机上照常判定。
// ============================================================================

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"golang.org/x/crypto/ssh"
)

// SSH 探针安全护栏（防模板写死把扫描节点拖死/被滥用）
const (
	sshProbeMaxAuthAttempts   = 8                // 认证尝试步上限（OpenSSH 默认 MaxAuthTries=6，更多只会被断连）
	sshProbeMaxPasswordBytes  = 4096             // SSHRepeat 展开后密码上限
	sshProbeMaxExecCmdLen     = 256              // exec 命令长度上限（模板只需 id/uname 类旁证短命令）
	sshProbeMaxExecSteps      = 4                // exec 步上限
	sshProbeHandshakeDeadline = 12 * time.Second // 版本交换+KEX+认证脚本总时限
	sshProbeBannerTimeout     = 3 * time.Second  // 横幅读取时限
	sshProbeExecTimeout       = 12 * time.Second // 单条 exec 命令时限
)

// probeHasSSHSteps 步骤链是否含 SSH 方言步（任一 SSH 字段非空）。
func probeHasSSHSteps(probe *conf.HostProbe) bool {
	if probe == nil {
		return false
	}
	for _, st := range probe.Steps {
		if sshStepKind(&st) != sshStepNone {
			return true
		}
	}
	return false
}

type sshStepKindEnum int

const (
	sshStepNone sshStepKindEnum = iota // 原始字节步（SendHex/Wait）
	sshStepAuth                        // 认证步（SSHUser 或 SSHPassword/SSHExpect 非空）
	sshStepExec                        // exec 步（SSHExec 非空）
)

// sshStepKind 步骤归类：SSHExec → exec；SSHUser/SSHPassword/SSHRepeat>0/SSHExpect → auth；
// 其余 → 原始字节步。
func sshStepKind(st *conf.HostProbeStep) sshStepKindEnum {
	if strings.TrimSpace(st.SSHExec) != "" {
		return sshStepExec
	}
	if strings.TrimSpace(st.SSHUser) != "" || strings.TrimSpace(st.SSHPassword) != "" ||
		st.SSHRepeat > 0 || strings.TrimSpace(st.SSHExpect) != "" {
		return sshStepAuth
	}
	return sshStepNone
}

// sshExpandPassword 认证密码展开：SSHRepeat<=1 → 原样；>1 → 重复 SSHRepeat 次。
// 展开后超上限返回空串（调用方按配置错误处理）。
func sshExpandPassword(st *conf.HostProbeStep) string {
	pw := st.SSHPassword
	rep := st.SSHRepeat
	if rep <= 1 {
		return pw
	}
	if len(pw)*rep > sshProbeMaxPasswordBytes {
		return ""
	}
	return strings.Repeat(pw, rep)
}

// probeHostOnceSSH SSH 方言探针主流程（语义见文件头注释）。
func probeHostOnceSSH(host string, port int, probe *conf.HostProbe) ProbeOutcome {
	out := ProbeOutcome{Network: conf.HostProbeNetTCP} // SSH 恒明文 TCP
	if port <= 0 || port > 65535 {
		out.Err = "端口非法: " + strconv.Itoa(port)
		return out
	}

	// ── 模板静态校验 ──
	authUser := ""
	authCount, execCount := 0, 0
	for i := range probe.Steps {
		st := &probe.Steps[i]
		kind := sshStepKind(st)
		if kind == sshStepNone {
			continue // 原始字节纯读步：SSH 模式下无独立响应，保留以兼容 Wait-only 配置
		}
		if strings.TrimSpace(st.SendHex) != "" {
			out.Err = fmt.Sprintf("第 %d 步：SSH 步骤链禁止 SendHex（原始字节混编会破坏加密通道语义）", i+1)
			return out
		}
		switch kind {
		case sshStepAuth:
			user := strings.TrimSpace(st.SSHUser)
			if user == "" {
				out.Err = fmt.Sprintf("第 %d 步：SSH 认证步缺少 SSHUser", i+1)
				return out
			}
			if authUser == "" {
				authUser = user
			} else if authUser != user {
				out.Err = fmt.Sprintf("第 %d 步：SSH 认证用户必须全链一致（%s != %s）", i+1, user, authUser)
				return out
			}
			if e := strings.TrimSpace(st.SSHExpect); e != "" && e != conf.HostProbeSSHExpectDeny && e != conf.HostProbeSSHExpectAccept {
				out.Err = fmt.Sprintf("第 %d 步：SSHExpect 取值非法 %q（仅 deny/accept/空）", i+1, e)
				return out
			}
			if sshExpandPassword(st) == "" {
				out.Err = fmt.Sprintf("第 %d 步：SSHPassword 展开超限（SSHRepeat=%d，上限 %d 字节）", i+1, st.SSHRepeat, sshProbeMaxPasswordBytes)
				return out
			}
			authCount++
		case sshStepExec:
			if len([]rune(st.SSHExec)) > sshProbeMaxExecCmdLen {
				out.Err = fmt.Sprintf("第 %d 步：SSHExec 命令超长（上限 %d 字符）", i+1, sshProbeMaxExecCmdLen)
				return out
			}
			execCount++
		}
	}
	if authCount == 0 && execCount == 0 {
		out.Err = "SSH 步骤链没有任何认证/exec 步（请用原始字节步骤链）"
		return out
	}
	if authCount > sshProbeMaxAuthAttempts {
		out.Err = fmt.Sprintf("SSH 认证步 %d 个，超过上限 %d（服务端 MaxAuthTries 早已断连）", authCount, sshProbeMaxAuthAttempts)
		return out
	}
	if execCount > sshProbeMaxExecSteps {
		out.Err = fmt.Sprintf("SSHExec 步 %d 个，超过上限 %d", execCount, sshProbeMaxExecSteps)
		return out
	}

	// ── 连接（明文 TCP）──
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	raw, err := net.DialTimeout("tcp", addr, hostProbeDialTimeout)
	if err != nil {
		out.Err = "TCP 连接失败: " + err.Error()
		return out
	}
	defer raw.Close()
	out.OK = true

	// ── 横幅捕获（= 第 1 步响应；同时缓存字节供 SSH 库回放）──
	raw.SetReadDeadline(time.Now().Add(sshProbeBannerTimeout))
	captured, bannerLine := sshReadBanner(raw)
	raw.SetReadDeadline(time.Time{})
	out.StepResps = append(out.StepResps, []byte(bannerLine))
	out.StepElapsedMs = append(out.StepElapsedMs, 0)
	if !strings.HasPrefix(bannerLine, "SSH-") {
		// 非 SSH 服务：不握手（零开销退出），交 Identify 正则判定（恒不命中）
		out.Raw = []byte(bannerLine)
		return out
	}

	// ── 握手 + 认证脚本（同一连接逐次供给密码）──
	handshaked, authSent, client := sshProbeHandshake(raw, addr, authUser, captured, probe.Steps)
	if client != nil {
		defer client.Close()
	}

	// ── 按步骤顺序产出响应 / 判定 SSHExpect / 执行 exec ──
	chainBroken := false
	joined := append([]byte{}, bannerLine...)
	for i := range probe.Steps {
		st := &probe.Steps[i]
		kind := sshStepKind(st)
		if chainBroken {
			break // 终止链：后续步骤不发（与原始字节链 Wait 语义一致）
		}
		start := time.Now()
		var resp []byte
		switch kind {
		case sshStepNone:
			resp = nil // 纯读步：SSH 模式下连接归 SSH 库管理，无独立响应
		case sshStepAuth:
			resp, chainBroken = sshAuthStepResult(st, i, authSent, handshaked)
		case sshStepExec:
			if !handshaked {
				resp, chainBroken = []byte("SSH-EXEC:skipped"), true
				break
			}
			resp, chainBroken = sshProbeExec(raw, client, st.SSHExec)
		}
		out.StepResps = append(out.StepResps, resp)
		out.StepElapsedMs = append(out.StepElapsedMs, int(time.Since(start).Milliseconds()))
		joined = append(joined, resp...)
		if len(joined) > hostProbeTotalMaxBytes {
			joined = joined[:hostProbeTotalMaxBytes]
		}
		// Wait 续发条件：对 SSH 步响应同样生效（exec 输出可作链控）
		if !chainBroken && st.Wait != "" {
			if re, err := compileProbeRegex(st.Wait); err != nil {
				out.Err = "Wait 正则非法: " + err.Error()
				break
			} else if len(resp) == 0 || !re.MatchString(probeLatin1(resp)) {
				break
			}
		}
	}
	out.Raw = joined

	// ── Identify / VersionExtract（横幅 = 第 1 步，语义与原始字节链完全一致）──
	identifyTarget := probeMatchTarget(joined, out.StepResps, probe.IdentifyStep)
	if probe.Identify != "" {
		if re, err := compileProbeRegex(probe.Identify); err != nil {
			out.Err = "Identify 正则非法: " + err.Error()
		} else if re.MatchString(probeLatin1(identifyTarget)) {
			out.Identified = true
			out.Component = probe.ServiceName
		}
	} else {
		out.Identified = len(bannerLine) > 0
		out.Component = probe.ServiceName
	}
	if out.Identified && probe.VersionExtract != "" {
		if re, err := compileProbeRegex(probe.VersionExtract); err == nil {
			target := probeMatchTarget(joined, out.StepResps, probe.VersionStep)
			if m := re.FindStringSubmatch(probeLatin1(target)); len(m) >= 2 {
				out.Version = string(m[1])
			}
		}
	}
	return out
}

// sshReadBanner 读服务端版本横幅：返回（已捕获的全部字节[供回放]，横幅单行文本）。
// 横幅按 RFC 4253 以 "\n" 结尾；同连接紧随其后的 KEXINIT 等字节一并缓存回放。
func sshReadBanner(conn net.Conn) (captured []byte, banner string) {
	buf := make([]byte, 1)
	for len(captured) < 512 {
		n, err := conn.Read(buf)
		if n > 0 {
			captured = append(captured, buf[:n]...)
			if idx := indexByteSlice(captured, '\n'); idx >= 0 {
				return captured, strings.TrimSuffix(string(captured[:idx+1]), "\n")
			}
		}
		if err != nil {
			return captured, strings.TrimSpace(string(captured))
		}
	}
	return captured, strings.TrimSpace(string(captured))
}

func indexByteSlice(b []byte, c byte) int {
	for i, v := range b {
		if v == c {
			return i
		}
	}
	return -1
}

// replayConn 把探针握手前预读的字节在 SSH 库首次 Read 时回放（x/crypto/ssh 版本交换
// 从 conn 自读服务端横幅，不支持注入；回放缓存即可无缝续传真实连接）。
type replayConn struct {
	net.Conn
	prefix []byte
}

func (c *replayConn) Read(p []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// sshAuthAttempt 一次密码认证尝试（对应模板里的一个认证步）。
type sshAuthAttempt struct {
	password string // 展开后的实际密码
}

// sshProbeHandshake 执行 SSH 握手 + 模板认证脚本。
// 返回：handshaked=最终认证是否成功；authSent=实际发送的密码尝试次数（按步骤顺序）；
// client（成功时非 nil，调用方负责 Close）。认证失败不算探测错误——交由步骤链按
// SSHExpect 判定（见 sshAuthStepResult）。
func sshProbeHandshake(raw net.Conn, addr, user string, captured []byte, steps []conf.HostProbeStep) (handshaked bool, authSent int, client *ssh.Client) {
	// 收集认证步密码（按模板顺序）
	attempts := make([]sshAuthAttempt, 0, len(steps))
	for i := range steps {
		if sshStepKind(&steps[i]) == sshStepAuth {
			attempts = append(attempts, sshAuthAttempt{password: sshExpandPassword(&steps[i])})
		}
	}
	next := 0
	cb := ssh.PasswordCallback(func() (string, error) {
		if next >= len(attempts) {
			return "", errors.New("认证脚本已用尽")
		}
		a := attempts[next]
		next++
		return a.password, nil
	})
	config := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.RetryableAuthMethod(cb, len(attempts)+1)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 探测场景：不校验主机指纹
		Timeout:         sshProbeHandshakeDeadline,
	}
	_ = raw.SetDeadline(time.Now().Add(sshProbeHandshakeDeadline))
	conn := &replayConn{Conn: raw, prefix: captured}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, config)
	authSent = next // 回调实际弹出的尝试数 = 已发送的密码数
	_ = raw.SetDeadline(time.Time{})
	if err != nil {
		return false, authSent, nil
	}
	handshaked = true
	client = ssh.NewClient(c, chans, reqs)
	return handshaked, authSent, client
}

// sshAuthStepResult 单个认证步的结果与 Expect 判定。
// 认证语义：尝试按步骤顺序逐次发送——被服务端拒绝后才有下一次；握手成功 ⇒ 最后一次发送的
// 尝试被接受。因此：步 i 被接受 ⇔ handshaked 且 i 是最后一个已发送步；已发送且非接受 ⇒ denied。
func sshAuthStepResult(st *conf.HostProbeStep, stepIdx, authSent int, handshaked bool) (resp []byte, chainBroken bool) {
	sent := stepIdx < authSent
	accepted := handshaked && sent && stepIdx == authSent-1
	denied := sent && !accepted
	switch {
	case accepted:
		resp = []byte("SSH-AUTH:accepted")
	case denied:
		resp = []byte("SSH-AUTH:denied")
	default:
		resp = []byte("SSH-AUTH:skipped")
	}
	switch strings.TrimSpace(st.SSHExpect) {
	case conf.HostProbeSSHExpectDeny:
		if !denied {
			chainBroken = true // 错密码竟被接受（或根本没发出去）：前置条件不成立，终止链
		}
	case conf.HostProbeSSHExpectAccept:
		if !accepted {
			chainBroken = true // 预期通过的密码被拒：非漏洞主机，终止链
		}
	}
	return resp, chainBroken
}

// sshProbeExec 认证成功后执行旁证命令（CombinedOutput，stdout+stderr）。
// 单条时限 sshProbeExecTimeout（读超时挂在底层传输上）；失败终止链。
func sshProbeExec(raw net.Conn, client *ssh.Client, cmd string) (resp []byte, chainBroken bool) {
	_ = raw.SetReadDeadline(time.Now().Add(sshProbeExecTimeout))
	defer func() { _ = raw.SetReadDeadline(time.Time{}) }()
	sess, err := client.NewSession()
	if err != nil {
		return []byte("SSH-EXEC:failed(" + err.Error() + ")"), true
	}
	defer sess.Close()
	output, err := sess.CombinedOutput(cmd)
	if len(output) > hostProbeStepMaxBytes {
		output = output[:hostProbeStepMaxBytes]
	}
	if err != nil {
		// 退出码非 0 但有输出仍算旁证（错误信息并入响应供正则）
		resp = append(output, []byte("\nSSH-EXEC-ERR:"+err.Error())...)
		return resp, len(output) == 0
	}
	return output, false
}
