/**
 * hostProbeTcpWiring.test.ts —— 主机扫描面板 TCP 回执接线护栏（2026-10-26）
 *
 * 用户反馈：POC模板列表 > 主机漏洞模板 > 协议解析 > 测试，点击「测试」下方没有
 * Hex 返回数据显示。
 *
 * 根因：tcpBus 是 fan-out 广播（App.vue broadcast 6 参：commStr1..4, source, data），
 * 第 6 个参数 data 才是报文原文（Uint8Array/字符串），必须先 tcpBus.parseData 解码
 * 再取 CommandA。主机扫描这批组件（2026-10-24/25）把回调写成单参数
 * `onTcpMessage(msg: TcpMessage)`，第 1 个参数其实是 commStr1 字符串，
 * msg.CommandA 永远是 undefined —— 回执（HostProbeTestResult / HostScanResultList /
 * HostScanTemplateList 等）永远匹配不上，界面永远等不到数据。
 *
 * 本用例锁定三处组件的接线形态，防止回归：
 *   - HostVulnConfigPanel.vue（探针实测，用户反馈点）
 *   - NewHostScanPanel.vue（主机扫描模板列表/保存/删除回执）
 *   - HostAssetViewer.vue（主机扫描结果分页回执）
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const panelVue = read('../src/components/subcomponent/VulnList/HostVulnConfigPanel.vue')
const scanPanelVue = read('../src/components/HostScan/NewHostScanPanel.vue')
const assetVue = read('../src/components/HostScan/HostAssetViewer.vue')

/** 正确形态：6 参签名 + parseData 解码（末参数 data/_data，_ 前缀用于避开块级遮蔽护栏） */
function assertWiring(src: string, name: string): void {
  assert.match(
    src,
    /function onTcpMessage\(\s*_c1: string,\s*_c2: string,\s*_c3: string,\s*_c4: string,\s*_source: string,\s*_?data: unknown\s*\)/,
    `${name}: onTcpMessage 必须是 6 参签名（tcpBus fan-out 契约）`,
  )
  assert.match(src, /tcpBus\.parseData\(_?data\)/, `${name}: 必须先 parseData 解码再取 CommandA`)
  // 错误形态回归：单参数把 commStr1 当消息对象
  assert.doesNotMatch(src, /function onTcpMessage\(msg: TcpMessage\)/, `${name}: 不得回退为单参数错误签名`)
}

test('探针实测回执接线：HostVulnConfigPanel 解码后匹配 HostProbeTestResult/Err', () => {
  assertWiring(panelVue, 'HostVulnConfigPanel')
  assert.match(panelVue, /msg\.CommandA === 'HostProbeTestResult'/, '必须处理成功回执')
  assert.match(panelVue, /msg\.CommandA === 'HostProbeTestErr'/, '必须处理失败回执')
  assert.match(panelVue, /tcpBus\.on\('\*', onTcpMessage\)/, '必须订阅 tcpBus')
  // 结果落到 testResult，模板的 StepResps[].Hex 才有数据可渲染
  assert.match(panelVue, /testResult\.value = msg\.Data/, '回执 Data 必须落到 testResult')
  // 15s 兜底仍在：回执丢失时按钮不能永久禁用
  assert.match(panelVue, /setTimeout\(\(\) => \{ testBusy\.value = false \}, 15000\)/, '必须有回执丢失兜底')
})

test('主机扫描面板回执接线：NewHostScanPanel / HostAssetViewer 同签名修复', () => {
  assertWiring(scanPanelVue, 'NewHostScanPanel')
  assert.match(scanPanelVue, /case 'HostScanTemplateList'/, '模板列表回执分支必须保留')
  assertWiring(assetVue, 'HostAssetViewer')
  assert.match(assetVue, /msg\.CommandA !== 'HostScanResultList'/, '结果列表回执分支必须保留')
})

test('主机任务草稿 ID：新建模式必须接受草稿分配，不得按 ScanCategory 过滤', () => {
  // NewWebTaskConfig 是 GetTaskDetails 的回包：新建=草稿分配（控制器草稿默认 web 类别）。
  // 曾按 `incomingCategory !== 'host'` 一刀切 break —— hostConf.TaskIde 永远为空，
  // 保存时插入空 ID 任务（TaskIde UNIQUE），首次占位后所有保存静默失败。
  const cfg = scanPanelVue.match(/case 'NewWebTaskConfig': \{[\s\S]*?\n    \}/)
  assert.ok(cfg, '找不到 NewWebTaskConfig 分支')
  // 编辑模式：只消费主机类别任务（防同页 Web 任务回包污染），过滤必须收在编辑分支内
  assert.match(cfg[0], /if \(props\.editTaskData\) \{\s*\n\s*if \(incomingCategory !== 'host'\) break/,
      '按类别过滤只能出现在编辑模式分支内')
  // 新建模式：必须接受草稿 TaskIde（仅首次，防其它面板回包覆盖）
  assert.match(cfg[0], /\} else if \(\(data\.TaskIde as string\) && !hostConf\.TaskIde\) \{/,
      '新建模式必须接受草稿 TaskIde（仅首次，防其它面板回包覆盖）')
})
