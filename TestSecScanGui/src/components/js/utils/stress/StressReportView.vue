<!--
  文件名: StressReportView.vue
  功能: 测试报告渲染视图（2026-10-30 自 StressReportPanel.vue 的右侧报告区提取组件化）
  位置: 爆破列表第⑤页签「压力测试」下半区（BruteStressTab.vue 内嵌）

  覆盖两类记录（任务列表点击后由父组件拉取 GetStressReport 数据传入）：
    · 压测记录（LoadMode=vu/rps/total）—— 结论/达标 + KPI + 曲线 + 节点 + 状态码/错误 + 测试条件 + 导出；
    · 爆破记录（LoadMode='brute'，BruteRecordSave 落库）—— 同一份数据结构，
      隐藏"达标结论/负载"行，多一张「成功标记命中」KPI 卡。
-->
<template>
  <div class="srv-root">
    <div v-if="!report" class="srv-empty">{{ $t('StressReport.Msg.Select') }}</div>
    <template v-else>
      <div class="srv-head">
        <div>
          <h2>{{ report.Task.TaskName }}</h2>
          <div class="srv-head-meta">
            <span>{{ report.Task.TaskIde }}</span>
            <span class="srv-kind" :class="isBrute ? 'is-brute' : 'is-stress'">{{ $t(loadModeKey(report.Task.LoadMode)) }}</span>
            <span>{{ $t(statusKey(report.Summary.Status)) }}</span>
            <span>{{ report.Summary.StartedAt || '-' }} → {{ report.Summary.FinishedAt || '-' }}</span>
            <span v-if="!isBrute">{{ $t(loadModeKey(report.Task.LoadMode)) }}</span>
          </div>
        </div>
        <div class="srv-actions">
          <button v-for="f in exportFormats" :key="f" class="srv-btn" :disabled="exporting" @click="doExport(f)">
            {{ $t('StressReport.Export.' + f.toUpperCase()) }}
          </button>
        </div>
      </div>

      <div v-if="message" class="srv-message" :class="{ 'is-err': messageErr }">{{ message }}</div>

      <!-- 结论（仅压测记录：爆破没有目标 RPS/总量语义，不参与达标判定） -->
      <section v-if="!isBrute" class="srv-card srv-goal" :class="report.Summary.GoalMet === 1 ? 'is-ok' : report.Summary.GoalMet === 2 ? 'is-bad' : ''">
        <div>
          <div class="srv-goal-k">{{ $t('StressReport.Goal.Title') }} <HintIcon :text="$t('StressReport.Tip.Goal')" /></div>
          <div class="srv-goal-v">{{ $t(goalLabelKey(report.Summary.GoalMet)) }}</div>
        </div>
        <div class="srv-goal-items">
          <div v-for="it in report.Goal.Items" :key="it.Name" class="srv-goal-item">
            <span class="k">{{ $t(goalNameKey(it.Name)) }}</span>
            <span class="v">{{ fmtNum(it.Actual) }} <small>/ {{ fmtNum(it.Target) }} {{ it.Unit }}</small></span>
            <span class="g" :class="it.Met ? 'srv-ok' : 'srv-bad'">{{ fmtPct(it.GapPct) }}</span>
          </div>
        </div>
      </section>
      <div v-if="report.Coverage === 'partial'" class="srv-warn">{{ $t('StressReport.Msg.Partial') }}</div>

      <!-- KPI（2026-11-01 用户需求增强）：每张卡标题后带 ⓘ 气泡说明「是什么 + 怎么算 + 多节点怎么工作」；
           RPS/QPS/TPS 补峰值与最低值（取自采样曲线，见 stressMath.seriesRateStats）；
           P95 卡补 P50/P90/P99/Max；带宽探测任务显示全节点合计带宽 -->
      <div class="srv-kpis">
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.Total') }} <HintIcon :text="$t('StressReport.Tip.Total')" /></div>
          <div class="v">{{ fmtNum(report.Summary.TotalRequests, 0) }}</div>
          <div class="s">{{ report.Summary.Success }} ✔ / {{ report.Summary.Failed }} ✘<template v-if="report.Summary.Retried > 0"> · {{ $t('StressReport.KPI.Retried') }} {{ fmtNum(report.Summary.Retried, 0) }}</template></div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.ErrorRate') }} <HintIcon :text="$t('StressReport.Tip.ErrorRate')" /></div>
          <div class="v" :class="{ 'srv-bad': report.Summary.ErrorRate > 0 }">{{ fmtPct(report.Summary.ErrorRate) }}</div>
          <div class="s">{{ report.Summary.Success }} ✔ / {{ report.Summary.Failed }} ✘</div>
        </div>
        <div v-if="isBrute && report.Summary.SuccessMarks > 0" class="srv-kpi">
          <div class="k">{{ $t('StressReport.KPI.SuccessMarks') }} <HintIcon :text="$t('StressReport.Tip.SuccessMarks')" /></div>
          <div class="v srv-ok">{{ fmtNum(report.Summary.SuccessMarks, 0) }}</div>
          <div class="s">{{ $t('StressReport.KPI.SuccessMarksSub') }}</div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.RpsTitle') }} <HintIcon :text="$t('StressReport.Tip.RPS')" /></div>
          <div class="v">{{ fmtNum(report.Summary.AvgRPS) }}<span class="s2">{{ $t('StressReport.KPI.Avg') }}</span></div>
          <div class="s">{{ $t('StressReport.KPI.Peak') }} {{ rateStats ? fmtStat(rateStats.rpsPeak) : fmtNum(report.Summary.PeakRPS) }} · {{ $t('StressReport.KPI.Min') }} {{ fmtStat(rateStats?.rpsMin) }}<template v-if="expectRps > 0"> · {{ $t('StressReport.KPI.Expected') }} {{ expectRps }}/s</template></div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.QpsTitle') }} <HintIcon :text="$t('StressReport.Tip.QPS')" /></div>
          <div class="v">{{ fmtNum(report.Summary.AvgQPS) }}<span class="s2">{{ $t('StressReport.KPI.Avg') }}</span></div>
          <div class="s">{{ $t('StressReport.KPI.Peak') }} {{ fmtStat(rateStats?.qpsPeak) }} · {{ $t('StressReport.KPI.Min') }} {{ fmtStat(rateStats?.qpsMin) }}</div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.TpsTitle') }} <HintIcon :text="$t('StressReport.Tip.TPS')" /></div>
          <div class="v">{{ fmtNum(report.Summary.AvgTPS) }}<span class="s2">{{ $t('StressReport.KPI.Avg') }}</span></div>
          <div class="s">{{ $t('StressReport.KPI.Peak') }} {{ fmtStat(rateStats?.tpsPeak) }} · {{ $t('StressReport.KPI.Min') }} {{ fmtStat(rateStats?.tpsMin) }}</div>
        </div>
        <div class="srv-kpi">
          <div class="k">{{ $t('StressReport.KPI.P95') }} <HintIcon :text="$t('StressReport.Tip.P95')" /></div>
          <div class="v">{{ fmtNum(report.Summary.P95Ms) }}<span class="s2">ms</span></div>
          <div class="s">P50 {{ fmtNum(report.Summary.P50Ms) }} · P90 {{ fmtNum(report.Summary.P90Ms) }} · P99 {{ fmtNum(report.Summary.P99Ms) }} · Max {{ fmtNum(report.Summary.MaxMs) }}</div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.AvgLatency') }} <HintIcon :text="$t('StressReport.Tip.AvgLatency')" /></div>
          <div class="v">{{ fmtNum(report.Summary.AvgMs) }}<span class="s2">ms</span></div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.Bytes') }} <HintIcon :text="$t('StressReport.Tip.Bytes')" /></div>
          <div class="v">{{ fmtBytes(report.Summary.BytesIn) }}</div>
          <div class="s">{{ $t('StressReport.KPI.Out') }} {{ fmtBytes(report.Summary.BytesOut) }}</div>
        </div>
        <!-- 平均收发速率（2026-11-01 用户需求）：字节数 ÷ 有效时长，单位自适应 B/s ~ GB/s -->
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.AvgIn') }} <HintIcon :text="$t('StressReport.Tip.AvgRate')" /></div>
          <div class="v">{{ fmtRate(avgInRate) }}</div>
          <div class="s">{{ fmtBytes(report.Summary.BytesIn) }}</div>
        </div>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.AvgOut') }} <HintIcon :text="$t('StressReport.Tip.AvgRate')" /></div>
          <div class="v">{{ fmtRate(avgOutRate) }}</div>
          <div class="s">{{ fmtBytes(report.Summary.BytesOut) }}</div>
        </div>
        <!-- 合计带宽（2026-11-01 用户需求）：勾选「探测带宽」的任务显示全部节点探测值之和；
             每节点明细在下方「节点分片」表的两列带宽里 -->
        <template v-if="hasBw">
          <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.BwDownTotal') }} <HintIcon :text="$t('StressReport.Tip.BwProbe')" /></div>
            <div class="v">{{ fmtNum(totalBwDown, 1) }}<span class="s2">Mbps</span></div>
            <div class="s">{{ $t('StressReport.KPI.ProbedNodes', { n: probedCount }) }}<template v-if="bwFailCount > 0"> · {{ $t('StressReport.KPI.BwFailCount', { n: bwFailCount }) }}</template></div>
          </div>
          <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.BwUpTotal') }} <HintIcon :text="$t('StressReport.Tip.BwProbe')" /></div>
            <div class="v">{{ fmtNum(totalBwUp, 1) }}<span class="s2">Mbps</span></div>
            <div class="s">{{ $t('StressReport.KPI.ProbedNodes', { n: probedCount }) }}<template v-if="bwFailCount > 0"> · {{ $t('StressReport.KPI.BwFailCount', { n: bwFailCount }) }}</template></div>
          </div>
        </template>
        <div class="srv-kpi"><div class="k">{{ $t('StressReport.KPI.Duration') }} <HintIcon :text="$t('StressReport.Tip.Duration')" /></div>
          <div class="v">{{ fmtDur(Math.floor((report.Summary.ActiveDurationMs || 0) / 1000)) }}</div>
          <div class="s">{{ $t('StressReport.KPI.WallDuration') }} {{ fmtDur(Math.floor((report.Summary.DurationMs || 0) / 1000)) }}</div>
        </div>
      </div>

      <!-- 曲线 -->
      <section class="srv-card">
        <h3>{{ $t('StressReport.Section.Series') }} <HintIcon :text="$t('StressReport.Tip.Series')" /></h3>
        <div class="srv-charts">
          <div>
            <div class="srv-chart-title">RPS / QPS / TPS <HintIcon :text="$t('StressReport.Tip.ChartRate')" /></div>
            <StressChart :series="report.Series || []" mode="rate" :height="230" title="RPS / QPS / TPS" />
          </div>
          <div>
            <div class="srv-chart-title">{{ $t('Brute.Stress.Chart.Latency') }} <HintIcon :text="$t('StressReport.Tip.ChartLatency')" /></div>
            <StressChart :series="report.Series || []" mode="latency" :height="230" :title="$t('Brute.Stress.Chart.Latency')" />
          </div>
          <!-- 吞吐曲线（2026-11-01 用户需求）：节点到目标的实际收发速率（采样口径 BytesIn/Out） -->
          <div>
            <div class="srv-chart-title">{{ $t('Brute.Stress.Chart.Throughput') }} <HintIcon :text="$t('StressReport.Tip.ChartThroughput')" /></div>
            <StressChart :series="report.Series || []" mode="throughput" :height="230" :title="$t('Brute.Stress.Chart.Throughput')" />
          </div>
        </div>
        <p class="srv-note">{{ $t('StressReport.Note.Approx') }}</p>
      </section>

      <!-- 节点（2026-11-01 用户需求增强）：补 峰值RPS/重试/平均延迟/收发字节/占比 列；
           节点优先显示名称（来自当前在线节点列表），无名称回落 UUID -->
      <section class="srv-card">
        <h3>{{ $t('StressReport.Section.Nodes') }} <HintIcon :text="$t('StressReport.Tip.Nodes')" /></h3>
        <table class="srv-table">
          <thead>
            <tr>
              <th>{{ $t('StressReport.Node.Node') }}</th>
              <th>{{ $t('StressReport.Node.Shard') }}</th>
              <th>VU / RPS</th>
              <th>{{ $t('StressReport.Node.Sent') }}</th>
              <th>{{ $t('StressReport.Node.ReqPerSec') }}</th>
              <th>{{ $t('StressReport.Node.PeakRps') }}</th>
              <th>{{ $t('StressReport.Node.Success') }}</th>
              <th>{{ $t('StressReport.Node.Failed') }}</th>
              <th>{{ $t('StressReport.Node.Retried') }}</th>
              <th>{{ $t('StressReport.Node.ErrorRate') }}</th>
              <th>{{ $t('StressReport.Node.AvgLatency') }}</th>
              <th>{{ $t('StressReport.Node.P95') }}</th>
              <th v-if="hasBw">{{ $t('StressReport.Node.BwDown') }}</th>
              <th v-if="hasBw">{{ $t('StressReport.Node.BwUp') }}</th>
              <th>{{ $t('StressReport.Node.BytesIn') }}</th>
              <th>{{ $t('StressReport.Node.BytesOut') }}</th>
              <th>{{ $t('StressReport.Node.Targets') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="n in report.Nodes" :key="n.NodeUUID">
              <td class="srv-mono" :title="n.ErrMsg ? `${n.NodeUUID} · ${n.ErrMsg}` : n.NodeUUID">{{ nodeName(n.NodeUUID) }}<span v-if="n.ErrMsg" class="srv-bad" :title="n.ErrMsg"> ⚠</span></td>
              <td>{{ n.ShardIndex + 1 }}/{{ n.ShardTotal }}</td>
              <td>{{ n.VUs }} / {{ n.TargetRPS }}</td>
              <td>{{ fmtNum(n.Sent, 0) }}<span v-if="sharePct(n) > 0" class="srv-dim">（{{ fmtPct(sharePct(n), 1) }}）</span></td>
              <td>{{ fmtNum(n.AvgRPS) }}</td>
              <td>{{ fmtNum(n.PeakRPS) }}</td>
              <td>{{ fmtNum(n.Success, 0) }}</td>
              <td :class="{ 'srv-bad': n.Failed > 0 }">{{ fmtNum(n.Failed, 0) }}</td>
              <td>{{ fmtNum(n.Retried, 0) }}</td>
              <td :class="{ 'srv-bad': n.ErrorRate > 0 }">{{ fmtPct(n.ErrorRate) }}</td>
              <td>{{ fmtNum(n.AvgMs) }} ms</td>
              <td>{{ fmtNum(n.P95Ms) }} ms</td>
              <!-- 带宽探测（2026-11-01）：起压前节点↔控制器链路容量；失败显示错误码 -->
              <td v-if="hasBw" :class="{ 'srv-bad': n.BandwidthErr }" class="srv-mono">{{ bwCell(n, 'down') }}</td>
              <td v-if="hasBw" :class="{ 'srv-bad': n.BandwidthErr }" class="srv-mono">{{ bwCell(n, 'up') }}</td>
              <td>{{ fmtBytes(n.BytesIn) }}</td>
              <td>{{ fmtBytes(n.BytesOut) }}</td>
              <td class="srv-mono srv-targets">{{ (n.Targets || []).join(', ') }}</td>
            </tr>
          </tbody>
        </table>
      </section>

      <!-- 状态码 / 错误 -->
      <div class="srv-two">
        <section class="srv-card">
          <h3>{{ $t('StressReport.Section.StatusCodes') }} <HintIcon :text="$t('StressReport.Tip.StatusCodes')" /></h3>
          <table v-if="statusList.length" class="srv-table">
            <thead><tr><th>{{ $t('StressReport.Col.Code') }}</th><th>{{ $t('StressReport.Col.Count') }}</th></tr></thead>
            <tbody>
              <tr v-for="row in statusList" :key="row.code"><td>{{ row.code }}</td><td>{{ fmtNum(row.count, 0) }}</td></tr>
            </tbody>
          </table>
          <div v-else class="srv-empty">{{ $t('StressReport.Msg.NoData') }}</div>
        </section>
        <section class="srv-card">
          <h3>{{ $t('StressReport.Section.Errors') }} <HintIcon :text="$t('StressReport.Tip.Errors')" /></h3>
          <table v-if="(report.Errors || []).length" class="srv-table">
            <thead><tr><th>{{ $t('StressReport.Col.Kind') }}</th><th>{{ $t('StressReport.Col.Node') }}</th><th>{{ $t('StressReport.Col.Count') }}</th></tr></thead>
            <tbody>
              <tr v-for="(e, i) in report.Errors || []" :key="i"><td>{{ e.ErrKind }}</td><td class="srv-mono">{{ nodeName(e.NodeUUID) }}</td><td>{{ fmtNum(e.Count, 0) }}</td></tr>
            </tbody>
          </table>
          <div v-else class="srv-empty">{{ $t('StressReport.Msg.NoData') }}</div>
        </section>
      </div>

      <!-- 测试条件（爆破记录隐藏"负载"行：它的 LoadMode 不承载 VU/RPS 语义） -->
      <section class="srv-card">
        <h3>{{ $t('StressReport.Section.Conditions') }} <HintIcon :text="$t('StressReport.Tip.Conditions')" /></h3>
        <table class="srv-table srv-cond">
          <tbody>
            <tr><th>{{ $t('StressReport.Cond.Targets') }}</th><td class="srv-mono">{{ (report.Conditions.Targets || []).join('\n') }}</td></tr>
            <tr><th>{{ $t('StressReport.Cond.Method') }}</th><td>{{ report.Conditions.Method }}</td></tr>
            <tr v-if="!isBrute"><th>{{ $t('StressReport.Cond.Headers') }}</th><td class="srv-mono srv-pre">{{ report.Conditions.Headers || '-' }}</td></tr>
            <tr v-if="isBrute && report.Conditions.Headers"><th>{{ $t('StressReport.Cond.Request') }}</th><td class="srv-mono srv-pre">{{ report.Conditions.Headers }}</td></tr>
            <tr v-if="!isBrute"><th>{{ $t('StressReport.Cond.Load') }}</th><td>{{ $t(loadModeKey(report.Conditions.LoadMode)) }} · {{ report.Conditions.VUs }} VU · {{ report.Conditions.TargetRPS }} RPS · {{ report.Conditions.DurationSec }}s</td></tr>
            <tr v-if="!isBrute && report.Conditions.RampUpSec"><th>{{ $t('StressReport.Cond.Ramp') }}</th><td>{{ report.Conditions.RampUpSec }}s</td></tr>
            <tr v-if="!isBrute && report.Conditions.IntervalMode"><th>{{ $t('StressReport.Cond.Interval') }}</th><td>{{ report.Conditions.WorkSec }}s / {{ report.Conditions.RestSec }}s</td></tr>
            <tr><th>{{ $t('StressReport.Cond.Success') }}</th><td>{{ report.Conditions.SuccessStatusCodes }}<span v-if="report.Conditions.SuccessKeyword"> · {{ report.Conditions.SuccessKeyword }}</span></td></tr>
            <tr v-if="successRulesText"><th>{{ $t('StressReport.Cond.SuccessRules') }}</th><td class="srv-mono srv-pre">{{ successRulesText }}</td></tr>
            <tr><th>{{ $t('StressReport.Cond.Timeout') }}</th><td>{{ report.Conditions.TimeoutMs }} ms</td></tr>
            <tr v-if="!isBrute && report.Conditions.ProbeBandwidth"><th>{{ $t('StressReport.Cond.ProbeBw') }}</th><td>{{ $t('StressReport.Cond.Yes') }}</td></tr>
            <tr v-if="!isBrute"><th>{{ $t('StressReport.Cond.Proxy') }}</th><td>{{ report.Conditions.ProxyUsed ? $t('StressReport.Cond.Yes') : $t('StressReport.Cond.No') }}</td></tr>
          </tbody>
        </table>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
// 2026-11-01（用户需求）：全报告气球提示（KPI 卡标题旁 ⓘ 与区块标题 = HintIcon）
import HintIcon from '@/components/other/HintIcon.vue'
import StressChart from './StressChart.vue'
import { exportStressReport, type StressExportFormat } from './stressApi.ts'
import { fmtBytes, fmtDur, fmtNum, fmtPct, fmtRate, goalLabelKey, goalNameKey, loadModeKey, seriesRateStats, statusKey } from './stressMath.ts'
import type { StressReportData, StressReportNode } from './stressTypes.ts'

const props = withDefaults(defineProps<{
  report: StressReportData | null
  /** 节点 UUID → 名称（来自当前在线节点列表；报告协议不带节点名，这里前端补齐，缺省回落 UUID） */
  nodeNames?: Record<string, string>
}>(), { nodeNames: () => ({}) })
const { t, locale } = useI18n()

/** 平均收发速率（2026-11-01 用户需求）：字节数 ÷ 有效时长（ActiveDurationMs），fmtRate 自适应单位 */
const avgInRate = computed(() => rateOf(props.report?.Summary?.BytesIn, props.report?.Summary?.ActiveDurationMs))
const avgOutRate = computed(() => rateOf(props.report?.Summary?.BytesOut, props.report?.Summary?.ActiveDurationMs))

function rateOf(bytes: number | undefined, ms: number | undefined): number {
  const sec = (Number(ms) || 0) / 1000
  if (sec <= 0) return 0
  return (Number(bytes) || 0) / sec
}

/** RPS/QPS/TPS 峰值与最低值（2026-11-01 用户需求）：取自采样曲线，口径见 stressMath.seriesRateStats；
 *  老记录不带曲线时为 null，RPS 峰值回落 Summary.PeakRPS，其余显示 — */
const rateStats = computed(() => seriesRateStats(props.report?.Series))

/** 峰值/最低显示：无曲线数据显示 —（不是 0，避免误解为"最低速率为零"） */
function fmtStat(v: number | undefined): string {
  return v === undefined || !Number.isFinite(v) ? '—' : fmtNum(v)
}

/** 节点显示名：在线节点列表能对上的用名称，否则回落 UUID 原文 */
function nodeName(uuid: string): string {
  return props.nodeNames?.[uuid] || uuid
}

/** 节点请求占比（%）：该节点累计请求数 ÷ 全部节点合计（分母 0 = 尚无数据，不显示） */
function sharePct(n: StressReportNode): number {
  const total = (props.report?.Nodes || []).reduce((acc, x) => acc + (Number(x.Sent) || 0), 0)
  if (total <= 0) return 0
  return ((Number(n.Sent) || 0) / total) * 100
}

/** 带宽探测合计（2026-11-01 用户需求）：全部节点探测值求和（探测失败的节点不计入合计） */
const totalBwDown = computed(() =>
  (props.report?.Nodes || []).reduce((acc, n) => acc + (n.BandwidthErr ? 0 : Number(n.BandwidthDownMbps) || 0), 0))
const totalBwUp = computed(() =>
  (props.report?.Nodes || []).reduce((acc, n) => acc + (n.BandwidthErr ? 0 : Number(n.BandwidthUpMbps) || 0), 0))
const probedCount = computed(() =>
  (props.report?.Nodes || []).filter((n) => !n.BandwidthErr && (Number(n.BandwidthDownMbps) > 0 || Number(n.BandwidthUpMbps) > 0)).length)
const bwFailCount = computed(() =>
  (props.report?.Nodes || []).filter((n) => !!n.BandwidthErr).length)

/** 预期速率（2026-11-01 用户需求）：总量驱动（TotalRequests>0）时 = 总发包数/时长 向上取整；
 *  时长驱动（无总量）不可推算，返回 0 不显示 */
const expectRps = computed(() => {
  const total = Number(props.report?.Conditions?.TotalRequests) || 0
  const dur = Number(props.report?.Conditions?.DurationSec) || 0
  if (total <= 0 || dur <= 0) return 0
  return Math.ceil(total / dur)
})

const exportFormats: StressExportFormat[] = ['pdf', 'html', 'docx', 'csv', 'md']
const exporting = ref(false)
const message = ref('')
const messageErr = ref(false)

/** 爆破测试记录（LoadMode='brute'，BruteRecordSave 落库）：隐藏达标/负载语义区块 */
const isBrute = computed(() => props.report?.Task?.LoadMode === 'brute')

/** 成功断言规则摘要（2026-10-31，控制器报告 Conditions.SuccessRules）：每条一行「匹配位置:断言文本」，
 *  匹配位置文案与 ③返回匹配字符的下拉框同键（Brute.Set.Target*）；空 = 不显示该行。 */
const successRulesText = computed(() => {
  const rules = props.report?.Conditions?.SuccessRules || []
  const nameOf = (target?: string) =>
    target === 'status' ? t('Brute.Set.TargetStatus')
      : target === 'headers' ? t('Brute.Set.TargetHeaders')
        : target === 'full' ? t('Brute.Set.TargetFull')
          : t('Brute.Set.TargetBody')
  return rules
    .filter((r) => String(r?.Text || '').trim())
    .map((r) => `${nameOf(r.Target)}: ${r.UseRegex ? 're:' : ''}${String(r.Text).trim()}`)
    .join('\n')
})

const statusList = computed(() => {
  const m = props.report?.StatusCodes || {}
  return Object.keys(m)
    .sort()
    .map((code) => ({ code, count: m[code] }))
})

/** 本次报告是否带带宽探测数据（2026-11-01）：任一节点有探测值/错误就显示两列，老任务不显示 */
const hasBw = computed(() =>
  (props.report?.Nodes || []).some((n) => Number(n.BandwidthDownMbps) > 0 || Number(n.BandwidthUpMbps) > 0 || !!n.BandwidthErr),
)

/** 带宽单元格：探测失败显示错误码，否则 Mbps（保留 1 位小数） */
function bwCell(n: { BandwidthDownMbps?: number; BandwidthUpMbps?: number; BandwidthErr?: string }, dir: 'down' | 'up'): string {
  if (n.BandwidthErr) return t('StressReport.Node.BwFail', { code: n.BandwidthErr })
  const v = dir === 'down' ? Number(n.BandwidthDownMbps) || 0 : Number(n.BandwidthUpMbps) || 0
  return `${fmtNum(v, 1)} Mbps`
}

function showMessage(text: string, isErr = true): void {
  message.value = text
  messageErr.value = isErr
  window.setTimeout(() => {
    if (message.value === text) message.value = ''
  }, 6000)
}

async function doExport(fmt: StressExportFormat): Promise<void> {
  const ide = props.report?.Task?.TaskIde
  if (!ide || exporting.value) return
  exporting.value = true
  try {
    const lang = String(locale.value || 'cn').startsWith('en') ? 'en' : 'cn'
    const out = await exportStressReport(ide, fmt, lang)
    if (out.ok) showMessage(t('StressReport.Msg.Exported', { path: out.filePath || '' }), false)
    else if (!out.canceled) showMessage(t('StressReport.Msg.ExportFailed', { code: out.errorCode || out.error || '' }))
  } finally {
    exporting.value = false
  }
}
</script>

<style scoped>
.srv-root { display: flex; flex-direction: column; min-height: 0; }
.srv-empty { color: #94a3b8; font-size: 12px; text-align: center; padding: 48px 8px; }
.srv-head { display: flex; justify-content: space-between; gap: 12px; align-items: flex-start; margin-bottom: 12px; }
.srv-head h2 { margin: 0 0 4px; font-size: 18px; color: var(--tss-fg, #1e293b); }
.srv-head-meta { display: flex; gap: 12px; flex-wrap: wrap; font-size: 11.5px; color: var(--tss-fg-dim, #64748b); align-items: center; }
.srv-kind { border-radius: 999px; padding: 1px 8px; font-size: 10.5px; }
.srv-kind.is-stress { background: #dbeafe; color: #1d4ed8; }
.srv-kind.is-brute { background: #ffedd5; color: #9a3412; }
.srv-actions { display: flex; gap: 6px; flex-wrap: wrap; justify-content: flex-end; }
.srv-btn { border: 1px solid var(--tss-border, #d7dee9); border-radius: 7px; background: var(--tss-panel, #fff); padding: 5px 10px; font-size: 12px; cursor: pointer; color: var(--tss-fg, #1e293b); }
.srv-btn:hover:not(:disabled) { border-color: var(--tss-primary, #3b6ef6); color: var(--tss-primary, #1d4ed8); }
.srv-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.srv-message { border-radius: 8px; padding: 7px 10px; font-size: 12px; background: #ecfdf5; color: #047857; border: 1px solid #a7f3d0; margin-bottom: 10px; }
.srv-message.is-err { background: #fef2f2; color: #b91c1c; border-color: #fecaca; }
.srv-card { background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #e2e8f0); border-radius: 12px; padding: 14px 16px; margin-bottom: 12px; box-shadow: 0 2px 8px rgba(15,23,42,.04); }
.srv-card h3 { margin: 0 0 10px; font-size: 13.5px; color: var(--tss-fg, #1e293b); border-left: 3px solid var(--tss-primary, #3b6ef6); padding-left: 8px; }
.srv-goal { display: flex; align-items: center; gap: 28px; }
.srv-goal.is-ok { border-color: #a7f3d0; background: #f0fdf4; }
.srv-goal.is-bad { border-color: #fecaca; background: #fef7f7; }
.srv-goal-k { font-size: 11px; color: #64748b; }
.srv-goal-v { font-size: 26px; font-weight: 800; color: #15803d; }
.srv-goal.is-bad .srv-goal-v { color: #b91c1c; }
.srv-goal-items { display: flex; gap: 22px; flex-wrap: wrap; }
.srv-goal-item { display: flex; flex-direction: column; gap: 2px; }
.srv-goal-item .k { font-size: 10.5px; color: #64748b; }
.srv-goal-item .v { font-size: 15px; font-weight: 700; color: #1e293b; }
.srv-goal-item .v small { font-size: 10.5px; font-weight: 400; color: #94a3b8; }
.srv-goal-item .g { font-size: 10.5px; }
.srv-warn { background: #fffbeb; border: 1px solid #fde68a; color: #92400e; border-radius: 8px; padding: 7px 10px; font-size: 12px; margin-bottom: 12px; }
.srv-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 10px; margin-bottom: 12px; }
.srv-kpi { background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #e2e8f0); border-radius: 10px; padding: 10px 12px; }
/* ⓘ 标题行内图标与文字留点间距（.k 是 flex 才能垂直居中对齐） */
.srv-kpi .k { font-size: 10.5px; color: #64748b; display: flex; align-items: center; gap: 3px; }
.srv-kpi .v { font-size: 21px; font-weight: 700; color: var(--tss-fg, #1e293b); margin-top: 2px; }
.srv-kpi .v.srv-ok { color: #15803d; }
.srv-kpi .v .s2 { font-size: 11px; font-weight: 500; color: #64748b; margin-left: 2px; }
.srv-kpi .s { font-size: 10px; color: #94a3b8; margin-top: 2px; }
.srv-dim { color: #94a3b8; font-size: 10px; }
.srv-charts { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
@media (max-width: 1200px) { .srv-charts { grid-template-columns: 1fr; } }
.srv-chart-title { font-size: 11.5px; color: #64748b; margin-bottom: 5px; }
.srv-note { font-size: 11px; color: #94a3b8; margin: 8px 0 0; }
.srv-table { width: 100%; border-collapse: collapse; font-size: 11.5px; }
.srv-table th, .srv-table td { text-align: left; padding: 6px 7px; border-bottom: 1px solid #eef2f7; vertical-align: top; }
.srv-table th { color: #64748b; font-weight: 600; background: #f8fafc; white-space: nowrap; }
.srv-mono { font-family: Consolas, Menlo, monospace; font-size: 11px; }
.srv-targets { max-width: 320px; word-break: break-all; }
.srv-pre { white-space: pre-wrap; }
.srv-two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
@media (max-width: 1000px) { .srv-two { grid-template-columns: 1fr; } }
.srv-cond th { width: 190px; }
.srv-ok { color: #15803d; }
.srv-bad { color: #dc2626; }
</style>
