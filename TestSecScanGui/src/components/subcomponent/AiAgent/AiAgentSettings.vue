<!--
  /src/components/subcomponent/AiAgent/AiAgentSettings.vue
  AI 设置（2026-08-28）—— LLM/Browser/Agent/Trigger 四组表单。
  2026-09-01 四 tab 重构：新增 inline 模式（嵌入 AI 渗透代理面板「设置」tab，无遮罩弹窗）；
  提示词组/技能库两节迁出为独立的 PromptGroupTab/SkillLibTab（本组件仍持有并回传这两份
  数组，保证整份保存不丢数据）；Agent 节新增无人值守策略与确认超时字段。
  流程：挂载时如果父组件已传入 config（来自 GetAiAgentConfigResult）则直接填充；
        否则主动拉一次。保存调 SaveAiAgentConfig，控制器持久化并广播所有在线 agent。
-->
<template>
  <div :class="inline ? 'ai-settings-inline' : 'ai-settings-mask'" @click.self="!inline && $emit('close')">
    <div :class="inline ? 'ai-settings-inline-box' : 'ai-settings-box'">
      <div class="ai-settings-header">
        <span>{{ $t('AiSet.Title') }}</span>
        <span class="ai-settings-online">{{ onlineCount > 0 ? t('AiSet.Label.AgentsOnline', { n: onlineCount }) : $t('AiAgent.Page.NoAgent') }}</span>
        <button v-if="!inline" class="ai-btn ai-btn-secondary" @click="$emit('close')">✕</button>
      </div>

      <div class="ai-settings-body">
        <!-- LLM 服务商（2026-09-05 多组多模型） -->
        <section class="ai-section">
          <h3>{{ $t('AiSet.Section.Providers') }}</h3>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.ProviderGroup') }}</label>
            <select v-model="curProviderIdx" class="ai-list-select">
              <option v-for="(g, gi) in form.providerGroups" :key="gi" :value="gi">{{ g.name }}{{ g.isDefault ? $t('common.defaultParen') : '' }}</option>
            </select>
            <button class="ai-btn ai-btn-sm ai-btn-blue" @click="addProviderGroup">{{ $t('AiSet.Action.AddGroup') }}</button>
            <button class="ai-btn ai-btn-sm ai-btn-red" :disabled="!curProvider" @click="removeProviderGroup">{{ $t('AiSet.Action.DeleteGroup') }}</button>
            <button class="ai-btn ai-btn-sm ai-btn-amber" :disabled="!curProvider || curProvider.isDefault" @click="setDefaultProviderGroup">{{ $t('AiSet.Action.SetDefaultGroup') }}</button>
            <TipDot :tip="$t('AiSet.Tip.0')" />
          </div>
          <template v-if="curProvider">
            <div class="ai-row">
              <label>{{ $t('common.groupName') }}</label>
              <input v-model="curProvider.name" :placeholder="$t('AiSet.Ph.ProviderExample')" />
              <TipDot :tip="$t('AiSet.Hint.GroupName')" />
            </div>
            <div class="ai-row">
              <label>API Base URL</label>
              <input v-model="curProvider.baseUrl" placeholder="https://api.deepseek.com/v1" />
              <TipDot :tip="$t('AiSet.Hint.BaseUrl')" />
            </div>
            <div class="ai-row">
              <label>{{ $t('AiSet.Field.Protocol') }}</label>
              <select v-model="curProvider.format" class="ai-list-select">
                <option value="">{{ $t('AiSet.Protocol.OpenAiChat') }}</option>
                <option value="anthropic">{{ $t('AiSet.Protocol.Anthropic') }}</option>
                <option value="openai-responses">{{ $t('AiSet.Protocol.OpenAiResponses') }}</option>
              </select>
              <TipDot :tip="$t('AiSet.Tip.1')" />
            </div>
            <div class="ai-row">
              <label>API Key</label>
              <input v-model="curProvider.apiKey" type="password" placeholder="sk-..." />
              <TipDot :tip="$t('AiSet.Hint.ApiKey')" />
            </div>
            <div class="ai-row">
              <label>{{ $t('AiSet.Field.ApiProxy') }}</label>
              <input v-model="curProvider.proxyUrl" :placeholder="$t('AiSet.Ph.ApiProxy')" />
              <TipDot :tip="$t('AiSet.Hint.ApiProxy')" />
            </div>
            <div class="ai-row ai-row-2">
              <!-- 2026-09-14：「温度」是模型术语不易理解，改为「回答随机性」并给出可操作说明 -->
              <span class="ai-field">
                <label>{{ $t('AiSet.Field.Temperature') }}</label>
                <input v-model.number="curProvider.temperature" type="number" step="0.1" min="0" max="2" />
                <TipDot :tip="$t('AiSet.Tip.2')" />
              </span>
              <span class="ai-field">
                <label>{{ $t('AiSet.Field.MaxReplyTokens') }}</label>
                <input v-model.number="curProvider.maxTokens" type="number" min="0" :placeholder="$t('AiSet.Hint.ZeroIsDefault')" />
                <TipDot :tip="$t('AiSet.Tip.3')" />
              </span>
            </div>
            <!-- 组内模型（2026-09-05 多模型） -->
            <div class="ai-rule-box">
              <div class="ai-row">
                <label class="ai-hint">{{ $t('AiSet.Field.Model') }}</label>
                <select v-model="curModelIdx" class="ai-list-select">
                  <option v-for="(m, mi) in curProvider.models || []" :key="mi" :value="mi">{{ m.name }}{{ m.isDefault ? $t('common.defaultParen') : '' }}</option>
                </select>
                <button class="ai-btn ai-btn-sm ai-btn-blue" @click="addModel">{{ $t('AiSet.Action.AddModel') }}</button>
                <button class="ai-btn ai-btn-sm ai-btn-red" :disabled="!curModel" @click="removeModel">{{ $t('AiSet.Action.DeleteModel') }}</button>
                <button class="ai-btn ai-btn-sm ai-btn-amber" :disabled="!curModel || curModel.isDefault" @click="setDefaultModel">{{ $t('AiSet.Action.SetDefault') }}</button>
                <TipDot :tip="$t('AiSet.Tip.4')" />
              </div>
              <div v-if="curModel" class="ai-row">
                <label>{{ $t('AiSet.Field.ModelName') }}</label>
                <input v-model="modelNameDraft" placeholder="deepseek-chat / qwen-plus / gpt-4o" />
                <button class="ai-btn ai-btn-sm ai-btn-blue" @click="saveModelName">{{ $t('AiSet.Action.SaveModelName') }}</button>
                <TipDot :tip="$t('AiSet.Hint.ModelName')" />
              </div>
            </div>
          </template>
          <div class="ai-tip">{{ $t('AiSet.Hint.DefaultCombo') }}</div>
        </section>

        <!-- 浏览器 -->
        <section class="ai-section">
          <h3>{{ $t('AiSet.Section.Browser') }}</h3>
          <div class="ai-row">
            <label class="ai-check"><input v-model="form.browser.headless" type="checkbox" /> {{ $t('AiSet.Field.Headless') }}</label>
            <span class="ai-hint">{{ $t('AiSet.Hint.HeadlessLocal') }}</span>
            <TipDot :tip="$t('AiSet.Hint.Headless')" />
          </div>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.BrowserPath') }}</label>
            <input v-model="form.browser.chromePath" :placeholder="$t('AiSet.Ph.BrowserPath')" />
            <TipDot :tip="$t('AiSet.Hint.BrowserPath')" />
          </div>
          <div class="ai-row ai-row-2">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.OpTimeout') }}</label>
              <input v-model.number="form.browser.timeoutSec" type="number" min="5" />
            </span>
            <span class="ai-field">
              <label>UA</label>
              <input v-model="form.browser.userAgent" :placeholder="$t('AiSet.Tip.5')" />
            </span>
            <TipDot :tip="$t('AiSet.Tip.6')" />
          </div>
        </section>

        <!-- Agent 运行限制 -->
        <section class="ai-section">
          <h3>{{ $t('AiSet.Section.Limits') }}</h3>
          <div class="ai-row">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.MaxPentestRounds') }}</label>
              <input v-model.number="form.agent.maxSteps" type="number" min="1" />
            </span>
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.StageTimeout') }}</label>
              <input v-model.number="form.agent.totalTimeoutSec" type="number" min="60" />
            </span>
            <!-- 2026-09-15 更正文案：此前 Tooltip 写"整个 AI 任务的最长运行时间"，与实现不符——
                 代码审计（粗筛+自动构建 POC）与 AI 渗透（ReAct 循环）是两段**独立阶段**，
                 阶段边界会换新的时间窗（Session.RefreshTurnDeadline），故本值是"每段最多多久"。
                 实测 50 条候选的审计自动验证单独就要约 15 分钟，默认 3600s（60 分钟）。 -->
            <TipDot :tip="$t('AiSet.Tip.7')" />
          </div>
          <!-- LLM 调用重试（2026-09-16，用户诉求）：默认 10 次 / 每次间隔 6 秒。
               重试在**会话层**执行，每次重试前重新解析服务商配置，故：
                 · 重试过程中切换模型/服务商 → 下一次重试立即生效；
                 · 点会话上的「停止」→ 最多 250ms 内中断重试。
               每次重试都会在「会话过程」推一条提示（含第 N/M 次、当前模型、如何切换/停止）。 -->
          <div class="ai-row">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.LlmRetries') }}</label>
              <input v-model.number="form.agent.llmRetryCount" type="number" min="0" max="50" :placeholder="$t('AiSet.Hint.Default10NoRetry')" />
            </span>
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.RetryInterval') }}</label>
              <input v-model.number="form.agent.llmRetryIntervalSec" type="number" min="0" max="120" :placeholder="$t('AiSet.Hint.Default6Immediate')" />
            </span>
            <TipDot :tip="$t('AiSet.Hint.LlmRetry')" />
          </div>
          <!-- 2026-09-05：默认沙盒模式（替换原「高危动作需人工确认 + 无人值守策略」组合） -->
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.SandboxMode') }}</label>
            <select v-model="form.agent.defaultSandbox">
              <option value="safe">{{ $t('AiSet.Sandbox.SafeDesc') }}</option>
              <option value="full">{{ $t('AiSet.Sandbox.FullDesc') }}</option>
              <option value="unattended">{{ $t('AiSet.Sandbox.UnattendedDesc') }}</option>
            </select>
            <TipDot :tip="$t('AiSet.Hint.SandboxExplain')" />
          </div>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.UnattendedPolicy') }}</label>
            <select v-model="form.agent.unattendedPolicy" :disabled="form.agent.defaultSandbox !== 'unattended'">
              <option value="deny">{{ $t('AiSet.Policy.DenyDesc') }}</option>
              <option value="allow">{{ $t('AiSet.Policy.AllowDesc') }}</option>
              <option value="skip">{{ $t('AiSet.Policy.SkipDesc') }}</option>
            </select>
            <span class="ai-hint">{{ $t('AiSet.Hint.UnattendedOnly') }}</span>
            <TipDot :tip="$t('AiSet.Hint.UnattendedPolicy')" />
          </div>
          <div class="ai-row ai-row-2">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.MaxConcurrentTasks') }}</label>
              <input v-model.number="form.agent.maxConcurrency" type="number" min="1" max="16" />
            </span>
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.TokenBudget') }}</label>
              <!-- 2026-09-16：改用 text 输入以支持「w/万」单位（number 类型不接受字母）。
                   展示值经 tokenBudgetInputText 紧凑化（50000000 → "5000w"），
                   保存时由 normalizeTokenBudgetInput 解析回数值。 -->
              <input v-model="tokenBudgetDraft" type="text" inputmode="numeric"
                     :placeholder="$t('AiSet.Hint.ZeroUnlimitedW')" @blur="commitTokenBudgetDraft" />
              <span class="ai-hint" v-if="tokenBudgetNote">{{ tokenBudgetNote }}</span>
            </span>
            <TipDot :tip="tokenBudgetTip" />
          </div>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.ConfirmTimeout') }}</label>
            <input v-model.number="form.agent.confirmTimeoutSec" type="number" min="10" :placeholder="$t('AiSet.Hint.Default120')" />
            <TipDot :tip="$t('AiSet.Hint.ConfirmTimeout')" />
          </div>
          <div class="ai-row">
            <label class="ai-check"><input v-model="form.agent.auditAutoPoc" type="checkbox" /> {{ $t('AiSet.Field.AutoBuildAuditPoc') }}</label>
            <span class="ai-hint">{{ $t('AiSet.Hint.AutoBuildAuditPoc') }}</span>
            <TipDot :tip="$t('AiSet.Hint.AutoBuildAuditPocDetail')" />
          </div>
          <div class="ai-row ai-row-2">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.AuditPocBuildLimit') }}</label>
              <input v-model.number="form.agent.auditAutoPocMax" type="number" min="0" :placeholder="$t('AiSet.Hint.Default50NoCap')" />
            </span>
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.MinLevel') }}</label>
              <select v-model.number="form.agent.auditAutoPocMinRank">
                <option :value="3">{{ $t('AiSet.Level.HighUpDefault') }}</option>
                <option :value="4">{{ $t('AiSet.Level.CriticalOnly') }}</option>
              </select>
            </span>
            <TipDot :tip="$t('AiSet.Tip.8')" />
          </div>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.PocBuildLimit') }}</label>
            <input v-model.number="form.agent.auditPocBuildMax" type="number" min="0" :placeholder="$t('AiSet.Hint.Default300Unlimited')" />
            <TipDot :tip="$t('AiSet.Hint.PocBuildLimitDetail')" />
          </div>
          <!-- 2026-09-23：去掉「审计单条 LLM 调用上限」输入框（用户诉求"这个不要设置上限"），
               改为只暴露语义清晰的「单缺陷分析轮数」（直接填轮数，默认 2）。
               调用次数由轮数推导（1 次源码判定 + 2 次/轮），用户不必再理解 "3=1轮 / 5=2轮"。
               底层 auditVerifyMaxCalls 仍在协议里保留（兼容旧 GUI 与手改 yaml）。 -->
          <div class="ai-row ai-row-2">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.MaxAuditRounds') }}</label>
              <input v-model.number="form.agent.auditMaxSteps" type="number" min="-1" :placeholder="$t('AiSet.Hint.Default100Unlimited')" />
            </span>
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.MaxRoundsPerFinding') }}</label>
              <input v-model.number="form.agent.auditPerFindingTurns" type="number" min="0" max="5" :placeholder="$t('AiSet.Hint.Default2Turns')" />
            </span>
            <TipDot :tip="$t('AiSet.Tip.10')" />
          </div>
          <div class="ai-tip">{{ $t('AiSet.Hint.SandboxMode') }}</div>
        </section>

        <!-- 自动触发条件 -->
        <section class="ai-section">
          <h3>{{ $t('AiSet.Section.AutoTrigger') }}</h3>
          <div class="ai-row">
            <label class="ai-check"><input v-model="form.trigger.autoEnabled" type="checkbox" /> {{ $t('AiSet.Field.AutoTrigger') }}</label>
            <span class="ai-hint">{{ $t('AiSet.Hint.AutoTrigger') }}</span>
            <TipDot :tip="$t('AiSet.Tip.11')" />
          </div>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.MinVulnLevel') }}</label>
            <select v-model="form.trigger.minRank">
              <option value="4">{{ $t('AiSet.Level.CriticalUp') }}</option>
              <option value="3">{{ $t('AiSet.Level.HighUp') }}</option>
              <option value="2">{{ $t('AiSet.Level.MediumUp') }}</option>
              <option value="1">{{ $t('AiSet.Level.LowUp') }}</option>
            </select>
            <TipDot :tip="$t('AiSet.Hint.MinLevel')" />
          </div>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.NameWhitelist') }}</label>
            <input v-model="form.trigger.vulnNameWhitelist" :placeholder="$t('AiSet.Tip.12')" />
            <TipDot :tip="$t('AiSet.Hint.NameWhitelist')" />
          </div>
        </section>


        <!-- MCP 外置执行器队列（2026-12-16）：让 ZCode/WorkBuddy 等自带 LLM 的 MCP 客户端消费 AI 渗透队列 -->
        <section class="ai-section">
          <h3>{{ $t('AiSet.Section.McpQueue') }}</h3>
          <div class="ai-row">
            <label>{{ $t('AiSet.Field.ExecutorMode') }}</label>
            <select v-model="form.executor.mode" class="ai-list-select">
              <option value="builtin">{{ $t('AiSet.Mode.Builtin') }}</option>
              <option value="mcp">{{ $t('AiSet.Mode.Mcp') }}</option>
              <option value="both">{{ $t('AiSet.Mode.Both') }}</option>
            </select>
            <TipDot :tip="$t('AiSet.Hint.McpQueue')" />
          </div>
          <div class="ai-row">
            <label class="ai-check"><input v-model="form.mcpQueue.enabled" type="checkbox" /> {{ $t('AiSet.Field.McpQueueEnabled') }}</label>
            <label class="ai-check"><input v-model="form.mcpQueue.autoEnqueueOnCrawl" type="checkbox" /> {{ $t('AiSet.Field.AutoEnqueueCrawl') }}</label>
            <label class="ai-check"><input v-model="form.mcpQueue.autoEnqueueOnVuln" type="checkbox" /> {{ $t('AiSet.Field.AutoEnqueueVuln') }}</label>
            <label class="ai-check"><input v-model="form.mcpQueue.autoEnqueueTaskLevel" type="checkbox" /> {{ $t('AiSet.Field.AutoEnqueueTaskLevel') }}</label>
          </div>
          <div class="ai-row ai-row-2">
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.DefaultSandbox') }}</label>
              <select v-model="form.mcpQueue.defaultSandbox" class="ai-list-select">
                <option value="safe">{{ $t('AiSet.Sandbox.Safe') }}</option>
                <option value="full">{{ $t('AiSet.Sandbox.Full') }}</option>
              </select>
            </span>
            <span class="ai-field">
              <label>{{ $t('AiSet.Field.QueueLeaseTtl') }}</label>
              <input v-model.number="form.mcpQueue.leaseTtlSec" type="number" min="30" />
            </span>
          </div>
          <div class="ai-tip">{{ $t('AiSet.Hint.McpQueue') }}</div>
        </section>

        <!-- 提示词组/技能库（2026-09-01 迁出）：编辑入口移至面板顶部
             「提示词组配置」「技能库配置」两个 tab（PromptGroupTab/SkillLibTab）。
             本组件的 form 仍持有 promptGroups/skills 数组并随保存整份回传，保证不丢数据。 -->
      </div>

      <div class="ai-settings-footer">
        <button v-if="!inline" class="ai-btn ai-btn-secondary" @click="$emit('close')">{{ $t('common.cancel') }}</button>
        <button class="ai-btn ai-btn-primary" :disabled="saving" @click="save">{{ saving ? $t('common.saving') : $t('common.save') }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch } from 'vue'
