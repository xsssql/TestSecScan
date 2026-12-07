// 文件路径 ./eleMain/colorPicker.ts
// 屏幕取色器（可拾取程序窗口外的颜色）
//
// 实现原理：
//   1. 创建一块"全屏透明置顶"的取色窗口，盖住当前显示器；
//   2. 主进程捕获当前显示器的一帧屏幕位图并缓存，之后只需轮询鼠标坐标，
//      直接从缓存位图采样颜色——避免每帧重复截图/裁剪/PNG 编码带来的卡顿；
//   3. 取色窗口内只绘制一个跟随鼠标的"小圆圈"（圆内填充当前颜色）+ 信息面板，
//      不再做 10 倍放大镜；
//   4. 用户点击鼠标左键即取色，Esc 或右键取消；
//   5. 选中结果（RGB + HEX）通过 ipcMain.handle 的 Promise 返回给渲染进程。

import { BrowserWindow, desktopCapturer, ipcMain, screen } from 'electron';
import type { Display, Point } from 'electron';
// 主进程→渲染层统一安全通道 + 渲染进程崩溃自愈（2026-10-14）
import { sendToWindow, attachRendererRecovery } from './windowSend';

// ── 模块级状态（同一时间只允许一个取色会话） ──────────────────────────
let pickerWindow: BrowserWindow | null = null;                       // 全屏取色窗口
let captureTimer: ReturnType<typeof setInterval> | null = null;      // 鼠标采样轮询定时器
let resolvePick: ((value: any) => void) | null = null;               // 取色 Promise 的回调
let currentBitmap: { data: Uint8Array; width: number; height: number } | null = null; // 缓存的一帧全屏位图
let currentDisplayId: number = -1;                                   // 缓存位图所属显示器 id（跨屏时重新捕获）
let tickCount: number = 0;                                           // 轮询计数，用于定期刷新缓存位图
let capturing: boolean = false;                                      // 是否正在执行屏幕捕获（防止并发截图导致卡顿）
let pickerReady: boolean = false;                                    // 取色窗口页面是否已加载完成
let pendingStartDisplay: Display | null = null;                      // start 早于页面 ready 时暂存待启动的显示器

// ── 工具：RGB → #RRGGBB（大写十六进制） ──────────────────────────────
function toHex(r: number, g: number, b: number): string {
    const p = (n: number) => Math.max(0, Math.min(255, n)).toString(16).padStart(2, '0').toUpperCase()
    return `#${p(r)}${p(g)}${p(b)}`
}

// ── 工具：RGB → RGB(r,g,b)（无空格，用于回填输入框展示） ──────────────
function toRgbText(r: number, g: number, b: number): string {
    return `RGB(${r},${g},${b})`
}

// ── 结束取色：清理窗口/定时器并返回结果 ──────────────────────────────
function stopPicker(result: any): void {
    // 先取出回调并置空，再销毁窗口：
    // 避免窗口销毁同步触发 closed 事件时，重复进入 stopPicker 把已准备好的结果覆盖成 canceled。
    const done = resolvePick
    resolvePick = null

    if (captureTimer) {
        clearInterval(captureTimer)
        captureTimer = null
    }
    // 复用取色窗口：仅隐藏而不销毁，避免每次取色完成都走窗口销毁/GPU 清理带来的卡顿。
    // 页面与窗口保留在内存中，下一次取色直接 show 即可。
    if (pickerWindow && !pickerWindow.isDestroyed()) {
        pickerWindow.hide()
    }
    currentBitmap = null
    currentDisplayId = -1
    tickCount = 0
    pendingStartDisplay = null

    if (done) done(result)
}

// ── 捕获指定显示器的一帧位图（BGRA 顺序） ─────────────────────────────
async function captureDisplayBitmap(display: Display): Promise<{ data: Uint8Array; width: number; height: number } | null> {
    // 同一时间只允许一次屏幕捕获；已有捕获进行中则直接放弃本次，避免并发截图互相抢占导致卡顿
    if (capturing) return null
    capturing = true
    try {
        const sources = await desktopCapturer.getSources({
            types: ['screen'],
            thumbnailSize: {
                width: Math.round(display.bounds.width),
                height: Math.round(display.bounds.height),
            },
        })
        // 按 display_id 匹配当前显示器（多屏时取鼠标所在屏幕），失败回退第一路
        const source = sources.find((s: any) => String(s.display_id) === String(display.id)) || sources[0]
        if (!source) return null

        const img = source.thumbnail
        if (img.isEmpty()) return null

        const size = img.getSize()
        return { data: img.toBitmap(), width: size.width, height: size.height }
    } catch (err: any) {
        console.warn('[color-picker] 屏幕捕获失败:', err.message)
        return null
    } finally {
        capturing = false
    }
}

