/**
 * bruteForce/bruteTypes.ts —— 爆破列表模块的**数据模型与默认值**（2026-10-05 新增）
 *
 * 定位：本目录（`utils/bruteForce/`）是「爆破列表」的**纯逻辑层**，不依赖 Vue / Electron，
 * 可直接被 `node --experimental-strip-types` 单测（见 tests/bruteForce.test.ts）。
 * 组件只负责渲染与调用这些纯函数。
 *
 * 概念对照（Burp Intruder）：
 *   · 载荷源 PayloadSource —— 一个"取值算法"（文件/列表/随机/顺序/组合…）+ 它的 payload 处理链；
 *   · 变量 BruteVariable —— 数据包里被 `§名字§` 包起来的一个插入点，**绑定**到某个载荷源；
 *     多个变量可以绑同一个载荷源（= 用户要求的"多个变量绑定一种算法"）；
 *   · 攻击模式 attackMode —— 笛卡尔积（cluster bomb）/ 齐步（pitchfork）。
 *
 * 变量占位符语法：`§name§`（U+00A7）。发送前整段 token 被替换成处理后的 payload 值。
 * 之所以把占位符写进**报文文本本身**（而不是维护一份 [start,end) 偏移表）：
 * 文本是唯一事实来源，编辑/粘贴/持久化都不会让偏移错位；高亮只需按 token 正则着色。
 */

// ───────────────────────── 载荷类型 ─────────────────────────

/** 载荷源类型：文件 / 列表 / 序列 / 组合 / 日期 / 大小写变体 / 字符替换 / 空载荷(重复) / DNSLog 域名 /
 *  重复字符串 / 时间戳 / CIDR 网络地址 / 随机系（随机系按用户要求排最后） */
export type PayloadKind =
    | 'file'
    | 'list'
    | 'sequence'
    | 'charsetBrute'
    | 'dateRange'
    | 'caseVariants'
    | 'charSub'
    | 'nullPayload'
    | 'dnslog'
    | 'repeatStr'
    | 'timestamp'
    | 'cidr'
    | 'randomDigits'
    | 'randomLetters'
    | 'randomAlnum'
    | 'randomHex'
    | 'randomUuid'

/** 大小写模式（随机字母 / 组合用） */
export type LetterCase = 'lower' | 'upper' | 'mixed'

/** 载荷源：一种"取值算法" + 参数 */
export interface PayloadSource {
    id: string                 // 'P1' / 'P2' …（语言无关的稳定标识）
    kind: PayloadKind
    /** 文件型：本地字典文件路径（内容按行读取，读入后存 fileText，避免运行期反复读盘） */
    filePath: string
    fileText: string
    /** 列表型：一行一个 */
    listText: string
    /** 随机型：长度 + 数量 */
    randLen: number
    randCount: number
    letterCase: LetterCase
    /** 数字序列：起止/步长/左侧补零位数 */
    seqStart: number
    seqEnd: number
    seqStep: number
    seqPad: number
    /** 字符集组合：字符集 + 最小/最大长度（含两端），枚举所有组合 */
    charset: string
    bruteMinLen: number
    bruteMaxLen: number
    /** 日期型：起止日期 + 格式（常用格式由 dateFormats() 提供） */
    dateStart: string
    dateEnd: string
    dateFormat: string
    dateStepDays: number
    /** 空载荷：重复次数（用于"同一请求重复发送 N 次"，payload 恒为空串） */
    nullCount: number
    /** DNSLog 域名模板（3.534）：完整域名，`*` 为单字符通配（如 `AAAAA*.dns.secscan.cn`） */
    dnslogDomain: string
    /** 重复字符串（3.535）：文本 × repeatCount 次拼接成一条载荷 */
    repeatText: string
    repeatCount: number
    /** 时间戳（3.535）：起始时间（datetime-local 格式 yyyy-MM-ddTHH:mm:ss）+ 步长秒 + 数量 + 输出格式 */
    tsStart: string
    tsStepSec: number
    tsCount: number
    tsFormat: 'str' | 'epoch' | 'epochMs'
    /** CIDR 网络地址（3.535）：如 192.168.0.0/16（IPv4，展开网段内全部地址） */
    cidrText: string
    /** payload 处理链（按顺序应用，可添加多个） */
    process: PayloadProcessor[]
    /**
     * 函数式专属源标记（3.531）：值 = 拥有它的变量键（base，如 `S1.v1`）。
     * 该源的 kind/参数是报文里 `§base.fn(args)§` token 的**镜像**（双向同步）；
     * 无此字段 = 普通共享源（旧语义，多个变量可绑同一源）。
     */
    fromToken?: string
}

/** payload 处理步骤类型 */
export type PayloadProcessKind =
    | 'prefix' | 'suffix' | 'replace'
    | 'upper' | 'lower'
    | 'encodeBase64' | 'encodeUrl' | 'encodeUrlAll' | 'encodeHtml' | 'encodeHex'
    | 'hashMd2' | 'hashMd4' | 'hashMd5' | 'hashSha1' | 'hashSha256' | 'hashSha384' | 'hashSha512'
    | 'js'

/** 一条 payload 处理规则 */
export interface PayloadProcessor {
    id: string
    kind: PayloadProcessKind
    /** 前缀/后缀：文本；替换：查找串；JS：函数体源码 */
    arg1: string
    /** 替换：替换为 */
    arg2: string
    useRegex: boolean
    caseInsensitive: boolean
}

/** 变量（数据包里的插入点） */
export interface BruteVariable {
    id: string
    name: string
    /** 绑定的载荷源 id */
    sourceId: string
}

/**
 * 攻击模式（界面上的三种）：
 *   · pitchfork   —— **行行对齐**：各变量取同一序号（短集合用末值补齐）
 *   · clusterBomb —— **交叉**：笛卡尔积，每个变量独立枚举
 *   · sharedDict  —— **使用同一字典（不拆分）**：②里只有一个「通用变量」，它绑定的载荷源被全部变量
 *                    共用，每一轮所有变量取同一行，请求数 = 字典行数
 *   · splitDict   —— **按分隔符拆分**：只用一个载荷源，每行按分隔符拆成 N 段一一对应 N 个变量
 *                    （两者内部都等价于"N 个等长数组 + 行行对齐"，因此节点侧无需新增模式）
 */
export type AttackMode = 'clusterBomb' | 'pitchfork' | 'sharedDict' | 'splitDict'

