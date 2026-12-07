<!--
  OnboardingGuide.vue —— 首次使用指引（2026-10-20）

  触发：App.vue 在启动画面淡出、主界面露出后检查 localStorage（见 js/utils/onboarding.ts），
        首次安装/首次启动自动弹一次；用户在任何一步点「跳过指引」也记为已看过。
  重看：「关于」弹窗底部的「使用指引」入口（AboutDialog emit open-guide → App 打开本组件）。

  交互：全屏蒙层 + 居中卡片；上一步/下一步/跳过；Esc 跳过；方向键翻步。
  文案全部走 GUI 语言包（cn/en），不得内联。
-->
<template>
  <teleport to="body">
    <transition name="ob-fade">
      <div v-if="visible" class="ob-overlay" @click.self="finish(true)">
        <div class="ob-card" role="dialog" aria-modal="true" aria-labelledby="ob-title">
          <!-- 顶部：标题 + 步骤序号 + 跳过 -->
          <div class="ob-head">
            <div>
              <div class="ob-kicker">{{ $t('Onboarding.Title') }}</div>
              <h3 id="ob-title" class="ob-step-title">{{ $t(step.titleKey) }}</h3>
            </div>
            <button type="button" class="ob-skip" @click="finish(true)">
              {{ $t('Onboarding.Skip') }}
            </button>
          </div>

          <!-- 进度条 -->
          <div class="ob-progress" role="progressbar"
               :aria-valuenow="index + 1" :aria-valuemin="1" :aria-valuemax="steps.length">
            <span v-for="(_, i) in steps" :key="i" class="ob-seg" :class="{ 'is-done': i <= index }"></span>
          </div>

          <!-- 正文 -->
          <div class="ob-body">
            <p class="ob-text">{{ $t(step.bodyKey) }}</p>

            <!-- 需要用户照抄的地址（代理端口）单独成块，并提供复制 -->
            <div v-if="step.code" class="ob-code-row">
              <code class="ob-code">{{ step.code }}</code>
              <button type="button" class="ob-copy" @click="copyCode">
                {{ copied ? $t('Onboarding.Copied') : $t('Onboarding.Copy') }}
              </button>
            </div>
          </div>

          <!-- 底部：进度文案 + 操作 -->
          <div class="ob-foot">
            <div class="ob-foot-left">
              <span class="ob-count">{{ $t('Onboarding.StepLabel', { current: index + 1, total: steps.length }) }}</span>
              <span class="ob-reopen">{{ $t('Onboarding.ReopenHint') }}</span>
            </div>
            <div class="ob-actions">
              <button v-if="index > 0" type="button" class="ob-btn ghost" @click="prev">
                {{ $t('Onboarding.Prev') }}
              </button>
              <button v-if="index < steps.length - 1" type="button" class="ob-btn primary" @click="next">
                {{ $t('Onboarding.Next') }}
              </button>
              <button v-else type="button" class="ob-btn primary" @click="finish(false)">
                {{ $t('Onboarding.Done') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </transition>
  </teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ (e: 'close'): void }>()

interface GuideStep {
  titleKey: string
  bodyKey: string
  /** 需要用户复制/照填的地址（目前只有浏览器代理地址） */
  code?: string
}

// 步骤顺序即用户实际操作顺序：启动监听 → 装根证书 → 浏览器代理 → 选 URL → 保存并开始 → 看结果
const steps: GuideStep[] = [
  { titleKey: 'Onboarding.Step1.Title', bodyKey: 'Onboarding.Step1.Body' },
  { titleKey: 'Onboarding.Step2.Title', bodyKey: 'Onboarding.Step2.Body' },
  {
    titleKey: 'Onboarding.Step3.Title',
    bodyKey: 'Onboarding.Step3.Body',
    code: 'http://127.0.0.1:8890',
  },
  { titleKey: 'Onboarding.Step4.Title', bodyKey: 'Onboarding.Step4.Body' },
  { titleKey: 'Onboarding.Step5.Title', bodyKey: 'Onboarding.Step5.Body' },
  { titleKey: 'Onboarding.Step6.Title', bodyKey: 'Onboarding.Step6.Body' },
  { titleKey: 'Onboarding.Step7.Title', bodyKey: 'Onboarding.Step7.Body' },
]

const index = ref(0)
const copied = ref(false)
const step = computed<GuideStep>(() => steps[Math.min(index.value, steps.length - 1)])

watch(
    () => props.visible,
    (v) => {
      if (!v) return
      index.value = 0
      copied.value = false
    },
)

function next(): void {
  if (index.value < steps.length - 1) {
    index.value += 1
    copied.value = false
  }
}

function prev(): void {
  if (index.value > 0) {
    index.value -= 1
    copied.value = false
  }
}

/** 完成或跳过都关闭；由 App 统一记录“已看过” */
function finish(_skipped: boolean): void {
  emit('close')
}

async function copyCode(): Promise<void> {
  if (!step.value.code) return
  try {
    await navigator.clipboard.writeText(step.value.code)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1500)
  } catch {
    /* 剪贴板不可用：保留文本让用户手动复制 */
  }
}

