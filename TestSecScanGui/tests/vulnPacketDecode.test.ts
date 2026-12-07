/**
 * 漏洞详情「请求/响应」高亮数据包解码护栏（2026-10-15）
 *
 * 用户报障：「扫描结果 > 漏洞详情 > 请求/响应 两个高亮数据包显示框一直是空白的，
 * 即使扫描结束也没有任何内容」。
 *
 * 根因不在取数、也不在渲染，而在解码函数**返回类型**：
 *   `decodePacketB64Meta()` 声明返回 `PacketDecodeResult`，`decodePacketB64()` 取 `.text`；
 *   但 2026-09-11 引入「原文自适应」（漏洞数据包的 RequestData/ResponseData 是**原文文本**，
 *   不是 base64）时，那三条原文分支直接 `return r`（`AutoToDecode` 返回的是 **string**），
 *   于是 `decodePacketB64()` 拿到 `"…".text === undefined`，组件执行
 *   `editor.setValue(undefined)` ⇒ CodeMirror 当空文档处理 ⇒ **整框空白**。
 *
 * 为什么长期无人发现：base64 路径（拦截/重放的数据包是真 base64）返回的是对象，完全正常；
 * 只有**原文文本**路径（恰好是扫描结果漏洞数据包的唯一形态）会静默变空，
 * 而 TypeScript 不在 vite build 里做类型检查 ⇒ 编译全绿、控制台无报错。
 *
 * 本护栏用最小 window.api 替身跑通真实解码链，把「必须返回非空文本」钉死；
 * 同时覆盖 base64 路径不回归。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types \
 *        --experimental-loader ./tests/esmTsResolveHook.mjs tests/vulnPacketDecode.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';

// pageEncoding.ts 在**模块求值期**就读 localStorage（页面编码默认值），
// 且解码要走 window.api（主进程 iconv 链）。测试进程里补最小替身——
// 静态 import 会被提升到这些赋值之前，因此这里必须用动态 import。
(globalThis as any).localStorage = { getItem: () => null, setItem: () => {} };
(globalThis as any).window = {
  api: {
    // 主进程解码链的最小替身：文本按 UTF-8 原样返回（等价 Auto 探测到 UTF-8）
    decode: async (bytes: Uint8Array) => ({ type: 'text', data: new TextDecoder().decode(bytes) }),
  },
};

const pe = await import('../src/components/js/utils/pageEncoding.ts');
const packetCharset = await import('../src/components/js/utils/packetCharset.ts');

/** 一份真实形态的漏洞数据包原文（节点 buildRawRequestText 直接拼报文，非 base64） */
const PLAIN_REQ =
  'GET /search.php?q=1%27+UNION+SELECT+%271%27--+- HTTP/1.1\r\n' +
  'Host: 10.10.10.192:811\r\n' +
  'User-Agent: TestSecScan\r\n\r\n';

test('原文数据包：decodePacketB64Meta 必须返回 PacketDecodeResult 对象（不得是裸字符串）', async () => {
  const meta = await pe.decodePacketB64Meta(PLAIN_REQ);
  assert.equal(typeof meta, 'object', '原文分支必须返回 PacketDecodeResult 对象，返回裸 string 会让 .text 取不到');
  assert.equal(typeof (meta as any).text, 'string', 'meta.text 必须是字符串');
  assert.equal((meta as any).text, PLAIN_REQ, '原文必须被完整解出（不丢字节、不被当 base64 解码）');
  assert.equal(typeof (meta as any).charset, 'string', 'meta.charset 必须是字符串（徽章显示用）');
  assert.equal((meta as any).binary, false, '原文文本包不是二进制包');
});

test('原文数据包：decodePacketB64 必须返回非空文本（回归：曾经返回 undefined ⇒ 编辑器空白）', async () => {
  const text = await pe.decodePacketB64(PLAIN_REQ);
  assert.equal(typeof text, 'string', 'decodePacketB64 的契约是 Promise<string>，返回 undefined 会让 setValue 清空编辑器');
  assert.notEqual(text, undefined, '★ 这就是「高亮数据包显示框空白」的直接原因');
  assert.equal(text, PLAIN_REQ, '原文必须原样呈现');
});

test('原文数据包：用户显式选定页面编码（非 Auto）时同样返回非空文本', async () => {
  // 显式编码分支走 splitHttpBytes 拆分头/体，是最长的一条原文返回路径
  pe.setPageEncoding('GBK');
  try {
    const text = await pe.decodePacketB64(PLAIN_REQ);
    assert.equal(typeof text, 'string', '显式编码分支也必须返回字符串');
    assert.ok(text.length > 0, '显式编码分支不得返回空文本');
    assert.ok(text.includes('GET /search.php'), '头部应原样保留');
  } finally {
    pe.setPageEncoding('Auto');
  }
});

