/**
 * vulnJudge.ts —— 漏洞详情「判定规则」区块的数据整形与协议枚举映射（2026-10-16）
 *
 * ## 数据来源
 * 扫描节点在 POC 匹配阶段逐条采集 `VulnerabilityDetail.MatchEvidence`（见 CLAUDE.md 3.671）：
 * 每条匹配规则的规则定义（匹配类型/部位/条件/期望内容/逻辑串接）+ 本次是否成立 +
 * 实际命中到的内容。控制器原样透传（随 scan_vuln_result.JsonText 持久化），GUI 在这里
 * 规整成渲染用结构，供「纯文本」页的「判定规则」区块展示"扫描器凭什么判定这是漏洞"。
 *
 * ## 为什么单独成模块
 * 整形逻辑有真实的"错就静默错"风险（字段名大小写、序号乱序、响应包索引三种语义），
 * 放在 .vue 里没法单测。这里保持**纯函数**：不取文案（文案由组件用 t() 渲染，
 * 符合"i18nText.ts 是 .ts 取文案唯一入口"的约定）。
 */

/** 匹配类型 → 语言包键（未知类型回退显示原始标识符：宁可显示 text 也不显示空白） */
export const JUDGE_MATCH_TYPE_KEYS: Record<string, string> = {
  text: 'VulnDetail.Judge.MatchType.text',
  regex: 'VulnDetail.Judge.MatchType.regex',
  hex: 'VulnDetail.Judge.MatchType.hex',
  status: 'VulnDetail.Judge.MatchType.status',
  expr: 'VulnDetail.Judge.MatchType.expr',
  time: 'VulnDetail.Judge.MatchType.time',
  similarity: 'VulnDetail.Judge.MatchType.similarity',
  oob: 'VulnDetail.Judge.MatchType.oob',
  xss: 'VulnDetail.Judge.MatchType.xss',
}

/** 匹配部位 → 语言包键（与扫描节点 matcher.go 的 matchTarget 枚举一致） */
export const JUDGE_TARGET_KEYS: Record<string, string> = {
  body: 'VulnDetail.Judge.Target.body',
  header: 'VulnDetail.Judge.Target.header',
  status: 'VulnDetail.Judge.Target.status',
  req_url: 'VulnDetail.Judge.Target.req_url',
  all: 'VulnDetail.Judge.Target.all',
  cookie: 'VulnDetail.Judge.Target.cookie',
  title: 'VulnDetail.Judge.Target.title',
  raw_resp: 'VulnDetail.Judge.Target.raw_resp',
}

/** 判定条件 → 语言包键（与扫描节点 matcher.go 的 condition 枚举一致） */export const JUDGE_CONDITION_KEYS: Record<string, string> = {
  contains: 'VulnDetail.Judge.Condition.contains',
  not_contains: 'VulnDetail.Judge.Condition.not_contains',
  equals: 'VulnDetail.Judge.Condition.equals',
  not_equals: 'VulnDetail.Judge.Condition.not_equals',
  starts_with: 'VulnDetail.Judge.Condition.starts_with',
  ends_with: 'VulnDetail.Judge.Condition.ends_with',
  contains_all: 'VulnDetail.Judge.Condition.contains_all',
  contains_any: 'VulnDetail.Judge.Condition.contains_any',
  length_gt: 'VulnDetail.Judge.Condition.length_gt',
  length_lt: 'VulnDetail.Judge.Condition.length_lt',
  length_gte: 'VulnDetail.Judge.Condition.length_gte',
  length_lte: 'VulnDetail.Judge.Condition.length_lte',
  match: 'VulnDetail.Judge.Condition.match',
  not_match: 'VulnDetail.Judge.Condition.not_match',
  gt_baseline: 'VulnDetail.Judge.Condition.gt_baseline',
  lt_baseline: 'VulnDetail.Judge.Condition.lt_baseline',
  // 耗时绝对阈值（2026-10-16 与节点 matcher.go 的 matchTimeThreshold 同步：gt_ms/lt_ms 用
  // "对比值"当固定毫秒阈值，不依赖基线步骤——单步 POC 与"目标本身就有稳定慢接口"的场景）
  gt_ms: 'VulnDetail.Judge.Condition.gt_ms',
  lt_ms: 'VulnDetail.Judge.Condition.lt_ms',
  // 相似度比对（2026-10-22 与节点 matcher.go 的 matchSimilarityEvidence 同步）
  similarity_lt: 'VulnDetail.Judge.Condition.similarity_lt',
  similarity_gt: 'VulnDetail.Judge.Condition.similarity_gt',
  xss: 'VulnDetail.Judge.Condition.xss',
}

