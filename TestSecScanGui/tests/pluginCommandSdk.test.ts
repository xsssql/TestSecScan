/**
 * 插件自定义指令公开 SDK 护栏（2026-10-22）
 *
 * 背景：sqlmap 插件页需要「停止/重启」，但这类业务能力必须留在插件自己（wasm + 插件页），
 * 平台只提供通用通道。本文件钉住两端：
 *   ① `tss.plugin.command(...)`（SDK 1.10.0）真的能把任意 command 发到控制器并按 requestId
 *      聚合各节点结果（插件开发者可直接复用，不需要自己拼 tcp.subscribe/tcpRequest）；
 *   ② sqlmap 插件页使用该公开 API，并在节点表格里提供**逐节点**重启/停止按钮。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';

const ROOT = new URL('../../', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const SDK_SRC = fs.readFileSync(new URL('../plugins-sdk/tss-sdk.js', import.meta.url), 'utf-8');

function tick(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

interface FakeHost {
  posted: any[];
  send(msg: any): void;
  tss: any;
}

/** 把 SDK 装进最小 window 替身（与 pluginSdkHandshake.test.ts 同一套做法） */
function bootSdk(pluginId = 'demo-plugin'): FakeHost {
  const posted: any[] = [];
  const listeners: Array<(ev: any) => void> = [];
  const makeEl = () => ({ setAttribute() {}, appendChild() {}, textContent: '' });
  const fakeWindow: any = {
    location: { host: pluginId, search: '' },
    parent: {
      postMessage: (m: any) => posted.push(m),
    },
    addEventListener: (type: string, fn: any) => { if (type === 'message') listeners.push(fn); },
    document: {
      documentElement: { setAttribute() {}, style: { setProperty() {} }, dataset: {} },
      head: makeEl(),
      createElement: () => makeEl(),
    },
  };
  new Function('window', SDK_SRC)(fakeWindow);
  return {
    posted,
    tss: fakeWindow.tss,
    send(msg: any) { listeners.forEach((fn) => fn({ data: msg })); },
  };
}

function lastOf(h: FakeHost, type: string): any {
  return [...h.posted].reverse().find((m) => m.type === type);
}

test('tss.plugin.command 发送任意 command 并按 requestId 聚合节点结果', async () => {
  const h = bootSdk('demo-plugin');
  h.send({ type: 'tss:ready', theme: {} });

  const p = h.tss.plugin.command({
    command: 'reload-config',
    nodeUuid: 'node-1',
    payload: { force: true },
    timeoutMs: 2000,
  });
  await tick();

  // 必须先订阅结果通道，再发指令
  const sub = lastOf(h, 'tss:subscribe');
  assert.equal(sub.channel, 'PluginCommandResult', 'SDK 必须先订阅 PluginCommandResult');

  const inv = lastOf(h, 'tss:invoke');
  assert.equal(inv.method, 'tcp.request');
  assert.equal(inv.args[0], 'PluginCommand');
  const req = inv.args[1];
  assert.equal(req.pluginId, 'demo-plugin');
  assert.equal(req.command, 'reload-config');
  assert.equal(req.nodeUuid, 'node-1');
  assert.deepEqual(req.payload, { force: true });
  assert.ok(req.requestId, 'SDK 必须生成 requestId 用于聚合');

  // 控制器 accepted
  h.send({
    type: 'tss:response', id: inv.id, ok: true,
    result: { success: true, dispatched: 2, nodes: ['node-1', 'node-2'], requestId: req.requestId },
  });
  await tick();

  // 第一个节点成功；第二个节点失败
  h.send({
    type: 'tss:event', name: 'tcp:data',
    payload: {
      channel: 'PluginCommandResult',
      args: ['ToGuiVueData', 'PluginCommandResult', 'gui', '', '',
        { pluginId: 'demo-plugin', command: 'reload-config', requestId: req.requestId, nodeUuid: 'node-1', success: true, message: 'ok' }],
    },
  });
  h.send({
    type: 'tss:event', name: 'tcp:data',
    payload: {
      channel: 'PluginCommandResult',
      args: ['ToGuiVueData', 'PluginCommandResult', 'gui', '', '',
        { pluginId: 'demo-plugin', command: 'reload-config', requestId: req.requestId, nodeUuid: 'node-2', success: false, message: 'boom' }],
    },
  });

  const res = await p;
  assert.equal(res.dispatched, 2);
  assert.equal(res.results.length, 2);
  assert.equal(res.okCount, 1);
  assert.equal(res.failCount, 1);
  assert.equal(res.ok, false, '有节点失败时 ok 必须为 false');
  assert.deepEqual(res.nodes, ['node-1', 'node-2']);
});

