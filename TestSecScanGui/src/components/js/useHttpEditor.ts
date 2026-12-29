/*文件名:useHttpEditor.ts*/
import { formatPacketJsonText, packetJsonAction } from './utils/packetJsonFormat'
import type { PacketJsonAction, PacketJsonFormatResult } from './utils/packetJsonFormat'
import { nextTick, ref, toRaw } from 'vue'
import CodeMirror from 'codemirror'
import 'codemirror/lib/codemirror.css'
import 'codemirror/mode/http/http.js'
import 'codemirror/mode/javascript/javascript.js'
import 'codemirror/mode/xml/xml.js'
import 'codemirror/mode/htmlmixed/htmlmixed.js'
import 'codemirror/theme/monokai.css'
import 'codemirror/theme/material.css'
import 'codemirror/addon/edit/closebrackets.js'
import 'codemirror/addon/edit/matchbrackets.js'
import 'codemirror/addon/dialog/dialog.js'
import 'codemirror/addon/dialog/dialog.css'
import 'codemirror/addon/search/searchcursor.js'
import 'codemirror/addon/search/search.js'
import 'codemirror/addon/fold/foldcode.js'
import 'codemirror/addon/fold/foldgutter.js'
import 'codemirror/addon/fold/foldgutter.css'
import 'codemirror/addon/fold/brace-fold.js'
import 'codemirror/addon/scroll/simplescrollbars.js'/*滚动条样式*/
import 'codemirror/addon/scroll/simplescrollbars.css'

import { tt } from './utils/i18nText.ts'
import { $alert } from './utils/alert'
import {
    EDITOR_LARGE_MAX_HIGHLIGHT,
    EDITOR_NORMAL_MAX_HIGHLIGHT,
    EDITOR_VIEWPORT_MARGIN,
    EDITOR_LARGE_TEXT_CHARS,
    EDITOR_MAX_WRAP_LINE_CHARS,
    profileEditorText,
    type EditorTextProfile,
} from './utils/editorPerf.ts'
// ★ 这里的每个名字都必须真实存在于 httpEditMenu.ts 的导出里：
//   `vite build` 走 esbuild，**只剥类型不做类型检查** ⇒ 漏 import 一个值（或 import 一个
//   不存在的类型）都不会报错，而是在**运行期**变成一个裸标识符引用 ⇒ 模块求值失败 ⇒ 应用白屏。
//   护栏：`tests/importIntegrity.test.ts`（A：导入名必须在目标模块真实导出 / B：不得裸调用）。
import {
    buildEditMenuItems,
    preparePacketContextMenu,
    setEditAlert,
    type EditMenuItem,
    type EditMenuExtra,
} from './utils/httpEditMenu.ts'
// 报文框右键「编码/解码」二级菜单（自动识别/Base64/URL/Hex/位运算/HASH…）：
// 算法与「编码解码」模块同源（encodingOperations），替换选区走 CM 原生撤销栈。
import { attachPacketCodecRows, detachPacketCodecRows, clampFloatMenuInViewport } from './utils/packetCodecMenu.ts'
// JSON 正文高亮单遍扫描器（2026-11-05）：替代旧 5 趟正则——修复"值里带冒号+数字的字符串
// （日期/CVSS 向量）整串无高亮"与"数组 [] 裸元素无高亮"，纯函数见 jsonPacketHighlight.ts。
import { collectJsonTokenRanges, findHttpBodyStart } from './utils/jsonPacketHighlight.ts'

// 编辑菜单里"复制/粘贴失败"的提示走既有 $alert（本模块是 .ts，没有组件上下文）。
// 注册一次即可；`httpEditMenu` 保持零 UI 依赖，便于单测。
setEditAlert((title: string, message: string) => { $alert.error(title, message) })

/**
 * 「报文框右键编辑菜单」的样式：菜单挂在 `document.body` 上（脱离组件 DOM ⇒ scoped 样式够不着），
 * 故这里**注入一份全局样式**，全应用只注入一次。
 * ★ 与「爆破列表 ① 数据包」通用菜单（BruteCtxMenu）同一套变量与观感，只是不依赖任何 Vue 组件。
 */
const EDIT_MENU_STYLE_ID = 'tss-edit-ctx-style'
function ensureEditMenuStyles(): void {
    if (typeof document === 'undefined') return
    if (document.getElementById(EDIT_MENU_STYLE_ID)) return
    const style = document.createElement('style')
    style.id = EDIT_MENU_STYLE_ID
    style.textContent = [
        '.tss-edit-ctx{position:fixed;z-index:100000;min-width:178px;padding:4px;',
        'background:var(--tss-panel,#fff);border:1px solid var(--tss-border,#d8dee9);border-radius:6px;',
        'box-shadow:0 6px 20px rgba(0,0,0,.18);font-size:12.5px;color:var(--tss-fg,#1f2937);}',
        '.tss-edit-ctx-item{position:relative;display:flex;align-items:center;gap:8px;padding:6px 10px;',
        'border-radius:4px;cursor:pointer;white-space:nowrap;}',
        '.tss-edit-ctx-item:hover{background:var(--tss-hover,#eef2ff);color:var(--tss-primary,#2563eb);}',
        '.tss-edit-ctx-item.is-disabled{opacity:.45;cursor:not-allowed;}',
        '.tss-edit-ctx-item.is-disabled:hover{background:transparent;color:var(--tss-fg,#1f2937);}',
        '.tss-edit-ctx-icon{flex:0 0 auto;width:14px;height:14px;}',
        '.tss-edit-ctx-label{flex:1 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis;}',
        '.tss-edit-ctx-key{flex:0 0 auto;margin-left:6px;font-family:Consolas,Monaco,monospace;',
        'font-size:11px;color:var(--tss-fg-dim,#9ca3af);}',
        '.tss-edit-ctx-item:hover .tss-edit-ctx-key{color:var(--tss-primary,#2563eb);opacity:.8;}',
        '.tss-edit-ctx-div{height:1px;margin:4px 6px;background:var(--tss-border,#e5e7eb);}',
    ].join('')
    document.head.appendChild(style)
}
export interface HttpEditorInstance {
    createEditor: () => Promise<void>
    destroyEditor: () => void   // ✅ 必须是函数
    getEditor: () => any        // 返回内部 CodeMirror 实例（未创建时为 null）
    setValue: (val: string) => void
    /** 大文本分块插入：每块让出主线程，界面不卡死；返回 Promise（完成时 resolve） */
    setValueProgressive: (val: string, opts?: { onProgress?: (p: number) => void; chunkSize?: number }) => Promise<void>
    getValue: () => string
    clear: () => void
    format: () => void
    /** 右键「格式化 Json ↔ 还原 Json」：返回本次动作，null = 不是有效 JSON */
    toggleJsonFormat: () => PacketJsonAction
    /** 当前内容是否处于格式化态（菜单文案用） */
    isJsonFormatted: () => boolean
    copyContent: () => Promise<void>
    focus: () => void
    changeTheme: () => void
    toggleReadonly: () => void
    updateHeight: () => void
    toggleSearch: (show: boolean) => void
    onBytesChange: (cb: (bytes: Uint8Array, text: string) => void) => void
}

