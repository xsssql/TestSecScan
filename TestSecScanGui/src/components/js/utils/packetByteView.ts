// ============================================================================
// packetByteView.ts —— 报文编辑框的「字节为真」视图补丁（纯函数，2026-12-27）
// ============================================================================
// 用户口径（2026-12-27）：报文在内存里是**字节数据**；高亮框里的文本只是按当前编码解出来的
//   一份副本。手动切换编码 ⇒ 副本跟着变；无论中间选了多少个"错的编码"，只要最后选回正确的
//   编码，数据必须能还原 —— 也就是编码转换**永远不能破坏字节本身**。
//
// 由此得到的读写规则：
//   · 读：viewText = decode(bytes, 视图编码)
//   · 写：编辑器文本变化后，**只有改动过的行**按视图编码重新编码，未改动的行原样保留字节切片。
//     这样即便视图是有损的（二进制按 UTF-8 看是一串 U+FFFD），只要用户没碰那些行，
//     对应字节就一个都不会变。
//
// 为什么按「行」对齐而不是按字符前后缀对齐：
//   CodeMirror 会把 CRLF / 单独 CR 统一成 LF，所以编辑器文本与解码文本在字符位置上
//   本来就对不齐（差 #CR 个偏移）；但**行数与行序是一一对应的**（每个 0x0A / 0x0D / CRLF
//   在字节里和文本里都切出一行）。字节行携带精确的字节区间，文本行携带解码后的文本，
//   两者按下标对齐即可，不需要"字符索引 → 字节偏移"这种必然出错的多字节映射。
//   字节行数与视图行数对不上（UTF-16 这类 0x0A 可能落在多字节字符内部的编码）⇒ 退回整篇重编码。
//
// 与 bruteTemplate.reconstructPacketBytes 的关系：那个函数是 latin1 专用、且把改动区间的
//   换行符统一成一种；这里把编码做成参数，并且行数未变时**逐行保留各自的换行字节**
//   （二进制体里 0D0A / 0A / 无换行混排时不再被抹平）。replay 请求侧已改走本模块；
//   爆破列表仍用旧函数（口径见各自文件头）。
//
// 本模块零依赖，可直接被 node 单测 import。
// ============================================================================

/** 一行在字节里的区间：[start, end) 是行内容，其后紧跟 sepLen 个字节的换行符（0 = 末行无换行） */
export interface ByteLineRange {
    start: number
    end: number
    sepLen: number
}

/** 一行在视图文本里的样子：text 为行内容（不含换行），sep 为原文换行符 */
export interface ViewLine {
    text: string
    sep: string
}

/** 字节 → 行区间（LF / CRLF / 单独 CR 都算换行，与 CodeMirror 的分行规则一致） */
export function splitByteLines(bytes: Uint8Array): ByteLineRange[] {
    const out: ByteLineRange[] = []
    const n: number = bytes.length
    let start: number = 0
    for (let i: number = 0; i < n; i++) {
        const b: number = bytes[i]
        // CR 后面紧跟 LF ⇒ 这对 CRLF 交给 LF 那一轮统一处理（一个分隔符两字节）
        if (b === 13 && bytes[i + 1] === 10) continue
        if (b !== 10 && b !== 13) continue
        let end: number = i
        let sepLen: number = 1
        if (b === 10 && i > start && bytes[i - 1] === 13) { end = i - 1; sepLen = 2 }        out.push({ start, end, sepLen })
        start = i + 1
    }
    // 末行：即使为空也要占一行（文本以换行结尾时 split 也会多出一个空元素）
    out.push({ start, end: n, sepLen: 0 })
    return out
}

/** 视图文本 → 行（保留原文换行符；空文本返回单个空行，与 splitByteLines 对空字节一致） */
export function splitViewLines(viewText: string): ViewLine[] {
    const s: string = String(viewText == null ? '' : viewText)
    if (!s) return [{ text: '', sep: '' }]
    const parts: string[] = s.split(/(\r\n|\n|\r)/)
    const out: ViewLine[] = []
    for (let i: number = 0; i < parts.length; i += 2) {
        out.push({ text: parts[i], sep: parts[i + 1] ?? '' })
    }
    return out
}

