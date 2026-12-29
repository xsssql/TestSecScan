package scanVuln

import (
	"context"
	"errors"
	"fmt"
	T "github.com/xsssql/tools/tools"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/TestSecScanClient/confType" // 替换为实际项目路径
	"github.com/TestSecScanClient/common"
)

// ============================================================
// Scanner 核心扫描器
// ============================================================

// ScannerOption POC 扫描器初始化选项
type ScannerOption struct {
	// ParentCtx 父级上下文，用于外部取消控制。为 nil 时使用 context.Background()
	ParentCtx context.Context
	// VulnForm 漏洞 POC 配置模版
	VulnForm *conf.VulnFormYaml
	// Flow 被动 MITM 捕获的原始流量数据包（可为 nil，表示纯主动扫描）
	Flow *conf.HttpCapturedFlow
	//全局Hook扫描流量规则
	HookRules *conf.HookRules
	// TaskIde 当前任务 ID，用于日志追踪
	TaskIde string
	// UUID 目标唯一标识符，用于日志追踪
	UUID string
	// Proxy 代理地址，如 http://127.0.0.1:8080 或 socks5://127.0.0.1:1080，空串表示不使用代理
	Proxy string
	// Timeout 每个 HTTP 请求的超时时间（秒）
	Timeout int
	// MaxRetry HTTP 请求失败时的最大重试次数（0 = 不重试）
	MaxRetry int
	// MaxResponseSize 响应体最大字节数（0 = 默认 200MB）
	MaxResponseSize int64
	// IgnoreCertErrors 是否忽略 TLS 证书错误
	IgnoreCertErrors bool
	// AllowRedirects 是否跟随 HTTP 重定向
	AllowRedirects bool
	// ScanSeed 扫描速度/深度 (1-5)，越大检测的 SQL 注入 payload 越多、扫描越慢
	// 仅对特权漏洞（内置检测逻辑）生效
	ScanSeed int64

	// VerifyMode 验证模式（2026-11-07，漏洞"重新验证"专用，见 CLAUDE.md 3.1001）：
	// 单流量包单模板的重新检测。特权检测（如 DNSLog 反连）按此放宽等待窗口——
	// 扫描时批量流量多、反连回包在批量窗口内自然到达；验证只发一针，反连回包
	// 的到达延迟（DNS TTL/平台转发）相对更显著，需要更长的确认窗口才能给结论。
	VerifyMode bool

	// EnableAppErrorCheck 是否启用全局"应用程序错误检测"（vuln-000006）
	// 任务选中的漏洞模板包含 vuln-000006 时为 true，此时所有请求的响应都会检查关键报错信息
	EnableAppErrorCheck bool
	// AppErrorVulnForm vuln-000006（应用程序错误）的漏洞模板，用于上报该全局漏洞的元数据
	AppErrorVulnForm *conf.VulnFormYaml

	// EnableS3Check 是否启用全局"S3存储桶配置"检测（vuln-000005）
	// 任务选中的漏洞模板包含 vuln-000005 时为 true，此时目录浏览/基础路径请求都会检查 S3 泄露
	EnableS3Check bool
	// S3VulnForm vuln-000005（S3存储桶）的漏洞模板，用于上报该全局漏洞的元数据
	S3VulnForm *conf.VulnFormYaml

	// EnableSensitiveCheck 是否启用全局"敏感信息匹配"检测（vuln-000007）
	// 任务选中的漏洞模板包含 vuln-000007 时为 true，此时所有请求的响应都会检查是否泄露敏感信息
	EnableSensitiveCheck bool
	// SensitiveVulnForm vuln-000007（敏感信息匹配）的漏洞模板，用于上报该全局漏洞的元数据
	SensitiveVulnForm *conf.VulnFormYaml
	// SpecialRules 全局专项漏洞规则（来自 vuln-000007 模板 MatchRule.SpecialRules）
	// 键值对形式：如 {"match":"keyword","location":"body","keyword":"pass\nemail"}，字段可自定义
	SpecialRules []conf.SpecialRule

	// SilentReport 静默模式：命中时不向控制器上报（SaveScanVuln），
	// 而是把构建的漏洞明细存到 Scanner.lastFoundDetail 供调用方读取（用于测试验证等场景）
	SilentReport bool

	// EnableTimeDeferral 耗时对比（MatchType=time）命中延迟到任务结束复验（2026-10-22，见 timeReconfirm.go）。
	// 只由**正式任务扫描链路**（scanInit 的 executeSinglePocScan / WebTaskScan）开启；
	// VerifyVuln、GUI「测试验证」、AI run_temp_poc 等即时验证入口保持 false —— 它们要的是
	// 本次执行的真/假结论，不应把结果挂到某个任务的复验队列里。
	EnableTimeDeferral bool

	// ExtraPayloads 调用方追加的检测 payload（2026-09-17 新增，AI 派发内置检测用）。
	// 语义：与内置 payload **合并去重**后使用（内置在前、保留顺序），仅对注入类内置检测生效
	// （SQLi 报错 / XSS 反射·存储 / DNSLog）。AI 判断"内置 payload 不够用"时通过它补充——
	// 与用户模板 payload（VulnForm.RequestConfigs）走同一条合并链路，不另开扫描路径。
	ExtraPayloads []string

	// MaxPayloads 单步 payload 枚举上限（2026-09-20 新增，0=不限）。
	// RequestConfig.Payloads 会按"每 payload 各跑一趟整序列"执行，请求数 = payload × 步骤数；
	// 不设上限时一个 AI 生成的 5000 条 payload 模板会把目标打爆，故由调用方按场景注入。
	MaxPayloads int

	// ── 越权访问检测（vuln-000019，2026-10-16 新增）────────────────────────────
	// AuthzMarks 任务的权限标记：数据包标识(IdeTraffic) → "high"（高权限账号）/ "low"（低权限账号）。
	// 来自任务配置 `HttpAuthzMarks`（GUI「扫描URL」表格右键「标记」写入，见 CLAUDE.md 3.665）；
	// 检测器用它判断"当前这个数据包是不是高权限标记包"——本检测器只由高权限包驱动。
	AuthzMarks map[string]string
	// AuthzLowFlows 任务里**全部低权限标记包**（含各自捕获到的请求头/请求体，供"换认证"使用）。
	// 由 scanInit 在组装选项时按标记取出；不是越权模板时为 nil（不产生任何开销）。
	AuthzLowFlows []conf.HttpCapturedFlow
}

// RequestResponseSnapshot 一次 HTTP 请求步骤的请求/响应快照
// 用于漏洞命中 (onVulnFound) 时还原完整的请求/响应数据包，写入漏洞详情 Requests 字段
type RequestResponseSnapshot struct {
	RequestMethod  string          // 请求方法 (GET/POST/PUT 等)
	RequestURL     string          // 渲染后的完整请求 URL
	RequestHeaders string          // 请求协议头文本（已合并 POC 协议头与被动流量协议头）
	RequestBody    []byte          // 请求 Body
	Cookie         string          // 请求 Cookie（已从协议头中剥离单独传递）
	Response       *T.HttpResponse // 对应响应（可能为 nil，表示该步骤请求最终失败）
	ReqAt          int64           // 请求发起时间（Unix 毫秒时间戳），用于还原 HttpCapturedFlow
	ElapsedMs      int64           // 请求发起至收到响应的耗时（毫秒，0=未知），写入漏洞详情 Requests[].TimeMs 供 GUI 数据包信息栏展示（时间盲注误报观察）

	// RawText 原始报文步骤（RequestConfig.Unsafe，2026-12-26，见 rawRequest.go）发出的**完整请求原文**。
	// 非空时证据里的请求报文原样返回，不再由 方法/URL/头/体 重新拼装（走私探测依赖精确字节）。
	RawText string

	// Responses 原始报文步骤在同一连接上读到的**各响应原文**（按到达顺序；非原始报文步骤为 nil）。
	// 请求走私检测里"发 1 个请求读回 2+ 个响应"时，第 2 个起是被走私请求的响应：
	// 漏洞详情把它们作为"请求为空、响应非空"的独立条目紧跟在该步骤之后展示（见 buildDetailForSnapshots）。
	Responses []string
}

// Scanner POC 扫描器实例（线程安全）
type Scanner struct {
	opt             ScannerOption
	tplEngine       *TemplateEngine
	lastFoundDetail *conf.VulnerabilityDetail // SilentReport 模式下命中漏洞的明细（供测试验证读取）
	verifyMode      bool                      // 验证模式（ScannerOption.VerifyMode，2026-11-07）：DNSLog 等反连类检测放宽等待窗口
	baseURL         string
	baseHost        string
	baseScheme      string
	isClosed        atomic.Bool
	ctx             context.Context    // 新增
	cancel          context.CancelFunc // 新增

	// baseDir 当前这一**趟**（pass）的目录前缀：TestDepth=single-dir 时按"域名根 + 各级目录"逐趟取值
	//（形如 `/`、`/app/`、`/a/b/`），其余深度恒为空串。由 runOnePass 在每趟开始时按
	// payloadPass.dirPrefix 赋值，renderRequestURL/{{BaseURL}} 都读它。
	//
	// 为什么需要它（2026-10-15 用户报障）：`single-dir` 的语义是"把选中的 URL 裂变为各级目录，再在每一级
	// 目录上拼接探测路径"，但原实现只把 `scheme://host` 当 baseURL、**目标 URL 的 path 被整个丢掉** ⇒
	// 部署在上下文路径下的目标（`http://host/app/…`）永远扫不到。
	// 为什么层级放在引擎里（而不是只靠派发侧裂变）：派发侧裂变只有任务链路走
	//（`ConvertPackByDepthForPoc` 对 yaml+single-dir 明确不裂变），GUI「测试验证」/ AI `run_temp_poc` /
	// VerifyVuln 都是直接拿一个流量包起扫描器 ⇒ 只有把层级展开放进引擎，所有入口的覆盖才一致。
	baseDir string

	// lastSnapshots 最近一次 Run() 扫描过程中各请求步骤的请求/响应快照
	// 单个 Scanner 的 Run() 内部是串行执行的，onVulnFound 也在 Run 内部被调用，
	// 因此该字段只会在同一个 goroutine 内读写，无需加锁。
	// ⚠️ 多趟（payload 枚举 / 目录层级）时**每趟开头都会重置**，命中证据取的就是命中那一趟。
	lastSnapshots []RequestResponseSnapshot

	// allSnapshots 跨趟累积的请求/响应快照（**仅 SilentReport 路径**，见 executeRequest 第 10.1 步）。
	// 多趟时 lastSnapshots 只剩最后一趟，而 GUI「测试验证」/ AI run_temp_poc 需要看到"整次执行
	// 到底发了哪些包"（否则会误判"模版只探了一个目录层级"）⇒ 在这里累积。
	// 任务链路（SilentReport=false）**不累积**：每趟的响应体都要留在内存里，层级×步骤放大后会明显
	// 抬高单任务内存峰值。
	allSnapshots []RequestResponseSnapshot

	// privReqNum 特权漏洞扫描期间累计的 HTTP 请求数（作为 Run() 返回的 packageNum）
	privReqNum int64

	// notFoundBaseline 该域名"不存在的页面"(404) 基线响应体
	// 由 ensureNotFoundBaseline 建立（随机访问几个不存在的路径取代表性响应），
	// 用于相似度对比：避免某些页面会跳转到特定页面（登录页/首页/统一404页）导致的误报。
	notFoundBaseline []byte

	// reportedAppErrors 已上报过的应用错误去重表（键: URL|错误签名），防止同一错误重复上报
	reportedAppErrors map[string]bool

	// reportedS3Buckets 已上报过的 S3 存储桶泄露去重表（键: URL），防止重复上报
	reportedS3Buckets map[string]bool

	// reportedSensitive 已上报过的敏感信息去重表（键: URL|规则描述），防止重复上报
	reportedSensitive map[string]bool

	// sensitiveRulesLoaded 敏感信息规则是否已加载（避免重复读取规则文件）
	sensitiveRulesLoaded bool

	// privHitKeywords / privHitMatchRule / privHitText 特权漏洞命中高亮数据（2026-09-09）
	// 由特权检测器确认命中时填充（addPrivHitKeyword / privHitMatchRule / setPrivHitText），
	// buildVulnDetail 写入漏洞明细的 SensitiveKeywords/SensitiveMatchRule/SensitiveText 字段，
	// GUI 漏洞详情在请求/响应原文中金黄高亮（与敏感信息检测同款链路）。
	// 单个 Scanner 的 Run() 串行执行，与 lastSnapshots 同理无需加锁。
	privHitKeywords  []string
	privHitMatchRule string
	privHitText      string

	// hitPayload 命中的 payload（payload 多趟模式下由 Run 记录，供证据展示；单趟模式为空）
	hitPayload string

	// ── POC 判定提示（2026-12-16）：命中步骤声明的 PayloadJudge 三字段的**渲染值** ──
	// executeRequest 渲染每个请求步骤时，若该步骤声明了 PayloadJudge*，用与请求 URL **完全相同的
	// 渲染上下文**（同一 ctx、本步骤 AdditionalParams 已解析、payload 变量已绑定）渲染并记录
	// "最后一个非空"值——多步骤 POC 任意步骤都可声明，提示取声明过的最后一步。
	// 多趟（payload 枚举/目录层级）时每趟重渲染，命中趟的值即最后写入的值。
	// buildVulnDetail 随明细上报；串行执行无需加锁。
	judgeKind string
	judgeItem string
	judgeHint string
	// hitPass 首次命中的那一趟（payload/目录前缀），供耗时对比漏洞在任务结束时原样复验
	// （2026-10-22：只重跑命中那一趟，不把整份多趟 POC 全部重发一遍）。
	// hitPassSet 区分"零值趟（单趟无 payload、无目录前缀）"与"还没命中过"。
	hitPass    payloadPass
	hitPassSet bool

	// passVars 当前这一趟请求阶段渲染出的上下文变量快照（$var= 附加参数定义、payload 变量、
	// OOB 变量等；不含 _resp_*/_req_* 响应引用——匹配阶段会按本趟响应重新落）。
	// 2026-11-21 新增：匹配阶段（evalMatchRules）此前新建上下文，请求期定义的 $var=
	// 变量对匹配规则不可见——`$num=999999`（SQLi 校验值）在请求里用、在匹配里却求不出来，
	// 语料转写的 SQLi POC（{{md5(num)}} 判据）全部静默不命中。每趟更新，串行无需加锁。
	passVars map[string]string

	// ── 判定留痕与通用命中高亮（2026-10-16，见 matcher.go 的「判定留痕」注释块）──
	// matchEvidence 最近一次匹配规则评估的逐条留痕（规则定义 + 是否成立 + 实际命中内容），
	// buildVulnDetail 随漏洞明细上报，GUI 漏洞详情「判定规则」区块展示"凭什么判定这是漏洞"。
	// 每次评估（每趟 payload/目录层级）在 evalMatchRules 开头重置；命中即停 ⇒ 留痕就是命中那一趟的。
	matchEvidence []conf.MatchEvidence
	// pocHitKeywords / pocHitText 通用 POC 命中的"命中内容高亮"数据：匹配到的原文 + 首个命中处
	// 前后各 200 字符窗口。buildVulnDetail 在 Sensitive* 为空时写入 —— 特权/敏感/应用错误检测器
	// 已有自己的证据文本（privHit*），不覆盖。
	pocHitKeywords []string
	pocHitText     string

	// ── 任务级页面编码：响应解码文本的单槽缓存（2026-10-11）──
	// 同一条响应会被"多条规则 × 多个匹配部位"反复取解码文本，而解码是 O(响应体大小)。
	// 缓存最近一条即可覆盖匹配循环的访问模式（详见 TaskCharset.go 的 respBodyText）。
	// 加锁是为了防御特权引擎可能的多 goroutine 复用（无竞争时开销可忽略）。
	respTextMu  sync.Mutex
	respTextKey *T.HttpResponse
	respTextVal string

	// ── 模板级 OOB（反连）执行上下文（2026-09-20，见 oobTemplate.go）──
	// 每次 Run() 生成一个 token，反连域名里带着该 token，因此"回连命中"天然与
	// **这一次模版执行**关联（按 token 反查命中即可确认是哪个模板/目标触发的）。
	// Run() 内部串行访问，无需加锁。
	oobToken      string // 本次执行的唯一标记（不以 v 开头；v 前缀是平台 oracle 通道保留）
	oobDomain     string // 本次执行的反连域名（token + 平台配置拼出；平台未配置时为空）
	oobOracleRoot string // 内网/离线 oracle 校验的根域名（v{token}.{root}）
	oobSent       bool   // 本次执行的反连域名是否真的发出去过（没发出就不必等回连）

	// ── 原始报文连接（2026-12-26，见 rawRequest.go）──
	// rawConn 当前持有的原始 TCP/TLS 连接：Unsafe 步骤按 ReuseConn 决定复用还是新开；
	// 每趟开头与 Close() 关闭。runOnePass 串行执行，无需加锁。
	rawConn net.Conn
	// rawRespIdx / rawRespBytes 最近一个原始报文步骤的序号与读到的完整字节流（供 storeResponseInContext
	// 把 {{resp:N:raw}} 置为真实原始字节，而不是"状态行+头+体"重新拼装）。
	rawRespIdx   int
	rawRespBytes []byte

	// maxPayloads 单步 payload 枚举上限（0=不限；由 ScannerOption.MaxPayloads 注入，
	// 用于拦住"AI 生成 5000 条 payload"把目标打爆的情况）
	maxPayloads int
}

