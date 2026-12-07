/**
 * 任务「导出端口扫描结果」渲染层单测（2026-10-28）
 *
 * 覆盖点：
 *   ① 回包解析按 TaskIde 过滤（多结果页/多任务并发时不串包）；
 *   ② 错误码 → 当前语言文案（empty 要提示"没有端口结果"而不是笼统失败）；
 *   ③ 落盘内容就是控制器给的纯文本（host:port 每行一条），不能被二次编码；
 *   ④ 用户取消保存时返回 canceled（调用方不弹错误）。
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
// 被测模块内的 tt() 需要中文翻译器（必须排在被测模块 import 之前）
useCnTranslator();

import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parseHostPortsResponse,
  hostPortsExportErrorMessage,
  saveHostPorts,
} from '../src/components/js/utils/hostPortsExport.ts';

const b64 = (s: string): string => Buffer.from(s, 'utf8').toString('base64');

const resultPayload = (taskIde: string, extra: Record<string, unknown> = {}): any => ({
  CommandA: 'ExportHostScanPorts',
  Data: {
    TaskIde: taskIde,
    FileName: '内网巡检_端口扫描结果.txt',
    Hosts: 1,
    Ports: 2,
    Data: b64('127.0.0.1:80\n127.0.0.1:443\n'),
    ...extra,
  },
});

test('parseHostPortsResponse: 兼容 Uint8Array / 字符串 / 对象三种形态', () => {
  const payload = resultPayload('t-1');
  assert.equal(parseHostPortsResponse(JSON.stringify(payload), 't-1')?.Ports, 2);
  assert.equal(parseHostPortsResponse(new TextEncoder().encode(JSON.stringify(payload)), 't-1')?.Hosts, 1);
  assert.equal(parseHostPortsResponse(payload, 't-1')?.FileName, '内网巡检_端口扫描结果.txt');
});

test('parseHostPortsResponse: 只接受同任务回包（防串包）', () => {
  const payload = resultPayload('t-other');
  assert.equal(parseHostPortsResponse(payload, 't-1'), null);
});

test('hostPortsExportErrorMessage: empty 与 query-failed 给出可操作的文案', () => {
  const empty = hostPortsExportErrorMessage('empty');
  const query = hostPortsExportErrorMessage('query-failed');
  assert.ok(empty.includes('没有端口扫描结果'), `实际: ${empty}`);
  assert.ok(query.includes('查询'), `实际: ${query}`);
  // 未识别错误码回落到控制器原始错误详情
  assert.equal(hostPortsExportErrorMessage('weird', 'boom'), 'boom');
});

test('saveHostPorts: 落盘字节与控制器文本完全一致', async () => {
  let writtenPath = '';
  let written: Uint8Array | null = null;
  (globalThis as any).window = {
    api: {
      selectSaveFile: async () => ({ filePath: 'C:/tmp/ports.txt' }),
      electronAPI: {
        fs: {
          writeFile: async (p: string, bytes: Uint8Array) => {
            writtenPath = p;
            written = bytes;
            return { success: true };
          },
        },
      },
    },
  };
  try {
    const outcome = await saveHostPorts(resultPayload('t-1').Data as any);
    assert.equal(outcome.ok, true);
    assert.equal(outcome.ports, 2);
    assert.equal(writtenPath, 'C:/tmp/ports.txt');
    assert.equal(new TextDecoder('utf-8').decode(written as any), '127.0.0.1:80\n127.0.0.1:443\n');
  } finally {
    delete (globalThis as any).window;
  }
});

test('saveHostPorts: 用户取消保存 → canceled，不产生错误提示', async () => {
  (globalThis as any).window = {
    api: {
      selectSaveFile: async () => ({ canceled: true }),
      electronAPI: { fs: { writeFile: async () => ({ success: true }) } },
    },
  };
  try {
    const outcome = await saveHostPorts(resultPayload('t-1').Data as any);
    assert.equal(outcome.ok, false);
    assert.equal(outcome.canceled, true);
    assert.equal(outcome.error, undefined);
  } finally {
    delete (globalThis as any).window;
  }
});
