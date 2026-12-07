package scanVuln

// ============================================================
// 网站指纹画像 + POC 适用性过滤（2026-10-22，第二阶段）
// ============================================================
//
// 模式（ScanConfig.yaml → scan.WebFingerprintMode）：
//   off      = 不做画像/不输出统计
//   dry-run  = 只构建画像并记录“本应跳过”统计，实际仍扫描全部 POC（默认，安全灰度）
//   on       = 真正按画像跳过 POC，并按包统计适用 POC 数/工作量，保证进度与完成度正确
//
// 口径：
//   - 只读节点已收到的响应（ResponseHeadersRaw / RequestHeadersRaw / Body / Title / ResMIME），
//     主动探测（首页/favicon/robots）由 webFingerprintProbe.go 另行追加样本；
//   - 按 flow.Domain（scheme://host:port）分域名，一个任务内多域名互不影响；
//   - 每个域名最多取 8 条被动样本，优先 HTML/JSON/XML，其次其它有响应头的流量；
//   - 未标注 POC（Lang/Tech 都空）一律按“适用”统计，绝不因未标注而跳过；
//   - 特权漏洞（PrivilegeVuln=1）是节点内置检测器，与语言/框架无关，一律按适用统计。
//
// 共享判定引擎见 TestSecTcpSec/webfingerprint；本文件只做协议结构适配、分发计划与日志汇总。

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"

	common "github.com/TestSecScanClient/common"
	"github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/webfingerprint"
	T "github.com/xsssql/tools/tools"
)

const (
	webFingerprintMaxSamplesPerDomain = 8
	webFingerprintModeOff             = "off"
	webFingerprintModeDryRun          = "dry-run"
	webFingerprintModeOn              = "on"
)

type webFingerprintStats struct {
	Total        int
	Run          int
	Skip         int
	Untagged     int
	LangMismatch int
	TechMismatch int
	Negative     int
}

// webFingerprintPlan 一次任务的分发计划：
//   - ApplicableByDomain：domain → pocID → false（未出现在 map 的 POC 默认适用）
//   - ApplicableByPath：domain|/prefix/ → pocID → false（混合部署按路径细分，2026-10-22）
//   - PackTotalByHash：目标包 Hash → 该包实际会跑的 POC 数（用于进度“满分结业包”）
//   - ApplicableWork：按实际分发口径统计的已完成工作量分母（跳过 POC 不计入）
//   - SkippedPocIDs：在所有目标路径上都被跳过、且未断点续扫完成的 POC（供增量历史排除）
type webFingerprintPlan struct {
	ApplicableByDomain map[string]map[string]bool
	ApplicableByPath   map[string]map[string]bool
	PackTotalByHash    map[string]int
	ApplicableWork     int64
	SkippedPocIDs      []string
	Stats              webFingerprintStats
	On                 bool
}

// allows 域名级判定（控制器预过滤/统计用；路径级分发请用 allowsURL）。
func (p *webFingerprintPlan) allows(domain, pocID string) bool {
	if p == nil || p.ApplicableByDomain == nil {
		return true
	}
	m, ok := p.ApplicableByDomain[domain]
	if !ok || m == nil {
		return true
	}
	v, ok := m[pocID]
	return !ok || v
}

// allowsURL 按目标 URL 选择最合适的画像：有已确认的路径级画像时优先用路径级，
// 否则回退域名级。用于混合部署（如 / 是 Java 主站、/blog/ 是 PHP 子站）。
func (p *webFingerprintPlan) allowsURL(domain, rawURL, pocID string) bool {
	if p == nil {
		return true
	}
	prefix := webFingerprintPathPrefix(rawURL)
	if prefix != "/" && p.ApplicableByPath != nil {
		if m, ok := p.ApplicableByPath[webFingerprintPathKey(domain, prefix)]; ok && m != nil {
			if v, ok2 := m[pocID]; ok2 {
				return v
			}
		}
	}
	return p.allows(domain, pocID)
}

func webFingerprintPathKey(domain, prefix string) string {
	return domain + "|" + prefix
}

// webFingerprintPathPrefix 取 URL 的一级目录作为路径画像键：
//
//	/            → /
//	/index.php   → /（文件）
//	/blog/       → /blog/
//	/blog/a.php  → /blog/
//	/api/v1/x    → /api/
func webFingerprintPathPrefix(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "/"
	}
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return "/"
	}
	first := strings.Split(path, "/")[0]
	if first == "" || strings.Contains(first, ".") {
		return "/"
	}
	return "/" + first + "/"
}

// packTotal 返回目标包实际会跑的 POC 数；未开启过滤/未预计算时回退 fallback。
func (p *webFingerprintPlan) packTotal(hash string, fallback int) int {
	if p == nil || p.PackTotalByHash == nil {
		return fallback
	}
	if v, ok := p.PackTotalByHash[hash]; ok {
		return v
	}
	return fallback
}

// webFingerprintMode 读取节点配置并归一化；未知值按 dry-run 处理，避免误关/误开。
func webFingerprintMode() string {
	mode := strings.ToLower(strings.TrimSpace(confType.GConf.Conf.WebFingerprintMode))
	switch mode {
	case webFingerprintModeOff, webFingerprintModeDryRun, webFingerprintModeOn:
		return mode
	default:
		return webFingerprintModeDryRun
	}
}

// webFingerprintModeForTask 任务级设置优先；空串=跟随节点配置。
func webFingerprintModeForTask(task *confType.NewWebScanTaskConfig) string {
	if task != nil {
		mode := strings.ToLower(strings.TrimSpace(task.FingerprintFilterMode))
		switch mode {
		case webFingerprintModeOff, webFingerprintModeDryRun, webFingerprintModeOn:
			return mode
		}
	}
	return webFingerprintMode()
}

