/**
 * tests/mdContextMenu.test.ts —— 「编码解码 → MD 渲染」三视图右键菜单护栏（2026-10-09）
 *
 * 需求（用户）：预览 / 编辑 / 源码 **三种模式**下右键都要有
 *   撤销 ── 剪切 / 复制 / 粘贴 ── 删除 ── 全选（三条分割线），
 *   菜单要好看，且每项都显示并支持 **Windows 标准快捷键**。
 *
 * 这条特性几乎全是"接线 + 文案 + 状态"，没有可断言的返回值：少接一个 `@contextmenu`、
 * 少一项 `@mousedown.prevent`（选区会被抢走）、把禁用判据写漏，**构建与运行都不报错**，
 * 只是用户点了没反应。故用源码级护栏钉住（与仓库既有多条"接线护栏"同思路）。
 *
 * 运行：node --experimental-strip-types tests/mdContextMenu.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

/**
 * 剥掉注释（**等长空白替换**，行号不漂）。★ 必须先剥再判：
 * 菜单模板里写满了"为什么这么写"的注释，注释里的同名字符串会让断言假绿（同 3.556 的教训）。
 */
const stripComments = (src: string): string =>
  src
    .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

const panelRaw = read('../src/components/subcomponent/Encoding/MdRenderPanel.vue')
const panel = stripComments(panelRaw)
const cn = JSON.parse(read('../GuiConfig/language/cn.json')) as any
const en = JSON.parse(read('../GuiConfig/language/en.json')) as any

/** 点号路径取值 */
const at = (pack: any, keyPath: string): unknown =>
  keyPath.split('.').reduce<any>((o, k) => (o == null ? o : o[k]), pack)

/**
 * 取出 editor 菜单分支的模板片段。
 * ★ 锚点必须是**分支声明** `v-else-if="contextMenu.kind === 'editor'"`：
 *   裸串 `contextMenu.kind === 'editor'` 会先命中菜单容器上的 `:class` 绑定，
 *   切出来的就是 root 分支 —— 断言于是对着无关代码做检查（本轮实测踩到）。
 */
function editorBranch(): string {
  const anchor = `v-else-if="contextMenu.kind === 'editor'"`
  const start = panel.indexOf(anchor)
  assert.ok(start > 0, '菜单里没有 editor 分支 —— 三种视图的右键菜单等于没实现')
  const end = panel.indexOf('</template>', start)
  assert.ok(end > start, 'editor 分支没有正常闭合')
  return panel.slice(start, end)
}

// ───────────────── ① 三个视图都必须能弹出菜单 ─────────────────

test('预览 / 编辑 / 源码 三种视图都接了右键事件，且各自标明 view', () => {
  const previewHits = panel.match(/onViewContextMenu\(\$event, 'preview'\)/g) || []
  assert.ok(previewHits.length >= 2, `预览两处容器（md / 纯文本）都要接右键，实际 ${previewHits.length}`)
  assert.ok(/onViewContextMenu\(\$event, 'edit'\)/.test(panel), 'contenteditable 编辑视图未接右键')
  const sourceHits = panel.match(/onViewContextMenu\(\$event, 'source'\)/g) || []
  assert.ok(sourceHits.length >= 2, `「编辑（纯文本）」与「源码」两个 textarea 都要接右键，实际 ${sourceHits.length}`)
  // 三个视图都不能走左侧树的 root/group/file 分支
  assert.ok(!/md-preview[\s\S]{0,200}onTreeRootContextMenu/.test(panel), '预览视图挂到了树的右键处理器上')
})

test('编辑器右键菜单是 editor 分支，且六项顺序与三条分割线一致', () => {
  const b = editorBranch()
  // 顺序：撤销 ── 剪切/复制/粘贴 ── 删除 ── 全选
  const order = ['common.undo', 'common.cut', 'common.copy', 'common.paste', 'common.delete', 'common.selectAll']
  let cursor = -1
  for (const key of order) {
    const at2 = b.indexOf(`$t('${key}')`)
    assert.ok(at2 > cursor, `菜单项顺序不对或缺少 ${key}`)
    cursor = at2
  }
  const dividers = b.match(/md-menu-divider/g) || []
  assert.equal(dividers.length, 3, `分割线必须恰好三条（撤销｜剪切复制粘贴｜删除｜全选），实际 ${dividers.length}`)
})