import { $alert } from '@/components/js/utils/alert'
import TipDot from '@/components/common/TipDot.vue'
// Token 预算的输入解析 / 紧凑展示 / 单位支持（2026-09-16，纯函数带单测）
import {
  DEFAULT_TOKEN_BUDGET,
  tokenBudgetInputText,
  normalizeTokenBudgetInput,
  tokenBudgetHint,
  parseTokenBudget,
} from './tokenBudget'
// 2026-09-23：保存改走**按字段增量**通道（saveAiConfigPatch），根治"整份覆盖 + 过期快照"
// 导致的"设了值重启又变回去"（详见 aiConfigBus.saveAiConfigPatch 的注释）。
import { saveAiConfigPatch, aiConfigPatchOf } from './aiConfigBus'


const { t } = useI18n()
const props = defineProps<{
  visible: boolean
  config: any
  onlineCount: number
  // inline=true：嵌入面板「设置」tab（无遮罩/无关闭按钮），false=独立弹窗
  inline?: boolean
}>()

const emit = defineEmits(['close', 'onConfigSaved'])

// 表单状态（与控制器 AiConfig 字段一一对应）
const form = ref({
  provider: { baseUrl: '', apiKey: '', model: '', proxyUrl: '', temperature: 0.2, maxTokens: 0 },
  browser: { headless: true, chromePath: '', timeoutSec: 60, userAgent: '' },
  // totalTimeoutSec：**单阶段**总超时（审计 / 渗透各享一份，阶段边界换新窗），默认 3600s（60 分钟）。
  // 与控制器 ai.agent.totalTimeoutSec 默认值、AiAgent defaultTurnTimeout 三处保持一致。
  // maxTokensPerTask：0=不限制 / 负数=引擎默认 / 正数=上限（2026-09-16 语义修正）；
  // 表单缺省值取引擎默认 5000w（与控制器 getAiYamlInt 默认、AiAgent defaultTokenBudget 三处一致）
  agent: { maxSteps: 25, totalTimeoutSec: 3600, dangerConfirm: true, maxConcurrency: 2, maxTokensPerTask: DEFAULT_TOKEN_BUDGET,
    confirmTimeoutSec: 120, unattendedPolicy: 'deny', defaultSandbox: 'safe', auditVerifyMaxCalls: 3,
    // 代码审计轮数（2026-09-14）：默认审计会话 100 轮、单缺陷 2 轮；0=不限制；负数=沿用全局 maxSteps。
    // 2026-09-23：`auditPerFindingTurns` 是界面上**唯一**的轮数入口（用户原话"直接设置轮数，
    // 默认是 2 轮，否则很难理解"）；`auditVerifyMaxCalls` 仍在表单里（协议兼容），但不再渲染输入框。
    auditMaxSteps: 100, auditPerFindingTurns: 2,
    // 任务级审计自动构建 POC（2026-09-13）：0 = 无上限；默认 50；最低等级 3=高危及以上
    auditAutoPoc: true, auditAutoPocMax: 50, auditAutoPocMinRank: 3, auditPocBuildMax: 300,
    // LLM 调用重试（2026-09-16，用户诉求）：默认 **10 次 / 每次间隔 6 秒**。
    // 0 都是有效取值（0=不重试 / 0=不等待），与控制器 getAiYamlInt 缺省、AiAgent llm_retry.go 三处保持一致。
    llmRetryCount: 10, llmRetryIntervalSec: 6 },
  trigger: { autoEnabled: false, minRank: '3', vulnNameWhitelist: '' },
  // MCP 外置执行器队列（2026-12-16）
  executor: { mode: 'builtin' },
  mcpQueue: { enabled: true, leaseTtlSec: 600, heartbeatSec: 60, defaultSandbox: 'safe',
    autoEnqueueOnCrawl: true, autoEnqueueOnVuln: true, autoEnqueueTaskLevel: true, crawlGrouping: 'per_interface' },
  promptGroups: [] as any[],
  skills: [] as any[]
})

