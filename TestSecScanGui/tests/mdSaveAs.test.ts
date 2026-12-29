/**
 * tests/mdSaveAs.test.ts —— 「MD 渲染」右键「另存为」接线护栏（2026-12-27）
 *
 * 需求（用户）：文件右键 → 另存为（选保存路径）；分组右键 → 选目录，把整组文件写到该目录。
 * 这条特性全是"接线 + 文案"，漏接一处构建不报错、只是点了没反应，故用源码级护栏钉住；
 * 同时钉住两条**安全**约束：导出文件名必须过 safeExportName（不借文件名写到所选目录之外）、
 * 整组另存读内容必须用严格版 loadFileContentStrict（后端拒绝时不落空文件）。
 *
 * 运行：node --experimental-strip-types tests/mdSaveAs.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

const panel = read('../src/components/subcomponent/Encoding/MdRenderPanel.vue')
const preload = read('../electron/preload.ts')
const main = read('../electron/eleMain/fileManage.ts')
const cn = JSON.parse(read('../GuiConfig/language/cn.json')) as any
const en = JSON.parse(read('../GuiConfig/language/en.json')) as any

/** 取出模板里某个菜单分支（从分支声明到下一个分支声明 / 模板结束） */
function branch(kind: string): string {
  const start = panel.indexOf(`contextMenu.kind === '${kind}'">`)
  assert.ok(start > 0, `菜单里没有 ${kind} 分支`)
  const rest = panel.slice(start)
  const next = rest.indexOf('<template v-else-if=')
  return next > 0 ? rest.slice(0, next) : rest.slice(0, rest.indexOf('</template>'))
}

test('文件右键有「另存为」、分组右键有「另存为到目录」', () => {
  assert.match(branch('file'), /@click="exportFile">\{\{ \$t\('Enc\.Action\.SaveAs'\) \}\}/, '文件菜单缺「另存为」')
  assert.match(branch('group'), /@click="exportGroupToDir">\{\{ \$t\('Enc\.Action\.SaveGroupToDir'\) \}\}/, '分组菜单缺「另存为到目录」')
})

test('导出文件名过安全清洗 + 整组另存用严格读取（安全约束）', () => {
  assert.ok(/function safeExportName\(/.test(panel), '缺 safeExportName')
  // safeExportName：剥路径分隔符 / 盘符 / 控制字符，空名兜底
  const body = panel.slice(panel.indexOf('function safeExportName('), panel.indexOf('function joinExportPath('))
  // 用 String.raw + includes 比对源码片段（正则字面量里反斜杠要转义两层，极易写错）
  assert.ok(body.includes(String.raw`split(/[\\/]/).pop()`), 'safeExportName 必须先按路径分隔符取末段')
  assert.ok(body.includes(String.raw`replace(/[\x00-\x1f\x7f:]/g, '')`), 'safeExportName 必须剥控制字符')
  assert.ok(body.includes(`cleaned !== '..'`), "safeExportName 必须拒绝 '..'")
  // exportGroupToDir：每个文件都经 safeExportName + joinExportPath 落到所选目录内
  const grp = panel.slice(panel.indexOf('async function exportGroupToDir('), panel.indexOf('function readDroppedFile('))
  assert.match(grp, /safeExportName\(f\.name\)/, '整组另存的文件名未经 safeExportName')
  assert.match(grp, /joinExportPath\(dir, /, '整组另存必须拼在所选目录下')
  assert.match(grp, /loadFileContentStrict\(f\.file\)/, '整组另存必须用严格版读取（后端拒绝时不落空文件）')
  assert.match(grp, /promptConfirm\(/, '同名覆盖前必须确认')
  // 严格版：后端 error / 超时都要 reject
  const strict = panel.slice(panel.indexOf('function loadFileContentStrict('), panel.indexOf('function safeExportName('))
  assert.match(strict, /msg\.Data\?\.error/, '严格版读取必须检查后端 error 字段')
  assert.match(strict, /if \(err\) reject/, '严格版读取收到 error 必须 reject')
})

test('主进程 / preload 接线：选目录对话框 + 无备份落盘', () => {
  assert.match(main, /ipcMain\.handle\('select-save-directory'/, '主进程缺 select-save-directory')
  assert.match(main, /properties: \['openDirectory', 'createDirectory'\]/, '选目录对话框必须是 openDirectory')
  assert.match(preload, /selectSaveDirectory:[\s\S]{0,200}invoke\('select-save-directory'/, 'preload 缺 selectSaveDirectory')
  assert.match(preload, /writeFilePlain:[\s\S]{0,300}invoke\('fs-write-file'/, 'preload 缺 writeFilePlain')
})

test('语言包：新增键中英齐备且占位符序列一致', () => {
  const keys: Array<[string, string]> = [
    ['Action', 'SaveAs'], ['Action', 'SaveGroupToDir'], ['Alert', 'OverwriteExists'],
    ['Alert', 'SaveGroupOk'], ['Alert', 'SaveGroupFail'], ['Ph', 'SaveGroupDir'],
  ]
  const ph = (s: string): string => (s.match(/\{[a-z]+\}/g) || []).join(',')
  for (const [sub, key] of keys) {
    assert.equal(typeof cn.Enc[sub][key], 'string', `cn 缺 Enc.${sub}.${key}`)
    assert.equal(typeof en.Enc[sub][key], 'string', `en 缺 Enc.${sub}.${key}`)
    assert.equal(ph(cn.Enc[sub][key]), ph(en.Enc[sub][key]), `Enc.${sub}.${key} 中英占位符序列不一致`)
    assert.ok(!/[\u4e00-\u9fa5]/.test(en.Enc[sub][key]), `en.Enc.${sub}.${key} 残留中文`)
  }
})
