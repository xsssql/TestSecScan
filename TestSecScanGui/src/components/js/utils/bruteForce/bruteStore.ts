/**
 * bruteForce/bruteStore.ts —— 爆破结果的列式紧凑存储（2026-10-05 新增）
 *
 * 目标：结果列表要能撑到**百万甚至千万行**，而 JS 里每行一个对象（几十个字段 + 几个字符串）
 * 走不到十万行就会把渲染进程吃满。因此这里按列存：
 *   · 数值列走**类型化数组**（status/length/time/retries/flags/baseId/池偏移/载荷下标），
 *     每行约 46 字节 + 4×变量数 字节；
 *   · 文本（响应补丁/错误文案）进**分段字符串池**，只存 (段号, 偏移, 长度)；
 *     补丁文本按内容**驻留**（intern）—— 大量"与基线完全一致"的空补丁只占一份；
 *   · 基线整包单独存（差异算法见 bruteDiff.ts），行里只记 baseId + 补丁。
 *
 * 容量与兜底（都是硬上限，超出即"只统计不存储"，进度条不受影响）：
 *   · maxRows     行数上限（默认 200 万，可调）；
 *   · maxPoolChars 文本池上限（默认 2 亿字符 ≈ 400MB UTF-16）；
 *   · maxBaseChars 基线包总量上限（默认 6400 万字符）。
 *
 * 纯逻辑层（无 Vue / 无 Electron），单测见 tests/bruteStore.test.ts。
 */
import { applyPatchText, encodePacket, quickHash, truncatePacket, PACKET_KEEP_MAX } from './bruteDiff.ts'

/** 行标志位（与 Go 侧 scanFun/HttpBrute.go 的 bruteFlag* 对齐） */
export const ROW_FLAG_REDIRECT = 1        // 请求跟随过重定向
export const ROW_FLAG_TRUNCATED = 2       // 响应被截断（超长）
export const ROW_FLAG_RETRY_MATCHED = 4   // 命中"负载均衡"重试条件
export const ROW_FLAG_ERROR = 8           // 本条失败（网络错误/超时）
export const ROW_FLAG_STEP_ABORT = 16     // 步骤链中止（StopIfNot 未命中；3.506，与 Go bruteFlagStepAbort 同位）
export const ROW_FLAG_DNSLOG = 32         // DNSLog 载荷被目标解析过（v 前缀 oracle 校验命中；3.534，与 Go bruteFlagDnslog 同位）

/** 链式结果里一步的摘要（与线协议 HttpBruteStepStatWire 同形；3.506；3.515 加本步报文） */
export interface StepStatLite {
    status: number
    length: number
    timeMs: number
    err: string
    /** 本步是判定步（缺省最后一步） */
    judge?: boolean
    /** 本步实际发送的请求 / 收到的响应（3.515 起多步行带；引用共享，不做文本池化） */
    req?: string
    resp?: string
    /** 本步提取变量（键 = $步号.名字） */
    extracts?: Record<string, string>
}

/** 一条待入列的结果（存储层只认这个形状，节点回包与本地引擎都往这里灌） */
export interface CompactRow {
    /** 序号（1 起） */
    index: number
    /** 各变量载荷下标（长度 = 变量数） */
    vals: number[]
    status: number
    /** 响应文本长度（字符数） */
    length: number
    timeMs: number
    retries: number
    flags: number
    /** -1 = packet 字段是整包；>= 0 = packet 是相对该基线的补丁 */
    baseId: number
    packet: string
    err: string
    /** 命中的关键字下标 */
    hits: number[]
    /** 链式步骤摘要（与下发的 Steps 同长度同序；单包行省略，3.506） */
    steps?: StepStatLite[]
}

export interface StoreOptions {
    maxRows?: number
    maxPoolChars?: number
    maxBaseChars?: number
    /** 变量个数（载荷下标列的步长），构造后不可变 */
    varCount: number
}

