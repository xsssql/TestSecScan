// src/types/WebTaskType.ts


export interface ScanNode {
    NodeUUID?: string
    NodeName?: string
    [key: string]: unknown
}



export interface MatchReplacementRule {
    Selected: boolean
    MatchRulesIde: string
    Type: number
    MatchRules: string
    ReplaceContent: string
    MatchRulesStatus: boolean
    IsRegex: boolean
    SpecifyUrl: string

    [key: string]: unknown
}

export interface DomainItem {
    Selected:          boolean
    BlackWhiteDomain:  string
    BlackWhiteRemarks: string
    isBlacklist:       boolean
    isEnabled:         boolean
    BlackWhiteIde:     string
    [key: string]: unknown
}




export interface FilterSettings {
    NotDisplayedFailedAccess: boolean
    binary:                   boolean
    blacklistedDomains:       boolean
    caseSensitive:            boolean
    clientError:              boolean
    css:                      boolean
    extensionHide:            string
    extensionHideEnabled:     boolean
    extensionShow:            string
    extensionShowEnabled:     boolean
    html:                     boolean
    images:                   boolean
    js:                       boolean
    json:                     boolean
    notIncludedInSearch:      boolean
    redirect:                 boolean
    regular:                  boolean
    searchText:               string
    serverError:              boolean
    success:                  boolean
    text:                     boolean
    whitelistedDomains:       string
    xml:                      boolean
    [key: string]: boolean | string  // 允许按 key 遍历赋值
}

// 任务级 AI 渗透设置（2026-08-29 阶段3 镜像 controller TaskAiSettings）
export interface TaskAuditFile {
    Name:   string  // 原始文件名
    SizeMB: number  // 文件大小（MB）
    Hash:   string  // SHA-256
    RelativePath?: string  // 控制器存储相对路径（audit/<taskIde>/<hash>/<文件名>，2026-09-09）
    Location?: string      // 文件所在位置：controller=已上传控制器（2026-09-10，与控制器镜像）
}

export interface TaskAiSettings {
    Enabled:    boolean         // 任务级 AI 启用开关（与全局 trigger.autoEnabled 取与）
    Threads:    number          // 并发线程数（1-10，默认 2）
    AuditFiles: TaskAuditFile[] // 已上传的代码审计包（只读展示，列表来自 controller GetCodeAuditPackages）
    AuditSettings?: TaskAuditSettings // 代码审计粗筛配置（五期，2026-08-29）
    // 优先使用浏览器操控请求（2026-09-13 由「优先启用无头浏览器」重定义）：
    // false(默认)=AI 自动渗透以 http_request 为主；true=AiAgent 拉起有头浏览器并优先用 browser_* 工具操控请求。
    // 全局「AI 渗透代理→设置」的无头模式是总开关，全局开启无头时不弹窗。
    PreferBrowserControl?: boolean
    // SCA 组件漏洞扫描（2026-10-25，与「代码审计粗筛」平级的独立开关）：
    // true=本任务跑 SCA 依赖分析（解析审计包内依赖清单 → 漏洞库比对）；
    // false=明确不跑（新建任务默认，需上传代码审计包后才可勾选）；
    // undefined=老任务缺省 → 控制器/AiAgent 沿用旧行为（跟随全局「依赖成分分析」总闸）。
    // 镜像控制器 TaskAiSettings.ScaEnabled（*bool 三态）。
    ScaEnabled?: boolean
    [key: string]: unknown
}

/** 任务级代码审计粗筛配置（AiSettings.AuditSettings，2026-08-29 镜像 controller TaskAuditSettings） */
export interface TaskAuditSettings {
    Enabled: boolean   // 粗筛开关（绑定审计包时默认开启）
    RuleIds: string[]  // 勾选的规则 RuleIde（含类别=整棵子树）；空=全部启用规则
}

/** 代码审计规则（GetCodeAuditRuleTreeResult.List 条目，五期 2026-08-29） */
export interface CodeAuditRuleItem {
    Id: number
    RuleIde: string
    ParentId: number
    Name: string
    Language: string
    RiskLevel: number
    CweId: string
    IsCategory: boolean
    Enabled: boolean
    Sort: number
    Builtin: boolean
    Pattern: string
    PatternNot: string
    PatternContext: string
    Description: string
    Solution: string
    CreateTime: string
    UpdateTime: string
}

