package scanVuln

import (
	"bytes"
	"math/rand"
	"net"
	"net/url"
	"strings"
	"sync"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// 任务级 404 基线采样与误报闸门（2026-09-25 新增）
// ============================================================================
//
// 用户口径：
//   1. 任务启动（StartScanPoc）时抽取任务内的每个域名：
//      · 域名级：随机抽一条被动流量取其协议头，对"域名 + 随机字母数字串"地址访问 2 次——
//        一次带 Cookie/Token/Basic 认证等原始协议头，一次去除认证头；
//      · 数据包级：每个域名随机抽 3 个被动流量包，按其 URL 末层结构生成 3 个随机 URL
//        （同目录无后缀 / 同目录带后缀 / 上级目录带后缀，扩展名跟随原 URL），
//        使用原包 Method/协议头/POST Body 各带认证 + 去认证访问一遍；
//      · 全部响应记录到该任务（ScanTaskInfo.Baselines），作为误报比对基线。
//   2. 所有漏洞上报路径（yaml/特权/Go/WASM/S3/应用错误/敏感信息/DNSLog）上报前，
//      先将漏洞响应页与**同域名**基线比对：响应体与某个基线样本逐字节完全相同才判定为误报
//      （2026-12-14 由"相似度 >= fpBaselineSimilarity"收紧，原因见 suppressByTaskBaselines 头注释）。
//   3. 任务完成时基线随 TaskScanCompleted 上报控制器，供控制器全局误报兜底标记。
//
// 与旧版（privilegeVuln.go ensureNotFoundBaseline 惰性单基线）的关系：
//   任务级基线是首选判定依据；旧惰性基线仅在任务基线缺失时（采样失败/历史任务续扫）兜底。

// fpProbeMaxResponseSize 基线探测请求的响应体读取上限（基线页面无需完整大响应）
const fpProbeMaxResponseSize int64 = 2 * 1024 * 1024

// CollectTaskNotFoundBaselines 任务启动时按域名主动采样 404 基线（2026-09-25）
// 在 StartScanPoc 中 ForTaskStart 之前调用：先建基线，再分发扫描，
// 保证后续任何 POC 命中都能立即与基线比对。
func CollectTaskNotFoundBaselines(newTaskWebConf conf.NewWebScanTaskConfig) {
	// 1. 取全部去重后的被动流量包，按域名分组（与 ForTaskStart 同一取包口径）
	allHttpPack := common.CopyHttpCapPack(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde, true)
	domainPacks := make(map[string][]conf.HttpCapturedFlow)
	for _, pack := range allHttpPack {
		if strings.TrimSpace(pack.Domain) == "" {
			continue // 无域名的包无法构造基线探测
		}
		domainPacks[pack.Domain] = append(domainPacks[pack.Domain], pack)
	}
	allHttpPack = make([]conf.HttpCapturedFlow, 0) // 释放临时内存
	if len(domainPacks) == 0 {
		return
	}

	//任务[%s]开始采样404基线,待采样域名[%d]个
	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.NotFoundBase-01"}, "",
		newTaskWebConf.TaskName, len(domainPacks))

	store := &conf.NotFoundBaselineStore{Samples: make([]conf.NotFoundBaselineSample, 0)}
	var mu sync.Mutex
	var wg sync.WaitGroup
	// 域名间小并发采样：既不拖慢启动太多，也不对目标站点形成请求风暴
	sem := make(chan struct{}, 4)
	for domain, packs := range domainPacks {
		wg.Add(1)
		go func(domain string, packs []conf.HttpCapturedFlow) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			samples := sampleDomainBaseline(newTaskWebConf, domain, packs)
			mu.Lock()
			store.Samples = append(store.Samples, samples...)
			mu.Unlock()
		}(domain, packs)
	}
	wg.Wait()

	// 2. 记录到任务（运行时内存，供闸门与任务完成上报使用）
	conf.LTask.Lock()
	if taskInfo, ok := conf.GConf.TaskRun[newTaskWebConf.TaskIde]; ok {
		taskInfo.Baselines = store
		conf.GConf.TaskRun[newTaskWebConf.TaskIde] = taskInfo
	}
	conf.LTask.Unlock()

	//任务[%s]404基线采样完成,共[%d]条样本
	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.NotFoundBase-02"}, "",
		newTaskWebConf.TaskName, len(store.Samples))
}

