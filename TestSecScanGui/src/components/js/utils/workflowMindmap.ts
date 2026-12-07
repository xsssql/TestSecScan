/**
 * workflowMindmap.ts —— AI 会话「工程流程图」树（**2026-09-23 完全重构为流程图层级**）
 *
 * ============================================================================
 * 本轮重构的用户诉求（原文要点）
 * ============================================================================
 * "先把工作流日志修改为工程流程图，这个里面是需要显示流程图，而不是显示密密麻麻的文字。
 *  就是我前期已经在关键的地方做了埋点，然后前端根据这些埋点自动构建流程图。比如说 AI 渗透代理
 *  启动后，先让 AI 对哪个代码审计漏洞创建漏洞分析，这个地方就需要自动使用漏洞名生成一个
 *  思维导图的节点；然后 AI 再分析这个漏洞的过程中调用某个工具多少次，生成一个思维导图的节点，
 *  线条连接起来；然后 AI 最后分析结论 —— 这个代码审计的漏洞是否是误报 —— 生成一个节点
 *  （误报、POC 验证成功、上报漏洞）这种；然后 AI 继续分析另外一个代码审计的漏洞来构建 POC，
 *  这个时候又从「代码审计」分出一个分支来。**完全重构这块工作流程图的代码**。"
 *
 * 用户给出的目标形态：
 *
 *   启动XXXX.com
 *     └─ 代码审计
 *          ├─ PHP SQL 注入：mysqli_query（污点可达）(comment.php)
 *          │     └─ 调用工具 audit_findings ×3
 *          │            └─ AI验证误报
 *          └─ PHP SQL 注入：mysqli_query(csrf.php)
 *                ├─ 调用工具 list_audit_files ×2
 *                └─ AI验证POC成功
 *                       └─ 上报漏洞
 *
 * 由此确定的**新层级**（与旧版的差别见下节）：
 *
 *   目标（根，域名）            root      "启动 demo.example.com"
 *   ├── 代码审计                stage
 *   │   ├── 缺陷①               finding   缺陷名（文件）   ← 从「代码审计」分出的分支
 *   │   │   ├── 调用工具 ×N      tool      "调用工具 audit_findings ×3"   ← 平铺的兄弟节点
 *   │   │   ├── 调用工具 ×M      tool      "调用工具 http_request ×1"
 *   │   │   └── AI 验证结论      verdict   "AI验证误报" / "AI验证POC成功" / "上报漏洞"
 *   │   └── 缺陷② …
 *   ├── AI 渗透                 stage
 *   │   ├── 爬虫                tool
 *   │   ├── 存在漏洞的 URL       group
 *   │   └── 上报漏洞            report
 *   └── 结果                    result
 *
 * ============================================================================
 * 与 2026-09-20 版的关键差别（为什么必须重写）
 * ============================================================================
 * 旧版：
 *   · 节点标签是「缺陷名」，工具**聚合成唯一一个** `工具调用` 节点（详情里塞一行
 *     `http_request ×1 · audit_findings ×2`）——用户要的是**每个工具一个节点**、
 *     且"调用次数"直接写在节点上（"调用某个工具多少次，生成一个思维导图的节点"）；
 *   · 工具的"次数"埋在节点详情（`detail`）里，不显眼；
 *   · **没有验证结论节点**：结论只是缺陷节点的一个徽标（`存在漏洞`/`判定为误报`），
 *     流程图上看不到"AI 最后给出的结论"这一步（用户明确要它成为一个节点）；
 *   · 根节点是**会话名（任务名）**，不是"启动 + 域名"。
 * 新版逐条对应修掉，并且**每一条链路末端都是一个结论节点**——这正是"流程图"与
 * "文字清单"的区别：用户要能顺着一根线读完"从目标 → 审计 → 哪个漏洞 → 调了什么工具
 * → 结论是什么"。
 *
 * ============================================================================
 * 数据来源（全部来自既有埋点，**没有新增任何 Go 侧协议**）
 * ============================================================================
 *   - `ms.session`：会话开始（载荷 target/model/title）→ 根节点的域名；
 *   - `ms.audit_scan` / `ms.audit_dedup` / `ms.verify_start` / `ms.verify_done`：阶段气泡；
 *   - `ms.finding_done`（Ref=发现 Id）：**每条缺陷一个分支**，载荷给出
 *     rule/loc/status/verdict/pocN/evidence 等（见 AiAgent `auditFindingDonePayload`）；
 *   - `action`：`Tool` + `Args`（`url`/`id`）+ `Ref`（`f-<数字>` = 归属到某条缺陷）；
 *     `Kind='audit_poc'` = 该缺陷构建了一个 POC（计入工具次数）；
 *   - `report_vuln`：上报漏洞（既是渗透侧结果，也作为缺陷分支链路的末端结论）；
 *   - `error` / `warn`：异常节点。
 *
 *   **不进图**：thought / observation / info（"不需要把 AI 每个回答都弄成文字"）。
 *
 * ============================================================================
 * 设计原则（与旧版一致，重写未放弃）
 * ============================================================================
 * - **纯函数**（无 DOM / 无 Vue），可用 `node --experimental-strip-types` 直接单测；
 * - **容错降级**：载荷 JSON 解析失败、字段缺失都按"没有就少一个节点"处理，
 *   绝不抛错、绝不因为一条脏事件让整棵树空掉；
 * - **不编造**：没有的节点不生成（例如没有 report_vuln 就不出现"上报漏洞"节点，
 *   没有爬虫调用也**显式**写"未调用爬虫"而不是省略——那是用户明确问的问题）。
 */

/**
 * 工具名 → 技能库显示名列表（由调用方用 `utils/aiSkillMap.ts` 的 `buildToolSkillMap` 编译好传入）。
 *
 * 为什么此处**只声明结构、不 import**：本模块要保持**零依赖**才能被
 * `node --experimental-strip-types` 直接单测（Node 的 ESM 解析要求相对导入带扩展名，
 * 而带 `.ts` 扩展名的运行时导入在本工程的其它源码里没有先例）。编译逻辑（启用过滤/去重/trim）
 * 统一在 `aiSkillMap.ts`，这里只做查表与拼接。
 */
import { tt } from './i18nText.ts'
export type ToolSkillMap = Record<string, string[]>

/**
 * 节点类别（决定图标与配色）。
 *
 * 2026-09-23 重构时收敛为"流程图实际会产出的类别"：
 *   · `tool` 从"聚合容器"变成**平铺的调用节点**（每个工具一个）；
 *   · 新增 `verdict`（AI 验证结论 / 上报漏洞 —— 每条缺陷链路的末端）；
 *   · 旧版的 `group`（聚合分组）仅渗透侧 URL 分组仍在用。
 */
export type MindNodeKind =
  | 'root'      // 根：目标（域名）/ 任务（作用域视图）
  | 'session'   // 会话分支（作用域视图下每条会话一个）
  | 'stage'     // 阶段：代码审计 / AI 渗透（缺陷分支从这里分出）
  | 'group'     // 聚合分组（"存在漏洞的 URL"这类容器，非叶子）
  | 'finding'   // 一条审计缺陷（分支节点；标签=缺陷名+文件）
  | 'tool'      // 工具调用（**每个工具一个节点**，标签含调用次数）
  | 'verdict'   // AI 验证结论 / 上报漏洞（链路末端）
  | 'report'    // 上报漏洞（渗透侧汇总节点）
  | 'error'     // 异常/警告
  | 'result'    // 结果（会话终态）

/** 状态（决定颜色：成功绿 / 失败红 / 警告琥珀 / 进行中蓝 / 中性灰） */
export type MindNodeStatus = 'ok' | 'fail' | 'warn' | 'running' | 'info'

export interface MindNode {
  id: string
  label: string
  kind: MindNodeKind
  status: MindNodeStatus
  /** 补充说明（可选，渲染为标题下方的次要行，单行省略） */
  detail?: string
  /** 徽标短文本（如 "3"、"成功"、"×2"），渲染在标题右侧的胶囊里 */
  badge?: string
  /**
   * 关键步骤：自动生成**详情气泡**（悬停或点击节点时展示 `tips`）。
   *
   * 用户诉求："每个步骤都应该是气泡框，点击/鼠标经过显示详情，而且**只要一些关键的步骤**
   * 自动生成气泡"——即并非每个叶子都值得挂详情，只有链路里的关键节点（缺陷、验证结论、
   * 工具调用、汇总、结果…）才自动生成。
   */
  key?: boolean
  /** 详情气泡内容（多行，**不截断**；为空时渲染器回退 label + detail） */
  tips?: string[]
  /**
   * 该节点**是否可折叠**（有真实子节点且值得折）。
   *
   * 不是"有 children 就能折"：像"结果""异常"这类叶子挂不下东西，标了只会让用户白点。
   * 由构建期判定（有子节点即可折），渲染层据此显示 `＋/－` 角标。
   */
  collapsible?: boolean
  /**
   * 折叠后显示的**统计徽标**（用户诉求："折叠后主线只显示一共上报了多少个漏洞"）。
   *
   * 挂在 `代码审计` / `AI 渗透` 阶段节点上，折叠时替代"一长串分支"给出一个数。
   * 形如 `已上报 3 个漏洞`。
   */
  collapseSummary?: string
  children: MindNode[]
}

/** 事件流最小字段集（宽松类型，兼容 IPC 解出的任意结构） */
export interface WorkflowEventLike {
  Type?: string
  Content?: string
  Tool?: string
  Args?: string
  Url?: string
  Kind?: string
  Ref?: string
  VulnHash?: string
  [key: string]: unknown
}

