/**
 * taskLogGroup.test.ts —— 任务日志"按任务聚合"分组护栏（2026-09-22 新增）
 *
 * 为什么必须有：分组算错的方式都是**静默**的（组头次数/累计漏洞不对、组内顺序被打乱、
 * 分组后漏掉某些批次），用户在界面上只会觉得"数字对不上"。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  buildTaskLogRows,
  taskLogKey,
  taskVulnTotal,
  type TaskLogBatchRow,
} from '../src/components/js/utils/taskLogGroup.ts'

function batch(over: Partial<TaskLogBatchRow>): TaskLogBatchRow {
  return {
    TaskIde: 'task-a', TaskName: '任务A', ScanBatch: 'b1', BatchKey: '2026-09-22/task-a/b1',
    Date: '2026-09-22', StartTime: '2026-09-22 10:00:00', EndTime: '2026-09-22 10:05:00',
    Result: 'ok', VulnCritical: 1, VulnHigh: 2, VulnMedium: 3, VulnLow: 4,
    Ends: ['scan'], Nodes: ['scan-1'], RunCount: 1, FileNames: ['a.log'], Size: 100,
    ReportedAt: '2026-09-22 10:06:00',
    ...over,
  }
}

test('taskLogKey：优先用后端给的 BatchKey（下载时原样传回）', () => {
  assert.equal(taskLogKey(batch({})), '2026-09-22/task-a/b1')
  // 后端没给 BatchKey 时按约定拼
  assert.equal(taskLogKey(batch({ BatchKey: '', Date: '2026-09-22', TaskIde: 'task-x', ScanBatch: 'b9' })),
    '2026-09-22/task-x/b9')
})

test('taskVulnTotal：四个等级求和', () => {
  assert.equal(taskVulnTotal(batch({})), 10)
  assert.equal(taskVulnTotal({}), 0)
})

test('非分组模式：原样返回批次行（一行 = 一次扫描）', () => {
  const rows = buildTaskLogRows([batch({}), batch({ BatchKey: 'k2', ScanBatch: 'b2' })], false)
  assert.equal(rows.length, 2)
  assert.ok(!rows[0].__group, '非分组模式不应插入分组头')
})

test('分组模式：每个任务一个分组头，组内批次跟随其后且顺序不变', () => {
  const list = [
    batch({ TaskIde: 'task-a', ScanBatch: 'a2', BatchKey: 'k-a2', StartTime: '2026-09-22 12:00:00' }),
    batch({ TaskIde: 'task-a', ScanBatch: 'a1', BatchKey: 'k-a1', StartTime: '2026-09-22 10:00:00' }),
    batch({ TaskIde: 'task-b', TaskName: '任务B', ScanBatch: 'b1', BatchKey: 'k-b1' }),
  ]
  const rows = buildTaskLogRows(list, true)

  assert.equal(rows.length, 5, '2 个任务 → 2 个分组头 + 3 个批次行')
  assert.equal(rows[0].__group, true)
  assert.equal(rows[0].GroupTaskIde, 'task-a')
  assert.equal(rows[0].GroupCount, 2, '组头应显示该任务的批次数')
  // 组内顺序必须与传入一致（由近到远），不得被打乱
  assert.equal(rows[1].BatchKey, 'k-a2')
  assert.equal(rows[2].BatchKey, 'k-a1')
  assert.equal(rows[3].__group, true)
  assert.equal(rows[3].GroupTaskIde, 'task-b')
  assert.equal(rows[4].BatchKey, 'k-b1')
})

test('分组头：累计漏洞为组内各批次之和，最近时间为组内第一条', () => {
  const rows = buildTaskLogRows([
    batch({ BatchKey: 'k1', StartTime: '2026-09-22 12:00:00' }),
    batch({ BatchKey: 'k2', StartTime: '2026-09-22 10:00:00' }),
  ], true)
  assert.equal(rows[0].GroupVuln, 20, '两批次各 10 → 20')
  assert.equal(rows[0].GroupLatest, '2026-09-22 12:00:00')
})

test('分组头结果：组内任一批次失败 → 组头也标失败（不能只显示成功）', () => {
  const rows = buildTaskLogRows([
    batch({ BatchKey: 'k1', Result: 'ok' }),
    batch({ BatchKey: 'k2', Result: 'fail' }),
  ], true)
  assert.equal(rows[0].Result, 'fail')
})

test('分组模式：不丢批次（分组前后批次总数一致）', () => {
  const list = [
    batch({ TaskIde: 'task-a', BatchKey: 'k1' }),
    batch({ TaskIde: 'task-b', BatchKey: 'k2' }),
    batch({ TaskIde: 'task-a', BatchKey: 'k3' }),
  ]
  const rows = buildTaskLogRows(list, true)
  const batchRows = rows.filter(r => !r.__group)
  assert.equal(batchRows.length, list.length)
  assert.deepEqual(batchRows.map(r => r.BatchKey).sort(), ['k1', 'k2', 'k3'])
})
