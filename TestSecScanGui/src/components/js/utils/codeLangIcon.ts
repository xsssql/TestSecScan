// ============================================================================
// codeLangIcon.ts —— 源文件 → 语言图标（2026-09-13 新增）
// ============================================================================
// 用途：代码审计结果面板左树「第三层 = 文件」节点，按扩展名给一个**配色区分的语言徽标**，
// 替代此前所有文件统一的灰点，让 PHP / Java / Python / Go 等一眼可辨。
//
// 设计：图标本体是「圆角文件框 + 语言缩写」的 SVG 徽标（组件内联渲染），本文件只负责
// **纯函数判定**——扩展名 → 语言种类 + 缩写标签 + 主题色。配色由调用方 CSS 类使用。
//
// 纯函数、无依赖，便于单测与复用（不硬编码任何界面文案，缩写为语言名本身）。
// ============================================================================

/** 语言种类（与 CodeAuditResultPanel 的 .ico-* 配色类一一对应） */
export type CodeLangKind =
  | 'php' | 'java' | 'js' | 'ts' | 'python' | 'go' | 'csharp' | 'cpp'
  | 'ruby' | 'html' | 'css' | 'sql' | 'shell' | 'config' | 'generic'

// 扩展名 → 语言（小写、不含点）。同一语言的多个扩展名并列。
const EXT_RULES: Array<{ kind: CodeLangKind; exts: string[] }> = [
  { kind: 'php', exts: ['php', 'php3', 'php4', 'php5', 'php7', 'phtml', 'inc'] },
  { kind: 'java', exts: ['java', 'jsp', 'jspx', 'jspf', 'kt', 'kts'] },
  { kind: 'ts', exts: ['ts', 'tsx', 'mts', 'cts'] },
  { kind: 'js', exts: ['js', 'jsx', 'mjs', 'cjs', 'vue', 'svelte'] },
  { kind: 'python', exts: ['py', 'pyw', 'pyi'] },
  { kind: 'go', exts: ['go'] },
  { kind: 'csharp', exts: ['cs', 'csx', 'vb'] },
  { kind: 'cpp', exts: ['c', 'h', 'cc', 'cpp', 'cxx', 'hpp', 'hh', 'hxx', 'm', 'mm'] },
  { kind: 'ruby', exts: ['rb', 'erb', 'rake', 'gemspec'] },
  { kind: 'html', exts: ['html', 'htm', 'xhtml', 'ejs', 'hbs', 'twig', 'ftl'] },
  { kind: 'css', exts: ['css', 'scss', 'sass', 'less', 'styl'] },
  { kind: 'sql', exts: ['sql', 'ddl', 'dml'] },
  { kind: 'shell', exts: ['sh', 'bash', 'zsh', 'ksh', 'ps1', 'psm1', 'bat', 'cmd'] },
  { kind: 'config', exts: ['json', 'yaml', 'yml', 'xml', 'ini', 'conf', 'cfg', 'toml', 'env', 'properties', 'lock', 'mod', 'sum'] },
]

/** 各语言的缩写徽标（≤4 字符，取语言通用简称） */
const LANG_LABEL: Record<CodeLangKind, string> = {
  php: 'PHP', java: 'JAVA', js: 'JS', ts: 'TS', python: 'PY', go: 'GO',
  csharp: 'C#', cpp: 'C++', ruby: 'RB', html: '<>', css: 'CSS', sql: 'SQL',
  shell: '>_', config: '{}', generic: 'TXT',
}

/** 取小写扩展名（无扩展名返回空串；兼容反斜杠路径与多点文件名） */
export function fileExt(fileName: string): string {
  const base = String(fileName || '').replace(/\\/g, '/').split('/').pop() || ''
  const dot = base.lastIndexOf('.')
  if (dot <= 0 || dot === base.length - 1) return ''
  return base.slice(dot + 1).toLowerCase()
}

/**
 * 按文件名判定语言种类；未识别返回 'generic'。
 * @param fileName 文件名或路径（取最后一段的扩展名，大小写不敏感）
 */
export function codeLangKind(fileName?: string): CodeLangKind {
  const ext = fileExt(fileName || '')
  if (!ext) return 'generic'
  for (const r of EXT_RULES) {
    if (r.exts.includes(ext)) return r.kind
  }
  return 'generic'
}

/** 取语言的缩写徽标文本（未识别为 TXT） */
export function codeLangLabel(fileName?: string): string {
  return LANG_LABEL[codeLangKind(fileName)]
}
