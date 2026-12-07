/**
 * tests/guiRegisterWiring.test.ts —— GUI「注册到控制器」接线护栏（2026-11-02，2026-11-10 改口径）
 *
 * 这条链路任何一环断开都是**静默失效**：按钮点了没反应、注册了但重启又要求重填、
 * 或者旧证书还在导致根本没向新控制器注册。2026-11-10 起「注册」与「切到分布式」是
 * **同一套动作**（复用 components:apply-run-mode 的 applyRuntimeMode），因此这里同时钉：
 *   ① 注册 IPC 必须先校验口令、再换证书、最后落盘（顺序见 singleModeConfigWiring.test.ts）；
 *   ② TcpSecManager.reenroll 失败必须回滚旧证书（不能把能用的连接弄断）。
 *
 * 运行：node --experimental-strip-types tests/guiRegisterWiring.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'

const read = (rel: string): string => readFileSync(new URL(rel, import.meta.url), 'utf8')
const vue = read('../src/components/ScanSetting.vue')
const components = read('../electron/eleMain/components/index.ts')
const main = read('../electron/main.ts')
const preload = read('../electron/preload.ts')
const sec = read('../electron/eleMain/TcpSecClient.ts')

test('设置页：分布式模式才显示口令输入，注册按钮走同一套切换 IPC', () => {
  // pendingDistributed：选了分布式但还没切成功时表单必须继续显示 —— 那是用户唯一的补救入口，
  // 藏起来 = 缺口令时再也切不过去（死锁）。
  assert.ok(/v-if="set\.SingleModeConfig\.RunMode === 'distributed' \|\| pendingDistributed"/.test(vue),
    '注册口令/按钮必须在分布式模式（或待完成分布式）时显示')
  assert.ok(vue.includes('v-model="registerToken"'), '缺少注册口令输入')
  assert.ok(vue.includes('componentsApplyRunMode'), '注册按钮必须走 components:apply-run-mode')
  assert.ok(!vue.includes('componentsRegisterController'), '不得再走独立的注册 IPC（会绕过三端启停）')
  assert.ok(vue.includes('ScanSetting.Register.TokenLabel'), '缺少注册口令文案键')
})

test('主进程：注册 IPC 复用 applyRuntimeMode（口令校验 + 换证书 + 落盘一并由它完成）', () => {
  const handler = components.slice(
    components.indexOf("ipcMain.handle('components:register-controller'"),
    components.indexOf("ipcMain.handle('components:register-controller'") + 900,
  )
  assert.ok(handler.includes('applyRuntimeMode'), '注册 IPC 必须复用 applyRuntimeMode')
  assert.ok(/mode:\s*'distributed'/.test(handler), '注册语义固定为切换到 distributed')
  assert.ok(components.includes('isValidEnrollToken(token)'), 'applyRuntimeMode 必须校验口令格式')
  assert.ok(components.includes("setYaml('config.TcpSec.EnrollToken', token)"),
    '切换/注册必须把口令写进 GUI 配置文件（下次启动仍能重注册）')
  assert.ok(components.includes('CONTROLLER_IP_KEY') && components.includes('CONTROLLER_PORT_KEY'),
    '地址落盘必须走 runMode.ts 的统一键名常量')
})

test('main.ts：注册回调会强制换证书，重连由 components 在正确时机触发', () => {
  assert.ok(main.includes('registerGuiToController'), 'main.ts 未接 registerGuiToController')
  assert.ok(main.includes('reenrollController: async ({ ip, port, token })'), 'initComponents 未注入 reenrollController')
  assert.ok(main.includes('reconnect: () =>'), 'initComponents 未注入 reconnect')
  assert.ok(/if \(tcpClient\.isConnected\(\)\) tcpClient\.disconnect\(\);\s*\n\s*else tcpClient\.connect\(\)/.test(main),
    'reconnect 注入必须"已连接则断开、未连接则立即连"（避免两条连接竞争同一个 client）')
})

test('TcpSecManager：reenroll 临时移走旧证书并在失败时回滚', () => {
  const i = sec.indexOf('async reenroll()')
  assert.ok(i >= 0, '缺少 TcpSecManager.reenroll')
  const body = sec.slice(i, i + 1400)
  assert.ok(body.includes('const backup = (p: string)'), '缺少证书备份逻辑')
  assert.ok(/renameSync\(bak, src\)/.test(body), '注册失败必须回滚旧证书')
  assert.ok(body.includes('await this.enroll()'), 'reenroll 必须真正执行 enroll')
})

test('preload：渲染层可调用切换/注册并读取已保存口令', () => {
  assert.ok(preload.includes('componentsApplyRunMode'), 'preload 未暴露 componentsApplyRunMode')
  assert.ok(preload.includes("'components:apply-run-mode'"), 'preload 未接线 apply-run-mode IPC')
  assert.ok(preload.includes("'components:get-runtime-config'"), 'preload 未提供运行配置读取（含口令回显）')
})
