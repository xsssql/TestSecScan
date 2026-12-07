/**
 * 「一键构建 POC」二次确认与上限预告单元测试（2026-09-16）
 *
 * 用户要求："「未验证一键」提交的是当前筛选下的全部未验证发现，需要二次确认。
 * 大任务下如果筛选为空，等于全量、可能一次提交上万条（每条 2 次 LLM 调用），
 * 如果条目超过 300 条需要判断否加确认框/条数上限（默认 300 条，0=无限制）"。
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
// 被测 .ts 模块的文案由 i18nText 的 tt() 取：单测里注入 cn 版翻译器，
// 让「断言中文值」的用例与中文环境下的实际渲染口径一致（必须排在被测模块之前）。
useCnTranslator();
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  planPocBuild,
  POC_BUILD_MAX_DEFAULT,
  POC_BUILD_CONFIRM_THRESHOLD,
  POC_BUILD_CALLS_PER_FINDING,
  resolvePocBuildCount,
} from '../src/components/js/utils/caFindingDedup.ts';

const NL = String.fromCharCode(10);

// ── 二次确认阈值 ─────────────────────────────────────────────────────────────

test('未超阈值时不弹确认（阈值语义是"超过"）', () => {
  assert.equal(POC_BUILD_CONFIRM_THRESHOLD, 300, '阈值应为用户指定的 300');
  assert.equal(planPocBuild(299).needConfirm, false);
  assert.equal(planPocBuild(300).needConfirm, false, '恰好 300 条不需要确认');
  assert.equal(planPocBuild(1).needConfirm, false);
});

test('超过阈值需要二次确认', () => {
  assert.equal(planPocBuild(301).needConfirm, true, '301 条应需确认');
  assert.equal(planPocBuild(10000).needConfirm, true, '上万条必须确认');
});

test('0 条不需要确认（由调用方给"没有可构建发现"提示）', () => {
  const p = planPocBuild(0);
  assert.equal(p.needConfirm, false);
  assert.equal(p.estimated, 0);
  assert.equal(p.estCalls, 0);
});

// ── 上限截断 ────────────────────────────────────────────────────────────────

test('超过上限时算出截断条数并写进文案', () => {
  const p = planPocBuild(1000, 300);
  assert.equal(p.overLimit, 700, '1000 - 300 = 700 条会被截断');
  assert.equal(p.limit, 300);
  assert.ok(p.confirmMessage.includes('700'), '文案要说明被截断的条数');
  assert.ok(p.confirmMessage.includes('不会提交'), '文案要明确说不会提交');
});

test('恰好等于上限不截断', () => {
  const p = planPocBuild(300, 300);
  assert.equal(p.overLimit, 0);
  assert.ok(!p.confirmMessage.includes('不会提交'), '未截断时不应出现截断措辞');
});

test('上限为 0 表示不限制，但确认阈值仍然生效', () => {
  const p = planPocBuild(5000, 0);
  assert.equal(p.limit, 0, '0 = 不限制');
  assert.equal(p.overLimit, 0, '不限制时不截断');
  assert.equal(p.needConfirm, true, '无限制 + 上万条仍必须先确认（否则会毫无提示地一键发出）');
  assert.ok(p.confirmMessage.includes('不限制'), '文案应告知当前不限制');
});

test('默认上限为 300（与控制器 auditPocBuildMax 缺省一致）', () => {
  assert.equal(POC_BUILD_MAX_DEFAULT, 300);
  assert.equal(planPocBuild(400).limit, 300, '不传 limit 时用默认 300');
});

// ── 成本提示与文案形态 ───────────────────────────────────────────────────────

test('成本估算 = 条数 × 每条调用次数', () => {
  assert.equal(POC_BUILD_CALLS_PER_FINDING, 2, '每条 = 构造 POC + 判定');
  assert.equal(planPocBuild(500).estCalls, 1000);
  assert.ok(planPocBuild(500).confirmMessage.includes('1000'), '应把调用次数告诉用户');
});

test('确认文案为多行纯文本（不含 markdown 标记）', () => {
  const msg = planPocBuild(1000, 300).confirmMessage;
  assert.ok(msg.includes(NL), '应为多行（确认框 white-space: pre-line 渲染）');
  assert.ok(!msg.includes('**'), '不能含 markdown 粗体标记（按纯文本插值渲染会原样显示）');
  assert.ok(msg.includes('确定继续吗'), '应有确认问句');
});

test('脏输入按 0 处理（不抛错、不产生 NaN 文案）', () => {
  for (const bad of [NaN, -5, null, undefined, 'abc']) {
    const p = planPocBuild(bad as any);
    assert.equal(p.estimated, 0, `${String(bad)} 应归零`);
    assert.equal(p.needConfirm, false);
    assert.ok(!p.confirmMessage.includes('NaN'), `${String(bad)} 不应产生 NaN 文案`);
  }
});

// ── 精确计数取值与措辞（2026-09-16） ─────────────────────────────────────────
// 背景：GUI 的发现列表分页加载，只能数出"至少 N"；新增 CountCaPocBuild 指令后可拿整轮次精确值。

test('resolvePocBuildCount：服务端值优先，并标记为精确', () => {
  const r = resolvePocBuildCount(500, 120);
  assert.equal(r.count, 500, '应用服务端的 500 而非已加载的 120');
  assert.equal(r.exact, true);
  assert.equal(r.hasAny, true);
  assert.ok(!r.label.includes('至少'), '精确值不应带"至少"');
  assert.equal(r.label, '500');
});

test('resolvePocBuildCount：服务端值不可用时回落已加载下界并标注"至少"', () => {
  for (const bad of [null, undefined, NaN, -1, Infinity, -Infinity]) {
    const r = resolvePocBuildCount(bad as any, 120);
    assert.equal(r.count, 120, `${String(bad)} 应回落到已加载 120`);
    assert.equal(r.exact, false, `${String(bad)} 不是精确值`);
    assert.ok(r.label.includes('至少'), '下界必须标注"至少"，不能伪装成精确值');
  }
});

test('resolvePocBuildCount：服务端 0 是**有效精确值**（不是"不可用"）', () => {
  // 0 与 null 语义不同：0 = 服务端确认"一条都没有"；null = 还不知道
  const r = resolvePocBuildCount(0, 120);
  assert.equal(r.count, 0, '服务端说 0 就该显示 0');
  assert.equal(r.exact, true, '0 是精确值');
  assert.equal(r.hasAny, false, '0 条 → 菜单置灰');
});

test('resolvePocBuildCount：两者都 0 → 无可构建项', () => {
  const r = resolvePocBuildCount(null, 0);
  assert.equal(r.hasAny, false);
  assert.equal(r.count, 0);
});

test('resolvePocBuildCount：脏入参不产生 NaN 文案', () => {
  const r = resolvePocBuildCount('abc' as any, 'xyz' as any);
  assert.ok(Number.isFinite(r.count), 'count 必须是有限数');
  assert.ok(!r.label.includes('NaN'));
});

// ── 精确/近似措辞 ───────────────────────────────────────────────────────────

test('planPocBuild(exact)：精确值文案不带"约"，近似值带', () => {
  const exactMsg = planPocBuild(500, 300, { exact: true }).confirmMessage;
  assert.ok(exactMsg.includes('将提交 500 条'), `精确文案应含"将提交 500 条"，实际: ${exactMsg.split(NL)[0]}`);
  assert.ok(!exactMsg.includes('约 500'), '精确值不应说"约"');

  const approxMsg = planPocBuild(500, 300).confirmMessage;
  assert.ok(approxMsg.includes('将提交约 500 条'), '默认（无 exact）保持模糊措辞');
});

test('planPocBuild(exact)：截断条数同样按精确/近似措辞', () => {
  const exactMsg = planPocBuild(1000, 300, { exact: true }).confirmMessage;
  assert.ok(exactMsg.includes('（700 条）'), `精确截断应写"700 条"，实际: ${exactMsg.split(NL)[1]}`);
  const approxMsg = planPocBuild(1000, 300).confirmMessage;
  assert.ok(approxMsg.includes('（约 700 条）'), '近似截断保留"约"');
});

test('planPocBuild(exact)：不影响阈值与上限逻辑', () => {
  assert.equal(planPocBuild(301, 300, { exact: true }).needConfirm, true);
  assert.equal(planPocBuild(300, 300, { exact: true }).needConfirm, false);
  assert.equal(planPocBuild(1000, 300, { exact: true }).overLimit, 700);
});
