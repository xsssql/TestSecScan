/**
 * 插件权限白名单校验的单元测试
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { hasPermission } from '../src/plugin/permissions.ts';

test('grants exact method permission', () => {
  assert.equal(hasPermission(['task.list'], 'task.list'), true);
});

test('grants wildcard group permission', () => {
  assert.equal(hasPermission(['task.*'], 'task.detail'), true);
  assert.equal(hasPermission(['task.*'], 'task.create'), true);
});

test('denies method not declared', () => {
  assert.equal(hasPermission(['task.list'], 'vuln.list'), false);
});

test('denies when permissions list is empty', () => {
  assert.equal(hasPermission([], 'task.list'), false);
});

test('wildcard does not cross groups', () => {
  assert.equal(hasPermission(['task.*'], 'vuln.detail'), false);
});

test('exact method beats nothing else', () => {
  assert.equal(hasPermission(['tcp.send', 'config.get'], 'tcp.send'), true);
  assert.equal(hasPermission(['tcp.send'], 'tcp.subscribe'), false);
});