const saving = ref(false)

// ── Token 预算/任务：支持 w/万 单位的可编辑文本 ──────────────────────────────
// 用 computed 包装而非新增独立 ref：form 保持**唯一来源**，编辑期的原始文本暂时存在
// form.agent.maxTokensPerTask 里（保存时统一由 normalizeTokenBudgetInput 解析成数值）。
// 若另起 ref 就多出一份需要双向同步的状态，watch(config) 重置 form 时容易不同步。
const tokenBudgetDraft = computed<string>({
  get: () => tokenBudgetInputText(form.value.agent.maxTokensPerTask),
  set: (v: string) => { (form.value.agent as any).maxTokensPerTask = v },
})
// 失焦即解析落定：让用户在离开输入框时就看到规范化后的值（5000w 会变成 5000w、12345 保持 12345）
const commitTokenBudgetDraft = (): void => {
  const { value, invalid } = parseTokenBudget((form.value.agent as any).maxTokensPerTask)
  if (invalid || value === null) {
    void $alert.error(t('AiSet.Alert.TokenBudgetFormat'), t('AiSet.Hint.TokenBudgetFormat'), 4500)
    // 还原成默认值，避免把非法文本留在框里被“保存全部”顺手带下去
    form.value.agent.maxTokensPerTask = DEFAULT_TOKEN_BUDGET
    return
  }
  form.value.agent.maxTokensPerTask = value
}
// 输入框下方的即时说明：0/负数给出中文语义，避免用户看到光秃秃的 "0" 不知其意
const tokenBudgetNote = computed<string>(() => {
  const n = (form.value.agent as any).maxTokensPerTask
  const txt = tokenBudgetInputText(n)
  if (txt === '0') return t('AiSet.Label.TokenUnlimited')
  if (txt.startsWith('-')) return t('AiSet.Label.TokenUsingEngineDefault', { n: DEFAULT_TOKEN_BUDGET / 10000 })
  return ''
})
const tokenBudgetTip = tokenBudgetHint()

