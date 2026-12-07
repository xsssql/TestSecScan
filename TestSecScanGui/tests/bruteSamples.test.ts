/**
 * 爆破列表「载入示例」多格式循环 单测（2026-10-08，用户需求）
 *
 * 用户原话："数据包里面载入示例那个按钮，每点击一次自动换一种示例，比如说有表单提交、json、
 *          上传数据包等多种示例，每点一次就换一种格式的数据包示例一直循环"。
 *
 * 为什么值得单测（而不是"点一下看看"）：
 *   · 示例是给用户**抄格式**的，抄出来的第一份若因 `Content-Length` 对不上而失败，比没有示例更糟
 *     —— 所以长度由体的字节数算出，并用护栏钉住"与发送时 `toCrlf` 的形态一致"；
 *   · "每点一次换一种、点满一圈回到第一个"是**行为**，抽成 `nextSample` 纯函数后才钉得住。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteSamples.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { BRUTE_SAMPLES, MULTIPART_BOUNDARY, utf8ByteLength, nextSample } from '../src/components/js/utils/bruteForce/bruteSamples.ts'
import { requestBodyOf, bodyLooksJson, varInJsonString } from '../src/components/js/utils/bruteForce/bruteJson.ts'
import { toCrlf } from '../src/components/js/utils/bruteForce/bruteTemplate.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

/** 报文里声明的 Content-Length（找不到即断言失败 —— 有体的示例必须带） */
function declaredLength(packet: string): number {
  const m = /^Content-Length:[ \t]*([0-9]+)[ \t]*\r?$/m.exec(packet)
  assert.ok(m, '示例应声明 Content-Length：' + JSON.stringify(packet.slice(0, 80)))
  return Number((m as RegExpExecArray)[1])
}

/**
 * **原始（CRLF）**消息体：长度校验必须用原始字节。
 * 不能用 `bruteJson.requestBodyOf` —— 它会把换行归一化成 LF（为了算 JSON 的字符偏移），
 * 多行体因此每行少 1 字节（multipart 示例差 9 字节，正是本护栏抓出来的那类坑）。
 */
function rawBodyOf(packet: string): string {
  const at = packet.indexOf('\r\n\r\n')
  return at < 0 ? '' : packet.slice(at + 4)
}

// ───────────────────────── 示例清单 ─────────────────────────

test('示例清单：顺序 = 点击顺序，且包含用户点名的三种（表单 / JSON / 上传）', () => {
  assert.deepEqual(
    BRUTE_SAMPLES.map((s) => s.id),
    ['form', 'json', 'multipart', 'query', 'xml'],
    '示例顺序变了要同步这份断言（顺序即"每点一次"的顺序）',
  )
  for (const id of ['form', 'json', 'multipart'] as const) {
    assert.ok(BRUTE_SAMPLES.some((s) => s.id === id), `缺少用户点名的示例类型 ${id}`)
  }
  assert.ok(BRUTE_SAMPLES.length >= 4, '至少要有 4 种（否则"换一种"体验不明显）')
})

test('每条示例都有合法起始行与 Host 头（用户会直接拿去用）', () => {
  for (const s of BRUTE_SAMPLES) {
    assert.match(s.text, /^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS) \S+ HTTP\/1\.1\r\n/, `${s.id} 起始行不合法`)
    assert.match(s.text, /\r\nHost: [^\r\n]+/, `${s.id} 缺 Host 头`)
  }
})

// ───────────────────────── 循环行为 ─────────────────────────

test('nextSample：每点一次换一种，点满一圈回到第一个（无限循环）', () => {
  const n = BRUTE_SAMPLES.length
  let idx = 0
  const seen: string[] = []
  for (let i = 0; i < n; i++) {
    const picked = nextSample(idx)
    seen.push(picked.id)
    idx = picked.index
  }
  assert.deepEqual(seen, BRUTE_SAMPLES.map((s) => s.id), '一圈应恰好按顺序走完所有示例')
  const back = nextSample(idx)
  assert.equal(back.id, BRUTE_SAMPLES[0].id, '点满一圈应回到第一个')
  assert.equal(back.text, BRUTE_SAMPLES[0].text)
})

test('nextSample：连续 3 圈内相邻两次都不重复（"每点一次换一种"的核心承诺）', () => {
  const n = BRUTE_SAMPLES.length
  let cur = 0
  let prev = ''
  for (let i = 0; i < n * 3; i++) {
    const picked = nextSample(cur)
    assert.notEqual(picked.id, prev, `第 ${i} 次点击换出来的示例与上一次相同`)
    prev = picked.id
    cur = picked.index
  }
})

test('nextSample：越界/非法下标自动取模（负数、超界、小数都不会崩）', () => {
  const n = BRUTE_SAMPLES.length
  assert.equal(nextSample(-1).id, BRUTE_SAMPLES[n - 1].id)
  assert.equal(nextSample(n).id, BRUTE_SAMPLES[0].id)
  assert.equal(nextSample(n * 3 + 2).id, BRUTE_SAMPLES[2].id)
  assert.equal(nextSample(3.9).id, BRUTE_SAMPLES[3].id)
})

// ───────────────────────── 报文体正确性 ─────────────────────────

