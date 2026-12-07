<!-- src/components/UpdatePrompt.vue -->
<!--
  「发现新版本」提醒弹窗（2026-09-25 新增）

  什么时候弹：**后台**检查（启动延迟检查 / 定时检查）发现新版本时。
  为什么手动检查不弹：手动检查的结果已经画在「软件升级」面板上（tab 15），
  再弹一个同样的弹窗是重复信息。主进程的 `check-result` 事件带 `manual` 标志用于区分
  （见 electron/eleMain/update/updater.ts 的 UpdateEvent 定义）。

  为什么这个弹窗**不做下载与安装**：
    ① 进度展示需要常驻（用户可能切走页面），面板比弹窗合适；
    ② 一旦开始升级，应用会在十几秒内自动退出，弹窗会跟着一起消失——
       把"下载进度 + 失败原因"放在一个会自己消失的容器里，是最容易让用户以为"什么都没发生"的做法。
    故弹窗只做两件事：告知 + 把用户带到面板。真正的升级动作由面板执行
    （「立即升级」→ App.vue 调 UpdateCenter.startUpgrade()）。
-->
<template>
  <teleport to="body">
    <transition name="up-fade">
      <div v-if="visible" class="up-overlay" @click.self="later">
        <div class="up-card" role="dialog" aria-modal="true" aria-labelledby="up-title">

          <div class="up-hero">
            <div class="up-hero-icon">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2">
                <path d="M12 19V5" />
                <polyline points="5 12 12 5 19 12" />
              </svg>
            </div>
            <div class="up-hero-text">
              <div id="up-title" class="up-name">{{ $t('Update.Page.NewVersion') }}</div>
              <div class="up-pair">
                {{ $t('Update.Dialog.VersionPair', { from: self?.version || '?', to: pkg?.version || '?' }) }}
              </div>
            </div>
            <span v-if="pkg?.mandatory" class="up-force">{{ $t('Update.Page.MandatoryBadge') }}</span>
            <button class="up-x" :title="$t('Update.Page.Close')" @click="later">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4">
                <line x1="18" y1="6" x2="6" y2="18" />
                <line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
          </div>

          <div class="up-body">
            <div class="up-meta">
              <span>{{ $t('Update.Dialog.Size') }}：{{ formatBytes(pkg?.size) }}</span>
              <span v-if="pkg?.releasedAt">
                {{ $t('Update.Page.ReleasedAt') }}：{{ formatTime(pkg.releasedAt) }}
              </span>
            </div>

            <!-- 自动下载开启时，本弹窗只在包下载完成后才出现；明确写出来，用户不必担心点了还要等 -->
            <div v-if="result?.downloaded" class="up-ready">{{ $t('Update.Page.DownloadReady') }}</div>

            <!-- 强制升级：明确区分"你可以稍后"与"你必须升"，避免用户以为是普通提示 -->
            <div v-if="pkg?.mandatory" class="up-force-hint">{{ $t('Update.Dialog.Mandatory') }}</div>

            <div v-if="pkg?.notes" class="up-notes">
              <div class="up-notes-title">{{ $t('Update.Dialog.Notes') }}</div>
              <pre class="up-notes-body">{{ pkg.notes }}</pre>
            </div>

            <div v-if="result?.firstTrust" class="up-trust">
              {{ $t('Update.Page.TrustFirst', { fingerprint: result.keyHash || '' }) }}
            </div>
          </div>

          <div class="up-footer">
            <button
              v-if="!pkg?.mandatory"
              class="up-btn up-btn-ghost"
              @click="skip"
            >
              {{ $t('Update.Dialog.Skip') }}
            </button>
            <div class="up-spacer"></div>
            <button v-if="!pkg?.mandatory" class="up-btn up-btn-ghost" @click="later">
              {{ $t('Update.Dialog.Later') }}
            </button>
            <button class="up-btn up-btn-primary" @click="goInstall">
              {{ $t('Update.Dialog.Now') }}
            </button>
          </div>

        </div>
      </div>
    </transition>
  </teleport>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ visible: boolean; result: any }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'install'): void }>()

const pkg = computed<any>(() => props.result?.remote || null)
const self = computed<any>(() => props.result?.self || null)

/** 字节数人性化（与 UpdateCenter.vue 同口径，避免两处显示不一致） */
function formatBytes(n: number): string {
  const v = Number(n) || 0
  if (v <= 0) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let x = v
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return (i === 0 ? String(x) : x.toFixed(x >= 100 ? 0 : 1)) + ' ' + units[i]
}

function formatTime(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const p = (n: number): string => (n < 10 ? '0' + n : String(n))
  return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) +
    ' ' + p(d.getHours()) + ':' + p(d.getMinutes())
}

function later(): void {
  emit('close')
}

/** 跳过此版本：只写配置，不做其他动作；强制升级时按钮本来就不显示 */
async function skip(): Promise<void> {
  const v = pkg.value?.version
  if (v) {
    try {
      await window.api?.updateSkipVersion(v)
    } catch (e: any) {
      // 写配置失败不阻断关闭：用户点"跳过"的意图是"别再烦我"
      console.warn('[UpdatePrompt] 记录跳过版本失败:', e?.message || e)
    }
  }
  emit('close')
}

