<!--
  BootSplash.vue —— 启动进度画面（2026-10-04 新增）

  用户需求（md/CLAUDE.md 3.452）：GUI 启动时有"好看的进度条"，且进度反映真实初始化：
    - 数据源 = 三端守护的真实状态广播（components:status）+ 首次拉取 runMode；
    - 进度/阶段映射在 src/components/js/utils/bootProgress.ts（纯函数，有单测）；
    - 兜底：12 秒超时强制完成（绝不把用户卡在启动画面）；
    - 单机模式依次推进 控制器 → 扫描节点 → AiAgent；分布式模式直接进入
      "连接远程控制器"阶段；有组件 failed 时以 FailHint 阶段提示去设置页看详情。

  App.vue 在 done 事件后才揭示主界面（合规同意层在其上，优先级更高）。
-->
<template>
  <transition name="splash-fade">
    <div v-if="active" class="bs-root">
      <!-- 窗口控制（2026-10-04 用户需求：加载期间也要有退出的出口；2026-10-08 补最小化）：
           关闭 = 真退出；最小化 = 走 TitleBar 同一条通道（window:minimize，行为是按既有
           约定"最小化到系统托盘"，可从托盘恢复）。两个按钮都在**启动画面**上，因为主窗口
           此时才刚显示、自绘标题栏还没被用户看到。 -->
      <div class="bs-ctls">
        <button class="bs-ctl" :title="$t('TitleBar.Minimize')" :aria-label="$t('TitleBar.Minimize')" @click="minimize">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2">
            <line x1="5" y1="12" x2="19" y2="12" />
          </svg>
        </button>
        <button class="bs-ctl is-quit" :title="$t('common.close')" :aria-label="$t('common.close')" @click="quit">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
      <div ref="cardEl" class="bs-card">
        <img class="bs-logo" :src="iconUrl" alt="TestSecScan" />
        <div class="bs-name">TestSecScan</div>
        <div class="bs-sub">{{ $t('About.Tagline') }}</div>

        <!-- 进度条：渐变 + 流光 -->
        <div class="bs-bar">
          <div class="bs-bar-fill" :style="{ width: percent + '%' }">
            <div class="bs-bar-shine"></div>
          </div>
        </div>

        <div class="bs-row">
          <span class="bs-stage">{{ stageText }}</span>
          <span class="bs-percent">{{ percent }}%</span>
        </div>

        <!-- 调试模式提示（2026-10-08）：三端是**用户显式要求不跑**的，不是失败，
             要说清楚原因，否则看到"三个组件都没起来"只会以为坏了 -->
        <div v-if="debugSkip" class="bs-debug">{{ $t('Boot.DebugNotice') }}</div>

        <!-- 失败原因实时展示（2026-10-04 用户需求）：组件守护每轮状态广播里带 lastError/detail，
             有失败就逐条列出，用户当场知道"谁因为什么失败了"，不用翻日志 -->
        <div v-for="f in failures" :key="f.name" class="bs-fail">
          <span class="bs-fail-name">{{ $t('Components.Name.' + f.name) }}</span>
          <span class="bs-fail-reason">{{ $t('Components.Reason.' + f.reason) }}</span>
          <span v-if="f.detail" class="bs-fail-detail" :title="f.detail">{{ f.detail }}</span>
        </div>

        <div class="bs-footer">
          <span>{{ $t('Boot.Version') }} {{ appVersion }}</span>
          <span class="bs-dot">·</span>
          <span>{{ $t('Boot.Loading') }}</span>
        </div>
      </div>
    </div>
  </transition>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import iconUrl from '@/img/icon2.png'
import { versionOf } from '@/components/js/utils/appVersions'
import {
  computeBootProgress,
  isSettledState,
  type BootStage,
} from '@/components/js/utils/bootProgress'

const { t } = useI18n()

const props = defineProps<{ active: boolean }>()
const emit = defineEmits<{ (e: 'done'): void }>()

/** GUI 版本号。★ 必须 computed：版本表在启动后被 IPC 回包异步覆盖成产物真实版本 */
const appVersion = computed(() => versionOf('gui'))

const percent = ref(0)
const stage = ref<BootStage>('Window')
const finished = ref(false)
/** 快照里读到的运行模式（状态广播回调复用，避免分布式被误推进三端阶段） */
const runMode = ref<string | undefined>(undefined)
/** 调试模式（启动参数 --debug / --no-components）：主进程不拉起三端 ⇒ 本画面快速收尾 */
const debugSkip = ref(false)
/** 实时失败清单（组件名 + 失败原因 + 诊断摘录），来自守护状态广播 */
interface BootFailure { name: string; reason: string; detail: string }
const failures = ref<BootFailure[]>([])