/** 文本池分段大小（单个 JS 字符串过大时切片/拼接都会变慢，按段滚） */
const SEGMENT_CHARS = 1 << 26 // 64M 字符/段
/** 补丁驻留表上限（超过就不再新增驻留项，避免驻留表自己吃内存） */
const INTERN_MAX = 200000

export class BruteResultStore {
    readonly varCount: number
    private readonly maxRows: number
    private readonly maxPoolChars: number
    private readonly maxBaseChars: number

    private capacity = 0
    private count = 0

    // ── 数值列 ──
    private colStatus = new Int32Array(0)
    private colLength = new Uint32Array(0)
    private colTimeMs = new Uint32Array(0)
    private colRetries = new Uint8Array(0)
    private colFlags = new Uint8Array(0)
    private colBaseId = new Int32Array(0)
    private colResOff = new Int32Array(0)
    private colResSeg = new Int32Array(0)
    private colResLen = new Int32Array(0)
    private colErrSeg = new Int32Array(0)
    private colErrOff = new Int32Array(0)
    private colErrLen = new Int32Array(0)
    private colHitsOff = new Int32Array(0)
    private colHitsLen = new Int32Array(0)
    private colVals = new Int32Array(0)

    // ── 文本池 ──
    private segments: string[] = ['']
    private poolChars = 0

    // ── 基线包与驻留表 ──
    /** 基线整包：索引即 baseId */
    bases: string[] = []
    private baseChars = 0
    /** 驻留表：补丁文本 → (seg,off,len)（"与基线一致"的空串天然只占一份） */
    private intern = new Map<string, { seg: number; off: number; len: number }>()

    // ── 命中关键字（字节池，存关键字下标） ──
    private hitBytes = new Uint8Array(0)
    private hitUsed = 0

    // ── 链式步骤摘要侧表（3.506）：单包行是 null，链式行按 Steps 同序存数组引用 ──
    private stepStats: (StepStatLite[] | null)[] = []
    /** 各行步骤报文（req+resp）的字符总量（3.515；内存估算用，随行累加） */
    private stepPktChars = 0

    /** 因超上限被丢弃的行数（进度条照常统计，只是不存内容） */
    droppedRows = 0
    /** 文本池是否已满（界面据此提示"结果已达存储上限"） */
    poolFull = false

    constructor(opts: StoreOptions) {
        this.varCount = Math.max(1, Math.trunc(opts.varCount || 1))
        this.maxRows = Math.max(1, Math.trunc(opts.maxRows || 2_000_000))
        this.maxPoolChars = Math.max(1 << 20, Math.trunc(opts.maxPoolChars || 200_000_000))
        this.maxBaseChars = Math.max(1 << 16, Math.trunc(opts.maxBaseChars || 64_000_000))
        this.grow(1 << 12)
    }

    get length(): number {
        return this.count
    }

    get capacityRows(): number {
        return this.capacity
    }

    // ───────────────────────── 写入 ─────────────────────────