/** 代码审计抑制（误报）规则（五期 2026-08-29） */
export interface CodeAuditSuppressItem {
    Id: number
    RuleIde: string
    MatchType: string  // path | fileGlob | function | lineContent
    Pattern: string
    Reason: string
    Enabled: boolean
    Sort: number
    CreateTime: string
}

/** AI 渗透结果中代码审计发现条目（AiAgent audit_findings 工具回传，五期 2026-08-29） */
export interface AuditFindingItem {
    Id: string
    RuleIde: string
    RuleName: string
    RiskLevel: number
    CweId: string
    Language: string
    File: string
    Line: number
    EndLine: number
    Snippet: string
    MatchText: string
    Status: string  // pending | confirmed | false_positive | need_more_info
    AiNote: string
}

// ==================== 主机扫描（2026-10-24） ====================
// ⚠️ 三端逐字镜像：TestSecController/config/HostScanType.go、TestSecScanClient/confType/HostScanType.go（同名 json tag）

/** 任务扫描类别（与 TaskType=normal/scheduled 定时语义正交） */
export const ScanCategoryWeb  = 'web'   // Web 扫描任务（默认）
export const ScanCategoryHost = 'host'  // 主机扫描任务

/** 端口预设 */
export type HostPortPreset = 'top100' | 'common' | 'all' | 'custom'

/** 端口扫描方式 */
export type HostScanMode = 'tcp' | 'syn'

/** 内置弱口令尝试的服务标识（第一版五个协议简单的服务） */
export type HostWeakService = 'redis' | 'ftp' | 'mongodb' | 'memcached' | 'httpbasic'

/** 主机扫描子配置（NewWebScanTaskConfig.HostScanConf；ScanCategory=host 必填）。
 *  线程/超时/代理复用外层 WebTaskConf 的 ScanConcurrency / Timeout / SecTestProxyAddress */
export interface HostScanConf {
    Targets:          string[]   // 扫描目标：IP / 域名 / CIDR 网段 / URL（取主机部分），多行逐条
    ExcludeTargets:   string[]   // 排除目标：IP / 域名 / CIDR 网段
    TemplateIde:      string     // 选中主机扫描模板 id（host_scan_template.id 字符串；''=仅用下方内联配置）
    // —— 模板展开后的生效配置（保存时按选中模板填充，可在 Tab2 微调；节点只读本层）——
    PortPreset:       string     // top100/common/top1000/all/custom
    Ports:            string     // PortPreset=custom 时的端口表达式：80,443,1000-2000
    ExcludePorts?:    string     // 排除端口表达式（2026-10-28）：80,81,88-91；从最终端口清单中剔除，对任何预设生效
    ScanMode:         string     // tcp / syn
    PingBeforeScan:   boolean    // 端口扫描前先做存活探测，不通的主机跳过
    ARPDetect?:       boolean    // ARP 存活探测（2026-10-28）：ICMP 被禁时通过广播 ARP 请求判定同网段主机存活
    MaxRetries?:      number     // 最大重试次数（0=节点默认 2）
    NodeMaxPPS?:      number     // 节点最大发包速率（包/秒，0=节点默认 8000）
    TaskMaxPPS?:      number     // 任务最大发包速率（包/秒，0=不单独限制）
    ProbeTimeout?:    number     // 探测超时秒（0=节点默认 15；SYN/ARP 收包等待）
    ServiceDetect:    boolean    // 对开放端口做 Banner 抓取与服务识别
    WebFingerprint:   boolean    // 对 HTTP 开放端口做 Web 指纹识别（结论写资产 Extra）
    WeakBrute:        boolean    // 开启弱口令尝试
    WeakServices:     string[]   // 参与弱口令尝试的服务（redis/ftp/mongodb/memcached/httpbasic）
    WeakUserDict:     string[]   // 自定义弱口令用户名字典（每行一条；空=节点内置精简字典）
    WeakPassDict:     string[]   // 自定义弱口令密码字典（每行一条；空=节点内置精简字典）
    WeakConcurrency:  number     // 弱口令尝试并发（0=节点默认 20）
    WeakTimeout:      number     // 弱口令单次尝试超时秒（0=节点默认 3）
    PortWorkers:      number     // 端口扫描并发（0=节点默认 500）
    PortTimeout:      number     // 单端口连接超时秒（0=节点默认 2）
    UdpProbe?:        boolean    // UDP 探测（镜像两 Go 端 config/confType.HostScanConf.UdpProbe；2026-10-25 补 TS 欠账）
}

