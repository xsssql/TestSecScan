/**
 * 插件贡献点（contributes）收集与合并
 * 纯逻辑模块：把多个插件 manifest 声明的右键菜单项按目标收集、去重、合并。
 */

/** 插件清单的宽松结构（取自主进程 plugin:list 返回，避免跨工程强类型耦合） */
export interface LoadedPluginLike {
  pluginId: string;
  manifest?: {
    contributes?: {
      menus?: Array<{
        target: string;
        items: Array<{ id: string; label: string; enabled?: boolean }>;
      }>;
    };
  };
}

/** 一个来自插件的菜单项（含所属插件） */
export interface PluginMenuContributionItem {
  pluginId: string;
  item: { id: string; label: string; enabled?: boolean };
}

/** 合并后的统一菜单项 */
export interface MergedMenuItem {
  key: string;
  label: string;
  builtin?: boolean;
  pluginId?: string;
  itemId?: string;
}

/** 收集指定目标（target）下所有插件声明的可用菜单项 */
export function collectMenuContributions(
  plugins: LoadedPluginLike[],
  target: string
): PluginMenuContributionItem[] {
  const out: PluginMenuContributionItem[] = [];
  for (const p of plugins) {
    const menus = p.manifest?.contributes?.menus ?? [];
    const menu = menus.find((m) => m.target === target);
    if (!menu) continue;
    for (const item of menu.items) {
      if (item.enabled === false) continue;
      out.push({ pluginId: p.pluginId, item });
    }
  }
  return out;
}

/**
 * 合并内置菜单项与插件菜单项
 * - 顺序：内置项在前，插件项在后；
 * - 去重：插件项按 `pluginId:itemId` 去重（同名项保留第一个）。
 */
export function mergeMenuItems(
  builtin: MergedMenuItem[],
  pluginItems: PluginMenuContributionItem[]
): MergedMenuItem[] {
  const merged: MergedMenuItem[] = [...builtin];
  const seen = new Set<string>(builtin.map((m) => m.key));
  for (const pi of pluginItems) {
    const key = `${pi.pluginId}:${pi.item.id}`;
    if (seen.has(key)) continue;
    seen.add(key);
    merged.push({
      key,
      label: pi.item.label,
      pluginId: pi.pluginId,
      itemId: pi.item.id,
    });
  }
  return merged;
}
