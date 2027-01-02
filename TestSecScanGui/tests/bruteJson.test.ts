/**
 * 爆破列表「JSON 转义」单测（2026-10-08，用户需求）
 *
 * 用户原话："在变量下拉框的后方添加一个好看的勾选框 格式化为 json 数据 …… 这个勾选框最好在用户
 *          选中这个变量的时候自动识别这个变量是否在 json 数据里面 …… 这个勾选框是绑定每个变量的"。
 *
 * 覆盖两部分：
 *   ① `bruteForce/bruteJson.ts` 的**纯函数**：转义口径、报文取体、JSON 体判据、
 *      "变量 token 是否落在 JSON 字符串内"的引号奇偶判据；
 *   ② 接线（源码断言）：转义那一刻确实在**处理链之后**、且两条发送路径**共用同一批 final 载荷**
 *      （否则节点协议要跟着改，风险面完全不同）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteJson.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  jsonEscapeValue, requestBodyOf, bodyLooksJson, varInJsonString, varInJsonAny,
} from '../src/components/js/utils/bruteForce/bruteJson.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

/** 构造一条 JSON 体报文（CRLF，与界面里编辑/发送的形态一致） */
const jsonPacket = (body: string) =>
  'POST /api/login HTTP/1.1\r\nHost: example.com\r\nContent-Type: application/json\r\n\r\n' + body

// ───────────────────────── ① jsonEscapeValue ─────────────────────────

test('jsonEscapeValue 与 JSON.stringify(v).slice(1,-1) 逐字符等价（交叉校验口径）', () => {
  const cases = [
    'admin',
    'pa"ss',              // 用户报的原始场景：字典里的引号
    'pa\\ss',
    'a"b\\c',
    'line1\nline2',
    'tab\there',
    'cr\r',
    'bell\x07',
    '中文"引号"',
    '<script>&amp;</script>',
    '\\"',
    'quote"end\\',
    '',
    'a/b',
    '\u0000\u001f',
    '😀"em"',
    '\ud800',             // 孤立高代理
    'x\udfffy',           // 孤立低代理
  ]
  for (const v of cases) {
    assert.equal(
      jsonEscapeValue(v),
      JSON.stringify(v).slice(1, -1),
      '与 JSON.stringify 口径不一致: ' + JSON.stringify(v),
    )
  }
})

test('转义后可直接放进 JSON 字符串字面量（parse 回来 === 原值）', () => {
  for (const v of ['a"b', 'a\\b', '一\n二', '\u0007', 'x\ud800y']) {
    const literal = '"' + jsonEscapeValue(v) + '"'
    assert.equal(JSON.parse(literal), v, '回环失败: ' + JSON.stringify(v))
  }
})

test('不转义 < > & /（过度转义会让载荷与字典/对端匹配不上；引号仍必须转义）', () => {
  assert.equal(jsonEscapeValue('<a href=/x?y=1&z=2>'), '<a href=/x?y=1&z=2>')
  assert.equal(jsonEscapeValue('</script>'), '</script>')
  // 对照：引号是一定要转义的（上面第 1 条已逐字符校验），这里只强调"不多转义"
  assert.equal(jsonEscapeValue('a"b'), 'a\\"b')
})

test('非字符串入参不炸（null/undefined 走空串）', () => {
  assert.equal(jsonEscapeValue(null as unknown as string), '')
  assert.equal(jsonEscapeValue(undefined as unknown as string), '')
})

// ───────────────────────── ② 取体 / 判 JSON 体 ─────────────────────────

test('requestBodyOf：首个空行之后；无空行/空串返回空串；CRLF 与 LF 同口径', () => {
  assert.equal(requestBodyOf('POST / HTTP/1.1\r\nHost: a\r\n\r\n{"a":1}'), '{"a":1}')
  assert.equal(requestBodyOf('POST / HTTP/1.1\nHost: a\n\n{"a":1}'), '{"a":1}')
  assert.equal(requestBodyOf('GET / HTTP/1.1\r\nHost: a'), '')
  assert.equal(requestBodyOf(''), '')
})

test('bodyLooksJson：首个非空白字符是 { 或 [', () => {
  assert.equal(bodyLooksJson('{"a":1}'), true)
  assert.equal(bodyLooksJson('  \n [1,2]'), true)
  assert.equal(bodyLooksJson('username=admin&password=1'), false)
  assert.equal(bodyLooksJson('<?xml version="1.0"?><a/>'), false)
  assert.equal(bodyLooksJson('--boundary\r\nContent-Disposition: form-data'), false)
  assert.equal(bodyLooksJson(''), false)
})

// ───────────────────────── ③ 变量是否落在 JSON 字符串内 ─────────────────────────

