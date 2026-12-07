/**
 * 首次使用指引 + 扫描URL右键菜单清理 护栏（2026-10-20）
 *
 * 覆盖：
 *   ① localStorage 标记：未看过 → false，标记后 → true；存储异常按“已看过”处理（不阻塞启动）；
 *   ② App 把「首次自动弹 + 关于里重看」接到位；
 *   ③ 扫描URL 右键的「开始任务/打开任务/导出任务」三个假入口已删除；
 *   ④ 中英语言包都有 Onboarding 全部步骤与 About.Guide。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  ONBOARDING_SEEN_KEY,
  hasSeenOnboarding,
  markOnboardingSeen,
} from '../src/components/js/utils/onboarding.ts';

const read = (rel: string): string =>
  readFileSync(new URL(rel, import.meta.url), 'utf8');

test('首次指引标记：未看过 / 看完 / 存储异常', () => {
  const mem = new Map<string, string>();
  const store = {
    getItem: (k: string) => mem.get(k) ?? null,
    setItem: (k: string, v: string) => { mem.set(k, v); },
  };
  assert.equal(hasSeenOnboarding(store), false);
  markOnboardingSeen(store);
  assert.equal(mem.get(ONBOARDING_SEEN_KEY), '1');
  assert.equal(hasSeenOnboarding(store), true);

  // 存储抛错：视为已看过，避免每次启动都弹
  const broken = {
    getItem: () => { throw new Error('denied'); },
    setItem: () => { throw new Error('denied'); },
  };
  assert.equal(hasSeenOnboarding(broken), true);
  assert.doesNotThrow(() => markOnboardingSeen(broken));
});

test('App 接线：启动完成后自动弹（仅首次）+ 关于里重看 + 关闭即记标记', () => {
  const app = read('../src/App.vue');
  assert.ok(app.includes("import OnboardingGuide from '@/components/OnboardingGuide.vue'"));
  assert.ok(app.includes('hasSeenOnboarding()'), '启动完成后必须判断是否首次');
  assert.ok(app.includes('markOnboardingSeen()'), '关闭/跳过时必须写已看过标记');
  assert.ok(app.includes('@open-guide="onAboutOpenGuide"'), '关于弹窗需接 open-guide');
  assert.ok(app.includes('<OnboardingGuide'), '主界面需挂载指引组件');
  // 顶部原生菜单「关于 → 帮助」入口（2026-10-20）：主进程发事件 → 渲染层重开指引
  assert.ok(app.includes('onShowOnboardingGuide'), 'App 必须订阅 show-onboarding-guide');
  const win = read('../electron/eleMain/Windowmanager.ts');
  assert.ok(win.includes("sendToWindow(mainWindow, 'show-onboarding-guide')"), '原生菜单缺少帮助入口事件');
  assert.ok(win.includes("t('MainGui.Help', '帮助')"), '菜单帮助项必须走语言包');
  const preload = read('../electron/preload.ts');
  assert.ok(preload.includes("ipcRenderer.on('show-onboarding-guide'"), 'preload 缺少 show-onboarding-guide 桥接');
});

test('扫描URL 右键：开始任务/打开任务/导出任务 三个假入口已删除', () => {
  const src = read('../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue');
  for (const k of ['common.startTask', 'common.openTask', 'common.exportTask']) {
    assert.ok(!src.includes(k), `仍残留未实现菜单项：${k}`);
  }
  for (const fn of ['function startTask', 'function openTask', 'function exportTask']) {
    assert.ok(!src.includes(fn), `仍残留空实现：${fn}`);
  }
});

test('中英语言包：Onboarding 七步齐全 + About.Guide + MainGui.Help', () => {
  for (const lang of ['cn', 'en']) {
    const pack = JSON.parse(read(`../GuiConfig/language/${lang}.json`)) as Record<string, any>;
    const on = pack.Onboarding;
    assert.ok(on, `${lang}: 缺少 Onboarding 节点`);
    for (const k of ['Title', 'StepLabel', 'Prev', 'Next', 'Done', 'Skip', 'ReopenHint', 'Copy', 'Copied']) {
      assert.equal(typeof on[k], 'string', `${lang}: Onboarding.${k} 缺失`);
    }
    for (let i = 1; i <= 7; i++) {
      assert.equal(typeof on[`Step${i}`]?.Title, 'string', `${lang}: Step${i}.Title 缺失`);
      assert.equal(typeof on[`Step${i}`]?.Body, 'string', `${lang}: Step${i}.Body 缺失`);
    }
    assert.equal(typeof pack.About?.Guide, 'string', `${lang}: About.Guide 缺失`);
    assert.equal(typeof pack.MainGui?.Help, 'string', `${lang}: MainGui.Help 缺失（原生菜单多语言）`);
  }
});
