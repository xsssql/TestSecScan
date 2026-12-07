/**
 * 数据包重放：目标域名标签（2026-10-20 建立；2026-12-03 语义改为「真实连接地址」）护栏
 *
 * 需求（2026-12-03 用户）：标签专门用于 Host 头篡改类漏洞验证 —— 报文 Host 头与实际
 * TCP 连接地址允许不同。因此：
 *   ① 标签 = 真实连接地址，只在数据包**首次进入**高亮代码框时初始化一次
 *      （切包装载、全选后粘贴整包）；之后编辑器内容再改（请求行 URL / Host 头）不联动；
 *   ② 双击编辑只改连接地址（pkt.targetHost），**不写回报文**（报文 Host 原样发出）；
 *   ③ 发送时连接目标以标签为准（本地 targetHost / 远程节点 TargetHost 字段）；
 *   ④ 发送到爆破列表必须携带真实地址（Domain）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { normalizeConnectHost, parseRequestTarget } from '../src/components/js/utils/bruteForce/bruteTemplate.ts';

const read = (rel: string): string =>
  readFileSync(new URL(rel, import.meta.url), 'utf8');

const REPLAY_HTTP = '../src/components/subcomponent/Replay/ReplayHTTP.vue';
const BRUTE_TAB = '../src/components/subcomponent/BruteForce/BrutePacketTab.vue';
const BRUTE_MODULE = '../src/components/BruteForceModule.vue';

test('模板位置：域名标签在发送按钮之前', () => {
  const src = read(REPLAY_HTTP);
  const tag = src.indexOf('class="replay-host-tag"');
  const send = src.indexOf('class="btn-send"');
  assert.ok(tag > 0, '缺少 .replay-host-tag');
  assert.ok(send > 0, '缺少发送按钮');
  assert.ok(tag < send, '域名标签必须位于发送按钮之前');
});

test('交互接线：双击编辑 / 回车确认 / Esc 取消 / 失焦确认', () => {
  const src = read(REPLAY_HTTP);
  assert.ok(src.includes('@dblclick="beginHostEdit"'), '缺少双击进入编辑');
  assert.ok(src.includes('@keydown.enter.prevent="commitHostEdit"'), '回车必须确认');
  assert.ok(src.includes('@keydown.esc.prevent="cancelHostEdit"'), 'Esc 必须取消');
  assert.ok(src.includes('@blur="commitHostEdit"'), '失焦应确认（与爆破列表一致）');
  assert.ok(src.includes('v-model="hostDraft"'), '域名+端口必须共用一个输入框');
  assert.ok(src.includes('parseHostPort('), '编辑串必须支持「域名:端口」');
});

test('【2026-12-03】初始化一次：标签不再跟随编辑器内容，切包/挂载时才初始化', () => {
  const src = read(REPLAY_HTTP);
  // 旧实现 hostTagText 随 onBytesChange/setReqEditor 实刷新 —— 新语义必须彻底移除
  assert.ok(!src.includes('hostTagText'), 'hostTagText（标签跟随编辑器实时解析）必须移除');
  assert.ok(src.includes('const connHost'), '连接地址状态（connHost）缺失');
  assert.ok(src.includes('function initConnHostForPacket'), '缺少初始化函数');
  // 初始化只发生在「数据包首次进入编辑器」的两个入口
  const initCalls = src.match(/initConnHostForPacket\(\)/g) || [];
  assert.ok(initCalls.length >= 3, `初始化调用应有 3 处（watch 切包 / onMounted 首包 / 函数定义），实际 ${initCalls.length}`);
  // 全选后粘贴整包 = 重新初始化（非二进制粘贴路径 + 二进制原生粘贴标志两条路都要有）
  assert.ok(src.includes('reinitConnHostFromText'), '缺少全选粘贴的重初始化函数');
  assert.ok(src.includes('pendingFullPaste'), '二进制包全选粘贴的标志缺失');
});

test('【2026-12-03】双击编辑只改连接地址，不写回报文', () => {
  const src = read(REPLAY_HTTP);
  assert.ok(!src.includes('applyHostToTemplate'), 'commitHostEdit 不得再写回报文（applyHostToTemplate 必须移除）');
  assert.ok(/commitHostEdit[\s\S]*?pkt\.targetHost = connHost\.value/.test(src),
    '确认编辑必须落到 pkt.targetHost（真实连接地址）');
});

test('【2026-12-03】发送连接目标以标签为准（报文 Host 头只是回退）', () => {
  const src = read(REPLAY_HTTP);
  // 2026-09-22 护栏保留：连接目标必须带端口（req.port 兜底），不能只传 req.host
  assert.ok(!/targetHost:\s*req\.host\s*,/.test(src), '不能只传 req.host（丢了端口）');
  assert.ok(src.includes('req.port') && src.includes('connectHost'), '回退路径必须用 req.port 拼带端口的连接目标');
  // 新契约：标签优先 —— connectHost 的第一分支必须是 connHost.value
  assert.ok(/const connectHost: string = connHost\.value\s*\?/.test(src),
    '本地发送必须优先用标签地址（connHost），报文 Host 头只是回退');
  // 远程节点：载荷必须带 TargetHost（节点侧 conf.HttpReplayData.TargetHost 消费）
  assert.ok(/TargetHost: connHost\.value \|\| ''/.test(src), '远程节点重放载荷必须带 TargetHost');
  // 发送到爆破列表必须带真实地址
  assert.ok(/Domain: connHost\.value/.test(src), '发送到爆破列表必须携带真实连接地址（Domain）');
});

test('normalizeConnectHost：Domain/targetHost 可能带 scheme/路径/userinfo，统一归一成 host[:port]', () => {
  assert.equal(normalizeConnectHost('poc.xsssql.com'), 'poc.xsssql.com');
  assert.equal(normalizeConnectHost('poc.xsssql.com:8080'), 'poc.xsssql.com:8080');
  assert.equal(normalizeConnectHost('http://poc.xsssql.com:8080/a?b=1'), 'poc.xsssql.com:8080');
  assert.equal(normalizeConnectHost('https://poc.xsssql.com/'), 'poc.xsssql.com');
  assert.equal(normalizeConnectHost('http://admin@1.2.3.4:9000/x'), '1.2.3.4:9000');
  assert.equal(normalizeConnectHost(''), '');
  assert.equal(normalizeConnectHost('x.com:notaport'), '', '端口段非数字 = 非法');
});

test('【2026-12-03】扫描URL 真实地址 → 重放：接收端归一 Domain 后才落到 pkt.targetHost', () => {
  const src = read('../src/components/ReplayModule.vue');
  assert.ok(src.includes('normalizeConnectHost(incoming.Domain || incoming.targetHost'),
    'receivePacket 必须把载荷 Domain/targetHost 归一成 host[:port]');
  assert.ok(src.includes('normalizeConnectHost(incoming.Domain'),
    'HttpReceivePacket（扫描URL 行入口）同样必须归一 Domain');
});

test('【2026-12-03】爆破列表同款语义：双击只写步骤 targetHost，不写回报文模板', () => {
  const tab = read(BRUTE_TAB);
  assert.ok(!tab.includes('applyHostToTemplate'), '爆破 Host 标签确认编辑不得写回报文模板');
  assert.ok(/commitHostEdit[\s\S]{0,600}patch-step', props\.activeStep, \{ targetHost: display \}/.test(tab),
    '确认编辑必须落到步骤 targetHost（真实连接地址覆写）');
  assert.ok(tab.includes("editor.on('paste'"), '爆破编辑器必须挂粘贴监听（全选粘贴重新初始化）');
  // 发送到重放：真实地址优先步骤覆写
  assert.ok(/const realHost = normalizeConnectHost\(curStep\.value\?\.targetHost \|\| ''\) \|\| target\.connectHost/.test(tab),
    '爆破 → 重放必须携带真实连接地址（步骤覆写优先）');

  const mod = read(BRUTE_MODULE);
  assert.ok(/function loadPacket\([\s\S]*?targetHost = ''/.test(mod), 'loadPacket 必须接收真实地址参数');
  assert.ok(mod.includes('String(incoming.Domain || incoming.targetHost'), 'acceptBrutePacket 必须读取载荷真实地址');
  assert.ok(mod.includes('TargetHost: normalizeConnectHost(s.targetHost'), '链式步骤下发必须带 TargetHost');
  assert.ok(mod.includes("TargetHost: normalizeConnectHost(mainStepForWire()?.targetHost"), '单包下发必须带 TargetHost');
});

test('报文解析契约：parseRequestTarget 仍是标签初始化的兜底解析器', () => {
  const t = parseRequestTarget('GET http://old.example.com:8080/a HTTP/1.1\nHost: other.com\n', false);
  assert.equal(t.host, 'old.example.com', '绝对 URL 优先');
  assert.equal(t.port, 8080);
  assert.equal(t.explicitPort, true);

  const t2 = parseRequestTarget('GET /a HTTP/1.1\nHost: old.example.com\n', false);
  assert.equal(t2.host, 'old.example.com', '无绝对 URL 时回退 Host 头');
  assert.equal(t2.explicitPort, false);
});

test('中英语言包都有域名标签提示（2026-12-03 起文案 = 真实连接地址语义）', () => {
  for (const lang of ['cn', 'en']) {
    const pack = JSON.parse(read(`../GuiConfig/language/${lang}.json`)) as Record<string, any>;
    assert.equal(typeof pack.Replay?.HostTag?.Tip, 'string', `${lang}: Replay.HostTag.Tip 缺失`);
    if (lang === 'cn') {
      assert.ok(pack.Replay.HostTag.Tip.includes('真实连接地址'), '中文文案必须体现「真实连接地址」语义');
    }
  }
});
