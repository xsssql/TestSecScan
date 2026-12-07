/**
 * eleMain/update/controllerTransport.ts —— GUI ↔ 控制器 的升级通道（2026-11-05）
 *
 * 背景：GUI 在内网，不能直连 TestSecVulnService；控制器可能通过 wasm.ProxyUrl 出网。
 * 本模块把“问控制器要清单/批次/包分片”封装成请求-回执 + 分片续传，供 updater.ts 使用。
 *
 * ## 请求-回执配对
 * GUI → 控制器：`MainGui/<cmd>`，Command3=reqID（控制器不会改写 Command3），
 * 控制器 → GUI：`ToGuiVueData/<cmd>Result`，Command3=GUI UUID（路由），Command4=reqID（配对）。
 * 因此这里按 `cmd4` 找等待者；超时/断线时清理等待者。
 *
 * ## 分片续传
 * 控制器返回的 `SHA256` 是云端清单的整包 hash。GUI 本地 part 命名为
 * `<dest>.<sha256>.part`：云端同名同版本换包（hash 变）时找不到旧 part，自动从 0 下载。
 * 续传前先发一次 offset=partSize 的请求；控制器若发现清单 hash 与请求不一致会直接报错，
 * GUI 删除 part 从头再来 —— 这是“只有 hash 一致才续传”的落点。
 */

import fs from 'fs'
import path from 'path'
import crypto from 'crypto'
import { DownloadCancelledError, isDownloadCancelled, throwIfCancelled } from './cancel'
import {
  CMD_GET_UPGRADE_CAPABILITY, CMD_GET_UPGRADE_CAPABILITY_RESULT,
  CMD_GET_UPGRADE_INFO, CMD_GET_UPGRADE_INFO_RESULT,
  CMD_START_UPGRADE_BATCH, CMD_START_UPGRADE_BATCH_RESULT,
  CMD_GET_UPGRADE_BATCH_STATUS, CMD_GET_UPGRADE_BATCH_STATUS_RESULT,
  CMD_GET_UPGRADE_PACKAGE_CHUNK, CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT,
  CMD_UPGRADE_APPLY_GUI, CMD_UPGRADE_CONTROLLER_RESTART, CMD_UPGRADE_BATCH_FAILED,
  CMD_UPGRADE_GUI_SELF_PUSH_DONE,
  type GetUpgradeInfoReply, type GetUpgradeInfoRequest,
  type GetUpgradeBatchStatusReply, type GetUpgradeBatchStatusRequest,
  type GetUpgradePackageChunkReply, type GetUpgradePackageChunkRequest,
  type StartUpgradeBatchReply, type StartUpgradeBatchRequest,
  type UpgradeCapabilityReply,
  type UpgradeApplyGuiPayload, type UpgradeControllerRestartPayload, type UpgradeBatchFailedPayload,
  type UpgradeGuiSelfPushDonePayload, type UpgradePackage, type UpgradeSelfInfo,
} from '../upgradeproto'

export interface ControllerUpgradeEvent {
  type: 'apply-gui' | 'controller-restart' | 'batch-failed'
  payload: UpgradeApplyGuiPayload | UpgradeControllerRestartPayload | UpgradeBatchFailedPayload
}

export interface ControllerTransportDeps {
  /** 发一帧 MainGui（cmd3=reqID）；返回 false 表示 TCP 未连接 */
  send: (cmd2: string, cmd3: string, payload: unknown) => boolean
  /** 控制器 → GUI 的单向通知（apply/restart） */
  onEvent?: (e: ControllerUpgradeEvent) => void
  log?: (msg: string, ...args: any[]) => void
}

let deps: ControllerTransportDeps | null = null
let upgradeEventHandler: ((e: ControllerUpgradeEvent) => void) | null = null

export function initControllerTransport(d: ControllerTransportDeps): void {
  deps = d
}

/** 单测用：清空注入依赖（避免测试间串味）。 */
export function resetControllerTransport(): void {
  deps = null
  upgradeEventHandler = null
  for (const [, w] of waiters) clearTimeout(w.timer)
  waiters.clear()
}

/** 由升级模块注册：控制器通知 GUI「可以应用」「准备重启控制器」。 */
export function onControllerUpgradeEvent(cb: (e: ControllerUpgradeEvent) => void): void {
  upgradeEventHandler = cb
}

