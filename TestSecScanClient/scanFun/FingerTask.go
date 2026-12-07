package scanFun

// ============================================================
// FingerTask.go —— 独立指纹识别任务的节点侧执行引擎（2026-10-23）
// ============================================================
// 与"爆破列表 httpBrute"同款形态：GUI 发起 → 控制器中转 → 节点协程池跑 → 分批回传。
// 指令（二级，外层走 MainGui → 控制器代转，节点回传走 scan 通道）：
//   节点 ← 控制器：fingerTaskStart / fingerTaskStop
//   节点 → 控制器：fingerTaskPush（每域名一帧 + 进度/结束帧；控制器落库并转发 GUI）
//
// 每目标流程：
//   1. 探测 GET /、/favicon.ico、/robots.txt（被动画像同款 3 探针）；
//   2. 引擎 BuildProfile（启用规则过滤禁用条目后匹配）；
//   3. DeepProbe 开启时执行深度规则（Path+md5 等，逐条取路径验证）；
//   4. Profile → FingerHit 列表（链路推导项 ImpliedBy=implied:<tech>）分批回传。
//
// 出网通道（2026-10-24）：
//   · 所有探测请求经任务「安全测试代理」（req.Proxy，控制器按发起 GUI 的
//     设置>基础设置>安全测试代理地址填充）——空=直连，与 Web 扫描任务同口径；
//   · 3 探针全部失败（内置 HTTP 无法访问：反爬指纹校验/JS 挑战/SPA 渲染等）时
//     回退扫描节点无头浏览器（本机 Chrome/Edge，可用时）：渲染后的状态码/响应头/
//     DOM 组装成 Sample 参与同一套规则匹配，浏览器同样经 --proxy-server 走代理。

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/webfingerprint"
	T "github.com/xsssql/tools/tools"
)

const (
	fingerProbeMaxBody   = 2 * 1024 * 1024
	fingerDeepMaxPaths   = 200 // 深度探测单目标最多取的规则路径数
	fingerMaxHitsPerPush = 64  // 单帧最多携带的命中条数（超量截断，防帧过大）
	fingerMaxEvidence    = 5   // 每条命中最多携带的证据条数
	// fingerCrawlMaxPages 同域爬虫单目标最多爬取的页面数（2026-10-28 用户需求）：
	// 指纹识别不再只看 3 探针——首页出发广度优先爬取同域页面（不含 3 探针），
	// 语言/框架类指纹（URL 后缀、子页面特征）大量只出现在爬到的页面上。
	fingerCrawlMaxPages = 10
	// fingerCrawlBudget 同域爬虫整体时间预算：任务 Timeout 可被用户调大（上限 30s），
	// 10 页 × 30s 会顶穿单目标 120s 硬超时，预算兜底保证探针/浏览器回退/深度探测还有余量。
	fingerCrawlBudget = 60 * time.Second
	// fingerTargetTimeoutBudget 单目标整体硬超时（2026-10-27）：直连/浏览器/深度探测内部
	// 各有超时，但任何未知挂起点都会卡死 wg.Wait → 结束帧永远发不出 → 任务永远"识别中"
	// （真机实证：3 条任务全部停在 Running、Done=0）。超时即放弃该目标继续收尾。
	fingerTargetTimeoutBudget = 120 * time.Second
)

// fingerProbeUA 指纹探测统一 UA：HTTP 直连与浏览器回退共用同一身份，保证规则命中一致。
const fingerProbeUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"

// reFingerCrawlHref 同域爬虫的链接提取：只取 <a href>（页面跳转语义），上限 256 个/页防超大页面拖慢。
var reFingerCrawlHref = regexp.MustCompile(`(?i)<a[^>]+href\s*=\s*["']?([^"'\s>]+)`)

// fingerCrawlSkipExts 爬虫不抓的常见非页面资源后缀（图片/归档/文档/媒体等，抓了也难有指纹收益）。
var fingerCrawlSkipExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".webp": true,
	".svg": true, ".ico": true, ".css": true, ".js": true, ".json": true, ".xml": true,
	".zip": true, ".rar": true, ".7z": true, ".gz": true, ".tar": true, ".exe": true,
	".msi": true, ".dll": true, ".pdf": true, ".doc": true, ".docx": true, ".xls": true,
	".xlsx": true, ".ppt": true, ".pptx": true, ".mp3": true, ".mp4": true, ".avi": true,
	".wmv": true, ".woff": true, ".woff2": true, ".ttf": true, ".eot": true, ".dmg": true,
	".apk": true, ".iso": true,
}

