<!--
  /src/components/subcomponent/AiAgent/HardeningTab.vue
  安全加固 tab（2026-12-19，AI-ARTEX 融合第二轮 R8–R10 + 拨号锁定）。
  这些开关原先只认 AiAgent 所在机器的环境变量——AiAgent 可能部署在远程服务器上批量运行，改不了环境变量。
  现在它们随 AiConfig.agent.hardening 由控制器下发：本页保存后控制器广播给所有在线 AiAgent，
  代理侧热更新（无需重启）。代理侧优先级：环境变量 > 下发配置 > 默认值（环境变量只留给单机调试）。
  保存走 saveAiConfigPatch（按字段增量），不会回滚其它 tab 的改动。
-->
<template>
  <div class="hd-tab">
    <div class="hd-toolbar">
      <span class="hd-count">{{ $t('AiHardening.CountInfo', { on: onCount, total: switches.length }) }}</span>
      <span class="hd-note">{{ $t('AiHardening.DeliveryNote', { n: onlineCount }) }}</span>
      <button class="ai-btn ai-btn-primary ai-btn-sm" :disabled="saving" @click="save">{{ saving ? $t('common.saving') : $t('common.save') }}</button>
    </div>

    <div class="hd-body">
      <div class="hd-section-title">{{ $t('AiHardening.Section.Switches') }}</div>
      <div v-for="s in switches" :key="s.key" class="hd-row">
        <label class="hd-row-main">
          <input v-model="state[s.key]" type="checkbox" />
          <span class="hd-row-title">{{ $t(s.title) }}</span>
          <span class="hd-default" :class="s.defaultOn ? 'on' : 'off'">{{ s.defaultOn ? $t('AiHardening.DefaultOn') : $t('AiHardening.DefaultOff') }}</span>
        </label>
        <div class="hd-row-desc">{{ $t(s.desc) }}</div>
      </div>

      <div class="hd-section-title">{{ $t('AiHardening.Section.Egress') }}</div>
      <div class="hd-row">
        <label class="hd-row-main">
          <span class="hd-row-title">{{ $t('AiHardening.Egress.Title') }}</span>
          <select v-model="state.egressMode" class="hd-select">
            <option v-for="m in egressModes" :key="m" :value="m">{{ $t('AiHardening.Egress.Mode.' + m) }}</option>
          </select>
        </label>
        <div class="hd-row-desc">{{ $t('AiHardening.Egress.Desc') }}</div>
      </div>

      <div class="hd-section-title">{{ $t('AiHardening.Section.Fallbacks') }}</div>
      <div class="hd-row">
        <div class="hd-row-desc">{{ $t('AiHardening.Fallbacks.Desc') }}</div>
        <textarea v-model="state.fallbacksJson" class="hd-textarea" spellcheck="false" :placeholder="$t('AiHardening.Fallbacks.Placeholder')"></textarea>
        <div v-if="fallbacksError" class="hd-error">{{ fallbacksError }}</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getCachedAiConfig, saveAiConfigPatch } from './aiConfigBus'

const props = defineProps<{ onlineCount: number }>()
const { t } = useI18n()

// 开关定义：key = agent.hardening 下的字段；defaultOn 只影响徽标展示，真实默认值由代理侧判定
const switches = [
  { key: 'pinDial', defaultOn: true, title: 'AiHardening.Switch.PinDial.Title', desc: 'AiHardening.Switch.PinDial.Desc' },
  { key: 'resolveCheck', defaultOn: true, title: 'AiHardening.Switch.ResolveCheck.Title', desc: 'AiHardening.Switch.ResolveCheck.Desc' },
  { key: 'assessUa', defaultOn: false, title: 'AiHardening.Switch.AssessUa.Title', desc: 'AiHardening.Switch.AssessUa.Desc' },
  { key: 'llmFailover', defaultOn: false, title: 'AiHardening.Switch.LlmFailover.Title', desc: 'AiHardening.Switch.LlmFailover.Desc' },
  { key: 'sideQuestion', defaultOn: true, title: 'AiHardening.Switch.SideQuestion.Title', desc: 'AiHardening.Switch.SideQuestion.Desc' },
  { key: 'riskScore', defaultOn: true, title: 'AiHardening.Switch.RiskScore.Title', desc: 'AiHardening.Switch.RiskScore.Desc' },
  { key: 'llmJudge', defaultOn: false, title: 'AiHardening.Switch.LlmJudge.Title', desc: 'AiHardening.Switch.LlmJudge.Desc' },
  { key: 'trafficGuard', defaultOn: false, title: 'AiHardening.Switch.TrafficGuard.Title', desc: 'AiHardening.Switch.TrafficGuard.Desc' },
  { key: 'trafficAudit', defaultOn: false, title: 'AiHardening.Switch.TrafficAudit.Title', desc: 'AiHardening.Switch.TrafficAudit.Desc' },
]
const egressModes = ['off', 'quiet', 'balanced', 'aggressive']

