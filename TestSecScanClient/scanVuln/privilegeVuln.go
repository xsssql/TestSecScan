package scanVuln

import (
	"encoding/json"
	"math/rand"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 特权漏洞检测引擎（PrivilegeVuln=1，不使用 yaml 模板）
// ============================================================
// 特权漏洞是扫描节点内置的特定漏洞检测，通过漏洞模板ID(VulnIde)分发到对应检测器。
// 本文件为共享基础设施（入口分发 / 404基线 / 请求构造 / 参数提取 / 相似度 / 用户自定义模板 /
// 命中高亮关键字收集）。
// 具体检测器拆分为独立文件：
//   - privilegeVulnSQLi.go      ：SQL 注入共享基础设施（payload 分级 / 报错签名表）
//   - privilegeVulnSQLiError.go ：vuln-000009 SQL注入-报错注入
//   - privilegeVulnSQLiBoolean.go：vuln-000010 SQL注入-布尔盲注
//   - privilegeVulnSQLiUnion.go ：vuln-000011 SQL注入-联合注入
//   - privilegeVulnSQLiTime.go  ：vuln-000012 SQL注入-时间盲注
//   - privilegeVulnXSS.go       ：XSS 共享基础设施（payload 分级 / 反射上下文可执行性判定）
//   - privilegeVulnXSSReflected.go：vuln-000013 XSS跨站脚本-反射型
//   - privilegeVulnXSSStored.go ：vuln-000014 XSS跨站脚本-存储型
//   - privilegeVulnDOMXSS.go    ：vuln-000015 XSS跨站脚本-DOM型
//   - privilegeVulnUnauthorized.go：vuln-000003 未授权访问
//   - privilegeVulnShiro.go      ：vuln-000020 Shiro rememberMe 密钥爆破
//   - privilegeVulnFileRead.go  ：vuln-000017 任意文件读取（payload 来自专项规则文件清单 + AI 临时增删）
//   - privilegeVulnDirBrowse.go ：vuln-000004 目录浏览 / vuln-000016 目录扫描探测
//     （同一套目录字典探测引擎；差别在模版绑定方式：000004 用 AdditionalParams 的 PathTplIde，
//     000016 用专项规则的 PathScanTplId 编号，缺省=内置全量目录扫描模版固定编号）
//
// 检测要点：
//   - 所有网络请求统一使用 T.HttpUrlStruct()（自动支持任务配置的代理/超时/证书忽略/重定向）；
//   - 每次请求都会调用 AutoHookHttpRequest() 自动 Hook 流量包（与 yaml 扫描一致）；
//   - 每次请求的请求/响应都会保存为快照，命中漏洞时全部"证明数据包"保留并上报；
//   - 命中漏洞调用 Scanner.onVulnFound() 把漏洞详情（含完整 HttpCapturedFlow 流量包）发送给控制器；
//   - 检测器确认命中后通过 addPrivHitKeyword/setPrivHit 填充"命中关键字"，
//     随漏洞明细的 SensitiveKeywords/SensitiveMatchRule/SensitiveText 上报，
//     GUI 漏洞详情在请求/响应原文中金黄高亮（与敏感信息检测同款链路）。

// runPrivilegeVulnScan 特权漏洞扫描入口，根据 VulnIde 分发到内置检测器
func (s *Scanner) runPrivilegeVulnScan() (packageNum int64, found bool, err error) {
	// 重置请求计数（作为 Run() 返回的 packageNum = HTTP 请求总数）
	s.privReqNum = 0

	vulnIde := ""
	vulnName := ""
	if s.opt.VulnForm != nil {
		vulnIde = s.opt.VulnForm.VulnIde
		vulnName = s.opt.VulnForm.Name
	}
	targetURL := s.baseURL
	if s.opt.Flow != nil && strings.TrimSpace(s.opt.Flow.URL) != "" {
		targetURL = s.opt.Flow.URL
	}

	// 记录本次特权漏洞扫描开始信息（便于崩溃后从日志分析原因）
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.privilegeVuln-02"}, "",
		vulnIde, vulnName, targetURL, s.opt.ScanSeed)

	switch vulnIde {
	case "vuln-000019":
		// 越权访问检测（2026-10-16 新增）：以**高权限标记包**为驱动，把低权限标记包的认证头换进来
		// 请求一次做相似度对比，再用"清空认证"的第三次请求做误报闸门。见 privilegeVulnAuthz.go。
		packageNum, found = s.authzCompareScan()
	case "vuln-000020":
		// Shiro rememberMe 密钥爆破（2026-11-19 新增）：响应 Cookie 出现 rememberMe=deleteMe
		// 确认 Shiro 特征后，用内嵌字典（1109 条）逐密钥加密合法序列化载荷做判定爆破
		// （CBC/GCM 两模式），命中即服务端 AES 密钥可被攻击者还原会话 Cookie。见 privilegeVulnShiro.go。
		packageNum, found = s.shiroKeyBruteScan()
	case "vuln-000013":
		// XSS 反射型检测（2026-09-10 由原 vuln-000002 综合检测拆分）
		packageNum, found = s.xssReflectedScan()
	case "vuln-000014":
		// XSS 存储型检测（2026-09-10 由原 vuln-000002 综合检测拆分）
		packageNum, found = s.xssStoredScan()
	case "vuln-000015":
		// XSS DOM 型检测（2026-09-10 由原 vuln-000002 综合检测拆分）
		packageNum, found = s.xssDOMScan()
	case "vuln-000009":
		// SQL 注入-报错注入检测（2026-09-09 由原 vuln-000001 综合检测拆分）
		packageNum, found = s.sqliErrorBasedScan()
	case "vuln-000010":
		// SQL 注入-布尔盲注检测（2026-09-09 由原 vuln-000001 综合检测拆分）
		packageNum, found = s.sqliBooleanBlindScan()
	case "vuln-000011":
		// SQL 注入-联合注入检测（2026-09-09 由原 vuln-000001 综合检测拆分）
		packageNum, found = s.sqliUnionBasedScan()
	case "vuln-000012":
		// SQL 注入-时间盲注检测（2026-09-09 由原 vuln-000001 综合检测拆分）
		packageNum, found = s.sqliTimeBlindScan()
	case "vuln-000003":
		// 未授权访问检测
		packageNum, found = s.unauthorizedAccessScan()
	case "vuln-000004":
		// 目录浏览检测（模板标识符来自 RequestConfigs[].AdditionalParams；未配置则不扫，
		// 保持该漏洞改造前的口径——避免突然用全量字典扫生产站点）
		packageNum, found = s.dirScanProbeScan(false)
	case "vuln-000016":
		// 目录扫描探测检测（2026-09-17 新增）：模板按专项漏洞规则 MatchRules[].SpecialRules
		// 的 PathScanTplId 编号绑定（缺省=内置全量目录扫描模版固定编号 conf.DefaultPathScanTplId），
		// 用的是与 vuln-000004 同一套目录字典探测引擎，差别只在模版绑定方式
		packageNum, found = s.dirScanProbeScan(true)
	case "vuln-000017":
		// 任意文件读取检测（2026-09-17 新增）：payload = 模板专项规则里的内置文件清单（用户可增删）
		// + 本次调用临时增删（AI 经 extra_payloads；前缀 "-" 表示临时排除），都不改模板
		packageNum, found = s.fileReadScan()
	case "vuln-000018":
		// 命令执行（RCE）检测（2026-10-14 新增）：逐参数追加"命令分隔符 + 由 shell 拼接的回显标记"，
		// sh/cmd 两族分隔符各试；确认后补打 whoami/id/uname -a/hostname/ver 作旁证
		packageNum, found = s.cmdExecScan()
	// ── 服务未授权访问：**协议级**检测器（2026-10-14，见 serviceUnauth.go）──────────────
	// yaml 引擎只发 HTTP，FTP/Redis/… 这些非 HTTP 服务的"未授权"必须按协议握手验证。
	// 端口默认取服务标准端口，可由模版专项规则 `port` 覆盖。
	case "vuln-svc-001":
		packageNum, found = s.ftpServiceScan()
	case "vuln-svc-002":
		packageNum, found = s.redisServiceScan()
	case "vuln-svc-003":
		packageNum, found = s.memcachedServiceScan()
	case "vuln-svc-004":
		packageNum, found = s.zookeeperServiceScan()
	case "vuln-svc-005":
		packageNum, found = s.vncServiceScan()
	case "vuln-svc-006":
		packageNum, found = s.mongodbServiceScan()
	case "vuln-svc-007":
		packageNum, found = s.cassandraServiceScan()
	case "vuln-svc-008":
		packageNum, found = s.tftpServiceScan()
	case "vuln-000005":
		// S3 存储桶配置检测
		packageNum, found = s.s3BucketScan()
	case "vuln-000006":
		// 应用程序错误检测（全局检测，实际检查在 checkAppErrorResponse 中）
		packageNum, found = s.appErrorScan()
	case "vuln-000007":
		// 敏感信息匹配检测（全局检测，实际检查在 checkSensitiveResponse 中）
		packageNum, found = s.sensitiveScan()
	case "vuln-000008":
		// DNSLog 反连检测（依赖 DnsLogPluginConfig 配置的 Payload 与反连平台）
		packageNum, found = s.dnsLogScan()
	default:
		// 未实现的特权漏洞检测，记录日志并跳过
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.privilegeVuln-01"}, "",
			vulnIde, vulnName)
	}

	if found {
		// 调用漏洞命中回调，把漏洞详情（含全部证明数据包）发送给控制器
		s.onVulnFound()
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.privilegeVuln-03"}, "",
			vulnIde, vulnName, s.privReqNum)
	} else {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.privilegeVuln-04"}, "",
			vulnIde, vulnName, s.privReqNum)
	}
	return packageNum, found, nil
}

