/**
 * tests/tcpHeartbeat.test.ts —— GUI 应用层心跳 + 任务列表重连刷新护栏（2026-11-07，CLAUDE.md 3.996）
 *
 * 由来（真机报障）：GUI 与控制器之间此前**没有任何应用层心跳**，连接半开（GUI 侧不再读
 * socket、TCP 层无 RST）时双方毫无感知——控制器往 GUI 回包 short write 失败 9 小时，
 * 任务列表冻结在断连前的快照（两个已完成的任务一直显示"扫描中"），用户以为扫描卡死。
 *
 * 修复分两层，本文件钉住接线，缺一层冻结都会复现：
 *   ① 主进程心跳：周期发 HeartBeat（控制器不进队列秒回）+ 入站超时判定 → 半开秒级感知 →
 *      destroy → 既有重连；
 *   ② 渲染层刷新：TaskList 在 TCP 就绪/重连成功时重拉当前页（断连期间的推送永久丢失，
 *      不重拉就永远停在旧快照）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

test('主进程心跳：发送/超时/清理/存活证据四处接线齐全', () => {
    const src = read('../electron/eleMain/TcpClient.ts');

    // ① 周期心跳 + 超时阈值（45s = 3×15s，容忍调度抖动）
    assert.ok(src.includes('HEARTBEAT_INTERVAL_MS = 15000'), '缺少心跳发送间隔定义');
    assert.ok(src.includes('HEARTBEAT_TIMEOUT_MS = 45000'), '缺少入站超时阈值定义');

    // ② 连接成功即启动（v1 与 v2 两条路径都要有）
    const startCalls = src.split('_startHeartbeat()').length - 1;
    assert.ok(startCalls >= 3, `连接成功路径应调用 _startHeartbeat()（定义+2 处调用，实际 ${startCalls} 处）`);

    // ③ 断开路径清理：_scheduleReconnect 必须先停心跳（error/close/超时都汇到它）
    const schedIdx = src.indexOf('_scheduleReconnect(): void');
    const schedBody = src.slice(schedIdx, src.indexOf('_startHeartbeat', schedIdx));
    assert.ok(schedBody.includes('_stopHeartbeat()'), '_scheduleReconnect 未清理心跳定时器');
    assert.ok(src.includes('disconnect(): void') &&
        src.slice(src.indexOf('disconnect(): void'), src.indexOf('disconnect(): void') + 400).includes('_stopHeartbeat()'),
        'disconnect() 手动断开未清理心跳定时器');

    // ④ 存活证据：任何入站帧都刷新 _lastInboundAt（业务回包与心跳回包等效）
    const handleIdx = src.indexOf('_handleData(chunk: Buffer): void');
    assert.ok(src.slice(handleIdx, handleIdx + 400).includes('this._lastInboundAt = Date.now()'),
        '_handleData 未刷新入站存活时间戳');

    // ⑤ 超时动作：置空连接 + destroy + 走既有重连（不新建第二套重连机制）
    const hbBody = src.slice(src.indexOf('_startHeartbeat(): void'), src.indexOf('_stopHeartbeat(): void'));
    assert.ok(hbBody.includes("send('HeartBeat', 'Ping'"), '心跳帧未走 HeartBeat 通道（控制器直回分支）');
    assert.ok(hbBody.includes('dead.destroy()'), '超时后未销毁半开连接');
    assert.ok(hbBody.includes('_scheduleReconnect()'), '超时后未触发既有重连');
});

test('任务列表重连刷新：TCP 就绪即重拉当前页（断连期间的推送已永久丢失）', () => {
    const src = read('../src/components/TaskList.vue');

    assert.ok(src.includes('refreshAfterTcpReconnect'), '缺少重连刷新函数');
    assert.ok(src.includes("tcpBus.onStatusChange"), 'TaskList 未监听连接状态变化');
    assert.ok(src.includes("eventBus.on('tcp-listeners-ready'"), 'TaskList 未监听 TCP 监听器就绪广播');
    // 单飞去重：重连瞬间双信号同时到，不能发出两遍
    assert.ok(src.includes('reconnectRefreshGuard'), '重连刷新缺少单飞去重');
    // 退订：组件常驻但按规范注销，防重复挂载泄漏
    const unmountIdx = src.indexOf('onUnmounted(');
    assert.ok(src.slice(unmountIdx).includes('unsubTcpStatus') && src.slice(unmountIdx).includes('unsubListenersReady'),
        'onUnmounted 未退订重连刷新监听');
});
