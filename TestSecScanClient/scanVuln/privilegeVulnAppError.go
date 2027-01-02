package scanVuln

import (
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 全局应用程序错误检测（vuln-000006）
// ============================================================
// 该漏洞是"全局检测"：当任务选中的漏洞模板包含 vuln-000006 时，
// 所有请求（特权漏洞检测 + yaml 模板扫描）的响应都会检查是否存在关键应用报错信息
// （Java 堆栈 / PHP 报错 / ThinkPHP 报错 / 数据库错误 / 通用异常等）。
// 与"不存在的页面(404)"相似度检测区分：若响应与该域名 404 基线高度相似则跳过（不误报）。
//
// 2026-09-08 精度优化（用户反馈普通页面被误报"应用程序错误信息泄露"）：
//   - 签名拆分为 强特征 / 弱特征 两级：强特征（框架/组件专有错误串）单次命中即判定；
//     弱特征（warning: / notice: / internal server error 等通用词）单独出现不再判定；
//   - 弱特征需满足任一确认条件：同一响应命中 ≥2 个不同弱特征 / 同一弱特征出现 ≥3 次 /
//     响应状态码 ≥500；
//   - PHP 错误标记格式（<b>Warning</b>: ... on line N）按强特征处理；
//   - 移除危险子串 "tp-"（任何包含 "http-" 的文本都会误命中）；
//   - 上报时记录 实际命中文本 + 前后各 200 字符上下文（SensitiveText/SensitiveKeywords/
//     SensitiveMatchRule 字段，GUI 纯文本视图高亮显示），便于人工核实是否误报。

// appErrorStrongSignatures 强特征签名（框架/组件专有错误串，单次命中即判定）
//
// 2026-11-21 关键字口径收紧（用户决策，见下方 WeakSignatures 注释）：
//   - 框架包名一律用**栈帧形态**（"at org.springframework."）——裸包名（org.springframework）
//     会命中"404 页把请求 URL 原样回显"的探测路径（如 /weaver/org.springframework.web.servlet.ResourceServlet）；
//     真实 Java 堆栈则必有 "at ..." 帧 → 栈帧形态只命中真报错；
//   - "fatal error"/"parse error" 加 PHP 前缀（PHP 错误格式 "PHP Fatal error:"），
//     裸词会被普通文章正文/通用文案命中。
var appErrorStrongSignatures = []string{
	// Java 堆栈（栈帧形态，防 URL 回显/普通文本误中）
	"exception in thread", "nullpointerexception", "classnotfoundexception",
	"sqlsyntaxerrorexception", "nestedexception", "outofmemoryerror",
	"at com.", "at org.", "at java.", "at sun.",
	"at org.springframework.", "at com.mysql.", "at org.hibernate.", "at org.apache.struts.",
	// PHP 报错（专有函数/格式）
	// 2027-01-02 收紧为函数调用形态：裸 "mysqli_error" 会被 404 页回显的探测路径
	// （/data/mysqli_error_trace.php）命中（t-37d08cac 实测）；真实报错必带 "("。
	"uncaught exception", "php fatal error", "php parse error",
	"syntax error, unexpected", "php_network_getaddresses", "mysqli_error(", "mysqli_connect(",
	"pdoexception",
	// ThinkPHP / 中文框架报错
	// 2027-01-02 收紧：裸 "thinkphp" 被 404 页回显路径（/thinkphp5-x远程命令执行漏洞分析/）命中；
	// 真实报错页带 "ThinkPHP V5.0.24 { 十年磨一剑… }" 版权行。
	"think\\exception", "thinkphp v", "十年磨一剑", "模板不存在", "系统发生错误",
	// Python
	"traceback (most recent call last)", "django.db.utils", "flask.app",
	// Node.js（模块加载错误）
	"internal/modules", "unhandledpromiserejection",
	// 数据库 / 框架通用
	"jdbc exception", "database exception", "stack trace:", "caused by: java",
}

// appErrorWeakSignatures 弱特征签名（通用词，单独出现不判定，需确认条件，见 appErrorMatch）
//
// 2026-11-21 关键字口径收紧：删除 "internal server error" —— 它就是 Apache/Nginx 默认
// 500 页的自带文案（"500 Internal Server Error" 标题 + 正文），叠加弱特征确认条件
// "状态码 ≥500" 后**必然**命中服务器的默认错误页（实测 t-b740fad7 误报）。真实应用层
// 500 由强特征兜住（Java 栈帧 / PHP 错误标记 / traceback 等），不需要这条泛词。
// 2027-01-02 删除 "java.lang."：404 页回显的探测路径里可含 4 个 "java.lang.String"
// （/smarttimeplus/|…|java.lang.String/…），叠加"同一弱特征≥3次"确认条件必然误报；
// 真实 Java 堆栈由 "at java." 强特征与新增强特征 "caused by: java" 兜住。
var appErrorWeakSignatures = []string{
	"warning:", "notice:", "deprecated:", "typeerror:", "valueerror:", "keyerror:",
	"error report", "stacktrace", "stack overflow",
	"at node:", "python stack",
	"undefined variable", "undefined index", "undefined offset",
}

// appErrorContextLen 命中上下文片段长度（命中位置前后各取的字符数）
const appErrorContextLen = 200

// 2026-11-21 口径变更（用户决策）：默认错误页/URL 回显不再用**运行时守卫**拦截
//（此前实现过 isDefaultServerErrorPage / isReflectedRequestURISignature，已删除）——
// 守卫治标不治本。正确做法是**关键字本身就不选服务器页面自带文本**：
//   - 强特征改为**栈帧形态**（"at org.springframework."）：404 页把请求 URL 原样回显时
//     只会带上裸组件名（org.springframework.web.servlet...），永远不含 "at " 帧前缀，
//     真实 Java 堆栈则必有 "at ..." 帧 → 关键字选对后无需守卫；
//   - 弱特征删除 "internal server error"（它就是 Apache/Nginx 默认 500 页的自带文案，
//     叠加"状态码 ≥500"确认条件后必然误报）——真实应用 500 由堆栈/PHP 标记类特征兜住。


// appErrorScan vuln-000006 应用错误检测（独立扫描入口）
// 注意：该漏洞主要是"全局检测"，checkAppErrorResponse 已在所有请求中检查并上报。
// 此处仅对基础请求做一次探测（sqliRequest 内部会自动触发 checkAppErrorResponse），
// 不通过 onVulnFound 重复上报（避免双份上报）。
func (s *Scanner) appErrorScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	// 建立该域名404基线，供排除"404页被误判为应用错误"
	s.ensureNotFoundBaseline(baseReq)
	// 发送基础请求，checkAppErrorResponse 会自动检查并上报应用错误
	s.sqliRequest(baseReq)
	return s.privReqNum, false
}

