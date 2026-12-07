/**
 * 「POC 商店」分页 / 是否下载胶囊 / 一键下载全部 / 仅显示未下载（2026-10-11）
 *
 * 本护栏钉住四组**容易静默失效**的不变量（行为上都不报错，坏了只是"功能不出现"）：
 *   ① 每页条数档位必须是 20/50/100/500，且改档位必须回第 1 页（否则停在越界空页，看起来像"没数据"）；
 *   ② 列表请求必须带上 onlyUndownloaded —— 「仅显示未下载」的过滤发生在**控制器**（全量拉取后过滤再分页），
 *      前端一旦漏传该字段，开关就变成"毫无效果"（不报错）；
 *   ③ 「一键下载全部」的续跑必须在 applied===0 时停下 —— 否则 remaining 不下降 ⇒ 死循环狂发请求；
 *   ④ 「是否下载」胶囊的判定必须同时用 vulnIde（命中=已下载）与 hash（不等=有更新）。
 *
 * ⚠️ 断言前**必须剥注释**：源码里的解释性注释本身就写着这些关键字（如"applied===0 必须停"），
 * 不剥注释的话断言会被注释满足 ⇒ **假绿**（见 CLAUDE.md 3.583 陷阱二十之 20.13）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/pocStorePanel.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vue = read('../src/components/subcomponent/VulnList/PocStorePanel.vue')

/** 剥掉 JS 块注释与行注释（等长空白替换，避免偏移影响定位） */
function stripJsComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

/** 剥掉 HTML 注释（模板里的说明注释同样会满足 includes 断言） */
function stripHtmlComments(src: string): string {
  return src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
}

/** 从源码里按括号配平取出以 anchor 起始的函数体（★ 不能按第一个右括号切，形参表自带括号） */
function extractFn(src: string, anchor: string): string {
  const at = src.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  const open = src.indexOf('{', at)
  assert.ok(open >= 0, `${anchor} 后应有函数体`)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}') { if (--depth === 0) return src.slice(at, i + 1) }
  }
  throw new Error(`${anchor} 括号不配平`)
}

const vueCode = stripJsComments(stripHtmlComments(vue))
const scriptStart = vueCode.indexOf('<script')
const script = vueCode.slice(scriptStart < 0 ? 0 : scriptStart)

test('① 每页条数档位 = 20/50/100/500（与控制器 pocStoreMaxPageSize=500 对齐）', () => {
  assert.match(script, /const PAGE_SIZES = \[20, 50, 100, 500\]/,
    'PAGE_SIZES 必须是 [20, 50, 100, 500]')
  // 模板里用 PAGE_SIZES 渲染选项
  assert.match(vueCode, /v-for="s in PAGE_SIZES"/, '每页选择器必须遍历 PAGE_SIZES')
})