// HitPayload 命中的 payload 原文（payload 多趟模式；单趟/未命中返回空）
func (s *Scanner) HitPayload() string { return s.hitPayload }

// JudgeKind / JudgeItem / JudgeHint 命中步骤的判定提示渲染值（2026-12-16；模板未声明返回空）
func (s *Scanner) JudgeKind() string { return s.judgeKind }
func (s *Scanner) JudgeItem() string { return s.judgeItem }
func (s *Scanner) JudgeHint() string { return s.judgeHint }

// MatchEvidence 最近一次匹配规则评估的逐条判定留痕（2026-11-10）：
// 供 GUI「测试验证」运行结果渲染"匹配第几组规则是否成功/判断条件/对比值"胶囊。
// evalMatchRules 每次评估前会复位，多趟时取的是命中那一趟（或最后一趟）的留痕；未评估返回空。
func (s *Scanner) MatchEvidence() []conf.MatchEvidence { return s.matchEvidence }

// PocHitKeywords 最近一次匹配命中的可高亮关键字（GUI 在返回包里金黄高亮；未命中返回空）
func (s *Scanner) PocHitKeywords() []string { return s.pocHitKeywords }

// LastFoundDetail 返回静默模式下最后命中的漏洞明细（SilentReport=true 时 onVulnFound 保存）
// 供测试验证等场景读取；未命中返回 nil
func (s *Scanner) LastFoundDetail() *conf.VulnerabilityDetail {
	return s.lastFoundDetail
}

// NewScanner 创建并初始化 POC 扫描器
func NewScanner(opt ScannerOption) (*Scanner, error) {
	const fn = "NewScanner"

	if opt.VulnForm == nil {
		err := fmt.Errorf("VulnForm 不能为空")
		_ = conf.TaskError(opt.TaskIde, conf.LogOption{TargetUUID: opt.UUID, LangKey: "scan.NewScanner-01"}, fn, err)
		return nil, err
	}
	if !opt.VulnForm.Enabled {
		// 2026-09-20 修复两处：
		//  1) **占位符与实参数量不符**：语言串原为 `POC [%s] 未启用 %v`（两个占位符），
		//     而这里只传了一个实参（且 err 本身已含完整说明）→ 日志出现 `%!v(MISSING)`。
		//     现在串里只留 POC 标识一个占位符，实参就是标识。
		//  2) **标识回退**：`Name` 可能为空（POC 表单缺元数据时实测就是空），
		//     日志会变成无从下手的 `POC [] 未启用`。改为回退到 `VulnIde`。
		id := strings.TrimSpace(opt.VulnForm.Name)
		if id == "" {
			id = opt.VulnForm.VulnIde
		}
		err := fmt.Errorf("POC [%s] 未启用，跳过扫描", id)
		// 2026-11-22 降级为 WARN：停用 POC 被拒是"任务清单带了停用 ID"的兜底路径，
		// 扫描照常继续、不是失败——按 ERROR 汇报曾让一个任务刷出 414 条错误日志。
		// 主关口在控制器 GetScanPoc（不下发）与 DeepCopyVulnFormYamlList（汇总跳过）。
		conf.TaskWarn(opt.TaskIde, conf.LogOption{TargetUUID: opt.UUID, LangKey: "scan.NewScanner-02"}, "", id)
		return nil, err
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 15
	}

	// HookRules 空值兜底（2026-11-08）：外部直调 ScannerOption 未传 HookRules 时，
	// 匹配链路 CheckMatchHookRules → DeepCopyHookRules 会对空指针解引用 panic。
	// 生产链路（任务扫描与 RunPocTest）总是先构造 HookRules 再传入，此兜底只
	// 影响测试/外部调用方——与 VulnForm/ParentCtx/Timeout 的兜底口径一致。
	if opt.HookRules == nil {
		opt.HookRules = new(conf.HookRules)
		opt.HookRules.Rules = make([]conf.HookList, 0)
		DeepCopyHookRules(opt.HookRules)
	}

	// ParentCtx 为空时降级为 Background，保持向后兼容
	parentCtx := opt.ParentCtx
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	// 父取消 → 子自动取消
	ctx, cancel := context.WithCancel(parentCtx)
	s := &Scanner{
		opt:         opt,
		tplEngine:   newTemplateEngine(),
		ctx:         ctx,
		cancel:      cancel,
		maxPayloads: opt.MaxPayloads,
		verifyMode:  opt.VerifyMode,
	}

	// 模版渲染诊断 → 任务日志告警（2026-10-15 新增）。
	//
	// 模版里出现"引擎不认识的写法"（nuclei 的 {{变量}} 占位符、别人的模板引擎语法、
	// payload 正文里与内置函数同名的代码）时，引擎按字面量原样发出而不是中断请求——
	// 但**必须留痕**：否则用户只能看到"这个 POC 没命中"，无从知道模版里有一段没生效。
	//
	// 走 TaskWarn 而不是 TaskError：请求照常发出、扫描照常继续，这不是一次失败，
	// 而是"这份模版值得改一改"的提示。同一片段在一个 POC 内只报一次（引擎侧去重），
	// 避免 payload 枚举把任务日志刷满。
	s.tplEngine.SetDiagnoseHook(func(d TemplateDiag) {
		conf.TaskWarn(opt.TaskIde, conf.LogOption{TargetUUID: opt.UUID, LangKey: "scan.template-01"}, "",
			d.Tag, d.Reason)
	})

	if err := s.resolveBaseURL(); err != nil {
		cancel() // 初始化失败时释放资源
		_ = conf.TaskError(opt.TaskIde, conf.LogOption{TargetUUID: opt.UUID, LangKey: "scan.NewScanner-03"}, fn, err)
		return nil, err
	}

	return s, nil
}

// resolveBaseURL 从 Flow.URL 或构造 URL 中提取 BaseURL / Host / Scheme
func (s *Scanner) resolveBaseURL() error {
	if s.opt.Flow == nil {
		return fmt.Errorf("flow为空")
	}

	// ==========================
	// 优先从 URL 提取
	// ==========================
	rawURL := strings.TrimSpace(s.opt.Flow.URL)
	if rawURL != "" && rawURL != "/" {
		u, err := url.Parse(rawURL)
		if err == nil && u.Host != "" {

			s.baseScheme = u.Scheme
			s.baseHost = u.Host
			s.baseURL = fmt.Sprintf("%s://%s", u.Scheme, u.Host)

			return nil
		}
	}

	// ==========================
	// URL提取失败，从Domain提取
	// ==========================
	// ws:// / wss:// 的 Domain（WebSocket 握手行，旧版本抓到的）归一成 http/https：握手在 HTTP 语义上
	// 就是普通请求，扫描按同协议发 HTTP 即可（2026-12-27）。
	rawDomain := common.NormalizeWSScheme(strings.TrimSpace(s.opt.Flow.Domain))
	if rawDomain == "" {
		return fmt.Errorf("无法确定扫描目标")
	}

	// Domain可能是：
	//
	// a.x.com
	// https://a.x.com
	// http://a.x.com:8080
	//
	if strings.HasPrefix(rawDomain, "http://") ||
		strings.HasPrefix(rawDomain, "https://") {
		u, err := url.Parse(rawDomain)
		if err == nil && u.Host != "" {

			s.baseScheme = u.Scheme
			s.baseHost = u.Host
			s.baseURL = fmt.Sprintf("%s://%s", u.Scheme, u.Host)

			return nil
		}
	}

	// ==========================
	// Domain只是纯域名
	// ==========================
	s.baseHost = rawDomain
	tls := strings.ToLower(strings.TrimSpace(s.opt.Flow.TLS))

	switch tls {
	case "https", "tls":
		s.baseScheme = "https"
	default:
		s.baseScheme = "http"
	}

	s.baseURL = fmt.Sprintf("%s://%s", s.baseScheme, s.baseHost)

	return nil
}

