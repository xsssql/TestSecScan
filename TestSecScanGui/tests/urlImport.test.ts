/**
 * urlImport.ts 单测（2026-12-14）
 *
 * 覆盖用户报障的三件事：
 *   1. 拖文件进来没导入 → 导入解析（txt/json/csv/xlsx）必须全部返回记录；
 *   2. Domain/URL 字段口径 → 与 mitm 抓包一致（Domain = 协议+域名+端口，URL = 不带域名/协议）；
 *   3. 导出 → 导入必须闭环（四种导出格式都能被导入还原）。
 *
 * 跑法（仓库根目录）：
 *   cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/urlImport.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { inflateRawSync } from 'node:zlib'
import {
  formatUrlParts,
  canonicalFullUrl,
  canonicalJoin,
  recordFromRow,
  importFromJsonText,
  importFromCsvText,
  importFromUrlText,
  parseImportedFile,
  sniffImportKind,
  buildXlsx,
  xlsxToRows,
  rowsToCsv,
  buildZip,
  readZip,
  crc32,
  colLetter,
} from '../src/components/js/utils/urlImport.ts'

const inflate = (b: Uint8Array): Uint8Array => new Uint8Array(inflateRawSync(Buffer.from(b)))
const bytesOf = (s: string): Uint8Array => new TextEncoder().encode(s)

// ================================================================
// 1. 规范化口径
// ================================================================
test('formatUrlParts：Domain 带协议+端口，URL 不带域名与协议', () => {
  const cases: [string, string, string][] = [
    ['https://a.com/x?y=1', 'https://a.com', '/x?y=1'],
    ['http://a.com', 'http://a.com', '/'],
    ['HTTP://A.COM/', 'http://a.com', '/'],
    ['https://a.com:8443/p#h', 'https://a.com:8443', '/p#h'],
    ['https://a.com:443/p', 'https://a.com', '/p'], // 默认端口不写
    ['http://a.com:80/', 'http://a.com', '/'],
    ['a.com/x', 'https://a.com', '/x'], // 缺协议补 https（与控制器一致）
    ['a.com:8080/x?q', 'https://a.com:8080', '/x?q'],
    ['//a.com/x', 'https://a.com', '/x'],
    ['  "http://a.com/ab"  ', 'http://a.com', '/ab'], // 首尾引号与空格剔除（行内空白一律剔除）
    ['http://a.com/x,', 'http://a.com', '/x'], // CSV 残留逗号
  ]
  for (const [input, domain, url] of cases) {
    const p = formatUrlParts(input)
    assert.ok(p, `应能解析 ${input}`)
    assert.equal(p!.domain, domain, `domain(${input})`)
    assert.equal(p!.url, url, `url(${input})`)
    assert.equal(p!.fullUrl, domain + url)
    assert.ok(!p!.url.includes('://'), 'URL 字段不得含协议')
  }
})

test('formatUrlParts：拒绝相对路径 / 裸协议词 / ws', () => {
  for (const bad of ['', '   ', '/x', '?a=1', '#h', 'http', 'https:', 'http://', 'ws://a.com/x', 'ftp://a.com']) {
    assert.equal(formatUrlParts(bad), null, `应拒绝 ${JSON.stringify(bad)}`)
  }
  assert.equal(formatUrlParts(null), null)
  assert.equal(formatUrlParts(undefined), null)
})

test('canonicalJoin：Domain 无协议、URL 却带完整地址（历史脏数据）不再二次拼接', () => {
  assert.equal(canonicalJoin('a.com', 'https://a.com/x'), 'https://a.com/x')
  assert.equal(canonicalJoin('http://a.com', '/x?y'), 'http://a.com/x?y')
  assert.equal(canonicalJoin('http://a.com/', 'x'), 'http://a.com/x')
  assert.equal(canonicalJoin('http://a.com:81', ''), 'http://a.com:81/')
  assert.equal(canonicalJoin('', ''), '')
  assert.equal(canonicalFullUrl('http://a.com/x'), 'http://a.com/x')
})

// ================================================================
// 2. 行对象取值（导出→导入闭环的基础）
// ================================================================
test('recordFromRow：识别抓包口径 / 旧导出（TLS 标记）/ 完整地址', () => {
  const a = recordFromRow({ Domain: 'https://a.com:8443', URL: '/x?y=1', TLS: 'HTTP' })
  assert.deepEqual([a?.domain, a?.url], ['https://a.com:8443', '/x?y=1'])

  const b = recordFromRow({ Domain: 'a.com', URL: '/x', TLS: 'HTTPS' })
  assert.equal(b?.fullUrl, 'https://a.com/x')

  const c = recordFromRow({ URL: 'http://b.com/y' })
  assert.equal(c?.fullUrl, 'http://b.com/y')

  const d = recordFromRow({ Domain: 'http://c.com/p/', URL: '' })
  assert.deepEqual([d?.domain, d?.url], ['http://c.com', '/p/'])

  assert.equal(recordFromRow({ Title: 'x' }), null)
  assert.equal(recordFromRow({ Domain: '', URL: '' }), null)
})

// ================================================================
// 3. 各格式导入
// ================================================================
test('importFromUrlText：纯 URL txt（含空行/注释/无协议行/CRLF）', () => {
  const text = [
    '# 手工整理',
    'http://a.com/1',
    '',
    'b.com:8080/2?x=1',
    '  https://c.com  ',
    '这是说明文字',
  ].join('\r\n')
  const recs = importFromUrlText(text)
  assert.deepEqual(recs.map((r) => r.fullUrl), ['http://a.com/1', 'https://b.com:8080/2?x=1', 'https://c.com/'])
})

test('importFromJsonText：显示列数组 / 完整字段数组 / 字符串数组 / {UrlData}', () => {
  const visible = JSON.stringify([{ Domain: 'https://a.com', URL: '/x' }])
  assert.equal(importFromJsonText(visible)[0].fullUrl, 'https://a.com/x')

  const raw = JSON.stringify([{ IdeTraffic: 'capHttp-1', Domain: 'http://b.com', URL: '/y', Method: 'GET' }])
  assert.equal(importFromJsonText(raw)[0].fullUrl, 'http://b.com/y')

  const strs = JSON.stringify(['https://c.com/z'])
  assert.equal(importFromJsonText(strs)[0].fullUrl, 'https://c.com/z')

  const enveloped = JSON.stringify({ UrlData: [{ TaskIde: 'T', Domain: 'https://d.com', URL: '/w' }] })
  assert.equal(importFromJsonText(enveloped)[0].fullUrl, 'https://d.com/w')

  assert.deepEqual(importFromJsonText('not json'), [])
})

test('importFromCsvText：带引号/逗号的正文不会错列', () => {
  const csv = rowsToCsv(
    [
      { Domain: 'https://a.com', URL: '/x?q=a,b', Title: '带"引号"与,逗号' },
      { Domain: 'http://b.com', URL: '/', Title: '多行\n标题' },
    ],
    [
      { key: 'Domain', title: 'Domain', value: (r) => r.Domain },
      { key: 'URL', title: 'URL', value: (r) => r.URL },
      { key: 'Title', title: 'Title', value: (r) => r.Title },
    ],
  )
  const recs = importFromCsvText(csv)
  assert.deepEqual(recs.map((r) => r.fullUrl), ['https://a.com/x?q=a,b', 'http://b.com/'])
})

// ================================================================
// 4. xlsx 读写闭环（自产自销）
// ================================================================
test('xlsx：buildXlsx → xlsxToRows 还原表头与中文/特殊字符', () => {
  const xlsx = buildXlsx([
    {
      name: '扫描URL',
      header: ['Domain', 'URL', 'Title'],
      rows: [
        ['https://a.com', '/x?a=1&b=2', '标题<>&"\''],
        ['http://b.com:8080', '/', ''],
      ],
    },
  ])
  // 是个 ZIP
  assert.equal(sniffImportKind(xlsx), 'xlsx')
  const rows = xlsxToRows(xlsx, inflate)
  assert.equal(rows.length, 2)
  assert.equal(rows[0].Domain, 'https://a.com')
  assert.equal(rows[0].URL, '/x?a=1&b=2')
  assert.equal(rows[0].Title, '标题<>&"\'')
  assert.equal(rows[1].Domain, 'http://b.com:8080')
})

test('zip：CRC32 已知向量 + store/deflate 读取', () => {
  assert.equal(crc32(bytesOf('123456789')), 0xcbf43926)
  const data = bytesOf('<a>中文</a>')
  const z = buildZip([{ name: 'x.xml', data }])
  const [out] = readZip(z, inflate)
  assert.equal(new TextDecoder().decode(out.data), '<a>中文</a>')
})

test('colLetter：A..Z, AA', () => {
  assert.equal(colLetter(0), 'A')
  assert.equal(colLetter(25), 'Z')
  assert.equal(colLetter(26), 'AA')
  assert.equal(colLetter(27), 'AB')
})

// ================================================================
// 5. 统一入口：导出 → 导入闭环 + 去重
// ================================================================
test('parseImportedFile：四种导出格式都能导入（去重 + 规范化）', () => {
  const rows = [
    { Domain: 'https://a.com', URL: '/x' },
    { Domain: 'https://a.com', URL: '/x' }, // 重复
    { Domain: 'http://b.com:81', URL: 'y' },
  ]
  const cols = [
    { key: 'Domain', title: 'Domain', value: (r: any) => r.Domain },
    { key: 'URL', title: 'URL', value: (r: any) => r.URL },
  ]

  const json = parseImportedFile(bytesOf(JSON.stringify(rows)), 'export.json')
  assert.equal(json.kind, 'json')
  assert.deepEqual(json.records.map((r) => r.fullUrl), ['https://a.com/x', 'http://b.com:81/y'])

  const csv = parseImportedFile(bytesOf(rowsToCsv(rows, cols)), 'export.csv')
  assert.equal(csv.kind, 'csv')
  assert.deepEqual(csv.records.map((r) => r.fullUrl), ['https://a.com/x', 'http://b.com:81/y'])

  const xlsxBytes = buildXlsx([{ name: 'S', header: ['Domain', 'URL'], rows: rows.map((r) => [r.Domain, r.URL]) }])
  const xlsx = parseImportedFile(xlsxBytes, 'export.xlsx', inflate)
  assert.equal(xlsx.kind, 'xlsx')
  assert.deepEqual(xlsx.records.map((r) => r.fullUrl), ['https://a.com/x', 'http://b.com:81/y'])

  const txt = parseImportedFile(bytesOf('https://a.com/x\nhttp://b.com:81/y\n'), 'urls.txt')
  assert.equal(txt.kind, 'text')
  assert.deepEqual(txt.records.map((r) => r.fullUrl), ['https://a.com/x', 'http://b.com:81/y'])
})
