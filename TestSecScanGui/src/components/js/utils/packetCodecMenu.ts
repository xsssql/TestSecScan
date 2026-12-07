// ============================================================================
// packetCodecMenu.ts —— 「报文高亮框」右键 编码/解码 二级菜单的**唯一事实源**
// ============================================================================
// 用户需求（原话要点）：
//   ① 「新建Web任务 > 扫描URL」请求内容/响应内容的右键菜单加 编码、解码 两个菜单项；
//   ② 二级菜单顶部是 自动识别，下面是 Base64 / URL / URL(字母数字不转换) / HTML /
//      ANSI_usc2(%u0031) / U编码_16(\u6d63) / U编码_10(&#28003;) / 到大写 / 到小写 /
//      到时间戳10位 / 到时间戳13位 / 二进制 / 十进制 / 十六进制 / 十六进制(0xE4 0xBD) /
//      十六进制(E4 BD) / 位运算(XOR·OR·NOT) / md5(32·16位) / SHA-1/256/384/512 / CRC32；
//   ③ **解码二级菜单不含 HASH 算法**（单向不可逆，"解"没有意义）；
//   ④ 算法实现与「编码解码」模块共用（js/encodingOperations.ts / encodingTool.ts），
//      不许再写第二份 —— 两份迟早分叉（本工作区 3.565/3.566 的教训）；
//   ⑤ 只处理**选中的字符**，把结果**原位替换**选中区域，且必须支持 Ctrl+Z 撤销；
//   ⑥ 全 GUI 所有"请求内容/响应内容"高亮报文框的右键都要有这两个菜单。
//
// 为什么这样做：
//   · 算法全部走 encodingOperations 的 encodeSingle/decodeSingle —— 与编码解码模块**同一条
//     实现**；位运算共用 bitwiseOperation，哈希共用 computeHash。
//   · 撤销：CodeMirror 的 replaceSelection **天然记入撤销栈**（与手敲同一条通道），
//     Ctrl+Z 即可还原 —— 不自建撤销栈（httpEditMenu.ts ① 的同一条口径）。
//   · 替换后用 replaceSelection(result, 'around') 让**结果保持选中**：
//     连续编码（如双重 URL 编码）不用重新划选，Ctrl+C 直接复制到的也是结果。
//   · 菜单的"行 + 二级浮层"全部用**本模块注入的全局样式**（tss-codec-*），不依赖任何宿主
//     组件的 scoped CSS —— 8 个报文框的菜单样式各异（.context-menu / .vdp-ctx / .ctx-menu /
//     .hook-context-menu / .intercept-ctx-menu / .tss-edit-ctx），挂进哪套都长一样。
//   · 二级浮层是**行的子 DOM**（absolute，与 BruteCtxMenu 的 .bcm-sub 同款）：指针从"编码"
//     滑进子菜单的路径始终在宿主菜单容器内。⇒ 宿主**绝不能用 @mouseleave 关整单**
//     （2026-11-01 用户实测：报文框右键菜单"一靠近就消失"——宿主 .context-menu 的
//     overflow:hidden 把伸出菜单右缘的浮层裁掉 + @mouseleave 一碰边缘就关单，双重叠加）。
//     关单走外部点击 / Esc（InterceptTab 口径）；attachPacketCodecRows 会把宿主根节点
//     overflow 强制为 visible，浮层不再被任何宿主裁切。
//   · **视口收口（2026-10-31 修订，用户实测反馈）**：报文框贴近程序窗口底部右键时，一级菜单
//     （各宿主多用裸 clientY 定位）与长二级浮层（27 项）都会冲出窗口下边界 ⇒ clampFloatMenuInViewport
//     按渲染实际尺寸用 transform 平移修正，一级菜单/二级浮层/BruteCtxMenu 子菜单统一走它。
//
// 字符集口径：报文编辑器里的是**已解码文本**，这里统一按 UTF-8 出入（与编辑器内
// TextEncoder/TextDecoder 的口径一致）。GBK 等其它字符集请走「编码解码」模块选输入/输出编码。
// ============================================================================

import {
    decodeSingle,
    decodeToBytes,
    encodeSingle,
    bitwiseOperation,
} from '../encodingOperations.ts'
import {
    base64ToBytes,
    computeHash,
    isHashMethod,
} from '../encodingTool.ts'
import { tt } from './i18nText.ts'
import { $alert } from './alert.ts'

// ─────────────────────────────────────────────────────────────────
// 菜单项定义（顺序 = 菜单顺序；自动识别永远第一）
// ─────────────────────────────────────────────────────────────────

export type PacketCodecKind = 'encode' | 'decode'

