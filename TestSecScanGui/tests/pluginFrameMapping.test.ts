/**
 * 插件 iframe 归属 / 资源缓存 / 握手超时护栏（2026-10-23）
 *
 * 真实故障：sqlmap 插件页一直显示「刷新中」，所有按钮无效；设置里扫描节点明明在线。
 * 根因三层叠加：
 *   ① Vue 用 `:key="index"` 渲染插件 iframe，列表变化后 iframe 元素被复用，
 *      旧的 pluginFrames 映射未清理 ⇒ sqlmap 的 message 被归到已不存在的
 *      plugin-hostsdns-0001 ⇒ 握手永不完成；
 *   ② tss-plugin:// 自定义协议未禁缓存，更新插件后可能拿到
 *      「新 index.html + 旧 app.js」混合版本 ⇒ 模板引用新字段直接渲染失败；
 *   ③ SDK whenReady() 没有超时 ⇒ 上面两种情况都会让页面永久 pending。
 *
 * 本文件用源码级护栏钉住三处修复，防止回归。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const ROOT = new URL('../../', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(ROOT, rel), 'utf8');

test('iframe 映射：按 pluginId 绑定、重排不误删、握手按声明的 pluginId 归属', () => {
  const host = read('TestSecScanGui/src/plugin/pluginHost.ts');
  assert.ok(host.includes('if (frame === iframe && id !== pluginId) pluginFrames.delete(id)'),
    'attachPluginFrame 必须清理同一 iframe 元素上的其它 id 旧映射');
  assert.ok(host.includes('iframe 为 null 时**不删除**映射'),
    'attachPluginFrame 不能在 Vue 传 null 时删除映射（会误删刚建立的新映射）');
  assert.ok(host.includes('const claimed ='),
    'attachMessageListener 必须优先使用 handshake 自带的 pluginId');
  assert.ok(host.includes('id === claimed'),
    '握手归属必须优先匹配消息声明的 pluginId');

  const app = read('TestSecScanGui/src/App.vue');
  assert.ok(app.includes(':key="plugin.pluginId"'),
    '插件 iframe 必须按 pluginId 设 key，不能按数组下标复用元素');
});

test('tss-plugin:// 资源必须 no-store，避免新旧产物混合加载', () => {
  const proto = read('TestSecScanGui/electron/eleMain/plugin/pluginProtocol.ts');
  assert.ok(proto.includes("'Cache-Control': 'no-store"),
    '插件协议必须返回 Cache-Control: no-store');
  assert.ok(proto.includes('headers: NO_STORE_HEADERS'),
    'SDK / HTML / 静态资源 / 错误响应都必须带 NO_STORE_HEADERS');
});

test('SDK 握手必须有超时（宿主不回 ready 时不能永久 pending）', () => {
  const sdk = read('TestSecScanGui/plugins-sdk/tss-sdk.js');
  assert.ok(sdk.includes('var READY_TIMEOUT = 10000'), 'SDK 必须定义首次握手超时');
  assert.ok(sdk.includes("makeError('NOT_READY'"), '握手超时必须 reject NOT_READY');
  assert.match(sdk, /sdkVersion:\s*'1\.10\.[1-9]/, 'SDK 必须为 1.10.1+');
});