// ===== 服务商组/模型编辑状态（2026-09-05 多组多模型；索引寻址避免「改名即丢绑定」） =====
const curProviderIdx = ref(0)
const curModelIdx = ref(0)
const modelNameDraft = ref('')
const curProvider = computed<any>(() => (form.value.providerGroups || [])[curProviderIdx.value] || null)
const curModel = computed<any>(() => (curProvider.value?.models || [])[curModelIdx.value] || null)

// 切换组（或配置加载）时模型下拉跟随该组默认模型
watch(curProvider, (g: any) => {
  if (!g) { curModelIdx.value = 0; modelNameDraft.value = ''; return }
  const models = g.models || []
  const defIdx = models.findIndex((m: any) => m.isDefault)
  curModelIdx.value = defIdx >= 0 ? defIdx : 0
})
// 切换模型时同步草稿（保存按钮提交前不直接写模型对象，避免编辑名称时失焦/清空）
watch(curModel, (m: any) => { modelNameDraft.value = m?.name || '' })

const addProviderGroup = (): void => {
  if (!Array.isArray(form.value.providerGroups)) form.value.providerGroups = []
  const g = {
    name: t('AiSet.Default.ProviderName', { n: form.value.providerGroups.length + 1 }),
    isDefault: form.value.providerGroups.length === 0,
    baseUrl: '', apiKey: '', proxyUrl: '', temperature: 0.2, maxTokens: 0, format: '',
    models: [{ name: 'deepseek-chat', isDefault: true }]
  }
  form.value.providerGroups.push(g)
  curProviderIdx.value = form.value.providerGroups.length - 1
}