function need(): ControllerTransportDeps {
  if (!deps) throw new Error('控制器升级通道尚未初始化')
  return deps
}

let seq = 0
function newReqID(): string {
  seq += 1
  return `gui-upg-${Date.now()}-${seq}`
}

interface Waiter {
  resolve: (v: any) => void
  reject: (e: Error) => void
  timer: NodeJS.Timeout
}
const waiters = new Map<string, Waiter>()

function request<T>(cmd: string, payload: unknown, timeoutMs: number, signal?: AbortSignal): Promise<T> {
  const d = need()
  if (signal?.aborted) return Promise.reject(new DownloadCancelledError())
  const reqID = newReqID()
  return new Promise<T>((resolve, reject) => {
    let settled = false
    let onAbort: (() => void) | null = null
    const settle = (ok: boolean, v: any): void => {
      if (settled) return
      settled = true
      if (onAbort) signal?.removeEventListener('abort', onAbort)
      if (ok) resolve(v)
      else reject(v)
    }
    const timer = setTimeout(() => {
      waiters.delete(reqID)
      settle(false, new Error(`等待控制器回执超时（${timeoutMs}ms）：${cmd}`))
    }, timeoutMs)
    // 取消时**不要**等 120s 的分片回执超时：立即摘掉等待者并拒绝。
    // 控制器稍后回来的回执找不到 waiter 会被 handleUpgradeFrame 丢弃，属预期。
    onAbort = () => {
      waiters.delete(reqID)
      clearTimeout(timer)
      settle(false, new DownloadCancelledError())
    }
    if (signal) signal.addEventListener('abort', onAbort, { once: true })
    waiters.set(reqID, {
      resolve: (v) => { clearTimeout(timer); settle(true, v) },
      reject: (e) => { clearTimeout(timer); settle(false, e) },
      timer,
    })
    let ok = false
    try {
      ok = d.send(cmd, reqID, payload)
    } catch (e: any) {
      ok = false
      d.log?.('发送升级请求失败：', e?.message || e)
    }
    if (!ok) {
      // TcpClient 在未连接时会把帧入队（连接恢复后补发），这里**继续等待**，
      // 由超时兜底；立即 reject 会让“刚好在重连窗口”的请求永久失败。
      d.log?.('TCP 未就绪，升级请求已入队，等待连接恢复')
    }
  })
}

/** 解析 {CommandA, Data} 包裹 */
function unwrap(data: any): any {
  let v = data
  if (Buffer.isBuffer(v) || v instanceof Uint8Array) v = Buffer.from(v as any).toString('utf8')
  if (typeof v === 'string') {
    try { v = JSON.parse(v) } catch { return null }
  }
  if (!v || typeof v !== 'object') return null
  if ('CommandA' in v && 'Data' in (v as any)) return (v as any).Data
  return v
}

/**
 * 处理控制器发来的升级相关帧。返回 true 表示已消费（main.ts 不再下发给渲染层）。
 */
export function handleUpgradeFrame(cmd2: string, cmd4: string, rawData: any): boolean {
  if (cmd2 === CMD_UPGRADE_APPLY_GUI) {
    const payload = unwrap(rawData) as UpgradeApplyGuiPayload
    try { upgradeEventHandler?.({ type: 'apply-gui', payload }); deps?.onEvent?.({ type: 'apply-gui', payload }) } catch { /* ignore */ }
    return true
  }
  if (cmd2 === CMD_UPGRADE_CONTROLLER_RESTART) {
    const payload = unwrap(rawData) as UpgradeControllerRestartPayload
    try { upgradeEventHandler?.({ type: 'controller-restart', payload }); deps?.onEvent?.({ type: 'controller-restart', payload }) } catch { /* ignore */ }
    return true
  }
  if (cmd2 === CMD_UPGRADE_BATCH_FAILED) {
    // 2026-11-10：批次失败主动通知。GUI 据此立即结束 waitControllerBatchReady，
    // 不再干等 15 分钟超时；payload 带完整快照，面板可直接列出失败节点。
    const payload = unwrap(rawData) as UpgradeBatchFailedPayload
    try { upgradeEventHandler?.({ type: 'batch-failed', payload }); deps?.onEvent?.({ type: 'batch-failed', payload }) } catch { /* ignore */ }
    return true
  }
  const resultCmds = new Set([
    CMD_GET_UPGRADE_CAPABILITY_RESULT,
    CMD_GET_UPGRADE_INFO_RESULT, CMD_START_UPGRADE_BATCH_RESULT,
    CMD_GET_UPGRADE_BATCH_STATUS_RESULT, CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT,
  ])
  if (!resultCmds.has(cmd2)) return false
  const w = waiters.get(String(cmd4 || ''))
  if (!w) return false
  waiters.delete(String(cmd4))
  clearTimeout(w.timer)
  try {
    const payload = unwrap(rawData)
    if (payload == null) throw new Error('回执内容为空')
    w.resolve(payload)
  } catch (e: any) {
    w.reject(e)
  }
  return true
}

