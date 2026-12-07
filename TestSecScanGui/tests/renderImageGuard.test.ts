/**
 * renderImageGuard.test.ts —— 「渲染」入口的图片正文护栏（2026-12-06 新增）
 *
 * ============================================================================
 * 用户报障
 * ============================================================================
 * 「GUI 项目 > 新建Web任务 > 扫描URL：响应是图片（协议头 Content-Type: image/png）时点『渲染』，
 *  显示出来的是 base64」，并要求排查全 GUI 所有「响应内容 → 渲染」的入口，同类问题一并修复。
 *
 * 根因（两层）：
 *   ① 扫描URL：渲染 computed 只在 viewMode === 'normal' 时解码，而渲染 iframe **只在 'render' 模式挂载**——
 *      真正显示的时候恰恰没解码，base64 原文直传构建器 ⇒ 整屏 base64（任何类型都中招，图片最显眼）。
 *   ② 各入口的图片分支只认「单一字节来源」：已解码文本一旦被按字符集解过（显式编码 / 域名编码表会让
 *      二进制判定失效），图片字节变成替换符，就拼出破图 / 满屏乱码。
 *
 * 统一方案（htmlProcessor 的「图片正文渲染」一节）——图片字节只认**能无损还原**的来源，按顺序：
 *   ① 调用方从原始报文字节里切出的正文 base64（最权威）→ ② 已解码文本按其字节口径还原 → ③ 都拿不到给明确提示。
 *   绝不把 base64 / 乱码当页面内容显示，也不拼破图。
 *
 * 本护栏锁四件事：
 *   ① 纯函数行为：imageMimeTypeOf / packetHeaderText / bodyBytesOfRenderText / bytesToBase64Chunked；
 *   ② 构建器行为：buildImageRenderHtml / buildRenderHtmlFromText / buildReplayRenderHtml / packetBodyBase64；
 *   ③ 报文编解码 Worker 的 render / renderText 两个分支：原始字节必须留给图片分支；
 *   ④ 接线（源码级）：六个入口 + Worker / 客户端 + 语言包。每条源码判据都配**负向自检**（把修复回退成
 *      旧写法后同一判据必须判红），否则正则一改坏就静默全绿 = 没有护栏。
 *
 * 六个「渲染」入口（修复后的字节来源）：
 *   · 扫描URL（HTTP_ScanUrl）    → 当前显示的这一份报文字节（packetBodyBase64）
 *   · 拦截（InterceptTab）        → 原始响应报文字节（未编辑时）；改过按当前文本还原
 *   · 重放（ReplayHTTP）          → Worker 里解码用的原始字节
 *   · 漏洞详情（VulnDetailPanel） → 装载时的原始报文（编辑器文本没被改过时）
 *   · POC 测试（VulnTestConfig）  → 节点文本回传：按 UTF-8 还原，失真给提示
 *   · 爆破 / 试跑（BrutePacketView）→ 同上
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/renderImageGuard.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

// pageEncoding.ts 在模块求值期读 localStorage ⇒ 先补最小替身，再动态 import（静态 import 会被提升）。
// 测试进程无 window.api ⇒ 只走**同步**解码这一层（渲染路径用的就是它）。
;(globalThis as any).localStorage = { getItem: () => null, setItem: () => {} }

const { setTranslator } = await import('../src/components/js/utils/i18nText.ts')
const { useCnTranslator, cnOf, enOf, hasCJK } = await import('./helpers/i18nTest.ts')
useCnTranslator()

const { decodePacketTextSync, packetBodyBase64, clearDomainCharsets } = await import('../src/components/js/utils/packetCharset.ts')
const {
  imageMimeTypeOf, bodyBytesOfRenderText, bodyOffsetOfBytes, packetHeaderText, bytesToBase64Chunked,
  buildImageRenderHtml, buildRenderHtmlFromText, buildReplayRenderHtml,
} = await import('../src/components/js/htmlProcessor.ts')

// ============================================================================
// 测试数据与工具
// ============================================================================
const toB64 = (bytes: Uint8Array): string => Buffer.from(bytes).toString('base64')
const fromB64 = (b64: string): Uint8Array => new Uint8Array(Buffer.from(b64, 'base64'))
const latin1 = (bytes: Uint8Array): string => Buffer.from(bytes).toString('latin1')
/** UTF-8 宽松解码：非法序列 → U+FFFD（等价于「文本被按字符集解过、字节丢了」） */
const utf8Lossy = (bytes: Uint8Array): string => new TextDecoder('utf-8').decode(bytes)
/** GBK 解码：模拟用户在编码胶囊上显式选了 GBK，图片字节被解成乱码 */
const gbkDecode = (bytes: Uint8Array): string => new TextDecoder('gbk').decode(bytes)

const bytesEq = (a: Uint8Array | null, b: Uint8Array) => Buffer.from(a || new Uint8Array(0)).equals(Buffer.from(b))

/** 伪 PNG 正文：PNG 魔数 + GBK 双字节 D6 D0（'中'，> 0xFF）+ NUL + 高位字节，覆盖各类「丢字节」形态 */
const PNG = Uint8Array.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0xd6, 0xd0, 0x00, 0xff])
/** 合法的 UTF-8 文本图片（SVG）：走节点文本通道也能无损还原 */
const SVG_BYTES = new TextEncoder().encode('<svg xmlns="http://www.w3.org/2000/svg"><text>中文</text></svg>')

const HEAD_PNG = 'HTTP/1.1 200 OK\r\nContent-Type: image/png\r\nContent-Length: 12\r\n\r\n'
const REQ_GET = 'GET /logo.png HTTP/1.1\r\nHost: img.example.com\r\n\r\n'
const REQ_PUT_PNG = 'PUT /logo.png HTTP/1.1\r\nHost: img.example.com\r\nContent-Type: image/png\r\nContent-Length: 12\r\n\r\n'

function packet(head: string, body: Uint8Array): Uint8Array {
  const h = Buffer.from(head, 'latin1')
  const out = new Uint8Array(h.length + body.length)
  out.set(h, 0)
  out.set(body, h.length)
  return out
}

const PNG_PACKET = packet(HEAD_PNG, PNG)
const PNG_PACKET_B64 = toB64(PNG_PACKET)

