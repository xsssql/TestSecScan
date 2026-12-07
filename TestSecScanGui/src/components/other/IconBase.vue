<!--
  文件名建议: IconBase.vue
  说明: 用于替换 FontAwesome (fas/far) 图标的轻量 SVG 图标组件，无任何外部依赖。
  使用方式: <IconBase name="eye" /> <IconBase name="eye-slash" />
  支持的 name: eye | eye-slash | info-circle | check-circle | exclamation-triangle
-->
<script setup lang="ts">
defineProps<{
  name: 'eye' | 'eye-slash' | 'info-circle' | 'check-circle' | 'exclamation-triangle'
  size?: number
}>()
</script>

<template>
  <svg
      v-if="name === 'eye'"
      :width="size || 13" :height="size || 13"
      viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
      class="icon-base">
    <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/>
    <circle cx="12" cy="12" r="3"/>
  </svg>

  <svg
      v-else-if="name === 'eye-slash'"
      :width="size || 13" :height="size || 13"
      viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
      class="icon-base">
    <path d="M17.94 17.94A10.94 10.94 0 0 1 12 20c-7 0-11-8-11-8a18.5 18.5 0 0 1 4.22-5.94M9.9 4.24A10.94 10.94 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/>
    <line x1="1" y1="1" x2="23" y2="23"/>
  </svg>

  <svg
      v-else-if="name === 'info-circle'"
      :width="size || 14" :height="size || 14"
      viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
      class="icon-base">
    <circle cx="12" cy="12" r="10"/>
    <line x1="12" y1="16" x2="12" y2="12"/>
    <line x1="12" y1="8" x2="12.01" y2="8"/>
  </svg>

  <svg
      v-else-if="name === 'check-circle'"
      :width="size || 14" :height="size || 14"
      viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
      class="icon-base">
    <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/>
    <polyline points="22 4 12 14.01 9 11.01"/>
  </svg>

  <svg
      v-else-if="name === 'exclamation-triangle'"
      :width="size || 14" :height="size || 14"
      viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
      class="icon-base">
    <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
    <line x1="12" y1="9" x2="12" y2="13"/>
    <line x1="12" y1="17" x2="12.01" y2="17"/>
  </svg>
</template>

<style scoped>
.icon-base {
  display: inline-block;
  vertical-align: middle;
  flex-shrink: 0;
}
</style>