/**
 * 被动监听「启动按钮防连点」护栏（2026-10-19）
 *
 * 用户报障原话：
 *   「gui项目>新建Web任务>任务设置 被动流量端口监听设置 里面的启动按钮，如果用户点击太快的话会导致
 *     启动失败，这个启动按钮如果用户按下之后需要先设为禁止状态，待控制器或扫描节点[响应]后才可操作，
 *     防止点击太快无法成功监听的问题」
 *
 * 根因：按钮"点击即发指令、期间不禁用" —— 连点两下会发出两条 newWebTaskStartListen
 * （第二下通常赶在回包之前，此时 isListening 仍是 false，不会走成"停止"），控制器/扫描节点侧的
 * MITMStart 被后一条打断或重复绑定同一端口，最终表现为"点了启动但监听没起来"。
 *
 * 约定（本护栏钉死）：
 *   A. 指令发出 → 立刻进入"进行中"（listenBusy）→ 按钮禁用 + 配置项锁定；
 *   B. 处理函数入口必须有"进行中直接 return"的硬闸（按钮禁用生效前的极短窗口 / 回车触发都靠它）；
 *   C. 启动/停止回包、扫描节点掉线、与控制器断连、保存任务清态 —— 都必须解除"进行中"；
 *   D. 必须有兜底超时 + 组件卸载清理（控制器侧是 1s 轮询等节点结果，回执丢失时不能永久禁用）；
 *   E. 指令根本没发出去（TcpSend 抛错）时必须立刻恢复按钮，不能让用户干等到超时。
 *
 * 为什么必须是源码级断言：这是"改错了没有任何报错"的静默缺陷 —— 少一处 endListenBusy()
 * 只是按钮永久禁用（用户以为程序卡死），少一处 beginListenBusy() 则连点照旧失败；
 * 两种都不会让构建/类型检查变红。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = () => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => readFileSync(join(root(), rel), 'utf8')
const MAIN = 'src/components/NewWebTask.vue'
const TAB = 'src/components/subcomponent/NewWebTask/TaskSettings1Tab.vue'

/** 取函数体（从 `signature` 起、到顶格 `}` 止）。 */
function bodyOf(src: string, signature: string): string {
  const i = src.indexOf(signature)
  assert.ok(i >= 0, `找不到函数：${signature}`)
  const j = src.indexOf('\n}', i)
  assert.ok(j > i, `找不到函数结束：${signature}`)
  return src.slice(i, j + 2)
}

function langGet(code: string, path: string): string | undefined {
  let cur: any = JSON.parse(read(`GuiConfig/language/${code}.json`))
  for (const seg of path.split('.')) {
    if (!cur || typeof cur !== 'object') return undefined
    cur = cur[seg]
  }
  return typeof cur === 'string' ? cur : undefined
}

// ============================================================
// A/B/E 父组件：指令发出即禁用、发不出去立刻恢复
// ============================================================

test('startListening：入口必须先拦"进行中"的重复点击（比按钮禁用更硬的一道闸）', () => {
  const fn = bodyOf(read(MAIN), 'async function startListening(')
  const guard = fn.search(/if\s*\(\s*listenBusy\.value\s*\)\s*return/)
  assert.ok(guard >= 0, 'startListening 开头必须有 `if (listenBusy.value) return`（防连点）')
  // 硬闸必须在"取选中节点 / 发指令"之前：否则重复点击仍会走到 TcpSend
  const firstSend = fn.indexOf('TcpSend')
  assert.ok(firstSend > guard, '防连点的 return 必须出现在任何 TcpSend 之前')
  const busyCalls = fn.match(/beginListenBusy\(\)/g) || []
  assert.equal(busyCalls.length, 2, '启动与停止两条分支都必须调用 beginListenBusy()')
  // 每条分支：先进"进行中"、再发指令
  for (const cmd of ["'newWebTaskStartListen'", "'newWebTaskStopListen'"]) {
    const send = fn.indexOf(`TcpSend('MainGui', ${cmd}`)
    assert.ok(send > 0, `startListening 必须发 ${cmd}`)
    const begin = fn.lastIndexOf('beginListenBusy()', send)
    assert.ok(begin > 0 && send - begin < 200, `${cmd} 必须在 TcpSend 之前调用 beginListenBusy()`)
  }
})