/**
 * Uint8Array → string（latin1，1字节=1字符，完全无损）
 * 用于把原始字节安全地放进文本编辑器展示
 */
export function bytesToLatin1(bytes: Uint8Array | null | undefined): string {
    if (!bytes || bytes.length === 0) return ''
    let str: string = ''
    for (let i = 0; i < bytes.length; i++) {
        str += String.fromCharCode(bytes[i])
    }
    return str
}

/**
 * string → Uint8Array（latin1，只取 charCode 低8位）
 * 用于把编辑器内容转回字节
 */
export function latin1ToBytes(str: string | null | undefined): Uint8Array {
    if (!str) return new Uint8Array(0)
    const arr: Uint8Array = new Uint8Array(str.length)
    for (let i = 0; i < str.length; i++) {
        arr[i] = str.charCodeAt(i) & 0xFF
    }
    return arr
}

/**
 * 在字节数组的指定偏移处插入另一段字节
 */
export function insertBytesAt(
    original: Uint8Array,
    offset: number,
    insertion: Uint8Array
): Uint8Array {
    const result: Uint8Array = new Uint8Array(original.length + insertion.length)
    result.set(original.slice(0, offset), 0)
    result.set(insertion, offset)
    result.set(original.slice(offset), offset + insertion.length)
    return result
}

/**
 * 替换字节数组中指定范围的内容
 */
export function replaceBytesRange(
    original: Uint8Array,
    fromIdx: number,
    toIdx: number,
    replacement: Uint8Array
): Uint8Array {
    const result: Uint8Array = new Uint8Array(
        original.length - (toIdx - fromIdx) + replacement.length
    )
    result.set(original.slice(0, fromIdx), 0)
    result.set(replacement, fromIdx)
    result.set(original.slice(toIdx), fromIdx + replacement.length)
    return result
}

