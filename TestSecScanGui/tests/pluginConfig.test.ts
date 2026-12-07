/**
 * 插件配置持久化的单元测试
 * 配置按 pluginId 存到 userData/pluginConfigs/<pluginId>.json
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, readFileSync, existsSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { getPluginConfig, setPluginConfig } from '../electron/eleMain/plugin/pluginConfig.ts';

function makeTempConfigDir(): string {
  return mkdtempSync(path.join(tmpdir(), 'tss-plugin-cfg-'));
}

test('returns empty object when config file does not exist', () => {
  const dir = makeTempConfigDir();
  try {
    assert.deepEqual(getPluginConfig(dir, 'demo'), {});
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('persists config and reads it back', () => {
  const dir = makeTempConfigDir();
  try {
    setPluginConfig(dir, 'demo', { target: 'http://127.0.0.1', level: 'high' });
    assert.deepEqual(getPluginConfig(dir, 'demo'), { target: 'http://127.0.0.1', level: 'high' });
    // 校验写入的文件确实是合法 JSON
    const raw = readFileSync(path.join(dir, 'demo.json'), 'utf-8');
    assert.deepEqual(JSON.parse(raw), { target: 'http://127.0.0.1', level: 'high' });
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('overwrites existing config', () => {
  const dir = makeTempConfigDir();
  try {
    setPluginConfig(dir, 'demo', { a: 1 });
    setPluginConfig(dir, 'demo', { b: 2 });
    assert.deepEqual(getPluginConfig(dir, 'demo'), { b: 2 });
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('returns empty object when config file is corrupted', () => {
  const dir = makeTempConfigDir();
  try {
    const file = path.join(dir, 'demo.json');
    // 写入非法 JSON
    writeFileSync(file, '{broken json', 'utf-8');
    assert.deepEqual(getPluginConfig(dir, 'demo'), {});
    assert.ok(existsSync(file), '损坏的配置不应被删除，方便人工排查');
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
