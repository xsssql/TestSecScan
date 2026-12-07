/**
 * 目录扫描「表格空白处右键」接线护栏（2026-09-17）
 *
 * 用户报障："目录扫描的空白地方点不了鼠标右键，我记得之前做了导入功能"。
 * 根因：右键处理器挂在 `<tbody>` 上，而 `tbody` 的盒高只等于行高之和——容器被内联样式
 * 钉死 400px、`.data-table` 又没有 height，最后一行下方的空白属于 `.table-container`，
 * 右键根本冒泡不到 tbody，于是「导入本地字典」等菜单项在空白处永远出不来。
 * 这类回归**不报错、只是点不出来**，所以用源码级断言把两个表格的绑定位置固化
 * （手法同 sfcIntegrity.test.ts / aiReasoningModeWiring.test.ts）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const src = readFileSync(p('../src/components/PathScan.vue'), 'utf8');

// 属性跨行书写，[^>]* 允许换行，故一次能吃到整个开标签
const containers = [...src.matchAll(/<div class="table-container"[^>]*>/g)].map((m) => m[0]);
const tableBodies = [...src.matchAll(/<tbody class="table-body"[^>]*>/g)].map((m) => m[0]);

test('两张表（目录字典 / 模板配置）的右键都挂在容器上，空白区域可触发', () => {
  assert.equal(containers.length, 2, '预期目录字典与模板配置两个 table-container');

  const [dictBox, tplBox] = containers;
  assert.ok(/showContextMenu\(\$event, 'dictionary'\)/.test(dictBox),
    '目录字典的右键菜单必须挂在 .table-container 上——挂 tbody 时最后一行下方空白右键点不出「导入本地字典」');
  assert.ok(/@contextmenu\.prevent/.test(dictBox), '容器上必须 .prevent，否则会弹出浏览器/系统默认菜单');
  assert.ok(/showContextMenu\(\$event, 'template'\)/.test(tplBox),
    '模板配置的右键菜单同样要挂容器，否则空白处点不出「编辑/删除模板」');
});

test('tbody 上不再残留右键绑定（避免只覆盖行、漏掉空白）', () => {
  assert.equal(tableBodies.length, 2, '预期两个 tbody.table-body');
  for (const tbody of tableBodies) {
    assert.ok(!tbody.includes('@contextmenu'),
      `tbody 上不应再挂 @contextmenu（空白区域覆盖不到）：${tbody}`);
  }
});

test('模板行仍把行对象传给菜单，并用 .stop 避免容器重复触发', () => {
  assert.ok(src.includes(`@contextmenu.prevent.stop="showContextMenu($event, 'template', template)"`),
    '行级右键必须保留 .stop 且传入 template，否则「编辑选中的模板」拿不到当前行');
});

test('空白处右键：无行对象时回退到唯一勾选的模板', () => {
  assert.ok(/const targetTpl = currentTarget \|\| resolveSoleSelectedTemplate\(\)/.test(src),
    'editTemplate 需要回退逻辑，否则空白处弹出的菜单里该点不动（提示未捕获模板对象）');
  assert.ok(/const resolveSoleSelectedTemplate = \(\) => \{[\s\S]*?selectedTemplates\.value\.size !== 1[\s\S]*?return null/.test(src),
    '只有恰好勾选 1 个模板才认为意图明确，多个/零个必须返回 null 走提示分支');
});
