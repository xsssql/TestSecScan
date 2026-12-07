/**
 * 「思考内容已隐藏」提示文案 单元测试（2026-09-17）
 *
 * 由来（用户实测反馈）："我把思考过程关闭以后，整个会话过程里面就再也没有新的会话气泡显示了，
 * 一直停留在「思考过程显示已关闭」那里"。
 *
 * 核查结论：关掉开关后 AiAgent 仍照常推理/推工具调用，只是不再推 `thought_delta`；
 * 而推理模型的 `reply.Content` 常为空 → "纯思考阶段"确实一个可见气泡都没有。
 * 这不是流断，但界面必须说清（否则用户无法区分"AI 在思考"与"界面卡死"）。
 *
 * 本文件验收这条提示的**文案与分级**：短时静默=中性、长时静默=警告 + 可操作建议。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  reasoningSilentHint,
  fmtSilentDuration,
  REASONING_SILENT_WARN_SEC,
} from '../src/components/js/utils/aiReasoningHint.ts';

test('fmtSilentDuration: 秒/分 的可读化（含边界）', () => {
  assert.equal(fmtSilentDuration(0), '0 秒');
  assert.equal(fmtSilentDuration(12), '12 秒');
  assert.equal(fmtSilentDuration(59), '59 秒');
  assert.equal(fmtSilentDuration(60), '1 分');
  assert.equal(fmtSilentDuration(65), '1 分 5 秒');
  assert.equal(fmtSilentDuration(125), '2 分 5 秒');
  // 异常入参不得抛出（NaN / 负数来自计时器或时钟回拨）
  assert.equal(fmtSilentDuration(NaN as any), '0 秒');
  assert.equal(fmtSilentDuration(-5), '0 秒');
});

test('reasoningSilentHint: 短时静默是中性说明（不吓人）', () => {
  const h = reasoningSilentHint(0);
  assert.equal(h.level, 'info');
  assert.ok(h.text.includes('思考内容已隐藏'), '必须点明"已隐藏"，否则用户以为流断了');
  assert.ok(h.text.includes('模型推理中'), '必须点明模型仍在推理（关开关不影响推理）');
  assert.ok(h.text.includes('已静默 0 秒'), '给出静默时长：' + h.text);

  assert.equal(reasoningSilentHint(REASONING_SILENT_WARN_SEC - 1).level, 'info');
});

test('reasoningSilentHint: 长时间静默转警告并给出可操作建议', () => {
  const h = reasoningSilentHint(REASONING_SILENT_WARN_SEC);
  assert.equal(h.level, 'warn', '达到阈值必须转警告（否则长时间无输出仍一片安静）');
  assert.ok(h.text.includes('已静默 1 分 30 秒'), '时长口径：' + h.text);
  assert.ok(h.text.includes('模型响应较慢') || h.text.includes('流式推送已停'),
    '要说明两种可能原因，不把责任单方面推给用户：' + h.text);
  assert.ok(h.text.includes('点上方图标可恢复显示'), '给出可操作建议：' + h.text);
});

test('阈值与事件流的打字机停顿看门狗同口径（90s）', () => {
  assert.equal(REASONING_SILENT_WARN_SEC, 90);
});
