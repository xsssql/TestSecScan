/**
 * systemLocale.test.ts —— 首次启动系统语言识别（2026-09-22 新增，见 CLAUDE.md 3.266）
 *
 * 为什么要有护栏：这段逻辑**只在首次启动跑一次**，跑错的表现是"用户的语言被悄悄改了"，
 * 而且改完就写进 config.language、之后再也不重跑 —— 现场很难复盘，必须由测试钉死。
 */

import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  isChineseLocale,
  mapSystemLocaleToAppLang,
  detectSystemLocaleTags,
  pickFirstLaunchLanguage,
  LANG_CN,
  LANG_EN,
} from '../electron/eleMain/systemLocale.ts'

test('isChineseLocale：zh / zh-CN / zh-Hans-CN / zh_TW 都算中文，en-US 不算', () => {
  for (const zh of ['zh', 'zh-CN', 'zh-Hans-CN', 'zh-TW', 'zh_HK', 'ZH-cn', ' zh ']) {
    assert.equal(isChineseLocale(zh), true, `${zh} 应判为中文`)
  }
  for (const other of ['en', 'en-US', 'ja', 'ko-KR', 'ru', '', 'english', 'zhuang']) {
    assert.equal(isChineseLocale(other), false, `${other} 不应判为中文`)
  }
})

test('mapSystemLocaleToAppLang：中文系统 → cn（用户明确规则）', () => {
  assert.equal(mapSystemLocaleToAppLang(['zh-CN'], ['cn', 'en']), LANG_CN)
  assert.equal(mapSystemLocaleToAppLang(['zh-TW', 'en-US'], ['cn', 'en']), LANG_CN)
})

test('mapSystemLocaleToAppLang：**非中文系统一律 en**（含暂时没有语言包的 ja/ko/ru）', () => {
  for (const tags of [['en-US'], ['en-GB', 'en'], ['ja-JP'], ['ko-KR'], ['ru-RU'], ['de']]) {
    assert.equal(mapSystemLocaleToAppLang(tags, ['cn', 'en']), LANG_EN, `${tags} 应落到 en`)
  }
  // 注意：空标签列表**不能**走这里 —— 它表示"没取到系统语言"，调用方必须当成"不动"，
  // 见 pickFirstLaunchLanguage 的第 3 条判据（否则会把中文用户静默切成英文）。
  assert.equal(mapSystemLocaleToAppLang([], ['cn', 'en']), LANG_EN, '纯映射函数本身：空视为非中文')
})

test('mapSystemLocaleToAppLang：en 语言包不存在时退回第一个可用语言', () => {
  assert.equal(mapSystemLocaleToAppLang(['en-US'], ['cn']), LANG_CN)
  assert.equal(mapSystemLocaleToAppLang(['en-US'], []), LANG_EN, '可用列表为空时按约定仍给 en')
})

test('detectSystemLocaleTags：优先 getPreferredSystemLanguages（不受 --lang 影响）', () => {
  // 本程序启动时硬编码了 --lang en-US，app.getLocale() 恒为 en-US；必须优先取系统偏好
  const appLike = {
    getPreferredSystemLanguages: () => ['zh-CN', 'en-US'],
    getLocale: () => 'en-US',
  }
  assert.deepEqual(detectSystemLocaleTags(appLike), ['zh-CN', 'en-US'])
})

test('detectSystemLocaleTags：老版本 Electron 没有该 API 时退回 getLocale', () => {
  assert.deepEqual(detectSystemLocaleTags({ getLocale: () => 'ja-JP' }), ['ja-JP'])
  // 两个 API 都没有/都抛错时返回空数组（调用方据此回落 en）
  assert.deepEqual(detectSystemLocaleTags({}), [])
  assert.deepEqual(detectSystemLocaleTags({ getPreferredSystemLanguages: () => { throw new Error('x') }, getLocale: () => { throw new Error('y') } }), [])
})

test('pickFirstLaunchLanguage：首次启动 + 中文系统 → 保持 cn 且无需改动', () => {
  const r = pickFirstLaunchLanguage(false, 'cn', ['zh-CN'], ['cn', 'en'])
  assert.equal(r.code, LANG_CN)
  assert.equal(r.changed, false)
})

test('pickFirstLaunchLanguage：首次启动 + 英文系统 → 切 en', () => {
  const r = pickFirstLaunchLanguage(false, 'cn', ['en-US'], ['cn', 'en'])
  assert.equal(r.code, LANG_EN)
  assert.equal(r.changed, true)
})

test('pickFirstLaunchLanguage：**已识别过就不再动**（用户手选的语言不能被系统语言覆盖）', () => {
  // 中文系统 + 用户已选英文 + 已识别过 → 必须保持英文
  const r = pickFirstLaunchLanguage(true, 'en', ['zh-CN'], ['cn', 'en'])
  assert.equal(r.code, LANG_EN)
  assert.equal(r.changed, false)
})

test('pickFirstLaunchLanguage：老用户升级（无标记但已选非默认语言）不得被改语言', () => {
  // 关键回归：旧版本没有 languageDetected 标记。若只看标记，中文系统上特意选了英文的用户
  // 会被强行改回中文 —— 故保存值非默认时一律不动。
  const r = pickFirstLaunchLanguage(false, 'en', ['zh-CN'], ['cn', 'en'])
  assert.equal(r.code, LANG_EN)
  assert.equal(r.changed, false)
})

test('pickFirstLaunchLanguage：空/缺失的保存值按默认 cn 处理', () => {
  assert.equal(pickFirstLaunchLanguage(false, '', ['en-US'], ['cn', 'en']).code, LANG_EN)
  assert.equal(pickFirstLaunchLanguage(false, '   ', ['zh-CN'], ['cn', 'en']).code, LANG_CN)
})

test('pickFirstLaunchLanguage：**取不到系统语言就什么都不做**（安全底线）', () => {
  // 关键回归：若把"没取到"当成"非中文"，中文用户会被静默切成英文，且只发生一次、事后无法复盘。
  const r = pickFirstLaunchLanguage(false, 'cn', [], ['cn', 'en'])
  assert.equal(r.code, LANG_CN)
  assert.equal(r.changed, false)
  const r2 = pickFirstLaunchLanguage(false, 'cn', ['', '  '], ['cn', 'en'])
  assert.equal(r2.code, LANG_CN, '只有空串标签时同样视为未取到')
  assert.equal(r2.changed, false)
})