test('varInJsonString：token 在 JSON 值里 → true（键位置同样 true）', () => {
  assert.equal(varInJsonString(jsonPacket('{"name":"§v§"}'), 'v'), true)
  assert.equal(varInJsonString(jsonPacket('{"§v§":"x"}'), 'v'), true)      // 键位置也算"在字符串里"
  assert.equal(varInJsonString(jsonPacket('{"a":1,"§v§":"x"}'), 'v'), true)
  assert.equal(varInJsonString(jsonPacket('[{"§v§":"x"}]'), 'v'), true)
})

test('varInJsonString：token 是裸值（不在字符串里）→ false（不该转义）', () => {
  assert.equal(varInJsonString(jsonPacket('{"a":§v§}'), 'v'), false)
  assert.equal(varInJsonString(jsonPacket('[§v§,1]'), 'v'), false)
})

test('varInJsonString：token 在请求头/起始行（体才是 JSON）→ false', () => {
  const p = 'GET /x?q=§v§ HTTP/1.1\r\nHost: §v§.com\r\nContent-Type: application/json\r\n\r\n{"a":"b"}'
  assert.equal(varInJsonString(p, 'v'), false)
})

test('varInJsonString：体不是 JSON（表单/上传/XML）→ false', () => {
  const form = 'POST /login HTTP/1.1\r\nHost: a\r\n\r\nusername=§v§&password=1'
  assert.equal(varInJsonString(form, 'v'), false)
  const multipart = 'POST /up HTTP/1.1\r\nHost: a\r\n\r\n--B\r\nContent-Disposition: form-data; name="f"\r\n\r\n§v§\r\n--B--'
  assert.equal(varInJsonString(multipart, 'v'), false)
})

test('varInJsonString：token 不存在 / 变量名为空 → false', () => {
  assert.equal(varInJsonString(jsonPacket('{"a":"b"}'), 'v'), false)
  assert.equal(varInJsonString(jsonPacket('{"a":"§v§"}'), ''), false)
  assert.equal(varInJsonString('', 'v'), false)
})

test('varInJsonString：值里的 \\\\ 与 \\" 不干扰引号奇偶判定', () => {
  // 体里是 `"a\\"`（两个反斜杠 = 一个转义后的反斜杠），其后引号是**闭合**引号
  assert.equal(varInJsonString(jsonPacket('{"u":"a\\\\","p":"§v§"}'), 'v'), true)
  // 体里是 `"a\"b"`（引号被转义，不计入奇偶）
  assert.equal(varInJsonString(jsonPacket('{"u":"a\\"b","p":"§v§"}'), 'v'), true)
})

test('varInJsonString：函数式 token（§v.int(1,3)§ / 带 >> 管道）按 base 名匹配', () => {
  // 注意：`md5()` 是**处理管道段**（`>>md5()`）而不是 FN_KINDS 里的 fn，
  // 故 `v.md5()` 整体会被当成普通变量名（见 bruteTemplate.parseFnToken 的语义）——
  // 这里用真正的函数式 token 做断言。
  assert.equal(varInJsonString(jsonPacket('{"a":"§v.int(1,3)§"}'), 'v'), true)
  assert.equal(varInJsonString(jsonPacket('{"a":"§v.list(a|b)>>md5()§"}'), 'v'), true)
  assert.equal(varInJsonString(jsonPacket('{"a":"§w.int(1,3)§"}'), 'v'), false)
})

test('varInJsonAny：任一步骤命中即为真（多步任务里只有判定步是 JSON 体）', () => {
  const form = 'POST /a HTTP/1.1\r\nHost: a\r\n\r\nuser=§v§'
  const json = jsonPacket('{"u":"§v§"}')
  assert.equal(varInJsonAny([form], 'v'), false)
  assert.equal(varInJsonAny([form, json], 'v'), true)
  assert.equal(varInJsonAny([], 'v'), false)
})

// ───────────────────────── ④ 接线（源码断言） ─────────────────────────

