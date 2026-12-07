<!-- src/components/AboutDialog.vue -->
<!--
  「关于」弹窗（2026-09-24 新增，用户需求）

  入口：原生菜单「关于 → 关于 TestSecScan」
       （electron/eleMain/Windowmanager.ts 发 'show-about' → preload onShowAbout → App.vue 打开本弹窗）

  展示内容（用户明确要求）：
    · 官方网址 https://www.xsssql.com
    · 各端版本号（控制器 / 扫描节点 / AiAgent / GUI）—— 取**产物真实版本**：
      启动时 refreshAppVersions() 从主进程取回（GUI=app.getVersion()，三端=包内 manifest.json），
      见 utils/appVersions.ts 与 electron/eleMain/components/appVersions.ts
    · 隐私政策 / 用户协议链接
    · 一段产品简介

  为什么做成**渲染层弹窗**而不是像「开源许可清单」那样的独立静态窗口：
    这里全是需要**跟随界面语言实时切换**的文案。独立静态页要维护第二份语言表
    （英文模式下漏翻就显示中文，见 AGENTS.md 四端语言包约定）；弹窗直接用 $t()，
    语言包一改就生效，且与主界面风格一致。
-->
<template>
  <teleport to="body">
    <transition name="about-fade">
      <div v-if="visible" class="about-overlay" @click.self="close">
        <div class="about-card" role="dialog" aria-modal="true" aria-labelledby="about-title">

          <!-- 渐变头部：产品名 + 简介 + 版本胶囊 + 关闭 -->
          <div class="about-hero">
            <img class="about-logo" :src="iconUrl" alt="TestSecScan" />
            <div class="about-hero-text">
              <div id="about-title" class="about-name">{{ $t('About.Title') }}</div>
              <div class="about-tagline">{{ $t('About.Tagline') }}</div>
            </div>
            <span v-if="guiVersion" class="about-hero-ver">v{{ guiVersion }}</span>
            <button class="about-x" :title="$t('About.Close')" @click="close">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4">
                <line x1="18" y1="6" x2="6" y2="18" />
                <line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
          </div>

          <!-- 正文 -->
          <div class="about-body">
            <!-- 简介 -->
            <section class="about-sec">
              <h4 class="about-sec-title">{{ $t('About.DescTitle') }}</h4>
              <p class="about-desc">{{ $t('About.Desc') }}</p>
            </section>

            <!-- 官方网址 -->
            <section class="about-sec">
              <h4 class="about-sec-title">{{ $t('About.OfficialSite') }}</h4>
              <a class="about-link" :href="OFFICIAL_SITE_URL" @click.prevent="openLink(OFFICIAL_SITE_URL)">
                <span>{{ OFFICIAL_SITE_URL }}</span>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                  <polyline points="15 3 21 3 21 9" />
                  <line x1="10" y1="14" x2="21" y2="3" />
                </svg>
              </a>
            </section>

            <!-- 各端版本号 -->
            <section class="about-sec">
              <h4 class="about-sec-title">{{ $t('About.VersionTitle') }}</h4>
              <ul class="about-vers">
                <li v-for="row in APP_VERSIONS" :key="row.id" class="about-ver-row">
                  <span class="about-ver-name">{{ $t(row.labelKey) }}</span>
                  <code class="about-ver-num">v{{ row.version }}</code>
                </li>
              </ul>
              <div v-if="uniform" class="about-ver-hint">{{ $t('About.UniformHint') }}</div>
            </section>
          </div>

          <!-- 页脚：协议链接 + 版权 + 关闭 -->
          <div class="about-footer">
            <div class="about-legal">
              <!-- 2026-10-04：协议从外链改为**内嵌全文查看器**（legalTexts.ts 为唯一事实来源，
                   与首启同意层同一份文本；外链站点尚无该页面，点了就是 404） -->
              <a class="about-link sm" href="#" @click.prevent="openDoc('pp')">
                {{ $t('About.PrivacyPolicy') }}
              </a>
              <span class="about-sep">·</span>
              <a class="about-link sm" href="#" @click.prevent="openDoc('ua')">
                {{ $t('About.UserAgreement') }}
              </a>
              <span class="about-sep">·</span>
              <!-- 2026-10-20：首次使用指引也可从「关于」重新打开（App 负责打开 OnboardingGuide） -->
              <a class="about-link sm" href="#" @click.prevent="emit('open-guide')">
                {{ $t('About.Guide') }}
              </a>
              <div class="about-copyright">{{ $t('About.Copyright', { year: currentYear }) }}</div>
            </div>
            <button class="about-btn" @click="close">{{ $t('About.Close') }}</button>
          </div>

        </div>
      </div>
    </transition>

    <LegalDocViewer :visible="doc !== null" :doc="doc === 'ua' ? 'ua' : 'pp'" @close="doc = null" />
  </teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import iconUrl from '@/img/icon2.png'
