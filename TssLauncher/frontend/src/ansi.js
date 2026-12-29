// 把带 ANSI 转义序列的文本转成带样式的 HTML（运行输出用）。
// pnpm/vite/go 等工具在输出里带 ESC[32m、ESC[1m、ESC[22m 这类 SGR 序列（前景色/加粗/取消加粗…），
// 直接按纯文本显示就是一串 "[32m" 乱码。终端模式由 xterm 自己解析，这里给 <pre> 日志区用。
//
// 每行单独转换；程序常在一行结尾不写"复位"（ESC[0m），所以把行末的样式状态带到下一行
// （ansiToHtml 返回 state，下次调用传回来）。

// 0-7 标准、8-15 高亮（终端标准配色；日志区是深色底，取偏亮的一组保证可读）
const FG = ['#94a3b8', '#f87171', '#4ade80', '#facc15', '#60a5fa', '#c084fc', '#2dd4bf', '#f1f5f9',
  '#64748b', '#ef4444', '#22c55e', '#eab308', '#3b82f6', '#a855f7', '#14b8a6', '#ffffff']
const BG = ['#000000', '#ef4444', '#22c55e', '#eab308', '#3b82f6', '#a855f7', '#14b8a6', '#ffffff',
  '#64748b', '#f87171', '#4ade80', '#facc15', '#60a5fa', '#c084fc', '#2dd4bf', '#ffffff']

function esc(s) {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

// 256 色中的 16-231：6x6x6 色立方
function cube256(n) {
  if (n >= 232) { const v = 8 + (n - 232) * 10; return 'rgb(' + v + ',' + v + ',' + v + ')' }
  const i = n - 16
  const lv = (x) => (x === 0 ? 0 : 55 + x * 40)
  return 'rgb(' + lv(Math.floor(i / 36)) + ',' + lv(Math.floor(i / 6) % 6) + ',' + lv(i % 6) + ')'
}

function cssOf(st) {
  const parts = []
  if (st.bold) parts.push('font-weight:700')
  if (st.dim) parts.push('opacity:.7')
  if (st.italic) parts.push('font-style:italic')
  if (st.underline) parts.push('text-decoration:underline')
  if (st.fg) parts.push('color:' + st.fg)
  if (st.bg) parts.push('background:' + st.bg)
  return parts.join(';')
}

// 解析一串 SGR 参数（"1;32" → {bold, fg}），就地修改 st。
function applySGR(params, st) {
  const p = params === '' ? [0] : params.split(';').map((x) => parseInt(x, 10) || 0)
  for (let i = 0; i < p.length; i++) {
    const c = p[i]
    if (c === 0) { st.bold = st.dim = st.italic = st.underline = false; st.fg = ''; st.bg = '' }
    else if (c === 1) st.bold = true
    else if (c === 2) st.dim = true
    else if (c === 3) st.italic = true
    else if (c === 4) st.underline = true
    else if (c === 22) { st.bold = false; st.dim = false }
    else if (c === 23) st.italic = false
    else if (c === 24) st.underline = false
    else if (c >= 30 && c <= 37) st.fg = FG[c - 30]
    else if (c === 39) st.fg = ''
    else if (c >= 40 && c <= 47) st.bg = BG[c - 40]
    else if (c === 49) st.bg = ''
    else if (c >= 90 && c <= 97) st.fg = FG[c - 90 + 8]
    else if (c >= 100 && c <= 107) st.bg = BG[c - 100 + 8]
    else if (c === 38 || c === 48) { // 扩展色：38;5;n / 38;2;r;g;b
      const color = c === 38 ? 'fg' : 'bg'
      if (p[i + 1] === 5 && p[i + 2] !== undefined) {
        st[color] = p[i + 2] < 16 ? (c === 38 ? FG : BG)[p[i + 2]] : cube256(p[i + 2])
        i += 2
      } else if (p[i + 1] === 2 && p[i + 4] !== undefined) {
        st[color] = 'rgb(' + p[i + 2] + ',' + p[i + 3] + ',' + p[i + 4] + ')'
        i += 4
      }
    }
  }
}

// 文本 → { html, state }。state 是行末样式，下一行传入可延续。
export function ansiToHtml(text, state) {
  const st = Object.assign({ bold: false, dim: false, italic: false, underline: false, fg: '', bg: '' }, state || {})
  let out = ''
  let open = false
  let css = cssOf(st)
  const sync = () => {
    const now = cssOf(st)
    if (now === css) return
    if (open) out += '</span>'
    css = now
    if (css) { out += '<span style="' + css + '">'; open = true } else open = false
  }
  if (css) { out += '<span style="' + css + '">'; open = true }
  // CSI(ESC[...m 等)、OSC(ESC]...BEL/ESC\) 以及其它单字符转义（BEL 等）一并吃掉
  const re = /\x1b\[([0-9;]*)m|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)?|\x1b\[[0-9;?]*[A-LN-Za-ln-z~]|\x1b[@-Z\\-_]|[\x00-\x08\x0b-\x1f\x7f]/g
  let last = 0
  let m
  while ((m = re.exec(text)) !== null) {
    out += esc(text.slice(last, m.index))
    if (m[1] !== undefined) { applySGR(m[1], st); sync() }
    last = re.lastIndex
  }
  out += esc(text.slice(last))
  if (open) out += '</span>'
  return { html: out, state: st }
}
