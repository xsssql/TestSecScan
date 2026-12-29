/**
 * 「报文高亮框」右键编辑菜单：撤销 / 剪切 / 复制 / 粘贴 / 全选（2026-10-10，3.567）
 *
 * 用户需求（原话）：「gui项目> 所有的高亮数据包显示框（新建Web任务、数据包重放、扫描结果、
 *   查看代码审计结果、爆破列表、全局Hook配置）里面 鼠标右键都应该支持 撤销、剪切、复制、粘贴、
 *   全选，并且都支持快捷键操作」；追问确认：「就是那种请求内容、响应内容 里面用于显示数据包的框」。
 *
 * 本文件钉住三类**不会编译报错、只会静默退化**的事实：
 *   A. 命令语义 —— 撤销/删除/全选必须是 CodeMirror 自带命令（与 Ctrl+Z / Delete / Ctrl+A 同源），
 *      粘贴必须"读剪贴板 + LF 归一化"（`execCommand('paste')` 在网页里恒被拒绝）；
 *   B. 只读/无选集时菜单项的 disabled 口径（灰错方向 = 用户点了没反应，或不该能点却能点）；
 *   C. 接线 —— 有自己领域菜单的模块必须**关掉**内置菜单（否则同一个右键弹两张菜单），
 *      且菜单容器必须 `@mousedown.prevent`（丢了它点菜单会先失焦 ⇒ 剪切/复制作用不到选区）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/editorCtxMenu.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  EDIT_ACTION_ORDER, EDIT_KEYS, EDIT_LABEL_KEY, EDIT_ICON_KEY,
  toLfEdit, toCrlfEdit, editUndo, editDelete, editSelectAll, editCopy, editCut, editPaste,
  buildEditMenuItems, preparePacketContextMenu,
} from '../src/components/js/utils/httpEditMenu.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')
const stripHtmlComments = (src: string): string =>
  src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
const stripJsComments = (src: string): string =>
  src.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

const EDIT_MENU = read('../src/components/js/utils/httpEditMenu.ts')
const USE_EDITOR = read('../src/components/js/useHttpEditor.ts')

// ───────────────────────── A. 命令语义（注入假 CodeMirror） ─────────────────────────

/** 极简假 CM：记录调用，便于断言"菜单动作 == 快捷键命令" */
function fakeCm(opts: { sel?: string; value?: string; undo?: number } = {}) {
  const calls: string[] = []
  const replaced: string[] = []
  return {
    calls,
    replaced,
    cm: {
      getValue: () => opts.value ?? '',
      getSelection: () => opts.sel ?? '',
      somethingSelected: () => !!(opts.sel && opts.sel.length),
      replaceSelection: (t: string) => { replaced.push(t) },
      replaceRange: () => { /* 未用 */ },
      execCommand: (c: string) => { calls.push(c) },
      focus: () => { calls.push('focus') },
      historySize: () => ({ undo: opts.undo ?? 0, redo: 0 }),
    },
  }
}

/** 临时替换 navigator.clipboard（Node 下默认没有；用完恢复） */
async function withClipboard<T>(board: { readText?: () => Promise<string>; writeText?: (s: string) => Promise<void> }, fn: () => Promise<T>): Promise<T> {
  const desc = Object.getOwnPropertyDescriptor(globalThis, 'navigator')
  Object.defineProperty(globalThis, 'navigator', {
    value: { clipboard: board }, configurable: true, writable: true,
  })
  try {
    return await fn()
  } finally {
    if (desc) Object.defineProperty(globalThis, 'navigator', desc)
    else delete (globalThis as any).navigator
  }
}

test('动作顺序 = 用户列举的顺序（撤销 → 剪切·复制·粘贴 → 全选）', () => {
  assert.deepEqual(EDIT_ACTION_ORDER, ['undo', 'cut', 'copy', 'paste', 'selectAll'])
})

