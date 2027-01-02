/**
 * 报文编辑框「字节为真」视图补丁单测（2026-12-27）
 *
 * 用户口径：报文在内存里是字节数据，高亮框文本只是按当前编码解出来的副本；
 *   切换编码副本跟着变，但无论中间选了多少个错的编码，最后选回正确编码数据必须能还原 ——
 *   编码转换永远不能破坏字节本身。
 *
 * 本文件锁住 `utils/packetByteView.ts` 的几条护栏：
 *   ① 未改动的行原样保留字节切片（含各自的 0D0A / 0A / 无换行，不被归一化）；
 *   ② 有损视图（把 GBK 字节按 UTF-8 看成一串 U+FFFD）里只改 ASCII 行，GBK 字节一个不变；
 *   ③ 增删行时改动区用包自身的换行习惯，末行换行的有/无保持原样；
 *   ④ 行结构对不上（UTF-16）/ 空字节 ⇒ 整篇重编码；
 *   ⑤ 光标 → 字节偏移、字节偏移 → latin1 字符索引 两个定位函数在 CRLF 包上互相还原。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/packetByteView.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  splitByteLines, splitViewLines, planViewPatch,
  latin1Bytes, latin1Text, byteOffsetToLatin1Index, cursorToByteOffset,
  fixReuseConnectionClose, fixReuseContentLength, fixReusePacketBytes,
} from '../src/components/js/utils/packetByteView.ts'

const enc = new TextEncoder()

/** GBK 的「中文」= D6 D0 CE C4；按 UTF-8 解码会得到替换符（有损视图） */
const GBK_ZHONGWEN = [0xd6, 0xd0, 0xce, 0xc4]

function u8(...arr: number[]): Uint8Array { return new Uint8Array(arr) }

/** 组件里的编码器口径：一次接收改动行数组，逐行返回字节 */
const latin1Lines = (lines: string[]): Uint8Array[] => lines.map(latin1Bytes)
const utf8Lines = (lines: string[]): Uint8Array[] => lines.map((l) => enc.encode(l))

/** 把编排计划 + 编码器跑成结果（模拟组件里的用法） */
function run(bytes: Uint8Array, viewText: string, editText: string, encoder: (lines: string[]) => (Uint8Array | null)[]) {
  const plan = planViewPatch(bytes, viewText, editText)
  const encoded = plan.changedIdx.map((i) => encoder([plan.lines[i]])[0])
  return { plan, ...plan.build(encoded) }
}

// ───────────────────────────────────────────────────────────────
// ① 未改动行字节原样保留
// ───────────────────────────────────────────────────────────────
test('二进制体里 CRLF / LF / 无换行混排：只改一行，其余行的换行字节逐个保留', () => {
  const bytes = u8(
    0x41, 0x0d, 0x0a,        // "A\r\n"
    0x42, 0x0a,              // "B\n"
    0x00, 0x01, 0xff, 0x0d, 0x0a, // 二进制行 + CRLF
    0x43, 0x0a,              // "C\n"
    0x44,                    // "D"（末行无换行）
  )
  const view = latin1Text(bytes)
  // CodeMirror 口径：CRLF 归一成 LF
  const edit = 'A\nB\n\x00\x01\xff\nC\nD'
  const r = run(bytes, view, edit.replace('B', 'BB'), latin1Lines)
  assert.deepEqual(Array.from(r.bytes), [
    0x41, 0x0d, 0x0a,
    0x42, 0x42, 0x0a,        // 改动行：重新编码，换行仍是它自己的 LF
    0x00, 0x01, 0xff, 0x0d, 0x0a,
    0x43, 0x0a,
    0x44,
  ])
  // 新视图文本恢复原文换行
  assert.equal(r.viewText, 'A\r\nBB\n\x00\x01\xff\r\nC\nD')
  assert.equal(r.plan.whole, false)
})

test('没有改动 ⇒ 返回原字节对象，不拷贝', () => {
  const bytes = u8(1, 2, 3, 13, 10, 4)
  const plan = planViewPatch(bytes, latin1Text(bytes), latin1Text(bytes))
  assert.equal(plan.unchanged, true)
  assert.equal(plan.build([]).bytes, bytes)
})

