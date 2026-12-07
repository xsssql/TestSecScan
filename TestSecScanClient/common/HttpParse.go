package common

import (
	"bytes"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"strings"
)

// ═══════════════════════════════════════════════════════
// 公共类型
// ═══════════════════════════════════════════════════════

// ParsedHTTPRequest 请求解析结果
type ParsedHTTPRequest struct {
	Protocol       []byte // 请求协议，如 HTTP/1.1
	Method         []byte // 请求方法，如 POST
	URL            []byte // 请求路径，如 /api/upload
	Host           []byte // 域名（不含 http://），如 example.com:8080
	RequestHeaders []byte // 完整的 Header 块（不含请求行，内部以 \r\n 分隔）
	RequestBody    []byte // 请求体（二进制安全）
	IsHTTPS        bool   // 是否为 HTTPS
	RawSep         []byte // 检测到的原始换行符
}

// ParsedHTTPResponse 响应解析结果
type ParsedHTTPResponse struct {
	Protocol   []byte // 响应协议，如 HTTP/1.1
	StatusCode []byte // 状态码，如 200
	StatusText []byte // 状态描述，如 OK
	Headers    []byte // 完整的 Header 块（不含状态行，内部以 \r\n 分隔）
	Body       []byte // 响应体（二进制安全，可能是图片/压缩数据等）
	RawSep     []byte // 检测到的原始换行符
}

// ═══════════════════════════════════════════════════════
// 换行符检测与修复
// ═══════════════════════════════════════════════════════

var (
	bCRLF       = []byte("\r\n")
	bLF         = []byte("\n")
	bCR         = []byte("\r")
	bDoubleCRLF = []byte("\r\n\r\n")
	bDoubleLF   = []byte("\n\n")
)

// detectSep 检测原始字节中使用的换行符类型
// 返回值：检测到的 sep（\r\n 或 \n 或 \r）
// 优先级：\r\n > \n > \r
func detectSep(raw []byte) []byte {
	if bytes.Contains(raw, bCRLF) {
		return bCRLF
	}
	if bytes.Contains(raw, bLF) {
		return bLF
	}
	if bytes.Contains(raw, bCR) {
		return bCR
	}
	// 没有任何换行符（单行请求）
	return bCRLF
}

// NormalizeSep 将原始字节中所有换行符统一修复为标准 \r\n
// 处理三种情况：
//
//	\r\n → \r\n（已标准，保持不动）
//	\n   → \r\n（仅 LF，补 CR）
//	\r   → \r\n（仅 CR，补 LF）
//
// 注意：Body 部分是二进制，不能修复换行符！
// 所以此函数只修复 Header 区域，Body 原样保留。
// 参数 raw 是完整原始包，sep 是检测到的原始换行符
func normalizeSepHeaderOnly(raw []byte, sep []byte) []byte {
	doubleSep := append(sep, sep...) // 双换行（Header/Body 分隔）

	// 找到 Header 和 Body 的分界点
	splitIdx := bytes.Index(raw, doubleSep)
	if splitIdx < 0 {
		// 没有 Body，整体都是 Header，全部修复
		return normalizeAllSep(raw, sep)
	}

	headerPart := raw[:splitIdx]
	bodyPart := raw[splitIdx+len(doubleSep):]

	// 只修复 Header 部分的换行符
	fixedHeader := normalizeAllSep(headerPart, sep)

	// 重新拼接：修复后的 Header + 标准双 \r\n + 原始 Body（二进制不动）
	var buf bytes.Buffer
	buf.Write(fixedHeader)
	buf.Write(bDoubleCRLF) // 标准分隔符
	buf.Write(bodyPart)    // Body 原样，不修复
	return buf.Bytes()
}

// normalizeAllSep 将字节中所有换行符替换为 \r\n
// 仅用于 Header 区域，不能用于包含二进制的 Body
func normalizeAllSep(data []byte, originalSep []byte) []byte {
	if bytes.Equal(originalSep, bCRLF) {
		// 已经是 \r\n，不需要处理
		return data
	}
	if bytes.Equal(originalSep, bCR) {
		// 仅 \r：先把所有 \r 替换为 \r\n
		// 需要防止重复替换：逐字节扫描更安全
		return replaceCRWithCRLF(data)
	}
	// 仅 \n：把所有 \n 替换为 \r\n
	return bytes.ReplaceAll(data, bLF, bCRLF)
}