/** 单个二级菜单项：labelKey（含中文，走语言包）与 literal（算法名，不本地化）二选一 */
export interface PacketCodecEntry {
    /** 菜单稳定键（v-for / 单测锚点用） */
    key: string
    /** 编码算法方法名（与 encodingOperations 的方法名一致；'auto' = 自动识别） */
    method: string
    /** 语言包键（标签含中文时必须走它） */
    labelKey?: string
    /** 算法名字面量（Base64 / SHA-1 等，各语言一致，不进语言包） */
    literal?: string
}

/**
 * 编码二级菜单（全量）。顺序即菜单顺序，第一项永远是 自动识别。
 * 与「编码解码」模块方法名一一对应；标签尽量复用既有 Enc.Method.* 语言键。
 */
export const PACKET_CODEC_ENTRIES: PacketCodecEntry[] = [
    { key: 'auto', method: 'auto', labelKey: 'PacketCodec.AutoDetect' },
    { key: 'base64', method: 'base64', literal: 'Base64' },
    { key: 'url', method: 'url', literal: 'URL' },
    { key: 'url_alphanum', method: 'url_alphanum', labelKey: 'Enc.Method.UrlKeepAlnum' },
    { key: 'html', method: 'html', literal: 'HTML' },
    { key: 'ansi_usc2', method: 'ansi_usc2', literal: 'ANSI_usc2(%u0031)' },
    { key: 'u16', method: 'u_encode_16', labelKey: 'Enc.Method.U16' },
    { key: 'u10', method: 'u_encode_10', labelKey: 'PacketCodec.MethodU10' },
    { key: 'to_uppercase', method: 'to_uppercase', labelKey: 'Enc.Method.ToUpper' },
    { key: 'to_lowercase', method: 'to_lowercase', labelKey: 'Enc.Method.ToLower' },
    { key: 'to_timestamp_10', method: 'to_timestamp_10', labelKey: 'Enc.Method.ToTimestamp10' },
    { key: 'to_timestamp_13', method: 'to_timestamp_13', labelKey: 'Enc.Method.ToTimestamp13' },
    { key: 'binary', method: 'binary', labelKey: 'Enc.Method.Binary' },
    { key: 'decimal', method: 'decimal', labelKey: 'Enc.Method.Decimal' },
    { key: 'hex', method: 'hex_continuous', labelKey: 'Enc.Method.Hex' },
    { key: 'hex_0x_space', method: 'hex_0x_space', labelKey: 'Enc.Method.Hex0xSpaced' },
    { key: 'hex_space', method: 'hex_space', labelKey: 'Enc.Method.HexSpaced' },
    { key: 'xor', method: 'xor', labelKey: 'Enc.Method.Xor' },
    { key: 'or', method: 'or', labelKey: 'Enc.Method.Or' },
    { key: 'not', method: 'not', labelKey: 'Enc.Method.Not' },
    { key: 'md5_32', method: 'md5_32', labelKey: 'Enc.Method.Md5_32' },
    { key: 'md5_16', method: 'md5_16', labelKey: 'Enc.Method.Md5_16' },
    { key: 'sha1', method: 'sha1', literal: 'SHA-1' },
    { key: 'sha256', method: 'sha256', literal: 'SHA-256' },
    { key: 'sha384', method: 'sha384', literal: 'SHA-384' },
    { key: 'sha512', method: 'sha512', literal: 'SHA-512' },
    { key: 'crc32', method: 'crc32', literal: 'CRC32' },
]

/** 解码二级菜单 = 编码菜单去掉 HASH 类（md5/SHA/CRC32 单向不可逆，见文件头 ③） */
export const PACKET_CODEC_DECODE_ENTRIES: PacketCodecEntry[] =
    PACKET_CODEC_ENTRIES.filter((e: PacketCodecEntry) => !isHashMethod(e.method))

/** 位运算方法名（需要「密钥/掩码」操作数；与 encodingDecoding.vue 的 BITWISE_METHODS 同名） */
export const PACKET_CODEC_BITWISE: string[] = ['xor', 'or', 'not']

/** 取某侧二级菜单项 */
export function getPacketCodecEntries(kind: PacketCodecKind): PacketCodecEntry[] {
    return kind === 'encode' ? PACKET_CODEC_ENTRIES : PACKET_CODEC_DECODE_ENTRIES
}

/** 取菜单展示文本：labelKey 走语言包，literal 原样 */
export function codecEntryLabel(e: PacketCodecEntry): string {
    return e.labelKey ? tt(e.labelKey) : (e.literal || e.method)
}

// ─────────────────────────────────────────────────────────────────
// 核心：对选中文本做一次转换（纯逻辑，可单测；不走 DOM）
// ─────────────────────────────────────────────────────────────────

