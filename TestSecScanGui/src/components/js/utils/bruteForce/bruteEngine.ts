/**
 * bruteForce/bruteEngine.ts —— 爆破引擎（组合展开 + 线程池 + 重试/重定向/延时）（2026-10-05 新增）
 *
 * 纯逻辑层：**不直接发网络请求**，发送能力由调用方以 `send()` 注入（组件里接 TCP/Electron，
 * 单测里接假发送器）。这样引擎的并发、重试、重定向、进度统计都能被单测钉住。
 *
 * 参数语义（对齐界面上的"其他设置/基础设置/负载均衡设置"）：
 *   threads         并发线程数（同时最多 N 个在途请求）
 *   retryCount      网络错误时重试次数；"负载均衡"命中（状态码/响应字符）时上限跟随它，
 *                   但至少 1 次（见 BALANCE_MIN_RETRIES：默认 0 会让该功能看起来是坏的）
 *   retryPauseMs    重试前暂停
 *   delayMs         每次请求延时（同一线程相邻两次请求之间）
 *   followRedirect  自动重定向到新页面（跟随 3xx Location，最多 MAX_REDIRECTS 跳）
 *   retryStatusCodes / retryBodyKeywords  命中即"重新请求"（`|` 分隔）
 */
import {
    MAX_ATTACK_TOTAL,
    MAX_REDIRECTS,
    type AttackMode,
    type BruteProgress,
    type BruteResult,
    type BruteSettings,
    type BruteKeywordItem,
} from './bruteTypes.ts'
import { bodyNeedsRetry, itemsToKeywordText, keywordTextToItems, matchKeywordItems, statusNeedsRetry } from './bruteTemplate.ts'
import { balanceRetryLimit } from './bruteTypes.ts'

// ───────────────────────── 组合展开 ─────────────────────────

export interface AttackPlan {
    /** 变量名（顺序与 sourceSizes 对应） */
    varNames: string[]
    /** 每个变量的载荷条数 */
    sourceSizes: number[]
    mode: AttackMode
    total: number
    error: string
}

/**
 * 生成攻击计划。
 * clusterBomb（笛卡尔积）：total = ∏ size，第 i 组按混合进制展开；
 * pitchfork（齐步）：total = max(size)，各变量取同一序号，短集合用**最后一个值**补齐。
 */
export function buildPlan(
    varNames: string[],
    sourceSizes: number[],
    mode: AttackMode,
    /** 组合总数上限。默认 MAX_ATTACK_TOTAL；界面把"结果保留上限"传进来，
     *  这样"千万行结果"的规模才真正跑得起来（原来固定 50 万会把百万级请求直接拒掉）。 */
    maxTotal: number = MAX_ATTACK_TOTAL,
): AttackPlan {
    const plan: AttackPlan = { varNames, sourceSizes, mode, total: 0, error: '' }
    if (varNames.length === 0) {
        plan.error = 'noVariables'
        return plan
    }
    if (sourceSizes.some((n) => n <= 0)) {
        plan.error = 'emptySource'
        return plan
    }
    let total = 0
    if (mode === 'pitchfork') {
        total = Math.max(...sourceSizes)
    } else {
        total = 1
        for (const n of sourceSizes) total *= n
    }
    if (!Number.isFinite(total) || total <= 0) {
        plan.error = 'emptyPlan'
        return plan
    }
    const limit = Number.isFinite(maxTotal) && maxTotal > 0 ? Math.trunc(maxTotal) : MAX_ATTACK_TOTAL
    if (total > limit) {
        plan.error = 'tooLarge'
        plan.total = total
        return plan
    }
    plan.total = total
    return plan
}

/** 取第 index 组载荷的**下标**（不需要把全量组合物化，超大攻击也不会爆内存） */
export function combinationIndices(plan: AttackPlan, index: number): number[] {
    const sizes = plan.sourceSizes
    if (plan.mode === 'pitchfork') {
        return sizes.map((n) => Math.min(index, n - 1))
    }
    const out: number[] = new Array(sizes.length).fill(0)
    let rest = index
    for (let i = sizes.length - 1; i >= 0; i--) {
        const n = sizes[i]
        out[i] = rest % n
        rest = Math.floor(rest / n)
    }
    return out
}

