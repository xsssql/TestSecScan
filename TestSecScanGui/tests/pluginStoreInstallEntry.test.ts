/**
 * 插件商店「下载后没有安装入口 + 下载 0/N 不报原因」护栏（2026-11-02）
 *
 * 用户报障（三连）：
 *  ① 点「下载选中」只提示「✅ 成功下载 0/7 个插件」；
 *  ② 再右键插件一直提示「该插件尚未下载到控制器，暂无本地操作（请先下载）」；
 *  ③ 界面里根本没有安装功能。
 *
 * 根因在控制器（zip 解到 plugins/Plugin 而不是 plugins/<uuid>/，见
 * TestSecController/dispatch/plugin_download_layout_test.go）；本文件钉 GUI 侧配套：
 *  - 下载失败/部分失败必须把控制器回传的 results 逐条原因展示出来，0 成功不得弹绿色成功；
 *  - 已下载插件必须在卡片与右侧详情面板常显「安装」按钮，顶部提供批量「安装选中」；
 *  - 「下载选中」只出现在插件商店页（我的插件页是本地 uuid，下载只会 0/N）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/pluginStoreInstallEntry.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const read = (p: string) => fs.readFileSync(path.join(GUI, p), 'utf-8');

const PANEL = read('src/components/PluginStorePanel.vue');
const CARD = read('src/components/subcomponent/PluginStore/PluginStoreCard.vue');
const PANE = read('src/components/subcomponent/PluginStore/PluginDetailPane.vue');
const CN = JSON.parse(read('GuiConfig/language/cn.json'));
const EN = JSON.parse(read('GuiConfig/language/en.json'));

// ── ① 下载结果必须展示逐条失败原因 ─────────────────────────────────────
test('下载结果解析 results，并区分成功 / 部分失败 / 全部失败', () => {
  const i = PANEL.indexOf("on('DownloadPluginMarketResult'");
  assert.ok(i >= 0, '缺少 DownloadPluginMarketResult 处理');
  const rest = PANEL.slice(i);
  const end = rest.indexOf('\non(\'');
  const body = end > 0 ? rest.slice(0, end) : rest;

  assert.ok(/d\.results/.test(body), '必须读取控制器回传的 results（逐条 uuid + error）');
  assert.ok(/r\.error/.test(body), '必须展示每条失败原因（此前整个 errors 被丢弃）');
  assert.ok(/\$alert\.warning/.test(body), '部分成功应弹警告而不是绿色成功');
  assert.ok(/\$alert\.error/.test(body), '全部失败应弹错误');
  assert.ok(/DownloadErrorDetail/.test(body), '失败原因文案必须走语言键');
  // 0 成功时不得进入绿色成功分支：成功分支要求 ok > 0
  assert.ok(/d\.success && ok > 0 && ok === total/.test(body),
    '只有全部成功才允许弹「✅ 成功下载」；0 成功/部分失败必须走失败/警告分支');
});

// ── ② 已下载插件必须有显式安装入口 ─────────────────────────────────────
test('卡片：已下载常显「安装」按钮并 emit install', () => {
  assert.ok(/\(e: 'install', item: any\): void/.test(CARD), '卡片必须声明 install 事件');
  assert.ok(/v-if="downloaded" class="ps-act-btn ps-act-install"[^>]*@click\.stop="emit\('install', item\)"/.test(CARD),
    '已下载卡片必须常显「安装」按钮（此前只有右键菜单，用户找不到）');
});

test('右侧详情面板：已下载常显「安装」按钮并 emit install', () => {
  assert.ok(/\(e: 'install', item: any\): void/.test(PANE), '详情面板必须声明 install 事件');
  assert.ok(/function actInstall\(\)/.test(PANE), '详情面板必须有 actInstall 转发函数');
  assert.ok(/v-if="downloaded"[^>]*@click="actInstall"/.test(PANE), '已下载时详情面板必须显示安装按钮');
});

test('父组件：卡片/详情/顶部「安装选中」都接到同一安装链路', () => {
  assert.ok(/@install="installOne"/.test(PANEL), '卡片与详情面板的 install 事件必须接到 installOne');
  assert.ok(/function installOne\(/.test(PANEL), '必须有 installOne');
  assert.ok(/function installSelected\(/.test(PANEL), '必须有批量安装 installSelected');
  assert.ok(/function installUuids\(/.test(PANEL), '安装必须复用 installUuids（统一 InstallPlugin 下发）');
  assert.ok(/InstallSelected/.test(PANEL), '顶部必须有「安装选中」按钮文案');
  assert.ok(/selectedDownloadedCount/.test(PANEL), '「安装选中」只对已下载项可用');
});

// ── ③ 下载只属于插件商店页 ─────────────────────────────────────────────
test('「下载选中」仅在插件商店页显示（我的插件页是本地 uuid，下载只会 0/N）', () => {
  assert.ok(/v-if="activeTab === 'store'"[^>]*@click="downloadSelected"/.test(PANEL),
    '下载选中按钮必须以 activeTab === store 为条件');
  assert.ok(/function marketUuidOf\(/.test(PANEL), '下载前必须把本地 uuid 归一为市场记录 uuid');
  assert.ok(/NoMarketRecord/.test(PANEL), '没有市场记录时必须给出明确提示，而不是静默 0/N');
});

// ── ④ 语言包 ───────────────────────────────────────────────────────────
test('新增文案中英齐全，英文包无残留中文', () => {
  for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
    for (const [group, key] of [
      ['Action', 'InstallSelected'],
      ['Hint', 'DownloadErrorDetail'],
      ['Hint', 'NoMarketRecord'],
    ] as const) {
      assert.ok(pack.PluginStore?.[group]?.[key], `${name} 包缺少 PluginStore.${group}.${key}`);
    }
  }
  for (const key of ['InstallSelected']) {
    assert.ok(!/[\u4e00-\u9fff]/.test(EN.PluginStore.Action[key]), `英文 Action.${key} 不得含中文`);
  }
  for (const key of ['DownloadErrorDetail', 'NoMarketRecord']) {
    assert.ok(!/[\u4e00-\u9fff]/.test(EN.PluginStore.Hint[key]), `英文 Hint.${key} 不得含中文`);
  }
});