// Run 执行 POC 扫描，依序发送 RequestConfigs 中的所有请求，最终进行匹配验证
//
// 执行形态（"趟" = 两个维度相乘，2026-10-15 补目录维度）：
//   - **单趟**（默认）：RequestConfigs 每步各执行一次，最后统一做匹配判定。
//   - **payload 多趟**：某一步声明了 `Payloads`（见 conf.RequestConfig）时，**整个步骤序列
//     按每个 payload 各跑一趟**（每趟之间上下文/响应/快照全部重置），每趟结束后立即做匹配判定；
//     任一趟命中即判定 POC 命中并记录该 payload。命中详情（含该趟的真实请求/响应）供证据留存。
//   - **目录多趟**（`TestDepth: single-dir`）：目标 URL 先按 DirScanLevels 裂成"域名根 + 各级目录"，
//     每级各跑一趟整序列（请求地址 = ⟨该级目录⟩ + ⟨模版里的探测路径⟩，见 baseDir/templateBaseURL）。
//     两个维度同时存在时按"目录层级外层 × payload 内层"展开（一个目录里先把 payload 跑完再进下一级）。
//
// 为什么每趟重跑整个序列（而不是只重发变化的那一步）：payload/目录那一步常依赖前序步骤的状态
// （如先登录拿 token 再注入），且不同趟之间共享会话会互相污染。整趟重跑是唯一"可预测且正确"的口径；
// 代价是请求数 = 目录层数 × payload 数 × 步骤数（故 payload 有上限，见 scanInit；目录层数由 URL 决定）。
//
// 命中即停：任一趟命中后，除非那一步声明了 `PayloadNoStop`，否则**不再跑后续趟次**
// （含后续目录层级）—— 命中已确定，后续探测只会白花请求。因此"同一组件在多个目录层级都被探到"
// 只会上报一条（命中那一趟的真实请求/响应），不会像"每个层级一个独立任务"那样重复上报。
//
// 返回值:
//   - packageNum: int 表示请求包总数
//   - found: true 表示漏洞命中
//   - err:   扫描过程中发生的非预期错误
func (s *Scanner) Run() (packageNum int64, found bool, err error) {
	const fn = "Scanner.Run"

	// 特权漏洞：不使用 yaml 模板检测，走内置漏洞检测逻辑（SQL注入/XSS/未授权等，按 VulnIde 分发）
	if s.opt.VulnForm != nil && s.opt.VulnForm.PrivilegeVuln == 1 {
		return s.runPrivilegeVulnScan()
	}

	if s.opt.VulnForm == nil || len(s.opt.VulnForm.RequestConfigs) == 0 {
		err = fmt.Errorf("POC [%s] 没有配置请求步骤", s.opt.VulnForm.Name)
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.Run-01"}, fn, err)
		return packageNum, false, err
	}

	passes, pErr := s.buildPayloadPasses()
	if pErr != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.Run-04"}, fn, pErr)
		return packageNum, false, pErr
	}

	// 模板级 OOB：整个 Run() 共用一个 token。为什么不是每个 payload 趟次一个：
	// DNS 回连有 3~5 秒延迟，若按趟次分配，第 N 趟发出的回连可能在 N+1 趟才到达，
	// 而那一趟的 token 已经变了 → 命中丢失。按"整次模版执行"分配，后续趟次也能看到前面的命中。
	s.initOobForRun()

	// 跨趟快照容器（仅 SilentReport 路径会往里写）在每次 Run 开头清空
	s.allSnapshots = nil

	for _, pass := range passes {
		passFound, passErr, aborted := s.runOnePass(pass, &packageNum)
		if aborted {
			// 执行条件不满足/被取消：按"本 POC 未命中"结束（与单趟语义一致）
			return packageNum, found, passErr
		}
		if passErr != nil {
			return packageNum, false, passErr
		}
		if passFound {
			found = true
			s.hitPayload = pass.label
			if !s.hitPassSet {
				s.hitPass = pass
				s.hitPassSet = true
			}
			if !s.payloadNoStop() {
				break
			}
		}
	}

	if found {
		s.onVulnFound()
	}
	return packageNum, found, nil
}

// payloadPass 一趟执行：payload 为空串表示"本趟不枚举 payload"（模板里没有 payload 步骤）
type payloadPass struct {
	label     string // 展示/证据用的 payload 原文（不枚举 payload 时为空）
	stepIndex int    // 声明了 Payloads 的步骤索引（-1=本趟不枚举 payload）
	value     string // 本趟要绑定的 payload
	varName   string // 绑定到的变量名

	// dirPrefix 本趟的目录前缀（TestDepth=single-dir ⇒ 域名根 + 各级目录逐趟取值，形如 `/`、`/a/`；
	// 其余深度恒为空串）。由 runOnePass 落到 Scanner.baseDir，供 renderRequestURL/{{BaseURL}} 使用。
	// 见 dirScanPassLevels。
	dirPrefix string
}

// dirScanPassLevels 本模版要逐级探测的目录清单（"趟"的第二维）。
//
//   - `TestDepth: single-dir`（目录扫描）返回多级（域名根 + 各级目录，见 DirScanLevels）；
//   - `TestDepth: single-domain`（域名扫描）若该流量包被标记为「根域名」（Flow.RootPath 非空/非 "/"），
//     返回该站点根路径作为**唯一前缀** —— 于是模版的相对路径拼到 `http://a.com/pass/` 之后，
//     而不是主机根；未标记的包 RootPath 为空，仍返回空前缀（行为与历史完全一致）。
//   - 其余深度返回单级空前缀。
//
// ★为什么把层级展开放在引擎里（2026-10-15）：目录扫描的覆盖此前只由**派发侧裂变**提供
// （`ConvertPackByDepth`），而派发链只有任务链路走 —— GUI「测试验证」、AI `run_temp_poc`、
// VerifyVuln 这些入口都是直接拿一个流量包起扫描器，于是"选中 http://host/app/index.php 只探 /app/…"
// 与"只探主机根"两种行为在不同入口下打架。搬进引擎后：所有入口同一套覆盖，且 yaml 模版在派发侧
// 不再裂变（`ConvertPackByDepthForPoc`）⇒ 同一层级不会被扫两遍。
func (s *Scanner) dirScanPassLevels() []string {
	if s.opt.VulnForm == nil {
		return []string{""}
	}
	depth := strings.TrimSpace(s.opt.VulnForm.TestDepth)
	switch depth {
	case "single-dir":
		flowURL := ""
		if s.opt.Flow != nil {
			flowURL = s.opt.Flow.URL
		}
		return DirScanLevels(flowURL)
	case "single-domain":
		// 根域名标记（2026-10-21，见 rootDomain.go）：只在该包被标记时生效。
		if s.opt.Flow != nil {
			if root := NormalizeRootPath(s.opt.Flow.RootPath); root != "/" {
				return []string{root}
			}
		}
		return []string{""}
	default:
		return []string{""}
	}
}

// buildPayloadPasses 解析执行趟次。
//
// 两个维度相乘（先目录层级、后 payload 枚举）：
//   - **目录层级**（仅 single-dir）：域名根 + 各级目录各跑一趟（见 dirScanPassLevels）；
//   - **payload 枚举**：只有**一个**步骤可以声明 Payloads —— 两个步骤同时枚举会产生"组合语义"
//     （zip 还是 cross？），那是批量请求（AI 侧 batch_request）该干的事，yaml 模板保持单变量枚举
//     以免语义含糊。
func (s *Scanner) buildPayloadPasses() ([]payloadPass, error) {
	idx, varName := -1, ""
	var payloads []string
	for i := range s.opt.VulnForm.RequestConfigs {
		cfg := &s.opt.VulnForm.RequestConfigs[i]
		if len(cfg.Payloads) == 0 {
			continue
		}
		if idx >= 0 {
			return nil, fmt.Errorf("只允许一个请求步骤声明 Payloads（第 %d 与第 %d 步都声明了）；"+
				"多变量组合请用 AI 的 batch_request 工具", idx+1, i+1)
		}
		idx = i
		payloads = cfg.Payloads
		varName = strings.TrimSpace(cfg.PayloadVar)
		if varName == "" {
			varName = "payload" // 默认变量名：模板里写 $payload
		}
	}

	// payload 维度的趟次
	base := []payloadPass{{label: "", stepIndex: -1}}
	if idx >= 0 {
		if s.maxPayloads > 0 && len(payloads) > s.maxPayloads {
			return nil, fmt.Errorf("第 %d 步声明了 %d 条 payload，超过上限 %d——请减少 payload 或改用 AI 的 batch_request 工具",
				idx+1, len(payloads), s.maxPayloads)
		}
		base = make([]payloadPass, 0, len(payloads))
		for _, p := range payloads {
			base = append(base, payloadPass{label: p, stepIndex: idx, value: p, varName: varName})
		}
	}

	// 目录维度 × payload 维度：一个目录层级内先把 payloads 跑完，再进下一级
	levels := s.dirScanPassLevels()
	if len(levels) <= 1 {
		if len(levels) == 1 {
			for i := range base {
				base[i].dirPrefix = levels[0]
			}
		}
		return base, nil
	}
	passes := make([]payloadPass, 0, len(levels)*len(base))
	for _, lv := range levels {
		for _, b := range base {
			b.dirPrefix = lv
			passes = append(passes, b)
		}
	}
	return passes, nil
}

// payloadNoStop 是否命中后仍继续跑完所有 payload（读声明了 Payloads 的那一步）
func (s *Scanner) payloadNoStop() bool {
	for i := range s.opt.VulnForm.RequestConfigs {
		if len(s.opt.VulnForm.RequestConfigs[i].Payloads) > 0 {
			return s.opt.VulnForm.RequestConfigs[i].PayloadNoStop
		}
	}
	return false
}

// runOnePass 执行一趟（全部请求步骤 + 匹配判定）。
//
// 返回 (是否命中, 错误, 是否中止)。中止=执行条件不满足或被取消，调用方按"未命中"收尾。
func (s *Scanner) runOnePass(pass payloadPass, packageNum *int64) (bool, error, bool) {
	const fn = "Scanner.runOnePass"

	// 每趟都从干净状态开始：上一趟的响应/快照/变量都不能泄漏到下一趟
	// （否则 payload 之间会互相污染，且 {{resp:N:*}} 会指向上一趟的包）
	s.lastSnapshots = nil
	// 原始报文连接同理：连接不跨趟复用（上一趟走私探测留下的连接状态不能带进下一趟）
	s.closeRawConn()
	s.rawRespIdx, s.rawRespBytes = -1, nil

	// 本趟的目录前缀（single-dir 逐级取值；其余深度为空串）——必须在下方的 ctx 与任何渲染之前落到 s.baseDir
	s.baseDir = pass.dirPrefix

	ctx := newTemplateContext()
	ctx.set("BaseURL", s.templateBaseURL())
	ctx.set("Host", s.baseHost)
	ctx.set("Scheme", s.baseScheme)
	ctx.setFlow(s.opt.Flow)
	ctx.setSnapshots(nil)

	// 模板级 OOB：把本次执行的反连 token/域名注入为变量（$oobToken / $oobDomain / $oobURL），
	// 模版里直接写 $oobDomain 即可——用变量而非函数，是为了让匹配阶段（另一个上下文对象）
	// 也能拿到同一组值，从而把"回连命中"关联回这一次模版执行。
	s.injectOobVars(ctx)

	// 绑定本趟 payload：模板里通过 $变量名 引用（Url/Headers/PostData/AdditionalParams 均可）
	if pass.stepIndex >= 0 {
		// 逐趟用 RenderPayload 渲染：payload 里主动写的已注册函数（{{randStr}}）每趟取新值，
		// 而未注册的 `{{...}}`（SSTI 的 {{7*7}}）按字面量保留——按普通 Render 会整步报错，
		// 让这类模版在所有目标上静默不命中。
		payload := pass.value
		if rendered, err := s.tplEngine.RenderPayload(payload, ctx); err == nil {
			payload = rendered
		}
		ctx.set(pass.varName, payload)
	}

	responses := make([]*T.HttpResponse, 0, len(s.opt.VulnForm.RequestConfigs))

	// ---- 依序执行请求 ----
	for i, reqCfg := range s.opt.VulnForm.RequestConfigs {
		if s.isClosed.Load() {
			return false, fmt.Errorf("扫描器已终止"), true
		}

		// POC 执行条件：本请求步骤执行前判断，不满足则终止本 POC（不再执行后续步骤）
		if strings.TrimSpace(reqCfg.ExecuteCondition) != "" && !s.EvalExecCondition(reqCfg.ExecuteCondition, &reqCfg) {
			conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.execCondition-01"}, "",
				i+1, reqCfg.ExecuteCondition)
			return false, nil, true
		}

		resp, execErr := s.executeRequest(i, reqCfg, ctx, s.opt.VulnForm, s.opt.HookRules, packageNum)
		// 全局扫描过滤规则门禁命中：本 POC 不适用，按"未命中"结束本趟（不打 TaskError，
		// 否则一次大批量扫描会刷出成千上万条"请求执行失败"，把真正的扫描错误淹没）
		if errors.Is(execErr, errScanFilterBlocked) {
			return false, nil, true
		}
		if execErr != nil {
			_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.Run-02"}, fn,
				fmt.Errorf("第 %d 个请求执行失败: %w", i+1, execErr))
			responses = append(responses, nil)
			// 将 nil 响应也记录（保持索引对齐）
			s.storeResponseInContext(ctx, i, nil)
			continue
		}

		responses = append(responses, resp)

		// 将响应数据存入上下文，供后续请求和匹配规则通过 {{resp:N:*}} 引用
		s.storeResponseInContext(ctx, i, resp)

		select {
		case <-s.ctx.Done():
			return false, fmt.Errorf("任务已被取消: %w", s.ctx.Err()), true
		default:
		}
	}

	// ---- 执行匹配规则 ----
	// 2026-10-15：evalMatchRules 内部已把"单条判据求值失败"降级为 Debug + 按不命中处理
	//（见 matcher.go 的口径说明），正常路径不再返回错误；这里的分支保留给未来的致命错误。
	//
	// 2026-11-21：把本趟请求期定义的变量（$var= 附加参数、payload 变量）快照给匹配阶段——
	// 匹配上下文是新建的，不带这个快照的话 `{{md5(num)}}` 这类"请求里定义、匹配里使用"
	// 的判据永远求不出值（语料转写 SQLi POC 静默失效的根因之一）。
	s.passVars = ctx.varsSnapshot()
	hit, err := s.evalMatchRules(responses)
	if err != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.Run-03"}, fn, err)
		return false, err, false
	}
	return hit, nil, false
}

