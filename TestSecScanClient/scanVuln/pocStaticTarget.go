package scanVuln

import (
	"net/url"
	"strings"
	"sync"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================================
// 目录/资源探测的任务级去重缓存与门禁（2026-10-20，见 CLAUDE.md 3.692；2026-11-07 增域名单趟门禁）
// ============================================================================
//
// 用户报障（原文）："用户选择 600 个数据包扫描一晚上都未能完成扫描"，
// 并指出 "vuln-000005 可以同时和 vuln-000004 一起检测，就是没有必要再重新遍历访问一遍目录，节省请求次数"。
//
// 以下缓存/门禁各自解决一处**真实存在的重复请求**（都用"是否已探测/已判定"这种可证明等价的口径，不做猜测性跳过）：
//
//  1. dirProbeCache —— 目录字典探测去重：键 = 漏洞ID + 方法 + URL + 认证上下文。
//     为什么会有重复：目录字典探测（vuln-000004 / vuln-000016）是**按数据包**触发的
//     （生产者：`for httpPack { for poc { ... } }`），而 600 个数据包会裁剪出**大量相同的基础目录**
//     （同一个 `/api/v2/` 下几十个接口 → 每个都去把同一份目录字典跑一遍）。
//     键里带漏洞ID：不同检测器对同一响应各判各的（vuln-000004 判目录列表、vuln-000016 判状态码），
//     跨检测器共用会漏报，所以只在"同一检测器 + 同一 URL + 同一认证"维度去重。
//     键里带认证上下文：Cookie/Authorization 不同 ⇒ 同一 URL 的响应可能不同（登录态看到的目录列表不一样），
//     不能只按 URL 去重。
//
//  2. s3CheckedCache —— S3 检查去重：键 = 方法 + URL + 认证上下文（**不含漏洞ID**）。
//     为什么可以跨检测器共用：S3 判定 `checkS3ForResponse(req, resp)` 是**响应体 + 模板**的函数，
//     而目录浏览的每一次探测都会顺带跑一遍它（这是既有的"全局集成"设计）。
//     因此 vuln-000005 自己的基础路径遍历里，凡是"目录浏览已经探测并检查过"的 URL 直接跳过，不再重发请求；
//     目录浏览**没**探测过的裸目录 URL（字典只访问 `目录 + 字典项`，从不访问目录本身）仍照常探测，不丢覆盖面。
//
//  3. domainDirScanCache / domainDirScanCtxCount —— 目录扫描"域名单趟门禁"（2026-11-07）：
//     2026-11-07 用户报障勾选 200 多个数据包任务总请求数 200 万~500 万，主放大源即字典探测的
//     per-URL 缓存被**多认证上下文**打穿（9637 条字典 × 200 种 Cookie ≈ 193 万）——键里带认证
//     上下文在"每个包一种 Cookie"的场景下等于没有去重。门禁在更上层收口：同（漏洞×域名×上下文）
//     只跑第一趟、每（漏洞×域名）的上下文数封顶 DirScanMaxAuthContexts，与用户期望
//     "目录扫描每个域名默认就扫描一次"对齐（默认模板 ScanMode=webRoot 本就只打网站根）。
//
// 并发：缓存只做"加速"，不承担正确性 —— 同一 URL 被两个工作协程同时探测时会各发一次（幂等，结果相同），
// 这是刻意取舍：加锁只保护 map，不用锁把探测串行化（那会把扫描速度拖死）。
//
// 生命周期：进程级 map，按 TaskIde 分桶；任务开始时 `ResetProbeCaches` 清一次该任务的桶，
// 之后随任务存活（任务结束的桶在下一次同名任务开始或进程退出时释放）。
var (
	dirProbeCache = struct {
		sync.RWMutex
		m map[string]map[string]bool // TaskIde -> probeKey -> true
	}{m: make(map[string]map[string]bool)}

	s3CheckedCache = struct {
		sync.RWMutex
		m map[string]map[string]bool // TaskIde -> probeKey -> true
	}{m: make(map[string]map[string]bool)}

	// domainDirScanCache / domainDirScanCtxCount —— 目录扫描"域名单趟门禁"（2026-11-07）。
	//
	// 背景（用户报障口径）：勾选 200 多个数据包建 Web 任务，总请求数动辄 200 万~500 万。
	// 主放大源是目录字典探测（vuln-000016/000004，TestDepth=single-dir）：200 个包会被派发侧
	// 裂变成几百个扫描单元，旧实现每个单元都完整跑一遍 9637 条字典的"URL+认证"循环——
	// per-URL 缓存键里带认证上下文（Cookie/Authorization），200 个不同 Cookie 的包就把缓存
	// 打穿成 9637×200 ≈ 193 万真实请求。
	// 门禁口径（用户需求）：**目录扫描每个域名默认就扫描一次**——同（漏洞×域名×认证上下文）
	// 只允许第一趟执行字典探测；同（漏洞×域名）的认证上下文数达到 DirScanMaxAuthContexts
	// 后，其余单元整体跳过（连模板解析/字典构建都不做）。Cookie 多样性不再线性放大请求量。
	domainDirScanCache = struct {
		sync.RWMutex
		m map[string]map[string]bool // TaskIde -> (vulnIde|domain|authCtx) -> true
	}{m: make(map[string]map[string]bool)}

	domainDirScanCtxCount = struct {
		sync.RWMutex
		m map[string]map[string]int // TaskIde -> (vulnIde|domain) -> 已执行的认证上下文数
	}{m: make(map[string]map[string]int)}
)

// DirScanMaxAuthContexts 目录字典探测每（漏洞×域名）最多使用的认证上下文数。
// 第 1 个 = 最先到达的单元（通常是主会话）；其后的不同 Cookie/Authorization 单元在达到上限后跳过。
// 取值 2：主上下文 + 1 个备用认证上下文（登录态目录可见性差异的代表性已够，再多纯属请求量放大）。
const DirScanMaxAuthContexts = 2

// DirScanUnitAllowed 目录扫描探测的"域名单趟门禁"：返回 true 表示本单元应执行字典探测，
// false 表示同域名已有更早的单元执行过（或认证上下文超出上限），调用方应整体跳过本单元。
// 并发口径与 dirProbeCache 一致：只做加速不承担正确性（两单元同时通过门禁会各跑一次，幂等）。
func DirScanUnitAllowed(taskIde, vulnIde, domain, authCtx string) bool {
	if taskIde == "" || domain == "" {
		return true
	}
	groupKey := vulnIde + "|" + domain
	unitKey := groupKey + "|" + authCtx

	domainDirScanCache.Lock()
	inner := domainDirScanCache.m[taskIde]
	if inner == nil {
		inner = make(map[string]bool)
		domainDirScanCache.m[taskIde] = inner
	}
	if inner[unitKey] {
		domainDirScanCache.Unlock()
		return false // 同域名同认证上下文已有更早单元执行过
	}
	inner[unitKey] = true
	domainDirScanCache.Unlock()

	domainDirScanCtxCount.Lock()
	cinner := domainDirScanCtxCount.m[taskIde]
	if cinner == nil {
		cinner = make(map[string]int)
		domainDirScanCtxCount.m[taskIde] = cinner
	}
	if cinner[groupKey] >= DirScanMaxAuthContexts {
		domainDirScanCtxCount.Unlock()
		return false // 认证上下文已达上限：Cookie 多样性不再放大字典探测
	}
	cinner[groupKey]++
	domainDirScanCtxCount.Unlock()
	return true
}

// ResetProbeCaches 清掉某个任务的探测缓存（任务开始时调用）。
//
// 为什么按任务清：缓存的语义是"本任务内已经探测过"，带 Cookie 的任务跨任务复用同一 URL 也不该互相影响。
func ResetProbeCaches(taskIde string) {
	if taskIde == "" {
		return
	}
	dirProbeCache.Lock()
	delete(dirProbeCache.m, taskIde)
	dirProbeCache.Unlock()
	s3CheckedCache.Lock()
	delete(s3CheckedCache.m, taskIde)
	s3CheckedCache.Unlock()
	domainDirScanCache.Lock()
	delete(domainDirScanCache.m, taskIde)
	domainDirScanCache.Unlock()
	domainDirScanCtxCount.Lock()
	delete(domainDirScanCtxCount.m, taskIde)
	domainDirScanCtxCount.Unlock()
}

// authContextFingerprint 认证上下文指纹：Cookie + Authorization/Proxy-Authorization 头。
//
// 只取这几个头（而不是整份头）：请求头里的 Host/UA/Accept 等对"目录能不能列出、S3 桶是否公开"没有影响，
// 把它们算进键会让本该合并的探测全部拆开、缓存形同虚设。
func authContextFingerprint(headers map[string]string) string {
	cookie := ""
	auth := ""
	for k, v := range headers {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "cookie":
			cookie = v
		case "authorization", "proxy-authorization":
			auth += v + ";"
		}
	}
	if cookie == "" && auth == "" {
		return "-"
	}
	return cookie + "|" + auth
}

