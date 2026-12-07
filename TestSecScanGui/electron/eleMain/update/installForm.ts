/**
 * eleMain/update/installForm.ts —— 识别「安装版」还是「免安装版」
 *
 * 两者的升级路径完全不同（见 md/自动升级方案.md 6.5 / 6.6）：
 *   - 安装版（NSIS）：下载 setup.exe → 静默安装 → 安装器负责替换并重启；
 *   - 免安装版（zip）：把固定名 zip 落到安装根目录 → 由独立更新器改名替换。
 * 所以每次检查更新前都必须先知道自己是哪种形态。
 *
 * 三级判定（优先级由高到低）：
 *   1. `<root>/GuiConfig/install.json` 的 `form` 字段 —— 打包时写入，最明确；
 *   2. 同目录存在 `Uninstall TestSecScan.exe` —— electron-builder NSIS 的固定产物名，
 *      存在即可判定为安装版；
 *   3. 默认按 **免安装版** 处理。
 *
 * 为什么默认免安装版而不是报错：免安装版的升级路径更"自足"（不依赖安装器语义），
 * 在判定不确定时选它更安全；而真实安装版一定会在第 2 级命中。
 */
import fs from 'fs'
import path from 'path'

/** GUI 的安装形态 */
export type InstallForm = 'installer' | 'portable'

/** 打包时写入的形态标记文件（相对安装根） */
export const INSTALL_INFO_REL = path.join('GuiConfig', 'install.json')

/** electron-builder NSIS 卸载器文件名前缀（实际为 `Uninstall <productName>.exe`） */
const UNINSTALL_PREFIX = 'Uninstall '
const UNINSTALL_SUFFIX = '.exe'

export interface InstallInfo {
  form: InstallForm
  version?: string
  os?: string
  arch?: string
  builtAt?: string
  /** 随包分发的独立更新器可执行文件名（默认 TestSecScanUpdater.exe） */
  updater?: string
  /** 判定依据，便于排障 */
  source: 'install.json' | 'uninstaller' | 'default'
}

/**
 * 默认更新器文件名。
 * Linux/macOS 的 Go 产物没有 `.exe` 后缀（2026-11-05）：此前恒用 Windows 名字，
 * 老包缺 `GuiConfig/install.json` 时会去根目录找 `TestSecScanUpdater.exe`，
 * 于是面板显示「缺少更新器」、点升级报「未找到独立更新器」。
 */
export const DEFAULT_UPDATER_NAME = process.platform === 'win32'
  ? 'TestSecScanUpdater.exe'
  : 'TestSecScanUpdater'

/**
 * 读取安装形态。
 * @param root 安装根目录（GUI 的 dirRoot）
 */
export function detectInstallForm(root: string): InstallInfo {
  // ① 打包时写入的标记
  try {
    const raw = fs.readFileSync(path.join(root, INSTALL_INFO_REL), 'utf-8')
    const parsed = JSON.parse(raw)
    const form = parsed?.form === 'installer' ? 'installer' : 'portable'
    return {
      form,
      version: typeof parsed?.version === 'string' ? parsed.version : undefined,
      os: typeof parsed?.os === 'string' ? parsed.os : undefined,
      arch: typeof parsed?.arch === 'string' ? parsed.arch : undefined,
      builtAt: typeof parsed?.builtAt === 'string' ? parsed.builtAt : undefined,
      updater: typeof parsed?.updater === 'string' && parsed.updater ? parsed.updater : DEFAULT_UPDATER_NAME,
      source: 'install.json',
    }
  } catch {
    // 缺文件或内容损坏都继续往下判定
  }

  // ② NSIS 卸载器存在 → 安装版
  try {
    const found = fs.readdirSync(root).some(
      (n) => n.startsWith(UNINSTALL_PREFIX) && n.endsWith(UNINSTALL_SUFFIX),
    )
    if (found) {
      return { form: 'installer', updater: DEFAULT_UPDATER_NAME, source: 'uninstaller' }
    }
  } catch {
    // 目录不可读时按下一条兜底
  }

  // ③ 兜底
  return { form: 'portable', updater: DEFAULT_UPDATER_NAME, source: 'default' }
}

/** 更新器可执行文件的绝对路径（随包分发；不存在时由调用方决定是否降级） */
export function updaterPath(root: string, name = DEFAULT_UPDATER_NAME): string {
  return path.join(root, name)
}

/** 更新器是否就位 */
export function hasUpdater(root: string, name = DEFAULT_UPDATER_NAME): boolean {
  try {
    return fs.statSync(updaterPath(root, name)).isFile()
  } catch {
    return false
  }
}
