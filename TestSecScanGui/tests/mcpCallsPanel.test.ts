/**
 * mcpCallsPanel.test.ts —— MCP接口 > 历史调用 护栏（2026-11-08）
 *
 * ============================================================================
 * 用户报障与需求
 * ============================================================================
 * ① 历史调用没记录（根因之一：被拒调用/资源读取此前不落库——控制器侧已补齐，
 *    本文件锁 GUI 侧可判定的新口径）；
 * ② 显示字段太少（本次补：域/会话/报文标记列）；
 * ③ 需要分页（本次改常显 + 每页条数可选）；
 * ④ 点开历史行要看到实际收发的 HTTP 报文（calls.detail 懒加载 + 请求/响应报文块）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/mcpCallsPanel.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const SRC = (rel: string) => readFileSync(fileURLToPath(new URL('../src/' + rel, import.meta.url)), 'utf8')
const CN = JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/cn.json', import.meta.url)), 'utf8'))
const EN = JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/en.json', import.meta.url)), 'utf8'))

const panel = SRC('components/McpConfigPanel.vue')

test('接线①：详情懒加载必须走 calls.detail（列表不拉报文大列）', () => {
  assert.ok(panel.includes("sendMcp('calls.detail'"), '详情必须按 Id 懒加载 calls.detail')
  assert.ok(panel.includes('_detailLoaded'), '必须以已加载标记防重复拉取')
  assert.ok(panel.includes('callDetailLoading'), '必须有在途标记（加载中提示）')
})

test('接线②：详情区必须有请求/响应报文块，且无报文时隐藏（2026-11-10 改为底部面板 selectedCall 口径）', () => {
  assert.ok(/v-if="selectedCall\.ReqPacket"[\s\S]{0,200}CallReqPacket/.test(panel), '请求报文块必须 v-if 条件渲染（非报文工具隐藏）')
  assert.ok(/v-if="selectedCall\.RespPacket"[\s\S]{0,200}CallRespPacket/.test(panel), '响应报文块必须 v-if 条件渲染')
})

test('接线③：表格必须展示补齐字段（域/会话/报文标记）', () => {
  assert.ok(panel.includes('{{ c.Domain ||'), '工具列必须副行显示所属域')
  assert.ok(panel.includes('c.SessionId'), '主体列必须显示会话标识')
  assert.ok(panel.includes('CallHasPackets'), '必须有报文有无标记列')
})

test('接线④：分页必须常显 + 每页条数可选', () => {
  const pager = panel.match(/<div class="mcp-pager">[\s\S]{0,900}?<\/div>/)?.[0] || ''
  assert.ok(pager.length > 0, '分页块必须存在')
  assert.ok(!pager.includes('v-if="callTotal > callPageSize"'), '分页不得再按条数条件隐藏（常显让用户知道能翻页）')
  assert.ok(pager.includes('PageSizeLabel'), '必须提供每页条数选择')
  assert.ok(pager.includes('callPageSize = Number'), '切换每页条数必须重置到第 1 页重新拉取')
})

test('接线⑤：denied 结论必须有独立徽标（被拒调用现在会落库）', () => {
  assert.ok(panel.includes("c.Outcome === 'denied'"), '结论列必须区分 denied（被拒）')
  assert.ok(panel.includes('CallDenied'), 'denied 必须走语言键')
})

test('语言键：MCP.Panel 新键中英齐全', () => {
  const keys = ['CallDenied', 'CallPackets', 'CallHasPackets', 'CallReqPacket', 'CallRespPacket',
    'CallDetailLoading', 'PageSizeLabel', 'CallOk', 'CallError', 'CallTimeout', 'PageInfo',
    'CallName', 'CallTabReq', 'CallTabResp', 'FormatJson', 'MinifyJson', 'NotJson', 'SplitDragTip']
  for (const k of keys) {
    assert.ok(CN.MCP?.Panel?.[k], `cn.json 缺 MCP.Panel.${k}`)
    assert.ok(EN.MCP?.Panel?.[k], `en.json 缺 MCP.Panel.${k}`)
  }
})

// ─────────────── 2026-11-10 改版护栏（结论配色 / 名称列 / 底部双 Tab 详情 / JSON 处理 / 拖高） ───────────────

/** 剥注释（HTML + JS/CSS 行注释；护栏不被解释性注释误伤；等长空白替换保行号） */
const stripped = panel
  .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
  .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

