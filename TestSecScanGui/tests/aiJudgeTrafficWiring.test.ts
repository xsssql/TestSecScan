/**
 * LLM 安全审查器 + 流量拦截监控 跨层接线护栏（2027-01-01，AI-ARTEX 融合第五轮）
 *
 * 两个加固开关默认关：GUI「安全加固」tab 的默认徽标必须与代理侧 hardSwitch 的默认值一致，
 * 否则用户看到"已开启"而代理实际没开（或反之）。手法同 aiRiskScoreWiring.test.ts（读源码断言）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

test('两个开关代理侧默认关，GUI 默认徽标也是关', () => {
  const judge = read('../../TestSecScanAiAgent/aiAgent/llm_judge.go');
  assert.ok(judge.includes('hardSwitch(envLlmJudge, "llmJudge", false)'), 'LLM 安全审查器默认值不是关');
  const guard = read('../../TestSecScanAiAgent/aiAgent/traffic_guard.go');
  assert.ok(guard.includes('hardSwitch(envTrafficGuard, "trafficGuard", false)'), '流量拦截监控默认值不是关');
  const hardening = read('../src/components/subcomponent/AiAgent/HardeningTab.vue');
  assert.ok(hardening.includes("key: 'llmJudge', defaultOn: false"), '安全加固 tab 缺 llmJudge 开关或默认徽标不是关');
  assert.ok(hardening.includes("key: 'trafficGuard', defaultOn: false"), '安全加固 tab 缺 trafficGuard 开关或默认徽标不是关');
  assert.ok(hardening.includes('llmJudge: false, trafficGuard: false'), '安全加固 tab 的初始状态不是关');
});

test('加固配置结构体带两个新字段（控制器透传，缺字段 → GUI 保存后代理读不到）', () => {
  const agentType = read('../../TestSecScanAiAgent/confType/AiType.go');
  assert.ok(agentType.includes('LlmJudge string `json:"llmJudge,omitempty" yaml:"llmJudge,omitempty"`'), 'AiHardeningConfig 缺 LlmJudge');
  assert.ok(agentType.includes('TrafficGuard string `json:"trafficGuard,omitempty" yaml:"trafficGuard,omitempty"`'), 'AiHardeningConfig 缺 TrafficGuard');
  const hardening = read('../../TestSecScanAiAgent/aiAgent/hardening.go');
  assert.ok(hardening.includes('return c.LlmJudge') && hardening.includes('return c.TrafficGuard'), 'hardening.go 未接线两个新字段');
});

test('文案键中英齐全', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const get = (o: any, k: string) => k.split('.').reduce((x: any, s: string) => x?.[s], o);
  for (const k of ['AiHardening.Switch.LlmJudge.Title', 'AiHardening.Switch.LlmJudge.Desc', 'AiHardening.Switch.TrafficGuard.Title', 'AiHardening.Switch.TrafficGuard.Desc']) {
    assert.ok(typeof get(cn, k) === 'string' && get(cn, k).length > 0, `cn 缺 ${k}`);
    assert.ok(typeof get(en, k) === 'string' && get(en, k).length > 0, `en 缺 ${k}`);
  }
});
