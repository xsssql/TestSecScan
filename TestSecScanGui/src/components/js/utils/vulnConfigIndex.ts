/**
 * vulnConfigIndex.ts —— 漏洞配置面板「当前项」索引的收敛规则（2026-10-16）
 *
 * ## 为什么需要它
 * 「请求包配置」「匹配规则 (POC)」两个下拉的选中项是**面板级 ref**（`Vuln_Config_Panel.vue`），
 * 而面板在 `VulnList.vue` 里是 `v-show` **常驻不重建**（没有 `:key`）。切 POC 时只替换
 * `VulnConf` 里的数组，索引却沿用上一个 POC 的值 —— 于是出现用户报的两个现象：
 *
 *   1. 上一个 POC 停在第 3 个请求包（index=2），切到只有 1 个包的新 POC：
 *      下拉框 `:value="2"` 匹配不到任何 option（显示空白），
 *      请求包卡片因为 `safeCurrentRequest = configs[2] || null` 为 null 被 `v-if` **整块隐藏**
 *      —— 界面表现就是"卡片里全是空的"；
 *   2. 匹配规则面板有 `|| list[0]` 兜底所以卡片不空，但下拉框同样空白，
 *      界面所见（下拉空白）与内部实际编辑的规则（第 1 条）不一致，容易改错模板。
 *
 * ## 口径
 *   - 切 POC（`VulnIde` 变化）⇒ 两个下拉都回到**第一项**（用户口径："默认选中第一个"）；
 *   - 同一 POC 内列表长度变化（新增/删除/异步回包）⇒ **只夹取**越界索引，不动合法索引
 *     （新增后索引指向新项是期望行为，不能被复位掉）。
 */

/**
 * 把列表索引收回合法范围：非法/越界/空列表统一回 0（第一项）。
 *
 * 为什么越界回 0 而不是回末项：列表变短时用户预期是"回到开头重新看"，
 * 而不是停在某个他没见过的新位置；且 0 恒存在（空列表时也给 0，由调用方按空数据渲染）。
 */
export function clampListIndex(index: unknown, length: number): number {
  const len = Number(length)
  const n = Number(index)
  if (!Number.isFinite(len) || len <= 0) return 0
  if (!Number.isFinite(n) || n < 0) return 0
  return n >= len ? 0 : Math.floor(n)
}
