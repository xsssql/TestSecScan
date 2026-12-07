/**
 * 代码审计（初筛）结果去重 + AI 判定标签（2026-09-13）
 *
 * 背景：粗筛引擎对同一处代码可能产出多条同类命中——不同检测变体（如「直接调用」/「污点可达」）
 * 会在同一 文件:行 上各报一条；路径还可能带主机前缀（`127.0.0.1/ping.php` 与 `ping.php`）。
 * 结果面板需要按「规则基准名 + 归一化路径 + 行号」**去重展示**，是否真漏洞交由 AI/人工判定。
 *
 * 本文件为纯函数（带单测），供 CodeAuditResultPanel 使用。
 */

import { tt } from './i18nText.ts'
export interface CaFindingLike {
  Id: string
  RuleIde: string
  RuleName: string
  File: string
  Line: number
  RiskLevel: number
  LevelOverride?: number
  Confidence?: number
  Status?: string
  AiNote?: string
  PocAttempted?: number
  PocVerified?: number
  PocError?: string
}

// AI 验证**执行失败**标记（会话错误/网络错误/token 用完/输出无法解析）：
// 镜像约束——AiAgent `aiAgent/caVerify.go` 的 caVerifyFailPrefix 必须与本值逐字一致。
// 这类发现 Status 仍是 pending，据此前缀与"从未验证"区分，界面显示「AI判定错误」。
export const CA_VERIFY_FAIL_PREFIX = '[AI验证失败] '

export interface CaDedupGroup<T extends CaFindingLike> {
  key: string
  rep: T          // 代表条目（该组内等级最高者）
  rows: T[]       // 组内全部原始发现
  ids: string[]   // 组内全部 Id（标记时对整组生效）
  variants: string[] // 组内不同的规则变体名（去重后）
  count: number
  worstLevel: number
}

// 规则基准名：去掉尾部变体说明（（直接调用）/（污点可达）/「（危险上下文）」等）
export function normRuleBase(name: string): string {
  return String(name || '')
    .replace(/[（(][^（()）]*[)）]\s*$/g, '')
    .trim() || String(name || '')
}

// 审计包内路径归一：统一斜杠、去掉形如主机/IP 的首段前缀（127.0.0.1/、localhost/）
export function normAuditPath(p: string): string {
  const segs = String(p || '').replace(/\\/g, '/').split('/').filter(Boolean)
  if (segs.length > 1) {
    const head = segs[0].toLowerCase()
    const isHost = /^(\d{1,3}\.){3}\d{1,3}$/.test(head) || head === 'localhost'
    if (isHost) segs.shift()
  }
  return segs.join('/')
}

// 去重键：规则基准名 + 归一化路径 + 行号
export function caDedupKey(f: CaFindingLike): string {
  return normRuleBase(f.RuleName) + '|' + normAuditPath(f.File) + '|' + f.Line
}

// 生效等级：人工覆盖优先
export function effLevelOf(f: CaFindingLike): number {
  return f.LevelOverride && f.LevelOverride >= 1 ? f.LevelOverride : f.RiskLevel
}

// 按去重键聚合；组内取等级最高者为代表，保留全部 Id 与变体名；按等级降序、同级按命中数降序
export function dedupCaFindings<T extends CaFindingLike>(rows: T[]): CaDedupGroup<T>[] {
  const map = new Map<string, CaDedupGroup<T>>()
  for (const f of rows || []) {
    if (!f) continue
    const key = caDedupKey(f)
    let g = map.get(key)
    if (!g) {
      g = { key, rep: f, rows: [], ids: [], variants: [], count: 0, worstLevel: 0 }
      map.set(key, g)
    }
    g.rows.push(f)
    g.ids.push(f.Id)
    const base = normRuleBase(f.RuleName)
    if (!g.variants.includes(base)) g.variants.push(base)
    const lv = effLevelOf(f)
    if (lv > g.worstLevel) {
      g.worstLevel = lv
      g.rep = f
    }
    g.count++
  }
  return Array.from(map.values()).sort((a, b) => b.worstLevel - a.worstLevel || b.count - a.count)
}

