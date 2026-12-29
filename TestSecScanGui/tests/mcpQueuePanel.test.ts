/**
 * mcpQueuePanel.test.ts —— MCP接口 > 认领队列 页签护栏（2026-12-27）
 *
 * 锁住《MCP认领队列设计方案》的 GUI 侧约定：
 *   1. 页签位置在「历史调用」右侧（tabs 数组顺序：calls → queue → access）；
 *   2. 全部数据走 mcpManage queue.* 动作（查询只读）；
 *   3. 过程时间线里带 CallLogId 的事件可打开报文（走 calls.detail）；
 *   4. 变更操作（取消 / 追加指令 / 清理 / 我来处理 / 释放）有二次确认；
 *   5. 收到控制器广播 McpQueueChanged + 可见时 15s 兜底轮询；
 *   6. 状态徽章固定配色 mcp-q-badge-*，不残留 bootstrap bg-*；
 *   7. 语言键 MCP.Panel.TabQueue 与 MCP.Panel.Queue.* 中英齐全。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const panel = readFileSync(fileURLToPath(new URL('../src/components/McpConfigPanel.vue', import.meta.url)), 'utf8')
const CN = JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/cn.json', import.meta.url)), 'utf8'))
const EN = JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/en.json', import.meta.url)), 'utf8'))
const taskList = readFileSync(fileURLToPath(new URL('../src/components/TaskList.vue', import.meta.url)), 'utf8')
const appVue = readFileSync(fileURLToPath(new URL('../src/App.vue', import.meta.url)), 'utf8')

/** 剥注释（HTML + JS 行注释；不被解释性注释误伤） */
const stripped = panel
  .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
  .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

const queueTemplate = (() => {
  const start = stripped.indexOf("tab === 'queue'")
  assert.ok(start > 0, '必须有 v-show="tab === \'queue\'" 的页签块')
  const end = stripped.indexOf('Tab：接入', start)
  return stripped.slice(start, end > 0 ? end : start + 40000)
})()
const queueScript = (() => {
  // 注释已剥：按函数定义定位脚本块起点，到 watch(tab 之前
  const start = stripped.indexOf('const qStats = ref<any>(')
  assert.ok(start > 0, '必须有认领队列脚本块（qStats 定义）')
  const end = stripped.indexOf('onMounted(() => {', start)
  return stripped.slice(start, end > 0 ? end : start + 40000)
})()

test('页签①：认领队列在历史调用右侧（tabs 顺序 calls → queue → access）', () => {
  const iCalls = stripped.indexOf("{ key: 'calls' as TabKey")
  const iQueue = stripped.indexOf("{ key: 'queue' as TabKey")
  const iAccess = stripped.indexOf("{ key: 'access' as TabKey")
  assert.ok(iCalls > 0 && iQueue > 0 && iAccess > 0, '三个页签条目都必须存在')
  assert.ok(iQueue > iCalls && iQueue < iAccess, 'queue 必须排在 calls 之后、access 之前')
  assert.ok(panel.includes("label: 'MCP.Panel.TabQueue'"), '页签标签必须走语言键')
})

test('页签②：数据全部走 mcpManage queue.* 动作', () => {
  for (const action of ['queue.stats', 'queue.task_groups', 'queue.list', 'queue.detail', 'queue.events', 'queue.messages']) {
    assert.ok(queueScript.includes(`sendMcp('${action}'`), `必须调用 ${action}`)
  }
  for (const action of ['queue.cancel', 'queue.requeue', 'queue.prioritize', 'queue.hint', 'queue.reenqueue', 'queue.purge', 'queue.export', 'queue.manual.claim', 'queue.manual.submit', 'queue.manual.release']) {
    assert.ok(queueScript.includes(`sendMcp('${action}'`), `必须调用 ${action}`)
  }
})

test('页签③：过程时间线带 CallLogId 的事件可打开报文（走 calls.detail）', () => {
  assert.ok(queueTemplate.includes('e.CallLogId'), '事件卡片必须使用 CallLogId')
  assert.ok(queueTemplate.includes("qOpenCallPacket(e.CallLogId)"), '必须能点开该调用的报文')
  assert.ok(queueScript.includes("sendMcp('calls.detail'"), '报文必须经 calls.detail 懒加载')
  assert.ok(queueTemplate.includes("$t('MCP.Panel.CallReqPacketShort')") && queueTemplate.includes("$t('MCP.Panel.CallRespPacketShort')"),
            '报文区必须复用 请求报文 / 响应报文 按钮文案')
})

test('页签④：变更操作有二次确认（取消 / 清理 / 我来处理 / 释放）', () => {
  for (const fn of ['qCancelSelected', 'qCancelOne', 'qPurgeOne', 'qManualClaim', 'qManualRelease']) {
    const m = queueScript.match(new RegExp(`async function ${fn}\\([^)]*\\)[^{]*\\{[\\s\\S]{0,400}`))
    assert.ok(m, `必须存在 ${fn}`)
    assert.ok(m![0].includes('$alert.confirm'), `${fn} 必须有二次确认`)
  }
})

