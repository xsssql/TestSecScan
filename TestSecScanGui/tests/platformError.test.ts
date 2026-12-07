/**
 * 「内网部署」平台请求失败的呈现口径（2026-10-22）
 *
 * 用户原话：「部署模式设置为内网模式的时候，会弹出来多个这种的错误提示……这个提示就保留一个就可以了，
 *   其他的全部用info 来打印日志就可以了，不要用那种拦截来拦截提示，否则后面修改提示内容或多语言会出问题」。
 *
 * 因此判定依据是控制器回包里的**语义字段** `intranetBlocked: true`（见控制器 PlatformGate.go
 * 的 guiErrorData），**不解析 error 文案**。本测试钉住：
 *   A. 第一次拦截：弹一个「部署模式」错误提示，并记一条 error 日志；
 *   B. 后续拦截（其他模块）：不再弹窗，只写 ℹ️ info 日志；
 *   C. 普通请求失败仍按原模块标题弹 error；
 *   D. 改文案/换语言不影响判定（用与真实文案完全不同的字符串验证）；
 *   E. reset 后允许再次提示。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/platformError.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { eventBus } from '@/components/js/utils/eventBus'
import { setTranslator } from '@/components/js/utils/i18nText'
import { $alert } from '@/components/js/utils/alert'
import { platformError, resetIntranetBlockedNotice } from '@/components/js/utils/platformError'

// 未走 src/i18n 启动注入的单测环境：补一个最小翻译器，让「部署模式」标题可断言
setTranslator((key: string) => (key === 'ScanSetting.Page.DeployMode' ? '部署模式' : key))

/** 采集一段代码执行期间产生的弹窗与日志面板条目 */
function capture(): { alerts: any[]; logs: string[]; stop: () => void } {
  const alerts: any[] = []
  const logs: string[] = []
  const onAlert = (a: any) => alerts.push(a)
  const onLog = (s: string) => logs.push(s)
  eventBus.on('globalAlert', onAlert)
  eventBus.on('addLogText', onLog)
  return {
    alerts,
    logs,
    stop: () => {
      eventBus.off('globalAlert', onAlert)
      eventBus.off('addLogText', onLog)
    },
  }
}

/** 控制器内网拦截回包的形态 */
const blocked = (msg = '任意措辞的拒绝原因') => ({ success: false, error: msg, intranetBlocked: true })

test('内网部署拦截：首个回包弹一次，其余模块只写 info 日志', () => {
  resetIntranetBlockedNotice()
  const c = capture()
  try {
    platformError('UDP端口', blocked(), '兜底')
    platformError('TCP端口', blocked(), '兜底')
    platformError('POC商店', blocked(), '兜底')
    platformError('插件列表加载失败', blocked(), '兜底')
    platformError('DNSLog', blocked(), '兜底')

    assert.equal(c.alerts.length, 1, '同一原因只能弹一个窗')
    assert.equal(c.alerts[0].title, '部署模式', '标题统一为「部署模式」，不挂到某个模块的加载失败标题下')
    assert.equal(c.alerts[0].type, 'error')
    assert.equal(c.alerts[0].message, '任意措辞的拒绝原因')

    assert.equal(c.logs.length, 5, '每个模块都应留痕（1 条 error + 4 条 info）')
    assert.match(c.logs[0], /^❌ \[部署模式\]/)
    for (const line of c.logs.slice(1)) {
      assert.match(line, /^ℹ️ \[(UDP端口|TCP端口|POC商店|插件列表加载失败|DNSLog)\]/, '后续模块必须是 info 级日志且保留各自模块名')
    }
  } finally {
    c.stop()
  }
})

test('判定只看语义字段：换文案/换语言不影响', () => {
  resetIntranetBlockedNotice()
  const c = capture()
  try {
    const zh = '当前为「内网部署」模式，已禁止连接用户中心'
    const en = 'Intranet deployment mode is on; connecting to the user center is disabled'
    const rewritten = '将来完全改写过的提示文案（不再包含任何关键词）'
    platformError('模块A', { success: false, error: zh, intranetBlocked: true })
    platformError('模块B', { success: false, error: en, intranetBlocked: true })
    platformError('模块C', { success: false, error: rewritten, intranetBlocked: true })

    assert.equal(c.alerts.length, 1, '文案完全变化也应识别为同一原因')
    assert.equal(c.alerts[0].message, zh)
    assert.equal(c.logs.filter(l => l.startsWith('ℹ️')).length, 2)
  } finally {
    c.stop()
  }
})

test('普通请求失败不受影响（仍按模块标题弹 error）', () => {
  resetIntranetBlockedNotice()
  const c = capture()
  try {
    platformError('DNSLog', { success: false, error: '平台无响应' })
    platformError('POC商店', { success: false, error: '解析失败' })

    assert.equal(c.alerts.length, 2)
    assert.deepEqual(c.alerts.map(a => a.title), ['DNSLog', 'POC商店'])
    assert.equal(c.logs.length, 2)
    assert.ok(c.logs.every(l => l.startsWith('❌')))
  } finally {
    c.stop()
  }
})

test('reset 后允许再次提示（切回联网/重连场景）', () => {
  resetIntranetBlockedNotice()
  $alert.resetDedup()
  let c = capture()
  try {
    platformError('DNSLog', blocked())
  } finally {
    c.stop()
  }
  assert.equal(c.alerts.length, 1)

  resetIntranetBlockedNotice()
  $alert.resetDedup() // 通用 3 秒去重也要复位，否则同一文案仍会被它挡掉
  c = capture()
  try {
    platformError('DNSLog', blocked())
  } finally {
    c.stop()
  }
  assert.equal(c.alerts.length, 1, 'resetIntranetBlockedNotice 后应允许再次告知')
})
