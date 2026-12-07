/**
 * stress/stressTypes.ts —— 压力测试模块的数据模型与默认值（2026-10-30 新增）
 *
 * 定位：本目录（`utils/stress/`）是「压力测试」的纯逻辑层，不依赖 Vue/Electron，
 * 可直接被 `node --experimental-strip-types` 单测。
 *
 * ⚠ 与 TestSecController/config/StressType.go、TestSecScanClient/confType/StressType.go
 *   逐字镜像：字段名/JSON 键/含义必须一致，新增字段三端同时落地。
 */

// ───────────────────────── 常量 ─────────────────────────

/** 压测任务状态 */
export const StressTaskPending = 0
export const StressTaskRunning = 1
export const StressTaskPaused = 2
export const StressTaskDone = 3
export const StressTaskFailed = 4
export const StressTaskStopped = 5
export const StressTaskPartial = 6

/** 施压模式 */
export type StressLoadMode = 'vu' | 'rps' | 'total'

/** 节点选择模式 */
export type StressNodeMode = 'auto' | 'manual'

/** 分片模式 */
export type StressShardMode = 'auto' | 'target'

/** 采样阶段 */
export type StressPhase = 'ramp' | 'work' | 'rest' | 'paused' | 'stopping'

/** 延迟直方图桶上界（毫秒）；最后再加「大于 60000ms」溢出桶。三端一致。 */
export const STRESS_LATENCY_BOUNDS_MS = [
  1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 30000, 60000,
] as const

/** 直方图桶数量（含溢出桶） */
export const STRESS_LATENCY_BUCKET_COUNT = 16

// ───────────────────────── 配置 ─────────────────────────

export interface StressStage {
  DurationSec: number
  VUs: number
  TargetRPS: number
}

/**
 * 一条成功断言规则（2026-10-31，与 Go 侧 StressSuccessRule 逐字镜像，改字段必须三端同改）：
 * 由 ③返回包处理 > 返回匹配字符里勾了「成功认定标记符」的启用行生成，节点按 OR 语义判定
 * （任一规则命中 = 该请求成功）。空数组 = 无规则，节点回落旧字段（SuccessStatusCodes +
 * SuccessKeyword 的 AND 语义，旧 GUI 兼容）。
 */
export interface StressSuccessRule {
  /** 断言文本：Target='status' 时是状态码规格（"200" / "200-399" / "200,201,204"），否则是关键字/正则 */
  Text: string
  /** true = 正则匹配（status 域忽略此字段） */
  UseRegex?: boolean
  /** 不区分大小写（仅文本匹配生效；正则走 (?i) 前缀） */
  CaseInsensitive?: boolean
  /** 匹配位置：''=响应包（响应体）；'status'=状态行；'headers'=协议头区；'full'=完整包 */
  Target?: string
}

/**
 * 一个压测载荷变量（2026-10-31 用户需求，与 Go 侧 StressVar 逐字镜像，改字段必须三端同改）：
 * 服务器有缓存时必须替换请求参数 —— 模板里的 §Name§ 按请求序号渲染 Payloads
 * （多节点按分片错开，整体均匀覆盖载荷集）。
 */
export interface StressVar {
  /** 模板里 §Name§ 的内文（与报文字面一致） */
  Name: string
  /** 载荷值集（已按载荷源上限截断；节点按序号渲染） */
  Payloads: string[]
}

/** 载荷分配模式（2026-10-31 用户需求，三端镜像）：总发包数与载荷集不一致时如何取值 */
export type StressPayloadMode = 'cycle' | 'even'

/**
 * 压测单请求结果行（2026-10-31 用户需求，与 Go 侧 StressResultRow 逐字镜像，改字段必须三端同改）：
 * 节点随指标帧批量回传，控制器只转发不落库；GUI 灌进爆破列表结果表（会话态）。
 */
export interface StressResultRow {
  /** 全局请求序号（1 起；多分片按 (本分片seq-1)*分片总数+分片号 错开） */
  Seq: number
  /** 各载荷变量取值下标（与 Conf.Vars 同序；GUI 按下标从载荷集渲染） */
  Vals?: number[]
  /** HTTP 状态码；0 = 网络层错误 */
  Status: number
  /** 响应字节数 */
  Length: number
  /** 单请求耗时（毫秒） */
  TimeMs: number
  /** 成功断言结果（SuccessRules OR 语义） */
  Success: boolean
  /** 命中的成功规则下标（SuccessRules 数组下标） */
  RuleHits?: number[]
  /** 网络错误分类（timeout/dns/...；断言失败留空） */
  ErrKind?: string
  /** 响应体截断文本（仅小总量任务采集） */
  Snippet?: string
  /** 响应基线引用（2026-11-02，与爆破结果同款）：>=0 引用节点基线表（Snippet 空=与基线
   *  一致，非空=本行携带该基线全文）；-1=无响应文本。旧节点缺省该字段（走旧语义）。 */
  BaseID?: number
}

