/**
 * caTaintLayout.ts —— 污点路径分析页签的布局状态（2026-09-16）
 *
 * 用户要求："污点路径分析里面的代码块和下方的污点路径展示图中间还是没有分隔条，
 * 这个需要可以调整代码块和多路径思维图 car-tp-graph 之间的高度，
 * 并且多路径思维图 car-tp-graph 要支持折叠/展开的那种效果"。
 *
 * 本模块只放**纯逻辑与记忆**（不依赖 Vue），便于 node:test 直接测：
 *   - 代码块高度比例的钳制（拖拽边界）；
 *   - 思维图折叠态的会话级记忆。
 *
 * 为什么折叠态做成**记忆**：用户上一轮明确抱怨过"每选一个漏洞就得来回切换一次非常麻烦"
 * （见 3.114 的子页签记忆）。折叠是同一类"用户偏好"——切到另一条发现时不该弹回展开。
 * 记忆为**模块级**：同一页面的多个审计面板（每任务一个 tab）共享同一份偏好。
 */

/** 代码块最小高度占比（再小就看不到几行代码，失去与思维图对照的意义） */
export const TP_CODE_MIN_RATIO = 0.12
/** 代码块最大高度占比（留出思维图的最小可见区域） */
export const TP_CODE_MAX_RATIO = 0.85
/** 默认占比：与改造前 CSS 的 `height: 38%` 一致，避免升级后布局跳变 */
export const TP_CODE_DEFAULT_RATIO = 0.38

/**
 * 钳制代码块高度占比。
 *
 * 三条边界规则：
 *   1. 非有限数（NaN/Infinity/undefined）→ 默认值。**不能返回 0**：
 *      拖拽时若某帧算出 NaN 而落到 0，代码块会瞬间塌成一条（看起来像界面崩了）。
 *   2. 低于下限 → 下限；高于上限 → 上限。
 *   3. 合法值原样返回（保留精度，避免每帧取整导致拖拽抖动）。
 */
export function clampTpCodeRatio(r: unknown): number {
  // 「缺失」与「数值 0」要分开：`Number(null)` / `Number('')` 都是 0，
  // 若直接走下面对比，null（没传值）会被当成"用户想要 0%"再钳到下限，
  // 得到一个非默认的意外值。缺失按默认处理才是直觉行为。
  if (r === null || r === undefined || r === '') return TP_CODE_DEFAULT_RATIO
  const n = Number(r)
  if (!Number.isFinite(n)) return TP_CODE_DEFAULT_RATIO
  if (n < TP_CODE_MIN_RATIO) return TP_CODE_MIN_RATIO
  if (n > TP_CODE_MAX_RATIO) return TP_CODE_MAX_RATIO
  return n
}

/** 把拖拽位移换算成新的占比（纯函数，便于单测边界） */
export function ratioFromDrag(startRatio: number, deltaY: number, containerH: number): number {
  const h = Number(containerH)
  // 容器高度未知/为 0 时不要动占比（除以 0 会得到 Infinity → 被钳到上限，看起来像"拖一下就跳到底"）
  if (!Number.isFinite(h) || h <= 0) return clampTpCodeRatio(startRatio)
  return clampTpCodeRatio(Number(startRatio) + Number(deltaY) / h)
}

let graphCollapsed = false

export function getTpGraphCollapsed(): boolean {
  return graphCollapsed
}

export function setTpGraphCollapsed(v: unknown): void {
  graphCollapsed = !!v
}

/** 单测用：恢复初始状态 */
export function resetTpGraphCollapsed(): void {
  graphCollapsed = false
}
