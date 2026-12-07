/**
 * tss-plugin:// 协议 URL 解析
 * 纯逻辑模块，不依赖 Electron
 *
 * URL 格式：tss-plugin://<pluginId>/<相对路径>
 * 特例：路径为 tss-sdk.js 时标记为 SDK 文件请求（由协议处理器统一返回 SDK 内容）
 */

/** 协议请求解析结果 */
export interface PluginRequest {
  pluginId: string;
  relPath: string;
  sdk: boolean;
}

/**
 * 解析 tss-plugin:// 协议的 URL
 * @param url 完整 URL 字符串
 * @returns 解析结果
 * @throws 非 tss-plugin 协议 / 缺 host / 缺路径时抛出错误
 */
export function parsePluginRequestUrl(url: string): PluginRequest {
  if (typeof url !== 'string' || !url.startsWith('tss-plugin://')) {
    throw new Error(`不是 tss-plugin 协议的 URL: ${url}`);
  }

  const rest = url.slice('tss-plugin://'.length);
  // 形如 tss-plugin:///index.html 时 host 为空
  if (rest.length === 0 || rest.startsWith('/')) {
    throw new Error(`tss-plugin URL 缺少插件 host: ${url}`);
  }

  const slashIndex = rest.indexOf('/');
  if (slashIndex === -1) {
    throw new Error(`tss-plugin URL 缺少路径: ${url}`);
  }

  const pluginId = rest.slice(0, slashIndex);
  const encodedPath = rest.slice(slashIndex + 1);
  if (pluginId.length === 0 || encodedPath.length === 0) {
    throw new Error(`tss-plugin URL 格式非法: ${url}`);
  }

  // 剥离 query/hash（2026-09-26 修复：iframe src 带 ?lang=cn 时，此前整段被当成文件名
  // → resolvePluginFilePath 找不到文件 → ERR_FILE_NOT_FOUND → 插件页永远空白）
  const cleanPath = encodedPath.split(/[?#]/, 1)[0];
  if (cleanPath.length === 0) {
    throw new Error(`tss-plugin URL 缺少路径: ${url}`);
  }
  // 解码百分号编码（如 %20），路径穿越校验由 resolvePluginFilePath 负责
  const relPath = decodeURIComponent(cleanPath);
  return { pluginId, relPath, sdk: relPath === 'tss-sdk.js' };
}
