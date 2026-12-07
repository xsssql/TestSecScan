/**
 * encodingBitwiseRoundtrip.test.ts —— 位运算编码/解码回环护栏（2026-11-15，见 CLAUDE.md 3.1112）
 *
 * 用户报障：位运算 OR 编码「你好」(附加 123) 得 HEX F5BFB3F5B7BF，把它拷回输入框点解码，
 * 得到的却是另一串 HEX（输入被按**文本**再算了一遍）。三重根因：
 *   ① 输入没有 HEX 自动嗅探（操作数 parseOperandBytes 有、输入没有）；
 *   ② OR 不可逆，解码却原样再算一遍 OR；
 *   ③ 输出无视「显示结果=文本」，永远 HEX 报告。
 * 本护栏锁死修复语义：
 *   1. Auto 输入命中 HEX → 按字节解析（inputHexParsed=true）——XOR/NOT 回环可完整还原；
 *   2. XOR/NOT 自逆：编码→解码 roundtrip == 原始字节；
 *   3. OR 解码执行反向按位清除（y & ~k），orReverse=true，且**不等于**原文（不可逆语义锁死）；
 *   4. 非 HEX 文本输入按 inEncoding 走 textToBytes（Node 环境 window 守卫 → UTF-8）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/encodingBitwiseRoundtrip.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

const { bitwiseOperation } = await import('../src/components/js/encodingOperations.ts')

const enc = new TextEncoder()
const dec = new TextDecoder('utf-8')
const toHex = (b: Uint8Array): string =>
    Array.from(b).map((x: number) => x.toString(16).padStart(2, '0').toUpperCase()).join('')

test('XOR 回环：你好 编码→HEX 拷回→解码 还原原文（Auto 输入 HEX 嗅探）', async () => {
    // 期望值由「你好」的 UTF-8 字节与文本密钥 "123"（31 32 33 循环）显式计算
    const plain = enc.encode('你好') // E4 BD A0 E5 A5 BD
    const key = enc.encode('123')   // 31 32 33
    const expected = plain.map((b: number, i: number) => b ^ key[i % key.length])
    const expectedHex = toHex(new Uint8Array(expected))

    const enc1 = await bitwiseOperation('你好', '123', 'xor', 'Auto', false)
    assert.equal(enc1.inputHexParsed, false, '「你好」不是 HEX，应按文本解析')
    const hex = toHex(enc1.bytes)
    assert.equal(hex, expectedHex, 'XOR 结果与逐字节期望不符')

    const dec1 = await bitwiseOperation(hex, '123', 'xor', 'Auto', true)
    assert.equal(dec1.inputHexParsed, true, 'HEX 结果拷回输入框必须按 HEX 解析')
    assert.equal(dec.decode(dec1.bytes), '你好', 'XOR 编码→解码必须完整还原原文')
})

test('NOT 回环：自逆，HEX 拷回解码还原原文', async () => {
    // 输入刻意避开「偶数长度纯 HEX 字符」歧义（如 'AB' 会被 Auto 嗅探为 0xAB 字节）
    const enc1 = await bitwiseOperation('你好NOT', '', 'not', 'Auto', false)
    const hex = toHex(enc1.bytes)
    const dec1 = await bitwiseOperation(hex, '', 'not', 'Auto', true)
    assert.equal(dec1.inputHexParsed, true)
    assert.equal(dec.decode(dec1.bytes), '你好NOT', 'NOT 自逆必须还原原文')
    assert.equal(dec1.orReverse, false, 'NOT 不涉及 OR 反向')
})

test('OR 编码结果与预期一致；OR 解码执行反向按位清除且标记 orReverse', async () => {
    const enc1 = await bitwiseOperation('你好', '123', 'or', 'Auto', false)
    assert.equal(toHex(enc1.bytes), 'F5BFB3F5B7BF', 'E4|31=F5, BD|32=BF, A0|33=B3 …')

    const dec1 = await bitwiseOperation('F5BFB3F5B7BF', '123', 'or', 'Auto', true)
    assert.equal(dec1.inputHexParsed, true)
    assert.equal(dec1.orReverse, true, 'OR 解码必须走反向按位清除')
    // OR 不可逆：y&~k ≠ 原文（首字节 F5&~31=C4 ≠ E4），锁死语义防止误标"可还原"
    assert.notEqual(dec.decode(dec1.bytes), '你好')
    assert.equal(dec1.bytes[0], 0xC4)
})

test('非 HEX 文本输入按文本解析（Auto 未命中 HEX 走 textToBytes）', async () => {
    const r = await bitwiseOperation('hello', 'k', 'xor', 'Auto', false)
    assert.equal(r.inputHexParsed, false)
    // 'hello' ⊕ 'k'（单字节循环）：0x68^0x6B=0x03, 0x65^0x6B=0x0E, 0x6C^0x6B=0x07, 0x6C^0x6B=0x07, 0x6F^0x6B=0x04
    assert.equal(toHex(r.bytes), '030E070704')
})

test('十进制短文本（偶数长度全十六进制字符）在 Auto 下按 HEX 解析——与操作数同口径', async () => {
    const r = await bitwiseOperation('1234', 'FF', 'xor', 'Auto', false)
    assert.equal(r.inputHexParsed, true, '「1234」偶数长度纯 HEX 字符，Auto 下按字节 0x12,0x34 解析')
    assert.equal(toHex(r.bytes), 'EDCB') // 0x12^0xFF=0xED, 0x34^0xFF=0xCB
})
