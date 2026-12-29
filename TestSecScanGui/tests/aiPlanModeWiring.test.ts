/**
 * 「变更前确认 + 多方案选择」与聊天框交互修复的跨层接线护栏（2026-12-27）
 *
 * 手法同 aiScopeRequestWiring.test.ts（读源码断言，不起 Electron）。盯住四件事：
 *   1. 方案选择的字段名三端对得上（GUI 发的 IsPlan/Choice ↔ 两端 Go 结构体标签；事件 Options 两处映射都带）；
 *   2. 新沙盒模式 confirm 在 GUI / 控制器 / AiAgent 三处都被接受，且 AiAgent 真有闸与配套工具；
 *   3. 聊天框两处弹层都 Teleport 到 body（否则被上方会话流遮挡、且被自己的遮罩盖住点不中）；
 *   4. 附件按钮是二级菜单（文件 / 文件夹分开选），输入框有高度调节条；中英文案齐全。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');
const need = (src: string, needle: string, why: string) => assert.ok(src.includes(needle), `${why}（缺少 ${needle}）`);

test('方案选择字段：GUI 发出的 ↔ 控制器 / AiAgent 结构体标签；事件 Options 两处映射都带', () => {
  const panel = read('../src/components/AiAgentPanel.vue');
  const ctl = read('../../TestSecController/config/AiAgent.go');
  const agent = read('../../TestSecScanAiAgent/confType/AiType.go');
  for (const go of [ctl, agent]) {
    need(go, 'json:"IsPlan,omitempty"', 'Go 结构体缺 IsPlan');
    need(go, 'json:"Choice,omitempty"', 'Go 结构体缺 Choice');
    need(go, 'json:"Options,omitempty"', 'Go 结构体缺 Options');
    need(go, 'type AiPlanOption struct', 'Go 结构体缺 AiPlanOption');
    for (const f of ['Title', 'Detail', 'Risk', 'Recommended']) need(go, `json:"${f}`, `AiPlanOption 缺 ${f}`);
  }
  need(panel, '...(isPlan ? { IsPlan: true, Choice: d.choice } : {})', '批准时未带方案选择');
  need(panel, '...(isPlan ? { IsPlan: true } : {})', '否决时未标记方案通道');
  // 实时映射与历史映射：Options 各出现一次，缺一处就表现为"回看历史时方案弹窗没了 / 实时没弹"
  assert.equal((panel.match(/Options: Array\.isArray\(d\.Options\)/g) || []).length, 1, '实时映射缺 Options');
  assert.equal((panel.match(/Options: Array\.isArray\(x\.Options\)/g) || []).length, 1, '历史映射缺 Options');
  need(panel, 'options: Array.isArray(ev.Options) ? ev.Options : []', 'confirm_request 未把 Options 放进弹窗状态');
  need(panel, 'class="ai-plan-list"', '弹窗缺方案列表');
});

test('AiAgent：有 propose_plan 工具、有变更前确认的闸、裁决走方案通道', () => {
  const tools = read('../../TestSecScanAiAgent/aiAgent/Tools.go');
  const agent = read('../../TestSecScanAiAgent/aiAgent/Agent.go');
  const mgr = read('../../TestSecScanAiAgent/aiAgent/Manager.go');
  need(tools, 'proposePlanTool()', '工具表未注册 propose_plan');
  need(read('../../TestSecScanAiAgent/aiAgent/tool_plan.go'), 'Name: "propose_plan"', 'propose_plan 工具未定义');
  need(agent, 'if effective == "confirm" {', '工具裁决缺变更前确认分支');
  need(agent, 's.planModeGate(toolName, argsJson, argsGetString(args, "url"))', '未经过 planModeGate');
  need(agent, 'if s.SandboxMode() == "confirm" {', '未在循环里注入变更前确认规则');
  need(mgr, 'if confirm.IsPlan {', 'Manager 未按 IsPlan 走方案通道');
  need(mgr, 's.ResolvePlan(confirm.PendingActionId, choice)', '未调用 ResolvePlan');
});

test('新模式 confirm 三端都接受', () => {
  need(read('../src/components/subcomponent/AiAgent/InlineChatBox.vue'), "type SandboxMode = 'safe' | 'full' | 'unattended' | 'readonly' | 'confirm'", 'GUI 类型缺 confirm');
  need(read('../src/components/subcomponent/AiAgent/InlineChatBox.vue'), "{ value: 'confirm', label: t('AiSet.Sandbox.Confirm')", 'GUI 菜单缺变更前确认项');
  need(read('../../TestSecController/dispatch/AiTaskPull.go'), 'case "full", "safe", "readonly", "unattended", "confirm":', '控制器未接受 confirm');
  need(read('../../TestSecScanAiAgent/aiAgent/Manager.go'), 'case "full", "safe", "readonly", "unattended", "confirm":', 'AiAgent 未接受 confirm');
});

test('聊天框：沙盒菜单与附件菜单都 Teleport 到 body 且层级高于遮罩；附件是二级菜单；输入框有高度调节条', () => {
  const box = read('../src/components/subcomponent/AiAgent/InlineChatBox.vue');
  // Teleport 四处：统计看板 / 模型菜单 / 沙盒菜单 / 附件菜单
  assert.equal((box.match(/<Teleport to="body">/g) || []).length, 4, 'Teleport 数量变了（统计看板 / 模型菜单 / 沙盒菜单 / 附件菜单）');
  need(box, "zIndex: '9999'", '弹层层级必须高于遮罩 9998');
  assert.ok(!/\.ic-perm-menu \{[^}]*position: absolute/.test(box), '沙盒菜单不能再留在聊天框层叠上下文里（会被遮挡且被遮罩盖住）');
  need(box, "@click=\"pickAttachments('file')\"", '缺「选择文件」菜单项');
  need(box, "@click=\"pickAttachments('folder')\"", '缺「选择文件夹」菜单项');
  need(box, 'class="ic-attach-menu"', '缺附件二级菜单');
  need(box, 'class="ic-resize"', '缺输入框高度调节条');
  need(box, ":style=\"{ height: inputH + 'px' }\"", '输入框高度未绑定');
  need(box, "window.localStorage.setItem(INPUT_H_KEY", '输入框高度未记忆');
  const handlers = read('../electron/eleMain/Ipchandlers.ts');
  need(handlers, "if (kind === 'file') props.push('openFile');", '主进程未按类型区分对话框');
  need(handlers, "else if (kind === 'folder') props.push('openDirectory');", '主进程未支持只选文件夹');
  need(read('../electron/preload.ts'), "ipcRenderer.invoke('AiPickAttachments', title, kind)", 'preload 未透传附件类型');
});

test('文案键中英齐全', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const get = (o: any, k: string) => k.split('.').reduce((x: any, s) => x?.[s], o);
  for (const k of ['AiSet.Sandbox.Confirm', 'AiSet.Sandbox.ConfirmDesc', 'AiChat.Attach.PickFile', 'AiChat.Attach.PickFileDesc',
    'AiChat.Attach.PickFolder', 'AiChat.Attach.PickFolderDesc', 'AiChat.Attach.ResizeInput', 'AiAgent.Page.PlanTitle',
    'AiAgent.Page.PlanRecommended', 'AiAgent.Page.PlanRisk', 'AiAgent.Page.PlanTip', 'AiAgent.Page.PlanRejectAll', 'AiAgent.Page.PlanRunChosen']) {
    assert.ok(get(cn, k) && get(en, k), `文案键缺失：${k}`);
  }
});
