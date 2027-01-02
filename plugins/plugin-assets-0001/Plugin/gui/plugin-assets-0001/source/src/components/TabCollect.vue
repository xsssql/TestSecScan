<!--
  TabCollect.vue —— 采集页签（2026-09-27 二版）
    · 多关键字采集：输入回车/点「添加」成 chip（上限 20，可删）——引擎×关键字并发查询，
      结果合并去重进同一批次（控制器 AssetCollectQuery Queries[]，兼容旧单 Query）；
    · 引擎勾选（勾=参与本次采集，替代旧「引擎配置页启用/停用」开关）；
    · 「经抓包下游代理访问」勾选（UseProxy）：控制器访问引擎 API 走
      「设置 > 基础设置 > 抓包下游代理地址」；
    · 采集完成 emit('collected', batchId)，宿主切到结果页签。
-->
<template>
  <section class="acp-card">
    <div class="acp-card-head">
      <span class="acp-card-title">{{ t.tabCollect }}</span>
      <span class="acp-spacer"></span>
      <TipBubble :content="t.tipSyntax" />
    </div>
    <div class="acp-card-body">
      <div class="acp-grid">
        <div class="acp-field acp-field--grow">
          <label>{{ t.qEngines }}</label>
          <span class="acp-checks">
            <label v-for="k in engineKeys" :key="'q-' + k" class="acp-check">
              <input type="checkbox" v-model="queryOn[k]" />{{ engineLabel(k) }}
            </label>
          </span>
        </div>
        <div class="acp-field">
          <label>{{ t.qSize }}</label>
          <input class="acp-input acp-num" type="number" min="1" max="10000" v-model.number="querySize" />
        </div>
      </div>

      <div class="acp-field acp-field--full">
        <label>{{ t.qQuery }}</label>
        <div class="acp-kw-row">
          <input
              class="acp-input acp-kw-input" v-model.trim="kwInput" :placeholder="t.phQuery"
              @keyup.enter="addKeyword"
          />
          <button class="acp-btn" @click="addKeyword">{{ t.addKeyword }}</button>
          <button class="acp-btn" :disabled="!keywords.length" @click="keywords = []">{{ t.clearKeywords }}</button>
        </div>
        <div class="acp-chips" v-if="keywords.length">
          <span v-for="(k, i) in keywords" :key="k + '-' + i" class="acp-chip" :title="k">
            {{ k }}
            <button class="acp-chip-x" @click="keywords.splice(i, 1)" :aria-label="'remove ' + k">×</button>
          </span>
        </div>
      </div>

      <div class="acp-options">
        <label class="acp-check">
          <input type="checkbox" v-model="useProxy" />
          {{ t.qUseProxy }}
          <TipBubble :content="t.tipUseProxy" />
        </label>
        <label class="acp-check acp-auto">
          <input type="checkbox" v-model="autoSend" />
          {{ t.qAutoSend }}
          <TipBubble :content="t.tipAutoSend" />
        </label>
      </div>

      <div class="acp-actions">
        <button class="acp-btn acp-btn-primary acp-collect" :disabled="collecting" @click="collect">
          {{ collecting ? t.collecting : t.collect }}
        </button>
      </div>

      <div v-if="queryErrors.length" class="acp-err">
        <div v-for="(e, i) in queryErrors" :key="i">⚠ {{ e.engine }}: {{ e.error }}</div>
      </div>
      <div v-if="msg" class="acp-msg-inline" :class="{ err: msgErr }">{{ msg }}</div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { sdk } from '../tss'
import { engineLabel, fmt, i18n } from '../i18n'
import TipBubble from './TipBubble.vue'

const emit = defineEmits<{ (e: 'collected', batchId: string): void }>()

const t = i18n.value
const MAX_KEYWORDS = 20

const engineKeys = ['Fofa', 'Zoomeye', 'Shodan'] as const
const queryOn = reactive<Record<string, boolean>>({ Fofa: true, Zoomeye: true, Shodan: true })

const kwInput = ref('')
const keywords = ref<string[]>([])
const querySize = ref(100)
const collecting = ref(false)
const queryErrors = ref<Array<{ engine: string; error: string }>>([])
const autoSend = ref(true)
const useProxy = ref(false)
const msg = ref('')
const msgErr = ref(false)

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  setTimeout(() => { msg.value = '' }, 6000)
}

function addKeyword(): void {
  const v = kwInput.value.trim()
  if (!v) return
  if (keywords.value.includes(v)) { kwInput.value = ''; return }
  if (keywords.value.length >= MAX_KEYWORDS) return
  keywords.value.push(v)
  kwInput.value = ''
}

async function collect(): Promise<void> {
  const sel = engineKeys.filter((k) => queryOn[k])
  if (!sel.length) { showMsg(t.warnNoEngine, true); return }
  if (!keywords.value.length) {
    // 支持直接在输入框敲完不点添加：回车已入列；这里兜底取输入框
    if (kwInput.value.trim()) { addKeyword() } else { showMsg(t.warnNoQuery, true); return }
  }
  collecting.value = true
  queryErrors.value = []
  try {
    const res = await sdk().tcpRequest.request('AssetCollectQuery', {
      Engines: sel,
      Queries: keywords.value,
      Size: Math.min(10000, Math.max(1, Number(querySize.value) || 100)),
      UseProxy: useProxy.value,
    }, 120000)
    const body = (res as any)?.Data ?? res
    if (body?.success) {
      queryErrors.value = Array.isArray(body.errors) ? body.errors : []
      const total = body.batch?.Total ?? 0
      showMsg(fmt(t.okCollected, String(total)))
      const batchId = String(body.batch?.Id || '')
      if (batchId) {
        if (autoSend.value) await autoSendBatch(batchId, total)
        emit('collected', batchId)
      }
    } else {
      showMsg(String(body?.error || 'query failed'), true)
    }
  } catch (e: any) {
    showMsg(String(e?.message || e), true)
  } finally {
    collecting.value = false
  }
}

// 采集完成后自动发送：资产明细控制器侧只回元信息（大批次保护），这里分页拉全再送。
// 上限 AUTO_SEND_MAX（5 万条）：更大的批次自动发送既慢也容易把任务 URL 列表撑爆，提示手动分批。
const AUTO_SEND_MAX = 50000
const PAGE_SIZE = 1000

async function autoSendBatch(batchId: string, total: number): Promise<void> {
  if (!total) return
  if (total > AUTO_SEND_MAX) { showMsg(fmt(t.tipAutoSendLimit, String(AUTO_SEND_MAX)), false); return }
  try {
    const urls: string[] = []
    for (let p = 1; p * PAGE_SIZE <= Math.ceil(total / PAGE_SIZE) * PAGE_SIZE; p++) {
      const res = await sdk().tcpRequest.request('GetAssetBatchPage', { Id: batchId, Page: p, PageSize: PAGE_SIZE }, 60000)
      const body = (res as any)?.Data ?? res
      if (!body?.success) break
      for (const a of (body.assets || [])) if (a?.Url) urls.push(a.Url)
      if (urls.length >= total) break
    }
    if (!urls.length) return
    await sdk().webTask.sendUrls(urls)
    showMsg(fmt(t.okSent, String(urls.length)))
  } catch (e: any) {
    showMsg(t.errSent + ': ' + (e?.message || e), true)
  }
}

defineExpose({ queryOn, keywords, querySize, useProxy, autoSend })
</script>
