/**
 * 外部插件系统的 IPC 处理器
 *
 * 通道清单（与 preload.ts / 设计文档一致）：
 * - plugin:list          扫描插件目录，返回 manifest 校验结果列表
 * - plugin:fingerprints  枚举插件目录一级子目录的内容指纹（对账基准，不依赖加载结果）
 * - plugin:read-file     读取插件目录内文件（受限，禁止越权）
 * - plugin-config:get    读取插件自身配置（userData/pluginConfigs/<pluginId>.json）
 * - plugin-config:set    保存插件自身配置
 */
import { ipcMain, app } from 'electron';
import fs from 'node:fs';
import path from 'node:path';
import { scanPluginDir } from './pluginLoader.ts';
import { scanPluginFingerprints } from './pluginFingerprint.ts';
import { resolvePluginFilePath } from './pluginPaths.ts';
import { getPluginConfig, setPluginConfig } from './pluginConfig.ts';
import { extractZip } from './zipUnpack.ts';
import { buildGuiPluginInstall, describeGuiPluginInstallFailure } from './guiPluginInstaller.ts';
import { refreshKnownPlugins } from './pluginProtocol.ts';
// 主进程→渲染层统一安全通道（2026-10-14）：渲染帧失效时裸 webContents.send 会被
// Electron 内部刷满 'Error sending from webFrameMain'（异常在内部被吞，外面拦不住）
import { sendToWindow, canSendTo } from '../windowSend';

/** 单文件读取上限：5MB，防止插件文件过大拖垮主进程 */
const MAX_PLUGIN_FILE_SIZE = 5 * 1024 * 1024;

/** 注册参数：插件根目录提供者 */
export interface PluginIpcOptions {
  getPluginRoot: () => string;
  getGuiConfigRoot: () => string;
  getMainWindow: () => any;
}

/** 插件配置持久化目录（userData/pluginConfigs） */
function pluginConfigDir(): string {
  return path.join(app.getPath('userData'), 'pluginConfigs');
}

/**
 * 注册插件系统 IPC（在 app ready 后调用）
 * @param opts 插件根目录提供者
 */
