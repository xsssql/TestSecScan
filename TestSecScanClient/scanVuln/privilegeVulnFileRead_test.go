package scanVuln

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// privilegeVulnFileRead_test.go 任意文件读取（vuln-000017）检测器与"AI 临时增删 payload"接口（2026-09-17）
//
// 用户要求：① 内置读取的文件放**专项规则**里方便用户增删；② 作为 AI 工具暴露；
// ③ AI 必须能**临时增删**读取的文件（如 ../../../../../../etc/passwd），但**不改变原来的模版**。
// 这三条各有对应的失效方式（清单读不到 / 工具看不到 / AI 改了模板或删不掉），故逐条钉住。

// TestFileReadTemplatePathsFromSpecialRules 内置清单来自专项规则（而不是硬编码在 Go 里）
func TestFileReadTemplatePathsFromSpecialRules(t *testing.T) {
	form := &conf.VulnFormYaml{
		MatchRules: []conf.MatchRule{{SpecialRules: []conf.SpecialRule{
			{"match": "fileread", "isOpen": "true", "keyword": "../../../../../../etc/passwd\n/etc/passwd\n\n  C:\boot.ini  "},
			{"match": "keyword", "keyword": "无关规则"},                    // 非 fileread：忽略
			{"match": "fileread", "isOpen": "false", "keyword": "关掉的"}, // 停用：忽略
		}}},
	}
	got := fileReadTemplatePaths(form)
	want := []string{"../../../../../../etc/passwd", "/etc/passwd", "C:\boot.ini"}
	if len(got) != len(want) {
		t.Fatalf("专项规则清单解析错误: %v（期望 %v）", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 条=%q，期望 %q", i, got[i], want[i])
		}
	}
	if got := fileReadTemplatePaths(nil); len(got) != 0 {
		t.Fatalf("无模板应返回空: %v", got)
	}
}

// TestMergeFileReadPayloadsTempAddRemove AI 侧临时增删：追加 / `-` 前缀排除 / 去重 / 不改 base
func TestMergeFileReadPayloadsTempAddRemove(t *testing.T) {
	base := []string{"../../../../../../etc/passwd", "/etc/passwd", "/etc/hosts"}
	extra := []string{"../../../../../../etc/shadow", "-/etc/hosts", "../..//etc/passwd"}

	list, added, removed := mergeFileReadPayloads(base, extra)

	for _, want := range []string{"../../../../../../etc/passwd", "/etc/passwd", "../../../../../../etc/shadow", "../..//etc/passwd"} {
		if !containsStr(list, want) {
			t.Fatalf("生效清单缺少 %q: %v", want, list)
		}
	}
	if containsStr(list, "/etc/hosts") {
		t.Fatalf("`-` 前缀应临时排除 /etc/hosts: %v", list)
	}
	if len(added) != 2 || !containsStr(added, "../../../../../../etc/shadow") {
		t.Fatalf("临时追加列表错误: %v", added)
	}
	if len(removed) != 1 || removed[0] != "/etc/hosts" {
		t.Fatalf("临时排除列表错误: %v", removed)
	}
	// base 本身不得被修改（AI 的操作不能改模板/上游数据）
	if len(base) != 3 || base[2] != "/etc/hosts" {
		t.Fatalf("merge 不得修改入参: %v", base)
	}
	// 重复项只保留一次
	if n := countStr(list, "../../../../../../etc/passwd"); n != 1 {
		t.Fatalf("生效清单应去重，实际出现 %d 次", n)
	}
	// 只有排除项时：清单变短但仍可用
	list2, _, removed2 := mergeFileReadPayloads(base, []string{"-/etc/passwd"})
	if containsStr(list2, "/etc/passwd") || len(removed2) != 1 {
		t.Fatalf("纯排除场景失败: list=%v removed=%v", list2, removed2)
	}
}

// TestFileReadHitSignature 命中判定：已知文件强特征 / 未知路径通用判定 / HTML 页面不算命中
func TestFileReadHitSignature(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"
	keys, _ := fileReadHitSignature("../../../../../../etc/passwd", passwd)
	if len(keys) == 0 || keys[0] != "root:x:0:0:" {
		t.Fatalf("/etc/passwd 应命中 root:x:0:0:，实际 %v", keys)
	}

	// 已知文件但响应里没有文件特征（例如统一错误页）→ 不得走通用判定误报
	html := "<html><head><title>404</title></head><body>not found</body></html>"
	if keys, _ := fileReadHitSignature("/etc/passwd", html); len(keys) != 0 {
		t.Fatalf("已知文件未命中特征时不应报命中: %v", keys)
	}
	// win.ini
	if keys, _ := fileReadHitSignature(`C:\Windows\win.ini`, "[fonts]\nfor 16-bit app support"); len(keys) == 0 {
		t.Fatal("win.ini 应命中 [fonts]")
	}
	// shadow
	if keys, _ := fileReadHitSignature("/etc/shadow", "root:$6$abc$def:19000:0:99999:7:::"); len(keys) == 0 {
		t.Fatal("/etc/shadow 应命中 root:$")
	}
	// environ
	if keys, _ := fileReadHitSignature("/proc/self/environ", "PATH=/usr/bin\x00HOSTNAME=web01\x00"); len(keys) == 0 {
		t.Fatal("/proc/self/environ 应命中 PATH=")
	}

	// 未知路径（AI 临时追加）：非 HTML 且有实际内容 → 通用判定（并带"通用判定"说明）
	keys, note := fileReadHitSignature("/etc/hostname", "web01.internal.example.com\n")
	if len(keys) == 0 || !strings.Contains(note, "通用判定") {
		t.Fatalf("未知路径应走通用判定并标注: keys=%v note=%q", keys, note)
	}
	// 未知路径但响应是 HTML 页面 → 不算命中（避免把应用页面当文件内容）
	if keys, _ := fileReadHitSignature("/etc/hostname", html); len(keys) != 0 {
		t.Fatalf("HTML 响应不应判为文件读取: %v", keys)
	}
	// 未知路径 + 太短的响应体 → 不算命中
	if keys, _ := fileReadHitSignature("/etc/hostname", "hi"); len(keys) != 0 {
		t.Fatalf("响应过短不应判为命中: %v", keys)
	}
}

