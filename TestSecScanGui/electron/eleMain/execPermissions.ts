/**
 * eleMain/execPermissions.ts —— Unix 可执行位自愈 + Linux 沙箱预检 + 桌面项安装（2026-10-09 新增）
 *
 * 由来（用户实机报障）：
 *   ```
 *   $ ./testsecscan
 *   FATAL:setuid_sandbox_host.cc(157)] The SUID sandbox helper binary was found, but is not
 *   configured correctly. … make sure that …/chrome-sandbox is owned by root and has mode 4755.
 *   $ chmod 4755 chrome-sandbox      # ✗ 没用：属主仍不是 root
 *   ```
 *   外加"Linux/mac 上三端没有 +x ⇒ GUI 拉不起来（报告可执行文件缺失）"。
 *
 * 三件事、三种可行性（**必须分清**，否则会给出做不到的承诺）：
 *
 * | 事项 | 能否自动做 | 依据 |
 * |---|---|---|
 * | 三端 / 更新器 / 启动脚本 补 `+x` | ✅ 能 | 自己的文件，`chmod` 不需要 root |
 * | `chrome-sandbox` 设成 `root:root` + `4755` | ⚠️ 只有以 root 运行时能（此时顺带修） | `chown` 到 root **必须 root**；普通用户 `chmod 4755` 等于没修（实机已验证） |
 * | 普通用户下的沙箱问题 | ❌ 本进程内无解 | Chromium 的 SUID 沙箱检查发生在**解析出 JS 之前**（实机日志里连 `console.log` 都没有）⇒ 只能靠**启动器**传 `--no-sandbox`，或一次性 `sudo chown/chmod` |
 *
 * 所以就三件事各归其位：
 *   ① 本模块在运行期把能修的修掉（`+x`；root 时的 chrome-sandbox）；
 *   ② 修不了的**写清楚一行 sudo 命令**（用户复制即用，不用去猜）；
 *   ③ "根本起不来"那个场景交给随包启动器 `build/linux/testsecscan.sh`（它能在 JS 之前生效）。
 *
 * 顺带把 `.desktop` 装进 `~/.local/share/applications/`（用户级、不需要 root）——
 * 这是"双击就能打开"唯一**不需要 root** 的实现方式：免安装包解压到桌面后，
 * 文件管理器默认不认识它（没有 +x、没有可信桌面项）。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑，与 release.ts / supervisor.ts /
 * bootArgs.ts 同约定）；日志由调用方以回调注入。
 */
import fs from 'fs'
import os from 'os'
import path from 'path'
import type { ComponentName } from './components/supervisor'

/** 三端可执行文件相对释放根的路径（与 supervisor.ts 的 dirOf/COMPONENT_EXE_BASE 同一布局契约） */
export const COMPONENT_EXE_REL: Record<ComponentName, string> = {
  controller: 'Controller/TestSecController',
  scanner: 'ScanNode/TestSecScanClient',
  aiagent: 'AiAgent/TestSecScanAiAgent',
}

/** 独立更新器名（Linux 无扩展名；与 scripts/pack-portable.mjs 的 --updater-name 一致） */
export const UPDATER_NAME_LINUX = 'TestSecScanUpdater'
/** Linux 启动器名（随包产物 build/linux/testsecscan.sh，映射到解包根） */
export const LAUNCHER_NAME = 'testsecscan.sh'
/**
 * Linux 桌面快捷方式名（随包产物 build/linux/testsecscan.desktop，映射到解包根）。
 * 运行期也给它补一次 +x：GNOME 对**没有可执行位**的 .desktop 直接拒绝启动
 * （用户看到"双击没反应"）。zip 里已带 0755，这里是"用户直接跑主程序、没走启动器"时的兜底。
 */
export const DESKTOP_NAME = 'testsecscan.desktop'
/** 图标名（随包产物，映射到解包根） */
export const ICON_NAME = 'testsecscan.png'
/** Chromium SUID 辅助程序 */
export const SANDBOX_HELPER = 'chrome-sandbox'

