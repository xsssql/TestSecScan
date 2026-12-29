/**
 * replayLargePacketPerf.test.ts —— 大报文切包 / 审计 Hex / WS-SSE 超长消息护栏（2026-10-21）
 *
 * 用户报障：左侧树 3 个包，切换 200KB/600KB 二进制响应仍卡几秒；10/20MB 包更慢；
 * 代码审计面板也要有请求/响应/Hex 视图；重放 WebSocket/SSE 超长消息同样卡。
 *
 * 本轮修复的硬约束（本测试钉死）：
 *   1. 切包不再无条件解码渲染预览（渲染模式没开时零解码）；
 *   2. 每次切包只 setReqEditor/setResEditor 一次；
 *   3. 未编辑的请求包不再 getValue()+重建字节；
 *   4. base64 判断零大字符串复制；响应只解码展示前缀（二进制 128KB / 文本 2MB）；
 *   5. 编码探测只把 64KB 样本送主进程，主进程不得把整包内容写日志；
 *   6. 代码审计请求/响应支持只读 Hex；
 *   7. WS/SSE 单条只渲染 128KB、列表只渲染最近 500 条。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const replay = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')
const charset = read('../src/components/js/utils/packetCharset.ts')
const encodingService = read('../electron/eleMain/encodingService.ts')
const audit = read('../src/components/CodeAuditResultPanel.vue')
const hexEditor = read('../src/components/js/HexEditor.vue')
const ws = read('../src/components/subcomponent/Replay/ReplayWebSocket.vue')
const sse = read('../src/components/subcomponent/Replay/ReplaySSE.vue')
const hook = read('../src/components/subcomponent/Hook/HookTrafficList.vue')
const evidence = read('../src/components/subcomponent/ScanResult/VulnEvidencePanel.vue')

test('切包：渲染预览没开时不得解码请求/响应', () => {
  const fn = replay.slice(replay.indexOf('async function updateRenderHtml'), replay.indexOf('// ============================================================\n// 注入 iframe'))
  assert.match(fn, /if \(!reqRenderMode\.value && !resRenderMode\.value\) return/,
    '渲染模式两侧都没开必须直接返回，不能每次切包解码 20MB')
  assert.match(fn, /if \(!reqRenderMode\.value\) requestRenderHtml\.value = ''/,
    '请求渲染关闭时应清空，不再解码')
  assert.match(fn, /if \(!resRenderMode\.value\) responseRenderHtml\.value = ''/,
    '响应渲染关闭时应清空，不再解码')
})

test('切包：同一轮只写一次请求/响应编辑器', () => {
  const watch = replay.slice(replay.indexOf('watch(() => props.activePacketId'), replay.indexOf('}, { immediate: true });'))
  assert.equal((watch.match(/await setReqEditor\(/g) || []).length, 1, 'watch 里只能有一处 setReqEditor')
  assert.equal((watch.match(/await setResEditor\(/g) || []).length, 1, 'watch 里只能有一处 setResEditor')
})

test('切包：未编辑的请求包不得 getValue + 重建字节', () => {
  const fn = replay.slice(replay.indexOf('function syncEditorToPacket'), replay.indexOf('function saveEditorState'))
  // 2026-12-27「字节为真」：活动编辑器的每次改动都在 change 回调里即时回写 rawBytes（只重编码改动行），
  // syncEditorToPacket 对活动编辑器直接返回，既不 getValue 也不重建字节
  assert.match(fn, /if \(ed === reqEditorApi\) \{\s*normalizeStoredRequestText\(pkt\)\s*return\s*\}/, '活动编辑器：直接返回，不得 getValue + 重建字节')
  assert.match(replay, /reqEditorDirty\.set\(pkt, false\)/, '装载/用户改动后应标记为已同步')
})

test('大报文：完整内容 Worker 解码 + 分块插入，不截断', () => {
  const fn = replay.slice(replay.indexOf('function looksLikeB64'), replay.indexOf('// 同包同报文解码缓存'))
  assert.doesNotMatch(fn, /\.replace\(\[\?\/\\r\\n/, 'looksLikeB64 不得先 replace 复制整段 20MB 字符串')
  assert.match(fn, /isBase64Text\(/, 'base64 判定复用共享零复制实现')
  // 零复制扫描的实现细节检查放到共享工具里（2026-10-21 抽取）
  const b64util = read('../src/components/js/utils/base64Text.ts')
  assert.match(b64util, /charCodeAt\(i\)/, '必须用 charCode 单次扫描')
  assert.doesNotMatch(b64util, /\.replace\(/, '不得先 replace 复制整段 20MB 字符串')
  assert.match(replay, /decodePacketInWorker\(/, '重放必须把解码放到 Worker')
  assert.match(replay, /setValueProgressive\?\./, '大文本必须分块插入 CodeMirror')
  assert.match(replay, /LARGE_LOADING_B64_CHARS/, '必须识别大报文并显示加载状态')
  assert.match(replay, /reqLargeLoading|resLargeLoading/, '请求/响应需要后台加载状态')
  assert.doesNotMatch(replay, /maxDisplayChars:/, '不得再用 maxDisplayChars 截断展示')
  assert.doesNotMatch(replay, /RES_BINARY_DISPLAY_MAX/, '不得再用二进制展示上限')
})

test('Worker 编解码通道：jschardet + 完整字节回传 + 渲染 HTML 构建', () => {
  const worker = read('../src/workers/packetCodec.worker.ts')
  const client = read('../src/components/js/utils/packetCodecClient.ts')
  const editor = read('../src/components/js/useHttpEditor.ts')
  assert.match(worker, /jschardet/, 'Worker 必须做字符集探测')
  assert.match(worker, /bytesToLatin1/, 'Worker 必须完整 latin1 转换')
  assert.match(worker, /postMessage\([\s\S]{0,250}\[buf\]/, '完整字节必须 transferable 回主线程')
  assert.match(worker, /buildReplayRenderHtml/, 'Worker 必须构建渲染 HTML')
  assert.match(worker, /kind === 'render'/, 'Worker 必须支持 render 请求')
  assert.match(worker, /kind === 'renderText'/, 'Worker 必须支持已有文本的 renderText 请求')
  assert.match(worker, /kind === 'textToBytes'/, 'Worker 必须支持 HexEditor 大文本解析')
  assert.match(client, /base64ToBytesChunked/, '最后一级兜底必须分块转换并让出事件循环')
  assert.match(hexEditor, /textToBytesInWorker/, 'HexEditor 大文本解析必须走 Worker')
  assert.match(replay, /:src="requestRenderUrl"/, '渲染 iframe 必须用 Blob URL 异步导航，不能直接 srcdoc 大字符串')
  assert.match(replay, /URL\.createObjectURL/, '缺少 Blob URL 构建')
  assert.match(replay, /OpenPreviewWindow/, '超大渲染必须提供独立窗口预览入口')
  assert.match(replay, /window\.open/, '独立窗口预览必须调用 window.open')
  assert.match(replay, /MAX_INLINE_RENDER_CHARS/, '超过阈值不得内联渲染')
  assert.match(replay, /render-oversize-hint/, '超大渲染必须显示改用独立窗口的提示')
  assert.match(client, /createInlineWorker/, '打包 Worker 不可用时必须有 Blob Worker 兜底')
  assert.match(client, /new PacketCodecWorker\(\)/, '客户端必须创建 Worker（?worker 产物）')
  assert.match(client, /\?worker/, 'Worker 必须走 Vite ?worker 产物（Electron file:// 兼容）')
  assert.match(client, /decodePacketBase64/, 'Worker 不可用时必须优先走主进程解码兜底')
  assert.match(editor, /setValueProgressive/, '编辑器必须支持分块插入')
  assert.match(editor, /progressiveTarget/, '分块装载期间 getValue 必须返回完整目标文本')
  assert.match(editor, /suppressProgressiveChange/, '分块装载不得触发外部字节回写')
})

test('重放：请求/响应各一条细加载进度条 + 文案键', () => {
  // 2026-10-21：旧的全局单条 .replay-large-loading 已由两侧各自的 PacketLoadingBar 取代
  assert.equal((replay.match(/<PacketLoadingBar\b/g) || []).length, 2, '请求/响应必须各有一条')
  assert.match(replay, /:loading="reqLargeLoading"/, '请求侧绑定请求装载状态')
  assert.match(replay, /:loading="resLargeLoading"/, '响应侧绑定响应装载状态')
  const bar = read('../src/components/common/PacketLoadingBar.vue')
  assert.match(bar, /height:\s*2px/, '缺少 2px 细进度条')
  assert.match(bar, /common\.packetLoading/, '缺少统一加载文案键')
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  assert.ok(cn?.common?.packetLoading, 'cn 缺少 common.packetLoading')
  assert.ok(en?.common?.packetLoading, 'en 缺少 common.packetLoading')
})

test('编码链：前缀解码 + 探测只传 64KB 样本', () => {
  assert.match(charset, /maxDisplayChars\?:/, 'PacketDecodeOptions 必须支持展示上限')
  assert.match(charset, /maxBinaryDisplayBytes\?:/, 'PacketDecodeOptions 必须支持二进制字节上限')
  assert.match(charset, /export function b64ByteLength/, '必须能不解码就得到原始字节数')
  assert.match(charset, /export function findHeaderEndBytes/, '必须在字节流里找头体分隔符')
  assert.match(charset, /DetectEncoding\(\w+,\s*sample\)/, '编码探测只能送样本，不能送整包')
  assert.doesNotMatch(charset, /DetectEncoding\(\w+,\s*(?:headBytes|bytes)\)/, '不得把整段 headBytes/正文直接送主进程')
})

test('主进程：不得把整包解码内容写日志', () => {
  assert.doesNotMatch(encodingService, /console\.log\([^)]*iconv\.decode\(buf/, 'decode() 不得打印整包内容')
  assert.doesNotMatch(encodingService, /console\.log\([^)]*buf\)/, 'decode() 不得打印整个 Buffer')
})

test('代码审计：请求/响应增加只读 Hex 视图', () => {
  assert.match(audit, /<HexEditor v-if="pktHexMode"/, '必须用 HexEditor 渲染 Hex')
  assert.match(audit, /:rawBytes="curPacketHexBytes"/, 'HTTP 报文必须按字节传入')
  assert.match(audit, /:rawText="curPacketText"/, 'TCP/UDP 的 hex 串交给 HexEditor 解析')
  assert.match(audit, /readonly \/>/, '审计报文 Hex 必须只读')
  assert.match(audit, /const pktHexMode = ref\(false\)/, '缺少 Hex 开关')
  assert.match(hexEditor, /readonly:\s*\{\s*type:\s*Boolean/, 'HexEditor 必须支持 readonly')
  assert.match(hexEditor, /if \(props\.readonly\) return/, '只读时必须拦截写操作')
})

test('WS/SSE：完整内容不截断，列表分页 + 大消息虚拟滚动', () => {
  for (const [name, src, display, pageConst, limitVar, moreFlag] of [
    ['WS', ws, 'displayedWsMessages', 'WS_PAGE_SIZE', 'wsRenderLimit', 'hasEarlierWs'],
    ['SSE', sse, 'displayedSseEvents', 'SSE_PAGE_SIZE', 'sseRenderLimit', 'hasEarlierSse'],
  ] as const) {
    assert.match(src, new RegExp(`${pageConst}\\s*=\\s*500`), `${name} 缺少分页大小`)
    assert.match(src, /INLINE_RENDER_MAX\s*=\s*64\s*\*\s*1024/, `${name} 缺少内联渲染阈值`)
    assert.match(src, /VirtualPacketViewer/, `${name} 大消息必须用虚拟滚动查看器`)
    assert.match(src, new RegExp(`const ${display}`), `${name} 缺少分页后的列表`)
    assert.match(src, new RegExp(`const ${moreFlag}`), `${name} 缺少"加载更早"状态`)
    assert.match(src, new RegExp(`v-for="[^"]*${display}`), `${name} 模板必须使用分页后的列表`)
    assert.match(src, new RegExp(`${limitVar}\\s*\\+=\\s*${pageConst}`), `${name} 必须支持加载更早消息`)
    assert.match(src, /Legal\.ViewFull/, `${name} 大消息必须提供查看完整内容入口`)
    assert.doesNotMatch(src, /MAX_RENDER_CHARS/, `${name} 不得再用字符数截断内容`)
  }
})

test('其余只读报文框：完整内容 + 分块插入，不再截断', () => {
  const bruteView = read('../src/components/subcomponent/BruteForce/BrutePacketView.vue')
  assert.match(bruteView, /function applyDisplayText/, '爆破报文查看器缺少分块插入辅助')
  assert.match(bruteView, /setValueProgressive/, '爆破报文查看器大文本必须分块插入')
  assert.doesNotMatch(bruteView, /capForDisplay|TEXT_DISPLAY_MAX/, '爆破报文查看器不得再截断')

  const vulnTest = read('../src/components/subcomponent/VulnList/VulnTestConfig.vue')
  assert.match(vulnTest, /function applyResText/, '测试验证响应缺少分块插入辅助')
  assert.match(vulnTest, /setValueProgressive/, '测试验证响应大文本必须分块插入')
  assert.doesNotMatch(vulnTest, /capResponseForDisplay|RES_DISPLAY_MAX/, '测试验证不得再截断响应')
  assert.match(vulnTest, /TestConfig\?\.ResponseData \|\| \(editorRes/, 'Hex 必须用完整 ResponseData')

  assert.match(sse, /readonly: true/, 'SSE 详情编辑器必须真正只读（此前 readOnly 拼写无效）')
  assert.match(sse, /setValueProgressive/, 'SSE 详情大文本必须分块插入')
  assert.doesNotMatch(sse, /SSE_DETAIL_MAX/, 'SSE 详情不得再截断')

  assert.match(hook, /function applyEditorText/, '全局 Hook 缺少分块插入辅助')
  assert.match(hook, /readonly: true/, '全局 Hook 响应应保持只读')
  assert.match(hook, /setValueProgressive/, '全局 Hook 大文本必须分块插入')
  assert.doesNotMatch(hook, /capResponseForDisplay|RES_DISPLAY_MAX/, '全局 Hook 不得再截断响应')

  assert.match(evidence, /VirtualCodeViewer/, '证据大片段必须虚拟滚动，不得截断')
  assert.doesNotMatch(evidence, /EVIDENCE_DISPLAY_MAX|ev-truncated/, '证据不得再截断')
})

test('HexEditor：解析/回写大报文不得整段复制或逐字节拼接', () => {
  const parseFn = hexEditor.slice(hexEditor.indexOf('function parseRaw'), hexEditor.indexOf('watch(', hexEditor.indexOf('function parseRaw')))
  assert.match(hexEditor, /function isBase64Loose/, 'base64 检测必须零复制扫描')
  assert.match(hexEditor, /function parseHexString/, 'hex 解析必须零 replace 副本')
  assert.ok(!parseFn.includes('replace(/[\\r\\n]/g'), 'parseRaw 不得再为 base64 检测复制整段字符串')
  assert.ok(!parseFn.includes('text.trim()'), 'parseRaw 不得对超大 rawText 直接 trim（会复制整段）')
  assert.match(hexEditor, /function emitChange[\s\S]{0,800}?bytes-change/, 'Hex 编辑必须立即回传字节')
  assert.match(hexEditor, /bytes-patch/, '单字节修改必须走 O(1) patch')
  assert.match(hexEditor, /triggerRef\(byteArray\)/, '单字节原地修改必须手动触发响应式')
  assert.match(hexEditor, /changeTimer\s*=\s*setTimeout\([\s\S]{0,400}?250\)/, '文本回写必须防抖，不能每敲一个字节转 20MB 文本')
  assert.match(replay, /@bytes-patch="onReqHexPatch"/, '重放请求 Hex 必须接单字节 patch')
  assert.match(replay, /function onReqHexPatch/, '缺少请求 Hex 单字节 patch 处理')
  assert.match(replay, /@bytes-change="onReqHexBytes"/, '重放请求 Hex 必须接字节变更')
  assert.match(replay, /requestHexBytes/, '缺少 Hex 编辑字节缓存（切出/保存时才转文本）')
})

test('Worker 兜底：主进程提供 base64 解码 IPC，不在渲染线程做 20MB 循环', () => {
  const preload = read('../electron/preload.ts')
  assert.match(preload, /decodePacketBase64/, 'preload 必须暴露 decodePacketBase64')
  assert.match(encodingService, /packet:decodeBase64/, '主进程必须注册 packet:decodeBase64')
})
