<!--
  ModernDateTimePicker.vue —— 统一的自绘日期/时间选择器（2026-10-28，3.852）

  由来：GUI 原先使用原生 `<input type="time">`，时间控件跟随系统区域设置，部分环境
  强制 12 小时制且必须区分上午/下午（用户反馈"非常不好选择"）。本组件完全自绘：

    - 时间：24 小时制三列滚轮（时 00-23 / 分 00-59 / 秒可选），顶部可直接键入，
      不存在 AM/PM 分支；
    - 日期：现代化日历面板，年/月可点击进入网格选择（年 12 格、月 12 格），
      固定 6 行避免切换月份时面板高度跳动；
    - 日期时间：日期/时间双标签页，供爆破「时间戳起始时间」等场景使用。

  使用约定（所有调用点必须一致，禁止再直接写原生 type=time/date）：
    <ModernDateTimePicker v-model="conf.StartTime" mode="time" />
    <ModernDateTimePicker v-model="conf.StartDate" mode="date" :placeholder="..." />
    <ModernDateTimePicker v-model="conf.TsStart" mode="datetime" with-seconds separator="T" />

  值格式（与后端/既有数据一致）：HH:mm[:ss] / YYYY-MM-DD / YYYY-MM-DDTHH:mm[:ss]。
  解析与格式化由 `components/js/utils/dateTimePicker.ts` 统一实现（有 Node 单测）。

  主题：全部颜色走 `--tss-*` 语义变量（theme-vars.css / theme-dark.css），
  暗色主题下无需额外规则；弹层 Teleport 到 body 并用 fixed 定位，避免被
  overflow:hidden 的卡片/弹窗裁剪。
