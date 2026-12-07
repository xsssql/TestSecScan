/**
 * nodeLog.test.ts —— GUI 侧日志收集应答护栏（2026-09-22 新增）
 *
 * 为什么必须有：这套逻辑决定"控制器能收到哪些日志""删的是不是同一份文件"，出错都是**静默**的：
 *   - 文件名不符合 `<端>-<种类>-<日期>.log` → 控制器永远收不到 GUI 的日志（不报错）；
 *   - 删除前不校验哈希 → 可能把"收集后又写过"的日志（尤其**当天**日志）误删。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, writeFileSync, existsSync, readFileSync, appendFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import crypto from 'node:crypto'
import {
  parseLogFileName,
  listGuiLogFiles,
  readGuiLogFiles,
  deleteGuiLogFiles,
  handleNodeLogCommand,
  CMD_LIST,
  CMD_READ,
  CMD_DELETE,
  CMD_LIST_RESULT,
  CMD_READ_RESULT,
  CMD_DELETE_RESULT,
  END_GUI,
} from '../electron/eleMain/nodeLog.ts'

function mkRoot(): string {
  const root = mkdtempSync(join(tmpdir(), 'guinodelog-'))
  return root
}
function writeLog(root: string, name: string, body: string): string {
  const dir = join(root, 'log')
  mkdirSync(dir, { recursive: true })
  const p = join(dir, name)
  writeFileSync(p, body)
  return p
}
function sha(body: string): string {
  return crypto.createHash('sha256').update(body).digest('hex')
}

test('文件名契约：只认 <端>-<种类>-<日期>.log（与 Go 侧 nodelog 同一口径）', () => {
  assert.deepEqual(parseLogFileName('gui-system-2026-09-22.log'), { end: 'gui', kind: 'system', date: '2026-09-22' })
  assert.deepEqual(parseLogFileName('gui-audit-2026-09-22.log'), { end: 'gui', kind: 'audit', date: '2026-09-22' })
  // 非约定文件不得被当成日志收走
  for (const bad of ['gui-2026-09-22.log', 'gui-system-2026-9-2.log', 'task-1.log', 'other-system-2026-09-22.log']) {
    assert.equal(parseLogFileName(bad), null, `${bad} 不应被识别为日志文件`)
  }
})

test('清单只枚举约定文件，并带大小（不算哈希，要轻）', () => {
  const root = mkRoot()
  writeLog(root, 'gui-system-2026-09-22.log', '[INFO ] a\n')
  writeLog(root, 'gui-audit-2026-09-22.log', '{}\n')
  writeLog(root, 'gui-2026-09-22.log', 'legacy\n')     // 旧命名，不认
  writeLog(root, 'restart-child.log', 'nope\n')        // 非日志，不认

  const files = listGuiLogFiles(root)
  assert.equal(files.length, 2)
  for (const f of files) {
    assert.equal(f.End, END_GUI)
    assert.ok(f.Size > 0, '大小应被填充')
    assert.equal(f.Sha256, undefined, '清单阶段不应算哈希')
  }
})

test('读取：带内容与 SHA-256，且**当天文件正被追加写时也能读全**', () => {
  const root = mkRoot()
  const body = '[INFO ] first\n'
  const p = writeLog(root, 'gui-system-2026-09-22.log', body)
  // 模拟"文件仍被追加写"：再写一行后读取，必须拿到当前全部内容
  appendFileSync(p, '[ERROR] second\n')
  const expected = readFileSync(p, 'utf8')

  const res = readGuiLogFiles(root, ['2026-09-22'])
  assert.equal(res.Files.length, 1)
  const got = Buffer.from(res.Files[0].Data, 'base64').toString('utf8')
  assert.equal(got, expected, '快照必须包含已写入的全部内容')
  assert.equal(res.Files[0].Sha256, sha(expected), '哈希必须与内容一致（控制器据此校验）')
})

test('读取：按日期/种类过滤', () => {
  const root = mkRoot()
  writeLog(root, 'gui-system-2026-09-21.log', 'a\n')
  writeLog(root, 'gui-system-2026-09-22.log', 'b\n')
  writeLog(root, 'gui-audit-2026-09-22.log', '{}\n')

  assert.equal(readGuiLogFiles(root, ['2026-09-22']).Files.length, 2)
  assert.equal(readGuiLogFiles(root, [], ['audit']).Files.length, 1)
  assert.equal(readGuiLogFiles(root, ['2026-09-21'], ['system']).Files.length, 1)
  assert.equal(readGuiLogFiles(root, ['2026-01-01']).Files.length, 0)
})

test('删除：**哈希一致才删**；收集后又写过的（含当天）一律不删', () => {
  const root = mkRoot()
  const body = 'stable\n'
  const p = writeLog(root, 'gui-system-2026-09-21.log', body)
  const todayPath = writeLog(root, 'gui-system-2026-09-22.log', 'today\n')

  const res = deleteGuiLogFiles(root, [
    { Name: 'gui-system-2026-09-21.log', Sha256: sha(body) },          // 一致 → 删
    { Name: 'gui-system-2026-09-22.log', Sha256: sha('stale-hash') },  // 不一致 → 不删
    { Name: 'gui-system-2026-09-20.log', Sha256: sha('whatever') },    // 不存在 → 跳过
  ])

  assert.deepEqual(res.Deleted, ['gui-system-2026-09-21.log'])
  assert.equal(existsSync(p), false, '哈希一致的文件应被删除')
  assert.equal(existsSync(todayPath), true, '哈希不一致的文件绝不能删')
  assert.ok(res.Skipped.includes('gui-system-2026-09-22.log'))
})

test('删除：哈希为空时不得删（防"控制器没给哈希"变成无条件删除）', () => {
  const root = mkRoot()
  const body = 'keep-me\n'
  const p = writeLog(root, 'gui-system-2026-09-21.log', body)
  const res = deleteGuiLogFiles(root, [{ Name: 'gui-system-2026-09-21.log', Sha256: '' }])
  assert.deepEqual(res.Deleted, [])
  assert.equal(existsSync(p), true)
})

test('指令处理：清单/读取/删除三种指令都会回包，且带回请求 ID', () => {
  const root = mkRoot()
  const body = 'x\n'
  writeLog(root, 'gui-system-2026-09-21.log', body)

  const sent: Array<{ cmd2: string; reqId: string; data: any }> = []
  const send = (cmd2: string, reqId: string, data: any): void => { sent.push({ cmd2, reqId, data }) }

  assert.equal(handleNodeLogCommand(root, CMD_LIST, {}, 'req-1', send), true)
  assert.equal(sent[0].cmd2, CMD_LIST_RESULT)
  assert.equal(sent[0].reqId, 'req-1', '请求 ID 必须原样带回（否则控制器无法关联应答）')
  assert.equal(sent[0].data.End, END_GUI)

  assert.equal(handleNodeLogCommand(root, CMD_READ, { Dates: ['2026-09-21'] }, 'req-2', send), true)
  assert.equal(sent[1].cmd2, CMD_READ_RESULT)
  assert.equal(sent[1].data.Files.length, 1)

  assert.equal(handleNodeLogCommand(root, CMD_DELETE, { Items: [{ Name: 'gui-system-2026-09-21.log', Sha256: sha(body) }] }, 'req-3', send), true)
  assert.equal(sent[2].cmd2, CMD_DELETE_RESULT)
  assert.deepEqual(sent[2].data.Deleted, ['gui-system-2026-09-21.log'])

  // 未知指令不处理（交回上层）
  assert.equal(handleNodeLogCommand(root, 'SomethingElse', {}, 'req-4', send), false)
  assert.equal(sent.length, 3)
})
