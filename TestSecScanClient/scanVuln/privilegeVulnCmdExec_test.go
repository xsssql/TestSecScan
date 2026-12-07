package scanVuln

// privilegeVulnCmdExec_test.go 命令执行（RCE）检测护栏（2026-10-14，vuln-000018）
//
// 由来（用户报障）：勾选 `http://x/ping.php?host=127.0.0.1`（确实存在命令执行），
// 但内置特权检测器里没有命令执行 ⇒ 检不出。新增检测器后必须钉住三件事：
//
//	A. **回显标记不可反射**：确认的期望串必须由 shell 拼接产生（`echo tss$(echo 7f)a1b` → `tss7fa1b`），
//	   任何一条载荷的字面量里都**不含**它 —— 否则"页面把参数原样回显"就会假阳性
//	   （这是命令执行检测最容易踩的误报坑，本用例是它的回归护栏）。
//	B. **真能检出**：对模拟的命令执行目标（把注入的命令真的跑一遍）必须命中，
//	   并且要覆盖 `;` / `&&` / `|` / `&` 等分隔符与 sh、cmd 两种拼接写法。
//	C. **不误报**：对"只回显参数、不执行命令"的目标必须不命中；无可注入参数时也不命中。
//
// 端到端用与 builtinCveDetection_test.go 同一套 httptest + NewScanner 脚手架。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestCmdExecProbesAreReflectionProof A：期望回显串必须"由 shell 拼出、不在载荷字面量里"。
func TestCmdExecProbesAreReflectionProof(t *testing.T) {
	probes := cmdExecProbes("tss7f3a1b", "7f", "c9d2e4")
	if len(probes) < 6 {
		t.Fatalf("确认探测应覆盖 sh/cmd 两族的多个分隔符，实际 %d 条", len(probes))
	}
	shSeps, cmdSeps := map[string]bool{}, map[string]bool{}
	for _, p := range probes {
		if p.Expect == "" || p.Sep == "" || p.Payload == "" {
			t.Fatalf("探测项字段不得为空: %+v", p)
		}
		// A 的核心断言：载荷里不得出现期望串 —— 参数回显型页面因此不会误报
		if strings.Contains(p.Payload, p.Expect) {
			t.Fatalf("载荷 %q 里含期望回显串 %q：页面回显参数即会假阳性", p.Payload, p.Expect)
		}
		if !strings.HasPrefix(p.Payload, p.Sep) {
			t.Fatalf("载荷 %q 必须以分隔符 %q 开头（追加在用户原参数值之后）", p.Payload, p.Sep)
		}
		if strings.Contains(p.Payload, "$(") {
			shSeps[p.Sep] = true
		}
		if strings.Contains(p.Payload, "^") {
			cmdSeps[p.Sep] = true
		}
	}
	if len(shSeps) < 3 {
		t.Fatalf("sh 族分隔符应至少覆盖 ; && |，实际 %v", shSeps)
	}
	if len(cmdSeps) < 3 {
		t.Fatalf("cmd 族分隔符应至少覆盖 & && |，实际 %v", cmdSeps)
	}
}

// TestCmdExecSignatures B 的纯函数部分：常见命令输出签名必须能识别（Linux/Windows 混排）。
func TestCmdExecSignatures(t *testing.T) {
	cases := []struct {
		body string
		want string
	}{
		{"result:\nuid=33(www-data) gid=33(www-data) groups=33(www-data)\n", "uid="},
		{"Linux target 5.15.0-88-generic #98-Ubuntu SMP x86_64 GNU/Linux\n", "Linux "},
		{"Microsoft Windows [Version 10.0.19045.3803]\r\n", "Microsoft Windows [Version"},
		{"Darwin Kernel Version 23.1.0: root:xnu-10002.41.9~1/RELEASE_ARM64_T6020\n", "Darwin Kernel Version"},
	}
	for _, c := range cases {
		sigs := cmdExecSignatures(c.body)
		if len(sigs) == 0 {
			t.Fatalf("应识别出签名（含 %q）: %q", c.want, c.body)
		}
		found := false
		for _, s := range sigs {
			if strings.Contains(s, c.want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("签名 %q 未被识别，实际 %v", c.want, sigs)
		}
	}
	if sigs := cmdExecSignatures("普通页面，无命令输出"); len(sigs) != 0 {
		t.Fatalf("普通页面不应有签名，实际 %v", sigs)
	}
}

// emulateShell 模拟"命令被真的执行"时最小可用的 shell 语义：
// 只认 echo（含 sh 的 $(echo X) 替换与 cmd 的 ^ 转义）以及几条常见命令的固定输出。
// 参数被原样拼进命令行的目标就长这样 —— 检测器要能从这种回显里认出执行痕迹。
func emulateShell(cmdLine string) (string, bool) {
	cmdLine = strings.TrimSpace(cmdLine)
	if strings.HasPrefix(cmdLine, "echo ") {
		out := strings.TrimPrefix(cmdLine, "echo ")
		// sh 的命令替换：$(echo X) → X（payload 里只用到这一种形态）
		for {
			i := strings.Index(out, "$(echo ")
			if i < 0 {
				break
			}
			j := strings.Index(out[i:], ")")
			if j < 0 {
				break
			}
			inner := strings.TrimPrefix(out[i:i+j], "$(echo ")
			out = out[:i] + inner + out[i+j+1:]
		}
		// cmd 的 ^ 转义
		out = strings.ReplaceAll(out, "^", "")
		return out, true
	}
	switch cmdLine {
	case "whoami":
		return "www-data", true
	case "id":
		return "uid=33(www-data) gid=33(www-data) groups=33(www-data)", true
	case "uname -a":
		return "Linux target 5.15.0-88-generic #98-Ubuntu SMP x86_64 GNU/Linux", true
	case "hostname":
		return "target", true
	case "ver":
		return "Microsoft Windows [Version 10.0.19045.3803]", true
	}
	return "", false
}

// vulnCmdHandler 模拟存在命令执行的目标（ping.php：把 host 拼进系统命令执行）。
func vulnCmdHandler(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Query().Get("host")
	// 分隔符按长优先匹配（&& 必须先于 &）
	for _, sep := range []string{"&&", ";", "|", "&"} {
		if i := strings.Index(host, sep); i >= 0 {
			if out, ok := emulateShell(host[i+len(sep):]); ok {
				_, _ = w.Write([]byte("host result:\n" + out + "\n"))
				return
			}
		}
	}
	_, _ = w.Write([]byte("host result:\nPING 127.0.0.1 (127.0.0.1) 56 data bytes\n"))
}

// reflectCmdHandler 模拟"把参数原样回显、并未执行命令"的目标 —— 这是命令执行检测最典型的假阳性来源。
func reflectCmdHandler(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("host result:\nPING " + r.URL.Query().Get("host") + " 56 data bytes\n"))
}