// ── 从缓存位图 + 当前鼠标位置采样颜色 ─────────────────────────────────
function sampleColor(cursor: Point, display: Display): { r: number; g: number; b: number; hex: string; rgb: string } | null {
    if (!currentBitmap) return null

    const { width, height } = currentBitmap
    const scaleX = width / display.bounds.width
    const scaleY = height / display.bounds.height
    const px = Math.floor((cursor.x - display.bounds.x) * scaleX)
    const py = Math.floor((cursor.y - display.bounds.y) * scaleY)

    if (px < 0 || py < 0 || px >= width || py >= height) return null

    // desktopCapturer 位图为 BGRA 顺序，取 B/G/R 三个分量
    const idx = (py * width + px) * 4
    const b = currentBitmap.data[idx]
    const g = currentBitmap.data[idx + 1]
    const r = currentBitmap.data[idx + 2]

    return {
        r, g, b,
        hex: toHex(r, g, b),
        rgb: toRgbText(r, g, b),
    }
}

// ── 采样并把颜色/坐标推送给取色窗口 ───────────────────────────────────
// 2026-10-14：改走 windowSend 安全通道。/取色窗口是**预创建隐藏窗口**，
// 它一旦渲染帧失效（崩溃/未就绪），原来每 tick 一次的裸 send 都会在 Electron 内部
// 刷一条 'Error sending from webFrameMain' —— 取色时 60fps 的采样循环足以刷爆日志。
function emitColor(cursor: Point, display: Display): void {
    if (!pickerWindow || pickerWindow.isDestroyed()) return
    const color = sampleColor(cursor, display)
    if (!color) return

    sendToWindow(pickerWindow, 'color-picker:update', {
        ...color,
        // 取色窗口坐标 = 屏幕坐标 - 显示器左上角（DIP）
        clientX: cursor.x - display.bounds.x,
        clientY: cursor.y - display.bounds.y,
    })
}

// ── 轮询：跨屏时重新捕获，否则直接复用缓存位图采样 ───────────────────
function tick(): void {
    if (!pickerWindow || pickerWindow.isDestroyed()) return

    tickCount++
    const cursor = screen.getCursorScreenPoint()
    const display = screen.getDisplayNearestPoint(cursor)

    // 首次 / 鼠标移到新显示器 / 每 10 次（约 1 秒）重新捕获一帧，保持缓存位图较新；
    // 其余时间只做颜色采样，保证流畅不卡顿。
    if (!currentBitmap || currentDisplayId !== display.id || tickCount % 10 === 0) {
        // 已有捕获进行中则跳过本次，等待上一次捕获完成，避免并发截图
        if (capturing) return
        currentDisplayId = display.id
        captureDisplayBitmap(display).then((bmp) => {
            if (!bmp || !pickerWindow || pickerWindow.isDestroyed()) return
            currentBitmap = bmp
            emitColor(cursor, display)
        })
        return
    }

    emitColor(cursor, display)
}

// ── 预创建 / 复用取色窗口 ─────────────────────────────────────────────
function ensurePickerWindow(): void {
    if (pickerWindow && !pickerWindow.isDestroyed()) return

    const display = screen.getPrimaryDisplay()
    const { x, y, width, height } = display.bounds

    pickerWindow = new BrowserWindow({
        x, y, width, height,
        frame: false,
        transparent: true,
        backgroundColor: '#00000000',
        alwaysOnTop: true,
        skipTaskbar: true,
        resizable: false,
        movable: false,
        minimizable: false,
        maximizable: false,
        hasShadow: false,
        fullscreenable: false,
        show: false, // 预创建时隐藏，点击取色时再显示，避免每次取色都重建窗口
        webPreferences: {
            nodeIntegration: true,
            contextIsolation: false,
        },
    })

    pickerWindow.setAlwaysOnTop(true, 'screen-saver')

    // 渲染进程崩溃自愈（2026-10-14）：取色窗口是**启动即预创建的隐藏窗口**，
    // 它在用户真正取色之前一直存在——一旦它的渲染进程崩溃/帧失效，主进程的所有广播
    // 都会往这个死帧上发消息（用户报障的 'Render frame was disposed' 日志风暴最可能的来源之一）。
    // 挂上后：崩溃会以 label=取色窗口 明确落日志（reason/exitCode），并有界自动重载自愈。
    attachRendererRecovery(pickerWindow, { label: '取色窗口' })

    pickerWindow.webContents.once('did-finish-load', () => {
        pickerReady = true
        if (!pickerWindow || pickerWindow.isDestroyed()) return
        // 若用户已在页面加载完成前点击取色，这里补齐启动采样
        if (pendingStartDisplay && resolvePick) {
            const d = pendingStartDisplay
            pendingStartDisplay = null
            startCaptureLoop(d)
        }
    })

    pickerWindow.loadURL('data:text/html;charset=utf-8,' + encodeURIComponent(PICKER_HTML))

    pickerWindow.on('closed', () => {
        pickerWindow = null
        pickerReady = false
        pendingStartDisplay = null
        if (resolvePick) stopPicker({ canceled: true })
    })
}

