/**
 * 爆破①数据包 报文编辑器右键菜单：图标 + 固定分组顺序 + 编辑类动作（2026-10-09，3.561）
 *
 * 用户需求（原话要点）：
 *   ① 「高亮数据包框」的右键菜单要补上 发送到重放模块 / 撤销 / 剪切 / 复制 / 粘贴 / 删除 / 清空数据包；
 *   ② 顺序固定为  设为变量 → 插入变量(提取) ── 设为载荷源 → Payload处理 ── 发送到重放模块 ── 撤销 ──
 *      剪切 → 复制 → 粘贴 ── 删除 ── 清空变量 → 清空数据包；
 *   ③ 整个菜单都要有好看的 SVG 图标、不要多余文字，并且支持快捷键。
 *
 * 本文件钉住的是**容易静默退化**的三类事实（都不会编译报错、只会"看起来没做"）：
 *   A. 顺序与分组 —— 菜单是 `computed` 出来的数组，重排/漏挂一项肉眼难查（还带 6 条分隔线）；
 *   B. 图标覆盖率 —— 少写一个 `icon:` 只是那一项没图标，没有任何报错；
 *   C. 快捷键的"键位提示"与"实际动作"必须同源，且键位字符串是**按键标识**、不得进语言包
 *      （进了语言包就会出现"英文界面把它当自然语言翻译掉"）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteCtxEditMenu.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

/**
 * 剥注释后再断言（**等长空白替换**，行号不变）。
 * 不剥的话，那条"讲清为什么不能用 execCommand('paste')"的注释本身就会被判成违规
 * ——等于逼人删掉唯一解释原因的文字（本工作区第 20.13 / 21 条同源教训）。
 */
const stripJsComments = (src: string): string =>
  src.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
const stripHtmlComments = (src: string): string =>
  src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))

const packetVue = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
/** 报文页签的**可执行代码**（模板 + 脚本，已剥注释）——"不得出现某写法"类断言一律用它 */
const packetCode = stripHtmlComments(stripJsComments(packetVue))
const ctxVue = read('../src/components/subcomponent/BruteForce/BruteCtxMenu.vue')
const iconsTs = read('../src/components/js/utils/bruteForce/bruteCtxIcons.ts')
/** 3.567：编辑类动作的**唯一实现**（撤销/剪切/复制/粘贴/全选/删除都在这里） */
const editMenuTs = read('../src/components/js/utils/httpEditMenu.ts')
const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
const en = JSON.parse(read('../GuiConfig/language/en.json'))

/** `editorCtxItems` 数组体（到下一个顶层声明为止） */
function ctxItemsBody(): string {
  const start = packetVue.indexOf('const editorCtxItems')
  assert.ok(start > 0, 'BrutePacketTab 应有 editorCtxItems 菜单树')
  const end = packetVue.indexOf('/** 通用菜单回调', start)
  assert.ok(end > start, '应能在 editorCtxItems 之后找到 onCtxPick 的注释锚点')
  return packetVue.slice(start, end)
}

/**
 * 顶层菜单项 key 序列。
 * ★ 只取**顶层**：嵌套 children 的 key 缩进更深（6 空格），顶层为 2~4 空格。
 *   用 `{2,4}` 精确锚定，避免把 `'newkind-' + k` / `'ref-' + v.ref` / `'proc-' + k` 混进来。
 */