const state = reactive<Record<string, any>>({
  pinDial: true, resolveCheck: true, assessUa: false, llmFailover: false, sideQuestion: true, riskScore: true, llmJudge: false, trafficGuard: false,
  trafficAudit: false,   // 与「流量监控」tab 顶部是同一个开关（2027-01-02）
  egressMode: 'off', fallbacksJson: '',
})
const saving = ref(false)
const fallbacksError = ref('')

const onCount = computed(() => switches.filter(s => state[s.key]).length)

// 三态字符串 → 勾选框：空=默认，"1"=开，"0"=关
function triToBool(v: unknown, defaultOn: boolean): boolean {
  const s = String(v ?? '').trim().toLowerCase()
  if (s === '') return defaultOn
  return !(s === '0' || s === 'false' || s === 'off')
}

function loadFromCache() {
  const cfg: any = getCachedAiConfig()
  const h: any = cfg?.agent?.hardening || {}
  for (const s of switches) state[s.key] = triToBool(h[s.key], s.defaultOn)
  const mode = String(h.egressMode ?? '').trim()
  state.egressMode = egressModes.includes(mode) ? mode : 'off'
  // 备用模型：provider.fallbacks 是数组；没有时看 providerGroups 之外的 legacy 字段
  const list: any[] = Array.isArray(cfg?.provider?.fallbacks) ? cfg.provider.fallbacks : []
  state.fallbacksJson = list.length ? JSON.stringify(list, null, 2) : ''
}
loadFromCache()
watch(() => getCachedAiConfig(), loadFromCache)

function save() {
  fallbacksError.value = ''
  let fallbacksRaw: any = ''
  const text = String(state.fallbacksJson || '').trim()
  if (text) {
    try {
      const parsed = JSON.parse(text)
      if (!Array.isArray(parsed)) throw new Error('not array')
      fallbacksRaw = parsed
    } catch {
      fallbacksError.value = t('AiHardening.Fallbacks.BadJson')
      return
    }
  }
  saving.value = true
  const patch: Record<string, unknown> = {}
  for (const s of switches) patch[`agent.hardening.${s.key}`] = state[s.key] === s.defaultOn ? '' : (state[s.key] ? '1' : '0')
  patch['agent.hardening.egressMode'] = state.egressMode
  patch['provider.fallbacksJson'] = fallbacksRaw
  saveAiConfigPatch(patch, () => { saving.value = false })
}
</script>

<style scoped>
.hd-tab { display: flex; flex-direction: column; height: 100%; background: #fff; }
.hd-toolbar {
  display: flex; align-items: center; gap: 10px; padding: 8px 14px;
  border-bottom: 1px solid #e2e8f0; background: #f8fafc;
}
.hd-toolbar .ai-btn-primary { margin-left: auto; }
.hd-count { font-size: 12px; color: #475569; font-weight: 600; }
.hd-note { font-size: 12px; color: #64748b; }
.hd-body { padding: 10px 16px 20px; overflow: auto; flex: 1; }
.hd-section-title { font-size: 13px; font-weight: 600; color: #0f172a; margin: 14px 0 6px; padding-bottom: 4px; border-bottom: 1px solid #e2e8f0; }
.hd-row { padding: 8px 10px; border: 1px solid #e2e8f0; border-radius: 6px; margin-bottom: 8px; }
.hd-row-main { display: flex; align-items: center; gap: 8px; }
.hd-row-title { font-size: 13px; font-weight: 600; color: #0f172a; }
.hd-row-desc { font-size: 12px; color: #64748b; margin-top: 3px; line-height: 1.5; }
.hd-default { font-size: 11px; padding: 1px 6px; border-radius: 9px; }
.hd-default.on { background: #dcfce7; color: #166534; }
.hd-default.off { background: #f1f5f9; color: #64748b; }
.hd-select { font-size: 12px; padding: 2px 6px; border: 1px solid #cbd5e1; border-radius: 4px; }
.hd-textarea {
  width: 100%; min-height: 110px; margin-top: 6px; font-family: ui-monospace, Consolas, monospace; font-size: 12px;
  padding: 8px; border: 1px solid #cbd5e1; border-radius: 6px; box-sizing: border-box; resize: vertical;
}
.hd-error { color: #b91c1c; font-size: 12px; margin-top: 4px; }
</style>
