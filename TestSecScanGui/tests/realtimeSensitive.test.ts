/**
 * tests/realtimeSensitive.test.ts —— 实时敏感信息（被动流量）临时结果容器 + 接线/镜像护栏（2026-10-09）
 *
 * 由来（用户需求，CLAUDE.md 3.558）：任务开关「实时匹配敏感信息」开启后，扫描节点在被动流量
 * （HTTP 响应 / WebSocket 帧 / SSE 事件）里按 vuln-000007 规则命中即**直推 GUI 临时展示**
 * （写进「系统总览>扫描结果」+ 底部状态栏提示），**不入库**、GUI 重启即清空。
 *
 * 这条链路几乎全是"接线 + 字段镜像 + 文案"：少接一处、字段名不一致、把入库路径写回去，
 * 都不会报错 —— 只会表现为"节点日志有命中、GUI 什么都没有"。故：
 *   ① 行为单测（容器去重/上限/解析/字段口径）；
 *   ② **源码级护栏**（三端字段镜像、ForTraffic 三处调用且必须在发送之前、禁止 SaveScanVuln、UI 顺序与默认值）。
 *
 * 运行：node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/realtimeSensitive.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'
import {
  clearRealtimeSensitive,
  onRealtimeSensitive,
  parseSensitiveLeakFrame,
  pushRealtimeSensitive,
  realtimeSensitiveOf,
  realtimeSensitiveVersion,
} from '../src/components/js/utils/realtimeSensitive.ts'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

/** 剥注释后再做源码断言（等长空白替换，行号不漂）—— 防止"解释性注释"让断言假绿/自我误伤 */
const stripComments = (src: string): string =>
  src
    .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

const store = read('../src/components/js/utils/realtimeSensitive.ts')
const scanResult = stripComments(read('../src/components/ScanResult.vue'))
const statusBar = stripComments(read('../src/components/StatusBar.vue'))
const tab4 = stripComments(read('../src/components/subcomponent/NewWebTask/TaskSettings4Tab.vue'))
const newWebTask = stripComments(read('../src/components/NewWebTask.vue'))
const guiType = read('../src/components/type/WebTaskType.ts')
const hookGo = read('../../TestSecScanClient/scanFun/passiveSensitiveHook.go')
const mitmGo = stripComments(read('../../TestSecScanClient/scanFun/MitmHTTP.go'))
const matcherGo = read('../../TestSecScanClient/scanVuln/passiveSensitive.go')
const nodeTypeGo = read('../../TestSecScanClient/confType/TaskScan.go')
const ctlTypeGo = read('../../TestSecController/config/taskWebType.go')
const cn = JSON.parse(read('../GuiConfig/language/cn.json')) as any
const en = JSON.parse(read('../GuiConfig/language/en.json')) as any
const at = (pack: any, keyPath: string): unknown =>
  keyPath.split('.').reduce<any>((o, k) => (o == null ? o : o[k]), pack)

/** 造一帧 proxySensitiveLeak（节点侧真实载荷形状） */
function frame(taskIde = 'task-1', url = 'http://a.com/x') {
  return JSON.stringify({
    CommandA: 'proxySensitiveLeak',
    TaskIde: taskIde,
    Data: JSON.stringify({
      TaskIde: taskIde,
      Kind: 'http',
      URL: url,
      Describe: '密码信息',
      Detail: { VulnIde: 'vuln-000007', TaskIde: taskIde, VulnHash: 'h-' + url, URL: url, Rank: '3', SensitiveKeywords: ['password', 'passwd'] },
    }),
  })
}

// ───────────────── ① 容器行为 ─────────────────

test('parseSensitiveLeakFrame：只认 proxySensitiveLeak，其余帧静默丢弃；坏帧不抛', () => {
  const ok = parseSensitiveLeakFrame(frame())
  assert.ok(ok, '合法帧应解析成功')
  assert.equal(ok!.TaskIde, 'task-1')
  assert.equal(ok!.Describe, '密码信息')
  assert.equal((ok!.Detail as any).VulnHash, 'h-http://a.com/x')

  // 别人的帧（fan-out 总线上是常态）
  assert.equal(parseSensitiveLeakFrame(JSON.stringify({ CommandA: 'proxyHttpData', Data: {} })), null)
  // 坏帧：不抛、返回 null
  assert.equal(parseSensitiveLeakFrame('not-json'), null)
  assert.equal(parseSensitiveLeakFrame(null), null)
  assert.equal(parseSensitiveLeakFrame(JSON.stringify({ CommandA: 'proxySensitiveLeak', Data: '{}' })), null, '缺 TaskIde 视为无效')
})

