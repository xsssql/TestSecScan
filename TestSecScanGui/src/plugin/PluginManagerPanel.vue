<!--
  插件管理面板
  - 展示所有扫描到的插件（含无效插件及错误原因）；
  - 启用 / 停用开关（localStorage 持久化）；
  - 按 manifest contributes.config Schema 自动生成配置表单（Yakit 式）。
-->
<template>
  <!-- 2026-10-19（用户反馈"数据应该铺满窗口"）：根节点由"限高 420px 的卡片"改为
       **撑满宿主高度**的列表容器（flex:1 + 内部滚动），窗口多大列表就占多大。
       同批把面板内的内联中文（空态 / 无效 / 作者 / 插件 id / 权限）全部改为语言键。 -->
  <div class="tss-plugin-manager">
    <div v-if="!plugins.length" class="pm-empty">
      {{ $t('PluginStore.Manage.Empty') }}
    </div>

    <div
        v-for="p in plugins"
        :key="p.pluginId"
        class="pm-item"
        :class="{ 'pm-invalid': !p.valid }"
    >
      <div class="pm-head">
        <div class="pm-title">
          <span class="pm-name">{{ localizedPluginName(p.manifest, locale, p.pluginId) }}</span>
          <span class="pm-version">{{ p.manifest?.version || '-' }}</span>
          <span v-if="!p.valid" class="pm-badge pm-badge-error">{{ $t('PluginStore.Manage.Invalid') }}</span>
          <span v-else class="pm-badge" :class="enabledState[p.pluginId] ? 'pm-badge-ok' : 'pm-badge-off'">
            {{ enabledState[p.pluginId] ? $t('common.enabledState') : $t('common.disabledStateShort') }}
          </span>
        </div>
        <div class="pm-actions">
          <button v-if="p.valid" class="pm-btn" @click="toggle(p)">
            {{ enabledState[p.pluginId] ? $t('common.deactivate') : $t('common.enabled') }}
          </button>
        </div>
      </div>

      <div v-if="!p.valid && p.error" class="pm-error">{{ p.error }}</div>

      <div v-else-if="p.manifest" class="pm-meta">
        <div v-if="localizedPluginDescription(p.manifest, locale)">{{ localizedPluginDescription(p.manifest, locale) }}</div>
        <div class="pm-meta-line">
          <span v-if="p.manifest.author">{{ $t('PluginStore.Field.Author') }}: {{ p.manifest.author }}</span>
          <span>{{ $t('PluginStore.Manage.PluginId') }}: {{ p.pluginId }}</span>
          <span>{{ $t('PluginStore.Manage.Permissions') }}: {{ (p.manifest.permissions || []).join(', ') }}</span>
        </div>
      </div>

      <!-- 插件配置 Schema 自动表单 -->
      <div v-if="p.valid && configFields(p).length" class="pm-config">
        <div class="pm-config-title">{{ $t('common.pluginConfig') }}</div>
        <div v-for="f in configFields(p)" :key="f.key" class="pm-config-row">
          <label class="pm-config-label">{{ f.label }}</label>
          <input
              v-if="f.type === 'string'"
              type="text"
              :value="configs[p.pluginId]?.[f.key] ?? f.default ?? ''"
              @change="saveField(p, f, $event)"
          />
          <input
              v-else-if="f.type === 'number'"
              type="number"
              :value="configs[p.pluginId]?.[f.key] ?? f.default ?? ''"
              @change="saveField(p, f, $event)"
          />
          <input
              v-else-if="f.type === 'boolean'"
              type="checkbox"
              :checked="!!(configs[p.pluginId]?.[f.key] ?? f.default)"
              @change="saveField(p, f, $event)"
          />
          <select
              v-else-if="f.type === 'select'"
              :value="configs[p.pluginId]?.[f.key] ?? f.default ?? ''"
              @change="saveField(p, f, $event)"
          >
            <option v-for="opt in f.options || []" :key="opt" :value="opt">{{ opt }}</option>
          </select>
          <textarea
              v-else-if="f.type === 'textarea'"
              :value="configs[p.pluginId]?.[f.key] ?? f.default ?? ''"
              rows="3"
              @change="saveField(p, f, $event)"
          ></textarea>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { onMounted, reactive, ref } from 'vue';
import type { LoadedPlugin } from './pluginHost';
import {
  getLoadedPlugins,
  getPluginBridge,
  isPluginEnabled,
  setPluginEnabled,
} from './pluginHost';
import { localizedPluginName, localizedPluginDescription } from './pluginMeta';


const { t, locale } = useI18n()
const emit = defineEmits<{ (e: 'changed'): void }>();

