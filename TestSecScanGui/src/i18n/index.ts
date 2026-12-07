/**
 * src/i18n/index.ts —— 渲染进程 i18n 运行时（2026-09-17 重写）
 *
 * ============================================================================
 * 约定（新增界面文案必须遵守，见 TestSecVulnService/md/CLAUDE.md 3.154）
 * ============================================================================
 * 1. **文案只存在于语言文件**：代码里写 `t('TaskList.Page.Search')`，**不内联中文**；
 *    中文默认值统一写在 `GuiConfig/language/cn.json`（由 `npm run i18n:gen` 生成/校验）。
 * 2. 语言文件位置：`TestSecScanGui/GuiConfig/language/<code>.json`，一个文件一种语言。
 *    **新增语言 = 放一个文件**（如 `ja.json`），菜单会自动出现「日本語」——无需改代码。
 * 3. 键名：`模块.子域.语义`（如 `TaskList.Page.Col.TaskName`、`Common.Confirm`），
 *    与既有文件的「模块名作顶层节」风格一致；同一文案多处使用才抽 `Common.*`。
 * 4. 缺失键的三层兜底（保证**永不把 key 显示给用户**）：
 *    ① 当前语言缺 → 回落 `cn`（`fallbackLocale`，cn 由构建期打包进来，永远齐全）；
 *    ② 运行时从磁盘覆盖（译者改文件即生效，不必重新构建）；
 *    ③ 真缺键时 `missing` 处理器记一条告警（开发期可见），并由 `npm run i18n:check` 在
 *       测试/构建期拦住 —— 所以上线不会出现 key 或空白。
 */

import { createI18n } from 'vue-i18n'
import { setLocaleTranslator, setTranslator } from '@/components/js/utils/i18nText'
// 构建期打包的兜底语言包（保证离线/文件缺失时界面仍可用）
import cnBundled from '../../GuiConfig/language/cn.json'
import enBundled from '../../GuiConfig/language/en.json'

/** 兜底语言：任何语言缺键都回落到它（中文是当前唯一 100% 覆盖的语言） */
export const FALLBACK_LOCALE = 'cn'
/** 默认语言（首次启动 / 配置缺失） */
export const DEFAULT_LOCALE = 'cn'

const bundledMessages: Record<string, unknown> = {
  cn: cnBundled,
  en: enBundled,
}

/** 已告警过的缺失键（避免同一键刷屏） */
const warnedMissing = new Set<string>()

export const i18n = createI18n({
  // legacy:false → 组件里可用 useI18n()（既有 App.vue / 各面板已依赖它；
  // legacy 模式下 useI18n 会直接抛错，故必须显式关闭）
  legacy: false,
  // 模板里允许直接写 $t('X')，不必每个组件都 useI18n
  globalInjection: true,
  locale: DEFAULT_LOCALE,
  fallbackLocale: FALLBACK_LOCALE,
  messages: bundledMessages as Record<string, Record<string, unknown>>,
  // 缺键告警（不返回替换串：兜底交给 fallbackLocale，行为可预期）
  missing: (locale: string, key: string) => {
    const tag = `${locale}:${key}`
    if (!warnedMissing.has(tag)) {
      warnedMissing.add(tag)
      console.warn(`[i18n] 缺失文案键 ${tag}（已回落 ${FALLBACK_LOCALE}）；请补进 GuiConfig/language/*.json`)
    }
  },
  warnHtmlMessage: false,
})

/** 当前生效语言（渲染层与主进程菜单/托盘共用同一 code） */
export function currentLocale(): string {
  return String(i18n.global.locale.value || DEFAULT_LOCALE)
}

/** 语言文件里的 message 树合并进运行时（磁盘内容优先，缺的键保留打包兜底） */
function mergeMessages(lang: string, tree: unknown): void {
  if (!tree || typeof tree !== 'object') return
  i18n.global.mergeLocaleMessage(lang, tree as Record<string, unknown>)
}

/**
 * 从磁盘读语言文件（主进程受限读取 `GuiConfig/language/<code>.json`）。
 * 失败返回 null —— 译者的文件坏了也不该把界面搞白屏，继续用打包兜底。
 */
