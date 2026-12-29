<template>
  <section class="vuln-list-panel-fill">
    <div class="vuln-list-config-actions">
      <button @click="$emit('add-vuln')" class="vuln-list-btn vuln-list-btn-primary">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
        {{ $t('common.add') }}
      </button>

      <button @click="$emit('clear-config')" class="vuln-list-btn vuln-list-btn-warning">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
        {{ $t('VulnCfg.Action.ClearConfig') }}
      </button>
      <button @click="$emit('poc-validation')" :disabled="!hasSelected" class="vuln-list-btn vuln-list-btn-info">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        {{ $t('VulnCfg.Section.PocVerify') }}
      </button>
      <button @click="$emit('save-default')" class="vuln-list-btn vuln-list-btn-success">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg>
        {{ $t('VulnCfg.Action.SaveDefaultConfig') }}
      </button>
      <button @click="$emit('load-default')" class="vuln-list-btn vuln-list-btn-secondary">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
        {{ $t('VulnCfg.Action.LoadDefaultConfig') }}
      </button>
      <button @click="$emit('edit-vuln')" :disabled="!hasSelected" class="vuln-list-btn vuln-list-btn-secondary">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        {{ $t('VulnCfg.Action.UpdateVuln') }}
      </button>
      <button @click="$emit('save-vuln')" class="vuln-list-btn vuln-list-btn-success">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
        {{ $t('VulnWasm.Action.AddSaveVuln') }}
      </button>
    </div>

    <nav class="vuln-list-sub-navigation">
      <div class="vuln-list-sub-tabs">
        <button class="vuln-list-sub-tab" :class="{ 'vuln-list-active': activeTab === 'basic' }" @click="activeTab = 'basic'">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
          {{ $t('VulnCfg.Section.BasicInfo') }}
        </button>
        <button class="vuln-list-sub-tab" :class="{ 'vuln-list-active': activeTab === 'request' }" @click="activeTab = 'request'">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>
          {{ $t('common.requestPacketConfig') }}
        </button>
        <button class="vuln-list-sub-tab" :class="{ 'vuln-list-active': activeTab === 'match' }" @click="activeTab = 'match'">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="3"/></svg>
          {{ $t('VulnCfg.Section.MatchResult') }}
        </button>
        <!-- 专项规则标签页：仅特权漏洞(PrivilegeVuln=1)显示，位于"匹配结果"与"测试验证"之间 -->
        <button v-if="Number(props.VulnConf?.PrivilegeVuln) === 1" class="vuln-list-sub-tab" :class="{ 'vuln-list-active': activeTab === 'special' }" @click="activeTab = 'special'">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="M9 12l2 2 4-4"/></svg>
          {{ $t('VulnCfg.Section.SpecialRules') }}
        </button>
      </div>
    </nav>

    <div class="vuln-list-config-content-wrap">
      <VulnBasicInfo
          v-show="activeTab === 'basic'"
          :VulnConf="props.VulnConf"
          :expanded-field="expandedField"
          :poc-languages="props.pocLanguages"
          @expand-field="expandField"
          @collapse-field="collapseField"
      />
      <VulnRequestConfig
          v-show="activeTab === 'request'"
          :VulnConf="props.VulnConf"
          :current-index="currentRequestIndex"
          :expanded-field="expandedField"
          @update:currentIndex="currentRequestIndex = $event"
          @add-request="addRequest"
          @delete-request="deleteRequest"
          @expand-field="expandField"
          @collapse-field="collapseField"
      />
      <VulnMatchConfig
          v-show="activeTab === 'match'"
          :VulnConf="props.VulnConf"
          :current-index="currentMatchRuleIndex"
          :expanded-field="expandedField"
          @update:currentIndex="currentMatchRuleIndex = $event"
          @add-rule="addMatchRule"
          @delete-rule="deleteMatchRule"
          @expand-field="expandField"
          @collapse-field="collapseField"
      />
      <VulnSpecialRules
          v-show="activeTab === 'special'"
          :VulnConf="props.VulnConf"
          :current-index="currentMatchRuleIndex"
      />
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, nextTick, watch } from 'vue'
import VulnBasicInfo from '@/components/subcomponent/VulnList/VulnBasicInfo.vue'
import VulnRequestConfig from '@/components/subcomponent/VulnList/VulnRequestConfig.vue'
import VulnMatchConfig from '@/components/subcomponent/VulnList/VulnMatchConfig.vue'
import VulnSpecialRules from '@/components/subcomponent/VulnList/VulnSpecialRules.vue'
// 当前项索引的收敛规则（纯函数、有单测）：切 POC 回第一项 / 越界夹取
import { clampListIndex } from '@/components/js/utils/vulnConfigIndex'


const { t } = useI18n()
const props = defineProps({
  hasSelected: { type: Boolean, default: false },
  VulnConf:    { type: Object, default: () => ({}) },
  pocLanguages: { type: Array, default: () => ['cn', 'en'] }, //POC 支持语言清单（控制器 GetPocLanguageList，2026-09-27）
})



