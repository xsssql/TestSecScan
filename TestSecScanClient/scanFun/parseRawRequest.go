package scanFun

import (
	"net/url"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ParseRawRequestToFlow 解析 burp 式原始请求报文为 HttpCapturedFlow
// 输入格式（原始 HTTP 请求报文）：
//
//	POST /login HTTP/1.1
//	Host: example.com
//	Content-Type: application/json
//
//	{"user":"admin"}
//
// 提取 Method / URL（Host: 值 + 请求行路径拼接）/ 协议头 / Body。
func ParseRawRequestToFlow(raw string, forceHttps bool) *conf.HttpCapturedFlow {
	flow := &conf.HttpCapturedFlow{
		Method: "GET",
		TLS:    "HTTP",
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return flow
	}

	// 拆 请求行+头 / body
	var head string
	var body string
	if idx := strings.Index(raw, "\n\n"); idx >= 0 {
		head = raw[:idx]
		body = raw[idx+2:]
	} else {
		head = raw
	}
	head = strings.TrimSpace(head)

	lines := strings.Split(head, "\n")
	if len(lines) == 0 {
		return flow
	}

	// 请求行：METHOD PATH HTTP/1.1
	reqLine := strings.Fields(lines[0])
	var method, path string
	if len(reqLine) >= 1 {
		method = reqLine[0]
	}
	if len(reqLine) >= 2 {
		path = reqLine[1]
	}
	if method != "" {
		flow.Method = strings.ToUpper(method)
	}

	// 协议头
	var host string
	var headerLines []string
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if idx := strings.IndexByte(l, ':'); idx > 0 {
			key := strings.TrimSpace(l[:idx])
			val := strings.TrimSpace(l[idx+1:])
			if strings.EqualFold(key, "Host") {
				host = val
			}
			headerLines = append(headerLines, l)
		}
	}
	flow.RequestHeadersRaw = []byte(strings.Join(headerLines, "\n"))

	// URL：Host 头 + 请求行路径
	scheme := "http"
	if forceHttps {
		scheme = "https"
	}
	u := path
	if !strings.HasPrefix(u, "http") && host != "" {
		u = scheme + "://" + host + path
	}
	flow.URL = u
	if u2, err := url.Parse(u); err == nil && u2.Hostname() != "" {
		flow.Domain = u2.Hostname()
		if u2.Scheme == "https" {
			flow.TLS = "HTTPS"
		}
	}

	flow.RequestBody = []byte(body)
	return flow
}
