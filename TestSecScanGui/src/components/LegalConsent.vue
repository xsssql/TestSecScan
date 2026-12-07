<!--
  LegalConsent.vue —— 首次启动合规同意层（2026-10-04 新增）

  用户需求（md/CLAUDE.md 3.452）：首次启动必须告知"禁止违反当地法律、禁止未授权
  渗透测试"，并取得《用户协议》《隐私政策》的同意后才能进入软件；不同意则退出。

  设计要点：
    - 全屏遮罩 + 无关闭按钮：不同意无法绕过进入主界面；
    - 法律合规警示框常驻（红色系，不可折叠）；
    - 两份协议全文内嵌（src/legal/legalTexts.ts），点链接打开 LegalDocViewer 查看；
    - 必须勾选同意才能点"同意并进入"；点"不同意并退出"先弹二次确认，确认后经
      主进程 app:quit 真退出（不能走 window:close——托盘常驻设计会把它变成隐藏）；
    - 同意记录经通用 setYaml 落盘 config.legal（版本化：协议版本更新 → App.vue
      依据 LEGAL_CONSENT_VERSION 比对重新弹出）。
-->
<template>
  <teleport to="body">
    <transition name="legal-fade">
      <div v-if="visible" class="lc-overlay">
        <div class="lc-card" role="dialog" aria-modal="true" aria-labelledby="lc-title">

          <!-- 品牌头部 -->
          <div class="lc-hero">
            <img class="lc-logo" :src="iconUrl" alt="TestSecScan" />
            <div>
              <div id="lc-title" class="lc-name">TestSecScan</div>
              <div class="lc-sub">{{ $t('Legal.Welcome') }}</div>
            </div>
            <span class="lc-ver">v{{ appVersion }}</span>
          </div>

          <!-- 更新提示（协议版本升级重弹时显示） -->
          <div v-if="isUpdate" class="lc-updated">{{ $t('Legal.UpdatedHint') }}</div>

          <!-- 法律合规警示（核心，常驻不可折叠） -->
          <div class="lc-warn">
            <div class="lc-warn-title">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z" />
                <line x1="12" y1="9" x2="12" y2="13" />
                <line x1="12" y1="17" x2="12.01" y2="17" />
              </svg>
              {{ $t('Legal.WarnTitle') }}
            </div>
            <p class="lc-warn-body">{{ $t('Legal.WarnBody') }}</p>
          </div>

          <!-- 协议阅读 + 勾选 -->
          <div class="lc-prompt">{{ $t('Legal.Prompt') }}</div>
          <label class="lc-agree-row">
            <input v-model="checked" type="checkbox" class="lc-checkbox" />
            <span>
              {{ $t('Legal.AgreePrefix') }}
              <a class="lc-doc-link" href="#" @click.prevent="openDoc('ua')">{{ $t('About.UserAgreement') }}</a>
              {{ $t('Legal.And') }}
              <a class="lc-doc-link" href="#" @click.prevent="openDoc('pp')">{{ $t('About.PrivacyPolicy') }}</a>
            </span>
          </label>
          <div v-if="showMustCheck" class="lc-must">{{ $t('Legal.MustCheck') }}</div>

          <!-- 按钮区 -->
          <div class="lc-actions" v-if="!declining">
            <button class="lc-btn decline" @click="declining = true">{{ $t('Legal.DeclineBtn') }}</button>
            <button class="lc-btn agree" :disabled="!checked" @click="agree">
              {{ $t('Legal.AgreeBtn') }}
            </button>
          </div>

          <!-- 不同意的二次确认 -->
          <div class="lc-actions decline-confirm" v-else>
            <div class="lc-decline-body">{{ $t('Legal.DeclineBody') }}</div>
            <div class="lc-btn-row">
              <button class="lc-btn decline" @click="declining = false">{{ $t('Legal.StayBtn') }}</button>
              <button class="lc-btn danger" @click="quit">{{ $t('Legal.ExitNowBtn') }}</button>
            </div>
          </div>
        </div>
      </div>
    </transition>

    <LegalDocViewer :visible="doc !== null" :doc="doc === 'ua' ? 'ua' : 'pp'" @close="doc = null" />
  </teleport>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import iconUrl from '@/img/icon2.png'
import { versionOf } from '@/components/js/utils/appVersions'
import { LEGAL_CONSENT_VERSION } from '@/legal/legalTexts'
import LegalDocViewer from './LegalDocViewer.vue'

const { t } = useI18n()

const props = defineProps<{
  visible: boolean
  /** true = 协议版本升级后的重弹（顶部显示更新提示） */
  isUpdate?: boolean
}>()
const emit = defineEmits<{ (e: 'agreed'): void }>()

/** GUI 版本（与 AboutDialog 同口径：appVersions；★ computed —— 版本表启动后异步覆盖成产物真实版本） */
const appVersion = computed(() => versionOf('gui'))

const checked = ref(false)
const showMustCheck = ref(false)
const declining = ref(false)
const doc = ref<'ua' | 'pp' | null>(null)

function openDoc(d: 'ua' | 'pp'): void {
  doc.value = d
}

