package scanFun

// AutoCrawl.go —— 自动化爬虫（扫描节点侧，2026-09-20）
//
// ============================================================================
// 触发与位置
// ============================================================================
// 任务**第一次**下发时（控制器 RequestTask 只给本轮第一个拿到任务的节点置
// AutoCrawlRun=true）由扫描节点执行；执行点在 QueueTaskInit 里**等被动流量数据包
// 到位之后**——因为爬取必须复用用户勾选数据包自带的协议头（被动流量大多带 Cookie），
// 协议头只有等数据包传下来才有。
//
// ============================================================================
// 行为约束（全部来自需求）
// ============================================================================
//  1. **起点** = 用户在「扫描URL」里勾选的每个 URL；同一域名下勾了多个 URL 时，
//     每个页面都是独立起点（各自成一条 BFS 队列起点）。
//  2. **代理** = 任务「安全测试代理设置」的 SecTestProxyAddress（http/https/socks5）。
//  3. **绝不越界**：只爬与勾选 URL **同源**（scheme://host:port，逐字比较，故
//     http://a.com、https://a.com、http://a.com:8080 是三个不同的源）的地址；
//     且必须落在「限定扫描范围」内、不在「跳过扫描目标」里。
//  4. **带协议头**：每个起点的请求头取自该勾选数据包的 RequestHeadersRaw（Cookie/UA/
//     Authorization 等原样带过去），爬出来的页面也沿用同一份头。
//  5. **表单分级（2026-10-24 用户口径：所有查询的地方可以扫描，提交表单的需要过滤）**：
//     GET/缺省 method 的查询表单 → 构造**带参数名**的完整地址（值取字段默认值或
//     占位 "1"）——POC 扫描必须有参数名才能注入 payload；POST/PUT/DELETE 提交型
//     表单 → 整体丢弃。路径/查询参数里出现删除/新增/修改类动词
//     （delete/add/update/save…）的地址也丢弃 —— 这类接口用 GET 访问就可能写脏数据。
//  6. **每个任务只爬一次**：控制器用 webScanTask.AutoCrawlDone 落库控制，
//     定时任务每天循环扫描时 AutoCrawlRun 恒为 false。
//
// ============================================================================
// 只发 GET
// ============================================================================
// 全程只发 GET 请求、不提交任何表单：爬虫的目的是"发现可扫描的地址"，不是模拟用户操作。
// 表单只用来判断"这个 action 地址是不是 2 个参数以上的写接口"。
//
// **例外（2026-11-06 插件接管模式）**：无头浏览器爬虫插件经 wasmApp/app_crawler_takeover
// 登记接管后，每页改为「无头浏览器渲染为主、HTTP GET 兜底」；勾选 URL 里的非 GET 种子
// 可按原方法+请求体经浏览器重放渲染（renderWithMethod）——但必须先过全局扫描过滤规则
// 门禁（scanfilter.Blocked），危险写操作一律不重放；且只重放**种子页**（level 0），
// 爬取中新发现的链接仍是 GET。
//
// 爬到的每个页面都会构造为一条 HttpCapturedFlow（与 MITM 抓包同格式，含完整原始
// 请求/响应报文），整体回传控制器落盘并默认加入扫描目标。

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/TestSecTcpSec/scanfilter"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	T "github.com/xsssql/tools/tools"
	xproxy "golang.org/x/net/proxy"
)

const (
	// 2026-10-24（3.797）取消 URL 数量类上限（用户要求：大站有几万个 URL 必须爬全）：
	// 产出页数 / 抓取页数 / 起点数 / 无头浏览器渲染页数 / 总时长上限全部取消，
	// 停止手段 = 用户停止/暂停任务（stop() 最高优先级）+ BFS 深度 + 地址去重。
	// 唯一保留的体量约束是**回传分批**：autoCrawlMaxTotalBytes 从"全局一票封顶"
	// 改为"每批一票"（满 24MB 即发一帧，控制器累计到 Final 才落库），单帧仍受
	// 控制器 60MB AntiDoS 约束。
	autoCrawlMaxBodyByte = 4 << 20          //单页响应体**读取**上限 4MB（用于解析链接）
	autoCrawlMaxLinks    = 5000             //单页最多抽取的链接数（防"链接农场"页面）
	autoCrawlTimeoutCap  = 20 * time.Second //单请求超时上限

	// 单页响应体**留存**上限：超出部分截断。
	// 被动流量抓包会存全量 body，但爬取结果要**分帧回传控制器**，
	// 单页留存过大仍会把每帧撑爆。
	autoCrawlMaxStoreBody = 256 << 10
	// 每批产出的**原始字节**累计上限（分批回传的切批阈值）。JSON 里 []byte 走
	// base64（约 1.37 倍膨胀），24MB 原始 ≈ 33MB JSON，给 60MB 的控制器单帧上限留足余量。
	autoCrawlMaxTotalBytes = 24 << 20
)

// autoCrawlSkipExt 静态资源扩展名：不是扫描目标，既不抓取也不进流量列表
var autoCrawlSkipExt = map[string]bool{
	"js": true, "css": true, "png": true, "jpg": true, "jpeg": true, "gif": true,
	"bmp": true, "webp": true, "svg": true, "ico": true, "cur": true, "avif": true,
	"woff": true, "woff2": true, "ttf": true, "eot": true, "otf": true,
	"mp3": true, "mp4": true, "avi": true, "mov": true, "wmv": true, "flv": true,
	"mkv": true, "webm": true, "wav": true, "ogg": true, "m4a": true,
	"zip": true, "rar": true, "7z": true, "gz": true, "tar": true, "bz2": true,
	"xz": true, "apk": true, "ipa": true, "exe": true, "dll": true, "so": true,
	"dmg": true, "iso": true, "bin": true, "msi": true, "deb": true, "rpm": true,
	// 文档类：不是 Web 页面，POC 扫不动
	"pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true,
	"ppt": true, "pptx": true, "rtf": true, "odt": true, "ods": true, "odp": true,
}

// autoCrawlDangerToken 破坏性/写操作动词：URL 的路径分段、查询参数名或参数值
// **按词切分后**命中其中任一，即丢弃该地址。
//
// 为什么按"词"而不是子串：`/address` 含 "add"、`/block` 含 "lock"、`/settings` 含 "set"，
// 子串匹配会把大量正常只读页面误杀。切词规则见 crawlTokenize（非字母数字 + 驼峰边界）。
//
// 刻意不收的只读词：login / register / signup / search / list / view / detail / info /
// index / home / page / get / query / select / read / show / settings —— 这些是**值得扫描**
// 的页面，且 GET 不会写库。
var autoCrawlDangerToken = map[string]bool{
	// 删除类
	"delete": true, "del": true, "remove": true, "rm": true, "drop": true,
	"truncate": true, "destroy": true, "wipe": true, "erase": true, "purge": true,
	"clean": true, "unlink": true,
	// 新增/插入/创建类
	"add": true, "insert": true, "create": true, "new": true, "append": true,
	"register2": true, //占位保留，避免与只读的 register 混淆（见上方注释）
	// 修改类
	"update": true, "modify": true, "edit": true, "save": true, "set": true,
	"change": true, "replace": true, "rename": true, "move": true, "copy": true,
	"merge": true, "split": true, "sync": true, "bind": true, "unbind": true,
	"restore": true, "rollback": true, "reset": true,
	// 上传/导入/部署类
	"upload": true, "import": true, "install": true, "uninstall": true,
	"deploy": true, "publish": true, "submit": true,
	// 审批/权限类
	"approve": true, "reject": true, "revoke": true, "grant": true,
	"disable": true, "enable": true, "lock": true, "unlock": true,
	// 会话/订阅类
	"logout": true, "signout": true, "unsubscribe": true,
	// 资金/交易类（GET 触发即可能产生脏数据）
	"pay": true, "checkout": true, "refund": true, "transfer": true,
	"withdraw": true, "deposit": true, "recharge": true,
	// 执行/控制类
	"exec": true, "execute": true, "run": true, "cmd": true, "shell": true,
	"kill": true, "restart": true, "reboot": true, "shutdown": true,
	// 批量类（batch 与上面的动词组合命中，如 batchDelete → batch + delete）
	"batch": true,
}

// autoCrawlDangerSubstr 子串级破坏词：这些词足够长且专一，出现在路径里基本可以断定是写接口
var autoCrawlDangerSubstr = []string{
	"batchdelete", "batchupdate", "batchadd", "batchremove", "batchinsert",
	"delete", "remove", "insert", "update", "modify", "truncate",
	"unsubscribe", "signout", "logout", "checkout", "rollback",
}

// autoCrawlSeed 一个爬取起点
type autoCrawlSeed struct {
	URL     string      //起点完整地址
	Origin  string      //起点源 scheme://host:port（小写）
	Headers http.Header //起点数据包自带的请求头（含 Cookie）
	// ── 插件接管模式用（2026-11-06）：勾选包的原方法与请求体 ──
	// 被动 MITM 勾选的 URL 很多是 POST/PUT（表单提交/接口调用），普通 HTTP 爬虫一律
	// 按 GET 起步（历史行为，保持不变）；接管模式下这些种子可按原方法+请求体经
	// 无头浏览器重放渲染（renderWithMethod），避免登录态/会话语义丢失。
	Method      string //原方法（空/GET 视为 GET）
	Body        []byte //原请求体
	ContentType string //原 Content-Type（重放时要带上，POST 的表单/JSON 语义全靠它）
}

