<template>
  <div class="hook-container">
    <!-- 子导航 -->
    <nav class="hook-sub-navigation-top">
      <button
          v-if="props.hookTaskData?.TaskIde"
          class="hook-sub-nav-tab"
          :class="{ 'hook-active': activeSubTab === 'traffic' }"
          @click="activeSubTab = 'traffic'"
      >
        <svg class="hook-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        {{ $t('HookMgr.TrafficTitle') }}
      </button>
      <button
          class="hook-sub-nav-tab"
          :class="{ 'hook-active': activeSubTab === 'config' }"
          @click="activeSubTab = 'config'"
      >
        <svg class="hook-tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
        {{ $t('HookMgr.Title') }}
      </button>
    </nav>

    <div v-if="hookTaskData" class="edit-mode-banner">
      <div class="banner-content">
        <svg class="banner-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        <span class="banner-text">{{ $t('HookMgr.Label.ViewingTask') }}<strong>{{ hookTaskData.taskName }}</strong> ({{ hookTaskData.TaskIde }})</span>
      </div>
      <button class="banner-close-btn" @click="closeHookList" :title="$t('common.close')">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
      </button>
    </div>

    <!-- 子组件渲染 -->
    <HookTrafficList
        v-if="activeSubTab === 'traffic' && hookTaskData?.TaskIde"
        :TaskIde="hookTaskData.TaskIde"
    />
    <HookConfig v-else-if="activeSubTab === 'config'" />

  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref } from 'vue'
import HookTrafficList from '@/components/subcomponent/Hook/HookTrafficList.vue'
import HookConfig from  '@/components/subcomponent/Hook/HookConfig.vue'

// 1. 定义清晰的接口，解决 unknown 报错问题

const { t } = useI18n()
interface HookTask {
  taskName: string
  TaskIde: string
  [key: string]: any // 如果还有其他未知属性，可以保留这行
}

// ---- Props & Emits ----
const props = defineProps<{
  hookTaskData?: HookTask | null
}>()

const emit = defineEmits<{
  (e: 'closeHookList', taskIde: string): void
}>()

function closeHookList() {
  // 使用可选链确保安全，如果 TaskIde 缺失则传空字符串（或加保护逻辑）
  const taskId = props.hookTaskData?.TaskIde || ''

  setTimeout(() => {
    emit('closeHookList', taskId)
  }, 0)
}

// 根据是否有 TaskIde 动态设置默认激活的标签页
const activeSubTab = ref<'traffic' | 'config'>(
    props.hookTaskData?.TaskIde ? 'traffic' : 'config'
)

</script>

<style scoped>
.hook-container {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #f5f6f8;
  padding: 8px;
  gap: 8px;
  box-sizing: border-box;
}
.hook-sub-navigation-top {
  display: flex;
  gap: 4px;
  background: white;
  padding: 4px 8px;
  border: 1px solid #dee2e6;
  border-radius: 6px;
  flex-shrink: 0;
}
.hook-sub-nav-tab {
  padding: 6px 12px;
  font-size: 12px;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  background: white;
  cursor: pointer;
  display: flex;
  align-items: center;
  gap: 4px;
  color: #495057;
  transition: all 0.2s;
}
.hook-sub-nav-tab:hover {
  background: #e9ecef;
}
.hook-sub-nav-tab.hook-active {
  background: #007bff;
  color: white;
  border-color: #007bff;
}
.hook-tab-icon {
  flex-shrink: 0;
}
/* 美化后的 Edit Mode Banner */
.edit-mode-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: #eff6ff; /* 柔和的明亮蓝 */
  border: 1px solid #bfdbfe;
  padding: 8px 14px;
  border-radius: 8px;
  color: #1e40af;
  font-size: 13px;
  animation: fadeIn 0.2s ease-out;
}
.banner-content {
  display: flex;
  align-items: center;
  gap: 8px;
}

.banner-icon {
  color: #3b82f6;
  flex-shrink: 0;
}

.banner-text strong {
  font-weight: 600;
  color: #1d4ed8;
}
/* Banner 右侧关闭按钮 */
.banner-close-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  background: transparent;
  border: none;
  color: #718096;
  cursor: pointer;
  padding: 4px;
  border-radius: 4px;
  transition: all 0.15s;
}

.banner-close-btn:hover {
  background: #dbeafe;
  color: #1e40af;
}
</style>