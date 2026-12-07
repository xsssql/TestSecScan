/**
 * 爆破列表「差异压缩 + 列式存储」单测（2026-10-05）
 *
 * 覆盖：行差异（公共前后缀 / 多点差异 / 锚点递归 / 整段替换）、补丁编码解码往返、
 *       补丁应用（含与基线完全一致的空补丁）、相似度决策（补丁 vs 整包）、截断与哈希去重、
 *       列式存储（数值列 + 文本池 + 驻留 + 命中下标池）、容量上限兜底、点击时还原。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteStore.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  toLines, fromLines, diffLines, encodePatch, decodePatch, applyPatch, applyPatchText,
  encodePacket, truncatePacket, quickHash, PATCH_SEP, PATCH_MIN_KEEP_RATIO,
} from '../src/components/js/utils/bruteForce/bruteDiff.ts'
import {
  BruteResultStore, ROW_FLAG_REDIRECT, ROW_FLAG_TRUNCATED, type CompactRow,
} from '../src/components/js/utils/bruteForce/bruteStore.ts'

// ───────────────────────── 行与差异 ─────────────────────────

test('toLines/fromLines：CRLF 逐字节还原', () => {
  const text = 'HTTP/1.1 200 OK\r\nServer: nginx\r\n\r\nhello'
  assert.equal(fromLines(toLines(text)), text)
  assert.deepEqual(toLines('a\nb'), ['a', 'b'])
  assert.deepEqual(toLines(''), [''])
})

test('diffLines：完全相同 → 无操作', () => {
  const a = ['a', 'b', 'c']
  assert.deepEqual(diffLines(a, ['a', 'b', 'c']), [])
})

test('diffLines：单点差异 → 前后缀保留 + 中间替换', () => {
  const base = ['HTTP/1.1 200 OK', 'Server: nginx', 'Content-Length: 3', '', 'abc']
  const next = ['HTTP/1.1 200 OK', 'Server: nginx', 'Content-Length: 3', '', 'abd']
  assert.deepEqual(diffLines(base, next), [{ kind: 'k', count: 4 }, { kind: 'd', count: 1 }, { kind: 'a', count: 1 }])
})

test('diffLines：插入行（无删除）', () => {
  const base = ['a', 'b', 'c']
  const next = ['a', 'x', 'b', 'c']
  const ops = diffLines(base, next)
  const kept = ops.filter((o) => o.kind === 'k').reduce((s, o) => s + o.count, 0)
  assert.equal(kept, 3)
  assert.equal(ops.filter((o) => o.kind === 'a').reduce((s, o) => s + o.count, 0), 1)
  assert.equal(ops.filter((o) => o.kind === 'd').reduce((s, o) => s + o.count, 0), 0)
})

test('diffLines：多点差异仍能锚定（不是整段替换）', () => {
  const base = ['head', 'A', 'mid1', 'B', 'mid2', 'C', 'tail']
  const next = ['head', 'A1', 'mid1', 'B1', 'mid2', 'C1', 'tail']
  const ops = diffLines(base, next)
  const kept = ops.filter((o) => o.kind === 'k').reduce((s, o) => s + o.count, 0)
  assert.ok(kept >= 4, `公共行只识别出 ${kept} 行，锚点失效`)
})

test('diffLines：完全不同的两段 → 先删后加，应用后等于新文本', () => {
  const base = ['1', '2', '3']
  const next = ['x', 'y']
  const ops = diffLines(base, next)
  assert.deepEqual(applyPatch(base, encodePatch(ops, next)), next)
})

// ───────────────────────── 补丁编码 / 解码 / 应用 ─────────────────────────

test('encodePatch/decodePatch：往返一致', () => {
  const ops = [{ kind: 'k' as const, count: 4 }, { kind: 'a' as const, count: 2 }, { kind: 'd' as const, count: 1 }, { kind: 'k' as const, count: 3 }]
  const next = ['l0', 'l1', 'l2', 'l3', 'NEW1', 'NEW2', 'l5', 'l6', 'l7']
  const patch = encodePatch(ops, next)
  assert.ok(patch.includes(PATCH_SEP))
  const dec = decodePatch(patch)
  assert.deepEqual(dec.ops, ops)
  assert.deepEqual(dec.added, ['NEW1', 'NEW2'])
})

test('补丁：空补丁 = 与基线完全一致', () => {
  assert.equal(encodePatch([], []), '')
  assert.deepEqual(applyPatch(['a', 'b'], ''), ['a', 'b'])
  assert.equal(applyPatchText('<html>base</html>', ''), '<html>base</html>')
})

test('补丁应用：删除/新增/保留混合，逐字节还原（含 CRLF 与空行）', () => {
  const base = 'HTTP/1.1 200 OK\r\nServer: nginx\r\nDate: Mon\r\n\r\nline1\nline2\nline3'
  const next = 'HTTP/1.1 200 OK\r\nServer: apache\r\n\r\nline1\nLINE2\nline3\nline4'
  const ops = diffLines(toLines(base), toLines(next))
  const patch = encodePatch(ops, toLines(next))
  assert.equal(applyPatchText(base, patch), next)
})

test('diff 的补丁大小：多行正文只变一行时远小于整包', () => {
  // 真实 HTTP 响应通常是"几十行头部 + 上千行正文"，行级差异压缩非常有效
  const CRLF = String.fromCharCode(13, 10)
  const lines = Array.from({ length: 2000 }, (_, i) => `<div class="row">item-${i}-user1</div>`)
  const base = ['HTTP/1.1 200 OK', 'Server: nginx', 'Content-Length: 99999', '', ...lines].join(CRLF)
  const next = base.replace('item-1000-user1', 'item-1000-user2')
  const res = encodePacket(base, next)
  assert.equal(res.full, false, '相似响应应走补丁')
  assert.ok(res.patch.length < base.length / 20, `补丁 ${res.patch.length} 字节，压缩不达预期（整包 ${base.length}）`)
  assert.equal(applyPatchText(base, res.patch), next)
})

test('encodePacket：补丁不小于整包时退回整包（单行超长文本）', () => {
  const CRLF = String.fromCharCode(13, 10)
  // 两个短行（保证保留率 ≥ 阈值，不会被"差异过大"拦下）+ 一条 3000 字符的长行；
  // 补丁要把整条长行原样带上，反而比整包更大 → 必须回退成整包
  const base = ['A', 'B', 'C'.repeat(3000)].join(CRLF)
  const next = base.replace('C'.repeat(3000), 'D'.repeat(3000))
  const res = encodePacket(base, next)
  assert.equal(res.full, true)
  assert.equal(res.fullText, next)
})

test('encodePacket：无基线 → 整包；差异过大 → 整包；相似 → 补丁且可还原', () => {
  const first = encodePacket('', 'HTTP/1.1 200 OK\r\n\r\nhi')
  assert.equal(first.full, true)
  assert.equal(first.fullText, 'HTTP/1.1 200 OK\r\n\r\nhi')

  const base = 'HTTP/1.1 200 OK\r\n\r\n' + 'x'.repeat(500)
  const far = 'HTTP/1.1 404 Not Found\r\n\r\n' + Array.from({ length: 200 }, (_, i) => `row-${i}`).join('\n')
  const r2 = encodePacket(base, far)
  assert.equal(r2.full, true, '差异过大应整包')
  assert.ok(r2.keepRatio < PATCH_MIN_KEEP_RATIO)

  const near = base.replace('x'.repeat(10), 'y'.repeat(10))
  const r3 = encodePacket(base, near)
  assert.equal(r3.full, false)
  assert.equal(applyPatchText(base, r3.patch), near)
})

test('truncatePacket：超长截断；quickHash：同内容同哈希', () => {
  const long = 'a'.repeat(100)
  assert.equal(truncatePacket(long, 10), 'a'.repeat(10))
  assert.equal(truncatePacket(long, 1000), long)
  assert.equal(quickHash('abc'), quickHash('abc'))
  assert.notEqual(quickHash('abc'), quickHash('abd'))
})

// ───────────────────────── 列式存储 ─────────────────────────

const row = (over: Partial<CompactRow> = {}): CompactRow => ({
  index: 1, vals: [0], status: 200, length: 10, timeMs: 5, retries: 0, flags: 0,
  baseId: -1, packet: 'HTTP/1.1 200 OK\r\n\r\nhi', err: '', hits: [], ...over,
})

test('store：写入与逐列读取', () => {
  const st = new BruteResultStore({ varCount: 2, maxRows: 100 })
  assert.equal(st.push(row({ index: 1, vals: [3, 7], status: 200, length: 12, timeMs: 8, retries: 1, flags: ROW_FLAG_REDIRECT })), true)
  assert.equal(st.push(row({ index: 2, vals: [4, 8], status: 500, length: 99, timeMs: 3, err: 'timeout' })), true)
  assert.equal(st.length, 2)
  assert.equal(st.statusOf(0), 200)
  assert.equal(st.statusOf(1), 500)
  assert.equal(st.lengthOf(1), 99)
  assert.equal(st.timeOf(0), 8)
  assert.equal(st.retriesOf(0), 1)
  assert.equal(st.flagsOf(0), ROW_FLAG_REDIRECT)
  assert.deepEqual(st.valsOf(1), [4, 8])
  assert.equal(st.errorOf(1), 'timeout')
  assert.equal(st.errorOf(0), '')
})

test('store：基线与补丁 —— 点击时还原完整报文', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const base = 'HTTP/1.1 200 OK\r\n\r\n' + Array.from({ length: 50 }, (_, i) => `row-${i}`).join('\n')
  const b0 = st.registerBase(base)
  assert.equal(b0, 0)
  const next = base.replace('row-10', 'row-XX')
  const enc = encodePacket(base, next)
  st.push(row({ baseId: enc.full ? -1 : 0, packet: enc.full ? enc.fullText : enc.patch }))
  st.push(row({ baseId: 0, packet: '' }))               // 与基线完全一致
  assert.equal(st.renderResponse(0), next)
  assert.equal(st.renderResponse(1), base)
})

test('store：整包行（baseId=-1）原样渲染', () => {
  const st = new BruteResultStore({ varCount: 1 })
  st.push(row({ baseId: -1, packet: 'FULL' }))
  assert.equal(st.renderResponse(0), 'FULL')
  assert.equal(st.baseIdOf(0), -1)
})

test('store：命中关键字下标池 + hasHit', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 10 })
  st.push(row({ hits: [1, 5] }))
  st.push(row({ hits: [] }))
  assert.equal(st.hasHit(0), true)
  assert.equal(st.hasHit(1), false)
  assert.deepEqual(st.hitsOf(0), [1, 5])
  assert.deepEqual(st.hitsOf(1), [])
})

test('store：文本驻留 —— 相同的空补丁只占一份池空间', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 10 })
  const before = st.estimateBytes()
  for (let i = 0; i < 5; i++) st.push(row({ baseId: 0, packet: '' }))
  const after = st.estimateBytes()
  assert.ok(after - before < 5000, `空补丁驻留失效，增长 ${after - before} 字节`)
})

test('store：行数上限兜底（超出记 droppedRows，不抛错）', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 3 })
  for (let i = 0; i < 5; i++) st.push(row({ index: i + 1 }))
  assert.equal(st.length, 3)
  assert.equal(st.droppedRows, 2)
})

test('store：文本池上限兜底（池满后整包行被丢弃，已在库行仍可读）', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 100, maxPoolChars: 1 << 20 })
  // 直接把池撑满：每行 40KB，超过 1M 字符后 poolFull
  const big = 'z'.repeat(40000)
  for (let i = 0; i < 40; i++) st.push(row({ index: i + 1, baseId: -1, packet: big + i }))
  assert.ok(st.poolFull, '池未标记满')
  assert.ok(st.droppedRows > 0, '池满后应计入丢弃')
  assert.ok(st.length > 0 && st.renderResponse(0).startsWith('zzz'))
})

test('store：基线预算用尽 → registerBase 返回 -1（调用方改整包）', () => {
  // 注意：registerBase 会先按 PACKET_KEEP_MAX(64KB) 截断，所以这里把预算设在两倍截断长度以下
  const st = new BruteResultStore({ varCount: 1, maxBaseChars: 120000 })
  assert.equal(st.registerBase('a'.repeat(70000)), 0)
  assert.equal(st.registerBase('b'.repeat(70000)), -1)
})

test('store：容量按需增长（不清空已写数据）', () => {
  const st = new BruteResultStore({ varCount: 3, maxRows: 5000 })
  const n = 3000
  for (let i = 0; i < n; i++) st.push(row({ index: i + 1, vals: [i, i + 1, i + 2], status: 200 + (i % 3) }))
  assert.equal(st.length, n)
  assert.deepEqual(st.valsOf(n - 1), [n - 1, n, n + 1])
  assert.equal(st.statusOf(n - 1), 200 + ((n - 1) % 3))
})

test('store：clear 复位（行数/池/基线/丢弃计数）', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 5 })
  st.registerBase('base')
  st.push(row({ baseId: 0, packet: '' }))
  st.clear()
  assert.equal(st.length, 0)
  assert.equal(st.droppedRows, 0)
  assert.equal(st.bases.length, 0)
  assert.equal(st.renderResponse(0), '')
})

test('store：百万行规模的内存与读取（冒烟，1e6 行 ≤ 120MB 估算）', () => {
  const st = new BruteResultStore({ varCount: 2, maxRows: 1_200_000 })
  const base = 'HTTP/1.1 200 OK\r\n\r\n' + 'x'.repeat(200)
  st.registerBase(base)
  for (let i = 0; i < 1_000_000; i++) {
    st.push(row({ index: i + 1, vals: [i % 100, i % 997], baseId: 0, packet: '' }))
  }
  assert.equal(st.length, 1_000_000)
  assert.ok(st.estimateBytes() < 120 * 1024 * 1024, `估算 ${(st.estimateBytes() / 1048576).toFixed(1)}MB 偏大`)
  assert.equal(st.renderResponse(999_999), base)
})

// ───────────────────────── 本地编码器（PacketEncoder） ─────────────────────────

test('PacketEncoder：首条作基线，相似走补丁，同形状哈希去重，预算用尽自带整包', async () => {
  const { PacketEncoder } = await import('../src/components/js/utils/bruteForce/bruteStore.ts')
  const st = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const enc = new PacketEncoder(st)

  const lines = Array.from({ length: 200 }, (_, i) => `<div>row-${i}</div>`)
  const base = ['HTTP/1.1 200 OK', 'Server: nginx', '', ...lines].join('\n')

  const r0 = enc.encode(base)
  assert.deepEqual(r0, { baseId: 0, packet: '' })
  st.push(row({ baseId: r0.baseId, packet: r0.packet }))
  assert.equal(st.renderResponse(0), base)

  const near = base.replace('row-100', 'row-XXX')
  const r1 = enc.encode(near)
  assert.equal(r1.baseId, 0)
  assert.ok(r1.packet.length > 0 && r1.packet.length < 200, `补丁长度异常 ${r1.packet.length}`)
  st.push(row({ baseId: r1.baseId, packet: r1.packet }))
  assert.equal(st.renderResponse(1), near)

  // 与第一条完全一致 → 空补丁
  const r2 = enc.encode(base)
  assert.deepEqual(r2, { baseId: 0, packet: '' })

  // 差异极大的另一种形状 → 登记为新基线（整包）
  const far = 'HTTP/1.1 404 Not Found\n\n' + Array.from({ length: 300 }, (_, i) => `x-${i}`).join('\n')
  const r3 = enc.encode(far)
  assert.notEqual(r3.baseId, 0)
  assert.equal(r3.packet, '')
  st.push(row({ baseId: r3.baseId, packet: r3.packet }))
  assert.equal(st.renderResponse(2), far)

  // 再次同形状 → 哈希命中，引用既有基线而不是再登记
  const r4 = enc.encode(far)
  assert.deepEqual(r4, { baseId: r3.baseId, packet: '' })
})

test('PacketEncoder：reset 后重新计数基线', async () => {
  const { PacketEncoder } = await import('../src/components/js/utils/bruteForce/bruteStore.ts')
  const st = new BruteResultStore({ varCount: 1, maxRows: 10 })
  const enc = new PacketEncoder(st)
  enc.encode('A')
  enc.reset()
  const r = enc.encode('B')
  assert.deepEqual(r, { baseId: 0, packet: '' })
  assert.equal(st.baseAt(0), 'B')
})
