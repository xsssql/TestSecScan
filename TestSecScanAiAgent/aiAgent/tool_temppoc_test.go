package aiAgent

// tool_temppoc_test.go —— 「临时 POC 验证」工具 run_temp_poc 护栏（2026-09-20）
//
// 覆盖：工具注册且不被白名单裁掉、描述教会模型关键用法（含"临时 vs 通用"的边界）、
// 入参护栏（poc_type / 模板 / 目标 / 跨任务，都在发请求之前报错）、
// 以及提示词是否引导。**重点是"临时验证不落库"这条语义必须写在描述里**——
// 用户明确要求："通用模版才加入 POC 模版列表，临时只针对这个任务有效的则不要加入"。

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestRunTempPocRegisteredAndKept 工具必须注册、可执行、且在窄白名单下仍被保留
func TestRunTempPocRegisteredAndKept(t *testing.T) {
	tool := getToolByName(buildToolRegistry(), "run_temp_poc")
	if tool == nil {
		t.Fatal("工具表里没有 run_temp_poc")
	}
	if tool.Execute == nil || tool.Danger {
		t.Fatal("run_temp_poc 应可执行且非危险级（只读探测；写库另有 generate_poc/report_vuln）")
	}
	kept := filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"})
	names := map[string]bool{}
	for _, tl := range kept {
		names[tl.Name] = true
	}
	if !names["run_temp_poc"] {
		t.Fatal("run_temp_poc 被技能白名单裁掉了 —— 内置技能库不含该工具名时必须强制保留")
	}
	// 旧名不应再存在于注册表（改名后残留会让模型调用一个不存在的工具）
	if getToolByName(buildToolRegistry(), "run_yaml_poc") != nil {
		t.Fatal("run_yaml_poc 已改名为 run_temp_poc，注册表里不应再有旧名")
	}
}

// TestRunTempPocDescriptionTeaches 描述必须教会模型关键用法与"临时 vs 通用"边界
func TestRunTempPocDescriptionTeaches(t *testing.T) {
	desc := runTempPocTool().Description
	for _, kw := range []string{
		"run_temp_poc", "generate_poc", "落库", // 临时 vs 通用（核心语义）
		"poc_type", "yaml", "go", // 两种形态
		"RequestConfigs", "MatchRules", "Payloads", "$payload", // yaml 结构
		"BaselineIndex", "DeltaMs", // 耗时基线
		"Exchanges", "findings", // 取证
		"source_hex", "source_b64", // go 源码编码
		"builtin_detect", "batch_request", // 与另两个工具的分工
	} {
		if !strings.Contains(desc, kw) {
			t.Fatalf("工具描述缺少关键词 %q（模型据此才能用对）", kw)
		}
	}
	// 必须明确"只跑不存"
	if !strings.Contains(desc, "只跑不存") {
		t.Fatal("描述必须明确本工具**只跑不存**（否则模型会把临时验证当沉淀入口）")
	}
	// 参数 schema 必须同时有 yaml 与 go 两套
	props, _ := runTempPocTool().Parameters["properties"].(map[string]any)
	if props == nil {
		t.Fatal("缺少 parameters.properties")
	}
	for _, k := range []string{"poc_type", "vulnForm", "formYaml", "source", "source_hex", "source_b64", "url"} {
		if _, ok := props[k]; !ok {
			t.Fatalf("参数表缺 %q", k)
		}
	}
}

// TestTempPocTypeParse poc_type 解析：默认 yaml、go 可用、非法值明确报错
func TestTempPocTypeParse(t *testing.T) {
	if v, e := tempPocType(map[string]any{}); v != "yaml" || e != "" {
		t.Fatalf("缺省应为 yaml: %q %q", v, e)
	}
	if v, e := tempPocType(map[string]any{"poc_type": "GO"}); v != "go" || e != "" {
		t.Fatalf("大小写不敏感应识别 go: %q %q", v, e)
	}
	if _, e := tempPocType(map[string]any{"poc_type": "wasm"}); e == "" {
		t.Fatal("非法 poc_type（wasm）应报错并说明只支持 yaml/go")
	}
}

// TestTempPocGoSourceParse go 源码解析：三种编码 + 缺参报错
func TestTempPocGoSourceParse(t *testing.T) {
	// 明文
	if src, e := tempPocGoSource(map[string]any{"source": "package main\nfunc main(){}"}); e != "" ||
		!strings.Contains(src, "package main") {
		t.Fatalf("明文 source 解析失败: %q %q", src, e)
	}
	// hex 优先于 b64/source
	hexSrc := "0x" + "7061636b616765206d61696e" // "package main"
	if src, e := tempPocGoSource(map[string]any{"source_hex": hexSrc, "source": "WRONG"}); e != "" ||
		!strings.Contains(src, "package main") {
		t.Fatalf("hex 应优先且解码正确: %q %q", src, e)
	}
	// 非法 hex
	if _, e := tempPocGoSource(map[string]any{"source_hex": "0xZZ"}); e == "" {
		t.Fatal("非法 hex 应报错")
	}
	// 缺参
	if _, e := tempPocGoSource(map[string]any{}); e == "" ||
		!strings.Contains(e, "source") {
		t.Fatalf("缺源码应报错并指明字段: %q", e)
	}
}

