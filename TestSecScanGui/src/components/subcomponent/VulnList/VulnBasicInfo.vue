<template>
  <div class="vuln-list-config-content">
    <!-- 多语言编辑条（2026-09-27 单文件多语言）：语言下拉只作用于 Name/Description/Solution/AffectedProducts
         四个语言相关字段；等级/编号/请求包/匹配规则等语言无关字段不受影响。
         字段标签旁的语言胶囊**始终显示**（含基准语言「中文」——软件语言为其它语言的用户也能看出该字段
         填的是哪种语言的内容；语言自名是数据不进语言包），且显示在标签文字**下方**（块级换行，
         不与标签同行挤压——90px 标签列放不下"标签+胶囊"，同行会把标签文字挤出显示区） -->
    <div class="vuln-list-lang-bar">
      <label class="vuln-list-lang-label">{{ $t('VulnCfg.Lang.Label') }}</label>
      <select v-model="editLang" class="vuln-list-lang-select">
        <option v-for="code in langOptions" :key="code" :value="code">
          {{ langLabel(code) }}{{ isLangTranslated(props.VulnConf, code) ? ' ✓' : (code === baseLang ? '' : ` (${$t('VulnCfg.Lang.Untranslated')})`) }}
        </option>
      </select>
      <!-- 漏洞ID 标签（2026-12-16，用户需求）：编辑既有 POC 时在语言下拉后展示模板的 VulnIde，点击可复制 -->
      <span
        v-if="vulnIdeValue"
        class="vuln-list-vulnide-tag"
        :class="{ 'vuln-list-vulnide-tag-copied': copiedIde }"
        :title="`${$t('VulnBasic.Field.VulnIdeLabel')}: ${vulnIdeValue}（${$t('VulnBasic.Field.VulnIdeCopyTip')}）`"
        @click="copyVulnIde"
      >
        <svg class="vuln-list-vulnide-tag-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.59 13.41 13.42 20.58a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/><circle cx="7" cy="7" r="1.2" fill="currentColor" stroke="none"/></svg>
        <span class="vuln-list-vulnide-tag-label">{{ $t('VulnBasic.Field.VulnIdeLabel') }}</span>
        <code class="vuln-list-vulnide-tag-value">{{ vulnIdeValue }}</code>
        <span v-if="copiedIde" class="vuln-list-vulnide-tag-copied-hint">{{ $t('VulnBasic.Field.VulnIdeCopied') }}</span>
      </span>
      <span v-if="editLang !== baseLang" class="vuln-list-lang-base-tag">{{ $t('VulnCfg.Lang.BaseLang') }}: {{ langLabel(baseLang) }}</span>
      <button
        v-if="editLang !== baseLang && hasUntranslatedFields"
        class="vuln-list-lang-copy-btn"
        :title="$t('VulnCfg.Lang.CopyFromBaseTip')"
        @click="copyFromBase"
      >
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
        {{ $t('VulnCfg.Lang.CopyFromBase') }}
      </button>
    </div>

    <div class="vuln-list-config-group">
      <div class="vuln-list-group-header">
        <svg class="vuln-list-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>
        <h4 class="vuln-list-group-title">{{ $t('VulnBasic.Section.Required') }}</h4>
      </div>
      <div class="vuln-list-group-body">
        <div class="vuln-list-form-grid">
          <!-- 测试深度（2026-10-26 主机模板隐藏）：single-domain/single-dir/pack 是 Web POC
               的 URL 测试深度语义（节点 ConvertPackByDepth/进度估算消费），主机协议探针无此概念 -->
          <div v-if="!isHostTpl" class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.TestDepth') }}</label>
            <select v-model="props.VulnConf.TestDepth" class="vuln-list-field-input">
              <option value="single-domain">{{ $t('VulnBasic.Scan.Domain') }}</option>
              <option value="single-dir">{{ $t('VulnBasic.Scan.Directory') }}</option>
              <option value="pack">{{ $t('VulnBasic.Label.FullPacketReplace') }}</option>
            </select>
          </div>
          <!-- 特权漏洞（2026-10-26 主机模板隐藏）：PrivilegeVuln 只在 Web POC 验证/指纹链路消费 -->
          <div v-if="!isHostTpl" class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.Privileged') }}</label>
            <select v-model="props.VulnConf.PrivilegeVuln" class="vuln-list-field-input">
              <option :value="1">{{ $t('common.yes') }}</option>
              <option :value="0">{{ $t('common.no') }}</option>
            </select>
          </div>
          <!-- 漏洞可信度（2026-10-26 主机模板隐藏）：Confidence 只进 Web 漏洞产出（scanInit/scanner），
               主机漏洞产出的可信度由节点按链路写死（CVE 命中 95 / 弱口令 100）。
               2026-10-29 用户要求：测试深度/特权漏洞/置信度集中在必选信息最前面。 -->
          <div v-if="!isHostTpl" class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('common.confidence') }}</label>
            <input v-model.number="props.VulnConf.Confidence" type="number" min="1" max="100"
                   class="vuln-list-field-input" placeholder="1-100" :title="$t('VulnBasic.Ph.Confidence')" />
          </div>
          <!-- 检测方式（2026-11-01）：real-poc=真实 POC 探测 / version-fingerprint=版本指纹检测。
               随命中明细上报（VulnerabilityDetail.DetectMethod），详情页按此标注并给版本指纹类提供 AI 验证入口 -->
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.DetectMethod') }}</label>
            <select v-model="props.VulnConf.DetectMethod" class="vuln-list-field-input">
              <option value="real-poc">{{ $t('VulnDetail.DetectMethod.RealPoc') }}</option>
              <option value="version-fingerprint">{{ $t('VulnDetail.DetectMethod.VersionFingerprint') }}</option>
            </select>
          </div>
          <!-- 扫描类别（2026-10-26 移除编辑器切换）：类别由所在页面决定——主机漏洞模板页新增/保存
               强制 host、漏洞配置页创建为 web，控制器/节点按类别路由匹配；手动切换会让模板携带
               错误形态的字段（如主机模板带 HostProbe 却按 Web POC 扫描），造成不兼容。列表有
               「模版分类」胶囊列展示，无需在表单里切换 -->
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.VulnLevel') }}</label>
            <select v-model="props.VulnConf.Level" class="vuln-list-field-input">
              <option value="low">{{ $t('common.levelLowFull') }}</option>
              <option value="medium">{{ $t('common.levelMediumFull') }}</option>
              <option value="high">{{ $t('common.levelHighFull') }}</option>
              <option value="critical">{{ $t('common.levelCritical') }}</option>
            </select>
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.VulnNo') }}</label>
            <input v-model="props.VulnConf.CVEId" type="text" class="vuln-list-field-input" :placeholder="$t('VulnBasic.Ph.VulnNo')">
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">
              {{ $t('common.vulnName') }}
              <span class="vuln-list-lang-field-tag">{{ langLabel(editLang) }}</span>
            </label>
            <!-- 语言相关字段：绑定当前语言块；未翻译时占位符显示基准语言内容 -->
            <input v-model="langTextModel.Name" type="text" class="vuln-list-field-input" :placeholder="baseText.Name || $t('VulnBasic.Ph.VulnName')">
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnList.Field.VerifyStatus') }}</label>
            <select v-model="props.VulnConf.Verification" class="vuln-list-field-input">
              <option value="verified">{{ $t('common.verified') }}</option>
              <option value="unverified">{{ $t('common.unverified') }}</option>
              <option value="testing">{{ $t('common.testing') }}</option>
            </select>
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.Enabled') }}</label>
            <select v-model="props.VulnConf.Enabled" class="vuln-list-field-input">
              <option :value="true">{{ $t('common.enabled') }}</option>
              <option :value="false">{{ $t('common.disabled') }}</option>
            </select>
          </div>
        </div>
      </div>
    </div>

    <div class="vuln-list-config-group">
      <div class="vuln-list-group-header">
        <svg class="vuln-list-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2a10 10 0 1 0 10 10"/><path d="M12 2v10l7 4"/><circle cx="12" cy="12" r="3"/></svg>
        <h4 class="vuln-list-group-title">{{ $t('VulnBasic.Section.Applicability') }}</h4>
      </div>
      <div class="vuln-list-group-body">
        <div class="vuln-list-form-grid">
          <!-- 适用语言（仅 Web 模板，2026-10-25：主机模板隐藏——Web 语言维度对主机组件模板无意义） -->
          <div v-if="!isHostTpl" class="vuln-list-field-item vuln-list-field-item-full">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.Lang') }}</label>
            <div class="vuln-list-applicability-checks">
              <label class="vuln-list-applicability-check">
                <input type="checkbox" class="vuln-list-checkbox" :checked="isLangAll" @change="toggleLangAll(eventChecked($event))">
                <span>{{ $t('VulnBasic.Lang.All') }}</span>
              </label>
              <label v-for="lang in LANG_OPTIONS" :key="lang" class="vuln-list-applicability-check">
                <input type="checkbox" class="vuln-list-checkbox" :checked="hasLang(lang)" :disabled="isLangAll" @change="toggleLang(lang, eventChecked($event))">
                <span>{{ langDisplay(lang) }}</span>
              </label>
            </div>
          </div>
          <!-- 适用环境：Web=技术栈（Tech，datalist 文本输入）/ 主机=适用组件（Tech，两级分类多选器
               2026-10-25：自绘下拉 左分类→右组件宫格，多选+chips+自定义输入；同一 Tech 字段承载） -->
          <div v-if="isHostTpl" class="vuln-list-field-item vuln-list-field-item-full">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.TechHost') }}</label>
            <HostComponentPicker v-model="props.VulnConf.Tech" @update:model-value="markApplicabilityEdited" />
          </div>
          <div v-else class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.Tech') }}</label>
            <input v-model="techText" type="text" class="vuln-list-field-input" list="vuln-tech-suggestions"
                   :placeholder="$t('VulnBasic.Ph.Tech')">
            <datalist id="vuln-tech-suggestions">
              <option v-for="t in TECH_SUGGESTIONS" :key="t" :value="t"></option>
            </datalist>
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.Tags') }}</label>
            <input v-model="tagText" type="text" class="vuln-list-field-input" :placeholder="$t('VulnBasic.Ph.Tags')">
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.TagStatus') }}</label>
            <select v-model="tagStatus" class="vuln-list-field-input">
              <option value="untagged">{{ $t('VulnBasic.TagStatus.Untagged') }}</option>
              <option value="auto">{{ $t('VulnBasic.TagStatus.Auto') }}</option>
              <option value="ai">{{ $t('VulnBasic.TagStatus.Ai') }}</option>
              <option value="manual">{{ $t('VulnBasic.TagStatus.Manual') }}</option>
              <option value="reviewed">{{ $t('VulnBasic.TagStatus.Reviewed') }}</option>
            </select>
          </div>
        </div>
        <!-- 提示按模板类别分流：Web 说明语言/框架/标签口径；主机只说明适用组件——
             「通用 POC 勾选全部语言」「指纹过滤」等语义对主机协议探针不适用（2026-10-29） -->
        <div class="vuln-list-applicability-hint">
          {{ isHostTpl ? $t('VulnBasic.Hint.ApplicabilityHost') : $t('VulnBasic.Hint.Applicability') }}
        </div>
      </div>
    </div>

    <div class="vuln-list-config-group">
      <div class="vuln-list-group-header">
        <svg class="vuln-list-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
        <h4 class="vuln-list-group-title">{{ $t('VulnBasic.Section.Optional') }}</h4>
      </div>
      <div class="vuln-list-group-body">
        <div class="vuln-list-form-grid">
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('common.author') }}</label>
            <input v-model="props.VulnConf.Author" type="text" class="vuln-list-field-input" :placeholder="$t('VulnBasic.Ph.Author')">
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">CWE-ID</label>
            <input v-model="props.VulnConf.CweId" type="text" class="vuln-list-field-input" :placeholder="$t('VulnBasic.Ph.Cwe')">
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnWasm.Field.Cvss') }}</label>
            <input v-model="props.VulnConf.CvssScore" type="number" class="vuln-list-field-input" min="0" max="10" step="0.1" placeholder="0.0-10.0">
          </div>
          <!-- 模板指纹（2026-10-26 主机模板隐藏）：Fingerprint 只进 POC 商店上传/检索文本，主机模板无此语义 -->
          <div v-if="!isHostTpl" class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnWasm.Field.Fingerprint') }}</label>
            <input v-model="props.VulnConf.Fingerprint" type="text" class="vuln-list-field-input" :placeholder="$t('VulnBasic.Ph.Fingerprint')">
          </div>
          <div class="vuln-list-field-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.CvssVector') }}</label>
            <input v-model="props.VulnConf.CvssVector" type="text" class="vuln-list-field-input" :placeholder="$t('VulnBasic.Ph.CvssVector')">
          </div>
        </div>
        <div class="vuln-list-textarea-grid">
          <div class="vuln-list-textarea-item">
            <label class="vuln-list-field-label">
              {{ $t('VulnWasm.Field.AffectedProduct') }}
              <span class="vuln-list-lang-field-tag">{{ langLabel(editLang) }}</span>
            </label>
            <textarea v-model="langTextModel.AffectedProducts"
                      class="vuln-list-field-textarea" :class="{ 'vuln-list-expanded': expandedField === 'AffectedProducts' }"
                      :placeholder="baseText.AffectedProducts"
                      @focus="$emit('expand-field', 'AffectedProducts')" @blur="$emit('collapse-field')"></textarea>
          </div>
          <div class="vuln-list-textarea-item">
            <label class="vuln-list-field-label">
              {{ $t('common.vulnDesc') }}
              <span class="vuln-list-lang-field-tag">{{ langLabel(editLang) }}</span>
            </label>
            <textarea v-model="langTextModel.Description"
                      class="vuln-list-field-textarea" :class="{ 'vuln-list-expanded': expandedField === 'Description' }"
                      :placeholder="baseText.Description"
                      @focus="$emit('expand-field', 'Description')" @blur="$emit('collapse-field')"></textarea>
          </div>
          <div class="vuln-list-textarea-item">
            <label class="vuln-list-field-label">
              {{ $t('common.fixAdvice') }}
              <span class="vuln-list-lang-field-tag">{{ langLabel(editLang) }}</span>
            </label>
            <textarea v-model="langTextModel.Solution"
                      class="vuln-list-field-textarea" :class="{ 'vuln-list-expanded': expandedField === 'Solution' }"
                      :placeholder="baseText.Solution"
                      @focus="$emit('expand-field', 'Solution')" @blur="$emit('collapse-field')"></textarea>
          </div>
          <div class="vuln-list-textarea-item">
            <label class="vuln-list-field-label">{{ $t('VulnBasic.Field.ReferenceLink') }}</label>
            <textarea v-model="props.VulnConf.References"
                      class="vuln-list-field-textarea" :class="{ 'vuln-list-expanded': expandedField === 'References' }"
                      :placeholder="$t('VulnBasic.Ph.ReferenceLinks')"
                      @focus="$emit('expand-field', 'References')" @blur="$emit('collapse-field')"></textarea>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import { isLangTranslated, POC_LANG_FALLBACK, pocLangLabel, sortedLangCodes } from '@/utils/vulnLang.ts'
