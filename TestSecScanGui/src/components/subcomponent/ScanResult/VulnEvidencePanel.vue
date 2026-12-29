<!--文件名:VulnEvidencePanel.vue-->
<!--
  漏洞证据面板（2026-10-16）：把「命中内容高亮」与「判定规则」两块合一的只读展示组件。

  为什么单独成组件：「问题描述」页与「纯文本」页都要把这两块放在**顶部**
  （用户口径：命中内容高亮/匹配公式/命中关键字放最顶部，判定规则紧随其下方），
  两处各写一份必然漂移 —— 尤其是判定规则的枚举映射、响应包范围、无留痕降级三个分支。

  数据来源：ScanResult.vue 把控制器下发的 VulnerabilityDetail 映射成 selectedUrlData
  （sensitiveText/sensitiveKeywords/sensitiveMatchRule/matchEvidence），
  整形与文案映射见 js/utils/vulnJudge.ts 与 CLAUDE.md 3.671/3.672。
-->
<template>
  <div class="vuln-evidence">
    <!-- ⓪ POC判定提示（2026-12-16）：模板声明的判定原理 + 关键片段**渲染值**（与实际发出的请求
         同一渲染上下文，逐字节一致）。模板未声明时按 HitPayload / 命中留痕自动兜底组装。 -->
    <div v-if="pocJudgeSentence" class="ev-block">
      <div class="ev-title">{{ $t('VulnDetail.PocJudge.Title') }}</div>
      <div class="ev-body">
        <div class="poc-judge-sentence">
          <span v-if="pocJudgeKindLabel" class="judge-tag poc-judge-kind">{{ pocJudgeKindLabel }}</span>
          {{ pocJudgeParts.before }}<code v-if="pocJudgeParts.code" class="judge-code judge-code-hit">{{ pocJudgeParts.code }}</code>{{ pocJudgeParts.after }}
        </div>
      </div>
    </div>

    <!-- ① 命中内容高亮：原文片段按命中关键字高亮 + 匹配公式 + 命中关键字 -->
    <div v-if="sensitiveText" class="ev-block">
      <div class="ev-title">{{ $t('VulnDetail.Plain.HitHighlight') }}</div>
      <div class="ev-body">
        <!-- 小片段直接高亮；大片段虚拟滚动逐行渲染，完整内容不截断 -->
        <pre v-if="sensitiveText.length <= EVIDENCE_INLINE_MAX" class="ev-code"><span v-html="sensitiveHighlighted"></span></pre>
        <div v-else class="ev-code ev-code-v">
          <VirtualCodeViewer
            :lines="sensitiveLines"
            :hit-ranges-fn="sensitiveRangesForLine"
            :show-line-numbers="false"
            row-class="ev-code-line"
          />
        </div>
        <div v-if="sensitiveMatchRule" class="ev-meta">{{ $t('VulnDetail.Plain.MatchFormula') }}{{ sensitiveMatchRule }}</div>
        <div v-if="sensitiveKeywords.length" class="ev-meta">
          {{ $t('VulnDetail.Plain.HitKeywords') }}
          <span v-for="k in sensitiveKeywords" :key="k" class="ev-kw">{{ k }}</span>
        </div>
      </div>
    </div>

    <!-- ② 判定规则：扫描器凭什么判定这是漏洞（哪条规则、匹配什么部位、匹配到什么内容） -->
    <div class="ev-block">
      <div class="ev-title">{{ $t('VulnDetail.Judge.Title') }}</div>
      <div class="ev-body">
        <template v-if="judgeRules.length">
          <div v-for="rule in judgeRules" :key="rule.index" class="judge-rule" :class="{ 'judge-rule-hit': rule.hit }">
            <div class="judge-rule-head">
              <span v-if="rule.logic && rule.index > 1" class="judge-logic">{{ rule.logic.toUpperCase() }}</span>
              <span class="judge-rule-no">{{ $t('VulnDetail.Judge.RuleN', { n: rule.index }) }}</span>
              <span class="judge-badge" :class="rule.hit ? 'is-hit' : 'is-miss'">
                {{ rule.hit ? $t('VulnDetail.Judge.Hit') : $t('VulnDetail.Judge.Miss') }}
              </span>
              <span v-if="rule.matchType" class="judge-tag">{{ judgeEnumText(JUDGE_MATCH_TYPE_KEYS, rule.matchType) }}</span>
              <span v-if="rule.target" class="judge-tag">{{ judgeEnumText(JUDGE_TARGET_KEYS, rule.target) }}</span>
              <span v-if="rule.condition" class="judge-tag">{{ judgeEnumText(JUDGE_CONDITION_KEYS, rule.condition) }}</span>
              <span class="judge-scope">{{ responseIndexText(rule.responseIndex) }}</span>
            </div>
            <div v-if="rule.content" class="judge-line">
              <span class="judge-line-label">{{ $t('VulnDetail.Judge.Expect') }}</span>
              <code class="judge-code">{{ rule.content }}</code>
            </div>
            <div v-if="rule.hit && rule.evidence" class="judge-line">
              <span class="judge-line-label">{{ $t('VulnDetail.Judge.Matched') }}</span>
              <code class="judge-code judge-code-hit">{{ rule.evidence }}</code>
            </div>
          </div>
        </template>
        <!-- 无逐条留痕时的兜底：检测器链路（敏感信息/应用错误/特权）给的是整条判定依据文本 -->
        <div v-else-if="sensitiveMatchRule" class="judge-basis">{{ $t('VulnDetail.Judge.Basis', { rule: sensitiveMatchRule }) }}</div>
        <div v-else class="judge-empty">{{ $t('VulnDetail.Judge.NoRule') }}</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import {
  JUDGE_CONDITION_KEYS,
  JUDGE_MATCH_TYPE_KEYS,
  JUDGE_TARGET_KEYS,
  highlightKeywords,
  normalizeMatchEvidence,
  responseIndexKind,
} from '@/components/js/utils/vulnJudge'
import VirtualCodeViewer from '@/components/common/VirtualCodeViewer.vue'
import { findHitRanges, mergeRanges, type CharRange } from '@/components/js/utils/codeHighlight'