export interface CaiVerdict { label: string; cls: string }

// 单条发现的 AI 判定标签（由 AI 验证回填的 Status / POC / AiNote 字段推导）
export function aiVerdictOfFinding(f: CaFindingLike): CaiVerdict | null {
  const st = String(f?.Status || '')
  if (st === 'false_positive') return { label: tt('CaDedup.Verdict.FalsePositive'), cls: 'v-fp' }
  // 验证执行失败（会话/网络/token/解析）：未形成结论，区别于"待验证"
  if (String(f?.AiNote || '').startsWith(CA_VERIFY_FAIL_PREFIX)) return { label: 'AI判定错误', cls: 'v-err' }
  if (st === 'confirmed' && f?.PocVerified) return { label: tt('CaDedup.Verdict.PocOk'), cls: 'v-poc' }
  if (f?.PocAttempted && !f?.PocVerified && String(f?.PocError || '') !== '') {
    return { label: tt('CaDedup.Verdict.AiVerifyFailed'), cls: 'v-pocfail' }
  }
  if (st === 'confirmed') return { label: tt('CaDedup.Verdict.Confirmed'), cls: 'v-conf' }
  if (st === 'ignored') return { label: '已忽略', cls: 'v-ign' }
  return null
}

// 判定优先级（越靠前越强）：POC 实测成功 > 判定误报 > 判定为漏洞 > 验证执行失败 > 验证未成功 > 已忽略
const VERDICT_RANK: Record<string, number> = { 'v-poc': 0, 'v-fp': 1, 'v-conf': 2, 'v-err': 3, 'v-pocfail': 4, 'v-ign': 5 }

// 一组（去重后）发现的整体 AI 判定：取优先级最高者；全为待验证时返回 null
export function aiVerdictOfGroup<T extends CaFindingLike>(g: CaDedupGroup<T>): CaiVerdict | null {
  let best: CaiVerdict | null = null
  let bestRank = 99
  for (const f of g?.rows || []) {
    const v = aiVerdictOfFinding(f)
    if (!v) continue
    const r = VERDICT_RANK[v.cls] ?? 99
    if (r < bestRank) { bestRank = r; best = v }
  }
  return best
}

// 多条发现（如某漏洞节点/某文件节点下全部）的整体判定
export function aiVerdictOfFindings<T extends CaFindingLike>(rows: T[]): CaiVerdict | null {
  return aiVerdictOfGroup({
    key: '', rep: rows?.[0] as T, rows: rows || [], ids: [], variants: [], count: (rows || []).length, worstLevel: 0,
  })
}

// ── 聚合节点的判定分布（2026-09-16） ─────────────────────────────────────────
// 背景：二级（漏洞名）/三级（文件）节点是**多条发现的聚合体**，而上方 `aiVerdictOfGroup`
// 一族返回的是**单条**判定（取优先级最高者）。把单条语义的标签挂到聚合体上，
// 只要组内结论不一致就必然说谎——例如「10 条发现里 1 条 POC 成功、9 条失败」会被标成
// 「AI构建POC成功」，用户据此误判整类漏洞的验证情况。
// 正确做法是展示**分布**：每个判定类别各有多少条，而不是取一个代表值。
//
// 计数单位是**去重后的条目**（`CaDedupGroup`，即左侧树与「当前文件发现」列表里的"一条"），
// 与节点上的 `count` 徽标同口径 —— 故各桶条数之和恒等于该节点的 `count`。
// 若改为按原始行（`rows`）计数，同一个去重组内被合并的多个检测变体会被重复计入，
// 与界面显示条数对不上。

/** 待验证（无判定）桶的 cls —— 判定强度排序与相等判断都用它，与语言无关 */
const PENDING_CLS = 'v-pending'

