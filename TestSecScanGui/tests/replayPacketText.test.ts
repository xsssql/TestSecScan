/**
 * replayPacketText.test.ts —— 重放字段口径归一化护栏（2026-09-22 新增）
 *
 * ============================================================================
 * 背景（用户 2026-09-22 反馈）
 * ============================================================================
 * 「新建Web任务 > 扫描URL」右键「发送到重放模块」后，重放编辑器里的报文变成：
 *
 *     GET /ping.php?host=127.0.0.1 HTTP/1.1
 *     Host: 10.10.10.192:811
 *     VXNlci1BZ2VudDogTW96aWxsYS81LjAg...（一整行 base64）
 *
 * 根因：`RequestHeadersRaw` / `RawRequestOriginal` 等字段有**两类生产者、两套约定** ——
 *   · 控制器下发的流量行（Go 侧是 `[]byte`）→ JSON 里是 **base64**；
 *   · 代码审计/AI 面板手工构造的载荷 → **纯文本**。
 * 消费端此前一律按纯文本处理，于是把 base64 原样拼进了报文。
 *
 * 本用例同时锁两端：
 *   ① 控制器口径（base64）必须被还原成真正的头部行；
 *   ② 面板口径（纯文本）必须**原样通过**（不能反过来把纯文本当 base64 解坏）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'

// GUI 源码用 `@/` 别名与无扩展名相对导入，Node 原生解析不了 —— 装测试专用解析钩子。
// 必须**先注册、再动态导入**：静态 import 会在模块体之前求值，那时钩子还没装上。
register('./esmTsResolveHook.mjs', import.meta.url)

const { decodeMaybeBase64Text, normalizeReplayPacket } =
  await import('../src/components/js/utils/replayPacketText.ts')
const { buildRawHttpRequest } = await import('../src/components/js/tools.ts')

/** 用户实际贴出的那一串（RequestHeadersRaw 的 base64，**不含 Host**，以 CRLF 结尾） */
const USER_B64_HEADERS =
  'VXNlci1BZ2VudDogTW96aWxsYS81LjAgKFdpbmRvd3MgTlQgMTAuMDsgV2luNjQ7IHg2NCkgQXBwbGVXZWJLaXQvNTM3LjM2IChLSFRNTCwgbGlrZSBHZWNrbykgQ2hyb21lLzE1Mi4wLjAuMCBTYWZhcmkvNTM3LjM2DQpBY2NlcHQ6IHRleHQvaHRtbCxhcHBsaWNhdGlvbi94aHRtbCt4bWwsYXBwbGljYXRpb24veG1sO3E9MC45LGltYWdlL2F2aWYsaW1hZ2Uvd2VicCxpbWFnZS9hcG5nLCovKjtxPTAuOCxhcHBsaWNhdGlvbi9zaWduZWQtZXhjaGFuZ2U7dj1iMztxPTAuNw0KQWNjZXB0LUVuY29kaW5nOiBnemlwLCBkZWZsYXRlDQpBY2NlcHQtTGFuZ3VhZ2U6IHpoLUNOLHpoO3E9MC45DQpQcm94eS1Db25uZWN0aW9uOiBrZWVwLWFsaXZlDQpVcGdyYWRlLUluc2VjdXJlLVJlcXVlc3RzOiAxDQo='

/** 控制器下发的流量行（照抄 HttpCapturedFlow 的 JSON 形态：这些字段是 base64） */
function controllerRow(): any {
  return {
    Method: 'GET',
    URL: '/ping.php?host=127.0.0.1',
    Proto: 'HTTP/1.1',
    Domain: '10.10.10.192:811',
    TLS: 'HTTP',
    RequestHeadersRaw: USER_B64_HEADERS,
    RequestBody: '',
  }
}

test('控制器口径：base64 的 RequestHeadersRaw 必须还原成真正的头部行', () => {
  const raw: Uint8Array = buildRawHttpRequest(controllerRow())
  const text: string = new TextDecoder('latin1').decode(raw)

  // ① 报文第一行是请求行，第二行是补回来的 Host（该字段本身不含 Host，Go 侧 Host 在 Header 之外）
  const lines: string[] = text.split('\r\n')
  assert.equal(lines[0], 'GET /ping.php?host=127.0.0.1 HTTP/1.1')
  assert.equal(lines[1], 'Host: 10.10.10.192:811')

  // ② 关键：真正的头部行必须在（这正是被 base64 顶掉的内容）
  assert.ok(text.includes('User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64)'),
    'User-Agent 必须还原为明文头部行，实际报文:\n' + text)
  assert.ok(text.includes('Accept-Encoding: gzip, deflate'), 'Accept-Encoding 必须还原')
  assert.ok(text.includes('Upgrade-Insecure-Requests: 1'), 'Upgrade-Insecure-Requests 必须还原')

  // ③ 不能残留 base64 那一大行
  assert.ok(!text.includes(USER_B64_HEADERS.slice(0, 40)),
    '报文里不得残留 base64 块（用户报的症状）')
  // ④ Host 只能有一行（base64 还原后仍不该重复补 Host）
  assert.equal((text.match(/^Host:/gim) || []).length, 1, 'Host 头必须恰好一行')
})