const { t } = useI18n()
const props = defineProps<{
  selectedVulnerability: any
  selectedUrlData: any
}>()

// —— 命中内容高亮（关键字 <mark> 高亮，正则特殊字符转义） ——
const sensitiveText = computed(() => props.selectedUrlData?.sensitiveText || '')
const sensitiveKeywords = computed<string[]>(() => props.selectedUrlData?.sensitiveKeywords || [])
const sensitiveMatchRule = computed(() => props.selectedUrlData?.sensitiveMatchRule || '')
// 2026-10-21：完整内容不截断。小片段直接高亮；大片段用虚拟滚动逐行渲染 + 关键字 ranges。
const EVIDENCE_INLINE_MAX = 256 * 1024
const sensitiveHighlighted = computed(() => highlightKeywords(sensitiveText.value, sensitiveKeywords.value))
const sensitiveLines = computed<string[]>(() => sensitiveText.value ? sensitiveText.value.split('\n') : [])
/** 只对可视行计算命中区间（虚拟滚动时调用），避免打开大证据就预扫全文 */
function sensitiveRangesForLine(_lineNo: number, line: string): CharRange[] {
  const kws = sensitiveKeywords.value.filter((k) => k && k.length >= 2)
  if (!kws.length) return []
  let ranges: CharRange[] = []
  for (const kw of kws) ranges = ranges.concat(findHitRanges(line, kw))
  return ranges.length ? mergeRanges(ranges) : []
}

// —— 判定规则（扫描节点逐条采集的匹配留痕） ——
const judgeRules = computed(() => normalizeMatchEvidence(props.selectedUrlData?.matchEvidence))

// —— POC判定提示（2026-12-16）——
// 数据来源：引擎把命中步骤 RequestConfig.PayloadJudge* 的**渲染值**写进漏洞明细
//（与请求 URL 同一渲染上下文），ScanResult.vue 透传 payloadJudgeKind/Item/Hint + hitPayload。
const judgeKindRaw = computed(() => String(props.selectedUrlData?.payloadJudgeKind || '').trim().toLowerCase())
const judgeItemVal = computed(() => String(props.selectedUrlData?.payloadJudgeItem || '').trim())
const judgeHintVal = computed(() => String(props.selectedUrlData?.payloadJudgeHint || '').trim())
const hitPayloadVal = computed(() => String(props.selectedUrlData?.hitPayload || '').trim())

