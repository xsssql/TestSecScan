/**
 * 外部插件 SDK（plugins-sdk/tss-sdk.js）「宿主会话丢失自愈」的回归测试（2026-09-27）
 *
 * 背景：宿主重扫插件清单（商店安装/卸载通知、开发态 HMR）会把**已在运行的**插件页
 * 打回「未握手」，而 iframe 不会重载（不会重发握手）⇒ 该页此后所有 SDK 调用恒回
 * NOT_READY，只有重启整个 GUI 才能恢复。宿主侧已修（PluginBridge.registerPlugin 幂等），
 * 本文件守住 SDK 侧的第二道防线：收 NOT_READY → 自动重新握手 → **原样重试一次**。
 *
 * 做法：把 SDK 源码装进一个最小 window 替身（new Function，无需 jsdom / Electron），
 * 用 h.send(...) 手工投递宿主消息，断言 SDK 发出的报文与 Promise 的最终归宿。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';

const SDK_SRC = fs.readFileSync(new URL('../plugins-sdk/tss-sdk.js', import.meta.url), 'utf-8');

/** 让已排队的微任务/定时器跑完 */
function tick(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

interface FakeHost {
  /** SDK 通过 parent.postMessage 发出的全部报文 */
  posted: any[];
  /** 模拟宿主 → 插件页投递消息 */
  send(msg: any): void;
  /** SDK 暴露的对象（window.tss） */
  tss: any;
}

/** 把 SDK 装进最小 window 替身 */
function bootSdk(pluginId = 'demo-plugin'): FakeHost {
  const posted: any[] = [];
  const listeners: Array<(ev: any) => void> = [];
  const makeEl = () => ({ setAttribute() {}, appendChild() {}, textContent: '' });
  const fakeWindow: any = {
    location: { host: pluginId, search: '' },
    parent: { postMessage: (m: any) => posted.push(m) },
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

/** 取最近一条指定类型的报文 */
function lastOf(h: FakeHost, type: string): any {
  return [...h.posted].reverse().find((m) => m.type === type);
}
function allOf(h: FakeHost, type: string): any[] {
  return h.posted.filter((m) => m.type === type);
}

test('SDK 装载即发起握手，ready 后 RPC 正常往返', async () => {
  const h = bootSdk();
  assert.equal(h.posted[0].type, 'tss:handshake');
  assert.equal(h.posted[0].pluginId, 'demo-plugin');
  assert.equal(h.posted[0].apiVersion, 1);

  h.send({ type: 'tss:ready', theme: {} });
  const p = h.tss.system.getOverview();
  await tick();
  const inv = lastOf(h, 'tss:invoke');
  assert.equal(inv.method, 'system.getOverview');
  h.send({ type: 'tss:response', id: inv.id, ok: true, result: { Total: 3 } });
  assert.deepEqual(await p, { Total: 3 });
});

test('收 NOT_READY 自动重新握手并原样重试一次，原 Promise 最终拿到结果', async () => {
  const h = bootSdk();
  h.send({ type: 'tss:ready', theme: {} });

  const p = h.tss.system.getOverview();
  await tick();
  const first = lastOf(h, 'tss:invoke');

  // 宿主侧会话状态丢失（重扫/HMR/重装）→ 回 NOT_READY
  h.send({ type: 'tss:response', id: first.id, ok: false, error: { code: 'NOT_READY', message: '插件尚未完成握手' } });
  await tick(); await tick();
  assert.equal(allOf(h, 'tss:handshake').length, 2, '应重新发起一次握手');

  // 宿主重新 ready → SDK 应重试原调用（新 id、同 method/args）
  h.send({ type: 'tss:ready', theme: {} });
  await tick(); await tick();
  const retry = allOf(h, 'tss:invoke').filter((m) => m.id !== first.id).pop();
  assert.ok(retry, '应重试原调用');
  assert.equal(retry.method, first.method);
  assert.deepEqual(retry.args, first.args);

  h.send({ type: 'tss:response', id: retry.id, ok: true, result: { ok: 1 } });
  assert.deepEqual(await p, { ok: 1 }, '原 Promise 应拿到重试结果（不再 unhandled rejection）');
});

test('多次并发失败共用一次重新握手（不产生握手风暴）', async () => {
  const h = bootSdk();
  h.send({ type: 'tss:ready', theme: {} });
  const p1 = h.tss.system.getOverview();
  const p2 = h.tss.task.list();
  await tick();
  const invs = allOf(h, 'tss:invoke');
  assert.equal(invs.length, 2);

  invs.forEach((m) => h.send({ type: 'tss:response', id: m.id, ok: false, error: { code: 'NOT_READY', message: '插件尚未完成握手' } }));
  await tick(); await tick();
  assert.equal(allOf(h, 'tss:handshake').length, 2, '两次失败只补一次握手');

  h.send({ type: 'tss:ready', theme: {} });
  await tick(); await tick();
  const retries = allOf(h, 'tss:invoke').filter((m) => !invs.includes(m));
  assert.equal(retries.length, 2, '两个调用都应重试');
  retries.forEach((m) => h.send({ type: 'tss:response', id: m.id, ok: true, result: m.method }));
  assert.equal(await p1, 'system.getOverview');
  assert.equal(await p2, 'task.list');
});

test('重试仍 NOT_READY 时按原错误 reject，不再无限重试', async () => {
  const h = bootSdk();
  h.send({ type: 'tss:ready', theme: {} });
  const p = h.tss.system.getOverview();
  await tick();
  const first = lastOf(h, 'tss:invoke');

  h.send({ type: 'tss:response', id: first.id, ok: false, error: { code: 'NOT_READY', message: '插件尚未完成握手' } });
  await tick(); await tick();
  h.send({ type: 'tss:ready', theme: {} });
  await tick(); await tick();
  const retry = allOf(h, 'tss:invoke').filter((m) => m.id !== first.id).pop();
  assert.ok(retry);

  h.send({ type: 'tss:response', id: retry.id, ok: false, error: { code: 'NOT_READY', message: '插件尚未完成握手' } });
  await assert.rejects(p, (e: any) => e.code === 'NOT_READY');
  await tick();
  assert.equal(allOf(h, 'tss:handshake').length, 2, '不得再次握手（防死循环）');
});

test('重新握手后自动补订阅已登记的 TCP 通道（replay=false）', async () => {
  const h = bootSdk();
  h.send({ type: 'tss:ready', theme: {} });
  await h.tss.tcp.subscribe('GetTaskList', () => {});
  await tick();
  const subs = allOf(h, 'tss:subscribe').filter((m) => m.channel === 'GetTaskList');
  assert.equal(subs.length, 1);
  assert.equal(subs[0].replay, true, '首次订阅回放历史');

  h.send({ type: 'tss:ready', theme: {} });
  await tick();
  const subs2 = allOf(h, 'tss:subscribe').filter((m) => m.channel === 'GetTaskList');
  assert.equal(subs2.length, 2, '重新握手后应补订阅');
  assert.equal(subs2[1].replay, false, '补订阅不回放（页面状态还在，避免重复消费）');
});

test('宿主不回应握手时 whenReady 超时 reject NOT_READY（不永久 pending）', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const h = bootSdk();
  // 不发送 tss:ready：模拟宿主未注册该插件 iframe / 映射错乱
  const p = h.tss.system.getOverview().then(
    () => 'resolved',
    (e: any) => e && e.code
  );
  t.mock.timers.tick(10001);
  assert.equal(await p, 'NOT_READY');
});

test('SDK 版本与自愈行为同步（meta.sdkVersion 必须等于 SDK 源码里的版本）', () => {
  // 不写死版本号：SDK 每次加能力都会升版本（1.1.1 → 1.2.0 → 1.3.0…），
  // 写死会让护栏随 SDK 升级"假失败"。这里改为与源码自身的版本常量比对。
  const m = SDK_SRC.match(/sdkVersion:\s*'([^']+)'/);
  assert.ok(m, 'SDK 源码里找不到 sdkVersion 常量');
  const h = bootSdk();
  assert.equal(h.tss.meta.sdkVersion, m![1]);
});
