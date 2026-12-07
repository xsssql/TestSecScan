/**
 * 插件右键菜单 composable
 *
 * 用法（在任意组件中）：
 *   const { pluginItems, onPluginItemClick } = usePluginContextMenu('taskList');
 *   模板中把 pluginItems 渲染进现有右键菜单，点击时把任务/漏洞上下文传给插件。
 */
import { computed, type ComputedRef } from 'vue';
import { collectMenuContributions, type PluginMenuContributionItem } from './contributions.ts';
import { getLoadedPlugins, getPluginBridge, isPluginEnabled } from './pluginHost';

export interface UsePluginContextMenu {
  /** 当前目标下所有可用插件的菜单项（已过滤停用插件与 disabled 项） */
  pluginItems: ComputedRef<PluginMenuContributionItem[]>;
  /**
   * 点击插件菜单项：向声明该菜单项的插件推送 menu:click 事件
   * @param item    菜单项（来自 pluginItems）
   * @param context 上下文对象，如 { taskId, vulnId }，随事件一并下发
   */
  onPluginItemClick: (item: PluginMenuContributionItem, context: Record<string, unknown>) => void;
}

export function usePluginContextMenu(target: string): UsePluginContextMenu {
  const pluginItems = computed(() =>
    collectMenuContributions(getLoadedPlugins(), target).filter((p) => isPluginEnabled(p.pluginId))
  );

  function onPluginItemClick(item: PluginMenuContributionItem, context: Record<string, unknown>): void {
    const bridge = getPluginBridge();
    if (!bridge) return;
    bridge.pushEvent(item.pluginId, 'menu:click', {
      menu: target,
      itemId: item.item.id,
      context: context ?? {},
    });
  }

  return { pluginItems, onPluginItemClick };
}
