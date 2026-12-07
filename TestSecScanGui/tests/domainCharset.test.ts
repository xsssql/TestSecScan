/**
 * domainCharset.test.ts —— 全局域名编码表（2026-11-11）
 *
 * 用户报障：设置 > 基础设置 > 页面编码 = Auto 时，同一个网站有的页面中文正常、有的乱码。
 * 乱码页面的响应头和 HTML 都没有 charset；但同域名其它报文里有声明。
 *
 * 本护栏锁三件事：
 *   ① 任一请求/响应声明 charset（协议头 / HTML meta）→ 记进全局域名表；
 *   ② 无声明报文按域名表兜底（编辑器/渲染/Worker 三条链路共用同一张表）；
 *   ③ 优先级：用户显式设置 > 响应头 > HTML meta > 请求头 / 探测；同级保留先记录值。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/domainCharset.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

// pageEncoding 在模块求值期读 localStorage → 先补最小替身再动态 import
;(globalThis as any).localStorage = { getItem: () => null, setItem: () => {} }

const {
  normalizeHostKey,
  rememberDomainCharset,
  getDomainCharset,
  clearDomainCharsets,
  learnCharsetFromPacket,
  resolveDisplayEncoding,
  decodePacketTextSync,
  resolvePacketCharset,
} = await import('../src/components/js/utils/packetCharset.ts')
const { pageEncoding } = await import('../src/components/js/utils/pageEncoding.ts')

function b64(bytes: number[]): string {
  return Buffer.from(Uint8Array.from(bytes)).toString('base64')
}

/** GBK 响应包：头里声明 charset=gbk，正文“中文”= D6 D0 CE C4 */
const GBK_PACKET = b64([
  ...Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=gbk\r\n\r\n', 'latin1'),
  ...Buffer.from('<html><body>', 'latin1'),
  0xd6, 0xd0, 0xce, 0xc4,
  ...Buffer.from('</body></html>', 'latin1'),
])

/** 同站点“无声明”响应包：头和 HTML 都没有 charset，正文仍是 GBK 字节 */
const GBK_NO_DECL = b64([
  ...Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n', 'latin1'),
  ...Buffer.from('<html><body>', 'latin1'),
  0xd6, 0xd0, 0xce, 0xc4,
  ...Buffer.from('</body></html>', 'latin1'),
])

test('域名归一化：协议/端口/路径/大小写/IPv6 都归到纯域名', () => {
  assert.equal(normalizeHostKey('https://Example.COM:8443/a/b?q=1'), 'example.com')
  assert.equal(normalizeHostKey('http://user:pass@example.com:80/'), 'example.com')
  assert.equal(normalizeHostKey('example.com:8080'), 'example.com')
  assert.equal(normalizeHostKey('[::1]:8080'), '::1')
  assert.equal(normalizeHostKey('https://[::1]:8443/x'), '::1')
  assert.equal(normalizeHostKey(''), '')
})

test('① 响应头声明 charset → 记进域名表；无声明报文按域名表解码', async () => {
  clearDomainCharsets()
  assert.equal(
      learnCharsetFromPacket({ host: 'https://a.com:443/x', raw: GBK_PACKET, headerPriority: 3 }),
      'gbk',
  )
  assert.equal(getDomainCharset('a.com'), 'gbk')

  // 无声明包：resolvePacketCharset（编辑器链路）按域名表返回 gbk
  const enc = await resolvePacketCharset('https://a.com/y', 'HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n', GBK_NO_DECL)
  assert.equal(enc, 'gbk', '同域名无声明报文必须走域名表兜底')

  // 渲染链路（同步）同样按域名表解码
  const text = decodePacketTextSync(GBK_NO_DECL, { host: 'https://a.com/y', side: 'response' })
  assert.ok(text.includes('中文'), `无声明 GBK 页面必须解出中文，实际: ${JSON.stringify(text.slice(-40))}`)
})

test('①-2 RequestHeadersRaw（base64）同样能识别', () => {
  clearDomainCharsets()
  const headersB64 = b64([
    ...Buffer.from('POST /login HTTP/1.1\r\nHost: a.com\r\nContent-Type: application/x-www-form-urlencoded; charset=gb2312\r\n\r\n', 'latin1'),
  ])
  assert.equal(learnCharsetFromPacket({ host: 'a.com', headerText: headersB64, headerPriority: 1 }), 'gb2312')
  assert.equal(getDomainCharset('a.com'), 'gb2312')
})

