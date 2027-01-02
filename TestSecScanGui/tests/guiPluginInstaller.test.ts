/**
 * 商店 GUI 插件安装器单元测试
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createZip } from '../electron/eleMain/zipPack.ts';
import { extractZip } from '../electron/eleMain/plugin/zipUnpack.ts';
import {
  buildGuiPluginInstall,
  describeGuiPluginInstallFailure,
  extractPluginName,
  extractPluginVersion,
  STORE_GUI_DEFAULT_PERMISSIONS,
} from '../electron/eleMain/plugin/guiPluginInstaller.ts';

test('extractPluginVersion 只认 info.yaml 顶层 version，缺省回退（2027-01-02）', () => {
  assert.equal(extractPluginVersion('version: "1.5.0"\nlanguages:\n  cn:\n    version: "9.9.9"\n', '0.0.0'), '1.5.0');
  assert.equal(extractPluginVersion("version: '2.3.4' # 注释", '0.0.0'), '2.3.4');
  // 只有 languages 块内有 version（不是插件版本）/ 非语义化值 / 没有 info.yaml → 回退
  assert.equal(extractPluginVersion('languages:\n  cn:\n    version: "9.9.9"\n', '0.0.0'), '0.0.0');
  assert.equal(extractPluginVersion('version: "next"', '0.0.0'), '0.0.0');
  assert.equal(extractPluginVersion(undefined, '0.0.0'), '0.0.0');
});

function makeStoreZip(pluginId: string): Buffer {
  return createZip([
    {
      name: `Plugin/gui/${pluginId}/build/app.js`,
      content: Buffer.from('window.tss && window.tss.ui.notify("hi")'),
    },
    {
      name: `Plugin/gui/${pluginId}/build/lang.json`,
      content: Buffer.from('{"cn":{"name":"示例"}}'),
    },
    {
      name: `Plugin/Controller/${pluginId}/info.yaml`,
      content: Buffer.from('pluginUUID: ' + pluginId + '\nversion: "1.2.0"\nauthor: 测试作者\nlanguages:\n  cn:\n    name: 示例插件\n'),
    },
    {
      name: `Plugin/scan/${pluginId}/build/scan.wasm`,
      content: Buffer.from([0x00, 0x61, 0x73, 0x6d]),
    },
  ]);
}

test('builds index.html wrapper and manifest with flattened build files', () => {
  const pluginId = 'plugin-gui-test-0001';
  const entries = extractZip(makeStoreZip(pluginId));
  const result = buildGuiPluginInstall(entries, pluginId);
  assert.ok(result, '应生成安装结果');
  assert.equal(result.pluginId, pluginId);
  assert.equal(result.name, '示例插件');
  assert.equal(result.entry, 'index.html');

  const paths = result.files.map((f) => f.path);
  assert.ok(paths.includes('app.js'), 'build/app.js 应平铺到根目录');
  assert.ok(paths.includes('lang.json'), 'build 其它产物应一并复制');
  assert.ok(paths.includes('index.html'));
  assert.ok(paths.includes('plugin.json'));

  const manifest = JSON.parse(result.files.find((f) => f.path === 'plugin.json')!.content.toString());
  assert.equal(manifest.id, pluginId);
  // 2027-01-02：version 取 info.yaml 顶层 version（此前写死 1.0.0，插件页显示的版本与控制器对不上）
  assert.equal(manifest.version, '1.2.0');
  assert.equal(manifest.author, '测试作者');
  assert.deepEqual(manifest.permissions, STORE_GUI_DEFAULT_PERMISSIONS);
  const index = result.files.find((f) => f.path === 'index.html')!.content.toString();
  assert.ok(index.includes('tss-sdk.js'));
  assert.ok(index.includes('app.js'));
});

test('returns null when gui build artifacts are missing', () => {
  const zip = createZip([
    { name: 'Plugin/Controller/x/info.yaml', content: Buffer.from('x') },
  ]);
  const entries = extractZip(zip);
  assert.equal(buildGuiPluginInstall(entries, 'x'), null);
  // 2026-10-20：失败原因必须可操作（指出缺的是哪个目录、该把什么放进去）
  const reason = describeGuiPluginInstallFailure(entries, 'x');
  assert.match(reason, /缺少 GUI 目标目录 Plugin\/gui\/x\//);
});

test('explains missing build directory when gui target exists but build is absent', () => {
  const zip = createZip([
    { name: 'Plugin/gui/plugin-x/src/main.js', content: Buffer.from('console.log(1)') },
    { name: 'Plugin/Controller/plugin-x/info.yaml', content: Buffer.from('x') },
  ]);
  const entries = extractZip(zip);
  assert.equal(buildGuiPluginInstall(entries, 'plugin-x'), null);
  const reason = describeGuiPluginInstallFailure(entries, 'plugin-x');
  assert.match(reason, /缺少 Plugin\/gui\/plugin-x\/build\//);
  assert.match(reason, /npm run build|pnpm build/);
});

test('extractPluginName picks cn name and falls back', () => {
  assert.equal(
      extractPluginName('languages:\n  cn:\n    name: 中文名\n  en:\n    name: En\n', 'fallback'),
      '中文名'
  );
  assert.equal(extractPluginName(undefined, 'fallback'), 'fallback');
});

// 3.894 回归：已上架记录 uuid（发布时新生成）≠ 包内 id 目录（提交时的源 id）——
// 历史已上架包两者错位，安装器必须按包内实际 id 目录解析（镜像服务端
// pluginTargetIDName 的宽容语义），否则报"插件包缺少 GUI 目标目录"。
test('installs store package whose inner id dir differs from record uuid', () => {
  const recordUuid = 'plugin-14a9eab9c3e5a5f0d496088dad623c04'; // 商店记录 uuid（发布时生成）
  const innerId = 'plugin-9f2c1116a0b34c7d8e9f001122334455';   // 包内实际 id（提交时源 id）
  const zip = createZip([
    { name: `Plugin/gui/${innerId}/build/index.html`, content: Buffer.from('<!DOCTYPE html><p>ok</p>') },
    { name: `Plugin/gui/${innerId}/build/app.js`, content: Buffer.from('window.tss && window.tss.ui.notify("hi")') },
    { name: `Plugin/Controller/${innerId}/info.yaml`, content: Buffer.from('pluginUUID: ' + innerId + '\nlanguages:\n  cn:\n    name: TCP 数据监控器\n') },
  ]);
  const entries = extractZip(zip);
  const result = buildGuiPluginInstall(entries, recordUuid);
  assert.ok(result, 'id 目录错位的历史包也应能安装');
  assert.equal(result.pluginId, recordUuid, 'SDK 插件 id 仍用记录 uuid');
  assert.equal(result.name, 'TCP 数据监控器');
  const paths = result.files.map((f) => f.path);
  assert.ok(paths.includes('index.html'), 'build 自带 index.html 应原样安装');
  assert.ok(paths.includes('app.js'));
  const manifest = JSON.parse(result.files.find((f) => f.path === 'plugin.json')!.content.toString());
  assert.equal(manifest.id, recordUuid);
});

// Controller 目标 id 同样错位时 info.yaml 也要找得到（插件名取自 info.yaml）
test('resolves mismatched Controller id dir for info.yaml', () => {
  const recordUuid = 'plugin-aaaa1111222233334444555566667777';
  const innerId = 'plugin-bbbb1111222233334444555566667777';
  const zip = createZip([
    { name: `Plugin/gui/${innerId}/build/app.mjs`, content: Buffer.from('export {}') },
    { name: `Plugin/Controller/${innerId}/info.yaml`, content: Buffer.from('languages:\n  cn:\n    name: 错位包\n') },
  ]);
  const entries = extractZip(zip);
  const result = buildGuiPluginInstall(entries, recordUuid);
  assert.ok(result);
  assert.equal(result.name, '错位包');
});
