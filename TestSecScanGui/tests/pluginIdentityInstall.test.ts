/**
 * 插件「商店记录 UUID」与「安装 UUID」分离护栏（2026-11-02 方案 B）
 *
 * 用户报障：本地上传过的插件，再从插件商店安装，会在「动态插件」列表里出现两个一模一样
 * 的插件。根因是服务端发布时生成了新的已上架记录 UUID，GUI 把它当安装 id，而本地原插件
 * 用的是作者源 UUID。
 *
 * 定案：安装身份固定为源 UUID（sourceUuid / installUuid），商店记录 UUID 只用于下载/列表。
 * 本文件钉 GUI 侧关键接线；控制器侧落盘与映射见 dispatch/plugin_download_layout_test.go。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { pluginInstallUuid } from '../src/components/js/utils/pluginIdentity.ts';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const read = (p: string) => fs.readFileSync(path.join(GUI, p), 'utf-8');
const PANEL = read('src/components/PluginStorePanel.vue');
const PANE = read('src/components/subcomponent/PluginStore/PluginDetailPane.vue');
const DETAIL_EDITOR = read('src/components/subcomponent/PluginStore/PluginDetailEditor.vue');

test('安装身份取值优先级：installUuid > sourceUuid > uuid', () => {
  assert.equal(pluginInstallUuid({ uuid: 'rec', sourceUuid: 'src', installUuid: 'inst' }), 'inst');
  assert.equal(pluginInstallUuid({ uuid: 'rec', sourceUuid: 'src' }), 'src');
  assert.equal(pluginInstallUuid({ uuid: 'rec' }), 'rec');
  assert.equal(pluginInstallUuid(null), '');
  // 空白值必须跳过，不能返回空串覆盖后面的有效值
  assert.equal(pluginInstallUuid({ uuid: 'rec', sourceUuid: '  ' }), 'rec');
});

test('PluginPackageGui 必须按 installUuid 落安装目录（不能用商店记录 UUID）', () => {
  const i = PANEL.indexOf("on('PluginPackageGui'");
  assert.ok(i >= 0, '缺少 PluginPackageGui 处理');
  const rest = PANEL.slice(i);
  const end = rest.indexOf('\non(\'');
  const body = end > 0 ? rest.slice(0, end) : rest;
  assert.ok(/const installUuid = String\(d\.installUuid \|\| d\.uuid \|\| ''\)/.test(body),
    '必须优先取 installUuid，并兼容旧版控制器的 uuid');
  // 2026-11-07 起 zip 落盘收编到主进程（plugin:install-gui 可选 zipBase64），渲染层不再
  // 自拼保存路径（getAppPath() 与主进程根目录不一致会导致「未找到插件包」循环报错）；
  // 安装身份仍由 installUuid 作为入参传下去，由 IPC 测试钉主进程侧的落盘路径。
  assert.ok(/pluginInstallGui\(installUuid, b64\)/.test(body), '必须按安装 UUID 连同包体调用 pluginInstallGui');
  assert.ok(!/pluginInstallGui\(uuid\)/.test(body), '不得再按商店记录 UUID 安装（会产生第二份）');
  assert.ok(!/saveFileWithBackup/.test(body), '渲染层不得再自算 zip 落盘路径（路径必须与主进程安装同源）');
});

test('下载/安装请求都携带「记录 UUID → 安装 UUID」映射（兼容旧版服务端）', () => {
  assert.ok(/function downloadSourcesFor/.test(PANEL), '下载必须有 sources 映射构造');
  assert.ok(/sources: downloadSourcesFor\(targets\)/.test(PANEL), 'DownloadPluginMarket 必须携带 sources');
  assert.ok(/function installUuidForUuid/.test(PANEL), '必须有请求 UUID → 安装 UUID 解析');
  assert.ok(/installUuids: installUuidsMap/.test(PANEL), 'InstallPlugin 必须携带 installUuids 映射');
});

test('已安装/启用/卸载按安装 UUID 判断，不再拿商店记录 UUID 直查', () => {
  assert.ok(/installedSet\.value\.has\(installUuidForUuid\(item\?\.uuid\)\)/.test(PANEL),
    '卡片/详情已安装状态必须按安装 UUID 判断');
  assert.ok(/pluginEnabledMap\[id\]/.test(PANEL) && /function enabledStateOf/.test(PANEL),
    '启用状态必须按安装 UUID 取');
  assert.ok(/pluginUninstallGui\(u\)/.test(PANEL) && /\.map\(\(u\) => installUuidForUuid\(u\)\)/.test(PANEL),
    '卸载必须把选中项解析成安装 UUID');
  // 旧写法必须消失：直接 installedSet.has(item.uuid) 会把「已安装」判成未安装
  assert.ok(!/installedSet\.value\.has\(item\.uuid\)/.test(PANEL), '不得再用商店记录 UUID 判断已安装');
});

test('「我的插件」按记录 UUID + 安装 UUID 双重去重（同一插件不显示两张卡）', () => {
  const i = PANEL.indexOf('const displayPlugins = computed(');
  assert.ok(i >= 0, '缺少 displayPlugins');
  const rest = PANEL.slice(i);
  const body = rest.slice(0, rest.indexOf('\nconst '));
  assert.ok(/pluginInstallUuid\(p\)/.test(body), '去重集合必须加入商店条目的安装 UUID');
  assert.ok(/known\.add\(String\(p\.uuid/.test(body), '去重集合仍须包含商店记录 UUID');
});

test('详情页 {uuid} 图片引用与上传 URL 使用安装身份', () => {
  for (const [name, src] of [['详情面板', PANE], ['详情编辑器', DETAIL_EDITOR], ['插件商店面板', PANEL]] as const) {
    assert.ok(/pluginInstallUuid\(/.test(src), `${name} 必须用 pluginInstallUuid 解析安装身份`);
  }
  assert.ok(/replace\(\/\\\{uuid\\\}\/g, pluginInstallUuid\(dp\)\)/.test(PANE),
    '详情面板 {uuid} 替换必须用安装 UUID');
  assert.ok(/replace\(\/\\\{uuid\\\}\/g, pluginInstallUuid\(props\.plugin\)\)/.test(DETAIL_EDITOR),
    '详情编辑器 {uuid} 替换必须用安装 UUID');
  // 2026-11-07：package.zip 落盘路径移到主进程（plugin:install-gui），护栏同步改钉 IPC 侧——
  // 落盘目录必须由入参 uuid（= 安装 UUID）决定，不得用商店记录 UUID。
  const IPC = read('electron/eleMain/plugin/ipcPlugin.ts');
  assert.ok(/GuiConfig', 'plugins', uuid, 'package\.zip/.test(IPC),
    '主进程 package.zip 落盘路径必须按安装 UUID');
});
