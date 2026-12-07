/**
 * replayBase64Padding.test.ts —— 重放/Hex「base64 补齐被误判」回归护栏（2026-10-21）
 *
 * ============================================================================
 * 背景（用户 2026-10-21 反馈）
 * ============================================================================
 * 「数据包重放」里，从其它模块发来的数据包点过「发送」后，请求内容 / 响应内容
 * 的高亮报文框会变成一整串 base64；切页签、重新进入模块后同样复现。
 *
 * 根因：内存里 requestText/responseText 统一存 base64，展示时靠「像不像 base64」
 * 再解码；而旧的 looksLikeB64 / isBase64Loose **只统计非 '=' 字符**并要求其数量
 * 是 4 的倍数：
 *     报文长度 3n+1 / 3n+2 → btoa 后带 1~2 个 '=' 补齐
 *     → 非补齐字符数 = 4k-1 / 4k-2 → 被判为「不是 base64」
 *     → 跳过解码，base64 原样显示。
 * 绝大多数 HTTP 报文字节数都不是 3 的倍数，所以症状几乎必现。
 *
 * 本用例同时锁三端：
 *   ① 共享判定（utils/base64Text.ts）对带补齐的 base64 必须判真，且能往返；
 *   ② 重放 looksLikeB64、Hex 视图 isBase64Loose 必须复用该共享实现；
 *   ③ 重放里不得再有「把 requestText/responseText 直接 setValue 进编辑器」的路径。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

const { isBase64Text } = await import('../src/components/js/utils/base64Text.ts')

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

/** 把 ASCII 文本转成 base64（与重放 sendRequest 的 btoa 口径一致） */
function toB64(text: string): string {
  const bytes: Uint8Array = new TextEncoder().encode(text)
  let bin = ''
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
  return btoa(bin)
}

test('带 1~2 个 "=" 补齐的 base64 必须判真（旧实现正是在这里漏判）', () => {
  // 长度分别覆盖 3n（无补齐）、3n+1（两个 =）、3n+2（一个 =）
  for (const len of [9, 10, 11, 12, 13, 14, 15]) {
    const raw: string = 'A'.repeat(len)
    const b64: string = toB64(raw)
    assert.equal(b64.endsWith('='), len % 3 !== 0, `长度 ${len} 的补齐形态应与 base64 规范一致`)
    assert.ok(isBase64Text(b64, { minChars: 8 }),
      `长度 ${len} → ${b64} 必须被识别为 base64（旧实现会漏判）`)
    // 往返：解码后必须还原原文
    assert.equal(atob(b64), raw, 'base64 解码必须还原原文')
  }
})

test('真实 HTTP 报文（发送后 base64 口径）必须判真并可还原', () => {
  const raw: string =
    'GET /ping.php?host=127.0.0.1 HTTP/1.1\r\n' +
    'Host: 10.10.10.192:811\r\n' +
    'User-Agent: Mozilla/5.0\r\n' +
    '\r\n'
  const b64: string = toB64(raw)
  // 报文长度决定是否带补齐；带补齐的形态由上面的 3n+1 / 3n+2 用例覆盖
  const needsPad: boolean = new TextEncoder().encode(raw).length % 3 !== 0
  assert.equal(b64.endsWith('='), needsPad, 'base64 的补齐形态必须与字节数一致')
  assert.ok(isBase64Text(b64, { minChars: 8 }), '发送后存入 requestText 的 base64 必须判真')
  assert.equal(atob(b64), raw, '重新装载时解码必须还原成原始报文，而不是显示 base64')
})

test('普通地址文本 / 非法形态不得误判为 base64', () => {
  assert.equal(isBase64Text('GET / HTTP/1.1\r\nHost: a.com\r\n\r\n', { minChars: 8 }), false,
    '明文报文含空格/冒号，不得判为 base64')
  assert.equal(isBase64Text('HTTP/1.1 200 OK', { minChars: 8 }), false)
  assert.equal(isBase64Text('abc=def', { minChars: 8 }), false, "'=' 只能出现在末尾")
  assert.equal(isBase64Text('QUJD====', { minChars: 8 }), false, '补齐符最多两个')
  assert.equal(isBase64Text('QUJD', { minChars: 8 }), false, '短于 minChars 不判真')
  assert.equal(isBase64Text('', { minChars: 8 }), false)
})

