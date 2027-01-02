/**
 * 流量监控 tab + 拦截审批跨层接线护栏（2027-01-02，AI-ARTEX 融合第五轮 T 的 GUI 部分）
 *
 * 四个端各有一半的真相，任何一端漏接都会**静默**失败（界面看着正常、数据就是不出现 / 开关不生效）：
 *   代理（confType.AiType.go）→ 控制器（config/AiAgent.go，反序列化再序列化转发）→ GUI（aiTrafficBus.ts / AiAgentPanel.vue）。
 * 手法同 aiJudgeTrafficWiring.test.ts：读源码断言 + 直接驱动纯 TS 模块。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { pushTraffic, trafficSessions, clearTraffic, TRAFFIC_ROWS_MAX } from '../src/components/subcomponent/AiAgent/aiTrafficBus.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

/** 从 Go 源码里抠出某个 struct 的 `json:"xxx"` 键（按出现顺序） */
function goStructJsonKeys(src: string, structName: string): string[] {
  const m = src.match(new RegExp(`type ${structName} struct \\{([\\s\\S]*?)\\n\\}`));
  assert.ok(m, `找不到 struct ${structName}`);
  const keys: string[] = [];
  for (const line of m[1].split('\n')) {
    const tag = line.match(/json:"([A-Za-z0-9_]+)(?:,omitempty)?"/);
    if (tag) keys.push(tag[1]);
  }
  return keys;
}

test('AiTrafficEntry 三端镜像逐字一致（控制器反序列化再转发，少一个字段 GUI 就拿不到）', () => {
  const agent = goStructJsonKeys(read('../../TestSecScanAiAgent/confType/AiType.go'), 'AiTrafficEntry');
  const ctrl = goStructJsonKeys(read('../../TestSecController/config/AiAgent.go'), 'AiTrafficEntry');
  assert.deepEqual(agent, ctrl, '代理与控制器的 AiTrafficEntry 不一致');
  // GUI 总线读取的字段必须都在 Go 结构里
  const bus = read('../src/components/subcomponent/AiAgent/aiTrafficBus.ts');
  for (const k of agent) {
    assert.ok(bus.includes(`e.${k}`) || k === 'seq', `GUI 总线没有读取字段 ${k}`);
  }
  // 事件类型常量与批次字段三端同名
  assert.ok(read('../../TestSecScanAiAgent/confType/AiType.go').includes('AiEventTraffic = "traffic"'));
  assert.ok(read('../../TestSecController/config/AiAgent.go').includes('AiEventTraffic = "traffic"'));
  assert.ok(/Traffic\s+\[\]AiTrafficEntry\s+`json:"Traffic,omitempty"`/.test(read('../../TestSecController/config/AiAgent.go')), '控制器 AiProgressEvent 缺 Traffic');
  assert.ok(/Traffic\s+\[\]AiTrafficEntry\s+`json:"Traffic,omitempty"`/.test(read('../../TestSecScanAiAgent/confType/AiType.go')), '代理 AiProgressEvent 缺 Traffic');
});

test('流量审计开关代理侧默认关，GUI 两处默认徽标也是关', () => {
  const guard = read('../../TestSecScanAiAgent/aiAgent/traffic_guard.go');
  assert.ok(guard.includes('hardSwitch(envTrafficAudit, "trafficAudit", false)'), '流量审计默认值不是关');
  const hardening = read('../src/components/subcomponent/AiAgent/HardeningTab.vue');
  assert.ok(hardening.includes("key: 'trafficAudit', defaultOn: false"), '安全加固 tab 缺 trafficAudit 开关或默认徽标不是关');
  assert.ok(hardening.includes('trafficAudit: false'), '安全加固 tab 的 trafficAudit 初始状态不是关');
  // 「流量监控」tab 顶部是同一个开关：保存键必须是 agent.hardening.trafficAudit
  const tab = read('../src/components/subcomponent/AiAgent/TrafficMonitorTab.vue');
  assert.ok(tab.includes("'agent.hardening.trafficAudit'"), '流量监控 tab 的审计开关没有写回 hardening.trafficAudit');
});

