/**
 * stress.test.ts —— 压力测试 GUI 纯逻辑单测（2026-10-30）
 *
 * 运行：node --experimental-strip-types tests/stress.test.ts
 */
import test from 'node:test'
import assert from 'node:assert/strict'
import {
  allocate,
  axisTicks,
  fmtAxisLabel,
  fmtBytes,
  fmtDur,
  fmtNum,
  fmtPct,
  loadModeKey,
  parsePacketForStress,
  previewAllocation,
  seriesRateStats,
  statusKey,
  validateStressConf,
} from '../src/components/js/utils/stress/stressMath.ts'
import { defaultStressConf } from '../src/components/js/utils/stress/stressTypes.ts'

test('格式化：数字/百分比/时长/字节', () => {
  assert.equal(fmtNum(100), '100')
  assert.equal(fmtNum(12.345), '12.35')
  assert.equal(fmtPct(3.14159), '3.14%')
  assert.equal(fmtDur(0), '0s')
  assert.equal(fmtDur(65), '1m05s')
  assert.equal(fmtDur(3665), '1h01m')
  assert.equal(fmtBytes(512), '512 B')
  assert.equal(fmtBytes(1536), '1.50 KB')
})

test('分片：最大余数法', () => {
  assert.deepEqual(allocate(600, [3, 2, 1]), [300, 200, 100])
  assert.deepEqual(allocate(10, [1, 1, 1]), [4, 3, 3])
  assert.deepEqual(allocate(0, [1, 2]), [0, 0])
  assert.deepEqual(allocate(5, [0, 0]), [3, 2])
})

test('分片预览：自动模式按能力加权，手动模式按用户权重', () => {
  const conf = defaultStressConf()
  conf.VUs = 600
  conf.MaxNodes = 2
  const nodes = [
    { NodeUUID: 'n1', StressCapable: true, StressMaxVU: 200, available: true, weight: 1 },
    { NodeUUID: 'n2', StressCapable: true, StressMaxVU: 100, available: true, weight: 1 },
    { NodeUUID: 'n3', StressCapable: true, StressMaxVU: 999, available: true, weight: 1 },
  ]
  const auto = previewAllocation(conf, nodes)
  assert.equal(auto.length, 2)
  assert.equal(auto[0].NodeUUID, 'n1')
  // 上限 200 + 100：总容量只有 300，分片按上限钳制
  assert.equal(auto[0].VUs, 200)
  assert.equal(auto[1].VUs, 100)

  conf.NodeMode = 'manual'
  conf.NodeUUIDs = ['n2', 'n3']
  conf.NodeWeights = { n2: 1, n3: 3 }
  const manual = previewAllocation(conf, nodes)
  assert.equal(manual.length, 2)
  // 权重 1:3 先分 150/450；n2 上限 100，回补 50 给 n3
  assert.equal(manual[0].VUs, 100)
  assert.equal(manual[1].VUs, 500)
})

test('报文解析：绝对 URL / Host + 路径 / 去掉 Content-Length', () => {
  const abs = parsePacketForStress('POST https://example.com/api HTTP/1.1\r\nHost: example.com\r\nContent-Length: 3\r\nContent-Type: text/plain\r\n\r\nabc')
  assert.equal(abs.error, '')
  assert.deepEqual(abs.targets, ['https://example.com/api'])
  assert.equal(abs.method, 'POST')
  assert.ok(!/content-length/i.test(abs.headers), 'Content-Length 应被移除')
  assert.equal(abs.body, 'abc')

  const rel = parsePacketForStress('GET /a?b=1 HTTP/1.1\nHost: 10.0.0.1:8080\n\n')
  assert.deepEqual(rel.targets, ['http://10.0.0.1:8080/a?b=1'])
  assert.equal(rel.method, 'GET')

  const bad = parsePacketForStress('')
  assert.equal(bad.error, 'empty')
})

