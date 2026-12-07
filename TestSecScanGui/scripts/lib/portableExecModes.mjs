/**
 * scripts/lib/portableExecModes.mjs —— 免安装 zip 的 Unix 权限位规则（2026-10-09 新增）
 *
 * 背景（实机事故）：Linux 免安装包解压后**三端没有 +x**（GUI 拉不起来，报告"可执行文件缺失"）、
 * 主程序/更新器没有 +x、`chrome-sandbox` 没有 setuid 位（Chromium 直接
 * `FATAL:setuid_sandbox_host.cc … aborts now`）。根因是打包侧 `createZip` 的外部属性恒 0，
 * 解压端无从还原权限 —— 权限位在"打包"这一步就已经丢了，运行期再怎么兜也只是补救。
 *
 * 本模块只做**一件事**：给定 zip 内的相对路径（+ 构建机上的真实 mode），返回该条目应写入的
 * Unix 权限位。抽成纯函数是为了能单测（tests/execPermissions.test.ts）——
 * 权限规则错了不会报错，只会让用户机器上的程序"跑不起来"。
 *
 * 为什么不能全靠 `fs.statSync().mode`：
 *   构建机可能是 Windows（electron-builder 支持交叉打 --linux 包），此时 statSync 恒为 0o666，
 *   照抄会把可执行位一起丢掉。所以**已知可执行文件按名字硬判**，其余才参考真实 mode。
 */

/**
 * GUI 主程序名（契约：`package.json` build.linux.executableName）。
 * 打包机（尤其 Windows）上主程序没有可执行位可参考，只能按名字认。
 */
export const GUI_EXEC_NAME = 'testsecscan'

/** 按**文件名**判定为可执行（0755）的清单：三端 + 更新器 + Chromium 辅助进程 */
export const EXEC_BASENAMES = new Set([
  'TestSecController',       // 控制器（Controller/ 下）
  'TestSecScanClient',       // 扫描节点（ScanNode/ 下）
  'TestSecScanAiAgent',      // AiAgent（AiAgent/ 下）
  'TestSecScanUpdater',      // 独立更新器（Linux 无扩展名）
  'chrome_crashpad_handler', // Chromium 崩溃上报辅助进程
  GUI_EXEC_NAME,
])

/** setuid 辅助程序：Chromium SUID 沙箱要求 `root:root` + `4755`（见 build/linux/testsecscan.sh） */
export const SANDBOX_HELPER = 'chrome-sandbox'
export const SANDBOX_HELPER_MODE = 0o4755

/** Linux 启动器名（随包产物 `build/linux/testsecscan.sh`，映射到解包根） */
export const LINUX_LAUNCHER_NAME = 'testsecscan.sh'

/**
 * Linux 桌面快捷方式名（随包产物 `build/linux/testsecscan.desktop`，映射到解包根）。
 *
 * 必须带可执行位：GNOME/Nautilus 对**没有 +x 的 .desktop 直接拒绝启动**
 * （用户看到的是"双击没反应"）。zip 里写 0755 是唯一能跨解压工具保住它的办法。
 */
export const LINUX_DESKTOP_NAME = 'testsecscan.desktop'

/** 可执行位（属主/组/其他任一）——用于"源文件本身带 x 就保留"的兜底规则 */
export const ANY_EXEC_BITS = 0o111

/**
 * 计算单个 zip 条目的权限位。
 *
 * @param {string} relPath zip 内相对路径（`/` 分隔）
 * @param {number} [srcMode] 构建机上的真实 mode（Windows 上无意义，仅为兜底）
 * @returns {number} 权限位（如 0o755 / 0o4755 / 0o644）
 */
export function modeForEntry(relPath, srcMode) {
  const rel = String(relPath || '').replace(/\\/g, '/')
  const base = rel.split('/').pop() || ''
  const depth = rel.split('/').filter(Boolean).length

  if (base === SANDBOX_HELPER) return SANDBOX_HELPER_MODE
  if (EXEC_BASENAMES.has(base)) return 0o755
  // 启动器 / 桌面项：脚本必须可执行，双击才会生效
  if (/\.(sh|desktop)$/i.test(base)) return 0o755
  // 兜底：根层级文件在构建机本来就带可执行位（Linux/mac 宿主构建时成立）
  if (depth === 1 && typeof srcMode === 'number' && (srcMode & ANY_EXEC_BITS)) return 0o755
  return 0o644
}

/**
 * 为目标平台决定"是否需要写入权限位"。
 * Windows 不需要（NTFS 无 Unix 权限位，写进去反而让部分解压工具显示异常属性）。
 */
export function needsUnixModes(os) {
  return String(os || '').toLowerCase() !== 'windows'
}

/**
 * 给一组相对路径算出 `{ [relPath]: mode }`（zip 打包用）。
 *
 * @param {string[]} relPaths
 * @param {(rel: string) => number|undefined} [statMode] 取构建机真实 mode 的函数（可缺省）
 */
export function modesForEntries(relPaths, statMode) {
  const out = {}
  for (const rel of relPaths) {
    let real
    try {
      real = statMode ? statMode(rel) : undefined
    } catch {
      real = undefined
    }
    out[rel] = modeForEntry(rel, real)
  }
  return out
}

/** 打包后自检：这些路径必须带可执行位（缺了就是"用户机器上跑不起来"） */
export const MUST_BE_EXECUTABLE = [
  GUI_EXEC_NAME,
  'TestSecController',
  'TestSecScanClient',
  'TestSecScanAiAgent',
  'TestSecScanUpdater',
  LINUX_LAUNCHER_NAME,
  LINUX_DESKTOP_NAME,
]

/**
 * 检查算出的权限表是否满足"必须可执行"清单。
 * @param {string[]} relPaths
 * @param {Record<string, number>} modes
 * @returns {string[]} 缺失说明（空数组 = 通过）
 */
export function missingExecutableEntries(relPaths, modes) {
  const byBase = new Map()
  for (const rel of relPaths) {
    const base = String(rel).split('/').pop() || ''
    if (!byBase.has(base)) byBase.set(base, rel)
  }
  const bad = []
  for (const base of MUST_BE_EXECUTABLE) {
    const rel = byBase.get(base)
    if (!rel) continue // 该包里没有这个文件（如未捆绑更新器）：不算错，另有告警
    const mode = modes[rel]
    if (!(mode & ANY_EXEC_BITS)) bad.push(`${rel} (mode=${(mode ?? 0).toString(8)})`)
  }
  return bad
}