/** 卡片根元素：ResizeObserver 盯着它，把实测高度回传主进程（窗口等高，见文件末 .bs-root 注释） */
const cardEl = ref<HTMLElement | null>(null)

function collectFailures(statuses: any[]): void {
  failures.value = (statuses || [])
    .filter((s) => s && (s.state === 'failed' || s.lastError))
    .map((s) => ({ name: String(s.name), reason: String(s.lastError || 'crashed'), detail: String(s.detail || '') }))
}

/** 阶段 → 文案键（Boot.Stage<Stage>） */
const stageText = computed(() => t(`Boot.Stage${stage.value}`))

/** 最短展示时长（避免"闪一下就过"，也保证品牌露出） */
const MIN_SHOW_MS = 1400
/** 兜底超时：任何事件异常都不允许把用户卡在启动画面 */
const TIMEOUT_MS = 12000

// ── 生命周期：跟着 active 走，而不是组件挂载（2026-10-04 修复）──────────────
// 组件随 App.vue 常驻挂载；此前计时器/订阅在 onMounted 就启动，首启同意层停留
// 超过 12s 时兜底"提前发射"done（画面还没显示，事件被吞）→ 同意后画面永远停在
// 100% 且 appReady 再也发不出（TCP 永远重连）。改为 active 变 true 才开始计时。

let startedAt = 0
let doneTimer: ReturnType<typeof setTimeout> | null = null
let timeoutTimer: ReturnType<typeof setTimeout> | null = null
let distTimer: ReturnType<typeof setTimeout> | null = null
let offStatus: (() => void) | null = null
let running = false

function clearTimers(): void {
  for (const t of [doneTimer, timeoutTimer, distTimer]) if (t) clearTimeout(t)
  doneTimer = timeoutTimer = distTimer = null
}

function cleanup(): void {
  clearTimers()
  stopSizeWatch()
  if (offStatus) {
    offStatus()
    offStatus = null
  }
  running = false
}

// ── 窗口高度自适应（2026-10-08 二次修正，用户反馈"失败行撑高卡片后出现纵向滚动条"）──────
// 卡片高度是**内容驱动**的：控制器/扫描节点/AiAgent 缺失各占一行、还有调试模式提示，
// 换语言后文案长短也会改它。窗口写死高度必然在某种组合下溢出 ⇒ 纵向滚动条；而滚动条还要
// 吃掉十几像素宽度，横向留白随之变大（用户看到的"左右各 36px"正是这么来的）。
// 故：ResizeObserver 盯着卡片，实测高度回传主进程，由它把窗口调成等高。
// 只回传**高度**：宽度是常量（= 卡片宽），回传宽度会在"滚动条占宽"时形成收窄反馈环。
let sizeObserver: ResizeObserver | null = null
let lastReportedHeight = 0

/** 实测卡片高度回传主进程（同值不重发，避免无谓的窗口 setSize 与抖动） */
function reportBootHeight(): void {
  const el = cardEl.value
  if (!el) return
  // ★ 补上"窗口外框高度 − 视口高度"的差值（无边框窗口通常是 0；带隐形缩放边框时是几 px）。
  //   主进程 setSize 用的是**窗口**高度，这里量的是**卡片**高度，差这一截会让视口恰好矮几像素
  //   ⇒ 稳定出现一条纵向滚动条（滚动条又会吃掉十几 px 宽、把横向留白拉大，回到用户报的现象）。
  //   该差值不随窗口尺寸变化，故加回去一次即可收敛。上限 24px：防止异常环境下 outerHeight
  //   取值离谱导致窗口被撑出一大片空白。
  const frame = Math.min(24, Math.max(0, Math.round((window.outerHeight || 0) - (window.innerHeight || 0))))
  const h = Math.ceil(el.getBoundingClientRect().height) + frame
  if (h <= 0 || h === lastReportedHeight) return
  lastReportedHeight = h
  try {
    window.api?.windowBootHeight?.(h)
  } catch (e) {
    console.error('[BootSplash] 上报窗口高度失败:', e)
  }
}

function startSizeWatch(): void {
  // 兜底：拿不到 ResizeObserver 的极旧运行时也至少报一次实测值（不阻塞启动）
  if (typeof ResizeObserver === 'undefined' || !cardEl.value) {
    reportBootHeight()
    return
  }
  sizeObserver = new ResizeObserver(() => reportBootHeight())
  sizeObserver.observe(cardEl.value)
  reportBootHeight()
}

