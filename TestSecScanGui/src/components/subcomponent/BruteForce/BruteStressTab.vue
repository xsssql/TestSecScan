<!--
  文件名: BruteStressTab.vue
  功能: 爆破列表第⑤页签「压力测试」—— 测试报告中心（2026-10-30 重做，用户需求）

  重做缘由：压力测试此前是"配置 + 实时指标"的独立页，与爆破列表割裂且左侧树另有
  「压力测试/压测报告」两个独立菜单。现在：
    · 配置全部并入爆破列表各页签 —— 请求模板 = 当前报文（①）、负载模型在②、
      成功判定在③、多节点自动分布在①执行栏、启动走「立即执行」下方的压测模式开关；
    · 本页签只负责**成果**：上方 = 测试任务列表（压测任务 + 爆破测试记录同列），
      下方 = 选中任务的最终报告（结论/KPI/曲线/节点/状态码/错误/测试条件/导出），
      默认选中最近一条 —— "打开就是最近一次测试的报告"。
-->
<template>
  <div class="st-root" @click.capture="closeCtx" @keydown.esc="onCtxEsc">
    <!-- ══════════ 上：测试任务列表 ══════════ -->
    <section class="st-list-card">
      <div class="st-list-bar">
        <h3>{{ $t('Brute.Stress.List.Title') }}</h3>
        <input v-model="keyword" class="st-input st-filter" :placeholder="$t('StressReport.Filter.Keyword')" @keyup.enter="loadList" />
        <HintIcon :text="$t('Brute.Stress.List.TipFilter')" />
        <select v-model.number="statusFilter" class="st-input st-status" @change="loadList">
          <option :value="-1">{{ $t('StressReport.Filter.All') }}</option>
          <option :value="1">{{ $t('Brute.Stress.Status.Running') }}</option>
          <option :value="2">{{ $t('Brute.Stress.Status.Paused') }}</option>
          <option :value="3">{{ $t('Brute.Stress.Status.Done') }}</option>
          <option :value="5">{{ $t('Brute.Stress.Status.Stopped') }}</option>
          <option :value="4">{{ $t('Brute.Stress.Status.Failed') }}</option>
        </select>
        <HintIcon :text="$t('Brute.Stress.List.TipStatus')" />
        <TipBubble :content="$t('Brute.Stress.List.TipRefresh')">
          <button class="st-btn" @click="loadList">{{ $t('StressReport.Action.Refresh') }}</button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Stress.List.TipDelete')">
          <button class="st-btn st-danger" :disabled="!selectedIde" @click="removeOne">{{ $t('StressReport.Action.Delete') }}</button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Stress.List.TipClearAll')">
          <button class="st-btn st-danger" :disabled="!total" @click="clearAll">{{ $t('StressReport.Action.ClearAll') }}</button>
        </TipBubble>
        <span class="st-spacer"></span>
        <span class="st-total">{{ $t('StressReport.Msg.Total', { n: total }) }}</span>
      </div>
      <div class="st-list-scroll">
        <table class="st-table">
          <thead>
            <tr>
              <th>{{ $t('Brute.Stress.List.ColName') }}</th>
              <th>{{ $t('Brute.Stress.List.ColKind') }}</th>
              <th>{{ $t('Brute.Stress.List.ColStatus') }}</th>
              <th>{{ $t('Brute.Stress.List.ColNodes') }}</th>
              <th>{{ $t('Brute.Stress.List.ColTargets') }}</th>
              <th>{{ $t('Brute.Stress.List.ColPlan') }}</th>
              <th>{{ $t('Brute.Stress.List.ColCreated') }}</th>
              <th>{{ $t('Brute.Stress.List.ColGoal') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in list"
              :key="item.TaskIde"
              :class="{ active: item.TaskIde === selectedIde }"
              @click="selectTask(item.TaskIde)"
              @contextmenu.prevent="onRowCtx($event, item)"
            >
              <td class="st-name" :title="item.TaskIde">{{ item.TaskName || item.TaskIde }}</td>
              <td><span class="st-kind" :class="isBruteRow(item) ? 'is-brute' : 'is-stress'">{{ $t(loadModeKey(item.LoadMode)) }}</span></td>
              <td><span class="st-badge" :class="statusClass(item.Status)">{{ $t(statusKey(item.Status)) }}</span></td>
              <td>{{ item.NodeCount }}</td>
              <td>{{ item.TargetCount }}</td>
              <td>{{ planText(item) }}</td>
              <td class="st-mono">{{ item.CreateTime }}</td>
              <td>
                <span v-if="item.GoalMet === 1" class="st-ok">{{ $t('Brute.Stress.Goal.Met') }}</span>
                <span v-else-if="item.GoalMet === 2" class="st-bad">{{ $t('Brute.Stress.Goal.Unmet') }}</span>
                <span v-else>—</span>
              </td>
            </tr>
            <tr v-if="!list.length"><td colspan="8" class="st-empty">{{ $t('StressReport.Msg.Empty') }}</td></tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- ══════════ 下：选中任务的报告 ══════════ -->
    <section class="st-report-card">
      <StressReportView :report="report" :node-names="nodeNameMap" />
    </section>

    <!-- 任务行右键菜单（2026-11-01 用户需求）：删除 / 清空历史。
         容器 @mousedown.prevent：同 BrutePacketTab —— 防止菜单抢焦点；
         点击外部由 .st-root 的 @click.capture 统一关菜单（菜单内点击被 closest('.st-ctx') 豁免）。 -->
    <div
        v-if="ctx.show" ref="ctxEl" class="st-ctx" :style="{ top: ctx.y + 'px', left: ctx.x + 'px' }"
        @mousedown.prevent @click.stop v-ctx-fit
    >
      <BruteCtxMenu :items="ctxItems" @pick="onCtxPick" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
// 2026-10-31（用户需求）：工具栏控件配气泡提示
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'
// 2026-11-01（用户需求）：删除/清空历史改用内置确认弹窗；任务列表支持右键菜单（删除/清空历史）
import { $alert } from '@/components/js/utils/alert'
import { eventBus } from '@/components/js/utils/eventBus.ts'
import BruteCtxMenu from '@/components/subcomponent/BruteForce/BruteCtxMenu.vue'
import type { CtxMenuItem } from '@/components/subcomponent/BruteForce/BruteCtxMenu.vue'
import { clampFloatMenuInViewport } from '@/components/js/utils/packetCodecMenu.ts'
import StressReportView from '../../js/utils/stress/StressReportView.vue'
import { deleteStress, getStressReport, listStressTasks, onStressPush, pauseStress, stopStress } from '../../js/utils/stress/stressApi.ts'
import { loadModeKey, statusKey } from '../../js/utils/stress/stressMath.ts'
import type { StressReportData, StressTaskBrief } from '../../js/utils/stress/stressTypes.ts'

const props = withDefaults(defineProps<{
  /** 本页签当前是否可见（决定是否拉列表/轮询） */
  active?: boolean
  /** 在线扫描节点列表（2026-11-01：报告节点表把 UUID 显示为可读名称用） */
  nodeArr?: any[]
}>(), { active: false, nodeArr: () => [] })

const { t } = useI18n()

/** 节点 UUID → 名称映射（报告协议只带 UUID；名称来自当前在线节点列表，能对上的就显示名称） */
const nodeNameMap = computed<Record<string, string>>(() => {
  const out: Record<string, string> = {}
  for (const n of props.nodeArr || []) {
    if (n?.NodeUUID && n?.NodeName) out[n.NodeUUID] = n.NodeName
  }
  return out
})

const list = ref<StressTaskBrief[]>([])
const total = ref(0)
const keyword = ref('')
const statusFilter = ref(-1)
const selectedIde = ref('')
const report = ref<StressReportData | null>(null)
let pollTimer: any = null
let offPush: (() => void) | null = null

/** 爆破测试记录（LoadMode='brute'）与压测任务同列展示，徽章区分 */
function isBruteRow(item: StressTaskBrief): boolean {
  return item.LoadMode === 'brute'
}

function statusClass(status: number): string {
  return ['is-pending', 'is-running', 'is-paused', 'is-done', 'is-failed', 'is-stopped', 'is-partial'][status] || ''
}

/** 计划列：压测 = VU/RPS/总量摘要；爆破记录 = 计划请求数 */
function planText(item: StressTaskBrief): string {
  if (isBruteRow(item)) {
    return item.TotalRequests > 0 ? item.TotalRequests.toLocaleString() : '—'
  }
  if (item.LoadMode === 'rps') return `${item.TargetRPS} RPS`
  if (item.LoadMode === 'total') return item.TotalRequests.toLocaleString()
  return `${item.TargetVUs} VU`
}

async function loadList(): Promise<void> {
  const res = await listStressTasks({
    Keyword: keyword.value.trim(),
    Status: statusFilter.value,
    Page: 1,
    PageSize: 60,
  })
  list.value = res.List || []
  total.value = res.Total || 0
  // 默认选中最近一条（用户要求：本页签默认展示最近一次测试的报告）
  if (!selectedIde.value && list.value.length) {
    await selectTask(list.value[0].TaskIde)
  } else if (selectedIde.value && !list.value.some((x) => x.TaskIde === selectedIde.value)) {
    report.value = null
    selectedIde.value = ''
    if (list.value.length) await selectTask(list.value[0].TaskIde)
  }
}

async function selectTask(ide: string): Promise<void> {
  if (!ide) return
  selectedIde.value = ide
  await loadReport()
}

async function loadReport(): Promise<void> {
  if (!selectedIde.value) return
  const data = await getStressReport({ TaskIde: selectedIde.value, StepMs: 0, IncludeSeries: true, IncludeErrors: true })
  if (data) {
    report.value = data
    schedulePoll()
    return
  }
  // 2026-10-31 修复：报告拉取失败（超时/瞬时错误）此前整场静默 —— 运行中任务的
  // 指标/曲线一次失败就再也不更新，页签看起来"没有任何数据"。失败也进入 2s 轮询重试，
  // 直到拉到数据或任务结束被切换。
  schedulePoll(true)
}

/** 运行中（含暂停）的任务 2 秒轮询刷新，结束自动停。
 *  retry=true：报告本次拉取失败（report 仍为 null）→ 不看状态强制重试，直到拉到为止。 */
function schedulePoll(retry = false): void {
  stopPoll()
  const st = report.value?.Summary.Status ?? 3
  if (retry || st === 0 || st === 1 || st === 2) {
    pollTimer = window.setInterval(() => { void loadReport() }, 2000)
  }
}

function stopPoll(): void {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

/** 删除单条（2026-11-01 用户需求）：window.confirm 原生弹窗换内置 $alert.confirm 模态弹窗 */
async function removeOne(): Promise<void> {
  if (!selectedIde.value) return
  const ok = await $alert.confirm(t('common.tip'), t('StressReport.Confirm.Delete'), {
    type: 'warning',
    confirmText: t('common.confirm'),
    cancelText: t('common.cancel'),
  })
  if (!ok) return
  await deleteStress(selectedIde.value, false)
  report.value = null
  selectedIde.value = ''
  await loadList()
}

/** 清空历史（2026-11-01 用户需求）：同上换内置确认弹窗 */
async function clearAll(): Promise<void> {
  const ok = await $alert.confirm(t('common.tip'), t('StressReport.Confirm.ClearAll'), {
    type: 'warning',
    confirmText: t('common.confirm'),
    cancelText: t('common.cancel'),
  })
  if (!ok) return
  await deleteStress('', true)
  report.value = null
  selectedIde.value = ''
  await loadList()
}

// ───────────────────────── 任务行右键菜单（2026-11-01 用户需求） ─────────────────────────
// 右键某行 = 同时选中该行（下方报告随之切换），菜单提供 删除 / 清空历史。
// 关闭模式与 BrutePacketTab 同款：根容器 @click.capture 关菜单（菜单内点击豁免），Esc 兜底。

const ctx = reactive({ show: false, x: 0, y: 0 })
const ctxEl = ref<HTMLElement | null>(null)
/** 右键落点行（未命中行时为空 —— 只保留"清空历史"） */
const ctxIde = ref('')

/** 右键落点行（用于暂停/停止可用性判断） */
const ctxRow = computed<StressTaskBrief | null>(() => {
  if (!ctxIde.value) return null
  return list.value.find((x) => x.TaskIde === ctxIde.value) || null
})

/** 暂停/继续 + 停止（2026-11-02 用户需求）：长任务必须能从任务列表直接控制，
 *  只有运行中(1)/已暂停(2)可用；其余状态置灰（与后端状态机一致）。 */
async function togglePauseOne(paused: boolean): Promise<void> {
  const ide = ctxIde.value
  if (!ide) return
  await pauseStress(ide, !paused)
  await loadList()
}

async function stopOne(): Promise<void> {
  const ide = ctxIde.value
  if (!ide) return
  await stopStress(ide)
  await loadList()
}

const ctxItems = computed<CtxMenuItem[]>(() => {
  const row = ctxRow.value
  const running = row?.Status === 1
  const paused = row?.Status === 2
  const controllable = running || paused
  return [
    {
      key: 'ctx-pause',
      label: t(paused ? 'Brute.Stress.Action.Resume' : 'Brute.Stress.Action.Pause'),
      disabled: !controllable,
      action: () => { void togglePauseOne(paused) },
    },
    {
      key: 'ctx-stop',
      label: t('Brute.Stress.Action.Stop'),
      disabled: !controllable,
      action: () => { void stopOne() },
    },
    { key: 'ctx-divider-control', divider: true },
    {
      key: 'ctx-delete',
    label: t('StressReport.Action.Delete'),
    suffix: rowName(ctxIde.value),
    disabled: !ctxIde.value,
      action: () => { void removeOne() },
    },
    { key: 'ctx-divider', divider: true },
    {
      key: 'ctx-clear',
      label: t('StressReport.Action.ClearAll'),
      disabled: !total.value,
      action: () => { void clearAll() },
    },
  ]
})

function rowName(ide: string): string {
  if (!ide) return ''
  const row = list.value.find((x) => x.TaskIde === ide)
  return row ? (row.TaskName || ide) : ide
}

function onRowCtx(e: MouseEvent, item: StressTaskBrief): void {
  ctxIde.value = item.TaskIde
  // 右键同时选中该行（与左键一致）：下方报告立即切到该任务，"删除"也指向它
  void selectTask(item.TaskIde)
  ctx.x = Math.min(e.clientX, window.innerWidth - 210)
  ctx.y = Math.min(e.clientY, window.innerHeight - 240)
  ctx.show = true
}

function closeCtx(e?: MouseEvent): void {
  if (e) {
    const target = e.target as HTMLElement | null
    if (target && target.closest && target.closest('.st-ctx')) return
  }
  if (ctx.show) ctx.show = false
}

function onCtxPick(it: CtxMenuItem): void {
  closeCtx()
  it.action?.()
}

/** Esc 关右键菜单（仅在打开时拦截） */
function onCtxEsc(e: KeyboardEvent): void {
  if (!ctx.show) return
  e.preventDefault()
  closeCtx()
}

// 菜单每次打开重建 DOM ⇒ 开时按实际尺寸收口一次（与 BrutePacketTab 同源实现）
watch(() => ctx.show, (show) => {
  if (!show) return
  nextTick(() => clampFloatMenuInViewport(ctxEl.value))
})

// 实时推送：运行中任务的列表状态即时刷新；收到结束帧立即重拉列表（不等 2s 轮询）
function subscribePush(): void {
  // lastDirtyMs（2026-11-01 用户需求）：列表里**还没有**的任务来了推送 → 节流重拉。
  // 覆盖两类场景：「立即执行」先切本页签、任务要等 Start 回包（勾探测带宽时更晚）才落库，
  // 首次 loadList 拉不到它；以及其它窗口/实例发起的任务。运行中任务约 1s 一推，
  // 2s 节流足够让新任务在 1~2s 内自动现身，又不至于被推送频率拖着重拉风暴。
  let lastDirtyMs = 0
  offPush = onStressPush((p) => {
    // 实时 KPI（2026-11-02 用户需求）：推送帧直接写入当前报告的汇总/节点明细，
    // 压测结论区按推送频率（约 1s）刷新，不再只靠 2s 轮询 —— 此前配额驱动的小任务
    // （总发包数 1 秒跑完）全程显示 0，只有结束落库后才出数，看起来像"实时数据不更新"。
    // 口径：进行中 AvgRPS/AvgQPS/AvgTPS 显示**当前瞬时速率**（结束后由轮询/终帧
    // 覆盖为有效施压时长均值）；TotalXxx 为累计值（push.Sent/Success/Failed 才是增量）。
    const rep = report.value
    if (rep && p.TaskIde === rep.Task.TaskIde) {
      const s = rep.Summary
      s.Status = p.Status ?? s.Status
      s.TotalRequests = p.TotalSent ?? s.TotalRequests
      s.Success = p.TotalSuccess ?? s.Success
      s.Failed = p.TotalFailed ?? s.Failed
      s.Retried = p.Retried ?? s.Retried
      s.ErrorRate = p.ErrorRate ?? s.ErrorRate
      // 均值口径（2026-11-02 修正）：之前把**瞬时** RPS/QPS/TPS 写进「均值」栏，慢目标
      // （请求 10~20s 超时）的采样帧多为空窗 → 均值显示 0/几十、每秒跳变，看起来像
      // 采样坏了。均值 = 累计完成数 ÷ 有效施压秒数（push.ElapsedSec 已剔除起压屏障与暂停）。
      const sec = Math.max(1, Number(p.ElapsedSec) || 0)
      const totalSent = Number(p.TotalSent) || 0
      const totalDone = (Number(p.TotalSuccess) || 0) + (Number(p.TotalFailed) || 0)
      s.AvgRPS = totalSent / sec
      s.AvgQPS = totalDone / sec
      s.AvgTPS = (Number(p.TotalSuccess) || 0) / sec
      s.PeakRPS = Math.max(s.PeakRPS || 0, p.RPS || 0)
      s.AvgMs = p.AvgMs ?? s.AvgMs
      s.P95Ms = p.P95Ms ?? s.P95Ms
      s.BytesIn = p.BytesIn ?? s.BytesIn
      s.BytesOut = p.BytesOut ?? s.BytesOut
      s.ActiveDurationMs = (p.ElapsedSec ?? 0) * 1000
      s.DurationMs = Math.max(s.DurationMs || 0, s.ActiveDurationMs)
      // 节点分片实时行
      if (Array.isArray(p.Nodes) && p.Nodes.length) {
        for (const nl of p.Nodes) {
          const n = rep.Nodes.find((x) => x.NodeUUID === nl.NodeUUID)
          if (!n) continue
          n.Status = nl.Status ?? n.Status
          n.Sent = nl.TotalSent ?? n.Sent
          n.Success = nl.TotalSuccess ?? n.Success
          n.Failed = nl.TotalFailed ?? n.Failed
          n.ErrorRate = nl.ErrorRate ?? n.ErrorRate
          n.AvgRPS = nl.RPS ?? n.AvgRPS
          n.PeakRPS = Math.max(n.PeakRPS || 0, nl.RPS || 0)
          n.P95Ms = nl.P95Ms ?? n.P95Ms
          n.ActiveVUs = nl.ActiveVUs ?? n.ActiveVUs
          n.BytesIn = nl.BytesIn ?? n.BytesIn
          n.BytesOut = nl.BytesOut ?? n.BytesOut
        }
      }
    }
    const row = list.value.find((x) => x.TaskIde === p.TaskIde)
    if (row) {
      row.Status = p.Status
      if (p.Finished) void loadList()
      return
    }
    if (!props.active) return
    const now = Date.now()
    if (now - lastDirtyMs > 2000) {
      lastDirtyMs = now
      void loadList()
    }
  })
}

watch(() => props.active, (on) => {
  if (on) void loadList()
  else stopPoll()
})

// 「立即执行」Start 回包通知（2026-11-01 用户需求）：任务落库的瞬间重拉列表，
// 不等首帧指标推送；push 里的未知任务节流重拉是兜底（覆盖其它实例发起的任务）
function onListDirty(): void {
  void loadList()
}

onMounted(() => {
  if (props.active) void loadList()
  subscribePush()
  eventBus.on('stressTaskListDirty', onListDirty)
})

onUnmounted(() => {
  stopPoll()
  try { offPush?.() } catch { /* ignore */ }
  eventBus.off('stressTaskListDirty', onListDirty)
})
</script>

<style scoped>
.st-root {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 100%;
  min-height: 0;
  padding: 12px 14px 14px;
  box-sizing: border-box;
  overflow: hidden;
}
/* 上：任务列表（固定占比，最多一半） */
.st-list-card {
  flex: 0 1 auto;
  display: flex;
  flex-direction: column;
  min-height: 120px;
  max-height: 46%;
  background: var(--tss-panel, #fff);
  border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 10px;
  overflow: hidden;
}
.st-list-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 8px 12px;
  border-bottom: 1px solid var(--tss-border, #e2e8f0);
}
.st-list-bar h3 {
  margin: 0;
  font-size: 13px;
  color: var(--tss-fg, #1e293b);
  border-left: 3px solid var(--tss-primary, #3b6ef6);
  padding-left: 8px;
  margin-right: 4px;
}
.st-spacer { flex: 1; }
.st-total { font-size: 11px; color: var(--tss-fg-dim, #64748b); }
.st-btn {
  border: 1px solid var(--tss-border, #d7dee9);
  background: var(--tss-panel, #fff);
  color: var(--tss-fg, #1e293b);
  border-radius: 7px;
  padding: 4px 10px;
  font-size: 12px;
  cursor: pointer;
}
.st-btn:hover:not(:disabled) { border-color: var(--tss-primary, #3b6ef6); color: var(--tss-primary, #1d4ed8); }
.st-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.st-danger { color: #b91c1c; border-color: #fecaca; }
.st-input {
  border: 1px solid var(--tss-border, #d7dee9);
  border-radius: 7px;
  padding: 4px 8px;
  font-size: 12px;
  color: var(--tss-fg, #1e293b);
  background: var(--tss-panel, #fff);
}
.st-filter { width: 180px; }
.st-status { width: 110px; }
.st-list-scroll { overflow: auto; min-height: 0; }
.st-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 11.5px;
}
.st-table th, .st-table td {
  text-align: left;
  padding: 5px 8px;
  border-bottom: 1px solid #eef2f7;
  vertical-align: middle;
  white-space: nowrap;
}
.st-table th { color: var(--tss-fg-dim, #64748b); font-weight: 600; background: var(--tss-hover, #f8fafc); position: sticky; top: 0; z-index: 1; }
.st-table tbody tr { cursor: pointer; }
.st-table tbody tr:hover { background: var(--tss-hover, #f8fafc); }
.st-table tbody tr.active { background: #eff6ff; box-shadow: inset 2px 0 0 var(--tss-primary, #3b6ef6); }
.st-name { max-width: 260px; overflow: hidden; text-overflow: ellipsis; font-weight: 600; color: var(--tss-fg, #1e293b); }
.st-mono { font-family: Consolas, Menlo, monospace; font-size: 11px; }
.st-badge {
  font-size: 11px;
  border-radius: 999px;
  padding: 1px 8px;
  background: #e2e8f0;
  color: #475569;
}
.st-badge.is-running { background: #dbeafe; color: #1d4ed8; }
.st-badge.is-paused { background: #fef3c7; color: #92400e; }
.st-badge.is-done { background: #dcfce7; color: #15803d; }
.st-badge.is-failed { background: #fee2e2; color: #b91c1c; }
.st-badge.is-stopped { background: #e2e8f0; color: #475569; }
.st-badge.is-partial { background: #ffedd5; color: #9a3412; }
.st-kind { font-size: 10.5px; border-radius: 999px; padding: 1px 8px; }
.st-kind.is-stress { background: #dbeafe; color: #1d4ed8; }
.st-kind.is-brute { background: #ffedd5; color: #9a3412; }
.st-ok { color: #15803d; }
.st-bad { color: #dc2626; }
.st-empty { text-align: center; color: var(--tss-fg-dim, #64748b); padding: 18px; }
/* 任务行右键菜单：跟随鼠标的浮层（Teleport 不必要 —— st-root 无 overflow 裁剪，fixed 定位即可） */
.st-ctx {
  position: fixed;
  z-index: 3000;
}
/* 下：报告（占剩余全部，内部滚动） */
.st-report-card {
  flex: 1;
  min-height: 0;
  overflow: auto;
  background: var(--tss-bg, transparent);
  border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 10px;
  padding: 12px 14px;
}
</style>