/** 控制器转发给 GUI 的压测逐请求结果批（2026-10-31 旧实时通道；2026-11-02 起改为
 *  控制器内存池 + 分页拉取 StressRowsPageData，本类型保留给旧控制器兼容） */
export interface StressTaskRowsPush {
  TaskIde: string
  NodeUUID: string
  Rows: StressResultRow[]
  RowsTruncated?: boolean
}

/** 行分页请求（2026-11-02，百万级全量明细；与控制器 config.StressType.go 镜像） */
export interface StressRowsPageReq {
  TaskIde: string
  Offset: number
  Limit: number
}

/** 行分页回包：Total=当前已收行数（运行中会增长），Done=任务结束且行已收齐 */
export interface StressRowsPageData {
  TaskIde: string
  Offset: number
  Rows: StressResultRow[]
  Total: number
  Done: boolean
  Truncated: boolean
  Err?: string
}

export interface StressConf {
  /**
   * ②负载模型「启用压力测试」总开关（2026-10-31 用户需求，默认 false）：
   * false 时 GUI 侧在 startStressFlow 里把面板配置的施压参数回落为默认值再下发（面板参数"不生效"）；
   * 控制器/节点只透传记录、不据此分支。三端镜像字段，见下方 ⚠ 说明。
   */
  Enabled: boolean
  Targets: string[]
  Method: string
  Headers: string
  Body: string
  BodyBase64: boolean

  LoadMode: StressLoadMode
  VUs: number
  TargetRPS: number
  TotalRequests: number
  /** 第一轮请求数（2026-11-02）：cycle 持续施压模式 = 载荷组合总数——节点只采集第一轮明细
   *  （列表仅显示第一轮），后续轮次照常施压/计数；0 = 不限制（均分/时长模式）。 */
  RoundSize: number
  DurationSec: number
  RampUpSec: number
  IntervalMode: boolean
  WorkSec: number
  RestSec: number
  Cycles: number
  Stages: StressStage[]

  TimeoutMs: number
  FollowRedirect: boolean
  IgnoreTLS: boolean
  Proxy: string

  SuccessStatusCodes: string
  SuccessKeyword: string
  /**
   * 成功断言规则（2026-10-31，三端镜像）：③返回包处理勾「成功认定标记符」的启用行按行生成；
   * 非空时节点按规则 OR 判定并忽略上面两个旧字段，空 = 旧字段 AND 语义（旧节点兼容）。
   */
  SuccessRules?: StressSuccessRule[]
  /** 载荷变量（2026-10-31，三端镜像）：模板 §Name§ 按请求序号渲染 Payloads。 */
  Vars?: StressVar[]
  /** 载荷分配模式（2026-10-31，三端镜像）：cycle=循环（默认）/ even=均分。 */
  PayloadMode?: StressPayloadMode
  MaxErrorRate: number

  NodeMode: StressNodeMode
  NodeUUIDs: string[]
  NodeWeights: Record<string, number>
  MaxNodes: number
  ShardMode: StressShardMode

  SampleIntervalMs: number
  GoalTolerancePct: number
  /**
   * 探测带宽（2026-11-01 用户需求，三端镜像字段）：起压前控制器对选中节点**串行**探测
   * 节点↔控制器链路容量（各 3s 下行/上行大流），结果进报告节点明细。每节点约 6s+，
   * 多节点排队；勾选后 GUI 启动等待时间按节点数放宽。
   */
  ProbeBandwidth?: boolean
}

