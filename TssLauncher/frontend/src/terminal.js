// 前端侧 xterm 终端管理：每运行配置一个 Terminal 实例，切换 Tab 时重新挂载 DOM。
import { Terminal } from '@xterm/xterm'
import * as FitAddonNS from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { call, openTermStream } from './api'
import { t } from './i18n'
import { cssVar, onBaseThemeChange } from './theme'
import './terminal.css'

// addon-fit 的 ESM 入口是 `export class FitAddon`（默认导出为同一个类），
// 旧版 CJS 产物则是 `exports.FitAddon`。曾写成 `new FitAddon.FitAddon()`：
// 命名空间下取到 undefined ⇒ mountTerm 在 open() 之前就抛 TypeError ⇒ 终端区永远空白。
const FitAddonCtor = FitAddonNS.FitAddon
  || (FitAddonNS.default && FitAddonNS.default.FitAddon)
  || FitAddonNS.default

// xterm 不吃 CSS：主题从 style.css 的 --tss-term-* 变量里现读，与底部面板（LogPanel）同一套配色，
// 亮 / 暗主题下终端和页面保持一致。
export function termTheme() {
  const v = (name, fallback) => cssVar(name) || fallback
  return {
    background: v('--tss-term-bg', '#fbfcfe'),
    foreground: v('--tss-term-fg', '#1e293b'),
    cursor: v('--tss-term-accent', '#0369a1'),
    cursorAccent: v('--tss-term-bg', '#fbfcfe'),
    selectionBackground: v('--tss-term-chip', '#e2e8f0'),
    // ANSI 16 色沿用 xterm 默认调色板，程序输出的彩色日志在两套主题下都可读
  }
}

const map = {} // id -> { term, fit, el, stream, pendingResize }
if (typeof window !== 'undefined') window.__tssTerm = map // 联调探针（浏览器控制台可直接看 term/连接状态）

// 主题切换：给所有已打开的终端换色（不用重建实例，连接与回滚缓冲都保留）
onBaseThemeChange(() => {
  const theme = termTheme()
  for (const id of Object.keys(map)) {
    try { map[id].term.options.theme = theme } catch { /* 实例正在销毁 */ }
  }
})

// 把 id 的终端挂到 container（不存在则创建；后端 WS 连接时自动拉起 ConPTY 会话并回放积压）。
// 击键与输出走 WebSocket 双向实时通道。
export function mountTerm(id, container) {
  // 同一容器只放当前 Tab 的终端：其余 Tab 的 DOM 先摘掉（曾两块终端叠在同一容器里）
  for (const other of Object.keys(map)) {
    if (other !== id && map[other].el.parentNode === container) container.removeChild(map[other].el)
  }
  if (map[id]) {
    if (map[id].el.parentNode !== container) container.appendChild(map[id].el)
    if (!map[id].stream) reopenStream(id, map[id], true)
    map[id].term.focus()
    fitTerm(id)
    return map[id]
  }
  const el = document.createElement('div')
  el.className = 'tss-term-host'
  container.appendChild(el)
  const term = new Terminal({
    cursorBlink: true,
    fontSize: 13,
    fontFamily: 'Consolas, "Cascadia Mono", monospace',
    theme: termTheme(),
    scrollback: 5000,
    scrollbarWidth: 8,
    allowProposedApi: true,
  })
  const fit = new FitAddonCtor()
  term.loadAddon(fit)
  term.open(el)
  map[id] = { term, fit, el, stream: null, pendingResize: null }

  // ★击键/resize 只在此注册一次（reopenStream 只换流，重复注册会一个键发两次）
  term.onData((d) => map[id].stream && map[id].stream.sendInput(d))
  term.onResize(({ cols, rows }) => sendResize(id, cols, rows))

  // ★不要在 mousedown 上 preventDefault：那会连带禁止 xterm 里用鼠标拖选文本（复制全靠它）。
  // 右键菜单：复制 / 粘贴 / 停止 / 清屏 / 重启终端（xterm 自身没有菜单）
  el.addEventListener('contextmenu', (e) => { e.preventDefault(); showMenu(id, map[id], e.clientX, e.clientY) })

  reopenStream(id, map[id], false)
  fitTerm(id)
  return map[id]
}

// ============================================================ 右键菜单
let menuEl = null
function hideMenu() {
  if (menuEl) { menuEl.remove(); menuEl = null }
}
if (typeof document !== 'undefined') {
  document.addEventListener('mousedown', (e) => { if (menuEl && !menuEl.contains(e.target)) hideMenu() })
  document.addEventListener('keydown', (e) => { if (menuEl && e.key === 'Escape') hideMenu() }, true)
  window.addEventListener('blur', hideMenu)
  document.addEventListener('scroll', hideMenu, true)
}

async function copySelection(term) {
  const sel = term.getSelection()
  if (!sel) return
  try { await navigator.clipboard.writeText(sel) } catch { try { term.copySelection() } catch {} }
}

async function pasteTo(term, entry) {
  let text = ''
  try { text = await navigator.clipboard.readText() } catch { text = '' }
  if (!text) {
    // 旧路径：往临时 textarea 里执行 paste（部分浏览器/策略下可用）
    const ta = document.createElement('textarea')
    ta.style.cssText = 'position:fixed;left:-9999px;top:0'
    document.body.appendChild(ta); ta.focus()
    try { document.execCommand('paste'); text = ta.value } catch {}
    ta.remove()
  }
  if (!text) { toastPasteDenied(); return }
  // 先清掉菜单/焦点带来的选区，再交给 xterm 的粘贴路径（与 Ctrl+V 行为一致）
  term.paste(text.replace(/\r\n/g, '\r'))
  if (entry && entry.stream && entry.stream.ready()) term.focus()
}

