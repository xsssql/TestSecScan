/**
 * 插件文件路径安全解析的单元测试
 * 防止插件通过相对路径越权读取插件目录之外的文件
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { resolvePluginFilePath } from '../electron/eleMain/plugin/pluginPaths.ts';

const ROOT = 'P:/fake/plugins';

test('joins a safe relative path under the plugin directory', () => {
  assert.equal(
    resolvePluginFilePath(ROOT, 'demo', 'index.html'),
    path.join(ROOT, 'demo', 'index.html')
  );
});

test('rejects parent directory traversal with forward slash', () => {
  assert.throws(() => resolvePluginFilePath(ROOT, 'demo', '../secret.txt'));
});

test('rejects parent directory traversal with backslash', () => {
  assert.throws(() => resolvePluginFilePath(ROOT, 'demo', '..\\secret.txt'));
});

test('rejects nested traversal like a/../../secret', () => {
  assert.throws(() => resolvePluginFilePath(ROOT, 'demo', 'a/../../secret.txt'));
});

test('rejects absolute paths', () => {
  assert.throws(() => resolvePluginFilePath(ROOT, 'demo', 'P:/etc/passwd'));
  assert.throws(() => resolvePluginFilePath(ROOT, 'demo', 'C:\\Windows\\system32\\x'));
});

test('rejects empty relative path', () => {
  assert.throws(() => resolvePluginFilePath(ROOT, 'demo', ''));
});

test('allows subdirectories inside the plugin directory', () => {
  assert.equal(
    resolvePluginFilePath(ROOT, 'demo', 'assets/app.js'),
    path.join(ROOT, 'demo', 'assets', 'app.js')
  );
});