// 简称（树行内空间有限，全称见 tooltip）。全称一律取自 `aiVerdictOfFinding` 的返回值，
// 此处只提供短名，避免两处各写一份全称而漂移。
// 简称刻意压到 2~4 字：树行内 chip 不止一个，且左侧面板默认仅 380px（最小 260px），
// 行内固定元素（缩进/图标/等级徽标/条数）已占去大半宽度，名称是 flex:1 会被挤到省略号。
// 全称一律由 tooltip 兜底，故简称只需"能区分"不必"能解释"。
//
// ⚠️ 必须在**函数内**取文案，不能在模块顶层建映射表（2026-09-19 修复真实缺陷）：
// 原先写的是 `const VERDICT_SHORT = { 'v-poc': tt('…'), 'v-pocfail': tt('…'), … }`。
// 而 `src/main.ts` 的 import 顺序是 `App.vue`（第 2 行）**先于** `./i18n`（第 4 行），
// ESM 深度优先求值 ⇒ 本模块在 `src/i18n/index.ts` 末尾 `setTranslator()` 注入**之前**就被求值，
// 于是 `tt()` 里的翻译器还是 null → **返回 key 本身**并被永久冻结。
// 用户实测 `car-vdist-chip v-pocfail` 显示 `CaDedup.NotSucceeded` / `CaDedup.Verdict.PocShort`
// 正是此因（其余几项当时仍是硬编码中文，所以只有被"翻译过"的这两项露馅）。
// 另外模块级映射表也不会随语言切换重译。改为函数后两个问题一并消失。
function verdictShort(cls: string, fallback: string): string {
  switch (cls) {
    case 'v-poc': return tt('CaDedup.Verdict.PocShort')
    case 'v-pocfail': return tt('CaDedup.NotSucceeded')
    case 'v-fp': return tt('CaDedup.Short.FalsePositive')
    case 'v-conf': return tt('CaDedup.Short.Confirmed')
    case 'v-err': return tt('CaDedup.Short.Error')
    case 'v-ign': return tt('CaDedup.Short.Ignored')
    case 'v-pending': return tt('CaDedup.Short.Pending')
    default: return fallback
  }
}

/** 待验证（无判定）桶的描述——`aiVerdictOfFinding` 对未验证项返回 null，分布里需单列一桶。
 *  同样必须在函数内取文案（原因见 `verdictShort` 上方注释）。 */
function pendingVerdict(): CaiVerdict {
  return { label: tt('CaDedup.Verdict.Pending'), cls: PENDING_CLS }
}

export interface CaVerdictCount {
  label: string  // 全称
  short: string  // 简称（树行内展示）
  cls: string
  count: number
}

/**
 * 聚合节点（一组去重条目）的判定分布，按 `VERDICT_RANK` 强度排序（待验证恒定排最后）。
 *
 * 两条约定：
 * 1. **只返回非空桶**——没有该类判定就不占位。
 * 2. **全是待验证时返回空数组**：此时"分布"退化为 `待验证 N`，与节点上已有的条数徽标重复，
 *    徒增噪声；返回空让调用方（`v-if="dist.length"`）与改造前的"未验证就不显示标签"观感一致。
 *    反之**只要有任一条已判定**，待验证桶也会列出——否则已判定的桶相加对不上节点条数，
 *    等于把未验证的条目藏起来，仍是同一种失真。
 */
export function aiVerdictDistributionOfGroups<T extends CaFindingLike>(groups: CaDedupGroup<T>[]): CaVerdictCount[] {
  const tally = new Map<string, CaVerdictCount>()
  for (const g of groups || []) {
    if (!g) continue
    const v = aiVerdictOfGroup(g) || pendingVerdict()
    let item = tally.get(v.cls)
    if (!item) {
      item = { label: v.label, short: verdictShort(v.cls, v.label), cls: v.cls, count: 0 }
      tally.set(v.cls, item)
    }
    item.count++
  }
  const all = Array.from(tally.values())
  // 纯待验证（或空集）：不展示
  if (!all.some(it => it.cls !== PENDING_CLS)) return []
  // 强度升序 = 优先级降序（VERDICT_RANK 越小越强）；未在表中的（含待验证）排最后
  return all.sort((a, b) => {
    const ra = a.cls === PENDING_CLS ? 99 : (VERDICT_RANK[a.cls] ?? 98)
    const rb = b.cls === PENDING_CLS ? 99 : (VERDICT_RANK[b.cls] ?? 98)
    return ra - rb
  })
}

