/**
 * renderCharset.test.ts —— 「渲染」入口的字符集护栏（2026-10-16 新增）
 *
 * ============================================================================
 * 用户报障
 * ============================================================================
 * 「GUI > 新建Web任务 > 扫描URL > 高亮数据包旁边的『渲染』：UTF-8 的网站渲染出来整页乱码」，
 * 并要求同时排查全 GUI 所有「渲染」入口。
 *
 * 根因：`htmlProcessor.buildRenderHtml(b64, …)` 收的是 **base64**，内部一句 `atob` 就把字节
 * 摊成 1 字符 = 1 字节的 latin1 文本 —— 中文（UTF-8 三字节）、GBK 双字节全被拆成单字节字符，
 * 渲染进 iframe 就是乱码。**渲染链路是当时全 GUI 唯一绕过字符集链的报文显示链路**
 * （编辑器/拦截/重放/爆破都走了编码链）：
 *   · 拦截（InterceptTab）   → decodePacketToText（共享链）✅
 *   · 重放（ReplayHTTP）     → b64ToEditorText → AutoToDecode（主进程按 charset/meta 解码）✅
 *   · 爆破（BrutePacketView）→ 节点已按 BodyCharset 解码的文本 ✅
 *   · 扫描URL（HTTP_ScanUrl）→ 直传 base64 + atob ❌ ← 本次修复
 *
 * 本护栏锁两件事：
 *   ① 真实函数行为：`decodePacketTextSync`（渲染专用同步解码）与 `buildRenderHtmlFromText`
 *      对 UTF-8 / GBK / meta 声明 / 二进制包 / 显式页面编码 都必须给出正确文本；
 *   ② 接线：扫描URL 的渲染必须先解码再构建，且 htmlProcessor 里**不得再出现 atob**
 *      （别再让任何渲染入口把 base64 当文本用）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/renderCharset.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

// pageEncoding.ts 在模块求值期读 localStorage ⇒ 先补最小替身，再动态 import
// （静态 import 会被提升到赋值之前）。测试进程无 window.api ⇒ hasNativeCodec()=false，
// 正好只测**同步**解码这一层（渲染路径用的就是它）。
;(globalThis as any).localStorage = { getItem: () => null, setItem: () => {} }

const { decodePacketTextSync } = await import('../src/components/js/utils/packetCharset.ts')
const { buildRenderHtmlFromText } = await import('../src/components/js/htmlProcessor.ts')
const { pageEncoding } = await import('../src/components/js/utils/pageEncoding.ts')

const SRC = (rel: string) => readFileSync(fileURLToPath(new URL('../src/' + rel, import.meta.url)), 'utf8')

/** 字节 → base64（Node 侧，等价前端的 btoa(String.fromCharCode(...bytes))） */
function b64(bytes: number[]): string {
  return Buffer.from(Uint8Array.from(bytes)).toString('base64')
}

/** UTF-8 中文 HTML 响应包（含 meta charset，模拟真实站点；header 不含 charset 用于测 meta 分支） */
const HTML_UTF8_NO_HEADER_CHARSET = b64([
  ...Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Length: 42\r\n\r\n', 'latin1'),
  ...Buffer.from('<html><head><meta charset="utf-8"></head><body>中文标题</body></html>', 'utf8'),
])

/** GBK 中文 HTML 响应包：协议头声明 charset=gbk（'中文' 的 GBK 字节 = D6 D0 CE C4） */
const HTML_GBK = b64([
  ...Buffer.from('HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=gbk\r\n\r\n', 'latin1'),
  ...Buffer.from('<html><body>', 'latin1'),
  0xd6, 0xd0, 0xce, 0xc4,
  ...Buffer.from('</body></html>', 'latin1'),
])

