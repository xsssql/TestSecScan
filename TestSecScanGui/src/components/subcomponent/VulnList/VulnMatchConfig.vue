<template>
  <div class="vuln-list-config-content vuln-list-config-content-fill">
    <div class="vuln-list-config-group vuln-list-config-group-fill">
      <div class="vuln-list-group-header">
        <svg class="vuln-list-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="3"/></svg>
        <h4 class="vuln-list-group-title">{{ $t('VulnMatch.Field.MatchRule') }}</h4>

        <div class="vuln-list-header-actions">
          <!-- 智能粘贴开关 -->
          <label class="vuln-list-smart-paste-label">
            <input type="checkbox" v-model="enableSmartPaste">
            <span>{{ $t('common.smartPaste') }}</span>
          </label>
          <HintIcon :text="$t('common.smartPasteHint')" />

          <select
              :value="effectiveIndex"
              @change="$emit('update:currentIndex', Number(($event.target as HTMLSelectElement).value))"
              class="vuln-list-form-select vuln-list-header-select"
          >

            <option
                v-for="(rule, index) in (props.VulnConf?.MatchRules || [])"
                :key="index"
                :value="index"
            >
              {{ $t('VulnMatch.RuleN', { n: Number(index) + 1 }) }}
            </option>
          </select>
          <HintIcon :text="$t('VulnMatch.Hint.RuleSelect')" />

          <button @click="$emit('add-rule')" class="vuln-list-btn vuln-list-btn-small vuln-list-btn-primary">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('CaResult.Compare.New') }}
          </button>

          <button @click="handleRemove" class="vuln-list-btn vuln-list-btn-small vuln-list-btn-danger">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
            {{ (props.VulnConf?.MatchRules || []).length <= 1 ? $t('common.clear') : $t('common.delete') }}
          </button>
        </div>
      </div>

      <div class="vuln-list-group-body" v-if="safeCurrentRule">
        <div class="vuln-list-form-single-col">
          <!-- 第一行：作用范围（选项随"请求包配置"的包数量动态生成） -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.Scope') }}</label>
            <select v-model="safeCurrentRule.ResponseIndex" class="vuln-list-field-input">
              <option v-for="opt in scopeOptions" :key="opt.value" :value="opt.value">
                {{ opt.labelKey ? $t(opt.labelKey, opt.labelParams || {}) : opt.value }}
              </option>
            </select>
            <HintIcon :text="scopeHint()" />
          </div>

          <!-- 第二行：匹配目标（选项与引擎 matchTarget 常量一一对应，见 vulnMatchOptions.ts） -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.MatchTarget') }}</label>
            <select v-model="safeCurrentRule.Target" class="vuln-list-field-input">
              <optgroup :label="$t('VulnMatch.Target.Response')">
                <option v-for="opt in targetOptions.response" :key="opt.value" :value="opt.value">
                  {{ opt.labelKey ? $t(opt.labelKey) : opt.value }}
                </option>
              </optgroup>
              <optgroup :label="$t('VulnMatch.Target.Request')">
                <option v-for="opt in targetOptions.request" :key="opt.value" :value="opt.value">
                  {{ opt.labelKey ? $t(opt.labelKey) : opt.value }}
                </option>
              </optgroup>
            </select>
            <HintIcon :text="targetHint()" />
          </div>

          <!-- 第三行：匹配方式 & 判定条件（条件选项按匹配方式白名单过滤） -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.Condition') }}</label>
            <div class="vuln-list-match-type-group">
              <select v-model="safeCurrentRule.MatchType" class="vuln-list-field-input" style="width: 120px;" @change="handleMatchTypeChange">
                <option value="text">{{ $t('VulnMatch.Field.TextSearch') }}</option>
                <option value="regex">{{ $t('common.regex') }}</option>
                <option value="hex">{{ $t('VulnMatch.Label.HexEncoded') }}</option>
                <!-- 引擎实际支持的匹配类型（原先 GUI 只有 text/regex/hex，打开 status/expr/time/oob
                     的模版时下拉框对不上值，保存会把规则静默改成错的类型） -->
                <option value="status">{{ $t('VulnMatch.Field.Status') }}</option>
                <option value="expr">{{ $t('VulnMatch.Field.Expr') }}</option>
                <option value="time">{{ $t('VulnMatch.Field.TimeCost') }}</option>
                <!-- 相似度比对（2026-10-22）：两个响应包互比，用于正常访问 vs 绕过头访问这类差异判据 -->
                <option value="similarity">{{ $t('VulnMatch.Field.Similarity') }}</option>
                <option value="oob">{{ $t('VulnMatch.Field.Oob') }}</option>
                <!-- XSS 判断（2026-12-22）：解析响应 HTML DOM，只有随机标记落在可执行上下文才命中 -->
                <option value="xss">{{ $t('VulnMatch.Field.XSS') }}</option>
              </select>
              <HintIcon :text="matchTypeHint()" />

              <select v-model="safeCurrentRule.Condition" class="vuln-list-field-input" @change="handleConditionChange">
                <option v-for="opt in conditionOptions" :key="opt.value" :value="opt.value">
                  {{ opt.labelKey ? $t(opt.labelKey) : opt.value }}
                </option>
              </select>
              <HintIcon :text="conditionHint()" />
            </div>
          </div>

          <!-- 第四行：基线包（仅耗时比对的"高于/低于基线耗时"需要；选第几个请求包作基线） -->
          <div v-if="isBaselineCompare" class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.BaselineStep') }}</label>
            <select v-model="safeCurrentRule.BaselineIndex" class="vuln-list-field-input">
              <option v-for="opt in baselineOptions" :key="opt.value" :value="opt.value">
                {{ opt.labelKey ? $t(opt.labelKey, opt.labelParams || {}) : opt.value }}
              </option>
            </select>
            <HintIcon :text="$t('VulnMatch.Hint.BaselineStep')" />
          </div>

          <!-- 耗时阈值回退（2026-10-23）：对比值写成毫秒整数时优先用对比值；
               旧模板把阈值写在 DeltaMs 里，这里保证它可见、可改，不会被 GUI 保存时悄悄丢掉。 -->
          <div v-if="currentMatchType === 'time'" class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.DeltaMs') }}</label>
            <input v-model.number="safeCurrentRule.DeltaMs"
                   type="number" min="0" step="50"
                   class="vuln-list-field-input vuln-list-field-input-short"
                   :placeholder="$t('VulnMatch.Ph.DeltaMs')">
            <HintIcon :text="$t('VulnMatch.Hint.DeltaMs')" />
          </div>

          <!-- 反连等待（2026-10-23）：仅 MatchType=oob 使用，0 = 默认 5000ms -->
          <div v-if="currentMatchType === 'oob'" class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.OobWaitMs') }}</label>
            <input v-model.number="safeCurrentRule.OobWaitMs"
                   type="number" min="0" step="1000"
                   class="vuln-list-field-input vuln-list-field-input-short"
                   :placeholder="$t('VulnMatch.Ph.OobWaitMs')">
            <HintIcon :text="$t('VulnMatch.Hint.OobWaitMs')" />
          </div>

          <!-- 规则变量定义（AdditionalParams）：引擎先求值本段，再渲染对比值，
               模板里常见的 `$payload=base64Decode(...)` / `$hit=contains(...)` 就写在这里。 -->
          <div class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.ExtraParams') }}</label>
            <CondEditor v-model="safeCurrentRule.AdditionalParams" mode="template"
                        :placeholder="$t('VulnMatch.Ph.ExtraParams')" :extra-vars="knownVars" />
            <HintIcon :text="$t('VulnMatch.Hint.ExtraParams')" />
          </div>

          <!-- 区分大小写 + 返回包要求（2026-10-29）：
               - 文本查找时同一行：区分大小写开关在左，返回包要求下拉紧随其后；
               - 正则/Hex/状态码只有返回包要求（它们不区分大小写），单独一行；
               - 行内不换行；下拉固定短宽度，选项文字过长时按 text-overflow: ellipsis 显示 …。 -->
          <div v-if="currentMatchType === 'text'" class="vuln-list-form-row-inline vuln-list-flags-row">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.CaseSensitive') }}</label>
            <label class="vuln-list-flag-check">
              <input v-model="safeCurrentRule.CaseSensitive" type="checkbox">
              <span>{{ $t('VulnMatch.CaseSensitive.Enable') }}</span>
            </label>
            <HintIcon :text="$t('VulnMatch.Hint.CaseSensitive')" />
            <template v-if="responseDependent">
              <span class="vuln-list-inline-sub">{{ $t('VulnMatch.Field.ResponseType') }}</span>
              <select v-model="safeCurrentRule.ResponseType" class="vuln-list-field-input vuln-list-select-inline">
                <option value="">{{ $t('VulnMatch.ResponseType.None') }}</option>
                <option value="json">{{ $t('VulnMatch.ResponseType.Json') }}</option>
                <option value="html">{{ $t('VulnMatch.ResponseType.Html') }}</option>
                <option value="binary">{{ $t('VulnMatch.ResponseType.Binary') }}</option>
              </select>
              <HintIcon :text="$t('VulnMatch.Hint.ResponseType')" />
            </template>
          </div>
          <div v-else-if="responseDependent" class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.ResponseType') }}</label>
            <select v-model="safeCurrentRule.ResponseType" class="vuln-list-field-input vuln-list-select-inline">
              <option value="">{{ $t('VulnMatch.ResponseType.None') }}</option>
              <option value="json">{{ $t('VulnMatch.ResponseType.Json') }}</option>
              <option value="html">{{ $t('VulnMatch.ResponseType.Html') }}</option>
              <option value="binary">{{ $t('VulnMatch.ResponseType.Binary') }}</option>
            </select>
            <HintIcon :text="$t('VulnMatch.Hint.ResponseType')" />
          </div>

          <!-- 第五行：匹配内容/对比值 (支持函数/变量自动提示，自定义表达式可写 AND/OR 多条件) -->
          <div class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.CompareValue') }}</label>
            <!-- 智能粘贴：多行文本按行分发给当前及后续规则的「对比值」（与请求包面板同款 onPasteTrigger）。
                 CondEditor 未声明 paste 事件 ⇒ 监听器经 attrs 落到其根元素，textarea 的原生 paste 冒泡上来即触发 -->
            <CondEditor v-model="safeCurrentRule.Content" mode="template"
                        :placeholder="contentPlaceholder"
                        :extra-vars="knownVars"
                        @paste="e => onPasteTrigger(e, 'Content')" />
            <HintIcon :text="$t('VulnMatch.Hint.CompareValue')" />
          </div>

          <!-- 第六行：逻辑关系 (AND/OR) -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnMatch.Field.RuleLogic') }}</label>
            <select v-model="safeCurrentRule.Logic" class="vuln-list-field-input">
              <option value="and">{{ $t('VulnMatch.Scope.And') }}</option>
              <option value="or">{{ $t('VulnMatch.Scope.Or') }}</option>
            </select>
            <HintIcon :text="logicHint()" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch } from 'vue'