// probeKey 构造探测缓存的键：方法 + URL + 认证上下文（dirKey 为真时再带上漏洞ID）。
func probeKey(vulnIde, method, rawURL string, headers map[string]string, withVuln bool) string {
	var b strings.Builder
	if withVuln {
		b.WriteString(vulnIde)
		b.WriteByte('|')
	}
	b.WriteString(strings.ToUpper(strings.TrimSpace(method)))
	b.WriteByte('|')
	b.WriteString(strings.TrimSpace(rawURL))
	b.WriteByte('|')
	b.WriteString(authContextFingerprint(headers))
	return b.String()
}

// markProbed 记录"已探测/已判定"，返回 false 表示**之前已经记录过**（调用方应跳过本次请求）。
func markProbed(cache *struct {
	sync.RWMutex
	m map[string]map[string]bool
}, taskIde, key string) bool {
	if taskIde == "" || key == "" {
		return true // 无任务号（理论上不会）：不做缓存，按"没记录过"处理，绝不能因为缓存把扫描停了
	}
	cache.Lock()
	defer cache.Unlock()
	inner, ok := cache.m[taskIde]
	if !ok {
		inner = make(map[string]bool)
		cache.m[taskIde] = inner
	}
	if inner[key] {
		return false
	}
	inner[key] = true
	return true
}

