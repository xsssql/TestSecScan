package aiFun

import (
	"encoding/base64"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestAiBannedEnforcer_LoadAndBlock 测试禁止技能加载与精确匹配
func TestAiBannedEnforcer_LoadAndBlock(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	payload := &conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{
				Name:        "write",
				SkillNames:  []string{"post_content", "update_entry"},
				Description: "禁止发布内容",
			},
			{
				Name:        "delete",
				SkillNames:  []string{"delete_*"},
				Description: "禁止删除",
			},
		},
	}

	enforcer.LoadFromPayload(payload)

	// 精确匹配
	if !enforcer.IsBlocked("post_content") {
		t.Error("post_content 应被禁止")
	}
	if !enforcer.IsBlocked("update_entry") {
		t.Error("update_entry 应被禁止")
	}

	// 大小写不敏感
	if !enforcer.IsBlocked("POST_CONTENT") {
		t.Error("大小写应不敏感")
	}
	if !enforcer.IsBlocked("Update_Entry") {
		t.Error("大小写应不敏感")
	}

	// 通配符匹配
	if !enforcer.IsBlocked("delete_user") {
		t.Error("delete_* 应匹配 delete_user")
	}
	if !enforcer.IsBlocked("delete_record") {
		t.Error("delete_* 应匹配 delete_record")
	}

	// 未禁止的技能
	if enforcer.IsBlocked("upload_file") {
		t.Error("upload_file 不应被禁止")
	}
	if enforcer.IsBlocked("http_request") {
		t.Error("http_request 不应被禁止")
	}
	if enforcer.IsBlocked("") {
		t.Error("空字符串永远不拦截")
	}
}

// TestAiBannedEnforcer_EmptyPayload 测试空载荷清空列表
func TestAiBannedEnforcer_EmptyPayload(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content"}, Description: "禁止"},
		},
	})

	if !enforcer.IsBlocked("post_content") {
		t.Error("应已加载禁止技能")
	}

	// nil 载荷清空
	enforcer.LoadFromPayload(nil)
	if enforcer.IsBlocked("post_content") {
		t.Error("nil 载荷应清空禁止列表")
	}

	// 空 BannedSkills 也清空
	enforcer.LoadFromPayload(&conf.AiTaskPayload{BannedSkills: nil})
	if enforcer.IsBlocked("post_content") {
		t.Error("空 BannedSkills 应清空禁止列表")
	}

	// SkillNames 为空的条目跳过（不添加任何禁止项）
	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{}, Description: "禁止"},
		},
	})
	if enforcer.IsBlocked("post_content") {
		t.Error("SkillNames 为空的条目不应添加禁止项")
	}
}

// TestAiBannedEnforcer_BlockLog 测试拦截记录日志
func TestAiBannedEnforcer_BlockLog(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content"}, Description: "禁止发布内容"},
		},
	})

	blocked, reason := enforcer.Block("post_content", "LLM wants to post")
	if !blocked {
		t.Error("应返回 blocked=true")
	}
	if !strings.Contains(reason, "禁止发布内容") {
		t.Errorf("原因应包含禁止原因描述，得到: %s", reason)
	}
	if !strings.Contains(reason, "post_content") {
		t.Errorf("原因应包含技能名称，得到: %s", reason)
	}

	logs := enforcer.GetBlockedLogs()
	if len(logs) != 1 {
		t.Errorf("应有 1 条拦截记录，得到 %d", len(logs))
	}
	if logs[0].SkillName != "post_content" {
		t.Errorf("日志 SkillName 应为 post_content，得到: %s", logs[0].SkillName)
	}
	if logs[0].LLMReason != "LLM wants to post" {
		t.Errorf("日志 LLMReason 应为传入值，得到: %s", logs[0].LLMReason)
	}
}

// TestAiBannedEnforcer_BlockNonBanned 测试非禁止技能返回空
func TestAiBannedEnforcer_BlockNonBanned(t *testing.T) {
	enforcer := NewAiBannedEnforcer()
	blocked, reason := enforcer.Block("http_request", "some reason")
	if blocked {
		t.Error("未禁止的技能应返回 blocked=false")
	}
	if reason != "" {
		t.Error("未禁止的技能应返回空原因")
	}
}