test('快捷键是 Windows 口径且与 CodeMirror 原生按键一致（不进语言包）', () => {
  assert.deepEqual(EDIT_KEYS, {
    undo: 'Ctrl+Z', cut: 'Ctrl+X', copy: 'Ctrl+C', paste: 'Ctrl+V', selectAll: 'Ctrl+A',
  })
  assert.ok(!Object.values(EDIT_KEYS).some((k) => k.includes('Cmd+')), '一律 Windows 口径')
  // 文案键必须都在语言包里（本特性**不新增**语言键）
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  for (const key of Object.values(EDIT_LABEL_KEY)) {
    const path = key.split('.')
    assert.equal(typeof cn[path[0]]?.[path[1]], 'string', `cn 缺键 ${key}`)
    assert.equal(typeof en[path[0]]?.[path[1]], 'string', `en 缺键 ${key}`)
  }
  // 快捷键字符串不得出现在语言包里（是按键标识，不是自然语言）
  for (const k of Object.values(EDIT_KEYS)) {
    assert.ok(!JSON.stringify(cn).includes(k), `cn 语言包不得包含 ${k}`)
    assert.ok(!JSON.stringify(en).includes(k), `en 语言包不得包含 ${k}`)
  }
})

test('撤销/删除/全选 = CodeMirror 自带命令（与 Ctrl+Z / Delete / Ctrl+A 同一条）', () => {
  const a = fakeCm(); editUndo(a.cm as any)
  assert.ok(a.calls.includes('undo'), '撤销必须走 CM 的 undo 命令')
  const b = fakeCm(); editDelete(b.cm as any)
  assert.ok(b.calls.includes('delCharAfter'), '删除必须走 CM 的 delCharAfter 命令')
  const c = fakeCm(); editSelectAll(c.cm as any)
  assert.ok(c.calls.includes('selectAll'), '全选必须走 CM 的 selectAll 命令')
  // 源码级再钉一次（防止有人把实现换成自己写的近似版）
  assert.match(EDIT_MENU, /cm\.execCommand\('undo'\)/)
  assert.match(EDIT_MENU, /cm\.execCommand\('delCharAfter'\)/)
  assert.match(EDIT_MENU, /cm\.execCommand\('selectAll'\)/)
})

test('粘贴：读剪贴板 → CRLF 归一化 → replaceSelection；且**不得**用 execCommand("paste")', async () => {
  const f = fakeCm()
  const ok = await withClipboard({ readText: async () => 'POST /a HTTP/1.1\r\nHost: x\r\n\r\nbody' }, () => editPaste(f.cm as any))
  assert.equal(ok, true)
  assert.deepEqual(f.replaced, ['POST /a HTTP/1.1\nHost: x\n\nbody'], '粘贴必须把 CRLF 归一化成 LF')
  // 反向：源码里不得出现恒被拒绝的 execCommand('paste')（注释里解释原因不算）
  assert.ok(!stripJsComments(EDIT_MENU).includes("execCommand('paste')"),
    'execCommand("paste") 在网页里恒被拒绝，不得写入实现')
})

test('剪切：先写剪贴板再删选区（写失败则一个字符都不删）', async () => {
  const sent: string[] = []
  const f = fakeCm({ sel: 'abc' })
  const ok = await withClipboard({ writeText: async (s) => { sent.push(s) } }, () => editCut(f.cm as any))
  assert.equal(ok, true)
  assert.deepEqual(sent, ['abc'], '剪贴板应拿到选中文本')
  assert.deepEqual(f.replaced, [''], '随后才删除选区')

  const g = fakeCm({ sel: 'abc' })
  const bad = await withClipboard({ writeText: async () => { throw new Error('denied') } }, () => editCut(g.cm as any))
  assert.equal(bad, false, '写剪贴板失败必须返回 false')
  assert.deepEqual(g.replaced, [], '写失败时不得删除内容（否则剪贴板与文档都不剩）')
})

test('复制：有选区复制选区；无选区复制全文（可按 CRLF 口径输出整包）', async () => {
  const sent: string[] = []
  const f = fakeCm({ sel: 'partial', value: 'a\nb' })
  await withClipboard({ writeText: async (s) => { sent.push(s) } }, () => editCopy(f.cm as any))
  assert.deepEqual(sent, ['partial'])

  const sent2: string[] = []
  const g = fakeCm({ value: 'a\nb' })
  await withClipboard({ writeText: async (s) => { sent2.push(s) } }, () => editCopy(g.cm as any))
  assert.deepEqual(sent2, ['a\nb'], '无选区时复制全文（保持编辑器口径）')

  const sent3: string[] = []
  const h = fakeCm({ value: 'a\nb' })
  await withClipboard({ writeText: async (s) => { sent3.push(s) } }, () => editCopy(h.cm as any, { wholeAsCrlf: true }))
  assert.deepEqual(sent3, ['a\r\nb'], 'wholeAsCrlf 时整包按 CRLF 输出（粘到其它工具/重放端才对）')
})