const removeProviderGroup = (): void => {
  const groups = form.value.providerGroups || []
  if (groups.length <= 1) { $alert.error(t('AiSet.Alert.KeepOneGroup')); return }
  const wasDefault = groups[curProviderIdx.value]?.isDefault
  groups.splice(curProviderIdx.value, 1)
  if (wasDefault) groups[0].isDefault = true
  curProviderIdx.value = 0
}

const setDefaultProviderGroup = (): void => {
  if (!curProvider.value) return
  ;(form.value.providerGroups || []).forEach((g: any) => { g.isDefault = false })
  curProvider.value.isDefault = true
}

const addModel = (): void => {
  if (!curProvider.value) return
  if (!Array.isArray(curProvider.value.models)) curProvider.value.models = []
  const m = { name: `model-${curProvider.value.models.length + 1}`, isDefault: curProvider.value.models.length === 0 }
  curProvider.value.models.push(m)
  curModelIdx.value = curProvider.value.models.length - 1
}

const removeModel = (): void => {
  if (!curProvider.value) return
  const models = curProvider.value.models || []
  if (models.length <= 1) { $alert.error(t('AiSet.Alert.KeepOneModel')); return }
  const wasDefault = models[curModelIdx.value]?.isDefault
  models.splice(curModelIdx.value, 1)
  if (wasDefault) models[0].isDefault = true
  curModelIdx.value = 0
}

const setDefaultModel = (): void => {
  if (!curProvider.value || !curModel.value) return
  ;(curProvider.value.models || []).forEach((m: any) => { m.isDefault = false })
  curModel.value.isDefault = true
}

// 保存模型名（2026-09-05）：草稿提交，避免输入过程中组内查找失效导致名称清空
const saveModelName = (): void => {
  if (!curProvider.value || !curModel.value) return
  const name = modelNameDraft.value.trim()
  if (!name) { $alert.error(t('AiSet.Alert.ModelNameRequired')); return }
  const dup = (curProvider.value.models || []).some((m: any, mi: number) => mi !== curModelIdx.value && m.name === name)
  if (dup) { $alert.error(t('AiSet.Alert.ModelNameDuplicate'), t('AiSet.Alert.ModelNameUnique')); return }
  curModel.value.name = name
  $alert.success(t('common.saved'), t('AiSet.Alert.ModelNameUpdated', { name }))
}

// 保存前把「默认组+默认模型」同步回旧版 provider 字段（控制器 legacy 链路与旧 GUI 兼容）
const syncProviderFromGroups = (): void => {
  const groups = form.value.providerGroups || []
  const g = groups.find((x: any) => x.isDefault) || groups[0]
  if (!g) return
  const m = (g.models || []).find((x: any) => x.isDefault) || (g.models || [])[0]
  form.value.provider = {
    baseUrl: g.baseUrl || '', apiKey: g.apiKey || '', model: m?.name || '',
    proxyUrl: g.proxyUrl || '', temperature: g.temperature ?? 0.2, maxTokens: g.maxTokens || 0,
    format: g.format || ''
  }
  // 默认沙盒模式同步 legacy dangerConfirm（full 之外=需确认）
  form.value.agent.dangerConfirm = (form.value.agent.defaultSandbox || 'safe') !== 'full'
}

watch(() => props.config, (c) => {
  if (c) applyConfigToForm(c)
}, { immediate: true })

/**
 * applyConfigToForm —— 把控制器下发的整份 AiConfig 灌进表单（含所有兜底/归一化）。
 *
 * 2026-09-23 从 watch 回调里抽出来：保存成功后控制器会回传"写盘后重新读回"的整份配置，
 * 那时也要用它回填（让界面显示真实生效值），两处必须是同一套映射。
 */
