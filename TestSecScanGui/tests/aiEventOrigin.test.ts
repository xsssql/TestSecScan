/**
 * 会话过程「聊天框式左右分栏 + 来源标签」护栏（2026-09-17）
 *
 * 用户诉求（原话要点）："现在这个会话过程里面完全看不到哪些是系统发送的，哪些内容是 AI 回复或 AI 操作的，
 * 应该像聊天框那种：左侧显示的是 AI 回复或 AI 操作的过程，靠右显示的是系统自动发送的或人工干预发送的
 * 信息并打上对应的标签"。
 *
 * 判定逻辑收在纯函数 aiEventOrigin.ts 里（本仓库既有约定：判定收纯函数 + 单测覆盖），
 * 这里既覆盖判定本身，也盯住"模板真的按它左右分栏并打标签"——否则改了函数但界面没接上，用户照样看不出来。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

import { eventOrigin, eventSide } from '../src/components/js/utils/aiEventOrigin.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const panel = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8');

test('AI 自主过程事件一律靠左（thought/thought_delta/action/observation/screenshot）', () => {
  for (const t of ['thought', 'thought_delta', 'action', 'observation', 'screenshot']) {
    const o = eventOrigin({ Type: t });
    assert.equal(o.side, 'ai', `${t} 应归 AI 侧`);
    assert.ok(o.label && o.hint, `${t} 应有标签与说明`);
  }
});

test('系统自动发送的信息靠右（info/warn/error/confirm_request）', () => {
  for (const t of ['info', 'warn', 'error', 'confirm_request']) {
    assert.equal(eventOrigin({ Type: t }).side, 'system', `${t} 应归系统侧`);
  }
  // 需要人工确认的提示也要一眼看出是"系统在问你"
  assert.match(eventOrigin({ Type: 'confirm_request' }).label, /人工确认/);
});

test('人工干预靠右且标签写「人工干预」（用户发的引导语）', () => {
  const o = eventOrigin({ Type: 'user_hint' });
  assert.equal(o.side, 'human');
  assert.equal(o.label, '人工干预');
});

test('系统自动发起的动作优先判为系统侧（Kind=audit_poc 覆盖 action）', () => {
  const o = eventOrigin({ Type: 'action', Kind: 'audit_poc' });
  assert.equal(o.side, 'system', '审计自动构建 POC 不是模型自主选择的工具，应与普通工具调用区分');
  assert.match(o.label, /审计自动POC/);
  // 普通 action（Kind 空）仍是 AI 侧
  assert.equal(eventOrigin({ Type: 'action', Kind: '' }).side, 'ai');
});

test('里程碑埋点（Kind=ms.*）判为系统侧', () => {
  assert.equal(eventOrigin({ Type: 'info', Kind: 'ms.audit_scan' }).side, 'system');
  assert.equal(eventOrigin({ Type: 'action', Kind: 'ms.poc_build' }).side, 'system');
});

test('未知/缺失类型不崩且默认 AI 侧（宁可少标也不错标）', () => {
  assert.equal(eventOrigin({ Type: 'unknown_type' }).side, 'ai');
  assert.equal(eventOrigin({}).side, 'ai');
  assert.equal(eventOrigin(null).side, 'ai');
  assert.equal(eventOrigin(undefined).side, 'ai');
  assert.equal(eventSide({ Type: 'observation' }), 'ai');
});

test('模板确实按侧分栏并打来源徽标（不是只改了判定函数）', () => {
  assert.ok(panel.includes("class=\"ai-event-row\""), '事件未包在 .ai-event-row 里');
  assert.ok(panel.includes("'evrow-' + item.origin.side"), '未按来源侧加左右分栏类');
  assert.ok(panel.includes("'origin-' + item.origin.side"), '未渲染来源徽标');
  assert.ok(panel.includes('{{ item.origin.label }}'), '来源徽标未显示标签文案');
  assert.ok(panel.includes("from '@/components/js/utils/aiEventOrigin'"), '未引入来源判定纯函数');
  // 每次 push 渲染项都要带 origin（漏一处就会出现"没标签/没分栏"的事件）
  const pushes = panel.match(/out\.push\(\{ type: '(event|fold)'/g) || [];
  const withOrigin = panel.match(/origin: eventOrigin\(/g) || [];
  assert.equal(pushes.length, withOrigin.length,
    `渲染项数量与带 origin 的数量不一致（${pushes.length} vs ${withOrigin.length}）——有事件会漏分栏`);
  // CSS 必须存在左右对齐规则
  assert.ok(/\.evrow-ai\s*\{[^}]*flex-start/.test(panel), '缺少 AI 侧左对齐样式');
  assert.ok(/\.evrow-system[^{]*\{[^}]*flex-end/.test(panel), '缺少系统侧右对齐样式');
});
