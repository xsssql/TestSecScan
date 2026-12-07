/**
 * LLM 重试配置表单独元测试（2026-09-16）
 *
 * 用户诉求（原话要点）："如果 LLM 现在这种错误，需要增加重试次数，重试次数默认 10 次，
 * 每次间隔 6 秒，用户可以在重试的过程中切换模型，或者终止重试次数。"
 *
 * GUI 这一侧最容易出错的是**"0 被当成缺省"**：`llmRetryCount` / `llmRetryIntervalSec`
 * 的 0 都是有效取值（0=不重试、0=不等待），一旦按"假值即默认"处理，用户设 0 保存后又变回
 * 10/6（`tokenBudget` 的 200000 就是这么被踩过的）。故本文件用源码级护栏固定三件事：
 *  1. 表单缺省值 = 10 次 / 6 秒，且与控制器 yaml 缺省一致；
 *  2. 缺省判定用 `undefined/null/''`，**0 原样保留**（载入与保存两处都要）；
 *  3. 提示文案必须告诉用户"重试期间可切换模型 / 可停止"（否则这个能力等于没暴露）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const settings = readFileSync(p('../src/components/subcomponent/AiAgent/AiAgentSettings.vue'), 'utf8');
const aiType = readFileSync(p('../../TestSecScanAiAgent/confType/AiType.go'), 'utf8');
const ctlCfg = readFileSync(p('../../TestSecController/config/AiAgent.go'), 'utf8');
/** 语言键 → 中文值（i18n 迁移后提示文案不再内联，断言改为"键 + 中文值"，语义要求不变） */
const CN_JSON = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
const cnOf = (key: string) => key.split('.').reduce<any>((a, k) => (a ? a[k] : undefined), CN_JSON);
const ctlDefaults = readFileSync(p('../../TestSecController/service/AiConfig.go'), 'utf8');

test('表单：默认 10 次 / 6 秒，且两项都可编辑', () => {
  assert.ok(/llmRetryCount: 10, llmRetryIntervalSec: 6/.test(settings),
    '表单缺省值应为 10 次 / 6 秒（用户明确要求）');
  assert.ok(settings.includes('v-model.number="form.agent.llmRetryCount"'), '缺少「LLM 重试次数」输入框');
  assert.ok(settings.includes('v-model.number="form.agent.llmRetryIntervalSec"'), '缺少「重试间隔(秒)」输入框');
  // 输入范围与后端硬上限一致（50 次 / 120 秒）
  assert.ok(/v-model.number="form\.agent\.llmRetryCount"[^>]*max="50"/.test(settings), '重试次数上限应为 50');
  assert.ok(/v-model.number="form\.agent\.llmRetryIntervalSec"[^>]*max="120"/.test(settings), '重试间隔上限应为 120 秒');
});

test('表单：缺省用 undefined/null/空串判定，显式 0 必须原样保留（不能按假值当默认）', () => {
  // 载入（watch immediate）：两处缺省判定
  const load = settings.slice(settings.indexOf('const lrcRaw'), settings.indexOf('const lrcRaw') + 700);
  assert.ok(/lrcRaw === undefined \|\| lrcRaw === null \|\| lrcRaw === ''/.test(load),
    '重试次数缺省判定未用 undefined/null/空串 —— 0 会被当成缺省（用户设 0 一保存又变 10）');
  assert.ok(/lriRaw === undefined \|\| lriRaw === null \|\| lriRaw === ''/.test(load),
    '重试间隔缺省判定同上');
  assert.ok(/Math\.max\(0, Math\.min\(50, Math\.floor\(Number\(lrcRaw\)\)\)\)/.test(load), '重试次数载入未收敛到 0~50');
  assert.ok(/Math\.max\(0, Math\.min\(120, Math\.floor\(Number\(lriRaw\)\)\)\)/.test(load), '重试间隔载入未收敛到 0~120');
  // 保存：同样保留 0
  const save = settings.slice(settings.indexOf('const lrc = Number('), settings.indexOf('const lrc = Number(') + 400);
  assert.ok(/Math\.max\(0, Math\.min\(50, Math\.floor\(lrc\)\)\)/.test(save), '保存时重试次数未保留 0 / 未收敛');
  assert.ok(/Math\.max\(0, Math\.min\(120, Math\.floor\(lri\)\)\)/.test(save), '保存时重试间隔未保留 0 / 未收敛');
  // 反面：不得出现"假值即默认"的写法（`|| 10` 这类回落会把显式 0 吃掉）
  assert.ok(!/\|\|\s*10\b/.test(save), '保存路径不应把 0 当假值回落成 10');
  assert.ok(!/\|\|\s*6\b/.test(save), '保存路径不应把 0 当假值回落成 6');
});

test('提示文案：说清默认值、0 的含义、以及"可切模型 / 可停止"', () => {
  // i18n 迁移后提示改为语言键（AiSet.Hint.LlmRetry）：断言键被引用 + 中文值含全部要点。
  // 语义要求不变：用户必须能从中知道默认重试 10 次 / 间隔 6 秒、0 的含义、可切模型可停止。
  assert.ok(settings.includes("t('AiSet.Hint.LlmRetry')"), '重试提示未引用语言键 AiSet.Hint.LlmRetry');
  const tip = String(cnOf('AiSet.Hint.LlmRetry') || '');
  assert.ok(tip.length > 50, '提示文案为空或过短（AiSet.Hint.LlmRetry）');
  for (const want of ['默认失败后再重试 10 次', '6 秒', '0=不重试', '切换到其它模型', '停止']) {
    assert.ok(tip.includes(want), `重试提示缺少「${want}」—— 用户无从知道这个能力怎么用`);
  }
  assert.ok(tip.includes('不重试'), '应说明确定性错误不重试');
});

test('三端配置镜像：字段名与默认值一致（控制器 mirror / AiAgent confType / 控制器缺省层）', () => {
  for (const [name, src] of [['AiAgent confType', aiType], ['控制器 config', ctlCfg]] as const) {
    assert.ok(src.includes('LlmRetryCount int `json:"llmRetryCount" yaml:"llmRetryCount"`'),
      `${name} 缺 LlmRetryCount（两端镜像约束）`);
    assert.ok(src.includes('LlmRetryIntervalSec int `json:"llmRetryIntervalSec" yaml:"llmRetryIntervalSec"`'),
      `${name} 缺 LlmRetryIntervalSec（两端镜像约束）`);
  }
  // 缺省值只在控制器缺省层给（引擎侧 0 = 不重试，不能自己臆造默认）
  assert.ok(ctlDefaults.includes('getAiYamlInt("ai.agent.llmRetryCount", 10)'), '控制器缺省层应为 10 次');
  assert.ok(ctlDefaults.includes('getAiYamlInt("ai.agent.llmRetryIntervalSec", 6)'), '控制器缺省层应为 6 秒');
});
