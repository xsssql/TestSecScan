/**
 * 代码审计规则多语言文本工具 单元测试（2026-09-27，见 CLAUDE.md 3.357）
 * 覆盖：I18n JSON 解析（合法/坏 JSON/脏结构）、序列化（丢空白值/剪空块/全空返回空串/未知顶层键保留）、
 *       按语言取值回退链（cn→默认列；其它语言→I18n[field][lang]→默认列）、内置规则包真实形状往返。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parseRuleI18n,
  serializeRuleI18n,
  localizedRuleText,
  CA_BASE_LANG,
  type CaRuleI18nMap,
} from '../src/components/js/utils/caRuleI18n.ts';

test('parseRuleI18n: 合法 JSON 解析为字段→语言→文本', () => {
  const m = parseRuleI18n('{"name":{"en":"OS Command Injection"},"description":{"en":"never do x"}}');
  assert.equal(m.name?.en, 'OS Command Injection');
  assert.equal(m.description?.en, 'never do x');
  assert.equal(m.solution?.en, undefined);
});

test('parseRuleI18n: 空/坏 JSON/非对象/数组 一律回落空对象（展示侧拿不到脏数据）', () => {
  assert.deepEqual(parseRuleI18n(''), {});
  assert.deepEqual(parseRuleI18n(undefined), {});
  assert.deepEqual(parseRuleI18n(null), {});
  assert.deepEqual(parseRuleI18n('{bad json'), {});
  assert.deepEqual(parseRuleI18n('"just a string"'), {});
  assert.deepEqual(parseRuleI18n('[1,2]'), {});
});

test('parseRuleI18n: 非 string→string 的二级值被过滤（脏数据不透出）', () => {
  const m = parseRuleI18n('{"name":{"en":"ok","ja":123},"bad":{"en":{"deep":1}},"solution":"flat"}');
  assert.deepEqual(m.name, { en: 'ok' });   // 非字符串叶子（ja:123）被过滤
  assert.deepEqual(m.bad, {});              // 无字符串叶子的块保留为空块（serialize 时会剪掉）
  assert.equal(m.solution, undefined);      // 顶层值是字符串（历史脏数据） → 整块丢弃
});

test('serializeRuleI18n: 空白值丢弃、空块剪掉、全空返回空串', () => {
  assert.equal(serializeRuleI18n({ name: { en: '  ' }, description: {}, solution: { ja: '' } }), '');
  const out = serializeRuleI18n({ name: { en: 'X', ja: '  ' }, description: { en: '' } });
  assert.equal(JSON.parse(out).name.en, 'X');
  assert.equal(JSON.parse(out).name.ja, undefined);
  assert.equal(JSON.parse(out).description, undefined);
  assert.equal(serializeRuleI18n(null), '');
  assert.equal(serializeRuleI18n(undefined), '');
});

test('serializeRuleI18n: 未知顶层键原样保留（向前兼容，编辑器保存不丢字段）', () => {
  const m: CaRuleI18nMap = { name: { en: 'X' }, customField: { en: 'keep me' } };
  const out = JSON.parse(serializeRuleI18n(m));
  assert.equal(out.customField.en, 'keep me');
});

test('parse→serialize 往返：内置规则包真实形状（仅 name/description 的 en）数据无损', () => {
  const raw = '{"name": {"en": "OS Command Injection"}, "description": {"en": "Never concatenate untrusted input into commands"}}';
  assert.equal(serializeRuleI18n(parseRuleI18n(raw)), JSON.stringify(JSON.parse(raw)));
});

test('localizedRuleText: cn 直取默认列；其它语言取翻译，未翻译回落默认列', () => {
  const m = parseRuleI18n('{"name":{"en":"Command Injection"}}');
  assert.equal(localizedRuleText(m, 'name', '命令注入', CA_BASE_LANG), '命令注入');
  assert.equal(localizedRuleText(m, 'name', '命令注入', 'en'), 'Command Injection');
  assert.equal(localizedRuleText(m, 'name', '命令注入', 'ja'), '命令注入');
  assert.equal(localizedRuleText(m, 'solution', '修复建议', 'en'), '修复建议');
  assert.equal(localizedRuleText(parseRuleI18n(''), 'name', '默认', 'en'), '默认');
  assert.equal(localizedRuleText(null, 'name', '默认', 'en'), '默认');
});