// TestFileReadAIPayloadsAreTemporary AI 的 extra_payloads 只在本次生效（不写模板）：
// 用同一个模板跑两次不同的 extra，模板读出的清单必须始终是原样。
func TestFileReadAIPayloadsAreTemporary(t *testing.T) {
	form := &conf.VulnFormYaml{MatchRules: []conf.MatchRule{{SpecialRules: []conf.SpecialRule{
		{"match": "fileread", "isOpen": "true", "keyword": "/etc/passwd\n/etc/hosts"},
	}}}}

	first := &Scanner{opt: ScannerOption{VulnForm: form, ExtraPayloads: []string{"/etc/shadow", "-/etc/hosts"}}}
	list, added, removed := first.fileReadPayloads()
	if !containsStr(list, "/etc/shadow") || containsStr(list, "/etc/hosts") {
		t.Fatalf("第一次调用的临时增删未生效: %v", list)
	}
	if len(added) != 1 || len(removed) != 1 {
		t.Fatalf("增删明细错误: added=%v removed=%v", added, removed)
	}

	// 不带 extra 的第二次调用：模板未被污染
	second := &Scanner{opt: ScannerOption{VulnForm: form}}
	list2, _, _ := second.fileReadPayloads()
	if len(list2) != 2 || !containsStr(list2, "/etc/hosts") || containsStr(list2, "/etc/shadow") {
		t.Fatalf("模板被 AI 的临时操作改动了: %v", list2)
	}
	// 模板本身（内存结构）也不得被改
	if got := fileReadTemplatePaths(form); len(got) != 2 || got[1] != "/etc/hosts" {
		t.Fatalf("模板结构被改动: %v", got)
	}
}

func containsStr(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func countStr(list []string, want string) int {
	n := 0
	for _, v := range list {
		if v == want {
			n++
		}
	}
	return n
}

// TestBuiltinPayloadsForFileRead AI 看到的 file_read payload 清单 = 模板内置 + 本次临时增删
// （用户要求"作为 AI 工具暴露，且必须允许 AI 临时增删读取的文件"）
func TestBuiltinPayloadsForFileRead(t *testing.T) {
	tp, ok := BuiltinVulnTypeOf("file_read")
	if !ok {
		t.Fatal("AI 内置工具目录缺少 file_read")
	}
	if tp.VulnIde != "vuln-000017" {
		t.Fatalf("file_read 应映射到 vuln-000017，实际 %s", tp.VulnIde)
	}

	// 模拟节点已收到该模板（节点启动/同步时落在 GConf.POC.GoPoc）
	conf.LTask.Lock()
	conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{
		"vuln-000017": {VulnIde: "vuln-000017", MatchRules: []conf.MatchRule{{SpecialRules: []conf.SpecialRule{
			{"match": "fileread", "isOpen": "true", "keyword": "../../../../../../etc/passwd\n/etc/hosts"},
		}}}},
	}
	conf.LTask.Unlock()
	t.Cleanup(func() {
		conf.LTask.Lock()
		conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{}
		conf.LTask.Unlock()
	})

	// ① 不带 extra：就是模板内置清单
	base := BuiltinPayloads(tp, 2, nil)
	if len(base) != 2 || !containsStr(base, "../../../../../../etc/passwd") || !containsStr(base, "/etc/hosts") {
		t.Fatalf("清单应来自模板专项规则: %v", base)
	}

	// ② 带 extra（临时追加 + 减号开头临时排除）：生效清单随之变化
	got := BuiltinPayloads(tp, 2, []string{"/etc/shadow", "-/etc/hosts"})
	if !containsStr(got, "/etc/shadow") {
		t.Fatalf("临时追加未生效: %v", got)
	}
	if containsStr(got, "/etc/hosts") {
		t.Fatalf("临时排除未生效: %v", got)
	}
	// ③ 模板本身不变（再次读仍是 2 条）
	if again := BuiltinPayloads(tp, 2, nil); len(again) != 2 {
		t.Fatalf("模板清单被临时操作污染: %v", again)
	}
}