/**
 * 对一段文本执行编码/解码转换。算法实现**全部复用** encodingOperations/encodingTool。
 *
 * 例外口径（与 encodingOperations 默认行为不同处，都有意为之）：
 *   · 解码侧 到大写/到小写：大小写转换互为自身（"解"就是再转一次），直接同编码行为；
 *   · 位运算：结果按编码解码模块的口径以**连续大写十六进制**输出（Enc.Hint.HexOutput），
 *     XOR/OR 的密钥/掩码由调用方经 promptCodecOperand 弹窗取得；
 *   · 自动识别：只做解码方向的智能识别（见 smartDecodeText）。
 *
 * @returns 转换结果文本；操作数弹窗被取消时返回 null（调用方静默收场）
 * @throws  算法失败 / 自动识别失败（调用方提示）
 */
export async function transformCodecText(
    text: string,
    kind: PacketCodecKind,
    method: string,
    operand: string = '',
): Promise<string> {
    if (!text) return text

    if (method === 'auto') {
        return await smartDecodeText(text)
    }

    // 位运算：输入文本 → UTF-8 字节 → 逐字节运算 → 连续大写十六进制（两侧菜单同一行为）
    //
    // 2026-11-25 修复（既有 bug，被 packetCodecMenu.test.ts 的「位运算」用例抓住）：
    //   bitwiseOperation 返回的是 **{ bytes, inputHexParsed, orReverse } 对象**，不是 Uint8Array。
    //   旧代码把它标成 `const out: Uint8Array` 后直接 `Array.from(out)` —— 对象没有 length，
    //   Array.from 得到空数组，`.join('')` 就是空串 ⇒ 位运算菜单**静默返回空串**、
    //   把用户选区里已编码的内容整段清掉。类型标注骗过了 tsc，测试是唯一护栏。
    if (PACKET_CODEC_BITWISE.includes(method)) {
        const res = await bitwiseOperation(text, operand, method as 'xor' | 'or' | 'not', 'UTF-8')
        return Array.from(res.bytes).map((b: number) => b.toString(16).padStart(2, '0').toUpperCase()).join('')
    }

    if (kind === 'encode') {
        // 哈希类：UTF-8 字节 → 哈希十六进制
        if (isHashMethod(method)) {
            return await computeHash(method, new TextEncoder().encode(text))
        }
        return await encodeSingle(text, method, 'UTF-8')
    }

    // ── 解码侧 ──
    if (method === 'to_uppercase') return text.toUpperCase()
    if (method === 'to_lowercase') return text.toLowerCase()
    return await decodeSingle(text, method, 'UTF-8', 'UTF-8')
}

/**
 * 对 CodeMirror 编辑器的**当前选区**执行编码/解码并原位替换。
 *
 * · 无选区 ⇒ 提示并返回 false（菜单里这两行在无选区/只读时已置灰，这里是兜底）；
 * · replaceSelection 记入 CodeMirror 撤销栈 ⇒ **Ctrl+Z 可还原**（文件头 ⑤）；
 *   只读编辑器 CM 会拒绝替换（不抛错），调用方应在菜单层就禁用。
 *
 * @param cm     CodeMirror 实例
 * @param kind   'encode' | 'decode'
 * @param method PACKET_CODEC_ENTRIES 里的 method（或 'auto'）
 */
export async function applyPacketCodec(cm: any, kind: PacketCodecKind, method: string): Promise<boolean> {
    if (!cm) return false
    const sel: string = cm.getSelection() || ''
    if (!sel) {
        $alert.warning(tt('common.tip'), tt('PacketCodec.Err.NoSelection'))
        return false
    }

    // 位运算（XOR/OR）需要操作数：先弹窗拿密钥/掩码，取消则整个动作收场
    let operand = ''
    if (kind === 'encode' && (method === 'xor' || method === 'or')) {
        const v = await promptCodecOperand(method)
        if (v === null) return false
        operand = v
    }

    let result: string
    try {
        result = await transformCodecText(sel, kind, method, operand)
    } catch (e: any) {
        $alert.error(tt('common.error'), `${tt('PacketCodec.Err.TransformFailed')}${e?.message ? '：' + e.message : ''}`)
        return false
    }

    if (result === sel) return true // 无变化：不动文档、不弹窗
    // 'around' = 替换后的文本保持选中：可连续编码 / 直接复制结果；撤销走 CM 原生栈
    cm.replaceSelection(result, 'around')
    cm.focus()
    return true
}

// ─────────────────────────────────────────────────────────────────
// 自动识别（智能解码）：按"特征最明确优先"逐个尝试，取第一个可读结果
// ─────────────────────────────────────────────────────────────────