// ───────────────────── 步骤链配置（3.506，GUI 本地模型/持久化用） ─────────────────────

/** 提取器配置（配在某一步的响应上，产出 §$步号.名字§ 变量） */
export interface BruteExtractor {
    id: string
    name: string
    from: 'body' | 'headers' | 'status'
    regex: string
    group: number
}

/** 一个步骤 = 一条报文模板 + 提取器 + 中止条件 + 判定标记 */
export interface BruteStep {
    id: string
    template: string
    once: boolean
    extractors: BruteExtractor[]
    stopIfNot: string
    judge: boolean
    /**
     * 本步骤是否 HTTPS（3.523 用户需求：每个步骤请求的域名可能不同，http/https 也应按步独立；
     * 旧配置无此字段 = undefined → 迁移时按旧全局 isHttps 回填）。
     */
    isHttps?: boolean
    /**
     * 二进制步骤标记（2026-10-09）。
     *
     * true = 本步报文是**二进制包**（上传文件类：multipart 里带图片/压缩流等），
     * `template` 是 latin1 字节透明文本（1 字符 = 1 字节），原始字节另存在
     * `BruteForceModule` 的 `rawBytesOf(step)` 旁路表里；下发时走 base64 字节通道
     * （`TemplateBinary` + `TemplateBase64`），发送前**不做 CRLF 归一化**、
     * **不做请求体字符集编码**（见 HttpBrute.go sendStep 的 rawBinary 分支）。
     *
     * false/undefined = 文本步骤（既有行为：下发 `Template` 文本，节点 toCRLF + 按
     * BodyCharset 编码请求体）。
     */
    binary?: boolean
    /**
     * 装载本步报文时**探测到的编码**（2026-10-09）。
     *
     * 用途：`设置 > 基础设置 > 页面编码` 为 `Auto` 时，报文编码要"按本包识别"——
     * 与「数据包重放」同一口径（协议头 charset > HTML meta > 域名缓存 > 主进程探测）。
     * 识别结果记在这里，下发时作为 `BodyCharset`，节点据此把请求体编码回目标编码
     * （字节闭环，中文站点不乱码）。空串 / 未探测到 = 不强制编码（原样/UTF-8）。
     */
    detectedCharset?: string
    /**
     * 本包本侧**显式选择**的编码（2026-11-25）。
     *
     * 与 `detectedCharset` 的区别：那个是"自动探测到的事实"，这个是"用户明确要求的"。
     * 来源：扫描URL/重放的编码胶囊（随载荷 `RequestCharset` 带过来）。
     * 非 'Auto' 时优先级最高 —— 既用于解码展示文本，也作为下发 `BodyCharset`，
     * 并且**覆盖二进制判定**（用户指定了 GBK 就别再按字节直显）。
     */
    packetCharset?: string
    /**
     * 本步「真实连接地址」覆写（2026-12-03，host[:port]，无 scheme）。
     *
     * 语义与「数据包重放」的 replay-host-tag 同款：标签专门用于 Host 头篡改类漏洞验证 ——
     * 报文 Host 头与实际 TCP 连接地址允许不同，标签显示/双击编辑的是**连接地址**，
     * 编辑**不写回报文**（报文 Host 原样发出）。
     * undefined/空 = 未覆写，连接目标按模板解析（Host 头/绝对 URL，旧行为兜底）；
     * 装载报文（loadPacket / 载入示例 / 全选粘贴整包）时初始化一次，之后不再跟随模板编辑。
     */
    targetHost?: string
}

/** 新建一个空步骤（模板默认 GET 首页） */
export function defaultStep(id: string, template = ''): BruteStep {
    return {
        id,
        template: template || ['GET / HTTP/1.1', 'Host: example.com', 'Connection: close', ''].join('\r\n'),
        once: false,
        extractors: [],
        stopIfNot: '',
        judge: false,
        isHttps: false,
    }
}

/** 新建一个空提取器 */
export function defaultExtractor(id: string, name: string): BruteExtractor {
    return { id, name, from: 'body', regex: '', group: 1 }
}

/**
 * 步骤链是否启用（决定下发时带不带 Steps）：
 * 多于 1 步，或单步里配了提取器 / 中止条件 / once / 判定标记时启用。
 */
export function chainEnabled(steps: BruteStep[]): boolean {
    if (steps.length > 1) return true
    const s = steps[0]
    if (!s) return false
    return !!(s.once || s.judge || s.stopIfNot.trim() || s.extractors.length > 0)
}

/**
 * 是否为提取变量的**引用** token（`$步号.名字`，步号 = Steps 数组下标，0 起 —— 与节点侧
 * HttpBrute.go chainRefName 同口径；界面"步骤 N"是 1 起，故第 2 步提取的变量写作 §$1.名字§）。
 * 模板变量列表要把它排除：引用不算载荷变量，不参与载荷绑定与请求数组合。
 */
export function isChainRefName(name: string): boolean {
    return /^\$\d+\./.test(name)
}

/**
 * 一个返回匹配字符的**逐行独立配置**（3.519，用户需求：表格里每个关键字单独显示/勾选
 * 是否启用、文本匹配/正则、排除协议头、忽略大小写）。
 * 关联：keywordUseRegex 等三个全局布尔保留，语义降级为"右侧添加框的**新关键字默认选项**"；
 * 下发协议走 HttpBruteKeywordWire（与 Go 侧 HttpBruteKeywordData 逐字镜像）。
 *
 * 2026-10-30（压测并入爆破列表）：新增 `markSuccess`（标记为成功）与 `target`（匹配域）：
 *   · markSuccess=true 的关键字 = "命中即成功"：压力测试模式下生成 SuccessRules 规则
 *     （旧节点回落 状态码列表 + 响应体关键字 兼容字段）；爆破模式的报告把
 *     "命中成功标记的行数"作为测试报告的成果指标（BruteRunRecorder 统计）。
 *   · target：本关键字在响应的**哪个区域**里匹配 —— ''=响应包（响应体口径，excludeHeaders
 *     继续生效）、'status'=仅状态行、'headers'=协议头区（状态行+响应头，不含响应体）、
 *     'full'=完整包（状态行+协议头+响应体整体匹配，2026-10-31）。
 *     与 Go 侧 HttpBruteKeywordData.Target 逐字镜像，改字段必须两端同改。
 */
