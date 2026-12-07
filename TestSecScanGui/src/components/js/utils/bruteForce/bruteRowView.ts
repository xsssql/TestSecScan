/**
 * bruteForce/bruteRowView.ts —— 结果行的「可读化」：载荷文本 / 请求重建 / 响应还原 / 导出（2026-10-05 新增）
 *
 * 为什么要单独一层：这些逻辑**结果页签**（点行渲染）与**导出**（CSV / 报文 JSONL）都要用，
 * 重复实现必然走样（一处改了另一处忘）。所以这里做成不依赖 Vue 的纯函数：
 *   · 结果页签：点行 → requestTextOf / responseTextOf → 高亮渲染；
 *   · 导出：逐行 → CSV 字段 / JSONL（含完整请求与响应文本）。
 *
 * 请求包**不存储**：由「模板 + 该行载荷下标」当场重建（千万行也不会因此占内存）；
 * 响应包按「基线 + 行级补丁」还原（见 bruteDiff.ts）。
 */
import type { BruteResultStore, StepStatLite } from './bruteStore.ts'
import { PacketEncoder, ROW_FLAG_ERROR, ROW_FLAG_REDIRECT, ROW_FLAG_RETRY_MATCHED, ROW_FLAG_STEP_ABORT, ROW_FLAG_TRUNCATED } from './bruteStore.ts'
import { renderTemplate, toCrlf, splitKeywordLines, reconstructPacketBytes, latin1Text } from './bruteTemplate.ts'
import type { HttpBruteItemWire } from './bruteTypes.ts'
import { quickHash } from './bruteDiff.ts'

/**
 * 攻击上下文：攻击开始时**冻结**（中途改模板/载荷不影响已出结果的还原）。
 * 放在这里而不是组件里：导出与页签渲染共用，且 `.ts` 模块不能反向依赖 `.vue`。
 */
export interface AttackCtx {
    varNames: string[]
    /** 各变量的**最终**载荷（处理后） */
    payloads: string[][]
    /** 各变量的**原始**载荷（处理前，展示"原始→处理后"用） */
    rawPayloads: string[][]
    template: string
    urlEncode: boolean
    /**
     * 主请求是否为**二进制包**（2026-10-09）：`template` 是 latin1 字节透明文本、
     * `rawBytes` 是原始字节。重建该行请求时先按模板替换载荷、再落到原始字节上
     * （见 `reconstructPacketBytes`），且**不做 CRLF 归一化**。
     */
    binary?: boolean
    /** 主请求的原始字节（仅 `binary` 时有值；字节保真重建的基准） */
    rawBytes?: Uint8Array
    /**
     * 逐行请求文本（**仅导入结果时使用**：导入文件里每行都带自己的完整请求，
     * 没有模板可重建）。有值时 requestTextOf 直接取它。
     */
    requests?: string[]
    /**
     * 载荷是否按**行序重排**（导入结果专用）：
     * 现场爆破时 `store.vals[k]` 是"第 k 个变量的载荷下标"，要查 payloads[k][下标]；
     * 导入的文件里每行自带载荷文本，重排成"每个变量一列"（payloads[k][行]）后按**行号**取值。
     */
    perRow?: boolean
}

/** 该行各变量的**最终**载荷值（现场爆破按"变量下标"查表；导入结果按行号取列） */
export function payloadValuesOf(store: BruteResultStore, ctx: AttackCtx | null, i: number): string[] {
    if (!ctx) return []
    if (ctx.perRow) return ctx.payloads.map((col) => col[i] ?? '')
    return store.valsOf(i).map((v, k) => ctx.payloads[k]?.[v] ?? '')
}

/** 该行各变量的**原始**载荷值（同上，取 rawPayloads） */
export function payloadRawValuesOf(store: BruteResultStore, ctx: AttackCtx | null, i: number): string[] {
    if (!ctx) return []
    if (ctx.perRow) return (ctx.rawPayloads.length ? ctx.rawPayloads : ctx.payloads).map((col) => col[i] ?? '')
    return store.valsOf(i).map((v, k) => ctx.rawPayloads[k]?.[v] ?? '')
}

