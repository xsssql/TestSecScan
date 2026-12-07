/**
 * WebSocket「主动断开」接线护栏（2026-11-03）
 *
 * 由来：用户要求「新建Web任务 > 扫描URL > WebSocket」右键菜单增加「主动断开」。
 * 链路：GUI(MainGui/wsCloseConnection) → 控制器 relayData → 节点
 *       → fork Proxy.CloseWebSocket(Flow.Id) → 客户端收到 Close → 被动流量表补一条 StatusType=3。
 *
 * 这里盯住 GUI 侧最容易静默失效的几环：菜单项没接 collector、指令名/字段拼错、
 * 回执不按 TaskIde 过滤（多任务时串提示）、以及用 IdeTraffic 而不是 Id 去断开
 * （IdeTraffic 每条帧都不同，按它会永远找不到连接）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const wsTab = readFileSync(p('../src/components/subcomponent/NewWebTask/WS_ScanUrl.vue'), 'utf8');
const tabs = readFileSync(p('../src/components/subcomponent/NewWebTask/HTTP_WS_SSE_Tab.vue'), 'utf8');

test('右键菜单包含「主动断开」并接到 wsCloseConnection', () => {
  assert.ok(wsTab.includes("$t('common.activeDisconnect')"), '右键菜单缺少「主动断开」文案键');
  assert.ok(/@click="wsCloseConnection"/.test(wsTab), '「主动断开」菜单项未接到 wsCloseConnection');
  assert.ok(wsTab.includes('v-if="wsCanCloseConnection"'), '菜单项未按可断开条件显隐');
});

test('断开请求带 TaskIde + Flow.Id，且走 MainGui 通道', () => {
  assert.ok(/TcpSend\('MainGui', 'wsCloseConnection'/.test(wsTab), '未通过 MainGui/wsCloseConnection 下发指令');
  assert.ok(/Data:\s*\{\s*TaskIde:\s*taskIde,\s*FlowId:\s*row\.Id\s*\}/.test(wsTab),
    '载荷必须是 { TaskIde, FlowId: row.Id }（IdeTraffic 每帧不同，不能当连接标识）');
  assert.ok(/Id\?:\s*string/.test(wsTab), 'WebSocketTrafficItem 缺少 Id 字段（节点 Flow.Id）');
});

test('可断开条件：有 Id 且不是已关闭记录', () => {
  const m = wsTab.match(/const wsCanCloseConnection[\s\S]*?\n\}\)/);
  assert.ok(m, '未定义 wsCanCloseConnection');
  assert.ok(m![0].includes('!!row.Id'), '未校验 row.Id');
  assert.ok(m![0].includes("Number(row.StatusType) !== 3"), '已关闭记录不应再提供「主动断开」');
});

test('回执 wsCloseConnectionResult 按 TaskIde 过滤', () => {
  assert.ok(wsTab.includes("msg.CommandA !== 'wsCloseConnectionResult'"), '未处理节点回执');
  assert.ok(wsTab.includes("tcpBus.on('*', onWsCloseResultMessage, false)"),
    '订阅回执必须关闭历史回放（否则挂载时回放旧结果会弹假提示）');
  const m = wsTab.match(/onWsCloseResultMessage[\s\S]*?\n\}/);
  assert.ok(m, '未定义回执处理函数');
  assert.ok(m![0].includes('msg.Data.TaskIde !== taskIde'), '回执未按 TaskIde 过滤（多任务会串提示）');
});

test('HTTP_WS_SSE_Tab 把 webTaskConf 传给 WS 子页签', () => {
  assert.ok(/:webTaskConf\s*=\s*"webTaskConf"/.test(tabs), 'WS_ScanUrl 未收到 webTaskConf（拿不到 TaskIde/SelectedEngine）');
});
