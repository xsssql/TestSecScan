/**
 * 爆破列表「结果行可读化 + 导出」单测（2026-10-05）
 *
 * 覆盖：载荷展示（原始→处理后）、请求重建（模板 + 载荷）、响应还原（基线+补丁 / 失败行的错误文案）、
 *       命中关键字文本、行标志、CSV 字段转义与整体构造（BOM/表头/截断）、JSONL 构造、导出文件名。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteExport.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { BruteResultStore, PacketEncoder, ROW_FLAG_ERROR, ROW_FLAG_REDIRECT, ROW_FLAG_RETRY_MATCHED, ROW_FLAG_TRUNCATED } from '../src/components/js/utils/bruteForce/bruteStore.ts'
import {
  payloadTextOf, requestTextOf, responseTextOf, hitKeywordsOf, isErrorRow, flagNamesOf,
  csvField, buildCsv, buildJsonl, exportFileName, importJsonl, computeStats, dedupeByShape, shapeKeyOf, CSV_HEADER,
  type AttackCtx,
} from '../src/components/js/utils/bruteForce/bruteRowView.ts'
import { splitSharedLine } from '../src/components/js/utils/bruteForce/bruteTemplate.ts'

const CRLF = String.fromCharCode(13, 10)
/** 换行（同上：源码里不出现裸转义序列） */
const NL = String.fromCharCode(10)

function makeStore(): { store: BruteResultStore; ctx: AttackCtx } {
  const store = new BruteResultStore({ varCount: 2, maxRows: 1000 })
  const base = ['HTTP/1.1 200 OK', 'Server: nginx', '', ...Array.from({ length: 40 }, (_, i) => `row-${i}`)].join(CRLF)
  const enc = new PacketEncoder(store)
  enc.encode(base)                       // 第 0 行登记为基线
  store.bases[0] = base

  const near = base.replace('row-7', 'row-7-XX')
  const e2 = enc.encode(near)

  // 第 1 行：正常响应（补丁）
  store.push({ index: 1, vals: [0, 0], status: 200, length: near.length, timeMs: 12, retries: 0, flags: ROW_FLAG_REDIRECT, baseId: e2.baseId, packet: e2.packet, err: '', hits: [0] })
  // 第 2 行：失败
  store.push({ index: 2, vals: [1, 1], status: 0, length: 0, timeMs: 3, retries: 2, flags: ROW_FLAG_ERROR | ROW_FLAG_RETRY_MATCHED, baseId: -1, packet: '', err: 'timeout', hits: [] })
  // 第 3 行：与基线一致 + 截断标记
  store.push({ index: 3, vals: [2, 2], status: 404, length: 9, timeMs: 1, retries: 0, flags: ROW_FLAG_TRUNCATED, baseId: 0, packet: '', err: '', hits: [1] })

  const ctx: AttackCtx = {
    varNames: ['v1', 'v2'],
    payloads: [['admin', 'root', 'guest'], ['123456', 'toor', 'guest']],
    rawPayloads: [['admin', 'root', 'guest'], ['123456', 'toor', 'guest']],
    template: 'POST /login HTTP/1.1' + CRLF + 'Host: h' + CRLF + CRLF + 'u=§v1§&p=§v2§',
    urlEncode: false,
  }
  return { store, ctx }
}

test('载荷展示：原始值=最终值时只显示一个；不同则 原始→最终', () => {
  const { store, ctx } = makeStore()
  assert.equal(payloadTextOf(store, ctx, 0), 'admin | 123456')
  // 处理链改过值的情况：raw=admin，final=ADMIN
  const processed: AttackCtx = { ...ctx, payloads: [['ADMIN', 'root', 'guest'], ctx.payloads[1]] }
  assert.equal(payloadTextOf(store, processed, 0), 'admin→ADMIN | 123456')
})

test('请求重建：模板 + 该行载荷（CRLF 归一）', () => {
  const { store, ctx } = makeStore()
  const req = requestTextOf(store, ctx, 1)
  assert.ok(req.startsWith('POST /login HTTP/1.1' + CRLF + 'Host: h' + CRLF + CRLF))
  assert.ok(req.endsWith('u=root&p=toor'), req)
})

test('响应还原：基线+补丁 与 完全一致 两种情形都逐字节正确', () => {
  const { store } = makeStore()
  const base = store.bases[0]
  assert.ok(responseTextOf(store, 0).includes('row-7-XX'), '补丁行应还原出改动后的文本')
  assert.equal(responseTextOf(store, 1), 'timeout', '失败行显示错误文案')
  assert.equal(responseTextOf(store, 2), base, '空补丁行 = 基线原文')
})

