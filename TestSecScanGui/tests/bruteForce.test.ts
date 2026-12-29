/**
 * 爆破列表（BruteForce）纯逻辑层单测（2026-10-05）
 *
 * 覆盖：payload 生成（各类载荷源）、payload 处理链（含 md2/md4/md5/sha*、JS 处理器）、
 *       报文模板渲染与变量 token、目标解析、关键字匹配（含"排除协议头"）、
 *       攻击计划（笛卡尔积/齐步）、爆破引擎（并发上限/网络重试/负载均衡重试/自动重定向/停止）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteForce.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  bytesToBase64, escapeHtmlText, toHexText, padNumber, splitLines,
  generateFromSource, charsetBruteCount, charsetBruteAt, sourceSize, defaultRng,
  applyProcessor, applyProcessors, applyProcessorsSync, canProcessSync, hashHex, compileJsProcessor,
  previewSplitPayloads,
} from '../src/components/js/utils/bruteForce/brutePayload.ts'
import { md2Bytes, md4Bytes, md5Bytes, bytesToHex, strToUtf8Bytes } from '../src/components/js/utils/bruteForce/bruteCrypto.ts'
import {
  parseTokens, tokenNames, wrapAsToken, nextVarName, unwrapTokens, unwrapToken, renderTemplate, toCrlf,
  parseRequestTarget, matchKeywords, splitKeywordLines, splitPipeList, responseBodyOf,
  statusNeedsRetry, bodyNeedsRetry, itemsToKeywordText, keywordTextToItems, matchKeywordItems,
  applyHostToTemplate, parseHostPort, parseFnToken, renameTokenInTemplate,
} from '../src/components/js/utils/bruteForce/bruteTemplate.ts'
import {
  buildPlan, combinationValues, combinationIndices, runAttack, splitByMatches, splitByKeywordItems, absoluteLocation, locationOf,
  type SendOutcome, type SendRequest,
} from '../src/components/js/utils/bruteForce/bruteEngine.ts'
import {
  defaultSource, defaultProcessor, defaultSettings, balanceRetryLimit, PAYLOAD_KINDS,
  fnArgsToSource, sourceToFnArgs, processorToPipe, pipeToProcessor,
  type PayloadSource, type BruteSettings,
} from '../src/components/js/utils/bruteForce/bruteTypes.ts'
import {
  responsePartsOf, extractFromResponse, buildAnchorRegex, previewExtract,
  payloadlessTemplate, similarityToBase,
  cmLineMaps, cmOffsetAt, rawOffsetAt,
} from '../src/components/js/utils/bruteForce/bruteChain.ts'
import {
  defaultStep, defaultExtractor, chainEnabled, isChainRefName,
} from '../src/components/js/utils/bruteForce/bruteTypes.ts'
import {
  BruteResultStore, ROW_FLAG_STEP_ABORT, ROW_FLAG_ERROR,
} from '../src/components/js/utils/bruteForce/bruteStore.ts'
import { applyWireItems } from '../src/components/js/utils/bruteForce/bruteRowView.ts'

/** CRLF（用 String.fromCharCode 生成：避免源码里出现裸转义序列） */
const CRLF = String.fromCharCode(13, 10)
/** 换行（同上：避免源码里出现裸转义序列） */
const LF = String.fromCharCode(10)

const S = (over: Partial<PayloadSource>): PayloadSource => ({ ...defaultSource('list', 'P1'), ...over })

// ───────────────────────── 哈希 ─────────────────────────

test('MD2/MD4/MD5：RFC 官方测试向量', () => {
  const hex = (fn: (b: Uint8Array) => Uint8Array, s: string) => bytesToHex(fn(strToUtf8Bytes(s)))
  assert.equal(hex(md2Bytes, ''), '8350e5a3e24c153df2275c9f80692773')
  assert.equal(hex(md2Bytes, 'abc'), 'da853b0d3f88d99b30283a69e6ded6bb')
  assert.equal(hex(md2Bytes, 'message digest'), 'ab4f496bfb2a530b219ff33031fe06b0')

  assert.equal(hex(md4Bytes, ''), '31d6cfe0d16ae931b73c59d7e0c089c0')
  assert.equal(hex(md4Bytes, 'abc'), 'a448017aaf21d8525fc10ae87aa6729d')
  assert.equal(hex(md4Bytes, 'message digest'), 'd9130a8164549fe818874806e1c7014b')

  assert.equal(hex(md5Bytes, ''), 'd41d8cd98f00b204e9800998ecf8427e')
  assert.equal(hex(md5Bytes, 'abc'), '900150983cd24fb0d6963f7d28e17f72')
  assert.equal(hex(md5Bytes, 'message digest'), 'f96b697d7cb7938d525a2f31aaf161d0')
})

