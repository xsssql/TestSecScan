/**
 * eleMain/components/manifest.ts —— 包内三端捆绑清单（2026-10-03 新增）
 *
 * 契约与 `TestSecBuild/manifest.go`（schema v1）**互为镜像**：任何一侧改动必须同步另一侧
 * （协议镜像原则，同 TcpSec 协议结构体、平台别名表的既有做法）。构建器把三端二进制与
 * manifest.json 打进 GUI 产物 `resources/components/`；本模块负责读取与校验。
 *
 * 本文件**不得 import electron**：单测（tests/componentsBundle.test.ts）用
 * `node --experimental-strip-types` 直接跑，必须在纯 Node 下可用。
 */
import fs from 'fs'
import path from 'path'
import crypto from 'crypto'

/** 单个捆绑组件条目（与 TestSecBuild/bundleEntry 字段一一对应） */
export interface BundleEntry {
  /** 服务端口径组件名（controller / scanner / aiagent） */
  name: string
  /** 释放目标目录名（Controller / ScanNode / AiAgent，布局契约见 md/打包与路径方案.md 第四节） */
  dir: string
  /** 包内相对 components/ 的文件路径（/ 分隔） */
  file: string
  /** 构建版本（与 GUI 包版本一致） */
  version: string
  /** sha256 hex 小写 */
  sha256: string
  /** 字节数 */
  size: number
}

/** 包内清单（与 TestSecBuild/bundleManifest 一一对应） */
export interface BundleManifest {
  schema: number
  guiVersion: string
  goos: string
  goarch: string
  components: BundleEntry[]
}

export const BUNDLE_SCHEMA_V1 = 1
/** extraResources 的落点目录名（package.json build.extraResources: components-stage → components） */
export const BUNDLE_DIR_NAME = 'components'
/** 清单文件名（相对 BUNDLE_DIR_NAME） */
export const BUNDLE_MANIFEST_REL = 'manifest.json'

/** 计算文件 sha256（hex 小写；与 TestSecBuild 侧口径一致） */
export function sha256File(file: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const h = crypto.createHash('sha256')
    const rs = fs.createReadStream(file)
    rs.on('data', (c: Buffer) => h.update(c))
    rs.on('error', reject)
    rs.on('end', () => resolve(h.digest('hex')))
  })
}

/**
 * 读取并校验包内清单。文件缺失 / schema 不支持 / 条目字段不完整都会抛错，
 * 调用方（release.ts）捕获后按"无捆绑包"降级——开发态与老包没有 components/。
 */
export function readBundleManifest(bundleDir: string): BundleManifest {
  const file = path.join(bundleDir, BUNDLE_MANIFEST_REL)
  let raw: string
  try {
    raw = fs.readFileSync(file, 'utf-8')
  } catch {
    throw new Error(`manifest 不存在: ${file}`)
  }
  let m: BundleManifest
  try {
    m = JSON.parse(raw)
  } catch (e: any) {
    throw new Error(`manifest 不是合法 JSON: ${e && e.message}`)
  }
  if (m.schema !== BUNDLE_SCHEMA_V1) {
    throw new Error(`manifest schema=${m.schema} 不被支持（期望 ${BUNDLE_SCHEMA_V1}）`)
  }
  if (!Array.isArray(m.components) || m.components.length === 0) {
    throw new Error('manifest 没有任何组件条目')
  }
  for (const e of m.components) {
    if (!e.name || !e.dir || !e.file || !e.version || typeof e.sha256 !== 'string' || e.sha256.length !== 64) {
      throw new Error(`manifest 条目字段不完整: ${JSON.stringify(e)}`)
    }
  }
  return m
}

/** 单条目校验结果 */
export interface EntryVerifyResult {
  ok: boolean
  /** 释放目标绝对路径 */
  targetPath: string
  /** 不 ok 时的原因：missing / hash-mismatch */
  reason?: 'missing' | 'hash-mismatch'
}

/** 校验单个条目（只读，不写盘；释放动作在 release.ts） */
export async function verifyBundleEntry(root: string, entry: BundleEntry): Promise<EntryVerifyResult> {
  const targetPath = path.join(root, entry.dir, path.basename(entry.file.replace(/\//g, path.sep)))
  let st: fs.Stats
  try {
    st = fs.statSync(targetPath)
  } catch {
    return { ok: false, targetPath, reason: 'missing' }
  }
  if (entry.size > 0 && st.size !== entry.size) {
    return { ok: false, targetPath, reason: 'hash-mismatch' }
  }
  const got = await sha256File(targetPath)
  if (got.toLowerCase() !== entry.sha256.toLowerCase()) {
    return { ok: false, targetPath, reason: 'hash-mismatch' }
  }
  return { ok: true, targetPath }
}
