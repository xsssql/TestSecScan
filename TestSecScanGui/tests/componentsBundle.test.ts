/**
 * componentsBundle.test.ts —— 三端释放/守护模块契约测试（2026-10-03 新增）
 *
 * 运行：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/componentsBundle.test.ts
 *
 * 钉死的契约：
 *   - manifest schema v1 与 TestSecBuild/manifest.go **互为镜像**（字段/schema/校验规则）；
 *   - 释放通道的三态：no-bundle（开发态/老包）→ 首装释放 → 校验通过跳过；损坏必须被重释放；
 *   - 控制器地址解析键 ctl.TcpSec.ListenPort（与控制器 tcp/TcpSecBridge.go 的键一致）；
 *   - 守护退避序列。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import crypto from 'node:crypto'
import {
  BUNDLE_SCHEMA_V1,
  readBundleManifest,
  verifyBundleEntry,
  sha256File,
} from '../electron/eleMain/components/manifest.ts'
import {
  dirWritable,
  resolveReleaseRoot,
  ensureComponentsReleased,
} from '../electron/eleMain/components/release.ts'
import {
  probePort,
  resolveControllerAddr,
  readLogTail,
  BACKOFF_MS,
  ComponentSupervisor,
} from '../electron/eleMain/components/supervisor.ts'

function tmp(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-components-'))
}

function sha256Of(data: Buffer | string): string {
  return crypto.createHash('sha256').update(data).digest('hex')
}

/** 造一个捆绑目录：controller + scanner 两个假二进制 + manifest */
function makeBundle(bundleDir: string, body = 'FAKE-BIN'): void {
  const entries = [
    { name: 'controller', dir: 'Controller', file: 'Controller/TestSecController.exe', size: 0, data: body },
    { name: 'scanner', dir: 'ScanNode', file: 'ScanNode/TestSecScanClient.exe', size: 0, data: body + '-2' },
  ].map((e) => {
    const data = Buffer.from(e.data)
    fs.mkdirSync(path.join(bundleDir, e.dir), { recursive: true })
    fs.writeFileSync(path.join(bundleDir, e.file.replace(/\//g, path.sep)), data)
    return {
      name: e.name,
      dir: e.dir,
      file: e.file,
      version: '1.4.0',
      sha256: sha256Of(data),
      size: data.length,
    }
  })
  fs.writeFileSync(
    path.join(bundleDir, 'manifest.json'),
    JSON.stringify({
      schema: BUNDLE_SCHEMA_V1,
      guiVersion: '1.4.0',
      goos: 'windows',
      goarch: 'amd64',
      components: entries,
    }),
    'utf-8',
  )
}

test('manifest 读写往返 + 坏数据必须被拒绝（与 TestSecBuild/manifest.go 镜像）', () => {
  const bundleDir = tmp()
  makeBundle(bundleDir)
  const m = readBundleManifest(bundleDir)
  assert.equal(m.schema, BUNDLE_SCHEMA_V1)
  assert.equal(m.guiVersion, '1.4.0')
  assert.equal(m.components.length, 2)
  assert.equal(m.components[0].name, 'controller')
  assert.equal(m.components[0].sha256.length, 64)

  // schema 不支持
  const raw = JSON.parse(fs.readFileSync(path.join(bundleDir, 'manifest.json'), 'utf-8'))
  fs.writeFileSync(
    path.join(bundleDir, 'manifest.json'),
    JSON.stringify({ ...raw, schema: 99 }),
    'utf-8',
  )
  assert.throws(() => readBundleManifest(bundleDir), /schema/)

  // 条目字段不完整（sha256 长度错）
  fs.writeFileSync(
    path.join(bundleDir, 'manifest.json'),
    JSON.stringify({ ...raw, schema: BUNDLE_SCHEMA_V1, components: [{ ...raw.components[0], sha256: 'zz' }] }),
    'utf-8',
  )
  assert.throws(() => readBundleManifest(bundleDir), /不完整/)

  // 文件不存在
  assert.throws(() => readBundleManifest(path.join(tmp())), /不存在/)
})

test('verifyBundleEntry：就位 ok / 缺失 missing / 篡改 hash-mismatch', async () => {
  const root = tmp()
  const bundleDir = tmp()
  makeBundle(bundleDir)
  const m = readBundleManifest(bundleDir)
  const entry = m.components[0]

  // 未释放 → missing
  let v = await verifyBundleEntry(root, entry)
  assert.equal(v.ok, false)
  assert.equal(v.reason, 'missing')

  // 释放后 → ok
  fs.mkdirSync(path.join(root, entry.dir), { recursive: true })
  fs.copyFileSync(
    path.join(bundleDir, entry.file.replace(/\//g, path.sep)),
    path.join(root, entry.dir, path.basename(entry.file)),
  )
  v = await verifyBundleEntry(root, entry)
  assert.equal(v.ok, true)

  // 篡改内容（同长度）→ hash-mismatch
  const target = path.join(root, entry.dir, path.basename(entry.file))
  fs.writeFileSync(target, Buffer.from('XXXXXX-FAKE-BIN-XXXXXX'.slice(0, Buffer.from('FAKE-BIN').length + 12)))
  v = await verifyBundleEntry(root, entry)
  assert.equal(v.ok, false)
  assert.equal(v.reason, 'hash-mismatch')
})

test('ensureComponentsReleased：no-bundle → 首装释放 → 跳过 → 损坏重释放', async () => {
  const root = tmp()
  const bundleDir = tmp()

  // ① 无捆绑（开发态/老包）→ no-bundle，不抛错
  let r = await ensureComponentsReleased(root, bundleDir)
  assert.equal(r.outcome, 'no-bundle')

  // ② 首装释放
  makeBundle(bundleDir)
  r = await ensureComponentsReleased(root, bundleDir)
  assert.equal(r.outcome, 'ok')
  assert.deepEqual(r.released.sort(), ['controller', 'scanner'])
  assert.equal(r.releaseRoot, root)
  const ctlBin = path.join(root, 'Controller', 'TestSecController.exe')
  assert.equal(await sha256File(ctlBin), (await readBundleManifest(bundleDir)).components[0].sha256)

  // ③ 再跑：全部 upToDate
  r = await ensureComponentsReleased(root, bundleDir)
  assert.equal(r.released.length, 0)
  assert.deepEqual(r.upToDate.sort(), ['controller', 'scanner'])

  // ④ 目标被删 → 修复重释放；被篡改 → 也重释放
  fs.rmSync(ctlBin)
  const scanBin = path.join(root, 'ScanNode', 'TestSecScanClient.exe')
  fs.writeFileSync(scanBin, Buffer.from('TAMPERED'))
  r = await ensureComponentsReleased(root, bundleDir)
  assert.deepEqual(r.released.sort(), ['controller', 'scanner'])
  assert.equal(await sha256File(scanBin), (await readBundleManifest(bundleDir)).components[1].sha256)
})

test('释放根解析：可写 → 原根；不可写 → 用户配置目录回退', () => {
  const root = tmp()
  assert.equal(dirWritable(root), true)
  assert.equal(resolveReleaseRoot(root), root)
})

test('释放根解析：安装根不可写 → 落到 <用户配置目录>/TestSecScan 且真的建出来', () => {
  // 用"路径被一个文件占住"来制造不可写（Windows 下 chmod 不拦写，文件占位跨平台确定）。
  const parent = tmp()
  const fakeRoot = path.join(parent, 'not-a-dir')
  fs.writeFileSync(fakeRoot, 'occupied')
  assert.equal(dirWritable(fakeRoot), false)

  // 把用户配置目录也指到临时目录，避免触碰真实 %AppData% / ~/.config
  const cfgHome = tmp()
  const oldAppData = process.env.APPDATA
  const oldXdg = process.env.XDG_CONFIG_HOME
  process.env.APPDATA = cfgHome
  process.env.XDG_CONFIG_HOME = cfgHome
  try {
    const got = resolveReleaseRoot(fakeRoot)
    const want = path.join(cfgHome, 'TestSecScan')
    assert.equal(got, want,
      '安装根不可写时必须回退到用户配置目录（旧实现用 Node 的 os.UserConfigDir，该 API 不存在 → 恒为空串 → 回退失效）')
    assert.equal(fs.existsSync(want), true, '回退目录应被创建出来')
    assert.equal(dirWritable(want), true)
  } finally {
    if (oldAppData === undefined) delete process.env.APPDATA
    else process.env.APPDATA = oldAppData
    if (oldXdg === undefined) delete process.env.XDG_CONFIG_HOME
    else process.env.XDG_CONFIG_HOME = oldXdg
  }
})

test('probePort：监听端口 → true；空端口 → false', async () => {
  const server = net.createServer()
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r))
  const addr = server.address() as net.AddressInfo
  assert.equal(await probePort('127.0.0.1', addr.port, 500), true)
  server.close()
  assert.equal(await probePort('127.0.0.1', addr.port, 300), false)
})

test('resolveControllerAddr：解析 ctl.TcpSec.ListenPort + 回环归一 + 默认回退', () => {
  const ctlDir = path.join(tmp(), 'Controller')
  fs.mkdirSync(path.join(ctlDir, 'CtlConfig'), { recursive: true })
  fs.writeFileSync(
    path.join(ctlDir, 'CtlConfig', 'CtlConfig.yaml'),
    'ctl:\n  TcpSec:\n    ListenPort: 0.0.0.0:9443\n',
    'utf-8',
  )
  assert.equal(resolveControllerAddr(ctlDir), '127.0.0.1:9443')
  // 无配置 → 默认 8812
  assert.equal(resolveControllerAddr(path.join(tmp(), 'Controller')), '127.0.0.1:8812')
})

test('readLogTail：取最新日志尾部；无日志目录返回空串', () => {
  const dir = path.join(tmp(), 'Controller')
  fs.mkdirSync(path.join(dir, 'log'), { recursive: true })
  fs.writeFileSync(path.join(dir, 'log', 'a.log'), 'line1\nline2\nline3\n')
  const tail = readLogTail(dir, 2)
  assert.ok(tail.includes('line2') && tail.includes('line3'))
  assert.equal(readLogTail(path.join(tmp(), 'Nothing')), '')
})

test('退避序列契约：5 档递增（失败分类的自动动作依据）', () => {
  assert.equal(BACKOFF_MS.length, 5)
  for (let i = 1; i < BACKOFF_MS.length; i++) {
    assert.ok(BACKOFF_MS[i] > BACKOFF_MS[i - 1], '退避必须递增')
  }
})

test('supervisor 实例化：statuses() 是方法且三端初始 idle（防"字段与方法同名遮蔽"回归）', () => {
  // 2026-10-03 实机踩过：实例字段 statuses(Map) 遮蔽了同名方法 statuses()，
  // 主进程 IPC 一调用就炸，单测因未实例化而漏检。此用例钉死该方法可用。
  const sup = new ComponentSupervisor(os.tmpdir())
  const list = sup.statuses()
  assert.equal(list.length, 3)
  assert.deepEqual(
    list.map((s) => s.name).sort(),
    ['aiagent', 'controller', 'scanner'],
  )
  for (const s of list) {
    assert.equal(s.state, 'idle')
    assert.equal(s.attempts, 0)
  }
  // 停止入口存在且空跑不抛（未拉起任何进程）
  sup.stopAll()
})