// ============================================================
// 用户自定义模板支持（conf.VulnFormYaml.RequestConfigs）
// ============================================================
// 用户可在漏洞模板 VulnFormYaml.RequestConfigs 中定义检测内容：
//   - RequestConfigs[].Url      ：检测 payload（渲染模板后用于注入），如 " And/**/{{randInt:min:max}}={{randInt:min:max}}"
//   - RequestConfigs[].PostData ：检测 payload（渲染模板后用于注入）
//   - RequestConfigs[].Headers  ：额外协议头（渲染模板后附加到检测请求，与内置去重）
//
// 模板语法支持 template_funcs.go 中的全部模板函数（如 {{randInt:min:max}} / {{randStr}} 等），
// 渲染使用 Scanner 自带的 TemplateEngine。

// privilegeTplCtx 构建特权检测的模板上下文（设置常用变量，供渲染用户定义模板）
func (s *Scanner) privilegeTplCtx() *TemplateContext {
	ctx := newTemplateContext()
	ctx.set("BaseURL", s.baseURL)
	ctx.set("Host", s.baseHost)
	ctx.set("Scheme", s.baseScheme)
	// 注入被动流量与请求快照，供 GetBody/GetJson/GetResp* 等函数在渲染用户模板时引用
	ctx.setFlow(s.opt.Flow)
	ctx.setSnapshots(s.lastSnapshots)
	return ctx
}

