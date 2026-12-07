/**
 * 全局主题管理器（2026-09-27 重构：命名主题注册框架）
 *
 * 架构（主题 = 插件携带的数据，宿主只提供框架）：
 * - 内置主题：light（白天，默认）/ dark（黑夜，宿主自带 theme-dark.css）；
 * - 插件主题：第三方插件通过 SDK `tss.theme.register({ name, label, base, css })` 注册，
 *   css 为以 `html[data-theme='<name>']` 为根选择器的完整覆盖规则（自包含，可复制
 *   theme-dark.css 作为起点做自己的配色，如"科技蓝"）——宿主把 CSS 注入 <style>，
 *   激活即生效，**不需要修改任何内置程序**；
 * - 激活：`data-theme='<name>'` + 持久化 localStorage（tss-theme）；
 * - 卸载/停用联动：插件卸载或停用时其主题移除，若正在使用则回退 light；
 * - data-theme 变化自动推送 theme:changed 给所有插件页（既有机制）。
 *
 * 切换入口：系统总览右上角按钮（在全部已注册主题中循环）+ 主题中心插件页。
 */

export type ThemeMode = 'light' | 'dark'
export type ThemeBase = 'light' | 'dark'

const STORAGE_KEY = 'tss-theme'
/**
 * 配置持久化键（2026-09-28 兜底）：主题选择同时写进 GUI 的 config.yaml
 * （`config.Gui.Theme`）。localStorage 是主存储（同步、零延迟，initTheme 靠它避免首帧闪白），
 * 配置文件是**兜底**：清理缓存/换机器/异常退出导致 localStorage 丢失时，重启仍能恢复
 * 用户上次选的主题（用户要求：重启必须保证主题不变，包括后续新增的第三方主题）。
 * 注意 readConfig 侧约定：setYaml 的 key 是**点分路径**，新段写入前会先读回合并。
 */
const CONFIG_KEY = 'config.Gui.Theme'

/** 读兜底配置里的主题名（宿主不支持 config 读写时返回 null） */
async function readConfigTheme(): Promise<string | null> {
  try {
    const v = await (window as any).api?.getYaml?.(CONFIG_KEY, '')
    const s = String(v ?? '').trim()
    return s || null
  } catch { return null }
}

/** 写兜底配置（fire-and-forget，失败不影响主题切换本身） */
function writeConfigTheme(name: string): void {
  try { void (window as any).api?.setYaml?.(CONFIG_KEY, name) } catch { /* 忽略 */ }
}

/** 插件注册的主题 */
export interface PluginTheme {
  name: string          // 唯一键（css 根选择器约定：html[data-theme='<name>']）
  label: string         // 展示名（如「科技蓝」）
  base: ThemeBase       // 基础模式：dark 主题在无覆盖处继承 dark 基础变量
  css: string           // 主题覆盖规则（宿主注入 <style>）
  pluginId: string      // 来源插件（卸载联动）
}

const pluginThemes = new Map<string, PluginTheme>()
const styleEls = new Map<string, HTMLStyleElement>()

/**
 * 应用主题名与暗色基底标记（2026-09-27 新增 data-tss-base）：
 * - data-theme  = 主题名（light / dark / 插件主题名）；
 * - data-tss-base = 'light'|'dark' —— 宿主整套暗色规则（theme-dark.css /
 *   theme-dark-auto.css / 语义变量）都挂在它下面，**插件暗色主题（base='dark'，
 *   如暗夜蓝）激活时同样生效**。此前全部挂在 html[data-theme='dark'] 上，
 *   插件主题下宿主界面仍是白天配色（弹层白底/胶囊丢失/紫色关键字等）。
 */
function applyDataTheme(name: string): void {
  const base: ThemeBase = name === 'dark' ? 'dark'
    : name === 'light' ? 'light'
      : (pluginThemes.get(name)?.base || 'light')
  document.documentElement.dataset.theme = name
  document.documentElement.dataset.tssBase = base
  // 插件主题的基础模式同步到系统观感相关属性（如 color-scheme 由各主题 CSS 自理）
}

/** 读取当前主题名（内置：light/dark；插件主题为其注册名） */
export function getTheme(): string {
  if (typeof document === 'undefined') return 'light'
  return document.documentElement.dataset.theme || 'light'
}

/**
 * 激活主题（内置名或已注册插件主题名；未注册的插件主题回退 light）
 *
 * 2026-09-28：写入是「localStorage（主）+ config.yaml（兜底）」双写；只有**用户/宿主显式
 * 调用**才会走到这里，插件挂载时不得自动调用（否则会顶掉用户已选主题，见 3.x 修复说明）。
 */