/**
 * 模板测试深度 → 语言包键（漏洞详情元信息第二行展示）。
 *
 * 复用「新建/编辑漏洞」表单里的既有词条：同一个枚举值在全系统必须同名
 * （`single-dir` 在表单里叫「目录扫描」，在详情里就不该冒出别的叫法）。
 */
export const JUDGE_DEPTH_LABEL_KEYS: Record<string, string> = {
  'single-domain': 'VulnBasic.Scan.Domain',
  'single-dir': 'VulnBasic.Scan.Directory',
  pack: 'VulnBasic.Label.FullPacketReplace',
}

/** 单条判定规则的渲染形态 */
export interface JudgeRule {
  /** 规则序号（从 1 开始，与模板 MatchRules 顺序一致） */
  index: number
  /** 匹配类型标识符（text/regex/hex/status/expr/time/oob） */
  matchType: string
  /** 匹配部位标识符（body/header/…，expr 等类型可能为空） */
  target: string
  /** 判定条件标识符（contains/equals/…，expr 等类型可能为空） */
  condition: string
  /** 期望内容（渲染后的 Content，可能被扫描节点截断） */
  content: string
  /** 与前一规则的逻辑串接（and/or；第一条为空） */
  logic: string
  /** 目标数据包索引（-100=全部/-1=最后一个/0..n=指定） */
  responseIndex: number
  /** 实际命中的响应包索引（0 基；-1=未命中/无响应包/expr·time·oob） */
  hitResponseIndex: number
  /** 该条规则本次是否成立 */
  hit: boolean
  /** 实际命中到的内容（未命中为空；time/oob 等给观测值） */
  evidence: string
}

/**
 * 规整控制器下发的 MatchEvidence：过滤非法项并按规则序号升序。
 *
 * 为什么必须排序而不是原样渲染：规则链的 and/or 语义**依赖顺序**（第一条是链起点），
 * 若 JSON 顺序被打乱，界面会把 `and` 标在错误的规则上，反而误导判定理解。
 */
export function normalizeMatchEvidence(raw: unknown): JudgeRule[] {
  if (!Array.isArray(raw)) return []
  const out: JudgeRule[] = []
  for (const item of raw) {
    if (!item || typeof item !== 'object') continue
    const r = item as Record<string, unknown>
    const num = Number(r.Index)
    out.push({
      index: Number.isFinite(num) && num > 0 ? Math.floor(num) : out.length + 1,
      matchType: String(r.MatchType ?? '').toLowerCase(),
      target: String(r.Target ?? '').toLowerCase(),
      condition: String(r.Condition ?? '').toLowerCase(),
      content: String(r.Content ?? ''),
      logic: String(r.Logic ?? '').toLowerCase(),
      responseIndex: Number.isFinite(Number(r.ResponseIndex)) ? Math.floor(Number(r.ResponseIndex)) : -1,
      hitResponseIndex: Number.isFinite(Number(r.HitResponseIndex)) ? Math.floor(Number(r.HitResponseIndex)) : -1,
      hit: r.Hit === true,
      evidence: String(r.Evidence ?? ''),
    })
  }
  out.sort((a, b) => a.index - b.index)
  return out
}

/**
 * 响应包索引的展示语义（与扫描节点 selectResponses 的取值约定一致）：
 * -100 = 匹配所有数据包（任意一个命中即可）；-1/其他负数 = 最后一个数据包；0..n = 指定第几个。
 */
export function responseIndexKind(v: unknown): { kind: 'all' | 'last' | 'index'; value: number } {
  const n = Number(v)
  if (n === -100) return { kind: 'all', value: n }
  if (!Number.isFinite(n) || n < 0) return { kind: 'last', value: -1 }
  return { kind: 'index', value: Math.floor(n) }
}

/** HTML 转义（命中片段来自目标响应，必须转义后再交给 v-html） */
export function escapeHtml(s: unknown): string {
  return String(s ?? '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

/** 正则特殊字符转义（关键字来自响应原文，直接进 RegExp 会抛错或误匹配） */
export function escapeRegExp(s: unknown): string {
  return String(s).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/**
 * 命中内容高亮：先转义 HTML，再把命中关键字逐个包 `<mark class="sensitive-hl">`。
 * 关键字在原文里可能多次出现，全部高亮（gi）；关键字为空时返回转义后的原文。
 */
export function highlightKeywords(text: unknown, keywords: unknown): string {
  const src = String(text ?? '')
  if (!src) return ''
  let html = escapeHtml(src)
  const list = Array.isArray(keywords) ? keywords : []
  for (const kw of list) {
    const k = String(kw ?? '')
    if (!k) continue
    const re = new RegExp('(' + escapeRegExp(escapeHtml(k)) + ')', 'gi')
    html = html.replace(re, '<mark class="sensitive-hl">$1</mark>')
  }
  return html
}
