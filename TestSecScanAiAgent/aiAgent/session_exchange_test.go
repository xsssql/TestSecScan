package aiAgent

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// newExchangeTestSession 构造带空白轨迹的测试会话
func newExchangeTestSession() *Session {
	return newSession(conf.AiPentestTask{}, conf.AiConfig{}, nil, "")
}

// TestRecordHttpExchangeCap 记录超过上限时应丢弃最早的交互
func TestRecordHttpExchangeCap(t *testing.T) {
	s := newExchangeTestSession()
	for i := 0; i < maxHttpExchanges+5; i++ {
		s.recordHttpExchange(conf.AiHttpExchange{Method: "GET", URL: "http://a/" + strconv.Itoa(i), StatusCode: 200})
	}
	snap := s.httpExchangesSnapshot()
	if len(snap) != maxHttpExchanges {
		t.Fatalf("期望保留 %d 条，实际 %d 条", maxHttpExchanges, len(snap))
	}
	if !strings.HasSuffix(snap[0].URL, "/5") {
		t.Fatalf("最早 5 条应被丢弃，实际最早 URL=%s", snap[0].URL)
	}
	if !strings.HasSuffix(snap[len(snap)-1].URL, "/24") {
		t.Fatalf("最新一条应保留，实际 URL=%s", snap[len(snap)-1].URL)
	}
}

// TestHttpExchangesSnapshotIsCopy 快照必须是副本，后续修改不影响已取出的结果
func TestHttpExchangesSnapshotIsCopy(t *testing.T) {
	s := newExchangeTestSession()
	s.recordHttpExchange(conf.AiHttpExchange{Method: "POST", URL: "http://a/x"})
	snap1 := s.httpExchangesSnapshot()
	s.recordHttpExchange(conf.AiHttpExchange{Method: "GET", URL: "http://a/y"})
	if len(snap1) != 1 {
		t.Fatalf("快照应为 1 条，实际 %d 条", len(snap1))
	}
	if len(s.httpExchangesSnapshot()) != 2 {
		t.Fatalf("会话内应为 2 条")
	}
}

// TestStepsJSONContainsExchanges StepsJson 导出为包装对象并包含 httpExchanges
func TestStepsJSONContainsExchanges(t *testing.T) {
	s := newExchangeTestSession()
	s.recordHttpExchange(conf.AiHttpExchange{
		Method: "GET", URL: "http://a/?p=1", Host: "a", HeadersText: "User-Agent: t", StatusCode: 200,
	})
	var exported stepTraceExport
	if err := json.Unmarshal([]byte(s.StepsJSON()), &exported); err != nil {
		t.Fatalf("StepsJson 应为合法包装对象: %v", err)
	}
	if len(exported.HttpExchanges) != 1 || exported.HttpExchanges[0].Host != "a" {
		t.Fatalf("httpExchanges 未正确导出: %+v", exported.HttpExchanges)
	}
	if exported.Steps == nil {
		t.Fatalf("steps 字段应存在（可为空数组）")
	}
}

// TestRequestHost requestHost 从 URL 提取 host
func TestRequestHost(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://a.com/path", "a.com"},
		{"https://a.com:8443/x?y=1", "a.com:8443"},
		{"not a url", ""},
	}
	for _, c := range cases {
		if got := requestHost(c.in); got != c.want {
			t.Errorf("requestHost(%q)=%q 期望 %q", c.in, got, c.want)
		}
	}
}
