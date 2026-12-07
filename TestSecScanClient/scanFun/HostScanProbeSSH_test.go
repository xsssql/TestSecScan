package scanFun

// HostScanProbeSSH_test.go —— 探针 SSH 方言回归测试（2026-11-07）。
//
// 用 x/crypto/ssh 起真实进程内 SSH 服务端，模拟 CVE-2026-123158（OpenSSH/musl 长密码
// 认证绕过）的四种行为，验证模板驱动的认证脚本全流程：
//   · vuln       ：257~1024 字节密码接受（漏洞行为），其余拒绝 → 模板应命中旁证 exec 输出；
//   · safe       ：一律拒绝（正常 sshd）→ 模板按 SSHExpect=accept 终止链、无 exec；
//   · accept-all ：错密码也接受（前置条件不成立）→ 模板按 SSHExpect=deny 终止链；
//   · 哑横幅服务 ：只回 banner 不支持 SSH 协议 → 握手失败不算探测错误，版本指纹照常提取。
// 另覆盖模板静态护栏（混编/超限/用户不一致）与指纹哈希纳入 SSH 字段。

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"golang.org/x/crypto/ssh"
)

// sshBypassProbe 复刻 vuln-host-comp-ssh.yaml 的 SSH 认证脚本（错密码预触发 → 长密码绕过 → id 旁证）。
func sshBypassProbe() *conf.HostProbe {
	return &conf.HostProbe{
		ServiceName: "ssh", Network: "tcp", TLSMode: "plain", Ports: "22",
		Steps: []conf.HostProbeStep{
			{SSHUser: "root", SSHPassword: "sshhole-wrong-password", SSHExpect: conf.HostProbeSSHExpectDeny},
			{SSHUser: "root", SSHPassword: "A", SSHRepeat: 300, SSHExpect: conf.HostProbeSSHExpectAccept},
			{SSHExec: "id"},
		},
		Identify:       "^SSH-",
		VersionExtract: `SSH-[0-9.]+-([0-9A-Za-z][0-9A-Za-z.\-_]*)`,
	}
}

