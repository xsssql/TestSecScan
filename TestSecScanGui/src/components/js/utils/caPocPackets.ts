/**
 * caPocPackets.ts —— 审计发现 POC 报文的解析与切换（2026-09-16）
 *
 * 背景（用户反馈）："请求报文和响应报文里面现在好像只能看到 1 个数据包，
 * 如果存在多个数据包应该添加上 <> 上一个、下一个数据包切换的功能"。
 *
 * 根因不在界面（‹ › 切换器早已存在），而在**数据**：多轮 POC 尝试时
 * `PocRequest`/`PocResponse` 等单值字段每轮互相覆盖，最终只剩最后一轮；
 * GUI 期待的 `PocPackets` 数组字段两端**从未声明或写入**。
 * 本轮补上数据链路（AiAgent 逐轮累积 → 控制器落 ca_finding.PocPackets → GUI 解析）。
 *
 * 本模块抽出解析纯函数，让"Go 序列化的 JSON 能否被 GUI 正确读成多条"变成可单测的契约，
 * 而不是只靠界面肉眼看。
 */

/** 一条 POC 报文（界面用；字段小写便于模板直接绑定） */
export interface CaPocPacketView {
  round: number
  method: string
  url: string
  request: string
  response: string
  statusCode: number
  error: string
  /**
   * 报文协议（2026-09-16）：`''`/`'http'` = HTTP 报文；`'tcp'`/`'udp'` = 原始协议 POC 数据
   * （此时 request/response 为 hex 字符串、url 为 `tcp://host:port`）。
   * 供界面在其上提示「TCP/UDP 对应的 POC 数据（Hex）」，与扫描结果页签同口径。
   */
  protocol: string
  /**
   * 危险操作「已构建但未发送」（2026-09-16）：`true` = AI 按审计规则构建了具体 POC 请求，
   * 但为避免目标数据脏写/大量文件写入**未发送**，故 `response` 必然为空，需人工确认后手动发起。
   * 界面据此提示"未发送"，避免用户以为"漏抓了响应"。
   */
  dryRun: boolean
}

/**
 * 解析后端 `PocPackets` 字段为报文数组。
 *
 * 兼容两种键名（**这是必须的**）：控制器/AiAgent 的 Go 结构体用大写 JSON 标签
 * （`Round`/`Method`/`URL`/…，见 `conf.CaPocPacket`），而历史上其它通道曾传小写；
 * 解析时两种都认，避免任一侧改标签就静默解析成空数组。
 *
 * 解析失败 / 空数组 → 返回 `[]`，由调用方回退到单值字段（历史数据只有单报文）。
 */
export function parsePocPackets(raw: unknown): CaPocPacketView[] {
  const s = String(raw ?? '').trim()
  if (!s.startsWith('[')) return []
  let arr: any
  try {
    arr = JSON.parse(s)
  } catch {
    return []
  }
  if (!Array.isArray(arr) || arr.length === 0) return []
  return arr.map((p: any) => ({
    round: Number(p?.Round ?? p?.round ?? 0) || 0,
    method: String(p?.Method ?? p?.method ?? ''),
    url: String(p?.URL ?? p?.Url ?? p?.url ?? ''),
    request: String(p?.Request ?? p?.request ?? ''),
    response: String(p?.Response ?? p?.response ?? ''),
    statusCode: Number(p?.StatusCode ?? p?.statusCode ?? 0) || 0,
    error: String(p?.Error ?? p?.error ?? ''),
    // 协议（2026-09-16）：大小写键名都认；空值归一为 ''（由展示层按 http 兼容处理）
    protocol: String(p?.Protocol ?? p?.protocol ?? '').toLowerCase(),
    // 危险操作未发送标记（2026-09-16）
    dryRun: Boolean(p?.DryRun ?? p?.dryRun ?? false),
  }))
}

/** 单报文回退：把单值字段包装成一条报文（历史数据/旧链路只有单报文） */
export function singlePacketFallback(f: {
  PocRequest?: string; PocResponse?: string; PocMethod?: string; PocUrl?: string
  PocStatusCode?: number; PocError?: string; PocProtocol?: string; PocDryRun?: number
} | null | undefined): CaPocPacketView[] {
  if (!f) return []
  if (!f.PocRequest && !f.PocResponse) return []
  return [{
    round: 0,
    method: f.PocMethod || '',
    url: f.PocUrl || '',
    request: String(f.PocRequest || ''),
    response: String(f.PocResponse || ''),
    statusCode: f.PocStatusCode || 0,
    error: f.PocError || '',
    protocol: String(f.PocProtocol || '').toLowerCase(),
    // 单报文回退：dry-run 由 PocDryRun 标记（无逐轮报文时的历史/单轮路径）
    dryRun: Number(f.PocDryRun || 0) === 1,
  }]
}

