/**
 * pluginThemePersist.test.ts —— 主题持久化 & 第三方主题插件不得自动激活（2026-09-28）
 *
 * 事故（用户报障）：在主题中心选 light（或系统总览右上角切过主题）后，**重启 GUI 又变成
 * 「科技高级蓝」**。根因不是没存住，而是**被插件顶掉**：
 *   宿主 App.vue 的插件标签页用 `v-show` 渲染，**全部插件 iframe 在 GUI 启动时就已挂载**，
 *   而 plugin-techblue-0001 的 onMounted 里有一句"后安装优先"的
 *   `tss.theme.activate('tech-blue')` ⇒ 每次启动都强切主题并覆盖 localStorage 里的用户选择。
 *
 * 修法（两条腿都要）：
 *   1. 插件侧：挂载只 register（让主题可选），**绝不 activate**；激活只由用户点击触发；
 *   2. 宿主侧：主题名 localStorage（主）+ GUI config.yaml（兜底）双写；启动按用户选择恢复；
 *      对"尚未注册的插件主题"只挂名字占位，不得回退 light 覆盖用户选择。
 *
 * 本文件同时是**源码护栏**（插件不得再出现挂载即激活）与**逻辑单测**（恢复语义）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const WS = fileURLToPath(new URL('../..', import.meta.url));
const PKG = join(WS, 'TestSecController', 'CtlConfig', 'plugins', 'plugin-techblue-0001');
const SRC = join(PKG, 'Plugin', 'gui', 'plugin-techblue-0001', 'source', 'src');
const BUILD = join(PKG, 'Plugin', 'gui', 'plugin-techblue-0001', 'build');
const GUI_DEV = join(WS, 'TestSecScanGui', 'plugins', 'plugin-techblue-0001');
const GUI_INST = join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins', 'plugin-techblue-0001');
const THEME_PKG = join(WS, 'TestSecController', 'CtlConfig', 'plugins', 'plugin-theme-0001', 'Plugin', 'gui', 'plugin-theme-0001', 'source', 'src');

function read(p: string): string {
  assert.ok(existsSync(p), `文件不存在: ${p}`);
  return readFileSync(p, 'utf-8');
}
function bundleJs(dir: string): string {
  const assets = join(dir, 'assets');
  assert.ok(existsSync(assets), `缺少 assets 目录: ${assets}`);
  const js = readdirSync(assets).filter((f) => f.endsWith('.js'));
  assert.equal(js.length, 1, `assets 下应恰好一个 js bundle: ${dir}`);
  return readFileSync(join(assets, js[0]), 'utf-8');
}

test('两个主题插件都不得在挂载时自动激活主题（重启不许顶掉用户选择）', () => {
  for (const [name, dir] of [['科技高级蓝', SRC], ['主题中心', THEME_PKG]] as const) {
    const app = read(join(dir, 'App.vue'));
    const i = app.indexOf('onMounted(');
    assert.ok(i > 0, `${name} 缺少 onMounted`);
    const mounted = app.slice(i, app.indexOf('onUnmounted('));
    assert.ok(!mounted.includes('theme.activate'), `${name} 的 onMounted 里不得调用 theme.activate`);
    assert.ok(mounted.includes('theme.register'), `${name} 挂载时必须 register（让主题可选）`);
  }
  // 科技高级蓝：旧的"后安装优先"实现与文案必须彻底移除（语义与"记住用户选择"冲突）。
  // 只看代码/文案正文，去掉文件头部那段"事故说明"注释（它会引用旧写法）。
  const tech = read(join(SRC, 'App.vue')).replace(/^<!--[\s\S]*?-->/, '');
  assert.ok(!tech.includes('theme.activate(THEME_NAME)'), '不得再有挂载即自动激活本主题的调用');
  assert.ok(!tech.includes('打开本插件页即自动应用'), '必须移除"打开本页即自动应用"文案');
  assert.ok(tech.includes('不会') && tech.includes('自动切换'),
    '应明确告知用户：本页挂载不会自动切换主题');
});

test('科技高级蓝构建产物与三处副本一致，且产物里挂载段不含 activate', () => {
  const a = bundleJs(BUILD);
  assert.equal(a, bundleJs(GUI_DEV), 'GUI dev 副本与控制器包 build 不一致（需重跑 sync_plugin_techblue.py）');
  // GuiConfig 是本机安装缓存（GUI 对账清理会整目录删掉），存在时才比
  if (existsSync(GUI_INST)) {
    assert.equal(a, bundleJs(GUI_INST), 'GuiConfig 安装副本与控制器包 build 不一致（需重跑 sync_plugin_techblue.py）');
  }
  // 挂载段：从 theme.register 到 onChange 之间不得出现 theme.activate
  const i = a.indexOf('theme.register');
  assert.ok(i > 0, '产物里找不到 theme.register');
  const seg = a.slice(i, i + 300);
  assert.ok(!seg.includes('theme.activate'), '产物挂载段不得再自动激活主题');
});

test('版本与清单同步（techblue info.yaml / 两份 plugin.json 均为 1.5.0）', () => {
  assert.ok(read(join(PKG, 'Plugin', 'Controller', 'plugin-techblue-0001', 'info.yaml')).includes('version: "1.5.0"'));
  assert.ok(read(join(GUI_DEV, 'plugin.json')).includes('"1.5.0"'));
  if (existsSync(join(GUI_INST, 'plugin.json'))) {
    assert.ok(read(join(GUI_INST, 'plugin.json')).includes('"1.5.0"'));
  }
});

// ─────────────────────────────────────────────────────────────────────────────
// 逻辑单测：恢复语义（最小 DOM + localStorage stub；window.api 模拟 GUI 配置兜底）
// ─────────────────────────────────────────────────────────────────────────────
const ls = new Map<string, string>();
const docStub: any = {
  documentElement: { dataset: {} as Record<string, string> },
  head: { appendChild() { /* noop */ } },
  createElement() {
    return { setAttribute() { /* noop */ }, textContent: '', disabled: false, remove() { /* noop */ } };
  },
};
(globalThis as any).document = docStub;
(globalThis as any).localStorage = {
  getItem: (k: string) => (ls.has(k) ? (ls.get(k) as string) : null),
  setItem: (k: string, v: string) => { ls.set(k, v); },
  removeItem: (k: string) => { ls.delete(k); },
};
/** GUI 配置文件兜底（window.api.getYaml/setYaml）；初始为空 = 没写过 */
let yamlTheme = '';
(globalThis as any).window = {
  api: {
    getYaml: async (_k: string, _d: any) => yamlTheme,
    setYaml: async (_k: string, v: any) => { yamlTheme = String(v ?? ''); },
  },
};