// siteLangNormalize 用户指定的网站语言 → 引擎语言 id（2026-10-24）。
// ""/auto/unknown → ""（不干预：自动识别或不过滤）；jsp→java、dotnet/.net→aspx；
// 其余合法值（php/java/aspx/asp/go/python/ruby/node-js...）小写透传；非法值回退 ""。
func siteLangNormalize(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "auto", "unknown":
		return ""
	case "jsp":
		return "java"
	case "dotnet", ".net":
		return "aspx"
	}
	return s
}

// webFingerprintLangCache 任务内"域名 → 确认语言"缓存（2026-10-24）：
// 目录扫描按它过滤语言字典。key=TaskIde，value=domain→lang（多语言取字典序首个，
// 目录字典只需一个主语言口径）；特殊键 webFingerprintSiteLangKey 存用户指定的
// SiteLang（优先于自动识别）。同任务重跑覆盖写；条目随任务数量级增长（小），
// 不做显式回收（TaskRun 同生命周期语义）。
var webFingerprintLangCache sync.Map

// webFingerprintSiteLangKey 缓存内存储用户指定 SiteLang 的特殊键（真实域名不会是它）。
const webFingerprintSiteLangKey = "__site_lang__"

// storeWebFingerprintLangs 记录任务画像语言（SiteLang 指定值优先于自动识别）。
func storeWebFingerprintLangs(taskIde string, siteLang string, profiles map[string]*webfingerprint.Profile) {
	if taskIde == "" {
		return
	}
	langs := make(map[string]string, len(profiles)+1)
	if lang := siteLangNormalize(siteLang); lang != "" {
		langs[webFingerprintSiteLangKey] = lang
	}
	for domain, p := range profiles {
		if p == nil {
			continue
		}
		langs[domain] = webProfileMainLang(p)
	}
	webFingerprintLangCache.Store(taskIde, langs)
}

// WebFingerprintLangOf 目录扫描等模块查询任务内某域名的画像语言（""=未知，不过滤）。
// 用户指定的 SiteLang 优先（全任务统一），否则按域名画像；画像也没识别出则 ""。
func WebFingerprintLangOf(taskIde, domain string) string {
	if taskIde == "" {
		return ""
	}
	v, ok := webFingerprintLangCache.Load(taskIde)
	if !ok {
		return ""
	}
	langs, ok := v.(map[string]string)
	if !ok {
		return ""
	}
	if site := langs[webFingerprintSiteLangKey]; site != "" {
		return site
	}
	return langs[domain]
}

// webProfileMainLang 画像主语言：确认语言取字典序首个（目录字典过滤只需一个口径）。
func webProfileMainLang(p *webfingerprint.Profile) string {
	if p == nil {
		return ""
	}
	best := ""
	for lang, ok := range p.ConfirmedLangs() {
		if ok && (best == "" || lang < best) {
			best = lang
		}
	}
	return best
}

// applySiteLangToProfiles 用户指定的网站语言注入画像（2026-10-24）：
// 指定后**替换**各域名的确认语言集合（用户断言优先于自动识别——选错语言由用户负责，
// GUI 下拉旁的提示已说明），POC 过滤与目录字典过滤据此收敛。
func applySiteLangToProfiles(siteLang string, profiles map[string]*webfingerprint.Profile) {
	lang := siteLangNormalize(siteLang)
	if lang == "" || len(profiles) == 0 {
		return
	}
	for _, p := range profiles {
		if p == nil {
			continue
		}
		p.Lang = map[string]*webfingerprint.Score{
			lang: {Confirmed: true, Value: 999, Rules: []string{"user-specified"}},
		}
	}
}

// webFingerprintActiveProbeForTask 任务级开关优先；nil=跟随节点配置。
func webFingerprintActiveProbeForTask(task *confType.NewWebScanTaskConfig) bool {
	if task != nil && task.FingerprintActiveProbe != nil {
		return *task.FingerprintActiveProbe
	}
	return confType.GConf.Conf.WebFingerprintActiveProbe
}