/** 主机扫描模板（host_scan_template 表行；Tab2 直接增删改） */
export interface HostScanTemplate {
    Id:               number     // 0=新增
    Name:             string     // 模板名（唯一；默认语言=中文的内容）
    Remark:           string     // 备注（默认语言=中文的内容）
    Languages?:       string     // 多语言文案（2026-11-07）：JSON 文本 {"en":{"Name":"...","Remark":"..."}}；空=未提供
    PortPreset:       string     // top100/common/top1000/all/custom
    Ports:            string     // 自定义端口表达式
    ExcludePorts?:    string     // 排除端口表达式（2026-10-28）：80,81,88-91
    ScanMode:         string     // tcp / syn
    PingBeforeScan:   boolean    // 存活探测开关
    ARPDetect?:       boolean    // ARP 存活探测开关（2026-10-28）
    MaxRetries?:      number     // 最大重试次数（0=节点默认 2）
    NodeMaxPPS?:      number     // 节点最大发包速率（0=节点默认 8000）
    TaskMaxPPS?:      number     // 任务最大发包速率（0=不单独限制）
    ProbeTimeout?:    number     // 探测超时秒（0=节点默认 15）
    ServiceDetect:    boolean    // 服务识别开关
    WebFingerprint:   boolean    // Web 指纹开关
    WeakBrute:        boolean    // 弱口令开关
    WeakServices:     string     // 参与弱口令的服务，JSON 数组字符串：["redis","ftp"]
    WeakUserDict:     string     // 自定义弱口令用户名字典（换行分隔原文；空=节点内置精简字典）
    WeakPassDict:     string     // 自定义弱口令密码字典（换行分隔原文；空=节点内置精简字典）
    WeakConcurrency:  number     // 弱口令并发
    WeakTimeout:      number     // 弱口令单次尝试超时秒
    PortWorkers:      number     // 端口扫描并发
    PortTimeout:      number     // 单端口连接超时秒
    IsBuiltin:        boolean    // 内置模板（首启导入；GUI 可改可删）
    CreateTime:       string
    UpdateTime:       string
}

/** 主机扫描模板列表查询请求（分页+关键字；Keyword 空=全部） */
export interface HostScanTemplateListReq {
    Keyword:     string
    CurrentPage: number
    PageSize:    number
}

/** 主机扫描任务资产明细分页查询请求 */
export interface HostScanResultListReq {
    TaskIde:     string
    CurrentPage: number
    PageSize:    number
}

/** 主机扫描资产明细（host_scan_result 表行；唯一键 TaskIde+Host+Port） */
export interface HostScanResultRow {
    Id:         number
    TaskIde:    string
    Host:       string     // 用户输入形态的目标（IP/域名）
    IP:         string     // 解析出的 IP
    Port:       number     // 开放端口，0=存活但无开放端口的主机行
    Protocol:   string     // tcp / udp（第一版仅 tcp）
    Service:    string     // 识别出的服务名
    Banner:     string     // Banner 原文（截断存储）
    Extra:      string     // 扩展 JSON（Web 指纹结论等）
    UpdateTime: string
}

export interface WebTaskConf {
    // -------- 任务设置1：代理 --------
    TaskIde:                    string
    EditMode:                   boolean
    /**
     * ScanTargetList 勾选目标的明文清单（2026-11-09 新增，禁止扫描拦截用，见 CLAUDE.md 3.1044）：
     * AddSaveTask 组包前写入（选中行的域名/URL + 主机扫描目标），随任务配置一起提交；
     * 控制器 SaveWebTask 落库前用它做禁止扫描清单硬校验（不依赖 PassiveTraffic 内存态）。
     * ⚠️ 控制器侧镜像字段：config.NewWebScanTaskConfig.ScanTargetList（同名 json tag）。
     */
    ScanTargetList?:            string[]
    /** 控制器标记：这是刚分配的全新草稿 ID（见 NewWebTask.vue 的 NewWebTaskConfig 分支） */
    IsNewDraft?:                boolean
    SpecialFlag:                string  //特殊标记，check=检查 user=用户标记跳过定时任务检查
    CaptureDownProxyAddress:    string
    SecTestProxyAddress:        string
    ScanNodeMitmProxyPort:      string
    ControllerProxyListenPort:  string
    TaskType:                   string  //普通扫描任务
    /** 扫描类别（2026-10-24）：web=Web扫描任务 host=主机扫描任务，与 TaskType（定时语义）正交；空=web（老任务兜底） */
    ScanCategory?:              string
    /** 主机扫描子配置（ScanCategory=host 必填；Web 任务带值=混合任务，预留） */
    HostScanConf?:              HostScanConf
    ProxyMode:                  string
    MitmProxyAuthUser:          string
    MitmProxyAuthPass:          string
    SelectedEngine:             string
    ScanNodeArr:                ScanNode[]
    AllowSourceIPs:             string[]
    DefMatchReplacementRules:   MatchReplacementRule[]
    DefDomainListBlackWhite:    DomainItem[]