// TestRunTempPocGuards 入参护栏：全部在发请求之前报错，且指明缺什么
func TestRunTempPocGuards(t *testing.T) {
	s := &Session{}
	s.Task.TaskIde = "task-abc"

	// ① yaml 形态缺模板
	res := executeRunTempPoc(t.Context(), map[string]any{"url": "http://t.com/"}, s)
	if res.Success || !strings.Contains(res.Output, "vulnForm") {
		t.Fatalf("缺模板应报错并指明 vulnForm/formYaml，实际 %s", res.Output)
	}
	// ② go 形态缺源码
	res = executeRunTempPoc(t.Context(), map[string]any{"poc_type": "go", "url": "http://t.com/"}, s)
	if res.Success || !strings.Contains(res.Output, "source") {
		t.Fatalf("go 形态缺源码应报错并指明 source，实际 %s", res.Output)
	}
	// ③ 有模板但缺目标
	res = executeRunTempPoc(t.Context(), map[string]any{"formYaml": "Name: x\n"}, s)
	if res.Success || !strings.Contains(res.Output, "url") {
		t.Fatalf("缺目标应报错并指明 url，实际 %s", res.Output)
	}
	// ④ task_ide 只能填本会话任务
	res = executeRunTempPoc(t.Context(), map[string]any{
		"formYaml": "Name: x\n", "url": "http://t.com/", "task_ide": "task-other",
	}, s)
	if res.Success || !strings.Contains(res.Output, "本会话") {
		t.Fatalf("跨任务 task_ide 应被拒，实际 %s", res.Output)
	}
	// ⑤ 非法 poc_type
	res = executeRunTempPoc(t.Context(), map[string]any{"poc_type": "wasm", "url": "http://t.com/"}, s)
	if res.Success || !strings.Contains(res.Output, "poc_type") {
		t.Fatalf("非法 poc_type 应被拒，实际 %s", res.Output)
	}
}

// TestPromptMentionsTempPoc 系统提示词要引导使用该工具，并写清"临时 vs 通用"
func TestPromptMentionsTempPoc(t *testing.T) {
	for _, tc := range []struct {
		name string
		task conf.AiPentestTask
	}{
		{"漏洞验证", conf.AiPentestTask{TargetScope: []string{"a.com"}}},
		{"任务级渗透", conf.AiPentestTask{TargetScope: []string{"a.com"}, TaskLevel: true}},
	} {
		msg := buildSystemMessage(tc.task).Content
		if !strings.Contains(msg, "run_temp_poc") {
			t.Fatalf("%s 的系统提示词未提到 run_temp_poc", tc.name)
		}
		for _, kw := range []string{"Payloads", "BaselineIndex", "Exchanges", "poc_type", "只跑不存"} {
			if !strings.Contains(msg, kw) {
				t.Fatalf("%s 提示词应讲清 %q", tc.name, kw)
			}
		}
		// 必须讲清"通用才沉淀"（用户明确要求）
		if !strings.Contains(msg, "generate_poc") {
			t.Fatalf("%s 提示词应说明「临时 vs 通用」的边界（generate_poc）", tc.name)
		}
	}
}

// TestGeneratePocDescriptionMentionsTempBoundary generate_poc 描述要说明"只沉淀通用模板"
func TestGeneratePocDescriptionMentionsTempBoundary(t *testing.T) {
	tool := getToolByName(buildToolRegistry(), "generate_poc")
	if tool == nil {
		t.Fatal("工具表里没有 generate_poc")
	}
	for _, kw := range []string{"vulnForm", "formYaml", "run_temp_poc", "allow_hardcoded_target"} {
		if !strings.Contains(tool.Description, kw) {
			t.Fatalf("generate_poc 描述缺少 %q（临时/通用边界与硬编码逃生口都要讲清）", kw)
		}
	}
	props, _ := tool.Parameters["properties"].(map[string]any)
	if props == nil {
		t.Fatal("generate_poc 缺少 parameters.properties")
	}
	for _, k := range []string{"vulnForm", "formYaml", "allow_hardcoded_target"} {
		if _, ok := props[k]; !ok {
			t.Fatalf("generate_poc 参数表缺 %q", k)
		}
	}
	// Go 形态参数必须保留（向后兼容）
	for _, k := range []string{"source", "source_hex", "source_b64"} {
		if _, ok := props[k]; !ok {
			t.Fatalf("generate_poc 不应丢掉 Go 形态参数 %q", k)
		}
	}
}