// runWebFingerprintFilter 构建任务内每个域名的画像，并生成过滤计划。
//
// mode=off 返回 nil；dry-run 返回只含 ApplicableByDomain/Stats 的计划；
// on 额外计算 PackTotalByHash 与 ApplicableWork，供分发循环真实跳过与进度结算。
func runWebFingerprintFilter(
	task confType.NewWebScanTaskConfig,
	packs []confType.HttpCapturedFlow,
	allPocs []confType.VulnFormYaml,
	normalPocs []confType.VulnFormYaml,
	wasmPocs []confType.VulnFormYaml,
	completedPocsMap map[string]bool,
	weightByPocId map[string]int64,
) *webFingerprintPlan {
	mode := webFingerprintModeForTask(&task)
	if mode == webFingerprintModeOff || len(packs) == 0 || len(allPocs) == 0 {
		return nil
	}
	// 2026-10-24：优先用控制器同步下来的指纹库（2.7 万条，含 os/waf/cdn/device 七维），
	// 节点未同步到缓存时回退内置库（旧 136 条）。两套口径的规则结构一致，引擎透明兼容。
	_, syncVocab, syncRules := confType.FingerLibCurrent()
	vocab := syncVocab
	if vocab == nil {
		v, err := webfingerprint.DefaultVocab()
		if err != nil {
			_ = confType.TaskError(task.TaskIde, confType.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.WebFingerprint-04"}, "", err)
			return nil
		}
		vocab = v
	}
	var rules *webfingerprint.RuleSet
	if syncRules != nil {
		rules = confType.FingerLibActiveRules(syncRules)
	} else {
		r, err := webfingerprint.DefaultRules()
		if err != nil {
			_ = confType.TaskError(task.TaskIde, confType.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.WebFingerprint-04"}, "", err)
			return nil
		}
		rules = r
	}

	// 被动样本；先构建一次域名画像，只对证据不足的域名做主动探测（首页/favicon/robots），
	// 探测后再重建画像。主动探测失败不影响后续判定（继续用被动证据）。
	// probeCache 任务级探测响应缓存（2026-10-24）：同 URL 不重复请求、被动已有响应跳过。
	samplesByDomain := collectWebFingerprintSamples(task, packs)
	domainProfiles := buildWebFingerprintProfilesFromSamples(samplesByDomain, rules, vocab)
	if webFingerprintActiveProbeForTask(&task) && webFingerprintProbeOwner(task) {
		probeDomains := make([]string, 0)
		for domain, p := range domainProfiles {
			if webFingerprintNeedsProbe(p) {
				probeDomains = append(probeDomains, domain)
			}
		}
		if len(probeDomains) > 0 {
			sort.Strings(probeDomains)
			probeCache := make(map[string]*webfingerprint.Sample)
			probeWebFingerprintDomains(task, packs, probeDomains, samplesByDomain, probeCache)
			domainProfiles = buildWebFingerprintProfilesFromSamples(samplesByDomain, rules, vocab)
		}
	}
	// 用户指定的网站语言（2026-10-24）：注入（替换）画像确认语言——用户断言优先于自动识别；
	// 同时把"域名→语言"存任务级缓存，目录扫描字典过滤消费（见 privilegeVulnDirBrowse.go）。
	applySiteLangToProfiles(task.SiteLang, domainProfiles)
	storeWebFingerprintLangs(task.TaskIde, task.SiteLang, domainProfiles)
	if len(domainProfiles) == 0 {
		return nil
	}
	// 路径级画像（混合部署）：/blog/ 只包含该目录样本；无确认证据时回退域名画像。
	pathProfiles := buildWebFingerprintProfilesFromSamples(collectWebFingerprintPathSamples(packs), rules, vocab)
	// 异步上报画像：控制器缓存到内存与 log/webFingerprint/，供扫描结果域名详情展示。
	// 上报失败不影响扫描；证据只带规则/技术/来源，不带 Cookie/正文片段。
	// 2026-11-07：追加携带版本证据命中数据包（VersionEvidences），控制器据此给
	// CVE 库版本匹配漏洞填充"版本号到底在哪个报文里匹配到"的请求/响应展示。
	go reportWebFingerprints(task, domainProfiles, packs)
	domains := make([]string, 0, len(domainProfiles))
	for d := range domainProfiles {
		domains = append(domains, d)
	}
	sort.Strings(domains)

	policy := webfingerprint.DefaultPolicy()
	policy.DryRun = mode == webFingerprintModeDryRun
	plan := &webFingerprintPlan{
		ApplicableByDomain: make(map[string]map[string]bool, len(domains)),
		ApplicableByPath:   make(map[string]map[string]bool, len(pathProfiles)),
		On:                 mode == webFingerprintModeOn,
		Stats:              webFingerprintStats{Total: len(allPocs) * len(domains)},
	}

	for _, domain := range domains {
		p := domainProfiles[domain]
		skipMap := make(map[string]bool)
		for _, poc := range allPocs {
			if poc.PrivilegeVuln == 1 {
				plan.Stats.Run++
				continue
			}
			tags := webFingerprintTagsOf(poc)
			d := webfingerprint.Decide(vocab, tags, p, policy)
			switch d.Verdict {
			case webfingerprint.VerdictSkip:
				skipMap[poc.VulnIde] = false
				plan.Stats.Skip++
				switch d.Reason {
				case "lang-mismatch":
					plan.Stats.LangMismatch++
				case "tech-mismatch":
					plan.Stats.TechMismatch++
				case "lang-excluded":
					plan.Stats.Negative++
				}
			case webfingerprint.VerdictRunUntagged:
				plan.Stats.Run++
				plan.Stats.Untagged++
			default:
				plan.Stats.Run++
			}
		}
		if len(skipMap) > 0 {
			plan.ApplicableByDomain[domain] = skipMap
		}
		confType.TaskInfo(task.TaskIde, confType.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.WebFingerprint-01"}, "",
			domain, p.Summary())
	}

	// 路径级判定（混合部署）：只对有确认证据的路径画像建 skip map；无证据的路径回退域名级。
	for key, p := range pathProfiles {
		if !webFingerprintHasConfirmedProfile(p) {
			continue
		}
		skipMap := make(map[string]bool)
		for _, poc := range allPocs {
			if poc.PrivilegeVuln == 1 {
				continue
			}
			if webfingerprint.Decide(vocab, webFingerprintTagsOf(poc), p, policy).Verdict == webfingerprint.VerdictSkip {
				skipMap[poc.VulnIde] = false
			}
		}
		if len(skipMap) > 0 {
			plan.ApplicableByPath[key] = skipMap
		}
	}

	// 在所有目标路径上都被跳过、且不是断点续扫已完成的 POC：报告给控制器，增量历史不记为“已完成”。
	targets := make([]struct{ domain, url string }, 0, len(packs))
	seenTarget := make(map[string]bool, len(packs))
	for _, pack := range packs {
		domain := webFingerprintDomainOf(pack)
		key := webFingerprintPathKey(domain, webFingerprintPathPrefix(pack.URL))
		if seenTarget[key] {
			continue
		}
		seenTarget[key] = true
		targets = append(targets, struct{ domain, url string }{domain, pack.URL})
	}
	for _, poc := range allPocs {
		if poc.PrivilegeVuln == 1 || completedPocsMap[poc.VulnIde] {
			continue
		}
		skippedEverywhere := true
		for _, t := range targets {
			if plan.allowsURL(t.domain, t.url, poc.VulnIde) {
				skippedEverywhere = false
				break
			}
		}
		if skippedEverywhere {
			plan.SkippedPocIDs = append(plan.SkippedPocIDs, poc.VulnIde)
		}
	}

	if mode == webFingerprintModeOn {
		plan.PackTotalByHash, plan.ApplicableWork = buildWebFingerprintPackPlan(packs, normalPocs, wasmPocs, completedPocsMap, weightByPocId, plan)
		confType.TaskInfo(task.TaskIde, confType.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.WebFingerprint-06"}, "",
			task.TaskName, len(domains), plan.Stats.Total, plan.Stats.Run, plan.Stats.Skip,
			plan.Stats.LangMismatch, plan.Stats.TechMismatch, plan.Stats.Negative, plan.Stats.Untagged)
	} else {
		confType.TaskInfo(task.TaskIde, confType.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.WebFingerprint-02"}, "",
			task.TaskName, strings.Join(domains, ","), plan.Stats.Total, plan.Stats.Run, plan.Stats.Skip,
			plan.Stats.LangMismatch, plan.Stats.TechMismatch, plan.Stats.Negative, plan.Stats.Untagged)
	}
	return plan
}

// buildWebFingerprintPackPlan 按真实分发口径统计每个目标包的适用 POC 数与工作量。
//
// 必须与 ForTaskStart 的分发条件保持一致：
//   - normal POC：completed / 静态资源跳过 / 指纹不适用 → 不计；
//   - 目标包转换用 ConvertPackByDepthForPoc（yaml single-dir 不裂变、go/wasm 与特权裂变）；
//   - 同一 POC 对同一 targetHash 只计一次（与 localProcessedHistory 一致）；
//   - wasm POC：runWasmBatchScan 直接按原始包跑，不做 TestDepth 转换。
func buildWebFingerprintPackPlan(
	packs []confType.HttpCapturedFlow,
	normalPocs []confType.VulnFormYaml,
	wasmPocs []confType.VulnFormYaml,
	completedPocsMap map[string]bool,
	weightByPocId map[string]int64,
	plan *webFingerprintPlan,
) (map[string]int, int64) {
	packTotal := make(map[string]int)
	seenByPoc := make(map[string]map[string]bool)
	var work int64
	weightOf := func(poc confType.VulnFormYaml) int64 {
		if w, ok := weightByPocId[poc.VulnIde]; ok && w > 0 {
			return w
		}
		return 1
	}
	seen := func(pocID, hash string) bool {
		m := seenByPoc[pocID]
		if m == nil {
			m = make(map[string]bool)
			seenByPoc[pocID] = m
		}
		if m[hash] {
			return true
		}
		m[hash] = true
		return false
	}

	for _, httpPack := range packs {
		domain := webFingerprintDomainOf(httpPack)
		for _, poc := range normalPocs {
			if completedPocsMap[poc.VulnIde] {
				continue
			}
			if ShouldSkipStaticResourceTarget(poc, httpPack.URL) {
				continue
			}
			for _, targetPack := range ConvertPackByDepthForPoc(httpPack, poc) {
				if !plan.allowsURL(domain, targetPack.URL, poc.VulnIde) {
					continue
				}
				hash := T.CalcRequestPackHash(targetPack.Method, targetPack.URL,
					common.ParseHeaders(T.ToStr(targetPack.RequestHeadersRaw)), targetPack.RequestBody)
				if seen(poc.VulnIde, hash) {
					continue
				}
				packTotal[hash]++
				work += weightOf(poc)
			}
		}
		// wasm 批量执行按原始包跑（runWasmBatchScan 不做 TestDepth 转换，也不检查 completedPocsMap）。
		for _, poc := range wasmPocs {
			if strings.TrimSpace(poc.WasmDirPath) == "" {
				continue
			}
			if !plan.allowsURL(domain, httpPack.URL, poc.VulnIde) {
				continue
			}
			hash := T.CalcRequestPackHash(httpPack.Method, httpPack.URL,
				common.ParseHeaders(T.ToStr(httpPack.RequestHeadersRaw)), httpPack.RequestBody)
			if seen(poc.VulnIde, hash) {
				continue
			}
			packTotal[hash]++
			work += weightOf(poc)
		}
	}
	return packTotal, work
}

// collectWebFingerprintPathSamples 按域名 + 一级目录聚合样本（每个路径最多 8 条）。
// 只收一级目录非根路径的样本；根路径由域名画像覆盖。
func collectWebFingerprintPathSamples(packs []confType.HttpCapturedFlow) map[string][]webfingerprint.Sample {
	out := make(map[string][]webfingerprint.Sample)
	seen := make(map[string]bool)
	for _, flow := range packs {
		domain := webFingerprintDomainOf(flow)
		if domain == "" {
			continue
		}
		prefix := webFingerprintPathPrefix(flow.URL)
		if prefix == "/" {
			continue
		}
		key := webFingerprintPathKey(domain, prefix)
		if len(out[key]) >= webFingerprintMaxSamplesPerDomain {
			continue
		}
		if len(flow.ResponseBody) == 0 && strings.TrimSpace(flow.ResponseHeadersRaw) == "" {
			continue
		}
		if seen[key+"\x00"+flow.IdeTraffic] {
			continue
		}
		seen[key+"\x00"+flow.IdeTraffic] = true
		out[key] = append(out[key], webFingerprintSampleOf(flow))
	}
	return out
}

func webFingerprintHasConfirmedProfile(p *webfingerprint.Profile) bool {
	if p == nil {
		return false
	}
	return len(p.ConfirmedLangs()) > 0 || len(p.ConfirmedApps()) > 0 || len(p.ConfirmedServers()) > 0
}

// collectWebFingerprintSamples 按域名聚合被动样本（每个域名最多 8 条，优先 HTML/JSON/XML）。
// 2026-10-24：**无任何响应体的目标包**（手动添加的 URL 从未发起请求）也登记域名占位——
// 否则该域名不进 samplesByDomain → 画像循环里没有它 → 主动探测永远不会覆盖手动 URL
// （用户报障："从头到尾没发过请求的 URL 指纹识别失败"）。空样本列表在
// buildWebFingerprintProfilesFromSamples 里生成空画像，needsProbe 命中后由主动探测补齐。
func collectWebFingerprintSamples(task confType.NewWebScanTaskConfig, packs []confType.HttpCapturedFlow) map[string][]webfingerprint.Sample {
	_ = task
	samplesByDomain := make(map[string][]webfingerprint.Sample)
	seenPreferred := make(map[string]bool)
	registerDomain := func(domain string) {
		if domain == "" {
			return
		}
		if _, ok := samplesByDomain[domain]; !ok {
			samplesByDomain[domain] = nil // 占位：空样本 → 空画像 → 主动探测候选
		}
	}
	for _, flow := range packs {
		registerDomain(webFingerprintDomainOf(flow))
	}
	for _, pass := range []bool{true, false} {
		for _, flow := range packs {
			domain := webFingerprintDomainOf(flow)
			if domain == "" {
				continue
			}
			if len(samplesByDomain[domain]) >= webFingerprintMaxSamplesPerDomain {
				continue
			}
			preferred := webFingerprintPreferredSample(flow)
			if pass && !preferred {
				continue
			}
			if !pass && preferred {
				continue
			}
			if !pass {
				key := domain + "\x00" + flow.IdeTraffic
				if seenPreferred[key] {
					continue
				}
				seenPreferred[key] = true
			}
			if len(flow.ResponseBody) == 0 && strings.TrimSpace(flow.ResponseHeadersRaw) == "" {
				continue
			}
			samplesByDomain[domain] = append(samplesByDomain[domain], webFingerprintSampleOf(flow))
		}
	}
	return samplesByDomain
}

func buildWebFingerprintProfilesFromSamples(samplesByDomain map[string][]webfingerprint.Sample, rules *webfingerprint.RuleSet, vocab *webfingerprint.Vocab) map[string]*webfingerprint.Profile {
	profiles := make(map[string]*webfingerprint.Profile, len(samplesByDomain))
	for domain, samples := range samplesByDomain {
		// 空样本（手动 URL 占位）也生成空画像：ConfirmedLangs/ConfirmedApps 均空 →
		// webFingerprintNeedsProbe 为真 → 主动探测阶段覆盖（2026-10-24）。
		profiles[domain] = webfingerprint.BuildProfile(domain, samples, rules, vocab)
	}
	return profiles
}

func webFingerprintSampleOf(flow confType.HttpCapturedFlow) webfingerprint.Sample {
	return webfingerprint.Sample{
		URL:               flow.URL,
		StatusCode:        flow.StatusCode,
		HeaderText:        flow.ResponseHeadersRaw,
		RequestHeaderText: string(flow.RequestHeadersRaw),
		ContentType:       flow.ResMIME,
		Title:             flow.Title,
		Body:              flow.ResponseBody,
	}
}

func webFingerprintDomainOf(flow confType.HttpCapturedFlow) string {
	if d := strings.TrimSpace(flow.Domain); d != "" {
		return d
	}
	return webFingerprintDomainFromURL(flow.URL)
}

func webFingerprintPreferredSample(flow confType.HttpCapturedFlow) bool {
	mime := strings.ToLower(strings.TrimSpace(flow.ResMIME))
	return strings.Contains(mime, "text/html") ||
		strings.Contains(mime, "application/xhtml") ||
		strings.Contains(mime, "application/json") ||
		strings.Contains(mime, "xml")
}

func webFingerprintTagsOf(poc confType.VulnFormYaml) webfingerprint.Tags {
	return webfingerprint.Tags{
		Lang:   poc.Lang,
		Tech:   poc.Tech,
		Tags:   poc.Tags,
		Status: poc.TagStatus,
		Source: poc.TagSource,
	}
}

// reportWebFingerprints 把已确认的站点画像异步上报控制器（2026-10-22 第二阶段）。
// 2026-11-07：入参追加 packs（本任务全部抓包），逐域名把"带版本号的证据"展开为
// VersionEvidences 并附上版本号命中的抓包（≤100 条），供控制器给 CVE 库版本匹配漏洞
// 填充请求/响应展示与命中高亮。
func reportWebFingerprints(task confType.NewWebScanTaskConfig, profiles map[string]*webfingerprint.Profile, packs []confType.HttpCapturedFlow) {
	domains := make([]string, 0, len(profiles))
	for d := range profiles {
		domains = append(domains, d)
	}
	sort.Strings(domains)
	report := confType.WebFingerprintReport{
		TaskIde:  task.TaskIde,
		NodeUUID: confType.GConf.UUID,
		Domains:  make([]confType.DomainFingerprint, 0, len(domains)),
	}
	for _, domain := range domains {
		p := profiles[domain]
		if p == nil {
			continue
		}
		// 空画像（手动 URL 占位且主动探测也没拿到证据）不上报——避免控制器画像缓存里
		// 堆积"什么都没识别出来"的域名记录（2026-10-24）。
		if !webFingerprintHasConfirmedProfile(p) {
			continue
		}
		item := confType.DomainFingerprint{
			Domain:    domain,
			Lang:      confirmedKeys(p.ConfirmedLangs()),
			Apps:      confirmedKeys(p.ConfirmedApps()),
			Servers:   confirmedKeys(p.ConfirmedServers()),
			Oses:      confirmedScoreKeys(p.Oses), // 2026-10-24 七维扩容
			Wafs:      confirmedScoreKeys(p.Wafs),
			Cdns:      confirmedScoreKeys(p.Cdns),
			Devices:   confirmedScoreKeys(p.Devices),
			Coverage:  p.Coverage,
			UpdatedAt: p.UpdatedAt.Unix(),
		}
		// 版本证据报文的整份上报共享预算（多域名场景防止把控制器反 DoS 上限撑爆：
		// 耗尽后只停报文采集，Evidence 行（含 ver=）照常上报，CVE 匹配不受影响）
		reportBudget := int64(cveLibVerReportBudgetMax)
		for _, e := range p.Evidence {
			if len(item.Evidence) >= 20 {
				break
			}
			line := fmt.Sprintf("rule=%s tech=%s source=%s", e.RuleID, e.Tech, e.Source)
			// 2026-10-26 CVE 库匹配（Web 侧）：server/app 维度证据顺带携带版本号（ver=）。
			// 版本号来自 Server 头等公开信息，非 Cookie/正文片段，脱敏原则不破坏；
			// 旧控制器不识别 ver= 自动忽略，新控制器用它查本地 CVE 库（缺 ver 安全降级不匹配）。
			ver := webFingerprintVersionOf(e.Tech, e.Matched)
			if ver != "" {
				line += " ver=" + ver
			}
			item.Evidence = append(item.Evidence, line)
			// 2026-11-07：版本证据展开——同一（tech,version）只留一条（多个规则命中同一
			// 版本时 Matched 原文取首条），并从本任务抓包里收集版本号命中的请求/响应。
			if ver != "" {
				if ev := buildVersionEvidence(domain, e, ver, packs, &reportBudget); ev != nil {
					item.VersionEvidences = append(item.VersionEvidences, *ev)
				}
			}
		}
		report.Domains = append(report.Domains, item)
	}
	if len(report.Domains) == 0 {
		return
	}
	if confType.Call.SendTcpDataJson == nil { // 单测/未初始化连接时直接跳过
		return
	}
	_ = confType.Call.SendTcpDataJson(nil, "scan", "WebFingerprintReport", "", "", "WebFingerprintReport", report)
}

// reWebFingerprintVersion 证据片段里技术名后的版本号（"nginx/1.18.0" / "Apache Tomcat/7.0.109" 的 "7.0.109"；
// 容忍 1-4 个数字段与其后的发行后缀，如 "8.2p1" / "1.18.0-ubuntu"——控制器侧再做保守清洗）。
var reWebFingerprintVersion = regexp.MustCompile(`^v?(\d+(?:\.\d+){0,3}(?:[._+-][0-9A-Za-z]+)*)`)

// webFingerprintVersionOf 从证据命中原文里抠出技术名紧邻的版本号；抠不出返回空（保守）。
// 只在技术名出现处向后取（"nginx/1.18.0"），不做全文乱猜，避免把路径/日期误当版本。
func webFingerprintVersionOf(tech, matched string) string {
	tech = strings.TrimSpace(strings.ToLower(tech))
	matched = strings.TrimSpace(matched)
	if tech == "" || matched == "" || len(matched) > 200 {
		return ""
	}
	idx := strings.Index(strings.ToLower(matched), tech)
	if idx < 0 {
		return ""
	}
	rest := strings.TrimLeft(matched[idx+len(tech):], "/: 	-")
	if m := reWebFingerprintVersion.FindStringSubmatch(rest); m != nil {
		if strings.Count(m[1], ".") > 0 || len(m[1]) > 1 {
			return m[1]
		}
	}
	return ""
}

// ============================================================
// 版本证据命中数据包（2026-11-07，CVE 库 Web 版本匹配配套）
// ============================================================
// 用户口径：CVE 库版本匹配漏洞的详情里，请求/响应数据包框不应是空白——要能看出
// "这个版本号到底是在哪个报文里匹配到的"。节点在这里从本任务抓包中收集**包含该版本
// 号字符串**的报文（原始文本，非 hex），随 WebFingerprintReport 上报；每个组件版本
// 最多 100 条（超出取前 100），单包请求 8KB / 响应 16KB 截断、每域名总字节预算封顶，
// 防止大响应把上报帧撑爆。
const (
	cveLibVerPacketsMax      = 100             // 每个（组件,版本）的命中数据包上限（用户口径：超过显示前 100 个）
	cveLibVerPacketReqMax    = 8 * 1024        // 单包请求报文截断（字节）
	cveLibVerPacketRespMax   = 16 * 1024       // 单包响应报文截断（字节）
	cveLibVerDomainBudgetMax = 3 * 1024 * 1024 // 每域名版本证据报文总字节预算（防撑爆上报帧）
	cveLibVerReportBudgetMax = 8 * 1024 * 1024 // 整份上报的版本证据报文总预算（HandleWebFingerprintReport 反 DoS 上限 20MB，留余量给画像本体）
)

// buildVersionEvidence 一条带版本号的画像证据 → VersionEvidence（含命中数据包）。
// 数据包口径：该域名下请求头/请求体/响应头/响应体任意一处包含版本号字符串的抓包，
// 按抓包顺序取前 cveLibVerPacketsMax 条；该版本从未出现在任何报文里（理论上不会——
// 版本号本身就来自报文）则返回 nil。budget 为整份上报共享的剩余字节预算（报告级，
// 多域名超预算时后续证据只带 Evidence 行不带报文——CVE 匹配不受影响，仅缺报文展示）。
func buildVersionEvidence(domain string, e webfingerprint.Evidence, ver string, packs []confType.HttpCapturedFlow, budget *int64) *confType.VersionEvidence {
	needle := []byte(ver)
	ev := &confType.VersionEvidence{
		Tech:    e.Tech,
		Version: ver,
		Matched: truncateVerPacketText(e.Matched, 512),
		Source:  e.Source,
	}
	domainBudget := cveLibVerDomainBudgetMax
	for i := range packs {
		flow := &packs[i]
		if webFingerprintDomainOf(*flow) != domain {
			continue
		}
		if !bytes.Contains(flow.RequestHeadersRaw, needle) &&
			!bytes.Contains(flow.RequestBody, needle) &&
			!bytes.Contains([]byte(flow.ResponseHeadersRaw), needle) &&
			!bytes.Contains(flow.ResponseBody, needle) {
			continue
		}
		req := truncateVerPacketText(webFingerprintRawRequestOf(flow), cveLibVerPacketReqMax)
		resp := truncateVerPacketText(webFingerprintRawResponseOf(flow), cveLibVerPacketRespMax)
		if req == "" && resp == "" {
			continue
		}
		cost := len(req) + len(resp)
		// 报告级预算优先：整份上报撑不得（控制器反 DoS 20MB），耗尽即全局停止采集
		if budget != nil {
			if *budget <= 0 {
				break
			}
			c64 := int64(cost)
			if c64 > *budget {
				c64 = *budget
			}
			*budget -= c64
		}
		domainBudget -= cost
		ev.Requests = append(ev.Requests, confType.RequestData{
			RequestID:    confType.UUID("pkt-"),
			Index:        len(ev.Requests),
			RequestData:  req,
			ResponseData: resp,
		})
		if len(ev.Requests) >= cveLibVerPacketsMax || domainBudget <= 0 {
			break
		}
	}
	if len(ev.Requests) == 0 {
		return nil
	}
	return ev
}

// webFingerprintRawRequestOf 抓包 → 原始请求报文文本（请求行 + Host + 协议头 + 空行 + Body）。
// 与 scanner.go buildRawRequestText 同格式，只是数据源是被动抓包（HttpCapturedFlow）。
func webFingerprintRawRequestOf(flow *confType.HttpCapturedFlow) string {
	method := strings.TrimSpace(flow.Method)
	if method == "" {
		method = "GET"
	}
	reqURI := "/"
	if u, err := url.Parse(strings.TrimSpace(flow.URL)); err == nil {
		if r := u.RequestURI(); r != "" {
			reqURI = r
		}
	}
	var sb strings.Builder
	sb.WriteString(method + " " + reqURI + " HTTP/1.1\r\n")
	if host := webFingerprintDomainFromURL(flow.URL); host != "" {
		sb.WriteString("Host: " + host + "\r\n")
	}
	if len(flow.RequestHeadersRaw) > 0 {
		sb.Write(flow.RequestHeadersRaw)
		if !bytes.HasSuffix(flow.RequestHeadersRaw, []byte("\n")) {
			sb.WriteByte('\n')
		}
	}
	sb.WriteString("\r\n")
	if len(flow.RequestBody) > 0 {
		sb.Write(flow.RequestBody)
	}
	return sb.String()
}

// webFingerprintRawResponseOf 抓包 → 原始响应报文文本（状态行 + 协议头 + 空行 + Body）。
// ResponseHeadersRaw 是协议头原文（不含状态行），状态行按 StatusCode 重建。
func webFingerprintRawResponseOf(flow *confType.HttpCapturedFlow) string {
	var sb strings.Builder
	if flow.StatusCode > 0 {
		sb.WriteString(fmt.Sprintf("HTTP/1.1 %d\r\n", flow.StatusCode))
	}
	if strings.TrimSpace(flow.ResponseHeadersRaw) != "" {
		sb.WriteString(flow.ResponseHeadersRaw)
		if !strings.HasSuffix(flow.ResponseHeadersRaw, "\n") {
			sb.WriteByte('\n')
		}
	}
	sb.WriteString("\r\n")
	if len(flow.ResponseBody) > 0 {
		sb.Write(flow.ResponseBody)
	}
	return sb.String()
}

// truncateVerPacketText 按字节截断报文文本（防止单包超大撑爆上报帧；截断在字节边界，
// 多字节字符尾部可能残缺——报文查看器按编码解码时可容忍）。
func truncateVerPacketText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max]
}

