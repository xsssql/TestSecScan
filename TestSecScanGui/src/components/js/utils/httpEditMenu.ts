// ============================================================================
// httpEditMenu.ts —— 「报文高亮框」右键编辑动作的**唯一事实源**（2026-10-10）
// ============================================================================
// 用户需求（原话）：「gui项目> 所有的高亮数据包显示框（新建Web任务、数据包重放、扫描结果、
//   查看代码审计结果、爆破列表、全局Hook配置）里面 鼠标右键都应该支持 撤销、剪切、复制、粘贴、
//   全选，并且都支持快捷键操作」。
//
// 为什么必须抽成**一个**模块（而不是各组件各写一份）：
//   本工作区已经在"同一个动作写两份实现"上踩过（3.565/3.566 的"两份映射"、3.561 的
//   "菜单项与快捷键必须同源"）。若 8 个报文框各写一遍撤销/剪切/复制/粘贴/全选，
//   迟早出现"点菜单能撤销、按 Ctrl+Z 不能"或"某处粘贴不归一化"这类静默分叉。
//   ⇒ 这里集中提供 **命令实现**（editUndo/editCut/...）与 **菜单项构造**（buildEditMenuItems），
//     组件只负责"把菜单画出来"和"把 CM 实例传进来"。
//
// 三条不可动摇的口径（都有真实事故垫底）：
//   ① **撤销/删除/全选走 CodeMirror 自带命令**（`execCommand('undo'/'delCharAfter'/'selectAll')`），
//      与 Ctrl+Z / Delete / Ctrl+A **同一条命令** —— 自己实现一份撤销栈/全选迟早分叉
//      （软换行、行尾合并、选区边界全都对不上）。
//   ② **粘贴只能"读剪贴板 → 插入"**：网页里 `document.execCommand('paste')` 恒被拒绝；
//      且插入前**必须 CRLF→LF 归一化** —— 剪贴板里的 HTTP 报文常是 CRLF，直接塞进 LF 口径的
//      编辑器会让 props 与编辑器反复不一致 ⇒ 触发 `setValue` ⇒ `clearHistory()`（表现为
//      "粘贴一次就不能撤销了"）。
//   ③ **快捷键字符串（Ctrl+Z/Ctrl+X/Ctrl+C/Ctrl+V/Ctrl+A）不进语言包**：它是**按键标识**
//      不是自然语言；各语言界面一律 Windows 口径（本产品不分发 macOS）。
//   ④ **右键不得塌陷选区**（2026-12-17）：已有选区时任何右键入口都不得 setCursor；
//      `preparePacketContextMenu` 统一处理（有选区保留、无选区定位光标），且 useHttpEditor
//      统一关闭 CodeMirror 的 `resetSelectionOnContextMenu`。
//
// 本模块**零静态依赖**（只 import 纯函数的图标表），可直接被 node 单测 import。
// ============================================================================

import { ctxIconSvg } from './bruteForce/bruteCtxIcons.ts'

/** 五个标准编辑动作 */
export type EditActionKey = 'undo' | 'cut' | 'copy' | 'paste' | 'selectAll'

/** 动作顺序 = 菜单顺序（撤销 ── 剪切·复制·粘贴 ── 全选） */
export const EDIT_ACTION_ORDER: EditActionKey[] = ['undo', 'cut', 'copy', 'paste', 'selectAll']

/** 快捷键提示（Windows 口径；**不进语言包**，见文件头 ③） */
export const EDIT_KEYS: Record<EditActionKey, string> = {
    undo: 'Ctrl+Z',
    cut: 'Ctrl+X',
    copy: 'Ctrl+C',
    paste: 'Ctrl+V',
    selectAll: 'Ctrl+A',
}

/** 文案键（四个都已在 cn/en 语言包里，故本特性**不需要新增语言键**） */
export const EDIT_LABEL_KEY: Record<EditActionKey, string> = {
    undo: 'common.undo',
    cut: 'common.cut',
    copy: 'common.copy',
    paste: 'common.paste',
    selectAll: 'common.selectAll',
}