-->
<template>
  <div ref="rootEl" class="dtp" :class="[`dtp-size-${size}`, { 'is-open': open, 'is-disabled': disabled }]">
    <button
      type="button"
      class="dtp-trigger"
      :disabled="disabled"
      :title="displayText || placeholderText"
      @click="toggle"
    >
      <svg class="dtp-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <template v-if="mode === 'time'">
          <circle cx="12" cy="12" r="9" />
          <polyline points="12 7 12 12 15.5 14" />
        </template>
        <template v-else>
          <rect x="3" y="5" width="18" height="16" rx="2" />
          <line x1="3" y1="10" x2="21" y2="10" />
          <line x1="8" y1="3" x2="8" y2="7" />
          <line x1="16" y1="3" x2="16" y2="7" />
        </template>
      </svg>
      <span v-if="displayText" class="dtp-text">{{ displayText }}</span>
      <span v-else class="dtp-text dtp-placeholder">{{ placeholderText }}</span>
      <span
        v-if="clearable && modelValue && !disabled"
        class="dtp-clear"
        role="button"
        :title="$t('DateTimePicker.Clear')"
        @click.stop="clearValue"
      >
        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">
          <line x1="6" y1="6" x2="18" y2="18" />
          <line x1="18" y1="6" x2="6" y2="18" />
        </svg>
      </span>
      <svg v-else class="dtp-caret" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">
        <polyline points="6 9 12 15 18 9" />
      </svg>
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        ref="popEl"
        class="dtp-pop"
        :class="[`dtp-pop-${mode}`, { 'has-seconds': withSeconds }]"
        :style="popStyle"
        role="dialog"
        @pointerdown.stop
      >
        <div v-if="mode === 'datetime'" class="dtp-tabs">
          <button type="button" :class="['dtp-tab', { active: tab === 'date' }]" @click="tab = 'date'">
            {{ $t('DateTimePicker.Tab.Date') }}
          </button>
          <button type="button" :class="['dtp-tab', { active: tab === 'time' }]" @click="tab = 'time'">
            {{ $t('DateTimePicker.Tab.Time') }}
          </button>
        </div>

        <!-- ── 日历面板（日期模式 / 日期时间-日期页） ── -->
        <div v-if="mode !== 'time' && (mode === 'date' || tab === 'date')" class="dtp-cal">
          <div class="dtp-cal-head">
            <button type="button" class="dtp-nav" :title="$t('DateTimePicker.PrevPage')" @click="shiftView(-1)">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <polyline points="15 18 9 12 15 6" />
              </svg>
            </button>
            <div class="dtp-cal-title">
              <button type="button" class="dtp-title-btn" @click="openYearView">{{ yearText }}</button>
              <button type="button" class="dtp-title-btn" @click="openMonthView">{{ monthNames[viewMonth - 1] }}</button>
            </div>
            <button type="button" class="dtp-nav" :title="$t('DateTimePicker.NextPage')" @click="shiftView(1)">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                <polyline points="9 18 15 12 9 6" />
              </svg>
            </button>
          </div>

          <template v-if="viewMode === 'day'">
            <div class="dtp-weekdays">
              <span v-for="(w, i) in weekLabels" :key="i">{{ w }}</span>
            </div>
            <div class="dtp-days">
              <button
                v-for="cell in monthCells"
                :key="cell.value"
                type="button"
                :class="['dtp-day', { outside: !cell.current, today: cell.isToday, selected: cell.selected }]"
                @click="clickDay(cell)"
              >
                {{ cell.day }}
              </button>
            </div>
          </template>

          <div v-else-if="viewMode === 'month'" class="dtp-grid dtp-grid-month">
            <button
              v-for="(name, i) in monthNames"
              :key="i"
              type="button"
              :class="['dtp-grid-btn', { active: i + 1 === viewMonth }]"
              @click="chooseMonth(i + 1)"
            >
              {{ name }}
            </button>
          </div>

          <div v-else class="dtp-grid dtp-grid-year">
            <button
              v-for="y in yearPage"
              :key="y"
              type="button"
              :class="['dtp-grid-btn', { active: y === viewYear }]"
              @click="chooseYear(y)"
            >
              {{ y }}
            </button>
          </div>
        </div>

        <!-- ── 时间面板（时间模式 / 日期时间-时间页） ── -->
        <div v-if="mode === 'time' || tab === 'time'" class="dtp-time">
          <div class="dtp-time-preview">
            <div class="dtp-time-fields">
              <input
                class="dtp-time-num"
                inputmode="numeric"
                maxlength="2"
                :value="hourText"
                :aria-label="$t('DateTimePicker.Hour')"
                @input="onTimeInput('hour', $event)"
                @focus="selectAll"
                @blur="applyTimeInputs"
                @keydown.enter.stop="confirmTimeInputs"
              >
              <span class="dtp-colon">:</span>
              <input
                class="dtp-time-num"
                inputmode="numeric"
                maxlength="2"
                :value="minuteText"
                :aria-label="$t('DateTimePicker.Minute')"
                @input="onTimeInput('minute', $event)"
                @focus="selectAll"
                @blur="applyTimeInputs"
                @keydown.enter.stop="confirmTimeInputs"
              >
              <template v-if="withSeconds">
                <span class="dtp-colon">:</span>
                <input
                  class="dtp-time-num"
                  inputmode="numeric"
                  maxlength="2"
                  :value="secondText"
                  :aria-label="$t('DateTimePicker.Second')"
                  @input="onTimeInput('second', $event)"
                  @focus="selectAll"
                  @blur="applyTimeInputs"
                  @keydown.enter.stop="confirmTimeInputs"
                >
              </template>
            </div>
            <div class="dtp-time-labels">
              <span>{{ $t('DateTimePicker.Hour') }}</span>
              <span>{{ $t('DateTimePicker.Minute') }}</span>
              <span v-if="withSeconds">{{ $t('DateTimePicker.Second') }}</span>
            </div>
          </div>

          <div class="dtp-wheel" :class="{ 'has-seconds': withSeconds }">
            <div ref="hourCol" class="dtp-wheel-col" @scroll.passive="onWheelScroll('hour')">
              <div class="dtp-wheel-pad"></div>
              <button
                v-for="h in hourOptions"
                :key="h"
                type="button"
                :class="['dtp-wheel-item', { active: draftTime.hour === h }]"
                @click="setTimePart('hour', h)"
              >
                {{ pad2(h) }}
              </button>
              <div class="dtp-wheel-pad"></div>
            </div>
            <div ref="minuteCol" class="dtp-wheel-col" @scroll.passive="onWheelScroll('minute')">
              <div class="dtp-wheel-pad"></div>
              <button
                v-for="m in minuteOptions"
                :key="m"
                type="button"
                :class="['dtp-wheel-item', { active: draftTime.minute === m }]"
                @click="setTimePart('minute', m)"
              >
                {{ pad2(m) }}
              </button>
              <div class="dtp-wheel-pad"></div>
            </div>
            <div v-if="withSeconds" ref="secondCol" class="dtp-wheel-col" @scroll.passive="onWheelScroll('second')">
              <div class="dtp-wheel-pad"></div>
              <button
                v-for="s in secondOptions"
                :key="s"
                type="button"
                :class="['dtp-wheel-item', { active: draftTime.second === s }]"
                @click="setTimePart('second', s)"
              >
                {{ pad2(s) }}
              </button>
              <div class="dtp-wheel-pad"></div>
            </div>
          </div>
        </div>

        <div class="dtp-foot">
          <button
            v-if="mode === 'time' || tab === 'time'"
            type="button"
            class="dtp-link"
            @click="pickNow"
          >
            {{ $t('DateTimePicker.Now') }}
          </button>
          <button
            v-else
            type="button"
            class="dtp-link"
            @click="pickToday"
          >
            {{ $t('DateTimePicker.Today') }}
          </button>
          <span class="dtp-foot-spacer"></span>
          <button v-if="clearable" type="button" class="dtp-link dtp-link-danger" @click="clearValue">
            {{ $t('DateTimePicker.Clear') }}
          </button>
          <button type="button" class="dtp-btn-primary" @click="close">
            {{ $t('DateTimePicker.Confirm') }}
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  HOUR_OPTIONS,
  MINUTE_OPTIONS,
  SECOND_OPTIONS,
  addMonths,
  buildMonthCells,
  clampInt,
  formatDate,
  formatDateTime,
  formatTime,
  monthLabels,
  nowTimeParts,
  pad2,
  parseDate,
  parseDateTime,
  parseTime,
  todayParts,
  weekStartOf,
  weekdayLabels,
  type DateParts,
  type DayCell,
  type TimeParts,
} from '@/components/js/utils/dateTimePicker'

