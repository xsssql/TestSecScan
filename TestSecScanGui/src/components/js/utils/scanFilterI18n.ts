/**
 * 全局扫描过滤规则的多语言名称工具（2026-10-11）
 *
 * 存储形状与「代码审计规则」的 I18n 列**完全同构**，所以解析/序列化直接复用
 * `caRuleI18n.ts`（避免同一套 JSON 形状出现两份实现后各自漂移），本模块只补
 * 过滤规则特有的两点约束：
 *
 *   1. 过滤规则只有「名称」一个语言相关字段（顶层键固定 `name`）；
 *   2. 基准语言是**中文**（存规则默认列 `Name`），其它语言存规则 `I18n` JSON，
 *      语言码与「关于 → 软件语言」同一套（`cn` / `en` / …）。
 *
 * 纯数据工具：不含任何界面文案（界面文案由组件经 `$t()` 现算，切语言后自动重译）。
 */

import {
  CA_BASE_LANG,
  parseRuleI18n,
  serializeRuleI18n,
  type CaRuleI18nMap,
} from './caRuleI18n'

/** 基准语言码（中文；存规则默认列 Name，不进 I18n JSON） */
export const SF_BASE_LANG = CA_BASE_LANG

/** 过滤规则的语言相关字段名（顶层键）——只有名称 */
export const SF_NAME_FIELD = 'name'

/** 规则 I18n JSON 的解析形状：顶层键=字段名，二级键=语言码 */
export type ScanFilterI18nMap = CaRuleI18nMap

/** 解析规则 I18n JSON（异常一律回落空对象，见 caRuleI18n.parseRuleI18n） */
export function parseFilterRuleI18n(raw: string | null | undefined): ScanFilterI18nMap {
  return parseRuleI18n(raw)
}

/** 序列化规则 I18n JSON（丢空白值/变空块；全空返回空串 = 无翻译） */
export function serializeFilterRuleI18n(map: ScanFilterI18nMap | null | undefined): string {
  return serializeRuleI18n(map)
}

/**
 * 取当前语言下的规则名称块（懒创建，供编辑器直接改）。
 * 返回的是 map 内的引用，改它即改了 `map[SF_NAME_FIELD]`。
 */
export function filterRuleNameBlock(
  map: ScanFilterI18nMap,
  field: string = SF_NAME_FIELD,
): Record<string, string> {
  if (!map[field] || typeof map[field] !== 'object') map[field] = {}
  return map[field]
}

/**
 * 按界面语言取规则名称（展示侧统一入口）。
 *
 * 解析顺序：
 *   ① 非基准语言且规则自带该语言翻译 → 用翻译；
 *   ② 规则有显式名称（用户命名 / 覆盖了内置名）→ 用 Name；
 *   ③ 回落 `builtinName`（调用方对内置规则传 `t(NameKey)`，自定义规则传 `Pattern`）。
 *
 * 【为什么基准语言也要能命中 ①】翻译块里可能被人为写入 `cn` 键；此时仍然以
 * 规则默认列 Name 为准（中文=基准语言的存储约定），避免同一份数据出现两个真相。
 *
 * @param i18n        规则 I18n 解析结果
 * @param baseName    规则默认列 Name（基准语言名称）
 * @param builtinName 基准语言回落值（内置规则的语言包渲染结果 / 自定义规则的 Pattern）
 * @param locale      当前界面语言码
 */
export function localizedFilterRuleName(
  i18n: ScanFilterI18nMap | null | undefined,
  baseName: string,
  builtinName: string,
  locale: string,
): string {
  if (locale !== SF_BASE_LANG && i18n) {
    const v = i18n[SF_NAME_FIELD]?.[locale]
    if (v) return v
  }
  return baseName || builtinName
}
