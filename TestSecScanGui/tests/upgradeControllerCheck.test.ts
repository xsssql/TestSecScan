/**
 * upgradeControllerCheck.test.ts —— GUI 走控制器检查更新（2026-11-05）
 *
 * 验证：checkForUpdate 在 useController=true 时发 GetUpgradeInfo，并把控制器返回的
 * GUI 包标记为 viaController（后续下载必须走分片接口，不能回落到 pkg.url）。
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
  CMD_GET_UPGRADE_CAPABILITY, CMD_GET_UPGRADE_CAPABILITY_RESULT,
  CMD_GET_UPGRADE_INFO, CMD_GET_UPGRADE_INFO_RESULT,
  type GetUpgradeInfoReply, type GetUpgradeInfoRequest,
} from '../electron/eleMain/upgradeproto.ts'
import { initUpdateModule, checkForUpdate } from '../electron/eleMain/update/updater.ts'

function memConfig(initial: Record<string, any> = {}) {
  const store: Record<string, any> = { ...initial }
  return { get: (k: string, d: any) => (k in store ? store[k] : d), set: (k: string, v: any) => { store[k] = v } }
}

test('控制器检查：GetUpgradeInfo 结果转成 update-available 且标记 viaController', async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-ctrl-check-'))
  try {
    initControllerTransport({
      send: (cmd: string, reqID: string, payload: unknown) => {
        if (cmd === CMD_GET_UPGRADE_CAPABILITY) {
          setTimeout(() => handleUpgradeFrame(CMD_GET_UPGRADE_CAPABILITY_RESULT, reqID,
            { CommandA: CMD_GET_UPGRADE_CAPABILITY_RESULT, Data: { Success: true, Supported: true, Version: '1.4.5' } }), 0)
          return true
        }
        if (cmd !== CMD_GET_UPGRADE_INFO) return false
        const req = payload as GetUpgradeInfoRequest
        const reply: GetUpgradeInfoReply = {
          Success: true, ServerUrl: 'https://update.example', ProxyUsed: true,
          GUI: {
            Component: 'gui', CurrentVersion: req.Self.Version, LatestVersion: '1.4.5',
            Mandatory: false, Cached: true, CacheSize: 123,
            Package: {
              id: 1, component: 'gui', os: 'windows', arch: 'amd64', form: 'portable',
              version: '1.4.5', channel: 'stable', fileName: 'pkg.zip', size: 123,
              sha256: 'a'.repeat(64), url: 'http://insecure.example/pkg.zip',
              mandatory: false, releasedAt: '2026-11-05T00:00:00Z',
            },
          },
        }
        setTimeout(() => handleUpgradeFrame(CMD_GET_UPGRADE_INFO_RESULT, reqID,
          { CommandA: CMD_GET_UPGRADE_INFO_RESULT, Data: reply }), 0)
        return true
      },
    })

    initUpdateModule({
      root,
      config: memConfig({ 'config.Update.AutoDownload': false }),
      self: () => ({ component: 'gui', version: '1.0.0', os: 'windows', arch: 'amd64', form: 'portable' }),
      emit: () => {},
      requestQuit: () => {},
      log: () => {},
    })

    const r = await checkForUpdate({ manual: true })
    assert.equal(r.status, 'update-available')
    assert.equal(r.remote?.version, '1.4.5')
    assert.equal((r.remote as any).viaController, true)
    assert.equal(r.firstTrust, undefined, '控制器验签后 GUI 不再重复 TOFU')
  } finally {
    resetControllerTransport()
    fs.rmSync(root, { recursive: true, force: true })
  }
})

test('控制器检查：清单有更高版本但形态不匹配 → 报"云端形态 X"与修正指引而非"已是最新"（2026-11-14 报障）', async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-ctrl-check-'))
  try {
    initControllerTransport({
      send: (cmd: string, reqID: string, payload: unknown) => {
        if (cmd === CMD_GET_UPGRADE_CAPABILITY) {
          setTimeout(() => handleUpgradeFrame(CMD_GET_UPGRADE_CAPABILITY_RESULT, reqID,
            { CommandA: CMD_GET_UPGRADE_CAPABILITY_RESULT, Data: { Success: true, Supported: true, Version: '1.4.5' } }), 0)
          return true
        }
        if (cmd !== CMD_GET_UPGRADE_INFO) return false
        const req = payload as GetUpgradeInfoRequest
        // 模拟用户实测场景：云端把 setup.exe 标成了 portable（同平台、其它形态）
        const reply: GetUpgradeInfoReply = {
          Success: true, ServerUrl: 'https://update.example',
          GUI: {
            Component: 'gui', CurrentVersion: req.Self.Version,
            NearMissVersion: '1.4.6', NearMissForm: 'portable',
            Mandatory: false, Cached: false, CacheSize: 0,
            Package: null,
          },
        }
        setTimeout(() => handleUpgradeFrame(CMD_GET_UPGRADE_INFO_RESULT, reqID,
          { CommandA: CMD_GET_UPGRADE_INFO_RESULT, Data: reply }), 0)
        return true
      },
    })

    initUpdateModule({
      root,
      config: memConfig({ 'config.Update.AutoDownload': false }),
      self: () => ({ component: 'gui', version: '1.4.5', os: 'windows', arch: 'amd64', form: 'installer' }),
      emit: () => {},
      requestQuit: () => {},
      log: () => {},
    })

    const r = await checkForUpdate({ manual: true })
    assert.equal(r.status, 'error', '形态不匹配必须报错而不是 no-update/已是最新')
    assert.match(r.message || '', /云端已发布 1\.4\.6（云端形态 portable）/)
    assert.match(r.message || '', /没有匹配本机（windows\/amd64\/installer）/)
    assert.match(r.message || '', /setup\.exe 应为 installer/)
  } finally {
    resetControllerTransport()
    fs.rmSync(root, { recursive: true, force: true })
  }
})
