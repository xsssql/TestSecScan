// ============================================================================
// useDualProgress.ts 双进度条 composable（2026-09-03 新增）
// ============================================================================
// 职责：管理扫描进度与 AI 工作流进度的同步拉取与合并
// 设计：每 2 秒轮询一次，最多缓存最近 100 条进度事件
// ============================================================================

import { ref, onUnmounted, Ref } from 'vue'
import { httpGet } from '@/api/http'

export interface ProgressState {
    // 扫描进度
    scanPercent: number
    scanStatus: 'pending' | 'running' | 'paused' | 'completed' | 'failed'
    scanMessage: string
    // AI 进度
    aiPercent: number
    aiStatus: 'pending' | 'running' | 'paused' | 'completed' | 'failed' | 'outside_window'
    aiCurrentStep: string
    aiMessage: string
    // 时间窗口
    timeWindowCron: string
    timeWindowStart: string
    timeWindowEnd: string
    inTimeWindow: boolean
}

// 获取扫描任务进度（调用 Controller HTTP 接口）
async function fetchScanProgress(taskIde: string): Promise<Partial<ProgressState>> {
    try {
        const data: any = await httpGet('/api/task/progress', { taskIde })
        return {
            scanPercent: data?.percent || 0,
            scanStatus: (data?.status as any) || 'pending',
            scanMessage: data?.message || '',
        }
    } catch {
        return {}
    }
}

// 获取 AI 工作流进度（调用 Controller HTTP 接口）
async function fetchAiProgress(sessionId: string): Promise<Partial<ProgressState>> {
    try {
        const data: any = await httpGet('/api/ai/getAiTaskProgress', { sessionId })
        return {
            aiPercent: data?.percent || 0,
            aiStatus: (data?.status as any) || 'pending',
            aiCurrentStep: data?.currentStep || '',
            aiMessage: data?.message || '',
            timeWindowCron: data?.timeWindowCron || '0 20 * * 6',
            timeWindowStart: data?.timeWindowStart || '20:00',
            timeWindowEnd: data?.timeWindowEnd || '07:00',
            inTimeWindow: data?.inTimeWindow ?? false,
        }
    } catch {
        return {}
    }
}

export function useDualProgress(taskIde: Ref<string>, sessionId: Ref<string>) {
    const progress = ref<ProgressState>({
        scanPercent: 0,
        scanStatus: 'pending',
        scanMessage: '',
        aiPercent: 0,
        aiStatus: 'pending',
        aiCurrentStep: '',
        aiMessage: '',
        timeWindowCron: '0 20 * * 6',
        timeWindowStart: '20:00',
        timeWindowEnd: '07:00',
        inTimeWindow: false,
    })

    let timer: number | null = null

    const fetchProgress = async () => {
        if (!taskIde.value && !sessionId.value) return

        const [scanData, aiData] = await Promise.all([
            taskIde.value ? fetchScanProgress(taskIde.value).catch(() => ({})) : Promise.resolve({}),
            sessionId.value ? fetchAiProgress(sessionId.value).catch(() => ({})) : Promise.resolve({}),
        ])

        if (scanData.scanPercent !== undefined) {
            progress.value.scanPercent = scanData.scanPercent
            progress.value.scanStatus = scanData.scanStatus || 'pending'
            progress.value.scanMessage = scanData.scanMessage || ''
        }
        if (aiData.aiPercent !== undefined) {
            progress.value.aiPercent = aiData.aiPercent
            progress.value.aiStatus = aiData.aiStatus || 'pending'
            progress.value.aiCurrentStep = aiData.aiCurrentStep || ''
            progress.value.aiMessage = aiData.aiMessage || ''
            progress.value.timeWindowCron = aiData.timeWindowCron || progress.value.timeWindowCron
            progress.value.timeWindowStart = aiData.timeWindowStart || progress.value.timeWindowStart
            progress.value.timeWindowEnd = aiData.timeWindowEnd || progress.value.timeWindowEnd
            progress.value.inTimeWindow = aiData.inTimeWindow ?? false
        }
    }

    const startPolling = (intervalMs = 2000) => {
        if (timer !== null) return
        fetchProgress()
        timer = window.setInterval(fetchProgress, intervalMs)
    }

    const stopPolling = () => {
        if (timer !== null) {
            clearInterval(timer)
            timer = null
        }
    }

    onUnmounted(() => {
        stopPolling()
    })

    return { progress, startPolling, stopPolling, fetchProgress }
}