// replaceCRWithCRLF 将孤立的 \r（不跟着 \n 的 \r）替换为 \r\n
func replaceCRWithCRLF(data []byte) []byte {
	var buf bytes.Buffer
	buf.Grow(len(data))
	for i := 0; i < len(data); i++ {
		if data[i] == '\r' {
			buf.WriteByte('\r')
			// 检查下一个字节是否已经是 \n
			if i+1 < len(data) && data[i+1] == '\n' {
				buf.WriteByte('\n')
				i++ // 跳过已有的 \n
			} else {
				buf.WriteByte('\n') // 补上 \n
			}
		} else {
			buf.WriteByte(data[i])
		}
	}
	return buf.Bytes()
}

// ═══════════════════════════════════════════════════════
// 公共底层函数
// ═══════════════════════════════════════════════════════

// splitLines 按指定分隔符切行，返回 [][]byte
// 每个元素是原始切片引用，零拷贝，二进制安全
func splitLines(data []byte, sep []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	var lines [][]byte
	remaining := data
	for {
		idx := bytes.Index(remaining, sep)
		if idx < 0 {
			if len(remaining) > 0 {
				lines = append(lines, remaining)
			}
			break
		}
		lines = append(lines, remaining[:idx])
		remaining = remaining[idx+len(sep):]
	}
	return lines
}

// splitHeaderBody 将原始字节按双换行分割为 headerPart 和 bodyPart
// sep 是单行分隔符
// 返回 headerPart, bodyPart, 是否找到分隔符
func splitHeaderBody(raw []byte, sep []byte) (headerPart, bodyPart []byte, found bool) {
	doubleSep := append(append([]byte{}, sep...), sep...) // 安全构造，不修改原 sep
	idx := bytes.Index(raw, doubleSep)
	if idx < 0 {
		return raw, nil, false
	}
	return raw[:idx], raw[idx+len(doubleSep):], true
}

// GetHeaderValue 按 key 从 Headers 中提取值（大小写不敏感）
func GetHeaderValue(headers [][]byte, key string) []byte {
	keyBytes := []byte(key)
	for _, h := range headers {
		colonIdx := bytes.Index(h, []byte(":"))
		if colonIdx < 0 {
			continue
		}
		k := bytes.TrimSpace(h[:colonIdx])
		if bytes.EqualFold(k, keyBytes) {
			return bytes.TrimSpace(h[colonIdx+1:])
		}
	}
	return nil
}

// ═══════════════════════════════════════════════════════
// 请求包：解析
// ═══════════════════════════════════════════════════════

// ParseHTTPRequest 自动检测换行符，自动修复 Header 换行为标准 \r\n，Body 二进制不动
func ParseHTTPRequest(raw []byte) (*ParsedHTTPRequest, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("请求包为空")
	}

	rawSep := detectSep(raw)
	// 修复 Header 换行为标准 \r\n
	normalized := normalizeSepHeaderOnly(raw, rawSep)
	headerPart, bodyPart, _ := splitHeaderBody(normalized, bCRLF)

	// 找到第一行的位置（请求行）
	firstLineIdx := bytes.Index(headerPart, bCRLF)
	if firstLineIdx == -1 {
		return nil, fmt.Errorf("协议格式错误")
	}

	requestLine := headerPart[:firstLineIdx]
	// 重点：Headers 块是第一行之后的所有内容
	headersBlock := headerPart[firstLineIdx+len(bCRLF):]

	method, url, protocol, err := parseRequestLine(requestLine)
	if err != nil {
		return nil, err
	}

	result := &ParsedHTTPRequest{
		Method:         method,
		URL:            url,
		Protocol:       protocol,
		RequestHeaders: headersBlock, // 直接存入整个块
		RequestBody:    bodyPart,
		RawSep:         rawSep,
	}

	// 辅助解析：Host 依然需要从 headersBlock 中提取用于填充字段
	result.Host = extractHostFromBlock(headersBlock)
	if len(result.Host) == 0 {
		result.Host, result.URL = extractHostFromAbsoluteURL(result.URL)
	}

	// ── Step8：推断 HTTPS ──
	result.IsHTTPS = inferIsHTTPSFromBlock(result.Host, headersBlock, result.URL)

	return result, nil
}

