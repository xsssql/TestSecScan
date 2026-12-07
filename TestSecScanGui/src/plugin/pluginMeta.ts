/**
 * 插件元数据的**按界面语言取名**工具（2026-09-27 新增）
 *
 * 背景（用户报的实际 bug）：插件页签名称此前直接读 manifest.name —— 那是安装时从
 * info.yaml 的 **cn** 名字写死进 plugin.json 的。于是把软件语言从中文切成英文后，
 * 「动态插件」里同一个插件出现两个名字：插件页自己注册的入口（跟随语言）显示英文名，
 * 插件页签（读 manifest.name）仍是中文名，看起来像两个插件。
 *
 * 约定（与四端语言包"文案不得内联在代码里"一致）：插件名/简介是多语言**数据**，
 * 存在 manifest.names / manifest.descriptions 里（安装器从插件包 info.yaml 的
 * languages 块生成），渲染时按当前界面语言取，取不到再回退。
 *
 * 回退顺序（保守，绝不显示空白）：
 *   names[locale] → names.cn → manifest.name → pluginId
 */

/** 语言代码归一：界面语言代码与插件包语言代码同构（cn/en/zh-TW…），非法/空回退 cn */
function normLocale(locale: string | undefined): string {
  const code = String(locale || '').trim()
  return /^[A-Za-z]{2,3}(-[A-Za-z]{2,4})?$/.test(code) ? code : 'cn'
}

/** 从多语言表里取当前语言的值（含 cn 与首个可用项回退） */
function pickLang(map: Record<string, string> | undefined, locale: string | undefined): string {
  if (!map || typeof map !== 'object') return ''
  const loc = normLocale(locale)
  const hit = map[loc]
  if (typeof hit === 'string' && hit.trim()) return hit.trim()
  const cn = map.cn
  if (typeof cn === 'string' && cn.trim()) return cn.trim()
  for (const v of Object.values(map)) {
    if (typeof v === 'string' && v.trim()) return v.trim()
  }
  return ''
}

/**
 * 插件显示名（插件页签 / 插件管理面板 / 任何列表都要走这里）
 * @param manifest 主进程 plugin:list 返回的 manifest（含 names）
 * @param locale   当前界面语言代码
 * @param fallback 兜底名（一般是 pluginId）
 */
export function localizedPluginName(
    manifest: any,
    locale: string | undefined,
    fallback?: string
): string {
  const fromNames = pickLang(manifest?.names, locale)
  if (fromNames) return fromNames
  const plain = String(manifest?.name || '').trim()
  if (plain) return stripInstallPlaceholder(plain, fallback)
  return String(fallback || manifest?.id || '').trim()
}

/**
 * 商店安装器写入的 `name` 是 info.yaml 的 cn 名，正常情况下与 names.cn 一致；
 * 只有老插件包（info.yaml 无 languages 块）才走到平面值。此处不做改写，仅清理空值。
 */
function stripInstallPlaceholder(name: string, fallback?: string): string {
  // 安装器在 info.yaml 取不到名字时会用 uuid 当 name：这种情况等同于"没名字"，用 fallback 更好看
  if (fallback && name === fallback) return fallback
  return name
}

/** 插件简介（同上，用于插件管理面板/详情弹窗） */
export function localizedPluginDescription(manifest: any, locale: string | undefined): string {
  const fromMap = pickLang(manifest?.descriptions, locale)
  if (fromMap) return fromMap
  return String(manifest?.description || '').trim()
}

/**
 * 主进程 plugin:list 的 LoadedPlugin 列表 → 界面用列表（名称已按语言本地化）。
 * 顺序保持不变（App.vue 用下标算页签号 18+N，顺序即下标映射）。
 */
export function toLocalizedPluginList(
    list: any[] | undefined,
    locale: string | undefined
): Array<{ pluginId: string; name: string; description: string }> {
  return (list || []).map((p) => ({
    pluginId: String(p?.pluginId || ''),
    name: localizedPluginName(p?.manifest, locale, p?.pluginId),
    description: localizedPluginDescription(p?.manifest, locale),
  }))
}
