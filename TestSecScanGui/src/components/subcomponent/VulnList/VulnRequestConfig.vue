<template>
  <div class="vuln-list-config-content vuln-list-config-content-fill">
    <div class="vuln-list-config-group vuln-list-config-group-fill">
      <div class="vuln-list-group-header">
        <svg class="vuln-list-group-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>
        <h4 class="vuln-list-group-title">{{ $t('common.requestPacketConfig') }}</h4>

        <div class="vuln-list-header-actions">
          <!-- 智能粘贴开关 -->
          <label class="vuln-list-smart-paste-label">
            <input type="checkbox" v-model="enableSmartPaste">
            <span>{{ $t('common.smartPaste') }}</span>
          </label>
          <HintIcon :text="$t('common.smartPasteHint')" />

          <select :value="effectiveIndex"
                  @change="$emit('update:currentIndex', Number(($event.target as HTMLSelectElement).value))"
                  class="vuln-list-form-select vuln-list-header-select">
            <option v-for="(req, index) in (props.VulnConf?.RequestConfigs || [])" :key="index" :value="index">
              {{ $t('common.requestPacketN', { n: Number(index) + 1 }) }}
            </option>
          </select>
          <HintIcon :text="reqSelectHint()" />

          <button @click="$emit('add-request')" class="vuln-list-btn vuln-list-btn-small vuln-list-btn-primary">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('CaResult.Compare.New') }}
          </button>

          <button @click="handleDeleteClick" class="vuln-list-btn vuln-list-btn-small vuln-list-btn-danger">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
            {{ (props.VulnConf?.RequestConfigs?.length || 0) <= 1 ? $t('common.clear') : $t('common.delete') }}
          </button>
        </div>
      </div>

      <div class="vuln-list-group-body" v-if="safeCurrentRequest">
        <div class="vuln-list-form-single-col">
          <!-- 请求方式 -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('common.requestMethod') }}</label>
            <div class="method-selector-group">
              <!-- 下拉框绑定内部状态 displayMethod -->
              <select v-model="displayMethod" class="vuln-list-field-input vuln-list-field-input-short">
                <option value="GET">GET</option>
                <option value="POST">POST</option>
                <option value="PUT">PUT</option>
                <option value="DELETE">DELETE</option>
                <option value="HEAD">HEAD</option>
                <option value="OPTIONS">OPTIONS</option>
                <option value="CUSTOM">{{ $t('ai.timeWindow.preset.custom') }}</option>
              </select>

              <!-- 当选中 CUSTOM 时，显示输入框 -->
              <!-- 重点：这里直接绑定 safeCurrentRequest.Method -->
              <input v-if="displayMethod === 'CUSTOM'"
                     v-model="safeCurrentRequest.Method"
                     type="text"
                     class="vuln-list-field-input custom-method-input"
                     placeholder="METHOD"
                     @blur="handleCustomBlur">

              <HintIcon :text="methodHint()" />
            </div>
          </div>

          <!-- 请求URL -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('common.requestUrl') }}</label>
            <!-- 2026-12-20：由裸 input 换成补全编辑器——此前只有「附加参数」支持 Ctrl+Q，
                 请求 URL 里想插 oobDomain()/随机串时没有任何入口。单行形态（rows=1）保持原输入框的高度。 -->
            <CondEditor v-model="safeCurrentRequest.Url" :rows="1" :min-height="0"
                        input-class="vuln-list-field-input" placeholder="如: /api/test"
                        @paste="e => onPasteTrigger(e, 'Url')"
                        :extra-vars="tplVars" />
            <HintIcon :text="$t('VulnReq.Hint.Url')" />
          </div>

          <!-- 发送方式（2026-12-26）：原始报文 + 连接复用。
               勾选「原始报文」后本步骤的 POST 数据要写完整请求原文，引擎按字节直发（不经 HTTP 客户端规范化），
               HTTP 请求走私等需要发畸形/粘包报文的检测靠它；「复用上一连接」在同一条 TCP 连接上继续写。 -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('VulnReq.Field.ReuseConn') }}</label>
            <label class="vuln-list-smart-paste-label">
              <input type="checkbox" v-model="safeCurrentRequest.Unsafe" @change="onUnsafeChange">
              <span>{{ $t('VulnReq.Field.Unsafe') }}</span>
            </label>
            <HintIcon :text="$t('VulnReq.Hint.Unsafe')" />
            <template v-if="safeCurrentRequest.Unsafe">
              <select v-model="safeCurrentRequest.ReuseConn" class="vuln-list-field-input vuln-list-field-input-short">
                <option value="">{{ $t('VulnReq.Reuse.New') }}</option>
                <option value="reuse">{{ $t('VulnReq.Reuse.Reuse') }}</option>
              </select>
              <HintIcon :text="$t('VulnReq.Hint.ReuseConn')" />
            </template>
          </div>

          <!-- 备注 -->
          <div class="vuln-list-form-row-inline">
            <label class="vuln-list-form-row-label">{{ $t('common.remark') }}</label>
            <input v-model="safeCurrentRequest.Remark" type="text" class="vuln-list-field-input">
            <HintIcon :text="$t('VulnReq.Hint.Remark')" />
          </div>

          <!-- 附加协议头 -->
          <div class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
            <label class="vuln-list-form-row-label">{{ $t('common.extraRequestHeaders') }}</label>
            <!-- 补全编辑器（2026-12-20）：保留原来的 vuln-list-field-textarea 高度/边框与展开态样式 -->
            <CondEditor v-model="safeCurrentRequest.Headers"
                        :input-class="headersInputClass"
                        @paste="e => onPasteTrigger(e, 'Headers')"
                        @focus="$emit('expand-field', 'Headers')"
                        @blur="$emit('collapse-field')"
                        :extra-vars="tplVars" />
            <HintIcon :text="$t('VulnReq.Hint.Headers')" />
          </div>

          <!-- POST数据（原始报文模式下为完整请求原文，任何方法都可编辑） -->
          <div v-if="safeCurrentRequest.Unsafe || ['POST', 'PUT'].includes(safeCurrentRequest.Method) || displayMethod === 'CUSTOM'"
               class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
            <label class="vuln-list-form-row-label">
              {{ safeCurrentRequest.Unsafe ? $t('VulnReq.Field.RawRequest') : $t('common.postData') }}
            </label>
            <CondEditor v-model="safeCurrentRequest.PostData"
                        :input-class="postDataInputClass"
                        @paste="e => onPasteTrigger(e, 'PostData')"
                        @focus="$emit('expand-field', 'PostData')"
                        @blur="$emit('collapse-field')"
                        :extra-vars="tplVars" />
            <!-- 二进制载荷插入：选一个本地文件 → 转成 hexDecode(<hex>) 追加到请求体。
                 二进制载荷没法直接写进 YAML（控制字符会让 YAML 解析失败），
                 引擎侧用 hexDecode/unquote 在渲染时还原成原始字节（见 CLAUDE.md 3.225）。 -->
            <div class="vuln-list-inline-actions">
              <button type="button" class="vuln-list-btn vuln-list-btn-small"
                      @click="pickHexFile">{{ $t('common.insertHexPayload') }}</button>
              <HintIcon :text="$t('VulnReq.Hint.HexPayload')" />
            </div>
            <input ref="hexFileInput" type="file" style="display:none" @change="onHexFilePicked">
          </div>

          <!-- 附加参数（编程语言风格裸函数调用 + 变量自动提示，{ 触发语法选择器） -->
          <div class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
            <label class="vuln-list-form-row-label">{{ $t('common.additionalParams') }}</label>
            <CondEditor v-model="safeCurrentRequest.AdditionalParams" mode="template"
                        placeholder="定义变量，如 $username = randInt(1, 9999)" :extra-vars="tplVars" />
            <HintIcon :text="$t('VulnReq.Hint.AdditionalParams')" />
            <!-- 常用片段一键追加（2026-12-20 用户诉求：想用 dnslog / 随机 XSS 标记验证漏洞，
                 却不知道该写什么）。只是把下面两段文本追加到附加参数，不引入新的模板语法。 -->
            <div class="vuln-list-inline-actions">
              <button type="button" class="vuln-list-btn vuln-list-btn-small"
                      @click="appendAdditionalParams(XSS_PAYLOAD_SNIPPET)">{{ $t('VulnReq.Field.XssPayloadSnippet') }}</button>
              <button type="button" class="vuln-list-btn vuln-list-btn-small"
                      @click="appendAdditionalParams(XSS_MARK_SNIPPET)">{{ $t('VulnReq.Field.XssMarkSnippet') }}</button>
              <button type="button" class="vuln-list-btn vuln-list-btn-small"
                      @click="appendAdditionalParams(DNSLOG_MARK_SNIPPET)">{{ $t('VulnReq.Field.DnslogSnippet') }}</button>
              <HintIcon :text="$t('VulnReq.Hint.SnippetButtons')" />
            </div>
          </div>

          <!-- POC执行条件（裸函数调用 isJson() + 多层括号嵌套） -->
          <div class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
            <label class="vuln-list-form-row-label">{{ $t('common.executeCondition') }}</label>
            <CondEditor v-model="safeCurrentRequest.ExecuteCondition" mode="expr"
                        placeholder="例：isJson()==true AND GetJson(user)!=null；支持 (a==true AND b==true) OR c!=true、matchRegex(GetBody(), 'admin') 多层嵌套" />
            <HintIcon :text="$t('VulnReq.Hint.ExecuteCondition')" />
          </div>

          <!-- payload 枚举（2026-10-23）：本步骤按每条 payload 各跑一趟，模板里用 $payload 引用。
               早期没有这个入口，用户只看到 URL 里的 $payload、找不到变量定义，误以为模板写错了。 -->
          <div class="vuln-list-payload-section">
            <div class="vuln-list-form-row-inline vuln-list-form-row-inline-top">
              <label class="vuln-list-form-row-label">
                {{ $t('VulnReq.Field.Payloads') }}
                <span v-if="payloadCount > 0" class="vuln-list-payload-count">
                  （{{ $t('VulnReq.Payloads.Count', { n: payloadCount }) }}）
                </span>
              </label>
              <textarea v-model="payloadsText"
                        class="vuln-list-field-textarea"
                        :class="{ 'vuln-list-expanded': expandedField === 'Payloads' }"
                        @input="onPayloadsInput"
                        @focus="$emit('expand-field', 'Payloads')"
                        @blur="$emit('collapse-field')"
                        :placeholder="$t('VulnReq.Ph.Payloads')"></textarea>
              <HintIcon :text="$t('VulnReq.Hint.Payloads')" />
            </div>

            <div class="vuln-list-form-row-inline">
              <label class="vuln-list-form-row-label">{{ $t('VulnReq.Field.PayloadVar') }}</label>
              <input v-model="safeCurrentRequest.PayloadVar"
                     type="text"
                     class="vuln-list-field-input vuln-list-field-input-short"
                     :placeholder="$t('VulnReq.Ph.PayloadVar')">
              <HintIcon :text="$t('VulnReq.Hint.PayloadVar')" />

              <label class="vuln-list-smart-paste-label">
                <input type="checkbox" v-model="safeCurrentRequest.PayloadNoStop">
                <span>{{ $t('VulnReq.Field.PayloadNoStop') }}</span>
              </label>
              <HintIcon :text="$t('VulnReq.Hint.PayloadNoStop')" />
            </div>

            <!-- payload 判定原理（2026-12-16）：这个 POC 凭什么判定命中的可读提示。
                 Kind 与关键片段随模板保存（引擎把渲染值写进漏洞明细），扫描结果→漏洞详情
                 →「POC判定提示」区块展示；未声明时 GUI 按 HitPayload 自动兜底组装。 -->
            <div class="vuln-list-form-row-inline">
              <label class="vuln-list-form-row-label">{{ $t('VulnReq.Field.PayloadJudgeKind') }}</label>
              <select v-model="safeCurrentRequest.PayloadJudgeKind"
                      class="vuln-list-field-input vuln-list-field-input-short">
                <option value="">{{ $t('VulnReq.PayloadJudge.KindNone') }}</option>
                <option value="rce">{{ $t('VulnReq.PayloadJudge.KindRce') }}</option>
                <option value="traversal">{{ $t('VulnReq.PayloadJudge.KindTraversal') }}</option>
                <option value="xss">{{ $t('VulnReq.PayloadJudge.KindXss') }}</option>
                <option value="ssrf">{{ $t('VulnReq.PayloadJudge.KindSsrf') }}</option>
                <option value="sqli">{{ $t('VulnReq.PayloadJudge.KindSqli') }}</option>
                <option value="file-read">{{ $t('VulnReq.PayloadJudge.KindFileRead') }}</option>
                <option value="upload">{{ $t('VulnReq.PayloadJudge.KindUpload') }}</option>
                <option value="dnslog">{{ $t('VulnReq.PayloadJudge.KindDnslog') }}</option>
                <option value="oob">{{ $t('VulnReq.PayloadJudge.KindOob') }}</option>
                <option value="deserialize">{{ $t('VulnReq.PayloadJudge.KindDeserialize') }}</option>
                <option value="redirect">{{ $t('VulnReq.PayloadJudge.KindRedirect') }}</option>
                <option value="custom">{{ $t('VulnReq.PayloadJudge.KindCustom') }}</option>
              </select>
              <HintIcon :text="$t('VulnReq.Hint.PayloadJudgeKind')" />

              <!-- 选「自定义」时补充判定原理名称（支持 $var / {{fn}} 变量绑定，与请求同口径渲染） -->
              <template v-if="safeCurrentRequest.PayloadJudgeKind === 'custom'">
                <CondEditor v-model="safeCurrentRequest.PayloadJudgeHint" mode="template"
                            :placeholder="$t('VulnReq.Ph.PayloadJudgeHint')" />
                <HintIcon :text="$t('VulnReq.Hint.PayloadJudgeHint')" />
              </template>
            </div>

            <!-- 判定关键片段：只写关键部分（XSS 放弹窗 payload、命令执行放要执行的命令），
                 渲染值与实际发出的请求一致（引擎同一上下文渲染） -->
            <div class="vuln-list-form-row-inline">
              <label class="vuln-list-form-row-label">{{ $t('VulnReq.Field.PayloadJudgeItem') }}</label>
              <CondEditor v-model="safeCurrentRequest.PayloadJudgeItem" mode="template"
                          :placeholder="$t('VulnReq.Ph.PayloadJudgeItem')" />
              <HintIcon :text="$t('VulnReq.Hint.PayloadJudgeItem')" />
            </div>

            <div v-if="unboundPayloadRef" class="vuln-list-payload-warn">
              {{ $t('VulnReq.Payloads.UnboundWarn', { v: '$' + unboundPayloadRef }) }}
            </div>
            <div v-if="multiplePayloadSteps" class="vuln-list-payload-warn">
              {{ $t('VulnReq.Payloads.MultiWarn') }}
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed,watch} from 'vue'
import CondEditor from '@/components/subcomponent/VulnList/CondEditor.vue'
import HintIcon from '@/components/other/HintIcon.vue'
import { payloadsToText, textToPayloads, findUnboundPayloadRef } from '@/components/js/utils/vulnPayloads'
import { collectTplVars, XSS_MARK_SNIPPET, XSS_PAYLOAD_SNIPPET } from '@/components/js/utils/condFuncs'

