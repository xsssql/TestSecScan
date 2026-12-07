<!-- HTTP_WS_SSE_Tab.vue - 扫描URL面板（包含 HTTP / WebSocket / SSE 三个子选项卡） -->
<template>
  <section class="task-panel">
    <!-- 子选项卡导航 -->
    <nav class="protocol-nav">
      <div class="protocol-tabs-wrapper">
        <button
            class="protocol-tab"
            :class="{ active: activeProtocolTab === 'http' }"
            @click="activeProtocolTab = 'http'"
        >
          <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
            <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
          </svg>
          {{ $t('common.protoHttp') }}
        </button>
        <button
            class="protocol-tab"
            :class="{ active: activeProtocolTab === 'websocket' }"
            @click="activeProtocolTab = 'websocket'"
        >
          <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M17 1l4 4-4 4"/>
            <path d="M3 11V9a4 4 0 0 1 4-4h14"/>
            <polyline points="7 23 3 19 7 15"/>
            <path d="M21 13v2a4 4 0 0 1-4 4H3"/>
          </svg>
          {{ $t('common.protoWs') }}
        </button>
        <button
            class="protocol-tab"
            :class="{ active: activeProtocolTab === 'sse' }"
            @click="activeProtocolTab = 'sse'"
        >
          <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>
          </svg>
          {{ $t('common.protoSse') }}
        </button>
      </div>
    </nav>

    <!-- HTTP协议面板 -->
    <div v-show="activeProtocolTab === 'http'" class="protocol-panel">
      <HTTP_ScanUrl
          ref="httpTabRef"
          :cn="cn"
          :HttpTaskListTableData="HttpTaskListTableData"
          :filterSettings = "filterSettings"
          :webTaskConf="webTaskConf"
          :GConfig ="GConfig"
          @openFilter="emit('openFilter')"
          @sendToReplay="emit('sendToReplayHTTP', $event)"
          @rowSelected="emit('rowSelected', $event)"
      />
    </div>

    <!-- WebSocket协议面板 -->
    <div v-show="activeProtocolTab === 'websocket'" class="protocol-panel">
      <WS_ScanUrl
          ref="wsTabRef"
          :cn="cn"
          :GConfig ="GConfig"
          :WebsocketTaskListTableData = "WebsocketTaskListTableData"
          :webTaskConf = "webTaskConf"
          @sendToReplay="emit('sendToReplayWebsocket', $event)"
          @rowSelected="emit('rowSelected', $event)"
      />
    </div>

    <!-- SSE协议面板 -->
    <div v-show="activeProtocolTab === 'sse'" class="protocol-panel">
      <SSE_ScanUrl
          ref="sseTabRef"
          :cn="cn"
          :SSETaskListTableData = "SSETaskListTableData"
          :GConfig ="GConfig"
          @sendToReplay="emit('sendToReplaySSE', $event)"
          @rowSelected="emit('rowSelected', $event)"
      />
    </div>

    <!-- 过滤器模态框（由父组件 NewWebTask 控制，这里只透传 open 事件） -->
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import HTTP_ScanUrl from '@/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue'
import WS_ScanUrl   from '@/components/subcomponent/NewWebTask/WS_ScanUrl.vue'
import SSE_ScanUrl  from '@/components/subcomponent/NewWebTask/SSE_ScanUrl.vue'

// ---- Props & Emits ----
interface Props {
  cn: any
  HttpTaskListTableData: any[]
  WebsocketTaskListTableData: any[]
  SSETaskListTableData: any[]
  GConfig?: Record<string, any>
  webTaskConf: Record<string, any>
  filterSettings?: Record<string, any>
}


const props = defineProps<Props>()

/*const props = defineProps<Props>({
  cn:                { type: Object, required: true },   // 语言包
  HttpTaskListTableData: { type: Array,  required: true },   // HTTP 流量数据（响应式数组）
  WebsocketTaskListTableData: { type: Array,  required: true },//websocket 流量数据
  SSETaskListTableData: { type: Array,  required: true },//SSE流量数据
  /!** 全局必要配置信息 *!/
  GConfig:        { type: Object, default: () => ({}) },
  webTaskConf:    { type: Object, required: true },
  /!** 过滤器配置，由父组件 NewWebTask.vue 传入 *!/
  filterSettings: {
    type: Object,
    default: () => ({})
  },
})*/

const emit = defineEmits<{
  (e: 'openFilter'): void

  (e: 'sendToReplayHTTP', payload: any): void
  (e: 'sendToReplayWebsocket', payload: any): void
  (e: 'sendToReplaySSE', payload: any): void

  (e: 'rowSelected', payload: any): void
}>()


// ---- 当前子 tab ----
const activeProtocolTab = ref<string>('http')

// ---- 子组件引用（父组件可通过 ref 调用） ----
const httpTabRef = ref<any>(null)
const wsTabRef   = ref<any>(null)
const sseTabRef  = ref<any>(null)

// 暴露子组件方法给父组件（如追加流量数据）
defineExpose({ httpTabRef, wsTabRef, sseTabRef, activeProtocolTab })
</script>

<style src="@/components/css/NewWebTask/HTTP_WS_SSE_Tab.css" scoped></style>
