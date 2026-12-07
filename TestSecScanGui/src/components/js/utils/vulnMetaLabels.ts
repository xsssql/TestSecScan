/**
 * vulnMetaLabels.ts —— 漏洞详情元信息的枚举文案映射（2026-10-16）
 *
 * 覆盖两类**协议短代码 → 语言包键**（语言无关短代码由控制器/节点下发，文案按界面语言渲染）：
 *  1. `PocType` 模版类型：yaml / go / wasm / Plugin（空值按 yaml，控制器回填时会归一）
 *  2. 发现来源 `SourceTag`：poc=扫描节点 / ai-audit=AI代码审计POC / ai-pentest=AI自动渗透
 *     （来源键与扫描结果树的来源胶囊**同一套词条** `WebScanResult.SrcTag*`，避免同一件事两种叫法）
 *
 * 纯函数 + 显式传入取词函数（组件里传 `t`）：`.ts` 不固化解译结果，切语言才会重译。
 */

/** 模版类型 → 语言包键（未知取值回退显示原始标识符，不吞数据） */
export const POC_TYPE_LABEL_KEYS: Record<string, string> = {
  yaml: 'VulnDetail.PocType.Yaml',
  go: 'VulnDetail.PocType.Go',
  wasm: 'VulnDetail.PocType.Wasm',
  plugin: 'VulnDetail.PocType.Plugin',
}

/**
 * 发现来源短代码 → 语言包键（与 `ScanTreePanel.vue` 的来源胶囊同一套键；
 * 历史中文值也在这里归一，兼容 2026-09-11 之前落库的中文来源）
 */
export const SOURCE_TAG_LABEL_KEYS: Record<string, string> = {
  poc: 'WebScanResult.SrcTagPoc',
  'ai-audit': 'WebScanResult.SrcTagAiAudit',
  'ai-pentest': 'WebScanResult.SrcTagAiPentest',
  // 2026-11-07：SCA 依赖漏洞（控制器 AiCaFindingsPush 确定性推送，SourceTag="sca"）
  sca: 'WebScanResult.SrcTagSca',
}

/** 历史中文来源值 → 短代码（与树面板 SRC_CODE_ALIAS 的来源部分保持一致） */
const SOURCE_TAG_ALIAS: Record<string, string> = {
  扫描节点POC: 'poc',
  POC漏洞: 'poc',
  POC扫描: 'poc',
  AI自动渗透: 'ai-pentest',
  AI代码审计POC: 'ai-audit',
}

/** 模版类型短代码归一小写（空值 = yaml，历史模板不写该字段） */
export function normPocType(raw: unknown): string {
  const v = String(raw ?? '').trim().toLowerCase()
  return v || 'yaml'
}

/** 模版类型文案；未知取值原样显示（例如将来新增的类型） */
export function pocTypeText(raw: unknown, translate: (key: string) => string): string {
  const code = normPocType(raw)
  const key = POC_TYPE_LABEL_KEYS[code]
  if (!key) return code
  const text = translate(key)
  return text === key ? code : text
}

/** 发现来源短代码归一（历史中文值 → 短代码；空值返回空串，由调用方显示 N/A） */
export function normSourceTag(raw: unknown): string {
  const v = String(raw ?? '').trim()
  if (!v) return ''
  return SOURCE_TAG_ALIAS[v] || v.toLowerCase()
}

/** 发现来源文案；未知取值原样显示 */
export function sourceTagText(raw: unknown, translate: (key: string) => string): string {
  const code = normSourceTag(raw)
  if (!code) return ''
  const key = SOURCE_TAG_LABEL_KEYS[code]
  if (!key) return code
  const text = translate(key)
  return text === key ? code : text
}

/**
 * 置信度展示文案：后端为 0/缺省（Go/WASM 模板未填、非模板来源）时显示 N/A，而不是"0%"。
 * 后端语义：`VulnerabilityDetail.Confidence` 0=未知；1-100 为真实可信度。
 */
export function confidenceText(raw: unknown): string {
  const n = Number(raw)
  if (!Number.isFinite(n) || n <= 0) return 'N/A'
  return Math.min(100, Math.floor(n)) + '%'
}

/**
 * 检测方式（2026-11-01）：real-poc=真实 POC 探测 / version-fingerprint=版本指纹检测。
 * 空值/未知值按 real-poc 兜底（后端 NormalizeDetectMethod 同口径；历史命中明细不带该字段）。
 */
export const DETECT_METHOD_LABEL_KEYS: Record<string, string> = {
  'real-poc': 'VulnDetail.DetectMethod.RealPoc',
  'version-fingerprint': 'VulnDetail.DetectMethod.VersionFingerprint',
}

/** 检测方式短代码归一：空值/未知值一律 real-poc（与后端兜底口径一致） */
export function normDetectMethod(raw: unknown): string {
  const v = String(raw ?? '').trim().toLowerCase()
  return v === 'version-fingerprint' ? v : 'real-poc'
}

/** 检测方式文案；未知取值不会出现（normDetectMethod 已兜底） */
export function detectMethodText(raw: unknown, translate: (key: string) => string): string {
  const code = normDetectMethod(raw)
  const key = DETECT_METHOD_LABEL_KEYS[code]
  if (!key) return code
  const text = translate(key)
  return text === key ? code : text
}