let toastCb = null
export function onTermToast(fn) { toastCb = fn }
function toastPasteDenied() { if (toastCb) toastCb() }

function showMenu(id, entry, x, y) {
  hideMenu()
  if (!entry) return
  const term = entry.term
  const hasSel = !!term.getSelection()
  const live = entry.stream && entry.stream.ready()
  const items = [
    { key: 'menuCopy', label: t('menuCopy'), hint: 'Ctrl+C', disabled: !hasSel,
      run: () => copySelection(term) },
    { key: 'menuPaste', label: t('menuPaste'), hint: 'Ctrl+V', disabled: !live,
      run: () => pasteTo(term, entry) },
    { sep: true },
    { key: 'menuStop', label: t('menuStop'), hint: 'Ctrl+C', disabled: !live,
      run: () => entry.stream && entry.stream.sendInput('\x03') },
    { key: 'menuClear', label: t('menuClear'), disabled: !live,
      // 清屏后回车一次，让 shell 重新给出提示符
      run: () => { term.clear(); entry.stream && entry.stream.sendInput('\r') } },
    { key: 'menuRestart', label: t('menuRestart'),
      run: () => restartTerm(id, entry) },
  ]
  const m = document.createElement('div')
  m.className = 'tss-term-menu'
  for (const it of items) {
    if (it.sep) { const s = document.createElement('div'); s.className = 'sep'; m.appendChild(s); continue }
    const b = document.createElement('button')
    b.type = 'button'
    b.disabled = !!it.disabled
    b.innerHTML = '<span></span><i></i>'
    b.firstChild.textContent = it.label
    b.lastChild.textContent = it.hint || ''
    b.addEventListener('click', () => { hideMenu(); term.focus(); it.run() })
    m.appendChild(b)
  }
  document.body.appendChild(m)
  const r = m.getBoundingClientRect()
  m.style.left = Math.min(x, window.innerWidth - r.width - 8) + 'px'
  m.style.top = Math.min(y, window.innerHeight - r.height - 8) + 'px'
  menuEl = m
}

// 重启终端：结束旧 shell（连同它下面的全部进程）并新建会话——卡死的程序用这招一定停得掉。
function restartTerm(id, entry) {
  if (entry.stream) { entry.stream.close(); entry.stream = null }
  try { entry.term.reset() } catch {}
  call('StopTerminal', id).catch(() => {}).finally(() => {
    if (map[id] === entry) reopenStream(id, entry, true)
  })
}

// 尺寸上行：连接未建立时先暂存，onopen 后补发（ConPTY 初始为 100x30，
// 首次 fit 早于 WS open ⇒ 尺寸上行丢失 ⇒ 换行位置错乱）。
function sendResize(id, cols, rows) {
  const s = map[id]
  if (!s) return
  s.pendingResize = { cols, rows }
  if (s.stream && s.stream.ready()) s.stream.sendResize(cols, rows)
}

// 终端双向 WebSocket：击键即时上行，ConPTY 输出即时下行（只换流，不动事件绑定）。
// 异常断线自动重连：重连会回放服务端积压，所以先 term.reset() 清屏再回放，避免画面重复。
function reopenStream(id, entry, isReconnect) {
  if (entry.stream) { entry.stream.close(); entry.stream = null }
  if (isReconnect) { try { entry.term.reset() } catch {} }
  let retried = false
  const handle = openTermStream(id, (chunk) => {
    if (map[id] === entry) entry.term.write(chunk)
  }, {
    onopen: () => {
      handle.markOpened()
      if (entry.pendingResize) handle.sendResize(entry.pendingResize.cols, entry.pendingResize.rows)
      if (map[id] === entry) entry.term.focus()
    },
    // 非本端主动关闭（服务端会话结束/溢出断开/网络抖动）⇒ 重连并重放
    onclose: () => scheduleReconnect(),
    onerror: () => scheduleReconnect(),
  })
  entry.stream = handle
  let opened = false
  function scheduleReconnect() {
    if (retried || map[id] !== entry) return
    retried = true
    if (entry.stream === handle) entry.stream = null
    // 从未 open 过：可能是后端在建连前就拒绝（工作目录不存在等，WS 拿不到 400 正文）。
    // 调一次 REST 拿原因写进终端；若只是后端暂时不在线（网络类错误）则照常重试。
    // ★曾把"后端重启瞬间的网络错误"也当成终态写进终端并停止重连 ⇒ 重启后终端永久断开。
    if (!opened) {
      call('EnsureTerminal', id).then(() => retryLater(300), (e) => {
        if (map[id] !== entry || entry.stream) return
        if (e instanceof TypeError) { retryLater(300); return }
        entry.term.write('\r\n\x1b[31m[' + e.message + ']\x1b[0m\r\n')
      })
      return
    }
    // 曾正常连过（服务端会话结束/溢出断开/后端重启/网络抖动）⇒ 重连并重放
    retryLater(800)
  }
  function retryLater(delay) {
    if (map[id] !== entry || entry.stream) return
    setTimeout(() => {
      if (map[id] === entry && !entry.stream) reopenStream(id, entry, true)
    }, delay)
  }
  handle.markOpened = () => { opened = true }
}

export function fitTerm(id) {
  const s = map[id]
  if (!s) return
  try {
    // 容器不可见（v-show 隐藏）/未布局时 fit 会得到 NaN，直接跳过
    const d = s.fit.proposeDimensions()
    if (!d || !d.cols || !d.rows) return
    s.fit.fit()
  } catch { /* 容器未布局时跳过 */ }
}

export function destroyTerm(id) {
  const s = map[id]
  if (!s) return
  if (s.stream) s.stream.close()
  try { s.term.dispose() } catch {}
  if (s.el.parentNode) s.el.parentNode.removeChild(s.el)
  delete map[id]
}