/** 取第 index 组载荷的**值** */
export function combinationValues(plan: AttackPlan, index: number, sources: string[][]): string[] {
    const idx = combinationIndices(plan, index)
    return idx.map((v, i) => sources[i]?.[v] ?? '')
}

// ───────────────────────── 发送接口 ─────────────────────────

export interface SendRequest {
    /** 已渲染（含 payload 值、CRLF 归一）的原始报文 */
    requestText: string
    /**
     * 本次报文的文本是否是 **latin1 字节透明**口径（二进制包，2026-10-09）。
     * true ⇒ 发送端必须按 latin1 逐字符取低 8 位转字节，**不能**走 TextEncoder（UTF-8 会改写 0x80-0xFF）。
     * 由 `RunOptions.requestBinary` 透传（组件侧按主步骤的 `binary` 标记给）。
     */
    binary?: boolean
    /** 第几次尝试（1 = 首次；>1 为重试） */
    attempt: number
    /** 已经跟随的重定向次数（0 = 尚未跟随） */
    redirects: number
    /** 跟随重定向时，本请求的目标 URL（首次为空） */
    redirectUrl?: string
}

export interface SendOutcome {
    ok: boolean
    statusCode: number
    statusLine: string
    rawHeaders: string
    bodyText: string
    /** 完整响应报文（含状态行/头/空行/body），用于结果展示 */
    responseText: string
    error?: string
    /** 3xx 的 Location（自动重定向用） */
    location?: string
}

export interface EngineCallbacks {
    onStart?: (total: number) => void
    onResult?: (result: BruteResult) => void
    onProgress?: (progress: BruteProgress) => void
    onDone?: (progress: BruteProgress) => void
}

/**
 * 每处理多少条主动**让出一次宏任务**（await 一次 setTimeout(0)）。
 *
 * 为什么必须让：worker 的循环里 await 的都是"已 resolve 的 promise"，于是整条循环
 * 只在**微任务队列**里推进，永不回到宏任务队列 —— 浏览器会对这种长期霸占微任务的页面
 * 做节流/挂起（真机实测：本机直发模式跑到 2~3 千条后进度彻底静止，主线程却是空闲的、
 * 定时器照常触发，说明引擎的续体被卡在微任务队列里出不来）；同时它也会把界面渲染饿死。
 * 定期让出后，长跑任务既不卡界面，也不会被浏览器判定为"微任务风暴"。
 */
export const YIELD_EVERY = 64

export interface RunOptions {
    plan: AttackPlan
    /** 每个变量处理后的最终载荷数组（与 plan.sourceSizes 同序） */
    sources: string[][]
    /** 每个变量对应的原始载荷数组（展示"原始值"用；可省略） */
    rawSources?: string[][]
    settings: BruteSettings
    /** 把值数组渲染成待发送报文（调用方负责模板替换与编码策略）；
     *  给了 redirectUrl 时渲染"跟随重定向"的报文（绝对 URL + 同一 payload） */
    render: (values: string[], redirectUrl?: string) => string
    /**
     * 待发报文是否为**二进制包**（latin1 字节透明口径，2026-10-09）。
     * true 时：`SendRequest.binary = true`（发送端按 latin1 转字节），且**不跟随重定向**
     * —— 重定向重建会重排换行，二进制体一旦被改写上传的文件就废了
     * （与节点侧 `sendStep` 的 `!rawBinary && FollowRedirect` 同一条规矩）。
     */
    requestBinary?: boolean
    /** 实际发送（组件里接远程节点/本机；单测里接假实现） */
    send: (req: SendRequest) => Promise<SendOutcome>
    callbacks?: EngineCallbacks
    /** 外部停止信号（返回 true 时尽快收尾） */
    shouldStop?: () => boolean
    /** 外部暂停信号（返回 true 时不再取新组合；在途请求返回后停住，恢复后继续） */
    shouldPause?: () => boolean
    /** 测试可注入的时钟/休眠 */
    now?: () => number
    sleep?: (ms: number) => Promise<void>
}

const defaultSleep = (ms: number): Promise<void> => new Promise((r) => setTimeout(r, ms))

/** 从响应报文里取 Location 头 */
export function locationOf(responseText: string, rawHeaders: string): string {
    const src = String(rawHeaders || '') + '\n' + String(responseText || '').split(/\r?\n\r?\n/)[0]
    const m = src.match(/^location\s*:\s*(.+)$/im)
    return m ? m[1].trim() : ''
}

