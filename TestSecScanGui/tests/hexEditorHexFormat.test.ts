/**
 * hexEditorHexFormat.test.ts —— HexEditor 输入格式嗅探 / 右键菜单定位护栏（2026-10-31）
 *
 * 用户反馈（POC模板列表 > 主机模版编辑 > 协议解析 > 探针实测）：
 *   1. 分步响应 Hex 框的 Decoded text 看不到 mysql 关键字和版本：节点回传的 rsp.Hex
 *      本身正确（78 字节 MySQL 握手包 = 156 个 hex 字符），但 HexEditor.parseRaw 的
 *      base64 嗅探把纯 hex 串误判成 base64——hex 字符集（0-9a-f）是 base64 字母表的
 *      子集，且字节数为偶数时 hex 串长度必是 4 的倍数。atob("4a0000000a35...") 解出
 *      117 字节乱码（E1 AD 34 D3 4D 34 ...），Decoded text 自然没有 mysql/版本。
 *      修复：HexEditor 新增 format prop；语义为 hex 的调用方显式传 format="hex"，
 *      parseRaw 跳过 base64 嗅探直接按 hex 解析（非法时按 latin1 展示）。
 *   2. Hex 框内右键菜单整体上偏 ~180px：菜单 position:fixed（坐标基准是视口），但
 *      防溢出判断拿容器 rect.height 当视口用——分步响应 Hex 框只有 170px 高，
 *      `y + 220 > rect.height` 几乎恒成立 → 菜单被固定 y -= 220。修复：改与
 *      window.innerWidth/innerHeight 钳制。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const hexEditorVue = read('../src/components/js/HexEditor.vue')
const panelVue = read('../src/components/subcomponent/VulnList/HostVulnConfigPanel.vue')

test('HexEditor 必须提供 format prop 且默认 auto（既有调用方行为不变）', () => {
  assert.match(hexEditorVue, /format: \{ type: String, default: 'auto' \}/,
    'format prop 缺失或默认值不是 auto')
})

test('parseRaw 的显式 hex 分支必须先于 base64 嗅探', () => {
  const forceHex = hexEditorVue.indexOf('if (forceHex)')
  const base64Sniff = hexEditorVue.indexOf('isBase64Loose(s)')
  assert.ok(forceHex >= 0, 'parseRaw 缺少 forceHex 分支')
  assert.ok(base64Sniff > forceHex, 'forceHex 分支必须排在 base64 嗅探之前')
  const branch = hexEditorVue.slice(forceHex, base64Sniff)
  assert.ok(!branch.includes('isBase64Loose'), '显式 hex 分支内不得再嗅探 base64（会重蹈误判）')
  // 非法 hex 串按 latin1 展示（手输杂文本的兜底）
  assert.match(branch, /parseHexString\(s\)/, '显式 hex 分支必须走 parseHexString')
})

test('format=hex 时不走 Worker（Worker 的 textToBytes 同样按 base64 优先嗅探）', () => {
  const branchStart = hexEditorVue.indexOf("props.format === 'hex'")
  assert.ok(branchStart >= 0, 'watch 缺少 format===hex 分流')
  const branchEnd = hexEditorVue.indexOf('text.length > 1024 * 1024', branchStart)
  assert.ok(branchEnd > branchStart, 'format===hex 分流必须在大文本 Worker 路径之前')
  const hexBranch = hexEditorVue.slice(branchStart, branchEnd)
  assert.ok(!hexBranch.includes('textToBytesInWorker'), '显式 hex 不得进 Worker 解析')
  assert.match(hexBranch, /parseRaw\(v, true\)/, '显式 hex 必须以 forceHex 走 parseRaw')
})

test('右键菜单防溢出必须按视口钳制，不得再按容器尺寸上跳', () => {
  const fn = hexEditorVue.match(/function onContextMenu\([\s\S]*?\n\}/)
  assert.ok(fn, '找不到 onContextMenu')
  assert.match(fn[0], /window\.innerWidth/, 'x 钳制必须与视口宽度比较')
  assert.match(fn[0], /window\.innerHeight/, 'y 钳制必须与视口高度比较')
  assert.doesNotMatch(fn[0], /rect\.(width|height)/, '不得再用容器 rect 尺寸当视口（170px 高的 Hex 框会让菜单恒上跳）')
  assert.doesNotMatch(fn[0], /console\.log/, '不得残留调试输出')
})

test('HostVulnConfigPanel 的全部 HexEditor 用法都必须显式 format="hex"', () => {
  const tags = panelVue.match(/<HexEditor\b[^>]*>/g) || []
  assert.ok(tags.length >= 5, `主机模板面板应有 5 处 HexEditor 用法（SendHex 编辑 + 分步响应 + 报文面板 3 处），实际 ${tags.length}`)
  for (const tag of tags) {
    assert.match(tag, /format="hex"/, `HexEditor 用法缺 format="hex"：${tag}`)
  }
  // 数据源仍是节点回传的 hex 串（Text/Hex 同源，节点侧无需改动）
  assert.match(panelVue, /:rawText="rsp\.Hex"/)
  assert.match(panelVue, /:rawText="st\.SendHex"/)
  assert.match(panelVue, /:rawText="hexPanel\.recv"/)
  assert.match(panelVue, /:rawText="hexPanel\.sent"/)
})
