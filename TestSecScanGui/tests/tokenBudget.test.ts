/**
 * Token 预算输入解析与紧凑展示单元测试（2026-09-16）
 *
 * 覆盖用户报的三个问题：
 *  1. 设 0 保存后变成 200000（0 应保留为"不限制"）；
 *  2. 默认值太小（应为 5000w）；
 *  3. 长数字不直观（应支持 w/万）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parseTokenBudget,
  formatTokenBudget,
  tokenBudgetInputText,
  normalizeTokenBudgetInput,
  tokenBudgetHint,
  DEFAULT_TOKEN_BUDGET,
  WAN,
} from '../src/components/subcomponent/AiAgent/tokenBudget.ts';

// ── 解析：w/万 单位 ──────────────────────────────────────────────────────────

test('parseTokenBudget：w / W / 万 后缀都按 ×10000 解析', () => {
  for (const txt of ['5000w', '5000W', '5000万', '5000 万', '5000 w']) {
    assert.deepEqual(parseTokenBudget(txt), { value: 50000000, invalid: false }, `${txt} 应解析为 50000000`);
  }
});

test('parseTokenBudget：纯数字与分隔符', () => {
  assert.deepEqual(parseTokenBudget('200000'), { value: 200000, invalid: false });
  assert.deepEqual(parseTokenBudget('200,000'), { value: 200000, invalid: false }, '千分位逗号');
  assert.deepEqual(parseTokenBudget('200_000'), { value: 200000, invalid: false }, '下划线');
  assert.deepEqual(parseTokenBudget(12345), { value: 12345, invalid: false }, '数字入参');
});

test('parseTokenBudget：小数 w 四舍五入到整数', () => {
  assert.deepEqual(parseTokenBudget('1.5w'), { value: 15000, invalid: false });
  assert.deepEqual(parseTokenBudget('0.5w'), { value: 5000, invalid: false });
});

test('parseTokenBudget：0 与负数原样保留（不是"用默认"的代名词）', () => {
  assert.deepEqual(parseTokenBudget('0'), { value: 0, invalid: false });
  assert.deepEqual(parseTokenBudget(0), { value: 0, invalid: false });
  assert.deepEqual(parseTokenBudget('-1'), { value: -1, invalid: false });
});

test('parseTokenBudget：非法输入标记 invalid，绝不静默变 0', () => {
  // 这些是最容易敲错的形态——若被当成 0，"预算"就变成一个用户没打算设置的值
  for (const bad of ['', '   ', 'w5000', '5kw', 'abc', '5w5w', '--1', '1.2.3', null, undefined, NaN]) {
    const r = parseTokenBudget(bad as any);
    assert.equal(r.invalid, true, `${JSON.stringify(bad)} 应判为非法`);
    assert.equal(r.value, null, `${JSON.stringify(bad)} 不应解析出数值`);
  }
});

// ── 展示：紧凑化 ────────────────────────────────────────────────────────────

test('formatTokenBudget：整万用 w 表示', () => {
  assert.equal(formatTokenBudget(50000000), '5000w');
  assert.equal(formatTokenBudget(50000), '5w');
  assert.equal(formatTokenBudget(8000), '8000', '小于 1 万保持原样，不写 0.8w');
});

test('formatTokenBudget：非整万原样输出，不丢精度', () => {
  // 刻意不把 12345 显示成 "1.23w"——那样回解析是 12300，用户的数被悄悄改了
  assert.equal(formatTokenBudget(12345), '12345');
  assert.equal(formatTokenBudget(12345678), '12345678');
  assert.equal(formatTokenBudget(10001), '10001');
});

test('formatTokenBudget：0 与负数给出中文语义而非数字', () => {
  assert.equal(formatTokenBudget(0), '不限制');
  assert.equal(formatTokenBudget(-1), '默认（5000w）');
});

test('tokenBudgetInputText：输入框文本保持可编辑（0/负数仍为数字）', () => {
  assert.equal(tokenBudgetInputText(50000000), '5000w', '大数值转成 w 便于编辑');
  assert.equal(tokenBudgetInputText(50000), '5w');
  assert.equal(tokenBudgetInputText(200000), '20w');
  assert.equal(tokenBudgetInputText(0), '0', '输入框里 0 必须仍是 "0"，否则无法再解析');
  assert.equal(tokenBudgetInputText(-1), '-1');
  assert.equal(tokenBudgetInputText(8000), '8000');
});

test('输入框文本可往返解析（用户改完再保存不丢语义）', () => {
  for (const n of [50000000, 50000, 200000, 0, -1, 8000, 12345]) {
    const txt = tokenBudgetInputText(n);
    const back = parseTokenBudget(txt);
    assert.equal(back.invalid, false, `${n} → "${txt}" 应可再解析`);
    assert.equal(back.value, n, `${n} → "${txt}" → ${back.value} 应往返一致`);
  }
});

// ── 保存归一化（用户报告的第 1 个问题） ──────────────────────────────────────

test('normalizeTokenBudgetInput：0 不再被改写成默认值', () => {
  // 旧行为：<=0 一律改写为 200000 → 用户"设为 0 保存后变成 200000"
  assert.equal(normalizeTokenBudgetInput('0', DEFAULT_TOKEN_BUDGET), 0, '显式 0 必须保留（=不限制）');
  assert.equal(normalizeTokenBudgetInput(0, DEFAULT_TOKEN_BUDGET), 0);
  assert.equal(normalizeTokenBudgetInput('-1', DEFAULT_TOKEN_BUDGET), -1, '负数=用默认，语义也要保留');
});

test('normalizeTokenBudgetInput：带单位输入正确落库', () => {
  assert.equal(normalizeTokenBudgetInput('5000w', DEFAULT_TOKEN_BUDGET), 50000000);
  assert.equal(normalizeTokenBudgetInput('2000万', DEFAULT_TOKEN_BUDGET), 20000000);
});

test('normalizeTokenBudgetInput：非法输入回落 fallback（不写 0）', () => {
  assert.equal(normalizeTokenBudgetInput('abc', DEFAULT_TOKEN_BUDGET), DEFAULT_TOKEN_BUDGET);
  assert.equal(normalizeTokenBudgetInput('', DEFAULT_TOKEN_BUDGET), DEFAULT_TOKEN_BUDGET);
});

// ── 默认值（用户报告的第 2 个问题） ──────────────────────────────────────────

test('默认预算为 5000w（用户要求；原 200000 太小）', () => {
  assert.equal(DEFAULT_TOKEN_BUDGET, 50000000);
  assert.equal(DEFAULT_TOKEN_BUDGET / WAN, 5000, '应正好是 5000w');
  assert.ok(DEFAULT_TOKEN_BUDGET > 200000, '必须大于旧值 200000');
});

test('提示文案写清三方语义与单位换算', () => {
  const h = tokenBudgetHint();
  for (const kw of ['不限制', 'w', '5000w', '负数', '超时']) {
    assert.ok(h.includes(kw), `提示文案应包含 ${kw}`);
  }
});