test('面板把 traffic 事件交给总线，且在构造会话事件之前返回', () => {
  const panel = read('../src/components/AiAgentPanel.vue');
  assert.ok(panel.includes("import TrafficMonitorTab from './subcomponent/AiAgent/TrafficMonitorTab.vue'"), '面板没有挂载 TrafficMonitorTab');
  assert.ok(panel.includes("activeTab === 'traffic'"), '面板没有 traffic tab 按钮');
  const hp = panel.slice(panel.indexOf('const handleProgress ='));
  const idx = hp.indexOf("if (d.Type === 'traffic')");
  assert.ok(idx > 0, 'handleProgress 没有分流 traffic 事件');
  assert.ok(idx < hp.indexOf('const ev: AiProgressEvent'), 'traffic 分流必须在构造会话事件之前');
  assert.ok(hp.slice(idx, idx + 300).includes('pushTraffic('), 'traffic 分流没有调用 pushTraffic');
  // 控制器：traffic 事件只转发不落盘
  const ctrl = read('../../TestSecController/dispatch/AiAgent.go');
  const relay = ctrl.slice(ctrl.indexOf('func (fun *ScanFunService) AiAgentProgress'));
  const skip = relay.indexOf('if event.Type == conf.AiEventTraffic');
  assert.ok(skip > 0 && skip < relay.indexOf('service.AppendHistory'), '控制器必须在对 traffic 事件落盘之前返回');
});

test('自动审批危险接口流量请求：控制器默认关，GUI 开启前必须过风险弹窗', () => {
  const ctrl = read('../../TestSecController/dispatch/AiScopeRequest.go');
  assert.ok(ctrl.includes('aiTrafficAutoOn     bool'), '控制器自动审批缺省应为 false（零值）');
  assert.ok(ctrl.includes('aiTrafficAutoOn = false'), '控制器自动审批重载缺省应为 false');
  const tab = read('../src/components/subcomponent/AiAgent/ScopeRequestTab.vue');
  assert.ok(tab.includes("const trafficAuto = ref(false)"), 'GUI 自动审批开关初始态应为关');
  // 开启路径：toggleTrafficAuto → 打开弹层 → 勾选确认 → 才发 SetAiTrafficAutoApprove(true)
  const toggle = tab.slice(tab.indexOf('function toggleTrafficAuto'), tab.indexOf('function closeRisk'));
  assert.ok(toggle.includes('riskOpen.value = true') && !toggle.includes("send('SetAiTrafficAutoApprove'"), '未开启时点开关只能打开风险弹窗，不能直接发指令');
  assert.ok(tab.includes(':disabled="!riskAck'), '风险弹层的确认按钮必须先勾选"我已了解风险"');
  const confirm = tab.slice(tab.indexOf('function confirmRisk'), tab.indexOf('function applyTrafficAuto'));
  assert.ok(confirm.includes('if (!riskAck.value) return'), 'confirmRisk 必须检查 riskAck');
});

test('指令名三端逐字一致', () => {
  // gofmt 会按最长标识符对齐常量，比较前把连续空白压成一个
  const sq = (src: string) => src.replace(/\s+/g, ' ');
  const ctrlConf = sq(read('../../TestSecController/config/AiAgent.go'));
  const agentConf = sq(read('../../TestSecScanAiAgent/confType/AiType.go'));
  const tab = read('../src/components/subcomponent/AiAgent/ScopeRequestTab.vue');
  assert.ok(agentConf.includes('AiCmdTrafficIntercept = "AiTrafficIntercept"'));
  assert.ok(ctrlConf.includes('AiCmdTrafficIntercept = "AiTrafficIntercept"'));
  assert.ok(agentConf.includes('AiCmdTrafficInterceptResult = "AiTrafficInterceptResult"'));
  assert.ok(ctrlConf.includes('AiCmdTrafficInterceptResult = "AiTrafficInterceptResult"'));
  assert.ok(ctrlConf.includes('AiCmdSetAiTrafficAutoApprove = "aiTrafficAutoApprove"'));
  assert.ok(ctrlConf.includes('AiCmdDecideAiTrafficIntercept = "aiDecideTrafficIntercept"'));
  assert.ok(tab.includes("send('SetAiTrafficAutoApprove'") && tab.includes("tcpBus.on('SetAiTrafficAutoApprove'"));
  assert.ok(tab.includes("send('DecideAiTrafficIntercept'") && tab.includes("tcpBus.on('DecideAiTrafficIntercept'"));
  // 路由表里登记了 GUI 指令与代理指令
  const guiRoute = read('../../TestSecController/dispatch/TcpGuiData.go');
  assert.ok(guiRoute.includes('conf.AiCmdSetAiTrafficAutoApprove') && guiRoute.includes('conf.AiCmdDecideAiTrafficIntercept'));
  assert.ok(read('../../TestSecController/dispatch/TcpData.go').includes('conf.AiCmdTrafficIntercept'));
  // 代理回执路由
  assert.ok(read('../../TestSecScanAiAgent/aiFun/TCPData.go').includes('case conf.AiCmdTrafficInterceptResult'));
});

