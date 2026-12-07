/**
 * eleMain/update/safeFs.ts —— 升级模块专用的 fs（绕过 Electron 的 ASAR 路径拦截）
 *
 * ## 为什么需要它（2026-11-05 实机联调事故）
 * Electron 主进程给 `fs` 打了补丁：任何以 `.asar` 结尾的路径都会被当作 **ASAR 归档**解析。
 * 升级包解压/暂存目录里必然有 `resources/app.asar`，于是：
 *
 *     fs.createWriteStream('<root>/.update/staging/resources/app.asar')
 *     → Error: Invalid package <...>/resources/app.asar
 *
 * 普通 Node（单测）没有这层补丁，所以单测全绿、真实 GUI 一点「立即升级」就失败。
 * Electron 内置 `original-fs` 模块提供**未打补丁**的原生 fs，写/删 staging 里的
 * app.asar 必须用它。
 *
 * ## 为什么不在写之前临时 `process.noAsar = true`
 * 那是进程级全局开关，而 GUI 正在运行（主进程随时可能 require/读真实 app.asar），
 * 并发窗口里把 noAsar 打开会让其它模块的 asar 读取直接失败。用 original-fs 是**按句柄**
 * 的隔离，不影响任何其它调用。
 *
 * ## 纯 Node 单测
 * `process.versions.electron` 为空 → 直接回落原生 `fs`，行为与以前完全一致。
 */

import nodeFs from 'fs'
import { createRequire } from 'module'

let impl: typeof nodeFs = nodeFs

try {
  if (process.versions && (process.versions as any).electron) {
    // createRequire：避免打包器把 original-fs（Electron 运行时内置，不在 node_modules）
    // 当成普通依赖去静态解析/报错。此前用 eval('require')，rolldown 构建会对直接 eval
    // 报安全警告；createRequire 语义等价（拿到模块级 require），original-fs 是
    // Electron 内置模块名，从任意路径解析都命中内置，运行时行为与原先一致。
    const req = createRequire(process.cwd() + '/') as NodeRequire
    impl = req('original-fs') as typeof nodeFs
  }
} catch {
  // 取不到 original-fs 时保持原生 fs（至少单测/非 Electron 环境可用）
}

export default impl