// autoCrawlTask 一次爬取任务的运行参数
type autoCrawlTask struct {
	TaskIde string
	Depth   int
	Origins map[string]bool //允许的源集合（小写 scheme://host:port）
	Range   string          //限定扫描范围（空=不限）
	Skip    string          //跳过扫描目标（空=不跳过）
	Timeout time.Duration
	Client  *http.Client
	// Filter 全局扫描过滤规则（2026-10-23）：爬虫**产出阶段**的门禁——
	// skip 类规则命中的地址不产出、不继续爬。与扫描阶段 filterTaskFlowsByScanFilter /
	// 逐请求门禁共用同一份规则，这里提前到收集阶段就滤掉危险接口，
	// 让它们连「扫描URL」列表都进不去（用户要求：爬到的 URL 也必须遵循全局扫描过滤规则）。
	Filter scanfilter.Config
	// filterDropped 被全局扫描过滤规则丢弃的地址数（完成日志可见）
	filterDropped int
	visited       int
	knownURL      map[string]bool //已知地址（起点 + 已抓取），用于去重与结果去重
	produced      []conf.HttpCapturedFlow
	// producedBytes 本批产出的原始字节累计（含请求/响应报文）：分批回传的切批阈值，
	// 满一次交给 batchSink 发一帧（2026-10-24 取消全局总量上限后改为每批一票）
	producedBytes int
	// producedTotal / bytesTotal 全程累计（分批模式下 produced/producedBytes 会在
	// 切批后被清零，完成日志要用全程数字）
	producedTotal int
	bytesTotal    int
	truncated     bool //是否因用户停止而提前结束
	userStopped   bool //是否因用户停止/暂停任务而提前结束
	// batchSink 分批上报回调（2026-10-24）：非 nil 时产出满 autoCrawlMaxTotalBytes
	// 就地发一帧（不积压内存）；nil = 老语义，全部攒在 produced 里由调用方一次性处理。
	batchSink func(flows []conf.HttpCapturedFlow)
	// ── 静态页面智能过滤（2026-10-24，3.797）──
	contentSeen map[string]bool //已产出页面的响应体哈希（字节级去重，同一内容只收一次）
	skippedType int             //Content-Type 门禁跳过数（图片/媒体/二进制流等扫不动的）
	skippedDup  int             //内容重复跳过数
	// browser 无头浏览器引擎（2026-10-24 智能化回退）：直接 GET 拿不到内容的页面
	// （反爬指纹校验/JS 挑战/SPA 前端渲染/跳转链）用它重取；本机没有 Chrome/Edge
	// 时 available() 恒 false，行为与纯 HTTP 爬取完全一致。
	browser      *autoCrawlBrowser
	browserPages int //已走浏览器渲染的页数（仅统计，2026-10-24 取消页数上限）
	// guardSeen 本轮已出现的「疑似防护页」类别（2026-12-26）：直接访问拿到状态码 ≥300 的
	// 响应时登记；不同地址反复落到高度相似的页面是 CF/瑞数类挑战页的典型形态，
	// 凑够 autoCrawlGuardRepeat 次才回退浏览器。零散的 404/5xx 不构成该形态。
	guardSeen []autoCrawlGuardBucket
	// ── 插件接管模式（2026-11-06）──
	// takeover 本轮爬取开始时对 wasmApp.ActiveCrawlerTakeover() 的**快照**：
	// 进行中的任务不受配置热更新影响（多任务隔离的一半；另一半是每任务独立浏览器实例）。
	// Active=true 时每页先无头浏览器渲染、HTTP GET 兜底（与默认模式方向相反）。
	takeover autoCrawlTakeoverOpts
	// seedReqs 起点 URL → 原方法/请求体/Content-Type（isSeed 的页面按原语义重放）
	seedReqs map[string]autoCrawlSeed
}

// RunAutoCrawl 执行一轮自动化爬取。
//
// 返回1 爬到的数据包（已按同源/范围/写操作规则过滤，可直接作为扫描目标）
// 返回2 实际抓取成功的页面数
// 返回3 错误（仅"完全没有起点"或"代理不可用"这类整体失败）
//
// 注意：本函数只做网络 IO 与解析，不改动任何全局状态（调用方负责入库/上报）。
func RunAutoCrawl(task *conf.NewWebScanTaskConfig) ([]conf.HttpCapturedFlow, int, error) {
	return runAutoCrawl(task, nil)
}

// runAutoCrawl 爬取主体。sink 非 nil 时启用分批上报：产出满 autoCrawlMaxTotalBytes
// 就地交给 sink 发一帧（避免几万页的产出积压在内存里）；sink=nil 攒满 produced 返回。
func runAutoCrawl(task *conf.NewWebScanTaskConfig, sink func(flows []conf.HttpCapturedFlow)) ([]conf.HttpCapturedFlow, int, error) {
	if task == nil || task.TaskIde == "" {
		return nil, 0, fmt.Errorf("自动化爬虫：任务配置为空")
	}

	depth := task.AutoCrawlDepth
	if depth < 1 {
		depth = 3 //默认 3 层
	}
	if depth > 10 {
		depth = 10
	}

	seeds := buildAutoCrawlSeeds(task)
	if len(seeds) == 0 {
		//自动化爬虫：任务 %s 没有可用的爬取起点（勾选的URL为空或都无法解析），跳过
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-01"}, "", task.TaskIde)
		return nil, 0, fmt.Errorf("没有可用的爬取起点")
	}

	client, err := newAutoCrawlClient(task)
	if err != nil {
		return nil, 0, err
	}

	// 停止标记的清理已上移到 QueueTaskInit（去重门之后、本函数之前）：
	// 旧位置在这里清会把"数据包准备期间用户按下的暂停/停止"擦掉，爬虫随后照常跑满。

	ct := &autoCrawlTask{
		TaskIde:     task.TaskIde,
		Depth:       depth,
		Origins:     make(map[string]bool),
		Range:       task.ScanningRange,
		Skip:        task.SkipScanDomainIP,
		Timeout:     autoCrawlRequestTimeout(task),
		Client:      client,
		Filter:      conf.GetScanFilter(), //爬虫产出阶段同样受全局扫描过滤规则约束（无规则即放行）
		knownURL:    make(map[string]bool),
		batchSink:   sink,
		contentSeen: make(map[string]bool),
	}
	//无头浏览器引擎：懒启动（首次需要渲染才拉起进程），本轮爬取结束统一关闭。
	//本机未找到 Chrome/Edge 时 available()=false，fetchAndExtract 不会走浏览器路径。
	//UA 在起点协议头解析后回填（见下方），保证渲染页与 GET 页同一身份。
	//2026-11-06：先快照插件接管配置（任务隔离——本轮爬取不再受配置热更新影响），
	//有接管时浏览器引擎升级为主引擎（browser-first），浏览器路径/有头无头由配置驱动。
	to, toActive := wasmApp.ActiveCrawlerTakeover()
	takeover := autoCrawlTakeoverOpts{
		Active:      toActive,
		PluginUUID:  to.PluginUUID,
		BrowserPath: to.BrowserPath,
		Headless:    to.Headless,
		ReplayBody:  to.ReplayBody,
	}
	ct.browser = newAutoCrawlBrowserOpts(task.SecTestProxyAddress, "", ct.Timeout, takeover)
	defer ct.browser.close()
	if takeover.Active {
		mode := "无头"
		if !takeover.Headless {
			mode = "有头"
		}
		path := ct.browser.chromePath
		if path == "" {
			path = "未找到浏览器（自动回退 HTTP 引擎）"
		}
		//任务 %s 自动化爬虫已由插件[%s]接管：无头浏览器主导（%s，浏览器 %s，非GET请求体重放=%v）
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-17"}, "",
			task.TaskIde, takeover.PluginUUID, mode, path, takeover.ReplayBody)
	}
	ct.takeover = takeover
	ct.seedReqs = make(map[string]autoCrawlSeed, len(seeds))
	for _, seed := range seeds {
		ct.Origins[seed.Origin] = true
		ct.knownURL[seed.URL] = true //起点本身已是扫描目标，不重复产出
		//全部种子入表（不只非GET）：接管模式下种子页渲染要用**自己的**协议头
		//（多起点各自会话，不用第一份兜底）；非 GET 种子额外带原方法+请求体
		ct.seedReqs[seed.URL] = seed
	}

	//起点统一取第一份协议头作为"页面默认头"（同域页面共用同一会话）
	baseHeaders := seeds[0].Headers
	//浏览器实例级 UA 与页面默认头一致（渲染页与 GET 页保持同一身份）
	if ua := baseHeaders.Get("User-Agent"); ua != "" {
		ct.browser.userAgent = ua
	}

	// ── BFS：逐层向内跟进 ──────────────────────────────────────────────
	frontier := make([]string, 0, len(seeds))
	for _, seed := range seeds {
		frontier = append(frontier, seed.URL)
	}

	for level := 0; level < depth && len(frontier) > 0; level++ {
		next := make([]string, 0, len(frontier))
		queryLeafs := make([]string, 0, 8) //本层抽出的带参查询点（叶子目标，当层收尾抓取）
		for _, pageURL := range frontier {
			if ct.stop() {
				break
			}
			links, html := ct.fetchAndExtract(pageURL, baseHeaders, level == 0)
			if html == "" {
				continue
			}
			for _, link := range links {
				if ct.knownURL[link] {
					continue
				}
				ct.knownURL[link] = true
				//带参链接（GET 表单构造的查询点 / 带参数的 <a>）是"叶子目标"——
				//POC 注入靠的就是这些参数，它们本身就是扫描终点。当层立即抓取，
				//不占下一层深度（否则表单查询点天然比 <a> 链接深一层，浅深度任务
				//会整批漏掉参数型漏洞点：ping.php?host=1 / view.php?file=1 …）。
				if strings.Contains(link, "?") {
					queryLeafs = append(queryLeafs, link)
					continue
				}
				next = append(next, link)
			}
		}
		//本层抽出的带参查询点当层收尾抓取（其页面里再抽到的链接不再跟进——
		//查询结果页几乎不含新导航，跟进反而让 BFS 失控）
		for _, q := range queryLeafs {
			if ct.stop() {
				break
			}
			_, _ = ct.fetchAndExtract(q, baseHeaders, false)
		}
		frontier = next
	}

	//任务 %s 自动化爬虫完成：深度 %d，抓取页面 %d 个，产出数据包 %d 条，全局过滤规则丢弃 %d 条，无头浏览器渲染 %d 页，回传体积 %d 字节，提前结束=%v
	conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-02"},
		"", task.TaskIde, depth, ct.visited, ct.producedTotal, ct.filterDropped, ct.browserPages, ct.bytesTotal, ct.truncated)
	if ct.skippedType > 0 || ct.skippedDup > 0 {
		//任务 %s 爬虫智能过滤：非文档类型跳过 %d 条，重复内容跳过 %d 条（均不作为扫描目标）
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-15"},
			"", task.TaskIde, ct.skippedType, ct.skippedDup)
	}
	if ct.userStopped {
		//任务 %s 自动化爬虫被用户停止/暂停打断，已提前结束（已爬到的 %d 条数据包仍会回传控制器）
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-07"},
			"", task.TaskIde, len(ct.produced))
	}

	return ct.produced, ct.visited, nil
}