// 判定原理句式：kind → 语言包句式键（kind 未知时回退兜底句式）
const JUDGE_SENTENCE_KEYS: Record<string, string> = {
  rce: 'VulnDetail.PocJudge.SentenceRce',
  traversal: 'VulnDetail.PocJudge.SentenceTraversal',
  xss: 'VulnDetail.PocJudge.SentenceXss',
  ssrf: 'VulnDetail.PocJudge.SentenceSsrf',
  sqli: 'VulnDetail.PocJudge.SentenceSqli',
  'file-read': 'VulnDetail.PocJudge.SentenceFileRead',
  upload: 'VulnDetail.PocJudge.SentenceUpload',
  dnslog: 'VulnDetail.PocJudge.SentenceDnslog',
  oob: 'VulnDetail.PocJudge.SentenceOob',
  deserialize: 'VulnDetail.PocJudge.SentenceDeserialize',
  redirect: 'VulnDetail.PocJudge.SentenceRedirect',
}

/** 判定原理胶囊标签（复用编辑器侧枚举文案；未知 kind 显示原始标识） */
const pocJudgeKindLabel = computed(() => {
  const map: Record<string, string> = {
    rce: 'VulnReq.PayloadJudge.KindRce',
    traversal: 'VulnReq.PayloadJudge.KindTraversal',
    xss: 'VulnReq.PayloadJudge.KindXss',
    ssrf: 'VulnReq.PayloadJudge.KindSsrf',
    sqli: 'VulnReq.PayloadJudge.KindSqli',
    'file-read': 'VulnReq.PayloadJudge.KindFileRead',
    upload: 'VulnReq.PayloadJudge.KindUpload',
    dnslog: 'VulnReq.PayloadJudge.KindDnslog',
    oob: 'VulnReq.PayloadJudge.KindOob',
    deserialize: 'VulnReq.PayloadJudge.KindDeserialize',
    redirect: 'VulnReq.PayloadJudge.KindRedirect',
    custom: 'VulnReq.PayloadJudge.KindCustom',
  }
  const key = map[judgeKindRaw.value]
  if (!key) return ''
  return t(key)
})

/** 兜底 payload：模板未声明判定提示时，取命中 payload，其次第一条命中留痕的实际内容 */
function fallbackJudgePayload(): string {
  if (hitPayloadVal.value) return hitPayloadVal.value
  const ev = normalizeMatchEvidence(props.selectedUrlData?.matchEvidence)
  for (const r of ev) {
    if (r.hit && r.evidence) return String(r.evidence).trim()
  }
  return ''
}

/** 组装完整句子（保证永远有提示：未声明也自动生成，用户口径"未填写时需要自动处理"） */
const pocJudgeSentence = computed<string>(() => {
  const kind = judgeKindRaw.value
  const item = judgeItemVal.value
  if (kind === 'custom') {
    const hint = judgeHintVal.value
    if (hint && item) return t('VulnDetail.PocJudge.CustomWithItem', { hint, item })
    if (hint) return t('VulnDetail.PocJudge.CustomOnly', { hint })
  }
  const key = JUDGE_SENTENCE_KEYS[kind]
  if (key && item) return t(key, { item })
  // 兜底：kind 缺失 / 未知 / 关键片段未填
  const payload = fallbackJudgePayload()
  if (payload) return t('VulnDetail.PocJudge.Fallback', { payload })
  return ''
})

/** 把句子拆成 前文 + 关键片段(code 高亮) + 后文：片段落在句子里时用等宽高亮呈现 */
const pocJudgeParts = computed<{ before: string; code: string; after: string }>(() => {
  const sentence = pocJudgeSentence.value
  const needle = judgeItemVal.value || fallbackJudgePayload()
  if (!needle) return { before: sentence, code: '', after: '' }
  const pos = sentence.indexOf(needle)
  if (pos < 0) return { before: sentence, code: '', after: '' }
  return {
    before: sentence.slice(0, pos),
    code: needle,
    after: sentence.slice(pos + needle.length),
  }
})

// 协议枚举 → 界面文案：语言包缺该枚举键时回退显示原始标识符（新增匹配类型时不会显示空白）
const judgeEnumText = (keyMap: Record<string, string>, raw: string): string => {
  const key = keyMap[raw]
  if (!key) return raw
  const text = t(key)
  return text === key ? raw : text
}