import CondEditor from '@/components/subcomponent/VulnList/CondEditor.vue'
import HintIcon from '@/components/other/HintIcon.vue'
import {
  buildScopeOptions, buildBaselineOptions, buildTargetOptions, conditionOptionsFor, normMatchType, normCondition,
  isConditionAllowed, defaultConditionFor, isBaselineCompareCondition, normalizeSimilarityIndexes,
  scopeHintParts, matchTypeHintParts, targetHintParts, conditionHintParts, logicHintParts, contentPlaceholder as contentPlaceholderFor,
} from '@/components/js/utils/vulnMatchOptions.ts'
import type { HintParts } from '@/components/js/utils/vulnMatchOptions.ts'
import { collectTplVars } from '@/components/js/utils/condFuncs'


const { t } = useI18n()
const props = withDefaults(defineProps<{
  VulnConf?: any
  currentIndex?: number
  expandedField?: string
}>(), {
  VulnConf: () => ({ MatchRules: [] }),
  currentIndex: 0,
  expandedField: ''
})


const emit = defineEmits(['update:currentIndex', 'add-rule', 'delete-rule', 'expand-field', 'collapse-field'])

const enableSmartPaste = ref<boolean>(true)


// 安全获取当前规则
//
// `|| list[0]` 是**卡片永不空**的兜底（索引越界时旧实现会让卡片整块消失）；
// 下拉框另用 effectiveIndex 显示"实际正在编辑的那一条"，避免"下拉空白但表单在编辑第 1 条"
// 这种所见与所编辑不一致（2026-10-16 用户报障"下拉框应默认选中第一个"）。
const safeCurrentRule = computed<any>(() => {
  const list = props.VulnConf?.MatchRules || []
  return list[props.currentIndex] || list[0] || null
})

