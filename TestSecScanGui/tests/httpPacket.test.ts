/**
 * 原始 HTTP 报文解析单元测试（2026-09-13）——代码审计面板「重放」依赖
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parseRawHttpRequest,
  hostOfUrl,
  isHttpsUrl,
} from '../src/components/js/utils/httpPacket.ts';

test('parseRawHttpRequest: 标准 GET 报文（\r\n）', () => {
  const raw = 'GET /a.php?a=1 HTTP/1.1\r\nHost: 10.10.10.192:811\r\nUser-Agent: curl/8\r\n\r\n';
  const p = parseRawHttpRequest(raw);
  assert.equal(p.method, 'GET');
  assert.equal(p.path, '/a.php?a=1');
  assert.equal(p.proto, 'HTTP/1.1');
  assert.equal(p.host, '10.10.10.192:811');
  assert.ok(p.headersRaw.includes('Host: 10.10.10.192:811'));
  assert.ok(p.headersRaw.endsWith('\r\n'), '头应以 CRLF 结尾（重放模块要求）');
  assert.equal(p.body, '');
  assert.equal(p.bodyB64, '');
});

test('parseRawHttpRequest: POST 带体（LF 换行也兼容）', () => {
  const raw = 'POST /login.php HTTP/1.1\nHost: example.com\nContent-Type: application/x-www-form-urlencoded\n\nuser=admin&pass=1';
  const p = parseRawHttpRequest(raw);
  assert.equal(p.method, 'POST');
  assert.equal(p.path, '/login.php');
  assert.equal(p.host, 'example.com');
  assert.equal(p.body, 'user=admin&pass=1');
  // base64 往返
  assert.equal(Buffer.from(p.bodyB64, 'base64').toString('utf8'), 'user=admin&pass=1');
});

test('parseRawHttpRequest: 无 Host 头时主机为空（由调用方回退 URL）', () => {
  const p = parseRawHttpRequest('GET /x HTTP/1.1\r\nAccept: */*\r\n\r\n');
  assert.equal(p.host, '');
  assert.equal(p.path, '/x');
});

test('parseRawHttpRequest: 空报文/异常输入降级不抛错', () => {
  for (const bad of ['', '   ', 'garbage line without proto']) {
    const p = parseRawHttpRequest(bad);
    assert.equal(typeof p.method, 'string');
    assert.equal(typeof p.path, 'string');
  }
  assert.equal(parseRawHttpRequest('').method, 'GET');
});

test('parseRawHttpRequest: 中文请求体 base64 UTF-8 安全', () => {
  const raw = 'POST /c HTTP/1.1\r\nHost: h\r\n\r\nname=测试';
  const p = parseRawHttpRequest(raw);
  assert.equal(Buffer.from(p.bodyB64, 'base64').toString('utf8'), 'name=测试');
});

test('hostOfUrl / isHttpsUrl', () => {
  assert.equal(hostOfUrl('http://10.10.10.192:811/a.php'), '10.10.10.192:811');
  assert.equal(hostOfUrl('10.10.10.192:811/a.php'), '10.10.10.192:811', '无协议时补 http:// 解析');
  assert.equal(hostOfUrl(''), '');
  assert.equal(isHttpsUrl('https://a/b'), true);
  assert.equal(isHttpsUrl('http://a/b'), false);
  assert.equal(isHttpsUrl(''), false);
});