test('配置校验与文案键', () => {
  const conf = defaultStressConf()
  assert.equal(validateStressConf(conf), 'Brute.Stress.Err.EmptyTargets')
  conf.Targets = ['http://a']
  // 2026-10-31 面板重做：施压模式已删 —— 速率上限 0=不限是合法值；总发包数 >0（配额驱动）
  // 或 =0（时长驱动）都合法，仅负数拒绝。
  assert.equal(validateStressConf(conf), '')
  conf.TargetRPS = 0
  assert.equal(validateStressConf(conf), '')
  conf.TargetRPS = 100
  conf.TotalRequests = -1
  assert.equal(validateStressConf(conf), 'Brute.Stress.Err.BadTotal')
  conf.TotalRequests = 0
  conf.NodeMode = 'manual'
  assert.equal(validateStressConf(conf), 'Brute.Stress.Err.NoNode')
  conf.NodeUUIDs = ['n1']
  assert.equal(validateStressConf(conf), '')
  assert.equal(statusKey(1), 'Brute.Stress.Status.Running')
  assert.equal(statusKey(6), 'Brute.Stress.Status.Partial')
  assert.equal(loadModeKey('total'), 'Brute.Stress.LoadMode.Total')
})

// ───────────────────── 爆破测试报告采集器（2026-10-30 压测并入爆破列表） ─────────────────────

import { BruteRunRecorder, latencyBucketOf } from '../src/components/js/utils/stress/bruteRecord.ts'

test('BruteRunRecorder：逐秒采样 / 状态码 / 错误聚合 / 成功标记命中', () => {
  const rec = new BruteRunRecorder()
  rec.begin(10)
  // 同一秒内的多条结果累积
  rec.onRow({ status: 200, length: 100, timeMs: 5, retries: 0, err: '', successMark: false })
  rec.onRow({ status: 403, length: 50, timeMs: 12, retries: 1, err: '', successMark: true })
  rec.onRow({ status: 0, length: 0, timeMs: 0, retries: 0, err: 'connect refused', successMark: false })
  // 强制滚动出采样窗口（finish 时补最后一个点）
  const req = rec.finish({
    conf: {
      LoadMode: 'brute', Target: 'http://a.com/x', Method: 'GET', IsHttps: false,
      NodeUUID: 'n1', NodeName: '节点1', Threads: 10, AttackMode: 'clusterBomb', Vars: 2,
      SuccessStatusCodes: '200-399', SuccessKeywords: ['success'], TimeoutSec: 30,
      FollowRedirect: false, Preview: 'GET /x HTTP/1.1',
    },
    taskName: '爆破测试 a.com',
    status: 3,
    hits: 2,
    finishedAtMs: Date.now() + 1500,
  })
  assert.equal(req.Conf.LoadMode, 'brute')
  assert.equal(req.Summary.Done, 3)
  assert.equal(req.Summary.Success, 2)
  assert.equal(req.Summary.Failed, 1)
  assert.equal(req.Summary.SuccessMarks, 1)
  assert.equal(req.Summary.Retried, 1)
  assert.equal(req.Summary.Status, 3)
  // 状态码分布：200/403 各 1，网络错误不进状态码
  assert.deepEqual(req.StatusCodes, { '200': 1, '403': 1 })
  // 错误聚合：connect refused × 1（状态码 0）
  assert.equal(req.Errors.length, 1)
  assert.equal(req.Errors[0].ErrKind, 'connect refused')
  assert.equal(req.Errors[0].StatusCode, '0')
  // 采样点：至少 1 个，累计 Sent = 3
  assert.ok(req.Samples.length >= 1)
  const sent = req.Samples.reduce((a, s) => a + s.Sent, 0)
  assert.equal(sent, 3)
  // 延迟直方图累计 16 桶、5ms/12ms 都落低桶
  assert.equal(req.LatencyBuckets.length, 16)
  assert.equal(req.LatencyBuckets.reduce((a, b) => a + b, 0), 3)
})

test('latencyBucketOf：桶边界与溢出桶（与压测同一组边界）', () => {
  assert.equal(latencyBucketOf(0), 0)   // ≤1ms → 桶 0
  assert.equal(latencyBucketOf(1), 0)
  assert.equal(latencyBucketOf(2), 1)
  assert.equal(latencyBucketOf(100), 6) // 边界 [1,2,5,10,20,50,100]
  assert.equal(latencyBucketOf(60000), 14)
  assert.equal(latencyBucketOf(999999), 15) // 溢出桶
})

