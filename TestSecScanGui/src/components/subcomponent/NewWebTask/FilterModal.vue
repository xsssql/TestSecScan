<!-- FilterModal.vue
     过滤器弹窗组件
     ───────────────────────────────────────────────
     使用方式（父组件）：
       <FilterModal
         v-model:settings="webTaskConf.FilterSettings"
         v-model:visible="isFilterVisible"
         @apply="onApplyFilter"
       />
     ───────────────────────────────────────────────
-->
<template>
  <div v-show="visible" class="filter-modal-overlay" @click="handleOverlayClick">
    <div
        class="filter-modal-container"
        @click.stop
        :style="{ transform: `translate(${modalOffsetX}px, ${modalOffsetY}px)`, cursor: modalDragging ? 'grabbing' : 'default' }"
    >
      <!-- 标题栏（可拖拽） -->
      <div class="filter-modal-header" @mousedown="startModalDrag" style="cursor:move;">
        <div class="filter-modal-title">
          <svg class="filter-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/>
          </svg>
          <span>{{ $t('common.filter') }}</span>
        </div>
        <button class="filter-modal-close" @click="closeModal">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
            <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
          </svg>
        </button>
      </div>

      <!-- 主体 -->
      <div class="filter-modal-body">
        <!-- ── 左侧面板 ── -->
        <div class="filter-left-panel">
          <!-- 黑白名单规则 -->
          <div class="filter-section">
            <div class="filter-group-box">
              <div class="filter-group-header">
                <svg class="filter-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/>
                </svg>
                <span class="filter-group-title">{{ $t('common.blacklistRules') }}</span>
              </div>
              <div class="filter-options-vertical">
                <label class="filter-checkbox">
                  <input type="checkbox" v-model="localSettings.NotDisplayedFailedAccess">{{ $t('FilterModal.Filter.HideUnreachable') }}
                </label>
                <label class="filter-checkbox">
                  <input type="checkbox" v-model="localSettings.whitelistedDomains">{{ $t('FilterModal.Filter.OnlyWhitelist') }}
                </label>
                <label class="filter-checkbox">
                  <input type="checkbox" v-model="localSettings.blacklistedDomains">{{ $t('FilterModal.Filter.HideBlacklist') }}
                </label>
              </div>
            </div>
          </div>

          <!-- 分类选项 -->
          <div class="filter-section">
            <div class="filter-group-box">
              <div class="filter-group-header">
                <svg class="filter-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/>
                  <line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/>
                  <line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/>
                </svg>
                <span class="filter-group-title">{{ $t('common.categoryOptions') }}</span>
              </div>
              <div class="filter-options-horizontal">
                <label class="filter-checkbox-inline">
                  <input type="checkbox" v-model="localSettings.regular">{{ $t('common.regex') }}
                </label>
                <label class="filter-checkbox-inline">
                  <input type="checkbox" v-model="localSettings.caseSensitive">{{ $t('FilterModal.Field.CaseSensitive') }}
                </label>
                <label class="filter-checkbox-inline">
                  <input type="checkbox" v-model="localSettings.notIncludedInSearch">{{ $t('FilterModal.Ph.ExcludeKeywords') }}
                </label>
              </div>
              <div class="search-input-group">
                <svg class="search-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
                </svg>
                <input
                    type="text"
                    class="filter-search-input"
                    :placeholder="$t('common.keywordSearchPlaceholder')"
                    v-model="localSettings.searchText"
                >
              </div>
            </div>
          </div>
        </div>

        <!-- ── 右侧面板 ── -->
        <div class="filter-right-panel">
          <div class="top-row-container">
            <!-- 扩展类型 -->
            <div class="filter-section-half">
              <div class="filter-group-box">
                <div class="filter-group-header">
                  <svg class="filter-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>
                  </svg>
                  <span class="filter-group-title">{{ $t('common.contentTypeFilter') }}</span>
                </div>
                <div class="extension-grid-compact">
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.js"> JS</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.xml"> XML</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.css"> CSS</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.html"> HTML</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.images"> {{ $t('common.contentImage') }}</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.json"> JSON</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.text"> {{ $t('common.contentText') }}</label>
                  <label class="extension-checkbox"><input type="checkbox" v-model="localSettings.binary"> {{ $t('common.contentBinary') }}</label>
                </div>
              </div>
            </div>

            <!-- 返回状态码 -->
            <div class="filter-section-half">
              <div class="filter-group-box">
                <div class="filter-group-header">
                  <svg class="filter-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <rect x="3" y="3" width="18" height="18" rx="2" ry="2"/>
                    <line x1="3" y1="9" x2="21" y2="9"/><line x1="9" y1="21" x2="9" y2="9"/>
                  </svg>
                  <span class="filter-group-title">{{ $t('common.statusCodeFilter') }}</span>
                </div>
                <div class="status-grid-compact">
                  <label class="status-checkbox status-2xx"><input type="checkbox" v-model="localSettings.success"> {{ $t('common.status2xx') }}</label>
                  <label class="status-checkbox status-3xx"><input type="checkbox" v-model="localSettings.redirect"> {{ $t('common.status3xx') }}</label>
                  <label class="status-checkbox status-4xx"><input type="checkbox" v-model="localSettings.clientError"> {{ $t('common.status4xx') }}</label>
                  <label class="status-checkbox status-5xx"><input type="checkbox" v-model="localSettings.serverError"> {{ $t('common.status5xx') }}</label>
                </div>
              </div>
            </div>
          </div>

          <!-- 扩展名过滤 -->
          <div class="filter-section">
            <div class="filter-group-box">
              <div class="filter-group-header">
                <svg class="filter-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>
                  <polyline points="14 2 14 8 20 8"/>
                </svg>
                <span class="filter-group-title">{{ $t('common.extDisplayFilter') }}</span>
              </div>
              <div class="extension-inputs">
                <!-- 仅显示 和 不显示 互斥 radio 控制 -->
                <div class="ext-input-row">
                  <input
                      type="checkbox"
                      class="ext-prefix"
                      v-model="localSettings.extensionShowEnabled"
                      @change="onShowExtToggle"
                  >{{ $t('FilterModal.Label.ShowOnly') }}
                  <input
                      type="text"
                      class="ext-input"
                      placeholder="aspx,jsp,php"
                      v-model="localSettings.extensionShow"
                      :disabled="!localSettings.extensionShowEnabled"
                  >
                </div>
                <div class="ext-input-row">
                  <input
                      type="checkbox"
                      class="ext-prefix"
                      v-model="localSettings.extensionHideEnabled"
                      @change="onHideExtToggle"
                  >{{ $t('FilterModal.Label.HideLabel') }}
                  <input
                      type="text"
                      class="ext-input"
                      placeholder="js,gif,jpg,png,css"
                      v-model="localSettings.extensionHide"
                      :disabled="!localSettings.extensionHideEnabled"
                  >
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 底部按钮 -->
      <div class="filter-modal-footer">
        <div class="button-row">
          <button class="filter-btn filter-btn-show-all" @click="showAll">
            <svg class="btn-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/>
              <circle cx="12" cy="12" r="3"/>
            </svg>
            {{ $t('common.showAll') }}
          </button>
          <button class="filter-btn filter-btn-hide-all" @click="hideAll">
            <svg class="btn-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/>
              <line x1="1" y1="1" x2="23" y2="23"/>
            </svg>
            {{ $t('common.hideAll') }}
          </button>
          <button class="filter-btn filter-btn-cancel" @click="closeModal">
            <svg class="btn-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
            </svg>
            {{ $t('common.cancel') }}
          </button>
          <button class="filter-btn filter-btn-apply" @click="applyFilter">
            <svg class="btn-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="20 6 9 17 4 12"/>
            </svg>
            {{ $t('common.apply') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, watch } from 'vue'
import { $alert } from '@/components/js/utils/alert'
const { t } = useI18n()


// ── Props & Emits ────────────────────────────────────────────
const props = defineProps<{
  /** 是否显示弹窗 */
  visible: boolean,
  /** 过滤器配置（父组件的 webTaskConf.FilterSettings） */
  settings: Record<string, any>
}>()

const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'update:settings', v: any): void
  (e: 'apply', v: any): void
}>()

