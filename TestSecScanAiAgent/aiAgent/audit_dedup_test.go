package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

func TestNormAuditRuleBase(t *testing.T) {
	cases := map[string]string{
		"PHP 命令注入：shell_exec（直接调用）":      "PHP 命令注入：shell_exec",
		"PHP 命令注入：shell_exec（污点可达）":      "PHP 命令注入：shell_exec",
		"PHP SQL 注入：mysqli_query（危险上下文）": "PHP SQL 注入：mysqli_query",
		"PHP SQL 注入（多模式）（直接调用）":          "PHP SQL 注入",
		"无变体规则":       "无变体规则",
		" 空格规则 （变体） ": "空格规则",
	}
	for in, want := range cases {
		if got := normAuditRuleBase(in); got != want {
			t.Errorf("normAuditRuleBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormAuditFilePath(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1/ping.php":        "ping.php",
		"localhost/a/b/c.php":       "a/b/c.php",
		"a/b/ping.php":              "a/b/ping.php",
		"ping.php":                  "ping.php",
		`a\b\win.php`:               "a/b/win.php",
		"10.10.10.192:811/x.php":    "10.10.10.192:811/x.php", // 带端口不算纯主机段（保守不删）
		"127.0.0.1/127.0.0.1/a.php": "127.0.0.1/a.php",        // 只去首段
	}
	for in, want := range cases {
		if got := normAuditFilePath(in); got != want {
			t.Errorf("normAuditFilePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAuditDedupRepresentatives(t *testing.T) {
	in := []conf.AiAuditFinding{
		{Id: "a", RuleName: "PHP 命令注入：shell_exec（直接调用）", File: "ping.php", Line: 7, RiskLevel: 4},
		{Id: "b", RuleName: "PHP 命令注入：shell_exec（污点可达）", File: "ping.php", Line: 7, RiskLevel: 4},
		{Id: "c", RuleName: "PHP 命令注入：shell_exec（直接调用）", File: "127.0.0.1/ping.php", Line: 7, RiskLevel: 3},
		{Id: "d", RuleName: "PHP SQL 注入：mysqli_query", File: "comment.php", Line: 9, RiskLevel: 4},
	}
	reps := auditDedupRepresentatives(in)
	if len(reps) != 2 {
		t.Fatalf("应合并为 2 组, got %v", reps)
	}
	// 组内取等级最高者：ping.php 组三条（4/4/3）取下标 0（先出现的最高等级）
	if reps[0] != 0 || reps[1] != 3 {
		t.Fatalf("代表下标应为 [0,3], got %v", reps)
	}
	// 同等级取先出现的：0 与 1 同为 4，保留 0
	if reps[0] != 0 {
		t.Fatalf("同等级应取先出现者, got %v", reps)
	}
}

func TestClassifyAuditVulnAndDistribution(t *testing.T) {
	cases := map[string]string{
		"PHP SQL 注入：mysqli_query": "SQL注入",
		"命令执行-系统调用":               "命令执行/代码执行",
		"存储型XSS":                  "XSS",
		"任意文件上传":                  "文件上传",
		"本地文件包含(LFI)":             "文件包含",
		"任意文件读取-路径遍历":             "任意文件读取/遍历",
		"SSRF-服务端请求伪造":            "SSRF",
		"敏感备份/源码文件可下载":            "信息泄露/敏感文件",
		"未授权访问":                   "越权/认证",
		"完全未知的规则名":                "其它",
	}
	for in, want := range cases {
		if got := classifyAuditVuln(in); got != want {
			t.Errorf("classifyAuditVuln(%q) = %q, want %q", in, got, want)
		}
	}

	fs := []conf.AiAuditFinding{
		{RuleName: "SQL注入A"}, {RuleName: "SQL注入B"}, {RuleName: "SQL注入C"},
		{RuleName: "命令执行"}, {RuleName: "XSS"},
	}
	dist := auditTypeDistribution(fs)
	if !strings.HasPrefix(dist, "SQL注入 3") {
		t.Fatalf("数量最多的类型应排最前, got %q", dist)
	}
	if !strings.Contains(dist, "命令执行/代码执行 1") || !strings.Contains(dist, "XSS 1") {
		t.Fatalf("应含其余类型, got %q", dist)
	}
}

func TestAuditSummaryText(t *testing.T) {
	fs := []conf.AiAuditFinding{{RuleName: "SQL注入"}, {RuleName: "SQL注入"}, {RuleName: "命令执行"}}
	s := auditSummaryText(10, 3, fs)
	if !strings.Contains(s, "原始命中 10 条") || !strings.Contains(s, "去重后 3 条") {
		t.Fatalf("摘要应含去重前后规模, got %q", s)
	}
	if !strings.Contains(s, "类型分布") || !strings.Contains(s, "SQL注入 2") {
		t.Fatalf("摘要应含类型分布, got %q", s)
	}
}