/**
 * 任务/会话最小字段集（宽松类型）。
 * 注：刻意定义为纯 interface 而非 `{…} | null | undefined` 的别名——
 * Node 的 `--experimental-strip-types` 对"对象类型与 null/undefined 的联合别名"解析会报
 * `ERR_INVALID_TYPESCRIPT_SYNTAX`，而本模块要能被该模式直接单测（项目约定）。
 * 调用方自行按可选处理（内部已做空值兜底）。
 */
export interface WorkflowTaskLike {
  SessionTitle?: string
  DisplayName?: string
  VulnName?: string
  TriggerType?: string
  Status?: string
  Conclusion?: string
  RiskConfirmed?: boolean
  TaskIde?: string
  [key: string]: unknown
}

/**
 * 触发类型 → 阶段名（控制器 TriggerType 的展示口径）。
 *
 * ⚠️ 必须在**函数内**取文案（2026-09-19 修复）：原先写成模块级映射表
 * `const TRIGGER_STAGE = { '代码审计': tt('Wfmm.Stage.CodeAudit'), … }`。
 * `src/main.ts` 先 import `App.vue`、后 import `./i18n`，ESM 深度优先求值使本模块在
 * `setTranslator()` 注入前就被求值 → `tt()` 拿到 null 翻译器 → **返回 key 本身并被永久冻结**
 * （导图阶段名会直接显示 `Wfmm.Stage.CodeAudit`）。改为函数后与导入顺序无关，且能随语言切换重译。
 */
function triggerStage(trigger: string): string {
  switch (trigger) {
    case '代码审计构建POC': return tt('Wfmm.Stage.CodeAuditAutoPoc')
    case '代码审计': return tt('Wfmm.Stage.CodeAudit')
    case '自动渗透测试': return tt('Wfmm.Stage.AiAutoPentest')
    case 'AI自动渗透': return tt('Wfmm.Stage.AiAutoPentest')
    case '漏洞验证': return tt('Wfmm.Stage.VulnVerify')
    case '手动渗透': return tt('Wfmm.Stage.AiPentest')
    default: return ''
  }
}

/** 会话状态 → 结果节点文案与状态 */
function statusText(status?: string): { text: string; st: MindNodeStatus } {
  switch (String(status || '').toLowerCase()) {
    case 'done': return { text: tt('Wfmm.Status.Completed'), st: 'ok' }
    case 'failed': return { text: tt('Wfmm.Status.Failed'), st: 'fail' }
    case 'stopped': return { text: tt('Wfmm.Status.Stopped'), st: 'warn' }
    case 'refused': return { text: tt('Wfmm.Status.Rejected'), st: 'warn' }
    case 'running': return { text: tt('Wfmm.Status.Running'), st: 'running' }
    case 'queued': return { text: tt('Wfmm.Status.Queued'), st: 'running' }
    default: return { text: tt('Wfmm.Status.Unknown'), st: 'info' }
  }
}

/** 单行化并截断（事件文本可能很长/多行） */
export function oneLine(s: unknown, max = 120): string {
  const t = String(s ?? '').replace(/\s+/g, ' ').trim()
  if (max > 0 && t.length > max) return t.slice(0, max) + '…'
  return t
}

/** 从 Args JSON 里取字段（解析失败返回空串，不抛错） */
export function argOf(args: unknown, key: string): string {
  const raw = String(args ?? '').trim()
  if (!raw.startsWith('{')) return ''
  try {
    const o = JSON.parse(raw)
    return String(o?.[key] ?? '')
  } catch {
    return ''
  }
}

/**
 * 工具名 → 技能库显示名（未绑定返回空串）。
 *
 * 约定与 `utils/aiSkillMap.ts` 的 `skillLabelOf` **一致**（多绑定时用 `" / "` 连接、全部列出）——
 * 两处各写一遍只是因为本模块要保持零依赖（见 `ToolSkillMap` 类型处的说明），
 * `workflowMindmap.test.ts` 有一条用例断言两者对同一张表结果相同。
 */
function skillLabelOf(tool: string, map?: ToolSkillMap | null): string {
  const key = String(tool || '').trim()
  if (!key || !map) return ''
  const names = map[key]
  return Array.isArray(names) ? names.filter(Boolean).join(' / ') : ''
}

/**
 * 从 URL 取主机名（根节点"启动 XXX"里的域名；取不到返回空串）。
 *
 * 无协议前缀的写法（如 `demo.example.com/a`）也支持：补一个 scheme 再解析。
 * 但**必须再校验一次主机名形状**——`new URL('http://中文文本')` 不会报错，
 * 而是把中文当成域名并转成 punycode（实测返回 `xn--…`），那样根节点就会显示一串乱码。
 */
export function hostOfUrl(url: unknown): string {
  const raw = String(url ?? '').trim()
  if (!raw) return ''
  try {
    const host = new URL(raw).host || ''
    return isHostLike(host) ? host : ''
  } catch {
    try {
      const host = new URL('http://' + raw).host || ''
      return isHostLike(host) ? host : ''
    } catch {
      return ''
    }
  }
}

/** 主机名形状校验：只接受 ASCII 字母数字/点/连字符/冒号（挡掉 punycode 与中文） */
function isHostLike(host: string): boolean {
  const h = String(host || '').trim()
  if (!h || h.length > 255) return false
  if (h.includes('xn--')) return false
  return /^[A-Za-z0-9.\-:]+$/.test(h)
}

/**
 * URL 归一为"同一个被扫描目标"的键：`origin + pathname`（**丢掉 query**）。
 *
 * 为什么丢 query：同一条路径上用不同 payload 试 3 次，用户问的是"这个 URL 扫了多少次"，
 * 而不是"试了多少个 payload"；payload 全文仍留在样例里（进详情气泡）。
 */
function urlKeyOf(rawUrl: string): string {
  const raw = String(rawUrl || '').trim()
  if (!raw) return ''
  try {
    const u = new URL(raw)
    return u.origin + u.pathname
  } catch {
    return raw.split('?')[0]
  }
}

/** 缺陷判定 → 徽标文案（"是否存在漏洞"） */
function findingBadge(status: string): string {
  switch (String(status || '').trim()) {
    case 'confirmed': return tt('Wfmm.Label.HasVuln')
    case 'false_positive': return tt('Wfmm.Label.JudgedFalsePositive')
    case 'uncertain':
    case 'need_more_info': return tt('Wfmm.Level.Uncertain')
    default: return tt('Wfmm.Unfinished')
  }
}

/** 缺陷判定 → 节点配色 */
function findingStatus(status: string): MindNodeStatus {
  switch (String(status || '').trim()) {
    case 'confirmed': return 'warn'   // 判定为漏洞但未实测：琥珀（实测通过才转绿）
    case 'false_positive': return 'info'
    default: return 'info'
  }
}

/**
 * POC 结论（埋点载荷 verdict）→ 文案/徽标/配色。
 *
 * verdict 由 AiAgent 计算（auditFindingDonePayload），GUI **不再从文案里推断成功与否**——
 * 这正是"POC 是否成功"此前会误判（把"未发送"读成"未验证成功"）的根因。
 */
export function pocVerdictOf(verdict: unknown): { label: string; badge: string; st: MindNodeStatus } {
  switch (String(verdict || '').trim()) {
    case 'poc_ok':
      return { label: tt('Wfmm.Label.VerifyOk'), badge: tt('common.success'), st: 'ok' }
    case 'poc_fail':
      return { label: tt('Wfmm.Label.VerifyFailed'), badge: tt('common.failed'), st: 'fail' }
    case 'poc_dry_run':
      return { label: tt('Wfmm.Label.PocBuiltNotSent'), badge: tt('Wfmm.NotSent'), st: 'warn' }
    default:
      return { label: tt('Wfmm.Label.VerifyIncomplete'), badge: tt('Wfmm.NotBuilt'), st: 'info' }
  }
}

/**
 * 缺陷 → **链路末端结论节点**的文案（用户原文："生成一个节点（误报、POC 验证成功、上报漏洞）"）。
 *
 * 优先级（实测通过 > 误报 > 未构建）刻意与"用户关心什么"对齐：
 *   ① 实测通过 → "AI验证POC成功"（绿）；**即使已上报也仍然是这个结论**——
 *      上报是它的下一级（`AI验证POC成功 → 上报漏洞`，由调用方挂子节点），
 *      不能因为上报了就把这一步的结论从图上抹掉；
 *   ② 判定误报 → "AI验证误报"（灰）；
 *   ③ 其它（未构建 / 发了没过 / 危险未发送）→ 如实标注对应文案。
 */
function verdictLabelOf(f: FindingAgg): { label: string; badge?: string; st: MindNodeStatus } {
  if (f.verdict === 'poc_ok') return { label: tt('Wfmm.Node.AiVerifyPocOk'), badge: tt('common.success'), st: 'ok' }
  if (String(f.status) === 'false_positive') return { label: tt('Wfmm.Node.AiVerifyFalsePositive'), st: 'info' }
  if (f.verdict === 'poc_fail') return { label: tt('Wfmm.Node.AiVerifyPocFail'), badge: tt('common.failed'), st: 'fail' }
  if (f.verdict === 'poc_dry_run') return { label: tt('Wfmm.Node.AiVerifyPocNotSent'), badge: tt('Wfmm.NotSent'), st: 'warn' }
  if (f.reported) return { label: tt('Wfmm.Node.ReportVuln'), st: 'ok' }
  return { label: tt('Wfmm.Node.AiVerifyNoPoc'), st: 'info' }
}

