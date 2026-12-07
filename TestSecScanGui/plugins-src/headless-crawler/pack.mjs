/**
 * 无头浏览器爬虫插件打包脚本：
 * 1. 把 vite 产物（dist/）同步到控制器插件包 Plugin/gui/<uuid>/build/（源码编辑可见）；
 * 2. 生成 GUI 安装副本 GuiConfig/plugins/<uuid>/（plugin.json + 平铺 build，等于安装器产物）；
 * 3. 同步 GUI 开发插件目录 plugins/<uuid>/（dev 模式主进程扫描的插件根）；
 * 4. 用 PowerShell 生成 GuiConfig/plugins/<uuid>/package.zip（对齐商店插件分发形态）。
 *
 * scan 端 wasm 不在这里构建 —— 用 build-plugins.sh / 手工 wasip1 编译
 * （见 Plugin/scan/<uuid>/wasmsrc/ 头注释），本脚本只管 GUI 端。
 */
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, 'dist');
const uuid = 'plugin-headless-crawler-0001';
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

// ── 原生源码保留：第三方开发者可直接拿到 Vue3 工程源码 ──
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
  name: '无头浏览器爬虫',
  version: '1.0.0',
  description: '接管「启用自动化爬虫」：自动化爬虫由无头浏览器渲染主导（HTTP GET 兜底），支持浏览器路径配置、有头/无头切换、协议头与请求体注入、安全测试代理透传',
  author: 'TestSecScan Plugin Store',
  entry: 'index.html',
  apiVersion: 1,
  permissions: [
    'tcp.*', 'mounts.register', 'system.*', 'pluginConfig.*', 'ui.*', 'theme.*', 'events.*',
  ],
};
fs.writeFileSync(path.join(guiRoot, 'plugin.json'), JSON.stringify(manifest, null, 2), 'utf8');
console.log('[pack] GUI 安装副本已更新:', guiRoot);

// 2.5) GUI 开发插件目录：TestSecScanGui/plugins/<uuid>/ 是主进程 dev 模式扫描的插件根
// （与 asset-collect 同款：先清空再平铺，避免旧 hash 命名的 assets 残留）
const devRoot = path.join(repo, 'plugins', uuid);
fs.rmSync(devRoot, { recursive: true, force: true });
fs.mkdirSync(devRoot, { recursive: true });
fs.cpSync(dist, devRoot, { recursive: true });
fs.rmSync(path.join(devRoot, 'tss-sdk.js'), { force: true }); // SDK 由宿主协议统一注入
fs.writeFileSync(path.join(devRoot, 'plugin.json'), JSON.stringify(manifest, null, 2), 'utf8');
console.log('[pack] GUI 开发插件目录已更新:', devRoot);

// 2.6) 详情页截图（images/）不参与 vite 构建：dev 目录重建后从控制器包回填，
//      避免重打包丢图（安装器自 2026-11-07 起把 Plugin/gui/<uuid>/images/ 平铺进安装副本）
{
  const srcImages = path.join(ctlPkg, 'Plugin', 'gui', uuid, 'images');
  for (const dstDir of [guiRoot, devRoot]) {
    if (fs.existsSync(srcImages)) {
      const dstImages = path.join(dstDir, 'images');
      fs.rmSync(dstImages, { recursive: true, force: true });
      fs.cpSync(srcImages, dstImages, { recursive: true });
    }
  }
  console.log('[pack] 详情页截图已回填 images/');
}

// 3) package.zip（顶层 Plugin/ 结构，PowerShell Compress-Archive）
// 注意：-Path 必须指向 **Plugin 目录本身**（不带 \* 通配），否则条目会丢掉顶层
// Plugin/ 前缀，GUI 安装器按 Plugin/gui/<uuid>/build 定位产物时会解析失败。
const zipPath = path.join(guiRoot, 'package.zip');
try { fs.rmSync(zipPath, { force: true }); } catch { /* ignore */ }
const stage = path.join(here, '.zipstage');
fs.rmSync(stage, { recursive: true, force: true });
fs.mkdirSync(path.join(stage, 'Plugin'), { recursive: true });
fs.cpSync(path.join(ctlPkg, 'Plugin'), path.join(stage, 'Plugin'), { recursive: true });
execFileSync('powershell.exe', [
  '-NoProfile', '-Command',
  `Compress-Archive -Path '${path.join(stage, 'Plugin')}' -DestinationPath '${zipPath}' -Force`,
], { stdio: 'inherit' });
fs.rmSync(stage, { recursive: true, force: true });
if (!fs.existsSync(zipPath)) { console.error('[pack] package.zip 生成失败（PowerShell Compress-Archive 无产物）'); process.exit(1); }
console.log('[pack] package.zip 已生成:', zipPath);