const emit = defineEmits([
  'add-vuln', 'edit-vuln', 'clear-config', 'poc-validation',
  'save-default', 'load-default', 'save-vuln'
])


const activeTab: any             = ref('basic')
const expandedField: any         = ref('')
const currentRequestIndex: any   = ref(0)
const currentMatchRuleIndex: any = ref(0)

// 索引收敛（2026-10-16 用户报障"请求包卡片里全是空的 / 下拉框没默认选中第一个"）：
// 本面板是 v-show 常驻（不重建），索引会从上一个 POC 带过来 —— 上一个 POC 停在第 3 个包、
// 新 POC 只有 1 个包时，下拉框 :value 匹配不到 option（空白）、请求包卡片因 safeCurrentRequest
// 为 null 被 v-if 隐藏。这里统一收口：**切 POC 回第一项；同一 POC 内列表变短只夹取越界索引**
// （新增后索引指向新项是期望行为，不能被复位掉）。
watch(
  () => [
    String(props.VulnConf?.VulnIde || ''),
    (props.VulnConf?.RequestConfigs || []).length,
    (props.VulnConf?.MatchRules || []).length,
  ] as const,
  ([ide, reqLen, matchLen], prev) => {
    if (!prev || ide !== prev[0]) {
      currentRequestIndex.value = 0
      currentMatchRuleIndex.value = 0
      return
    }
    currentRequestIndex.value = clampListIndex(currentRequestIndex.value, reqLen)
    currentMatchRuleIndex.value = clampListIndex(currentMatchRuleIndex.value, matchLen)
  })

function expandField(fieldName: string) {
  expandedField.value = fieldName
  nextTick(() => {
    document.querySelectorAll('.vuln-list-field-textarea.vuln-list-expanded').forEach((el: any) => {
      if (!el.closest('.vuln-list-form-single-col')) el.style.height = '220px'
    })
    document.querySelectorAll('.vuln-list-field-textarea:not(.vuln-list-expanded)').forEach((el: any) => {
      if (!el.closest('.vuln-list-form-single-col')) el.style.height = '80px'
    })
  })
}
function collapseField() {
  setTimeout(() => {
    expandedField.value = ''
    document.querySelectorAll('.vuln-list-field-textarea').forEach((el: any) => {
      if (!el.closest('.vuln-list-form-single-col')) el.style.height = '80px'
    })
  }, 150)
}

const EMPTY_REQUEST = (): any => ({
  Method: 'GET', Url: '', Headers: '', PostData: '', AdditionalParams: '', Remark: '',
  ExecuteCondition: '', Payloads: [], PayloadVar: '', PayloadNoStop: false,
  Unsafe: false, ReuseConn: ''
})
const EMPTY_MATCH_RULE = (): any => ({
  // ResponseIndex 默认 -100 =「不判断」（任意一个包命中即可；2026-11-07 用户口径，
  // 对齐专项规则先例）——此前默认 0（仅第 1 个包），多步 POC 下注入包在第 2 步时会漏判
  MatchType: 'text', ResponseIndex: -100, Target: 'body', Condition: 'contains', Content: '',
  Logic: 'and', AdditionalParams: '', BaselineIndex: 0, DeltaMs: 0, OobWaitMs: 0,
  // 2026-10-29：默认不区分大小写、不限制返回包类型（零值不写回 YAML）
  CaseSensitive: false, ResponseType: ''
})



function addRequest() {
  if (!props.VulnConf.RequestConfigs) {
    props.VulnConf.RequestConfigs = []
  }

  // 1. 向数组添加新包
  props.VulnConf.RequestConfigs.push(EMPTY_REQUEST())

  // 2. 自动跳转到新添加的那一个包（索引是长度减1）
  currentRequestIndex.value = props.VulnConf.RequestConfigs.length - 1

  console.log('已新增请求包，当前总数:', props.VulnConf.RequestConfigs.length)
}

function deleteRequest() {
  if (props.VulnConf.RequestConfigs.length <= 1) return
  props.VulnConf.RequestConfigs.splice(currentRequestIndex.value, 1)
  if (currentRequestIndex.value >= props.VulnConf.RequestConfigs.length) {
    currentRequestIndex.value = props.VulnConf.RequestConfigs.length - 1
  }
}
function addMatchRule() {
  props.VulnConf.MatchRules.push(EMPTY_MATCH_RULE())
  currentMatchRuleIndex.value = props.VulnConf.MatchRules.length - 1
}
function deleteMatchRule() {
  if (props.VulnConf.MatchRules.length <= 1) return
  props.VulnConf.MatchRules.splice(currentMatchRuleIndex.value, 1)
  if (currentMatchRuleIndex.value >= props.VulnConf.MatchRules.length) {
    currentMatchRuleIndex.value = props.VulnConf.MatchRules.length - 1
  }
}
</script>

<style src="@/components/css/VulnList/Vuln_Config_Panel.css" scoped></style>