/** DNSLog 片段：把反连域绑定到变量，请求里用 $dnslog 引用；匹配规则把「匹配方式」选为 反连(oob) */
const DNSLOG_MARK_SNIPPET = '$dnslog = oobDomain()'


const { t } = useI18n()
const props = defineProps({
  VulnConf:      { type: Object as () => any, default: () => ({ RequestConfigs: [] }) },
  currentIndex:  { type: Number, default: 0 },
  expandedField: { type: String, default: '' }
})



const emit = defineEmits([
  'update:currentIndex',
  'add-request',
  'delete-request',
  'expand-field',
  'collapse-field'
])

const enableSmartPaste = ref<boolean>(true)

/**
 * 勾选「原始报文」时给一份请求原文骨架（请求行 + Host + 空行），用户在其上改成走私探测报文；
 * 取消勾选时清掉连接复用选项（它只对原始报文步骤有意义）。已有内容不覆盖。
 */
function onUnsafeChange(): void {
  const req = safeCurrentRequest.value
  if (!req) return
  if (req.Unsafe) {
    if (!String(req.PostData || '').trim()) {
      req.PostData = 'POST / HTTP/1.1\r\nHost: {{Host}}\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: 0\r\n\r\n'
    }
  } else {
    req.ReuseConn = ''
  }
}

