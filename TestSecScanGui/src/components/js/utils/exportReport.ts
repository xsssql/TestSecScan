// ============================================================================
// exportReport.ts —— AI 任务报告导出（Markdown / HTML / DOCX）
// ============================================================================
// 2026-09-13 新增：任务报告右键导出。
//   - Markdown：原始报告文本 + 结论/证据/HTTP 交互附录
//   - HTML：自包含单文件（内联样式，可直接浏览器打开/分享）
//   - DOCX：真 .docx（OOXML），内置极简 ZIP 写入器（STORE 不压缩，仅需 CRC32），
//           Word / WPS / LibreOffice 均可直接打开
// 依赖：仅用浏览器能力（TextEncoder / Uint8Array），不引入第三方库。
// ============================================================================

/** 从任务记录/详情中提取导出所需字段（兼容列表记录与详情记录两种形状） */
import { tt } from './i18nText.ts'
export interface ExportableTask {
  SessionId?: string
  TaskIde?: string
  TaskName?: string
  SessionTitle?: string
  DisplayName?: string
  VulnName?: string
  TriggerType?: string
  Status?: string
  Conclusion?: string
  Evidence?: string
  RiskConfirmed?: boolean
  ReportMarkdown?: string
  FinishTime?: string
  TokenUsage?: number
  HttpExchanges?: any[]
  [key: string]: unknown
}

/** 报告标题（会话名优先，回退漏洞名/会话 ID） */
export function reportTitle(t: ExportableTask): string {
  const name = String(t.DisplayName || t.SessionTitle || t.VulnName || '').trim()
  if (name) return name
  return String(t.SessionId || 'AI 任务报告')
}

/** 构造 Markdown 全文（结论/证据前置 + 报告正文 + HTTP 交互附录） */
export function buildMarkdownReport(t: ExportableTask): string {
  const lines: string[] = []
  lines.push(`# ${reportTitle(t)}`)
  lines.push('')
  const meta: string[] = []
  if (t.VulnName) meta.push(`- 漏洞：${t.VulnName}`)
  if (t.TriggerType) meta.push(`- 触发来源：${t.TriggerType}`)
  if (t.Status) meta.push(`- 状态：${t.Status}`)
  if (t.RiskConfirmed !== undefined) meta.push(`- 结论：${t.RiskConfirmed ? '确认真实可利用' : '未能确认'}`)
  if (t.SessionId) meta.push(`- 会话：${t.SessionId}`)
  if (t.TaskIde) meta.push(`- 任务：${t.TaskIde}`)
  if (t.FinishTime) meta.push(`- 完成时间：${t.FinishTime}`)
  if (t.TokenUsage) meta.push(`- Token：${t.TokenUsage}`)
  if (meta.length) {
    lines.push(...meta)
    lines.push('')
  }
  if (t.Conclusion) {
    lines.push(tt('Export.MdConclusion'))
    lines.push('')
    lines.push(String(t.Conclusion))
    lines.push('')
  }
  if (t.Evidence) {
    lines.push(tt('Export.MdKeyEvidence'))
    lines.push('')
    lines.push('```')
    lines.push(String(t.Evidence))
    lines.push('```')
    lines.push('')
  }
  if (t.ReportMarkdown) {
    lines.push(tt('Export.MdReportBody'))
    lines.push('')
    lines.push(String(t.ReportMarkdown))
    lines.push('')
  }
  const exs = Array.isArray(t.HttpExchanges) ? t.HttpExchanges : []
  if (exs.length) {
    lines.push(`## HTTP 交互（${exs.length}）`)
    lines.push('')
    for (const ex of exs) {
      lines.push(`- \`${ex.Method || 'GET'}\` ${ex.URL || ''}${ex.StatusCode ? ` → HTTP ${ex.StatusCode}` : ''}`)
    }
    lines.push('')
  }
  return lines.join('\n')
}

