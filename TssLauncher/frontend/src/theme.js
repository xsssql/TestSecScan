// 主题：跟随系统 / 亮色 / 暗色。真正的基底只有亮、暗两种，写在 html[data-tss-base] 上，
// style.css 据此切换全部 --tss-* 变量。
import { ref, computed, watch } from 'vue'

const MODES = ['system', 'light', 'dark']

function initialMode() {
  try {
    const v = localStorage.getItem('tss-theme')
    return MODES.includes(v) ? v : 'system'
  } catch { return 'system' }
}

// themeMode：用户选择（system | light | dark），持久化在 localStorage.tss-theme
export const themeMode = ref(initialMode())

// systemDark：系统当前是否偏好暗色
export const systemDark = ref(false)
if (typeof window !== 'undefined' && window.matchMedia) {
  const mql = window.matchMedia('(prefers-color-scheme: dark)')
  systemDark.value = mql.matches
  mql.addEventListener('change', (e) => { systemDark.value = e.matches })
}

// baseTheme：实际生效的基底（light | dark）
export const baseTheme = computed(() =>
  themeMode.value === 'system' ? (systemDark.value ? 'dark' : 'light') : themeMode.value)

// 基底变化的订阅者（xterm 等需要按变量重算主题的模块在此登记）
const listeners = new Set()
export function onBaseThemeChange(fn) { listeners.add(fn); return () => listeners.delete(fn) }

watch(baseTheme, (v) => {
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-tss-base', v)
  }
  for (const fn of listeners) { try { fn(v) } catch { /* 单个订阅者出错不影响其它 */ } }
}, { immediate: true })

export function setThemeMode(m) {
  if (!MODES.includes(m)) return
  themeMode.value = m
  try { localStorage.setItem('tss-theme', m) } catch { /* 隐私模式等 */ }
}

// 读一个 CSS 变量的当前值（随主题变化）；给 canvas / xterm 这类不吃 CSS 的地方用。
export function cssVar(name) {
  if (typeof document === 'undefined') return ''
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}