/** 缺陷链路是否算"有结论"（决定是否生成末端节点）：这三种都值得成为流程图上的一步 */
function hasVerdict(f: FindingAgg): boolean {
  if (f.reported) return true
  if (f.verdict === 'poc_ok' || f.verdict === 'poc_fail' || f.verdict === 'poc_dry_run') return true
  // 判定为误报：源码级判定已经给出结论，同样值得成为一步
  return String(f.status).trim() === 'false_positive'
}

// ============================================================================
// 埋点/工具事件 → 会话流程图（2026-09-23 重构）
// ============================================================================

const MS_PREFIX = 'ms.'
const MS_SESSION = 'ms.session'
const MS_AUDIT_SCAN = 'ms.audit_scan'
const MS_AUDIT_DEDUP = 'ms.audit_dedup'
const MS_VERIFY_START = 'ms.verify_start'
const MS_VERIFY_DONE = 'ms.verify_done'
const MS_FINDING_DONE = 'ms.finding_done'

/** 爬虫工具名（AiAgent `tool_crawl.go`）；流程图里用"是否调用爬虫"回答用户的问题 */
const CRAWL_TOOL = 'crawl_site'

/** 工具调用统计（**每个工具一个节点**，n = 调用次数） */
interface ToolAgg {
  n: number
  /** 样例 URL（最多留 3 条，进详情气泡） */
  urls: string[]
}

/** 一条审计缺陷（按 Ref 聚合结论埋点与工具调用） */
interface FindingAgg {
  ref: string
  index: number
  total: number
  rule: string
  loc: string
  risk: number
  status: string
  verdict: string
  http: number
  reason: string
  evidence: string
  tools: Map<string, ToolAgg>
  /** 构建的 POC 个数（Kind=audit_poc 的动作数） */
  pocN: number
  /** 该缺陷是否已被 report_vuln 上报（链路末端多一级"上报漏洞"） */
  reported: boolean
  done: boolean
}

/** 一个被扫描过的 URL（渗透侧；按 origin+path 聚合） */
interface UrlAgg {
  key: string
  /** 样例完整 URL（含 payload，最多 3 条） */
  samples: string[]
  scans: number
  /** 该 URL 上已上报的漏洞（名称 + 等级） */
  vulns: { name: string; rank: string }[]
}

/** 里程碑事件判定（Kind 以 `ms.` 开头） */
export function isMilestoneEvent(ev: WorkflowEventLike | null | undefined): boolean {
  return String((ev as any)?.Kind || '').startsWith(MS_PREFIX)
}

/**
 * 解析里程碑载荷（Args 里的 JSON）。解析失败返回空对象——调用方据此只显示 Content，
 * **绝不抛错、绝不因为一条脏载荷让整棵树空掉**（与 Go 侧"载荷序列化失败仍发 Content"对偶）。
 */
export function parseMilestoneArgs(args: unknown): Record<string, any> {
  const raw = String(args ?? '').trim()
  if (!raw.startsWith('{')) return {}
  try {
    const o = JSON.parse(raw)
    return o && typeof o === 'object' && !Array.isArray(o) ? o : {}
  } catch {
    return {}
  }
}

/**
 * 工具调用节点的标签（**用户形态**："调用工具 audit_findings ×3"）。
 *
 * 次数直接写在节点标签上（而不是藏在详情里）——用户明确要求"调用某个工具多少次，
 * 生成一个思维导图的节点"，这一次数就是那个节点的全部信息。
 */
function toolNodeLabel(name: string, n: number): string {
  const tool = String(name || '').trim() || tt('Wfmm.UnknownTool')
  return `${tt('Wfmm.Node.CallTool')} ${tool} ×${n}`
}

/** 工具调用节点的详情行（技能名 + 次数 + 样例 URL） */
function toolTips(name: string, rec: ToolAgg, map?: ToolSkillMap | null): string[] {
  const skill = skillLabelOf(name, map)
  return [
    `${tt('Wfmm.Field.Tool')}：${name}${skill ? `（${skill}）` : ''}`,
    `${tt('Wfmm.Field.CallTimes')}：${rec.n}`,
    rec.urls.length ? `${tt('Wfmm.Field.SampleUrl')}：${rec.urls.join('；')}` : '',
  ].filter(Boolean)
}

/** 一个阶段节点（代码审计 / AI 渗透） */
function stageNodeOf(
  nid: () => string,
  label: string,
  opts: { badge?: string; detail?: string; tips?: string[]; status?: MindNodeStatus; collapseSummary?: string },
): MindNode {
  const node: MindNode = {
    id: nid(),
    label,
    kind: 'stage',
    status: opts.status || 'info',
    badge: opts.badge,
    detail: opts.detail,
    key: true,
    tips: (opts.tips || []).filter(Boolean),
    // 阶段节点的子节点就是"一长串分支"（缺陷 / URL），正是最该折的一层
    collapsible: true,
    collapseSummary: opts.collapseSummary,
    children: [],
  }
  return node
}

/**
 * 单条缺陷分支 → **一条完整链路**：
 *
 *   `缺陷名（文件:行）`
 *     ├─ `调用工具 audit_findings ×3`     ← 每个工具一个节点（按次数降序）
 *     ├─ `调用工具 http_request ×1`
 *     └─ `AI验证误报` / `AI验证POC成功` / `上报漏洞`   ← 链路末端结论
 *
 * 工具节点与结论节点是**兄弟**（都挂在缺陷下），这样在横向流程图里它们从上到下依次排列、
 * 水平错开一级——正是用户画的那个形态。
 */
function findingNodeOf(f: FindingAgg, nid: () => string, toolSkillMap?: ToolSkillMap | null): MindNode {
  const v = pocVerdictOf(f.verdict)
  const pocText = f.pocN > 0
    ? tt('Wfmm.Label.BuildPocCount', { n: f.pocN }) + ' · ' + v.label
    : tt('Wfmm.Label.PocNotBuilt')
  const node: MindNode = {
    id: nid(),
    label: `${f.rule}${f.loc ? `（${f.loc}）` : ''}`,
    kind: 'finding',
    // 实测通过才算绿；只判成漏洞（未实测）用琥珀，误报/未完成用灰
    status: f.verdict === 'poc_ok' ? 'ok' : f.verdict === 'poc_fail' ? 'fail' : findingStatus(f.status),
    badge: findingBadge(f.status),
    detail: pocText,
    key: true,
    tips: [
      `${tt('Wfmm.Field.Finding')}：${f.rule}${f.loc ? `（${f.loc}）` : ''}`,
      f.risk ? `${tt('Wfmm.Field.RiskLevel')}：${f.risk}` : '',
      `${tt('Wfmm.Field.Judgement')}：${findingBadge(f.status)}`,
      f.pocN > 0 ? tt('Wfmm.Label.BuildPocCount', { n: f.pocN }) : tt('Wfmm.Label.PocNotBuilt'),
      `${tt('Wfmm.Field.VerifyConclusion')}：${v.label}`,
      f.http ? `HTTP：${f.http}` : '',
      f.evidence ? `${tt('Wfmm.Field.Evidence')}：${f.evidence}` : '',
      f.reason ? `${tt('Wfmm.Field.Remark')}：${f.reason}` : '',
      f.tools.size
        ? `${tt('Wfmm.Field.ToolCalls')}：${[...f.tools.entries()]
            .sort((a, b) => b[1].n - a[1].n)
            .map(([nm, rec]) => `${nm} ×${rec.n}`)
            .join(' · ')}`
        : tt('Wfmm.Empty.NoToolCallsInBranch'),
    ].filter(Boolean) as string[],
    children: [],
  }

  // ① 工具调用：**每个工具一个节点**（次数写进节点标签），按次数降序
  const toolEntries = [...f.tools.entries()].sort((a, b) => b[1].n - a[1].n || a[0].localeCompare(b[0]))
  for (const [name, rec] of toolEntries) {
    node.children.push({
      id: nid(),
      label: toolNodeLabel(name, rec.n),
      kind: 'tool',
      status: 'info',
      badge: `×${rec.n}`,
      detail: skillLabelOf(name, toolSkillMap) || undefined,
      key: true,
      tips: toolTips(name, rec, toolSkillMap),
      children: [],
    })
  }

  // ② 链路末端结论（误报 / POC 成功 / 上报漏洞）
  if (hasVerdict(f)) {
    const vl = verdictLabelOf(f)
    const vnode: MindNode = {
      id: nid(),
      label: vl.label,
      kind: 'verdict',
      status: vl.st,
      badge: vl.badge,
      key: true,
      tips: [
        `${tt('Wfmm.Field.Finding')}：${f.rule}${f.loc ? `（${f.loc}）` : ''}`,
        `${tt('Wfmm.Field.VerifyConclusion')}：${vl.label}`,
        f.verdict ? `${tt('Wfmm.Field.PocVerdict')}：${v.label}` : '',
        f.reported ? tt('Wfmm.Field.ReportedToController') : '',
        f.evidence ? `${tt('Wfmm.Field.Evidence')}：${f.evidence}` : '',
      ].filter(Boolean) as string[],
      children: [],
    }
    // 上报漏洞：在结论之下再挂一级（形成 `AI验证POC成功 → 上报漏洞`），仅当确有上报
    if (f.reported) {
      vnode.children.push({
        id: nid(),
        label: tt('Wfmm.Node.ReportVuln'),
        kind: 'report',
        status: 'ok',
        key: true,
        tips: [
          `${tt('Wfmm.Field.Finding')}：${f.rule}`,
          `${tt('Wfmm.Field.VerifyConclusion')}：${v.label}`,
          tt('Wfmm.Field.ReportedToController'),
        ],
        children: [],
      })
    }
    node.children.push(vnode)
  }

  // 缺陷节点有工具/结论子节点 → 可折叠（折起来只剩"漏洞名"一行，主线立刻清爽）
  node.collapsible = node.children.length > 0
  return node
}

