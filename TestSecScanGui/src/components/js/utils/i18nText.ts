/**
 * 非组件模块（`.ts` 工具）取界面文案的唯一入口（2026-09-17）
 *
 * ## 为什么需要它
 * `useI18n()` 只能在**组件 setup** 里调用；`.ts` 工具模块（如 `workflowMindmap.ts`）没有组件上下文，
 * 直接用会抛 "Must be called within a component setup function"。故这里走全局 i18n 实例。
 *
 * ## 为什么用"注入翻译器"而不是直接 `import i18n from '@/i18n'`
 * 两个硬约束（都踩过）：
 *  1. `@/` 是 **Vite 的 alias**，`node --experimental-strip-types`（单测跑法）不认；
 *  2. `src/i18n/index.ts` 静态 import 了 `GuiConfig/language/*.json`，Node ESM 加载 JSON 需要
 *     import attribute —— 单测直接 import 这些 `.ts` 工具时会连锁失败。
 * 故本模块**零静态依赖**：应用启动时由 `src/i18n/index.ts` 调 `setTranslator()` 注入真正的翻译器；
 * 单测里由 `tests/helpers/i18nTest.ts` 注入基于 `cn.json` 的翻译器（这样"中文值"断言仍然成立）。
 * 未注入时 `tt()` 返回 key 本身（可见但不会崩），这也是"漏注入"最容易被发现的形态。
 *
 * ## 响应式
 * 注入的翻译器内部会读一次当前语言（`currentLocale()`），故在 `computed` / 渲染中调用 `tt()` 时
 * 会自动建立对语言的依赖 —— 切语言后这些文案会重译。
 *
 * 用法（批量替换工具对 `.ts` 文件产出的就是这种调用）：
 *   import { tt } from './i18nText.ts'
 *   const label = (k: string) => (k === 'source' ? tt('X.Taint.Source') : tt('X.Taint.Propagate'))
 *
 * 按**指定语言**取词（如编辑器"编辑语言"下拉不受软件语言约束的字段值）用 `ttIn(key, locale)`：
 *   import { ttIn } from './i18nText.ts'
 *   const tl = (k: string) => ttIn(k, editLang.value)   // 必须写在函数内，才会跟随语言切换重算
 */

export type Translator = (key: string, named?: Record<string, unknown>) => string

let translator: Translator | null = null

/** 注入/清除翻译器（应用启动时注入一次；单测里注入 cn 版实现） */
export function setTranslator(fn: Translator | null): void {
  translator = fn
}

/** 取文案：未注入翻译器时返回 key 本身（便于发现漏注入，不抛错也不白屏） */
export function tt(key: string, named?: Record<string, unknown>): string {
  return translator ? translator(key, named) : key
}

/**
 * 按**指定语言**取词的翻译器（2026-10-11 新增，与 `Translator` 同一套注入约定）。
 *
 * ## 与 `tt()` 的区别（别混用）
 * `tt()` 取的是**当前界面语言**的文案（界面本身的语言）；`ttIn()` 取的是**你指定的那种语言**
 * 的文案，且**不改动全局 locale**（这点是硬要求：临时改全局语言会连带触发所有界面重译）。
 *
 * ## 为什么需要它
 * 「全局扫描过滤规则」的编辑器有一个**独立于软件语言**的"编辑语言"下拉（编辑这条规则的
 * 哪一种语言版本）。用户切到 English 时，编辑器里那些**字段值**（分类 / 匹配目标 / 匹配方式 /
 * 命中动作，以及内置规则名称的回落值）也必须按 English 渲染 —— 否则用户会看到
 * 「名称是中文、下拉也是中文」，而同一份数据在规则列表里（跟随软件语言）却是英文。
 *
 * ## 缺键语义
 * 由注入的实现决定（真实实现走 vue-i18n：该语言缺键 → 回落 `fallbackLocale`（cn），
 * 该语言整包未加载 → 同样回落 cn），因此**永远不会把裸键显示给用户**。
 */
export type LocaleTranslator = (key: string, locale: string, named?: Record<string, unknown>) => string

let localeTranslator: LocaleTranslator | null = null

/** 注入/清除按语言取词的翻译器（应用启动时注入一次；单测里注入 cn/en 版实现） */
export function setLocaleTranslator(fn: LocaleTranslator | null): void {
  localeTranslator = fn
}

/**
 * 按指定语言取文案。
 *
 * 未注入（或该语言取到空串）时**回落 `tt()`**：宁可退回当前语言，也不能显示裸键或白屏。
 * 与 `tt()` 一样必须在**函数内**调用（在 computed / 渲染里调用即可随语言切换重算）。
 *
 * @param key    文案键
 * @param locale 目标语言码（`cn` / `en` / …）；空值按当前语言处理
 */
export function ttIn(key: string, locale: string, named?: Record<string, unknown>): string {
  const code = String(locale || '').trim()
  if (code && localeTranslator) {
    const v = localeTranslator(key, code, named)
    if (v) return v
  }
  return tt(key, named)
}