/** 分布的全称摘要（tooltip 用）：`AI构建POC成功 1 / AI验证未成功 9` */
export function formatVerdictDistribution(dist: CaVerdictCount[]): string {
  return (dist || []).map(d => `${d.label} ${d.count}`).join(' / ')
}

export interface CaVerdictDistView {
  shown: CaVerdictCount[]  // 行内实际渲染的 chip
  moreCats: number         // 被折叠的类别数（0 = 未折叠）
  moreCount: number        // 被折叠类别的条数合计
}

/**
 * 行内展示用：最多渲染 `max` 个 chip，其余折叠成 `+N`。
 *
 * 为什么要折叠：树行固定 28px 高、左侧面板默认 380px（可拖到最小 260px），
 * 行内已排布缩进/图标/等级徽标/名称/条数，塞下 5~7 个 chip 会**溢出到行外**
 * （flex 布局下 `flex:0 0 auto` 的 chip 不会自己换行或截断）。
 * 折叠而非"截断半个 chip"：截断看起来像渲染出错，`+N` 是明确的"还有更多"信号，
 * 且 tooltip 始终给出完整明细，信息不丢。
 * 排序已是强度降序，故折叠掉的一定是最不重要的那几类。
 * `max=2` 是宽度估算的结果（单 chip 约 55~60px，两个 chip ≈ 120px 尚可与名称共存）。
 */
export function capVerdictDistribution(dist: CaVerdictCount[], max = 2): CaVerdictDistView {
  const all = dist || []
  if (all.length <= max) return { shown: all, moreCats: 0, moreCount: 0 }
  const rest = all.slice(max)
  return { shown: all.slice(0, max), moreCats: rest.length, moreCount: rest.reduce((s, d) => s + d.count, 0) }
}

// ── 「AI构建POC」入选判据（2026-09-16） ───────────────────────────────────────
//
// 背景：审计结果树里大量条目**没有任何判定标签**——它们是 AI 从未构建过 POC 验证的发现。
// 右键需要提供「AI构建POC】，让这些"从未试过"的发现直接进入 POC 构建（跳过源码级判定）。
//
// 判据 `PocAttempted` 为假：AiAgent 在**决定要构建**时就会置该标志（即便最终没构造出
// 可执行的 POC），故它精确表达"AI 试过没有"，而不是"成功了没有"。
//
// 与控制器 `dispatch.caFindingNeedsPocBuild` **判据必须逐字一致**：GUI 用它算右键菜单的
// 条数与提示文案，控制器用它做实际筛选。不一致会让用户看到
// "菜单说 12 条、实际只提交 9 条"（控制器侧是权威筛选，GUI 只是预告）。
//
// 另外排除已明确否定的结论（误报 / 忽略）：为它们构建 POC 与既有结论冲突，
// 且用户诉求是"没结论的那些"，不是"被判定过的那些"。
export function needsPocBuild(f: CaFindingLike): boolean {
  if (!f) return false
  if (f.PocAttempted) return false
  const st = String(f.Status || '')
  if (st === 'false_positive' || st === 'ignored') return false
  return true
}

/** 一组（去重后）发现中是否有任一需要构建 POC */
export function groupNeedsPocBuild<T extends CaFindingLike>(g: CaDedupGroup<T>): boolean {
  return (g?.rows || []).some(r => needsPocBuild(r))
}

