<!--
  资产收集插件（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）—— 2026-09-27 二版重设计
  ─────────────────────────────────────────────────────────────────────────────
  多 Tab 架构（采集 / 引擎配置 / 定时采集 / 采集结果）：
    · TabCollect   多关键字 chips（引擎×关键字并发，Queries[] 兼容旧 Query）、
                   「经抓包下游代理访问」勾选（走 设置>基础设置>抓包下游代理地址）；
    · TabConfig    引擎配置：API Key +「启用 API Key」勾选（不勾=中转站模式，鉴权走
                   自定义协议头）+ 自定义协议头（Headers）+ API 地址；删除了旧的
                   「启用/停用」开关（是否参与采集由采集页勾选决定，配置页开关冗余）；
    · TabSchedule  定时采集（控制器侧 goroutine 自主触发，GUI 无需在线）；
    · TabResults   分页 + 虚拟滚动（控制器 GetAssetBatchPage 每页 1000 条，十万级批次流畅浏览）、
                   跨页勾选、发送新建Web任务、CSV 导出。
  长文字提示一律 TipBubble 气泡（插件自带组件，与宿主 TipBubble.vue 同源实现）。
  多语言：宿主经 iframe src 的 ?lang=cn|en 注入，文案在 src/i18n.ts，模板不做硬编码。
-->
<template>
  <div class="acp-root" :class="{ dark: isDark }">
    <!-- 顶部标题栏 -->
    <header class="acp-hero">
      <div class="acp-hero-icon">A</div>
      <div>
        <div class="acp-hero-title">{{ t.title }}</div>
        <div class="acp-hero-sub">{{ t.subtitle }}</div>
      </div>
      <span class="acp-spacer"></span>
      <span class="acp-lang-chip">{{ locale.toUpperCase() }}</span>
    </header>

    <!-- Tab 导航（胶囊按钮风格） -->
    <nav class="acp-tabs">
      <button v-for="tab in TABS" :key="tab.key" class="acp-tab"
              :class="{ active: activeTab === tab.key }" @click="switchTab(tab.key)">
        {{ t[tab.label] }}
      </button>
    </nav>

    <TabCollect v-show="activeTab === 'collect'" ref="collectRef" @collected="onCollected" />
    <TabConfig v-show="activeTab === 'config'" />
    <TabSchedule v-show="activeTab === 'schedule'" />
    <TabResults v-show="activeTab === 'results'" ref="resultsRef" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { sdk } from './tss'
import { i18n, locale } from './i18n'
import TabCollect from './components/TabCollect.vue'
import TabConfig from './components/TabConfig.vue'
import TabSchedule from './components/TabSchedule.vue'
import TabResults from './components/TabResults.vue'

const t = i18n.value

const TABS = [
  { key: 'collect', label: 'tabCollect' },
  { key: 'config', label: 'tabConfig' },
  { key: 'schedule', label: 'tabSchedule' },
  { key: 'results', label: 'tabResults' },
] as const

type TabKey = (typeof TABS)[number]['key']
const activeTab = ref<TabKey>('collect')
const collectRef = ref<InstanceType<typeof TabCollect> | null>(null)
const resultsRef = ref<InstanceType<typeof TabResults> | null>(null)

function switchTab(key: TabKey): void {
  activeTab.value = key
  if (key === 'results') void resultsRef.value?.reloadBatchList()
}

// 采集完成 → 切到结果页签并打开新批次
async function onCollected(batchId: string): Promise<void> {
  activeTab.value = 'results'
  await resultsRef.value?.openBatch(batchId)
}

// ── 主题跟随：消费宿主下发的 theme:changed payload.mode（'light'|'dark'）──
const isDark = ref(false)

