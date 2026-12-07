<!--
  通用插件右键菜单（悬浮）
  用于没有内置右键菜单的扩展点（系统总览 / 扫描结果空白区 / 数据包重放 / 新建任务等）：
  仅渲染插件声明的菜单项，点击后向对应插件推送 menu:click 事件。
-->
<template>
  <Teleport to="body">
    <div
        v-if="visible && items.length"
        v-ctx-fit
        class="tss-plugin-ctx-menu"
        :style="{ top: y + 'px', left: x + 'px' }"
        @click.stop
    >
      <div
          v-for="it in items"
          :key="it.pluginId + ':' + it.item.id"
          class="tss-plugin-ctx-item"
          @click="onClick(it)"
      >
        {{ it.item.label }}
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from 'vue';
import { collectMenuContributions, type PluginMenuContributionItem } from './contributions.ts';
import { getLoadedPlugins, getPluginBridge, isPluginEnabled } from './pluginHost';

const props = defineProps<{
  visible: boolean;
  x: number;
  y: number;
  /** 扩展点目标：taskCreate / scanResultList / overview / replayList 等 */
  target: string;
  /** 随 menu:click 事件下发给插件的上下文 */
  context?: Record<string, unknown>;
}>();

const emit = defineEmits<{ (e: 'close'): void }>();

const items = computed(() =>
  collectMenuContributions(getLoadedPlugins(), props.target).filter((p) => isPluginEnabled(p.pluginId))
);

/** 点击插件菜单项：推送 menu:click 事件并关闭菜单 */
function onClick(it: PluginMenuContributionItem): void {
  const bridge = getPluginBridge();
  if (bridge) {
    bridge.pushEvent(it.pluginId, 'menu:click', {
      menu: props.target,
      itemId: it.item.id,
      context: props.context ?? {},
    });
  }
  emit('close');
}

/** 点击菜单外部时关闭 */
function onGlobalClick(e: MouseEvent): void {
  const menu = document.querySelector('.tss-plugin-ctx-menu');
  if (menu && menu.contains(e.target as Node)) return;
  emit('close');
}

watch(
    () => props.visible,
    (v) => {
      if (v) document.addEventListener('mousedown', onGlobalClick);
      else document.removeEventListener('mousedown', onGlobalClick);
    }
);

onBeforeUnmount(() => document.removeEventListener('mousedown', onGlobalClick));
</script>

<style scoped>
.tss-plugin-ctx-menu {
  position: fixed;
  z-index: 99999;
  min-width: 160px;
  padding: 6px;
  background: var(--tss-menu-bg, #ffffff);
  border: 1px solid var(--tss-menu-border, #d0d7de);
  border-radius: 6px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
  font-size: 13px;
}
.tss-plugin-ctx-item {
  padding: 7px 12px;
  border-radius: 4px;
  cursor: pointer;
  color: var(--tss-fg, #1f2328);
}
.tss-plugin-ctx-item:hover {
  background: var(--tss-menu-hover, #f3f4f6);
}
</style>