test('总线：同 Seq 回填不新增行，环形上限生效', () => {
  clearTraffic();
  const n1 = pushTraffic('s1', 'task-1', [
    { seq: 1, time: '10:00:00', source: 'tool', method: 'POST', url: 'http://a.test/del', verdict: 'pending', rule: 'r' },
    { seq: 2, time: '10:00:01', source: 'browser', method: 'GET', url: 'http://a.test/x.js', verdict: 'passed' },
  ]);
  assert.equal(n1, 2);
  const n2 = pushTraffic('s1', 'task-1', [
    { seq: 1, time: '10:00:00', source: 'tool', method: 'POST', url: 'http://a.test/del', verdict: 'approved', rule: 'r', comment: 'scope_panel' },
  ]);
  assert.equal(n2, 0, '回填不算新增');
  const rows = trafficSessions.get('s1')!.rows;
  assert.equal(rows.length, 2, '同一请求始终只有一行');
  assert.equal(rows[0].verdict, 'approved');
  assert.equal(rows[0].comment, 'scope_panel');
  // 空载荷 / 缺会话直接忽略
  assert.equal(pushTraffic('', 't', [{ seq: 9 }]), 0);
  assert.equal(pushTraffic('s2', 't', [] as any), 0);
  assert.equal(trafficSessions.has('s2'), false);
  // 环形：超出上限丢最早的
  const bulk = Array.from({ length: TRAFFIC_ROWS_MAX + 10 }, (_, i) => ({ seq: 1000 + i, verdict: 'passed', url: `http://a.test/${i}` }));
  pushTraffic('s3', 'task-3', bulk);
  assert.equal(trafficSessions.get('s3')!.rows.length, TRAFFIC_ROWS_MAX);
  assert.equal(trafficSessions.get('s3')!.rows[0].seq, 1010, '最早挤掉的应是最旧的 10 条');
  clearTraffic('s3');
  assert.equal(trafficSessions.has('s3'), false);
  assert.equal(trafficSessions.has('s1'), true, '按会话清空不影响其它会话');
});

test('文案键中英齐全', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const get = (o: any, k: string) => k.split('.').reduce((x: any, s: string) => x?.[s], o);
  const keys = [
    'AiAgent.Page.TrafficMonitor', 'AiHardening.Switch.TrafficAudit.Title', 'AiHardening.Switch.TrafficAudit.Desc',
    'AiTraffic.Title', 'AiTraffic.Audit.Title', 'AiTraffic.Audit.Default', 'AiTraffic.Audit.Done.On', 'AiTraffic.Empty.AuditOffTitle',
    'AiTraffic.Verdict.passed', 'AiTraffic.Verdict.blocked', 'AiTraffic.Verdict.pending', 'AiTraffic.Col.Verdict', 'AiTraffic.Stat.Total',
    'AiScopeRequests.Kind.Traffic', 'AiScopeRequests.Col.Kind', 'AiScopeRequests.Batch.Approve', 'AiScopeRequests.Batch.Selected',
    'AiScopeRequests.TrafficAutoApprove.Title', 'AiScopeRequests.TrafficAutoApprove.Default', 'AiScopeRequests.TrafficAutoApprove.Done.On',
    'AiScopeRequests.Risk.Title', 'AiScopeRequests.Risk.Item1', 'AiScopeRequests.Risk.Item4', 'AiScopeRequests.Risk.Ack', 'AiScopeRequests.Risk.Confirm',
    'AiScopeRequests.Risk.Level.High', 'AiScopeRequests.Done.TrafficApproved', 'AiScopeRequests.Done.TrafficRejected',
  ];
  for (const k of keys) {
    assert.ok(typeof get(cn, k) === 'string' && get(cn, k).length > 0, `cn 缺 ${k}`);
    assert.ok(typeof get(en, k) === 'string' && get(en, k).length > 0, `en 缺 ${k}`);
  }
  assert.ok(!/[\u4e00-\u9fff]/.test(en['AiScopeRequests']['TrafficAutoApprove']['Desc']), 'en 包不能有裸中文');
  assert.ok(!/[\u4e00-\u9fff]/.test(en['AiTraffic']['Verdict']['blocked']), 'en 包不能有裸中文');
});