// renderUserTemplate 渲染单个用户定义的模板（支持 template_funcs.go 语法）
func (s *Scanner) renderUserTemplate(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	rendered, err := s.tplEngine.Render(raw, s.privilegeTplCtx())
	if err != nil {
		conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.privilegeTpl-01"}, "",
			raw, err)
		return ""
	}
	return strings.TrimSpace(rendered)
}

// userDefinedPayloads 提取用户在 VulnForm.RequestConfigs 中定义的检测 payload（渲染模板后）
// 供 SQLi/XSS 等注入类检测使用，自动与内置 payload 去重。
func (s *Scanner) userDefinedPayloads() []string {
	var payloads []string
	if s.opt.VulnForm == nil {
		return payloads
	}
	for _, rc := range s.opt.VulnForm.RequestConfigs {
		// Url 字段作为检测 payload
		if strings.TrimSpace(rc.Url) != "" {
			if rendered := s.renderUserTemplate(rc.Url); rendered != "" {
				payloads = append(payloads, rendered)
			}
		}
		// PostData 字段作为检测 payload
		if strings.TrimSpace(rc.PostData) != "" {
			if rendered := s.renderUserTemplate(rc.PostData); rendered != "" {
				payloads = append(payloads, rendered)
			}
		}
	}
	return dedupeStrings(payloads)
}

// userDefinedHeaders 提取用户在 VulnForm.RequestConfigs[].Headers 中定义的额外协议头（渲染模板后）
// 附加到检测请求，自动与内置协议头去重（同名头以用户定义为准）。
func (s *Scanner) userDefinedHeaders() string {
	if s.opt.VulnForm == nil {
		return ""
	}
	var parts []string
	for _, rc := range s.opt.VulnForm.RequestConfigs {
		if strings.TrimSpace(rc.Headers) == "" {
			continue
		}
		if rendered := s.renderUserTemplate(rc.Headers); rendered != "" {
			parts = append(parts, rendered)
		}
	}
	return strings.Join(parts, "\n")
}

// mergeHeadersDedupe 合并协议头文本并自动去重（用户自定义的同名协议头覆盖内置的）。
// 与 yaml 引擎 / go / wasm 共用 mergeAdditionalHeaders，保证四类入口同一套合并口径。
func mergeHeadersDedupe(existing, extra string) string {
	return mergeAdditionalHeaders(existing, extra)
}

