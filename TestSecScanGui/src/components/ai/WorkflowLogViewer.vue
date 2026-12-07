<!--
  WorkflowLogViewer.vue 工作流日志查看器（2026-09-03 新增）

  职责：展示 AI 工作流各步骤的执行状态
  设计：步骤列表（垂直时间轴）+ 自动滚动 + 状态徽标
-->

<template>
    <div class="workflow-log-viewer">
        <div class="header">
            <span class="title">{{ $t('ai.workflow.logTitle') }}</span>
            <el-button size="small" @click="onClearEvents">
                {{ $t('ai.workflow.clearLog') }}
            </el-button>
        </div>

        <el-scrollbar ref="scrollbarRef" height="400px">
            <el-timeline>
                <el-timeline-item
                    v-for="(event, index) in sessionEvents"
                    :key="index"
                    :timestamp="formatTime(event.timestamp)"
                    :type="timelineType(event.status)"
                    :hollow="event.status === 'running'"
                    :icon="timelineIcon(event.status)"
                >
                    <div class="event-content">
                        <div class="event-header">
                            <span class="step-name">
                                [{{ $t('ai.workflow.step') }} {{ event.flowStep }}]
                                {{ event.flowName }}
                            </span>
                            <el-tag :type="statusTagType(event.status)" size="small">
                                {{ $t('ai.workflow.status.' + event.status) }}
                            </el-tag>
                        </div>
                        <div v-if="event.message" class="event-message">
                            {{ event.message }}
                        </div>
                    </div>
                </el-timeline-item>
            </el-timeline>

            <el-empty
                v-if="sessionEvents.length === 0"
                :description="$t('ai.workflow.noEvents')"
            />
        </el-scrollbar>
    </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAiWorkflow } from '@/composables/useAiWorkflow.ts.bak'
import { CircleCheck, CircleClose, Loading, VideoPause } from '@element-plus/icons-vue'

const props = defineProps<{
    sessionId: string
}>()

const { t } = useI18n()
const { events, clearEvents } = useAiWorkflow()

const sessionEvents = computed(() => {
    return events.value
        .filter(e => e.sessionId === props.sessionId)
        .sort((a, b) => a.timestamp - b.timestamp)
})

const scrollbarRef = ref()

watch(sessionEvents, async () => {
    await nextTick()
    if (scrollbarRef.value?.wrapRef) {
        scrollbarRef.value.setScrollTop(scrollbarRef.value.wrapRef.scrollHeight)
    }
})

function statusTagType(status: string): 'success' | 'warning' | 'info' | 'danger' | 'primary' {
    switch (status) {
        case 'completed': return 'success'
        case 'failed': return 'danger'
        case 'paused': return 'warning'
        case 'running': return 'primary'
        default: return 'info'
    }
}

function timelineType(status: string): 'primary' | 'success' | 'warning' | 'danger' {
    switch (status) {
        case 'completed': return 'success'
        case 'failed': return 'danger'
        case 'paused': return 'warning'
        default: return 'primary'
    }
}

function timelineIcon(status: string) {
    switch (status) {
        case 'completed': return CircleCheck
        case 'failed': return CircleClose
        case 'paused': return VideoPause
        default: return Loading
    }
}

function formatTime(ts: number): string {
    return new Date(ts).toLocaleTimeString('zh-CN', { hour12: false })
}

function onClearEvents() {
    clearEvents()
}
</script>

<style scoped>
.workflow-log-viewer {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
    background: var(--el-bg-color);
}

.header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 12px 16px;
    border-bottom: 1px solid var(--el-border-color-lighter);
}

.title {
    font-weight: 600;
    font-size: 14px;
}

.event-content {
    padding: 4px 0;
}

.event-header {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 4px;
}

.step-name {
    font-weight: 500;
    color: var(--el-text-color-primary);
}

.event-message {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    line-height: 1.5;
}
</style>
