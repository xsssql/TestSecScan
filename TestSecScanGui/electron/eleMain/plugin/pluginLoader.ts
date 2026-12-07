/**
 * 插件目录扫描
 * 纯逻辑模块，不依赖 Electron
 *
 * 扫描插件根目录下的一级子目录：
 * - 含 plugin.json 且校验通过 → valid 插件；
 * - 含 plugin.json 但校验失败 → invalid 插件并附带错误原因；
 * - 没有 plugin.json 的目录 → 直接忽略（不属于插件）。
 */
import fs from 'node:fs';
import path from 'node:path';
import { validatePluginManifest, type PluginManifest } from './pluginManifest.ts';

/** 单个插件的扫描结果 */
export interface PluginScanResult {
  pluginId: string;
  manifest?: PluginManifest;
  valid: boolean;
  error?: string;
}

/**
 * 扫描插件根目录
 * @param root 插件根目录绝对路径
 * @returns 插件扫描结果数组（按目录名排序，便于稳定展示）
 */
export function scanPluginDir(root: string): PluginScanResult[] {
  if (typeof root !== 'string' || root.length === 0) return [];
  if (!fs.existsSync(root) || !fs.statSync(root).isDirectory()) return [];

  const results: PluginScanResult[] = [];
  const entries = fs.readdirSync(root, { withFileTypes: true });

  for (const entry of entries) {
    // 只处理一级子目录
    if (!entry.isDirectory()) continue;

    const pluginId = entry.name;
    const manifestPath = path.join(root, pluginId, 'plugin.json');
    if (!fs.existsSync(manifestPath)) {
      // 没有 plugin.json 的目录不是插件，忽略
      continue;
    }

    try {
      const rawText = fs.readFileSync(manifestPath, 'utf-8');
      const rawJson: unknown = JSON.parse(rawText);
      const result = validatePluginManifest(rawJson);
      if (result.valid && result.manifest) {
        results.push({ pluginId, manifest: result.manifest, valid: true });
      } else {
        results.push({ pluginId, valid: false, error: result.error ?? 'manifest 校验失败' });
      }
    } catch (err: any) {
      // JSON 解析失败等情况
      results.push({ pluginId, valid: false, error: `plugin.json 解析失败: ${err?.message ?? String(err)}` });
    }
  }

  // 按目录名排序，保证结果稳定
  results.sort((a, b) => a.pluginId.localeCompare(b.pluginId));
  return results;
}
