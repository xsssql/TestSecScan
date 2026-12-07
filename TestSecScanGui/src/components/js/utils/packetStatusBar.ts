/*文件名:packetStatusBar.ts —— 报文编辑器底部状态条的轻量 DOM 工具(非 Vue 组件)。
 *
 * 背景:报文高亮编辑框散布在十余个组件(HTTP_ScanUrl / ReplayHTTP / HookTrafficList /
 * VulnDetailPanel / VulnTestConfig / 拦截数据包…),各页面布局与框架状态各不相同,
 * 直接做一个 Vue 组件需要每个页面大改。这里提供**注入式**底条:任何页面在编辑器
 * 容器(editor-wrapper 的父级)上调用 attachPacketStatusBar(container) 即可在底部
 * 挂一条状态栏,并随时 updatePacketStatusBar(container, fields) 更新内容。
 * 编码徽章(UTF-8/GBK/AUTO)随之统一出现在所有高亮数据包框上。
 */

export interface PacketStatusFields {
    dir?: string          // 方向文字(请求/响应/发送/接收…可空)
    dirCls?: string       // 方向徽章附加类(默认蓝色)
    method?: string       // 请求方法
    url?: string          // 请求 URL
    elapsed?: string      // 暂停/耗时文字(如 ⏱ 3s;可空)
    size?: string         // 包大小(如 1.2 KB;可空)
    charset?: string      // 编码徽章文字(UTF-8/GBK/AUTO;空=不显示)
    statusText?: string   // 状态码短语(如 200 OK;可空)
    statusCls?: string    // 状态码着色类(status-2xx 等;可空)
    modified?: string     // 已修改徽章文字(空=不显示)
    idle?: string         // 空态提示(包为空时整条显示该文字)
}

const BAR_CLASS = 'pkt-statusbar'
const STYLE_ID = 'pkt-statusbar-style'

function ensureStyle(): void {
    if (typeof document === 'undefined') return
    if (document.getElementById(STYLE_ID)) return
    const style = document.createElement('style')
    style.id = STYLE_ID
    style.textContent = `
.${BAR_CLASS} { display:flex; align-items:center; gap:8px; min-height:26px; padding:2px 8px;
    border-top:1px solid #e9ecef; background:#f8f9fa; font-size:11px; color:#495057;
    overflow:hidden; white-space:nowrap; flex-shrink:0; }
.${BAR_CLASS} .pkt-sb-dir { display:inline-block; font-size:10px; padding:1px 6px; border-radius:8px;
    color:#fff; line-height:14px; flex-shrink:0; background:#4a80f0; }
.${BAR_CLASS} .pkt-sb-method { font-weight:700; color:#b5670e; flex-shrink:0; }
.${BAR_CLASS} .pkt-sb-url { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; min-width:0; }
.${BAR_CLASS} .pkt-sb-item { flex-shrink:0; color:#6c757d; }
.${BAR_CLASS} .pkt-sb-charset { display:inline-block; font-size:10px; padding:1px 6px; border-radius:8px;
    line-height:14px; color:#6f42c1; border:1px solid #d3c4ef; background:#f5f1fc; flex-shrink:0;
    font-family:Consolas,Monaco,monospace; }
.${BAR_CLASS} .pkt-sb-status-2xx { color:#198754; font-weight:600; }
.${BAR_CLASS} .pkt-sb-status-3xx { color:#b5670e; font-weight:600; }
.${BAR_CLASS} .pkt-sb-status-4xx { color:#dc3545; font-weight:600; }
.${BAR_CLASS} .pkt-sb-status-5xx { color:#a4274a; font-weight:700; }
.${BAR_CLASS} .pkt-sb-modified { display:inline-block; font-size:10px; padding:1px 6px; border-radius:8px;
    line-height:14px; color:#b5670e; border:1px solid #f2d19b; background:#fff7e8; flex-shrink:0; }
.${BAR_CLASS} .pkt-sb-idle { color:#adb5bd; }
`
    document.head.appendChild(style)
}

function esc(s: string): string {
    return (s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

// 在容器底部挂状态条(容器需为 position:relative 或 flex column 布局)
export function attachPacketStatusBar(container: HTMLElement): HTMLElement {
    ensureStyle()
    let bar = container.querySelector<HTMLElement>(`:scope > .${BAR_CLASS}`)
    if (!bar) {
        bar = document.createElement('div')
        bar.className = BAR_CLASS
        container.appendChild(bar)
    }
    return bar
}

// 从容器卸下状态条
export function detachPacketStatusBar(container: HTMLElement): void {
    container.querySelector(`:scope > .${BAR_CLASS}`)?.remove()
}

// 更新状态条内容(增量字段;idle 有值时整条只显示空态)
export function updatePacketStatusBar(container: HTMLElement, fields: PacketStatusFields): void {
    const bar = attachPacketStatusBar(container)
    const parts: string[] = []
    if (fields.idle) {
        parts.push(`<span class="pkt-sb-idle">${esc(fields.idle)}</span>`)
    } else {
        if (fields.dir) parts.push(`<span class="pkt-sb-dir">${esc(fields.dir)}</span>`)
        if (fields.method) parts.push(`<span class="pkt-sb-method">${esc(fields.method)}</span>`)
        if (fields.url) parts.push(`<span class="pkt-sb-url" title="${esc(fields.url)}">${esc(fields.url)}</span>`)
        if (fields.elapsed) parts.push(`<span class="pkt-sb-item">${esc(fields.elapsed)}</span>`)
        if (fields.size) parts.push(`<span class="pkt-sb-item">${esc(fields.size)}</span>`)
        if (fields.charset) parts.push(`<span class="pkt-sb-charset">${esc(fields.charset)}</span>`)
        if (fields.statusText) {
            const cls = fields.statusCls ? ` class="${esc(fields.statusCls)}"` : ''
            parts.push(`<span${cls}>${esc(fields.statusText)}</span>`)
        }
        if (fields.modified) parts.push(`<span class="pkt-sb-modified">${esc(fields.modified)}</span>`)
    }
    bar.innerHTML = parts.join('') || '<span class="pkt-sb-idle">&nbsp;</span>'
}