// matchAppError 检查响应体中的应用报错特征（2026-09-08 精度优化版）。
// 返回值：sig=命中的签名描述；matched=实际命中的文本（保留原大小写）；context=命中位置前后各
// appErrorContextLen 字符的上下文片段。未达判定阈值时三者均返回空串。
//
// 判定规则：
//  1. 强特征（框架/组件专有错误串）单次命中即判定；
//  2. PHP 错误标记格式（<b>Warning</b> / <b>Fatal error</b> / <b>Parse error</b>）按强特征处理；
//  3. 弱特征（通用词）单独出现不判定，需满足任一确认条件：
//     命中 ≥2 个不同弱特征 / 同一弱特征出现 ≥3 次 / 响应状态码 ≥500；
func matchAppError(body string, statusCode int) (sig string, matched string, context string) {
	lower := strings.ToLower(body)

	// ── PHP 错误标记格式（强特征）：php.ini 默认输出格式 <b>Warning</b>:  xxx in <b>f.php</b> on line <b>12</b>
	for _, marker := range []string{"<b>warning</b>", "<b>fatal error</b>", "<b>parse error</b>", "<b>notice</b>", "<b>deprecated</b>"} {
		if idx := strings.Index(lower, marker); idx >= 0 {
			// PHP 标记要求同行伴随 "on line N" 或文件路径，进一步排除文档/文章里恰好写了该串的情况
			segment := lower[idx:]
			if end := strings.Index(segment, "</b>"); end >= 0 && end < len(segment) {
				segment = segment[end:]
			}
			if strings.Contains(segment, " on line ") || strings.Contains(segment, ".php") {
				return "PHP错误标记(" + marker + ")", body[idx : idx+len(marker)], appErrorContext(body, idx, len(marker))
			}
		}
	}

	// ── 强特征：单次命中即判定
	for _, s := range appErrorStrongSignatures {
		if idx := strings.Index(lower, strings.ToLower(s)); idx >= 0 {
			return s, body[idx : idx+len(s)], appErrorContext(body, idx, len(s))
		}
	}

	// ── 弱特征：统计命中情况，需确认条件
	bestSig, bestMatched, bestIdx, bestCount := "", "", -1, 0
	distinct := 0
	for _, w := range appErrorWeakSignatures {
		count := strings.Count(lower, strings.ToLower(w))
		if count <= 0 {
			continue
		}
		distinct++
		if count > bestCount {
			idx := strings.Index(lower, strings.ToLower(w))
			bestSig, bestMatched, bestIdx, bestCount = w, body[idx:idx+len(w)], idx, count
		}
	}
	if distinct == 0 {
		return "", "", ""
	}
	// 确认条件：≥2 个不同弱特征 / 同一特征出现 ≥3 次 / 服务端错误状态码
	if distinct >= 2 || bestCount >= 3 || statusCode >= 500 {
		return bestSig, bestMatched, appErrorContext(body, bestIdx, len(bestMatched))
	}
	return "", "", ""
}