test('LF/CRLF 归一化工具：CR 与 CRLF 都收敛为 LF；再转 CRLF 不重复换行', () => {
  assert.equal(toLfEdit('a\r\nb\rc\n'), 'a\nb\nc\n')
  assert.equal(toCrlfEdit('a\nb'), 'a\r\nb')
  assert.equal(toCrlfEdit('a\r\nb'), 'a\r\nb', '已经 CRLF 的不得变成 CRCRLF')
})

// ───────────────────────── B. 菜单项 enabled/disabled 口径 ─────────────────────────

test('可写编辑器 + 有撤销栈：五项全可用（剪切需有选区）', () => {
  const f = fakeCm({ sel: 'x', value: 'x', undo: 1 })
  const items = buildEditMenuItems(f.cm as any, (k) => k, { canUndo: true })
  assert.deepEqual(items.map((i) => i.key), EDIT_ACTION_ORDER)
  assert.deepEqual(items.map((i) => i.keys), ['Ctrl+Z', 'Ctrl+X', 'Ctrl+C', 'Ctrl+V', 'Ctrl+A'])
  assert.ok(items.every((i) => !i.disabled), '有选区 + 可撤销 ⇒ 全可用')
  // 分组：撤销 │ 剪切·复制·粘贴 │ 全选
  assert.deepEqual(items.map((i) => i.dividerBefore), [false, true, false, false, true])
})

test('只读编辑器（响应框）：撤销/剪切/粘贴置灰，复制/全选照常可用', () => {
  const f = fakeCm({ sel: 'x', value: 'x', undo: 3 })
  const items = buildEditMenuItems(f.cm as any, (k) => k, { readonly: true, canUndo: true })
  const byKey = Object.fromEntries(items.map((i) => [i.key, i.disabled]))
  assert.equal(byKey.undo, true, '只读 ⇒ 撤销置灰')
  assert.equal(byKey.cut, true, '只读 ⇒ 剪切置灰')
  assert.equal(byKey.paste, true, '只读 ⇒ 粘贴置灰')
  assert.equal(byKey.copy, false, '只读也要能复制')
  assert.equal(byKey.selectAll, false, '只读也要能全选')
})

test('无选区 ⇒ 剪切置灰；无撤销栈 ⇒ 撤销置灰（避免"点了没反应"）', () => {
  const noSel = fakeCm({ value: 'abc', undo: 5 })
  const a = Object.fromEntries(buildEditMenuItems(noSel.cm as any, (k) => k, { canUndo: true }).map((i) => [i.key, i.disabled]))
  assert.equal(a.cut, true, '没有选区时剪切无意义 ⇒ 置灰')
  assert.equal(a.copy, false, '没有选区时复制整包 ⇒ 可用')

  const noUndo = fakeCm({ value: 'abc', undo: 0 })
  const b = Object.fromEntries(buildEditMenuItems(noUndo.cm as any, (k) => k, { canUndo: false }).map((i) => [i.key, i.disabled]))
  assert.equal(b.undo, true, '撤销栈为空 ⇒ 撤销置灰')
})

test('编辑器实例缺失（未创建/已销毁）：所有项一律置灰，不抛错', () => {
  const items = buildEditMenuItems(null, (k) => k)
  assert.equal(items.length, 5)
  assert.ok(items.every((i) => i.disabled), '没有编辑器实例时不得给出"可点"的假象')
})

test('每项都带图标（图标键在图标表里真实存在）', () => {
  const f = fakeCm()
  const items = buildEditMenuItems(f.cm as any, (k) => k)
  const iconsTs = read('../src/components/js/utils/bruteForce/bruteCtxIcons.ts')
  for (const it of items) {
    assert.ok(it.iconSvg.length > 0, `${it.key} 缺少图标形状`)
    assert.ok(iconsTs.includes(`${it.icon}: `), `图标表里没有 ${it.icon}`)
  }
  assert.equal(EDIT_ICON_KEY.selectAll, 'selectall')
})

// ───────────────────────── C. 接线（源码级） ─────────────────────────

