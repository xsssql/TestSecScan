<script setup>
// 设置页：左侧子导航（通用 / MCP 服务 / 关于）+ 右侧内容区。
// 以后加设置项 = 加一个导航项和一个面板组件，不动别处。
import { ref, watch } from 'vue'
import { store } from '../store'
import Icon from '../components/Icon.vue'
import GeneralPane from './settings/GeneralPane.vue'
import McpPane from './settings/McpPane.vue'
import AboutPane from './settings/AboutPane.vue'

const t = store.t
const tab = ref('mcp') // 进设置页默认落在 MCP（最常来改的）
const TABS = [
  { id: 'general', icon: 'settings', label: 'settings_general' },
  { id: 'mcp', icon: 'plug', label: 'settings_mcp' },
  { id: 'about', icon: 'info', label: 'settings_about' },
]
// 每次进入设置页都重新读一遍设置（可能在别处被改过，比如 mcp-config）
watch(() => store.page.value, (p) => { if (p === 'settings') store.loadSettings() }, { immediate: true })
</script>

<template>
  <div class="settings">
    <nav class="subnav">
      <button v-for="tb in TABS" :key="tb.id" class="subitem" :class="{ active: tab === tb.id }"
              @click="tab = tb.id">
        <Icon :name="tb.icon" :size="15" /> {{ t(tb.label) }}
        <span v-if="tb.id === 'mcp' && store.settingsDirty.value" class="dotmark" :title="t('settings_dirty')"></span>
      </button>
    </nav>
    <div class="content">
      <GeneralPane v-if="tab === 'general'" />
      <McpPane v-else-if="tab === 'mcp'" />
      <AboutPane v-else />
    </div>
  </div>
</template>

<style scoped>
.settings { flex: 1 1 auto; min-height: 0; display: flex; }
.subnav { flex: 0 0 200px; display: flex; flex-direction: column; gap: 2px;
          padding: 14px 10px; border-right: 1px solid var(--tss-border);
          background: var(--tss-panel); }
.subitem { justify-content: flex-start; gap: 9px; padding: 8px 12px; background: transparent;
           border-color: transparent; color: var(--tss-fg-dim); border-radius: var(--radius-sm);
           position: relative; }
.subitem:hover:not(:disabled) { background: var(--tss-hover); color: var(--tss-fg); border-color: transparent; box-shadow: none; }
.subitem.active { background: rgba(var(--tss-primary-rgb), .10); color: var(--tss-primary); font-weight: 600; }
.dotmark { width: 7px; height: 7px; border-radius: 50%; background: var(--tss-warning); margin-left: auto; }
.content { flex: 1 1 auto; min-width: 0; overflow-y: auto; padding: 20px 24px 28px; max-width: 980px; }
</style>
