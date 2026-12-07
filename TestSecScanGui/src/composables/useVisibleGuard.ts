/**
 * useVisibleGuard —— 给定时器回调加「面板被 v-show 隐藏时不执行」的守卫（Vue 版入口）—— 2026-10-08 新增
 *
 * 纯判定逻辑在 `@/components/js/utils/visibility`（无 Vue 依赖、可单测）；本文件只负责
 * **解析当前组件的根元素**并把它接到守卫上。
 *
 * 【为什么按组件根元素判定】面板在 App.vue 里被 `<div v-show="selectedTab === N">` 包裹，
 * 切页只是 `display:none`（组件不销毁）。因此"组件根元素有没有盒"就等价于"用户看没看到这个面板"。
 *
 * 【★ 为什么是 `useVisibleGuard()` 在 setup 期取一次、返回 guard】
 * `getCurrentInstance()` 只在 **setup 同步期** 与 **生命周期钩子执行期间** 有值（`injectHook`
 * 的包装里 `setCurrentInstance(target)`）。而 **watch 回调不是** —— 它被调度成 scheduler job，
 * 由 `flushJobs` 里的 `callWithErrorHandling(job, job.i, ...)` 调用，**不会**设置 currentInstance
 * （已核对本仓库 `node_modules/@vue/runtime-core` 源码：`job.i` 只用于错误上报）。
 * 若把 `getCurrentInstance()` 写在 `watch(() => {...})` 内部 ⇒ 恒为 null ⇒ **守卫静默失效**，
 * 表现为"改了工具、CPU 还是高"却没有任何报错。
 * 因此本文件改为：**setup 同步期取一次实例**，返回一个 `guard` 工厂；用 `inst.vnode.el`
 * **每次现取**（重挂载/元素替换自动跟随）。
 *
 * 【安全兜底】拿不到实例、或根不是"单一元素"（Fragment 多根 / Teleport）时，`isElementHidden`
 * 收到 null/undefined ⇒ 按**可见**处理 ⇒ **原样执行**。宁可保持原行为，也不冒"误判隐藏导致功能不跑"的风险。
 *
 * 【用法】
 *   const guardVisible = useVisibleGuard()          // ← 必须在 setup 同步期
 *   pollTimer = window.setInterval(guardVisible(loadRecords), 5000)
 *   tickTimer = window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)
 */
import { getCurrentInstance } from 'vue'
import { guardVisibleWith, type ElementLike } from '@/components/js/utils/visibility'

/** 定时器回调守卫工厂：把回调包一层，所属面板不可见（`display:none`）时跳过本次执行。 */
export type VisibleGuard = <F extends (...args: any[]) => any>(fn: F) => F

/**
 * 取当前组件的可见性守卫工厂。必须在 **setup 同步期** 调用（`<script setup>` 顶层即可）。
 *
 * 拿不到实例时返回一个"原样返回"的工厂（等价于不加守卫，保持原行为）。
 */
export function useVisibleGuard(): VisibleGuard {
  // 只在 setup 期取一次：watch / 异步回调里 getCurrentInstance() 恒为 null（见文件头说明）
  const inst = getCurrentInstance() as any

  return function guardVisible<F extends (...args: any[]) => any>(fn: F): F {
    // 元素每次现取：vnode.el 只是属性读（无 DOM 遍历），且能跟随重挂载后的新元素
    return guardVisibleWith(fn, () => (inst?.vnode?.el ?? null) as ElementLike | null)
  }
}