export type LogFn = (level: 'info' | 'error', msg: string) => void

/** 是否缺"属主可执行位"。Windows 无此概念 ⇒ 恒 false（调用方据此跳过） */
export function needsExecBit(mode: number, platform: string = process.platform): boolean {
  if (platform === 'win32') return false
  return (mode & 0o100) === 0
}

export type ExecFixResult = 'fixed' | 'already' | 'missing' | 'failed' | 'skipped'

/**
 * 确保单个文件可执行（幂等、尽力而为）。**不存在的文件返回 missing 而不是报错** ——
 * 开发态 / 未捆绑三端的包本来就没有这些文件。
 */
export function ensureExecutable(
  file: string,
  opts: { platform?: string; mode?: number } = {},
): ExecFixResult {
  const platform = opts.platform ?? process.platform
  if (platform === 'win32') return 'skipped'
  let mode = opts.mode
  if (mode === undefined) {
    try {
      mode = fs.statSync(file).mode
    } catch {
      return 'missing'
    }
  }
  if (!needsExecBit(mode as number, platform)) return 'already'
  try {
    // 保留原有 rwx 组合，补上三个 x 位（0644 → 0755 这类常规情况）
    fs.chmodSync(file, ((mode as number) & 0o777) | 0o111)
    return 'fixed'
  } catch {
    return 'failed'
  }
}

// ───────────────────────── Linux 沙箱预检 ─────────────────────────

/** `chrome-sandbox` 的 SUID 状态（枚举值稳定，日志文案在调用方） */
export type SandboxState =
  | 'ok'              // root:root + 4755（可正常使用 SUID 沙箱）
  | 'not-root-owned'  // 有 setuid 位但属主不是 root（普通用户 chmod 4755 的典型结果）
  | 'not-setuid'      // 属主是 root 但没 setuid 位
  | 'missing'         // 文件不存在（--no-sandbox 场景或非 Chromium 布局）

/** 纯判定：由 stat 结果得出沙箱状态 */
export function sandboxStateFromStat(st: { uid: number; mode: number } | null): SandboxState {
  if (!st) return 'missing'
  if (st.uid !== 0) return 'not-root-owned'
  if ((st.mode & 0o4000) === 0) return 'not-setuid'
  return 'ok'
}

/** 读 chrome-sandbox 的状态（失败=missing） */
export function readSandboxState(sandboxPath: string): SandboxState {
  try {
    const st = fs.statSync(sandboxPath)
    return sandboxStateFromStat({ uid: st.uid, mode: st.mode })
  } catch {
    return 'missing'
  }
}

