/**
 * tests/guiRegister.test.ts —— GUI 手动注册的口令校验（2026-11-02）
 *
 * 覆盖 eleMain/components/enrollToken.ts：明显不是口令的输入在进网络之前就被拦下；
 * 遮蔽函数保证日志/终端回显不泄露完整口令。
 *
 * 运行：node --experimental-strip-types tests/guiRegister.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ENROLL_TOKEN_PREFIX, isValidEnrollToken, maskEnrollToken } from '../electron/eleMain/components/enrollToken.ts'

test('isValidEnrollToken: 只认 tss1_ 前缀且长度足够的字符串', () => {
  assert.equal(ENROLL_TOKEN_PREFIX, 'tss1_')
  assert.equal(isValidEnrollToken('tss1_abcdefgh'), true)
  assert.equal(isValidEnrollToken('  tss1_abcdefgh  '), true, '前后空白应被忽略')
  for (const bad of [undefined, null, '', 'tss1_', 'tss1_123', 'abc123456789', 'tss1_abc def', 123, {}]) {
    assert.equal(isValidEnrollToken(bad), false, `输入 ${String(bad)} 应判为非法`)
  }
})

test('maskEnrollToken: 不泄露完整口令', () => {
  const token = 'tss1_abcdefghijklmnop'
  const masked = maskEnrollToken(token)
  assert.notEqual(masked, token)
  assert.ok(masked.startsWith('tss1_'))
  assert.ok(masked.endsWith('mnop'))
  assert.ok(!masked.includes('abcdefghijkl'))
  assert.equal(maskEnrollToken(''), '***')
  assert.equal(maskEnrollToken(undefined), '***')
})