// sampleDomainBaseline 对单个域名执行基线采样，返回该域名的样本列表
func sampleDomainBaseline(newTaskWebConf conf.NewWebScanTaskConfig, domain string, packs []conf.HttpCapturedFlow) []conf.NotFoundBaselineSample {
	uuid := newTaskWebConf.SourceUUID
	samples := make([]conf.NotFoundBaselineSample, 0, 20)
	domainRoot := strings.TrimRight(domain, "/")

	// ─── 域名级：随机抽一条被动流量取协议头，"域名+随机串"访问 2 次（带认证 / 去认证）───
	tpl := packs[rand.Intn(len(packs))]
	cookie := extractCookieFromFlow(&tpl)
	headersWithAuth := strings.TrimSpace(T.ToStr(tpl.RequestHeadersRaw))
	if cookie != "" {
		headersWithAuth = removeHeaderLine(headersWithAuth, "Cookie") // Cookie 单独传递（与 buildBaseRequest 同口径）
	}
	headersNoAuth := stripAuthHeaders(headersWithAuth)

	type domainProbe struct {
		url     string
		cookie  string
		headers string
	}
	probes := []domainProbe{
		{domainRoot + "/" + sqliRandStr(10), cookie, headersWithAuth}, // 带 Cookie/Token 等认证头
		{domainRoot + "/" + sqliRandStr(10), "", headersNoAuth},       // 去除认证头
	}
	for i, probe := range probes {
		req := buildBaselineProbeRequest(probe.url, "GET", nil, probe.cookie, probe.headers, newTaskWebConf)
		resp, ok := baselineProbeRequest(newTaskWebConf.TaskIde, uuid, req)
		if !ok {
			//404基线域名级探测失败,域名[%s] URL[%s]
			conf.TaskDebug(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: uuid, LangKey: "scan.NotFoundBase-03"}, "", domain, probe.url)
			continue
		}
		recordBaselineSample(&samples, domain, probe.url, "GET", conf.NotFoundBaselineKindDomain, i == 0, resp)
	}

	// ─── 数据包级：随机抽 3 个包，按 URL 末层结构生成随机 URL，用原包 Method/协议头/Body 访问 ───
	idxs := rand.Perm(len(packs))
	pickNum := 3
	if len(packs) < pickNum {
		pickNum = len(packs)
	}
	for i := 0; i < pickNum; i++ {
		pack := packs[idxs[i]]
		method := pack.Method
		if method == "" {
			method = "GET"
		}
		packCookie := extractCookieFromFlow(&pack)
		packHeaders := strings.TrimSpace(T.ToStr(pack.RequestHeadersRaw))
		if packCookie != "" {
			packHeaders = removeHeaderLine(packHeaders, "Cookie")
		}

		for _, randPath := range buildRandomProbeURLs(pack.URL) {
			targetURL := domainRoot + randPath
			// 带认证：原包协议头 + Cookie + 原 Method + 原 POST Body
			req := buildBaselineProbeRequest(targetURL, method, pack.RequestBody, packCookie, packHeaders, newTaskWebConf)
			resp, ok := baselineProbeRequest(newTaskWebConf.TaskIde, uuid, req)
			recordBaselineSample(&samples, domain, targetURL, method, conf.NotFoundBaselineKindPacket, true, resp)
			// 去认证：去除 Cookie/Token/认证类头部
			reqNoAuth := buildBaselineProbeRequest(targetURL, method, pack.RequestBody, "", stripAuthHeaders(packHeaders), newTaskWebConf)
			respNoAuth, okNoAuth := baselineProbeRequest(newTaskWebConf.TaskIde, uuid, reqNoAuth)
			recordBaselineSample(&samples, domain, targetURL, method, conf.NotFoundBaselineKindPacket, false, respNoAuth)
			if !ok && !okNoAuth {
				//404基线数据包级探测失败,域名[%s] URL[%s]
				conf.TaskDebug(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: uuid, LangKey: "scan.NotFoundBase-04"}, "", domain, targetURL)
			}
		}
	}
	return samples
}

