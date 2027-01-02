package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ---------------------------------------------------------------------------
// 盲点演化（ARTEX 第四轮 F3）
// ---------------------------------------------------------------------------

func negWithScope(id, host, path, method, actor string, untested ...string) ledgerFact {
	f := ledgerFact{ID: id, Outcome: factOutNegative, Summary: "neg " + id, Verified: true,
		Scope: &factScope{Host: host, Path: path, Method: method, Actor: actor, Untested: untested}}
	return f
}

func TestBlindSpotClearedByNewerVerifiedSameScope(t *testing.T) {
	old := negWithScope("f-0001", "a.test", "/admin", "GET", "anon", "other_roles", "POST")
	newer := ledgerFact{ID: "f-0002", Outcome: factOutVerified, Summary: "admin role tested", Verified: true,
		Scope: &factScope{Host: "a.test", Path: "/admin", Method: "GET", Actor: "admin"}}
	view := collectBlindSpots([]ledgerFact{old, newer}, 10)
	if len(view.StillOpen) != 0 {
		t.Fatalf("同作用域已有新结论，旧盲点应被消除，实际 %+v", view.StillOpen)
	}
}

func TestBlindSpotNotClearedByBlocked(t *testing.T) {
	old := negWithScope("f-0001", "a.test", "/admin", "GET", "anon", "other_roles")
	blocked := ledgerFact{ID: "f-0002", Outcome: factOutBlocked, Summary: "WAF", Scope: &factScope{Host: "a.test", Path: "/admin", Method: "GET", Actor: "admin"}}
	view := collectBlindSpots([]ledgerFact{old, blocked}, 10)
	if len(view.StillOpen) != 1 || view.StillOpen[0].ID != "f-0001" {
		t.Fatalf("受阻不是结论，不得抹掉盲点，实际 %+v", view.StillOpen)
	}
}

func TestBlindSpotDifferentScopeSurvives(t *testing.T) {
	old := negWithScope("f-0001", "a.test", "/admin", "GET", "anon", "other_roles")
	otherPath := ledgerFact{ID: "f-0002", Outcome: factOutVerified, Summary: "other path ok",
		Scope: &factScope{Host: "a.test", Path: "/api/users", Method: "GET", Actor: "admin"}}
	otherMethod := ledgerFact{ID: "f-0003", Outcome: factOutVerified, Summary: "post ok",
		Scope: &factScope{Host: "a.test", Path: "/admin", Method: "POST", Actor: "admin"}}
	for _, newer := range []ledgerFact{otherPath, otherMethod} {
		view := collectBlindSpots([]ledgerFact{old, newer}, 10)
		if len(view.StillOpen) != 1 {
			t.Fatalf("不同表面 / 方法的结论不应消除盲点（%s），实际 %+v", newer.ID, view.StillOpen)
		}
	}
	// 换 actor 的无遗留维度结论**要**消除旧盲点（与 ARTEX 的有意差异，见 scopeKey 注释）
	byAdmin := ledgerFact{ID: "f-0004", Outcome: factOutVerified, Summary: "admin ok",
		Scope: &factScope{Host: "a.test", Path: "/admin", Method: "GET", Actor: "admin"}}
	if view := collectBlindSpots([]ledgerFact{old, byAdmin}, 10); len(view.StillOpen) != 0 {
		t.Fatalf("换 actor 补测后旧盲点应消除，实际 %+v", view.StillOpen)
	}
}

func TestBlindSpotURLInHostKeyedWithPath(t *testing.T) {
	old := negWithScope("f-0001", "a.test/admin", "", "GET", "anon", "other_roles")
	newer := ledgerFact{ID: "f-0002", Outcome: factOutNegative, Summary: "all tested", Verified: true,
		Scope: &factScope{Host: "a.test", Path: "/admin", Method: "GET", Actor: "anon"}}
	view := collectBlindSpots([]ledgerFact{old, newer}, 10)
	if len(view.StillOpen) != 0 {
		t.Fatalf("URL 放进 host 与拆成 host+path 应视为同一作用域，实际 %+v", view.StillOpen)
	}
}

func TestUnscopedNegativeWarning(t *testing.T) {
	cases := []struct {
		name string
		f    ledgerFact
		want bool
	}{
		{"无 scope", ledgerFact{Outcome: factOutNegative}, true},
		{"缺 method", negWithScope("f", "a.test", "/x", "", "anon"), true},
		{"缺 actor", negWithScope("f", "a.test", "/x", "POST", ""), true},
		{"完整", negWithScope("f", "a.test", "/x", "POST", "anon"), false},
		{"非否定", ledgerFact{Outcome: factOutVerified}, false},
	}
	for _, c := range cases {
		got := unscopedNegativeWarning(c.f) != ""
		if got != c.want {
			t.Errorf("%s: want warn=%v got %v", c.name, c.want, got)
		}
	}
	view := collectBlindSpots([]ledgerFact{{ID: "f-0009", Outcome: factOutNegative, Summary: "403"}}, 10)
	if len(view.Unscoped) != 1 {
		t.Fatalf("无作用域否定事实应单列，实际 %+v", view.Unscoped)
	}
	if lines := renderBlindSpotLines(view); !strings.Contains(lines, "未写作用域") {
		t.Fatalf("面板应提示未写作用域：%s", lines)
	}
}

// ---------------------------------------------------------------------------
// 攻击链感知器（ARTEX 第四轮 F4）
// ---------------------------------------------------------------------------

