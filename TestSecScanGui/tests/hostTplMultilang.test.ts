/**
 * hostTplMultilang.test.ts —— 主机扫描模板多语言格式护栏（2026-11-07）
 *
 * 模板配置 tab 顶部新增语言下拉（中文=基础列 Name/Remark 主内容，英文=Languages JSON）。
 * 本测试钉住共享工具 hostScanTemplate.ts 的三条口径：
 *   ① hostTplName/hostTplRemark：en 文案存在用 en，缺失/坏 JSON 回退中文基础列；
 *   ② buildHostTplLangs：en 两项全空返回 ''（不落无意义 JSON），非空只带 en；
 *   ③ 控制器侧种子：BuiltinHostScanTemplates 全部带合法 Languages（en.Name 非空）——
 *      GUI 语言下拉切到英文后内置模板必须显示英文，缺了这里直接失败。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

// hostScanTemplate.ts 顶层 import 类型 + 访问 localStorage（loadHostTemplateList 才用到，
// 但模块加载即建立 import 依赖，先装桩稳妥）
;(globalThis as any).localStorage = {
  getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {}, key: () => null, length: 0,
}

const { parseHostTplLangs, hostTplName, hostTplRemark, buildHostTplLangs }
  = await import('../src/components/js/utils/hostScanTemplate.ts')

test('parseHostTplLangs：空/坏 JSON 返回空对象（不阻断展示）', () => {
  assert.deepEqual(parseHostTplLangs(undefined), {})
  assert.deepEqual(parseHostTplLangs(''), {})
  assert.deepEqual(parseHostTplLangs('   '), {})
  assert.deepEqual(parseHostTplLangs('not-json{'), {})
  assert.deepEqual(parseHostTplLangs('123'), {})
})

test('hostTplName/hostTplRemark：en 有值用 en，缺失/坏 JSON 回退中文基础列', () => {
  const tpl: any = {
    Name: 'TOP100 快速扫描', Remark: 'TOP100 常用端口',
    Languages: JSON.stringify({ en: { Name: 'TOP100 Quick Scan', Remark: 'TOP100 common ports' } }),
  }
  assert.equal(hostTplName(tpl, 'cn'), 'TOP100 快速扫描')
  assert.equal(hostTplRemark(tpl, 'cn'), 'TOP100 常用端口')
  assert.equal(hostTplName(tpl, 'en'), 'TOP100 Quick Scan')
  assert.equal(hostTplRemark(tpl, 'en'), 'TOP100 common ports')

  const noEn: any = { Name: '中文模板', Remark: '中文备注', Languages: '' }
  assert.equal(hostTplName(noEn, 'en'), '中文模板', 'en 缺失必须回退中文')
  assert.equal(hostTplRemark(noEn, 'en'), '中文备注')

  const onlyName: any = { Name: '中文模板', Remark: '中文备注', Languages: '{"en":{"Name":"EN Name"}}' }
  assert.equal(hostTplName(onlyName, 'en'), 'EN Name')
  assert.equal(hostTplRemark(onlyName, 'en'), '中文备注', 'en.Remark 缺失回退中文')

  const broken: any = { Name: '中文模板', Remark: '中文备注', Languages: 'bad{' }
  assert.equal(hostTplName(broken, 'en'), '中文模板')
})

test('buildHostTplLangs：en 全空返回空串；非空只带 en 且两侧可往返', () => {
  assert.equal(buildHostTplLangs({ Name: '', Remark: '' }), '')
  assert.equal(buildHostTplLangs({ Name: '  ', Remark: '' }), '')
  const en = buildHostTplLangs({ Name: ' Quick ', Remark: ' common ports ' })
  const parsed = parseHostTplLangs(en)
  assert.equal(parsed.en?.Name, 'Quick', '保存前应 trim')
  assert.equal(parsed.en?.Remark, 'common ports')
  // 往返：显示侧用同一解析
  const tpl: any = { Name: '中文', Remark: '备注', Languages: en }
  assert.equal(hostTplName(tpl, 'en'), 'Quick')
})

test('控制器种子：全部内置主机模板带合法 Languages（en.Name 非空）', () => {
  const src = read('../../TestSecController/config/HostScanType.go')
  // 从 Go 种子数组里按 Name 块提取 Languages 字面量（反引号原文，即合法 JSON）
  const arr = src.slice(src.indexOf('var BuiltinHostScanTemplates'), src.indexOf('var BuiltinHostScanTemplates') + 12000)
  // 条目允许在 { 与 Name: 之间夹注释行（如 TOP1000 的首装默认说明）
  const entries = arr.split(/\{\s*\n/).slice(1)
      .filter((e: string) => /^(?:\s*\/\/[^\n]*\n)*\s*Name:/.test(e))
  assert.ok(entries.length >= 7, `内置模板种子应至少 7 条，解析到 ${entries.length}`)
  for (const e of entries) {
    const name = /"([^"]+)"/.exec(e)?.[1] || '(unknown)'
    const m = /Languages:\s*`([^`]+)`/.exec(e)
    assert.ok(m, `内置模板「${name}」缺 Languages（英文模式下显示不了英文）`)
    const langs = JSON.parse(m![1])
    assert.ok(langs.en && langs.en.Name, `内置模板「${name}」Languages 缺 en.Name`)
  }
})
