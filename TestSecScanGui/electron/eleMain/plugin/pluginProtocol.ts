/**
 * tss-plugin:// 自定义协议注册
 *
 * 职责：
 * - 把 tss-plugin://<pluginId>/<path> 映射到插件目录内的真实文件；
 * - 路径 tss-sdk.js 统一返回宿主内置 SDK（plugins-sdk/tss-sdk.js）；
 * - HTML 响应统一注入主程序滚动条美化样式（2026-09-26：第三方插件页滚动条统一美化，
 *   插件源文件不做任何改动，注入只发生在协议响应层）；
 * - 只允许加载“已扫描且校验通过”的插件，杜绝协议越权读取任意目录。
 *
 * 注意：protocol.registerSchemesAsPrivileged 必须在 app ready 之前调用
 * （由 main.ts 顶部负责），本函数在 app ready 之后注册处理器。
 *
 * 2026-09-26：registerFileProtocol → protocol.handle（后者可对响应做流式改写，用于样式注入）。
 * 2026-09-26 晚回退改用 registerBufferProtocol：protocol.handle / net.fetch 都是 Electron 25+
 * 才有的 API，本项目锁定 electron 22.3.27，handle 不存在 → whenReady 内未捕获异常 →
 * 主窗口永远不会创建（进程活着但无窗口，见 log/gui-crash-*.log 的
 * "electron.protocol.handle is not a function"）。registerBufferProtocol 同样把响应交给
 * 处理器自行构造（Buffer），样式注入能力等价；代价是文件整个读进内存——插件静态资源
 * 都是小文件，可接受。
 * 2026-09-26 晚第二次修复：① mimeType 必须是裸 token（"text/html" 而非
 * "text/html; charset=utf-8"），带参数会让插件页导航被按纯文本渲染（<pre> 源码、脚本
 * 不执行 → 动态插件全白屏）；② 回传 data 必须 Buffer，字符串会 ERR_FAILED。
 */
import { protocol } from 'electron';
import fs from 'node:fs';
import { parsePluginRequestUrl } from './pluginUrl.ts';
import { resolvePluginFilePath } from './pluginPaths.ts';
import { scanPluginDir, type PluginScanResult } from './pluginLoader.ts';

/** 注册参数：插件根目录与 SDK 文件路径的提供者 */
export interface PluginProtocolOptions {
  getPluginRoot: () => string;
  getSdkPath: () => string;
}

/** 协议处理器启动前缓存的合法插件列表（启动时扫描一次） */
let knownPlugins: PluginScanResult[] = [];

/**
 * 注入到所有插件 HTML 页面的滚动条美化样式（主程序统一负责，2026-09-26）。
 * 中性灰配色 + 圆角滑块 + 透明轨道，在浅色/深色第三方插件页下都可接受；
 * `background-clip: padding-box` 让滑块与轨道之间留出呼吸感。
 */
const SCROLLBAR_STYLE = `<style id="tss-plugin-scrollbar">
::-webkit-scrollbar { width: 10px; height: 10px; }
::-webkit-scrollbar-track { background: rgba(0,0,0,0.04); }
::-webkit-scrollbar-thumb { background: #c3cddd; border-radius: 6px; border: 2px solid transparent; background-clip: padding-box; }
::-webkit-scrollbar-thumb:hover { background: #9fb0c6; }
::-webkit-scrollbar-corner { background: transparent; }
</style>`;

/**
 * 插件资源禁止缓存（2026-10-23 修）：自定义协议默认会被 Chromium 启发式缓存，
 * 更新插件后 iframe 可能拿到「新 index.html + 旧 app.js」的混合版本 —— 模板引用了
 * 新字段（如 nodeRows）而旧脚本没定义，页面直接渲染失败、按钮永久“刷新中”。
 * 每次请求都返回 no-store，保证重开插件页即加载磁盘上的最新产物。
 */
const NO_STORE_HEADERS: Record<string, string> = {
  'Cache-Control': 'no-store, no-cache, must-revalidate',
  Pragma: 'no-cache',
};

/** 给 HTML 注入滚动条样式：优先 </head> 前，其次 <html> 后，兜底拼接在最前 */
function injectScrollbarStyle(html: string): string {
  if (/<\/head>/i.test(html)) return html.replace(/<\/head>/i, SCROLLBAR_STYLE + '</head>');
  if (/<head[^>]*>/i.test(html)) return html.replace(/<head[^>]*>/i, (m) => m + SCROLLBAR_STYLE);
  if (/<html[^>]*>/i.test(html)) return html.replace(/<html[^>]*>/i, (m) => m + SCROLLBAR_STYLE);
  return SCROLLBAR_STYLE + html;
}

/** 扩展名 → MIME。buffer 协议没有 registerFileProtocol 的自动探测，必须自己给。
 *  只给**裸 MIME token，禁止拼 "; charset=..." 参数**：Electron 22 的
 *  registerBufferProtocol 对带参数的 mimeType 会把整次导航按纯文本渲染
 *  （<pre> 显示源码、脚本全不执行，2026-09-26 实测）；文本编码由
 *  HTML 内 <meta charset> / 页面编码兜底，无需依赖响应头 */
