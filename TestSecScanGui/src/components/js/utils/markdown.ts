// ============================================================================
// markdown.ts —— 极简 Markdown → HTML 渲染（无第三方依赖）
// ============================================================================
// 2026-09-13 抽为公共工具：原先仅在 AI 渗透面板内联一份（renderMd），
// 现扫描结果的「AI 验证详情」也要渲染同一份 AI 报告，故提取为单一实现避免两处漂移。
//
// 支持：ATX 标题（#~######）、无序列表（- / *）、代码块（```）、行内代码（`x`）、加粗（**x**）、
//       段落、**图片**（2026-11-07 新增：![alt](src)，插件详情页截图用——src 限
//       tss-plugin:// / http(s) / data:image / 根相对路径白名单，alt/src 全部转义，
//       非白名单协议整体丢弃，输出可安全用于 v-html）。
// 不支持：表格/有序列表/链接/引用（AI 报告以标题+段落+列表+代码块为主，够用即可）。
// ============================================================================

/** HTML 转义，防止 AI 报告内容注入标签 */
function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

/** 属性值转义（img 的 src/alt 放进双引号属性，引号必须额外处理） */
function escapeAttr(s: string): string {
  return escapeHtml(s).replace(/"/g, '&quot;')
}

/** 图片 src 协议白名单：宿主插件协议 / http(s) / 图片 data URI / 根相对路径 */
const IMG_SRC_RE = /^(tss-plugin:|https?:|data:image\/|\/)/i

/** 行内格式：图片、`code` 与 **bold** */
function inlineFormat(s: string): string {
  return s
    .replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (_, alt: string, src: string) => {
      if (!IMG_SRC_RE.test(src)) return '' //非白名单协议：整个图片语法丢弃（不留原文）
      return `<img src="${escapeAttr(src)}" alt="${escapeAttr(alt)}" loading="lazy" />`
    })
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
}

/**
 * 把 Markdown 文本渲染为可安全放入 v-html 的 HTML 片段。
 * @param md Markdown 原文（空则返回空串）
 */
export function renderMarkdown(md: string): string {
  if (!md) return ''
  const lines = md.split(/\r?\n/)
  const out: string[] = []
  let inCode = false
  let inList = false

  for (const line of lines) {
    if (line.startsWith('```')) {
      if (inCode) {
        out.push('</code></pre>')
        inCode = false
      } else {
        out.push('<pre class="md-code"><code>')
        inCode = true
      }
      continue
    }
    if (inCode) {
      out.push(escapeHtml(line))
      continue
    }
    if (/^#{1,6}\s+/.test(line)) {
      if (inList) {
        out.push('</ul>')
        inList = false
      }
      const m = line.match(/^(#{1,6})\s+(.*)$/)!
      out.push(`<h${m[1].length}>${inlineFormat(escapeHtml(m[2]))}</h${m[1].length}>`)
      continue
    }
    if (/^[-*]\s+/.test(line)) {
      if (!inList) {
        out.push('<ul>')
        inList = true
      }
      out.push(`<li>${inlineFormat(escapeHtml(line.replace(/^[-*]\s+/, '')))}</li>`)
      continue
    }
    if (line.trim() === '') {
      if (inList) {
        out.push('</ul>')
        inList = false
      }
      continue
    }
    if (inList) {
      out.push('</ul>')
      inList = false
    }
    out.push(`<p>${inlineFormat(escapeHtml(line))}</p>`)
  }
  if (inList) out.push('</ul>')
  if (inCode) out.push('</code></pre>')
  return out.join('\n')
}