export function registerPluginIpc(opts: PluginIpcOptions): void {
  // 插件列表：扫描 + manifest 校验
  ipcMain.handle('plugin:list', async () => scanPluginDir(opts.getPluginRoot()));

  // 插件目录内容指纹（2026-09-28）：对账基准改为「目录内容」而非「已加载清单」——
  // 插件页白屏/加载失败时它照样在指纹表里，控制器才能算出缺失/陈旧/多余三类差异。
  // 算法与 Go 侧 pluginDirHash 逐字镜像（见 pluginFingerprint.ts 文件头）。
  ipcMain.handle('plugin:fingerprints', async () => scanPluginFingerprints(opts.getPluginRoot()));

  // 受限文件读取：只能读插件目录内的文件
  ipcMain.handle('plugin:read-file', async (_event, pluginId: string, relPath: string) => {
    const file = resolvePluginFilePath(opts.getPluginRoot(), pluginId, relPath);
    const stat = fs.statSync(file);
    if (!stat.isFile()) {
      throw new Error('目标不是文件');
    }
    if (stat.size > MAX_PLUGIN_FILE_SIZE) {
      throw new Error('插件文件超过 5MB 读取上限');
    }
    return fs.readFileSync(file, 'utf-8');
  });

  // 插件自身配置读写
  ipcMain.handle('plugin-config:get', async (_event, pluginId: string) =>
    getPluginConfig(pluginConfigDir(), pluginId)
  );
  ipcMain.handle('plugin-config:set', async (_event, pluginId: string, config: Record<string, unknown>) => {
    setPluginConfig(pluginConfigDir(), pluginId, config ?? {});
    return { ok: true };
  });

  // 商店 GUI 目标插件 → 外部插件 SDK 安装：
  // 读取 GuiConfig/plugins/<uuid>/package.zip，解压并把 Plugin/gui/<uuid>/build 产物
  // 转换为 plugins/<uuid>/（plugin.json + index.html + 资源），通知渲染进程刷新插件 tab。
  // zipBase64（2026-11-07 可选参数）：控制器 PluginPackageGui 推送链路把 zip 直接交给主进程
  // 落盘后再安装。此前渲染层用 getAppPath() 自算保存路径、主进程用 getGuiConfigRoot() 读——
  // 两个根目录在部分启动形态下不一致（dev 以 userData 回退启动时最典型），包保存到 A 处、
  // 安装去 B 处找 →「未找到插件包」，且指纹永远缺失 → 控制器每次启动都补发 → 报错风暴。
  ipcMain.handle('plugin:install-gui', async (_event, uuid: string, zipBase64?: string) => {
    if (typeof uuid !== 'string' || !/^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/.test(uuid)) {
      throw new Error('非法插件 uuid');
    }
    const zipPath = path.join(opts.getGuiConfigRoot(), 'GuiConfig', 'plugins', uuid, 'package.zip');
    if (typeof zipBase64 === 'string' && zipBase64.length > 0) {
      const zipBuf = Buffer.from(zipBase64, 'base64');
      if (zipBuf.length < 4) {
        throw new Error('插件包内容无效（base64 解码后为空）');
      }
      fs.mkdirSync(path.dirname(zipPath), { recursive: true });
      fs.writeFileSync(zipPath, zipBuf);
    }
    if (!fs.existsSync(zipPath)) {
      throw new Error(`未找到插件包: ${zipPath}`);
    }
    const zipBuf = fs.readFileSync(zipPath);
    const entries = extractZip(zipBuf);
    const result = buildGuiPluginInstall(entries, uuid);
    if (!result) {
      throw new Error(describeGuiPluginInstallFailure(entries, uuid));
    }
    const pluginRoot = opts.getPluginRoot();
    const destRoot = path.join(pluginRoot, uuid);
    // 路径安全：目标目录必须仍在插件根目录内
    if (!destRoot.startsWith(path.join(pluginRoot) + path.sep)) {
      throw new Error('安装路径越界');
    }
    fs.mkdirSync(destRoot, { recursive: true });
    for (const f of result.files) {
      if (path.isAbsolute(f.path) || f.path.includes('..')) {
        throw new Error(`非法文件路径: ${f.path}`);
      }
      // 子目录文件（如 js/vue.global.prod.js）：先建父目录，否则 writeFileSync ENOENT
      // （2026-09-26 修复：此前只建了顶层目录，Vue3 插件包带 js/ 子目录时装不上）
      const destFile = path.join(destRoot, f.path);
      fs.mkdirSync(path.dirname(destFile), { recursive: true });
      fs.writeFileSync(destFile, f.content);
    }
    // 刷新 tss-plugin 协议白名单（关键：白名单只在此处启动扫描一次，
    // 不刷新则新装插件 iframe 一直被协议层拒绝 → 页面空白）
    refreshKnownPlugins(pluginRoot);
    // 通知渲染进程：插件已安装，刷新插件 tab（需重新 loadPlugins 注册桥会话）
    const win = opts.getMainWindow?.();
    if (canSendTo(win)) {
      sendToWindow(win, 'plugin:installed', { uuid, name: result.name });
    }
    return { installed: true, pluginId: uuid, name: result.name };
  });

  // 卸载 GUI 已安装插件（2026-09-26）：删除 plugins/<uuid>/ 安装副本与 GuiConfig/plugins/<uuid>/package.zip，
  // 通知渲染进程刷新插件 tab。控制器本地插件目录不受影响（重装时重新推包）。
  ipcMain.handle('plugin:uninstall-gui', async (_event, uuid: string) => {
    if (typeof uuid !== 'string' || !/^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/.test(uuid)) {
      throw new Error('非法插件 uuid');
    }
    const pluginRoot = opts.getPluginRoot();
    const destRoot = path.join(pluginRoot, uuid);
    if (!destRoot.startsWith(path.join(pluginRoot) + path.sep)) {
      throw new Error('安装路径越界');
    }
    fs.rmSync(destRoot, { recursive: true, force: true });
    const zipPath = path.join(opts.getGuiConfigRoot(), 'GuiConfig', 'plugins', uuid, 'package.zip');
    try { fs.rmSync(zipPath, { force: true }); } catch { /* 包缺失时忽略 */ }
    // 卸载后同样刷新协议白名单（插件目录已删，继续放行会 ERR_FILE_NOT_FOUND 且暴露探测面）
    refreshKnownPlugins(pluginRoot);
    const win = opts.getMainWindow?.();
    if (canSendTo(win)) {
      sendToWindow(win, 'plugin:uninstalled', { uuid });
    }
    return { uninstalled: true, pluginId: uuid };
  });

  // 幽灵插件对账清理（2026-09-27，2026-09-28 改为指纹差集驱动）：控制器 SyncPluginGuiParts
  // 收到 GUI 的**目录指纹表**后按控制器目录为基准回三类差异——
  //   unknown=控制器已无包的幽灵（GUI 有、控制器没有）、stale=同名但内容不一致（陈旧副本）。
  // 本 handler 据此清 GUI 本地：
  //   - GuiConfig/plugins/<uuid>/：package.zip 缓存（只可能来自控制器推送）——一律整目录删除；
  //   - plugins/<uuid>/ 运行副本：**打包版**删除并通知渲染层关页签；**dev 模式**先移到
  //     plugins/.reconcile-trash/<uuid>-<时间戳>/（不真删：dev 的 pluginsRoot 就是仓库
  //     TestSecScanGui/plugins，里面既有官方插件 dev 源也有历史遗留目录，直接 rm 会丢源码；
  //     移到点开头目录后协议白名单/加载扫描都不再可见，目录里也不会再冒出"多余插件"）。
  ipcMain.handle('plugin:reconcile-ghosts', async (_event, unknownList: unknown, staleList: unknown) => {
    const ids = (arr: unknown): string[] =>
      Array.isArray(arr)
        ? arr.filter((u): u is string => typeof u === 'string' && /^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/.test(u))
        : [];
    // 相容旧调用：第一个参数若是删除墓碑（旧协议 deleted），同样按幽灵处理
    const ghosts = Array.from(new Set([...ids(unknownList), ...ids(staleList)]));
    const pluginRoot = opts.getPluginRoot();
    const devMode = !app.isPackaged;
    const removed: string[] = [];   // 运行副本已删（打包版）
    const cacheOnly: string[] = []; // 仅清了 zip 缓存（dev 模式）
    for (const uuid of ghosts) {
      try {
        fs.rmSync(path.join(opts.getGuiConfigRoot(), 'GuiConfig', 'plugins', uuid), { recursive: true, force: true });
        const destRoot = path.join(pluginRoot, uuid);
        if (devMode) {
          if (fs.existsSync(destRoot)) {
            const trashRoot = path.join(pluginRoot, '.reconcile-trash');
            fs.mkdirSync(trashRoot, { recursive: true });
            // 同一插件最多留一份回收副本（每轮对账都新建带时间戳的目录会无限堆积）
            for (const name of fs.readdirSync(trashRoot)) {
              if (name === uuid || name.startsWith(uuid + '-')) {
                fs.rmSync(path.join(trashRoot, name), { recursive: true, force: true });
              }
            }
            const trash = path.join(trashRoot, `${uuid}-${Date.now()}`);
            try {
              fs.renameSync(destRoot, trash);
            } catch {
              fs.cpSync(destRoot, trash, { recursive: true });
              fs.rmSync(destRoot, { recursive: true, force: true });
            }
          }
          cacheOnly.push(uuid);
        } else {
          fs.rmSync(destRoot, { recursive: true, force: true });
          removed.push(uuid);
        }
      } catch { /* 单个失败不阻塞其余 */ }
    }
    if (devMode ? ghosts.length > 0 : removed.length > 0) {
      refreshKnownPlugins(pluginRoot);
      const win = opts.getMainWindow?.();
      if (canSendTo(win)) {
        for (const uuid of ghosts) {
          sendToWindow(win, 'plugin:uninstalled', { uuid });
        }
      }
    }
    return { removed, cacheOnly, total: ghosts.length, devMode };
  });
}