/** 一次性修复命令（用户复制即用；两条都要，因为属主与权限位缺一不可） */
export function sandboxFixCommand(sandboxPath: string): string {
  const q = `'${sandboxPath.replace(/'/g, `'\\''`)}'`
  return `sudo chown root:root ${q} && sudo chmod 4755 ${q}`
}

// ───────────────────────── 桌面项（双击可用，无需 root） ─────────────────────────

/** .desktop 的 Exec 值：路径含空格/引号时必须整体加双引号并转义 */
export function desktopExecQuote(p: string): string {
  return `"${String(p).replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/`/g, '\\`').replace(/\$/g, '\\$')}"`
}

export interface DesktopEntryOptions {
  name: string
  /** 要执行的目标（优先启动器：它会在 JS 之前处理 +x 与沙箱降级） */
  execPath: string
  /** 附加参数（如沙箱不可用且没有启动器时的 `--no-sandbox`） */
  args?: string[]
  iconPath?: string
  comment?: string
}

/**
 * 生成 .desktop 内容（纯函数，便于断言）。
 *
 * 刻意**不写 `%U`/`%f` 字段码**：本程序不接受"用本程序打开某文件"的语义，
 * 写了字段码后桌面环境会把路径/URL 当作参数传给 Electron（可能被当成待打开的文件而报错）。
 */
export function desktopEntry(o: DesktopEntryOptions): string {
  const exec = [desktopExecQuote(o.execPath), ...(o.args || []).map((a) => String(a))].join(' ')
  const lines = [
    '[Desktop Entry]',
    'Type=Application',
    'Version=1.0',
    `Name=${o.name}`,
  ]
  if (o.comment) lines.push(`Comment=${o.comment}`)
  lines.push(`Exec=${exec}`)
  if (o.iconPath) lines.push(`Icon=${o.iconPath}`)
  lines.push('Terminal=false', 'Categories=Network;Security;', 'StartupNotify=true')
  return lines.join('\n') + '\n'
}

/**
 * 安装/更新用户级桌面项，返回 'installed' | 'unchanged' | 'skipped' | 'failed'。
 * 内容一致就不写盘（避免每次启动都动文件、触发桌面环境的变动通知）。
 */
export function installDesktopEntry(o: {
  fileName: string
  content: string
  home?: string
  platform?: string
}): 'installed' | 'unchanged' | 'skipped' | 'failed' {
  const platform = o.platform ?? process.platform
  if (platform !== 'linux') return 'skipped'
  const home = o.home || os.homedir()
  if (!home) return 'skipped'
  const dir = path.join(home, '.local', 'share', 'applications')
  const file = path.join(dir, o.fileName)
  try {
    if (fs.existsSync(file) && fs.readFileSync(file, 'utf-8') === o.content) return 'unchanged'
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(file, o.content, { mode: 0o644 })
    return 'installed'
  } catch {
    return 'failed'
  }
}

/** 桌面项文件名（同一程序固定同名 ⇒ 移动安装目录时自动覆盖，不留陈旧项） */
export function desktopFileName(appName: string): string {
  return `${String(appName || 'testsecscan').toLowerCase().replace(/[^a-z0-9._-]+/g, '-')}.desktop`
}

// ───────────────────────── 运行期自愈入口 ─────────────────────────

export interface UnixFixOptions {
  /** 释放根（三端所在目录；release.ts 的 resolveReleaseRoot 结果） */
  releaseRoot: string
  /** GUI 主程序路径（process.execPath） */
  guiExePath: string
  /** 打包态才安装桌面项（开发态 execPath 是 node_modules 里的 electron，装进去是错的） */
  packaged: boolean
  /** 应用名（app.getName()） */
  appName: string
  platform?: string
  home?: string
  log?: LogFn
  /** 是否以 root 运行（默认读 process.getuid，Windows 上视作 false） */
  isRoot?: boolean
}

export interface UnixFixReport {
  exec: Array<{ file: string; result: ExecFixResult }>
  sandbox: SandboxState | 'skipped'
  desktop: 'installed' | 'unchanged' | 'skipped' | 'failed'
}

/**
 * 启动期自愈（在**拉起三端之前**调用；幂等、尽力而为、绝不抛）。
 *
 * 顺序有意义：先把启动脚本与三端补成可执行，再判沙箱（沙箱结论要写进日志与桌面项）。
 */
export function applyUnixRuntimeFixes(opts: UnixFixOptions): UnixFixReport {
  const platform = opts.platform ?? process.platform
  const log: LogFn = opts.log || (() => {})
  const report: UnixFixReport = { exec: [], sandbox: 'skipped', desktop: 'skipped' }
  if (platform === 'win32') return report

  const logResult = (file: string, result: ExecFixResult): void => {
    report.exec.push({ file, result })
    if (result === 'fixed') log('info', `已补可执行位：${file}`)
    else if (result === 'failed') log('error', `补可执行位失败（无权限？）：${file} —— 请手动 chmod +x`)
  }

  // ① 三端 + 更新器 + 启动脚本（三端即使 release 判定"哈希一致"也要补 —— 解压链路会丢 +x）
  const exeDir = path.dirname(opts.guiExePath)
  const targets = [
    ...Object.values(COMPONENT_EXE_REL).map((rel) => path.join(opts.releaseRoot, ...rel.split('/'))),
    path.join(exeDir, UPDATER_NAME_LINUX),
  ]
  if (platform === 'linux') {
    targets.push(path.join(exeDir, LAUNCHER_NAME))
    // 随包桌面快捷方式也要 +x（GNOME 没 +x 就不让启动）；信任标记由启动器/安装模式设置
    targets.push(path.join(exeDir, DESKTOP_NAME))
  }
  for (const t of targets) logResult(t, ensureExecutable(t, { platform }))

  // ② chrome-sandbox（仅 Linux；macOS 不用 SUID 辅助程序）
  const sandboxPath = path.join(exeDir, SANDBOX_HELPER)
  if (platform === 'linux') {
    let state = readSandboxState(sandboxPath)
    const isRoot = opts.isRoot ?? (typeof process.getuid === 'function' && process.getuid() === 0)
    if (state !== 'ok' && state !== 'missing' && isRoot) {
      // 以 root 运行：顺手修好（这是唯一能真正修 SUID 的场景）
      try {
        fs.chownSync(sandboxPath, 0, 0)
        fs.chmodSync(sandboxPath, 0o4755)
        state = readSandboxState(sandboxPath)
        log('info', `已修复 chrome-sandbox 属主/权限（root:root 4755）：${sandboxPath}`)
      } catch (e: any) {
        log('error', `修复 chrome-sandbox 失败：${e && e.message}`)
      }
    }
    report.sandbox = state
    if (state === 'not-root-owned' || state === 'not-setuid') {
      // 普通用户 **不可能** 修好：chown 到 root 需要 root；只 chmod 4755 属主仍非 root（实机已验证无效）。
      // 措辞注意（2026-10-20）：这是**已知且已处理**的状态，不是故障 —— 用户曾把这类日志当报错来报修，
      // 所以先说清"功能不受影响"，再给"只输一次密码"的显式修复入口（与启动器 --fix-sandbox 同一口径）。
      log('error', `chrome-sandbox 未按 SUID 沙箱要求配置（${state}）：本次以 --no-sandbox 运行（Chromium 沙箱关闭，功能不受影响）。` +
        `要保留沙箱就执行一次 ${LAUNCHER_NAME} --fix-sandbox（只输一次管理员密码）；` +
        `或手动：${sandboxFixCommand(sandboxPath)}`)
    } else if (state === 'missing') {
      // 缺 helper 同样会让 Chromium 起不来（报 "No usable sandbox!"），不是"没有更省事"
      log('error', `未找到 ${SANDBOX_HELPER}（${sandboxPath}）：Chromium 沙箱不可用。` +
        `核对该目录是否解压完整，或用启动器 ${LAUNCHER_NAME} 以 --no-sandbox 启动`)
    }
  }

  // ③ 用户级桌面项（双击/应用菜单可打开；不需要 root）
  if (platform === 'linux' && opts.packaged) {
    const launcher = path.join(exeDir, LAUNCHER_NAME)
    const hasLauncher = fs.existsSync(launcher)
    const icon = path.join(exeDir, ICON_NAME)
    // 沙箱不可用（含 chrome-sandbox 缺失）时也要带上 --no-sandbox：缺 helper 同样会让 Chromium 起不来
    const sandboxBad = report.sandbox !== 'ok' && report.sandbox !== 'skipped'
    const args = !hasLauncher && sandboxBad ? ['--no-sandbox'] : []
    const content = desktopEntry({
      name: opts.appName,
      execPath: hasLauncher ? launcher : opts.guiExePath,
      args,
      iconPath: fs.existsSync(icon) ? icon : undefined,
      comment: 'TestSecScan GUI',
    })
    report.desktop = installDesktopEntry({
      fileName: desktopFileName(opts.appName),
      content,
      home: opts.home,
      platform,
    })
    if (report.desktop === 'installed') log('info', '已安装/更新桌面项（应用菜单可搜索启动）')
    else if (report.desktop === 'failed') log('error', '安装桌面项失败（不影响主程序使用）')
  }
  return report
}
