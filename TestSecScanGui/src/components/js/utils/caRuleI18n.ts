/**
 * 代码审计规则多语言文本工具（2026-09-27）
 *
 * 审计规则的语言相关文本（规则名称/漏洞描述/修复建议）存储约定（与控制器
 * DbService.CodeAuditRule 的 I18n 列、内置规则包 auditpack/builtin_rules.json 一致）：
 *   · 中文 = **基准语言**，存规则默认列 Name/Description/Solution（控制器"zh 用默认列"约定）；
 *   · 其它语言存规则 I18n JSON：`{name:{en:...},description:{en:...},solution:{en:...}}`，
 *     顶层键=字段（小驼峰），二级键=语言码（与「关于 → 软件语言」同一套语言码）。
 * 展示侧（GUI 列表 / 结果面板 RuleI18n / AiAgent 透传）均按此形状消费。
 *
 * 纯数据工具：不含任何界面文案；未知顶层键原样保留（向前兼容，编辑器保存时不丢字段）。
 */

/** 基准语言码（中文；存默认列，不进 I18n JSON） */
export const CA_BASE_LANG = 'cn'

/** 规则 I18n JSON 的解析形状：顶层键=字段名（name/description/solution），二级键=语言码 */
export type CaRuleI18nMap = Record<string, Record<string, string>>

/** 规则语言相关字段名（顶层键）→ 规则默认列字段名 */
export const CA_I18N_FIELDS: Array<{ key: string; column: 'Name' | 'Description' | 'Solution' }> = [
  { key: 'name', column: 'Name' },
  { key: 'description', column: 'Description' },
  { key: 'solution', column: 'Solution' },
]

/**
 * 解析规则 I18n JSON。任何异常（空串/坏 JSON/结构不符）都回落空对象，
 * 只保留"对象值为 string→string"的顶层键（其余形状丢弃，避免展示侧拿到脏数据）。
 */
export function parseRuleI18n(raw: string | null | undefined): CaRuleI18nMap {
  const out: CaRuleI18nMap = {}
  if (!raw) return out
  try {
    const m = JSON.parse(raw) as unknown
    if (!m || typeof m !== 'object' || Array.isArray(m)) return out
    for (const [field, langs] of Object.entries(m as Record<string, unknown>)) {
      if (!langs || typeof langs !== 'object' || Array.isArray(langs)) continue
      const block: Record<string, string> = {}
      for (const [lang, text] of Object.entries(langs as Record<string, unknown>)) {
        if (typeof text === 'string') block[lang] = text
      }
      out[field] = block
    }
  } catch { /* 坏 JSON 不致命：按无翻译处理 */ }
  return out
}

/**
 * 序列化规则 I18n JSON（编辑器保存时用）：
 * 丢掉空白值 → 丢掉变空的字段块 → 全空时返回空串（等价"无翻译"）。
 * 未知顶层键（非 name/description/solution）原样带出，向前兼容。
 */
export function serializeRuleI18n(map: CaRuleI18nMap | null | undefined): string {
  const out: CaRuleI18nMap = {}
  if (map) {
    for (const [field, langs] of Object.entries(map)) {
      if (!langs || typeof langs !== 'object') continue
      const block: Record<string, string> = {}
      for (const [lang, text] of Object.entries(langs)) {
        if (typeof text === 'string' && text.trim() !== '') block[lang] = text
      }
      if (Object.keys(block).length > 0) out[field] = block
    }
  }
  return Object.keys(out).length > 0 ? JSON.stringify(out) : ''
}

/**
 * 按界面语言取规则文本（展示侧统一入口）：
 * 基准语言（cn）→ 默认列；其它语言 → I18n[field][locale]，未翻译回落默认列。
 */
export function localizedRuleText(
  i18n: CaRuleI18nMap | null | undefined,
  field: string,
  fallback: string,
  locale: string,
): string {
  if (locale !== CA_BASE_LANG && i18n) {
    const v = i18n[field]?.[locale]
    if (v) return v
  }
  return fallback
}
