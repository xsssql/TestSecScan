/**
 * tests/developerMode.test.ts —— 「开发者模式」接线护栏（2026-10-09）
 *
 * 由来（用户需求）：
 *   ① 开发模式（`pnpm run dev`）下才弹出 F12 调试窗口；
 *   ② 「设置 > 运行配置 > 开发者模式」开关在**开发模式**下默认打开，编译版首次运行默认关闭，
 *      之后完全跟随用户设置；
 *   ③ 打开开关 → 显示 F12，关闭 → 关掉 F12；
 *   ④ 打开开关 → 控制器 / 扫描节点 / AiAgent 日志级别降为 debug，且 debug 日志**实时**显示在
 *      「日志 > 日志信息」。
 *
 * 本文件钉的是**接线与默认值语义**（谁调谁、缺省怎么算），不是视觉：
 * 少一条分支、把"开发态默认"写成固定 false、或让 debug 日志顺手点亮底部状态栏，
 * 都不会让构建或既有单测变红 —— 只有源码级断言拦得住（与仓库既有多条"接线护栏"同思路）。
 *
 * 运行：node --experimental-strip-types tests/developerMode.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

/** 剥掉 // 与块注释后再判：否则断言会被自己写的注释满足（仓库踩过的坑，见 CLAUDE.md 20.13） */
function stripComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1')
}

// 源码快照声明在所有用例之前（const 暂时性死区：放到用例后面会在前面就被引用）
const mainTs = read('../electron/main.ts')
const ipcTs = read('../electron/eleMain/Ipchandlers.ts')
const preloadTs = read('../electron/preload.ts')
const globalDts = read('../src/types/global.d.ts')
const windowMgrTs = read('../electron/eleMain/Windowmanager.ts')
const scanSetting = stripComments(read('../src/components/ScanSetting.vue'))
const statusBar = stripComments(read('../src/components/StatusBar.vue'))
const scanLogTs = stripComments(read('../src/components/ScanLog.vue'))
const cnLang = JSON.parse(read('../GuiConfig/language/cn.json')) as any
const enLang = JSON.parse(read('../GuiConfig/language/en.json')) as any