test('Content-Length 与体的 UTF-8 字节数一致（有体必须声明、无体必须不声明）', () => {
  for (const s of BRUTE_SAMPLES) {
    const body = rawBodyOf(s.text)
    if (body) {
      assert.equal(declaredLength(s.text), utf8ByteLength(body),
        `${s.id} 的 Content-Length 与正确字节数不一致（用户照抄会直接请求失败）`)
    } else {
      assert.ok(!/Content-Length/i.test(s.text), `${s.id} 无消息体，不应声明 Content-Length`)
    }
  }
})

test('多行体的示例：LF 归一化的取体函数不能用来数长度（本护栏抓过的坑）', () => {
  const s = BRUTE_SAMPLES.find((x) => x.id === 'multipart')!
  // requestBodyOf 会把 CRLF 归一化成 LF ⇒ 9 行分隔各少 1 字节；长度必须按原始 CRLF 算
  assert.equal(utf8ByteLength(rawBodyOf(s.text)) - utf8ByteLength(requestBodyOf(s.text)),
    (rawBodyOf(s.text).match(/\r\n/g) || []).length,
    '两口径的差应恰好等于体里的 CRLF 个数')
  assert.equal(declaredLength(s.text), utf8ByteLength(rawBodyOf(s.text)))
})

test('发送前 toCrlf 是空操作 ⇒ 声明的 Content-Length 就是真正发出去的字节数', () => {
  for (const s of BRUTE_SAMPLES) {
    assert.equal(toCrlf(s.text), s.text,
      `${s.id} 含裸 \\n/\\r：发送前 toCrlf 会改写它，声明的 Content-Length 随之失效`)
  }
})

test('multipart 示例：boundary 在 Content-Type、分隔行、结束行三处一致', () => {
  const s = BRUTE_SAMPLES.find((x) => x.id === 'multipart')!
  assert.ok(s.text.includes(`Content-Type: multipart/form-data; boundary=${MULTIPART_BOUNDARY}`),
    'Content-Type 里的 boundary 必须与分隔行同一份常量')
  assert.ok(s.text.includes(`--${MULTIPART_BOUNDARY}\r\n`), '应有边界分隔行')
  assert.ok(s.text.endsWith(`--${MULTIPART_BOUNDARY}--`), '结尾必须是结束分隔行（boundary + --）')
  assert.ok(s.text.includes('filename="1.php"'), '上传示例应含 filename（用户照抄要看到这个形态）')
})

test('JSON 示例：体是合法 JSON（用户会直接抄），且能被"JSON 转义"自动识别咬合', () => {
  const s = BRUTE_SAMPLES.find((x) => x.id === 'json')!
  const body = requestBodyOf(s.text)
  assert.doesNotThrow(() => JSON.parse(body), 'JSON 示例的体必须是合法 JSON')
  assert.equal(bodyLooksJson(body), true)
  // 把某个值换成变量后，"自动识别"应判定它落在 JSON 字符串里 → 自动勾选 JSON 转义
  assert.equal(varInJsonString(s.text.replace('"admin"', '"§user§"'), 'user'), true,
    'JSON 示例 + JSON 转义自动识别 应当互相咬合（这是两个功能同时上线的原因）')
})

test('非 JSON 示例不会被误判成"在 JSON 里"（自动勾选宁可不勾，也不要误勾把值转义坏）', () => {
  for (const id of ['form', 'multipart', 'query'] as const) {
    const s = BRUTE_SAMPLES.find((x) => x.id === id)!
    const mutated = s.text.replace('admin', '§user§')
    assert.equal(varInJsonString(mutated, 'user'), false, `${id} 被误判为 JSON 体`)
  }
})

// ───────────────────────── 接线（源码断言） ─────────────────────────

test('接线：示例文本只在 bruteSamples.ts 一处定义，组件不内联样例', () => {
  const packet = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
  assert.match(packet, /import \{ nextSample \} from '@\/components\/js\/utils\/bruteForce\/bruteSamples\.ts'/,
    '组件必须复用 bruteSamples.ts（示例的唯一事实源）')
  assert.ok(!/username=admin/.test(packet), '组件不得再内联样例文本')
  assert.ok(!/HTTP\/1\.1/.test(packet.split('<script')[1] || ''),
    '组件脚本里不得内联报文样例（应全部出自 bruteSamples.ts）')
})

test('接线：游标在 setup 作用域、每次点击写回下一个下标（否则永远停在第一种）', () => {
  const packet = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
  assert.match(packet, /let sampleIdx = 0/,
    '游标必须是 setup 作用域的 let（v-show 常驻挂载，不随页签切换重置）')
  assert.ok(packet.indexOf('let sampleIdx = 0') < packet.indexOf('function loadSample'),
    'sampleIdx 必须先于 loadSample 声明（声明在函数内 = 每次都从 0 开始）')
  assert.match(packet, /const picked = nextSample\(sampleIdx\)[\s\S]{0,80}?sampleIdx = picked\.index/,
    'loadSample 必须消费并写回下一个下标')
  assert.match(packet, /@click="loadSample"/, '「载入示例」按钮必须绑定 loadSample')
  // 2026-10-31 起说明从原生 title 改为 TipBubble 悬停气泡（用户需求：全功能气泡提示）
  assert.match(packet, /:content="\$t\('Brute\.Packet\.Action\.SampleTip'\)"/,
    '按钮要有气泡（TipBubble :content）说明"每点一次换一种"，否则用户不知道可以连点')
})
