/**
 * eleMain/langPackLocate.ts —— 主进程语言包**落点决策**（2026-10-04 新增）
 *
 * ## 为什么单独一个纯模块
 *
 * 决策逻辑要能被纯 Node 单测钉死（`tests/langPackLocate.test.ts`），而 `configManager.ts`
 * 是 CommonJS 风格（顶层 `require`）且依赖 electron，无法在纯 Node 下 import ——
 * 所以把"用哪个文件、要不要从包内释放"这个判断单独拿出来，IO 留在 configManager。
 *
 * ## 背景（2026-10-04 真机联调实测）
 *
 * electron-builder 的 extraResources 把 GuiConfig 打到 `<安装根>/resources/GuiConfig/`，
 * 而主进程读的是 `<安装根>/GuiConfig/language/<code>.json` —— 不是同一个目录，也没有
 * "从 resources 拷到安装根"的步骤，于是：
 *   ① 首启必然 `Error loading language file (cn): ENOENT`；
 *   ② 主进程 i18n 退化成运行时碎片（实测安装根 cn.json 仅 35 键，真包 4356 键）；
 *   ③ en 包永远不存在，而加载兜底是"非 cn 失败退回 cn" → 切英文静默失效，
 *      且 saveMissingKey 会把中文默认值写进 en.json。
 *
 * 口径与三端"释放到 Root"一致：安装根放可写工作副本，包内 resources 是权威来源。
 */

/** 语言包在安装根/包内的相对路径 */
export function languagePackRel(languageCode: string): string {
  return ['GuiConfig', 'language', `${languageCode}.json`].join('/')
}

/** 包内候选路径（打包态 = process.resourcesPath；开发态/兼容 = <根>/resources） */
export function bundledLanguagePackPaths(
  rootPath: string,
  resourcesPath: string | undefined,
  languageCode: string,
): string[] {
  const rel = languagePackRel(languageCode).split('/')
  const out: string[] = []
  if (resourcesPath) out.push([resourcesPath, ...rel].join('/'))
  if (rootPath) out.push([rootPath, 'resources', ...rel].join('/'))
  // 去重（两者可能指向同一处，例如 resourcesPath 就是 <根>/resources）
  return Array.from(new Set(out))
}

/** 安装根下的工作副本路径 */
export function rootLanguagePackPath(rootPath: string, languageCode: string): string {
  return [rootPath, ...languagePackRel(languageCode).split('/')].join('/')
}

/** 决策结果 */
export interface LangPackDecision {
  /** 应当加载的文件路径 */
  path: string
  /** 非空 = 安装根缺工作副本，需先把该文件内容释放到 `path` */
  releaseFrom?: string
}

/**
 * 决定"加载哪个文件"。
 *
 * @param hasRootPack 安装根工作副本是否**存在且非空**（IO 由调用方提供，便于单测）
 * @param firstBundledUsable 包内候选里第一个"读得到且能解析"的路径（可为空）
 */
export function decideLanguagePack(
  rootPath: string,
  languageCode: string,
  hasRootPack: boolean,
  firstBundledUsable: string | undefined,
): LangPackDecision {
  const root = rootLanguagePackPath(rootPath, languageCode)
  if (hasRootPack) return { path: root }
  if (firstBundledUsable) return { path: root, releaseFrom: firstBundledUsable }
  return { path: root } // 两处都没有：保持安装根路径，让上层报出可诊断的错误
}