// buildRandomProbeURLs 按原 URL 末层结构生成 3 个随机探测 URL（2026-09-25）
// 例：原 URL 路径 /11/22/index.php（带 .php）生成：
//
//	/11/22/<随机字母数字>、/11/22/<随机字母数字>.php、/11/<随机字母数字>.php
//
// 扩展名跟随原 URL（.php→.php、.aspx→.aspx、.jsp→.jsp），原 URL 无扩展名则生成的
// 随机 URL 全部不带扩展名（不引入原站点没有的技术栈后缀）；query 一律丢弃。
// 输入为 HttpCapturedFlow.URL（路径，可能带 query），返回纯路径列表。
func buildRandomProbeURLs(flowURL string) []string {
	u, err := url.Parse(strings.TrimSpace(flowURL))
	if err != nil || u.Path == "" || u.Path == "/" {
		// 解析失败 / 根路径：退化为单层随机路径
		return []string{"/" + sqliRandStr(10)}
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	last := parts[len(parts)-1]

	// 末段扩展名：仅当末段形如 xxx.php（含点且点不在首位）时提取，末段视为文件名、目录取前缀
	ext := ""
	dirParts := parts
	if idx := strings.LastIndexByte(last, '.'); idx > 0 {
		ext = strings.ToLower(last[idx+1:])
		dirParts = parts[:len(parts)-1]
	}

	dir := "/" + strings.Join(dirParts, "/") // 当前目录（如 /11/22；无目录层时为 "/"）
	parent := ""
	switch len(dirParts) {
	case 0:
		parent = ""
	case 1:
		parent = "/" // 只有一层目录时上级就是根
	default:
		parent = "/" + strings.Join(dirParts[:len(dirParts)-1], "/")
	}

	joinPath := func(dirPart, name string) string {
		return strings.TrimRight(dirPart, "/") + "/" + name
	}
	rand1, rand2, rand3 := sqliRandStr(10), sqliRandStr(10), sqliRandStr(10)

	variants := []string{joinPath(dir, rand1)} // 变体1：同目录无后缀
	if ext != "" {
		variants = append(variants, joinPath(dir, rand2)+"."+ext) // 变体2：同目录带后缀
		if parent != "" {
			variants = append(variants, joinPath(parent, rand3)+"."+ext) // 变体3：上级目录带后缀
		} else {
			variants = append(variants, "/"+rand3+"."+ext)
		}
	} else {
		// 无扩展名：第 2/3 个变体放上级目录与根目录，保持 3 个不同位置
		if parent != "" {
			variants = append(variants, joinPath(parent, rand2))
		}
		variants = append(variants, "/"+rand3)
	}
	return variants
}

// stripAuthHeaders 去除协议头文本中的认证类头部（2026-09-25）
// 覆盖：Cookie、Authorization（Basic/Bearer 等）、名称含 token/auth/apikey/api-key/session 的自定义头（不区分大小写）
//
// 2026-10-16：判定谓词收敛到 `isAuthCredentialHeader`（privilegeVulnAuthz.go）——越权检测要用
// **同一份口径**做两件事：把高权限请求的认证头整组清空/替换（stripAuthHeaders）与从低权限包
// 里把认证头整组提取出来。两张皮会让"基线要去认证、越权认为不用去"这种分叉出现。
func stripAuthHeaders(headersText string) string {
	lines := strings.Split(headersText, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			if isAuthCredentialHeader(line[:idx]) {
				continue
			}
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// buildBaselineProbeRequest 构造基线探测请求（代理/超时/证书配置与任务扫描一致）
func buildBaselineProbeRequest(reqURL, method string, body []byte, cookie, headersText string, newTaskWebConf conf.NewWebScanTaskConfig) *T.HttpRequest {
	if method == "" {
		method = "GET"
	}
	return T.ToHttpRequest(reqURL, method, body, cookie, headersText,
		true, newTaskWebConf.SecTestProxyAddress, newTaskWebConf.Timeout, fpProbeMaxResponseSize, true)
}

// baselineProbeRequest 发送一次基线探测请求（走全局扫描过滤门禁，不保存漏洞证明快照）
func baselineProbeRequest(taskIde, uuid string, req *T.HttpRequest) (*T.HttpResponse, bool) {
	if req == nil {
		return nil, false
	}
	// 全局扫描过滤规则门禁：基线探测同样是"对目标真实发包"，命中即不发送
	if !gateAllowRequest(taskIde, uuid, "", req) { // 404 基线探测：无漏洞上下文
		return nil, false
	}
	reqErr, r := T.HttpUrlStruct(req)
	if reqErr != nil || r == nil {
		return nil, false
	}
	return r, true
}

// recordBaselineSample 记录一条基线样本（响应为空时忽略）
func recordBaselineSample(samples *[]conf.NotFoundBaselineSample, domain, reqURL, method, kind string, withAuth bool, resp *T.HttpResponse) {
	if resp == nil {
		return
	}
	*samples = append(*samples, conf.NotFoundBaselineSample{
		Domain:     domain,
		URL:        reqURL,
		Method:     method,
		Kind:       kind,
		WithAuth:   withAuth,
		StatusCode: resp.StatusCode,
		Body:       truncateBaselineBody(resp.Body),
	})
}

// truncateBaselineBody 截断响应体至 NotFoundBaselineBodyCap（相似度比对足够，防内存/传输膨胀）
func truncateBaselineBody(body []byte) []byte {
	if len(body) > conf.NotFoundBaselineBodyCap {
		return body[:conf.NotFoundBaselineBodyCap]
	}
	return body
}

// suppressByTaskBaselines 任务级 404 基线误报闸门（2026-09-25；2026-12-14 改为"同域 + 响应体完全相等"）
//
// 判定口径（2026-12-14 用户决策，全局对全部 POC 生效）：
// **只有**"与基线样本同域名"且"响应体与某个基线样本逐字节完全相同"时才判定为误报。
//
// 为什么不再用相似度阈值（≥0.80）：S3 公开桶这类"同一框架生成的同类页面"天然高度相似 ——
// 两个桶的列表页 XML 只差一个桶名，bodySimilarity 达 0.95，于是 POC 明明命中（匹配规则成立、
// 判定留痕 Hit=true）却被整条丢弃、不入库。同类场景还有统一模板的登录页、带固定头的 JSON 接口。
// 软 404 的真误报必然是"同一个页面"（站点对任意路径回同一页），逐字节相等足以覆盖；
// 正常页面之间必然存在差异（桶名/数据/时间戳），不应被当作误报吞掉。
//
// 同域限定：跨域名兜底（用别的站点的 404 页判本域名）会错杀，收紧后一并去掉 ——
// 该域名没有基线样本时视为"无基线"，由调用方回退旧惰性基线逻辑。
//
// 返回值：
//   - similarity 命中的最大相似度（仅作日志/留痕参考，不参与判定）
//   - hasBaseline 该域名是否有可用基线（内部去重后的基线仍全为空体时视为无基线）
//   - suppress true=判定误报，应抑制上报
func suppressByTaskBaselines(taskIde, host string, body []byte) (similarity float64, hasBaseline bool, suppress bool) {
	_, hasBaseline, suppress = classifyByTaskBaselines(taskIde, host, "", body)
	return 0, hasBaseline, suppress
}

// classifyByTaskBaselines 带"同源保护"的任务基线判定（2026-12-14）。
//
// 判定三态：
//   - 某条同域样本与 body **逐字节相同**，且该样本与本漏洞自身 URL 同源
//     （rawURL 为空时按同主机处理）→ suppress=true；
//   - 有同域样本、且其中存在与漏洞同源的样本，但没有任何一条完全相同 → 明确"不是软 404"，
//     返回 hasBaseline=true, suppress=false（调用方不会再走旧的惰性基线兜底）；
//   - 只有携自别的端口/源的样本（与漏洞自身不同源）→ hasBaseline=false，由调用方决定是否回退。
//
// 返回的 similarity 不参与判定，仅供调用方写日志留痕。
func classifyByTaskBaselines(taskIde, host, rawURL string, body []byte) (similarity float64, hasBaseline bool, suppress bool) {
	if len(body) == 0 {
		return 0, false, false
	}
	conf.LTask.Lock()
	taskInfo, ok := conf.GConf.TaskRun[taskIde]
	conf.LTask.Unlock()
	if !ok || taskInfo.Baselines == nil || len(taskInfo.Baselines.Samples) == 0 {
		return 0, false, false
	}

	// 只与**同域名**样本比（host 口径见 sameBaselineDomain 的说明）
	samples := make([]conf.NotFoundBaselineSample, 0, len(taskInfo.Baselines.Samples))
	for _, s := range taskInfo.Baselines.Samples {
		if sameBaselineDomain(s.Domain, host) && len(s.Body) > 0 {
			samples = append(samples, s)
		}
	}
	if len(samples) == 0 {
		return 0, false, false
	}

	max := 0.0
	sameOrigin := false
	for _, s := range samples {
		if sameBaselineOrigin(s.Domain, rawURL) {
			sameOrigin = true
			// 逐字节相等才算误报；跨端口样本不算（见 sameBaselineOrigin）
			if bytes.Equal(body, s.Body) {
				return 1.0, true, true
			}
		}
		if sim := bodySimilarity(body, s.Body); sim > max {
			max = sim
		}
	}
	if !sameOrigin {
		// 只有别的源（端口/scheme）的样本：不参与判定，交给调用方回退
		return max, false, false
	}
	return max, true, false
}

// sameBaselineDomain 判断漏洞归属域名与基线样本域名是否同一主机（忽略 scheme 与大小写）。
//
// ⚠ 2026-12-14 **不能**再比较端口：漏洞明细的 DomainName 来自 `Scanner.baseHost`（去端口），
// 而基线样本的 Domain 是带端口的 `scheme://host:port`。若把端口纳入比较，"9001 的基线"
// 永远匹配不上"DomainName=127.0.0.1"的漏洞 —— 同域样本被全部过滤掉，闸门静默失效。
// 跨端口的误杀风险改由调用方兜住：只要有一条与样本完全相同的**同源**基线（与漏洞自身 URL
// 同 scheme+host+port）就抑制（见 suppressByTaskBaselines 的三态判定）。
func sameBaselineDomain(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	// 提取 host 部分比较（baseHost 的 host:port 形态经 url.Parse 后 Host 为空，保持原值）
	hostOf := func(raw string) string {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return strings.ToLower(u.Hostname())
		}
		if h, _, err := net.SplitHostPort(raw); err == nil {
			return h
		}
		return raw
	}
	return hostOf(a) == hostOf(b)
}

// sameBaselineOrigin 判断基线样本与漏洞自身 URL 是否**同一源**（scheme 默认端口归一后比较
// scheme+host+port）。用于"逐字节相同才抑制"时的跨端口保护：同主机不同端口可能是完全不同的
// 服务（S3 桶分端口部署时各自页面不同），只有同源样本才能证明"这是同一服务的软 404 页"。
//
// rawURL 可能为空或不可解析 → 返回 true（退化为旧的"同主机"口径，不额外收紧）。
func sameBaselineOrigin(sampleDomain, rawURL string) bool {
	if strings.TrimSpace(sampleDomain) == "" || strings.TrimSpace(rawURL) == "" {
		return true
	}
	elsewhere := originKey(sampleDomain)
	target := originKey(rawURL)
	if elsewhere == "" || target == "" {
		return true
	}
	return elsewhere == target
}

// originKey 归一为 `scheme://host:port`（http→80 / https→443 补齐；scheme 为空时按 http 处理）。
func originKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https", "wss":
			port = "443"
		default:
			port = "80"
		}
	}
	return scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

// fpFindingBody 提取 Go/WASM POC 发现的响应体（相似度比对的输入）
// 优先 Response 报文（剥离 HTTP 响应头取体），为空回退 Evidence 证据片段
func fpFindingBody(finding conf.GoVulnFinding) []byte {
	raw := finding.Response
	if strings.TrimSpace(raw) == "" {
		raw = finding.Evidence
	}
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return stripHttpResponseHeaders([]byte(raw))
}

// stripHttpResponseHeaders 从完整 HTTP 响应报文中提取响应体（非"HTTP/1.1 ..."形态时原样返回）
func stripHttpResponseHeaders(raw []byte) []byte {
	text := string(raw)
	if !strings.HasPrefix(text, "HTTP/") && !strings.HasPrefix(text, "http/") {
		return raw
	}
	// 头体分隔：优先 \r\n\r\n（标准），兼容 \n\n
	if idx := strings.Index(text, "\r\n\r\n"); idx >= 0 {
		return []byte(text[idx+4:])
	}
	if idx := strings.Index(text, "\n\n"); idx >= 0 {
		return []byte(text[idx+2:])
	}
	return raw
}