// ============================================================
// 1. 安全获取当前请求对象
//
// 兜底 `|| configs[0]`（2026-10-16 用户报障"卡片里全是空的"）：索引越界时旧实现返回 null，
// 外层 `v-if="safeCurrentRequest"` 把整张卡片连表单一起隐藏 —— 用户看到的就是一片空白。
// 索引本身已由父面板收敛（vulnConfigIndex.clampListIndex），这里是第二道保险：
// **只要还有请求包，卡片就必须可编辑**。
const safeCurrentRequest = computed<any>(() => {
  const configs = props.VulnConf?.RequestConfigs || []
  return configs[props.currentIndex] || configs[0] || null
})

/** 下拉框展示用的索引：与 safeCurrentRequest 取的是**同一个**下标（越界回第一项） */
const effectiveIndex = computed<number>(() => {
  const list = props.VulnConf?.RequestConfigs || []
  if (list[props.currentIndex]) return Number(props.currentIndex)
  return list.length > 0 ? 0 : Number(props.currentIndex || 0)
})

// 2. 内部显示状态：用于驱动下拉框的 UI
const displayMethod = ref<string>('GET')

// ============================================================
// Payload 枚举（2026-10-23）
//
// `Payloads` 是数组，界面用「一行一条」的多行文本编辑。这里刻意用本地 ref + @input 写回，
// 而不是 computed 的 get/set：computed 往返会在每次按键后把文本重新拼接一遍，
// 用户刚敲下的尾换行会被立刻吃掉（表现为"回车没反应"）。
// ============================================================
const payloadsText = ref<string>('')