test('开发态判定：主进程提供 isDevMode（与 bootArgs.isDevRuntime 同口径）', () => {
  assert.match(ipcTs, /ipcMain\.handle\('isDevMode'/, '主进程未注册 isDevMode IPC')
  assert.match(ipcTs, /ipcMain\.handle\('isDevMode'[\s\S]{0,240}app\.isPackaged/,
    'isDevMode 必须按 app.isPackaged 判定（打包态=非开发态）')
  assert.ok(preloadTs.includes("invoke('isDevMode')"), 'preload 未暴露 isDevMode')
  assert.match(globalDts, /isDevMode:\s*\(\)\s*=>\s*Promise<boolean>/, '渲染层类型声明缺失 isDevMode')
})

test('F12：开发态才自动弹，且让位于"用户显式关过"的本机标记', () => {
  const open = /if\s*\(!app\.isPackaged\s*&&\s*!getYamlRaw\('DeveloperModeUserSet'\)\)\s*\{[\s\S]{0,120}openDevTools\(\)/
  assert.match(windowMgrTs, open,
    '开发态自动弹 F12 必须同时检查 DeveloperModeUserSet 标记 —— 否则会出现"刚弹出又被关掉"的闪烁')
})

test('开关默认值：用户没设置过时由开发态决定，设置过则完全跟随保存值', () => {
  assert.ok(scanSetting.includes('applyDeveloperModeDefault'),
    '缺少默认值校正入口（开发态默认开 / 编译版首次默认关靠它实现）')
  assert.match(scanSetting, /userSet\s*\?\s*\(saved\s*\?\?\s*false\)\s*:\s*isDev/,
    '默认值语义必须是：用户设置过 → 用保存值；否则 → 用开发态判定')
  assert.ok(scanSetting.includes("'DeveloperModeUserSet'"),
    '缺少本机"用户已显式设置过"标记（控制器侧缺省会落成 false，单靠它分不出"没设置过"）')
  // 配置加载后必须**无条件**同步一次（此前只在为真时调用 ⇒ 关着的 F12 关不掉）
  assert.match(scanSetting, /void\s+applyDeveloperModeDefault\(/, '配置加载后未调用默认值校正')
  assert.ok(!/if\s*\(set\.DeveloperMode\)\s*\{\s*onDeveloperModeChange/.test(scanSetting),
    '不得再恢复"只在为真时同步"的写法（会导致开发态下 F12 关不掉）')
})

test('开关副作用：F12 显示/关闭 + 通知控制器切换三端日志级别', () => {
  const fn = scanSetting.slice(scanSetting.indexOf('function applyDeveloperMode()'))
  assert.match(fn, /window\.api\?\.DeveloperMode\(set\.DeveloperMode\)/, '开关未联动 F12')
  assert.match(fn, /TcpSend\('MainGui',\s*'SetDeveloperMode'/, '开关未通知控制器切换日志级别')
  assert.match(fn, /CommandA:\s*'SetDeveloperMode'/, '载荷 CommandA 必须为 SetDeveloperMode')
  assert.match(fn, /Data:\s*\{\s*Enable:\s*set\.DeveloperMode\s*\}/, '载荷字段必须是 Data.Enable')
  // 用户点击才记标记；加载路径不得记（否则开发态默认值只生效一次）
  const toggle = scanSetting.slice(scanSetting.indexOf('function onDeveloperModeChange()'))
  const toggleBody = toggle.slice(0, toggle.indexOf('applyDeveloperModeDefault'))
  assert.match(toggleBody, /setYaml\('DeveloperModeUserSet',\s*true\)/, '用户切换开关时应记下本机标记')
})

test('日志接收：MsgDebug 只进日志信息，不点亮底部状态栏', () => {
  assert.match(statusBar, /msg\.CommandA\s*===\s*"MsgDebug"/, '状态栏未接收 MsgDebug（三端 debug 日志到不了界面）')
  const start = statusBar.indexOf('"MsgDebug"')
  const end = statusBar.indexOf('MsgAlert', start)
  assert.ok(start > 0 && end > start, 'MsgDebug 分支边界定位失败')
  const branch = statusBar.slice(start, end)
  assert.ok(branch.includes('addDebugLogText'), 'MsgDebug 分支未转发给日志面板')
  assert.ok(!branch.includes('TipMsg.value'),
    'MsgDebug 分支不得写 TipMsg —— debug 日志每秒几十条，会把状态栏刷成流水、冲掉重要提示')
  // 日志面板侧：注册 + 注销 + DEBUG 前缀
  assert.ok(scanLogTs.includes("eventBus.on('addDebugLogText'"), '日志面板未订阅调试日志')
  assert.ok(scanLogTs.includes("eventBus.off('addDebugLogText'"), '日志面板未注销订阅（组件卸载后仍会写入）')
  assert.match(scanLogTs, /appendMessageLog\(msg,\s*'\[DEBUG\] '\)/, '调试日志缺少 [DEBUG] 标记')
})

test('文案：开关说明覆盖"F12 + 三端 debug + 日志信息 + 默认可变"', () => {
  for (const [name, pack] of [['cn', cnLang], ['en', enLang]] as const) {
    const hint = String(pack?.ScanSetting?.Page?.DevModeHint || '')
    assert.ok(hint.length > 0, `${name} 缺少 DevModeHint`)
    assert.ok(/F12/.test(hint), `${name} DevModeHint 应说明会打开 F12`)
    assert.ok(/debug/i.test(hint), `${name} DevModeHint 应说明日志级别降为 debug`)
    assert.ok(hint.includes(name === 'cn' ? '日志信息' : 'Messages'),
      `${name} DevModeHint 应说明日志落在「日志 > 日志信息」`)
  }
})

test('接线：启动参数解析与三端守护不受影响（回归）', () => {
  assert.ok(mainTs.includes('parseBootFlags(process.argv'), 'main.ts 仍须解析启动参数')
  assert.ok(mainTs.includes('skipComponents: bootFlags.skipComponents'), '开发态跳过三端的口径被改动了')
})
