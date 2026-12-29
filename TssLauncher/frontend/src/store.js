// 全局状态 + 动作（轻量 store：reactive/ref + 组合函数，不引 pinia）
import { ref, reactive, computed } from 'vue'
import { call, dbg } from './api'
import { t, lang, setLang } from './i18n'
import { themeMode, baseTheme, setThemeMode } from './theme'
import * as terminal from './terminal'

const comps = ref([])
const states = reactive({})
const activeId = ref(null)
const modeMap = reactive({})            // id -> 'term'(默认) | 'log'
const closedGroups = ref(JSON.parse(localStorage.getItem('tss-groups-closed') || '[]'))
const editing = ref(null)               // 编辑中的配置副本；null=弹窗关闭
const isNewDraft = ref(false)
const confirmMsg = ref(null)
let confirmCb = null
const toastMsg = ref(''), toastErr = ref(false)
const cfgText = ref('')
const autoscroll = ref(true)
const logH = ref(parseInt(localStorage.getItem('tss-logh') || '320', 10))
const dragging = ref(false)
let toastTimer = null

// ---- 页面 / 视图（应用壳：左侧导航在「运行 / 设置」间切换；以后加功能 = 加一个导航项）----
const page = ref('run')                 // 'run' | 'settings'
const density = ref(localStorage.getItem('tss-density') === 'compact' ? 'compact' : 'comfort')
function setDensity(d) {
  density.value = d === 'compact' ? 'compact' : 'comfort'
  localStorage.setItem('tss-density', density.value)
}
const runningCount = computed(() => comps.value.filter((c) => state(c.id).status === 'running').length)

// ★LogPanel 的模板 ref 借用这批对象（ref="logEl" 填充 setup 作用域同名 ref，
// 同一对象即同步 store）——曾因漏定义导致 store.logEl=undefined ⇒ 全界面静态
const logEl = ref(null)     // <pre> 运行输出区
const termWrap = ref(null)  // 终端容器（mountTerm 挂载点）
const termEl = ref(null)    // 终端内层 div

const mode = computed(() => modeMap[activeId.value] || 'term')

// ---- 基础 UI ----
function toast(msg, isErr) {
  toastMsg.value = msg
  toastErr.value = !!isErr
  clearTimeout(toast.__t)
  toast.__t = setTimeout(() => { toastMsg.value = '' }, 3500)
}
async function safe(fn, errKey) {
  try { return await fn() }
  catch (e) { toast(t(errKey || 'opFail') + ': ' + e, true); return null }
}
function askConfirm(msg) {
  return new Promise((resolve) => { confirmMsg.value = msg; confirmCb = resolve })
}
function confirmResolve(v) { confirmMsg.value = null; if (confirmCb) confirmCb(v) }

// ---- 状态 ----
function state(id) {
  return states[id] || { status: 'stopped', pid: 0, exitInfo: '', restarts: 0 }
}
function statusText(s) {
  return { stopped: t('started'), running: t('statusRunning'), exited: t('exited'),
           crashed: t('crashed'), failed: t('failed') }[s] || s
}
function statusColor(s) {
  return { running: 'var(--green)', crashed: 'var(--red)', failed: 'var(--red)',
           exited: 'var(--amber)', stopped: 'var(--gray)' }[s] || 'var(--gray)'
}
function infoLine(id) {
  const st = state(id); const bits = []
  if (st.pid > 0) bits.push('pid=' + st.pid)
  if (st.exitInfo) bits.push(st.exitInfo)
  if (st.restarts > 0) bits.push('⟳ ' + st.restarts)
  return bits.join(' · ') || '—'
}

const groups = computed(() => {
  const order = [], by = {}
  for (const c of comps.value) {
    const g = (c.group || '').trim() || t('untitled')
    if (!by[g]) { by[g] = []; order.push(g) }
    by[g].push(c)
  }
  return order.map((name) => ({
    name,
    items: by[name],
    running: by[name].filter((c) => state(c.id).status === 'running').length,
  }))
})
const groupNames = computed(() => groups.value.map((g) => g.name))
function toggleGroup(name) {
  const arr = closedGroups.value
  const i = arr.indexOf(name)
  if (i >= 0) arr.splice(i, 1); else arr.push(name)
  localStorage.setItem('tss-groups-closed', JSON.stringify(arr))
}

