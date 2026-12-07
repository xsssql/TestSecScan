<!--
  EncodingContextMenu.vue
  编码/解码工具的右键菜单（Teleport 到 body，自含窗口边界校正）
  文本/行/选中/追加操作分别归类为二级菜单。
-->
<template>
  <Teleport to="body">
    <div
        v-if="show"
        ref="menuRef"
        class="context-menu"
        :style="menuStyle"
        v-ctx-fit
        @click.stop
    >
      <!-- 文件模式提示 -->
      <div v-if="target === 'input' && isFileMode" class="menu-tip">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>
        </svg>
        {{ $t('Enc.Label.FileMode') }}
      </div>

      <!-- 处理模式 -->
      <div class="menu-group-title">{{ $t('Enc.Field.ProcessMode') }}</div>
      <button class="menu-item" :class="{ 'menu-item--active': processByLine }" @click="emit('toggle-mode')">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 6h16M4 12h16M4 18h16"/>
        </svg>
        {{ processByLine ? $t('common.text.byLine') : $t('common.text.whole') }}
      </button>

      <!-- 文件操作 -->
      <div class="menu-group-title">{{ $t('Enc.Label.FileOps') }}</div>
      <button class="menu-item" @click="emit('action', 'save_to_file')">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
          <polyline points="17 21 17 13 7 13 7 21"/>
          <polyline points="7 3 7 8 15 8"/>
        </svg>
        {{ $t('Enc.Action.SaveToFile') }}
      </button>
      <button v-if="target === 'output'" class="menu-item" @click="emit('action', 'copy_to_input')">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="9" y="9" width="13" height="13" rx="2"/>
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
        </svg>
        {{ $t('Enc.Action.CopyToInput') }}
      </button>

      <!-- 编码操作 -->
      <div class="menu-group-title">{{ $t('Enc.Title') }}</div>
      <button class="menu-item" @click="emit('action', 'bruteforce_output_encoding')">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="11" cy="11" r="7"/>
          <line x1="21" y1="21" x2="16.65" y2="16.65"/>
        </svg>
        {{ $t('Enc.Action.BruteOutput') }}
      </button>

      <!-- 二级菜单分组 -->
      <div class="menu-group-title">{{ $t('Enc.Label.MoreOps') }}</div>

      <div class="menu-item menu-item--has-sub" @mouseenter="openSubmenu = 'text'">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7V5h16v2M4 12h16M4 17h16"/></svg>
        {{ $t('Enc.Label.TextOps') }}
        <span class="menu-arrow">▸</span>
        <div v-if="openSubmenu === 'text'" class="submenu" @mouseleave="openSubmenu = null">
          <button class="menu-item" @click="emit('action', 'reverse_text')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 7l-4 4 4 4M4 11h16M16 7l4 4-4 4M20 11H8"/></svg>
            {{ $t('common.text.reverse') }}
          </button>
          <button class="menu-item" @click="emit('action', 'get_current_time')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
            {{ $t('common.getCurrentTime') }}
          </button>
        </div>
      </div>

      <div class="menu-item menu-item--has-sub" @mouseenter="openSubmenu = 'line'">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16M4 12h16M4 18h16"/></svg>
        {{ $t('Enc.Label.LineOps') }}
        <span class="menu-arrow">▸</span>
        <div v-if="openSubmenu === 'line'" class="submenu" @mouseleave="openSubmenu = null">
          <button class="menu-item" @click="emit('action', 'remove_duplicate_lines')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8h16M4 16h16"/><path d="M9 4l-4 4 4 4M15 16l4 4-4 4"/></svg>
            {{ $t('common.text.removeDuplicateLines') }}
          </button>
          <button class="menu-item" @click="emit('action', 'remove_empty_lines')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16M4 17h16M4 12h10"/></svg>
            {{ $t('common.text.removeEmptyLines') }}
          </button>
          <button class="menu-item" @click="emit('action', 'trim_lines')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7h14M5 17h14M3 9v6M21 9v6"/></svg>
            {{ $t('common.text.trimLines') }}
          </button>
          <button class="menu-item" @click="emit('action', 'remove_all_spaces')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 8h14M5 16h14"/></svg>
            {{ $t('common.text.removeAllSpaces') }}
          </button>
        </div>
      </div>

      <div class="menu-item menu-item--has-sub" @mouseenter="openSubmenu = 'selection'">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 7h6l-1 14h-4z"/></svg>
        {{ $t('Enc.Label.SelectionOps') }}
        <span class="menu-arrow">▸</span>
        <div v-if="openSubmenu === 'selection'" class="submenu" @mouseleave="openSubmenu = null">
          <button class="menu-item" @click="emit('action', 'delete_lines_with_selection')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7h14M5 12h14M5 17h14"/><path d="M9 4l3 3 3-3"/></svg>
            {{ $t('common.text.removeLinesWithSelection') }}
          </button>
          <button class="menu-item" @click="emit('action', 'keep_lines_with_selection')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7h14M5 12h14M5 17h14"/><path d="M9 20l3-3 3 3"/></svg>
            {{ $t('common.text.keepLinesWithSelection') }}
          </button>
          <button class="menu-item" @click="emit('action', 'get_left_of_selection')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 6l-6 6 6 6"/></svg>
            {{ $t('common.text.takeLeftAlignLeft') }}
          </button>
          <button class="menu-item" @click="emit('action', 'get_left_of_selection_right')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6"/></svg>
            {{ $t('common.text.takeLeftAlignRight') }}
          </button>
          <button class="menu-item" @click="emit('action', 'get_right_of_selection')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6"/></svg>
            {{ $t('common.text.takeRightAlignRight') }}
          </button>
          <button class="menu-item" @click="emit('action', 'get_right_of_selection_left')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 6l-6 6 6 6"/></svg>
            {{ $t('common.text.takeRightAlignLeft') }}
          </button>
        </div>
      </div>

      <div class="menu-item menu-item--has-sub" @mouseenter="openSubmenu = 'append'">
        <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14M5 12h14"/></svg>
        {{ $t('Enc.Label.AppendOps') }}
        <span class="menu-arrow">▸</span>
        <div v-if="openSubmenu === 'append'" class="submenu" @mouseleave="openSubmenu = null">
          <button class="menu-item" @click="emit('action', 'add_prefix')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h10M14 8l4 4-4 4"/></svg>
            {{ $t('Enc.Action.PrefixEachLine') }}
          </button>
          <button class="menu-item" @click="emit('action', 'add_suffix')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h10M14 8l4 4-4 4"/></svg>
            {{ $t('Enc.Action.SuffixEachLine') }}
          </button>
          <button class="menu-item" @click="emit('action', 'capitalize_first')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 19V5m0 0l4 0M4 9h6M17 19V9l4 0"/></svg>
            {{ $t('common.text.capitalize') }}
          </button>
          <button class="menu-item" @click="emit('action', 'lowercase_first')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="15" r="4"/><path d="M8 19v1M17 19V9l4 0"/></svg>
            {{ $t('common.text.uncapitalize') }}
          </button>
          <button class="menu-item" @click="emit('action', 'field_deduplicate')">
            <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 4v16"/></svg>
            {{ $t('Enc.Action.DedupeFields') }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, watch, nextTick, computed } from 'vue'