/** 图标键（沿用爆破模块建立的通用图标表，见 js/utils/bruteForce/bruteCtxIcons.ts） */
export const EDIT_ICON_KEY: Record<EditActionKey, string> = {
    undo: 'undo',
    cut: 'cut',
    copy: 'copy',
    paste: 'paste',
    selectAll: 'selectall',
}

/**
 * CodeMirror 实例的**最小接口**（只用到这几个方法）。
 * 收窄成接口有两个好处：① 单测可以注入假对象，不必真起 CodeMirror；
 * ② 组件用什么方式拿到实例（useHttpEditor / 直接 CodeMirror）都无所谓。
 */
export interface EditCmLike {
    getValue(): string
    getSelection(): string
    somethingSelected(): boolean
    replaceSelection(text: string): void
    replaceRange(text: string, from?: any, to?: any, origin?: string): void
    execCommand(cmd: string): void
    focus(): void
    historySize?(): { undo: number; redo: number }
    /** 右键定位用（真实 CodeMirror 都有；单测假对象可不实现） */
    coordsChar?(coords: { left: number; top: number }): any
    setCursor?(pos: any): void
}

/** CRLF/CR → LF（粘贴前归一化；见文件头 ②） */
export function toLfEdit(text: string): string {
    return String(text == null ? '' : text).replace(/\r\n?/g, '\n')
}

/**
 * 报文框右键打开菜单前的**选区/光标**处理（全 GUI 唯一口径，2026-12-17）。
 *
 * 事故：拦截页签右键时无条件 `cm.setCursor(coordsChar(...))`，把用户刚选中的一段字符
 * 塌陷成光标 ⇒ `somethingSelected()` 变成 false ⇒ 右键菜单里的「编码/解码」置灰/不可用、
 * 「剪切」也失效（用户原话："选中一段字符 点击鼠标右键 选中的字符会变成未选中，导致
 * 鼠标右键的编码、解码无法使用"）。
 *
 * 口径：
 *   · **已有选区 ⇒ 什么都不做**（保留选区：编码/解码、剪切、复制都作用在它上面）；
 *   · 无选区 ⇒ 把光标移到右键位置（「粘贴 / 在光标处插入文件」仍落在用户右键处）。
 *
 * 配套：`useHttpEditor` 创建 CodeMirror 时统一设 `resetSelectionOnContextMenu: false`，
 * 否则 CM 默认逻辑会在右键落点位于选区外时把选区塌陷成光标（其他报文框同样中招）。
 */
export function preparePacketContextMenu(
    cm: EditCmLike | null | undefined,
    e: { clientX: number; clientY: number },
): void {
    if (!cm) return
    try {
        if (cm.somethingSelected && cm.somethingSelected()) return
        const anyCm: any = cm
        if (typeof anyCm.coordsChar !== 'function' || typeof anyCm.setCursor !== 'function') return
        anyCm.setCursor(anyCm.coordsChar({ left: e.clientX, top: e.clientY }))
    } catch { /* 定位失败沿用原光标 */ }
}

/** 撤销：CM 原生撤销栈（与 Ctrl+Z 同一条命令） */
export function editUndo(cm: EditCmLike | null | undefined): void {
    if (!cm) return
    cm.focus()
    cm.execCommand('undo')
}

/** 全选：CM 原生 selectAll（与 Ctrl+A 同一条命令） */
export function editSelectAll(cm: EditCmLike | null | undefined): void {
    if (!cm) return
    cm.focus()
    cm.execCommand('selectAll')
}

/** 删除光标后一个字符 / 选区（与 Delete 同一条命令；爆破列表菜单沿用） */
export function editDelete(cm: EditCmLike | null | undefined): void {
    if (!cm) return
    cm.focus()
    cm.execCommand('delCharAfter')
}

