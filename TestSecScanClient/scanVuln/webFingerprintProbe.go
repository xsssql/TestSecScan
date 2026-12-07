package scanVuln

// ============================================================
// 网站指纹主动探测（2026-10-22，第二阶段）
// ============================================================
//
// 在被动流量画像证据不足时，对每个域名补 3 个无害 GET：
//   - 站点根（复用某个选中流量的 Cookie/Authorization，尽量看到真实首页）
//   - /favicon.ico（供后续 favicon 规则库使用）
//   - /robots.txt（Disallow 路径可暴露 /wp-admin/、/dede/、/thinkphp/ 等）
//
// 约束：
//   - 只允许 GET，不携带 POC payload；
//   - 必须走全局扫描过滤门禁 gateAllowRequest、任务超时与停止/暂停信号；
//   - 多节点任务只让第一个节点探测（其余节点用被动证据 + 控制器共享画像）；
//   - 探测失败/被门禁拦截不影响任务，继续用被动证据。

import (
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/webfingerprint"
	T "github.com/xsssql/tools/tools"
)

const (
	webFingerprintProbeConcurrency = 8
	webFingerprintProbeMaxBody     = 2 * 1024 * 1024
	// 主动探测只用于“补足证据”，不能拖慢任务启动：最多 50 个域名，单请求 5 秒。
	webFingerprintProbeMaxDomains = 50
	webFingerprintProbeTimeout    = 5
)

// webFingerprintActiveProbeEnabled 节点级主动探测开关（任务未显式设置时使用）。
func webFingerprintActiveProbeEnabled() bool {
	return confType.GConf.Conf.WebFingerprintActiveProbe
}

// webFingerprintNeedsProbe 被动证据是否不足，需要主动探测。
// 已确认语言 + 已确认应用/服务器时不再探测，避免无谓请求。
func webFingerprintNeedsProbe(p *webfingerprint.Profile) bool {
	if p == nil {
		return true
	}
	if len(p.ConfirmedLangs()) == 0 {
		return true
	}
	if len(p.ConfirmedApps()) == 0 && len(p.ConfirmedServers()) == 0 {
		return true
	}
	return false
}

// webFingerprintProbeOwner 多节点任务只让第一个节点做主动探测。
// 第一个节点离线时本轮无人探测，被动画像仍可用，不影响扫描。
func webFingerprintProbeOwner(task confType.NewWebScanTaskConfig) bool {
	if !task.ISMultiNodeScan || len(task.ScanNodeArr) == 0 {
		return true
	}
	for _, n := range task.ScanNodeArr {
		if strings.TrimSpace(n.NodeUUID) != "" {
			return strings.TrimSpace(n.NodeUUID) == strings.TrimSpace(confType.GConf.UUID)
		}
	}
	return true
}

