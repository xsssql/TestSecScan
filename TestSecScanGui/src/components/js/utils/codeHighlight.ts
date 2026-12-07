// ============================================================================
// codeHighlight.ts —— 代码审计结果面板：命中区间计算 + 行内高亮（2026-09-13 新增）
// ============================================================================
// 背景：面板右侧「高亮代码块」此前的 token 高亮因 scoped+v-html 而完全不生效，且从未把
// 「规则匹配到的关键字」在行内选中高亮。本文件把两块纯逻辑抽出来（便于单测）：
//   1) findHitRanges(line, seg)：把 MatchText 片段映射为行内字符区间；
//   2) highlightCodeLine(line, ranges)：token 化输出 HTML，并把命中区间包成 <mark class="tok-hit">。
//
// 关键约束：MatchText 来自审计引擎**词法遮蔽后**的匹配文本（字符串/注释内容被替换为空白），
// 因此整段精确匹配可能失败 → 退化为按标识符 token 逐个匹配，保证关键字至少能被高亮。
// ============================================================================

/** 各语言通用关键字（token 着色用；命中规则的关键字高亮与它无关） */
export const CODE_KEYWORDS =
  /\b(function|return|if|else|for|foreach|while|switch|case|break|continue|class|new|import|package|public|private|protected|static|void|var|let|const|def|print|echo|namespace|use|try|catch|except|finally|raise|throw|with|as|from|async|await|select|insert|update|delete|where|and|or)\b/

export type CharRange = [number, number]

/** 代码片段（tokenizeCodeToLines 的产物：一段文本 + 一个样式类） */
export interface CodeSeg {
  text: string
  cls: string
}

/**
 * 规则库里的语言标识 / 文件扩展名 → CodeMirror 5 模式名（2026-09-13）。
 * 覆盖审计规则库现有语言（php/java/python/js-ts/go/csharp/c/cpp）+ 常见 Web 语言。
 * 返回 undefined 表示没有可用模式，调用方回退到内置的通用分词器（highlightCodeLine）。
 */
export function cmModeForLanguage(language: string): string | { name: string; json: boolean } | undefined {
  const l = String(language || '').trim().toLowerCase()
  switch (l) {
    case 'html': case 'htm': case 'htmlmixed':
      return 'htmlmixed'
    case 'xml': case 'svg': case 'xhtml':
      return 'xml'
    case 'php': case 'phtml':
      return 'php'
    case 'js': case 'javascript': case 'js-ts': case 'ts': case 'typescript': case 'jsx': case 'tsx': case 'vue':
      return 'javascript'
    case 'json':
      return { name: 'javascript', json: true }
    case 'java':
      return 'text/x-java'
    case 'c':
      return 'text/x-csrc'
    case 'cpp': case 'c++': case 'cc': case 'h': case 'hpp':
      return 'text/x-c++src'
    case 'csharp': case 'c#': case 'cs':
      return 'text/x-csharp'
    case 'go': case 'golang':
      return 'go'
    case 'python': case 'py':
      return 'python'
    case 'ruby': case 'rb':
      return 'ruby'
    case 'sql':
      return 'sql'
    case 'shell': case 'sh': case 'bash': case 'zsh':
      return 'shell'
    case 'css': case 'scss': case 'less':
      return 'css'
    case 'yaml': case 'yml':
      return 'yaml'
    // HTTP 报文（AI 构建的 POC 请求/响应高亮用；CodeMirror mode/http MIME 名）
    case 'http': case 'packet': case 'message/http':
      return 'message/http'
    default:
      return undefined
  }
}