/** 该行的载荷展示文本（原始值 ≠ 最终值时显示 `原始→最终`，多变量用 ` | ` 连接） */
export function payloadTextOf(store: BruteResultStore, ctx: AttackCtx | null, i: number): string {
    if (!ctx) return ''
    const finals = payloadValuesOf(store, ctx, i)
    const raws = payloadRawValuesOf(store, ctx, i)
    return finals
        .map((fin, k) => {
            const raw = raws[k]
            return raw !== undefined && raw !== fin ? `${raw}→${fin}` : fin
        })
        .join(' | ')
}

/** 重建该行的请求报文（模板 + 载荷值；跟随过重定向的行这里仍是原始请求，与节点侧口径一致） */
export function requestTextOf(store: BruteResultStore, ctx: AttackCtx | null, i: number): string {
    if (!ctx) return ''
    // 导入结果：直接用文件里那一行的请求文本（没有模板可重建）
    if (ctx.requests && ctx.requests[i]) return ctx.requests[i]
    const vals = store.valsOf(i)
    const map: Record<string, string> = {}
    ctx.varNames.forEach((n, k) => { map[n] = ctx.payloads[k]?.[vals[k]] ?? '' })
    const { text } = renderTemplate(ctx.template, map, ctx.urlEncode)
    // 二进制包：替换后的文本落回**原始字节**（CRLF 逐字节保留），再以 latin1 文本返回
    // —— 返回值口径与「拦截数据包」的 rawBytes 一致，供 Hex 视图/重放/导出按字节消费。
    if (ctx.binary) {
        const bytes = reconstructPacketBytes(ctx.rawBytes || new Uint8Array(0), text)
        return latin1Text(bytes)
    }
    return toCrlf(text)
}

/** 还原该行的响应报文（整包 / 基线+补丁；失败行返回错误文案） */
export function responseTextOf(store: BruteResultStore, i: number): string {
    const text = store.renderResponse(i)
    if (!text) return store.errorOf(i)
    return text
}

/** 命中的关键字文本（节点回传的是**过滤后关键字列表**的下标） */
export function hitKeywordsOf(store: BruteResultStore, keywords: string, i: number): string {
    if (!store.hasHit(i)) return ''
    const list = splitKeywordLines(keywords)
    return store.hitsOf(i).map((k) => list[k] ?? String(k)).join(' | ')
}

/** 该行是否为失败行 */
export function isErrorRow(store: BruteResultStore, i: number): boolean {
    return (store.flagsOf(i) & ROW_FLAG_ERROR) !== 0
}

/** 行标志的短标记（CSV/JSONL 里给机器读，界面另有本地化文案） */
export function flagNamesOf(store: BruteResultStore, i: number): string[] {
    const f = store.flagsOf(i)
    const out: string[] = []
    if (f & ROW_FLAG_REDIRECT) out.push('redirect')
    if (f & ROW_FLAG_TRUNCATED) out.push('truncated')
    if (f & ROW_FLAG_RETRY_MATCHED) out.push('retryMatched')
    if (f & ROW_FLAG_STEP_ABORT) out.push('stepAbort')
    if (f & ROW_FLAG_ERROR) out.push('error')
    return out
}

/** 链式结果的每步摘要（单包行返回 []；3.506） */
export function stepStatsOf(store: BruteResultStore, i: number): StepStatLite[] {
    return store.stepsOf(i)
}

// ───────────────────────── 多步行查看 / URL 列（3.515） ─────────────────────────

/** 该行结果语义步骤（判定步）的下标：多步行 = Judge 标记步（缺省最后一步）；单步行 = -1 */
export function judgeStepIdxOf(store: BruteResultStore, i: number): number {
    const steps = store.stepsOf(i)
    if (!steps.length) return -1
    for (let k = 0; k < steps.length; k++) {
        if (steps[k].judge) return k
    }
    return steps.length - 1
}