// ── 内部副本，编辑期间不直接改父组件，点"应用"才同步 ──────
// 深拷贝，避免在取消时污染父组件
const localSettings = reactive({ ...props.settings })

// 父组件 settings 变化时（比如外部重置）同步进来
watch(
    () => props.settings,
    (newVal) => {
      Object.assign(localSettings, newVal)
    },
    { deep: true }
)

// ── 扩展名互斥逻辑 ────────────────────────────────────────────
function onShowExtToggle(): void {
  if (localSettings.extensionShowEnabled) {
    localSettings.extensionHideEnabled = false
  }
}

function onHideExtToggle(): void {
  if (localSettings.extensionHideEnabled) {
    localSettings.extensionShowEnabled = false
  }
}

// ── 全部显示 / 全部隐藏 ───────────────────────────────────────
function showAll(): void {
  // 全部先设为 false（统一初始化，避免残留状态）
  Object.keys(localSettings).forEach((key: string) => {
    if (typeof (localSettings as any)[key] === 'boolean') {
      (localSettings as any)[key] = false
    }
  })

  // 开启“展示类过滤”（这些是核心过滤条件）
  // 扩展类型
  localSettings.js = true
  localSettings.xml = true
  localSettings.css = true
  localSettings.html = true
  localSettings.images = true
  localSettings.json = true
  localSettings.text = true
  localSettings.binary = true

  //  状态码
  localSettings.success = true       // 2XX（成功）
  localSettings.redirect = true      // 3XX（重定向）
  localSettings.clientError = true   // 4XX（客户端错误）
  localSettings.serverError = true   // 5XX（服务端错误）

  // 关闭“行为类过滤”（这些不应该影响“全部显示”）
  localSettings.extensionShowEnabled = false //  仅显示的扩展名不需要勾选
  localSettings.extensionHideEnabled = false //  不显示的扩展名不需要勾选
  localSettings.regular = false              //  正则不需要勾选
  localSettings.caseSensitive = false        //  区分大小写不需要勾选
  localSettings.notIncludedInSearch = false  //  搜索不包含的关键字不需要勾选
  localSettings.NotDisplayedFailedAccess = false //  不显示无法访问 不需要勾选
  localSettings.whitelistedDomains = false       //  仅显示白名单域名 不需要勾选
  localSettings.blacklistedDomains = false      //  不显示黑名单域名 不需要勾选
}

