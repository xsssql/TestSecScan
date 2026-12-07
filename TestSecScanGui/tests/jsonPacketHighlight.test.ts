/**
 * tests/jsonPacketHighlight.test.ts —— 报文 JSON 高亮单遍扫描器护栏（2026-11-05）
 *
 * 用户口径（数据包重放 > 响应内容）：
 *  1. JSON 含数组 [] 时，裸元素（字符串/数字/true/false/null）要有高亮；
 *  2. 值里带冒号+数字的字符串（"2026-07-31 12:00:51"、"CVSS:3.1/AV:L/…"）整串要有高亮。
 *
 * 旧实现（5 趟正则）的两个根因（复现脚本验证过）：
 *  A. 数字正则把字符串值内部的数字误标 → 整段字符串值标记因重叠被 safeAddMarker 拒绝；
 *  B. 所有值正则都要求 `:` 前缀 → 数组裸元素漏标。
 * 本护栏钉死：字符串整体消费（串内不误标）、数组裸元素覆盖、body 起点跳过头部、
 * 残缺输入（截断字符串/非法尾随词）安全降级。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { collectJsonTokenRanges, findHttpBodyStart } from '../src/components/js/utils/jsonPacketHighlight.ts'

interface Mark { text: string; cls: string }

/** 扫描结果投影成 {文本, 类名} 集合，便于断言 */
function scan(text: string, bodyStart = 0): Mark[] {
    return collectJsonTokenRanges(text, bodyStart)
        .map(r => ({ text: text.slice(r.from, r.to), cls: r.cls }))
}

const findByText = (marks: Mark[], t: string): Mark | undefined => marks.find(m => m.text === t)

// ───────────────── 用户样例：日期 / CVSS 字符串 ─────────────────

const USER_SAMPLE = [
    'HTTP/1.1 200 OK',
    'Content-Type: application/json',
    '',
    '{',
    '  "code": 200,',
    '  "message": "success",',
    '  "data": {',
    '    "id": 263813,',
    '    "CVE编号": "CVE-2023-25947",',
    '    "披露时间": "2026-07-31 12:00:51",',
    '    "CVSS评分": "CVSS:3.1/AV:L/AC:L/PR:L/UI:N/S:U/C:N/I:N/A:H",',
    '    "漏洞级别": "中危",',
    '    "利用情况": "暂无"',
    '  }',
    '}'
].join('\n')

test('样例：日期字符串整串有 value 高亮，串内 00/51 不被误标为数字', () => {
    const marks = scan(USER_SAMPLE, findHttpBodyStart(USER_SAMPLE))
    const dateMark = findByText(marks, '"2026-07-31 12:00:51"')
    assert.ok(dateMark, '日期字符串必须整串打 value 标记（旧实现因串内数字误标+重叠拒绝整串丢失）')
    assert.equal(dateMark!.cls, 'json-value-highlight')
    for (const frag of ['00', '51', '2026', '07', '31', '12']) {
        assert.equal(findByText(marks, frag), undefined, `串内片段 ${frag} 不得被单独误标`)
    }
})

test('样例：CVSS 向量整串有 value 高亮，串内 3.1 不被误标为数字', () => {
    const marks = scan(USER_SAMPLE, findHttpBodyStart(USER_SAMPLE))
    const cvss = '"CVSS:3.1/AV:L/AC:L/PR:L/UI:N/S:U/C:N/I:N/A:H"'
    const cvssMark = findByText(marks, cvss)
    assert.ok(cvssMark, 'CVSS 向量必须整串打 value 标记')
    assert.equal(cvssMark!.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '3.1'), undefined, '串内 3.1 不得被误标为数字')
})

test('样例：常规 key/number/string 值全部标记且类名正确', () => {
    const marks = scan(USER_SAMPLE, findHttpBodyStart(USER_SAMPLE))
    assert.equal(findByText(marks, '"code"')?.cls, 'json-key-highlight')
    assert.equal(findByText(marks, '"披露时间"')?.cls, 'json-key-highlight')
    assert.equal(findByText(marks, '200')?.cls, 'json-number-highlight')
    assert.equal(findByText(marks, '263813')?.cls, 'json-number-highlight')
    assert.equal(findByText(marks, '"success"')?.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '"暂无"')?.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '"CVE-2023-25947"')?.cls, 'json-value-highlight')
})

// ───────────────── 数组 [] 裸元素 ─────────────────