// stop 是否应停止爬取（2026-10-24 取消数量/时长上限后）：唯一停止手段是用户
// 停止/暂停任务（信号来源见 scanVuln/taskStopFlag.go）。用户点了停止就该尽快
// 收手，逐页循环与批切点都会检查本函数。
func (ct *autoCrawlTask) stop() bool {
	if scanVuln.IsTaskStopped(ct.TaskIde) {
		ct.truncated = true
		ct.userStopped = true
		return true
	}
	return false
}

// buildAutoCrawlSeeds 从勾选的数据包里构造爬取起点。
//
// 每个勾选的数据包都是一个独立起点（同域多个 URL = 多个起点，各自向内爬），
// 起点请求头取自该数据包自身的 RequestHeadersRaw。
//
// 2026-10-28：额外追加**主机扫描发现的 HTTP 端点**（task.HostCrawlExtraSeeds，由
// HostCrawlInject.go 填充）。这些端点没有被动流量包可复用协议头，用默认头（UA/Accept/Host）。
//
// 2026-10-29：两类起点按开关分流——
//   - 勾选数据包：只在 EnableAutoCrawl（「启用自动化爬虫」）打开时加入；
//   - 主机端点：只在 HostPortCrawl（「主机发现端口启用爬虫」）打开时由注入阶段填充，
//     两个开关独立生效。归属/范围过滤已在注入阶段完成（见 HostCrawlInject.go），
//     这里仍再走一次 scanningRange/skip 校验兜底。
func buildAutoCrawlSeeds(task *conf.NewWebScanTaskConfig) []autoCrawlSeed {
	var packs []conf.HttpCapturedFlow
	if task.EnableAutoCrawl {
		//深拷贝：爬虫不改动全局流量表里的数据包
		packs = common.CopyHttpCapPack(task.TaskIde, task.HttpSelectedScanUrlRowIde, true)
	}
	seeds := make([]autoCrawlSeed, 0, len(packs)+len(task.HostCrawlExtraSeeds))
	seen := make(map[string]bool)

	for _, pack := range packs {
		//2026-10-24 取消起点上限：勾选了多少就全部作为独立起点（3.797）
		fullURL := autoCrawlJoinURL(pack.Domain, pack.URL)
		host, _, canonURL := FormatURL(fullURL)
		if host == "" || canonURL == "" {
			continue
		}
		//只爬"可导航"的地址：静态资源没有扫描价值
		if autoCrawlIsStaticResource(canonURL) {
			continue
		}
		//限定扫描范围 / 跳过扫描目标（与控制器 GetHttpScanDomain 同口径）
		if !autoCrawlInScope(canonURL, task.ScanningRange, task.SkipScanDomainIP) {
			continue
		}
		origin := autoCrawlNormalizeOrigin(host)
		if origin == "" || seen[origin+"|"+canonURL] {
			continue
		}
		seen[origin+"|"+canonURL] = true

		headers := autoCrawlHeadersFromRaw(pack.RequestHeadersRaw, host)
		seed := autoCrawlSeed{URL: canonURL, Origin: origin, Headers: headers}
		//原方法与请求体（2026-11-06）：接管模式下非 GET 种子可按原语义重放渲染；
		//Content-Type 被 autoCrawlHeadersFromRaw 剥掉了（GET 语义不需要），这里单独留住
		seed.Method = strings.ToUpper(strings.TrimSpace(pack.Method))
		seed.Body = pack.RequestBody
		for k, v := range common.ParseHeaders(T.ToStr(pack.RequestHeadersRaw)) {
			if strings.EqualFold(strings.TrimSpace(k), "Content-Type") && strings.TrimSpace(v) != "" {
				seed.ContentType = strings.TrimSpace(v)
			}
		}
		seeds = append(seeds, seed)
	}
	// ── 主机扫描发现的 HTTP 端点作为额外起点（2026-10-28）──
	for _, raw := range task.HostCrawlExtraSeeds {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		host, _, canonURL := FormatURL(raw)
		if host == "" || canonURL == "" || autoCrawlIsStaticResource(canonURL) {
			continue
		}
		if !autoCrawlInScope(canonURL, task.ScanningRange, task.SkipScanDomainIP) {
			continue
		}
		origin := autoCrawlNormalizeOrigin(host)
		if origin == "" || seen[origin+"|"+canonURL] {
			continue
		}
		seen[origin+"|"+canonURL] = true
		// 端点没有抓包协议头可用：用默认头（autoCrawlHeadersFromRaw 对空原文会补 Host/UA/Accept）
		seeds = append(seeds, autoCrawlSeed{URL: canonURL, Origin: origin, Headers: autoCrawlHeadersFromRaw(nil, host)})
	}
	return seeds
}

// autoCrawlHeadersFromRaw 把被动流量数据包的原始协议头文本转成 http.Header。
//
// 这是需求的关键点之一："爬取的时候需要带本身勾选里面的协议头，因为这个是被动流量，
// 大部分扫描都是带 Cookie 的"。除了逐字搬运，还要：
//   - 补 Host（被动流量包里通常有 Host，缺失时用目标源补）；
//   - 丢掉会破坏 GET 语义的头（Content-Length/Content-Type/Transfer-Encoding），
//     它们描述的是原始请求体，而爬虫发的是无 body 的 GET。
func autoCrawlHeadersFromRaw(raw []byte, origin string) http.Header {
	headers := make(http.Header)
	for k, v := range common.ParseHeaders(T.ToStr(raw)) {
		lk := strings.ToLower(strings.TrimSpace(k))
		switch lk {
		case "content-length", "content-type", "transfer-encoding", "connection",
			"proxy-connection", "accept-encoding", "upgrade", "te", "trailer":
			continue
		}
		if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			continue
		}
		headers.Set(http.CanonicalHeaderKey(strings.TrimSpace(k)), strings.TrimSpace(v))
	}
	if headers.Get("Host") == "" {
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			headers.Set("Host", u.Host)
		}
	}
	if headers.Get("User-Agent") == "" {
		headers.Set("User-Agent", "Mozilla/5.0 (compatible; TestSecScan-AutoCrawl/1.0)")
	}
	if headers.Get("Accept") == "" {
		headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	}
	return headers
}

// newAutoCrawlClient 构造爬虫 HTTP 客户端：走任务「安全测试代理设置」，忽略证书错误。
func newAutoCrawlClient(task *conf.NewWebScanTaskConfig) (*http.Client, error) {
	proxyAddr := strings.TrimSpace(task.SecTestProxyAddress)
	transport := &http.Transport{
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: autoCrawlRequestTimeout(task),
		DisableCompression:    false,
	}

	if proxyAddr != "" {
		lower := strings.ToLower(proxyAddr)
		if strings.HasPrefix(lower, "socks5://") || strings.HasPrefix(lower, "socks5h://") ||
			strings.HasPrefix(lower, "socks4://") {
			//socks 代理：net/http 的 Proxy 只认 http/https，必须自建 DialContext
			dialer, err := autoCrawlSocksDialer(proxyAddr)
			if err != nil {
				//自动化爬虫：安全测试代理 %s 不可用，本次不爬取: %v
				_ = conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-03"}, "", proxyAddr, err)
				return nil, err
			}
			transport.DialContext = dialer
		} else {
			proxyURL, err := url.Parse(proxyAddr)
			if err != nil || proxyURL.Host == "" {
				//自动化爬虫：安全测试代理地址 %s 无法解析，本次不爬取: %v
				_ = conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawl-04"}, "", proxyAddr, err)
				return nil, fmt.Errorf("代理地址无法解析: %s", proxyAddr)
			}
			transport.Proxy = http.ProxyURL(proxyURL)
		}
	}

	//不自动跟随重定向：重定向目标也要走同源/范围校验，由爬虫自己决定跟不跟
	client := &http.Client{
		Transport: transport,
		Timeout:   autoCrawlRequestTimeout(task),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client, nil
}

// autoCrawlSocksDialer 构造 socks 代理拨号器（socks5/socks5h，可带 user:pass）
//
// net/http 的 Transport.Proxy 只认 http/https 代理，socks 必须自建 DialContext。
func autoCrawlSocksDialer(proxyAddr string) (func(ctx context.Context, network, addr string) (net.Conn, error), error) {
	u, err := url.Parse(proxyAddr)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("socks 代理地址无法解析: %s", proxyAddr)
	}
	var auth *xproxy.Auth
	if u.User != nil {
		pass, _ := u.User.Password()
		auth = &xproxy.Auth{User: u.User.Username(), Password: pass}
	}
	dialer, err := xproxy.SOCKS5("tcp", u.Host, auth, xproxy.Direct)
	if err != nil {
		return nil, err
	}
	ctxDialer, ok := dialer.(xproxy.ContextDialer)
	if !ok {
		return nil, fmt.Errorf("socks 代理不支持带超时的拨号")
	}
	return ctxDialer.DialContext, nil
}

