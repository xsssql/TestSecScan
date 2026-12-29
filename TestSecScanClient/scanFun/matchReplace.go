package scanFun

import (
	"bytes"
	"encoding/json"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/common"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/lqqyt2423/go-mitmproxy/proxy"
)

// ApplyRequestRules 根据匹配和替换规则 修改请求包
func ApplyRequestRules(f *proxy.Flow, rules []conf.DefMatchReplacementRules) bool {
	if f == nil || f.Request == nil {
		return false
	}
	reqURL := f.Request.URL.String()
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-01"}, "", reqURL)
	}
	edit := false
	for _, rule := range rules {
		if !rule.MatchRulesStatus {
			continue
		}
		if !urlMatches(reqURL, rule.SpecifyUrl) {
			conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-02"}, "",
				rule.MatchRulesIde, rule.SpecifyUrl)
			continue
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-03"}, "", rule.MatchRulesIde, rule.Type)

		switch rule.Type {
		case 0:
			edit = applyHeaderRules(f.Request.Header, rule)
		case 1:
			edit, f.Request.Body = applyRawContentRule(f.Request.Body, rule)
		case 2, 3:
			edit = applyParamRules(f, rule)
		case 6:
			edit = applyRequestLineRule(f, rule)
		}
	}

	return edit
}

// ApplyResponseRules
// 返回值 返回=true 使用匹配和替换规则对数据进行替换处理
func ApplyResponseRules(f *proxy.Flow, rules []conf.DefMatchReplacementRules) bool {
	if f == nil || f.Response == nil {
		return false
	}
	reqURL := ""
	if f.Request != nil {
		reqURL = f.Request.URL.String()
	}

	edit := false
	for _, rule := range rules {
		if !rule.MatchRulesStatus {
			continue
		}
		if !urlMatches(reqURL, rule.SpecifyUrl) {
			continue
		}

		switch rule.Type {
		case 4:
			edit = applyResponseHeaderRules(f.Response, rule)
		case 5:
			edit, f.Response.Body = applyRawContentRule(f.Response.Body, rule)
		}
	}

	return edit
}

// ──────────────────────────────────────────────────
// URL 匹配
// ──────────────────────────────────────────────────

// urlMatches 只有两种情况允许处理：
//   - SpecifyUrl == "*" 或 ""：不限制 URL，全部处理
//   - 否则：当前请求 URL 必须包含 SpecifyUrl 字符串
func urlMatches(reqURL, specifyURL string) bool {
	if specifyURL == "*" || specifyURL == "" {
		return true
	}
	return strings.Contains(reqURL, specifyURL)
}

// ──────────────────────────────────────────────────
// Type=0 / Type=4  请求头 / 响应头
// 只在头数据里查找替换，绝不触碰 body
// ──────────────────────────────────────────────────
func applyHeaderRules(header http.Header, rule conf.DefMatchReplacementRules) bool {
	edit := false
	if rule.MatchRules == "*" {
		for k := range header {
			delete(header, k)
		}
		for _, line := range SplitLinesFast(rule.ReplaceContent) {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			idx := strings.Index(line, ":")
			if idx < 0 {
				continue
			}
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			if k != "" {
				edit = true
				header.Set(k, v)
			}
		}
		return edit
	}

	for k, vs := range header {
		for i, v := range vs {
			newV := doReplace(v, rule)
			if newV != v {
				edit = true
				header[k][i] = newV
				conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-04"}, "", k, v, newV)
			}
		}
	}

	return edit
}

// ──────────────────────────────────────────────────
// Type=4  响应头替换（含状态行自动识别）
// ──────────────────────────────────────────────────

