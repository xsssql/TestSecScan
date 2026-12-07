package scanFun

// ============================================================================
// HostCrawlInject.go —— 主机扫描 HTTP 端点 → 爬虫起点 + 扫描目标注入（2026-10-28）
// ============================================================================
// 需求：新建 Web 任务勾选「主机扫描」且勾选「启用自动爬虫」时，主机扫描发现的端口如果是
// HTTP 服务，要对该端口做自动化爬虫并扫描。
//
// 时序（QueueTaskInit 混合任务分支）：
//  1. RunHostScanPortPhase 先跑完端口扫描 + 服务识别（含 HTTP 首页探测），资产已上报；
//  2. injectHostScanHttpFlows 把每个 HTTP 端点构造成一条 GET / 的 HttpCapturedFlow
//     （与 MITM 抓包/爬虫产出同格式），并入本节点内存流量表；
//     同时把端点 URL 写进 task.HostCrawlExtraSeeds（爬虫额外起点）、包 Ide 写进
//     task.HostCrawlExtraIde（回执替换列表后要保留，保证参与 POC 扫描）；
//  3. 自动爬虫（AutoCrawlRun=true 时）以「勾选包 + 主机端点」为起点爬取；
//  4. 爬虫回执替换 HttpSelectedScanUrlRowIde 后，QueueTaskInit 把 HostCrawlExtraIde 追加回去；
//  5. POC 扫描（CopyHttpCapPack 从内存取包，注入包天然可扫）。
//
// 为什么注入包不上报控制器：它是本节点从端口探测结果**即时构造**的扫描起点，没有被动流量
// 落库语义；上报会让控制器多存一份"用户没抓过的包"，还会在下次任务下发时产生补包请求。
// 因此只存在于本节点内存（SendSuss=true 不推 GUI 流量列表）。
// ============================================================================

import (
	"crypto/sha1"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
)

// hostInjectMaxBody 注入包的响应体留存上限（首页样本已 ≤64KB，再截断一次防止批量端点撑爆内存）
const hostInjectMaxBody = 32 << 10

// injectHostScanHttpFlows 把端口阶段收集的 HTTP 端点注入本节点内存流量表。
//
// 只在新开关 HostPortCrawl（「主机发现端口启用爬虫」）打开时生效。
//
// 归属过滤（2026-10-29，用户口径）：
//   - 端点主机必须出现在用户勾选的扫描 URL 里（域名或 IP 相同即可，**不要求端口相同**）；
//   - 「限定扫描范围」非空时必须命中；范围规则显式写了端口时，端点端口必须与之一致
//     （语义由 autoCrawlInScope/autoCrawlMatchScopeHost 保证）；
//   - 「跳过扫描目标」命中则不注入。
//
// 端点 URL 的主机统一用**主机扫描目标的原始形态**（tgt.Host，域名或 IP），而不是探测时用的
// 解析后 IP：这样注入包/爬虫种子与勾选 URL 的 Host 同口径，虚拟主机站点也不会因为 Host 头
// 变成 IP 而扫错站点。
//
// 注入结果写进任务配置的运行时字段（HostCrawlExtraSeeds / HostCrawlExtraIde），供爬虫与
// 扫描阶段使用；不落库、不回传控制器。
func injectHostScanHttpFlows(task *conf.NewWebScanTaskConfig, endpoints []hostHttpEndpoint) {
	if task == nil || task.TaskIde == "" || len(endpoints) == 0 {
		return
	}
	if !task.HostPortCrawl {
		return // 开关未打开：主机发现端口不进入爬虫与扫描目标
	}
	// 防御性清空：同一任务配置若被重复处理，上一轮的端点不能残留（否则开关/范围变化后仍会扫旧端点）
	task.HostCrawlExtraSeeds = nil
	task.HostCrawlExtraIde = nil
	allowedHosts := hostCrawlAuthorizedHosts(task)
	if len(allowedHosts) == 0 {
		//任务 %s 主机扫描发现 %d 个 HTTP 服务端点，但取不到勾选 URL 的域名/IP，跳过注入
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostCrawl-03"},
			"", task.TaskIde, len(endpoints))
		return
	}

	flows := make([]conf.HttpCapturedFlow, 0, len(endpoints))
	seeds := make([]string, 0, len(endpoints))
	ides := make([]string, 0, len(endpoints))
	seen := make(map[string]bool, len(endpoints))
	skippedHost, skippedScope := 0, 0

	for _, ep := range endpoints {
		origin, scopeURL, ok := hostCrawlEndpointOrigin(ep)
		if !ok {
			continue
		}
		u, err := url.Parse(origin + "/")
		if err != nil || u.Host == "" {
			continue
		}
		// ① 归属：只收勾选 URL 里出现过的域名/IP（端口不限）
		if !allowedHosts[hostCrawlNormalizeHost(u.Hostname())] {
			skippedHost++
			continue
		}
		// ② 限定扫描范围 / 跳过扫描目标（范围写了端口时这里会卡端口）
		// 用**带显式端口**的 scopeURL 校验：origin 已去掉 80/443 默认端口，
		// 若用 origin 校验，范围写 `a.com:80` 时会误判为"没有端口"。
		if !autoCrawlInScope(scopeURL+"/", task.ScanningRange, task.SkipScanDomainIP) {
			skippedScope++
			continue
		}
		// 同一 origin 只注入一次
		if seen[origin] {
			continue
		}
		seen[origin] = true

		flow := buildHostInjectFlow(task.TaskIde, u, origin, ep)
		flows = append(flows, flow)
		// 爬虫起点保留显式端口（控制器复核「限定扫描范围」时也要用到端口）
		seeds = append(seeds, scopeURL+"/")
		ides = append(ides, flow.IdeTraffic)
	}
	if len(flows) == 0 {
		//任务 %s 主机扫描发现 %d 个 HTTP 服务端点，按勾选域名/IP 与扫描范围过滤后无可用端点（域名/IP 不符 %d 个，范围不符 %d 个）
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostCrawl-04"},
			"", task.TaskIde, len(endpoints), skippedHost, skippedScope)
		return
	}
	// 并入内存流量表（复用爬虫的合并函数：Ide 去重、SendSuss=true 不推 GUI）
	mergeAutoCrawlFlowsToLocal(task.TaskIde, flows)
	task.HostCrawlExtraSeeds = seeds
	task.HostCrawlExtraIde = ides

	//任务 %s 主机扫描发现 %d 个 HTTP 服务端点，过滤后保留 %d 个并加入自动化爬虫起点与扫描目标（域名/IP 不符 %d 个，范围不符 %d 个）
	conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostCrawl-01"},
		"", task.TaskIde, len(endpoints), len(flows), skippedHost, skippedScope)
}

