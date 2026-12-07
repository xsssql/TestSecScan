/**
 * 数据包协议识别与 hex 处理 单元测试（2026-09-16）
 * 覆盖：协议归一（空/未知→http）、原始协议判定、hex 解码容错（空格/换行/0x/奇数长度）、字节长度计算。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  normalizeProtocol,
  isRawProtocol,
  protocolLabel,
  hexToBytes,
  packetByteLength,
  normalizeHttpResponseText,
} from '../src/components/js/utils/packetProtocol.ts';

test('normalizeProtocol: 空/未知归一为 http，tcp/udp 保留', () => {
  assert.equal(normalizeProtocol(''), 'http');
  assert.equal(normalizeProtocol(undefined), 'http');
  assert.equal(normalizeProtocol('HTTP'), 'http');
  assert.equal(normalizeProtocol('  Tcp '), 'tcp');
  assert.equal(normalizeProtocol('UDP'), 'udp');
  assert.equal(normalizeProtocol('ftp'), 'http'); // 未知协议按 HTTP 兼容处理
});

test('isRawProtocol: 仅 tcp/udp 为原始协议', () => {
  assert.equal(isRawProtocol('tcp'), true);
  assert.equal(isRawProtocol('udp'), true);
  assert.equal(isRawProtocol('http'), false);
  assert.equal(isRawProtocol(''), false);
  assert.equal(isRawProtocol(undefined), false);
});

test('protocolLabel: 显示名', () => {
  assert.equal(protocolLabel('tcp'), 'TCP');
  assert.equal(protocolLabel('udp'), 'UDP');
  assert.equal(protocolLabel('http'), 'HTTP');
  assert.equal(protocolLabel(''), 'HTTP');
});

test('hexToBytes: 紧凑 hex / 空格 / 换行 / 0x 前缀 / 冒号分隔', () => {
  // 紧凑形态
  assert.deepEqual([...hexToBytes('48656c6c6f')], [0x48, 0x65, 0x6c, 0x6c, 0x6f]);
  // 空格 + 换行混合
  assert.deepEqual([...hexToBytes('48 65\n6c 6c 6f')], [0x48, 0x65, 0x6c, 0x6c, 0x6f]);
  // 0x 前缀
  assert.deepEqual([...hexToBytes('0x480x650x6c')], [0x48, 0x65, 0x6c]);
  // 冒号分隔（Wireshark 风格）
  assert.deepEqual([...hexToBytes('48:65:6c')], [0x48, 0x65, 0x6c]);
  // 大写
  assert.deepEqual([...hexToBytes('48AB')], [0x48, 0xab]);
});

test('hexToBytes: 空值 / 奇数长度 / 非法字符', () => {
  assert.equal(hexToBytes('').length, 0);
  assert.equal(hexToBytes(undefined).length, 0);
  // 奇数个有效字符：丢弃最后一个半字节
  assert.deepEqual([...hexToBytes('486')], [0x48]);
  // 非法字符被忽略（仅保留 hex 字符）
  assert.deepEqual([...hexToBytes('zz48 65!!')], [0x48, 0x65]);
});

test('packetByteLength: TCP/UDP 按解码字节计；HTTP 按 base64 或 UTF-8 计', () => {
  // Redis PING：*1\r\n$4\r\nPING\r\n → 14 字节
  const pingHex = '2a310d0a24340d0a50494e470d0a';
  assert.equal(packetByteLength(pingHex, 'tcp'), 14);
  assert.equal(packetByteLength(pingHex, 'udp'), 14);
  // HTTP 分支：合法 base64 → 解码长度
  assert.equal(packetByteLength('SGVsbG8=', 'http'), 5);
  // HTTP 分支：非 base64 文本 → UTF-8 字节数
  assert.equal(packetByteLength('hello', 'http'), 5);
  // 空内容
  assert.equal(packetByteLength('', 'tcp'), 0);
  assert.equal(packetByteLength('', 'http'), 0);
});

test('normalizeHttpResponseText: 去掉状态行与协议头之间的多余空行（历史节点数据）', () => {
  // 旧数据：StatusLine 自带 CRLF + 又补一次 CRLF
  assert.equal(
    normalizeHttpResponseText('HTTP/1.1 200 OK\r\n\r\nServer: nginx\r\nContent-Length: 2\r\n\r\nok'),
    'HTTP/1.1 200 OK\r\nServer: nginx\r\nContent-Length: 2\r\n\r\nok',
  );
  // 仅 LF 的同类数据
  assert.equal(
    normalizeHttpResponseText('HTTP/1.1 404 Not Found\n\nContent-Type: text/html\n\n404'),
    'HTTP/1.1 404 Not Found\nContent-Type: text/html\n\n404',
  );
  // 带状态码原因的完整状态行同样适用
  assert.equal(
    normalizeHttpResponseText('HTTP/2 302 Found\r\n\r\nLocation: /\r\n\r\n'),
    'HTTP/2 302 Found\r\nLocation: /\r\n\r\n',
  );
});

test('normalizeHttpResponseText: 正确报文 / 无协议头 / 非 HTTP 一律不动', () => {
  // 正确形态（状态行后直接协议头）保持不变
  const ok = 'HTTP/1.1 200 OK\r\nServer: nginx\r\n\r\nbody';
  assert.equal(normalizeHttpResponseText(ok), ok);
  // 无协议头的响应：空行后就是 body，不能把 body 的第一行误当协议头
  const headerless = 'HTTP/1.1 200 OK\r\n\r\nkey: value';
  assert.equal(normalizeHttpResponseText(headerless), headerless);
  // TCP/UDP hex 与纯文本
  assert.equal(normalizeHttpResponseText('2a310d0a24340d0a50494e470d0a'), '2a310d0a24340d0a50494e470d0a');
  assert.equal(normalizeHttpResponseText('plain text'), 'plain text');
  assert.equal(normalizeHttpResponseText(''), '');
  assert.equal(normalizeHttpResponseText(undefined), '');
});
