/**
 * 通知配置界面 跨层接线护栏（2026-12-20，AI-ARTEX 融合第三轮补缺）
 *
 * 由来：第二轮 R8 的通知后端做完后配置只能手改 yaml 的 ai.notifyJson。现在有一个 tab：
 * 表单 → saveAiConfigPatch 的 notifyJson 键 → 控制器写入口严格校验；外加通道测试 / 队列概况 / 立即发送三条指令。
 * 手法同 aiScopeRequestWiring.test.ts（读源码断言，不起 Electron）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');
const tab = read('../src/components/subcomponent/AiAgent/NotifyTab.vue');
const panel = read('../src/components/AiAgentPanel.vue');

test('GUI 发出的三条指令在控制器都有常量与处理分支（否则是"幽灵指令"）', () => {
  const ctlType = read('../../TestSecController/config/AiAgent.go');
  const ctl = read('../../TestSecController/dispatch/TcpGuiData.go');
  for (const [cmd, handler] of [['GetAiNotifyQueue', 'fun.GetAiNotifyQueue'], ['TestAiNotifyChannel', 'fun.TestAiNotifyChannel'], ['FlushAiNotify', 'fun.AiNotifyFlushNow']]) {
    assert.ok(new RegExp(`AiCmd${cmd}\\s*= "${cmd}"`).test(ctlType), `指令常量与 GUI 发出的名字不一致：${cmd}`);
    assert.ok(ctl.includes(`conf.AiCmd${cmd}`) && ctl.includes(handler), `控制器缺少 ${cmd} 的处理分支`);
  }
});

test('通知配置随整份 AI 配置下发并在整份保存时写回（否则 tab 读不到现状）', () => {
  const ctlType = read('../../TestSecController/config/AiAgent.go');
  // 2027-01-02：改为正则——字段列经 gofmt 对齐后是多个空格；tag 是 json:"notify"（struct 上 omitempty 无意义，代码侧有意不带）
  assert.ok(/Notify\s+AiNotifyConfig\s+`json:"notify(?:,omitempty)?" yaml:"-"`/.test(ctlType), '控制器 AiConfig 缺 Notify 字段');
  const svc = read('../../TestSecController/service/AiConfig.go');
  assert.ok(/cfg\.Notify = \w+/.test(svc), 'GetAiConfig 未解出 notifyJson');
  // 2027-01-02 更新字面：notifyJson 不再在整份保存里原样回写，而是只经 SaveAiConfigPatch 的严格校验入口写（下一行断言）
  assert.ok(/if raw, ok := patch\["notifyJson"\]; ok \{/.test(svc), 'SaveAiConfigPatch 未接 notifyJson 写入口');
  // 写入口严格校验
  assert.ok(svc.includes('aiValidateNotifyPatch(raw)'), 'SaveAiConfigPatch 未校验 notifyJson');
});

test('面板挂载了通知 tab（tab 按钮 + 组件 + 导入缺一不可）', () => {
  assert.ok(panel.includes("activeTab = 'notify'"), '缺 tab 按钮');
  assert.ok(panel.includes('<NotifyTab v-else-if="activeTab === \'notify\'" />'), '缺组件挂载');
  assert.ok(panel.includes("import NotifyTab from './subcomponent/AiAgent/NotifyTab.vue'"), '缺导入');
  assert.ok(panel.includes("$t('AiAgent.Page.Notify')"), 'tab 标题未走语言包');
});

test('保存走增量 notifyJson；三条指令的回包都按 c2 过滤（不按 c2 过滤会串到别的面板回包）', () => {
  assert.ok(tab.includes('saveAiConfigPatch({ notifyJson: payload() }'), '保存未走 notifyJson 增量键');
  // 队列类回包经 handleQueue(name) 工厂按 c2 过滤；测试回包内联判断
  for (const c2 of ['GetAiNotifyQueue', 'FlushAiNotify']) {
    assert.ok(tab.includes(`handleQueue('${c2}')`) && tab.includes("if (c2 !== name || !data) return"), `回包 ${c2} 未按 c2 过滤`);
  }
  assert.ok(tab.includes("if (c2 !== 'TestAiNotifyChannel' || !data) return"), '回包 TestAiNotifyChannel 未按 c2 过滤');
  // 配置不完整的通道既不能测试、保存时也不算启用（与控制器 aiNotifyChannelOK 同口径）
  assert.ok(tab.includes(':disabled="testing === i || !channelComplete(ch)"'), '不完整的通道也能发测试');
  assert.ok(tab.includes('for (const ch of channels) if (!channelComplete(ch)) ch.enabled = false'), '不完整的通道保存时仍算启用');
  assert.ok(tab.includes(':disabled="cfg.channels.length >= 8"'), '通道数上限与控制器不一致');
});

test('组件里实际用到的文案键都在语言包里，且中英一致', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const flat = (o: any, pre = ''): string[] => Object.entries(o).flatMap(([k, v]) =>
    k.startsWith('_') ? [] : v && typeof v === 'object' ? flat(v, pre + k + '.') : [pre + k]);
  const cnKeys = flat(cn), enKeys = flat(en);
  for (const k of flat(cn.AiNotify)) assert.ok(enKeys.includes('AiNotify.' + k), `英文缺键 AiNotify.${k}`);
  assert.deepEqual(flat(cn.AiNotify).sort(), flat(en.AiNotify).sort(), '中英 AiNotify 键集不一致');
  // 只匹配 $t('…') / 独立的 t('…')，不匹配 split('\n') 这类以 t( 结尾的方法名
  for (const m of tab.matchAll(/(?<![A-Za-z])\$?t\('([^']+)'/g)) {
    const key = m[1];
    if (key.startsWith('common.') || key.endsWith('.')) continue;
    assert.ok(cnKeys.includes(key), `组件用了语言包没有的键 ${key}`);
  }
  // 动态拼接的键：档位与发送方式
  for (const k of ['AiNotify.Rank.low', 'AiNotify.Rank.medium', 'AiNotify.Rank.high', 'AiNotify.Rank.critical', 'AiNotify.ModeOpt.realtime', 'AiNotify.ModeOpt.digest']) {
    assert.ok(cnKeys.includes(k) && enKeys.includes(k), `文案键缺失：${k}`);
  }
  assert.ok(cn.AiAgent.Page.Notify && en.AiAgent.Page.Notify, 'tab 标题文案缺失');
});
