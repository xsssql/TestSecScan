/**
 * packetJsonFormat —— 数据包报文的 JSON 格式化/还原（2026-11-07，用户需求：
 * 所有高亮数据包框的请求/响应右键统一提供「格式化 JSON(还原 JSON)」）。
 *
 * 与重放模块 ReplayHTTP.formatBodyJSON 同口径：
 *   - 识别请求头与 Body 的分隔（\r\n\r\n / \n\n），只对 Body 部分 JSON 处理（Header 原样保留）；
 *   - 无分隔符时对整体尝试；
 *   - **自动切换**：Body 是紧凑 JSON → 格式化（2 空格缩进）；已是格式化 JSON → 还原（压缩）；
 *   - 非 JSON → 返回 null（调用方提示"不是有效 JSON"或静默忽略）。
 *
 * 返回 { text, formatted }：text 为新报文全文；formatted=true 表示本次执行了格式化
 *（false = 还原），调用方可用它维护菜单项的"还原"态文案。
 */
export interface PacketJsonFormatResult {
    text: string
    formatted: boolean
}

export function formatPacketJsonText(text: string): PacketJsonFormatResult | null {
    const raw = String(text || '')
    if (!raw.trim()) return null
    const sepStr: string | null = raw.includes('\r\n\r\n') ? '\r\n\r\n' : (raw.includes('\n\n') ? '\n\n' : null)

    if (!sepStr) {
        // 无分隔符：对整体格式化/还原
        try {
            const parsed = JSON.parse(raw)
            const formatted = !isPrettyJson(raw, parsed)
            return { text: JSON.stringify(parsed, null, formatted ? 2 : undefined) || '', formatted }
        } catch {
            return null
        }
    }

    const firstSep = raw.indexOf(sepStr)
    const header = raw.slice(0, firstSep)
    const body = raw.slice(firstSep + sepStr.length).trim()
    if (!body) return null
    try {
        const parsed = JSON.parse(body)
        const formatted = !isPrettyJson(body, parsed)
        const newBody = formatted ? JSON.stringify(parsed, null, 2) : JSON.stringify(parsed)
        return { text: header + sepStr + newBody, formatted }
    } catch {
        return null
    }
}

/** isPrettyJson 判断文本是否已是格式化态（与 2 空格缩进的序列化结果一致） */
function isPrettyJson(text: string, parsed: unknown): boolean {
    try {
        return JSON.stringify(parsed, null, 2) === text
    } catch {
        return false
    }
}

/** 右键菜单再点一次「格式化 JSON」会做什么：'format' = 格式化；'restore' = 还原（压缩）；null = 非 JSON */
export type PacketJsonAction = 'format' | 'restore' | null

/**
 * 只判定动作、不改内容 —— 菜单文案用（"格式化 Json" / "还原 Json"）。
 * 与 formatPacketJsonText 的切换判定同源，保证菜单写什么、点了就做什么。
 */
export function packetJsonAction(text: string): PacketJsonAction {
    const r = formatPacketJsonText(text)
    return r ? (r.formatted ? 'format' : 'restore') : null
}