test('useHttpEditor：内置编辑菜单默认开启 + 右键挂在 CM wrapper 上 + 菜单容器 mousedown 防失焦', () => {
  assert.match(USE_EDITOR, /import \{[^}]*buildEditMenuItems[^}]*\} from '\.\/utils\/httpEditMenu\.ts'/,
    '必须复用唯一实现')
  assert.match(USE_EDITOR, /const menuOpt: any = \(options as any\)\.editMenu/, '选项名必须是 editMenu')
  assert.match(USE_EDITOR, /if \(menuOpt !== false\)[\s\S]{0,300}?getWrapperElement\(\)\.addEventListener\('contextmenu'/,
    '右键监听必须挂在 CodeMirror 的 wrapper 上（默认开启，除非显式 editMenu: false）')
  assert.match(USE_EDITOR, /box\.addEventListener\('mousedown', \(ev: Event\) => ev\.preventDefault\(\)\)/,
    '★ 菜单容器必须 mousedown preventDefault：否则点菜单先让编辑器失焦、选区消失，剪切/复制无效')
  assert.match(USE_EDITOR, /closeEditMenu\(\)[\s\S]{0,200}?editor\.toTextArea\(\)/, '销毁编辑器时必须关掉菜单（防止漏挂的菜单常驻）')
})

test('useHttpEditor：显式绑定撤销/重做/全选快捷键，且**不得**覆盖剪切/复制/粘贴（交给原生剪贴板）', () => {
  assert.match(USE_EDITOR, /'Ctrl-Z': \(cm: any\) => cm\.execCommand\('undo'\)/)
  assert.match(USE_EDITOR, /'Ctrl-A': \(cm: any\) => cm\.execCommand\('selectAll'\)/)
  assert.match(USE_EDITOR, /'Ctrl-Y': \(cm: any\) => cm\.execCommand\('redo'\)/)
  const code = stripJsComments(USE_EDITOR)
  for (const bad of ["'Ctrl-C'", "'Ctrl-V'", "'Ctrl-X'"]) {
    assert.ok(!code.includes(bad), `不得覆盖 ${bad}（原生剪贴板更可靠；覆盖后反而可能破坏粘贴）`)
  }
})

/**
 * 取"含某唯一锚点的那一个起始标签"。
 * ★ 锚点必须**在文件里只出现一次**：HTTP_ScanUrl 里 `class="context-menu"` 有两处
 *   （表格菜单 + 报文菜单），用它当锚点会切到错误的标签上 —— 于是这条断言会假绿/假红。
 *   （本工作区第 N 次踩"锚点不唯一"，见 CLAUDE.md 3.559/3.565/3.566/3.567。）
 */
function openingTagWith(src: string, needle: string, rel: string): string {
  const first = src.indexOf(needle)
  assert.ok(first > 0, `${rel} 找不到锚点 ${needle}`)
  assert.equal(src.indexOf(needle, first + 1), -1, `${rel} 的锚点 ${needle} 不唯一，断言会切到别的标签上`)
  const start = src.lastIndexOf('<', first)
  const end = src.indexOf('>', first)
  assert.ok(start >= 0 && end > first, `${rel} 的 ${needle} 不在一个起始标签里`)
  return src.slice(start, end + 1)
}

