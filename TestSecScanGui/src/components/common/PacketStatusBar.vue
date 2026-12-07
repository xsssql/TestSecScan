<!--
  PacketStatusBar.vue —— 高亮数据包显示框的统一底部状态栏（2026-11-28）

  各报文详情视图（重放 / 扫描URL / WS / SSE / 拦截 / 爆破报文查看器 / Hook流量 /
  漏洞详情）底部统一展示：状态 / 耗时 / 响应大小 / 最后请求时间，
  外加 `extra` 插槽（编码胶囊等）与 `end` 插槽（右对齐扩展，如当前行 URL）。
  字段取不到就不渲染对应项（与重放状态栏口径一致，不留空的 "—" 占位）。

  视觉与 ReplayModule 的 .replay-statusbar 同款（细高、等宽字体、弱化灰）；
  `boxed` = 包一个圆角描边盒（扫描URL/WS/SSE 这类"面板内嵌"布局用），
  缺省为通栏样式（border-top 分隔，铺满父容器底部）。
-->
<template>
  <div class="pkt-statusbar" :class="{ 'pkt-statusbar-boxed': boxed }">
    <!-- 四项常显（2026-11-28 用户口径：状态/耗时/响应/最后请求必须始终可见）；
         数据暂缺时显示「—」占位，不留空白状态栏 -->
    <span class="ps-item">
      {{ $t('common.pktBarStatus') }}
      <b :class="hasStatus ? statusCls : 'ps-nil'">{{ statusLabel || '—' }}</b>
    </span>
    <span class="ps-item">
      {{ $t('common.pktBarElapsed') }} <b :class="{ 'ps-nil': !(elapsedMs != null && elapsedMs > 0) }">{{ elapsedMs != null && elapsedMs > 0 ? elapsedMs + 'ms' : '—' }}</b>
    </span>
    <span class="ps-item">
      {{ $t('common.pktBarResponse') }} <b :class="{ 'ps-nil': !(responseSize != null && responseSize > 0) }">{{ formatSize(responseSize) }}</b>
    </span>
    <!-- extra：本包本侧编码胶囊等左半区扩展项 -->
    <slot name="extra"></slot>
    <span class="ps-flex"></span>
    <span class="ps-item">
      {{ $t('common.pktBarLastReq') }} <b :class="{ 'ps-nil': !lastRequestAt }">{{ formatTime(lastRequestAt) }}</b>
    </span>
    <!-- end：右对齐扩展（如当前行 URL，需自适应宽度请让宿主给内容加 ps-url 类） -->
    <slot name="end"></slot>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps({
  /** HTTP 状态码（200/404…）或整段状态文本（"200 OK"） */
  status: { type: [Number, String] as any, default: null },
  /** 请求耗时（毫秒）；0/undefined 不显示 */
  elapsedMs: { type: Number as any, default: null },
  /** 响应字节数；0/undefined 不显示 */
  responseSize: { type: Number as any, default: null },
  /** 最后请求时间（Unix 毫秒时间戳 / Date / 已格式化字符串） */
  lastRequestAt: { type: [Number, String, Date] as any, default: null },
  /** true = 圆角描边盒样式（面板内嵌布局）；false = 通栏（border-top）样式 */
  boxed: { type: Boolean, default: false },
})

const hasStatus = computed(() => props.status !== null && props.status !== undefined && String(props.status) !== '')

const statusLabel = computed<string>(() => String(props.status ?? ''))

/** 状态码着色：2xx 绿 / 3xx 蓝 / 4xx 橙 / 5xx 红 / 其余灰（与任务列表状态胶囊同语义） */
const statusCls = computed<string>(() => {
  const code = parseInt(String(props.status ?? ''), 10)
  if (!Number.isFinite(code) || code <= 0) return ''
  if (code < 300) return 'ps-ok'
  if (code < 400) return 'ps-info'
  if (code < 500) return 'ps-warn'
  return 'ps-err'
})

function formatSize(n: number): string {
  if (!n || n <= 0) return '—'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

function formatTime(v: number | string | Date): string {
  if (v === null || v === undefined || v === '') return '—'
  try {
    const d = v instanceof Date ? v : (typeof v === 'number' ? new Date(v) : new Date(String(v)))
    if (Number.isNaN(d.getTime())) return String(v)
    return d.toLocaleString()
  } catch {
    return String(v)
  }
}
</script>

<style scoped>
.pkt-statusbar {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 3px 12px;
  background: #f8f9fa;
  border-top: 1px solid #e9ecef;
  font-size: 11px;
  color: #6c757d;
  flex-shrink: 0;
  min-height: 24px;
  font-family: 'JetBrains Mono', Consolas, monospace;
  user-select: none;
  overflow: hidden;
}
/* 盒式：面板内嵌布局（扫描URL / WS / SSE 编辑器下方） */
.pkt-statusbar-boxed {
  border: 1px solid #dee2e6;
  border-top: 1px solid #dee2e6;
  border-radius: 6px;
  margin-top: 4px;
  min-height: 22px;
}

.ps-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
  flex-shrink: 0;
}
.ps-item b { font-weight: 700; color: #343a40; }
.ps-ok   { color: #28a745 !important; }
.ps-info { color: #1e6fd9 !important; }
.ps-warn { color: #d48800 !important; }
.ps-err  { color: #dc3545 !important; }
/* 「—」占位：弱化，避免被误读成真实值 */
.ps-nil  { color: #adb5bd !important; font-weight: 400 !important; }
.ps-flex { flex: 1; min-width: 0; }
</style>

<style>
/* end 插槽里放「当前行 URL」的通用样式：各视图（扫描URL/WS/SSE/Hook）复用 .statusbar-url，
   放全局是因为插槽内容归宿主编译，样式必须不依赖各视图自己的 scoped 块。 */
.pkt-statusbar .statusbar-url {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 0 1 auto;
  min-width: 0;
}
/* extra 插槽里的「请求/响应」编码徽章组：同上，全局兜底（各视图 scoped 里也有同名规则） */
.pkt-statusbar .statusbar-charset {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
  flex-shrink: 0;
}
</style>
