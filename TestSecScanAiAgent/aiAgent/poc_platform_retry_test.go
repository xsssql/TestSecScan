package aiAgent

// poc_platform_retry_test.go —— POC 载荷平台适配 + 重试携带上轮结果（2026-09-15 新增）
//
// 用户实测案例（真机，events 与响应报文为证）：
//   一条 `include($_GET['file'])` 的路径遍历发现，AI 构造的 POC 是
//   `GET http://10.10.10.192:811/view.php?file=../../../../etc/passwd`，
//   而目标是 **Windows** —— 它收到的响应里明确写着：
//     `Server: Apache/2.4.39 (Win64)`
//     `Warning: include(../../../../etc/passwd): Failed to open stream: No such file or directory`
//     `in P:\soft_install\phpstudy_pro\WWW\127.0.0.1\view.php on line 6`
//     `include_path='.;C:\php\pear'`
//   → 漏洞真实存在，**只是载荷打不中平台**；随后判"未验证成功"。
//
// 两个设计缺陷导致它无法自纠：
//   ① 审计阶段跑在爬取/入口收集**之前**且**无任何工具**，POC 提示词里没有目标平台信息 → AI 只能盲猜；
//   ② 即使有第二轮，`retryHint` 只写"换一种方式重试"，**不带上一轮结果** → 拿到失败响应也无从纠错。
//
// 本文件锁定修复后的行为：平台判定（纯函数）、单行摘要压缩、以及两处提示词装配的源码级约束。

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ── 平台判定（纯函数） ─────────────────────────────────────────────────────

// TestCaInferPlatform 用真机实际响应头验证平台判定。
func TestCaInferPlatform(t *testing.T) {
	cases := []struct {
		name    string
		headers string
		want    string
	}{
		{
			"真机案例：Windows + Apache Win64（本轮缺陷的原始现场）",
			"HTTP 200\nServer: Apache/2.4.39 (Win64) OpenSSL/1.1.1b mod_fcgid/2.3.9a\nX-Powered-By: PHP/8.0.2\n",
			caPlatformWindows,
		},
		{"IIS", "Server: Microsoft-IIS/10.0", caPlatformWindows},
		{"Win32 小写", "server: apache/2.4 (win32)", caPlatformWindows},
		{"Ubuntu", "Server: Apache/2.4.41 (Ubuntu)", caPlatformUnix},
		{"Debian", "Server: nginx/1.18.0 (Debian)", caPlatformUnix},
		{"CentOS", "Server: Apache (CentOS) OpenSSL/1.0.2k", caPlatformUnix},
		{"nginx 无发行版信息 → 未知", "Server: nginx/1.24.0", caPlatformUnknown},
		{"空头 → 未知", "", caPlatformUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := caInferPlatform(c.headers); got != c.want {
				t.Errorf("平台判定 = %q，期望 %q", got, c.want)
			}
		})
	}
}

// TestCaHeaderValue 响应头取值大小写不敏感、缺头返回空。
func TestCaHeaderValue(t *testing.T) {
	raw := "HTTP 200\nServer: Apache/2.4.39 (Win64)\r\nX-Powered-By: PHP/8.0.2\r\nSet-Cookie: a=1\r\n"
	if got := caHeaderValue(raw, "Server"); got != "Apache/2.4.39 (Win64)" {
		t.Errorf("Server 取值错误: %q", got)
	}
	if got := caHeaderValue(raw, "x-powered-by"); got != "PHP/8.0.2" {
		t.Errorf("X-Powered-By 应大小写不敏感: %q", got)
	}
	if got := caHeaderValue(raw, "Not-Exist"); got != "" {
		t.Errorf("缺失头应返回空，实际 %q", got)
	}
}

// TestCaOneLine 单行压缩：折叠空白/换行并截断（用于把上轮响应塞进下轮提示词）。
func TestCaOneLine(t *testing.T) {
	got := caOneLine("line1\n\n  line2\t\r\nline3", 0)
	if got != "line1 line2 line3" {
		t.Errorf("应折叠为单行，实际 %q", got)
	}
	long := strings.Repeat("x", 100)
	got2 := caOneLine(long, 20)
	if !strings.HasSuffix(got2, "…") || len([]rune(got2)) != 21 {
		t.Errorf("应截断到 20 字符并加省略号，实际 %q", got2)
	}
	if caOneLine("", 10) != "（空）" {
		t.Errorf("空输入应有占位说明")
	}
}

// ── 提示词装配（行为断言，取代"源码里有没有这个字符串"的弱检查） ──────────────

// testPocFinding 构造一条用于提示词装配的审计发现
func testPocFinding() conf.AiAuditFinding {
	return conf.AiAuditFinding{
		RuleIde: "audit-rule-php-taint-include", RuleName: "PHP 路径遍历与文件包含：include(变量)（直接调用）",
		CweId: "CWE-98", File: "view.php", Line: 6, MatchText: "include($_GET['file'])",
	}
}

