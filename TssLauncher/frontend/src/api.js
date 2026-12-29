// 前端 API 层：REST 控制面 + WebSocket 数据面（日志流 / 终端双向流）
export const call = (m, ...args) => apiCall(m, args)

function post(path, body) {
  return fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  }).then(async (res) => {
    if (!res.ok) throw new Error(await res.text())
    const ct = res.headers.get('Content-Type') || ''
    return ct.includes('json') ? res.json() : res.text()
  })
}
function getJSON(path) {
  return fetch(path).then(async (res) => {
    if (!res.ok) throw new Error(await res.text())
    return res.json()
  })
}

async function apiCall(method, args) {
  switch (method) {
    case 'GetConfig':
      return getJSON('/api/config')
    case 'GetConfigPath':
      return getJSON('/api/config-path')
    case 'GetBuildInfo':
      return getJSON('/api/build-info')
    case 'ListDirs':
      return getJSON('/api/fs/dirs?path=' + encodeURIComponent(args[0] || ''))
    case 'ListEntries': // 文件模式：列目录 + 指定扩展名的文件
      return getJSON('/api/fs/entries?path=' + encodeURIComponent(args[0] || '') + '&ext=' + encodeURIComponent(args[1] || ''))
    case 'SaveConfig':
      return post('/api/save', { components: (args[0] && args[0].components) || args[0] })
    case 'GetStatus':
      return getJSON('/api/status')
    case 'GetLogBacklog':
      return getJSON('/api/logbacklog?id=' + encodeURIComponent(args[0]))
    case 'StartComponent':
      return post('/api/start', { id: args[0] })
    case 'StopComponent':
      return post('/api/stop', { id: args[0] })
    case 'RestartComponent':
      return post('/api/restart', { id: args[0] })
    case 'StartAll':
      return post('/api/startall')
    case 'StopAll':
      return post('/api/stopall')
    case 'OpenTerminal':
      return post('/api/openterminal', { id: args[0] })
    case 'EnsureTerminal':
      return post('/api/term/ensure', { id: args[0] })
    case 'WriteTerminal':
      return post('/api/term/write', { id: args[0], data: args[1] })
    case 'ResizeTerminal':
      return post('/api/term/resize', { id: args[0], cols: args[1], rows: args[2] })
    case 'StopTerminal':
      return post('/api/term/stop', { id: args[0] })
    case 'LogDebug':
      return post('/api/debug', { msg: args[0] })
    case 'GetSettings': // 端口 / MCP 服务设置（含当前实际端口、是否需重启）
      return getJSON('/api/settings')
    case 'SaveSettings':
      return post('/api/settings', args[0])
    default:
      throw new Error('unknown api: ' + method)
  }
}

// 运行日志实时流（WebSocket；返回 { close() } 句柄）
export function openLogStream(id, onLine) {
  const ws = new WebSocket(wsURL('/api/ws/log?id=' + encodeURIComponent(id)))
  ws.onmessage = (ev) => {
    try {
      const line = JSON.parse(ev.data)
      onLine(line.ts, line.text)
    } catch { /* 忽略 */ }
  }
  return { close: () => ws.close() }
}

// 终端双向流：onChunk(输出) / sendInput / sendResize。
// 返回 { ready(), sendInput, sendResize, close }；close() 之后再来的 onclose/onerror 不回调（避免误重连）。
export function openTermStream(id, onChunk, hooks) {
  let closed = false
  const ws = new WebSocket(wsURL('/api/ws/term?id=' + encodeURIComponent(id)))
  const send = (obj) => { if (ws.readyState === 1) ws.send(JSON.stringify(obj)) }
  ws.onmessage = (ev) => onChunk(ev.data)
  ws.onopen = () => hooks && hooks.onopen && hooks.onopen()
  ws.onclose = () => { if (!closed && hooks && hooks.onclose) hooks.onclose() }
  ws.onerror = () => { if (!closed && hooks && hooks.onerror) hooks.onerror() }
  return {
    state: () => ws.readyState,
    ready: () => ws.readyState === 1,
    sendInput: (data) => send({ type: 'input', data }),
    sendResize: (cols, rows) => send({ type: 'resize', cols, rows }),
    close: () => { closed = true; ws.close() },
  }
}

function wsURL(path) {
  const proto = location.protocol === 'https:' ? 'wss://' : 'ws://'
  return proto + location.host + path
}

// 联调埋点：写后端 debug.log
export function dbg(msg) {
  call('LogDebug', msg).catch(() => {})
}

if (typeof window !== 'undefined') {
  window.addEventListener('error', (e) => dbg('JS-ERROR: ' + e.message + ' @' + e.lineno))
  window.addEventListener('unhandledrejection', (e) => dbg('JS-REJECT: ' + e.reason))
}