    /** 追加一行；返回 false 表示已达上限被丢弃（调用方不必当成错误） */
    push(row: CompactRow): boolean {
        if (this.count >= this.maxRows) {
            this.droppedRows++
            return false
        }
        if (this.poolFull) {
            this.droppedRows++
            return false
        }
        if (this.count >= this.capacity) {
            this.grow(Math.min(this.maxRows, this.capacity * 2))
        }

        const i = this.count
        this.colStatus[i] = row.status | 0
        this.colLength[i] = Math.max(0, Math.min(0xffffffff, Math.trunc(row.length || 0))) >>> 0
        this.colTimeMs[i] = Math.max(0, Math.min(0xffffffff, Math.trunc(row.timeMs || 0))) >>> 0
        this.colRetries[i] = Math.max(0, Math.min(255, Math.trunc(row.retries || 0)))
        this.colFlags[i] = Math.max(0, Math.min(255, Math.trunc(row.flags || 0)))
        this.colBaseId[i] = row.baseId | 0

        const ref = this.putText(row.packet || '', true)
        this.colResSeg[i] = ref.seg
        this.colResOff[i] = ref.off
        this.colResLen[i] = ref.len

        const eref = this.putText(row.err || '', true)
        this.colErrSeg[i] = eref.seg
        this.colErrOff[i] = eref.off
        this.colErrLen[i] = eref.len

        const h = this.putHits(row.hits)
        this.colHitsOff[i] = h.off
        this.colHitsLen[i] = h.len

        const base = i * this.varCount
        for (let v = 0; v < this.varCount; v++) this.colVals[base + v] = (row.vals[v] ?? 0) | 0

        this.stepStats[i] = row.steps && row.steps.length ? row.steps : null
        if (this.stepStats[i]) {
            for (const st of this.stepStats[i]!) {
                this.stepPktChars += (st.req ? st.req.length : 0) + (st.resp ? st.resp.length : 0)
            }
        }

        this.count = i + 1
        return true
    }

    /** 登记一个基线整包，返回 baseId */
    registerBase(text: string): number {
        const t = truncatePacket(text)
        if (this.baseChars + t.length > this.maxBaseChars) {
            // 基线预算用尽：返回 -1，调用方改为整包直存（不登记基线）
            return -1
        }
        this.bases.push(t)
        this.baseChars += t.length
        return this.bases.length - 1
    }

    /**
     * 按**节点给定的 id** 登记基线（节点回包里的 Full 携带某个基线全文时用）。
     * 节点的 baseId 递增分配，这里按 id 落位，保证两侧索引一致。
     */
    putBaseAt(id: number, text: string): void {
        if (id < 0) return
        const t = truncatePacket(text)
        while (this.bases.length <= id) this.bases.push('')
        const prev = this.bases[id]
        if (prev === t) return
        this.bases[id] = t
        this.baseChars += t.length - (prev ? prev.length : 0)
    }

    /** 直接读取某个基线（渲染/排障用） */
    baseAt(id: number): string {
        return this.bases[id] ?? ''
    }

    // ───────────────────────── 读取 ─────────────────────────

    indexOf(i: number): number {
        return i + 1
    }

    statusOf(i: number): number {
        return this.colStatus[i]
    }

    lengthOf(i: number): number {
        return this.colLength[i]
    }

    timeOf(i: number): number {
        return this.colTimeMs[i]
    }

    retriesOf(i: number): number {
        return this.colRetries[i]
    }

    flagsOf(i: number): number {
        return this.colFlags[i]
    }

    /** 是否命中关键字（只看有没有，不取值，过滤时最快） */
    hasHit(i: number): boolean {
        return this.colHitsLen[i] > 0
    }

    /** 第 i 行是否命中**下标为 kwIdx 的关键字**（3.503 结果表勾选列用；避免每格生成数组） */
    hasHitAt(i: number, kwIdx: number): boolean {
        const len = this.colHitsLen[i]
        for (let k = 0; k < len; k++) {
            if (this.hitBytes[this.colHitsOff[i] + k] === kwIdx) return true
        }
        return false
    }

    errorOf(i: number): string {
        return this.errAt(i)
    }

    /** 命中关键字下标 */
    hitsOf(i: number): number[] {
        const len = this.colHitsLen[i]
        if (len <= 0) return []
        const out: number[] = new Array(len)
        for (let k = 0; k < len; k++) out[k] = this.hitBytes[this.colHitsOff[i] + k]
        return out
    }

    /** 载荷下标（不复制：调用方按 stride=varCount 读） */
    valsOf(i: number): number[] {
        const base = i * this.varCount
        const out: number[] = new Array(this.varCount)
        for (let v = 0; v < this.varCount; v++) out[v] = this.colVals[base + v]
        return out
    }

    /** 链式步骤摘要（单包行返回 []；3.506） */
    stepsOf(i: number): StepStatLite[] {
        return this.stepStats[i] || []
    }