test('数组裸元素：字符串/数字/true/false/null 全部标记', () => {
    const body = '{"tags": ["a", "b", 123, true, false, null], "n": 1}'
    const marks = scan(body)
    assert.equal(findByText(marks, '"a"')?.cls, 'json-value-highlight', '数组裸字符串要有值高亮')
    assert.equal(findByText(marks, '"b"')?.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '123')?.cls, 'json-number-highlight', '数组裸数字要有数字高亮')
    assert.equal(findByText(marks, 'true')?.cls, 'json-bool-highlight')
    assert.equal(findByText(marks, 'false')?.cls, 'json-bool-highlight')
    assert.equal(findByText(marks, 'null')?.cls, 'json-null-highlight')
    assert.equal(findByText(marks, '"tags"')?.cls, 'json-key-highlight')
})

test('数组内嵌对象：键/值/嵌套数组混合全部标记', () => {
    const body = '{"list": [{"name": "x", "vals": [1, 2.5, "y"]}, {"ok": true}]}'
    const marks = scan(body)
    assert.equal(findByText(marks, '"list"')?.cls, 'json-key-highlight')
    assert.equal(findByText(marks, '"name"')?.cls, 'json-key-highlight')
    assert.equal(findByText(marks, '"x"')?.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '2.5')?.cls, 'json-number-highlight')
    assert.equal(findByText(marks, '"y"')?.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '"ok"')?.cls, 'json-key-highlight')
    assert.equal(findByText(marks, 'true')?.cls, 'json-bool-highlight')
})

// ───────────────── 健壮性：转义 / 截断 / 词边界 ─────────────────

test('转义引号的键：\\" 不截断字符串，键判定正确', () => {
    const body = '{"a\\"b": "v", "c": "d\\"e"}'
    const marks = scan(body)
    assert.equal(findByText(marks, '"a\\"b"')?.cls, 'json-key-highlight', '含转义引号的键要整体标记')
    assert.equal(findByText(marks, '"v"')?.cls, 'json-value-highlight')
    assert.equal(findByText(marks, '"d\\"e"')?.cls, 'json-value-highlight')
})

test('截断字符串（响应不完整）：未闭合字符串到行尾兜底标记', () => {
    const body = '{"message": "succ\n"code": 1}'
    const marks = scan(body)
    const m = findByText(marks, '"succ')
    assert.ok(m, '截断字符串要标记到行尾（防跨行吞并后续内容）')
    assert.equal(m!.cls, 'json-value-highlight')
})

test('词边界：truex / nullable / 12abc 不得整词误标', () => {
    const body = '{"a": truex, "b": nullable}'
    const marks = scan(body)
    assert.equal(findByText(marks, 'true'), undefined, 'truex 不是合法原子值')
    assert.equal(findByText(marks, 'null'), undefined, 'nullable 不是合法原子值')
})

test('负数与科学计数法', () => {
    const body = '{"a": -12.5, "b": 1e10, "c": -3E-2}'
    const marks = scan(body)
    assert.equal(findByText(marks, '-12.5')?.cls, 'json-number-highlight')
    assert.equal(findByText(marks, '1e10')?.cls, 'json-number-highlight')
    assert.equal(findByText(marks, '-3E-2')?.cls, 'json-number-highlight')
})

// ───────────────── body 起点：跳过 HTTP 头 ─────────────────

test('findHttpBodyStart：CRLF/LF/无分隔符三种口径', () => {
    assert.equal(findHttpBodyStart('A: 1\r\n\r\nBODY'), 8)
    assert.equal(findHttpBodyStart('A: 1\n\nBODY'), 6)
    assert.equal(findHttpBodyStart('{"pure": 1}'), 0, '无头纯 JSON 整段即正文')
})

test('头部里的冒号与引号不产生 JSON 标记（从 body 起扫）', () => {
    const text = [
        'POST /api HTTP/1.1',
        'Host: example.com',
        'User-Agent: "quoted-agent"',
        '',
        '{"real": "json"}'
    ].join('\n')
    const marks = scan(text, findHttpBodyStart(text))
    assert.equal(findByText(marks, '"quoted-agent"'), undefined, '头部内容不得被 JSON 高亮误标')
    assert.equal(findByText(marks, '"real"')?.cls, 'json-key-highlight')
    assert.equal(findByText(marks, '"json"')?.cls, 'json-value-highlight')
})

test('区间互不重叠（旧实现"重叠拒绝"由此不再截胡任何标记）', () => {
    const marks = scan(USER_SAMPLE, findHttpBodyStart(USER_SAMPLE))
    const sorted = collectJsonTokenRanges(USER_SAMPLE, findHttpBodyStart(USER_SAMPLE))
        .slice().sort((a, b) => a.from - b.from)
    for (let i = 1; i < sorted.length; i++) {
        assert.ok(sorted[i].from >= sorted[i - 1].to,
            `标记区间不得重叠：${JSON.stringify(sorted[i - 1])} vs ${JSON.stringify(sorted[i])}`)
    }
    assert.ok(marks.length > 0)
})
