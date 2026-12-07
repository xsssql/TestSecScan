/**
 * tests/legalTexts.test.ts —— 用户协议/隐私政策文本完整性单测（2026-10-04）
 *
 * 协议是"对外的文字"，最容易烂在：改了数据流忘更新、两语言不同步、版本号忘了递增。
 * 这里钉住最低限度的完整性（不校验文风）：
 *   node --experimental-strip-types tests/legalTexts.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  USER_AGREEMENT_VERSION,
  PRIVACY_POLICY_VERSION,
  LEGAL_CONSENT_VERSION,
  USER_AGREEMENT_ZH,
  USER_AGREEMENT_EN,
  PRIVACY_POLICY_ZH,
  PRIVACY_POLICY_EN,
  userAgreementText,
  privacyPolicyText,
} from '../src/legal/legalTexts.ts'

test('版本号：语义化且 LEGAL_CONSENT_VERSION 由两者拼接', () => {
  assert.match(USER_AGREEMENT_VERSION, /^\d+\.\d+\.\d+$/)
  assert.match(PRIVACY_POLICY_VERSION, /^\d+\.\d+\.\d+$/)
  assert.equal(LEGAL_CONSENT_VERSION, `${USER_AGREEMENT_VERSION}+${PRIVACY_POLICY_VERSION}`)
})

test('用户协议：合规核心条款必须存在（禁止未授权测试 / 授权前提 / 法律适用）', () => {
  // 中文版面向中国大陆：引用中国法律
  assert.ok(USER_AGREEMENT_ZH.includes('第二百八十五条'), '中文版应引用刑法第二百八十五条')
  assert.ok(USER_AGREEMENT_ZH.includes('网络安全法'), '中文版应列举网络安全法')
  // 英文版面向国际用户：属地中立，不得把特定国家法律强加给所有用户（2026-10-04 用户要求）
  assert.ok(!USER_AGREEMENT_EN.includes('PRC'), '英文版不应引用特定国家（PRC）法律')
  assert.ok(!USER_AGREEMENT_EN.includes("People's Republic"), '英文版不应出现 People\'s Republic')
  assert.ok(/unauthorized/i.test(USER_AGREEMENT_EN), '英文版应有未授权禁止条款')
  assert.ok(/applicable laws/i.test(USER_AGREEMENT_EN), '英文版应适用"所在地法律"表述')
  assert.ok(/computer crime|misuse laws/i.test(USER_AGREEMENT_EN), '英文版应引用计算机犯罪/滥用法律类表述')
  for (const text of [USER_AGREEMENT_ZH, USER_AGREEMENT_EN]) {
    assert.ok(/授权|authoriz/i.test(text), '应有授权前提条款')
    assert.ok(/不得|must not|严禁|must never/i.test(text), '应有禁止性条款')
  }
})

test('隐私政策：完整结构（收集/使用/存储/共享/权利/变更/联系）与本地化声明', () => {
  const sections = ['一、', '二、', '三、', '四、', '五、', '六、', '七、', '八、', '九、']
  for (const s of sections) {
    assert.ok(PRIVACY_POLICY_ZH.includes(s), `中文版缺少章节 ${s}`)
  }
  // 与软件实际数据流一致的声明（不可删除的核心事实）
  assert.ok(PRIVACY_POLICY_ZH.includes('保存在您自行部署'), '应声明数据保存在用户自部署设备')
  assert.ok(PRIVACY_POLICY_ZH.includes('升级'), '应覆盖升级检查的数据流')
  assert.ok(PRIVACY_POLICY_ZH.includes('出售'), '应声明不出售信息')
  assert.ok(/do not sell/i.test(PRIVACY_POLICY_EN), '英文版应声明不出售')
})

test('中英两版都不允许为空/过短（防止占位文案上线）', () => {
  for (const text of [USER_AGREEMENT_ZH, USER_AGREEMENT_EN, PRIVACY_POLICY_ZH, PRIVACY_POLICY_EN]) {
    assert.ok(text.length > 2000, `文本过短(${text.length}字符)，疑似占位`)
  }
})

test('取用辅助：zh/en 正确分发', () => {
  assert.equal(userAgreementText('zh'), USER_AGREEMENT_ZH)
  assert.equal(userAgreementText('en'), USER_AGREEMENT_EN)
  assert.equal(privacyPolicyText('zh'), PRIVACY_POLICY_ZH)
  assert.equal(privacyPolicyText('en'), PRIVACY_POLICY_EN)
})