// storeResponseInContext 将单个响应的关键字段存入上下文
//
// 存储键格式:
//   - _resp_{N}_body    响应体文本
//   - _resp_{N}_status  状态码字符串
//   - _resp_{N}_headers 原始响应头
//   - _resp_{N}_cookie  Cookie 头值
//   - _resp_{N}_raw     完整原始响应（StatusLine + Headers + Body）
//
// 同时维护 "last" 别名，始终指向最新一个响应。
// 模版函数 {{resp:N:body}} / {{resp:last:body}} 通过查询这些上下文键来获取数据。
func (s *Scanner) storeResponseInContext(ctx *TemplateContext, index int, resp *T.HttpResponse) {
	idxStr := strconv.Itoa(index)
	if resp == nil {
		// 请求失败，写入空值保持索引对齐
		for _, field := range []string{"body", "status", "headers", "cookie", "raw"} {
			ctx.set(fmt.Sprintf("_resp_%s_%s", idxStr, field), "")
			ctx.set(fmt.Sprintf("_resp_last_%s", field), "")
		}
		return
	}

	// 任务级页面编码（2026-10-11）：上下文里一律存 **UTF-8 文本**。
	// 否则 GBK 响应的字节串被 POC 用 {{resp:N:xxx}} 取出来、再拼进下一个请求体，
	// 出站时又按 GBK 编一次 ⇒ 二次编码（乱码）；统一 UTF-8 后"入站解码 / 出站编码"
	// 才是一对可逆操作。
	body := s.respBodyText(resp)
	status := strconv.Itoa(resp.StatusCode)
	raw := responseStatusLine(resp) + "\r\n" + resp.RawHeaders + "\r\n" + body
	if s.rawRespIdx == index && s.rawRespBytes != nil {
		// 原始报文步骤：Body 本身就是连接上读到的完整字节流，{{resp:N:raw}} 直接给原文
		raw = body
	}

	for _, pair := range []struct{ field, val string }{
		{"body", body},
		{"status", status},
		{"headers", resp.RawHeaders},
		{"cookie", resp.Cookie},
		{"raw", raw},
	} {
		ctx.set(fmt.Sprintf("_resp_%s_%s", idxStr, pair.field), pair.val)
		ctx.set(fmt.Sprintf("_resp_last_%s", pair.field), pair.val)
	}
}

// storeRequestInContext 将请求的关键字段存入上下文（供后续步骤通过 {{req:N:url}} 等引用）
func (s *Scanner) storeRequestInContext(ctx *TemplateContext, index int, method, reqURL string) {
	idxStr := strconv.Itoa(index)
	ctx.set(fmt.Sprintf("_req_%s_url", idxStr), reqURL)
	ctx.set(fmt.Sprintf("_req_%s_method", idxStr), method)
	ctx.set("_req_last_url", reqURL)
	ctx.set("_req_last_method", method)
}

// executeRequest 渲染并发送单个 RequestConfig，支持失败重试
//
// packageNum http请求数
func (s *Scanner) executeRequest(idx int, cfg conf.RequestConfig, ctx *TemplateContext, vuln *conf.VulnFormYaml, hookRules *conf.HookRules, packageNum *int64) (*T.HttpResponse, error) {
	const fn = "Scanner.executeRequest"

	// 原始报文步骤（Unsafe，2026-12-26，见 rawRequest.go）：不经 HTTP 客户端，按字节直发
	if cfg.Unsafe {
		return s.executeRawRequest(idx, cfg, ctx, vuln, hookRules, packageNum)
	}

	// 0. 更新上下文快照（随请求步骤增长），供 GetResp*/取值函数在渲染时引用
	ctx.setSnapshots(s.lastSnapshots)

	// 1. 优先解析本请求包的 AdditionalParams（变量定义最先渲染，可供 URL/Headers/Body 引用）
	if cfg.AdditionalParams != "" {
		if err := s.tplEngine.ParseAdditionalParams(cfg.AdditionalParams, ctx); err != nil {
			_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-01"}, fn, err)
			return nil, err
		}
	}

	// 2. 渲染请求 URL
	renderedURL, err := s.renderRequestURL(cfg, ctx)
	// 日志带上"哪个漏洞"（用户报障：节点日志只有请求 URL，出问题无法定位是哪个 POC）
	//
	// 2026-10-15：改走**任务日志**（log/task/<taskIde>/）。用户要求"任务相关的日志必须放到
	// log/task/<task>/ 任务日志里"——这是一条典型的任务维度记录（本任务为哪个 POC 构造了哪个
	// 请求、走了哪个代理），此前落在系统日志里且不带任务归属，用户在任务日志里看不到任何
	// "POC 到底发了什么请求"，只能看到一个空白的任务日志。同处其它行早已用 TaskError 口径。
	conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.scanner-01"},
		"", renderedURL, s.vulnRefOf(), s.opt.Proxy)

	if err != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-02"}, fn, err)
		return nil, err
	}

	// 2.1 payload 判定提示渲染（2026-12-16）：该步骤声明了 PayloadJudge* 时，用与请求 URL **同一渲染
	// 上下文**（同 ctx、本步骤 AdditionalParams 已解析、payload 变量已绑定）渲染判定关键片段与
	// 自定义原理名——保证"判定提示里展示的值"与"实际发出的请求"一致（用户口径）。
	// 与 URL/Headers/Body 的"渲染报错即终止"不同：提示是展示性信息，渲染失败按原样保留，绝不中断扫描。
	if v := strings.TrimSpace(cfg.PayloadJudgeKind); v != "" {
		s.judgeKind = strings.ToLower(v)
	}
	if strings.TrimSpace(cfg.PayloadJudgeItem) != "" {
		s.judgeItem = s.renderJudgeText(cfg.PayloadJudgeItem, ctx)
	}
	if strings.TrimSpace(cfg.PayloadJudgeHint) != "" {
		s.judgeHint = s.renderJudgeText(cfg.PayloadJudgeHint, ctx)
	}

	// 3. 渲染协议头
	renderedHeaders, err := s.tplEngine.Render(cfg.Headers, ctx)
	if err != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-03"}, fn, err)
		return nil, err
	}

	// 4. 合并被动流量协议头（POC 协议头优先级最高）
	mergedHeaders := s.mergeHeaders(renderedHeaders)

	// 5. 渲染 POST Body
	renderedBody, err := s.tplEngine.Render(cfg.PostData, ctx)
	if err != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-04"}, fn, err)
		return nil, err
	}

	// 6. 提取 Cookie（从合并后协议头剥离，单独传递给 HttpUrl）
	//    2026-09-20：再并入本趟次已建立的会话 Cookie —— 模版/被动流量里显式写的 Cookie 优先级最高，
	//    同名时覆盖会话值；会话里多出来的 Cookie 追加在后。这样"先登录、再带会话访问受保护接口"
	//    的两步模版才能成立（会话来源见 TemplateContext.cookieJar）。
	cookie := mergeSessionCookie(ctx.cookiesHeader(), extractCookieFromHeaders(&mergedHeaders))

	// 7. 记录请求信息到上下文（供后续步骤通过 {{req:N:url}} 引用）
	s.storeRequestInContext(ctx, idx, cfg.Method, renderedURL)

	// 7.1 模板级 OOB：若本次执行的反连域名出现在 URL/协议头/请求体里，标记"已发出"。
	//     没发出的趟次（如 payload 枚举里的 sleep 载荷）不必等回连，避免白等一个等待窗口。
	s.markOobSent(renderedURL, renderedHeaders, renderedBody)

	// 8. 组装请求参数（渲染结果在重试期间不会变化，提前组装一次即可，重试时复用同一份请求参数）
	//
	// 任务级页面编码（2026-10-11）：**出站按目标站点编码** —— POC 里的中文 payload
	// （以及 URL 参数、自定义协议头里的中文）必须先转成站点字节再发，否则 GBK 站点
	// 收到的是 UTF-8 字节流，按 GBK 解出来是乱码，注入/POC 全部失效。
	// 恒等（UTF-8 站点 / 未启用 / Auto 未探明）时下面三次转换都是**逐字节原样返回**，
	// 既有行为零改动。
	cs := s.charset()
	encURL := encodeURLForCharset(renderedURL, cs)
	encBody := cs.Encode(renderedBody)
	// 协议头参数是 string 形态（内部仍按 []byte 落线），故编完再转回 string —— 字节序列不变。
	encHeaders := string(cs.Encode(headersMapToText(mergedHeaders)))
	reqParameter := T.ToHttpRequest(encURL, cfg.Method, encBody, cookie, encHeaders, s.opt.AllowRedirects, s.opt.Proxy, s.opt.Timeout, s.opt.MaxResponseSize, s.opt.IgnoreCertErrors)

	// 8.1 全局扫描过滤规则门禁（2026-09-21）：命中即【不发送】该请求，本 POC 按未命中结束。
	//     放在组装完成之后、发送之前——此时才拿得到渲染后的最终 URL/Body，
	//     而"发送前拦截"才能真正避免对目标（尤其是写库接口）产生副作用。
	//     ★ 门禁内部会先把请求内容**解码回 UTF-8** 再比对规则（见 ScanFilterGate.go），
	//       否则刚被我们编码成 GBK 的请求体将匹配不上 UTF-8 的规则关键字 —— 那是"门禁静默失效"。
	if !gateAllowRequest(s.opt.TaskIde, s.opt.UUID, s.vulnRefOf(), reqParameter) {
		return nil, errScanFilterBlocked
	}

	// 9. 执行请求（含重试）
	//
	// 根页面（GET / 无 query 无 body）走任务级响应缓存（2026-10-20，见 rootResponseCache.go）：
	// 上千份模板的第一个请求都是域名首页，没必要重复打；命中缓存时不发包、不重复触发全局检测。
	var resp *T.HttpResponse
	var attemptElapsed time.Duration // 成功（或最后一次）尝试的请求耗时
	fromRootCache := false
	if cached, cachedElapsed, ok := getRootCachedResponse(s.opt.TaskIde, reqParameter); ok {
		resp = cached
		attemptElapsed = cachedElapsed
		fromRootCache = true
	}
	if !fromRootCache {
		maxAttempts := s.opt.MaxRetry + 1
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			select {
			case <-s.ctx.Done():
				return nil, fmt.Errorf("任务已被取消")
			default:
			}

			if s.isClosed.Load() {
				return nil, fmt.Errorf("扫描器已终止")
			}
			// 自适应并发：暂停/挂起期间阻塞在请求前（长耗时 POC 不会在挂起后继续轰目标）。
			if !taskHealthWait(s.opt.TaskIde, s.ctx) {
				return nil, fmt.Errorf("任务已停止或取消")
			}
			*packageNum = *packageNum + 1

			attemptStart := time.Now()
			reqErr, r := T.HttpUrlStruct(reqParameter)
			attemptElapsed = time.Since(attemptStart)
			// 任务健康采样（失败计数 + 响应耗时基准，见 taskHealth.go）
			statusCode := 0
			if r != nil {
				statusCode = r.StatusCode
			}
			taskHealthObserve(s.opt.TaskIde, renderedURL, reqErr, statusCode, attemptElapsed)
			//自动Hook请求的流量包
			AutoHookHttpRequest(reqParameter, r, *vuln, hookRules, s.opt.TaskIde)

			// 全局应用错误检测（vuln-000006）与 敏感信息检测（vuln-000007）：
			// yaml 模板扫描的响应同样检查关键报错信息与敏感信息泄露（若任务启用了对应检测）
			if r != nil {
				s.checkAppErrorResponse(reqParameter, r)
				s.checkSensitiveResponse(reqParameter, r)
			}

			if reqErr == nil {
				resp = r
				putRootCachedResponse(s.opt.TaskIde, reqParameter, r, attemptElapsed)
				break
			}

			if attempt < maxAttempts {
				backoff := time.Duration(1<<uint(attempt-1)) * 500 * time.Millisecond
				if backoff > 4*time.Second {
					backoff = 4 * time.Second
				}
				time.Sleep(backoff)
				select {
				case <-time.After(backoff):
				case <-s.ctx.Done():
					return nil, fmt.Errorf("任务在等待重试时被取消")
				}
				continue
			}
			// 部分响应容错（2026-11-21）：某些服务端（如 Struts2 在 getWriter().println()+flush 后
			// 跳过视图渲染直接关闭连接）会发出未写终止块的 chunked 响应，Go 的 chunked reader
			// 读到 "unexpected EOF"，但响应头与已读 body 是完整可判定的（tools 库把部分数据
			// 原样带回）。这种场景不应丢弃响应导致模板永不命中——仅在错误为 body 读取类、
			// 状态码有效且已读到非空 body 时降级为"部分成功"，继续走匹配链。
			if r != nil && r.StatusCode > 0 && len(r.Body) > 0 && strings.Contains(reqErr.Error(), "reading body") {
				conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-06"}, fn,
					fmt.Errorf("请求第 %d 步 [%s] 响应体读取不完整（%s），已按部分响应参与判定", idx+1, renderedURL, reqErr.Error()))
				resp = r
				putRootCachedResponse(s.opt.TaskIde, reqParameter, r, attemptElapsed)
				break
			}
			conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-05"}, fn,
				fmt.Errorf("请求第 %d 步 [%s] 重试 %d 次后仍失败: %w", idx+1, renderedURL, s.opt.MaxRetry, reqErr))
			return nil, reqErr
		}
	}

	// 10. 记录本次请求步骤的请求/响应快照（供 onVulnFound 漏洞命中时还原数据包）
	//     无论成功或最终失败都记录一条，保证快照与 responses 数组索引对齐。
	snap := RequestResponseSnapshot{
		RequestMethod:  cfg.Method,
		RequestURL:     renderedURL,
		RequestHeaders: headersMapToText(mergedHeaders),
		RequestBody:    []byte(renderedBody),
		Cookie:         cookie,
		Response:       resp,
		ReqAt:          time.Now().UnixMilli(),
		ElapsedMs:      attemptElapsed.Milliseconds(), // 成功那次尝试的请求耗时（重试时为最后一次）
	}
	s.lastSnapshots = append(s.lastSnapshots, snap)

	// 10.1 跨趟累积（**仅测试/取证路径**，见 allSnapshots 的说明）。
	//      多趟（payload 枚举 / 目录层级）时 lastSnapshots 每趟都被重置，只有最后一趟的报文，
	//      GUI「测试验证」与 AI run_temp_poc 的"逐包回传"就看不到前面几趟发了什么
	//      （典型误判：以为模版只探了一个目录层级）。任务链路（SilentReport=false）**不累积**：
	//      那边每趟的响应体都要留在内存里，层级×步骤放大后会明显抬高单任务内存峰值。
	if s.opt.SilentReport {
		s.allSnapshots = append(s.allSnapshots, snap)
	}

	// 11. 吸收本次响应的 Set-Cookie 到趟次会话，供后续步骤携带（登录→访问受保护接口两步模版）。
	//     只吸收成功的响应：重试过程中失败的那几次不该污染会话。
	absorbSetCookie(ctx, resp)

	return resp, nil
}