test('① 改每页条数必须回到第 1 页（否则停在越界空页＝看起来"没数据"）', () => {
  const body = extractFn(script, 'function onPageSizeChange(')
  assert.match(body, /page\.value = 1/, 'onPageSizeChange 必须先 page.value = 1')
  assert.match(body, /load\(/, 'onPageSizeChange 必须触发重新拉取')
  // 分页栏必须绑定该处理器
  assert.match(vueCode, /@change="onPageSizeChange"/, '每页选择器必须绑 @change="onPageSizeChange"')
})

test('② 列表请求必须带 onlyUndownloaded（过滤在控制器侧，漏传＝开关无效）', () => {
  const body = extractFn(script, 'function load(')
  assert.match(body, /onlyUndownloaded: onlyUndownloaded\.value/,
    'load() 的 Data 必须带 onlyUndownloaded: onlyUndownloaded.value')
})

test('② 右键「仅显示未下载」开关：切换后回第 1 页并重新拉取', () => {
  assert.match(vueCode, /PocStore\.Ctx\.OnlyUndownloaded/, '右键菜单应含「仅显示未下载」项')
  const body = extractFn(script, 'function toggleOnlyUndownloaded(')
  assert.match(body, /onlyUndownloaded\.value = !onlyUndownloaded\.value/, '应翻转开关')
  assert.match(body, /page\.value = 1/, '切换后必须回第 1 页')
})

test('③ 一键下载全部：右键入口 + 续跑在 applied===0/remaining<=0 时必须停（防死循环）', () => {
  assert.ok(vueCode.includes('menuDownloadAll'), '右键菜单应含「一键下载全部POC」')
  assert.match(vueCode, /PocStore\.Ctx\.DownloadAll/, '应使用 PocStore.Ctx.DownloadAll 文案')
  const body = extractFn(script, 'async function runDownloadAll(')
  assert.match(body, /if \(remaining <= 0 \|\| applied === 0\) break/,
    '续跑必须在 remaining<=0 或 applied===0 时 break（否则 remaining 不降 ⇒ 死循环）')
})

test('③ 一键下载全部：单批请求走 DownloadPocMarketAll，回包经 resolver 串行交回', () => {
  const body = extractFn(script, 'function requestDownloadAllBatch(')
  assert.match(body, /CommandA: 'DownloadPocMarketAll'/, '单批请求必须是 DownloadPocMarketAll')
  assert.match(body, /allDownloadResolver = resolve/, '必须挂上回包 resolver')
  // 回包处理里要把 Data 交给 resolver
  assert.match(vueCode, /case 'DownloadPocMarketAllResult'/, '必须处理 DownloadPocMarketAllResult 回包')
})

test('④ 是否下载胶囊：vulnIde 命中 ⇒ 已下载；命中且本地 hash ≠ 云端 pocHash ⇒ 有更新', () => {
  const body = extractFn(script, 'function dlState(')
  assert.match(body, /localIndex\.value\[ide\]/, '判定必须查本地索引 localIndex[vulnIde]')
  assert.match(body, /local\.hash !== cloudHash/, '必须用本地 hash 与云端 pocHash 比对判「有更新」')
  // 列必须渲染胶囊
  assert.match(vueCode, /poc-store-dl-/, '表格必须渲染是否下载胶囊')
  assert.match(vueCode, /PocStore\.Column\.Downloaded/, '必须有「是否下载」列标题')
})

test('本地索引回包 → 构建 vulnIde 映射（是否下载判定的数据来源）', () => {
  assert.match(script, /function loadLocalIndex\(/, '应有 loadLocalIndex()')
  assert.match(vueCode, /case 'GetLocalPocIndexResult'/, '必须处理 GetLocalPocIndexResult 回包')
  const at = vueCode.indexOf("case 'GetLocalPocIndexResult'")
  const blk = vueCode.slice(at, at + 600)
  assert.match(blk, /it\.vulnIde/, '回包应遍历 items 取 vulnIde 建映射')
})

test('语言包：PocStore 新增键在 cn/en 两侧齐备（缺一侧→英文模式显示中文）', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  const pick = (o: any, path: string) => path.split('.').reduce((a, k) => (a == null ? a : a[k]), o)
  const keys = [
    'Column.Downloaded', 'Status.Downloaded', 'Status.NotDownloaded', 'Status.HasUpdate',
    'Status.DownloadedTip', 'Status.NotDownloadedTip', 'Status.HasUpdateTip',
    'Pager.PerPage', 'Pager.PerPageN',
    'Ctx.DownloadAll', 'Ctx.OnlyUndownloaded', 'Ctx.OnlyUndownloadedOn',
    'Alert.Downloading', 'Alert.NoUndownloaded', 'Alert.DownloadAllConfirm',
    'Alert.DownloadAllDone', 'Alert.DownloadAllSkipVip', 'Filter.Clear',
  ]
  for (const k of keys) {
    const p = 'PocStore.' + k
    assert.ok(pick(cn, p) !== undefined, `cn 缺键 ${p}`)
    assert.ok(pick(en, p) !== undefined, `en 缺键 ${p}`)
  }
  // en 不得是中文
  for (const k of keys) {
    const v = String(pick(en, 'PocStore.' + k))
    assert.ok(!/[\u4e00-\u9fa5]/.test(v), `en 的 PocStore.${k} 不应含中文: ${v}`)
  }
})