/** 一组发现里需要构建 POC 的原始行 Id（标记/提交按行，故返回 rows 里的 Id） */
export function pocBuildIdsOfGroup<T extends CaFindingLike>(g: CaDedupGroup<T>): string[] {
  return (g?.rows || []).filter(r => needsPocBuild(r)).map(r => r.Id)
}

// ── 「一键构建 POC」的二次确认与上限预告（2026-09-16） ────────────────────────
//
// 背景（用户要求）："「未验证一键」提交的是当前筛选下的全部未验证发现，需要二次确认。
// 大任务下如果筛选为空，等于全量、可能一次提交上万条（每条 2 次 LLM 调用），
// 如果条目超过 300 条需要判断是否加确认框/条数上限（默认 300 条，0=无限制）"。
//
// 分工（**控制器侧是权威**）：
//   - GUI：按"当前**已加载**的发现"预估条数 → 决定是否弹二次确认 → 把条数与上限告诉用户；
//   - 控制器：按**整轮次**取全量、施加同样筛选、按等级降序截断到上限，再在回执里说明截断条数。
//
// 为什么 GUI 的预估可能与实际不一致：发现列表是**分页加载**的（每页 200 条），
// GUI 只知道已加载部分。故文案措辞用"至少 N 条"，不承诺精确数——真实条数以控制器回执为准。

/** 一键构建 POC 的默认单次上限（与控制器 `auditPocBuildMax` 缺省一致；0=无限制） */
export const POC_BUILD_MAX_DEFAULT = 300

/** 超过多少条才弹二次确认（用户指定 300） */
export const POC_BUILD_CONFIRM_THRESHOLD = 300

/** 每条发现消耗的 LLM 调用次数（构造 POC + 判定结论），用于向用户估算成本 */
export const POC_BUILD_CALLS_PER_FINDING = 2

export interface PocBuildPlan {
  /** 预估提交条数（GUI 侧按已加载发现统计） */
  estimated: number
  /** 生效上限（0=无限制） */
  limit: number
  /** 超出上限的部分（按上限截断的预估条数；0=未被截断） */
  overLimit: number
  /** 是否需要二次确认 */
  needConfirm: boolean
  /** 预估 LLM 调用次数（仅用于提示，非计费） */
  estCalls: number
  /** 二次确认框文案（needConfirm 为真时使用） */
  confirmMessage: string
}

/**
 * 计算"一键构建 POC"的提交计划：是否需要二次确认、预估条数、上限截断与成本提示。
 *
 * 三条规则：
 *  1. **条数为 0** → 不确认（由调用方给"没有可构建的发现"提示）；
 *  2. **条数 > 确认阈值（300）** → 需要二次确认。大任务下一键可能上万条，
 *     每条 2 次 LLM 调用，属"会造成显著开销、且难以撤销"的操作，必须让用户先确认；
 *  3. **上限 > 0 且条数 > 上限** → 确认文案里**同时**告知将被截断，避免用户以为全提交了。
 *
 * 注意阈值与上限是两个独立概念（虽然默认值都是 300）：
 * 阈值决定"要不要问一句"，上限决定"最多提交多少"。上限设 0（无限制）时，
 * 阈值仍然生效——否则用户在"无上限 + 上万条"场景下会毫无提示地一键发出。
 */
export interface PocBuildPlanOptions {
  /** true = 条数是服务端返回的**精确值**（整轮次），文案不再用"约/至少"这类模糊词 */
  exact?: boolean
}

