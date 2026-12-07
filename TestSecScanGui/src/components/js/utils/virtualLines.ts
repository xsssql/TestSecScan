/*文件名:virtualLines.ts
 * 只读报文/代码逐行查看器的虚拟滚动纯逻辑（2026-10-21）
 *
 * 背景：代码审计结果里的请求/响应报文是"逐行 div + v-html"渲染，600KB 响应会一次性
 * 创建上万行 DOM，主线程卡死。改为只渲染视口附近的行（overscan 缓冲），这里放纯计算，
 * 便于 Node 单测；Vue 组件只负责滚动事件与渲染窗口。
 */

/** 每行起始字符下标（行数 = starts.length；末尾换行会多出一个空行，与 split('\n') 同口径） */
export function buildLineStarts(text: string): number[] {
    const s = String(text || '')
    if (!s) return []
    const starts: number[] = [0]
    for (let i = 0; i < s.length; i++) {
        if (s.charCodeAt(i) === 10) starts.push(i + 1)
    }
    return starts
}

/** 取第 index 行的文本（去掉行尾 \r，保持渲染与编辑器同口径） */
export function getVirtualLine(text: string, starts: number[], index: number): string {
    if (index < 0 || index >= starts.length) return ''
    const s = String(text || '')
    const start = starts[index]
    const end = index + 1 < starts.length ? starts[index + 1] - 1 : s.length
    let line = s.slice(start, end)
    if (line.endsWith('\r')) line = line.slice(0, -1)
    return line
}

export interface VisibleLineRange {
    /** 起始行（含） */
    start: number
    /** 结束行（不含） */
    end: number
}

/**
 * 计算视口内应渲染的行区间。
 * @param total          总行数
 * @param scrollTop      当前滚动偏移（px）
 * @param viewportHeight 视口高度（px）
 * @param lineHeight     行高（px）
 * @param overscan       上下各多渲染的行数（滚动时减少白屏）
 */
export function visibleLineRange(
    total: number,
    scrollTop: number,
    viewportHeight: number,
    lineHeight: number,
    overscan: number
): VisibleLineRange {
    const count = Math.max(0, Math.floor(total || 0))
    if (count === 0) return { start: 0, end: 0 }
    const lh = Math.max(1, lineHeight || 1)
    const over = Math.max(0, Math.floor(overscan || 0))
    const first = Math.floor(Math.max(0, scrollTop || 0) / lh)
    const visible = Math.max(1, Math.ceil(Math.max(0, viewportHeight || 0) / lh))
    const start = Math.max(0, Math.min(count, first - over))
    const end = Math.max(start, Math.min(count, start + visible + over * 2))
    return { start, end }
}