/**
 * 发现 → 报文数组：优先多报文，否则回退单报文。
 * 与组件原实现同算法（抽出来只为可测）。
 */
export function packetsOfFinding(f: any): CaPocPacketView[] {
  const multi = parsePocPackets(f?.PocPackets)
  if (multi.length > 0) return multi
  return singlePacketFallback(f)
}

// ── 报文来源的"作用域对齐"（2026-09-16，用户实测反馈） ─────────────────────
//
// 用户反馈："左侧树里的标签写着 POC成功1，既然 POC 是成功的，那就一定有请求报文，
// 没有请求报文怎么认定成功？"
//
// 数据侧核对结论：**这个不变式是成立的**。AiAgent 只在 `verifyFindingWithPoc` 里
// 真实发送 HTTP 请求并拿到响应后，才会写 `PocRequest`/`PocResponse`/`PocPackets`，
// 之后才由 `parsePocJudge` 的判定结果置 `PocVerified`（见 aiAgent/caVerifyPoc.go 的
// 三段顺序：buildPocRequestText → appendPocPacket → verdict.PocVerified = verified）。
// 即：PocVerified=1 ⇒ 必然存在报文。
//
// 矛盾出在**口径**上：列表行 / 树节点上的标签是"**整组**最强判定"
// （`aiVerdictOfGroup` 取组内优先级最高者），而右侧「AI审计结果」讲的是
// **代表条目**（`selectFinding` 取 `g.rep` —— 组内等级最高那条）。
// 于是"组内 A 变体 POC 成功、代表条目 B 未验证"时：
// 行标签写「AI构建POC成功」，点进去却说"该发现尚未做 AI 验证"——
// 而那条**真有报文**的命中（A）在这个面板里根本点不到（列表一行 = 一个去重组，
// `selectFinding` 恒取 rep）。本函数把报文来源对齐到与标签相同的作用域。
//
// 选取顺序：① 选中行自己的报文；② 同组内 PocVerified 的命中（与「POC成功」标签同源）；
// ③ 同组内任一有报文的命中。找不到则返回空，由界面走"暂无报文"分支。
export interface CaPocPacketSource {
  /** 提供报文的发现行（`null` = 整组都没有报文） */
  finding: any | null
  packets: CaPocPacketView[]
  /** true = 报文来自同组**另一条**命中（选中行自身没有），界面必须显式标注来源 */
  fromSibling: boolean
  /** 来源命中描述（`规则名（L行）`，仅 fromSibling 时有值） */
  label: string
}

/** 一条发现是否有报文（多报文或单报文回退任一非空） */
export function hasPocPackets(f: any): boolean {
  return packetsOfFinding(f).length > 0
}

function siblingLabel(f: any): string {
  const name = String(f?.RuleName || f?.RuleIde || '同组命中')
  const line = f?.Line ? `L${f.Line}` : ''
  return line ? `${name}（${line}）` : name
}

/**
 * 选报文来源：`rep` 为当前选中（代表）条目，`siblings` 为**同一去重组**的其它行
 * （`group.rows`，含 rep 自身也无妨——自身命中优先级最高，不会走到它）。
 */
export function pickPocPacketSource(rep: any, siblings?: any[] | null): CaPocPacketSource {
  const empty: CaPocPacketSource = { finding: null, packets: [], fromSibling: false, label: '' }
  if (!rep) return empty
  const own = packetsOfFinding(rep)
  if (own.length) return { finding: rep, packets: own, fromSibling: false, label: '' }

  const rows = (siblings || []).filter((r) => r && r.Id !== rep.Id)
  // ② 优先 PocVerified 的命中：树/行标签写「POC成功」时，报文来源必须与那个标签同源
  const verified = rows.find((r) => Number(r?.PocVerified || 0) === 1 && hasPocPackets(r))
  const pick = verified || rows.find((r) => hasPocPackets(r))
  if (!pick) return empty
  return { finding: pick, packets: packetsOfFinding(pick), fromSibling: true, label: siblingLabel(pick) }
}