// applyResponseHeaderRules 处理响应头替换
// 支持在 ReplaceContent 里配置状态行（如 "HTTP/1.1 302 Found"），自动识别并替换 StatusCode
// 状态行必须是 ReplaceContent 的第一行，且以 "HTTP/" 开头
// 返回值 返回true=对内容进行替换
func applyResponseHeaderRules(resp *proxy.Response, rule conf.DefMatchReplacementRules) bool {
	edit := false
	if rule.MatchRules == "*" {
		// 整体覆盖响应头
		// 先解析 ReplaceContent，第一行如果是状态行就提取出来单独处理
		lines := SplitLinesFast(rule.ReplaceContent)
		startIdx := 0

		if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[0]), "HTTP/") {
			// 第一行是状态行，解析 StatusCode
			statusLine := strings.TrimSpace(lines[0])
			code, reason := parseStatusLine(statusLine)
			if code > 0 {
				resp.StatusCode = code
				// reason 存到 Header 里的特殊字段（go-mitmproxy 会用到）
				// 如果框架支持 Status 字段直接赋值则优先使用
				_ = reason
				edit = true
				conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-05"}, "",
					resp.StatusCode, code, reason)
			}
			startIdx = 1 // 跳过状态行，后续处理普通头
		}

		// 清空原有响应头，重建
		for k := range resp.Header {
			delete(resp.Header, k)
		}
		for _, line := range lines[startIdx:] {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			idx := strings.Index(line, ":")
			if idx < 0 {
				continue
			}
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			if k != "" {
				edit = true
				resp.Header.Set(k, v)
			}
		}
		return edit
	}

	// 非 * 模式：在每个响应头 Value 里做查找替换
	for k, vs := range resp.Header {
		for i, v := range vs {
			newV := doReplace(v, rule)
			if newV != v {
				resp.Header[k][i] = newV
				edit = true
				conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-06"}, "", k, v, newV)
			}
		}
	}

	return edit
}

// parseStatusLine 解析 "HTTP/1.1 302 Found" 返回 (302, "Found")
func parseStatusLine(line string) (int, string) {
	// 格式：HTTP/x.x CODE Reason
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 2 {
		return 0, ""
	}
	code := 0
	fmt.Sscanf(parts[1], "%d", &code)
	reason := ""
	if len(parts) == 3 {
		reason = parts[2]
	}
	return code, reason
}

// applyRawContentRule 替换请求体
// ──────────────────────────────────────────────────
// Type=1 / Type=5  请求体 / 响应体原始替换
// ──────────────────────────────────────────────────
// 返回值:
//
//	返回1: true=进行替换,false=无需替换
func applyRawContentRule(content []byte, rule conf.DefMatchReplacementRules) (bool, []byte) {
	edit := false
	if rule.MatchRules == "*" {
		conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-07"}, "")
		edit = true
		return edit, []byte(rule.ReplaceContent)
	}
	original := string(content)
	replaced := doReplace(original, rule)
	if replaced != original { //原始内容和要替换的内容不一直需要替换
		edit = true
		conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-08"}, "")
	}
	return edit, []byte(replaced)
}

// ──────────────────────────────────────────────────
// Type=6  请求行替换
// ──────────────────────────────────────────────────