function hideAll(): void {
  // 全部先设为 false（统一初始化，避免残留状态）
  Object.keys(localSettings).forEach((key: string) => {
    if (typeof (localSettings as any)[key] === 'boolean') {
      (localSettings as any)[key] = false
    }
  })

  // 关闭“行为类过滤”（这些不应该影响“全部显示”）
  localSettings.extensionShowEnabled = false //  仅显示的扩展名不需要勾选
  localSettings.extensionHideEnabled = false //  不显示的扩展名不需要勾选
  localSettings.regular = false              //  正则不需要勾选
  localSettings.caseSensitive = false        //  区分大小写不需要勾选
  localSettings.notIncludedInSearch = false  //  搜索不包含的关键字不需要勾选
  localSettings.NotDisplayedFailedAccess = true //  不显示无法访问 不需要勾选
  localSettings.whitelistedDomains = true       //  仅显示白名单域名 不需要勾选
  localSettings.blacklistedDomains = false      //  不显示黑名单域名 不需要勾选
}

// ── 应用过滤器 ────────────────────────────────────────────────
function applyFilter(): void {
  // 同步到父组件
  emit('update:settings', { ...localSettings })
  emit('apply', { ...localSettings })
  $alert.success(t('common.tip'), t('NewWebTask.FilterApplied'), 1000)
  closeModal()
}

// ── 弹窗开关 ─────────────────────────────────────────────────
function closeModal(): void {
  emit('update:visible', false)
}

function handleOverlayClick(): void {
  closeModal()
}

// ── 拖拽 ─────────────────────────────────────────────────────
const modalDragging = ref<boolean>(false)
const modalStartX = ref<number>(0)
const modalStartY = ref<number>(0)
const modalOffsetX = ref<number>(0)
const modalOffsetY = ref<number>(0)

function startModalDrag(event: MouseEvent): void {
  modalDragging.value = true
  modalStartX.value = event.clientX - modalOffsetX.value
  modalStartY.value = event.clientY - modalOffsetY.value
  document.addEventListener('mousemove', onModalDrag)
  document.addEventListener('mouseup', stopModalDrag)
  document.body.style.userSelect = 'none'
  event.preventDefault()
}

function onModalDrag(event: MouseEvent): void {
  if (!modalDragging.value) return
  modalOffsetX.value = event.clientX - modalStartX.value
  modalOffsetY.value = event.clientY - modalStartY.value
}

function stopModalDrag(): void {
  modalDragging.value = false
  document.removeEventListener('mousemove', onModalDrag)
  document.removeEventListener('mouseup', stopModalDrag)
  document.body.style.userSelect = ''
}
</script>

<!-- 复用父组件的 NewWebTask.css，无需单独新增样式 -->
<style src="@/components/css/NewWebTask.css" scoped></style>