/**
 * tests/componentsDeployMode.test.ts —— 部署模式本地镜像口径单测（2026-10-19）
 *
 * 覆盖 eleMain/components/deployMode.ts：只有显式真值才算内网部署（默认互联网部署），
 * 读配置异常时按放行处理（不能因为一个坏键就把用户升级/核对能力永久关掉）。
 * 运行：node --experimental-strip-types tests/componentsDeployMode.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'
import { normalizeIntranetDeploy, readIntranetDeploy, INTRANET_DEPLOY_KEY } from '../electron/eleMain/components/deployMode.ts'

test('normalizeIntranetDeploy: 显式真值才算内网部署', () => {
  for (const on of [true, 'true', 1, '1']) {
    assert.equal(normalizeIntranetDeploy(on), true, `输入 ${String(on)} 应判为内网部署`)
  }
})

test('normalizeIntranetDeploy: 缺失/脏值一律按互联网部署（默认）', () => {
  for (const off of [undefined, null, false, 'false', 0, '', 'internet', {}, []]) {
    assert.equal(normalizeIntranetDeploy(off), false, `输入 ${String(off)} 应判为互联网部署`)
  }
})

test('readIntranetDeploy: 读的是本地镜像键，异常时放行（按互联网部署）', () => {
  const seen: string[] = []
  const get = (key: string, def: unknown): unknown => {
    seen.push(key)
    return def
  }
  assert.equal(readIntranetDeploy(get), false)
  assert.deepEqual(seen, [INTRANET_DEPLOY_KEY])
  assert.equal(INTRANET_DEPLOY_KEY, 'config.IntranetDeploy')

  const boom = (): unknown => {
    throw new Error('config unavailable')
  }
  assert.equal(readIntranetDeploy(boom), false)
})

test('readIntranetDeploy: 显式开启时读回 true', () => {
  assert.equal(readIntranetDeploy(() => true), true)
})

// ── 源码级接线护栏（2026-10-19）：这几处被改回去时**不会报错**，只会静默地又开始连用户中心 ──

test('设置页：部署模式必须是布尔单选项（默认互联网部署）且保存时镜像到本端', () => {
  const vue = readFileSync(new URL('../src/components/ScanSetting.vue', import.meta.url), 'utf8')
  // 布尔取值必须走 :value 绑定 —— 写成 value="false" 拿到的是字符串 "false"，
  // 传回控制器时 JSON 里变成字符串，Go 侧 bool 解析失败会静默回落到默认值（互联网部署）
  assert.ok(vue.includes(':value="false"') && vue.includes(':value="true"'),
    '部署模式单选项必须用 :value 绑定布尔值')
  assert.ok(vue.includes('v-model="set.IntranetDeploy"'), '部署模式单选项必须绑定 set.IntranetDeploy')
  assert.ok(vue.includes('IntranetDeploy: false'), '默认值必须是互联网部署（IntranetDeploy=false）')
  assert.ok(vue.includes('componentsSetIntranetDeploy') && vue.includes('set.IntranetDeploy'),
    '保存配置时必须把部署模式镜像到本端 config.yaml（主进程据此决定是否注册升级检查/三端核对）')
})

test('主进程：升级检查与三端核对都必须按部署模式跳过', () => {
  const update = readFileSync(new URL('../electron/eleMain/update/ipcUpdate.ts', import.meta.url), 'utf8')
  const selfpush = readFileSync(new URL('../electron/eleMain/selfpush/scheduler.ts', import.meta.url), 'utf8')
  assert.ok(update.includes('readIntranetDeploy'), '升级定时检查必须按部署模式跳过（内网部署下不注册定时器）')
  assert.ok(selfpush.includes('readIntranetDeploy'), '三端一致性核对必须按部署模式跳过')
})