// DirProbeAlreadyDone 目录字典探测去重：同一（漏洞 + 方法 + URL + 认证）是否已探测过。
func DirProbeAlreadyDone(taskIde, vulnIde, method, rawURL string, headers map[string]string) bool {
	key := probeKey(vulnIde, method, rawURL, headers, true)
	return !markProbed(&dirProbeCache, taskIde, key)
}

// S3CheckAlreadyDone S3 检查去重：同一（方法 + URL + 认证）的 S3 判定是否已跑过（任何检测器跑的都算）。
func S3CheckAlreadyDone(taskIde, method, rawURL string, headers map[string]string) bool {
	key := probeKey("", method, rawURL, headers, false)
	return !markProbed(&s3CheckedCache, taskIde, key)
}

// PocStaticTargetStats 资源文件目标跳过统计（供任务级汇总日志）
type PocStaticTargetStats struct {
	ResourcePacks int // 被判为静态资源的数据包数（去重后的 URL 数）
	PocPairs      int // 因此跳过的「数据包 × 漏洞」组合数
}

// ReportPocStaticTargetStats 汇总日志：任务级只打一条（避免每个包一条刷屏）
func ReportPocStaticTargetStats(taskIde, taskName, sourceUUID string, stats PocStaticTargetStats) {
	if stats.PocPairs <= 0 {
		return
	}
	//任务[%s]按测试深度跳过静态资源目标:%d 个资源文件 URL,%d 个「数据包×漏洞」组合未下发扫描
	conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: sourceUUID, LangKey: "scan.PocStaticSkip-01"}, "",
		taskName, stats.ResourcePacks, stats.PocPairs)
}

// pocStaticResourceExts 静态资源扩展名黑名单（POC 目标筛选用）。
//
// 与仓库里另外两份清单的关系（刻意没有统一成一份，避免误伤各自语义）：
//   - `scanFun.autoCrawlSkipExt`（爬虫采集）：**更宽**（连 zip/exe/dll 都算），因为爬虫要的是"可爬的页面"；
//   - `scanVuln.authzStaticExts`（越权检测）：**更窄**（只排除明显资源），因为越权要比较接口相似度；
//   - 本清单（POC 目标筛选）：取"用户点名的那几类 + 图片/字体/媒体/压缩包/文档"，
//     **不含 .json/.xml/.txt** —— 它们可能是接口响应或含敏感信息的文本，跳过会漏报敏感信息类漏洞。
var pocStaticResourceExts = map[string]bool{
	// 脚本与样式（用户点名）：POC 的参数替换/目录扫描对它们没有意义
	"js": true, "mjs": true, "cjs": true, "css": true, "map": true,
	// 图片/图标
	"png": true, "jpg": true, "jpeg": true, "gif": true, "bmp": true, "webp": true,
	"avif": true, "svg": true, "ico": true, "cur": true,
	// 字体
	"woff": true, "woff2": true, "ttf": true, "otf": true, "eot": true,
	// 音视频
	"mp3": true, "mp4": true, "webm": true, "avi": true, "mov": true, "wav": true, "ogg": true,
	"m4a": true, "flv": true, "mkv": true, "wmv": true,
	// 压缩包
	"zip": true, "rar": true, "7z": true, "gz": true, "tar": true, "bz2": true, "xz": true,
	// 文档（用户点名 xlsx）：Office/PDF 类
	"pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true,
	"ppt": true, "pptx": true, "rtf": true, "odt": true, "ods": true, "odp": true,
}