const { setTheme, registerPluginTheme, getTheme, initTheme } =
  await import('../src/theme/themeManager.ts');

const THEME_KEY = 'tss-theme';
const CONFIG_KEY = 'config.Gui.Theme';

test('setTheme 双写：localStorage（主）+ config.yaml（兜底）', () => {
  ls.clear();
  setTheme('light');
  assert.equal(getTheme(), 'light');
  assert.equal(ls.get(THEME_KEY), 'light');
  // 兜底写是异步 fire-and-forget，等一个微任务
  return new Promise<void>((resolve) => setTimeout(() => {
    assert.equal(yamlTheme, 'light', '需同时写 config.Gui.Theme（localStorage 丢失时可恢复）');
    resolve();
  }, 0));
});

test('注册插件主题**不会**自动激活（用户选的是 light，重启后必须还是 light）', () => {
  ls.clear();
  setTheme('light');
  registerPluginTheme({ name: 'tech-blue', label: '科技高级蓝', base: 'dark', css: 'x{}', pluginId: 'plugin-techblue-0001' });
  assert.equal(getTheme(), 'light', '插件注册不得顶掉用户选择的主题');
  assert.equal(ls.get(THEME_KEY), 'light');
});

test('用户上次选的就是该插件主题 → 注册时自动补恢复（含暗色基底）', () => {
  ls.set(THEME_KEY, 'tech-blue');
  docStub.documentElement.dataset.theme = 'tech-blue';
  initTheme();
  assert.equal(getTheme(), 'tech-blue');
  assert.equal(docStub.documentElement.dataset.tssBase, 'dark', 'base=dark 的插件主题要带上底色标记');
});

test('localStorage 丢失时从 GUI 配置兜底恢复用户选择', async () => {
  ls.clear();
  yamlTheme = 'tech-blue';
  docStub.documentElement.dataset.theme = '';
  initTheme();                       // localStorage 空 → 先渲染默认 light（不落库）
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(getTheme(), 'tech-blue', '配置兜底必须恢复上次选中的主题');
  assert.equal(ls.get(THEME_KEY), 'tech-blue', '恢复后要回写主存储，避免每次启动都走异步兜底');
  assert.ok(read(join(WS, 'TestSecScanGui', 'src', 'theme', 'themeManager.ts')).includes(CONFIG_KEY),
    '兜底键名与实现需保持一致');
});
