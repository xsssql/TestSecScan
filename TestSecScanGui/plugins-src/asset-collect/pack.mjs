/**
 * 资产收集插件打包脚本：
 * 1. 把 vite 产物（dist/）同步到控制器插件包 Plugin/gui/<uuid>/build/（源码编辑可见）；
 * 2. 生成 GUI 安装副本 GuiConfig/plugins/<uuid>/（plugin.json + 平铺 build，等于安装器产物）；
 * 3. 用 PowerShell 生成 GuiConfig/plugins/<uuid>/package.zip（对齐商店插件分发形态）。
 */
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, 'dist');
const uuid = 'plugin-assets-0001';
const repo = path.resolve(here, '..', '..');           // TestSecScanGui/
const ws = path.resolve(repo, '..');                          // TestSecScan/
const ctlPkg = path.join(ws, 'TestSecController', 'CtlConfig', 'plugins', uuid);
const guiBuild = path.join(ctlPkg, 'Plugin', 'gui', uuid, 'build');
const guiRoot = path.join(repo, 'GuiConfig', 'plugins', uuid);

if (!fs.existsSync(dist)) { console.error('dist 不存在，先跑 npm run build'); process.exit(1); }

// 1) 同步到控制器插件包（整目录替换 build）
fs.rmSync(guiBuild, { recursive: true, force: true });
fs.mkdirSync(guiBuild, { recursive: true });
fs.cpSync(dist, guiBuild, { recursive: true });
fs.rmSync(path.join(guiBuild, 'tss-sdk.js'), { force: true }); // 预览 mock 不进包
console.log('[pack] 控制器插件包 build 已更新:', guiBuild);

// ── 原生源码保留（2026-09-26）：第三方开发者可直接拿到 Vue3 工程源码 ──
const sourceRoot = path.join(ctlPkg, 'Plugin', 'gui', uuid, 'source');
fs.rmSync(sourceRoot, { recursive: true, force: true });
fs.mkdirSync(sourceRoot, { recursive: true });
for (const f of fs.readdirSync(here)) {
  if (['node_modules', 'dist', '.zipstage', 'pack.mjs'].includes(f)) continue;
  fs.cpSync(path.join(here, f), path.join(sourceRoot, f), { recursive: true });
}
console.log('[pack] 原生源码已保留:', sourceRoot);

// 2) GUI 安装副本（等于 guiPluginInstaller 的产物：平铺 + plugin.json）
fs.rmSync(path.join(guiRoot, 'build'), { recursive: true, force: true });
for (const f of fs.readdirSync(dist)) {
  const src = path.join(dist, f);
  const dst = path.join(guiRoot, f);
  fs.cpSync(src, dst, { recursive: true });
}
const manifest = {
  id: uuid,
  name: '资产收集',
  version: '1.0.0',
  description: '来自插件商店的 GUI 插件（资产收集，原生 Vue3 构建）',
  author: 'TestSecScan Plugin Store',
  entry: 'index.html',
  apiVersion: 1,
  permissions: [
    'tcp.*', 'mounts.register', 'webtask.sendUrls', 'task.*', 'vuln.*',
    'scanResult.*', 'crypto.*', 'system.*', 'replay.*',
    'config.get', 'pluginConfig.*', 'ui.*', 'theme.*', 'events.*',
  ],
};
fs.writeFileSync(path.join(guiRoot, 'plugin.json'), JSON.stringify(manifest, null, 2), 'utf8');
console.log('[pack] GUI 安装副本已更新:', guiRoot);

// 2.5) GUI 开发插件目录（2026-09-27 补）：TestSecScanGui/plugins/<uuid>/ 是主进程
// dev 模式扫描的插件根 —— 此前漏同步，dev 下加载的一直是旧构建产物
// （真实事故：源码已有暗色主题跟随，界面却始终白天/白底）。先清空再平铺，
// 避免旧 hash 命名的 assets 残留。
const devRoot = path.join(repo, 'plugins', uuid);
fs.rmSync(devRoot, { recursive: true, force: true });
fs.mkdirSync(devRoot, { recursive: true });
fs.cpSync(dist, devRoot, { recursive: true });
fs.rmSync(path.join(devRoot, 'tss-sdk.js'), { force: true }); // SDK 由宿主协议统一注入
fs.writeFileSync(path.join(devRoot, 'plugin.json'), JSON.stringify(manifest, null, 2), 'utf8');
console.log('[pack] GUI 开发插件目录已更新:', devRoot);

// 3) package.zip（顶层 Plugin/ 结构，PowerShell Compress-Archive）
const zipPath = path.join(guiRoot, 'package.zip');
try { fs.rmSync(zipPath, { force: true }); } catch { /* ignore */ }
const stage = path.join(here, '.zipstage');
fs.rmSync(stage, { recursive: true, force: true });
fs.mkdirSync(path.join(stage, 'Plugin'), { recursive: true });
fs.cpSync(path.join(ctlPkg, 'Plugin'), path.join(stage, 'Plugin'), { recursive: true });
execFileSync('powershell.exe', [
  '-NoProfile', '-Command',
  `Compress-Archive -Path '${path.join(stage, 'Plugin')}\*' -DestinationPath '${zipPath}' -Force`,
], { stdio: 'inherit' });
fs.rmSync(stage, { recursive: true, force: true });
console.log('[pack] package.zip 已生成:', zipPath);
