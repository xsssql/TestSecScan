/**
 * bruteRecord.ts —— 爆破测试的**最终报告采集器**（2026-10-30 新增）
 *
 * 背景：压测任务的报告由控制器逐秒聚合落库；爆破此前"跑完即散"，没有可回看的报告。
 * 「测试报告」并入爆破列表⑤页签后（用户需求），爆破运行也必须留下最终测试报告：
 * 运行期间本采集器随结果批次累积（逐秒采样 / 状态码分布 / 错误分布 / 延迟直方图 /
 * 成功标记命中），结束帧后由 BruteForceModule 一次性上报控制器 `BruteRecordSave`，
 * 落 stress_* 五张表（LoadMode='brute' 标记区分），报告查看与导出复用压测那条链路。
 *
 * 定位：纯逻辑层（不依赖 Vue/Electron），可被 node --experimental-strip-types 单测。
 *
 * ⚠ 与 TestSecController/config/StressType.go 的 BruteRecordSaveReq 系列结构体逐字镜像，
 *   字段名/JSON 键/含义必须一致。
 */

import type { HttpBruteItemWire } from '../bruteForce/bruteTypes.ts'
import { STRESS_LATENCY_BOUNDS_MS } from './stressTypes.ts'

// ───────────────────────── 线协议（GUI → 控制器，与控制器 conf 逐字镜像） ─────────────────────────

/** 爆破记录的配置摘要（落 stress_task.ConfigJson；报告"测试条件"区块的数据源） */
export interface BruteRecordConf {
    /** 固定 'brute'：任务列表/报告据此把这条记录识别为"爆破测试"（区别于 vu/rps/total 压测） */
    LoadMode: 'brute'
    /** 请求目标 URL（从主步骤报文解析，含协议） */
    Target: string
    Method: string
    IsHttps: boolean
    /** 执行节点（本机直发兜底时为 'gui'） */
    NodeUUID: string
    NodeName: string
    Threads: number
    AttackMode: string
    /** 载荷变量数 */
    Vars: number
    SuccessStatusCodes: string
    /** "标记为成功"的关键字文本列表（③返回包处理里勾了「成功」的行） */
    SuccessKeywords: string[]
    TimeoutSec: number
    FollowRedirect: boolean
    /** 请求预览（首行 + Host 头；只读展示，避免整包敏感头进报告） */
    Preview: string
}

/** 逐秒采样（落 stress_metric_sample；报告曲线数据源） */
export interface BruteRecordSample {
    TsMs: number
    IntervalMs: number
    Phase: string
    ActiveVUs: number
    TargetVUs: number
    Sent: number
    Success: number
    Failed: number
    Retried: number
    BytesIn: number
    BytesOut: number
    /** 本周期延迟直方图（16 桶，与压测同一组边界） */
    LatencyBuckets: number[]
    StatusCodes: Record<string, number>
    AchievedRPS: number
}

/** 任务级汇总（落 stress_summary；报告 KPI 数据源） */
export interface BruteRecordStats {
    Total: number
    Done: number
    Success: number
    Failed: number
    Retried: number
    Hits: number
    /** 命中"标记为成功"关键字的行数（爆破报告的成果指标） */
    SuccessMarks: number
    ElapsedMs: number
    AvgRPS: number
    PeakRPS: number
    StartedAt: string
    FinishedAt: string
    /** 终态：3=完成 4=失败 5=用户停止（与压测状态机同表复用） */
    Status: number
}

/** 错误聚合行（落 stress_error_stat） */
export interface BruteRecordErrorRow {
    ErrKind: string
    StatusCode: string
    Count: number
}

/** GUI → 控制器 BruteRecordSave 请求体（整次爆破结束后发一次） */
export interface BruteRecordSaveReq {
    TaskName: string
    Conf: BruteRecordConf
    Summary: BruteRecordStats
    Samples: BruteRecordSample[]
    /** 全程累计状态码分布（落分片行 StatusCodesJson，报告"状态码分布"数据源） */
    StatusCodes: Record<string, number>
    Errors: BruteRecordErrorRow[]
    /** 全程累计延迟直方图（16 桶；报告分位数估算数据源） */
    LatencyBuckets: number[]
}

