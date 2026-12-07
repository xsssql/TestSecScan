/**
 * 污点路径分析页签布局单元测试（2026-09-16）
 *
 * 用户要求："代码块和下方的污点路径展示图中间还是没有分隔条，这个需要可以调整代码块和
 * 多路径思维图 car-tp-graph 之间的高度，并且多路径思维图 car-tp-graph 要支持折叠/展开"。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  clampTpCodeRatio,
  ratioFromDrag,
  getTpGraphCollapsed,
  setTpGraphCollapsed,
  resetTpGraphCollapsed,
  TP_CODE_MIN_RATIO,
  TP_CODE_MAX_RATIO,
  TP_CODE_DEFAULT_RATIO,
} from '../src/components/js/utils/caTaintLayout.ts';

// ── 高度比例钳制 ─────────────────────────────────────────────────────────────

test('合法值原样保留（不取整，避免拖拽抖动）', () => {
  assert.equal(clampTpCodeRatio(0.5), 0.5);
  assert.equal(clampTpCodeRatio(0.3851), 0.3851, '保留精度');
});

test('低于下限 → 下限；高于上限 → 上限', () => {
  assert.equal(clampTpCodeRatio(0.01), TP_CODE_MIN_RATIO);
  assert.equal(clampTpCodeRatio(-3), TP_CODE_MIN_RATIO, '负数也归下限');
  assert.equal(clampTpCodeRatio(0.99), TP_CODE_MAX_RATIO);
  assert.equal(clampTpCodeRatio(7), TP_CODE_MAX_RATIO);
});

test('非有限数回落默认值（**不能落 0**，否则代码块瞬间塌成一条）', () => {
  for (const bad of [NaN, Infinity, -Infinity, undefined, null, 'abc', {}]) {
    const r = clampTpCodeRatio(bad as any);
    assert.equal(r, TP_CODE_DEFAULT_RATIO, `${String(bad)} 应回落默认`);
    assert.ok(r > 0, '默认值必须 > 0');
  }
});

test('默认占比与改造前 CSS 的 38% 一致（升级后布局不跳变）', () => {
  assert.equal(TP_CODE_DEFAULT_RATIO, 0.38);
  assert.ok(TP_CODE_MIN_RATIO < TP_CODE_DEFAULT_RATIO);
  assert.ok(TP_CODE_MAX_RATIO > TP_CODE_DEFAULT_RATIO);
});

// ── 拖拽换算 ────────────────────────────────────────────────────────────────

test('ratioFromDrag：位移按容器高度折算，向下拖增大代码块', () => {
  // 容器 1000px，向下拖 100px → 占比 +0.1
  const r = ratioFromDrag(0.4, 100, 1000);
  assert.ok(Math.abs(r - 0.5) < 1e-9, `期望 0.5，实际 ${r}`);
  // 向上拖减少
  assert.ok(Math.abs(ratioFromDrag(0.4, -100, 1000) - 0.3) < 1e-9);
});

test('ratioFromDrag：拖到超界被钳制（上不封顶会让思维图消失）', () => {
  assert.equal(ratioFromDrag(0.5, 5000, 1000), TP_CODE_MAX_RATIO, '向下拖到底 → 上限');
  assert.equal(ratioFromDrag(0.5, -5000, 1000), TP_CODE_MIN_RATIO, '向上拖到顶 → 下限');
});

test('ratioFromDrag：容器高度为 0/非法时保持原比例（避免除以 0 跳到上限）', () => {
  // 若不做这个保护：deltaY/0 = Infinity → 被钳到上限 → 表现为"刚点一下就弹到底"
  for (const h of [0, -100, NaN, undefined]) {
    const r = ratioFromDrag(0.4, 100, h as any);
    assert.equal(r, 0.4, `容器高 ${String(h)} 时应保持 0.4，实际 ${r}`);
  }
});

test('ratioFromDrag：起点非法时也回落默认（不产生 NaN 样式）', () => {
  const r = ratioFromDrag(NaN, 0, 1000);
  assert.ok(Number.isFinite(r), '结果必须是有限数（否则内联样式变成 NaN%）');
  assert.equal(r, TP_CODE_DEFAULT_RATIO);
});

// ── 折叠记忆 ────────────────────────────────────────────────────────────────

test('折叠态默认展开', () => {
  resetTpGraphCollapsed();
  assert.equal(getTpGraphCollapsed(), false);
});

test('折叠态可设置并读回（切漏洞/切面板保留该偏好）', () => {
  setTpGraphCollapsed(true);
  assert.equal(getTpGraphCollapsed(), true);
  setTpGraphCollapsed(false);
  assert.equal(getTpGraphCollapsed(), false);
});

test('折叠态入参被规范成布尔（脏值不写入模块级变量）', () => {
  setTpGraphCollapsed('yes');
  assert.equal(getTpGraphCollapsed(), true, '真值 → true');
  setTpGraphCollapsed(0);
  assert.equal(getTpGraphCollapsed(), false, '假值 → false');
  setTpGraphCollapsed(undefined);
  assert.equal(getTpGraphCollapsed(), false);
});

test('resetTpGraphCollapsed 恢复初始（供用例隔离）', () => {
  setTpGraphCollapsed(true);
  resetTpGraphCollapsed();
  assert.equal(getTpGraphCollapsed(), false);
});