// mergeSessionCookie 把趟次会话 Cookie 与模版显式声明的 Cookie 合并成一个 Cookie 头。
//
// 显式值优先：模版作者（或被动流量）写下的 Cookie 是"这次请求要用的凭据"，
// 会话里同名的新值不应把它顶掉；会话里**额外**的 Cookie（如登录拿到的 sessionid）追加在后。
// 同名判断按 Cookie 名，不区分大小写（HTTP 头名/参数名大小写不敏感是惯例，避免出现
// "JSESSIONID" 与 "jsessionid" 两份同名 Cookie 一起发出去）。
func mergeSessionCookie(sessionCookie, explicitCookie string) string {
	sessionCookie = strings.TrimSpace(sessionCookie)
	explicitCookie = strings.TrimSpace(explicitCookie)
	if sessionCookie == "" {
		return explicitCookie
	}
	if explicitCookie == "" {
		return sessionCookie
	}

	have := make(map[string]bool)
	for _, kv := range strings.Split(explicitCookie, ";") {
		name := strings.TrimSpace(kv)
		if i := strings.Index(name, "="); i >= 0 {
			name = name[:i]
		}
		if name != "" {
			have[strings.ToLower(name)] = true
		}
	}

	merged := explicitCookie
	for _, kv := range strings.Split(sessionCookie, ";") {
		kv = strings.TrimSpace(kv)
		if kv == "" {
			continue
		}
		name := kv
		if i := strings.Index(name, "="); i >= 0 {
			name = name[:i]
		}
		if name == "" || have[strings.ToLower(name)] {
			continue
		}
		have[strings.ToLower(name)] = true
		merged += "; " + kv
	}
	return merged
}

// absorbSetCookie 把响应里的 Set-Cookie 记入趟次会话。
//
// 数据来源有两个（工具库两者填的是同一份文本，取到哪个用哪个）：
//   - resp.Cookie：库已经规整过的 Set-Cookie 文本；
//   - resp.HeadersMap["Set-Cookie"]：原始响应头。
//
// ⚠️ 文本形态（tools.buildHeadersMap）：多条 Set-Cookie **已按 "; " 拼成一行**
// （`role=guest; sid=fromlogin`），每条又只保留了第一个分号前的 `name=value`
// （Path/Domain/Expires/HttpOnly 已被库丢弃）。所以这里按 ';' 与换行切分，
// 每段就是一个 `name=value` —— 按 '\n' 切分是**错的**（拿不到第二条以后的 Cookie，
// 实测表现为"登录后只带上了一个 Cookie"，若关键会话 Cookie 不是第一条就整份模版失效）。
//
// Expires 里含逗号的问题不存在（已被库丢弃）；YAML 引擎也不做跨域/过期管理——
// 会话只在一次 Run() 的同一趟次内回放。
func absorbSetCookie(ctx *TemplateContext, resp *T.HttpResponse) {
	if ctx == nil || resp == nil {
		return
	}
	raw := strings.TrimSpace(resp.Cookie)
	if raw == "" && resp.HeadersMap != nil {
		for k, v := range resp.HeadersMap {
			if strings.EqualFold(k, "Set-Cookie") {
				raw = v
				break
			}
		}
	}
	if raw == "" {
		return
	}

	for _, seg := range strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '\n' }) {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		i := strings.Index(seg, "=")
		if i <= 0 {
			continue
		}
		ctx.setCookie(seg[:i], seg[i+1:])
	}
}

// scannerBaseDir 已并入 dirScanPassLevels（层级由"趟"驱动，不再在 resolveBaseURL 里一次性算好）——
// 见 dirScanPassLevels / DirScanLevels 的注释。

// templateBaseURL 模版里 {{BaseURL}} 的取值 = `scheme://host` + 本趟目录前缀（去掉结尾斜杠）。
//
// 为什么含目录前缀（2026-10-15）：模版写 `{{BaseURL}}/x` 是"显式拼地址"的常见写法，若 BaseURL 只给
// `scheme://host`，这类模版在目录扫描下永远只打主机根、不吃目录前缀 ⇒ 与"相对路径 Url 吃前缀"的行为割裂。
// 不保留结尾斜杠是为了 `{{BaseURL}}/x` 不会拼出 `//`；想显式拿"主机根"地址写 `{{Scheme}}://{{Host}}/x`。
// 非 single-dir 时目录前缀为空 ⇒ 取值与历史完全一致（就是 `scheme://host`）。
func (s *Scanner) templateBaseURL() string {
	return strings.TrimSuffix(s.baseURL, "/") + strings.TrimSuffix(s.baseDir, "/")
}

// renderRequestURL 渲染请求路径并拼接完整 URL
func (s *Scanner) renderRequestURL(cfg conf.RequestConfig, ctx *TemplateContext) (string, error) {
	const fn = "Scanner.renderRequestURL"

	ctx.set("BaseURL", s.templateBaseURL())
	ctx.set("Host", s.baseHost)
	ctx.set("Scheme", s.baseScheme)

	rendered, err := s.tplEngine.Render(cfg.Url, ctx)
	if err != nil {
		conf.TaskError(
			s.opt.TaskIde,
			conf.LogOption{
				TargetUUID: s.opt.UUID,
				LangKey:    "scan.Scanner.renderRequestURL-01",
			},
			fn,
			err,
		)
		return "", err
	}

	rendered = strings.TrimSpace(rendered)

	// 先把**孤立的百分号**转义掉再解析（2026-10-15，见 escapeStrayPercent）：
	// 双重编码穿越的路径（`.%%32%65/…`）会让下面这次 url.Parse 报 "invalid URL escape"，
	// 落进"相对路径"分支后还会被拼成 `<BaseURL>/http://host/.%25%32%65/…` 这种坏 URL。
	// 先转义 ⇒ 绝对 URL 仍是绝对 URL、相对路径仍是相对路径，且目标解码后语义不变。
	rendered = escapeStrayPercent(rendered)

	// 已经是完整URL（模版自己钉死了主机/路径，如 http://10.0.10.1:8080/api）⇒ 原样返回：
	// 这类模版不受"目标目录前缀"影响（地址由作者显式指定）。
	if u, err := url.Parse(rendered); err == nil &&
		u.Scheme != "" &&
		u.Host != "" {
		return rendered, nil
	}

	// query
	if strings.HasPrefix(rendered, "?") {
		return s.absolutizeRequestPath("/" + rendered), nil
	}

	// fragment
	if strings.HasPrefix(rendered, "#") {
		return s.absolutizeRequestPath("/" + rendered), nil
	}

	if !strings.HasPrefix(rendered, "/") {
		rendered = "/" + rendered
	}

	return s.absolutizeRequestPath(rendered), nil
}

// renderJudgeText 判定提示文本渲染（2026-12-16，只用于展示、不参与判定）：
//  1. 先按普通 Render——与请求 URL 同口径（$var 变量替换 + 已注册函数 {{fn}} 求值）；
//  2. 失败再退 RenderPayload——未注册的 {{...}}（SSTI 类关键片段 {{7*7}}、{{constructor...}}）
//     按字面量保留，避免整段报错；
//  3. 仍失败原样返回——提示缺失远好于让一次扫描因展示字段中断。
func (s *Scanner) renderJudgeText(raw string, ctx *TemplateContext) string {
	if out, err := s.tplEngine.Render(raw, ctx); err == nil {
		return out
	}
	if out, err := s.tplEngine.RenderPayload(raw, ctx); err == nil {
		return out
	}
	return raw
}

// absolutizeRequestPath 把模板渲染出的**请求路径**拼到扫描基址上。
//
// 基址 = templateBaseURL() = `scheme://host` + 本趟目录前缀（见 templateBaseURL / baseDir），
// 交界处只保留一个 '/'，三种情形分别是：
//
//	非 single-dir（前缀空）        http://h  + /actuator/env → http://h/actuator/env      ← 旧行为逐字节不变
//	single-dir（本趟 = /app/）     http://h  + /app/ + /actuator/env → http://h/app/actuator/env
//	single-dir（本趟 = 域名根 /）  http://h  + ""     + /actuator/env → http://h/actuator/env
//
// `?x=1` / `#frag` 这类以分隔符开头的路径由调用方先补上 '/' 再进来（旧实现是
// `baseURL + "/" + rendered`，同口径）；空路径进不来（调用方会补成 "/"）。
func (s *Scanner) absolutizeRequestPath(reqPath string) string {
	return escapeStrayPercent(s.templateBaseURL() + reqPath)
}

// escapeStrayPercent 把 URL 里**孤立的百分号**转义成 `%25`，返回修正后的 URL 与是否发生过修正。
//
// 为什么需要（2026-10-15 用户实机报障）：双重编码穿越类 POC 的路径里带着字面量百分号，例如
// Apache CVE-2021-41773 的 `/cgi-bin/.%%32%65/.%%32%65/…/etc/passwd`（`%32`→`2`、`%65`→`e`，
// 头一个 `%` 是字面量，两者拼起来经目标**一次解码**得到 `%2e`，再解一次才是 `.`）。
// Go 的 `url.Parse`/`net/http` 直接拒收这种 URL（`invalid URL escape "%%3"`），
// 整步请求于是初始化失败 —— 该 POC 在所有目标上都不再发出请求（用户日志里的
// `Func[scan.Scanner.executeRequest-05]-HTTP请求失败: 请求第 1 步 […/.%%32%65/…] 重试 3 次后仍失败`）。
//
// 修法：`%` 后面不是两位十六进制数字时按**字面量百分号**处理，转义成 `%25`。
// 这**不改变目标解码后的语义**：服务端对 `%%32%65` 与 `%25%32%65` 都解码成 `%2e`
// （前者：孤立的 `%` 原样保留 + `%32`→`2` + `%65`→`e`；后者：`%25`→`%` + 同一个 `%32`/`%65`），
// 因此双重编码穿越的判定逻辑完全不受影响。
//
// 合法的转义（`%2e`、`%20`、已转义的 `%25`）保持不变 —— 只有"孤立的 `%`"会被改写，
// 所以对绝大多数模版是零影响（函数返回 sameURL=true 时调用方可完全忽略）。
func escapeStrayPercent(rawURL string) string {
	if !strings.ContainsRune(rawURL, '%') {
		return rawURL
	}
	var sb strings.Builder
	sb.Grow(len(rawURL) + 8)
	changed := false
	for i := 0; i < len(rawURL); i++ {
		c := rawURL[i]
		if c != '%' {
			sb.WriteByte(c)
			continue
		}
		if i+2 < len(rawURL) && isHexDigit(rawURL[i+1]) && isHexDigit(rawURL[i+2]) {
			sb.WriteByte(c) // 合法转义，原样保留
			continue
		}
		sb.WriteString("%25")
		changed = true
	}
	if !changed {
		return rawURL
	}
	return sb.String()
}