// ============================================================================
// ① 同步解码：必须是"按字符集解码"，不是"逐字节摊平"
// ============================================================================
test('渲染解码①：UTF-8 中文 HTML（协议头无 charset，靠 meta）必须解出中文，不得出现替换符', () => {
  const text = decodePacketTextSync(HTML_UTF8_NO_HEADER_CHARSET)
  assert.ok(text.includes('中文标题'), `UTF-8 中文必须原样解出，实际: ${JSON.stringify(text.slice(-80))}`)
  assert.ok(!text.includes('\uFFFD'), '不得出现 U+FFFD 替换符（逐字节摊平的典型症状）')
  // 反向断言：逐字节摊平会得到 "ä¸æ–‡" 这类拉丁字母组合
  assert.ok(!/Ã|Â|ä¸|é¡/.test(text), '不得出现 latin1 摊平的乱码字符')
})

test('渲染解码②：GBK 站点（协议头 charset=gbk）必须按 GBK 解码', () => {
  const text = decodePacketTextSync(HTML_GBK)
  assert.ok(text.includes('中文'), `GBK 必须按 gbk 解码，实际: ${JSON.stringify(text.slice(-60))}`)
})

test('渲染解码③：用户显式指定页面编码时优先于本包声明（与编辑器编码链同口径）', () => {
  const old = pageEncoding.value
  try {
    pageEncoding.value = 'GBK'
    // 同一份 UTF-8 包，被强制按 GBK 解读（编辑器也是这个行为：显式设置优先级最高）
    const forced = decodePacketTextSync(HTML_UTF8_NO_HEADER_CHARSET)
    assert.ok(!forced.includes('中文标题'), '显式页面编码必须生效（否则用户就"选不动"编码）')
  } finally {
    pageEncoding.value = old
  }
})

test('渲染解码④：行上探测结果（detectedCharset）作为无声明包的兜底', () => {
  // 无协议头 charset、无 meta 的裸 GBK 片段
  const bare = b64([0xd6, 0xd0, 0xce, 0xc4])
  assert.equal(decodePacketTextSync(bare, { charsetHint: 'GBK' }), '中文', '无声明包必须用行上探测到的编码解码')
  assert.equal(pageEncoding.value, 'Auto', '本用例不应污染全局页面编码')
})

test('渲染解码⑤：二进制包 latin1 字节透明（不丢字节，与编辑器/共享链同口径）', () => {
  const png = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]
  const text = decodePacketTextSync(b64(png), { headerText: 'Content-Type: image/png' })
  assert.equal(text.length, png.length, '二进制包必须 1 字符 = 1 字节（否则图片/压缩流会丢字节）')
  assert.equal(text.charCodeAt(0), 0x89, '首字节必须无损保留')
})

test('渲染解码⑥：非 base64 入参原样返回（不得把内容清空）', () => {
  const plain = 'GET / HTTP/1.1\r\nHost: a.com\r\n\r\n'
  assert.equal(decodePacketTextSync(plain), plain)
})

// ============================================================================
// ② 渲染构建器：吃文本、不吃 base64
// ============================================================================
test('渲染构建器：中文 HTML 文本渲染后仍是中文（不乱码、不被当 base64）', () => {
  const text = decodePacketTextSync(HTML_UTF8_NO_HEADER_CHARSET)
  const html = buildRenderHtmlFromText(text, 1, { value: { URL: '/index.html', Domain: 'http://a.com' } })
  assert.ok(html.includes('中文标题'), '渲染结果必须含正确中文')
  assert.ok(!html.includes('5Lit5paH'), '渲染结果不得出现原始 base64 片段')
})

test('渲染构建器：base64 入参不会被内部解码（atob 已移除，接口口径=文本）', () => {
  const fakeRow = { value: { URL: '/x', Domain: 'http://a.com' } }
  // 传 base64 字符串：只应当作"不含空行的文本"处理，而不是被解码成 HTML
  const out = buildRenderHtmlFromText(HTML_UTF8_NO_HEADER_CHARSET, 1, fakeRow)
  assert.ok(!out.includes('中文标题'), '构建器不得再对入参做 base64 解码（渲染入口必须先解码）')
})