/** 默认压测配置（GUI 表单初值；Enabled 默认关——面板参数需手动启用才生效，2026-10-31） */
export function defaultStressConf(): StressConf {
  return {
    Enabled: false,
    Targets: [],
    Method: 'GET',
    Headers: '',
    Body: '',
    BodyBase64: false,

    // 2026-10-31 面板重做：施压模式下拉已删 —— LoadMode 由 startStressFlow 按总发包数内部推导
    // （>0='total' 走配额驱动，=0='vu' 走时长驱动），面板只见「总发包数/并发数/速率上限」三个旋钮。
    LoadMode: 'vu',
    VUs: 100,
    TargetRPS: 0,
    // 总发包数：0 = 未设定（有载荷变量时由面板自动同步载荷组合总数；无变量 = 按时长施压）
    TotalRequests: 0,
    RoundSize: 0,
    // 最长时长（2026-11-02 用户要求默认 2 分钟）：cycle 持续施压模式的硬截止，
    // 也兜底均分/配额任务的运行上限，避免用户忘记停止把目标服务长期打挂。
    DurationSec: 120,
    RampUpSec: 0,
    IntervalMode: false,
    WorkSec: 30,
    RestSec: 10,
    Cycles: 0,
    Stages: [],

    TimeoutMs: 10000,
    FollowRedirect: false,
    IgnoreTLS: true,
    Proxy: '',

    SuccessStatusCodes: '200-399',
    SuccessKeyword: '',
    SuccessRules: [],
    Vars: [],
    // 载荷分配默认「均分」（2026-11-01 用户需求改默认）：等距展开覆盖载荷集；
    // 节点侧未知/空值仍按 cycle 兜底（旧 GUI 兼容），只改 GUI 新任务的初值
    PayloadMode: 'even',
    MaxErrorRate: 0,

    NodeMode: 'auto',
    NodeUUIDs: [],
    NodeWeights: {},
    MaxNodes: 4,
    ShardMode: 'auto',

    SampleIntervalMs: 1000,
    GoalTolerancePct: 2,
    ProbeBandwidth: false,
  }
}

export interface StressTaskStartReq {
  TaskName: string
  Conf: StressConf
}

export interface StressNodePlan {
  TaskIde: string
  NodeUUID: string
  ShardIndex: number
  ShardTotal: number
  Targets: string[]
  VUs: number
  TargetRPS: number
  RequestQuota: number
  StartAtMs: number
  ControllerNowMs: number
  Seed: number
  PlanVersion: number
  Conf: StressConf
}

export interface StressTaskStartOK {
  TaskIde: string
  StartAtMs: number
  TotalVUs: number
  TotalRPS: number
  NodeCount: number
  Plans: StressNodePlan[]
  Warning?: string
}

export interface StressTaskStartErr {
  Code: string
  Msg: string
}

export interface StressTaskControlReq {
  TaskIde: string
  Paused?: boolean
}

export interface StressTaskListReq {
  Keyword: string
  Status: number
  Page: number
  PageSize: number
}

export interface StressTaskDeleteReq {
  TaskIde: string
  All: boolean
}

// ───────────────────────── 实时推送 ─────────────────────────

export interface StressNodeLive {
  NodeUUID: string
  Status: number
  ShardIndex: number
  ShardTotal: number
  VUs: number
  TargetRPS: number
  ActiveVUs: number
  RPS: number
  QPS: number
  TPS: number
  TotalSent: number
  TotalSuccess: number
  TotalFailed: number
  ErrorRate: number
  P95Ms: number
  BytesIn: number
  BytesOut: number
  Err?: string
  Finished: boolean
}

export interface StressTaskPush {
  TaskIde: string
  Status: number
  Sent: number
  Success: number
  Failed: number
  Retried: number
  TotalSent: number
  TotalSuccess: number
  TotalFailed: number
  BytesIn: number
  BytesOut: number
  RPS: number
  QPS: number
  TPS: number
  ErrorRate: number
  ActiveVUs: number
  TargetVUs: number
  AvgMs: number
  P95Ms: number
  ElapsedSec: number
  RemainSec: number
  Phase: string
  Nodes: StressNodeLive[]
  Finished?: boolean
  Stopped?: boolean
  Paused?: boolean
  Err?: string
  GoalMet?: number
}

// ───────────────────────── 任务/报告 ─────────────────────────

export interface StressTaskBrief {
  TaskIde: string
  TaskName: string
  Status: number
  LoadMode: StressLoadMode
  NodeMode: StressNodeMode
  NodeCount: number
  TargetCount: number
  TargetVUs: number
  TargetRPS: number
  TotalRequests: number
  DurationSec: number
  StartAtMs: number
  StartedAt: string
  FinishedAt: string
  CreateTime: string
  GoalMet: number
  ErrMsg: string
}