// ───────────────────────── 采集器 ─────────────────────────

/** 延迟直方图桶上界（与 stressTypes 同一组边界；最后为溢出桶） */
const BOUNDS = STRESS_LATENCY_BOUNDS_MS as readonly number[]
const BUCKET_COUNT = BOUNDS.length + 1

/** 毫秒 → 直方图桶下标（越界进溢出桶） */
export function latencyBucketOf(ms: number): number {
    const v = Number(ms) || 0
    for (let i = 0; i < BOUNDS.length; i++) {
        if (v <= BOUNDS[i]) return i
    }
    return BUCKET_COUNT - 1
}

function zeroBuckets(): number[] {
    return new Array(BUCKET_COUNT).fill(0)
}

/** 采集器输入（GUI 收到 httpBrute-push 的每条结果 / 本机直发的每行结果） */
export interface BruteRecordRowInput {
    status: number
    /** 响应报文长度（字节；入 BytesIn 曲线） */
    length: number
    timeMs: number
    retries: number
    err: string
    /** 命中了"标记为成功"的关键字 */
    successMark: boolean
}

/** 错误分类文本上限（超长截断，避免报告里塞进整段报文） */
const ERR_KIND_MAX = 120
/** 采样上限（约 4 小时的逐秒点；再长按窗口聚合丢点，防止单条上报无限膨胀） */
const MAX_SAMPLES = 14400

/**
 * 爆破运行采集器：run 期间逐条喂 onRow，结束后 finish() 组装 BruteRecordSaveReq。
 * 采样窗口 1 秒（与压测节点 SampleIntervalMs 同口径），报告曲线/分位数与压测完全同构。
 */
export class BruteRunRecorder {
    private startedAtMs = Date.now()
    private startedAt = ''
    private finishedAt = ''
    private curSent = 0
    private curSuccess = 0
    private curFailed = 0
    private curRetried = 0
    private curBytesIn = 0
    private curLat: number[] = zeroBuckets()
    private curStatus: Record<string, number> = {}
    private windowStart = this.startedAtMs

    private total = 0
    private done = 0
    private success = 0
    private failed = 0
    private retried = 0
    private hits = 0
    private successMarks = 0
    private cumLat: number[] = zeroBuckets()
    private cumStatus: Record<string, number> = {}
    private errors: Map<string, BruteRecordErrorRow> = new Map()
    private samples: BruteRecordSample[] = []
    private peakRPS = 0

    /** 记一次开跑（重置窗口起点；同一实例可复用多次 run） */
    begin(total: number): void {
        this.startedAtMs = Date.now()
        this.windowStart = this.startedAtMs
        this.startedAt = new Date(this.startedAtMs).toISOString()
        this.total = total
    }

    /** 一条结果入账（时间窗口满 1 秒时自动滚动出一个采样点） */
    onRow(row: BruteRecordRowInput): void {
        const err = String(row.err || '')
        this.done++
        if (err) {
            this.failed++
            const kind = err.length > ERR_KIND_MAX ? err.slice(0, ERR_KIND_MAX) : err
            const key = kind
            const prev = this.errors.get(key)
            if (prev) prev.Count++
            else this.errors.set(key, { ErrKind: kind, StatusCode: '0', Count: 1 })
        } else {
            this.success++
            const code = String(row.status || 0)
            this.cumStatus[code] = (this.cumStatus[code] || 0) + 1
            this.curStatus[code] = (this.curStatus[code] || 0) + 1
        }
        if (row.successMark) this.successMarks++
        this.retried += Math.max(0, Math.trunc(row.retries) || 0)
        const lat = latencyBucketOf(row.timeMs)
        this.cumLat[lat]++
        this.curLat[lat]++
        this.curBytesIn += Math.max(0, Math.trunc(row.length) || 0)
        this.curSent++
        this.maybeFlush()
    }