test('页签⑤：实时刷新 —— 监听 McpQueueChanged 广播 + 可见时 15s 兜底轮询', () => {
  assert.ok(panel.includes("c2 === 'McpQueueChanged'"), '必须监听控制器广播 McpQueueChanged')
  assert.ok(panel.includes('onQueueChanged(data)'), '广播必须路由到 onQueueChanged')
  assert.ok(queueScript.includes('setInterval(guardVisible('), '轮询必须有可见性守卫（面板隐藏不拉）')
  assert.ok(/qStartPoll|15000/.test(queueScript) && queueScript.includes('15000'), '必须有 15000ms（15s）兜底轮询')
  assert.ok(/qStopPoll/.test(stripped), '离开页签/卸载必须停轮询')
})

test('页签⑥：状态徽章固定配色 mcp-q-badge-*，无 bootstrap bg-* 残留', () => {
  assert.ok(queueTemplate.includes("'mcp-q-badge-' + (j.DisplayStatus || j.Status)"), '行徽章必须用 mcp-q-badge-*')
  assert.ok(!/\bbg-(success|danger|warning|info|primary|secondary|light|dark)\b/.test(queueTemplate), '队列区不得有 bootstrap bg-* 类')
  assert.ok(queueTemplate.includes('qStatusText(j)'), '状态文案必须走 qStatusText')
})

test('语言键：MCP.Panel.TabQueue 与 MCP.Panel.Queue.* 中英齐全', () => {
  assert.ok(CN.MCP?.Panel?.TabQueue, 'cn.json 缺 MCP.Panel.TabQueue')
  assert.ok(EN.MCP?.Panel?.TabQueue, 'en.json 缺 MCP.Panel.TabQueue')
  const used = new Set<string>()
  const re = /MCP\.Panel\.Queue\.([A-Za-z0-9_-]+)/g
  for (const seg of [queueTemplate, queueScript]) {
    for (const m of seg.matchAll(re)) used.add(m[1])
  }
  assert.ok(used.size >= 100, `Queue 语言键应至少 100 个（实际 ${used.size}）`)
  for (const k of used) {
    assert.ok(CN.MCP?.Panel?.Queue?.[k], `cn.json 缺 MCP.Panel.Queue.${k}`)
    assert.ok(EN.MCP?.Panel?.Queue?.[k], `en.json 缺 MCP.Panel.Queue.${k}`)
  }
})

test('语言键：cn/en 的 Queue 键集合一致', () => {
  const a = Object.keys(CN.MCP?.Panel?.Queue || {}).sort()
  const b = Object.keys(EN.MCP?.Panel?.Queue || {}).sort()
  assert.deepEqual(a, b, 'cn/en 的 MCP.Panel.Queue 键集合必须一致')
})

test('深链接①：任务列表右键 → 查看 MCP 认领队列（emit viewMcpQueue + 菜单项 + 语言键）', () => {
  assert.ok(taskList.includes("'viewMcpQueue'"), 'TaskList 必须声明 viewMcpQueue emit')
  assert.ok(taskList.includes('@click="handleViewMcpQueue"'), '右键菜单必须有「查看 MCP 认领队列」入口')
  assert.ok(taskList.includes("emit('viewMcpQueue'"), 'handleViewMcpQueue 必须 emit 该任务')
  assert.ok(taskList.includes("$t('TaskList.Page.Menu.ViewMcpQueue')"), '菜单文案必须走语言键')
  assert.ok(CN.TaskList?.Page?.Menu?.ViewMcpQueue, 'cn.json 缺 TaskList.Page.Menu.ViewMcpQueue')
  assert.ok(EN.TaskList?.Page?.Menu?.ViewMcpQueue, 'en.json 缺 TaskList.Page.Menu.ViewMcpQueue')
})

test('深链接②：App.vue 接收 viewMcpQueue → 切到 MCP 面板并调用 openQueueForTask', () => {
  assert.ok(appVue.includes('@viewMcpQueue="handleViewMcpQueue"'), 'TaskList 必须绑定 viewMcpQueue 监听')
  assert.ok(appVue.includes('ref="mcpPanelRef"'), 'McpConfigPanel 必须带 ref 供深链接调用')
  assert.ok(appVue.includes('function handleViewMcpQueue'), '必须定义 handleViewMcpQueue')
  assert.ok(/handleViewMcpQueue[\s\S]{0,400}selectTab\(9000\)/.test(appVue), '深链接必须切到 tab 9000（MCP 接口）')
  assert.ok(appVue.includes('openQueueForTask'), '必须调用面板的 openQueueForTask(taskIde)')
})

test('深链接③：McpConfigPanel 暴露 openQueueForTask（切认领队列页签 + 按 TaskIde 筛选）', () => {
  assert.ok(panel.includes('defineExpose({ openQueueForTask })'), '面板必须 defineExpose openQueueForTask')
  const m = panel.match(/async function openQueueForTask\([^)]*\)[^{]*\{[\s\S]{0,600}/)
  assert.ok(m, '必须定义 openQueueForTask')
  assert.ok(m![0].includes('qFilterTask.value = String(taskIde'), '必须按 TaskIde 设为队列任务筛选')
  assert.ok(m![0].includes("switchTab('queue')"), '必须切到认领队列页签')
  assert.ok(m![0].includes('qLoadJobs(1)'), '必须按筛选重新拉队列列表')
})
