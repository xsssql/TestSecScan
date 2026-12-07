/**
 * tests/bootProgress.test.ts —— 启动进度映射单测（2026-10-04）
 *
 * 钉死 computeBootProgress 的语义：阶段推进只前进、终态判定、分布式跳过、
 * 失败态仍走完进度（FailHint）。运行：
 *   node --experimental-strip-types tests/bootProgress.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  computeBootProgress,
  finishBootProgress,
  isSettledState,
} from '../src/components/js/utils/bootProgress.ts'

const st = (name: string, state: any) => ({ name, state })

test('isSettledState: running/external/failed 为终态，其余不是', () => {
  assert.equal(isSettledState('running'), true)
  assert.equal(isSettledState('external'), true)
  assert.equal(isSettledState('failed'), true)
  assert.equal(isSettledState('idle'), false)
  assert.equal(isSettledState('starting'), false)
  assert.equal(isSettledState('backoff'), false)
  assert.equal(isSettledState(undefined), false)
})

test('释放未完成：停在 Release 阶段（0-10 区间）', () => {
  const p = computeBootProgress([], undefined, false)
  assert.equal(p.stage, 'Release')
  assert.ok(p.percent < 10)
  assert.equal(p.done, false)
})

test('分布式模式：跳过三端阶段，直接进入连接远程控制器', () => {
  const p = computeBootProgress([], 'distributed', true)
  assert.equal(p.stage, 'Distributed')
  assert.equal(p.percent, 90)
})

test('三端全部 running：进度 90 且 Ready 阶段', () => {
  const p = computeBootProgress(
    [st('controller', 'running'), st('scanner', 'running'), st('aiagent', 'running')],
    'single',
    true,
  )
  assert.equal(p.percent, 90)
  assert.equal(p.stage, 'Ready')
})

test('控制器 external（已有实例接管）视同就绪，继续推进', () => {
  const p = computeBootProgress(
    [st('controller', 'external'), st('scanner', 'starting'), st('aiagent', 'idle')],
    'single',
    true,
  )
  assert.equal(p.percent, 40) // 控制器已就绪，停在扫瞄节点阶段之前
  assert.equal(p.stage, 'Nodes')
})

test('有组件 failed：仍到 90（不卡启动画面），阶段为 FailHint', () => {
  const p = computeBootProgress(
    [st('controller', 'running'), st('scanner', 'failed'), st('aiagent', 'running')],
    'single',
    true,
  )
  assert.equal(p.percent, 90)
  assert.equal(p.stage, 'FailHint')
})

test('进度只增不减：传入更早的状态不会回退（由调用方对比，这里验证各自返回值）', () => {
  const early = computeBootProgress([st('controller', 'starting')], 'single', true)
  const later = computeBootProgress(
    [st('controller', 'running'), st('scanner', 'running'), st('aiagent', 'running')],
    'single',
    true,
  )
  assert.ok(later.percent >= early.percent)
})

test('finishBootProgress：100% Ready 且 done', () => {
  assert.deepEqual(finishBootProgress(), { percent: 100, stage: 'Ready', done: true })
})
