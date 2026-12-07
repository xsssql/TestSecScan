/**
 * 推理开关（显示思考过程）跨层接线护栏（2026-09-16）
 *
 * 需求："在发送按钮的左侧加一个好看的 SVG 图标样式，点击之后支持开启和关闭推理模型，
 * 默认为开启状态，推理字段名按各家惯例硬编码，要求支持现在各种主流的厂商"。
 *
 * 这条链路跨三层（GUI → 控制器 → AiAgent），任何一处漏改都**不报错**、只是开关无效：
 *   - GUI 不发/发错字段 → 控制器拒绝或静默忽略；
 *   - 控制器忘记 SendTcpDataJson 包裹 → AiAgent 按 CommandA 分发时收不到（历史踩过的坑）；
 *   - AiAgent 忘记注册 case → 指令被当"未识别指令"丢弃。
 * 故用源码级断言把三端契约固化（手法同 aiChannelWrap_test.go / caPocCountWiring.test.ts）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const box = readFileSync(p('../src/components/subcomponent/AiAgent/InlineChatBox.vue'), 'utf8');

/** 语言键 → 中文值（i18n 迁移后文案不再内联，断言改为"键 + 中文值"，语义不变） */
const CN_JSON = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
const cnOf = (key: string) => key.split('.').reduce<any>((a, k) => (a ? a[k] : undefined), CN_JSON);

test('GUI：按钮位于发送按钮左侧，且带 SVG 图标', () => {
  const reasonIdx = box.indexOf('class="inline-chat-reasoning"');
  const sendIdx = box.indexOf('class="inline-chat-send"');
  assert.ok(reasonIdx > 0, '缺少推理开关按钮');
  assert.ok(sendIdx > 0, '找不到发送按钮');
  assert.ok(reasonIdx < sendIdx, '推理开关必须在**发送按钮左侧**（用户明确要求）');
  // 按钮内必须有 svg（用户要求"好看的 SVG 图标样式"）
  const btn = box.slice(reasonIdx, sendIdx);
  assert.ok(btn.includes('<svg'), '按钮未使用 SVG 图标');
});

test('GUI：默认开启，并支持开/关两态', () => {
  // 2026-09-17：默认值搬到了共享模块 aiReasoningBus（事件流也要读这个开关，见面板里的
  // "隐藏思考时仍在推理"提示），故断言改为"组件用共享状态 + 共享状态默认开启"。
  assert.ok(/const reasoningOn = reasoningDisplayOn/.test(box),
    '组件未使用共享开关状态（aiReasoningBus）—— 事件流拿不到"思考已隐藏"的事实');
  const bus = readFileSync(p('../src/components/subcomponent/AiAgent/aiReasoningBus.ts'), 'utf8');
  assert.ok(/reasoningDisplayOn[^=]*=\s*ref\(true\)/.test(bus), '默认必须是**开启**（用户要求）');
  assert.ok(box.includes(":class=\"{ on: reasoningOn, off: !reasoningOn }\""), '缺少开/关样式态');
  assert.ok(box.includes('toggleReasoning'), '缺少切换函数');
  // 开/关必须**一眼可分**（用户反馈"根本看不出来是开启还是关闭"）：图标之外要有状态文字。
  // i18n 迁移后（2026-09-17）文案改由语言键提供：断言**结构 + 键 + 键的中文值**，
  // 语义要求不变（两态文案不同且可读）。
  assert.ok(/reasoningOn \? \$t\('AiChat\.Label\.ThinkingOn'\) : \$t\('AiChat\.Label\.ThinkingOff'\)/.test(box),
    '按钮缺少状态文字（只有颜色/斜线时用户分辨不出开还是关）');
  assert.equal(cnOf('AiChat.Label.ThinkingOn'), '思考 开', '开启态文案应为「思考 开」');
  assert.equal(cnOf('AiChat.Label.ThinkingOff'), '思考 关', '关闭态文案应为「思考 关」');
  assert.ok(box.includes('ic-reasoning-text'), '缺少状态文字样式');
});

test('GUI：下发指令名与字段与协议一致', () => {
  assert.ok(box.includes("'aiReasoningMode'"), '指令名必须是 aiReasoningMode（三端一致）');
  // 载荷必须是 {sessionId, enabled}（enabled 取当前开关值；2026-09-17 起先读到局部变量再发送，
  // 避免发送与回滚之间状态被其它路径改动）
  assert.ok(/Data: \{[^}]*sessionId: props\.sessionId[^}]*enabled: (reasoningOn\.value|on)[^}]*\}/.test(box),
    '载荷字段应为 {sessionId, enabled}');
});

