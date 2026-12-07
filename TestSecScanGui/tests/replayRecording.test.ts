/**
 * replayRecording.test.ts —— 重放模块「录制 / 历史快照 / 自动对比」接线护栏（2026-10-26）
 *
 * 用户需求：
 *   ① 发送按钮左侧加「录制」开关，开启后每次发送把请求/响应追加到该数据包的历史数组；
 *   ② 录制开关后面跟「上一条 / 下一条」切换图标，可浏览历史快照；
 *   ③ 请求内容右键菜单加「发送到重放模块」（复制当前数据包）；
 *   ④ 录制开关左侧加「自动对比」，发送后把本次与上次的请求/响应差异用金黄胶囊标出。
 *
 * 本用例锁的是**接线与数据流**（组件/工具算法另有用例）：
 *   - 工具栏控件顺序与文案键；
 *   - 快照在发送/响应/超时三条路径上都被补全；
 *   - recordings 参与持久化，复制数据包不继承历史；
 *   - 差异高亮类名与金黄胶囊样式存在；
 *   - 中英文案键齐备且语言包指纹未漂移。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const httpVue = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')
const moduleVue = read('../src/components/ReplayModule.vue')
const httpCss = read('../src/components/css/ReplayHTTP.css')
const hlightCss = read('../src/components/css/HlightHttpEditor.css')
const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
const en = JSON.parse(read('../GuiConfig/language/en.json'))

test('工具栏：数组下拉框 → 自动对比 → 录制 → 上一个/下一个 → 发送（顺序符合需求）', () => {
  const pickerAt = httpVue.indexOf('class="replay-array-picker"')
  const compareAt = httpVue.indexOf("$t('Replay.Action.AutoCompare')")
  const recordAt = httpVue.indexOf('recordEnabled ? $t(\'Replay.Record.On\')')
  const prevAt = httpVue.indexOf('navGoto(-1)')
  const nextAt = httpVue.indexOf('navGoto(1)')
  const sendAt = httpVue.indexOf('class="btn-send"')
  assert.ok(pickerAt > 0, '缺少数组下拉框')
  assert.ok(compareAt > 0, '缺少自动对比按钮')
  assert.ok(recordAt > 0, '缺少录制按钮')
  assert.ok(prevAt > 0 && nextAt > 0, '缺少上一个/下一个按钮')
  assert.ok(sendAt > 0, '缺少发送按钮')
  assert.ok(pickerAt < compareAt, '数组下拉框必须在自动对比左侧（2026-10-28）')
  assert.ok(compareAt < recordAt, '自动对比必须在录制左侧')
  assert.ok(recordAt < prevAt, '录制开关后面紧跟数组切换')
  assert.ok(prevAt < nextAt, '上一个在前、下一个在后')
  assert.ok(nextAt < sendAt, '数组切换必须在发送按钮左侧')
})

test('发送路径：建立快照 + 请求侧自动对比，三条响应路径都补全快照', () => {
  assert.match(httpVue, /const inst: any = beginRecording\(pkt, compareText, rawBase64\)/, '发送时必须建立快照')
  assert.match(httpVue, /applyAutoCompareRequest\(pkt, compareText\)/, '发送时必须做请求侧对比')
  // 本地直发
  assert.match(httpVue, /completeRecording\(pkt, inst, \{[\s\S]{0,200}status: pkt\.status/, '本地响应必须补全快照')
  // 远程节点成功 / 失败
  const completeCalls = httpVue.match(/completeRecording\(pkt, record, \{/g) || []
  assert.ok(completeCalls.length >= 2, '远程成功与失败路径都必须补全快照')
  assert.match(httpVue, /completeRecording\(pkt, record, \{[\s\S]{0,160}responseB64: errB64/, '远程失败快照需带原始响应字节')
  assert.match(httpVue, /completeRecording\(pkt, record, \{[\s\S]{0,160}responseB64: respB64/, '远程成功快照需带原始响应字节')
  // 超时/节点下线
  assert.match(httpVue, /completeRecording\(pkt, record, \{[\s\S]{0,160}status: 'error'/, '超时路径必须留下失败快照')
  assert.match(httpVue, /applyAutoCompareResponse\(pkt, displayText\)|applyAutoCompareResponse\(pkt, errDisplay\)/, '响应到达后必须做响应侧对比')
})

test('自动对比：使用共享差异算法并标记金黄胶囊类名', () => {
  assert.match(httpVue, /from '@\/components\/js\/utils\/packetDiff'/, '必须复用 packetDiff 工具')
  assert.match(httpVue, /className: 'replay-diff-hl'/, '差异 TextMarker 类名必须统一')
  assert.match(hlightCss, /\.editor-inner :deep\(\.replay-diff-hl\)/, '差异高亮样式必须挂在报文编辑器作用域内')
  assert.match(hlightCss, /#ffc107/, '差异高亮必须是金黄色')
  assert.match(hlightCss, /border-radius/, '差异高亮必须是胶囊圆角')
  assert.match(httpVue, /DIFF_MAX_CHARS/, '超大报文必须跳过对比')
})

test('历史浏览：请求框只读、发送禁用、切页签不覆盖快照', () => {
  assert.match(httpVue, /setOption\('readOnly', value\)/, '历史预览必须锁请求编辑器')
  assert.match(httpVue, /:disabled="activePacket\.sending \|\| historyLoading \|\| isViewingHistory"/, '历史预览必须禁用发送')
  assert.match(httpVue, /if \(isViewingHistory\.value \|\| !\(reqEditorApi\?\.getValue\?\.\(\) \|\| ''\)\)/, '切回请求页签时不得把实时内容灌回历史预览')
  assert.match(httpVue, /Replay\.History\.SendBlocked/, '发送按钮需给出历史预览提示')
  assert.match(httpVue, /Replay\.History\.BackToLive/, '必须提供回到实时的入口')
})

test('右键「发送到重放模块」：复制当前数据包并由父组件接管', () => {
  assert.match(httpVue, /\$t\('Replay\.Action\.SendToReplayModule'\)/, '右键菜单缺少「发送到重放模块」')
  assert.match(httpVue, /emit\('duplicate-packet'\)/, '子组件必须把复制请求抛给父组件')
  assert.match(httpVue, /emit\('duplicate-packet', \{/, '历史预览时必须把快照内容一起抛给父组件')
  assert.match(moduleVue, /@duplicate-packet="duplicateActivePacket"/, '父组件必须监听复制事件')
  assert.match(moduleVue, /function duplicateActivePacket\(snapshot\?: any\)[\s\S]{0,1200}duplicatePacket\(pkt, group\)/, '父组件必须真正调用 duplicatePacket')
})

test('持久化：recordings 进入 makePacket 与保存载荷，副本不继承历史', () => {
  assert.match(moduleVue, /recordings:\s+Array\.isArray\(o\.recordings\) \? o\.recordings : \[\]/, 'makePacket 必须初始化 recordings')
  // 2026-10-28：每次发送都落实例快照，但只有 recorded !== false 的（录制包）才写盘
  assert.match(moduleVue, /recordings:\s+\(p\.recordings \|\| \[\]\)\.filter\(\(r: any\) => r && r\.recorded !== false\)/,
    '保存载荷必须包含录制快照，且过滤仅对比用的临时实例')
  assert.match(moduleVue, /recordings: \[\],\s+\/\/ 副本是全新数据包/, '复制数据包不得继承录制历史')
  // 运行时对比基准不得进入持久化字段
  assert.doesNotMatch(moduleVue, /_lastSentRequest:/, '_lastSentRequest 只应是运行时字段')
})

test('语言包：新键中英齐备、占位符序列一致、指纹与内容一致', () => {
  const need = [
    'Replay.Action.AutoCompare', 'Replay.Action.Record', 'Replay.Action.SendToReplayModule',
    'Replay.Record.On', 'Replay.Record.StartTip', 'Replay.Record.StopTip',
    'Replay.Compare.OnTip', 'Replay.Compare.OffTip',
    'Replay.History.PrevTip', 'Replay.History.NextTip', 'Replay.History.EmptyTip',
    'Replay.History.LatestTip', 'Replay.History.ViewingTip', 'Replay.History.Viewing',
    'Replay.History.BackToLive', 'Replay.History.SendBlocked',
    'Replay.History.StatusSending', 'Replay.History.StatusSuccess', 'Replay.History.StatusError',
    'Replay.Diff.Skipped', 'Replay.Diff.SkippedLarge', 'Replay.Diff.SkippedBinary',
  ]
  const flat = (obj: any, prefix = '', out: Record<string, string> = {}) => {
    for (const [k, v] of Object.entries(obj || {})) {
      const key = prefix ? `${prefix}.${k}` : k
      if (v && typeof v === 'object') flat(v, key, out)
      else out[key] = String(v)
    }
    return out
  }
  const cnFlat = flat(cn)
  const enFlat = flat(en)
  for (const key of need) {
    assert.equal(typeof cnFlat[key], 'string', `cn 缺少 ${key}`)
    assert.equal(typeof enFlat[key], 'string', `en 缺少 ${key}`)
    assert.doesNotMatch(enFlat[key], /[\u4e00-\u9fff]/, `en.${key} 不得含中文`)
    const cnVars = [...cnFlat[key].matchAll(/\{(\w+)\}/g)].map((m) => m[1]).join(',')
    const enVars = [...enFlat[key].matchAll(/\{(\w+)\}/g)].map((m) => m[1]).join(',')
    assert.equal(enVars, cnVars, `${key} 中英占位符序列必须一致`)
  }
  assert.equal(cn._packVersion, packFingerprint(cn), 'cn 包指纹必须与内容一致')
  assert.equal(en._packVersion, packFingerprint(en), 'en 包指纹必须与内容一致')
})
