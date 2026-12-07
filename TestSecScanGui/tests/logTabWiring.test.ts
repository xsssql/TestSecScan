/**
 * logTabWiring.test.ts —— 日志页签与状态栏接线护栏（2026-09-22 新增）
 *
 * 为什么必须有：这一批调整全是"删/改名/改接线"，而**改错的后果都是静默的** ——
 *   - 删掉「扫描日志」页签后，若它的两个事件没接到「日志信息」，那些消息就只在底部状态栏闪一下、
 *     事后完全查不到（用户明确要求"状态栏显示过的信息，日志信息里必须能查到"）；
 *   - 页签改名若漏改语言包，界面会直接显示 key 或退回旧文案；
 *   - 表头省略号若被删，窗口一窄表头又会竖排把表格撑高。
 * 故用源码级断言把这些约定钉死（与本仓库既有的 xxxWiring.test.ts 同一做法）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = () => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => readFileSync(join(root(), rel), 'utf8')
const scanLog = (): string => read('src/components/ScanLog.vue')
const lang = (code: string): any => JSON.parse(read(`GuiConfig/language/${code}.json`))

test('「扫描日志」页签已删除，且旧语言键不再被引用', () => {
  const src = scanLog()
  for (const dead of ['ScanLog.Title', 'ScanLog.Important_logs', 'ScanLog.TaskDownloadTitle']) {
    assert.ok(!src.includes(dead), `源码里不应再引用已废弃的键 ${dead}`)
  }
  // 实时日志区（扫描日志页签的 textarea）也应一并移除
  assert.ok(!src.includes('importantLogText1'), '「扫描日志」页签的文本区应已删除')
})

test('页签改名：日志信息 / 任务日志（键与语言包两侧都到位）', () => {
  const src = scanLog()
  assert.ok(src.includes("$t('ScanLog.Tab.Messages')"), '「日志信息」页签应使用新键')
  assert.ok(src.includes("$t('ScanLog.Tab.Tasks')"), '「任务日志」页签应使用新键')

  for (const code of ['cn', 'en']) {
    const sf = lang(code)?.ScanLog
    assert.equal(sf?.Tab?.Messages !== undefined, true, `${code} 包缺 ScanLog.Tab.Messages`)
    assert.equal(sf?.Tab?.Tasks !== undefined, true, `${code} 包缺 ScanLog.Tab.Tasks`)
    // 已删除的旧键不该继续留在包里（否则键集虚高、指纹失真）
    for (const dead of ['Title', 'Important_logs', 'TaskDownloadTitle']) {
      assert.equal(sf?.[dead], undefined, `${code} 包不应再有废弃键 ScanLog.${dead}`)
    }
  }
})

test('状态栏显示过的信息必须进「日志信息」：两个状态栏事件都要订阅', () => {
  const src = scanLog()
  // StatusBar 对 Msg1 发 addLogText、对 Msg2 发 addLogText2（见 StatusBar.vue handleReceivedData），
  // 两者都必须被「日志信息」页签收下，否则消息只在状态栏闪一下。
  assert.ok(/eventBus\.on\('addLogText',\s*LogText\)/.test(src), '必须订阅 addLogText（控制器 Msg1）')
  assert.ok(/eventBus\.on\('addLogText2',\s*LogText2\)/.test(src), '必须订阅 addLogText2（扫描节点 Msg2）')
  assert.ok(/eventBus\.on\('addScanLogText',\s*LogScanEvent\)/.test(src), '必须订阅 addScanLogText（节点高层事件）')
  // 三个 handler 必须都写进同一个缓冲区
  assert.ok(src.includes('function appendMessageLog'), '应统一走 appendMessageLog 写入同一个缓冲区')
  for (const fn of ['LogText', 'LogText2', 'LogScanEvent']) {
    assert.ok(new RegExp(`function ${fn}\\(msg: string\\): void \\{ appendMessageLog`).test(src),
      `${fn} 必须写入「日志信息」缓冲区`)
  }
})

test('表头与单元格溢出用省略号（窗口窄时不竖排）', () => {
  const src = scanLog()
  const css = src.slice(src.indexOf('<style'))
  assert.ok(/\.data-table-small th\s*\{[^}]*white-space:\s*nowrap/.test(css), 'th 必须 nowrap（否则中文表头会一字一行）')
  assert.ok(/\.data-table-small th\s*\{[^}]*text-overflow:\s*ellipsis/.test(css), 'th 必须省略号')
  assert.ok(/\.data-table-small td\s*\{[^}]*text-overflow:\s*ellipsis/.test(css), 'td 必须省略号')
})

test('系统日志的搜索下拉不含「任务名称」（系统日志没有这个维度）', () => {
  const src = scanLog()
  // 任务名称选项必须带 v-if（只在任务日志页签出现）
  assert.ok(/<option v-if="ScanLogActiveTab === 'scanLogDown'" value="taskName">/.test(src),
    '「任务名称」选项必须限定在任务日志页签')
  // 切到系统日志时把不适用的维度归位，否则搜索恒为空
  assert.ok(/searchType\.value === 'taskName'[\s\S]{0,80}searchType\.value = 'date'/.test(src),
    '切到系统日志时应把「任务名称」维度归位到日期')
})

test('任务开始/完成推送到所有 GUI 的状态栏（控制器侧）', () => {
  const logSrc = read('../TestSecController/common/Log.go')
  const taskSrc = read('../TestSecController/DBSQL/DbService/TaskList.go')
  assert.ok(logSrc.includes('func PushGuiStatus'), '控制器应有 PushGuiStatus 入口（状态栏 + 本地日志双写）')
  assert.ok(logSrc.includes('"ToGuiVueData", "Msg1", "gui"'), 'PushGuiStatus 必须广播给所有 GUI（Command3="gui"）')
  assert.ok(taskSrc.includes('common.PushGuiStatus("Ctl.GuiStatus-01"'), '任务开始扫描应推送状态栏消息')
  assert.ok(taskSrc.includes('common.PushGuiStatus("Ctl.GuiStatus-02"'), '任务扫描完成应推送状态栏消息')
  // 关键错误/警告在无目标时必须广播给所有 GUI（否则界面毫无提示）
  assert.ok(/entry\.Level <= LvWarn[\s\S]{0,120}entry\.TargetUUID = "gui"/.test(logSrc),
    'Warn/Error 且无目标时应广播给所有 GUI')
})

test('日志信息：胶囊可点击复制该行（且始终显示，单次出现的也能复制）', () => {
  const src = scanLog()
  // 胶囊必须始终渲染（不能只在 count>1 时出现，否则单次出现的消息没法一键复制）
  assert.ok(!/v-if="e\.count > 1"[\s\S]{0,80}class="log-count"/.test(src),
    '次数胶囊不应只在 count>1 时渲染')
  assert.ok(/class="log-count"/.test(src), '应渲染次数胶囊')
  assert.ok(/@click\.stop="copyLogEntry\(e\)"/.test(src), '点胶囊应触发复制')
  assert.ok(src.includes('navigator.clipboard?.writeText'), '复制应走 clipboard API')
  assert.ok(src.includes('execCommand'), '打包后 file:// 场景应有兜底复制路径')
})

test('GUI 发出的通道必须都在 v2 白名单内（由控制器侧 guiChannel_test.go 兜底）', () => {
  // 这条护栏本体在控制器侧（它要同时读 GUI 源码与 Go 白名单），这里只断言"GUI 不用节点身份通道"
  const src = scanLog()
  for (const bad of ["TcpSend('scan'", "TcpSend('relayData'", "TcpSend('aiagent'"]) {
    assert.ok(!src.includes(bad), `GUI 不得使用节点身份通道：${bad}`)
  }
})