type PickerMode = 'date' | 'time' | 'datetime'
type TimePart = 'hour' | 'minute' | 'second'

const props = withDefaults(defineProps<{
  modelValue?: string
  /** date=日期，time=时间（24 小时制），datetime=日期+时间 */
  mode?: PickerMode
  /** 时间/日期时间是否带秒 */
  withSeconds?: boolean
  /** datetime 输出的日期与时间分隔符（默认 T，兼容 new Date()） */
  separator?: 'T' | ' '
  placeholder?: string
  clearable?: boolean
  disabled?: boolean
  size?: 'sm' | 'md'
  /** 周起始日：0=周日 1=周一；-1 表示按语言自动（中文/日文周一，其余周日） */
  weekStart?: number
}>(), {
  modelValue: '',
  mode: 'date',
  withSeconds: false,
  separator: 'T',
  placeholder: '',
  clearable: true,
  disabled: false,
  size: 'sm',
  weekStart: -1,
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'change', value: string): void
}>()

const { t, locale } = useI18n()

const rootEl = ref<HTMLElement | null>(null)
const popEl = ref<HTMLElement | null>(null)
const hourCol = ref<HTMLElement | null>(null)
const minuteCol = ref<HTMLElement | null>(null)
const secondCol = ref<HTMLElement | null>(null)

const open = ref(false)
const tab = ref<'date' | 'time'>('date')
const viewMode = ref<'day' | 'month' | 'year'>('day')
const viewYear = ref(todayParts().year)
const viewMonth = ref(todayParts().month)
const yearPageStart = ref(Math.floor(viewYear.value / 12) * 12)
const draftDate = ref<DateParts | null>(null)
const draftTime = ref<TimeParts>({ hour: 0, minute: 0, second: 0 })
const hourText = ref('00')
const minuteText = ref('00')
const secondText = ref('00')
const popStyle = ref<Record<string, string>>({ left: '-9999px', top: '-9999px' })

// 滚轮单行高度必须与 CSS 中 .dtp-wheel-item / .dtp-wheel-pad 的 34px 保持一致
const ITEM_H = 34
const WHEEL_PAD = ITEM_H * 2

