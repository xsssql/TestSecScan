<!-- TaskSettings3Tab.vue - 任务设置3面板（Hosts配置、协议头配置、限定扫描范围、跳过扫描配置；
     协议头配置 2026-10-25 自高级设置（TaskSettings4Tab）迁入，置于 Hosts 配置下方。
     高度按面板 5 份均分：Hosts/限定范围/跳过各占 1 份，协议头配置占 2 份（内含两个输入区） -->
<template>
  <section class="settings-panel">
    <!-- Hosts配置卡片 -->
    <div class="settings-card settings-card-fill">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/>
          <line x1="2" y1="12" x2="22" y2="12"/>
          <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>
        </svg>
        <h3 class="card-title">{{ $t('common.hostsConfig') }}<TipDot :tip="$t('TaskSettings3Tab.HintHosts')" /></h3>
      </div>
      <div class="card-body card-body-fill">
        <div class="form-group form-group-fill">
          <textarea
              v-model="props.webTaskConf.HostsContent"
              class="form-textarea form-textarea-fill"
              placeholder="127.0.0.1 localhost..."
              :disabled="isListening"
              :class="{ 'input-locked': isListening }"
          ></textarea>
        </div>
      </div>
    </div>

    <!-- 协议头配置卡片（2026-10-25 自高级设置迁入）：占 2 份高度，Cookie/自定义协议头上下各半 -->
    <div class="settings-card settings-card-fill settings-card-fill-x2">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 14H9V8h2v8zm4 0h-2V8h2v8z"/></svg>
        <h3 class="card-title">{{ $t('common.headersConfig') }}<TipDot :tip="$t('TaskSettings4Tab.HintHeaders')" /></h3>
      </div>
      <div class="card-body card-body-fill headers-body">
        <div class="form-group form-group-fill">
          <label class="form-label form-label-fill">{{ $t('common.cookieSettings') }}</label>
          <textarea
              v-model="props.webTaskConf.GlobalCookies"
              class="form-textarea form-textarea-fill"
              placeholder="Cookie: sessionid=abc123..."
          ></textarea>
        </div>
        <div class="form-group form-group-fill">
          <label class="form-label form-label-fill">{{ $t('common.customHeaders') }}</label>
          <textarea
              v-model="props.webTaskConf.DefaultCustomProtocolHeader"
              class="form-textarea form-textarea-fill"
              placeholder="User-Agent: CustomAgent/1.0..."
          ></textarea>
        </div>
      </div>
    </div>

    <!-- 限定扫描范围卡片 -->
    <div class="settings-card settings-card-fill">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <polygon points="5 3 19 12 5 21 5 3"/>
          <line x1="19" y1="3" x2="19" y2="21"/>
        </svg>
        <h3 class="card-title">{{ $t('common.scanScope') }}<TipDot :tip="$t('TaskSettings3Tab.HintScanScope')" /></h3>
      </div>
      <div class="card-body card-body-fill">
        <div class="form-group form-group-fill">
          <textarea
              v-model="props.webTaskConf.ScanningRange"
              class="form-textarea form-textarea-fill"
              placeholder="example.com&#10;http://example.com&#10;http://example.com/admin&#10;192.168.1.0/24&#10;*.google.com"
          ></textarea>
        </div>
      </div>
    </div>

    <!-- 跳过扫描配置卡片 -->
    <div class="settings-card settings-card-fill">
      <div class="card-header">
        <svg class="header-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <polygon points="5 3 19 12 5 21 5 3"/>
          <line x1="19" y1="3" x2="19" y2="21"/>
        </svg>
        <h3 class="card-title">{{ $t('common.skipScanConfig') }}<TipDot :tip="$t('TaskSettings3Tab.HintSkipScan')" /></h3>
      </div>
      <div class="card-body card-body-fill">
        <div class="form-group form-group-fill">
          <textarea
              v-model="props.webTaskConf.SkipScanDomainIP"
              class="form-textarea form-textarea-fill"
              placeholder="example.com&#10;http://example.com/admin&#10;192.168.1.1&#10;*.google.com"
          ></textarea>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { WebTaskConf,GConfigState,HttpTrafficRow,ScanNode,MatchReplacementRule,DomainItem,ScheduleTask,FilterSettings,WebsocketRow,SSERow,TcpMessage,CollectResult } from '@/components/type/WebTaskType'
import TipDot from '@/components/common/TipDot.vue'
const { t } = useI18n()


// ---- Props ----
const props = defineProps<{
  webTaskConf: WebTaskConf
  isListening: boolean
}>()
</script>

<style src="@/components/css/NewWebTask/TaskSettings3Tab.css" scoped></style>