// ============================================================
// CVE 库版本匹配漏洞复检（2026-11-07）：Web 侧重新探测版本
// ============================================================
// 用户口径：版本匹配类漏洞（VulnID=vuln-cvelib）点"验证漏洞"此前报
// "POC已从漏洞库删除"——该类漏洞本就不在 POC 库里（是本地 CVE 库按版本区间匹配出来的），
// 验证语义改为"重新探测目标、识别当前版本"。节点只负责重新探测并回传组件→版本观测值
// （节点没有 CVE 库），最终"仍在/已修复/无法确认"由控制器重跑 MatchHostCve 判定。

// WebCveLibRecheck 对单个目标域名重新做一次轻量指纹探测，返回 组件名→当前版本 观测值。
// 探测路径与主动指纹探测同口径（/ + /favicon.ico + /robots.txt），全部失败（目标不可达）
// 返回空 map——调用方据此回"无法确认"，绝不误标"已修复"。
func WebCveLibRecheck(taskIde, domain, proxy string, timeout int) map[string]string {
	observed, _ := WebCveLibRecheckPackets(taskIde, domain, proxy, timeout)
	return observed
}

// WebCveLibRecheckPackets Web 版本复检（带数据包采集，2026-11-07 验证数据包需求）：
// 与 WebCveLibRecheck 同链路，探测的每个 HTTP 请求/响应（原文报文）攒进数据包列表
// （上限 5 包）——随验证结果回传，GUI 漏洞详情"验证漏洞数据包"下拉展示。
func WebCveLibRecheckPackets(taskIde, domain, proxy string, timeout int) (map[string]string, []confType.RequestData) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return nil, nil
	}
	if !strings.Contains(domain, "://") {
		domain = "http://" + domain
	}
	base := strings.TrimSuffix(domain, "/")
	if timeout <= 0 || timeout > webFingerprintProbeTimeout {
		timeout = webFingerprintProbeTimeout
	}
	packets := make([]confType.RequestData, 0, 3)

	// 词表/规则库与任务扫描同源：优先控制器同步下来的指纹库，未同步到缓存回退内置库
	_, syncVocab, syncRules := confType.FingerLibCurrent()
	vocab := syncVocab
	if vocab == nil {
		v, err := webfingerprint.DefaultVocab()
		if err != nil {
			return nil, nil
		}
		vocab = v
	}
	var rules *webfingerprint.RuleSet
	if syncRules != nil {
		rules = confType.FingerLibActiveRules(syncRules)
	} else {
		r, err := webfingerprint.DefaultRules()
		if err != nil {
			return nil, nil
		}
		rules = r
	}

	// 复检请求不带原任务 Cookie（画像规则不依赖登录态；带过期 Cookie 反而可能干扰）
	samples := make([]webfingerprint.Sample, 0, 3)
	for _, p := range []string{"", "/favicon.ico", "/robots.txt"} {
		target := base + p
		req := T.ToHttpRequest(target, "GET", nil, "", "", true, proxy, timeout, webFingerprintProbeMaxBody, true)
		err, resp := T.HttpUrlStruct(req)
		if err != nil || resp == nil {
			continue
		}
		// HTTP 收发报文进数据包列表（原文文本，Protocol 空 = HTTP；上限 5 包）
		if len(packets) < 5 {
			packets = append(packets, confType.RequestData{
				RequestID:    confType.UUID("pkt-"),
				Index:        len(packets),
				RequestData:  truncateVerifyPktText(buildRecheckRequestText(target), 16*1024),
				ResponseData: truncateVerifyPktText(buildRecheckResponseText(resp), 32*1024),
			})
		}
		samples = append(samples, webfingerprint.Sample{
			URL:               target,
			StatusCode:        resp.StatusCode,
			HeaderText:        resp.RawHeaders,
			RequestHeaderText: "",
			ContentType:       firstHeaderValue(resp.Headers, "Content-Type"),
			Body:              resp.Body,
		})
	}
	if len(samples) == 0 {
		return nil, nil
	}
	profile := webfingerprint.BuildProfile(domain, samples, rules, vocab)
	observed := make(map[string]string)
	for _, e := range profile.Evidence {
		ver := webFingerprintVersionOf(e.Tech, e.Matched)
		if ver == "" {
			continue
		}
		tech := strings.ToLower(strings.TrimSpace(e.Tech))
		if _, ok := observed[tech]; !ok {
			observed[tech] = ver
		}
	}
	return observed, packets
}

