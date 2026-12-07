/**
 * 代码审计「发现筛选」的值域 + 下推控制器的**协议标签**（2026-09-17）
 *
 * 为什么单独成文件（两重原因）：
 *  1. **协议值不能跟着界面语言走**：控制器 `TestSecController/dispatch/CaResultView.go` 的
 *     `caFilterLabelOf()` 返回**中文标签**（严重/高危/中危/低危/误报/已忽略），并与请求里的
 *     `Filters` 逐项比对（`ca_build_poc_test.go` 正面钉住这组字面量）。GUI 的 `Filters` 因此是
 *     **协议值**，切英文时若原样下推英文枚举，控制器会一条都筛不出来（"界面显示 N 条、
 *     一键只提交 0 条"）。界面展示统一走语言包的 `labelKey`，下推时才在这里翻回协议标签。
 *  2. **i18n 批量替换工具只处理 .vue**：中文协议值放在 .ts 里不会被词表误替换成 `t('key')`。
 *
 * 镜像约束：本文件的 `CA_FILTER_WIRE_LABEL` ↔ `CaResultView.go` 的 `caFilterLabelOf`
 * 必须逐字一致；`CA_LEVEL_FILTER_VALUE` ↔ 该函数的 `levelText` 口径（人工覆盖 LevelOverride 优先）。
 */

/** 筛选值：界面内部统一用它（与 FilterBar 的 option.value 同域） */
export type CaFilterValue = 'critical' | 'high' | 'medium' | 'low' | 'false' | 'ignore'

/** 筛选值 → 下推控制器的协议标签（中文，**禁止翻译**） */
export const CA_FILTER_WIRE_LABEL: Record<string, string> = {
  critical: '严重',
  high: '高危',
  medium: '中危',
  low: '低危',
  false: '误报',
  ignore: '已忽略',
}

/** 等级数字（4/3/2/1）→ 筛选值 */
export const CA_LEVEL_FILTER_VALUE: Record<number, string> = {
  4: 'critical',
  3: 'high',
  2: 'medium',
  1: 'low',
}

/** 筛选值 → 协议标签（未知值原样返回，便于排查自定义选项） */
export function caFilterWireLabel(value: string): string {
  return CA_FILTER_WIRE_LABEL[value] ?? value
}

/** 一批筛选值 → 下推控制器的协议标签数组 */
export function caFilterWireLabels(values: string[]): string[] {
  return values.map(caFilterWireLabel)
}
