package scanVuln

import (
	"strings"
	"testing"

	T "github.com/xsssql/tools/tools"
)

// TestBuildRawResponseText_NoBlankLineBeforeHeaders 回归：状态行与协议头之间不得出现空行。
//
// tools 库的 T.HttpResponse.StatusLine 自带尾部 CRLF（fmt.Sprintf("%s %s\r\n", ...)），
// 旧实现再补一个 "\r\n" ⇒ 组装出的报文是 "HTTP/1.1 200 OK\r\n\r\nContent-Type: ..."，
// GUI「扫描结果 > 漏洞详情 > 响应」页签会看到第一行与协议头之间多一行空行（用户报障）。
func TestBuildRawResponseText_NoBlankLineBeforeHeaders(t *testing.T) {
	cases := []struct {
		name     string
		resp     *T.HttpResponse
		expected string
	}{
		{
			name: "StatusLine 自带 CRLF（tools 库实际形态）",
			resp: &T.HttpResponse{
				StatusCode: 200,
				StatusLine: "HTTP/1.1 200 OK\r\n",
				RawHeaders: "Content-Type: text/html\r\n",
				Body:       []byte("<html></html>"),
			},
			expected: "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html></html>",
		},
		{
			name: "StatusLine 无尾部换行",
			resp: &T.HttpResponse{
				StatusCode: 200,
				StatusLine: "HTTP/1.1 200 OK",
				RawHeaders: "Content-Type: text/html\r\n",
				Body:       []byte("ok"),
			},
			expected: "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\nok",
		},
		{
			name: "StatusLine 为空按状态码构造",
			resp: &T.HttpResponse{
				StatusCode: 404,
				Status:     "Not Found",
				RawHeaders: "Server: nginx\n",
				Body:       []byte("not found"),
			},
			expected: "HTTP/1.1 404 Not Found\r\nServer: nginx\n\r\nnot found",
		},
		{
			name: "无协议头：状态行后直接空行",
			resp: &T.HttpResponse{
				StatusCode: 204,
				StatusLine: "HTTP/1.1 204 No Content\r\n",
			},
			expected: "HTTP/1.1 204 No Content\r\n\r\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildRawResponseText(tc.resp)
			if got != tc.expected {
				t.Fatalf("报文不符\n期望: %q\n实际: %q", tc.expected, got)
			}
			// 第一行之后紧跟协议头（有协议头时）；任何情况下都不应出现 "状态行\r\n\r\n协议头"
			firstBreak := strings.Index(got, "\r\n")
			if firstBreak >= 0 && tc.resp.RawHeaders != "" {
				rest := got[firstBreak+2:]
				if strings.HasPrefix(rest, "\r\n") {
					t.Fatalf("状态行与协议头之间出现空行: %q", got)
				}
			}
		})
	}
}
