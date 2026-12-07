/**
 * 四端版本号「运行期取值」护栏（2026-10-12）
 *
 * 由来（真实事故）：`TestSecBuild --version 1.4.0` 构建出的包，界面（关于弹窗/启动画面）
 * 仍显示 1.0.0 —— 因为版本号只注入到**产物**（三端二进制的 -ldflags -X、GUI 的
 * app.getVersion()、包内 components/manifest.json），而界面读的是渲染层
 * `src/components/js/utils/appVersions.ts` 里硬编码的 1.0.0 表。
 *
 * 本护栏直接**跑真实实现** `electron/eleMain/components/appVersions.ts`（纯 Node，不 import
 * electron），覆盖口径与降级路径；接线部分（IPC/preload/启动调用/computed）在
 * tests/aboutDialog.test.ts 里以源码级断言钉住（Electron 无法在 Node 里起）。
 *
 * 跑法（import 链路含**无扩展名**相对导入 './manifest'，故需带上解析钩子，同 componentsBundle.test.ts）：
 *   cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/appVersionsRuntime.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { buildAppVersions } from '../electron/eleMain/components/appVersions.ts'

let seq = 0

/** 造一个只含 manifest.json 的临时目录（清理用非递归 unlink+rmdir，避开本机 RemoveAll 慢） */
function withManifest(manifest: unknown | null, fn: (dir: string) => void): void {
  const dir = path.join(os.tmpdir(), `tss-appver-${process.pid}-${seq++}`)
  fs.mkdirSync(dir, { recursive: true })
  try {
    if (manifest !== null) {
      fs.writeFileSync(path.join(dir, 'manifest.json'), JSON.stringify(manifest), 'utf-8')
    }
    fn(dir)
  } finally {
    const file = path.join(dir, 'manifest.json')
    if (fs.existsSync(file)) fs.unlinkSync(file)
    fs.rmdirSync(dir)
  }
}

/** 一条合法组件条目（sha256 必须 64 位 hex —— readBundleManifest 会校验） */
const entry = (name: string, version: string) => ({
  name, dir: name === 'scanner' ? 'ScanNode' : name, file: `${name}/bin`, version,
  sha256: 'a'.repeat(64), size: 1,
})

const manifest = (components: unknown[], guiVersion = '1.4.0') => ({
  schema: 1, guiVersion, goos: 'windows', goarch: 'amd64', components,
})

test('A. 有包内清单：三端取清单里的 version，GUI 取 app.getVersion()（升级链路同口径）', () => {
  withManifest(manifest([entry('controller', '1.4.0'), entry('scanner', '1.4.0'), entry('aiagent', '1.4.0')]), (dir) => {
    const v = buildAppVersions('1.4.0', dir)
    assert.deepEqual(
      { gui: v.gui, controller: v.controller, scanner: v.scanner, aiagent: v.aiagent, source: v.source },
      { gui: '1.4.0', controller: '1.4.0', scanner: '1.4.0', aiagent: '1.4.0', source: 'bundle' },
      '正常出包时四端恒等于注入的 VERSION',
    )
  })
})

test('B. 组件被单独替换过（清单版本与 GUI 不同）⇒ 如实显示清单里的真实版本，不强行统一', () => {
  // 运维手工换过 scan 节点二进制的场景：界面必须如实反映，否则自动升级判断会失真
  withManifest(manifest([entry('controller', '1.4.0'), entry('scanner', '1.3.9'), entry('aiagent', '1.4.0')], '1.4.0'), (dir) => {
    const v = buildAppVersions('1.4.0', dir)
    assert.equal(v.scanner, '1.3.9')
    assert.equal(v.controller, '1.4.0')
  })
})

test('C. GUI 版本以 app.getVersion() 为准（不用清单里的 guiVersion，避免两处口径打架）', () => {
  withManifest(manifest([entry('controller', '9.9.9')], '0.0.1'), (dir) => {
    const v = buildAppVersions('1.4.0', dir)
    assert.equal(v.gui, '1.4.0')
  })
})

test('D. 清单缺失 / 不合法 ⇒ 四端回落 GUI 版本，source=app（开发态与老包）', () => {
  // ① 目录里没有 manifest.json
  withManifest(null, (dir) => {
    const v = buildAppVersions('1.0.0', dir)
    assert.deepEqual([v.gui, v.controller, v.scanner, v.aiagent, v.source],
      ['1.0.0', '1.0.0', '1.0.0', '1.0.0', 'app'])
  })
  // ② bundleDir 为 null（开发态：bundleDir() 拿不到）
  const v2 = buildAppVersions('1.0.0', null)
  assert.equal(v2.source, 'app')
  assert.equal(v2.aiagent, '1.0.0')
  // ③ schema 不被支持（老包）→ 回落而不是抛错
  withManifest({ schema: 2, guiVersion: '1.4.0', goos: 'windows', goarch: 'amd64', components: [entry('controller', '1.4.0')] }, (dir) => {
    assert.equal(buildAppVersions('1.0.0', dir).source, 'app')
  })
  // ④ 清单条目字段不完整（手工改坏）→ 回落而不是抛错
  withManifest({ schema: 1, guiVersion: '1.4.0', goos: 'windows', goarch: 'amd64', components: [{ name: 'controller' }] }, (dir) => {
    assert.equal(buildAppVersions('1.0.0', dir).source, 'app')
  })
})

test('E. 清单条目 version 为空 ⇒ 该端回落 GUI 版本（界面不留空白）', () => {
  withManifest(manifest([entry('controller', ''), entry('scanner', '1.4.0'), entry('aiagent', '1.4.0')]), (dir) => {
    const v = buildAppVersions('1.4.0', dir)
    assert.equal(v.controller, '1.4.0')
    assert.equal(v.scanner, '1.4.0')
  })
})