// 空 Logic 的语义是 AND（引擎 mergeRuleResult 的默认分支），但下拉框只有 and/or 两项，
// 空值会显示成空白 —— 用户会误以为"规则权重没配/丢了"（2026-10-20 用户报障）。
// 加载与切换规则时显式补 'and'，让模板里的组合方式**可见且可保存**。
function normalizeRuleLogic() {
  for (const r of (props.VulnConf?.MatchRules || [])) {
    if (!r) continue
    if (!String(r.Logic ?? '').trim()) r.Logic = 'and'
    // 2026-10-29：旧规则没有这两个键时显式补默认（不判断返回包类型 / 不区分大小写），
    // 保证下拉框稳定选中「不判断」，而不是 v-model 拿到 undefined 后的浏览器隐式首项。
    if (r.ResponseType === undefined || r.ResponseType === null) r.ResponseType = ''
    if (r.CaseSensitive === undefined || r.CaseSensitive === null) r.CaseSensitive = false
  }
}
normalizeRuleLogic()
watch(() => props.VulnConf, normalizeRuleLogic, { immediate: true })
watch(safeCurrentRule, (r) => {
  if (r && !String(r.Logic ?? '').trim()) r.Logic = 'and'
}, { immediate: true })

/** 下拉框展示用的索引：与 safeCurrentRule 取的是**同一个**下标（越界回第一项） */
const effectiveIndex = computed<number>(() => {
  const list = props.VulnConf?.MatchRules || []
  if (list[props.currentIndex]) return Number(props.currentIndex)
  return list.length > 0 ? 0 : Number(props.currentIndex || 0)
})