const hourOptions = HOUR_OPTIONS
const minuteOptions = MINUTE_OPTIONS
const secondOptions = SECOND_OPTIONS

const loc = computed(() => String(locale.value || 'cn'))
const weekStart = computed(() => (props.weekStart >= 0 ? props.weekStart : weekStartOf(loc.value)))
const weekLabels = computed(() => weekdayLabels(loc.value, weekStart.value))
const monthNames = computed(() => monthLabels(loc.value))

const yearText = computed(() => {
  try {
    return new Intl.DateTimeFormat(loc.value === 'cn' ? 'zh-CN' : loc.value, { year: 'numeric' })
      // 用月中而不是 1 月 1 日：UTC 零点在极西/极东时区格式化也不会跨年
      .format(new Date(Date.UTC(viewYear.value, viewMonth.value - 1, 15)))
  } catch {
    return String(viewYear.value)
  }
})

const yearPage = computed(() => Array.from({ length: 12 }, (_, i) => yearPageStart.value + i))

const monthCells = computed<DayCell[]>(() =>
  buildMonthCells(
    viewYear.value,
    viewMonth.value,
    weekStart.value,
    draftDate.value ? formatDate(draftDate.value) : '',
  ),
)

const displayText = computed(() => {
  const raw = String(props.modelValue ?? '').trim()
  if (!raw) return ''
  if (props.mode === 'date') {
    const p = parseDate(raw)
    return p ? formatDate(p) : raw
  }
  if (props.mode === 'time') {
    const p = parseTime(raw)
    return p ? formatTime(p, props.withSeconds) : raw
  }
  const p = parseDateTime(raw)
  // 显示用空格分隔，避免界面出现 ISO 的 T
  return p ? `${formatDate(p.date)} ${formatTime(p.time, props.withSeconds)}` : raw
})

const placeholderText = computed(() => {
  if (props.placeholder) return props.placeholder
  if (props.mode === 'time') return t('DateTimePicker.Placeholder.Time')
  if (props.mode === 'datetime') return t('DateTimePicker.Placeholder.DateTime')
  return t('DateTimePicker.Placeholder.Date')
})

// ───────────────────────── 值同步 ─────────────────────────

function syncDraft(): void {
  const raw = String(props.modelValue ?? '').trim()
  if (props.mode === 'time') {
    draftTime.value = parseTime(raw) ?? { hour: 0, minute: 0, second: 0 }
    syncTimeTexts()
    return
  }
  if (props.mode === 'date') {
    draftDate.value = parseDate(raw)
    const base = draftDate.value ?? todayParts()
    viewYear.value = base.year
    viewMonth.value = base.month
    return
  }
  const p = parseDateTime(raw)
  draftDate.value = p?.date ?? null
  draftTime.value = p?.time ?? { hour: 0, minute: 0, second: 0 }
  const base = p?.date ?? todayParts()
  viewYear.value = base.year
  viewMonth.value = base.month
  syncTimeTexts()
}

function syncTimeTexts(): void {
  hourText.value = pad2(draftTime.value.hour)
  minuteText.value = pad2(draftTime.value.minute)
  secondText.value = pad2(draftTime.value.second)
}

watch(
  () => props.modelValue,
  () => {
    // 面板打开期间的变更来自本组件（或外部程序化赋值）；重新同步会打断滚轮，
    // 故只在关闭态跟随 props。打开时由 openPanel() 主动同步一次。
    if (!open.value) syncDraft()
  },
  { immediate: true },
)

watch(open, (v) => {
  if (v) {
    nextTick(() => {
      updatePosition()
      syncWheels(false)
    })
  }
})

// 日期时间模式默认停在日期页：切到时间页时滚轮才刚渲染，必须补一次定位
watch(tab, (v) => {
  if (v === 'time' && open.value) {
    nextTick(() => {
      syncWheels(false)
      updatePosition()
    })
  }
})

// ───────────────────────── 打开/关闭与定位 ─────────────────────────

function toggle(): void {
  if (props.disabled) return
  if (open.value) close()
  else openPanel()
}