// isHexDigit 判断字符是否为十六进制数字（百分号转义里允许的字符，大小写均可）
func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// mergeHeaders 将 POC 的「附加协议头」合并到被动流量（MITM）原始协议头上。
//
// 合并口径（2026-10-21 用户明确）：**以原始包协议头为基准**，附加协议头只覆盖同名的头，
// 未声明的头（尤其是 Cookie/Token 等认证头）保持原值。所有测试深度（域名/目录/完整包）
// 都走同一条合并链路 —— 深度只影响 URL，不会清空 RequestHeadersRaw。
//
// 实现放在 mergeAdditionalHeaders（见 headerMerge.go），与 go/wasm 入口共用，避免两套口径。
func (s *Scanner) mergeHeaders(pocHeaders string) map[string]string {
	base := ""
	if s.opt.Flow != nil {
		base = string(s.opt.Flow.RequestHeadersRaw)
	}
	return parseRawHeaders(mergeAdditionalHeaders(base, pocHeaders))
}

// parseRawHeaders 解析多行文本格式的协议头为 key→value 映射
func parseRawHeaders(raw string) map[string]string {
	result := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			key := strings.TrimSpace(line[:idx])
			val := strings.TrimSpace(line[idx+1:])
			if key != "" {
				result[key] = val
			}
		}
	}
	return result
}

// headersMapToText 将协议头映射转换为多行文本格式
func headersMapToText(m map[string]string) string {
	var sb strings.Builder
	for k, v := range m {
		if strings.EqualFold(k, "Cookie") {
			continue
		}
		sb.WriteString(k)
		sb.WriteString(": ")
		sb.WriteString(v)
		sb.WriteByte('\n')
	}
	return strings.TrimRight(sb.String(), "\n")
}

// extractCookieFromHeaders 从协议头映射中提取 Cookie 值并删除该键
func extractCookieFromHeaders(headers *map[string]string) string {
	if headers == nil {
		return ""
	}
	h := *headers
	for k, v := range h {
		if strings.EqualFold(k, "Cookie") {
			delete(h, k)
			return v
		}
	}
	return ""
}

// onVulnFound 漏洞命中回调
// 当 Run() 中匹配规则评估通过 (found=true) 时被调用。
// 职责：收集本次扫描的漏洞上下文，构建 conf.VulnerabilityDetail 漏洞明细，
// 并通过 TCP 逐条上报给控制器 (TestSecController)，由控制器入库，
// vulnRefOf 组装"当前是哪个漏洞在发包"的日志标识：漏洞 Ide + 名称。
//
// 用在扫描前门禁与渲染请求这两条**逐请求**日志上（用户报障：节点日志只有请求 URL，
// 出问题时无法判断是哪个 POC/漏洞引起的）。没有漏洞上下文时返回空串，由调用方决定占位。
func (s *Scanner) vulnRefOf() string {
	if s == nil || s.opt.VulnForm == nil {
		return ""
	}
	ide := strings.TrimSpace(s.opt.VulnForm.VulnIde)
	name := strings.TrimSpace(s.opt.VulnForm.Name)
	switch {
	case ide != "" && name != "":
		return ide + " " + name
	case ide != "":
		return ide
	default:
		return name
	}
}

// 用户后续在 GUI 右键"查看扫描结果"时整批拉取展示。
func (s *Scanner) onVulnFound() {
	const fn = "Scanner.onVulnFound"

	// 1. 构建漏洞明细（包含漏洞信息、受影响目标、请求/响应数据包）
	vulnDetail := s.buildVulnDetail()
	if vulnDetail == nil {
		// 构建失败（缺少必要的漏洞模版或流量数据），记录日志后直接返回
		// 注意：此处需要防御性取值，因为 buildVulnDetail 可能因为 VulnForm 为空而返回 nil
		vulnName := ""
		if s.opt.VulnForm != nil {
			vulnName = s.opt.VulnForm.Name
		}
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.onVulnFound-02"}, fn,
			fmt.Errorf("构建漏洞详情失败,漏洞名称: %s", vulnName))
		return
	}

	// 1.5 静默模式（测试验证）：不向控制器上报，仅保存明细供调用方读取
	if s.opt.SilentReport {
		s.lastFoundDetail = vulnDetail
		return
	}

	// 1.55 耗时对比判据（2026-10-22）：**先入库，再复验**。
	// 为什么不是延后上报：任务扫描中进程可能被结束/重启，延后上报会把真实漏洞一起丢掉。
	// 所以这里立即走正常上报（SaveScanVuln），入库成功后再登记候选；任务结束时复验命中那一趟：
	//   · 仍命中 → 保留已入库结果；
	//   · 干净地未命中（所有请求都正常返回）→ 请求控制器把该条标记为误报（system-auto）。
	// 即使复验前进程被杀，漏洞也已经在上报时入库，不会漏掉（最坏只是少一次误报收敛）。
	timeDependent := s.opt.EnableTimeDeferral && s.hitDependsOnTimeRule() && vulnDetail.VulnHash != ""
	if !s.reportVulnDetail(vulnDetail) {
		return
	}
	if timeDependent {
		queueTimeReconfirmCandidate(s, vulnDetail)
	}
}

// reportVulnDetail 执行漏洞上报前的误报闸门、日志与 TCP 上报（立即上报与任务结束复验共用）。
// 返回 true 表示已成功发送 SaveScanVuln（入库由控制器完成）；false 表示被误报闸门拦下或发送失败。
func (s *Scanner) reportVulnDetail(vulnDetail *conf.VulnerabilityDetail) bool {
	if vulnDetail == nil {
		return false
	}

	// 2. 误报抑制（2026-09-25 升级为任务级基线；2026-12-14 收紧为"同源 + 响应体逐字节相等"）：
	// 结果与"任务启动时采样的 404 基线页"完全相同 ⇒ 判定不是漏洞，不上报。
	//
	// 为什么放在上报前：这类"漏洞"其实是站点对任意路径都返回的**同一个页面**
	// （单页应用 / 统一跳转 / 软 404），上报后会在结果面板里堆成几十上百条 ——
	// 用户看到的"一个任务 538 条高危、其中大量是误报"即此类。
	// 任务级基线对普通结果与特权结果**全部**比对（用户口径：每个漏洞都必须对比）；
	// 只有该域名**没有同源基线样本**时（采样失败/历史任务续扫/只有别端口的样本），
	// 才回退旧的惰性单基线逻辑（特权结果仅大面积命中模式比对）。
	// 豁免（2026-11-19）：autoJudgeSkipVulnIdes 里的模板（vuln-000020 Shiro 密钥爆破——
	// 命中证据是"响应头不再出现 deleteMe"，响应页本来就是站点普通页，参与基线比对
	// 会把真实扫出的密钥判成误报）不参与本闸门。
	// 同理（2026-12-26）pageSimSkipVulnIdes（HTTP 请求走私 vuln-smug-100x）：证据是"同一连接上的多个响应"，
	// 被走私请求的 404 响应与基线 404 页相同属正常现象。
	if s.opt.VulnForm == nil || !(autoJudgeSkipVulnId(s.opt.VulnForm.VulnIde) || pageSimSkipVulnId(s.opt.VulnForm.VulnIde)) {
		if body := s.lastResponseBody(); len(body) > 0 {
			sim, hasBaseline, suppress := classifyByTaskBaselines(s.opt.TaskIde, s.baseHost, s.lastResponseURL(), body)
			if hasBaseline && suppress {
				//漏洞[%s]响应页与任务404基线完全相同,判定误报不上报 URL[%s]
				conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-03"}, "",
					vulnDetail.VulnName, sim, fpBaselineSimilarity, vulnDetail.URL)
				return false
			}
			if !hasBaseline {
				isPrivilege := s.opt.VulnForm != nil && s.opt.VulnForm.PrivilegeVuln == 1
				if d := s.shouldSuppressByBaseline(isPrivilege); d.Suppress {
					conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-01"}, "",
						vulnDetail.VulnName, vulnDetail.URL, d.Similarity, fpBaselineSimilarity)
					return false
				}
			}
		}
	}

	// 3. 打印任务日志（多语言），便于在扫描节点控制台/日志文件中追踪漏洞命中情况
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.onVulnFound-01"}, "",
		vulnDetail.VulnName, vulnDetail.URL, vulnDetail.Rank)

	// 4. 逐条上报给控制器（TestSecController）
	//    一级指令 "scan" 标识数据来自扫描节点，二级指令 "SaveScanVuln" 让控制器执行漏洞入库。
	//    Command3Str 目标 UUID 留空 = 发送给控制器本身。
	err := conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", vulnDetail)
	if err == nil {
		// 记数：该域名累计上报条数 +1；**刚跨过**阈值时告警一次 ——
		// 此后该域名进入"大面积命中"模式，连特权结果也会参与基线比对
		// （用户要求：站点漏洞数超过 15 条时，对所有结果的返回页面都比对）。
		if hits, justEntered := noteReportedVuln(s.baseHost); justEntered {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-02"}, "",
				s.baseHost, hits, fpMassHitThreshold)
		}
	}
	if err != nil {
		// 发送失败（例如 TCP 连接断开），记录任务错误日志，不影响扫描主流程
		//
		// 2026-10-15：文案 `上报漏洞 [%s] 到控制器失败: %v` 有**两个**占位符，而此前只传了一个参数
		//（把 msg 位当成实参用）→ 日志里 %s 填的是错误文本、%v 打成 `%!v(MISSING)`，
		// 漏洞名反而消失。现在按文案本意传（漏洞名，错误）两个实参。
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.onVulnFound-03"}, "",
			vulnDetail.VulnName, err)
		return false
	}
	return true
}

// buildVulnDetail 构建单条漏洞明细（使用当前扫描器配置的漏洞模板/被动流量/本次快照）
func (s *Scanner) buildVulnDetail() *conf.VulnerabilityDetail {
	detail := s.buildDetailForSnapshots(s.opt.VulnForm, s.opt.Flow, s.lastSnapshots)
	// POC 判定提示（2026-12-16）：命中步骤声明的判定原理/关键片段渲染值随明细上报，
	// GUI 漏洞详情「POC判定提示」区块展示；三者全空时 GUI 按 HitPayload 自动兜底组装。
	// 只在 yaml POC 命中链路写入——特权检测器直连 buildDetailForSnapshots 的路径不携带
	//（那些漏洞没有"POC 请求步骤"，携带了反而是残留脏数据）。
	if detail != nil {
		detail.PayloadJudgeKind = s.judgeKind
		detail.PayloadJudgeItem = strings.TrimSpace(s.judgeItem)
		detail.PayloadJudgeHint = strings.TrimSpace(s.judgeHint)
	}
	// 特权检测器填充的命中高亮数据（命中关键字/匹配公式/上下文片段）随明细上报，
	// 复用敏感信息检测的 SensitiveKeywords/SensitiveMatchRule/SensitiveText 三字段，
	// GUI 漏洞详情在请求/响应原文中金黄高亮命中关键字（2026-09-09）。
	if detail != nil && len(s.privHitKeywords) > 0 {
		detail.SensitiveKeywords = s.privHitKeywords
		detail.SensitiveMatchRule = s.privHitMatchRule
		detail.SensitiveText = s.privHitText
	}
	// 通用 POC 命中（2026-10-16）：
	//  1) 命中内容高亮——匹配器采集到的命中原文 + 上下文窗口，仅在检测器没给证据时填
	//     （上面的特权/敏感链路的证据文本更贴合各漏洞语义，不覆盖）；
	//  2) 判定规则留痕——逐条规则的求值与实际命中内容，GUI「判定规则」区块展示。
	// 两者都不改变判定结果，只是把"凭什么判定"随结果一起留给人工复核。
	if detail != nil && len(s.pocHitKeywords) > 0 && len(detail.SensitiveKeywords) == 0 {
		detail.SensitiveKeywords = s.pocHitKeywords
		detail.SensitiveText = s.pocHitText
	}
	if detail != nil && len(s.matchEvidence) > 0 {
		detail.MatchEvidence = s.matchEvidence
	}
	// 耗时对比复验元数据（2026-10-22）：只有正式任务链路（EnableTimeDeferral）且命中依赖 time 规则时标记。
	// 随明细入库；任务重启后续扫时，控制器按 TimeReconfirmState=pending 反查并让节点重跑命中趟。
	if detail != nil && detail.VulnHash != "" && s.opt.EnableTimeDeferral && s.hitDependsOnTimeRule() {
		detail.TimeReconfirm = true
		detail.TimeReconfirmState = "pending"
		detail.TimeReconfirmHitAt = time.Now().UnixMilli()
		if s.hitPassSet {
			detail.TimeReconfirmStep = s.hitPass.stepIndex
			detail.TimeReconfirmPayload = s.hitPass.value
			detail.TimeReconfirmPayloadVar = s.hitPass.varName
			detail.TimeReconfirmDir = s.hitPass.dirPrefix
		}
		// 用命中趟第一步的实际请求重建复验 Flow：包含目标 URL/方法/协议与合并后的请求头，
		// 进程重启后无需再依赖原被动流量缓存。
		if len(s.lastSnapshots) > 0 {
			snap := s.lastSnapshots[0]
			detail.TimeReconfirmURL = snap.RequestURL
			detail.TimeReconfirmMethod = snap.RequestMethod
			detail.TimeReconfirmDomain = s.baseHost
			detail.TimeReconfirmTLS = strings.ToUpper(s.baseScheme)
			detail.TimeReconfirmHeaders = snap.RequestHeaders
			detail.TimeReconfirmBody = snap.RequestBody
		}
	}
	return detail
}

