/**
 * logBuffer.test.ts —— 「日志信息」去重条目缓冲护栏（2026-09-22）
 *
 * 用户要求三条：
 *   1. **按消息内容做 key 去重**（同一条消息不刷屏）；
 *   2. **次数用胶囊标记**（界面渲染，见 ScanLog.vue 的 .log-count；这里测数据层的 count）；
 *   3. **最新的那条永远显示在最前面**（重复消息到达时要**移到最前**，不是原地更新）。
 * 另有上一轮的上限要求：**超过 256KB 截断到 128KB**。
 *
 * 为什么必须有护栏：这几条错了都是**静默**的 —— 去重键含时间就永远去不了重、
 * 重复时原地更新会让"最新在最前"失效、按 string.length 算上限会让内存涨到 3 倍。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  emptyLogBuffer,
  entryBytes,
  entriesToText,
  pushLogEntry,
  utf8Bytes,
  MESSAGE_LOG_MAX_BYTES,
  MESSAGE_LOG_KEEP_BYTES,
  type LogBufferState,
} from '../src/components/js/utils/logBuffer.ts'

/** 便捷：往状态里塞一条 */
function push(state: LogBufferState, text: string, tag = '', time = '2026-09-22 10:00:00', marker = ''): LogBufferState {
  return pushLogEntry(state, text, tag, time, marker)
}

test('上限常量：256KB 触发、截断到 128KB', () => {
  assert.equal(MESSAGE_LOG_MAX_BYTES, 256 * 1024)
  assert.equal(MESSAGE_LOG_KEEP_BYTES, 128 * 1024)
})

test('utf8Bytes：按 UTF-8 字节算（中文 3 字节、emoji 4 字节），不是 string.length', () => {
  assert.equal(utf8Bytes('abc'), 3)
  assert.equal(utf8Bytes('中文'), 6, '两个汉字 = 6 字节（string.length 只有 2）')
  assert.equal(utf8Bytes('😀'), 4, 'emoji 是 4 字节（string.length 为 2）')
  assert.equal(utf8Bytes(''), 0)
})

test('首次出现：新条目插到最前面，count=1', () => {
  let st = emptyLogBuffer()
  st = push(st, '第一条', '', '2026-09-22 10:00:01')
  assert.equal(st.entries.length, 1)
  assert.equal(st.entries[0].text, '第一条')
  assert.equal(st.entries[0].count, 1)
  assert.equal(st.entries[0].time, '2026-09-22 10:00:01')
  assert.equal(st.bytes, entryBytes(st.entries[0]))
})

test('**同一条消息重复出现：不新增条目，count 累加，且移到最前面**（核心要求）', () => {
  let st = emptyLogBuffer()
  st = push(st, '重复消息', '', '2026-09-22 10:00:01')
  st = push(st, '其它消息', '', '2026-09-22 10:00:02') // 它成为最新
  assert.equal(st.entries[0].text, '其它消息')

  // 重复消息再次出现（时间更晚）→ 必须回到最前面且 count=2
  st = push(st, '重复消息', '', '2026-09-22 10:00:03')
  assert.equal(st.entries.length, 2, '重复消息不应新增条目')
  assert.equal(st.entries[0].text, '重复消息', '重复消息必须移到最前面（最新在最前）')
  assert.equal(st.entries[0].count, 2, '次数必须累加（界面用胶囊显示）')
  assert.equal(st.entries[0].time, '2026-09-22 10:00:03', '时间应刷新为最近一次')

  st = push(st, '重复消息', '', '2026-09-22 10:00:04')
  assert.equal(st.entries.length, 2)
  assert.equal(st.entries[0].count, 3)
})

test('去重键**不含时间**（同内容不同时间必须能去重）', () => {
  let st = emptyLogBuffer()
  st = push(st, 'X', '', '2026-09-22 10:00:00')
  st = push(st, 'X', '', '2027-01-01 00:00:00')
  assert.equal(st.entries.length, 1, '时间不同不应被当成不同消息')
  assert.equal(st.entries[0].count, 2)
})

test('tag 参与去重键（[SPECIAL] 与普通消息不合并）', () => {
  let st = emptyLogBuffer()
  st = push(st, 'X', '', '2026-09-22 10:00:00')
  st = push(st, 'X', '[SPECIAL] ', '2026-09-22 10:00:01')
  assert.equal(st.entries.length, 2, '带标记与不带标记应视为两条')
})

test('不同内容各自一条，最新的在最前面', () => {
  let st = emptyLogBuffer()
  for (let i = 0; i < 5; i++) st = push(st, `msg-${i}`, '', `2026-09-22 10:00:0${i}`)
  assert.equal(st.entries.length, 5)
  assert.equal(st.entries[0].text, 'msg-4', '最新的必须在最前面')
  assert.equal(st.entries[4].text, 'msg-0', '最旧的沉到最后')
})

test('超过 256KB：从**最旧**的一端丢弃到 <=128KB（截断那一刻），最新那条永不丢', () => {
  // 不变式：**任何时刻** <= 256KB；**发生截断的那一刻之后** <= 128KB。
  // （截断后缓冲区又会继续增长，直到再次越过 256KB —— 所以不能断言"最终一定 <=128KB"。）
  let st = emptyLogBuffer()
  let afterTrim: LogBufferState | null = null
  for (let i = 0; i < 6000; i++) {
    const before = st.bytes
    st = push(st, `#${i}`.padEnd(100, 'y'), '', '2026-09-22 10:00:00')
    assert.ok(st.bytes <= MESSAGE_LOG_MAX_BYTES, `任何时刻都不应超过上限，实际 ${st.bytes}（第 ${i} 次）`)
    if (st.bytes < before && !afterTrim) afterTrim = st // 记录"发生截断"的那一次状态
  }
  assert.ok(afterTrim, '持续追加必然触发截断')
  assert.ok(afterTrim!.bytes <= MESSAGE_LOG_KEEP_BYTES,
    `截断那一刻应 <=128KB，实际 ${afterTrim!.bytes}`)
  assert.ok(!afterTrim!.entries.some((e) => e.text.startsWith('#0')), '最旧的应被丢掉')
  // 最新那条（整个循环的最后一条）必须还在，且在最前面
  assert.equal(st.entries[0].text, '#5999'.padEnd(100, 'y'), '最新那条必须还在（且在最前面）')
})

test('截断时插入提示条目（丢历史必须留痕），提示条目本身也去重计数', () => {
  const marker = '[trimmed]'
  let st = emptyLogBuffer()
  for (let i = 0; i < 6000; i++) {
    st = push(st, `#${i}`.padEnd(100, 'y'), '', '2026-09-22 10:00:00', marker)
  }
  const hit = st.entries.find((e) => e.text === marker)
  assert.ok(hit, '截断后应能查到提示条目')
  assert.ok(hit!.count >= 1, '提示条目应带次数（多次截断累加）')
})

test('entryBytes / entriesToText：字节口径与导出文本一致', () => {
  const e = { key: 'k', time: '2026-09-22 10:00:00', tag: '[SPECIAL] ', text: '中文', count: 2 }
  assert.equal(entryBytes(e), utf8Bytes('2026-09-22 10:00:00') + utf8Bytes('[SPECIAL] ') + 6)
  const txt = entriesToText([e])
  assert.ok(txt.includes('中文'), '导出应含正文')
  assert.ok(txt.includes('×2'), '导出应带次数')
})

test('空消息被忽略（不产生空条目）', () => {
  let st = emptyLogBuffer()
  st = push(st, '')
  assert.equal(st.entries.length, 0)
  assert.equal(st.bytes, 0)
})