function openPanel(): void {
  syncDraft()
  viewMode.value = 'day'
  yearPageStart.value = Math.floor(viewYear.value / 12) * 12
  tab.value = 'date'
  open.value = true
}

function close(): void {
  open.value = false
  for (const part of ['hour', 'minute', 'second'] as TimePart[]) {
    const timer = scrollTimers[part]
    if (timer) {
      clearTimeout(timer)
      scrollTimers[part] = undefined
    }
  }
}

function updatePosition(): void {
  const rect = rootEl.value?.getBoundingClientRect()
  if (!rect) return
  const el = popEl.value
  const width = el?.offsetWidth || (props.mode === 'time' ? 272 : 320)
  const height = el?.offsetHeight || (props.mode === 'date' ? 366 : props.mode === 'time' ? 300 : 430)
  const margin = 8
  let left = rect.left
  if (left + width > window.innerWidth - margin) left = window.innerWidth - width - margin
  if (left < margin) left = margin
  let top = rect.bottom + 6
  if (top + height > window.innerHeight - margin) {
    const above = rect.top - height - 6
    top = above >= margin ? above : Math.max(margin, window.innerHeight - height - margin)
  }
  popStyle.value = { left: `${Math.round(left)}px`, top: `${Math.round(top)}px` }
}

// ───────────────────────── 日期选择 ─────────────────────────

function shiftView(delta: number): void {
  if (viewMode.value === 'year') {
    yearPageStart.value += delta * 12
    return
  }
  const next = addMonths(viewYear.value, viewMonth.value, delta)
  viewYear.value = next.year
  viewMonth.value = next.month
}

function openYearView(): void {
  yearPageStart.value = Math.floor(viewYear.value / 12) * 12
  viewMode.value = 'year'
}

function openMonthView(): void {
  viewMode.value = 'month'
}

function chooseYear(year: number): void {
  viewYear.value = year
  viewMode.value = 'month'
}

function chooseMonth(month: number): void {
  viewMonth.value = month
  viewMode.value = 'day'
}

function clickDay(cell: DayCell): void {
  draftDate.value = { year: cell.year, month: cell.month, day: cell.day }
  viewYear.value = cell.year
  viewMonth.value = cell.month
  viewMode.value = 'day'
  if (props.mode === 'date') {
    emitDate(draftDate.value, true)
  } else {
    commitDateTime()
    tab.value = 'time'
  }
}

function pickToday(): void {
  const p = todayParts()
  draftDate.value = p
  viewYear.value = p.year
  viewMonth.value = p.month
  viewMode.value = 'day'
  if (props.mode === 'date') {
    emitDate(p, true)
  } else {
    commitDateTime()
    tab.value = 'time'
  }
}

function emitDate(p: DateParts, closeAfter: boolean): void {
  const value = formatDate(p)
  emit('update:modelValue', value)
  emit('change', value)
  if (closeAfter) close()
}

// ───────────────────────── 时间选择（24 小时制） ─────────────────────────

function setTimePart(part: TimePart, value: number): void {
  const max = part === 'hour' ? 23 : 59
  draftTime.value = { ...draftTime.value, [part]: clampInt(value, 0, max, 0) }
  syncTimeTexts()
  commitTimeIfReady()
  syncWheels(true)
}

function commitTimeIfReady(): void {
  if (props.mode === 'time') {
    const value = formatTime(draftTime.value, props.withSeconds)
    emit('update:modelValue', value)
    emit('change', value)
    return
  }
  if (props.mode === 'datetime') commitDateTime()
}

function commitDateTime(): void {
  if (!draftDate.value) return
  const value = formatDateTime(draftDate.value, draftTime.value, props.withSeconds, props.separator)
  emit('update:modelValue', value)
  emit('change', value)
}

function pickNow(): void {
  draftTime.value = nowTimeParts()
  syncTimeTexts()
  if (props.mode === 'time') {
    commitTimeIfReady()
  } else if (draftDate.value) {
    commitDateTime()
  } else {
    // 日期时间模式还没有日期：先让用户选日期，避免生成半个值
    tab.value = 'date'
  }
  syncWheels(true)
}

