/**
 * stressApi 回包「{CommandA, Data} 包裹层」回归测试（2026-10-31，CLAUDE.md 3.904）
 *
 * 由来（用户报障）：勾「启用压力测试」点「立即执行」只弹「启动失败：」——真实原因被吞。
 * 根因：控制器 SendTcpDataJson 的 body 是 **{CommandA, Data} 两层包裹**（与 tcpBus.parseData +
 * 各模块 `msg.Data` 的消费口径一致），stressApi 的 decodePayload 此前不剥壳：
 *   · StressTaskStartErr 的 Code/Msg 读到 undefined → 永远落到 Brute.Stress.Err.unknown（msg 空）；
 *   · StressTaskStartOK 的 TaskIde 读到 undefined → 就算启动"成功"，暂停/停止/推送过滤也全断。
 * 本测试钉住：剥壳后 Err/OK/List/Push 四类回包的字段都必须读得到。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/stressApiDecode.test.ts
 */
import test from 'node:test'
import assert from 'node:assert/strict'
import tcpBus from '../src/components/js/utils/tcpBus.ts'
import { startStress, decodePayload } from '../src/components/js/utils/stress/stressApi.ts'

const enc = (obj: unknown) => new TextEncoder().encode(JSON.stringify(obj))

/** 模拟控制器 ToGuiVueData 回包（body = {CommandA, Data} 包裹层的原始字节） */
function controllerReply(command: string, data: unknown, delayMs = 5) {
    setTimeout(() => {
        tcpBus.broadcast('ToGuiVueData', command, '', '', '', enc({ CommandA: command, Data: data }))
    }, delayMs)
}

test('decodePayload：包裹层剥壳 + 各种历史形态兜底', () => {
    const env = enc({ CommandA: 'StressTaskStartErr', Data: { Code: 'node_no_cap', Msg: 'node-1' } })
    assert.deepEqual(decodePayload(env), { Code: 'node_no_cap', Msg: 'node-1' })
    // 字符串形态（historyCache 缓存回放的旧形态）
    assert.deepEqual(decodePayload('{"CommandA":"StressTaskList","Data":{"Total":3}}'), { Total: 3 })
    // 已是普通对象（缓存对象形态）
    assert.deepEqual(decodePayload({ CommandA: 'X', Data: { a: 1 } }), { a: 1 })
    // 非包裹对象原样返回
    assert.deepEqual(decodePayload({ List: [], Total: 0 }), { List: [], Total: 0 })
})

// 让 stressApi 的 api() 拿到 TcpSend：发指令后按 delay 回一帧
function mockWindowApi(reply: () => void) {
    ;(globalThis as any).window = {
        api: {
            TcpSend: async () => {
                reply()
                return true
            },
        },
    }
}

test('startStress：StartErr 剥壳后 code/error 必须可读（用户报障场景）', async () => {
    mockWindowApi(() => controllerReply('StressTaskStartErr', { Code: 'node_no_cap', Msg: 'node-1' }))
    const got = await startStress({ TaskName: 't', Conf: {} as any })
    assert.equal(got.ok, false)
    assert.equal(got.code, 'node_no_cap', '修复前这里是 undefined → 文案只剩空的「启动失败：」')
    assert.equal(got.error, 'node-1')
})

test('startStress：StartOK 剥壳后 TaskIde 必须可读（否则暂停/停止/推送过滤全断）', async () => {
    mockWindowApi(() => controllerReply('StressTaskStartOK', { TaskIde: 'st-123', StartAtMs: 1, TotalVUs: 10, TotalRPS: 0, NodeCount: 1, Plans: [] }))
    const got = await startStress({ TaskName: 't', Conf: {} as any })
    assert.equal(got.ok, true)
    assert.equal(got.result?.TaskIde, 'st-123')
})