// ───────────────────────────────────────────────────────────────
// ② 有损视图下改 ASCII 行，非 ASCII 字节不动（核心诉求）
// ───────────────────────────────────────────────────────────────
test('GBK 字节按 UTF-8 看（全是替换符）：只改 ASCII 行后 GBK 字节原封不动', () => {
  const bytes = u8(...enc.encode('POST / HTTP/1.1\r\nHost: a\r\n\r\n'), ...GBK_ZHONGWEN, ...enc.encode('\r\n'))
  // 用 UTF-8 解码 GBK ⇒ 4 个 U+FFFD（有损）；这正是"选了一个错的编码"时的视图
  const view = new TextDecoder('utf-8').decode(bytes)
  assert.equal(view.includes('\uFFFD'), true)
  // 把 LF 归一的编辑器文本里的 Host 改掉，替换符那一行原样不动
  const edit = view.replace('Host: a', 'Host: b').replace(/\r\n/g, '\n')
  const r = run(bytes, view, edit, utf8Lines)
  assert.deepEqual(Array.from(r.bytes), [
    ...enc.encode('POST / HTTP/1.1\r\nHost: b\r\n\r\n'),
    ...GBK_ZHONGWEN,
    ...enc.encode('\r\n'),
  ])
})

test('改动行里有替换符 ⇒ 只有那一行被重编码，别处的非 ASCII 字节保留', () => {
  const bytes = u8(0xd6, 0xd0, 13, 10, 0xce, 0xc4, 13, 10, 0x41)
  const view = new TextDecoder('utf-8').decode(bytes)     // "\uFFFD\uFFFD\r\n\uFFFD\uFFFD\r\nA"
  const edit = view.replace(/\r\n/g, '\n').replace(/A$/, 'AB')
  const r = run(bytes, view, edit, utf8Lines)
  // 前两行（GBK 字节）原样，只有末行 41 → 41 42
  assert.deepEqual(Array.from(r.bytes), [0xd6, 0xd0, 13, 10, 0xce, 0xc4, 13, 10, 0x41, 0x42])
})

// ───────────────────────────────────────────────────────────────
// ③ 增删行
// ───────────────────────────────────────────────────────────────
test('插入一行：新行用包自身的 CRLF，前后未改动行字节不变', () => {
  const bytes = enc.encode('GET / HTTP/1.1\r\nHost: a\r\n\r\n')
  const view = latin1Text(bytes)
  const edit = 'GET / HTTP/1.1\nX-Test: 1\nHost: a\n\n'
  const r = run(bytes, view, edit, latin1Lines)
  assert.equal(latin1Text(r.bytes), 'GET / HTTP/1.1\r\nX-Test: 1\r\nHost: a\r\n\r\n')
})

test('删除一行并把内容追加到末尾（原末行无换行）', () => {
  const bytes = u8(...enc.encode('A\r\nB\r\nC'))
  const r = run(bytes, latin1Text(bytes), 'A\nC\nD', latin1Lines)
  assert.deepEqual(Array.from(r.bytes), [...enc.encode('A\r\nC\r\nD')])
})

test('原报文以换行结尾：末尾空行落在未改动后缀里，换行保留', () => {
  const bytes = u8(...enc.encode('A\r\nB\r\n'))
  const r = run(bytes, latin1Text(bytes), 'A\nB\n', latin1Lines)
  // 整体未变（只是编辑器口径的 LF 归一）⇒ 字节与原报文一致
  assert.equal(latin1Text(r.bytes), 'A\r\nB\r\n')
})

test('用户在报文末尾多敲一个回车（编辑行数 > 原视图行数）：不崩溃', () => {
  // 回归 2026-12-28：planViewPatch 前缀循环只判 p < n 未判 p < m，vl[p] 越界成 undefined → TypeError
  const bytes = u8(...enc.encode('GET / HTTP/1.1\r\nHost: a\r\n'))
  const view = latin1Text(bytes)
  const plan = planViewPatch(bytes, view, 'GET / HTTP/1.1\nHost: a\n\n')
  // 只要不抛异常即可（语义由后两条测试锁）
  assert.equal(plan.whole, false)
})