// TestBuildPocPromptCarriesEnvHint 目标环境提示必须出现在 POC 提示词里——
// 这是"AI 不再默认 Linux 载荷"的前提（真机案例：把 /etc/passwd 打到 Windows 目标）。
func TestBuildPocPromptCarriesEnvHint(t *testing.T) {
	envHint := "\n【目标环境（系统已实测一次请求得到，请据此选择载荷）】Server: Apache/2.4.39 (Win64)；平台判定: " + caPlatformWindows + "。不要用 /etc/passwd"
	got := buildPocPrompt(testPocFinding(), "<?php include($_GET['file']);", []string{"http://10.10.10.192:811/view.php"}, nil, envHint, "", "")

	if !strings.Contains(got, "Apache/2.4.39 (Win64)") {
		t.Error("POC 提示词应带上实测到的 Server 头")
	}
	if !strings.Contains(got, "Windows") {
		t.Error("POC 提示词应带上平台判定结论")
	}
	if !strings.Contains(got, "载荷必须匹配目标平台") {
		t.Error("应保留通用的平台适配提醒（envHint 为空时也要有）")
	}
	// envHint 为空时仍必须有平台提醒（不能让 AI 默认 Linux）
	got2 := buildPocPrompt(testPocFinding(), "ctx", []string{"http://t/"}, nil, "", "", "")
	if !strings.Contains(got2, "不要默认目标是 Linux") {
		t.Error("envHint 为空时应退回通用提醒『不要默认目标是 Linux』")
	}
	if !strings.Contains(got2, "/etc/passwd") {
		t.Error("通用提醒应点明 Linux 与 Windows 的路径差异")
	}
}

// TestBuildPocPromptCarriesRetryHint 第二轮起必须把**上一轮的实际结果**注入提示词；
// 仅写"换个思路重试"等于不给纠错信息（真机第二轮因此仍打同一类载荷）。
func TestBuildPocPromptCarriesRetryHint(t *testing.T) {
	prev := "- 第 1 轮：GET http://10.10.10.192:811/view.php?file=../../../../etc/passwd → HTTP 200；判定未通过（未读到目标文件）；响应要点：Warning: include(...) No such file or directory Server: Apache/2.4.39 (Win64)"
	retry := "\n【前几轮的尝试与结果（请据此调整载荷/参数/编码，不要重复同样做法）】\n" + prev + "\n（注意：这是第 2 轮尝试。）"
	got := buildPocPrompt(testPocFinding(), "ctx", []string{"http://10.10.10.192:811/view.php"}, nil, "", retry, "")

	for _, want := range []string{"前几轮的尝试与结果", "第 1 轮", "No such file or directory", "Apache/2.4.39 (Win64)"} {
		if !strings.Contains(got, want) {
			t.Errorf("重试提示词应包含上一轮的关键信息 %q（否则 AI 无法自我纠错）", want)
		}
	}
}

// TestPocPromptAssembledByPureFunc 提示词必须由 buildPocPrompt 统一装配
// （保证上面的行为断言真的覆盖到生产路径，而不是只测了一个没人调用的函数）。
func TestPocPromptAssembledByPureFunc(t *testing.T) {
	raw, err := os.ReadFile("caVerifyPoc.go")
	if err != nil {
		t.Fatalf("读取 caVerifyPoc.go 失败: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "pocPrompt := buildPocPrompt(f, codeCtx, targets, vt.TargetHostPorts, envHint, retryHint, auditContext)") {
		t.Error("verifyFindingWithPoc 应通过 buildPocPrompt 装配提示词（否则纯函数测试覆盖不到生产路径）")
	}
}

// ── 源码级守卫：探测与重试的接线 ───────────────────────────────────────────

// TestAuditPhaseProbesTargetEnv 审计阶段必须实际做一次目标环境探测并把结果传到 POC 提示词。
func TestAuditPhaseProbesTargetEnv(t *testing.T) {
	raw, err := os.ReadFile("audit_auto_poc.go")
	if err != nil {
		t.Fatalf("读取 audit_auto_poc.go 失败: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "caTargetEnvHint(") {
		t.Error("审计阶段应调用 caTargetEnvHint 探测目标环境")
	}
	if !strings.Contains(src, "cfg.Agent.AuditPerFindingTurns, envHint, s.streamDeltaCB(), s.streamReasoningCB())") {
		t.Error("审计阶段应把 envHint 传给 verifyFindingWithPoc（否则提示词仍无平台信息）")
	}
}

// TestEnvHintUsesLargeReadCap 环境探测的读取上限必须用大值：
// T.HttpUrl 对超限是**报错**而非截断，用小上限会让探测必然失败（即本轮修掉的 8KB 陷阱）。
func TestEnvHintUsesLargeReadCap(t *testing.T) {
	raw, err := os.ReadFile("caVerifyPoc.go")
	if err != nil {
		t.Fatalf("读取 caVerifyPoc.go 失败: %v", err)
	}
	src := string(raw)
	idx := strings.Index(src, "func caTargetEnvHint(")
	if idx < 0 {
		t.Fatal("未找到 caTargetEnvHint")
	}
	body := src[idx:]
	if end := strings.Index(body, "\nfunc "); end > 0 {
		body = body[:end]
	}
	if !strings.Contains(body, "caPocMaxReadBytes") {
		t.Error("环境探测应使用 caPocMaxReadBytes 作为读取上限（小上限会导致探测恒失败）")
	}
	if strings.Contains(body, "caPocMaxResp") {
		t.Error("环境探测不得使用 caPocMaxResp（8KB 是提示词截断长度，作为读取上限会报错）")
	}
}
