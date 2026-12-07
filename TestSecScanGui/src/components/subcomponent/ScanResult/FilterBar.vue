<!--文件名:FilterBar.vue-->
<template>
  <div class="filter-bar">
    <div class="filter-label">
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/>
      </svg>
      <span>{{ $t('FilterBar.Label') }}</span>
    </div>

    <!-- 已激活的过滤标签（activeFilters 存 value，展示时再查 labelKey —— 切语言不会与筛选逻辑失配） -->
    <div class="filter-tags">
      <span
          v-for="filter in activeFilters"
          :key="filter"
          class="filter-tag"
          :class="getFilterClass(filter)"
      >
        {{ optionLabel(filter) }}
        <button class="filter-remove" @click.stop="removeFilter(filter)" :title="$t('FilterBar.Remove')">
          <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
            <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
          </svg>
        </button>
      </span>

      <!-- 清除全部 -->
<!--      <button v-if="activeFilters.length > 0" class="filter-clear" @click="clearFilters">
        <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
        </svg>
        清除
      </button>-->

      <!-- 添加过滤按钮 -->
      <div class="filter-add-wrapper">
        <button class="filter-add-btn" @click="showDropdown = !showDropdown" :title="$t('FilterBar.AddCondition')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
          </svg>
          {{ $t('FilterBar.Add') }}
        </button>

        <!-- 下拉菜单 -->
        <div v-if="showDropdown" class="filter-dropdown">
          <div
              v-for="option in filterOptions"
              :key="option.value"
              class="filter-option"
              :class="{ disabled: activeFilters.includes(option.value) }"
              @click="addFilter(option.value)"
          >
            <span class="filter-option-dot" :class="option.class"></span>
            {{ $t(option.labelKey) }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script lang="ts">
// 模块作用域：defineProps 的默认值引用的常量必须在 setup() 外声明
// labelKey 而非 label：模块作用域拿不到 i18n 的 t()，且选项要被「标签配色/去重」按 value 匹配 ——
// 存中文标签会让切语言后的 `activeFilters.includes(label)` 永久失配（筛选静默失效）。
export interface FilterOption { labelKey: string; value: string; class: string }

// 默认选项：四个等级 + 信息级 + 特殊状态（已修复/误报/已忽略）
export const DEFAULT_FILTER_OPTIONS: FilterOption[] = [
  { labelKey: 'common.levelCritical', value: 'critical', class: 'dot-critical' },
  { labelKey: 'common.levelHighFull', value: 'high', class: 'dot-high' },
  { labelKey: 'common.levelMediumFull', value: 'medium', class: 'dot-medium' },
  { labelKey: 'common.levelLowFull', value: 'low', class: 'dot-low' },
  // 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目（rank=5）
  { labelKey: 'common.levelInfo', value: 'info', class: 'dot-info' },
  { labelKey: 'common.statusFixed', value: 'fixed', class: 'dot-fixed' },
  { labelKey: 'common.statusFalsePositive', value: 'false', class: 'dot-false' },
  { labelKey: 'common.statusIgnored', value: 'ignore', class: 'dot-ignore' }
]
</script>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  /** 已激活的过滤项 —— 存的是 option.value（'critical' / 'false' …），不是展示标签 */
  activeFilters: string[]
  /** 自定义可选项（不传=默认七个选项；代码审计面板传不含「已修复」的子集） */
  options?: FilterOption[]
}>(), {
  options: () => DEFAULT_FILTER_OPTIONS
})

const emit = defineEmits<{
  'update:activeFilters': [filters: string[]]
  'remove-filter': [filter: string]
  'clear-filters': []
}>()

const showDropdown = ref(false)

const filterOptions = computed<FilterOption[]>(() => props.options)

// 标签配色直接由选项 value 推导（tag-critical/tag-high/...），新增选项无需改映射表
const getFilterClass = (filter: string): string => {
  const opt = props.options.find(o => o.value === filter)
  return opt ? 'tag-' + opt.value : ''
}