// appErrorContext 提取命中位置前后各 appErrorContextLen 字符的上下文片段（供 GUI 高亮展示）
func appErrorContext(body string, idx int, matchLen int) string {
	start := idx - appErrorContextLen
	if start < 0 {
		start = 0
	}
	end := idx + matchLen + appErrorContextLen
	if end > len(body) {
		end = len(body)
	}
	return body[start:end]
}

// normalizeVulnURL 漏洞 URL 归一化：去除尾部斜杠，使 https://host/ 与 https://host
// 在去重判定中视为同一目标（2026-09-08，配合 buildVulnHash 的尾斜杠归一化）
func normalizeVulnURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// checkAppErrorResponse 检查单个请求响应的应用错误（全局检测，vuln-000006）
// 命中后通过 reportAppError 上报（自动去重，排除与404基线相似的页面）。
func (s *Scanner) checkAppErrorResponse(req *T.HttpRequest, resp *T.HttpResponse) {
	if !s.opt.EnableAppErrorCheck || s.opt.AppErrorVulnForm == nil || resp == nil {
		return
	}
	// 排除与该域名"不存在的页面"(404) 基线高度相似的响应（避免把404页当应用错误）
	if len(s.notFoundBaseline) > 0 && bodySimilarity(resp.Body, s.notFoundBaseline) >= 0.85 {
		return
	}
	// 任务级页面编码（2026-10-11）：错误特征里含中文（如"系统错误""未找到"）时，
	// 必须先在站点编码下解码成 UTF-8 才能命中。
	// （2026-11-21：默认错误页/URL 回显不再走守卫，改为关键字口径收紧——
	//   强特征用栈帧形态、弱特征删除服务器自带文案，见两个签名表注释。）
	sig, matched, context := matchAppError(s.respBodyText(resp), resp.StatusCode)
	if sig == "" {
		return
	}
	// 去重两级（2026-11-22）：
	//   1) 任务级"域名+签名"包级去重（privilegeDedupMark）——同一任务同一域名同一错误
	//      签名只上报一条，跨 POC/流量包生效。治理"所有请求都返回带堆栈调试页"目标
	//      （craftcms DEBUG 环境单任务 8994 条）的洪流。
	//   2) Scanner 实例内"URL|签名"去重保留——同一 POC 内同一 URL 的重复响应不再进入
	//      下面的域级判定，省一次 map 查询。
	key := normalizeVulnURL(req.URL) + "|" + sig
	if s.reportedAppErrors == nil {
		s.reportedAppErrors = make(map[string]bool)
	}
	if s.reportedAppErrors[key] {
		return
	}
	s.reportedAppErrors[key] = true
	if !privilegeDedupMark(s.opt.TaskIde, s.baseHost, "apperror", sig) {
		return
	}

	// 上报应用错误漏洞（vuln-000006）
	s.reportAppError(req, resp, sig, matched, context)
}