/** LF → CRLF（"整包复制到外部工具"时用；HTTP 报文上线路必须 CRLF） */
export function toCrlfEdit(text: string): string {
    return toLfEdit(text).replace(/\n/g, '\r\n')
}

/**
 * 复制：有选区复制选区，无选区复制**整份文本**（"一键拷走整个报文"是报文框的高频诉求）。
 * @param opts.wholeAsCrlf 无选区时把整份文本按 **CRLF** 口径输出 —— 报文编辑器内部是 LF，
 *   而粘到其它工具/重放端时必须是 CRLF（爆破①数据包的既有口径，3.561）。有选区时**不转换**：
 *   用户选中的可能就是 JSON 片段，改换行反而坏事。
 * 返回是否成功（失败由调用方提示，本模块不弹 UI ⇒ 保持纯函数、可单测）。
 */
export async function editCopy(
    cm: EditCmLike | null | undefined,
    opts: { wholeAsCrlf?: boolean } = {},
): Promise<boolean> {
    if (!cm) return false
    const sel = cm.getSelection() || ''
    const text = sel || (opts.wholeAsCrlf ? toCrlfEdit(cm.getValue() || '') : (cm.getValue() || ''))
    if (!text) return false
    return writeClipboard(text)
}

/** 剪切：仅在有选区时可用（"整份剪切"没有意义，那是「清空」）；写剪贴板成功后才删选区 */
export async function editCut(cm: EditCmLike | null | undefined): Promise<boolean> {
    if (!cm) return false
    const text = cm.getSelection() || ''
    if (!text) return false
    if (!(await writeClipboard(text))) return false
    // replaceSelection 触发 change ⇒ 同一次编辑进撤销栈，可被「撤销」找回
    cm.replaceSelection('')
    cm.focus()
    return true
}

/** 粘贴：读剪贴板 → LF 归一化 → 插入选区（replaceSelection 可撤销） */
export async function editPaste(cm: EditCmLike | null | undefined): Promise<boolean> {
    if (!cm) return false
    const raw = await readClipboard()
    if (!raw) return false
    cm.replaceSelection(toLfEdit(raw))
    cm.focus()
    return true
}

/** 写剪贴板：优先 async Clipboard API，失败回退隐藏 textarea + execCommand('copy') */
export async function writeClipboard(text: string): Promise<boolean> {
    try {
        if (typeof navigator !== 'undefined' && navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(text)
            return true
        }
    } catch { /* 落回退方案 */ }
    try {
        const ta = document.createElement('textarea')
        ta.value = text
        ta.setAttribute('readonly', '')
        ta.style.position = 'fixed'
        ta.style.left = '-9999px'
        ta.style.top = '0'
        document.body.appendChild(ta)
        ta.select()
        const ok = document.execCommand('copy')
        document.body.removeChild(ta)
        return ok
    } catch {
        return false
    }
}

/**
 * 读剪贴板。
 * ★ 这里**没有** `execCommand('paste')` 回退 —— 它在网页里恒被浏览器安全策略拒绝，
 *   写出来只会让人误以为"有兜底"（本工作区已两次为它写过反向断言）。
 */
export async function readClipboard(): Promise<string> {
    try {
        if (typeof navigator !== 'undefined' && navigator.clipboard && navigator.clipboard.readText) {
            return await navigator.clipboard.readText()
        }
    } catch { /* 读不到就是空 */ }
    return ''
}

/** 菜单项（各模块照自己的样式渲染；`iconSvg` 是内联形状，交给统一外壳的 <svg>） */
export interface EditMenuItem {
    key: EditActionKey
    /** 已翻译的主文本 */
    label: string
    /** 图标键（同时给数组类菜单用） */
    icon: string
    /** 图标内联形状（空串 = 该动作无图标，调用方不渲染外壳） */
    iconSvg: string
    /** 快捷键提示（Windows 口径，不进语言包） */
    keys: string
    disabled: boolean
    /** 分组分隔线指示（撤销 │ 剪切·复制·粘贴 │ 全选） */
    dividerBefore: boolean
    run: () => void
}

