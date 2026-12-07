/**
 * hexAsciiSelection.test.ts —— HexEditor Decoded text 列选区同步护栏（2026-10-31）
 *
 * 用户反馈（POC模板列表 > 主机模版编辑 > 协议解析 > 探针实测 > 分步响应）：
 *   左侧 Hex 区拖选字节时，右侧 Decoded text 不跟踪高亮，且 ASCII 列不支持拖选，
 *   导致"想选 mysql 版本串，但不知道 16 进制该从哪选到哪"。
 *
 * 根因（组件自身）：ASCII 字符只绑定了 @click 单选，高亮类写死
 *   `hex-ascii-sel: selectionStart === offset`（只亮选区起点一个字符）；
 *   而 Hex 区走 getCellClass 按选区间数高亮。修复：ASCII 列高亮改按选区区间
 *   isOffsetSelected（与 Hex 区同口径，含 -1 防御），并补齐 mousedown/mouseenter/
 *   contextmenu 交互（拖选两列互通、右键菜单行为一致）；另加双击选词
 *   dblClickAscii（双击可打印字符选中整段连续字符串，如 5.7.26 / mysql_native_password）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const hexEditorVue = read('../src/components/js/HexEditor.vue')

test('Decoded text 高亮必须按选区区间，不得再只亮 selectionStart 单字符', () => {
  assert.match(hexEditorVue, /'hex-ascii-sel': isOffsetSelected\(row\.offset \+ bi\)/,
    'ASCII 高亮必须走选区区间判断')
  assert.doesNotMatch(hexEditorVue, /'hex-ascii-sel':\s*selectionStart === row\.offset \+ bi/,
    '不得回退为只亮起点单字符的旧写法')
})

test('isOffsetSelected 必须防御 -1 半初始化状态（否则无选区时全表高亮）', () => {
  const fn = hexEditorVue.match(/function isOffsetSelected\([\s\S]*?\n\}/)
  assert.ok(fn, '找不到 isOffsetSelected')
  assert.match(fn[0], /selectionStart\.value < 0 \|\| selectionEnd\.value < 0/,
    '任一端为 -1 必须返回 false')
})

test('ASCII 字符必须与 Hex 区同款拖选/右键交互', () => {
  const asciiSpan = hexEditorVue.match(/class="hex-ascii-char"[\s\S]*?>\{\{ byteToAscii\(byte\) \}\}<\/span>/)
  assert.ok(asciiSpan, '找不到 ASCII 字符模板')
  assert.match(asciiSpan[0], /@mousedown="onMouseDown\(row\.offset \+ bi, \$event\)"/, '必须支持按下起始拖选')
  assert.match(asciiSpan[0], /@mouseenter="onMouseEnter\(row\.offset \+ bi\)"/, '必须支持拖动扩展选区')
  assert.match(asciiSpan[0], /@contextmenu\.stop="onContextMenu\(\$event, row\.offset \+ bi\)"/,
    '右键必须带 offset（选区保护 + 菜单定位与 Hex 区一致）')
  assert.match(asciiSpan[0], /@click="clickCell\(row\.offset \+ bi, \$event\)"/, '单击保持单字节选中')
})

test('双击选词：dblClickAscii 必须限定可打印字符且双向扩展', () => {
  const fn = hexEditorVue.match(/function dblClickAscii\([\s\S]*?\n\}/)
  assert.ok(fn, '找不到 dblClickAscii')
  assert.match(hexEditorVue, /@dblclick="dblClickAscii\(row\.offset \+ bi\)"/, 'ASCII 字符必须绑定双击')
  assert.match(fn[0], /v >= 0x20 && v < 0x7f/, '必须限定可打印 ASCII（0x20-0x7e）')
  assert.match(fn[0], /printable\(byteArray\.value\[s - 1\]\)/, '必须向前扩展')
  assert.match(fn[0], /printable\(byteArray\.value\[e \+ 1\]\)/, '必须向后扩展')
  // 只改选区不做写操作：readonly 场景可用
  assert.doesNotMatch(fn[0], /emitChange|modifiedOffsets/, '双击选词不得产生写副作用')
})