onMounted(async () => {
  try {
    // 声明左侧「动态插件」分区入口（open 留空 = 打开本插件自身页签）
    void sdk().mounts?.register?.({ mountPoint: 'dynamic_plugins', title: t.title, open: '' })
  } catch { /* 宿主不支持时忽略 */ }
  try {
    sdk().theme?.onChange?.((payload: any) => {
      isDark.value = (payload?.mode || 'light') === 'dark'
    })
  } catch { /* 宿主不支持时忽略 */ }
})
</script>

<style>
/* 全局样式（单实例插件 app，无污染风险；子组件共享 acp-* 类） */
.acp-root { min-height: 100%; padding: 12px 14px; box-sizing: border-box; display: flex; flex-direction: column; gap: 10px; font-family: 'Segoe UI', 'Microsoft YaHei', sans-serif; }

.acp-hero { display: flex; align-items: center; gap: 10px; }
.acp-hero-icon { width: 34px; height: 34px; border-radius: 8px; background: linear-gradient(135deg, #0284c7, #22d3ee); color: #fff; font-weight: 700; display: flex; align-items: center; justify-content: center; }
.acp-hero-title { font-size: 16px; font-weight: 700; color: #0f172a; }
.acp-hero-sub { font-size: 12px; color: #94a3b8; }
.acp-lang-chip { font-size: 11px; color: #64748b; border: 1px solid #e2e8f0; border-radius: 999px; padding: 2px 8px; }
.acp-spacer { flex: 1 1 auto; }

/* Tab 导航 */
.acp-tabs { display: inline-flex; gap: 4px; padding: 3px; background: #f1f5f9; border-radius: 9px; align-self: flex-start; }
.acp-tab { padding: 4px 14px; font-size: 12.5px; border: none; border-radius: 7px; background: transparent; color: #64748b; cursor: pointer; transition: all .12s; white-space: nowrap; }
.acp-tab:hover { color: #2563eb; }
.acp-tab.active { background: #fff; color: #1d4ed8; font-weight: 600; box-shadow: 0 1px 4px rgba(15, 23, 42, .12); }

.acp-card { border: 1px solid #e3e8ef; border-radius: 10px; background: #fff; overflow: hidden; }
.acp-card-head { display: flex; align-items: center; gap: 10px; padding: 8px 12px; background: #f8fafc; border-bottom: 1px solid #eef2f7; }
.acp-card-title { font-size: 13.5px; font-weight: 700; color: #334155; }
.acp-card-desc { font-size: 12px; color: #94a3b8; }
.acp-card-body { padding: 10px 12px; }

.acp-grid { display: flex; flex-wrap: wrap; gap: 10px 14px; margin-bottom: 10px; }
.acp-field { display: flex; flex-direction: column; gap: 4px; min-width: 130px; }
.acp-field--grow { flex: 1 1 240px; }
.acp-field--full { flex: 1 1 100%; margin-bottom: 10px; }
.acp-field--check { min-width: 160px; }
.acp-field > label { font-size: 12px; font-weight: 600; color: #64748b; }
.acp-label-row { display: inline-flex; align-items: center; gap: 5px; }

.acp-input {
  height: 28px; padding: 3px 8px; font-size: 12.5px; color: #0f172a;
  background: #fff; border: 1px solid #d7dee8; border-radius: 6px; box-sizing: border-box;
}
.acp-input:focus { outline: none; border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37, 99, 235, .14); }
.acp-textarea {
  width: 100%; padding: 6px 8px; font-size: 12px; color: #0f172a; box-sizing: border-box;
  background: #fff; border: 1px solid #d7dee8; border-radius: 6px; resize: vertical;
  font-family: 'JetBrains Mono', Consolas, monospace;
}
.acp-textarea:focus { outline: none; border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37, 99, 235, .14); }
.acp-num { width: 110px; }
.acp-batch { max-width: 320px; height: 26px; }
.acp-goto { width: 70px; height: 24px; }

.acp-switch { display: inline-flex; align-items: center; gap: 6px; cursor: pointer; }
.acp-switch input { accent-color: #2563eb; }
.acp-state { font-size: 11.5px; padding: 1px 8px; border-radius: 999px; background: #f1f5f9; color: #64748b; }
.acp-state.on { background: #eff6ff; color: #1d4ed8; }

.acp-checks { display: inline-flex; gap: 12px; flex-wrap: wrap; }
.acp-check { display: inline-flex; align-items: center; gap: 4px; font-size: 12.5px; color: #475569; cursor: pointer; }
.acp-check input { accent-color: #2563eb; }
.acp-auto { color: #1d4ed8; }
.acp-sch-enable { margin-bottom: 10px; font-weight: 600; }
.acp-options { display: flex; align-items: center; gap: 18px; flex-wrap: wrap; margin: 4px 0 10px; }

/* 多关键字 chips */
.acp-kw-row { display: flex; gap: 8px; }
.acp-kw-input { flex: 1 1 auto; }
.acp-chips { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
.acp-chip { display: inline-flex; align-items: center; gap: 4px; font-size: 11.5px; color: #1e40af; background: #eff6ff; border: 1px solid #bfdbfe; border-radius: 999px; padding: 2px 4px 2px 9px; max-width: 100%; }
.acp-chip > :first-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acp-chip-x { border: none; background: transparent; color: #60a5fa; font-size: 13px; line-height: 1; cursor: pointer; padding: 0 4px; border-radius: 50%; }
.acp-chip-x:hover { color: #dc2626; background: #fee2e2; }

/* 小号按钮：全局统一 */
.acp-btn {
  padding: 3px 10px; font-size: 12px; border-radius: 6px; cursor: pointer;
  border: 1px solid #d7dee8; background: #fff; color: #334155; transition: all .12s;
  white-space: nowrap;
}
.acp-btn:hover:not(:disabled) { border-color: #2563eb; color: #2563eb; }
.acp-btn:disabled { opacity: .5; cursor: not-allowed; }
.acp-btn-primary { background: #2563eb; border-color: #2563eb; color: #fff; }
.acp-btn-primary:hover:not(:disabled) { background: #1d4ed8; border-color: #1d4ed8; color: #fff; }
.acp-btn-ghost { border-color: transparent; }
.acp-collect { padding: 4px 22px; }

.acp-actions { display: flex; align-items: center; gap: 10px; margin-top: 4px; flex-wrap: wrap; }
.acp-saved { font-size: 12px; color: #16a34a; }

.acp-err { padding: 6px 10px; font-size: 12px; color: #b45309; border: 1px solid #fcd34d; border-radius: 6px; background: #fffbeb; margin-bottom: 8px; }
.acp-msg-inline { padding: 6px 10px; font-size: 12px; color: #047857; border: 1px solid #a7f3d0; border-radius: 6px; background: #ecfdf5; margin-top: 8px; }
.acp-msg-inline.err { background: #fef2f2; color: #b91c1c; border-color: #fecaca; }

/* 结果：徽标 / 工具条 / 虚拟滚动表格 */
.acp-badges { display: flex; gap: 6px; margin-bottom: 6px; }
.acp-badge { font-size: 11px; padding: 1px 8px; border-radius: 999px; background: #eff6ff; color: #1d4ed8; }
.acp-badge--alt { background: #f1f5f9; color: #64748b; }
.acp-toolbar { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; flex-wrap: wrap; }
.acp-selected { font-size: 12px; color: #64748b; }
.acp-pageinfo { font-size: 11.5px; color: #94a3b8; }

.acp-table-wrap { max-height: 480px; min-height: 120px; overflow: auto; border: 1px solid #eef2f7; border-radius: 8px; }
.acp-table { width: 100%; border-collapse: collapse; font-size: 12px; table-layout: fixed; }
.acp-table th { position: sticky; top: 0; z-index: 1; padding: 5px 8px; text-align: left; font-weight: 600; color: #475569; background: #f8fafc; border-bottom: 1px solid #e2e8f0; }
.acp-table td { padding: 3px 8px; color: #1e293b; border-bottom: 1px solid #f1f5f9; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.acp-table tbody tr { cursor: pointer; }
.acp-table tbody tr:hover { background: #f8fafc; }
.acp-row-sel { background: #eff6ff; }
.acp-spacer-row { padding: 0; border: none; }
.acp-mono { font-family: Consolas, Menlo, Monaco, monospace; font-size: 11.5px; }
.acp-ellipsis { overflow: hidden; text-overflow: ellipsis; }
.acp-empty { text-align: center; color: #94a3b8; padding: 24px 0; }

/* ── 暗色主题（宿主 theme:changed 跟随） ── */
html[data-tss-mode="dark"] .acp-root { background: #0a0f1a; color: #d9e2ef; }
html[data-tss-mode="dark"] .acp-hero-title { color: #e2e8f0; }
html[data-tss-mode="dark"] .acp-tabs { background: #101828; }
html[data-tss-mode="dark"] .acp-tab { color: #8fa0b8; }
html[data-tss-mode="dark"] .acp-tab:hover { color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-tab.active { background: #1b2436; color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-card { background: #101828; border-color: #1b2436; }
html[data-tss-mode="dark"] .acp-card-head { background: #0c1220; border-bottom-color: #1b2436; }
html[data-tss-mode="dark"] .acp-card-title { color: #cbd5e1; }
html[data-tss-mode="dark"] .acp-input, html[data-tss-mode="dark"] .acp-textarea { background: #0a101d; border-color: #1c2942; color: #d9e2ef; }
html[data-tss-mode="dark"] .acp-input:focus, html[data-tss-mode="dark"] .acp-textarea:focus { border-color: #0ea5e9; box-shadow: 0 0 0 2px rgba(14, 165, 233, .2); }
html[data-tss-mode="dark"] .acp-btn { background: #0f1728; border-color: #1c2942; color: #c9d6e8; }
html[data-tss-mode="dark"] .acp-btn:hover:not(:disabled) { border-color: #0ea5e9; color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-btn-primary { background: #0284c7; border-color: #0284c7; color: #fff; }
html[data-tss-mode="dark"] .acp-btn-primary:hover:not(:disabled) { background: #0ea5e9; }
html[data-tss-mode="dark"] .acp-check { color: #a9b8cf; }
html[data-tss-mode="dark"] .acp-auto, html[data-tss-mode="dark"] .acp-chip { color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-chip { background: #06202c; border-color: #164e63; }
html[data-tss-mode="dark"] .acp-chip-x { color: #67e8f9; }
html[data-tss-mode="dark"] .acp-field > label, html[data-tss-mode="dark"] .acp-label-row { color: #8fa0b8; }
html[data-tss-mode="dark"] .acp-state { background: #16203a; color: #8fa0b8; }
html[data-tss-mode="dark"] .acp-state.on { background: #06202c; color: #22d3ee; }
html[data-tss-mode="dark"] .acp-table-wrap { border-color: #1b2436; }
html[data-tss-mode="dark"] .acp-table th { background: #0c1220; color: #b3c2d9; border-bottom-color: #1b2436; }
html[data-tss-mode="dark"] .acp-table td { color: #c9d6e8; border-bottom-color: #131c30; }
html[data-tss-mode="dark"] .acp-table tbody tr:hover { background: #0f1a2e; }
html[data-tss-mode="dark"] .acp-row-sel { background: #0c2233; }
html[data-tss-mode="dark"] .acp-badge { background: #06202c; color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-badge--alt { background: #16203a; color: #8fa0b8; }
html[data-tss-mode="dark"] .acp-empty { color: #5b6b8c; }
html[data-tss-mode="dark"] .acp-err { background: #260f10; color: #f87171; border-color: #7f1d1d; }
html[data-tss-mode="dark"] .acp-msg-inline { background: #062018; color: #34d399; border-color: #065f46; }
html[data-tss-mode="dark"] .acp-msg-inline.err { background: #260f10; color: #f87171; border-color: #7f1d1d; }
</style>
