/**
 * 「目录扫描 → 目录字典」云端能力（2026-10-11）
 *
 * 本护栏钉住四组**容易静默失效**的不变量（坏了都不报错，只是"功能不出现/体验崩"）：
 *   ① 二级菜单必须对齐父项 —— `.submenu` 是 absolute，若最近定位祖先不是 `.has-submenu`
 *      （即 `.has-submenu` 漏了 `position: relative`），`top: 0` 会把二级菜单钉到**整个菜单顶部**，
 *      用户实测「二级菜单太靠窗口顶部，鼠标还没经过就消失了」；
 *   ② 列表必须有「来源」胶囊列，且判定走控制器回填的 `item.Cloud`（前端不得自己猜）；
 *   ③ 右键必须有「一键拉取云端字典」，命令字必须与控制器 `TcpGuiData.go` 一致（写错=永远等不到回执）；
 *   ④ 用户明确要求「本地不要用灰色」—— 按色值反向断言，防止有人改回灰色。
 *
 * ⚠️ 断言前**必须剥注释**：源码里的解释性注释本身就写着这些关键字，不剥会被注释满足 ⇒ 假绿。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/pathScanDirDictCloud.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/PathScan.vue')
const cssRaw = read('../src/components/css/PathScan/PathScan.css')
const cnRaw = read('../GuiConfig/language/cn.json')
const enRaw = read('../GuiConfig/language/en.json')

/** 剥掉 JS 块注释与行注释（等长空白替换，避免偏移影响定位） */
function stripJsComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

/** 剥掉 HTML 注释 */
function stripHtmlComments(src: string): string {
  return src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
}

/** 剥掉 CSS 注释 */
function stripCssComments(src: string): string {
  return src.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
}

/**
 * 按成对花括号取出以 selector 开头的那条规则体（★ 不能按第一个 '}' 切）。
 * 选择器必须**后接 `{` 或 `,`**（可含空白）——否则 `.submenu` 会先命中 `.submenu-arrow`。
 */
function extractCssRule(src: string, selector: string): string {
  let at = -1
  for (let i = src.indexOf(selector); i >= 0; i = src.indexOf(selector, i + 1)) {
    const rest = src.slice(i + selector.length)
    const next = rest.replace(/^\s+/, '')[0]
    if (next === '{' || next === ',') { at = i; break }
  }
  assert.ok(at >= 0, `CSS 中应存在选择器 ${selector}`)
  const open = src.indexOf('{', at)
  assert.ok(open >= 0, `${selector} 后应有规则体`)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}') { if (--depth === 0) return src.slice(at, i + 1) }
  }
  throw new Error(`${selector} 花括号不配平`)
}

/** 从源码里按括号配平取出以 anchor 起始的函数体 */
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

/** 取语言包里点分路径的值 */
function langGet(json: string, path: string): unknown {
  return path.split('.').reduce<any>((acc, k) => (acc == null ? acc : acc[k]), JSON.parse(json))
}

const vue = stripJsComments(stripHtmlComments(vueRaw))
const css = stripCssComments(cssRaw)
const scriptStart = vue.indexOf('<script')
const script = vue.slice(scriptStart < 0 ? 0 : scriptStart)
const tpl = vue.slice(0, scriptStart < 0 ? vue.length : scriptStart)

// ───────────────────────── ① 二级菜单对齐父项 ─────────────────────────

test('① .has-submenu 必须 position: relative（否则二级菜单被钉到整个菜单顶部）', () => {
  const rule = extractCssRule(css, '.has-submenu')
  assert.match(rule, /position\s*:\s*relative/, '.has-submenu 必须 position: relative')
})

test('① .submenu 仍是 absolute + top:0/left:100%（修复必须落在父项，不能靠挪子菜单）', () => {
  const rule = extractCssRule(css, '.submenu')
  assert.match(rule, /position\s*:\s*absolute/, '.submenu 必须 absolute')
  assert.match(rule, /top\s*:\s*0/, '.submenu 必须 top: 0（相对父项对齐）')
  assert.match(rule, /left\s*:\s*100%/, '.submenu 必须 left: 100%（紧贴父项右侧）')
})

// ───────────────────────── ② 「来源」胶囊列 ─────────────────────────

test('② 表头必须有「来源」列（PathScan.Field.Source）', () => {
  assert.match(tpl, /\$t\('PathScan\.Field\.Source'\)/, '表头必须用 PathScan.Field.Source')
})

test('② 行内胶囊必须用 item.Cloud 判定，并分别渲染 本地/云端 文案', () => {
  assert.match(tpl, /item\.Cloud\s*\?\s*\$t\('PathScan\.Dict\.Cloud'\)\s*:\s*\$t\('PathScan\.Dict\.Local'\)/,
    '胶囊文案必须是 item.Cloud ? Dict.Cloud : Dict.Local')
  assert.match(tpl, /source-badge/, '胶囊必须带 source-badge 类名')
})