// ============================================================
// 对外 API
// ============================================================

/** 探测控制器是否支持中介式升级（旧控制器不识别 → 2.5s 超时后走 FallbackDirect）。 */
export async function probeUpgradeCapability(timeoutMs = 2500): Promise<UpgradeCapabilityReply | null> {
  try {
    const r = await request<UpgradeCapabilityReply>(CMD_GET_UPGRADE_CAPABILITY, {}, timeoutMs)
    return r && r.Supported ? r : null
  } catch {
    return null
  }
}

export async function getUpgradeInfo(self: UpgradeSelfInfo, channel: string, autoDownload = true): Promise<GetUpgradeInfoReply> {
  const req: GetUpgradeInfoRequest = { Channel: channel, Self: self, AutoDownload: !!autoDownload }
  return await request<GetUpgradeInfoReply>(CMD_GET_UPGRADE_INFO, req, 60_000)
}

export async function startUpgradeBatch(self: UpgradeSelfInfo, channel: string): Promise<StartUpgradeBatchReply> {
  const req: StartUpgradeBatchRequest = { Channel: channel, Self: self }
  return await request<StartUpgradeBatchReply>(CMD_START_UPGRADE_BATCH, req, 30_000)
}

export async function getUpgradeBatchStatus(batchID?: string): Promise<GetUpgradeBatchStatusReply> {
  const req: GetUpgradeBatchStatusRequest = { BatchID: batchID || '' }
  return await request<GetUpgradeBatchStatusReply>(CMD_GET_UPGRADE_BATCH_STATUS, req, 15_000)
}

export function sendUpgradeGuiSelfPushDone(payload: UpgradeGuiSelfPushDonePayload): boolean {
  try {
    return need().send(CMD_UPGRADE_GUI_SELF_PUSH_DONE, '', payload)
  } catch {
    return false
  }
}

export function partPathForController(dest: string, sha256: string): string {
  return `${dest}.${String(sha256 || '').toLowerCase()}.part`
}

function cleanupStaleParts(dest: string, keep: string): void {
  const dir = path.dirname(dest)
  const base = path.basename(dest)
  let names: string[] = []
  try { names = fs.readdirSync(dir) } catch { return }
  for (const n of names) {
    if (n === path.basename(keep)) continue
    if (n === base + '.part' || (n.startsWith(base + '.') && n.endsWith('.part'))) {
      try { fs.rmSync(path.join(dir, n), { force: true }) } catch { /* ignore */ }
    }
  }
}

function sha256FileSync(p: string): string {
  const h = crypto.createHash('sha256')
  const fd = fs.openSync(p, 'r')
  try {
    const buf = Buffer.alloc(256 * 1024)
    let n = 0
    while ((n = fs.readSync(fd, buf, 0, buf.length, null)) > 0) h.update(buf.subarray(0, n))
  } finally {
    fs.closeSync(fd)
  }
  return h.digest('hex')
}

export interface ControllerDownloadResult {
  path: string
  sha256: string
  size: number
}

export interface ControllerDownloadOptions {
  onProgress?: (received: number, total: number) => void
  log?: (msg: string, ...args: any[]) => void
  /** 用户取消下载（2026-11-10）：中断等待中的分片回执，.part 保留可续传 */
  signal?: AbortSignal
}

/**
 * 从控制器分片下载升级包到 dest。支持断点续传、云端换包检测、完成后 sha256 校验。
 */