// 响应包索引文案（-100=全部/-1=最后一个/0..n=指定，语义见 vulnJudge.responseIndexKind）
const responseIndexText = (index: number): string => {
  const d = responseIndexKind(index)
  if (d.kind === 'all') return t('VulnDetail.Judge.RespAll')
  if (d.kind === 'last') return t('VulnDetail.Judge.RespLast')
  return t('VulnDetail.Judge.RespIndex', { n: d.value + 1 })
}
</script>

<style scoped>
.vuln-evidence { margin-bottom: 14px; }
.ev-block { margin-bottom: 12px; }
.ev-title {
  font-size: 12px; font-weight: 600; color: #475569;
  padding: 8px 12px; background: #f8fafc; border: 1px solid #f1f5f9;
  border-radius: 6px 6px 0 0; border-bottom: none;
}
.ev-body {
  padding: 10px 12px; background: #f8fafc; border: 1px solid #f1f5f9;
  border-top: none; border-radius: 0 0 6px 6px;
}
.ev-code {
  padding: 10px 12px; margin: 0; border-radius: 6px;
  background: #1e293b; color: #e2e8f0; border: 1px solid #334155;
  font-family: 'JetBrains Mono', monospace; font-size: 12px; line-height: 1.7;
  white-space: pre-wrap; word-break: break-all;
  max-height: 360px; overflow: auto;
}
/* 大片段：虚拟滚动容器（固定高度，内部只渲染可视行） */
.ev-code-v {
  padding: 0;
  height: 360px;
  max-height: 360px;
  overflow: hidden;
  white-space: normal;
  word-break: normal;
}
.ev-code-v :deep(.ev-code-line) {
  display: flex; white-space: pre; padding: 0 10px;
}
.ev-code-v :deep(.tok-hit) {
  background: #fde68a; color: #111827; border-radius: 2px; padding: 0 1px;
}
.ev-meta { margin-top: 8px; font-size: 12px; color: #475569; }
.ev-kw {
  display: inline-block; margin: 2px 4px 2px 0; padding: 1px 8px; border-radius: 999px;
  background: #fef3c7; color: #92400e; font-size: 11px; font-weight: 600;
}
/* 命中关键字高亮：黄底红字，醒目且不影响阅读 */
:deep(.sensitive-hl) {
  background: #fde047; color: #b91c1c; border-radius: 3px; padding: 0 1px;
  font-weight: 600;
}
/* —— 判定规则 —— */
.judge-rule {
  padding: 8px 10px; margin-bottom: 8px; background: #fff;
  border: 1px solid #e2e8f0; border-left: 3px solid #cbd5e1; border-radius: 6px;
}
.judge-rule:last-child { margin-bottom: 0; }
.judge-rule-hit { border-left-color: #16a34a; }
.judge-rule-head { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.judge-rule-no { font-size: 12px; font-weight: 600; color: #334155; }
.judge-logic {
  padding: 0 6px; border-radius: 4px; background: #e0e7ff; color: #3730a3;
  font-size: 10px; font-weight: 700; letter-spacing: 0.5px;
}
.judge-badge { padding: 1px 8px; border-radius: 999px; font-size: 11px; font-weight: 600; }
.judge-badge.is-hit { background: #dcfce7; color: #15803d; }
.judge-badge.is-miss { background: #f1f5f9; color: #64748b; }
.judge-tag { padding: 1px 7px; border-radius: 4px; background: #eef2ff; color: #4338ca; font-size: 11px; }
.judge-scope { font-size: 11px; color: #64748b; }
.judge-line { display: flex; gap: 8px; margin-top: 6px; align-items: baseline; }
.judge-line-label { flex: none; font-size: 11px; color: #64748b; }
.judge-code {
  padding: 2px 8px; border-radius: 4px; background: #f1f5f9; color: #0f172a;
  font-family: 'JetBrains Mono', monospace; font-size: 11px;
  white-space: pre-wrap; word-break: break-all;
}
.judge-code-hit { background: #fef9c3; color: #854d0e; }
.judge-basis { font-size: 12px; color: #334155; white-space: pre-wrap; word-break: break-all; }
.judge-empty { font-size: 12px; color: #94a3b8; }
/* —— POC判定提示 —— */
.poc-judge-sentence { font-size: 12px; color: #334155; line-height: 1.9; word-break: break-all; }
.poc-judge-kind { margin-right: 8px; font-weight: 600; }
</style>
