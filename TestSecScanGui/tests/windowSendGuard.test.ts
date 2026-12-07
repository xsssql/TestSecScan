/**
 * tests/windowSendGuard.test.ts —— 主进程→渲染层「安全发送通道」护栏（2026-10-14 新增）
 *
 * ── 为什么必须有这条护栏（用户真机报障）──────────────────────────────────────
 * 打包版在 Windows Server 2016 上，gui-system 日志被下面这种错误**刷屏**：
 *   [ERROR] [console] Error sending from webFrameMain:
 *   Render frame was disposed before WebFrameMain could be accessed
 *     at s.send (node:electron/js2c/browser_init:2:86399)
 *     at Object.io [as onStatus] (dist-electron/main.js:131:1001)   ← components 状态广播
 *
 * 根因是**调用方拦不住**的一类异常：Electron ≥22 的 `webContents.send()` 内部走
 * `webFrameMain.send()`，渲染帧一旦消失（渲染进程崩溃 / webContents 销毁），C++ 侧抛
 * "Render frame was disposed..."，而 **`webContents.send()` 自己 catch 掉并 console.error**
 * ⇒ `try { send() } catch {}` 是无效防线（本项目多处这样写过）；唯一办法是**调用前判定**。
 * 渲染进程崩一次，此后每次广播都往死帧上写一条 ⇒ 一条崩溃换来满屏噪声，真根因被淹没。
 *
 * ── 三条断言 ────────────────────────────────────────────────────────────────
 *   ① **行为**：`notSendableReason` / `canSendTo` / `sendToWindow` 在六种失效形态下必须拒绝发送
 *      （用假窗口注入，覆盖 isDestroyed / webContents 缺失 / webContents 销毁 / isCrashed /
 *      已登记死帧 / 窗口为空）；
 *   ② **闭合**：主进程源码里**不得再出现裸 `.webContents.send(`**（唯一合法落点是
 *      windowSend.ts 自己）—— 这是"防回归"的关键：新增一个广播点若用裸 send，
 *      这次的日志风暴会原样复现，而它**没有编译错误、没有测试失败**，只能靠静态护栏钉住；
 *   ③ **接线**：状态广播（报障栈里的那条）、TCP 帧广播、菜单/插件/升级/自推送等通道都走安全通道，
 *      且主窗口与预创建隐藏取色窗口都挂了崩溃自愈。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/windowSendGuard.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'
import {
  canSendTo,
  notSendableReason,
  sendToWindow,
  sendToAllWindows,
  __markDeadForTest,
} from '../electron/eleMain/windowSend.ts'

const ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(path.join(ROOT, rel), 'utf8')

/** 注释剥离（与 tests/titleBar.test.ts 同款）：静态断言只看真代码，注释里的示例不算数 */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1')
    .replace(/\/\*[\s\S]*?\*\//g, '')
}

/** 假窗口：记录每次真实发送，用于"该发的发了 / 不该发的没发"的行为断言 */
function fakeWindow(opts: { destroyed?: boolean; wc?: any } = {}) {
  const sent: Array<{ channel: string; args: any[] }> = []
  const wc = opts.wc ?? {
    isDestroyed: () => false,
    isCrashed: () => false,
    send: (channel: string, ...args: any[]) => { sent.push({ channel, args }) },
  }
  return { sent, isDestroyed: () => !!opts.destroyed, webContents: wc }
}

// ───────────────────── ① 行为：失效形态一律拒发 ─────────────────────

test('canSendTo / notSendableReason：六种失效形态必须全部拒绝', () => {
  assert.equal(canSendTo(null), false, 'null 窗口必须拒绝')
  assert.equal(canSendTo(undefined), false, 'undefined 窗口必须拒绝')
  assert.match(String(notSendableReason(null)), /窗口为空/, 'null 的原因应可读')

  const destroyed = fakeWindow({ destroyed: true })
  assert.equal(canSendTo(destroyed), false, '已销毁窗口必须拒绝')

  const noWc = { isDestroyed: () => false, webContents: null } as any
  assert.equal(canSendTo(noWc), false, 'webContents 为空必须拒绝')

  const deadWc = fakeWindow({
    wc: { isDestroyed: () => true, isCrashed: () => false, send: () => { throw new Error('不应被调用') } },
  })
  assert.equal(canSendTo(deadWc), false, 'webContents 已销毁必须拒绝')

  const crashed = fakeWindow({
    wc: { isDestroyed: () => false, isCrashed: () => true, send: () => { throw new Error('不应被调用') } },
  })
  assert.equal(canSendTo(crashed), false, 'isCrashed()=true 必须拒绝（这正是"帧已销毁"的典型形态）')

  const healthy = fakeWindow()
  assert.equal(canSendTo(healthy), true, '健康窗口必须放行')
  assert.equal(notSendableReason(healthy), null, '健康窗口的原因应为 null')
})

