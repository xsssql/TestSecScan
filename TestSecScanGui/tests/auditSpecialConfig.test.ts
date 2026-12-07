/**
 * 「专项设置」（代码审计引擎 + 依赖成分分析 SCA）表单纯逻辑单元测试（2026-09-14）
 * 覆盖：默认值、从整份 AiConfig 读取、类型/越界容错、地址归一化与校验、
 * 窄口径保存载荷（specialPayload）、展示文案。
 *
 * 注：「窄口径保存不碰其它字段」这条保证由**控制器侧**测试守护
 * （`TestSecController/service/ai_audit_special_test.go` 的 TestApplyAiAuditSpecialKeepsOtherFields），
 * 因为写盘发生在控制器；GUI 侧只需保证载荷只带这 5 个键。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  defaultSpecialForm,
  pickSpecialForm,
  normalizeSpecialForm,
  specialPayload,
  effectiveScaApiBase,
  engineText,
  scaText,
  SCA_DEFAULT_MAX_COMPONENTS,
  SCA_DEFAULT_TIMEOUT_SEC,
  SCA_PUBLIC_API_BASE,
} from '../src/components/subcomponent/AiAgent/auditSpecialConfig.ts';

test('defaultSpecialForm: 默认 = AST 引擎 + 启用 SCA + 公共库 + 20s + 500 组件', () => {
  const d = defaultSpecialForm();
  assert.equal(d.auditRegexFallback, false);
  assert.equal(d.auditScaEnabled, true);
  assert.equal(d.auditScaApiBase, '');
  assert.equal(d.auditScaTimeoutSec, SCA_DEFAULT_TIMEOUT_SEC);
  assert.equal(d.auditScaMaxComponents, SCA_DEFAULT_MAX_COMPONENTS);
});

test('pickSpecialForm: 从整份 AiConfig 读出 agent 专项字段', () => {
  const cfg = {
    provider: { baseUrl: 'https://api.deepseek.com/v1' },
    agent: {
      maxSteps: 25,
      auditRegexFallback: true,
      auditScaEnabled: false,
      auditScaApiBase: 'https://osv.internal.local',
      auditScaTimeoutSec: 30,
      auditScaMaxComponents: 1200,
    },
  };
  const f = pickSpecialForm(cfg);
  assert.equal(f.auditRegexFallback, true);
  assert.equal(f.auditScaEnabled, false);
  assert.equal(f.auditScaApiBase, 'https://osv.internal.local');
  assert.equal(f.auditScaTimeoutSec, 30);
  assert.equal(f.auditScaMaxComponents, 1200);
});

test('pickSpecialForm: 缺 agent / 非对象 / 类型异常均回退默认值', () => {
  for (const bad of [null, undefined, {}, { agent: null }, { agent: 'x' }, 42]) {
    const f = pickSpecialForm(bad as any);
    assert.equal(f.auditRegexFallback, false, `auditRegexFallback for ${JSON.stringify(bad)}`);
    assert.equal(f.auditScaEnabled, true, `auditScaEnabled for ${JSON.stringify(bad)}`);
    assert.equal(f.auditScaTimeoutSec, SCA_DEFAULT_TIMEOUT_SEC);
    assert.equal(f.auditScaMaxComponents, SCA_DEFAULT_MAX_COMPONENTS);
  }
});

test('pickSpecialForm: 字符串布尔与越界数值容错（0=未配置按默认）', () => {
  const f = pickSpecialForm({
    agent: {
      auditRegexFallback: 'true',
      auditScaEnabled: 'false',
      auditScaTimeoutSec: 0,            // Go 侧 <=0 取默认 20
      auditScaMaxComponents: 99999999,  // 超上限 → 默认 500
    },
  });
  assert.equal(f.auditRegexFallback, true);
  assert.equal(f.auditScaEnabled, false);
  assert.equal(f.auditScaTimeoutSec, SCA_DEFAULT_TIMEOUT_SEC);
  assert.equal(f.auditScaMaxComponents, SCA_DEFAULT_MAX_COMPONENTS);
});

test('normalizeSpecialForm: 地址去空格/去末尾斜杠，数值收敛', () => {
  const { form, errors } = normalizeSpecialForm({
    auditRegexFallback: false,
    auditScaEnabled: true,
    auditScaApiBase: '  https://osv.internal.local/  ',
    auditScaTimeoutSec: '45' as any,
    auditScaMaxComponents: 800.7 as any,
  });
  assert.deepEqual(errors, []);
  assert.equal(form.auditScaApiBase, 'https://osv.internal.local');
  assert.equal(form.auditScaTimeoutSec, 45);
  assert.equal(form.auditScaMaxComponents, 800);
});

test('normalizeSpecialForm: 非法地址报错且不改动其余字段', () => {
  const { form, errors } = normalizeSpecialForm({
    auditRegexFallback: true,
    auditScaEnabled: true,
    auditScaApiBase: 'osv.internal.local:8080',
    auditScaTimeoutSec: 20,
    auditScaMaxComponents: 500,
  });
  assert.equal(errors.length, 1);
  assert.match(errors[0], /https?:\/\//);
  assert.equal(form.auditRegexFallback, true);
  assert.equal(form.auditScaApiBase, 'osv.internal.local:8080');
});

test('specialPayload: 只带 6 个键且字段名与控制器 json 标签一致，值已归一化', () => {
  const payload = specialPayload({
    auditRegexFallback: true,
    auditScaEnabled: false,
    auditScaApiBase: '  https://osv.internal.local/  ',
    auditScaTimeoutSec: '45' as any,
    auditScaMaxComponents: 800,
    auditScaOfflineCache: true,
  });
  // 键集合严格等于这 6 个（不能夹带完整配置，否则控制器会按整份覆盖处理）
  assert.deepEqual(Object.keys(payload).sort(), [
    'auditRegexFallback', 'auditScaApiBase', 'auditScaEnabled', 'auditScaMaxComponents',
    'auditScaOfflineCache', 'auditScaTimeoutSec',
  ]);
  assert.equal(payload.auditRegexFallback, true);
  assert.equal(payload.auditScaEnabled, false);
  assert.equal(payload.auditScaApiBase, 'https://osv.internal.local'); // 去空格与末尾斜杠
  assert.equal(payload.auditScaTimeoutSec, 45);
  assert.equal(payload.auditScaMaxComponents, 800);
  assert.equal(payload.auditScaOfflineCache, true);
});

test('specialPayload: 越界/0 值在载荷里也收敛为默认（与控制器归一化口径一致）', () => {
  const payload = specialPayload({
    auditRegexFallback: false,
    auditScaEnabled: true,
    auditScaApiBase: '',
    auditScaTimeoutSec: 0,
    auditScaMaxComponents: 0,
  });
  assert.equal(payload.auditScaTimeoutSec, SCA_DEFAULT_TIMEOUT_SEC);
  assert.equal(payload.auditScaMaxComponents, SCA_DEFAULT_MAX_COMPONENTS);
});

test('specialPayload: 关闭 SCA 时仍带上其余 4 项（关闭不等于清空，重开时配置还在）', () => {
  const payload = specialPayload({
    auditRegexFallback: false,
    auditScaEnabled: false,
    auditScaApiBase: 'https://osv.internal.local',
    auditScaTimeoutSec: 30,
    auditScaMaxComponents: 800,
  });
  assert.equal(payload.auditScaEnabled, false);
  assert.equal(payload.auditScaApiBase, 'https://osv.internal.local');
  assert.equal(payload.auditScaTimeoutSec, 30);
  assert.equal(payload.auditScaMaxComponents, 800);
});

test('effectiveScaApiBase / engineText / scaText 展示口径', () => {
  const def = defaultSpecialForm();
  assert.equal(effectiveScaApiBase(def), SCA_PUBLIC_API_BASE);
  assert.equal(effectiveScaApiBase({ ...def, auditScaApiBase: 'https://osv.internal.local/' }), 'https://osv.internal.local');
  assert.match(engineText(def), /AST 引擎/);
  assert.match(engineText({ ...def, auditRegexFallback: true }), /正则引擎/);
  assert.match(scaText(def), /公共 OSV/);
  assert.equal(scaText({ ...def, auditScaEnabled: false }), '未启用（不产出依赖漏洞）');
  assert.match(scaText({ ...def, auditScaApiBase: 'https://osv.internal.local' }), /osv\.internal\.local/);
});

test('auditScaOfflineCache: 默认关闭；pick 容错（字符串布尔/缺失）与 normalize 保留', () => {
  // 默认值：离线库关闭（不改变既有部署行为）
  assert.equal(defaultSpecialForm().auditScaOfflineCache, false);
  // 从配置读取：字符串布尔容错；缺失字段回退默认
  assert.equal(pickSpecialForm({ agent: { auditScaOfflineCache: 'true' } }).auditScaOfflineCache, true);
  assert.equal(pickSpecialForm({ agent: {} }).auditScaOfflineCache, false);
  assert.equal(pickSpecialForm(null).auditScaOfflineCache, false);
  // normalize：开关原样保留（布尔字段无非法值形态）
  const { form } = normalizeSpecialForm({
    auditRegexFallback: false,
    auditScaEnabled: true,
    auditScaApiBase: '',
    auditScaTimeoutSec: 20,
    auditScaMaxComponents: 500,
    auditScaOfflineCache: '1' as any,
  });
  assert.equal(form.auditScaOfflineCache, true);
});