    /** 节点推送口径的一条结果（wire 结构 → 采集输入） */
    onWireItem(it: HttpBruteItemWire, successMarkIdx: Set<number>): void {
        const hits = it.Hits || []
        this.onRow({
            status: it.Status,
            length: it.Length,
            timeMs: it.TimeMs,
            retries: it.Retries,
            err: it.Err || '',
            successMark: hits.some((h) => successMarkIdx.has(h)),
        })
    }

    /** 时间窗口满 1 秒 → 滚出采样点（成功=无网络错误口径，与节点/进度条一致） */
    private maybeFlush(): void {
        const now = Date.now()
        const span = now - this.windowStart
        if (span < 1000) return
        const interval = Math.max(1, Math.round(span))
        const rps = (this.curSent * 1000) / interval
        if (rps > this.peakRPS) this.peakRPS = rps
        this.samples.push({
            TsMs: this.windowStart,
            IntervalMs: interval,
            Phase: 'work',
            ActiveVUs: 0,
            TargetVUs: 0,
            Sent: this.curSent,
            Success: this.curSuccess,
            Failed: this.curFailed,
            Retried: this.curRetried,
            BytesIn: this.curBytesIn,
            BytesOut: 0,
            LatencyBuckets: this.curLat,
            StatusCodes: this.curStatus,
            AchievedRPS: Math.round(rps * 100) / 100,
        })
        if (this.samples.length > MAX_SAMPLES) {
            // 超长运行降密度：丢掉最早的偶数位采样（保留首尾，曲线形状不变，点数减半）
            this.samples = this.samples.filter((_, i) => i % 2 === 0)
        }
        this.windowStart = now
        this.curSent = 0
        this.curSuccess = 0
        this.curFailed = 0
        this.curRetried = 0
        this.curBytesIn = 0
        this.curLat = zeroBuckets()
        this.curStatus = {}
    }

    /** 结束：补最后一个采样点并组装上报请求。finishedAtMs 供测试注入；status 终态与压测同表 */
    finish(opts: {
        conf: BruteRecordConf
        taskName: string
        status: number
        hits: number
        finishedAtMs?: number
    }): BruteRecordSaveReq {
        const end = opts.finishedAtMs ?? Date.now()
        const span = end - this.windowStart
        if (this.curSent > 0 || this.samples.length === 0) {
            const interval = Math.max(1, Math.round(span))
            const rps = (this.curSent * 1000) / interval
            if (rps > this.peakRPS) this.peakRPS = rps
            this.samples.push({
                TsMs: this.windowStart,
                IntervalMs: interval,
                Phase: 'work',
                ActiveVUs: 0,
                TargetVUs: 0,
                Sent: this.curSent,
                Success: this.curSuccess,
                Failed: this.curFailed,
                Retried: this.curRetried,
                BytesIn: this.curBytesIn,
                BytesOut: 0,
                LatencyBuckets: this.curLat,
                StatusCodes: this.curStatus,
                AchievedRPS: Math.round(rps * 100) / 100,
            })
        }
        this.finishedAt = new Date(end).toISOString()
        const elapsedMs = Math.max(0, end - this.startedAtMs)
        const sec = Math.max(0.001, elapsedMs / 1000)
        return {
            TaskName: opts.taskName,
            Conf: opts.conf,
            Summary: {
                Total: this.total,
                Done: this.done,
                Success: this.success,
                Failed: this.failed,
                Retried: this.retried,
                Hits: opts.hits,
                SuccessMarks: this.successMarks,
                ElapsedMs: elapsedMs,
                AvgRPS: Math.round((this.done / sec) * 100) / 100,
                PeakRPS: Math.round(this.peakRPS * 100) / 100,
                StartedAt: this.startedAt,
                FinishedAt: this.finishedAt,
                Status: opts.status,
            },
            Samples: this.samples,
            StatusCodes: this.cumStatus,
            Errors: Array.from(this.errors.values()).sort((a, b) => b.Count - a.Count),
            LatencyBuckets: this.cumLat,
        }
    }

    /** 已采集行数（测试用） */
    get rows(): number {
        return this.done
    }
}

/** 爆破报告的任务名前缀（任务列表里与压测区分） */
export const BRUTE_RECORD_PREFIX = 'brt-'
