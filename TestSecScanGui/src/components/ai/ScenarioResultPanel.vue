<!--
  ScenarioResultPanel.vue 场景识别结果展示（2026-09-03 新增）

  职责：展示 AI 工作流识别的场景、置信度、发现的 API 端点、关键发现
-->

<template>
    <div class="scenario-result-panel" v-loading="loading">
        <!-- 场景识别卡片 -->
        <el-card class="scenario-card" shadow="hover">
            <template #header>
                <div class="card-header">
                    <el-icon><Aim /></el-icon>
                    <span>{{ $t('ai.scenario.title') }}</span>
                </div>
            </template>
            <div v-if="result" class="scenario-content">
                <div class="scenario-type">
                    <el-tag size="large" :type="scenarioTagType(result.detectedScenario)">
                        {{ $t('ai.scenario.type.' + result.detectedScenario) || result.detectedScenario }}
                    </el-tag>
                    <span class="confidence">
                        {{ $t('ai.scenario.confidence') }}:
                        <el-progress
                            :percentage="Math.round((result.scenarioConfidence || 0) * 100)"
                            :stroke-width="8"
                            :color="confidenceColor"
                            style="width: 200px; display: inline-block; vertical-align: middle; margin-left: 8px"
                        />
                    </span>
                </div>

                <!-- 关键发现 -->
                <div v-if="result.keyFindings && result.keyFindings.length > 0" class="findings">
                    <el-divider />
                    <h4>{{ $t('ai.scenario.keyFindings') }}</h4>
                    <el-card
                        v-for="(finding, idx) in result.keyFindings"
                        :key="idx"
                        class="finding-item"
                        :class="finding.severity"
                        shadow="never"
                    >
                        <div class="finding-header">
                            <el-tag :type="severityTagType(finding.severity)" size="small">
                                {{ $t('ai.scenario.severity.' + finding.severity) || finding.severity }}
                            </el-tag>
                            <span class="finding-category">{{ finding.category }}</span>
                        </div>
                        <div class="finding-description">{{ finding.description }}</div>
                        <pre v-if="finding.evidence" class="finding-evidence">{{ finding.evidence }}</pre>
                    </el-card>
                </div>
            </div>
            <el-empty v-else :description="$t('ai.workflow.noEvents')" />
        </el-card>

        <!-- 发现的 API 端点 -->
        <el-card class="endpoints-card" shadow="hover">
            <template #header>
                <div class="card-header">
                    <el-icon><Connection /></el-icon>
                    <span>{{ $t('ai.scenario.endpoints') }}</span>
                    <el-tag size="small">{{ result?.discoveredEndpoints?.length || 0 }}</el-tag>
                </div>
            </template>
            <el-table
                v-if="result?.discoveredEndpoints?.length"
                :data="result.discoveredEndpoints"
                stripe
                size="small"
            >
                <el-table-column prop="method" label="Method" width="100">
                    <template #default="{ row }">
                        <el-tag :type="methodTagType(row.method)" size="small">
                            {{ row.method }}
                        </el-tag>
                    </template>
                </el-table-column>
                <el-table-column prop="url" :label="$t('ai.scenario.endpointUrl')" />
                <el-table-column :label="$t('ai.scenario.authRequired')" width="120">
                    <template #default="{ row }">
                        <el-icon v-if="row.authRequired" color="#f56c6c"><Lock /></el-icon>
                        <el-icon v-else color="#67c23a"><Unlock /></el-icon>
                    </template>
                </el-table-column>
            </el-table>
            <el-empty v-else :description="$t('ai.workflow.noEvents')" />
        </el-card>

        <!-- 推荐建议 -->
        <el-card v-if="result?.recommendations?.length" class="recommendations-card" shadow="hover">
            <template #header>
                <div class="card-header">
                    <el-icon><Notification /></el-icon>
                    <span>{{ $t('ai.scenario.recommendations') }}</span>
                </div>
            </template>
            <ul class="rec-list">
                <li v-for="(rec, idx) in result.recommendations" :key="idx">{{ rec }}</li>
            </ul>
        </el-card>
    </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Aim, Connection, Lock, Unlock, Notification } from '@element-plus/icons-vue'
import { httpGet } from '@/api/http'

const props = defineProps<{
    sessionId: string
}>()

const { t } = useI18n()
const result = ref<any>(null)
const loading = ref(false)

async function loadResult() {
    if (!props.sessionId) return
    loading.value = true
    try {
        result.value = await httpGet('/api/ai/getWorkflowResult', { sessionId: props.sessionId })
    } catch {
        result.value = null
    } finally {
        loading.value = false
    }
}

function scenarioTagType(scenario: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
    switch (scenario) {
        case 'login_brute': return 'warning'
        case 'captcha_handling': return 'warning'
        case 'multi_url_analysis': return 'primary'
        case 'auto_crawl': return 'success'
        case 'api_discovery': return 'info'
        default: return 'info'
    }
}

function confidenceColor(pct: number): string {
    if (pct >= 80) return '#67c23a'
    if (pct >= 50) return '#e6a23c'
    return '#f56c6c'
}

function severityTagType(sev: string): 'success' | 'warning' | 'danger' | 'info' {
    switch (sev) {
        case 'high': return 'danger'
        case 'medium': return 'warning'
        case 'low': return 'success'
        default: return 'info'
    }
}

function methodTagType(method: string): 'primary' | 'success' | 'warning' | 'danger' | 'info' {
    switch (method?.toUpperCase()) {
        case 'GET': return 'success'
        case 'POST': return 'primary'
        case 'PUT': return 'warning'
        case 'DELETE': return 'danger'
        default: return 'info'
    }
}

watch(() => props.sessionId, loadResult, { immediate: true })
</script>

<style scoped>
.scenario-result-panel {
    display: flex;
    flex-direction: column;
    gap: 16px;
}

.card-header {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
}

.scenario-type {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 12px;
}

.confidence {
    flex: 1;
    font-size: 13px;
    color: var(--el-text-color-regular);
    display: flex;
    align-items: center;
}

.findings h4 {
    margin: 0 0 12px 0;
    font-size: 14px;
}

.finding-item {
    margin-bottom: 8px;
}

.finding-item.high {
    border-left: 3px solid #f56c6c;
}

.finding-item.medium {
    border-left: 3px solid #e6a23c;
}

.finding-item.low {
    border-left: 3px solid #67c23a;
}

.finding-header {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 4px;
}

.finding-category {
    font-weight: 500;
}

.finding-description {
    font-size: 13px;
    margin: 4px 0;
}

.finding-evidence {
    font-size: 12px;
    background: var(--el-fill-color-light);
    padding: 6px 8px;
    border-radius: 3px;
    overflow-x: auto;
    white-space: pre-wrap;
    word-break: break-all;
}

.rec-list {
    margin: 0;
    padding-left: 20px;
    line-height: 1.8;
}
</style>