export function planPocBuild(estimated: number, limit: number = POC_BUILD_MAX_DEFAULT,
                             opts: PocBuildPlanOptions = {}): PocBuildPlan {
  const exact = !!opts.exact
  const n = Math.max(0, Math.floor(Number(estimated) || 0))
  const lim = Math.max(0, Math.floor(Number(limit) || 0))
  const overLimit = (lim > 0 && n > lim) ? n - lim : 0
  const effLimit = lim > 0 ? lim : 0
  // 纯文本 + 转义换行符渲染（确认框已设 white-space: pre-line）；不要写 markdown 标记，
  // 消息以 {{ }} 插值渲染，** 会原样显示出来。
  // 精确值不说"约"：用户是拿这个数做决策的，含糊措辞会让人以为系统自己也没数。
  // 两种措辞分开写（而不是插一个''变量），避免"将提交约 120 条"与"将提交500 条"这类空格错位。
  const parts: string[] = [
    exact ? `将提交 ${n} 条「从未构建过 POC」的发现。` : `将提交约 ${n} 条「从未构建过 POC」的发现。`,
  ]
  if (overLimit > 0) {
    const overTxt = exact ? `${overLimit} 条` : `约 ${overLimit} 条`
    parts.push(`单次上限为 ${effLimit} 条，超出部分（${overTxt}）不会提交（按等级从高到低保留前 ${effLimit} 条）。`)
  } else if (effLimit === 0) {
    parts.push(tt('CaDedup.Hint.NoLimit'))
  }
  parts.push(`每条需 ${POC_BUILD_CALLS_PER_FINDING} 次 LLM 调用（构造 POC + 判定），预计约 ${n * POC_BUILD_CALLS_PER_FINDING} 次调用，可能产生较高费用并长时间占用 AiAgent。`)
  parts.push(tt('CaDedup.ConfirmContinue'))
  return {
    estimated: n,
    limit: effLimit,
    overLimit,
    needConfirm: n > POC_BUILD_CONFIRM_THRESHOLD,
    estCalls: n * POC_BUILD_CALLS_PER_FINDING,
    // 用转义换行符连成多行（确认框 white-space: pre-line 会保留换行）
    confirmMessage: parts.join('\n')
  }
}


// ── 「待构建 POC」条数的取值与措辞（2026-09-16） ─────────────────────────────
//
// 背景：GUI 的发现列表是**分页加载**的（每页 200 条），故此前菜单只能显示"至少 N 条"
// （已加载部分的计数）——用户无法确知实际会提交多少，而二次确认的阈值判断也建立在这个下界上
// （首页未达 300 就不会弹确认）。新增 `CountCaPocBuild` 指令后，GUI 可拿到**整轮次的精确值**。
//
// 本函数负责在两份数据之间取舍与措辞，便于单测（组件里只做赋值与请求）。

export interface ResolvedPocBuildCount {
  /** 用于判定的条数（精确值优先，否则已加载下界） */
  count: number
  /** 是否为精确值：true 时界面不该出现"至少/约"字样 */
  exact: boolean
  /** 菜单项文案（不含括号，调用方决定是否加括号） */
  label: string
  /** 是否有可构建项（0 时菜单置灰） */
  hasAny: boolean
}

/**
 * 解析用于展示与判定的条数。
 *
 * 取舍规则：
 *  1. **服务端值优先**（它是整轮次的精确值）；
 *  2. 服务端值不可用（null/undefined/负数/非有限数）→ 回落已加载下界，并用"至少"措辞
 *     **明确告诉用户这是下界**——不要把下界伪装成精确值（那会让用户以为"就这么多"，
 *     而实际提交得更多，二次确认的心理预期就错了）；
 *  3. 两者都为 0 → 显示 0 且 hasAny=false。
 */
export function resolvePocBuildCount(
  serverTotal: number | null | undefined,
  loadedCount: number,
): ResolvedPocBuildCount {
  const loaded = Math.max(0, Math.floor(Number(loadedCount) || 0))
  const sv = Number(serverTotal)
  const serverOK = serverTotal !== null && serverTotal !== undefined && Number.isFinite(sv) && sv >= 0
  if (serverOK) {
    const n = Math.floor(sv)
    return { count: n, exact: true, label: `${n}`, hasAny: n > 0 }
  }
  return { count: loaded, exact: false, label: `至少 ${loaded}`, hasAny: loaded > 0 }
}
