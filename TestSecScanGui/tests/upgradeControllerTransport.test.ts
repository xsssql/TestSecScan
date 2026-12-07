/**
 * upgradeControllerTransport.test.ts —— GUI 从控制器分片下载升级包（2026-11-05）
 *
 * 覆盖：正常分片拼包、按本地 part 续传、云端包变化时拒绝续传并从 0 重来。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import {
  initControllerTransport, downloadFromController, partPathForController, handleUpgradeFrame,
} from '../electron/eleMain/update/controllerTransport.ts'
import {
  CMD_GET_UPGRADE_PACKAGE_CHUNK, CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT,
  type GetUpgradePackageChunkReply, type GetUpgradePackageChunkRequest, type UpgradePackage,
} from '../electron/eleMain/upgradeproto.ts'
import { isDownloadCancelled } from '../electron/eleMain/update/cancel.ts'

const CHUNK = 16 * 1024

function sha(buf: Buffer): string {
  return crypto.createHash('sha256').update(buf).digest('hex')
}

function tmpDir(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-ctrl-dl-'))
}

function wireFakeController(content: Buffer, opts: { rejectResume?: boolean } = {}) {
  const offsets: number[] = []
  let rejectOnce = !!opts.rejectResume
  initControllerTransport({
    send: (cmd: string, reqID: string, payload: unknown) => {
      if (cmd !== CMD_GET_UPGRADE_PACKAGE_CHUNK) return false
      const req = payload as GetUpgradePackageChunkRequest
      offsets.push(req.Offset)
      setTimeout(() => {
        let reply: GetUpgradePackageChunkReply
        if (rejectOnce && req.Offset > 0) {
          rejectOnce = false
          reply = {
            Success: false, Error: '云端包已变化，请从头下载', Component: req.Component,
            Version: req.Version, OS: req.OS, Arch: req.Arch, Form: req.Form,
            SHA256: req.SHA256, Offset: req.Offset, Total: content.length, Last: false,
          }
        } else {
          const start = req.Offset
          const buf = content.subarray(start, Math.min(start + CHUNK, content.length))
          reply = {
            Success: true, Component: req.Component, Version: req.Version, OS: req.OS,
            Arch: req.Arch, Form: req.Form, SHA256: req.SHA256, Offset: start,
            Total: content.length, Base64: buf.toString('base64'),
            Last: start + buf.length >= content.length,
          }
        }
        handleUpgradeFrame(CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT, reqID,
          { CommandA: CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT, Data: reply })
      }, 0)
      return true
    },
  })
  return { offsets }
}

function pkgOf(content: Buffer): UpgradePackage {
  return {
    id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
    version: '1.4.5', channel: 'stable', fileName: 'pkg.zip',
    size: content.length, sha256: sha(content), url: 'http://controller.invalid/pkg.zip',
    mandatory: false, releasedAt: '2026-11-05T00:00:00Z',
  }
}

test('控制器分片下载：正常拼包 + sha256 校验', async () => {
  const content = Buffer.alloc(50_000)
  for (let i = 0; i < content.length; i++) content[i] = i % 251
  const pkg = pkgOf(content)
  const { offsets } = wireFakeController(content)
  const dir = tmpDir()
  try {
    const dest = path.join(dir, 'pkg.zip')
    const r = await downloadFromController(pkg, dest, {})
    assert.deepEqual(fs.readFileSync(dest), content)
    assert.equal(r.sha256, pkg.sha256)
    assert.ok(offsets.length >= 3, `应分多片，实际 ${offsets.length}`)
    assert.equal(offsets[0], 0)
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
})

test('控制器分片下载：本地已有 part 时按 offset 续传', async () => {
  const content = Buffer.alloc(40_000, 7)
  const pkg = pkgOf(content)
  const { offsets } = wireFakeController(content)
  const dir = tmpDir()
  try {
    const dest = path.join(dir, 'pkg.zip')
    const part = partPathForController(dest, pkg.sha256)
    fs.writeFileSync(part, content.subarray(0, 12_000))
    await downloadFromController(pkg, dest, {})
    assert.equal(offsets[0], 12_000, '应从本地 part 大小处续传')
    assert.deepEqual(fs.readFileSync(dest), content)
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
})

test('控制器分片下载：云端包变化时拒绝续传并从 0 重来', async () => {
  const content = Buffer.alloc(30_000, 3)
  const pkg = pkgOf(content)
  const { offsets } = wireFakeController(content, { rejectResume: true })
  const dir = tmpDir()
  try {
    const dest = path.join(dir, 'pkg.zip')
    const part = partPathForController(dest, pkg.sha256)
    fs.writeFileSync(part, content.subarray(0, 8_000))
    await downloadFromController(pkg, dest, {})
    assert.equal(offsets[0], 8_000, '第一次应按本地 part 续传')
    assert.equal(offsets[1], 0, '续传被拒后必须从 0 重新开始')
    assert.deepEqual(fs.readFileSync(dest), content)
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
})

test('控制器分片下载：取消后立即结束（不等 120s 回执超时）并保留 .part', async () => {
  const content = Buffer.alloc(40_000, 6)
  const pkg = pkgOf(content)
  const sent: number[] = []
  initControllerTransport({
    send: (cmd: string, reqID: string, payload: unknown) => {
      if (cmd !== CMD_GET_UPGRADE_PACKAGE_CHUNK) return false
      const req = payload as GetUpgradePackageChunkRequest
      sent.push(req.Offset)
      // 第一片正常回；后续分片永远不回（模拟控制器慢/卡住）
      if (req.Offset === 0) {
        setTimeout(() => {
          const buf = content.subarray(0, CHUNK)
          const reply: GetUpgradePackageChunkReply = {
            Success: true, Component: req.Component, Version: req.Version, OS: req.OS,
            Arch: req.Arch, Form: req.Form, SHA256: req.SHA256, Offset: 0,
            Total: content.length, Base64: buf.toString('base64'),
            Last: buf.length >= content.length,
          }
          handleUpgradeFrame(CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT, reqID,
            { CommandA: CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT, Data: reply })
        }, 0)
      }
      return true
    },
  })
  const dir = tmpDir()
  try {
    const dest = path.join(dir, 'pkg.zip')
    const part = partPathForController(dest, pkg.sha256)
    const ac = new AbortController()
    const p = downloadFromController(pkg, dest, { signal: ac.signal })
    // 等第二片请求发出（此时第一片必然已落盘）后再取消
    const started = Date.now()
    await new Promise<void>((resolve) => {
      const timer = setInterval(() => {
        if (sent.length >= 2) {
          clearInterval(timer)
          resolve()
        }
      }, 10)
      setTimeout(() => { clearInterval(timer); resolve() }, 3000)
    })
    ac.abort()
    await assert.rejects(p, (e: any) => isDownloadCancelled(e))
    const elapsed = Date.now() - started
    assert.ok(elapsed < 3000, `取消应尽快返回，实际 ${elapsed}ms`)
    assert.equal(sent.length, 2, '取消后不得再发新的分片请求')
    assert.equal(fs.existsSync(dest), false)
    assert.ok(fs.existsSync(part) && fs.statSync(part).size > 0, '.part 应保留供续传')
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
})
