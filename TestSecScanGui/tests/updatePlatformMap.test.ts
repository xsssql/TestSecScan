/**
 * updatePlatformMap.test.ts —— 平台维度归一化（os / arch ↔ GOOS / GOARCH）
 *
 * 与实际升级清单共用工作区 `shared/upgrade-platform-vectors.json`，Go 侧
 * internal/upgrade/platform_test.go 读同一份文件做一致性断言。
 *
 * 这张表存在的理由：清单里 arch 统一是 GOARCH 口径（amd64/386），而 Electron 给的是
 * x64/ia32。若映射错了，表现是「明明发了包却说没有更新」—— 静默失败，极难排查。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  normalizeOS, normalizeArch, currentOS, currentArch, aliasTables, CANONICAL_OS, CANONICAL_ARCH,
} from '../electron/eleMain/update/platform.ts'
import { loadSharedVectors } from './helpers/sharedVectors.ts'

interface PlatformVectors {
  os: { canonical: string[]; aliases: Array<{ in: string; out: string }> }
  arch: { canonical: string[]; aliases: Array<{ in: string; out: string }> }
  components: string[]
  forms: string[]
  channels: string[]
  package_exts: string[]
}

const vec = loadSharedVectors<PlatformVectors>('upgrade-platform-vectors.json')

test('规范枚举与共享向量一致', () => {
  assert.deepEqual([...CANONICAL_OS].sort(), [...vec.os.canonical].sort())
  assert.deepEqual([...CANONICAL_ARCH].sort(), [...vec.arch.canonical].sort())
})

test('别名表与共享向量逐条一致（两个方向都查）', () => {
  const tables = aliasTables()
  assert.equal(Object.keys(tables.os).length, vec.os.aliases.length, '操作系统别名条数不一致')
  for (const a of vec.os.aliases) {
    assert.equal(tables.os[a.in], a.out, `os 别名 ${a.in} 应映射为 ${a.out}`)
  }
  assert.equal(Object.keys(tables.arch).length, vec.arch.aliases.length, '架构别名条数不一致')
  for (const a of vec.arch.aliases) {
    assert.equal(tables.arch[a.in], a.out, `arch 别名 ${a.in} 应映射为 ${a.out}`)
  }
})

test('normalizeOS：别名、大小写、空白、非法值', () => {
  const cases: Array<[string, string | null]> = [
    ['windows', 'windows'],
    ['Windows', 'windows'],
    ['  WINDOWS  ', 'windows'],
    ['win32', 'windows'],
    ['linux', 'linux'],
    ['darwin', 'darwin'],
    ['macos', 'darwin'],
    ['osx', 'darwin'],
    ['freebsd', null],
    ['', null],
  ]
  for (const [input, want] of cases) {
    assert.equal(normalizeOS(input), want, `normalizeOS(${JSON.stringify(input)}) 应为 ${want}`)
  }
})

test('normalizeArch：别名（含 Electron 的 x64 / ia32）、大小写、非法值', () => {
  const cases: Array<[string, string | null]> = [
    ['amd64', 'amd64'],
    ['x64', 'amd64'],
    ['x86_64', 'amd64'],
    ['ia32', '386'],
    ['i686', '386'],
    ['arm64', 'arm64'],
    ['aarch64', 'arm64'],
    ['arm', 'arm'],
    ['armv7l', 'arm'],
    ['MIPS', null],
    ['', null],
  ]
  for (const [input, want] of cases) {
    assert.equal(normalizeArch(input), want, `normalizeArch(${JSON.stringify(input)}) 应为 ${want}`)
  }
})

test('非字符串输入不抛异常', () => {
  assert.equal(normalizeOS(null as any), null)
  assert.equal(normalizeArch(undefined as any), null)
  assert.equal(normalizeOS(123 as any), null)
})

test('当前进程的 os / arch 必须能归一化到规范值', () => {
  // 这条断言的意义：若新增了平台（例如 windows on arm）而没补映射表，
  // 客户端会拿不到 arch，进而「一条包体都匹配不上」—— 这里提前暴露。
  const os = currentOS()
  const arch = currentArch()
  assert.ok(os, `process.platform=${process.platform} 无法归一化，需补平台映射表`)
  assert.ok(arch, `process.arch=${process.arch} 无法归一化，需补平台映射表`)
  assert.ok((CANONICAL_OS as readonly string[]).includes(os!))
  assert.ok((CANONICAL_ARCH as readonly string[]).includes(arch!))
})

test('不同组件允许的安装形态（与清单口径一致）', () => {
  // GUI 用 installer / portable；三端用 binary
  assert.deepEqual([...vec.forms].sort(), ['binary', 'installer', 'portable'])
  assert.ok(vec.components.includes('gui'))
  assert.ok(vec.components.includes('controller'))
  assert.ok(vec.components.includes('scanner'))
  assert.ok(vec.components.includes('aiagent'))
})

test('包体扩展名白名单覆盖 Windows 安装版与免安装版', () => {
  const exts = vec.package_exts.map((e) => e.toLowerCase())
  assert.ok(exts.includes('.exe'), '缺少 NSIS 安装包扩展名')
  assert.ok(exts.includes('.zip'), '缺少免安装版 zip 扩展名')
})