// fingerTaskRegistry 在跑的指纹任务（按 ID 索引，支持停止）。
var fingerTaskRegistry = struct {
	sync.Mutex
	m map[string]*fingerTask
}{m: map[string]*fingerTask{}}

type fingerTask struct {
	req  conf.FingerTaskStart
	stop int32

	// doneCount 已完成目标数（原子）：中间帧的真实进度——曾硬编码 0，GUI 进度条恒 0/N。
	doneCount  int64
	finishOnce sync.Once // 结束帧只发一次（2026-10-27）：正常/停止/panic 各路径统一在 defer 收尾

	// 浏览器回退（2026-10-24）：直连探测全部失败时用无头浏览器渲染目标再匹配。
	// 单实例 + 互斥顺序渲染——autoCrawlBrowser 的 pages 计数非并发安全，且回退路径
	// 本来就只有少数目标才走，串行不拖累整体吞吐。
	browser      *autoCrawlBrowser
	browserMu    sync.Mutex
	browserNoLog bool // 「本机无可用浏览器」每个任务只提示一次
}

// fingerTaskStart 控制器下发任务（TCP 分发入口）。
func fingerTaskStart(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.FingerTaskStart
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || req.TaskIde == "" || len(req.Targets) == 0 {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Finger-08"}, "", err)
		return
	}
	// 库版本校验：不一致现场拉一次（带 AES 密钥），等不到就用本地库继续（有告警）
	fingerLibReloadIfStale(req.LibHash)

	task := &fingerTask{req: req}
	fingerTaskRegistry.Lock()
	if old, ok := fingerTaskRegistry.m[req.TaskIde]; ok {
		atomic.StoreInt32(&old.stop, 1)
	}
	fingerTaskRegistry.m[req.TaskIde] = task
	fingerTaskRegistry.Unlock()
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Finger-09"}, "", req.TaskIde, len(req.Targets), req.Concurrency, req.DeepProbe)
	go task.run(tcpData.Command4Str)
}

// fingerTaskStop 停止任务。
func fingerTaskStop(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.FingerTaskStop
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || req.TaskIde == "" {
		return
	}
	fingerTaskRegistry.Lock()
	task := fingerTaskRegistry.m[req.TaskIde]
	fingerTaskRegistry.Unlock()
	if task != nil {
		atomic.StoreInt32(&task.stop, 1)
	}
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Finger-10"}, "", req.TaskIde)
}

// fingerTaskStopped 任务是否已停。
func (t *fingerTask) fingerTaskStopped() bool { return atomic.LoadInt32(&t.stop) == 1 }