func applyRequestLineRule(f *proxy.Flow, rule conf.DefMatchReplacementRules) bool {
	req := f.Request
	requestLine := fmt.Sprintf("%s %s %s", req.Method, req.URL.RequestURI(), req.Proto)
	edit := false
	var newLine string
	if rule.MatchRules == "*" {
		newLine = strings.TrimSpace(rule.ReplaceContent)
	} else {
		newLine = doReplace(requestLine, rule)
	}

	if newLine == requestLine {
		return false
	}

	parts := strings.SplitN(newLine, " ", 3)
	if len(parts) < 2 {
		return false
	}
	req.Method = parts[0]
	if u, err := url.ParseRequestURI(parts[1]); err == nil {
		req.URL.Path = u.Path
		req.URL.RawQuery = u.RawQuery
		req.URL.RawPath = parts[1]
		edit = true
	}
	if len(parts) == 3 {
		req.Proto = parts[2]
		edit = true
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-09"}, "", requestLine, newLine)
	return edit
}

// ──────────────────────────────────────────────────
// Type=2 / Type=3  请求参数名 / 请求参数值
// ──────────────────────────────────────────────────
// 返回值:
//
//	返回是否对请求参数
func applyParamRules(f *proxy.Flow, rule conf.DefMatchReplacementRules) bool {
	edit := false
	req := f.Request

	if req.URL.RawQuery != "" {
		req.URL.RawQuery = replaceQueryParams(req.URL.RawQuery, rule)
		edit = true
	}

	if len(req.Body) > 0 {
		req.Body = replaceBodyParams(req.Body, req.Header, rule)
		edit = true
	}
	return edit
}

func replaceQueryParams(rawQuery string, rule conf.DefMatchReplacementRules) string {
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	newValues := url.Values{}
	for k, vs := range values {
		newK := k
		if rule.Type == 2 {
			// Type=2：替换参数名
			// MatchRules=* 整体不适用于参数名场景，跳过
			if rule.MatchRules != "*" {
				newK = doReplace(k, rule)
			}
		}

		var newVs []string
		for _, v := range vs {
			if rule.Type == 3 {
				// Type=3：MatchRules 是参数名，找到匹配的参数名才替换其值
				// MatchRules=* 表示替换所有参数的值
				if rule.MatchRules == "*" {
					newVs = append(newVs, rule.ReplaceContent)
				} else if paramNameMatches(k, rule) {
					// 参数名匹配上了，整体替换该参数的值为 ReplaceContent
					newVs = append(newVs, rule.ReplaceContent)
					conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-10"}, "",
						k, v, k, rule.ReplaceContent)
				} else {
					newVs = append(newVs, v)
				}
			} else {
				newVs = append(newVs, v)
			}
		}
		newValues[newK] = newVs
	}
	return newValues.Encode()
}

// paramNameMatches 判断参数名是否匹配规则中的 MatchRules
// Type=3 时 MatchRules 填的是参数名（精确匹配或正则）
func paramNameMatches(paramName string, rule conf.DefMatchReplacementRules) bool {
	if rule.IsRegex {
		re, err := regexp.Compile(rule.MatchRules)
		if err != nil {
			return false
		}
		return re.MatchString(paramName)
	}
	// 普通模式：精确匹配参数名
	return paramName == rule.MatchRules
}

func replaceBodyParams(body []byte, header http.Header, rule conf.DefMatchReplacementRules) []byte {
	ct := header.Get("Content-Type")
	mediaType, params, _ := mime.ParseMediaType(ct)

	switch {
	case strings.Contains(mediaType, "application/json"):
		return replaceJSONParams(body, rule)
	case strings.Contains(mediaType, "application/x-www-form-urlencoded"):
		return []byte(replaceQueryParams(string(body), rule))
	case strings.Contains(mediaType, "multipart/form-data"):
		boundary, ok := params["boundary"]
		if !ok {
			return body
		}
		return replaceMultipartParams(body, boundary, rule)
	default:
		return body
	}
}

func replaceJSONParams(body []byte, rule conf.DefMatchReplacementRules) []byte {
	var obj interface{}
	if err := json.Unmarshal(body, &obj); err != nil {
		return body
	}
	newObj := walkJSONParams(obj, rule)
	out, err := json.Marshal(newObj)
	if err != nil {
		return body
	}
	return out
}

func walkJSONParams(v interface{}, rule conf.DefMatchReplacementRules) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		newMap := make(map[string]interface{}, len(val))
		for k, vv := range val {
			newK := k
			if rule.Type == 2 && rule.MatchRules != "*" {
				newK = doReplace(k, rule)
			}
			if rule.Type == 3 {
				// Type=3：MatchRules 是参数名，匹配到就整体替换值
				if rule.MatchRules == "*" {
					// * 替换所有字符串类型的值
					if _, ok := vv.(string); ok {
						newMap[newK] = rule.ReplaceContent
					} else {
						newMap[newK] = walkJSONParams(vv, rule)
					}
				} else if paramNameMatches(k, rule) {
					// 参数名匹配，替换值
					newMap[newK] = rule.ReplaceContent
					conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-11"}, "", k, rule.ReplaceContent)
				} else {
					// 参数名不匹配，继续递归
					newMap[newK] = walkJSONParams(vv, rule)
				}
			} else {
				newMap[newK] = walkJSONParams(vv, rule)
			}
		}
		return newMap

	case []interface{}:
		for i, item := range val {
			val[i] = walkJSONParams(item, rule)
		}
		return val

	case string:
		// Type=2 的 key 替换在上层处理，这里不动 string value
		return val

	default:
		return val
	}
}