/**
 * 会话流程图（**根 = 目标域名**）：代码审计 / AI 渗透 两个阶段 + 结果。
 *
 * 单会话视图直接用它；多会话（作用域）视图取它的 children 挂到"任务"根下（见 buildScopeMindmap），
 * 于是"根节点是目标、其上是任务"这条层级在两种视图下都成立。
 */
export function buildSessionMindmap(
  events: WorkflowEventLike[] | null | undefined,
  task: WorkflowTaskLike | null | undefined,
  toolSkillMap?: ToolSkillMap | null,
): MindNode {
  const list = Array.isArray(events) ? events.filter(Boolean) : []
  let seq = 0
  const nid = (): string => 'm' + (++seq)

  const title = oneLine(
    (task as any)?.DisplayName || (task as any)?.SessionTitle || (task as any)?.VulnName || tt('Wfmm.Stage.AiSession'),
    80,
  ) || tt('Wfmm.Stage.AiSession')
  const trigger = String((task as any)?.TriggerType || '').trim()
  const stageName = triggerStage(trigger) || trigger || tt('Wfmm.Stage.AiExecution')

  // ── 阶段级埋点（载荷值；缺省即 0/空，不编造）──
  let target = ''
  let model = ''
  let scanTotal = 0
  let scanCandidates = 0
  let dedupTotal = 0
  let deduped = 0
  let verifyTotal = 0
  let summaryPay: Record<string, any> = {}

  const findings: FindingAgg[] = []
  const byRef = new Map<string, FindingAgg>()
  /** 渗透侧：被扫描的 URL（键 = origin+path） */
  const urls = new Map<string, UrlAgg>()
  /** 渗透侧：未归属到缺陷的工具调用 */
  const looseTools = new Map<string, ToolAgg>()
  /**
   * 带 Ref 但**分支尚未建立**的工具调用（暂存）。
   *
   * 为什么必须暂存：埋点的时间顺序是"先反复调用工具分析 → 最后才发结论埋点
   * `ms.finding_done`"。若在 `byRef` 里查不到就直接扔到渗透侧，缺陷分支上就会出现
   * "一个工具都没有"的空链路（用户要的恰恰是"调用某个工具多少次"）。
   * 这里按 Ref 暂存，等 `ensureFinding` 建出分支时再一次性灌进去。
   */
  const pendingTools = new Map<string, { name: string; url: string }[]>()
  const reports: { name: string; url: string; rank: string }[] = []
  const errors: { level: string; text: string }[] = []
  let crawlN = 0

  const refOf = (ev: WorkflowEventLike, pay: Record<string, any>): string =>
    String((ev as any)?.Ref || pay?.ref || '').trim()

  /**
   * 取/建缺陷分支。**只在两种"真信号"下调用**（用户诉求："AI 对哪个代码审计漏洞创建漏洞分析，
   * 这个地方就需要自动使用漏洞名生成一个节点"）：结论埋点 `ms.finding_done`，或审计 POC 外发
   * （`Kind=audit_poc`）。其它带 Ref 的工具调用（read_audit_file / audit_findings 等）**不建分支**——
   * 实测它们会把 15 条真缺陷撑成 66 条空壳分支（"密密麻麻"的主因）。
   */
  const ensureFinding = (ref: string): FindingAgg | null => {
    const key = String(ref || '').trim()
    if (!key) return null
    let f = byRef.get(key)
    if (!f) {
      f = {
        ref: key, index: 0, total: 0, rule: '', loc: '', risk: 0,
        status: '', verdict: '', http: 0, reason: '', evidence: '',
        tools: new Map(), pocN: 0, reported: false, done: false,
      }
      byRef.set(key, f)
      findings.push(f)
      // 把此前暂存的、属于这条缺陷的工具调用灌进来（见 pendingTools 的说明）
      const queued = pendingTools.get(key)
      if (queued) {
        for (const q of queued) addTool(f.tools, q.name, q.url)
        pendingTools.delete(key)
      }
    }
    return f
  }

  /** 记一次工具调用（归属到缺陷分支或渗透侧） */
  const addTool = (bucket: Map<string, ToolAgg>, name: string, url: string) => {
    const key = name || tt('Wfmm.UnknownTool')
    const rec = bucket.get(key) || { n: 0, urls: [] }
    rec.n++
    if (rec.urls.length < 3 && url) rec.urls.push(oneLine(url, 100))
    bucket.set(key, rec)
  }

  /** 记一次 URL 扫描（渗透侧） */
  const addScan = (url: string) => {
    const key = urlKeyOf(url)
    if (!key) return
    const rec = urls.get(key) || { key, samples: [], scans: 0, vulns: [] }
    rec.scans++
    if (rec.samples.length < 3 && !rec.samples.includes(url)) rec.samples.push(oneLine(url, 160))
    urls.set(key, rec)
  }

  for (let i = 0; i < list.length; i++) {
    const ev = list[i]
    const kind = String((ev as any)?.Kind || '')
    if (kind.startsWith(MS_PREFIX)) {
      const pay = parseMilestoneArgs((ev as any)?.Args)
      switch (kind) {
        case MS_SESSION:
          target = String(pay.target || '') || target
          model = String(pay.model || '') || model
          break
        case MS_AUDIT_SCAN:
          scanTotal = Number(pay.total) || scanTotal
          scanCandidates = Number(pay.candidates) || scanCandidates
          break
        case MS_AUDIT_DEDUP:
          dedupTotal = Number(pay.total) || dedupTotal
          deduped = Number(pay.deduped) || deduped
          break
        case MS_VERIFY_START:
          verifyTotal = Number(pay.total) || verifyTotal
          if (!target) target = String(pay.target || '')
          break
        case MS_VERIFY_DONE:
          summaryPay = pay
          break
        case MS_FINDING_DONE: {
          const f = ensureFinding(refOf(ev, pay))
          if (!f) break
          f.done = true
          f.rule = String(pay.rule || '') || f.rule
          f.loc = String(pay.loc || '') || f.loc
          f.risk = Number(pay.risk) || f.risk
          f.status = String(pay.status || '') || f.status
          f.verdict = String(pay.verdict || '') || f.verdict
          f.http = Number(pay.http) || f.http
          f.reason = String(pay.reason || '')
          f.evidence = String(pay.evidence || '')
          f.total = Number(pay.total) || f.total
          f.index = Number(pay.index) || f.index
          // 埋点文案是最后兜底：载荷缺 rule 时用它（去掉"自动验证 i/N："前缀）
          if (!f.rule) {
            f.rule = oneLine(String(ev?.Content || '').replace(/^自动验证\s*\d+\/\d+\s*[：:]\s*/, ''), 100) || tt('Wfmm.UnnamedFinding')
          }
          break
        }
        default:
          break // 未知里程碑（Go 侧新增）：忽略，绝不猜
      }
      continue
    }

    // ── 非里程碑：只认 action / error / warn ──
    // thought / observation / info **一律不进图**（用户原话："不需要把 AI 每个回答都弄成文字"）。
    const type = String((ev as any)?.Type || '')
    if (type === 'error' || type === 'warn') {
      errors.push({ level: type, text: oneLine((ev as any).Content, 200) })
      continue
    }
    if (type !== 'action') continue

    const tool = String((ev as any)?.Tool || '').trim()
    const args = (ev as any)?.Args
    const url = argOf(args, 'url') || String((ev as any)?.Url || '')
    const ref = refOf(ev, {})

    // 上报漏洞：既是渗透侧的结果，也是**该缺陷链路末端的结论**（用户形态里的"上报漏洞"）
    if (tool === 'report_vuln') {
      const r = {
        name: argOf(args, 'name') || oneLine((ev as any).Content, 60) || tt('common.reportVuln'),
        url,
        rank: argOf(args, 'rank'),
      }
      reports.push(r)
      const key = urlKeyOf(url)
      if (key) {
        const rec = urls.get(key) || { key, samples: [], scans: 0, vulns: [] }
        if (url && rec.samples.length < 3 && !rec.samples.includes(url)) rec.samples.push(oneLine(url, 160))
        if (!rec.vulns.some((v) => v.name === r.name)) rec.vulns.push({ name: r.name, rank: r.rank })
        urls.set(key, rec)
      }
      // 若这条上报归属到某个审计缺陷（带 Ref），在该缺陷分支上标"已上报"
      if (ref) {
        const f = byRef.get(ref)
        if (f) f.reported = true
      }
      continue
    }

    // 爬虫：回答"是否调用爬虫"
    if (tool === CRAWL_TOOL) {
      crawlN++
      continue
    }

    // 审计 POC 外发（Kind=audit_poc）：该缺陷"构建了一个 POC" → 建分支并计数
    const isAuditPoc = kind === 'audit_poc'
    if (isAuditPoc) {
      const f = ensureFinding(ref)
      if (f) {
        f.pocN++
        addTool(f.tools, tool || tt('Wfmm.Label.HttpRequestAuditPoc'), url)
        continue
      }
    }

    // 其余工具调用：有归属缺陷就挂到该缺陷（**不建分支**），否则算渗透侧。
    //
    // 归属缺陷还没建出来时**暂存**（见 pendingTools）：埋点顺序是"先调工具、最后才出结论"，
    // 直接丢弃会让缺陷分支上的"调用工具 X ×N"整条缺失。
    const f = ref ? byRef.get(ref) : undefined
    if (f) {
      addTool(f.tools, tool, url)
      continue
    }
    if (ref) {
      const q = pendingTools.get(ref) || []
      q.push({ name: tool, url })
      pendingTools.set(ref, q)
      if (url) addScan(url)
      continue
    }
    addTool(looseTools, tool, url)
    if (url) addScan(url)
  }

  // ── 组装 ──
  const host = hostOfUrl(target)
  const pocOkN = findings.filter((f) => f.verdict === 'poc_ok').length
  const confirmedN = findings.filter((f) => f.status === 'confirmed').length
  const fpN = findings.filter((f) => f.status === 'false_positive').length
  const unfinishedN = findings.filter((f) =>
    !f.status || f.status === 'pending' || f.status === 'uncertain' || f.status === 'need_more_info').length

  const st = statusText((task as any)?.Status)
  const risk = (task as any)?.RiskConfirmed === true

  // 根节点 = 目标（用户形态："启动XXXX.com"）。没有域名时退化为会话名，绝不空着。
  const rootLabel = host
    ? `${tt('Wfmm.Node.StartTarget')} ${host}`
    : `${tt('Wfmm.Node.StartSession')} ${title}`

  const root: MindNode = {
    id: nid(),
    label: rootLabel,
    kind: 'root',
    status: risk ? 'ok' : st.st,
    badge: st.text,
    detail: stageName,
    key: true,
    collapsible: true,
    // 折叠根节点 = "只剩下启动目标一行"，折叠后的主线统计就是整场会话的上报总数
    collapseSummary: reports.length
      ? tt('Wfmm.Label.CollapsedReported', { n: reports.length })
      : tt('Wfmm.Label.CollapsedFindings', { n: findings.length }),
    tips: [
      `${tt('Wfmm.Field.Session')}：${title}`,
      `${tt('Wfmm.Field.Status')}：${st.text}`,
      `${tt('Wfmm.Field.Stage')}：${stageName}`,
      target ? `${tt('Wfmm.Field.Target')}：${target}` : tt('Wfmm.Label.TargetUnrecorded'),
      model ? `${tt('Wfmm.Field.Model')}：${model}` : '',
      findings.length ? tt('Wfmm.Tip.AuditSummary', { total: findings.length, confirmed: confirmedN, fp: fpN, unfinished: unfinishedN, pocOk: pocOkN }) : '',
      urls.size ? tt('Wfmm.Tip.PentestSummary', { urls: urls.size, vuln: vulnerableUrls().length }) : '',
      tt('Wfmm.Tip.EventSummary', { n: list.length }),
    ].filter(Boolean) as string[],
    children: [],
  }

  // ── 阶段一：代码审计（有缺陷才出现；缺陷分支即从这里分出）──
  if (findings.length) {
    // 折叠后主线上的统计：**已上报的漏洞数**（用户诉求："折叠后主线只显示一共上报了多少个漏洞"）。
    // 口径 = 这条缺陷被 `report_vuln` 归属上报过（`f.reported`）——而不是"验证成功"的条数，
    // 因为用户在意的是"最终报出去几个"。
    const reportedFindings = findings.filter((f) => f.reported).length
    const audit = stageNodeOf(nid, triggerStage(trigger) || tt('Wfmm.Stage.CodeAudit'), {
      badge: String(findings.length),
      detail: `${tt('Wfmm.Status.Confirmed')} ${confirmedN} · ${tt('Wfmm.Label.JudgedFalsePositive')} ${fpN} · ${tt('Wfmm.Unfinished')} ${unfinishedN} · ${tt('Wfmm.Label.VerifyOk')} ${pocOkN}`,
      status: pocOkN > 0 ? 'ok' : 'info',
      collapseSummary: reportedFindings
        ? tt('Wfmm.Label.CollapsedReported', { n: reportedFindings })
        : tt('Wfmm.Label.CollapsedFindings', { n: findings.length }),
      tips: [
        scanTotal ? tt('Wfmm.Tip.ScanTotal', { total: scanTotal, candidates: scanCandidates }) : '',
        dedupTotal ? tt('Wfmm.Tip.Dedup', { total: dedupTotal, deduped }) : '',
        verifyTotal ? tt('Wfmm.Tip.VerifyCandidates', { n: verifyTotal }) : '',
        `${tt('Wfmm.Field.Finding')}：${findings.length}`,
        summaryPay.candidates !== undefined
          ? tt('Wfmm.Tip.VerifyDone', {
              candidates: summaryPay.candidates, confirmed: summaryPay.confirmed,
              falsePos: summaryPay.falsePos, unfinished: summaryPay.unfinished, pocOk: summaryPay.pocOk,
            })
          : '',
        summaryPay.aborted ? tt('Wfmm.Status.AbortedLlmUnavailable') : '',
      ],
    })
    findings
      .slice()
      .sort((a, b) => (a.index || Number.MAX_SAFE_INTEGER) - (b.index || Number.MAX_SAFE_INTEGER))
      .forEach((f) => audit.children.push(findingNodeOf(f, nid, toolSkillMap)))
    root.children.push(audit)
  }

  // ── 阶段二：AI 渗透（**有真实渗透活动**才出现：扫过 URL / 上报过漏洞 / 调过爬虫）──
  //
  // 判据刻意**不含 looseTools**：审计会话里也有大量不挂缺陷的工具调用
  // （read_audit_file ×133、audit_findings ×92 这类读码/记账工具，实测数据），
  // 若把它们算作"渗透活动"，每个纯审计会话都会凭空多出一个空的"AI 渗透"阶段——
  // 那正是用户抱怨的"密密麻麻"的一部分。
  const scanN = [...urls.values()].reduce((s, u) => s + u.scans, 0)
  const vulnUrls = vulnerableUrls()
  if (urls.size || reports.length || crawlN) {
    const pentest = stageNodeOf(nid, tt('Wfmm.Stage.AiPentest'), {
      badge: vulnUrls.length ? String(vulnUrls.length) : undefined,
      detail: urls.size ? tt('Wfmm.Tip.PentestStageDetail', { total: urls.size, scans: scanN, vuln: vulnUrls.length }) : undefined,
      status: vulnUrls.length ? 'ok' : 'info',
      // 折叠后主线上的统计：**上报漏洞数**（与代码审计阶段同一口径）
      collapseSummary: reports.length
        ? tt('Wfmm.Label.CollapsedReported', { n: reports.length })
        : tt('Wfmm.Label.CollapsedUrls', { n: urls.size }),
      tips: [
        tt('Wfmm.Tip.ScannedUrls', { n: urls.size, scans: scanN }),
        tt('Wfmm.Tip.VulnUrls', { n: vulnUrls.length }),
        reports.length ? tt('Wfmm.Tip.ReportedVulns', { n: reports.length }) : '',
        crawlN ? tt('Wfmm.Label.CrawlerCalled', { n: crawlN }) : tt('Wfmm.Label.CrawlerNotCalled'),
      ],
    })

    // 爬虫（回答"是否调用爬虫"）。
    //
    // 注意 kind 用 `group` 而不是 `tool`：`tool` 的口径是"**每个工具一个节点**，
    // 标签形如 `调用工具 X ×N`"（用户形态要求的平铺调用节点）；而爬虫是渗透侧的
    // **汇总问答节点**（"是否调用爬虫"），它不是"某一次工具调用"，标签也不该套那个句式。
    // 用 `group` 就不会被"工具节点标签口径"的护栏误伤，语义也更准确。
    pentest.children.push({
      id: nid(),
      label: tt('Wfmm.Label.Crawler'),
      kind: 'group',
      status: crawlN ? 'ok' : 'info',
      detail: crawlN ? tt('Wfmm.Label.CrawlerCalled', { n: crawlN }) : tt('Wfmm.Label.CrawlerNotCalled'),
      children: [],
    })

    // 存在漏洞的 URL（用户："只记录存在漏洞的地方和扫描 URL 多少次"）
    if (vulnUrls.length) {
      const group: MindNode = {
        id: nid(),
        label: tt('Wfmm.Label.VulnUrls', { n: vulnUrls.length }),
        kind: 'group',
        status: 'ok',
        badge: String(vulnUrls.length),
        detail: tt('Wfmm.Label.ScannedUrlsSummary', { total: urls.size, vuln: vulnUrls.length }),
        tips: vulnUrls.map((u) => `· ${u.key}（${tt('Wfmm.Label.ScannedTimes', { n: u.scans })}）`),
        collapsible: true,
        collapseSummary: tt('Wfmm.Label.CollapsedUrls', { n: vulnUrls.length }),
        children: [],
      }
      for (const u of vulnUrls) {
        group.children.push({
          id: nid(),
          label: u.key,
          kind: 'result',
          status: 'ok',
          badge: tt('Wfmm.Label.HasVuln'),
          detail: tt('Wfmm.Label.ScannedTimes', { n: u.scans }),
          tips: [
            `URL：${u.key}`,
            tt('Wfmm.Label.ScannedTimes', { n: u.scans }),
            ...u.vulns.map((v) => `${tt('Wfmm.Field.Vuln')}：${v.name}${v.rank ? `［${v.rank}］` : ''}`),
            u.samples.length ? `${tt('Wfmm.Field.SampleRequest')}：${u.samples.join('；')}` : '',
          ].filter(Boolean) as string[],
          children: [],
        })
      }
      pentest.children.push(group)
    }

    if (reports.length) {
      pentest.children.push({
        id: nid(),
        label: `${tt('common.reportVuln')}（${reports.length}）`,
        kind: 'report',
        status: 'ok',
        badge: String(reports.length),
        tips: reports.map((r) => `· ${r.name}${r.rank ? `［${r.rank}］` : ''}${r.url ? ` ${r.url}` : ''}`),
        children: [],
      })
    }

    // 未归属到缺陷的工具调用：同样**每个工具一个节点**（与缺陷分支口径一致）
    if (looseTools.size) {
      const entries = [...looseTools.entries()].sort((a, b) => b[1].n - a[1].n || a[0].localeCompare(b[0]))
      for (const [name, rec] of entries) {
        pentest.children.push({
          id: nid(),
          label: toolNodeLabel(name, rec.n),
          kind: 'tool',
          status: 'info',
          badge: `×${rec.n}`,
          detail: skillLabelOf(name, toolSkillMap) || undefined,
          tips: toolTips(name, rec, toolSkillMap),
          children: [],
        })
      }
    }

    root.children.push(pentest)
  }

  if (errors.length) {
    root.children.push({
      id: nid(),
      label: tt('Wfmm.Label.Anomalies', { n: errors.length }),
      kind: 'error',
      status: 'fail',
      badge: String(errors.length),
      tips: errors.map((e) => `· [${e.level}] ${e.text}`),
      children: [],
    })
  }

  // 结果（会话终态；结论进详情气泡，不额外占节点）
  //
  // **根节点收口**：已经有阶段分支（代码审计 / AI 渗透）时，"会话完成"这个终态节点
  // 就不再单独占位——否则在横向流程图里它会和阶段并排挂在根下，把"启动 → 代码审计 →
  // 缺陷…"这条主线**截断**（读者会以为它也是主线的一环）。终态信息此时已经进了根的
  // 详情气泡（`Wfmm.Field.Status`）与阶段徽章，不丢信息。
  // 没有任何阶段时才保留（否则整张图会空得只剩一个根）。
  const hasStages = root.children.length > 0
  if (hasStages) return root

  root.children.push({
    id: nid(),
    label: `${tt('Wfmm.Label.Result')}：${st.text}`,
    kind: 'result',
    status: risk ? 'ok' : st.st,
    badge: risk ? tt('Wfmm.Label.Exploitable') : undefined,
    detail: (task as any)?.Conclusion ? oneLine((task as any).Conclusion, 120) : undefined,
    tips: [
      `${tt('Wfmm.Field.SessionStatus')}：${st.text}`,
      `${tt('Wfmm.Field.RiskConfirm')}：${risk ? tt('Wfmm.Label.RiskConfirmedExploitable') : tt('Wfmm.Label.RiskNotConfirmed')}`,
      (task as any)?.Conclusion ? `${tt('Wfmm.Stage.AiConclusion')}：${String((task as any).Conclusion)}` : '',
    ].filter(Boolean) as string[],
    children: [],
  })

  return root

  /** 有漏洞的 URL（按扫描次数降序；只列这些，符合"只记录存在漏洞的地方"） */
  function vulnerableUrls(): UrlAgg[] {
    return [...urls.values()].filter((u) => u.vulns.length > 0).sort((a, b) => b.scans - a.scans)
  }
}