/**
 * 补丁计划：先算出"哪些行改了"（同步、便宜），改动行由调用方按视图编码编码后再装配。
 * 这样 latin1 / UTF-8 视图可以全程同步完成，GBK 这类要走主进程的编码也只需编码少数几行。
 */
export interface ViewPatchPlan {
    /** 是否整篇重编码（行结构对不上，或原始字节为空） */
    whole: boolean
    /** editText 按 \n 切分后的各行 */
    lines: string[]
    /** 需要重新编码的行下标（对应 lines）；whole=true 时为全部行 */
    changedIdx: number[]
    /** 是否没有任何变化（bytes 可直接沿用原对象） */
    unchanged: boolean
    /**
     * 用编码结果装配。encoded 与 changedIdx 一一对应；某项为 null/空 表示该行编码失败，
     * 装配时退回 latin1（至少不丢 ASCII 部分）。
     */
    build(encoded: (Uint8Array | null | undefined)[]): { bytes: Uint8Array; viewText: string }
}

export function planViewPatch(origBytes: Uint8Array, viewText: string, editText: string): ViewPatchPlan {
    const edit: string = String(editText == null ? '' : editText)
    // CodeMirror 的 getValue() 只会有 \n；防御性地去掉可能混入的 \r（它会被当成行内容参与比较）
    const lines: string[] = edit.indexOf('\r') >= 0 ? edit.split('\n').map((l: string) => l.replace(/\r$/, '')) : edit.split('\n')
    const n: number = lines.length

    const allIdx: number[] = lines.map((_: string, i: number) => i)
    // 整篇重编码：换行一律用 \n（空字节 / 行结构对不上的包没有可靠的换行习惯可言），末行不带换行
    const wholePlan = (unchanged: boolean): ViewPatchPlan => {
        const seps: string[] = lines.map((_: string, i: number) => (i < n - 1 ? '\n' : ''))
        return {
            whole: true, lines, changedIdx: allIdx, unchanged,
            build: (encoded) => ({ bytes: assemble(allIdx, seps, lines, encoded, null, null), viewText: edit }),
        }
    }

    if (!origBytes || origBytes.length === 0) return wholePlan(n === 1 && lines[0] === '')

    if (viewText === edit) {
        return { whole: false, lines, changedIdx: [], unchanged: true, build: () => ({ bytes: origBytes, viewText }) }
    }

    const bl: ByteLineRange[] = splitByteLines(origBytes)
    const vl: ViewLine[] = splitViewLines(viewText)
    const m: number = vl.length
    // 字节行数 ≠ 视图行数 ⇒ 这个编码不保持行结构（如 UTF-16 里 0x0A 可能落在多字节字符内部），
    // 无法按行对齐，只能整篇重编码。注意编辑器行数 n 与 m 不同是正常的（用户增删了行），不算对不上。
    if (m !== bl.length) return wholePlan(false)

    let p: number = 0
    // 必须同时不超过原视图行数：用户在末尾多敲一个回车（n > m）时 vl[p] 会越界成 undefined
    while (p < n && p < m && vl[p].text === lines[p]) p++
    // 后缀对齐：编辑器第 n-1-s 行对应原视图第 m-1-s 行（两边行数可以不同）
    // 注意 m - p 可能为负（p 已等于 m，末尾新增行）⇒ 用 p + s < m 让下标永远合法
    let s: number = 0
    while (s < n - p && p + s < m && vl[m - 1 - s].text === lines[n - 1 - s]) s++

    // 行数没变时改动行沿用自己原来的换行字节（二进制里 0D0A / 0A / 无 各自保留）；
    // 行数变了（增删行）时改动区统一用包自身的换行习惯，末行不带换行（末行若原本有换行，
    // split 会多出一个空末行落在未改动后缀里，由它保留自己的换行）。
    const oneToOne: boolean = n === m
    const crlf: boolean = bl.some((r: ByteLineRange) => r.sepLen === 2)
    const changedIdx: number[] = []
    for (let i: number = p; i < n - s; i++) changedIdx.push(i)
    return {
        whole: false, lines, changedIdx, unchanged: changedIdx.length === 0,
        build: (encoded) => {
            // keep[i]：未改动行在原字节/原视图里的行号；改动行为 -1
            const keep: number[] = new Array(n).fill(-1)
            for (let i: number = 0; i < p; i++) keep[i] = i
            for (let k: number = 0; k < s; k++) keep[n - 1 - k] = m - 1 - k
            const seps: string[] = lines.map((_: string, i: number) => {
                if (keep[i] >= 0) {
                    // 未改动行：沿用原视图换行。但原视图末行（sep=''）在编辑后若已不再是末行
                    // （用户在它后面插了行 / 在末尾敲了回车），就必须补上包自身的换行习惯，
                    // 否则新加的行会被粘到上一行末尾（"A\r\nB" + "C" ⇒ "A\r\nBC"）。
                    const kept: string = vl[keep[i]].sep
                    if (kept) return kept
                    return i < n - 1 ? (crlf ? '\r\n' : '\n') : ''
                }
                if (oneToOne) return sepText(bl[i].sepLen)
                return i < n - 1 ? (crlf ? '\r\n' : '\n') : ''
            })
            return { bytes: assemble(keep, seps, lines, encoded, origBytes, bl), viewText: joinView(lines, seps) }
        },
    }
}

