<!-- src/components/subcomponent/Setting/ComponentsPanel.vue -->
<!--
  设置页「本地组件」面板（2026-10-03 新增，md/打包与分发需求设计.md B6）

  展示 GUI 守护的三端（控制器 / 扫描节点 / AiAgent）运行状态，并提供手动重启。
  数据来源：
    - 主进程守护（electron/eleMain/components/supervisor.ts）每次状态迁移广播
      `components:status`（preload: componentsOnStatus，返回取消订阅函数）；
    - 进面板时主动拉一次全量快照（componentsGetStatus，含释放摘要）。
  状态枚举与失败原因的**枚举值由主进程定义且稳定**（supervisor.ts），文案一律走
  Components.* 语言键（cn/en 两包同改），不在组件里写死中文。
  样式自足（scoped），与 UpdateSettings.vue 同规格（吸取其 2026-09-25 样式裸奔教训）。
-->
<template>
  <div class="components-panel">
    <div class="settings-card">
      <h6 class="settings-card-header">{{ $t('Components.Panel.Title') }}</h6>
      <div class="settings-card-body">
        <!-- 未捆绑提示（开发态 / 旧包：主进程 no-bundle 降级，无三端可管） -->
        <div v-if="noBundle" class="cp-nobundle">{{ $t('Components.Panel.NoBundle') }}</div>

        <!-- 调试模式提示（2026-10-08）：三端是**用户显式用启动参数要求不跑**的，
             不说清楚的话，"三个组件全都没起来"看着就像坏了 -->
        <div v-if="debugSkip" class="cp-debug">{{ $t('Components.Panel.DebugMode') }}</div>

        <template v-if="!noBundle && !debugSkip">
          <div class="cp-toolbar">
            <span class="cp-release-root" :title="releaseRoot">{{ $t('Components.Panel.ReleaseRoot') }}: {{ releaseRoot }}</span>
            <button class="cp-btn" :disabled="busy" @click="refresh">{{ $t('Components.Panel.Refresh') }}</button>
          </div>

          <div v-for="s in statuses" :key="s.name" class="cp-row">
            <span class="cp-name">{{ $t('Components.Name.' + s.name) }}</span>
            <span class="cp-badge" :class="'cp-state-' + s.state">{{ stateText(s.state) }}</span>
            <span class="cp-meta" v-if="s.pid">{{ $t('Components.Panel.Pid') }}: {{ s.pid }}</span>
            <span class="cp-err" v-if="s.lastError" :title="s.detail">{{ reasonText(s.lastError) }}</span>
            <span class="cp-spacer"></span>
            <button
              class="cp-btn"
              :disabled="busy || s.state === 'external'"
              :title="s.state === 'external' ? $t('Components.Panel.ExternalHint') : ''"
              @click="restart(s.name)"
            >{{ $t('Components.Panel.Restart') }}</button>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

interface ComponentStatus {
  name: string
  state: string
  pid?: number
  attempts: number
  lastError?: string
  detail?: string
}

const statuses = ref<ComponentStatus[]>([])
const releaseRoot = ref('')
const noBundle = ref(false)
/** 调试模式（启动参数 --debug / --no-components）：主进程未拉起三端 */
const debugSkip = ref(false)
const busy = ref(false)
let unsub: (() => void) | null = null

/** 状态枚举 → 文案键（枚举值由主进程 supervisor.ts 定义且稳定） */
function stateText(state: string): string {
  const key = `Components.State.${state}`
  const v = t(key)
  return v === key ? state : v
}

/** 失败原因枚举 → 文案键 */
function reasonText(reason: string): string {
  const key = `Components.Reason.${reason}`
  const v = t(key)
  return v === key ? reason : v
}

async function refresh(): Promise<void> {
  busy.value = true
  try {
    const r = await window.api?.componentsGetStatus()
    if (r) {
      statuses.value = r.components || []
      releaseRoot.value = r.release?.releaseRoot || ''
      // no-bundle（开发态/旧包）时 components 也有三条 idle 快照，以 release.outcome 为准
      noBundle.value = r.release?.outcome === 'no-bundle'
      // 调试模式优先展示（它解释了"为什么三端都没起来"，比 no-bundle 更具体）
      debugSkip.value = r.skipComponents === true
    }
  } finally {
    busy.value = false
  }
}

async function restart(name: string): Promise<void> {
  busy.value = true
  try {
    await window.api?.componentsRestart(name)
    // 状态变化会经广播回来；这里拉一次兜底（restart 后立刻 starting）
    await refresh()
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  unsub = window.api?.componentsOnStatus((list: ComponentStatus[]) => {
    statuses.value = list || []
  }) || null
  await refresh()
})

onBeforeUnmount(() => {
  if (unsub) unsub()
})
</script>

<style scoped>
.components-panel { margin-top: 12px; }
.settings-card {
  border: 1px solid var(--el-border-color, #dcdfe6);
  border-radius: 6px;
  overflow: hidden;
}
.settings-card-header {
  margin: 0;
  padding: 8px 12px;
  font-size: 13px;
  font-weight: 600;
  background: var(--el-fill-color-light, #f5f7fa);
}
.settings-card-body { padding: 10px 12px; }
.cp-nobundle { font-size: 13px; color: var(--el-text-color-secondary, #909399); }
.cp-debug { font-size: 13px; color: #2b5ba8; background: #eef4ff; border: 1px solid #c9d8ff;
  border-radius: 6px; padding: 6px 10px; }
.cp-toolbar {
  display: flex; align-items: center; gap: 8px; margin-bottom: 8px;
}
.cp-release-root {
  font-size: 12px; color: var(--el-text-color-secondary, #909399);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1;
}
.cp-row {
  display: flex; align-items: center; gap: 10px;
  padding: 6px 0; border-top: 1px solid var(--el-border-color-lighter, #ebeef5);
  font-size: 13px;
}
.cp-row:first-of-type { border-top: none; }
.cp-name { font-weight: 600; min-width: 150px; }
.cp-badge {
  padding: 1px 8px; border-radius: 10px; font-size: 12px;
  border: 1px solid transparent;
}
.cp-state-running  { color: #67c23a; background: rgba(103,194,58,.12); border-color: rgba(103,194,58,.4); }
.cp-state-starting,
.cp-state-backoff  { color: #e6a23c; background: rgba(230,162,60,.12); border-color: rgba(230,162,60,.4); }
.cp-state-external { color: #409eff; background: rgba(64,158,255,.12); border-color: rgba(64,158,255,.4); }
.cp-state-failed,
.cp-state-stopped,
.cp-state-idle     { color: #f56c6c; background: rgba(245,108,108,.10); border-color: rgba(245,108,108,.4); }
.cp-meta { color: var(--el-text-color-secondary, #909399); font-size: 12px; }
.cp-err  { color: #f56c6c; font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 320px; }
.cp-spacer { flex: 1; }
.cp-btn {
  font-size: 12px; padding: 3px 10px; border-radius: 4px; cursor: pointer;
  border: 1px solid var(--el-border-color, #dcdfe6);
  background: transparent; color: inherit;
}
.cp-btn:hover:not(:disabled) { border-color: var(--el-color-primary, #409eff); color: var(--el-color-primary, #409eff); }
.cp-btn:disabled { opacity: .5; cursor: not-allowed; }
</style>