// inferIsHTTPSFromBlock 推断 HTTPS
func inferIsHTTPSFromBlock(host []byte, headersBlock []byte, url []byte) bool {
	if bytes.HasPrefix(bytes.ToLower(url), []byte("https://")) {
		return true
	}
	// 检查常用 Header
	if bytes.Contains(bytes.ToLower(headersBlock), []byte("x-forwarded-proto: https")) {
		return true
	}
	return false
}

// extractHostFromBlock 从整块 Header 中提取 Host
func extractHostFromBlock(headersBlock []byte) []byte {
	lines := bytes.Split(headersBlock, bCRLF)
	for _, line := range lines {
		if bytes.HasPrefix(bytes.ToLower(line), []byte("host:")) {
			return bytes.TrimSpace(line[5:])
		}
	}
	return nil
}

// parseRequestLine 解析请求行：METHOD SP URL SP PROTOCOL
func parseRequestLine(line []byte) (method, url, protocol []byte, err error) {
	parts := bytes.SplitN(line, []byte(" "), 3)
	if len(parts) < 2 {
		return nil, nil, nil, fmt.Errorf("格式错误: %q", line)
	}
	method = parts[0]
	if len(parts) == 2 {
		return method, parts[1], []byte("HTTP/0.9"), nil
	}
	return method, parts[1], parts[2], nil
}

// extractHost 从 Header 行中提取 Host 字段值
func extractHost(headers [][]byte) []byte {
	for _, h := range headers {
		colonIdx := bytes.Index(h, []byte(":"))
		if colonIdx < 0 {
			continue
		}
		key := bytes.TrimSpace(h[:colonIdx])
		if bytes.EqualFold(key, []byte("host")) {
			return bytes.TrimSpace(h[colonIdx+1:])
		}
	}
	return nil
}

// extractHostFromAbsoluteURL 从绝对 URL 中分离 host 和相对路径
func extractHostFromAbsoluteURL(rawURL []byte) (host []byte, path []byte) {
	httpPrefix := []byte("http://")
	httpsPrefix := []byte("https://")
	lowerURL := bytes.ToLower(rawURL)

	var afterScheme []byte
	if bytes.HasPrefix(lowerURL, httpsPrefix) {
		afterScheme = rawURL[len(httpsPrefix):]
	} else if bytes.HasPrefix(lowerURL, httpPrefix) {
		afterScheme = rawURL[len(httpPrefix):]
	} else {
		return nil, rawURL
	}

	slashIdx := bytes.Index(afterScheme, []byte("/"))
	if slashIdx < 0 {
		return afterScheme, []byte("/")
	}
	return afterScheme[:slashIdx], afterScheme[slashIdx:]
}

// inferIsHTTPS 推断是否为 HTTPS
func inferIsHTTPS(host []byte, headers [][]byte, url []byte) bool {
	if bytes.HasPrefix(bytes.ToLower(url), []byte("https://")) {
		return true
	}
	if len(host) > 0 {
		colonIdx := bytes.LastIndex(host, []byte(":"))
		if colonIdx >= 0 && bytes.Equal(host[colonIdx+1:], []byte("443")) {
			return true
		}
	}
	for _, h := range headers {
		colonIdx := bytes.Index(h, []byte(":"))
		if colonIdx < 0 {
			continue
		}
		if bytes.EqualFold(bytes.TrimSpace(h[:colonIdx]), []byte("x-forwarded-proto")) {
			if bytes.EqualFold(bytes.TrimSpace(h[colonIdx+1:]), []byte("https")) {
				return true
			}
		}
	}
	return false
}

// ═══════════════════════════════════════════════════════
// 请求包：组装
// ═══════════════════════════════════════════════════════

