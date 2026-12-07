/**
 * 特权扫描策略（内置插件配置>特权扫描策略选项）回显映射（2026-09-12）
 *
 * 背景：勾选的内置 Payload 随 DNSLogPluginConfig.Payloads 保存到控制器并同步所有扫描节点；
 * GUI 重启后需据此恢复勾选状态（此前组件把所有勾选项初始化为 false 且从不恢复，
 * 导致「保存过也重启后全部未选中」）。
 *
 * 规则：保存的 Payload 命中某个内置策略 → 勾选对应项；未命中的归入自定义 Payload（按行拼接）。
 */

export interface StrategyOption {
  name: string
  payload: string
}

export interface RestoreResult {
  strategies: boolean[]
  customPayload: string
}

/**
 * 由已保存的 payload 清单还原勾选状态与自定义内容。
 * @param payloads 控制器下发的 Payloads（DNSLogPluginConfig.Payloads）
 * @param options  内置策略清单（顺序即勾选框顺序）
 * @param currentCustom 当前自定义内容（无未命中项时保留，避免清空用户输入/默认示例）
 */
export function restoreStrategySelection(
  payloads: string[] | undefined,
  options: StrategyOption[],
  currentCustom = ''
): RestoreResult {
  const strategies = options.map(() => false)
  if (!Array.isArray(payloads) || payloads.length === 0) {
    return { strategies, customPayload: currentCustom }
  }
  const remaining = new Set(payloads.map(p => String(p)))
  options.forEach((opt, idx) => {
    if (opt.payload && remaining.has(opt.payload)) {
      strategies[idx] = true
      remaining.delete(opt.payload)
    }
  })
  return {
    strategies,
    // 有未命中项才覆盖自定义（避免用空串清掉默认示例）
    customPayload: remaining.size > 0 ? Array.from(remaining).join('\n') : currentCustom
  }
}