/** 从渲染 HTML 里取出 <img> 的 data URI：返回 [mime, 字节]；没有图片返回 null */
function imgOf(html: string): { mime: string, bytes: Uint8Array } | null {
  const m = /<img src="data:([^;"]+);base64,([^"]+)"/.exec(html)
  if (!m) return null
  return { mime: m[1], bytes: fromB64(m[2]) }
}

const hasImg = (html: string): boolean => /<img\s/.test(html)
const HINT_LOSSY = cnOf('common.renderImageLossy')
const HINT_EMPTY = cnOf('common.renderImageEmpty')

test('前置：两条提示文案在语言包里存在（否则下面的断言没有意义）', () => {
  assert.ok(HINT_LOSSY && HINT_LOSSY !== 'common.renderImageLossy', 'cn.json 缺 common.renderImageLossy')
  assert.ok(HINT_EMPTY && HINT_EMPTY !== 'common.renderImageEmpty', 'cn.json 缺 common.renderImageEmpty')
})

// ============================================================================
// ① 纯函数
// ============================================================================
test('纯函数①：imageMimeTypeOf —— 只认 image/* 主类型，剥参数、大小写不敏感', () => {
  assert.equal(imageMimeTypeOf('image/png'), 'image/png')
  assert.equal(imageMimeTypeOf('IMAGE/JPEG; charset=binary'), 'image/jpeg')
  assert.equal(imageMimeTypeOf('  image/svg+xml ; q=1 '), 'image/svg+xml')
  assert.equal(imageMimeTypeOf('image/webp;charset=UTF-8'), 'image/webp')
  assert.equal(imageMimeTypeOf('text/html'), '', '网页不是图片')
  assert.equal(imageMimeTypeOf('application/octet-stream'), '', '二进制流不等于图片（交给原有分支）')
  assert.equal(imageMimeTypeOf('multipart/form-data; boundary=x'), '', '表单上传不是图片正文')
  assert.equal(imageMimeTypeOf(''), '')
  assert.equal(imageMimeTypeOf(undefined as unknown as string), '')
  // 负向自检：判据不能松成「包含 image 就算」—— image/png 的 URL 出现在别的头里也不该中
  assert.equal(imageMimeTypeOf('text/html; ref=image/png'), '', '参数里带 image 字样不是图片')
})

test('纯函数②：packetHeaderText / bodyOffsetOfBytes —— 逐行找首个空行（CRLF / LF / 混排都认）', () => {
  clearDomainCharsets()
  // CRLF。返回值 = 头段 + 首个空行的换行；约定 text.slice(返回值.length) 就是正文
  const crlf = Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: image/png\r\n\r\nBODY', 'latin1')
  assert.equal(bodyOffsetOfBytes(crlf), crlf.length - 4, 'CRLF：正文起点 = 空行之后')
  assert.equal(packetHeaderText(latin1(crlf)), 'HTTP/1.1 200 OK\r\nContent-Type: image/png\r\n\r\n')
  assert.equal(latin1(crlf).slice(packetHeaderText(latin1(crlf)).length), 'BODY')
  // LF
  const lf = 'HTTP/1.1 200 OK\nContent-Type: image/png\n\nBODY'
  assert.equal(bodyOffsetOfBytes(Buffer.from(lf, 'latin1')), lf.length - 4)
  assert.equal(packetHeaderText(lf), 'HTTP/1.1 200 OK\nContent-Type: image/png\n\n')
  assert.equal(lf.slice(packetHeaderText(lf).length), 'BODY')
  // 混排：状态行 CRLF、头行 LF、空行 CRLF
  const mixed = 'HTTP/1.1 200 OK\r\nContent-Type: image/png\n\r\nBODY'
  assert.equal(packetHeaderText(mixed), 'HTTP/1.1 200 OK\r\nContent-Type: image/png\n\r\n')
  assert.equal(mixed.slice(packetHeaderText(mixed).length), 'BODY')
  // 正文里的空行不干扰：头是 LF，正文一上来就是 CRLFCRLF
  const tricky = 'HTTP/1.1 200 OK\nContent-Type: image/png\n\n' + '\r\n\r\n' + 'BODY'
  assert.equal(bodyOffsetOfBytes(Buffer.from(tricky, 'latin1')), 'HTTP/1.1 200 OK\nContent-Type: image/png\n\n'.length,
    '必须停在真正的头体分界，不能被正文里的 CRLFCRLF 带偏')
  // 负向自检：老的「先找 CRLFCRLF」写法在这个包上会切错（这正是字节偏移要逐行判定的原因）
  const oldSplit = tricky.indexOf(tricky.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n') + 4
  assert.notEqual(oldSplit, bodyOffsetOfBytes(Buffer.from(tricky, 'latin1')), '自检用例失效：老写法应与逐行判定结果不同')
  // 没有空行
  assert.equal(bodyOffsetOfBytes(Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: image/png', 'latin1')), -1)
  assert.equal(packetHeaderText('GET / HTTP/1.1\r\nHost: a.com'), '', '没有空行 → 头段为空（整段都当正文）')
  // 正文里带 CR/LF 字节的真实图片包
  const off = bodyOffsetOfBytes(PNG_PACKET)
  assert.equal(off, HEAD_PNG.length, '图片正文的起点 = 协议头长度')
})

test('纯函数③：bodyBytesOfRenderText —— latin1 字节透明；utf8 通道出现 U+FFFD / 孤立代理项即判失真', () => {
  const transparent = latin1(PNG)
  assert.ok(bytesEq(bodyBytesOfRenderText(transparent, 'latin1'), PNG), 'latin1：1 字符 = 1 字节，无损还原')
  assert.ok(bytesEq(bodyBytesOfRenderText('', 'latin1'), new Uint8Array(0)))
  assert.equal(bodyBytesOfRenderText('\u0100', 'latin1'), null, 'latin1 口径出现 > 0xFF 的字符 = 文本已被按字符集解过')
  assert.equal(bodyBytesOfRenderText(gbkDecode(PNG), 'latin1'), null, 'GBK 解过的文本按 latin1 还原不回来（必须判失真）')
  // utf8 口径
  const svgText = new TextDecoder('utf-8').decode(SVG_BYTES)
  assert.ok(bytesEq(bodyBytesOfRenderText(svgText, 'utf8'), SVG_BYTES), 'utf8：合法 UTF-8 文本重新编码即原始字节')
  // utf8 口径对「字节透明文本」会把 ≥ 0x80 的字符编成 2 字节：这正是它只用于节点文本通道、
  // 而 GUI 侧字节透明文本必须用 latin1 口径的原因
  assert.ok(bytesEq(bodyBytesOfRenderText(latin1(PNG), 'utf8'), new TextEncoder().encode(latin1(PNG))), 'utf8 口径按 TextEncoder 结果为准')
  assert.ok(!bytesEq(bodyBytesOfRenderText(latin1(PNG), 'utf8'), PNG), '同一段字节透明文本，utf8 口径还原不出原始字节')
  assert.equal(bodyBytesOfRenderText(utf8Lossy(PNG), 'utf8'), null, '出现 U+FFFD = 传输层已丢字节')
  assert.equal(bodyBytesOfRenderText('a\uD800b', 'utf8'), null, '孤立高代理会被 TextEncoder 静默编成替换符 → 判失真')
  assert.equal(bodyBytesOfRenderText('a\uDC00b', 'utf8'), null, '孤立低代理同理')
  assert.ok(bytesEq(bodyBytesOfRenderText('\uD83D\uDE00', 'utf8'), new TextEncoder().encode('\uD83D\uDE00')), '成对代理是合法字符，不得误判')
  // 负向自检：latin1 口径不能对失真文本「取低 8 位凑数」—— 旧实现正是这么拼出破图的
  const naiveLow8 = Uint8Array.from(Array.from(utf8Lossy(PNG), (c) => c.charCodeAt(0) & 0xff))
  assert.ok(!bytesEq(naiveLow8, PNG), '自检用例失效：取低 8 位竟还原出了原始字节')
})

test('纯函数④：bytesToBase64Chunked —— 跨多个 8KB 分块结果与整体编码一致', () => {
  const big = new Uint8Array(8192 * 3 + 5)
  for (let i = 0; i < big.length; i++) big[i] = (i * 7 + 3) & 0xff
  assert.equal(bytesToBase64Chunked(big), toB64(big), '分块编码不得丢块 / 串位')
  assert.equal(bytesToBase64Chunked(new Uint8Array(0)), '')
  assert.equal(bytesToBase64Chunked(PNG), toB64(PNG))
  // 分块边界：恰好一块 / 多一字节 / 跨两块
  for (const n of [8191, 8192, 8193, 16384]) {
    assert.equal(bytesToBase64Chunked(big.subarray(0, n)), toB64(big.subarray(0, n)), `长度 ${n} 的分块编码`)
  }
})

// ============================================================================
// ② 构建器：buildImageRenderHtml
// ============================================================================
test('构建器①：权威正文 base64 优先于文本（文本已被按字符集解乱也不影响）', () => {
  for (const garbled of [utf8Lossy(PNG), gbkDecode(PNG)]) {
    const html = buildImageRenderHtml('image/png', garbled, { bodyBase64: () => toB64(PNG), lossyHint: '不应出现' })
    const img = imgOf(html)
    assert.ok(img, '必须输出 <img>')
    assert.equal(img!.mime, 'image/png')
    assert.ok(bytesEq(img!.bytes, PNG), 'data URI 里的字节必须与原始正文逐字节一致')
    assert.ok(!html.includes('不应出现') && !html.includes('\uFFFD'), '出图成功时不得带出提示或乱码文本')
  }
  // 带 base64 换行包装（PEM 风格）也要能用
  const wrapped = toB64(PNG).replace(/(.{4})/g, '$1\r\n')
  const img = imgOf(buildImageRenderHtml('image/png', '', { bodyBase64: () => wrapped }))
  assert.ok(img && bytesEq(img.bytes, PNG), '权威 base64 的换行包装要剥掉')
  // Content-Type 带参数：data URI 只取主类型
  const webp = imgOf(buildImageRenderHtml('image/webp; charset=binary', '', { bodyBase64: () => toB64(PNG) }))
  assert.equal(webp?.mime, 'image/webp')
})

test('构建器②：没有权威字节时，latin1 字节透明文本按 1 字符 = 1 字节还原', () => {
  const img = imgOf(buildImageRenderHtml('image/png', latin1(PNG)))
  assert.ok(img, '字节透明文本必须能出图')
  assert.ok(bytesEq(img!.bytes, PNG))
  // 默认口径 = latin1（不传 textEncoding）
  assert.ok(bytesEq(imgOf(buildImageRenderHtml('image/png', latin1(PNG), {}))!.bytes, PNG))
})

test('构建器③：utf8 文本通道 —— 合法 UTF-8 原样编码；含 U+FFFD 给提示而不是破图', () => {
  const svgText = new TextDecoder('utf-8').decode(SVG_BYTES)
  const ok = imgOf(buildImageRenderHtml('image/svg+xml', svgText, { textEncoding: 'utf8' }))
  assert.ok(ok && bytesEq(ok.bytes, SVG_BYTES), '合法 UTF-8 文本按 UTF-8 重新编码即原始字节')
  assert.equal(ok!.mime, 'image/svg+xml')
  // 同一段 SVG 文本若按 latin1 口径判：含 > 0xFF 字符 → 判失真（说明口径参数是有意义的）
  assert.equal(hasImg(buildImageRenderHtml('image/svg+xml', svgText, { textEncoding: 'latin1' })), false,
    'latin1 口径还原不了含多字节字符的文本')
  // 位图：utf8 口径 + U+FFFD → 提示
  const html = buildImageRenderHtml('image/png', utf8Lossy(PNG), { textEncoding: 'utf8', lossyHint: '已失真提示' })
  assert.equal(hasImg(html), false, '字节已丢不得拼 <img>（浏览器里就是一张破图）')
  assert.ok(html.includes('已失真提示'), '必须显示调用方传入的提示文案')
})

test('构建器④：空正文 / 失真正文的提示页不含 <img，也不把正文当页面内容显示', () => {
  for (const body of ['', '   ', '\r\n']) {
    const html = buildImageRenderHtml('image/png', body, { textEncoding: 'utf8', lossyHint: '不应出现' })
    assert.equal(hasImg(html), false, '空正文不得出图')
    assert.ok(html.includes(HINT_EMPTY), '空正文显示「声明为图片但正文为空」')
    assert.ok(!html.includes('不应出现'), '空正文不走失真提示')
  }
  // 失真正文：没传 lossyHint → 用 tt 取 common.renderImageLossy（主线程有翻译器）
  const garbled = utf8Lossy(PNG)
  const html = buildImageRenderHtml('image/png', garbled, { textEncoding: 'utf8' })
  assert.equal(hasImg(html), false)
  assert.ok(html.includes(HINT_LOSSY), '没传 lossyHint 时用语言包里的 common.renderImageLossy')
  // 提示页里只有提示文案：乱码正文、base64 文本都不得出现
  for (const bad of [garbled, toB64(PNG), PNG_PACKET_B64]) {
    const out = buildImageRenderHtml('image/png', bad, { textEncoding: 'utf8' })
    assert.equal(hasImg(out), false, `不得出图（正文是 ${bad === garbled ? '乱码' : 'base64 文本'}）`)
    assert.ok(!out.includes('\uFFFD'), '提示页不得带出替换符')
    assert.ok(!out.includes(bad.trim()), '提示页不得把原样正文当页面内容显示（= 用户报障的「满屏 base64」）')
  }
  // 正文本身就是一段 base64 文本（调用方没解码 / 服务端返回的就是 base64）：文本「可还原」但那不是图片字节。
  // 任何真实图片的字节都不可能只含 base64 字母表字符 → 不拿它拼破图，给提示。
  for (const enc of ['latin1', 'utf8'] as const) {
    const out = buildImageRenderHtml('image/png', toB64(PNG), { textEncoding: enc, lossyHint: '不是图片字节' })
    assert.equal(hasImg(out), false, `textEncoding=${enc}：base64 文本正文不得拼 <img>`)
    assert.ok(out.includes('不是图片字节'), '必须给提示')
  }
  // 负向自检：base64 文本确实是「可还原」的（不拦就会拿去拼 <img>）
  assert.ok(bodyBytesOfRenderText(toB64(PNG), 'latin1'), '自检用例失效：base64 文本应能按 latin1 还原成字节')
  // 权威来源给了字节时不受这条影响（哪怕正文文本碰巧长得像 base64）
  const authoritative = buildImageRenderHtml('image/png', toB64(PNG), { bodyBase64: () => toB64(PNG) })
  assert.ok(bytesEq(imgOf(authoritative)?.bytes || null, PNG))
  // Worker 线程里没有翻译器：未注入时 tt 返回键名（可见、不崩），文案由调用方传入
  setTranslator(null)
  try {
    const noTr = buildImageRenderHtml('image/png', garbled, { textEncoding: 'utf8' })
    assert.ok(noTr.includes('common.renderImageLossy') && !hasImg(noTr), '未注入翻译器时回落键名')
  } finally {
    useCnTranslator()
  }
  // 负向自检：失真文本确实还原不出字节（否则「提示」分支就是死代码）
  assert.equal(bodyBytesOfRenderText(garbled, 'utf8'), null)
})

test('构建器⑤：bodyBase64 返回非 base64 / 抛异常时退回从文本还原，不崩', () => {
  const body = latin1(PNG)
  const notB64 = imgOf(buildImageRenderHtml('image/png', body, { bodyBase64: () => '这不是 base64！！' }))
  assert.ok(notB64 && bytesEq(notB64.bytes, PNG), '非 base64 的「权威来源」不用，退回从文本还原')
  const thrown = imgOf(buildImageRenderHtml('image/png', body, {
    bodyBase64: () => { throw new Error('取字节失败（当前包没有原始字节）') },
  }))
  assert.ok(thrown && bytesEq(thrown.bytes, PNG), '取字节抛异常同样退回从文本还原')
  assert.equal(imgOf(buildImageRenderHtml('image/png', body, { bodyBase64: () => '' }))?.bytes.length, PNG.length, '空串 = 没有权威来源')
  assert.equal(imgOf(buildImageRenderHtml('image/png', body, { bodyBase64: () => null as unknown as string }))?.bytes.length, PNG.length)
  // 权威来源抛异常且文本也还原不了 → 提示（不崩、不出破图）
  const out = buildImageRenderHtml('image/png', gbkDecode(PNG), { bodyBase64: () => { throw new Error('x') }, lossyHint: '兜底提示' })
  assert.equal(hasImg(out), false)
  assert.ok(out.includes('兜底提示'))
})

// ============================================================================
// ② 构建器：buildRenderHtmlFromText（扫描URL / 漏洞详情链路）
// ============================================================================
test('扫描URL 链路：报障场景（Content-Type: image/png）渲染出与原始字节一致的图片，而不是 base64 文本', () => {
  clearDomainCharsets()
  const row = { value: { URL: 'http://img.example.com/logo.png', Domain: 'http://img.example.com' } }
  // HTTP_ScanUrl.vue 修复后的调用形态：先同步解码，再把「当前显示的这一份」报文字节交给图片分支
  const text = decodePacketTextSync(PNG_PACKET_B64, { host: 'img.example.com', side: 'response' })
  const html = buildRenderHtmlFromText(text, 1, row, {
    bodyBase64: () => packetBodyBase64(PNG_PACKET_B64),
    lossyHint: '不应出现',
  })
  const img = imgOf(html)
  assert.ok(img, `必须输出 <img>，实际: ${JSON.stringify(html.slice(0, 120))}`)
  assert.ok(bytesEq(img!.bytes, PNG), '图片字节必须与响应正文逐字节一致')
  assert.ok(!html.includes(PNG_PACKET_B64) && !html.includes('不应出现'), '不得出现整包 base64 文本 / 提示文案')

  // 负向自检（复现用户看到的故障）：渲染模式下没解码、base64 原文直传构建器 → 原样输出 = 满屏 base64
  const bug = buildRenderHtmlFromText(PNG_PACKET_B64, 1, row, { bodyBase64: () => packetBodyBase64(PNG_PACKET_B64) })
  assert.equal(bug, PNG_PACKET_B64, '自检用例失效：未解码的 base64 入参应被原样输出（这正是接线护栏存在的理由）')
  assert.equal(hasImg(bug), false)
})

test('扫描URL 链路：显式指定编码（GBK）后文本已乱，仍按原始字节出图；没有原始字节时明确提示', () => {
  clearDomainCharsets()
  const row = { value: { URL: 'http://img.example.com/logo.png', Domain: 'http://img.example.com' } }
  // 编码胶囊上选了 GBK：显式编码覆盖二进制判定 → 图片字节被解成乱码文本
  const garbled = decodePacketTextSync(PNG_PACKET_B64, { host: 'img.example.com', side: 'response', charset: 'GBK' })
  assert.ok(garbled.length < PNG_PACKET.length, '前置：显式 GBK 下图片字节被解成多字节字符（文本不再是 1 字符 = 1 字节）')
  assert.equal(bodyBytesOfRenderText(garbled.slice(garbled.indexOf('\r\n\r\n') + 4), 'latin1'), null, '前置：GBK 解过的正文按 latin1 还原不回来')

  const html = buildRenderHtmlFromText(garbled, 1, row, { bodyBase64: () => packetBodyBase64(PNG_PACKET_B64) })
  assert.ok(bytesEq(imgOf(html)!.bytes, PNG), '文本已乱也必须按原始字节出图')

  // 没有原始字节（既没传 bodyBase64、行上也没有 ResponseBody）→ 提示页，而不是乱码 / 破图
  const noBytes = buildRenderHtmlFromText(garbled, 1, row, { lossyHint: '缺字节提示' })
  assert.equal(hasImg(noBytes), false)
  assert.ok(noBytes.includes('缺字节提示') && !noBytes.includes('\uFFFD'))
})

test('扫描URL 链路：请求侧图片（source=0）、行字段兜底、协议头行首锚定', () => {
  clearDomainCharsets()
  // 请求侧：PUT 一张图（Content-Type: image/png 的请求体）
  const reqPacket = packet(REQ_PUT_PNG, PNG)
  const reqB64 = toB64(reqPacket)
  const row = { value: { URL: 'http://img.example.com/logo.png', Domain: 'http://img.example.com' } }
  const reqHtml = buildRenderHtmlFromText(decodePacketTextSync(reqB64, { side: 'request' }), 0, row,
    { bodyBase64: () => packetBodyBase64(reqB64) })
  assert.ok(bytesEq(imgOf(reqHtml)!.bytes, PNG), '请求体的图片同样渲染成图片')

  // 行字段兜底（漏洞详情的 renderRow 就是这么给的）：不传 opts 也要出图
  const rowWithBody = { value: { ...row.value, ResponseBody: toB64(PNG), RequestBody: toB64(PNG) } }
  const text = decodePacketTextSync(PNG_PACKET_B64, { side: 'response' })
  assert.ok(bytesEq(imgOf(buildRenderHtmlFromText(text, 1, rowWithBody))!.bytes, PNG), '行上 ResponseBody 仍是可用的字节来源')
  assert.ok(bytesEq(imgOf(buildRenderHtmlFromText(text, 0, rowWithBody))!.bytes, PNG), '请求侧读行上的 RequestBody')
  // 调用方传入的 bodyBase64 优先于行字段
  const other = Uint8Array.from([1, 2, 3])
  assert.ok(bytesEq(imgOf(buildRenderHtmlFromText(text, 1, rowWithBody, { bodyBase64: () => toB64(other) }))!.bytes, other))

  // 协议头行首锚定：排在前面、名字或值里带「Content-Type:」的头不得被误认
  const trickyHeads = [
    'HTTP/1.1 200 OK\r\nX-Content-Type: text/plain\r\nContent-Type: image/png\r\n\r\n',
    'HTTP/1.1 200 OK\r\nSet-Cookie: a=Content-Type:%20text/html\r\nContent-Type: image/png\r\n\r\n',
    'HTTP/1.1 200 OK\r\nX-Content-Type-Options: nosniff\r\nContent-Type: image/png\r\n\r\n',
  ]
  for (const head of trickyHeads) {
    const b64 = toB64(packet(head, PNG))
    const html = buildRenderHtmlFromText(decodePacketTextSync(b64, { side: 'response' }), 1, row,
      { bodyBase64: () => packetBodyBase64(b64) })
    assert.ok(bytesEq(imgOf(html)?.bytes || null, PNG), `协议头 ${JSON.stringify(head.split('\r\n')[1])} 不得干扰图片判定`)
  }
  // 负向自检：修复前的无锚定正则在「X-Content-Type:」上确实会取错（所以行首锚定不是多余的）
  const oldPick = (h: string) => (h.match(/Content-Type:\s*([^\r\n]+)/i) || [])[1]
  assert.equal((oldPick(trickyHeads[0]) || '').trim(), 'text/plain', '自检用例失效：旧正则应误取 X-Content-Type 的值')
  assert.equal((oldPick(trickyHeads[1]) || '').trim(), '%20text/html', '自检用例失效：旧正则应误取 Cookie 值里的字样')
  assert.equal((oldPick(trickyHeads[2]) || '').trim(), 'image/png', 'nosniff 这个头旧正则本来就不会误取（别把它当反例）')

  // 非图片类型不受影响：text/html 仍走网页渲染（原有的 CSP 注入照旧）、JSON 仍格式化
  const htmlPage = 'HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html><body>hi</body></html>'
  const renderedPage = buildRenderHtmlFromText(htmlPage, 1, row)
  assert.ok(renderedPage.includes('<html><body>hi</body></html>'), '网页正文原样保留')
  assert.equal(hasImg(renderedPage), false)
  const json = 'HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{"a":1}'
  assert.ok(buildRenderHtmlFromText(json, 1, row).includes('&quot;a&quot;') || buildRenderHtmlFromText(json, 1, row).includes('"a"'))
  assert.equal(hasImg(buildRenderHtmlFromText(json, 1, row)), false)
  // 报文整体是一段未解码的 base64（用户报障的形态）：构建器不解码、不认图片，原样返回 ——
  // 所以「先解码再构建」只能由调用方保证（见下面的接线护栏）
  assert.equal(buildRenderHtmlFromText(PNG_PACKET_B64, 1, row), PNG_PACKET_B64)
})

test('buildReplayRenderHtml：图片分支三种字节来源（权威 base64 / latin1 文本 / utf8 失真提示）', () => {
  // ① 权威 base64：文本已乱也出图
  const garbledPacket = HEAD_PNG + gbkDecode(PNG)
  assert.ok(bytesEq(imgOf(buildReplayRenderHtml(garbledPacket, REQ_GET, false, '空', { bodyBase64: () => toB64(PNG) }))!.bytes, PNG))
  // ② 只有 latin1 字节透明文本（重放里 Hex 编辑过 / 本地直发的包就是这个口径）：按文本还原
  assert.ok(bytesEq(imgOf(buildReplayRenderHtml(latin1(PNG_PACKET), REQ_GET, false))!.bytes, PNG))
  // LF 换行的包同样可以（只换协议头的行尾：图片字节里的 0D 0A 必须原样保留）
  const lfPacket = HEAD_PNG.replace(/\r\n/g, '\n') + latin1(PNG)
  assert.ok(bytesEq(imgOf(buildReplayRenderHtml(lfPacket, REQ_GET, false))!.bytes, PNG), 'LF 头的包')
  // ③ utf8 文本通道失真 → 调用方传入的提示
  const lossy = buildReplayRenderHtml(HEAD_PNG + utf8Lossy(PNG), REQ_GET, false, undefined, { textEncoding: 'utf8', lossyHint: '文本通道失真' })
  assert.equal(hasImg(lossy), false)
  assert.ok(lossy.includes('文本通道失真') && !lossy.includes('\uFFFD'))
  // utf8 文本通道的合法文本图片（SVG）能出图
  const svg = buildReplayRenderHtml('HTTP/1.1 200 OK\r\nContent-Type: image/svg+xml\r\n\r\n' + new TextDecoder().decode(SVG_BYTES),
    REQ_GET, false, undefined, { textEncoding: 'utf8' })
  assert.ok(bytesEq(imgOf(svg)?.bytes || null, SVG_BYTES))
  // 空正文：沿用原有的空响应体占位
  assert.equal(buildReplayRenderHtml(HEAD_PNG, REQ_GET, false, '空响应体'), buildReplayRenderHtml(HEAD_PNG, REQ_GET, false, '空响应体'))
  assert.ok(buildReplayRenderHtml(HEAD_PNG, REQ_GET, false, '空响应体').includes('空响应体'))
  assert.equal(hasImg(buildReplayRenderHtml(HEAD_PNG, REQ_GET, false, '空响应体')), false)
})

test('packetBodyBase64：从「当前显示的这一份」报文里切正文（CRLF / LF / 无空行 / 非 base64 / 请求包）', () => {
  assert.equal(packetBodyBase64(PNG_PACKET_B64), toB64(PNG), 'CRLF 包：正文 base64')
  assert.equal(packetBodyBase64(toB64(packet(REQ_PUT_PNG, PNG))), toB64(PNG), '请求包：请求体')
  const lfPacket = packet(HEAD_PNG.replace(/\r\n/g, '\n'), PNG)
  assert.equal(packetBodyBase64(toB64(lfPacket)), toB64(PNG), 'LF 包')
  // 正文自己带 CRLF / 空行字节：只认第一个空行
  const bodyWithBlank = Uint8Array.from([0x0d, 0x0a, 0x0d, 0x0a, 0x41, 0x0a, 0x0a, 0xff])
  assert.equal(packetBodyBase64(toB64(packet(HEAD_PNG, bodyWithBlank))), toB64(bodyWithBlank), '正文里的空行不得被当成头体分界')
  // 头是 LF、正文以 CRLFCRLF 开头：逐行判定仍停在真正的分界
  const tricky = toB64(packet('HTTP/1.1 200 OK\nContent-Type: image/png\n\n', bodyWithBlank))
  assert.equal(packetBodyBase64(tricky), toB64(bodyWithBlank))
  assert.equal(packetBodyBase64(toB64(Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: image/png', 'latin1'))), '', '没有空行 → 空串')
  assert.equal(packetBodyBase64('这不是 base64！！'), '', '非 base64 → 空串（调用方退回从文本还原）')
  assert.equal(packetBodyBase64(''), '')
  assert.equal(packetBodyBase64(latin1(PNG_PACKET)), '', '明文报文 → 空串')
})

// ============================================================================
// ③ 报文编解码 Worker：render / renderText 两个分支
// ============================================================================
const posted: any[] = []
;(globalThis as any).self = { postMessage: (m: any) => posted.push(m) }
await import(pathToFileURL(fileURLToPath(new URL('../src/workers/packetCodec.worker.ts', import.meta.url))).href)
const workerOnMessage: (e: { data: any }) => void = (globalThis as any).self.onmessage
assert.equal(typeof workerOnMessage, 'function', 'Worker 模块应在 self 上注册 onmessage')

function runWorker(req: Record<string, unknown>): any {
  posted.length = 0
  workerOnMessage({ data: { isHttps: false, ...req } })
  assert.equal(posted.length, 1, 'Worker 必须回一条消息')
  return posted[0]
}

test('Worker render：原始字节在 Worker 里，图片分支拿到精确正文（即使编码被显式指定成 GBK、文本已乱）', () => {
  clearDomainCharsets()
  const reqB64 = toB64(Buffer.from(REQ_GET, 'latin1'))
  for (const enc of ['Auto', 'GBK']) {
    const r = runWorker({ id: 1, kind: 'render', side: 'response', requestB64: reqB64, responseB64: PNG_PACKET_B64, encoding: enc, imageLossyHint: '不应出现' })
    assert.equal(r.ok, true, `encoding=${enc} 失败: ${r.error}`)
    assert.ok(bytesEq(imgOf(r.html)?.bytes || null, PNG), `encoding=${enc}：必须按原始字节出图`)
    assert.ok(!r.html.includes('不应出现'))
  }
  // 请求侧
  const put = toB64(packet(REQ_PUT_PNG, PNG))
  const r2 = runWorker({ id: 2, kind: 'render', side: 'request', requestB64: put, responseB64: PNG_PACKET_B64, encoding: 'Auto' })
  assert.ok(bytesEq(imgOf(r2.html)?.bytes || null, PNG), '请求侧图片按请求包的原始字节出图')
  // 分侧编码：请求 GBK 文本 + 响应图片 —— 响应显式 GBK 时文本已乱，仍按字节出图
  const r3 = runWorker({ id: 3, kind: 'render', side: 'response', requestB64: reqB64, responseB64: PNG_PACKET_B64,
    requestEncoding: 'GBK', responseEncoding: 'GBK', imageLossyHint: '不应出现' })
  assert.ok(bytesEq(imgOf(r3.html)?.bytes || null, PNG))
  // 负向自检：只给乱码文本（没有字节）时 Worker 给的是提示 —— 说明「字节留给图片分支」这条接线是必要的
  const onlyText = runWorker({ id: 4, kind: 'renderText', side: 'response', rawRequest: REQ_GET, rawResponse: HEAD_PNG + gbkDecode(PNG), imageLossyHint: '仅文本提示' })
  assert.equal(hasImg(onlyText.html), false)
  assert.ok(onlyText.html.includes('仅文本提示'))
})

test('Worker renderText：base64 侧顺带解码并保留字节；纯文本侧按口径还原或提示', () => {
  clearDomainCharsets()
  // ① 响应是 base64 原文（请求是明文）：Worker 里解码，字节留给图片分支
  const r1 = runWorker({ id: 1, kind: 'renderText', side: 'response', rawRequest: REQ_GET, rawResponse: '', responseB64: PNG_PACKET_B64, responseEncoding: 'GBK' })
  assert.equal(r1.ok, true, r1.error)
  assert.ok(bytesEq(imgOf(r1.html)?.bytes || null, PNG), 'base64 侧带原始字节，GBK 下文本已乱也要出图')
  // ② 两侧都是明文（重放里 Hex 编辑过 / 本地直发的包）：latin1 字节透明文本按文本还原
  //    （LF 版只换协议头的行尾：图片字节里的 0D 0A 必须原样保留）
  for (const text of [latin1(PNG_PACKET), HEAD_PNG.replace(/\r\n/g, '\n') + latin1(PNG)]) {
    const r = runWorker({ id: 2, kind: 'renderText', side: 'response', rawRequest: REQ_GET, rawResponse: text })
    assert.equal(r.ok, true, r.error)
    assert.ok(bytesEq(imgOf(r.html)?.bytes || null, PNG), 'latin1 明文包必须能出图')
  }
  // ③ 明文已失真（U+FFFD）且没有字节 → 调用方传入的提示
  const r3 = runWorker({ id: 3, kind: 'renderText', side: 'response', rawRequest: REQ_GET, rawResponse: HEAD_PNG + utf8Lossy(PNG), imageLossyHint: '失真提示' })
  assert.equal(hasImg(r3.html), false)
  assert.ok(r3.html.includes('失真提示'))
  // ④ 请求侧：带 requestB64 的图片请求
  const put = toB64(packet(REQ_PUT_PNG, PNG))
  const r4 = runWorker({ id: 4, kind: 'renderText', side: 'request', rawRequest: '', rawResponse: '', requestB64: put })
  assert.ok(bytesEq(imgOf(r4.html)?.bytes || null, PNG))
  // ⑤ 没带 base64 的旧调用形态（rawRequest / rawResponse 明文）依旧成立：网页照常渲染
  const page = 'HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html><body>ok</body></html>'
  const r5 = runWorker({ id: 5, kind: 'renderText', side: 'response', rawRequest: REQ_GET, rawResponse: page })
  assert.ok(r5.html.includes('<body>ok</body>'), '非图片响应的渲染不得受影响')
})

// ============================================================================
// ④ 接线护栏（源码级）：每条判据先过负向自检（把修复回退成旧写法必须判红），再查真实源码
// ============================================================================
const SRC = (rel: string): string => readFileSync(fileURLToPath(new URL('../src/' + rel, import.meta.url)), 'utf8')

/** 先证明判据会红（bad = 回退成旧写法 / 缺接线的源码），再证明真实源码是绿的 */
function assertWiring(name: string, rule: (src: string) => boolean, real: string, bad: string): void {
  assert.notEqual(real, bad, `${name}：负向样本与真实源码相同（替换没生效，自检无意义）`)
  assert.equal(rule(bad), false, `${name}：护栏自检失败 —— 判据识别不出回退写法（判据已失效）`)
  assert.equal(rule(real), true, `${name}：接线缺失或被改动（见 tests/renderImageGuard.test.ts 头注）`)
}

const count = (src: string, re: RegExp): number => (src.match(re) || []).length

test('接线①：扫描URL —— 渲染模式必须先解码再构建；图片正文字节取当前报文', () => {
  const real = SRC('components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
  const rule = (src: string): boolean => {
    const req = src.slice(src.indexOf('const requestRenderHtml = computed('), src.indexOf('const responseRenderHtml = computed('))
    const res = src.slice(src.indexOf('const responseRenderHtml = computed('), src.indexOf('// 新增：把 base64 转成 Uint8Array'))
    if (!req || !res) return false
    const side = (block: string, v: string): boolean =>
      new RegExp(`if \\(\\w+ViewMode\\.value !== 'render' \\|\\| !${v}\\.value\\) return ''`).test(block)
      && new RegExp(`return buildRenderHtmlFromText\\(\\s*decodePacketTextSync\\(${v}\\.value`).test(block)
    // 旧门控（viewMode === 'normal' 才解码）：渲染 iframe 只在 render 模式显示，这个写法 = 渲染时拿到的是未解码的 base64。
    // 只看这两个 computed 内部 —— 文件里别处的 viewMode === 'normal' 是编辑器装载的正常判断，不在护栏范围。
    const oldGate = (block: string): boolean => /ViewMode\.value === 'normal'/.test(block)
    return side(req, 'requestText') && side(res, 'responseText') && !oldGate(req) && !oldGate(res)
  }
  // 回退①：请求侧改回「只有 normal 模式才解码」的三元写法
  const bad1 = real.replace(
    "if (requestViewMode.value !== 'render' || !requestText.value) return ''\n    return buildRenderHtmlFromText(\n        decodePacketTextSync(requestText.value, {",
    "return buildRenderHtmlFromText(\n        requestViewMode.value === 'normal'\n        ? decodePacketTextSync(requestText.value, {")
  assertWiring('扫描URL 渲染模式解码', rule, real, bad1)
  // 回退②：响应侧不带门控（render 模式照常构建，但 normal 模式也白算一遍 —— 与「只在 render 模式挂载 iframe」不一致）
  const bad2 = real.replace("if (responseViewMode.value !== 'render' || !responseText.value) return ''", "if (!responseText.value) return ''")
  assertWiring('扫描URL 渲染模式解码', rule, real, bad2)

  const bytesRule = (src: string): boolean =>
    /bodyBase64: \(\) => packetBodyBase64\(requestText\.value\)/.test(src)
    && /bodyBase64: \(\) => packetBodyBase64\(responseText\.value\)/.test(src)
    && /import \{[^}]*packetBodyBase64[^}]*\} from '@\/components\/js\/utils\/packetCharset'/.test(src)
  const bad3 = real.replace(/bodyBase64: \(\) => packetBodyBase64\(requestText\.value\), /, '')
  assertWiring('扫描URL 图片字节来源', bytesRule, real, bad3)
})

test('接线②：拦截 —— 图片分支走 buildImageRenderHtml，未编辑时取原始响应报文字节', () => {
  const real = SRC('components/subcomponent/NewWebTask/InterceptTab.vue')
  const rule = (src: string): boolean =>
    /import \{[^}]*buildImageRenderHtml[^}]*\} from '@\/components\/js\/htmlProcessor'/.test(src)
    && /if \(imageMimeTypeOf\(contentType\)\) \{[\s\S]{0,700}?return buildImageRenderHtml\(contentType,/.test(src)
    && /packetBodyBase64\(row\.RawResponseB64\)/.test(src)
    && /!row\.responseDirty/.test(src)
    && /buildRenderFromText\(row\.editedResponse, row\.URL, row\)/.test(src)
  const bad1 = real.replace('buildRenderFromText(row.editedResponse, row.URL, row)', 'buildRenderFromText(row.editedResponse, row.URL)')
  assertWiring('拦截 调用点传行', rule, real, bad1)
  const bad2 = real.replace(/  const contentType = getHeaderValue\(packetHeaderText\(text\), 'Content-Type'\)\r?\n  if \(imageMimeTypeOf\(contentType\)\) \{[\s\S]*?\n  \}\n/, '')
  assertWiring('拦截 图片分支', rule, real, bad2)
})

test('接线③：重放 —— 4 处渲染调用都带图片失真提示；字节装载路径把原始响应字节交给 Worker', () => {
  const real = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  const rule = (src: string): boolean =>
    count(src, /imageLossyHint: t\('common\.renderImageLossy'\),/g) === 4
    && /responseB64: respB64ForImage,/.test(src)
    && /const respB64ForImage = responseData instanceof Uint8Array\s+&& imageMimeTypeOf\(getHeaderValue\(packetHeaderText\(displayText\), 'Content-Type'\)\)/.test(src)
    && /\? uint8ArrayToBase64\(responseData\)/.test(src)
  const bad1 = real.replace(/(\r?\n\s*)imageLossyHint: t\('common\.renderImageLossy'\),/, '$1')
  assertWiring('重放 失真提示透传', rule, real, bad1)
  const bad2 = real.replace('          responseB64: respB64ForImage,\n', '')
  assertWiring('重放 原始字节交给 Worker', rule, real, bad2)
})

test('接线④：POC 测试 —— 图片按 UTF-8 文本口径还原字节并带失真提示', () => {
  const real = SRC('components/subcomponent/VulnList/VulnTestConfig.vue')
  const rule = (src: string): boolean =>
    /buildReplayRenderHtml\(rawResp, reqTextRef\.value, false, undefined,\s*\{ textEncoding: 'utf8', lossyHint: t\('common\.renderImageLossy'\) \}\)/.test(src)
  const bad = real.replace(/buildReplayRenderHtml\(rawResp, reqTextRef\.value, false, undefined,\s*\{ textEncoding: 'utf8', lossyHint: t\('common\.renderImageLossy'\) \}\)/,
    'buildReplayRenderHtml(rawResp, reqTextRef.value, false)')
  assertWiring('POC 测试 图片分支', rule, real, bad)
})

test('接线⑤：爆破 / 试跑 —— 渲染 iframe 绑定图片分流后的文档（两侧），文本口径 utf8', () => {
  const real = SRC('components/subcomponent/BruteForce/BrutePacketView.vue')
  const rule = (src: string): boolean =>
    /:srcdoc="responseRenderSrcdoc"/.test(src) && /:srcdoc="requestRenderSrcdoc"/.test(src)
    && /const responseRenderDoc = computed\(\(\) => responseBodyOf\(/.test(src)
    && /return buildImageRenderHtml\(contentType, body, \{\s*textEncoding: 'utf8',\s*lossyHint: tt\('common\.renderImageLossy'\),?\s*\}\)/.test(src)
  const bad1 = real.replace(':srcdoc="responseRenderSrcdoc"', ':srcdoc="responseRenderDoc"')
  assertWiring('爆破 响应渲染绑定', rule, real, bad1)
  const bad2 = real.replace(':srcdoc="requestRenderSrcdoc"', ':srcdoc="requestRenderDoc"')
  assertWiring('爆破 请求渲染绑定', rule, real, bad2)
  const bad3 = real.replace("textEncoding: 'utf8',", "textEncoding: 'latin1',")
  assertWiring('爆破 文本口径', rule, real, bad3)
})

test('接线⑥：漏洞详情 —— 图片字节取「装载时的原始报文」（编辑器文本没被改过时），且仍是先解码再构建', () => {
  const real = SRC('components/subcomponent/ScanResult/VulnDetailPanel.vue')
  const rule = (src: string): boolean =>
    /get RequestBody\(\) \{ return imageBodyBase64\('request'\) \}/.test(src)
    && /get ResponseBody\(\) \{ return imageBodyBase64\('response'\) \}/.test(src)
    && /if \(raw && editorTextUnedited\(side\)\) return packetBodyBase64\(raw\)/.test(src)
    && /packetRawLoaded\.value\.request = raw/.test(src) && /packetRawLoaded\.value\.response = raw/.test(src)
    && /return samePacketText\(cur, loaded\)/.test(src)
    && /buildRenderHtmlFromText\(responseRenderText\.value, 1, renderRow\)/.test(src)
  // 回退：改回「直接取 requestText / responseText」（装载后被 change 监听改写成编辑器文本的 UTF-8 字节 ⇒ 破图）
  const bad = real
    .replace("    get RequestBody() { return imageBodyBase64('request') },", '    RequestBody: packetBodyBase64(requestText.value),')
    .replace("    get ResponseBody() { return imageBodyBase64('response') },", '    ResponseBody: packetBodyBase64(responseText.value),')
  assertWiring('漏洞详情 图片字节来源', rule, real, bad)
  // 编辑器 change 监听（装载时也会把报文改写成「编辑器文本的 UTF-8 字节」）是分屏切换所依赖的：必须还在，且不能被改成「装载时不回写」
  const listenerRule = (src: string): boolean =>
    /cm\.on\('change', \(\) => \{\s*const content = cm\.getValue\(\)\s*if \(target === 'request'\) \{\s*requestText\.value = btoa\(unescape\(encodeURIComponent\(content\)\)\)/.test(src)
  const badListener = real.replace("cm.on('change', () => {\n    const content = cm.getValue()", "cm.on('change', () => {\n    if (packetLoading) return\n    const content = cm.getValue()")
  assertWiring('漏洞详情 change 监听保持原样', listenerRule, real, badListener)
})

test('接线⑦：构建器两个入口的图片分支都收口到 buildImageRenderHtml，提示文案不再硬编码中文', () => {
  const real = SRC('components/js/htmlProcessor.ts')
  const rule = (src: string): boolean => {
    const a = src.slice(src.indexOf('export function buildRenderHtmlFromText'), src.indexOf('function removeCSP'))
    const b = src.slice(src.indexOf('export function buildReplayRenderHtml'))
    return /if \(imageMimeTypeOf\(contentType\)\) \{[\s\S]{0,900}?return buildImageRenderHtml\(contentType, body, \{/.test(a)
      && /if \(imageMimeTypeOf\(contentType\)\) \{\s*(\/\/[^\n]*\s*)*return buildImageRenderHtml\(contentType, body, opts\)/.test(b)
      && !/return `无图片数据`|<pre>图片渲染失败<\/pre>/.test(src)   // 旧实现的硬编码中文提示不得回来（说明注释里引用旧文案不算）
  }
  // 回退：把 buildRenderHtmlFromText 的图片分支改回旧实现（直接拼行上的 ResponseBody、没有就显示中文硬编码文案）
  const start = real.indexOf('export function buildRenderHtmlFromText')
  const s0 = real.indexOf('    if (imageMimeTypeOf(contentType)) {', start)
  const e0 = real.indexOf('\n    }', s0) + '\n    }'.length
  assert.ok(start > 0 && s0 > start && e0 > s0, '自检样本构造失败：找不到 buildRenderHtmlFromText 的图片分支')
  const bad = real.slice(0, s0)
    + '    if (contentType.startsWith("image/")) { return `<img src="data:${contentType};base64,${currentRow.value?.ResponseBody}" style="max-width:100%;" />` }'
    + real.slice(e0)
  assertWiring('构建器 图片分支收口', rule, real, bad)
  // 回退②：buildReplayRenderHtml 的图片分支不再带 opts（调用方给的权威字节 / 文本口径 / 提示全部丢失）
  const s1 = real.indexOf('    if (imageMimeTypeOf(contentType)) {', real.indexOf('export function buildReplayRenderHtml'))
  const e1 = real.indexOf('\n    }', s1) + '\n    }'.length
  const bad2 = real.slice(0, s1) + '    if (imageMimeTypeOf(contentType)) { return buildImageRenderHtml(contentType, body) }' + real.slice(e1)
  assertWiring('构建器 图片分支收口', rule, real, bad2)
  // 回退③：提示文案改回硬编码中文（英文界面会冒出中文）
  const hintLine = "    return renderHintPage(body.trim() ? (opts.lossyHint || tt('common.renderImageLossy')) : tt('common.renderImageEmpty'))"
  assert.ok(real.includes(hintLine), '自检样本构造失败：找不到提示页那一行')
  assertWiring('构建器 提示不硬编码', rule, real, real.replace(hintLine, '    return `无图片数据`'))
})

test('接线⑧：Worker / 客户端 —— 原始字节与失真提示一路透传到图片分支', () => {
  const worker = SRC('workers/packetCodec.worker.ts')
  const workerRule = (src: string): boolean =>
    count(src, /bodyBase64: \(\) => \(reqBytes \? bodyBase64OfBytes\(reqBytes\) : ''\)/g) === 2
    && count(src, /bodyBase64: \(\) => \(resBytes \? bodyBase64OfBytes\(resBytes\) : ''\)/g) === 2
    && count(src, /const imageOpts: RenderImageOptions = \{ lossyHint: req\.imageLossyHint \}/g) === 2
    && /requestB64\?: string\r?\n\s*responseB64\?: string/.test(src)
  const workerBad = worker.replace(/        : buildReplayRenderHtml\(resText, reqText, !!req\.isHttps, req\.emptyBodyHint,\r?\n            \{ \.\.\.imageOpts, bodyBase64: \(\) => \(resBytes \? bodyBase64OfBytes\(resBytes\) : ''\) \}\)/,
    "        : buildReplayRenderHtml(resText, reqText, !!req.isHttps, req.emptyBodyHint)")
  assertWiring('Worker renderText 字节留给图片分支', workerRule, worker, workerBad)
  const workerBad2 = worker.replace("const imageOpts: RenderImageOptions = { lossyHint: req.imageLossyHint }\n      let html = ''", "const imageOpts: RenderImageOptions = {}\n      let html = ''")
  assertWiring('Worker 失真提示透传', workerRule, worker, workerBad2)

  const client = SRC('components/js/utils/packetCodecClient.ts')
  const clientRule = (src: string): boolean =>
    count(src, /imageLossyHint: opts\.imageLossyHint \|\| ''/g) === 2
    && count(src, /imageLossyHint: opts\.imageLossyHint,/g) === 2
    && /requestB64: reqIsB64 \? reqRaw : ''/.test(src) && /responseB64: resIsB64 \? resRaw : ''/.test(src)
    && /rawResponse: resIsB64 \? '' : resRaw/.test(src) && /rawRequest: reqIsB64 \? '' : reqRaw/.test(src)
    && count(src, /bodyBase64: \(\) => packetBodyBase64\([^)]*\)/g) === 4
    && /async function fallbackRenderText\(opts: RenderTextOptions\)/.test(src)
  const clientBad = client.replace("      imageLossyHint: opts.imageLossyHint || '',\n    },\n    [],\n    () => fallbackRenderText(opts),", "    },\n    [],\n    () => fallbackRenderText(opts),")
  assertWiring('客户端 renderText 透传', clientRule, client, clientBad)
  const clientBad2 = client.replace("    requestB64: reqIsB64 ? reqRaw : '',\n    responseB64: resIsB64 ? resRaw : '',\n", '')
  assertWiring('客户端 自动路由带原始报文', clientRule, client, clientBad2)
})

test('接线⑨：语言包 —— cn/en 都有两条提示键，英文不含中文，文案不含 vue-i18n 特殊字符', () => {
  const readPack = (name: string) => JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/' + name, import.meta.url)), 'utf8'))
  const cn = readPack('cn.json')
  const en = readPack('en.json')
  const keys = ['renderImageLossy', 'renderImageEmpty']
  const rule = (pack: any): boolean => {
    const c = pack?.common
    if (!c) return false
    for (const k of keys) {
      const v = c[k]
      if (typeof v !== 'string' || !v.trim()) return false
      // @ | { } 在 vue-i18n 值里有特殊含义（必须转义）—— 本护栏要求文案里干脆不出现
      if (/[@|{}]/.test(v)) return false
    }
    return true
  }
  const enRule = (pack: any): boolean => rule(pack) && keys.every((k) => !hasCJK(pack.common[k]))
  assert.equal(rule({ common: { renderImageLossy: 'x' } }), false, '护栏自检失败：缺键应判红')
  assert.equal(rule({ common: { renderImageLossy: 'a {b}', renderImageEmpty: 'x' } }), false, '护栏自检失败：含未转义特殊字符应判红')
  assert.equal(enRule({ common: { renderImageLossy: '图片', renderImageEmpty: 'x' } }), false, '护栏自检失败：英文包含中文应判红')
  assert.equal(rule(cn), true, 'cn.json 缺键或文案含 vue-i18n 特殊字符')
  assert.equal(enRule(en), true, 'en.json 缺键 / 含中文 / 含 vue-i18n 特殊字符')
  // 两个键在源码里的引用方式：主线程组件用 t()/tt()，Worker 链路由调用方传入
  for (const f of [
    'components/subcomponent/NewWebTask/HTTP_ScanUrl.vue',
    'components/subcomponent/NewWebTask/InterceptTab.vue',
    'components/subcomponent/Replay/ReplayHTTP.vue',
    'components/subcomponent/VulnList/VulnTestConfig.vue',
    'components/subcomponent/BruteForce/BrutePacketView.vue',
  ]) {
    assert.ok(/common\.renderImageLossy/.test(SRC(f)), `${f} 必须把失真提示传给图片分支`)
  }
  assert.equal(enOf('common.renderImageEmpty').includes('image'), true, '英文空正文提示应提到 image')
})

test('结构护栏：src 下所有调用渲染构建器的文件都在「已接图片分支」名单里（新增渲染入口不得漏接）', () => {
  const ROOT = fileURLToPath(new URL('../src/', import.meta.url))
  const CALL = /(?<![\w.])(buildRenderHtmlFromText|buildReplayRenderHtml|buildImageRenderHtml|buildRenderHtml|buildRenderFromText)\s*\(/
  const DEFINE = /export function (buildRenderHtmlFromText|buildReplayRenderHtml|buildImageRenderHtml|buildRenderHtml|buildRenderFromText)\s*\(/
  const files: string[] = []
  const walk = (dir: string): void => {
    for (const name of readdirSync(dir)) {
      const p = dir + '/' + name
      if (statSync(p).isDirectory()) { if (name !== 'node_modules') walk(p); continue }
      if (/\.(ts|vue|js)$/.test(name)) files.push(p)
    }
  }
  walk(ROOT.replace(/\\/g, '/').replace(/\/$/, ''))
  // 「调用」= 出现 `xxx(` 且不是函数定义行；注释里的历史说明不算（行首 // 或 * 的行跳过）
  const callers = files.filter((f) => readFileSync(f, 'utf8').split('\n').some((line) =>
    !/^\s*(\/\/|\*|\/\*)/.test(line) && CALL.test(line) && !DEFINE.test(line)))
    .map((f) => f.slice(ROOT.length).replace(/\\/g, '/'))
  // 名单 = 六个入口 + Worker / 客户端（转发）+ 构建器自身（两个构建入口内部调用 buildImageRenderHtml）
  const KNOWN = new Set([
    'components/js/htmlProcessor.ts',
    'workers/packetCodec.worker.ts',
    'components/js/utils/packetCodecClient.ts',
    'components/subcomponent/NewWebTask/HTTP_ScanUrl.vue',
    'components/subcomponent/NewWebTask/InterceptTab.vue',
    'components/subcomponent/Replay/ReplayHTTP.vue',
    'components/subcomponent/ScanResult/VulnDetailPanel.vue',
    'components/subcomponent/VulnList/VulnTestConfig.vue',
    'components/subcomponent/BruteForce/BrutePacketView.vue',
  ])
  const outside = callers.filter((f) => !KNOWN.has(f))
  assert.deepEqual(outside, [], `出现新的渲染入口（未接图片分支）：${outside.join(', ')}。接入方式见 htmlProcessor 的「图片正文渲染」一节`)
  // 负向自检：名单判据必须能抓出「名单外的新入口」（同一条 filter，喂一个假调用方）
  assert.deepEqual(['components/NewEntry.vue'].filter((f) => !KNOWN.has(f)), ['components/NewEntry.vue'],
    '护栏自检失败：名单外的文件应被抓出')
  // 正向自检：名单里的每个文件现在确实都在调用（否则名单过期）；构建器定义在 htmlProcessor.ts
  assert.deepEqual([...KNOWN].filter((f) => !callers.includes(f)), [], '名单里有文件已不再调用渲染构建器（请同步更新本护栏）')
  assert.equal(count(SRC('components/js/htmlProcessor.ts'), /export function (buildRenderHtmlFromText|buildReplayRenderHtml|buildImageRenderHtml)\(/g), 3,
    'htmlProcessor.ts 应定义这三个构建入口（改名时同步本护栏）')
  // 扫描本身要能扫到东西（目录结构变了不能静默为空）
  assert.ok(files.length > 100, `只扫到 ${files.length} 个源码文件，扫描逻辑可能失效`)
  assert.ok(callers.length >= KNOWN.size, `调用方数量异常：${callers.length}`)
})
