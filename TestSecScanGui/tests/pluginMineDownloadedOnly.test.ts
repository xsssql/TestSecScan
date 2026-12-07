/**
 * 「我的插件」只列已下载插件 + 未下载右键给提示 护栏（2026-10-13）
 *
 * 用户报障（两条，同一根因）：
 *   ① 「插件商店 > 我的插件」左侧列表里，**靠前的卡片右键没反应**，滚到尾部右键才有菜单；
 *   ② 分享勾选 7 个插件报 7 个失败：
 *      `本地插件目录不存在（可能未下载）: GetFileAttributesEx
 *       .../CtlConfig/plugins/plugin-<32hex>/Plugin: The system cannot find the path specified.`
 *
 * 根因：`displayPlugins`（我的插件页）此前 = 商店在线**全量** ∪ 本地独有。
 *   商店全量里含**未下载**的记录（`plugin-<32hex>` 是商店记录 uuid，本机
 *   `CtlConfig/plugins/<uuid>/Plugin` 并不存在）⇒ 列表里混进一堆"从没下载过的我的插件"：
 *     · 右键静默无菜单（`onCardCtxMenu` 对非本地项直接 return）＝用户说的"右键没反应"；
 *     · 分享时 `pluginCollectLocal` 找不到目录 ⇒ 逐条报错（报错文案本身就是"可能未下载"）。
 *   "前几个不行、后面行"＝列表前半是未下载的商店记录、后半（滚下去）才是本地真实插件。
 *
 * 两条断言（源码级，本项目既有护栏同一手法）：
 *   A. 我的插件页必须**按已下载过滤**（不得把商店全量直接当我的插件）；
 *   B. 未下载的右键**不得静默 return**，必须给可见提示。
 * 另钉一条：① 的修法不能把「商店页」也一起过滤掉（商店页就该显示全部在线插件）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/pluginMineDownloadedOnly.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const PANEL = fs.readFileSync(path.join(GUI, 'src/components/PluginStorePanel.vue'), 'utf-8');
const CN = JSON.parse(fs.readFileSync(path.join(GUI, 'GuiConfig/language/cn.json'), 'utf-8'));
const EN = JSON.parse(fs.readFileSync(path.join(GUI, 'GuiConfig/language/en.json'), 'utf-8'));

// ── 取 displayPlugins 的计算属性体（从 `const displayPlugins` 到下一个顶层 `const`/`function`） ──
function displayPluginsBody(): string {
  const i = PANEL.indexOf('const displayPlugins = computed(');
  assert.ok(i >= 0, '找不到 displayPlugins 定义');
  const rest = PANEL.slice(i + 1);
  const j = rest.indexOf('\nconst ');
  return j > 0 ? rest.slice(0, j) : rest;
}

test('A. ★「我的插件」必须只列已下载插件（不再把商店全量当我的插件）', () => {
  const body = displayPluginsBody();
  // 必须按 downloaded 过滤（downloadedSet 或 p.downloaded 标记，二者取并集）
  const filtersByDownloaded = /downloadedSet\.value\.has\(|\.downloaded\s*===\s*true/.test(body);
  assert.ok(filtersByDownloaded,
    '「我的插件」的 store 列表必须按"已下载"过滤 —— ' +
    '否则未下载的商店记录也会出现在"我的插件"里（右键静默无菜单 + 分享报"本地插件目录不存在"）');
  // 反向：不得再出现"直接把全量当我的插件"的写法（历史缺陷形态）
  assert.ok(!/const\s+store\s*=\s*allPlugins\.value\s*\|\|\s*\[\]/.test(body),
    'displayPlugins 里不得把 allPlugins 原样当作"我的插件"（那是修复前的缺陷写法）');
});

test('B. 商店页不受影响（仍显示全部在线插件，不能一起被过滤）', () => {
  const body = displayPluginsBody();
  // 第一行应是商店页分支直接返回分页数据
  assert.match(body, /activeTab\.value\s*===\s*'store'\s*\)\s*return\s+plugins\.value/,
    '商店页应直接返回 plugins.value（分页数据），过滤只作用于"我的插件"分支');
});

test('C. ★未下载的卡片右键不得静默 return（要有可见反馈）', () => {
  const i = PANEL.indexOf('function onCardCtxMenu(');
  assert.ok(i >= 0, '找不到 onCardCtxMenu');
  const rest = PANEL.slice(i + 1);
  const j = rest.indexOf('\nfunction ');
  const body = j > 0 ? rest.slice(0, j) : rest;
  // 未下载分支不得裸 return（用户看到的就是"右键没反应"）
  const earlyReturn = /if\s*\([^)]*!localMap\.value\[item\.uuid\][^)]*\)\s*\{\s*return\s*\}/.test(body)
  assert.ok(!earlyReturn,
    'onCardCtxMenu 对未下载项不得裸 return（用户看到的就是"右键没反应"）');
  // 2026-10-19 起反馈口径升级：不再只弹一句提示，而是**照常弹出菜单**
  //（未下载时菜单里给「下载 / 刷新 / 全选」等可用项 + 一行说明），故这里钉"弹出菜单"这一事实。
  assert.ok(/signMenu\.visible = true/.test(body),
    '未下载右键也必须弹出菜单（此前只弹提示，用户报"插件商店页右键没反应"）');
  assert.ok(/ps-sign-menu-hint/.test(PANEL),
    '菜单里应给未下载项一行说明（复用 NotDownloadedNoCtxMenu 文案），而不是拦在菜单外');
});

test('D. 新增文案四端齐全（中英都在，英文包无残留中文）', () => {
  const cnHint = CN?.PluginStore?.Hint?.NotDownloadedNoCtxMenu;
  const enHint = EN?.PluginStore?.Hint?.NotDownloadedNoCtxMenu;
  const cnLabel = CN?.PluginStore?.Label?.CtxMenu;
  const enLabel = EN?.PluginStore?.Label?.CtxMenu;
  assert.ok(cnHint && enHint, 'NotDownloadedNoCtxMenu 必须中英齐全');
  assert.ok(cnLabel && enLabel, 'Label.CtxMenu 必须中英齐全');
  // 英文包不得是中文（英文模式下会显示中文）
  assert.ok(!/[\u4e00-\u9fff]/.test(enHint), '英文 Hint 不得含中文');
  assert.ok(!/[\u4e00-\u9fff]/.test(enLabel), '英文 Label 不得含中文');
});