function applyConfigToForm(c: any): void {
  {
    // 浅拷贝，避免引用问题
    form.value = JSON.parse(JSON.stringify(c))
    // 老版本控制器返回可能缺 proxyUrl/agent 新字段/promptGroups/skills，兜底补默认值
    if (!form.value.provider) form.value.provider = {} as any
    if (typeof form.value.provider.proxyUrl !== 'string') form.value.provider.proxyUrl = ''
    if (!form.value.agent) form.value.agent = {} as any
    // 确认超时（2026-09-23 修）：此前是 `if (!confirmTimeoutSec) = 120` 的**假值判定**，
    // 与 llmRetryCount / maxTokensPerTask / auditPerFindingTurns 同款陷阱 ——
    // 用户显式填 0（或非法值）会被静默改写回 120。改为三态判定：只在"真的缺省"时补默认。
    if (form.value.agent.confirmTimeoutSec === undefined
      || form.value.agent.confirmTimeoutSec === null
      || form.value.agent.confirmTimeoutSec === '') {
      form.value.agent.confirmTimeoutSec = 120
    }
    // 代码审计单条 LLM 调用上限（2026-09-13；2026-09-23 语义修正）：
    // 界面上已**不再渲染**这个输入框（用户诉求"这个不要设置上限"），但字段仍在表单里随保存提交
    // （协议兼容）。这里只做类型兜底，**绝不改写用户的值** ——
    // 旧实现 `(!avc || avc < 1) ? 3 : Math.min(15, …)` 正是"设了 11 重启变回 3"的直接凶手：
    //   ① `!avc` 把合法的 0（不限制）当假值改成 3；② `Math.min(15,…)` 把 >15 的值改小。
    // 现在：0/负数 = 不限制（原样保留）；正数原样保留；仅缺省（老控制器不回传）才补引擎默认 3。
    const avcRaw = (form.value.agent as any).auditVerifyMaxCalls
    form.value.agent.auditVerifyMaxCalls = (avcRaw === undefined || avcRaw === null || avcRaw === '')
      ? 3 : Math.trunc(Number(avcRaw))
    if (!Number.isFinite(form.value.agent.auditVerifyMaxCalls)) form.value.agent.auditVerifyMaxCalls = 3
    // 代码审计轮数（2026-09-14）：**缺省**（老控制器不回传）用合理默认 100/2；
    // 显式 0 表示"不限制"，需原样保留，不能与"缺省"混为一谈。
    const amsRaw = (form.value.agent as any).auditMaxSteps
    form.value.agent.auditMaxSteps = (amsRaw === undefined || amsRaw === null || amsRaw === '')
      ? 100 : Math.trunc(Number(amsRaw))
    // 单缺陷分析轮数（2026-09-23）：界面上直接填的就是轮数（不再做 "1+2N" 换算）。
    // 数值范围与控制器 / AiAgent caPocMaxRounds 一致：0=不限制（受 5 轮硬上限约束）；
    // 负数/非法 → 默认 2；正数收敛到 0~5。**不做 `!apf ? 0 : …` 这种假值判定**——
    // 那会把显式 0（不限制）吃掉（与 llmRetryCount 同款陷阱）。
    const apfRaw = (form.value.agent as any).auditPerFindingTurns
    form.value.agent.auditPerFindingTurns = (apfRaw === undefined || apfRaw === null || apfRaw === '')
      ? 2 : Math.min(5, Math.max(0, Math.floor(Number(apfRaw))))
    if (!Number.isFinite(form.value.agent.auditPerFindingTurns)) form.value.agent.auditPerFindingTurns = 2
    // LLM 调用重试（2026-09-16）：**缺省**（老控制器不回传该字段）用 10 次 / 6 秒；
    // 显式 0 表示"不重试 / 不等待"，必须原样保留 —— 与 auditMaxSteps 同款处理，
    // 不能把 0 当成"缺省"（否则用户设了 0 一保存又变回 10）。
    const lrcRaw = (form.value.agent as any).llmRetryCount
    form.value.agent.llmRetryCount = (lrcRaw === undefined || lrcRaw === null || lrcRaw === '')
      ? 10 : Math.max(0, Math.min(50, Math.floor(Number(lrcRaw))))
    const lriRaw = (form.value.agent as any).llmRetryIntervalSec
    form.value.agent.llmRetryIntervalSec = (lriRaw === undefined || lriRaw === null || lriRaw === '')
      ? 6 : Math.max(0, Math.min(120, Math.floor(Number(lriRaw))))
    // Token 预算/任务（2026-09-16 修正）：**0 不再被改写成默认值**。
    // 旧逻辑把 `<=0` 一律收敛到 200000，于是用户"填 0 保存"后界面又显示 200000
    // （用户反馈的原症状），而 0 的真实语义是"不限制"。
    // 语义与后端一致：0=不限制 / 负数=引擎默认 / 正数=上限，三者都原样保留。
    // 缺省（老控制器不回传该字段）才补引擎默认，避免界面显示空值。
    const mtpRaw = (form.value.agent as any).maxTokensPerTask
    form.value.agent.maxTokensPerTask = (mtpRaw === undefined || mtpRaw === null || mtpRaw === '')
      ? DEFAULT_TOKEN_BUDGET
      : normalizeTokenBudgetInput(mtpRaw, DEFAULT_TOKEN_BUDGET)
    // 自动构建审计 POC 三项（2026-09-13）：老控制器可能不回传 → 补默认
    if (typeof form.value.agent.auditAutoPoc !== 'boolean') form.value.agent.auditAutoPoc = true
    const apm = Number(form.value.agent.auditAutoPocMax)
    // 0=无上限（保留）；正数原样（旧版曾硬性截断到 200，会砍掉几百条发现的审计任务，已去除）；
    // 仅保留一个极高的兜底上限防误填天文数字
    form.value.agent.auditAutoPocMax = (Number.isFinite(apm) && apm >= 0) ? Math.min(100000, Math.floor(apm)) : 50
    const apr = Number(form.value.agent.auditAutoPocMinRank)
    form.value.agent.auditAutoPocMinRank = (apr === 4) ? 4 : 3
    // 一键构建 POC 单次上限（2026-09-16）：0=不限制；非法/负数回落 300
    const apb = Number(form.value.agent.auditPocBuildMax)
    form.value.agent.auditPocBuildMax = (Number.isFinite(apb) && apb >= 0) ? Math.floor(apb) : 300
    if (!form.value.agent.unattendedPolicy) form.value.agent.unattendedPolicy = 'deny'
    if (!form.value.agent.defaultSandbox) form.value.agent.defaultSandbox = form.value.agent.dangerConfirm === false ? 'full' : 'safe'
    // MCP 外置执行器队列兜底（2026-12-16）
    if (!form.value.executor) form.value.executor = { mode: 'builtin' } as any
    if (!form.value.executor.mode) form.value.executor.mode = 'builtin'
    if (!form.value.mcpQueue) form.value.mcpQueue = {} as any
    if (typeof form.value.mcpQueue.enabled !== 'boolean') form.value.mcpQueue.enabled = true
    if (typeof form.value.mcpQueue.autoEnqueueOnCrawl !== 'boolean') form.value.mcpQueue.autoEnqueueOnCrawl = true
    if (typeof form.value.mcpQueue.autoEnqueueOnVuln !== 'boolean') form.value.mcpQueue.autoEnqueueOnVuln = true
    if (typeof form.value.mcpQueue.autoEnqueueTaskLevel !== 'boolean') form.value.mcpQueue.autoEnqueueTaskLevel = true
    if (!form.value.mcpQueue.defaultSandbox) form.value.mcpQueue.defaultSandbox = 'safe'
    if (!form.value.mcpQueue.crawlGrouping) form.value.mcpQueue.crawlGrouping = 'per_interface'
    if (!Array.isArray(form.value.promptGroups)) form.value.promptGroups = []
    if (!Array.isArray(form.value.skills)) form.value.skills = []
    // 服务商组（2026-09-05）：老配置无 providerGroups 时由旧 provider 字段合成单组
    if (!Array.isArray(form.value.providerGroups) || !form.value.providerGroups.length) {
      form.value.providerGroups = [{
        name: t('AiSet.Field.DefaultProvider'), isDefault: true,
        baseUrl: form.value.provider.baseUrl || '', apiKey: form.value.provider.apiKey || '',
        proxyUrl: form.value.provider.proxyUrl || '', temperature: form.value.provider.temperature ?? 0.2,
        maxTokens: form.value.provider.maxTokens || 0, format: form.value.provider.format || '',
        models: [{ name: form.value.provider.model || 'deepseek-chat', isDefault: true }]
      }]
    }
    // 组级协议格式兜底：老配置无 format 字段时补空（=OpenAI Chat Completions）
    form.value.providerGroups.forEach((g: any) => { if (typeof g.format !== 'string') g.format = '' })
    const defIdx = form.value.providerGroups.findIndex((g: any) => g.isDefault)
    curProviderIdx.value = defIdx >= 0 ? defIdx : 0
  }
}