test('接线：转义在「处理链之后」，且共享字典与逐变量两条分支都做了', () => {
  const mod = read('../src/components/BruteForceModule.vue')
  // 逐变量分支：applyProcessors → 立刻转义（中间只允许注释）
  assert.match(
    mod,
    /const done = await applyProcessors\(parts\[i\], src\.process\)[\s\S]{0,160}?jsonEscapeOf\(names\[i\]\) \? jsonEscapeValue\(done\) : done/,
    '共享字典分支必须"处理链之后立刻转义"',
  )
  // 逐变量列表分支：处理完（catch 块之后）统一 map 转义
  assert.match(
    mod,
    /if \(jsonEscapeOf\(name\)\) processed = processed\.map\(\(v\) => jsonEscapeValue\(v\)\)[\s\S]{0,120}?raw\.push\(list\)[\s\S]{0,80}?final\.push\(processed\)/,
    '逐变量分支必须在 push 到 raw/final 之前转义（两条发送路径都只消费 final）',
  )
  // 这两处都发生在 raw/final 落定之前 → 节点与本机直发无需各自处理（协议零改动）
  assert.ok(!/jsonEscapeValue/.test(read('../src/components/js/utils/bruteForce/bruteEngine.ts')),
    '转义不得下沉到引擎/协议层（否则节点侧要跟着改）')
  assert.ok(!/jsonEscapeValue/.test(read('../src/components/js/utils/bruteForce/bruteChain.ts')),
    '转义不得下沉到链式层')
})

test('接线：标记按**变量**存放（不是按载荷源），自动识别有"手动豁免"集合', () => {
  const mod = read('../src/components/BruteForceModule.vue')
  assert.match(mod, /const jsonVars = reactive<Record<string, boolean>>\(\{\}\)/, 'jsonVars 以变量名为键')
  assert.match(mod, /const jsonManual = reactive\(new Set<string>\(\)\)/,
    'jsonManual 必须是 reactive(new Set)，否则 jsonAutoNames 这个 computed 感知不到手动切换')
  assert.match(mod, /function jsonEscapeOf\(name: string\)[\s\S]{0,80}?jsonVars\[name\] === true/,
    'jsonEscapeOf 按变量名取值')
  // 自动识别只写"用户没手动动过"的变量
  assert.match(mod, /if \(jsonManual\.has\(name\)\) continue/, 'refreshJsonEscape 必须跳过手动改过的变量')
  assert.match(mod, /function setJsonEscape\(name: string, on: boolean\)[\s\S]{0,120}?jsonManual\.add\(name\)/,
    'setJsonEscape 必须把该变量登记进手动集合')
  // 改名要带着标记一起走；变量消失要清理
  assert.match(mod, /if \(jsonVars\[oldName\] !== undefined\)/, 'renameVariable 必须搬运 jsonVars')
  assert.match(mod, /if \(jsonManual\.has\(oldName\)\) \{ jsonManual\.delete\(oldName\); jsonManual\.add\(clean\) \}/,
    'renameVariable 必须搬运 jsonManual')
  assert.match(mod, /for \(const key of Object\.keys\(jsonVars\)\)/, 'syncBindings 必须清理消失变量的标记')
})

test('接线：下拉框旁边的开关绑定当前变量；预览面板显示转义后的值', () => {
  const payload = read('../src/components/subcomponent/BruteForce/BrutePayloadTab.vue')
  const mod = read('../src/components/BruteForceModule.vue')
  // 开关位置：紧跟在变量 <select> 之后（用户指定的位置）
  const at = payload.indexOf('class="bfs-select"')
  const sw = payload.indexOf("$t('Brute.Payload.JsonEscape')")
  assert.ok(at > 0 && sw > at, '开关必须排在变量下拉框之后')
  // 2027-01-02 更新字面：activeVar 现在是本组件的 ref（仍由父模块的 activeVar 驱动），取值用 .value
  assert.match(payload, /const jsonEscapeOn = computed\(\(\) => !!props\.jsonVars\[(?:props\.activeVar|activeVar\.value)\]\)/,
    '开关取值必须绑定当前变量')
  assert.match(payload, /emit\('set-json-escape', activeVar,/, '开关改动必须回传变量名')
  // 「处理后」预览要显示**转义后**的值（所见即所发）
  assert.match(payload, /const previewFinal = computed\([\s\S]{0,260}?jsonEscapeOn\.value \? p\.final\.map\(\(v\) => jsonEscapeValue\(v\)\) : p\.final/,
    '预览必须用转义后的值')
  assert.match(payload, /v-for="\(v, i\) in previewFinal"/, '预览模板必须渲染 previewFinal')
  // 父模块把两个 prop 传下去
  assert.match(mod, /:json-vars="jsonVars"/, '父模块必须传 json-vars')
  assert.match(mod, /:json-auto-names="jsonAutoNames"/, '父模块必须传 json-auto-names')
  assert.match(mod, /@set-json-escape="setJsonEscape"/, '父模块必须接 set-json-escape')
})

test('接线：试跑（dryRun）样例同样转义 —— 试跑看到的必须与真跑一致', () => {
  const mod = read('../src/components/BruteForceModule.vue')
  assert.match(
    mod,
    /samples\[wireNameOf\(name\)\] = jsonEscapeOf\(name\) \? jsonEscapeValue\(val\) : val/,
    'dryRun 的样例值必须与下发口径一致',
  )
})
