<!--
  LegalDocViewer.vue —— 《用户协议》《隐私政策》全文查看器（2026-10-04 新增）

  复用方：
    - LegalConsent.vue（首次启动合规同意层，点链接打开全文）
    - AboutDialog.vue（关于弹窗随时回看）

  文本来源：src/legal/legalTexts.ts（内嵌双语全文，与安装向导许可页同源的
  详细版）。全文按当前界面语言切换（currentLocale()），不写死中文。
-->
<template>
  <teleport to="body">
    <transition name="legal-fade">
      <div v-if="visible" class="ldv-overlay" @click.self="close">
        <div class="ldv-card" role="dialog" aria-modal="true">
          <div class="ldv-header">
            <h3 class="ldv-title">{{ title }}</h3>
            <span class="ldv-version">{{ $t('Legal.VersionLabel') }} v{{ docVersion }}</span>
            <button class="ldv-x" :title="$t('Legal.Close')" @click="close">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4">
                <line x1="18" y1="6" x2="6" y2="18" />
                <line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
          </div>
          <div class="ldv-body">
            <pre class="ldv-text">{{ text }}</pre>
          </div>
          <div class="ldv-footer">
            <button class="ldv-btn" @click="close">{{ $t('Legal.Close') }}</button>
          </div>
        </div>
      </div>
    </transition>
  </teleport>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { currentLocale } from '@/i18n'
import {
  USER_AGREEMENT_VERSION,
  PRIVACY_POLICY_VERSION,
  userAgreementText,
  privacyPolicyText,
  type LegalLang,
} from '@/legal/legalTexts'

const { t } = useI18n()

/** doc：'ua'=用户协议；'pp'=隐私政策 */
const props = defineProps<{ visible: boolean; doc: 'ua' | 'pp' }>()
const emit = defineEmits<{ (e: 'close'): void }>()

const lang = computed<LegalLang>(() => (currentLocale() === 'en' ? 'en' : 'zh'))
const text = computed(() =>
  props.doc === 'ua' ? userAgreementText(lang.value) : privacyPolicyText(lang.value),
)
const title = computed(() =>
  props.doc === 'ua' ? t('About.UserAgreement') : t('About.PrivacyPolicy'),
)
const docVersion = computed(() => (props.doc === 'ua' ? USER_AGREEMENT_VERSION : PRIVACY_POLICY_VERSION))

function close(): void {
  emit('close')
}
</script>

<style scoped>
.ldv-overlay {
  position: fixed;
  inset: 0;
  /* 必须高于 LegalConsent 同意层（z 5000）：首启点开全文时查看器浮在同意层之上，
     否则被拦住点不开（2026-10-04 用户实测反馈） */
  z-index: 6000;
  background: rgba(10, 16, 28, 0.62);
  backdrop-filter: blur(3px);
  display: flex;
  align-items: center;
  justify-content: center;
}
.ldv-card {
  width: min(860px, 92vw);
  height: min(82vh, 780px);
  display: flex;
  flex-direction: column;
  background: #fff;
  border-radius: 14px;
  box-shadow: 0 18px 50px rgba(0, 0, 0, 0.35);
  overflow: hidden;
}
.ldv-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 20px;
  border-bottom: 1px solid #eef1f6;
  background: linear-gradient(135deg, #101d33, #1b3a63);
  color: #fff;
}
.ldv-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  flex: 1;
}
.ldv-version {
  font-size: 12px;
  opacity: 0.85;
  background: rgba(255, 255, 255, 0.14);
  border-radius: 10px;
  padding: 2px 10px;
}
.ldv-x {
  width: 30px;
  height: 30px;
  border: none;
  background: transparent;
  color: #fff;
  cursor: pointer;
  border-radius: 8px;
  display: grid;
  place-items: center;
}
.ldv-x:hover { background: rgba(255, 255, 255, 0.15); }
.ldv-x svg { width: 18px; height: 18px; }
.ldv-body {
  flex: 1;
  overflow-y: auto;
  padding: 18px 26px;
  background: #fbfcfe;
}
.ldv-text {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: "Microsoft YaHei", "PingFang SC", system-ui, sans-serif;
  font-size: 13.5px;
  line-height: 1.85;
  color: #2b3648;
}
.ldv-footer {
  padding: 12px 20px;
  border-top: 1px solid #eef1f6;
  display: flex;
  justify-content: flex-end;
}
.ldv-btn {
  min-width: 96px;
  padding: 8px 18px;
  border: none;
  border-radius: 8px;
  background: #2f6bff;
  color: #fff;
  font-size: 14px;
  cursor: pointer;
}
.ldv-btn:hover { background: #2559e0; }

.legal-fade-enter-active,
.legal-fade-leave-active { transition: opacity 0.18s ease; }
.legal-fade-enter-from,
.legal-fade-leave-to { opacity: 0; }
</style>