// buildDetailForSnapshots 构建单条漏洞明细（可复用：支持指定漏洞模板/被动流量/请求快照）
// 数据来源：
//   - vulnForm  漏洞模板（漏洞名称、等级、CVE、CVSS、描述、修复建议等）
//   - flow      被动流量包 HttpCapturedFlow（受影响目标域名/URL/请求方法）
//   - snapshots 实际请求/响应快照列表（还原原始数据包与完整 HttpCapturedFlow 流量包）
//
// 用于 onVulnFound（yaml/特权漏洞）以及全局应用错误检测（vuln-000006）上报。
//
// 2026-12-14（用户实机报障 "S3 双桶 POC 命中却 0 条结果"）：POC 请求 URL 是**绝对地址**时，
// 可能指向与被动流量包不同的主机/端口（如 POC 钉死 http://127.0.0.1:9002/…，而包是 :9001）——
// 此时"受影响域名/URL/Hash"必须取**真正发出请求的主机**（snapshot），不能沿用 flow.Domain/Host，
// 否则同一 POC 跨端口命中会共用 flow 的域名与哈希（命中记录互相覆盖、丢失）。
func (s *Scanner) buildDetailForSnapshots(vulnForm *conf.VulnFormYaml, flow *conf.HttpCapturedFlow, snapshots []RequestResponseSnapshot) *conf.VulnerabilityDetail {
	// 缺少漏洞模板或目标流量数据时无法构建有效的漏洞详情，返回 nil 由调用方处理
	if vulnForm == nil || flow == nil {
		return nil
	}

	// ---------- 实际目标主机：优先最后一步实际请求的 URL（POC 绝对地址可能跨主机/端口） ----------
	targetURL := ""
	if len(snapshots) > 0 {
		targetURL = snapshots[len(snapshots)-1].RequestURL
	}
	if targetURL == "" {
		targetURL = flow.URL
	}
	if targetURL == "" {
		targetURL = s.baseURL
	}

	// 由实际请求 URL 解析出 scheme/host:port（解析失败才回落到扫描器基址）
	actualHost, actualScheme := "", s.baseScheme
	if u, err := url.Parse(targetURL); err == nil && u.Host != "" {
		actualHost = u.Host
		if u.Scheme != "" {
			actualScheme = u.Scheme
		}
	}

	// ---------- HTTP 请求方法：优先使用第一步实际请求的方法，兜底使用被动流量方法 ----------
	httpMethod := ""
	if len(snapshots) > 0 {
		httpMethod = snapshots[0].RequestMethod
	}
	if httpMethod == "" {
		httpMethod = flow.Method
	}

	// ---------- 漏洞等级：由模板的 Level 文本转换为数字等级 (4=严重 3=高危 2=中危 1=低危) ----------
	rank := levelToRank(vulnForm.Level)

	// ---------- 归属域名：优先使用实际请求的主机；没有可用快照时才用被动流量包的域名 ----------
	domainName := ""
	if actualHost != "" {
		domainName = strings.ToLower(actualScheme) + "://" + actualHost
	}
	if domainName == "" {
		domainName = flow.Domain
	}
	if domainName == "" {
		domainName = s.baseHost
	}

	// ---------- 计算漏洞去重哈希（全局哈希，不绑定任务） ----------
	// 维度：漏洞模板ID + 请求域名 + 请求URL(参数值被忽略)，
	// 使"同一个漏洞 + 同一个接口"在不同任务中扫描时哈希一致，控制器据此：
	//   1) 同一任务重复扫描同一漏洞 → 更新而非重复入库；
	//   2) 不同任务扫描到同一漏洞 → 可共享用户标记的全局状态（误报/忽略/已修复等）。
	// 优先取最后一个实际请求步骤（通常是触发匹配的那一步）来构建哈希；
	// 若没有快照则退化为使用被动流量包的方法/URL/Body。
	vulnHash := ""
	if len(snapshots) > 0 {
		last := snapshots[len(snapshots)-1]
		vulnHash = buildVulnHash(
			vulnForm.VulnIde,
			last.RequestMethod,
			last.RequestURL,
			parseRawHeaders(last.RequestHeaders), // 提取 Content-Type 供指纹计算识别 Body 格式
			last.RequestBody,
		)
	} else {
		vulnHash = buildVulnHash(vulnForm.VulnIde, flow.Method, targetURL, nil, flow.RequestBody)
	}

	detail := &conf.VulnerabilityDetail{
		VulnIde:           conf.UUID("vuln-"),                          // 每条漏洞明细生成一个全局唯一 ID
		TaskIde:           s.opt.TaskIde,                               // 归属任务 ID，控制器据此按任务入库/拉取
		ScanNodeUUID:      conf.GConf.UUID,                             // 上报节点 UUID（重启续扫时只复验本节点条目）
		VulnHash:          vulnHash,                                    // 漏洞去重哈希，控制器据此判断该漏洞是否已存在
		DomainID:          flow.IdeTraffic,                             // 归属流量包 ID（cap- 开头）
		DomainName:        domainName,                                  // 受影响域名/主机名
		VulnID:            vulnForm.VulnIde,                            // 漏洞模板/类型 ID
		VulnName:          vulnForm.Name,                               // 漏洞名称
		Rank:              rank,                                        // 原始漏洞等级
		CurrentRank:       rank,                                        // 实时漏洞状态/等级（初始与原始等级一致，后续可在 GUI 修改）
		URL:               targetURL,                                   // 受影响的具体目标 URL
		HttpMethod:        httpMethod,                                  // HTTP 请求方法
		Confidence:        vulnForm.Confidence,                         // 置信度/可信度（离线 DNSlog 仅延时命中时覆盖为 30）
		CveID:             vulnForm.CVEId,                              // CVE 编号
		CvssScore:         vulnForm.CvssScore,                          // CVSS 评分
		AffectedProduct:   vulnForm.AffectedProducts,                   // 受影响的产品/组件
		IssueDescription:  vulnForm.Description,                        // 漏洞详细描述（基准语言文本）
		FixRecommendation: vulnForm.Solution,                           // 漏洞修复建议（基准语言文本）
		Requests:          make([]conf.RequestData, 0, len(snapshots)), // 请求/响应数据包列表

		// 多语言文本快照（2026-09-27 单文件多语言）：全语言文本随明细上报入库，
		// GUI 按查看者界面语言渲染；HitPayload 单独携带（语言无关），证据行由 GUI 按界面语言拼接。
		// TextsSource="template"：文本来自 POC 模板库，展示时控制器实时回库取最新（改模板后历史结果自动更新）
		DefaultLanguage: vulnForm.DefaultLanguage,
		Languages:       vulnForm.Languages,
		TextsSource:     "template",
		DetectMethod:    vulnForm.DetectMethod, //检测方式（2026-11-01）：随模板上报，GUI 标注版本指纹类发现
	}

	// payload 枚举命中（2026-09-20）：命中 payload 记入独立字段随明细上报——
	// 否则报告中只有"存在漏洞"，人工无法知道是哪条 payload 触发的、也就无法快速复现。
	// （原先把证据行拼进描述文本，多语言改造后描述文本按语言渲染，拼接行改为 GUI 侧生成）
	if p := strings.TrimSpace(s.hitPayload); p != "" {
		detail.HitPayload = p
	}

		// ---------- 还原各请求步骤的原始请求/响应数据包 ----------
		// 每条快照自身的主机：绝对地址 POC 的步骤可能指向不同主机/端口，还原报文时用**该步真实目标**的
		// 协议头与 Host 头（2026-12-14），而不是统一套用扫描器基址。
		//
		// 2026-12-26（请求走私检测）：原始报文步骤可能在**一条连接上读回多个响应**（snapshots[i].Responses）。
		// 每个步骤产出"请求 + 它自己的首个响应"一条；同一连接上多出来的第 2…N 个响应**各自作为独立条目**
		// 紧跟其后（请求为空、响应非空），顺序即实际到达顺序。于是"发 2 个请求收回 3 个响应"在详情里是
		// 3 个条目：[请求1｜响应1]、[空｜响应2（被走私请求的响应）]、[请求2｜响应3]。GUI 对"请求为空、
		// 响应非空"的条目显示「被走私的响应」胶囊（VulnDetail.Packet.SmuggledResponse）。
		for _, snap := range snapshots {
			snapHost, snapScheme := s.baseHost, s.baseScheme
			if u, err := url.Parse(snap.RequestURL); err == nil && u.Host != "" {
				snapHost = u.Host
				if u.Scheme != "" {
					snapScheme = u.Scheme
				}
			}
			// 数据包序号（从 0 开始，连续）：有附加响应条目时不再等于请求步骤索引，故取当前列表长度
			nextIndex := func() int { return len(detail.Requests) }
			reqData := conf.RequestData{
				RequestID: conf.UUID("req-"), // 数据包记录唯一 ID
				Index:     nextIndex(),       // 数据包序号（从 0 开始，连续）
				TimeMs:    snap.ElapsedMs,    // 请求耗时毫秒（0=未知），GUI 数据包详情底部信息栏展示（时间盲注误报观察）
			}
			// 组装原始 HTTP 请求报文（请求行 + Host + 协议头 + 空行 + Body）
			reqData.RequestData = buildRawRequestText(snap, snapHost)
			// 组装原始 HTTP 响应报文（状态行 + 协议头 + 空行 + Body），请求失败时响应为空。
			// 原始报文步骤用**切分后的首个响应原文**（整条字节流里还夹着后续响应，不能都算作它的响应）。
			if snap.Response != nil {
				reqData.ResponseData = snapshotFirstResponseText(snap)
			}
			// URL 级发现来源标签（2026-09-11）：扫描节点 POC 检测发现，GUI 扫描结果树 URL 节点胶囊展示
			reqData.SourceTag = "poc"
			detail.Requests = append(detail.Requests, reqData)

			// 构建完整的 HTTP 流量包（HttpCapturedFlow），保存/还原完整请求响应数据
			snapFlow := conf.HttpCapturedFlow{
				URL:                snap.RequestURL,                             // 请求完整 URL
				Method:             snap.RequestMethod,                          // 请求方法
				Domain:             snapHost,                                    // 该步真实目标主机（绝对地址 POC 可能跨主机）
				TLS:                strings.ToUpper(snapScheme),                 // 协议类型 HTTP/HTTPS
				RequestHeadersRaw:  []byte(snap.RequestHeaders),                 // 请求协议头（含 Cookie）
				RequestBody:        snap.RequestBody,                            // 请求 Body
				RawRequestOriginal: []byte(buildRawRequestText(snap, snapHost)), // 原始请求报文
				RequestAt:          snap.ReqAt,                                  // 请求发起时间
				IsRequestSuccess:   snap.Response != nil,                        // 请求是否成功
			}
			if snap.Response != nil {
				snapFlow.StatusCode = snap.Response.StatusCode               // 响应状态码
				snapFlow.ResponseHeadersRaw = snap.Response.RawHeaders         // 响应协议头
				snapFlow.ResponseBody = snapshotFirstResponseTextBytes(snap)   // 响应 Body（首个响应）
				snapFlow.RawResponseOriginal = []byte(reqData.ResponseData)    // 原始响应报文
			}
			detail.Flows = append(detail.Flows, snapFlow)

			// 同一连接上多出来的响应：各自作为独立条目（请求为空）
			for _, extra := range snapshotExtraResponses(snap) {
				detail.Requests = append(detail.Requests, conf.RequestData{
					RequestID:   conf.UUID("req-"),
					Index:       nextIndex(),
					TimeMs:      0,
					RequestData: "", // 扫描器没有单独发过这个请求：它藏在上一条请求的请求体里被服务端"走私"处理了
					ResponseData: extra,
					SourceTag:   "poc",
				})
				detail.Flows = append(detail.Flows, conf.HttpCapturedFlow{
					Domain:               snapHost,
					TLS:                  strings.ToUpper(snapScheme),
					RequestAt:            snap.ReqAt,
					IsRequestSuccess:     true,
					ResponseHeadersRaw:   responseHeaderText(extra),
					RawResponseOriginal:  []byte(extra),
					ResponseBody:         []byte(responseBodyText(extra)),
				})
			}
		}

		return detail
	}

