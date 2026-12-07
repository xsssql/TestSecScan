/**
 * tss-plugin:// 协议 URL 解析的单元测试
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parsePluginRequestUrl,
  type PluginRequest,
} from '../electron/eleMain/plugin/pluginUrl.ts';

test('parses a plugin page url into pluginId and relative path', () => {
  const req: PluginRequest = parsePluginRequestUrl('tss-plugin://demo/index.html');
  assert.deepEqual(req, { pluginId: 'demo', relPath: 'index.html', sdk: false });
});

test('detects the sdk file request', () => {
  const req: PluginRequest = parsePluginRequestUrl('tss-plugin://demo/tss-sdk.js');
  assert.equal(req.sdk, true);
});

test('supports nested paths', () => {
  const req: PluginRequest = parsePluginRequestUrl('tss-plugin://demo/assets/app.js');
  assert.deepEqual(req, { pluginId: 'demo', relPath: 'assets/app.js', sdk: false });
});

test('rejects url without host', () => {
  assert.throws(() => parsePluginRequestUrl('tss-plugin:///index.html'));
});

test('rejects non tss-plugin urls', () => {
  assert.throws(() => parsePluginRequestUrl('file:///C:/x/index.html'));
});

test('rejects url without path', () => {
  assert.throws(() => parsePluginRequestUrl('tss-plugin://demo'));
});

test('decodes percent encoded segments', () => {
  const req: PluginRequest = parsePluginRequestUrl('tss-plugin://demo/a%20b.js');
  assert.deepEqual(req, { pluginId: 'demo', relPath: 'a b.js', sdk: false });
});