function onKeydown(e: KeyboardEvent): void {
  if (!props.visible) return
  if (e.key === 'Escape') {
    e.preventDefault()
    finish(true)
  } else if (e.key === 'ArrowRight') {
    e.preventDefault()
    next()
  } else if (e.key === 'ArrowLeft') {
    e.preventDefault()
    prev()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<style scoped>
.ob-overlay {
  position: fixed;
  inset: 0;
  z-index: 4000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(6, 12, 24, 0.68);
  backdrop-filter: blur(2px);
}

.ob-card {
  width: min(560px, 100%);
  max-height: calc(100vh - 48px);
  overflow: auto;
  padding: 20px 22px 18px;
  border-radius: 14px;
  border: 1px solid var(--tss-border, #e2e8f0);
  background: var(--tss-card, #ffffff);
  color: var(--tss-fg, #1f2937);
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.32);
}

.ob-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.ob-kicker {
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.08em;
  color: var(--tss-primary, #2563eb);
  text-transform: uppercase;
}

.ob-step-title {
  margin: 4px 0 0;
  font-size: 18px;
  line-height: 1.4;
}

.ob-skip {
  flex: none;
  border: 0;
  background: transparent;
  color: var(--tss-fg-dim, #64748b);
  font-size: 12px;
  cursor: pointer;
  padding: 4px 2px;
}

.ob-skip:hover {
  color: var(--tss-primary, #2563eb);
  text-decoration: underline;
}

.ob-progress {
  display: flex;
  gap: 6px;
  margin: 14px 0 16px;
}

.ob-seg {
  flex: 1;
  height: 4px;
  border-radius: 999px;
  background: var(--tss-border, #e2e8f0);
  transition: background 0.2s ease;
}

.ob-seg.is-done {
  background: var(--tss-primary, #2563eb);
}

.ob-body {
  min-height: 96px;
}

.ob-text {
  margin: 0;
  font-size: 14px;
  line-height: 1.75;
  color: var(--tss-fg, #1f2937);
}

.ob-code-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 14px;
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px solid var(--tss-border, #e2e8f0);
  background: var(--tss-code-bg, #f6f8fa);
}

.ob-code {
  flex: 1;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  color: var(--tss-fg, #1f2937);
  word-break: break-all;
}

.ob-copy {
  flex: none;
  padding: 4px 10px;
  border-radius: 6px;
  border: 1px solid var(--tss-border, #e2e8f0);
  background: var(--tss-panel, #ffffff);
  color: var(--tss-primary, #2563eb);
  font-size: 12px;
  cursor: pointer;
}

.ob-copy:hover {
  background: var(--tss-hover, #f3f4f6);
}

.ob-foot {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--tss-border, #e2e8f0);
}

.ob-foot-left {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.ob-count {
  font-size: 12px;
  font-weight: 600;
  color: var(--tss-fg-dim, #64748b);
}

.ob-reopen {
  font-size: 11px;
  color: var(--tss-fg-dim, #64748b);
}

.ob-actions {
  display: flex;
  gap: 8px;
  flex: none;
}

.ob-btn {
  padding: 7px 16px;
  border-radius: 8px;
  border: 1px solid transparent;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.ob-btn.ghost {
  border-color: var(--tss-border, #e2e8f0);
  background: transparent;
  color: var(--tss-fg, #1f2937);
}

.ob-btn.ghost:hover {
  background: var(--tss-hover, #f3f4f6);
}

.ob-btn.primary {
  background: var(--tss-primary, #2563eb);
  color: #ffffff;
}

.ob-btn.primary:hover {
  filter: brightness(1.08);
}

.ob-fade-enter-active,
.ob-fade-leave-active {
  transition: opacity 0.2s ease;
}

.ob-fade-enter-from,
.ob-fade-leave-to {
  opacity: 0;
}

@media (max-width: 560px) {
  .ob-head {
    gap: 8px;
  }
  .ob-foot {
    flex-direction: column;
    align-items: stretch;
  }
  .ob-actions {
    justify-content: flex-end;
  }
}
</style>