const { t } = useI18n()
const props = defineProps<{
  show: boolean
  x: number
  y: number
  target: 'input' | 'output'
  selectedText: string
  isFileMode: boolean
  processByLine: boolean
}>()

const emit = defineEmits<{
  (e: 'action', action: string): void
  (e: 'close'): void
  (e: 'toggle-mode'): void
}>()

const menuRef = ref<HTMLElement | null>(null)
const openSubmenu = ref<string | null>(null)
const pos = ref({ x: props.x, y: props.y })

const menuStyle = computed(() => ({
  position: 'fixed' as const,
  left: pos.value.x + 'px',
  top: pos.value.y + 'px',
  zIndex: 9999,
}))

watch([() => props.show, () => props.x, () => props.y], (val: any) => {
  pos.value = { x: props.x, y: props.y }
  openSubmenu.value = null
  if (!props.show) return
  nextTick(() => {
    const el = menuRef.value
    if (!el) return
    const rect = el.getBoundingClientRect()
    const margin = 8
    let x = pos.value.x
    let y = pos.value.y
    if (x + rect.width > window.innerWidth - margin) {
      x = Math.max(margin, window.innerWidth - rect.width - margin)
    }
    if (y + rect.height > window.innerHeight - margin) {
      y = Math.max(margin, window.innerHeight - rect.height - margin)
    }
    pos.value = { x, y }
  })
})
</script>

<style scoped>
.context-menu {
  min-width: 170px;
  max-width: 230px;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  padding: 4px 0;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.10);
}

.menu-group-title {
  font-size: 11px;
  color: #9ca3af;
  padding: 4px 10px;
  white-space: nowrap;
}

.menu-item {
  position: relative;
  width: 100%;
  padding: 6px 10px;
  text-align: left;
  border: none;
  background: none;
  cursor: pointer;
  display: flex;
  align-items: center;
  gap: 7px;
  white-space: nowrap;
  color: #374151;
  font-size: 13px;
}

.menu-item:hover {
  background: #f3f4f6;
}

.menu-item--active {
  color: #3b82f6;
}

.menu-tip {
  font-size: 12px;
  padding: 6px 12px;
  color: #6b7280;
  display: flex;
  align-items: center;
  gap: 6px;
}

.menu-icon {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
  color: #6b7280;
}

.menu-item:hover .menu-icon {
  color: #3b82f6;
}

.menu-arrow {
  margin-left: auto;
  color: #9ca3af;
  font-size: 12px;
}

/* 二级菜单 */
.menu-item--has-sub > .submenu {
  position: absolute;
  left: 100%;
  top: -6px;
  min-width: 230px;
  max-height: 420px;
  overflow-y: auto;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  padding: 4px 0;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.12);
}

.submenu::-webkit-scrollbar {
  width: 8px;
}

.submenu::-webkit-scrollbar-thumb {
  background: #d1d5db;
  border-radius: 6px;
}

.submenu::-webkit-scrollbar-thumb:hover {
  background: #9ca3af;
}
</style>
