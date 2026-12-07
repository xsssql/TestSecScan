/**
 * MITM 拦截队列纯逻辑（js/utils/interceptQueue）的单元测试（2026-09-29）
 * 模型：每个方向一个 FIFO 队列，队头 = 当前显示在编辑器里的包。
 * 覆盖：包→行转换、入队去重、出队弹入、按 key 移除。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  packetToRow,
  interceptRowKey,
  enqueueInterceptRow,
  dequeueInterceptRow,
  removeInterceptRow,
  clearInterceptList,
  type InterceptRow,
} from '../src/components/js/utils/interceptQueue.ts';

function makePacket(over: Partial<Record<string, unknown>> = {}): any {
  return {
    TaskIde: 'task-1',
    FlowId: 'flow-a',
    Direction: 'request',
    Method: 'GET',
    URL: 'https://example.com/a',
    Host: 'example.com',
    StatusCode: 0,
    TLS: 'HTTPS',
    RawRequest: 'R0VUIC9hIEhUVFAvMS4x', // "GET /a HTTP/1.1"
    QueuedAt: 1700000000000,
    ...over,
  };
}

test('interceptRowKey 与节点端镜像（FlowId|Direction）', () => {
  assert.equal(interceptRowKey('f1', 'request'), 'f1|request');
  assert.equal(interceptRowKey('f1', 'response'), 'f1|response');
});

test('packetToRow：基础字段与编辑态初始化（全部可编辑）', () => {
  const row = packetToRow(makePacket());
  assert.equal(row.key, 'flow-a|request');
  assert.equal(row.Method, 'GET');
  assert.equal(row.RawRequestB64, 'R0VUIC9hIEhUVFAvMS4x');
  assert.equal(row.RawResponseB64, '');
  assert.equal(row.requestDirty, false);
  assert.equal(row.responseDirty, false);
  // 域名端口/协议覆盖默认为空（用节点原始值）
  assert.equal(row.hostOverride, '');
  assert.equal(row.schemeOverride, '');
  // 默认文本模式；二进制判定在装载时进行
  assert.equal(row.binaryMode, false);
});

test('enqueueInterceptRow：FIFO 尾部追加 + 同 key 去重（节点重推防御）', () => {
  const r1 = packetToRow(makePacket({ FlowId: 'flow-1' }));
  const r2 = packetToRow(makePacket({ FlowId: 'flow-2' }));
  const dup = packetToRow(makePacket({ FlowId: 'flow-1' }));

  let list = enqueueInterceptRow([], r1);
  list = enqueueInterceptRow(list, r2);
  assert.equal(list.length, 2);
  assert.equal(list[0].FlowId, 'flow-1'); // 队头先到先显示
  assert.equal(list[1].FlowId, 'flow-2');

  list = enqueueInterceptRow(list, dup); // 重复：忽略
  assert.equal(list.length, 2);
});

test('dequeueInterceptRow：放行队头后下一个自动弹入', () => {
  let list = enqueueInterceptRow(enqueueInterceptRow([], packetToRow(makePacket({ FlowId: 'flow-1' }))), packetToRow(makePacket({ FlowId: 'flow-2' })));
  assert.equal(list[0].FlowId, 'flow-1');
  list = dequeueInterceptRow(list);
  assert.equal(list.length, 1);
  assert.equal(list[0].FlowId, 'flow-2'); // 队头弹入
  list = dequeueInterceptRow(list);
  assert.equal(list.length, 0);
  assert.doesNotThrow(() => dequeueInterceptRow(list)); // 空队列出队安全
});

test('请求与响应是两条独立队列：同一个 FlowId 各占一行（请求放行后响应填响应槽）', () => {
  const reqList = enqueueInterceptRow([], packetToRow(makePacket()));
  const respList = enqueueInterceptRow([], packetToRow(makePacket({ Direction: 'response', StatusCode: 200, RawResponse: 'SFRUUC8xLjEgMjAw' })));
  assert.equal(reqList[0].key, 'flow-a|request');
  assert.equal(respList[0].key, 'flow-a|response');
  assert.equal(respList[0].StatusCode, 200);
});

test('removeInterceptRow：节点回执 not found 时按 key 出队', () => {
  let list = enqueueInterceptRow(enqueueInterceptRow([], packetToRow(makePacket({ FlowId: 'flow-1' }))), packetToRow(makePacket({ FlowId: 'flow-2' })));
  list = removeInterceptRow(list, interceptRowKey('flow-1', 'request'));
  assert.equal(list.length, 1);
  assert.equal(list[0].FlowId, 'flow-2');
  assert.deepEqual(removeInterceptRow(list, 'nope|request').length, 1); // 不存在不动
});

test('clearInterceptList：启动/停止拦截时清空', () => {
  const list = enqueueInterceptRow([], packetToRow(makePacket()));
  assert.deepEqual(clearInterceptList(), []);
});