export async function downloadFromController(
  pkg: UpgradePackage,
  dest: string,
  opts: ControllerDownloadOptions = {},
): Promise<ControllerDownloadResult> {
  throwIfCancelled(opts.signal)
  const sha = String(pkg.sha256 || '').toLowerCase()
  if (!sha || sha.length !== 64) throw new Error('清单缺少合法 sha256，拒绝下载')
  const part = partPathForController(dest, sha)
  cleanupStaleParts(dest, part)

  // 续传：先按本地 part 大小要下一片；控制器会先比对云端 hash，不一致直接报错。
  let offset = 0
  try {
    if (fs.existsSync(part)) offset = fs.statSync(part).size
  } catch { offset = 0 }

  let attempt = 0
  const cacheWaitStart = Date.now()
  for (;;) {
    throwIfCancelled(opts.signal)
    attempt++
    try {
      const out = await downloadChunks(pkg, dest, part, offset, opts)
      return out
    } catch (e: any) {
      // 取消不是失败：绝不重试，也绝不删 .part
      if (isDownloadCancelled(e) || opts.signal?.aborted) throw new DownloadCancelledError()
      const msg = String(e?.message || e)
      opts.log?.('控制器分片下载失败：', msg)
      // 控制器还在出网缓存这个包：保持 part，等它缓存好再继续（最长 20 分钟）
      if (/正在缓存|尚未缓存/.test(msg) && Date.now() - cacheWaitStart < 20 * 60 * 1000) {
        await new Promise((r) => setTimeout(r, 2000))
        continue
      }
      // 云端包变化 / 续传内容拼接后 hash 不符：删掉重来一次
      if (attempt === 1 && /云端包已变化|校验失败|hash|sha256/i.test(msg)) {
        try { fs.rmSync(part, { force: true }) } catch { /* ignore */ }
        try { fs.rmSync(dest, { force: true }) } catch { /* ignore */ }
        offset = 0
        continue
      }
      throw e
    }
  }
}

async function downloadChunks(
  pkg: UpgradePackage,
  dest: string,
  part: string,
  startOffset: number,
  opts: ControllerDownloadOptions,
): Promise<ControllerDownloadResult> {
  let offset = startOffset
  const flags = offset > 0 ? 'a' : 'w'
  fs.mkdirSync(path.dirname(part), { recursive: true })
  const ws = fs.createWriteStream(part, { flags })
  try {
    for (;;) {
      throwIfCancelled(opts.signal)
      const req: GetUpgradePackageChunkRequest = {
        Component: pkg.component, Version: pkg.version, OS: pkg.os, Arch: pkg.arch, Form: pkg.form,
        SHA256: pkg.sha256, Offset: offset,
      }
      const r = await request<GetUpgradePackageChunkReply>(CMD_GET_UPGRADE_PACKAGE_CHUNK, req, 120_000, opts.signal)
      if (!r.Success) throw new Error(r.Error || '控制器拒绝提供升级包分片')
      if (!r.SHA256 || r.SHA256.toLowerCase() !== String(pkg.sha256).toLowerCase()) {
        throw new Error(`云端包已变化（请求 ${pkg.sha256}，控制器 ${r.SHA256}）`)
      }
      const buf = r.Base64 ? Buffer.from(r.Base64, 'base64') : Buffer.alloc(0)
      if (buf.length > 0) {
        if (!ws.write(buf)) await new Promise<void>((resolve) => ws.once('drain', resolve))
        offset += buf.length
        opts.onProgress?.(offset, Number(r.Total) || Number(pkg.size) || offset)
      }
      if (r.Last || buf.length === 0) break
    }
  } finally {
    await new Promise<void>((resolve, reject) => {
      ws.end((err?: Error | null) => (err ? reject(err) : resolve()))
    })
  }

  const size = fs.statSync(part).size
  if (Number(pkg.size) > 0 && size !== Number(pkg.size)) {
    throw new Error(`升级包大小不符：期望 ${pkg.size}，实际 ${size}`)
  }
  const got = sha256FileSync(part)
  if (got !== String(pkg.sha256).toLowerCase()) {
    throw new Error(`升级包校验失败：期望 ${pkg.sha256}，实际 ${got}`)
  }
  if (fs.existsSync(dest)) fs.rmSync(dest, { force: true })
  fs.renameSync(part, dest)
  return { path: dest, sha256: got, size }
}