// dedupeStrings 字符串数组去重（保留首次出现顺序，跳过空串）
func dedupeStrings(list []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// appendUniqueStr 向切片追加字符串（跳过空串与已存在项，保留首次出现顺序）
func appendUniqueStr(list []string, vals ...string) []string {
	seen := make(map[string]bool, len(list))
	for _, s := range list {
		seen[s] = true
	}
	for _, v := range vals {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		list = append(list, v)
	}
	return list
}

// ============================================================
// 特权漏洞命中高亮（2026-09-09，与敏感信息检测同款 GUI 高亮链路）
// ============================================================
// 检测器确认命中后填充命中关键字/匹配公式/上下文片段，buildVulnDetail 把它们写入
// 漏洞明细的 SensitiveKeywords / SensitiveMatchRule / SensitiveText 字段（与敏感信息
// 检测 vuln-000007、应用错误 vuln-000006 复用同三个字段），GUI 漏洞详情
// （VulnDetailPanel / PlainTextViewer）在请求/响应原文中对每个关键字金黄高亮。

// addPrivHitKeyword 追加一条命中高亮关键字（去重）
// payload 类关键字（出现在请求报文中）会同时补充 URL 编码形态：query/form 参数在
// 原始请求报文里是编码后的值（如 ' → %27、空格 → +），仅原文关键字会漏标编码后的位置，
// 补充编码形态后同一条 payload 在 编码前(JSON Body) 与 编码后(query/form) 两种形态都能命中。
func (s *Scanner) addPrivHitKeyword(keywords ...string) {
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		s.privHitKeywords = appendUniqueStr(s.privHitKeywords, kw)
		// URL 编码形态（与 query/form 参数值编码口径一致：url.QueryEscape）
		if esc := url.QueryEscape(kw); esc != kw {
			s.privHitKeywords = appendUniqueStr(s.privHitKeywords, esc)
		}
	}
}

// setPrivHitText 设置命中内容上下文片段（包含全部命中关键字的原文，前后各 margin 字符），
// 供 GUI"命中内容高亮"区块展示（复用敏感信息检测的 sensitiveWindow 提取）。
func (s *Scanner) setPrivHitText(text string, keywords []string, margin int) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if s.privHitText == "" {
		s.privHitText = sensitiveWindow(text, keywords, margin)
	}
}

// ============================================================
// 404 基线探测（随机不存在的页面）
// ============================================================

// notFoundBaselineMap 域名 → 404基线响应体（包级缓存，同一域名只探测一次）
var notFoundBaselineMap sync.Map

// ensureNotFoundBaseline 建立（或复用）当前域名"不存在的页面"(404) 基线
// 在 SQLi/XSS/未授权检测前调用：随机访问几个不存在的路径（/abc/随机字符），
// 记录代表性响应作为 404 基线，供相似度对比使用，
// 避免"某些页面会跳转到特定页面（登录/首页/统一404页）"导致的误报。
// 同一域名首次探测并缓存，后续扫描直接复用。
func (s *Scanner) ensureNotFoundBaseline(baseReq *T.HttpRequest) []byte {
	domain := s.baseHost
	// 已缓存则直接复用（同一个域名只探测一次）
	if v, ok := notFoundBaselineMap.Load(domain); ok {
		if body, ok := v.([]byte); ok {
			s.notFoundBaseline = body
			return body
		}
	}

	// 随机访问 3 个不存在的路径
	var candidates [][]byte
	probePaths := []string{
		"/" + sqliRandStr(8) + "/" + sqliRandStr(6) + "/",
		"/nonexistent-" + sqliRandInt() + ".php",
		"/" + sqliRandStr(10) + ".do",
	}
	for _, path := range probePaths {
		if s.isClosed.Load() {
			break
		}
		req := s.buildPathRequest(baseReq, path)
		resp, elapsed := s.probeRequest(req)
		if resp != nil {
			candidates = append(candidates, resp.Body)
			conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.notFound-01"}, "",
				domain, path, resp.StatusCode, len(resp.Body), elapsed.Milliseconds())
		} else {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.notFound-02"}, "",
				domain, path)
		}
	}

	// 取第一个候选作为基线（探测均失败则留空，后续相似度对比退化为普通对比）
	var baseline []byte
	if len(candidates) > 0 {
		baseline = candidates[0]
	}
	s.notFoundBaseline = baseline
	notFoundBaselineMap.Store(domain, baseline)
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.notFound-03"}, "",
		domain, len(candidates), len(baseline))
	return baseline
}