export function setTheme(name: string): void {
  if (typeof document === 'undefined') return
  const isBuiltin = name === 'light' || name === 'dark'
  const isRegistered = pluginThemes.has(name)
  if (!isBuiltin && !isRegistered) {
    console.warn('[theme] 主题未注册，回退 light:', name)
    name = 'light'
  }
  // 插件主题的 style 元素：仅激活其主题时启用（disabled 切换，避免反复建节点）
  for (const [n, el] of styleEls) el.disabled = n !== name
  applyDataTheme(name)
  try { localStorage.setItem(STORAGE_KEY, name) } catch { /* localStorage 不可用时忽略 */ }
  writeConfigTheme(name)
  try { (window as any).api?.setNativeTheme?.(pluginThemes.get(name)?.base || (name === 'dark' ? 'dark' : 'light')) } catch { /* 浏览器 dev/宿主不支持时忽略 */ }
}

/** 循环切换：light → dark → 各插件主题 → light（系统总览右上角按钮用） */
export function cycleTheme(): string {
  const order = ['light', 'dark', ...Array.from(pluginThemes.keys())]
  const cur = getTheme()
  const idx = order.indexOf(cur)
  const next = order[(idx + 1) % order.length]
  setTheme(next)
  return next
}

/**
 * 恢复一个"已知主题名"：内置或已注册 → 真正激活；尚未注册的插件主题 → 只挂名字占位，
 * 等插件注册时自动补激活（registerPluginTheme）。**不能**对未注册的插件主题走 setTheme，
 * 否则会回退 light 并把用户的真实选择覆盖掉。
 */
function restoreTheme(name: string): void {
  if (name === 'light' || name === 'dark' || pluginThemes.has(name)) {
    setTheme(name)
  } else {
    document.documentElement.dataset.theme = name
    document.documentElement.dataset.tssBase = 'light'
    // 同步落库：插件注册时按 localStorage 判断"该不该自动激活该主题"（见 registerPluginTheme），
    // 这里不写的话，从 config.yaml 兜底恢复的插件主题永远等不到激活。
    try { localStorage.setItem(STORAGE_KEY, name) } catch { /* ignore */ }
    writeConfigTheme(name)
  }
}

/** 应用启动时调用：恢复上次选择（插件主题在插件注册时自动补激活，见 registerPluginTheme） */
export function initTheme(): void {
  let saved: string | null = null
  try { saved = localStorage.getItem(STORAGE_KEY) } catch { /* ignore */ }
  if (saved) {
    restoreTheme(saved)
    return
  }
  // 没存过：先用默认 light 渲染首帧，**但故意不落库** —— 落库会挡住下面的 config 兜底
  // （兜底逻辑以"localStorage 仍为空"为触发条件）。
  applyDataTheme('light')
  // 兜底（2026-09-28）：localStorage 丢了（清缓存/换机/异常退出）时从 config.yaml 恢复。
  // 异步做，不阻塞首帧。
  void readConfigTheme().then((cfgName) => {
    if (!cfgName) return
    let now: string | null = null
    try { now = localStorage.getItem(STORAGE_KEY) } catch { /* ignore */ }
    if (now) return // 期间用户已经选过了
    restoreTheme(cfgName)
  }).catch(() => { /* 忽略 */ })
}

/** 插件主题注册（幂等：同 name 覆盖更新 CSS） */
export function registerPluginTheme(t: PluginTheme): void {
  if (!t.name || !t.css) throw new Error('主题 name/css 不能为空')
  if (t.name === 'light' || t.name === 'dark') throw new Error('主题名不能与内置主题冲突')
  pluginThemes.set(t.name, { ...t })
  let el = styleEls.get(t.name)
  if (!el) {
    el = document.createElement('style')
    el.setAttribute('data-tss-theme', t.name)
    document.head.appendChild(el)
    styleEls.set(t.name, el)
  }
  el.textContent = t.css
  el.disabled = getTheme() !== t.name
  // 启动恢复：上次会话正在使用该主题 → 自动激活
  let saved: string | null = null
  try { saved = localStorage.getItem(STORAGE_KEY) } catch { /* ignore */ }
  if (saved === t.name && getTheme() !== t.name) setTheme(t.name)
}

/** 插件卸载/停用联动：移除其注册的全部主题，正在使用的回退 light */
export function unregisterPluginThemes(pluginId: string): void {
  for (const [name, t] of Array.from(pluginThemes)) {
    if (t.pluginId !== pluginId) continue
    pluginThemes.delete(name)
    const el = styleEls.get(name)
    if (el) { el.remove(); styleEls.delete(name) }
    if (getTheme() === name) setTheme('light')
  }
}

/** 列出全部可选主题（内置 + 插件），供主题中心页渲染 */
export function listThemes(): Array<{ name: string; label: string; base: ThemeBase; builtin: boolean; pluginId?: string }> {
  return [
    { name: 'light', label: 'light', base: 'light', builtin: true },
    { name: 'dark', label: 'dark', base: 'dark', builtin: true },
    ...Array.from(pluginThemes.values()).map((t) => ({
      name: t.name, label: t.label || t.name, base: t.base, builtin: false, pluginId: t.pluginId,
    })),
  ]
}
