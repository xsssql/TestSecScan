/**
 * themeManager 主题基底标记（data-tss-base）的单元测试（2026-09-27）
 *
 * 背景：宿主整套暗色规则挂在 html[data-tss-base='dark'] 下，插件暗色主题
 * （base='dark'，如「暗夜蓝」）激活时必须同样置位，否则宿主界面仍是白天配色。
 * 用最小 document stub 跑纯逻辑，不依赖真实 DOM。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';

// ── 最小 DOM stub（themeManager 只用到这几个面） ──────────────
const docStub: any = {
  documentElement: { dataset: {} as Record<string, string> },
  head: { appendChild(_el: unknown) { /* 收集即可 */ } },
  createElement() {
    return { setAttribute() { /* noop */ }, textContent: '', disabled: false, remove() { /* noop */ } };
  },
};
(globalThis as any).document = docStub;

const { setTheme, registerPluginTheme, unregisterPluginThemes, getTheme, cycleTheme, initTheme } =
  await import('../src/theme/themeManager.ts');

const base = (): string => docStub.documentElement.dataset.tssBase ?? '';

test('内置 light：data-theme=light 且基底为 light', () => {
  setTheme('light');
  assert.equal(getTheme(), 'light');
  assert.equal(base(), 'light');
});

test('内置 dark：基底置为 dark', () => {
  setTheme('dark');
  assert.equal(getTheme(), 'dark');
  assert.equal(base(), 'dark');
});

test('插件暗色主题（base=dark）：激活时基底同样为 dark（暗夜蓝场景）', () => {
  registerPluginTheme({ name: 'midnight-blue', label: '暗夜蓝', base: 'dark', css: 'x{}', pluginId: 'plugin-theme-0001' });
  setTheme('midnight-blue');
  assert.equal(getTheme(), 'midnight-blue');
  assert.equal(base(), 'dark');
});

test('插件浅色主题（base=light）：基底回 light', () => {
  registerPluginTheme({ name: 'paper', label: '纸白', base: 'light', css: 'x{}', pluginId: 'plugin-x' });
  setTheme('paper');
  assert.equal(base(), 'light');
});

test('卸载正在使用的插件暗色主题：回退 light 且基底同步', () => {
  setTheme('midnight-blue');
  unregisterPluginThemes('plugin-theme-0001');
  assert.equal(getTheme(), 'light');
  assert.equal(base(), 'light');
});

test('循环切换包含已注册插件主题，且基底随 base 正确变化', () => {
  registerPluginTheme({ name: 'midnight-blue', label: '暗夜蓝', base: 'dark', css: 'x{}', pluginId: 'plugin-theme-0001' });
  setTheme('light');
  // 注册顺序（Map 保序，重新注册的 midnight-blue 追加尾部）：paper → midnight-blue
  assert.equal(cycleTheme(), 'dark');
  assert.equal(base(), 'dark');
  assert.equal(cycleTheme(), 'paper');
  assert.equal(base(), 'light');
  assert.equal(cycleTheme(), 'midnight-blue');
  assert.equal(base(), 'dark');
  assert.equal(cycleTheme(), 'light');
  assert.equal(base(), 'light');
});

test('initTheme 恢复内置主题（localStorage 缺失时回 light）', () => {
  // 本 stub 未实现 localStorage → 走 catch 分支，saved=null → light
  initTheme();
  assert.equal(getTheme(), 'light');
  assert.equal(base(), 'light');
});
