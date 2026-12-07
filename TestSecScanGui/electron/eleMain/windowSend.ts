/**
 * 文件路径 /electron/eleMain/windowSend.ts
 *
 * 主进程 → 渲染层的**唯一安全发送通道**（2026-10-14 新增，用户报障驱动）。
 *
 * ── 为什么必须有这个文件（真机报障）──────────────────────────────────────────
 * 打包版在 Windows Server 2016 上，gui-system 日志里刷满了下面这种**成串**的报错：
 *
 *   [ERROR] [console] Error sending from webFrameMain:
 *   Render frame was disposed before WebFrameMain could be accessed
 *     at s.send (node:electron/js2c/browser_init:2:86399)
 *     at _.send  (node:electron/js2c/browser_init:2:72015)
 *     at Object.io [as onStatus] (dist-electron/main.js:131:1001)
 *     at go.emit  (...)  ← 控制器/AiAgent 子进程退出事件
 *
 * 根因链条（Electron 22 起固定行为，不是本项目能"配"掉的）：
 *   ① `webContents.send()` 内部走 `webFrameMain.send()`；
 *   ② 渲染帧（RenderFrameHost）一旦消失（渲染进程崩溃 / webContents 销毁 / 帧被换掉），
 *      C++ 侧 `WebFrameMain::Send` 直接抛 "Render frame was disposed before WebFrameMain
 *      could be accessed"（字符串已确认内嵌在 electron.exe 里）；
 *   ③ **`webContents.send()` 自己把该异常 catch 掉并 console.error** —— 也就是说：
 *      调用方**永远接不到**这个异常，`try { send() } catch {}` 是**无效防线**（本项目多处这么写过）；
 *      唯一的办法是**调用前**判断，别去发。
 *   ④ 于是"渲染进程崩一次"= 之后每一次广播都往已销毁的帧上写一次 ⇒ 一条崩溃换来满屏噪声，
 *      真正的根因（组件崩/渲染进程崩）被淹没，用户报障时只能看到这一堆。
 *
 * ── 两条防线 ────────────────────────────────────────────────────────────────
 *   ① `canSendTo()` / `sendToWindow()` / `sendToAllWindows()`：发送前判定（窗口、webContents、
 *      崩溃登记、`isCrashed()`），失效则**跳过**并只留一条说明日志（`warnOnce`，不刷屏）；
 *   ② `attachRendererRecovery()`：登记崩溃（后续发送自动跳过）+ **有界自动重载**，让白屏窗口自愈。
 *
 * ── 设计约束 ────────────────────────────────────────────────────────────────
 *   · 本文件被 `tests/windowSendGuard.test.ts` **直接 import**（纯 Node，无 Electron），
 *     故顶层**不得** `import { BrowserWindow } from 'electron'`（electron 包在纯 Node 下只有默认导出，
 *     具名导入会直接抛 SyntaxError）；运行期符号一律惰性 `require`（与 guiLog.ts 同款手法）。
 *   · `canSendTo` 只依赖"三个判定函数"，因此可以喂假窗口做行为断言。
 */

/** 发送目标的最小结构：只要求这几个方法，便于测试注入假窗口 */
export interface SendTargetLike {
  isDestroyed?: () => boolean
  webContents?: {
    isDestroyed?: () => boolean
    isCrashed?: () => boolean
    send?: (channel: string, ...args: any[]) => void
  } | null
}

/** 已知"渲染帧已失效"的 webContents。
 *  ★ 为什么在 `isCrashed()` 之外还要自记一份：
 *    `isCrashed()` 只覆盖"渲染进程崩溃"一种情形；`webContents` 已销毁、帧在导航中被换掉
 *    等情形它并不（或未必）覆盖。自记一份 = "宁可少发一次，也不往死帧上刷屏"的兜底。
 *    用 WeakSet：窗口销毁后条目自动可回收，不会变成内存泄漏。 */
const deadFrames = new WeakSet<object>()
/** 已经为某个 webContents 记过一次"跳过发送"（同一窗口只留一条，避免把日志刷爆） */
const warnedOnce = new WeakSet<object>()