test('并发指令共享一个结果订阅：先完成的一条不会让另一条收不到结果', async () => {
  const h = bootSdk('demo-plugin');
  h.send({ type: 'tss:ready', theme: {} });

  const p1 = h.tss.plugin.command({ command: 'cmd-a', nodeUuid: 'n1', timeoutMs: 2000 });
  const p2 = h.tss.plugin.command({ command: 'cmd-b', nodeUuid: 'n2', timeoutMs: 2000 });
  await tick();

  const invs = h.posted.filter((m) => m.type === 'tss:invoke' && m.method === 'tcp.request' && m.args[0] === 'PluginCommand');
  assert.equal(invs.length, 2, '两条指令都应发出');
  assert.equal(h.posted.filter((m) => m.type === 'tss:subscribe' && m.channel === 'PluginCommandResult').length, 1,
    '并发指令必须共用同一个 PluginCommandResult 订阅');

  for (const inv of invs) {
    h.send({
      type: 'tss:response', id: inv.id, ok: true,
      result: { success: true, dispatched: 1, nodes: [inv.args[1].nodeUuid], requestId: inv.args[1].requestId },
    });
  }
  await tick();

  const sendResult = (command: string, node: string, requestId: string) => h.send({
    type: 'tss:event', name: 'tcp:data',
    payload: {
      channel: 'PluginCommandResult',
      args: ['ToGuiVueData', 'PluginCommandResult', 'gui', '', '',
        { pluginId: 'demo-plugin', command, requestId, nodeUuid: node, success: true }],
    },
  });
  sendResult('cmd-a', 'n1', invs[0].args[1].requestId);
  const r1 = await p1;
  assert.equal(r1.ok, true);
  assert.equal(r1.results[0].nodeUuid, 'n1');

  // 第一条完成后，第二条仍能收到自己的结果（共享订阅不能被第一条取消）
  sendResult('cmd-b', 'n2', invs[1].args[1].requestId);
  const r2 = await p2;
  assert.equal(r2.ok, true);
  assert.equal(r2.results[0].nodeUuid, 'n2');
});

test('sqlmap 插件页使用公开 tss.plugin.command，并提供逐节点操作按钮', () => {
  const app = fs.readFileSync(
    `${ROOT}TestSecController/CtlConfig/plugins/plugin-sqlmap/Plugin/gui/plugin-sqlmap/build/app.js`,
    'utf8'
  );
  const html = fs.readFileSync(
    `${ROOT}TestSecController/CtlConfig/plugins/plugin-sqlmap/Plugin/gui/plugin-sqlmap/build/index.html`,
    'utf8'
  );
  assert.match(app, /tss\.plugin\.command\s*\(/, '插件页必须使用公开 SDK tss.plugin.command');
  assert.doesNotMatch(app, /tss\.tcpRequest\.request\('PluginControl'/, '插件页不得自己造旧的 PluginControl 通道');
  assert.match(html, /askControl\('stop',\s*nd\)/, '节点行必须有逐节点停止按钮');
  assert.match(html, /askControl\('restart',\s*nd\)/, '节点行必须有逐节点重启按钮');
  assert.match(app, /loadOnlineNodes/, '插件页必须用 tss.system.getOnlineNodes 拉在线节点（无快照时也要有逐节点按钮）');
  assert.match(app, /nodeRows/, '节点表必须合并「在线节点 ∪ 运行快照」');
  assert.ok(html.includes('{{ i18n.thActions }}'), '节点表必须有操作列');
  assert.ok(html.includes('nodeBusy(nd)'), '逐节点按钮必须按该节点执行状态禁用');
  assert.ok(html.includes('sq-node-select'), '工具栏必须有目标节点选择下拉');
  assert.ok(html.includes('v-for="n in onlineNodes"'), '目标节点下拉必须来自在线节点清单');
  assert.match(html, /doControl\(confirmAction,\s*confirmNode\)/, '确认框必须把逐节点目标继续传给 doControl');
});