test('loadModeKey：爆破测试记录的文案键', () => {
  assert.equal(loadModeKey('brute'), 'Brute.Stress.LoadMode.Brute')
})

// ───────────────────── 速率曲线统计（2026-11-01 用户需求：RPS/QPS/TPS 峰值/最低值） ─────────────────────

test('seriesRateStats：峰值/最低值取自采样曲线，休息期采样不计入最低', () => {
  const series = [
    { Phase: 'ramp', RPS: 10, QPS: 8, TPS: 6 },
    { Phase: 'work', RPS: 120, QPS: 100, TPS: 90 },
    { Phase: 'work', RPS: 60, QPS: 55, TPS: 50 },
    { Phase: 'rest', RPS: 0, QPS: 0, TPS: 0 },      // 间歇休息：不算最低
    { Phase: 'paused', RPS: 0, QPS: 0, TPS: 0 },    // 暂停：不算最低
  ]
  const st = seriesRateStats(series as any)
  assert.ok(st)
  assert.equal(st.rpsPeak, 120)
  assert.equal(st.rpsMin, 10)
  assert.equal(st.qpsPeak, 100)
  assert.equal(st.qpsMin, 8)
  assert.equal(st.tpsPeak, 90)
  assert.equal(st.tpsMin, 6)
})

test('seriesRateStats：无 rest 采样时最低值可以到 0（渐进加压起点）', () => {
  const st = seriesRateStats([
    { Phase: 'ramp', RPS: 0, QPS: 0, TPS: 0 },
    { Phase: 'work', RPS: 50, QPS: 45, TPS: 40 },
  ] as any)
  assert.ok(st)
  assert.equal(st.rpsPeak, 50)
  assert.equal(st.rpsMin, 0)
})

test('seriesRateStats：空/全休息序列返回 null（调用方回落摘要字段）', () => {
  assert.equal(seriesRateStats(undefined), null)
  assert.equal(seriesRateStats([]), null)
  assert.equal(seriesRateStats([{ Phase: 'rest', RPS: 0, QPS: 0, TPS: 0 }] as any), null)
})

// ───────────────────── 坐标轴刻度（2026-11-01 用户需求：曲线图放大/单位/可交互） ─────────────────────

test('axisTicks：1/2/2.5/5 步长好看刻度，顶部 ≥ 数据最大值，含 0 起点', () => {
  assert.deepEqual(axisTicks(100, 4), [0, 25, 50, 75, 100])
  assert.deepEqual(axisTicks(90, 4), [0, 20, 40, 60, 80, 100])     // 顶部进到 ≥90 的刻度
  assert.deepEqual(axisTicks(8, 4), [0, 2, 4, 6, 8])
  assert.deepEqual(axisTicks(1200, 4), [0, 250, 500, 750, 1000, 1250])
  assert.deepEqual(axisTicks(0, 4), [0, 0.25, 0.5, 0.75, 1]) // 无数据回落 [0,1]
  // 步长均匀：相邻差恒定
  const t = axisTicks(3333, 4)
  for (let i = 2; i < t.length; i++) assert.ok(Math.abs(t[i] - t[i - 1] - (t[1] - t[0])) < 1e-6)
})

test('fmtAxisLabel：紧凑千位标签（k/M），小数按量级截断', () => {
  assert.equal(fmtAxisLabel(0), '0')
  assert.equal(fmtAxisLabel(25), '25')
  assert.equal(fmtAxisLabel(12.34), '12.3')
  assert.equal(fmtAxisLabel(0.25), '0.25')
  assert.equal(fmtAxisLabel(1500), '1.5k')
  assert.equal(fmtAxisLabel(12000), '12k')
  assert.equal(fmtAxisLabel(2500000), '2.5M')
  assert.equal(fmtAxisLabel(3e6), '3M')
})