// RebuildRequest 将解析结果重新组装为标准 \r\n 的原始请求字节
// Body 直接写入，二进制不做任何处理
func RebuildRequest(p *ParsedHTTPRequest) []byte {
	var buf bytes.Buffer
	buf.Write(p.Method)
	buf.WriteByte(' ')
	buf.Write(p.URL)
	buf.WriteByte(' ')
	buf.Write(p.Protocol)
	buf.Write(bCRLF)
	buf.Write(p.RequestHeaders) // 已经是块，直接写入
	buf.Write(bCRLF)            // Header/Body 之间的空行
	buf.Write(p.RequestBody)
	return buf.Bytes()
}

// ═══════════════════════════════════════════════════════
// 响应包：解析
// ═══════════════════════════════════════════════════════

// ParseHTTPResponse 解析原始 HTTP 响应包
// 自动检测换行符，自动修复 Header 换行为标准 \r\n，Body 二进制不动
func ParseHTTPResponse(raw []byte) (*ParsedHTTPResponse, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("响应包为空")
	}

	rawSep := detectSep(raw)
	normalized := normalizeSepHeaderOnly(raw, rawSep)
	headerPart, bodyPart, _ := splitHeaderBody(normalized, bCRLF)

	// 找到第一行的位置（状态行）
	firstLineIdx := bytes.Index(headerPart, bCRLF)
	if firstLineIdx == -1 {
		return nil, fmt.Errorf("响应格式错误")
	}

	statusLine := headerPart[:firstLineIdx]
	// 重点：Headers 块是第一行之后的所有内容
	headersBlock := headerPart[firstLineIdx+len(bCRLF):]

	protocol, statusCode, statusText, err := parseStatusLine(statusLine)
	if err != nil {
		return nil, err
	}

	return &ParsedHTTPResponse{
		Protocol:   protocol,
		StatusCode: statusCode,
		StatusText: statusText,
		Headers:    headersBlock, // 直接存入整个块
		Body:       bodyPart,
		RawSep:     rawSep,
	}, nil
}

// parseStatusLine 解析响应状态行：PROTOCOL SP STATUS_CODE SP STATUS_TEXT
// 例：HTTP/1.1 200 OK
//
//	HTTP/1.1 404 Not Found
func parseStatusLine(line []byte) (protocol, statusCode, statusText []byte, err error) {
	// 最多分 3 段（statusText 可能含空格，如 "Not Found"）
	parts := bytes.SplitN(line, []byte(" "), 3)
	if len(parts) < 2 {
		return nil, nil, nil, fmt.Errorf("状态行格式错误: %q", line)
	}
	protocol = parts[0]
	statusCode = parts[1]
	if len(parts) >= 3 {
		statusText = parts[2]
	} else {
		statusText = []byte("")
	}
	return
}

// ═══════════════════════════════════════════════════════
// 响应包：组装
// ═══════════════════════════════════════════════════════

// RebuildResponse 将解析结果重新组装为标准 \r\n 的原始响应字节
// Body 直接写入，二进制不做任何处理
func RebuildResponse(p *ParsedHTTPResponse) []byte {
	var buf bytes.Buffer
	buf.Write(p.Protocol)
	buf.WriteByte(' ')
	buf.Write(p.StatusCode)
	buf.WriteByte(' ')
	buf.Write(p.StatusText)
	buf.Write(bCRLF)
	buf.Write(p.Headers) // 已经是块，直接写入
	buf.Write(bCRLF)     // Header/Body 之间的空行
	buf.Write(p.Body)
	return buf.Bytes()
}

// ═══════════════════════════════════════════════════════
// 演示
// ═══════════════════════════════════════════════════════

