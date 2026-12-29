package aiAgent

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	conf "github.com/AiAgent/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// tool_http —— HTTP 请求工具
// ============================================================================
// AI 验证漏洞的主力工具：重放原始请求、发送注入 payload、访问目标路径。
// 约束：
//   - 执行前经 SafeGuard 白名单校验（Agent 循环统一做，这里不再重复）；
//   - 全部请求经 T.HttpUrl 发起（2026-08-29）：遵循任务「安全测试代理/全局Cookie/自定义协议头」，
//     忽略自签名证书，响应体截断 8KB 回传模型；
//   - 不自动跟随重定向：手动逐跳跟随（最多 3 次），每一跳都重新过白名单，
//     防止 302 把请求带离目标域；
//   - T.HttpUrl 不接收 context：任务取消粒度退化为「步骤间检查」（Agent 循环每步后检查
//     Ctx），单请求超时由 timeout 参数兜底。
// ============================================================================

// httpToolTimeoutSec 单请求超时（秒）
const httpToolTimeoutSec = 15

// httpToolMaxRespBytes 允许读取的最大响应体积（读回后仅取前 maxObservationBody 展示）
const httpToolMaxRespBytes = 8 * 1024 * 1024

// executeHTTPRequest http_request 工具执行函数
func executeHTTPRequest(ctx context.Context, args map[string]any, s *Session) ToolResult {
	rawURL := strings.TrimSpace(argsGetString(args, "url"))
	if rawURL == "" {
		return ToolResult{Success: false, Output: "错误: url 参数为空"}
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "http://" + rawURL
	}

	// 白名单校验（双保险：Agent 循环已校验，工具层再校验一次防止内部调用绕过）
	if err := CheckURLAllowed(rawURL, s.Task.TargetScope); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}

	method := strings.ToUpper(strings.TrimSpace(argsGetString(args, "method")))
	if method == "" {
		method = http.MethodGet
	}

	// 解析模型传入的自定义请求头（每行 "Name: value"）；Host 头 T.HttpUrl 不支持改写，忽略并提示
	var extra []HeaderPair
	hostNote := ""
	if headers := argsGetString(args, "headers"); headers != "" {
		for _, p := range parseHeaderLines(headers) {
			if strings.EqualFold(p.Name, "Host") {
				hostNote = fmt.Sprintf("\n(注意: 自定义 Host 头不被支持，已忽略 Host: %s)", p.Value)
				continue
			}
			extra = append(extra, p)
		}
	}

	// 请求头 = 任务自定义协议头(底座) + 模型传入头(覆盖)
	headersText := headerPairsToText(mergeHeaderPairs(parseHeaderLines(s.Task.TaskHeaders), extra))

	// Cookie：任务全局 Cookie 为底座；若模型显式传了 Cookie 头则让 headers 中的生效
	//（T.HttpUrl 约定 cookieGo 参数优先于 headers 中的 Cookie，故显式 Cookie 时 cookieGo 置空）
	cookie := strings.TrimSpace(s.Task.TaskCookies)
	for _, p := range extra {
		if strings.EqualFold(p.Name, "Cookie") {
			cookie = ""
			break
		}
	}

	// 默认补基础头（模型与任务配置都未指定时）
	if !strings.Contains(strings.ToLower(headersText), "user-agent") {
		headersText = strings.TrimSpace(headersText + "\nUser-Agent: " + s.taskUserAgent())
	}
	if !strings.Contains(strings.ToLower(headersText), "accept:") {
		headersText = strings.TrimSpace(headersText + "\nAccept: */*")
	}

	start := time.Now()
	// body 解析（2026-09-02 v2 增强）：
	//   优先级：body_hex (0x/hex:) > body_b64 (base64:) > body (含 \xHH 转义)
	// 多种模式并存时，按 hex > b64 > text 取一种。
	var body string
	if hexStr := strings.TrimSpace(argsGetString(args, "body_hex")); hexStr != "" {
		decoded, ok := ParseHexOrBase64(hexStr)
		if !ok {
			return ToolResult{Success: false, URL: rawURL,
				Output: "错误: body_hex 格式无效（必须以 0x 或 hex: 开头，且为偶数长度十六进制）"}
		}
		body = decoded
	} else if b64Str := strings.TrimSpace(argsGetString(args, "body_b64")); b64Str != "" {
		decoded, ok := ParseHexOrBase64(b64Str)
		if !ok {
			return ToolResult{Success: false, URL: rawURL,
				Output: "错误: body_b64 格式无效（必须以 base64: 开头，且为合法 base64 字符串）"}
		}
		body = decoded
	} else {
		body = argsGetString(args, "body")
		body = unescapeBody(body)
	}
	current := httpToolEncodeSemicolons(rawURL)
	var resp *T.HttpResponse
	var lastErr error
	for redirect := 0; redirect <= 3; redirect++ {
		// 任务级页面编码（2026-10-11）：出站按目标站点编码 —— AI 发出的中文 POC/验证载荷
		// 在 GBK 站点上必须编成 GBK 字节，否则目标收到的是乱码，验证必然失败。
		// 恒等（UTF-8 站点 / 未启用 / Auto 未探明）时逐字节原样，行为零改动。
		release := s.egressAcquire(current) // R8：出站节流（默认 off，零改动）
		err, r := T.HttpUrl(current, method, s.encodeRequestBody(body), cookie, headersText, false,
			s.Task.TaskProxy, httpToolTimeoutSec, httpToolMaxRespBytes, true)
		if release != nil {
			release()
		}
		if err != nil {
			lastErr = err
			break
		}
		resp = r
		s.egressObserve(current, r.StatusCode, r.Headers)
		if redirect < 3 && isRedirectStatus(r.StatusCode) {
			location := ""
			if vs, ok := r.Headers["Location"]; ok && len(vs) > 0 {
				location = vs[0]
			}
			next := resolveRedirectURL(current, location)
			if next == "" {
				break
			}
			if err := CheckURLAllowed(next, s.Task.TargetScope); err != nil {
				return ToolResult{Success: false, URL: current,
					Output: fmt.Sprintf("HTTP %d 重定向到 %s 被目标白名单拦截: %v", r.StatusCode, next, err)}
			}
			current = next
			continue
		}
		break
	}
	if lastErr != nil {
		if isDialDeniedErr(lastErr) { // 拨号时锁定（R4）：连接时解析到元数据地址
			return ToolResult{Success: false, URL: current, Output: dialDeniedText(current)}
		}
		return ToolResult{Success: false, Output: "错误: 请求失败 " + lastErr.Error(), URL: rawURL}
	}
	if resp == nil {
		return ToolResult{Success: false, Output: "错误: 请求失败(无响应)", URL: rawURL}
	}

	// 读取响应体（截断 8KB）
	bodyBytes := resp.Body
	// 任务级页面编码（2026-10-11）：回传给模型的观察文本必须是 UTF-8 —— 否则 GBK 站点的
	// 中文在模型上下文里是一串乱码字节，AI 既读不懂页面内容、也无法与规则关键字对上。
	// 恒等（UTF-8 站点 / 未启用 / Auto 未探明）时与 `string(resp.Body)` **逐字节一致**。
	bodyText := s.decodedBody(resp)
	truncated := len(bodyText) > maxObservationBody
	if truncated {
		// 按字节截断后回退到合法 UTF-8 边界（最多回退 3 字节），避免切碎多字节字符
		cut := []byte(bodyText)[:maxObservationBody]
		for len(cut) > 0 && !utf8.Valid(cut) {
			cut = cut[:len(cut)-1]
		}
		bodyText = string(cut)
	}

	// 组装观察结果（状态行 + 响应头 + 响应体）
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("HTTP %d %s | 耗时 %dms | 长度 %d 字节\n",
		resp.StatusCode, http.StatusText(resp.StatusCode), time.Since(start).Milliseconds(), len(bodyBytes)))
	sb.WriteString("--- 响应头 ---\n")
	if resp.RawHeaders != "" {
		sb.WriteString(resp.RawHeaders)
	} else {
		for k, v := range resp.Headers {
			sb.WriteString(k + ": " + strings.Join(v, "; ") + "\n")
		}
	}
	sb.WriteString("--- 响应体 ---\n")
	sb.WriteString(bodyText)
	if truncated {
		sb.WriteString(fmt.Sprintf("\n...(响应体过长已截断，完整长度 %d 字节，可用正则工具提取关键内容)", len(bodyBytes)))
	}
	sb.WriteString(hostNote)

	// 记录 HTTP 交互快照（报告重放联动，2026-08-29）：随任务结果上报，
	// GUI 报告视图可一键把请求原文发送到重放模块复现
	s.recordHttpExchange(conf.AiHttpExchange{
		Method:      method,
		URL:         current,
		Host:        requestHost(current),
		HeadersText: headersText,
		Body:        body,
		StatusCode:  resp.StatusCode,
		TimeMs:      time.Since(start).Milliseconds(), // 2026-09-11 请求耗时（时间型漏洞判定依据，GUI 报告展示）
	})

	// AI 请求 Hook（2026-09-20）：该工具被用户在「全局Hook配置 → Hook管理」勾选为 AI 请求 Hook 时，
	// 把这次**真实请求/响应报文**回传控制器（落 log/hook/<TaskIde>.json，与漏洞 Hook 同一份列表）。
	// 放在最后、且不接收返回值：捕获是旁路观测，绝不能影响工具自身的返回内容。
	// 报文用与 POC 链路同一套组装函数（buildPocRequestText / buildPocResponseText），
	// 保证"Hook 里看到的报文"与"扫描结果里看到的 POC 报文"逐字同形。
	hookMIME := ""
	if vs, ok := resp.Headers["Content-Type"]; ok && len(vs) > 0 {
		hookMIME = vs[0]
	}
	s.captureAiHook("http_request",
		[]byte(buildPocRequestText(method, current, headersText, body)),
		[]byte(buildPocResponseText(resp)),
		aiHookMeta{
			Method:     method,
			URL:        current,
			StatusCode: resp.StatusCode,
			DurationMs: time.Since(start).Milliseconds(),
			MIME:       hookMIME,
		})

	return ToolResult{Success: true, Output: sb.String(), URL: current}
}