/**
 * 工程流程图入口（单会话）。
 *
 * 2026-09-20 起**只有一条路径**：旧版"事件流里没有 `ms.*` 埋点就回退文本解析"的做法已删除
 * （用户明确"不需要考虑历史数据兼容"）——那条路径会把每条 thought/observation 变成节点，
 * 正是"密密麻麻的文字"的来源。现在无论有没有埋点都只画关键节点。
 */
export function buildWorkflowMindmap(
  events: WorkflowEventLike[] | null | undefined,
  task: WorkflowTaskLike | null | undefined,
  toolSkillMap?: ToolSkillMap | null,
): MindNode {
  return buildSessionMindmap(events, task, toolSkillMap)
}

/** 多会话（作用域）视图的输入：一条会话 = 一个分支 */
export interface MindSessionInput {
  title?: string
  status?: string
  meta?: string
  events?: WorkflowEventLike[]
  task?: WorkflowTaskLike
}

/**
 * 作用域流程图：**根 = 任务**（或选中的漏洞/分组），每个会话一个分支。
 *
 * 用户原话："根节点是会话，会话的上级根节点是任务" —— 单会话视图的根是目标本身，
 * 这里在它之上再挂一层"任务/作用域"根，两种视图合起来就是完整层级。
 * 会话分支的内容 = 会话树的 children（阶段/缺陷/工具/URL/结果），
 * 即**同一套梳理规则**，不另写一份。
 *
 * `sessions` 为空时返回一棵"无会话"的可用树（不返回 null，保持"页签永不空白"的既有约定）。
 */