/** value → 当前语言的展示文案（列表里找不到就原样显示，便于排查自定义选项） */
const optionLabel = (value: string): string => {
  const opt = props.options.find(o => o.value === value)
  return opt ? t(opt.labelKey) : value
}

const addFilter = (value: string) => {
  if (!props.activeFilters.includes(value)) {
    emit('update:activeFilters', [...props.activeFilters, value])
  }
  showDropdown.value = false
}

const removeFilter = (filter: string) => {
  emit('remove-filter', filter)
}

const clearFilters = () => {
  emit('clear-filters')
}

// 点击外部关闭下拉
const handleClickOutside = (e: MouseEvent) => {
  const target = e.target as HTMLElement
  if (!target.closest('.filter-add-wrapper')) {
    showDropdown.value = false
  }
}

onMounted(() => document.addEventListener('click', handleClickOutside))
onUnmounted(() => document.removeEventListener('click', handleClickOutside))
</script>

<style scoped>
.filter-bar {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 12px;
  background: #f8fafc;
  border-bottom: 1px solid #f1f5f9;
  flex-shrink: 0;
  flex-wrap: wrap;
}
.filter-label {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  font-weight: 600;
  color: #64748b;
  flex-shrink: 0;
  padding-top: 4px;
}
.filter-tags {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  flex: 1;
}
.filter-tag {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  padding: 2px 4px;
  border-radius: 5px;
  font-size: 10px;
  font-weight: 600;
  transition: all 0.15s;
  cursor: default;
}
.tag-critical { background: #fdedec; color: #c0392b; border: 1px solid #f5b7b1; }
.tag-high { background: #fef2f5; color: #ef5176; border: 1px solid #fbc3d2; }
.tag-medium { background: #fef9f0; color: #f39c12; border: 1px solid #fde3b8; }
.tag-low { background: #edfaf3; color: #27ae60; border: 1px solid #a9dfbf; }
.tag-info { background: #e7f9fd; color: #0aa2c0; border: 1px solid #b8ecf7; }
.tag-fixed { background: #ecfdf5; color: #059669; border: 1px solid #a7f3d0; }
.tag-false { background: #eff6ff; color: #2563eb; border: 1px solid #bfdbfe; }
.tag-ignore { background: #f1f5f9; color: #64748b; border: 1px solid #e2e8f0; }

.filter-remove {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border: none;
  background: transparent;
  cursor: pointer;
  border-radius: 3px;
  padding: 0;
  opacity: 0.6;
  transition: all 0.15s;
  color: inherit;
}
.filter-remove:hover {
  opacity: 1;
  background: rgba(0,0,0,0.1);
}

.filter-clear {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border: 1px solid #e2e8f0;
  background: #fff;
  border-radius: 5px;
  font-size: 11px;
  color: #64748b;
  cursor: pointer;
  transition: all 0.15s;
}
.filter-clear:hover {
  background: #f1f5f9;
  color: #475569;
}

.filter-add-wrapper {
  position: relative;
}
.filter-add-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
  border: 1px dashed #cbd5e1;
  background: transparent;
  border-radius: 5px;
  font-size: 11px;
  color: #64748b;
  cursor: pointer;
  transition: all 0.15s;
}
.filter-add-btn:hover {
  border-color: #6366f1;
  color: #6366f1;
  background: #f5f3ff;
}

.filter-dropdown {
  position: absolute;
  top: 100%;
  left: 0;
  margin-top: 4px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  box-shadow: 0 6px 20px rgba(0,0,0,0.1);
  padding: 4px;
  min-width: 110px;
  z-index: 100;
}
.filter-option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  font-size: 12px;
  color: #475569;
  cursor: pointer;
  border-radius: 5px;
  transition: background 0.1s;
}
.filter-option:hover:not(.disabled) {
  background: #f1f5f9;
}
.filter-option.disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.filter-option-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
.dot-critical { background: #c0392b; }
.dot-high { background: #ef5176; }
.dot-medium { background: #f39c12; }
.dot-low { background: #27ae60; }
.dot-info { background: #0dcaf0; }
.dot-fixed { background: #10b981; }
.dot-false { background: #3b82f6; }
.dot-ignore { background: #94a3b8; }
</style>