test('② 行数据必须透传控制器的 Cloud 标记（漏了＝所有行都显示「本地」）', () => {
  assert.match(script, /Cloud\s*:\s*!!item\.Cloud/, '列表映射必须写入 Cloud: !!item.Cloud')
})

// ───────────────────────── ③ 一键拉取云端字典 ─────────────────────────

test('③ 右键必须有「一键拉取云端字典」项并绑到 pullCloudDirDict', () => {
  assert.match(tpl, /\$t\('PathScan\.Action\.PullCloudDict'\)/, '菜单项文案必须用 PathScan.Action.PullCloudDict')
  assert.match(tpl, /@click="pullCloudDirDict"/, '菜单项必须绑 @click="pullCloudDirDict"')
})

test('③ pullCloudDirDict 必须发 PullCloudDirDict 命令，且有在途标记防连点', () => {
  const body = extractFn(script, 'function pullCloudDirDict(')
  assert.match(body, /'PullCloudDirDict'/, '必须发送 PullCloudDirDict 命令')
  assert.match(body, /cloudPullBusy\.value\s*=\s*true/, '必须置在途标记')
  assert.match(body, /if\s*\(\s*cloudPullBusy\.value\s*\)\s*return/, '在途时必须早退（连点会重复触发全量下载）')
})

test('③ 必须处理 PullCloudDirDictResult，且回到 false 并刷新列表', () => {
  assert.match(script, /case 'PullCloudDirDictResult'/, '必须处理 PullCloudDirDictResult 回执')
  const at = script.indexOf("case 'PullCloudDirDictResult'")
  const seg = script.slice(at, at + 900)
  assert.match(seg, /cloudPullBusy\.value\s*=\s*false/, '收到回执必须清除在途标记')
  assert.match(seg, /SearchLoadDirectoryList\(/, '收到回执必须刷新列表（条目与云端标记都会变）')
})

// ───────────────────────── ④ 胶囊配色：本地不得是灰色 ─────────────────────────

test('④ 本地胶囊不得用灰色（用户明确要求）', () => {
  const rule = extractCssRule(css, '.source-badge.local')
  const grayHex = ['#f1f3f5', '#f8f9fa', '#e9ecef', '#dee2e6', '#ced4da', '#adb5bd', '#6c757d', '#495057', '#343a40', '#cccccc', '#cccccc']
  for (const g of grayHex) {
    assert.ok(!rule.toLowerCase().includes(g), `.source-badge.local 不得使用灰色 ${g}`)
  }
  assert.ok(!/gray|grey|silver/i.test(rule), '.source-badge.local 不得使用 gray/grey 字面量')
})

test('④ 两个来源胶囊都必须有底色（不能只有文字色）', () => {
  for (const sel of ['.source-badge.local', '.source-badge.cloud']) {
    assert.match(extractCssRule(css, sel), /background\s*:/, `${sel} 必须有 background`)
  }
})

// ───────────────────────── 语言包 ─────────────────────────

test('语言包：PathScan 新键中英齐全且英文不含中文', () => {
  const keys = [
    'PathScan.Field.Source',
    'PathScan.Action.PullCloudDict',
    'PathScan.Dict.Local',
    'PathScan.Dict.Cloud',
    'PathScan.Dict.LocalTip',
    'PathScan.Dict.CloudTip',
    'PathScan.Alert.PullDictRunning',
    'PathScan.Alert.PullDictDone',
    'PathScan.Alert.PullDictUpToDate',
    'PathScan.Alert.PullDictFailed',
  ]
  for (const k of keys) {
    const cn = langGet(cnRaw, k)
    const en = langGet(enRaw, k)
    assert.equal(typeof cn, 'string', `cn 缺键 ${k}`)
    assert.equal(typeof en, 'string', `en 缺键 ${k}`)
    assert.ok(String(cn).length > 0, `cn ${k} 不能为空`)
    assert.ok(String(en).length > 0, `en ${k} 不能为空`)
    assert.ok(!/[\u4e00-\u9fff]/.test(String(en)), `en ${k} 不得含中文：${en}`)
  }
})

test('语言包：分享入口已改名「分享到云商店」，且中英一致', () => {
  assert.equal(langGet(cnRaw, 'PathScan.Action.ShareToCloud'), '分享到云商店')
  assert.equal(langGet(enRaw, 'PathScan.Action.ShareToCloud'), 'Share to Cloud Store')
})

test('语言包：拉取结果文案的占位符序列一致（{n} 先于 {total}）', () => {
  const seq = (s: string) => (s.match(/\{[a-zA-Z]+\}/g) || []).join(',')
  for (const k of ['PathScan.Alert.PullDictDone', 'PathScan.Alert.PullDictUpToDate']) {
    assert.equal(seq(String(langGet(cnRaw, k))), seq(String(langGet(enRaw, k))), `${k} 占位符序列必须一致`)
  }
})