export interface BruteKeywordItem {
    /** 关键字文本（正则模式下是正则表达式；target='status' 时是状态码规格，如 200 / 200-399） */
    text: string
    /** 是否勾选（启用）：不勾则该行不参与命中判定，但仍占下标（与 GUI 列头/节点 Hits 下标对齐） */
    enabled: boolean
    /** true = 正则匹配；false = 文本匹配（界面上"文本/正则"两列互斥） */
    useRegex: boolean
    /** 排除协议头：只在响应体里找（仅 target 为响应包匹配时生效） */
    excludeHeaders: boolean
    /** 不区分大小写（文本双降级比对；正则 GUI 走 'i' 标志、节点走 (?i) 前缀） */
    caseInsensitive: boolean
    /** 标记为成功：命中该关键字 = 测试成功（压测成功判定 / 爆破报告成果指标） */
    markSuccess: boolean
    /** 匹配位置：'' = 响应包（旧口径）；'status' = 仅状态行；'headers' = 协议头区（含状态行）；'full' = 完整包 */
    target: KeywordTarget
}

/** 匹配位置取值（匹配位置列/下拉框的合法集合，UI 与节点同口径；'' = 响应包） */
export type KeywordTarget = '' | 'status' | 'headers' | 'full'

/** 爆破运行设置（"其他设置 / 基础设置 / 负载均衡设置"） */
export interface BruteSettings {
    /** 扫描节点 UUID；空串 = 本机 Electron 直发 */
    selectedNode: string
    /**
     * 返回字符关键字列表（每行一个；支持正则）。
     * 3.519 起为 **keywordItems 的派生文本**（itemsToKeywordText 同步回写），
     * 保留它是为了：结果列表列头 / 导入 jsonl / 旧配置与旧节点兼容都在这条文本上。
     */
    keywords: string
    /**
     * 3.519 起的**唯一事实来源**：每个关键字一行独立选项（见 BruteKeywordItem）。
     * 旧配置（只有 keywords + 三个全局布尔）在 loadConfig 里展开迁移成 items。
     */
    keywordItems: BruteKeywordItem[]
    /** 新关键字的默认选项：正则匹配（3.519 起不再是运行期全局开关） */
    keywordUseRegex: boolean
    /** 新关键字的默认选项：排除协议头（3.519 起不再是运行期全局开关） */
    keywordExcludeHeaders: boolean
    /** 新关键字的默认选项：忽略大小写（3.503 引入全局语义，3.519 起降级为默认选项） */
    keywordCaseInsensitive: boolean
    /** 新关键字的默认选项：匹配位置（2026-10-31 用户需求：''=响应包 / 'status' / 'headers' / 'full'） */
    keywordTarget: KeywordTarget
    /** 新关键字的默认选项：成功认定标记符（2026-10-31 用户需求：勾上 = 新行直接参与成功判定） */
    keywordMarkSuccess: boolean
    /** 关键字匹配范围（3.518）：参与匹配的步骤下标（0 起）；空数组 = 仅判定步（缺省，兼容旧行为） */
    matchSteps: number[]
    // successStatusCodes（其他设置>成功判定 的成功状态码输入框，2026-10-30）已删除
    // （2026-10-31 用户需求）：成功判定唯一取决于返回匹配字符里勾了「成功认定标记符」的行，
    // 压测组包时按行 target 域拆成 SuccessRules / 兼容字段（见 BruteForceModule.startStressFlow）。
    /**
     * 多节点自动分布（2026-10-30，用户需求）：勾选后压力测试由控制器按目标分片自动分配节点；
     * 不勾 = 只在「扫描节点」下拉选中的单一节点上压测。
     */
    multiNodeAuto: boolean
    /** 多节点自动分布的最多节点数（1~64，与 StressConf.MaxNodes 同义） */
    maxNodes: number
    // stressMode（①数据包页的压测模式开关，2026-10-30）已删除（2026-10-31 用户需求）：
    // 压测模式改由 StressConf.Enabled（②「启用压力测试」总开关）唯一控制。
    /** 基础设置 */
    threads: number
    retryCount: number
    followRedirect: boolean
    retryPauseMs: number
    delayMs: number
    urlEncodePayload: boolean
    /** 负载均衡设置：命中的状态码 / 响应包含的字符 → 重新请求（`|` 分隔） */
    retryStatusCodes: string
    retryBodyKeywords: string
    /**
     * 结果保留上限（行）。结果走列式紧凑存储（每行约 46 字节 + 载荷下标），
     * 但千万行仍需数百 MB 内存 —— 超过上限的行只统计不存储（界面会提示）。
     */
    maxRows: number
    /** 按分隔符拆分（splitDict）时，行内各变量值的分隔符（如 `admin:123456` 用 `:`；空 = `:`） */
    sharedDelimiter: string
    /** 按分隔符拆分时选用的载荷源 id（空 = 第一个载荷源） */
    splitSourceId: string    // bodyCharset（报文编码）已删除（3.504）：统一取全局 设置>其他设置>页面编码（pageEncoding store），
    // 由 BruteForceModule 组装 wire 时换算（'Auto'→''），节点协议字段 BodyCharset 保持不变。
    /**
     * 自动计算 Content-Length（2026-12-29，全局开关，默认 true；右键「设置 → 自动计算 Content-Length」）：
     * 开始测试发送时按最终报文（载荷替换后）的实际 body 长度重算 Content-Length；
     * 随 httpBrute / httpBrute-dryrun 下发（HttpBruteWire.AutoContentLength / HttpBruteStepWire 同义），
     * 节点侧渲染后修正。只影响发送用字节，不改用户编辑器里保存的模板文本。
     */
    autoContentLen: boolean
}

/** 一条爆破结果（本地直发模式用；节点模式走 HttpBruteItemWire，落库同形） */
export interface BruteResult {
    index: number                     // 序号（从 1 开始）
    /** 各变量的**载荷下标**（存储层按它还原载荷文本，不重复存字符串） */
    valIndices: number[]
    values: string[]                  // 各变量的原始 payload（未处理，展示用）
    finalValues: string[]             // 处理后实际发送的值
    requestText: string
    responseText: string
    statusCode: number
    statusLine: string
    rawHeaders: string
    bodyText: string
    length: number                    // 响应完整报文长度（字节）
    elapsedMs: number
    retries: number
    error: string
    matchedKeywords: string[]
    redirectChain: string[]
    /** 该结果对应的请求是否触发了"负载均衡"重试条件（仅作展示标记） */
    retryMatched: boolean
}

