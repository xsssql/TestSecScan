/**
 * 文件名: js/utils/bruteSend.ts
 * 功能: 「发送到 爆破列表」共享发送工具（3.538）。
 *
 * 数据流与「发送到重放模块」同款（见 InterceptTab 3.523 / 审计面板 3.524 先例）：
 *   · 载荷：渲染进程内存事件总线 eventBus『newTask:sendToBrute』（报文不走 electron IPC）；
 *   · 切页签：window CustomEvent『ai-goto-brute』。
 * 与 3.523 的差别：落点不再固定是静态爆破（tab 8100）——App.vue 统一仲裁
 * （步骤①为空的实例吸收；全都非空则在左侧树新建一个带「爆破」徽章的动态爆破页签，5000+ 段）。
 *
 * 载荷两种形态（接收端 BruteForceModule.acceptBrutePacket 双支持）：
 *   - 原始报文：rawBase64（字节口径，唯一真实数据）+ requestText（兜底文本）+ isHttps；
 *   - 重放流量行字段：RequestHeadersRaw/RequestBody/URL/Method/TLS…（表格行右键直接透传，
 *     接收端用与重放 HttpReceivePacket 同源的 buildRawHttpRequest 拼 raw）。
 */
import { eventBus } from './eventBus.ts'

/** 文本 → base64（UTF-8 字节口径；跨组件传递不损坏，与 InterceptTab/审计面板同款实现） */
export function textToBase64(text: string): string {
  try {
    const bytes = new TextEncoder().encode(text)
    let bin = ''
    for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
    return btoa(bin)
  } catch {
    return ''
  }
}

/**
 * 发送一个 HTTP 请求包到「爆破列表」。只发**请求**（爆破是对请求做变量替换，响应没有意义）。
 * 调用方负责在发出后给用户 toast 提示（文案各面板不同，不在本工具里固化）。
 */
export function sendPacketToBrute(payload: Record<string, any>): void {
  if (!payload || typeof payload !== 'object') return
  eventBus.emit('newTask:sendToBrute', payload)
  window.dispatchEvent(new CustomEvent('ai-goto-brute'))
}

/** URL 是否 https（无 URL 时按 false） */
export function isHttpsFromUrl(url: string): boolean {
  return /^https:/i.test(String(url || ''))
}

/** 从请求报文首行解析 method（如 "GET /a?b=1 HTTP/1.1" → GET）；解析不出返回 '' */
export function parseMethodFromRequest(text: string): string {
  const m = String(text || '').match(/^\s*([A-Z]{3,10})\s/)
  return m ? m[1] : ''
}