function onTimeInput(part: TimePart, e: Event): void {
  const el = e.target as HTMLInputElement
  const raw = el.value.replace(/\D/g, '').slice(0, 2)
  el.value = raw
  if (part === 'hour') hourText.value = raw
  else if (part === 'minute') minuteText.value = raw
  else secondText.value = raw
}

function applyTimeInputs(): void {
  draftTime.value = {
    hour: clampInt(hourText.value, 0, 23, draftTime.value.hour),
    minute: clampInt(minuteText.value, 0, 59, draftTime.value.minute),
    second: clampInt(secondText.value, 0, 59, draftTime.value.second),
  }
  syncTimeTexts()
  commitTimeIfReady()
  syncWheels(true)
}

function confirmTimeInputs(): void {
  applyTimeInputs()
  close()
}

function selectAll(e: FocusEvent): void {
  const el = e.target as HTMLInputElement
  el.select()
}

// ───────────────────────── 滚轮 ─────────────────────────

const scrollTimers: Record<TimePart, ReturnType<typeof setTimeout> | undefined> = {
  hour: undefined,
  minute: undefined,
  second: undefined,
}

function wheelEl(part: TimePart): HTMLElement | null {
  if (part === 'hour') return hourCol.value
  if (part === 'minute') return minuteCol.value
  return secondCol.value
}

function onWheelScroll(part: TimePart): void {
  const timer = scrollTimers[part]
  if (timer) clearTimeout(timer)
  // 滚轮停下后再取整应用，避免滚动过程中每帧触发 emit
  scrollTimers[part] = setTimeout(() => {
    const el = wheelEl(part)
    if (!el) return
    const idx = Math.round(el.scrollTop / ITEM_H)
    const current = draftTime.value[part]
    if (idx === current) return
    setTimePart(part, idx)
  }, 70)
}

function syncWheels(animate: boolean): void {
  if (props.mode === 'date') return
  nextTick(() => {
    scrollToPart(hourCol.value, draftTime.value.hour, animate)
    scrollToPart(minuteCol.value, draftTime.value.minute, animate)
    if (props.withSeconds) scrollToPart(secondCol.value, draftTime.value.second, animate)
  })
}

function scrollToPart(el: HTMLElement | null, index: number, animate: boolean): void {
  if (!el) return
  const target = index * ITEM_H
  if (Math.abs(el.scrollTop - target) < 1) return
  el.scrollTo({ top: target, behavior: animate ? 'smooth' : 'auto' })
}

// ───────────────────────── 清除 ─────────────────────────

function clearValue(): void {
  emit('update:modelValue', '')
  emit('change', '')
  if (props.mode === 'time') {
    draftTime.value = { hour: 0, minute: 0, second: 0 }
    syncTimeTexts()
  } else {
    draftDate.value = null
  }
  close()
}

// ───────────────────────── 全局事件 ─────────────────────────

function onDocPointerDown(e: Event): void {
  if (!open.value) return
  const target = e.target as Node | null
  if (!target) return
  if (rootEl.value?.contains(target) || popEl.value?.contains(target)) return
  close()
}

function onDocKeyDown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && open.value) {
    e.stopPropagation()
    close()
  }
}

function onAnyScroll(e: Event): void {
  if (!open.value) return
  const target = e.target as Node | null
  // 滚轮列自身的滚动不关闭面板；页面/弹窗滚动会改变触发器位置，直接关闭最稳
  if (target && popEl.value?.contains(target)) return
  close()
}

function onWindowResize(): void {
  if (open.value) updatePosition()
}

onMounted(() => {
  document.addEventListener('pointerdown', onDocPointerDown, true)
  document.addEventListener('keydown', onDocKeyDown, true)
  window.addEventListener('scroll', onAnyScroll, true)
  window.addEventListener('resize', onWindowResize)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocPointerDown, true)
  document.removeEventListener('keydown', onDocKeyDown, true)
  window.removeEventListener('scroll', onAnyScroll, true)
  window.removeEventListener('resize', onWindowResize)
  Object.keys(scrollTimers).forEach((k) => {
    const timer = scrollTimers[k as TimePart]
    if (timer) clearTimeout(timer)
  })
})

defineExpose({ openPanel, close })
</script>

