/**
 * POC 多报文解析与切换单元测试（2026-09-16）
 *
 * 用户反馈："请求报文和响应报文里面现在好像只能看到 1 个数据包，
 * 如果存在多个数据包应该添加上 <> 上一个、下一个数据包切换的功能"。
 *
 * 关键契约：控制器/AiAgent 用 **Go 结构体大写字段名**序列化（Round/Method/URL/…），
 * GUI 必须能把它读成多条。这条契约最容易在"某一侧改了 JSON 标签"时静默断裂
 * （表现是多报文退化成空/单条，界面上看不出是解析失败的）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parsePocPackets,
  singlePacketFallback,
  packetsOfFinding,
  showPacketSwitcher,
  clampPacketIndex,
  pickPocPacketSource,
  hasPocPackets,
  pocGroupState,
  findPocPacketsElsewhere,
  pocEmptyReason,
  ruleVariantLabel,
} from '../src/components/js/utils/caPocPackets.ts';

// 控制器落库的真实形态：Go 结构体 conf.CaPocPacket 的 JSON（字段名大写）
const goJSON = JSON.stringify([
  { Round: 1, Method: 'GET', URL: 'http://t/a.php?id=1', Request: 'GET /1 HTTP/1.1', Response: 'HTTP/1.1 500 Error', StatusCode: 500 },
  { Round: 2, Method: 'POST', URL: 'http://t/a.php', Request: 'POST /2 HTTP/1.1', Response: 'HTTP/1.1 200 OK', StatusCode: 200 },
]);

test('解析 Go 序列化的报文数组（大写字段名，两端契约）', () => {
  const ps = parsePocPackets(goJSON);
  assert.equal(ps.length, 2, '必须解析出 2 条——这正是用户看不到多报文的原因');
  assert.equal(ps[0].round, 1);
  assert.equal(ps[0].method, 'GET');
  assert.equal(ps[0].statusCode, 500);
  assert.equal(ps[1].round, 2);
  assert.equal(ps[1].response, 'HTTP/1.1 200 OK');
});

test('兼容小写字段名（历史/其它通道曾用小写）', () => {
  const ps = parsePocPackets(JSON.stringify([
    { round: 1, method: 'GET', url: 'http://a', request: 'r', response: 's', statusCode: 200, error: 'e' },
  ]));
  assert.equal(ps.length, 1);
  assert.equal(ps[0].statusCode, 200);
  assert.equal(ps[0].error, 'e');
});

test('URL 兼容 URL/Url/url 三种拼写', () => {
  for (const key of ['URL', 'Url', 'url']) {
    const ps = parsePocPackets(JSON.stringify([{ [key]: 'http://x/1' }]));
    assert.equal(ps[0].url, 'http://x/1', `${key} 应被识别`);
  }
});

test('非法/空输入返回空数组（调用方据此回退单报文）', () => {
  for (const bad of ['', '   ', null, undefined, 'not-json', '{not array}', '[]', '{}', 123]) {
    assert.deepEqual(parsePocPackets(bad as any), [], `${JSON.stringify(bad)} 应返回空数组`);
  }
});

test('单报文回退：历史数据只有 PocRequest/PocResponse', () => {
  const ps = singlePacketFallback({ PocRequest: 'GET / HTTP/1.1', PocResponse: 'HTTP/1.1 200 OK', PocMethod: 'GET', PocUrl: 'http://a', PocStatusCode: 200 });
  assert.equal(ps.length, 1);
  assert.equal(ps[0].round, 0, '单报文无轮次信息');
  assert.equal(ps[0].method, 'GET');
  assert.deepEqual(singlePacketFallback({}), [], '两者都空 → 无报文');
  assert.deepEqual(singlePacketFallback(null), []);
});

test('packetsOfFinding：多报文优先，无则回退单报文', () => {
  // ① 多报文存在 → 用多条（即使单值字段也在）
  const multi = packetsOfFinding({ PocPackets: goJSON, PocRequest: '旧单条', PocResponse: '旧响应' });
  assert.equal(multi.length, 2, '有多报文时不应回退到单条');
  // ② 无多报文 → 回退单条
  const one = packetsOfFinding({ PocRequest: 'R', PocResponse: 'S' });
  assert.equal(one.length, 1);
  // ③ 都没有 → 空
  assert.deepEqual(packetsOfFinding({}), []);
  assert.deepEqual(packetsOfFinding(null), []);
});

test('showPacketSwitcher：只有 >1 条才显示 ‹ ›', () => {
  assert.equal(showPacketSwitcher([]), false);
  assert.equal(showPacketSwitcher(parsePocPackets(JSON.stringify([{ Round: 1 }]))), false, '单条不显示切换器');
  assert.equal(showPacketSwitcher(parsePocPackets(goJSON)), true, '多条才显示');
});

test('clampPacketIndex：切换发现后序号越界要回到 0（否则显示空报文）', () => {
  // 上一条发现看的是第 3 条报文（idx=2），切到只有 1 条报文的新发现
  assert.equal(clampPacketIndex(2, 1), 0, '越界必须归零，不能返回 2');
  assert.equal(clampPacketIndex(1, 2), 1, '未越界保持');
  assert.equal(clampPacketIndex(0, 0), 0, '无报文时归零');
  assert.equal(clampPacketIndex(-1, 3), 0, '负数归零');
  assert.equal(clampPacketIndex(NaN, 3), 0);
  assert.equal(clampPacketIndex(2, 3), 2);
});

test('protocol：TCP/UDP 报文协议字段解析与归一（2026-09-16）', () => {
  // ① 多报文字段：Protocol 大小写键名都认，值小写归一
  const g = parsePocPackets(JSON.stringify([
    { Round: 1, Protocol: 'TCP', Request: '50494e47', Response: '2b504f4e47' },
    { Round: 2, protocol: 'UDP', Request: 'AA', Response: '' },
    { Round: 3, Request: 'GET / HTTP/1.1' },
  ]));
  assert.equal(g.length, 3);
  assert.equal(g[0].protocol, 'tcp', '大写 TCP 应归一为小写');
  assert.equal(g[1].protocol, 'udp', '小写键名也要认');
  assert.equal(g[2].protocol, '', '缺失协议应为空串（展示层按 http 兼容）');

  // ② 单报文回退：PocProtocol 透传
  const one = singlePacketFallback({ PocRequest: 'R', PocResponse: 'S', PocProtocol: 'TCP' });
  assert.equal(one.length, 1);
  assert.equal(one[0].protocol, 'tcp');

  // ③ 历史数据（无该字段）→ 空串，不抛错
  const legacy = singlePacketFallback({ PocRequest: 'R', PocResponse: 'S' });
  assert.equal(legacy[0].protocol, '', '历史数据无协议字段应安全为空');

  // ④ packetsOfFinding 全链路透传
  const viaFinding = packetsOfFinding({
    PocPackets: JSON.stringify([{ Round: 1, Protocol: 'tcp', Request: 'x', Response: 'y' }]),
  });
  assert.equal(viaFinding[0].protocol, 'tcp', '多报文路径也要带出协议');
});

test('dryRun：危险操作「已构建但未发送」标记透传（2026-09-16）', () => {
  // ① 多报文字段：DryRun=true 的轮次必须带出标记（界面据此提示"未发送、无响应"）
  const g = parsePocPackets(JSON.stringify([
    { Round: 1, Protocol: 'http', Request: 'POST /x HTTP/1.1', DryRun: true },
    { Round: 2, Protocol: 'http', Request: 'GET /x HTTP/1.1' },
  ]));
  assert.equal(g[0].dryRun, true, 'DryRun=true 应透传');
  assert.equal(g[1].dryRun, false, '未标记应为 false');
  assert.equal(g[0].response, '', '未发送必然无响应');

  // ② 单报文回退：由 PocDryRun=1 推出
  const one = singlePacketFallback({ PocRequest: 'POST /x HTTP/1.1', PocDryRun: 1 });
  assert.equal(one[0].dryRun, true, 'PocDryRun=1 应转为 dryRun=true');
  assert.equal(singlePacketFallback({ PocRequest: 'GET /', PocDryRun: 0 })[0].dryRun, false);

  // ③ 历史数据（无该字段）→ false，不抛错
  assert.equal(singlePacketFallback({ PocRequest: 'GET /' })[0].dryRun, false, '缺字段应安全为 false');

  // ④ 全链路
  const via = packetsOfFinding({ PocPackets: JSON.stringify([{ Round: 1, Request: 'x', DryRun: true }]) });
  assert.equal(via[0].dryRun, true, 'packetsOfFinding 也要带出');
});

// ── 报文来源的"作用域对齐"（2026-09-16 用户实测反馈） ──────────────────────
//
// 用户提问："左侧标签写着 POC成功1，既然 POC 是成功的就一定有人请求报文，
// 没有报文怎么判定成功？"
//
// 数据侧不变式成立（PocVerified 只在真实发送并抓到响应、判定通过后置位，
// 见 TestSecScanAiAgent/aiAgent/poc_verified_requires_packet_test.go），
// 矛盾出在**口径**：行标签取「整组最强判定」，详情讲的是「代表条目」。
// 本组用例固定"报文来源必须与标签同作用域"这一修复。

test('pickPocPacketSource：选中行自己有报文 → 用它，不算同组来源', () => {
  const rep = { Id: 'a', RuleName: 'PHP 命令注入', Line: 7, PocRequest: 'GET /x HTTP/1.1', PocResponse: 'HTTP/1.1 200 OK' };
  const s = pickPocPacketSource(rep, [rep, { Id: 'b', RuleName: 'PHP 命令注入（污点可达）', Line: 7 }]);
  assert.equal(s.fromSibling, false);
  assert.equal(s.finding.Id, 'a');
  assert.equal(s.packets.length, 1);
  assert.equal(s.packets[0].request, 'GET /x HTTP/1.1');
  assert.equal(s.label, '');
});

test('pickPocPacketSource：选中行无报文 → 取同组有报文的那条，并标注来源', () => {
  // 场景：同一处代码的两个检测变体，AI 实测的是「污点可达」那条（同一去重组）
  const rep = { Id: 'a', RuleName: 'PHP 命令注入（直接调用）', Line: 7 };        // 代表条目（等级最高）未验证
  const sibling = { Id: 'b', RuleName: 'PHP 命令注入（污点可达）', Line: 7, PocVerified: 1, PocRequest: 'POST /x HTTP/1.1', PocResponse: 'HTTP/1.1 200 OK' };
  const s = pickPocPacketSource(rep, [rep, sibling]);
  assert.equal(s.fromSibling, true, '报文来自同组另一条命中，界面必须标注来源');
  assert.equal(s.finding.Id, 'b');
  assert.equal(s.packets[0].request, 'POST /x HTTP/1.1');
  assert.ok(s.label.includes('污点可达') && s.label.includes('L7'), '来源描述应含规则名与行号：' + s.label);
});

test('pickPocPacketSource：优先取 PocVerified 的命中（与「POC成功」标签同源）', () => {
  // 两条都有报文：一条只是"发了没验出来"，一条实测成功——标签写 POC成功 时必须给后者
  const rep = { Id: 'a', RuleName: 'R', Line: 1 };
  const attempted = { Id: 'b', RuleName: 'R（变体1）', Line: 1, PocAttempted: 1, PocRequest: 'GET /1', PocError: '未通过判定' };
  const verified = { Id: 'c', RuleName: 'R（变体2）', Line: 1, PocAttempted: 1, PocVerified: 1, PocRequest: 'GET /2' };
  assert.equal(pickPocPacketSource(rep, [rep, attempted, verified]).finding.Id, 'c');
  // 顺序颠倒也要取到 verified（不能靠数组顺序）
  assert.equal(pickPocPacketSource(rep, [rep, verified, attempted]).finding.Id, 'c');
});

test('pickPocPacketSource：整组都没有报文 → 空来源（界面走"暂无报文"分支）', () => {
  const rep = { Id: 'a', RuleName: 'R', Line: 1 };
  const s = pickPocPacketSource(rep, [rep, { Id: 'b', RuleName: 'R', Line: 1 }]);
  assert.equal(s.finding, null);
  assert.deepEqual(s.packets, []);
  assert.equal(s.fromSibling, false);
  // 无 rep / 无 siblings 都不抛错
  assert.equal(pickPocPacketSource(null, null).packets.length, 0);
  assert.equal(pickPocPacketSource(rep, null).packets.length, 0);
  // 只有"尝试过但没报文"的兄弟也不算有报文
  assert.equal(pickPocPacketSource(rep, [rep, { Id: 'b', PocAttempted: 1, PocError: '连接超时' }]).packets.length, 0);
});

test('pickPocPacketSource：多报文（PocPackets）与单报文回退都算"有报文"', () => {
  const rep = { Id: 'a', RuleName: 'R', Line: 1 };
  const multi = { Id: 'b', PocPackets: JSON.stringify([{ Round: 1, Request: 'r1' }, { Round: 2, Request: 'r2' }]) };
  assert.equal(pickPocPacketSource(rep, [rep, multi]).packets.length, 2);
  assert.equal(hasPocPackets(multi), true);
  assert.equal(hasPocPackets({ Id: 'c', PocRequest: '' }), false, '空请求不算报文');
});

// ── 接线护栏（源码级）：面板必须用"与标签同作用域"的报文来源 ──────────────
//
// 修复点很小（一个 computed 换了取值来源），但**回退不会报错**：
// 只要有人把 `pocPackets` 改回 `packetsOfFinding(selectedFinding)`，
// 用户看到的现象就立刻复发（标签说 POC成功、报文区却空着）。
import { readFileSync } from 'node:fs';
const panelSrc = readFileSync(new URL('../src/components/CodeAuditResultPanel.vue', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'), 'utf8');
const panelCss = readFileSync(new URL('../src/components/css/CodeAuditResultPanel.css', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'), 'utf8');

test('面板：报文来源走 pickPocPacketSource（含同组其它命中），不再只看选中行', () => {
  assert.ok(panelSrc.includes('pickPocPacketSource(selectedFinding.value, selectedGroup.value?.rows || [])'),
    'pocSource 未按"选中行 + 同组命中"取值 —— 组内其它变体的报文又看不到了');
  assert.ok(/const pocPackets = computed<PocPacket\[\]>\(\(\) => pocSource\.value\.packets\)/.test(panelSrc),
    'pocPackets 未改用对齐后的来源');
  assert.ok(!/pocPackets = computed<PocPacket\[\]>\(\(\) => packetsOfFinding\(selectedFinding/.test(panelSrc),
    'pocPackets 又回到只读选中行（用户上报的"标签成功、报文空"会复发）');
  // 选中行 → 其所属去重组（按代表条目 Id 匹配，与 selectFinding 的选举口径一致）
  assert.ok(/fileFindings\.value\.find\(\(g\) => g\.rep\?\.Id === f\.Id\)/.test(panelSrc),
    'selectedGroup 未按 rep.Id 匹配去重组');
});

test('面板：报文来自同组其它命中时必须标注来源（否则"报文对不上"）', () => {
  assert.ok(panelSrc.includes('v-if="pocSource.fromSibling"'), '缺少来源标注的渲染条件');
  assert.ok(panelSrc.includes('{{ pocSource.label }}'), '来源标注未显示具体命中（规则名/行号）');
  assert.ok(panelCss.includes('.car-pkt-srcnote'), '缺少来源标注样式');
});

test('面板：本条未验证时，空状态要解释左侧「POC成功」标签的作用域', () => {
  // 2026-09-17 改口径：这条从"给一句模糊的提示"升级为"定位到具体哪一条 + 可一键跳转"。
  // 原实现（selFilePocOk 只给条数 + 文案"左侧带「POC成功」标记的条目"）经用户实测仍不解决问题：
  // 用户点的那条（L12）与真有报文的 L9 是**两处不同代码**，条数无法告诉他去哪看。
  assert.ok(panelSrc.includes('pocEmptyMsg'), '空状态未改用组口径文案 pocEmptyMsg');
  assert.ok(panelSrc.includes('pocElsewhere'), '空状态未定位"另一处有报文的代码"');
  assert.ok(panelSrc.includes('@click="jumpToPocGroup()"'), '缺少跳转到有报文那条发现的按钮');
  assert.ok(!/selFilePocOk/.test(panelSrc), 'selFilePocOk 已被 findPocPacketsElsewhere 取代，不应残留');
});

// ── 组口径的 POC 状态与空态文案（2026-09-17 用户实测反馈） ────────────────────
//
// 用户反馈："左侧树显示 POC成功1 与 未成功1，点进 comment.php:L12 那条（污点可达）
// 右侧却写『暂无 AI 构建的 POC 报文』——这到底是 bug 还是怎么回事？"
//
// 真实数据（casn-bece83a9 轮次）核对结论：**不是脏数据**。自动审计按
// 「规则基准名+文件+行」去重后只验证组内一条代表（AiAgent `auditDedupRepresentatives`，
// 成本护栏），于是同一处代码的三个变体里只有「直接调用」那条拿到结论与报文：
//   comment.php:L9  组的「直接调用」实测成功 → 该组标「POC成功」
//   comment.php:L12 组的「直接调用」尝试失败（无报文）→ 该组标「未成功」
// 树/文件节点的 chip 是**整节点聚合**，与用户点开的那一条无关；缺陷在于详情侧此前按
// 「代表条目」说话（rep 常是未被验证的变体行），于是同一屏里出现
// "列表写 AI验证未成功 / 详情写本条自身未做 AI 验证、未构建 POC"，且组内真正的失败原因
// （存在另一行上）完全不可见。以下用例固定"详情与标签同口径、并点名哪条变体"。
const sqliBase = 'PHP SQL 注入：mysqli_query';
const mk = (o: Record<string, unknown>) => ({ File: 'comment.php', Status: 'pending', PocAttempted: 0, PocVerified: 0, PocPackets: 'null', PocError: '', ...o });
// L12 组（3 个变体）：被验证的是「直接调用」，且**失败**——组内无任何报文
const l12Rep = mk({ Id: 'f-taint-l12', RuleName: `${sqliBase}（污点可达）`, RuleIde: 'audit-rule-php-taint-mysqli-query', Line: 12 });
const l12Direct = mk({ Id: 'f-direct-l12', RuleName: `${sqliBase}（直接调用）`, RuleIde: 'audit-rule-php-direct-mysqli-query', Line: 12, Status: 'confirmed', PocAttempted: 1, PocError: 'AI 未给出可执行 POC（已尝试 1 轮，额度已用尽）' });
const l12Ctx = mk({ Id: 'f-ctx-l12', RuleName: `${sqliBase}（危险上下文）`, RuleIde: 'audit-rule-php-ctx-mysqli-query', Line: 12 });
const g12 = { key: `${sqliBase}|comment.php|12`, rep: l12Rep, rows: [l12Rep, l12Direct, l12Ctx], ids: ['f-taint-l12', 'f-direct-l12', 'f-ctx-l12'] };
// L9 组（2 个变体）：被验证的「直接调用」**成功**并有报文
const l9Rep = mk({ Id: 'f-taint-l9', RuleName: `${sqliBase}（污点可达）`, RuleIde: 'audit-rule-php-taint-mysqli-query', Line: 9 });
const l9Direct = mk({ Id: 'f-direct-l9', RuleName: `${sqliBase}（直接调用）`, RuleIde: 'audit-rule-php-direct-mysqli-query', Line: 9, Status: 'confirmed', PocAttempted: 1, PocVerified: 1, PocMethod: 'POST', PocUrl: 'http://t/comment.php', PocStatusCode: 200, PocRequest: 'POST /comment.php HTTP/1.1', PocResponse: 'HTTP/1.1 200 OK' });
const g9 = { key: `${sqliBase}|comment.php|9`, rep: l9Rep, rows: [l9Rep, l9Direct], ids: ['f-taint-l9', 'f-direct-l9'] };

test('ruleVariantLabel：取尾部变体名（全角/半角括号与无后缀）', () => {
  assert.equal(ruleVariantLabel(`${sqliBase}（直接调用）`), '直接调用');
  assert.equal(ruleVariantLabel('PHP SQL 注入 (taint)'), 'taint');
  assert.equal(ruleVariantLabel('默认管理员用户名'), '默认管理员用户名', '无后缀时原样返回，便于文案里仍能点名');
  assert.equal(ruleVariantLabel(''), '');
});

test('pocGroupState：同组内有变体被尝试但失败 → 组级 attempted 且带出真实原因', () => {
  const st = pocGroupState(l12Rep, g12.rows);
  assert.equal(st.attempted, true, '组内「直接调用」已尝试，详情不能再说"本条未做 AI 验证"');
  assert.equal(st.verified, false);
  assert.equal(st.attemptedBy, '直接调用', '必须点名是哪条变体被尝试');
  assert.equal(st.error, 'AI 未给出可执行 POC（已尝试 1 轮，额度已用尽）', '失败原因在库里的另一行上，必须带出来');
  assert.equal(st.hasPackets, false, '本条组内确实没有报文——界面显示"暂无报文"是对的');
  assert.equal(st.count, 3);
});

test('pocGroupState：组内变体实测成功 → verified + 成功的变体名 + 有报文', () => {
  const st = pocGroupState(l9Rep, g9.rows);
  assert.equal(st.attempted, true);
  assert.equal(st.verified, true);
  assert.equal(st.verifiedBy, '直接调用');
  assert.equal(st.error, '', '成功时不应把别的行的错误当成组结论');
  assert.equal(st.hasPackets, true);
});

test('pocGroupState：无组信息时退化为只看该行（不抛错、不虚报）', () => {
  assert.deepEqual(pocGroupState(null, null), {
    attempted: false, verified: false, attemptedBy: '', verifiedBy: '', error: '',
    hasPackets: false, count: 0, confirmed: false, blockedReason: '',
  });
  assert.equal(pocGroupState(l12Rep, null).attempted, false, '只给 rep 时它就是全部信息，不能凭空说尝试过');
  assert.equal(pocGroupState(l12Rep, []).count, 1);
  assert.equal(pocGroupState(l12Direct, null).attempted, true);
});

// ── 「AI 判成漏洞却没有报文」（2026-09-20 用户实测反馈） ────────────────────────
//
// 用户提问："上面打了『漏洞1』的标签，右侧也显示 AI判定为漏洞，但请求报文和响应报文里面
// 的内容都是空的——AI 都判成漏洞了，报文怎么可能是空的？POC 结论还写『未构建 POC』。"
//
// 真实库核对（会话 ais-69d3bd71，177 条发现）：20 条 confirmed 里 8 条 `PocAttempted=0`、
// 一行报文都没有，而 `AiNote` 却写着"已实测验证"。根因是 `Status=confirmed` 由**源码级判定**
// 产生（审计会话的 ReAct 循环按提示词逐条回写 confirmed），与"是否实测过"是两件事——
// 自动 POC 阶段只覆盖 auditAutoPocMinRank 以上的候选且有上限，且它在 ReAct 循环**之前**跑。
// 于是"判成漏洞但一行报文都没有"是正常形态，界面必须说清它，而不是读起来像"AI 漏了报文"。
const xssSrcOnly = mk({
  Id: 'f-srconly', RuleName: 'PHP 跨站脚本 (XSS)：echo 变量输出（污点可达）',
  File: 'sqli_blind.php', Line: 25, RiskLevel: 3, Status: 'confirmed',
});
const gSrcOnly = { key: 'xss|sqli_blind.php|25', rep: xssSrcOnly, rows: [xssSrcOnly], ids: ['f-srconly'] };

test('pocGroupState：confirmed 但从未实测 → confirmed 为真且无报文（源码判定，不是脏数据）', () => {
  const st = pocGroupState(xssSrcOnly, gSrcOnly.rows);
  assert.equal(st.confirmed, true, '组内已被判为漏洞，树上「漏洞」chip 由此而来');
  assert.equal(st.attempted, false, '从未构建过 POC —— 与"实测失败"是两回事');
  assert.equal(st.hasPackets, false);
  assert.equal(st.error, '', '没有失败记录，不得编造原因');
  assert.equal(st.blockedReason, '', '也没有"被拦住"的记录');
});

test('pocGroupState：没被尝试的原因（PocError 非空但 PocAttempted=0）必须带出来', () => {
  // 任务无可用目标时，AiAgent 在 verifyFindingWithPoc 的目标守卫处**直接返回**：
  // 只写 PocError、不置 PocAttempted（"那次根本没尝试"）。旧口径的 error 只看"被尝试过的行"，
  // 于是这条原因在界面上被整段吞掉，只剩一句「未构建 POC」。
  const noTarget = mk({
    Id: 'f-notarget', RuleName: `${sqliBase}（直接调用）`, Line: 7, Status: 'confirmed',
    PocError: '任务无可用目标（URL 与 host:port 均为空），无法执行 POC（仅源码级判定）',
  });
  const st = pocGroupState(noTarget, [noTarget]);
  assert.equal(st.attempted, false);
  assert.equal(st.error, '', '它没被尝试过，不该冒充"尝试失败的原因"');
  assert.ok(st.blockedReason.includes('仅源码级判定'), '原因必须能被界面显示出来：' + st.blockedReason);
});

test('pocEmptyReason：confirmed 无报文 → 说清是源码判定，不得说成"尚未做 AI 验证"', () => {
  const msg = pocEmptyReason({ rep: xssSrcOnly, siblings: gSrcOnly.rows, elsewhere: null, variantLabel: '污点可达' });
  assert.ok(msg.includes('源码判定'), '未点明结论来自源码判定：' + msg);
  assert.ok(msg.includes('判定为漏洞不等于已经实测过'), '未正面回答用户的疑问（判成漏洞 ≠ 已实测）');
  assert.ok(msg.includes('AI 验证'), '未给出拿到可复现报文的办法');
  assert.ok(!msg.includes('尚未做「AI 验证」'), 'AI 明明已给出结论，说成"没验证"正是用户困惑的来源');
});

test('pocEmptyReason：confirmed 且记录了"没被尝试的原因" → 原因一并显示', () => {
  const noTarget = mk({
    Id: 'f-notarget', RuleName: `${sqliBase}（直接调用）`, Line: 7, Status: 'confirmed',
    PocError: '任务无可用目标（URL 与 host:port 均为空），无法执行 POC（仅源码级判定）',
  });
  const msg = pocEmptyReason({ rep: noTarget, siblings: [noTarget], elsewhere: null, variantLabel: '直接调用' });
  assert.ok(msg.includes('任务无可用目标'), '原因必须显示（旧口径里它被整段吞掉）：' + msg);
});

test('findPocPacketsElsewhere：定位到真有报文的另一处代码（跨行，供跳转）', () => {  const e = findPocPacketsElsewhere([g12, g9], g12.key);
  assert.ok(e, 'L12 没有报文、L9 有 → 必须找到 L9 供跳转');
  assert.equal(e!.group.key, g9.key);
  assert.equal(e!.line, 9);
  assert.equal(e!.variant, '直接调用');
  assert.equal(e!.finding.Id, 'f-direct-l9', '必须指向真正持有报文的那条变体行');
  // 排除自身：只有它自己有报文时不应返回自己（否则跳转原地打转）
  assert.equal(findPocPacketsElsewhere([g12, g9], g9.key), null);
  assert.equal(findPocPacketsElsewhere([g12], g12.key), null);
  assert.equal(findPocPacketsElsewhere(null, 'x'), null);
});

test('findPocPacketsElsewhere：优先"实测成功"的组，而不是"试过但失败但也有报文"的组', () => {
  const attemptedOnly = { key: 'a|f|1', rep: { Id: 'a1', Line: 1 }, rows: [{ Id: 'a1', Line: 1, PocAttempted: 1, PocRequest: 'GET /a' }] };
  const verified = { key: 'a|f|2', rep: { Id: 'a2', Line: 2 }, rows: [{ Id: 'a2', Line: 2, PocVerified: 1, PocRequest: 'GET /b' }] };
  const e = findPocPacketsElsewhere([attemptedOnly, verified], 'x');
  assert.equal(e!.line, 2, '须与「POC成功」chip 同源：chip 指的那条才是用户想看的');
});

test('pocEmptyReason：组内已尝试但失败 → 说出原因与变体，不得再用"本条未做 AI 验证"掩盖', () => {
  const msg = pocEmptyReason({ rep: l12Rep, siblings: g12.rows, elsewhere: findPocPacketsElsewhere([g12, g9], g12.key), variantLabel: '污点可达' });
  assert.ok(msg.includes('已由 AI 尝试构建 POC，但未验证成功'), '未说明本处代码其实已被尝试：' + msg);
  assert.ok(msg.includes('直接调用'), '未点名被尝试的变体，用户仍分不清是哪一条');
  assert.ok(msg.includes('AI 未给出可执行 POC（已尝试 1 轮，额度已用尽）'), '未带出真实失败原因');
  assert.ok(msg.includes('另一处代码') && msg.includes('L9'), '未把「POC成功」标记的归属说清（L9）');
  assert.ok(!msg.includes('本条自身未做'), '旧文案会与列表标签「AI验证未成功」自相矛盾');
});

test('pocEmptyReason：组内从未尝试但别处有报文 → 说清 chip 属于另一处代码', () => {
  const never = mk({ Id: 'x', RuleName: `${sqliBase}（危险上下文）`, Line: 42 });
  const msg = pocEmptyReason({ rep: never, siblings: [never], elsewhere: findPocPacketsElsewhere([g12, g9], 'no-such-key'), variantLabel: '危险上下文' });
  assert.ok(msg.includes('「危险上下文」变体自身未做 AI 验证'), '要点名是哪条变体未验证：' + msg);
  assert.ok(msg.includes('另一处代码'), '未说明 POC成功 chip 的归属');
});

test('pocEmptyReason：都没有 → 保持原引导（验证/自动构建两条路）', () => {
  const rep = mk({ Id: 'x', RuleName: `${sqliBase}（污点可达）`, Line: 42 });
  const msg = pocEmptyReason({ rep, siblings: [rep], elsewhere: null, variantLabel: '污点可达' });
  assert.ok(msg.includes('尚未做「AI 验证」'));
  assert.ok(msg.includes('自动构建代码审计 POC'));
  // 组内尝试过、但没传 elsewhere（同节点同文件内确实没有别的报文）时，仍要说原因
  const msg2 = pocEmptyReason({ rep: l12Rep, siblings: g12.rows, elsewhere: null, variantLabel: '污点可达' });
  assert.ok(msg2.includes('已由 AI 尝试构建 POC，但未验证成功') && msg2.includes('额度已用尽'));
  assert.ok(!msg2.includes('另一处代码'), '没有可跳转目标时不得凭空提"另一处"');
});

test('面板：详情侧的 POC 结论与空态必须按**组口径**取值（与列表标签同源）', () => {
  assert.ok(panelSrc.includes('pocGroupState(selectedFinding.value, selectedGroup.value?.rows || [])'),
    'pocGroup 未按"选中行 + 同组命中"汇总 —— 又会回到"详情说未构建、列表说未成功"');
  assert.ok(/const pocTagText = computed\(\(\) => \{[\s\S]{0,400}?pocGroup\.value/.test(panelSrc),
    'POC 结论标签未改用组口径');
  assert.ok(!/if \(f\.PocVerified\) return 'POC 验证成功'/.test(panelSrc),
    'POC 结论标签又回到只看 selectedFinding（代表条目）');
  assert.ok(panelSrc.includes('pocGroup.error'), '失败原因未取组内那条被尝试命中的 PocError');
  // 方法/URL/状态码应取"实际发出请求的那条命中"（可能是同组变体），否则与报文页签对不上
  assert.ok(panelSrc.includes('const pocEvidence = computed<any>(() => pocSource.value.finding || selectedFinding.value)'),
    'POC 元信息未对齐到实际发送请求的那条命中');
  assert.ok(panelCss.includes('.car-poc-jump'), '缺少跳转按钮样式');
});

test('面板：confirmed 无报文时必须显示"源码判定"标签与"未执行 POC 的原因"', () => {
  // 标签：不能再用笼统的「未构建 POC」——它与右侧「AI判定为漏洞」并排出现时，
  // 用户只能得出"AI 漏了报文"这个错误结论（2026-09-20 用户实测反馈）。
  assert.ok(panelSrc.includes("t('CaResult.Poc.NotBuiltSourceOnly')"),
    'POC 结论标签未区分"源码判定"与"从未验证"');
  assert.ok(/if \(st\.confirmed\) return t\('CaResult\.Poc\.NotBuiltSourceOnly'\)/.test(panelSrc),
    'confirmed 分支未接在 pocTagText 里（顺序不对会先落到「未构建 POC」）');
  // 原因块：PocError 非空但 PocAttempted=0 时也要显示（旧口径只看被尝试过的行，原因被吞掉）
  assert.ok(panelSrc.includes('pocGroup.blockedReason'), '「没被尝试」的原因未接到界面上');
  assert.ok(panelSrc.includes("$t('CaResult.Poc.BlockedReasonLabel')"), '原因块缺少标题文案');
  // 两个原因块互斥渲染（v-else-if），避免同一处叠两行
  assert.ok(/v-if="pocGroup\.error"[\s\S]{0,1500}?v-else-if="pocGroup\.blockedReason"/.test(panelSrc),
    '两个原因块应互斥（error 优先，blockedReason 兜底）');
});