// autoCrawlRequestTimeout 单请求超时：任务超时（秒）与上限取小，缺省 10 秒
func autoCrawlRequestTimeout(task *conf.NewWebScanTaskConfig) time.Duration {
	timeout := time.Duration(task.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if timeout > autoCrawlTimeoutCap {
		timeout = autoCrawlTimeoutCap
	}
	return timeout
}

// fetchAndExtract 抓取一个页面：产出数据包 + 抽取可继续爬取的链接。
//
// 抓取有两级引擎（2026-10-24 智能化回退）：先直接 GET；命中「直接访问拿不到内容」
// 的特征时，回退无头浏览器渲染后重取，两条路径都走任务的安全测试代理，产出同格式数据包。
// 触发条件（2026-12-26 收紧，见 shouldFallbackToBrowser）：请求失败 / 响应带已知
// JS·访问挑战特征 / 多个地址反复落到高度相似页面（CF 类防护）/ 200 的 HTML 抽不出
// 任何链接（SPA 前端渲染站）。零散的 3xx·404·5xx 不再触发。
//
// 返回1 需要继续爬取的链接（已过同源/范围/写操作/全局过滤规则）
// 返回2 页面 HTML 文本（非 HTML 或抓取失败返回空串）
func (ct *autoCrawlTask) fetchAndExtract(pageURL string, headers http.Header, isSeed bool) ([]string, string) {
	req, err := http.NewRequest(http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, ""
	}
	//逐字带上起点数据包的协议头（Cookie 等）；Host 交给 net/http 按目标地址设置
	for k, vs := range headers {
		if strings.EqualFold(k, "Host") {
			continue
		}
		for _, v := range vs {
			req.Header.Set(k, v)
		}
	}
	if !isSeed {
		//非起点：不让上游把上一次的 Referer 带错
		req.Header.Del("Referer")
	}

	requestAt := time.Now()
	status := 0
	respHeader := http.Header{}
	var body []byte
	getFailed := false
	browserRendered := false //本轮已由浏览器渲染（接管模式主引擎路径），兜底分支不得重复渲染

	// ── 插件接管模式（2026-11-06）：无头浏览器主引擎，HTTP GET 兜底 ──
	// wasmApp 注册表有插件登记时（无头浏览器爬虫插件），每页**先**经浏览器渲染，
	// 渲染失败/浏览器不可用才落到下面的直接 GET；两条路径产出同格式数据包。
	// 种子页（勾选的扫描URL）按原方法+请求体重放（配置开启且过全局扫描过滤规则门禁），
	// 登录态由协议头/Cookie 注入保留；代理经浏览器 --proxy-server（与 GET 同一出口）。
	if ct.takeover.Active && ct.browser.available() {
		useHeaders := headers
		renderMethod, reqBody := http.MethodGet, []byte(nil)
		if isSeed {
			if sd, okSD := ct.seedReqs[pageURL]; okSD {
				useHeaders = sd.Headers //种子页用**自己的**协议头（多起点各自会话，不共用第一份）
				if sd.Method != "" && sd.Method != http.MethodGet {
					renderMethod, reqBody = sd.Method, sd.Body
				}
			}
		}
		switch {
		case renderMethod == http.MethodGet:
			//普通页面：浏览器直接导航渲染
		case !ct.takeover.ReplayBody:
			//插件配置关闭重放：按 GET 渲染（登录态仍由协议头/Cookie 保留）
			renderMethod = http.MethodGet
		case len(reqBody) > autoCrawlSeedReplayBodyMax:
			//自动化爬虫：种子 %s 请求体 %d 字节超过重放上限 %d，按 GET 渲染
			conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-19"}, "", pageURL, len(reqBody), int(autoCrawlSeedReplayBodyMax))
			renderMethod = http.MethodGet
		default:
			//重放前过全局扫描过滤规则门禁：危险写操作不重放（与产出阶段同一份规则）
			if rule, blocked := scanfilter.Blocked(ct.Filter, scanfilter.Ctx{
				URL: pageURL, Method: renderMethod, Body: T.ToStr(reqBody),
			}); blocked {
				ct.filterDropped++
				//自动化爬虫：种子 %s 命中全局扫描过滤规则（规则 %s），跳过非GET请求体重放，按 GET 渲染
				conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-18"}, "", pageURL, rule.Id)
				renderMethod = http.MethodGet
			}
		}
		var bStatus, bHeader, bFinalURL, bBody = 0, http.Header(nil), "", []byte(nil)
		var ok bool
		if renderMethod != http.MethodGet {
			bStatus, bHeader, bFinalURL, bBody, ok = ct.browser.renderWithMethod(pageURL, useHeaders, renderMethod, reqBody)
		} else {
			bStatus, bHeader, bFinalURL, bBody, ok = ct.browser.render(pageURL, useHeaders)
		}
		if ok && ct.allow(bFinalURL) {
			browserRendered = true
			ct.browserPages++
			//重定向落点也必须过同源/范围/过滤门（allow 已判）；渲染页不产出时照旧兜底
			pageURL, status, respHeader, body = bFinalURL, bStatus, bHeader, bBody
			//按**实际重放语义**合成请求对象：方法/请求体/Content-Type 原样进数据包，
			//后续 POC 扫描重放的就是同一语义（GET 渲染时与旧逻辑一致为 GET）
			if synReq, e := http.NewRequest(renderMethod, pageURL, bytes.NewReader(reqBody)); e == nil {
				for k, vs := range useHeaders {
					if strings.EqualFold(k, "Host") {
						continue
					}
					if len(vs) > 0 {
						synReq.Header.Set(k, vs[0])
					}
				}
				if renderMethod != http.MethodGet {
					if sd, okSD := ct.seedReqs[pageURL]; okSD && sd.ContentType != "" {
						synReq.Header.Set("Content-Type", sd.ContentType)
					}
				}
				req = synReq
			}
		}
	}

	if !browserRendered {
		if resp, err := ct.Client.Do(req); err != nil {
			//自动化爬虫：抓取页面 %s 失败: %v
			conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-05"}, "", pageURL, err)
			getFailed = true
		} else {
			raw, readErr := io.ReadAll(io.LimitReader(resp.Body, autoCrawlMaxBodyByte))
			_ = resp.Body.Close()
			if readErr != nil && len(raw) == 0 {
				//自动化爬虫：读取页面 %s 响应体失败: %v
				conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-06"}, "", pageURL, readErr)
				getFailed = true
			} else {
				status, respHeader, body = resp.StatusCode, resp.Header, raw
			}
		}
	}

	//先按直接 GET 的结果抽链接（后面判定是否需要浏览器重取）
	links, isHTMLDoc := ct.extractPageLinks(pageURL, respHeader, body)

	// ── 智能化回退无头浏览器（2026-10-24）──────────────────────────────
	// 直接访问拿不到内容（反爬/JS 挑战/SPA/跳转链）时用真实浏览器再取一次；
	// 浏览器不可用或达上限时静默跳过，按直接 GET 的结果继续。
	// 2026-11-06：接管模式本轮已渲染过的页面不再回退（browserRendered 幂等闸），
	// 避免同一 URL 双渲染。
	if !browserRendered && ct.shouldFallbackToBrowser(getFailed, status, len(links), isHTMLDoc, respHeader, body) {
		if bStatus, bHeader, bFinalURL, bBody, ok := ct.browser.render(pageURL, headers); ok {
			//重定向落点也必须过同源/范围/过滤门（浏览器不是越界的借口）
			if ct.allow(bFinalURL) {
				ct.browserPages++
				//自动化爬虫：页面 %s 直接访问无产出，已用无头浏览器重取（状态 %d，页面 %d 字节）
				conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-10"}, "", pageURL, bStatus, len(bBody))
				if getFailed {
					ct.visited++ //GET 没拿到内容的页由浏览器补计一次成功抓取
				}
				pageURL, status, respHeader, body = bFinalURL, bStatus, bHeader, bBody
				links, _ = ct.extractPageLinks(pageURL, respHeader, body)
				//合成可复用的 req 供 buildFlow 产出（浏览器路径没有 net/http 请求对象）
				if synReq, e := http.NewRequest(http.MethodGet, pageURL, nil); e == nil {
					req = synReq
				}
			}
		}
	}
	if !getFailed {
		ct.visited++
	}

	responseAt := time.Now()

	//只把"可扫描的文档"作为扫描目标（HTML/JSON/XML/文本等），并排除 3xx 跳转本身
	if ct.shouldRecord(pageURL, status, respHeader, body) {
		stored := body
		if len(stored) > autoCrawlMaxStoreBody {
			stored = stored[:autoCrawlMaxStoreBody] //截断：回传体积优先，超出部分对扫描无价值
		}
		//静态页面智能过滤②（2026-10-24）：字节级内容去重——同一份响应（模板渲染的
		//同一内容多 URL、print 版、会话固定参数页）只产出一次，节省回传体积与扫描目标位
		sum := sha1.Sum(stored)
		if ct.contentSeen[string(sum[:])] {
			ct.skippedDup++
		} else {
			ct.contentSeen[string(sum[:])] = true
			resp := ct.synthResponse(pageURL, status, respHeader)
			resp.Request = req
			flow := ct.buildFlow(pageURL, headers, req, resp, stored, requestAt, responseAt)
			flowBytes := len(flow.RawRequestOriginal) + len(flow.RawResponseOriginal) +
				len(flow.RequestHeadersRaw) + len(flow.RequestBody) + len(flow.ResponseBody)
			ct.produced = append(ct.produced, flow)
			ct.producedBytes += flowBytes
			ct.producedTotal++
			ct.bytesTotal += flowBytes
			//分批回传（2026-10-24）：本批体积到阈值就地交上报层发一帧，不积压内存
			if ct.batchSink != nil && ct.producedBytes >= autoCrawlMaxTotalBytes {
				ct.flushBatch()
			}
		}
	}

	return links, string(body)
}

// flushBatch 把本批累计产出交给上报层发一帧（切批点：fetchAndExtract 产出后 / 爬取收尾）。
func (ct *autoCrawlTask) flushBatch() {
	if ct.batchSink == nil || len(ct.produced) == 0 {
		return
	}
	ct.batchSink(ct.produced)
	ct.produced = nil
	ct.producedBytes = 0
}

// extractPageLinks 按页面 Content-Type 抽取可继续爬取的链接（只有 HTML 才解析）。
// 返回2 是否 HTML 文档（浏览器回退判定要用）。
func (ct *autoCrawlTask) extractPageLinks(pageURL string, respHeader http.Header, body []byte) ([]string, bool) {
	if !autoCrawlIsHTML(respHeader.Get("Content-Type")) {
		return nil, false
	}
	links := autoCrawlExtractLinks(string(body))
	out := make([]string, 0, len(links))
	for _, link := range links {
		if len(out) >= autoCrawlMaxLinks {
			break
		}
		resolved := autoCrawlResolve(pageURL, link)
		if resolved == "" {
			continue
		}
		if !ct.allow(resolved) {
			continue
		}
		out = append(out, resolved)
	}
	return out, true
}

// autoCrawlGuardRepeat 相似防护页回退阈值：含当前响应在内，本轮至少这么多个不同地址
// 落到高度相似页面才判定为防护挑战页。取 3 兼顾两端——真正的 CF 挑战页有明确特征串，
// 首个响应就会命中 autoCrawlHasChallengeMarker，不靠这里兜底；这里只接未知的同类防护，
// 阈值太小（2）会把「两条坏链接落在同一张 404 页」误判成防护。
const autoCrawlGuardRepeat = 3

// autoCrawlGuardSimilarity / autoCrawlGuardSharedMin 两份疑似防护页判为「高度相似」的口径：
// 词集 Jaccard ≥ 0.8 且共用词 ≥ 4。挑战页之间只差 ray id/随机数等极少量的词，正常业务页
// 之间词集差异远大于此；共用词下限是为了防止两份只有两三个词的短页被比例「碰巧」判相似。
// （不用 simhash：挑战页正文只有几十个词，simhash 每一位的权重和太小，差一个 ray id
// 就会翻起十几个比特，反而把真正的高相似页判开——实测踩坑。）
const (
	autoCrawlGuardSimilarity = 0.8
	autoCrawlGuardSharedMin  = 4
)

// autoCrawlGuardMaxBuckets 相似防护页登记上限：彼此不同的疑似防护页各占一桶，
// 封顶后不再登记新的（已登记的照常累加），避免大站大量互不相同的错误页把内存撑大。
const autoCrawlGuardMaxBuckets = 256

// autoCrawlChallengeMarkerBodyMax 通用 JS 挑战页的正文上限：挑战页只有一段设置 Cookie
// 再跳转的脚本，正文极短；超过它仍含 document.cookie + location 的多半是正常业务页。
const autoCrawlChallengeMarkerBodyMax = 8 << 10

// autoCrawlChallengeMarkers 已知 JS·访问挑战页的特征串（正文转小写后包含匹配）。
var autoCrawlChallengeMarkers = []string{
	"cf_chl_opt",                      // Cloudflare JS 挑战
	"cdn-cgi/challenge-platform",      // Cloudflare 挑战平台资源
	"<title>just a moment",            // Cloudflare「Just a moment...」
	"checking your browser",           // 通用「正在检查您的浏览器」
	"_jsl_clearance", "jsl_challenge", // 加速乐
	"wzwschallenge", // 知道创宇抗 D
}

// autoCrawlHasChallengeMarker 响应正文是否带已知 JS·访问挑战特征：
// 命中特征串清单，或（正文极短且同时出现 document.cookie 与 location 跳转——
// 「种 Cookie 再重定向」的通用挑战脚本形态）。
func autoCrawlHasChallengeMarker(body []byte) bool {
	lower := autoCrawlASCIILower(string(body))
	for _, m := range autoCrawlChallengeMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	if len(body) > 0 && len(body) <= autoCrawlChallengeMarkerBodyMax &&
		strings.Contains(lower, "<script") &&
		strings.Contains(lower, "document.cookie") &&
		strings.Contains(lower, "location.") {
		return true
	}
	return false
}

// autoCrawlGuardBucket 一类高相似疑似防护页：代表词集 + 本轮出现次数
type autoCrawlGuardBucket struct {
	toks map[string]bool
	n    int
}

// autoCrawlGuardTokens 疑似防护页的词集：正文词 + 跳转落点路径。
// 3xx 的正文是 net/http 的固定短页，信息量在 Location 里，故落点路径一并计入
// （不带查询串——挑战页落点的查询参数每请求都变，带了就永远不相似）。
func autoCrawlGuardTokens(respHeader http.Header, body []byte) map[string]bool {
	toks := crawlTokenize(string(body))
	if loc := respHeader.Get("Location"); loc != "" {
		if u, err := url.Parse(loc); err == nil {
			toks = append(toks, crawlTokenize(u.Path)...)
		}
	}
	set := make(map[string]bool, len(toks))
	for _, t := range toks {
		set[t] = true
	}
	return set
}

// autoCrawlGuardSimilar 两份词集是否「高度相似」（口径见 autoCrawlGuardSimilarity）。
func autoCrawlGuardSimilar(a, b map[string]bool) bool {
	shared := 0
	for t := range a {
		if b[t] {
			shared++
		}
	}
	union := len(a) + len(b) - shared
	if shared < autoCrawlGuardSharedMin || union == 0 {
		return false
	}
	return float64(shared)/float64(union) >= autoCrawlGuardSimilarity
}

// guardRepeated 本轮是否已有多个不同地址落到与当前响应高度相似的页面。
// 每次调用都把当前响应并入最接近的既有桶（没有且未封顶则新建），返回该类累计是否达阈值。
func (ct *autoCrawlTask) guardRepeated(respHeader http.Header, body []byte) bool {
	toks := autoCrawlGuardTokens(respHeader, body)
	for i := range ct.guardSeen {
		b := &ct.guardSeen[i]
		if autoCrawlGuardSimilar(b.toks, toks) {
			b.n++
			return b.n >= autoCrawlGuardRepeat
		}
	}
	if len(ct.guardSeen) < autoCrawlGuardMaxBuckets {
		ct.guardSeen = append(ct.guardSeen, autoCrawlGuardBucket{toks: toks, n: 1})
	}
	return false
}

// shouldFallbackToBrowser 是否应回退无头浏览器（2026-10-24；2026-12-26 收紧）。
// 原则是「内置 HTTP 请求优先」，浏览器只留给直接请求确实拿不到内容的页面：
//   - 直接 GET 失败（网络层被拒/超时——反爬指纹校验、TLS 挑战的典型表现）；
//   - 状态码 ≥300 且正文带已知 JS·访问挑战特征（CF/加速乐/抗 D 等，见 autoCrawlChallengeMarkers）；
//   - 状态码 ≥300 且本轮已有多个不同地址落到高度相似的页面（未知的同类防护形态）；
//   - 200 的 HTML 文档却抽不出任何链接：SPA/前端渲染站的典型特征。
//
// 不再触发（2026-12-26）：零散的 3xx/4xx/5xx——跳转、缺页、服务端错误用浏览器重取
// 结果一样，只是白白多渲染一页；404/410 即使重复出现也不触发（那是软 404，不是防护）。
// 浏览器不可用（本机没有 Chrome/Edge、启动失败）时恒 false。
// 2026-10-24 取消渲染页数上限（3.797）。
func (ct *autoCrawlTask) shouldFallbackToBrowser(getFailed bool, status, linkCount int, isHTMLDoc bool, respHeader http.Header, body []byte) bool {
	if ct.browser == nil || !ct.browser.available() {
		return false
	}
	if getFailed {
		return true
	}
	if status < 300 {
		return status == 200 && isHTMLDoc && linkCount == 0
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return false
	}
	if autoCrawlHasChallengeMarker(body) {
		return true
	}
	return ct.guardRepeated(respHeader, body)
}

// synthResponse 把（直接 GET 或浏览器渲染得到的）状态码与响应头合成为 buildFlow
// 需要的 *http.Response——浏览器路径没有 net/http 的响应对象，统一在这里合成。
func (ct *autoCrawlTask) synthResponse(pageURL string, status int, respHeader http.Header) *http.Response {
	if status == 0 {
		status = http.StatusOK
	}
	if respHeader == nil {
		respHeader = http.Header{}
	}
	if respHeader.Get("Content-Type") == "" {
		respHeader = respHeader.Clone()
		respHeader.Set("Content-Type", "text/html")
	}
	return &http.Response{
		StatusCode: status,
		Header:     respHeader,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
	}
}

// shouldRecord 该响应是否作为扫描目标产出。
//
// 静态页面智能过滤①（2026-10-24，3.797）：在扩展名门禁之外增加 **Content-Type 门禁**——
// 只产出文档类响应（HTML/JSON/XML/文本）；图片/媒体/字体/二进制流（动态 URL 下发的
// 附件尤其常见，如 /download?id=1 实际回 PDF）既扫不动又占回传体积，直接跳过。
func (ct *autoCrawlTask) shouldRecord(pageURL string, status int, respHeader http.Header, body []byte) bool {
	if status < 200 || status >= 400 {
		return false //3xx/4xx/5xx 不作为扫描目标
	}
	if autoCrawlIsStaticResource(pageURL) {
		return false
	}
	if len(body) == 0 {
		return false
	}
	if !autoCrawlScannableContent(respHeader.Get("Content-Type")) {
		ct.skippedType++
		return false
	}
	return true
}

// autoCrawlScannableContent 响应类型是否值得作为扫描目标（保守拒绝清单：
// 只明确排除扫不动的类型家族，未知类型放行——宁可多收不漏扫）。
func autoCrawlScannableContent(contentType string) bool {
	mt := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = strings.TrimSpace(mt[:i])
	}
	if mt == "" {
		return true //无类型按文档处理（扩展名门禁兜底）
	}
	switch {
	case strings.HasPrefix(mt, "image/"), strings.HasPrefix(mt, "video/"),
		strings.HasPrefix(mt, "audio/"), strings.HasPrefix(mt, "font/"):
		return false
	case mt == "application/octet-stream", mt == "application/pdf", mt == "application/zip",
		mt == "application/gzip", mt == "application/x-gzip", mt == "application/x-tar",
		mt == "application/javascript", mt == "text/css", mt == "application/wasm",
		mt == "application/x-shockwave-flash", mt == "application/msword",
		mt == "application/vnd.ms-excel", mt == "application/vnd.ms-powerpoint",
		strings.HasPrefix(mt, "application/vnd.openxmlformats-officedocument"),
		strings.HasPrefix(mt, "application/vnd.ms-fontobject"):
		return false
	}
	return true
}