// TestAiBannedEnforcer_Report 测试报告生成
func TestAiBannedEnforcer_Report(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	report := enforcer.GetReport()
	if !strings.Contains(report, "禁止技能策略") {
		t.Error("报告应包含标题")
	}
	if strings.Contains(report, "本次任务有以下禁止技能限制") {
		t.Error("空列表报告不应包含禁止技能段落")
	}

	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content"}, Description: "禁止发布"},
		},
	})

	report = enforcer.GetReport()
	if !strings.Contains(report, "禁止技能策略") {
		t.Error("报告应包含标题")
	}
	if !strings.Contains(report, "post_content") {
		t.Error("报告应包含禁止技能名称")
	}
	if !strings.Contains(report, "write") {
		t.Error("报告应包含分类名称")
	}
	if !strings.Contains(report, "本次拦截记录") {
		t.Error("报告应包含拦截记录段落")
	}
}

// TestAiBannedEnforcer_Stats 测试统计信息
func TestAiBannedEnforcer_Stats(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	banned, blocked := enforcer.GetStats()
	if banned != 0 || blocked != 0 {
		t.Errorf("空强制器统计应为 0, 0，得到 %d, %d", banned, blocked)
	}

	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content", "update_entry"}, Description: "禁止"},
		},
	})

	// 2026-09-05 起任务下发叠加在内置基线之上：预期 = 任务 2 项 + 内置基线展开项
	banned, blocked = enforcer.GetStats()
	expect := 2 + builtinBannedCount()
	if banned != expect {
		t.Errorf("禁止项应为 %d（任务 2 + 内置基线 %d），得到 %d", expect, builtinBannedCount(), banned)
	}

	enforcer.Block("post_content", "test")
	banned, blocked = enforcer.GetStats()
	if blocked != 1 {
		t.Errorf("拦截次数应为 1，得到 %d", blocked)
	}
}

// TestAiBannedEnforcer_Clear 测试清空
func TestAiBannedEnforcer_Clear(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content"}, Description: "禁止"},
		},
	})
	enforcer.Block("post_content", "test")

	enforcer.Clear()
	if enforcer.IsBlocked("post_content") {
		t.Error("Clear 后 post_content 不应再被禁止")
	}
	logs := enforcer.GetBlockedLogs()
	if len(logs) != 0 {
		t.Errorf("Clear 后拦截日志应为空，得到 %d 条", len(logs))
	}
}

// TestAiBannedEnforcer_BuiltinBaseline 测试内置危险操作基线（2026-09-05 新增）
// 任何任务（含空载荷）都安装基线：删除/执行/爬取类工具名永远被拦截
func TestAiBannedEnforcer_BuiltinBaseline(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	// 空载荷（nil）也安装基线
	enforcer.LoadFromPayload(nil)
	for _, name := range []string{"delete_user", "drop_table", "truncate_log", "remove_file", "clear_cache", "rm_data", "shell_exec", "exec_command", "run_cmd", "scrape_all", "mass_scan", "crawl_all"} {
		if !enforcer.IsBlocked(name) {
			t.Errorf("内置基线应拦截 %s", name)
		}
	}
	// 正常只读工具不受影响
	for _, name := range []string{"http_request", "get_vuln_list", "read_audit_file", "oob_check_hits"} {
		if enforcer.IsBlocked(name) {
			t.Errorf("内置基线不应拦截 %s", name)
		}
	}

	// 任务下发可叠加，但不能解除基线
	enforcer.LoadFromPayload(&conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content"}, Description: "禁止发布"},
		},
	})
	if !enforcer.IsBlocked("post_content") {
		t.Error("任务下发项应叠加生效")
	}
	if !enforcer.IsBlocked("delete_user") {
		t.Error("内置基线不能被任务载荷解除")
	}
}