test('有自己领域菜单的模块必须关掉内置菜单（否则同一右键会弹两张菜单）', () => {
  const owners = [
    ['src/components/subcomponent/BruteForce/BrutePacketTab.vue', 'class="bfp-ctx"'],
    ['src/components/subcomponent/Replay/ReplayHTTP.vue', 'class="ctx-menu"'],
    ['src/components/subcomponent/ScanResult/VulnDetailPanel.vue', 'class="vdp-ctx"'],
    ['src/components/subcomponent/VulnList/VulnTestConfig.vue', 'class="vtc-ctx"'],
    ['src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', 'ref="editorCtxMenuEl"'],
    ['src/components/subcomponent/NewWebTask/InterceptTab.vue', 'class="intercept-ctx-menu"'],
    ['src/components/subcomponent/Hook/HookTrafficList.vue', 'class="hook-context-menu"'],
  ] as const
  for (const [rel, needle] of owners) {
    const src = read('../' + rel)
    // ★ 强不变量：**该文件里每一个报文编辑器**都必须显式关掉内置菜单。
    //   （只断言"至少 N 处"太松：VulnDetailPanel 有 8 处调用，漏关 1 处照样过 —— 反向注入实测踩到。）
    // 2026-10-21：测试验证改用通用 PacketEditor（组件内部用 useHttpEditor），
    // 因此把「useHttpEditor 调用」与「<PacketEditor> 实例」一起计数。
    const calls = (src.match(/useHttpEditor\(/g) || []).length
    const packetEditors = (src.match(/<PacketEditor/g) || []).length
    const offs = (src.match(/editMenu:\s*false|:edit-menu="false"/g) || []).length
    assert.ok(calls + packetEditors > 0, `${rel} 应至少有一处 useHttpEditor / PacketEditor`)
    assert.equal(offs, calls + packetEditors,
      `${rel} 有 ${calls + packetEditors} 处报文编辑器，但只有 ${offs} 处关了内置菜单 —— 漏关的那一处会与自己的领域菜单叠成两张`)
    // 该模块必须复用共享菜单项构造（而不是自己造一套）
    assert.ok(/buildEditMenuItems|EDIT_KEYS|editUndo|editCut|editCopy|editPaste|editSelectAll/.test(src),
      `${rel} 必须复用 js/utils/httpEditMenu.ts 的实现`)
    // 菜单容器必须防失焦
    const tag = openingTagWith(src, needle, rel)
    assert.ok(tag.includes('@mousedown.prevent'),
      `${rel} 的报文菜单起始标签必须带 @mousedown.prevent（否则剪切/复制"点了没反应"）`)
  }
})

test('无自带菜单的报文框必须**不要**关掉内置菜单（靠它拿到五项）', () => {
  for (const rel of [
    'src/components/subcomponent/NewWebTask/WS_ScanUrl.vue',
    'src/components/subcomponent/NewWebTask/SSE_ScanUrl.vue',
    'src/components/subcomponent/Replay/ReplaySSE.vue',
  ]) {
    const src = read('../' + rel)
    assert.ok(!/editMenu:\s*false/.test(src),
      `${rel} 没有自己的右键菜单 ⇒ 不得关掉内置菜单（否则该报文框一个右键菜单都没有）`)
  }
})

/**
 * 2026-11-01 用户实测闪退修复的护栏：
 *   现象：报文框右键后鼠标刚移向菜单，整单就消失。
 *   根因（两者叠加，浏览器 elementFromPoint 命中测试复现实锤）：
 *     ① 宿主菜单 `overflow:hidden` 把挂在行内、伸出菜单右缘的编解码二级浮层整段裁掉
 *        （不可见且不可命中——指针在浮层区域命中的是底下的页面内容）；
 *     ② 菜单根节点 `@mouseleave` 关整单——指针滑向菜单/浮层扫过边缘就全没了。
 *   修复：attachPacketCodecRows 强制宿主根节点 overflow:visible；四个用 @mouseleave 关单的
 *   宿主一律移除（外部点击 / Esc 关单，与 InterceptTab 同口径）。
 */
test('报文右键菜单根节点**不得**用 @mouseleave 关整单（2026-11-01 闪退修复）', () => {
  for (const [rel, needle] of [
    ['src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', 'ref="editorCtxMenuEl"'],
    ['src/components/subcomponent/Hook/HookTrafficList.vue', 'class="hook-context-menu"'],
    ['src/components/js/HexEditor.vue', 'class="hex-ctx-menu"'],
    ['src/components/subcomponent/ScanResult/ContextMenu.vue', 'class="context-menu"'],
  ] as const) {
    const tag = openingTagWith(stripHtmlComments(read('../' + rel)), needle, rel)
    assert.ok(!tag.includes('@mouseleave'),
      `${rel} 的菜单根节点不得 @mouseleave 关单（指针扫过边缘会把整单带走；改用外部点击/Esc 关闭）`)
  }
})

test('packetCodecMenu：挂载时必须强制宿主菜单 overflow:visible（防二级浮层被裁剪成不可命中）', () => {
  const src = read('../src/components/js/utils/packetCodecMenu.ts')
  assert.match(src, /export function attachPacketCodecRows[\s\S]{0,700}root\.style\.overflow = 'visible'/,
    '二级浮层挂在行内并伸出菜单右缘，宿主 overflow:hidden 会把它裁得不可见/不可命中')
})

test('useHttpEditor：scroll 关单必须排除菜单内部滚动（编解码二级浮层自带滚动条）', () => {
  const code = stripJsComments(USE_EDITOR)
  assert.match(code, /function onDocScroll\(e: Event\): void \{[\s\S]{0,300}ctxEl\.contains\(e\.target\)[\s\S]{0,80}return/,
    '捕获阶段的 scroll 会收到菜单内部滚动条的滚动，必须排除否则滚二级菜单整单被关')
  assert.ok(!code.includes("document.addEventListener('scroll', closeEditMenu, true)"),
    'scroll 不得直连 closeEditMenu（会误杀菜单内部滚动）')
})

test('爆破报文查看器：用内置菜单 + extras 承接「设为提取变量」，不再自建 resp-ctx 菜单', () => {
  const view = read('../src/components/subcomponent/BruteForce/BrutePacketView.vue')
  assert.match(view, /editMenu: \{[\s\S]{0,400}?extras: \(\) =>/, '响应区必须用内置菜单 + extras')
  assert.match(view, /key: 'brute-extract'/, 'extras 里要挂「设为提取变量」')
  assert.match(view, /emit\('resp-extract', sel\)/, '动作回调要把选区交给父级')
  assert.ok(!view.includes("wrap.addEventListener('contextmenu'"), '不得再自建右键监听（会与内置菜单叠成两张）')
  const tab = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
  assert.ok(tab.includes('@resp-extract="onRespExtract"'), '父级要接住 resp-extract')
  assert.ok(!tab.includes('respMenu'), '父级的 respMenu 应已移除（菜单已并入报文查看器）')
})

test('代码审计结果报文框（只读渲染视图）：复制/全选可用，撤销/剪切/粘贴置灰', () => {
  const src = read('../src/components/CodeAuditResultPanel.vue')
  assert.match(src, /import \{ EDIT_KEYS \} from '@\/components\/js\/utils\/httpEditMenu\.ts'/)
  const tag = openingTagWith(src, 'class="car-ctx"', 'CodeAuditResultPanel.vue')
  assert.ok(tag.includes('@mousedown.prevent'), 'car-ctx 必须防失焦')
  // 五项齐备，且撤销/剪切/粘贴 disabled=true、复制/全选 disabled=false
  for (const [key, disabled] of [['undo', 'true'], ['cut', 'true'], ['copy', 'false'], ['paste', 'true'], ['selectAll', 'false']] as const) {
    const re = new RegExp(`key: '${key}'[\\s\\S]{0,160}?disabled: ${disabled}`)
    assert.match(src, re, `${key} 的 disabled 口径不对（只读视图：撤销/剪切/粘贴置灰，复制/全选可用）`)
  }
  assert.match(src, /function pktCtxSelectAll\(\)[\s\S]{0,600}?selectAllTa\.value = text/,
    '全选必须把完整报文灌入离屏 textarea')
  assert.match(src, /selectAllTa\.select\(\)/,
    '全选必须选中完整报文（虚拟滚动 DOM 里只有可视行，选容器会静默漏内容）')
  assert.ok(!src.includes('selectNodeContents(el)'),
    '不得再只选可视 DOM 容器（会漏掉未渲染行）')
})

// ───────────────────────── D. 右键不得塌陷选区（2026-12-17 拦截页签事故） ─────────────────────────

/**
 * 事故现象：新建Web任务 > 拦截数据包，选中一段字符后点鼠标右键，选区变成未选中，
 * 右键菜单里的「编码/解码」不可用。
 * 根因（两层，必须同时堵住）：
 *   ① 拦截页签 openCtxMenu 无条件 `cm.setCursor(coordsChar(...))` —— setCursor 会把选区塌陷成光标；
 *   ② CodeMirror 默认 `resetSelectionOnContextMenu: true` —— 右键落点位于选区外时 CM 自己也会
 *      把选区收成光标（其他报文框同样中招）。
 * 修复：共享 `preparePacketContextMenu`（有选区保留、无选区才定位光标）+ useHttpEditor 统一
 *      关掉 `resetSelectionOnContextMenu`，所有报文框右键入口都接同一 helper。
 */
test('preparePacketContextMenu：有选区不移动光标（不得塌陷选区）；无选区才把光标移到右键处', () => {
  const calls: string[] = []
  const withSel: any = {
    somethingSelected: () => true,
    coordsChar: () => { calls.push('coordsChar'); return { line: 9, ch: 9 } },
    setCursor: () => { calls.push('setCursor') },
  }
  preparePacketContextMenu(withSel, { clientX: 10, clientY: 20 })
  assert.deepEqual(calls, [], '已有选区时绝不能 setCursor（会塌陷选区，编码/解码随即失效）')

  const noSelCalls: string[] = []
  const noSel: any = {
    somethingSelected: () => false,
    coordsChar: (pos: any) => { noSelCalls.push(`coordsChar:${pos.left},${pos.top}`); return { line: 3, ch: 4 } },
    setCursor: (pos: any) => { noSelCalls.push(`setCursor:${pos.line},${pos.ch}`) },
  }
  preparePacketContextMenu(noSel, { clientX: 10, clientY: 20 })
  assert.deepEqual(noSelCalls, ['coordsChar:10,20', 'setCursor:3,4'],
    '无选区时保留原行为：光标定位到右键位置（粘贴 / 在光标处插入文件仍落在用户右键处）')

  assert.doesNotThrow(() => preparePacketContextMenu(null, { clientX: 0, clientY: 0 }))
  assert.doesNotThrow(() => preparePacketContextMenu(undefined, { clientX: 0, clientY: 0 }))
})

test('useHttpEditor：CodeMirror 关掉 resetSelectionOnContextMenu，内置菜单右键先走共享选区 helper', () => {
  assert.match(USE_EDITOR, /resetSelectionOnContextMenu:\s*false/,
    '必须关掉 CM 默认的右键塌陷选区（否则右键落在选区外时选区仍会消失）')
  assert.match(USE_EDITOR, /getWrapperElement\(\)\.addEventListener\('contextmenu'[\s\S]{0,400}?preparePacketContextMenu\(editor, e\)/,
    '内置编辑菜单的 contextmenu 入口必须调用 preparePacketContextMenu（有选区保留、无选区定位）')
})

test('全部报文框右键入口统一走 preparePacketContextMenu，且拦截页签不得再无条件 setCursor', () => {
  const hosts: Array<[string, string]> = [
    ['../src/components/subcomponent/NewWebTask/InterceptTab.vue', '拦截数据包'],
    ['../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', '扫描URL'],
    ['../src/components/subcomponent/Replay/ReplayHTTP.vue', '数据包重放'],
    ['../src/components/subcomponent/Hook/HookTrafficList.vue', '全局Hook'],
    ['../src/components/subcomponent/ScanResult/VulnDetailPanel.vue', '扫描结果'],
    ['../src/components/subcomponent/VulnList/VulnTestConfig.vue', '测试验证'],
    ['../src/components/subcomponent/BruteForce/BrutePacketTab.vue', '爆破①数据包'],
  ]
  for (const [rel, name] of hosts) {
    const src = read(rel)
    assert.ok(src.includes('preparePacketContextMenu('), `${name} 的右键入口必须调用 preparePacketContextMenu`)
    assert.ok(!stripJsComments(src).includes('cm.setCursor(cm.coordsChar('),
      `${name} 不得在右键时无条件 setCursor(coordsChar(...))（会塌陷用户选区）`)
  }
  // 拦截页签是本次事故点：openCtxMenu 必须已换成共享 helper，不能是"自己写一份 if (!selected)"
  const intercept = read('../src/components/subcomponent/NewWebTask/InterceptTab.vue')
  assert.match(intercept, /function openCtxMenu[\s\S]{0,600}?preparePacketContextMenu\(cm, e\)/,
    '拦截页签 openCtxMenu 必须走共享 helper')
  // 右键菜单的可用性计算每次打开都要重算（computed 依赖 show，否则同侧再次打开读到上次缓存）
  assert.match(intercept, /const ctxHasSel = computed<boolean>\(\(\) => \{[\s\S]{0,120}?void ctxMenu\.show/,
    'ctxHasSel 需依赖 ctxMenu.show 以在每次打开时重算选区')
})

test('快捷键提示一律 Windows 口径（全仓不得出现 Cmd+ 的菜单提示）', () => {
  for (const rel of [
    'src/components/js/utils/httpEditMenu.ts',
    'src/components/subcomponent/BruteForce/BrutePacketTab.vue',
    'src/components/subcomponent/Replay/ReplayHTTP.vue',
    'src/components/subcomponent/ScanResult/VulnDetailPanel.vue',
    'src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue',
    'src/components/subcomponent/NewWebTask/InterceptTab.vue',
    'src/components/subcomponent/Hook/HookTrafficList.vue',
    'src/components/CodeAuditResultPanel.vue',
  ]) {
    assert.ok(!/Cmd\+/.test(stripJsComments(stripHtmlComments(read('../' + rel)))), `${rel} 不得出现 Cmd+ 口径`)
  }
})