function stopSizeWatch(): void {
  if (sizeObserver) {
    sizeObserver.disconnect()
    sizeObserver = null
  }
  lastReportedHeight = 0
}

/** 退出按钮：真退出（app.quit() → before-quit → 单机广播节点退出/强杀兜底） */
function quit(): void {
  try {
    void window.api?.appQuit?.()
  } catch (e) {
    console.error('[BootSplash] 退出失败:', e)
  }
}

/** 最小化按钮：复用自绘标题栏那条通道（window:minimize → 按既有约定最小化到系统托盘）。
 *  加载期间窗口刚显示、标题栏还没被用户看到，所以这里也必须有入口。 */
function minimize(): void {
  try {
    window.api?.windowMinimize?.()
  } catch (e) {
    console.error('[BootSplash] 最小化失败:', e)
  }
}

function settle(finalStage: BootStage = 'Ready'): void {
  if (finished.value || !running) return
  const elapsed = Date.now() - startedAt
  const wait = Math.max(0, MIN_SHOW_MS - elapsed)
  percent.value = 100
  stage.value = finalStage
  doneTimer = setTimeout(() => {
    finished.value = true
    emit('done')
  }, wait)
}

function applyProgress(next: { percent: number; stage: BootStage; done: boolean }): void {
  // 只前进不回退（状态广播乱序也不闪条）
  if (next.percent >= percent.value) {
    percent.value = next.percent
    stage.value = next.stage
  }
}

function begin(): void {
  if (running) return
  running = true
  percent.value = 0
  stage.value = 'Window'
  finished.value = false
  runMode.value = undefined
  startedAt = Date.now()
  timeoutTimer = setTimeout(settle, TIMEOUT_MS)

  // 高度自适应：卡片此刻可能刚 v-if 出来（watch 默认在组件重渲染**之前**执行），
  // 故下一帧再量；量到就立刻回传，主进程用它设定窗口高度（此时窗口通常还没显示，不会闪）
  void nextTick(() => startSizeWatch())

  // 先拉一次全量快照（可能错过启动早期的广播；快照里带 runMode）
  void (async () => {
    try {
      const snap = await window.api?.componentsGetStatus?.()
      if (!running || finished.value) return
      runMode.value = snap?.runMode
      collectFailures(snap?.components || [])
      // 调试模式（2026-10-08）：主进程**根本没拉起**三端 ⇒ 永远等不到状态迁移，
      // 必须就地收尾。没有这条分支的话会一路等到 12s 兜底超时，用户白等一场。
      if (snap?.skipComponents) {
        debugSkip.value = true
        stage.value = 'Debug'
        percent.value = 90
        distTimer = setTimeout(() => settle('Debug'), 900)
        return
      }
      const releaseOk = !snap?.release || snap.release.outcome !== 'error'
      applyProgress(computeBootProgress(snap?.components || [], snap?.runMode, releaseOk))
      if (snap?.runMode === 'distributed') {
        // 分布式：无三端阶段，短暂停留后完成
        distTimer = setTimeout(settle, 900)
      }
    } catch {
      // 快照失败不阻塞：后续广播会补
    }
  })()

  // 订阅状态广播：三端每次状态迁移都会推全量快照
  offStatus = window.api?.componentsOnStatus?.((statuses: any[]) => {
    if (!running || finished.value || debugSkip.value) return
    collectFailures(statuses || [])
    applyProgress(computeBootProgress(statuses || [], runMode.value, true))
    if ((statuses || []).length >= 3 && (statuses || []).every((s) => isSettledState(s?.state))) {
      settle()
    }
  }) || null
}

watch(
  () => props.active,
  (active) => {
    if (active) begin()
    else cleanup()
  },
)

onUnmounted(cleanup)
</script>

<style scoped>
/* 右上角窗口控制组（最小化 + 关闭）：2026-10-08 由单个退出按钮扩成一组。
   位置/尺寸/配色刻意与自绘标题栏的 .ts-ctl 同系，视觉上像"同一套控件"。 */
