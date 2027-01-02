/**
 * pluginStateChip.test.ts —— 插件页「状态芯片 = 插件启用状态」护栏（2026-10-13）
 *
 * 用户要求：插件页头部的状态芯片要显示**插件的状态（启用/禁用）**，
 * 不要显示控制器连接状态（离线 / 已连接 / 未连接）。本轮改到三处插件页：
 *   · plugin-hostsdns-0001：`.ahm-state`（原 已连接/未连接）
 *   · plugin-tcpmon-0001 ：`.acm-state`（原 已连接/未连接；断链改为**仅断链时**出现的告警芯片）
 *   · plugin-sqlmap      ：`.sq-hero-status`（原 运行中/空闲/离线）
 *
 * 本护栏钉住四件事：
 *  1. 宿主提供 `system.getPluginState`，且**按调用方 pluginId 取**（插件查不到别人的状态）；
 *  2. 宿主在启用状态变化时**推送** `plugin:state`，且 SDK 订阅的事件名与之一致
 *     —— 3.601 的教训：只有查询没有推送 ⇒ 插件拿到的是一次性快照，会静默陈旧（"死订阅"）；
 *  3. 三个插件页都从 `tss.system.getPluginState` 取值渲染「已启用/已停用」，
 *     且头部芯片不再绑定 tcp 连接状态；
 *  4. 三处副本（控制器 build / GUI 运行时 / GuiConfig 安装副本）产物逐字节一致。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const WS = fileURLToPath(new URL('../..', import.meta.url));
const GUI = join(WS, 'TestSecScanGui');
const HOST = join(GUI, 'src', 'plugin', 'pluginHost.ts');
const SDK = join(GUI, 'plugins-sdk', 'tss-sdk.js');

/** 插件页三处副本的路径（控制器包 build / GUI 运行时 plugins / GuiConfig 安装副本） */
const COPIES: Record<string, string[]> = {
  'plugin-hostsdns-0001': [
    join(WS, 'TestSecController', 'CtlConfig', 'plugins', 'plugin-hostsdns-0001', 'Plugin', 'gui', 'plugin-hostsdns-0001', 'build'),
    join(GUI, 'plugins', 'plugin-hostsdns-0001'),
    join(GUI, 'GuiConfig', 'plugins', 'plugin-hostsdns-0001'),
  ],
  'plugin-tcpmon-0001': [
    join(WS, 'TestSecController', 'CtlConfig', 'plugins', 'plugin-tcpmon-0001', 'Plugin', 'gui', 'plugin-tcpmon-0001', 'build'),
    join(GUI, 'plugins', 'plugin-tcpmon-0001'),
    join(GUI, 'GuiConfig', 'plugins', 'plugin-tcpmon-0001'),
  ],
};

function read(p: string): string {
  assert.ok(existsSync(p), `文件不存在: ${p}`);
  return readFileSync(p, 'utf-8');
}

function srcOf(uuid: string, rel: string): string {
  return read(join(WS, 'TestSecController', 'CtlConfig', 'plugins', uuid, 'Plugin', 'gui', uuid, 'source', 'src', rel));
}

test('宿主提供 system.getPluginState，且只返回调用方自己的状态', () => {
  const host = read(HOST);
  assert.ok(host.includes("'system.getPluginState'"), '宿主需实现 system.getPluginState（插件页状态芯片的数据源）');
  assert.ok(host.includes('isPluginEnabled(ctx.pluginId)'),
    '插件启用状态必须按**调用方** pluginId 取（否则插件能查别人的状态）');
});

test('启用状态变化必须推送给插件，且 SDK 订阅名与宿主推送名一致（防"死订阅"）', () => {
  const host = read(HOST);
  const sdk = read(SDK);
  assert.ok(host.includes("bridge?.pushEvent(pluginId, 'plugin:state'"),
    'setPluginEnabled 必须 pushEvent(plugin:state)：只改宿主内部表、不推送 ⇒ onPluginStateChange 永远不触发');
  assert.ok(sdk.includes("invoke('system.getPluginState')"), 'SDK 需暴露 tss.system.getPluginState');
  assert.ok(sdk.includes("onEvent('plugin:state'"), 'SDK 的 onPluginStateChange 需订阅 plugin:state（与宿主推送名一致）');
});