function topLevelKeys(): string[] {
  const out: string[] = []
  for (const line of ctxItemsBody().split('\n')) {
    const m = /^ {2,4}(?:\{ )?key: '([A-Za-z0-9_-]+)',/.exec(line)
    if (m) out.push(m[1])
  }
  return out
}

/** 图标表里声明的图标键（对象字面量的 2 空格条目行） */
function declaredIcons(): string[] {
  const at = iconsTs.indexOf('export const CTX_ICON_SVG')
  assert.ok(at > 0, 'bruteCtxIcons.ts 应有 CTX_ICON_SVG')
  const end = iconsTs.indexOf('export function ctxIconSvg', at)
  const listed: string[] = []
  for (const line of iconsTs.slice(at, end).split('\n')) {
    const m = /^ {2}([A-Za-z][A-Za-z0-9]*): /.exec(line)
    if (m) listed.push(m[1])
  }
  return listed
}

/** 期望的顶层顺序（用户给定的分组与次序；div-N = 分隔线） */
const EXPECTED_ORDER = [
  'setvar', 'insertref',
  'div-1',
  'setsrc', 'addproc',
  'div-2',
  // 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：插在「发送到重放」之前并加分隔
  'formatjson',
  'div-jsonfmt',
  // 设置（2026-12-29）：发送设置（自动计算 Content-Length），子菜单挂在「发送到重放」之前
  'settings',
  'sendreplay',
  'div-3',
  'undo',
  'div-4',
  'cut', 'copy', 'paste', 'selectall',
  // 编码/解码 二级菜单（2026-10-31）：挂在标准编辑项之后（顶层只有一条分隔线，
  // 两个子树由 `...buildCodecCtxItems(...)` 数据驱动展开，不在此逐项罗列）
  'div-codec',
  'div-5',
  'del',
  'div-6',
  'clearvars', 'clearpacket',
]

const NON_DIVIDER = EXPECTED_ORDER.filter((k) => !k.startsWith('div-'))

test('菜单顶层顺序 = 用户指定的分组与次序（含 8 条分隔线）', () => {
  assert.deepEqual(topLevelKeys(), EXPECTED_ORDER)
})

test('8 条分隔线都是 divider: true（不是靠空格或空 label 假装分组）', () => {
  const divCount = [...ctxItemsBody().matchAll(/divider: true/g)].length
  assert.equal(divCount, 8, '分隔线数量应为 7 条分组线 + 编码/解码 1 条 = 8')
  // 分隔线只允许出现在 div-* 项上，且这些项不带 label/action（纯分组用途）
  const body = ctxItemsBody()
  for (const k of ['div-1', 'div-2', 'div-jsonfmt', 'div-3', 'div-4', 'div-codec', 'div-5', 'div-6']) {
    assert.ok(body.includes(`key: '${k}', divider: true`), `${k} 必须是内联的 { key, divider: true } 形态`)
  }
  // 编码/解码 子树必须是数据驱动展开（唯一事实源 packetCodecMenu.ts，不许在这里手抄清单）
  assert.ok(body.includes('...buildCodecCtxItems('), '编码/解码子树应来自 buildCodecCtxItems 展开')
  assert.ok(body.includes('packetCodecMenu.ts') || packetCode.includes('packetCodecMenu.ts'),
    'BrutePacketTab 应导入 packetCodecMenu.ts')
})

test('每一项都有 SVG 图标，且图标键都在图标表里真实存在（15 项 / 15 图标 / 无重复）', () => {
  const used = [...ctxItemsBody().matchAll(/icon: '([A-Za-z][A-Za-z0-9]*)'/g)].map((m) => m[1])
  assert.equal(used.length, NON_DIVIDER.length,
    `非分隔项 ${NON_DIVIDER.length} 个，但 icon 只写了 ${used.length} 个（少写的项」会静默没有图标）`)
  assert.equal(new Set(used).size, used.length, '图标不得重复使用（重复 ⇒ 必有某项漏写 icon）')
  const declared = declaredIcons()
  assert.deepEqual([...new Set(used)].sort(), [...declared].sort(),
    '菜单用到的图标集合 必须与 bruteCtxIcons.ts 声明的集合完全一致')
  assert.equal(declared.length, 15, '图标表应恰好 15 个图标（3.567 新增 selectall；2026-11-07 新增 formatjson；2026-12-29 新增 settings）')
})

test('BruteCtxMenu 渲染图标/快捷键/分隔线（v-html 注入内联形状 + 统一外壳属性）', () => {
  // 图标：外壳统一给 viewBox/stroke，形状走 v-html（内容来自静态常量，无用户输入）
  assert.match(ctxVue, /class="bcm-icon"[\s\S]{0,200}?v-html="iconOf\(it\)"/,
    '图标必须由统一的 <svg class="bcm-icon"> 外壳 + v-html 注入')
  assert.match(ctxVue, /import \{ ctxIconSvg \} from '@\/components\/js\/utils\/bruteForce\/bruteCtxIcons\.ts'/)
  assert.ok(ctxVue.includes('<div v-if="it.divider" class="bcm-div" role="separator"></div>'),
    '必须有 divider 渲染分支（class 用 bcm-div，不得复用 3.537 已撤回的 bcm-sep）')
  assert.match(ctxVue, /<span v-if="it\.keys" class="bcm-key">\{\{ it\.keys \}\}<\/span>/,
    '必须渲染行尾快捷键提示')
  // 子菜单箭头也换成 SVG（3.561 起菜单内不再有裸文字符号）
  assert.match(ctxVue, /class="bcm-arrow"[\s\S]{0,200}?<polyline points="9 5 16 12 9 19"\/>/,
    '子菜单箭头必须是 SVG 折线，不得再用字符 ›')
  assert.ok(!ctxVue.includes('>›<'), '不得保留裸字符箭头 ›')
})

test('快捷键提示与 CodeMirror 原生按键同源，且一律 Windows 口径（不得出现 Cmd+）', () => {
  const keys = [...ctxItemsBody().matchAll(/keys: '([^']+)'/g)].map((m) => m[1])
  assert.deepEqual(keys, ['Ctrl+Z', 'Ctrl+X', 'Ctrl+C', 'Ctrl+V', 'Ctrl+A', 'Delete'])
  assert.ok(!/Cmd\+/.test(packetVue), '快捷键提示只能是 Windows 口径（本产品不分发 macOS）')
  assert.ok(!/Cmd\+/.test(ctxVue), 'BruteCtxMenu 不得引入 Cmd+ 口径')
  assert.ok(!/Cmd\+/.test(editMenuTs), '共享编辑菜单模块不得引入 Cmd+ 口径')
})

test('撤销/删除/全选走 CodeMirror 自带命令；编辑动作**委托**给唯一实现；粘贴必须 LF 归一化', () => {
  const body = ctxItemsBody()
  assert.ok(body.includes("void ctxSendToReplay()"), '发送到重放模块必须真的挂上 action')
  // 3.567：本页签的编辑类动作**委托**给 `js/utils/httpEditMenu.ts` —— 全应用只有一份实现，
  // 从而"点菜单"与"按快捷键"必然同源（不再各写一份撤消栈/剪贴板逻辑）。
  // 导入行允许追加其它共享 helper（如 preparePacketContextMenu），但这六个编辑命令必须都在
  const editImp = /import \{([^}]*)\} from '@\/components\/js\/utils\/httpEditMenu\.ts'/.exec(packetVue)
  assert.ok(editImp, '必须从共享模块导入编辑命令')
  for (const name of ['editUndo', 'editCut', 'editCopy', 'editPaste', 'editSelectAll', 'editDelete']) {
    assert.ok(new RegExp(`\\b${name}\\b`).test(editImp[1]), `必须从共享模块导入编辑命令 ${name}`)
  }
  assert.match(packetVue, /function ctxUndo\(\)[\s\S]{0,200}?editUndo\(editor\)/)
  assert.match(packetVue, /function ctxDelete\(\)[\s\S]{0,200}?editDelete\(editor\)/)
  assert.match(packetVue, /function ctxPaste\(\)[\s\S]{0,200}?editPaste\(editor\)/)
  assert.match(packetVue, /function ctxSelectAll\(\)[\s\S]{0,200}?editSelectAll\(editor\)/)
  // 命令本体在共享模块里 —— 那里同时钉住"与快捷键同一条 CodeMirror 命令"
  assert.match(editMenuTs, /export function editUndo\([\s\S]{0,300}?cm\.execCommand\('undo'\)/)
  assert.match(editMenuTs, /export function editDelete\([\s\S]{0,300}?cm\.execCommand\('delCharAfter'\)/)
  assert.match(editMenuTs, /export function editSelectAll\([\s\S]{0,300}?cm\.execCommand\('selectAll'\)/)
  // 粘贴：网页里 execCommand('paste') 恒被拒绝 ⇒ 只能读剪贴板后插入；且插入前必须 LF 归一化
  assert.ok(!packetCode.includes("execCommand('paste')"), '不得使用恒被拒绝的 execCommand("paste")')
  assert.ok(!stripJsComments(editMenuTs).includes("execCommand('paste')"),
    '共享模块也不得使用 execCommand("paste")（注释里写明原因不算）')
  assert.match(editMenuTs, /export (?:async )?function editPaste\([\s\S]{0,700}?cm\.replaceSelection\(toLfEdit\(raw\)\)/,
    '粘贴前必须把剪贴板文本归一化成 LF（CRLF 会让 props 与编辑器反复不一致 ⇒ 触发 setValue 清空撤销栈）')
  // 清空数据包不得用 setValue（会 clearHistory，把撤销栈清零）——要用可撤销的 replaceRange
  const clearFn = /function ctxClearPacket\(\)[\s\S]*?\n}/.exec(packetVue)
  assert.ok(clearFn, '应有 ctxClearPacket 实现')
  assert.ok(!clearFn[0].includes('setValue('), '清空数据包不得用 setValue（会清掉撤销栈，让紧随其后的「撤销」失效）')
  assert.ok(clearFn[0].includes('replaceRange('), '清空数据包应走 replaceRange，保留可撤销性')
})

test('发送到重放模块：走既有通道 newTask:sendToReplayRaw + 切页签，且带 rawBase64 原始字节', () => {
  const fn = /function ctxSendToReplay\(\)[\s\S]*?\n}/.exec(packetVue)
  assert.ok(fn, '应有 ctxSendToReplay 实现')
  const s = fn[0]
  assert.ok(s.includes("eventBus.emit('newTask:sendToReplayRaw'"), '必须复用拦截面板/漏洞测试配置同一条事件通道')
  // 3.563：rawBase64 必须来自**重建后的原始字节**（二进制步骤），文本步骤才退回 UTF-8 文本。
  // textToBase64 走 TextEncoder(UTF-8) 会把 0x80-0xFF 逐字节改写 ⇒ 上传的文件到重放模块就废了。
  assert.ok(s.includes('rawBase64: rawB64'), '必须带 base64 原始字节（唯一真实数据，跨组件不损坏）')
  assert.ok(s.includes('bytesToBase64(bytes)'),
    '二进制步骤必须用原始字节编码（bytesToBase64），不得用 textToBase64（UTF-8 会改写 0x80-0xFF）')
  assert.ok(s.includes('props.stepBytes?.(props.activeStep)'),
    '原始字节必须从父组件的非响应式旁路表取（props.stepBytes），不得从编辑器文本反推')
  assert.ok(s.includes("new CustomEvent('ai-goto-replay')"), '发送后必须切到「数据包重放」页签')
  // 换行归一化：编辑器是 LF 口径，HTTP 上线路必须 CRLF —— 统一在 ctxPacketText 里做（复制/发送共用）
  const pkt = /function ctxPacketText\(\)[\s\S]*?\n}/.exec(packetVue)
  assert.ok(pkt, '应有 ctxPacketText（CRLF 口径的报文文本）')
  assert.ok(pkt[0].includes("replace(/\\n/g, '\\r\\n')"), 'ctxPacketText 必须把 LF 归一化为 CRLF')
  assert.ok(s.includes('ctxPacketText()'), '发送到重放必须用 CRLF 口径的报文')
})

test('菜单容器必须 @mousedown.prevent（否则点菜单先失焦，剪切/复制/删除作用不到选区）', () => {
  const at = packetVue.indexOf('class="bfp-ctx"')
  assert.ok(at > 0, '应有 .bfp-ctx 菜单容器')
  const tag = packetVue.slice(at, packetVue.indexOf('>', at))
  assert.ok(tag.includes('@mousedown.prevent'),
    '.bfp-ctx 的起始标签必须带 @mousedown.prevent（这不是可选项：丢了它，剪切/复制/删除会"点了没反应"）')
})

test('快捷键字符串不进语言包（是按键标识，不是自然语言）', () => {
  for (const s of ['Ctrl+Z', 'Ctrl+X', 'Ctrl+V', 'Ctrl+C']) {
    assert.ok(!JSON.stringify(cn).includes(s), `cn 语言包不得包含 ${s}`)
    assert.ok(!JSON.stringify(en).includes(s), `en 语言包不得包含 ${s}`)
  }
  // 而"文案"必须进语言包（否则英文界面显示中文）
  assert.equal(cn.Brute.Packet.Ctx.SendToReplay, '发送到重放模块')
  assert.equal(cn.Brute.Packet.Ctx.ClearPacket, '清空数据包')
  assert.equal(en.Brute.Packet.Ctx.SendToReplay, 'Send to Replay')
  assert.equal(en.Brute.Packet.Ctx.ClearPacket, 'Clear Packet')
  assert.ok(cn.Brute.Packet.Ctx.SendToReplayTip && en.Brute.Packet.Ctx.SendToReplayTip, '双语 tip 都要有')
})

test('回归：3.542 的「设为载荷源 = 载荷源下拉」不变；清空变量仍在清空数据包之前', () => {
  const order = topLevelKeys()
  assert.ok(order.indexOf('clearvars') > 0 && order.indexOf('clearvars') < order.indexOf('clearpacket'),
    '清空变量 必须排在 清空数据包 之前')
  const body = ctxItemsBody()
  assert.match(body, /children: PAYLOAD_KINDS\.map\(\(k\) => \(\{\s*key: 'newkind-' \+ k,\s*label: t\('Brute\.Kind\.' \+ k\),/,
    'setsrc 子菜单仍须 = PAYLOAD_KINDS 扁平映射（3.542 契约）')
})
