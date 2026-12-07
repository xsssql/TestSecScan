/**
 * eleMain/components/release.ts —— 三端释放 / 修复通道（2026-10-03 新增）
 *
 * 需求（md/打包与分发需求设计.md B2）：GUI 启动时按包内 manifest 对三端做
 * "存在性 + sha256"校验，缺失 / 不符 → 从 resources/components/ 释放或重释放。
 * 一条通道覆盖三种场景：首装释放、用户误删修复、整包升级后的版本对齐。
 *
 * 落点口径（与三端 tcpsec.ResolveRoot 对齐的关键）：spawn 时显式传 `TSS_ROOT=<释放根>`，
 * 强制三端解析到 GUI 释放的目录——不依赖三端自己的探测，两端永远一致：
 *   - 安装根可写（免安装版 / 开发态）：释放根 = 安装根（exe 目录）；
 *   - 安装根不可写（Program Files / macOS .app）：释放根 = <用户配置目录>/TestSecScan，
 *     与 tcpsec/root.go 的 withWritableFallback 同一落点。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑）。
 */
import fs from 'fs'
import os from 'os'
import path from 'path'
import { ensureExecutable } from '../execPermissions'
import type { BundleEntry, BundleManifest } from './manifest'
import { readBundleManifest, verifyBundleEntry } from './manifest'

/** 释放结果（供日志与后续状态展示用；枚举值稳定，渲染层文案走语言包） */
export interface ReleaseResult {
  /** no-bundle=开发态/老包无捆绑；ok=全部就绪；error=清单损坏等硬错误 */
  outcome: 'no-bundle' | 'ok' | 'error'
  /** 本次实际释放（含修复重释放）的组件名 */
  released: string[]
  /** 校验通过无需动作的组件名 */
  upToDate: string[]
  /** 实际使用的释放根（TSS_ROOT 值） */
  releaseRoot: string
  /** 诊断信息（outcome=error 时的原因） */
  message?: string
  /** 清单里的 GUI 包版本（无捆绑时为空） */
  bundleVersion?: string
}

/** 安装根是否可写（与 GUI main.ts 的 __perm_test__、tcpsec dirWritable 同思路） */
export function dirWritable(dir: string): boolean {
  try {
    const probe = path.join(dir, '__tss_wtest__')
    fs.writeFileSync(probe, '')
    fs.unlinkSync(probe)
    return true
  } catch {
    return false
  }
}

/**
 * 取机器级用户配置目录（跨系统，与 Go 的 `os.UserConfigDir()` 同口径）。
 *
 * **为什么不用 Node 的 `os.UserConfigDir`**：Node 的 os 模块没有这个 API
 * （2026-10-04 实测 `typeof require('os').UserConfigDir === 'undefined'`）。写成
 * `os.UserConfigDir ? os.UserConfigDir() : ''` 会静默恒为空串，于是"安装根不可写就释放到
 * 用户配置目录"整条 fallback 失效——装到 Program Files / macOS .app 时三端释放全部失败
 * （supervisor 报 missing）。
 *
 * **为什么不 import `pathRegistry.userConfigDir`**：那个模块是 CommonJS 风格（顶层 `require`），
 * 被本文件（ESM）导入会让纯 Node 单测直接 `ReferenceError: require is not defined`。
 * 本文件必须保持"不 import electron、纯 Node 可跑"（tests/componentsBundle.test.ts）。
 * 两份实现的口径必须一致（win→APPDATA、darwin→Application Support、其它→XDG_CONFIG_HOME）。
 */
function userConfigDir(): string {
  if (process.platform === 'win32') {
    return process.env.APPDATA || path.join(os.homedir(), 'AppData', 'Roaming')
  }
  if (process.platform === 'darwin') {
    return path.join(os.homedir(), 'Library', 'Application Support')
  }
  return process.env.XDG_CONFIG_HOME || path.join(os.homedir(), '.config')
}

/**
 * 解析释放根：安装根可写 → 安装根；否则用户配置目录（<用户配置目录>/TestSecScan）。
 * 返回值同时就是 spawn 三端时传的 TSS_ROOT。
 */
export function resolveReleaseRoot(root: string): string {
  if (dirWritable(root)) return root
  const base = userConfigDir()
  if (base) {
    const fallback = path.join(base, 'TestSecScan')
    try {
      fs.mkdirSync(fallback, { recursive: true })
      if (dirWritable(fallback)) return fallback
    } catch {
      // 落到下面返回原根，由调用方报错
    }
  }
  return root
}

/** 原子拷贝（临时文件 + 改名），避免半截文件被当成"已释放"。 */
function atomicCopy(src: string, dst: string): void {
  fs.mkdirSync(path.dirname(dst), { recursive: true })
  const tmp = dst + '.releasing'
  fs.copyFileSync(src, tmp)
  fs.renameSync(tmp, dst)
}

/** 写释放标记（信息性：排障时看得到"这个根是谁在什么时候铺的"）。 */
function writeMarker(root: string, releaseRoot: string, m: BundleManifest, released: string[]): void {
  try {
    const markerDir = path.join(releaseRoot, 'GuiConfig')
    fs.mkdirSync(markerDir, { recursive: true })
    fs.writeFileSync(
      path.join(markerDir, 'components-released.json'),
      JSON.stringify({ guiVersion: m.guiVersion, released, at: new Date().toISOString() }, null, 2),
      'utf-8',
    )
  } catch {
    // 标记写不进去不影响功能（信息性）
  }
}

/** 罕见：同 entry.dir 的条目可能出现一次以上（契约上不该发生，防御性收集） */
function entriesByManifest(m: BundleManifest): BundleEntry[] {
  const seen = new Set<string>()
  return m.components.filter((e) => {
    if (seen.has(e.name)) return false
    seen.add(e.name)
    return true
  })
}

/**
 * 确保三端就位。任何一条释放失败都算 outcome=error（守护层会以 missing 分类呈现，
 * 不阻断 GUI 自身启动）。
 */
export async function ensureComponentsReleased(root: string, bundleDir: string): Promise<ReleaseResult> {
  const releaseRoot = resolveReleaseRoot(root)
  const base: ReleaseResult = { outcome: 'ok', released: [], upToDate: [], releaseRoot }

  let m: BundleManifest
  try {
    m = readBundleManifest(bundleDir)
  } catch (e: any) {
    return { ...base, outcome: 'no-bundle', message: e && e.message }
  }
  base.bundleVersion = m.guiVersion

  for (const entry of entriesByManifest(m)) {
    const v = await verifyBundleEntry(releaseRoot, entry)
    if (v.ok) {
      base.upToDate.push(entry.name)
      // ★ 哈希一致 **也要** 补可执行位（2026-10-09 实机事故）：此分支原先完全不动权限，
      //   而 Linux/macOS 免安装包经 zip 解压后 +x 恰好是丢的 ⇒ 文件"看着在、哈希也对"，
      //   但 spawn 时 EACCES ⇒ 守护报 missing ⇒ 用户看到"三端可执行文件缺失"。
      ensureExecutable(v.targetPath)
      continue
    }
    const src = path.join(bundleDir, entry.file.replace(/\//g, path.sep))
    try {
      atomicCopy(src, v.targetPath)
      // unix 下 extraResources/zip 保留的权限未必可执行，显式补 0755（幂等）
      ensureExecutable(v.targetPath)
      base.released.push(entry.name)
    } catch (e: any) {
      return {
        ...base,
        outcome: 'error',
        message: `释放 ${entry.name} 失败(${v.reason}): ${e && e.message}`,
      }
    }
  }
  writeMarker(root, releaseRoot, m, base.released)
  return base
}
