/**
 * Payload 枚举的文本 <-> 数组转换（2026-10-23）
 *
 * 背景：YAML POC 的 `RequestConfigs[].Payloads` 是**字符串数组**，引擎为每条 payload
 * 各跑一趟请求序列，模板里用 `$payload`（或 `PayloadVar` 指定的名字）引用。
 * 早期 GUI 的请求包面板没有这个字段的编辑入口，用户在界面上只看到 `$payload`，
 * 找不到"变量定义"，误以为模板写错了。现在用「一行一条 payload」的多行文本框编辑。
 *
 * 为什么单独抽成纯函数：换行/空行/CRLF/末尾换行的边界很容易写错，
 * 一旦把用户粘贴的 payload 吞掉或凭空多出一条空 payload，扫描请求就会与预期不一致，
 * 且不会报错。这里用 tests/vulnPayloads.test.ts 钉死转换口径。
 */

/** payload 数组 -> 多行文本（非数组按空处理；元素统一转成字符串） */
export function payloadsToText(payloads: unknown): string {
  if (!Array.isArray(payloads)) return ''
  return payloads.map((p) => String(p ?? '')).join('\n')
}

/**
 * 多行文本 -> payload 数组。
 *
 * 规则：
 *  - 空文本 = 无 payload（返回 `[]`，不是 `['']`）；
 *  - 一行一条，**只吃掉末尾那一个换行**（粘贴/输入习惯带来的尾换行），
 *    不吞中间的空行 —— 中间空行代表作者有意保留的"空 payload"；
 *  - 兼容 CRLF（Windows 粘贴）。
 *
 * 已知限制：唯一一条 payload 是空字符串时，文本形态为空串，会被当成"无 payload"；
 * 这种模板极少见，需要时空 payload 可写成 `(空行)` 之外的形式（如让变量名参与构造）。
 */
export function textToPayloads(text: unknown): string[] {
  const s = typeof text === 'string' ? text : String(text ?? '')
  if (s === '') return []
  const lines = s.split(/\r?\n/)
  if (lines.length > 0 && lines[lines.length - 1] === '') lines.pop()
  return lines
}

// ============================================================
// 「引用了 payload 变量却没绑定」判定（与节点引擎的变量作用域同口径）
// ============================================================

/** 与引擎 template.go 的 contextVarPattern 同口径：$varName */
const VAR_REF_RE = /\$([A-Za-z_][A-Za-z0-9_]*)/g
/** 与引擎 additionalParamPattern 同口径：行首 $varName=expr（前导空格不算定义） */
const VAR_DEF_RE = /^\$([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.+)$/
const REQUEST_TEXT_FIELDS = ['Url', 'Headers', 'PostData', 'ExecuteCondition'] as const

function refsOf(text: unknown): string[] {
  const s = typeof text === 'string' ? text : ''
  const out: string[] = []
  for (const m of s.matchAll(VAR_REF_RE)) out.push(m[1])
  return out
}

/**
 * 找出第 index 步（当前正在编辑的步骤）**引用了但尚未绑定**的 payload 变量名；没有则返回空串。
 * 前面步骤的 AdditionalParams 定义会累积进来（引擎上下文跨步骤保留），但前面步骤自身的
 * 未绑定引用不在本次判定范围（用户在看哪一步就提示哪一步）。
 *
 * 只检查 payload 类变量（默认 `payload` + 各步骤 `PayloadVar` 里出现过的名字），
 * 不碰 `$data` / `$filter` 这类 PHP/JS 载荷正文 —— 那些是数据，不是模板变量。
 *
 * 作用域与引擎一致：
 *  - `Payloads` 在**全部步骤之前**绑定（引擎只允许一个步骤声明，这里不重复校验）；
 *  - 步骤的 `AdditionalParams` 先于本步骤的 Url/Headers/PostData/ExecuteCondition；
 *  - 匹配规则不在本函数范围内（那里由 MatchRule.AdditionalParams 自行定义）。
 */
export function findUnboundPayloadRef(steps: unknown, index: number): string {
  const list = Array.isArray(steps) ? (steps as any[]) : []
  const candidates = new Set<string>(['payload'])
  for (const step of list) {
    const name = String(step?.PayloadVar ?? '').trim()
    if (name) candidates.add(name)
  }
  const defined = new Set<string>()
  for (const step of list) {
    if (Array.isArray(step?.Payloads) && step.Payloads.length > 0) {
      defined.add(String(step?.PayloadVar ?? '').trim() || 'payload')
    }
  }

  const unbound = (text: unknown): string => {
    for (const name of refsOf(text)) {
      if (candidates.has(name) && !defined.has(name)) return name
    }
    return ''
  }

  const last = Math.min(Math.max(index, 0), list.length - 1)
  // 先累积前面步骤定义的变量（引擎的上下文跨步骤保留）
  for (let i = 0; i < last; i++) {
    const step = list[i] || {}
    for (const line of String(step.AdditionalParams ?? '').split(/\r?\n/)) {
      const m = VAR_DEF_RE.exec(line)
      if (m) defined.add(m[1])
    }
  }
  // 只判定「当前步骤」自己的引用：用户在编辑哪一步就提示哪一步
  const step = list[last] || {}
  for (const line of String(step.AdditionalParams ?? '').split(/\r?\n/)) {
    const m = VAR_DEF_RE.exec(line)
    if (!m) continue
    const hit = unbound(m[2])
    if (hit) return hit
    defined.add(m[1])
  }
  for (const field of REQUEST_TEXT_FIELDS) {
    const hit = unbound(step[field])
    if (hit) return hit
  }
  return ''
}