// snapshotFirstResponseText 快照步骤自己的响应原文：原始报文步骤取切分后的第 1 段，其余走通用组装。
func snapshotFirstResponseText(snap RequestResponseSnapshot) string {
	if len(snap.Responses) > 0 {
		return snap.Responses[0]
	}
	return buildRawResponseText(snap.Response)
}

// snapshotFirstResponseTextBytes 同 snapshotFirstResponseText 的字节形态。
func snapshotFirstResponseTextBytes(snap RequestResponseSnapshot) []byte {
	if len(snap.Responses) > 0 {
		return []byte(responseBodyText(snap.Responses[0]))
	}
	return snap.Response.Body
}

// snapshotExtraResponses 原始报文步骤在同一连接上多读到的响应（第 2 段起；空段忽略）。
func snapshotExtraResponses(snap RequestResponseSnapshot) []string {
	if len(snap.Responses) <= 1 {
		return nil
	}
	var out []string
	for _, part := range snap.Responses[1:] {
		if strings.TrimSpace(part) != "" {
			out = append(out, part)
		}
	}
	return out
}

// responseHeaderText / responseBodyText 把一段响应原文拆成协议头与响应体文本（找不到空行时整体当头）。
func responseHeaderText(raw string) string {
	if i := strings.Index(raw, "\r\n\r\n"); i >= 0 {
		return strings.TrimPrefix(raw[:i], "\r\n")
	}
	if i := strings.Index(raw, "\n\n"); i >= 0 {
		return strings.TrimSuffix(raw[:i], "\r")
	}
	return raw
}

func responseBodyText(raw string) string {
	if i := strings.Index(raw, "\r\n\r\n"); i >= 0 {
		return raw[i+4:]
	}
	if i := strings.Index(raw, "\n\n"); i >= 0 {
		return raw[i+2:]
	}
	return ""
}

// buildVulnHash 计算漏洞专属去重哈希（全局哈希，不绑定任务）
// 结合维度：漏洞模板ID、请求域名、请求URL（参数值被忽略），
// 调用现有的 T.CalcRequestPackHash() 指纹函数计算。
//
// 实现原理：CalcRequestPackHash 会对"方法 + URL路径 + 参数名结构"计算 SHA256，
// 参数的具体值不影响哈希。这里把"漏洞模板ID"作为路径前缀注入 URL，
// 使指纹唯一绑定到"该漏洞 + 该接口"，同时保留真实的请求域名/路径/参数结构。
//
// 关键设计：**哈希不包含任务ID**，因此同一个漏洞（同一 POC + 同一接口）在不同任务中
// 扫描时哈希完全一致。这样用户在一个任务里把某个漏洞标记为"误报/忽略/已修复"后，
// 新任务再次扫描到同一漏洞时，可以通过该全局哈希把用户状态带过去，无需重新验证。
//
// 参数:
//   - vulnIde:   漏洞模板 ID（VulnForm.VulnIde）
//   - method:    HTTP 请求方法（如 GET/POST）
//   - targetURL: 完整的受影响目标 URL（含域名与路径，可带 Query）
//   - headers:   请求头 map（CalcRequestPackHash 仅读取 Content-Type 识别 Body 格式）
//   - body:      请求体原始字节（用于提取 Body 参数名结构）
func buildVulnHash(vulnIde, method, targetURL string, headers map[string]string, body []byte) string {
	// 将漏洞模板ID注入 URL 路径前缀，使指纹唯一绑定"该漏洞 + 该接口"
	syntheticURL := targetURL
	if u, err := url.Parse(targetURL); err == nil && u.Host != "" {
		// 构造: scheme://host/{vulnIde}{path}{?query}
		prefix := "/" + vulnIde
		// 尾斜杠归一化（2026-09-08）：https://host/ 与 https://host 视为同一目标，
		// 避免 URL 仅差一个尾斜杠时同一漏洞重复入库两条
		path := u.Path
		if len(path) > 1 {
			path = strings.TrimRight(path, "/")
		} else if path == "/" {
			path = ""
		}
		syntheticURL = u.Scheme + "://" + u.Host + prefix + path
		if u.RawQuery != "" {
			syntheticURL += "?" + u.RawQuery
		}
	} else {
		// URL 解析失败时兜底，直接拼接漏洞ID
		syntheticURL = vulnIde + "/" + targetURL
	}

	// 调用现有指纹函数计算最终哈希（方法 + 路径 + 参数名结构）
	return T.CalcRequestPackHash(method, syntheticURL, headers, body)
}

// levelToRank 将漏洞模板的危险等级文本转换为数字等级字符串
// critical=4(严重) high=3(高危) medium=2(中危) low/其他=1(低危)
func levelToRank(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "critical":
		return "4"
	case "high":
		return "3"
	case "medium":
		return "2"
	case "low":
		return "1"
	default:
		// 未识别或空等级一律按低危处理，避免前端出现空等级
		return "1"
	}
}

// buildRawRequestText 将请求快照组装为原始 HTTP 请求报文文本
// 格式：请求行 + Host + 协议头 + 空行 + Body
func buildRawRequestText(snap RequestResponseSnapshot, host string) string {
	// 原始报文步骤：证据里的请求原文原样返回（走私探测依赖精确字节，不能重新拼装）
	if snap.RawText != "" {
		return snap.RawText
	}
	var sb strings.Builder

	// ---------- 请求行 ----------
	// 从完整 URL 中提取请求路径+查询参数（如 /login.php?a=1），这是 HTTP 报文请求行的标准格式
	method := snap.RequestMethod
	if method == "" {
		method = "GET"
	}
	if u, err := url.Parse(snap.RequestURL); err == nil {
		reqURI := u.RequestURI()
		if reqURI == "" {
			reqURI = "/"
		}
		sb.WriteString(fmt.Sprintf("%s %s HTTP/1.1\r\n", method, reqURI))
	} else {
		sb.WriteString(fmt.Sprintf("%s %s HTTP/1.1\r\n", method, snap.RequestURL))
	}

	// ---------- Host 头 ----------
	if host != "" {
		sb.WriteString("Host: " + host + "\r\n")
	}

	// ---------- 协议头（已合并 POC 与被动流量协议头） ----------
	if snap.RequestHeaders != "" {
		sb.WriteString(snap.RequestHeaders)
		if !strings.HasSuffix(snap.RequestHeaders, "\n") {
			sb.WriteByte('\n')
		}
	}

	// ---------- Cookie（从协议头中剥离单独传递，需补回请求报文） ----------
	if snap.Cookie != "" {
		sb.WriteString("Cookie: " + snap.Cookie + "\r\n")
	}

	// ---------- 空行 + Body ----------
	sb.WriteString("\r\n")
	if len(snap.RequestBody) > 0 {
		sb.Write(snap.RequestBody)
	}

	return sb.String()
}

// responseStatusLine 返回去掉尾部换行的响应状态行（StatusLine 为空时按状态码构造）。
//
// T.HttpResponse.StatusLine 由 tools 库以 fmt.Sprintf("%s %s\r\n", ...) 生成，**自带尾部 CRLF**；
// 组装原始报文时若再补一个 "\r\n"，状态行与协议头之间就会多出一个空行
// （GUI「扫描结果 > 漏洞详情 > 响应」页签可见，2026-10-20 修）。
func responseStatusLine(resp *T.HttpResponse) string {
	line := strings.TrimRight(resp.StatusLine, "\r\n")
	if line == "" {
		line = fmt.Sprintf("HTTP/1.1 %d %s", resp.StatusCode, resp.Status)
	}
	return line
}

// buildRawResponseText 将响应对象组装为原始 HTTP 响应报文文本
// 格式：状态行 + 协议头 + 空行 + Body
func buildRawResponseText(resp *T.HttpResponse) string {
	if resp == nil {
		return ""
	}

	var sb strings.Builder

	// ---------- 状态行 ----------
	sb.WriteString(responseStatusLine(resp))
	sb.WriteString("\r\n")

	// ---------- 协议头 ----------
	if resp.RawHeaders != "" {
		sb.WriteString(resp.RawHeaders)
		if !strings.HasSuffix(resp.RawHeaders, "\n") {
			sb.WriteByte('\n')
		}
	}

	// ---------- 空行 + Body ----------
	sb.WriteString("\r\n")
	if len(resp.Body) > 0 {
		sb.Write(resp.Body)
	}

	return sb.String()
}

// Cancel 取消当前扫描任务（对外暴露）
func (s *Scanner) Cancel() {
	s.cancel()
}

// Close 保持兼容，内部调用 cancel
func (s *Scanner) Close() {
	s.cancel()
	s.closeRawConn()
	s.isClosed.Store(true)
}

// ============================================================
// 批量扫描调度器（线程池模式）
// ============================================================

// BulkScanOption 批量扫描选项
type BulkScanOption struct {
	Scanners    []*Scanner
	Concurrency int
	OnFound     func(s *Scanner)
	TaskIde     string
	UUID        string
}

// BulkScanManager 对外暴露一个可取消的批量扫描管理器
type BulkScanManager struct {
	scanners map[string]*Scanner // key: scanner 的 UUID 或自定义 ID
	mu       sync.RWMutex
}

func (m *BulkScanManager) Register(id string, s *Scanner) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scanners[id] = s
}

func (m *BulkScanManager) CancelOne(id string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if s, ok := m.scanners[id]; ok {
		s.Cancel()
	}
}

func (m *BulkScanManager) CancelAll() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.scanners {
		s.Cancel()
	}
}

// RunBulkScan 批量并发执行多个 POC 扫描任务
func RunBulkScan(opt BulkScanOption) (packNum *int64, hitCount int64, failCount int64) {
	const fn = "RunBulkScan"

	if len(opt.Scanners) == 0 {
		return packNum, 0, 0
	}

	concurrency := opt.Concurrency
	if concurrency <= 0 || concurrency > 50 {
		concurrency = 10
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var hitAtomic, failAtomic atomic.Int64

	for _, sc := range opt.Scanners {
		sc := sc
		wg.Add(1)
		sem <- struct{}{}

		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if r := recover(); r != nil {
					failAtomic.Add(1)
					conf.TaskError(opt.TaskIde, conf.LogOption{TargetUUID: opt.UUID, LangKey: "scan.RunBulkScan-01"}, fn,
						fmt.Errorf("扫描任务 panic: %v", r))
				}
			}()

			packageNum, found, err := sc.Run()
			*packNum = *packNum + packageNum
			if err != nil {
				failAtomic.Add(1)
				return
			}
			if found {
				hitAtomic.Add(1)
				if opt.OnFound != nil {
					opt.OnFound(sc)
				}
			}
		}()
	}

	wg.Wait()
	return packNum, hitAtomic.Load(), failAtomic.Load()
}

// appendPayloadEvidence 把"命中的 payload"追加到漏洞描述末尾（payload 枚举模式的证据）。
//
// 为什么要写进描述：命中详情里真正有价值的信息是"哪条 payload 打中的"——
// 没有它，人工只能看到"存在漏洞"却无法复现；GUI 的证据区也拿不到这条信息。
func appendPayloadEvidence(desc, payload string) string {
	const marker = "【命中 payload】"
	if strings.Contains(desc, marker) {
		return desc
	}
	line := marker + payload
	if strings.TrimSpace(desc) == "" {
		return line
	}
	return desc + "\n\n" + line
}

// Snapshots 返回本次 Run() 的请求/响应快照（只读副本）。
//
// 供"把真实请求/响应回传给 AI 自行判定"的场景使用（AI 派单 request_vuln_verify 时
// 需要看到命中那一次的报文，而不是只拿到 true/false）。
//
// 取数口径：测试/取证路径（SilentReport，含 GUI「测试验证」与 AI run_temp_poc）优先返回
// **跨趟累积**的全量快照（allSnapshots）—— 多趟（payload / 目录层级）时 lastSnapshots 只剩
// 最后一趟，回传出去会让调用方以为模版只跑了一趟；任务链路则仍是本趟快照（未累积）。
func (s *Scanner) Snapshots() []RequestResponseSnapshot {
	src := s.lastSnapshots
	if len(s.allSnapshots) > 0 {
		src = s.allSnapshots
	}
	if len(src) == 0 {
		return nil
	}
	out := make([]RequestResponseSnapshot, len(src))
	copy(out, src)
	return out
}

// BuildRawRequestText / BuildRawResponseText 导出包装（供 scanFun 组装"回传给 AI 的逐包报文"）。
// 内部实现仍是同名的未导出函数——导出只是为了跨包复用，避免在 scanFun 里再写一份格式逻辑
// （两份格式一旦漂移，AI 看到的报文就会与 GUI 里看到的不一致）。
func BuildRawRequestText(snap RequestResponseSnapshot, host string) string {
	return buildRawRequestText(snap, host)
}

// BuildRawResponseText 响应对象 → 原始响应报文文本
func BuildRawResponseText(resp *T.HttpResponse) string {
	return buildRawResponseText(resp)
}