watch(() => safeCurrentRequest.value, (req: any) => {
  payloadsText.value = payloadsToText(req?.Payloads)
}, { immediate: true })

function onPayloadsInput(): void {
  const req = safeCurrentRequest.value
  if (req) req.Payloads = textToPayloads(payloadsText.value)
}

const payloadCount = computed<number>(() => {
  const list = safeCurrentRequest.value?.Payloads
  return Array.isArray(list) ? list.length : 0
})

/** 引擎只允许一个步骤声明 Payloads（两个步骤同时枚举会直接报错），这里提前给出可见告警 */
const multiplePayloadSteps = computed<boolean>(() => {
  const steps = props.VulnConf?.RequestConfigs || []
  return steps.filter((r: any) => Array.isArray(r?.Payloads) && r.Payloads.length > 0).length > 1
})

/** 请求里引用了 $payload（或自定义 PayloadVar）却没有任何绑定：直接告警，避免"字面量发出去还以为能扫到" */
const unboundPayloadRef = computed<string>(() => {
  const steps = props.VulnConf?.RequestConfigs || []
  const idx = steps.indexOf(safeCurrentRequest.value)
  return findUnboundPayloadRef(steps, idx >= 0 ? idx : 0)
})

/**
 * 本步骤已定义的变量：附加参数里的 `$name = ...`，加上 payload 枚举绑定的变量名。
 * 传给各补全编辑器——输入 `$` 时列出这些变量，高亮也不把它们标成"未知变量"
 * （此前只有定义处知道这些名字，URL/Body 里引用 $xssMark 会被标红，像是写错了）。
 */
