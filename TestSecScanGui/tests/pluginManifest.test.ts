/**
 * pluginManifest 校验器的单元测试
 * 运行方式：node --experimental-strip-types --test tests/pluginManifest.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { validatePluginManifest } from '../electron/eleMain/plugin/pluginManifest.ts';

test('accepts a valid minimal plugin manifest', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    description: '示例',
    author: 'tss',
    entry: 'index.html',
    apiVersion: 1,
    permissions: ['tcp.*', 'task.list'],
  });
  assert.equal(result.valid, true);
  assert.equal(result.manifest?.id, 'demo');
});

test('normalizes missing entry to index.html', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
  });
  assert.equal(result.valid, true);
  assert.equal(result.manifest?.entry, 'index.html');
});

test('rejects manifest without id', () => {
  const result = validatePluginManifest({
    name: '示例插件',
    version: '1.0.0',
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /id/);
});

test('rejects manifest with invalid menu target', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    contributes: {
      menus: [{ target: 'notExistedTarget', items: [{ id: 'a', label: 'A' }] }],
    },
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /target/);
});

test('rejects manifest with menu item missing label', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    contributes: {
      menus: [{ target: 'taskList', items: [{ id: 'a' }] }],
    },
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /label/);
});

test('rejects manifest with invalid config field type', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    contributes: {
      config: {
        fields: [{ key: 'level', label: '级别', type: 'unknownType' }],
      },
    },
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /type/);
});

test('rejects manifest with invalid permission string', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    permissions: ['bad permission with space'],
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /permission/);
});

test('accepts wildcard permissions', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    permissions: ['task.*', 'tcp.*', 'config.get'],
  });
  assert.equal(result.valid, true);
});

test('rejects manifest with apiVersion less than 1', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '示例插件',
    version: '1.0.0',
    apiVersion: 0,
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /apiVersion/);
});

test('rejects manifest with empty name', () => {
  const result = validatePluginManifest({
    id: 'demo',
    name: '',
    version: '1.0.0',
  });
  assert.equal(result.valid, false);
  assert.match(result.error ?? '', /name/);
});
