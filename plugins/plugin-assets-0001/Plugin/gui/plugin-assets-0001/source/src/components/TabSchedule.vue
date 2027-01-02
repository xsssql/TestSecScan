<!--
  TabSchedule.vue —— 定时采集页签（2026-09-27 新增）
  控制器侧 goroutine 每 30s 巡检（AssetCollect.Schedule.*，SaveAssetScheduleConfig 保存即生效），
  到点由控制器自主执行采集（GUI 无需保持打开），结果照常落盘批次（Source=schedule）。
  说明：代理地址以保存本配置的 GUI 所配「抓包下游代理地址」为准（无 GUI 在场时的快照语义）。
-->
<template>
  <section class="acp-card">
    <div class="acp-card-head">
      <span class="acp-card-title">{{ t.schTitle }}</span>
      <span class="acp-spacer"></span>
      <TipBubble :content="t.tipSchedule" />
    </div>
    <div class="acp-card-body">
      <label class="acp-check acp-sch-enable">
        <input type="checkbox" v-model="conf.Enabled" />
        {{ t.schEnabled }}
      </label>

      <div class="acp-grid">
        <div class="acp-field">
          <label>{{ t.schInterval }}</label>
          <input class="acp-input acp-num" type="number" min="5" max="1440" v-model.number="conf.IntervalMinutes" />
        </div>
        <div class="acp-field">
          <label>{{ t.schSize }}</label>
          <input class="acp-input acp-num" type="number" min="1" max="10000" v-model.number="conf.Size" />
        </div>
        <div class="acp-field">
          <label>{{ t.schLastRun }}</label>
          <input class="acp-input acp-num" type="text" :value="lastRunText" disabled />
        </div>
      </div>

      <div class="acp-grid">
        <div class="acp-field acp-field--grow">
          <label>{{ t.schEngines }}</label>
          <span class="acp-checks">
            <label v-for="k in engineKeys" :key="'s-' + k" class="acp-check">
              <input type="checkbox" v-model="conf.Engines[k]" />{{ engineLabel(k) }}
            </label>
          </span>
        </div>
        <label class="acp-check">
          <input type="checkbox" v-model="conf.UseProxy" />
          {{ t.schUseProxy }}
          <TipBubble :content="t.tipSchProxy" />
        </label>
      </div>

      <div class="acp-field acp-field--full">
        <label>{{ t.schQueries }}</label>
        <textarea class="acp-textarea" rows="4" v-model="queriesText" :placeholder="t.phQuery"></textarea>
      </div>

      <div class="acp-actions">
        <button class="acp-btn acp-btn-primary" :disabled="saving" @click="save">{{ t.schSave }}</button>
        <span v-if="saved" class="acp-saved">{{ t.schSaved }}</span>
      </div>
      <div v-if="msg" class="acp-msg-inline" :class="{ err: msgErr }">{{ msg }}</div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { sdk } from '../tss'
import { engineLabel, i18n } from '../i18n'
import TipBubble from './TipBubble.vue'

const t = i18n.value
const engineKeys = ['Fofa', 'Zoomeye', 'Shodan'] as const

const conf = reactive<{
  Enabled: boolean
  IntervalMinutes: number
  Size: number
  UseProxy: boolean
  Engines: Record<string, boolean>
}>({ Enabled: false, IntervalMinutes: 60, Size: 100, UseProxy: false, Engines: { Fofa: true, Zoomeye: true, Shodan: true } })

const queriesText = ref('')
const lastRunRaw = ref('')
const saving = ref(false)
const saved = ref(false)
const msg = ref('')
const msgErr = ref(false)

const lastRunText = computed(() => (lastRunRaw.value ? lastRunRaw.value : t.schNever))

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  setTimeout(() => { msg.value = '' }, 5000)
}

async function reload(): Promise<void> {
  try {
    const res = await sdk().tcpRequest.request('GetAssetScheduleConfig', {}, 15000)
    const body = (res as any)?.Data ?? res
    const s = body?.schedule || {}
    conf.Enabled = !!s.Enabled
    conf.IntervalMinutes = Number(s.IntervalMinutes) || 60
    conf.Size = Number(s.Size) || 100
    conf.UseProxy = !!s.UseProxy
    for (const k of engineKeys) conf.Engines[k] = Array.isArray(s.Engines) ? s.Engines.includes(k) : true
    queriesText.value = Array.isArray(s.Queries) ? s.Queries.join('\n') : ''
    lastRunRaw.value = String(s.LastRun || '')
  } catch { /* 控制器不可达时保持默认值 */ }
}

async function save(): Promise<void> {
  const queries = queriesText.value.split('\n').map((s) => s.trim()).filter(Boolean)
  if (!queries.length) { showMsg(t.schWarnQueries, true); return }
  const engines = engineKeys.filter((k) => conf.Engines[k])
  saving.value = true
  try {
    const res = await sdk().tcpRequest.request('SaveAssetScheduleConfig', {
      Enabled: conf.Enabled,
      IntervalMinutes: Math.min(1440, Math.max(5, Number(conf.IntervalMinutes) || 60)),
      Engines: engines,
      Queries: queries,
      Size: Math.min(10000, Math.max(1, Number(conf.Size) || 100)),
      UseProxy: conf.UseProxy,
    }, 15000)
    const body = (res as any)?.Data ?? res
    if (body?.success) {
      saved.value = true
      setTimeout(() => { saved.value = false }, 3000)
      await reload()
    } else {
      showMsg(String(body?.error || 'save failed'), true)
    }
  } catch (e: any) {
    showMsg(String(e?.message || e), true)
  } finally {
    saving.value = false
  }
}

onMounted(reload)
</script>