// newCmdExecScanner 构造跑 vuln-000018 的本地扫描器（与 builtinCveDetection_test.go 同款脚手架）。
func newCmdExecScanner(t *testing.T, srv *httptest.Server, flowURL string) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{
			VulnIde: "vuln-000018", Name: "命令执行漏洞", Enabled: true, PrivilegeVuln: 1,
		},
		Flow:             &conf.HttpCapturedFlow{URL: flowURL, Method: "GET"},
		TaskIde:          "cmd-exec-test",
		UUID:             "uuid-cmd-exec-test",
		Timeout:          10,
		MaxRetry:         0,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// TestCmdExecDetectsVulnerableTarget B：命令执行目标必须被检出（用户报障的直接回归）。
func TestCmdExecDetectsVulnerableTarget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(vulnCmdHandler))
	defer srv.Close()

	sc := newCmdExecScanner(t, srv, srv.URL+"/ping.php?host=127.0.0.1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("模拟的命令执行目标未被检出（用户报障场景：host=127.0.0.1 + 分隔符+命令）")
	}
	// 常见命令旁证也应被采集到（id 的 uid= 签名）
	if len(sc.privHitKeywords) < 2 {
		t.Fatalf("命中证据应包含回显标记与常见命令签名，实际 %v", sc.privHitKeywords)
	}
	if !strings.Contains(strings.Join(sc.privHitKeywords, ","), "uid=") {
		t.Fatalf("未采集到 id 的输出签名（旁证缺失），实际 %v", sc.privHitKeywords)
	}
}

// TestCmdExecParamInjectionPostBody 表单参数（POST）同样要逐参数探测（不只 URL 参数）。
func TestCmdExecParamInjectionPostBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		for _, sep := range []string{"&&", ";", "|", "&"} {
			if i := strings.Index(r.PostForm.Get("host"), sep); i >= 0 {
				if out, ok := emulateShell(r.PostForm.Get("host")[i+len(sep):]); ok {
					_, _ = w.Write([]byte("result:\n" + out + "\n"))
					return
				}
			}
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{VulnIde: "vuln-000018", Name: "命令执行漏洞", Enabled: true, PrivilegeVuln: 1},
		Flow: &conf.HttpCapturedFlow{
			URL: srv.URL + "/ping.php", Method: "POST",
			RequestBody:       []byte("host=127.0.0.1"),
			RequestHeadersRaw: []byte("Content-Type: application/x-www-form-urlencoded\r\n"),
		},
		TaskIde: "cmd-exec-test", UUID: "uuid-cmd-exec-test", Timeout: 10, HookRules: hookRules,
		IgnoreCertErrors: true, AllowRedirects: true, SilentReport: true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("表单参数上的命令执行未被检出（found=%v err=%v）", found, err)
	}
}

// TestCmdExecNoFalsePositiveOnEchoServer C：只回显参数、不执行命令的目标必须不命中。
//
// 这是本检测器最关键的设计验证：`;echo 标记` 这种朴素写法在这里必然假阳性，
// 而"由 shell 拼接的回显标记"不会 —— 回显内容里只有 `echo tss$(echo 7f)a1b` 这种字面量。
func TestCmdExecNoFalsePositiveOnEchoServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(reflectCmdHandler))
	defer srv.Close()

	sc := newCmdExecScanner(t, srv, srv.URL+"/ping.php?host=127.0.0.1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("参数回显型目标被误报为命令执行：期望回显串必须不可由回显产生（见 cmdExecProbes 注释）")
	}
}

// TestCmdExecSkipsWhenNoInjectableParam C：无参数可注入时直接跳过（不产生请求、不误报）。
func TestCmdExecSkipsWhenNoInjectableParam(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	sc := newCmdExecScanner(t, srv, srv.URL+"/ping.php")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("无参数可注入时不应命中")
	}
}