const reqConfigs = computed<any[]>(() => props.VulnConf?.RequestConfigs || [])
/** 请求包数量（作用范围/基线包的选项数量由它决定） */
const requestCount = computed<number>(() => reqConfigs.value.length)

/**
 * 匹配规则里可引用的变量（2026-12-20）：各请求步骤附加参数里定义的 `$name = ...`、payload 绑定变量，
 * 加上本条规则自己附加参数里定义的。引擎匹配阶段会带上请求期的变量快照，所以「请求里带
 * $xssMark、对比值里写 $xssMark」是成立的——此前编辑器不认识这些名字，引用即标红，像是写错了。
 */
const knownVars = computed<string[]>(() => {
  const own = collectTplVars(safeCurrentRule.value?.AdditionalParams)
  const vars: string[] = []
  for (const r of reqConfigs.value) {
    if (!r) continue
    for (const v of collectTplVars(r.AdditionalParams)) if (!vars.includes(v)) vars.push(v)
    if (Array.isArray(r.Payloads) && r.Payloads.length > 0) {
      const pv = String(r.PayloadVar || 'payload').replace(/^\$/, '').trim()
      if (pv && !vars.includes(pv)) vars.push(pv)
    }
  }
  for (const v of own) if (!vars.includes(v)) vars.push(v)
  return vars
})