test('面板口径：纯文本 RequestHeadersRaw 必须原样通过（不能反过来解坏）', () => {
  const plainHeaders: string =
    'Host: example.com\r\n' +
    'User-Agent: audit/1.0\r\n' +
    'Accept: */*\r\n'
  const raw: Uint8Array = buildRawHttpRequest({
    Method: 'POST', URL: '/login.php', Proto: 'HTTP/1.1', Domain: 'example.com',
    RequestHeadersRaw: plainHeaders, RequestBody: '',
  })
  const text: string = new TextDecoder('latin1').decode(raw)

  assert.ok(text.includes('User-Agent: audit/1.0'), '纯文本头部必须原样保留')
  assert.ok(text.includes('Accept: */*'), '纯文本头部必须原样保留')
  assert.equal((text.match(/^Host:/gim) || []).length, 1, '已带 Host 时不得重复添加')
  assert.ok(text.startsWith('POST /login.php HTTP/1.1\r\nHost: example.com\r\n'),
    '请求行与 Host 顺序不变，实际:\n' + text)
})

test('decodeMaybeBase64Text：不该误判的都必须原样返回', () => {
  // 多行纯文本（真实报文头部）—— 即使每行都像 base64 也不动
  assert.equal(decodeMaybeBase64Text('Host: a.com\r\nX: 1\r\n'), 'Host: a.com\r\nX: 1\r\n')
  // 单行纯文本含冒号/空格 ⇒ 不在 base64 字符集内
  assert.equal(decodeMaybeBase64Text('Host: example.com'), 'Host: example.com')
  assert.equal(decodeMaybeBase64Text('Authorization: Basic dXNlcjpwYXNz'), 'Authorization: Basic dXNlcjpwYXNz')
  // 单行、合法 base64 字符集，但解出来没有冒号（不像头部文本）⇒ 不动
  assert.equal(decodeMaybeBase64Text('YWJjZGVmZ2g='), 'YWJjZGVmZ2g=')   // "abcdefgh"
  // 长度不是 4 的倍数 / 太短 ⇒ 不动
  assert.equal(decodeMaybeBase64Text('abcde'), 'abcde')
  assert.equal(decodeMaybeBase64Text('abcd'), 'abcd')
  // 空值
  assert.equal(decodeMaybeBase64Text(''), '')
  // 含 NUL 的二进制（如图片响应）⇒ 不动
  assert.equal(decodeMaybeBase64Text('AAECAwQFBgc='), 'AAECAwQFBgc=')
  // 该解的真 base64：含冒号的头部文本
  assert.equal(decodeMaybeBase64Text(btoa('X-Test: 1\r\n')), 'X-Test: 1\r\n')
})

test('normalizeReplayPacket：只归一化文本字段，绝不碰 RequestBody', () => {
  const row: any = normalizeReplayPacket({
    requestText: btoa('GET /a HTTP/1.1\r\nHost: a.com\r\n\r\n'),
    RawResponseOriginal: btoa('HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\nok'),
    // RequestBody 本来就是 base64（拼包时要 atob），必须原样保留
    RequestBody: 'dXNlcj1hZG1pbg==',
    Method: 'POST',
  })

  assert.ok(row.requestText.includes('Host: a.com'), 'requestText 应被还原')
  assert.ok(row.RawResponseOriginal.includes('Content-Type: text/html'), '响应原文应被还原')
  assert.equal(row.RequestBody, 'dXNlcj1hZG1pbg==', 'RequestBody 必须原样保留（它本就是 base64）')
  assert.equal(row.Method, 'POST', '非文本字段不受影响')
})

test('normalizeReplayPacket：纯文本载荷走一遍不发生变化', () => {
  const plain: any = {
    requestText: 'GET /a HTTP/1.1\r\nHost: a.com\r\n\r\n',
    RawResponseOriginal: 'HTTP/1.1 200 OK\r\n\r\nok',
    Method: 'GET',
  }
  const out: any = normalizeReplayPacket(plain)
  assert.equal(out.requestText, plain.requestText)
  assert.equal(out.RawResponseOriginal, plain.RawResponseOriginal)
})
