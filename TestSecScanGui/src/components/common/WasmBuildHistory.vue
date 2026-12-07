<!--
  WasmBuildHistory —— 构建/签名历史通用组件（2026-09-26 自 VulnWasmConfig 抽出复用）
  - variant="vuln"（默认）：POC 模板 WASM 源码形态，含漏洞元数据列（等级/CVE/作者/置信度/验证状态/指纹/描述）；
  - variant="plugin"：插件商店源码编辑形态，列精简为 名称/目标/语言；
  - mode="query"：UUID 查询行（POC：查询构建服务状态）；mode="refresh"：刷新按钮（插件：重拉控制器历史）。
  组件自身不发 TCP：父组件持有 historyList / queryResult，@query 上报查询、@clear 清空记录。
-->
<template>
  <div class="wbh-panel">
    <!-- 查询 / 刷新行 -->
    <div class="wbh-query">
      <template v-if="mode === 'query'">
        <input v-model="queryUuid" class="wasm-input mono" :placeholder="queryPlaceholder || $t('VulnWasm.Ph.UuidHistory')" @keyup.enter="emitQuery">
        <button class="wasm-btn wasm-btn-upload wasm-btn-xs" @click="emitQuery">{{ $t('VulnWasm.Action.QueryByUuid') }}</button>
      </template>
      <template v-else>
        <button class="wasm-btn wasm-btn-upload wasm-btn-xs" @click="emitRefresh">{{ $t('common.refresh') }}</button>
      </template>
      <button v-if="historyList.length" class="wasm-btn wasm-btn-secondary wasm-btn-xs" @click="emitClear">{{ $t('VulnWasm.Action.ClearRecords') }}</button>
    </div>
    <div v-if="queryResult" class="wbh-query-result" :class="{ err: queryResultErr }">{{ queryResult }}</div>
    <!-- 构建/签名历史表格（vuln 形态含漏洞元数据列；plugin 形态精简为 目标/语言） -->
    <div class="wbh-table-wrap">
      <table class="wasm-history-table">
        <thead>
          <tr>
            <th>{{ $t('common.type') }}</th>
            <th>UUID</th>
            <th>{{ $t('common.vulnName') }}</th>
            <template v-if="variant === 'vuln'">
              <th>{{ $t('common.level') }}</th>
              <th>{{ $t('VulnWasm.Field.Cve') }}</th>
              <th>{{ $t('common.author') }}</th>
              <th>{{ $t('common.confidence') }}</th>
              <th>{{ $t('VulnList.Field.VerifyStatus') }}</th>
              <th>{{ $t('VulnWasm.Field.Fingerprint') }}</th>
              <th>{{ $t('common.vulnDesc') }}</th>
            </template>
            <template v-else>
              <th>{{ $t('PluginSrc.Field.Target') }}</th>
              <th>{{ $t('common.sourceLanguage') }}</th>
            </template>
            <th>{{ $t('VulnWasm.Status.BuildSuccess') }}</th>
            <th>{{ $t('VulnWasm.Status.SignSuccess') }}</th>
            <th>{{ $t('VulnWasm.Field.Result') }}</th>
            <th>{{ $t('common.time') }}</th>
            <th>{{ $t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!historyList.length">
            <td :colspan="variant === 'vuln' ? 15 : 9" class="wasm-tree-empty">
              {{ emptyText || $t('VulnWasm.Empty.NoSessionRecords') }}<br>{{ emptyHint || $t('VulnWasm.Hint.QueryHistoryByUuid') }}
            </td>
          </tr>
          <tr v-for="(h, i) in historyList" :key="i" class="wasm-history-item" :class="{ active: activeHist === h }" @click="activeHist = h">
            <td><span class="wasm-history-type" :class="'t-' + (h.type === '签名' ? 'sign' : 'build')">{{ h.type }}</span></td>
            <td><code class="wasm-history-uuid mono" :title="h.uuid">{{ dash(h.uuid) }}</code></td>
            <td :title="h.name">{{ dash(h.name) }}</td>
            <template v-if="variant === 'vuln'">
              <td><span v-if="h.level" class="wasm-history-level" :class="'lv-' + h.level">{{ h.level }}</span><span v-else>-</span></td>
              <td :title="h.cveId">{{ dash(h.cveId) }}</td>
              <td>{{ dash(h.author) }}</td>
              <td>{{ h.confidence === '' || h.confidence == null ? '-' : h.confidence }}</td>
              <td :title="h.verification">{{ dash(h.verification) }}</td>
              <td class="wbh-cell-ellipsis" :title="h.fingerprint">{{ dash(h.fingerprint) }}</td>
              <td class="wbh-cell-ellipsis" :title="h.description">{{ dash(h.description) }}</td>
            </template>
            <template v-else>
              <td><span v-if="h.target" class="wbh-target">{{ h.target }}</span><span v-else>-</span></td>
              <td>{{ dash(h.language) }}</td>
            </template>
            <!-- 构建成功列：SVG 透明描边图标（对勾/叉） -->
            <td>
              <span v-if="h.buildOk == null" class="wbh-na">-</span>
              <svg v-else-if="h.buildOk" class="wbh-svg-ok" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M20 6 9 17l-5-5"/></svg>
              <svg v-else class="wbh-svg-bad" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M18 6 6 18M6 6l12 12"/></svg>
            </td>
            <!-- 签名成功列：胶囊三态（签名成功/签名失败/未签名） -->
            <td>
              <span v-if="signOkText(h)" class="wasm-sign-pill" :class="signOkClass(h)">{{ signOkText(h) }}</span>
              <span v-else class="wbh-na">-</span>
            </td>
            <td class="wbh-result" :class="{ err: h.buildOk === false || h.signOk === false }">
              <svg v-if="h.buildOk === true || h.signOk === true" class="wbh-svg-ok" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M20 6 9 17l-5-5"/></svg>
              <svg v-else-if="h.buildOk === false || h.signOk === false" class="wbh-svg-bad" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M18 6 6 18M6 6l12 12"/></svg>
              <span class="wbh-result-text">{{ h.result || '-' }}</span>
            </td>
            <td class="wbh-time">{{ h.time }}</td>
            <td><button class="wbh-del" :title="$t('VulnWasm.Action.DeleteRow')" @click.stop="emitRemove(i)">✕</button></td>
          </tr>
        </tbody>
      </table>
    </div>
    <!-- 点击表格行展示的构建/签名详情 -->
    <div v-if="activeHist" class="wbh-detail">
      <div class="wbh-detail-title">{{ $t('VulnWasm.Status.BuildDetail') }}</div>
      <div class="wbh-detail-grid">
        <span>UUID</span><code class="mono">{{ dash(activeHist.uuid) }}</code>
        <span>{{ $t('common.vulnName') }}</span><span>{{ dash(activeHist.name) }}</span>
        <template v-if="variant === 'vuln'">
          <span>{{ $t('common.level') }}</span><span>{{ dash(activeHist.level) }}</span>
          <span>{{ $t('VulnWasm.Field.Cve') }}</span><span>{{ dash(activeHist.cveId) }}</span>
          <span>{{ $t('common.author') }}</span><span>{{ dash(activeHist.author) }}</span>
          <span>{{ $t('common.confidence') }}</span><span>{{ activeHist.confidence === '' || activeHist.confidence == null ? '-' : activeHist.confidence }}</span>
          <span>{{ $t('VulnList.Field.VerifyStatus') }}</span><span>{{ dash(activeHist.verification) }}</span>
          <span>{{ $t('VulnWasm.Field.Fingerprint') }}</span><span>{{ dash(activeHist.fingerprint) }}</span>
          <span>{{ $t('common.vulnDesc') }}</span><span>{{ dash(activeHist.description) }}</span>
        </template>
        <template v-else>
          <span>{{ $t('PluginSrc.Field.Target') }}</span><span>{{ dash(activeHist.target) }}</span>
          <span>{{ $t('common.sourceLanguage') }}</span><span>{{ dash(activeHist.language) }}</span>
        </template>
        <span>{{ $t('VulnWasm.Status.BuildSuccess') }}</span>
        <span>
          <span v-if="activeHist.buildOk == null">-</span>
          <svg v-else-if="activeHist.buildOk" class="wbh-svg-ok" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M20 6 9 17l-5-5"/></svg>
          <svg v-else class="wbh-svg-bad" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M18 6 6 18M6 6l12 12"/></svg>
        </span>
        <span>{{ $t('VLP.Field.SignStatus') }}</span>
        <span>
          <span v-if="signOkText(activeHist)" class="wasm-sign-pill" :class="signOkClass(activeHist)">{{ signOkText(activeHist) }}</span>
          <span v-else>-</span>
        </span>
        <span>{{ $t('VulnWasm.Field.Result') }}</span><span>{{ dash(activeHist.result) }}</span>
        <span>{{ $t('common.time') }}</span><span>{{ dash(activeHist.time) }}</span>
      </div>
      <textarea v-if="activeHist.detail" readonly class="wasm-input wbh-detail-box">{{ activeHist.detail }}</textarea>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const props = withDefaults(defineProps<{
  historyList: any[]                 // 历史/签名记录（父组件维护：构建/签名结果 unshift、远程历史整体替换）
  variant?: 'vuln' | 'plugin'        // 列形态：vuln=POC 元数据全列；plugin=名称/目标/语言精简列
  mode?: 'query' | 'refresh'         // 查询行形态：UUID 查询（POC）/ 刷新按钮（插件）
  queryPlaceholder?: string          // 查询输入框占位文案（缺省用 VulnWasm.Ph.UuidHistory）
  queryResult?: string               // 查询/刷新结果提示行（父组件设置）
  queryResultErr?: boolean           // 结果提示行错误态
  emptyText?: string                 // 空表文案（缺省用 VulnWasm 通用文案）
  emptyHint?: string                 // 空表提示行
}>(), { variant: 'vuln', mode: 'query', queryResult: '', queryResultErr: false })
const emit = defineEmits<{ (e: 'query', uuid: string): void; (e: 'clear'): void; (e: 'remove', index: number): void }>()

const queryUuid = ref('')
const activeHist = ref<any>(null)

function emitQuery(): void {
  emit('query', queryUuid.value.trim())
}
// 模板内的 emit 用包装方法（护栏禁止模板行出现 emit(' 单引号写法的裸 t( 误报）
function emitRefresh(): void {
  emit('query', '')
}
function emitClear(): void {
  emit('clear')
}
function emitRemove(index: number): void {
  emit('remove', index)
}

// 表格空值显示为 "-"
function dash(v: any): string {
  return v === undefined || v === null || v === '' ? '-' : String(v)
}

// 签名状态**状态码**：签名记录按 signOk 判定；构建记录成功即已签名，失败未到签名步骤算未签名。
// 状态码 → 文案 / 状态码 → 样式类两条路径解耦，避免展示文案 key 化后英文环境样式失配。
function signOkState(h: any): string {
  if (h.type === '签名') return h.signOk == null ? '' : (h.signOk ? 'ok' : 'bad')
  return h.buildOk == null ? '' : (h.buildOk ? 'ok' : 'none')
}
function signOkText(h: any): string {
  const s = signOkState(h)
  return s === 'ok' ? t('VulnWasm.Status.SignSuccess')
      : s === 'bad' ? t('VulnWasm.Status.SignFailed')
          : s === 'none' ? t('VulnWasm.Status.UnsignedShort')
              : ''
}
function signOkClass(h: any): string {
  const s = signOkState(h)
  return s === 'ok' ? 'pill-ok' : s === 'bad' ? 'pill-bad' : s === 'none' ? 'pill-na' : ''
}
</script>

<style scoped>
.wbh-panel { margin-top: 4px; }
.wbh-query { display: flex; gap: 8px; margin: 8px 0; }
.wbh-query .wasm-input { flex: 1; }
.wbh-query-result { padding: 8px 10px; background: #f0fdf4; color: #166534; border-radius: 6px; font-size: 12px; margin-bottom: 8px; word-break: break-all; }
.wbh-query-result.err { background: #fef2f2; color: #991b1b; }
.wbh-table-wrap { max-height: 260px; overflow: auto; border: 1px solid #e2e8f0; border-radius: 6px; }
.wbh-table-wrap::-webkit-scrollbar { width: 6px; height: 6px; }
.wbh-table-wrap::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 3px; }
.wbh-table-wrap::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.wasm-history-table { width: 100%; border-collapse: collapse; font-size: 12px; white-space: nowrap; }
.wasm-history-table th { position: sticky; top: 0; background: #f8fafc; padding: 7px 8px; text-align: left; font-weight: 600; color: #334155; border-bottom: 1px solid #e2e8f0; z-index: 1; }
.wasm-history-table td { padding: 6px 8px; border-bottom: 1px solid #f1f5f9; color: #475569; max-width: 170px; overflow: hidden; text-overflow: ellipsis; }
.wasm-history-item { cursor: pointer; transition: background .1s; }
.wasm-history-item:hover { background: #f8fafc; }
.wasm-history-item.active { background: #eff6ff; }
.wbh-cell-ellipsis { max-width: 150px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wasm-history-type { display: inline-flex; align-items: center; gap: 4px; padding: 2px 8px; border-radius: 4px; background: #eef2ff; color: #4338ca; font-size: 11px; }
.wasm-history-type.t-sign { background: #f3e8ff; color: #7c3aed; }
.wasm-history-type.t-build { background: #eef2ff; color: #4338ca; }
.wasm-history-uuid { color: #2563eb; }
.wbh-target { padding: 2px 8px; border-radius: 4px; background: #f1f5f9; color: #475569; font-size: 11px; font-weight: 600; }
.wbh-result { color: #166534; display: inline-flex; align-items: center; gap: 4px; }
.wbh-result.err { color: #991b1b; }
.wbh-result-text { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: inline-block; vertical-align: middle; }
.wbh-time { color: #94a3b8; font-size: 11px; }
.wbh-svg-ok { color: #16a34a; vertical-align: middle; }
.wbh-svg-bad { color: #dc2626; vertical-align: middle; }
/* 签名状态胶囊三态：签名成功 / 签名失败 / 未签名 */
.wasm-sign-pill { display: inline-block; padding: 1px 8px; border-radius: 999px; font-size: 11px; font-weight: 600; }
.wasm-sign-pill.pill-ok { background: #dcfce7; color: #166534; }
.wasm-sign-pill.pill-bad { background: #fee2e2; color: #991b1b; }
.wasm-sign-pill.pill-na { background: #f1f5f9; color: #64748b; }
.wbh-na { color: #cbd5e1; }
.wbh-del { display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 20px; border-radius: 4px; color: #94a3b8; transition: all .15s; background: none; border: none; cursor: pointer; }
.wbh-del:hover { background: #fee2e2; color: #dc2626; }
.wbh-detail { margin-top: 10px; }
.wbh-detail-title { font-size: 12px; font-weight: 600; color: #334155; margin-bottom: 6px; }
.wbh-detail-grid { display: grid; grid-template-columns: 90px 1fr; gap: 4px 12px; font-size: 12px; color: #475569; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 6px; padding: 8px 10px; margin-bottom: 8px; }
.wbh-detail-grid span:nth-child(odd) { color: #94a3b8; }
.wbh-detail-box { resize: vertical; min-height: 120px; font-family: Consolas, monospace; font-size: 12px; color: #991b1b; background: #fef2f2; border-color: #fecaca; }
.wasm-history-level { padding: 1px 6px; border-radius: 4px; font-size: 10px; font-weight: 600; }
.wasm-history-level.lv-critical { background: #fee2e2; color: #991b1b; }
.wasm-history-level.lv-high { background: #fee2e2; color: #b91c1c; }
.wasm-history-level.lv-medium { background: #fef3c7; color: #92400e; }
.wasm-history-level.lv-low { background: #e0f2fe; color: #075985; }
/* 查询输入框与按钮（与 VulnWasmConfig 同款，scoped 内自持） */
.wasm-input { width: 100%; padding: 7px 9px; border: 1px solid #e2e8f0; border-radius: 6px; font-size: 12px; }
.wasm-btn { display: inline-flex; align-items: center; gap: 5px; padding: 6px 12px; border-radius: 6px; font-size: 12px; border: 1px solid #e2e8f0; background: #fff; color: #475569; cursor: pointer; }
.wasm-btn:hover { border-color: #2563eb; color: #2563eb; }
.wasm-btn-xs { padding: 3px 8px; font-size: 11px; }
.wasm-btn-upload { background: #2563eb; color: #fff; border-color: #2563eb; }
.wasm-btn-upload:hover { background: #1d4ed8; color: #fff; }
.wasm-btn-secondary { background: #fff; }
.mono { font-family: Consolas, monospace; }
.wasm-tree-empty { padding: 24px 12px; text-align: center; font-size: 12px; color: #94a3b8; line-height: 1.8; }
</style>