.bs-ctls {
  position: absolute;
  top: 14px;
  right: 14px;
  display: flex;
  gap: 8px;
}
.bs-ctl {
  width: 34px;
  height: 34px;
  border: 1px solid #e2e7f0;
  border-radius: 9px;
  background: rgba(255, 255, 255, 0.85);
  color: #66718a;
  cursor: pointer;
  display: grid;
  place-items: center;
  transition: background 0.15s ease, color 0.15s ease;
}
.bs-ctl:hover {
  background: #fff;
  color: #2f6bff;
  border-color: #c9d8ff;
}
.bs-ctl.is-quit:hover {
  color: #c0392b;
  border-color: #f2b8b5;
}
.bs-ctl svg { width: 16px; height: 16px; }
.bs-root {
  position: fixed;
  inset: 0;
  z-index: 3000;
  /* 浅色启动画面（2026-10-04 用户反馈：不要黑色满屏底）——与主窗口底色一致，
     渐变只在细节处（进度条/按钮），整体和主界面同系不突兀 */
  background: linear-gradient(180deg, #f8f9fa 0%, #eef2f8 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  /* ★ 横向内边距 0 + 卡片 width:100% ⇒ **卡片即窗口**（2026-10-08 用户反馈"左右两侧仍有
     36px 空白"：上一版窗口 520 而卡片只有 440，两侧各空约 40px）。
     纵向由脚本实测卡片高度回传主进程、把窗口调成等高（见 reportBootHeight），
     故正常情况下不会出现滚动条；overflow:auto 只作兜底 —— 宁可出滚动条也不要**静默裁掉**
     失败原因（被裁掉的恰好是用户最需要看的那部分）。 */
  overflow: auto;
  padding: 0;
}
.bs-card {
  /* 撑满窗口宽（窗口宽度 = 卡片宽度，见 windowManager.BOOT_SIZE）。
     ★ 不再用 min(440px,86vw)：vw 会被纵向滚动条压小 ⇒ 卡片忽宽忽窄、两侧留白忽大忽小 */
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 40px 36px 30px;
  border-radius: 18px;
  background: #ffffff;
  border: 1px solid #e7ecf4;
  box-shadow: 0 20px 55px rgba(23, 43, 84, 0.10);
}
.bs-logo {
  width: 72px;
  height: 72px;
  border-radius: 16px;
  box-shadow: 0 10px 30px rgba(47, 107, 255, 0.25);
  animation: bs-float 3.2s ease-in-out infinite;
}
@keyframes bs-float {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-6px); }
}
.bs-name {
  margin-top: 6px;
  font-size: 24px;
  font-weight: 700;
  letter-spacing: 1px;
  color: #16243d;
}
.bs-sub {
  font-size: 12.5px;
  color: #66718a;
  margin-bottom: 18px;
}
.bs-bar {
  width: 100%;
  height: 8px;
  border-radius: 6px;
  background: #e7ecf4;
  overflow: hidden;
}
.bs-bar-fill {
  position: relative;
  height: 100%;
  border-radius: 6px;
  background: linear-gradient(90deg, #2f6bff, #35c3ff);
  transition: width 0.45s cubic-bezier(0.22, 1, 0.36, 1);
}
.bs-bar-shine {
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent 0%, rgba(255, 255, 255, 0.55) 50%, transparent 100%);
  animation: bs-shine 1.6s linear infinite;
}
@keyframes bs-shine {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(100%); }
}
.bs-row {
  width: 100%;
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 4px;
  font-size: 12.8px;
  color: #66718a;
}
.bs-percent {
  font-variant-numeric: tabular-nums;
  color: #16243d;
  font-weight: 600;
}
.bs-fail {
  width: 100%;
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 12px;
  color: #c0392b;
  background: #fdf1f0;
  border: 1px solid rgba(231, 76, 60, 0.35);
  border-radius: 8px;
  padding: 7px 12px;
  line-height: 1.6;
}
/* 调试模式提示（2026-10-08）：中性蓝，与上面红色的失败行明确区分——
   "用户要求不跑三端"不是故障，别让它看起来像故障 */
.bs-debug {
  width: 100%;
  font-size: 12px;
  color: #2b5ba8;
  background: #eef4ff;
  border: 1px solid #c9d8ff;
  border-radius: 8px;
  padding: 7px 12px;
  line-height: 1.6;
}
.bs-fail-name {
  font-weight: 700;
  white-space: nowrap;
}
.bs-fail-detail {
  color: #9a6b66;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.bs-footer {
  margin-top: 16px;
  display: flex;
  gap: 8px;
  font-size: 11.5px;
  color: #9aa5bb;
}
.bs-dot { opacity: 0.6; }

.splash-fade-leave-active { transition: opacity 0.45s ease; }
.splash-fade-leave-to { opacity: 0; }
</style>
