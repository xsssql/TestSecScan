<!--文件名:HistoryModal.vue-->
<!-- 2026-11-07 重做（用户需求）：历史弹窗 = ① 跨任务命中历史（同一 VulnHash 在全部任务中的
     命中记录——VulnHash=漏洞模板+域名+URL去参哈希、不含任务 ID，天然跨任务聚合；记录任务名/ID/
     等级/状态/首次发现/最后命中；点击任务名跳到该任务扫描结果）+ ② 原等级修改时间线。 -->
<template>
  <div class="modal-overlay" @click.self="$emit('close')">
    <div class="modal-content">
      <div class="modal-header">
        <h3>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>
          {{ $t('common.vulnLevelHistory') }}
        </h3>
        <button class="close-btn" @click="$emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
        </button>
      </div>
      <div class="modal-body">
        <!-- ① 跨任务命中历史 -->
        <div class="cross-section">
          <div class="cross-title">{{ $t('History.CrossTitle') }}</div>
          <table v-if="crossTask && crossTask.length" class="cross-table">
            <thead>
            <tr>
              <th>{{ $t('History.ColTask') }}</th>
              <th style="width:78px">{{ $t('History.ColRank') }}</th>
              <th style="width:100px">{{ $t('History.ColFirstSeen') }}</th>
              <th style="width:100px">{{ $t('History.ColLastSeen') }}</th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="hit in crossTask" :key="hit.TaskIde" :class="{ 'is-current': hit.TaskIde === currentTaskIde }">
              <td class="cross-task-cell">
                <a class="cross-task-link" :title="$t('History.GotoTip')" @click="$emit('goto-task', hit)">{{ hit.TaskName || hit.TaskIde }}</a>
                <div class="cross-task-meta">
                  <span class="mono">{{ hit.TaskIde }}</span>
                  <span v-if="hit.TaskIde === currentTaskIde" class="badge-current">{{ $t('History.CurrentTask') }}</span>
                </div>
              </td>
              <td>
                <span class="rank-capsule" :class="getRankClass(hit.CurrentRank)">{{ getRankLabel(hit.CurrentRank) }}</span>
              </td>
              <td class="cross-time">{{ hit.CreateTime || '—' }}</td>
              <td class="cross-time">{{ hit.UpdateTime || '—' }}</td>
            </tr>
            </tbody>
          </table>
          <div v-else class="cross-empty">{{ $t('History.CrossEmpty') }}</div>
        </div>

        <!-- ② 等级修改时间线 -->
        <div class="cross-section">
          <div class="cross-title">{{ $t('History.RankTimelineTitle') }}</div>
          <div v-if="rankHistory.length" class="timeline">
          <div v-for="(record, idx) in rankHistory" :key="idx" class="timeline-item">
            <div class="timeline-dot"></div>
            <div class="timeline-card">
              <div class="timeline-time">{{ record.time }}</div>
              <div class="timeline-user">{{ record.user }}</div>
              <div class="timeline-change">
                <span>从</span>
                <span class="rank-capsule" :class="getRankClass(record.oldRank)">{{ getRankLabel(record.oldRank) }}</span>
                <span>改为</span>
                <span class="rank-capsule" :class="getRankClass(record.newRank)">{{ getRankLabel(record.newRank) }}</span>
              </div>
              <div v-if="record.reason" class="timeline-reason">原因: {{ record.reason }}</div>
            </div>
          </div>
          </div>
          <div v-else class="cross-empty">{{ $t('History.RankEmpty') }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  rankHistory: any[]
  crossTask?: any[]
  currentTaskIde?: string
  getRankClass: (rank: any) => string
  getRankLabel: (rank: any) => string
}>()
defineEmits(['close', 'goto-task'])
</script>