const tplVars = computed<string[]>(() => {
  const req = safeCurrentRequest.value
  if (!req) return []
  const vars = collectTplVars(req.AdditionalParams)
  if (Array.isArray(req.Payloads) && req.Payloads.length > 0) {
    const pv = String(req.PayloadVar || 'payload').replace(/^\$/, '').trim()
    if (pv && !vars.includes(pv)) vars.push(pv)
  }
  return vars
})

/** 片段按钮：追加到附加参数末尾（换行分隔；已存在同一片段时不重复追加） */
function appendAdditionalParams(snippet: string): void {
  const req = safeCurrentRequest.value
  if (!req) return
  const cur = String(req.AdditionalParams || '')
  if (cur.includes(snippet)) return
  req.AdditionalParams = cur ? cur.replace(/\s*$/, '\n') + snippet : snippet
}

/** 协议头 / POST 数据的输入层样式：原来的 textarea 类名 + 「展开中」绿色描边态（样式类必须落在输入层上才生效） */
const headersInputClass = computed<string>(() => 'vuln-list-field-textarea' + (props.expandedField === 'Headers' ? ' vuln-list-expanded' : ''))
const postDataInputClass = computed<string>(() => 'vuln-list-field-textarea' + (props.expandedField === 'PostData' ? ' vuln-list-expanded' : ''))