// probeWebFingerprintDomains 对指定域名补主动样本，直接追加到 samplesByDomain。
// probeCache（2026-10-24）＝任务级探测响应缓存（URL → Sample）：同一次过滤周期内重复
// URL 直接复用响应不再发请求；被动流量里已有响应的 URL 也跳过探测（很多任务的首页
// 就是被动流量的第一条，重复 GET 纯属浪费——用户要求"重复请求无需额外请求"）。
func probeWebFingerprintDomains(task confType.NewWebScanTaskConfig, packs []confType.HttpCapturedFlow, domains []string, samplesByDomain map[string][]webfingerprint.Sample, probeCache map[string]*webfingerprint.Sample) {
	if len(domains) == 0 {
		return
	}
	if len(domains) > webFingerprintProbeMaxDomains {
		domains = domains[:webFingerprintProbeMaxDomains]
	}
	flowByDomain := make(map[string]confType.HttpCapturedFlow)
	for _, flow := range packs {
		d := webFingerprintDomainOf(flow)
		if d == "" {
			continue
		}
		old, ok := flowByDomain[d]
		if !ok || (strings.TrimSpace(string(old.RequestHeadersRaw)) == "" && strings.TrimSpace(string(flow.RequestHeadersRaw)) != "") {
			flowByDomain[d] = flow
		}
	}

	timeout := task.Timeout
	if timeout <= 0 || timeout > webFingerprintProbeTimeout {
		timeout = webFingerprintProbeTimeout
	}
	proxy := strings.TrimSpace(task.SecTestProxyAddress)

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, webFingerprintProbeConcurrency)
	for _, domain := range domains {
		if IsTaskStopped(task.TaskIde) {
			break
		}
		domain := domain
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-time.After(5 * time.Second):
				return
			}
			defer func() { <-sem }()

			if IsTaskStopped(task.TaskIde) {
				return
			}
			flow := flowByDomain[domain]
			base := webFingerprintRootURL(domain, flow.RootPath)
			if base == "" {
				return
			}
			headers, cookie := webFingerprintProbeHeaders(flow)
			statuses := [3]int{}
			paths := []string{"", "/favicon.ico", "/robots.txt"}
			for i, p := range paths {
				if IsTaskStopped(task.TaskIde) {
					break
				}
				target := base
				if p != "" {
					target = strings.TrimSuffix(base, "/") + p
				}
				// 缓存命中：本轮已探测过同 URL（域名/路径画像两阶段共享），直接复用响应
				if probeCache != nil {
					if hit, ok := probeCache[target]; ok && hit != nil {
						mu.Lock()
						samplesByDomain[domain] = append(samplesByDomain[domain], *hit)
						mu.Unlock()
						continue
					}
				}
				// 被动流量已有该 URL 的响应：不再重复请求（首页尤其常见）
				if webFingerprintHasSampleURL(samplesByDomain[domain], target) {
					continue
				}
				req := T.ToHttpRequest(target, "GET", nil, cookie, headers, true, proxy, timeout, webFingerprintProbeMaxBody, true)
				if !gateAllowRequest(task.TaskIde, task.SourceUUID, "", req) {
					continue
				}
				err, resp := T.HttpUrlStruct(req)
				if err != nil || resp == nil {
					continue
				}
				statuses[i] = resp.StatusCode
				sample := webfingerprint.Sample{
					URL:               target,
					StatusCode:        resp.StatusCode,
					HeaderText:        resp.RawHeaders,
					RequestHeaderText: headers,
					ContentType:       firstHeaderValue(resp.Headers, "Content-Type"),
					Body:              resp.Body,
				}
				if probeCache != nil {
					probeCache[target] = &sample
				}
				mu.Lock()
				samplesByDomain[domain] = append(samplesByDomain[domain], sample)
				mu.Unlock()
			}
			if statuses[0] != 0 || statuses[1] != 0 || statuses[2] != 0 {
				confType.TaskDebug(task.TaskIde, confType.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.WebFingerprint-07"}, "",
					domain, statuses[0], statuses[1], statuses[2])
			}
		}()
	}
	wg.Wait()
}

// webFingerprintHasSampleURL 样本列表里是否已有该 URL 的响应（探测去重用）。
func webFingerprintHasSampleURL(samples []webfingerprint.Sample, target string) bool {
	for i := range samples {
		if samples[i].URL == target {
			return true
		}
	}
	return false
}

func webFingerprintRootURL(domain, rootPath string) string {
	u, err := url.Parse(strings.TrimSpace(domain))
	if err != nil || u.Host == "" {
		return ""
	}
	path := NormalizeRootPath(rootPath)
	u.Path = path
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// webFingerprintProbeHeaders 从被动流量请求头提取可复用协议头。
// 去掉会干扰 GET 的头（Host/Content-Length/Transfer-Encoding/Connection/Accept-Encoding/Cookie）；
// Cookie 单独返回给 T.ToHttpRequest，避免与 Headers 里的 Cookie 重复。
func webFingerprintProbeHeaders(flow confType.HttpCapturedFlow) (string, string) {
	raw := strings.ReplaceAll(string(flow.RequestHeadersRaw), "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	keep := make([]string, 0, len(lines))
	cookie := ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])
		switch key {
		case "host", "content-length", "transfer-encoding", "connection", "accept-encoding", "proxy-connection",
			"range", "if-none-match", "if-modified-since", "if-range":
			continue
		case "cookie":
			cookie = val
			continue
		}
		if key != "" {
			keep = append(keep, line)
		}
	}
	if len(keep) == 0 {
		keep = append(keep,
			"User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36",
			"Accept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		)
	}
	return strings.Join(keep, "\n"), cookie
}

func firstHeaderValue(h map[string][]string, name string) string {
	for k, vs := range h {
		if strings.EqualFold(k, name) && len(vs) > 0 {
			return vs[0]
		}
	}
	return ""
}

func webFingerprintDomainFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "http"
	}
	return scheme + "://" + u.Host
}