// allow 地址是否允许爬取/作为目标：同源 + 限定扫描范围 + 非写操作接口 + 全局扫描过滤规则
func (ct *autoCrawlTask) allow(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	//① 同源（协议+域名+端口）：爬虫绝不越过用户勾选的域名
	origin := autoCrawlNormalizeOrigin(u.Scheme + "://" + u.Host)
	if origin == "" || !ct.Origins[origin] {
		return false
	}
	//② 限定扫描范围 / 跳过扫描目标
	if !autoCrawlInScope(rawURL, ct.Range, ct.Skip) {
		return false
	}
	//③ 写操作接口（删除/新增/修改类）与多参表单地址
	if autoCrawlIsDangerous(u) {
		return false
	}
	//④ 全局扫描过滤规则（2026-10-23）：skip 类规则命中即丢弃——
	// 爬到的 URL 与用户勾选的 URL 受同一份规则约束，危险接口在收集阶段就出局。
	// 爬虫阶段只有 URL 与方法（GET），Target=body/header/response* 的规则自然不命中（hay 为空）。
	if rule, blocked := scanfilter.Blocked(ct.Filter, scanfilter.Ctx{URL: rawURL, Method: http.MethodGet}); blocked {
		ct.filterDropped++
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-08"}, "", rawURL, rule.Id)
		return false
	}
	return true
}

