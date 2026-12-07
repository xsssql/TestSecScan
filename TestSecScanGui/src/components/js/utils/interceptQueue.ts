/*文件名:interceptQueue.ts
 * MITM 拦截队列纯逻辑（新建Web任务>拦截数据包 tab，2026-09-29；同日交互迭代改单槽 FIFO 模型）
 *
 * 模型：每个方向（请求/响应）一个 FIFO 队列，**队头就是当前显示在编辑器里的包**——
 * UI 上同时只有一个被拦截的包可见（Burp Intercept 心智），并发多包时新包排队，
 * 放行队头后下一个自动弹入编辑器。抽成纯函数便于 node --experimental-strip-types 单测。
 */
import type { MitmInterceptPacket } from '@/components/type/WebTaskType'

/** GUI 拦截队列行：在节点推送包的基础上增加编辑态 */
export interface InterceptRow {
    key:           string  // FlowId|Direction（放行动作的定位键）
    FlowId:        string
    Direction:     string  // request / response
    Method:        string
    URL:           string
    Host:          string
    StatusCode:    number
    TLS:           string
    RawRequestB64: string  // 节点推送时的原始请求报文（base64，恒定不变，作为发送的默认基准）
    RawResponseB64: string // 节点推送时的原始响应报文（base64，仅响应方向）
    QueuedAt:      number
    // 编辑态：编辑器里的当前文本（解码后），发送时按 pageEncoding 转回字节——
    // 请求内容和响应内容都允许编辑任意字节
    editedRequest:  string
    editedResponse: string
    requestDirty:  boolean
    responseDirty: boolean
    // Hex 视图编辑过的方向：文本按 latin1 存储（1 字符 = 1 字节），发送时无损转回
    requestViaHex:  boolean
    responseViaHex: boolean
    // 双击域名端口/切换协议的覆盖值（空 = 用节点推送的原始值，发送时随 mitmInterceptAction 下发）
    hostOverride:   string  // 实际请求的域名:端口
    schemeOverride: string  // 实际请求的协议：HTTP / HTTPS（空 = 原始）
    // 二进制包（图片/压缩流等，按 Content-Type 与字节启发式判定）：装载时自动切 latin1
    // 字节透明模式——显示即原始字节，编辑（含图片尾部追加文本）后逐字节还原不损坏
    binaryMode: boolean
    // 装载时探测/使用的页面编码（如 UTF-8/GBK；二进制模式或探测失败为空）——
    // 显示在底部状态横条，用户可直接确认编码链路是否生效
    detectedCharset: string
}

/** 拦截挂起 key（与节点端 interceptPendingKey 镜像：FlowId|Direction） */
export function interceptRowKey(flowId: string, direction: string): string {
    return `${flowId}|${direction}`
}

/** 节点推送包 → 队列行 */
export function packetToRow(packet: MitmInterceptPacket): InterceptRow {
    return {
        key:            interceptRowKey(packet.FlowId, packet.Direction),
        FlowId:         packet.FlowId,
        Direction:      packet.Direction,
        Method:         packet.Method || '',
        URL:            packet.URL || '',
        Host:           packet.Host || '',
        StatusCode:     packet.StatusCode ?? 0,
        TLS:            packet.TLS || 'HTTP',
        RawRequestB64:  packet.RawRequest || '',
        RawResponseB64: packet.RawResponse || '',
        QueuedAt:       packet.QueuedAt || 0,
        editedRequest:  '',
        editedResponse: '',
        requestDirty:  false,
        responseDirty: false,
        requestViaHex:  false,
        responseViaHex: false,
        hostOverride:   '',
        schemeOverride: '',
        binaryMode:     false,
        detectedCharset: '',
    }
}

/** 入队（FIFO 尾部追加）：同 key 已存在时忽略（节点重推防御），返回新数组 */
export function enqueueInterceptRow(list: InterceptRow[], row: InterceptRow): InterceptRow[] {
    if (list.some((r) => r.key === row.key)) return list
    return [...list, row]
}

/** 出队：移除队头（放行/丢弃当前包后，下一个自动弹入编辑器） */
export function dequeueInterceptRow(list: InterceptRow[]): InterceptRow[] {
    return list.slice(1)
}

/** 按 key 移除（节点回执 not found：该包已在节点侧被超时放行/随停止拦截放行，直接出队） */
export function removeInterceptRow(list: InterceptRow[], key: string): InterceptRow[] {
    return list.filter((r) => r.key !== key)
}

/** 清空指定方向的队列（启动拦截/停止拦截时） */
export function clearInterceptList(): InterceptRow[] {
    return []
}