test('GUI：失败要回滚本地状态（否则界面说谎）', () => {
  assert.ok(box.includes('onReasoningResp'), '缺少应答处理');
  assert.ok(/reasoningOn\.value = !reasoningOn\.value \/\/ 回滚/.test(box),
    '应答失败时未回滚 —— 界面会显示"已关闭"而实际仍在推送');
  assert.ok(box.includes("tcpBus.on('aiReasoningMode', onReasoningResp"), '未订阅应答通道');
});

test('GUI：切换会话时回到默认开启（状态按会话隔离）', () => {
  const w = box.slice(box.indexOf('watch(() => props.sessionId'));
  assert.ok(/reasoningOn\.value = true/.test(w.slice(0, 800)),
    '切换会话未重置为默认开启 —— 会沿用上一会话的开关，与实际不一致');
});

test('控制器：注册路由且用 SendTcpDataJson 包裹（裸发送会被 AiAgent 忽略）', () => {
  const route = readFileSync(p('../../TestSecController/dispatch/TcpGuiData.go'), 'utf8');
  assert.ok(route.includes('conf.AiCmdReasoningMode'), '控制器未注册 aiReasoningMode 路由');
  const h = readFileSync(p('../../TestSecController/dispatch/AiTaskPull.go'), 'utf8');
  assert.ok(h.includes('func (p *aiTaskPull) HandleReasoningMode'), '缺少 HandleReasoningMode');
  assert.ok(/SendTcpDataJson\(nil, conf\.AiChannel, conf\.AiCmdReasoningMode/.test(h),
    '转发到 AiAgent 未用 SendTcpDataJson —— 缺 {CommandA,Data} 包裹会被静默忽略');
});

test('AiAgent：注册分发并落到 Manager（否则指令被当未识别丢弃）', () => {
  const tcp = readFileSync(p('../../TestSecScanAiAgent/aiFun/TCPData.go'), 'utf8');
  assert.ok(tcp.includes('case conf.AiCmdReasoningMode:'), 'aiFun 未注册 aiReasoningMode 分发');
  assert.ok(tcp.includes('handleReasoningMode(tcpData)'), '未调用 handleReasoningMode');
  const mgr = readFileSync(p('../../TestSecScanAiAgent/aiAgent/Manager.go'), 'utf8');
  assert.ok(mgr.includes('func (m *ManagerStruct) SetSessionReasoning'), '缺少 SetSessionReasoning');
  assert.ok(mgr.includes('m.sessionByID(sessionId)'),
    'SetSessionReasoning 应复用 sessionByID（覆盖 active ∪ parked，否则续聊会话切换被忽略）');
});

test('AiAgent：默认开启在 newSession 显式置位（atomic.Bool 零值是 false）', () => {
  const sess = readFileSync(p('../../TestSecScanAiAgent/aiAgent/Session.go'), 'utf8');
  assert.ok(/sess\.reasoningEnabled\.Store\(true\)/.test(sess),
    'newSession 未显式置 true —— "默认开启"会静默变成"默认关闭"');
});

test('三端指令名一致（镜像约束）', () => {
  for (const rel of ['../../TestSecScanAiAgent/confType/AiTask.go', '../../TestSecController/config/AiAgent.go']) {
    const src = readFileSync(p(rel), 'utf8');
    assert.ok(/AiCmdReasoningMode\s*= "aiReasoningMode"/.test(src),
      `${rel} 的指令名与 GUI 不一致 —— 开关会完全无效`);
  }
});

// ============================================================================
// 2026-09-17：两个用户实测缺陷的回归护栏
// ============================================================================
// 缺陷①（图标点了没效果）：本文件里的应答处理写成 `const resp = data?.Data ?? data`，
//   而 tcpBus 回调给的是 **TCP body 原始字节**（Uint8Array）——`data.Data` 是 undefined，
//   于是 resp 等于字节数组、`resp.code` 永远 undefined → **成功被当成失败 → 每次点击都被回滚**，
//   图标看不出任何变化（同时 AiAgent 其实已经收到并关掉了思考显示）。
// 缺陷②（关掉思考后事件流像卡死）：隐藏思考后"纯思考阶段"没有任何可见气泡，用户无法区分
//   "AI 在思考"与"界面/链路坏了"，需要界面上有明确的"仍在推理/已静默 Ns"提示。

test('缺陷①：本文件所有 tcpBus 处理函数都用 parseData 解包（不得直接 data?.Data）', () => {
  // 原始字节必须经 tcpBus.parseData 才能拿到 {CommandA, TaskIde, Data} 信封
  assert.ok(box.includes('const unwrapResp = (data: any): any =>'),
    '缺少统一解包函数 —— 各处再写一遍 data?.Data 又会踩同一个坑');
  assert.ok(box.includes('tcpBus.parseData(data)'), 'unwrapResp 未调用 tcpBus.parseData');
  const bad = box.match(/data\?\.Data/g) || [];
  assert.equal(bad.length, 0,
    `仍有 ${bad.length} 处直接用 data?.Data（回调拿到的是原始字节，解不出字段）`);
});

test('缺陷①：tcpBus 订阅的处理函数必须是六参签名（单参拿到的是 cmd1 字符串）', () => {
  // 订阅回调签名： (cmd1, cmd2, cmd3, cmd4, source, data)
  const handlers = [
    'onHintResp', 'onResumeResp', 'onResumeAck',
    'onSetModelAck', 'onSetModelResp', 'onReasoningResp',
  ];
  for (const name of handlers) {
    const re = new RegExp(`const ${name} = \(([^)]*)\)`);
    const m = box.match(re);
    assert.ok(m, `找不到处理函数 ${name}`);
    const params = m![1].split(',').map(s => s.trim()).filter(Boolean);
    assert.equal(params.length, 6,
      `${name} 的参数应为 6 个（cmd1,cmd2,cmd3,cmd4,source,data），实际 ${params.length} 个` +
      ` —— 单参签名实际收到的是 cmd1，回执永远解不出来`);
  }
  // 每个处理函数都要按自己的 command2 过滤（tcpBus 是 fan-out，不带过滤会误判无关帧）
  for (const c2 of ['sendUserHint', 'resumeAiTask', 'resumeAiTaskAck', 'aiSetModel', 'aiSetModelAck', 'aiReasoningMode']) {
    assert.ok(box.includes(`c2 !== '${c2}'`), `缺少 command2 守卫：${c2}（无关帧会被误判成本指令的失败）`);
  }
});

test('缺陷①：开关成功要有反馈、失败要回滚并提示', () => {
  // 成功分支（code===200）此前直接 return —— 用户只有"图标变了"一个线索，仍不确定是否下发成功
  const seg = box.slice(box.indexOf('const onReasoningResp'), box.indexOf('const sendModelSwitch'));
  assert.ok(/if \(code === 200\) \{[\s\S]*emitMsgTips/.test(seg), '成功应答未给用户反馈');
  assert.ok(/emitMsgTips\([\s\S]*?AiChat\.Alert\.ThinkingOn/.test(seg), '成功反馈缺少"已开启"文案');
  assert.ok(/emitMsgTips\([\s\S]*?AiChat\.Alert\.ThinkingOff/.test(seg), '成功反馈缺少"已关闭"文案');
  assert.ok(String(cnOf('AiChat.Alert.ThinkingOn')).includes('思考过程显示已开启'), '「已开启」文案内容不符');
  assert.ok(String(cnOf('AiChat.Alert.ThinkingOff')).includes('思考过程显示已关闭'), '「已关闭」文案内容不符');
  assert.ok(/reasoningOn\.value = !reasoningOn\.value \/\/ 回滚/.test(seg), '失败未回滚（界面会说谎）');
});

test('缺陷②：事件流在"思考已隐藏且会话仍在跑"时给出可见提示', () => {
  const panel = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8');
  assert.ok(panel.includes("from './subcomponent/AiAgent/aiReasoningBus'"),
    '事件流未读取共享开关状态（拿不到"思考已隐藏"这一事实）');
  assert.ok(panel.includes("from '@/components/js/utils/aiReasoningHint'"), '未复用提示文案纯函数');
  assert.ok(panel.includes('hiddenReasoningHint'), '缺少提示的计算属性');
  assert.ok(panel.includes('reasoningSilentHint(seconds)'), '未按静默时长生成文案');
  // 提示必须**只在运行中**出现：终态会话本来就不会再有事件，提示会误导
  assert.ok(/const sessionRunning = computed[\s\S]*?'running'[\s\S]*?'queued'/.test(panel),
    '未限定"会话仍在运行"才提示 —— 已结束的会话会被误报成"推理中"');
  // 每条事件都要刷新"最后事件时刻"，否则"已静默 Ns"永远从切换时刻算起
  assert.ok(panel.includes('lastEventAt.value = Date.now()'), '事件到达时未刷新静默计时');
  // 模板里要真的渲染出来（算了不渲染等于没做），且带警告态样式
  assert.ok(panel.includes('class="ai-reasoning-hidden"'), '模板未渲染隐藏思考提示');
  assert.ok(panel.includes('.ai-reasoning-hidden.is-warn'), '缺少长时间静默的警告态样式');
  // 秒表定时器必须在卸载时清理（否则组件销毁后仍在每秒触发）
  assert.ok(/if \(hintTimer\) \{ clearInterval\(hintTimer\); hintTimer = null \}/.test(panel),
    '秒表定时器未在 onUnmounted 清理');
});