// ── 销毁取色窗口（主窗口关闭时调用，2026-10-14） ──────────────────────────
/**
 * 为什么必须**销毁**而不是继续保留隐藏窗口（实机事故根因）：
 *   本模块为省开销"预创建 + 用后只 hide 不 destroy"（见 stopPicker / ensurePickerWindow），
 *   而 Electron 的 `window-all-closed` 按**全部 BrowserWindow** 计数——**隐藏窗口也算**。
 *   只要取色窗口还在，关闭主窗口后 `window-all-closed` 就永远不触发 ⇒ 不调 `app.quit()`
 *   ⇒ 界面没了、但 GUI 进程与（单机模式下）控制器/扫描节点/AiAgent 全部留在系统里，
 *   而托盘退出（走 app.quit）却正常——实机报障"点关闭按钮后四个进程都在"即此因。
 *   取色是低频操作，销毁后下次取色由 ensurePickerWindow 按需重建，无可感知损失。
 */
export function disposeColorPicker(): void {
    if (captureTimer) {
        clearInterval(captureTimer)
        captureTimer = null
    }
    // 先取走回调并 resolve（取消），再销毁窗口：避免销毁流程里再走一遍 stopPicker 覆盖结果
    if (resolvePick) {
        const done = resolvePick
        resolvePick = null
        done({ canceled: true })
    }
    const w = pickerWindow
    pickerWindow = null // 先置空：窗口 'closed' 回调与任何重入都看到 null
    pickerReady = false
    pendingStartDisplay = null
    currentBitmap = null
    currentDisplayId = -1
    tickCount = 0
    if (w && !w.isDestroyed()) {
        try {
            w.destroy()
        } catch {
            // 窗口可能已销毁
        }
    }
}

// ── 启动取色采样：捕获首帧并建立轮询 ─────────────────────────────────
function startCaptureLoop(display: Display): void {
    currentDisplayId = display.id
    if (captureTimer) {
        clearInterval(captureTimer)
        captureTimer = null
    }
    captureDisplayBitmap(display).then((bmp) => {
        if (!bmp || !pickerWindow || pickerWindow.isDestroyed()) return
        currentBitmap = bmp
        emitColor(screen.getCursorScreenPoint(), display)
    })
    captureTimer = setInterval(tick, 100)
}