/**
 * 判定"现在往这个窗口发消息是否安全"。返回 null = 可以发；否则返回不可发的原因（用于日志）。
 *
 * 检查顺序即故障概率顺序：窗口没了 → webContents 没了 → 帧已知失效 → 渲染进程崩了。
 */
export function notSendableReason(target: SendTargetLike | null | undefined): string | null {
  if (!target) return '窗口为空（尚未创建 / 已关闭）'
  if (typeof target.isDestroyed !== 'function') return '目标不是 BrowserWindow'
  if (target.isDestroyed()) return '窗口已销毁'
  const wc = target.webContents
  if (!wc) return 'webContents 为空'
  if (typeof wc.send !== 'function') return 'webContents 无 send 方法'
  if (typeof wc.isDestroyed === 'function' && wc.isDestroyed()) return 'webContents 已销毁'
  if (deadFrames.has(wc)) return '渲染帧已失效（render-process-gone 已登记）'
  // Electron 22 的 WebContents.isCrashed()：Whether the renderer process has crashed.
  if (typeof wc.isCrashed === 'function' && wc.isCrashed()) return '渲染进程已崩溃（isCrashed）'
  return null
}

/** 便捷判定（等价于 `notSendableReason(target) === null`） */
export function canSendTo(target: SendTargetLike | null | undefined): boolean {
  return notSendableReason(target) === null
}

/** 同一 webContents 只记一次"跳过发送"，原因变了也仍然只记一次（直到恢复） */
function warnOnceSkip(wc: object, channel: string, reason: string): void {
  if (warnedOnce.has(wc)) return
  warnedOnce.add(wc)
  console.warn(
    `[windowSend] 渲染帧不可用，已跳过发送（同一窗口后续不再记录）: channel=${channel} 原因=${reason}`,
  )
}

/**
 * 向单个窗口发送；返回是否真的发出去了。
 *
 * ★ 这是本项目**唯一**该出现的发送方式：`win.webContents.send(...)` 的裸调用一律换成它。
 *   `notSendableReason` 已经是全部判断，末尾的 try/catch 只是给"判定与发送之间的竞态"
 *   留一层兜底（正常路径不会走到，且拦不住 Electron 内部的 console.error —— 见文件头 ③）。
 */
export function sendToWindow(
  target: SendTargetLike | null | undefined,
  channel: string,
  ...args: any[]
): boolean {
  const reason = notSendableReason(target)
  if (reason) {
    const wc = target && target.webContents
    // 只有"本来有窗口、但帧失效"才值得留痕；"窗口还没建好"是正常启动过程，不该刷日志
    if (wc && typeof wc === 'object') warnOnceSkip(wc, channel, reason)
    return false
  }
  try {
    ;(target as SendTargetLike).webContents!.send!(channel, ...args)
    return true
  } catch (err: any) {
    console.warn(`[windowSend] 发送 ${channel} 失败:`, err?.message || err)
    return false
  }
}

/**
 * 惰性取全部窗口。
 * ★ 必须惰性 `require('electron')`：本文件会被纯 Node 单测直接 import（见文件头"设计约束"）。
 *   纯 Node 下没有 `require`（ESM）也会抛 ReferenceError，因此整段包在 try 里。
 */
function allBrowserWindows(): SendTargetLike[] {
  try {
    if (typeof require !== 'function') return []
    const { BrowserWindow } = require('electron')
    if (!BrowserWindow || typeof BrowserWindow.getAllWindows !== 'function') return []
    return BrowserWindow.getAllWindows() as SendTargetLike[]
  } catch {
    return []
  }
}

/** 向**全部**窗口广播（失效窗口逐个跳过）；返回成功发送的窗口数（0 = 一个都没发出去） */
export function sendToAllWindows(channel: string, ...args: any[]): number {
  let sent = 0
  for (const win of allBrowserWindows()) {
    if (sendToWindow(win, channel, ...args)) sent++
  }
  return sent
}