async function loadFromDisk(lang: string): Promise<unknown | null> {
  try {
    const api = (window as any).api
    if (!api || typeof api.i18nLoad !== 'function') return null
    const tree = await api.i18nLoad(lang)
    return tree || null
  } catch (e: any) {
    console.warn(`[i18n] 读取语言文件失败（${lang}）:`, e?.message || e)
    return null
  }
}

/**
 * 取语言包（2026-09-19）：优先走主进程 `i18n:ensure` —— 它会顺带把本地文件"就绪"
 * （缺失写出内嵌包 / 版本落后合并回写 / 版本一致不动 / 非内置语言不碰），并返回应当渲染的树。
 * 旧 preload 或调用失败时回退 `i18n:load`（只读文件，不做就绪）。
 */
async function loadForRender(lang: string): Promise<unknown | null> {
  try {
    const api = (window as any).api
    if (api && typeof api.i18nEnsure === 'function') {
      const r = await api.i18nEnsure(lang)
      if (r && r.tree) return r.tree
      return null
    }
  } catch (e: any) {
    console.warn(`[i18n] 语言包就绪失败（${lang}），回退只读加载:`, e?.message || e)
  }
  return loadFromDisk(lang)
}

/**
 * 切换语言：先并入磁盘语言包（并完成"内嵌↔本地"就绪），再切 locale。
 * @param lang 语言代码（cn/en/ja/ko/ru/de…）
 */
export async function applyLanguage(lang: string): Promise<string> {
  const code = String(lang || '').trim() || DEFAULT_LOCALE
  mergeMessages(code, await loadForRender(code))
  i18n.global.locale.value = code
  try {
    document.documentElement.lang = code
  } catch { /* 非浏览器环境（测试）忽略 */ }
  return code
}

/**
 * 启动时对齐语言：读主进程持久化的 `config.language` 再套用（此前渲染层恒为默认中文，
 * 用户切成英文后重启会退回中文）。
 */
export async function initI18n(): Promise<string> {
  let persisted = DEFAULT_LOCALE
  try {
    const api = (window as any).api
    if (api && typeof api.i18nCurrent === 'function') {
      persisted = String((await api.i18nCurrent()) || DEFAULT_LOCALE)
    }
  } catch { /* 主进程未就绪时用默认 */ }
  return applyLanguage(persisted)
}

/**
 * 给**非组件模块**（`.ts` 工具，如 `utils/workflowMindmap.ts`）注入翻译器（2026-09-17）：
 * 那些模块拿不到 `useI18n()`，只能走 `utils/i18nText.ts` 的 `tt()`。
 * 注入点放在本模块末尾 —— 只要能 import 到 i18n 运行时，注入就一定发生（入口 `src/main.ts` 会 import 本模块）。
 * 内部读一次 `currentLocale()` 以建立"当前语言"依赖，保证在 computed / 渲染里调用 `tt()` 能随语言切换重译。
 */
setTranslator((key, named) => {
  void currentLocale()
  return (i18n.global as unknown as { t: (k: string, n?: Record<string, unknown>) => string }).t(key, named || {})
})

/**
 * 按**指定语言**取词的翻译器注入（2026-10-11）：供具有"编辑语言"下拉的编辑器使用
 * （目前是「全局扫描过滤规则」，见 `utils/i18nText.ts` 的 `ttIn`）。
 *
 * 两个必须记住的坑（都实测过，见探针结论）：
 *  1. **第二参必须显式传 `{}`** —— vue-i18n 10 里 `t(key, { locale })` 会被当成"具名插值"，
 *     翻译不生效（返回当前语言的文案）；
 *  2. 缺键 / 该语言整包未加载时由 vue-i18n 回落 `fallbackLocale`（cn），故不会显示裸键。
 * 这里**不改动全局 locale** —— 界面语言只由 `applyLanguage()` 改，避免"取一次英文文案把界面切成英文"。
 */
setLocaleTranslator((key, locale, named) => {
  const gc = i18n.global as unknown as {
    t: (k: string, n?: Record<string, unknown>, o?: Record<string, unknown>) => string
  }
  const v = gc.t(key, named || {}, { locale: String(locale || '') || currentLocale() })
  return typeof v === 'string' ? v : ''
})

export default i18n