// run 执行主体：协程池逐目标探测识别，每域名一帧回传，全部完成发结束帧。
// 结束帧由 defer 统一收尾（2026-10-27）：曾因某目标挂起卡死 wg.Wait、结束帧发不出，
// 任务在 GUI/数据库永远停在"识别中"——panic/提前 return 也必须保证收尾。
func (t *fingerTask) run(guiUUID string) {
	total := len(t.req.Targets)
	defer func() {
		if r := recover(); r != nil {
			//指纹任务 %s 执行 panic（已收尾结束帧）: %v
			conf.LogError(conf.LogOption{TargetUUID: guiUUID, LangKey: "scan.Finger-14"}, "", t.req.TaskIde, r)
		}
		t.finishOnce.Do(func() {
			stopped := t.fingerTaskStopped()
			errMsg := map[bool]string{true: "已停止", false: ""}[stopped]
			t.pushBatch(guiUUID, "", nil, int(atomic.LoadInt64(&t.doneCount)), total, true, errMsg)
		})
		fingerTaskRegistry.Lock()
		delete(fingerTaskRegistry.m, t.req.TaskIde)
		fingerTaskRegistry.Unlock()
	}()

	_, vocab, rules := conf.FingerLibCurrent()
	if rules == nil || vocab == nil {
		// 库未同步：回退内置库（与 Web 任务指纹过滤同口径），避免整个任务直接失败。
		// 内置库与控制器种子库同源，规则结构一致；同步成功后下次任务自然用新库。
		v, verr := webfingerprint.DefaultVocab()
		r, rerr := webfingerprint.DefaultRules()
		if verr != nil || rerr != nil {
			t.finishOnce.Do(func() {
				t.pushBatch(guiUUID, "", nil, total, total, true, "指纹库未加载")
			})
			return
		}
		vocab, rules = v, r
		//指纹库未同步，已回退内置指纹库（规则 %d 条）
		conf.LogInfo(conf.LogOption{TargetUUID: guiUUID, LangKey: "scan.Finger-17"}, "", len(rules.Rules))
	}
	// 浏览器回退引擎：与任务同生命周期（首次 render 才拉起进程，结束时统一关闭）；
	// 出网与直连探测同走任务安全测试代理（newAutoCrawlBrowser 内部归一 --proxy-server 取值）。
	timeout := t.req.Timeout
	if timeout <= 0 || timeout > 30 {
		timeout = 5
	}
	t.browser = newAutoCrawlBrowser(t.req.Proxy, fingerProbeUA, time.Duration(timeout)*time.Second)
	defer t.browser.close()
	activeRules := conf.FingerLibActiveRules(rules)
	deepRules := collectDeepFingerRules(activeRules)

	var wg sync.WaitGroup
	sem := make(chan struct{}, maxInt(1, t.req.Concurrency))
	for _, target := range t.req.Targets {
		if t.fingerTaskStopped() {
			break
		}
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if t.fingerTaskStopped() {
				return
			}
			hits := t.fingerOneTargetWithTimeout(target, vocab, activeRules, deepRules)
			done := int(atomic.AddInt64(&t.doneCount, 1))
			t.pushBatch(guiUUID, target, hits, done, total, false, "")
		}(target)
	}
	wg.Wait()
}

// fingerOneTargetWithTimeout 单目标硬超时兜底（2026-10-27）。
// 直连/浏览器/深度探测内部各有超时，但真机实证仍有未知挂起点（任务卡在 Running）。
// 超时即放弃该目标（返回空结果继续），挂起的底层调用超时后会自行退出，goroutine 不泄漏。
func (t *fingerTask) fingerOneTargetWithTimeout(target string, vocab *webfingerprint.Vocab, rules *webfingerprint.RuleSet, deepRules []*webfingerprint.MatchRule) []conf.FingerHit {
	type result struct{ hits []conf.FingerHit }
	ch := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				//指纹任务 %s 单目标 %s 探测 panic（按无结果继续）: %v
				conf.LogError(conf.LogOption{LangKey: "scan.Finger-15"}, "", t.req.TaskIde, target, r)
				ch <- result{}
			}
		}()
		ch <- result{hits: t.fingerOneTarget(target, vocab, rules, deepRules)}
	}()
	select {
	case r := <-ch:
		return r.hits
	case <-time.After(fingerTargetTimeoutBudget):
		//指纹任务 %s 目标 %s 探测超过 %v 未完成，按无结果放弃
		conf.LogInfo(conf.LogOption{LangKey: "scan.Finger-16"}, "", t.req.TaskIde, target, fingerTargetTimeoutBudget)
		return nil
	}
}

// fingerOneTarget 单目标探测+识别。
func (t *fingerTask) fingerOneTarget(target string, vocab *webfingerprint.Vocab, rules *webfingerprint.RuleSet, deepRules []*webfingerprint.MatchRule) []conf.FingerHit {
	timeout := t.req.Timeout
	if timeout <= 0 || timeout > 30 {
		timeout = 5
	}
	headers := "User-Agent: " + fingerProbeUA + "\nAccept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	samples := make([]webfingerprint.Sample, 0, 4)
	homeBody := "" // 首页响应体（同域爬虫的种子；非 HTML/请求失败为空）
	for _, p := range []string{"", "/favicon.ico", "/robots.txt"} {
		if t.fingerTaskStopped() {
			break
		}
		target2 := strings.TrimRight(target, "/") + p
		req := T.ToHttpRequest(target2, "GET", nil, "", headers, true, t.req.Proxy, timeout, fingerProbeMaxBody, true)
		err, resp := T.HttpUrlStruct(req)
		if err != nil || resp == nil {
			continue
		}
		if p == "" {
			homeBody = fingerHTMLBodyOf(resp)
		}
		samples = append(samples, webfingerprint.Sample{
			URL:               target2,
			StatusCode:        resp.StatusCode,
			HeaderText:        resp.RawHeaders,
			RequestHeaderText: headers,
			ContentType:       fingerHeaderOf(resp.Headers, "Content-Type"),
			Body:              resp.Body,
		})
	}
	// 同域爬虫（2026-10-28 用户需求）：从首页 HTML 出发广度优先爬取同域页面
	// （最多 fingerCrawlMaxPages 页），爬到的每页响应同样进样本参与规则匹配。
	if homeBody != "" && !t.fingerTaskStopped() {
		samples = append(samples, t.fingerCrawlSamples(target, homeBody)...)
	}
	// 直连探测全部失败（内置 HTTP 无法访问）：回退无头浏览器渲染目标首页再匹配（可用时）
	if len(samples) == 0 && !t.fingerTaskStopped() {
		if s := t.fingerBrowserSample(target); s != nil {
			samples = append(samples, *s)
		}
	}
	p := webfingerprint.BuildProfile(target, samples, rules, vocab)
	hits := fingerProfileToHits(p, vocab)
	// 深度探测
	if t.req.DeepProbe && len(deepRules) > 0 {
		hits = append(hits, t.fingerDeepProbe(target, deepRules)...)
	}
	return hits
}