export function buildScopeMindmap(
  sessions: MindSessionInput[] | null | undefined,
  scopeTitle: string,
  toolSkillMap?: ToolSkillMap | null,
): MindNode {
  const list = Array.isArray(sessions) ? sessions.filter(Boolean) : []
  let seq = 0
  const nid = (): string => 's' + (++seq)

  const title = oneLine(scopeTitle, 80) || tt('common.allWorkflows')
  const okN = list.filter((s) => String(s.status || '').toLowerCase() === 'done').length
  const failN = list.filter((s) => ['failed', 'stopped', 'refused'].includes(String(s.status || '').toLowerCase())).length
  const runN = list.length - okN - failN

  const root: MindNode = {
    id: nid(),
    label: `${title}（${list.length} ${tt('Wfmm.Label.SessionsCount')}）`,
    kind: 'root',
    status: failN > 0 ? (okN > 0 ? 'warn' : 'fail') : okN > 0 ? 'ok' : 'info',
    badge: String(list.length),
    detail: list.length
      ? `${tt('Wfmm.Status.Completed')} ${okN} · ${tt('Wfmm.Status.Failed')} ${failN} · ${tt('Wfmm.Label.Other')} ${runN}`
      : tt('Wfmm.Empty.NoSessions'),
    key: true,
    collapsible: true,
    collapseSummary: tt('Wfmm.Label.CollapsedSessions', { n: list.length }),
    tips: [
      `${tt('Wfmm.Field.Scope')}：${title}`,
      `${tt('Wfmm.Label.SessionsCount')}：${list.length}`,
      `${tt('Wfmm.Status.Completed')} ${okN} · ${tt('Wfmm.Status.Failed')} ${failN} · ${tt('Wfmm.Label.Other')} ${runN}`,
      ...list.map((s, i) => `${i + 1}. ${oneLine(s.title, 80)}${s.meta ? `（${s.meta}）` : ''}`),
    ].filter(Boolean),
    children: [],
  }

  if (!list.length) {
    root.children.push({
      id: nid(), label: tt('Wfmm.Empty.NoSessions'), kind: 'result', status: 'info',
      detail: tt('Wfmm.Empty.NoSessionsForSelection'), children: [],
    })
    return root
  }

  for (const s of list) {
    const inner = buildSessionMindmap(s.events, s.task, toolSkillMap)
    const st = statusText(s.status)
    const sessionLabel = oneLine(s.title, 96) || inner.label
    root.children.push({
      id: nid(),
      label: sessionLabel,
      kind: 'session',
      status: st.st,
      badge: st.text,
      detail: s.meta || undefined,
      key: true,
      tips: [
        `${tt('Wfmm.Field.Session')}：${sessionLabel}`,
        `${tt('Wfmm.Field.Status')}：${st.text}`,
        ...(inner.tips || []),
      ].filter(Boolean) as string[],
      // 会话分支的内容 = 会话树的 children（阶段/缺陷/工具/URL/结果）
      children: inner.children,
    })
  }
  return root
}

// ============================================================================
// 布局（2026-09-23 新增）：把树算成**横向流程图的坐标**
// ============================================================================
//
// 为什么把布局放在本模块（纯函数里）而不是组件里：
//   1. 坐标计算（每个节点在画布上的 x/y）与树的形状强耦合，放一起改不容易漏；
//   2. 纯函数可单测——"同一父节点下的子节点不重叠""子树不交叠"这两条**必须**有护栏，
//      否则一旦算错，流程图上的连线会交叉成蜘蛛网（渲染层无法自证正确）。
//
// 布局策略：**从左到右分层（layer = 树深度）**，同层内按中序遍历自上而下排列。
//   x = 层号 × (节点宽 + 水平间距)
//   y = 中序遍历序号 × (节点高 + 垂直间距)
// 这是流程图/思维导图最常用的"规整树"布局，配合 SVG 折线连接可读性最好。

/** 布局参数（与渲染层的 CSS 尺寸**必须一致**，否则连线接不上节点） */
export const FLOW_LAYOUT = {
  /** 节点宽度（px） */
  nodeWidth: 230,
  /** 节点最小高度（px；实际高度随内容行数增长，见 flowNodeHeight） */
  nodeHeight: 52,
  /** 同层节点之间的垂直间距（px） */
  gapY: 18,
  /** 层与层之间的水平间距（px） */
  gapX: 56,
} as const

