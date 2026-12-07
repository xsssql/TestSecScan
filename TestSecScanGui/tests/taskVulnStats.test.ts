/**
 * 任务列表「漏洞统计」口径测试（2026-09-17）
 *
 * 由来（用户实测）：任务明明扫出很多漏洞，任务列表的「漏洞统计」列却显示「暂无漏洞」。
 * 根因是控制器侧 `webScanTask.Critical/High/Medium/Low` 从建表起**没有任何写入点**（恒为 0），
 * 与扫描结果无关；修法改成按需聚合 `scan_vuln_result`（按 TaskIde × CurrentRank）。
 *
 * 本文件钉住 GUI 侧的**展示口径**，其中最容易出错的正是用户追加要求的那一条：
 * **误报必须被排除**——误报/忽略是人工排除项，无论如何都不能计入四级与「漏洞总数」，
 * 但又必须在界面上可见（否则用户以为统计漏了）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
// i18n 化的 .ts 工具必须注入翻译器（本模块文案走 tt()）：helper 在 import 时自动注入 cn 版
import { useCnTranslator, useEnTranslator, hasCJK } from './helpers/i18nTest.ts';
import {
  activeVulnTotal,
  totalVulnCount,
  excludedVulnTotal,
  hasNoVulnAtAll,
  vulnStateTip,
  vulnTotalTip,
  activeRankBadges,
  excludedStateBadges,
} from '../src/utils/taskVulnStats.ts';

test('活跃漏洞数只算四级（危+高+中+低），误报/忽略/已修复都不算', () => {
  assert.equal(activeVulnTotal({ Critical: 2, High: 3, Medium: 4, Low: 5 }), 14);
  // 只有排除项/已修复时，活跃数必须是 0（这是"误报不算漏洞"的核心断言）
  assert.equal(activeVulnTotal({ False: 20, Ignore: 3, Fixed: 7 }), 0);
  assert.equal(activeVulnTotal({ Critical: 1, False: 99 }), 1);
  assert.equal(activeVulnTotal(null), 0);
  assert.equal(activeVulnTotal(undefined), 0);
  assert.equal(activeVulnTotal({}), 0);
});

test('漏洞总数 = 四级 + 已修复（与总览 TotalVulns 同式，用户要求"列表也含已修复"）', () => {
  assert.equal(totalVulnCount({ Critical: 2, High: 3, Medium: 4, Low: 5, Fixed: 6 }), 20);
  // 已修复单独构成总数（修复过 ≠ 没发现过）
  assert.equal(totalVulnCount({ Fixed: 3 }), 3);
  assert.equal(totalVulnCount({ Critical: 1, Fixed: 2 }), 3);
  // 误报/忽略永远不计入总数
  assert.equal(totalVulnCount({ False: 20, Ignore: 5 }), 0);
  assert.equal(totalVulnCount({ Critical: 1, False: 9, Ignore: 9, Fixed: 1 }), 2);
  assert.equal(totalVulnCount(null), 0);
  // 不变式：总数 ≥ 四级之和，差额恰好是已修复
  for (const t of [{}, { Low: 2 }, { Fixed: 4 }, { Critical: 1, Fixed: 9 }, { False: 3, Fixed: 2 }]) {
    assert.equal(totalVulnCount(t) - activeVulnTotal(t), (t as any).Fixed || 0);
  }
});

test('误报/忽略不计入漏洞数，但单独可统计', () => {
  const t = { Critical: 1, False: 8, Ignore: 2, Fixed: 4 };
  assert.equal(activeVulnTotal(t), 1, '误报/忽略/已修复都不能进活跃数');
  assert.equal(totalVulnCount(t), 5, '漏洞总数 = 活跃 1 + 已修复 4（误报/忽略不计入）');
  assert.equal(excludedVulnTotal(t), 10, '排除项合计 = 误报 + 忽略（已修复属已闭环，不在此列）');
});

test('负数/非数字/缺失一律按 0 处理（防脏数据把数字算成 NaN 或负数）', () => {
  const t: any = { Critical: -5, High: 'x', Medium: undefined, Low: 2, False: NaN };
  assert.equal(activeVulnTotal(t), 2);
  assert.equal(excludedVulnTotal(t), 0);
  assert.ok(Number.isFinite(activeVulnTotal(t)));
});

test('空态判定：只有"四级 + 误报/忽略/已修复"全为 0 才显示「暂无漏洞」', () => {
  // 真的什么都没有
  assert.equal(hasNoVulnAtAll({}), true);
  assert.equal(hasNoVulnAtAll(null), true);
  // 有活跃漏洞
  assert.equal(hasNoVulnAtAll({ Low: 1 }), false);
  // **全被标为误报**：不能显示"暂无漏洞"（结果面板里明明有一堆记录，显示"暂无"会让用户以为漏统计）
  assert.equal(hasNoVulnAtAll({ False: 20 }), false, '只有误报时也必须有内容，否则用户以为统计漏了');
  assert.equal(hasNoVulnAtAll({ Ignore: 1 }), false);
  assert.equal(hasNoVulnAtAll({ Fixed: 1 }), false, '只有已修复也算"有内容"（总数含已修复）');
});

test('徽章只在数量 > 0 时出现，顺序为 危→高→中→低', () => {
  assert.deepEqual(activeRankBadges({ High: 2, Low: 7 }).map((b) => b.label), ['高', '低']);
  assert.deepEqual(activeRankBadges({ Critical: 1, High: 2, Medium: 3, Low: 4 }).map((b) => b.label),
    ['危', '高', '中', '低']);
  assert.deepEqual(activeRankBadges({}), []);
  // CSS 类名后缀与组件里的 vuln-<cls> / vuln-count-<cls> 对应
  assert.deepEqual(activeRankBadges({ Critical: 1 }).map((b) => b.cls), ['critical']);
});

test('排除项徽章顺序为 误报→忽略→已修复，且带对应样式后缀', () => {
  const badges = excludedStateBadges({ Fixed: 3, False: 1, Ignore: 2 });
  assert.deepEqual(badges.map((b) => b.label), ['误报', '忽略', '已修复']);
  assert.deepEqual(badges.map((b) => b.cls), ['false', 'ignore', 'fixed']);
  assert.deepEqual(excludedStateBadges({ Critical: 5 }), [], '只有活跃等级时不显示排除项徽章');
});

test('漏洞总数悬浮说明写出算式（含已修复），便于与四级徽章核对', () => {
  const tip = vulnTotalTip({ Critical: 2, High: 1, Medium: 3, Low: 4, Fixed: 5, False: 6, Ignore: 7 });
  for (const want of ['漏洞总数 15', '危2', '高1', '中3', '低4', '已修复5', '误报 6', '已忽略 7', '不计入总数']) {
    assert.ok(tip.includes(want), `总数说明缺少 ${want}: ${tip}`);
  }
  // 无排除项时不出现"不计入总数"这种无意义后缀
  const plain = vulnTotalTip({ Critical: 1 });
  assert.ok(!plain.includes('不计入总数'), plain);
});

test('悬浮说明把"哪些不计入"讲清楚（数字对不上时用户能自查）', () => {
  const tip = vulnStateTip({ Critical: 1, High: 2, Medium: 3, Low: 4, False: 5, Ignore: 6, Fixed: 7 });
  for (const want of ['严重 1', '高危 2', '中危 3', '低危 4', '误报 5', '已忽略 6', '已修复 7', '不计入']) {
    assert.ok(tip.includes(want), `说明缺少 ${want}: ${tip}`);
  }
  // 没有任何排除项时不出现"不计入"这种无意义后缀
  const plain = vulnStateTip({ Critical: 1 });
  assert.ok(!plain.includes('不计入') && !plain.includes('误报'), plain);
  assert.ok(vulnStateTip(null).includes('严重 0'), '空数据也要给出可读说明');
});

test('GUI 口径必须与控制器 conf.VulnRankStats.AddRank 的取值全集一致（防两端分叉）', () => {
  // 控制器侧取值：4/3/2/1 为活跃等级；false/ignore 人工排除；fixed 已闭环。
  // 这里正面钉住 GUI 的字段映射，任何一侧改口径都会在 diff 里暴露。
  const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
  const go = readFileSync(p('../../TestSecController/config/ScanResult.go'), 'utf8');
  for (const [rank, field] of [['"4"', 'Critical'], ['"3"', 'High'], ['"2"', 'Medium'], ['"1"', 'Low'],
    ['"false"', 'False'], ['"ignore"', 'Ignore'], ['"fixed"', 'Fixed']]) {
    assert.ok(new RegExp(`${rank}:\\s*\\n\\s*return &s\\.${field}`).test(go),
      `控制器 AddRank 的 ${rank} 未映射到 ${field}（两端口径已分叉）`);
  }
  // 控制器必须仍把 AddRank 作为唯一入口（面板走它，列表聚合也走它）
  const dispatch = readFileSync(p('../../TestSecController/dispatch/ScanVulnResult.go'), 'utf8');
  assert.ok(dispatch.includes('stats.AddRank(curRank)'), '扫描结果面板未走统一口径 AddRank');
  const db = readFileSync(p('../../TestSecController/DBSQL/DbService/TaskList.go'), 'utf8');
  assert.ok(db.includes('stat.AddRankTimes(r.CurrentRank, r.Cnt)'), '任务列表聚合未走统一口径 AddRankTimes');

  // 「漏洞总数含已修复」必须与控制器总览的 TotalVulns 同式，否则两个界面又对不上。
  // 注意：这里刻意不用正则（反斜杠转义容易被工具链吃掉）——先把空白全部去掉再做子串比对。
  const strip = (v: string) => [32, 9, 13, 10].reduce((acc, c) => acc.split(String.fromCharCode(c)).join(''), v);
  const overview = strip(readFileSync(p('../../TestSecController/DBSQL/DbService/OverviewStat.go'), 'utf8'));
  assert.ok(overview.includes('TotalVulns=result.Stats.Critical+result.Stats.High+result.Stats.Medium+result.Stats.Low+result.Stats.Fixed'),
    '控制器总览 TotalVulns 的构成变了（不再是 危+高+中+低+已修复）—— GUI 的 totalVulnCount 需同步');
});

// ───────────────────────── 列渲染接线（源码级护栏） ─────────────────────────
// 纯函数对了但没接上界面，用户照样看不到数字（"功能实现了但用不上"是本仓库踩过的坑），
// 故对 TaskList.vue / CSS 的接线形态做断言。

const readSrc = (rel: string): string =>
  readFileSync(new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'), 'utf8');
const taskListVue = readSrc('../src/components/TaskList.vue');
const taskListCss = readSrc('../src/components/css/TaskList.css');

test('漏洞统计列走 utils/taskVulnStats 的口径函数（不再自己内联判断）', () => {
  assert.ok(taskListVue.includes("from '@/utils/taskVulnStats'"), 'TaskList.vue 未导入口径模块');
  for (const fn of ['activeRankBadges(task)', 'excludedStateBadges(task)', 'hasNoVulnAtAll(task)', 'vulnStateTip(task)']) {
    assert.ok(taskListVue.includes(fn), `模板未使用 ${fn}（口径会与控制器分叉）`);
  }
});

test('空态判定不再只看四个等级（否则"全被标误报"的任务会显示暂无漏洞）', () => {
  // 防回归：曾经的写法是 `task.Critical === 0 && task.High === 0 && ...`
  assert.ok(!/task\.Critical === 0 && task\.High === 0/.test(taskListVue),
    '空态回到了"只看四个等级"的旧写法 —— 全误报的任务会错误显示「暂无漏洞」');
  assert.ok(taskListVue.includes('hasNoVulnAtAll(task)'), '空态未走 hasNoVulnAtAll');
});

test('误报/忽略/已修复有独立徽章与样式（"扫到但被排除"必须可见）', () => {
  assert.ok(taskListVue.includes(':class="`state-${b.cls}`"'), '排除项徽章未绑定样式类');
  for (const cls of ['.vuln-state-badge.state-false', '.vuln-state-badge.state-ignore', '.vuln-state-badge.state-fixed']) {
    assert.ok(taskListCss.includes(cls), `CSS 缺少 ${cls}`);
  }
  // 四级徽章样式名必须与 utils 里的 cls 后缀一致（vuln-critical / vuln-count-high ...）
  for (const cls of ['.vuln-level-badge', '.vuln-count-badge']) {
    assert.ok(taskListCss.includes(cls), `CSS 缺少 ${cls}`);
  }
  assert.ok(taskListVue.includes(':class="`vuln-${b.cls}`"') && taskListVue.includes(':class="`vuln-count-${b.cls}`"'),
    '四级徽章未按 cls 渲染');
});

test('漏洞统计/漏洞总数可复制，且复制文本与展示同口径', () => {
  assert.ok(/'VulnLevel'/.test(taskListVue), 'VulnLevel 不在可复制列里');
  assert.ok(/case 'VulnTotal': return String\(totalVulnCount\(task\)\)/.test(taskListVue),
    'VulnTotal 复制文本未走 totalVulnCount（粘贴出来的数字会与展示不一致）');
  assert.ok(taskListVue.includes('{{ totalVulnCount(task) }}'),
    '漏洞总数列未渲染 totalVulnCount（用户要求含已修复）');
  assert.ok(/case 'VulnLevel': return vulnStateTip\(task\)/.test(taskListVue),
    'VulnLevel 复制文本未带排除项说明');
});

// ───────────────── 英文语言下的展示（2026-09-19 用户实测回归） ─────────────────

test('英文语言下徽章与悬浮说明必须是英文（用户实测：英文模式仍显示「高 1 中 1」）', () => {
  // 根因回顾：本模块原先**硬编码中文**标签（危/高/中/低、误报/忽略/已修复）与悬浮说明，
  // 于是切到英文后任务列表仍显示中文。现全部走 tt()，本用例钉住"英文模式不得出现 CJK"。
  useEnTranslator()
  try {
    // 四级徽章：英文取单字母（`.vuln-level-badge` 宽度按单字设计）
    assert.deepEqual(activeRankBadges({ High: 1, Medium: 1 }).map((b) => b.label), ['H', 'M']);
    assert.deepEqual(
      activeRankBadges({ Critical: 1, High: 2, Medium: 3, Low: 4 }).map((b) => b.label),
      ['C', 'H', 'M', 'L']);
    // 排除项徽章
    assert.deepEqual(excludedStateBadges({ False: 2, Ignore: 1, Fixed: 3 }).map((b) => b.label),
      ['FP', 'Ignored', 'Fixed']);

    // 悬浮说明：不得含中文
    const totalTip = vulnTotalTip({ Critical: 2, High: 1, Medium: 3, Low: 4, Fixed: 5, False: 6, Ignore: 7 });
    assert.ok(!hasCJK(totalTip), `英文模式「漏洞总数」说明含中文: ${totalTip}`);
    assert.ok(totalTip.includes('Total 15'), totalTip);
    const stateTip = vulnStateTip({ Critical: 1, High: 2, Medium: 3, Low: 4, False: 5, Ignore: 6, Fixed: 7 });
    assert.ok(!hasCJK(stateTip), `英文模式「漏洞统计」说明含中文: ${stateTip}`);
    // 所有徽章标签也不得含中文
    for (const b of [...activeRankBadges({ Critical: 1, High: 1, Medium: 1, Low: 1 }),
      ...excludedStateBadges({ False: 1, Ignore: 1, Fixed: 1 })]) {
      assert.ok(!hasCJK(b.label), `英文模式徽章标签含中文: ${b.label}`);
    }
  } finally {
    useCnTranslator() // 还原：同文件其它用例按中文断言
  }
});

test('中文语言下徽章仍是单字（保证 min-width 徽章不被撑变形）', () => {
  useCnTranslator()
  for (const b of activeRankBadges({ Critical: 1, High: 1, Medium: 1, Low: 1 })) {
    assert.equal([...b.label].length, 1, `中文徽章必须是单字，实际 ${b.label}`);
  }
});

// ============================================================================
// 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目（控制器 Rank=5）
// 口径：单独「信息」徽章展示，**不计入**活跃数/漏洞总数；但有条目时不算「暂无漏洞」。
// ============================================================================
test('信息级徽章：Info>0 时单独展示，且不计入活跃数与漏洞总数', async () => {
  const { infoStateBadges } = await import('../src/utils/taskVulnStats.ts');
  useCnTranslator();
  const t = { Info: 7, Critical: 2, Fixed: 1 };
  assert.equal(activeVulnTotal(t), 2, '信息不得进活跃数');
  assert.equal(totalVulnCount(t), 3, '信息不得进漏洞总数（= 活跃 2 + 已修复 1）');
  assert.equal(excludedVulnTotal(t), 0, '信息不属于排除项');
  const badges = infoStateBadges(t);
  assert.equal(badges.length, 1);
  assert.equal(badges[0].key, 'Info');
  assert.equal(badges[0].count, 7);
  assert.equal(badges[0].cls, 'info');
  assert.equal([...badges[0].label].length, 1, '中文信息徽章必须是单字（宽度约束）');
  // 信息为 0 时不渲染
  assert.equal(infoStateBadges({ Critical: 1 }).length, 0);
});

test('信息级参与空态判定：只有信息的任务不能显示「暂无漏洞」', () => {
  assert.equal(hasNoVulnAtAll({ Info: 12 }), false, '主机扫描端口/指纹条目必须可见');
  assert.equal(hasNoVulnAtAll({ Info: 0 }), true);
  // 悬浮说明里给出信息条数（便于与结果面板核对）
  useCnTranslator();
  const tip = vulnStateTip({ Info: 3, Critical: 1 });
  assert.ok(tip.includes('3'), tip);
  assert.ok(tip.includes('信息'), tip);
});
