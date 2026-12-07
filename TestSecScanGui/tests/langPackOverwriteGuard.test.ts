/**
 * 语言包回写护栏（2026-10-11 真实事故，代价 = 整份语言包）
 *
 * 事故链（日志可查）：
 *   ① 手工行级编辑把 `GuiConfig/language/cn.json` 改成了**坏 JSON**（`position 140072`）；
 *   ② electron-vite watch 重编译并重启主进程；
 *   ③ `loadLanguage('cn')` 的 `JSON.parse` 失败 → `languageConfig = {}`；
 *   ④ 主进程 `buildMenu()` / 托盘 / 关于 里的 `t(键, 中文兜底)` 逐个把兜底值塞进内存包；
 *   ⑤ `saveMissingKey` 把**整份内存包**回写 → 磁盘上 4908 键的完整语言包被覆盖成 **31 键**兜底包。
 *
 * 为什么会"整份覆盖"：`saveMissingKey` 写的是 `JSON.stringify(languageConfig)`，
 * 不是"只补那一个键"。所以它的写入必须**先过闸**，否则一次缺键就能删掉整个语言包，且全程无报错。
 *
 * 本护栏钉住三件"坏了也没人知道"的事：
 *   ① `saveMissingKey` 在 `fs.writeFileSync` 之前必须调用 `canRewriteLanguageFile()` 并早退；
 *   ② 闸门判据必须是**叶子数对比**（`memN * 2 < diskN`）——
 *      只判"内存包是空对象"**挡不住本次事故**（31 键的假包不是空对象）；
 *   ③ 磁盘文件读不出来时必须 **return false（不覆盖）**——坏文件里还有可用内容，
 *      覆盖掉就再没有恢复余地（本次事故若命中此分支，4908 键可原样保留）。
 *
 * 用源码级断言：`configManager.ts` 在导入期就 `require('electron')` / `require('yaml')`，
 * 测试进程里无法 import 执行，只能读源码切函数体。
 *
 * 跑法：cd TestSecScanGui && node --test tests/langPackOverwriteGuard.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const raw = readFileSync(new URL('../electron/eleMain/configManager.ts', import.meta.url), 'utf8')

/** 剥掉注释（等长空白替换，保持偏移）——注释里已写着这些关键字，不剥必然假绿 */
function stripComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

const src = stripComments(raw)

/** 从 anchor 起按花括号配平取出函数体（含签名） */
function extractFn(text: string, anchor: string): string {
  const at = text.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  const open = text.indexOf('{', at)
  assert.ok(open >= 0, `${anchor} 后应有函数体`)
  let depth = 0
  for (let i = open; i < text.length; i++) {
    if (text[i] === '{') depth++
    else if (text[i] === '}') { if (--depth === 0) return text.slice(at, i + 1) }
  }
  throw new Error(`${anchor} 括号不配平`)
}

// ───────────────── ① 回写前必须过闸 ─────────────────

test('① saveMissingKey 必须在写盘前调用 canRewriteLanguageFile() 并早退', () => {
  const body = extractFn(src, 'function saveMissingKey(')
  const gateAt = body.indexOf('canRewriteLanguageFile()')
  const writeAt = body.indexOf('fs.writeFileSync(')
  assert.ok(gateAt >= 0, 'saveMissingKey 必须调用 canRewriteLanguageFile()')
  assert.ok(writeAt >= 0, 'saveMissingKey 必须仍然写盘（否则缺键补录功能失效）')
  assert.ok(gateAt < writeAt, '闸门必须在 fs.writeFileSync 之前')
  // 过闸失败必须早退，不能"照写不误"
  assert.match(
    body.slice(Math.max(0, gateAt - 24), writeAt),
    /if\s*\(\s*!\s*canRewriteLanguageFile\(\)\s*\)\s*return/,
    '闸门失败必须 return 早退'
  )
})

test('① 写出去的必须是内存整包（这正是需要闸门的原因，写在注释里保持可读）', () => {
  const body = extractFn(src, 'function saveMissingKey(')
  assert.match(body, /JSON\.stringify\(languageConfig/, 'saveMissingKey 写的是整份内存包，故必须先过闸')
})

// ───────────────── ② 判据必须是叶子数对比 ─────────────────

test('② 闸门必须按"叶子数对比"判据，且两侧都统计（只数一层挡不住嵌套包）', () => {
  const gate = extractFn(src, 'function canRewriteLanguageFile(')
  assert.match(gate, /countLeafKeys\(\s*disk\s*\)/, '必须统计磁盘包叶子数')
  assert.match(gate, /countLeafKeys\(\s*languageConfig\s*\)/, '必须统计内存包叶子数')
  assert.match(gate, /memN\s*\*\s*2\s*<\s*diskN/, '判据必须是"内存包不到磁盘包一半"')
})

test('② 只判"内存包为空对象"是不够的（本次事故的假包有 31 键，不是空对象）', () => {
  const gate = extractFn(src, 'function canRewriteLanguageFile(')
  // 反向断言：不得以 "内存包为空" 作为唯一判据
  assert.ok(
    !/Object\.keys\(\s*languageConfig\s*\)\s*\.\s*length\s*===?\s*0\s*\)\s*return\s+false/.test(gate),
    '不得只判"内存包为空"——31 键的兜底假包不是空对象，照样会覆盖整包'
  )
})

test('② 文件不存在属正常补键场景：必须放行（不得一律拒绝）', () => {
  const gate = extractFn(src, 'function canRewriteLanguageFile(')
  assert.match(gate, /existsSync\(\s*global\.languagePath\s*\)/, '必须区分"文件不存在"与"文件读不动"')
  assert.match(
    gate,
    /!\s*fs\.existsSync\(\s*global\.languagePath\s*\)\s*\)\s*return\s+true/,
    '文件不存在时必须 return true（否则首次补键永远写不出去）'
  )
})

// ───────────────── ③ 坏文件一律不覆盖 ─────────────────

test('③ 磁盘文件解析失败必须 return false（不覆盖仍可修复的文件）', () => {
  const gate = extractFn(src, 'function canRewriteLanguageFile(')
  const catchAt = gate.lastIndexOf('catch')
  assert.ok(catchAt >= 0, '闸门必须有 catch 分支')
  const tail = gate.slice(catchAt)
  assert.match(tail, /return\s+false/, 'catch 分支必须 return false —— 这正是本次事故那条链')
  assert.ok(!/return\s+true/.test(tail), 'catch 分支不得 return true（那等于把坏文件覆盖掉）')
})

test('③ 闸门不得依赖语言包"加载失败"标记（那只能挡住一种成因）', () => {
  const gate = extractFn(src, 'function canRewriteLanguageFile(')
  assert.ok(
    !/languagePackLoadFailed|加载失败标记/.test(gate),
    '判据应是"内存包 vs 磁盘包的叶子数"，不得退化成单一失败标记 —— 后者挡不住"部分包被塞进来"'
  )
})

test('③ countLeafKeys 必须递归统计且只数字符串叶子（与 langPack.flattenLeafKeys 同口径）', () => {
  const fn = extractFn(src, 'function countLeafKeys(')
  assert.match(fn, /typeof\s+v\s*===\s*"object"/, '必须递归进对象')
  assert.match(fn, /typeof\s+v\s*===\s*"string"/, '只数字符串叶子')
  assert.match(fn, /countLeafKeys\(v\)/, '递归调用自身')
})