// ── 取色窗口内嵌页面（全透明，仅小圆圈 + 信息面板可见） ───────────────
const PICKER_HTML: string = `
<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
  html, body { margin: 0; padding: 0; overflow: hidden; background: transparent; cursor: crosshair; }
  #stage { position: fixed; left: 0; top: 0; width: 100%; height: 100%; }
  #panel {
    position: fixed; left: 0; top: 0; z-index: 9; display: none;
    padding: 6px 10px; border-radius: 8px;
    background: rgba(17, 24, 39, 0.9); color: #f9fafb;
    font-family: Consolas, Menlo, monospace; font-size: 12px; line-height: 1.6;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.35);
    user-select: none; pointer-events: none; white-space: nowrap;
  }
  #panel .swatch { display: inline-block; width: 12px; height: 12px; border-radius: 3px;
    border: 1px solid rgba(255,255,255,0.6); vertical-align: -2px; margin-right: 6px; }
  #panel .tip { color: #9ca3af; }
</style>
</head>
<body>
<canvas id="stage"></canvas>
<div id="panel">
  <span class="swatch" id="swatch"></span><span id="hex"></span>&nbsp;&nbsp;<span id="rgb"></span>
  <div class="tip">左键取色 · Esc / 右键取消</div>
</div>
<script>
const { ipcRenderer } = require('electron')
const stage = document.getElementById('stage')
const ctx = stage.getContext('2d')
const panel = document.getElementById('panel')
let last = null

function resize() {
  stage.width = window.innerWidth
  stage.height = window.innerHeight
  draw()
}

function draw() {
  ctx.clearRect(0, 0, stage.width, stage.height)
  if (!last) { panel.style.display = 'none'; return }

  const { clientX, clientY, hex, rgb } = last
  const cx = clientX
  const cy = clientY
  const R = 18 // 小圆圈半径（约 36px 直径）

  // 圆圈内部填充当前采样颜色
  ctx.beginPath()
  ctx.arc(cx, cy, R, 0, Math.PI * 2)
  ctx.fillStyle = hex
  ctx.fill()

  // 外圈白色描边 + 轻微阴影，保证浅色背景下也能看清圆圈
  ctx.shadowColor = 'rgba(0,0,0,0.35)'
  ctx.shadowBlur = 6
  ctx.strokeStyle = '#ffffff'
  ctx.lineWidth = 2
  ctx.stroke()
  ctx.shadowColor = 'transparent'
  ctx.shadowBlur = 0

  // 中心十字定位线
  ctx.strokeStyle = 'rgba(255,255,255,0.95)'
  ctx.lineWidth = 1
  ctx.beginPath()
  ctx.moveTo(cx - 7, cy); ctx.lineTo(cx + 7, cy)
  ctx.moveTo(cx, cy - 7); ctx.lineTo(cx, cy + 7)
  ctx.stroke()

  // 信息面板
  document.getElementById('hex').textContent = hex
  document.getElementById('rgb').textContent = rgb
  document.getElementById('swatch').style.background = hex
  panel.style.display = 'block'

  // 面板默认放在圆圈右下方，越界时翻转到左/上方
  const gap = 24
  const pw = panel.offsetWidth
  const ph = panel.offsetHeight
  let left = cx + gap
  let top = cy + gap
  if (left + pw > window.innerWidth - 8) left = cx - gap - pw
  if (top + ph > window.innerHeight - 8) top = cy - gap - ph
  panel.style.left = left + 'px'
  panel.style.top = top + 'px'
}

window.addEventListener('resize', resize)
stage.addEventListener('click', () => ipcRenderer.send('color-picker:pick'))
stage.addEventListener('contextmenu', (e) => { e.preventDefault(); ipcRenderer.send('color-picker:cancel') })
window.addEventListener('keydown', (e) => { if (e.key === 'Escape') ipcRenderer.send('color-picker:cancel') })
ipcRenderer.on('color-picker:update', (_e, data) => { last = data; draw() })
resize()
</script>
</body>
</html>
`

// ── 注册 IPC（由主进程入口调用） ──────────────────────────────────────
export function initColorPicker(): void {
    // 应用启动时预创建取色窗口（隐藏），用户点击取色时直接复用，减少窗口创建带来的卡顿
    ensurePickerWindow()

    // 开始取色：复用全屏透明窗口并开始采样，返回 Promise，点击/Esc 后 resolve
    ipcMain.handle('color-picker:start', async () => {
        // 若上一次取色未结束，先取消
        if (resolvePick) stopPicker({ canceled: true })

        return new Promise<any>((resolve) => {
            resolvePick = resolve

            const display = screen.getPrimaryDisplay()

            // 复用已创建的取色窗口（若此前被销毁则重建）
            ensurePickerWindow()
            if (!pickerWindow || pickerWindow.isDestroyed()) {
                stopPicker({ canceled: true })
                return
            }

            pickerWindow.setBounds(display.bounds)
            pickerWindow.setAlwaysOnTop(true, 'screen-saver')
            pickerWindow.show()

            if (pickerReady) {
                // 页面已加载完成，直接启动采样
                startCaptureLoop(display)
            } else {
                // 页面尚未加载完成，did-finish-load 回调里会自动启动采样
                pendingStartDisplay = display
            }
        })
    })

    // 点击左键取色：直接用缓存位图同步采样并返回，避免点击时再次异步截图引入延迟与竞态
    ipcMain.on('color-picker:pick', () => {
        const cursor = screen.getCursorScreenPoint()
        const display = screen.getDisplayNearestPoint(cursor)

        const color = sampleColor(cursor, display)
        if (color) {
            stopPicker({ canceled: false, r: color.r, g: color.g, b: color.b, hex: color.hex, rgb: color.rgb })
        } else {
            stopPicker({ canceled: true })
        }
    })

    // Esc / 右键取消
    ipcMain.on('color-picker:cancel', () => {
        stopPicker({ canceled: true })
    })
}