// buildFlow 把一次抓取构造成与 MITM 抓包同格式的 HttpCapturedFlow
func (ct *autoCrawlTask) buildFlow(pageURL string, headers http.Header, req *http.Request,
	resp *http.Response, body []byte, requestAt, responseAt time.Time) conf.HttpCapturedFlow {

	u, _ := url.Parse(pageURL)
	origin := ""
	if u != nil {
		origin = u.Scheme + "://" + u.Host
	}

	//请求头：Host 单独补（与 MitmHTTP 的 BuildRawRequest 一致）
	sendHeader := make(http.Header, len(headers)+2)
	for k, vs := range headers {
		if strings.EqualFold(k, "Host") {
			continue
		}
		sendHeader[k] = append([]string{}, vs...)
	}
	if u != nil && u.Host != "" {
		sendHeader.Set("Host", u.Host)
	}

	proto := resp.Proto
	if proto == "" {
		proto = "HTTP/1.1"
	}

	rawReq := BuildRawRequest(&proxy.Request{
		Method: req.Method,
		URL:    req.URL,
		Proto:  proto,
		Header: sendHeader,
		Body:   nil,
	})
	rawResp := BuildRawResponse(&proxy.Response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       body,
	}, proto)

	flow := conf.HttpCapturedFlow{
		TaskIde:             ct.TaskIde,
		IdeTraffic:          conf.UUID("capCrawl-"),
		Selected:            true,
		Method:              http.MethodGet,
		URL:                 pageURL,
		Domain:              origin,
		TLS:                 autoCrawlTLSName(u),
		Proto:               proto,
		RequestHeadersRaw:   cloneHeaderToString(sendHeader),
		RequestBody:         []byte(""),
		ReqMIME:             "text/html",
		StatusCode:          resp.StatusCode,
		ResponseHeadersRaw:  T.ToStr(cloneHeaderToString(resp.Header)),
		ResponseBody:        body,
		ResMIME:             common.ExtractMIME(resp.Header),
		RawRequestOriginal:  []byte(rawReq),
		RawResponseOriginal: rawResp,
		RawRequestModified:  []byte(rawReq),
		RawResponseModified: rawResp,
		RequestLength:       len(rawReq),
		ResponseLength:      len(rawResp),
		IsRequestSuccess:    true,
		RequestAt:           requestAt.UnixMilli(),
		ResponseAt:          responseAt.UnixMilli(),
		ElapsedMs:           responseAt.Sub(requestAt).Milliseconds(),
		Title:               common.GetTitleFromRawPacket(body, T.ToStr(cloneHeaderToString(resp.Header))),
	}
	if resp.Request != nil && resp.Request.URL != nil {
		flow.URL = resp.Request.URL.String()
	}
	if flow.RemoteIp == "" {
		flow.RemoteIp = common.GetOneIP(flow.Domain)
	}
	flow.Hash = T.CalcRequestPackHash(flow.Method, flow.URL, common.ParseHeaders(T.ToStr(flow.RequestHeadersRaw)), flow.RequestBody)
	return flow
}

// ────────────────────────── 解析与过滤 ──────────────────────────

// autoCrawlASCIILower 字节级 ASCII 小写化（2026-10-24 越界修复）。
//
// 为什么不用 strings.ToLower：它对 Unicode 特例（如 İ U+0130 → "i̇" 两 rune）
// 会**改变字节长度**——lower 与原文一旦不等长，二者混用索引切片必越界
// （真机事故：ping.php?host=1 响应含特殊 Unicode，582 字节 ToLower 后 698，
// autoCrawlExtractLinks panic "slice bounds out of range"）。
// 标签/属性/URL 语法字符全是 ASCII，只小写 A-Z 即可，长度恒等。
func autoCrawlASCIILower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// autoCrawlExtractLinks 从 HTML 文本抽取可继续爬取的地址。
//
// 抽取范围：
//   - a / area 的 href
//   - iframe / frame 的 src
//   - form（2026-10-24 用户口径「所有查询的地方可以扫描，提交表单的需要过滤」）：
//     · **GET/缺省 method 的查询表单 → 构造带参地址**（action?k=v…，值取字段默认值、
//     无默认值用占位 "1"）——POC 扫描必须有**参数名**才能往里注入 payload，只爬裸
//     action 的话命令执行/任意文件读取/反射 XSS 这类参数型漏洞永远扫不出
//     （真机靶场实证：ping.php?host= / view.php?file= 全是单字段 GET 表单）；
//     · POST/PUT/DELETE 提交型表单 → 整体丢弃（写语义）；
//     · 无 name 字段的"按钮跳转型"表单（参数名只在 onsubmit JS 里）→ 从
//     onsubmit/onclick 的 location.href='…' / window.open('…') 提取跳转地址。
//
// 刻意不抽 script/img/link(css) 等静态资源引用：它们不是扫描目标。
func autoCrawlExtractLinks(html string) []string {
	links := make([]string, 0, 64)
	lower := autoCrawlASCIILower(html) //字节等长小写：与原文混用索引的前提

	i := 0
	for i < len(lower) {
		lt := strings.IndexByte(lower[i:], '<')
		if lt < 0 {
			break
		}
		i += lt
		i++
		if i >= len(lower) {
			break
		}
		//跳过注释与结束标签
		if lower[i] == '!' || lower[i] == '/' {
			gt := strings.IndexByte(lower[i:], '>')
			if gt < 0 {
				break
			}
			i += gt + 1
			continue
		}

		tagEnd := strings.IndexByte(lower[i:], '>')
		if tagEnd < 0 {
			break
		}
		tagEnd += i
		tag := lower[i:tagEnd]

		switch {
		case strings.HasPrefix(tag, "a ") || tag == "a" || strings.HasPrefix(tag, "area"):
			if v := autoCrawlAttr(html[i:tagEnd], "href"); autoCrawlIsNavigableRef(v) {
				links = append(links, v)
			}
		case strings.HasPrefix(tag, "iframe") || strings.HasPrefix(tag, "frame"):
			if v := autoCrawlAttr(html[i:tagEnd], "src"); autoCrawlIsNavigableRef(v) {
				links = append(links, v)
			}
		case strings.HasPrefix(tag, "button") || strings.HasPrefix(tag, "input"):
			//按钮型控件（含表单外的独立按钮）：跳转藏在 onclick 的 JS 里
			if v := autoCrawlAttr(html[i:tagEnd], "onclick"); v != "" {
				links = append(links, autoCrawlEventLinks(v)...)
			}
		case strings.HasPrefix(tag, "form"):
			for _, ev := range []string{"onsubmit", "onclick"} {
				if v := autoCrawlAttr(html[i:tagEnd], ev); v != "" {
					links = append(links, autoCrawlEventLinks(v)...)
				}
			}
			if v := autoCrawlFormLink(tag, lower, tagEnd+1); v != "" {
				links = append(links, v)
			}
		}
		i = tagEnd + 1
	}
	return links
}

// autoCrawlMaxFormFields GET 查询表单参与构造带参地址的字段数上限：
// 正常查询表单 1~4 个字段；超过上限的多为"筛选器型"页面（十几个过滤条件），
// 构造出的地址冗长且扫描价值低。
const autoCrawlMaxFormFields = 12

// autoCrawlFormField 一个会被 GET 表单提交的查询字段
type autoCrawlFormField struct {
	Name  string
	Value string
}

