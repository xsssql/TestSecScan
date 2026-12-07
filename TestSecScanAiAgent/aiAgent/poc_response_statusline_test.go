package aiAgent

// poc_response_statusline_test.go —— POC 响应报文首行必须为真实状态行（2026-09-16 新增）
//
// 用户实测：所有 AI 构建 POC 成功的响应报文，**首行都是 `HTTP 200`**，
// 而正常响应包首行应是 `HTTP/1.1 200 OK`（后接响应头、空行、响应体）。
//
// 根因：`buildPocResponseText` 自己拼了 `fmt.Sprintf("HTTP %d\n", hr.StatusCode)`，
// 而底层 `T.HttpResponse` 本就返回真实首行 `StatusLine`
// （工具库按 `resp.Proto + " " + resp.Status` 构造，即 `HTTP/1.1 200 OK`），此前没被用上。
// 影响面：该函数产出的是**存储型报文**——落 `ca_finding.PocResponse`、
// 推入 `scan_vuln_result.Requests[].ResponseData`、并出现在任务报告附录里，
// 所以用户复制去重放或与真实抓包对比时会失真（`HTTP 200` 不是合法首行）。
//
// 同轮还统一了换行符：工具返回的 `RawHeaders` 本就是 CRLF（线格式），
// 而我们追加的状态行/分隔空行原为 LF → 同一份报文混用两种换行。
// 现头部区块（状态行 + 响应头 + 空行）统一 CRLF，响应体原样保留。
//
// 本文件守住逐级取用与兜底，并显式断言"有 StatusLine 时不得再输出合成串"。

import (
	"strings"
	"testing"

	T "github.com/xsssql/tools/tools"
)

// TestCaStatusLinePrefersRealStatusLine 有真实 StatusLine 时必须原样采用（CRLF 结尾）。
func TestCaStatusLinePrefersRealStatusLine(t *testing.T) {
	cases := []struct {
		name string
		hr   *T.HttpResponse
		want string
	}{
		{"真机形态（Apache/Win64 + PHP）",
			&T.HttpResponse{StatusCode: 200, Proto: "HTTP/1.1", Status: "200 OK", StatusLine: "HTTP/1.1 200 OK\r\n"},
			"HTTP/1.1 200 OK\r\n"},
		{"302 重定向",
			&T.HttpResponse{StatusCode: 302, Proto: "HTTP/1.1", Status: "302 Found", StatusLine: "HTTP/1.1 302 Found\r\n"},
			"HTTP/1.1 302 Found\r\n"},
		{"无 CRLF 的 StatusLine 也要兼容",
			&T.HttpResponse{StatusCode: 404, StatusLine: "HTTP/1.1 404 Not Found"},
			"HTTP/1.1 404 Not Found\r\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := caStatusLine(c.hr); got != c.want {
				t.Errorf("首行应为 %q，实际 %q", c.want, got)
			}
		})
	}
}

// TestCaStatusLineFallbacks 逐级兜底：Proto+Status → Status → 合成串（保底不空）。
func TestCaStatusLineFallbacks(t *testing.T) {
	if got := caStatusLine(&T.HttpResponse{StatusCode: 200, Proto: "HTTP/1.1", Status: "200 OK"}); got != "HTTP/1.1 200 OK\r\n" {
		t.Errorf("应由 Proto+Status 组装，实际 %q", got)
	}
	if got := caStatusLine(&T.HttpResponse{StatusCode: 200, Status: "200 OK"}); got != "HTTP 200 OK\r\n" {
		t.Errorf("应输出 HTTP + Status，实际 %q", got)
	}
	if got := caStatusLine(&T.HttpResponse{StatusCode: 500}); got != "HTTP 500\r\n" {
		t.Errorf("最终兜底应为 HTTP <code>，实际 %q", got)
	}
	if got := caStatusLine(nil); got != "\r\n" {
		t.Errorf("nil 应返回单个 CRLF，实际 %q", got)
	}
}

// TestPocResponsePacketShape 完整报文形态：真实首行 + 响应头 + 空行 + 响应体，
// 且头部区块换行符统一为 CRLF（与真实抓包一致）。
func TestPocResponsePacketShape(t *testing.T) {
	hr := &T.HttpResponse{
		StatusCode: 200,
		Proto:      "HTTP/1.1",
		Status:     "200 OK",
		StatusLine: "HTTP/1.1 200 OK\r\n",
		RawHeaders: "X-Powered-By: PHP/8.0.2\r\n" +
			"Server: Apache/2.4.39 (Win64) OpenSSL/1.1.1b\r\n" +
			"Content-Type: text/html; charset=UTF-8\r\n",
		Body: []byte("<!DOCTYPE html>\n<html>"),
	}
	got := buildPocResponseText(hr)

	// 首行必须是真实状态行
	if !strings.HasPrefix(got, "HTTP/1.1 200 OK\r\n") {
		t.Fatalf("首行必须是真实状态行，实际前 60 字：%q", truncStr(got, 60))
	}
	// 头 → 空行 → 体 的分段正确（CRLF 分隔）
	if !strings.Contains(got, "charset=UTF-8\r\n\r\n<!DOCTYPE html>") {
		t.Errorf("响应头与响应体之间应恰好一个 CRLF 空行，实际：%q", truncStr(got, 200))
	}
	if !strings.Contains(got, "Server: Apache/2.4.39 (Win64)") {
		t.Error("应保留响应头")
	}
	// 不得残留旧的合成首行
	if strings.HasPrefix(got, "HTTP 200") {
		t.Error("不得再输出合成的 `HTTP 200` 首行（真实抓包是 HTTP/1.1 200 OK）")
	}
	// 头部区块不应出现裸 LF（混用换行会让报文看起来不整齐）
	head := got[:strings.Index(got, "\r\n\r\n")]
	for i, line := range strings.Split(head, "\r\n") {
		if strings.Contains(line, "\n") {
			t.Errorf("头部第 %d 行存在裸 LF（换行符未统一）：%q", i+1, line)
		}
	}
}

// TestPocResponseTruncatesBodyButKeepsStatusLine 响应体截断不应影响首行与响应头。
func TestPocResponseTruncatesBodyButKeepsStatusLine(t *testing.T) {
	big := strings.Repeat("A", caPocMaxResp+500)
	hr := &T.HttpResponse{
		StatusCode: 200, StatusLine: "HTTP/1.1 200 OK\r\n",
		RawHeaders: "Content-Type: text/plain\r\n", Body: []byte(big),
	}
	got := buildPocResponseText(hr)
	if !strings.HasPrefix(got, "HTTP/1.1 200 OK\r\n") {
		t.Errorf("截断场景首行仍须正确，实际 %q", truncStr(got, 60))
	}
	if !strings.Contains(got, "响应体过长已截断") {
		t.Error("超长响应体应标注截断")
	}
	if len(got) > caPocMaxResp+2000 {
		t.Errorf("截断后总长应受控，实际 %d 字节", len(got))
	}
}

// TestPocResponseHandlesMissingHeaders 无响应头时不应多出多余空行（首行后直接是空行+体）。
func TestPocResponseHandlesMissingHeaders(t *testing.T) {
	hr := &T.HttpResponse{StatusCode: 204, StatusLine: "HTTP/1.1 204 No Content\r\n"}
	got := buildPocResponseText(hr)
	if !strings.HasPrefix(got, "HTTP/1.1 204 No Content\r\n\r\n") {
		t.Errorf("首行后应恰好一个空行再跟响应体，实际 %q", got)
	}
}