// ---- Tab / 模式 ----
function switchTab(id) {
  activeId.value = id
}
function setMode(m) {
  modeMap[activeId.value] = m
}
// ★卡片「>_ 终端」= 把下方面板切到该配置的 Tab 并显示交互式终端
//（不再弹外部 cmd 黑框；每个 Tab 打开默认就是 cmd 交互效果）
function focusTerminal(id) {
  activeId.value = id
  modeMap[id] = 'term'
}

// ---- 日志（LogPanel 订阅 comp:log 事件自行追加） ----
const compLogSubs = []
function onCompLog(fn) { compLogSubs.push(fn) }
function clearLog() { /* LogPanel 自己清（持有 DOM） */ }

// ---- 动作 ----
async function doAct(method, id) {
  const r = await safe(() => call(method, id), 'opFail')
  // REST 返回 {message}；曾直接 toast(对象) ⇒ 提示框显示原始 JSON
  if (r !== null) toast((r && r.message) || String(r))
  pollStatus()
}
// 启动/重启后自动切到该配置的「运行输出」，第一时间能看到进程日志。
function doRun(method, id) {
  modeMap[id] = 'log'
  activeId.value = id
  return doAct(method, id)
}
async function startAll() {
  toast(t('startingAll'))
  const r = await safe(() => call('StartAll'), 'opFail')
  if (r !== null) toast((r && r.message) || t('allStarted'))
  pollStatus()
}
async function stopAll() {
  const r = await safe(() => call('StopAll'), 'opFail')
  if (r !== null) toast((r && r.message) || t('allStopped'))
  pollStatus()
}
async function pollStatus() {
  try {
    const rows = await call('GetStatus')
    for (const k of Object.keys(states)) delete states[k]
    for (const row of rows) states[row.id] = row
  } catch { /* 未就绪静默 */ }
}

// ---- 配置编辑 ----
// 运行方式：go / node / python / custom。配置文件里 exe+args 才是真正执行的命令；
// kind/target/script 只是给编辑弹窗用的"结构化视图"。老配置没有 kind ⇒ 按命令反推。
function inferKind(c) {
  const args = (c.args || '').trim()
  const exe = (c.exe || '').trim().toLowerCase()
  const body = /^\/c\s+(.*)$/i.exec(args)
  const inner = ((body ? body[1] : args) || '').trim()
  const empty = { kind: 'custom', target: '', script: '', extraArgs: '', runKind: 'dir' }
  if (c.kind) {
    return { ...empty, kind: c.kind, target: c.target || '', script: c.script || '',
             extraArgs: c.extraArgs || '', runKind: c.runKind || goRunKind(c.target || '') }
  }
  const g = /^go\s+run\s+(\S+)(?:\s+(.*))?$/.exec(inner)
  if (g) return { ...empty, kind: 'go', target: g[1], extraArgs: g[2] || '', runKind: goRunKind(g[1]) }
  if (/^(pnpm|npm|yarn|npx|node|bun|vite)(\s|$)/.test(inner) || /\.(cmd|bat|js|mjs|ts)$/.test(exe))
    return { ...empty, kind: 'node', script: inner || exe }
  if (/^(py|python\d*)\.exe$/.test(exe)) {
    const p = /^(\S+)(?:\s+(.*))?$/.exec(args)
    return { ...empty, kind: 'python', target: p ? p[1] : '', extraArgs: p ? p[2] || '' : '' }
  }
  return empty
}

// Go 的运行种类：file（单个 .go 文件）/ dir（包目录，. 或 ./cmd/app）/ pkg（导入路径）。
// 老配置没有 runKind ⇒ 按目标写法反推。
function goRunKind(target) {
  const t = (target || '').trim()
  if (t === '') return 'dir'
  if (/\.go$/i.test(t)) return 'file'
  if (t === '.' || t.startsWith('./') || t.startsWith('.\\') || /^[A-Za-z]:[\\/]/.test(t)) return 'dir'
  return 'pkg'
}

