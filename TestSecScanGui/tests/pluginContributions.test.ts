/**
 * 插件右键菜单贡献收集/合并逻辑的单元测试
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  collectMenuContributions,
  mergeMenuItems,
  type LoadedPluginLike,
  type MergedMenuItem,
} from '../src/plugin/contributions.ts';

function plugin(
  pluginId: string,
  menus: Array<{ target: string; items: Array<{ id: string; label: string; enabled?: boolean }> }>
): LoadedPluginLike {
  return { pluginId, manifest: { contributes: { menus } } };
}

test('collects only menu items for the requested target', () => {
  const plugins = [
    plugin('a', [{ target: 'taskList', items: [{ id: 'a1', label: 'A1' }] }]),
    plugin('b', [{ target: 'vulnList', items: [{ id: 'b1', label: 'B1' }] }]),
  ];
  const items = collectMenuContributions(plugins, 'taskList');
  assert.equal(items.length, 1);
  assert.equal(items[0].pluginId, 'a');
  assert.equal(items[0].item.label, 'A1');
});

test('skips disabled menu items', () => {
  const plugins = [
    plugin('a', [{ target: 'taskList', items: [
      { id: 'on', label: '开' },
      { id: 'off', label: '关', enabled: false },
    ] }]),
  ];
  const items = collectMenuContributions(plugins, 'taskList');
  assert.equal(items.length, 1);
  assert.equal(items[0].item.id, 'on');
});

test('returns empty when no plugin contributes to the target', () => {
  assert.deepEqual(collectMenuContributions([], 'overview'), []);
});

test('ignores plugins without contributes.menus', () => {
  const plugins: LoadedPluginLike[] = [{ pluginId: 'x', manifest: {} }];
  assert.deepEqual(collectMenuContributions(plugins, 'taskList'), []);
});

test('mergeMenuItems keeps builtin order then plugin items and dedupes keys', () => {
  const builtin: MergedMenuItem[] = [
    { key: 'refresh', label: '刷新', builtin: true },
  ];
  const pluginItems = [
    { pluginId: 'a', item: { id: 'p1', label: 'P1' } },
    { pluginId: 'a', item: { id: 'p1', label: 'P1（重复）' } },
    { pluginId: 'b', item: { id: 'p2', label: 'P2' } },
  ];
  const merged = mergeMenuItems(builtin, pluginItems);
  assert.deepEqual(merged.map((m) => m.key), ['refresh', 'a:p1', 'b:p2']);
});