test('容器：按 VulnHash+URL 去重、单任务有上限、按任务分桶、重启即清（不落盘）', () => {
  clearRealtimeSensitive()
  const item = parseSensitiveLeakFrame(frame())!
  pushRealtimeSensitive(item)
  pushRealtimeSensitive(parseSensitiveLeakFrame(frame())!) // 同一条：应被去重
  assert.equal(realtimeSensitiveOf('task-1').length, 1, '同一条命中不应重复入容器')

  // 另一任务分桶
  pushRealtimeSensitive(parseSensitiveLeakFrame(frame('task-2', 'http://b.com/y'))!)
  assert.equal(realtimeSensitiveOf('task-1').length, 1)
  assert.equal(realtimeSensitiveOf('task-2').length, 1)

  // 有界：单任务最多 500
  for (let i = 0; i < 620; i++) pushRealtimeSensitive(parseSensitiveLeakFrame(frame('task-1', 'http://a.com/' + i))!)
  assert.ok(realtimeSensitiveOf('task-1').length <= 500, '单任务必须有上限（纯内存容器不能无界）')

  // 合并进结果树时带上"实时"标记（供界面区分），且不改动原始字段
  const merged = realtimeSensitiveOf('task-1')[0]
  assert.equal(merged._Realtime, true)
  assert.equal(merged.VulnIde, 'vuln-000007')

  clearRealtimeSensitive()
  assert.equal(realtimeSensitiveOf('task-1').length, 0)
})

test('容器：变化通知有节流，但不丢（订阅方据此重建结果树）', async () => {
  clearRealtimeSensitive()
  let calls = 0
  const off = onRealtimeSensitive(() => { calls++ })
  const before = realtimeSensitiveVersion.value
  for (let i = 0; i < 5; i++) pushRealtimeSensitive(parseSensitiveLeakFrame(frame('task-9', 'http://a.com/n' + i))!)
  await new Promise((r) => setTimeout(r, 600))
  assert.equal(calls, 1, '500ms 内的连续命中应合并为一次通知（避免每命中都全量重拉）')
  assert.ok(realtimeSensitiveVersion.value > before, '版本号必须自增（订阅方 watch 它）')
  off()
  clearRealtimeSensitive()
})

test('容器：不落盘（重启清空的实现前提）', () => {
  // ★ 必须用**剥注释**后的源码判断：本模块的注释里正大光明地写着"不写 localStorage"，
  //   用原始源码断言会被自己的注释误伤（同"陷阱 20.13：护栏先剥噪声再判"）。
  const code = stripComments(store)
  for (const forbidden of ['localStorage', 'sessionStorage', 'indexedDB', 'window.api.setYaml']) {
    assert.ok(!code.includes(forbidden), `临时容器不得持久化，但出现了 ${forbidden}`)
  }
})

// ───────────────── ② 三端字段镜像与节点接线 ─────────────────

test('RealtimeSensitiveMatch 字段三端镜像（节点 / 控制器 / GUI）', () => {
  const jsonTag = /json:"RealtimeSensitiveMatch"/.test(nodeTypeGo) && /json:"RealtimeSensitiveMatch"/.test(ctlTypeGo)
  assert.ok(jsonTag, '节点与控制器必须用同一个 json tag（不一致 ⇒ 值恒空、开关静默失效）')
  assert.match(nodeTypeGo, /yaml:"realtimeSensitiveMatch"/)
  assert.match(ctlTypeGo, /yaml:"realtimeSensitiveMatch"/)
  assert.match(guiType, /RealtimeSensitiveMatch:\s*boolean/, 'GUI 类型缺字段（保存任务时会丢）')
})

test('节点：ForTraffic 里 HTTP/WS/SSE 三处都接，且**必须排在发送之前**', () => {
  for (const fn of ['checkPassiveSensitiveHTTP', 'checkPassiveSensitiveWS', 'checkPassiveSensitiveSSE']) {
    const idx = mitmGo.indexOf(fn + '(')
    assert.ok(idx > 0, `MitmHTTP.go 未调用 ${fn}`)
    // 匹配必须在 SendTcpData 之前：否则这轮推送失败时命中会丢
    const sendIdx = mitmGo.indexOf('conf.Call.SendTcpData(nil, "ProcessedTraffic"', idx)
    assert.ok(sendIdx > idx, `${fn} 必须排在该条流量的 SendTcpData 之前`)
  }
  // 覆盖三种内容来源
  assert.ok(hookGo.includes('f.ResponseBody') || hookGo.includes('RawResponseModified'), 'HTTP 未取响应体')
  assert.ok(hookGo.includes('f.WebSocketResponseMessage'), 'WebSocket 未取接收帧')
  assert.ok(hookGo.includes('f.SSEEventData'), 'SSE 未取事件 data')
})