// ── 组口径的 POC 状态与"为什么这里没有报文"（2026-09-17，用户实测反馈） ──────
//
// 用户反馈（第二次，同一现象的另一半）：左侧树节点的 chip 写着「POC成功 1 / 未成功 1」，
// 点进 comment.php:L12 那条（「污点可达」变体）后右侧却写"暂无 AI 构建的 POC 报文"。
//
// 真实数据核对（casn-bece83a9 轮次）：
//   - 自动审计按「规则基准名+文件+行」**去重后只验证组内一条代表**（AiAgent
//     `auditDedupRepresentatives`，成本护栏），结论/报文只落在被验证的那条变体上；
//   - comment.php:L9 组：被验证的「直接调用」变体实测成功 → 该组整体标「POC成功」；
//   - comment.php:L12 组：被验证的「直接调用」变体**失败**（"AI 未给出可执行 POC
//     （已尝试 1 轮，额度已用尽）"，无报文）→ 该组整体标「未成功」。
//   故"POC成功 1"与"未成功 1"是**两处不同代码**的结论，与用户点开的那一条无关。
//
// 界面缺陷正在于此：列表行标签是**组口径**（`aiVerdictOfGroup` 取组内最强），
// 而「基本信息」的 POC 结论与空态文案此前是**代表条目口径**（`g.rep`，常常是一个
// 从未被验证的变体行），于是同一条目上出现
// "列表写 AI验证未成功 / 详情写本条自身未做 AI 验证、未构建 POC"——
// 组内那次尝试的真实失败原因明明就在库里的另一行上，界面却只字不提。
//
// 本节的三个纯函数把"POC 状态"统一到**组口径**，并让跨代码位置的成功可被一键跳转
// （跨行**不**复用报文：`pickPocPacketSource` 只在同组内复用，理由见其注释——
// 把 L9 的请求显示在 L12 的标题下，会制造更深一层的误解）。

/** 规则的变体名（取尾部括号：`PHP SQL 注入：mysqli_query（直接调用）` → `直接调用`） */
export function ruleVariantLabel(name: string): string {
  const s = String(name || '')
  const m = s.match(/[（(]([^（()）]*)[)）]\s*$/)
  return m ? m[1].trim() : s
}

/** 一组（同一处代码）的 POC 状态：按组汇总，避免用"代表条目"单行冒领全组的结论 */
export interface CaPocGroupState {
  /** 组内是否有变体被 AI 尝试过构建 POC（含"已构建未发送"） */
  attempted: boolean
  /** 组内是否有变体实测成功 */
  verified: boolean
  /** 被尝试的变体名（多个用 `/` 连接，均为变体名而非全名） */
  attemptedBy: string
  /** 实测成功的变体名（verified 为真时有值） */
  verifiedBy: string
  /** 尝试失败的原因（组内首个非空 PocError；空串=无原因可讲） */
  error: string
  /** 组内是否有任何可展示的报文 */
  hasPackets: boolean
  /** 组内条数（去重前的变体命中数） */
  count: number
  /**
   * 组内是否有条目被 AI 判为真实漏洞（`Status=confirmed`）。
   *
   * 与「是否实测过」是**两件独立的事**（2026-09-20）：审计会话的 ReAct 循环会按提示词
   * 对每条发现回写 `status=confirmed`（源码级判定），这些条目**从未进入 POC 构建**——
   * 自动 POC 阶段只覆盖 `auditAutoPocMinRank` 以上的候选且有上限，且它在 ReAct 循环之前跑。
   * 于是"判成漏洞但一行报文都没有"是正常形态，界面必须把这一点说清楚，
   * 不能让它读起来像"AI 漏了报文"。
   */
  confirmed: boolean
  /**
   * 「没被尝试」的原因（`PocError` 非空但 `PocAttempted=0`）。
   *
   * 典型来源：任务无可用目标（未选流量包且无扫描域名）时，AiAgent 的 `verifyFindingWithPoc`
   * 在目标守卫处**直接返回**——只写 `PocError`（"仅源码级判定"）、不置 `PocAttempted`。
   * 这类原因此前被 `error` 的口径（只看"被尝试过的行"）整段吞掉，界面上只剩一句
   * 「未构建 POC」，用户无从知道为什么。故单列一个字段，让原因一定能显示出来。
   */
  blockedReason: string
}