/**
 * 自动识别选中文本的编码并解码。
 *
 * 识别顺序（每步先做**结构特征**判断，再做**可读性**校验，两关都过才采用）：
 *   %uXXXX → \uXXXX → &#N; → HTML 实体 → URL %XX → Base64 →
 *   十六进制(连续/0x空格/空格) → 二进制 → 十进制 → 时间戳(13/10位)。
 * 可读性 = 严格 UTF-8 可解（放宽时不得含替换符）+ 无不可打印控制字符；
 * 文本级方法解出来若与原文相同（说明根本不是该编码）也视为失败，继续尝试下一个。
 */
export async function smartDecodeText(text: string): Promise<string> {
    const src: string = text.trim()
    if (!src) throw new Error(tt('PacketCodec.Err.AutoDetectFailed'))

    /** 文本级结果：必须真的变了才算识别成功 */
    const diff = (r: string | null): string | null => (r && r !== src ? r : null)

    const attempts: Array<() => Promise<string | null>> = [
        // 1) ANSI USC2（%u0031%u0032…）
        async () => /%u[0-9A-Fa-f]{4}/.test(src)
            ? diff(readableStr(await decodeSingle(src, 'ansi_usc2', 'UTF-8')))
            : null,
        // 2) U编码 16（\u6d63\u6d4b…）
        async () => /\\u[0-9A-Fa-f]{4}/.test(src)
            ? diff(readableStr(await decodeSingle(src, 'u_encode_16', 'UTF-8')))
            : null,
        // 3) U编码 10（&#28003;&#27979;…）
        async () => /&#\d+;/.test(src)
            ? diff(readableStr(await decodeSingle(src, 'u_encode_10', 'UTF-8')))
            : null,
        // 4) HTML 实体（&amp; &lt; &gt; &quot; &#39;）
        async () => /&(amp|lt|gt|quot|apos|#39);/i.test(src)
            ? diff(readableStr(await decodeSingle(src, 'html', 'UTF-8')))
            : null,
        // 5) URL %XX（含 + → 空格）
        async () => /%[0-9A-Fa-f]{2}/.test(src)
            ? readableBytes(await decodeToBytes(src, 'url', 'UTF-8'))
            : null,
        // 6) Base64（纯 Base64 字符集、长度 4 的倍数、atob 可解）
        async () => tryBase64(src),
        // 7) 十六进制连续（E4BDA0…，≥4 字节防误伤短数字）
        async () => /^\s*(?:[0-9A-Fa-f]{2}){4,}\s*$/.test(src)
            ? readableBytes(await decodeToBytes(src, 'hex_continuous', 'UTF-8'))
            : null,
        // 8) 十六进制 0x 空格（0xE4 0xBD…；两字节也认 —— 0x 前缀已是强特征）
        async () => /^\s*(?:0[xX][0-9A-Fa-f]{2}\s*){1,}$/.test(src)
            ? readableBytes(await decodeToBytes(src, 'hex_0x_space', 'UTF-8'))
            : null,
        // 9) 十六进制空格（E4 BD…；≥2 字节。两字节短序列与十进制字节串天然有歧义，
        //    这里按"渗透场景十六进制字节串更常见"优先按十六进制解释）
        async () => /^\s*(?:[0-9A-Fa-f]{2}\s+)[0-9A-Fa-f]{2}(?:\s+[0-9A-Fa-f]{2})*\s*$/.test(src)
            ? readableBytes(await decodeToBytes(src, 'hex_space', 'UTF-8'))
            : null,
        // 10) 二进制（8 位一组）
        async () => /^\s*(?:[01]{8}\s+)*[01]{8}\s*$/.test(src)
            ? readableBytes(await decodeToBytes(src, 'binary', 'UTF-8'))
            : null,
        // 11) 十进制（空格分隔的字节序列）
        async () => /^\s*\d{1,3}(?:\s+\d{1,3})+\s*$/.test(src)
            ? readableBytes(await decodeToBytes(src, 'decimal', 'UTF-8'))
            : null,
        // 12) 时间戳（解出与原文不同才有意义）
        async () => /^\d{13}$/.test(src)
            ? diff(readableStr(await decodeSingle(src, 'to_timestamp_13', 'UTF-8')))
            : null,
        async () => /^1\d{9}$/.test(src)
            ? diff(readableStr(await decodeSingle(src, 'to_timestamp_10', 'UTF-8')))
            : null,
    ]

    for (const at of attempts) {
        try {
            const r = await at()
            if (r) return r
        } catch { /* 本方法不适用 → 试下一个 */ }
    }
    throw new Error(tt('PacketCodec.Err.AutoDetectFailed'))
}

/** Base64 尝试：字符集/长度过关且解码结果可读才返回，否则 null */
function tryBase64(src: string): string | null {
    const clean: string = src.replace(/\s+/g, '')
    if (clean.length < 8 || clean.length % 4 !== 0) return null
    if (!/^[A-Za-z0-9+/]+={0,2}$/.test(clean)) return null
    try {
        return readableBytes(base64ToBytes(clean))
    } catch {
        return null
    }
}

/**
 * 字节 → 文本：优先**严格 UTF-8**（fatal）——混入非法序列说明多半不是这个编码；
 * 放宽解码后仍含替换符（U+FFFD）同样判不可读。文本级结果见 readableStr。
 */
function readableBytes(bytes: Uint8Array): string | null {
    if (!bytes || !bytes.length) return null
    try {
        return printableOrNull(new TextDecoder('utf-8', { fatal: true }).decode(bytes))
    } catch {
        const loose: string = new TextDecoder('utf-8', { fatal: false }).decode(bytes)
        return loose.includes('\uFFFD') ? null : printableOrNull(loose)
    }
}

/** 文本级结果：不含替换符 + 全部可打印（\t\r\n 除外） */
function readableStr(s: string): string | null {
    if (!s || s.includes('\uFFFD')) return null
    return printableOrNull(s)
}

function printableOrNull(s: string): string | null {
    if (!s) return null
    for (const ch of s) {
        const c: number = ch.codePointAt(0) as number
        if ((c < 0x20 && c !== 9 && c !== 10 && c !== 13) || c === 0x7F) return null
    }
    return s
}

// ─────────────────────────────────────────────────────────────────
// 位运算操作数弹窗（XOR/OR 的密钥/掩码；NOT 不需要）
// ─────────────────────────────────────────────────────────────────

/**
 * 弹一个小输入框要密钥/掩码（十六进制如 A1B2/0xA1B2，或任意文本，解析规则与编码解码
 * 模块的「附加」框一致）。确定/Enter → 文本（trim 后原样，可为空串由 bitwiseOperation 报错）；
 * 取消/Esc → null（整个转换动作静默收场）。
 */
export function promptCodecOperand(op: 'xor' | 'or'): Promise<string | null> {
    return new Promise<string | null>((resolve) => {
        ensureCodecStyles()
        const mask = document.createElement('div')
        mask.className = 'tss-codec-mask'
        const box = document.createElement('div')
        box.className = 'tss-codec-prompt'
        const title = document.createElement('div')
        title.className = 'tss-codec-prompt-title'
        title.textContent = `${tt(op === 'xor' ? 'Enc.Method.Xor' : 'Enc.Method.Or')} · ${tt('PacketCodec.Prompt.OperandTitle')}`
        const hint = document.createElement('div')
        hint.className = 'tss-codec-prompt-hint'
        hint.textContent = tt('PacketCodec.Prompt.OperandHint')
        const input = document.createElement('input')
        input.className = 'tss-codec-prompt-input'
        input.type = 'text'
        const btnRow = document.createElement('div')
        btnRow.className = 'tss-codec-prompt-btns'
        const ok = document.createElement('button')
        ok.className = 'tss-codec-prompt-btn is-ok'
        ok.textContent = tt('common.confirm')
        const cancel = document.createElement('button')
        cancel.className = 'tss-codec-prompt-btn'
        cancel.textContent = tt('common.cancel')
        btnRow.appendChild(cancel)
        btnRow.appendChild(ok)
        box.appendChild(title)
        box.appendChild(hint)
        box.appendChild(input)
        box.appendChild(btnRow)
        mask.appendChild(box)
        document.body.appendChild(mask)

        const finish = (v: string | null): void => {
            document.removeEventListener('keydown', onKey, true)
            mask.remove()
            resolve(v)
        }
        const onKey = (e: KeyboardEvent): void => {
            if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); finish(null) }
            else if (e.key === 'Enter') { e.preventDefault(); finish(input.value) }
        }
        ok.addEventListener('click', () => finish(input.value))
        cancel.addEventListener('click', () => finish(null))
        mask.addEventListener('mousedown', (e) => { if (e.target === mask) finish(null) })
        document.addEventListener('keydown', onKey, true)
        setTimeout(() => input.focus(), 0)
    })
}