// probeRequest 执行探测类请求（不保存漏洞证明快照，仅用于建立基线/对比）
func (s *Scanner) probeRequest(req *T.HttpRequest) (*T.HttpResponse, time.Duration) {
	if s.isClosed.Load() {
		return nil, 0
	}
	// 全局扫描过滤规则门禁（2026-09-21）：404 基线探测同样是"对目标真实发包"，
	// 命中即不发送（返回 nil 由调用方按"基线建立失败"处理）
	if !gateAllowRequest(s.opt.TaskIde, s.opt.UUID, s.vulnRefOf(), req) {
		return nil, 0
	}
	// 自适应并发：暂停/挂起期间不发包
	if !taskHealthWait(s.opt.TaskIde, s.ctx) {
		return nil, 0
	}
	start := time.Now()
	reqErr, r := T.HttpUrlStruct(req)
	elapsed := time.Since(start)
	statusCode := 0
	if r != nil {
		statusCode = r.StatusCode
	}
	taskHealthObserve(s.opt.TaskIde, req.URL, reqErr, statusCode, elapsed)
	AutoHookHttpRequest(req, r, *s.opt.VulnForm, s.opt.HookRules, s.opt.TaskIde)
	s.privReqNum++
	if reqErr != nil || r == nil {
		return nil, elapsed
	}
	return r, elapsed
}

// buildPathRequest 基于基础请求构造访问指定路径的 GET 请求
func (s *Scanner) buildPathRequest(baseReq *T.HttpRequest, path string) *T.HttpRequest {
	newReq := new(T.HttpRequest)
	*newReq = *baseReq
	if u, err := url.Parse(baseReq.URL); err == nil {
		u.Path = path
		u.RawQuery = ""
		newReq.URL = u.String()
	}
	newReq.Method = "GET"
	newReq.PostData = nil
	return newReq
}

// sqliRandStr 生成指定长度的随机字母数字字符串
func sqliRandStr(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b)
}

// isNotFoundBody 判断响应体是否为该域名的"不存在的页面"(404) 基线
func (s *Scanner) isNotFoundBody(body []byte) bool {
	if len(s.notFoundBaseline) == 0 {
		return false
	}
	return bodySimilarity(body, s.notFoundBaseline) >= 0.85
}

// ============================================================
// 注入参数点（SQLi 与 XSS 共用）
// ============================================================

// sqliTarget 一个待测试的注入参数点（SQLi 与 XSS 共用）
// ParamPath 说明：
//   - query / form:  [参数名]
//   - json:          [顶层字段, 子字段...]（嵌套 JSON 字段路径）
//   - formjson:      [表单参数名, JSON字段...]（表单参数值内嵌 JSON 的嵌套字段路径）
type sqliTarget struct {
	ParamType  string   // query / form / json / formjson
	ParamPath  []string // 注入参数路径
	ParamValue string   // 注入目标当前值（用于拼接追加型 payload）
}

// ============================================================
// 请求构造
// ============================================================

// buildBaseRequest 根据被动流量构造基础 HTTP 请求（带代理/超时/证书等任务配置）
// 处理"被动流量可能只有域名"的情况：URL 为空时退化为根路径请求。
// 同时应用用户在 VulnForm.RequestConfigs[].Headers 中定义的额外协议头（自动去重）。
func (s *Scanner) buildBaseRequest() *T.HttpRequest {
	flow := s.opt.Flow
	if flow == nil {
		conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.buildBaseRequest-01"}, "",
			s.opt.TaskIde)
		return nil
	}
	return s.buildRequestFromFlow(flow)
}