/** 文件扩展名 → 语言标识（优先于规则库语言字段：同项目里可能有 .html/.js 等非主语言文件） */
export function languageFromPath(path: string): string {
  const p = String(path || '').toLowerCase()
  const i = p.lastIndexOf('.')
  const ext = i >= 0 ? p.slice(i + 1) : ''
  switch (ext) {
    case 'html': case 'htm': return 'html'
    case 'xml': case 'svg': return 'xml'
    case 'php': case 'phtml': return 'php'
    case 'js': case 'mjs': case 'cjs': return 'javascript'
    case 'ts': case 'tsx': case 'jsx': case 'vue': return 'js-ts'
    case 'json': return 'json'
    case 'java': return 'java'
    case 'go': return 'go'
    case 'py': return 'python'
    case 'rb': return 'ruby'
    case 'c': case 'h': return 'c'
    case 'cpp': case 'cc': case 'hpp': case 'cxx': return 'cpp'
    case 'cs': return 'csharp'
    case 'sql': return 'sql'
    case 'sh': case 'bash': return 'shell'
    case 'css': case 'scss': case 'less': return 'css'
    case 'yml': case 'yaml': return 'yaml'
    default: return ''
  }
}

/** CodeMirror 5 样式名 → 面板 token 类名 */
export const CM_STYLE_CLASS: Record<string, string> = {
  keyword: 'tok-kw',
  atom: 'tok-attr', // JS 的 true/false/null；HTTP 报文的头字段名（同一 CM 样式名）
  number: 'tok-num',
  def: 'tok-def',
  variable: 'tok-var',
  'variable-2': 'tok-var',
  'variable-3': 'tok-def',
  property: 'tok-prop',
  operator: 'tok-op',
  comment: 'tok-comment',
  string: 'tok-string',
  'string-2': 'tok-string',
  meta: 'tok-meta',
  qualifier: 'tok-def',
  builtin: 'tok-builtin',
  tag: 'tok-tag',
  attribute: 'tok-attr',
  bracket: 'tok-bracket',
  type: 'tok-def', // C/Java/C# 的类型关键字（int/String/var 等）
  error: 'tok-err',
  // HTTP 报文模式：2xx 为 positive、4xx/5xx 为 negative（CodeMirror mode/http）
  positive: 'tok-ok',
  negative: 'tok-err',
  header: 'tok-meta',
  link: 'tok-string',
  hr: 'tok-op',
  punctuation: 'tok-op',
}

/** CodeMirror 样式名 → 面板类名（取首个样式词，未知返回空串） */
export function cmStyleToClass(style: string): string {
  const first = String(style || '').trim().split(/\s+/)[0]
  if (!first) return ''
  return CM_STYLE_CLASS[first] || ''
}


/** HTML 转义（& < >） */
export function escHtml(t: string): string {
  return String(t).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

/** 合并重叠/相邻区间（升序），避免 <mark> 嵌套 */
export function mergeRanges(raw: CharRange[]): CharRange[] {
  const sorted = [...raw].sort((a, b) => a[0] - b[0] || a[1] - b[1])
  const out: CharRange[] = []
  for (const r of sorted) {
    const last = out[out.length - 1]
    if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1])
    else out.push([r[0], r[1]])
  }
  return out
}

/**
 * 计算命中关键字在某行内的字符区间。
 * 先整段匹配 MatchText 片段；失败则按标识符 token（≥2 字符）逐个匹配（见文件头说明）。
 * @param line 原始代码行
 * @param seg  该行对应的 MatchText 片段（多行命中时由调用方按行偏移切分）
 */
export function findHitRanges(line: string, seg: string): CharRange[] {
  const raw: CharRange[] = []
  const add = (needle: string): void => {
    if (needle.length < 2 || raw.length >= 12) return
    let from = 0
    while (raw.length < 12) {
      const at = line.indexOf(needle, from)
      if (at < 0) break
      raw.push([at, at + needle.length])
      from = at + needle.length
    }
  }
  const s = String(seg || '').replace(/\r/g, '')
  if (s.trim()) add(s.trim())
  if (raw.length === 0 && s.trim()) {
    const toks = s.match(/[A-Za-z_$][\w$]*/g) || []
    for (const tk of toks) if (tk.length >= 2) add(tk)
  }
  return mergeRanges(raw)
}

/**
 * 用「CodeMirror 分词结果 + 命中区间」合成一行 HTML（2026-09-13 新增）。
 *
 * segments 来自 tokenizeCodeToLines（CodeMirror runMode 对整个文件分词后按行切分）；
 * 命中区间由 findHitRanges 计算。二者在字符级别叠加：命中处输出 <mark class="tok-hit">，
 * 其余按 token 类名输出 <span class="tok-*">。
 *
 * segments 为空（无可用语言模式）时回退到内置通用分词 highlightCodeLine。
 */
