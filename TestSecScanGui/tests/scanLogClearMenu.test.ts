/**
 * scanLogClearMenu.test.ts —— 「日志信息」右键清空内容护栏（2026-10-22 新增）
 *
 * 为什么需要：这是**不可逆**的破坏性操作，且只应作用于 GUI 内存缓冲。
 * 改错的形态都很安静：
 *   - 绑定挂到别的页签 → 用户右键「日志信息」没反应，或系统日志页签误弹清空；
 *   - 漏掉确认框 → 一次误右键就把历史清光；
 *   - 清空函数只清 entries 不清 state.bytes → 下一次写入立刻按旧字节数触发截断；
 *   - 文案键漏进语言包 → 英文环境显示 `ScanLog.Menu.ClearMessages` 原始 key。
 * 故用源码级断言把这些约定钉死（与本仓库 xxxWiring.test.ts 同一做法）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = () => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => readFileSync(join(root(), rel), 'utf8')
const scanLog = (): string => read('src/components/ScanLog.vue')
const lang = (code: string): any => JSON.parse(read(`GuiConfig/language/${code}.json`))

test('「日志信息」列表区（含空列表）右键会打开菜单，菜单项为「清空内容」', () => {
  const src = scanLog()
  assert.ok(
    /<div class="log-list" @contextmenu\.prevent="openMessageLogMenu\(\$event\)">/.test(src),
    '「日志信息」的 .log-list 必须绑定右键菜单（空列表时也要能右键）'
  )
  assert.ok(src.includes("$t('ScanLog.Menu.ClearMessages')"), '菜单项文案必须走 ScanLog.Menu.ClearMessages')
  assert.ok(
    /:class="\{ 'slog-menu-item--disabled': !messageLogEntries\.length \}"/.test(src),
    '列表为空时「清空内容」必须置灰'
  )
})

test('清空前必须确认（不可逆），且同时归零 entries 与 bytes', () => {
  const src = scanLog()
  const start = src.indexOf('async function ctxClearMessageLogs')
  assert.ok(start >= 0, '缺少 ctxClearMessageLogs 函数')
  const body = src.slice(start, start + 1200)
  assert.ok(body.includes('$alert.confirm('), '清空必须先弹确认框')
  assert.ok(body.includes('messageLogState.value = emptyLogBuffer()'), '清空必须重置缓冲区状态（含 bytes）')
  assert.ok(body.includes('messageLogEntries.value = []'), '清空必须清空渲染用条目列表')
})

test('点击面板任意处关闭菜单：根容器统一关闭两个右键菜单', () => {
  const src = scanLog()
  assert.ok(/<div class="log-container" @click="closeLogMenus">/.test(src), '根容器应调用 closeLogMenus')
  const start = src.indexOf('function closeLogMenus')
  assert.ok(start >= 0, '缺少 closeLogMenus 函数')
  const body = src.slice(start, start + 300)
  assert.ok(body.includes('closeSystemLogMenu()'), 'closeLogMenus 必须关闭系统日志菜单')
  assert.ok(body.includes('closeMessageLogMenu()'), 'closeLogMenus 必须关闭日志信息菜单')
})

test('两个右键菜单互斥：打开一个时关闭另一个', () => {
  const src = scanLog()
  const openSys = src.slice(src.indexOf('function openSystemLogMenu'), src.indexOf('function openSystemLogMenu') + 400)
  const openMsg = src.slice(src.indexOf('function openMessageLogMenu'), src.indexOf('function openMessageLogMenu') + 400)
  assert.ok(openSys.includes('closeMessageLogMenu()'), '打开系统日志菜单应先关闭日志信息菜单')
  assert.ok(openMsg.includes('closeSystemLogMenu()'), '打开日志信息菜单应先关闭系统日志菜单')
})

test('中英语言包都有清空菜单与确认文案，且占位符 {n} 两侧一致', () => {
  for (const code of ['cn', 'en']) {
    const sf = lang(code)?.ScanLog
    assert.equal(sf?.Menu?.ClearMessages, code === 'cn' ? '清空内容' : 'Clear contents',
      `${code} 包 ScanLog.Menu.ClearMessages 缺失或值不对`)
    const confirm = sf?.Confirm?.ClearMessages
    assert.equal(typeof confirm, 'string', `${code} 包缺 ScanLog.Confirm.ClearMessages`)
    assert.ok(confirm.includes('{n}'), `${code} 包的清空确认文案必须带 {n} 占位符`)
    // 英文包不得残留中文（与 langpack 护栏同一口径）
    if (code === 'en') assert.ok(!/[\u4e00-\u9fff]/.test(confirm), 'en 包清空确认文案不得含中文')
  }
})
