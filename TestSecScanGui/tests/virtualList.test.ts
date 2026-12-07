/**
 * 审计结果树虚拟滚动纯逻辑单元测试（2026-09-14）
 * 覆盖：树扁平化（展开状态/空树/根收起）、窗口计算边界（空列表、视口未测量、滚动越界、
 * 超采样夹取、末行可见性）。这些边界在组件里最容易出错，故用纯函数直测。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  TREE_ROW_H,
  TREE_OVERSCAN,
  flattenAuditTree,
  computeVirtualWindow,
} from '../src/components/js/utils/virtualList.ts';

const vuln = (key: string, open: boolean, files: string[]) => ({
  key, open, name: 'R-' + key, worst: 3, count: files.length,
  files: files.map(p => ({ path: p, name: p.split('/').pop(), count: 1 })),
});

test('flattenAuditTree: 按展开状态扁平化（收起时只有漏洞行）', () => {
  const tree = [vuln('a', true, ['x.php', 'y.php']), vuln('b', false, ['z.php'])];
  const rows = flattenAuditTree(tree, true);
  // a 展开 → 漏洞行 + 2 文件行；b 收起 → 仅漏洞行（其文件行不出现）
  assert.equal(rows.length, 4);
  assert.deepEqual(rows.map(r => r.kind), ['vuln', 'file', 'file', 'vuln']);
  assert.equal(rows[1].file.path, 'x.php');
  assert.equal(rows[1].vuln.key, 'a'); // 文件行带回所属漏洞，便于取规则名/等级
  assert.deepEqual(rows.map(r => r.key), ['a', 'a:x.php', 'a:y.php', 'b']);
});

test('flattenAuditTree: 根节点收起 / 空树 / 非数组 → 空结果', () => {
  const tree = [vuln('a', true, ['x.php'])];
  assert.equal(flattenAuditTree(tree, false).length, 0);
  assert.equal(flattenAuditTree([], true).length, 0);
  assert.equal(flattenAuditTree(null as any, true).length, 0);
  // 展开但无文件的漏洞：只有漏洞行
  assert.equal(flattenAuditTree([vuln('c', true, [])], true).length, 1);
});

test('computeVirtualWindow: 空列表 → 空窗口且总高度为 0', () => {
  const w = computeVirtualWindow(0, 0, 400);
  assert.deepEqual(w, { start: 0, end: 0, offsetTop: 0, totalHeight: 0 });
});

test('computeVirtualWindow: 视口未测量（<=0）→ 全量渲染，不出现空树', () => {
  const total = 50;
  const w = computeVirtualWindow(total, 0, 0);
  assert.equal(w.start, 0);
  assert.equal(w.end, total);
  assert.equal(w.totalHeight, total * TREE_ROW_H);
});

test('computeVirtualWindow: 中间位置按行高与超采样取窗口', () => {
  const total = 1000;
  const viewportH = 10 * TREE_ROW_H;        // 可见 10 行
  const w = computeVirtualWindow(total, 50 * TREE_ROW_H, viewportH); // 滚到第 50 行
  assert.equal(w.start, 50 - TREE_OVERSCAN);
  assert.equal(w.end, 50 + 10 + TREE_OVERSCAN);
  assert.equal(w.offsetTop, w.start * TREE_ROW_H);
  assert.equal(w.totalHeight, total * TREE_ROW_H);
});

test('computeVirtualWindow: 首屏不出现负下标', () => {
  const w = computeVirtualWindow(100, 0, 280);
  assert.equal(w.start, 0);
  assert.equal(w.offsetTop, 0);
});

test('computeVirtualWindow: 滚到底部时末行必须在窗口内', () => {
  const total = 37;
  const viewportH = 280;
  const w = computeVirtualWindow(total, 999999, viewportH); // 越界 scrollTop
  assert.equal(w.end, total);
  assert.ok(w.start < total, '底部窗口不应为空');
  // 末行下标 = total-1 必须落在 [start, end)
  assert.ok(w.start <= total - 1 && total - 1 < w.end);
});

test('computeVirtualWindow: scrollTop 越界夹取（列表变短后不出现空白）', () => {
  const totalHeight = 10 * TREE_ROW_H;
  const w = computeVirtualWindow(10, 99999, 280); // 视口比内容还高
  assert.equal(w.start, 0);
  assert.equal(w.end, 10);
  assert.ok(w.offsetTop >= 0 && w.offsetTop <= totalHeight);
});

test('computeVirtualWindow: 非法入参（NaN/负 rowH）回退到安全值', () => {
  const w = computeVirtualWindow(10, NaN, 280, 0);
  assert.equal(w.start, 0);                       // NaN scrollTop 视为 0
  assert.equal(w.totalHeight, 10 * TREE_ROW_H);   // rowH<=0 回退默认行高
  const w2 = computeVirtualWindow(NaN, 0, 280);
  assert.equal(w2.end, 0);                        // total 非法 → 空窗口
});

test('computeVirtualWindow: 窗口宽度随滚动单调平移（相邻滚动步只挪一行）', () => {
  const a = computeVirtualWindow(500, 280 * 10, 280);
  const b = computeVirtualWindow(500, 280 * 10 + TREE_ROW_H, 280);
  assert.equal(b.start - a.start, 1);
  assert.equal(b.end - a.end, 1);
});
