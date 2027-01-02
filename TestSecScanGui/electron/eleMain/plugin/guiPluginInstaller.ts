/**
 * 商店 GUI 目标插件 → 外部插件 SDK 安装器（纯逻辑）
 *
 * 商店插件包结构：Plugin/gui/<uuid>/{src,build}
 * 外部插件 SDK 期望：plugins/<uuid>/{plugin.json, index.html, tss-sdk.js 引用, 资源}
 *
 * 本模块把商店包转换成 SDK 可加载的目录内容：
 * - 取 Plugin/gui/<uuid>/build/ 下全部产物（.js/.mjs/.cjs/.json/.yaml/.yml），
 *   平铺复制到插件根目录（build/app.js → 根目录 app.js）；
 * - 生成 index.html 包装页（引入 tss-sdk.js + 首选入口 app.js）；
 * - 生成 plugin.json manifest（id=uuid，名称取 info.yaml languages，权限用默认白名单）。
 *
 * 说明：商店插件不声明 SDK 权限，安装时统一授予“示例级”默认权限，开发者可按需收紧。
 */

import type { ZipFileEntry } from './zipUnpack.ts'

/** 商店 GUI 插件安装后的默认 SDK 权限白名单
 *  ⚠️ 与仓库根 `repack_official_plugins.py` 的 DEFAULT_PERMS **逐项一致**（含顺序）：
 *  本表是「在线安装」路径、repack 是「离线重打包」路径，两条路径产出的 plugin.json 必须相同
 *  （tests/pluginExttoolsSchema.test.ts 有护栏）。漏一项的后果不是报错，而是插件页对应的
 *  SDK 调用被权限层拒绝（真实事故：2026-09-27 repack 漏 aiagent.*；2026-09-28 漏 hostsdns.*，
 *  Hosts/DNS 管理工具页即使渲染成功也调不通 tss.hostsdns）。 */
export const STORE_GUI_DEFAULT_PERMISSIONS = [
  'tcp.*',
  'mounts.register',
  'webtask.sendUrls',
  'aiagent.*', // 2026-09-26：AI 渗透代理能力面（会话/确认/漏洞分析，tss.aiagent）
  'theme.*',
  'task.*',
  'vuln.*',
  'scanResult.*',
  'crypto.*',
  'system.*',
  'replay.*',
  'config.get',
  'pluginConfig.*',
  'ui.*',
  'events.*',
  'hostsdns.*', // 2026-09-28：系统 Hosts/DNS 读写（tss.hostsdns，Hosts/DNS 管理工具）
  'fs.*', // 2026-10-12：插件目录沙箱登记（tss.fs.register/getRegistry —— 插件访问自身插件目录以外的路径必须先登记）
]

/** 打包垃圾文件黑名单（2026-09-26：扩展名白名单取消——白名单永远列不全
 *  （Vue3 插件页的 .html/.css 就曾被过滤导致页面空白），build/ 产物原样平铺，
 *  只排除系统垃圾；真正的安全边界是路径穿越防护 + 插件沙箱，不在扩展名）。 */