const save = (): void => {
  saving.value = true
  syncProviderFromGroups()
  // 保存前收敛（与控制器口径一致）：单缺陷分析轮数 0~5；审计轮数为整数（0=不限制，负数=沿用全局）
  // 2026-09-23：轮数是界面上的唯一入口，0 表示"不限制"——**不能用 `!apf` 判定**，
  // 那会把显式 0 改写成 0（碰巧同值）却在语义上把"不限制"打成"没填"；负数才回落 0。
  const apf = Number(form.value.agent.auditPerFindingTurns)
  form.value.agent.auditPerFindingTurns = Number.isFinite(apf)
    ? Math.min(5, Math.max(0, Math.floor(apf)))
    : 2
  const ams = Number(form.value.agent.auditMaxSteps)
  form.value.agent.auditMaxSteps = Number.isFinite(ams) ? Math.trunc(ams) : 100
  // 代码审计单条 LLM 调用上限（2026-09-23）：界面上没有输入框，字段随表单原样提交。
  // 只做整数化，**不设 1~15 收敛**（用户明确要求"不要设置上限"；旧收敛会把值悄悄改回 3）。
  const avc = Number(form.value.agent.auditVerifyMaxCalls)
  form.value.agent.auditVerifyMaxCalls = Number.isFinite(avc) ? Math.trunc(avc) : 0
  // LLM 调用重试（2026-09-16）：0=不重试 / 0=不等待都原样保留；越界收敛到 0~50 次、0~120 秒
  const lrc = Number(form.value.agent.llmRetryCount)
  form.value.agent.llmRetryCount = Number.isFinite(lrc) ? Math.max(0, Math.min(50, Math.floor(lrc))) : 10
  const lri = Number(form.value.agent.llmRetryIntervalSec)
  form.value.agent.llmRetryIntervalSec = Number.isFinite(lri) ? Math.max(0, Math.min(120, Math.floor(lri))) : 6
  // 自动构建 POC 上限：0=无上限（保留）；负数/非法=默认 50；不设 200 硬上限
  const apm = Number(form.value.agent.auditAutoPocMax)
  form.value.agent.auditAutoPocMax = (Number.isFinite(apm) && apm >= 0) ? Math.min(100000, Math.floor(apm)) : 50
  // Token 预算：支持「5000w」这类带单位输入 → 解析成数值再落库；
  // **0/负数原样保留**（0=不限制、负数=引擎默认），非法输入回落引擎默认而非静默写 0
  form.value.agent.maxTokensPerTask = normalizeTokenBudgetInput(
    form.value.agent.maxTokensPerTask, DEFAULT_TOKEN_BUDGET)

  // ── 2026-09-23：改走**按字段增量**保存（saveAiConfigPatch）────────────────
  //
  // 为什么不再整份提交 form.value：见 aiConfigBus.saveAiConfigPatch 的长注释。
  // 一句话：本页的 form 来自 props.config 快照，而提示词组/技能库两个 tab 也在整份写盘，
  // 任何一处用旧快照整份写回都会把别处已保存的改动静默回滚（用户实测："设了 11 重启变回 3"）。
  // 增量通道只提交本页拥有的字段，与别的 tab / 别的 GUI 并发编辑互不覆盖。
  //
  // 载荷只包含「本页负责的字段」：provider 组、browser、agent、trigger。
  // promptGroups / skills 不在其中（它们归 PromptGroupTab / SkillLibTab 管），
  // 因此**不需要**也不可能把这两段写空。
  const patch: Record<string, unknown> = {
    providerGroupsJson: form.value.providerGroups,
    ...aiConfigPatchOf('provider', form.value.provider),
    ...aiConfigPatchOf('browser', form.value.browser),
    ...aiConfigPatchOf('agent', form.value.agent),
    ...aiConfigPatchOf('trigger', form.value.trigger),
    ...aiConfigPatchOf('executor', form.value.executor || {}),
    ...aiConfigPatchOf('mcpQueue', form.value.mcpQueue || {}),
  }
  saveAiConfigPatch(patch, (ok: boolean, msg: string, latest: any) => {
    saving.value = false
    if (ok) {
      if (latest) {
        // 以控制器**写盘后重新读回**的整份配置回填表单：让界面显示的是真实生效值
        // （含控制器侧归一化结果），而不是"我以为提交上去的值"。
        applyConfigToForm(latest)
      }
      $alert.success(t('common.saved'), msg || t('AiSet.Alert.ConfigPushed'))
      emit('onConfigSaved')
      return
    }
    $alert.error(t('common.saveFailed'), msg || t('common.unknownError'))
  })
}
</script>