function sepText(sepLen: number): string {
    return sepLen === 2 ? '\r\n' : (sepLen === 1 ? '\n' : '')
}

function joinView(lines: string[], seps: string[]): string {
    const parts: string[] = new Array(lines.length)
    for (let i: number = 0; i < lines.length; i++) parts[i] = lines[i] + seps[i]
    return parts.join('')
}

/**
 * 装配新字节。keep[i] >= 0 的行从 origBytes 整段拷贝（相邻的合并成一次 set，20MB 包也只有几次拷贝），
 * 其余行取 encoded 里对应的那一项。
 */
function assemble(
    keep: number[],
    seps: string[],
    lines: string[],
    encoded: (Uint8Array | null | undefined)[],
    origBytes: Uint8Array | null,
    bl: ByteLineRange[] | null,
): Uint8Array {
    const n: number = lines.length
    const chunks: Uint8Array[] = []
    let total: number = 0
    let encIdx: number = 0
    let i: number = 0
    while (i < n) {
        if (keep[i] >= 0 && origBytes && bl) {
            // 连续未改动行合并拷贝
            const fromLine: number = keep[i]
            let j: number = i
            // keep 必须连续递增才能合并（前缀 / 后缀各自连续）
            while (j + 1 < n && keep[j + 1] === keep[j] + 1) j++
            const toLine: number = keep[j]
            const start: number = bl[fromLine].start
            const endByte: number = bl[toLine].end + bl[toLine].sepLen
            const seg: Uint8Array = origBytes.subarray(start, endByte)
            chunks.push(seg)
            total += seg.length
            // 合并段末尾那行在原报文里没有换行（原末行），但编辑后它已不再是末行
            // ⇒ 段的尾换行要按 seps 补上（seg 只带了原字节，没有带 seps[最后一行]）
            const tailSep: string = seps[j] || ''
            const origTailSepLen: number = bl[toLine].sepLen
            if (tailSep && origTailSepLen === 0) {
                const sepBytes: Uint8Array = latin1Bytes(tailSep)
                chunks.push(sepBytes)
                total += sepBytes.length
            }
            i = j + 1
            continue
        }
        const enc: Uint8Array | null | undefined = encoded[encIdx++]
        const lineBytes: Uint8Array = enc && enc.length ? enc : latin1Bytes(lines[i])
        chunks.push(lineBytes)
        total += lineBytes.length
        if (seps[i]) {
            const sepBytes: Uint8Array = latin1Bytes(seps[i])
            chunks.push(sepBytes)
            total += sepBytes.length
        }
        i++
    }
    const out: Uint8Array = new Uint8Array(total)
    let pos: number = 0
    for (const c of chunks) { out.set(c, pos); pos += c.length }
    return out
}

/** latin1 文本 → 字节（1 字符 = 1 字节，逐字符取低 8 位） */
export function latin1Bytes(text: string): Uint8Array {
    const src: string = String(text == null ? '' : text)
    const out: Uint8Array = new Uint8Array(src.length)
    for (let i: number = 0; i < src.length; i++) out[i] = src.charCodeAt(i) & 0xFF
    return out
}

