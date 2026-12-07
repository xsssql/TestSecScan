<!--文件名:TaskDetailPanel.vue-->
<!--
  任务详情面板（扫描结果 → 任务详情页签）

  2026-09-24 重做：此前「基本信息」是一份写死的演示数据（任务名"Web安全扫描-20240101"、
  时间 2024-01-01 10:30:00、扫描时长"2小时15分钟"、扫描HOST https://example.com…），
  「扫描域名」是 ['example.com','another.com','test.com'] 三个假域名，
  下方「漏洞模板列表」是 5243 条 `漏洞模板-N` 的假表格 —— 全部与本任务无关。

  现在：
    · 基本信息 / 扫描参数：来自 `GetTaskDetails` 拉回的该任务完整配置（与「编辑任务」同源）；
    · 扫描域名：来自扫描结果回包的真实域名分组（带 IP/资产数），无结果时回退任务配置的 ScanDomain；
    · 原「漏洞模板列表」位置改为「任务发起记录」：该任务的历史扫描批次（一行 = 一次发起，
      同批次的多端日志已由控制器按 ScanBatch 归并），可搜可翻页。
-->
<template>
  <div class="task-detail-container">
    <!-- 基本信息 -->
    <div class="info-card">
      <div class="card-header">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>
        <span>{{ $t('CaResult.Detail.BasicInfo') }}</span>
      </div>
      <div class="card-body">
        <div class="info-grid">
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.TaskName') }}</span><span class="value">{{ taskInfo.name }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.TaskRemark') }}</span><span class="value">{{ taskInfo.remark || '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.TaskType') }}</span><span class="value">{{ taskInfo.taskType === 'scheduled' ? $t('TaskList.Page.TaskType.Scheduled') : $t('TaskList.Page.TaskType.Normal') }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.TaskStatus') }}</span><span class="value">{{ taskInfo.statusText }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.ScanProgress') }}</span><span class="value">{{ taskInfo.scanProgress || '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('common.createTime') }}</span><span class="value">{{ taskInfo.createTime }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.ScanStartTime') }}</span><span class="value">{{ taskInfo.startTime }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.ScanStartEndTime') }}</span><span class="value">{{ taskInfo.endTime }}</span></div>
          <div class="info-item"><span class="label">{{ $t('ScanTask.Field.Duration') }}</span><span class="value">{{ taskInfo.duration }}</span></div>
          <div class="info-item"><span class="label">{{ $t('common.scheduledTask') }}</span><span class="value">{{ taskInfo.isScheduled ? $t('common.yes') : $t('common.no') }}</span></div>
          <div class="info-item">
            <span class="label">{{ $t('ScanTask.Field.Priority') }}</span>
            <!-- CSS 类按**协议值**（urgent/high/medium/low）走，文案另取：切语言只换文字不换颜色 -->
            <span v-if="taskInfo.priorityText" class="priority-badge" :class="'priority-' + taskInfo.priority">{{ taskInfo.priorityText }}</span>
            <span v-else class="value">—</span>
          </div>
          <div class="info-item"><span class="label">{{ $t('ScanTask.Field.PageEncoding') }}</span><span class="value">{{ taskInfo.encoding }}</span></div>
          <div class="info-item"><span class="label">{{ $t('ScanTask.Field.CookieRefresh') }}</span><span class="value">{{ taskInfo.refreshCookie ? $t('ScanTask.Label.On') : $t('common.close') }}</span></div>
          <div class="info-item info-item-full"><span class="label">{{ $t('ScanTask.Field.ScanHost') }}</span><span class="value text-truncate" :title="taskInfo.scanHost">{{ taskInfo.scanHost }}</span></div>
        </div>
      </div>
    </div>

    <!-- 扫描参数（与「新建Web任务 → 扫描配置」同源的真实值） -->
    <div class="info-card">
      <div class="card-header">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
        <span>{{ $t('common.scanConfig') }}</span>
      </div>
      <div class="card-body">
        <div class="info-grid">
          <div class="info-item"><span class="label">{{ $t('common.maxConcurrencyCount') }}</span><span class="value">{{ taskInfo.concurrency ?? '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('common.retryCount') }}</span><span class="value">{{ taskInfo.retryCount ?? '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('common.timeoutSeconds') }}</span><span class="value">{{ taskInfo.timeout ?? '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.SelectedVulNum') }}</span><span class="value">{{ taskInfo.selectedVulNum ?? '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('TaskList.Page.Col.HttpReqPackNum') }}</span><span class="value">{{ taskInfo.httpReqPackNum ?? '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('common.aiPentest') }}</span><span class="value">{{ taskInfo.aiEnabled ? $t('common.enabledState') : $t('common.disabledState') }}</span></div>
        </div>
      </div>
    </div>

    <!-- 引擎信息 -->
    <div class="info-card">
      <div class="card-header">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><circle cx="8" cy="6" r="1"/><circle cx="8" cy="18" r="1"/></svg>
        <span>{{ $t('ScanTask.Section.Engine') }}</span>
      </div>
      <div class="card-body">
        <div class="info-grid">
          <div class="info-item"><span class="label">{{ $t('ScanTask.Field.EngineName') }}</span><span class="value">{{ taskInfo.engineName || '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('ScanTask.Field.EngineUuid') }}</span><span class="value text-truncate" :title="taskInfo.engineUUID">{{ taskInfo.engineUUID || '—' }}</span></div>
          <div class="info-item"><span class="label">{{ $t('ScanTask.Field.EngineIp') }}</span><span class="value">{{ taskInfo.engineIP || '—' }}</span></div>
          <div class="info-item info-item-full">
            <span class="label">{{ $t('Overview.Card.VulnTotal') }}</span>
            <!-- 等级徽章必须与**任务列表徽章**逐项对应（含"严重"与三个状态桶）：
                 此前只显示 高/中/低 且按"已加载当前页"自算，用户看到的就是
                 "任务列表 高 538 / 扫描结果 高危 54 完全对不上"（2026-09-22）。
                 现在数字来自控制器按全量行算好的 VulnRankStats（见 ScanResult.vue 注释）。 -->
            <div class="vuln-stats">
              <span class="total-num">{{ totalVulnCount }}</span>
              <span class="stat-tag critical">{{ $t('common.levelCritical') }} {{ vulnStats.critical }}</span>
              <span class="stat-tag high">{{ $t('common.levelHighFull') }} {{ vulnStats.high }}</span>
              <span class="stat-tag medium">{{ $t('common.levelMediumFull') }} {{ vulnStats.medium }}</span>
              <span class="stat-tag low">{{ $t('common.levelLowFull') }} {{ vulnStats.low }}</span>
              <!-- 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目，不计入总数 -->
              <span v-if="Number(vulnStats.info) > 0" class="stat-tag info">{{ $t('common.levelInfo') }} {{ vulnStats.info }}</span>
              <span class="stat-tag excluded">{{ $t('common.statusFalsePositive') }} {{ vulnStats.false }}</span>
              <span class="stat-tag excluded">{{ $t('common.statusIgnored') }} {{ vulnStats.ignore }}</span>
              <span class="stat-tag fixed">{{ $t('common.statusFixed') }} {{ vulnStats.fixed }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 扫描域名（真实域名：来自扫描结果的域名分组，无结果时回退任务配置的 ScanDomain） -->
    <div class="info-card">
      <div class="card-header">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
        <span>{{ $t('TaskList.Page.Col.ScanDomain') }}</span>
        <span class="count-badge">{{ domains.length }}</span>
      </div>
      <div class="card-body">
        <div v-if="domains.length" class="domain-tags">
          <span v-for="d in domains" :key="d.name" class="domain-tag" @click="$emit('show-domain', d)" :title="d.ip ? d.name + ' · ' + d.ip : d.name">
            {{ d.name }}<span v-if="d.ip" class="domain-ip">{{ d.ip }}</span>
          </span>
        </div>
        <div v-else class="empty-hint">{{ $t('common.noData') }}</div>
      </div>
    </div>

    <!-- 任务发起记录（原「漏洞模板列表」，2026-09-24 替换）：
         一行 = 该任务的一次扫描发起；同一次发起的多端日志已由控制器按 ScanBatch 归并。 -->
    <div class="info-card">
      <div class="card-header">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 8v4l3 3"/><circle cx="12" cy="12" r="10"/></svg>
        <span>{{ $t('ScanTask.Section.TaskRuns') }}</span>
        <div class="header-right">
          <input
              type="text"
              class="mini-search"
              :placeholder="$t('ScanTask.Ph.SearchRun')"
              :value="batchSearch"
              @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
          />
          <span class="count-badge">{{ filteredBatches.length }} / {{ batches.length }}</span>
        </div>
      </div>
      <div class="card-body no-padding">
        <div class="table-wrap">
          <table class="data-table">
            <thead>
            <tr>
              <th style="width:44px;">{{ $t('common.index') }}</th>
              <th>{{ $t('ScanLog.Field.Range') }}</th>
              <th style="width:80px;">{{ $t('ScanLog.Field.Result') }}</th>
              <th style="width:110px;">{{ $t('ScanLog.Field.Vuln') }}</th>
              <th style="width:96px;">{{ $t('ScanLog.Field.Source') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="(row, idx) in paginatedBatches" :key="row.BatchKey || idx" :title="row.Error || ''">
              <td>{{ (currentPage - 1) * pageSize + idx + 1 }}</td>
              <td class="cell-time">{{ row.StartTime || '—' }}<span v-if="row.EndTime" class="time-sep"> ~ {{ row.EndTime }}</span></td>
              <td><span class="run-badge" :class="'run-' + (row.Result || '')">{{ resultText(row.Result) }}</span></td>
              <td>
                <span v-if="vulnTotal(row)" class="vuln-mini">
                  <b v-if="row.VulnCritical" class="vm-c">{{ row.VulnCritical }}</b>
                  <b v-if="row.VulnHigh" class="vm-h">{{ row.VulnHigh }}</b>
                  <b v-if="row.VulnMedium" class="vm-m">{{ row.VulnMedium }}</b>
                  <b v-if="row.VulnLow" class="vm-l">{{ row.VulnLow }}</b>
                </span>
                <span v-else class="empty-cell">{{ $t('common.none') }}</span>
              </td>
              <td class="cell-ellipsis" :title="sourceText(row)">{{ sourceText(row) }}</td>
            </tr>
            <tr v-if="!paginatedBatches.length">
              <td colspan="5" class="empty-cell">
                {{ batchLoading ? $t('common.loadingDots') : (batches.length ? $t('CaResult.Empty.NoMatchFilter') : $t('common.noData')) }}
              </td>
            </tr>
            </tbody>
          </table>
        </div>
        <div v-if="filteredBatches.length" class="pagination-bar">
          <button class="page-btn" :disabled="currentPage === 1" @click="$emit('prev-page')">{{ $t('common.prevPage') }}</button>
          <span class="page-info">{{ currentPage }} / {{ totalPages }}</span>
          <button class="page-btn" :disabled="currentPage === totalPages" @click="$emit('next-page')">{{ $t('common.nextPage') }}</button>
          <select class="page-size-select" :value="pageSize" @change="$emit('update:page-size', Number(($event.target as HTMLSelectElement).value))">
            <option :value="10">{{ $t('ScanTask.PageSize.10') }}</option>
            <option :value="20">{{ $t('ScanTask.PageSize.20') }}</option>
            <option :value="50">{{ $t('ScanTask.PageSize.50') }}</option>
            <option :value="100">{{ $t('ScanTask.PageSize.100') }}</option>
          </select>
        </div>
      </div>
    </div>

    <!-- AI 渗透历史卡片（2026-09-01 内嵌 AiHistoryModal）已下架（2026-09-25）：
         AiHistoryModal 的根样式是 position:fixed + z-index:9999 的全屏遮罩，
         本组件的 scoped 样式罩不住子组件内部元素，"内嵌化"从未生效——用户点
         「查看扫描结果」后整个窗口被它盖住，表现为"弹出了 AI 渗透历史、扫描结果不见了"。
         AI 渗透历史的唯一入口保留在任务列表右键「查看 AI 渗透历史」（7000+ 页签）。 -->
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'


const { t } = useI18n()
defineProps<{
  taskInfo: any
  /** 扫描域名（真实值，元素形如 { name, ip, assetCount }） */
  domains: any[]
  /** 任务发起记录（控制器按 ScanBatch 归并后的批次行） */
  batches: any[]
  batchSearch: string
  currentPage: number
  pageSize: number
  totalPages: number
  totalVulnCount: number
  vulnStats: any
  filteredBatches: any[]
  paginatedBatches: any[]
  /** 发起记录是否仍在拉取（空表时区分"加载中"与"确实没有"） */
  batchLoading: boolean
}>()

defineEmits(['update:search', 'prev-page', 'next-page', 'update:page-size', 'show-domain'])

// 2026-09-19：改为函数（原在 setup 顶层求值，切语言后等级名不重译，见 CLAUDE.md 3.193）
// 批次结果 → 文案（后端只给 ok/fail/stopped 三个短代码，与「任务日志」页签同一套键）
const resultText = (result: string): string =>
  ({ ok: t('ScanLog.Result.Ok'), fail: t('ScanLog.Result.Fail'), stopped: t('ScanLog.Result.Stopped') } as Record<string, string>)[result]
  || result || '—'

/** 该次发起的漏洞总数（四级之和；与「任务日志」页签口径一致） */
const vulnTotal = (row: any): number =>
  (Number(row?.VulnCritical) || 0) + (Number(row?.VulnHigh) || 0) + (Number(row?.VulnMedium) || 0) + (Number(row?.VulnLow) || 0)

/** 来源：本次发起有哪些端 / 节点报了日志 */
const sourceText = (row: any): string => {
  const ends = (row?.Ends || []).join(' + ')
  const nodes = (row?.Nodes || []).map((u: string) => {
    const s = String(u || '')
    return s.length > 10 ? '…' + s.slice(-8) : s
  }).join(', ')
  if (!ends) return '—'
  return nodes ? `${ends} · ${nodes}` : ends
}
</script>

<style scoped>
.task-detail-container { flex: 1; overflow-y: auto; padding: 12px; display: flex; flex-direction: column; gap: 10px; }
.info-card { background: #fff; border: 1px solid #e2e8f0; border-radius: 8px; overflow: hidden; }
.card-header {
  display: flex; align-items: center; gap: 8px; padding: 10px 14px;
  background: #f8fafc; border-bottom: 1px solid #f1f5f9;
  font-size: 12px; font-weight: 600; color: #475569;
}
.card-body { padding: 12px 14px; }
.card-body.no-padding { padding: 0; }
.info-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px 14px; }
.info-item { display: flex; gap: 8px; font-size: 11px; align-items: center; }
.info-item-full { grid-column: 1 / -1; }
.label { color: #64748b; font-weight: 500; white-space: nowrap; flex-shrink: 0; }
.value { color: #334155; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.text-truncate { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.priority-badge { padding: 2px 10px; border-radius: 4px; font-size: 10px; font-weight: 700; color: #fff; }
/* CSS 类按协议值命名（与 taskInfo.priority 一致）：切语言只换文案，颜色不错位 */
.priority-badge.priority-urgent { background: #991b1b; }
.priority-badge.priority-high { background: #ef4444; }
.priority-badge.priority-medium { background: #f97316; }
.priority-badge.priority-low { background: #22c55e; }
.vuln-stats { display: flex; align-items: center; gap: 8px; }
.total-num { font-size: 15px; font-weight: 700; color: #ef4444; }
.stat-tag { padding: 2px 8px; border-radius: 4px; font-size: 10px; font-weight: 700; color: #fff; }
.stat-tag.high { background: #ef4444; }
.stat-tag.medium { background: #f97316; }
.stat-tag.low { background: #eab308; color: #1e293b; }
/* 严重：与任务列表徽章同色系（TaskList.css 的 .vuln-critical 边框/文字色 #A32D2D） */
.stat-tag.critical { background: #A32D2D; }
/* 误报/忽略：人工排除项，用灰底与活跃等级明显区分（它们**不计入**漏洞总数） */
.stat-tag.excluded { background: #9ca3af; }
/* 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目（不计入总数），青蓝同任务列表徽章 */
.stat-tag.info { background: #0dcaf0; }
/* 已修复：已闭环但计入漏洞总数（口径同任务列表） */
.stat-tag.fixed { background: #1c5fb8; }
.domain-tags { display: flex; flex-wrap: wrap; gap: 6px; }
.domain-tag { padding: 4px 12px; background: #eff6ff; border: 1px solid #bfdbfe; border-radius: 5px; font-size: 11px; color: #3b82f6; cursor: pointer; transition: all 0.15s; }
.domain-tag:hover { background: #dbeafe; }
.domain-ip { margin-left: 6px; color: #94a3b8; font-size: 10px; }
.empty-hint { padding: 8px 0; color: #94a3b8; font-size: 11px; }
.header-right { display: flex; align-items: center; gap: 8px; margin-left: auto; }
.mini-search { padding: 4px 10px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 11px; width: 150px; outline: none; }
.mini-search:focus { border-color: #6366f1; }
.count-badge { font-size: 11px; color: #94a3b8; white-space: nowrap; }
.table-wrap { max-height: 350px; overflow-y: auto; }
.data-table { width: 100%; border-collapse: collapse; font-size: 11px; }
.data-table th { padding: 7px 10px; text-align: left; background: #f8fafc; font-weight: 600; color: #64748b; border-bottom: 1px solid #e2e8f0; position: sticky; top: 0; }
.data-table td { padding: 6px 10px; border-bottom: 1px solid #f1f5f9; color: #334155; }
.data-table tr:hover { background: #f8fafc; }
.cell-time { color: #475569; white-space: nowrap; }
.time-sep { color: #94a3b8; }
.cell-ellipsis { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 120px; }
.empty-cell { color: #94a3b8; text-align: center; }
.run-badge { padding: 2px 8px; border-radius: 4px; font-size: 10px; font-weight: 700; color: #fff; }
.run-badge.run-ok { background: #22c55e; }
.run-badge.run-fail { background: #ef4444; }
.run-badge.run-stopped { background: #f59e0b; }
.vuln-mini { display: inline-flex; gap: 5px; font-size: 10px; font-weight: 700; }
.vuln-mini b { padding: 1px 5px; border-radius: 3px; color: #fff; }
.vm-c { background: #A32D2D; }
.vm-h { background: #ef4444; }
.vm-m { background: #f97316; }
.vm-l { background: #eab308; color: #1e293b !important; }
.pagination-bar { display: flex; align-items: center; justify-content: center; gap: 8px; padding: 8px; border-top: 1px solid #f1f5f9; background: #fafbfc; }
.page-btn { padding: 4px 12px; border: 1px solid #e2e8f0; background: #fff; border-radius: 5px; font-size: 11px; cursor: pointer; color: #64748b; transition: all 0.15s; }
.page-btn:hover:not(:disabled) { background: #f1f5f9; }
.page-btn:disabled { opacity: 0.3; cursor: not-allowed; }
.page-info { font-size: 11px; color: #64748b; font-weight: 600; }
.page-size-select { padding: 4px 8px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 11px; cursor: pointer; }
</style>
