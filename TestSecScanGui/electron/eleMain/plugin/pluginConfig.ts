/**
 * 插件配置持久化
 * 纯逻辑模块，不依赖 Electron（目录由调用方注入，便于测试）
 *
 * 每个插件一个 JSON 文件：<configDir>/<pluginId>.json
 * - 文件不存在 / 损坏时返回空对象（损坏文件保留，方便人工排查）；
 * - 写入时自动创建目录，使用原子写入避免半截文件。
 */
import fs from 'node:fs';
import path from 'node:path';

/** 读取插件配置，异常时安全返回空对象 */
export function getPluginConfig(configDir: string, pluginId: string): Record<string, unknown> {
  const file = path.join(configDir, `${pluginId}.json`);
  try {
    if (!fs.existsSync(file)) return {};
    const raw = JSON.parse(fs.readFileSync(file, 'utf-8'));
    if (typeof raw === 'object' && raw !== null && !Array.isArray(raw)) {
      return raw as Record<string, unknown>;
    }
    return {};
  } catch {
    // 配置文件损坏：保留原文件供排查，返回空配置
    return {};
  }
}

/** 覆盖写入插件配置（原子写：先写临时文件再改名） */
export function setPluginConfig(configDir: string, pluginId: string, config: Record<string, unknown>): void {
  fs.mkdirSync(configDir, { recursive: true });
  const file = path.join(configDir, `${pluginId}.json`);
  const tmpFile = `${file}.tmp`;
  fs.writeFileSync(tmpFile, JSON.stringify(config, null, 2), 'utf-8');
  fs.renameSync(tmpFile, file);
}
