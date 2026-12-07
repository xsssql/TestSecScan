<!--
  EncodingImageModal.vue
  条码/二维码生成结果图片预览弹窗（支持保存图片到本地）
-->
<template>
  <Teleport to="body">
    <div v-if="visible" class="image-modal-overlay" @click.self="emit('close')">
      <div class="image-modal-box">
        <div class="image-modal-header">
          <span>{{ title }}</span>
          <button class="image-modal-close" :title="$t('common.close')" @click="emit('close')">✕</button>
        </div>
        <div class="image-modal-body">
          <img v-if="dataUrl" :src="dataUrl" class="image-modal-img" alt="生成的条码/二维码" />
          <div v-else class="image-modal-empty">暂无图片</div>
        </div>
        <div class="image-modal-footer">
          <button class="image-modal-btn image-modal-btn--primary" @click="emit('save')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
              <polyline points="17 21 17 13 7 13 7 21"/>
              <polyline points="7 3 7 8 15 8"/>
            </svg>
            保存图片
          </button>
          <button class="image-modal-btn" @click="emit('close')">{{ $t('common.close') }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
defineProps<{
  visible: boolean
  title: string
  dataUrl: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save'): void
}>()
</script>

<style scoped>
.image-modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.45);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 10000;
}

.image-modal-box {
  min-width: 360px;
  max-width: 640px;
  background: #ffffff;
  border-radius: 10px;
  overflow: hidden;
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.25);
}

.image-modal-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 14px;
  border-bottom: 1px solid #e5e7eb;
  font-size: 14px;
  font-weight: 600;
  color: #374151;
}

.image-modal-close {
  border: none;
  background: none;
  cursor: pointer;
  width: 16px;
  height: 16px;
  position: relative;
  color: #6b7280;
}

.image-modal-close::before,
.image-modal-close::after {
  content: "";
  position: absolute;
  width: 14px;
  height: 1.5px;
  background: currentColor;
  top: 7px;
  left: 1px;
}

.image-modal-close::before {
  transform: rotate(45deg);
}

.image-modal-close::after {
  transform: rotate(-45deg);
}

.image-modal-body {
  padding: 20px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #f8fafc;
  min-height: 180px;
}

.image-modal-img {
  max-width: 100%;
  max-height: 60vh;
  image-rendering: pixelated;
}

.image-modal-empty {
  color: #9ca3af;
  font-size: 13px;
}

.image-modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px 14px;
  border-top: 1px solid #e5e7eb;
}

.image-modal-btn {
  height: 30px;
  padding: 0 14px;
  border-radius: 6px;
  border: 1px solid #d1d5db;
  background: #ffffff;
  color: #374151;
  cursor: pointer;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}

.image-modal-btn:hover {
  background: #f3f4f6;
}

.image-modal-btn--primary {
  border-color: #3b82f6;
  color: #3b82f6;
}

.menu-icon {
  width: 14px;
  height: 14px;
}
</style>