test('每项都显示 Windows 标准快捷键', () => {
  const b = editorBranch()
  for (const key of ['Ctrl+Z', 'Ctrl+X', 'Ctrl+C', 'Ctrl+V', 'Delete', 'Ctrl+A']) {
    assert.ok(b.includes(`md-menu-key">${key}<`), `菜单缺少快捷键提示 ${key}`)
  }
  // Windows 口径：撤销是 Ctrl+Z（不是 Cmd+Z）、删除是 Delete
  assert.ok(!b.includes('Cmd+'), '快捷键必须按 Windows 标准，不应出现 Cmd+')
})

// ───────────────── ② 选区/焦点/置灰这些"点了没反应"的高危点 ─────────────────

test('每个菜单项都 @mousedown.prevent（否则 contenteditable 先失焦、选区丢失）', () => {
  const b = editorBranch()
  const items = b.match(/class="md-menu-item[^"]*"/g) || []
  const prevented = b.match(/@mousedown\.prevent/g) || []
  assert.ok(items.length >= 6, `editor 分支应有 6 个菜单项，实际 ${items.length}`)
  assert.ok(prevented.length >= items.length,
    `菜单项必须全部 @mousedown.prevent（${prevented.length}/${items.length}）—— 否则点在菜单上就丢了选区`)
})

test('预览为只读：撤销/剪切/粘贴/删除置灰，复制与全选可用', () => {
  const b = editorBranch()
  assert.match(panel, /ctxEditable[\s\S]{0,160}!==\s*'preview'/, '可编辑判据必须显式排除 preview（预览是 v-html 只读视图）')
  assert.ok(/ctxHasSelection/.test(panel), '缺少"是否有选中文本"判据（复制/剪切的可用性靠它）')
  assert.ok(/ctxCanCut/.test(panel), '缺少"能否剪切"判据')
  // 四项可编辑操作必须都绑到置灰样式
  const disabled = b.match(/md-menu-item--disabled/g) || []
  assert.ok(disabled.length >= 4, `撤销/剪切/复制/粘贴/删除应有对应置灰态，实际 ${disabled.length}`)
  // 只读时给出解释，否则用户只会觉得"坏了"
  assert.ok(/v-if="!ctxEditable"[\s\S]{0,120}CtxReadonlyHint/.test(b), '只读视图缺少提示文案')
})

test('置灰项点了不能真的执行（判据必须在动作里兜一次）', () => {
  // 至少四个 handler 开头有 ctxEditable 守卫；复制还要看有无选区
  const guardEditable = panel.match(/const editable = ctxEditable\.value/g) || []
  assert.ok(guardEditable.length >= 4, `撤销/剪切/粘贴/删除四个动作都要读可编辑判据，实际 ${guardEditable.length}`)
  for (const fn of ['ctxUndo', 'ctxCut', 'ctxPaste', 'ctxDelete']) {
    const seg = panel.slice(panel.indexOf(`function ${fn}(`), panel.indexOf(`function ${fn}(`) + 420)
    assert.match(seg, /if \(!editable[^)]*\) return/, `${fn} 缺少"不可编辑就不执行"的早退`)
  }
  const copySeg = panel.slice(panel.indexOf('function ctxCopy('), panel.indexOf('function ctxCopy(') + 300)
  assert.match(copySeg, /if \(!text\) return/, 'ctxCopy 无选中文本时必须直接返回')
})

test('粘贴不能用 document.execCommand(\'paste\')（网页里恒被拒绝）', () => {
  assert.ok(!panel.includes("execCommand('paste')"), "禁止用 execCommand('paste')：浏览器一律拒绝，必须读剪贴板后 insertText/splice")
  assert.ok(panel.includes("execCommand('insertText'"), '富文本插入应走 insertText（保留原生撤销栈）')
  assert.ok(/navigator\.clipboard\.readText/.test(panel), '粘贴未读剪贴板')
  assert.ok(/navigator\.clipboard\.writeText/.test(panel), '复制/剪切缺少剪贴板兜底')
})

