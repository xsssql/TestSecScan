/**
 * upgradeBatchFailure.test.ts —— 控制器批次失败主动通知 GUI（2026-11-10）
 *
 * 背景：此前批次失败路径永远不会发 UpgradeApplyGui，GUI 只能在 waitControllerBatchReady
 * 里干等 15 分钟超时。现在控制器失败即推 UpgradeBatchFailed（含快照），GUI 立即结束等待
 * 并展示失败节点。
 *
 * 覆盖两种时序：
 *   ① 正常：StartUpgradeBatchResult 先到，失败事件后到 → 唤醒挂起的等待者；
 *   ② 竞态：失败事件比回包先到 → 先缓存，回包后立即消费（不应丢事件）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import {
  initControllerTransport, resetControllerTransport, handleUpgradeFrame,
} from '../electron/eleMain/update/controllerTransport.ts'
import {
  CMD_START_UPGRADE_BATCH, CMD_START_UPGRADE_BATCH_RESULT, CMD_UPGRADE_BATCH_FAILED,
  type StartUpgradeBatchReply,
} from '../electron/eleMain/upgradeproto.ts'
import { initUpdateModule, applyUpdate } from '../electron/eleMain/update/updater.ts'

function memConfig(initial: Record<string, any> = {}) {
  const store: Record<string, any> = { ...initial }
  return { get: (k: string, d: any) => (k in store ? store[k] : d), set: (k: string, v: any) => { store[k] = v } }
}

function failedPayload() {
  return {
    BatchID: 'b1',
    Error: '推送节点 node1 失败：分片写入失败',
    Batch: {
      ID: 'b1', Mode: 'portable', Channel: 'stable', State: 'failed',
      Error: '推送节点 node1 失败：分片写入失败',
      Targets: [
        {
          Kind: 'scanner', UUID: 'n1', Name: 'node1', Component: 'scanner',
          CurrentVersion: '1.0.0', TargetVersion: '1.4.5', OS: 'windows', Arch: 'amd64',
          Form: 'binary', State: 'failed', Error: '分片写入失败', Progress: 0,
        },
      ],
    },
  }
}

function wireController(opts: { failureFirst?: boolean } = {}) {
  const sent: string[] = []
  initControllerTransport({
    send: (cmd: string, reqID: string, payload: unknown) => {
      if (cmd !== CMD_START_UPGRADE_BATCH) return false
      sent.push(cmd)
      const reply: StartUpgradeBatchReply = {
        Success: true,
        Batch: {
          ID: 'b1', Mode: 'portable', Channel: 'stable', State: 'pushing',
          Targets: [],
        },
      }
      const pushFailure = (): void => {
        handleUpgradeFrame(CMD_UPGRADE_BATCH_FAILED, '', {
          CommandA: CMD_UPGRADE_BATCH_FAILED,
          Data: failedPayload(),
        })
      }
      if (opts.failureFirst) {
        setTimeout(pushFailure, 0)
        setTimeout(() => handleUpgradeFrame(CMD_START_UPGRADE_BATCH_RESULT, reqID,
          { CommandA: CMD_START_UPGRADE_BATCH_RESULT, Data: reply }), 30)
      } else {
        setTimeout(() => handleUpgradeFrame(CMD_START_UPGRADE_BATCH_RESULT, reqID,
          { CommandA: CMD_START_UPGRADE_BATCH_RESULT, Data: reply }), 0)
        setTimeout(pushFailure, 30)
      }
      return true
    },
  })
  return { sent }
}

function pkgOf() {
  return {
    id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
    version: '1.4.5', channel: 'stable', fileName: 'pkg.zip', size: 10,
    sha256: 'a'.repeat(64), url: 'http://controller.invalid/pkg.zip',
    mandatory: false, releasedAt: '2026-11-10T00:00:00Z',
    viaController: true,
  }
}

async function runCase(failureFirst: boolean): Promise<{ elapsed: number; events: string[] }> {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-batch-fail-'))
  const pkgPath = path.join(root, 'downloaded.zip')
  fs.writeFileSync(pkgPath, 'x')
  const events: string[] = []
  try {
    wireController({ failureFirst })
    initUpdateModule({
      root,
      config: memConfig({ 'config.Update.UseController': true }),
      self: () => ({ component: 'gui', version: '1.0.0', os: 'windows', arch: 'amd64', form: 'portable' }),
      emit: (e: any) => events.push(String(e?.type || '')),
      requestQuit: () => { events.push('quit') },
      log: () => {},
    })
    const started = Date.now()
    await assert.rejects(
      applyUpdate(pkgOf() as any, pkgPath),
      /node1|分片写入失败|推送节点/,
      '批次失败必须立即以失败结束（且带失败节点信息）',
    )
    return { elapsed: Date.now() - started, events }
  } finally {
    resetControllerTransport()
    fs.rmSync(root, { recursive: true, force: true })
  }
}

test('批次失败：回包后收到失败事件 → 立即结束等待并展示失败节点', async () => {
  const { elapsed, events } = await runCase(false)
  assert.ok(elapsed < 2000, `应远早于 15 分钟超时（实际 ${elapsed}ms）`)
  assert.ok(!events.includes('applying'), '批次失败绝不能进入应用阶段')
  assert.ok(!events.includes('quit'), '批次失败不能退出 GUI')
})

test('批次失败：失败事件先于回包到达也不丢失（缓存后立即消费）', async () => {
  const { elapsed, events } = await runCase(true)
  assert.ok(elapsed < 2000, `失败事件先到时也应立即结束（实际 ${elapsed}ms）`)
  assert.ok(!events.includes('applying'), '批次失败绝不能进入应用阶段')
})