// reportAppError 上报一条"应用程序错误"漏洞（vuln-000006）到控制器
// 使用 AppErrorVulnForm 的元数据 + 本次请求/响应快照构建漏洞详情。
// 同时记录 实际命中文本 + 上下文片段（SensitiveText/SensitiveKeywords/SensitiveMatchRule），
// GUI 漏洞详情"纯文本"视图会高亮显示命中关键字，便于人工核实是否误报。
func (s *Scanner) reportAppError(req *T.HttpRequest, resp *T.HttpResponse, sig string, matched string, context string) {
	vulnForm := s.opt.AppErrorVulnForm
	if vulnForm == nil || s.opt.Flow == nil {
		return
	}

	// 用本次请求/响应构建单一证明快照
	snap := RequestResponseSnapshot{
		RequestMethod:  req.Method,
		RequestURL:     req.URL,
		RequestHeaders: req.Headers,
		RequestBody:    req.PostData,
		Cookie:         req.Cookie,
		Response:       resp,
		ReqAt:          time.Now().UnixMilli(),
	}
	detail := s.buildDetailForSnapshots(vulnForm, s.opt.Flow, []RequestResponseSnapshot{snap})
	if detail == nil {
		return
	}
	// 记录前置漏洞 Ide（当前正在扫描的 POC）：应用错误是在扫描某个 POC 时顺带发现的，
	// 复测时先运行前置 POC 再检测应用错误才能复现
	if s.opt.VulnForm != nil {
		detail.PreVulnIde = s.opt.VulnForm.VulnIde
	}
	// 补充错误详情描述
	detail.IssueDescription = "检测到应用程序错误信息泄露: " + sig + "。\n" + vulnForm.Description

	// 命中内容高亮（复用敏感信息高亮管线）：实际命中文本 + 上下文片段 + 匹配规则
	detail.SensitiveText = context
	detail.SensitiveKeywords = []string{matched}
	detail.SensitiveMatchRule = "应用错误签名匹配: " + sig + "（vuln-000006 全局检测）"

	//2026-09-25：任务级 404 基线误报闸门——响应页与任务基线相似度超阈值 ⇒ 判定误报不上报
	if sim, hasBaseline, suppress := suppressByTaskBaselines(s.opt.TaskIde, s.baseHost, resp.Body); hasBaseline && suppress {
		//漏洞[%s]响应页与任务404基线相似度[%.2f]超过阈值[%.2f],判定误报不上报 URL[%s]
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-03"}, "",
			detail.VulnName, sim, fpBaselineSimilarity, req.URL)
		return
	}

	// 发送到控制器（与 onVulnFound 相同的上报通道）
	err := conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	if err != nil {
		conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.appError-03"}, "",
			req.URL, sig, err)
		return
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.appError-02"}, "",
		req.URL, sig)
}