// buildRequestFromFlow 按**指定的**被动流量包构造请求（2026-10-16 从 buildBaseRequest 抽出）。
//
// 为什么需要"指定包"而不是只看 s.opt.Flow：越权检测（privilegeVulnAuthz.go）要把**任务里另一个**
// 数据包（低权限标记包）的认证头拼进高权限包的请求里，两边必须走完全相同的 URL/方法/Body/
// 代理/超时/证书构造路径——否则"响应差异"里会混进构造口径的差异，相似度判定就不可信。
func (s *Scanner) buildRequestFromFlow(flow *conf.HttpCapturedFlow) *T.HttpRequest {
	if flow == nil {
		return nil
	}

	// 目标 URL：被动流量结构里 URL 字段存的是路径（/view.php?file=11），主机在 Domain 字段
	// （http://host:port）——拼接为完整 URL 逐包检测。
	// 2026-09-09 修复：此前直接把路径当请求目标（相对地址），所有数据包都退化成只请求
	// baseURL（域名根路径），导致特权漏洞检测看起来"只检测域名"且全部未命中。
	reqURL := strings.TrimSpace(flow.URL)
	if reqURL == "" || reqURL == "/" {
		reqURL = s.baseURL
	} else if strings.HasPrefix(reqURL, "/") && flow.Domain != "" {
		reqURL = strings.TrimRight(flow.Domain, "/") + reqURL
	}
	// 防"域名+域名"拼接事故（个别脏数据的 URL 字段可能已是完整地址）：
	// 完整地址必须恰好包含一个 "://"，否则回退 baseURL
	if strings.Count(reqURL, "://") != 1 {
		reqURL = s.baseURL
	}
	method := flow.Method
	if method == "" {
		method = "GET"
	}

	// 协议头基准 = 被动流量原始协议头；模板里的「附加协议头」只覆盖同名头。
	// Cookie 必须在合并**之后**单独提取：模板显式设置了 Cookie 时以模板为准，
	// 否则保留被动流量里的会话 Cookie（认证态是这类扫描能打到登录后接口的关键）。
	headersText := strings.TrimSpace(T.ToStr(flow.RequestHeadersRaw))
	if extra := s.userDefinedHeaders(); extra != "" {
		headersText = mergeAdditionalHeaders(headersText, extra)
	}
	headerMap := parseRawHeaders(headersText)
	cookie := extractCookieFromHeaders(&headerMap)
	headersText = headersMapToText(headerMap)

	// 使用统一的请求构造函数（自动带代理/超时/重定向/证书忽略等配置）
	req := T.ToHttpRequest(reqURL, method, flow.RequestBody, cookie, headersText,
		s.opt.AllowRedirects, s.opt.Proxy, s.opt.Timeout, s.opt.MaxResponseSize, s.opt.IgnoreCertErrors)
	return req
}