// ============================================================
// 提示气泡文案（一律在函数体内取 t()：切换语言才会重译；不能在模块顶层固化）
// ============================================================

/** 请求包下拉提示：基础说明 + 当前是第几包 */
function reqSelectHint(): string {
  const total = props.VulnConf?.RequestConfigs?.length || 0
  const cur = Number(props.currentIndex || 0) + 1
  return t('VulnReq.Hint.PacketSelect.Base') + ' ' + t('VulnReq.Hint.PacketSelect.Cur', { n: cur, total })
}

/** 请求方式提示：基础说明 + 当前方法的行为（选"自定义"时说明要手填方法名） */
function methodHint(): string {
  const base = t('VulnReq.Hint.Method.Base')
  const key = displayMethod.value === 'CUSTOM'
      ? 'VulnReq.Hint.Method.Custom'
      : 'VulnReq.Hint.Method.' + String(displayMethod.value || 'GET').toUpperCase()
  return base + ' ' + t(key)
}

// 监听当前展示的请求包（effectiveIndex 而非 props.currentIndex：越界时展示的是第一项，
// 请求方式下拉必须跟着展示的那一项走，否则 UI 显示的 method 与正在编辑的包不一致）
watch(effectiveIndex, () => {
  if (safeCurrentRequest.value) {
    const m = safeCurrentRequest.value.Method || 'GET'
    const standards = ['GET', 'POST', 'PUT', 'DELETE', 'HEAD', 'OPTIONS']
    displayMethod.value = standards.includes(m) ? m : 'CUSTOM'
  }
}, { immediate: true })

// 监听下拉框手动切换
watch(displayMethod, (newVal: string) => {
  if (newVal !== 'CUSTOM' && safeCurrentRequest.value) {
    // 如果选的是标准方法，直接同步给原数据
    safeCurrentRequest.value.Method = newVal
  } else if (newVal === 'CUSTOM' && safeCurrentRequest.value) {
    // 如果切到自定义，若原值是标准方法，清空它让用户输入，或者保留
    // safeCurrentRequest.value.Method = ''
  }
})

