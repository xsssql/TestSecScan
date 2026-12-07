/**
 * 文件名: bruteForce/bruteJson.ts
 * 功能: 爆破列表「JSON 转义」相关的**纯函数**（2026-10-08，用户需求）
 *
 * 背景（用户报的场景）：
 *   报文体是 JSON（`{"name":"§S1.name§"}`）时，载荷原样填进去会把 JSON 结构破坏 ——
 *   载荷里只要出现一个 `"`（字典里很常见：`admin"`、`pass"word`），闭合引号就被提前，
 *   后面整段 JSON 变成另一个键值对，**请求体语法直接坏掉**，服务端多半回 400，
 *   用户看到的现象是"爆破一个都跑不通"，而不是报错。
 *
 * 两个能力：
 *   ① `jsonEscapeValue`：把载荷转义成"可安全放进 JSON 字符串字面量"的形式；
 *   ② `varInJsonString` / `varInJsonAny`：判断某个变量 token 在报文里是否**落在 JSON 字符串内**
 *      —— 供②Payload 设置的勾选框**自动识别**（用户不必自己判断该不该转义）。
 *
 * 为什么"未转义双引号的奇偶"就够用：
 *   合法 JSON 里引号必然成对（键一对、值一对），只有在**字符串字面量内部**才会出现落单的开引号。
 *   故 token 起点之前若数到**奇数**个未转义 `"`，它就在字符串里。键位置 `"§v§":1` 同理成立
 *   （在字符串里 → 同样需要转义）。
 */

import { fnTokenBase } from './bruteTemplate.ts'

/** 变量 token 匹配（与 bruteTemplate.TOKEN_RE 同口径；这里每次新建实例，避免 /g 的 lastIndex 串味） */
const TOKEN_RE = /§([^§\r\n]{1,200})§/g

/**
 * JSON 字符串转义：把值转成**能直接写进 JSON 字符串字面量**的形式。
 *
 * 口径与 `JSON.stringify(v).slice(1, -1)` **逐字符等价**（测试里用后者交叉校验）：
 *   · `"` → `\"`、`\` → `\\`、`\b \f \n \r \t` → 对应简写；
 *   · 其余控制字符（< 0x20）→ `\u00XX`；
 *   · **孤立代理项**（不成对的 surrogate）→ `\uDXXX`（否则写进报文会被 UTF-8 编码成 U+FFFD）；
 *   · **`<` `>` `&` `/` 不转义**（过度转义会让载荷与对端/字典匹配不上，也破坏"所见即所发"）。
 */
export function jsonEscapeValue(value: string): string {
    let out = ''
    for (const ch of String(value ?? '')) {
        const code = ch.codePointAt(0) as number
        if (ch === '"') out += '\\"'
        else if (ch === '\\') out += '\\\\'
        else if (ch === '\b') out += '\\b'
        else if (ch === '\f') out += '\\f'
        else if (ch === '\n') out += '\\n'
        else if (ch === '\r') out += '\\r'
        else if (ch === '\t') out += '\\t'
        else if (code < 0x20) out += '\\u' + code.toString(16).padStart(4, '0')
        // 孤立代理项：for…of 已把成对代理合成一个码点，走到这里必是落单的
        else if (code >= 0xd800 && code <= 0xdfff) out += '\\u' + code.toString(16).padStart(4, '0')
        else out += ch
    }
    return out
}

/** 报文文本换行归一化（判据只在 LF 口径下算，避免 CRLF 影响偏移） */
function toLf(text: string): string {
    return String(text ?? '').replace(/\r\n/g, '\n').replace(/\r/g, '\n')
}

/**
 * 取出报文的消息体（首个空行之后的部分）；没有空行（无体）返回空串。
 *
 * ⚠️ 结果**已做 LF 归一化**（CRLF/CR → LF）—— 只适合"判断/定位"（本模块就只用它做 JSON 体判据）。
 * **不可**用它去数 `Content-Length` 的字节数：多行体每行会少 1 字节（multipart 体一次能差 9 字节）。
 */
export function requestBodyOf(packet: string): string {
    const text = toLf(packet)
    const at = text.indexOf('\n\n')
    return at < 0 ? '' : text.slice(at + 2)
}

/** 消息体看起来是 JSON 吗（首个非空白字符是 `{` 或 `[`） */
export function bodyLooksJson(body: string): boolean {
    const s = String(body ?? '').trim()
    return s.startsWith('{') || s.startsWith('[')
}

/**
 * 从消息体起点数到 `end`，**未转义**的双引号个数是否为奇数。
 * 奇数 ⇒ 该位置处于 JSON 字符串字面量内部。
 */
function quoteParityOdd(body: string, end: number): boolean {
    let quotes = 0
    let escaped = false
    const stop = Math.min(end, body.length)
    for (let i = 0; i < stop; i++) {
        const ch = body[i]
        if (escaped) {
            escaped = false
            continue
        }
        if (ch === '\\') {
            escaped = true
            continue
        }
        if (ch === '"') quotes++
    }
    return quotes % 2 === 1
}

/**
 * 某个变量（base 名，函数式 token 取 base）在**单条报文**里是否落在 JSON 字符串内。
 * 判据不成立的情形一律返回 false（无消息体 / 体不是 JSON / token 在请求头里 / token 不存在）
 * —— 自动勾选宁可不勾（用户可手动勾），也不要误勾把值转义坏。
 */
export function varInJsonString(packet: string, name: string): boolean {
    if (!name) return false
    const body = requestBodyOf(packet)
    if (!body || !bodyLooksJson(body)) return false
    const text = toLf(packet)
    const bodyStart = text.length - body.length
    TOKEN_RE.lastIndex = 0
    let m: RegExpExecArray | null
    while ((m = TOKEN_RE.exec(text)) !== null) {
        if (fnTokenBase(m[1]) !== name) continue
        const at = m.index - bodyStart
        if (at < 0) continue                       // token 在起始行/请求头里 —— 不是 JSON 体
        return quoteParityOdd(body, at)
    }
    return false
}

/** 某个变量在**任一步骤**的报文里落在 JSON 字符串内即为真（多步请求：有时只有判定步是 JSON 体） */
export function varInJsonAny(packets: string[], name: string): boolean {
    for (const p of packets || []) {
        if (varInJsonString(p, name)) return true
    }
    return false
}
