package scanVuln

// matcherResponseType_test.go —— 文本匹配大小写开关 + 返回包类型要求（2026-10-29）
//
// 钉住两条新语义：
//  1. 文本匹配默认**不区分大小写**（既有模板没有 CaseSensitive 键 → false）；勾选区分后
//     contains/equals/前后缀/多关键字都恢复严格大小写；
//  2. ResponseType 只对依赖响应包的判据生效：先按作用范围选包 → 卡类型 → 再匹配；
//     "任意一个包"（-100）下一个包类型不符会继续试下一个包，指定单包时直接判否。

import (
	"testing"

	T "github.com/xsssql/tools/tools"

	conf "github.com/TestSecScanClient/confType"
)

func TestMatchTextCaseInsensitiveByDefault(t *testing.T) {
	s := &Scanner{}
	cases := []struct {
		src, pattern, cond string
		want               bool
	}{
		{"PHP Warning: Division by zero", "php warning", "contains", true},
		{"PHP Warning", "PHP WARNING", "equals", true},
		{"PHP Warning", "php", "starts_with", true},
		{"PHP Warning", "WARNING", "ends_with", true},
		{"A\nb", "a\nB", "contains_all", true},
		{"A\nb", "x\nB", "contains_any", true},
		{"PHP", "php", "not_contains", false},
		{"PHP", "php", "not_equals", false},
		// 长度类判据不受大小写影响
		{"ABCDE", "3", "length_gt", true},
	}
	for _, c := range cases {
		if got := s.matchTextCase(c.src, c.pattern, c.cond, false).Hit; got != c.want {
			t.Errorf("不区分大小写 matchTextCase(%q,%q,%q)=%v want %v", c.src, c.pattern, c.cond, got, c.want)
		}
	}
}

func TestMatchTextCaseSensitiveWhenEnabled(t *testing.T) {
	s := &Scanner{}
	cases := []struct {
		src, pattern, cond string
		want               bool
	}{
		{"PHP Warning", "php warning", "contains", false},
		{"PHP Warning", "PHP Warning", "contains", true},
		{"PHP Warning", "php warning", "equals", false},
		{"PHP Warning", "PHP Warning", "equals", true},
		{"PHP Warning", "php", "starts_with", false},
		{"PHP Warning", "WARNING", "ends_with", false},
		{"A\nb", "a\nB", "contains_all", false},
		{"A\nb", "x\nB", "contains_any", false},
		{"PHP", "php", "not_contains", true},
		{"PHP", "php", "not_equals", true},
	}
	for _, c := range cases {
		if got := s.matchTextCase(c.src, c.pattern, c.cond, true).Hit; got != c.want {
			t.Errorf("区分大小写 matchTextCase(%q,%q,%q)=%v want %v", c.src, c.pattern, c.cond, got, c.want)
		}
	}
}

func TestResponseTypeMatches(t *testing.T) {
	jsonResp := &T.HttpResponse{Headers: map[string][]string{"Content-Type": {"application/json; charset=utf-8"}}, Body: []byte(`{"a":1}`)}
	htmlResp := &T.HttpResponse{Headers: map[string][]string{"content-type": {"text/html"}}, Body: []byte(`<html><body>x</body></html>`)}
	binResp := &T.HttpResponse{Headers: map[string][]string{"Content-Type": {"image/png"}}, Body: []byte{0x89, 'P', 'N', 'G', 0x00, 0x01}}
	plainResp := &T.HttpResponse{Headers: map[string][]string{"Content-Type": {"text/plain"}}, Body: []byte("ok")}

	cases := []struct {
		name string
		want string
		resp *T.HttpResponse
		ok   bool
	}{
		{"不判断：任意响应", "", binResp, true},
		{"JSON 命中", "json", jsonResp, true},
		{"JSON 不匹配 HTML", "json", htmlResp, false},
		{"HTML 命中", "html", htmlResp, true},
		{"HTML 不匹配 JSON", "html", jsonResp, false},
		{"二进制命中图片", "binary", binResp, true},
		{"二进制不匹配文本", "binary", plainResp, false},
		{"未知要求不限制", "unknown-type", htmlResp, true},
	}
	for _, c := range cases {
		if got := responseTypeMatches(c.want, c.resp); got != c.ok {
			t.Errorf("[%s] responseTypeMatches(%q)=%v want %v", c.name, c.want, got, c.ok)
		}
	}
}

// TestResponseTypeMatchesSniffsWithoutContentType Content-Type 缺失时按响应体嗅探。
func TestResponseTypeMatchesSniffsWithoutContentType(t *testing.T) {
	jsonResp := &T.HttpResponse{Body: []byte(`  {"ok":true}`)}
	htmlResp := &T.HttpResponse{Body: []byte(`<!DOCTYPE html><html></html>`)}
	binResp := &T.HttpResponse{Body: []byte{0xff, 0xfe, 0x00, 0x01}}

	if !responseTypeMatches("json", jsonResp) {
		t.Error("无 Content-Type 的 JSON 响应应被识别")
	}
	if !responseTypeMatches("html", htmlResp) {
		t.Error("无 Content-Type 的 HTML 响应应被识别")
	}
	if !responseTypeMatches("binary", binResp) {
		t.Error("无 Content-Type 的二进制响应应被识别")
	}
	if responseTypeMatches("json", htmlResp) {
		t.Error("HTML 响应不应被当作 JSON")
	}
}

// TestEvalSingleRuleResponseTypeAnyPacket 作用范围=任意一个包时，类型不符的包跳过、继续下一个。
func TestEvalSingleRuleResponseTypeAnyPacket(t *testing.T) {
	s := &Scanner{}
	responses := []*T.HttpResponse{
		{StatusCode: 200, Headers: map[string][]string{"Content-Type": {"text/html"}}, Body: []byte(`<html>no hit</html>`)},
		{StatusCode: 200, Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: []byte(`{"msg":"SQL syntax"}`)},
	}
	rule := conf.MatchRule{
		MatchType: "text", ResponseIndex: respIndexAll, Target: "body", Condition: "contains",
		Content: "SQL syntax", ResponseType: "json",
	}
	res, err := s.evalSingleRule(rule, rule.Content, responses)
	if err != nil {
		t.Fatalf("evalSingleRule err: %v", err)
	}
	if !res.Hit || res.HitResponseIndex != 1 {
		t.Fatalf("应命中第 2 个 JSON 包，实际 hit=%v idx=%d", res.Hit, res.HitResponseIndex)
	}
}

func TestEvalSingleRuleResponseTypeSinglePacket(t *testing.T) {
	s := &Scanner{}
	responses := []*T.HttpResponse{
		{StatusCode: 200, Headers: map[string][]string{"Content-Type": {"text/html"}}, Body: []byte(`SQL syntax`)},
	}
	rule := conf.MatchRule{
		MatchType: "text", ResponseIndex: 0, Target: "body", Condition: "contains",
		Content: "SQL syntax", ResponseType: "json",
	}
	res, err := s.evalSingleRule(rule, rule.Content, responses)
	if err != nil {
		t.Fatalf("evalSingleRule err: %v", err)
	}
	if res.Hit {
		t.Fatal("指定单包且类型不符时应判否")
	}
}