test('改版①：结论徽章用固定配色 mcp-outcome-*，历史调用区不得残留 bootstrap bg-* 类', () => {
  assert.ok(stripped.includes("class=\"mcp-outcome\" :class=\"'mcp-outcome-' + (c.Outcome || 'error')\""),
            '结论徽章必须用 mcp-outcome-* 固定配色')
  assert.ok(!/bg-success|bg-danger|bg-secondary|bg-info/.test(stripped), '不得残留 bootstrap bg-* 徽章类（文字看不清的根因）')
  for (const cls of ['.mcp-outcome-ok', '.mcp-outcome-denied', '.mcp-outcome-timeout', '.mcp-outcome-error']) {
    assert.ok(panel.includes(cls), `CSS 缺少 ${cls}`)
  }
})

test('改版②：新增「名称」列（工具实际名称，Title 兜底 Description）', () => {
  assert.ok(stripped.includes("$t('MCP.Panel.CallName')"), '表头必须有名称列')
  assert.ok(stripped.includes('toolNameOf(c.Tool)'), '名称列必须走 toolNameOf 映射')
  assert.ok(stripped.includes('callToolNameMap = computed'), '必须有工具名映射表（来自工具页签元数据）')
  assert.ok(/x\.Title \|\| ''\)\.trim\(\) \|\| String\(x\.Description/.test(stripped), '映射取 Title 兜底 Description')
})

test('改版③：详情改为底部面板——分割条 + 请求/响应双 Tab + PacketEditor 高亮框（只读）', () => {
  assert.ok(stripped.includes('class="mcp-split-bar"'), '列表与详情之间必须有分割条')
  assert.ok(stripped.includes('@mousedown.prevent="startCallsSplitDrag"'), '分割条必须可拖动')
  assert.ok(stripped.includes("@click=\"callDetailTab = 'req'\""), '必须有请求 Tab')
  assert.ok(stripped.includes("@click=\"callDetailTab = 'resp'\""), '必须有响应 Tab')
  for (const ref of ['callArgsEd', 'callResEd', 'callReqPktEd', 'callRespPktEd']) {
    assert.ok(stripped.includes(`ref="${ref}"`), `缺少高亮框 ref=${ref}`)
  }
  assert.ok(panel.includes("import PacketEditor from '@/components/common/PacketEditor.vue'"),
            '详情必须复用通用高亮报文框组件')
  assert.ok(/ref="callArgsEd"[\s\S]{0,200}:readonly="true"/.test(panel), '参数框必须只读（快照展示）')
})

test('改版④：JSON 格式化/压缩双按钮 + 非 JSON 提示；编辑器装载走 whenReady + setValue', () => {
  assert.ok(stripped.includes('formatCallJson(true)') && stripped.includes('formatCallJson(false)'),
            '格式化与压缩必须是两个独立动作')
  assert.ok(stripped.includes("import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'"),
            '报文形态的 Body 处理必须与全站同口径')
  assert.ok(stripped.includes('MCP.Panel.NotJson'), '非 JSON 必须弹提示，不得静默失败')
  assert.ok(stripped.includes('callArgsEd.value.whenReady?.()'), '编辑器装载必须等编辑器就绪')
  assert.ok(stripped.includes('watch([selectedCallId,'), '换行/报文回包后必须自动装载编辑器')
})

test('改版⑤：拖动调高（向上拖增高 + 上下限 + 恢复指针）；列表重载后关闭详情面板', () => {
  assert.ok(stripped.includes('function startCallsSplitDrag'), '必须有拖拽调高实现')
  assert.ok(stripped.includes('startH + (startY - ev.clientY)'), '向上拖必须增高详情面板')
  assert.ok(stripped.includes('Math.min(maxH, Math.max(120,'), '高度必须有上下限钳制')
  assert.ok(stripped.includes('selectedCallId.value = null;'), '列表重载（翻页/搜索/删除）后必须关闭详情面板')
})
