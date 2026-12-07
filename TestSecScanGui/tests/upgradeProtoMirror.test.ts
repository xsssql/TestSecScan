/**
 * upgradeProtoMirror.test.ts —— 控制器中介式升级协议：Go ↔ TS 镜像护栏（2026-11-05）
 *
 * 权威定义：TestSecTcpSec/upgradeproto/types.go。
 * 命令名/字段名/状态枚举对不上不会编译报错，只会在运行时表现为“点了没反应/一直等回执”，
 * 所以在源码层逐字断言。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const goTypes = readFileSync(p('../../TestSecTcpSec/upgradeproto/types.go'), 'utf8')
const tsTypes = readFileSync(p('../electron/eleMain/upgradeproto.ts'), 'utf8')

const commands = [
  'GetUpgradeCapability', 'GetUpgradeCapabilityResult',
  'GetUpgradeInfo', 'GetUpgradeInfoResult',
  'StartUpgradeBatch', 'StartUpgradeBatchResult',
  'GetUpgradeBatchStatus', 'GetUpgradeBatchStatusResult',
  'GetUpgradePackageChunk', 'GetUpgradePackageChunkResult',
  'UpgradeApplyGui', 'UpgradeControllerRestart', 'UpgradeBatchFailed', 'UpgradeGuiSelfPushDone',
]

test('升级命令名在 Go/TS 两侧逐字一致', () => {
  for (const c of commands) {
    assert.ok(goTypes.includes(`"${c}"`), `Go 侧缺少命令 ${c}`)
    assert.ok(tsTypes.includes(`'${c}'`), `TS 侧缺少命令 ${c}`)
  }
})

test('组件/形态/批次/目标状态枚举两侧一致', () => {
  const tokens = [
    'gui', 'controller', 'scanner', 'aiagent',
    'installer', 'portable', 'binary',
    'preparing', 'downloading', 'pushing', 'restarting-nodes', 'waiting-gui',
    'restarting-controller', 'done', 'failed',
    'pending', 'downloaded', 'pushed', 'restarting', 'verifying', 'skipped-offline',
  ]
  for (const t of tokens) {
    assert.ok(goTypes.includes(`"${t}"`) || goTypes.includes(`\`${t}\``), `Go 侧缺少枚举 ${t}`)
    assert.ok(tsTypes.includes(`'${t}'`), `TS 侧缺少枚举 ${t}`)
  }
})

test('关键结构体字段在两侧都存在（分片回执 / 批次快照 / 组件信息）', () => {
  const chunkFields = ['Success', 'Error', 'Component', 'Version', 'OS', 'Arch', 'Form', 'SHA256', 'Offset', 'Total', 'Base64', 'Last']
  for (const f of chunkFields) {
    assert.ok(new RegExp(`\\b${f}\\b`).test(goTypes), `Go 分片回执缺少字段 ${f}`)
    assert.ok(new RegExp(`\\b${f}\\??:`).test(tsTypes), `TS 分片回执缺少字段 ${f}`)
  }
  const batchFields = ['ID', 'Mode', 'Channel', 'State', 'Error', 'StartedAt', 'UpdatedAt', 'Targets']
  for (const f of batchFields) {
    assert.ok(new RegExp(`\\b${f}\\b`).test(goTypes), `Go 批次快照缺少字段 ${f}`)
    assert.ok(new RegExp(`\\b${f}\\??:`).test(tsTypes), `TS 批次快照缺少字段 ${f}`)
  }
  // ComponentInfo（GetUpgradeInfo 回包）：LatestForm 是 2026-11-14 新增的近失配诊断字段
  const componentInfoFields = ['Component', 'CurrentVersion', 'LatestVersion', 'NearMissVersion', 'NearMissForm', 'Mandatory', 'Package', 'Cached', 'CacheSize']
  for (const f of componentInfoFields) {
    assert.ok(new RegExp(`\\b${f}\\b`).test(goTypes), `Go ComponentInfo 缺少字段 ${f}`)
    assert.ok(new RegExp(`\\b${f}\\??:`).test(tsTypes), `TS UpgradeComponentInfo 缺少字段 ${f}`)
  }
})

test('控制器批量状态 / 目标状态必须能被 TS 消费', () => {
  // 只做“存在性”断言：避免把状态机实现写死在测试里
  const pairs: Array<[string, string]> = [
    ['BatchSnapshot', 'UpgradeBatchSnapshot'],
    ['Target', 'UpgradeTarget'],
    ['GetUpgradeInfoReply', 'GetUpgradeInfoReply'],
    ['StartUpgradeBatchReply', 'StartUpgradeBatchReply'],
    ['GetUpgradePackageChunkRequest', 'GetUpgradePackageChunkRequest'],
  ]
  for (const [goKey, tsKey] of pairs) {
    assert.ok(goTypes.includes(`type ${goKey} struct`), `Go 缺少 ${goKey}`)
    assert.ok(tsTypes.includes(`interface ${tsKey}`), `TS 缺少 ${tsKey}`)
  }
})
