/**
 * 风险分弹窗 跨层接线护栏（2026-12-20，AI-ARTEX 融合第三轮补缺）
 *
 * 由来：第二轮 R10 的风险分只在确认事件的文本里拼了一句话，弹窗本体不显示分数。
 * 现在分数与理由走结构化字段：代理 confType ↔ 控制器 config 的 AiProgressEvent（逐字镜像）→ GUI 两处事件映射 → 弹窗。
 * 手法同 aiScopeRequestWiring.test.ts（读源码断言，不起 Electron）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');
const panel = read('../src/components/AiAgentPanel.vue');
const agentType = read('../../TestSecScanAiAgent/confType/AiType.go');
const ctlType = read('../../TestSecController/config/AiAgent.go');

test('两端事件结构体都带风险分字段，且 json 标签一致（标签不一致 → 字段到不了 GUI）', () => {
  for (const [name, src] of [['AiAgent confType', agentType], ['控制器 config', ctlType]] as const) {
    assert.ok(src.includes('RiskScore   int      `json:"RiskScore,omitempty"`'), `${name} 缺 RiskScore`);
    assert.ok(src.includes('RiskReasons []string `json:"RiskReasons,omitempty"`'), `${name} 缺 RiskReasons`);
  }
});

test('确认事件带结构化风险分，评分默认开且可关', () => {
  const agent = read('../../TestSecScanAiAgent/aiAgent/Agent.go');
  assert.ok(agent.includes('PendingActionId: pendingId, RiskScore: riskScore, RiskReasons: riskReasons,'), 'confirm_request 事件未带风险分');
  const risk = read('../../TestSecScanAiAgent/aiAgent/risk_score.go');
  assert.ok(risk.includes('hardSwitch(envRiskScore, "riskScore", true)'), '风险评分默认值不是开');
  const hardening = read('../src/components/subcomponent/AiAgent/HardeningTab.vue');
  assert.ok(hardening.includes("key: 'riskScore', defaultOn: true"), '安全加固 tab 的默认徽标与代理侧不一致');
});

test('实时与历史两条事件映射都带风险分（漏一条 → 回看历史时弹窗没有分数）', () => {
  assert.equal((panel.match(/RiskScore: [dx]\.RiskScore \|\| 0,/g) || []).length, 2, '实时/历史映射未各带一次 RiskScore');
  assert.equal((panel.match(/RiskReasons: Array\.isArray\([dx]\.RiskReasons\) \? [dx]\.RiskReasons : \[\]/g) || []).length, 2, '实时/历史映射未各带一次 RiskReasons');
  assert.ok(panel.includes('riskScore: ev.RiskScore || 0,'), 'confirm_request 事件未把分数写进弹窗状态');
  assert.ok(panel.includes("v-if=\"confirmDialog.riskScore > 0\""), '评分未开启时不应渲染风险块');
});

test('文案键中英齐全，且代理侧每条理由都有对应翻译', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const get = (o: any, k: string) => k.split('.').reduce((x: any, s: string) => x?.[s], o);
  for (const k of ['AiAgent.Page.RiskScore', 'AiAgent.Page.RiskLevel.High', 'AiAgent.Page.RiskLevel.Medium', 'AiAgent.Page.RiskLevel.Low']) {
    assert.ok(get(cn, k) && get(en, k), `文案键缺失：${k}`);
  }
  const reasonsCn = get(cn, 'AiAgent.Page.RiskReason');
  const reasonsEn = get(en, 'AiAgent.Page.RiskReason');
  assert.deepEqual(Object.keys(reasonsCn).sort(), Object.keys(reasonsEn).sort(), '中英理由键不一致');
  // 代理侧规则表里的理由文字必须都在映射表里，否则英文界面回落中文
  const risk = read('../../TestSecScanAiAgent/aiAgent/risk_score.go');
  const labels = new Set<string>();
  for (const m of risk.matchAll(/\), \d+, "([^"]+)"\}/g)) labels.add(m[1]);
  for (const m of risk.matchAll(/"(命令执行类工具|写入文件) \+/g)) labels.add(m[1]);
  assert.ok(labels.size >= 10, '规则表理由提取失效');
  const mapped = Object.values({ ...reasonsCn });
  for (const label of labels) assert.ok(mapped.includes(label), `理由「${label}」没有语言包条目`);
});

test('面板里实际用到的风险文案键都在语言包里', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const flat = (o: any, pre = ''): string[] => Object.entries(o).flatMap(([k, v]) =>
    v && typeof v === 'object' ? flat(v, pre + k + '.') : [pre + k]);
  const keys = flat(cn);
  for (const k of ['AiAgent.Page.RiskScore', 'AiAgent.Page.RiskLevel.High', 'AiAgent.Page.RiskReason.WriteMethod']) {
    assert.ok(keys.includes(k), `面板用了语言包没有的键 ${k}`);
  }
});