// 由"运行方式 + 目录 + 目标"拼出真正执行的 exe / args（保存与预览共用同一规则）。
// go / node 经 cmd /c 转发：pnpm 等是 .cmd shim，直接 CreateProcess 不稳定。
function buildCommand(e) {
  const dir = (e.workDir || '').trim()
  const extra = (e.extraArgs || '').trim()
  switch (e.kind) {
    case 'go': {
      // 目录：留空 = 项目根；文件 / 软件包：目标必填（保存时校验）
      const target = (e.target || '').trim() || (e.runKind === 'file' || e.runKind === 'pkg' ? '' : '.')
      return { exe: 'cmd', args: target ? '/c go run ' + target + (extra ? ' ' + extra : '') : '', dir }
    }
    case 'node': {
      const script = (e.script || '').trim()
      return { exe: 'cmd', args: script ? '/c ' + script : '', dir }
    }
    case 'python': {
      const file = (e.target || '').trim()
      return { exe: 'python', args: [file, extra].filter(Boolean).join(' '), dir }
    }
    default:
      return { exe: (e.exe || '').trim(), args: (e.args || '').trim(), dir }
  }
}

function editCfg(c) {
  isNewDraft.value = false
  editing.value = { ...c, ...inferKind(c), envText: (c.env || []).join('\n'), shell: c.shell || 'cmd' }
}
function addCfg() {
  isNewDraft.value = true
  editing.value = { id: 'comp-' + Date.now(), name: t('addNew'), group: t('groupCustom'),
    kind: 'go', runKind: 'dir', target: '', script: '', extraArgs: '',
    shell: 'cmd', enabled: false, exe: '', args: '', workDir: '',
    env: [], envText: '', autoRestart: false }
}
function cancelEdit() { editing.value = null; isNewDraft.value = false }
async function saveEdit() {
  const e = editing.value
  if (!e) return
  // 校验：结构化方式必须填齐（否则保存出一个跑不起来的空命令）
  const cmd = buildCommand(e)
  const goMissing = !cmd.dir ? 'fDir'
    : ((e.runKind === 'file' || e.runKind === 'pkg') && !cmd.args) ? 'fTarget' : ''
  const missing = { go: goMissing,
                    node: !cmd.dir ? 'fDir' : (!cmd.args ? 'fScript' : ''),
                    python: !cmd.dir ? 'fDir' : (!(e.target || '').trim() ? 'fFile' : ''),
                    custom: !cmd.exe ? 'fExe' : '' }[e.kind]
  if (missing) { toast(t('needField') + t(missing), true); return }
  const entry = {
    id: e.id, name: e.name.trim() || e.id, group: (e.group || '').trim(),
    kind: e.kind, runKind: e.kind === 'go' ? (e.runKind || 'dir') : '', shell: e.shell || 'cmd', enabled: e.enabled,
    exe: cmd.exe, args: cmd.args, workDir: cmd.dir,
    target: (e.target || '').trim(), script: (e.script || '').trim(), extraArgs: (e.extraArgs || '').trim(),
    env: e.envText.split('\n').map((s) => s.trim()).filter((s) => s && s.includes('=')),
    autoRestart: e.autoRestart,
  }
  // ★已有配置必须原位替换。曾写成"不存在才 push"⇒ 编辑已有配置后点保存，
  // 弹窗关了、toast 也提示已保存，但修改从未写进配置（真实联调抓到）。
  const idx = comps.value.findIndex((x) => x.id === e.id)
  if (idx >= 0) comps.value.splice(idx, 1, entry)
  else comps.value.push(entry)
  editing.value = null
  await saveAll()
}
async function delCfg(c) {
  if (!c) return
  if (!await askConfirm(t('delAsk1') + (c.name || c.id) + t('delAsk2'))) return
  comps.value = comps.value.filter((x) => x.id !== c.id)
  call('StopTerminal', c.id).catch(() => {})
  terminal.destroyTerm(c.id)
  if (activeId.value === c.id) switchTab(comps.value.length ? comps.value[0].id : null)
  await saveAll()
}
async function saveAll() {
  const r = await safe(() => call('SaveConfig', { components: comps.value }), 'saveFail')
  if (r === null) return false
  toast((r && r.message) || t('cfgSaved'))
  const cfg = await safe(() => call('GetConfig'), 'readFail')
  if (cfg) {
    comps.value = cfg.components || []
    if (!comps.value.some((c) => c.id === activeId.value)) {
      switchTab(comps.value.length ? comps.value[0].id : null)
    }
  }
  return true
}

// ---- 设置（端口 / MCP 服务）：settings 是编辑副本，savedJson 记录上次读回/保存的原样，用来算「有无改动」----
const settings = ref(null)              // { port, mcp: { enabled, apiKey } }
const currentPort = ref(0)              // 本次运行实际监听的端口
const cfgPath = ref('')
const buildStamp = ref('')
let savedJson = ''
const settingsDirty = computed(() => !!settings.value && JSON.stringify(settings.value) !== savedJson)