test('textarea 直接改值后补发 input 事件（否则 v-model / 脏标记不跟上）', () => {
  assert.ok(/function syncTextarea\(/.test(panel), '缺少 textarea 改值封装')
  assert.ok(/dispatchEvent\(new Event\('input', \{ bubbles: true \}\)\)/.test(panel),
    'textarea 改完值必须补 input 事件 —— 否则内容看着变了、模型没变，保存下去还是旧值')
})

test('全选分视图处理：预览选渲染结果、textarea 用 select()、富文本走 selectAll', () => {
  assert.ok(/function selectAllInPreview\(/.test(panel), '预览缺少"全选渲染内容"')
  assert.ok(/ta\.select\(\)/.test(panel), 'textarea 全选未用原生 select()')
  assert.ok(/document\.execCommand\('selectAll'\)/.test(panel), '富文本全选未用 selectAll')
})

// ───────────────── ③ 美观与可用性（贴边、Esc） ─────────────────

test('菜单贴边校正 + Esc 关闭 + 编辑器菜单有自己的最小宽度', () => {
  assert.ok(/function clampMenuPosition\(/.test(panel), '缺少贴边校正（靠右下边缘右键会超出窗口）')
  const calls = panel.match(/clampMenuPosition\(\)/g) || []
  assert.ok(calls.length >= 5, `四种右键入口都应调用贴边校正（含定义），实际 ${calls.length}`)
  assert.ok(/\badjust|innerWidth/.test(panel) && /window\.innerWidth/.test(panel) && /window\.innerHeight/.test(panel),
    '校正必须真的量窗口尺寸')
  assert.ok(/e\.key === 'Escape' && contextMenu\.value\.show/.test(panel), 'Esc 未接入关闭菜单')
  assert.ok(/\.md-context-menu--editor\s*\{[^}]*min-width/.test(panel), '编辑器菜单未设置最小宽度（快捷键列会被挤）')
  // 快捷键列 / 图标列 / 置灰态 / 只读提示：四件"好看"的必要件
  for (const cls of ['.md-menu-key', '.md-menu-icon', '.md-menu-item--disabled', '.md-menu-tip']) {
    assert.ok(panelRaw.includes(cls + ' ') || panelRaw.includes(cls + '{') || panelRaw.includes(cls + ':'),
      `缺少样式 ${cls}`)
  }
  assert.match(panel, /\.md-menu-key\s*\{[^}]*margin-left:\s*auto/, '快捷键列必须右对齐')
})

// ───────────────── ④ 文案（中英必须都有，且不得是退化值） ─────────────────

test('六个菜单项与只读提示的文案键在中英两包齐备、非退化、en 无中文', () => {
  const keys = [
    'common.undo', 'common.cut', 'common.copy',
    'common.paste', 'common.delete', 'common.selectAll',
    'Enc.Md.CtxReadonlyHint',
  ]
  for (const key of keys) {
    const vCn = at(cn, key)
    const vEn = at(en, key)
    assert.equal(typeof vCn, 'string', `cn.json 缺键 ${key}`)
    assert.equal(typeof vEn, 'string', `en.json 缺键 ${key}`)
    assert.ok(String(vCn).length > 0 && String(vEn).length > 0, `${key} 不能为空`)
    // 「值 == 键名」是退化空壳，不是翻译
    const leaf = key.split('.').pop() as string
    assert.notEqual(String(vCn), key, `${key} 的 cn 值是键名本身（退化空壳）`)
    assert.notEqual(String(vEn), leaf, `${key} 的 en 值是键名本身（退化空壳）`)
    assert.ok(!/[\u4e00-\u9fff]/.test(String(vEn)), `${key} 的英文包混入了中文`)
  }
  assert.match(panel, /t\('common\.pasteFailed'\)/, '粘贴失败未给用户提示（只 console 等于没提示）')
})
