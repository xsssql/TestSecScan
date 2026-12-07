package aiAgent

import (
	"strings"
	"testing"
)

// TestCaTargetScope 目标 URL → 白名单 host（含父域、去重）
func TestCaTargetScope(t *testing.T) {
	scope := caTargetScope([]string{
		"http://10.10.10.192:811/ping.php?host=1",
		"https://api.example.com/v1/x",
		"http://10.10.10.192:811/other",
	})
	joined := strings.Join(scope, ",")
	for _, want := range []string{"10.10.10.192", "api.example.com", "example.com"} {
		if !strings.Contains(joined, want) {
			t.Errorf("白名单应含 %s，实际 %v", want, scope)
		}
	}
	// 去重：同一 host 只出现一次
	n := 0
	for _, s := range scope {
		if s == "10.10.10.192" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("同 host 应只出现一次，实际 %d 次", n)
	}
	// IP 不扩展父域
	for _, s := range scope {
		if s == "10.10" {
			t.Errorf("IP 不应扩展父域，实际 %v", scope)
		}
	}
}

// TestParsePocSpec 解析 LLM POC 规格（容忍 ```json 包裹与杂文本）
func TestParsePocSpec(t *testing.T) {
	spec := parsePocSpec("好的，POC 如下：\n```json\n{\"url\":\"http://t/ping.php?host=|whoami\",\"method\":\"GET\",\"headers\":\"X-Test: 1\",\"body\":\"\",\"reason\":\"命令注入\"}\n```")
	if spec.URL != "http://t/ping.php?host=|whoami" {
		t.Errorf("url 解析错误: %q", spec.URL)
	}
	if spec.Method != "GET" {
		t.Errorf("method 解析错误: %q", spec.Method)
	}
	// 空/非法输入不 panic
	if got := parsePocSpec(""); got.URL != "" {
		t.Errorf("空输入应返回空规格, got %+v", got)
	}
	if got := parsePocSpec("no json here"); got.URL != "" {
		t.Errorf("无 JSON 应返回空规格, got %+v", got)
	}
}

// TestParsePocJudge 解析 POC 判定
func TestParsePocJudge(t *testing.T) {
	v, note := parsePocJudge(`{"verified":true,"note":"响应回显了 whoami 结果，确认命令执行"}`)
	if !v {
		t.Error("verified 应为 true")
	}
	if !strings.Contains(note, "whoami") {
		t.Errorf("note 解析错误: %q", note)
	}
	v2, _ := parsePocJudge("not json")
	if v2 {
		t.Error("非法输入应为 false")
	}
}

// TestBuildPocRequestText 组装原始请求报文（请求行 + Host + 头 + 体）
func TestBuildPocRequestText(t *testing.T) {
	txt := buildPocRequestText("POST", "http://10.0.0.1:8080/api/login?x=1",
		"Content-Type: application/json\nX-Test: 1", `{"u":"admin"}`)
	if !strings.HasPrefix(txt, "POST /api/login?x=1 HTTP/1.1\r\n") {
		// 2026-09-16：请求头区块统一为线格式 CRLF（与响应侧一致；真机扫描节点落盘的 req_0.txt 亦如此），
		// 请求体原样保留应用内容。
		t.Errorf("请求行应为 CRLF 结尾的真实请求行: %q", txt)
	}
	if !strings.Contains(txt, "Host: 10.0.0.1:8080") {
		t.Errorf("应补 Host 头: %q", txt)
	}
	if !strings.Contains(txt, "X-Test: 1") || !strings.Contains(txt, `{"u":"admin"}`) {
		t.Errorf("头/体缺失: %q", txt)
	}
	// 头体之间恰好一个 CRLF 空行；请求体不加改动
	if !strings.Contains(txt, "X-Test: 1\r\n\r\n"+`{"u":"admin"}`) {
		t.Errorf("头与体之间应恰好一个 CRLF 空行且体原样保留，实际: %q", txt)
	}
}