/** 一个已布局的节点：树节点 + 画布坐标（左上角）与尺寸 */
export interface FlowLayoutNode {
  node: MindNode
  x: number
  y: number
  w: number
  h: number
  /** 父节点 id（根为 ''） */
  parentId: string
  /** 层号（0 = 根） */
  depth: number
}

/** 布局结果：节点坐标表 + 画布尺寸 */
export interface FlowLayout {
  nodes: FlowLayoutNode[]
  width: number
  height: number
  /**
   * 折叠锚定产生的"顶部补偿量"（仅 `layoutFlowAnchored` 会填）。
   *
   * 锚点回原位时若把顶部节点推成负 y，则整体再下移 `anchorPad`——此时**锚点在画布坐标系里
   * 相对锚定目标偏了 `anchorPad`**，渲染层需把它叠加到 `pan.y` 上才能让锚点在屏幕上真正不动。
   * 无锚定 / 无负值时缺省（undefined ⇒ 按 0 处理）。
   */
  anchorPad?: number
}

/**
 * 节点高度：基高 + 每多一行文本加高。
 *
 * 只按"有没有 detail 行"分两档（而不是真去量文本）——渲染层对标签是**单行省略**，
 * 高度因此是确定的；用真实测量会让布局在字体加载前后抖动（连线错位）。
 */
export function flowNodeHeight(n: MindNode): number {
  return n.detail ? FLOW_LAYOUT.nodeHeight + 16 : FLOW_LAYOUT.nodeHeight
}

/**
 * 计算横向流程图布局（纯函数）。
 *
 * 中序遍历给每个叶子/节点分配连续的"行号"：父节点的 y 取其**全部子节点的中心**
 * （这样从父节点拉出的线呈扇形、不交叉），叶子则占一个行位。
 */
export function layoutFlow(root: MindNode | null | undefined): FlowLayout {
  return layoutFlowAnchored(root, null, 0)
}

/**
 * 带**折叠锚点**的布局（`layoutFlow` 的增强版，纯函数）。
 *
 * **为什么需要它**：折叠一个节点会把它下面整支子树压成 1 行，于是"行游标"回收了
 * 那些行位 ⇒ **该节点自己以及它后面的所有兄弟节点都会整体上移**（实测折叠一个缺陷节点，
 * 它自己从 y=70 跳到 y=0、同层后面两个兄弟各上移 100~130px）。
 * 用户刚点完折叠，视线盯着那个节点，结果它连同周围一起"跳"走了 ⇒ "折叠后找不到那个节点"。
 *
 * **做法**：折叠时传入"被折叠节点的 id + 它折叠前的 y"，布局完成后把**整个画布**在垂直方向
 * 平移，使该节点回落到原来的 y。
 *   - 对折叠节点自身：无论它下面折了多少行，它的 y 都不动 ⇒ 用户视线不用离开；
 *   - 对其它节点：整体刚体平移，**相对位置关系一个都没变**（不会出现"某两支互相挤压"）。
 *
 * 另外把被释放的行位在新画布底部仍留白（不彻底回收），避免同层兄弟向上"吸"到折叠节点旁边，
 * 让"这里折了东西"在视觉上留有痕迹。
 *
 * @param root    已应用折叠的**可见树**（须由 `applyCollapse` 产出）
 * @param anchorId 折叠锚点节点 id（null = 不锚定，等价 `layoutFlow`）
 * @param anchorY  该节点折叠前的 y；用它作为平移目标
 *
 * @see applyCollapse 可见树的产出方
 */
export function layoutFlowAnchored(
  root: MindNode | null | undefined,
  anchorId: string | null,
  anchorY: number,
): FlowLayout {
  const L = layoutFlowRaw(root)
  if (!anchorId) return L
  const hit = L.nodes.find((n) => n.node.id === anchorId)
  if (!hit) return L
  // 刚体平移：整个画布垂直移动，使锚点回到 anchorY
  const delta = anchorY - hit.y
  if (!delta) return L
  for (const n of L.nodes) n.y += delta
  // 平移可能把顶部节点推到负 y（被 overflow:hidden 裁掉）⇒ 需要补 topPad。
  // 补 pad 会破坏"锚点回原位"，故改为反向收缩：只在**确实出现负值**时，
  // 把画布高度增大、把所有节点下移，同时**记录 pad**供渲染层使用（等同坐标补偿）。
  const minY = L.nodes.reduce((m, n) => Math.min(m, n.y), Infinity)
  const pad = Number.isFinite(minY) && minY < 0 ? -minY : 0
  if (pad) for (const n of L.nodes) n.y += pad
  const actualH = L.nodes.reduce((m, n) => Math.max(m, n.y + n.h), 0)
  return {
    nodes: L.nodes,
    width: L.width,
    height: Math.max(L.height + delta + pad, actualH),
    // 渲染层需把这个 pad 叠加到 pan.y 上，才能让锚点真正回到屏幕原位
    anchorPad: pad,
  }
}

/** `layoutFlowAnchored` 的原始实现（不含锚点平移） */
function layoutFlowRaw(root: MindNode | null | undefined): FlowLayout {
  const nodes: FlowLayoutNode[] = []
  if (!root) return { nodes, width: 0, height: 0 }

  const { nodeWidth, gapY, gapX } = FLOW_LAYOUT
  /** 当前已占用的行位（每个叶子/无子节点占 1 行） */
  let rowCursor = 0
  let maxDepth = 0

  /**
   * 递归布局：返回该子树的"垂直中心"。
   *
   * 关键点：**先布局子树、再定自己的 y** —— 这样父节点的 y 是子树的中心，
   * 连线从上到下依次展开（与用户画的形态一致）。
   */
  const walk = (n: MindNode, depth: number, parentId: string): number => {
    maxDepth = Math.max(maxDepth, depth)
    const h = flowNodeHeight(n)
    const x = depth * (nodeWidth + gapX)
    const kids = (n.children || []).filter(Boolean)

    let centerY: number
    if (!kids.length) {
      // 叶子：占一个行位
      centerY = rowCursor * (FLOW_LAYOUT.nodeHeight + gapY) + FLOW_LAYOUT.nodeHeight / 2
      rowCursor++
    } else {
      // 有子节点：先递归子节点，再把自己的中心对齐到子节点的中点
      const centers = kids.map((c) => walk(c, depth + 1, n.id))
      centerY = (centers[0] + centers[centers.length - 1]) / 2
    }

    nodes.push({
      node: n,
      x,
      // 中心减半高可能为负：**渲染层只保证左上角非负**是硬约束（负坐标会被视口左上角裁掉），
      // 故整体向下平移 `topPad`（见下方统一校正），此处先按原始值记下 centerY。
      y: centerY - h / 2,
      w: nodeWidth,
      h,
      parentId,
      depth,
    })
    return centerY
  }

  walk(root, 0, '')

  // 统一校正：把最上面的节点顶边拉到 0（多行高的父节点中心可能高于第一个叶子行位，
  // 直接保留会得到负 y → 渲染时被 overflow:hidden 裁掉顶部）。
  // 校正后"父节点居中于子节点"的关系不变（整体平移）。
  const minY = nodes.reduce((m, n) => Math.min(m, n.y), Infinity)
  const shift = Number.isFinite(minY) && minY < 0 ? -minY : 0
  if (shift) for (const n of nodes) n.y += shift

  const width = (maxDepth + 1) * nodeWidth + maxDepth * gapX
  // 高度按**实际占位**取，而不是"行数 × 行高"：带 detail 的节点高 16px（flowNodeHeight），
  // 用行数乘基高会在最后一个节点带 detail 时短一截，导致底部节点被画布裁掉。
  const height = Math.max(1, rowCursor) * (FLOW_LAYOUT.nodeHeight + gapY) - gapY
  const actualH = nodes.reduce((m, n) => Math.max(m, n.y + n.h), 0)
  return { nodes, width, height: Math.max(height, actualH) }
}

/**
 * 连线路径：父节点右边缘 → 子节点左边缘的**正交折线**（先横、再竖、再横）。
 *
 * 为什么不用贝塞尔：流程图的可读性来自"线清清楚楚地连到哪个节点"，
 * 曲线在多层扇出时会糊在一起；正交折线配圆角是工程图的标准做法。
 * 这里返回 SVG path 的 `d`，圆角半径 8px。
 */
export function flowEdgePath(from: FlowLayoutNode, to: FlowLayoutNode, radius = 8): string {
  const x1 = from.x + from.w
  const y1 = from.y + from.h / 2
  const x2 = to.x
  const y2 = to.y + to.h / 2
  const midX = x1 + (x2 - x1) / 2
  // 同一水平线上：直接一条直线（避免圆角退化成一个尖角）
  if (Math.abs(y2 - y1) < 1) return `M ${x1} ${y1} L ${x2} ${y2}`
  const dir = y2 > y1 ? 1 : -1
  const r = Math.min(radius, Math.abs(y2 - y1) / 2, Math.abs(midX - x1))
  return [
    `M ${x1} ${y1}`,
    `L ${midX - r} ${y1}`,
    `Q ${midX} ${y1} ${midX} ${y1 + dir * r}`,
    `L ${midX} ${y2 - dir * r}`,
    `Q ${midX} ${y2} ${midX + r} ${y2}`,
    `L ${x2} ${y2}`,
  ].join(' ')
}

