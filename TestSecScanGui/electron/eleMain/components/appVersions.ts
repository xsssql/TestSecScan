/**
 * eleMain/components/appVersions.ts —— 四端版本号的**运行期取值**（2026-10-12 新增）
 *
 * ── 为什么要这个模块（真实问题）──────────────────────────────────────────
 * `TestSecBuild --version 1.4.0` 构建时，版本号其实**已经**被注入到三处：
 *   ① 三端 Go 二进制：`-ldflags -X` 命中 `common.ProductVersion` / `scanFun.NodeVersion` /
 *      `confType.Version`（均为 `var`，实机验证二进制里确实含 1.4.0）；
 *   ② GUI 自身：electron-builder `-c.extraMetadata.version` ⇒ 打包后 `app.getVersion()` = 1.4.0；
 *   ③ 包内 `resources/components/manifest.json`：每个组件条目的 `version`（TestSecBuild 写入）。
 * 但「关于」弹窗 / 启动画面 / 合规页显示的版本号来自渲染层
 * `src/components/js/utils/appVersions.ts` 里**硬编码的 1.0.0 表**
 * ⇒ 用 `--version 1.4.0` 出包后界面仍然显示 1.0.0（用户 2026-10-12 反馈）。
 *
 * ── 方案选择：运行期取值 > 构建脚本改写源码 ──────────────────────────────
 * 构建脚本"改源码版本号"需要「构建前改写 → 构建 → 还原」三段，任何一步失败都会留下脏工作区，
 * 并发构建互相踩，而且"源码里的版本"与"产物里的版本"依然是两个可能不一致的副本。
 * 运行期取值零改写、天然与产物一致，且**与自动升级判断用的是同一个值**（`app.getVersion()`），
 * 不会出现"界面说已最新、升级服务说该升"。
 *
 * ── 取值口径 ─────────────────────────────────────────────────────────────
 *   · GUI 版本  = 调用方传入的 `app.getVersion()`（升级链路也用它，唯一口径）；
 *   · 三端版本  = 包内清单 `components/manifest.json` 的 `version`；
 *   · 清单缺失（开发态 / 老包 / 手工替换组件）⇒ 四端统一回落 GUI 版本，`source='app'`。
 *     正常出包时 TestSecBuild 把**同一个 VERSION** 注入四端，四者恒等。
 *
 * ★ 本文件不得 import electron：保持纯 Node 可测（同 manifest.ts 的既有约定，
 *   `tests/appVersionsRuntime.test.ts` 用 `node --experimental-strip-types` 直接跑）。
 */
import { readBundleManifest } from './manifest'

/** 界面展示所需的四端版本号 */
export interface AppVersionsPayload {
  gui: string
  controller: string
  scanner: string
  aiagent: string
  /** 版本来源：bundle = 读到了包内清单；app = 无清单（开发态/老包），四端回落 GUI 版本 */
  source: 'bundle' | 'app'
}

/** 组件名 → 载荷字段（服务端口径组件名，见 TestSecBuild/matrix.go 的 Comp* 常量） */
const COMPONENT_FIELD: Record<string, 'controller' | 'scanner' | 'aiagent'> = {
  controller: 'controller',
  scanner: 'scanner',
  aiagent: 'aiagent',
}

/**
 * 组装四端版本载荷。
 * @param guiVersion GUI 自身版本（主进程传 `app.getVersion()`）
 * @param bundleDir  包内 `components/` 目录；null / 不存在 / 清单不合法都会回落
 */
export function buildAppVersions(guiVersion: string, bundleDir: string | null): AppVersionsPayload {
  const gui = String(guiVersion || '').trim()
  const out: AppVersionsPayload = {
    gui,
    controller: gui,
    scanner: gui,
    aiagent: gui,
    source: 'app',
  }
  if (!bundleDir) return out
  let manifest
  try {
    manifest = readBundleManifest(bundleDir)
  } catch {
    // 清单缺失/不合法：开发态与"手工替换过组件"的老包都会走到这里，静默回落即可
    return out
  }
  for (const entry of manifest.components || []) {
    const field = COMPONENT_FIELD[String(entry.name || '').toLowerCase()]
    if (!field) continue
    const v = String(entry.version || '').trim()
    if (v) out[field] = v
  }
  out.source = 'bundle'
  return out
}
