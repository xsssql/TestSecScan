package scanVuln

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// 敏感信息检测「不匹配请求 URL」护栏（2026-10-20）
// ============================================================================
//
// 用户报障（原文）："扫描节点在匹配敏感信息的时候不匹配请求的url，现在很多匹配出来的漏洞都
// 匹配到请求的url了，尤其是在 poc 模版扫描的时候，本来很多接口就是请求的敏感接口，
// 导致那种请求的敏感接口也被匹配到，误报非常的高"。
//
// 真因：vuln-000007 的专项规则里有一批 `location: urlPath` 的「敏感路径」规则
// （/actuator、/swagger/、/graphql、/graphiql…），主动扫描把它们和**请求 URL** 比对。
// 而 POC 模板本来就按设计直接请求这些敏感接口 ⇒ "我请求了它，所以它敏感"，命中与响应内容无关，
// 是必然误报。判定改为：urlPath 规则不参与主动/被动检测，只对响应内容做匹配（body 规则照常）。

func TestSensitiveRuleUsesRequestURL(t *testing.T) {
	cases := []struct {
		location string
		expect   bool
	}{
		{"urlPath", true},
		{" URLPATH ", true},
		{"body", false},
		{"", false},
		{"header", false},
	}
	for _, c := range cases {
		rule := conf.SpecialRule{"location": c.location}
		if got := sensitiveRuleUsesRequestURL(rule); got != c.expect {
			t.Fatalf("location=%q 判定=%v，期望 %v", c.location, got, c.expect)
		}
	}
}

// TestActiveScanDoesNotMatchRequestURL 主动检测：请求 URL 命中「敏感路径」规则不得上报。
//
// 通过 Scanner.reportedSensitive 观察是否走到上报前一步（Flow 为空时 reportSensitiveInfo
// 直接返回，不会发 TCP），既能断言"没命中"，也不需要真实网络。
func TestActiveScanDoesNotMatchRequestURL(t *testing.T) {
	newScanner := func(rules ...conf.SpecialRule) *Scanner {
		return &Scanner{opt: ScannerOption{
			TaskIde:              "t-sensitive-url",
			UUID:                 "u",
			EnableSensitiveCheck: true,
			SensitiveVulnForm:    &conf.VulnFormYaml{VulnIde: "vuln-000007"},
			SpecialRules:         rules,
		}}
	}
	req := &T.HttpRequest{Method: "GET", URL: "http://10.0.0.5/actuator/env"}
	resp := &T.HttpResponse{
		StatusCode: 200,
		HeadersMap: map[string]string{"Content-Type": "text/plain"},
		Body:       []byte("ok"),
	}

	// ① 只放 urlPath 规则：URL 含 /actuator，响应体不含 —— 不得产生任何命中
	s := newScanner(conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "敏感路径",
		"keyword": "/actuator", "describe": "SpringbootActuator", "isOpen": "true",
	})
	s.checkSensitiveResponse(req, resp)
	if len(s.reportedSensitive) != 0 {
		t.Fatalf("不得用请求 URL 命中敏感信息规则，实际上报: %+v", s.reportedSensitive)
	}

	// ② 对照组：响应体确实含敏感内容时，body 规则仍要正常上报（闸门不能把检测一起关掉）
	s = newScanner(
		conf.SpecialRule{
			"match": "keyword", "location": "urlPath", "type": "敏感路径",
			"keyword": "/actuator", "describe": "SpringbootActuator", "isOpen": "true",
		},
		conf.SpecialRule{
			"match": "keyword", "location": "body", "type": "敏感内容",
			"keyword": "AKIA", "describe": "云密钥", "isOpen": "true",
		},
	)
	resp.Body = []byte("access key = AKIAIOSFODNN7")
	s.checkSensitiveResponse(req, resp)
	if s.reportedSensitive[req.URL+"|云密钥"] != true {
		t.Fatalf("响应体命中 body 规则时必须照常上报，实际: %+v", s.reportedSensitive)
	}
	if s.reportedSensitive[req.URL+"|SpringbootActuator"] {
		t.Fatal("urlPath 规则仍被请求 URL 命中（应已过滤）")
	}
}

// TestPassiveSensitiveMatcherIgnoresURLPathRules 被动匹配：urlPath 规则不得拿响应体当 URL 比对。
func TestPassiveSensitiveMatcherIgnoresURLPathRules(t *testing.T) {
	m := &PassiveSensitiveMatcher{
		hits: []conf.SpecialRule{
			{"match": "keyword", "location": "urlPath", "type": "敏感路径",
				"keyword": "/actuator", "describe": "SpringbootActuator", "isOpen": "true"},
			{"match": "keyword", "location": "body", "type": "敏感内容",
				"keyword": "AKIA", "describe": "云密钥", "isOpen": "true"},
		},
	}
	// 正文里出现 /actuator 字样 ≠ URL 命中，不得上报「敏感路径」
	if got := m.Check("GET", "http://a.com/news", "deploy note: /actuator is enabled"); len(got) != 0 {
		t.Fatalf("urlPath 规则不得匹配响应体: %+v", got)
	}
	// body 规则不受影响
	got := m.Check("GET", "http://a.com/news", "access key = AKIAIOSFODNN7")
	if len(got) != 1 || got[0].Describe != "云密钥" {
		t.Fatalf("body 规则应正常命中: %+v", got)
	}
}
