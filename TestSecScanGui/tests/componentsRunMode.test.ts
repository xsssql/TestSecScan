/**
 * tests/componentsRunMode.test.ts —— 运行模式/控制器地址口径单测（2026-10-04，2026-11-02 扩展）
 *
 * 覆盖 eleMain/components/runMode.ts：
 *   - 单机部署拉起三端、分布式不拉起；
 *   - 历史脏值一律归 null（调用方兜底 single）；
 *   - 本端镜像的读取与连接目标解析（分布式读镜像、单机沿引导写入的 config.IPAdd/Port）。
 * 运行：node --experimental-strip-types tests/componentsRunMode.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  CONTROLLER_IP_KEY,
  CONTROLLER_PORT_KEY,
  RUN_MODE_KEY,
  normalizeControllerIP,
  normalizeControllerPort,
  normalizeRunMode,
  readLocalRuntimeConfig,
  resolveControllerTarget,
  shouldAutoStartNodes,
} from '../electron/eleMain/components/runMode.ts'

test('normalizeRunMode: 合法值原样返回', () => {
  assert.equal(normalizeRunMode('single'), 'single')
  assert.equal(normalizeRunMode('distributed'), 'distributed')
})

test('normalizeRunMode: 非法值/脏值归 null（含历史 bug 写入的 127.0.0.1）', () => {
  for (const bad of [undefined, null, '', '127.0.0.1', 'cluster', 'SINGLE', 1, true, {}]) {
    assert.equal(normalizeRunMode(bad), null, `输入 ${String(bad)} 应归 null`)
  }
})

test('shouldAutoStartNodes: 单机部署拉起，分布式不拉起', () => {
  assert.equal(shouldAutoStartNodes('single'), true)
  assert.equal(shouldAutoStartNodes('distributed'), false)
})

test('normalizeControllerIP: 去空白/协议/路径，保留 IPv6 方括号', () => {
  assert.equal(normalizeControllerIP(' 10.0.0.5 '), '10.0.0.5')
  assert.equal(normalizeControllerIP('http://10.0.0.5/abc'), '10.0.0.5')
  assert.equal(normalizeControllerIP('https://controller.example.com:9443/x?y=1'), 'controller.example.com:9443')
  assert.equal(normalizeControllerIP('[::1]'), '[::1]')
  for (const bad of [undefined, null, 123, {}]) assert.equal(normalizeControllerIP(bad), '')
})

test('normalizeControllerPort: 只认 1..65535 的整数', () => {
  assert.equal(normalizeControllerPort(8812), 8812)
  assert.equal(normalizeControllerPort('9443'), 9443)
  assert.equal(normalizeControllerPort(' 8812 '), 8812)
  for (const bad of [undefined, null, '', 'abc', 0, -1, 65536, 88.5, {}]) {
    assert.equal(normalizeControllerPort(bad), null, `输入 ${String(bad)} 应归 null`)
  }
})

test('readLocalRuntimeConfig: 读本端镜像三键，缺失保持空值（由调用方兜底）', () => {
  const store: Record<string, unknown> = {
    [RUN_MODE_KEY]: 'distributed',
    [CONTROLLER_IP_KEY]: '10.0.0.5',
    [CONTROLLER_PORT_KEY]: 9443,
  }
  const get = (key: string, def: unknown): unknown => (key in store ? store[key] : def)
  assert.deepEqual(readLocalRuntimeConfig(get), {
    runMode: 'distributed',
    controllerIP: '10.0.0.5',
    controllerPort: 9443,
  })

  const empty = readLocalRuntimeConfig((_key, def) => def)
  assert.deepEqual(empty, { runMode: 'single', controllerIP: '', controllerPort: 0 })

  const boom = (): unknown => { throw new Error('config unavailable') }
  assert.deepEqual(readLocalRuntimeConfig(boom), { runMode: 'single', controllerIP: '', controllerPort: 0 })
})

test('resolveControllerTarget: 单机模式不受镜像影响，沿用 config.IPAdd/Port', () => {
  const target = resolveControllerTarget(
    { runMode: 'single', controllerIP: '10.0.0.5', controllerPort: 9443 },
    { ip: '127.0.0.1', port: '8813' },
  )
  assert.deepEqual(target, { ip: '127.0.0.1', port: '8813' },
    '单机模式必须连本地控制器引导写入的地址（端口自动改配时以它为准）')
})

test('resolveControllerTarget: 分布式模式读本端镜像（这就是重启后能连上远程控制器的关键）', () => {
  const target = resolveControllerTarget(
    { runMode: 'distributed', controllerIP: '10.0.0.5', controllerPort: 9443 },
    { ip: '127.0.0.1', port: '8812' },
  )
  assert.deepEqual(target, { ip: '10.0.0.5', port: '9443' })
})

test('resolveControllerTarget: 分布式但镜像缺失时回落 config.IPAdd/Port（不冲掉手工配置）', () => {
  const target = resolveControllerTarget(
    { runMode: 'distributed', controllerIP: '', controllerPort: 0 },
    { ip: '192.168.1.9', port: '8812' },
  )
  assert.deepEqual(target, { ip: '192.168.1.9', port: '8812' })
})

test('resolveControllerTarget: 分布式只有 IP（手工编辑缺端口）时补默认 8812', () => {
  const target = resolveControllerTarget(
    { runMode: 'distributed', controllerIP: '10.0.0.5', controllerPort: 0 },
    { ip: '127.0.0.1', port: '8813' },
  )
  assert.deepEqual(target, { ip: '10.0.0.5', port: '8812' })
})
