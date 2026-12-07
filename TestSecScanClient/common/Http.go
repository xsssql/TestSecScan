package common

import (
	"bytes"
	"fmt"
	T "github.com/xsssql/tools/tools"
	"net/url"
	"strings"
)

// BuildBurpRequest 将 HttpRequest 组装为 Burp 原始 HTTP 请求数据包
func BuildBurpRequest(req T.HttpRequest) ([]byte, error) {
	// 解析 URL
	u, err := url.Parse(req.URL)
	if err != nil {
		return []byte(""), fmt.Errorf("invalid URL: %w", err)
	}

	// 确保有路径，如果为空则设为 "/"
	requestURI := u.RequestURI()
	if requestURI == "" {
		requestURI = "/"
	}

	//请求行：方法 + 空格 + 请求路径 + HTTP/1.1
	// 这里使用 HTTP/1.1，符合 Burp 默认行为
	var buf bytes.Buffer
	buf.WriteString(req.Method)
	buf.WriteByte(' ')
	buf.WriteString(requestURI)
	buf.WriteString(" HTTP/1.1\r\n")

	// 解析用户自定义 Headers，提取除 Host 外的头部
	hasHost := false
	if req.Headers != "" {
		// 按行分割，兼容 \r\n 和 \n
		lines := strings.Split(req.Headers, "\n")
		for _, line := range lines {
			line = strings.TrimRight(line, "\r") // 去掉回车
			line = strings.TrimSpace(line)       // 去掉前后空白
			if line == "" {
				continue
			}
			// 如果该行是 Host 头部，记录下来并跳过，稍后统一添加
			if strings.HasPrefix(strings.ToLower(line), "host:") {
				hasHost = true
				// 也可以直接使用用户提供的 Host，这里选择保留用户的值
				buf.WriteString(line)
				buf.WriteString("\r\n")
				continue
			}
			buf.WriteString(line)
			buf.WriteString("\r\n")
		}
	}

	// 添加 Host 头（如果用户 Headers 中没有）
	if !hasHost {
		buf.WriteString("Host: ")
		buf.WriteString(u.Host) // 包含端口（非默认端口时）
		buf.WriteString("\r\n")
	}

	//添加 Cookie 头（如果存在）
	if req.Cookie != "" {
		buf.WriteString("Cookie: ")
		buf.WriteString(req.Cookie)
		buf.WriteString("\r\n")
	}

	// 处理请求体与 Content-Length
	body := req.PostData
	// 如果 body 不为 nil，则写入 Content-Length 并附加 body
	if body != nil {
		// 注意：若 body 为空切片，表示发送空请求体，Content-Length: 0
		buf.WriteString(fmt.Sprintf("Content-Length: %d\r\n", len(body)))
	}

	// 头部结束标记空行
	buf.WriteString("\r\n")

	// 写入请求体（如果有）
	if body != nil && len(body) > 0 {
		buf.Write(body)
	}

	return buf.Bytes(), nil
}

// BuildBurpResponse 将 T.HttpResponse 组装为 Burp 原始 HTTP 响应数据包
func BuildBurpResponse(resp T.HttpResponse) []byte {
	var buf bytes.Buffer

	// 状态行
	statusLine := strings.TrimRight(resp.StatusLine, "\r\n")
	if statusLine == "" {
		// 如果没有 StatusLine，用 Proto 和 Status 构造
		statusLine = resp.Proto + " " + resp.Status
	}
	buf.WriteString(statusLine)
	buf.WriteString("\r\n")

	// 头部
	// 优先使用 Headers map，它包含完整的响应头
	if len(resp.Headers) > 0 {
		for key, values := range resp.Headers {
			for _, v := range values {
				buf.WriteString(key)
				buf.WriteString(": ")
				buf.WriteString(v)
				buf.WriteString("\r\n")
			}
		}
	} else if resp.RawHeaders != "" {
		// 如果 Headers 为空，回退到 RawHeaders
		raw := strings.TrimRight(resp.RawHeaders, "\r\n")
		buf.WriteString(raw)
		buf.WriteString("\r\n")
	}

	//追加 Cookie 字段（如果非空且可能未包含在 Headers 中）
	if resp.Cookie != "" {
		cookieStr := strings.TrimRight(resp.Cookie, "\r\n")
		buf.WriteString(cookieStr)
		buf.WriteString("\r\n")
	}

	//头部与主体之间的空行
	buf.WriteString("\r\n")

	//  响应体
	if len(resp.Body) > 0 {
		buf.Write(resp.Body)
	}

	return buf.Bytes()
}