test('hostsdns 插件页：状态芯片 = 插件启用状态（不再绑 tcp 连接状态）', () => {
  const app = srcOf('plugin-hostsdns-0001', 'App.vue');
  const i18n = srcOf('plugin-hostsdns-0001', 'i18n.ts');
  assert.ok(app.includes('getPluginState'), 'App.vue 需通过 tss.system.getPluginState 取插件状态');
  assert.ok(app.includes('onPluginStateChange'), 'App.vue 需订阅 onPluginStateChange（状态变化即时反映）');
  assert.ok(/pluginEnabled \? t\.stateOn : t\.stateOff/.test(app), '状态芯片文案需取 stateOn/stateOff（已启用/已停用）');
  assert.ok(app.includes('t.stateTip'), '状态芯片需带气球说明（与插件商店同源、停用入口）');
  assert.ok(!/tcpConnected \? t\.statusOn/.test(app) && !app.includes('t.statusOn'),
    '头部芯片不得再显示 tcp 连接状态（用户要求改为插件状态）');
  assert.ok(!app.includes('getTcpStatus'), 'hostsdns 头部已不用 tcp 连接状态，订阅应一并删除');
  for (const k of ['stateOn', 'stateOff', 'stateTip']) {
    assert.ok(i18n.includes(k), `词典需提供 ${k}`);
  }
});

test('tcpmon 插件页：状态芯片 = 插件启用状态 + 断链仅作告警芯片', () => {
  const app = srcOf('plugin-tcpmon-0001', 'App.vue');
  const i18n = srcOf('plugin-tcpmon-0001', 'i18n.ts');
  assert.ok(app.includes('getPluginState') && app.includes('onPluginStateChange'), 'tcpmon 同样接插件状态（查询 + 订阅）');
  assert.ok(/pluginEnabled \? t\.stateOn : t\.stateOff/.test(app), '状态芯片文案需取 stateOn/stateOff');
  // 断链提示保留，但只在真正断链时出现（v-if），且文案明说"控制器未连接"，不冒充插件状态
  assert.ok(/v-if="!tcpConnected"/.test(app), '断链告警芯片需 v-if="!tcpConnected"（正常时不存在）');
  assert.ok(app.includes('t.ctlOff'), '断链告警文案取 ctlOff（控制器未连接）');
  assert.ok(app.includes('.acm-state.warn'), '告警芯片需独立样式（红），不与"已停用"的中性灰混用');
  assert.ok(!/tcpConnected \? t\.statusOn/.test(app), '头部芯片不得再以连接状态作为插件状态');
  for (const k of ['stateOn', 'stateOff', 'ctlOff', 'ctlOffTip']) {
    assert.ok(i18n.includes(k), `词典需提供 ${k}`);
  }
});

test('sqlmap 插件页：状态芯片 = 插件启用状态（原运行态汇总改由运行状态表承担）', () => {
  // 2027-01-02：读 dev 副本（git 跟踪的事实源）。GuiConfig/plugins 是本机安装缓存，
  // GUI 对账清理（plugin:reconcile-ghosts）会整目录删掉，不能当断言依据。
  const idx = read(join(GUI, 'plugins', 'plugin-sqlmap', 'index.html'));
  const app = read(join(GUI, 'plugins', 'plugin-sqlmap', 'app.js'));
  assert.ok(/pluginEnabled \? i18n\.stateOn : i18n\.stateOff/.test(idx), 'hero 芯片需渲染 stateOn/stateOff');
  assert.ok(!/i18n\.stale : i18n\.idle/.test(idx), 'hero 芯片不得再渲染运行态汇总（运行中/空闲/离线）');
  assert.ok(app.includes('getPluginState'), 'app.js 需接 tss.system.getPluginState');
  assert.ok(app.includes('onPluginStateChange'), 'app.js 需订阅 onPluginStateChange');
  assert.ok(app.includes('stalePrefix'), '运行状态表的"最后上报 · 离线"（节点数据陈旧）应保留');
});

test('插件页三处副本产物一致（控制器 build / GUI 运行时 / GuiConfig 安装副本）', () => {
  for (const [uuid, dirs] of Object.entries(COPIES)) {
    const existing = dirs.filter((d) => existsSync(join(d, 'index.html')));
    assert.ok(existing.length >= 2, `${uuid}: 至少应有两处副本可比对`);
    const bundles = existing.map((d) => {
      const assets = join(d, 'assets');
      const js = readdirSync(assets).filter((f) => f.endsWith('.js'));
      assert.equal(js.length, 1, `${d} 的 assets 下应恰好一个 js bundle`);
      return {
        dir: d,
        html: read(join(d, 'index.html')),
        js: read(join(assets, js[0])),
        css: read(join(assets, readdirSync(assets).find((f) => f.endsWith('.css')) as string)),
      };
    });
    const first = bundles[0];
    for (const b of bundles.slice(1)) {
      assert.equal(b.html, first.html, `${uuid}: ${b.dir} 的 index.html 与 ${first.dir} 不一致（需重拷 dist）`);
      assert.equal(b.js, first.js, `${uuid}: ${b.dir} 的 js bundle 与 ${first.dir} 不一致（需重拷 dist）`);
      assert.equal(b.css, first.css, `${uuid}: ${b.dir} 的 css 与 ${first.dir} 不一致（需重拷 dist）`);
    }
  }
});