func replaceMultipartParams(body []byte, boundary string, rule conf.DefMatchReplacementRules) []byte {
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.SetBoundary(boundary)

	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		var partBuf bytes.Buffer
		_, _ = partBuf.ReadFrom(part)
		partContent := partBuf.Bytes()

		fieldName := part.FormName()
		fileName := part.FileName()

		newFieldName := fieldName
		if rule.Type == 2 && rule.MatchRules != "*" {
			newFieldName = doReplace(fieldName, rule)
		}

		newContent := partContent
		if rule.Type == 3 {
			// MatchRules 是参数名，匹配上才替换值
			if rule.MatchRules == "*" || paramNameMatches(fieldName, rule) {
				newContent = []byte(rule.ReplaceContent)
				conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-12"}, "",
					fieldName, rule.ReplaceContent)
			}
		}

		if fileName != "" {
			newFileName := fileName
			if rule.Type == 2 && rule.MatchRules != "*" {
				newFileName = doReplace(fileName, rule)
			}
			pw, err := writer.CreateFormFile(newFieldName, newFileName)
			if err != nil {
				continue
			}
			_, _ = pw.Write(newContent)
		} else {
			pw, err := writer.CreateFormField(newFieldName)
			if err != nil {
				continue
			}
			_, _ = pw.Write(newContent)
		}
	}
	writer.Close()
	return buf.Bytes()
}

// ──────────────────────────────────────────────────
// 底层替换工具
// ──────────────────────────────────────────────────

func doReplace(s string, rule conf.DefMatchReplacementRules) string {
	if rule.MatchRules == "" || s == "" {
		return s
	}
	if rule.IsRegex {
		re, err := regexp.Compile(rule.MatchRules)
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-13"}, "", rule.MatchRulesIde, err)
			return s
		}
		return re.ReplaceAllString(s, rule.ReplaceContent)
	}
	return strings.ReplaceAll(s, rule.MatchRules, rule.ReplaceContent)
}

/**
 * 标准化 URL
 *
 * 返回：
 * host     => 带协议 + 域名 + 端口（如：https://example.com:8080）
 * uri      => /path?query#fragment（不含域名，不存在则返回 ""）
 * fullURL  => 完整 URL
 */
func FormatURL(raw string) (host, uri, fullURL string) {
	if raw == "" {
		return "", "", ""
	}

	raw = common.NormalizeWSScheme(strings.TrimSpace(raw))

	//  默认补 https
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", "", ""
	}

	//  host（带协议 + 域名 + 端口）
	host = u.Scheme + "://" + u.Host

	//  uri（路径 + query + fragment）
	if u.Path != "" {
		uri = u.Path

		if u.RawQuery != "" {
			uri += "?" + u.RawQuery
		}
		if u.Fragment != "" {
			uri += "#" + u.Fragment
		}
	} else {
		// 没有路径 → 返回 /
		uri = "/"
	}

	//  fullURL
	if uri != "" {
		fullURL = host + uri
	} else {
		fullURL = host
	}

	return
}

/**
 * 高性能行分割（无正则）
 */
func SplitLinesFast(text string) []string {
	if text == "" {
		return []string{}
	}

	// 统一换行符：全部替换成 \n
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	parts := strings.Split(text, "\n")

	result := make([]string, 0, len(parts))

	for _, line := range parts {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}

	return result
}