// startMockSSHServer 进程内 SSH 服务端：vuln=true 时接受 257~1024 字节密码（复刻 musl crypt()
// 拒绝超长密码返回 "*" 与 shadow "*" 比较相等的漏洞行为），否则一律拒绝。
// execOutput 为 session exec 的回显（旁证命令输出）。
func startMockSSHServer(t *testing.T, vuln bool, execOutput string) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("SSH mock 监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("生成 host key 失败: %v", err)
	}
	config := &ssh.ServerConfig{
		// 横幅指定 OpenSSH 版本串（默认 "SSH-2.0-Go"，与真实目标形态不符）
		ServerVersion: "SSH-2.0-OpenSSH_9.9p1",
		PasswordCallback: func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			p := len(password)
			if vuln && p >= 257 && p <= 1024 {
				return &ssh.Permissions{}, nil // 长密码绕过（漏洞行为）
			}
			return nil, fmt.Errorf("password denied")
		},
	}
	config.AddHostKey(signer)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sconn, chans, reqs, err := ssh.NewServerConn(c, config)
				if err != nil {
					return
				}
				defer sconn.Close()
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "session" {
						_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					go sshMockSession(newCh, execOutput)
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// sshMockSession 处理 session channel 的 exec 请求：回 execOutput + exit-status 0。
func sshMockSession(newCh ssh.NewChannel, execOutput string) {
	ch, reqs, err := newCh.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for req := range reqs {
		if req.Type == "exec" {
			_ = req.Reply(true, nil)
			_, _ = ch.Write([]byte(execOutput))
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			_ = ch.CloseWrite()
			return
		}
		if req.WantReply {
			_ = req.Reply(false, nil)
		}
	}
}

func sshStepRespText(out ProbeOutcome, idx int) string {
	if idx < len(out.StepResps) {
		return string(out.StepResps[idx])
	}
	return ""
}

// TestSSHProbe_BypassFound 漏洞主机：两次认证脚本全部按预期执行，exec 旁证输出进响应，
// CVE 规则 Match（uid=）命中。
func TestSSHProbe_BypassFound(t *testing.T) {
	port := startMockSSHServer(t, true, "uid=0(root) gid=0(root) groups=0(root)\n")
	out := probeHostOnce("127.0.0.1", port, sshBypassProbe())
	if out.Err != "" {
		t.Fatalf("探测不应报错: %s", out.Err)
	}
	if !out.OK || !out.Identified {
		t.Fatalf("OK=%v Identified=%v", out.OK, out.Identified)
	}
	if out.Version != "OpenSSH_9.9p1" {
		t.Fatalf("版本提取异常: %q", out.Version)
	}
	// 第 1 步=横幅（SSH- 前缀）、第 2 步=错密码被拒、第 3 步=长密码绕过、第 4 步=exec 输出
	if !strings.HasPrefix(sshStepRespText(out, 0), "SSH-") {
		t.Fatalf("第 1 步应为横幅: %q", sshStepRespText(out, 0))
	}
	if got := sshStepRespText(out, 1); got != "SSH-AUTH:denied" {
		t.Fatalf("第 2 步（错密码）应 denied，实际 %q", got)
	}
	if got := sshStepRespText(out, 2); got != "SSH-AUTH:accepted" {
		t.Fatalf("第 3 步（长密码）应 accepted，实际 %q", got)
	}
	if !strings.Contains(string(out.Raw), "uid=0(root)") {
		t.Fatalf("exec 旁证输出应进 Raw: %q", printablePreview(out.Raw))
	}
	// CVE 规则预演（与 hostProbeTestRun 同口径）：Match=uid= 命中
	res := hostProbeTestRun(conf.HostProbeTestReq{
		Probe: *sshBypassProbe(),
		Rules: []conf.HostVulnRule{{CVEId: "CVE-2026-123158", Level: "critical", Match: `uid=[0-9]+\(`}},
		Host:  "127.0.0.1", Port: port,
	})
	if len(res.RuleHits) != 1 || !res.RuleHits[0].Hit {
		t.Fatalf("漏洞主机 CVE 规则应命中: %+v", res.RuleHits)
	}
}

// TestSSHProbe_NotVulnerable 正常 sshd：长密码被拒 → SSHExpect=accept 终止链，exec 跳过，
// 组件/版本识别不受影响（版本区间规则照常可用），CVE 规则 Match 不命中。
func TestSSHProbe_NotVulnerable(t *testing.T) {
	port := startMockSSHServer(t, false, "uid=0(root)\n")
	out := probeHostOnce("127.0.0.1", port, sshBypassProbe())
	if out.Err != "" {
		t.Fatalf("认证失败不是探测错误: %s", out.Err)
	}
	if !out.Identified {
		t.Fatalf("横幅识别不应受认证失败影响")
	}
	if got := sshStepRespText(out, 1); got != "SSH-AUTH:denied" {
		t.Fatalf("第 2 步应 denied: %q", got)
	}
	if got := sshStepRespText(out, 2); got != "SSH-AUTH:denied" {
		t.Fatalf("第 3 步应 denied: %q", got)
	}
	if len(out.StepResps) > 3 {
		t.Fatalf("链应在 SSHExpect=accept 步终止，实际 %d 步响应", len(out.StepResps))
	}
	if strings.Contains(string(out.Raw), "uid=") {
		t.Fatalf("不应有 exec 输出: %q", printablePreview(out.Raw))
	}
	res := hostProbeTestRun(conf.HostProbeTestReq{
		Probe: *sshBypassProbe(),
		Rules: []conf.HostVulnRule{{CVEId: "CVE-2026-123158", Level: "critical", Match: `uid=[0-9]+\(`}},
		Host:  "127.0.0.1", Port: port,
	})
	if len(res.RuleHits) != 1 || res.RuleHits[0].Hit {
		t.Fatalf("正常主机不应命中: %+v", res.RuleHits)
	}
}

// TestSSHProbe_WrongPasswordAccepted 错密码也被接受的服务器（前置条件不成立）：
// SSHExpect=deny 终止链，不出旁证、不误报。
func TestSSHProbe_WrongPasswordAccepted(t *testing.T) {
	// accept-all 服务端：任意密码都收（模拟"错密码直接登录成功"的异常服务器）
	port := startMockSSHServerAcceptAll(t, "uid=0(root)\n")
	p := sshBypassProbe()
	out := probeHostOnce("127.0.0.1", port, p)
	if out.Err != "" {
		t.Fatalf("不应报错: %s", out.Err)
	}
	if got := sshStepRespText(out, 1); got != "SSH-AUTH:accepted" {
		t.Fatalf("错密码被接受应记 accepted: %q", got)
	}
	if strings.Contains(string(out.Raw), "uid=") {
		t.Fatalf("SSHExpect=deny 不满足应终止链、无 exec 输出: %q", printablePreview(out.Raw))
	}
}

// startMockSSHServerAcceptAll 一律接受密码的服务端（任意密码登录成功）。
func startMockSSHServerAcceptAll(t *testing.T, execOutput string) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("SSH mock 监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, _ []byte) (*ssh.Permissions, error) {
			return &ssh.Permissions{}, nil
		},
	}
	config.AddHostKey(signer)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sconn, chans, reqs, err := ssh.NewServerConn(c, config)
				if err != nil {
					return
				}
				defer sconn.Close()
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "session" {
						_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					go sshMockSession(newCh, execOutput)
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// TestSSHProbe_DumbBannerServer 哑横幅服务（不支持 SSH 协议）：握手失败不算探测错误，
// 版本指纹照常提取（与既有 mock 表 ssh 期望一致）。
func TestSSHProbe_DumbBannerServer(t *testing.T) {
	port := startMockProbeServer(t, []byte("SSH-2.0-OpenSSH_9.6\r\n"))
	out := probeHostOnce("127.0.0.1", port, sshBypassProbe())
	if out.Err != "" {
		t.Fatalf("握手失败不应进 Err: %s", out.Err)
	}
	if !out.OK || !out.Identified || out.Version != "OpenSSH_9.6" {
		t.Fatalf("OK=%v Identified=%v Version=%q", out.OK, out.Identified, out.Version)
	}
	if got := sshStepRespText(out, 1); got != "SSH-AUTH:skipped" {
		t.Fatalf("认证步应 skipped: %q", got)
	}
}

// TestSSHProbe_TemplateGuards 模板静态护栏：混编 / 用户不一致 / 密码超限 / 非法 Expect。
func TestSSHProbe_TemplateGuards(t *testing.T) {
	// SendHex 与 SSH 步混编
	p := &conf.HostProbe{Steps: []conf.HostProbeStep{
		{SendHex: "0102", SSHUser: "root", SSHPassword: "x"},
	}}
	if out := probeHostOnceSSH("127.0.0.1", 22, p); out.Err == "" || !strings.Contains(out.Err, "禁止 SendHex") {
		t.Fatalf("混编应报错: %q", out.Err)
	}
	// 用户不一致
	p = &conf.HostProbe{Steps: []conf.HostProbeStep{
		{SSHUser: "root", SSHPassword: "a", SSHExpect: "deny"},
		{SSHUser: "deploy", SSHPassword: "a", SSHExpect: "accept"},
	}}
	if out := probeHostOnceSSH("127.0.0.1", 22, p); out.Err == "" || !strings.Contains(out.Err, "全链一致") {
		t.Fatalf("用户不一致应报错: %q", out.Err)
	}
	// SSHRepeat 展开超限
	p = &conf.HostProbe{Steps: []conf.HostProbeStep{
		{SSHUser: "root", SSHPassword: "A", SSHRepeat: 4097},
	}}
	if out := probeHostOnceSSH("127.0.0.1", 22, p); out.Err == "" || !strings.Contains(out.Err, "展开超限") {
		t.Fatalf("密码超限应报错: %q", out.Err)
	}
	// 非法 Expect
	p = &conf.HostProbe{Steps: []conf.HostProbeStep{
		{SSHUser: "root", SSHPassword: "a", SSHExpect: "maybe"},
	}}
	if out := probeHostOnceSSH("127.0.0.1", 22, p); out.Err == "" || !strings.Contains(out.Err, "SSHExpect") {
		t.Fatalf("非法 Expect 应报错: %q", out.Err)
	}
	// 认证步超上限
	steps := make([]conf.HostProbeStep, 0, 10)
	for i := 0; i < 9; i++ {
		steps = append(steps, conf.HostProbeStep{SSHUser: "root", SSHPassword: fmt.Sprintf("p%d", i)})
	}
	if out := probeHostOnceSSH("127.0.0.1", 22, &conf.HostProbe{Steps: steps}); out.Err == "" || !strings.Contains(out.Err, "超过上限") {
		t.Fatalf("认证步超限应报错: %q", out.Err)
	}
}

// TestSSHExpandPassword SSHRepeat 展开（CVE 模板依赖 300×'A' 表达 300 字节密码）。
func TestSSHExpandPassword(t *testing.T) {
	if got := sshExpandPassword(&conf.HostProbeStep{SSHPassword: "A", SSHRepeat: 300}); len(got) != 300 {
		t.Fatalf("300×A 应展开 300 字节，实际 %d", len(got))
	}
	if got := sshExpandPassword(&conf.HostProbeStep{SSHPassword: "abc"}); got != "abc" {
		t.Fatalf("无重复应原样: %q", got)
	}
	if got := sshExpandPassword(&conf.HostProbeStep{SSHPassword: "A", SSHRepeat: 0}); got != "A" {
		t.Fatalf("SSHRepeat=0 应原样: %q", got)
	}
	if got := sshExpandPassword(&conf.HostProbeStep{SSHPassword: "A", SSHRepeat: 5000}); got != "" {
		t.Fatalf("超限应返回空串")
	}
}

// TestPocFingerprintCoversSSHFields SSH 方言字段必须影响 POC 指纹（变更触发节点重同步）。
func TestPocFingerprintCoversSSHFields(t *testing.T) {
	base := conf.VulnFormYaml{HostProbe: &conf.HostProbe{Steps: []conf.HostProbeStep{
		{SSHUser: "root", SSHPassword: "A", SSHRepeat: 300, SSHExpect: "accept"},
	}}}
	h1 := conf.PocFingerprintOf(base)
	base.HostProbe.Steps[0].SSHRepeat = 301
	h2 := conf.PocFingerprintOf(base)
	base.HostProbe.Steps[0].SSHExpect = "deny"
	h3 := conf.PocFingerprintOf(base)
	if h1 == h2 || h2 == h3 {
		t.Fatalf("SSH 字段变更必须改变指纹: %s %s %s", h1, h2, h3)
	}
}