/** 插件清单（进入面板时从宿主快照一份） */
const plugins = ref<LoadedPlugin[]>([]);
/** 各插件的启用状态 */
const enabledState = reactive<Record<string, boolean>>({});
/** 各插件的配置值（从主进程 pluginConfigGet 加载） */
const configs = reactive<Record<string, Record<string, any>>>({});

onMounted(async () => {
  plugins.value = [...getLoadedPlugins()];
  for (const p of plugins.value) {
    enabledState[p.pluginId] = isPluginEnabled(p.pluginId);
    if (p.valid) {
      try {
        configs[p.pluginId] = (await window.api?.pluginConfigGet(p.pluginId)) ?? {};
      } catch {
        configs[p.pluginId] = {};
      }
    }
  }
});

/** 读取插件配置 Schema 字段 */
function configFields(p: LoadedPlugin): any[] {
  return p.manifest?.contributes?.config?.fields ?? [];
}

/** 启用 / 停用切换，并通知父组件刷新插件 tab */
function toggle(p: LoadedPlugin): void {
  const next = !enabledState[p.pluginId];
  setPluginEnabled(p.pluginId, next);
  enabledState[p.pluginId] = next;
  emit('changed');
}

/** 保存单个配置字段：写主进程持久化 + 推送 config:changed 事件给插件 */
async function saveField(p: LoadedPlugin, f: any, ev: Event): Promise<void> {
  const target = ev.target as HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;
  let value: any = target.value;
  if (f.type === 'number') value = Number(value);
  if (f.type === 'boolean') value = (target as HTMLInputElement).checked;
  if (!configs[p.pluginId]) configs[p.pluginId] = {};
  configs[p.pluginId][f.key] = value;
  try {
    await window.api?.pluginConfigSet(p.pluginId, configs[p.pluginId]);
    getPluginBridge()?.pushEvent(p.pluginId, 'config:changed', { key: f.key, value });
  } catch (err) {
    console.warn('[PluginManagerPanel] 保存插件配置失败:', err);
  }
}
</script>

<style scoped>
/* 铺满宿主（PluginStorePanel 的 .ps-manage-host，flex 列容器）：
   2026-10-19 起**去掉 420px 限高** —— 此前面板只在窗口顶部占一小条，用户报"数据没铺满窗口"。
   现在 flex:1 撑满可用高度，超出部分由本容器自身滚动（宿主不再滚动）。 */
.tss-plugin-manager {
  flex: 1 1 auto;
  min-height: 0;
  margin: 0;
  border: 1px solid #dee2e6;
  border-radius: 10px;
  background: #fff;
  overflow: auto;
}
/* 空态：居中占位，说明"为什么这里是空的"（文案走语言键） */
.pm-empty {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px 16px;
  color: #6c757d;
  font-size: 13px;
  text-align: center;
}
.pm-item { padding: 12px 16px; border-bottom: 1px solid #e9ecef; }
.pm-item:last-child { border-bottom: none; }
.pm-item.pm-invalid { background: #fff5f5; }
.pm-head { display: flex; justify-content: space-between; align-items: center; }
.pm-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.pm-name { font-weight: 600; font-size: 14px; }
.pm-version { color: #6c757d; font-size: 12px; }
.pm-badge { padding: 2px 8px; border-radius: 10px; font-size: 12px; }
.pm-badge-ok { background: #e6f4ea; color: #137333; }
.pm-badge-off { background: #f1f3f4; color: #5f6368; }
.pm-badge-error { background: #fce8e6; color: #c5221f; }
.pm-actions .pm-btn {
  padding: 4px 12px; border: 1px solid #d0d7de; border-radius: 4px;
  background: #fff; cursor: pointer; font-size: 12px;
}
.pm-actions .pm-btn:hover { background: #f6f8fa; }
.pm-error { margin-top: 6px; color: #c5221f; font-size: 12px; }
.pm-meta { margin-top: 6px; color: #57606a; font-size: 12px; line-height: 1.6; }
.pm-meta-line { display: flex; gap: 14px; flex-wrap: wrap; }
.pm-config { margin-top: 8px; padding-top: 8px; border-top: 1px dashed #d0d7de; }
.pm-config-title { font-size: 12px; font-weight: 600; margin-bottom: 6px; }
.pm-config-row { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
.pm-config-label { width: 120px; font-size: 12px; color: #57606a; flex-shrink: 0; }
.pm-config-row input[type='text'],
.pm-config-row input[type='number'],
.pm-config-row select,
.pm-config-row textarea {
  flex: 1; padding: 4px 8px; border: 1px solid #d0d7de; border-radius: 4px; font-size: 12px;
}
.pm-config-row input[type='checkbox'] { width: auto; }
</style>
