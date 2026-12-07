/**
 * updateDownloadResume.test.ts —— 升级包断点续传 / 已完成包复用（2026-11-05）
 *
 * 用户要求：
 *   1. 下载支持断点续传；
 *   2. 重启后已下载完成的包必须按 hash 复用，不能每次重启重新下载；
 *   3. 同名同版本**换包**（云端 sha256 变了）时，旧 .part 不能拿来续传 —— 必须从头下载。
 *
 * 这里的服务端实现只覆盖 Range 语义（206 + Content-Range），正是 downloadToFile 依赖的部分。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'
import type { AddressInfo } from 'node:net'
import { downloadToFile, downloadPartPath } from '../electron/eleMain/update/httpClient.ts'
import { initUpdateModule, ensureDownloaded, cancelDownload } from '../electron/eleMain/update/updater.ts'
import { isDownloadCancelled } from '../electron/eleMain/update/cancel.ts'

function sha(buf: Buffer): string {
  return crypto.createHash('sha256').update(buf).digest('hex')
}

function tmpRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-resume-'))
}

/** 支持 Range 的下载服务（记录每次请求的 Range 头） */
async function startRangeServer(content: Buffer) {
  const ranges: string[] = []
  let requests = 0
  const server = http.createServer((req, res) => {
    requests++
    const range = String(req.headers.range || '')
    ranges.push(range)
    if (range) {
      const m = /^bytes=(\d+)-/.exec(range)
      const start = m ? Number(m[1]) : 0
      if (start >= content.length) {
        res.writeHead(416, { 'Content-Range': `bytes */${content.length}` })
        res.end()
        return
      }
      res.writeHead(206, {
        'Content-Length': content.length - start,
        'Content-Range': `bytes ${start}-${content.length - 1}/${content.length}`,
      })
      res.end(content.subarray(start))
      return
    }
    res.writeHead(200, { 'Content-Length': content.length })
    res.end(content)
  })
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r))
  const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/pkg.zip`
  return {
    url,
    ranges,
    requests: () => requests,
    close: () => new Promise<void>((r) => {
      server.closeAllConnections?.()
      server.close(() => r())
    }),
  }
}

/** 慢速下载服务：分片写响应，便于在中途稳定地触发取消 */
async function startSlowServer(content: Buffer) {
  let aborted = false
  const server = http.createServer((req, res) => {
    res.writeHead(200, { 'Content-Length': content.length })
    let off = 0
    const tick = (): void => {
      if (aborted || off >= content.length) {
        try { res.end() } catch { /* 客户端已断开 */ }
        return
      }
      const end = Math.min(off + 4096, content.length)
      try { res.write(content.subarray(off, end)) } catch { /* ignore */ }
      off = end
      setTimeout(tick, 15)
    }
    req.on('close', () => { aborted = true })
    tick()
  })
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r))
  return {
    url: `http://127.0.0.1:${(server.address() as AddressInfo).port}/pkg.zip`,
    close: () => new Promise<void>((r) => {
      server.closeAllConnections?.()
      server.close(() => r())
    }),
  }
}

