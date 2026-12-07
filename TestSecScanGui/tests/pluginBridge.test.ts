/**
 * PluginBridge（postMessage 桥）的单元测试
 * 使用注入的假依赖，不依赖真实 DOM / Electron
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PluginBridge, type BridgeDeps, type TcpBusLike } from '../src/plugin/PluginBridge.ts';

/** 等待所有微任务 + 一个宏任务，确保异步响应已投递 */
function flushAsync(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

/** 构造测试用假依赖 */
function makeDeps(overrides: Partial<BridgeDeps> = {}): {
  deps: BridgeDeps;
  posted: unknown[];
  tcpBusCalls: Array<{ channel: string; replay: boolean }>;
  tcpUnsubs: Array<() => void>;
} {
  const posted: unknown[] = [];
  const tcpBusCalls: Array<{ channel: string; replay: boolean }> = [];
  const tcpUnsubs: Array<() => void> = [];
  const fakeTcpBus: TcpBusLike = {
    on: (channel: string, cb: any, replay: boolean = true) => {
      tcpBusCalls.push({ channel, replay });
      const unsub = () => tcpUnsubs.push(unsub);
      // 保存回调，供测试手动触发
      (fakeTcpBus as any).__lastCb = cb;
      return unsub;
    },
  } as any;
  const deps: BridgeDeps = {
    tcpBus: fakeTcpBus,
    getTheme: () => ({ '--tss-bg': '#111111' }),
    postToPlugin: (pluginId: string, msg: unknown) => { posted.push({ pluginId, msg }); },
    isFrameSource: (pluginId: string, source: unknown) => source === 'frame-' + pluginId,
    handlers: {
      'echo.hello': async (_bridge: PluginBridge, args: unknown[]) => ({ echoed: args[0] }),
    },
    ...overrides,
  };
  return { deps, posted, tcpBusCalls, tcpUnsubs };
}

test('handshake with matching api version replies ready with theme', () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['task.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  const ready = posted.find((p: any) => (p.msg as any).type === 'tss:ready');
  assert.ok(ready, '应发送 tss:ready');
  assert.deepEqual((ready as any).msg.theme.cssVars, { '--tss-bg': '#111111' });
});

test('handshake with mismatched api version rejects with API_VERSION_MISMATCH', () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', []);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 99 });
  const err = posted.find((p: any) => (p.msg as any).type === 'tss:error');
  assert.ok(err);
  assert.equal((err as any).msg.code, 'API_VERSION_MISMATCH');
});

test('invoke routes to handler and replies with result', async () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['echo.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:invoke', id: 'r1', method: 'echo.hello', args: ['world'] });
  await flushAsync();
  const resp = posted.find((p: any) => (p.msg as any).type === 'tss:response' && (p.msg as any).id === 'r1');
  assert.ok(resp, '应发送 tss:response');
  assert.equal((resp as any).msg.ok, true);
  assert.deepEqual((resp as any).msg.result, { echoed: 'world' });
});

test('invoke without permission replies PERMISSION_DENIED', async () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['config.get']); // 没有 echo.* 权限
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:invoke', id: 'r1', method: 'echo.hello', args: [] });
  await Promise.resolve();
  const resp = posted.find((p: any) => (p.msg as any).type === 'tss:response' && (p.msg as any).id === 'r1');
  assert.ok(resp);
  assert.equal((resp as any).msg.ok, false);
  assert.equal((resp as any).msg.error.code, 'PERMISSION_DENIED');
});

test('invoke before handshake replies NOT_READY', async () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['echo.*']);
  // 不做握手直接 invoke
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:invoke', id: 'r1', method: 'echo.hello', args: [] });
  await Promise.resolve();
  const resp = posted.find((p: any) => (p.msg as any).type === 'tss:response' && (p.msg as any).id === 'r1');
  assert.equal((resp as any).msg.error.code, 'NOT_READY');
});

test('invoke unknown method replies METHOD_NOT_FOUND', async () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:invoke', id: 'r1', method: 'no.such.method', args: [] });
  await flushAsync();
  const resp = posted.find((p: any) => (p.msg as any).type === 'tss:response' && (p.msg as any).id === 'r1');
  assert.equal((resp as any).msg.error.code, 'METHOD_NOT_FOUND');
});