test('在无末尾换行的报文末尾新增一行：不得把新行粘到上一行末尾', () => {
  // 回归：原末行 vl[keep].sep = ''，编辑后它已不是末行，必须补包自身的换行习惯
  const bytes = u8(...enc.encode('A\r\nB'))
  const r = run(bytes, latin1Text(bytes), 'A\nB\nC', latin1Lines)
  assert.equal(latin1Text(r.bytes), 'A\r\nB\r\nC')
})

test('编码结果为 null 的行退回 latin1（至少不丢 ASCII）', () => {
  const bytes = u8(...enc.encode('A\r\n'))
  const plan = planViewPatch(bytes, latin1Text(bytes), 'AB\r\n'.replace('\r\n', '\n'))
  const r = plan.build([null])
  assert.equal(latin1Text(r.bytes), 'AB\r\n')
})

// ───────────────────────────────────────────────────────────────
// ④ 整篇重编码
// ───────────────────────────────────────────────────────────────
test('原始字节为空 ⇒ 整篇编码，行间用 LF', () => {
  const r = run(new Uint8Array(0), '', 'a\nb', latin1Lines)
  assert.equal(r.plan.whole, true)
  assert.equal(latin1Text(r.bytes), 'a\nb')
})

test('字节行数与视图行数对不上（UTF-16 类编码）⇒ 整篇重编码', () => {
  // 字节里有 0x0A，但视图文本里没有换行（模拟 0x0A 落在多字节字符内部）
  const bytes = u8(0x41, 0x0a, 0x00, 0x42)
  const r = run(bytes, 'AB', 'AC', latin1Lines)
  assert.equal(r.plan.whole, true)
  assert.equal(latin1Text(r.bytes), 'AC')
})

// ───────────────────────────────────────────────────────────────
// ⑤ 定位函数
// ───────────────────────────────────────────────────────────────
test('光标 → 字节偏移 → latin1 字符索引：CRLF 包上互相还原', () => {
  const bytes = u8(...enc.encode('POST / HTTP/1.1\r\nHost: a.com\r\n\r\nbody'))
  // 光标在第 3 行（"body"）第 2 个字符（"bo␢dy"）
  const off = cursorToByteOffset(bytes, 3, 2, 'body', latin1Bytes)
  assert.equal(off, bytes.length - 2)
  assert.equal(byteOffsetToLatin1Index(bytes, off), 'POST / HTTP/1.1\nHost: a.com\n\nbo'.length)
})

test('光标行号越界 ⇒ -1', () => {
  assert.equal(cursorToByteOffset(u8(65, 10), 5, 0, '', latin1Bytes), -1)
})

test('splitByteLines / splitViewLines 行数始终一致', () => {
  const bytes = u8(65, 13, 10, 66, 13, 67, 10, 68)
  assert.equal(splitByteLines(bytes).length, 4)
  assert.equal(splitViewLines(latin1Text(bytes)).length, 4)
  assert.deepEqual(splitViewLines(''), [{ text: '', sep: '' }])
  assert.equal(splitByteLines(new Uint8Array(0)).length, 1)
})

