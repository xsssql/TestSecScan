/**
 * tests/singleModeConfig.test.ts —— 运行模式/控制器地址归一化口径单测（2026-11-02，2026-11-10 改口径）
 *
 * 2026-11-10 起这两项是 **GUI 本机配置**（只存本端 config.yaml、不提交控制器），
 * 因此本文件只剩"值归一化"这一件事：
 *   · 合法值原样保留，非法/缺失按出厂默认兜底（界面不出现空端口/空地址）；
 *   · 控制器地址允许用户粘整段 URL（剥协议/路径），端口必须是 1-65535 的整数。
 *
 * "以谁为准"的旧函数（resolveBootstrapSingleModeConfig / isFactoryDefaultSingleModeConfig）
 * 已随口径变更删除 —— 现在只有本机一份真值，不需要仲裁。
 *
 * 运行：node --experimental-strip-types tests/singleModeConfig.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  DEFAULT_SINGLE_MODE_CONFIG,
  normalizeControllerIP,
  normalizeControllerPort,
  normalizeRunMode,
  normalizeSingleModeConfig,
} from '../src/components/js/utils/singleModeConfig.ts'

const DISTRIBUTED = {
  RunMode: 'distributed',
  ControllerConnectionIP: '10.0.0.5',
  ControllerConnectionPort: 9443,
}

test('normalizeSingleModeConfig: 兼容 PascalCase / lowerCamelCase，缺失按出厂默认兜底', () => {
  assert.deepEqual(normalizeSingleModeConfig(DISTRIBUTED), DISTRIBUTED)
  assert.deepEqual(
    normalizeSingleModeConfig({ runMode: 'distributed', controllerIP: '10.0.0.5', controllerPort: 9443 }),
    DISTRIBUTED,
  )
  assert.deepEqual(normalizeSingleModeConfig(undefined), { ...DEFAULT_SINGLE_MODE_CONFIG })
  assert.deepEqual(normalizeSingleModeConfig({ RunMode: 'cluster', ControllerConnectionPort: 0 }), {
    ...DEFAULT_SINGLE_MODE_CONFIG,
  })
})

test('normalizeRunMode: 只认 single/distributed，其余（含空串/历史脏值）归 null', () => {
  assert.equal(normalizeRunMode('single'), 'single')
  assert.equal(normalizeRunMode('distributed'), 'distributed')
  for (const bad of ['', 'cluster', null, undefined, 1, {}]) {
    assert.equal(normalizeRunMode(bad), null, `输入 ${String(bad)} 应归 null`)
  }
})

test('normalizeControllerIP / Port: 与主进程同口径（去协议、范围校验）', () => {
  assert.equal(normalizeControllerIP(' http://10.0.0.5/app '), '10.0.0.5')
  assert.equal(normalizeControllerIP(undefined), '')
  assert.equal(normalizeControllerPort('9443'), 9443)
  assert.equal(normalizeControllerPort('0'), null)
  assert.equal(normalizeControllerPort(65536), null)
})