// ─────────────────────────────────────────────────────────────────
// 菜单接线：往宿主菜单容器追加 编码/解码 两行（含行内二级浮层）
// ─────────────────────────────────────────────────────────────────

/** 全局样式只注入一次（挂在 document.head，脱离组件 DOM ⇒ scoped 样式够不着） */
const CODEC_STYLE_ID = 'tss-codec-style'
function ensureCodecStyles(): void {
    if (typeof document === 'undefined') return
    if (document.getElementById(CODEC_STYLE_ID)) return
    const style = document.createElement('style')
    style.id = CODEC_STYLE_ID
    style.textContent = [
        // 分隔线 + 触发行（观感对齐 .tss-edit-ctx-item / .bcm-item）
        '.tss-codec-div{height:1px;margin:4px 6px;background:var(--tss-border,#e5e7eb);}',
        '.tss-codec-row{position:relative;display:flex;align-items:center;gap:8px;padding:6px 10px;',
        'border-radius:4px;cursor:pointer;white-space:nowrap;font-size:12.5px;',
        'color:var(--tss-fg,#1f2937);user-select:none;}',
        '.tss-codec-row:hover{background:var(--tss-hover,#eef2ff);color:var(--tss-primary,#2563eb);}',
        '.tss-codec-row.is-disabled{opacity:.45;cursor:not-allowed;}',
        '.tss-codec-row.is-disabled:hover{background:transparent;color:var(--tss-fg,#1f2937);}',
        '.tss-codec-row .tss-codec-arrow{flex:0 0 auto;margin-left:auto;font-size:11px;',
        'color:var(--tss-fg-dim,#9ca3af);}',
        '.tss-codec-row:hover .tss-codec-arrow{color:var(--tss-primary,#2563eb);opacity:.8;}',
        // 二级浮层：**行的子 DOM**（absolute 右侧弹出，指针路径不断 ⇒ 宿主 mouseleave 不误关）
        '.tss-codec-sub{position:absolute;left:calc(100% + 2px);top:-6px;z-index:1;min-width:190px;',
        'max-height:62vh;overflow-y:auto;padding:4px;background:var(--tss-panel,#fff);',
        'border:1px solid var(--tss-border,#d8dee9);border-radius:6px;',
        'box-shadow:0 6px 20px rgba(0,0,0,.18);color:var(--tss-fg,#1f2937);',
        'font-size:12.5px;}',
        // 盖住行与浮层之间的缝隙：指针从行滑进浮层不会掉进 gap（与 .bcm-sub 同一手法）
        '.tss-codec-sub{padding-left:2px;margin-left:-2px;}',
        '.tss-codec-item{display:flex;align-items:center;gap:12px;justify-content:space-between;',
        'padding:5px 10px;border-radius:4px;cursor:pointer;white-space:nowrap;}',
        '.tss-codec-item:hover{background:var(--tss-hover,#eef2ff);color:var(--tss-primary,#2563eb);}',
        '.tss-codec-sub::-webkit-scrollbar{width:6px;}',
        '.tss-codec-sub::-webkit-scrollbar-thumb{background:var(--tss-border,#d1d5db);border-radius:4px;}',
        // 位运算操作数弹窗
        '.tss-codec-mask{position:fixed;inset:0;z-index:100002;background:rgba(0,0,0,.35);',
        'display:flex;align-items:center;justify-content:center;}',
        '.tss-codec-prompt{min-width:320px;max-width:440px;background:var(--tss-panel,#fff);',
        'border:1px solid var(--tss-border,#d8dee9);border-radius:8px;padding:14px 16px;',
        'box-shadow:0 10px 30px rgba(0,0,0,.25);color:var(--tss-fg,#1f2937);}',
        '.tss-codec-prompt-title{font-size:13px;font-weight:600;margin-bottom:8px;}',
        '.tss-codec-prompt-hint{font-size:11.5px;color:var(--tss-fg-dim,#9ca3af);margin-bottom:8px;}',
        '.tss-codec-prompt-input{width:100%;box-sizing:border-box;height:28px;padding:0 8px;',
        'border:1px solid var(--tss-border,#ced4da);border-radius:4px;font-size:12.5px;',
        'background:var(--tss-panel,#fff);color:var(--tss-fg,#1f2937);outline:none;margin-bottom:12px;}',
        '.tss-codec-prompt-input:focus{border-color:var(--tss-primary,#2563eb);}',
        '.tss-codec-prompt-btns{display:flex;justify-content:flex-end;gap:8px;}',
        '.tss-codec-prompt-btn{height:26px;padding:0 14px;border:1px solid var(--tss-border,#ced4da);',
        'border-radius:4px;background:var(--tss-panel,#fff);color:var(--tss-fg,#1f2937);',
        'font-size:12px;cursor:pointer;}',
        '.tss-codec-prompt-btn.is-ok{background:var(--tss-primary,#2563eb);border-color:var(--tss-primary,#2563eb);',
        'color:#fff;}',
    ].join('')
    document.head.appendChild(style)
}