test('SHA 系列：WebCrypto 测试向量 + 中文（UTF-8）', async () => {
  assert.equal(await hashHex('hashSha1', 'abc'), 'a9993e364706816aba3e25717850c26c9cd0d89d')
  assert.equal(await hashHex('hashSha256', 'abc'), 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
  assert.equal(
    await hashHex('hashSha384', 'abc'),
    'cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7',
  )
  assert.equal(
    await hashHex('hashSha512', 'abc'),
    'ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a' +
    '2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f',
  )
  // 中文走 UTF-8 字节（"中文" 的 sha256 与 Python hashlib 一致）
  assert.equal(await hashHex('hashSha256', '中文'), '72726d8818f693066ceb69afa364218b692e62ea92b385782363780f47529c21')
})

// ───────────────────────── 载荷生成 ─────────────────────────

test('splitLines：兼容 CRLF、保留中间空行、去掉末尾空行', () => {
  assert.deepEqual(splitLines('a\r\nb\n\nc\n'), ['a', 'b', '', 'c'])
  assert.deepEqual(splitLines(''), [])
})

test('列表 / 文件型载荷源：直接取行', () => {
  assert.deepEqual(generateFromSource(S({ kind: 'list', listText: 'admin\nroot\n' })), ['admin', 'root'])
  assert.deepEqual(generateFromSource(S({ kind: 'file', fileText: 'p1\r\np2' })), ['p1', 'p2'])
})

test('随机型载荷源：注入 rng 后结果确定，长度/字符集受参数约束', () => {
  const rng = () => 0.5
  const digits = generateFromSource(S({ kind: 'randomDigits', randLen: 4, randCount: 3 }), rng)
  assert.equal(digits.length, 3)
  assert.deepEqual(digits, ['5555', '5555', '5555'])

  const lower = generateFromSource(S({ kind: 'randomLetters', randLen: 2, randCount: 2, letterCase: 'lower' }), rng)
  assert.ok(lower.every((v) => /^[a-z]{2}$/.test(v)))
  const upper = generateFromSource(S({ kind: 'randomLetters', randLen: 2, randCount: 2, letterCase: 'upper' }), rng)
  assert.ok(upper.every((v) => /^[A-Z]{2}$/.test(v)))
  const alnum = generateFromSource(S({ kind: 'randomAlnum', randLen: 6, randCount: 5 }), () => 0.1)
  assert.ok(alnum.every((v) => v.length === 6))
})

test('数字序列：步长 / 左侧补零 / 递减', () => {
  assert.deepEqual(
    generateFromSource(S({ kind: 'sequence', seqStart: 1, seqEnd: 5, seqStep: 2 })),
    ['1', '3', '5'],
  )
  assert.deepEqual(
    generateFromSource(S({ kind: 'sequence', seqStart: 8, seqEnd: 10, seqStep: 0, seqPad: 4 })),
    ['0008', '0009', '0010'],
  )
  assert.deepEqual(
    generateFromSource(S({ kind: 'sequence', seqStart: 3, seqEnd: 1, seqStep: 1 })),
    ['3', '2', '1'],
  )
})

test('字符集组合：条数与枚举顺序（先短后长，按字符集序号进位）', () => {
  assert.equal(charsetBruteCount('ab', 1, 2), 2 + 4)
  assert.equal(charsetBruteAt('ab', 2, 0), 'aa')
  assert.equal(charsetBruteAt('ab', 2, 3), 'bb')
  assert.deepEqual(
    generateFromSource(S({ kind: 'charsetBrute', charset: 'ab', bruteMinLen: 1, bruteMaxLen: 2 })),
    ['a', 'b', 'aa', 'ab', 'ba', 'bb'],
  )
})

test('日期型载荷：按天推进 + 格式替换', () => {
  assert.deepEqual(
    generateFromSource(S({ kind: 'dateRange', dateStart: '2026-01-30', dateEnd: '2026-02-02', dateFormat: 'yyyyMMdd', dateStepDays: 1 })),
    ['20260130', '20260131', '20260201', '20260202'],
  )
  assert.deepEqual(
    generateFromSource(S({ kind: 'dateRange', dateStart: '', dateEnd: '', dateFormat: 'yyyy-MM-dd' })),
    [],
  )
})

test('空载荷：重复 N 次空串', () => {
  assert.deepEqual(generateFromSource(S({ kind: 'nullPayload', nullCount: 3 })), ['', '', ''])
})

// ───────────────────────── 3.502 新增载荷源 ─────────────────────────

test('大小写变体：原样/全大写/全小写/首字母大写/逐位大写，行内去重保序', () => {
  // admin(5位) → 原样、ADMIN、Admin + 第1/2/3/4位分别大写 = 7 个去重后变体
  const out = generateFromSource(S({ kind: 'caseVariants', listText: 'admin\nx\nadmin' }))
  assert.deepEqual(out.slice(0, 7), ['admin', 'ADMIN', 'Admin', 'aDmin', 'adMin', 'admIn', 'admiN'])
  // 第二行 x：变体只有 x / X（首字母大写与逐位大写与全大写重合）
  assert.deepEqual(out.slice(7, 9), ['x', 'X'])
  // 去重是**行内**的：第三行同一词再次输出同一组变体（每行是独立基础词）
  assert.deepEqual(out.slice(9, 16), ['admin', 'ADMIN', 'Admin', 'aDmin', 'adMin', 'admIn', 'admiN'])
  assert.equal(sourceSize(S({ kind: 'caseVariants', listText: 'abc\nx' })), 7)
})

test('字符替换（形近映射）：a→4 e→3 i→1 o→0 s→5 t→7,大小写都映射', () => {
  assert.deepEqual(
      generateFromSource(S({ kind: 'charSub', listText: 'password\nTest123' })),
      ['p455w0rd', '7357123'],
  )
  assert.equal(sourceSize(S({ kind: 'charSub', listText: 'a\nb\nc' })), 3)
})

test('随机十六进制 / 随机 UUID：注入 rng 后格式确定', () => {
  const hex = generateFromSource(S({ kind: 'randomHex', randLen: 8, randCount: 2 }), () => 0.1)
  assert.equal(hex.length, 2)
  assert.ok(hex.every((v) => /^[0-9a-f]{8}$/.test(v)))
  const uuids = generateFromSource(S({ kind: 'randomUuid', randCount: 3 }), () => 0.1)
  assert.equal(uuids.length, 3)
  assert.ok(uuids.every((v) => /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(v)), 'v4 格式：version=4、variant∈[89ab]')
  assert.equal(sourceSize(S({ kind: 'randomHex', randCount: 5 })), 5)
  assert.equal(sourceSize(S({ kind: 'randomUuid', randCount: 7 })), 7)
})

test('PAYLOAD_KINDS 下拉顺序：随机系排最后', () => {
  const kinds = PAYLOAD_KINDS.map((k) => k)
  assert.ok(kinds.indexOf('randomDigits') < kinds.indexOf('randomUuid'))
  assert.ok(kinds.indexOf('randomUuid') === kinds.length - 1)
  assert.ok(kinds.indexOf('list') === 0 && kinds.indexOf('file') === 1)
})

test('工具函数：base64 / HTML 转义 / hex / 补零', () => {
  assert.equal(bytesToBase64(strToUtf8Bytes('admin')), 'YWRtaW4=')
  assert.equal(bytesToBase64(strToUtf8Bytes('中文')), '5Lit5paH')
  assert.equal(escapeHtmlText('<a href="x">&\'</a>'), '&lt;a href=&quot;x&quot;&gt;&amp;&#39;&lt;/a&gt;')
  assert.equal(toHexText('AB'), '4142')
  assert.equal(padNumber(7, 3), '007')
  assert.equal(padNumber(-7, 3), '-007')
})

// ───────────────────────── payload 处理链 ─────────────────────────

test('payload 处理：前缀/后缀/大小写/替换（字面量与正则）', async () => {
  const p = (kind: any, over: any = {}) => ({ ...defaultProcessor(kind), ...over })
  assert.equal(await applyProcessor('abc', p('prefix', { arg1: 'x-' })), 'x-abc')
  assert.equal(await applyProcessor('abc', p('suffix', { arg1: '-y' })), 'abc-y')
  assert.equal(await applyProcessor('abc', p('upper')), 'ABC')
  assert.equal(await applyProcessor('ABC', p('lower')), 'abc')
  assert.equal(await applyProcessor('a-b-c', p('replace', { arg1: '-', arg2: '_' })), 'a_b_c')
  assert.equal(await applyProcessor('a.b', p('replace', { arg1: '.', arg2: '_' })), 'a_b')
  assert.equal(await applyProcessor('a1b2', p('replace', { arg1: '\\d', arg2: '#', useRegex: true })), 'a#b#')
  assert.equal(await applyProcessor('Admin', p('replace', { arg1: 'admin', arg2: 'root', caseInsensitive: true })), 'root')
  // 非法正则 → 按字面量处理，不抛错
  assert.equal(await applyProcessor('a[b', p('replace', { arg1: '[', arg2: '_', useRegex: true })), 'a[b')
})

test('payload 处理：编码（base64 / URL / HTML / hex）', async () => {
  const p = (kind: any) => defaultProcessor(kind)
  assert.equal(await applyProcessor('a b', p('encodeBase64')), 'YSBi')
  assert.equal(await applyProcessor('中', p('encodeUrl')), '%E4%B8%AD')
  // URL 全编码（URL编码数字字母）：字母数字也按 UTF-8 字节 %XX
  assert.equal(await applyProcessor('aB1', p('encodeUrlAll')), '%61%42%31')
  assert.equal(await applyProcessor('中', p('encodeUrlAll')), '%E4%B8%AD')
  assert.equal(await applyProcessor('<x>', p('encodeHtml')), '&lt;x&gt;')
  assert.equal(await applyProcessor('AB', p('encodeHex')), '4142')
})

test('payload 处理：hash 步骤 md5/sha256', async () => {
  assert.equal(await applyProcessor('admin', defaultProcessor('hashMd5')), '21232f297a57a5a743894a0e4a801fc3')
  assert.equal(
    await applyProcessor('admin', defaultProcessor('hashSha256')),
    '8c6976e5b5410415bde908bd4dee15dfb167a9c873fc4bb8a81f6f2ab448a918',
  )
})

test('payload 处理：JS 处理器（body 里用 payload，return 结果）', async () => {
  assert.equal(await applyProcessor('abc', defaultProcessor('js')), 'abc')  // 空代码 = 原样
  const up = { ...defaultProcessor('js'), arg1: 'return payload.toUpperCase()' }
  assert.equal(await applyProcessor('abc', up), 'ABC')
  const num = { ...defaultProcessor('js'), arg1: 'return String(Number(payload) + 1)' }
  assert.equal(await applyProcessor('41', num), '42')
  const nul = { ...defaultProcessor('js'), arg1: 'return null' }
  assert.equal(await applyProcessor('x', nul), '')
  assert.throws(() => compileJsProcessor('this is not js')('x'))
})

test('payload 处理链：按顺序叠加，空链原样返回', async () => {
  const chain = [
    { ...defaultProcessor('prefix'), arg1: 'u_' },
    { ...defaultProcessor('hashMd5') },
    { ...defaultProcessor('upper') },
  ]
  assert.equal(await applyProcessors('x', chain), (await hashHex('hashMd5', 'u_x')).toUpperCase())
  assert.equal(await applyProcessors('x', []), 'x')
})

// ───────────────────────── 模板与目标解析 ─────────────────────────

test('变量 token：解析 / 去重 / 生成名字', () => {
  const tpl = 'GET /a?u=§v1§ HTTP/1.1\r\nHost: x\r\n\r\n§v1§-§v2§'
  assert.deepEqual(tokenNames(tpl), ['v1', 'v2'])
  assert.equal(parseTokens(tpl).length, 3)
  assert.equal(wrapAsToken(' v3 '), '§v3§')
  assert.equal(wrapAsToken('§bad§'), '§bad§')
  assert.equal(nextVarName(['v1', 'v2']), 'v3')
})

test('unwrapTokens / unwrapToken：token 还原成名字（清空变量回填原文，3.505）', () => {
  // 3.498 起 token 名 = 「设为变量」时选中的原始文本，回填即还原
  assert.equal(unwrapTokens('u=§admin§&p=§admin§&x=1'), 'u=admin&p=admin&x=1')
  assert.equal(unwrapTokens('u=§a§&p=§b§'), 'u=a&p=b')
  // 落单的 §（写坏的半个 token）不动，等用户自己修
  assert.equal(unwrapTokens('u=§a§&y=§'), 'u=a&y=§')
  // 删除单个变量：只还原同名 token
  assert.equal(unwrapToken('u=§a§&p=§b§', 'a'), 'u=a&p=§b§')
  assert.equal(unwrapToken('u=§a§&p=§a§', 'a'), 'u=a&p=a')
})

test('unwrapTokens / unwrapToken：步号前缀 S1./S2. 还原时剥掉（3.520，取消变量不破坏原文）', () => {
  // 3.518 的「设为变量」给 token 内部名加 S{n}. 前缀 —— 它是作用域名不是原始数据:
  // 两步各设同名 admin → §S1.admin§ / §S2.admin§,取消后都应还原成 admin
  assert.equal(unwrapTokens('u=§S1.admin§&p=§S2.admin§'), 'u=admin&p=admin')
  // 删除单个:S1.admin 只还原自己那份,S2.admin 保留(它的还原走自己的删除)
  assert.equal(unwrapToken('u=§S1.admin§&p=§S2.admin§', 'S1.admin'), 'u=admin&p=§S2.admin§')
  // 提取引用 §$0.tk§ 不匹配 S 前缀模式,回填保持原样
  assert.equal(unwrapTokens('§$0.tk§'), '$0.tk')
  // 名字本身以 S 开头但无步号形态(Sadmin / S1. 多段只剥第一段)的场合
  assert.equal(unwrapTokens('u=§Sadmin§&p=§S1.a.b§'), 'u=Sadmin&p=a.b')
})

test('renderTemplate：同名多次替换 / 缺失变量上报 / URL 编码', () => {
  const out = renderTemplate('u=§a§&p=§a§&q=§b§', { a: 'x', b: 'y' })
  assert.equal(out.text, 'u=x&p=x&q=y')
  assert.deepEqual(out.missing, [])

  const miss = renderTemplate('u=§a§&p=§b§', { a: 'x' })
  assert.deepEqual(miss.missing, ['b'])
  assert.ok(miss.text.includes('§b§'), '缺失变量保持原样，便于用户定位')

  const enc = renderTemplate('u=§a§', { a: 'a b/c&d' }, true)
  assert.equal(enc.text, 'u=a%20b%2Fc%26d')
})

test('toCrlf：LF / CRLF 统一为 CRLF', () => {
  assert.equal(toCrlf('a\nb\r\nc'), 'a\r\nb\r\nc')
})

test('parseRequestTarget：Host 头 / 端口 / 绝对 URL / 相对路径', () => {
  const t1 = parseRequestTarget('GET /a HTTP/1.1\r\nHost: example.com:8080\r\n\r\n')
  assert.equal(t1.host, 'example.com')
  assert.equal(t1.port, 8080)
  assert.equal(t1.connectHost, 'example.com:8080')
  assert.equal(t1.method, 'GET')
  assert.equal(t1.isHttps, false)

  const t2 = parseRequestTarget('POST /x HTTP/1.1\r\nHost: h.test\r\n\r\n', true)
  assert.equal(t2.port, 443)
  assert.equal(t2.isHttps, true)

  const t3 = parseRequestTarget('GET https://s.test:8443/p?q=1 HTTP/1.1\r\nHost: s.test\r\n\r\n')
  assert.equal(t3.host, 's.test')
  assert.equal(t3.port, 8443)
  assert.equal(t3.isHttps, true)

  const t4 = parseRequestTarget('GET / HTTP/1.1\r\n\r\n')
  assert.equal(t4.host, '')
  assert.equal(t4.connectHost, '')
})

test('响应 body 提取与关键字匹配（含排除协议头 / 正则 / 忽略大小写）', () => {
  const resp = 'HTTP/1.1 200 OK\r\nServer: HitMark-Header\r\nContent-Length: 5\r\n\r\nhello-hit-body'
  assert.equal(responseBodyOf(resp), 'hello-hit-body')
  assert.deepEqual(matchKeywords(resp, 'hit', false, false), ['hit'])
  // 排除协议头后，只命中 body 里的 hit
  assert.deepEqual(matchKeywords(resp, 'HitMark', false, true), [])
  assert.deepEqual(matchKeywords(resp, 'HitMark', false, false), ['HitMark'])
  assert.deepEqual(matchKeywords(resp, 'hit', true, false), ['hit'])
  assert.deepEqual(matchKeywords(resp, 'h\\d+', true, false), [])
  assert.deepEqual(matchKeywords(resp, 'hel+o', true, true), ['hel+o'])
  assert.deepEqual(matchKeywords(resp, '#comment\n\n', false, true), [])
  // 忽略大小写（3.503）：文本与正则都生效，默认区分大小写
  assert.deepEqual(matchKeywords(resp, 'HIT', false, true, false), [])
  assert.deepEqual(matchKeywords(resp, 'HIT', false, true, true), ['HIT'])
  assert.deepEqual(matchKeywords(resp, '^http/1\\.1 200 ok', true, false, true), ['^http/1\\.1 200 ok'])
})

test('逐关键字独立选项（3.519）：文本派生 / 迁移 / 每行匹配 / 每行高亮', () => {
  const resp = 'HTTP/1.1 200 OK\r\nServer: HitMark-Header\r\n\r\nlogin success for admin'

  // items ↔ keywords 文本：disabled 行也写入（下标对齐）；行首 # 去掉防被当注释滤掉
  const items = [
    { text: 'success', enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false },
    { text: '##off', enabled: false, useRegex: true, excludeHeaders: false, caseInsensitive: true },
  ]
  assert.equal(itemsToKeywordText(items), 'success\noff')

  // 旧全局三布尔 → items 迁移（2026-10-30 起补 markSuccess=false / target='' 中性默认）
  const migrated = keywordTextToItems('error\nLogin', { enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false })
  assert.equal(migrated.length, 2)
  assert.deepEqual(migrated[0], { text: 'error', enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false, markSuccess: false, target: '' })

  // 每行独立匹配：0 success(仅 body) 命中；1 disabled 跳过但占下标；2 HITMARK-HEADER(整包+忽略大小写) 命中协议头内容
  const mixed = [
    { text: 'success', enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false },
    { text: 'nomatch', enabled: false, useRegex: false, excludeHeaders: false, caseInsensitive: false },
    { text: 'HITMARK-HEADER', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: true },
    { text: 'for\\s+\\w+', enabled: true, useRegex: true, excludeHeaders: true, caseInsensitive: false },
  ]
  // 返回关键字**原文**（与 matchKeywords 同口径，正则行返回表达式本身）
  assert.deepEqual(matchKeywordItems(resp, mixed), ['success', 'HITMARK-HEADER', 'for\\s+\\w+'])

  // 每行高亮：正则行按正则找、忽略大小写行找到协议头里的命中、disabled 行跳过
  const segs = splitByKeywordItems('abc HitMark xyz', [
    { text: 'b', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false },
    { text: 'hitmark', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: true },
    { text: 'xyz', enabled: false, useRegex: false, excludeHeaders: false, caseInsensitive: false },
  ])
  assert.deepEqual(segs, [
    { text: 'a', hit: false }, { text: 'b', hit: true }, { text: 'c ', hit: false },
    { text: 'HitMark', hit: true }, { text: ' xyz', hit: false },
  ])

  // 旧 splitByMatches 薄壳行为不变（统一 useRegex=false 文本口径）
  assert.deepEqual(splitByMatches('aXbXc', ['X'], false), [
    { text: 'a', hit: false }, { text: 'X', hit: true }, { text: 'b', hit: false },
    { text: 'X', hit: true }, { text: 'c', hit: false },
  ])
})

test('applyHostToTemplate / parseHostPort：Host 标签双击编辑域名+端口（3.523）', () => {
  // Host 头替换；默认端口（http 80）省略
  assert.equal(applyHostToTemplate('GET /a HTTP/1.1\r\nHost: old.com\r\n\r\nbody', 'new.com', 80, false),
    'GET /a HTTP/1.1\nHost: new.com\n\nbody')
  // 非默认端口写入 Host
  assert.equal(applyHostToTemplate('GET / HTTP/1.1\nHost: old.com\nConnection: close', 'new.com', 8443, true),
    'GET / HTTP/1.1\nHost: new.com:8443\nConnection: close')
  // 无 Host 头 → 插入到请求行后
  assert.equal(applyHostToTemplate('GET / HTTP/1.1\n\nbody', 'a.com', 0, false),
    'GET / HTTP/1.1\nHost: a.com\n\nbody')
  // 绝对 URL 请求行：authority 与 Host 头同步替换，path/query/版本保留
  assert.equal(applyHostToTemplate('GET http://old.com/x?q=1 HTTP/1.1\nHost: old.com\n\n', 'new.com', 9090, false),
    'GET http://new.com:9090/x?q=1 HTTP/1.1\nHost: new.com:9090\n\n')
  // parseHostPort：剥协议前缀与路径 / 纯域名 / 非法端口
  assert.deepEqual(parseHostPort('http://a.com:8080/'), { host: 'a.com', port: 8080 })
  assert.deepEqual(parseHostPort('a.com'), { host: 'a.com', port: 0 })
  assert.deepEqual(parseHostPort('a.com:70000'), null)
  assert.deepEqual(parseHostPort('  '), null)
})

test('重试条件解析：状态码（含 4xx 区间）/ 响应字符（| 分隔）', () => {
  assert.deepEqual(splitKeywordLines('a\n\n#x\nb'), ['a', 'b'])
  assert.deepEqual(splitPipeList('500|502| 4xx '), ['500', '502', '4xx'])
  assert.equal(statusNeedsRetry(500, '500|502'), true)
  assert.equal(statusNeedsRetry(503, '500|502'), false)
  assert.equal(statusNeedsRetry(404, '4xx'), true)
  assert.equal(statusNeedsRetry(200, ''), false)
  assert.equal(bodyNeedsRetry('HTTP/1.1 200 OK\r\n\r\n[auth]x', 'auth|nope'), true)
  assert.equal(bodyNeedsRetry('HTTP/1.1 200 OK\r\n\r\nhello', 'auth|nope'), false)
})

// ───────────────────────── 攻击计划 ─────────────────────────

test('buildPlan / combinationValues：笛卡尔积与齐步', () => {
  const cart = buildPlan(['a', 'b'], [2, 3], 'clusterBomb')
  assert.equal(cart.error, '')
  assert.equal(cart.total, 6)
  const src = [['a1', 'a2'], ['b1', 'b2', 'b3']]
  assert.deepEqual(combinationValues(cart, 0, src), ['a1', 'b1'])
  assert.deepEqual(combinationValues(cart, 3, src), ['a2', 'b1'])
  assert.deepEqual(combinationValues(cart, 5, src), ['a2', 'b3'])

  const fork = buildPlan(['a', 'b'], [3, 2], 'pitchfork')
  assert.equal(fork.total, 3)
  assert.deepEqual(combinationIndices(fork, 2), [2, 1])   // 短集合用最后一个值补齐
})

test('buildPlan：空源 / 无变量 / 超上限 均给出错误码', () => {
  assert.equal(buildPlan([], [1], 'clusterBomb').error, 'noVariables')
  assert.equal(buildPlan(['a'], [0], 'clusterBomb').error, 'emptySource')
  assert.equal(buildPlan(['a', 'b'], [1000, 1000], 'clusterBomb').error, 'tooLarge')
})

// ───────────────────────── 爆破引擎 ─────────────────────────

/** 造一个可控的假发送器 */
function makeSender(handler: (req: SendRequest, seq: number) => Promise<SendOutcome> | SendOutcome) {
  let seq = 0
  const calls: SendRequest[] = []
  const send = async (req: SendRequest): Promise<SendOutcome> => {
    seq += 1
    calls.push({ ...req })
    return await handler(req, seq)
  }
  return { send, calls, count: () => seq }
}

const okOutcome = (body: string, code = 200): SendOutcome => ({
  ok: true, statusCode: code, statusLine: `HTTP/1.1 ${code} OK`, rawHeaders: 'Content-Length: 3\r\n',
  bodyText: body, responseText: `HTTP/1.1 ${code} OK\r\nContent-Length: 3\r\n\r\n${body}`,
})

function runOpts(sources: string[][], settings: Partial<BruteSettings>, send: any, extra: any = {}) {
  const names = ['v1', 'v2'].slice(0, sources.length)
  const plan = buildPlan(names, sources.map((s) => s.length), settings.attackMode as any || 'clusterBomb')
  return {
    plan,
    sources,
    settings: { ...defaultSettings(), ...settings },
    render: (values: string[], redirectUrl?: string) =>
      redirectUrl ? `GET ${redirectUrl} HTTP/1.1\r\nHost: h\r\n\r\n` : `GET /?x=${values.join('&y=')} HTTP/1.1\r\nHost: h\r\n\r\n`,
    send,
    ...extra,
  }
}

test('引擎：笛卡尔积全量执行、进度统计、结果序号与载荷值', async () => {
  const s = makeSender(() => okOutcome('a'))
  const results: any[] = []
  const progress: any[] = []
  const final = await runAttack(runOpts([['1', '2'], ['x', 'y']], { threads: 2, keywords: '' }, s.send, {
    callbacks: { onResult: (r: any) => results.push(r), onProgress: (p: any) => progress.push(p) },
    sleep: async () => { /* 无需等待 */ },
  }))
  assert.equal(final.total, 4)
  assert.equal(final.done, 4)
  assert.equal(final.success, 4)
  assert.equal(results.length, 4)
  assert.deepEqual(results.map((r) => r.values.join('/')).sort(), ['1/x', '1/y', '2/x', '2/y'])
  assert.equal(results[0].index, 1)
  assert.equal(results[3].index, 4)
  assert.ok(progress.length >= 4)
  assert.equal(progress[progress.length - 1].running, false)
})

test('引擎：线程数上限（并发不超过 threads）', async () => {
  let inFlight = 0
  let peak = 0
  const s = makeSender(async () => {
    inFlight++
    peak = Math.max(peak, inFlight)
    await new Promise((r) => setTimeout(r, 5))
    inFlight--
    return okOutcome('a')
  })
  const src = [['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']]
  await runAttack(runOpts(src, { threads: 3 }, s.send, { sleep: async () => {} }))
  assert.ok(peak <= 3, `并发峰值 ${peak} 超过线程数 3`)
  assert.equal(s.count(), 8)
})

test('引擎：网络错误按 retryCount 重试，重试前暂停可注入', async () => {
  const sleeps: number[] = []
  const s = makeSender((_req, seq) => (seq <= 2 ? { ...okOutcome(''), ok: false, error: 'ECONNRESET' } : okOutcome('done')))
  const results: any[] = []
  const final = await runAttack(runOpts([['a'], ['b']], { threads: 1, retryCount: 2, retryPauseMs: 50 }, s.send, {
    callbacks: { onResult: (r: any) => results.push(r) },
    sleep: async (ms: number) => { sleeps.push(ms) },
  }))
  assert.equal(s.count(), 3)
  assert.equal(final.done, 1)
  assert.equal(final.success, 1)
  assert.equal(results[0].retries, 2)
  assert.deepEqual(sleeps, [50, 50])
})

test('负载均衡重试：网络重试次数为 0 时仍至少重试 1 次（2026-10-05 联调修复）', async () => {
  // 由来：负载均衡（命中状态码/响应字符）与"网络错误重试次数"共用一个预算，而后者默认 0 ——
  // 于是"配了 500 就重试却一次也不重试"，界面上功能像坏的（在线联调连续两条用例静默失效才发现）。
  assert.equal(balanceRetryLimit(0), 1, '默认 0 时至少给 1 次')
  assert.equal(balanceRetryLimit(5), 5, '用户设得更大时跟随用户')
  assert.equal(balanceRetryLimit(-3), 1, '非法值也至少有 1 次')

  let n = 0
  const s = makeSender(() => { n++; return n === 1 ? okOutcome('blocked', 500) : okOutcome('ok', 200) })
  const r: any[] = []
  const fin = await runAttack(runOpts([['a']], { threads: 1, retryCount: 0, retryStatusCodes: '500' }, s.send, {
    callbacks: { onResult: (x: any) => r.push(x) }, sleep: async () => {},
  }))
  assert.equal(s.count(), 2, '应真实补发一次（retryCount=0 也要）')
  assert.equal(r[0].retries, 1)
  assert.equal(r[0].statusCode, 200)
  assert.equal(r[0].retryMatched, true)
  assert.equal(fin.done, 1)

  // 响应字符命中同样受益
  let m = 0
  const s2 = makeSender(() => { m++; return m === 1 ? okOutcome('please retry', 200) : okOutcome('ok', 200) })
  const r2: any[] = []
  await runAttack(runOpts([['a']], { threads: 1, retryCount: 0, retryBodyKeywords: 'please retry' }, s2.send, {
    callbacks: { onResult: (x: any) => r2.push(x) }, sleep: async () => {},
  }))
  assert.equal(r2[0].retries, 1)
  assert.equal(r2[0].statusCode, 200)
})

test('引擎：重试次数用尽后记为失败', async () => {
  const s = makeSender(() => ({ ...okOutcome(''), ok: false, error: 'timeout' }))
  const final = await runAttack(runOpts([['a'], ['b']], { threads: 1, retryCount: 1, retryPauseMs: 0 }, s.send, { sleep: async () => {} }))
  assert.equal(s.count(), 2)
  assert.equal(final.failed, 1)
  assert.equal(final.success, 0)
})

test('引擎：负载均衡设置——状态码命中与响应字符命中都会重新请求', async () => {
  let n = 0
  const s = makeSender(() => {
    n++
    return n === 1 ? okOutcome('blocked', 500) : okOutcome('ok', 200)
  })
  const r1: any[] = []
  const f1 = await runAttack(runOpts([['a'], ['b']], { threads: 1, retryCount: 1, retryStatusCodes: '500|502' }, s.send, {
    callbacks: { onResult: (r: any) => r1.push(r) }, sleep: async () => {},
  }))
  assert.equal(s.count(), 2)
  assert.equal(r1[0].retries, 1)
  assert.equal(r1[0].statusCode, 200)
  assert.equal(f1.done, 1)

  let m = 0
  const s2 = makeSender(() => {
    m++
    return m === 1 ? okOutcome('please retry', 200) : okOutcome('ok', 200)
  })
  const r2: any[] = []
  await runAttack(runOpts([['a'], ['b']], { threads: 1, retryCount: 1, retryBodyKeywords: 'please retry|nope' }, s2.send, {
    callbacks: { onResult: (r: any) => r2.push(r) }, sleep: async () => {},
  }))
  assert.equal(r2[0].retries, 1)
  assert.equal(r2[0].retryMatched, true)
})

test('引擎：自动重定向——默认不跟随；开启后跟随到 200 并记录链路', async () => {
  const redirect: SendOutcome = {
    ok: true, statusCode: 302, statusLine: 'HTTP/1.1 302 Found', rawHeaders: 'Location: /login\r\n',
    bodyText: '', responseText: 'HTTP/1.1 302 Found\r\nLocation: /login\r\n\r\n', location: '/login',
  }
  const s1 = makeSender(() => redirect)
  const r1: any[] = []
  await runAttack(runOpts([['a'], ['b']], { threads: 1, followRedirect: false }, s1.send, {
    callbacks: { onResult: (r: any) => r1.push(r) }, sleep: async () => {},
  }))
  assert.equal(s1.count(), 1)
  assert.equal(r1[0].statusCode, 302)

  let k = 0
  const s2 = makeSender(() => (++k === 1 ? redirect : okOutcome('final')))
  const r2: any[] = []
  const f2 = await runAttack(runOpts([['a'], ['b']], { threads: 1, followRedirect: true }, s2.send, {
    callbacks: { onResult: (r: any) => r2.push(r) }, sleep: async () => {},
  }))
  assert.equal(s2.count(), 2)
  assert.equal(f2.done, 1)
  assert.equal(r2[0].statusCode, 200)
  assert.deepEqual(r2[0].redirectChain, ['/login'])
  // 第二次请求用的是"跟随重定向"的报文（绝对 URL）
  assert.ok(s2.calls[1].requestText.includes('/login'))
  assert.equal(s2.calls[1].redirects, 1)
})

test('引擎：关键字命中计入 hits 并随结果返回', async () => {
  const s = makeSender(() => okOutcome('flag{found}'))
  const results: any[] = []
  const final = await runAttack(runOpts([['a'], ['b']], { threads: 1, keywords: 'flag{found}\nmissing\n' }, s.send, {
    callbacks: { onResult: (r: any) => results.push(r) }, sleep: async () => {},
  }))
  assert.deepEqual(results[0].matchedKeywords, ['flag{found}'])
  assert.equal(final.hits, 1)
})

test('引擎：shouldStop 能提前停止（不再发起新请求）', async () => {
  let n = 0
  const s = makeSender(() => okOutcome('a'))
  const final = await runAttack(runOpts([['a', 'b', 'c', 'd']], { threads: 1, delayMs: 0 }, s.send, {
    shouldStop: () => n >= 2,
    callbacks: { onResult: () => { n++ } },
    sleep: async () => {},
  }))
  assert.ok(final.done <= 2, `停止后仍执行了 ${final.done} 条`)
  assert.equal(final.running, false)
})

test('引擎：每次请求延时按 delayMs 生效', async () => {
  const sleeps: number[] = []
  const s = makeSender(() => okOutcome('a'))
  await runAttack(runOpts([['a', 'b', 'c']], { threads: 1, delayMs: 120 }, s.send, {
    sleep: async (ms: number) => { sleeps.push(ms) },
  }))
  assert.deepEqual(sleeps, [120, 120, 120])
})

test('locationOf / absoluteLocation：重定向地址解析', () => {
  assert.equal(locationOf('HTTP/1.1 302 Found\r\nLocation: /a\r\n\r\n', ''), '/a')
  assert.equal(locationOf('', 'Location: http://x/y\r\n'), 'http://x/y')
  assert.equal(absoluteLocation('/login', 'h.test:8080', false, '/a/b'), 'http://h.test:8080/login')
  assert.equal(absoluteLocation('../x', 'h.test', true, '/a/b'), 'https://h.test/a/../x')
  assert.equal(absoluteLocation('//cdn/x', 'h.test', true, '/'), 'https://cdn/x')
  assert.equal(absoluteLocation('http://o/p', 'h.test', false, '/'), 'http://o/p')
})

test('splitByMatches：命中区间合并与分段', () => {
  assert.deepEqual(splitByMatches('aXbXc', ['X'], false), [
    { text: 'a', hit: false }, { text: 'X', hit: true },
    { text: 'b', hit: false }, { text: 'X', hit: true },
    { text: 'c', hit: false },
  ])
  assert.deepEqual(splitByMatches('abc', [], false), [{ text: 'abc', hit: false }])
  assert.deepEqual(splitByMatches('a1b2', ['\\d'], true).filter((s) => s.hit).map((s) => s.text), ['1', '2'])
})

test('引擎：每 YIELD_EVERY 条主动让出一次宏任务（防止长跑被浏览器节流/饿死界面）', async () => {
  const sleepCalls: number[] = []
  const s = makeSender(() => okOutcome('a'))
  const src = [Array.from({ length: 200 }, (_, i) => 'p' + i)]
  await runAttack(runOpts(src, { threads: 1, delayMs: 0 }, s.send, {
    plan: buildPlan(['v1'], [200], 'clusterBomb'),
    sources: src,
    rawSources: src,
    render: (values: string[]) => 'GET /?x=' + values[0] + ' HTTP/1.1' + CRLF + 'Host: h' + CRLF + CRLF,
    sleep: async (ms: number) => { sleepCalls.push(ms) },
  }))
  // 200 条：index 为 64/128 时各让出一次（index 0 与 192 是否让出取决于取模，这里只要求 ≥2 次）
  assert.ok(sleepCalls.length >= 2, `让出次数 ${sleepCalls.length}，应至少 2 次`)
  assert.ok(sleepCalls.every((ms) => ms === 0), '让出应为 sleep(0)（宏任务，不是定时等待）')
})

test('buildPlan：组合上限可配置（千万级结果规模需要），默认仍是 MAX_ATTACK_TOTAL', () => {
  // 默认口径：超过 50 万拒绝
  assert.equal(buildPlan(['a', 'b'], [1000, 1000], 'clusterBomb').error, 'tooLarge')
  // 界面把"结果保留上限"传进来后可放行到千万级
  const big = buildPlan(['a', 'b'], [3000, 3000], 'clusterBomb', 10_000_000)
  assert.equal(big.error, '')
  assert.equal(big.total, 9_000_000)
  // 仍要拦住超过上限的
  assert.equal(buildPlan(['a', 'b'], [4000, 4000], 'clusterBomb', 10_000_000).error, 'tooLarge')
  // 上限非法（0/NaN）时退回默认
  assert.equal(buildPlan(['a', 'b'], [1000, 1000], 'clusterBomb', 0).error, 'tooLarge')
})

test('引擎：暂停时不取新组合，恢复后从当前进度继续（不重跑已完成）', async () => {
  const started: number[] = []
  let pause = false
  let n = 0
  const s = makeSender((_req, seq) => { n = seq; return okOutcome('a') })
  const src = [Array.from({ length: 40 }, (_, i) => 'p' + i)]
  // 收到第 5 条后暂停：此后不应再有新请求进来
  const final = await runAttack(runOpts(src, { threads: 1, delayMs: 0 }, s.send, {
    plan: buildPlan(['v1'], [40], 'clusterBomb'),
    sources: src,
    rawSources: src,
    render: (values: string[]) => 'GET /?x=' + values[0] + CRLF + 'Host: h' + CRLF + CRLF,
    shouldPause: () => pause,
    callbacks: {
      onResult: (r: any) => {
        started.push(r.index)
        if (r.index === 5) pause = true          // 第 5 条完成后进入暂停
        if (r.index === 5) setTimeout(() => { pause = false }, 260)   // 260ms 后自动恢复
      },
    },
    sleep: (ms: number) => new Promise((r) => setTimeout(r, ms)),
  }))
  assert.equal(final.done, 40, '恢复后应把剩余组合跑完')
  assert.deepEqual(started.slice(0, 5), [1, 2, 3, 4, 5])
  assert.equal(started.length, 40, '每条只跑一次（不重跑已完成的组合）')
})

test('暂停期间不发起新请求（计数在暂停窗口内不增长）', async () => {
  let pause = false
  const s = makeSender(() => okOutcome('a'))
  const src = [Array.from({ length: 30 }, (_, i) => 'p' + i)]
  let snapshots: number[] = []
  const sleepImpl = async (ms: number) => {
    if (pause) snapshots.push(s.count())   // 暂停循环里的每次 sleep 都记一次请求数
    await new Promise((r) => setTimeout(r, ms))
  }
  const final = await runAttack(runOpts(src, { threads: 1 }, s.send, {
    plan: buildPlan(['v1'], [30], 'clusterBomb'),
    sources: src,
    rawSources: src,
    render: (values: string[]) => 'GET /?x=' + values[0] + CRLF + 'Host: h' + CRLF + CRLF,
    shouldPause: () => pause,
    shouldStop: () => false,
    callbacks: {
      onResult: (r: any) => {
        if (r.index === 3) { pause = true; setTimeout(() => { pause = false }, 200) }
      },
    },
    sleep: sleepImpl,
  }))
  assert.equal(final.done, 30)
  assert.ok(snapshots.length >= 1, '暂停窗口内应至少睡过一次（说明确实进入暂停循环）')
  assert.ok(snapshots.every((v) => v === 3), `暂停期间不应有新请求，实际快照 ${JSON.stringify(snapshots)}`)
})

test('载荷条数上限：3.509 起两类统一 100 万（文本派生不再被静默截半）', () => {
  // 生成型：序列 1..200 万 → 取到 100 万上限
  assert.equal(sourceSize(S({ kind: 'sequence', seqStart: 1, seqEnd: 2000000 })), 1000000)
  // 文本派生：列表 25 万行 → 3.509 起不再截到 20 万（此前"60 万行字典"会被静默砍掉 2/3）
  const many = Array.from({ length: 250000 }, (_, i) => 'x' + i).join(LF)
  assert.equal(sourceSize(S({ kind: 'list', listText: many })), 250000)
  // 文本派生 100 万仍是硬顶（防单源把内存吃爆）
  const huge = Array.from({ length: 1000500 }, (_, i) => 'x' + i).join(LF)
  assert.equal(sourceSize(S({ kind: 'list', listText: huge })), 1000000)
  // 生成型真能生成到 100 万条（只校验长度与首尾，不打印）
  const big = generateFromSource(S({ kind: 'sequence', seqStart: 1, seqEnd: 1000000, seqStep: 1 }))
  assert.equal(big.length, 1000000)
  assert.equal(big[0], '1')
  assert.equal(big[999999], '1000000')
  // 空载荷/随机型同样享受生成型上限
  assert.equal(sourceSize(S({ kind: 'nullPayload', nullCount: 3000000 })), 1000000)
  assert.equal(sourceSize(S({ kind: 'randomDigits', randLen: 4, randCount: 3000000 })), 1000000)
})

test('处理链快路径：纯同步链与逐条 await 结果一致（百万级载荷不再逐条 await）', async () => {
  const chain = [
    { ...defaultProcessor('prefix'), arg1: 'u_' },
    { ...defaultProcessor('replace'), arg1: 'a', arg2: 'A' },
    { ...defaultProcessor('upper') },
    { ...defaultProcessor('encodeHex') },
  ]
  const values = ['alpha', 'beta', '中文', 'a-b-c', '']
  for (const v of values) {
    const sync = applyProcessorsSync(v, chain)
    const async_ = await applyProcessors(v, chain)
    assert.equal(sync, async_, `快路径与异步版不一致：${v}`)
  }
  assert.equal(canProcessSync(chain), true)
  // 含 SHA / JS 的链不能走快路径
  assert.equal(canProcessSync([...chain, defaultProcessor('hashMd5')]), false)
  assert.equal(canProcessSync([defaultProcessor('js')]), false)
  assert.equal(applyProcessorsSync('x', [defaultProcessor('hashMd5')]), null, '异步链应返回 null 让调用方回退')
  // 空链：原样
  assert.equal(applyProcessorsSync('x', []), 'x')
})

// ───────────────────────── 步骤链：提取辅助（3.506） ─────────────────────────

test('responsePartsOf / extractFromResponse：三来源提取与节点侧同口径', () => {
  const resp = [
    'HTTP/1.1 302 Found',
    'Set-Cookie: PHPSESSID=abc123; Path=/',
    'Location: /home',
    '',
    'login ok',
  ].join(CRLF)
  const parts = responsePartsOf(resp)
  assert.equal(parts.statusLine, 'HTTP/1.1 302 Found')
  assert.ok(parts.headers.includes('PHPSESSID=abc123'))
  assert.equal(parts.body, 'login ok')

  // headers 提取（Set-Cookie 值）
  assert.equal(
    extractFromResponse(parts, { from: 'headers', regex: 'PHPSESSID=([^;]+)', group: 1 }),
    'abc123',
  )
  // body 提取
  assert.equal(extractFromResponse(parts, { from: 'body', regex: 'login', group: 0 }), 'login')
  // status 提取（完整状态行）
  assert.equal(extractFromResponse(parts, { from: 'status', regex: '302', group: 0 }), '302')
  // 空正则 = 整个来源
  assert.equal(extractFromResponse(parts, { from: 'body', regex: '', group: 1 }), 'login ok')
  // 非法正则 = 空
  assert.equal(extractFromResponse(parts, { from: 'body', regex: '([a-z', group: 1 }), '')
  // 未命中 = 空
  assert.equal(extractFromResponse(parts, { from: 'body', regex: 'no-such', group: 0 }), '')
  // 字符类转义（\d \w）作为运行时字符串传入必须等价于字面量正则
  const bs = String.fromCharCode(92)
  assert.equal(extractFromResponse(parts, { from: 'status', regex: bs + 'd{3}', group: 0 }), '302')
  assert.equal(extractFromResponse(parts, { from: 'body', regex: bs + 'w+', group: 0 }), 'login')
})

test('buildAnchorRegex：选中即提取的上下文锚定', () => {
  const resp = [
    'HTTP/1.1 200 OK',
    'Set-Cookie: PHPSESSID=abc123xyz; Path=/',
    '',
    'hello',
  ].join(CRLF)
  const hay = resp
  const at = hay.indexOf('abc123xyz')
  const built = buildAnchorRegex(hay, at, at + 'abc123xyz'.length)
  assert.ok(built.regex.includes('PHPSESSID='), '左锚应含键名: ' + built.regex)
  assert.ok(built.suffix.includes(';'), '右锚应含分号: ' + built.regex)
  // 生成的正则当场能提出原值
  const parts = responsePartsOf(resp)
  const pv = previewExtract(parts, { from: 'headers', regex: built.regex, group: built.group })
  assert.ok(pv.ok)
  assert.equal(pv.value, 'abc123xyz')

  // 选中段两侧贴引号：引号归锚点，不进捕获组
  const body = '"token":"tok-77"'
  const b2 = buildAnchorRegex(body, body.indexOf('tok-77'), body.indexOf('tok-77') + 6)
  const pv2 = previewExtract(
    responsePartsOf('HTTP/1.1 200 OK' + CRLF + CRLF + body),
    { from: 'body', regex: b2.regex, group: b2.group },
  )
  assert.ok(pv2.ok && pv2.value === 'tok-77', '引号场景应提出 tok-77: ' + b2.regex)

  // 空选区 → 空正则
  assert.equal(buildAnchorRegex(hay, 3, 3).regex, '')
})

test('函数式 token：parseFnToken / tokenNames / renderTemplate / 还原 / 改名（3.531）', () => {
  // base.fn(args) 拆分：fn 在 FN_KINDS 表内才算函数式
  assert.deepEqual(parseFnToken('S1.v1.int(2,100,1,0)'), { base: 'S1.v1', fn: 'int', args: '2,100,1,0', pipes: [] })
  assert.equal(parseFnToken('S1.v1.unknownFn(2)'), null, '未知 fn 整串当普通名')
  assert.equal(parseFnToken('S1.v1'), null, '无函数部分 = 普通名')
  assert.equal(parseFnToken('S1.a.int.int(1,9,1,0)')!.base, 'S1.a.int', '贪婪取最后一个合法 fn 段')
  // 3.532 多层处理管道段：>> 拆段，fn 参数里的 | 不受影响
  assert.deepEqual(parseFnToken('S1.v1.list(a|b|c)>>pre(x_)>>md5()'), {
    base: 'S1.v1', fn: 'list', args: 'a|b|c', pipes: ['pre(x_)', 'md5()'],
  })
  assert.deepEqual(parseFnToken('S1.v1.int(2,100,1,0)'), { base: 'S1.v1', fn: 'int', args: '2,100,1,0', pipes: [] })

  // tokenNames / parseTokens：函数式 token 的变量键 = base（管道段不算键的一部分）
  const tpl = 'GET /?id=§S1.v1.int(2,100,1,0)>>md5()§&x=§S1.v2§ HTTP/1.1'
  assert.deepEqual(tokenNames(tpl), ['S1.v1', 'S1.v2'])

  // renderTemplate：按 base 取值，函数与管道部分原样消失（替换为载荷值）
  assert.equal(renderTemplate('user=§S1.v1.int(2,100,1,0)>>md5()§', { 'S1.v1': '42' }).text, 'user=42')

  // 还原：函数式 token 整体回填 base 去前缀的名字（含管道段）
  assert.equal(unwrapToken('id=§S1.v1.int(2,100,1,0)>>md5()§&x=1', 'S1.v1'), 'id=v1&x=1')
  assert.equal(unwrapTokens('id=§S1.v1.int(2,100,1,0)§'), 'id=v1')

  // 改名：保留函数与管道部分
  assert.equal(
    renameTokenInTemplate('id=§S1.old.int(2,100,1,0)>>pre(x)§', 'S1.old', 'S1.new'),
    'id=§S1.new.int(2,100,1,0)>>pre(x)§',
  )
  assert.equal(renameTokenInTemplate('id=§S1.old§', 'S1.old', 'S1.new'), 'id=§S1.new§', '普通 token 改名不受影响')
})

test('函数式 token：fnArgsToSource / sourceToFnArgs 双向编解码（3.531）', () => {
  // 用户示例：数字序列 int(开始2,结束100,步长1,补零0)
  const s1 = fnArgsToSource('int', '2,100,1,0', 'P9')
  assert.ok(s1)
  assert.equal(s1!.kind, 'sequence')
  assert.equal(sourceToFnArgs(s1!), '2,100,1,0')

  // letters：大小写枚举参数（第三段 mixed = ②里的大写/小写开关）
  const s2 = fnArgsToSource('letters', '8,50,upper', 'P9')!
  assert.equal(s2.kind, 'randomLetters')
  assert.equal(s2.letterCase, 'upper')
  assert.equal(sourceToFnArgs(s2), '8,50,upper')

  // list：| 分隔 → listText 行；反向再编回
  const s3 = fnArgsToSource('list', 'admin|root|guest', 'P9')!
  assert.equal(s3.listText, 'admin\nroot\nguest')
  assert.equal(sourceToFnArgs(s3), 'admin|root|guest')

  // uuid：空参数
  const s4 = fnArgsToSource('uuid', '', 'P9')!
  assert.equal(s4.kind, 'randomUuid')
  assert.equal(sourceToFnArgs(s4), '')

  // brute：字符集含自由文本 → | 分隔
  const s5 = fnArgsToSource('brute', '0123456789|1|3', 'P9')!
  assert.equal(s5.charset, '0123456789')
  assert.deepEqual([s5.bruteMinLen, s5.bruteMaxLen], [1, 3])

  // dnslog（3.534）：模板,数量
  const s7 = fnArgsToSource('dnslog', 'AAAAA*.dns.example.com,50', 'P9')!
  assert.equal(s7.kind, 'dnslog')
  assert.equal(s7.dnslogDomain, 'AAAAA*.dns.example.com')
  assert.equal(s7.randCount, 50)
  assert.equal(sourceToFnArgs(s7), 'AAAAA*.dns.example.com,50')

  // 非法 fn → null；非法数字回退默认（容忍手输）
  assert.equal(fnArgsToSource('nope', '1', 'P9'), null)
  const s6 = fnArgsToSource('int', 'x,y', 'P9')!
  assert.deepEqual([s6.seqStart, s6.seqEnd], [1, 100])

  // DNSLog 生成（3.534）：* 替换为随机字母数字（排除易混淆字符），数量正确
  const dl = fnArgsToSource('dnslog', 'AAAAA*.dns.example.com,20', 'P9')!
  const domains = generateFromSource(dl, defaultRng())
  assert.equal(domains.length, 20)
  for (const d of domains) {
    assert.match(d, /^AAAAA[a-hjkmnp-z2-9]\.dns\.example\.com$/, '通配应替换为单字符且字符集排除易混淆: ' + d)
  }
  // 无通配符模板：整批同值只算 1 条
  const dl2 = fnArgsToSource('dnslog', 'fixed.dns.example.com,20', 'P9')!
  assert.equal(generateFromSource(dl2, defaultRng()).length, 1)

  // 重复字符串（3.535）：文本 × 次数拼接成一条载荷
  const rs = fnArgsToSource('repeat', 'abc,3', 'P9')!
  assert.equal(rs.kind, 'repeatStr')
  assert.equal(sourceToFnArgs(rs), 'abc,3')
  assert.deepEqual(generateFromSource(rs, defaultRng()), ['abcabcabc'])
  assert.equal(sourceSize(rs), 1)

  // 时间戳（3.535）：起始 + 步长秒 + 数量，字符串输出
  const ts = fnArgsToSource('ts', '2026-01-01 00:00:00,90,3', 'P9')!
  assert.equal(ts.kind, 'timestamp')
  assert.equal(sourceToFnArgs(ts), '2026-01-01 00:00:00,90,3,str')
  assert.deepEqual(
    generateFromSource(ts, defaultRng()),
    ['2026-01-01 00:00:00', '2026-01-01 00:01:30', '2026-01-01 00:03:00'],
  )
  // epoch 输出（秒）：时区无关断言 —— 两条相差步长 10 秒
  const tsEpoch = fnArgsToSource('ts', '1970-01-01 00:00:10,10,2', 'P9')!
  tsEpoch.tsFormat = 'epoch'
  const two = generateFromSource(tsEpoch, defaultRng()).map(Number)
  assert.equal(two[1] - two[0], 10)
  assert.ok(Number.isInteger(two[0]))
  // 非法起始 → 空载荷列表
  const tsBad = fnArgsToSource('ts', 'not-a-date,1,3', 'P9')!
  assert.deepEqual(generateFromSource(tsBad, defaultRng()), [])

  // CIDR（3.535）：展开 IPv4 网段
  const c1 = fnArgsToSource('cidr', '192.168.0.0/30', 'P9')!
  assert.equal(sourceToFnArgs(c1), '192.168.0.0/30')
  assert.deepEqual(generateFromSource(c1, defaultRng()), ['192.168.0.0', '192.168.0.1', '192.168.0.2', '192.168.0.3'])
  assert.equal(sourceSize(c1), 4)
  // 无前缀 = /32 单地址
  const c2 = fnArgsToSource('cidr', '10.0.0.5', 'P9')!
  assert.deepEqual(generateFromSource(c2, defaultRng()), ['10.0.0.5'])
  // 非法/IPv6 → 空
  assert.deepEqual(generateFromSource(fnArgsToSource('cidr', 'abc', 'P9')!, defaultRng()), [])
  assert.deepEqual(generateFromSource(fnArgsToSource('cidr', 'fe80::/64', 'P9')!, defaultRng()), [])
})

test('处理链 ⇄ 管道段：processorToPipe / pipeToProcessor 往返（3.532）', () => {
  const round = (p: ReturnType<typeof defaultProcessor>) => pipeToProcessor(processorToPipe(p)!)
  // 前缀/后缀/大小写
  const pre = defaultProcessor('prefix'); pre.arg1 = 'admin_'
  assert.equal(processorToPipe(pre), 'pre(admin_)')
  assert.deepEqual(
    [round(pre)!.kind, round(pre)!.arg1],
    ['prefix', 'admin_'],
  )
  // 字面替换：两参
  const rep = defaultProcessor('replace'); rep.arg1 = 'aaa'; rep.arg2 = 'bbb'
  assert.equal(processorToPipe(rep), 'rep(aaa,bbb)')
  assert.deepEqual([round(rep)!.kind, round(rep)!.arg1, round(rep)!.arg2], ['replace', 'aaa', 'bbb'])
  // 无参规则（编码/哈希）：md5() 形态
  const md5 = defaultProcessor('hashMd5')
  assert.equal(processorToPipe(md5), 'md5()')
  assert.equal(round(md5)!.kind, 'hashMd5')
  // 不内联：js 与 正则/忽略大小写替换 → null（只在 ②Payload 设置里配置执行）
  const js = defaultProcessor('js'); js.arg1 = 'return x'
  assert.equal(processorToPipe(js), null)
  const reRep = defaultProcessor('replace'); reRep.useRegex = true
  assert.equal(processorToPipe(reRep), null)
  // 未知记号 → null
  assert.equal(pipeToProcessor('nope(1)'), null)
  assert.equal(pipeToProcessor('garbage'), null)
})

test('buildAnchorRegex：单侧/无锚退化为贪婪捕获（懒惰无右锚时恒为空，3.528）', () => {
  // 用户实测场景：选区从 h1 的 "1" 起一直到文本尾 → 无右锚。
  // 旧版生成 `center><h([^\r\n]*?)`，懒惰组匹配 0 字符 → 提取恒空 → §$0.ex1§ 替换为空。
  const body = '<center><h1>testok</h1></center>'
  const at = body.indexOf('1>testok')
  const built = buildAnchorRegex(body, at, body.length)
  assert.equal(built.prefix, 'center><h', '左锚应与用户场景一致: ' + built.prefix)
  assert.ok(!built.regex.includes('*?'), '无右锚时捕获组不得懒惰: ' + built.regex)
  const pv = previewExtract(
    responsePartsOf('HTTP/1.1 200 OK' + CRLF + CRLF + body + CRLF),
    { from: 'body', regex: built.regex, group: built.group },
  )
  assert.ok(pv.ok && pv.value.includes('testok'), '贪婪捕获应提出选区段: ' + built.regex + ' → ' + pv.value)

  // 贴行首（无左锚）：贪婪组从行首吃到右锚
  const kv = 'foo=bar'
  const b2 = buildAnchorRegex(kv, kv.indexOf('foo'), kv.indexOf('foo') + 3)
  const pv2 = previewExtract(
    responsePartsOf('HTTP/1.1 200 OK' + CRLF + CRLF + kv),
    { from: 'body', regex: b2.regex, group: b2.group },
  )
  assert.ok(pv2.ok && pv2.value === 'foo', '无左锚贪婪应提出行首段: ' + b2.regex + ' → ' + pv2.value)

  // 双侧锚仍为懒惰（值夹在静态前后缀之间，最短匹配）
  const q = '"k":"v-9"'
  const b3 = buildAnchorRegex(q, q.indexOf('v-9'), q.indexOf('v-9') + 3)
  assert.ok(b3.regex.includes('(.*?)'), '双侧锚应保持懒惰: ' + b3.regex)
  const pv3 = previewExtract(
    responsePartsOf('HTTP/1.1 200 OK' + CRLF + CRLF + q),
    { from: 'body', regex: b3.regex, group: b3.group },
  )
  assert.ok(pv3.ok && pv3.value === 'v-9', '双侧锚应提出原值: ' + b3.regex + ' → ' + pv3.value)
})

test('cmLineMaps/rawOffsetAt/cmOffsetAt：CRLF 原文与 CodeMirror 偏移互转（3.528）', () => {
  const raw = ['HTTP/1.1 200 OK', 'Host: a.b', '', 'body=1'].join(CRLF)
  const maps = cmLineMaps(raw)
  // 行数一致（CodeMirror 把 \r\n 折叠成一个换行，行号一一对应），行首偏移差 1/行
  assert.equal(maps.rawStarts.length, maps.cmStarts.length)
  assert.equal(maps.cmStarts[1], 16)
  assert.equal(maps.rawStarts[1], 17)
  // CM(line,ch) → 原文偏移
  assert.equal(rawOffsetAt(maps, 1, 0), 17)
  assert.equal(rawOffsetAt(maps, 3, 1), raw.indexOf('body=1') + 1)
  // 原文偏移 → CM index（行内列一致，\r 被折掉）
  assert.equal(cmOffsetAt(maps, 17), maps.cmStarts[1])
  assert.equal(cmOffsetAt(maps, raw.length), maps.cmStarts[3] + (raw.length - 30))
  // 纯 LF 文本：两套偏移恒等
  const lf = 'a\nbb\nccc'
  const m2 = cmLineMaps(lf)
  for (let i = 0; i <= lf.length; i++) assert.equal(cmOffsetAt(m2, i), i)
})

test('previewExtract：命中区间与非法正则标记', () => {
  const parts = responsePartsOf('HTTP/1.1 200 OK' + CRLF + CRLF + 'id=42&name=x')
  const bs = String.fromCharCode(92)
  const pv = previewExtract(parts, { from: 'body', regex: 'id=(' + bs + 'd+)', group: 1 })
  assert.ok(pv.ok)
  assert.equal(pv.value, '42')
  assert.ok(pv.end > pv.start)
  const bad = previewExtract(parts, { from: 'body', regex: '(bad', group: 1 })
  assert.equal(bad.ok, false)
  assert.equal(bad.invalid, true)
})

test('chainEnabled / 默认步骤与提取器', () => {
  assert.equal(chainEnabled([]), false)
  assert.equal(chainEnabled([defaultStep('s1')]), false, '单个空步骤不启用链式')
  assert.equal(chainEnabled([defaultStep('s1'), defaultStep('s2')]), true)
  const withEx = defaultStep('s1')
  withEx.extractors.push(defaultExtractor('e1', 'tok'))
  assert.equal(chainEnabled([withEx]), true)
  const onceStep = defaultStep('s1')
  onceStep.once = true
  assert.equal(chainEnabled([onceStep]), true)
})

test('isChainRefName / 提取变量引用 token（$步号.名字，步号 0 起）不算载荷变量', () => {
  assert.equal(isChainRefName('$0.token'), true, '第 1 步提取的变量引用')
  assert.equal(isChainRefName('$1.token'), true, '第 2 步提取的变量引用（界面步骤 2 = $1）')
  assert.equal(isChainRefName('$12.ab-c'), true, '多步号/含连字符变量名')
  assert.equal(isChainRefName('token'), false, '普通载荷变量')
  assert.equal(isChainRefName('$token'), false, '$ 开头但无步号.名结构 = 普通载荷变量')
  assert.equal(isChainRefName('$1'), false, '只有步号没有 .名字')
  assert.equal(isChainRefName('x$1.a'), false, '$ 不在开头')
})

test('applyWireItems：Steps 摘要落库 + stepAbort 标志', () => {
  const st = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const n = applyWireItems(st, [
    {
      Idx: 0, Vals: [0], Status: 200, Length: 20, TimeMs: 12, Retries: 0,
      Flags: 16, Hits: [0], BaseID: -1, Full: 'HTTP/1.1 200 OK' + CRLF + CRLF + 'hi',
      Steps: [
        { Status: 302, Length: 9, TimeMs: 5, Err: '' },
        { Status: 200, Length: 11, TimeMs: 7, Err: '' },
      ],
    },
  ])
  assert.equal(n, 1)
  assert.equal(st.length, 1)
  assert.equal(st.stepsOf(0).length, 2)
  assert.equal(st.stepsOf(0)[0].status, 302)
  assert.equal(st.stepsOf(0)[1].status, 200)
  assert.equal(st.flagsOf(0) & ROW_FLAG_STEP_ABORT, ROW_FLAG_STEP_ABORT, 'bit4 = 步骤链中止')
  assert.equal(st.flagsOf(0) & ROW_FLAG_ERROR, 0, '中止行不是失败行')
})

test('payloadlessTemplate / similarityToBase：相似度列口径（3.507）', () => {
  // 模板抹空所有 §变量§ = "不带任何 payload 的请求"
  assert.equal(payloadlessTemplate('GET /a?u=§user§&p=§pass§ HTTP/1.1'), 'GET /a?u=&p= HTTP/1.1')
  assert.equal(payloadlessTemplate('no tokens here'), 'no tokens here')
  assert.equal(payloadlessTemplate('half §bad'), 'half §bad', '写坏的半个 token 不动')

  // 全同 = 100；一方为空 = 0；中段替换（模板+值）= 前后缀保留率
  assert.equal(similarityToBase('abcdef', 'abcdef'), 100)
  assert.equal(similarityToBase('abcdef', ''), 0)
  assert.equal(similarityToBase('', ''), 100)
  // base: GET /a?u= HTTP/1.1 (18) vs req: GET /a?u=admin HTTP/1.1 (23)：差异只有中段 admin
  const base = 'GET /a?u= HTTP/1.1'
  const req = 'GET /a?u=admin HTTP/1.1'
  assert.equal(similarityToBase(base, req), Math.round(((9 + 9) / 23) * 100))
  // 完全不同 = 0
  assert.equal(similarityToBase('aaaa', 'bbbb'), 0)
  // 载荷越长相似度越低（单调性）
  const short = similarityToBase(base, 'GET /a?u=a HTTP/1.1')
  const long = similarityToBase(base, 'GET /a?u=aaaaaaaaaa HTTP/1.1')
  assert.ok(short > long, '载荷越长相似度应越低')
})


test('关键字匹配域（2026-10-30）：状态行 / 协议头区 / 响应体', () => {
  const resp = 'HTTP/1.1 403 Forbidden\r\nServer: Secret-Edge\r\nX-Err: DENIED\r\n\r\nwelcome to body'

  // target=status：只在状态行找（协议头/响应体里出现同样文本不算）
  assert.deepEqual(matchKeywordItems(resp, [
    { text: '403', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false, markSuccess: false, target: 'status' } as any,
  ]), ['403'])
  assert.deepEqual(matchKeywordItems(resp, [
    { text: 'DENIED', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false, markSuccess: false, target: 'status' } as any,
  ]), [])

  // target=headers：协议头区（含状态行，不含响应体）
  assert.deepEqual(matchKeywordItems(resp, [
    { text: 'Secret-Edge', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false, markSuccess: false, target: 'headers' } as any,
  ]), ['Secret-Edge'])
  assert.deepEqual(matchKeywordItems(resp, [
    { text: 'welcome', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false, markSuccess: false, target: 'headers' } as any,
  ]), [])

  // target=''（缺省）：响应体口径不变（excludeHeaders=true 只在 body 找）
  assert.deepEqual(matchKeywordItems(resp, [
    { text: 'welcome', enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false, markSuccess: false, target: '' } as any,
  ]), ['welcome'])
  assert.deepEqual(matchKeywordItems(resp, [
    { text: 'welcome', enabled: true, useRegex: false, excludeHeaders: false, caseInsensitive: false, markSuccess: false, target: '' } as any,
  ]), ['welcome'])
  // 旧数据没有 target 字段 → 等价 ''（旧配置兼容）
  assert.deepEqual(matchKeywordItems(resp, [
    { text: 'welcome', enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false } as any,
  ]), ['welcome'])
})

test('previewSplitPayloads：按分隔符拆分模式的分列预览（先拆分再走处理链，与发包口径一致）', async () => {
  const src = defaultSource('file', 'P1_split')
  src.fileText = 'admin:123456\r\nroot:pass:extra\r\nonlyuser'
  src.process = [Object.assign(defaultProcessor('prefix'), { arg1: 'u_' })]
  const r = await previewSplitPayloads(src, 2, ':', 5)
  assert.equal(r.error, '')
  // 第 1 列 → 第 1 个变量：每段都加了前缀（先处理再拆会得到 u_admin / pass 这种错位结果）
  assert.deepEqual(r.final[0], ['u_admin', 'u_root', 'u_onlyuser'])
  // 第 2 列 → 第 2 个变量：口令含分隔符时最后一段吃掉剩余；段数不足补空串
  assert.deepEqual(r.final[1], ['u_123456', 'u_pass:extra', 'u_'])
  // 原始列不带处理结果
  assert.deepEqual(r.cols[1], ['123456', 'pass:extra', ''])
  // limit 只截预览条数
  const one = await previewSplitPayloads(src, 2, ':', 1)
  assert.equal(one.final[0].length, 1)
})