test('节点：只在开关打开且尚未推送的流量上匹配（热路径短路 + 去重 + 截断）', () => {
  assert.match(hookGo, /if !taskConf\.RealtimeSensitiveMatch \{\s*return/, '未开开关必须立即返回（ForTraffic 是热路径）')
  assert.ok(hookGo.includes('passiveAlreadyChecked'), '缺少已匹配去重（否则每 500ms 重复匹配同一批流量）')
  assert.ok(hookGo.includes('passiveSensitiveMaxBodyBytes'), '缺少超长内容截断')
  assert.ok(hookGo.includes('passiveSensitiveCacheTTL'), '规则缓存缺少 TTL（POC 同步后规则不生效）')
  assert.match(hookGo, /func ClearPassiveSensitiveCache/, '缺少缓存清理入口')
})

test('节点：**不入库** —— 禁止回调 SaveScanVuln（用户明确"无需入库、重启清空"）', () => {
  assert.ok(!hookGo.includes('"SaveScanVuln"'), '实时敏感信息不得走 SaveScanVuln（那会写进控制器数据库，重启后仍在）')
  assert.ok(hookGo.includes('"proxySensitiveLeak"'), '缺少直推 GUI 的通道指令')
  assert.match(hookGo, /SendTcpData\(nil, "ProcessedTraffic", "proxySensitiveLeak"/, '必须走被动流量同通道直推 GUI')
  assert.ok(hookGo.includes('Detail:') || hookGo.includes('Detail   '), '载荷必须带完整漏洞明细（GUI 复用既有渲染）')
})

test('节点：匹配器复用既有规则链，不复制规则逻辑', () => {
  assert.ok(matcherGo.includes('getSensitiveCheckConfig('), '未复用主动扫描的取配置入口')
  assert.ok(matcherGo.includes('loadSpecialRules('), '未复用规则抽取')
  assert.ok(matcherGo.includes('matchSpecialRule('), '未复用匹配实现（复制一份必然与主链路漂移）')
  assert.ok(matcherGo.includes('sensitiveWhitelistHit('), '未复用白名单判定（提取出的纯函数）')
})

// ───────────────── ③ GUI 接线与文案 ─────────────────

test('GUI：开关紧跟「随机分配扫描节点」，且默认关闭（含旧任务兜底）', () => {
  const a = tab4.indexOf('common.randomNodeAssign')
  const b = tab4.indexOf('common.realtimeSensitive')
  assert.ok(a > 0 && b > a, '开关必须排在「随机分配扫描节点」之后')
  assert.match(tab4, /v-model="props\.webTaskConf\.RealtimeSensitiveMatch"/, '开关未绑定到任务配置字段')
  assert.match(newWebTask, /RealtimeSensitiveMatch:\s*false/, '默认值必须是关闭')
  assert.match(newWebTask, /RealtimeSensitiveMatch\s*\)?\s*as boolean\)\s*\?\?\s*false|RealtimeSensitiveMatch\s*as boolean\)\s*\?\?\s*false/,
    '旧任务 JsonText 缺字段时必须回退为关闭（不能变成开启）')
})

test('GUI：临时条目合并进扫描结果树、带「实时」标记、状态栏提示、且订阅可注销', () => {
  assert.ok(scanResult.includes('realtimeSensitiveOf('), 'ScanResult 未合并临时条目（用户要求写进「系统总览>扫描结果」）')
  assert.match(scanResult, /realtime:\s*v\._Realtime === true/, '树节点未带上 realtime 标记（界面上无法与常规结果区分）')
  assert.ok(stripComments(read('../src/components/subcomponent/ScanResult/ScanTreePanel.vue')).includes("vuln.realtime"),
    '树面板未渲染「实时」标记')
  assert.ok(scanResult.includes('startRealtimeSensitiveReceiver()'), '未启动接收器')
  assert.match(scanResult, /onUnmounted\(\(\) => \{\s*if \(unsubRealtime\)/, '订阅未注销（组件卸载后仍会重拉结果）')
  assert.ok(statusBar.includes("t('StatusBar.SensitiveLeak'"), '状态栏未显示敏感信息泄露提示')
  assert.match(statusBar, /if \(unsubscribeSensitiveLeak\)/, '状态栏订阅未注销')
  assert.ok(statusBar.includes('clearTimeout(sensitiveTipTimer)'), '提示定时器未清理')
})

test('语言包：新增三键中英齐备、非退化、en 无中文', () => {
  for (const key of ['common.realtimeSensitive', 'TaskSettings4Tab.HintRealtimeSensitive', 'StatusBar.SensitiveLeak']) {
    const vCn = at(cn, key)
    const vEn = at(en, key)
    assert.equal(typeof vCn, 'string', `cn.json 缺键 ${key}`)
    assert.equal(typeof vEn, 'string', `en.json 缺键 ${key}`)
    assert.ok(String(vCn).length > 0 && String(vEn).length > 0, `${key} 不能为空`)
    assert.notEqual(String(vCn), key, `${key} 的 cn 值是键名本身（退化空壳）`)
    assert.ok(!/[\u4e00-\u9fff]/.test(String(vEn)), `${key} 的英文包混入了中文`)
  }
  // 状态栏文案用命名占位符（GUI 语言包口径），且中英占位符集合一致
  assert.equal(at(cn, 'StatusBar.SensitiveLeak'), String(at(cn, 'StatusBar.SensitiveLeak')))
  for (const ph of ['{desc}', '{url}']) {
    assert.ok(String(at(cn, 'StatusBar.SensitiveLeak')).includes(ph), `cn 缺占位符 ${ph}`)
    assert.ok(String(at(en, 'StatusBar.SensitiveLeak')).includes(ph), `en 缺占位符 ${ph}`)
  }
})