// ApplyCustomHeaders 把用户配置的 Cookie 和自定义协议头合并到请求头上
// 用户填写的优先级最高：有重复 key 时用用户的值覆盖原有的
// 返回值:
//
//	返回是否对数据进行修改 修改=true
func ApplyCustomHeaders(f *proxy.Flow, task conf.NewWebScanTaskConfig) bool {
	if f == nil || f.Request == nil {
		return false
	}
	edit := false
	// ===== 1. 处理自定义 Cookie =====
	if task.GlobalCookies != "" {
		edit = applyCustomCookie(f.Request.Header, task.GlobalCookies)
	}

	// ===== 2. 处理自定义请求头 =====
	if len(task.DefaultCustomProtocolHeader) > 0 {
		editTemp := applyCustomRequestHeaders(f.Request.Header, task.DefaultCustomProtocolHeader)
		if editTemp == false {
			edit = true
		}
	}

	return edit
}

// applyCustomCookie 把用户填写的 Cookie 合并到请求头
// 用户填写格式支持两种：
//
//	带前缀：  "Cookie: a=1; b=2"
//	不带前缀："a=1; b=2"
//
// 合并规则：用户填写的 Cookie key 优先级最高，原请求里有但用户没填的保留
func applyCustomCookie(header http.Header, customCookie string) bool {
	// 去掉可能携带的 "Cookie:" 前缀
	raw := strings.TrimSpace(customCookie)
	if idx := strings.Index(strings.ToLower(raw), "cookie:"); idx == 0 {
		raw = strings.TrimSpace(raw[len("cookie:"):])
	}
	if raw == "" {
		return false
	}

	// 解析用户填写的 Cookie（key=value; key2=value2）
	userCookies := parseCookieLine(raw)
	if len(userCookies) == 0 {
		return false
	}

	// 解析原请求里已有的 Cookie
	existingCookies := parseCookieLine(header.Get("Cookie"))

	// 合并：用户的覆盖原有的，原有但用户没填的保留
	for k, v := range userCookies {
		existingCookies[k] = v
	}

	// 重新组装写回 Header
	header.Set("Cookie", buildCookieLine(existingCookies))
	conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-14"}, "", len(existingCookies))
	return true
}

// applyCustomRequestHeaders 把用户自定义的请求头合并到请求头
// 用户填写的格式：每行一个 "Key: Value"
// 合并规则：用户填写的 key 优先级最高（覆盖原有），原有但用户没填的保留
func applyCustomRequestHeaders(header http.Header, customHeaders string) bool {
	edit := false
	for _, line := range SplitLinesFast(customHeaders) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if k == "" {
			continue
		}
		// Cookie 单独处理，避免被这里覆盖掉已合并好的 Cookie
		if strings.ToLower(k) == "cookie" {
			continue
		}
		edit = true
		header.Set(k, v)
		conf.LogDebug(conf.LogOption{LangKey: "scan.matchReplace-15"}, "", k, v)
	}
	return edit
}

// parseCookieLine 把 "a=1; b=2; c=3" 解析为 map
// 保留顺序用 slice 不够灵活，这里用 map，重复 key 后者覆盖前者
func parseCookieLine(cookieStr string) map[string]string {
	result := make(map[string]string)
	cookieStr = strings.TrimSpace(cookieStr)
	if cookieStr == "" {
		return result
	}
	for _, pair := range strings.Split(cookieStr, ";") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		eqIdx := strings.Index(pair, "=")
		if eqIdx < 0 {
			// 没有 = 的 cookie name，值为空
			result[strings.TrimSpace(pair)] = ""
			continue
		}
		k := strings.TrimSpace(pair[:eqIdx])
		v := strings.TrimSpace(pair[eqIdx+1:])
		if k != "" {
			result[k] = v
		}
	}
	return result
}

// buildCookieLine 把 map 重新组装成 "a=1; b=2" 格式
// map 遍历顺序不固定，如果需要稳定顺序可以改用 []struct
func buildCookieLine(cookies map[string]string) string {
	parts := make([]string, 0, len(cookies))
	for k, v := range cookies {
		if v == "" {
			parts = append(parts, k)
		} else {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, "; ")
}
