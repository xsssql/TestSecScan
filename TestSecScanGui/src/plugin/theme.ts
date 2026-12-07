/**
 * 插件主题变量
 *
 * 宿主把一组 --tss-* CSS 变量下发给插件页面（SDK 写入插件 documentElement），
 * 插件 CSS 统一使用这些变量即可跟随全局主题（界面美化），无需也不能改宿主样式。
 *
 * 取值策略：
 * - 优先读宿主 documentElement 上已有的 --tss-* 变量；
 * - 没有时回退到内置默认值（按当前主题基底 light/dark 选对应一套）；
 * - 监听宿主根元素 class/data-theme/style 变化，主动推送 theme:changed 事件。
 *
 * 变量集与 light/dark 取值总表见 src/theme/theme-vars.css；
 * 插件侧消费规范见 plugins/README.md「主题适配」一节。
 */

import { getTheme as getHostTheme, listThemes } from '../theme/themeManager';

/** 规范变量键 -> light 兜底值（与 theme-vars.css 的 :root 一致） */
const THEME_FALLBACKS_LIGHT: Record<string, string> = {
  '--tss-bg': '#f6f8fb',
  '--tss-panel': '#ffffff',
  '--tss-card': '#ffffff',
  '--tss-border': '#e2e8f0',
  '--tss-fg': '#1f2937',
  '--tss-fg-dim': '#64748b',
  '--tss-primary': '#2563eb',
  '--tss-accent': '#0ea5e9',
  '--tss-hover': '#f3f4f6',
  '--tss-menu-bg': '#ffffff',
  '--tss-menu-border': '#d0d7de',
  '--tss-menu-hover': '#f3f4f6',
  '--tss-code-bg': '#f6f8fa',
};

/** 规范变量键 -> dark 兜底值（与 theme-dark.css 的 dark 配色体系一致） */
const THEME_FALLBACKS_DARK: Record<string, string> = {
  '--tss-bg': '#05070d',
  '--tss-panel': '#0a0f1a',
  '--tss-card': '#101828',
  '--tss-border': '#1b2436',
  '--tss-fg': '#d9e2ef',
  '--tss-fg-dim': '#8fa0b8',
  '--tss-primary': '#0ea5e9',
  '--tss-accent': '#22d3ee',
  '--tss-hover': '#131c30',
  '--tss-menu-bg': '#0d1424',
  '--tss-menu-border': '#1b2436',
  '--tss-menu-hover': '#1c2942',
  '--tss-code-bg': '#060a12',
};

/**
 * 历史插件变量名兼容别名（2026-09-27）：
 * 部分存量插件（如 AI 渗透作战室）使用的是这套自创名，SDK 按别名同值下发，
 * 让老插件不改代码也能跟随主题。新插件请一律使用规范名（THEME_FALLBACKS_*）。
 */
const THEME_ALIASES: Record<string, string> = {
  '--tss-page': '--tss-bg',
  '--tss-text': '--tss-fg',
  '--tss-text-secondary': '--tss-fg-dim',
};

/** 当前主题基底是否为暗色（宿主 data-tss-base 标记，内置 dark 或 base=dark 的插件主题） */
function hostBaseIsDark(): boolean {
  if (typeof document === 'undefined') return false;
  const marked = document.documentElement.dataset.tssBase;
  if (marked === 'dark') return true;
  if (marked === 'light') return false;
  const name = getHostTheme();
  if (name === 'dark') return true;
  if (name === 'light') return false;
  const t = listThemes().find((x) => x.name === name);
  return t?.base === 'dark';
}

/** 当前主题模式（'light'|'dark'，随主题基底；SDK/插件用于 color-scheme 与基座样式） */
export function getThemeMode(): 'light' | 'dark' {
  return hostBaseIsDark() ? 'dark' : 'light';
}

/** 读取当前主题 CSS 变量（含历史别名；暗色基底时兜底值取 dark 一套） */
export function getThemeVars(): Record<string, string> {
  const fallbacks = hostBaseIsDark() ? THEME_FALLBACKS_DARK : THEME_FALLBACKS_LIGHT;
  if (typeof document === 'undefined') {
    return { ...fallbacks };
  }
  const styles = getComputedStyle(document.documentElement);
  const vars: Record<string, string> = {};
  for (const key of Object.keys(fallbacks)) {
    const value = styles.getPropertyValue(key).trim();
    vars[key] = value || fallbacks[key];
  }
  for (const [alias, target] of Object.entries(THEME_ALIASES)) {
    vars[alias] = vars[target] || fallbacks[target];
  }
  return vars;
}

let observer: MutationObserver | null = null;

/**
 * 监听宿主主题变化（class / data-theme / style 变更时回调）
 * 幂等：只注册一次。
 */
export function watchThemeChange(cb: () => void): void {
  if (observer || typeof MutationObserver === 'undefined' || typeof document === 'undefined') {
    return;
  }
  observer = new MutationObserver(() => cb());
  observer.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['class', 'data-theme', 'data-tss-base', 'style'],
  });
}

/**
 * 插件主题能力（2026-09-27 升级：命名主题注册框架）
 * - tss.theme.setMode('light'|'dark') → 内置两档快捷切换（原能力保留）；
 * - tss.theme.register({ name, label, base, css }) → 插件注册自定义主题
 *   （css 为以 html[data-theme='<name>'] 为根的完整覆盖规则，参考主题中心插件）；
 * - tss.theme.activate(name) / tss.theme.list() → 激活与列表。
 * 依赖注入避免与 themeManager 循环依赖（pluginHost 初始化时注入）。
 */
let setModeImpl: ((mode: 'light' | 'dark') => void) | null = null;
let activateImpl: ((name: string) => void) | null = null;
let registerImpl: ((t: any) => void) | null = null;
let listImpl: (() => any[]) | null = null;

export function registerThemeCapability(impl: {
  setMode: (mode: 'light' | 'dark') => void;
  activate: (name: string) => void;
  register: (t: any) => void;
  list: () => any[];
}): void {
  setModeImpl = impl.setMode;
  activateImpl = impl.activate;
  registerImpl = impl.register;
  listImpl = impl.list;
}

export function setThemeMode(mode: unknown): { mode: string } {
  const m = String(mode) === 'dark' ? 'dark' : 'light';
  if (!setModeImpl) throw Object.assign(new Error('主题切换能力未初始化'), { code: 'NOT_INITIALIZED' });
  setModeImpl(m);
  return { mode: m };
}

export function activateTheme(name: unknown): { name: string } {
  const n = String(name || '');
  if (!activateImpl) throw Object.assign(new Error('主题切换能力未初始化'), { code: 'NOT_INITIALIZED' });
  activateImpl(n);
  return { name: n };
}

export function registerPluginTheme(t: unknown): { ok: true } {
  if (!registerImpl) throw Object.assign(new Error('主题注册能力未初始化'), { code: 'NOT_INITIALIZED' });
  registerImpl(t);
  return { ok: true };
}

export function listThemes(): any[] {
  if (!listImpl) throw Object.assign(new Error('主题列表能力未初始化'), { code: 'NOT_INITIALIZED' });
  return listImpl();
}