<style scoped>
/* ───────────── 触发器 ───────────── */
.dtp {
  position: relative;
  display: inline-flex;
  width: 100%;
  min-width: 0;
}

.dtp-trigger {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 28px;
  padding: 0 7px;
  border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 5px;
  background: var(--tss-card, #fff);
  color: var(--tss-fg, #1f2937);
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
  outline: none;
  transition: border-color 0.15s, box-shadow 0.15s;
}

.dtp-size-md .dtp-trigger {
  height: 32px;
  padding: 0 9px;
  font-size: 12.5px;
  border-radius: 7px;
}

.dtp-trigger:hover:not(:disabled) {
  border-color: var(--tss-primary, #2563eb);
}

.dtp.is-open .dtp-trigger {
  border-color: var(--tss-primary, #2563eb);
  box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.13);
}

.dtp-trigger:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.dtp-icon {
  flex: 0 0 auto;
  color: var(--tss-fg-dim, #64748b);
}

.dtp.is-open .dtp-icon {
  color: var(--tss-primary, #2563eb);
}

.dtp-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-align: left;
  font-variant-numeric: tabular-nums;
}

.dtp-placeholder {
  color: var(--tss-fg-dim, #94a3b8);
}

.dtp-clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  color: var(--tss-fg-dim, #94a3b8);
}

.dtp-clear:hover {
  background: var(--tss-hover, #f1f5f9);
  color: var(--tss-fg, #1f2937);
}

.dtp-caret {
  flex: 0 0 auto;
  color: var(--tss-fg-dim, #94a3b8);
}

/* ───────────── 弹层 ───────────── */
.dtp-pop {
  position: fixed;
  z-index: 100000;
  box-sizing: border-box;
  padding: 10px 12px 8px;
  border: 1px solid var(--tss-menu-border, #d0d7de);
  border-radius: 10px;
  background: var(--tss-menu-bg, #fff);
  color: var(--tss-fg, #1f2937);
  font-size: 12px;
  box-shadow: 0 14px 36px rgba(15, 23, 42, 0.18);
  user-select: none;
}

.dtp-pop-date,
.dtp-pop-datetime {
  width: 316px;
}

.dtp-pop-time {
  width: 266px;
}

.dtp-pop-time.has-seconds {
  width: 312px;
}

.dtp-tabs {
  display: flex;
  gap: 4px;
  margin-bottom: 8px;
  padding: 3px;
  border-radius: 7px;
  background: var(--tss-hover, #f1f5f9);
}

.dtp-tab {
  flex: 1;
  height: 24px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--tss-fg-dim, #64748b);
  font-size: 12px;
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}

.dtp-tab.active {
  background: var(--tss-card, #fff);
  color: var(--tss-primary, #2563eb);
  font-weight: 600;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.12);
}

/* ───────────── 日历 ───────────── */
.dtp-cal-head {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 4px;
}

.dtp-nav {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--tss-fg-dim, #64748b);
  cursor: pointer;
}

.dtp-nav:hover {
  background: var(--tss-menu-hover, #f3f4f6);
  color: var(--tss-fg, #1f2937);
}

.dtp-cal-title {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 1px;
}

.dtp-title-btn {
  padding: 3px 5px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--tss-fg, #1f2937);
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}

.dtp-title-btn:hover {
  background: var(--tss-menu-hover, #f3f4f6);
  color: var(--tss-primary, #2563eb);
}

.dtp-weekdays {
  display: grid;
  grid-template-columns: repeat(7, 1fr);
  margin-bottom: 2px;
}

.dtp-weekdays span {
  padding: 3px 0;
  text-align: center;
  color: var(--tss-fg-dim, #94a3b8);
  font-size: 10.5px;
}

.dtp-days {
  display: grid;
  grid-template-columns: repeat(7, 1fr);
  gap: 2px;
}

.dtp-day {
  height: 31px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--tss-fg, #1f2937);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  cursor: pointer;
  transition: background 0.12s, color 0.12s;
}

.dtp-day:hover {
  background: var(--tss-menu-hover, #f3f4f6);
}

.dtp-day.outside {
  color: var(--tss-fg-dim, #94a3b8);
  opacity: 0.55;
}

.dtp-day.today {
  box-shadow: inset 0 0 0 1px var(--tss-primary, #2563eb);
  color: var(--tss-primary, #2563eb);
  font-weight: 600;
}

.dtp-day.selected {
  background: var(--tss-primary, #2563eb);
  color: #fff;
  box-shadow: none;
  font-weight: 600;
}

.dtp-grid {
  display: grid;
  gap: 5px;
  padding: 4px 0 2px;
}

.dtp-grid-month,
.dtp-grid-year {
  grid-template-columns: repeat(4, 1fr);
}

.dtp-grid-btn {
  height: 34px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: transparent;
  color: var(--tss-fg, #1f2937);
  font-size: 12px;
  cursor: pointer;
}

.dtp-grid-btn:hover {
  background: var(--tss-menu-hover, #f3f4f6);
}

.dtp-grid-btn.active {
  border-color: var(--tss-primary, #2563eb);
  color: var(--tss-primary, #2563eb);
  font-weight: 600;
}

/* ───────────── 时间 ───────────── */
.dtp-time-preview {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 2px 0 8px;
}

.dtp-time-fields {
  display: flex;
  align-items: center;
  gap: 2px;
}

.dtp-time-num {
  width: 46px;
  height: 36px;
  padding: 0;
  border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 8px;
  background: var(--tss-code-bg, #f6f8fa);
  color: var(--tss-primary, #2563eb);
  font-size: 21px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  text-align: center;
  outline: none;
  transition: border-color 0.15s, box-shadow 0.15s;
}

.dtp-time-num:focus {
  border-color: var(--tss-primary, #2563eb);
  box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.13);
}

.dtp-colon {
  padding: 0 1px;
  color: var(--tss-fg-dim, #94a3b8);
  font-size: 19px;
  font-weight: 600;
}

.dtp-time-labels {
  display: flex;
  gap: 0;
  margin-top: 4px;
  color: var(--tss-fg-dim, #94a3b8);
  font-size: 10px;
}

.dtp-time-labels span {
  width: 46px;
  text-align: center;
}

.dtp-time-labels.has-seconds span {
  width: 46px;
}

.dtp-wheel {
  position: relative;
  display: flex;
  gap: 6px;
  height: 170px;
  margin-top: 2px;
  overflow: hidden;
}

/* 居中选中条：滚轮列本身背景透明，条目文字绘制在它之上 */
.dtp-wheel::before {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: 68px;
  height: 34px;
  border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 7px;
  background: var(--tss-menu-hover, #f3f4f6);
  pointer-events: none;
}

.dtp-wheel-col {
  position: relative;
  z-index: 1;
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  scroll-snap-type: y mandatory;
  scrollbar-width: none;
  -ms-overflow-style: none;
}

.dtp-wheel-col::-webkit-scrollbar {
  display: none;
}

.dtp-wheel-pad {
  height: 68px;
}

.dtp-wheel-item {
  display: block;
  width: 100%;
  height: 34px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--tss-fg-dim, #64748b);
  font-size: 13.5px;
  line-height: 34px;
  font-variant-numeric: tabular-nums;
  text-align: center;
  scroll-snap-align: center;
  cursor: pointer;
}

.dtp-wheel-item:hover {
  color: var(--tss-fg, #1f2937);
}

.dtp-wheel-item.active {
  color: var(--tss-primary, #2563eb);
  font-size: 15px;
  font-weight: 700;
}

/* ───────────── 底部操作 ───────────── */
.dtp-foot {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--tss-border, #e2e8f0);
}

.dtp-foot-spacer {
  flex: 1;
}

.dtp-link {
  padding: 4px 6px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--tss-primary, #2563eb);
  font-size: 12px;
  cursor: pointer;
}

.dtp-link:hover {
  background: var(--tss-menu-hover, #f3f4f6);
}

.dtp-link-danger {
  color: var(--tss-fg-dim, #64748b);
}

.dtp-btn-primary {
  padding: 5px 14px;
  border: none;
  border-radius: 6px;
  background: var(--tss-primary, #2563eb);
  color: #fff;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}

.dtp-btn-primary:hover {
  filter: brightness(1.08);
}
</style>
