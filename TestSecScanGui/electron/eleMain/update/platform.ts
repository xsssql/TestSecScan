/**
 * eleMain/update/platform.ts —— 升级包体平台维度归一化
 *
 * 清单里的 `os` / `arch` 统一使用 **GOOS / GOARCH 口径**（windows/linux/darwin，
 * amd64/arm64/386/arm），而客户端本地拿到的是 Electron / Node 的口径
 * （`process.arch` 为 x64 / ia32 / arm64 / arm，`process.platform` 为 win32 / darwin …）。
 *
 * 这张映射表是最容易踩的坑：把 x64 当成架构名去匹配清单里的 amd64 必然一条都匹配不上，
 * 表现为「明明发了包却说没有更新」。故：
 *   - 归一化表与 Go 侧 internal/upgrade/platform.go 的 alias 表**逐条一致**；
 *   - 工作区 `shared/upgrade-platform-vectors.json` 是两者的共同事实来源，
 *     Go 侧 platform_test.go 与 GUI 侧 tests/updatePlatformMap.test.ts 都读它做一致性断言。
 */

/** 规范操作系统名 */
export const CANONICAL_OS = ['windows', 'linux', 'darwin'] as const

/** 规范架构名 */
export const CANONICAL_ARCH = ['amd64', 'arm64', '386', 'arm'] as const

const OS_ALIASES: Record<string, string> = {
  win32: 'windows',
  win: 'windows',
  win64: 'windows',
  mac: 'darwin',
  macos: 'darwin',
  osx: 'darwin',
  macosx: 'darwin',
}

const ARCH_ALIASES: Record<string, string> = {
  x64: 'amd64',
  x86_64: 'amd64',
  'x86-64': 'amd64',
  ia32: '386',
  i386: '386',
  i686: '386',
  x86: '386',
  aarch64: 'arm64',
  armv7l: 'arm',
  armv7: 'arm',
  armhf: 'arm',
}

/** 归一化操作系统标识（大小写不敏感，支持别名）；无法识别返回 null */
export function normalizeOS(input: string): string | null {
  const v = String(input ?? '').trim().toLowerCase()
  if (!v) return null
  if (OS_ALIASES[v]) return OS_ALIASES[v]
  return (CANONICAL_OS as readonly string[]).includes(v) ? v : null
}

/** 归一化架构标识（大小写不敏感，支持别名）；无法识别返回 null */
export function normalizeArch(input: string): string | null {
  const v = String(input ?? '').trim().toLowerCase()
  if (!v) return null
  if (ARCH_ALIASES[v]) return ARCH_ALIASES[v]
  return (CANONICAL_ARCH as readonly string[]).includes(v) ? v : null
}

/** 当前运行的操作系统（GOOS 口径）；未知平台返回 null */
export function currentOS(): string | null {
  return normalizeOS(process.platform)
}

/** 当前运行的架构（GOARCH 口径）；未知架构返回 null */
export function currentArch(): string | null {
  return normalizeArch(process.arch)
}

/** 导出别名表供单测与「诊断信息」展示 */
export function aliasTables(): { os: Record<string, string>; arch: Record<string, string> } {
  return { os: { ...OS_ALIASES }, arch: { ...ARCH_ALIASES } }
}
