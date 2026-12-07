<!--
  BannedSkillList.vue 禁止技能列表组件（2026-09-03 新增）

  职责：展示当前任务的所有禁止技能（按作用范围分组）
-->

<template>
    <el-card class="banned-skill-list" shadow="hover">
        <template #header>
            <div class="card-header">
                <el-icon><Lock /></el-icon>
                <span>{{ $t('ai.banned.title') }}</span>
                <el-tag size="small" type="danger">
                    {{ totalSkills }}
                </el-tag>
            </div>
        </template>

        <el-collapse v-model="activeNames">
            <el-collapse-item
                v-for="group in groupedBans"
                :key="group.scope"
                :name="group.scope"
            >
                <template #title>
                    <div class="group-title">
                        <el-tag :type="groupTagType(group.scope)" size="small">
                            {{ $t('ai.banned.scope.' + group.scope) || group.scope }}
                        </el-tag>
                        <span class="group-name">{{ group.name }}</span>
                        <el-tag size="small">{{ group.skillNames.length }}</el-tag>
                    </div>
                </template>
                <div class="skill-tags">
                    <el-tag
                        v-for="skill in group.skillNames"
                        :key="skill"
                        type="info"
                        size="small"
                        class="skill-tag"
                    >
                        {{ skill }}
                    </el-tag>
                </div>
                <div v-if="group.description" class="group-desc">
                    {{ group.description }}
                </div>
            </el-collapse-item>
        </el-collapse>
    </el-card>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Lock } from '@element-plus/icons-vue'

const props = defineProps<{
    bannedSkills: Array<{
        name: string
        skillNames: string[]
        description?: string
        scope?: string
    }>
}>()

const { t } = useI18n()
const activeNames = ref<string[]>(['global'])

const groupedBans = computed(() => {
    return props.bannedSkills.map(ban => ({
        ...ban,
        scope: ban.scope || 'global',
    }))
})

const totalSkills = computed(() => {
    const set = new Set<string>()
    for (const ban of props.bannedSkills) {
        for (const s of ban.skillNames) {
            set.add(s)
        }
    }
    return set.size
})

function groupTagType(scope: string): 'danger' | 'warning' | 'info' {
    switch (scope) {
        case 'global': return 'danger'
        case 'task_type': return 'warning'
        case 'task_user': return 'info'
        default: return 'info'
    }
}
</script>

<style scoped>
.banned-skill-list {
    max-width: 720px;
}

.card-header {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
}

.group-title {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
}

.group-name {
    font-weight: 500;
    flex: 1;
}

.skill-tags {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 8px;
}

.skill-tag {
    font-family: monospace;
}

.group-desc {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    margin-top: 4px;
}
</style>