// ─────────────────────────────────────────────────────────────────
// 视口收口：一级菜单与二级浮层通吃（2026-10-31 修订）
// ─────────────────────────────────────────────────────────────────

/**
 * 把一个**已渲染**的浮层（右键菜单本体或二级子菜单）收进视口。
 *
 * 背景（用户实测反馈）：报文框靠近程序窗口底部右键时，一级菜单会用裸 clientY 定位
 * 直接冲出下边界；编解码二级菜单条目多（27 项），行在菜单中部时浮层必然探出窗口底。
 * 各宿主菜单的 left/top 写法还不一样（绑定像素 / calc(100%+2px) / fixed 跟随鼠标），
 * 所以这里**按当前渲染位置算位移差、用 transform 平移修正**——不读写 left/top，
 * 对任何定位写法都成立，也不会跟 Vue 的 :style 绑定打架。
 *
 * 口径：
 *   · 先修下/右溢出（dy/dx 向内拉），再兜底上/左溢出（钉住视口上/左缘）；
 *   · 元素自身高过视口时只能钉到上缘（一级菜单不加 max-height/overflow——会裁掉
 *     行内的二级浮层；二级浮层自带 62vh 滚动，不受此限）；
 *   · 幂等：每次都整体重设 transform，不会累加。
 */