// TestAiBannedEnforcer_HttpContentBlock 测试 http_request 内容级危险操作拦截（2026-09-05 新增）
func TestAiBannedEnforcer_HttpContentBlock(t *testing.T) {
	enforcer := NewAiBannedEnforcer()
	enforcer.LoadFromPayload(nil)

	// DELETE 方法：一律拦截
	blocked, reason := enforcer.Block("http_request", `{"url":"https://target.com/api/users/1","method":"DELETE"}`)
	if !blocked {
		t.Error("DELETE 请求应被内置基线拦截")
	}
	if !strings.Contains(reason, "DELETE") {
		t.Errorf("拦截原因应说明 DELETE，得到: %s", reason)
	}

	// 写方法 + 删除类 URL：拦截
	blocked, _ = enforcer.Block("http_request", `{"url":"https://target.com/api/deleteUser","method":"POST"}`)
	if !blocked {
		t.Error("POST 到删除类 URL 应被拦截")
	}

	// 破坏性 SQL（明文 body）：拦截
	blocked, reason = enforcer.Block("http_request", `{"url":"https://target.com/api/list","method":"GET","body":"a=1; DROP TABLE users"}`)
	if !blocked {
		t.Error("含 DROP TABLE 的请求应被拦截")
	}
	if !strings.Contains(reason, "drop table") {
		t.Errorf("拦截原因应包含命中特征，得到: %s", reason)
	}

	// 破坏性 SQL（body_b64 编码）：解码后拦截
	// "x=1; INSERT INTO logs VALUES(1)" 的 base64
	b64 := base64.StdEncoding.EncodeToString([]byte("x=1; INSERT INTO logs VALUES(1)"))
	blocked, _ = enforcer.Block("http_request", `{"url":"https://target.com/api/search","method":"GET","body_b64":"base64:`+b64+`"}`)
	if !blocked {
		t.Error("body_b64 解码后含 INSERT INTO 的请求应被拦截")
	}

	// 正常只读验证不受影响：GET 登录页、GET 布尔盲注 payload
	for _, args := range []string{
		`{"url":"https://target.com/login","method":"GET"}`,
		`{"url":"https://target.com/item?id=1 AND 1=1","method":"GET"}`,
		`{"url":"https://target.com/api/login","method":"POST","body":"{\"user\":\"a\",\"pwd\":\"b\"}"}`,
	} {
		if blocked, _ := enforcer.Block("http_request", args); blocked {
			t.Errorf("正常验证请求不应被拦截: %s", args)
		}
	}

	// 非法 JSON 入参不拦截（静默放过）
	if blocked, _ := enforcer.Block("http_request", "not json"); blocked {
		t.Error("非法 JSON 入参不应拦截")
	}
}

// TestNormalizeSkillName 测试规范化函数
func TestNormalizeSkillName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"post_content", "post_content"},
		{"POST_CONTENT", "post_content"},
		{"  http_request  ", "http_request"},
		{"", ""},
		{"  ", ""},
	}

	for _, tt := range tests {
		got := normalizeSkillName(tt.input)
		if got != tt.expected {
			t.Errorf("normalizeSkillName(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

// TestIsGlobMatch 测试通配符匹配
func TestIsGlobMatch(t *testing.T) {
	tests := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"delete_*", "delete_user", true},
		{"delete_*", "delete_record", true},
		{"delete_*", "delete", false}, // * 匹配 "_" 及后续内容；pattern="delete_" literal，name="delete" 更短，* 无法补齐缺失字符
		{"delete_*", "del_user", false},
		{"*_request", "http_request", true},
		{"*_request", "https_request", true},
		{"*_request", "request", false}, // pattern 末尾 "_request"，name="request" 更短，无法匹配 "_" 前缀字符
		{"*_request", "httprequest", false},
		{"a*b*c", "axxxbyyyc", true},
		{"a*b*c", "abbbc", true},
		{"a*b*c", "abc", true},
		{"a*b*c", "axb", false},
		{"exact", "exact", false}, // 不含 * 返回 false
		// 边界：suffix/pfx 为空
		{"post*", "post", true}, // * 匹配空尾串
		{"post*", "post_update", true},
		{"*_tool", "_tool", true}, // * 匹配空前缀
		{"*_tool", "my_tool", true},
	}

	for _, tt := range tests {
		got := isGlobMatch(tt.pattern, tt.name)
		if got != tt.want {
			t.Errorf("isGlobMatch(%q, %q) = %v, want %v", tt.pattern, tt.name, got, tt.want)
		}
	}
}

// TestAiBannedEnforcer_BannedCountMatchesSkillNames 测试禁止项数量与 SkillNames 总数一致
func TestAiBannedEnforcer_BannedCountMatchesSkillNames(t *testing.T) {
	enforcer := NewAiBannedEnforcer()

	payload := &conf.AiTaskPayload{
		BannedSkills: []conf.AiBannedSkill{
			{Name: "write", SkillNames: []string{"post_content", "update_entry", "edit_item"}, Description: "禁止写操作"},
			{Name: "delete", SkillNames: []string{"delete_user", "delete_record"}, Description: "禁止删除"},
			{Name: "exec", SkillNames: []string{"run_cmd"}, Description: "禁止执行"},
		},
	}

	enforcer.LoadFromPayload(payload)

	// 2026-09-05 起任务下发叠加在内置基线之上：预期 = 任务展开 6 项 + 内置基线展开项
	banned, _ := enforcer.GetStats()
	expected := 3 + 2 + 1 + builtinBannedCount() // 展开后的总禁止项数（任务 + 内置基线）
	if banned != expected {
		t.Errorf("禁止项总数应为 %d，得到 %d", expected, banned)
	}

	// 全部精确匹配
	for _, skill := range []string{"post_content", "update_entry", "edit_item", "delete_user", "delete_record", "run_cmd"} {
		if !enforcer.IsBlocked(skill) {
			t.Errorf("%s 应被禁止", skill)
		}
	}
}