/** 字节 → latin1 文本（latin1Bytes 的逆；任意字节无损） */
export function latin1Text(bytes: Uint8Array | null | undefined): string {
    if (!bytes || bytes.length === 0) return ''
    const CHUNK: number = 8192
    const parts: string[] = []
    for (let i: number = 0; i < bytes.length; i += CHUNK) {
        parts.push(String.fromCharCode.apply(null, bytes.subarray(i, Math.min(i + CHUNK, bytes.length)) as unknown as number[]))
    }
    return parts.join('')
}

/**
 * 字节偏移 → latin1 视图下的编辑器字符索引。
 * latin1 视图 1 字节 = 1 字符，唯一差别是 CRLF 两个字节在编辑器里只占 1 个字符，
 * 所以减掉偏移点之前的 CRLF 个数即可。只在字节透明视图（二进制 / Latin1）下有效。
 */
export function byteOffsetToLatin1Index(bytes: Uint8Array, byteOffset: number): number {
    const end: number = Math.min(bytes.length, Math.max(0, byteOffset))
    let crlf: number = 0
    for (let i: number = 1; i < end; i++) {
        if (bytes[i] === 10 && bytes[i - 1] === 13) crlf++
    }
    return end - crlf
}

/**
 * 「光标位置 → 字节偏移」：编辑器行号即字节行号（两边分行规则一致），
 * 行内前缀按视图编码后的长度就是行内偏移。encodePrefix 由调用方按视图编码提供。
 * 返回 -1 表示行号越界（编辑器与字节尚未对齐）。
 */
export function cursorToByteOffset(
    bytes: Uint8Array,
    line: number,
    ch: number,
    editorLineText: string,
    encodePrefix: (text: string) => Uint8Array,
): number {
    const bl: ByteLineRange[] = splitByteLines(bytes)
    if (line < 0 || line >= bl.length) return -1
    const prefix: string = String(editorLineText == null ? '' : editorLineText).slice(0, Math.max(0, ch))
    return bl[line].start + encodePrefix(prefix).length
}

// ============================================================================
// 复用连接发送前的字节修正（2026-12-28，重放模块全局开关，默认开）
// ============================================================================
// 用户口径：复用连接发送时，自动修正用户包里写的 Connection: close / Content-Length
//   （右键菜单「复用连接设置」两个勾选项；只影响发送用的字节，不改用户保存的报文）。
//
// 为什么需要：
//   · Connection: close —— 同一 TCP 连接上连发多个包时，若包（或其夹带的请求）写了 close，
//     服务端回完就关连接，后面的包与"多出的响应"都收不到（走私验证要靠同连接多响应）。
//   · Content-Length —— 用户改了 body 忘改 CL 时，网关按 CL 截断/等待会错位；
//     故按 header 之后的实际 body 字节数重算（对 CL.TE 走私包：body 含 chunked 终止符 + 夹带请求，
//     重算值仍等于 body 总长，不破坏载荷）。
// 纯函数、latin1 视角（1 字符 = 1 字节），不改换行符与其余字节。

/** 把请求头块里的 `Connection: close` 头行改成 keep-alive（不改其余字节，不碰 body） */
export function fixReuseConnectionClose(bytes: Uint8Array): { bytes: Uint8Array; changed: boolean } {
    const text: string = latin1Text(bytes)
    // 只改请求头块（2027-01-01 修复）：头块结束符之后是 body，原样保留。CL.TE 走私包的 body 里
    // 夹带一个完整请求，其 `Connection: close` 是验证信号本身 —— 后端处理完走私请求即关连接，
    // 脚本靠「同一连接回 2 个响应后连接被关」判定漏洞。之前连 body 里的 close 一起改成
    // keep-alive，夹带请求被改写、信号消失，复用连接发送就验不出来（而脚本可以）。
    const sepIdx: number = text.indexOf('\r\n\r\n')
    const sepLen: number = sepIdx >= 0 ? 4 : (text.indexOf('\n\n') >= 0 ? 2 : -1)
    const sepPos: number = sepIdx >= 0 ? sepIdx : text.indexOf('\n\n')
    const header: string = sepLen < 0 ? text : text.slice(0, sepPos)
    // 行首的 Connection: close（允许前后空白与 CRLF/LF）；不大小写敏感
    const re: RegExp = /(^|\n)([ \t]*connection[ \t]*:[ \t]*)close([ \t]*)(?=\r?$|\r?\n)/gim
    let changed: boolean = false
    const fixedHeader: string = header.replace(re, (_all: string, pre: string, head: string, tail: string) => {
        changed = true
        return `${pre}${head}keep-alive${tail}`
    })
    if (!changed) return { bytes, changed: false }
    return { bytes: latin1Bytes(sepLen < 0 ? fixedHeader : fixedHeader + text.slice(sepPos)), changed: true }
}