export function clampFloatMenuInViewport(el: HTMLElement | null | undefined, margin: number = 8): void {
    if (!el || !el.isConnected) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    let dx = 0
    let dy = 0
    if (rect.right > window.innerWidth - margin) dx = window.innerWidth - margin - rect.right
    if (rect.bottom > window.innerHeight - margin) dy = window.innerHeight - margin - rect.bottom
    if (rect.left + dx < margin) dx = margin - rect.left
    if (rect.top + dy < margin) dy = margin - rect.top
    if (!dx && !dy) { el.style.transform = ''; return }
    el.style.transform = `translate(${Math.round(dx)}px, ${Math.round(dy)}px)`
}

/** attachPacketCodecRows 的参数 */
export interface PacketCodecAttachOpts {
    /** 目标 CodeMirror 实例（菜单打开时取，避免拿到旧实例） */
    getCm: () => any
    /** 两行是否可用（无选区/只读时 false = 置灰；悬停提示见 Err.NoSelection） */
    isEnabled: () => boolean
    /** 用户选中某个算法后回调（宿主用来关掉自己的菜单；转换在回调之后异步执行） */
    onPick?: () => void
}

interface CodecRowsCtx {
    root: HTMLElement
    closeSub: () => void
    teardown: () => void
}

/** 当前已挂的行（全应用同一时刻只有一个报文右键菜单打开 ⇒ 单例足够；重挂前先拆旧的） */
let codecRowsCtx: CodecRowsCtx | null = null

/**
 * 往宿主菜单容器**末尾**追加：分隔线 + 编码▸ + 解码▸（行内二级浮层）。
 *
 * 适用两类宿主：
 *   · useHttpEditor 内置 DOM 菜单（openEditMenu 的 box）；
 *   · 各模块手搓的右键菜单根元素（.context-menu / .vdp-ctx / .ctx-menu / …）——
 *     它们在 v-if 里每次打开重建 DOM ⇒ **每次打开都要重新调一次本函数**（配合 nextTick）；
 *     关闭时调 detachPacketCodecRows() 清理（幂等）。
 *
 * 行与浮层样式全部自带（tss-codec-*），不依赖宿主 CSS；二级浮层是行的子 DOM，
 * 指针从行滑进浮层不会触发宿主 @mouseleave（文件头说明）。
 */