/**
 * **组件附加的领域动作**（挂在标准编辑项之后，与它们共用同一张菜单）。
 * 例：爆破列表报文查看器的「设为提取变量」。
 * 与 `EditMenuItem` 的区别：没有 icon/label 的语言键约定（调用方自带文案），
 * 也不需要参与"五动作顺序"的不变量。
 */
export interface EditMenuExtra {
    /** 领域动作标识（仅供调用方自用；`useHttpEditor` 不读它） */
    key?: string
    /** 已翻译的主文本 */
    label: string
    /** 快捷键提示（可选；不进语言包） */
    keys?: string
    /** 图标内联形状（空串 = 不渲染图标外壳） */
    iconSvg?: string
    disabled?: boolean
    action: () => void
}

/**
 * 构造标准编辑菜单项。
 *
 * @param cm       目标 CodeMirror 实例（可为 null ⇒ 各项一律禁用，菜单仍可展示）
 * @param t        取文案（组件传 `t`，`.ts` 场景传 `tt`）
 * @param opts.readonly 只读编辑器（响应框）：撤销/剪切/粘贴禁用，复制/全选照常
 *                      （与「编码解码 > MD 渲染」的预览视图同一口径）
 * @param opts.canUndo  撤销栈是否有内容（不传则只要可写就允许，宁可多给一次"点了没反应"）
 */
export function buildEditMenuItems(
    cm: EditCmLike | null | undefined,
    t: (key: string, named?: Record<string, unknown>) => string,
    opts: { readonly?: boolean; canUndo?: boolean } = {},
): EditMenuItem[] {
    const readonly = !!opts.readonly
    const hasSel = !!(cm && cm.somethingSelected && cm.somethingSelected())
    const canUndo = opts.canUndo !== undefined
        ? !!opts.canUndo && !readonly
        : !!cm && !readonly
    const runAsync = (p: Promise<boolean>, failKey: string) => {
        void p.then((ok) => {
            if (!ok) showEditAlert(t('common.error'), t(failKey))
        })
    }
    const mk = (key: EditActionKey): EditMenuItem => {
        const base: EditMenuItem = {
            key,
            label: t(EDIT_LABEL_KEY[key]),
            icon: EDIT_ICON_KEY[key],
            iconSvg: ctxIconSvg(EDIT_ICON_KEY[key]),
            keys: EDIT_KEYS[key],
            disabled: !cm || readonly,
            dividerBefore: EDIT_ACTION_ORDER.indexOf(key) === 1 || key === 'selectAll',
            run: () => { /* 见下逐项覆盖 */ },
        }
        switch (key) {
            case 'undo':
                base.disabled = !cm || readonly || !canUndo
                base.run = () => editUndo(cm)
                break
            case 'cut':
                base.disabled = !cm || readonly || !hasSel
                base.run = () => runAsync(editCut(cm), 'common.copyFailed')
                break
            case 'copy':
                // 复制在只读框里同样可用（有选区复制选区，无选区复制整份）
                base.disabled = !cm
                base.run = () => runAsync(editCopy(cm), 'common.copyFailed')
                break
            case 'paste':
                base.disabled = !cm || readonly
                base.run = () => runAsync(editPaste(cm), 'common.pasteFailed')
                break
            case 'selectAll':
                base.disabled = !cm
                base.run = () => editSelectAll(cm)
                break
        }
        return base
    }
    return EDIT_ACTION_ORDER.map(mk)
}

/**
 * 失败提示：本模块不直接 import 组件的 `$alert`（会引入 Vue 依赖、破坏"纯模块可单测"）。
 * 由 `setEditAlert()` 由组件层注入；未注入时静默（不抛错）。
 */
type AlertFn = (title: string, msg: string) => void
let editAlert: AlertFn | null = null

export function setEditAlert(fn: AlertFn | null): void {
    editAlert = fn
}

function showEditAlert(title: string, msg: string): void {
    if (editAlert) editAlert(title, msg)
}