// 匹配方式 / 判定条件的合法组合、选项生成、提示口径都在 vulnMatchOptions.ts（纯函数，可单测）：
// 那些规则是**引擎语义的镜像**，写错不报错、只会给出与界面所见不一致的判定，
// 所以单独成模块并用 tests/vulnMatchOptions.test.ts 钉死。
const currentMatchType = computed<string>(() => normMatchType(safeCurrentRule.value?.MatchType))
const currentCondition = computed<string>(() => normCondition(safeCurrentRule.value?.Condition))
/** 返回包要求只对依赖响应包的判据显示（time/oob/expr/similarity 不取响应内容） */
const responseDependent = computed<boolean>(() => !['time', 'oob', 'expr', 'similarity'].includes(currentMatchType.value))
const scopeOptions    = computed(() => buildScopeOptions(requestCount.value, safeCurrentRule.value?.ResponseIndex, currentMatchType.value))
const baselineOptions = computed(() => buildBaselineOptions(requestCount.value, safeCurrentRule.value?.BaselineIndex ?? 0))
const conditionOptions = computed(() => conditionOptionsFor(currentMatchType.value, currentCondition.value))
const targetOptions   = computed(() => buildTargetOptions(safeCurrentRule.value?.Target))
/** 耗时比对的"高于/低于基线耗时"需要基线包（固定阈值那两条不需要） */
const isBaselineCompare = computed<boolean>(() => isBaselineCompareCondition(currentMatchType.value, currentCondition.value))

/**
 * 匹配方式变更：当前判定条件若不属于新方式的合法集合，回落到该方式的默认条件。
 *
 * 为什么必须回落：留着非法组合（如 耗时比对 + 包含）会让"引擎实际怎么判"与界面所见不一致。
 */
function handleMatchTypeChange(): void {
  const rule = safeCurrentRule.value
  if (!rule) return
  const mt = normMatchType(rule.MatchType)
  if (!isConditionAllowed(mt, rule.Condition)) rule.Condition = defaultConditionFor(mt)
  // 耗时比对 / 相似度比对都需要基线步骤：缺省取第 1 步（"未注入 / 未绕过"的正常请求的常规位置）
  if ((mt === 'time' || mt === 'similarity') && (rule.BaselineIndex === undefined || rule.BaselineIndex === null)) {
    rule.BaselineIndex = 0
  }
  // 相似度比对额外收敛：目标包不能是 ALL、也不能与基线包是同一个包
  // （否则相似度恒 100%，similarity_lt 永远不命中，且界面上看不出错）。
  if (mt === 'similarity') {
    const idx = normalizeSimilarityIndexes(rule.ResponseIndex, rule.BaselineIndex, requestCount.value)
    rule.ResponseIndex = idx.responseIndex
    rule.BaselineIndex = idx.baselineIndex
  }
}

// 判断条件变更：选择"自定义表达式"时同步 MatchType=expr（对比值 Content 走 EvalExpr 多条件 AND/OR 求值）
function handleConditionChange() {
  if (!safeCurrentRule.value) return
  if (safeCurrentRule.value.Condition === 'expr') {
    safeCurrentRule.value.MatchType = 'expr'
  } else if (safeCurrentRule.value.MatchType === 'expr') {
    safeCurrentRule.value.MatchType = 'text'
  }
}

// ============================================================
// 提示气泡文案（一律在函数体内取 t()：切换语言才会重译；不能在模块顶层固化）
// ============================================================

/** 基础说明 + "当前选中项的含义"拼成一段（两部分都在函数内翻译） */
function composeHint(parts: HintParts): string {
  const base = t(parts.baseKey)
  return parts.curKey ? base + ' ' + t(parts.curKey, parts.params || {}) : base
}