test('base64 数据包（拦截/重放形态）不回归', async () => {
  const b64 = packetCharset.bytesToB64(new TextEncoder().encode(PLAIN_REQ));
  const text = await pe.decodePacketB64(b64);
  assert.equal(typeof text, 'string');
  assert.equal(text, PLAIN_REQ, 'base64 报文必须解出原始报文');
});

test('空输入仍是空文本（不得因为加固而抛出）', async () => {
  assert.equal(await pe.decodePacketB64(''), '');
  assert.deepEqual(await pe.decodePacketB64Meta(''), { text: '', charset: '', binary: false });
});

test('大报文前缀解码：maxDisplayChars 只解前缀，totalBytes 仍准确', async () => {
  const body = 'A'.repeat(300000)
  const raw = 'HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\n\r\n' + body
  const b64 = packetCharset.bytesToB64(new TextEncoder().encode(raw))
  const r = await packetCharset.decodePacketToText(b64, { host: '', maxDisplayChars: 1000 })
  assert.equal(r.totalBytes, raw.length, 'totalBytes 必须按 base64 长度算出，而不是只算前缀')
  assert.equal(r.truncated, true, '超出展示上限必须标记 truncated')
  assert.ok(r.text.length <= 1000, '展示文本不得超过 maxDisplayChars')
  assert.ok(r.text.startsWith('HTTP/1.1 200 OK'), '前缀里必须保留状态行/头部')
})

test('二进制预览：maxBinaryDisplayBytes 只转前缀，不逐字节转 20MB', async () => {
  const body = new Uint8Array(200000)
  body.fill(0x41); body[0] = 0
  const head = new TextEncoder().encode('HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\n\r\n')
  const raw = new Uint8Array(head.length + body.length)
  raw.set(head, 0); raw.set(body, head.length)
  const b64 = packetCharset.bytesToB64(raw)
  const r = await packetCharset.decodePacketToText(b64, { host: '', maxBinaryDisplayBytes: 1024 })
  assert.equal(r.binary, true)
  assert.equal(r.totalBytes, raw.length)
  assert.equal(r.truncated, true)
  assert.ok(r.text.length <= 1024, '二进制只允许转展示上限内的前缀')
})

test('头部分隔/长度工具：CRLF、LF 与 base64 字节数', async () => {
  const crlf = new TextEncoder().encode('GET / HTTP/1.1\r\nHost: x\r\n\r\nBODY')
  const crlfEnd = packetCharset.findHeaderEndBytes(crlf)
  assert.equal(new TextDecoder().decode(crlf.subarray(crlfEnd)), 'BODY', 'CRLFCRLF 后必须正好是正文')
  const lf = new TextEncoder().encode('GET / HTTP/1.1\nHost: x\n\nBODY')
  const lfEnd = packetCharset.findHeaderEndBytes(lf)
  assert.equal(new TextDecoder().decode(lf.subarray(lfEnd)), 'BODY', 'LFLF 后必须正好是正文')
  assert.equal(packetCharset.b64ByteLength('AAAA'), 3)
  assert.equal(packetCharset.b64ByteLength('AA=='), 1)
  assert.equal(packetCharset.b64ByteLength('AAA='), 2)
})

/**
 * 组件侧接线护栏：漏洞详情两个高亮框的装载必须走 decodePacketB64，
 * 且 TCP/UDP（hex）协议下**必须原样展示**（hex 文本再被 base64 解一次是乱码）。
 * 这条是静态断言 —— 上面几条只保证函数本身对，接线换了函数照样能绿灯。
 */
test('接线：VulnDetailPanel 的请求/响应装载走 decodePacketB64，hex 协议旁路', async () => {
  const { readFileSync } = await import('node:fs');
  const src = readFileSync(new URL('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue', import.meta.url), 'utf8');
  // 响应侧允许在 decodeDisplayText 外层再套 normalizeHttpResponseText（2026-10-20，修状态行后的多余空行）
  // decodeDisplayText：base64 走 Worker，原文文本仍走 decodePacketB64（hex 协议旁路原样展示）
  // 2026-11-11：新增 side 入参（request/response），用于域名级编码优先级（响应头 > 请求头）。
  const hits = src.match(/const decoded = isRawProtocol\.value \? raw : (?:normalizeHttpResponseText\()?await decodeDisplayText\(raw,\s*'(?:request|response)'\)/g) || [];
  assert.equal(hits.length, 2, '请求/响应两处装载都必须走 decodeDisplayText(raw, side)（内部 Worker/共享编码链）');
  assert.ok(/decodeDisplayText\(raw, 'request'\)/.test(src), '请求侧必须传 side=request');
  assert.ok(/decodeDisplayText\(raw, 'response'\)/.test(src), '响应侧必须传 side=response');
  assert.ok(src.includes("import { pageEncoding, decodePacketB64 } from '@/components/js/utils/pageEncoding'"),
    '必须从 pageEncoding 引入 decodePacketB64');
  assert.ok(src.includes('decodePacketInWorker'), 'base64 报文必须走后台 Worker 解码');
});
