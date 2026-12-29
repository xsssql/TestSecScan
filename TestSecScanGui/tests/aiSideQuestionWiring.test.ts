/**
 * 支线提问入口 跨层接线护栏（2026-12-20，AI-ARTEX 融合第三轮补缺）
 *
 * 由来：第二轮 R10 的支线提问只有 MCP 工具，界面上没有入口。现在会话过程页有一条提问栏：
 * GUI 发 GuiSideQuestion → 控制器 TcpGuiData 分支 → aiSideQuestionAsk → AiAgent。
 * 手法同 aiScopeRequestWiring.test.ts（读源码断言，不起 Electron）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');
const panel = read('../src/components/AiAgentPanel.vue');

test('GUI 发出的指令在控制器有常量与处理分支（否则是"幽灵指令"）', () => {
  const ctlType = read('../../TestSecController/config/AiAgent.go');
  assert.ok(ctlType.includes('AiCmdGuiSideQuestion = "GuiSideQuestion"'), '指令常量与 GUI 发出的名字不一致');
  assert.ok(read('../../TestSecController/dispatch/TcpGuiData.go').includes('conf.AiCmdGuiSideQuestion') &&
    read('../../TestSecController/dispatch/TcpGuiData.go').includes('fun.GuiSideQuestion('), '控制器缺少 GuiSideQuestion 处理分支');
});

test('提问请求带会话与问题，回包按 c2 与当前会话过滤', () => {
  assert.ok(panel.includes("{ CommandA: 'GuiSideQuestion', Data: { SessionId: currentSessionId.value, Question: q } }"), '请求字段与控制器不一致');
  assert.ok(panel.includes("if (c2 !== 'GuiSideQuestion' || !data) return"), '回包未按 c2 过滤');
  assert.ok(panel.includes('d.SessionId !== currentSessionId.value'), '回包未按当前会话过滤（会串到别的会话的问答）');
  assert.ok(panel.includes("tcpBus.on('GuiSideQuestion', handleSideQuestion, false)"), '未订阅回包');
  // 忙碌期间不能再问（同一会话同一时刻只回答一个问题）
  assert.ok(panel.includes('if (!q || sideQBusy.value || !currentSessionId.value) return'), '忙碌/无会话时仍可提问');
  assert.ok(panel.includes(':disabled="sideQBusy || !sideQText.trim()"'), '按钮未在忙碌/空问题时禁用');
  // 切换会话清空问答
  assert.ok(panel.includes('watch(currentSessionId, () => { sideQa.value = []; sideQBusy.value = false })'), '切换会话未清空问答');
});

test('支线提问默认开且可关（默认关会让入口形同虚设）', () => {
  const agent = read('../../TestSecScanAiAgent/aiAgent/side_question.go');
  assert.ok(agent.includes('hardSwitch(envSideQuestion, "sideQuestion", true)'), '代理侧支线提问默认值不是开');
  const hardening = read('../src/components/subcomponent/AiAgent/HardeningTab.vue');
  assert.ok(hardening.includes("key: 'sideQuestion', defaultOn: true"), '安全加固 tab 的默认徽标与代理侧不一致');
});

test('文案键中英齐全', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  for (const k of ['Title', 'Ask', 'Placeholder', 'Waiting', 'Note']) {
    assert.ok(cn.AiAgent.SideQ?.[k], `中文缺键 AiAgent.SideQ.${k}`);
    assert.ok(en.AiAgent.SideQ?.[k], `英文缺键 AiAgent.SideQ.${k}`);
  }
  // 组件里实际用到的 SideQ 键都在语言包里
  for (const m of panel.matchAll(/\$?t\('(AiAgent\.SideQ\.[A-Za-z]+)'/g)) {
    const leaf = m[1].split('.').pop();
    assert.ok(cn.AiAgent.SideQ[leaf], `面板用了语言包没有的键 ${m[1]}`);
  }
});
