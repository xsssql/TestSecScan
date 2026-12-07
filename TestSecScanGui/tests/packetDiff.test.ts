/**
 * packetDiff.test.ts —— 重放模块「自动对比」差异算法护栏（2026-10-26）
 *
 * 需求：开启自动对比后，每次发送都要把本次请求/响应与上一次的差异用金黄色胶囊标出。
 * 本用例锁的是**算法语义**（不是组件 UI）：
 *   ① 相同报文不产生任何区间（避免每次发送都全文高亮）；
 *   ② 只改一个参数值时，只标记参数值本身，不标记整行；
 *   ③ 插入/删除行时，未改动的行不错位标记；
 *   ④ CRLF 与 LF 不算差异（CodeMirror 文档统一 LF）；
 *   ⑤ 超长文本退回粗粒度但仍有结果，不抛异常；
 *   ⑥ 区间有序、不重叠、且都在新报文范围内。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'

import {
  computeDiffRanges,
  normalizePacketText,
  DIFF_MAX_CHARS,
} from '../src/components/js/utils/packetDiff.ts'

const pick = (text: string, ranges: Array<{ start: number; end: number }>) =>
  ranges.map((r) => text.slice(r.start, r.end))

/** 公共不变量：区间有序、不重叠、不越界 */
function assertRangesValid(text: string, ranges: Array<{ start: number; end: number }>) {
  let lastEnd = -1
  for (const r of ranges) {
    assert.ok(Number.isInteger(r.start) && Number.isInteger(r.end), '偏移必须是整数')
    assert.ok(r.start >= 0 && r.end <= text.length, `区间越界: ${r.start}-${r.end} / ${text.length}`)
    assert.ok(r.end > r.start, `区间不能为空: ${r.start}-${r.end}`)
    assert.ok(r.start >= lastEnd, '区间必须有序且不重叠')
    lastEnd = r.end
  }
}

test('normalizePacketText：CRLF/CR 统一为 LF', () => {
  assert.equal(normalizePacketText('a\r\nb\rc\nd'), 'a\nb\nc\nd')
  assert.equal(normalizePacketText(null as any), '')
})

test('报文完全相同（含 CRLF/LF 差异）时不产生高亮区间', () => {
  const text = 'POST /login HTTP/1.1\r\nHost: a.com\r\n\r\nuser=admin'
  assert.deepEqual(computeDiffRanges(text, text), [])
  assert.deepEqual(computeDiffRanges(text, text.replace(/\r\n/g, '\n')), [])
})

test('只改一个参数值：只标记新值，不标记整行', () => {
  const oldText = 'POST /login HTTP/1.1\nHost: a.com\n\nuser=admin&pass=123456'
  const newText = 'POST /login HTTP/1.1\nHost: a.com\n\nuser=admin&pass=654321'
  const ranges = computeDiffRanges(oldText, newText)
  assertRangesValid(newText, ranges)
  assert.deepEqual(pick(newText, ranges), ['654321'])
})

test('请求行方法/路径变化：标记变化片段', () => {
  const oldText = 'GET /api/user/1 HTTP/1.1\nHost: a.com\n\n'
  const newText = 'GET /api/user/2 HTTP/1.1\nHost: a.com\n\n'
  const ranges = computeDiffRanges(oldText, newText)
  assertRangesValid(newText, ranges)
  assert.deepEqual(pick(newText, ranges), ['2'])
})

test('插入一行：只标记新插入的行，后续相同行不错位', () => {
  const oldText = 'HTTP/1.1 200 OK\nContent-Type: text/html\n\n<html><body>ok</body></html>'
  const newText = 'HTTP/1.1 200 OK\nContent-Type: text/html\nX-Debug: 1\n\n<html><body>ok</body></html>'
  const ranges = computeDiffRanges(oldText, newText)
  assertRangesValid(newText, ranges)
  assert.deepEqual(pick(newText, ranges), ['X-Debug: 1'])
})

test('删除一行：新报文里没有对应内容，不标记其他行', () => {
  const oldText = 'HTTP/1.1 200 OK\nServer: nginx\nX-Powered-By: PHP\n\nok'
  const newText = 'HTTP/1.1 200 OK\nServer: nginx\n\nok'
  assert.deepEqual(computeDiffRanges(oldText, newText), [])
})

test('多行不同：逐行标记差异片段', () => {
  const oldText = [
    'HTTP/1.1 200 OK',
    'Content-Length: 11',
    'Set-Cookie: sid=aaa; Path=/',
    '',
    'hello world',
  ].join('\n')
  const newText = [
    'HTTP/1.1 201 Created',
    'Content-Length: 12',
    'Set-Cookie: sid=bbb; Path=/',
    '',
    'hello world!',
  ].join('\n')
  const ranges = computeDiffRanges(oldText, newText)
  assertRangesValid(newText, ranges)
  const marks = pick(newText, ranges)
  assert.ok(marks.includes('1 Created') || marks.includes('01 Created'), `状态码差异应被标记: ${marks}`)
  assert.ok(marks.includes('2'), `Content-Length 差异应被标记: ${marks}`)
  assert.ok(marks.includes('bbb'), `Cookie 差异应被标记: ${marks}`)
  assert.ok(marks.includes('!'), `响应体差异应被标记: ${marks}`)
})

test('超长文本：退回粗粒度对比，仍能给出差异且不抛异常', () => {
  const filler = 'a'.repeat(DIFF_MAX_CHARS + 1000)
  const oldText = `${filler}<old>${filler}`
  const newText = `${filler}<new>${filler}`
  const ranges = computeDiffRanges(oldText, newText)
  assert.ok(ranges.length > 0, '超长文本也必须给出差异区间')
  assertRangesValid(newText, ranges)
  assert.deepEqual(pick(newText, ranges), ['new'])
})

test('两侧超多行：按块配对，不爆内存', () => {
  const oldLines = Array.from({ length: 6000 }, (_, i) => `line-${i}`)
  const newLines = oldLines.slice()
  newLines[3000] = 'line-CHANGED'
  const oldText = oldLines.join('\n')
  const newText = newLines.join('\n')
  const ranges = computeDiffRanges(oldText, newText)
  assertRangesValid(newText, ranges)
  assert.deepEqual(pick(newText, ranges), ['CHANGED'])
})