/** HTML 转义 */
function escHtml(s: unknown): string {
  return String(s ?? '')
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

/** 极简 Markdown → HTML（标题/列表/代码块/行内代码/加粗），用于 HTML 导出与 DOCX 段落 */
function mdToHtml(md: string): string {
  const out: string[] = []
  let inCode = false
  let inList = false
  for (const raw of String(md || '').split(/\r?\n/)) {
    if (raw.startsWith('```')) {
      if (inCode) { out.push('</code></pre>'); inCode = false } else { out.push('<pre><code>'); inCode = true }
      continue
    }
    if (inCode) { out.push(escHtml(raw)); continue }
    const h = raw.match(/^(#{1,6})\s+(.*)$/)
    if (h) {
      if (inList) { out.push('</ul>'); inList = false }
      out.push(`<h${h[1].length}>${inline(h[2])}</h${h[1].length}>`)
      continue
    }
    if (/^[-*]\s+/.test(raw)) {
      if (!inList) { out.push('<ul>'); inList = true }
      out.push(`<li>${inline(raw.replace(/^[-*]\s+/, ''))}</li>`)
      continue
    }
    if (raw.trim() === '') {
      if (inList) { out.push('</ul>'); inList = false }
      continue
    }
    if (inList) { out.push('</ul>'); inList = false }
    out.push(`<p>${inline(raw)}</p>`)
  }
  if (inList) out.push('</ul>')
  if (inCode) out.push('</code></pre>')
  return out.join('\n')
}

function inline(s: string): string {
  return escHtml(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
}

/** 构造自包含 HTML 报告（内联样式，双击即可浏览/分享） */
export function buildHtmlReport(t: ExportableTask): string {
  const meta: string[] = []
  if (t.VulnName) meta.push(`<span><b>漏洞</b> ${escHtml(t.VulnName)}</span>`)
  if (t.TriggerType) meta.push(`<span><b>来源</b> ${escHtml(t.TriggerType)}</span>`)
  if (t.Status) meta.push(`<span><b>状态</b> ${escHtml(t.Status)}</span>`)
  if (t.SessionId) meta.push(`<span><b>会话</b> ${escHtml(t.SessionId)}</span>`)
  if (t.FinishTime) meta.push(`<span><b>完成</b> ${escHtml(t.FinishTime)}</span>`)
  const risk = t.RiskConfirmed === undefined ? '' :
    `<div class="risk ${t.RiskConfirmed ? 'ok' : 'no'}">${t.RiskConfirmed ? '✓ 确认真实可利用' : '✗ 未能确认'}</div>`
  const exs = Array.isArray(t.HttpExchanges) ? t.HttpExchanges : []
  const exHtml = exs.length ? `<h2>HTTP 交互（${exs.length}）</h2><ul class="ex">${
    exs.map((ex: any) => `<li><code>${escHtml(ex.Method || 'GET')}</code> ${escHtml(ex.URL || '')}${ex.StatusCode ? ` → HTTP ${escHtml(ex.StatusCode)}` : ''}</li>`).join('')
  }</ul>` : ''
  return `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<title>${escHtml(reportTitle(t))}</title>
<style>
  body{font-family:'Microsoft YaHei',-apple-system,Segoe UI,sans-serif;max-width:920px;margin:32px auto;padding:0 20px;color:#1e293b;line-height:1.75}
  h1{font-size:22px;border-bottom:2px solid #4a80f0;padding-bottom:8px}
  h2{font-size:16px;margin-top:26px;border-left:4px solid #4a80f0;padding-left:8px}
  h3{font-size:14px;margin-top:18px;color:#334155}
  .meta{display:flex;flex-wrap:wrap;gap:14px;color:#64748b;font-size:12.5px;margin:10px 0 4px}
  .risk{margin:8px 0 0;font-weight:700}
  .risk.ok{color:#16a34a}.risk.no{color:#b45309}
  .concl{background:#f0f7ff;border:1px solid #d6e6ff;border-radius:8px;padding:10px 14px;margin:10px 0}
  pre{background:#0f172a;color:#e2e8f0;border-radius:8px;padding:12px;overflow-x:auto;font-size:12.5px;white-space:pre-wrap;word-break:break-word}
  code{background:#eef2f7;border-radius:4px;padding:1px 5px;color:#b91c1c;font-family:Consolas,Monaco,monospace}
  pre code{background:transparent;color:inherit;padding:0}
  ul{padding-left:22px}.ex li{font-size:12.5px;color:#475569}
</style></head><body>
<h1>${escHtml(reportTitle(t))}</h1>
<div class="meta">${meta.join('')}</div>
${risk}
${t.Conclusion ? `<h2>结论</h2><div class="concl">${escHtml(t.Conclusion)}</div>` : ''}
${t.Evidence ? `<h2>关键证据</h2><pre><code>${escHtml(t.Evidence)}</code></pre>` : ''}
${t.ReportMarkdown ? `<h2>报告正文</h2>${mdToHtml(String(t.ReportMarkdown))}` : ''}
${exHtml}
</body></html>`
}

// ===================== 极简 ZIP（STORE 不压缩）=====================
// DOCX 本质是 OOXML 的 ZIP 包；此处仅需容器能力，无需压缩 → STORE 模式只需 CRC32。

const CRC_TABLE: Uint32Array = (() => {
  const table = new Uint32Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1)
    table[n] = c >>> 0
  }
  return table
})()

function crc32(bytes: Uint8Array): number {
  let c = 0xFFFFFFFF
  for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8)
  return (c ^ 0xFFFFFFFF) >>> 0
}

interface ZipEntry { name: string; data: Uint8Array }

/** 以 STORE 模式打包为 ZIP（UTF-8 文件名，无 data descriptor） */
function zipStore(entries: ZipEntry[]): Uint8Array {
  const enc = new TextEncoder()
  const chunks: Uint8Array[] = []
  const central: Uint8Array[] = []
  let offset = 0

  for (const e of entries) {
    const nameBytes = enc.encode(e.name)
    const crc = crc32(e.data)
    const size = e.data.length

    const local = new Uint8Array(30 + nameBytes.length)
    const lv = new DataView(local.buffer)
    lv.setUint32(0, 0x04034b50, true)  // local file header signature
    lv.setUint16(4, 20, true)          // version needed
    lv.setUint16(6, 0x0800, true)      // flag: UTF-8 filename
    lv.setUint16(8, 0, true)           // method: STORE
    lv.setUint16(10, 0, true)          // mod time
    lv.setUint16(12, 0, true)          // mod date
    lv.setUint32(14, crc, true)
    lv.setUint32(18, size, true)
    lv.setUint32(22, size, true)
    lv.setUint16(26, nameBytes.length, true)
    lv.setUint16(28, 0, true)          // extra len
    local.set(nameBytes, 30)

    chunks.push(local, e.data)

    const cd = new Uint8Array(46 + nameBytes.length)
    const cv = new DataView(cd.buffer)
    cv.setUint32(0, 0x02014b50, true)  // central dir signature
    cv.setUint16(4, 20, true)          // version made by
    cv.setUint16(6, 20, true)          // version needed
    cv.setUint16(8, 0x0800, true)
    cv.setUint16(10, 0, true)          // STORE
    cv.setUint16(12, 0, true)
    cv.setUint16(14, 0, true)
    cv.setUint32(16, crc, true)
    cv.setUint32(20, size, true)
    cv.setUint32(24, size, true)
    cv.setUint16(28, nameBytes.length, true)
    cv.setUint16(30, 0, true)          // extra
    cv.setUint16(32, 0, true)          // comment
    cv.setUint16(34, 0, true)          // disk
    cv.setUint16(36, 0, true)          // internal attrs
    cv.setUint32(38, 0, true)          // external attrs
    cv.setUint32(42, offset, true)     // local header offset
    cd.set(nameBytes, 46)
    central.push(cd)

    offset += local.length + size
  }

  const centralSize = central.reduce((n, c) => n + c.length, 0)
  const end = new Uint8Array(22)
  const ev = new DataView(end.buffer)
  ev.setUint32(0, 0x06054b50, true)
  ev.setUint16(8, entries.length, true)
  ev.setUint16(10, entries.length, true)
  ev.setUint32(12, centralSize, true)
  ev.setUint32(16, offset, true)

  const total = offset + centralSize + end.length
  const out = new Uint8Array(total)
  let p = 0
  for (const c of chunks) { out.set(c, p); p += c.length }
  for (const c of central) { out.set(c, p); p += c.length }
  out.set(end, p)
  return out
}

// ===================== DOCX 生成 =====================

function xmlEsc(s: unknown): string {
  return String(s ?? '')
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&apos;')
}

/** 单段落（可指定样式：Title/Heading1/Heading2 或等宽代码段） */
function docxPara(text: string, style?: string, mono = false): string {
  const styleXml = style ? `<w:pStyle w:val="${style}"/>` : ''
  const fontXml = mono ? '<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:eastAsia="Consolas"/>' : ''
  const run = text === ''
    ? ''
    : `<w:r><w:rPr>${fontXml}</w:rPr><w:t xml:space="preserve">${xmlEsc(text)}</w:t></w:r>`
  return `<w:p><w:pPr>${styleXml}</w:pPr>${run}</w:p>`
}

/** Markdown → DOCX 段落（标题→Heading、代码块→等宽段、列表→带 • 前缀） */
function markdownToDocxBody(md: string): string {
  const paras: string[] = []
  let inCode = false
  for (const raw of String(md || '').split(/\r?\n/)) {
    if (raw.startsWith('```')) { inCode = !inCode; continue }
    if (inCode) { paras.push(docxPara(raw === '' ? ' ' : raw, undefined, true)); continue }
    const h = raw.match(/^(#{1,6})\s+(.*)$/)
    if (h) {
      const lvl = Math.min(h[1].length, 3)
      paras.push(docxPara(h[2], lvl === 1 ? 'Heading1' : lvl === 2 ? 'Heading2' : 'Heading3'))
      continue
    }
    if (/^[-*]\s+/.test(raw)) { paras.push(docxPara('• ' + raw.replace(/^[-*]\s+/, ''))); continue }
    if (raw.trim() === '') continue
    paras.push(docxPara(raw.replace(/`/g, '').replace(/\*\*/g, '')))
  }
  return paras.join('')
}

/** 构造 .docx 字节（最小 OOXML：ContentTypes + rels + document.xml） */
export function buildDocxReport(t: ExportableTask): Uint8Array {
  const title = reportTitle(t)
  const body: string[] = []
  body.push(docxPara(title, 'Title'))
  const meta: string[] = []
  if (t.VulnName) meta.push(`漏洞：${t.VulnName}`)
  if (t.TriggerType) meta.push(`来源：${t.TriggerType}`)
  if (t.Status) meta.push(`状态：${t.Status}`)
  if (t.SessionId) meta.push(`会话：${t.SessionId}`)
  if (t.FinishTime) meta.push(`完成时间：${t.FinishTime}`)
  if (meta.length) body.push(docxPara(meta.join('    ')))
  if (t.RiskConfirmed !== undefined) {
    body.push(docxPara(t.RiskConfirmed ? tt('Export.ConclusionExploitable') : tt('Export.ConclusionUnconfirmed')))
  }
  if (t.Conclusion) { body.push(docxPara('结论', 'Heading1')); body.push(docxPara(String(t.Conclusion))) }
  if (t.Evidence) { body.push(docxPara('关键证据', 'Heading1')); body.push(...String(t.Evidence).split(/\r?\n/).map((l) => docxPara(l, undefined, true))) }
  if (t.ReportMarkdown) { body.push(docxPara(tt('Export.ReportBody'), 'Heading1')); body.push(markdownToDocxBody(String(t.ReportMarkdown))) }
  const exs = Array.isArray(t.HttpExchanges) ? t.HttpExchanges : []
  if (exs.length) {
    body.push(docxPara(`HTTP 交互（${exs.length}）`, 'Heading1'))
    for (const ex of exs) {
      body.push(docxPara(`${ex.Method || 'GET'} ${ex.URL || ''}${ex.StatusCode ? ` → HTTP ${ex.StatusCode}` : ''}`))
    }
  }

  const documentXml = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>${body.join('')}<w:sectPr/></w:body></w:document>`

  const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`

  const rels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`

  const enc = new TextEncoder()
  return zipStore([
    { name: '[Content_Types].xml', data: enc.encode(contentTypes) },
    { name: '_rels/.rels', data: enc.encode(rels) },
    { name: 'word/document.xml', data: enc.encode(documentXml) },
  ])
}

/** 导出类型 */
export type ExportKind = 'md' | 'html' | 'docx'

const KIND_META: Record<ExportKind, { ext: string; filter: string }> = {
  md: { ext: '.md', filter: 'Markdown' },
  html: { ext: '.html', filter: 'HTML' },
  docx: { ext: '.docx', filter: 'Word 文档' },
}

/** 安全文件名（去非法字符） */
export function safeFileName(name: string, ext: string): string {
  const base = String(name || tt('Export.AiTaskReportTitle')).replace(/[\\/:*?"<>|\r\n\t]/g, '_').slice(0, 80)
  return base + ext
}

/**
 * 执行导出：弹系统保存对话框 → 写文件。
 * 返回 { ok, canceled?, filePath?, error? }，调用方据此提示用户。
 */
export async function exportReport(
  kind: ExportKind,
  task: ExportableTask,
  writeFile: (path: string, data: Uint8Array) => Promise<any>,
): Promise<{ ok: boolean; canceled?: boolean; filePath?: string; error?: string }> {
  const meta = KIND_META[kind]
  const api = (window as any).api
  if (!api?.selectSaveFile) return { ok: false, error: tt('Export.Alert.PathPickerUnsupported') }
  const res = await api.selectSaveFile(safeFileName(reportTitle(task), meta.ext))
  if (!res || res.canceled || !res.filePath) return { ok: false, canceled: true }
  try {
    const enc = new TextEncoder()
    let bytes: Uint8Array
    if (kind === 'docx') bytes = buildDocxReport(task)
    else if (kind === 'html') bytes = enc.encode(buildHtmlReport(task))
    else bytes = enc.encode(buildMarkdownReport(task))
    await writeFile(res.filePath, bytes)
    return { ok: true, filePath: res.filePath }
  } catch (e: any) {
    return { ok: false, error: e?.message || String(e) }
  }
}