// ============================================================================
// ③ 接线护栏（源码级）：所有渲染入口都必须走"先解码、再构建"
// ============================================================================
test('接线①：htmlProcessor 的渲染构建器不得出现 atob（渲染链路唯一的乱码来源）', () => {
  const src = SRC('components/js/htmlProcessor.ts')
  const start = src.indexOf('export function buildRenderHtmlFromText')
  const end = src.indexOf('function removeCSP')
  assert.ok(start > 0 && end > start, '找不到 buildRenderHtmlFromText（改名/删除时请同步本护栏）')
  const body = src.slice(start, end)
  assert.ok(!/atob\s*\(/.test(body), '渲染构建器不得再 atob：入参是已解码文本，传入 base64 会整页乱码')
  assert.ok(/rawText|text/.test(body), '构建器应以文本为入参')
})

test('接线②：扫描URL 的请求/响应渲染必须先 decodePacketTextSync 再 buildRenderHtmlFromText', () => {
  const src = SRC('components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
  // 2026-11-25：渲染分支加了「Hex 模式不解码」的门控（三元），断言改为"以
  // buildRenderHtmlFromText( 开头、且第一段实参是 decodePacketTextSync("，
  // 比原来的紧邻正则更宽松，但守的是同一条纪律：传 base64 进渲染必然乱码。
  const reqBlock = src.slice(src.indexOf('const requestRenderHtml = computed('), src.indexOf('const responseRenderHtml = computed('))
  const resBlock = src.slice(src.indexOf('const responseRenderHtml = computed('), src.indexOf('// 新增：把 base64 转成 Uint8Array'))
  assert.ok(reqBlock.length > 0 && resBlock.length > 0, '找不到 requestRenderHtml / responseRenderHtml（改名时请同步本护栏）')
  assert.ok(/buildRenderHtmlFromText\([\s\S]{0,400}?decodePacketTextSync\(/.test(reqBlock),
      '请求渲染必须 decodePacketTextSync → buildRenderHtmlFromText（传 base64 会乱码）')
  assert.ok(/buildRenderHtmlFromText\([\s\S]{0,400}?decodePacketTextSync\(/.test(resBlock),
      '响应渲染必须 decodePacketTextSync → buildRenderHtmlFromText')
  assert.ok(!/buildRenderHtml\s*\(/.test(src.replace(/buildRenderHtmlFromText/g, '')),
      '扫描URL 不得再调用旧入口 buildRenderHtml（收 base64、内部 atob）')
  // 「行上的探测结果」作为无声明包的兜底编码传入（2026-11-25 起优先用本侧实际使用的编码，
  // 回落到行上的 detectedCharset —— 语义不变）
  assert.ok(/charsetHint:[\s\S]{0,80}detectedCharset/.test(reqBlock),
      '必须把行上的 detectedCharset 作为兜底编码传进去（无 charset/meta 声明的站点靠它）')
  assert.ok(/charsetHint:[\s\S]{0,80}detectedCharset/.test(resBlock),
      '响应渲染同样要带 detectedCharset 兜底')
  assert.ok(/host:\s*currentRow\.value\?\.Domain/.test(src),
      '渲染必须把域名传给 decodePacketTextSync（同域名其它报文声明过的编码兜底）')
})

test('接线②-2：漏洞详情的请求/响应渲染走同一条「先解码、再构建」链路（2026-10-21）', () => {
  const src = SRC('components/subcomponent/ScanResult/VulnDetailPanel.vue')
  assert.ok(/decodePacketTextSync\(requestText\.value(?:\s*,|\s*\))/.test(src),
      '漏洞详情请求渲染必须 decodePacketTextSync(requestText[, opts])（直接传 base64 会乱码）')
  assert.ok(/decodePacketTextSync\(responseText\.value(?:\s*,|\s*\))/.test(src),
      '漏洞详情响应渲染必须 decodePacketTextSync(responseText[, opts])')
  // 2026-11-11：渲染与编辑器共用全局域名编码表（无 charset 声明时按同域名编码兜底）
  assert.ok(/host:\s*packetHost\.value/.test(src),
      '漏洞详情渲染必须把域名传给 decodePacketTextSync（域名编码兜底）')
  assert.ok(/buildRenderHtmlFromText\(requestRenderText\.value,\s*0,\s*renderRow\)/.test(src),
      '请求渲染必须先解码为文本再交给 buildRenderHtmlFromText')
  assert.ok(/buildRenderHtmlFromText\(responseRenderText\.value,\s*1,\s*renderRow\)/.test(src),
      '响应渲染必须先解码为文本再交给 buildRenderHtmlFromText')
  assert.ok(!/buildRenderHtml\s*\(/.test(src.replace(/buildRenderHtmlFromText/g, '')),
      '漏洞详情不得调用旧入口 buildRenderHtml（收 base64、内部 atob）')
  // 渲染按钮文案走语言包，不得硬编码中文（英文模式会残留中文）
  const btn = src.match(/<button[^>]*@click="toggleRender"[\s\S]{0,400}?<\/button>/)
  assert.ok(btn, '找不到渲染按钮（改结构时请同步本护栏）')
  assert.ok(/\$t\('common\.render'\)/.test(btn![0]), '渲染按钮文案必须走 $t(\'common.render\')')
  assert.ok(!/>\s*渲\s*</.test(btn![0]), '不得硬编码中文「渲染」')
})

test('接线③：其余渲染入口保持"已解码文本"（本次排查结论的固化）', () => {
  // 拦截数据包：走共享编码链 decodePacketToText
  const intercept = SRC('components/subcomponent/NewWebTask/InterceptTab.vue')
  assert.ok(/decodePacketToText\(|decodePacketInWorker\(/.test(intercept), '拦截渲染必须用共享编码链（主线程或后台 Worker）解码')
  assert.ok(/buildRenderFromText\(\s*row\.editedResponse/.test(intercept), '拦截渲染必须基于解码后的文本构建')

  // 重放：渲染解码 + HTML 构建都在 Worker；响应侧必须同时传请求报文（取 Host/路径拼 baseUrl）。
  // 2026-11-08 更新：入口改为 renderReplayAutoInWorker（base64/明文自动路由，isBase64Text 判别）
  // —— 旧形态一律按 base64 传 Worker，明文包 atob 抛异常被吞 → 渲染空白（renderBlankGuard.test.ts）。
  // 字段语义不变：请求报文作为 requestText 传入（取 Host/路径拼 baseUrl），缺失会让相对资源 404。
  const replay = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  assert.ok(/renderReplayAutoInWorker\(/.test(replay), '重放渲染必须走后台 Worker（base64/明文自动路由）')
  assert.ok(/side:\s*'response'/.test(replay), '重放响应渲染必须声明 side=response')
  assert.ok(/requestText:\s*pkt\.requestText/.test(replay),
      '重放响应渲染必须把请求报文作为 requestText 传入（取 Host/路径拼 baseUrl），缺失会让相对资源 404')
  assert.ok(/responseText:\s*pkt\.responseText/.test(replay), '重放响应渲染必须传 responseText')

  // 爆破：节点按 BodyCharset 解码后的文本
  const brute = SRC('components/subcomponent/BruteForce/BrutePacketView.vue')
  assert.ok(/responseRenderDoc = computed\(\(\) => responseBodyOf\(/.test(brute), '爆破渲染基于文本，不得改回字节/ base64')
})

test('接线④：重放分屏的「渲染」按钮必须走语言包（不得再硬编码「渲」——英文模式下会显示中文）', () => {
  const replay = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  const buttons = replay.match(/subnav-render-btn[\s\S]{0,220}?<\/button>/g) || []
  assert.equal(buttons.length, 2, '分屏渲染按钮应有请求/响应两个（改结构时请同步本护栏）')
  for (const b of buttons) {
    assert.ok(/\$t\('common\.render'\)/.test(b), `渲染按钮文案必须走语言包，实际: ${b.replace(/\s+/g, ' ').slice(0, 120)}`)
    assert.ok(!/>\s*渲\s*</.test(b), '不得硬编码中文「渲」：英文语言下会残留中文（AGENTS.md 四端语言包硬性要求）')
  }
})
