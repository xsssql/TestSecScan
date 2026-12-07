/**
 * tests/componentSupervisor.test.ts —— 三端守护「状态回调」护栏（2026-10-08 新增）
 *
 * 由来（用户实测报障）：GUI 启动时界面上逐条列出
 *   控制器 / 可执行文件缺失 / Q:\…\TestSecScanGui\Controller\TestSecController.exe
 * 但 **gui-system 日志里查无此事**，设置页的「本地组件」状态也从不刷新。
 *
 * 根因：`supervisor.ts` 的 `emit()` 里写成 `this.opts.onStatus(this.statusMap())`。
 * `statusMap` 是 `Map`，加括号就是**对 Map 的函数调用** ⇒ TypeError，而它恰好在一个
 * `try { … } catch { /* 回调异常不影响守护 *\/ }` 里被**静默吞掉**：
 *   · onStatus **一次都没触发过** ⇒ 渲染层收不到 components:status 广播；
 *   · 组件失败（尤其"可执行文件缺失"）也就从没被写进日志。
 * 编译/构建/既有单测全绿 —— 失败被吞掉的写法天生没有反馈通道，只能靠护栏钉。
 *
 * 两条互补的断言：
 *   ① **行为**：emit 触发时回调必须收到"数组"（当前全部组件快照），而不是 Map / 不触发；
 *   ② **源码**：不得再出现 `onStatus(this.statusMap())` 这类把 Map 当函数调的写法
 *      （行为断言能覆盖实际路径，源码断言防止有人以别的形式写回去）。
 *
 * 运行：node --experimental-strip-types tests/componentSupervisor.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import { ComponentSupervisor, COMPONENT_ORDER } from '../electron/eleMain/components/supervisor.ts'
import type { ComponentStatus } from '../electron/eleMain/components/supervisor.ts'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')

function emptyRoot(): string {
  // 空目录 = 三端可执行文件都不在 ⇒ spawnOne 直接判 missing（不真的起进程）
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-sup-'))
}

test('emit 必须把「数组快照」交给 onStatus（此前传 Map 并抛 TypeError 被吞）', () => {
  const calls: ComponentStatus[][] = []
  const sup = new ComponentSupervisor(emptyRoot(), { onStatus: (s) => calls.push(s) })

  sup.restart('controller')

  assert.ok(calls.length >= 1, 'onStatus 一次都没被调用 —— 状态永远不会广播、也不会落日志')
  const last = calls[calls.length - 1]
  assert.ok(Array.isArray(last), `回调收到的应是数组（快照），实际是 ${Object.prototype.toString.call(last)}`)
  assert.equal(last.length, COMPONENT_ORDER.length, '快照应含全部三端')
  assert.deepEqual(last.map((s) => s.name), COMPONENT_ORDER, '快照顺序应与 COMPONENT_ORDER 一致')
})

test('可执行文件缺失时：状态为 failed/missing 且 detail 带完整路径（日志里要能看到"哪个文件"）', () => {
  const root = emptyRoot()
  const calls: ComponentStatus[][] = []
  const sup = new ComponentSupervisor(root, { onStatus: (s) => calls.push(s) })

  sup.restart('controller')

  const cur = sup.statuses().find((s) => s.name === 'controller')
  assert.ok(cur, '应能取到 controller 状态')
  assert.equal(cur.state, 'failed', '缺可执行文件应直接进 failed（不再空转退避）')
  assert.equal(cur.lastError, 'missing', '失败原因应为 missing（界面文案=可执行文件缺失）')
  assert.ok(cur.detail && cur.detail.includes('TestSecController'), `detail 应是可执行文件路径，实际 ${cur.detail}`)
  assert.ok(cur.detail!.startsWith(root), 'detail 的路径应落在释放根之下')

  // 广播出去的那一份必须与 statuses() 同口径（否则界面与日志会各说各话）
  const last = calls[calls.length - 1]
  const fromCb = last.find((s) => s.name === 'controller')
  assert.equal(fromCb?.state, 'failed')
  assert.equal(fromCb?.lastError, 'missing')
})

test('广播的是快照副本：调用方改它不会污染守护内部状态', () => {
  const calls: ComponentStatus[][] = []
  const sup = new ComponentSupervisor(emptyRoot(), { onStatus: (s) => calls.push(s) })
  sup.restart('scanner')
  const snapshot = calls[calls.length - 1]
  snapshot[0].state = 'running' // 调用方（渲染层/IPC 序列化前）乱改
  const fresh = sup.statuses().find((s) => s.name === snapshot[0].name)
  assert.notEqual(fresh?.state, 'running', '快照必须是副本，改它不应影响守护内部状态')
})

test('源码级护栏：不得把 statusMap（Map）当函数调', () => {
  const src = fs.readFileSync(p('../electron/eleMain/components/supervisor.ts'), 'utf8')
  assert.ok(
    src.includes('onStatus(this.statuses())'),
    'emit() 必须用 statuses()（数组）喂 onStatus —— 改回别的形式会让状态广播/日志整体失效',
  )
  assert.ok(
    !/onStatus\(\s*this\.statusMap\s*\(\s*\)\s*\)/.test(src),
    'onStatus(this.statusMap()) 是"把 Map 当函数调"，抛错会被 catch 吞掉（本次事故形态）',
  )
})