/**
 * 按 header 之后的实际 body 长度重算 Content-Length（每个请求头块只认第一个 `\r\n\r\n` 分隔）。
 * 找不到 Content-Length 头块 / 报文无头块结束符时不动。
 */
export function fixReuseContentLength(bytes: Uint8Array): { bytes: Uint8Array; changed: boolean } {
    const text: string = latin1Text(bytes)
    const sepIdx: number = text.indexOf('\r\n\r\n')
    const sepLen: number = sepIdx >= 0 ? 4 : (text.indexOf('\n\n') >= 0 ? 2 : -1)
    const sepPos: number = sepIdx >= 0 ? sepIdx : text.indexOf('\n\n')
    if (sepLen < 0) return { bytes, changed: false }
    const header: string = text.slice(0, sepPos)
    const clMatch: RegExpMatchArray | null = header.match(/(^|\n)([ \t]*content-length[ \t]*:[ \t]*)(\d+)/i)
    if (!clMatch) return { bytes, changed: false }
    const bodyLen: number = bytes.length - (sepPos + sepLen)
    const oldVal: number = Number(clMatch[3])
    if (oldVal === bodyLen) return { bytes, changed: false }
    const out: string = text.slice(0, clMatch.index! + clMatch[1].length + clMatch[2].length)
        + String(bodyLen) + text.slice(clMatch.index! + clMatch[0].length)
    return { bytes: latin1Bytes(out), changed: true }
}

/** 复用连接发送前的合并修正：按开关依次修正 Connection: close 与 Content-Length */
export function fixReusePacketBytes(bytes: Uint8Array, opts: { connClose?: boolean; contentLength?: boolean }): Uint8Array {
    let cur: Uint8Array = bytes
    if (opts.connClose) cur = fixReuseConnectionClose(cur).bytes
    if (opts.contentLength) cur = fixReuseContentLength(cur).bytes
    return cur
}

// ============================================================================
// 复用连接发送前的行尾归一（2026-12-29，GF-178 CL.TE 联调发现）
// ============================================================================
// 从文本编辑器/粘贴创建的数据包，字节层可能是 LF 行尾（CodeMirror 视图统一 LF、
// 「字节为真」按视图行重编码后 LF 原样进字节）。HTTP 线上格式要求 CRLF：
//   · nginx / 网关对 LF-only 的 chunked 块帧普遍直接 400 或按原始字节乱解析；
//   · CL.TE 走私验证里"0\r\n\r\n"终止块在 LF 下（"0\n\n"）严格后端解析不出第二个请求
//     —— 表现就是"复用连接发送复现不出走私，而脚本（\r\n 字节）可以"。
// 修复：发送前把 LF 归一成 CRLF（Burp Repeater 粘贴即归一同口径）。只改发送用字节，
// 不改用户保存的报文。二进制报文（含 NUL 或 requestBinary 标记）原样保留，调用方把关。
export function normalizeReuseWireCRLF(bytes: Uint8Array): { bytes: Uint8Array; changed: boolean } {
    for (let i: number = 0; i < bytes.length; i++) {
        if (bytes[i] === 0x00) return { bytes, changed: false } // 二进制特征：不动
    }
    const text: string = latin1Text(bytes)
    // 先统一成 LF 再统一成 CRLF：全 CRLF 的报文往返后字节不变（changed=false），
    // LF / CRLF 混用 / 单独 CR→LF 都归一到 CRLF。
    const out: string = text.replace(/\r\n/g, '\n').replace(/\n/g, '\r\n')
    if (out === text) return { bytes, changed: false }
    return { bytes: latin1Bytes(out), changed: true }
}
