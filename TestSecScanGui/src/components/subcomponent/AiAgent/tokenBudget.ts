/**
 * tokenBudget.ts —— 「Token 预算/任务」的输入解析与紧凑展示（2026-09-16）
 *
 * 用户诉求（原文要点）：
 *  1. "设置为 0 然后点击保存，过一会就变成 200000，这个 0 不是代表无限制吗" —— 0 被界面改写；
 *  2. "200000 值太小了，默认应该设置 5000w" —— 默认值太小；
 *  3. "token 的单位现在是纯数字的，当很长的时候非常不好看，应该支持那种 w 代表万" —— 展示与输入要支持 w/万。
 *
 * 语义（与控制器 `service.AiConfig`、AiAgent `Session.tokenBudget` 三方一致）：
 *   0   = 不限制（不做 token 熔断）
 *   <0  = 引擎默认（AiAgent defaultTokenBudget）
 *   >0  = 该数值为上限
 *
 * 本模块不依赖 Vue，便于 node:test 直接测。
 */

/** 引擎默认预算（与 AiAgent `Session.go` 的 defaultTokenBudget 一致：5000w） */
export const DEFAULT_TOKEN_BUDGET = 50000000

/** 一个「w」（万）= 10000。中文习惯：5w = 5 万 = 50000 */
export const WAN = 10000

export type TokenBudgetParse = {
  /** 解析出的数值（原样，可为 0 / 负数）；无法解析时返回 null */
  value: number | null
  /** 是否解析失败（供调用方决定是否提示/回退） */
  invalid: boolean
}

/**
 * 解析用户输入的预算文本，**支持 w/万 单位**。
 *
 * 接受的写法（大小写不敏感、允许空格与下划线）：
 *   5000w / 5000W / 5000万 / 5000 万  → 50000000
 *   1.5w                              → 15000（允许小数，四舍五入到整数）
 *   200000 / 200,000 / 200_000        → 200000
 *   0                                 → 0（不限制）
 *   -1                                → -1（引擎默认）
 *   空串                              → invalid
 *
 * 为什么把解析做成纯函数并单独测：用户在数字输入框里敲 "5000w" 是最容易出错的入口
 * （单位忘写、写成 "w5000"、写成 "5kw"、把 "w" 当数字敲进去），
 * 这些都不该静默变成 0 或 NaN 存进配置——那会让"预算"变成一个用户没打算设置的值。
 */
export function parseTokenBudget(input: unknown): TokenBudgetParse {
  if (input === null || input === undefined) return { value: null, invalid: true }
  // 数字直接返回（v-model.number 或已是数值）
  if (typeof input === 'number') {
    return Number.isFinite(input) ? { value: Math.round(input), invalid: false } : { value: null, invalid: true }
  }
  let s = String(input).trim()
  if (s === '') return { value: null, invalid: true }

  // 去掉千分位逗号与下划线（用户从文档/别处粘贴常见）
  s = s.replace(/[,_\s]/g, '')

  // 单位后缀：w/W（万）、万。仅允许出现在末尾。
  let multiplier = 1
  const m = s.match(/^([+-]?\d*\.?\d+)([wW万])$/)
  if (m) {
    multiplier = WAN
    s = m[1]
  }
  // 纯数字（可能带符号）
  if (!/^[+-]?\d*\.?\d+$/.test(s)) return { value: null, invalid: true }
  const n = Number(s)
  if (!Number.isFinite(n)) return { value: null, invalid: true }
  return { value: Math.round(n * multiplier), invalid: false }
}

/**
 * 数值 → 紧凑文本的公共实现（展示与输入框共用，保证两处口径一致）。
 *
 * **只在「正好是整万」时才用 w 形式，否则原样输出数字。**
 *
 * 为什么不做 12345 → "1.23w" 这种"近似紧凑化"：那样会**丢精度**——
 * "1.23w" 回解析得 12300，用户原本的 12345 被悄悄改掉了（本模块单测抓到过这一条）。
 * 预算是个会被执行层拿去做熔断判定的数值，任何静默改写都比"数字长一点"更糟。
 * 用户抱怨的是 50000000 这种**又长又整**的数，整万缩写成 5000w 已完全解决该诉求。
 */
function compactTokenNumber(n: number): string {
  if (n >= WAN && n % WAN === 0) return `${n / WAN}w`
  return String(n)
}

/**
 * 紧凑展示预算：整万用「w」表示，避免一长串数字。
 *
 *   0        → "不限制"
 *   负数     → "默认（5000w）"
 *   50000    → "5w"
 *   50000000 → "5000w"
 *   12345    → "12345"（非整万保持原样，保证不丢精度）
 *   8000     → "8000"（小于 1 万同样原样，避免 "0.8w" 这种反直觉写法）
 */
export function formatTokenBudget(value: unknown): string {
  const { value: n, invalid } = parseTokenBudget(value)
  if (invalid || n === null) return ''
  if (n === 0) return '不限制'
  if (n < 0) return `默认（${DEFAULT_TOKEN_BUDGET / WAN}w）`
  return compactTokenNumber(n)
}

/**
 * 输入框的**可编辑文本**：整万转成带单位文本（用户可直接改），其余原样。
 * 例：50000000 → "5000w"；200000 → "20w"；0 → "0"；-1 → "-1"；12345 → "12345"。
 *
 * 两条约束：
 *  1. **0 与负数不转中文**：输入框要能继续被编辑与解析回数字，中文"不限制"
 *     会让它失去可编辑性（再保存时解析不了）。中文文案只出现在 tooltip/说明里；
 *  2. **必须可往返**：`parse(输入框文本) === 原值`（有单测卡这条），
 *     否则"打开设置页什么都没改就保存"会把预算改掉。
 */
export function tokenBudgetInputText(value: unknown): string {
  const { value: n, invalid } = parseTokenBudget(value)
  if (invalid || n === null) return ''
  return compactTokenNumber(n)
}

/**
 * 保存前的归一化：把输入文本解析成数值。
 * 解析失败时返回 `fallback`（并由调用方决定是否提示），**绝不静默写 0**。
 *
 * 这条很关键：旧的 GUI 收敛逻辑把 `<=0` 一律改写成默认值 200000，
 * 导致用户设 0 保存后界面显示 200000（用户报告的原症状）。
 * 现在 0/负数原样保留，由其自身语义决定行为。
 */
export function normalizeTokenBudgetInput(input: unknown, fallback: number): number {
  const { value, invalid } = parseTokenBudget(input)
  if (invalid || value === null) return fallback
  return value
}

/** 预算的人类可读说明（tooltip 用），与后端语义一一对应 */
export function tokenBudgetHint(): string {
  return `单会话累计 token 上限，超出强制结束以防 LLM 费用失控。单位支持 w（万）：5w = 5 万 = 50000，5000w = 50000000。` +
    `填 0 = 不限制（不熔断，仍受「单阶段超时」约束）；填负数 = 使用引擎默认（${DEFAULT_TOKEN_BUDGET / WAN}w）。`
}
