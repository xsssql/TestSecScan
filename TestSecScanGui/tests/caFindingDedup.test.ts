/**
 * 代码审计结果去重 + AI 判定标签单元测试（2026-09-13）
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
// 被测 .ts 模块的文案由 i18nText 的 tt() 取：单测里注入 cn 版翻译器，
// 让「断言中文值」的用例与中文环境下的实际渲染口径一致（必须排在被测模块之前）。
useCnTranslator();
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  normRuleBase,
  normAuditPath,
  caDedupKey,
  dedupCaFindings,
  aiVerdictOfFinding,
  aiVerdictOfGroup,
  aiVerdictOfFindings,
  aiVerdictDistributionOfGroups,
  capVerdictDistribution,
  formatVerdictDistribution,
  needsPocBuild,
  groupNeedsPocBuild,
  pocBuildIdsOfGroup,
} from '../src/components/js/utils/caFindingDedup.ts';

const f = (o: Record<string, any>) => ({
  Id: o.Id || 'id-' + Math.random(),
  RuleIde: o.RuleIde || 'rule-1',
  RuleName: o.RuleName || 'PHP SQL 注入：mysqli_query',
  File: o.File || 'admin.php',
  Line: o.Line ?? 31,
  RiskLevel: o.RiskLevel ?? 3,
  LevelOverride: o.LevelOverride,
  Status: o.Status,
  AiNote: o.AiNote,
  PocAttempted: o.PocAttempted,
  PocVerified: o.PocVerified,
  PocError: o.PocError,
});

test('normRuleBase 去掉尾部变体说明', () => {
  assert.equal(normRuleBase('PHP 命令注入：shell_exec（直接调用）'), 'PHP 命令注入：shell_exec');
  assert.equal(normRuleBase('PHP 命令注入：shell_exec（污点可达）'), 'PHP 命令注入：shell_exec');
  assert.equal(normRuleBase('PHP SQL 注入：mysqli_query（危险上下文）'), 'PHP SQL 注入：mysqli_query');
  assert.equal(normRuleBase('无变体规则'), '无变体规则');
});

test('normAuditPath 去掉主机前缀', () => {
  assert.equal(normAuditPath('127.0.0.1/ping.php'), 'ping.php');
  assert.equal(normAuditPath('localhost/a/b/comment.php'), 'a/b/comment.php');
  assert.equal(normAuditPath('a/b/ping.php'), 'a/b/ping.php');
  assert.equal(normAuditPath('ping.php'), 'ping.php');
});

test('dedupCaFindings 同一文件:行 的不同变体合并为一条', () => {
  // 真实场景：ping.php:7 同时被「直接调用」「污点可达」命中，其中一条路径还带主机前缀
  const rows = [
    f({ Id: 'a', RuleName: 'PHP 命令注入：shell_exec（直接调用）', File: 'ping.php', Line: 7, RiskLevel: 4 }),
    f({ Id: 'b', RuleName: 'PHP 命令注入：shell_exec（污点可达）', File: 'ping.php', Line: 7, RiskLevel: 4 }),
    f({ Id: 'c', RuleName: 'PHP 命令注入：shell_exec（直接调用）', File: '127.0.0.1/ping.php', Line: 7, RiskLevel: 4 }),
    f({ Id: 'd', RuleName: 'PHP SQL 注入：mysqli_query（直接调用）', File: 'comment.php', Line: 9, RiskLevel: 4 }),
  ];
  const groups = dedupCaFindings(rows);
  assert.equal(groups.length, 2, 'ping.php:7 三条应合并为一条，加 comment.php 一条');
  const ping = groups.find(g => g.key.startsWith('PHP 命令注入'))!;
  assert.equal(ping.count, 3);
  assert.deepEqual(ping.ids.sort(), ['a', 'b', 'c']);
  assert.equal(ping.worstLevel, 4);
  assert.ok(ping.variants.length >= 1 && ping.variants.every(v => !v.includes('（')), '变体名应去说明');
});

test('dedupCaFindings 代表条目取等级最高者，排序按等级降序', () => {
  const rows = [
    f({ Id: 'low', RuleName: 'R', File: 'a.php', Line: 1, RiskLevel: 1 }),
    f({ Id: 'high', RuleName: 'R', File: 'a.php', Line: 1, RiskLevel: 4 }),
    f({ Id: 'mid', RuleName: 'R2', File: 'b.php', Line: 2, RiskLevel: 2 }),
  ];
  const groups = dedupCaFindings(rows)
  assert.equal(groups[0].rep.Id, 'high', '等级最高的应为代表');
  assert.equal(groups[0].worstLevel, 4);
  assert.equal(groups[1].worstLevel, 2);
});

test('dedupCaFindings 人工等级覆盖参与去重与代表选取', () => {
  const rows = [
    f({ Id: 'x', RuleName: 'R', File: 'a.php', Line: 1, RiskLevel: 4, LevelOverride: 1 }),
    f({ Id: 'y', RuleName: 'R', File: 'a.php', Line: 1, RiskLevel: 2 }),
  ];
  const g = dedupCaFindings(rows)[0]
  assert.equal(g.worstLevel, 2, 'x 被降为低危(1)，代表应为 y(中危2)')
  assert.equal(g.rep.Id, 'y')
});

test('aiVerdictOfFinding 由 Status/POC 字段推导标签', () => {
  assert.equal(aiVerdictOfFinding(f({ Status: 'false_positive' }))?.label, 'AI判定误报');
  assert.equal(aiVerdictOfFinding(f({ Status: 'confirmed', PocVerified: 1 }))?.label, 'AI构建POC成功');
  assert.equal(aiVerdictOfFinding(f({ Status: 'confirmed' }))?.label, 'AI判定为漏洞');
  assert.equal(aiVerdictOfFinding(f({ Status: 'pending', PocAttempted: 1, PocError: 'x' }))?.label, 'AI验证未成功');
  assert.equal(aiVerdictOfFinding(f({ Status: 'ignored' }))?.label, '已忽略');
  assert.equal(aiVerdictOfFinding(f({ Status: 'pending' })), null, '待验证无判定标签');
});

test('aiVerdictOfFinding：验证执行失败（会话/网络/token/解析）→ AI判定错误', () => {
  // 镜像 AiAgent caVerifyFailPrefix：Status 仍为 pending，靠 AiNote 前缀识别
  assert.equal(
    aiVerdictOfFinding(f({ Status: 'pending', AiNote: '[AI验证失败] LLM 调用失败: token 已用完' }))?.label,
    'AI判定错误'
  );
  assert.equal(
    aiVerdictOfFinding(f({ Status: 'pending', AiNote: '[AI验证失败] 配置限制：LLM 调用额度为 0，未执行源码判定' }))?.cls,
    'v-err'
  );
  // 与"从未验证"区分：无前缀仍是待验证
  assert.equal(aiVerdictOfFinding(f({ Status: 'pending', AiNote: 'AI 预注记' })), null);
});

test('aiVerdictOfFinding：POC 尝试失败优先于「判定为漏洞」暴露', () => {
  const r = aiVerdictOfFinding(f({ Status: 'confirmed', PocAttempted: 1, PocVerified: 0, PocError: '连接超时' }));
  assert.equal(r?.label, 'AI验证未成功');
});

test('aiVerdictOfGroup 取优先级最高判定（POC成功 > 误报）', () => {
  const rows = [
    f({ Id: 'a', RuleName: 'R', File: 'a.php', Line: 1, Status: 'false_positive' }),
    f({ Id: 'b', RuleName: 'R（变体）', File: 'a.php', Line: 1, Status: 'confirmed', PocVerified: 1 }),
  ];
  const g = dedupCaFindings(rows)[0]
  assert.equal(aiVerdictOfGroup(g)?.label, 'AI构建POC成功');
});

test('aiVerdictOfFindings 空集合返回 null', () => {
  assert.equal(aiVerdictOfFindings([]), null);
});

// ── 聚合节点的判定分布（2026-09-16） ─────────────────────────────────────────
// 用"各类各多少条"替代单一代表标签：组内既有 POC 成功又有失败时，
// 单标签（取优先级最高者）会把整组说成"成功"，用户据此误判。

// 造 N 条互不重复的发现（不同文件+行 → 去重键不同 → 各自成组）
const many = (n: number, o: Record<string, any>, tag = 'x') =>
  Array.from({ length: n }, (_, i) => f({ ...o, Id: `${tag}-${i}`, File: `${tag}${i}.php`, Line: 1 }))

test('分布：成功与失败并存时两类都列出（不再并成单一标签）', () => {
  const groups = dedupCaFindings([
    ...many(1, { Status: 'confirmed', PocAttempted: 1, PocVerified: 1, RuleName: 'R', File: 'ok.php' }, 'ok'),
    ...many(9, { Status: 'confirmed', PocAttempted: 1, PocVerified: 0, PocError: '连接超时', RuleName: 'R' }, 'fail'),
  ])
  const dist = aiVerdictDistributionOfGroups(groups)
  const byCls = Object.fromEntries(dist.map(d => [d.cls, d.count]))
  assert.equal(byCls['v-poc'], 1, 'POC 成功应为 1 条');
  assert.equal(byCls['v-pocfail'], 9, 'POC 失败应为 9 条');
  // 对照：单一代表标签只会说"成功"，这正是要修掉的失真
  assert.equal(aiVerdictOfFindings(groups.flatMap(g => g.rows))?.label, 'AI构建POC成功');
});

test('分布：各桶条数之和 = 传入的去重组数量（与节点 count 徽标同口径）', () => {
  const groups = dedupCaFindings([
    ...many(3, { Status: 'confirmed', PocVerified: 1, PocAttempted: 1, RuleName: 'R', File: 'a.php' }, 'a'),
    ...many(2, { Status: 'false_positive', RuleName: 'R' }, 'b'),
    ...many(4, { Status: 'pending', RuleName: 'R' }, 'c'),
  ])
  const dist = aiVerdictDistributionOfGroups(groups)
  assert.equal(dist.reduce((s, d) => s + d.count, 0), groups.length);
});

test('分布：只要有任一条已判定，未验证项也单列「待验证」桶', () => {
  const groups = dedupCaFindings([
    ...many(2, { Status: 'confirmed', PocVerified: 1, PocAttempted: 1, RuleName: 'R', File: 'a.php' }, 'a'),
    ...many(3, { Status: 'pending', RuleName: 'R' }, 'p'),
  ])
  const dist = aiVerdictDistributionOfGroups(groups)
  const pending = dist.find(d => d.cls === 'v-pending')
  assert.equal(pending?.count, 3, '未验证的 3 条不能藏起来，否则各桶相加对不上节点条数');
});

test('分布：全是待验证时返回空数组（与"未验证就不显示"观感一致）', () => {
  const groups = dedupCaFindings(many(5, { Status: 'pending', RuleName: 'R' }, 'p'))
  assert.deepEqual(aiVerdictDistributionOfGroups(groups), []);
  assert.deepEqual(aiVerdictDistributionOfGroups([]), [], '空集同理');
});

test('分布：按强度排序（POC成功 > 误报 > 判定为漏洞 > 判定错误 > 验证未成功 > 已忽略 > 待验证）', () => {
  const groups = dedupCaFindings([
    ...many(1, { Status: 'ignored', RuleName: 'R', File: 'g.php' }, 'g'),
    ...many(1, { Status: 'confirmed', PocAttempted: 1, PocVerified: 0, PocError: 'x', RuleName: 'R', File: 'f.php' }, 'f'),
    ...many(1, { Status: 'pending', AiNote: '[AI验证失败] 额度为 0', RuleName: 'R', File: 'e.php' }, 'e'),
    ...many(1, { Status: 'confirmed', RuleName: 'R', File: 'c.php' }, 'c'),
    ...many(1, { Status: 'false_positive', RuleName: 'R', File: 'b.php' }, 'b'),
    ...many(1, { Status: 'confirmed', PocAttempted: 1, PocVerified: 1, RuleName: 'R', File: 'a.php' }, 'a'),
    ...many(1, { Status: 'pending', RuleName: 'R', File: 'p.php' }, 'p'),
  ])
  assert.deepEqual(
    aiVerdictDistributionOfGroups(groups).map(d => d.cls),
    ['v-poc', 'v-fp', 'v-conf', 'v-err', 'v-pocfail', 'v-ign', 'v-pending']
  );
});

test('分布：同一去重组内的多变体只计一次（计数单位是条目，不是原始行）', () => {
  // 同一 规则基准名+文件+行 的两条变体 → 合并为 1 组
  const groups = dedupCaFindings([
    f({ Id: 'v1', RuleName: 'PHP SQL 注入（直接调用）', File: 'x.php', Line: 7, Status: 'confirmed', PocVerified: 1, PocAttempted: 1 }),
    f({ Id: 'v2', RuleName: 'PHP SQL 注入（污点可达）', File: 'x.php', Line: 7, Status: 'confirmed', PocVerified: 1, PocAttempted: 1 }),
  ])
  assert.equal(groups.length, 1, '前提：两条变体被去重合并为 1 条');
  const dist = aiVerdictDistributionOfGroups(groups)
  assert.equal(dist.reduce((s, d) => s + d.count, 0), 1, '应记为 1 条，而非把 2 行都算上');
});

test('分布：行内最多 2 个 chip，其余折叠为 +N（防 380px 树行溢出）', () => {
  const groups = dedupCaFindings([
    ...many(1, { Status: 'confirmed', PocAttempted: 1, PocVerified: 1, RuleName: 'R', File: 'a.php' }, 'a'),
    ...many(1, { Status: 'false_positive', RuleName: 'R', File: 'b.php' }, 'b'),
    ...many(2, { Status: 'confirmed', RuleName: 'R', File: 'c.php' }, 'c'),
    ...many(3, { Status: 'pending', RuleName: 'R', File: 'd.php' }, 'd'),
  ])
  const v = capVerdictDistribution(aiVerdictDistributionOfGroups(groups))
  assert.equal(v.shown.length, 2, '只渲染 2 个 chip');
  // 排序是强度降序 → 被折叠的一定是最弱的类别
  assert.deepEqual(v.shown.map(d => d.cls), ['v-poc', 'v-fp']);
  assert.equal(v.moreCats, 2, '折叠了「漏洞」与「待验证」两类');
  assert.equal(v.moreCount, 5, '折叠条数 2+3=5');
  assert.equal(v.shown.length + v.moreCats, aiVerdictDistributionOfGroups(groups).length, '总数守恒');
});

test('分布：类别数不超过上限时不折叠（max 可调）', () => {
  const groups = dedupCaFindings([
    ...many(1, { Status: 'confirmed', PocVerified: 1, PocAttempted: 1, RuleName: 'R', File: 'a.php' }, 'a'),
    ...many(9, { Status: 'confirmed', PocAttempted: 1, PocVerified: 0, PocError: 'x', RuleName: 'R', File: 'b.php' }, 'b'),
  ])
  const dist = aiVerdictDistributionOfGroups(groups)
  const v = capVerdictDistribution(dist)
  assert.equal(v.shown.length, 2);
  assert.equal(v.moreCats, 0, '恰好等于上限 → 不产生 +N');
  assert.equal(v.moreCount, 0);
  assert.deepEqual(capVerdictDistribution(dist, 1).shown.map(d => d.cls), ['v-poc']);
  assert.deepEqual(capVerdictDistribution([]).shown, []);
});

// ── 「AI构建POC」入选判据（2026-09-16） ──────────────────────────────────────
// 判据必须与控制器 dispatch.caFindingNeedsPocBuild 逐字一致：
// GUI 用它算右键菜单条数，控制器用它做实际筛选；不一致会出现"菜单说 12 条、只提交 9 条"。

test('needsPocBuild：从未构建过 POC 的发现才入选', () => {
  assert.equal(needsPocBuild(f({ Status: 'pending', PocAttempted: 0 })), true, '从未构建 → 入选');
  assert.equal(needsPocBuild(f({ Status: 'confirmed' })), true, '有结论但没试过 POC → 仍入选');
  assert.equal(needsPocBuild(f({ Status: 'pending', PocAttempted: 1 })), false, '试过（哪怕失败）→ 不入选');
  assert.equal(needsPocBuild(f({ Status: 'confirmed', PocAttempted: 1, PocVerified: 1 })), false, '构建成功 → 不入选');
});

test('needsPocBuild：已明确否定的结论不入选（即便没试过 POC）', () => {
  assert.equal(needsPocBuild(f({ Status: 'false_positive', PocAttempted: 0 })), false, 'AI 判误报');
  assert.equal(needsPocBuild(f({ Status: 'ignored', PocAttempted: 0 })), false, '人工忽略');
});

test('needsPocBuild：空值安全', () => {
  assert.equal(needsPocBuild(undefined as any), false);
  assert.equal(needsPocBuild(null as any), false);
});

test('pocBuildIdsOfGroup：只取组内需构建的行 Id，且不改变组的其它语义', () => {
  const groups = dedupCaFindings([
    f({ Id: 'ok1', RuleName: 'R', File: 'a.php', Line: 1, PocAttempted: 1, PocVerified: 1, Status: 'confirmed' }),
    f({ Id: 'new1', RuleName: 'R', File: 'b.php', Line: 2, Status: 'pending' }),
  ])
  const ids = groups.flatMap(g => pocBuildIdsOfGroup(g))
  assert.deepEqual(ids, ['new1'], '已构建成功的 ok1 不应被再次提交');
});

test('groupNeedsPocBuild：组内任一行需要即为 true', () => {
  const g1 = dedupCaFindings([f({ Id: 'a', RuleName: 'R', File: 'a.php', Line: 1, PocAttempted: 1, Status: 'confirmed' })])
  assert.equal(groupNeedsPocBuild(g1[0]), false, '全部已构建 → false');
  // 同一 规则基准名+文件+行 的两条变体合并为一组：一条已构建、一条没有
  const g2 = dedupCaFindings([
    f({ Id: 'a', RuleName: 'R（直接调用）', File: 'a.php', Line: 1, PocAttempted: 1, Status: 'confirmed' }),
    f({ Id: 'b', RuleName: 'R（污点可达）', File: 'a.php', Line: 1, Status: 'pending' }),
  ])
  assert.equal(g2.length, 1, '前提：两条变体合为一组');
  assert.equal(groupNeedsPocBuild(g2[0]), true, '组内有一条需构建 → true');
});

test('分布：短名与全称（tooltip 摘要）', () => {
  const groups = dedupCaFindings([
    ...many(1, { Status: 'confirmed', PocAttempted: 1, PocVerified: 1, RuleName: 'R', File: 'a.php' }, 'a'),
    ...many(9, { Status: 'confirmed', PocAttempted: 1, PocVerified: 0, PocError: 'x', RuleName: 'R', File: 'b.php' }, 'b'),
  ])
  const dist = aiVerdictDistributionOfGroups(groups)
  assert.equal(dist[0].short, 'POC成功');
  assert.equal(dist[1].short, '未成功');   // 简称压到 2~4 字，全称在 tooltip 里
  assert.equal(dist[0].label, 'AI构建POC成功', '全称不变');
  assert.equal(dist[1].label, 'AI验证未成功');
  assert.equal(formatVerdictDistribution(dist), 'AI构建POC成功 1 / AI验证未成功 9');
});