// TestCaCallBudget 审计 LLM 调用预算（2026-09-23 语义修正后）。
//
// 用户诉求（原话要点）："审计单条 LLM 调用上限，这个不要设置上限"，
// 以及"我已经设置这个值 11 但是重启就恢复为 3 了"。
// 故 0 / 负数必须是**不限制**，而不是回退默认 3；也不再有 15 的硬收敛。
func TestCaCallBudget(t *testing.T) {
	// 0 / 负数 = 不限制（用内部大数表达），不再是"回退默认 3"
	for _, in := range []int{0, -5} {
		b := newCaCallBudget(in)
		if !b.isUnlimited() {
			t.Errorf("配置 %d 应表达为「不限制」，实际 remaining=%d", in, b.remaining)
		}
		if !b.take() {
			t.Errorf("配置 %d（不限制）首次 take 应成功", in)
		}
	}
	// 极值收敛到内部上限（只防误填天文数字，不再是 15）
	if b := newCaCallBudget(maxCaCallBudget + 1000); b.remaining != maxCaCallBudget {
		t.Errorf("超内部上限应收敛到 %d，实际 %d", maxCaCallBudget, b.remaining)
	}
	// 显式正值原样生效 —— 关键回归：用户填 11 必须就是 11（此前会被收敛成 15 再被 GUI 改回 3）
	if b := newCaCallBudget(11); b.remaining != 11 {
		t.Errorf("显式配置 11 应原样生效，实际 %d", b.remaining)
	}
	if newCaCallBudget(11).isUnlimited() {
		t.Error("显式 11 次不应被判定为「不限制」")
	}
	// 正常值 + 扣减耗尽
	b := newCaCallBudget(3)
	for i := 0; i < 3; i++ {
		if !b.take() {
			t.Fatalf("第 %d 次 take 应成功", i+1)
		}
	}
	if b.take() {
		t.Error("预算耗尽后 take 应返回 false")
	}
	if b.remaining != 0 {
		t.Errorf("耗尽后 remaining 应为 0，实际 %d", b.remaining)
	}
	// nil 预算安全（不应 panic）
	var nb *caCallBudget
	if nb.take() {
		t.Error("nil 预算 take 应返回 false")
	}
}

// TestEffectiveAuditCallBudget 调用次数由「单缺陷分析轮数」推导（2026-09-23 新增）。
//
// 界面上只有"轮数"这一个入口（用户原话："这个地方直接设置轮数，默认是 2 轮，
// 否则很难理解"），引擎扣减的是调用次数，换算固定为 1（源码判定）+ 2×轮数。
// 同时**显式配置的 auditVerifyMaxCalls>0 仍然优先**（手改 yaml 的高级用法）。
func TestEffectiveAuditCallBudget(t *testing.T) {
	const fresh = true
	cases := []struct {
		name        string
		cfgCalls    int
		turns       int
		hasCfg      bool
		want        int
		wantLimited bool
	}{
		{"默认 2 轮 → 1+4=5 次", 0, 2, fresh, 5, true},
		{"1 轮 → 3 次", 0, 1, fresh, 3, true},
		{"5 轮（硬上限）→ 11 次", 0, 5, fresh, 11, true},
		{"轮数 0（不限制）→ 调用不限制", 0, 0, fresh, 0, false},
		{"轮数负数（不限制）→ 调用不限制", 0, -1, fresh, 0, false},
		{"超硬上限轮数收敛后 → 11 次", 0, 99, fresh, 11, true},
		{"显式配置 11 次时优先于轮数换算", 11, 2, fresh, 11, true},
		{"显式配置 0 时按轮数推导（0 已语义化为不限制）", 0, 3, fresh, 7, true},
	}
	for _, c := range cases {
		got := effectiveAuditCallBudget(c.cfgCalls, c.turns, c.hasCfg)
		if got != c.want {
			t.Errorf("%s: effectiveAuditCallBudget(%d,%d)=%d want %d",
				c.name, c.cfgCalls, c.turns, got, c.want)
			continue
		}
		// 与真正生效的预算串起来验一遍：0 → 不限制；正值 → 恰为该次数
		b := newCaCallBudget(got)
		if b.isUnlimited() == c.wantLimited {
			t.Errorf("%s: 预算限制性与期望不符（remaining=%d）", c.name, b.remaining)
		}
	}
}

// TestAppendNote 追加说明不产生首尾空行
func TestAppendNote(t *testing.T) {
	if got := appendNote("", "第二次"); got != "第二次" {
		t.Errorf("空串追加应直接返回新增内容，实际 %q", got)
	}
	got := appendNote("第一次", "第二次")
	if got != "第一次\n第二次" {
		t.Errorf("追加结果错误: %q", got)
	}
}
