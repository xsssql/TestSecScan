/**
 * 回归：内置插件配置 > DNSLog扫描配置 点击保存报 "[保存失败] r.filter is not a function"
 * 根因：savePluginSettings 里 availableStrategies 是 computed ref，直接调用 .filter 而不是 .value.filter
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';

test('savePluginSettings 必须对 computed ref 取 .value 后再 filter', () => {
  const file = path.resolve(process.cwd(), 'src/components/PrivilegePluginConfig.vue');
  const src = fs.readFileSync(file, 'utf8');
  const idx = src.indexOf('const savePluginSettings');
  assert.ok(idx >= 0, '找不到 savePluginSettings');
  const body = src.slice(idx, idx + 1200);
  assert.ok(
    body.includes('availableStrategies.value') && body.includes('.filter('),
    'savePluginSettings 必须使用 availableStrategies.value.filter(...) —— 直接对 computed ref 调 .filter 会抛 r.filter is not a function'
  );
  assert.ok(
    !/availableStrategies\s*\n?\s*\.filter\(/.test(body),
    'savePluginSettings 里不得直接 availableStrategies.filter(...)（漏了 .value）'
  );
});