// ───────────────────────────────────────────────────────────────
// ⑥ 复用连接发送前自动修正（2026-12-28，默认开）
// ───────────────────────────────────────────────────────────────
test('复用连接修正 Connection: close → keep-alive：只改请求头块，body（夹带走私请求）原样保留', () => {
  const body = '0\r\n\r\nGET /api/base/zzsmug123456 HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\nConnection: close\r\n\r\n'
  const req = 'POST / HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\nContent-Length: 88\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\n' + body
  const bytes = u8(...enc.encode(req))
  const out = fixReuseConnectionClose(bytes)
  assert.equal(out.changed, true)
  const text = latin1Text(out.bytes)
  assert.ok(text.includes('Connection: keep-alive\r\n\r\n0\r\n\r\n'), '请求头块的 close 改成 keep-alive')
  // 2027-01-01 修复：夹带请求的 Connection: close 是走私验证信号（后端处理完走私请求即关连接），
  // 改掉就验不出来 —— body 必须逐字节不变
  assert.ok(text.endsWith(body), 'body（含夹带 GET 的 Connection: close）必须逐字节保留')
  assert.equal(out.bytes.length, bytes.length + 'keep-alive'.length - 'close'.length, '只改头块那一处')
  // 用户实测包（CL 67）：请求头本就是 keep-alive，夹带 GET 带 close ⇒ 完全不动（脚本同字节）
  const user = u8(...enc.encode('POST / HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\nContent-Length: 67\r\nTransfer-Encoding: chunked\r\nConnection: keep-alive\r\n\r\n0\r\n\r\nGET / HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\nConnection: close\r\n\r\n'))
  const untouched = fixReuseConnectionClose(user)
  assert.equal(untouched.changed, false)
  assert.equal(untouched.bytes, user)
})

test('Connection: keep-alive / 大小写混合 / 无 Connection 时不动', () => {
  const ka = u8(...enc.encode('GET / HTTP/1.1\r\nHost: a\r\nConnection: keep-alive\r\n\r\n'))
  assert.equal(fixReuseConnectionClose(ka).changed, false)
  const mixed = u8(...enc.encode('GET / HTTP/1.1\r\nHost: a\r\nConnection: Close\r\n\r\n'))
  assert.ok(latin1Text(fixReuseConnectionClose(mixed).bytes).includes('Connection: keep-alive'))
  const none = u8(...enc.encode('GET / HTTP/1.1\r\nHost: a\r\n\r\n'))
  assert.equal(fixReuseConnectionClose(none).changed, false)
})

test('Content-Length 按 header 后实际 body 长度重算（body 改了忘改 CL 时修正）', () => {
  const bad = u8(...enc.encode('POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 99\r\nX: y\r\n\r\nHELLO'))
  const out = fixReuseContentLength(bad)
  assert.equal(out.changed, true)
  assert.equal(latin1Text(out.bytes), 'POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 5\r\nX: y\r\n\r\nHELLO')
  // CL 已正确 ⇒ 不改
  const good = u8(...enc.encode('POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 5\r\n\r\nHELLO'))
  assert.equal(fixReuseContentLength(good).changed, false)
})

test('复用连接合并修正：两个开关都开时先修头块 close 再按 body 重算 CL；无 CL 头则只修 close', () => {
  // 走私包：请求头写 close，body 长度 88 与 CL 一致，夹带请求也带 Connection: close
  const body = '0\r\n\r\nGET /api/base/zzsmug123456 HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\nConnection: close\r\n\r\n'
  const req = 'POST / HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\nContent-Length: 88\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\n' + body
  const out = fixReusePacketBytes(u8(...enc.encode(req)), { connClose: true, contentLength: true })
  const text = latin1Text(out)
  // 只有头块变了（+5 字节），body 没动 ⇒ CL 仍是 88（此前连 body 的 close 也改，88→93，夹带请求被改写）
  assert.ok(text.includes('Content-Length: 88\r\n'), 'body 未变，CL 不变')
  assert.ok(text.endsWith(body) && text.includes('Connection: keep-alive\r\n\r\n0\r\n\r\n'))
  // 两个开关都关 ⇒ 原字节不动
  const same = fixReusePacketBytes(u8(...enc.encode(req)), { connClose: false, contentLength: false })
  assert.equal(latin1Text(same), req)
  // 无 CL 头（GET）⇒ 只修 close
  const get = u8(...enc.encode('GET / HTTP/1.1\r\nHost: a\r\nConnection: close\r\n\r\n'))
  const out2 = fixReusePacketBytes(get, { connClose: true, contentLength: true })
  assert.equal(latin1Text(out2), 'GET / HTTP/1.1\r\nHost: a\r\nConnection: keep-alive\r\n\r\n')
})
