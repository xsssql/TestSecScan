/**
 * sendEncodingWiring.test.ts —— 「扫描URL → 重放/爆破」编码链接线护栏（2026-11-11）
 *
 * 用户报障：扫描URL 里中文正常，右键「发送到重放模块 / 发送到爆破列表」后乱码；
 * 且页面编码显式选 UTF-8 也无效。
 *
 * 根因（本护栏逐条锁死）：
 *   ① ReplayModule.HttpReceivePacket 曾用 `bytesToLatin1(rawBytes)` 当 requestText ——
 *      既不是 base64 也不是解码后文本，ReplayHTTP 明文分支原样显示 ⇒ 必乱码，
 *      页面编码设置对它完全无效。必须传 base64（字节口径），显示链路按页面编码解码。
 *   ② 响应字段必须用**归一化前**的原始值：控制器来的 base64 交给显示链路解码，
 *      面板来的纯文本直接显示（归一化会把它强转 UTF-8 文本，GBK 站点会坏）。
 *   ③ BruteForceModule.brutePacketInfo 的文本包必须**同步**按页面编码解码
 *      （旧实现先给 latin1 原始文本，靠异步 upgrade 换，失败时永久乱码）。
 *   ④ WS_ScanUrl / ReplayHTTP 的编码必须实时取全局 pageEncoding store
 *      （props.GConfig.PageEncoding 是启动快照，切换设置后不更新）。
 *   ⑤ ReplayHTTP 本地发送路径的 DetectEncoding 是 async，必须 await
 *      （漏 await 时 encoding 是 Promise，AutoToDecode 拿不到编码 → 响应乱码）。
 *   ⑥ 拦截/WS/爆破 页面编码变更时必须重解未编辑的报文。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/sendEncodingWiring.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

const SRC = (rel: string) =>
  readFileSync(fileURLToPath(new URL('../src/' + rel, import.meta.url)), 'utf8')

test('① ReplayModule：HttpReceivePacket 的 requestText 必须是 base64 字节口径', () => {
  const src = SRC('components/ReplayModule.vue')
  // HttpReceivePacket 函数体内不得再把原始字节摊成 latin1 明文
  const fn = src.slice(src.indexOf('function HttpReceivePacket'), src.indexOf('function WebsocketReceivePacket'))
  assert.ok(fn.length > 0, '找不到 HttpReceivePacket（改名时请同步本护栏）')
  assert.ok(!/bytesToLatin1\(rawBytes\)/.test(fn),
      'HttpReceivePacket 不得再用 bytesToLatin1(rawBytes) 当 requestText（latin1 明文必乱码且不受页面编码控制）')
  assert.ok(/uint8ArrayToBase64\(rawBytes\)/.test(fn),
      'requestText 必须传 base64 字节口径（显示链路按页面编码解码）')
  // receivePacket（raw 路径）本就是 base64 口径，一并钉住
  const raw = src.slice(src.indexOf('function receivePacket'), src.indexOf('function HttpReceivePacket'))
  assert.ok(/requestText:\s*uint8ArrayToBase64\(rawBytes\)/.test(raw), 'receivePacket 必须保持 base64 口径')
})

test('② ReplayModule：响应字段必须用归一化前的原始值（base64 交给显示链路）', () => {
  const src = SRC('components/ReplayModule.vue')
  assert.ok(/const rawIncoming: any = incoming/.test(src), '必须先留归一化前的原始对象')
  const hits = src.match(/responseText:\s*rawIncoming\.RawResponseOriginal\s*\|\|\s*rawIncoming\.responseText/g) || []
  assert.equal(hits.length, 2, 'receivePacket / HttpReceivePacket 的 responseText 都必须用原始值')
})

test('③ BruteForceModule：文本包必须同步按页面编码解码', () => {
  const src = SRC('components/BruteForceModule.vue')
  assert.ok(/decodePacketTextSync\(b64,\s*\{\s*host,\s*side:\s*'request'\s*\}\)/.test(src),
      'brutePacketInfo 文本包必须走 decodePacketTextSync（页面编码/域名表/本包声明）')
  const fn = src.slice(src.indexOf('function brutePacketInfo'), src.indexOf('async function upgradePacketText'))
  assert.ok(/text:\s*toLf\(decoded \|\| raw\)/.test(fn), '同步兜底文本必须用解码结果，不得再给 latin1 原始文本')
  // 页面编码变更 → 未编辑步骤重解
  assert.ok(/watch\(pageEncoding,\s*\(\)\s*=>\s*\{[\s\S]{0,200}stepPacketB64/.test(src),
      '爆破必须响应页面编码变更（未编辑步骤重解）')
})

test('④ WS_ScanUrl / ReplayHTTP：编码实时取全局 pageEncoding store', () => {
  const ws = SRC('components/subcomponent/NewWebTask/WS_ScanUrl.vue')
  assert.ok(!/const encoding = props\.GConfig\?\.PageEncoding \|\| 'UTF-8'/.test(ws),
      'WS 不得只用 GConfig 快照（切换设置后不生效）')
  assert.ok(/pageEncoding\.value \|\| props\.GConfig\?\.PageEncoding/.test(ws),
      'WS 必须优先取 pageEncoding store')
  assert.ok(/watch\(pageEncoding,/.test(ws), 'WS 必须响应页面编码变更')

  const replay = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  assert.ok(!/let encoding: any = props\.GConfig\.PageEncoding;/.test(replay),
      'ReplayHTTP 不得只用 GConfig 快照')
  assert.ok(/pageEncoding\.value \|\| props\.GConfig\.PageEncoding/.test(replay),
      'ReplayHTTP 必须优先取 pageEncoding store')
})

test('⑤ ReplayHTTP：本地发送路径的 DetectEncoding 必须 await', () => {
  const src = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  assert.ok(!/= DetectEncoding\(result\.rawHeaders, rawBytes\)/.test(src.replace(/await DetectEncoding\(result\.rawHeaders, rawBytes\)/g, '')),
      '本地发送路径 DetectEncoding 漏 await 会让 encoding 变成 Promise（响应乱码）')
  assert.ok(/await DetectEncoding\(result\.rawHeaders, rawBytes\)/.test(src), '必须 await DetectEncoding')
})

test('⑥ InterceptTab / ReplaySSE：页面编码变更必须重解未编辑报文', () => {
  const intercept = SRC('components/subcomponent/NewWebTask/InterceptTab.vue')
  assert.ok(/watch\(pageEncoding,\s*\(\)\s*=>\s*\{[\s\S]{0,300}loadSide\('request'\)/.test(intercept),
      '拦截数据包必须响应页面编码变更（未编辑队头重解）')

  const sse = SRC('components/subcomponent/Replay/ReplaySSE.vue')
  assert.ok(!/new TextDecoder\(\)\.decode\(bytes\)/.test(sse),
      'SSE 流不得每 chunk new TextDecoder()（多字节字符被 chunk 边界切开必乱码）')
  assert.ok(/decodeSseChunk\(id, bytes\)/.test(sse), 'SSE 流必须用按连接持有的流式解码器（含页面编码）')
})