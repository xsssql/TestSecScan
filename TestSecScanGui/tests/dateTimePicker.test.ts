/**
 * dateTimePicker.test.ts —— 自绘日期/时间选择器内核单测（2026-10-28，3.852）
 *
 * 覆盖两类风险：
 *   1. 值格式漂移：时间必须是 24 小时制（`13:05` 不能解析成 1 点），日期/日期时间
 *      必须与后端及既有数据（brutePayload、ScheduleTask）一致；
 *   2. 回归：GUI 内禁止再出现原生 `type=time/date/datetime-local/...` 控件——
 *      原生时间控件跟随系统区域设置、在部分环境强制 12 小时制，这正是本次要消灭的问题。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import pathMod from 'node:path'
import {
  addMonths,
  buildMonthCells,
  clampInt,
  daysInMonth,
  formatDate,
  formatDateTime,
  formatTime,
  localeTag,
  monthLabels,
  parseDate,
  parseDateTime,
  parseTime,
  weekStartOf,
  weekdayLabels,
} from '../src/components/js/utils/dateTimePicker.ts'

// ───────────────────────── —— 解析/格式化 ─────────────────────────

test('时间为 24 小时制：13:05 解析为 13 点 5 分，不分上午/下午', () => {
  assert.deepEqual(parseTime('13:05'), { hour: 13, minute: 5, second: 0 })
  assert.deepEqual(parseTime('00:00'), { hour: 0, minute: 0, second: 0 })
  assert.deepEqual(parseTime('23:59:59'), { hour: 23, minute: 59, second: 59 })
  // 原生 12 小时制常见写法必须被拒绝，避免"13 PM"这类歧义值流入
  assert.equal(parseTime('1:05 PM'), null)
  assert.equal(parseTime('24:00'), null)
  assert.equal(parseTime('23:60'), null)
  assert.equal(parseTime('23:59:60'), null)
  assert.equal(parseTime(''), null)
})

test('时间格式化补零且可带秒', () => {
  assert.equal(formatTime({ hour: 0, minute: 5, second: 9 }), '00:05')
  assert.equal(formatTime({ hour: 9, minute: 5, second: 9 }), '09:05')
  assert.equal(formatTime({ hour: 23, minute: 59, second: 0 }), '23:59')
  assert.equal(formatTime({ hour: 23, minute: 59, second: 7 }, true), '23:59:07')
})

test('日期解析严格校验真实日期（含闰年）', () => {
  assert.deepEqual(parseDate('2026-10-28'), { year: 2026, month: 10, day: 28 })
  assert.deepEqual(parseDate('2024-2-9'), { year: 2024, month: 2, day: 9 })
  assert.equal(parseDate('2026-02-29'), null) // 2026 不是闰年
  assert.ok(parseDate('2024-02-29'))          // 2024 是闰年
  assert.equal(parseDate('2026-13-01'), null)
  assert.equal(parseDate('2026-10-32'), null)
  assert.equal(parseDate('20261028'), null)
  assert.equal(parseDate(''), null)
})

test('日期格式化固定 YYYY-MM-DD（与后端/既有数据一致）', () => {
  assert.equal(formatDate({ year: 2026, month: 10, day: 8 }), '2026-10-08')
  assert.equal(formatDate({ year: 2026, month: 1, day: 1 }), '2026-01-01')
})

test('日期时间解析兼容 T 与空格分隔，输出分隔符可指定', () => {
  assert.deepEqual(parseDateTime('2026-10-28T20:05:09'), {
    date: { year: 2026, month: 10, day: 28 },
    time: { hour: 20, minute: 5, second: 9 },
  })
  assert.deepEqual(parseDateTime('2026-10-28 20:05'), {
    date: { year: 2026, month: 10, day: 28 },
    time: { hour: 20, minute: 5, second: 0 },
  })
  assert.equal(parseDateTime('2026-10-28'), null)
  assert.equal(parseDateTime('2026-10-28T25:00'), null)
  const parts = parseDateTime('2026-10-28T20:05:09')!
  assert.equal(formatDateTime(parts.date, parts.time, true, 'T'), '2026-10-28T20:05:09')
  assert.equal(formatDateTime(parts.date, parts.time, false, ' '), '2026-10-28 20:05')
})

// ───────────────────────── —— 日历矩阵 ─────────────────────────

test('每月天数正确（含 2 月闰年）', () => {
  assert.equal(daysInMonth(2024, 2), 29)
  assert.equal(daysInMonth(2026, 2), 28)
  assert.equal(daysInMonth(2026, 1), 31)
  assert.equal(daysInMonth(2026, 4), 30)
  assert.equal(daysInMonth(2026, 12), 31)
})

test('月份加减跨年正确', () => {
  assert.deepEqual(addMonths(2026, 1, -1), { year: 2025, month: 12 })
  assert.deepEqual(addMonths(2026, 12, 1), { year: 2027, month: 1 })
  assert.deepEqual(addMonths(2026, 6, 0), { year: 2026, month: 6 })
  assert.deepEqual(addMonths(2026, 3, -14), { year: 2025, month: 1 })
})

test('日历矩阵固定 42 格，周一/周日两种周起点都能正确补位', () => {
  // 2026-10-01 是周四
  const mon = buildMonthCells(2026, 10, 1, '2026-10-28', '2026-10-28')
  assert.equal(mon.length, 42)
  // 周一起点：9/28(一) 起，10/1 前面有 3 格
  assert.equal(mon[0].value, '2026-09-28')
  assert.equal(mon[3].value, '2026-10-01')
  assert.equal(mon[3].current, true)
  const selected = mon.find((c) => c.value === '2026-10-28')!
  assert.ok(selected.selected, '选中日必须标记 selected')
  assert.ok(selected.isToday, '今天必须标记 isToday')
  assert.equal(mon.filter((c) => c.current).length, 31)

  const sun = buildMonthCells(2026, 10, 0, '', '')
  assert.equal(sun[0].value, '2026-09-27') // 周日起点：9/27(日) 起，10/1 前面有 4 格
  assert.equal(sun[4].value, '2026-10-01')
})

test('日历矩阵跨年边界（12 月补下一年 1 月）', () => {
  const cells = buildMonthCells(2026, 12, 1, '', '')
  assert.equal(cells[0].value, '2026-11-30')
  assert.ok(cells.some((c) => c.value === '2027-01-01' && !c.current))
})

// ───────────────────────── —— 本地化与数值钳制 ─────────────────────────

test('语言代码映射到 Intl 可识别标签（cn 不能直接传给 Intl）', () => {
  assert.equal(localeTag('cn'), 'zh-CN')
  assert.equal(localeTag('en'), 'en-US')
  assert.equal(localeTag('zh-TW'), 'zh-TW')
  assert.equal(localeTag(''), 'zh-CN')
  assert.equal(weekStartOf('cn'), 1)
  assert.equal(weekStartOf('en'), 0)
  assert.equal(weekStartOf('ja'), 1)
  assert.equal(weekStartOf('de'), 0)
})

test('星期/月份标签数量固定为 7/12（不依赖语言包键）', () => {
  assert.equal(weekdayLabels('cn', 1).length, 7)
  assert.equal(weekdayLabels('en', 0).length, 7)
  assert.equal(monthLabels('cn').length, 12)
  assert.equal(monthLabels('en').length, 12)
})

test('数值钳制：输入越界/非数字都能收敛到合法时间', () => {
  assert.equal(clampInt('12', 0, 23, 0), 12)
  assert.equal(clampInt('99', 0, 23, 0), 23)
  assert.equal(clampInt('-5', 0, 59, 0), 0)
  assert.equal(clampInt('', 0, 59, 7), 7)
  assert.equal(clampInt('abc', 0, 59, 3), 3)
  assert.equal(clampInt(undefined, 0, 59, 4), 4)
})

// ───────────────────────── —— 回归护栏：禁止原生控件 ─────────────────────────

function vueFiles(root: string): string[] {
  const out: string[] = []
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const full = pathMod.join(dir, name)
      const st = statSync(full)
      if (st.isDirectory()) {
        if (['node_modules', 'dist'].includes(name)) continue
        walk(full)
      } else if (/\.vue$/.test(name) && !name.includes('.bak')) {
        out.push(full)
      }
    }
  }
  walk(root)
  return out
}

/** 剥离注释（等长空白替换，保持行号）；注释里举例说明原生控件是正常写法 */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