// 处理自定义输入框失去焦点
function handleCustomBlur(): void {
  if (safeCurrentRequest.value && !safeCurrentRequest.value.Method) {
    safeCurrentRequest.value.Method = 'GET'
    displayMethod.value = 'GET'
  }
}

// ============================================================
// 二进制载荷插入（HEX）
//
// 为什么需要：序列化字节流 / 压缩包 / 图片马这类**二进制请求体**没法直接写进模版——
// YAML 里出现控制字符会直接解析失败（C0 与 C1 区都被禁）。引擎提供了两个函数在渲染时
// 把文本还原成原始字节：`hexDecode(<hex>)`（推荐，无转义歧义）与 `unquote(<Go转义串>)`。
// 但手写几十 KB 的 hex 不现实，所以这里给一个"选本地文件 → 自动转 hex 并插入"的入口。
const hexFileInput = ref<HTMLInputElement | null>(null)

function pickHexFile(): void {
  hexFileInput.value?.click()
}

async function onHexFilePicked(e: Event): Promise<void> {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  // 清空 value：否则再次选同一个文件不会触发 change
  input.value = ''
  if (!file) return
  const req = safeCurrentRequest.value
  if (!req) return

  const buf = new Uint8Array(await file.arrayBuffer())
  let hex = ''
  for (let i = 0; i < buf.length; i++) {
    hex += buf[i].toString(16).padStart(2, '0')
  }
  const expr = `hexDecode(${hex})`
  req.PostData = (req.PostData || '') + expr
}

// 3. 删除/清空逻辑
function handleDeleteClick(): void {
  const configs = props.VulnConf?.RequestConfigs || []
  if (configs.length <= 1) {
    // 执行清空
    const req = configs[0]
    if (req) {
      req.Method = 'GET'
      req.Url = ''
      req.Remark = ''
      req.Headers = ''
      req.PostData = ''
      req.AdditionalParams = ''
      req.ExecuteCondition = ''
      req.Unsafe = false
      req.ReuseConn = ''
      req.Payloads = []
      req.PayloadVar = ''
      req.PayloadNoStop = false
      payloadsText.value = ''
    }
  } else {
    emit('delete-request')
  }
}

// 4. 智能多行粘贴填充逻辑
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

  const configs = props.VulnConf.RequestConfigs
  const startIdx = props.currentIndex

  for (let i = 0; i < lines.length; i++) {
    const targetIdx = startIdx + i

    // 如果位置不够，自动新增（需确保父组件 add-request 是同步往数组 push 的）
    if (targetIdx >= configs.length) {
      emit('add-request')
    }

    // 填充数据 (利用 Vue 的响应式对象)
    const targetReq = configs[targetIdx]
    if (targetReq) {
      targetReq[field] = lines[i]
    }
  }
}
</script>

<style scoped>
.method-selector-group {
  display: flex !important;
  gap: 8px;
  flex: 1;
}
.custom-method-input {
  width: 100px !important;
  flex: none !important;
  border-color: #4a80f0 !important; /* 给自定义框一个高亮色 */
}
.method-selector-group {
  display: flex;
  gap: 8px;
  flex: 1;
}
.custom-method-input {
  width: 100px !important;
  flex: none !important;
}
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
.vuln-list-smart-paste-label input {
  cursor: pointer;
}
/* 行内动作（按钮 + 其提示图标）：不随输入框拉伸，按钮与图标成组贴在行尾 */
.vuln-list-inline-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
/* payload 枚举：与上方常规请求字段做视觉分隔，避免被当成"又一个普通参数" */
.vuln-list-payload-section {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px dashed #d9e2ef;
}
.vuln-list-payload-count {
  color: #4a80f0;
  font-weight: normal;
}
.vuln-list-payload-warn {
  margin-top: 6px;
  font-size: 12px;
  color: #d9534f;
  line-height: 1.6;
}

</style>


<style src="@/components/css/VulnList/VulnRequestConfig.css" scoped></style>
