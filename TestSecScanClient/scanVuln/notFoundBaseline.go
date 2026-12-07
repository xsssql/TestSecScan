package scanVuln

import (
	"math/rand"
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
//      先将漏洞响应页与任务基线比对，相似度 >= fpBaselineSimilarity 判定为误报，不上报。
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

// suppressByTaskBaselines 任务级 404 基线误报闸门（2026-09-25）
// 用任务启动时采样的"不存在页面"响应与漏洞响应体比对，任一样本相似度 >= fpBaselineSimilarity
// 即判定该漏洞为误报（站点对任意路径都返回同一页面，POC 的"命中"实际是同一个 404/软 404 页）。
//
// 返回值：
//   - similarity 命中的最大相似度
//   - hasBaseline 任务是否有可用基线（无基线时调用方回退旧惰性基线逻辑）
//   - suppress true=判定误报，应抑制上报
func suppressByTaskBaselines(taskIde, host string, body []byte) (similarity float64, hasBaseline bool, suppress bool) {
	if len(body) == 0 {
		return 0, false, false
	}
	conf.LTask.Lock()
	taskInfo, ok := conf.GConf.TaskRun[taskIde]
	conf.LTask.Unlock()
	if !ok || taskInfo.Baselines == nil || len(taskInfo.Baselines.Samples) == 0 {
		return 0, false, false
	}

	samples := taskInfo.Baselines.Samples
	// 优先同域名样本；该域名无样本时回退全量（多域名任务的跨域名兜底）
	domainSamples := make([]conf.NotFoundBaselineSample, 0)
	for _, s := range samples {
		if sameBaselineDomain(s.Domain, host) {
			domainSamples = append(domainSamples, s)
		}
	}
	if len(domainSamples) > 0 {
		samples = domainSamples
	}

	max := 0.0
	for _, s := range samples {
		if len(s.Body) == 0 {
			continue
		}
		if sim := bodySimilarity(body, s.Body); sim > max {
			max = sim
		}
	}
	return max, true, max >= fpBaselineSimilarity
}

// sameBaselineDomain 判断漏洞归属域名与基线样本域名是否同一主机（忽略 scheme 与大小写）
// 两侧格式可能不同：基线样本 Domain 为 scheme://host:port，Scanner.baseHost 为 host:port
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
			return strings.ToLower(u.Host)
		}
		return raw
	}
	return hostOf(a) == hostOf(b)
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
