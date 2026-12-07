// fingerImportExport.test.ts —— 指纹库导入/导出纯函数测试（2026-10-24）
// 跑法：node --experimental-strip-types tests/fingerImportExport.test.ts
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  parseImportJson, parseImportCsv, parseCsv, toExportJson, toExportCsv,
  TEMPLATE_JSON, TEMPLATE_CSV,
} from '../src/components/js/fingerprint/fingerImportExport.ts'

test('JSON 导入：数组与 {Entries} 两种形态都可解析，字段规范化生效', () => {
  const r1 = parseImportJson(JSON.stringify([
    { RuleIde: 'My-Cms', Dim: 'app', Rules: [{ source: 'body', match: 'bad-match', value: 'x' }] },
  ]))
  assert.equal(r1.entries.length, 1)
  assert.equal(r1.entries[0].RuleIde, 'my-cms') // 小写规范化
  assert.equal(r1.entries[0].Rules[0].match, 'contains') // 非法 match 回退
  assert.equal(r1.entries[0].Rules[0].weight, 80)
  assert.equal(r1.entries[0].Enabled, true)

  const r2 = parseImportJson('{"Entries":[{"RuleIde":"a"}]}')
  assert.equal(r2.entries.length, 1)

  // 坏 JSON 与空 RuleIde
  assert.equal(parseImportJson('{bad').errors.length, 1)
  const r3 = parseImportJson('[{"NameCN":"无ID"}, {"RuleIde":"ok"}]')
  assert.equal(r3.entries.length, 1)
  assert.equal(r3.errors.length, 1)
})

test('JSON 导入：模版自身可被解析回来（round-trip）', () => {
  const r = parseImportJson(TEMPLATE_JSON)
  assert.equal(r.entries.length, 1)
  assert.equal(r.entries[0].RuleIde, 'my-cms')
  assert.equal(r.entries[0].Rules.length, 2)
  assert.deepEqual(r.entries[0].Implies, ['php'])
})

test('CSV 解析：引号转义 / BOM / CRLF / 空行', () => {
  const rows = parseCsv('\uFEFFa,b,"c""d","e,f"\r\n\r\nx,y,z,w\r\n')
  assert.deepEqual(rows, [['a', 'b', 'c"d', 'e,f'], ['x', 'y', 'z', 'w']])
})

test('CSV 导入：Rules 简写与 JSON 两种写法、Enabled 多口径', () => {
  const csv = [
    'RuleIde,NameCN,NameEN,Dim,Implies,Website,Enabled,Rules',
    'my-cms,我的CMS,MyCMS,app,php,https://x.com,true,body:contains:wp-content|header:contains:X-WP',
    'oa2,OA,,app,java,,0,"[{""source"":""title"",""match"":""equals"",""value"":""OA登录""}]"',
    ',空ID行,,,,,,,,',
  ].join('\r\n')
  const r = parseImportCsv(csv)
  assert.equal(r.entries.length, 2) // 空 ID 行被拒
  assert.equal(r.errors.length, 1)
  const [cms, oa] = r.entries
  assert.equal(cms.Rules.length, 2)
  assert.equal(cms.Rules[0].source, 'body')
  assert.equal(cms.Rules[1].match, 'contains')
  assert.equal(cms.Rules[1].value, 'X-WP')
  assert.equal(cms.Enabled, true)
  assert.equal(oa.Enabled, false)
  assert.equal(oa.Rules.length, 1)
  assert.equal(oa.Rules[0].match, 'equals')
  // 简写里 value 含冒号原样保留
  const r2 = parseImportCsv('RuleIde,NameCN,NameEN,Dim,Implies,Website,Enabled,Rules\na,,,,,,true,header:contains:Portal:8080')
  assert.equal(r2.entries[0].Rules[0].value, 'Portal:8080')
})

test('CSV 导出：模版可解析回来；复杂规则列退化为 JSON 不丢信息', () => {
  const r = parseImportCsv(TEMPLATE_CSV)
  assert.equal(r.entries.length, 2)
  assert.equal(r.entries[0].Rules[0].value, 'my-cms-content')

  const complex = [{
    RuleIde: 'x', Rules: [
      { source: 'body', match: 'contains', value: 'a', weight: 90 },
      { source: 'header', match: 'contains', value: 'y', header: 'X-Test' },
    ],
  }]
  const csvOut = toExportCsv(complex as any)
  const back = parseImportCsv(csvOut)
  assert.equal(back.entries[0].Rules.length, 2)
  assert.equal(back.entries[0].Rules[0].weight, 90)
  assert.equal(back.entries[0].Rules[1].header, 'X-Test')
})

test('CSV 导出：引号/逗号转义安全', () => {
  const out = toExportCsv([{ RuleIde: 'a', NameCN: '含,逗号"引号"', Dim: 'app', Rules: [] } as any])
  assert.ok(out.includes('"含,逗号""引号"""'))
  const back = parseImportCsv(out)
  assert.equal(back.entries[0].NameCN, '含,逗号"引号"')
})

test('JSON 导出：带格式标记头，Entries 数组完整', () => {
  const out = toExportJson([{ RuleIde: 'a', Rules: [{ source: 'body', match: 'contains', value: 'v', weight: 80 }] }])
  const parsed = JSON.parse(out)
  assert.equal(parsed._format, 'TestSecScan-fingerprint-library')
  assert.equal(parsed.Entries.length, 1)
  const back = parseImportJson(out)
  assert.equal(back.entries[0].Rules[0].value, 'v')
})