test('startListening：指令发送失败（TcpSend 抛错）必须立刻恢复按钮，不能干等超时', () => {
  const fn = bodyOf(read(MAIN), 'async function startListening(')
  assert.ok(/catch\s*\(/.test(fn), 'startListening 必须有 try/catch 包住 TcpSend')
  const c = fn.slice(fn.indexOf('catch'))
  assert.ok(/endListenBusy\(\)/.test(c), 'catch 里必须 endListenBusy()（否则按钮永久禁用）')
  assert.ok(/NewWebTask\.ListenCmdSendFail/.test(c), '发送失败提示必须走语言键 NewWebTask.ListenCmdSendFail')
})

test('listenBusy：必须有兜底超时（回执丢失时按钮不能永久禁用）', () => {
  const src = read(MAIN)
  assert.ok(/const listenBusy\s*=\s*ref<boolean>\(false\)/.test(src), '缺 listenBusy 状态')
  const begin = bodyOf(src, 'function beginListenBusy(')
  assert.ok(/setTimeout\(/.test(begin), 'beginListenBusy 必须挂兜底 setTimeout')
  assert.ok(/listenBusyTimer\s*=\s*setTimeout|setTimeout/.test(begin) && /LISTEN_BUSY_TIMEOUT_MS/.test(begin),
      '兜底超时时长必须走具名常量 LISTEN_BUSY_TIMEOUT_MS')
  assert.ok(/listenBusy\.value\s*=\s*false/.test(begin), '超时到点必须解除"进行中"')
  assert.ok(/NewWebTask\.ListenBusyTimeout/.test(begin), '超时提示必须走语言键 NewWebTask.ListenBusyTimeout')
  const end = bodyOf(src, 'function endListenBusy(')
  assert.ok(/listenBusy\.value\s*=\s*false/.test(end), 'endListenBusy 必须解除"进行中"')
  assert.ok(/clearTimeout\(listenBusyTimer\)/.test(end), 'endListenBusy 必须清掉兜底定时器')
  assert.ok(/if\s*\(listenBusyTimer\)\s*clearTimeout\(listenBusyTimer\)/.test(src),
      'onBeforeUnmount 必须清理 listenBusyTimer（组件卸载后不得再动状态）')
})

// ============================================================
// C 父组件：四处"回包/断线"路径都必须解除进行中
// ============================================================

test('启动/停止回包（成功与失败、解析异常）都必须解除"进行中"', () => {
  const src = read(MAIN)
  for (const sig of ['function webScanTaskStartListen(', 'function webScanTaskStopListen(']) {
    const fn = bodyOf(src, sig)
    assert.ok(/endListenBusy\(\)/.test(fn), `${sig} 必须调用 endListenBusy()`)
    // 回包可能 success=false（失败分支）——必须排在分支判断之前，成败都要解锁
    const end = fn.indexOf('endListenBusy()')
    const branch = fn.search(/msg\.success\s*===\s*false/)
    assert.ok(branch > 0 && end < branch,
        `${sig} 的 endListenBusy() 必须在 success 分支判断之前（失败回包同样要解锁按钮）`)
  }
  // 节点掉线 / 与控制器断链：回包不会再来，按钮必须放行
  assert.ok(/endListenBusy\(\)/.test(bodyOf(src, 'function webScanNodeDisTaskStopListen(')),
      '扫描节点掉线（newWebTaskStopListenTcpDis）必须 endListenBusy()')
  const status = bodyOf(src, 'tcpBus.onStatusChange(')
  assert.ok(/endListenBusy\(\)/.test(status), '与控制器断连时必须 endListenBusy()')
})

// ============================================================
// 子组件：按钮禁用 + 进行中文案 + 卡片输入框一并锁定
// ============================================================

test('启动按钮：进行中必须禁用并显示"启动中…/停止中…"', () => {
  const src = read(TAB)
  const btn = src.indexOf("emit('startListening')")
  assert.ok(btn > -1, '找不到监听启动按钮')
  const tag = src.slice(src.lastIndexOf('<button', btn), src.indexOf('</button>', btn))
  assert.ok(/:disabled="listenBusy"/.test(tag),
      '启动/停止按钮必须带 :disabled="listenBusy"（用户按下后先禁止，等控制器/扫描节点回包）')
  assert.ok(/TaskSettings1Tab\.StartingListen/.test(tag) && /TaskSettings1Tab\.StoppingListen/.test(tag),
      '进行中按钮文案必须区分启动/停止（走语言键，不得内联中文）')
  // 进行中不得再走"启动/停止"的原有文案（否则用户看不出指令在途）
  assert.ok(!/[\u4e00-\u9fff]/.test(tag.replace(/<!--[\s\S]*?-->/g, '')),
      '按钮模板里不得内联中文文案（四端语言包是唯一文案来源）')
})

test('端口监听卡片：指令在途时输入框同样锁定（参数是点击那刻采集的，改了就与生效值不一致）', () => {
  const src = read(TAB)
  assert.ok(/const listenLocked[\s\S]{0,200}props\.isListening === true \|\| props\.listenBusy === true/.test(src),
      '子组件必须定义 listenLocked = isListening || listenBusy')
  const card = src.slice(src.indexOf("$t('common.passiveListenLabel')"))
  assert.ok(/:disabled="listenLocked"/.test(card), '监听设置卡片的输入框必须用 listenLocked 锁定')
  assert.ok(!/:disabled="isListening"/.test(src),
      '监听相关输入框不得再用裸 isListening（指令在途的窗口期需要一并锁定）')
  // 父组件必须把 listenBusy 透传给子组件
  assert.ok(/:listenBusy="listenBusy"/.test(read(MAIN)), 'NewWebTask 必须把 listenBusy 传给 TaskSettings1Tab')
})

// ============================================================
// 语言包：四键中英齐备、en 无中文、占位符序列一致
// ============================================================

test('语言包：防连点相关四键在中英两包齐备且 en 无中文', () => {
  const keys = [
    'TaskSettings1Tab.StartingListen',
    'TaskSettings1Tab.StoppingListen',
    'NewWebTask.ListenBusyTimeout',
    'NewWebTask.ListenCmdSendFail',
  ]
  for (const code of ['cn', 'en'] as const) {
    for (const k of keys) {
      const v = langGet(code, k)
      assert.ok(typeof v === 'string' && v.trim() !== '', `${code}.json 缺少 ${k}`)
      assert.ok(!/[<>]/.test(v as string), `${code}.json 的 ${k} 不得含尖括号（会破坏气泡/弹窗）`)
    }
  }
  for (const k of keys) {
    assert.ok(!/[\u4e00-\u9fff]/.test(langGet('en', k) as string), `en 的 ${k} 不得含中文`)
  }
  // 超时文案带 {sec} 占位符，中英必须都有（缺了会显示成 {sec} 字面量）
  assert.ok((langGet('cn', 'NewWebTask.ListenBusyTimeout') as string).includes('{sec}'),
      'cn 的 ListenBusyTimeout 缺占位符 {sec}')
  assert.ok((langGet('en', 'NewWebTask.ListenBusyTimeout') as string).includes('{sec}'),
      'en 的 ListenBusyTimeout 缺占位符 {sec}')
})