/** 从请求报文首行提取 URL（`METHOD SP target SP HTTP/x` 的 target；去 fragment、截断） */
export function requestUrlTextOf(reqText: string, maxLen = 160): string {
    const s = String(reqText || '')
    const nl = s.indexOf('\n')
    const line = (nl >= 0 ? s.slice(0, nl) : s).replace(/^\s+/, '')
    const m = /^\S+\s+(\S+)/.exec(line)
    let url = m ? m[1] : line
    const hash = url.indexOf('#')
    if (hash >= 0) url = url.slice(0, hash)
    if (!url || url === '/') return url
    return url.length > maxLen ? url.slice(0, maxLen - 1) + '…' : url
}

/**
 * URL 列文本：多步行取**判定步**实际请求（节点随行回传的 Req，含提取变量已替换的真实值）；
 * 单步行取主模板重建请求的 URL。都取不到返回空。
 */
export function rowUrlOf(store: BruteResultStore, ctx: AttackCtx | null, i: number): string {
    const j = judgeStepIdxOf(store, i)
    if (j >= 0) {
        const req = store.stepsOf(i)[j].req
        if (req) return requestUrlTextOf(req)
    }
    return requestUrlTextOf(requestTextOf(store, ctx, i))
}

// ───────────────────────── 导出 ─────────────────────────

/** CSV 文件的换行与 BOM（用常量拼：源码里不出现裸转义序列） */
const CRLF = String.fromCharCode(13, 10)
const LF = String.fromCharCode(10)
const BOM = String.fromCharCode(0xfeff)

/** CSV 单次导出行数上限（约 1 亿字符量级，避免一次性构造把内存打满） */
export const CSV_MAX_ROWS = 1_000_000
/** 报文 JSONL 上限（每行含完整请求+响应，体积大得多） */
export const JSONL_MAX_ROWS = 100_000

