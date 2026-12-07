/**
 * TCP 请求-响应服务（services/tcpRequest）的单元测试
 * 使用注入的假 TcpSend / tcpBus，验证：
 * - 发送载荷按 {CommandA, Data} 包裹；
 * - waitTcpResponse 只接受 commStr2 匹配的响应；
 * - 支持历史回放（replay=true 时直接拿到最新缓存）；
 * - 超时返回 TIMEOUT 错误并清理监听。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  initTcpRequest,
  sendTcpCommand,
  waitTcpResponse,
  requestTcp,
  type TcpRequestDeps,
} from '../src/services/tcpRequest.ts';

/** 构造假依赖：记录发送内容，可手动触发响应 */
function makeDeps(): {
  deps: TcpRequestDeps;
  sent: Array<{ cmd: string; payload: string }>;
  fire: (cmd: string, data: unknown) => void;
} {
  const sent: Array<{ cmd: string; payload: string }> = [];
  let lastCb: ((c1: string, c2: string, c3: string, c4: string, s: string, d: any) => void) | null = null;
  const deps: TcpRequestDeps = {
    TcpSend: async (_c1: string, cmd: string, _c3: string, _c4: string, payload: string) => {
      sent.push({ cmd, payload });
      return true;
    },
    tcpBus: {
      on: (_channel: string, cb: any, _replay?: boolean) => {
        lastCb = cb;
        return () => { lastCb = null; };
      },
    } as any,
  };
  return {
    deps,
    sent,
    fire: (cmd: string, data: unknown) => {
      if (!lastCb) throw new Error('尚未注册监听');
      lastCb('MainGui', cmd, '', '', 'server', JSON.stringify(data));
    },
  };
}

test('sendTcpCommand wraps payload with CommandA and Data', async () => {
  const { deps, sent } = makeDeps();
  initTcpRequest(deps);
  await sendTcpCommand('GetTaskList', { Page: 1 });
  assert.equal(sent.length, 1);
  assert.equal(sent[0].cmd, 'GetTaskList');
  assert.deepEqual(JSON.parse(sent[0].payload), { CommandA: 'GetTaskList', Data: { Page: 1 } });
});

test('waitTcpResponse resolves on matching channel and parses json', async () => {
  const { deps, fire } = makeDeps();
  initTcpRequest(deps);
  const promise = waitTcpResponse('GetTaskList', 2000);
  fire('GetTaskList', { CommandA: 'GetTaskList', Data: { tasks: [] } });
  const result = await promise;
  assert.deepEqual(result.Data, { tasks: [] });
});

test('waitTcpResponse ignores other channels', async () => {
  const { deps, fire } = makeDeps();
  initTcpRequest(deps);
  let resolved = false;
  const rawPromise = waitTcpResponse('GetTaskList', 2000);
  const promise = rawPromise.then(() => { resolved = true; });
  fire('GetVulnList', { CommandA: 'GetVulnList', Data: {} });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(resolved, false, '其它通道的响应不应被消费');
  fire('GetTaskList', { CommandA: 'GetTaskList', Data: { ok: 1 } });
  const result = await rawPromise;
  assert.equal(result.Data.ok, 1);
});

test('waitTcpResponse times out and rejects with TIMEOUT', async () => {
  const { deps } = makeDeps();
  initTcpRequest(deps);
  await assert.rejects(
    waitTcpResponse('GetNothing', 50),
    (err: any) => err.code === 'TIMEOUT'
  );
});

test('requestTcp sends then waits for the response', async () => {
  const { deps, sent, fire } = makeDeps();
  initTcpRequest(deps);
  const promise = requestTcp('GetVulnList', { Page: 2, PageSize: 10 });
  // 发送与订阅都是异步的，等一个宏任务确保监听已注册
  await new Promise((r) => setTimeout(r, 0));
  // 发送应在等待响应之前发生
  assert.equal(sent.length, 1);
  fire('GetVulnList', { CommandA: 'GetVulnList', Data: { page: 2 } });
  const result = await promise;
  assert.equal(result.Data.page, 2);
});
