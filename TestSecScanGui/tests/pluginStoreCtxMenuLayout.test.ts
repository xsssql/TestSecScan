/**
 * 插件商店：「右键菜单补全 + 顶部分段页签 + 插件管理铺满窗口」护栏（2026-10-19 用户报障批次）
 *
 * 三条报障各钉一面（这些都是"不报错、只是难用/难看"的缺陷，只能靠护栏拦）：
 *  ① 「插件商店」tab 里**右键没有刷新 / 全选 / 下载选中 / 安装 / 停用 / 卸载**：
 *     此前 `onCardCtxMenu` 对未下载插件只弹一句提示就 return（等于没有菜单），
 *     而刷新/全选/下载选中只存在于顶部工具栏；且**列表空白处右键完全没有反应**。
 *     现在：卡片右键一律弹菜单，条目按作用域状态显隐（未下载→下载+列表操作；
 *     已下载→追加安装/签名/分享/复制/删除本地；已安装→追加停用|启用/卸载）；
 *     空白处右键给列表级菜单。
 *  ② 顶部「插件商店 / 我的插件 / 插件管理 / 设置」四个按钮丑：改为分段控件
 *     （.ps-tabs 轨道 + .ps-tab-item 选中态），白天/夜间两套配色成对书写。
 *  ③ 「插件管理」里的数据没铺满窗口：面板此前写死 `max-height: 420px`，
 *     宿主也不再滚动，改由面板 flex 撑满 + 内部滚动。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/pluginStoreCtxMenuLayout.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const read = (p: string) => fs.readFileSync(path.join(GUI, p), 'utf-8');

const PANEL = read('src/components/PluginStorePanel.vue');
const MANAGER = read('src/plugin/PluginManagerPanel.vue');
const STORE_CSS = read('src/components/subcomponent/PluginStore/PluginStore.css');
const CN = JSON.parse(read('GuiConfig/language/cn.json'));
const EN = JSON.parse(read('GuiConfig/language/en.json'));

// ── ① 右键菜单 ─────────────────────────────────────────────────────────

test('① 插件商店页：未下载插件右键也弹菜单（不再只弹提示 / 裸 return）', () => {
  const i = PANEL.indexOf('function onCardCtxMenu(');
  assert.ok(i >= 0, '找不到 onCardCtxMenu');
  const rest = PANEL.slice(i + 1);
  const j = rest.indexOf('\nfunction ');
  const body = j > 0 ? rest.slice(0, j) : rest;
  assert.ok(/signMenu\.visible = true/.test(body), '右键必须弹出菜单');
  const earlyReturn = /if\s*\([^)]*!localMap\.value\[item\.uuid\][^)]*\)\s*\{\s*return\s*\}/.test(body);
  assert.ok(!earlyReturn, '不得对未下载项裸 return（用户看到的就是"右键没反应"）');
});

test('① 右键菜单条目录齐：刷新 / 全选 / 下载 / 安装 / 停用|启用 / 卸载', () => {
  const menu = PANEL.slice(PANEL.indexOf('class="ps-sign-menu"'), PANEL.indexOf('插件介绍弹窗'));
  assert.ok(/refreshCtx/.test(menu), '菜单必须有「刷新」（此前只在顶部工具栏）');
  assert.ok(/toggleSelectAllCtx/.test(menu), '菜单必须有「全选 / 取消全选」');
  assert.ok(/downloadCtx/.test(menu), '菜单必须有「下载 / 下载选中（N）」');
  assert.ok(/installToGui\(signMenu\.item\?\.uuid\)/.test(menu), '菜单必须有「安装」');
  assert.ok(/@click="togglePluginEnabled"/.test(menu), '菜单必须有「停用 / 启用」');
  assert.ok(/uninstallFromGui\(signMenu\.item\?\.uuid\)/.test(menu), '菜单必须有「卸载」');
  // 停用/启用的文案与动作必须同源（否则空白处右键 + 勾选已安装插件时，标签与结果会对不上）
  assert.ok(/ctxToggleWillEnable \? \$t\('common\.enabled'\)/.test(menu), '文案方向必须走 ctxToggleWillEnable');
  assert.ok(/const ctxToggleTarget = computed/.test(PANEL) && /const uuid = ctxToggleTarget\.value/.test(PANEL),
    '动作方向必须走 ctxToggleTarget（与文案同一来源）');
  // 显隐条件：下载类常显、本地类看已下载、停用/卸载看已安装
  assert.ok(/v-if="ctxScopeHasDownloaded"/.test(menu), '安装/签名/分享等本地类条目按"已下载"显隐');
  assert.ok(/v-if="ctxScopeHasInstalled"/.test(menu), '停用/卸载按"已安装"显隐');
});

test('① 列表空白处右键也能弹菜单（此前完全没反应）', () => {
  assert.ok(/@contextmenu\.prevent="onBlankCtxMenu\(\$event\)"/.test(PANEL),
    '列表滚动区必须挂空白处右键处理器');
  assert.ok(/function onBlankCtxMenu/.test(PANEL), '必须有 onBlankCtxMenu');
  // 卡片上的右键要 .stop，否则会冒泡到空白处处理器再开一次菜单
  assert.ok(/@contextmenu\.prevent\.stop="onCardCtxMenu\(\$event, item\)"/.test(PANEL),
    '卡片右键必须 .stop（阻止冒泡到列表空白处）');
});

test('① 批量作用域只取"适用"的项（避免逐条报错 / 假成功汇总）', () => {
  assert.ok(/function ctxTargetsWhere/.test(PANEL), '必须有 ctxTargetsWhere（按条件收敛作用域）');
  // 卸载 / 停用：只作用于已安装项（没装的卸载会静默"成功"，把汇总数字灌水）
  assert.ok(/ctxTargetsWhere\(\(u\) => installedSet\.value\.has\(installUuidForUuid\(u\)\)\)/.test(PANEL),
    '停用/卸载只作用于已安装项（按安装 UUID 判断）');
  // 安装 / 签名 / 分享 / 删除本地：只作用于已下载项（控制器要读本地插件目录）
  const downloadedUses = PANEL.split('ctxTargetsWhere(isDownloadedUuid)').length - 1;
  assert.ok(downloadedUses >= 4, `安装/签名/分享/删除本地都应过滤已下载项，实际 ${downloadedUses} 处`);
  assert.ok(/const ctxScopeHasDownloaded = computed\(\(\) => ctxScopeUuids\.value\.some\(isDownloadedUuid\)\)/.test(PANEL),
    '本地类条目的显隐条件必须与操作作用域同口径（isDownloadedUuid）');
});

// ── ② 顶部分段页签 ─────────────────────────────────────────────────────

test('② 顶部页签改为分段控件（模板 + CSS + 夜间配色齐全）', () => {
  assert.ok(/class="ps-tabs"/.test(PANEL), '页签需包在 .ps-tabs 轨道里');
  assert.ok(/class="ps-tab-item"/.test(PANEL), '页签按钮用 .ps-tab-item');
  assert.ok(/ps-tab-item-active/.test(PANEL), '选中态用 .ps-tab-item-active');
  // 旧样式（描边按钮 + 蓝底）不得再被模板引用
  assert.ok(!/class="ps-tab"/.test(PANEL), '不得再用旧的 .ps-tab（用户反馈"丑"的那一版）');
  for (const cls of ['.ps-tabs', '.ps-tab-item', '.ps-tab-item-active']) {
    assert.ok(STORE_CSS.includes(cls), `PluginStore.css 必须定义 ${cls}`);
  }
  // 夜间必须成对：否则暗色下白色轨道会刺眼
  assert.ok(/html\[data-tss-base='dark'\] \.ps-tabs/.test(STORE_CSS), '.ps-tabs 需要夜间覆盖');
  assert.ok(/html\[data-tss-base='dark'\] \.ps-tab-item-active/.test(STORE_CSS), '.ps-tab-item-active 需要夜间覆盖');
});

// ── ③ 插件管理铺满窗口 ─────────────────────────────────────────────────

test('③ 插件管理面板铺满窗口（去掉 420px 限高，改由面板自身滚动）', () => {
  assert.ok(/\.ps-manage-host\s*\{[^}]*display:\s*flex[^}]*flex-direction:\s*column/.test(STORE_CSS),
    '.ps-manage-host 必须是 flex 列容器（给面板确切高度）');
  const m = MANAGER.match(/\.tss-plugin-manager\s*\{([^}]*)\}/);
  assert.ok(m, 'PluginManagerPanel 必须定义 .tss-plugin-manager');
  assert.ok(/flex:\s*1 1 auto/.test(m![1]), '面板必须 flex:1 撑满宿主');
  assert.ok(/min-height:\s*0/.test(m![1]), '面板需要 min-height:0（否则 flex 子项不收缩、内部滚动失效）');
  assert.ok(/overflow:\s*auto/.test(m![1]), '滚动交给面板内部');
  assert.ok(!/max-height:\s*420px/.test(MANAGER), '不得再有 max-height:420px（窗口再大也只显示一小条）');
});

test('③ 插件管理面板内联中文已 key 化（英文模式不再显示中文）', () => {
  const tpl = MANAGER.slice(MANAGER.indexOf('<template>'), MANAGER.indexOf('</template>'));
  const stripped = tpl.replace(/<!--[\s\S]*?-->/g, '');
  const bad = stripped.split('\n').filter((l) => /[\u4e00-\u9fff]/.test(l));
  assert.deepEqual(bad, [], '模板里不得残留中文文案:\n' + bad.join('\n'));
});

// ── 语言包 ─────────────────────────────────────────────────────────────

test('语言包：新增按键中英齐全、占位符序列一致、英文无残留中文', () => {
  const KEYS: Array<[string, string, string[]]> = [
    ['PluginStore', 'Action', ['DownloadSelected']],
    ['PluginStore', 'Field', ['Level']],
    ['PluginStore', 'Manage', ['Empty', 'Invalid', 'PluginId', 'Permissions']],
    ['PluginStore', 'Hint', ['DownloadSubmitted', 'DownloadOk', 'SignOk', 'NewPluginId']],
  ];
  for (const [ns, sub, keys] of KEYS) {
    for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
      for (const k of keys) {
        const v = pack?.[ns]?.[sub]?.[k];
        assert.ok(v, `${name} 包缺少 ${ns}.${sub}.${k}`);
        if (name === 'en') assert.ok(!/[\u4e00-\u9fff]/.test(v), `英文包 ${ns}.${sub}.${k} 含中文`);
      }
    }
  }
  const seq = (s: string) => s.match(/\{\w+\}/g) || [];
  for (const k of ['DownloadSelected']) {
    assert.deepEqual(seq(EN.PluginStore.Action[k]), seq(CN.PluginStore.Action[k]), `${k} 占位符序列不一致`);
  }
  for (const k of ['DownloadSubmitted', 'DownloadOk', 'SignOk', 'NewPluginId']) {
    assert.deepEqual(seq(EN.PluginStore.Hint[k]), seq(CN.PluginStore.Hint[k]), `${k} 占位符序列不一致`);
  }
});