// extractCookieFromFlow 从被动流量协议头文本中提取 Cookie 值
func extractCookieFromFlow(flow *conf.HttpCapturedFlow) string {
	raw := T.ToStr(flow.RequestHeadersRaw)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			key := strings.TrimSpace(line[:idx])
			if strings.EqualFold(key, "Cookie") {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	return ""
}

// removeHeaderLine 从多行协议头文本中移除指定名称的头部行
func removeHeaderLine(headersText, name string) string {
	lines := strings.Split(headersText, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			key := strings.TrimSpace(line[:idx])
			if strings.EqualFold(key, name) {
				continue
			}
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// ============================================================
// 参数点提取
// ============================================================

// jsonStringField JSON 中的一个字符串字段（路径 + 当前值）
type jsonStringField struct {
	Path  []string // JSON 路径（含数组索引字符串）
	Value string   // 当前字符串值
}

// buildSqliTargets 从被动流量中提取所有可注入参数点（SQLi/XSS 共用）
// 覆盖：URL Query 参数、POST 表单参数、JSON 嵌套字符串字段、表单参数内嵌 JSON 字段
func (s *Scanner) buildSqliTargets(baseReq *T.HttpRequest) []*sqliTarget {
	var targets []*sqliTarget

	// 1. URL Query 参数
	if u, err := url.Parse(baseReq.URL); err == nil && u.RawQuery != "" {
		q := u.Query()
		for name := range q {
			targets = append(targets, &sqliTarget{ParamType: "query", ParamPath: []string{name}, ParamValue: q.Get(name)})
		}
	}

	// 2. POST Body 参数（表单 / JSON / 表单内嵌JSON）
	if (baseReq.Method == "POST" || baseReq.Method == "PUT" || baseReq.Method == "PATCH") && len(baseReq.PostData) > 0 {
		lowerHeaders := strings.ToLower(baseReq.Headers)
		bodyStr := string(baseReq.PostData)

		if strings.Contains(lowerHeaders, "content-type: application/json") {
			// 2.1 JSON Body：提取所有嵌套字符串字段
			var data interface{}
			if json.Unmarshal(baseReq.PostData, &data) == nil {
				for _, f := range collectJSONStringFields(data, nil) {
					targets = append(targets, &sqliTarget{ParamType: "json", ParamPath: f.Path, ParamValue: f.Value})
				}
			}
		} else {
			// 2.2 表单参数（application/x-www-form-urlencoded 或形似表单的 Body）
			isForm := strings.Contains(lowerHeaders, "content-type: application/x-www-form-urlencoded")
			if !isForm && strings.Contains(bodyStr, "=") && !strings.Contains(bodyStr, " ") {
				isForm = true // 兜底：Body 形似 key=value&key=value
			}
			if isForm {
				if values, err := url.ParseQuery(bodyStr); err == nil {
					for name := range values {
						val := values.Get(name)
						// 2.2.1 普通表单参数
						targets = append(targets, &sqliTarget{ParamType: "form", ParamPath: []string{name}, ParamValue: val})
						// 2.2.2 表单参数值内嵌 JSON：支持嵌套字段注入
						trimmed := strings.TrimSpace(val)
						if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
							var jsonData interface{}
							if json.Unmarshal([]byte(trimmed), &jsonData) == nil {
								for _, f := range collectJSONStringFields(jsonData, nil) {
									path := append([]string{name}, f.Path...)
									targets = append(targets, &sqliTarget{ParamType: "formjson", ParamPath: path, ParamValue: f.Value})
								}
							}
						}
					}
				}
			}
		}
	}

	return targets
}

// collectJSONStringFields 递归提取 JSON 中所有字符串字段的路径与值（支持任意嵌套 + 数组索引）
func collectJSONStringFields(v interface{}, prefix []string) []jsonStringField {
	var fields []jsonStringField
	switch val := v.(type) {
	case map[string]interface{}:
		for k, child := range val {
			cur := append(append([]string{}, prefix...), k)
			if s, ok := child.(string); ok {
				fields = append(fields, jsonStringField{Path: cur, Value: s})
			}
			fields = append(fields, collectJSONStringFields(child, cur)...)
		}
	case []interface{}:
		for idx, child := range val {
			cur := append(append([]string{}, prefix...), strconv.Itoa(idx))
			fields = append(fields, collectJSONStringFields(child, cur)...)
		}
	}
	return fields
}

// ============================================================
// 注入请求构造
// ============================================================

// buildInjectedReq 根据注入目标生成替换了目标参数值的请求（浅拷贝，仅修改目标参数）
func (s *Scanner) buildInjectedReq(baseReq *T.HttpRequest, t *sqliTarget, newValue string) *T.HttpRequest {
	newReq := new(T.HttpRequest)
	*newReq = *baseReq // 浅拷贝：URL/Headers/Cookie 等字符串共享，仅替换目标参数
	switch t.ParamType {
	case "query":
		newReq.URL = replaceQueryParam(baseReq.URL, t.ParamPath[0], newValue)
	case "form":
		newReq.PostData = replaceFormParam(baseReq.PostData, t.ParamPath[0], newValue)
	case "json":
		newReq.PostData = replaceJSONPath(baseReq.PostData, t.ParamPath, newValue)
	case "formjson":
		// 表单参数值内嵌 JSON：先取出参数值(JSON)，设置嵌套字段，再替换表单参数
		values, err := url.ParseQuery(string(baseReq.PostData))
		if err != nil {
			return baseReq
		}
		jsonVal := values.Get(t.ParamPath[0])
		newJSON := replaceJSONPath([]byte(jsonVal), t.ParamPath[1:], newValue)
		newReq.PostData = replaceFormParam(baseReq.PostData, t.ParamPath[0], string(newJSON))
	}
	return newReq
}

// replaceQueryParam 替换 URL 查询参数的值
func replaceQueryParam(rawURL, name, value string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	q.Set(name, value)
	u.RawQuery = q.Encode()
	return u.String()
}

// replaceFormParam 替换表单 Body 中指定参数的值
func replaceFormParam(body []byte, name, value string) []byte {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return body
	}
	values.Set(name, value)
	return []byte(values.Encode())
}

// replaceJSONPath 替换 JSON Body 中指定嵌套路径的值（支持数组索引）
func replaceJSONPath(body []byte, path []string, value string) []byte {
	var data interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		return body
	}
	if !setJSONPath(&data, path, value) {
		return body
	}
	b, err := json.Marshal(data)
	if err != nil {
		return body
	}
	return b
}

// setJSONPath 在 JSON 数据中按路径设置字符串值（路径中的数组索引为十进制字符串）
func setJSONPath(data *interface{}, path []string, value string) bool {
	if len(path) == 0 {
		return false
	}
	cur := data
	for i, key := range path {
		m, ok := (*cur).(map[string]interface{})
		if !ok {
			// 尝试数组索引
			if idx, err := strconv.Atoi(key); err == nil {
				arr, ok := (*cur).([]interface{})
				if !ok || idx < 0 || idx >= len(arr) {
					return false
				}
				if i == len(path)-1 {
					arr[idx] = value
					return true
				}
				child := arr[idx]
				cur = &child
				continue
			}
			return false
		}
		if i == len(path)-1 {
			m[key] = value
			return true
		}
		child, ok := m[key]
		if !ok {
			return false
		}
		cur = &child
	}
	return false
}