test('sendToWindow：健康窗口真发；失效窗口**一个字节都不发**', () => {
  const ok = fakeWindow()
  assert.equal(sendToWindow(ok, 'components:status', [{ name: 'controller' }]), true, '健康窗口应发送成功')
  assert.equal(ok.sent.length, 1, '健康窗口必须真的收到 1 条')
  assert.equal(ok.sent[0].channel, 'components:status', '通道名必须原样传递')
  assert.deepEqual(ok.sent[0].args, [[{ name: 'controller' }]], '参数必须原样传递')

  // ★ 崩溃窗口的 send 用**计数**而不是抛异常：真正要钉的是"压根**没有去调** webContents.send"
  //   （真机里 Electron 内部会自己吞掉异常并 console.error，外面 try/catch 拦不住、
  //    也无法据此判断"到底发没发"——所以只能从"有没有调用"这个可观测点断言）
  let attempts = 0
  const crashed = fakeWindow({
    wc: { isDestroyed: () => false, isCrashed: () => true, send: () => { attempts++ } },
  })
  assert.equal(sendToWindow(crashed, 'components:status', []), false, '崩溃窗口必须返回 false')
  assert.equal(attempts, 0, '崩溃窗口不得尝试调用 webContents.send（真机里那一下就是一条日志噪声）')
  assert.equal(sendToWindow(null, 'components:status', []), false, '空窗口必须返回 false')

  // 已登记死帧（render-process-gone 走过一遭）：即便 isCrashed() 事后返回 false 也要拒发
  const registered = fakeWindow()
  __markDeadForTest(registered.webContents as object)
  assert.equal(canSendTo(registered), false, '已登记死帧必须拒绝')
  assert.equal(sendToWindow(registered, 'TcpMonFrame', {}), false, '已登记死帧不得发送')
  assert.equal(registered.sent.length, 0, '死帧上一次发送都不许发生')
})

test('sendToAllWindows：没有可用窗口时返回 0 且不抛（纯 Node 下 require("electron") 不可用）', () => {
  assert.doesNotThrow(() => sendToAllWindows('components:status', []), '广播不得抛异常')
  assert.equal(sendToAllWindows('components:status', []), 0, '无窗口时应为 0（绝不假装发过）')
})

// ───────────────────── ② 闭合：不得再有裸发送 ─────────────────────

test('闭合护栏：主进程源码不得出现裸 .webContents.send(（唯一合法落点是 windowSend.ts）', () => {
  const offenders: string[] = []
  const walk = (dir: string): void => {
    for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, ent.name)
      if (ent.isDirectory()) { walk(p); continue }
      if (!ent.name.endsWith('.ts')) continue
      // windowSend.ts 自己就是通道实现（内部必须真的调 webContents.send）
      if (path.basename(p) === 'windowSend.ts') continue
      const code = stripComments(fs.readFileSync(p, 'utf8'))
      if (/\.webContents\.send\s*\(/.test(code)) {
        offenders.push(path.relative(ROOT, p).replace(/\\/g, '/'))
      }
    }
  }
  walk(path.join(ROOT, 'electron'))
  assert.deepEqual(
    offenders,
    [],
    '以下主进程文件仍在裸调 webContents.send：渲染帧失效时会被 Electron 内部刷满\n' +
      '"Error sending from webFrameMain: Render frame was disposed..."（外面 try/catch 拦不住）。\n' +
      '请改用 windowSend 的 sendToWindow / sendToAllWindows：\n  ' + offenders.join('\n  '),
  )
})

// ───────────────────── ③ 接线：关键通道确实走了安全路径 ─────────────────────

test('接线：components 状态广播（报障栈里的那条）走 sendToAllWindows', () => {
  const src = stripComments(read('electron/eleMain/components/index.ts'))
  assert.ok(
    /sendToAllWindows\(\s*'components:status'/.test(src),
    'components:status 必须经 sendToAllWindows 广播',
  )
  assert.ok(
    /import \{ sendToAllWindows \} from '\.\.\/windowSend'/.test(src),
    'components/index.ts 必须从 windowSend 导入 sendToAllWindows',
  )
  // BrowserWindow 只用于"取全部窗口"是旧写法；改走安全通道后不该再从 electron 具名导入它
  assert.ok(
    !/import \{[^}]*BrowserWindow[^}]*\} from 'electron'/.test(src),
    'components/index.ts 不该再直接依赖 BrowserWindow（窗口枚举已收进 windowSend）',
  )
})