const isRedirectStatus = (code: number): boolean => [301, 302, 303, 307, 308].includes(code)

/** 把 Location 解析成绝对 URL（相对路径按原目标补全） */
export function absoluteLocation(location: string, baseHost: string, isHttps: boolean, basePath: string): string {
    const loc = String(location || '').trim()
    if (!loc) return ''
    if (/^https?:\/\//i.test(loc)) return loc
    if (/^\/\//.test(loc)) return `${isHttps ? 'https' : 'http'}:${loc}`
    const scheme = isHttps ? 'https' : 'http'
    const root = `${scheme}://${baseHost}`
    if (loc.startsWith('/')) return root + loc
    const dir = basePath.replace(/[^/]*$/, '')
    return root + dir + loc
}

export async function runAttack(opts: RunOptions): Promise<BruteProgress> {
    const { plan, sources, settings } = opts
    const cb = opts.callbacks || {}
    const now = opts.now || (() => Date.now())
    const sleep = opts.sleep || defaultSleep
    const shouldStop = opts.shouldStop || (() => false)
    const shouldPause = opts.shouldPause || (() => false)
    const threads = Math.max(1, Math.min(Math.trunc(settings.threads) || 1, Math.max(1, plan.total)))
    // 关键字逐行选项（3.519）：本次攻击开始时快照。keywordItems 是唯一事实来源，
    // 但其派生文本若与 settings.keywords 不一致（测试/旧导入等绕过 UI 直接改文本的场景），
    // 以 keywords 文本为准按旧全局三布尔重建 —— 与 3.519 之前"keywords 就是事实来源"的行为对齐
    const kwItems = settings.keywordItems?.length && itemsToKeywordText(settings.keywordItems) === settings.keywords
        ? settings.keywordItems
        : keywordTextToItems(settings.keywords, {
            enabled: true,
            useRegex: !!settings.keywordUseRegex,
            excludeHeaders: !!settings.keywordExcludeHeaders,
            caseInsensitive: !!settings.keywordCaseInsensitive,
        })

    const progress: BruteProgress = {
        total: plan.total, done: 0, success: 0, failed: 0, retried: 0, hits: 0, running: true,
    }

    if (plan.error || plan.total <= 0) {
        progress.running = false
        cb.onStart?.(0)
        cb.onDone?.(progress)
        return progress
    }

    // 共享游标：各线程自取序号，天然负载均衡
    let nextIndex = 0
    const take = (): number => (nextIndex < plan.total ? nextIndex++ : -1)
    const emitProgress = () => cb.onProgress?.({ ...progress })

    cb.onStart?.(plan.total)

    const worker = async (): Promise<void> => {
        for (;;) {
            if (shouldStop()) break
            // 暂停：不取新组合，短睡后重查（保持对"停止"的响应）
            while (shouldPause()) {
                if (shouldStop()) break
                await sleep(120)
            }
            if (shouldStop()) break
            const index = take()
            if (index < 0) break
            // 周期性让出宏任务：见 YIELD_EVERY 说明（否则长跑会被浏览器节流/卡死）
            if (index > 0 && index % YIELD_EVERY === 0) {
                await sleep(0)
                if (shouldStop()) break
            }

            // 每次请求延时（同线程相邻请求之间）
            if (settings.delayMs > 0) await sleep(settings.delayMs)
            if (shouldStop()) break

            const values = combinationValues(plan, index, sources)
            const rawValues = opts.rawSources ? combinationValues(plan, index, opts.rawSources) : values
            const started = now()

            let attempt = 0
            let redirects = 0
            let retries = 0
            let retryMatched = false
            let requestText = ''
            let outcome: SendOutcome = {
                ok: false, statusCode: 0, statusLine: '', rawHeaders: '', bodyText: '', responseText: '', error: '',
            }
            const chain: string[] = []

            try {
                requestText = opts.render(values)
                let redirectUrl: string | undefined

                // 单次"任务"的完整生命周期：发送 → （重试）→ （重定向跟随）
                for (;;) {
                    attempt++
                    outcome = await opts.send({ requestText, attempt, redirects, redirectUrl, binary: !!opts.requestBinary })
                    if (shouldStop()) break

                    // ① 网络错误 → 重试
                    if (!outcome.ok) {
                        if (retries < settings.retryCount) {
                            retries++
                            if (settings.retryPauseMs > 0) await sleep(settings.retryPauseMs)
                            continue
                        }
                        break
                    }

                    // ② 负载均衡设置：状态码 / 响应字符命中 → 重新请求（同样受重试次数约束）
                    const needRetry = statusNeedsRetry(outcome.statusCode, settings.retryStatusCodes)
                        || bodyNeedsRetry(outcome.responseText, settings.retryBodyKeywords)
                    if (needRetry) {
                        retryMatched = true
                        if (retries < balanceRetryLimit(settings.retryCount)) {
                            retries++
                            if (settings.retryPauseMs > 0) await sleep(settings.retryPauseMs)
                            continue
                        }
                        break
                    }

                    // ③ 自动重定向：跟随 3xx（最多 MAX_REDIRECTS 跳）。
                    // 二进制包不跟随：重定向重建会重排换行，二进制体被改写 = 上传的文件损坏
                    if (!opts.requestBinary && settings.followRedirect && isRedirectStatus(outcome.statusCode) && redirects < MAX_REDIRECTS) {
                        const loc = outcome.location || locationOf(outcome.responseText, outcome.rawHeaders)
                        if (loc) {
                            chain.push(loc)
                            redirectUrl = loc
                            redirects++
                            // 由调用方（组件）按新 URL 重建报文
                            requestText = opts.render(values, redirectUrl)
                            continue
                        }
                    }
                    break
                }
            } catch (e: any) {
                outcome = {
                    ok: false, statusCode: 0, statusLine: '', rawHeaders: '', bodyText: '',
                    responseText: '', error: e?.message || String(e),
                }
            }

            const matched = outcome.ok && !outcome.error
                ? matchKeywordItems(outcome.responseText, kwItems)
                : []
            const result: BruteResult = {
                index: index + 1,
                valIndices: combinationIndices(plan, index),
                values: rawValues,
                finalValues: values,
                requestText,
                responseText: outcome.responseText || '',
                statusCode: outcome.statusCode,
                statusLine: outcome.statusLine,
                rawHeaders: outcome.rawHeaders,
                bodyText: outcome.bodyText,
                length: (outcome.responseText || '').length,
                elapsedMs: Math.max(0, now() - started),
                retries,
                error: outcome.ok ? '' : (outcome.error || outcome.statusLine || 'error'),
                matchedKeywords: matched,
                redirectChain: chain.slice(),
                retryMatched,
            }

            progress.done++
            if (result.error) progress.failed++
            else progress.success++
            progress.retried += retries
            if (matched.length > 0) progress.hits++

            cb.onResult?.(result)
            emitProgress()
        }
    }

    const workers: Promise<void>[] = []
    for (let i = 0; i < threads; i++) workers.push(worker())
    await Promise.all(workers)

    progress.running = false
    emitProgress()
    cb.onDone?.({ ...progress })
    return progress
}

/**
 * 常见关键字高亮：把命中的关键字（或正则）标成 <mark>（返回 [{text, hit}] 分段，供虚拟列表渲染）。
 * 3.519 起薄壳转发 splitByKeywordItems（每行独立 useRegex/caseInsensitive）。
 */
export function splitByMatches(text: string, keywords: string[], useRegex: boolean): Array<{ text: string; hit: boolean }> {
    return splitByKeywordItems(
        text,
        keywords.filter(Boolean).map((kw) => ({
            text: kw,
            enabled: true,
            useRegex,
            excludeHeaders: false,
            caseInsensitive: false,
        })),
    )
}

/** 逐关键字高亮分段（3.519 items 版）：每行按各自 useRegex / caseInsensitive 找命中区间再合并 */
export function splitByKeywordItems(text: string, items: BruteKeywordItem[]): Array<{ text: string; hit: boolean }> {
    const src = String(text || '')
    if (!src || !items || items.length === 0) return [{ text: src, hit: false }]
    const ranges: Array<[number, number]> = []
    for (const it of items) {
        const kw = String(it?.text || '')
        if (!it || !it.enabled || !kw) continue
        if (it.useRegex) {
            try {
                const re = new RegExp(kw, it.caseInsensitive ? 'gi' : 'g')
                let m: RegExpExecArray | null
                while ((m = re.exec(src)) !== null) {
                    if (m[0] === '') { re.lastIndex++; continue }
                    ranges.push([m.index, m.index + m[0].length])
                }
            } catch { /* 非法正则忽略 */ }
        } else {
            const hay = it.caseInsensitive ? src.toLowerCase() : src
            const needle = it.caseInsensitive ? kw.toLowerCase() : kw
            let from = 0
            for (;;) {
                const at = hay.indexOf(needle, from)
                if (at < 0) break
                ranges.push([at, at + kw.length])
                from = at + needle.length
            }
        }
    }
    if (ranges.length === 0) return [{ text: src, hit: false }]
    ranges.sort((a, b) => a[0] - b[0])
    const merged: Array<[number, number]> = []
    for (const r of ranges) {
        const last = merged[merged.length - 1]
        if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1])
        else merged.push([r[0], r[1]])
    }
    const out: Array<{ text: string; hit: boolean }> = []
    let cursor = 0
    for (const [s, e] of merged) {
        if (s > cursor) out.push({ text: src.slice(cursor, s), hit: false })
        out.push({ text: src.slice(s, e), hit: true })
        cursor = e
    }
    if (cursor < src.length) out.push({ text: src.slice(cursor), hit: false })
    return out
}

