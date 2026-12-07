/**
 * fingerprintPanelWiring.test.ts —— 指纹识别面板接线护栏（2026-10-27）
 *
 * 用户反馈的一串问题与对应修复：
 *   ① 开始识别后结果区永远空白 → FingerTaskStartOK 未自动选中新任务，而结果推送按
 *      selectedTaskIde 合并（mergePushRows），不选中 = 结果被丢弃；
 *   ② 点开页签任务历史恒空 → 面板 v-show 常驻挂载，onMounted 发请求时 TCP 往往未连接；
 *      修复：active prop（切页重拉）+ onStatusChange（连接恢复重拉）；
 *   ③ 渲染崩溃 "Cannot read properties of undefined (reading 'main')" → group.chain.main
 *      无 ?. 防御，一处 undefined 中断整个组件更新（连带任务历史选中样式错乱）；
 *   ④ 识别结果与任务历史高度可调 → 中间拖拽条 + localStorage 持久化。
 * 节点/控制器侧的收尾保障（结束帧 defer、单目标硬超时、启动清死任务）是 Go 侧改动，
 * 本用例锁 GUI 接线形态防回归。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const panelVue = read('../src/components/Fingerprint/FingerprintPanel.vue')
const appVue = read('../src/App.vue')

test('开始识别：StartOK 必须自动选中新任务并拉详情（否则结果推送被 selectedTaskIde 过滤丢弃）', () => {
  const ok = panelVue.match(/case 'FingerTaskStartOK': \{[\s\S]*?\n      break/)
  assert.ok(ok, '找不到 FingerTaskStartOK 分支')
  assert.match(ok[0], /selectedTaskIde\.value = data\.TaskIde/, '必须自动选中新任务')
  assert.match(ok[0], /loadTaskDetail\(\)/, '必须立即拉一次任务详情占位')
  assert.match(ok[0], /loadTaskList\(1\)/, '必须刷新任务历史列表')
})

test('历史预加载：active 切页重拉 + TCP 恢复连接重拉（常驻挂载时 onMounted 早于 TCP 连接）', () => {
  assert.match(panelVue, /const props = defineProps\(\{\s*\n\s*active: \{ type: Boolean, default: true \},/,
      '必须有 active prop')
  assert.match(panelVue, /watch\(\(\) => props\.active, \(v: boolean\) => \{\s*\n\s*if \(!v\) return\s*\n\s*loadTaskList\(\)/,
      '面板变为可见时必须重拉任务历史')
  assert.match(panelVue, /unsubStatus = tcpBus\.onStatusChange\(/, '必须订阅 TCP 状态')
  assert.match(panelVue, /if \(st\?\.connected\) \{[\s\S]{0,120}loadTaskList\(\)/, '连接恢复时必须重拉')
  assert.match(appVue, /<FingerprintPanel :active="selectedTab === 8200"\/>/, 'App 必须传 active prop')
  assert.match(panelVue, /unsubStatus\?\.\(\)/, '卸载时必须取消状态订阅')
})

test('渲染防御：结果分组 ?. 全防御（一处 undefined 不得中断整个组件更新）', () => {
  assert.match(panelVue, /:main="group\.chain\?\.main \?\? \[\]"/, 'main 必须带 ?. 防御')
  assert.match(panelVue, /:badges="group\.chain\?\.badges \?\? \[\]"/, 'badges 必须带 ?. 防御')
  assert.match(panelVue, /group\.evidence\?\.length \?\? 0/, 'evidence 判空必须带 ?. 防御')
  assert.doesNotMatch(panelVue, /group\.chain\.main/, '不得残留无防御的 group.chain.main 访问')
})

test('高度可调：历史卡占比拖拽 + 持久化', () => {
  assert.match(panelVue, /:style="\{ flexBasis: taskHistoryPct \+ '%' \}"/, '历史卡必须绑定拖拽占比')
  assert.match(panelVue, /function startPanelDrag\(/, '缺少拖拽入口')
  assert.match(panelVue, /function endPanelDrag\(\): void \{[\s\S]*?savePanelHeights\(\)/, '拖拽结束必须落盘')
  assert.match(panelVue, /PANEL_HEIGHT_KEY = 'fingerprintTask\.historyPct\.v1'/, '占比必须 localStorage 持久化')
  assert.match(panelVue, /class="panel-drag-bar"/, '必须有拖拽条元素')
  assert.match(panelVue, /\$t\('Fingerprint\.Tip\.DragHeight'\)/, '拖拽条必须接语言键')
  assert.match(panelVue, /taskHistoryPct\.value = Math\.max\(15, Math\.min\(80, /, '占比必须钳制在 15%-80%')
})

test('结果分组遍历形态：resultGroups 必须是数组，模板不得直接 v-for 遍历 Map（2026-10-28 真机根因）', () => {
  // Vue 3 的 renderList 对 Map 走 Symbol.iterator 分支：`v-for="(group, domain) in map"`
  // 实际拿到的是 [key, value] 整个 entry 与**数字下标**——真机表现：结果区域名渲染成 "0"、
  // group.chain 为 undefined → 永远"暂无结果"（浏览器实测复现）。必须拍平成数组。
  assert.match(panelVue, /const resultGroups = computed\(\(\) => \{/, 'resultGroups 必须是 computed')
  assert.doesNotMatch(panelVue, /const out = new Map<string, \{ chain: ReturnType<typeof buildFingerChain>/,
      'resultGroups 不得返回 Map（v-for 遍历 Map 语义错误）')
  assert.match(panelVue, /out\.push\(\{ domain, chain, evidence \}\)/, '必须把域名显式写入数组元素')
  const templatePart = panelVue.split('<script setup')[0] // 只看模板区（注释里允许引用旧写法）
  assert.match(templatePart, /v-for="group in resultGroups" :key="group\.domain"/, '模板必须按数组遍历并显式渲染 group.domain')
  assert.doesNotMatch(templatePart, /v-for="\(group, domain\) in resultGroups"/, '不得再使用 Map 双参数遍历形态')
})

test('进度准确性：推送进度的只增不减 + 结尾与库对账 + 宽度钳制（2026-10-28 真机根因）', () => {
  // 根因：节点多目标完成帧由不同协程并发回传，控制器转发不保证顺序；乱序的旧中间帧
  // （Done=N-1）会把 GUI 行进度改回去 → "状态已完成、进度条不满"。
  // ① refreshTaskRow 必须用 Math.max 合并进度（与控制器 UpdateFingerTaskProgress 同口径）；
  // ② 结束帧必须无条件 loadTaskList（终态/进度以 DB 为准，且不再要求该任务被选中）；
  // ③ 进度条宽度必须钳制 0-100（Done>Total 的异常数据不得撑破条）。
  const rowFn = panelVue.match(/function refreshTaskRow\(batch: any\): void \{[\s\S]*?\n\}/)
  assert.ok(rowFn, '找不到 refreshTaskRow')
  assert.match(rowFn[0], /task\.DoneDomains = Math\.max\(/, '进度必须只增不减')
  assert.match(rowFn[0], /task\.TotalDomains = Math\.max\(/, '总数必须只增不减')
  const pushCase = panelVue.match(/case 'FingerTaskPush':[\s\S]*?break/)
  assert.ok(pushCase, '找不到 FingerTaskPush 分支')
  assert.match(pushCase[0], /if \(data\?\.TaskIde\) refreshTaskRow\(data\)/, '任务行必须按 TaskIde 更新，不依赖是否选中')
  assert.match(pushCase[0], /if \(data\?\.Finished\) loadTaskList\(\)/, '结束帧必须无条件与库对账')
  assert.match(panelVue, /function taskProgressPct\(task: any\): number \{[\s\S]*?Math\.min\(100,/, '进度宽度必须钳制到 100')
  assert.match(panelVue, /width: taskProgressPct\(task\) \+ '%'/, '模板必须走 taskProgressPct')
})

test('任务历史右键菜单：删除当前 / 清空任务历史（All=true 走控制器全量删除）', () => {
  assert.match(panelVue, /@contextmenu\.prevent="openTaskCtxMenu\(\$event, task\)"/, '任务行必须绑定右键菜单')
  assert.match(panelVue, /\$t\('Fingerprint\.Ctx\.DeleteTask'\)/, '菜单必须有「删除当前任务」')
  assert.match(panelVue, /\$t\('Fingerprint\.Ctx\.ClearTasks'\)/, '菜单必须有「清空任务历史」')
  assert.match(panelVue, /sendCmd\('FingerTaskDelete', \{ All: true \}\)/, '清空必须发 All=true（控制器全量删除，不止当前页）')
  assert.match(panelVue, /async function ctxClearTasks\(\): Promise<void> \{[\s\S]*?\$alert\.confirm\([\s\S]*?t\('Fingerprint\.Task\.ClearConfirm'\)/,
      '清空必须走 $alert.confirm 二次确认（不用原生 window.confirm）')
  assert.match(panelVue, /async function deleteTask\(task: any\): Promise<void> \{[\s\S]*?\$alert\.confirm\([\s\S]*?t\('Fingerprint\.Task\.DeleteConfirm'/,
      '删除当前必须走 $alert.confirm 二次确认（不用原生 window.confirm）')
})

test('发起识别紧凑化：标题/目标/开始识别同一行 + 控件一行（不占任务历史高度）', () => {
  assert.match(panelVue, /class="panel-card launch-card"/, '发起识别卡必须有紧凑容器 class')
  assert.match(panelVue, /class="launch-top"/, '标题/目标/按钮必须同处一行容器')
  assert.match(panelVue, /class="launch-controls"/, '节点/并发/超时/深度必须同处一行容器')
  assert.match(panelVue, /rows="2"/, '目标 URL 必须压缩为 2 行（可手动拉伸）')
  assert.match(panelVue, /\.launch-top \{ display: flex; align-items: flex-start; gap: 10px; \}/, 'launch-top 必须横向排列')
  assert.doesNotMatch(panelVue, /<label class="field-label">\s*\{\{ \$t\('Fingerprint\.Task\.Targets'\) \}\}/, '不得恢复「目标URL」独立 label 行')
})

test('版本显示：结果分组按技术证据提取版本并进链路（2026-10-28）', () => {
  assert.match(panelVue, /Version: extractTechVersion\(r\.Tech, evs\)/, 'resultGroups 必须为每个技术提取版本')
  assert.match(panelVue, /import \{[^}]*extractTechVersion[^}]*\} from '@\/components\/js\/fingerprint\/fingerprintChain'/, '必须从链路工具导入版本提取函数')
})