test('subscribe registers tcpBus listener and forwards only matching channel', async () => {
  const { deps, posted, tcpBusCalls } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['tcp.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:subscribe', channel: 'GetTaskList', replay: true });
  assert.equal(tcpBusCalls.length, 1);
  assert.equal(tcpBusCalls[0].channel, 'GetTaskList');

  // 触发 tcpBus 回调：commStr2 为别的通道时应被过滤
  const cb = (deps.tcpBus as any).__lastCb;
  cb('MainGui', 'OtherChannel', '', '', 'server', { a: 1 });
  assert.equal(posted.filter((p: any) => (p.msg as any).type === 'tss:event').length, 0);

  // 匹配通道时转发 tcp:data 事件
  cb('MainGui', 'GetTaskList', '', '', 'server', { a: 2 });
  const evt = posted.find((p: any) => (p.msg as any).type === 'tss:event');
  assert.ok(evt);
  assert.equal((evt as any).msg.name, 'tcp:data');
  assert.deepEqual((evt as any).msg.payload.channel, 'GetTaskList');
  assert.deepEqual((evt as any).msg.payload.args[5], { a: 2 });
});

test('unsubscribe removes the tcpBus listener', () => {
  const { deps, tcpBusCalls } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['tcp.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:subscribe', channel: 'GetVulnList', replay: false });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:unsubscribe', channel: 'GetVulnList' });
  assert.equal(tcpBusCalls.length, 1);
});

test('messages from unknown source are ignored', async () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['echo.*']);
  bridge.handleMessage('demo', 'evil-window', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  await Promise.resolve();
  assert.equal(posted.length, 0);
});

test('pushEvent posts to the plugin frame', () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', []);
  bridge.pushEvent('demo', 'menu:click', { menu: 'taskList', itemId: 'x' });
  const evt = posted.find((p: any) => (p.msg as any).type === 'tss:event');
  assert.ok(evt);
  assert.equal((evt as any).msg.name, 'menu:click');
});

// ── 重复注册（插件清单重扫）不能打断已握手的活页面（2026-09-27 事故回归）──────────
// 事故现象：商店安装/卸载插件 → loadPlugins() 重扫 → 每个插件都被 registerPlugin()，
// 旧实现 unregister+重建把 ready 打回 false，而 iframe 不重载（不重发握手）
// ⇒ 主题中心/AI 渗透作战室等**已运行的**插件页此后所有 SDK 调用恒回 NOT_READY。

test('重复 registerPlugin 保留已就绪会话：重扫后调用仍成功', async () => {
  const { deps, posted } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['echo.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:invoke', id: 'r1', method: 'echo.hello', args: ['a'] });
  await flushAsync();
  assert.equal((posted.find((p: any) => (p.msg as any).id === 'r1') as any).msg.ok, true);

  // 模拟「插件安装完成 → loadPlugins() 再次为同一插件注册会话」
  bridge.registerPlugin('demo', ['echo.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:invoke', id: 'r2', method: 'echo.hello', args: ['b'] });
  await flushAsync();
  const r2 = posted.find((p: any) => (p.msg as any).id === 'r2') as any;
  assert.equal(r2.msg.ok, true, '重扫后应仍可调用（旧实现会回 NOT_READY）');
  assert.deepEqual(r2.msg.result, { echoed: 'b' });
});

test('重复 registerPlugin 只同步权限，不丢 TCP 订阅', () => {
  const { deps, tcpBusCalls } = makeDeps();
  const bridge = new PluginBridge(deps);
  bridge.registerPlugin('demo', ['tcp.*']);
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:handshake', pluginId: 'demo', apiVersion: 1 });
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:subscribe', channel: 'GetTaskList' });
  assert.equal(tcpBusCalls.length, 1);

  // 重扫（假设插件重装后权限表变了）
  bridge.registerPlugin('demo', ['tcp.*', 'echo.*']);
  // 会话未重建：订阅还在（重复订阅请求被忽略，tcpBus 不新增监听）
  bridge.handleMessage('demo', 'frame-demo', { type: 'tss:subscribe', channel: 'GetTaskList' });
  assert.equal(tcpBusCalls.length, 1, '重扫不应重建会话（订阅必须保留）');
  // 新权限已生效
  assert.equal((bridge as any).sessions.get('demo').permissions.length, 2);
});