// IsStaticResourceURL 按**路径扩展名**判断是否静态资源（忽略 query / fragment / 大小写）。
//
// 判定只看 URL 路径最后一段：`/static/app.js?v=2` → 资源；`/api/getFile?name=a.js` → **不是**资源
// （路径不含扩展名，参数里出现 .js 不代表响应是资源）。
func IsStaticResourceURL(rawURL string) bool {
	path := strings.TrimSpace(rawURL)
	if path == "" {
		return false
	}
	// 先切掉 query/fragment（顺带处理裸 URL 无 scheme 的情况）
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	// 用 net/url 再解一次拿纯路径（覆盖 "http://h/a.js;jsessionid=x" 这类矩阵参数写法）
	if u, err := url.Parse(path); err == nil && u.Path != "" {
		path = u.Path
	}
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		path = path[i+1:]
	}
	// 矩阵参数：Tomcat 的 `app.js;jsessionid=XXX` 这类写法里，`;` 之后不是文件名的一部分
	if i := strings.IndexByte(path, ';'); i >= 0 {
		path = path[:i]
	}
	if path == "" || !strings.Contains(path, ".") {
		return false
	}
	ext := strings.ToLower(path[strings.LastIndexByte(path, '.')+1:])
	return pocStaticResourceExts[ext]
}

// pocStaticSkipExemptVuln 必须跑静态资源目标的漏洞（写死 id 的例外）。
//
// vuln-000004 目录浏览：要**逐级访问目录**判断能否列目录；资源文件 URL 的父目录同样要探
// （例如 `/static/js/` 能列目录就是漏洞）。它由内置检测器实现（模板里没有可识别的数据标记），
// 只能按 id 例外。
//
// 敏感信息泄露（vuln-000007 及用户自建同类模板）**不在这里写死**：改用数据判定
// （模板里声明了启用的敏感信息专项规则，见 PocNeedsStaticResourceTargets），
// 这样用户新增/修改敏感信息模板时无需改扫描节点代码 —— 这正是用户"后续优化不想每次都更新扫描节点"的诉求。
const pocStaticSkipExemptVuln = "vuln-000004"

// hasEnabledSensitiveRule 模板是否声明了**启用的敏感信息专项规则**（SpecialRules 里带 match+keyword）。
//
// 识别口径（与 privilegeVulnSensitive.matchSpecialRule 的消费口径一致）：
// SpecialRules 的 map 里有 `match`（keyword/regular）与 `keyword`（非空），且 `isOpen` 不是 false。
func hasEnabledSensitiveRule(form conf.VulnFormYaml) bool {
	for _, rule := range form.MatchRules {
		for _, sr := range rule.SpecialRules {
			if sr == nil {
				continue
			}
			if strings.TrimSpace(sr["match"]) == "" || strings.TrimSpace(sr["keyword"]) == "" {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(sr["isOpen"]), "false") {
				continue // 显式关闭的规则不算
			}
			return true
		}
	}
	return false
}

// PocNeedsStaticResourceTargets 该漏洞是否需要把静态资源文件当作扫描目标：
//   - 目录浏览（vuln-000004）：逐级探目录；
//   - 敏感信息泄露类：要在 js/css/文档等**资源内容**里匹配敏感信息（用户明确要求保留）。
func PocNeedsStaticResourceTargets(form conf.VulnFormYaml) bool {
	if form.VulnIde == pocStaticSkipExemptVuln {
		return true
	}
	return hasEnabledSensitiveRule(form)
}

// ShouldSkipStaticResourceTarget 判断"这个漏洞 × 这个数据包 URL"是否该跳过。
//
// 用户口径（原文）："对 js、css、png、jpg、jpeg、xlsx 这种资源文件，大部分 poc 没必要使用
// **目录扫描**和**完整包参数包替换**的功能；除了目录浏览 vuln-000004 和敏感信息泄露之外，
// 其他漏洞都可以直接跳过这些资源文件扫描"。
//
// 因此只在这两种测试深度下跳过：
//   - `pack`（完整包参数包替换，默认值）：对一张 png 做参数替换/注入探测没有意义；
//   - `single-dir`（目录扫描）：目录字典该由目录浏览/目录扫描那两个检测器去跑，其余漏洞跟着每个资源包
//     重复跑一遍字典只是白烧请求。
//
// `single-domain`（域名扫描）**不跳过**：它裁掉路径只留 `scheme://host/`（被标记根域名的包留到
// `scheme://host + RootPath`），与数据包是不是资源无关，
// 而且生产者会按结构 Hash 把同一域名的 N 个包合并成 1 次，本来就不费请求。
func ShouldSkipStaticResourceTarget(form conf.VulnFormYaml, rawURL string) bool {
	switch strings.TrimSpace(form.TestDepth) {
	case "pack", "single-dir":
	default:
		return false
	}
	if !IsStaticResourceURL(rawURL) {
		return false
	}
	return !PocNeedsStaticResourceTargets(form)
}