// buildRecheckRequestText 复检请求的原文报文（GET target HTTP/1.1 + Host）。
func buildRecheckRequestText(target string) string {
	u, err := url.Parse(target)
	reqURI := "/"
	if err == nil && u.RequestURI() != "" {
		reqURI = u.RequestURI()
	}
	host := ""
	if err == nil {
		host = u.Host
	}
	var sb strings.Builder
	sb.WriteString("GET " + reqURI + " HTTP/1.1" + CRLF)
	if host != "" {
		sb.WriteString("Host: " + host + CRLF)
	}
	sb.WriteString("User-Agent: TestSecScan-Fingerprint" + CRLF + CRLF)
	return sb.String()
}

// CRLF 复检报文的行分隔符（避免源码内嵌转义歧义）。
const CRLF = "\r\n"

// buildRecheckResponseText 复检响应的原文报文（状态行 + 头 + 体）。
func buildRecheckResponseText(resp *T.HttpResponse) string {
	if resp == nil {
		return ""
	}
	var sb strings.Builder
	line := strings.TrimRight(resp.StatusLine, CRLF)
	if line == "" {
		line = fmt.Sprintf("HTTP/1.1 %d", resp.StatusCode)
	}
	sb.WriteString(line + CRLF)
	if resp.RawHeaders != "" {
		sb.WriteString(resp.RawHeaders)
		if !strings.HasSuffix(resp.RawHeaders, "\n") {
			sb.WriteString("\n")
		}
	}
	sb.WriteString(CRLF)
	sb.Write(resp.Body)
	return sb.String()
}

// truncateVerifyPktText 验证数据包文本截断（防超长撑爆验证结果）。
func truncateVerifyPktText(s string, max int) string {
	if max > 0 && len(s) > max {
		return s[:max]
	}
	return s
}

// confirmedScoreKeys 取 Score 表中已确认技术的稳定排序清单（2026-10-24 七维上报用）。
func confirmedScoreKeys(m map[string]*webfingerprint.Score) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v != nil && v.Confirmed {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func confirmedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
