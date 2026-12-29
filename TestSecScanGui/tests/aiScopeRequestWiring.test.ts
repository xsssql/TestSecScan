/**
 * 范围申请面板 + 注入提示标签 跨层接线护栏（2026-12-20，AI-ARTEX 融合第三轮 T8）
 *
 * 由来：第二轮 R4 / R6 的后端做完后界面上没有落点——network_access 的申请只能靠改任务目标批准，
 * injection_observed 事件以 Type=info 混在普通提示里。本护栏盯住两端的名字必须对得上：
 * GUI 发出的指令名 ↔ 控制器 TcpGuiData.go 的分支；tab 的挂载 ↔ 面板导入；文案键 ↔ 中英语言包。
 * 手法同 aiEventKindWiring.test.ts / aiExternalToolWiring.test.ts（读源码断言，不起 Electron）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');
const tab = read('../src/components/subcomponent/AiAgent/ScopeRequestTab.vue');
const panel = read('../src/components/AiAgentPanel.vue');

test('GUI 发出的指令在控制器都有处理分支（否则是"幽灵指令"：点了没反应）', () => {
  const ctl = read('../../TestSecController/dispatch/TcpGuiData.go');
  for (const [cmd, handler] of [['AiCmdGetAiScopeRequests', 'fun.GetAiScopeRequests'], ['AiCmdDecideAiScopeRequest', 'fun.DecideAiScopeRequest'], ['AiCmdSetAiScopeAutoApprove', 'fun.SetAiScopeAutoApprove']]) {
    assert.ok(tab.includes(`'${cmd.replace('AiCmd', '')}'`) || read('../../TestSecController/config/AiAgent.go').includes(`${cmd} = "${cmd.replace('AiCmd', '')}"`),
      `指令常量与 GUI 发出的名字不一致：${cmd}`);
    assert.ok(ctl.includes(`conf.${cmd}`) && ctl.includes(handler), `控制器缺少 ${cmd} 的处理分支`);
  }
});

test('面板挂载了范围申请 tab（tab 按钮 + 组件 + 导入缺一不可）', () => {
  assert.ok(panel.includes(`activeTab = 'scopeRequests'`), '缺 tab 按钮');
  assert.ok(panel.includes(`<ScopeRequestTab v-else-if="activeTab === 'scopeRequests'" />`), '缺组件挂载');
  assert.ok(panel.includes("import ScopeRequestTab from './subcomponent/AiAgent/ScopeRequestTab.vue'"), '缺导入');
  assert.ok(panel.includes("$t('AiAgent.Page.ScopeRequests')"), 'tab 标题未走语言包');
});

test('回包按 c2 过滤并重拉变化扇出（全局扇出不按 c2 过滤会串到别的面板回包）', () => {
  assert.ok(tab.includes("if (c2 !== 'GetAiScopeRequests' || !data) return"), '列表回包未按 c2 过滤');
  assert.ok(tab.includes("if (c2 !== 'DecideAiScopeRequest' || !data) return"), '处置回包未按 c2 过滤');
  assert.ok(tab.includes("if (c2 !== 'SetAiScopeAutoApprove' || !data) return"), '开关回包未按 c2 过滤');
  assert.ok(tab.includes('{ Enabled: v }'), '开关请求字段与控制器不一致');
  assert.ok(tab.includes("tcpBus.on('AiScopeRequestChanged'"), '未订阅变化扇出');
  assert.ok(tab.includes("{ TaskIde: r.taskIde, Host: r.host, Approve: approve }"), '处置请求字段与控制器不一致');
  // 只对待处理行给按钮：已批准/已拒绝不能再点
  assert.ok(tab.includes(`v-if="r.status === 'pending'"`), '非待处理行也渲染了处置按钮');
});

test('注入提示有独立标签/配色/图标（否则在时间线里与普通提示无法区分）', () => {
  assert.ok(panel.includes("ev?.Type === 'info' && ev?.Kind === 'injection_observed'"), '注入事件判定缺失');
  for (const fn of ['eventTagOf(item.ev)', 'eventIconOf(item.ev)', 'eventTagClass(item.ev)']) {
    assert.ok(panel.includes(fn), `模板未使用 ${fn}`);
  }
  assert.ok(panel.includes('.tag-injection'), '缺少注入标签样式');
});

test('文案键中英齐全（缺的会回落中文，英文界面静默漏翻）', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const flat = (o: any, pre = ''): string[] => Object.entries(o).flatMap(([k, v]) =>
    v && typeof v === 'object' ? flat(v, pre + k + '.') : [pre + k]);
  const keys = flat(cn.AiScopeRequests).filter((k) => !k.startsWith('_'));
  for (const k of keys) assert.ok(k in en.AiScopeRequests ? true : flat(en).includes('AiScopeRequests.' + k), `英文缺键 AiScopeRequests.${k}`);
  for (const k of ['AiAgent.Page.ScopeRequests', 'AiAgent.Event.InjectionObserved']) {
    const get = (o: any) => k.split('.').reduce((x, s) => x?.[s], o);
    assert.ok(get(cn) && get(en), `文案键缺失：${k}`);
  }
  // 组件里实际用到的键都在语言包里
  for (const m of tab.matchAll(/\$?t\('([^']+)'/g)) {
    const key = m[1];
    if (key.startsWith('common.')) continue;
    assert.ok(flat(cn).includes(key), `组件用了语言包没有的键 ${key}`);
  }
});
