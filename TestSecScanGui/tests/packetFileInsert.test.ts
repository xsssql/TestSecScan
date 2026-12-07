/**
 * 拦截数据包「在光标处插入文件」编码识别单元测试（2026-09-29）
 *
 * 契约：
 *   1. BOM 优先（UTF-8 / UTF-16LE / UTF-16BE 无歧义）；
 *   2. UTF-8 严格校验通过即定 UTF-8（GBK 文件 fatal UTF-8 解码必然失败）；
 *   3. chardet 的 latin1/ISO-8859-1/Auto 属"无信息"猜测，不采用 → UTF-8 兜底；
 *   4. 二进制文件绝不走字符集解码，按 latin1 逐字节转文本（1 字节 = 1 字符）；
 *   5. 文本包 + 二进制文件走字节级拼接：前/后缀按包编码回字节后与文件字节合并。
 * 这条链最容易在"改了编码判定顺序"时静默断裂（表现是插入后中文/二进制损坏）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  bomCharsetOf,
  isNoInfoCharset,
  decoderLabel,
  decodeFileBytes,
  joinBytes,
  FILE_INSERT_MAX_BYTES,
} from '../src/components/js/utils/packetFileInsert.ts';

// ── BOM 识别 ──
test('BOM: UTF-8 / UTF-16LE / UTF-16BE / 无 BOM', () => {
  assert.equal(bomCharsetOf(new Uint8Array([0xEF, 0xBB, 0xBF, 0x61])), 'UTF-8');
  assert.equal(bomCharsetOf(new Uint8Array([0xFF, 0xFE, 0x61, 0x00])), 'UTF-16LE');
  assert.equal(bomCharsetOf(new Uint8Array([0xFE, 0xFF, 0x00, 0x61])), 'UTF-16BE');
  assert.equal(bomCharsetOf(new Uint8Array([0x47, 0x45, 0x54])), ''); // "GET"
  assert.equal(bomCharsetOf(new Uint8Array([])), '');
});

// ── 无信息编码判定 ──
test('无信息编码: latin1 / iso-8859-1 / Auto / 空 都不采用', () => {
  assert.equal(isNoInfoCharset('Latin1'), true);
  assert.equal(isNoInfoCharset('ISO-8859-1'), true);
  assert.equal(isNoInfoCharset('Auto'), true);
  assert.equal(isNoInfoCharset(''), true);
  assert.equal(isNoInfoCharset('GBK'), false);
  assert.equal(isNoInfoCharset('UTF-8'), false);
});

// ── TextDecoder label 归一化 ──
test('decoderLabel: utf-16 补方向后缀，其余小写透传', () => {
  assert.equal(decoderLabel('UTF-16LE'), 'utf-16le');
  assert.equal(decoderLabel('UTF-16BE'), 'utf-16be');
  assert.equal(decoderLabel('UTF-16'), 'utf-16le');
  assert.equal(decoderLabel('GBK'), 'gbk');
  assert.equal(decoderLabel(''), '');
});

// ── 文本文件编码识别 ──
test('UTF-8 中文文本: 无 BOM、探测误判 GBK 也按 UTF-8 解码', () => {
  const utf8 = new TextEncoder().encode('POST 中文正文');
  // 模拟 chardet 误判 GBK：UTF-8 严格校验应当优先
  const r = decodeFileBytes(utf8, 'GB2312', false);
  assert.equal(r.charset, 'UTF-8');
  assert.equal(r.text, 'POST 中文正文');
});

test('带 BOM 的 UTF-8 文本: BOM 优先', () => {
  const bytes = new Uint8Array([0xEF, 0xBB, 0xBF, ...new TextEncoder().encode('hello')]);
  const r = decodeFileBytes(bytes, '', false);
  assert.equal(r.charset, 'UTF-8');
  assert.equal(r.text, 'hello');
});

test('GBK 文本: fatal UTF-8 校验失败 → 采用探测编码 GBK', () => {
  // "中文" 的 GBK 字节：D6 D0 CE C4（GBK 下不构成合法 UTF-8 序列）
  const gbkBytes = new Uint8Array([0xD6, 0xD0, 0xCE, 0xC4]);
  const r = decodeFileBytes(gbkBytes, 'GBK', false);
  assert.equal(r.charset, 'GBK');
  assert.equal(r.text, new TextDecoder('gbk').decode(gbkBytes));
});

test('探测为 latin1（无信息）: 兜底 UTF-8', () => {
  const utf8 = new TextEncoder().encode('plain text');
  const r = decodeFileBytes(utf8, 'ISO-8859-1', false);
  assert.equal(r.charset, 'UTF-8');
  assert.equal(r.text, 'plain text');
});

test('UTF-16LE 带 BOM 文本', () => {
  const bytes = new Uint8Array([0xFF, 0xFE, 0x41, 0x00, 0x42, 0x00]);
  const r = decodeFileBytes(bytes, '', false);
  assert.equal(r.charset, 'UTF-16LE');
  assert.equal(r.text, 'AB');
});

// ── 二进制文件 ──
test('二进制文件: 绝不解码，latin1 逐字节转文本', () => {
  const bytes = new Uint8Array([0x89, 0x50, 0x4E, 0x47, 0x00, 0xFF, 0x0D, 0x0A]);
  const r = decodeFileBytes(bytes, 'GBK', true);
  assert.equal(r.charset, '');
  assert.equal(r.text.length, bytes.length); // 1 字节 = 1 字符，无增减
  for (let i = 0; i < bytes.length; i++) {
    assert.equal(r.text.charCodeAt(i), bytes[i]);
  }
});

test('UTF-16LE 带 BOM: 即使被误判 binary 也按 BOM 编码解码（NUL 不应触发 latin1）', () => {
  const bytes = new Uint8Array([0xFF, 0xFE, 0x41, 0x00, 0x42, 0x00]);
  const r = decodeFileBytes(bytes, '', true);
  assert.equal(r.charset, 'UTF-16LE');
  assert.equal(r.text, 'AB');
});

// ── 字节拼接 ──
test('joinBytes: 多段顺序拼接（文本包+二进制文件的光标位置插入）', () => {
  const head = new TextEncoder().encode('HEAD');   // 48 45 41 44
  const file = new Uint8Array([0x00, 0x01, 0xFF]);
  const tail = new TextEncoder().encode('TAIL');
  const merged = joinBytes(head, file, tail);
  const expected = [0x48, 0x45, 0x41, 0x44, 0x00, 0x01, 0xFF, 0x54, 0x41, 0x49, 0x4C];
  assert.equal(merged.length, expected.length);
  for (let i = 0; i < expected.length; i++) {
    assert.equal(merged[i], expected[i]);
  }
});

test('joinBytes: 空段与单段（光标在开头/结尾、无文件字节）', () => {
  const head = new TextEncoder().encode('HEAD');
  assert.equal(joinBytes().length, 0);
  assert.equal(joinBytes(head, new Uint8Array(0)).length, 4);
  assert.equal(joinBytes(new Uint8Array(0), head).length, 4);
});

// ── 上限常量 ──
test('文件插入上限为 20MB', () => {
  assert.equal(FILE_INSERT_MAX_BYTES, 20 * 1024 * 1024);
});
