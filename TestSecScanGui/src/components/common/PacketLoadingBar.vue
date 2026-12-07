<!--
  文件名: common/PacketLoadingBar.vue
  功能: 高亮报文框（请求内容 / 响应内容）上方的极细装载提示条（2026-10-21 新增）。

  背景：Worker/主进程异步解码或大文本分块插入时，编辑器会先空白一段；此前只有
  「数据包重放」有大报文进度条，其它模块没有提示，用户无法区分「正在加载」还是
  「程序故障」。本组件由各报文框统一复用，保证外观与文案一致。

  用法：放进**定位容器**（position:relative）内，例如 .editor-wrapper / .bpv-pane：
      <PacketLoadingBar :loading="reqLoading" />
      <PacketLoadingBar :loading="resLoading" :progress="resProgress" />
  · progress 省略 / ≤0 → 不定长动画（解码阶段没有真实进度）；
  · progress 0~100 → 按比例显示（分块插入阶段）。
-->
<template>
  <div v-if="loading" class="pkt-loading" role="status" aria-live="polite">
    <div class="pkt-loading-track">
      <i v-if="pct === null" class="pkt-loading-indeterminate"></i>
      <i v-else :style="{ width: pct + '%' }"></i>
    </div>
    <span class="pkt-loading-text">{{ text || $t('common.packetLoading') }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  /** 是否正在加载 */
  loading?: boolean
  /** 0~100；省略或 ≤0 时显示不定长动画 */
  progress?: number | null
  /** 覆盖默认文案（默认 common.packetLoading「正在加载中…」） */
  text?: string
}>(), {
  loading: false,
  progress: null,
  text: '',
})

const pct = computed<number | null>(() => {
  const n = Number(props.progress)
  if (props.progress === null || props.progress === undefined) return null
  if (!Number.isFinite(n) || n <= 0) return null
  return Math.min(100, Math.max(0, Math.round(n)))
})
</script>

<style scoped>
/* 覆盖在报文框顶部：2px 细条 + 11px 文案；pointer-events:none 不挡编辑/选择 */
.pkt-loading {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  z-index: 8;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 22px;
  padding: 0 10px;
  background: rgba(248, 250, 252, 0.95);
  border-bottom: 1px solid #e9ecef;
  color: #475569;
  font-size: 11px;
  line-height: 1;
  pointer-events: none;
}

.pkt-loading-track {
  position: relative;
  flex: 1 1 auto;
  height: 2px;
  border-radius: 999px;
  background: #e2e8f0;
  overflow: hidden;
}

.pkt-loading-track i {
  display: block;
  height: 100%;
  background: linear-gradient(90deg, #4a80f0, #6366f1);
  border-radius: 999px;
  transition: width 0.12s linear;
}

.pkt-loading-track i.pkt-loading-indeterminate {
  width: 35%;
  animation: pkt-loading-slide 1.1s ease-in-out infinite;
}

@keyframes pkt-loading-slide {
  0% { transform: translateX(-120%); }
  100% { transform: translateX(320%); }
}

.pkt-loading-text {
  flex: 0 0 auto;
  white-space: nowrap;
}
</style>
