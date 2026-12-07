/**
 * systemLocale.ts —— 首次启动按**系统语言**选定界面语言（2026-09-22 新增，见 CLAUDE.md 3.266）
 *
 * ============================================================================
 * 需求（用户原话要点）
 * ============================================================================
 * "首次打开的时候获取系统语言，如果系统语言不是中文的，就把语言切换为英文的状态，
 *  并且给各节点发送切换语言的指令。"
 *
 * 为什么只做"首次"：语言是用户可见的偏好，一旦用户手动在「关于 → 软件语言」里选过，
 * 就必须尊重用户的选择，不能再被系统语言覆盖。
 *
 * ============================================================================
 * 两个容易踩的坑
 * ============================================================================
 * 1. **`app.getLocale()` 会被 `--lang` 开关影响**：本程序在 `main.ts` 启动时硬编码了
 *    `app.commandLine.appendSwitch('lang', 'en-US')`（让 Chromium 内置 UI 走英文并关掉翻译条），
 *    于是 `app.getLocale()` 恒返回 en-US —— 拿它判断系统语言永远是"英文"。
 *    故优先用 `app.getPreferredSystemLanguages()`（Electron 22+，**读的是操作系统偏好，不受 --lang 影响**），
 *    取不到才退回 `app.getLocale()`（老版本 Electron / 单元测试）。
 * 2. **老用户升级上来不能被改语言**：旧版本没有 `config.languageDetected` 标记，
 *    若只看"标记不存在"就识别，一个在中文系统上特意选了英文的用户会被强行改回中文。
 *    故再要求"当前保存的语言就是默认值 cn"（说明用户没主动选过别的）才识别 —— 见
 *    `pickFirstLaunchLanguage` 的注释。
 */

/** 中文语言代码（默认语言） */
export const LANG_CN = 'cn'
/** 英文语言代码（非中文系统的目标语言） */
export const LANG_EN = 'en'

/** 系统语言标签是否属于中文：zh / zh-CN / zh-Hans-CN / zh-TW / zh_HK … */
export function isChineseLocale(tag: string): boolean {
  const t: string = String(tag || '').trim().toLowerCase().replace(/_/g, '-')
  return t === 'zh' || t.startsWith('zh-')
}

/**
 * 把系统语言标签映射为软件语言代码。
 *
 * 规则（用户明确）：系统语言是中文 → `cn`；**不是中文 → `en`**
 * （含 ja/ko/ru 等暂时没有语言包的情况，一律英文，而不是"找不到就回落中文"）。
 * `available` 传当前实际存在的语言包代码；`en` 不在其中时退回第一个可用语言（再不行 cn）。
 */
export function mapSystemLocaleToAppLang(tags: string[], available: string[] = []): string {
  const list: string[] = (available || []).filter((x: string) => !!x)
  const has = (code: string): boolean => list.length === 0 || list.includes(code)

  const primary: string = tags && tags.length > 0 ? String(tags[0]) : ''
  if (isChineseLocale(primary)) {
    return has(LANG_CN) ? LANG_CN : (list[0] || LANG_CN)
  }
  if (has(LANG_EN)) return LANG_EN
  return list[0] || LANG_EN
}

/**
 * 取系统语言标签（按优先级）。
 * 传 appLike 而不是直接 import electron：便于单测传入假对象。
 */
export function detectSystemLocaleTags(appLike: any): string[] {
  try {
    const langs: any = typeof appLike?.getPreferredSystemLanguages === 'function'
        ? appLike.getPreferredSystemLanguages()
        : null
    if (Array.isArray(langs) && langs.length > 0) {
      return langs.map((x: any) => String(x))
    }
  } catch {
    /* 老版本 Electron 没有该 API：退回 getLocale */
  }
  try {
    const loc: any = typeof appLike?.getLocale === 'function' ? appLike.getLocale() : ''
    if (loc) return [String(loc)]
  } catch {
    /* ignore */
  }
  return []
}

/**
 * 首次启动的语言决策（纯函数，带单测）。
 *
 * 触发识别的条件（**三条都满足**）：
 *   1. 从未识别过（`config.languageDetected` 不存在）；
 *   2. 当前保存的语言就是默认值 `cn` —— 说明用户没有主动选过别的语言；
 *   3. **确实取到了系统语言标签** —— 取不到就什么都不做。
 *
 * 第 3 条是安全底线：`app.getPreferredSystemLanguages()` 在极老版本/异常环境下可能取不到，
 * 那时若按"没取到 = 非中文"处理，会把中文用户静默切成英文（而且只发生一次、事后很难复盘）。
 * 取不到就沿用已保存的语言，行为与改动前完全一致。
 *
 * 返回 `changed=true` 表示需要把界面语言切到 `code`（调用方负责落盘并通知各节点）。
 */
export function pickFirstLaunchLanguage(
  alreadyDetected: boolean,
  savedLanguage: string,
  systemTags: string[],
  available: string[] = []
): { code: string; changed: boolean } {
  const saved: string = String(savedLanguage || '').trim() || LANG_CN
  if (alreadyDetected) return { code: saved, changed: false }
  if (saved !== LANG_CN) return { code: saved, changed: false }
  if (!hasUsableTag(systemTags)) return { code: saved, changed: false }
  const code: string = mapSystemLocaleToAppLang(systemTags, available)
  return { code, changed: code !== saved }
}

/** 标签列表里是否有非空项（全是空串等价于"没取到"） */
export function hasUsableTag(tags: string[]): boolean {
  return Array.isArray(tags) && tags.some((t: string) => String(t || '').trim() !== '')
}
