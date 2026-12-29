package aiAgent

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// 真机联调发现：模型漏填 evidence_refs 时，系统按上报报文自动绑定
func TestAutoBindEvidenceRefs(t *testing.T) {
	s := &Session{}
	obs := s.getObservations()
	obs.record("http_request", `{"url":"http://t/ping.php?host=127.0.0.1","method":"GET"}`, "HTTP 200 | pong", "http://t/ping.php?host=127.0.0.1", true, 1)
	obs.record("http_request", `{"url":"http://t/other","method":"GET"}`, "HTTP 200 | x", "http://t/other", true, 1)
	obs.record("http_request", `{"url":"http://t/ping.php?host=127.0.0.1%3Bid","method":"GET"}`, "HTTP 200 | uid=0(root)", "http://t/ping.php?host=127.0.0.1%3Bid", true, 2)
	obs.record("ledger", `{"statement":"x"}`, "ok", "", true, 2)

	req := "GET /ping.php?host=127.0.0.1%3Bid HTTP/1.1\r\nHost: t\r\n\r\n"
	refs := autoBindEvidenceRefs(s, "http", req)
	if len(refs) != 2 || refs[0].Role != "baseline" || refs[0].Seq != 1 || refs[1].Role != "proof" || refs[1].Seq != 3 {
		t.Fatalf("应自动绑定基线 seq=1 与证明 seq=3：%+v", refs)
	}
	// 没有同路径的其它请求 → 只绑证明
	if r := autoBindEvidenceRefs(s, "http", "GET /other HTTP/1.1\r\nHost: t\r\n\r\n"); len(r) != 1 || r[0].Role != "proof" {
		t.Fatalf("无基线时只绑证明：%+v", r)
	}
	// 找不到对应交互 / 非报文形态 → 不硬凑
	if r := autoBindEvidenceRefs(s, "http", "GET /nope?a=1 HTTP/1.1\r\nHost: t\r\n\r\n"); r != nil {
		t.Fatalf("没有匹配的交互不应绑定：%+v", r)
	}
	if r := autoBindEvidenceRefs(s, "http", "不是请求报文"); r != nil {
		t.Fatalf("无法解析的报文不应绑定：%+v", r)
	}
	if r := autoBindEvidenceRefs(s, "tcp", "73746174"); r != nil {
		t.Fatalf("TCP/UDP 发现不自动绑定：%+v", r)
	}
	_ = conf.AiEvidenceRef{}
}