test('失败行：响应位显示错误文案；isErrorRow / flagNames 一致', () => {
  const { store } = makeStore()
  assert.equal(responseTextOf(store, 1), 'timeout')
  assert.equal(isErrorRow(store, 1), true)
  assert.equal(isErrorRow(store, 0), false)
  assert.deepEqual(flagNamesOf(store, 1), ['retryMatched', 'error'])
  assert.deepEqual(flagNamesOf(store, 0), ['redirect'])
  assert.deepEqual(flagNamesOf(store, 2), ['truncated'])
})

test('命中关键字：下标 → 文本（过滤后列表口径）', () => {
  const { store } = makeStore()
  assert.equal(hitKeywordsOf(store, 'success\nadmin', 0), 'success')
  assert.equal(hitKeywordsOf(store, 'success\nadmin', 2), 'admin')
  assert.equal(hitKeywordsOf(store, 'success\nadmin', 1), '')
})

test('csvField：逗号/引号/换行才加引号并双写引号', () => {
  assert.equal(csvField('abc'), 'abc')
  assert.equal(csvField('a,b'), '"a,b"')
  assert.equal(csvField('a"b'), '"a""b"')
  assert.equal(csvField('a\nb'), '"a\nb"')
  assert.equal(csvField(12), '12')
})

test('buildCsv：BOM + 表头 + 各列内容 + 失败行 ERR', () => {
  const { store, ctx } = makeStore()
  const r = buildCsv(store, ctx, 'success\nadmin', null)
  assert.equal(r.rows, 3)
  assert.equal(r.truncated, false)
  const lines = r.text.split('\r\n')
  assert.ok(lines[0].startsWith('\ufeff' + CSV_HEADER.join(',')), '缺 BOM 或表头不对')
  assert.equal(lines[1], '1,admin | 123456,admin | 123456,200,' + store.lengthOf(0) + ',12,0,redirect,success,')
  assert.ok(lines[2].includes(',ERR,0,3,2,retryMatched error,,timeout'), lines[2])
  assert.ok(lines[3].includes(',404,9,1,0,truncated,admin,'), lines[3])
})

test('buildCsv：按筛选行导出 + 超上限截断标记', () => {
  const { store, ctx } = makeStore()
  const onlyRow2 = buildCsv(store, ctx, '', [1])
  assert.equal(onlyRow2.rows, 1)
  assert.ok(onlyRow2.text.split('\r\n')[1].startsWith('2,root | toor'))
  const cut = buildCsv(store, ctx, '', null, 2)
  assert.equal(cut.rows, 2)
  assert.equal(cut.truncated, true)
})

test('buildJsonl：每行一个合法 JSON，含完整请求与响应', () => {
  const { store, ctx } = makeStore()
  const r = buildJsonl(store, ctx, 'success', null)
  assert.equal(r.rows, 3)
  const lines = r.text.trim().split('\n')
  assert.equal(lines.length, 3)
  const first = JSON.parse(lines[0])
  assert.equal(first.index, 1)
  assert.deepEqual(first.payloads, ['admin', '123456'])
  assert.equal(first.status, 200)
  assert.equal(first.hits, 'success')
  assert.ok(first.request.includes('u=admin&p=123456'))
  assert.ok(first.response.startsWith('HTTP/1.1 200 OK'))
  const second = JSON.parse(lines[1])
  assert.equal(second.status, 0)
  assert.equal(second.error, 'timeout')
  assert.deepEqual(second.flags, ['retryMatched', 'error'])
  // 失败行的**请求仍然能重建**（请求不依赖响应，这正是"模板+载荷当场重建"的价值）
  assert.ok(second.request.includes('u=root&p=toor'), second.request)
  assert.equal(second.response, 'timeout')
})

test('buildJsonl：报文导出上限更低（避免超大文件）', () => {
  const { store, ctx } = makeStore()
  const r = buildJsonl(store, ctx, '', null, 1)
  assert.equal(r.rows, 1)
  assert.equal(r.truncated, true)
})

test('exportFileName：带时间戳、不覆盖同名文件', () => {
  const at = new Date(2026, 9, 5, 8, 7, 6)   // 2026-10-05 08:07:06
  assert.equal(exportFileName('brute_result', 'csv', at), 'brute_result_20261005_080706.csv')
  assert.equal(exportFileName('brute_packets', 'jsonl', at), 'brute_packets_20261005_080706.jsonl')
})

