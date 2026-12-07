/**
 * tests/bootArgs.test.ts —— GUI 启动参数解析单测（2026-10-08；2026-10-09 补开发态）
 *
 * 覆盖 eleMain/bootArgs.ts：
 *   · --debug / -d / --no-components / --skip-components / --skip-nodes / --tss-debug
 *     一律等价为 debug=true；其余参数（含 Electron 自身开关、project path、用户误输入）一概不误判；
 *   · 开发态（VITE_DEV_SERVER_URL / 未打包）**默认也跳过拉起三端**（用户 2026-10-09 需求：
 *     开发时不必每次记得加 --debug）；
 *   · 开发态的逃生门（--components / TSS_COMPONENTS_DIR）与 --debug 的优先级。
 *
 * 运行：node --experimental-strip-types tests/bootArgs.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { parseBootFlags, isDevRuntime, DEBUG_MODE_HINT, DEV_MODE_HINT } from '../electron/eleMain/bootArgs.ts'

test('parseBootFlags: 任一别名都开启调试模式', () => {
  for (const flag of ['--debug', '-d', '--no-components', '--skip-components', '--skip-nodes', '--tss-debug']) {
    assert.equal(parseBootFlags([flag]).debug, true, `${flag} 应开启调试模式`)
  }
})

test('parseBootFlags: 大小写与前后空格容错（用户手敲 e:\\> 容易带空格）', () => {
  assert.equal(parseBootFlags(['  --DEBUG  ']).debug, true)
  assert.equal(parseBootFlags(['--No-Components']).debug, true)
})

test('parseBootFlags: 无参数/无关参数 → 不开启', () => {
  const cases: string[][] = [
    [],
    ['Q:\\app\\TestSecScan.exe'],
    ['--inspect=9229'],          // Electron/Node 自身开关不得被误判
    ['--remote-debugging-port=9222'],
    ['--'],
    ['debug'],                   // 缺少前缀的裸词不算（否则目录名/路径里出现 debug 就中招）
    ['--debugging'],             // 前缀相似但不同名
  ]
  for (const argv of cases) {
    assert.equal(parseBootFlags(argv).debug, false, `${JSON.stringify(argv)} 不应开启调试模式`)
  }
})

test('parseBootFlags: 与其它参数混排也能识别；非数组入参退化为不开', () => {
  assert.equal(parseBootFlags(['x.exe', '--debug', '--foo']).debug, true)
  assert.equal(parseBootFlags(undefined as unknown as string[]).debug, false)
  assert.equal(parseBootFlags([null as unknown as string, '--debug']).debug, true, '含 null 项不应抛，且仍能识别')
  assert.equal(parseBootFlags([null as unknown as string]).debug, false)
})

test('DEBUG_MODE_HINT 说明本次不会拉起三端（写进日志的那句话）', () => {
  assert.ok(DEBUG_MODE_HINT.includes('调试模式'))
  for (const name of ['控制器', '扫描节点', 'AiAgent']) {
    assert.ok(DEBUG_MODE_HINT.includes(name), `提示语应点名 ${name}`)
  }
})

// ───────────────── 开发态（2026-10-09 新增需求） ─────────────────
// 用户原话：`pnpm run dev` 时不想 GUI 自动拉取控制器/扫描节点/AiAgent，
// 每次启动画面一片"可执行文件缺失"（三端二进制根本不在 GuiRoot 下），把界面问题淹掉。

test('isDevRuntime：dev server 地址非空 / 未打包 ⇒ 开发态；信息缺失按"已打包"（保守）', () => {
  assert.equal(isDevRuntime({ devServerUrl: 'http://localhost:5173/' }), true)
  assert.equal(isDevRuntime({ isPackaged: false }), true)
  assert.equal(isDevRuntime({ isPackaged: false, devServerUrl: 'http://127.0.0.1:5173/' }), true)
  // 打包态
  assert.equal(isDevRuntime({ isPackaged: true }), false)
  assert.equal(isDevRuntime({ isPackaged: true, devServerUrl: '' }), false)
  // 探测不到（undefined / 空对象 / 根本没传）：一律按已打包 —— 绝不因"不知道"就少做事
  assert.equal(isDevRuntime(undefined), false)
  assert.equal(isDevRuntime({}), false)
  assert.equal(isDevRuntime({ devServerUrl: '   ' }), false, '纯空白 devServerUrl 不算开发态')
})

test('parseBootFlags：开发态默认跳过拉起三端（不必记得加 --debug）', () => {
  for (const env of [{ devServerUrl: 'http://localhost:5173/' }, { isPackaged: false }]) {
    const f = parseBootFlags(['Q:\\app\\electron.exe'], env)
    assert.equal(f.dev, true, `${JSON.stringify(env)} 应判为开发态`)
    assert.equal(f.debug, false, '开发态不等于"用户带了调试参数"（两者要能分辨，日志/文案才说得准）')
    assert.equal(f.skipComponents, true, '开发态必须跳过拉起三端')
  }
})

test('parseBootFlags：打包态行为零变化（生产不受影响）', () => {
  const f = parseBootFlags(['Q:\\app\\TestSecScan.exe'], { isPackaged: true })
  assert.equal(f.dev, false)
  assert.equal(f.skipComponents, false, '打包态无参数时必须照常拉起三端')
  assert.equal(parseBootFlags(['Q:\\app\\TestSecScan.exe'], { isPackaged: true }).forceComponents, false)
})

test('parseBootFlags：开发态逃生门 —— --components / TSS_COMPONENTS_DIR 照常拉起', () => {
  const dev = { devServerUrl: 'http://localhost:5173/' }
  for (const flag of ['--components', '--with-components']) {
    const f = parseBootFlags([flag], dev)
    assert.equal(f.forceComponents, true, `${flag} 应开启逃生门`)
    assert.equal(f.skipComponents, false, `带 ${flag} 时开发态也要照常拉起三端`)
  }
  // TSS_COMPONENTS_DIR = "指向一次实包产物调试"（components/index.ts 既有口径）⇒ 显然要真跑三端
  const f2 = parseBootFlags([], { ...dev, componentsDir: 'D:\\stage\\components' })
  assert.equal(f2.forceComponents, true)
  assert.equal(f2.skipComponents, false)
  // 空值不算逃生门（避免"变量设成空串"被误读成"要跑三端"）
  const f3 = parseBootFlags([], { ...dev, componentsDir: '  ' })
  assert.equal(f3.forceComponents, false)
  assert.equal(f3.skipComponents, true)
})

test('parseBootFlags：--debug 永远赢（用户显式说不跑，逃生门也不生效）', () => {
  const f = parseBootFlags(['--components', '--debug'], { devServerUrl: 'http://localhost:5173/' })
  assert.equal(f.debug, true)
  assert.equal(f.skipComponents, true, '--debug 与逃生门同时出现时应跳过拉起')
})

test('parseBootFlags：开发态下无关参数不会误开逃生门', () => {
  const dev = { isPackaged: false }
  for (const argv of [[], ['--inspect=9229'], ['debug'], ['components'], ['--component']]) {
    assert.equal(parseBootFlags(argv, dev).forceComponents, false, `${JSON.stringify(argv)} 不应开启逃生门`)
  }
})

test('DEV_MODE_HINT：说明原因并点出逃生门（排障时知道怎么恢复三端）', () => {
  assert.ok(DEV_MODE_HINT.includes('开发模式'))
  for (const name of ['控制器', '扫描节点', 'AiAgent']) {
    assert.ok(DEV_MODE_HINT.includes(name), `提示语应点名 ${name}`)
  }
  assert.ok(DEV_MODE_HINT.includes('--components'), '逃生门之一（启动参数）未写进提示语')
  assert.ok(DEV_MODE_HINT.includes('TSS_COMPONENTS_DIR'), '逃生门之二（环境变量）未写进提示语')
})
