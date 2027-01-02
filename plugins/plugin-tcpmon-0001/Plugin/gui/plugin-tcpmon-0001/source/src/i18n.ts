/**
 * 多语言词典（cn/en）：宿主经 iframe src 的 ?lang=cn|en 注入，文案全部内嵌本文件。
 * TCP 数据监控器（第三方插件）：捕获 / 发送 / 说明 三页签全部文案。
 */
import { computed, ref } from 'vue'

const lang = (() => {
  try {
    const m = (globalThis.location.search || '').match(/[?&]lang=(cn|en)/)
    return m ? m[1] : 'cn'
  } catch { return 'cn' }
})()

export const locale = ref(lang === 'en' ? 'en' : 'cn')

const I18N = {
  cn: {
    title: 'TCP 数据监控器',
    subtitle: '按来源分页捕获 GUI 与控制器之间全部收发的 TCP 指令帧（不含二进制），支持关键字过滤与指令下发',
    tabGui: 'GUI', tabScan: '扫描节点', tabAi: 'AiAgent', tabCtl: '控制器',
    tabSend: '指令发送', tabAbout: '使用说明',
    // 头部状态芯片 = 本插件自身的启用状态（2026-10-13 起；此前那颗芯片是控制器连接状态）
    stateOn: '已启用', stateOff: '已停用',
    stateTip: '这是本插件的启用状态（与「插件商店」卡片的 已启用/已停用 同源）。在「插件商店 > 插件管理」里可停用本插件。',
    ctlOff: '控制器未连接',
    ctlOffTip: '控制器连接已断开：链路断了就不会有新的收发帧进入捕获列表（已捕获的历史帧仍可查看）。GUI 会自动重连，恢复后帧会继续流入。',
    monOn: '捕获中', monOff: '未捕获', monPaused: '已停止捕获',
    // ── 实时捕获 ──
    kwLabel: '捕获关键字', kwPh: '输入关键字后回车（匹配一~四级指令与数据文本）',
    kwAll: 'All', kwAllTip: '添加关键字 All = 捕获全部收发帧（不过滤）；不添加任何关键字时同样捕获全部。',
    kwAdd: '搜索', kwClear: '清空',
    dirAll: '全部方向', dirSend: '发出', dirRecv: '接收',
    nodeLabel: '节点过滤', nodeAll: '全部节点',
    nodeAllTip: '按四级指令（通常是目标节点 UUID）过滤；下拉列出捕获中见过的节点。',
    pause: '停止捕获', resume: '开始捕获', clear: '清空列表',
    captureOffTip: '默认处于「停止捕获」状态（不占用性能）：点击「开始捕获」后才向宿主订阅帧流；「停止捕获」会立即退订。',
    starting: '订阅中…',
    droppedN: '暂停期间丢弃 {n} 帧',
    framesN: '缓冲 {n} / {m} 帧',
    colDir: '方向', colCmd2: '二级指令', colCmd1: '一级指令', colCmd34: '三/四级指令', colSize: '大小', colTime: '时间',
    noFrames: '暂无帧：先点「开始捕获」，再给插件发一条指令试试「指令发送」页签',
    pausedEmpty: '当前未捕获（默认状态）。点上方「开始捕获」后开始接收数据。',
    binaryFrame: '（二进制帧，不显示内容）',
    truncated: '（超长截断）',
    detailTitle: '帧详情', detailJson: '格式化 JSON', detailRaw: '原始数据', copy: '复制', copied: '已复制',
    emptyJson: '（数据不是合法 JSON 文本，查看原始数据）',
    // ── 指令发送 ──
    sendTitle: '指令发送',
    sendSource: '发送来源',
    sendSourceTip: '选择这条数据包「从哪一端发出」。GUI 只能发 MainGui 通道，跨越到控制器/扫描节点/AiAgent 时由控制器按三级指令转发（见 tcp/TcpServer.go matchTarget 与 dispatch/GuiRelay.go）：留空=只由控制器处理；scan/aiagent=该类全部节点；也可把三级指令改成某个节点的 UUID 精确指定。回包按帧来源分流到本插件对应页签。',
    sendSourceNote: '寻址：一级 {c1}、三级 {c3}（三级填节点 UUID 可精确指定单个节点）',
    sendSourceCtlNote: '控制器本地处理（三级指令留空），回包落在「控制器」页签',
    srcGui: 'GUI 节点（本机，默认）',
    srcCtl: '控制器',
    srcScan: '扫描节点',
    srcAi: 'AiAgent',
    srcToScanWarn: '从扫描节点 / AiAgent 发出需要经控制器转发，二级指令必须是转发白名单里的指令（如 excCommand / httpReplay / modifyNode），当前「{c2}」不在白名单内，控制器会忽略该帧。',
    sendC1: '一级指令', sendC2: '二级指令', sendC3: '三级指令', sendC4: '四级指令',
    sendC1Tip: '帧的一级指令（通道）：MainGui = GUI 自身业务通道；ProcessedTraffic = 通用转发通道（控制器先处理、再按三级指令转发）。GUI 角色在传输层只被放行这两个通道，其它通道名会被丢弃——跨端转发请用「发送来源」+ 三级指令。',
    sendC2Tip: '二级指令是业务命令名（回包通道同名），如 GetTaskList / GetSetConfig / excCommand。',
    // 三级/四级指令语义与控制器 SendTcpDataJson 的寻址规则逐字一致（tcp/TcpServer.go matchTarget）
    sendC3Tip: '三级指令 = 最终目标发给谁：留空 = 只发给控制器；gui = 所有 GUI 节点；scan = 所有扫描节点；aiagent = 所有 AiAgent；all = 所有节点（含 GUI 与扫描节点）；或填某个节点的 UUID。',
    sendC4Tip: '四级指令 = 回信应该给谁：留空 = 自动添加当前节点（本机）的 UUID；填写后回信发给指定 UUID。',
    sendC3Ph: '留空=只发控制器 / gui / scan / all / 节点 UUID',
    sendPayload: 'JSON 数据', sendPayloadTip: '帧的 body 文本，通常为 {CommandA, Data} 两层包裹（Data 传结构体对象，不要自行转成字符串）。',
    sendFormat: '格式化', sendCompact: '压缩', sendDo: '发送',
    sendInvalidJson: 'JSON 数据不合法：{msg}',
    sendOk: '指令已发出：已切到「GUI」页签，命中后表格内绿色高亮该帧',
    sendOkRelay: '指令已发出：已切到「GUI」页签，命中后表格内绿色高亮该帧；来自{src}的回包会落在对应页签。',
    sendFailed: '发送失败：{msg}',
    sendPreset: '常用示例',
    sendWarn: '该能力用于联调与排障：向业务通道误发指令可能影响运行中的任务，请确认目标与指令名后再发送。',
    presetEmpty: '（选择或自行输入）',
    // ── 使用说明 ──
    aboutTitle: '使用说明',
    aboutCapture: '实时捕获',
    aboutCaptureText: '基于宿主 SDK 1.2.0 的 tss.tcp.monitor 接口：宿主在 TCP 客户端的收/发两个必经点（解密+拆帧之后）挂钩子，GUI 与控制器之间的全部帧都会推送过来——包括主进程自身消费的帧（节点日志、自推送回执）。捕获按来源分四个页签：GUI = 本机发出的帧 + 控制器以 GUI 名义转发的帧；扫描节点 / AiAgent / 控制器 = 按帧来源标记（source 0/1/2/3）分流。关键字为 All（或不填）时不过滤；否则匹配任一关键字（命中一~四级指令、来源或数据文本）即捕获。缓冲上限 5000 帧（环形，超出丢弃最旧），暂停期间到达的帧直接丢弃并计数。捕获是**显式开关**：默认（刚安装、每次 GUI 重启后）都处于「停止捕获」，点「开始捕获」才真正订阅宿主帧流，点「停止捕获」立即退订——宿主随后连帧都不再构造与推送，因此不在捕获时零开销。',
    aboutBinary: '二进制帧',
    aboutBinaryText: '文件/图片等二进制帧不显示内容（body 为空），只保留方向、指令、大小等元信息；超过 64KB 的文本帧会截断并标记（truncated）。',
    aboutSend: '指令发送',
    aboutSendText: '等价宿主 window.api.TcpSend 的五段参数（一级~四级指令 + body 文本）。「发送来源」可选择这条包从哪一端发出：GUI 节点（本机，MainGui）／控制器（三级指令留空，控制器本地处理）／扫描节点（三级指令 scan 或节点 UUID，控制器按 GuiRelay 白名单代转到节点）／AiAgent（三级指令 aiagent 或节点 UUID）。三级指令 = 最终目标（留空=只发控制器；gui/scan/aiagent=对应全部端；all=所有节点；或节点 UUID）；四级指令 = 回信目标（留空=自动填本机 UUID）。发送成功后自动切到「GUI」页签并在表格内绿色高亮刚发出的帧。JSON 数据通常写 {CommandA, Data} 两层包裹。',
    aboutTheme: '主题跟随',
    aboutThemeText: '页面样式全部使用宿主下发的 --tss-* 语义变量：主题中心切换白天/夜间（含第三方主题插件）时，SDK 自动应用新变量，本插件无需刷新即跟随。',
    aboutLimit: '已知限制',
    aboutLimitText: '① 只能捕获本 GUI 与控制器之间的链路帧（扫描节点/AiAgent 的数据以控制器推送的形态出现，来源页签可区分）；② 监控器自身发出的帧也会被捕获（含本插件的发送）；③ 帧量极大时建议先停止捕获或加关键字过滤，渲染只画可视区行（虚拟滚动）。',
    disclaimer: '本插件由社区第三方开发者基于平台公开插件接口（tss.tcp.monitor / tss.tcp.send / tss.theme / tss.mounts）实现。',
  },
  en: {
    title: 'TCP Monitor',
    subtitle: 'Capture every TCP frame between GUI and the controller per source tab (no binary), with keyword filters and command dispatch',
    tabGui: 'GUI', tabScan: 'Scan Nodes', tabAi: 'AiAgent', tabCtl: 'Controller',
    tabSend: 'Dispatch', tabAbout: 'Guide',
    stateOn: 'Enabled', stateOff: 'Disabled',
    stateTip: 'This is this plugin\'s own enable state (the same source as the Enabled/Disabled badge on "Plugin Store" cards). Disable it in "Plugin Store > Plugin Management".',
    ctlOff: 'Controller offline',
    ctlOffTip: 'The controller connection is down: no new frames will enter the capture list while the link is broken (already captured frames stay visible). The GUI reconnects automatically and frames resume flowing.',
    monOn: 'Capturing', monOff: 'Not capturing', monPaused: 'Capture stopped',
    kwLabel: 'Capture keywords', kwPh: 'Type a keyword and press Enter (matches cmd1..4 and body text)',
    kwAll: 'All', kwAllTip: 'Keyword All = capture every frame (no filter); an empty list captures all as well.',
    kwAdd: 'Search', kwClear: 'Clear',
    dirAll: 'All directions', dirSend: 'Send', dirRecv: 'Recv',
    nodeLabel: 'Node filter', nodeAll: 'All nodes',
    nodeAllTip: 'Filter by cmd4 (usually the target node UUID); the dropdown lists nodes seen while capturing.',
    pause: 'Stop capture', resume: 'Start capture', clear: 'Clear list',
    captureOffTip: 'Capture starts stopped (zero overhead). Click "Start capture" to subscribe to the host frame stream; "Stop capture" unsubscribes immediately.',
    starting: 'Subscribing…',
    droppedN: '{n} frames dropped while paused',
    framesN: '{n} / {m} frames buffered',
    colDir: 'Dir', colCmd2: 'Command-2', colCmd1: 'Command-1', colCmd34: 'Cmd-3/4', colSize: 'Size', colTime: 'Time',
    noFrames: 'No frames yet — click "Start capture" first, then try the Dispatch tab',
    pausedEmpty: 'Capture is stopped (default). Click "Start capture" above to receive data.',
    binaryFrame: '(binary frame, content hidden)',
    truncated: '(truncated)',
    detailTitle: 'Frame detail', detailJson: 'Formatted JSON', detailRaw: 'Raw body', copy: 'Copy', copied: 'Copied',
    emptyJson: '(body is not valid JSON text — check the raw view)',
    sendTitle: 'Dispatch',
    sendSource: 'Send from',
    sendSourceTip: 'Pick which end this frame is sent from. The GUI may only use the MainGui channel; to reach the controller / scan nodes / AiAgents the controller relays it according to command-3 (see tcp/TcpServer.go matchTarget and dispatch/GuiRelay.go): empty = the controller handles it; scan / aiagent = every node of that kind; or put a node UUID in command-3 to target one node. Replies are split into this plugin\'s tabs by frame source.',
    sendSourceNote: 'Addressing: command-1 {c1}, command-3 {c3} (put a node UUID in command-3 to target one node)',
    sendSourceCtlNote: 'Handled locally by the controller (command-3 empty) — the reply lands in the Controller tab',
    srcGui: 'GUI node (this host, default)',
    srcCtl: 'Controller',
    srcScan: 'Scan node',
    srcAi: 'AiAgent',
    srcToScanWarn: 'Sending from a scan node / AiAgent requires a controller relay, so command-2 must be a relay-listed command (e.g. excCommand / httpReplay / modifyNode). Current "{c2}" is not listed — the controller will ignore this frame.',
    sendC1: 'Command-1', sendC2: 'Command-2', sendC3: 'Command-3', sendC4: 'Command-4',
    sendC1Tip: 'Frame command-1 (channel): MainGui = the GUI business channel; ProcessedTraffic = generic relay channel (controller handles it first, then forwards by command-3). The GUI role may only use these two channels at the transport layer — other channel names are dropped. Use "Send from" plus command-3 for cross-end sends.',
    sendC2Tip: 'Command-2 is the business command name (reply channel shares the name), e.g. GetTaskList / GetSetConfig / excCommand.',
    // Mirrors the controller's addressing rules in tcp/TcpServer.go matchTarget, word for word
    sendC3Tip: 'Command-3 = the final target: empty = controller only; gui = all GUI nodes; scan = all scan nodes; aiagent = all AiAgents; all = every node (GUI and scan nodes included); or a specific node UUID.',
    sendC4Tip: 'Command-4 = where the reply goes: empty = the current node (this host) UUID is filled automatically; otherwise the reply is addressed to the given UUID.',
    sendC3Ph: 'empty=controller only / gui / scan / all / node UUID',
    sendPayload: 'JSON data', sendPayloadTip: 'The frame body text, usually wrapped as {CommandA, Data} (Data takes an object — do not pre-stringify it).',
    sendFormat: 'Format', sendCompact: 'Compact', sendDo: 'Send',
    sendInvalidJson: 'Invalid JSON: {msg}',
    sendOk: 'Frame sent — switched to the GUI tab; the frame is highlighted green in the table once captured',
    sendOkRelay: 'Frame sent — switched to the GUI tab; the frame is highlighted green once captured. Replies from {src} show up in their own tab.',
    sendFailed: 'Send failed: {msg}',
    sendPreset: 'Presets',
    sendWarn: 'For integration and troubleshooting: dispatching commands to business channels may affect running tasks. Double-check target and command name.',
    presetEmpty: '(pick one or type your own)',
    aboutTitle: 'Guide',
    aboutCapture: 'Capture',
    aboutCaptureText: 'Built on tss.tcp.monitor (host SDK 1.2.0): hooks sit at the recv/send choke points of the host TCP client (after decrypt + frame split), so every frame between GUI and the controller arrives here — including frames consumed by the main process itself (node logs, self-push receipts). Capture is split into four source tabs: GUI = frames sent by this host + frames relayed on behalf of a GUI; Scan Nodes / AiAgent / Controller = split by frame source flag (source 0/1/2/3). Keyword All (or an empty list) disables filtering; otherwise a frame is captured when ANY keyword matches cmd1..4, source or body. Buffer holds 5000 frames (ring, oldest dropped); frames arriving while paused are discarded and counted. Capture is an explicit switch: it starts stopped (right after install and after every GUI restart), "Start capture" subscribes to the host frame stream, and "Stop capture" unsubscribes right away — the host then stops building and pushing frames at all, so no-capture is zero overhead.',
    aboutBinary: 'Binary frames',
    aboutBinaryText: 'Binary frames (files/images) carry no content (body is null) — only direction, commands and size are kept; text bodies over 64KB are truncated and flagged (truncated).',
    aboutSend: 'Dispatch',
    aboutSendText: "Equivalent to host window.api.TcpSend with five segments (command-1..4 + body text). \"Send from\" picks which end the frame originates from: GUI node (this host, MainGui) / Controller (command-3 empty — handled locally by the controller) / Scan node (command-3 = scan or a node UUID — the controller relays it, GuiRelay whitelist) / AiAgent (command-3 = aiagent or a node UUID). Command-3 = the final target (empty = controller only; gui/scan/aiagent = all of that kind; all = every node; or a node UUID); command-4 = the reply target (empty = this host's UUID is filled automatically). After a successful send the app switches to the GUI tab and highlights the captured frame in green. JSON is usually {CommandA, Data}.",
    aboutTheme: 'Theme',
    aboutThemeText: 'All styles use the --tss-* semantic variables delivered by the host: when the theme center switches light/dark (including third-party theme plugins), the SDK applies new variables automatically and this plugin follows without reload.',
    aboutLimit: 'Known limits',
    aboutLimitText: '1) Only the GUI↔controller link is captured (scan-node/AiAgent data appears as controller pushes, split into their own source tabs); 2) Frames sent by this monitor itself are captured too (including its own dispatch); 3) Under heavy traffic stop the capture or add keywords — rendering is virtualized (visible rows only).',
    disclaimer: 'Built by a community developer on public platform interfaces (tss.tcp.monitor / tss.tcp.send / tss.theme / tss.mounts).',
  },
} as const

export type I18nTexts = typeof I18N['cn']
const dict = I18N[locale.value === 'en' ? 'en' : 'cn'] as I18nTexts
export const i18n = computed<I18nTexts>(() => dict)

/** {n}/{m}/{msg} 占位替换（按出现顺序用同一个值填充对应具名占位） */
export function fmt(template: string, vals: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (_, k: string) => vals[k] ?? `{${k}}`)
}

export function humanSize(n: number): string {
  if (n < 1024) return n + ' B'
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB'
  return (n / 1024 / 1024).toFixed(2) + ' MB'
}

export function hhmmss(ts: number): string {
  const d = new Date(ts)
  const p = (x: number) => String(x).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${String(d.getMilliseconds()).padStart(3, '0')}`
}
