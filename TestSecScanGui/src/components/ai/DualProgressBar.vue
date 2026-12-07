<!--
  DualProgressBar.vue 双进度条组件（2026-09-03 新增）

  职责：同时展示扫描任务进度与 AI 工作流进度
  设计：两栏布局，左侧扫描、右侧 AI；AI 在时间窗口外时显示提示
-->

<template>
    <div class="dual-progress-bar">
        <!-- 扫描进度（左栏） -->
        <div class="progress-column">
            <div class="column-header">
                <el-icon><Search /></el-icon>
                <span>{{ $t('ai.workflow.scanProgress') }}</span>
            </div>
            <el-progress
                :percentage="progress.scanPercent"
                :status="scanStatusType"
                :stroke-width="20"
                :text-inside="true"
            />
            <div class="status-text">
                {{ $t('ai.workflow.scanStatus.' + progress.scanStatus) }}
                <span v-if="progress.scanMessage">: {{ progress.scanMessage }}</span>
            </div>
        </div>

        <!-- AI 工作流进度（右栏） -->
        <div class="progress-column">
            <div class="column-header">
                <el-icon><MagicStick /></el-icon>
                <span>{{ $t('ai.workflow.aiProgress') }}</span>
                <el-tag
                    v-if="!progress.inTimeWindow"
                    type="warning"
                    size="small"
                    class="ml-2"
                >
                    {{ $t('ai.workflow.outsideTimeWindow') }}
                </el-tag>
            </div>
            <el-progress
                :percentage="progress.aiPercent"
                :status="aiStatusType"
                :stroke-width="20"
                :text-inside="true"
            />
            <div class="status-text">
                <span v-if="progress.aiCurrentStep">
                    [{{ progress.aiCurrentStep }}]
                </span>
                {{ $t('ai.workflow.aiStatus.' + progress.aiStatus) }}
                <span v-if="progress.aiMessage">: {{ progress.aiMessage }}</span>
            </div>

            <!-- 时间窗口提示 -->
            <div v-if="!progress.inTimeWindow" class="time-window-hint">
                <el-icon><Clock /></el-icon>
                {{ $t('ai.workflow.timeWindowHint', {
                    cron: progress.timeWindowCron,
                    start: progress.timeWindowStart,
                    end: progress.timeWindowEnd
                }) }}
            </div>
        </div>
    </div>
</template>

<script setup lang="ts">
import { computed, toRef } from 'vue'
import { Search, MagicStick, Clock } from '@element-plus/icons-vue'
import { useDualProgress } from '@/composables/useDualProgress'

const props = defineProps<{
    taskIde: string
    sessionId: string
}>()

const taskIdeRef = toRef(props, 'taskIde')
const sessionIdRef = toRef(props, 'sessionId')
const { progress, startPolling } = useDualProgress(taskIdeRef, sessionIdRef)

startPolling(2000)

const scanStatusType = computed(() => {
    switch (progress.value.scanStatus) {
        case 'completed': return 'success'
        case 'failed': return 'exception'
        case 'paused': return 'warning'
        default: return undefined
    }
})

const aiStatusType = computed(() => {
    switch (progress.value.aiStatus) {
        case 'completed': return 'success'
        case 'failed': return 'exception'
        case 'paused':
        case 'outside_window': return 'warning'
        default: return undefined
    }
})
</script>

<style scoped>
.dual-progress-bar {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 24px;
    padding: 16px;
    background: var(--el-bg-color-page);
    border-radius: 8px;
}

.progress-column {
    padding: 16px;
    background: var(--el-bg-color);
    border-radius: 6px;
    box-shadow: 0 1px 4px rgba(0,0,0,0.05);
}

.column-header {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
    font-weight: 600;
    font-size: 14px;
}

.status-text {
    margin-top: 8px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
}

.time-window-hint {
    margin-top: 12px;
    padding: 8px 12px;
    background: #fdf6ec;
    color: #b88230;
    border-radius: 4px;
    font-size: 12px;
    display: flex;
    align-items: center;
    gap: 6px;
}

.ml-2 {
    margin-left: 8px;
}

.interactive-chat-slot {
    margin-top: 16px;
    background: var(--el-bg-color);
    border-radius: 6px;
    box-shadow: 0 1px 4px rgba(0,0,0,0.05);
    overflow: hidden;
}

.chat-section-header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 12px 16px;
    border-bottom: 1px solid var(--el-border-color-lighter);
    font-weight: 600;
    font-size: 14px;
}

.chat-hint {
    margin-left: auto;
    font-size: 12px;
    font-weight: 400;
    color: var(--el-text-color-secondary);
}
</style>
