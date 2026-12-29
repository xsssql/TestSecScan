/**
 * charsetPill.test.ts —— 报文编码胶囊 + 二进制判定（2026-11-25）
 *
 * 用户报障（原话要点）：
 *   ① 扫描URL > 请求内容 里访问 `GET /abc/%E6%B5%8B%E8%AF%95.xlsx`，响应整屏乱码；
 *   ② 右键「发送到重放模块」后重放里同样乱码，「发送到爆破列表」也是；
 *   ③ 去「设置 > 页面编码」把 Auto 改成 UTF-8 / GB2312，重放里**毫无变化**；
 *   ④ 怀疑：`.xlsx` 的请求/响应被当成二进制数据显示了。建议在每个请求/响应内容的编码胶囊上单独设编码。
 *
 * 根因（本护栏逐条钉死）：
 *   A. `looksBinary` 只看 Content-Type 关键词：`octet-stream` / `zip` 一律判二进制。而内网文件服务
 *      常把 `.xlsx/.docx/.zip` 这类（本身就是 zip 容器）回成 octet-stream ⇒ 连文本下载也被判死。
 *   B. 判成二进制后走 latin1 字节透明直显（中文摊成 `ä¸­æ–‡`），且 `charset` 置空 ——
 *      **二进制分支从不吃编码**，所以页面编码选什么都没用（用户 ③ 的真相）。
 *   C. 全局页面编码是唯一开关，改它会波及所有报文；用户要的是"单条单侧纠偏"。
 *
 * 修复后的契约（护栏锁死）：
 *   1. 二进制判定先看字节形态，再看类型；压缩包魔数兜底；
 *   2. **显式编码覆盖二进制判定**：选了具体编码（UTF-8/GB2312…）就按它解，选「二进制」强制字节直显；
 *   3. 编码优先级：本包本侧显式 > 设置>页面编码 > 协议头 > meta > 域名表 > 探测；
 *   4. 每侧显式编码随「发送到重放/爆破」一起带过去，下游不再重新自动判定。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/charsetPill.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

// pageEncoding.ts 在模块求值期读 localStorage ⇒ 先补最小替身再动态 import
;(globalThis as any).localStorage = { getItem: () => null, setItem() {} }

const SRC = (rel: string) => readFileSync(new URL('../src/' + rel, import.meta.url), 'utf8')
const pageEncodingMod = await import('../src/components/js/utils/pageEncoding.ts')
const cs = await import('../src/components/js/utils/packetCharset.ts')

const enc = (s: string) => new TextEncoder().encode(s)
const headerOf = (ct: string) => `HTTP/1.1 200 OK\r\nContent-Type: ${ct}\r\n\r\n`
const b64Of = (bytes: Uint8Array) => Buffer.from(bytes).toString('base64')

// ─────────────────────────────────────────────────────────────────
// A. 二进制判定：别再把"能按文本读的下载"判死
// ─────────────────────────────────────────────────────────────────

test('A1 二进制判定：octet-stream/zip 里的文本内容不再判死（.xlsx 乱码根因）', () => {
    const body = enc('{"code":0,"data":"测试内容"}')
    for (const ct of [
        'application/octet-stream',
        'application/zip',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        '', // 无 Content-Type
    ]) {
        assert.equal(cs.looksBinary(body, cs.splitHeaderText(headerOf(ct))), false,
            `Content-Type=${ct || '(无)'} 的文本体必须按文本处理（否则 latin1 直显必乱码）`)
    }
})

test('A2 二进制判定：强类型二进制与压缩包魔数仍然判二进制', () => {
    const hdr = cs.splitHeaderText(headerOf('application/octet-stream'))
    const pk = new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0x00, 0x01])   // 真 zip
    const gz = new Uint8Array([0x1f, 0x8b, 0x08, 0x00])
    const nul = new Uint8Array([0x41, 0x00, 0x42])
    assert.equal(cs.looksBinary(pk, hdr), true, 'zip 魔数必须判二进制')
    assert.equal(cs.looksBinary(gz, hdr), true, 'gzip 魔数必须判二进制')
    assert.equal(cs.looksBinary(nul, hdr), true, '含 NUL 必须判二进制')
    assert.equal(cs.looksBinary(enc('abc'), cs.splitHeaderText(headerOf('image/png'))), true,
        'image/* 是强类型二进制')
})

test('A3 contentTypeOf 只取正文 Content-Type（不被 X-Content-Type-Options 之类干扰）', () => {
    assert.equal(cs.contentTypeOf('X-Content-Type-Options: nosniff\r\nContent-Type: Text/HTML; charset=x'), 'text/html')
    assert.equal(cs.contentTypeOf('Server: nginx'), '')
})

// ─────────────────────────────────────────────────────────────────
// B. 显式编码覆盖二进制判定（"选了编码还是乱码"必须变成历史）
// ─────────────────────────────────────────────────────────────────

test('B1 显式选了具体编码 ⇒ 即使判成二进制也按该编码解码', () => {
    const gbk = new Uint8Array([0xC4, 0xE3, 0xBA, 0xC3])   // "你好" 的 GBK 字节
    const bytes = new Uint8Array([...enc(headerOf('application/octet-stream')), ...gbk])
    const out = cs.decodePacketTextSync(b64Of(bytes), { charset: 'GBK' })
    assert.ok(out.endsWith('你好'), 'GBK 显式选择必须能把二进制判定的报文解成中文')
})

test('B2 显式选了具体编码 ⇒ zip 魔数也不再强制字节直显', () => {
    const bytes = new Uint8Array([...enc(headerOf('application/octet-stream')), 0x50, 0x4b, 0x03, 0x04, 0x41, 0x42])
    const out = cs.decodePacketTextSync(b64Of(bytes), { charset: 'UTF-8' })
    assert.ok(out.includes('AB'), '显式 UTF-8 时必须按文本解码（而不是 latin1 字节直显）')
})

test('B3 显式选「二进制」⇒ 即使能按文本读也强制字节直显', () => {
    const bytes = new Uint8Array([...enc(headerOf('text/html')), ...enc('中文')])
    const out = cs.decodePacketTextSync(b64Of(bytes), { charset: cs.CHARSET_BINARY })
    assert.ok(!out.includes('中文'), '显式「二进制」必须走 latin1 字节直显')
})

test('B4 编码优先级：本包本侧显式 > 设置>页面编码；都 Auto 才走自动链', () => {
    assert.equal(cs.resolveExplicitCharset('GBK', 'UTF-8'), 'GBK', '本包本侧优先')
    assert.equal(cs.resolveExplicitCharset('Auto', 'UTF-8'), 'UTF-8', '本包 Auto 时回落全局')
    assert.equal(cs.resolveExplicitCharset('', 'Auto'), '', '都 Auto ⇒ 空串（交给自动链）')
    assert.equal(cs.resolveExplicitCharset(cs.CHARSET_BINARY, 'UTF-8'), 'UTF-8',
        '本包选「二进制」不算文本编码 ⇒ 回落全局（二进制由 isBinaryCharset 单独短路）')
})

test('B5 全局页面编码确实生效：Auto 乱码 / 显式 GBK 正确（"设置里改了也没用"的修复）', () => {
    const pe = pageEncodingMod.pageEncoding
    const prev = pe.value
    // GBK 的"你好"是非法 UTF-8 字节序列 ⇒ 能区分"到底有没有按显式编码解"
    const bytes = new Uint8Array([...enc(headerOf('application/octet-stream')), 0xC4, 0xE3, 0xBA, 0xC3])
    const b64 = b64Of(bytes)
    try {
        pageEncodingMod.setPageEncoding('Auto')
        assert.ok(!cs.decodePacketTextSync(b64).includes('你好'), 'Auto 下不会凭空解出 GBK 中文')
        pageEncodingMod.setPageEncoding('GBK')
        assert.ok(cs.decodePacketTextSync(b64).endsWith('你好'),
            '全局显式 GBK 必须生效（旧实现里二进制分支从不吃编码）')
    } finally {
        pageEncodingMod.setPageEncoding(prev)
    }
})

// ─────────────────────────────────────────────────────────────────
// C. 每侧编码接线（扫描URL / 重放 / 爆破 三处都要带）
// ─────────────────────────────────────────────────────────────────

test('C1 扫描URL：请求/响应各有独立编码状态，胶囊可改并写回行对象', () => {
    const src = SRC('components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
    assert.ok(/const requestCharsetOverride = ref<string>\('Auto'\)/.test(src), '缺请求侧显式编码状态')
    assert.ok(/const responseCharsetOverride = ref<string>\('Auto'\)/.test(src), '缺响应侧显式编码状态')
    assert.ok(/row\.RequestCharset = val/.test(src) && /row\.ResponseCharset = val/.test(src),
        '胶囊选择必须写回行对象（供发送链路带走）')
    // 请求/响应各自把本侧显式编码作为第 6 个入参传给 resolvePacketCharset
    assert.ok(/resolvePacketCharset\([^;]*'request',\s*local\)/.test(src), '请求侧解码必须带本侧显式编码')
    assert.ok(/resolvePacketCharset\([^;]*'response',\s*local\)/.test(src), '响应侧解码必须带本侧显式编码')
    assert.ok(/syncCharsetOverrideFromRow\(\)/.test(src), '切行时必须把行上的显式编码读进本地状态')
    // 2026-11-28：胶囊迁入底部状态栏（common/PacketStatusBar 组件，2026-11-28 二轮起状态栏升级为
    // 状态/耗时/响应/最后请求统一组件，胶囊放在其 extra 插槽），tab 栏不再挂编码胶囊
    const nav = src.slice(src.indexOf('<nav class="sub-navigation">'), src.indexOf('</nav>'))
    assert.ok(nav.length > 0, '找不到 sub-navigation')
    assert.ok(!/CharsetBadge/.test(nav), '扫描URL：编码胶囊不得再挂在 tab 栏（已迁入底部状态栏）')
    const barStart = src.indexOf('<PacketStatusBar')
    const barEnd = src.indexOf('</PacketStatusBar>')
    assert.ok(barStart >= 0 && barEnd > barStart, '扫描URL：必须存在 PacketStatusBar 底部状态栏')
    assert.ok(/editable/.test(src.slice(barStart, barEnd)), '扫描URL：编码胶囊必须位于 PacketStatusBar 状态栏内且可编辑')
})

test('C2 扫描URL：全局页面编码变更不得覆盖本包本侧已显式选择的那一侧', () => {
    const src = SRC('components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
    const fn = src.slice(src.indexOf('watch(pageEncoding'), src.indexOf('async function updateRequestEditor'))
    assert.ok(/isExplicitCharset\(requestCharsetOverride\.value\)/.test(fn),
        'watch(pageEncoding) 必须判断请求侧是否已显式选择')
    assert.ok(/if \(reqFollows\)/.test(fn) && /if \(resFollows\)/.test(fn),
        '已显式选择的一侧不得跟随全局重解')
})

test('C3 发送到重放/爆破：载荷必须携带每侧显式编码', () => {
    const src = SRC('components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
    const fn = src.slice(src.indexOf('function buildSendPayload'), src.indexOf('function sendRowToReplay'))
    assert.ok(fn.length > 0, '找不到 buildSendPayload')
    assert.ok(/RequestCharset:/.test(fn) && /ResponseCharset:/.test(fn),
        '发送载荷必须带 RequestCharset / ResponseCharset')
    const hits = src.match(/buildSendPayload\(row\)/g) || []
    assert.equal(hits.length, 4, `四个发送入口都必须走 buildSendPayload（实际 ${hits.length} 处）`)
})

test('C4 重放：接收时落每侧编码字段，解码/发送/缓存都按它走', () => {
    const mod = SRC('components/ReplayModule.vue')
    const fn = mod.slice(mod.indexOf('function HttpReceivePacket'), mod.indexOf('function WebsocketReceivePacket'))
    assert.ok(/requestCharset:\s*String\(rawIncoming\.RequestCharset/.test(fn), '接收时必须落请求侧编码')
    assert.ok(/responseCharset:\s*String\(rawIncoming\.ResponseCharset/.test(fn), '接收时必须落响应侧编码')
    assert.ok(/requestCharset:\s*o\.requestCharset \|\| 'Auto'/.test(mod), 'makePacket 必须给编码字段默认值')

    const http = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
    assert.ok(/charset:\s*pkt\?\.requestCharset \|\| 'Auto'/.test(http), '请求侧 Worker 解码必须带本包编码')
    assert.ok(/charset:\s*pkt\?\.responseCharset \|\| 'Auto'/.test(http), '响应侧 Worker 解码必须带本包编码')
    // 2026-12-27「字节为真」：发送不再从文本按显式编码整体重编，直接发 rawBytes（看到什么字节就发什么字节）；
    // 显式编码的优先级改体现在「回写编码」上 —— 编辑改动的行按本包本侧显式编码编回字节
    assert.ok(/const name: string = charsetForTextDecode\(explicit\)/.test(http),
        '回写编码必须优先用本包本侧显式编码')
    assert.ok(/finalBytes = pkt\.rawBytes/.test(http) && /await flushRequestEdits\(\)/.test(http),
        '发送必须直接用真实字节 rawBytes（且先等编辑器回写完成）')
    assert.ok(/reqEncKey/.test(http) && /resEncKey/.test(http), '解码缓存 key 必须含显式编码')
    assert.ok(/function onPickCharset/.test(http), '重放也必须有编码胶囊的选择处理')
    // 2026-11-28：胶囊从 tab 旁迁入 ReplayModule 底部状态栏（.replay-statusbar），
    // ReplayHTTP 模板不再直接挂胶囊，改为 defineExpose 暴露状态/方法供状态栏使用
    const httpNav = http.slice(http.indexOf('<nav class="replay-subnav"'), http.indexOf('</nav>'))
    assert.ok(httpNav.length > 0, '找不到 replay-subnav')
    assert.ok(!/CharsetBadge/.test(httpNav), '重放：编码胶囊不得再挂在 tab 栏（已迁入状态栏）')
    assert.ok(/<CharsetBadge[\s\S]{0,400}editable/.test(mod), '重放状态栏必须渲染可编辑编码胶囊')
    assert.ok(/replay-statusbar-charset/.test(mod), '编码胶囊必须位于 .replay-statusbar 状态栏内')
    assert.ok(/reqCharsetShown,\s*resCharsetShown,\s*encodingGroups,\s*onPickCharset,/.test(http),
        'ReplayHTTP 必须通过 defineExpose 暴露编码胶囊所需的状态与方法')
})

test('C5 爆破：按本包显式编码解码，并作为下发 BodyCharset', () => {
    const src = SRC('components/BruteForceModule.vue')
    assert.ok(/const localCharset: string = String\(incoming\?\.RequestCharset/.test(src),
        '爆破必须读取载荷带来的显式编码')
    assert.ok(/decodePacketTextSync\(b64, \{ host, side: 'request', charset: localCharset \}\)/.test(src),
        '爆破同步解码必须带显式编码')
    assert.ok(/charset: info\.charset/.test(src), '爆破异步升级必须带显式编码')
    assert.ok(/packetCharset/.test(src) && /charsetForTextDecode\(local\)/.test(src),
        'effectiveBodyCharset 必须优先用步骤上的显式编码')
})

test('C6 编码胶囊组件：可编辑模式渲染下拉，只读模式保持旧行为', () => {
    const src = SRC('components/common/CharsetBadge.vue')
    assert.ok(/v-if="editable"/.test(src), '可编辑分支必须存在')
    assert.ok(/v-else-if="charset"/.test(src), '只读分支必须保留（其它调用点不传 editable）')
    assert.ok(/<EncodingMenu[\s\S]{0,200}fixed-position/.test(src), '必须复用 EncodingMenu 且走 fixed 定位')
    assert.ok(/emit\('change'/.test(src), '选择后必须向宿主抛 change')
})

test('C7 二进制判定三处实现必须同口径（主线程 / Worker / 内联 Worker）', () => {
    const files = [
        'components/js/utils/packetCharset.ts',
        'workers/packetCodec.worker.ts',
        'components/js/utils/packetCodecClient.ts',
    ]
    for (const f of files) {
        const s = SRC(f)
        assert.ok(!/octet-stream\|font\|zip\|gzip\|pdf\|wasm\|binary\|7z\|rar/.test(s),
            `${f} 仍是旧的"关键词命中即二进制"判定，必须与 packetCharset.looksBinary 同口径`)
        assert.ok(/0x50 && bytes\[1\] === 0x4b/.test(s), `${f} 必须含 zip 魔数判定`)
    }
})