func mainA() {
	// ── 测试1：请求包，\r 换行（老 Mac 风格），含二进制 Body ──
	raw1 := append(
		[]byte("POST /api/upload HTTP/1.1\rHost: example.com:443\rContent-Type: multipart/form-data\rContent-Length: 8\r\r"),
		[]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46}..., // JPEG 魔数
	)

	conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-01"}, "")
	req, err := ParseHTTPRequest(raw1)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-02"}, "", err)
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-03"}, "", req.Protocol)
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-04"}, "", req.Method)
		fmt.Printf("URL:     %s\n", req.URL)
		fmt.Printf("Host:    %s\n", req.Host)
		fmt.Printf("HTTPS:   %v\n", req.IsHTTPS)
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-05"}, "", req.RawSep)
		fmt.Println("Headers:")
		for _, h := range req.RequestHeaders {
			fmt.Printf("  [%c]\n", h)
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-06"}, "", len(req.RequestBody), req.RequestBody)

		rebuilt := RebuildRequest(req)
		// 验证 Body 二进制完整性
		if bytes.Equal(req.RequestBody, raw1[len(raw1)-8:]) {
			conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-07"}, "")
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-08"}, "", len(rebuilt))
	}

	// ── 测试2：响应包，\n 换行，Body 含 gzip 魔数 ──
	raw2 := append(
		[]byte("HTTP/1.1 200 OK\nContent-Type: application/json\nContent-Encoding: gzip\nContent-Length: 4\n\n"),
		[]byte{0x1F, 0x8B, 0x08, 0x00}..., // gzip 魔数
	)

	conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-09"}, "")
	resp, err := ParseHTTPResponse(raw2)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-02"}, "", err)
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-03"}, "", resp.Protocol)
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-10"}, "", resp.StatusCode)
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-11"}, "", resp.StatusText)
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-05"}, "", resp.RawSep)
		fmt.Println("Headers:")
		for _, h := range resp.Headers {
			fmt.Printf("  [%c]\n", h)
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-06"}, "", len(resp.Body), resp.Body)

		rebuilt := RebuildResponse(resp)
		if bytes.Equal(resp.Body, raw2[len(raw2)-4:]) {
			conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-07"}, "")
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-08"}, "", len(rebuilt))
	}

	// ── 测试3：响应包，404 状态，statusText 含空格 ──
	raw3 := []byte("HTTP/1.1 404 Not Found\r\nContent-Type: text/html\r\nContent-Length: 9\r\n\r\nnot found")
	conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-12"}, "")
	resp3, err := ParseHTTPResponse(raw3)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-02"}, "", err)
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-13"}, "",
			resp3.Protocol, resp3.StatusCode, resp3.StatusText)
		fmt.Printf("Body: %s\n", resp3.Body)
		rebuilt := RebuildResponse(resp3)
		if bytes.Equal(raw3, rebuilt) {
			conf.LogDebug(conf.LogOption{LangKey: "scan.HttpParse-14"}, "")
		}
	}
}

// ParseHeaders 将多行协议头文本解析为 map[string]string
//
// 支持换行符:
//   - \r\n
//   - \n
//   - \r
//
// 重复 Header 处理规则:
//  1. 可合并的协议头（RFC允许逗号拼接）进行合并
//  2. 不可合并的协议头保留第一个
//
// 例如:
//
//	Content-Type: application/json
//	Accept: text/html
//	Accept: application/json
//
// =>
//
//	map[string]string{
//	    "Content-Type": "application/json",
//	    "Accept": "text/html, application/json",
//	}
func ParseHeaders(raw string) map[string]string {
	headers := make(map[string]string)

	if raw == "" {
		return headers
	}

	// 统一换行符
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")

	lines := strings.Split(raw, "\n")

	// RFC中大多数Header允许合并
	// 以下是不建议合并的常见Header
	nonMergeHeaders := map[string]struct{}{
		"content-length":      {},
		"content-type":        {},
		"host":                {},
		"authorization":       {},
		"proxy-authenticate":  {},
		"proxy-authorization": {},
		"set-cookie":          {},
		"cookie":              {},
		"location":            {},
	}

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// 找第一个 :
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}

		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])

		if key == "" {
			continue
		}

		lowerKey := strings.ToLower(key)

		// 不存在直接设置
		oldValue, exists := headers[key]
		if !exists {
			headers[key] = value
			continue
		}

		// 不允许合并 => 保留第一个
		if _, ok := nonMergeHeaders[lowerKey]; ok {
			continue
		}

		// 避免重复值
		if oldValue == value {
			continue
		}

		// 合并
		headers[key] = oldValue + ", " + value
	}

	return headers
}
