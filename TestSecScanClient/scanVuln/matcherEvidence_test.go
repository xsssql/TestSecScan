package scanVuln

// matcherEvidence_test.go —— 判定留痕（MatchEvidence）与通用命中高亮护栏（2026-10-16）
//
// 用户诉求：漏洞详情里要能回答"扫描器凭什么判定这是漏洞"——POC 模板的哪条规则、匹配什么部位、
// 匹配到什么内容。规则定义可以回查模板，**实际匹配到什么内容只有命中那一刻才知道**，
// 所以留痕必须在匹配阶段采集并随漏洞明细上报。
//
// 本文件钉死三件事：
//  1. 逐条规则都留痕（命中/未命中都记），字段与模板 MatchRule 对齐（MatchType/Target/Condition/
//     Logic/ResponseIndex/Content）；
//  2. 命中证据是**实际匹配到的原文**（正则取匹配子串、text 取期望串、hex 取解码后的可读字节），
//     而不是正则/hex 表达式本身；
//  3. 通用 POC 命中也要产出"命中内容高亮"（SensitiveText 上下文窗口 + SensitiveKeywords），
//     且不覆盖检测器已给的证据（特权/敏感/应用错误链路）。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	T "github.com/xsssql/tools/tools"

	conf "github.com/TestSecScanClient/confType"
)