// ───────────────────────── 多节点自动分布（2026-10-31，普通爆破与压测共用开关） ─────────────────────────

/**
 * 一个分片的下发计划：把载荷组合切一份给某个节点跑。
 * 「多节点自动分布」勾选后（普通爆破；压测走控制器按目标分片与此无关），GUI 按**切载荷数组**的
 * 方式把组合空间切成不相交的连续区间 —— 每个节点拿到自己那份切片数组，**协议零改动、新旧节点都兼容**；
 * 结果回流时 GUI 给 Vals 加回 cuts 的起点偏移（offsets），④结果表看到的仍是全局载荷下标。
 */
export interface BruteShardPlan {
    /**
     * 每个变量的切片区间 [start, end)（长度 = 变量数）：
     * clusterBomb 只切**最大变量**（其它变量每节点全量复制，组合枚举天然不相交）；
     * pitchfork（含 sharedDict）所有变量按同一行号区间切（短变量节点侧末值补齐，与全局行语义一致）。
     */
    cuts: Array<[number, number]>
    nodeUuid: string
    nodeName: string
}

/**
 * 生成分片计划；不满足多节点条件（无节点/最多节点数≤1/切分维度装不下）时返回空数组，
 * 调用方回落单节点路径。节点取在线列表的**前 N 个**（与「最多节点数」同义，1~64）。
 */