const MIME_BY_EXT: Record<string, string> = {
  html: 'text/html', htm: 'text/html',
  js: 'text/javascript', mjs: 'text/javascript', cjs: 'text/javascript',
  css: 'text/css', json: 'application/json', txt: 'text/plain',
  xml: 'application/xml', yaml: 'text/yaml', yml: 'text/yaml',
  svg: 'image/svg+xml', png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg',
  gif: 'image/gif', webp: 'image/webp', ico: 'image/x-icon', bmp: 'image/bmp',
  woff: 'font/woff', woff2: 'font/woff2', ttf: 'font/ttf', otf: 'font/otf', eot: 'application/vnd.ms-fontobject',
  mp3: 'audio/mpeg', ogg: 'audio/ogg', wav: 'audio/wav', mp4: 'video/mp4', webm: 'video/webm',
  pdf: 'application/pdf', wasm: 'application/wasm', md: 'text/markdown',
};

function mimeOf(file: string): string {
  const ext = file.slice(file.lastIndexOf('.') + 1).toLowerCase();
  return MIME_BY_EXT[ext] ?? 'application/octet-stream';
}

/** 注册 tss-plugin 文件协议（registerBufferProtocol：Electron 22 可用，可对 HTML 响应注入主程序样式） */
export function registerPluginProtocol(opts: PluginProtocolOptions): void {
  // 启动时扫描一次，作为协议可访问白名单
  knownPlugins = scanPluginDir(opts.getPluginRoot());

  protocol.registerBufferProtocol('tss-plugin', (request, callback) => {
    try {
      const req = parsePluginRequestUrl(request.url);

      // SDK 文件：无论请求落在哪个插件下，都返回宿主内置 SDK（mimeType 必须裸 token，见 mimeOf 说明）
      if (req.sdk) {
        const sdk = opts.getSdkPath();
        if (!fs.existsSync(sdk)) return callback({ statusCode: 404, mimeType: 'text/plain', data: Buffer.from('sdk not found'), headers: NO_STORE_HEADERS });
        return callback({ mimeType: 'text/javascript', data: fs.readFileSync(sdk), headers: NO_STORE_HEADERS });
      }

      // 插件必须存在于白名单且 manifest 校验通过
      const known = knownPlugins.find((p) => p.pluginId === req.pluginId && p.valid);
      if (!known) {
        console.warn(`[tss-plugin] 拒绝访问未知或无效插件: ${req.pluginId}`);
        return callback({ statusCode: 404, mimeType: 'text/plain', data: Buffer.from('not found'), headers: NO_STORE_HEADERS }); // 原 registerFileProtocol 的 ERR_FILE_NOT_FOUND
      }

      // 路径穿越防护由 resolvePluginFilePath 保证
      const file = resolvePluginFilePath(opts.getPluginRoot(), req.pluginId, req.relPath);
      if (!fs.existsSync(file) || !fs.statSync(file).isFile()) {
        // 此分支曾无日志：排查插件页 ERR_FAILED 时干扰定位，必须打出来
        console.warn(`[tss-plugin] 插件文件不存在: ${req.pluginId}/${req.relPath} → ${file}`);
        return callback({ statusCode: 404, mimeType: 'text/plain', data: Buffer.from('not found'), headers: NO_STORE_HEADERS });
      }

      // HTML：注入主程序滚动条美化样式后再返回（非 HTML 文件原样直通）。
      // data 必须 Buffer：Electron 22 的 registerBufferProtocol 回传字符串会导致
      // 该请求整体 ERR_FAILED（实测 2026-09-26；Buffer 一切正常）。
      // mimeType 不带 "; charset=utf-8" 参数：带参数时导航加载会被 Chromium 按纯文本
      // 渲染（<pre> 显示源码、脚本不执行），编码交给 HTML 内的 <meta charset> 兜底
      if (/\.html?$/i.test(file)) {
        const html = injectScrollbarStyle(fs.readFileSync(file, 'utf-8'));
        return callback({ mimeType: 'text/html', data: Buffer.from(html, 'utf-8'), headers: NO_STORE_HEADERS });
      }
      return callback({ mimeType: mimeOf(file), data: fs.readFileSync(file), headers: NO_STORE_HEADERS });
    } catch (err: any) {
      console.error('[tss-plugin] 协议请求处理失败:', err?.message ?? err);
      return callback({ statusCode: 500, mimeType: 'text/plain', data: Buffer.from('error'), headers: NO_STORE_HEADERS });
    }
  });
}

/** 重新扫描插件白名单（插件管理器“重新加载”时调用） */
export function refreshKnownPlugins(pluginRoot: string): PluginScanResult[] {
  knownPlugins = scanPluginDir(pluginRoot);
  return knownPlugins;
}
