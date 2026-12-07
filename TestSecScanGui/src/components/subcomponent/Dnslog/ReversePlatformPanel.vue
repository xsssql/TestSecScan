<!--
  ReversePlatformPanel.vue —— GUI 反连平台（聚合页）
  DNSLog 记录 / ICMP 反连 / TCP 端口 / UDP 端口 四个选择夹（Tab），
  以按钮形式切换，内部复用原有四个子面板组件。
  注：原「黑名单」Tab 已于 2026-10-08 下架 —— 黑名单是平台级全局名单，
  只保留在 TestSecVulnService 管理后台（见 CLAUDE.md 3.544）。
-->
<template>
  <div class="reverse-platform-panel">
    <!-- 顶部 Tab 选择夹 -->
    <div class="rp-tabs">
      <button
          v-for="tab in tabs"
          :key="tab.key"
          class="rp-tab-btn"
          :class="{ active: activeTab === tab.key }"
          @click="activeTab = tab.key"
      >
        {{ $t(tab.labelKey) }}
      </button>
    </div>

    <!-- Tab 内容区 -->
    <div class="rp-tab-content">
      <DnslogRecordPanel v-show="activeTab === 'dnslog'"/>
      <IcmpRecordPanel v-show="activeTab === 'icmp'"/>
      <TcpPortPanel v-show="activeTab === 'tcp'"/>
      <UdpPortPanel v-show="activeTab === 'udp'"/>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import DnslogRecordPanel from './DnslogRecordPanel.vue'
import IcmpRecordPanel from './IcmpRecordPanel.vue'
import TcpPortPanel from './TcpPortPanel.vue'
import UdpPortPanel from './UdpPortPanel.vue'

type RPTabKey = 'dnslog' | 'icmp' | 'tcp' | 'udp'

// 存 **labelKey** 而非译文：模块/顶格常量里的文案只在 setup 求值一次，切语言不会重译
// （3.154.4 的约定；同类坑见 CLAUDE.md 3.163）。模板里用 $t(tab.labelKey) 渲染。
const tabs: Array<{ key: RPTabKey; labelKey: string }> = [
  { key: 'dnslog', labelKey: 'Dnslog.Tab.Record' },
  { key: 'icmp', labelKey: 'Dnslog.Tab.Icmp' },
  { key: 'tcp', labelKey: 'Dnslog.Tab.Tcp' },
  { key: 'udp', labelKey: 'Dnslog.Tab.Udp' }
]

const activeTab = ref<RPTabKey>('dnslog')
</script>

<style scoped>
.reverse-platform-panel {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* 顶部选择夹（2026-10-10 紧凑化：Tab 高度 34px → 24px，容器内边距减半） */
.rp-tabs {
  flex-shrink: 0;
  display: flex;
  height: 36px;
  align-items: center;
  gap: 5px;
  flex-wrap: nowrap;
  overflow: hidden;
  padding: 5px 8px;
  background: linear-gradient(180deg, #ffffff 0%, #f4f6f9 100%);
  border-bottom: 1px solid #e5e9f0;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.04);
}

.rp-tab-btn {
  flex: 0 1 auto;
  min-width: 0;
  max-width: 220px;
  padding: 2px 12px;
  border: 1px solid #d7dee8;
  border-radius: 6px;
  background: linear-gradient(180deg, #ffffff 0%, #f1f5f9 100%);
  color: #64748b;
  height: 32px;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.6;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  outline: none;
  user-select: none;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  position: relative;
}

.rp-tab-btn:hover {
  border-color: #bfdbfe;
  color: #1e40af;
  background: linear-gradient(180deg, #ffffff 0%, #eef4ff 100%);
}

.rp-tab-btn.active {
  background: linear-gradient(135deg, #4f46e5 0%, #6366f1 100%);
  border-color: #4f46e5;
  color: #ffffff;
  font-weight: 700;
}

.rp-tab-btn:focus-visible {
  box-shadow: 0 0 0 2px rgba(79, 70, 229, 0.25);
}

/* Tab 内容区 */
.rp-tab-content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  background: #ffffff;
}
</style>