/** 运行期统计（进度条 / 状态栏用） */
export interface BruteProgress {
    total: number
    done: number
    success: number
    failed: number
    retried: number
    hits: number
    running: boolean
    /** 循环压测（2026-11-02）：进度条按「第一轮」循环显示（done % total），
     *  total = 载荷组合总数（RoundSize）。 */
    cycleRound?: boolean
}

// ───────────────────────── 常量与默认值 ─────────────────────────

/** 单次攻击的载荷组合上限：超过则拒绝启动（防止内存/时间失控） */
export const MAX_ATTACK_TOTAL = 500000

/**
 * 载荷条数上限（3.509 起两类统一 **100 万**）：
 *   · 文本派生型（列表 / 文件）：此前 20 万会把"60 万行字典"静默截掉 2/3（用户实测踩坑）——
 *     文本既然已经进内存（fileText/listText），cap 再小也省不出来，统一放宽到 100 万；
 *   · 生成型（数字序列 / 随机 / 字符集组合 / 日期 / 空载荷）：100 万。
 *   仍然**超上限的生成类参数**（如 randCount=500 万）按上限截断——截断不再静默：
 *   开始执行前 GUI 会对比"原始行数 vs 载荷条数"并提示（Brute.Alert.SourceTruncated）。
 *   组合总数的"建议值 50 万"走**确认后可继续**（软限制，见 BruteForceModule.runAttackFlow），
 *   真正的硬顶 = 「结果保留上限」（节点 MaxResults 与存储上限同口径）。
 */
/**
 * 「负载均衡」重试的下限（2026-10-05 在线联调后新增）。
 *
 * 背景：负载均衡设置（命中状态码 / 响应字符就重新请求）与基础设置的「网络错误重试次数」
 * 共用一个重试预算，而后者**默认 0** —— 于是"配了 500 就重试却一次也不重试"，
 * 从界面看这个功能像是坏的（在线联调里连续两条用例静默失效才发现）。
 * 语义上两者也不同：网络错误重试管传输失败，负载均衡重试管"服务器答复不满意"。
 *
 * 因此：只要用户在负载均衡两列里填了条件（= 明确表达了"要重试"），至少给 1 次重试；
 * 想要更多就调大「网络错误重试次数」（界面提示里写明）。
 */
export const BALANCE_MIN_RETRIES = 1

/** 负载均衡重试的实际上限：至少 BALANCE_MIN_RETRIES，最多跟随用户设置 */
export function balanceRetryLimit(retryCount: number): number {
    const n = Number.isFinite(retryCount) ? Math.floor(retryCount) : 0
    return Math.max(n, BALANCE_MIN_RETRIES)
}

export const MAX_TEXT_PAYLOADS = 1000000
/** 生成型载荷源上限（见上） */
export const MAX_GENERATED_PAYLOADS = 1000000
/** 兼容旧引用：默认上限（文本派生型的口径） */
export const MAX_SOURCE_PAYLOADS = MAX_TEXT_PAYLOADS

/** 自动重定向最大跳数（勾选"自动重定向到新页面"后生效） */
export const MAX_REDIRECTS = 10

/** 随机型载荷的固定种子随机源：用可注入的 rng，测试里可确定化 */
export type Rng = () => number

/** 顺序生成器的编号 */
let seq = 0
export function nextId(prefix: string): string {
    seq += 1
    return `${prefix}${Date.now().toString(36).slice(-4)}${seq.toString(36)}`
}

export function defaultSettings(): BruteSettings {
    /**
     * 返回匹配字符默认关键字（3.503 用户需求）：error / access / syntax / Login / Not Found。
     * 加载旧配置时若 keywords 缺失或为空串会回填本默认（见 BruteForceModule.loadConfig）。
     * 3.519 起逐行选项进 items（keywordItems 是唯一事实来源，keywords 为派生文本）：
     * 与旧默认一致 —— 文本匹配 + 排除协议头 + 区分大小写（Login / Not Found 有大小写意义）。
     * 2026-10-31（用户需求）：首行固定「状态码 200」且**默认启用成功认定**（markSuccess=true）——
     * 保证压测开箱即有成功判定（压测前校验"至少一行成功认定"默认可过）。
     */
    const defaultItems: BruteKeywordItem[] = [
        { text: '200', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false, markSuccess: true, target: 'status' },
        ...['error', 'access', 'syntax', 'Login', 'Not Found'].map((t) => ({
            text: t,
            enabled: true,
            useRegex: false,
            excludeHeaders: true,
            caseInsensitive: false,
            markSuccess: false,
            target: '' as KeywordTarget,
        })),
    ]
    return {
        selectedNode: '',
        keywords: defaultItems.map((it) => it.text).join('\n'),
        keywordItems: defaultItems,
        keywordUseRegex: false,
        keywordExcludeHeaders: true,
        keywordCaseInsensitive: false,
        keywordTarget: '',
        keywordMarkSuccess: false,
        /**
         * 关键字匹配范围默认勾选**步骤 1**（3.522 用户需求）；
         * 空数组 = 仅判定步响应（3.518 兼容语义，用户把勾全部去掉时仍可用）。
         */
        matchSteps: [0],
        multiNodeAuto: false,
        maxNodes: 4,
        threads: 10,
        retryCount: 0,
        followRedirect: false,
        retryPauseMs: 1000,
        delayMs: 0,
        urlEncodePayload: false,
        retryStatusCodes: '',
        retryBodyKeywords: '',
        maxRows: 2000000,
        sharedDelimiter: ':',
        splitSourceId: '',
        autoContentLen: true,
    }
}

export function defaultProcessor(kind: PayloadProcessKind): PayloadProcessor {
    return {
        id: nextId('pr'),
        kind,
        arg1: '',
        arg2: '',
        useRegex: false,
        caseInsensitive: false,
    }
}

export function defaultSource(kind: PayloadKind, id: string): PayloadSource {
    return {
        id,
        kind,
        filePath: '',
        fileText: '',
        listText: '',
        randLen: 6,
        randCount: 100,
        letterCase: 'mixed',
        seqStart: 1,
        seqEnd: 100,
        seqStep: 1,
        seqPad: 0,
        charset: '0123456789abcdefghijklmnopqrstuvwxyz',
        bruteMinLen: 1,
        bruteMaxLen: 3,
        dateStart: '',
        dateEnd: '',
        dateFormat: 'yyyy-MM-dd',
        dateStepDays: 1,
        nullCount: 100,
        dnslogDomain: '',
        repeatText: '',
        repeatCount: 2,
        tsStart: '',
        tsStepSec: 60,
        tsCount: 10,
        tsFormat: 'str',
        cidrText: '',
        process: [],
    }
}

