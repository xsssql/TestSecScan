<!--
  TabConfig.vue —— 引擎配置页签（2026-09-27 二版）
  三引擎下拉切换编辑（一次编辑一个，保存仍是三引擎全量 SaveAssetCollectConfig）：
    · API Key（留空=保持不变，HasKey 脱敏回显）；
    · 「启用 API Key」勾选（KeyEnabled）——不勾=中转站模式：不携带官方 Key 参数/头，
      鉴权由自定义协议头承担（有些中转站有自己的接口方式）；
    · 自定义协议头（Headers，多行 "Name: Value"，随每次引擎请求发送）；
    · API 地址（ApiBase，中转站可改为自己的接口地址）。
  二版删除了每引擎「启用/停用」开关：是否参与采集由采集页勾选引擎决定，配置页开关冗余。
  长文字说明一律 TipBubble 气泡（不占版面、不截断）。
-->
<template>
  <section class="acp-card">
    <div class="acp-card-head">
      <span class="acp-card-title">{{ t.cfgTitle }}</span>
      <span class="acp-card-desc">{{ t.cfgDesc }}</span>
      <span class="acp-spacer"></span>
      <button class="acp-btn" :disabled="loading" @click="reload">{{ t.refresh }}</button>
    </div>
    <div class="acp-card-body">
      <div class="acp-grid">
        <div class="acp-field">
          <label>{{ t.cfgEngine }}</label>
          <select v-model="engineKey" class="acp-input">
            <option v-for="k in engineKeys" :key="k" :value="k">{{ engineLabel(k) }}</option>
          </select>
        </div>
        <div class="acp-field" v-if="engineKey === 'Fofa'">
          <label>{{ t.cfgEmail }}</label>
          <input class="acp-input" v-model.trim="cur.Email" :placeholder="t.phEmail" />
        </div>
        <div class="acp-field">
          <label>{{ t.cfgKey }}</label>
          <input class="acp-input" type="password" v-model.trim="cur.Key" :placeholder="keyPlaceholder" />
        </div>
        <div class="acp-field acp-field--check">
          <label class="acp-label-row">
            <span>{{ t.cfgKeyEnabled }}</span>
            <TipBubble :content="t.tipKeyEnabled" />
          </label>
          <label class="acp-switch">
            <input type="checkbox" v-model="cur.KeyEnabled" />
            <span class="acp-state" :class="{ on: cur.KeyEnabled }">{{ cur.KeyEnabled ? t.cfgKeyEnabled : '—' }}</span>
          </label>
        </div>
        <div class="acp-field acp-field--grow">
          <label class="acp-label-row">
            <span>{{ t.cfgApiBase }}</span>
            <TipBubble :content="t.tipApiBase" />
          </label>
          <input class="acp-input" v-model.trim="cur.ApiBase" :placeholder="cur.defApi" />
        </div>
      </div>
      <div class="acp-field acp-field--full">
        <label class="acp-label-row">
          <span>{{ t.cfgHeaders }}</span>
          <TipBubble :content="t.tipHeaders" />
        </label>
        <textarea class="acp-textarea" rows="4" v-model="cur.Headers" :placeholder="t.phHeaders"></textarea>
      </div>
      <div class="acp-actions">
        <button class="acp-btn acp-btn-primary" :disabled="saving" @click="save">{{ t.save }}</button>
        <span v-if="saved" class="acp-saved">{{ t.saved }}</span>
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
type EngineKey = (typeof engineKeys)[number]

interface EngineConf {
  Email: string
  Key: string
  KeyEnabled: boolean
  ApiBase: string
  Headers: string
  HasKey?: boolean
  defApi: string
}

const engines = reactive<Record<EngineKey, EngineConf>>({
  Fofa:    { Email: '', Key: '', KeyEnabled: true, ApiBase: '', Headers: '', defApi: 'https://fofa.info/api/v1/search/all' },
  Zoomeye: { Email: '', Key: '', KeyEnabled: true, ApiBase: '', Headers: '', defApi: 'https://api.zoomeye.hk/host/search' },
  Shodan:  { Email: '', Key: '', KeyEnabled: true, ApiBase: '', Headers: '', defApi: 'https://api.shodan.io/shodan/host/search' },
})

const engineKey = ref<EngineKey>('Fofa')
const cur = computed<EngineConf>(() => engines[engineKey.value])

const keyPlaceholder = computed(() => (cur.value.HasKey ? t.phKeyConfigured : t.phKey))

const loading = ref(false)
const saving = ref(false)
const saved = ref(false)
const msg = ref('')
const msgErr = ref(false)

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  setTimeout(() => { msg.value = '' }, 5000)
}

async function reload(): Promise<void> {
  loading.value = true
  try {
    const res = await sdk().tcpRequest.request('GetAssetCollectConfig', {}, 15000)
    const body = (res as any)?.Data ?? res
    if (body?.config) {
      for (const [k, v] of Object.entries(body.config as Record<string, any>)) {
        const e = (engines as any)[k]
        if (!e || !v) continue
        e.Email = String(v.Email || '')
        e.ApiBase = String(v.ApiBase || '')
        e.Headers = String(v.Headers || '')
        e.KeyEnabled = v.KeyEnabled !== false // 缺省视为启用（兼容旧数据无此字段）
        e.Key = ''            // Key 脱敏不下发：留空 = 保持不变
        e.HasKey = !!v.HasKey
      }
    }
  } catch (e: any) {
    showMsg(t.refresh + ': ' + (e?.message || e), true)
  } finally {
    loading.value = false
  }
}

async function save(): Promise<void> {
  saving.value = true
  try {
    const data: any = {}
    for (const [k, e] of Object.entries(engines)) {
      data[k] = {
        Email: String(e.Email || '').trim(),
        Key: String(e.Key || '').trim(),
        KeyEnabled: !!e.KeyEnabled,
        ApiBase: String(e.ApiBase || '').trim(),
        Headers: String(e.Headers || ''),
      }
    }
    await sdk().tcpRequest.request('SaveAssetCollectConfig', data, 15000)
    saved.value = true
    setTimeout(() => { saved.value = false }, 3000)
    showMsg(t.okConfigSaved)
  } catch (e: any) {
    showMsg(t.save + ': ' + (e?.message || e), true)
  } finally {
    saving.value = false
  }
}

onMounted(reload)
</script>