    // -------- 任务设置3 --------
    HostsContent:     string
    SkipScanDomainIP: string
    ScanningRange:    string

    // -------- 高级设置 --------
    GlobalCookies:               string
    DefaultCustomProtocolHeader: string
    ScanPriority:                string
    ScanConcurrency:             number
    SmartThreadAdjust?:          boolean  //智能调节线程（2026-10-21，默认开启）：开启时扫描节点按目标健康状态自动降并发并在恢复后逐步回升；关闭后始终使用 ScanConcurrency 固定并发。镜像控制器 *bool 字段，undefined 视为开启
    RetryCount:                  number
    Timeout:                     number
    PageEncoding:                string
    RefreshCookie:               boolean
    EnableAutoCrawl:             boolean  //启用自动化爬虫（2026-09-20，默认关闭）：任务首次下发时由扫描节点按勾选的URL爬一轮同域链接
    /** 主机发现端口启用爬虫（2026-10-29，默认关闭）：打开且本任务附带主机扫描时，主机扫描发现的 HTTP/HTTPS 端口作为爬虫额外起点并自动加入扫描目标。归属只要求与勾选 URL 同域名/IP（不要求端口），但「限定扫描范围」写了端口时端口必须一致。镜像控制器/节点 HostPortCrawl */
    HostPortCrawl?:              boolean
    AutoCrawlDepth:              number   //爬虫深度（2026-09-20，默认3层，范围1-10）
    // -------- 自动化爬虫最近一次结果统计（2026-10-23，控制器随爬虫结果落库回写；镜像控制器/节点字段）--------
    AutoCrawlVisited?:           number   //实际抓取成功的页面数
    AutoCrawlAccepted?:          number   //实际接收并加入扫描目标的条数
    AutoCrawlFailed?:            boolean  //本次爬取是否整体失败
    AutoCrawlReason?:            string   //整体失败原因（仅展示）
    AutoCrawlAt?:                string   //结果落库时间
    FingerprintFilterMode?:      string   //网站指纹过滤（2026-10-22）：""=跟随节点配置；off/dry-run/on
    FingerprintActiveProbe?:     boolean  //主动指纹探测（2026-10-22）：undefined=跟随节点配置（默认 true）
    /** 版本匹配（2026-11-22，默认开启）：开启后站点画像识别的组件版本号按本地 CVE 漏洞库受影响区间
     *  自动匹配，命中生成「版本匹配」（VulnID=vuln-cvelib）标签漏洞；关闭后本任务不做 CVE 库版本匹配，
     *  不影响 POC 扫描与其它检测。镜像控制器 *bool 字段（节点不消费），undefined 视为开启。 */
    EnableCveLibMatch?:          boolean
    SiteLang?:                   string   //网站语言（2026-10-24）：""=自动识别（默认）；unknown=未知不过滤；php/java/jsp/aspx/asp/dotnet/go/python 用户直接指定，POC 过滤与目录字典过滤消费
    ISMultiNodeScan:             boolean  //启用多节点扫描
    RandomAssignScanNode:        boolean  //随机分配扫描节点（2026-09-10，默认选中）：选中后保存任务无需选择扫描引擎，扫描时由任意可用节点拉取执行
    EnablePocScan:               boolean  //启用POC扫描（2026-09-10，默认选中）：关闭后任务不下发扫描节点，仅执行AI分析（AI代码审计/AI渗透）；镜像控制器 *bool 字段，null 视为选中
    RealtimeSensitiveMatch:      boolean  //实时匹配敏感信息（2026-10-09，默认关闭）：开启后扫描节点对被动流量（HTTP/WebSocket/SSE 响应内容）按 vuln-000007 敏感信息规则实时匹配，命中写入「系统总览>扫描结果」并在状态栏提示；镜像控制器 bool 字段