export function attachPacketCodecRows(root: HTMLElement, opts: PacketCodecAttachOpts): void {
    if (!root) return
    detachPacketCodecRows()
    ensureCodecStyles()
    // 宿主菜单常带 `overflow:hidden`（多为圆角观感而设，如 HTTP_ScanUrl 的 .context-menu）。
    // 它会把本模块挂在行内、伸出菜单右缘的二级浮层整段裁掉：浮层不可见、不可命中，
    // 用户从「编码」滑向二级菜单时指针一出菜单边界，就会触发宿主的关闭逻辑把整个菜单带走
    // （2026-11-01 用户实测：报文框右键菜单"一靠近就消失"，浏览器命中测试复现实锤）。
    // 菜单本体的行 hover 背景距边缘有 4px padding、自带圆角，去掉裁切无视觉副作用；
    // 内联样式优先级高于宿主 class，且本函数每次打开菜单都会重挂，不会被 Vue 重渲染冲掉。
    root.style.overflow = 'visible'

    const closeSub = (): void => {
        // 浮层挂在**行**下面（行的子 DOM），不是根容器的直接子级 ⇒ 全树查找
        for (const old of Array.from(root.querySelectorAll('.tss-codec-sub'))) old.remove()
    }

    const mkRow = (kind: PacketCodecKind): HTMLElement => {
        const enabled: boolean = !!opts.isEnabled()
        const row = document.createElement('div')
        row.className = 'tss-codec-row' + (enabled ? '' : ' is-disabled')
        row.setAttribute('role', 'menuitem')
        // 置灰也要能解释"为什么点不动"（无选区/只读），不给"点了没反应"的体验
        row.title = enabled ? '' : tt('PacketCodec.Err.NoSelection')
        const label = document.createElement('span')
        label.textContent = tt(kind === 'encode' ? 'Enc.Action.Encode' : 'Enc.Action.Decode')
        const arrow = document.createElement('span')
        arrow.className = 'tss-codec-arrow'
        arrow.textContent = '▸'
        row.appendChild(label)
        row.appendChild(arrow)

        row.addEventListener('mouseenter', () => {
            if (!opts.isEnabled()) return
            closeSub()
            row.appendChild(buildSub(kind, opts))
            // 二级浮层收进视口（菜单在窗口底部/右缘时，长浮层会探出窗口——用户实测反馈）
            clampFloatMenuInViewport(row.querySelector(':scope > .tss-codec-sub'))
        })
        row.addEventListener('mouseleave', () => {
            // 延迟关闭：指针滑向浮层的间隙里不闪断；进入浮层会先 closeSub 再重开
            setTimeout(() => {
                const sub = row.querySelector(':scope > .tss-codec-sub')
                if (sub && !sub.matches(':hover')) sub.remove()
            }, 150)
        })
        return row
    }

    const div = document.createElement('div')
    div.className = 'tss-codec-div'
    div.setAttribute('role', 'separator')
    root.appendChild(div)
    root.appendChild(mkRow('encode'))
    root.appendChild(mkRow('decode'))

    // 一级菜单本体也收进视口：宿主菜单多用裸 clientX/clientY 定位（或者干脆是固定
    // 估算值），用户在报文框贴近窗口底部右键时菜单下半截会冲出窗口（用户实测反馈）。
    // 此处 root 已在文档里（宿主都是 nextTick 后调用），按渲染实际尺寸修正；
    // useHttpEditor 内置菜单在 attach 时还 detached，由它自己 append 后再调本函数。
    clampFloatMenuInViewport(root)

    codecRowsCtx = {
        root,
        closeSub,
        teardown: () => { closeSub() },
    }
}

/** 二级浮层（行的子 DOM）：自动识别永远第一项；解码侧已排除 HASH（getPacketCodecEntries） */
function buildSub(kind: PacketCodecKind, opts: PacketCodecAttachOpts): HTMLElement {
    const sub = document.createElement('div')
    sub.className = 'tss-codec-sub'
    sub.setAttribute('role', 'menu')
    // ★ 点菜单项时先 preventDefault：别把 CodeMirror 的焦点/选区弄丢
    sub.addEventListener('mousedown', (ev: Event) => ev.preventDefault())
    for (const e of getPacketCodecEntries(kind)) {
        const it = document.createElement('div')
        it.className = 'tss-codec-item'
        it.setAttribute('role', 'menuitem')
        it.textContent = codecEntryLabel(e)
        it.addEventListener('click', () => {
            opts.onPick?.()
            void applyPacketCodec(opts.getCm(), kind, e.method)
        })
        sub.appendChild(it)
    }
    return sub
}

/** 拆掉已挂的编解码行副作用（关闭宿主菜单时调用；幂等） */
export function detachPacketCodecRows(): void {
    if (!codecRowsCtx) return
    const ctx = codecRowsCtx
    codecRowsCtx = null
    ctx.teardown()
}

// ─────────────────────────────────────────────────────────────────
// 数据驱动菜单（BruteCtxMenu 用）：编码/解码 两棵子树
// ─────────────────────────────────────────────────────────────────

/** 与 BruteCtxMenu 的 CtxMenuItem 结构兼容的最小项（避免本模块反向依赖组件） */
export interface CodecCtxMenuItem {
    key: string
    label: string
    disabled?: boolean
    children?: CodecCtxMenuItem[]
    action?: () => void
}

/**
 * 构造 编码/解码 两棵**数据菜单树**（数据驱动的通用菜单组件用，如 BruteCtxMenu）。
 * 顶层两项各带 children；叶子的 action 里已带 onPick 回调（宿主关菜单）。
 */
export function buildCodecCtxItems(opts: PacketCodecAttachOpts): CodecCtxMenuItem[] {
    const mk = (kind: PacketCodecKind): CodecCtxMenuItem => ({
        key: `packet-codec-${kind}`,
        label: tt(kind === 'encode' ? 'Enc.Action.Encode' : 'Enc.Action.Decode'),
        disabled: !opts.isEnabled(),
        children: getPacketCodecEntries(kind).map((e: PacketCodecEntry) => ({
            key: `packet-codec-${kind}-${e.key}`,
            label: codecEntryLabel(e),
            action: () => {
                opts.onPick?.()
                void applyPacketCodec(opts.getCm(), kind, e.method)
            },
        })),
    })
    return [mk('encode'), mk('decode')]
}
