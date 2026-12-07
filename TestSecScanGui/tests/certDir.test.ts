/**
 * certDir.test.ts —— GUI 证书目录归拢与迁移（2026-09-22 新增）
 *
 * 与 Go 侧 `TestSecTcpSec/tcpsec/certdir_test.go` 同构：四端证书统一到
 * `<运行目录>/certs/<服务>/`，历史默认值（GUI 为 `GuiConfig/certs`）必须被识别为
 * "未自定义"并把旧目录搬过去。迁移失败不会报错，只会让本机被当成"首次注册"重新生成证书，
 * 所以这条必须由测试钉死。
 */

import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { certDirRel, resolveCertDir, migrateLegacyCertDir } from '../electron/eleMain/certDir.ts'

function tmpRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-certdir-'))
}

test('certDirRel：目录命名契约 certs/<服务>（四端共享，改了要四端同步）', () => {
  assert.equal(certDirRel('gui'), 'certs/gui')
  assert.equal(certDirRel('scannode'), 'certs/scannode')
  assert.equal(certDirRel('aiagent'), 'certs/aiagent')
  assert.equal(certDirRel('tcpsec'), 'certs/tcpsec')
})

test('resolveCertDir：空配置 → <运行目录>/certs/gui', () => {
  const root = tmpRoot()
  assert.equal(resolveCertDir(root, '', 'gui', ['GuiConfig/certs']), path.join(root, 'certs', 'gui'))
})

test('resolveCertDir：历史默认值被识别为未自定义，并把旧目录整体迁移过去', () => {
  const root = tmpRoot()
  const oldDir = path.join(root, 'GuiConfig', 'certs')
  fs.mkdirSync(oldDir, { recursive: true })
  fs.writeFileSync(path.join(oldDir, 'node.key'), 'NODE-KEY')

  const got = resolveCertDir(root, 'GuiConfig/certs', 'gui', ['GuiConfig/certs'])
  const want = path.join(root, 'certs', 'gui')
  assert.equal(got, want)

  // ① 证书文件必须还在（内容不变）—— 丢了就等于本机要重新注册
  assert.equal(fs.readFileSync(path.join(want, 'node.key'), 'utf8'), 'NODE-KEY')
  // ② 是 rename 而不是 copy：旧目录不该继续存在
  assert.equal(fs.existsSync(oldDir), false)
})

test('resolveCertDir：新目录已存在时不得被旧目录覆盖', () => {
  const root = tmpRoot()
  const newDir = path.join(root, 'certs', 'gui')
  fs.mkdirSync(newDir, { recursive: true })
  fs.writeFileSync(path.join(newDir, 'node.key'), 'NEW-KEY')
  const oldDir = path.join(root, 'GuiConfig', 'certs')
  fs.mkdirSync(oldDir, { recursive: true })
  fs.writeFileSync(path.join(oldDir, 'node.key'), 'OLD-KEY')

  resolveCertDir(root, '', 'gui', ['GuiConfig/certs'])

  assert.equal(fs.readFileSync(path.join(newDir, 'node.key'), 'utf8'), 'NEW-KEY')
  assert.equal(fs.existsSync(oldDir), true, '新目录已存在时不应动旧目录')
})

test('resolveCertDir：自定义相对目录按运行目录解析（修掉相对 CWD 漂移）', () => {
  const root = tmpRoot()
  assert.equal(resolveCertDir(root, 'mycerts/gui', 'gui', ['GuiConfig/certs']), path.join(root, 'mycerts', 'gui'))
})

// 生产调用点传的是 `getYaml('config.TcpSec.CertDir', certDirRel('gui'))` 的兜底值 ——
// YAML 里没有该键时拿到的正是**新默认值**（非空）。它必须与空串一样被当成"未自定义"，
// 否则迁移分支永不执行、本机身份不连续（回归：2026-09-22 控制器侧因此重新生成了一套 CA）。
test('resolveCertDir：新默认值本身也要触发迁移（回归 2026-09-22）', () => {
  const root = tmpRoot()
  const oldDir = path.join(root, 'GuiConfig', 'certs')
  fs.mkdirSync(oldDir, { recursive: true })
  fs.writeFileSync(path.join(oldDir, 'node.key'), 'NODE-KEY')

  const got = resolveCertDir(root, certDirRel('gui'), 'gui', ['GuiConfig/certs'])
  const want = path.join(root, 'certs', 'gui')
  assert.equal(got, want)
  assert.equal(fs.readFileSync(path.join(want, 'node.key'), 'utf8'), 'NODE-KEY', '传新默认值时旧目录也必须被迁移')
  assert.equal(fs.existsSync(oldDir), false, '迁移应是 rename')
})

test('resolveCertDir：真正的自定义相对路径不得搬动历史目录', () => {
  const root = tmpRoot()
  const oldDir = path.join(root, 'GuiConfig', 'certs')
  fs.mkdirSync(oldDir, { recursive: true })

  assert.equal(resolveCertDir(root, 'myown/certs', 'gui', ['GuiConfig/certs']), path.join(root, 'myown', 'certs'))
  assert.equal(fs.existsSync(oldDir), true, '自定义路径不得搬动历史目录')
})

test('resolveCertDir：绝对路径原样使用，不迁移', () => {
  const root = tmpRoot()
  const abs = path.join(tmpRoot(), 'explicit')
  assert.equal(resolveCertDir(root, abs, 'gui', ['GuiConfig/certs']), abs)
})

test('migrateLegacyCertDir：旧目录不存在时静默不动（不得抛错）', () => {
  const root = tmpRoot()
  assert.doesNotThrow(() => migrateLegacyCertDir(root, path.join(root, 'certs', 'gui'), ['GuiConfig/certs']))
  assert.equal(fs.existsSync(path.join(root, 'certs', 'gui')), false)
})
