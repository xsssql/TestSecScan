/**
 * 重放 / 爆破：安全测试代理 + 首次显示刷新 + 代理提示 护栏（2026-10-20）
 *
 * 这几类问题都"不报错"：
 *   ① 代理字段读错（CaptureDownProxyAddress vs SecTestProxyAddress）→ 用户设置后不生效；
 *   ② 重放页签隐藏时创建 CodeMirror → 切回来空白，必须手动切响应再切请求；
 *   ③ HTTP 按钮旁缺少下游代理入口提示。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (rel: string): string =>
  readFileSync(new URL(rel, import.meta.url), 'utf8');

const REPLAY_MODULE = '../src/components/ReplayModule.vue';
const REPLAY_HTTP = '../src/components/subcomponent/Replay/ReplayHTTP.vue';
const BRUTE_MODULE = '../src/components/BruteForceModule.vue';
const BRUTE_PACKET_TAB = '../src/components/subcomponent/BruteForce/BrutePacketTab.vue';

test('重放/爆破的代理都取「安全测试代理地址」，不再取抓包下行代理', () => {
  for (const [name, file] of [['重放', REPLAY_MODULE], ['爆破', BRUTE_MODULE]] as const) {
    const src = read(file);
    assert.ok(src.includes('UUIDConf?.SecTestProxyAddress'), `${name}：必须读 SecTestProxyAddress`);
    assert.ok(!src.includes('UUIDConf?.CaptureDownProxyAddress'), `${name}：不得再读 CaptureDownProxyAddress`);
  }
});

test('爆破：节点模式与试跑都把 ProxyUrl 下发（本地/远程同一口径）', () => {
  const gui = read(BRUTE_MODULE);
  const hits = gui.match(/ProxyUrl:\s*GConfig\.proxyUrl \|\| ''/g) || [];
  assert.ok(hits.length >= 2, `正式爆破与试跑都要带 ProxyUrl，实际 ${hits.length} 处`);
  // 2026-12-03：签名追加第 4 参「真实连接地址」覆写（targetHost）——本意不变：
  // 本机直发必须走同一代理，第 3 参仍是 GConfig.proxyUrl
  const guiLocal = gui.match(/sendLocalRequest\(req, isHttps\.value, GConfig\.proxyUrl \|\| ''(?:, mainStepForWire\(\)\?\.targetHost \|\| '')?\)/g) || [];
  assert.equal(guiLocal.length, 1, '本机直发也必须走同一代理');

  const wire = read('../src/components/js/utils/bruteForce/bruteTypes.ts');
  assert.ok(/interface HttpBruteWire[\s\S]*?ProxyUrl\?: string/.test(wire), 'HttpBruteWire 缺 ProxyUrl');
  assert.ok(/interface HttpBruteDryRunWire[\s\S]*?ProxyUrl\?: string/.test(wire), 'HttpBruteDryRunWire 缺 ProxyUrl');

  const goConf = read('../../TestSecScanClient/confType/conf.go');
  assert.ok(/type HttpBruteData struct[\s\S]*?ProxyUrl\s+string/.test(goConf), '节点 HttpBruteData 缺 ProxyUrl（两端镜像）');
  assert.ok(/type HttpBruteDryRunData struct[\s\S]*?ProxyUrl string/.test(goConf), '节点 HttpBruteDryRunData 缺 ProxyUrl');

  const goBrute = read('../../TestSecScanClient/scanFun/HttpBrute.go');
  assert.ok(goBrute.includes('t.cfg.ProxyUrl'), '节点发包必须透传 ProxyUrl');
  assert.ok(/bruteSend\((?:reqText|sendText), isHttps, t\.cfg\.TimeoutSec, charset, t\.cfg\.ProxyUrl, targetHost\)/.test(goBrute),
    'sendStep 必须把 ProxyUrl 交给 bruteSend（2026-12-03 起末尾追加 targetHost 覆写参）');

  // 远程重放：节点侧曾把代理写死成空串，GUI 传了也不生效
  const goReplay = read('../../TestSecScanClient/scanFun/HttpReplay.go');
  assert.ok(goReplay.includes('replayHttp.ProxyUrl'), '节点 httpReplay 必须使用 GUI 下发的 ProxyUrl');
});

test('重放：模块可见时主动 refresh（修复“切回来请求框空白”）', () => {
  const mod = read(REPLAY_MODULE);
  assert.ok(/active:\s*\{\s*type:\s*Boolean/.test(mod), 'ReplayModule 需接收 active');
  assert.ok(mod.includes('httpRef.value?.refreshEditors?.()'), '可见时必须调用子组件 refreshEditors');

  const app = read('../src/App.vue');
  assert.ok(app.includes('<ReplayModule :active="selectedTab === 6"/>'), 'App 需把可见性传给重放模块');

  const http = read(REPLAY_HTTP);
  assert.ok(http.includes('function refreshEditors'), 'ReplayHTTP 缺 refreshEditors');
  assert.ok(/refreshEditors,[\s\S]*?\}\)/.test(http), 'refreshEditors 必须 defineExpose');
});

test('两个 HTTP 按钮后都有“下游代理设置入口”气泡提示', () => {
  for (const [name, file] of [['重放', REPLAY_HTTP], ['爆破', BRUTE_PACKET_TAB]] as const) {
    const src = read(file);
    assert.ok(src.includes("common.downstreamProxyTip"), `${name}：缺少提示文案接线`);
    assert.ok(src.includes("import TipDot from '@/components/common/TipDot.vue'"), `${name}：未引入 TipDot`);
    assert.ok(/<\/(?:label|span)>\s*<TipDot :tip="\$t\('common\.downstreamProxyTip'\)" \/>/.test(src) ||
      src.includes("<TipDot :tip=\"$t('common.downstreamProxyTip')\" />"), `${name}：TipDot 未放在 HTTP 按钮后`);
  }
});