// hostCrawlAuthorizedHosts 用户勾选扫描 URL 的主机集合（域名/IP，小写、去端口）。
//
// 来源：勾选数据包的 Domain（主口径）+ HostScanConf.Targets（兜底——混合任务保存时它本身就是
// 从勾选 URL 的 Domain 提取的）。CIDR/路径输入不当作单台授权主机。
func hostCrawlAuthorizedHosts(task *conf.NewWebScanTaskConfig) map[string]bool {
	out := make(map[string]bool)
	if task == nil {
		return out
	}
	add := func(raw string) {
		if h := hostCrawlNormalizeHost(hostCrawlHostOf(raw)); h != "" {
			out[h] = true
		}
	}
	for _, pack := range common.CopyHttpCapPack(task.TaskIde, task.HttpSelectedScanUrlRowIde, true) {
		add(pack.Domain)
		if strings.TrimSpace(pack.Domain) == "" {
			add(pack.URL) // Domain 异常为空时退回请求 URL 取主机
		}
	}
	if task.HostScanConf != nil {
		for _, tgt := range task.HostScanConf.Targets {
			add(tgt)
		}
	}
	return out
}

// hostCrawlHostOf 从 URL / 带端口主机 / 裸主机里取主机名（不含端口）。
// CIDR 与带路径的输入返回空串——它们不是"某台主机"，不能作为归属依据。
func hostCrawlHostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil {
			return u.Hostname()
		}
		return ""
	}
	if strings.ContainsAny(raw, "/?#") {
		return "" // CIDR / 路径
	}
	if h, _, err := net.SplitHostPort(raw); err == nil {
		return h
	}
	return raw
}

