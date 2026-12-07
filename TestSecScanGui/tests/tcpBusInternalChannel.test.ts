/**
 * tests/tcpBusInternalChannel.test.ts —— tcpBus 内部频道（`__MsgTips__` / `__TcpStatus__`）参数契约护栏
 * （2026-09-22 新增，见 CLAUDE.md 3.270）
 *
 * ============================================================================
 * 由来（2026-09-22 真机定位）
 * ============================================================================
 * tcpBus 从 `tcpBus.js` 重写为 `tcpBus.ts` 时丢了三条**内部频道契约**，其中第一条
 * 有明确的用户可见症状：
 *
 *   1. `broadcast()` 没有跳过内部频道 —— 它按 fan-out 把**每一帧**都送给所有订阅者，
 *      包括 `__MsgTips__`。于是底部状态栏的 MsgTips 回调被以 (cmd1, cmd2, ...) 调用，
 *      显示成「ToGuiVueDataGetTaskAiProgress」「ToGuiVueDataGetUdpRecordsResult」
 *      这类**一级指令 + 二级指令**的拼接串，并且每来一帧就刷新一次。
 *      （旧 `tcpBus.js` 里有 `if (channel === '__MsgTips__') return;`，重写时被删掉。）
 *   2. `emitMsgTips()` 按 TCP 帧布局传 6 个参数，而 `onMsgTips` 声明的是 `(arg1, arg2, level)`：
 *      订阅方拿到的第 3 个参数是空串，`level === 1/2` 永不成立 → MsgTips 一条都进不了
 *      「日志信息」页签（与「状态栏显示过什么，日志信息里就必须有什么」冲突）。
 *   3. `emitStatusChange()` 同样按 6 参布局传，而 `onStatusChange` 声明的是 `(status) => void`：
 *      订阅方第 1 个参数是 '1'/'0' 字符串，`typeof status !== 'object'` 直接 return ——
 *      断开事件**从未真正送达** NewWebTask / ScanSetting / ReplayModule / 插件宿主。
 *
 * 内部频道不是 TCP 帧的订阅者：它们的参数布局必须按各自声明的签名走，
 * 且**不得**参与 broadcast 扇出与跨类历史回放。本用例把这三条钉住。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import tcpBus from '../src/components/js/utils/tcpBus.ts';

/** 等一次宏任务：on() 的历史回放走 setTimeout(..., 0) */
const tick = (): Promise<void> => new Promise((r) => setTimeout(r, 0));

test('broadcast 不得扇出到内部频道（MsgTips 提示会被刷成一级+二级指令）', async () => {
  tcpBus.clearHistory();
  const got: unknown[][] = [];
  const off = tcpBus.onMsgTips((...args: unknown[]) => { got.push(args); });

  tcpBus.broadcast('ToGuiVueData', 'GetTaskAiProgress', 'gui-uuid', '', '1', new Uint8Array([1]));
  tcpBus.broadcast('ToGuiVueData', 'GetUdpRecordsResult', 'gui-uuid', '', '1', new Uint8Array([2]));
  await tick();

  off();
  assert.deepEqual(got, [], 'broadcast 把 TCP 帧送进了 __MsgTips__，状态栏会显示指令名拼接串');
});

test('broadcast 不得扇出到 __TcpStatus__（断开事件会被帧数据冒充）', async () => {
  tcpBus.clearHistory();
  const got: unknown[] = [];
  const off = tcpBus.onStatusChange((status: unknown) => { got.push(status); });

  tcpBus.broadcast('ToGuiVueData', 'GetTaskList', '', '', '1', new Uint8Array([]));
  await tick();

  off();
  assert.deepEqual(got, [], 'broadcast 把 TCP 帧送进了 __TcpStatus__，插件宿主会读到错误的连接状态');
});

test('emitMsgTips 按 (arg1, arg2, level) 送达（level 决定进哪个日志页签）', async () => {
  tcpBus.clearHistory();
  const got: unknown[][] = [];
  const off = tcpBus.onMsgTips((...args: unknown[]) => { got.push(args); });

  tcpBus.emitMsgTips('', '已发送停止指令', 1);
  await tick();

  off();
  assert.deepEqual(got, [['', '已发送停止指令', 1]],
    'MsgTips 的第 3 个参数必须是 level 本身，否则永远进不了「日志信息」页签');
});

test('emitStatusChange 以状态对象作为第 1 个参数送达', async () => {
  tcpBus.clearHistory();
  const got: unknown[] = [];
  const off = tcpBus.onStatusChange((status: unknown) => { got.push(status); });

  tcpBus.emitStatusChange({ connected: false, reason: 'closed' });
  await tick();

  off();
  assert.equal(got.length, 1);
  assert.deepEqual(got[0], { connected: false, reason: 'closed', error: '' },
    '第 1 个参数必须是状态对象（onStatusChange 的声明签名是 (status) => void）');
});

test('历史回放不跨内部/业务边界', async () => {
  tcpBus.clearHistory();

  // 业务帧 + 内部状态各留一条缓存
  tcpBus.broadcast('ToGuiVueData', 'GetTaskList', '', '', '1', new Uint8Array([]));
  tcpBus.emitStatusChange({ connected: true });

  const bizGot: unknown[][] = [];
  const statusGot: unknown[] = [];
  const offBiz = tcpBus.on('TaskList', (...args: unknown[]) => { bizGot.push(args); });
  const offStatus = tcpBus.onStatusChange((status: unknown) => { statusGot.push(status); });
  await tick();
  offBiz();
  offStatus();

  assert.equal(bizGot.length, 1, '业务频道应只回放业务帧缓存');
  assert.equal(bizGot[0][1], 'GetTaskList');
  assert.deepEqual(statusGot, [{ connected: true, reason: '', error: '' }],
    '状态频道只应回放到最新状态对象，不应收到业务帧');

  tcpBus.clearHistory();
});

test('业务频道仍能收到 broadcast（fan-out 未被破坏）', async () => {
  tcpBus.clearHistory();
  const got: unknown[][] = [];
  const off = tcpBus.on('TaskList', (...args: unknown[]) => { got.push(args); });

  tcpBus.broadcast('ToGuiVueData', 'GetTaskList', 'c3', 'c4', '1', new Uint8Array([]));
  await tick();

  off();
  assert.equal(got.length, 1, 'broadcast 必须继续对所有业务频道扇出（模块内用 c2 二次过滤）');
  assert.equal(got[0][1], 'GetTaskList');

  tcpBus.clearHistory();
});
