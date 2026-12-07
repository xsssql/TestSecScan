/**
 * visibility.ts —— 「面板不可见就别空转」的定时器守卫（纯函数，无 Vue 依赖）—— 2026-10-08 新增
 *
 * 【为什么需要】App.vue 的功能区用 `v-show` 常驻挂载**所有**页签面板（切页不销毁、保留状态），
 * 于是每个面板 `onMounted` 里启动的 `setInterval`（1s 时钟 / 5s 轮询 / 30s 列表刷新…）
 * 在应用启动那一刻就**全部开跑**，并且此后一直跑 —— 哪怕面板被 `display:none` 藏起来：
 *   - 1s 时钟每跳触发一次响应式更新 ⇒ 组件白白重渲染；
 *   - 5s/30s 轮询每跳走一次 IPC + TCP 往返 ⇒ 渲染进程、主进程、控制器全被无谓唤醒。
 * 实测"GUI 一启动 node/electron CPU 就很高"的主因就是这批**后台面板空转**（20+ 面板里
 * 隐藏的占绝大多数）。
 *
 * 【做法】不改任何业务逻辑，只在定时器回调外**加一层可见性判断**：不可见 → 直接返回；
 * 可见 → 原样执行（回调内容与周期完全不变）。这正是项目既有惯例的抽取版 ——
 * 见 `McpConfigPanel.vue` 里 `(root as HTMLElement).offsetParent === null` 的同一判定。
 *
 * 【判定口径】`v-show` 隐藏 ⇒ 元素（或任一祖先）`display:none`：
 *   1. `offsetParent === null` 是常用判据（项目既有写法）；
 *   2. 但 `offsetParent` 对 `position:fixed` 祖先也会是 null ⇒ 再用布局矩形复核
 *      （`getClientRects().length === 0` 才是"真的没有盒"）；
 *   3. **拿不到元素时一律按可见处理** —— 宁可多跑，也不能因为取不到根节点把功能跑丢。
 */

/** 任何可被本模块判定的"类元素"（结构类型，便于单测用普通对象替身） */
export interface ElementLike {
  isConnected?: boolean
  offsetParent?: unknown
  getClientRects?: () => ArrayLike<unknown>
}

/**
 * 元素当前是否处于「不可见」状态（`v-show` 的 `display:none`）。
 *
 * 返回 true 表示调用方应**跳过**本次定时器工作。取不到元素/无法判定时返回 false（按可见处理）。
 */
export function isElementHidden(el: ElementLike | null | undefined): boolean {
  if (!el || typeof el !== 'object') return false
  if (el.isConnected === false) return true
  if (el.offsetParent != null) return false
  // offsetParent 为 null：可能是 display:none，也可能是 position:fixed 祖先/未挂载 —— 用矩形复核
  if (typeof el.getClientRects === 'function') {
    try {
      return el.getClientRects().length === 0
    } catch {
      return false
    }
  }
  return false
}

/**
 * 给定时器回调加可见性守卫：不可见时**不执行**，可见时按原参数原样调用。
 *
 * @param fn        原始回调（语义、返回值、参数都不变）
 * @param resolveEl 惰性解析"该回调所属面板的根元素"；返回 null 时按可见处理
 *
 * 注意：必须**惰性**解析元素（每次调用现取）—— 组件重挂载/元素替换后旧引用会失效。
 */
export function guardVisibleWith<F extends (...args: any[]) => any>(
  fn: F,
  resolveEl: () => ElementLike | null | undefined,
): F {
  const guarded = function (this: unknown, ...args: any[]): unknown {
    if (isElementHidden(resolveEl())) return undefined
    return fn.apply(this, args)
  }
  return guarded as unknown as F
}