// autoCrawlFormLink GET 查询表单 → 带参地址（action?k=v…）。
//
// 返回空 = 不产出：POST/PUT/DELETE（提交型，用户要求过滤）、action 不可导航、
// 无 name 字段（跳转型表单，交给事件提取）、字段数超上限。
//
// **action 缺省语义（HTML 规范）**：无 action = 提交到当前页——返回纯 query 引用
// （如 "?host=1"），由外层 autoCrawlResolve 按 RFC 3986 合成"当前页 + 参数"。
// 真机靶场的查询表单几乎都写成 <form method="get"> 不带 action，漏掉这个语义
// 就等于漏掉全部参数型漏洞点（ping.php?host= / view.php?file= …）。
func autoCrawlFormLink(tag, lowerHTML string, formBodyFrom int) string {
	switch strings.ToLower(strings.TrimSpace(autoCrawlAttr(tag, "method"))) {
	case "post", "put", "delete", "patch":
		return ""
	}
	action := autoCrawlAttr(tag, "action")
	if action != "" && !autoCrawlIsNavigableRef(action) {
		return ""
	}
	fields := autoCrawlFormFields(lowerHTML, formBodyFrom)
	if len(fields) == 0 || len(fields) > autoCrawlMaxFormFields {
		return ""
	}

	q := make([]string, 0, len(fields))
	for _, f := range fields {
		q = append(q, f.Name+"="+url.QueryEscape(f.Value))
	}
	if action == "" {
		return "?" + strings.Join(q, "&") //提交到当前页
	}
	sep := "?"
	if strings.Contains(action, "?") {
		sep = "&"
	}
	return action + sep + strings.Join(q, "&")
}

// autoCrawlFormFields 收集 <form> 到 </form> 之间**会被 GET 提交**的字段：
// input/select/textarea 且带 name，排除 submit/button/image/reset/file 类型。
//
// 值填充：input 的 value 默认值优先（更真实，降低 404/空响应误判）；
// 无默认值一律用占位 "1"——对数字/字符串参数都无害（ping 1、file=1 都不会
// 触发真实写操作），且不会命中危险词过滤；POC 扫描只依赖**参数名**存在。
func autoCrawlFormFields(lowerHTML string, from int) []autoCrawlFormField {
	end := strings.Index(lowerHTML[from:], "</form")
	if end < 0 {
		end = len(lowerHTML) - from
	}
	segment := lowerHTML[from : from+end]

	fields := make([]autoCrawlFormField, 0, 4)
	for _, tagName := range []string{"<input", "<select", "<textarea"} {
		idx := 0
		for {
			pos := strings.Index(segment[idx:], tagName)
			if pos < 0 {
				break
			}
			pos += idx
			gt := strings.IndexByte(segment[pos:], '>')
			if gt < 0 {
				break
			}
			tag := segment[pos : pos+gt]
			idx = pos + gt + 1

			if tagName == "<input" {
				switch strings.ToLower(autoCrawlAttr(tag, "type")) {
				case "submit", "button", "image", "reset", "file":
					continue
				}
			}
			name := autoCrawlAttr(tag, "name")
			if name == "" {
				continue //没有 name 的控件不会被 GET 提交（跳转型表单的 id 控件属此类）
			}
			value := "1"
			if tagName == "<input" {
				if v := autoCrawlAttr(tag, "value"); strings.TrimSpace(v) != "" {
					value = v
				}
			}
			fields = append(fields, autoCrawlFormField{Name: name, Value: value})
		}
	}
	return fields
}

// autoCrawlEventLinks 从事件属性 JS（onclick/onsubmit 值）提取跳转地址：
// location.href='x.php?a='+… / window.open('x.php') —— 参数名只在引号内的
// JS 字符串里（<input> 常无 name），按引号边界截取（尾部空参数如 "?user=" 保留，
// POC 注入只需要参数名）。
func autoCrawlEventLinks(js string) []string {
	var out []string
	lower := strings.ToLower(js)
	for _, kw := range []string{"location.href", "window.open"} {
		idx := 0
		for {
			p := strings.Index(lower[idx:], kw)
			if p < 0 {
				break
			}
			p += idx
			idx = p + len(kw)
			//关键字后跳过赋值/调用符号与空白，找第一个引号对
			rest := lower[idx:]
			q := strings.IndexAny(rest[:min(16, len(rest))], "'\"")
			if q < 0 {
				continue
			}
			quote := rest[q]
			end := strings.IndexByte(rest[q+1:], quote)
			if end <= 0 {
				continue
			}
			if ref := rest[q+1 : q+1+end]; autoCrawlIsNavigableRef(ref) {
				out = append(out, ref)
			}
		}
	}
	return out
}

// autoCrawlAttr 从标签文本里取属性值（支持双引号/单引号/无引号）
func autoCrawlAttr(tag, name string) string {
	lower := strings.ToLower(tag)
	idx := 0
	for {
		pos := strings.Index(lower[idx:], name)
		if pos < 0 {
			return ""
		}
		pos += idx
		//属性名必须独立（前一个字符是空白或标签名之后）
		before := byte(' ')
		if pos > 0 {
			before = lower[pos-1]
		}
		afterIdx := pos + len(name)
		if (before == ' ' || before == '\t' || before == '\n' || before == '\r') && afterIdx < len(lower) {
			rest := strings.TrimLeft(lower[afterIdx:], " \t\r\n")
			if strings.HasPrefix(rest, "=") {
				raw := strings.TrimLeft(tag[afterIdx:], " \t\r\n")
				raw = raw[1:] //跳过 '='
				raw = strings.TrimLeft(raw, " \t\r\n")
				return autoCrawlUnquote(raw)
			}
		}
		idx = pos + len(name)
	}
}

// autoCrawlUnquote 去掉属性值的引号
func autoCrawlUnquote(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '"':
		if end := strings.IndexByte(s[1:], '"'); end >= 0 {
			return strings.TrimSpace(s[1 : 1+end])
		}
	case '\'':
		if end := strings.IndexByte(s[1:], '\''); end >= 0 {
			return strings.TrimSpace(s[1 : 1+end])
		}
	default:
		if end := strings.IndexAny(s, " \t\r\n>"); end >= 0 {
			return strings.TrimSpace(s[:end])
		}
		return strings.TrimSpace(s)
	}
	return ""
}

// autoCrawlIsDangerous 地址是否属于"写操作接口"（GET 访问就可能写脏数据）
func autoCrawlIsDangerous(u *url.URL) bool {
	path := strings.ToLower(u.Path)
	for _, word := range autoCrawlDangerSubstr {
		if strings.Contains(path, word) {
			return true
		}
	}
	for _, token := range crawlTokenize(u.Path) {
		if autoCrawlDangerToken[token] {
			return true
		}
	}
	for key, values := range u.Query() {
		for _, token := range crawlTokenize(key) {
			if autoCrawlDangerToken[token] {
				return true
			}
		}
		for _, v := range values {
			for _, token := range crawlTokenize(v) {
				if autoCrawlDangerToken[token] {
					return true
				}
			}
		}
	}
	return false
}

// crawlTokenize 把字符串切成"词"：先按非字母数字切，再按驼峰边界切，全部小写。
//
// 例："/user/batchDelete" → ["user","batch","delete"]；"/address" → ["address"]（不误杀 add）
func crawlTokenize(s string) []string {
	out := make([]string, 0, 8)
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			//驼峰边界：小写/数字 → 大写 视为分词点
			if len(cur) > 0 && r >= 'A' && r <= 'Z' {
				prev := runes[i-1]
				if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') {
					flush()
				}
			}
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	return out
}

// autoCrawlNonNavigableSchemes 不可导航的引用前缀：这些不是"可抓取的页面地址"
var autoCrawlNonNavigableSchemes = []string{
	"javascript:", "mailto:", "tel:", "data:", "about:", "blob:", "file:", "ftp:", "ws:", "wss:",
}

// autoCrawlIsNavigableRef 引用是否可导航（http/https 相对或绝对地址）。
// 抽取阶段就滤掉 javascript:/mailto:/锚点等，避免它们进入 BFS 队列。
func autoCrawlIsNavigableRef(ref string) bool {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "#") {
		return false
	}
	lower := strings.ToLower(ref)
	for _, bad := range autoCrawlNonNavigableSchemes {
		if strings.HasPrefix(lower, bad) {
			return false
		}
	}
	return true
}

// autoCrawlResolve 相对地址 → 绝对地址，并过滤不可爬取的协议
func autoCrawlResolve(base, ref string) string {
	if !autoCrawlIsNavigableRef(ref) {
		return ""
	}
	ref = strings.TrimSpace(ref)
	baseURL, err := url.Parse(base)
	if err != nil {
		return ""
	}
	refURL, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	abs := baseURL.ResolveReference(refURL)
	abs.Fragment = ""
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return ""
	}
	return abs.String()
}

// autoCrawlNormalizeOrigin 归一化源：小写，去掉默认端口（80/443）
func autoCrawlNormalizeOrigin(origin string) string {
	origin = strings.ToLower(strings.TrimSpace(origin))
	if origin == "" {
		return ""
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return ""
	}
	host := u.Hostname()
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		return u.Scheme + "://" + net.JoinHostPort(host, port)
	}
	return u.Scheme + "://" + host
}

// autoCrawlInScope 是否落在「限定扫描范围」内且不在「跳过扫描目标」里。
// 与控制器 GetHttpScanDomain 的过滤口径一致（ScanningRange 为空 = 不限）。
func autoCrawlInScope(rawURL, scanRange, skip string) bool {
	if strings.ReplaceAll(scanRange, " ", "") != "" {
		if !autoCrawlMatchTarget(rawURL, scanRange) {
			return false
		}
	}
	if strings.ReplaceAll(skip, " ", "") != "" {
		if autoCrawlMatchTarget(rawURL, skip) {
			return false
		}
	}
	return true
}