/** 所有载荷类型（顺序即界面下拉顺序：常用文本/枚举类在前，随机系整体放最后） */
export const PAYLOAD_KINDS: PayloadKind[] = [
    'list', 'file', 'sequence', 'charsetBrute', 'dateRange', 'caseVariants', 'charSub', 'nullPayload',
    'dnslog', 'repeatStr', 'timestamp', 'cidr',
    'randomDigits', 'randomLetters', 'randomAlnum', 'randomHex', 'randomUuid',
]

/** 所有 payload 处理类型（顺序即界面下拉顺序） */
export const PROCESS_KINDS: PayloadProcessKind[] = [
    'prefix', 'suffix', 'replace', 'upper', 'lower',
    'encodeBase64', 'encodeUrl', 'encodeUrlAll', 'encodeHtml', 'encodeHex',
    'hashMd2', 'hashMd4', 'hashMd5', 'hashSha1', 'hashSha256', 'hashSha384', 'hashSha512',
    'js',
]

// ───────────────────── 函数式 token（3.531） ─────────────────────
//
// 报文里可以写 `§base.fn(args)§` 形式的**内联参数函数式 token**（如 `§S1.v1.int(2,100,1,0)§`
// = 数字序列 开始2 结束100 步长1 补零0）。base 是变量键（S1.名字，3.518 口径），fn 决定载荷
// 类型，args 是参数串；每个函数式变量自动配一个**专属载荷源**（fromToken = base）：
//   · 报文里改 args → 写回专属源（syncInlineSources，主模块）；
//   · ②Payload 设置里改参数 → 重写报文 token（rewriteInlineTokens）；
//   · 渲染按 base 取值 → 专属源（generateFromSource + process 处理链全兼容）。
// 参数分隔符：数字/枚举类 fn 用 `,`；含自由文本的（list/case/sub/brute）用 `|`（file 单参数）。

/** 函数名 → 载荷类型 */
export const FN_KINDS: Record<string, PayloadKind> = {
    int: 'sequence',          // int(开始,结束,步长,补零位数)
    list: 'list',             // list(行1|行2|…)
    file: 'file',             // file(文件路径)
    brute: 'charsetBrute',    // brute(字符集|最小长|最大长)
    date: 'dateRange',        // date(起,止,格式,步进天数)
    case: 'caseVariants',     // case(词1|词2|…)
    sub: 'charSub',           // sub(词1|词2|…)
    null: 'nullPayload',      // null(重复次数)
    dnslog: 'dnslog',         // dnslog(域名模板,数量)—— 模板含 `*` 单字符通配（域名不含逗号，逗号安全）
    repeat: 'repeatStr',      // repeat(文本,次数)—— 文本重复 N 次拼接成一条载荷
    ts: 'timestamp',          // ts(起始,步长秒,数量)—— 起始含空格/冒号但不含逗号
    cidr: 'cidr',             // cidr(192.168.0.0/16)—— 单参数含 /
    digits: 'randomDigits',   // digits(长度,数量)
    letters: 'randomLetters', // letters(长度,数量,lower|upper|mixed)
    alnum: 'randomAlnum',     // alnum(长度,数量)
    hex: 'randomHex',         // hex(长度,数量)
    uuid: 'randomUuid',       // uuid()
}

/** 载荷类型 → 函数名（②里改参数时重写 token 用） */
export const KIND_FNS: Record<PayloadKind, string> = Object.fromEntries(
    Object.entries(FN_KINDS).map(([fn, kind]) => [kind, fn]),
) as Record<PayloadKind, string>

// ───────────────────── 多层处理管道段（3.532） ─────────────────────
//
// 函数式 token 的处理链内联为 `>>` 串联的**管道段**（与载荷源 fn 语法刻意区分）：
//   §S1.app.letters(4,100,mixed)>>pre(admin_)>>md5()§   = 随机字母 → 加前缀 → MD5
// 每段独立、顺序 = 处理链序 —— 多层处理无需嵌套括号，且与 ②Payload 设置里 process[]
// 数组一一对应（双向同步）。参数一律 `,` 分隔（rep 两参；自由文本参数避免 `,`）。
// 不内联的规则（processorToPipe 返回 null）：`js`（代码无法安全内联）与 useRegex/
// caseInsensitive 的 replace —— 它们只在 ②里配置，执行时保持在链尾。

/** 处理类型 → 管道记号（无括号段允许省略空括号） */
const PIPE_SIGNS: Partial<Record<PayloadProcessKind, string>> = {
    prefix: 'pre', suffix: 'suf', replace: 'rep',
    upper: 'up', lower: 'low',
    encodeBase64: 'b64', encodeUrl: 'url', encodeUrlAll: 'urlall', encodeHtml: 'htmlenc', encodeHex: 'hexenc',
    hashMd2: 'md2', hashMd4: 'md4', hashMd5: 'md5',
    hashSha1: 'sha1', hashSha256: 'sha256', hashSha384: 'sha384', hashSha512: 'sha512',
}

const PIPE_TO_KIND: Record<string, PayloadProcessKind> = Object.fromEntries(
    Object.entries(PIPE_SIGNS).map(([k, sign]) => [sign, k as PayloadProcessKind]),
) as Record<string, PayloadProcessKind>

/** 一条处理规则 → 管道段（不内联的规则返回 null：js / 正则或忽略大小写的替换） */
export function processorToPipe(p: PayloadProcessor): string | null {
    const sign = PIPE_SIGNS[p.kind]
    if (!sign) return null
    if (p.kind === 'replace' && (p.useRegex || p.caseInsensitive)) return null
    if (p.kind === 'replace') return `rep(${p.arg1},${p.arg2})`
    if (p.kind === 'prefix' || p.kind === 'suffix') return `${sign}(${p.arg1})`
    return `${sign}()`
}

/** 管道段 → 处理规则（解析失败返回 null：未知记号/非法段在同步时被忽略） */
export function pipeToProcessor(seg: string): PayloadProcessor | null {
    const s = String(seg || '').trim()
    const m = /^([a-zA-Z0-9]+)\((.*)\)$/.exec(s)   // 记号含数字（md5/sha256/b64…），不能只允许字母
    if (!m) return null
    const kind = PIPE_TO_KIND[m[1]]
    if (!kind) return null
    const id = nextId('pr')
    if (kind === 'replace') {
        const c1 = m[2].indexOf(',')
        if (c1 < 0) return { id, kind, arg1: m[2], arg2: '', useRegex: false, caseInsensitive: false }
        return { id, kind, arg1: m[2].slice(0, c1), arg2: m[2].slice(c1 + 1), useRegex: false, caseInsensitive: false }
    }
    if (kind === 'prefix' || kind === 'suffix') {
        return { id, kind, arg1: m[2], arg2: '', useRegex: false, caseInsensitive: false }
    }
    return { id, kind, arg1: '', arg2: '', useRegex: false, caseInsensitive: false }
}

