package aiAgent

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestReportVulnToolRegistered report_vuln 工具已注册且为安全级（只写本任务漏洞记录）
func TestReportVulnToolRegistered(t *testing.T) {
	tool := getToolByName(buildToolRegistry(), "report_vuln")
	if tool == nil {
		t.Fatal("report_vuln 未注册")
	}
	// 必须 PermSafe：若为 PermConfirm，无人值守（默认 policy=deny）下会被拦，AI 发现进不了扫描结果
	if tool.Perm != PermSafe {
		t.Errorf("report_vuln 应为 PermSafe（须在无人值守下可执行）, got %v", tool.Perm)
	}
	if getToolByName(buildToolRegistry(), "generate_poc") == nil {
		t.Fatal("generate_poc 应仍注册（写全局 POC 模板库）")
	}
}

// TestReportVulnSurvivesSkillWhitelist 防回归（2026-09-12）：技能白名单非空时必须仍保留 report_vuln。
//
// 技能白名单由控制器 aiCollectSkillTools 取「全部启用技能绑定工具的并集」生成，
// 而内置技能库（service/AiSeedSkillLibrary.go）均早于 report_vuln 存在、不含该工具名。
// 修复前 newSession 只对 finish 做强制保留，report_vuln 被白名单过滤 → LLM 的工具表里没有它
// → AI 新发现无法写入扫描结果（用户实测：AI 验证时发现新 RCE，扫描结果树里没有）。
// 此前的 TestReportVulnToolRegistered 只断言全量注册表，未覆盖过滤后的会话注册表，故漏检。
func TestReportVulnSurvivesSkillWhitelist(t *testing.T) {
	// 模拟真实控制器下发的白名单形状（取自内置技能库并集，真实且不含 report_vuln）
	whitelist := []string{
		"list_scan_nodes", "request_vuln_verify", "get_vuln_detail",
		"oob_get_domain", "oob_generate_payload", "oob_check_hits",
		"http_request", "extract_regex", "file_write",
	}
	for _, n := range whitelist {
		if n == "report_vuln" {
			t.Fatal("测试前置错误：白名单不应包含 report_vuln（须模拟真实技能库并集）")
		}
	}

	s := newSession(conf.AiPentestTask{SkillToolNames: whitelist}, conf.AiConfig{}, nil, "")

	if getToolByName(s.Tools, "report_vuln") == nil {
		t.Fatal("技能白名单非空时 report_vuln 被过滤：AI 无法上报新发现漏洞（回归）")
	}
	if getToolByName(s.Tools, "finish") == nil {
		t.Fatal("finish 应始终保留（任务须能收尾）")
	}
	// 过滤逻辑本身仍须生效：白名单内保留、白名单外剔除
	if getToolByName(s.Tools, "http_request") == nil {
		t.Fatal("白名单内工具 http_request 应保留")
	}
	if getToolByName(s.Tools, "browser_navigate") != nil {
		t.Fatal("白名单外工具 browser_navigate 应被过滤")
	}
}

// TestBrowserTabToolsSurviveWhitelist 白名单只要含任一 browser_* 工具，就保留整套浏览器工具
// （2026-09-13 根因回归：内置技能只绑定 browser_navigate/screenshot 等，不含 browser_new_tab，
// 按名称逐个保留会漏项 → AI 无法新建标签页，卡在加载超时的页面上无法脱身，表现「browser 总是失败」）。
func TestBrowserTabToolsSurviveWhitelist(t *testing.T) {
	// 模拟真实技能并集形状：含部分浏览器工具，但**不含** browser_new_tab/switch_tab/close_tab
	whitelist := []string{
		"http_request", "browser_navigate", "browser_screenshot", "browser_get_text",
		"extract_regex", "oob_check_hits",
	}
	s := newSession(conf.AiPentestTask{SkillToolNames: whitelist}, conf.AiConfig{}, nil, "")

	for _, n := range []string{"browser_navigate", "browser_new_tab", "browser_list_tabs", "browser_switch_tab", "browser_close_tab"} {
		if getToolByName(s.Tools, n) == nil {
			t.Errorf("白名单含 browser_* 时应保留整套浏览器工具，但 %s 被过滤（回归）", n)
		}
	}
	// 过滤逻辑仍须生效：白名单外、且非浏览器类工具照旧剔除
	if getToolByName(s.Tools, "file_write") != nil {
		t.Error("白名单外非浏览器工具 file_write 应仍被过滤")
	}

	// 反向：白名单完全不含 browser_* 时，浏览器工具仍应全部剔除（保持原语义）
	s2 := newSession(conf.AiPentestTask{SkillToolNames: []string{"http_request", "extract_regex"}}, conf.AiConfig{}, nil, "")
	if getToolByName(s2.Tools, "browser_navigate") != nil {
		t.Error("白名单不含 browser_* 时不应保留浏览器工具")
	}
}

// TestReportVulnMissingArgs 缺必填参数应报错而非 panic
func TestReportVulnMissingArgs(t *testing.T) {
	s := &Session{}
	res := executeReportVuln(nil, map[string]any{}, s)
	if res.Success {
		t.Error("缺 name/url 应失败")
	}
	res = executeReportVuln(nil, map[string]any{"name": "x", "url": "http://a"}, s)
	if res.Success {
		t.Error("缺 rank 应失败")
	}
}