async function loadSettings() {
  const s = await safe(() => call('GetSettings'), 'readFail')
  if (!s) return null
  applySettings(s)
  return s
}
// applySettings：把服务端返回的设置同时写进编辑副本与「已保存」快照
function applySettings(s) {
  settings.value = { port: s.port, mcp: { enabled: !!s.mcp.enabled, apiKey: s.mcp.apiKey || '' } }
  currentPort.value = s.currentPort
  savedJson = JSON.stringify(settings.value)
}
function revertSettings() {
  if (savedJson) settings.value = JSON.parse(savedJson)
}
async function saveSettings() {
  const s = settings.value
  if (!s) return false
  const port = parseInt(s.port, 10)
  if (!(port >= 1 && port <= 65535)) { toast(t('port_invalid'), true); return false }
  const r = await safe(() => call('SaveSettings', { port, mcp: { enabled: !!s.mcp.enabled, apiKey: s.mcp.apiKey.trim() } }), 'opFail')
  if (r === null) return false
  applySettings(r)
  toast(t('settings_saved'))
  return true
}
// 生成 32 位十六进制的 Key（浏览器加密随机数）
function genKey() {
  const buf = new Uint8Array(16)
  crypto.getRandomValues(buf)
  return Array.from(buf, (b) => b.toString(16).padStart(2, '0')).join('')
}
async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    toast(t('mcp_copied'))
    return true
  } catch {
    toast(t('mcp_copy_fail'), true)
    return false
  }
}

// ---- 分隔条拖动 ----
let dragStartY = 0, dragStartH = 0
function startDrag(e) {
  dragging.value = true
  dragStartY = e.clientY
  dragStartH = logH.value
  const move = (ev) => {
    // 上限只给上方卡片留一条最小可见高度：分隔条可以一直往上拖到几乎满屏
    logH.value = Math.min(Math.max(dragStartH - (ev.clientY - dragStartY), 160),
                            window.innerHeight - 150)
  }
  const up = () => {
    dragging.value = false
    localStorage.setItem('tss-logh', String(logH.value))
    document.removeEventListener('mousemove', move)
    document.removeEventListener('mouseup', up)
  }
  document.addEventListener('mousemove', move)
  document.addEventListener('mouseup', up)
}

// ---- 初始化与事件 ----
async function init() {
  dbg('vue mounted')
  const cfg = await safe(() => call('GetConfig'), 'readFail')
  if (!cfg) return
  comps.value = cfg.components || []
  const pd = await safe(() => call('GetConfigPath'), '')
  const bi = await safe(() => call('GetBuildInfo'), '')
  cfgPath.value = (pd && pd.path) ? pd.path : ''
  buildStamp.value = (bi && bi.build) ? bi.build : ''
  // REST 接口返回对象：{path}/{build} 需解包（曾因直接拼接显示 [object Object]）
  cfgText.value = t('cfgPrefix') + (cfgPath.value || '?')
    + (buildStamp.value ? '  ·  build ' + buildStamp.value : '')
  dbg('init: config loaded, ' + comps.value.length + ' comps, build=' + (bi && bi.build))
  if (comps.value.length) switchTab(comps.value[0].id)
  await pollStatus()
  setInterval(pollStatus, 2000)
  await loadSettings()
  dbg('init: UI ready (status polling; log/term 走 WebSocket)')
}

export const store = {
  comps, states, activeId, mode, modeMap, closedGroups, groups, groupNames,
  toggleGroup, state, statusText, statusColor, infoLine, focusTerminal,
  editing, isNewDraft, confirmMsg, confirmResolve, askConfirm,
  toastMsg, toastErr, toast, cfgText, autoscroll, logH, dragging, startDrag,
  switchTab, setMode, doAct, doRun, startAll, stopAll, pollStatus,
  editCfg, addCfg, cancelEdit, saveEdit, delCfg, saveAll, init, onCompLog, clearLog, buildCommand, goRunKind,
  logEl, termWrap, termEl,
  lang, t, setLang, dbg,
  // 页面 / 视图 / 主题
  page, density, runningCount, setDensity, themeMode, baseTheme, setThemeMode,
  // 设置
  settings, settingsDirty, currentPort, cfgPath, buildStamp,
  loadSettings, saveSettings, revertSettings, genKey, copyText,
}