/** 数字参数解析：非法/缺省回退默认值 */
function numArg(v: string | undefined, dflt: number): number {
    const n = Number(String(v ?? '').trim())
    return Number.isFinite(n) ? Math.trunc(n) : dflt
}

/** 多行文本（list/case/sub 的 listText）→ `|` 分隔参数（滤空行，与 splitLines 口径一致） */
function linesToArgs(text: string): string {
    return String(text || '').split(/\r?\n/).map((x) => x.trim()).filter((x) => x !== '').join('|')
}

/**
 * 函数式 token 的参数串 → 载荷源（默认参数打底，解析出的字段覆盖）。
 * fn 不在 FN_KINDS 内返回 null；个别字段非法时回退默认值（容忍手输）。
 */
export function fnArgsToSource(fn: string, args: string, id: string): PayloadSource | null {
    const kind = FN_KINDS[fn]
    if (!kind) return null
    const s = defaultSource(kind, id)
    const textish = fn === 'list' || fn === 'case' || fn === 'sub' || fn === 'brute'
    const parts = args.split(textish ? '|' : ',').map((x) => x.trim())
    switch (kind) {
        case 'sequence':
            s.seqStart = numArg(parts[0], 1)
            s.seqEnd = numArg(parts[1], 100)
            s.seqStep = numArg(parts[2], 1) || 1
            s.seqPad = Math.max(0, numArg(parts[3], 0))
            break
        case 'list':
            s.listText = parts.filter((x) => x !== '').join('\n')
            break
        case 'file':
            s.filePath = args.trim()
            break
        case 'charsetBrute':
            s.charset = parts[0] || s.charset
            s.bruteMinLen = Math.max(1, numArg(parts[1], 1))
            s.bruteMaxLen = Math.max(1, numArg(parts[2], 3))
            break
        case 'dateRange':
            s.dateStart = parts[0] || ''
            s.dateEnd = parts[1] || ''
            s.dateFormat = parts[2] || 'yyyy-MM-dd'
            s.dateStepDays = numArg(parts[3], 1) || 1
            break
        case 'caseVariants':
        case 'charSub':
            s.listText = parts.filter((x) => x !== '').join('\n')
            break
        case 'nullPayload':
            s.nullCount = Math.max(1, numArg(parts[0], 100))
            break
        case 'dnslog':
            s.dnslogDomain = parts[0] || ''
            s.randCount = Math.max(1, numArg(parts[1], 100))
            break
        case 'repeatStr':
            s.repeatText = args.split(',')[0] ?? ''
            s.repeatCount = Math.max(1, numArg(parts[1], 2))
            break
        case 'timestamp':
            s.tsStart = (parts[0] ?? '').trim().replace('T', ' ')
            s.tsStepSec = Math.max(1, numArg(parts[1], 60))
            s.tsCount = Math.max(1, numArg(parts[2], 10))
            s.tsFormat = (parts[3] ?? '').trim() === 'epoch' || (parts[3] ?? '').trim() === 'epochMs' ? (parts[3] as any) : 'str'
            break
        case 'cidr':
            s.cidrText = args.trim()
            break
        case 'randomDigits':
        case 'randomAlnum':
        case 'randomHex':
            s.randLen = Math.max(1, numArg(parts[0], 6))
            s.randCount = Math.max(1, numArg(parts[1], 100))
            break
        case 'randomLetters':
            s.randLen = Math.max(1, numArg(parts[0], 6))
            s.randCount = Math.max(1, numArg(parts[1], 100))
            s.letterCase = parts[2] === 'upper' ? 'upper' : parts[2] === 'lower' ? 'lower' : 'mixed'
            break
        case 'randomUuid':
            break
    }
    return s
}

/** 载荷源 → 函数式 token 的参数串（与 fnArgsToSource 互逆；未知类型返回 null） */
export function sourceToFnArgs(src: PayloadSource): string | null {
    const fn = KIND_FNS[src.kind]
    if (!fn) return null
    switch (src.kind) {
        case 'sequence':
            return [src.seqStart, src.seqEnd, src.seqStep, src.seqPad].join(',')
        case 'list':
            return linesToArgs(src.listText)
        case 'file':
            return String(src.filePath || '').trim()
        case 'charsetBrute':
            return [src.charset, src.bruteMinLen, src.bruteMaxLen].join('|')
        case 'dateRange':
            return [src.dateStart, src.dateEnd, src.dateFormat, src.dateStepDays].join(',')
        case 'caseVariants':
        case 'charSub':
            return linesToArgs(src.listText)
        case 'nullPayload':
            return String(src.nullCount)
        case 'dnslog':
            return [src.dnslogDomain, src.randCount].join(',')
        case 'repeatStr':
            return [src.repeatText, src.repeatCount].join(',')
        case 'timestamp':
            return [src.tsStart.replace('T', ' '), src.tsStepSec, src.tsCount, src.tsFormat].join(',')
        case 'cidr':
            return String(src.cidrText || '').trim()
        case 'randomDigits':
        case 'randomAlnum':
        case 'randomHex':
            return [src.randLen, src.randCount].join(',')
        case 'randomLetters':
            return [src.randLen, src.randCount, src.letterCase].join(',')
        case 'randomUuid':
            return ''
    }
    return null
}

/** 日期型载荷可选的格式化模板（避免引入第三方日期库，自己按 token 替换） */
export const DATE_FORMATS: string[] = [
    'yyyy-MM-dd', 'yyyyMMdd', 'yyyy/MM/dd', 'dd-MM-yyyy', 'MM/dd/yyyy',
    'yyyy-MM', 'yyyyMM', 'yyyy', 'yyyy-MM-dd HH:mm:ss',
]

/** 空载荷 / 未绑定载荷源等场景共用的"无 payload"常量 */
export const EMPTY_PAYLOAD = ''