// hostCrawlNormalizeHost 主机名归一：小写、去 IPv6 方括号、IP 统一成标准文本。
func hostCrawlNormalizeHost(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	if h == "" {
		return ""
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return h
}

// hostCrawlEndpointOrigin 端点 origin 与带显式端口的 scopeURL。
//
//   - origin：scheme://host[:port]，默认端口（http 80 / https 443）已归一去掉——
//     用于注入包 Domain、去重与爬虫同源集合；
//   - scopeURL：scheme://host:port，端口**总是显式**——
//     用于「限定扫描范围」校验（范围写 `a.com:80` 时必须能匹配上）。
//
// 主机用主机扫描目标的原始形态（ep.Host），取不到时回退探测 URL 的主机。
func hostCrawlEndpointOrigin(ep hostHttpEndpoint) (origin, scopeURL string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(ep.URL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", false
	}
	// ep.Host 理论上已是纯主机；防御性再走一次去端口/去方括号
	host := hostCrawlNormalizeHost(hostCrawlHostOf(ep.Host))
	if host == "" {
		host = hostCrawlNormalizeHost(u.Hostname())
	}
	if host == "" {
		return "", "", false
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	hostPort := host
	if port != "" {
		hostPort = net.JoinHostPort(host, port)
	}
	scopeURL = strings.ToLower(u.Scheme) + "://" + hostPort
	origin = autoCrawlNormalizeOrigin(scopeURL)
	if origin == "" {
		return "", "", false
	}
	return origin, scopeURL, true
}

// appendUniqueIdes 把 extra 里的标识追加到 base（保序去重）：
// 自动爬虫回执替换 HttpSelectedScanUrlRowIde 后，用它把本地注入的 capHost- Ide 追加回去。
func appendUniqueIdes(base, extra []string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, s := range base {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, s := range extra {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// buildHostInjectFlow 构造一条 GET / 的完整流量包（与 MITM/爬虫同格式）。
func buildHostInjectFlow(taskIde string, u *url.URL, origin string, ep hostHttpEndpoint) conf.HttpCapturedFlow {
	// 请求 URL：origin + "/"（RequestURI 为 "/"）
	reqURL := *u
	reqURL.Path = "/"
	reqURL.RawQuery = ""
	reqURL.Fragment = ""

	headers := http.Header{}
	headers.Set("Host", u.Host)
	headers.Set("User-Agent", "Mozilla/5.0 (compatible; TestSecScan-HostScan/1.0)")
	headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	respBody := ep.ResponseBody
	if len(respBody) > hostInjectMaxBody {
		respBody = respBody[:hostInjectMaxBody]
	}
	respHeader := http.Header{}
	// HeaderText 是响应头原文（含状态行），这里不逐项解析：原始响应报文直接用它拼装，
	// ResponseHeadersRaw 仅需可读文本（GUI 列表展示）。解析失败不影响扫描（POC 用请求侧）。
	rawReq := BuildRawRequest(&proxy.Request{
		Method: http.MethodGet,
		URL:    &reqURL,
		Proto:  "HTTP/1.1",
		Header: headers,
		Body:   nil,
	})
	rawResp := BuildRawResponse(&proxy.Response{
		StatusCode: ep.StatusCode,
		Header:     respHeader,
		Body:       respBody,
	}, "HTTP/1.1")

	tlsName := ""
	if strings.EqualFold(u.Scheme, "https") {
		tlsName = u.Hostname()
	}
	sum := sha1.Sum([]byte("capHost|" + taskIde + "|" + origin))
	return conf.HttpCapturedFlow{
		TaskIde:             taskIde,
		IdeTraffic:          "capHost-" + hex.EncodeToString(sum[:]),
		Selected:            true,
		Method:              http.MethodGet,
		URL:                 "/",
		Domain:              origin,
		RemoteIp:            u.Hostname(),
		TLS:                 tlsName,
		Proto:               "HTTP/1.1",
		IsRequestSuccess:    ep.StatusCode > 0,
		RequestHeadersRaw:   []byte(headerToRaw(headers)),
		RequestBody:         []byte(""),
		ReqMIME:             "text/html",
		StatusCode:          ep.StatusCode,
		ResponseHeadersRaw:  ep.HeaderText,
		ResponseBody:        respBody,
		ResMIME:             commonMIMEOf(ep.HeaderText),
		RawRequestOriginal:  []byte(rawReq),
		RawResponseOriginal: []byte(rawResp),
		RawRequestModified:  []byte(rawReq),
		RawResponseModified: []byte(rawResp),
		RequestLength:       len(rawReq) / 1024,
		ResponseLength:      len(rawResp) / 1024,
		Hash:                hex.EncodeToString(sum[:]),
	}
}

// headerToRaw 请求头序列化成 "Key: Value\r\n" 文本（与 MITM 包格式一致）
func headerToRaw(h http.Header) string {
	var sb strings.Builder
	for k, vs := range h {
		for _, v := range vs {
			sb.WriteString(k)
			sb.WriteString(": ")
			sb.WriteString(v)
			sb.WriteString("\r\n")
		}
	}
	return sb.String()
}

// commonMIMEOf 从响应头原文里取 Content-Type（缺失回退 text/html）
func commonMIMEOf(headerText string) string {
	for _, line := range strings.Split(headerText, "\r\n") {
		if i := strings.IndexByte(line, ':'); i > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:i]), "Content-Type") {
				if v := strings.TrimSpace(line[i+1:]); v != "" {
					return v
				}
			}
		}
	}
	return "text/html"
}
