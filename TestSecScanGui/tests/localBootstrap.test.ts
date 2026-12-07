/**
 * tests/localBootstrap.test.ts —— 控制器实例指纹与本地令牌自取单测（2026-10-04）
 *
 * 覆盖 eleMain/components/supervisor.ts 的两个纯 Node 函数：
 *   - readControllerInstance：端口占用时区分"本 Root 残留实例（接管）"与"外部控制器（报错）"
 *   - readLocalBootstrapToken：单机部署 GUI 从本 Root 控制器配置自取引导令牌
 * 运行：node --experimental-strip-types tests/localBootstrap.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import { readControllerInstance, readLocalBootstrapToken } from '../electron/eleMain/components/supervisor.ts'

function tmpRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-boot-'))
}

test('readControllerInstance: 指纹存在且字段完整时返回', () => {
  const root = tmpRoot()
  const dir = path.join(root, 'Controller', 'CtlConfig')
  fs.mkdirSync(dir, { recursive: true })
  fs.writeFileSync(
    path.join(dir, 'instance.json'),
    JSON.stringify({ root, pid: 4321, startedAt: '2026-10-04T07:00:00Z' }),
  )
  const inst = readControllerInstance(root)
  assert.ok(inst)
  assert.equal(inst.pid, 4321)
  assert.equal(inst.root, root)
})

test('readControllerInstance: 无指纹/损坏/字段缺失 → null（端口占用报 port-occupied 的依据）', () => {
  assert.equal(readControllerInstance(tmpRoot()), null, '文件不存在应返回 null')

  const bad = tmpRoot()
  fs.mkdirSync(path.join(bad, 'Controller', 'CtlConfig'), { recursive: true })
  fs.writeFileSync(path.join(bad, 'Controller', 'CtlConfig', 'instance.json'), '{not json')
  assert.equal(readControllerInstance(bad), null, '损坏 JSON 应返回 null')

  const empty = tmpRoot()
  fs.mkdirSync(path.join(empty, 'Controller', 'CtlConfig'), { recursive: true })
  fs.writeFileSync(path.join(empty, 'Controller', 'CtlConfig', 'instance.json'), '{"root":1}')
  assert.equal(readControllerInstance(empty), null, '字段类型不符应返回 null')
})

test('readLocalBootstrapToken: 能读到 ctl.TcpSec.BootstrapToken（含 GUI 侧同款默认端口文件的其它键）', () => {
  const dir = tmpRoot()
  fs.mkdirSync(path.join(dir, 'CtlConfig'), { recursive: true })
  fs.writeFileSync(
    path.join(dir, 'CtlConfig', 'CtlConfig.yaml'),
    'ctl:\n  TcpKey: "abc"\n  TcpSec:\n    ListenPort: 0.0.0.0:8812\n    BootstrapToken: "tss1_abc123"\n',
  )
  assert.equal(readLocalBootstrapToken(dir), 'tss1_abc123')
})

test('readLocalBootstrapToken: 配置缺失/令牌为空 → 空串（自取轮询继续等）', () => {
  assert.equal(readLocalBootstrapToken(tmpRoot()), '')

  const dir = tmpRoot()
  fs.mkdirSync(path.join(dir, 'CtlConfig'), { recursive: true })
  fs.writeFileSync(path.join(dir, 'CtlConfig', 'CtlConfig.yaml'), 'ctl:\n  TcpSec:\n    BootstrapToken: ""\n')
  assert.equal(readLocalBootstrapToken(dir), '', '空值令牌应返回空串')
})