import {
  APP_VERSIONS,
  OFFICIAL_SITE_URL,
  versionOf,
  versionsAreUniform,
} from '@/components/js/utils/appVersions'
import LegalDocViewer from './LegalDocViewer.vue'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{
  (e: 'close'): void
  /** 打开「使用指引」（首次使用引导，2026-10-20） */
  (e: 'open-guide'): void
}>()

/** 当前查看的协议（null = 未打开；'ua'=用户协议 'pp'=隐私政策） */
const doc = ref<'ua' | 'pp' | null>(null)

function openDoc(d: 'ua' | 'pp'): void {
  doc.value = d
}

/** 头部胶囊里的 GUI 版本号。★ 必须是 computed：版本表由启动时的 IPC 回包**异步覆盖**
 *  （产物真实版本，见 refreshAppVersions），setup 期取快照会永远停在兜底值 1.0.0。 */
const guiVersion = computed(() => versionOf('gui'))
/** 各端版本是否一致：一致时给一句说明，避免读者以为漏了什么（同为 computed，随版本表更新） */
const uniform = computed(() => versionsAreUniform())
/** 版权年份取当前年，避免语言包里写死年份过期 */
const currentYear = computed<number>(() => new Date().getFullYear())

function close(): void {
  emit('close')
}

/**
 * 打开外部链接：必须走主进程（窗口是 file:// 上下文，直接跳转会替换掉整个应用界面）。
 * 主进程 open-external 处理器只放行 http/https，并做 URL 解析校验。
 */
async function openLink(url: string): Promise<void> {
  try {
    await window.api?.openExternal(url)
  } catch (e: any) {
    console.warn('[AboutDialog] 打开外部链接失败:', url, e?.message || e)
  }
}

/** Esc 关闭（弹窗没有焦点陷阱，用 document 级监听最省事） */
function onKeydown(ev: KeyboardEvent): void {
  if (props.visible && ev.key === 'Escape') close()
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onUnmounted(() => document.removeEventListener('keydown', onKeydown))
</script>

<style scoped>
.about-overlay {
  position: fixed;
  inset: 0;
  z-index: 10001;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.5);
  backdrop-filter: blur(3px);
}

.about-card {
  display: flex;
  flex-direction: column;
  width: 640px;
  max-width: 100%;
  max-height: 88vh;
  overflow: hidden;
  background: #ffffff;
  border-radius: 18px;
  box-shadow: 0 24px 60px rgba(15, 23, 42, 0.28), 0 4px 12px rgba(15, 23, 42, 0.1);
}

/* ── 头部渐变 ───────────────────────────────────────────── */
.about-hero {
  position: relative;
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 24px 26px 22px;
  color: #ffffff;
  background: linear-gradient(135deg, #1d4ed8 0%, #2563eb 48%, #0ea5e9 100%);
}

.about-logo {
  flex-shrink: 0;
  width: 56px;
  height: 56px;
  padding: 6px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.18);
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.25);
  object-fit: contain;
}