<style scoped>
.modal-overlay { position: fixed; inset: 0; background: rgba(0,0,0,0.4); display: flex; align-items: center; justify-content: center; z-index: 1000; }
.modal-content { background: #fff; border-radius: 12px; width: 90%; max-width: 600px; max-height: 75vh; display: flex; flex-direction: column; box-shadow: 0 20px 60px rgba(0,0,0,0.2); }
.modal-header { display: flex; align-items: center; justify-content: space-between; padding: 16px 20px; border-bottom: 1px solid #f1f5f9; }
.modal-header h3 { display: flex; align-items: center; gap: 8px; font-size: 15px; font-weight: 600; color: #1e293b; margin: 0; }
.close-btn { display: flex; align-items: center; justify-content: center; width: 28px; height: 28px; border: none; background: none; cursor: pointer; color: #94a3b8; border-radius: 6px; transition: all 0.15s; }
.close-btn:hover { background: #f1f5f9; color: #475569; }
.modal-body { flex: 1; overflow-y: auto; padding: 20px; }

/* 跨任务命中历史（2026-11-07） */
.cross-section { margin-bottom: 18px; }
.cross-section:last-child { margin-bottom: 0; }
.cross-title { font-size: 13px; font-weight: 600; color: #334155; margin-bottom: 8px; }
.cross-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.cross-table th { text-align: left; padding: 6px 8px; background: #f8fafc; color: #64748b; font-weight: 600; border-bottom: 1px solid #e2e8f0; }
.cross-table td { padding: 7px 8px; border-bottom: 1px solid #f1f5f9; vertical-align: top; }
.cross-table tr.is-current td { background: #eff6ff; }
.cross-task-link { color: #2563eb; cursor: pointer; font-weight: 600; }
.cross-task-link:hover { text-decoration: underline; }
.cross-task-meta { display: flex; gap: 6px; align-items: center; margin-top: 2px; }
.mono { font-family: 'JetBrains Mono', monospace; font-size: 11px; color: #94a3b8; }
.badge-current { display: inline-block; padding: 0 6px; border-radius: 999px; background: #dbeafe; color: #1d4ed8; font-size: 10px; font-weight: 600; }
.cross-time { color: #64748b; white-space: nowrap; }
.cross-empty { color: #94a3b8; font-size: 12px; padding: 8px 0; }

/* 时间线 */
.timeline { position: relative; padding-left: 28px; }
.timeline::before { content: ''; position: absolute; left: 11px; top: 0; bottom: 0; width: 2px; background: linear-gradient(180deg, #6366f1, #e2e8f0); }
.timeline-item { position: relative; padding-bottom: 20px; }
.timeline-item:last-child { padding-bottom: 0; }
.timeline-dot { position: absolute; left: -21px; top: 14px; width: 10px; height: 10px; border-radius: 50%; background: #6366f1; border: 2px solid #fff; box-shadow: 0 0 0 2px #c7d2fe; z-index: 1; }

.timeline-card {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 12px 16px;
  box-shadow: 0 1px 3px rgba(0,0,0,0.04);
}
.timeline-time { font-size: 11px; color: #94a3b8; margin-bottom: 6px; }
.timeline-user { font-size: 13px; font-weight: 600; color: #1e293b; margin-bottom: 8px; }
.timeline-change { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 12px; color: #64748b; }
.timeline-reason { font-size: 11px; color: #94a3b8; font-style: italic; margin-top: 8px; padding-top: 8px; border-top: 1px solid #f1f5f9; }

/* 等级胶囊 */
.rank-capsule {
  display: inline-flex;
  align-items: center;
  padding: 3px 10px;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 700;
  color: #fff;
}
.rank-capsule.rank-critical { background: #c0392b; }
.rank-capsule.rank-high { background: #ef5176; }
.rank-capsule.rank-medium { background: #f39c12; }
.rank-capsule.rank-low { background: #27ae60; }
/* 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目 */
.rank-capsule.rank-info { background: #0aa2c0; }

.rank-capsule.rank-fixed { background: #10b981; }
.rank-capsule.rank-false { background: #3b82f6; }
.rank-capsule.rank-ignore { background: #94a3b8; }
</style>