test('接线：TCP 帧广播（每帧都发的最热路径）与下行数据都走安全通道', () => {
  const main = stripComments(read('electron/main.ts'))
  assert.ok(/sendToAllWindows\('TcpMonFrame'/.test(main), 'TcpMonFrame 必须经 sendToAllWindows')
  assert.ok(/sendToWindow\(win, 'ReceiveGoData'/.test(main), 'ReceiveGoData 必须经 sendToWindow')
  assert.ok(/canSendTo\(win\)/.test(main), 'onData/sendToMsg 必须用 canSendTo 判定')
  assert.ok(!/for \(const w of BrowserWindow\.getAllWindows\(\)\)/.test(main),
    'main.ts 里不该再手写"遍历全部窗口 + 裸 send"（已统一收进 windowSend）')
})

test('接线：菜单 / 插件 / 升级 / 自推送 / 取色等后台广播全部走安全通道', () => {
  const pairs: Array<[string, RegExp, string]> = [
    ['electron/eleMain/Windowmanager.ts', /sendToWindow\(mainWindow, 'window-resize'/, '窗口尺寸'],
    ['electron/eleMain/Windowmanager.ts', /sendToWindow\(mainWindow, 'show-about'\)/, '关于菜单'],
    ['electron/eleMain/Windowmanager.ts', /sendToWindow\(mainWindow, 'show-update-check'\)/, '检查更新菜单'],
    ['electron/eleMain/Windowmanager.ts', /sendToWindow\(mainWindow, 'change-language'/, '切换语言菜单'],
    ['electron/eleMain/plugin/ipcPlugin.ts', /sendToWindow\(win, 'plugin:installed'/, '插件安装'],
    ['electron/eleMain/plugin/ipcPlugin.ts', /sendToWindow\(win, 'plugin:uninstalled'/, '插件卸载'],
    ['electron/eleMain/update/ipcUpdate.ts', /sendToWindow\([^']*'update:event'/, '升级事件'],
    ['electron/eleMain/selfpush/scheduler.ts', /sendToWindow\([^']*'selfpush:event'/, '自推送事件'],
    ['electron/eleMain/alertService.ts', /sendToWindow\(win, 'globalAlert'/, '全局提示'],
    ['electron/eleMain/alertService.ts', /sendToWindow\(win, 'clearGlobalAlert'\)/, '清除全局提示'],
    ['electron/eleMain/colorPicker.ts', /sendToWindow\(pickerWindow, 'color-picker:update'/, '取色推送'],
  ]
  for (const [file, re, what] of pairs) {
    assert.ok(re.test(stripComments(read(file))), `${file} 的${what}通道未走 windowSend 安全通道`)
  }
})

test('接线：主窗口与预创建隐藏取色窗口都挂了崩溃自愈（否则一处崩了无人登记）', () => {
  const main = stripComments(read('electron/main.ts'))
  assert.ok(/attachRendererRecovery\(mainWindow, \{/.test(main), '主窗口未挂 attachRendererRecovery')
  assert.ok(/import \{[^}]*attachRendererRecovery[^}]*\} from '\.\/eleMain\/windowSend'/.test(main),
    'main.ts 未从 windowSend 导入 attachRendererRecovery')

  const picker = stripComments(read('electron/eleMain/colorPicker.ts'))
  assert.ok(/attachRendererRecovery\(pickerWindow, \{ label: '取色窗口' \}\)/.test(picker),
    '预创建的隐藏取色窗口未挂 attachRendererRecovery')
})

test('接线：崩溃日志带窗口标识（多窗口并存时"是谁崩了"必须可判）', () => {
  const log = stripComments(read('electron/eleMain/guiLog.ts'))
  assert.ok(/const wid = .*win\.id/.test(log), 'guiLog 未取窗口标识')
  assert.ok(/'render-process-gone', \[wid/.test(log), 'render-process-gone 日志必须带窗口标识')
  assert.ok(/'renderer-unresponsive', \[`\$\{wid\}/.test(log), 'unresponsive 日志必须带窗口标识')
  assert.ok(/'preload-error', \[`\$\{wid\}/.test(log), 'preload-error 日志必须带窗口标识')
})

// ───────────────────── ④ 自愈的"有界"必须真的成立 ─────────────────────

test('自愈有界：崩溃超限必须放弃重载（而不是无限重载）', () => {
  const src = stripComments(read('electron/eleMain/windowSend.ts'))
  assert.ok(/maxReload = opts\.maxReload \?\? 3/.test(src), '缺少重载次数上限（默认 3）')
  assert.ok(/windowMs = opts\.windowMs \?\? 5 \* 60 \* 1000/.test(src), '缺少计数窗口（默认 5 分钟）')
  assert.ok(/reloads\.length >= maxReload/.test(src), '缺少"超限即放弃"的判定')
  assert.ok(/opts\.onGiveUp\?\.\(/.test(src), '超限后必须上报（否则静默变成白屏窗口）')
})

test('自愈有界：加载成功**不得**清空重载计数（否则额度被刷新 ⇒ 无界重载死循环）', () => {
  const src = stripComments(read('electron/eleMain/windowSend.ts'))
  const i = src.indexOf('const revive =')
  assert.ok(i > 0, 'windowSend 缺少 revive（恢复登记）逻辑')
  const body = src.slice(i, src.indexOf('\n  }', i) + 1)
  assert.ok(
    !/reloads\s*=\s*\[\]/.test(body),
    'revive 里清空了 reloads：每次重载成功都把额度刷满 ⇒ "3 次/5 分钟"形同虚设，' +
      '系统级不兼容时会变成"崩溃↔重载"无界死循环。稳定性应由滚动窗口自然过期体现。',
  )
  assert.ok(
    /deadFrames\.delete\(wc\)/.test(body) && /warnedOnce\.delete\(wc\)/.test(body),
    'revive 必须撤销"死帧登记"与"警告去重"（否则窗口恢复了也永远收不到广播）',
  )
})
