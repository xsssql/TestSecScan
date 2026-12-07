/**
 * 多语言 POC 取值工具（2026-09-27 单文件多语言改造）
 *
 * POC 的语言相关文本（名称/描述/修复建议/受影响产品）存放在 Languages 语言块
 * （键=语言码 cn/en/...），语言无关字段留在顶层。取值回退链与后端一致：
 *   指定语言 → DefaultLanguage（基准语言）→ 任一非空语言（按语言码排序）→ 顶层平面字段
 *
 * 纯数据工具：不含任何界面文案（界面文案由组件经 $t()/tt() 现算，保证切语言后重译）。
 */

/** 单语言文本块（与后端 VulnLangText 结构体字段一一对应） */
export interface VulnLangText {
  Name: string
  Description: string
  Solution: string
  AffectedProducts: string
}

/** 缺省基准语言（与后端 PocLangFallback 一致） */
export const POC_LANG_FALLBACK = 'cn'

/**
 * 语言码 → 语言自名（该语言对自己的称呼）。
 * 与 electron 主进程 i18nMain.ts 的 LANGUAGE_LABELS 同一张表：语言自名是**数据**不是
 * 界面文案（各界面语言下显示相同），故不进语言包（也避免 en 包"不得残留中文"护栏误伤）。
 * 新增语言时在此与主进程表同步补充，未登记的语言码直接显示语言码本身。
 */
export const POC_LANG_LABELS: Record<string, string> = {
  cn: '中文',
  en: 'English',
  'zh-TW': '繁體中文',
  ja: '日本語',
  ko: '한국어',
  ru: 'Русский',
  de: 'Deutsch',
  fr: 'Français',
  es: 'Español',
  'pt-BR': 'Português (Brasil)'
}

/** 取语言的显示名（未登记的语言码原样返回） */
export function pocLangLabel(code: string): string {
  return POC_LANG_LABELS[code] || code
}

function isEmptyText(t: any): boolean {
  return !t || (!t.Name && !t.Description && !t.Solution && !t.AffectedProducts)
}

/** 语言块按语言码排序（与后端 SortedLangCodes 同口径，保证回退结果确定） */
export function sortedLangCodes(languages: Record<string, any> | null | undefined): string[] {
  if (!languages) return []
  return Object.keys(languages).sort()
}

/**
 * 取指定语言的文本块（带回退链）。
 * @param poc  POC 对象（含 Languages/DefaultLanguage/顶层平面字段）
 * @param lang 期望语言码（空=直接按基准语言）
 */
export function resolveVulnText(poc: any, lang: string): VulnLangText {
  const languages = poc?.Languages || {}
  const dl = poc?.DefaultLanguage || POC_LANG_FALLBACK
  if (lang && !isEmptyText(languages[lang])) return { ...languages[lang] }
  if (!isEmptyText(languages[dl])) return { ...languages[dl] }
  for (const code of sortedLangCodes(languages)) {
    if (!isEmptyText(languages[code])) return { ...languages[code] }
  }
  // 兜底：顶层平面字段（旧数据/控制器未回填时的兜底口径）
  return {
    Name: poc?.Name || '',
    Description: poc?.Description || '',
    Solution: poc?.Solution || '',
    AffectedProducts: poc?.AffectedProducts || ''
  }
}

/** 该语言是否有翻译（语言块存在且至少一个字段非空） */
export function isLangTranslated(poc: any, lang: string): boolean {
  const block = poc?.Languages?.[lang]
  return !!block && !!(block.Name || block.Description || block.Solution || block.AffectedProducts)
}

/**
 * 规范化 POC 的多语言字段（对齐后端 NormalizeMultiLang）：
 * DefaultLanguage 缺省 cn；Languages 为空时把顶层平面字段迁入 Languages[基准语言]。
 * 在把列表/详情数据填进编辑表单前调用，保证语言块始终可写。
 */
export function normalizeVulnMultiLang(poc: any): void {
  if (!poc) return
  if (!poc.DefaultLanguage) poc.DefaultLanguage = POC_LANG_FALLBACK
  if (!poc.Languages || typeof poc.Languages !== 'object') poc.Languages = {}
  if (Object.keys(poc.Languages).length === 0) {
    if (poc.Name || poc.Description || poc.Solution || poc.AffectedProducts) {
      poc.Languages[poc.DefaultLanguage] = {
        Name: poc.Name || '',
        Description: poc.Description || '',
        Solution: poc.Solution || '',
        AffectedProducts: poc.AffectedProducts || ''
      }
    }
  }
}
