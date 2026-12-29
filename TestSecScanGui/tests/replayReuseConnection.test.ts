/**
 * replayReuseConnection.test.ts —— 数据包重放「复用连接」功能护栏（2026-12-22；2026-12-23 改只走节点）
 *
 * 需求：左侧右键「标记为复用连接」多个数据包后，按标记顺序在同一个 TCP 连接上依次发送，
 * 响应仍回填到各自数据包的响应内容里；典型场景是 HTTP 请求走私（CL.TE / TE.CL）验证，
 * 因此必须原样发送字节（不能改行尾 / 重算 Content-Length / 改 Connection），并支持全局出口代理。
 *
 * 2026-12-23 用户要求：复用连接**只走扫描节点发送**（去掉本地直发，避免不同语言处理差异），
 * 没有节点时不能发送；节点列表必须与「设置 > 引擎节点管理」同源同步。
 *
 * 本用例锁：
 *   - GUI 只走节点：sendReuseSequence 里只有 MainGui/httpReplay 一条发送路径，本地直发与 IPC 已删除；
 *   - 没有在线节点 / 未选节点时禁用发送按钮并给出提示；
 *   - ReplayModule 节点列表自愈（GetGuiConfig 主动拉取 + 空列表轮询 + 重连/切页刷新）；
 *   - ReplayModule / ReplayHTTP 接线（标记顺序、编号徽章、右键菜单、批量载荷 ReuseItems）；
 *   - 中英文案键齐备、占位符序列一致、_packVersion 指纹正确。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const mod: string = read('../src/components/ReplayModule.vue')
const http: string = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')
const preload: string = read('../electron/preload.ts')
const ipc: string = read('../electron/eleMain/Ipchandlers.ts')
const httpMain: string = read('../electron/eleMain/Httprequest.ts')

test('GUI 复用连接只走扫描节点：本地直发与 IPC 已删除', () => {
  assert.ok(!http.includes('httpReplayReuse'), 'ReplayHTTP 不得再调用本地直发 IPC')
  assert.ok(!preload.includes('httpReplayReuse'), 'preload 不得再暴露本地直发 IPC')
  assert.ok(!ipc.includes('http-replay-reuse'), '主进程不得再注册 http-replay-reuse IPC')
  assert.ok(!httpMain.includes('sendRawHttpReuse'), '主进程不得再保留 sendRawHttpReuse 本地直发实现')
  assert.ok(http.includes("CommandA: 'httpReplay'"), '复用连接必须走 MainGui/httpReplay 节点指令')
  assert.ok(http.includes("TcpSend('MainGui', 'httpReplay'"), '复用连接必须经 MainGui 通道下发给节点')
  assert.ok(http.includes("ReuseItems: prepared.map"), '节点批量载荷必须携带 ReuseItems')
})

test('没有在线节点或未选节点时禁止发送复用连接', () => {
  const fn = http.match(/async function sendReuseSequence\(\): Promise<void> \{[\s\S]*?\n\}/)
  assert.ok(fn, '找不到 sendReuseSequence')
  assert.ok(fn[0].includes('ScanNodeArr'), '发送前必须检查在线节点列表')
  assert.ok(fn[0].includes("t('Replay.Reuse.NoNode')"), '没有在线节点时给出明确提示')
  assert.ok(fn[0].includes("t('Replay.Reuse.SelectNode')"), '未选节点时给出明确提示')
  assert.ok(http.includes('const reuseSendReady = computed<boolean>'), '必须有“可发送”计算属性用于禁用按钮')
  assert.ok(http.includes(':disabled="reuseBusy || historyLoading || isViewingHistory || !reuseSendReady"'),
    '没有节点时发送按钮必须禁用')
})

test('ReplayModule 节点列表与设置页同源同步（主动拉取 + 空列表轮询 + 重连/切页刷新）', () => {
  assert.ok(mod.includes('GetGuiConfig'), '必须向控制器发 GetGuiConfig 拉取节点列表（与设置页同源）')
  assert.ok(mod.includes('msg.Data?.UUIDConf?.GuiConfig?.ScanNodeArr'), '节点列表必须取 GetSetConfig 的 ScanNodeArr')
  assert.ok(mod.includes('function refreshReplayNodeList'), '必须提供节点列表刷新入口')
  assert.ok(mod.includes('startReplayNodePoll'), '列表为空时必须轮询自愈（节点后上线也能看到）')
  assert.ok(mod.includes('stopReplayNodePoll'), '拿到节点后必须停止轮询')
  assert.ok(mod.includes('if (isConnected) {'), 'TCP 连接回调里必须触发刷新')
  assert.ok(mod.includes('void window.api?.TcpSend(\'MainGui\', \'GetGuiConfig\''), '必须走 MainGui 通道请求')
})

test('ReplayModule / ReplayHTTP 接线：标记顺序、编号徽章、右键菜单与批量载荷', () => {
  assert.ok(mod.includes("$t('Replay.Reuse.Mark')"), '右键菜单必须有「标记为复用连接」')
  assert.ok(mod.includes("$t('Replay.Reuse.Unmark')"), '已标记包应显示取消标记')
  assert.ok(mod.includes('packet-reuse-no'), '左侧包列表必须显示复用连接编号徽章')
  assert.ok(mod.includes('const reuseOrder'), '必须维护按点击顺序排列的 reuseOrder')
  assert.ok(mod.includes('reuseOrder.value = [...reuseOrder.value, pkt.IdeTraffic]'),
    '标记时必须按点击顺序追加到 reuseOrder 尾部')
  assert.ok(mod.includes('pruneReuseOrder'), '删除数据包/分组后必须剔除失效标记')
  assert.ok(http.includes('sendReuseSequence'), 'ReplayHTTP 必须提供复用连接发送入口')
  assert.ok(http.includes('msg.Data?.RawResponse'), '复用连接响应必须原样使用 RawResponse 字节')
  assert.ok(http.includes('reuseBusy'), '发送中状态必须有按钮动画/禁用保护')
})

test('语言包：Replay.Reuse 中英键齐备、占位符序列一致、英文无中文、指纹正确', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  const cnReuse = cn.Replay?.Reuse || {}
  const enReuse = en.Replay?.Reuse || {}
  assert.deepEqual(Object.keys(cnReuse).sort(), Object.keys(enReuse).sort(), 'Replay.Reuse 中英键集必须一致')
  for (const k of Object.keys(cnReuse)) {
    const c = String(cnReuse[k])
    const e = String(enReuse[k])
    assert.ok(c.trim().length > 0 && e.trim().length > 0, `${k} 不能为空`)
    assert.ok(!/[\u4e00-\u9fff]/.test(e), `英文包 ${k} 不得残留中文`)
    const ph = (s: string) => (s.match(/\{\w+\}/g) || [])
    assert.deepEqual(ph(c), ph(e), `${k} 中英占位符序列必须一致`)
  }
  assert.ok(cnReuse.NoNode && enReuse.NoNode, '必须提供 NoNode 中英文案')
  assert.ok(cnReuse.SelectNode && enReuse.SelectNode, '必须提供 SelectNode 中英文案')
  assert.equal(cn._packVersion, packFingerprint(cn), 'cn 包指纹必须与内容一致')
  assert.equal(en._packVersion, packFingerprint(en), 'en 包指纹必须与内容一致')
})
test('复用连接联调修复：缺末尾空行补全、发送前清空响应、附加响应单独展示、专用失败报告', () => {
  // 末尾空行丢失会让两包拼成一行（“X-Smuggled: 1GET /…”）→ 目标 400
  const fnStart = http.indexOf('function ensureReplayRequestTerminated')
  const fnEnd = fnStart >= 0 ? http.slice(fnStart).search(/\r?\n\}\r?\n/) : -1
  const fn = fnEnd >= 0 ? http.slice(fnStart, fnStart + fnEnd) : ''
  assert.ok(fnEnd >= 0, '必须有请求终止空行补全函数')
  assert.ok(fn.includes('return text + nl + nl'), '缺终止空行时必须补全')
  assert.ok(fn.includes('hasBodyFraming'), '有 Content-Length/Transfer-Encoding 的包不能盲目补（会破坏 body 字节对齐）')
  assert.ok(/const sendText: string = ensureReplayRequestTerminated\(normalizeReplayAbsoluteURL\(currentText\)\)/.test(http), '复用连接发送必须经过补全')
  // 发送前清空
  assert.ok(/pkt\.reuseExtraResponses = \[\] /.test(http), '复用发送前必须清掉上一轮附加响应')
  assert.ok(/pkt\.status = 'sending'\r?\n\s*\}[\s\S]{0,500}resEditorApi\?\.setValue\(''\)/.test(http), '发送前必须清空响应编辑器')
  // 附加响应单独展示
  assert.ok(http.includes('msg.Data?.ExtraResponses'), '必须读取节点回传的附加响应')
  assert.ok(http.includes('replay-reuse-extra-banner'), '必须在响应区上方提示附加响应')
  assert.ok(http.includes('reuse-extra-panel'), '必须提供附加响应查看面板')
  assert.ok(!http.includes('RawResponse = append'), 'GUI 侧不得把附加响应拼进包响应')
  // 专用失败报告
  assert.ok(http.includes('buildReuseErrorReport'), '复用失败必须用专用报告（节点语义）')
  const recvStart = http.indexOf('async function ReplayTcpOnReceive(')
  assert.ok(recvStart >= 0 && http.slice(recvStart, recvStart + 6000).includes('isReuse'), '错误回包必须区分复用连接与单包重放')
  for (const k of ['FailTitle', 'FailIndex', 'FailReason', 'FailHint', 'FailRaw', 'ExtraBanner', 'ExtraView', 'ExtraTitle', 'ExtraItem', 'ExtraEmpty', 'ExtraHint']) {
    assert.ok(http.includes(`Replay.Reuse.${k}`), `文案键 Replay.Reuse.${k} 必须被使用`)
  }
})

test('节点侧：附加响应单独回传，不混进最后一个包的响应', () => {
  const go = read('../../TestSecScanClient/scanFun/HttpReplayReuse.go')
  const conf = read('../../TestSecScanClient/confType/conf.go')
  assert.ok(go.includes('func collectReplayExtraResponses'), '节点必须收集附加响应')
  assert.ok(go.includes('Extra: extra'), '附加响应必须挂在最后一个包的结果上')
  assert.ok(/ExtraResponses:\s+extra/.test(go), '附加响应必须随成功回包下发')
  assert.ok(!go.includes('raw = append(raw, trailing...)'), '不得再把滞留字节拼进包响应')
  assert.ok(conf.includes('ExtraResponses []HttpReplayExtraResponse'), 'HttpReplayData 必须镜像 ExtraResponses 字段')
})
test('「复用连接发送」按钮只在当前包已被标记时出现（未标记的包不显示，避免误解为也在序列里）', () => {
  assert.ok(/v-if="reusePackets\.length > 0 && activeInReuse"/.test(http), '按钮显示条件必须包含“当前包在序列里”')
  assert.ok(http.includes('const activeInReuse = computed<boolean>'), '必须有 activeInReuse 计算属性')
  assert.ok(!/v-if="reusePackets\.length > 0 && \(!activePacket \|\| activePacket\.packetType === 'http'\)"/.test(http), '不得再用“任意 HTTP 包都显示”的旧条件')
})

test('请求行绝对形式 URL（GET http://host:port/path）与 Host 头一致时剔除 scheme://host:port（对齐 Burp）', () => {
  const st = http.indexOf('function normalizeReplayAbsoluteURL')
  assert.ok(st >= 0, '必须有绝对形式 URL 归一化函数')
  const fn = http.slice(st, http.indexOf('\n}\n', st))
  assert.ok(fn.includes('host.toLowerCase() !== urlHost'), '必须只在主机与 Host 头一致时剔除')
  const client = (f: string) => read('../../TestSecScanClient/scanFun/' + f)
  assert.ok(client('HttpReplay.go').includes('replayURLForTarget('), '节点单包重放也必须做同样处理')
  assert.ok(client('HttpBrute.go').includes('replayURLForTarget('), '节点爆破发送也必须做同样处理')
})

test('HTTP/HTTPS 按钮翻转后同步 connHost（874）；目标不一致提示带 scheme；节点报不一致也弹 $alert', () => {
  // 2026-12-28：toggleHttps 把 isHttps 翻成 false（默认 80）时，connHost 若仍带 443 端口，
  // resolvePacketTarget 会算出 host:443:http 与另一个包不一致 / 连到 443 发 http。
  const st = http.indexOf('function toggleHttps')
  assert.ok(st >= 0, '必须有 toggleHttps')
  const fn = http.slice(st, http.indexOf('\n}\n', st))
  assert.ok(fn.includes('connHost.value ='), 'toggleHttps 必须同步 connHost（resolvePacketTarget 第一优先级来源）')
  assert.ok(fn.includes('hp.port === 80 || hp.port === 443'), '只在默认端口时才同步（保留用户自改的 443/80 端口语义）')
  // 目标不一致提示必须带 scheme（用户能看出是 HTTP 按钮状态不同）
  assert.ok(http.includes("tg.isHttps ? 'https' : 'http'"), 'TargetMismatch 提示必须带协议（HTTP/HTTPS 按钮状态）')
  // 节点报"连接目标不一致"也要弹 $alert（不只写响应区）
  assert.ok(/isReuse && \/连接目标不一致/.test(http), '节点返回连接目标不一致时必须弹 $alert')
  // 主机大小写不敏感（GUI hostKey 与节点 parseReplayReuseTarget 同口径）
  assert.ok(http.includes('hp.host.toLowerCase()'), 'resolvePacketTarget 的 host 必须小写化')
  assert.ok(read('../../TestSecScanClient/scanFun/HttpReplayReuse.go').includes('strings.ToLower(host)'), '节点 parseReplayReuseTarget 必须小写化 Host')
})

test('复用连接结果摘要（2026-12-28）：按序列展示请求行→响应状态，响应带 Connection: close 时标记', () => {
  assert.ok(http.includes('const reuseSummaryRows = computed'), '必须有复用连接结果摘要计算属性')
  assert.ok(http.includes('reuseReqLine'), '发送时必须记录每包的请求行（摘要对照用）')
  assert.ok(http.includes('reuseRespConnClose'), '响应回来时必须记录是否带 Connection: close')
  assert.ok(http.includes('reuse-summary-banner'), '响应区必须有摘要横幅')
  assert.ok(http.includes("Replay.Reuse.SummaryTitle"), '摘要标题文案键必须被使用')
  assert.ok(http.includes("Replay.Reuse.SummaryClose"), 'Connection: close 标记文案键必须被使用')
  for (const k of ['SummaryTitle', 'SummaryClose']) {
    assert.ok(http.includes(`Replay.Reuse.${k}`), `Replay.Reuse.${k} 必须被使用`)
  }
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  assert.ok(cn.Replay.Reuse.SummaryTitle && en.Replay.Reuse.SummaryTitle, '中英文摘要标题键齐备')
  assert.ok(cn.Replay.Reuse.SummaryClose && en.Replay.Reuse.SummaryClose, '中英文 close 标记键齐备')
  assert.ok(http.includes('^connection:\\s*close$'), '必须用 CRLF 兼容正则检测 Connection: close')
})

test('复用连接设置：右键二级菜单两个勾选项默认开，设置是重放模块全局的，普通发送也修正 Content-Length', () => {
  // ReplayModule：两个开关默认 true（readStoredBool(key, true)）
  assert.ok(mod.includes("readStoredBool(REUSE_FIX_CONN_CLOSE_KEY, true)"), 'Connection: close 开关默认勾选')
  assert.ok(mod.includes("readStoredBool(REUSE_AUTO_CONTENT_LEN_KEY, true)"), 'Content-Length 开关默认勾选')
  assert.ok(mod.includes('reuseFixConnClose'), '开关必须是 ReplayModule 的 ref（重放模块全局）')
  assert.ok(mod.includes('reuseAutoContentLen'), '开关必须是 ReplayModule 的 ref（重放模块全局）')
  // 右键二级菜单
  assert.ok(mod.includes("Replay.Reuse.Settings"), '必须有「发送设置」一级菜单项')
  assert.ok(mod.includes('toggleReuseFixConnClose'), '二级菜单必须可切换 Connection: close 修正')
  assert.ok(mod.includes('toggleReuseAutoContentLen'), '二级菜单必须可切换 Content-Length 修正')
  assert.ok(mod.includes("Replay.Reuse.AutoFixConnClose") && mod.includes("Replay.Reuse.AutoContentLength"), '两个勾选项文案键必须被使用')
  // props 透传给 ReplayHTTP
  assert.ok(mod.includes(':reuseFixConnClose="reuseFixConnClose"'), '开关必须传给 ReplayHTTP')
  assert.ok(mod.includes(':reuseAutoContentLen="reuseAutoContentLen"'), '开关必须传给 ReplayHTTP')
  // ReplayHTTP：props 默认 true
  assert.ok(http.includes('reuseFixConnClose:   { type: Boolean as any, default: true }'), 'ReplayHTTP 的 Connection 修正 prop 默认 true')
  assert.ok(http.includes('reuseAutoContentLen: { type: Boolean as any, default: true }'), 'ReplayHTTP 的 Content-Length 修正 prop 默认 true')
  // 复用连接发送：两个开关都生效
  assert.ok(http.includes('fixReusePacketBytes(fixedBytes, {'), '复用连接发送必须调用 fixReusePacketBytes')
  assert.ok(http.includes('connClose: !!props.reuseFixConnClose'), '复用连接用 reuseFixConnClose 开关')
  assert.ok(http.includes('contentLength: !!props.reuseAutoContentLen'), '复用连接用 reuseAutoContentLen 开关')
  // 普通发送：Content-Length 也要修正（connClose 不动）
  const sendFn = http.slice(http.indexOf('async function sendRequest()'), http.indexOf('async function sendRequest()') + 30000)
  assert.ok(sendFn.includes('fixReusePacketBytes(finalBytes, {'), '普通发送也必须修正发送字节')
  assert.ok(sendFn.includes('contentLength: !!props.reuseAutoContentLen'), '普通发送用 reuseAutoContentLen 开关')
  assert.ok(sendFn.includes('connClose: false'), '普通发送不修 Connection: close（只复用连接才修）')
  // 2026-12-29 GF-178 联调：粘贴创建的包字节可能是 LF，HTTP 线上要求 CRLF —— LF-only 的
  // chunked 块帧被严格后端拒绝 ⇒ 走私复现不出来。复用连接发送必须先做行尾归一（二进制不动）。
  assert.ok(http.includes('normalizeReuseWireCRLF(fixedBytes)'), '复用连接发送必须先做 LF→CRLF 行尾归一')
  assert.ok(http.includes('if (!pkt.requestBinary)'), '行尾归一必须跳过二进制报文')
  const byteView = readFileSync(new URL('../src/components/js/utils/packetByteView.ts', import.meta.url), 'utf8')
  assert.ok(byteView.includes('export function normalizeReuseWireCRLF'), 'normalizeReuseWireCRLF 必须由 packetByteView.ts 导出')
})


// 2026-12-29 GF-178：$alert.warning 的 duration 单位是毫秒（GlobalAlert.add 里
// setTimeout(remove, duration)），复用连接各调用点曾误传秒值（3/4/5 ⇒ 弹窗 3~5ms 即逝，
// 用户以为“根本没弹窗”且 force=true 时控制台也无输出）。护栏：所有 $alert.warning 的
// duration 必须是毫秒（>=1000）；修复前（3/4/5）本用例为红。
test('Reuse 弹窗 duration 必须是毫秒（防止秒/毫秒单位混用）', () => {
  const warnCalls = http.match(/\$alert\.warning\(/g) || []
  assert.ok(warnCalls.length >= 8, 'ReplayHTTP.vue 必须保留全部复用连接 $alert.warning 提示点（当前 ' + warnCalls.length + ' 个）')
  for (const m of http.matchAll(/\$alert\.warning\(((?:[^()]|\((?:[^()]|\([^()]*\))*\))*)\)/g)) {
    const args: string = m[1]
    const nums: number[] = [...args.matchAll(/,\s*(\d+)\s*(?:,|$)/g)].map((x: any) => Number(x[1]))
    const dur: number | undefined = nums[nums.length - 1]
    assert.ok(dur === undefined || dur >= 1000, '$alert.warning duration 必须是毫秒(>=1000)，实际 ' + dur + '：' + args.slice(0, 60))
  }
  // 目标不一致弹窗（发送前拦截 + 节点报错兜底）必须带 force=true（绕过 3 秒去重）
  assert.ok(http.includes(', 5000, true)'), '节点报错兜底弹窗必须 5000ms + force')
  assert.ok(/5000,\s*\n\s*true,/.test(http), '发送前目标不一致弹窗必须 5000ms + force')
})
