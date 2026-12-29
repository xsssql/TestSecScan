// 语言包护栏（node:test，零依赖）：zh / en 两份文案的键集必须一致。
// 运行：node --test tests/i18n.test.mjs   （在 frontend 目录下；需要 node_modules 已安装，因为要 import vue）
import test from 'node:test'
import assert from 'node:assert/strict'
import { I18N } from '../src/i18n.js'

const zhKeys = Object.keys(I18N.zh).sort()
const enKeys = Object.keys(I18N.en).sort()

test('zh 与 en 的键集一致', () => {
  const onlyZh = zhKeys.filter((k) => !I18N.en.hasOwnProperty(k))
  const onlyEn = enKeys.filter((k) => !I18N.zh.hasOwnProperty(k))
  assert.deepEqual(onlyZh, [], '只在 zh 里有的键')
  assert.deepEqual(onlyEn, [], '只在 en 里有的键')
})

test('文案非空且英文包不残留中文', () => {
  for (const [k, v] of Object.entries(I18N.en)) {
    assert.equal(typeof v, 'string', `en.${k} 不是字符串`)
    assert.ok(v.trim().length > 0, `en.${k} 为空`)
    assert.ok(!/[\u4e00-\u9fff]/.test(v), `en.${k} 残留中文：${v}`)
  }
  for (const [k, v] of Object.entries(I18N.zh)) {
    assert.ok(typeof v === 'string' && v.trim().length > 0, `zh.${k} 为空`)
  }
})