test('② 优先级：响应头 > HTML meta > 请求头；同级保留先记录值', () => {
  clearDomainCharsets()
  // 请求头先到（优先级 1），响应头后到（优先级 3）→ 响应头生效
  learnCharsetFromPacket({ host: 'b.com', headerText: 'POST / HTTP/1.1\r\nContent-Type: text/html; charset=utf-8\r\n\r\n', headerPriority: 1 })
  learnCharsetFromPacket({ host: 'b.com', headerText: 'HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=gbk\r\n\r\n', headerPriority: 3 })
  assert.equal(getDomainCharset('b.com'), 'gbk', '响应头优先级高于请求头')

  // 同级不覆盖：先 GBK，再来 UTF-8 仍保持 GBK
  rememberDomainCharset('c.com', 'gbk', 3)
  rememberDomainCharset('c.com', 'UTF-8', 3)
  assert.equal(getDomainCharset('c.com'), 'gbk', '同优先级必须保留先记录值，避免同站不同接口来回覆盖')

  // 无信息猜测（latin1/auto）不登记
  rememberDomainCharset('d.com', 'auto', 3)
  rememberDomainCharset('d.com', 'ISO-8859-1', 3)
  assert.equal(getDomainCharset('d.com'), '', 'latin1/Auto 属无信息猜测，不得写进域名表')
})

test('③ HTML meta charset 也会登记（头和 meta 都没有时按 meta 解）', () => {
  clearDomainCharsets()
  const metaOnly = b64([
    ...Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n', 'latin1'),
    ...Buffer.from('<html><head><meta charset="gbk"></head><body>', 'latin1'),
    0xd6, 0xd0, 0xce, 0xc4,
    ...Buffer.from('</body></html>', 'latin1'),
  ])
  assert.equal(learnCharsetFromPacket({ host: 'meta.com', raw: metaOnly, headerPriority: 3 }), 'gbk')
  assert.equal(getDomainCharset('meta.com'), 'gbk')
})

test('④ Worker 前置编码：本包声明优先，其次域名表，最后 Auto', () => {
  clearDomainCharsets()
  rememberDomainCharset('w.com', 'gbk', 3)

  // 本包响应头声明 UTF-8 → 本包必须用声明值（域名表同优先级保留先记录的 gbk，不来回覆盖）
  const utf8Packet = b64([
    ...Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\n\r\nok', 'latin1'),
  ])
  assert.equal(resolveDisplayEncoding('w.com', utf8Packet, 'Auto', 'response'), 'UTF-8')
  assert.equal(getDomainCharset('w.com'), 'gbk', '同级保留先记录值（域名表不被单个接口来回覆盖）')

  // 本包无声明 → 域名表
  clearDomainCharsets()
  rememberDomainCharset('w2.com', 'gbk', 3)
  assert.equal(resolveDisplayEncoding('w2.com', GBK_NO_DECL, 'Auto', 'response'), 'gbk')

  // 用户显式设置优先级最高
  assert.equal(resolveDisplayEncoding('w2.com', GBK_NO_DECL, 'Big5', 'response'), 'Big5')
})

test('⑤ 全局页面编码显式设置仍高于域名表（用户可手动纠正）', async () => {
  clearDomainCharsets()
  rememberDomainCharset('e.com', 'gbk', 3)
  const old = pageEncoding.value
  try {
    pageEncoding.value = 'UTF-8'
    const enc = await resolvePacketCharset('e.com', 'HTTP/1.1 200 OK\r\n\r\n', GBK_NO_DECL, undefined, 'response')
    assert.equal(enc, 'UTF-8', '用户显式页面编码必须最高优先级')
    assert.equal(resolveDisplayEncoding('e.com', GBK_NO_DECL, undefined, 'response'), 'UTF-8')
  } finally {
    pageEncoding.value = old
  }
})

test('⑥ 扫描URL 列表更新时自动遍历（接线护栏）', async () => {
  const { readFileSync } = await import('node:fs')
  const { fileURLToPath } = await import('node:url')
  const src = readFileSync(
      fileURLToPath(new URL('../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', import.meta.url)),
      'utf8',
  )
  assert.ok(/learnCharsetFromPacket/.test(src), '扫描URL 必须从流量行学习域名编码')
  assert.ok(/watch\(\s*\(\)\s*=>\s*props\.HttpTaskListTableData\?\.length[\s\S]{0,120}learnDomainCharsetsFromRows/.test(src),
      '扫描URL 列表变化（含编辑任务重新拉取）必须触发域名编码遍历')
  assert.ok(/headerText:\s*row\.ResponseHeadersRaw[\s\S]{0,120}raw:\s*row\.RawResponseOriginal/.test(src),
      '遍历必须同时看响应头与完整响应报文（HTML meta）')
})