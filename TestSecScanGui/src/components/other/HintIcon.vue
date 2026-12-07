<!--
  文件路径 ./components/other/HintIcon.vue
  统一的「ⓘ 提示」图标 + 悬浮气泡 —— 2026-09-19 新增；2026-09-27 起气泡核心抽到
  TipBubble.vue（公共组件，任意触发元素可用），本组件改为「图标 + TipBubble」的薄封装，
  对外 props/插槽/用法保持不变（设置页等 10+ 处既有用法零改动）。

  为什么当初要有这个组件（历史记录）：
    设置页原先用 `<small :title="…">ⓘ</small>`：字符 ⓘ 字形不齐；原生 title 长段落
    显示极慢且单行截断；图标被 overflow:hidden 裁掉时提示完全不可见。
  现由 TipBubble 承担：Teleport 到 body 的 fixed 气泡、方向翻转/视口夹紧、
  键盘可达（Tab 聚焦 + Esc 关闭）、aria-label。

  用法（注意：HTML 注释里不能再写注释标记，否则会提前闭合）：
    默认图标          HintIcon text=$t('ScanSetting.Hint.EngineMode')
    改气泡方向        HintIcon text=… placement="right"
    自定义触发内容    HintIcon text=…  内嵌 span.mode-pill 等任意内容
-->
<script setup lang="ts">
import IconBase from '@/components/other/IconBase.vue'
import TipBubble from '@/components/other/TipBubble.vue'

withDefaults(defineProps<{
  /** 气泡内容（调用方传**已翻译**的文案；本组件不碰 i18n） */
  text: string
  /** 气泡相对触发元素的方向 */
  placement?: 'top' | 'bottom' | 'left' | 'right'
  /** 默认图标尺寸（仅在使用内置图标时生效） */
  size?: number
}>(), {
  placement: 'top',
  size: 14,
})
</script>

<template>
  <TipBubble :content="text" :placement="placement">
    <span class="hint-icon-wrap"><slot><IconBase name="info-circle" :size="size"/></slot></span>
  </TipBubble>
</template>

<style scoped>
/* 图标形态外观（原 .hint-trigger--icon）：圆形 hover 反馈；TipBubble 只负责气泡与定位 */
.hint-icon-wrap {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: #9aa3ad;
  border-radius: 50%;
  transition: color .15s ease, background-color .15s ease;
}

.tip-bubble-trigger:hover .hint-icon-wrap,
.tip-bubble-trigger:focus-visible .hint-icon-wrap {
  color: #409eff;
  background: #409eff1a;
}
</style>