export function segmentsToLineHtml(line: string, segments: CodeSeg[], ranges: CharRange[] = []): string {
  if (!segments || segments.length === 0) return highlightCodeLine(line, ranges)
  const out: string[] = []
  // 输出原文片段（start=该片段在原行中的起始下标）
  const putSeg = (text: string, start: number, cls: string): void => {
    if (!text) return
    const cut = (t: string, mark: boolean): void => {
      if (!t) return
      const body = escHtml(t)
      if (mark) out.push(`<mark class="tok-hit">${body}</mark>`)
      else if (cls) out.push(`<span class="${cls}">${body}</span>`)
      else out.push(body)
    }
    const marks = ranges.filter(r => r[1] > start && r[0] < start + text.length)
    if (marks.length === 0) { cut(text, false); return }
    let pos = start
    for (const r of marks) {
      const s = Math.max(r[0], start), e = Math.min(r[1], start + text.length)
      if (s > pos) cut(line.slice(pos, s), false)
      if (e > s) cut(line.slice(s, e), true)
      pos = e
    }
    if (pos < start + text.length) cut(line.slice(pos, start + text.length), false)
  }

  let at = 0
  for (const seg of segments) {
    putSeg(seg.text, at, seg.cls)
    at += seg.text.length
  }
  // 防御：分词未覆盖整行时补齐剩余原文
  if (at < line.length) putSeg(line.slice(at), at, '')
  return out.join('')
}

/**
 * 行内高亮：注释/字符串/数字/关键字着色，命中区间叠加 <mark class="tok-hit">。
 * @param line   原始代码行
 * @param ranges 命中字符区间（findHitRanges 的结果；可为空=仅 token 着色）
 */
export function highlightCodeLine(line: string, ranges: CharRange[] = []): string {
  const out: string[] = []
  // 输出一段原文（at=该段在原行中的起始下标）；与命中区间相交处包 mark
  const emit = (raw: string, at: number, cls = ''): void => {
    if (!raw) return
    const put = (text: string, mark: boolean): void => {
      if (!text) return
      const body = escHtml(text)
      if (mark) out.push(`<mark class="tok-hit">${body}</mark>`)
      else if (cls) out.push(`<span class="${cls}">${body}</span>`)
      else out.push(body)
    }
    const marks = ranges.filter(r => r[1] > at && r[0] < at + raw.length)
    if (marks.length === 0) { put(raw, false); return }
    let pos = at
    for (const r of marks) {
      const s = Math.max(r[0], at), e = Math.min(r[1], at + raw.length)
      if (s > pos) put(line.slice(pos, s), false)
      put(line.slice(s, e), true)
      pos = e
    }
    if (pos < at + raw.length) put(line.slice(pos, at + raw.length), false)
  }
  let i = 0
  const n = line.length
  while (i < n) {
    const rest = line.slice(i)
    const c = line[i]
    // 注释：到行尾
    if (rest.startsWith('//') || rest.startsWith('#')) { emit(rest, i, 'tok-comment'); break }
    // 字符串：单/双/反引号，支持反斜杠转义（未闭合则到行尾）
    if (c === '"' || c === '\'' || c === '`') {
      let j = i + 1
      while (j < n && line[j] !== c) { if (line[j] === '\\') j++; j++ }
      const end = Math.min(j + 1, n)
      emit(line.slice(i, end), i, 'tok-string')
      i = end
      continue
    }
    // 数字
    const num = rest.match(/^(\d+(\.\d+)?)/)
    if (num) { emit(num[1], i, 'tok-num'); i += num[1].length; continue }
    // 标识符 / 关键字
    const id = rest.match(/^[A-Za-z_$][\w$]*/)
    if (id) {
      emit(id[0], i, CODE_KEYWORDS.test(id[0]) ? 'tok-kw' : '')
      i += id[0].length
      continue
    }
    emit(c, i, '')
    i++
  }
  return out.join('')
}
