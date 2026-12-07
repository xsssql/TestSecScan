/**
 * tests/smartThreadAdjust.test.ts —— 「智能调节线程」开关接线/字段镜像护栏（2026-10-21）
 *
 * 这条链路几乎全是「接线 + 字段镜像 + 文案」：少接一处、字段名不一致、默认值写反，
 * 都不会报错 —— 只会表现为「开关点了没效果」「升级后旧任务突然变成固定并发」。
 * 故用源码级护栏钉死：
 *   ① 控制器 / 扫描节点 / GUI 三端字段同名，且 Go 侧为 *bool（缺省=开启）；
 *   ② GUI 默认开启、编辑任务回显回退 true，开关位于「定时刷新Cookie」之前；
 *   ③ 关闭开关时节点不创建健康监测器（固定并发）；
 *   ④ 开启时保留降级 + 逐步恢复 + 挂起自动续扫链路；
 *   ⑤ 中英文文案齐备。
 *
 * 运行：node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/smartThreadAdjust.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

/** 剥注释后再做源码断言（等长空白替换，行号不漂）—— 防止注释让断言假绿 */
const stripComments = (src: string): string =>
  src
    .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

const tab4 = stripComments(read('../src/components/subcomponent/NewWebTask/TaskSettings4Tab.vue'))
const newWebTask = stripComments(read('../src/components/NewWebTask.vue'))
const guiType = read('../src/components/type/WebTaskType.ts')
const ctlTypeGo = stripComments(read('../../TestSecController/config/taskWebType.go'))
const nodeTypeGo = stripComments(read('../../TestSecScanClient/confType/TaskScan.go'))
const scanInitGo = stripComments(read('../../TestSecScanClient/scanVuln/scanInit.go'))
const taskHealthGo = stripComments(read('../../TestSecScanClient/scanVuln/taskHealth.go'))
const cn = JSON.parse(read('../GuiConfig/language/cn.json')) as any
const en = JSON.parse(read('../GuiConfig/language/en.json')) as any

test('字段三端同名：控制器 / 扫描节点为 *bool，GUI 为可选 boolean', () => {
  assert.match(ctlTypeGo, /SmartThreadAdjust\s+\*bool\s+`json:"SmartThreadAdjust"/, '控制器字段缺失或不是 *bool')
  assert.match(nodeTypeGo, /SmartThreadAdjust\s+\*bool\s+`json:"SmartThreadAdjust"/, '扫描节点字段缺失或不是 *bool')
  assert.match(ctlTypeGo, /func \(t \*NewWebScanTaskConfig\) SmartThreadAdjustEnabled\(\) bool/,
    '控制器缺少 SmartThreadAdjustEnabled（缺省=开启的唯一判定入口）')
  assert.match(nodeTypeGo, /func \(t \*NewWebScanTaskConfig\) SmartThreadAdjustEnabled\(\) bool/,
    '扫描节点缺少 SmartThreadAdjustEnabled')
  assert.match(guiType, /SmartThreadAdjust\?:\s*boolean/, 'GUI 类型缺字段（保存任务时会丢）')
})

test('GUI 默认开启、编辑任务回退开启、开关位于定时刷新Cookie之前', () => {
  assert.match(newWebTask, /SmartThreadAdjust:\s*true/, '新建任务默认值必须是开启')
  assert.match(newWebTask, /SmartThreadAdjust\s+as boolean\)\s*\?\?\s*true/,
    '编辑旧任务（JsonText 无字段）必须回退 true')
  assert.match(tab4, /v-model="smartThreadAdjust"/, '开关未绑定到任务配置字段')
  const iSwitch = tab4.indexOf('common.smartThreadAdjust')
  const iCookie = tab4.indexOf('common.autoRefreshCookie')
  assert.ok(iSwitch >= 0, '开关标签未使用 common.smartThreadAdjust')
  assert.ok(iCookie > iSwitch, '开关必须放在「定时刷新Cookie」之前（用户指定顺序）')
})

test('关闭开关 = 不创建健康监测器（固定并发）；开启 = 保留降级/恢复/续扫', () => {
  assert.match(scanInitGo, /SmartThreadAdjustDisabled:\s*!newTaskWebConf\.SmartThreadAdjustEnabled\(\)/,
    'scanInit 未把任务开关传给健康监测器')
  assert.match(taskHealthGo, /if opts\.SmartThreadAdjustDisabled\s*\{\s*return nil/,
    '关闭开关时必须返回 nil（固定并发，不降级/挂起）')
  assert.match(taskHealthGo, /recoveryHealthyRounds/, '缺少逐步恢复的连续正常轮数常量')
  assert.match(taskHealthGo, /recoverConcurrency/, '缺少并发回升入口')
  assert.match(taskHealthGo, /TaskHealth-06/, '回升日志键缺失')
  // 挂起后自动续扫：probeLoop 探测成功 → 执行时间段校验 → resume → 状态 2 上报
  assert.match(taskHealthGo, /if ok, _ := h\.probeRound\(h\.probes, 5\); ok \{[\s\S]{0,500}?autoResumeAllowed\(time\.Now\(\)\)[\s\S]{0,500}?h\.resume\(\)/,
    '挂起后探测成功必须先校验执行时间段再 resume（非执行时间段不允许扫描）')
  assert.match(taskHealthGo, /func \(h \*TaskHealth\) autoResumeAllowed/, '缺少挂起恢复的执行时间段判定')
})

test('中英文文案齐备', () => {
  assert.equal(typeof cn?.common?.smartThreadAdjust, 'string')
  assert.equal(typeof en?.common?.smartThreadAdjust, 'string')
  assert.equal(typeof cn?.TaskSettings4Tab?.HintSmartThreadAdjust, 'string')
  assert.equal(typeof en?.TaskSettings4Tab?.HintSmartThreadAdjust, 'string')
  assert.ok(!/[一-龥]/.test(en.TaskSettings4Tab.HintSmartThreadAdjust), '英文提示不得残留中文')
})