func TestClassifyFindingText(t *testing.T) {
	cases := map[string]string{
		"SQL注入-联合注入":           "sqli",
		"命令注入 RCE":             "rce",
		"PostgreSQL CVE 命令执行":  "rce",
		"任意文件读取":               "file_read",
		"Path Traversal":       "file_read",
		"SSRF":                 "ssrf",
		"反射型 XSS":              "xss",
		"文件上传绕过":               "upload",
		"未授权访问":                "",
		"信息泄露 - 注入点疑似存在":       "",
		"Java 反序列化 (deserial)": "rce",
	}
	for text, want := range cases {
		if got := classifyFindingText(text); got != want {
			t.Errorf("%q: want %q got %q", text, want, got)
		}
	}
}

func finding(name, u string) conf.AiFindingReport {
	return conf.AiFindingReport{Name: name, URL: u, Description: ""}
}

func TestPerceiveLfiChainAndSuppression(t *testing.T) {
	fs := []conf.AiFindingReport{finding("任意文件读取", "http://a.test/download?file=../../etc/passwd")}
	chains := perceiveUnlockedChains(fs, nil, nil, nil, true)
	if len(chains) != 1 || chains[0].RuleID != "lfi_to_secret" || chains[0].Host != "a.test" {
		t.Fatalf("应解锁 lfi_to_secret @a.test，实际 %+v", chains)
	}
	// 台账里已经在读配置 → 抑制
	facts := []ledgerFact{{ID: "f-1", Outcome: factOutVerified, Summary: "已读取 .env 配置文件"}}
	if got := perceiveUnlockedChains(fs, facts, nil, nil, true); len(got) != 0 {
		t.Fatalf("已在读 .env 时应抑制，实际 %+v", got)
	}
	// 已上报 RCE → 不再提示文件读取链
	fs2 := append(fs, finding("命令执行 RCE", "http://a.test/x"))
	if got := perceiveUnlockedChains(fs2, nil, nil, nil, true); len(got) != 0 {
		t.Fatalf("已有 RCE 时应抑制，实际 %+v", got)
	}
	// 受阻 / 未完成的事实不参与抑制
	factsBlocked := []ledgerFact{{ID: "f-2", Outcome: factOutBlocked, Summary: "读 .env 被 WAF 拦截"}}
	if got := perceiveUnlockedChains(fs, factsBlocked, nil, nil, true); len(got) != 1 {
		t.Fatalf("受阻事实不应抑制攻击链，实际 %+v", got)
	}
}

func TestPerceiveXssNeedsPrivilegedSurface(t *testing.T) {
	fs := []conf.AiFindingReport{finding("反射型 XSS", "http://a.test/search?q=x")}
	if got := perceiveUnlockedChains(fs, nil, nil, []string{"a.test/search"}, true); len(got) != 0 {
		t.Fatalf("没有特权功能表面时不应解锁 XSS 链，实际 %+v", got)
	}
	got := perceiveUnlockedChains(fs, nil, nil, []string{"a.test/search", "a.test/admin/users"}, true)
	if len(got) != 1 || got[0].RuleID != "xss_to_privileged" {
		t.Fatalf("有管理表面时应解锁 XSS 链，实际 %+v", got)
	}
}

func TestPerceiveAISurfaceWithoutFinding(t *testing.T) {
	got := perceiveUnlockedChains(nil, nil, nil, []string{"api.test/v1/chat/completions"}, true)
	if len(got) != 1 || got[0].RuleID != "ai_surface_chain" || got[0].Host != "api.test" {
		t.Fatalf("AI 表面无需漏洞即应解锁，实际 %+v", got)
	}
	if !strings.Contains(got[0].NextAction, "OOB") {
		t.Fatalf("OOB 可用时应提示用 OOB 证明：%s", got[0].NextAction)
	}
	got = perceiveUnlockedChains(nil, nil, nil, []string{"api.test/v1/chat/completions"}, false)
	if strings.Contains(got[0].NextAction, "OOB") {
		t.Fatalf("OOB 不可用时不得承诺 OOB 路径：%s", got[0].NextAction)
	}
	// 泛词不算 AI 表面
	if got := perceiveUnlockedChains(nil, nil, nil, []string{"a.test/agent/list", "a.test/prompt/page"}, true); len(got) != 0 {
		t.Fatalf("agent/prompt 泛词不应命中 AI 表面，实际 %+v", got)
	}
}

func TestPerceiveChainsSortedAndCapped(t *testing.T) {
	fs := []conf.AiFindingReport{
		finding("文件上传", "http://a.test/up"),
		finding("SQL注入-报错注入", "http://a.test/q"),
		finding("任意文件读取", "http://a.test/dl"),
	}
	got := perceiveUnlockedChains(fs, nil, nil, nil, true)
	if len(got) != 3 {
		t.Fatalf("应解锁 3 条，实际 %d", len(got))
	}
	if got[0].Priority < got[1].Priority || got[1].Priority < got[2].Priority {
		t.Fatalf("应按优先级降序：%+v", got)
	}
	lines := renderChainLines(got)
	if !strings.Contains(lines, "已解锁的攻击链") || strings.Count(lines, "下一步") != 3 {
		t.Fatalf("面板渲染不符：%s", lines)
	}
}

func TestChainHostOf(t *testing.T) {
	for in, want := range map[string]string{
		"http://a.test/x?y=1":  "a.test",
		"https://b.test:8443/": "b.test:8443",
		"tcp://c.test:6379":    "c.test:6379",
		"d.test:80/x":          "d.test:80",
		"":                     "",
	} {
		if got := chainHostOf(in); got != want {
			t.Errorf("%q: want %q got %q", in, want, got)
		}
	}
}