// ───────────────────────── 线协议（GUI ↔ 扫描节点） ─────────────────────────
//
// 二级指令：
//   GUI → 节点：`httpBrute`（开始）/ `httpBrute-stop`（停止）
//   节点 → GUI：`httpBrute-push`（分批结果）/ `httpBrute-done`（结束）/ `httpBrute-err`（启动失败）
// 外层仍是 `MainGui` → 控制器 `relayData` 白名单转发（与 httpReplay 同一条链路）。
//
// **与 Go 侧 TestSecScanClient/confType/conf.go 的 HttpBruteData 等结构体逐字镜像**，
// 改字段必须两端同改（见 CLAUDE.md「协议结构体两端/三端镜像」约定）。

/** 一个变量的载荷（GUI 已跑完 payload 处理链，这里只传最终值） */
export interface HttpBruteVarWire {
    Name: string
    /** lines = 载荷用 \n 连接（省掉 JSON 转义开销，字典动辄几十万条）；json = 载荷含换行时的兜底 */
    Format: 'lines' | 'json'
    Payloads: string
    /**
     * DNSLog 载荷标记（3.534，与 Go HttpBruteVarData.DnslogCheck 镜像）：true = 该变量载荷为
     * DNSLog 域名 —— 节点对每行在响应完成后延时 3s 做 v 前缀 oracle 校验（查询
     * `v{首标签}.{根域}`，应答 10.10.10.2 = 目标解析过该域名），命中行打 DNSLog 标志回传。
     */
    DnslogCheck?: boolean
}

// ───────────────────── 步骤链（3.506；与 Go conf.go 的 HttpBrute*Data 逐字镜像） ─────────────────────

/** 链式提取器：从本步响应取一个值，后续步骤以 §$步号.名字§ 引用 */
export interface HttpBruteExtractorWire {
    Name: string
    /** body / headers / status（status = 完整状态行） */
    From: string
    /** 正则（RE2 兼容子集；空 = 整个来源文本） */
    Regex: string
    /** 捕获组下标（1 起；0 = 整个匹配） */
    Group: number
}

/** 链式步骤（Steps 非空 = 链式；空 = 旧单包 RequestTemplate，完全兼容） */
export interface HttpBruteStepWire {
    Template: string
    /** true = 整轮只执行一次（如先登录拿 token），提取值全组合共享 */
    Once: boolean
    Extractors?: HttpBruteExtractorWire[]
    /** 本步响应匹配不到该正则 → 中止该组合（不再发后续步骤） */
    StopIfNot?: string
    /** 该步响应用作关键字判定与结果展示（缺省 = 最后一步） */
    Judge: boolean
    /**
     * 本步骤是否 HTTPS（3.523，与 Go 侧 HttpBruteStepData.IsHttps 逐字镜像）：
     * 每个步骤请求的域名可能不同，http/https 按步独立。缺省 = 回退顶层 IsHttps（旧 GUI 兼容）。
     */
    IsHttps?: boolean
    /**
     * 二进制步骤（2026-10-09，与 Go 侧 HttpBruteStepData.TemplateBinary 逐字镜像）。
     *
     * true = 本步模板是**原始字节**，走 `TemplateBase64` 承载：
     * 报文经 JSON 传输会被按 UTF-8 重新编码（0x80-0xFF 全变），只有 base64 无损。
     * 节点侧 `templateTextFor()` 优先取 base64 解码结果，且**不做 toCRLF**
     * —— 整包归一化会把请求体里的 0x0A/0x0D 改写，上传的文件就废了。
     * `Template` 此时只作为旧节点兜底/日志可读性保留（新节点忽略）。
     */
    TemplateBinary?: boolean
    /** 二进制模板的原始字节（base64）。TemplateBinary=true 时生效 */
    TemplateBase64?: string
    /**
     * 本步「真实连接地址」覆写（2026-12-03，host[:port]，与 Go 侧 HttpBruteStepData.TargetHost 逐字镜像）。
     * 非空 = TCP 连这个地址，报文 Host 头原样发出（Host 头篡改类漏洞验证）；
     * 空 = 节点按模板 Host 头/绝对 URL 解析（旧行为）。旧节点忽略此字段。
     */
    TargetHost?: string
}

/** 链式结果里每一步的摘要 + 本步实际报文（3.515 起节点每步都带，供结果页签逐步翻看） */
export interface HttpBruteStepStatWire {
    Status: number
    Length: number
    TimeMs: number
    Err?: string
    /** 本步是判定步（缺省最后一步） */
    Judge?: boolean
    /** 本步实际发送的请求（按 MaxPacketChars 截断） */
    Req?: string
    /** 本步收到的响应（同上；判定步另有 Full/Patch 通道，两处等价） */
    Resp?: string
    /** 本步提取变量（键 = $步号.名字） */
    Extracts?: Record<string, string>
}

/** 链式试跑请求（GUI → 节点 httpBrute-dryrun）：样例值串行跑一遍步骤链 */
export interface HttpBruteDryRunWire {
    ID: string
    IsHttps: boolean
    Steps: HttpBruteStepWire[]
    /** 载荷变量 → 样例值 */
    Samples: Record<string, string>
    FollowRedirect: boolean
    UrlEncodePayload: boolean
    TimeoutSec: number
    BodyCharset: string
    /** 试跑代理（2026-10-20，与正式爆破同一来源：设置 > 基础设置 > 全局出口代理，2026-11-01 前叫安全测试代理地址） */
    ProxyUrl?: string
    /** 自动计算 Content-Length（2026-12-29，与正式爆破同口径；与 Go 侧 HttpBruteDryRunData.AutoContentLength 逐字镜像） */
    AutoContentLength?: boolean
}

/** 试跑单步记录（节点 → GUI） */
export interface HttpBruteDryRunStepWire {
    /** 步骤下标（Steps 数组下标，0 起） */
    Index: number
    Once: boolean
    Request: string
    Response: string
    Status: number
    Extracts?: Record<string, string>
    /** StopIfNot 未命中而中止 */
    Stopped?: boolean
    Err?: string
}

/** 试跑整体回包（节点 → GUI httpBrute-dryrun-result） */
export interface HttpBruteDryRunResultWire {
    ID: string
    Steps?: HttpBruteDryRunStepWire[]
    Error?: string
}