test('Hex 视图宽松口径：允许空格/制表符分隔，但仍按 4 对齐', () => {
  const padded: string = toB64('hello world!')   // 带补齐
  assert.ok(isBase64Text(padded, { allowSpaces: true, minChars: 4 }))
  assert.ok(isBase64Text(padded.slice(0, 4) + ' ' + padded.slice(4), { allowSpaces: true, minChars: 4 }),
    '空格分隔的 base64 在 Hex 口径下应判真')
  assert.equal(isBase64Text(padded.slice(0, 4) + ' ' + padded.slice(4), { minChars: 4 }), false,
    '重放口径不允许空格（明文报文必须原样通过）')
  assert.equal(isBase64Text('hello world!', { allowSpaces: true, minChars: 4 }), false,
    '含 "!" 等非法字符仍须拒绝')
})

test('源码接线：重放与 Hex 视图必须复用共享判定', () => {
  const replay: string = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')
  const hexEditor: string = read('../src/components/js/HexEditor.vue')

  assert.match(replay, /import \{ isBase64Text \} from '@\/components\/js\/utils\/base64Text'/,
    'ReplayHTTP 必须复用共享 base64 判定')
  const fn: string = replay.slice(
    replay.indexOf('function looksLikeB64'),
    replay.indexOf('/**', replay.indexOf('function looksLikeB64')),
  )
  assert.match(fn, /return isBase64Text\(s, \{ minChars: 8 \}\)/, 'looksLikeB64 必须委托给共享实现')
  assert.doesNotMatch(fn, /len % 4/, '不得再保留「只统计非 = 字符」的旧判定')

  assert.match(hexEditor, /import \{ isBase64Text \} from '@\/components\/js\/utils\/base64Text'/,
    'HexEditor 必须复用共享 base64 判定')
  assert.match(hexEditor, /isBase64Text\(s, \{ allowSpaces: true, minChars: 4 \}\)/,
    'Hex 视图必须走宽松口径的共享实现')
  assert.doesNotMatch(hexEditor, /chars % 4/, '不得再保留「只统计非 = 字符」的旧判定')
})

test('源码接线：重放不得把内存里的 base64 直接 setValue 进请求/响应编辑器', () => {
  const replay: string = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')

  // 响应内容刷新必须走 setResEditor（内部 looksLikeB64 → 解码）
  assert.match(replay, /await setResEditor\(\(props as any\)\.activePacket\.responseText \|\| ''\)/,
    'onTypeChange 刷新响应必须走 setResEditor')
  assert.doesNotMatch(replay, /resEditorApi\?\.setValue\(\(props as any\)\.activePacket\.responseText/,
    '不得把 responseText 直接 setValue 进响应编辑器')

  // 请求格式转换 / HTTPS 切换必须从编辑器取明文，而不是直接拿 pkt.requestText
  assert.match(replay, /currentRequestPlainText\(\)/, '必须通过 currentRequestPlainText 取明文')
  assert.doesNotMatch(replay, /let text: string = pkt\.requestText \|\| ''/,
    'toggleHttps 不得直接拿 pkt.requestText（可能是 base64）做字符串替换')
})

test('其它高亮报文框：扫描URL 分屏不得把 base64 原文直接 setValue', () => {
  const http: string = read('../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
  assert.doesNotMatch(http, /editor1\?\.setValue\(requestText\.value\)/,
    '分屏时 requestText 是 base64 原始口径，直接 setValue 会把 base64 显示出来')
  assert.doesNotMatch(http, /editor2\?\.setValue\(responseText\.value\)/,
    '分屏时 responseText 是 base64 原始口径，直接 setValue 会把 base64 显示出来')
  const fn: string = http.slice(
    http.indexOf('function toggleSplitView'),
    http.indexOf('// 监听数据变化', http.indexOf('function toggleSplitView')),
  )
  assert.match(fn, /updateRequestEditor\(\)/, '分屏必须复用带解码的装载函数')
  assert.match(fn, /updateResponseEditor\(\)/, '分屏必须复用带解码的装载函数')
})
