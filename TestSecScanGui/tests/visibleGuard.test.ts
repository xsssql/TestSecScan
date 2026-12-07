/**
 * 后台面板定时器「可见性守卫」护栏（2026-10-08 新增）
 *
 * 背景（用户反馈）："GUI 一启动 node.exe 与 electron 进程 CPU 都很高"。
 * 根因之一是 **App.vue 的功能区用 `v-show` 常驻挂载全部页签面板**（切页不销毁、保留状态），
 * 于是每个面板 `onMounted` 里启动的定时器在启动那一刻就全部开跑、此后一直跑，即便面板
 * 被 `display:none` 藏起来：
 *   - 1s 时钟（Overview / Dnslog×4 / InterceptTab …）每跳触发一次响应式更新 ⇒ 白白重渲染；
 *   - 5s/30s 轮询（TaskList / Dnslog×4 / ScanLog / McpConfigPanel …）每跳一次 IPC+TCP 往返
 *     ⇒ 渲染进程、主进程、控制器一起被无谓唤醒。
 *
 * 本文件把两件事钉住：
 *   A. 判定语义正确（隐藏→跳过；可见→照跑；取不到元素→按可见处理，绝不误杀功能）；
 *   B. 热路径**确实接上了**守卫（源码接线断言 —— 否则"改了工具没人用"会静默退回到全量空转）。
 *
 * 运行：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/visibleGuard.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { isElementHidden, guardVisibleWith } from '../src/components/js/utils/visibility.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string): string => readFileSync(p(rel), 'utf8');

// 元素替身：offsetParent != null ⇒ 可见；null + rects 空 ⇒ 隐藏（display:none）
const shown = (): any => ({ isConnected: true, offsetParent: {}, getClientRects: () => [{}] });
const hidden = (): any => ({ isConnected: true, offsetParent: null, getClientRects: () => [] });

test('isElementHidden：display:none / 未挂载 / 取不到元素 的判定', () => {
  assert.equal(isElementHidden(shown()), false, '有盒的元素应判为可见');
  assert.equal(isElementHidden(hidden()), true, 'v-show 隐藏（无盒）应判为不可见');
  assert.equal(isElementHidden(null), false, '取不到元素必须按可见处理（不能误杀功能）');
  assert.equal(isElementHidden(undefined), false, '取不到元素必须按可见处理');
  assert.equal(isElementHidden({ isConnected: false }), true, '已从 DOM 摘除应判为不可见');
  // position:fixed 祖先会让 offsetParent 为 null，但元素有布局矩形 ⇒ 必须判为可见
  assert.equal(isElementHidden({ isConnected: true, offsetParent: null, getClientRects: () => [{}] }), false,
    'offsetParent 为空但有布局矩形（fixed 祖先）不得误判为隐藏');
});

test('guardVisibleWith：隐藏期间不执行、可见期间原样执行（含参数与返回值）', () => {
  let vis = false;
  let calls = 0;
  const fn = (a: number, b: string): string => { calls++; return `${a}${b}`; };
  const guarded = guardVisibleWith(fn, () => (vis ? shown() : hidden()));

  assert.equal(guarded(1, 'x'), undefined, '隐藏时不应执行（否则后台面板继续 IPC/重渲染）');
  assert.equal(calls, 0, '隐藏时回调不得被调用');
  vis = true;
  assert.equal(guarded(1, 'x'), '1x', '可见时必须原样执行并返回原值');
  assert.equal(calls, 1, '可见时应恰好执行一次');
  vis = false;
  guarded(2, 'y');
  assert.equal(calls, 1, '再次隐藏后应继续跳过');
});

test('guardVisibleWith：元素惰性解析（重挂载换元素后仍按新元素判定）', () => {
  let el: any = hidden();
  let hits = 0;
  const guarded = guardVisibleWith(() => { hits++; }, () => el);
  guarded();
  assert.equal(hits, 0, '初始隐藏应跳过');
  el = shown();          // 模拟 v-show 打开 / 组件重挂载换了根元素
  guarded();
  assert.equal(hits, 1, '换元素后必须按新元素判定（惰性解析）');
});

test('热路径定时器必须接上可见性守卫（接线护栏）', () => {
  // 期待：这些"v-show 常驻 + 短周期"的面板，其 interval 回调都要经过 guardVisible
  const cases: Array<{ file: string; needles: string[] }> = [
    { file: '../src/components/Overview.vue', needles: ['setInterval(guardVisible(updateTime), 1000)'] },
    { file: '../src/components/TaskList.vue', needles: [
      'setInterval(guardVisible(fetchCurrentPage), 60000)',
      'setInterval(guardVisible(pollActiveTaskProgress), 5000)',
      'setInterval(guardVisible(pollAiProgress), 5000)',
    ] },
    { file: '../src/components/ScanLog.vue', needles: ['30000)'] },
    { file: '../src/components/McpConfigPanel.vue', needles: ['setInterval(guardVisible(() => { void loadSessions(); }), 5000)'] },
    { file: '../src/components/subcomponent/Dnslog/DnslogRecordPanel.vue', needles: [
      'window.setInterval(guardVisible(loadRecords), 5000)',
      'window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)',
    ] },
    { file: '../src/components/subcomponent/Dnslog/IcmpRecordPanel.vue', needles: [
      'window.setInterval(guardVisible(loadRecords), 5000)',
      'window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)',
    ] },
    { file: '../src/components/subcomponent/Dnslog/TcpPortPanel.vue', needles: [
      'window.setInterval(guardVisible(loadRecords), 5000)',
      'window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)',
    ] },
    { file: '../src/components/subcomponent/Dnslog/UdpPortPanel.vue', needles: [
      'window.setInterval(guardVisible(loadRecords), 5000)',
      'window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)',
    ] },
    { file: '../src/components/subcomponent/NewWebTask/InterceptTab.vue', needles: [
      'setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)',
    ] },
  ];
  for (const c of cases) {
    const src = read(c.file);
    assert.ok(src.includes("from '@/composables/useVisibleGuard'"),
      `${c.file} 未引入 useVisibleGuard（定时器会退回后台全量空转）`);
    // ★ 必须"setup 同步期建工厂"：直接 import 一个 guardVisible 函数并在回调里调用是**无效**的 ——
    // watch 回调是 scheduler job（flushJobs 里 callWithErrorHandling(job, job.i, ...) 不设置
    // currentInstance），getCurrentInstance() 恒 null ⇒ 守卫静默失效、且不报任何错。
    assert.ok(/const guardVisible = useVisibleGuard\(\)/.test(src),
      `${c.file} 必须在 setup 同步期建守卫工厂（const guardVisible = useVisibleGuard()）`);
    assert.ok(!/import\s*\{\s*guardVisible\s*\}/.test(src),
      `${c.file} 不应直接 import guardVisible（那是旧签名：回调里取不到 currentInstance）`);
    assert.ok(!/setInterval\((?!guardVisible)/.test(src.replace(/window\.setInterval\(/g, 'setInterval(')),
      `${c.file} 仍有未加守卫的 setInterval（每个后台定时器都会在启动后一直唤醒进程）`);
    for (const n of c.needles) {
      assert.ok(src.includes(n), `${c.file} 缺少接线：${n}`);
    }
  }
});

test('守卫工具本身不得依赖 Vue（纯函数可单测；Vue 入口单独放 composables）', () => {
  const pure = read('../src/components/js/utils/visibility.ts');
  assert.ok(!/from ['"]vue['"]/.test(pure), 'visibility.ts 不应依赖 vue（否则无法在无渲染环境单测）');
  const vueEntry = read('../src/composables/useVisibleGuard.ts');
  assert.ok(/getCurrentInstance/.test(vueEntry), 'Vue 入口应通过 getCurrentInstance 解析组件根元素');
});

test('Vue 入口必须在 setup 期取实例（★ watch 回调里 getCurrentInstance 恒为 null）', () => {
  const src = read('../src/composables/useVisibleGuard.ts');
  const atInstance = src.indexOf('getCurrentInstance()');
  const atReturn = src.indexOf('return function guardVisible');
  assert.ok(atInstance > -1 && atReturn > -1, '入口结构应为：setup 期取实例 → 返回 guard 工厂');
  assert.ok(atInstance < atReturn,
    'getCurrentInstance() 必须写在工厂**外面**（setup 同步期）。若写进 guard 内部，' +
    '在 watch/异步回调里调用会拿到 null ⇒ 守卫静默失效（CPU 优化无效且无任何报错）');
  // 取不到根元素/多根组件时：回落到 isElementHidden(null) === false ⇒ 按可见处理 ⇒ 原样执行
  assert.ok(/\?\?\s*null/.test(src), '根元素解析必须回落到 null（isElementHidden(null)=false ⇒ 绝不禁跑功能）');
});