test('同一字典拆行：与结果行的载荷展示衔接正确（含分隔符在值里的情形）', () => {
  const parts = splitSharedLine('www-data:s3cret:with:colon', 2, ':')
  assert.deepEqual(parts, ['www-data', 's3cret:with:colon'])
  const store = new BruteResultStore({ varCount: 2, maxRows: 10 })
  store.push({ index: 1, vals: [0, 0], status: 200, length: 1, timeMs: 1, retries: 0, flags: 0, baseId: -1, packet: 'X', err: '', hits: [] })
  const ctx: AttackCtx = { varNames: ['v1', 'v2'], payloads: [[parts[0]], [parts[1]]], rawPayloads: [[parts[0]], [parts[1]]], template: 'u=§v1§&p=§v2§', urlEncode: false }
  assert.equal(payloadTextOf(store, ctx, 0), 'www-data | s3cret:with:colon')
  assert.equal(requestTextOf(store, ctx, 0), 'u=www-data&p=s3cret:with:colon')
})

// ───────────────────────── 护栏：$alert 只能按对象调用 ─────────────────────────

test('爆破模块不得把 $alert 当函数调用（$alert 是对象，只有 success/warning/error/info/confirm）', () => {
  // 由来：首版把警示写成了 `$alert(t('Brute.Alert.X'))` —— `$alert` 是对象不是函数，
  // 这些分支一执行就是 TypeError（构建/单测都不报，只有真机点到才炸）。护栏按源码形态钉死。
  const files = [
    '../src/components/BruteForceModule.vue',
    '../src/components/subcomponent/BruteForce/BrutePacketTab.vue',
    '../src/components/subcomponent/BruteForce/BrutePayloadTab.vue',
    '../src/components/subcomponent/BruteForce/BruteResultTab.vue',
  ]
  const bad: string[] = []
  const NL = String.fromCharCode(10)
  for (const f of files) {
    const src = readFileSync(new URL(f, import.meta.url), 'utf8')
    src.split(NL).forEach((line, i) => {
      // 允许 `$alert.xxx(`；只拦 `$alert(` 这种可调用形态
      if (/\$alert\s*\(/.test(line)) bad.push(f + ':' + (i + 1) + ' → ' + line.trim().slice(0, 80))
    })
  }
  assert.deepEqual(bad, [], '把 $alert 当函数调用（运行时会 TypeError）:' + NL + bad.join(NL))
})

// ───────────────────────── 导入结果（导出 → 导入 往返） ─────────────────────────

test('importJsonl：导出 → 导入 往返，行数/状态码/载荷/命中关键字/请求响应都还原', () => {
  const { store, ctx } = makeStore()
  const exported = buildJsonl(store, ctx, ['success', 'admin'].join(NL), null)
  const st2 = new BruteResultStore({ varCount: 1, maxRows: 1000 })
  const { result, requests, keywords, cols } = importJsonl(exported.text, st2)

  assert.equal(result.rows, 3)
  assert.equal(result.skipped, 0)
  assert.equal(result.varCount, 2)
  assert.equal(st2.length, 3)
  // 状态码 / 长度 / 耗时 / 重试 / 错误
  assert.equal(st2.statusOf(0), 200)
  assert.equal(st2.statusOf(1), 0)
  assert.equal(isErrorRow(st2, 1), true)
  assert.equal(st2.errorOf(1), 'timeout')
  assert.equal(st2.retriesOf(1), 2)
  assert.deepEqual(flagNamesOf(st2, 1), ['retryMatched', 'error'])
  assert.deepEqual(flagNamesOf(st2, 0), ['redirect'])

  // 载荷列（按"每个变量一列"重排）：payloadTextOf 用导入的 cols 仍能还原
  const ctx2: AttackCtx = {
    varNames: ['v1', 'v2'], payloads: cols, rawPayloads: cols, template: '', urlEncode: false, requests,
    perRow: true,   // 导入结果：载荷按行号取列
  }
  assert.equal(payloadTextOf(st2, ctx2, 0), 'admin | 123456')
  assert.equal(payloadTextOf(st2, ctx2, 1), 'root | toor')

  // 请求文本逐行取导出的原文（没有模板可重建）
  assert.ok(requestTextOf(st2, ctx2, 0).includes('u=admin&p=123456'))
  assert.ok(requestTextOf(st2, ctx2, 1).includes('u=root&p=toor'))

  // 响应：第 1 行是基线原文；第 2 行（补丁行）应还原出改动后的文本
  assert.ok(responseTextOf(st2, 0).startsWith('HTTP/1.1 200 OK'))
  assert.ok(responseTextOf(st2, 0).includes('row-7-XX'))
  assert.equal(responseTextOf(st2, 1), 'timeout')

  // 命中关键字：按"文本槽位"重建，显示回原文
  assert.equal(hitKeywordsOf(st2, keywords, 0), 'success')
  assert.equal(hitKeywordsOf(st2, keywords, 2), 'admin')
  assert.equal(hitKeywordsOf(st2, keywords, 1), '')
})

test('importJsonl：坏行跳过、空文件不炸、超上限截断', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const bad = ['{"index":1,"status":200,"payloads":["a"],"request":"R","response":"OK"}', 'not-json', '', '{"index":2}'].join(NL)
  const r1 = importJsonl(bad, st)
  assert.equal(r1.result.rows, 2)
  assert.equal(r1.result.skipped, 1)
  // 第二行缺字段也不该炸（status 0，载荷空）
  assert.equal(st.statusOf(1), 0)

  const st2 = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const r2 = importJsonl('', st2)
  assert.equal(r2.result.rows, 0)

  const st3 = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const many = Array.from({ length: 10 }, (_, i) => JSON.stringify({ index: i + 1, status: 200, payloads: ['p'], request: 'R', response: 'X' })).join(NL)
  const r3 = importJsonl(many, st3, 4)
  assert.equal(r3.result.rows, 4)
  assert.equal(r3.result.skipped, 6)
})