.about-hero-text { flex: 1; min-width: 0; }

.about-name {
  font-size: 20px;
  font-weight: 700;
  letter-spacing: 0.3px;
}

.about-tagline {
  margin-top: 4px;
  font-size: 12.5px;
  line-height: 1.5;
  opacity: 0.88;
}

.about-hero-ver {
  flex-shrink: 0;
  padding: 3px 11px;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.4px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.2);
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.32);
}

.about-x {
  position: absolute;
  top: 12px;
  right: 12px;
  width: 26px;
  height: 26px;
  padding: 5px;
  color: #ffffff;
  cursor: pointer;
  border: none;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.16);
  opacity: 0.85;
  transition: background 0.15s, opacity 0.15s;
}
.about-x:hover { background: rgba(255, 255, 255, 0.3); opacity: 1; }
.about-x svg { width: 100%; height: 100%; }

/* ── 正文 ──────────────────────────────────────────────── */
.about-body {
  flex: 1;
  overflow-y: auto;
  padding: 20px 26px 22px;
}

.about-sec + .about-sec { margin-top: 18px; }

.about-sec-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 9px;
  font-size: 13px;
  font-weight: 600;
  color: #1e40af;
}
.about-sec-title::before {
  content: '';
  width: 3px;
  height: 13px;
  border-radius: 2px;
  background: linear-gradient(180deg, #2563eb, #0ea5e9);
}

.about-desc {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.85;
  color: #475569;
  text-align: justify;
}

.about-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  color: #2563eb;
  text-decoration: none;
  cursor: pointer;
}
.about-link:hover { text-decoration: underline; }
.about-link svg { width: 14px; height: 14px; opacity: 0.75; }
.about-link.sm { font-size: 12.5px; }

.about-vers {
  display: grid;
  gap: 7px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.about-ver-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 14px;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  background: #f8fafc;
}

.about-ver-name { font-size: 13px; color: #334155; }

.about-ver-num {
  padding: 2px 10px;
  font-family: Consolas, Menlo, Monaco, monospace;
  font-size: 12.5px;
  font-weight: 600;
  color: #0f766e;
  border: 1px solid #a7f3d0;
  border-radius: 999px;
  background: #ecfdf5;
}

.about-ver-hint {
  margin-top: 8px;
  font-size: 12px;
  color: #94a3b8;
}

/* ── 页脚 ──────────────────────────────────────────────── */
.about-footer {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 26px 18px;
  border-top: 1px solid #eef2f7;
  background: #fbfdff;
}

.about-legal { min-width: 0; }

.about-sep {
  margin: 0 7px;
  color: #cbd5e1;
}

.about-copyright {
  margin-top: 7px;
  font-size: 11.5px;
  color: #94a3b8;
}

.about-btn {
  flex-shrink: 0;
  padding: 8px 22px;
  font-size: 13.5px;
  color: #ffffff;
  cursor: pointer;
  border: none;
  border-radius: 8px;
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  box-shadow: 0 4px 12px rgba(37, 99, 235, 0.28);
  transition: filter 0.15s, transform 0.1s;
}
.about-btn:hover { filter: brightness(1.08); }
.about-btn:active { transform: translateY(1px); }

/* ── 动画 ──────────────────────────────────────────────── */
.about-fade-enter-active { transition: opacity 0.18s ease; }
.about-fade-leave-active { transition: opacity 0.15s ease; }
.about-fade-enter-from,
.about-fade-leave-to { opacity: 0; }
.about-fade-enter-active .about-card { animation: about-pop 0.22s cubic-bezier(0.175, 0.885, 0.32, 1.275); }

@keyframes about-pop {
  from { opacity: 0; transform: scale(0.94) translateY(8px); }
  to { opacity: 1; transform: scale(1) translateY(0); }
}
</style>