const JUNK_PATTERNS = [/^__MACOSX\//i, /(^|\/)\.DS_Store$/i, /(^|\/)Thumbs\.db$/i, /(^|\/)desktop\.ini$/i, /(^|\/)~\$/]

/** 是否打包垃圾文件 */
function isJunkEntry(name: string): boolean {
  return JUNK_PATTERNS.some((re) => re.test(name))
}

/** 安装结果：manifest 与需要写入的文件列表（path 为插件根目录内相对路径） */
export interface GuiPluginInstallResult {
  pluginId: string
  name: string
  entry: string
  files: Array<{ path: string; content: Buffer }>
}

/** 从 info.yaml 文本里提取 languages.cn.name（简化 YAML 解析，够用即可） */
export function extractPluginName(infoYaml: string | undefined, fallback: string): string {
  const langs = extractPluginLanguages(infoYaml)
  return langs.names.cn || Object.values(langs.names)[0] || fallback
}

/** 从 info.yaml 文本提取**顶层**标量键（author / version 等）：只认零缩进的 `key: value`，
 *  languages 块内的同名字段（漏洞 author）不算。 */
function extractPluginTopLevel(infoYaml: string | undefined, key: string): string | undefined {
  if (!infoYaml) return undefined
  const re = new RegExp(`^${key}\\s*:\\s*(.*)$`)
  for (const raw of infoYaml.replace(/\r\n?/g, '\n').split('\n')) {
    const text = raw.trim()
    if (!text || text.startsWith('#')) continue
    if (raw.length - raw.trimStart().length !== 0) continue
    const m = text.match(re)
    if (m) {
      const v = stripYamlScalar(m[1])
      if (v) return v
    }
  }
  return undefined
}

/** 从 info.yaml 文本提取顶层 author（2026-09-28）：此前安装器写死 "TestSecScan Plugin Store"，
 *  与插件包真实作者不一致；改为优先取 info.yaml.author，取不到才回退默认值。 */
export function extractPluginAuthor(infoYaml: string | undefined, fallback: string): string {
  return extractPluginTopLevel(infoYaml, 'author') ?? fallback
}

/** 从 info.yaml 文本提取顶层 version（2027-01-02）：此前 manifest 写死 "1.0.0"，插件页显示的版本
 *  与控制器 info.yaml（真正的版本事实源）对不上，升级插件后版本号也不变。取不到才回退默认值。 */
export function extractPluginVersion(infoYaml: string | undefined, fallback: string): string {
  const v = extractPluginTopLevel(infoYaml, 'version')
  return v && /^\d+\.\d+\.\d+/.test(v) ? v : fallback
}

/** 插件多语言元数据（键=语言代码） */
export interface PluginLangMeta {
  names: Record<string, string>
  descriptions: Record<string, string>
}

/**
 * 从 info.yaml 文本提取**全部语言**的名称/简介（2026-09-27：插件名/简介多语言）。
 *
 * 为什么必须全部语言一起带走：此前只取 cn.name 写进 plugin.json，于是「切到英文后
 * 动态插件里出现一个英文名 + 一个中文名的同一个插件」——GUI 侧（插件页签取自
 * plugin.json）永远中文，而插件页自己注册的入口/商店列表（取 info.yaml.languages）
 * 会跟着英文变，两边各说各话。现在把全语言表随 manifest 一起安装进
 * `plugins/<uuid>/plugin.json`，渲染层按当前界面语言取名，两边同源。
 *
 * 解析规则（与 info.yaml 的缩进约定匹配，容错优先，不引入 YAML 依赖）：
 *   languages:
 *     cn:
 *       name: "外部工具"
 *       description: "……"
 *     en: { ... }
 * 只认「languages 块内、两个缩进层级」的结构；其它内容（details/vuln 等）一律忽略。
 */
export function extractPluginLanguages(infoYaml: string | undefined): PluginLangMeta {
  const out: PluginLangMeta = { names: {}, descriptions: {} }
  if (!infoYaml) return out
  const lines = infoYaml.replace(/\r\n?/g, '\n').split('\n')
  let inLanguages = false
  // 记录 languages 块的基准缩进（第一行 sub-key 的缩进），块内缩进小于它即视为块结束
  let langIndent = -1
  let current = ''
  for (const raw of lines) {
    if (!raw.trim() || /^\s*#/.test(raw)) continue
    const indent = raw.length - raw.trimStart().length
    const text = raw.trim()
    if (!inLanguages) {
      if (/^languages\s*:/.test(text)) {
        inLanguages = true
        langIndent = -1
      }
      continue
    }
    if (indent === 0) break // 回到顶层：languages 块结束
    const m = text.match(/^([A-Za-z0-9_-]+)\s*:\s*(.*)$/)
    if (!m) continue
    const key = m[1]
    const value = stripYamlScalar(m[2])
    if (langIndent < 0) {
      // languages 块的第一层：语言代码（cn/en/ja…）
      langIndent = indent
    }
    if (indent === langIndent) {
      // 形如 `cn: { … }` 的内联写法也接受（取不到 name 就跳过，不报错）
      current = key
      if (value) collectInlineLang(out, key, value)
      continue
    }
    if (indent > langIndent && current) {
      if (key === 'name') out.names[current] = value
      else if (key === 'description') out.descriptions[current] = value
    }
  }
  return out
}

/** 解析 `cn: { name: 中文, description: 说明 }` 这类内联写法（尽力而为） */
function collectInlineLang(out: PluginLangMeta, lang: string, inline: string): void {
  const body = inline.trim().replace(/^\{/, '').replace(/\}$/, '')
  for (const part of body.split(',')) {
    const idx = part.indexOf(':')
    if (idx < 0) continue
    const k = part.slice(0, idx).trim()
    const v = stripYamlScalar(part.slice(idx + 1))
    if (k === 'name' && v) out.names[lang] = v
    else if (k === 'description' && v) out.descriptions[lang] = v
  }
}

/** 去掉 YAML 标量的引号与行尾注释（只处理本工具会遇到的形态） */
function stripYamlScalar(raw: string): string {
  let v = String(raw ?? '').trim()
  if (v === '' || v === '|' || v === '>' || v === '|-' || v === '>-') return ''
  if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) {
    return v.slice(1, -1).trim()
  }
  // 带引号的值后面跟行尾注释（`version: "1.2.0" # 发版说明`，2027-01-02）：只取引号里的部分
  if (v.startsWith('"') || v.startsWith("'")) {
    const close = v.indexOf(v[0], 1)
    if (close > 0) return v.slice(1, close).trim()
  }
  // 未加引号时的行尾注释（`name: 外部工具 # 说明`）
  const hash = v.indexOf(' #')
  if (hash >= 0) v = v.slice(0, hash)
  return v.trim()
}

/**
 * 诊断 GUI 插件安装失败原因（buildGuiPluginInstall 返回 null 时调用）。
 *
 * 与商店服务端 `validateGUIBuildArtifacts`（TestSecVulnService/internal/pluginstore/validate.go）
 * 口径一致：GUI 目标必须有 Plugin/gui/<uuid>/build/，且不能是空目录。
 * 2026-10-20 用户报障："直接点下载时报 缺少 Plugin/gui/<uuid>/build 产物" ——
 * 旧提示不说明该往哪里放产物，用户无从下手。
 */
export function describeGuiPluginInstallFailure(entries: ZipFileEntry[], pluginId: string): string {
  const base = `Plugin/gui/${pluginId}`
  const buildPrefix = `${base}/build/`
  // 目录条目（以 / 结尾）也算"GUI 目标存在"，这样"build 为空目录"会落到下面的精确提示，
  // 而不是被误报成"整个 GUI 目标目录都没有"。
  const hasAnyGuiEntry = entries.some((e) => e.name === base + '/' || e.name.startsWith(base + '/'))
  if (!hasAnyGuiEntry) {
    return `插件包缺少 GUI 目标目录 ${base}/：GUI 插件必须随包提交前端构建产物（Plugin/gui/<uuid>/build/）`
  }
  const buildFiles = entries.filter(
      (e) => e.name.startsWith(buildPrefix) && !e.name.endsWith('/') && !isJunkEntry(e.name)
  )
  if (buildFiles.length === 0) {
    return `插件包缺少 ${buildPrefix} 构建产物（目录为空或不存在）：请在前端工程执行 npm run build / pnpm build，` +
        `把 dist/ 内容同步到该目录后再分享（参考 TestSecScanGui/plugins-src/<plugin>/pack.mjs）`
  }
  return `插件包无法安装到 GUI：未找到可用的构建产物（${buildPrefix}）`
}

/**
 * 解析包内目标（gui/Controller）的**实际 id 目录名**（2026-10-31，见 CLAUDE.md 3.894）。
 *
 * 镜像服务端 pluginTargetIDName（TestSecVulnService internal/pluginstore/buildplan.go）的宽容语义：
 * 已上架记录的 uuid 是**发布时新生成**的，而包内 id 目录是提交时的源 id（发布复制不改名）——
 * 历史已上架包两者不同。服务端 3.894 起会在发布/下载时归一化，此兜底覆盖
 * "服务端未升级 / 包已经下载到本地"的场景：优先精确匹配 pluginId，否则该目标下唯一子目录即实际 id。
 */
function resolveTargetIdDir(entries: ZipFileEntry[], target: 'gui' | 'Controller', pluginId: string): string | null {
  const exact = `Plugin/${target}/${pluginId}`
  if (entries.some((e) => e.name === exact + '/' || e.name.startsWith(exact + '/'))) return pluginId
  const ids = new Set<string>()
  for (const e of entries) {
    const m = e.name.match(new RegExp(`^Plugin/${target}/([^/]+)/`))
    if (m) ids.add(m[1])
  }
  if (ids.size === 1) return ids.values().next().value ?? null
  return null
}

/**
 * 把商店插件包条目转换为 SDK 插件目录内容
 * @param entries  解压后的包条目（顶层含 Plugin/）
 * @param pluginId 插件 uuid（也是 SDK 插件 id）
 * @returns 安装结果；包中缺少 gui 目标 build 产物时返回 null
 */
export function buildGuiPluginInstall(
    entries: ZipFileEntry[],
    pluginId: string
): GuiPluginInstallResult | null {
  // 包内实际 id 目录（历史已上架包 ≠ 记录 uuid，见 resolveTargetIdDir 注释）
  const guiId = resolveTargetIdDir(entries, 'gui', pluginId)
  if (!guiId) return null
  const prefix = `Plugin/gui/${guiId}/build/`
  const buildFiles = entries
      .filter((e) => e.name.startsWith(prefix) && !e.name.endsWith('/'))
      .filter((e) => !isJunkEntry(e.name))
  if (buildFiles.length === 0) {
    return null
  }

  // 首选 app.js / app.mjs，否则第一个 js 文件
  const entryFile =
      buildFiles.find((e) => e.name.endsWith('app.js') || e.name.endsWith('app.mjs')) ||
      buildFiles.find((e) => ['.js', '.mjs', '.cjs'].includes(e.name.slice(e.name.lastIndexOf('.')))) ||
      buildFiles[0]
  const entryName = entryFile.name.slice(prefix.length)

  // 读取 info.yaml 取插件名（Controller 目标必有；id 目录同样可能与记录 uuid 错位）：
  // 名称/简介**全语言**一起写入 manifest
  const ctrlId = resolveTargetIdDir(entries, 'Controller', pluginId)
  const infoEntry = entries.find(
      (e) => e.name === `Plugin/Controller/${ctrlId ?? pluginId}/info.yaml`
  )
  const infoYaml = infoEntry ? infoEntry.content.toString('utf8') : undefined
  const name = extractPluginName(infoYaml, pluginId)
  const langs = extractPluginLanguages(infoYaml)

  // 1) 平铺复制 build 产物到插件根目录（避免嵌套路径）
  const files: Array<{ path: string; content: Buffer }> = buildFiles.map((e) => ({
    path: e.name.slice(prefix.length),
    content: e.content,
  }))

  // 1.5) 详情页图片（2026-11-07）：UploadPluginImage 把图片写在 Plugin/gui/<uuid>/images/
  //      （build/ 之外），安装时一并平铺到插件根 images/ —— 否则详情页 Markdown 里
  //      tss-plugin://<uuid>/images/x.png 的引用在安装副本中 404（图片链路断在安装器）。
  const imagesPrefix = `Plugin/gui/${guiId}/images/`
  for (const e of entries) {
    if (e.name.startsWith(imagesPrefix) && !e.name.endsWith('/') && !isJunkEntry(e.name)) {
      files.push({ path: 'images/' + e.name.slice(imagesPrefix.length), content: e.content })
    }
  }

  // 2) 生成 index.html 包装页（2026-09-26 起：插件包 build/ 自带 index.html 时**以插件为准**，
  //    不再生成空壳包装页覆盖——自带页才是第三方开发者写的完整表单界面）
  const hasOwnIndex = files.some((f) => f.path.toLowerCase() === 'index.html')
  if (!hasOwnIndex) {
    const indexHtml = Buffer.from(
        `<!DOCTYPE html>\n<html lang="zh-CN">\n<head>\n<meta charset="UTF-8" />\n` +
        `<title>${escapeHtml(name)}</title>\n</head>\n<body>\n` +
        `<!-- 商店 GUI 插件自动安装包装页（安装器生成） -->\n` +
        `<script src="tss-sdk.js"></script>\n` +
        `<script src="${escapeAttr(entryName)}"></script>\n` +
        `</body>\n</html>\n`,
        'utf8'
    )
    files.push({ path: 'index.html', content: indexHtml })
  }

  // 3) 生成 plugin.json manifest
  //    names/descriptions：插件名与简介的多语言表（渲染层按当前界面语言取，见 pluginMeta.ts）。
  //    name/description 保留为**默认语言（cn）**平面值：既是旧读取方的兜底，也方便人肉排查。
  const manifest = {
    id: pluginId,
    name,
    description: '来自插件商店的 GUI 插件（自动安装）',
    names: Object.keys(langs.names).length > 0 ? langs.names : undefined,
    descriptions: Object.keys(langs.descriptions).length > 0 ? langs.descriptions : undefined,
    version: extractPluginVersion(infoYaml, '1.0.0'),
    author: extractPluginAuthor(infoYaml, 'TestSecScan Plugin Store'),
    entry: 'index.html',
    apiVersion: 1,
    permissions: STORE_GUI_DEFAULT_PERMISSIONS,
  }
  files.push({
    path: 'plugin.json',
    content: Buffer.from(JSON.stringify(manifest, null, 2), 'utf8'),
  })

  return { pluginId, name, entry: 'index.html', files }
}

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => (
      { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' } as Record<string, string>
  )[c])
}

function escapeAttr(s: string): string {
  return escapeHtml(s)
}