// TestMatchEvidenceRecordsPerRule 逐条规则留痕：命中/未命中都记，字段与模板规则对齐
func TestMatchEvidenceRecordsPerRule(t *testing.T) {
	const page = `<html><head><title>Demo</title></head><body>PHP Warning: <b>warning</b> division by zero</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "判定留痕",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/probe"},
		},
		MatchRules: []conf.MatchRule{
			// 第 1 条：正则命中，证据应为正则**实际匹配到的子串**
			{MatchType: "regex", ResponseIndex: 0, Target: "body", Condition: "match", Content: `<b>warn\w+</b>`, Logic: "or"},
			// 第 2 条：未命中的文本规则（or 链，不影响整体判定）
			{MatchType: "text", ResponseIndex: 0, Target: "body", Condition: "contains", Content: "不存在的特征串", Logic: "or"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if !found {
		t.Fatal("正则规则应命中")
	}

	ev := sc.matchEvidence
	if len(ev) != 2 {
		t.Fatalf("应为每条规则各留一条痕迹（含未命中），实际 %d 条: %+v", len(ev), ev)
	}

	if ev[0].Index != 1 || ev[0].MatchType != "regex" || ev[0].Target != "body" ||
		ev[0].Condition != "match" || ev[0].Logic != "or" || ev[0].ResponseIndex != 0 {
		t.Fatalf("第 1 条留痕的规则定义字段不对齐模板: %+v", ev[0])
	}
	if !ev[0].Hit {
		t.Fatalf("第 1 条规则应记为命中: %+v", ev[0])
	}
	if ev[0].Evidence != "<b>warning</b>" {
		t.Fatalf("证据应为正则实际匹配到的子串，实际 %q", ev[0].Evidence)
	}
	if ev[0].HitResponseIndex != 0 {
		t.Fatalf("单步模板的判定包索引应为 0，实际 %d", ev[0].HitResponseIndex)
	}
	if !strings.Contains(ev[0].Content, `warn`) {
		t.Fatalf("留痕应带上渲染后的期望内容，实际 %q", ev[0].Content)
	}

	if ev[1].Index != 2 || ev[1].Hit {
		t.Fatalf("第 2 条规则应记为未命中: %+v", ev[1])
	}
	if ev[1].Evidence != "" {
		t.Fatalf("未命中不应有命中内容，实际 %q", ev[1].Evidence)
	}

	// 留痕要随漏洞明细一起上报（GUI「判定规则」区块的数据来源）
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("静默模式应保存命中明细")
	}
	if len(detail.MatchEvidence) != 2 || detail.MatchEvidence[0].Evidence != "<b>warning</b>" {
		t.Fatalf("漏洞明细应携带判定留痕，实际 %+v", detail.MatchEvidence)
	}
}

// TestMatchEvidenceRecordsHitResponseIndex 多包模板：记录"到底是第几个包"命中的。
//
// 用户诉求（2026-10-21）：漏洞详情要在原始包 + 各轮 POC 包里标出"判定包"。
// ResponseIndex=-100（任意包）时旧留痕只写 -100，GUI 无法知道哪个包让它成立；
// 本测试钉死"遍历时回填真实索引"。
func TestMatchEvidenceRecordsHitResponseIndex(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			_, _ = w.Write([]byte("nothing here"))
		case "/b":
			_, _ = w.Write([]byte("prefix HIT-MARK suffix"))
		case "/c":
			_, _ = w.Write([]byte("third THIRD-MARK"))
		default:
			_, _ = w.Write([]byte("?"))
		}
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "判定包索引",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/a"},
			{Method: "GET", Url: "/b"},
			{Method: "GET", Url: "/c"},
		},
		MatchRules: []conf.MatchRule{
			// -100 = 任意包；实际只有第 2 个包（index=1）含该关键字
			{MatchType: "text", ResponseIndex: -100, Target: "body", Condition: "contains", Content: "HIT-MARK", Logic: "and"},
			// 指定第 3 个包（index=2）
			{MatchType: "text", ResponseIndex: 2, Target: "body", Condition: "contains", Content: "THIRD-MARK", Logic: "and"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if !found {
		t.Fatal("两条规则都应命中")
	}
	ev := sc.matchEvidence
	if len(ev) != 2 {
		t.Fatalf("应有 2 条留痕，实际 %d: %+v", len(ev), ev)
	}
	if ev[0].HitResponseIndex != 1 {
		t.Fatalf("ResponseIndex=-100 时应记录实际命中的第 2 个包（index=1），实际 %d", ev[0].HitResponseIndex)
	}
	if ev[1].HitResponseIndex != 2 {
		t.Fatalf("指定 ResponseIndex=2 时应记录 index=2，实际 %d", ev[1].HitResponseIndex)
	}
}

// TestMatchEvidenceProducesHitHighlight 通用 POC 命中也要产出"命中内容高亮"（原文窗口 + 关键字）
func TestMatchEvidenceProducesHitHighlight(t *testing.T) {
	page := strings.Repeat("A", 300) + "PHP Warning: <b>warning</b> division by zero" + strings.Repeat("B", 300)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "命中高亮",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/probe"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: 0, Target: "body", Condition: "contains", Content: "<b>warning</b>"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("应命中，found=%v err=%v", found, err)
	}

	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("静默模式应保存命中明细")
	}
	if len(detail.SensitiveKeywords) != 1 || detail.SensitiveKeywords[0] != "<b>warning</b>" {
		t.Fatalf("命中关键字应为匹配到的原文，实际 %v", detail.SensitiveKeywords)
	}
	if !strings.Contains(detail.SensitiveText, "<b>warning</b>") {
		t.Fatalf("命中片段应含匹配原文，实际 %q", detail.SensitiveText)
	}
	// 上下文窗口是按命中位置截的（前后各 200 字符），不是整页响应
	if len([]rune(detail.SensitiveText)) > 450 {
		t.Fatalf("命中片段应截成上下文窗口，实际长度 %d", len([]rune(detail.SensitiveText)))
	}
}

// TestMatchEvidenceNegativeConditionHasNoEvidence 否定类判据的成立依据是"没有出现"，不应编造命中内容
func TestMatchEvidenceNegativeConditionHasNoEvidence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("normal page"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "否定判据",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/probe"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: 0, Target: "body", Condition: "not_contains", Content: "fatal error"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("未出现期望内容时否定判据应成立，found=%v err=%v", found, err)
	}
	if len(sc.matchEvidence) != 1 || !sc.matchEvidence[0].Hit {
		t.Fatalf("否定判据应留痕且记为命中: %+v", sc.matchEvidence)
	}
	if sc.matchEvidence[0].Evidence != "" {
		t.Fatalf("否定判据不应有命中原文，实际 %q", sc.matchEvidence[0].Evidence)
	}
	if detail := sc.LastFoundDetail(); detail != nil && (detail.SensitiveText != "" || len(detail.SensitiveKeywords) != 0) {
		t.Fatalf("否定判据不应产出命中高亮，实际 text=%q kw=%v", detail.SensitiveText, detail.SensitiveKeywords)
	}
}

// TestMatchEvidenceTimeRuleShowsElapsed 时间盲注的证据是"实测耗时 vs 基线耗时"（不看响应文本）
func TestMatchEvidenceTimeRuleShowsElapsed(t *testing.T) {
	s := &Scanner{}
	s.lastSnapshots = []RequestResponseSnapshot{
		{ElapsedMs: 100, Response: &T.HttpResponse{}},  // 基线：未注入的正常请求
		{ElapsedMs: 5000, Response: &T.HttpResponse{}}, // 目标：注入 sleep 的请求
	}

	rule := conf.MatchRule{MatchType: "time", ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 3000}
	res := s.matchTimeEvidence(rule, "")
	if !res.Hit {
		t.Fatal("5000ms 相对 100ms 基线 + 3000ms 阈值应当命中")
	}
	if res.Evidence != "5000ms >= 100ms + 3000ms" {
		t.Fatalf("耗时证据应与判定式同形，实际 %q", res.Evidence)
	}

	// 反向判据（lt_baseline）同理
	rule.Condition = "lt_baseline"
	rule.DeltaMs = 3000
	res = s.matchTimeEvidence(rule, "")
	if res.Hit || res.Evidence != "5000ms + 3000ms <= 100ms" {
		t.Fatalf("lt_baseline 判定/证据不符，hit=%v evidence=%q", res.Hit, res.Evidence)
	}
}

// TestMatchTimeThresholdFromContent 耗时阈值以"对比值"为准（2026-10-16）：
// Content 为数字时压过 DeltaMs；为空/非数字时回退 DeltaMs（存量模板写法）
func TestMatchTimeThresholdFromContent(t *testing.T) {
	newScanner := func() *Scanner {
		s := &Scanner{}
		s.lastSnapshots = []RequestResponseSnapshot{
			{ElapsedMs: 200, Response: &T.HttpResponse{}},  // 基线步骤
			{ElapsedMs: 2200, Response: &T.HttpResponse{}}, // 目标步骤（比基线慢 2000ms）
		}
		return s
	}

	// 对比值 1000 < 实测差 2000 ⇒ 命中；此时 DeltaMs 写的是 9000（若错用 DeltaMs 则 2200 < 200+9000 = 9200，不会命中）
	rule := conf.MatchRule{MatchType: "time", ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 9000}
	if !newScanner().matchTimeThreshold(rule, "1000") {
		t.Fatal("对比值应压过 DeltaMs：差 2000ms ≥ 1000ms 应命中")
	}
	if got := timeDeltaMs("1000", rule.DeltaMs); got != 1000 {
		t.Fatalf("对比值为数字时应作为阈值，实际 %d", got)
	}

	// 对比值 3000 > 实测差 2000 ⇒ 不命中（阈值来自对比值，不是 DeltaMs）
	if newScanner().matchTimeThreshold(rule, "3000") {
		t.Fatal("差 2000ms < 3000ms 不应命中（阈值应来自对比值，不是 DeltaMs）")
	}

	// 对比值为空/非数字 ⇒ 回退 DeltaMs=9000：2200ms 相对 200ms 基线远达不到 9000ms ⇒ 不命中
	// （若回退失效、按 delta=0 处理，2200 ≥ 200 就会命中——故"不命中"恰好证明回退生效）
	if newScanner().matchTimeThreshold(rule, "") {
		t.Fatal("对比值为空时应回退 DeltaMs（9000ms 阈值下差 2000ms 不应命中）")
	}
	if newScanner().matchTimeThreshold(rule, "not-a-number") {
		t.Fatal("对比值非数字时应回退 DeltaMs")
	}
	// 回退到 DeltaMs 后确实会命中：把 DeltaMs 改小到 1000
	rule.DeltaMs = 1000
	if !newScanner().matchTimeThreshold(rule, "") {
		t.Fatal("对比值为空时应按 DeltaMs=1000 判定：差 2000ms ≥ 1000ms 应命中")
	}

	// 允许手写单位 "2000ms"（等于实测差 2000 ⇒ 命中）
	rule.DeltaMs = 9000
	if !newScanner().matchTimeThreshold(rule, "2000ms") {
		t.Fatal("对比值写成 2000ms 时应按 2000 毫秒解析")
	}

	// lt_baseline：目标耗时 + 对比值 ≤ 基线才命中（2200 + 3000 = 5200 > 200 ⇒ 否）
	rule.Condition = "lt_baseline"
	if newScanner().matchTimeThreshold(rule, "3000") {
		t.Fatal("lt_baseline 下 2200ms + 3000ms 不 ≤ 200ms，不应命中")
	}
	rule.ResponseIndex = 0 // 目标=基线步骤自身：200 + 0 ≤ 200 ⇒ 命中
	if !newScanner().matchTimeThreshold(rule, "0") {
		t.Fatal("lt_baseline 下同一步骤 + 0ms 应命中")
	}
}

// TestMatchTimeAbsoluteThreshold 绝对阈值判据 gt_ms / lt_ms（2026-10-16 新增）：
// 不看基线步骤，只把"目标步骤实测耗时"与对比值（毫秒）比较
func TestMatchTimeAbsoluteThreshold(t *testing.T) {
	s := &Scanner{}
	s.lastSnapshots = []RequestResponseSnapshot{
		{ElapsedMs: 300, Response: &T.HttpResponse{}},
		{ElapsedMs: 5200, Response: &T.HttpResponse{}},
	}

	// gt_ms：5200 ≥ 5000 ⇒ 命中；≥ 6000 ⇒ 否
	gt := conf.MatchRule{MatchType: "time", ResponseIndex: 1, Condition: "gt_ms"}
	if !s.matchTimeThreshold(gt, "5000") {
		t.Fatal("gt_ms：5200ms ≥ 5000ms 应命中")
	}
	if s.matchTimeThreshold(gt, "6000") {
		t.Fatal("gt_ms：5200ms < 6000ms 不应命中")
	}

	// lt_ms：300 ≤ 500 ⇒ 命中；≤ 200 ⇒ 否
	lt := conf.MatchRule{MatchType: "time", ResponseIndex: 0, Condition: "lt_ms"}
	if !s.matchTimeThreshold(lt, "500") {
		t.Fatal("lt_ms：300ms ≤ 500ms 应命中")
	}
	if s.matchTimeThreshold(lt, "200") {
		t.Fatal("lt_ms：300ms > 200ms 不应命中")
	}

	// 绝对阈值没有可用数值（对比值为空且 DeltaMs=0）⇒ 不判定，绝不按 0 阈值恒命中
	if s.matchTimeThreshold(gt, "") {
		t.Fatal("对比值缺失时绝对阈值不应判定命中")
	}
	// 兼容存量：阈值也可来自 DeltaMs
	gtDelta := conf.MatchRule{MatchType: "time", ResponseIndex: 1, Condition: "gt_ms", DeltaMs: 5000}
	if !s.matchTimeThreshold(gtDelta, "") {
		t.Fatal("对比值缺失时应回退 DeltaMs 作为绝对阈值")
	}

	// 证据格式：绝对阈值只报"实测 vs 阈值"（唐突引入基线数字会误导复核）
	res := s.matchTimeEvidence(gt, "5000")
	if !res.Hit || res.Evidence != "5200ms >= 5000ms" {
		t.Fatalf("gt_ms 证据不符：hit=%v evidence=%q", res.Hit, res.Evidence)
	}
	res = s.matchTimeEvidence(lt, "500")
	if !res.Hit || res.Evidence != "300ms <= 500ms" {
		t.Fatalf("lt_ms 证据不符：hit=%v evidence=%q", res.Hit, res.Evidence)
	}
}

// TestMatchTimeSnapshotMissing 快照缺失（步骤未执行/请求失败）时一律不命中——宁可不报
func TestMatchTimeSnapshotMissing(t *testing.T) {
	s := &Scanner{}
	s.lastSnapshots = []RequestResponseSnapshot{{ElapsedMs: 100, Response: nil}}

	if s.matchTimeThreshold(conf.MatchRule{MatchType: "time", ResponseIndex: 0, Condition: "gt_ms"}, "1") {
		t.Fatal("响应为 nil 的步骤耗时不参与判定")
	}
	if s.matchTimeThreshold(conf.MatchRule{MatchType: "time", ResponseIndex: 0, BaselineIndex: 0}, "0") {
		t.Fatal("基线快照缺失时不应命中")
	}
	// respIndexAll(-100) 对耗时比对无意义 ⇒ 视为缺失
	if s.matchTimeThreshold(conf.MatchRule{MatchType: "time", ResponseIndex: respIndexAll, Condition: "gt_ms"}, "1") {
		t.Fatal("-100（全部包）对耗时比对无意义，应判缺失")
	}
}

// TestMatchHexEvidence 十六进制匹配的证据：可读文本给文本，不可打印字节给 hex 串
func TestMatchHexEvidence(t *testing.T) {
	s := &Scanner{}

	// "PWNED" 的 hex（50 57 4e 45 44）
	res, err := s.matchHex([]byte("prefix PWNED suffix"), "50574e4544", "contains")
	if err != nil || !res.Hit {
		t.Fatalf("hex 应命中，hit=%v err=%v", res.Hit, err)
	}
	if res.Evidence != "PWNED" {
		t.Fatalf("hex 命中证据应为解码后的可读文本，实际 %q", res.Evidence)
	}
	if len(res.Keywords) != 1 || res.Keywords[0] != "PWNED" {
		t.Fatalf("可读 hex 命中应产出高亮关键字，实际 %v", res.Keywords)
	}

	// 不可打印字节（0x00 0x01）：证据退化为 hex 串，且不产出高亮关键字（文本里搜不到）
	binary, err := s.matchHex([]byte{0x00, 0x01, 0xff}, "0001ff", "contains")
	if err != nil || !binary.Hit {
		t.Fatalf("二进制 hex 应命中，hit=%v err=%v", binary.Hit, err)
	}
	if binary.Evidence != "0001ff" {
		t.Fatalf("不可打印字节的证据应为 hex 串，实际 %q", binary.Evidence)
	}
	if len(binary.Keywords) != 0 {
		t.Fatalf("不可打印字节不应产出高亮关键字，实际 %v", binary.Keywords)
	}
}

// TestClipRunesByRune 截断必须按 rune（按字节切会把中文切成乱码）
func TestClipRunesByRune(t *testing.T) {
	got := clipRunes("中文内容判定", 3)
	if got != "中文内…" {
		t.Fatalf("应按 rune 截断并加省略号，实际 %q", got)
	}
	if clipRunes("短", 10) != "短" {
		t.Fatal("未超限不应改动")
	}
	if clipRunes("中文", 0) != "中文" {
		t.Fatal("limit<=0 表示不截断")
	}
}