    // -------- 任务基本信息 --------
    TaskName:     string
    TaskRemark:   string
    ScheduleTask: ScheduleTask  //定时任务

    // -------- 过滤器设置 --------
    FilterSettings: FilterSettings

    // -------- 任务级 AI 渗透设置（2026-08-29 阶段3） --------
    AiSettings?: TaskAiSettings

    // 动态扩展字段（webScanTaskDefConf 等函数 Object.assign 进来的）
    TaskStatus?:             number
    /** 暂停原因（2026-11-02，镜像控制器 NewWebScanTaskConfig.PauseReason）：
     *  manual=人工暂停（只能手动继续）；schedule=执行时间段到点自动暂停（下个执行时间段自动恢复）。
     *  状态码仍统一为 3，仅用于界面区分「手工暂停/系统暂停」。 */
    PauseReason?:            string
    /** 系统暂停时刻（2026-11-02，镜像控制器 SchedulePausedAt；旧任务缺 PauseReason 时由控制器折算 PauseReason） */
    SchedulePausedAt?:       string
    EncodingGroups?:         unknown[]
    extensionShowEnabled?:   boolean
    extensionHideEnabled?:   boolean
    VulnTemplateCalc: VulnTemplateCalc
    [key: string]: unknown
}

export interface HttpTrafficRow {
    TaskIde:             string
    IdeTraffic:          string
    Domain:              string
    URL:                 string
    TLS:                 string
    Selected:            boolean
    Title:               string
    Method:              string
    ReqMIME:             string
    ResMIME:             string
    ResultCode:          string
    StatusCode:          number | null
    RemoteIp:            string
    IsRequestSuccess:    boolean
    Proto:               string
    RequestLength:       number
    ResponseLength:      number
    RequestHeadersRaw:   string
    RequestBody:         string
    ResponseHeadersRaw:  string
    ResponseBody:        string
    IsRequestModified:   boolean
    IsResponseModified:  boolean
    // RespTruncated 响应体为截断前缀（2026-11-12，3.1080）：响应超过节点捕获上限（1MB）时
    // MITM 已流式实时转发给浏览器，被动流量只保留前 1MB 供预览（三端镜像，扫描节点 TaskScan.go）。
    RespTruncated?:      boolean
    // RawRelayed 畸形 / 走私类请求原样透传（2026-12-27）：扫描节点网关对 net/http 会拒绝或规范化的
    // 请求按原始字节隧道转发并整段录制（三端镜像：节点 TaskScan.go / 控制器 packType.go）。
    // RawRelayReason 是触发原因代码（cl-te / transfer-encoding / content-length / bare-lf / obs-fold / header）。
    RawRelayed?:         boolean
    RawRelayReason?:     string
    ElapsedMs:           number
    // RequestAt 请求发起时间（Unix 毫秒，镜像 Go HttpTraffic.RequestAt）：扫描URL 底部状态栏「最后请求」
    RequestAt?:          number
    RawRequestOriginal:  string
    RawResponseOriginal: string
    // 2026-10-15 标记（扫描URL 表格右键「标记」写入）：'' = 未标记 / 'high' = 高权限账号 / 'low' = 低权限账号。
    // 语义 = "这条数据包是用哪个权限的账号的会话抓到的"，供**后续自动越权测试**用高低两条会话做对比；
    // 随任务配置持久化（CollectResult.Data.HttpAuthzMarks），与"是否勾选参与本次扫描"互不影响。
    AuthzMark?:          '' | 'high' | 'low'
    // 2026-10-21 根域名标记（扫描URL 表格右键「标记为根域名」写入）：true = 该行的 URL 路径就是网站根目录，
    // 测试深度=域名扫描（single-domain）的 POC 会拼接到 RootPath 之后；与 AuthzMark 互不干扰。
    // 随任务配置持久化（CollectResult.Data.HttpRootDomainMarks，键=IdeTraffic，值=RootPath）。
    RootDomainMark?:     boolean
    RootPath?:           string
    _rowIndex?:          number
    [key: string]: unknown
}