function scopeHint(): string { return composeHint(scopeHintParts(requestCount.value, safeCurrentRule.value?.ResponseIndex, currentMatchType.value)) }
function matchTypeHint(): string { return composeHint(matchTypeHintParts(safeCurrentRule.value?.MatchType)) }
function targetHint(): string { return composeHint(targetHintParts(safeCurrentRule.value?.Target)) }
function conditionHint(): string { return composeHint(conditionHintParts(currentMatchType.value, safeCurrentRule.value?.Condition)) }
function logicHint(): string { return composeHint(logicHintParts(safeCurrentRule.value?.Logic)) }

/** 对比值占位提示（按条件给出该填什么） */
const contentPlaceholder = computed<string>(() => {
  const ph = contentPlaceholderFor(currentMatchType.value, currentCondition.value,
      safeCurrentRule.value?.Content, safeCurrentRule.value?.DeltaMs)
  return t(ph.key, ph.params || {})
})


// 处理删除或清空
function handleRemove() {
  const list = props.VulnConf?.MatchRules || []
  if (list.length <= 1) {
    const rule: any = list[0]
    if (rule) {
      rule.MatchType = 'text'
      rule.ResponseIndex = -100
      rule.Target = 'body'
      rule.Condition = 'contains'
      rule.Content = ''
      rule.Logic = 'and'
      rule.AdditionalParams = ''
      rule.BaselineIndex = 0
      rule.DeltaMs = 0
      rule.OobWaitMs = 0
    }
  } else {
    emit('delete-rule')
  }
}

const rules = computed(() => props.VulnConf?.MatchRules || [])

// 4. 智能多行粘贴填充逻辑（2026-10-17）
//
// ⚠️ 与请求包面板的 onPasteTrigger **逐行对齐**（同名、同签名、同守卫、同分发循环）：
// 两侧只有「往哪个数组分发」不同（那里是 RequestConfigs，这里是 MatchRules）。
// 对齐的理由：同一个勾选语义（`common.smartPasteHint` 写的是「按行自动分配给后续的请求包 /
// 匹配规则」），两份实现一旦分叉（一边过滤空行、一边不过滤；一边拦截原生粘贴、一边放行），
// 用户看到的就是「同一个开关在两个页签行为不一样」。
//
// 为什么原先没生效：只有勾选框与气球提示、模板里没有任何 @paste 绑定 ——
// 勾了之后粘贴走浏览器原生粘贴（整段塞进当前字段），开关形同虚设。
async function onPasteTrigger(event: ClipboardEvent, field: string): Promise<void> {
  if (!enableSmartPaste.value) return

  const clipboard = event.clipboardData
  if (!clipboard) return

  const text = clipboard.getData('text')
  const lines = text.split(/\r?\n/).filter((l: string) => l.trim() !== '')

  // 如果只有一行，按正常粘贴走
  if (lines.length <= 1) return

  // 拦截原生粘贴
  event.preventDefault()

  // 从「当前正在编辑的那一条」开始逐行填；不够就自动新增规则
  // （父组件 add-rule 是同步 push，故 rules.value 在同一轮里就能看到新项）
  const startIdx = props.currentIndex

  for (let i = 0; i < lines.length; i++) {
    const targetIdx = startIdx + i

    if (targetIdx >= rules.value.length) {
      emit('add-rule')
    }

    const targetRule = rules.value[targetIdx]
    if (targetRule) {
      targetRule[field] = lines[i]
    }
  }
}
</script>

<style scoped>
.vuln-list-smart-paste-label {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-right: 12px;
  cursor: pointer;
  user-select: none;
}
.vuln-list-smart-paste-label span {
  font-size: 12px;
  color: #666;
}
/* 匹配方式 + 判定条件（各自跟随提示图标）：与原先的内联 flex 布局等价，抽成类便于加提示 */
.vuln-list-match-type-group {
  display: flex;
  gap: 8px;
  flex: 1;
  align-items: center;
}

</style>

<style src="@/components/css/VulnList/VulnMatchConfig.css" scoped></style>