/** 一个关键字的逐行匹配选项（3.519；与 Go 侧 conf.go 的 HttpBruteKeywordData 逐字镜像，改字段必须两端同改） */
export interface HttpBruteKeywordWire {
    Text: string
    /** 是否启用：false = 不参与匹配但占下标 */
    Enabled: boolean
    /** true = 正则；false = 文本 */
    UseRegex: boolean
    /** 只在响应体里找 */
    ExcludeHeaders: boolean
    /** 不区分大小写 */
    CaseInsensitive: boolean
    /**
     * 匹配域（2026-10-30，与 Go 侧 HttpBruteKeywordData.Target 逐字镜像）：
     * '' = 响应体（旧口径，ExcludeHeaders 继续生效）；'status' = 仅状态行；'headers' = 协议头区（含状态行）；
     * 'full' = 完整包（状态行+协议头+响应体整体匹配，2026-10-31，与 Go 侧 HttpBruteKeywordData.Target 逐字镜像）。
     * 缺省 = 旧节点按响应体/整包匹配（新 GUI 配旧节点兼容）。
     */
    Target?: string
}

/** 开始爆破（GUI → 节点） */
export interface HttpBruteWire {
    /** 本次爆破的标识（GUI 生成；回包按它匹配，停止指令也用它） */
    ID: string
    /** 原始报文模板（含 §变量§ 占位符，CRLF） */
    RequestTemplate: string
    /** 报文里没写协议时按它判断 http/https */
    IsHttps: boolean
    /** 变量与载荷（顺序即攻击组合的展开顺序） */
    Vars: HttpBruteVarWire[]
    /** clusterBomb（笛卡尔积）/ pitchfork（齐步） */
    AttackMode: string
    Threads: number
    RetryCount: number
    RetryPauseMs: number
    DelayMs: number
    FollowRedirect: boolean
    UrlEncodePayload: boolean
    /** 命中这些状态码 → 重新请求（`|` 分隔，支持 4xx） */
    RetryStatusCodes: string
    /** 响应 body 含这些字符 → 重新请求（`|` 分隔） */
    RetryBodyKeywords: string
    /** 返回字符关键字列表（每行一个） */
    Keywords: string
    KeywordUseRegex: boolean
    KeywordExcludeHeaders: boolean
    /** 关键字匹配忽略大小写（与 Go 侧 HttpBruteData.KeywordCaseInsensitive 逐字镜像，3.503） */
    KeywordCaseInsensitive: boolean
    /**
     * 每个关键字一行独立选项（3.519，与 Go 侧 HttpBruteData.KeywordItems 逐字镜像）：
     * 与 Keywords 的有效行（滤空行 / `#` 注释行，splitKeywordLines 口径）一一同序对齐；
     * Enabled=false 的行仍占下标但不参与匹配。缺省/空 = 旧全局三布尔（新 GUI 配旧节点、旧 GUI 配新节点都兼容）。
     */
    KeywordItems?: HttpBruteKeywordWire[]
    /** 关键字匹配范围（3.518）：参与匹配的步骤下标逗号串（"0,2"；空 = 仅判定步，兼容旧行为） */
    MatchSteps?: string
    /** 单次请求超时（秒） */
    TimeoutSec: number
    /** 结果里单条报文的保留上限（字符；超出截断） */
    MaxPacketChars: number
    /** 结果条数上限（节点侧同样兜底，避免 GUI 侧被灌爆） */
    MaxResults: number
    /** 报文编码（空 = 原样/UTF-8）：中文站点填写 GBK/GB18030/Big5 等；节点侧编解码请求/响应体 */
    BodyCharset: string
    /**
     * 单包（非链式）二进制模板（2026-10-09，与 Go 侧 HttpBruteData.TemplateBinary 逐字镜像）。
     * 语义与 `HttpBruteStepWire.TemplateBinary/TemplateBase64` 相同，只是作用于顶层
     * `RequestTemplate` —— 未启用步骤链时（Steps 为空）走这一对字段。
     */
    TemplateBinary?: boolean
    /** 单包二进制模板的原始字节（base64）。TemplateBinary=true 时生效 */
    RequestTemplateBase64?: string
    /**
     * 本次爆破所有请求使用的代理（2026-10-20，与 Go 侧 HttpBruteData.ProxyUrl 逐字镜像）。
     * 取自「设置 > 基础设置 > 全局出口代理」（2026-11-01 前叫安全测试代理地址），控制器转发时会按保存值权威覆写；空 = 直连。节点侧对该字段透传给 HTTP 客户端。
     */
    ProxyUrl?: string
    /**
     * 单包（非链式）「真实连接地址」覆写（2026-12-03，host[:port]，与 Go 侧 HttpBruteData.TargetHost 逐字镜像）。
     * 取主请求步骤的 targetHost；链式模式不用此字段（各步骤走 Steps[i].TargetHost）。
     */
    TargetHost?: string
    /** 链式步骤（3.506；非空 = 按步骤链执行。RequestTemplate 此时 = 第一个非 once 步骤模板，兼容旧节点） */
    Steps?: HttpBruteStepWire[]
    /**
     * 自动计算 Content-Length（2026-12-29，与 Go 侧 HttpBruteData.AutoContentLength 逐字镜像）：
     * 开始测试时按最终报文（载荷替换后）的实际 body 长度重算 Content-Length。
     * 旧节点忽略该字段（行为同关闭）；缺省 = 关。
     */
    AutoContentLength?: boolean
}

/** 一条结果（节点 → GUI） */
export interface HttpBruteItemWire {
    /** 组合序号（0 起） */
    Idx: number
    /** 各变量载荷下标（值是 GUI 已有的数组，不用回传字符串） */
    Vals: number[]
    Status: number
    Length: number
    TimeMs: number
    Retries: number
    /** 见 ROW_FLAG_*（bruteStore.ts） */
    Flags: number
    /** 命中的关键字下标 */
    Hits: number[]
    Err?: string
    /** 链式结果每步摘要（与请求里的 Steps 同长度同序；单包模式无此字段） */
    Steps?: HttpBruteStepStatWire[]
    /** -1 = Full 是整包；>=0 = Patch 是相对该基线的补丁 */
    BaseID: number
    Full?: string
    Patch?: string
}

/** 分批推送 / 结束（节点 → GUI） */
export interface HttpBrutePushWire {
    ID: string
    Items?: HttpBruteItemWire[]
    Total: number
    Done: number
    Success: number
    Failed: number
    Retried: number
    Hits: number
    Finished: boolean
    /** 当前是否暂停（节点侧每次攒批都会带上，GUI 据此校正按钮态） */
    Paused?: boolean
    /** 节点侧的错误/停止原因（语言包已译好） */
    Error?: string
}