export function useHttpEditor(textareaRef: any, options: any = {}) {
    const editorHeight = ref<number>(options.editorHeight || 400)
    const selectedTheme = ref<string>(options.theme || 'default')
    const isReadonly = ref<boolean>(options.readonly || false)
    const message = ref<string>('')
    const messageType = ref<string>('success')
    const showSearch = ref<boolean>(false);
    let searchCursor: any = null;

// --- 搜索核心逻辑 ---
    const searchState: {
        query: string,
        index: number,
        results: any[]
    } = {
        query: '',
        index: 0,
        results: []
    };

    let editor: any = null
    let markers: any[] = []
    //let highlightTimer: number = 0
    let highlightTimer: ReturnType<typeof setTimeout>

    // 大报文高亮护栏（2026-10-21）
    //
    // 事故：87KB JSON 响应（约 5,000 个 key/value 标记）点开「响应内容」后整个 GUI 卡死。
    // 复现数据（Electron + CodeMirror 5，viewportMargin=Infinity、lineWrapping=true）：
    //   - 每个标记单独 editor.markText：约 70 秒（每次 markText 都各自触发一次 CodeMirror 操作/重绘）
    //   - 全部标记放进一个 editor.operation：约 0.34 秒
    // 因此所有标记必须**批量提交**；同时给超长报文/超多标记设上限，宁可少着色也不冻结主线程。
    // 2026-10-21 复测：批量化后 4,000 个标记约 0.1 秒、8,000 个约 0.25 秒（桌面机），
    // 故把上限收紧到 256KB / 4,000；更大的报文只保留基础语法色。
    const MAX_CUSTOM_HIGHLIGHT_BYTES = 256 * 1024
    const MAX_CUSTOM_MARKERS = 4000

    // 大内容显示档案（2026-10-21）：视口虚拟化 + 超长行/二进制降级。
    // 根因见 utils/editorPerf.ts 头部：viewportMargin=Infinity 会让 600KB 报文
    // 每次 setValue/refresh 都全量建 DOM（实测 1.7s / 1.5s，切 Tab 必卡）。
    const baseLineWrapping = options.lineWrapping !== false
    let currentProfile: EditorTextProfile = profileEditorText('')
    let appliedProfileKey = ''
    // 文档字符数估算：用户输入时只做加法，避免每次按键都 getValue() 复制整篇报文
    let docChars = 0
    // 大文本分块插入：token 用于取消上一轮；target 让 getValue() 在加载中也返回完整报文
    let progressiveToken = 0
    let progressiveTarget: string | null = null
    let suppressProgressiveChange = false
    // 分块装载前的原始只读状态（跨取消保持，避免请求编辑器被永久置为只读）
    let progressiveBaseReadonly: boolean | null = null
    // 最近一次完整装载的目标文本：CodeMirror 会把 CRLF 归一成 LF，不能直接和 getValue() 比较
    let lastLoadedTarget: string | null = null
    // 「格式化 Json」的原文快照：{ 格式化前的原文, 格式化后的文本 }；还原后/换包后置空
    let jsonFormatSnap: { original: string, formatted: string } | null = null

    function cancelProgressive(): void {
        progressiveToken++
        progressiveTarget = null
        suppressProgressiveChange = false
        if (editor && progressiveBaseReadonly !== null) {
            editor.setOption('readOnly', progressiveBaseReadonly)
            progressiveBaseReadonly = null
        }
    }

// 新增②：用于回调通知外部字节变化的钩子
// 外部（ReplayHTTP.vue）通过 onBytesChange 注册回调
    let _onBytesChange: any = null
    function onBytesChange(cb: any) {
        _onBytesChange = cb
    }

    /**
     * 创建并注入搜索 UI (原生 DOM 方式，确保不依赖特定的 Vue 组件)
     */
    function injectSearchUI(): any {
        if (!editor) return;
        const wrapper = editor.getWrapperElement();

        const panel = document.createElement('div');
        panel.className = 'cm-custom-search-panel';
        panel.style.display = 'none';
        panel.innerHTML = `
        <div class="search-input-wrapper">
            <input type="text" class="search-input" placeholder=tt('common.Ph.find')>
            <span class="search-count">0/0</span>
        </div>
        <div class="search-ops">
            <button class="search-btn prev" title=tt('common.prevShiftEnter')>↑</button>
            <button class="search-btn next" title=tt('common.nextEnter')>↓</button>
            <button class="search-btn close">✕</button>
        </div>
    `;
        wrapper.appendChild(panel);

        const input: any = panel.querySelector('.search-input');
        const countSpan: any = panel.querySelector('.search-count');

        // --- 实时统计函数 ---
        const updateCount = () => {
            const query = input.value;
            if (!query || !editor) return;

            try {
                const doc = editor.getDoc();
                if (!doc) return;

                let count = 0;
                const cursor = doc.getSearchCursor(query, { line: 0, ch: 0 }, { caseFold: true });

                while (cursor.findNext()) {
                    count++;
                }

                let currentPos = 0;
                const selection = doc.listSelections()[0];

                if (selection && count > 0) {
                    const counterCursor = doc.getSearchCursor(query, { line: 0, ch: 0 }, { caseFold: true });

                    while (counterCursor.findNext()) {
                        currentPos++;
                        if (CodeMirror.cmpPos(counterCursor.to(), selection.to()) >= 0) break;
                    }
                }

                countSpan.textContent = count > 0 ? `${currentPos}/${count}` : '0/0';

            } catch (e) {
                console.error("updateCount error:", e);
            }
        };

        const doSearch = (reverse: boolean = false) => {
            const query = input.value;
            if (!query || !editor) return;

            try {
                const doc = editor.getDoc();
                if (!doc) return;

                const selection = doc.listSelections()[0];

                let startPos: any;

                if (selection) {
                    const pos = reverse
                        ? selection.from()
                        : selection.to();

                    startPos = {
                        line: pos.line,
                        ch: pos.ch
                    };
                } else {
                    const cur = editor.getCursor();
                    startPos = {
                        line: cur.line,
                        ch: cur.ch
                    };
                }

                const lastLine = doc.lastLine();
                if (startPos.line > lastLine) {
                    startPos.line = lastLine;
                    startPos.ch = (doc.getLine(lastLine) || '').length;
                }

                if (startPos.line < 0) {
                    startPos = { line: 0, ch: 0 };
                }

                let cursor = doc.getSearchCursor(query, startPos, { caseFold: true });

                if (reverse ? cursor.findPrevious() : cursor.findNext()) {
                    const from = cursor.from();
                    const to = cursor.to();

                    doc.setSelection(from, to);
                    editor.scrollIntoView({ from, to }, 80);
                } else {
                    const restartPos = reverse
                        ? {
                            line: doc.lastLine(),
                            ch: (doc.getLine(doc.lastLine()) || '').length
                        }
                        : { line: 0, ch: 0 };

                    let newCursor = doc.getSearchCursor(query, restartPos, { caseFold: true });

                    if (reverse ? newCursor.findPrevious() : newCursor.findNext()) {
                        doc.setSelection(newCursor.from(), newCursor.to());
                        editor.scrollIntoView(newCursor.from(), 80);
                    }
                }

            } catch (err) {
                console.error("Search Logic Error:", err);
            }

            setTimeout(updateCount, 30);
        };

        input.oninput = updateCount;

        input.onkeydown = (e: any) => {
            if (e.key === 'Enter') {
                e.preventDefault();
                doSearch(e.shiftKey);
            } else if (e.key === 'Escape') {
                toggleSearch(false);
            }
        };

        ;(panel.querySelector('.next') as HTMLElement).onclick = () => doSearch(false)
        ;(panel.querySelector('.prev') as HTMLElement).onclick = () => doSearch(true)
        ;(panel.querySelector('.close') as HTMLElement).onclick = () => toggleSearch(false)


        return { panel, input, countSpan };
    }
    let searchUI: any = null;

    // ───────────── 报文框右键编辑菜单（3.567）：撤销 / 剪切 / 复制 / 粘贴 / 全选 ─────────────
    //
    // 为什么放在这个封装里（而不是各模块各写一份）：全应用有 8+ 个"请求内容 / 响应内容"
    // 报文框都经由本函数创建，菜单在这里实现一次 ⇒ 所有报文框一律拥有同一套编辑动作，
    // 且命令实现只有一份（见 utils/httpEditMenu.ts 的文件头说明）。
    // 已经有**自己的领域菜单**的模块（重放 / 扫描结果 / 爆破 / 拦截 / 扫描URL / Hook / 测试验证）
    // 通过 `editMenu: false` 关掉本菜单，改在各自菜单里挂同一批 `buildEditMenuItems` 项。
    let ctxEl: HTMLDivElement | null = null
    let ctxOpen = false

    function onDocMouseDown(e: MouseEvent): void {
        if (ctxEl && e.target instanceof Node && ctxEl.contains(e.target)) return
        closeEditMenu()
    }
    function onDocScroll(e: Event): void {
        // 菜单内部滚动（编解码二级浮层 27 项自带 62vh 滚动条）不算"菜单失去锚点"：
        // 捕获阶段能收到它的 scroll，必须排除，否则滚一下二级菜单整个菜单就被关掉
        if (ctxEl && e.target instanceof Node && ctxEl.contains(e.target)) return
        closeEditMenu()
    }
    function onDocKeyDown(e: KeyboardEvent): void {
        // 菜单打开时 Esc 只关菜单：stopPropagation 免得再触发 CodeMirror 自己的 Esc 语义
        if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeEditMenu() }
    }
    /** 关闭菜单（幂等） */
    function closeEditMenu(): void {
        if (!ctxOpen && !ctxEl) return
        ctxOpen = false
        // 编码/解码行的二级浮层/单例引用一并清理（行本身随 box 一起销毁）
        detachPacketCodecRows()
        if (ctxEl && ctxEl.parentNode) ctxEl.parentNode.removeChild(ctxEl)
        ctxEl = null
        document.removeEventListener('mousedown', onDocMouseDown, true)
        document.removeEventListener('keydown', onDocKeyDown, true)
        document.removeEventListener('scroll', onDocScroll, true)
        window.removeEventListener('resize', closeEditMenu)
    }

    /** 撤销栈是否有内容（读不到就当没有 ⇒ 宁可置灰也不给"点了没反应"） */
    function canUndoNow(cm: any): boolean {
        try { return !!(cm && cm.historySize && cm.historySize().undo > 0) } catch { return false }
    }

    /** 渲染一条菜单项（图标走统一 <svg> 外壳 + innerHTML 注入内联形状，与 BruteCtxMenu 同款） */
    function menuItemEl(opts: { label: string; keys?: string; iconSvg?: string; disabled?: boolean }, onPick: () => void): HTMLElement {
        const el = document.createElement('div')
        el.className = 'tss-edit-ctx-item' + (opts.disabled ? ' is-disabled' : '')
        el.setAttribute('role', 'menuitem')
        if (opts.iconSvg) {
            const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
            svg.setAttribute('class', 'tss-edit-ctx-icon')
            svg.setAttribute('viewBox', '0 0 24 24')
            svg.setAttribute('fill', 'none')
            svg.setAttribute('stroke', 'currentColor')
            svg.setAttribute('stroke-width', '2')
            svg.setAttribute('stroke-linecap', 'round')
            svg.setAttribute('stroke-linejoin', 'round')
            svg.innerHTML = opts.iconSvg
            el.appendChild(svg)
        }
        const label = document.createElement('span')
        label.className = 'tss-edit-ctx-label'
        label.textContent = opts.label
        el.appendChild(label)
        if (opts.keys) {
            const key = document.createElement('span')
            key.className = 'tss-edit-ctx-key'
            key.textContent = opts.keys
            el.appendChild(key)
        }
        el.addEventListener('click', () => { if (opts.disabled) return; closeEditMenu(); onPick() })
        return el
    }

    function menuDivider(): HTMLElement {
        const d = document.createElement('div')
        d.className = 'tss-edit-ctx-div'
        d.setAttribute('role', 'separator')
        return d
    }

    /** 在 (x,y) 打开标准编辑菜单；extras = 组件附加的领域动作（可选） */
    function openEditMenu(cm: any, x: number, y: number, extras: EditMenuExtra[]): void {
        closeEditMenu()
        ensureEditMenuStyles()
        const items: EditMenuItem[] = buildEditMenuItems(cm, tt, {
            readonly: isReadonly.value,
            canUndo: canUndoNow(cm),
        })
        const box = document.createElement('div')
        box.className = 'tss-edit-ctx'
        box.setAttribute('role', 'menu')
        // ★ 容器一律 `mousedown` preventDefault：否则点菜单会先把焦点从 CodeMirror 拿走、
        //   选区随之消失，「剪切 / 复制」就作用不到用户刚选的内容（不报错、只"点了没反应"）。
        box.addEventListener('mousedown', (ev: Event) => ev.preventDefault())
        for (const it of items) {
            if (it.dividerBefore) box.appendChild(menuDivider())
            box.appendChild(menuItemEl(
                { label: it.label, keys: it.keys, iconSvg: it.iconSvg, disabled: it.disabled },
                it.run,
            ))
        }
        if (extras.length) {
            box.appendChild(menuDivider())
            for (const ex of extras) {
                box.appendChild(menuItemEl(
                    { label: ex.label, keys: ex.keys, iconSvg: ex.iconSvg, disabled: ex.disabled },
                    ex.action,
                ))
            }
        }
        // 格式化 JSON / 还原 JSON（2026-11-07，用户需求：所有高亮数据包框的右键统一提供）：
        // 只处理 Body 部分（Header 原样保留），紧凑↔格式化自动切换；只读编辑器禁用。
        // 2026-12-27：动作与文案统一走 toggleJsonFormat / jsonFormatLabelKey —— 旧实现 editor.setValue
        // 后不重新调度高亮（格式化后 JSON 着色消失），且文案恒为"格式化"看不出能还原。
        if (!isReadonly.value) {
            box.appendChild(menuDivider())
            box.appendChild(menuItemEl(
                { label: tt(jsonFormatLabelKey()) },
                () => { toggleJsonFormat() },
            ))
        }
        // 编码/解码 二级菜单（自动识别/Base64/URL/Hex/位运算/HASH…）：挂在标准编辑项与
        // 领域动作之后；只处理选区、原位替换、Ctrl+Z 可撤销（utils/packetCodecMenu.ts）。
        // detach 在 closeEditMenu 里同步调用（浮层/引用清理）。
        attachPacketCodecRows(box, {
            getCm: () => editor,
            isEnabled: () => !!editor && !isReadonly.value &&
                !!(editor.somethingSelected && editor.somethingSelected()),
            onPick: () => closeEditMenu(),
        })
        document.body.appendChild(box)
        // 先按右键坐标定位，再按渲染实际尺寸收进视口（菜单贴近窗口底部右键时下半截
        // 会冲出窗口；与编解码二级浮层共用同一收口实现）
        box.style.left = x + 'px'
        box.style.top = y + 'px'
        clampFloatMenuInViewport(box)
        ctxEl = box
        ctxOpen = true
        document.addEventListener('mousedown', onDocMouseDown, true)
        document.addEventListener('keydown', onDocKeyDown, true)
        document.addEventListener('scroll', onDocScroll, true)
        window.addEventListener('resize', closeEditMenu)
    }

    function toggleSearch(show: boolean) {
        console.log('Toggle Search:', show); // 添加这行调试
        if (!searchUI) {
            searchUI = injectSearchUI();
            console.log('Search UI Injected:', searchUI); // 添加这行调试
        }
        if (!searchUI) return;

        searchUI.panel.style.display = show ? 'flex' : 'none';
        if (show) {
            //打开搜索时，如果没选中文本，从头开始搜
            editor.setCursor(0, 0);
            searchUI.input.focus();
            searchUI.input.select();
        } else {
            editor.focus();
        }
    }

    function clearAllMarks(): void {
        if (!markers || markers.length === 0) return
        // 一次性摘掉所有标记：逐个 clear 也会各自触发操作/重绘（与 markText 同理）
        const list = markers
        markers = []
        const run = (): void => {
            for (const m of list) {
                try { m.clear() } catch (e) {}
            }
        }
        if (editor && typeof editor.operation === 'function') editor.operation(run)
        else run()
    }

    function posFromIndex(idx: number) {
        return editor.posFromIndex(idx)
    }

    function addMarker(fromIdx: number, toIdx: number, className: string) {
        // 超过标记预算：停止着色（保留 CodeMirror 自带的基础语法色），避免大 JSON 卡死
        if (markers.length >= MAX_CUSTOM_MARKERS) return
        if (!(fromIdx >= 0 && toIdx > fromIdx)) return
        try {
            const from = posFromIndex(fromIdx)
            const to = posFromIndex(toIdx)
            const marker = editor.markText(from, to, {
                className,
                // 🔧 添加这些配置防止标记影响布局
                inclusiveLeft: false,
                inclusiveRight: false,
                clearWhenEmpty: true,
                css: ''  // 确保不继承其他CSS
            })
            markers.push(marker)
        } catch (e) {}
    }

    /**
     * 应用大内容展示档案。只在档位变化时 setOption：每次 wrapping/mode 变更都会
     * 触发 CodeMirror 重新布局，常规报文不能反复付这笔钱。
     */
    function applyProfile(text: string): EditorTextProfile {
        const profile = profileEditorText(text)
        currentProfile = profile
        docChars = text.length
        const key = `${profile.large ? 1 : 0}${profile.binary ? 1 : 0}${profile.longLine ? 1 : 0}`
        if (!editor || key === appliedProfileKey) return profile
        appliedProfileKey = key
        const run = (): void => {
            editor.setOption('lineWrapping', baseLineWrapping && !profile.longLine)
            editor.setOption('mode', profile.binary ? null : 'http')
            editor.setOption('maxHighlightLength', profile.large ? EDITOR_LARGE_MAX_HIGHLIGHT : EDITOR_NORMAL_MAX_HIGHLIGHT)
        }
        if (typeof editor.operation === 'function') editor.operation(run)
        else run()
        return profile
    }

    /**
     * 用户输入/粘贴/删除后重新评估档案：只在跨过「大内容」阈值（或插入/删除超长行）
     * 时读一次全文。放在 change 事件里同步做，CodeMirror 尚未开始重排 ⇒ 超大粘贴
     * 第一次渲染就能走降级档位，不会先按旧档位卡一次。
     */
    function updateProfileOnChange(delta: number, force: boolean = false): void {
        docChars = Math.max(0, docChars + delta)
        if (!editor) return
        const crossed = (docChars > EDITOR_LARGE_TEXT_CHARS) !== currentProfile.large
        if (!crossed && !force) return
        applyProfile(editor.getValue())
    }

    function scheduleHighlight(): void {
        if (highlightTimer) clearTimeout(highlightTimer)
        highlightTimer = setTimeout(() => {
            if (!editor) return
            // 二进制正文的"高亮"没有意义：8000 个标记也只会把图片字节涂花
            if (currentProfile.binary) { clearAllMarks(); return }
            // ★ 关键：所有 markText 必须在**同一个 operation** 内提交。
            // 否则每个 markText 各触发一次操作/重绘：5,000 个标记实测 70s（GUI 假死），
            // 批量提交后约 0.34s。
            if (typeof editor.operation === 'function') {
                editor.operation(() => applyCustomHighlight())
            } else {
                applyCustomHighlight()
            }
        }, 150)
    }

    function detectContentType(text: string): string {
        const ctMatch = text.match(/^Content-Type:\s*([^\r\n]+)/im)
        const ct = ctMatch ? ctMatch[1].toLowerCase() : ''
        if (ct.includes('json')) return 'json'

        // 2026-10-21：服务端把 JSON 标成 text/html / text/plain / application/octet-stream
        // 很常见，旧实现只认 Content-Type ⇒ JSON 正文完全不着色（用户看到"黑色 JSON"）。
        // 这里再看正文首字符：{ 或 [ 视为 JSON（不影响图片/HTML/表单的既有判断）。
        const textLike = !ct || ct.startsWith('text/') || ct.includes('xml') ||
            ct.includes('javascript') || ct.includes('x-www-form-urlencoded') ||
            ct.includes('octet-stream')
        const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : '')
        const body = sep ? text.substring(text.indexOf(sep) + sep.length) : text
        const bodyHead = body.replace(/^\uFEFF/, '').trimStart()
        if (textLike && (bodyHead.startsWith('{') || bodyHead.startsWith('['))) return 'json'

        if (ct.includes('x-www-form-urlencoded')) return 'form'
        if (ct.includes('html') || ct.includes('xml')) return 'html'
        return 'url'
    }

    function applyCustomHighlight(): void {
        if (!editor) return
        clearAllMarks()
        const text = editor.getValue()
        if (!text) return
        // 超长报文直接放弃自定义着色：基础语法色保留，主线程优先（见 MAX_CUSTOM_HIGHLIGHT_BYTES）
        if (text.length > MAX_CUSTOM_HIGHLIGHT_BYTES) return

        let m: any

        // HTTP 方法
        const methodRegex = /^(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|TRACE|CONNECT)\b/igm
        while ((m = methodRegex.exec(text)) !== null) {
            addMarker(m.index, m.index + m[0].length, 'http-method-highlight')
        }

        // JSON 高亮（2026-11-05 改单遍扫描器，修复两类缺陷，见 jsonPacketHighlight.ts 头注）：
        // ① 旧 5 趟正则把字符串值内部的数字误标（"12:00:51" 的 00/51、"CVSS:3.1" 的 3.1），
        //    整段字符串值标记因重叠被拒 ⇒ 日期/CVSS 向量整串无高亮；
        // ② 旧正则全要求 `:` 前缀 ⇒ 数组 [] 裸元素（"a"/1/true/null）无高亮。
        // 扫描器只处理正文（跳过头部，头部另有 Cookie/表单等专项着色）。
        if (detectContentType(text) === 'json') {
            // 记录已标记的范围，避免重复标记
            const highlightedRanges: Array<{ from: number; to: number }> = []

            const isOverlapping = (from: number, to: number): boolean => {
                return highlightedRanges.some(r =>
                    (from >= r.from && from < r.to) ||
                    (to > r.from && to <= r.to) ||
                    (from <= r.from && to >= r.to)
                )
            }

            const safeAddMarker = (fromIdx: number, toIdx: number, className: string) => {
                // 先看标记预算：达到上限后不再做 O(n²) 的重叠判断，避免大 JSON 光"收集区间"就卡住
                if (markers.length >= MAX_CUSTOM_MARKERS) return
                if (isOverlapping(fromIdx, toIdx)) return
                highlightedRanges.push({ from: fromIdx, to: toIdx })
                addMarker(fromIdx, toIdx, className)
            }

            // 单遍扫描：键/字符串值/数字/true/false/null（含数组裸元素，串内容不误标）
            const bodyStart = findHttpBodyStart(text)
            for (const tok of collectJsonTokenRanges(text, bodyStart)) {
                safeAddMarker(tok.from, tok.to, tok.cls)
            }
        }

        // Cookie 高亮
        const cookieRegex = /^(?:Cookie|Set-Cookie)\s*:\s*(.*)$/gim
        while ((m = cookieRegex.exec(text)) !== null) {
            const content = m[1]
            let offset = text.indexOf(content, m.index)
            const parts = content.split(';')
            let cursor = offset

            for (let part of parts) {
                const trimmed = part.trim()
                if (!trimmed) { cursor += part.length + 1; continue }

                const eq = trimmed.indexOf('=')
                if (eq > -1) {
                    const key = trimmed.substring(0, eq).trim()
                    const val = trimmed.substring(eq + 1).trim()

                    const keyIdx = text.indexOf(key, cursor)
                    if (keyIdx !== -1) addMarker(keyIdx, keyIdx + key.length, 'cookie-param-highlight')

                    const eqIdx = keyIdx + key.length
                    const valIdx = text.indexOf(val, eqIdx)
                    if (valIdx !== -1) addMarker(valIdx, valIdx + val.length, 'cookie-value-highlight')
                }

                cursor += part.length + 1
            }
        }

        // 表单 / URL 参数
        if (detectContentType(text) === 'form' || detectContentType(text) === 'url') {
            const kvRegex = /([A-Za-z0-9_\-\.%]+)=([^&\s\r\n;<>]+)/g
            while ((m = kvRegex.exec(text)) !== null) {
                const full = m[0], key = m[1], val = m[2]
                const keyIdx = m.index
                const valIdx = keyIdx + full.indexOf('=') + 1
                addMarker(keyIdx, keyIdx + key.length, 'post-param-highlight')
                addMarker(valIdx, valIdx + val.length, 'post-value-highlight')
            }
        }

        // HTML 高亮
        if (detectContentType(text) === 'html') {
            const tagRegex = /<\/?[a-zA-Z0-9\-]+/g
            while ((m = tagRegex.exec(text)) !== null)
                addMarker(m.index, m.index + m[0].length, 'html-tag-highlight')

            const attrRegex = /\s([a-zA-Z\-]+)=/g
            while ((m = attrRegex.exec(text)) !== null)
                addMarker(m.index + 1, m.index + 1 + m[1].length, 'html-attr-highlight')

            const attrValRegex = /=\s*"[^"]*"/g
            while ((m = attrValRegex.exec(text)) !== null) {
                const start = m.index + m[0].indexOf('"')
                const end = start + m[0].length - m[0].indexOf('"')
                addMarker(start, end, 'html-attr-value-highlight')
            }
        }
    }

    async function createEditor(): Promise<void> {
        await nextTick()
        //if (editor) return; // 防止重复创建
        if (!textareaRef || !textareaRef.value) {
            console.warn('[HttpEditor] 初始化失败：未找到 textarea DOM 引用');
            return;
        }
        // 防止重复创建
        if (editor) return;

        editor = CodeMirror.fromTextArea(textareaRef.value, {
            mode: 'http',
            theme: selectedTheme.value,
            lineNumbers: true,
            // 2026-10-21：绝不使用 viewportMargin: Infinity。关闭视口虚拟化后，
            // 600KB 报文每次 setValue/refresh 都要全量建 DOM（实测 1.7s / 1.5s，
            // 切一次 Tab 卡一次）；默认 10 行窗口下同样的报文只要 44ms / 14ms。
            lineWrapping: baseLineWrapping,
            // 2026-12-17：右键**不得塌陷选区**。CM 默认 true 会在右键落点位于选区外时把选区
            // 收成光标 ⇒ 右键菜单的「编码/解码 / 剪切」失效（全 GUI 报文框统一在源头关掉）；
            // 无选区时把光标移到右键处的行为由 preparePacketContextMenu 统一负责。
            resetSelectionOnContextMenu: false,
            autoCloseBrackets: true,
            matchBrackets: true,
            foldGutter: true,
            gutters: ['CodeMirror-linenumbers', 'CodeMirror-foldgutter'],
            readOnly: isReadonly.value,
            scrollbarStyle: 'overlay', // 或者 'simple'
            viewportMargin: EDITOR_VIEWPORT_MARGIN,
            maxHighlightLength: EDITOR_NORMAL_MAX_HIGHLIGHT,
            extraKeys: {
                'Ctrl-Space': 'autocomplete',
                'F11': (cm: any) => cm.setOption('fullScreen', !cm.getOption('fullScreen')),
                'Esc': (cm: any) => { toggleSearch(false); if (cm.getOption('fullScreen')) cm.setOption('fullScreen', false) },
                // --- 拦截并禁用默认搜索 ---
                'Ctrl-F': () => { toggleSearch(true) },
                'Cmd-F': () => { toggleSearch(true) },
                'Ctrl-G': () => {},
                'Cmd-G': () => {},
                // --- 编辑类快捷键（3.567）：与右键菜单**同一条 CodeMirror 命令** ---
                // 撤销 Ctrl+Z / 重做 Ctrl+Shift+Z·Ctrl+Y / 全选 Ctrl+A 显式绑定，避免"菜单能点、
                // 快捷键不生效"的静默分叉。剪切/复制/粘贴**刻意不绑定** —— 交给 Chromium 原生剪贴板
                // 处理（自己实现只会更脆弱），菜单里的同名项走同一套剪贴板 API（utils/httpEditMenu.ts）。
                'Ctrl-Z': (cm: any) => cm.execCommand('undo'),
                'Ctrl-Y': (cm: any) => cm.execCommand('redo'),
                'Shift-Ctrl-Z': (cm: any) => cm.execCommand('redo'),
                'Ctrl-A': (cm: any) => cm.execCommand('selectAll')
            }
        })

        // ✅ 传 '100%' 而不是固定像素，让 CSS 控制高度
        editor.setSize('100%', '100%')

        // 右键编辑菜单（3.567）：默认开启；已有自己领域菜单的模块传 `editMenu: false`，
        // 或传 `{ extras: () => [...] }` 在标准编辑项之后追加自己的动作。
        const menuOpt: any = (options as any).editMenu
        if (menuOpt !== false) {
            editor.getWrapperElement().addEventListener('contextmenu', (e: MouseEvent) => {
                e.preventDefault()
                e.stopPropagation()
                // 2026-12-17：已有选区原样保留（编码/解码/剪切/复制都作用在它上面）；
                // 无选区才把光标移到右键处（粘贴 / 在光标处插入文件落在用户右键的位置）。
                preparePacketContextMenu(editor, e)
                const extras: EditMenuExtra[] = (menuOpt && typeof menuOpt === 'object' && typeof menuOpt.extras === 'function')
                    ? (menuOpt.extras() || [])
                    : []
                openEditMenu(editor, e.clientX, e.clientY, extras)
            })
        }
        // 如果初始化时就有值，直接设进去
        // 使用安全的方式设置初始值
        const initialValue: string = textareaRef.value.value || '';

        // 先套用大内容档位再加内容：600KB 的首帧就走虚拟化/不换行，不会先卡一次
        applyProfile(initialValue)
        editor.setValue(initialValue);
        // 渲染完成后注入 UI 结构
        nextTick(() => {
            searchUI = injectSearchUI();
        });

        editor.getWrapperElement().addEventListener('keydown', (e: any) => {
            if ((e.ctrlKey || e.metaKey) && e.key === 'f') {
                e.preventDefault();
                e.stopPropagation();
                toggleSearch(true);
            }
        }, true); // 使用捕获模式确保优先拦截

        // 新增③：监听所有内容变化（键盘输入、粘贴、删除、撤销等）
        // 统一在 change 事件里把编辑器最新内容同步回 rawBytes
        // origin 说明：
        //   '+input'  → 键盘输入
        //   'paste'   → 粘贴（CodeMirror 内部处理后触发）
        //   '+delete' → 删除键
        //   'undo'    → 撤销
        //   'setValue'→ 我们调用 setValue，跳过，避免循环
        editor.on('change', (cm: any, changeObj: any) => {
            if (changeObj.origin === 'setValue') return
            // 分块装载属于程序写入：不触发外部字节回写/重算档位
            if (suppressProgressiveChange) return
            // 用户真正编辑后，之前缓存的"完整目标文本"失效
            lastLoadedTarget = null
            // 粘贴/删除可能把普通报文变成超大报文（或反之）：先按字符增量判断是否
            // 跨过阈值，跨过才读全文重算档位。仍在 change 事件内完成 ⇒ 本次重排
            // 就能用上降级档位。
            let delta = 0
            for (const line of (changeObj.text || [])) delta += line.length
            if (changeObj.text && changeObj.text.length > 1) delta += changeObj.text.length - 1
            for (const line of (changeObj.removed || [])) delta -= line.length
            if (changeObj.removed && changeObj.removed.length > 1) delta -= changeObj.removed.length - 1
            // 大→大的改动不跨阈值，但可能新粘入/删掉一条超长单行：仍要重算换行档位
            const touchedLongLine = (changeObj.text || []).some((l: string) => l.length > EDITOR_MAX_WRAP_LINE_CHARS) ||
                (changeObj.removed || []).some((l: string) => l.length > EDITOR_MAX_WRAP_LINE_CHARS)
            updateProfileOnChange(delta, touchedLongLine)
            if (_onBytesChange) {
                const newText: string = cm.getValue()
                const newBytes: Uint8Array = new TextEncoder().encode(newText)  // ← 改这行
                _onBytesChange(newBytes, newText)
            }
            searchCursor = null;
        })

        /*    editor.on('change', scheduleHighlight);*/
        loadSample()
        showMessage('编辑器加载成功！', 'success')
    }

    function loadSample(): void {
        if (!editor) return
        const sample: string = options.sample || ''
        // 没有 sample 时不要用 '' 重算档位：createEditor 刚按 initialValue 套好档位，
        // 这里覆盖会把大报文重新打回小内容档位。
        if (sample) {
            applyProfile(sample)
            editor.setValue(sample)
            lastLoadedTarget = sample
            showMessage('示例数据已加载', 'success')
        }
        scheduleHighlight()
    }

    function setValue(val: string): void {
        if (!editor) return
        // 普通 setValue 取消正在进行的分块装载（并恢复只读状态）
        cancelProgressive()
        const next = val || ''
        if (lastLoadedTarget === next) return
        // 同一个包在 activePacketId watch / onMounted / tab 切换里会被 setValue 多次；
        // 87KB JSON 即使批量高亮也要几百毫秒，内容没变就不要重复 setValue + 高亮。
        if (editor.getValue() === next) { lastLoadedTarget = next; return }
        // 档位必须在 setValue 之前套好：600KB 的首帧就要虚拟化，不能先全量渲染一次
        const profile = applyProfile(next)
        const skipHighlight = profile.binary || next.length > MAX_CUSTOM_HIGHLIGHT_BYTES
        if (skipHighlight) clearAllMarks()
        editor.setValue(next)
        lastLoadedTarget = next
        resetJsonFormatSnap()
        editor.clearHistory()
        if (!skipHighlight) scheduleHighlight()
        if (editor.getWrapperElement().ownerDocument) {
            setTimeout(() => editor.refresh(), 50)
        }
    }

    /**
     * 大文本分块插入（2026-10-21）。
     * 为什么需要：即使解码放到 Worker，20MB 字符串一次性 editor.setValue 仍会在主线程建行结构，
     * 弱机直接假死。这里按 chunkSize 分块 replaceRange，每块之间让出事件循环，界面可继续绘制/滚动。
     * - 加载期间 getValue() 返回完整目标文本（外部复制/发送不会拿到半截）；
     * - 加载期间强制只读，完成后恢复原只读状态；
     * - 新一轮装载/普通 setValue/destroy 会取消上一轮。
     */
    async function setValueProgressive(
        val: string,
        opts: { onProgress?: (p: number) => void; chunkSize?: number } = {},
    ): Promise<void> {
        if (!editor) return
        const next = val || ''
        if (progressiveTarget === next) return
        if (lastLoadedTarget === next) return
        // 内容已完整存在：不必重灌（缓存命中/重复切包）
        if (progressiveTarget === null && editor.getValue() === next) {
            lastLoadedTarget = next
            return
        }
        const token = ++progressiveToken
        progressiveTarget = next
        const profile = applyProfile(next)
        if (progressiveBaseReadonly === null) progressiveBaseReadonly = !!editor.getOption('readOnly')
        editor.setOption('readOnly', true)
        suppressProgressiveChange = true
        try {
            editor.setValue('')
            resetJsonFormatSnap()
            editor.clearHistory()
            if (!next) {
                opts.onProgress?.(1)
                return
            }
            const chunkSize = Math.max(64 * 1024, opts.chunkSize || 256 * 1024)
            await new Promise<void>((resolve) => {
                let offset = 0
                const step = (): void => {
                    if (!editor || token !== progressiveToken) {
                        // 被新一轮装载取消：恢复只读状态由新一轮接管
                        resolve()
                        return
                    }
                    let end = Math.min(offset + chunkSize, next.length)
                    // 不要把 CRLF 从中间劈开
                    if (end < next.length && next.charCodeAt(end - 1) === 13 && next.charCodeAt(end) === 10) end++
                    // 追加到文档末尾（不能按目标文本下标定位：CodeMirror 会把 CRLF 归一成 LF）
                    const lastLine = editor.lastLine()
                    const at = { line: lastLine, ch: editor.getLine(lastLine).length }
                    editor.replaceRange(next.slice(offset, end), at)
                    offset = end
                    opts.onProgress?.(next.length > 0 ? offset / next.length : 1)
                    if (offset < next.length) {
                        setTimeout(step, 0)
                    } else {
                        resolve()
                    }
                }
                step()
            })
            if (token !== progressiveToken) return
            lastLoadedTarget = next
            editor.clearHistory()
            const skipHighlight = profile.binary || next.length > MAX_CUSTOM_HIGHLIGHT_BYTES
            if (skipHighlight) clearAllMarks()
            else scheduleHighlight()
            if (editor.getWrapperElement().ownerDocument) {
                setTimeout(() => editor.refresh(), 50)
            }
        } finally {
            if (token === progressiveToken && editor) {
                suppressProgressiveChange = false
                progressiveTarget = null
                editor.setOption('readOnly', progressiveBaseReadonly ?? false)
                progressiveBaseReadonly = null
            }
        }
    }

    function clearEditor(): void {
        if (!editor) return;
        cancelProgressive()
        // 2026-12-15：切包清空时必须同时取消已排队的自定义高亮定时器。
        // 此前 setValue 排下的 150ms 高亮任务在 clear 后仍会执行，
        // 弱机上新包装载慢时，上一个包的高亮标记会短暂（甚至持续）残留在
        // 新编辑器上，看起来就是"高亮渲染层没刷新/没清空"。
        if (highlightTimer) clearTimeout(highlightTimer)
        applyProfile('')
        editor.setValue('');
        lastLoadedTarget = ''
        resetJsonFormatSnap()
        clearAllMarks();
        showMessage('编辑器已清空','success')
    }

    /**
     * 「格式化 Json ↔ 还原 Json」：右键菜单的**唯一**实现（2026-11-07 引入，2026-12-27 修复）。
     *
     * 事故（新建Web任务>扫描URL 报障）：
     *   ① 菜单自己 `doc.setValue(格式化文本)` ⇒ 自定义高亮标记随整篇替换被清空，又没人重新调度
     *      scheduleHighlight ⇒ 点完「格式化 Json」JSON 不再着色；
     *   ② 只格式化、不还原。
     *
     * 口径：只处理 Body（Header 原样保留）；紧凑 ↔ 格式化自动切换；替换后按大内容护栏重新高亮。
     * 「还原」优先按**快照精确还原**格式化前的原文（服务端给的缩进/紧凑形态逐字节回来）；
     * 用户格式化后又改过正文 ⇒ 快照作废，退回按内容判定；换包/清空后快照一并作废，
     * 所以「还原」永远不会把上一个包的原文写进新包。
     * 返回本次动作（null = 不是有效 JSON，调用方提示）；只读与否由菜单层把关。
     */
    function toggleJsonFormat(): PacketJsonAction {
        if (!editor) return null
        const current: string = editor.getValue() || ''
        const snap = jsonFormatSnap
        const r: PacketJsonFormatResult | null = (snap && snap.formatted === current)
            ? { text: snap.original, formatted: false }
            : formatPacketJsonText(current)
        if (!r) return null
        jsonFormatSnap = r.formatted ? { original: current, formatted: r.text } : null
        applyProfile(r.text)
        const skipHighlight = currentProfile.binary || r.text.length > MAX_CUSTOM_HIGHLIGHT_BYTES
        editor.setValue(r.text)
        if (skipHighlight) clearAllMarks()
        else scheduleHighlight()
        return r.formatted ? 'format' : 'restore'
    }

    /** 当前编辑器再点一次「格式化 JSON」是不是"还原"（菜单文案用；菜单每次打开时取） */
    function jsonFormatLabelKey(): string {
        return isJsonFormatted() ? 'common.restoreJson' : 'common.formatJson'
    }

    function isJsonFormatted(): boolean {
        if (!editor) return false
        const current: string = editor.getValue() || ''
        if (jsonFormatSnap && jsonFormatSnap.formatted === current) return true
        return packetJsonAction(current) === 'restore'
    }

    function resetJsonFormatSnap(): void {
        jsonFormatSnap = null
    }

    function formatJson(): void {
        if (!editor) return
        try {
            const content: string = editor.getValue()
            const lines: string[] = content.split('\n')
            let result: string[] = [], inJson = false, jsonLines: string[] = [], braceCount = 0

            for (let line of lines) {
                const trimmed = line.trim()
                if (trimmed.startsWith('{') && !inJson) {
                    inJson = true; jsonLines = [line]
                    braceCount = (line.match(/\{/g) || []).length - (line.match(/\}/g) || []).length
                } else if (inJson) {
                    jsonLines.push(line)
                    braceCount += (line.match(/\{/g) || []).length
                    braceCount -= (line.match(/\}/g) || []).length
                    if (braceCount === 0) {
                        try {
                            const parsed = JSON.parse(jsonLines.join('\n'))
                            result.push(JSON.stringify(parsed, null, 2))
                            inJson = false; jsonLines = []
                        } catch(e) { result.push(...jsonLines); inJson=false; jsonLines=[] }
                    }
                } else result.push(line)
            }

            if (jsonLines.length > 0) result.push(...jsonLines)

            const formatted: string = result.join('\n')
            applyProfile(formatted)
            editor.setValue(formatted)
            lastLoadedTarget = formatted
            if (formatted.length > MAX_CUSTOM_HIGHLIGHT_BYTES) clearAllMarks()
            else scheduleHighlight()
            showMessage('JSON格式化完成', 'success')
        } catch(error: any) {
            showMessage('格式化失败: ' + error.message, 'error')
        }
    }

    async function copyContent(): Promise<void> {
        if(!editor) return;
        try {
            await navigator.clipboard.writeText(editor.getValue());
            showMessage('内容已复制到剪贴板','success')
        } catch(e){ showMessage('复制失败','error') }
    }

    function changeTheme(): void {
        if(!editor) return;
        editor.setOption('theme', selectedTheme.value);
        scheduleHighlight()
    }

    function toggleReadonly(): void {
        if(!editor) return;
        editor.setOption('readOnly', isReadonly.value);
        showMessage(isReadonly.value ? '已开启只读模式' : '已关闭只读模式','success')
    }

    function updateHeight(): void {
        if (!editor) return
        editor.refresh()
        editor.setSize('100%', '100%')
    }

    function showMessage(text: string, type: string = 'success'): void {
        message.value = text;
        messageType.value = type;
        setTimeout(() => { message.value = '' }, 3000)
    }

    function destroyEditor(): void {
        if (!editor) return
        cancelProgressive()
        lastLoadedTarget = null
        if (highlightTimer) clearTimeout(highlightTimer)
        clearAllMarks()
        closeEditMenu()
        editor.toTextArea()
        editor = null as any
    }

    return {
        editorHeight,
        selectedTheme,
        isReadonly,

        createEditor,
        destroyEditor,
        getEditor: () => editor,

        setValue,
        setValueProgressive,
        // 分块装载期间返回完整目标文本：外部复制/发送不会拿到半截内容
        getValue: () => progressiveTarget !== null ? progressiveTarget : (editor ? editor.getValue() : ''),

        clear: clearEditor,
        format: formatJson,
        toggleJsonFormat,
        isJsonFormatted,
        copyContent,

        focus: () => editor?.focus(),

        changeTheme,
        toggleReadonly,
        updateHeight,

        toggleSearch,
        onBytesChange
    } as HttpEditorInstance

   /* return {
        editorHeight,
        selectedTheme,
        isReadonly,
        message,
        messageType,
        createEditor,
        getValue: () => editor ? editor.getValue() : '',
        setValue: (value: string) => {
            if (editor) {
                editor.setValue(value)
                scheduleHighlight()
            }
        },
        onBytesChange, //暴露 onBytesChange 注册方法给外部使用
        clear: clearEditor,
        toggleSearch, // 也可以暴露给外部按钮调用
        format: formatJson,
        copyContent,
        getEditor: () => editor,   // ← 新增这一行
        focus: () => { if(editor) editor.focus() },
        changeTheme,
        toggleReadonly,
        updateHeight,
        destroyEditor
    }*/
}
