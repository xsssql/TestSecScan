/**
 * 多节点自动分布「分片计划」测试（2026-10-31，CLAUDE.md 3.903）
 *
 * planBruteShards（bruteEngine.ts）是纯函数：给定攻击模式、各变量载荷长度、在线节点表与
 * 「最多节点数」，产出每节点的载荷切片计划（cuts）。本测试断言：
 *   ① 不满足多节点条件时返回空数组（无节点 / 最多节点数≤1 / 切分维度装不下）；
 *   ② clusterBomb 只切**最大变量**（其它变量全量随节点下发），各分片区间不相交且并集 = 全量；
 *   ③ pitchfork（含 sharedDict）所有变量按同一行号区间切，区间不相交且并集 = max(size)；
 *   ④ 节点数上限与节点表裁剪口径（前 N 个在线节点）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteShards.test.ts
 */
import test from 'node:test'
import assert from 'node:assert/strict'
import { planBruteShards } from '../src/components/js/utils/bruteForce/bruteEngine.ts'

const nodes = (n: number) => Array.from({ length: n }, (_, i) => ({ NodeUUID: `node-${i + 1}`, NodeName: `节点${i + 1}` }))

test('不满足多节点条件时返回空数组', () => {
    // 无节点表
    assert.deepEqual(planBruteShards('clusterBomb', [10, 5], [], 4), [])
    assert.deepEqual(planBruteShards('pitchfork', [10, 5], [null, {}], 4), [])
    // 最多节点数 = 1（或非法值回落 1）
    assert.deepEqual(planBruteShards('clusterBomb', [10, 5], nodes(4), 1), [])
    assert.deepEqual(planBruteShards('pitchfork', [10], nodes(4), 0), [])
    // 切分维度装不下：clusterBomb 最大变量只有 1 个载荷；pitchfork 总行数 1
    assert.deepEqual(planBruteShards('clusterBomb', [1, 1], nodes(4), 4), [])
    assert.deepEqual(planBruteShards('pitchfork', [1, 1], nodes(4), 4), [])
    // 无变量
    assert.deepEqual(planBruteShards('clusterBomb', [], nodes(4), 4), [])
})

test('clusterBomb 只切最大变量，区间不相交且并集覆盖全量', () => {
    // sizes = [1000, 2]：切变量 0（最大），变量 1 每节点全量 [0,2)
    const shards = planBruteShards('clusterBomb', [1000, 2], nodes(4), 4)
    assert.equal(shards.length, 4)
    let covered = 0
    for (const [k, sh] of shards.entries()) {
        assert.equal(sh.nodeUuid, `node-${k + 1}`)
        assert.deepEqual(sh.cuts[1], [0, 2], '非最大变量应全量下发')
        const [s, e] = sh.cuts[0]
        assert.ok(e > s, '切片非空')
        assert.equal(s, covered, '区间应连续衔接')
        covered = e
    }
    assert.equal(covered, 1000, '并集覆盖最大变量全量')
    // 切分点向上取整：1000 / 4 = 250 每份
    assert.deepEqual(shards[0].cuts[0], [0, 250])
    assert.deepEqual(shards[3].cuts[0], [750, 1000])
})

test('clusterBomb 节点数被载荷长度裁剪（不产生空分片）', () => {
    // 最大变量 3 个载荷、4 个节点 → 只切 3 份
    const shards = planBruteShards('clusterBomb', [3, 1], nodes(4), 4)
    assert.equal(shards.length, 3)
    for (const sh of shards) assert.equal(sh.cuts[0][1] - sh.cuts[0][0], 1)
})

test('pitchfork 所有变量按同一行号区间切，并集 = max(size)', () => {
    // sizes = [10, 7]（短变量节点侧末值补齐）：总行数 = 10，4 节点 → per = 3
    const shards = planBruteShards('pitchfork', [10, 7], nodes(4), 4)
    assert.equal(shards.length, 4)
    let covered = 0
    for (const sh of shards) {
        const first = sh.cuts[0]
        for (const cut of sh.cuts) {
            assert.deepEqual(cut, first, '同一分片内所有变量的切片区间应一致')
        }
        assert.equal(first[0], covered, '分片区间应连续衔接')
        covered = first[1]
    }
    assert.equal(covered, 10, '并集覆盖总行数')
    assert.deepEqual(shards[0].cuts[1], [0, 3])
    assert.deepEqual(shards[3].cuts[0], [9, 10], '末份吸收取整余量')
})

test('pitchfork 节点数被总行数裁剪', () => {
    const shards = planBruteShards('pitchfork', [3, 3], nodes(8), 8)
    assert.equal(shards.length, 3)
    assert.equal(shards.every((sh) => sh.cuts.every(([s, e]) => e - s === 1)), true)
})
