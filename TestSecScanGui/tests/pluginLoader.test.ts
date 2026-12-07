/**
 * 插件目录扫描逻辑的单元测试
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { scanPluginDir } from '../electron/eleMain/plugin/pluginLoader.ts';

function makeTempPluginRoot(): string {
  return mkdtempSync(path.join(tmpdir(), 'tss-plugin-test-'));
}

test('returns valid plugins and ignores directories without plugin.json', () => {
  const root = makeTempPluginRoot();
  try {
    mkdirSync(path.join(root, 'demo'));
    writeFileSync(
      path.join(root, 'demo', 'plugin.json'),
      JSON.stringify({ id: 'demo', name: '示例插件', version: '1.0.0' })
    );
    mkdirSync(path.join(root, 'not-a-plugin'));
    writeFileSync(path.join(root, 'not-a-plugin', 'index.html'), '<html></html>');

    const result = scanPluginDir(root);
    assert.equal(result.length, 1);
    assert.equal(result[0].pluginId, 'demo');
    assert.equal(result[0].valid, true);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('marks directories with invalid manifests as invalid with error', () => {
  const root = makeTempPluginRoot();
  try {
    mkdirSync(path.join(root, 'bad'));
    writeFileSync(
      path.join(root, 'bad', 'plugin.json'),
      JSON.stringify({ name: '没有 id 的插件', version: '1.0.0' })
    );

    const result = scanPluginDir(root);
    assert.equal(result.length, 1);
    assert.equal(result[0].pluginId, 'bad');
    assert.equal(result[0].valid, false);
    assert.ok(result[0].error && result[0].error.length > 0);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('returns empty list when the plugin directory does not exist', () => {
  const result = scanPluginDir(path.join(makeTempPluginRoot(), 'no-such-dir'));
  assert.deepEqual(result, []);
});