// ───────────────────────── 统计 / 按形状去重 ─────────────────────────

test('shapeKeyOf：同形状（同一基线 + 同一补丁）指纹相同，整包行按内容区分', () => {
  const { store } = makeStore()
  // 第 0 行是补丁行、第 2 行是"与基线一字不差"（空补丁）、第 1 行是失败行（自带整包=空串）
  assert.equal(shapeKeyOf(store, 2), 'b0:' + shapeKeyOf(store, 2).split(':')[1], '空补丁行应以基线 id 作前缀')
  assert.notEqual(shapeKeyOf(store, 0), shapeKeyOf(store, 2), '补丁行与基线行不是同一形状')
  // 再塞一行与第 0 行同形状
  store.push({ index: 4, vals: [0, 0], status: 200, length: 1, timeMs: 1, retries: 0, flags: 0, baseId: store.baseIdOf(0), packet: store.packetOf(0), err: '', hits: [] })
  assert.equal(shapeKeyOf(store, 3), shapeKeyOf(store, 0), '同基线同补丁应判为同形状')
})

test('computeStats：状态码/长度/形状分组 + 耗时与命中统计', () => {
  const { store } = makeStore()
  store.push({ index: 4, vals: [0, 0], status: 200, length: 1, timeMs: 7, retries: 0, flags: 0, baseId: store.baseIdOf(0), packet: store.packetOf(0), err: '', hits: [0] })
  const st = computeStats(store, null, 10)
  assert.equal(st.total, 4)
  // 状态码：200 两行、404 一行、ERR 一行（按数值排，ERR 垫底）
  assert.deepEqual(st.status.map((b) => b.key + ':' + b.count), ['200:2', '404:1', 'ERR:1'])
  // 长度分布：Top 按行数降序（这里恰好各自不同）
  assert.ok(st.length.length >= 2)
  assert.equal(st.length[0].count, 1)
  // 形状：第 0 行与第 3 行同形状 → 该形状 2 行；总形状数 3（补丁行/基线行/失败行）
  assert.equal(st.shape[0].count, 2)
  assert.equal(st.shapeKinds, 3)
  assert.equal(st.hitRows, 3, 'makeStore 里第 0/2/3 行都带命中（第 1 行是失败行）')
  assert.ok(st.time.avg > 0 && st.time.max >= st.time.min)
  // 只看筛选后的行：只统计第 1 行（失败行）
  const only = computeStats(store, [1], 10)
  assert.equal(only.total, 1)
  assert.deepEqual(only.status.map((b) => b.key), ['ERR'])
})

test('dedupeByShape：每种响应形状只留第一行（可限定在筛选视图内）', () => {
  const { store } = makeStore()
  store.push({ index: 4, vals: [0, 0], status: 200, length: 1, timeMs: 1, retries: 0, flags: 0, baseId: store.baseIdOf(0), packet: store.packetOf(0), err: '', hits: [] })
  // 全量去重：4 行 → 3 种形状（0 与 3 同形状；2 与基线同形状；1 失败行各算一种）
  assert.deepEqual(dedupeByShape(store, null), [0, 1, 2])
  // 限定在筛选视图内：只去重 [0,3] → 只剩第 0 行
  assert.deepEqual(dedupeByShape(store, [0, 3]), [0])
  // 导出联动：去重后 JSONL 只剩 3 行
  const { ctx } = makeStore()
  const dedupRows = dedupeByShape(store, null)
  const j = buildJsonl(store, ctx, '', dedupRows)
  assert.equal(j.rows, 3)
})
