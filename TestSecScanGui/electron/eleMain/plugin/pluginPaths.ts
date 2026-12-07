/**
 * 插件文件路径安全解析
 * 纯逻辑模块，不依赖 Electron
 *
 * 用途：tss-plugin:// 自定义协议与 plugin:read-file IPC 共用，
 * 确保任何情况下插件只能读取自己目录内的文件，杜绝路径穿越。
 */
import path from 'node:path';

/**
 * 把插件内的相对路径解析为绝对路径
 * @param root     插件根目录（如 plugins/）
 * @param pluginId 插件唯一标识（对应子目录名）
 * @param relPath  插件内相对路径（如 index.html、assets/app.js）
 * @returns 解析后的绝对路径
 * @throws 相对路径为空 / 绝对路径 / 含 .. 穿越时抛出错误
 */
export function resolvePluginFilePath(root: string, pluginId: string, relPath: string): string {
  if (typeof root !== 'string' || root.length === 0) {
    throw new Error('插件根目录不能为空');
  }
  if (typeof pluginId !== 'string' || pluginId.length === 0) {
    throw new Error('插件 id 不能为空');
  }
  if (typeof relPath !== 'string' || relPath.length === 0) {
    throw new Error('相对路径不能为空');
  }
  if (path.isAbsolute(relPath)) {
    throw new Error(`不允许使用绝对路径: ${relPath}`);
  }

  // 按 / 和 \ 拆分成段，任何一段为 .. 都视为穿越，直接拒绝
  const segments = relPath.split(/[\\/]/);
  if (segments.some((seg) => seg === '..')) {
    throw new Error(`不允许的路径穿越: ${relPath}`);
  }

  const pluginDir = path.join(root, pluginId);
  const resolved = path.join(pluginDir, relPath);

  // 二次校验（纵深防御）：解析结果必须仍在插件目录之内
  const dirPrefix = pluginDir.endsWith(path.sep) ? pluginDir : pluginDir + path.sep;
  if (resolved !== pluginDir && !resolved.startsWith(dirPrefix)) {
    throw new Error(`路径越界: ${relPath}`);
  }
  return resolved;
}