    /** 原始补丁/整包文本（baseId<0 时是整包） */
    packetOf(i: number): string {
        return this.readText(this.colResSeg[i], this.colResOff[i], this.colResLen[i])
    }

    baseIdOf(i: number): number {
        return this.colBaseId[i]
    }

    /** 还原完整响应报文（点击某行时才调用 —— "点击时立即渲染"） */
    renderResponse(i: number): string {
        const patch = this.packetOf(i)
        const bid = this.colBaseId[i]
        if (bid < 0) return patch
        const base = this.bases[bid] ?? ''
        if (!patch) return base
        return applyPatchText(base, patch)
    }

    clear(): void {
        this.count = 0
        this.droppedRows = 0
        this.poolFull = false
        this.segments = ['']
        this.poolChars = 0
        this.bases = []
        this.baseChars = 0
        this.intern.clear()
        this.hitUsed = 0
        this.stepStats = []
        this.stepPktChars = 0
    }

    /** 内存估算（字节；界面显示用） */
    estimateBytes(): number {
        const numeric = this.capacity * (4 * 8 + 4 + this.varCount * 4)
        return numeric + this.poolChars * 2 + this.baseChars * 2 + this.hitBytes.length + this.stepPktChars * 2
    }

    // ───────────────────────── 内部：扩容与文本池 ─────────────────────────

    private grow(next: number): void {
        const cap = Math.max(next, this.capacity + 1)
        this.colStatus = growInt32(this.colStatus, cap)
        this.colLength = growUint32(this.colLength, cap)
        this.colTimeMs = growUint32(this.colTimeMs, cap)
        this.colRetries = growUint8(this.colRetries, cap)
        this.colFlags = growUint8(this.colFlags, cap)
        this.colBaseId = growInt32(this.colBaseId, cap)
        this.colResOff = growInt32(this.colResOff, cap)
        this.colResSeg = growInt32(this.colResSeg, cap)
        this.colResLen = growInt32(this.colResLen, cap)
        this.colErrSeg = growInt32(this.colErrSeg, cap)
        this.colErrOff = growInt32(this.colErrOff, cap)
        this.colErrLen = growInt32(this.colErrLen, cap)
        this.colHitsOff = growInt32(this.colHitsOff, cap)
        this.colHitsLen = growInt32(this.colHitsLen, cap)
        this.colVals = growInt32(this.colVals, cap * this.varCount)
        this.capacity = cap
    }

    /** 写入文本池；intern=true 时按内容驻留（空串天然只有一份） */
    private putText(text: string, intern: boolean): { seg: number; off: number; len: number } {
        const s = text || ''
        if (intern) {
            const hit = this.intern.get(s)
            if (hit) return hit
        }
        if (this.poolChars + s.length > this.maxPoolChars) {
            this.poolFull = true
            return { seg: 0, off: 0, len: 0 }
        }
        let segIdx = this.segments.length - 1
        if (this.segments[segIdx].length + s.length > SEGMENT_CHARS) {
            this.segments.push('')
            segIdx++
        }
        const off = this.segments[segIdx].length
        this.segments[segIdx] += s
        this.poolChars += s.length
        const ref = { seg: segIdx, off, len: s.length }
        if (intern && this.intern.size < INTERN_MAX && s.length > 0) this.intern.set(s, ref)
        return ref
    }

    private readText(seg: number, off: number, len: number): string {
        if (len <= 0) return ''
        const s = this.segments[seg] ?? ''
        return s.slice(off, off + len)
    }

    private putHits(hits: number[]): { off: number; len: number } {
        const n = hits ? Math.min(hits.length, 255) : 0
        if (n === 0) return { off: 0, len: 0 }
        if (this.hitUsed + n > this.hitBytes.length) {
            const next = new Uint8Array(Math.max(1024, this.hitBytes.length * 2))
            next.set(this.hitBytes)
            this.hitBytes = next
        }
        const off = this.hitUsed
        for (let k = 0; k < n; k++) this.hitBytes[off + k] = Math.max(0, Math.min(255, hits[k] | 0))
        this.hitUsed += n
        return { off, len: n }
    }