// ============================================================================
// 折叠 / 展开（2026-09-23 新增）：折叠后主线只留统计数
// ============================================================================
//
// 用户诉求："继续完成折叠展开的效果，折叠后主线只显示一共上报了多少个漏洞。"
//
// 为什么做成"生成一个折叠副本"而不是"渲染时跳过子节点"：
//   布局（`layoutFlow`）是拿整棵树算坐标的。若渲染层自己跳过子节点，布局仍按完整树算 →
//   折起来的节点周围会留一大片空白、连线还会指向看不见的节点。
//   因此**必须在布局之前**就把树折好：`applyCollapse` 产出只含可见节点的副本，再交给 `layoutFlow`。
//
// 为什么用"折叠集合"（Set<id>）而不是往节点上写 `collapsed: true`：
//   树是 `computed` 每次重新构建的（事件增长就重建），往节点上写状态会在下一次构建时丢失；
//   而 id 是**按遍历顺序生成的**（`m1`、`m2`…），在"事件只追加"的场景下同一条会话的 id 稳定，
//   故折叠集合能跨重建存续。这不是绝对保证（整个会话被重排时会错位），
//   但错位的后果只是"折叠状态丢了"，不会显示错误数据——可接受的降级。

/**
 * 折叠后的**主线统计**文案（未折叠时不存在此需求，故只在折叠视图里使用）。
 *
 * 取值优先级：节点自带的 `collapseSummary`（构建期算好，如"已上报 3 个漏洞"）
 * → 退化为"共 N 项"（`collapseChildCount`）。**绝不返回空串**：折叠后主线必须有话可说，
 * 否则用户看到一个光秃秃的节点，无从知道折掉了什么。
 */
export function collapsedLabel(n: MindNode): string {
  const sum = String(n.collapseSummary || '').trim()
  if (sum) return sum
  return tt('Wfmm.Label.CollapsedItems', { n: collapseChildCount(n) })
}

/** 折叠时被隐藏的后代节点总数（不含自己） */
export function collapseChildCount(n: MindNode): number {
  const kids = (n.children || []).filter(Boolean)
  return kids.reduce((s, c) => s + 1 + collapseChildCount(c), 0)
}

/**
 * 按"折叠集合"生成**只含可见节点**的树副本（纯函数，不改原树）。
 *
 * 规则：
 *   - 节点 id 在 `collapsed` 里 → 该节点**保留**、其全部后代**丢弃**，并把标签替换为统计数
 *     （`collapsedLabel`），原标签移入 `detail` 以免信息丢失（用户仍能悬停看气泡）；
 *   - 否则递归子节点；**没有任何节点被折叠时返回原树**（引用相等）——
 *     这样未折叠时零开销、且不给 Vue 制造无谓的依赖变化。
 *
 * **一个已修的严重缺陷（2026-09-23，用户实测反馈"一折就再也展不开"）**：
 *   旧实现在末尾这样清理陈旧 id：`if (seen.size !== set.size) { set.clear(); ... }`。
 *   而 `seen` 只在"节点命中折叠"时才 add —— 于是**只要集合里有一个 id 在当前树里找不到
 *   （重建导致 id 错位），整个集合就被清空**；更糟的是 `set` 是调用方传进来的
 *   `ref` 内部那个 Set，被就地清空后 Vue 的响应式**看不到 `set` 本身被替换**
 *   （`ref<Set>` 只在 `.value` 被赋新对象时才触发），组件不会重渲染 ⇒
 *   用户看到的现象就是"折下去之后再也展不开"，且再点也毫无反应。
 *   现在**只从集合里删掉真正陈旧的 id，绝不 clear**：陈旧 id 靠 `known` 判定
 *   （已存在但未命中），`seen` 只用来收集"确实在树里的 id"。
 *
 * **第 3 个参数 `expanded`**（2026-09-23 新增）：用户**显式展开过**的 id 集合。
 *   自动折叠会建议折一大批节点，用户手动点开的必须永久豁免，否则
 *   "展开 → 树下一次重建 → 又被自动折回去"，用户会以为按钮坏了。
 *   命中 `expanded` 的节点即使出现在 `collapsed` 里也保持展开。
 */
export function applyCollapse(
  root: MindNode | null | undefined,
  collapsed: Set<string> | null | undefined,
  expanded?: Set<string> | null,
): MindNode {
  if (!root) return { id: '', label: '', kind: 'result', status: 'info', children: [] }
  const set = collapsed instanceof Set ? collapsed : new Set<string>()
  const keep = expanded instanceof Set ? expanded : new Set<string>()
  /** 树里出现过的全部 id（含未折叠的），用于判定"陈旧 id" */
  const known = new Set<string>()
  /** 真正命中折叠的 id */
  const seen = new Set<string>()

  const walk = (n: MindNode): MindNode => {
    known.add(n.id)
    if (set.has(n.id) && !keep.has(n.id)) {
      seen.add(n.id)
      // 折叠：保留本节点，标签换成统计数，原标签降级为副标题
      return {
        ...n,
        label: collapsedLabel(n),
        detail: n.label,
        // 折叠态下角标改由渲染层按"是否在集合里"判定，这里清掉避免歧义
        collapsible: false,
        children: [],
      }
    }
    const kids = (n.children || []).filter(Boolean)
    if (!kids.length) return n
    const next = kids.map(walk)
    // 子节点全部原样（引用相等）就不必新建对象，减少 Vue 的 diff 工作量
    const changed = next.some((c, i) => c !== kids[i])
    return changed ? { ...n, children: next } : n
  }

  const out = walk(root)
  // 只剔除**陈旧 id**（集合里有、树里没有的）。绝不整集清空——见上方缺陷说明。
  for (const id of [...set]) if (!known.has(id)) set.delete(id)
  return out
}

// ============================================================================
// 自动折叠（2026-09-23 新增）：分支太多/链路太长的节点默认折起
// ============================================================================
//
// 用户诉求："我希望的是那种长节点，或者分支节点非常多的时候自动折叠。"
//
// **一次失败的设计（同日晚些时候被实测打回，务必读）**：
//   第一版判据是"后代总数 ≥12 或子树层数 ≥3"。看着合理，实则**在真实会话里必然误伤**——
//   `代码审计` 阶段节点下面挂着**全部缺陷**（15 条缺陷 ≈ 60 个后代），于是它**永远**命中阈值，
//   一进页面整张图就被折成"启动 → 共 15 条缺陷"**两个节点**（实测复现：62 节点 → 2 节点）。
//   用户的反馈原话是"现在怎么只有一个流程节点了，我上面重构后的这个效果怎么没有了呢"。
//
// **教训**：阈值判据不能只看"绝对数量"，还要看**这个节点在层级里的角色**。
//   阶段节点是"主线骨架"，它的子节点数天然随会话规模线性增长 ⇒ 它**不该**参与"分支多"的判据。
//
// 现行判据（两版合一，都只作用于"非骨架节点"）：
//   a. **宽度**：直接子节点数 ≥ `AUTO_COLLAPSE_WIDTH`(8) —— 同层铺开 8 个以上才叫"分支非常多"；
//   b. **深度**：子树层数 ≥ `AUTO_COLLAPSE_DEPTH`(4) —— 链路长。
// **骨架节点（root / stage / session）永不自动折**：它们是主线的"路"，不是"支"。
// 骨架节点仍可**手动**折叠（右键 / 双击 / 角标都照常工作）。

/** 自动折叠阈值：直接子节点数达到它 → 认为是"分支非常多"的枝 */
export const AUTO_COLLAPSE_WIDTH = 8
/** 自动折叠阈值：子树层数达到它 → 认为是"链路太长"的枝 */
export const AUTO_COLLAPSE_DEPTH = 4

/**
 * 骨架节点类型：**永不自动折叠**。
 *
 * 判据是 `kind` 而不是"层级"——因为 `AI 渗透测试` 阶段与根在同一层的兄弟关系会变，
 * 用 kind 表达"这是主线路标"最稳（也和数据来源一致：stage/session 是"阶段"，其余是"枝"）。
 */
const SKELETON_KINDS: ReadonlySet<string> = new Set(['root', 'stage', 'session', 'result'])

/**
 * 算出"应该自动折叠"的节点 id 集合（纯函数，可在测试里单独验证）。
 *
 * 注意它**不发起折叠**，只给出建议集合；由调用方与用户手动折叠的集合做差集，
 * 以免把用户刚展开的节点又自动折回去（见组件的 `autoCollapsed` 计算属性）。
 */
export function autoCollapseIds(root: MindNode | null | undefined): string[] {
  if (!root) return []
  const out: string[] = []
  const walk = (n: MindNode): void => {
    const kids = (n.children || []).filter(Boolean)
    if (!kids.length) return
    // 骨架节点（主线路标）跳过：它们的子节点数随会话规模线性增长，折了等于把整张图收成一行
    if (!SKELETON_KINDS.has(n.kind)) {
      if (kids.length >= AUTO_COLLAPSE_WIDTH || subtreeDepth(n) >= AUTO_COLLAPSE_DEPTH) out.push(n.id)
    }
    for (const c of kids) walk(c)
  }
  walk(root)
  return out
}

/** 该节点子树的最大层数（叶子 = 0） */
function subtreeDepth(n: MindNode): number {
  const kids = (n.children || []).filter(Boolean)
  if (!kids.length) return 0
  return 1 + Math.max(...kids.map(subtreeDepth))
}