// sqliRequest 执行一次检测请求（SQLi/XSS/未授权共用）
// 职责：
//  1. 使用 T.HttpUrlStruct() 发送请求（自动带代理/超时等配置）；
//  2. 自动 Hook 请求流量包（AutoHookHttpRequest，与 yaml 扫描一致）；
//  3. 保存请求/响应快照（全部证明数据包都会被保留）；
//  4. 累计请求计数。
func (s *Scanner) sqliRequest(req *T.HttpRequest) (*T.HttpResponse, time.Duration) {
	if s.isClosed.Load() {
		return nil, 0
	}

	// 全局扫描过滤规则门禁（2026-09-21）：命中即【不发送】该请求，返回 nil 响应。
	// 这里是特权漏洞引擎 27 处调用的唯一汇聚点（SQLi/XSS/未授权/目录浏览/文件读取/
	// DNSLog/S3/敏感信息…），全部调用方都已按 nil 响应安全处理（continue / 告警返回），
	// 因此返回 nil 不改变既有控制流。
	if !gateAllowRequest(s.opt.TaskIde, s.opt.UUID, s.vulnRefOf(), req) {
		return nil, 0
	}
	// 自适应并发：暂停/挂起期间不发包
	if !taskHealthWait(s.opt.TaskIde, s.ctx) {
		return nil, 0
	}

	start := time.Now()
	reqErr, r := T.HttpUrlStruct(req)
	elapsed := time.Since(start)
	statusCode := 0
	if r != nil {
		statusCode = r.StatusCode
	}
	taskHealthObserve(s.opt.TaskIde, req.URL, reqErr, statusCode, elapsed)

	// 自动 Hook 请求的流量包（与 yaml 扫描一致）
	AutoHookHttpRequest(req, r, *s.opt.VulnForm, s.opt.HookRules, s.opt.TaskIde)

	// 全局应用错误检测（vuln-000006）与 敏感信息检测（vuln-000007）：
	// 任意请求的响应都检查关键报错信息与敏感信息泄露（若任务启用了对应检测）
	if r != nil {
		s.checkAppErrorResponse(req, r)
		s.checkSensitiveResponse(req, r)
	}

	// 保存证明数据包快照（无论命中与否都保留，命中后全部作为证据上报）
	s.lastSnapshots = append(s.lastSnapshots, RequestResponseSnapshot{
		RequestMethod:  req.Method,
		RequestURL:     req.URL,
		RequestHeaders: req.Headers,
		RequestBody:    req.PostData,
		Cookie:         req.Cookie,
		Response:       r,
		ReqAt:          start.UnixMilli(),
		ElapsedMs:      elapsed.Milliseconds(), // 请求耗时（时间盲注检测的判定依据，GUI 数据包信息栏展示）
	})
	s.privReqNum++

	if reqErr != nil || r == nil {
		return nil, elapsed
	}
	return r, elapsed
}

// ============================================================
// 相似度识别算法
// ============================================================

// bodySimilarity 计算两个响应体的相似度（0~1，1=完全相同）
// 使用"长度比率 + 字符 n-gram Jaccard 相似度"，对动态内容（时间戳/session/随机串）鲁棒，
// 是布尔盲注/未授权访问检测的核心依据。
func bodySimilarity(a, b []byte) float64 {
	la, lb := len(a), len(b)
	if la == 0 || lb == 0 {
		if la == lb {
			return 1.0
		}
		return 0.0
	}
	// 长度差异过大 → 相似度低
	ratio := float64(sqlMin(la, lb)) / float64(sqlMax(la, lb))
	if ratio < 0.6 {
		return ratio * 0.5
	}
	// 长度接近 → 用 n-gram 集合 Jaccard 相似度
	return ngramSimilarity(a, b)
}

// ngramSimilarity 基于 4-gram 集合的 Jaccard 相似度（0~1）
func ngramSimilarity(a, b []byte) float64 {
	ga := ngramSet(a)
	gb := ngramSet(b)
	inter, union := 0, 0
	for g := range ga {
		union++
		if gb[g] {
			inter++
		}
	}
	for g := range gb {
		if !ga[g] {
			union++
		}
	}
	if union == 0 {
		return 1.0
	}
	return float64(inter) / float64(union)
}

// ngramSet 提取字节序列的 4-gram 集合
func ngramSet(data []byte) map[string]bool {
	set := make(map[string]bool)
	if len(data) < 4 {
		set[string(data)] = true
		return set
	}
	for i := 0; i+4 <= len(data); i++ {
		set[string(data[i:i+4])] = true
	}
	return set
}

// ============================================================
// 工具函数
// ============================================================

// sqliRandInt 生成随机数字符串（用于布尔盲注随机数条件 / 唯一标记，避免静态模式）
func sqliRandInt() string {
	return strconv.Itoa(rand.Intn(90000000) + 10000000) // 8 位随机数
}

// sqlMin 取较小值
func sqlMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// sqlMax 取较大值
func sqlMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}
