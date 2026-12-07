<!-- StatusBar.vue -->
<template>
  <!-- 底部状态栏（只保留状态提示行；原「HTTP请求数/发包数/漏洞库/POC进度/AI进度/高/中/低危」
       指标行已按用户要求删除 —— 2026-10-22） -->
  <div class="status-bar-container">
    <!-- 状态提示 -->
    <div class="status-message-row">
      <div class="status-message-header">
        <img :src="status_bar_icon_status" class="status-icon">
        <span class="status-label">{{ $t('TaskList.Page.Filter.Status') }}</span>
      </div>
      <div class="status-message-content">
        <span class="status-message-text" :style="sensitiveTip ? { color: '#d97706', fontWeight: 500 } : undefined">{{ sensitiveTip || TipMsg || '准备就绪' }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, onMounted, onUnmounted } from 'vue';
import { eventBus }  from '@/components/js/utils/eventBus';// 导入事件总线
import tcpBus from "@/components/js/utils/tcpBus";// 引入TCP事件总线
// 图片资源（只保留状态提示行的图标；指标行已删除）
import status_bar_icon_status from '@/img/status_bar_icon_status.png';
import {$alert} from "@/components/js/utils/alert";


// 保存取消订阅函数，组件销毁时调用

const { t } = useI18n()
let unsubscribeTcp: null | (() => void) = null;
let unsubscribeMsgTips: null | (() => void) = null; // 新增：MsgTips 取消订阅

// 状态提示
const TipMsg = ref<string>('');
const receivedData = ref<string>(''); // 存储接收到的 Go 语言 TCP 数据
/**
 * 实时敏感信息泄露提示（2026-10-09）：任务开启「实时匹配敏感信息」后，扫描节点每命中一条
 * 就推一条 proxySensitiveLeak 通知帧；这里在底部状态栏直接显示（优先于常规 TipMsg），
 * 若干秒后自动回落。**完整结果以「系统总览>扫描结果」为准**（那条链路走 SaveScanVuln 入库）。
 */
const sensitiveTip = ref<string>('');
let sensitiveTipTimer: ReturnType<typeof setTimeout> | null = null;
let unsubscribeSensitiveLeak: null | (() => void) = null;

function showSensitiveLeakNotice(desc: string, url: string): void {
  try {
    sensitiveTip.value = t('StatusBar.SensitiveLeak', { desc, url })
  } catch {
    sensitiveTip.value = desc
  }
  if (sensitiveTipTimer) clearTimeout(sensitiveTipTimer)
  sensitiveTipTimer = setTimeout(() => { sensitiveTip.value = '' }, 8000)
}

// 状态数据（2026-10-22：原指标行已删除，不再轮询 GetStatusBarData / 不再维护各项计数）

//判断是否是json数据并进行解析
function safeParseMessageJson(jsonStr: string): any | null {
  let msg;
  try {
    // 尝试解析 JSON
    msg = JSON.parse(jsonStr);
  } catch (err) {
    return null; // 解析失败直接返回 null
  }

  // 判断是否存在 CommandA
  if (!msg || typeof msg !== "object" || !("CommandA" in msg)) {

    return null;
  }

  // 返回解析后的对象
  return msg;
}

const handleReceivedData = (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any): void => {
  const uint8 = new Uint8Array(data);
  const decoder = new TextDecoder('utf-8');
  const strData = decoder.decode(uint8);
  const msg = safeParseMessageJson(strData);

  if (msg) {
    if (msg.CommandA === "Msg1") {
      TipMsg.value = msg.Data;
      eventBus.emit('addLogText', msg.Data);
    } else if (msg.CommandA === "Msg2") {
      TipMsg.value = msg.Data;
      eventBus.emit('addLogText2', msg.Data);
    }else if (msg.CommandA === "MsgDebug") {
      // 开发者模式（2026-10-09）：控制器/扫描节点/AiAgent 的 debug 级日志实时推送。
      // ★ 只写「日志 > 日志信息」，**不动 TipMsg** —— debug 日志每秒可能几十条，
      //   走底部状态栏会把真正重要的提示冲掉（用户只要求"日志信息里实时显示"）。
      eventBus.emit('addDebugLogText', msg.Data);
    }else if (msg.CommandA === "MsgAlert") {//消息弹窗
      // 不打印原始消息对象（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
      console.warn("消息提示:", msg.Data?.Title)

      if (msg.Data?.TypeMsg ===0){//消息类型 0=info 1=error 2=warning 3=success
        $alert.info(msg.Data?.Title,msg.Data?.Msg,msg.Data?.Duration)
      }else if(msg.Data?.TypeMsg ===1){
        $alert.error(msg.Data?.Title,msg.Data?.Msg,msg.Data?.Duration)
      }else if(msg.Data?.TypeMsg ===2){
        $alert.warning(msg.Data?.Title,msg.Data?.Msg,msg.Data?.Duration)
      }else if(msg.Data?.TypeMsg ===3){
        $alert.success(msg.Data?.Title,msg.Data?.Msg,msg.Data?.Duration)
      }

    }
  }

  receivedData.value = strData;
};


function statusBarTcpOnReceiveGoData(): void {
  // 订阅 tcpBus 广播数据
  unsubscribeTcp = tcpBus.on(
      'StatusBar',
      (commStr1, commStr2, commStr3, commStr4, source, data) => {
        //console.log('[状态条] 收到TCP数据:', commStr1);
        try {
          handleReceivedData(commStr1, commStr2, commStr3, commStr4, source, data);
        } catch (err: any) {
          // console.error('[状态条]❌ handleReceivedData 异常:', err.stack);
        }
      }
  );
}