// requestHost 从完整 URL 提取 host（含端口）；解析失败返回空串
func requestHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Host
}

// httpToolEncodeSemicolons 把 query / fragment 里的裸 ";" 预编码成 "%3B"。
//
// 背景（2026-12-19 在线联调发现）：出站用的共享库 xsssql/tools.HttpUrl 会在**第一个裸分号处截断**
// 整个 URL——`?host=127.0.0.1;id` 实际发出的是 `?host=127.0.0.1`，命令执行 / 拼接类 payload 只要
// 用到分号就**静默失效**，AI 拿到的是正常响应，于是把真实漏洞判成不存在（假阴性）。
// 预编码后目标解码得到的值不变（HTTP 服务器按 %3B 解出 ";"），语义等价、不影响匹配。
// 已编码的 %3B / %3b 不动；路径里的分号（matrix 参数）不动。
func httpToolEncodeSemicolons(rawURL string) string {
	i := strings.IndexAny(rawURL, "?#")
	if i < 0 || !strings.Contains(rawURL[i:], ";") {
		return rawURL
	}
	return rawURL[:i] + strings.ReplaceAll(rawURL[i:], ";", "%3B")
}

// isRedirectStatus 是否重定向状态码
func isRedirectStatus(code int) bool {
	return code == http.StatusMovedPermanently || code == http.StatusFound ||
		code == http.StatusSeeOther || code == http.StatusTemporaryRedirect ||
		code == http.StatusPermanentRedirect
}

// resolveRedirectURL 以 base 解析 Location（支持绝对/相对地址），解析失败返回空串
func resolveRedirectURL(base, location string) string {
	location = strings.TrimSpace(location)
	if location == "" {
		return ""
	}
	if strings.HasPrefix(location, "http://") || strings.HasPrefix(location, "https://") {
		return location
	}
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(location)
	if err != nil {
		return ""
	}
	return u.ResolveReference(ref).String()
}