const EMPTY_GROUP_STATE: CaPocGroupState = {
  attempted: false, verified: false, attemptedBy: '', verifiedBy: '', error: '',
  hasPackets: false, count: 0, confirmed: false, blockedReason: '',
}

/**
 * 汇总一组（同一处代码的全部变体行）的 POC 状态。
 *
 * `siblings` 为空时退化为只看 `rep` 一行（与旧行为一致，保证没有组信息时不会报错）。
 */
export function pocGroupState(rep: any, siblings?: any[] | null): CaPocGroupState {
  const rows = (siblings && siblings.length ? siblings : (rep ? [rep] : [])).filter(Boolean)
  if (!rows.length) return EMPTY_GROUP_STATE
  const variant = (r: any): string => ruleVariantLabel(r?.RuleName || r?.RuleIde || '')
  const names = (list: any[]): string => Array.from(new Set(list.map(variant).filter(Boolean))).join(' / ')
  const attempted = rows.filter(r => Number(r?.PocAttempted || 0) === 1 || hasPocPackets(r))
  const verified = rows.filter(r => Number(r?.PocVerified || 0) === 1)
  const withErr = attempted.find(r => String(r?.PocError || '') !== '')
  // 「没被尝试」的原因（2026-09-20）：只取**没被尝试过**的行上的 PocError，
  // 与上面 error 的口径互补——两者合起来覆盖"试了没成"与"根本没试"两种无报文情形。
  const blocked = rows.find(r => Number(r?.PocAttempted || 0) !== 1 && !hasPocPackets(r) && String(r?.PocError || '') !== '')
  return {
    attempted: attempted.length > 0,
    verified: verified.length > 0,
    attemptedBy: names(attempted),
    verifiedBy: names(verified),
    // 组内没有失败记录（如"已构建未发送"或成功）时给空串，界面据此不渲染错误块
    error: withErr ? String(withErr.PocError) : '',
    hasPackets: rows.some(r => hasPocPackets(r)),
    count: rows.length,
    confirmed: rows.some(r => String(r?.Status || '') === 'confirmed'),
    blockedReason: blocked ? String(blocked.PocError) : '',
  }
}

/** 另一处**真的持有报文**的代码（供空态给出可点击的跳转） */
export interface CaPocElsewhere {
  /** 目标去重组（调用方据此选中该条） */
  group: any
  /** 提供报文的命中行 */
  finding: any
  /** 行号（0=未知） */
  line: number
  /** 变体名（如 `直接调用`） */
  variant: string
}

/**
 * 在同一文件（或同一节点）的**其它去重组**里找一条真有报文的，供"POC 成功的是另一处代码"跳转。
 *
 * 优先取 `PocVerified` 的组——与树上 `POC成功 N` chip 同源，避免把"尝试过但失败"的组
 * 当成 chip 指代的那一条（那样跳过去仍旧没有报文，用户的疑问没被回答）。
 * `excludeKey` 为当前组，必须排除：调用方只在当前组**没有**报文时才用它。
 */
export function findPocPacketsElsewhere(groups: any[] | null | undefined, excludeKey: string): CaPocElsewhere | null {
  const cands = (groups || []).filter(g => g && g.key !== excludeKey && (g.rows || []).some((r: any) => hasPocPackets(r)))
  if (!cands.length) return null
  const pickRow = (g: any): any =>
    (g.rows || []).find((r: any) => Number(r?.PocVerified || 0) === 1 && hasPocPackets(r)) ||
    (g.rows || []).find((r: any) => hasPocPackets(r))
  const best = cands.find(g => (g.rows || []).some((r: any) => Number(r?.PocVerified || 0) === 1)) || cands[0]
  const f = pickRow(best)
  if (!f) return null
  return { group: best, finding: f, line: Number(f.Line || 0) || 0, variant: ruleVariantLabel(f.RuleName || '') }
}