test('GUI 不得再使用原生 type=time/date/datetime-local/month/week 控件', () => {
  const root = new URL('../src/components', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
  const offenders: string[] = []
  for (const f of vueFiles(root)) {
    stripComments(readFileSync(f, 'utf8')).split(/\r?\n/).forEach((line, i) => {
      if (/<input[^>]*\btype\s*=\s*["'](time|date|datetime-local|month|week)["']/i.test(line)) {
        offenders.push(`${pathMod.basename(f)}:${i + 1}`)
      }
    })
  }
  assert.deepEqual(offenders, [], `发现原生日期/时间控件（应改用 ModernDateTimePicker）: ${offenders.join(', ')}`)
})

test('所有已知的时间/日期调用点都已接入统一组件', () => {
  const root = new URL('../src/components', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
  const files: Record<string, string> = {}
  for (const f of vueFiles(root)) {
    files[pathMod.relative(root, f).split(String.fromCharCode(92)).join('/')] = readFileSync(f, 'utf8')
  }
  const expected: Array<[string, RegExp]> = [
    ['subcomponent/NewWebTask/TaskSettings4Tab.vue', /ScheduleTask\.StartTime" mode="time"/],
    ['subcomponent/NewWebTask/TaskSettings4Tab.vue', /ScheduleTask\.StartDate" mode="date"/],
    ['HostScan/NewHostScanPanel.vue', /ScheduleTask\.EndTime" mode="time"/],
    ['subcomponent/BruteForce/BrutePayloadTab.vue', /activeSrc\.tsStart" mode="datetime"/],
  ]
  for (const [file, re] of expected) {
    assert.ok(files[file], `缺少文件 ${file}`)
    assert.match(files[file], re, `${file} 未接入 ModernDateTimePicker`)
  }
  // 四个面板都必须 import 同一组件（不能各自复制一份私有实现）
  for (const file of [
    'subcomponent/NewWebTask/TaskSettings4Tab.vue',
    'HostScan/NewHostScanPanel.vue',
    'subcomponent/BruteForce/BrutePayloadTab.vue',
  ]) {
    assert.ok(
      files[file].includes("import ModernDateTimePicker from '@/components/common/ModernDateTimePicker.vue'")
      || files[file].includes('import ModernDateTimePicker from "@/components/common/ModernDateTimePicker.vue"'),
      `${file} 未从公共组件导入 ModernDateTimePicker`,
    )
  }
})
