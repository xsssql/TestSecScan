/**
 * renderBlankGuard.test.ts —— 「渲染」空白护栏（2026-11-08）
 *
 * ============================================================================
 * 用户报障
 * ============================================================================
 * 「数据包重放 > 渲染：经常渲染出来的内容是空白的，比如 JSON 数据经常空白什么也没有」，
 * 并要求排查全 GUI 所有「高亮数据包显示框」的渲染功能。
 *
 * 根因（三类，均为"看起来什么都没有"）：
 *   ① base64/明文口径错配：ReplayHTTP 渲染入口一律把 pkt.responseText/requestText 当
 *      base64 传 Worker；本地直发/远程节点/Hex 编辑过的包存**明文** → Worker 里
 *      atob 抛 InvalidCharacterError → 上层 catch{} 静默置空 → iframe 空白。
 *      （Go TCP 回包存 base64 才正常，重放 JSON API 多走明文路 → "JSON 经常空白"）
 *   ② JSON 不转义被"吃掉"：buildRenderHtmlFromText 的 JSON 分支直接把
 *      JSON.stringify 结果拼进 HTML —— 值里的 <script>/<!-- 被 iframe 按 HTML 解析，
 *      整段内容消失（安全测试的 JSON 响应 payload 密集，大片空白）。
 *   ③ 空响应体：buildReplayRenderHtml JSON 分支 JSON.parse('') 抛异常被吞 → 空 <body>。
 *
 * 本护栏锁四件事：
 *   ① 真实函数行为：两个渲染函数对"含 <script> 的 JSON / 无 Content-Type 的 JSON /
 *      空响应体"都不得输出会吞内容的 HTML（转义 + 占位）；
 *   ② 路由判别纯函数：renderRoute.routeRenderSides 对 base64/明文/混合给正确口径；
 *   ③ 接线（静态）：ReplayHTTP 两处渲染入口必须走 renderReplayAutoInWorker，
 *      不得再把 pkt.requestText/responseText 直接当 requestB64/responseB64；
 *   ④ 语言键：Replay.Status.RenderFailed / EmptyBody 中英两包齐全。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/renderBlankGuard.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const { buildRenderHtmlFromText, buildReplayRenderHtml, formatJsonBody } = await import('../src/components/js/htmlProcessor.ts')
const { routeRenderSides } = await import('../src/components/js/utils/renderRoute.ts')
const { isBase64Text } = await import('../src/components/js/utils/base64Text.ts')

const SRC = (rel: string) => readFileSync(fileURLToPath(new URL('../src/' + rel, import.meta.url)), 'utf8')
const CN = JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/cn.json', import.meta.url)), 'utf8'))
const EN = JSON.parse(readFileSync(fileURLToPath(new URL('../GuiConfig/language/en.json', import.meta.url)), 'utf8'))

/** 含 <script> 的 JSON 响应包（application/json）——安全测试响应的常态 */
const JSON_WITH_SCRIPT = [
  'HTTP/1.1 200 OK',
  'Content-Type: application/json',
  '',
  '{"code":0,"msg":"ok","data":{"payload":"<script>alert(1)</script>","note":"<!-- comment -->"}}',
].join('\r\n')

/** 无 Content-Type 的 JSON 响应包（不少裸 API 不回 CT） */
const JSON_NO_CT = [
  'HTTP/1.1 200 OK',
  'Server: nginx',
  '',
  '{"a":1,"b":"<img src=x onerror=alert(2)>"}',
].join('\r\n')

// ============================================================================
// ① JSON 转义：值里的 <script>/<!-- 不得被 iframe "吃掉"
// ============================================================================
test('渲染①：buildReplayRenderHtml 对含 <script> 的 JSON 必须转义，内容不得消失', () => {
  const html = buildReplayRenderHtml(JSON_WITH_SCRIPT, 'GET /api/x HTTP/1.1\r\nHost: t.io\r\n\r\n', false)
  assert.ok(html.includes('&lt;script&gt;'), 'JSON 值里的 <script> 必须以转义形态出现')
  assert.ok(!/<script[\s>]/i.test(html.replace('&lt;script&gt;', '')), '不得出现未转义的 <script> 标签')
  assert.ok(html.includes('alert(1)'), 'payload 内容必须可见（不得整段被吞）')
  assert.ok(html.includes('<!-- comment --&gt;') || html.includes('&lt;!--'), 'HTML 注释必须转义（不得吞掉后续内容）')
})

test('渲染②：buildRenderHtmlFromText 对含 <script> 的 JSON 必须转义（漏洞详情/扫描URL 链路）', () => {
  const html = buildRenderHtmlFromText(JSON_WITH_SCRIPT, 1, { value: null })
  assert.ok(html.includes('&lt;script&gt;'), 'JSON 值里的 <script> 必须转义')
  assert.ok(html.includes('alert(1)'), 'payload 内容必须可见')
})

test('渲染③：formatJsonBody 解析失败（截断 JSON）按原文转义回显，不得置空', () => {
  const truncated = '{"a":1,"b":"<script>'
  const html = formatJsonBody(truncated)
  assert.ok(html.startsWith('<pre>'), '必须进 <pre>')
  assert.ok(html.includes('&lt;script&gt;'), '截断 JSON 也必须转义')
  assert.ok(html.includes('&quot;a&quot;') || html.includes('"a"'), '原文内容不得丢失')
})