// fingerBrowserSample 直连探测全部失败时的无头浏览器回退（2026-10-24）：
// 用节点本机 Chrome/Edge 渲染目标首页（经任务安全测试代理出网），渲染后的状态码/
// 响应头/DOM 组装成 Sample 参与同一套规则匹配——反爬指纹校验、JS 挑战、SPA 前端渲染
// 这类「直接 GET 拿不到内容」的目标由此也能识别。浏览器不可用/渲染失败返回 nil，
// 调用方按直连结果继续（与其他任务形态的优雅降级一致）。
func (t *fingerTask) fingerBrowserSample(target string) *webfingerprint.Sample {
	if t.browser == nil {
		return nil
	}
	t.browserMu.Lock()
	defer t.browserMu.Unlock()
	if !t.browser.available() {
		if !t.browserNoLog {
			t.browserNoLog = true
			//指纹任务 %s 本机无可用 Chrome/Edge，浏览器回退不可用，仅按直连探测识别
			conf.LogInfo(conf.LogOption{LangKey: "scan.Finger-11"}, "", t.req.TaskIde)
		}
		return nil
	}
	st, hd, finalURL, body, ok := t.browser.render(target, nil)
	if !ok {
		//指纹任务 %s 无头浏览器渲染 %s 失败，按直连探测结果继续
		conf.LogDebug(conf.LogOption{LangKey: "scan.Finger-12"}, "", t.req.TaskIde, target)
		return nil
	}
	//指纹任务 %s 目标 %s 直连探测失败，已用无头浏览器渲染识别（最终地址 %s）
	conf.LogInfo(conf.LogOption{LangKey: "scan.Finger-13"}, "", t.req.TaskIde, target, finalURL)
	return &webfingerprint.Sample{
		URL:        finalURL,
		StatusCode: st,
		HeaderText: fingerHeaderText(hd),
		// 浏览器无「请求头原文」概念，给状态行+UA 供请求头/Cookie 类规则兜底
		RequestHeaderText: "GET " + target + " HTTP/1.1\nUser-Agent: " + fingerProbeUA,
		ContentType:       hd.Get("Content-Type"),
		Body:              body,
	}
}

