/**
 * 【2026-09-29】目录扫描分页文案 i18n + 常驻「插件管理」工具条移除 护栏
 *
 * 两条用户报障，各钉一面：
 *  ① 目录扫描底部「共 9637 条记录，第 1 / 439 页」硬编码中文 —— 切 English 后仍是中文
 *     （同类：右键菜单的「清空所有选中 / 删除当前模板选中字典」也是内联中文）。
 *     断言：PathScan 模板里**不得残留中文字面量**，且分页文案走 `common.pageInfoRecords`。
 *  ② App.vue 里 `.plugin-toolbar`（「插件管理」按钮）是 `.function-area` 的**无条件子元素**，
 *     不带任何 `v-show="selectedTab === …"`，所以每个页面底部都渲染出来。
 *     断言：该工具条已从 App.vue 移除；插件管理面板改为插件商店页的 tab（功能不丢）。
 *  ③ 保留插件公开 SDK 能力：插件 iframe / 桥 / 语言广播的接线不得因这次调整被删。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const read = (p: string) => fs.readFileSync(path.join(GUI, p), 'utf-8');

const APP = read('src/App.vue');
const PANEL = read('src/components/PluginStorePanel.vue');
const PATHSCAN = read('src/components/PathScan.vue');
const STORE_CSS = read('src/components/subcomponent/PluginStore/PluginStore.css');
const DARK_CSS = read('src/theme/theme-dark.css');
const CN = JSON.parse(read('GuiConfig/language/cn.json'));
const EN = JSON.parse(read('GuiConfig/language/en.json'));

const TEMPLATE = (src: string) => {
  const s = src.indexOf('<template>');
  const e = src.lastIndexOf('</template>');
  return s >= 0 && e > s ? src.slice(s, e) : '';
};

// ── ① 目录扫描分页文案 ─────────────────────────────────────────────────
test('PathScan 分页文案走语言键（不再硬编码中文）', () => {
  const tpl = TEMPLATE(PATHSCAN);
  assert.ok(/common\.pageInfoRecords/.test(tpl), '分页文案必须走 common.pageInfoRecords');
  // 两处分页（目录字典 + 模板列表）都要走同一键
  const hits = tpl.split('common.pageInfoRecords').length - 1;
  assert.equal(hits, 2, `应有 2 处分页文案用同一键，实际 ${hits} 处`);
  assert.ok(!/共 \{\{[^}]*\}\} 条记录/.test(tpl), '不得再出现硬编码「共 … 条记录」');
});

test('PathScan 模板内不得残留中文字面量（英文模式会露中文）', () => {
  // 剥掉 HTML 注释后逐行找中文（注释里的中文不渲染，不算问题）
  const tpl = TEMPLATE(PATHSCAN).replace(/<!--[\s\S]*?-->/g, '');
  const bad: string[] = [];
  tpl.split('\n').forEach((line, i) => {
    if (/[\u4e00-\u9fff]/.test(line)) bad.push(`PathScan.vue 模板第 ${i + 1} 行: ${line.trim().slice(0, 60)}`);
  });
  assert.deepEqual(bad, [], 'PathScan 模板存在中文字面量:\n' + bad.join('\n'));
  // 右键菜单两处也必须是语言键
  assert.ok(/common\.clearAllSelectedN/.test(PATHSCAN), '「清空所有选中」必须走语言键');
  assert.ok(/common\.deleteSelectedFromTemplateN/.test(PATHSCAN), '「删除当前模板选中字典」必须走语言键');
  assert.ok(/common\.deleteAllRelatedSelectedN/.test(PATHSCAN), '「同步删除全部关联模板选中字典」必须走语言键');
  assert.ok(/common\.editSelectedTemplate/.test(PATHSCAN), '「编辑选中的模板」必须走语言键');
  assert.ok(/common\.deleteSelectedTemplatesN/.test(PATHSCAN), '「删除选中模板」必须走语言键');
  // 模板弹窗信息框三行（同批内联中文）
  assert.ok(/common\.checkedPathsN/.test(PATHSCAN), '「已勾选路径」必须走语言键');
  assert.ok(/common\.keptStatusCodes/.test(PATHSCAN), '「保留状态码」必须走语言键');
  assert.ok(/common\.checkedScanDicts/.test(PATHSCAN), '「勾选扫描字典」必须走语言键');
});

test('语言包：新增分页/右键文案中英齐全且占位符序列一致', () => {
  const KEYS = [
    'pageInfoRecords', 'clearAllSelectedN', 'deleteSelectedFromTemplateN', 'deleteAllRelatedSelectedN',
    'editSelectedTemplate', 'deleteSelectedTemplatesN', 'checkedPathsN', 'keptStatusCodes', 'checkedScanDicts',
    'pluginManage',
  ];
  for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
    for (const k of KEYS) {
      assert.ok(pack.common?.[k], `${name} 包缺少 common.${k}`);
      // 英文包这些键不得残留中文
      if (name === 'en') assert.ok(!/[\u4e00-\u9fff]/.test(pack.common[k]), `英文包 common.${k} 含中文`);
    }
  }
  // 占位符「序列」一致（不是数量一致：换序会让内容串位）
  const seq = (s: string) => (s.match(/\{\w+\}/g) || []);
  for (const k of ['pageInfoRecords', 'clearAllSelectedN', 'deleteSelectedFromTemplateN', 'deleteAllRelatedSelectedN', 'deleteSelectedTemplatesN', 'checkedPathsN']) {
    assert.deepEqual(seq(EN.common[k]), seq(CN.common[k]), `${k} 占位符序列不一致`);
  }
});

// ── ② 常驻「插件管理」工具条 ──────────────────────────────────────────
test('App.vue 不再有常驻 .plugin-toolbar（每个页面底部都会渲染的那条）', () => {
  assert.ok(!/class="plugin-toolbar"/.test(APP), 'App.vue 不得再渲染 .plugin-toolbar（无 tab 条件 ⇒ 每页都显示）');
  assert.ok(!/showPluginManager/.test(APP), 'App.vue 不应再有 showPluginManager 状态');
  assert.ok(!/PluginManagerPanel/.test(APP), 'App.vue 不应再直接挂 PluginManagerPanel（已移入插件商店页）');
  // 深色主题里那条只服务于该工具条的规则也应清掉（留着是死代码）
  assert.ok(!/\.plugin-toolbar\s+button/.test(DARK_CSS), 'theme-dark.css 里的 .plugin-toolbar 规则应随工具条一并删除');
});

test('插件管理面板移入插件商店页的 tab（功能不丢）', () => {
  assert.ok(/PluginManagerPanel/.test(PANEL), 'PluginStorePanel 必须挂载 PluginManagerPanel');
  assert.ok(/activeTab === 'manage'/.test(PANEL), '必须有 manage tab');
  assert.ok(/'store' \| 'mine' \| 'source' \| 'manage'/.test(PANEL), 'activeTab 类型需含 manage');
  assert.ok(/common\.pluginManage/.test(PANEL), 'manage tab 文案必须走语言键');
  assert.ok(/\.ps-manage-host/.test(STORE_CSS), 'manage tab 需要宿主样式');
  // 启用/停用后必须广播事件，否则 App.vue 不刷新插件页签与静态挂载入口（停用的入口会残留）
  assert.ok(/function pluginEnabledChanged/.test(PANEL), '必须有 pluginEnabledChanged 处理器');
  assert.ok(/tss-plugin-enabled-changed/.test(PANEL), '切换启用状态后必须广播 tss-plugin-enabled-changed');
  assert.ok(/@changed="pluginEnabledChanged"/.test(PANEL), 'PluginManagerPanel 的 changed 事件必须接到处理器');
});

// ── ③ 公开 SDK 能力保留 ────────────────────────────────────────────────
test('插件公开 SDK 能力未被破坏（iframe / 桥 / 语言广播 / 挂载）', () => {
  // 插件页 iframe 仍按 tss-plugin:// 加载并绑定桥会话
  assert.ok(/tss-plugin:\/\//.test(APP), '插件页 iframe 必须仍走 tss-plugin:// 协议');
  assert.ok(/attachPluginFrame\(/.test(APP), '插件 iframe 必须仍绑定到插件桥');
  assert.ok(/initPluginHost\(\)/.test(APP), '插件宿主（桥 + 处理器）必须仍初始化');
  // 界面语言切换要广播给插件页（否则插件页不跟随中英切换）
  assert.ok(/notifyPluginsLanguage/.test(APP), '语言切换必须广播给插件页');
  // 挂载入口注册表（tss.mounts.register）继续被消费
  assert.ok(/onPluginMounts/.test(APP) || /registerStaticMounts/.test(APP), '插件挂载入口注册表必须仍被消费');
});