<style scoped>
.ai-settings-mask {
  position: fixed; inset: 0; background: rgba(15,23,42,0.4);
  display: flex; align-items: center; justify-content: center; z-index: 9999;
}
/* inline 模式（2026-09-01）：嵌入「设置」tab 的铺满容器 */
.ai-settings-inline {
  height: 100%; width: 100%; display: flex; background: #f1f5f9; overflow: hidden;
}
.ai-settings-inline-box {
  background: #ffffff; width: 100%; height: 100%; display: flex; flex-direction: column;
}
.ai-settings-box {
  background: #ffffff; border: 1px solid #e2e8f0; border-radius: 6px;
  width: 720px; max-width: 92vw; max-height: 88vh; display: flex; flex-direction: column;
}
.ai-settings-header {
  display: flex; align-items: center; padding: 12px 16px;
  border-bottom: 1px solid #e2e8f0; gap: 12px; font-size: 15px; font-weight: 600;
}
.ai-settings-online { font-size: 12px; color: #64748b; font-weight: normal; flex: 1; }
.ai-settings-body { padding: 12px 20px; overflow-y: auto; }
.ai-settings-footer {
  display: flex; justify-content: flex-end; gap: 8px; padding: 10px 16px;
  border-top: 1px solid #e2e8f0;
}
.ai-section { padding: 8px 0; border-bottom: 1px solid #e2e8f0; }
.ai-section:last-child { border-bottom: none; }
.ai-section h3 { font-size: 13px; margin-bottom: 8px; color: #475569; font-weight: 600; }
.ai-row { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; font-size: 12px; }
/* 双字段行（2026-09-14 修复布局）：每个「标签+输入框」自成一组，标签紧跟自己的输入框。
   原实现里 `.ai-row input{flex:1}` 会让第一个输入框吃掉整行剩余宽度、`.ai-row label{min-width:110px}`
   又把短标签（如「温度」）撑到 110px，于是第二个标签与它的输入框之间出现大片空白。 */
.ai-row-2 > .ai-field { display: flex; align-items: center; gap: 6px; flex: 1 1 0; min-width: 0; }
.ai-row-2 > .ai-field > label { min-width: 0; width: auto; white-space: nowrap; color: #64748b; }
.ai-row-2 > .ai-field > input,
.ai-row-2 > .ai-field > select { flex: 1 1 auto; min-width: 70px; }
.ai-row-2 > .ai-field > input[type='number'] { min-width: 90px; }
.ai-row label { min-width: 110px; color: #64748b; }
.ai-row label.ai-check { display: inline-flex; align-items: center; gap: 4px; min-width: 0; color: #1e293b; }
.ai-row input, .ai-row select {
  flex: 1; background: #f1f5f9; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 4px 8px; border-radius: 3px; font-size: 12px;
}
.ai-row input:focus, .ai-row select:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.ai-tip { font-size: 11px; color: #64748b; margin-top: 4px; }
.ai-hint { font-size: 11px; color: #64748b; }
.ai-btn {
  background: #e2e8f0; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 5px 12px; border-radius: 4px; cursor: pointer; font-size: 12px;
}
.ai-btn:hover { background: #cbd5e1; }
.ai-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.ai-btn-primary:disabled { background: #94a3b8; border-color: #94a3b8; cursor: not-allowed; }
/* 2026-09-05 功能按钮配色：蓝色=新增/保存，红色=删除，琥珀=设为默认（替代灰白观感） */
.ai-btn-blue { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.ai-btn-blue:hover:not(:disabled) { background: #3b6de0; border-color: #3b6de0; }
.ai-btn-red { background: #fff; border-color: #fca5a5; color: #dc2626; }
.ai-btn-red:hover:not(:disabled) { background: #fef2f2; border-color: #ef4444; }
.ai-btn-amber { background: #fff; border-color: #fcd34d; color: #b45309; }
.ai-btn-amber:hover:not(:disabled) { background: #fffbeb; border-color: #f59e0b; }
.ai-btn:disabled { opacity: 0.45; cursor: not-allowed; }
.ai-btn-secondary { background: #e2e8f0; }
.ai-list-select { max-width: 320px; background: #f1f5f9; color: #1e293b; border: 1px solid #e2e8f0; padding: 4px 8px; border-radius: 3px; font-size: 12px; }
.ai-btn-sm { padding: 3px 8px; font-size: 11px; }
.ai-input-xs { flex: 0 0 70px; width: 70px; }
.ai-rule-box { border: 1px dashed #e2e8f0; border-radius: 4px; padding: 6px 8px; margin: 4px 0 6px 0; }
.ai-rule-row { display: flex; align-items: center; gap: 6px; margin-bottom: 4px; font-size: 12px; }
.ai-rule-row select { background: #f1f5f9; color: #1e293b; border: 1px solid #e2e8f0; padding: 3px 6px; border-radius: 3px; font-size: 12px; }
.ai-rule-row input { flex: 1; background: #f1f5f9; color: #1e293b; border: 1px solid #e2e8f0; padding: 3px 6px; border-radius: 3px; font-size: 12px; }
.ai-row-top { align-items: flex-start; }
.ai-row-top label { margin-top: 4px; }
.ai-row textarea {
  flex: 1; background: #f1f5f9; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 5px 8px; border-radius: 3px; font-size: 12px; font-family: inherit; line-height: 1.5; resize: vertical;
}
.ai-row textarea:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
</style>
