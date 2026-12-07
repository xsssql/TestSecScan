package scanVuln

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestSensitiveMatchResult 验证敏感信息匹配返回实际命中的关键字（GUI 高亮用）
func TestSensitiveMatchResult(t *testing.T) {
	// keyword 模式：命中 2 个关键字（多关键字阈值 >=2）
	rule := conf.SpecialRule{
		"match":    "keyword",
		"keyword":  "手机号\n身份证\n姓名",
		"describe": "个人敏感信息",
	}
	res := matchSpecialRule(rule, "用户手机号 13800138000，身份证 110101199003078888，姓名张三")
	if !res.matched {
		t.Fatal("应命中敏感信息")
	}
	if len(res.keywords) != 3 {
		t.Fatalf("应返回 3 个命中关键字, got %v", res.keywords)
	}
	if !strings.Contains(res.ruleText, "个人敏感信息") || !strings.Contains(res.ruleText, "匹配方式=keyword") {
		t.Errorf("匹配公式描述不完整: %s", res.ruleText)
	}

	// 仅 1 个关键字命中且规则只有 1 个关键字：命中即匹配
	rule1 := conf.SpecialRule{"match": "keyword", "keyword": "password", "describe": "密码"}
	res1 := matchSpecialRule(rule1, "password=123456")
	if !res1.matched || len(res1.keywords) != 1 {
		t.Fatalf("单关键字应命中: %+v", res1)
	}

	// regular 模式：正则命中返回实际子串
	rule2 := conf.SpecialRule{"match": "regular", "keyword": `1[3-9]\d{9}`, "describe": "手机号"}
	res2 := matchSpecialRule(rule2, "联系电话 13800138000 请惠存")
	if !res2.matched || len(res2.keywords) != 1 || res2.keywords[0] != "13800138000" {
		t.Fatalf("正则命中应返回子串: %+v", res2)
	}
}

// TestSensitiveWindow 验证原文片段提取（命中内容前后各 200 字符）
func TestSensitiveWindow(t *testing.T) {
	target := strings.Repeat("a", 300) + "13800138000" + strings.Repeat("b", 300)
	win := sensitiveWindow(target, []string{"13800138000"}, 200)
	if !strings.Contains(win, "13800138000") {
		t.Fatal("窗口应包含命中内容")
	}
	// 窗口前后各 200 字符（左侧被截断到 0，右侧 200）
	if len(win) != 200+11+200 {
		t.Fatalf("窗口长度应 411, got %d", len(win))
	}
}

// TestMatchSpecialRuleExclude 规则 exclude 字段（2026-09-17 新增）：
// 用于"命中了但要排除某些形态"，典型是导入的邮箱规则——原 json 用负向前瞻 `(?!js|css|…)`
// 排除文件扩展名，而 Go RE2 不支持前瞻（编译失败=规则静默失效），故改为"宽匹配 + exclude 排除"。
func TestMatchSpecialRuleExclude(t *testing.T) {
	rule := conf.SpecialRule{
		"match":    "regular",
		"describe": "Email",
		"keyword":  `(([a-z0-9]+[_|\.])*[a-z0-9]+@([a-z0-9]+[-|_|\.])*[a-z0-9]+\.[a-z]{2,5})`,
		"exclude":  `\.(js|css|jpg|jpeg|png|ico)$`,
	}

	// 正常邮箱：命中（2026-11-21 换真实域名：@example.com 属占位邮箱闸门的排除范围）
	if res := matchSpecialRule(rule, "联系方式 admin@acme-corp.cn 请惠存"); !res.matched {
		t.Fatal("正常邮箱应命中")
	} else if len(res.keywords) != 1 || !strings.Contains(res.keywords[0], "@acme-corp.cn") {
		t.Fatalf("应返回命中子串用于高亮: %+v", res)
	}

	// 占位邮箱（2026-11-21 新增）：RFC 2606 保留域不构成邮箱泄露（Apache server-info 默认页
	// 的 ServerAdmin admin@example.com 误报即此类），应跳过且记入 skipped
	res := matchSpecialRule(rule, "联系方式 admin@example.com 请惠存")
	if res.matched {
		t.Fatalf("占位邮箱不应命中: %+v", res)
	}
	if len(res.skipped) != 1 || !strings.Contains(res.skipped[0], "@example.com") {
		t.Fatalf("占位邮箱应记入 skipped 便于排查: %+v", res)
	}

	// 扩展名结尾（原前瞻要排除的形态）：不应命中
	for _, target := range []string{
		`引用 https://cdn.x.com/x@bundle.min.js`,
		`背景图 user@img.png`,
		`样式 admin@site.css`,
	} {
		if res := matchSpecialRule(rule, target); res.matched {
			t.Fatalf("被 exclude 排除的形态不应命中: %s -> %+v", target, res)
		}
	}

	// 匹配公式里要能看到排除条件（GUI 展示用）
	if txt := buildSensitiveRuleText(rule); !strings.Contains(txt, "排除=") {
		t.Fatalf("匹配公式未包含排除条件: %s", txt)
	}

	// exclude 编译失败时退化为子串包含（不能反过来把规则变成"永不命中"）
	ruleBad := conf.SpecialRule{"match": "regular", "keyword": `\w+@\w+\.\w+`, "exclude": "(*bad"}
	// 2026-11-21 换真实域名做正例：占位邮箱闸门会跳过 @example.com（见上），
	// 这里验证的是"exclude 编译失败要退化放行"，与占位域无关
	if res := matchSpecialRule(ruleBad, "admin@acmecorp.cn"); !res.matched {
		t.Fatal("exclude 无法编译时应退化为子串比对，而不是让规则失效")
	}
}

// TestCompileSensitiveRegexCache 正则缓存（2026-09-17）：同一表达式只编译一次。
// 背景：敏感信息检测对每个响应跑全部规则，导入 106 条规则后其中 20 条是正则，
// 原先每次调用都 regexp.Compile（实测 60B 响应 388µs → 93µs，4.2×）。
func TestCompileSensitiveRegexCache(t *testing.T) {
	sensitiveRegexCache.Delete(`\d{6}(19|20)\d{2}`)
	if re := compileSensitiveRegex(`\d{6}(19|20)\d{2}`); re == nil {
		t.Fatal("合法正则应编译成功")
	}
	first := compileSensitiveRegex(`\d{6}(19|20)\d{2}`)
	second := compileSensitiveRegex(`\d{6}(19|20)\d{2}`)
	if first != second {
		t.Fatal("同一表达式应命中缓存（返回同一实例），否则每个响应都会重新编译")
	}
	if !first.MatchString("110101199003078888") {
		t.Fatal("缓存后的正则仍应可用")
	}

	// 坏正则：缓存 nil（不再重复尝试），且不 panic
	bad := `((?!js|css)[a-z]+)`
	warned := 0
	orig := TaskWarnSensitiveRegex
	TaskWarnSensitiveRegex = func(pattern string, err error) {
		warned++
		if pattern != bad {
			t.Errorf("告警应带上原始正则，实际 %q", pattern)
		}
	}
	defer func() { TaskWarnSensitiveRegex = orig }()

	if re := compileSensitiveRegex(bad); re != nil {
		t.Skip("当前 Go 版本竟然支持前瞻？该用例前提不成立")
	}
	_ = compileSensitiveRegex(bad)
	if warned != 1 {
		t.Fatalf("坏正则应只告警一次（缓存失败结果），实际 %d 次", warned)
	}
}
