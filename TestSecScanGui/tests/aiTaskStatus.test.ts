/**
 * AI 任务状态/进度聚合单元测试（回归 2026-09-12 的"2 完成 + 1 失败 显示成 3 失败"缺陷）
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
// 被测 .ts 模块的文案由 i18nText 的 tt() 取：单测里注入 cn 版翻译器，
// 让「断言中文值」的用例与中文环境下的实际渲染口径一致（必须排在被测模块之前）。
useCnTranslator();
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  aiStatusOf,
  aiTaskStatusCell,
  aiTaskStatusIntText,
  aiTaskStatusIntClass,
  aiOverallPercent,
  aiOverallStatus,
  aiSessionCompletion,
  aiNormStatus,
  shouldAlertOnTaskError,
} from '../src/components/js/utils/aiTaskStatus.ts';

const item = (status: string, percent?: number) => ({ sessionId: status + Math.random(), status, lastProgress: percent === undefined ? undefined : { percent } });

test('aiStatusOf: 2 已完成 + 1 失败 应按计数汇总（回归：不得显示"失败"覆盖全部）', () => {
  const r = aiStatusOf([item('done'), item('done'), item('failed')]);
  assert.equal(r.label, '2 已完成 · 1 失败');
  // 配色取最高优先级实际状态：失败(3) 高于 完成(4) → 红
  assert.equal(r.cls, 'ai-st-failed');
});

test('aiStatusOf: 有运行中会话时配色为运行中', () => {
  const r = aiStatusOf([item('done'), item('running', 60)]);
  assert.equal(r.cls, 'ai-st-running');
  assert.equal(r.label, '1 分析中 · 1 已完成'); // 同数量按优先级：活动状态在前
});

test('aiStatusOf: 无会话为「无 AI」', () => {
  const r = aiStatusOf([]);
  assert.equal(r.label, '无 AI');
  assert.equal(r.cls, 'ai-none');
});

test('aiStatusOf: 历史值 completed/pending 归一到 done/queued', () => {
  const r = aiStatusOf([item('completed'), item('pending')]);
  assert.equal(r.label, '1 排队中 · 1 已完成'); // 同数量按优先级：排队在前
});

test('aiSessionCompletion: 终态都算已跑完=100，运行中取上报进度', () => {
  assert.equal(aiSessionCompletion(item('done')), 100);
  assert.equal(aiSessionCompletion(item('failed')), 100);
  assert.equal(aiSessionCompletion(item('stopped')), 100);
  assert.equal(aiSessionCompletion(item('running', 42)), 42);
  assert.equal(aiSessionCompletion(item('running')), 50);
  assert.equal(aiSessionCompletion(item('queued')), 10);
});

test('aiOverallPercent: 2 完成(100) + 1 失败(100) = 100（都跑完了）', () => {
  assert.equal(aiOverallPercent([item('done'), item('done'), item('failed')]), 100);
});

test('aiOverallPercent: 1 完成(100) + 1 运行中(0) = 50', () => {
  assert.equal(aiOverallPercent([item('done'), item('running', 0)]), 50);
});

test('aiOverallPercent: 空会话 = 0；aiOverallStatus 空 = pending', () => {
  assert.equal(aiOverallPercent([]), 0);
  assert.equal(aiOverallStatus([]), 'pending');
});

test('aiNormStatus 归一', () => {
  assert.equal(aiNormStatus('completed'), 'done');
  assert.equal(aiNormStatus('pending'), 'queued');
  assert.equal(aiNormStatus('running'), 'running');
  assert.equal(aiNormStatus(''), 'unknown');
});

// ── 任务级 AI 状态持久化字段（webScanTask.AiStatus，2026-09-13 新增） ──

test('aiTaskStatusIntText/Class: 0~5 全覆盖，未知归未触发', () => {
  assert.equal(aiTaskStatusIntText(0), '未触发');
  assert.equal(aiTaskStatusIntText(1), '排队中');
  assert.equal(aiTaskStatusIntText(2), '执行中');
  assert.equal(aiTaskStatusIntText(3), '已完成');
  assert.equal(aiTaskStatusIntText(4), '失败');
  assert.equal(aiTaskStatusIntText(5), '已停止');
  assert.equal(aiTaskStatusIntText(9), '未触发');
  assert.equal(aiTaskStatusIntClass(2), 'ai-st-running');
  assert.equal(aiTaskStatusIntClass(3), 'ai-st-done');
  assert.equal(aiTaskStatusIntClass(5), 'ai-st-stopped');
  assert.equal(aiTaskStatusIntClass(0), 'ai-none');
});

test('aiTaskStatusCell: 有会话时用实时聚合（持久化字段不覆盖）', () => {
  const r = aiTaskStatusCell([item('done'), item('failed')], 2);
  assert.equal(r.cls, 'ai-st-failed'); // 聚合结论优先，不被 AiStatus=2 覆盖
  assert.equal(r.label, '1 失败 · 1 已完成'); // 同数量按状态优先级：失败在前
});

test('aiTaskStatusCell: 无会话时回退持久化 AiStatus', () => {
  assert.deepEqual(aiTaskStatusCell([], 1), { label: '排队中', cls: 'ai-st-queued' });
  assert.deepEqual(aiTaskStatusCell([], 2), { label: '执行中', cls: 'ai-st-running' });
  assert.deepEqual(aiTaskStatusCell([], 5), { label: '已停止', cls: 'ai-st-stopped' });
});

test('aiTaskStatusCell: 无会话且 AiStatus 未触发/缺失 → 无 AI', () => {
  assert.deepEqual(aiTaskStatusCell([], 0), { label: '无 AI', cls: 'ai-none' });
  assert.deepEqual(aiTaskStatusCell([], undefined), { label: '无 AI', cls: 'ai-none' });
  assert.deepEqual(aiTaskStatusCell([], NaN), { label: '无 AI', cls: 'ai-none' });
});

test('aiTaskStatusCell: 勾了 AI 但会话未建立 → 待启动', () => {
  assert.deepEqual(aiTaskStatusCell([], 0, true), { label: '待启动', cls: 'ai-st-queued' });
  assert.deepEqual(aiTaskStatusCell([], undefined, true), { label: '待启动', cls: 'ai-st-queued' });
  // 已持久化状态优先于「待启动」
  assert.deepEqual(aiTaskStatusCell([], 2, true), { label: '执行中', cls: 'ai-st-running' });
  // 未勾 AI 仍是无 AI
  assert.deepEqual(aiTaskStatusCell([], 0, false), { label: '无 AI', cls: 'ai-none' });
  // 有会话时实时聚合优先
  assert.equal(aiTaskStatusCell([item('running', 50)], 0, true).cls, 'ai-st-running');
});

// ── AiTaskError 是否弹窗（2026-09-16） ────────────────────────────────────────
// 用户要求："当这个会话完成或失败的时候不要弹 $alert 这种提示……因为现在本身任务会话里面
// 已经有失败的原因了"。只有"会话根本不存在"的场景才需要弹窗。

test('会话终态失败（带 SessionId）不弹窗——原因在会话里可见', () => {
  // 这是用户抱怨的那一类：AiAgent 跑完/熔断/超时后控制器补发的 AiTaskError
  assert.equal(shouldAlertOnTaskError({
    SessionId: 'aitask-abc', TaskIde: 'task-1', ErrorMsg: '已达到单任务 token 预算上限',
  }), false);
});

test('任务下发失败 / 自由会话创建失败（无 SessionId）仍弹窗——没有会话可承载原因', () => {
  // 这两种来自 startAiTask 报错与 Adhoc 创建失败：会话没建起来，界面上没别处能显示原因
  assert.equal(shouldAlertOnTaskError({
    SessionId: '', TaskIde: 'task-1', ErrorMsg: '读取审计包失败',
  }), true, 'TaskIde 有值但无 SessionId 仍应弹窗（不能用任务 ID 当判据）');
  assert.equal(shouldAlertOnTaskError({
    SessionId: '', TaskIde: '', ErrorMsg: '自由会话创建失败',
  }), true);
});

test('SessionId 为空白字符串同样按"无会话"处理', () => {
  assert.equal(shouldAlertOnTaskError({ SessionId: '   ', ErrorMsg: 'x' }), true);
  assert.equal(shouldAlertOnTaskError({ SessionId: ' aitask-1 ' }), false, '两端空白应被 trim');
});

test('空负载不弹窗（不是错误消息，不应打扰用户）', () => {
  assert.equal(shouldAlertOnTaskError(null), false);
  assert.equal(shouldAlertOnTaskError(undefined), false);
});