/** RFC4180 字段转义：含 `,` `"` 换行时加引号并把 `"` 双写 */
export function csvField(v: unknown): string {
    const s = String(v ?? '')
    if (/[",\r\n]/.test(s)) return '"' + s.replace(/"/g, '""') + '"'
    return s
}

export const CSV_HEADER = [
    'index', 'payloads', 'finalValues', 'status', 'length', 'elapsedMs', 'retries', 'flags', 'hits', 'error',
]

export interface ExportResult {
    text: string
    rows: number
    truncated: boolean
}

/** 流式导出的分块大小（行）：一次 append 的峰值内存 ≈ 这个块的大小 */
export const EXPORT_CHUNK_ROWS = 50_000

/**
 * CSV 分块生成器：第一块带 UTF-8 BOM + 表头，之后每块 EXPORT_CHUNK_ROWS 行。
 * 界面落盘按块 append（百万行导出也不会把上亿字符一次性拼进内存）。
 */
export function* csvChunks(
    store: BruteResultStore,
    ctx: AttackCtx | null,
    keywords: string,
    rows: number[] | null,
    maxRows = CSV_MAX_ROWS,
    chunkRows = EXPORT_CHUNK_ROWS,
): Generator<{ text: string; rows: number }> {
    const total = rows ? rows.length : store.length
    const n = Math.min(total, maxRows)
    const step = Math.max(1, Math.trunc(chunkRows))
    if (n === 0) {
        yield { text: BOM + CSV_HEADER.join(',') + CRLF, rows: 0 }
        return
    }
    let k = 0
    let first = true
    while (k < n) {
        const start = k
        const end = Math.min(n, k + step)
        const buf: string[] = []
        if (first) {
            buf.push(BOM + CSV_HEADER.join(','))
            first = false
        }
        for (; k < end; k++) {
            const i = rows ? rows[k] : k
            const vals = ctx ? payloadRawValuesOf(store, ctx, i) : []
            const finalVals = ctx ? payloadValuesOf(store, ctx, i) : []
            buf.push([
                i + 1,
                vals.join(' | '),
                finalVals.join(' | '),
                isErrorRow(store, i) ? 'ERR' : store.statusOf(i),
                store.lengthOf(i),
                store.timeOf(i),
                store.retriesOf(i),
                flagNamesOf(store, i).join(' '),
                hitKeywordsOf(store, keywords, i),
                store.errorOf(i),
            ].map(csvField).join(','))
        }
        yield { text: buf.join(CRLF) + CRLF, rows: end - start }
    }
}

/** 报文 JSONL 分块生成器（每块 EXPORT_CHUNK_ROWS 行；含完整请求与响应文本） */
export function* jsonlChunks(
    store: BruteResultStore,
    ctx: AttackCtx | null,
    keywords: string,
    rows: number[] | null,
    maxRows = JSONL_MAX_ROWS,
    chunkRows = EXPORT_CHUNK_ROWS,
): Generator<{ text: string; rows: number }> {
    const total = rows ? rows.length : store.length
    const n = Math.min(total, maxRows)
    const step = Math.max(1, Math.trunc(chunkRows))
    let k = 0
    while (k < n) {
        const start = k
        const end = Math.min(n, k + step)
        const buf: string[] = []
        for (; k < end; k++) {
            const i = rows ? rows[k] : k
            buf.push(JSON.stringify({
                index: i + 1,
                payloads: ctx ? payloadRawValuesOf(store, ctx, i) : [],
                finalValues: ctx ? payloadValuesOf(store, ctx, i) : [],
                status: isErrorRow(store, i) ? 0 : store.statusOf(i),
                length: store.lengthOf(i),
                elapsedMs: store.timeOf(i),
                retries: store.retriesOf(i),
                flags: flagNamesOf(store, i),
                hits: hitKeywordsOf(store, keywords, i),
                error: store.errorOf(i),
                request: requestTextOf(store, ctx, i),
                response: responseTextOf(store, i),
            }))
        }
        yield { text: buf.join(LF) + LF, rows: end - start }
    }
}

/** 把分块收集成整串（小数据与单测用；界面落盘请用 chunks 流式追加） */
function collect(
    gen: Generator<{ text: string; rows: number }>,
    total: number,
    maxRows: number,
): ExportResult {
    let text = ''
    let rows = 0
    for (const c of gen) {
        text += c.text
        rows += c.rows
    }
    return { text, rows, truncated: total > maxRows }
}

/**
 * 导出 CSV 整串（**带 UTF-8 BOM**，否则 Excel 打开中文是乱码）。
 * 界面走 csvChunks 分块追加，这里保留整串形态给单测与"先看再存"的场景。
 */
export function buildCsv(
    store: BruteResultStore,
    ctx: AttackCtx | null,
    keywords: string,
    rows: number[] | null,
    maxRows = CSV_MAX_ROWS,
): ExportResult {
    const total = rows ? rows.length : store.length
    return collect(csvChunks(store, ctx, keywords, rows, maxRows), total, maxRows)
}

/** 导出报文 JSONL 整串（点行还原的那一套：请求重建 + 响应还原） */
export function buildJsonl(
    store: BruteResultStore,
    ctx: AttackCtx | null,
    keywords: string,
    rows: number[] | null,
    maxRows = JSONL_MAX_ROWS,
): ExportResult {
    const total = rows ? rows.length : store.length
    return collect(jsonlChunks(store, ctx, keywords, rows, maxRows), total, maxRows)
}

/** 导出文件名（时间戳，避免覆盖） */
export function exportFileName(prefix: string, ext: string, at: Date = new Date()): string {
    const p = (n: number) => String(n).padStart(2, '0')
    const stamp = `${at.getFullYear()}${p(at.getMonth() + 1)}${p(at.getDate())}_${p(at.getHours())}${p(at.getMinutes())}${p(at.getSeconds())}`
    return `${prefix}_${stamp}.${ext}`
}

// ───────────────────────── 导入结果（JSONL 回看） ─────────────────────────

/** 导入时的行数上限（防止把一个超大文件灌进内存） */
export const IMPORT_MAX_ROWS = 1_000_000

export interface ImportResult {
    rows: number
    skipped: number
    /** 文件里出现过的变量名（按首行 payloads 的长度推断不出名字，这里取出现顺序的下标） */
    varCount: number
}

/**
 * 导入「导出报文 JSONL」生成的文本，重建结果行。
 *
 * 为什么要过 PacketEncoder：文件里每行都带**完整响应报文**（导出时就是这么写的），
 * 直接逐行整包入列式存储会立刻吃掉几百 MB；先经同一套"基线 + 补丁"编码，
 * 同形状的响应只留一份 —— 导入后与现场爆破的结果在存储形状上完全一致
 * （同样支持虚表、筛选、排序、再导出）。
 *
 * 同时重建攻击上下文（变量名用导出文件里的下标占位 v1/v2…，模板取不到，
 * 因此导入的结果**不重建请求包**，只还原响应报文——导出文件里本来就带完整请求文本，
 * 这里把它一并作为"该行的请求文本"存进固定数组，供点击时显示）。
 */
export function importJsonl(
    text: string,
    store: BruteResultStore,
    maxRows = IMPORT_MAX_ROWS,
): { result: ImportResult; requests: string[]; keywords: string; cols: string[][] } {
    const enc = new PacketEncoder(store)
    const line = String(text || '')
    const parts = line.split(String.fromCharCode(10))
    let rows = 0
    let skipped = 0
    let varCount = 0
    const requests: string[] = []
    const hitList: string[] = []
    /** 逐行载荷：先按行收集，最后按"每个变量一列"重排（配合 vals=0,1,2… 的下标语义） */
    const rowsPayloads: string[][] = []

    for (const raw of parts) {
        const s = raw.trim()
        if (!s) continue
        if (rows >= maxRows) { skipped++; continue }
        let obj: any
        try {
            obj = JSON.parse(s)
        } catch {
            skipped++
            continue
        }
        if (!obj || typeof obj !== 'object') { skipped++; continue }
        const payloads: string[] = Array.isArray(obj.payloads) ? obj.payloads.map(String) : []
        varCount = Math.max(varCount, payloads.length)
        const response: string = typeof obj.response === 'string' ? obj.response : (typeof obj.error === 'string' ? obj.error : '')
        const e = enc.encode(response)
        // 命中关键字：导出文件里存的是**文本**，这里按"每个不同文本占一个槽位"回填下标，
        // 于是导入后 hitKeywordsOf(...) 仍能显示回原文（同一文本只占一个槽位，也顺带省内存）
        const hitsText = (typeof obj.hits === 'string' ? obj.hits : '').trim()
        const usableHit = hitsText.length > 0 && !hitsText.startsWith('#')
        let hitIndex = -1
        if (usableHit) {
            let at = hitList.indexOf(hitsText)
            if (at < 0) { hitList.push(hitsText); at = hitList.length - 1 }
            hitIndex = at
        }
        store.push({
            index: rows + 1,
            // 导入行的载荷由 ctx.perRow（按行号取列）解析，这里的下标不再承担含义
            vals: payloads.map(() => 0),
            status: Number(obj.status) || 0,
            length: Number(obj.length) || response.length,
            timeMs: Number(obj.elapsedMs) || 0,
            retries: Number(obj.retries) || 0,
            flags: importFlags(obj),
            baseId: e.baseId,
            packet: e.packet,
            err: typeof obj.error === 'string' ? obj.error : '',
            hits: hitIndex >= 0 ? [hitIndex] : [],
        })
        requests.push(typeof obj.request === 'string' ? obj.request : '')
        rowsPayloads.push(payloads)
        rows++
    }
    const cols: string[][] = Array.from({ length: Math.max(1, varCount) }, () => new Array(rows).fill(''))
    for (let r = 0; r < rows; r++) {
        const payloads = rowsPayloads[r] || []
        for (let k = 0; k < cols.length; k++) cols[k][r] = payloads[k] ?? ''
    }
    return {
        result: { rows, skipped, varCount },
        requests,
        cols,
        // 槽位表拼成"关键字列表"文本：hitKeywordsOf 按下标取回原文（splitKeywordLines 会滤掉空行/注释行，
        // 所以上面只把可用文本放进槽位）
        keywords: hitList.join(String.fromCharCode(10)),
    }
}

/** 导入行的标志位：把导出文件里的 flags 短标记还原成枚举（不认识的忽略） */
function importFlags(obj: any): number {
    const list: string[] = Array.isArray(obj.flags) ? obj.flags.map(String) : []
    let f = 0
    if (list.includes('redirect')) f |= ROW_FLAG_REDIRECT
    if (list.includes('truncated')) f |= ROW_FLAG_TRUNCATED
    if (list.includes('retryMatched')) f |= ROW_FLAG_RETRY_MATCHED
    if (list.includes('error') || (typeof obj.error === 'string' && obj.error)) f |= ROW_FLAG_ERROR
    return f
}

// ───────────────────────── 线格式 → 列式存储 ─────────────────────────

/**
 * 把节点推回的一批结果落库（`httpBrute-push` 的 Items）。
 *
 * 抽成纯函数的原因：这是**线协议进入 GUI 的唯一入口**，字段一旦两端不一致就会静默出错
 * （比如结束帧计数清零那种）。放在这里就能用 Go 生成的样例文件做契约测试
 * （见 tests/bruteWire.test.ts）。
 *
 * @returns 实际落库的行数（达到存储上限时少于 items.length）
 */
export function applyWireItems(store: BruteResultStore, items: HttpBruteItemWire[]): number {
    let n = 0
    for (const it of items) {
        // 自带整包的行：先按节点给的 id 登记基线，本行再引用它（渲染即基线原文）
        if (it.BaseID >= 0 && it.Full) store.putBaseAt(it.BaseID, it.Full)
        let flags = it.Flags | 0
        if (it.Err) flags |= ROW_FLAG_ERROR
        // 失败行（既没整包也没补丁）**不得继承基线**：否则会被当成"与基线一致"，
        // 响应栏显示的是第一条成功响应（节点侧已把这类行的 BaseID 标成 -1，
        // 这里再兜一层，兼容旧节点/手工构造的帧）
        const noResponse = !!it.Err && !it.Full && !it.Patch
        if (store.push({
            index: it.Idx + 1,
            vals: it.Vals || [],
            status: it.Status | 0,
            length: it.Length | 0,
            timeMs: it.TimeMs | 0,
            retries: it.Retries | 0,
            flags,
            baseId: noResponse ? -1 : (it.BaseID | 0),
            packet: it.Full ? '' : (it.Patch || ''),
            err: it.Err || '',
            hits: it.Hits || [],
            // 链式步骤摘要（与下发 Steps 同序；单包模式节点不回传该字段）。
            // 3.515 起每步带实际报文/提取值（judge/req/resp/extracts），供结果页签逐步翻看
            steps: (it.Steps || []).map((s) => ({
                status: s.Status | 0,
                length: s.Length | 0,
                timeMs: s.TimeMs | 0,
                err: s.Err || '',
                judge: !!s.Judge,
                req: s.Req || '',
                resp: s.Resp || '',
                extracts: s.Extracts,
            })),
        })) n++
    }
    return n
}

// ───────────────────────── 结果统计 / 按响应形状去重 ─────────────────────────

/**
 * 一行响应的「形状」指纹：**基线 id + 补丁文本的哈希**。
 *
 * 为什么用补丁而不是整包：补丁本身就代表"与基线相比变了什么"，相同补丁 = 完全同形状的响应
 * （空补丁 = 与基线一字不差）。这样分组既快又准，而且天然把"同一页面只差几个数字"的行归成一类；
 * 顺带把补丁文本按内容驻留过的优势用上（哈希一个短串即可）。
 */
export function shapeKeyOf(store: BruteResultStore, i: number): string {
    const packet = store.packetOf(i)
    const bid = store.baseIdOf(i)
    if (bid < 0) {
        // 自带整包的行：直接按内容哈希（这类行本来就互不相同）
        return 'f:' + quickHash(packet)
    }
    return 'b' + bid + ':' + quickHash(packet)
}

export interface StatBucket {
    /** 分组键（状态码 / 长度 / 形状指纹） */
    key: string
    /** 展示用标签 */
    label: string
    count: number
}

export interface BruteStats {
    total: number
    /** 状态码分布（含 `ERR` 一档） */
    status: StatBucket[]
    /** 响应长度分布（Top N） */
    length: StatBucket[]
    /** 响应形状分布（Top N，按行数降序） */
    shape: StatBucket[]
    /** 耗时统计（毫秒） */
    time: { avg: number; max: number; min: number }
    /** 命中关键字的行数 */
    hitRows: number
    /** 响应形状种类数 */
    shapeKinds: number
}

/**
 * 统计当前结果（**按需调用**：O(行数) 单遍扫列，形状分组需读补丁文本，
 * 百万行量级约 1 秒 —— 界面在调用前先画出"统计中"）。
 * @param rows 只统计这些行（当前筛选视图）；null = 全部
 */
export function computeStats(
    store: BruteResultStore,
    rows: number[] | Int32Array | null,
    topN = 10,
): BruteStats {
    const n = rows ? rows.length : store.length
    const statusMap = new Map<string, number>()
    const lengthMap = new Map<number, number>()
    const shapeMap = new Map<string, number>()
    let hitRows = 0
    let sum = 0
    let max = 0
    let min = Number.MAX_SAFE_INTEGER

    for (let k = 0; k < n; k++) {
        const i = rows ? rows[k] : k
        const isErr = isErrorRow(store, i)
        const sKey = isErr ? 'ERR' : String(store.statusOf(i))
        statusMap.set(sKey, (statusMap.get(sKey) || 0) + 1)

        const len = store.lengthOf(i)
        lengthMap.set(len, (lengthMap.get(len) || 0) + 1)

        const shape = shapeKeyOf(store, i)
        shapeMap.set(shape, (shapeMap.get(shape) || 0) + 1)

        if (store.hasHit(i)) hitRows++
        const t = store.timeOf(i)
        sum += t
        if (t > max) max = t
        if (t < min) min = t
    }

    const top = (map: Map<string, number>): StatBucket[] =>
        Array.from(map.entries())
            .sort((a, b) => b[1] - a[1])
            .slice(0, topN)
            .map(([key, count]) => ({ key, label: key, count }))

    const status = top(statusMap).sort((a, b) => {
        // 状态码按数值排（ERR 垫底），同值再按行数
        if (a.key === 'ERR') return 1
        if (b.key === 'ERR') return -1
        return Number(a.key) - Number(b.key)
    })

    const shape = top(shapeMap)
    return {
        total: n,
        status,
        length: top(mapToStr(lengthMap)),
        shape,
        time: { avg: n > 0 ? Math.round(sum / n) : 0, max: n > 0 ? max : 0, min: n > 0 ? (min === Number.MAX_SAFE_INTEGER ? 0 : min) : 0 },
        hitRows,
        shapeKinds: shapeMap.size,
    }
}

/** 数字键的 Map → 字符串键（统一 top() 的入参类型） */
function mapToStr(map: Map<number, number>): Map<string, number> {
    const out = new Map<string, number>()
    for (const [k, v] of map) out.set(String(k), v)
    return out
}

/**
 * 按响应形状去重：每种形状只保留**第一行**（配合"导出时每种响应只导一行"）。
 * @param rows 去重范围（当前筛选视图）；null = 全部
 */
export function dedupeByShape(store: BruteResultStore, rows: number[] | Int32Array | null): number[] {
    const n = rows ? rows.length : store.length
    const seen = new Set<string>()
    const out: number[] = []
    for (let k = 0; k < n; k++) {
        const i = rows ? rows[k] : k
        const key = shapeKeyOf(store, i)
        if (seen.has(key)) continue
        seen.add(key)
        out.push(i)
    }
    return out
}