// 组件挂载时监听事件
onMounted(() => {
  // 实时敏感信息泄露通知（2026-10-09）：与被动流量走**同一条通道**（ProcessedTraffic），
  // 只认二级指令 proxySensitiveLeak —— 必须按 CommandA 做准入判断、解析失败静默跳过：
  // tcpBus 是全局 fan-out，能收到全系统每一帧，"收到不是我的数据"是常态（见仓库既有约定）。
  unsubscribeSensitiveLeak = tcpBus.on(
      'ProcessedTraffic',
      (_c1: any, _c2: any, _c3: any, _c4: any, _source: any, data: any) => {
        try {
          const m: any = (tcpBus as any).parseData ? (tcpBus as any).parseData(data) : JSON.parse(String(data || ''))
          if (!m || m.CommandA !== 'proxySensitiveLeak' || !m.Data) return
          const notice: any = typeof m.Data === 'string' ? JSON.parse(m.Data) : m.Data
          showSensitiveLeakNotice(String(notice?.Describe || ''), String(notice?.URL || ''))
        } catch {
          // 非本模块的帧：静默跳过（不要打印别人的整包，否则控制台全是无关噪声）
        }
      }
  ) || null;
  // TCP 数据订阅
  statusBarTcpOnReceiveGoData();

  // ✅ 修复：MsgTips 移到 onMounted 里，通过 tcpBus 接收（不直接调用 window.api）
  unsubscribeMsgTips = tcpBus.onMsgTips((arg1: any, arg2: any, level: number) => {
    const part1 = arg1 ?? '';
    const part2 = arg2 ?? '';
    const newMsg = part1 + part2;
    if (newMsg) {
      TipMsg.value = newMsg;
      if (level === 1) {
        eventBus.emit('addLogText', newMsg);
      } else if (level === 2) {
        eventBus.emit('addLogText2', newMsg);
      }
    }
  });

  // eventBus 监听（保持不变）
  eventBus.on('MsgTips', (data: any) => {
    const TipsInfo1 = data?.TipsInfo1 ?? '';
    const TipsInfo2 = data?.TipsInfo2 ?? '';
    const level = data?.level ?? 0;

    const newMsg = TipsInfo1 + TipsInfo2;

    if (newMsg) {
      TipMsg.value = newMsg;

      if (level === 1) {
        eventBus.emit('addLogText', newMsg);
      } else if (level === 2) {
        eventBus.emit('addLogText2', newMsg);
      }
    }
  });

  eventBus.on('updateTipMsg', (data: any) => {
    const TipsInfo1 = data?.TipsInfo1 ?? '';
    const TipsInfo2 = data?.TipsInfo2 ?? '';
    const level = data?.level ?? 0;

    const newMsg = TipsInfo1 + TipsInfo2;

    if (newMsg) {
      TipMsg.value = newMsg;

      if (level === 1) {
        eventBus.emit('addLogText', newMsg);
      } else if (level === 2) {
        eventBus.emit('addLogText2', newMsg);
      }
    }
  });

});


onUnmounted(() => {
  if (unsubscribeTcp) {
    unsubscribeTcp();
    unsubscribeTcp = null;
  }
  // 实时敏感信息泄露通知：订阅与定时器都要清（GuardVisible 之外的常驻组件同样要防泄漏）
  if (unsubscribeSensitiveLeak) {
    unsubscribeSensitiveLeak();
    unsubscribeSensitiveLeak = null;
  }
  if (sensitiveTipTimer) {
    clearTimeout(sensitiveTipTimer);
    sensitiveTipTimer = null;
  }
  //  新增：清理 MsgTips 订阅
  if (unsubscribeMsgTips) {
    unsubscribeMsgTips();
    unsubscribeMsgTips = null;
  }
});

// 直接暴露模板需要使用的数据和图片
</script>


<style scoped>
/* StatusBar组件内部样式 */
.status-bar-container {
  height: 24px; /* 只保留状态提示行（原指标行 30px 已删除，2026-10-22） */
  flex-shrink: 0; /* 防止被压缩 */
  display: flex;
  flex-direction: column;
  background: #ffffff;
  border-top: 1px solid #dee2e6;
  z-index: 100; /* 提高层级 */
  overflow: hidden;
}


.status-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}

.status-label {
  font-size: 11px;
  font-weight: 600;
  color: inherit;
  white-space: nowrap;
  flex-shrink: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 状态消息行 */
.status-message-row {
  display: flex;
  height: 100%; /* 填满容器内容区（容器 24px 含 1px 上边框，写死 24px 会被裁掉 1px） */
  background: #f8f9fa;
  flex-shrink: 0;
}

.status-message-header {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  background: linear-gradient(135deg, #007bff 0%, #0056b3 100%);
  color: white;
  border-right: 1px solid #e9ecef;
  flex-shrink: 0;
  min-width: 80px;
}

.status-message-header .status-label {
  color: white;
  font-size: 11px;
}

.status-message-content {
  display: flex;
  align-items: center;
  padding: 4px 8px;
  flex: 1;
  overflow: hidden;
}

.status-message-text {
  font-size: 11px;
  color: #495057;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  animation: fadeIn 0.3s ease;
}

@keyframes fadeIn {
  from { opacity: 0; }
  to { opacity: 1; }
}

/* 响应式设计 - 移除滚动条，使用省略号 */
@media (max-width: 768px) {
  .status-label {
    font-size: 10px;
  }

  .status-icon {
    width: 14px;
    height: 14px;
  }

  .status-message-header {
    min-width: 60px;
  }

  .status-message-text {
    font-size: 10px;
  }
}

@media (max-width: 480px) {
  .status-label {
    font-size: 9px;
  }

  .status-icon {
    width: 12px;
    height: 12px;
  }

  .status-message-header {
    min-width: 50px;
    padding: 3px 6px;
  }

  .status-message-content {
    padding: 3px 6px;
  }
}
</style>