export interface WebsocketRow {
    IdeTraffic: string
    TaskIde:    string
    [key: string]: unknown
}

export interface SSERow {
    IdeTraffic: string
    TaskIde:    string
    [key: string]: unknown
}

export interface TcpMessage {
    CommandA: string
    TaskIde?: string
    Data?:    unknown
    [key: string]: unknown
}

// ── MITM 拦截（新建Web任务>拦截数据包 tab，2026-09-29）───────────────────
// ⚠ 三端镜像协议：扫描节点 confType/MitmIntercept.go 的同名字段必须逐字一致。

export interface MitmInterceptPacket {
    TaskIde:     string
    FlowId:      string
    Direction:   string  // request=请求方向 response=响应方向
    Method:      string
    URL:         string
    Host:        string
    StatusCode?: number
    TLS:         string
    RawRequest:  string  // base64（[]byte 的 JSON 序列化形式）
    RawResponse?: string // base64（仅响应方向）
    QueuedAt:    number
}

export interface MitmInterceptAction {
    TaskIde:     string
    FlowId:      string
    Direction:   string
    Action:      string  // forward=放行 drop=丢弃
    RawRequest?: string  // base64，修改后的请求报文（空=不修改，「下一个」）
    RawResponse?: string // base64，修改后的响应报文
}

export interface MitmInterceptResult {
    TaskIde: string
    OK:      boolean
    Enable?: boolean
    FlowId?: string
    Message?: string
}

export interface CollectResult {
    CommandA: string
    Data: {
        _action:                  string
        CreateTime:               string
        HttpSelectedScanUrlRowIde: string[]
        // 2026-10-15 权限标记：数据包标识(IdeTraffic) → 'high'（高权限账号）/ 'low'（低权限账号）。
        // 只收"已标记"的行（未标记不入库）；与 HttpSelectedScanUrlRowIde 正交——
        // 勾选决定扫哪些包，标记描述"这条包是谁的会话"，供**后续自动越权测试**使用。
        // 控制器侧镜像字段：config.NewWebScanTaskConfig.HttpAuthzMarks（同名 json tag）。
        HttpAuthzMarks:            Record<string, string>
        // 2026-10-21 根域名标记：数据包标识(IdeTraffic) → 站点根路径（如 '/pass/'）。
        // 只收"已标记为根域名"的行；扫描节点只对 single-domain POC 使用，未标记的行仍按主机根拼接。
        // 控制器侧镜像字段：config.NewWebScanTaskConfig.HttpRootDomainMarks（同名 json tag）。
        HttpRootDomainMarks:       Record<string, string>
        WsSelectedScanUrlRowIde:   string[]
        SSESelectedScanUrlRowIde:  string[]
        SelectedVulnIds:           string[]
        SelectedVulnIdsAdd:        string[]
        SelectedVulnIdsSub:        string[]
        [key: string]: unknown
    }
}

export interface GConfigState {
    PageEncoding: string
    GuiScanNode:  ScanNode[]
}


export interface ScheduleTaskType {
    Type: string
    StartDate: string
    EndDate: string
    StartTime: string
    EndTime: string
    Weekdays: number[]
    MonthDays: number[]
    IntervalUnit?: 'days' | 'weeks' | 'months'
    IntervalValue?: number
    [key: string]: unknown
}

export interface ScheduleTask {
    Type: string
    StartDate: string
    EndDate: string
    StartTime: string
    EndTime: string
    Weekdays: number[]
    MonthDays: number[]

    IntervalUnit?: 'days' | 'weeks' | 'months'
    IntervalValue?: number
    [key: string]: unknown
}

// 深度契合后端的漏洞模板规则计算内核
export interface VulnTemplateCalc {
    TemplateIde: string;
    SearchKey: string;
    CalcVulnResult: string[];         // 固定模板模式下存放的已被确定的 VulnIde 数组
    SelectionHistory: VulnSelectionHistory[]; // 动态模板模式下存放的多维叠加历史足迹
}

// 深度契合后端多维快照历史项的数据解构
export interface VulnSelectionHistory {
    SearchKey: string;
    SelectAll: boolean;
    IsScopeTemplateOnly: boolean;
    AddVulnArr: string[];
    SubVulnArr: string[];
    AddVulnMap?: Record<string, any>;
    SubVulnMap?: Record<string, any>;
    IsGlobalAdjustment?: boolean;
}