async function agree(): Promise<void> {
  if (!checked.value) {
    showMustCheck.value = true
    return
  }
  // 同意记录版本化落盘（通用 setYaml 通道；键不存在则创建）
  await window.api?.setYaml('config.legal', {
    agreedVersion: LEGAL_CONSENT_VERSION,
    userAgreement: true,
    privacyPolicy: true,
    agreedAt: new Date().toISOString(),
  })
  emit('agreed')
}

/** 不同意 → 真退出（app:quit → app.quit() → before-quit → 三端随退） */
async function quit(): Promise<void> {
  try {
    await window.api?.appQuit()
  } catch (e) {
    console.error('[LegalConsent] 退出失败:', e)
  }
}
</script>

<style scoped>
.lc-overlay {
  position: fixed;
  inset: 0;
  z-index: 5000;
  /* 浅色半透明遮罩（2026-10-04 用户反馈：不要深色满屏底）——与主窗口底色 #f8f9fa 同系，
     毛玻璃透出底层界面，视觉上就是"应用上弹了个窗"，而不是一块黑屏 */
  background: rgba(248, 249, 250, 0.72);
  backdrop-filter: blur(7px);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow-y: auto;
  padding: 24px;
}
.lc-card {
  width: min(620px, 94vw);
  max-height: 92vh;
  overflow-y: auto;
  background: rgba(255, 255, 255, 0.98);
  border-radius: 16px;
  box-shadow: 0 24px 70px rgba(0, 0, 0, 0.5);
  padding: 26px 30px 22px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.lc-hero {
  display: flex;
  align-items: center;
  gap: 14px;
}
.lc-logo {
  width: 52px;
  height: 52px;
  border-radius: 12px;
  box-shadow: 0 6px 18px rgba(47, 107, 255, 0.25);
}
.lc-name {
  font-size: 21px;
  font-weight: 700;
  color: #16243d;
  letter-spacing: 0.5px;
}
.lc-sub {
  font-size: 13px;
  color: #66718a;
  margin-top: 2px;
}
.lc-ver {
  margin-left: auto;
  font-size: 12px;
  color: #66718a;
  background: #f0f3f9;
  border-radius: 10px;
  padding: 3px 10px;
}
.lc-updated {
  font-size: 12.5px;
  color: #8a5b00;
  background: #fff4d6;
  border: 1px solid #f5d982;
  border-radius: 8px;
  padding: 8px 12px;
}
.lc-warn {
  border: 1px solid #f2b8b5;
  background: linear-gradient(180deg, #fdf3f2, #fcecec);
  border-radius: 10px;
  padding: 12px 16px;
}
.lc-warn-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14.5px;
  font-weight: 700;
  color: #c0392b;
}
.lc-warn-title svg { width: 18px; height: 18px; }
.lc-warn-body {
  margin: 8px 0 0;
  font-size: 12.8px;
  line-height: 1.8;
  color: #7a3530;
  text-align: justify;
}
.lc-prompt {
  font-size: 13.5px;
  color: #33405a;
  font-weight: 600;
}
.lc-agree-row {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  font-size: 13.5px;
  color: #33405a;
  cursor: pointer;
  user-select: none;
  line-height: 1.7;
}
.lc-checkbox {
  width: 16px;
  height: 16px;
  margin-top: 3px;
  accent-color: #2f6bff;
  cursor: pointer;
}
.lc-doc-link {
  color: #2f6bff;
  font-weight: 600;
  text-decoration: none;
  border-bottom: 1px dashed rgba(47, 107, 255, 0.55);
}
.lc-doc-link:hover { color: #2559e0; }
.lc-must {
  font-size: 12.5px;
  color: #c0392b;
  background: #fdf1f0;
  border-radius: 6px;
  padding: 6px 10px;
}
.lc-actions {
  display: flex;
  gap: 12px;
  justify-content: flex-end;
  align-items: center;
  margin-top: 2px;
}
.lc-actions.decline-confirm {
  flex-direction: column;
  align-items: stretch;
  gap: 10px;
}
.lc-decline-body {
  font-size: 13px;
  color: #5a6478;
  background: #f4f6fa;
  border-radius: 8px;
  padding: 10px 14px;
  line-height: 1.7;
}
.lc-btn-row {
  display: flex;
  gap: 12px;
  justify-content: flex-end;
}
.lc-btn {
  min-width: 128px;
  padding: 10px 20px;
  font-size: 14px;
  border-radius: 9px;
  border: none;
  cursor: pointer;
  transition: background 0.15s ease, box-shadow 0.15s ease;
}
.lc-btn.agree {
  background: linear-gradient(135deg, #2f6bff, #4f8cff);
  color: #fff;
  box-shadow: 0 6px 16px rgba(47, 107, 255, 0.3);
}
.lc-btn.agree:hover { background: linear-gradient(135deg, #2559e0, #3f7bf0); }
.lc-btn.agree:disabled {
  background: #c3cddb;
  box-shadow: none;
  cursor: not-allowed;
}
.lc-btn.decline {
  background: #eef1f7;
  color: #5a6478;
}
.lc-btn.decline:hover { background: #e2e7f0; }
.lc-btn.danger {
  background: #e74c3c;
  color: #fff;
}
.lc-btn.danger:hover { background: #cf3f30; }

.legal-fade-enter-active,
.legal-fade-leave-active { transition: opacity 0.22s ease; }
.legal-fade-enter-from,
.legal-fade-leave-to { opacity: 0; }
</style>
