/**
 * packetViewerVirtualization.test.ts —— 报文显示框只渲染可视区域（2026-10-21）
 *
 * 用户要求：GUI 里所有请求/响应高亮报文框都要像「数据包重放」一样只渲染视口附近的行，
 * 并且应该在组件层面封装，后续模块直接复用。
 *
 * 现状审计（本测试钉死）：
 *   · 扫描结果 / 爆破列表 / 全局 Hook / 扫描URL / 拦截 / 重放 → useHttpEditor（视口虚拟化）；
 *   · 测试验证 → 通用 PacketEditor 组件（内部 useHttpEditor + 统一 HlightHttpEditor.css）；
 *   · 代码审计结果 → VirtualPacketViewer（逐行 HTML 渲染的虚拟滚动）。
 * 另外钉死三点回归：
 *   1. VirtualPacketViewer 只渲染 visibleLineRange 内的行；
 *   2. 代码审计面板不得再 v-for 全量 curPacketLines / 预先合成 curPacketHtml；
 *   3. 测试验证不得把 CodeMirror 字号改回 12px（否则与重放 13px 观感不一致）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  buildLineStarts,
  getVirtualLine,
  visibleLineRange,
} from '../src/components/js/utils/virtualLines.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const packetEditor = read('../src/components/common/PacketEditor.vue')
const viewer = read('../src/components/common/VirtualPacketViewer.vue')
const codeViewer = read('../src/components/common/VirtualCodeViewer.vue')
const vulnTest = read('../src/components/subcomponent/VulnList/VulnTestConfig.vue')
const vulnTestCss = read('../src/components/css/VulnList/VulnTestConfig.css')
const audit = read('../src/components/CodeAuditResultPanel.vue')
const auditCss = read('../src/components/css/CodeAuditResultPanel.css')

test('虚拟行工具：行起点 / 按行切片（含 CRLF 与末尾空行）', () => {
  const text = 'a\nbb\r\nccc\n'
  const starts = buildLineStarts(text)
  assert.deepEqual(starts, [0, 2, 6, 10], '行起点必须按 \\n 切分，末尾换行保留空行')
  assert.equal(getVirtualLine(text, starts, 0), 'a')
  assert.equal(getVirtualLine(text, starts, 1), 'bb', '行尾 \\r 必须去掉')
  assert.equal(getVirtualLine(text, starts, 2), 'ccc')
  assert.equal(getVirtualLine(text, starts, 3), '', '末尾空行与 split 同口径')
  assert.equal(getVirtualLine(text, starts, 99), '', '越界返回空串')
})

test('虚拟行工具：只计算视口附近的行窗口', () => {
  assert.deepEqual(visibleLineRange(1000, 1000, 400, 20, 8), { start: 42, end: 78 })
  assert.deepEqual(visibleLineRange(10, 9999, 400, 20, 8), { start: 10, end: 10 }, '滚到底不得越界')
  assert.deepEqual(visibleLineRange(0, 0, 400, 20, 8), { start: 0, end: 0 }, '空内容不渲染行')
  assert.deepEqual(visibleLineRange(100, -50, 400, 20, 8), { start: 0, end: 36 }, '负滚动偏移钳到 0')
})

test('PacketEditor：组件层封装 useHttpEditor + 统一样式 + 生命周期', () => {
  assert.match(packetEditor, /useHttpEditor\(/, '必须复用共享编辑器内核')
  assert.match(packetEditor, /HlightHttpEditor\.css/, '必须统一引入报文高亮样式')
  assert.match(packetEditor, /defineExpose\(/, '必须暴露 setValue/getValue/getEditor 等 API')
  assert.match(packetEditor, /onBeforeUnmount\([\s\S]*?destroyEditor/, '卸载时必须销毁 CodeMirror')
  assert.match(packetEditor, /createEditor[\s\S]*?emit\('ready'\)/, '创建完成后必须发 ready')
  assert.match(packetEditor, /getReadonly:\s*\(\)\s*=>\s*api\.isReadonly\.value/, '必须暴露只读状态')
  assert.match(packetEditor, /autoCreate/, '必须支持 autoCreate（先拿 ref 再显式创建）')
})

test('测试验证：改用 PacketEditor，且不得再局部覆盖 CodeMirror 样式', () => {
  assert.match(vulnTest, /<PacketEditor/, '测试验证的请求/响应必须走通用组件')
  assert.doesNotMatch(vulnTest, /useHttpEditor\s*\(/, '不得再自行创建 useHttpEditor')
  assert.doesNotMatch(vulnTestCss, /vuln-pkt-wrapper\s+:deep\(\.CodeMirror\)/, '不得局部覆盖 CodeMirror 样式（与重放不一致）')
  assert.doesNotMatch(vulnTestCss, /font-family:\s*'JetBrains Mono'[\s\S]{0,80}font-size:\s*12px/, '不得把报文框字体改回 12px')
})

test('代码审计结果：请求/响应报文改虚拟滚动，不再全量 v-for / 预合成 HTML', () => {
  assert.match(audit, /<VirtualPacketViewer/, '报文框必须使用虚拟滚动查看器')
  assert.doesNotMatch(audit, /v-for="\(ln, i\) in curPacketLines"/, '不得再全量渲染报文行')
  assert.doesNotMatch(audit, /const curPacketHtml/, '不得再预合成整篇报文的 HTML')
  assert.doesNotMatch(audit, /const curPacketTokens/, '不得再整篇 tokenize 报文')
  assert.match(auditCss, /:deep\(\.car-pkt-line\)/, '子组件内部行样式必须用 :deep 命中')
})

test('VirtualPacketViewer：只渲染 visibleLineRange 窗口 + 总高度撑滚动条', () => {
  assert.match(viewer, /visibleLineRange\(/, '必须调用行窗口计算')
  assert.match(viewer, /v-for="row in rows"/, '必须只渲染窗口内的 rows')
  assert.match(viewer, /translateY\(\$\{offsetY\}px\)/, '必须用 translateY 平移渲染窗口')
  assert.match(viewer, /lineCount\.value \* rowHeight\.value/, '总高度必须由行数×行高撑起')
  assert.match(viewer, /MAX_HIGHLIGHT_LINE_CHARS/, '超长单行必须退回纯文本，避免单行正则卡主线程')
  assert.doesNotMatch(viewer, /v-for="\(ln, i\) in/, '不得全量渲染行')
})

test('覆盖审计：用户点名的报文框都有共享封装', () => {
  const modules: Record<string, string> = {
    '扫描结果': read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue'),
    '爆破列表': read('../src/components/subcomponent/BruteForce/BrutePacketView.vue'),
    '全局 Hook': read('../src/components/subcomponent/Hook/HookTrafficList.vue'),
    '数据包重放': read('../src/components/subcomponent/Replay/ReplayHTTP.vue'),
    '测试验证': vulnTest,
    '代码审计结果': audit,
  }
  for (const [name, src] of Object.entries(modules)) {
    assert.match(src, /useHttpEditor|PacketEditor|VirtualPacketViewer/, name + ' 必须使用共享报文框实现')
  }
  assert.match(modules['测试验证'], /PacketEditor/, '测试验证必须使用组件封装')
  assert.match(modules['代码审计结果'], /VirtualPacketViewer/, '代码审计结果必须使用虚拟滚动')
})

test('代码审计高亮代码块/污点代码：同样只渲染可视行', () => {
  assert.match(codeViewer, /visibleLineRange\(/, '代码查看器必须使用行窗口')
  assert.match(codeViewer, /v-for="row in rows"/, '必须只渲染窗口内的 rows')
  assert.match(codeViewer, /scrollToLine/, '必须支持按行号定位（虚拟滚动下 querySelector 找不到未渲染行）')
  assert.match(audit, /<VirtualCodeViewer/, '代码审计代码块必须使用虚拟滚动查看器')
  assert.doesNotMatch(audit, /v-for="\(ln, i\) in codeLines"/, '不得再全量渲染文件代码行')
  assert.doesNotMatch(audit, /v-for="\(ln, i\) in taintCodeLines"/, '不得再全量渲染污点代码行')
  assert.doesNotMatch(audit, /const taintCodeHtml/, '不得再预合成全部污点代码 HTML')
  assert.match(auditCss, /:deep\(\.car-codeline\)/, '子组件内部代码行样式必须用 :deep 命中')
  assert.match(auditCss, /:deep\(\.car-tp-codeline\)/, '子组件内部污点代码行样式必须用 :deep 命中')
})