/** 去面板执行升级（下载+应用的进度与失败原因都在面板里展示） */
function goInstall(): void {
  emit('install')
  emit('close')
}
</script>

<style scoped>
.up-overlay {
  position: fixed;
  inset: 0;
  z-index: 10002;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.5);
  backdrop-filter: blur(3px);
}

.up-card {
  display: flex;
  flex-direction: column;
  width: 560px;
  max-width: 100%;
  max-height: 84vh;
  overflow: hidden;
  background: #ffffff;
  border-radius: 16px;
  box-shadow: 0 24px 60px rgba(15, 23, 42, 0.28), 0 4px 12px rgba(15, 23, 42, 0.1);
}

/* ── 头部 ─────────────────────────────────────────────────── */
.up-hero {
  position: relative;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 20px 24px 18px;
  color: #ffffff;
  background: linear-gradient(135deg, #16a34a 0%, #0d9488 55%, #0891b2 100%);
}

.up-hero-icon {
  flex-shrink: 0;
  width: 40px;
  height: 40px;
  padding: 8px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.2);
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.28);
}
.up-hero-icon svg { width: 100%; height: 100%; }

.up-hero-text { flex: 1; min-width: 0; }

.up-name { font-size: 17px; font-weight: 700; letter-spacing: 0.3px; }

.up-pair {
  margin-top: 4px;
  font-family: Consolas, Menlo, Monaco, monospace;
  font-size: 13px;
  opacity: 0.92;
}

.up-force {
  flex-shrink: 0;
  padding: 3px 10px;
  font-size: 11.5px;
  font-weight: 600;
  border-radius: 999px;
  background: #fee2e2;
  color: #991b1b;
}

.up-x {
  position: absolute;
  top: 10px;
  right: 10px;
  width: 24px;
  height: 24px;
  padding: 5px;
  color: #ffffff;
  cursor: pointer;
  border: none;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.16);
  opacity: 0.85;
  transition: background 0.15s, opacity 0.15s;
}
.up-x:hover { background: rgba(255, 255, 255, 0.3); opacity: 1; }
.up-x svg { width: 100%; height: 100%; }

/* ── 正文 ─────────────────────────────────────────────────── */
.up-body {
  flex: 1;
  overflow-y: auto;
  padding: 16px 24px 18px;
}

.up-meta {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
  font-size: 12.5px;
  color: #64748b;
}

.up-ready {
  margin-top: 10px;
  padding: 7px 11px;
  font-size: 12.5px;
  color: #15803d;
  border: 1px solid #86efac;
  border-radius: 6px;
  background: #ecfdf5;
}

.up-force-hint {
  margin-top: 10px;
  padding: 7px 11px;
  font-size: 12.5px;
  color: #92400e;
  border: 1px solid #fcd34d;
  border-radius: 6px;
  background: #fffbeb;
}

.up-notes { margin-top: 12px; }
.up-notes-title { margin-bottom: 5px; font-size: 12.5px; font-weight: 600; color: #334155; }
.up-notes-body {
  max-height: 170px;
  margin: 0;
  padding: 9px 11px;
  overflow-y: auto;
  font-family: inherit;
  font-size: 12.5px;
  line-height: 1.7;
  color: #475569;
  white-space: pre-wrap;
  word-break: break-word;
  border: 1px solid #eef2f7;
  border-radius: 6px;
  background: #f8fafc;
}

.up-trust {
  margin-top: 11px;
  padding: 7px 11px;
  font-size: 12px;
  color: #92400e;
  border: 1px solid #fcd34d;
  border-radius: 6px;
  background: #fffbeb;
}

/* ── 页脚 ─────────────────────────────────────────────────── */
.up-footer {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 24px 16px;
  border-top: 1px solid #eef2f7;
  background: #fbfdff;
}

.up-spacer { flex: 1; }

.up-btn {
  padding: 8px 20px;
  font-size: 13.5px;
  cursor: pointer;
  border: none;
  border-radius: 8px;
  transition: filter 0.15s, transform 0.1s;
}
.up-btn:active { transform: translateY(1px); }

.up-btn-primary {
  color: #ffffff;
  background: linear-gradient(135deg, #16a34a, #0d9488);
  box-shadow: 0 4px 12px rgba(13, 148, 136, 0.26);
}
.up-btn-primary:hover { filter: brightness(1.08); }

.up-btn-ghost {
  color: #475569;
  background: #eef2f7;
}
.up-btn-ghost:hover { background: #e2e8f0; }

/* ── 动画 ─────────────────────────────────────────────────── */
.up-fade-enter-active { transition: opacity 0.18s ease; }
.up-fade-leave-active { transition: opacity 0.15s ease; }
.up-fade-enter-from,
.up-fade-leave-to { opacity: 0; }
.up-fade-enter-active .up-card { animation: up-pop 0.22s cubic-bezier(0.175, 0.885, 0.32, 1.275); }

@keyframes up-pop {
  from { opacity: 0; transform: scale(0.94) translateY(8px); }
  to { opacity: 1; transform: scale(1) translateY(0); }
}
</style>