// fingerCrawlSamples 同域爬虫（2026-10-28 用户需求）：以首页响应体为种子广度优先爬取
// 同域页面（最多 fingerCrawlMaxPages 页，不含 3 探针），每页响应组装成样本参与规则匹配。
// 预算控制：fingerCrawlBudget 硬时间预算 + 任务停止标志即时退出，保证单目标 120s
// 硬超时下探针/浏览器回退/深度探测仍有余量；请求失败/超时的页面直接跳过不重试。
func (t *fingerTask) fingerCrawlSamples(target, homepageBody string) []webfingerprint.Sample {
	timeout := t.req.Timeout
	if timeout <= 0 || timeout > 30 {
		timeout = 5
	}
	headers := "User-Agent: " + fingerProbeUA + "\nAccept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	start := time.Now()
	// 已访问集合含 3 探针地址：首页链接解析回目标本身时不重复请求
	visited := map[string]bool{
		strings.TrimRight(target, "/") + "/": true,
	}
	queue := fingerCrawlLinks(target, homepageBody)
	out := make([]webfingerprint.Sample, 0, 4)
	for len(queue) > 0 && len(out) < fingerCrawlMaxPages {
		if t.fingerTaskStopped() || time.Since(start) > fingerCrawlBudget {
			break
		}
		pageURL := queue[0]
		queue = queue[1:]
		if visited[pageURL] {
			continue
		}
		visited[pageURL] = true
		req := T.ToHttpRequest(pageURL, "GET", nil, "", headers, true, t.req.Proxy, timeout, fingerProbeMaxBody, true)
		err, resp := T.HttpUrlStruct(req)
		if err != nil || resp == nil {
			continue
		}
		contentType := fingerHeaderOf(resp.Headers, "Content-Type")
		out = append(out, webfingerprint.Sample{
			URL:               pageURL,
			StatusCode:        resp.StatusCode,
			HeaderText:        resp.RawHeaders,
			RequestHeaderText: headers,
			ContentType:       contentType,
			Body:              resp.Body,
		})
		// HTML 页面继续抽取链接入队（BFS）；页数与时间双上限保护总量
		if len(out) < fingerCrawlMaxPages {
			if body := fingerHTMLBodyOf(resp); body != "" {
				queue = append(queue, fingerCrawlLinks(pageURL, body)...)
			}
		}
	}
	if len(out) > 0 {
		//指纹任务 %s 同域爬虫已爬取 %d 页（预算 %v）
		conf.LogInfo(conf.LogOption{LangKey: "scan.Finger-18"}, "", t.req.TaskIde, len(out), fingerCrawlBudget)
	}
	return out
}

// fingerCrawlLinks 从 HTML 响应体提取同域可爬链接（相对/绝对地址解析、去重、
// 去锚点/邮件/脚本伪协议、跳过常见非页面资源后缀）。
func fingerCrawlLinks(baseURL, body string) []string {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Host == "" || strings.TrimSpace(body) == "" {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	for _, m := range reFingerCrawlHref.FindAllStringSubmatch(body, 256) {
		raw := strings.TrimSpace(m[1])
		if raw == "" {
			continue
		}
		lower := strings.ToLower(raw)
		if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "javascript:") ||
			strings.HasPrefix(lower, "tel:") || strings.HasPrefix(lower, "#") ||
			strings.HasPrefix(lower, "data:") {
			continue
		}
		u, err := base.Parse(raw)
		if err != nil || u == nil {
			continue
		}
		u.Fragment = ""
		u.User = nil
		if (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, base.Host) {
			continue
		}
		if lastDot, lastSlash := strings.LastIndex(u.Path, "."), strings.LastIndex(u.Path, "/"); lastDot > lastSlash+1 {
			if fingerCrawlSkipExts[strings.ToLower(u.Path[lastDot:])] {
				continue
			}
		}
		final := u.String()
		if !seen[final] {
			seen[final] = true
			out = append(out, final)
		}
	}
	return out
}

// fingerHTMLBodyOf text/html 响应才回传正文（爬虫种子/翻页扩展用），其余返回空串。
func fingerHTMLBodyOf(resp *T.HttpResponse) string {
	if resp == nil || len(resp.Body) == 0 {
		return ""
	}
	ct := strings.ToLower(fingerHeaderOf(resp.Headers, "Content-Type"))
	if ct != "" && !strings.Contains(ct, "text/html") && !strings.Contains(ct, "application/xhtml") {
		return ""
	}
	return string(resp.Body)
}

// fingerDeepProbe 深度规则验证（Path+md5/contains/regex），逐条取路径。
func (t *fingerTask) fingerDeepProbe(target string, deepRules []*webfingerprint.MatchRule) []conf.FingerHit {
	timeout := t.req.Timeout
	if timeout <= 0 || timeout > 30 {
		timeout = 5
	}
	headers := "User-Agent: " + fingerProbeUA
	seen := map[string]bool{}
	out := make([]conf.FingerHit, 0, 4)
	count := 0
	for _, r := range deepRules {
		if count >= fingerDeepMaxPaths || t.fingerTaskStopped() {
			break
		}
		key := r.Tech + "|" + r.Path
		if seen[key] {
			continue
		}
		seen[key] = true
		count++
		target2 := strings.TrimRight(target, "/") + r.Path
		req := T.ToHttpRequest(target2, "GET", nil, "", headers, true, t.req.Proxy, timeout, fingerProbeMaxBody, true)
		err, resp := T.HttpUrlStruct(req)
		if err != nil || resp == nil {
			continue
		}
		ok := false
		switch r.Match {
		case "md5":
			sum := md5.Sum(resp.Body)
			ok = strings.EqualFold(hex.EncodeToString(sum[:]), strings.ToLower(strings.TrimSpace(r.Value)))
		default:
			ok = r.MatchOnText(string(resp.Body))
		}
		if !ok {
			continue
		}
		out = append(out, conf.FingerHit{
			Tech: r.Tech, Dim: r.Dim, Score: r.Weight, Confirmed: true,
			Evidence: []conf.FingerEvidence{{
				RuleID: r.ID, Tech: r.Tech, Dim: r.Dim, Source: "deep:" + r.Path,
				Matched: "deep-probe", URL: target2, Weight: r.Weight,
			}},
		})
	}
	return out
}