    /** 读取某行的错误文案 */
    private errAt(i: number): string {
        const len = this.colErrLen[i]
        return len <= 0 ? '' : this.readText(this.colErrSeg[i], this.colErrOff[i], len)
    }
}

// ───────────────────────── 类型化数组扩容器 ─────────────────────────

function growInt32(src: Int32Array, cap: number): Int32Array {
    const next = new Int32Array(cap)
    next.set(src)
    return next
}

function growUint32(src: Uint32Array, cap: number): Uint32Array {
    const next = new Uint32Array(cap)
    next.set(src)
    return next
}

function growUint8(src: Uint8Array, cap: number): Uint8Array {
    const next = new Uint8Array(cap)
    next.set(src)
    return next
}

// ───────────────────────── 本地模式的报文编码器 ─────────────────────────

/** 基线数量/字符预算（与 Go 侧 bruteMaxBases / bruteMaxBaseChars 保持一致） */
const LOCAL_MAX_BASES = 32
const LOCAL_MAX_BASE_CHARS = 8 << 20

/**
 * PacketEncoder —— 本地直发模式下的「基线 + 补丁」编码器。
 *
 * 与节点侧 scanFun/HttpBrute.go 的 encodePacket 策略逐条对齐：
 *   ① 第一条成功响应登记为基线 0；
 *   ② 与基线相似（保留率 ≥ 阈值）→ 补丁；
 *   ③ 差异过大但内容与某个已见整包一致（哈希命中）→ 引用该基线、空补丁；
 *   ④ 新形状 → 登记为新基线（预算内）并整包存储；预算用尽 → 本条自带整包（baseId=-1）。
 */
export class PacketEncoder {
    private baseText = ''
    private baseReady = false
    private hashes = new Map<string, number>()
    private baseChars = 0
    private baseCount = 0

    // 注意：不能用 TS「参数属性」写法（constructor(private x)）——
    // 那不是可擦除语法，`node --experimental-strip-types` 直接报错，纯逻辑层就跑不了单测。
    private store: BruteResultStore
    private maxPacketChars: number

    constructor(store: BruteResultStore, maxPacketChars = PACKET_KEEP_MAX) {
        this.store = store
        this.maxPacketChars = maxPacketChars
    }

    reset(): void {
        this.baseText = ''
        this.baseReady = false
        this.hashes.clear()
        this.baseChars = 0
        this.baseCount = 0
    }

    /** 编码一条响应 → { baseId, packet }（packet 为空串表示"与 baseId 完全一致"） */
    encode(responseText: string): { baseId: number; packet: string } {
        const text = truncatePacket(responseText ?? '', this.maxPacketChars)
        if (!this.baseReady) {
            this.baseText = text
            this.baseReady = true
            this.hashes.set(quickHash(text), 0)
            this.baseCount = 1
            this.baseChars = text.length
            this.store.putBaseAt(0, text)
            return { baseId: 0, packet: '' }
        }

        const enc = encodePacket(this.baseText, text)
        if (!enc.full) return { baseId: 0, packet: enc.patch }

        const fullText = enc.fullText
        const h = quickHash(fullText)
        const known = this.hashes.get(h)
        if (known !== undefined) return { baseId: known, packet: '' }

        if (this.baseCount < LOCAL_MAX_BASES && this.baseChars + fullText.length <= LOCAL_MAX_BASE_CHARS) {
            const id = this.baseCount
            this.baseCount++
            this.baseChars += fullText.length
            this.hashes.set(h, id)
            this.store.putBaseAt(id, fullText)
            return { baseId: id, packet: '' }
        }
        // 预算用尽：本条自带整包，不登记基线
        return { baseId: -1, packet: fullText }
    }
}