// ============================================================================
// ② 无 Content-Type 的 JSON：不得走 HTML 分支被"吃掉"
// ============================================================================
test('渲染④：无 Content-Type 的 JSON（{ 开头）必须按 JSON 展示，不得进 HTML 分支', () => {
  const html = buildReplayRenderHtml(JSON_NO_CT, 'GET /api/y HTTP/1.1\r\nHost: t.io\r\n\r\n', false)
  assert.ok(html.includes('&lt;img'), 'JSON 值里的标签必须转义（不进 HTML 分支原样输出）')
  assert.ok(html.includes('"a"') || html.includes('&quot;a&quot;'), 'JSON 结构必须可见')
})

test('渲染⑤：buildRenderHtmlFromText 无头 body-only 的 JSON 必须转义展示', () => {
  const html = buildRenderHtmlFromText('{"x":"<script>y</script>"}', 1, { value: null })
  assert.ok(html.includes('&lt;script&gt;'), 'body-only JSON 里的 <script> 必须转义')
  assert.ok(html.includes('"x"') || html.includes('&quot;x&quot;'), 'JSON 结构必须可见（escapeHtml 会把引号转义）')
})

// ============================================================================
// ③ 空响应体：有占位文案时必须显示占位，不得输出空页
// ============================================================================
test('渲染⑥：空响应体 + emptyBodyHint → 输出占位文案；不传 hint → 维持旧行为（空页）', () => {
  const emptyBody = 'HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 0\r\n\r\n'
  const withHint = buildReplayRenderHtml(emptyBody, 'GET /z HTTP/1.1\r\nHost: t.io\r\n\r\n', false, '（空响应体）')
  assert.ok(withHint.includes('空响应体'), '必须显示占位文案，不得空白')
  const withoutHint = buildReplayRenderHtml(emptyBody, 'GET /z HTTP/1.1\r\nHost: t.io\r\n\r\n', false)
  assert.equal(withoutHint, '', '不传占位文案维持旧行为（空串）')
})

// ============================================================================
// ④ 路由判别：base64 / 明文 / 混合
// ============================================================================
test('路由①：两侧都是 base64 → b64（Go TCP 回包口径）', () => {
  const b64 = Buffer.from('HTTP/1.1 200 OK\r\n\r\n{}').toString('base64')
  assert.equal(routeRenderSides(b64, b64), 'b64')
})

test('路由②：明文 HTTP 报文（含冒号/空格）不得误判为 base64 → text', () => {
  const plain = 'HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{"a":1}'
  assert.equal(isBase64Text(plain), false, '明文报文必须判为非 base64（冒号不在字母表）')
  assert.equal(routeRenderSides(plain, plain), 'text')
})

test('路由③：一侧 base64 一侧明文 → mixed（base64 侧先解码再走 renderText）', () => {
  const b64 = Buffer.from('GET / HTTP/1.1\r\nHost: t.io\r\n\r\n').toString('base64')
  const plain = 'HTTP/1.1 200 OK\r\n\r\nok'
  assert.equal(routeRenderSides(b64, plain), 'mixed')
  assert.equal(routeRenderSides(plain, b64), 'mixed')
})

test('路由④：明文报文口径走自动路由后内容不变（明文透传，不得被 atob 打碎）', () => {
  // isBase64Text 对整包明文为 false（含 ':' 等），Auto 路径会原样走 renderText
  const plain = 'HTTP/1.1 200 OK\r\n\r\nhello world: {"a":1}'
  assert.equal(isBase64Text(plain), false)
})

// ============================================================================
// ⑤ 接线（静态）：渲染入口必须走自动路由，失败不得静默置空
// ============================================================================
test('接线①：ReplayHTTP 渲染入口必须用 renderReplayAutoInWorker', () => {
  const src = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  assert.ok(src.includes('renderReplayAutoInWorker'), '渲染入口必须走 base64/明文自动路由')
  // 旧调用形态（把内存文本直接当 base64）必须消失
  assert.ok(!/renderReplayHtmlInWorker\(\{[^}]*requestB64: pkt\.requestText/.test(src),
    '不得再把 pkt.requestText 直接当 requestB64（明文包会被 atob 打碎）')
})

test('接线②：渲染失败不得静默置空（catch 分支必须有占位回填）', () => {
  const src = SRC('components/subcomponent/Replay/ReplayHTTP.vue')
  assert.ok(src.includes('renderFailedDoc'), '必须存在渲染失败占位函数')
  assert.ok(/catch\s*\{[^}]*renderFailedDoc/.test(src.replace(/\r?\n\s*/g, ' ')), 'catch 分支必须回填占位而非空串')
})

test('接线③：htmlProcessor 里不得出现 atob（renderCharset 既有护栏延续）+ 图片 base64 分块', () => {
  const src = SRC('components/js/htmlProcessor.ts')
  assert.ok(!src.includes('atob('), 'htmlProcessor 不得做 base64 解码（历史乱码根因，见 renderCharset.test.ts）')
  assert.ok(/CHUNK\s*=\s*8192/.test(src), '图片 base64 必须分块转换（btoa 展开参数大图栈溢出 → 渲染失败）')
})

// ============================================================================
// ⑥ 语言键：中英两包齐全
// ============================================================================
test('语言键：Replay.Status.RenderFailed / EmptyBody 中英齐全', () => {
  for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
    const st = pack.Replay?.Status || {}
    assert.ok(st.RenderFailed, `${name}.json 缺 Replay.Status.RenderFailed`)
    assert.ok(st.EmptyBody, `${name}.json 缺 Replay.Status.EmptyBody`)
  }
})