// pushBatch 分批回传（发送失败只记日志，不重试——控制器有落库兜底）。
func (t *fingerTask) pushBatch(guiUUID, domain string, hits []conf.FingerHit, done, total int, finished bool, errMsg string) {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	if len(hits) > fingerMaxHitsPerPush {
		hits = hits[:fingerMaxHitsPerPush]
	}
	batch := conf.FingerPushBatch{
		TaskIde: t.req.TaskIde, NodeUUID: conf.GConf.UUID, Domain: domain,
		Hits: hits, Done: done, Total: total, Finished: finished, Err: errMsg,
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "fingerTaskPush", guiUUID, conf.GConf.UUID, t.req.TaskIde, batch)
}

// ---- 工具函数 ----

// collectDeepFingerRules 收集深度探测规则（Path 非空）。
func collectDeepFingerRules(rules *webfingerprint.RuleSet) []*webfingerprint.MatchRule {
	out := make([]*webfingerprint.MatchRule, 0, 8)
	for _, r := range rules.Rules {
		if r.Path != "" {
			out = append(out, r)
		}
	}
	return out
}

// fingerProfileToHits Profile → FingerHit 列表（含 implies 推导标记与证据）。
func fingerProfileToHits(p *webfingerprint.Profile, vocab *webfingerprint.Vocab) []conf.FingerHit {
	if p == nil {
		return nil
	}
	out := make([]conf.FingerHit, 0, 8)
	add := func(dim string, m map[string]*webfingerprint.Score) {
		for tech, sc := range m {
			if sc == nil || sc.Value <= 0 {
				continue
			}
			hit := conf.FingerHit{Tech: tech, Dim: dim, Score: sc.Value, Confirmed: sc.Confirmed}
			for _, ruleID := range sc.Rules {
				if strings.HasPrefix(ruleID, "implied:") {
					hit.ImpliedBy = ruleID
					break
				}
			}
			for _, ev := range p.Evidence {
				if len(hit.Evidence) >= fingerMaxEvidence {
					break
				}
				if ev.Tech == tech && ev.Dim == dim {
					hit.Evidence = append(hit.Evidence, conf.FingerEvidence{
						RuleID: ev.RuleID, Tech: ev.Tech, Dim: ev.Dim, Source: ev.Source,
						Matched: ev.Matched, URL: ev.URL, Weight: ev.Weight,
					})
				}
			}
			out = append(out, hit)
		}
	}
	add("lang", p.Lang)
	add("app", p.Apps)
	add("server", p.Servers)
	add("os", p.Oses)
	add("waf", p.Wafs)
	add("cdn", p.Cdns)
	add("device", p.Devices)
	return out
}

// fingerRuleMatchOnBody 已由 MatchRule.MatchOnText 取代（保留占位避免悬空引用）。

// fingerHeaderOf 取第一个指定响应头。
func fingerHeaderOf(h map[string][]string, name string) string {
	for k, vs := range h {
		if strings.EqualFold(k, name) && len(vs) > 0 {
			return vs[0]
		}
	}
	return ""
}

// fingerHeaderText http.Header → 逐行 "K: v" 文本（与直连 RawHeaders 同形态，
// 引擎按行 contains/regex 匹配响应头规则；map 无序不影响匹配语义）。
func fingerHeaderText(h http.Header) string {
	if len(h) == 0 {
		return ""
	}
	var b strings.Builder
	for k, vs := range h {
		for _, v := range vs {
			b.WriteString(k)
			b.WriteString(": ")
			b.WriteString(v)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
