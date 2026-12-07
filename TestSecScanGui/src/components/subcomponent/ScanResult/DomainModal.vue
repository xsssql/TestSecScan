<!--文件名:DomainModal.vue-->
<!--
  域名详情（2026-09-24 重做）

  此前弹窗里是**写死的假内容**：协议头固定 `GET / HTTP/1.1` + `Host: <域名>`、
  响应固定 `HTTP/1.1 200 OK` —— 无论点哪个域名都一样，等于没数据。

  现在展示控制器真实算出来的域名信息（`TaskScanResult.Domains` 的 DomainInfo：
  域名 / 对应 IP / 资产(URL)数）。数据来源见 ScanResult.vue 的 taskDomains。
  没有 IP/资产数（回退自任务配置 ScanDomain 时）就不显示对应行，而不是编一个。
-->
<template>
  <div class="modal-overlay" @click.self="$emit('close')">
    <div class="modal-content">
      <div class="modal-header">
        <h3>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
          {{ $t('common.domain') }}: {{ domainInfo.domain }}
        </h3>
        <button class="close-btn" @click="$emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
        </button>
      </div>
      <div class="modal-body">
        <div class="meta-grid">
          <div class="meta-item"><span class="meta-label">{{ $t('common.domain') }}</span><span class="meta-value">{{ domainInfo.domain }}</span></div>
          <div v-if="domainInfo.ip" class="meta-item"><span class="meta-label">{{ $t('common.nodeIp') }}</span><span class="meta-value">{{ domainInfo.ip }}</span></div>
          <div v-if="domainInfo.assetCount" class="meta-item"><span class="meta-label">{{ $t('common.total') }}</span><span class="meta-value">{{ domainInfo.assetCount }}</span></div>
        </div>
        <div v-if="!domainInfo.ip && !domainInfo.assetCount" class="empty-hint">{{ $t('common.noData') }}</div>
        <!-- 站点技术画像（2026-10-22 上报 / 2026-10-24 链路化）：主链 WordPress › PHP › Nginx + 全维度徽章 -->
        <div v-if="domainInfo.profile && profileChain.main.length" class="profile-box">
          <div class="profile-title">{{ $t('common.siteProfile') }}</div>
          <FingerChainView :main="profileChain.main" :badges="profileChain.badges"
            :empty-text="$t('common.noProfile')" />
          <div v-if="domainInfo.profile.Coverage" class="profile-coverage">
            {{ $t('common.fingerprintCoverage') }}: {{ domainInfo.profile.Coverage }}
          </div>
        </div>
        <div v-else class="profile-box profile-empty">{{ $t('common.noProfile') }}</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FingerChainView from '@/components/Fingerprint/FingerChainView.vue'

const { t } = useI18n()
const props = defineProps<{ domainInfo: any }>()

// DomainFingerprint 七维数组 → 链路视图（主链 app›lang›server，徽章 os/waf/cdn/device）
const profileChain = computed(() => {
  const pr = props.domainInfo?.profile || {}
  const seg = (dim: string, ids?: string[]) => ({
    dim,
    names: (Array.isArray(ids) ? ids : []).map((s: string) => String(s).trim()).filter(Boolean),
  })
  const main = [seg('app', pr.Apps), seg('lang', pr.Lang), seg('server', pr.Servers)]
    .filter((s) => s.names.length > 0)
  const badges = [seg('os', pr.Oses), seg('waf', pr.Wafs), seg('cdn', pr.Cdns), seg('device', pr.Devices)]
    .filter((s) => s.names.length > 0)
  return { main, badges }
})
defineEmits(['close'])
</script>

<style scoped>
.modal-overlay { position: fixed; inset: 0; background: rgba(0,0,0,0.4); display: flex; align-items: center; justify-content: center; z-index: 1000; }
.modal-content { background: #fff; border-radius: 10px; width: 90%; max-width: 700px; max-height: 75vh; display: flex; flex-direction: column; box-shadow: 0 12px 40px rgba(0,0,0,0.2); }
.modal-header { display: flex; align-items: center; justify-content: space-between; padding: 14px 18px; border-bottom: 1px solid #f1f5f9; }
.modal-header h3 { display: flex; align-items: center; gap: 8px; font-size: 14px; color: #1e293b; }
.close-btn { padding: 4px; border: none; background: none; cursor: pointer; color: #94a3b8; border-radius: 4px; transition: all 0.15s; }
.close-btn:hover { background: #f1f5f9; color: #475569; }
.modal-body { flex: 1; overflow-y: auto; padding: 18px; }
.meta-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; padding: 12px; background: #f8fafc; border-radius: 6px; }
.meta-item { display: flex; flex-direction: column; gap: 4px; font-size: 12px; }
.meta-label { color: #94a3b8; font-weight: 500; }
.meta-value { color: #334155; font-weight: 600; word-break: break-all; }
.empty-hint { padding: 16px 0; text-align: center; color: #94a3b8; font-size: 12px; }
.profile-box { margin-top: 14px; padding: 12px; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 6px; display: flex; flex-direction: column; gap: 8px; }
.profile-title { font-size: 12px; font-weight: 700; color: #334155; }
.profile-row { display: flex; align-items: flex-start; gap: 10px; }
.profile-tags { display: flex; flex-wrap: wrap; gap: 4px; }
.profile-tag { display: inline-block; padding: 1px 7px; border-radius: 8px; font-size: 11px; line-height: 18px; border: 1px solid transparent; }
.profile-tag-lang { background: #eef3ff; color: #3b6fd4; border-color: #d6e2ff; }
.profile-tag-app { background: #eefaf3; color: #1f8a5b; border-color: #c9efdc; }
.profile-tag-server { background: #fff8e6; color: #a06a00; border-color: #f3e0b5; }
.profile-coverage { font-size: 11px; color: #94a3b8; }
.profile-empty { color: #94a3b8; font-size: 12px; }
</style>
