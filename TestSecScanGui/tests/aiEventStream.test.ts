/**
 * AI 会话事件流插入/排序 单元测试（2026-09-15）
 *
 * 覆盖用户实测的两个时序问题：
 *  ① 实时事件与历史回放交错时的**乱序**（晚到的实时事件 Seq 小于已回放尾部）；
 *  ② 同一事件既走实时又在回放里出现导致的**重复**（用户消息气泡重影）。
 * 另覆盖无序号事件的追加语义与回放整批规范化。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  insertEventOrdered,
  insertEventsOrdered,
  normalizeHistoryEvents,
  actionLabelOf,
  isAuditPocAction,
  AI_EVENT_KIND_AUDIT_POC,
} from '../src/components/js/utils/aiEventStream.ts';

const ev = (Seq: number, Content = '') => ({ Seq, Content, Type: 'info' });

test('insertEventOrdered: 递增序号按序追加', () => {
  const list: any[] = [];
  insertEventOrdered(list, ev(1));
  insertEventOrdered(list, ev(2));
  insertEventOrdered(list, ev(3));
  assert.deepEqual(list.map((e) => e.Seq), [1, 2, 3]);
});

test('insertEventOrdered: 乱序到达时插到正确位置（回放与实时交错）', () => {
  // 模拟：先回放到 Seq 5，随后实时事件 Seq 3 晚到（用户点开会话时的典型时序）
  const list: any[] = [ev(1), ev(2), ev(5)];
  insertEventOrdered(list, ev(3));
  assert.deepEqual(list.map((e) => e.Seq), [1, 2, 3, 5]);
  insertEventOrdered(list, ev(4));
  assert.deepEqual(list.map((e) => e.Seq), [1, 2, 3, 4, 5]);
});

test('insertEventOrdered: 重复序号丢弃（回放已含该事件，实时又收到）', () => {
  const list: any[] = [ev(1), ev(2, '原始'), ev(3)];
  const added = insertEventOrdered(list, ev(2, '重复'));
  assert.equal(added, false, '重复事件应被丢弃');
  assert.equal(list.length, 3);
  // 保留的是**先到的**那条，不被后来者覆盖（回放文件为权威源）
  assert.equal(list[1].Content, '原始');
});

test('insertEventOrdered: 中间位置重复也能识别（极端乱序）', () => {
  const list: any[] = [ev(1), ev(4), ev(7)];
  insertEventOrdered(list, ev(5));
  assert.equal(list.map((e) => e.Seq).join(','), '1,4,5,7');
  // 再插一条已存在于中部的 Seq=4
  const added = insertEventOrdered(list, ev(4));
  assert.equal(added, false);
  assert.equal(list.length, 4);
});

test('insertEventOrdered: 序号为 0 的事件直接追加（控制器负责补序号）', () => {
  const list: any[] = [ev(1), ev(2)];
  insertEventOrdered(list, ev(0, '无序号'));
  assert.equal(list.length, 3);
  assert.equal(list[2].Content, '无序号');
  // 负数/NaN 同样按追加处理，不参与排序
  insertEventOrdered(list, ev(-1, '负数'));
  insertEventOrdered(list, { Content: '缺字段' } as any);
  assert.equal(list.length, 5);
});

test('insertEventOrdered: 空数组与首条', () => {
  const list: any[] = [];
  assert.equal(insertEventOrdered(list, ev(10)), true);
  assert.deepEqual(list.map((e) => e.Seq), [10]);
});

test('insertEventsOrdered: 批量插入并去重，返回实际插入数', () => {
  const list: any[] = [ev(2)];
  const n = insertEventsOrdered(list, [ev(1), ev(2), ev(3), null as any]);
  assert.equal(n, 2, '重复的 Seq=2 与 null 不计入');
  assert.deepEqual(list.map((e) => e.Seq), [1, 2, 3]);
  // 非法输入不应抛错
  assert.equal(insertEventsOrdered(list, undefined), 0);
  assert.equal(insertEventsOrdered(list, null), 0);
});

test('normalizeHistoryEvents: 按 Seq 排序并丢弃无序号坏记录', () => {
  const raw: any[] = [ev(3), ev(1), { Content: '缺 Seq' } as any, ev(2)];
  const out = normalizeHistoryEvents(raw);
  assert.deepEqual(out.map((e) => e.Seq), [1, 2, 3]);
  // 非数组输入安全返回空
  assert.deepEqual(normalizeHistoryEvents(null as any), []);
  assert.deepEqual(normalizeHistoryEvents(undefined as any), []);
});

test('normalizeHistoryEvents: 相同 Seq 保持原有相对次序（稳定排序）', () => {
  const raw: any[] = [
    { Seq: 1, Content: 'a' },
    { Seq: 1, Content: 'b' },
    { Seq: 2, Content: 'c' },
  ];
  const out = normalizeHistoryEvents(raw);
  assert.deepEqual(out.map((e) => e.Content), ['a', 'b', 'c']);
});

test('回放 + 实时混合：用户消息不重复且位置正确（端到端时序）', () => {
  // ① 用户点开会话 → 发起回放；② 回包到达前，实时事件先到（用户刚发的消息 Seq=8）
  const list: any[] = [];
  insertEventOrdered(list, ev(8, '用户消息'));
  // ③ 回放到达（含到 Seq 7 的历史，不含 Seq 8 —— 文件写入有延迟）
  insertEventsOrdered(list, [ev(6), ev(7)]);
  assert.equal(list.filter((e) => e.Seq === 8).length, 1, '用户消息只应有一条');
  assert.deepEqual(list.map((e) => e.Seq), [6, 7, 8], '用户消息应排在历史之后');
  // ④ 若回放稍后也包含了 Seq 8（文件已刷盘），再次插入不得产生第二条
  const added = insertEventOrdered(list, ev(8, '用户消息'));
  assert.equal(added, false);
  assert.equal(list.filter((e) => e.Seq === 8).length, 1);
});

// ── action 标签按「动作来源」区分（2026-09-16） ───────────────────────────────
// 背景：审计「自动构建 POC」阶段真实外发 HTTP 请求，其 action 事件此前 tool 传空 →
// 界面上「调用工具」后是个空胶囊（用户实测反馈）。它**不是模型选的工具**，
// 故用 Kind 标出来源、区分渲染。

test('actionLabelOf：普通工具调用仍显示「调用工具」', () => {
  assert.equal(actionLabelOf({ Tool: 'browser_get_text' }), '调用工具');
  assert.equal(actionLabelOf({ Tool: 'http_request', Kind: '' }), '调用工具', '空 Kind = 普通调用');
  assert.equal(actionLabelOf(null), '调用工具');
  assert.equal(actionLabelOf(undefined), '调用工具');
});

test('actionLabelOf：审计自动构建 POC 显示「构建 POC」', () => {
  assert.equal(actionLabelOf({ Kind: AI_EVENT_KIND_AUDIT_POC, Tool: 'http_request' }), '构建 POC');
});

test('actionLabelOf：未知 Kind 回落「调用工具」（不显示空标签）', () => {
  assert.equal(actionLabelOf({ Kind: 'some_future_kind' }), '调用工具');
});

test('isAuditPocAction：仅 audit_poc 为真', () => {
  assert.equal(isAuditPocAction({ Kind: AI_EVENT_KIND_AUDIT_POC }), true);
  assert.equal(isAuditPocAction({ Kind: '' }), false);
  assert.equal(isAuditPocAction({}), false);
  assert.equal(isAuditPocAction(null), false);
});

test('Kind 常量与 Go 侧取值一致（镜像约束）', () => {
  // 三端逐字一致：AiAgent confType/AiType.go、控制器 config/AiAgent.go、本文件
  assert.equal(AI_EVENT_KIND_AUDIT_POC, 'audit_poc');
});