export function planBruteShards(
    mode: AttackMode,
    sizes: number[],
    nodes: Array<{ NodeUUID?: string; NodeName?: string } | null | undefined>,
    maxNodes: number,
): BruteShardPlan[] {
    const pool = (nodes || []).filter((n) => n && n.NodeUUID) as Array<{ NodeUUID: string; NodeName?: string }>
    if (pool.length === 0 || sizes.length === 0) return []
    let n = Math.min(Math.max(1, Math.trunc(maxNodes) || 1), pool.length)
    const mk = (cuts: Array<[number, number]>, k: number): BruteShardPlan => ({
        cuts, nodeUuid: pool[k].NodeUUID, nodeName: pool[k].NodeName || pool[k].NodeUUID,
    })
    if (mode !== 'clusterBomb') {
        // pitchfork（含 sharedDict）：total = max(size)（短变量补齐语义），按行号区间均切
        const total = Math.max(...sizes)
        n = Math.min(n, total)
        if (n <= 1) return []
        const per = Math.ceil(total / n)
        const out: BruteShardPlan[] = []
        for (let k = 0; k * per < total; k++) {
            const s = k * per
            const e = Math.min(total, s + per)
            out.push(mk(sizes.map(() => [s, e] as [number, number]), k))
        }
        return out
    }
    // clusterBomb：切最大变量（其它变量全量随每个节点下发）
    let m = 0
    for (let i = 1; i < sizes.length; i++) if (sizes[i] > sizes[m]) m = i
    n = Math.min(n, sizes[m])
    if (n <= 1) return []
    const per = Math.ceil(sizes[m] / n)
    const out: BruteShardPlan[] = []
    for (let k = 0; k * per < sizes[m]; k++) {
        const s = k * per
        const e = Math.min(sizes[m], s + per)
        out.push(mk(sizes.map((sz, vi) => (vi === m ? [s, e] : [0, sz]) as [number, number]), k))
    }
    return out
}
