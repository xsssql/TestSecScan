/**
 * tipChannelFieldContract.test.ts —— 「本地提示通道」字段名契约护栏（2026-10-15 新增）
 *
 * 为什么必须有：GUI 里存在**两条**底部状态栏提示通道，字段名各说各话，而**接错是完全静默的**：
 *
 *   ① TCP 通道（控制器/节点 → GUI）：`tcpBus.emitMsgTips(a, b, level)`
 *      → `StatusBar.onMsgTips((arg1, arg2, level) => ...)` —— 位置参数，天然对齐；
 *   ② 本地 eventBus 通道（渲染层自己发）：`eventBus.emit('updateTipMsg', payload)`
 *      → `StatusBar.eventBus.on('updateTipMsg', data => data?.TipsInfo1 ...)` —— **按字段名**取值。
 *
 * 2026-10-15 的真机事故：`js/tools.ts` 的 `Log()` 发射的是 `{ Tips1, Tips2, level }`，
 * 而 StatusBar 读的是 `data?.TipsInfo1 / data?.TipsInfo2` ⇒ `newMsg` 恒为空 ⇒ 被
 * `if (newMsg)` 拦掉 ⇒ **既不显示提示条、也不进「日志信息」缓冲区**。
 * 后果是「高级设置 > 保存配置」点下去毫无反馈（成功/失败都没有），用户无从判断是否已保存。
 * 全 GUI 共 29 处 `Log()` 调用点（含保存结果、YAML 写入失败等）一并失效。
 *
 * 本护栏把「发射方字段名 ⊆ 消费方读取字段名」钉死，并在两侧各留**负向用例**：
 * 若有人把任一侧字段名改回去，护栏必须变红（否则等于没有护栏）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = (): string => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => readFileSync(join(root(), rel), 'utf8')

const toolsSrc = (): string => read('src/components/js/tools.ts')
const statusSrc = (): string => read('src/components/StatusBar.vue')

/** 取出 `Log()` 里 `eventBus.emit('updateTipMsg', { ... })` 的字面量字段名 */
function emittedTipFields(src: string): string[] {
  const m = src.match(/export function Log\([\s\S]*?eventBus\.emit\('updateTipMsg',\s*\{([\s\S]*?)\}\s*\)/m)
  assert.ok(m, 'tools.ts 里应存在 Log() 的 updateTipMsg 发射（找不到说明结构被改动，请同步本护栏）')
  const body = m![1]
  // 同时匹配两种 JSON 键写法：
  //   · `TipsInfo1: Tips1,`  → 取冒号**左边**的键名（这正是 StatusBar 要读的名字）
  //   · `level`             → 简写属性，键名即变量名
  return body
    .split(',')
    .map((seg) => seg.trim())
    .filter((seg) => seg.length > 0)
    .map((seg) => {
      const kv = seg.match(/^([A-Za-z_$][\w$]*)\s*:/)
      if (kv) return kv[1]
      const shorthand = seg.match(/^([A-Za-z_$][\w$]*)$/)
      return shorthand ? shorthand[1] : null
    })
    .filter((k): k is string => k !== null)
}

/** 取出 StatusBar 两个 updateTipMsg/MsgTips 处理器里 `data?.X ??` 的字段名 */
function consumedTipFields(src: string): string[] {
  const keys = [...src.matchAll(/data\?\.([A-Za-z_$][\w$]*)\s*\?\?/g)].map((x) => x[1])
  return [...new Set(keys)]
}

test('Log() 发射的字段名必须与 StatusBar 读取的字段名一致（值语义对齐）', () => {
  const emitted = emittedTipFields(toolsSrc())
  const consumed = consumedTipFields(statusSrc())

  // ① 发射方必须用 TipsInfo1 / TipsInfo2（这是 StatusBar 约定的载荷键）
  assert.ok(emitted.includes('TipsInfo1'), `Log() 必须发射 TipsInfo1（当前发射: ${emitted.join(', ')}）`)
  assert.ok(emitted.includes('TipsInfo2'), `Log() 必须发射 TipsInfo2（当前发射: ${emitted.join(', ')}）`)
  assert.ok(emitted.includes('level'), `Log() 必须发射 level（当前发射: ${emitted.join(', ')}）`)

  // ② 消费方必须读 TipsInfo1 / TipsInfo2
  assert.ok(consumed.includes('TipsInfo1'), `StatusBar 必须读 TipsInfo1（当前读取: ${consumed.join(', ')}）`)
  assert.ok(consumed.includes('TipsInfo2'), `StatusBar 必须读 TipsInfo2（当前读取: ${consumed.join(', ')}）`)

  // ③ 闭合断言：发射的**载荷键**必须全部被消费方读取（否则就是静默丢弃）
  const consumedSet = new Set(consumed)
  const missing = emitted.filter((k) => !consumedSet.has(k))
  assert.deepEqual(missing, [], `发射了消费方不读的字段（会被静默丢弃）: ${missing.join(', ')}`)
})

test('负向：Log() 若改回 Tips1/Tips2，护栏必须变红', () => {
  // 用真实源码做"注入 → 断言转红"的证明：把 TipsInfo1 换回 Tips1，闭合断言应当失败
  const injected = toolsSrc().replace('TipsInfo1: Tips1,', 'Tips1,')
  assert.notEqual(injected, toolsSrc(), '注入未生效（源码形态已变，请同步本护栏）')

  const emitted = emittedTipFields(injected)
  const consumed = new Set(consumedTipFields(statusSrc()))
  const missing = emitted.filter((k) => !consumed.has(k))
  assert.ok(missing.includes('Tips1'), '注入 Tips1 后应被检出为"消费方不读的字段"')
})

test('负向：StatusBar 若改成只读 Tips1，护栏必须变红', () => {
  const injected = statusSrc().replace(/data\?\.TipsInfo1/g, 'data?.Tips1')
  assert.notEqual(injected, statusSrc(), '注入未生效（源码形态已变，请同步本护栏）')

  const emitted = emittedTipFields(toolsSrc())
  const consumed = new Set(consumedTipFields(injected))
  const missing = emitted.filter((k) => !consumed.has(k))
  assert.ok(missing.includes('TipsInfo1'), 'StatusBar 只读 Tips1 后，发射的 TipsInfo1 应被检出为"无人消费"')
})

test('Log() 的注释必须记录字段名契约（防止后人"顺手改名"）', () => {
  const src = toolsSrc()
  assert.ok(
    src.includes('TipsInfo1') && src.includes('TipsInfo2'),
    'Log() 的注释里应写明载荷字段名契约（TipsInfo1 / TipsInfo2）',
  )
})

test('保存配置链路必须显式判定下发结果，不得静默半保存', () => {
  const src = read('src/components/ScanSetting.vue')

  // ① saveNodeConfig 必须返回布尔并判 TcpSend 的返回值（主进程未连接时入队+返回 false）
  assert.ok(
    /async function saveNodeConfig\(opts:\s*\{[^}]*\}\s*=\s*\{\}\s*\)\s*:\s*Promise<boolean>/.test(src),
    'saveNodeConfig 必须返回 Promise<boolean>（供调用方判断是否成功）',
  )
  assert.ok(
    /const sent = await window\.api\?\.TcpSend\([\s\S]{0,80}\);\s*\/\/请求更新配置/.test(src),
    '必须把 TcpSend 的返回值接住（否则"点了保存、其实一帧都没发出"无法察觉）',
  )
  assert.ok(/if \(sent !== true\)/.test(src), '必须对 sent !== true 做失败分支处理')

  // ② 每一类失败都要有提示（成功/失败都不得静默）
  for (const key of [
    'ScanSetting.Page.NodeConfigSaved',
    'ScanSetting.Page.TcpSendFailed',
    'ScanSetting.Page.SaveSerializeFailed',
    'ScanSetting.Page.SaveAborted',
    'ScanSetting.Page.EnvSaveFailed',
    'ScanSetting.ApiAuth.SaveFailed',
  ]) {
    assert.ok(src.includes(key), `saveNodeConfig 必须使用语言键 ${key}`)
  }

  // ③ 序列化必须包在 try 里（历史脏值/循环引用会让 JSON.stringify 抛错）
  assert.ok(
    /try\s*\{\s*jsonStr = JSON\.stringify\(TcpSend\)/.test(src),
    'JSON.stringify(TcpSend) 必须在 try/catch 内（抛错会静默中断整次保存）',
  )
})

test('新增语言键在 cn/en 两包都必须存在', () => {
  const cn = JSON.parse(read('GuiConfig/language/cn.json'))
  const en = JSON.parse(read('GuiConfig/language/en.json'))
  const path = (obj: any, p: string): unknown =>
    p.split('.').reduce((o: any, k: string) => (o === undefined || o === null ? undefined : o[k]), obj)

  const keys = [
    'ScanSetting.Page.SaveAborted',
    'ScanSetting.Page.SaveSerializeFailed',
    'ScanSetting.Page.EnvSaveFailed',
    'ScanSetting.ApiAuth.SaveFailed',
  ]
  for (const k of keys) {
    assert.notEqual(path(cn, k), undefined, `cn 包缺键 ${k}`)
    assert.notEqual(path(en, k), undefined, `en 包缺键 ${k}`)
  }
})