/**
 * 空态文案：**为什么这里没有报文**。
 *
 * 分支优先级（前者更具体，绝不用"本条未验证"掩盖"同组已尝试但失败"）：
 *  1. 本组尝试过且未成功 → 给出真实失败原因 + 被尝试的变体名（答案就是这句，不能省）；
 *  2. 本组已被 AI 判为漏洞（confirmed）却从未实测 → **说明这是源码级判定**（2026-09-20 新增，
 *     见下）；有"没被尝试的原因"时一并给出；
 *  3. 本组从未尝试、但同文件另有一处 POC 成功 → 说清那个 chip 属于**另一处代码**并给出位置；
 *  4. 都没有 → 保持原来的"尚未验证"引导。
 *
 * 每条都点名"哪一条变体"，因为组内多行时"本条"是模糊的：列表标签讲的是整组。
 *
 * 为什么需要第 2 条（2026-09-20 用户实测反馈）：树上标「漏洞」、右侧写「AI判定为漏洞」的条目，
 * 报文页签却是空的，POC 结论写「未构建 POC」——用户据此提问"判成漏洞了，请求报文怎么可能是空的"。
 * 根因是 `Status=confirmed` 由**源码级判定**产生（审计会话的 ReAct 循环按提示词逐条回写），
 * 与"是否实测过"无关；旧文案把它落进第 4 条，说成"该发现尚未做「AI 验证」"，
 * 而 AI 其实已经给出了结论——把"没实测"说成"没验证"，正是用户困惑的来源。
 */
export function pocEmptyReason(opts: {
  rep: any
  siblings?: any[] | null
  /** 同文件里真持有报文的另一处代码（`findPocPacketsElsewhere` 的结果） */
  elsewhere?: CaPocElsewhere | null
  /** 当前发现自身的变体名（用于措辞，空则用"本条"） */
  variantLabel?: string
}): string {
  const st = pocGroupState(opts.rep, opts.siblings)
  const mine = opts.variantLabel ? `「${opts.variantLabel}」变体` : '本条'
  const elsewhereTip = opts.elsewhere
    ? `本文件的「POC成功」标记属于另一处代码${opts.elsewhere.line ? `（L${opts.elsewhere.line}，${opts.elsewhere.variant} 变体）` : ''}，可用上方按钮查看它真实发送的报文。`
    : ''
  if (st.attempted && !st.verified && !st.hasPackets) {
    const reason = st.error ? `原因：${st.error}` : '未记录具体原因（可在「会话过程」页签查看该轮日志）。'
    return `本处代码（同组 ${st.count} 条变体命中）已由 AI 尝试构建 POC，但未验证成功${st.attemptedBy ? `（尝试的是「${st.attemptedBy}」变体）` : ''}。${reason}` +
      (elsewhereTip ? ' ' + elsewhereTip : '')
  }
  // 源码级判定（confirmed）但从未实测：说清"判成漏洞 ≠ 已实测"，并给出拿到报文的办法。
  if (st.confirmed && !st.attempted && !st.hasPackets) {
    const blocked = st.blockedReason ? ` 未执行 POC 的原因：${st.blockedReason}` : ''
    return `本处代码的「漏洞」结论来自 AI 的源码判定（未经 POC 实测），因此没有请求/响应报文——` +
      `判定为漏洞不等于已经实测过。${blocked} ` +
      `需要可复现报文时，可在「基本信息」点「AI 验证」构建并真实发送 POC（需任务有目标 URL）。` +
      (elsewhereTip ? ' ' + elsewhereTip : '')
  }
  if (opts.elsewhere) {
    return `${mine}自身未做 AI 验证——${elsewhereTip}`
  }
  return '该发现尚未做「AI 验证」：可回到「基本信息」点「AI 验证」，或开启设置里的「自动构建代码审计 POC」后重跑审计。'
}

/** 是否显示 ‹ › 切换器：多于 1 条报文时才需要 */
export function showPacketSwitcher(packets: CaPocPacketView[]): boolean {
  return (packets?.length || 0) > 1
}

/**
 * 报文序号的安全钳制（0-based）。
 *
 * 为什么需要：切换**不同发现**时报文条数不同（上一条 3 轮、这一条 1 轮），
 * 沿用旧序号会越界 → 界面显示空报文。组件里已有 watch 兜底，
 * 但取值处再钳一次可保证"无论谁改了 pocIdx 都不会读到越界"。
 */
export function clampPacketIndex(idx: number, total: number): number {
  const n = Math.floor(Number(idx) || 0)
  if (!Number.isFinite(n) || n < 0) return 0
  return total > 0 && n >= total ? 0 : n
}