export interface StressSummary {
  TaskIde: string
  TaskName: string
  Status: number
  GoalMet: number
  TotalRequests: number
  Success: number
  Failed: number
  Retried: number
  ErrorRate: number
  AvgRPS: number
  PeakRPS: number
  AvgQPS: number
  AvgTPS: number
  AvgMs: number
  P50Ms: number
  P90Ms: number
  P95Ms: number
  P99Ms: number
  MaxMs: number
  BytesIn: number
  BytesOut: number
  DurationMs: number
  ActiveDurationMs: number
  StartedAt: string
  FinishedAt: string
  GoalJson?: string
  /** 命中「成功」关键字的行数（仅爆破测试记录 > 0，2026-10-30；压测任务恒为 0 不展示） */
  SuccessMarks?: number
}

export interface StressGoalItem {
  Name: string
  Target: number
  Actual: number
  Unit: string
  Met: boolean
  GapPct: number
}

export interface StressGoalResult {
  Met: boolean
  Items: StressGoalItem[]
}

export interface StressSeriesPoint {
  TsMs: number
  RelSec: number
  Phase: string
  Sent: number
  Success: number
  Failed: number
  RPS: number
  QPS: number
  TPS: number
  ActiveVUs: number
  AvgMs: number
  P95Ms: number
  ErrorRate: number
  /** 吞吐（2026-11-01 报告吞吐曲线）：BytesIn/Out 桶内字节数合计，InMbps/OutMbps 按桶内时长折算 */
  BytesIn: number
  BytesOut: number
  InMbps: number
  OutMbps: number
}

export interface StressReportNode {
  NodeUUID: string
  Status: number
  ShardIndex: number
  ShardTotal: number
  Targets: string[]
  VUs: number
  TargetRPS: number
  RequestQuota: number
  Sent: number
  Success: number
  Failed: number
  Retried: number
  ErrorRate: number
  AvgRPS: number
  PeakRPS: number
  AvgMs: number
  P50Ms: number
  P90Ms: number
  P95Ms: number
  P99Ms: number
  MaxMs: number
  ActiveVUs: number
  BytesIn: number
  BytesOut: number
  ErrMsg: string
  /** 带宽探测（2026-11-01）：起压前节点↔控制器链路容量（Mbps）；BandwidthErr 非空 = 探测失败 */
  BandwidthDownMbps: number
  BandwidthUpMbps: number
  BandwidthErr?: string
}

export interface StressErrorRow {
  NodeUUID: string
  ErrKind: string
  StatusCode: string
  Count: number
  Sample?: string
}

export interface StressConditionInfo {
  Targets: string[]
  Method: string
  Headers: string
  BodyChars: number
  LoadMode: StressLoadMode
  VUs: number
  TargetRPS: number
  TotalRequests: number
  DurationSec: number
  RampUpSec: number
  IntervalMode: boolean
  WorkSec: number
  RestSec: number
  Cycles: number
  Stages?: StressStage[]
  TimeoutMs: number
  SuccessStatusCodes: string
  SuccessKeyword: string
  /** 成功断言规则（2026-10-31）：报告条件区展示；与控制器 StressConditionInfo 逐字镜像 */
  SuccessRules?: StressSuccessRule[]
  MaxErrorRate: number
  ShardMode: StressShardMode
  ProxyUsed: boolean
  SampleIntervalMs: number
  /** 探测带宽（2026-11-01）：起压前是否执行了节点带宽探测 */
  ProbeBandwidth?: boolean
}

export interface StressReportData {
  Task: StressTaskBrief
  Summary: StressSummary
  Goal: StressGoalResult
  Series?: StressSeriesPoint[]
  Nodes: StressReportNode[]
  Errors?: StressErrorRow[]
  StatusCodes: Record<string, number>
  Conditions: StressConditionInfo
  Coverage?: string
  GeneratedAt: string
}

export interface StressReportReq {
  TaskIde: string
  StepMs: number
  IncludeSeries: boolean
  IncludeErrors: boolean
}

export interface StressExportReq {
  TaskIde: string
  Format: 'html' | 'md' | 'docx' | 'pdf' | 'csv'
  Lang: 'cn' | 'en'
}

export interface StressExportResult {
  TaskIde?: string
  Data?: string
  Ext?: string
  PrintToPDF?: boolean
  FileName?: string
  ErrorCode?: string
  Error?: string
}

/** 任务列表行（控制器 StressTaskBrief 复用） */
export interface StressTaskListResult {
  List: StressTaskBrief[]
  Total: number
}

/** 压测历史记录（GUI 侧用于列表展示的轻量结构） */
export interface StressTaskHistoryItem extends StressTaskBrief {
  // 预留：列表接口未来可扩展字段
}
