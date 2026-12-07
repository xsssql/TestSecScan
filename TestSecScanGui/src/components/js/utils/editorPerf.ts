/*文件名:editorPerf.ts
 * 报文编辑器大内容性能档案（2026-10-21）
 *
 * 背景：数据包重放里 600KB 响应点开「响应内容」后整个 GUI 卡死数秒~数十秒。
 * 用 CodeMirror 5.65 实测（Chrome headless，600KB、7,678 行）：
 *   viewportMargin: Infinity   setValue 1,679ms，refresh 1,472ms（每次切 Tab 都要付）
 *   viewportMargin: 10         setValue    44ms，refresh    14ms
 * 根因是 Infinity 关闭了视口虚拟化，每次刷新都把整篇报文建成 DOM。报文编辑器
 * 必须保持虚拟化；对超大内容再降一档：
 *   - 超长单行（压缩 JSON/HTML、二进制正文）关闭自动换行：否则 600KB 一行会被
 *     折成上万个视觉行，测量/布局仍会长时间占住主线程；
 *   - 二进制正文不跑语法解析（mode: null），省掉没有意义的 tokenize。
 *
 * 说明：这里算的是"展示档案"，不改报文内容；getValue() 始终返回完整文本。
 */

/** 超过该字符数进入大内容模式（64KB） */
export const EDITOR_LARGE_TEXT_CHARS = 64 * 1024
/** 单行超过该字符数视为超长行，关闭自动换行 */
export const EDITOR_MAX_WRAP_LINE_CHARS = 8 * 1024
/** CodeMirror 视口行数：保持虚拟化，绝不使用 Infinity */
export const EDITOR_VIEWPORT_MARGIN = 10
/** 二进制探测只看开头这么多字符 */
export const EDITOR_BINARY_PROBE_CHARS = 4 * 1024
/** 普通内容允许 CodeMirror 高亮的最长行 */
export const EDITOR_NORMAL_MAX_HIGHLIGHT = 10 * 1000
/** 大内容下调最长高亮行，避免长行 tokenize */
export const EDITOR_LARGE_MAX_HIGHLIGHT = 4 * 1000

export interface EditorTextProfile {
    /** 是否进入大内容模式 */
    large: boolean
    /** 是否二进制正文（latin1 直显的图片/压缩流等） */
    binary: boolean
    /** 是否存在超长单行（需要关闭自动换行） */
    longLine: boolean
    /** 最长一行字符数；小内容不扫描，返回 0 */
    maxLineChars: number
}

/** 与 packetCharset.looksBinary 同口径：看 NUL 与控制字符密度（只扫开头） */
export function isBinaryEditorText(text: string, probe: number = EDITOR_BINARY_PROBE_CHARS): boolean {
    const n = Math.min(text.length, probe)
    if (n === 0) return false
    let ctrl = 0
    for (let i = 0; i < n; i++) {
        const c = text.charCodeAt(i)
        if (c === 0) return true
        if (c < 9 || (c > 13 && c < 32)) ctrl++
    }
    return ctrl / n > 0.1
}

/**
 * 计算编辑器展示档案。小内容直接返回默认值（不扫描全文，避免给普通报文添开销）。
 */
export function profileEditorText(text: string): EditorTextProfile {
    const len = text.length
    if (len <= EDITOR_LARGE_TEXT_CHARS) {
        return { large: false, binary: false, longLine: false, maxLineChars: 0 }
    }

    let maxLineChars = 0
    let start = 0
    while (start <= len) {
        const nl = text.indexOf('\n', start)
        const end = nl === -1 ? len : nl
        const width = end - start
        if (width > maxLineChars) maxLineChars = width
        if (nl === -1) break
        start = nl + 1
    }

    return {
        large: true,
        binary: isBinaryEditorText(text),
        longLine: maxLineChars > EDITOR_MAX_WRAP_LINE_CHARS,
        maxLineChars,
    }
}