// ─────────────── 扫描范围 / 跳过目标：规则匹配语义（2026-09-21 修订）───────────────
//
// ⚠️ 本段是**控制器 `common.MatchTarget` 的镜像实现**（节点无法 import 控制器包）。
// 两侧的规则语义、单测用例必须同步修改 —— 否则两端对"范围"的判断会打架：
// 节点按范围爬了、控制器落库时又按范围拒收（或反之），表现为"爬了却不扫"。
//
// 【用户约定】每一行都是一条前缀规则，等价于在行尾自动补 `*`：
//
//	写 a.com                → 命中 a.com 及其**子域**下的全部 URL（任意协议、任意端口、任意路径）
//	写 http://a.com         → 命中 http://a.com/x.php、http://a.com:8080/x
//	写 http://a.com/admin   → 命中 http://a.com/admin/12.php
//	写 a.com/admin          → 同上（协议可省略，规则里没写协议时不限制协议）
//	写 *.test.com           → 只命中 test.com 的**子域**（不含 test.com 本身，保留旧通配语义）
//	写 192.168.1.0/24       → 网段命中；写单个 IP → 精确命中
//
// 【主机部分卡边界】路径部分按前缀（行尾补 `*`）匹配，但**主机部分必须完整**：
// 规则 `http://a.com` **不会**命中 `http://a.com.evil.com/x`。
// 这是刻意设计 —— 范围规则是爬取的边界控制，宁可少命中也不能"看着像同域"就悄悄越界。
//
// 【协议写了就要求一致】规则带 `http://`/`https://` 时要求目标协议相同；
// 想同时覆盖 http 与 https 就**只写域名**（`a.com`）。
type autoCrawlScopeTarget struct {
	scheme   string // http / https（无协议时为空）
	host     string // 仅主机名，无端口（小写）
	hostPort string // host:port（无端口时等于 host）
	path     string // path + query（无路径时为空）
}

// autoCrawlParseScopeTarget 从目标地址拆出 scheme / 主机 / 主机:端口 / 路径+查询。
// 目标可能是完整 URL（`http://a.com/x.php`），也可能只是域名或 IP（`a.com`、`10.0.0.1`）。
func autoCrawlParseScopeTarget(raw string) autoCrawlScopeTarget {
	lower := strings.ToLower(strings.TrimSpace(raw))
	st := autoCrawlScopeTarget{}

	if u, err := url.Parse(lower); err == nil && u.Host != "" {
		st.scheme = u.Scheme
		st.host = u.Hostname()
		st.hostPort = u.Host
		st.path = u.Path
		if u.RawQuery != "" {
			st.path += "?" + u.RawQuery
		}
		return st
	}

	st.host = strings.ToLower(autoCrawlExtractHost(lower))
	st.hostPort = st.host
	if strings.Contains(lower, ":") {
		if h, p, err := net.SplitHostPort(lower); err == nil {
			st.hostPort = h + ":" + p
		}
	}
	return st
}

// autoCrawlMatchScopeHost 主机部分匹配（卡边界）
//   - 显式写了端口（`a.com:8080` / `*.test.com:8080`）：要求目标端口一致，
//     主机部分再按「通配 / 本域或子域」判断（2026-10-29 支持通配+端口组合）
//   - 含 `*`：通配匹配（保留旧语义，如 `*.test.com` 只匹配子域）
//   - 含 `:`：用户显式写了端口 → 要求 host:port 完全一致（IPv6 等无法拆分的形态）
//   - 否则：本域精确匹配，或目标是它的子域（`a.com` 覆盖 `sub.a.com`）
func autoCrawlMatchScopeHost(hostPart, targetHost, targetHostPort string) bool {
	if ruleHost, rulePort, err := net.SplitHostPort(hostPart); err == nil && rulePort != "" {
		targetPort := ""
		if _, tp, errTarget := net.SplitHostPort(targetHostPort); errTarget == nil {
			targetPort = tp
		}
		if targetPort != rulePort {
			return false
		}
		if strings.Contains(ruleHost, "*") {
			return autoCrawlWildcardMatch(targetHost, ruleHost)
		}
		return targetHost == ruleHost || strings.HasSuffix(targetHost, "."+ruleHost)
	}
	if strings.Contains(hostPart, "*") {
		return autoCrawlWildcardMatch(targetHost, hostPart)
	}
	if strings.Contains(hostPart, ":") {
		return targetHostPort == hostPart
	}
	return targetHost == hostPart || strings.HasSuffix(targetHost, "."+hostPart)
}

// autoCrawlMatchScopeRule 单条规则的匹配（语义见本段顶部注释）。rule 必须已 trim + 小写。
func autoCrawlMatchScopeRule(rule string, st autoCrawlScopeTarget) bool {
	rest := rule

	// 规则可带协议；写了就要求目标协议一致（`http://a.com` 不覆盖 https）
	if i := strings.Index(rest, "://"); i >= 0 {
		ruleScheme := rest[:i]
		if ruleScheme != "" && ruleScheme != st.scheme {
			return false
		}
		rest = rest[i+3:]
	}

	// 主机部分 = 第一个 '/' 之前；路径部分 = 其后的全部（可省略）
	hostPart := rest
	pathPart := ""
	if i := strings.Index(rest, "/"); i >= 0 {
		hostPart = rest[:i]
		pathPart = rest[i:]
	}
	if hostPart == "" {
		return false
	}
	if !autoCrawlMatchScopeHost(hostPart, st.host, st.hostPort) {
		return false
	}

	// 没写路径 → 该主机下全部路径都命中
	if pathPart == "" {
		return true
	}
	// 写了路径 → 行尾自动补 `*`（已有 `*` 则原样按通配匹配）
	pattern := pathPart
	if !strings.Contains(pattern, "*") {
		pattern += "*"
	}
	return autoCrawlWildcardMatch(st.path, pattern)
}

// autoCrawlMatchTarget 目标是否命中规则文本（每行一条，行尾自动补 `*`；支持 IP/CIDR 与 `*` 通配）。
// 与控制器 common.MatchTarget **同语义**（镜像实现，见本段顶部注释）。
func autoCrawlMatchTarget(target, rulesText string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	if rulesText == "" {
		return true
	}

	st := autoCrawlParseScopeTarget(target)
	ip := net.ParseIP(st.host)

	for _, rule := range strings.Split(rulesText, "\n") {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			continue
		}
		ruleLower := strings.ToLower(rule)

		// IP / CIDR（保持原语义）
		if strings.Contains(ruleLower, "/") {
			if _, ipNet, err := net.ParseCIDR(ruleLower); err == nil {
				if ip != nil && ipNet.Contains(ip) {
					return true
				}
				continue
			}
		}
		if ruleIP := net.ParseIP(ruleLower); ruleIP != nil {
			if ip != nil && ruleIP.Equal(ip) {
				return true
			}
			continue
		}

		// 域名 / URL 前缀规则（行尾自动补 *）
		if autoCrawlMatchScopeRule(ruleLower, st) {
			return true
		}
	}
	return false
}

// autoCrawlExtractHost 取主机名（不含端口）
func autoCrawlExtractHost(input string) string {
	input = strings.TrimSpace(input)
	if strings.Contains(input, "://") {
		if u, err := url.Parse(input); err == nil {
			return u.Hostname()
		}
	}
	if strings.Contains(input, ":") {
		if host, _, err := net.SplitHostPort(input); err == nil {
			return host
		}
	}
	return input
}

// autoCrawlWildcardMatch 通配符匹配（* 匹配任意串），与控制器 wildcardMatch 同语义
func autoCrawlWildcardMatch(target, pattern string) bool {
	if !strings.Contains(pattern, "*") {
		return target == pattern
	}
	parts := strings.Split(pattern, "*")
	index := 0
	for i, part := range parts {
		if part == "" {
			continue
		}
		pos := strings.Index(target[index:], part)
		if pos == -1 {
			return false
		}
		if i == 0 && !strings.HasPrefix(pattern, "*") && pos != 0 {
			return false
		}
		index += pos + len(part)
	}
	if !strings.HasSuffix(pattern, "*") && !strings.HasSuffix(target, parts[len(parts)-1]) {
		return false
	}
	return true
}

// autoCrawlIsStaticResource 是否静态资源（按路径扩展名判断）
func autoCrawlIsStaticResource(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	path := strings.ToLower(u.Path)
	slash := strings.LastIndexByte(path, '/')
	dot := strings.LastIndexByte(path, '.')
	if dot < 0 || dot < slash {
		return false
	}
	return autoCrawlSkipExt[path[dot+1:]]
}

// autoCrawlIsHTML 响应是否为 HTML 文档（只有 HTML 才解析链接）
func autoCrawlIsHTML(contentType string) bool {
	ct := strings.ToLower(contentType)
	return strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml")
}

// autoCrawlTLSName 协议标记（与被动流量同口径：HTTP / HTTPS）
func autoCrawlTLSName(u *url.URL) string {
	if u != nil && u.Scheme == "https" {
		return "HTTPS"
	}
	return "HTTP"
}

// autoCrawlJoinURL 把被动流量的 Domain 与 URL 拼成完整地址。
// 与控制器 common.JoinFlowURL 同语义（节点侧无该函数，此处镜像）：
// URL 已是完整地址则原样返回；否则 Domain（去尾斜杠）+ URL。
func autoCrawlJoinURL(domain, flowURL string) string {
	domain = strings.TrimSpace(domain)
	flowURL = strings.TrimSpace(flowURL)
	if flowURL == "" {
		return domain
	}
	if strings.Contains(flowURL, "://") {
		return flowURL
	}
	var out string
	if strings.HasPrefix(flowURL, "/") && domain != "" {
		out = strings.TrimRight(domain, "/") + flowURL
	} else if domain != "" {
		out = domain + "/" + strings.TrimLeft(flowURL, "/")
	} else {
		out = flowURL
	}
	if strings.Count(out, "://") != 1 {
		if domain != "" {
			return domain
		}
		return flowURL
	}
	return out
}