/** 渲染进程崩溃自愈的可调参数（默认值即"生产口径"，测试可覆盖） */
export interface RendererRecoveryOptions {
  /** 日志用的窗口标识（默认 `win#<id>`） */
  label?: string
  /** 单位时间窗内允许的自动重载次数（默认 3） */
  maxReload?: number
  /** 计数窗口（默认 5 分钟） */
  windowMs?: number
  /** 放弃自愈时的回调（用于把"这台机器上 GUI 根本起不来"上报给调用方） */
  onGiveUp?: (info: { label: string; reason: string; exitCode: unknown; count: number }) => void
}

/**
 * 给窗口挂"渲染进程崩溃自愈"（登记失效 + 有界自动重载）。
 *
 * 为什么是"重载"而不是"什么都不做"：渲染进程崩溃后窗口就是**白屏但进程还在**，
 * 用户看到的是"卡住了"，而日志里只有一堆发送失败。重载能让界面自己回来（主进程持有的
 * TCP 连接、组件守护都不受影响）。
 *
 * 为什么要**有界**：若崩溃源于系统级不兼容（老服务器缺 GPU/驱动），无界重载会变成
 * "崩溃→重载→崩溃"死循环，反而掩盖问题。超过 maxReload 次即放弃并**明确记一条 ERROR**，
 * 把"这台机器上 GUI 起不来"变成一句可检索的结论。
 */
export function attachRendererRecovery(
  win: any,
  opts: RendererRecoveryOptions = {},
): void {
  if (!win || !win.webContents) return
  const wc = win.webContents
  const label = opts.label || `win#${typeof win.id === 'number' ? win.id : '?'}`
  const maxReload = opts.maxReload ?? 3
  const windowMs = opts.windowMs ?? 5 * 60 * 1000
  /** 本窗口最近的重载时刻（滚动窗口内计数） */
  let reloads: number[] = []

  wc.on('render-process-gone', (_e: unknown, details: any) => {
    deadFrames.add(wc)
    const reason = String(details?.reason ?? 'unknown')
    const exitCode = details?.exitCode ?? '?'
    const now = Date.now()
    reloads = reloads.filter((t) => now - t < windowMs)
    const nth = reloads.length + 1
    console.error(
      `[windowSend] ${label} 渲染进程已退出：reason=${reason} exitCode=${exitCode}` +
        `（${Math.round(windowMs / 1000)}s 内第 ${nth} 次）`,
    )
    if (typeof win.isDestroyed === 'function' && win.isDestroyed()) return
    if (reloads.length >= maxReload) {
      console.error(
        `[windowSend] ${label} 反复崩溃已达上限（${maxReload} 次/${Math.round(windowMs / 1000)}s），` +
          '停止自动重载：请检查本机显卡/驱动与杀软拦截（GUI 界面将保持空白）',
      )
      opts.onGiveUp?.({ label, reason, exitCode, count: reloads.length })
      return
    }
    reloads.push(now)
    try {
      wc.reload()
    } catch (err: any) {
      console.warn(`[windowSend] ${label} 自动重载失败:`, err?.message || err)
    }
  })

  // 重新加载成功 ⇒ **只撤销失效登记与警告去重**（否则窗口恢复了也永远收不到广播）。
  // ★ 刻意**不清空 `reloads`**：清了就等于"每次重载都把额度刷新"，
  //   "3 次/5 分钟"的界限会被"崩溃→重载→（还没稳定就）再崩"绕过去 ⇒ 无界重载死循环。
  //   稳定性由**滚动窗口**自己体现：活过 windowMs 后旧记录自然过期，额度自动恢复。
  const revive = (): void => {
    deadFrames.delete(wc)
    warnedOnce.delete(wc)
  }
  wc.on('did-finish-load', revive)
  wc.on('dom-ready', revive)
  // 通道自身被销毁：永久登记，之后任何发送都不必再尝试
  wc.on('destroyed', () => { deadFrames.add(wc) })
}

/** 仅供测试：把某个假 webContents 登记为失效（用于断言"已登记死帧也必须拒发"） */
export function __markDeadForTest(wc: object): void { deadFrames.add(wc) }
