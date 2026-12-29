package aiAgent

import (
	"net"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// R2：流量证据绑定（2026-12-19）

func evidenceArgs() map[string]any {
	return map[string]any{
		"name": "命令执行", "url": "http://a.com/ping.php", "rank": "critical", "method": "GET",
		"request": "GET /ping.php?host=127.0.0.1;id HTTP/1.1\r\nHost: a.com\r\n\r\n",
	}
}

func TestParseEvidenceRefsRejectsUnknownSeqAndBadRole(t *testing.T) {
	s := newGateSession()
	sendObs(s, `{"url":"http://a.com/ping.php?host=127.0.0.1"}`, "HTTP 200\nok")
	b1 := s.getObservations().record("http_request", "{}", "HTTP 200\nok", "http://a.com/ping.php", true, 1)
	if _, err := parseEvidenceRefs(s, map[string]any{"evidence_refs": []any{map[string]any{"seq": 999.0, "role": "proof"}}}); err == nil ||
		!strings.Contains(err.Error(), "不在本会话的观察日志里") {
		t.Fatalf("引用不存在的 seq 应被拒绝：%v", err)
	}
	if _, err := parseEvidenceRefs(s, map[string]any{"evidence_refs": []any{map[string]any{"seq": float64(b1), "role": "guess"}}}); err == nil {
		t.Fatal("非法 role 应被拒绝")
	}
	if _, err := parseEvidenceRefs(s, map[string]any{"evidence_refs": []any{"x"}}); err == nil {
		t.Fatal("非对象条目应被拒绝")
	}
	if refs, err := parseEvidenceRefs(s, map[string]any{"evidence_refs": []any{map[string]any{"seq": float64(b1), "role": "baseline", "note": "基线"}}}); err != nil ||
		len(refs) != 1 || refs[0].Tool != "http_request" || refs[0].Output != "HTTP 200\nok" {
		t.Fatalf("合法引用应带回观察日志内容：%v %+v", err, refs)
	}
	if refs, err := parseEvidenceRefs(s, map[string]any{}); err != nil || refs != nil {
		t.Fatal("不传 evidence_refs 应为可选")
	}
}

func TestEvidenceRoleNote(t *testing.T) {
	if evidenceRoleNote(nil) != "" {
		t.Fatal("无引用不提示")
	}
	same := "HTTP 200\nok"
	n := evidenceRoleNote([]conf.AiEvidenceRef{{Role: "supporting"}})
	if !strings.Contains(n, "缺 proof") {
		t.Fatalf("没有 proof 应提示：%q", n)
	}
	n = evidenceRoleNote([]conf.AiEvidenceRef{{Role: "baseline", Output: same}, {Role: "proof", Output: same}})
	if !strings.Contains(n, "与基线相同") {
		t.Fatalf("证明与基线相同应点名：%q", n)
	}
	if evidenceRoleNote([]conf.AiEvidenceRef{{Role: "baseline", Output: same}, {Role: "proof", Output: "uid=0(root)"}}) != "" {
		t.Fatal("基线与证明不同时不应提示")
	}
}

func TestReportVulnCarriesEvidenceRefs(t *testing.T) {
	var sent conf.AiFindingReport
	prev := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _, command2, reqID, _, _ string, data any) error {
		if r, ok := data.(conf.AiFindingReport); ok && command2 == conf.AiCmdReportFinding {
			sent = r
			ResolveOobResponse(reqID, []byte(`{"Success":true,"VulnHash":"h1","Message":"ok"}`))
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = prev })
	s := newGateSession()
	b := s.getObservations().record("http_request", `{"url":"http://a.com/ping.php?host=127.0.0.1"}`, "HTTP 200\nok", "http://a.com/ping.php", true, 1)
	p := s.getObservations().record("http_request", `{"url":"http://a.com/ping.php?host=127.0.0.1;id"}`, "uid=0(root)", "http://a.com/ping.php", true, 1)

	args := evidenceArgs()
	args["evidence_refs"] = []any{map[string]any{"seq": float64(b), "role": "baseline"}, map[string]any{"seq": float64(p), "role": "proof", "note": "id 回显"}}
	res := executeReportVuln(nil, args, s)
	if !res.Success {
		t.Fatalf("带合法证据的上报应成功：%s", res.Output)
	}
	if len(sent.EvidenceRefs) != 2 || sent.EvidenceRefs[1].Output != "uid=0(root)" || sent.EvidenceRefs[1].Note != "id 回显" {
		t.Fatalf("上报应携带证据引用：%+v", sent.EvidenceRefs)
	}
	// 引用不存在的 seq：整个上报被拒，且没有发到控制器
	sent = conf.AiFindingReport{}
	args = evidenceArgs()
	args["force"] = true
	args["evidence_refs"] = []any{map[string]any{"seq": 999.0, "role": "proof"}}
	res = executeReportVuln(nil, args, s)
	if res.Success || !strings.Contains(res.Output, "evidence_refs 无效") {
		t.Fatalf("引用不存在的 seq 应整个上报被拒：%+v", res)
	}
	if sent.Name != "" {
		t.Fatal("被拒的上报不应发到控制器")
	}
}