test('断点续传：part 的 hash 与云端一致时用 Range 续传', async () => {
  const content = Buffer.alloc(100_000, 7)
  const digest = sha(content)
  const srv = await startRangeServer(content)
  const root = tmpRoot()
  const dest = path.join(root, 'pkg.zip')
  try {
    // 模拟上一次下载中断：已落盘前 40KB，part 名带云端 sha256
    fs.writeFileSync(downloadPartPath(dest, digest), content.subarray(0, 40_000))

    const r = await downloadToFile(srv.url, dest, {
      resume: true,
      resumeKey: digest,
      expectedSha256: digest,
      expectedSize: content.length,
    })
    assert.equal(r.resumedFrom, 40_000, '应从 40KB 处续传')
    assert.equal(srv.ranges[0], 'bytes=40000-', '续传请求必须带正确的 Range')
    assert.deepEqual(fs.readFileSync(dest), content, '续传后文件内容必须逐字节一致')
    assert.equal(r.sha256, digest)
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

test('同版本换包：云端 hash 变化时不得续传旧 part，必须从头下载', async () => {
  const oldContent = Buffer.alloc(60_000, 1)
  const newContent = Buffer.alloc(60_000, 2)
  const oldSha = sha(oldContent)
  const newSha = sha(newContent)
  const srv = await startRangeServer(newContent)
  const root = tmpRoot()
  const dest = path.join(root, 'pkg.zip')
  try {
    // 旧 part（旧 hash 命名）+ 旧版遗留的固定名 part，两者都不能被续传
    fs.writeFileSync(downloadPartPath(dest, oldSha), oldContent.subarray(0, 20_000))
    fs.writeFileSync(dest + '.part', oldContent.subarray(0, 20_000))

    const r = await downloadToFile(srv.url, dest, {
      resume: true,
      resumeKey: newSha,
      expectedSha256: newSha,
      expectedSize: newContent.length,
    })
    assert.equal(r.resumedFrom, 0, 'hash 不一致时必须从零下载')
    assert.equal(srv.ranges[0], '', 'hash 不一致时不得发送 Range（否则会拼出坏包）')
    assert.deepEqual(fs.readFileSync(dest), newContent)
    assert.equal(fs.existsSync(downloadPartPath(dest, oldSha)), false, '旧 hash 的 part 应被清理')
    assert.equal(fs.existsSync(dest + '.part'), false, '旧版固定名 part 应被清理')
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

test('崩溃恢复：part 已完整且 hash 命中时直接落盘，不再发请求', async () => {
  const content = Buffer.alloc(30_000, 9)
  const digest = sha(content)
  const srv = await startRangeServer(content)
  const root = tmpRoot()
  const dest = path.join(root, 'pkg.zip')
  try {
    fs.writeFileSync(downloadPartPath(dest, digest), content)
    const r = await downloadToFile(srv.url, dest, {
      resume: true,
      resumeKey: digest,
      expectedSha256: digest,
      expectedSize: content.length,
    })
    assert.equal(srv.requests(), 0, '完整 part 命中 hash 时不应再联网')
    assert.equal(r.resumedFrom, content.length)
    assert.deepEqual(fs.readFileSync(dest), content)
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

test('重启复用：已完成的包 hash 一致时不重新下载；hash 不一致时清掉旧包与旧 part 再下', async () => {
  const newContent = Buffer.alloc(50_000, 3)
  const oldContent = Buffer.alloc(50_000, 4)
  const newSha = sha(newContent)
  const oldSha = sha(oldContent)
  const srv = await startRangeServer(newContent)
  const root = tmpRoot()
  const dest = path.join(root, 'TestSecScan-update.zip')
  try {
    initUpdateModule({
      root,
      config: { get: (_k, d) => d, set: () => {} },
      self: () => ({ component: 'gui', version: '1.0.0', os: 'windows', arch: 'amd64', form: 'portable' }),
      emit: () => {},
      requestQuit: () => {},
      log: () => {},
    })
    const pkg = {
      id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
      version: '1.4.5', channel: 'stable', fileName: 'pkg.zip',
      size: newContent.length, sha256: newSha, url: srv.url,
      mandatory: false, releasedAt: '2026-11-05T00:00:00Z',
    }

    // ① 旧包（同大小、不同 hash）+ 旧 part：应全部清掉，全新下载
    fs.writeFileSync(dest, oldContent)
    fs.writeFileSync(downloadPartPath(dest, oldSha), oldContent.subarray(0, 10_000))
    const dl = await ensureDownloaded(pkg as any)
    assert.equal(dl.path, dest)
    assert.equal(srv.ranges[0], '', '旧包/旧 part 不该被续传或复用')
    assert.deepEqual(fs.readFileSync(dest), newContent)

    // ② 再次调用：hash 一致，0 请求直接复用（模拟用户没安装就重启）
    const before = srv.requests()
    const again = await ensureDownloaded(pkg as any)
    assert.equal(again.path, dest)
    assert.equal(srv.requests(), before, '已完成且 hash 一致的包不得重新下载')
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

test('换包现场：旧正式包 hash 不符时，保留当前 sha 的 part 继续续传', async () => {
  const content = Buffer.alloc(60_000, 5)
  const digest = sha(content)
  const oldContent = Buffer.alloc(60_000, 6)
  const srv = await startRangeServer(content)
  const root = tmpRoot()
  const dest = path.join(root, 'TestSecScan-update.zip')
  try {
    initUpdateModule({
      root,
      config: { get: (_k, d) => d, set: () => {} },
      self: () => ({ component: 'gui', version: '1.0.0', os: 'windows', arch: 'amd64', form: 'portable' }),
      emit: () => {},
      requestQuit: () => {},
      log: () => {},
    })
    const pkg = {
      id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
      version: '1.4.5', channel: 'stable', fileName: 'pkg.zip',
      size: content.length, sha256: digest, url: srv.url,
      mandatory: false, releasedAt: '2026-11-05T00:00:00Z',
    }
    // 旧正式包（hash 不符） + 当前 sha 命名的 part（前 20KB）
    fs.writeFileSync(dest, oldContent)
    fs.writeFileSync(downloadPartPath(dest, digest), content.subarray(0, 20_000))
    await ensureDownloaded(pkg as any)
    assert.equal(srv.ranges[0], 'bytes=20000-', '旧正式包不能导致当前 part 被删')
    assert.deepEqual(fs.readFileSync(dest), content)
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

// ───────────────────────── 取消下载（2026-11-10）─────────────────────────

test('取消下载：中断传输并保留 .part（下次可续传），不产生正式包', async () => {
  const content = Buffer.alloc(400_000, 11)
  const digest = sha(content)
  const srv = await startSlowServer(content)
  const root = tmpRoot()
  const dest = path.join(root, 'pkg.zip')
  const part = downloadPartPath(dest, digest)
  const ac = new AbortController()
  try {
    const p = downloadToFile(srv.url, dest, {
      resume: true,
      resumeKey: digest,
      expectedSha256: digest,
      expectedSize: content.length,
      progressIntervalMs: 10,
      signal: ac.signal,
    })
    // 收到第一段进度后再取消，确保确实是在传输中途
    await new Promise<void>((resolve) => {
      const timer = setInterval(() => {
        if (fs.existsSync(part) && fs.statSync(part).size > 0) {
          clearInterval(timer)
          resolve()
        }
      }, 10)
      setTimeout(() => { clearInterval(timer); resolve() }, 2000)
    })
    ac.abort()
    await assert.rejects(p, (e: any) => isDownloadCancelled(e))
    assert.equal(fs.existsSync(dest), false, '取消后不得留下看起来完整的正式包')
    assert.ok(fs.existsSync(part), '.part 必须保留，供下次续传')
    const size = fs.statSync(part).size
    assert.ok(size > 0 && size < content.length, `part 应为半截文件，实际 ${size}`)
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

test('取消后台/排队下载：在跑的任务中断，排队任务不得重新开始下载', async () => {
  const content = Buffer.alloc(500_000, 12)
  const digest = sha(content)
  const srv = await startSlowServer(content)
  const root = tmpRoot()
  const dest = path.join(root, 'TestSecScan-update.zip')
  const part = downloadPartPath(dest, digest)
  const events: string[] = []
  try {
    initUpdateModule({
      root,
      config: { get: (_k, d) => d, set: () => {} },
      self: () => ({ component: 'gui', version: '1.0.0', os: 'windows', arch: 'amd64', form: 'portable' }),
      emit: (e: any) => events.push(String(e?.type || '')),
      requestQuit: () => {},
      log: () => {},
    })
    const pkg = {
      id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
      version: '1.9.9', channel: 'stable', fileName: 'pkg.zip',
      size: content.length, sha256: digest, url: srv.url,
      mandatory: false, releasedAt: '2026-11-10T00:00:00Z',
    }

    // 两个并发请求：第一个真正下载，第二个在 downloadLock 上排队
    const first = ensureDownloaded(pkg as any)
    const second = ensureDownloaded(pkg as any)
    await new Promise<void>((resolve) => {
      const timer = setInterval(() => {
        if (fs.existsSync(part) && fs.statSync(part).size > 0) {
          clearInterval(timer)
          resolve()
        }
      }, 10)
      setTimeout(() => { clearInterval(timer); resolve() }, 3000)
    })
    const r = cancelDownload()
    assert.equal(r.cancelled, true, '有在跑的下载时应报告已取消')
    await assert.rejects(first, (e: any) => isDownloadCancelled(e), '在跑的任务应按取消结束')
    await assert.rejects(second, (e: any) => isDownloadCancelled(e), '排队任务不得在取消后重新下载')

    assert.ok(events.includes('download-cancelled'), '必须广播 download-cancelled 事件')
    assert.ok(!events.includes('download-done'), '取消后不得广播 download-done')
    assert.equal(fs.existsSync(dest), false)
    assert.ok(fs.existsSync(part) && fs.statSync(part).size > 0, '.part 应保留')
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})

test('取消后重新下载：新任务使用新代次并可正常完成（续传）', async () => {
  const content = Buffer.alloc(200_000, 13)
  const digest = sha(content)
  const srv = await startRangeServer(content)
  const root = tmpRoot()
  const dest = path.join(root, 'TestSecScan-update.zip')
  const part = downloadPartPath(dest, digest)
  try {
    initUpdateModule({
      root,
      config: { get: (_k, d) => d, set: () => {} },
      self: () => ({ component: 'gui', version: '1.0.0', os: 'windows', arch: 'amd64', form: 'portable' }),
      emit: () => {},
      requestQuit: () => {},
      log: () => {},
    })
    const pkg = {
      id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
      version: '1.9.9', channel: 'stable', fileName: 'pkg.zip',
      size: content.length, sha256: digest, url: srv.url,
      mandatory: false, releasedAt: '2026-11-10T00:00:00Z',
    }
    // 模拟"取消时留下的半截 part"
    fs.writeFileSync(part, content.subarray(0, 50_000))
    cancelDownload() // 递增代次（无在跑任务，返回 false）
    const dl = await ensureDownloaded(pkg as any)
    assert.equal(dl.path, dest)
    assert.equal(srv.ranges[0], 'bytes=50000-', '取消后重新升级应续传而不是从零下载')
    assert.deepEqual(fs.readFileSync(dest), content)
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
    await srv.close()
  }
})