import HostComponentPicker from '@/components/subcomponent/VulnList/HostComponentPicker.vue'

const { locale } = useI18n()
const props = withDefaults(defineProps<{
  VulnConf?: any
  expandedField?: string
  pocLanguages?: string[] //POC 支持语言清单（控制器 GetPocLanguageList 下发，2026-09-27）
}>(), {
  VulnConf: () => ({}),
  expandedField: '',
  pocLanguages: () => ['cn', 'en']
})

defineEmits(['expand-field', 'collapse-field'])

// ── 多语言编辑状态 ──────────────────────────────────────────────
// 语言下拉清单 = 控制器语言清单 ∪ 当前 POC 已有翻译的语言（保证已有翻译始终可编辑），
// 默认选中当前软件语言（与「关于 > 软件语言」一致；该语言不在清单时回落基准语言 cn）。
const editLang = ref<string>('')
const baseLang = computed<string>(() => props.VulnConf?.DefaultLanguage || POC_LANG_FALLBACK)

// 漏洞ID 标签（2026-12-16）：展示当前编辑 POC 的 VulnIde，点击复制
const vulnIdeValue = computed<string>(() => String(props.VulnConf?.VulnIde ?? '').trim())
const copiedIde = ref<boolean>(false)
let copiedIdeTimer: any = null
function copyVulnIde(): void {
  const val = vulnIdeValue.value
  if (!val) return
  try {
    if (navigator?.clipboard?.writeText) {
      navigator.clipboard.writeText(val).catch(() => {})
    } else {
      const ta = document.createElement('textarea')
      ta.value = val
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
  } catch { /* 复制失败忽略，标签本身仍可见 */ }
  copiedIde.value = true
  if (copiedIdeTimer) clearTimeout(copiedIdeTimer)
  copiedIdeTimer = setTimeout(() => { copiedIde.value = false }, 1200)
}

const langOptions = computed<string[]>(() => {
  const set = new Set<string>([
    ...(Array.isArray(props.pocLanguages) ? props.pocLanguages : []),
    ...sortedLangCodes(props.VulnConf?.Languages),
    baseLang.value
  ])
  return Array.from(set)
})

// 语言显示名：语言自名表（数据，各界面语言一致；未登记语言码原样显示）
function langLabel(code: string): string {
  return pocLangLabel(code)
}

// 默认选中：当前软件语言在清单里就用它，否则基准语言
watch(
  [langOptions, () => props.VulnConf?.VulnIde],
  () => {
    if (!editLang.value || !langOptions.value.includes(editLang.value)) {
      const ui = String(locale.value || '')
      editLang.value = langOptions.value.includes(ui) ? ui : baseLang.value
    }
  },
  { immediate: true, deep: false }
)

// 软件语言切换时编辑语言跟随主程序（「关于 > 软件语言」）：本组件常驻挂载（v-show），
// 首次挂载后 editLang 已定格，必须显式监听 locale 才能在切语言后跟随；
// 新语言不在清单（控制器未提供该语言包）时保持当前选择
watch(locale, (ui) => {
  const code = String(ui || '')
  if (code && langOptions.value.includes(code)) {
    editLang.value = code
  }
})

// 当前语言块的 v-model 绑定（get/set 直写 VulnConf.Languages[editLang]，空块懒创建）
function langBlock(): any {
  const conf: any = props.VulnConf
  if (!conf.Languages || typeof conf.Languages !== 'object') conf.Languages = {}
  if (!conf.Languages[editLang.value] || typeof conf.Languages[editLang.value] !== 'object') {
    conf.Languages[editLang.value] = { Name: '', Description: '', Solution: '', AffectedProducts: '' }
  }
  return conf.Languages[editLang.value]
}
const langTextModel = computed<any>({
  get: () => langBlock(),
  set: () => {}
})

// 基准语言文本（占位符展示：当前语言未翻译时提示基准语言内容，读取时按回退链取）
const baseText = computed<any>(() => props.VulnConf?.Languages?.[baseLang.value] || {})

// 当前语言是否存在未翻译字段（决定"从基准语言复制"按钮是否显示）
const hasUntranslatedFields = computed<boolean>(() => {
  if (editLang.value === baseLang.value) return false
  const cur = langBlock()
  const base = baseText.value
  return ['Name', 'Description', 'Solution', 'AffectedProducts'].some(k => !String(cur[k] || '').trim() && !!String(base[k] || '').trim())
})

// 从基准语言复制：只补当前语言为空的字段（不覆盖已翻译内容），复制后仍标记未翻译状态由字段内容决定
function copyFromBase(): void {
  const base = baseText.value
  const block = langBlock()
  for (const k of ['Name', 'Description', 'Solution', 'AffectedProducts']) {
    if (!String(block[k] || '').trim() && base[k] !== undefined) {
      block[k] = base[k]
    }
  }
}

// ── 适用性标签（2026-10-22 网站指纹与 POC 智能过滤）─────────────────────
// 口径与后端 VulnFormYaml 的 Lang/Tech/Tags/TagStatus/TagSource 一致：
//   Lang/Tech 都为空 = 未标注，默认对所有站点生效；通用 POC 请勾选「全部语言」。
//   同一维度内多值 OR；跨维度 AND；Tech 由后端按 app/server 分类比较。
// 2026-10-29 用户要求：适用语言清单补齐 Rust（与 PHP/ASP/ASP.NET/Java/Node.js/Python/Ruby/Go/Perl 并列）。
// all=全部语言（选中后其余语言复选框禁用）。后端按字符串比较，未知语言只是不会命中指纹语言。
const LANG_OPTIONS = ['php', 'asp', 'aspx', 'java', 'nodejs', 'python', 'ruby', 'go', 'perl', 'rust'] as const
const LANG_LABELS: Record<string, string> = {
  php: 'PHP', asp: 'ASP', aspx: 'ASP.NET', java: 'Java', nodejs: 'Node.js',
  python: 'Python', ruby: 'Ruby', go: 'Go', perl: 'Perl', rust: 'Rust'
}
const TECH_SUGGESTIONS = [
  'wordpress', 'woocommerce', 'joomla', 'drupal', 'dedecms', 'discuz', 'thinkphp', 'laravel',
  'spring', 'spring-boot', 'struts2', 'shiro', 'weblogic', 'tomcat', 'jboss', 'jenkins',
  'confluence', 'jira', 'gitlab', 'seeyon', 'weaver', 'yonyou', 'tongda', 'jinhe', 'landray',
  'finereport', 'sharepoint', 'exchange', 'nginx', 'apache', 'iis'
]

// 主机漏洞模板的"适用组件"选择（2026-10-25 起改用 HostComponentPicker 两级分类多选器）：
// 组件清单与分类移入 HostComponentPicker.vue（Tech 字段本身 string[] 三端镜像不变，
// 此处仅替换交互——原 datalist 文本输入一次只能选一个，多选要手敲逗号）。

// 主机漏洞模板（ScanCategory=host）：适用环境区块按主机语义渲染（隐藏 Web 语言、Tech→适用组件）
const isHostTpl = computed<boolean>(() => (props.VulnConf?.ScanCategory || 'web') === 'host')

function eventChecked(e: Event): boolean {
  return !!(e.target as HTMLInputElement)?.checked
}

function langDisplay(lang: string): string {
  return LANG_LABELS[lang] || lang
}

function langList(): string[] {
  const v: any = props.VulnConf?.Lang
  return Array.isArray(v) ? v.map((x: any) => String(x).trim().toLowerCase()).filter(Boolean) : []
}

const isLangAll = computed<boolean>(() => langList().includes('all'))

function hasLang(lang: string): boolean {
  return !isLangAll.value && langList().includes(lang)
}

function markApplicabilityEdited(): void {
  const hasLangOrTech = langList().length > 0 || (Array.isArray(props.VulnConf?.Tech) && props.VulnConf.Tech.length > 0)
  props.VulnConf.TagStatus = hasLangOrTech ? 'manual' : 'untagged'
  props.VulnConf.TagSource = 'manual'
}

function toggleLangAll(checked: boolean): void {
  props.VulnConf.Lang = checked ? ['all'] : []
  markApplicabilityEdited()
}

function toggleLang(lang: string, checked: boolean): void {
  const next = new Set(langList().filter((x: string) => x !== 'all'))
  if (checked) next.add(lang)
  else next.delete(lang)
  props.VulnConf.Lang = Array.from(next)
  markApplicabilityEdited()
}

function splitTagText(v: string, lower: boolean): string[] {
  const parts = String(v || '').split(/[,，;；\s]+/)
  const out: string[] = []
  const seen = new Set<string>()
  for (const p of parts) {
    const s = lower ? p.trim().toLowerCase() : p.trim()
    if (!s || seen.has(s)) continue
    seen.add(s)
    out.push(s)
  }
  return out
}

const techText = computed<string>({
  get: () => (Array.isArray(props.VulnConf?.Tech) ? props.VulnConf.Tech.join(', ') : ''),
  set: (v: string) => {
    props.VulnConf.Tech = splitTagText(v, true)
    markApplicabilityEdited()
  }
})

const tagText = computed<string>({
  get: () => (Array.isArray(props.VulnConf?.Tags) ? props.VulnConf.Tags.join(', ') : ''),
  set: (v: string) => {
    props.VulnConf.Tags = splitTagText(v, false)
    markApplicabilityEdited()
  }
})

const tagStatus = computed<string>({
  get: () => String(props.VulnConf?.TagStatus || 'untagged').toLowerCase(),
  set: (v: string) => {
    props.VulnConf.TagStatus = v
    if (v !== 'untagged' && !props.VulnConf.TagSource) props.VulnConf.TagSource = 'manual'
  }
})
</script>

<style src="@/components/css/VulnList/VulnBasicInfo.css" scoped></style>
