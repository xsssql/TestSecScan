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

test('接线②：报文按需显示且不与参数/结果堆叠（2026-12-27：切换按钮，无报文的行不出现按钮）', () => {
  // 报文编辑器：有报文才渲染
  assert.ok(/v-if="selectedCall\.ReqPacket" ref="callReqPktEd"/.test(panel), '请求报文框必须 v-if 条件渲染（非报文工具隐藏）')
  assert.ok(/v-if="selectedCall\.RespPacket" ref="callRespPktEd"/.test(panel), '响应报文框必须 v-if 条件渲染')
  // 切换按钮在「请求 / 响应」右侧（同一个 mcp-call-tabs 容器内），仅有报文的行才出现
  const tabs = panel.match(/<div class="mcp-call-tabs">[\s\S]*?<\/div>/)?.[0] || ''
  assert.ok(tabs.includes("$t('MCP.Panel.CallTabReq')") && tabs.includes("$t('MCP.Panel.CallReqPacketShort')"),
            '「请求报文」按钮必须在请求/响应 Tab 右侧（同一容器）')
  assert.ok(tabs.includes("$t('MCP.Panel.CallRespPacketShort')"), '必须有「响应报文」按钮')
  assert.ok(/v-if="selectedCall\.HasPackets \|\| selectedCall\.ReqPacket \|\| selectedCall\.RespPacket"[^>]*toggleCallView\('reqpkt'\)/.test(tabs),
            '请求报文按钮：仅有报文的行才显示（按 HasPackets 标记，不等详情回包），点击切换')
  // 同一时刻只显示一段：四段全部 v-show 互斥，不得再出现无条件渲染的堆叠块
  assert.ok(/v-show="callDetailView === 'main' && callDetailTab === 'req'"/.test(panel), '参数框只在主视图+请求 Tab 显示')
  assert.ok(/v-show="callDetailView === 'main' && callDetailTab === 'resp'"/.test(panel), '结果框只在主视图+响应 Tab 显示')
  assert.ok(/v-show="callDetailView === 'reqpkt'"/.test(panel) && /v-show="callDetailView === 'resppkt'"/.test(panel),
            '报文框必须由视图状态控制显隐')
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
  assert.ok(stripped.includes("if (outcome === 'denied')"), '结论列必须区分 denied（被拒，callOutcomeText 独立文案）')
  assert.ok(panel.includes('CallDenied'), 'denied 必须走语言键')
})

test('语言键：MCP.Panel 新键中英齐全', () => {
  const keys = ['CallDenied', 'CallPackets', 'CallHasPackets', 'CallReqPacket', 'CallRespPacket',
    'CallDetailLoading', 'PageSizeLabel', 'CallOk', 'CallError', 'CallTimeout', 'PageInfo',
    'CallName', 'CallTabReq', 'CallTabResp', 'FormatJson', 'MinifyJson', 'NotJson', 'SplitDragTip',
    // 2026-12-27：报文切换按钮 + 失败原因条
    'CallReqPacketShort', 'CallRespPacketShort', 'CallFailReason', 'CallFailHint', 'CallFailNoReason', 'CallNoPacket']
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
  assert.ok(stripped.includes("@click=\"switchCallTab('req')\""), '必须有请求 Tab')
  assert.ok(stripped.includes("@click=\"switchCallTab('resp')\""), '必须有响应 Tab')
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

// ─────────────── 2026-12-27 改版护栏（失败原因醒目展示 / 报文切换不堆叠） ───────────────

test('改版⑥（2026-12-27）：失败/被拒的行必须显示失败原因 + 处理建议，旧行无原因时明确提示', () => {
  assert.ok(/v-if="selectedCall\.Outcome && selectedCall\.Outcome !== 'ok'"[^>]*mcp-call-failbar/.test(panel),
            '非 ok 行必须渲染失败原因条')
  assert.ok(stripped.includes('function callFailOf('), '必须有失败原因解析（兼容 JSON-RPC error 与 isError 信封两种落库形态）')
  assert.ok(stripped.includes('err?.message || sc?.message || text'), '原因取值顺序：error.message → structuredContent.message → content[0].text')
  assert.ok(stripped.includes("err?.data?.hint || sc?.hint"), '处理建议取自 error.data.hint / structuredContent.hint')
  assert.ok(stripped.includes("t('MCP.Panel.CallFailNoReason')"), '修复前的旧行（ResultText 为空）必须明确提示未保存原因，不得留白')
  assert.ok(stripped.includes('function callRowTitle('), '失败行的 tooltip 必须带原因（不开详情也能定位）')
  assert.ok(panel.includes(':title="callRowTitle(c)"'), '行 tooltip 必须走 callRowTitle')
})

test('改版⑦（2026-12-27）：报文切换的状态流转——切 Tab / 换行回主视图，再点一次回主视图；报文视图禁用 JSON 按钮', () => {
  assert.ok(/function switchCallTab[\s\S]{0,200}callDetailView\.value = 'main'/.test(stripped), '切换请求/响应 Tab 必须回到主视图')
  assert.ok(/function toggleCallView[\s\S]{0,200}=== view \? 'main' : view/.test(stripped), '再点一次报文按钮必须回到主视图')
  assert.ok(/selectedCallId\.value = id;[\s\S]{0,160}callDetailView\.value = 'main'[\s\S]{0,160}const row = calls\.value\.find/.test(stripped), '换行时必须回到主视图')
  assert.ok(/:disabled="callDetailView !== 'main'" @click="formatCallJson\(true\)"/.test(panel), '报文视图下格式化按钮必须禁用（只处理参数/结果）')
})
