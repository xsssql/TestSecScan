#!/usr/bin/env node
/**
 * scripts/pack-portable.mjs —— 免安装版（portable）打包（2026-09-25 新增）
 *
 * 用法（在 TestSecScanGui 目录下，先跑过 `npx vite build && npx electron-builder --dir`）：
 *
 *   node --experimental-strip-types scripts/pack-portable.mjs \
 *     --in dist/win-unpacked --version 1.3.0 --os windows --arch amd64 \
 *     [--out release] [--updater <TestSecScanUpdater.exe 路径>] [--drop-name]
 *
 * 为什么需要它：自动升级链路对免安装版有**两条硬契约**，都必须由打包环节保证 ——
 *   ① zip 的**根就是安装根**（解压到安装目录即完成替换）。若打成"外层多一层目录名"，
 *      更新器会把整棵目录塞进子目录，程序再也起不来。校验见
 *      `electron/eleMain/update/portable.ts` 的 `looksLikeGuiPackage()` 与 `TestSecScanUpdater/replace.go`。
 *   ② 必须带 `GuiConfig/install.json`（安装形态标记）与根目录的 `TestSecScanUpdater.exe`（独立更新器）。
 *      缺标记 → GUI 被误判成"安装版"而走 NSIS 静默安装（免安装场景根本不适用）；
 *      缺更新器 → 用户点升级只会得到「缺少更新器」。
 *
 * 为什么复用 `electron/eleMain/zipPack.ts` 的 createZip：
 *   它是**零依赖 + 已有测试**的现成实现（WASM 构建上传在用），没有格式写错（CRC/偏移）的风险。
 *   代价是整包读进内存（本脚本已对 >1GB 的输入给出告警）。
 *
 * 为什么 install.json 是**内存注入**而不是写进构建产物目录：
 *   构建产物目录可能被别的 target 复用或反复打成不同版本号，脚本不应污染它。
 *
 * 为什么导出 `packPortable()` 而不只写个 CLI：
 *   本机（Windows）实测 `spawnSync(process.execPath)` 会 **EBUSY**（托管 Node 无法自我 fork，
 *   既有 `tests/i18nGuards.test.ts` 踩过同一个坑）。测试改为**进程内直接调用**，
 *   既避开该环境问题，也比拉子进程快一个数量级。CLI 只是它的薄封装。
 */

import fs from 'node:fs'
import path from 'node:path'
import crypto from 'node:crypto'
import { pathToFileURL } from 'node:url'
import { createZip } from '../electron/eleMain/zipPack.ts'
import {
  LINUX_DESKTOP_NAME,
  LINUX_LAUNCHER_NAME,
  missingExecutableEntries,
  modeForEntry,
  modesForEntries,
  needsUnixModes,
} from './lib/portableExecModes.mjs'

/** 独立更新器的固定名字（与 electron/eleMain/update/installForm.ts 的 DEFAULT_UPDATER_NAME 一致） */
export const UPDATER_NAME = 'TestSecScanUpdater.exe'
/** 离线"手动丢文件"路径使用的固定包名（契约，见 update/portable.ts 的 PORTABLE_PACKAGE_NAME）。
 *  仅供手工离线升级可选产出；TestSecBuild 自 2026-11-05 起不再传 --drop-name（版本 zip 即上传产物）。 */
export const DROP_ZIP_NAME = 'TestSecScan-update.zip'
export const DROP_SHA_NAME = 'TestSecScan-update.sha256.txt'
/** 安装形态标记的相对路径（与 update/installForm.ts 的 INSTALL_INFO_REL 一致） */
export const INSTALL_INFO_REL = 'GuiConfig/install.json'
/** 结构校验标记（与 portable.ts 的 PACKAGE_MARKERS 一致）：至少存在其一 */
export const PACKAGE_MARKERS = [
  'resources/app.asar',
  'TestSecScanGui.exe',
  'TestSecScanGui',
  'TestSecScan.exe',
]
/** 超过这个体积就告警（createZip 会把整包读进内存） */
const BIG_PACKAGE_BYTES = 1024 * 1024 * 1024

// ───────────────────────── 纯函数 ─────────────────────────

/** 递归收集目录下所有文件（相对路径统一用 / 分隔 —— zip 规范） */
export function collectFiles(root, rel = '') {
  const abs = rel ? path.join(root, rel) : root
  const out = []
  for (const ent of fs.readdirSync(abs, { withFileTypes: true })) {
    const childRel = rel ? `${rel}/${ent.name}` : ent.name
    if (ent.isDirectory()) out.push(...collectFiles(root, childRel))
    else if (ent.isFile()) out.push(childRel)
  }
  return out
}

/** sha256sum 兼容格式（必须与 electron/eleMain/update/portable.ts 的 parseSha256File 对得上） */
export function sha256FileContent(hex, fileName) {
  return `${hex}  ${fileName}\n`
}

/** 版本号必须能参与「是否需要升级」的判断，否则整个升级链路的输入就是坏的 */
export function assertValidVersion(version) {
  if (!/^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$/.test(String(version || ''))) {
    throw new Error(`版本号格式不合法：${version}（应为语义化版本，如 1.3.0 或 1.3.0-rc.1）`)
  }
}

/**
 * 收集 zip 条目（含两处注入）。
 * 单独抽出来是为了让测试能在**不写盘**的情况下检查条目清单。
 *
 * @returns {{ entries: Array<{name: string, content: Buffer}>, rawBytes: number, warnings: string[], updaterBundled: boolean }}
 */
export function buildEntries(opts) {
  // 相对路径按**当前工作目录**解析（而不是脚本目录）：与其它 CLI 工具直觉一致，
  // 也让 build-release.bat 里 `pushd TestSecScanGui` 后传相对路径能正确定位。
  const inDir = path.resolve(process.cwd(), opts.input)
  if (!fs.existsSync(inDir)) {
    throw new Error(`输入目录不存在：${inDir}（先跑 npx electron-builder --dir）`)
  }

  // ① 结构校验：与客户端/更新器同一套标记。
  //    在打包时就失败 << 在用户机器上升级到一半才失败。
  if (!PACKAGE_MARKERS.some((m) => fs.existsSync(path.join(inDir, m)))) {
    throw new Error(`输入目录看起来不是 GUI 安装包（缺少 ${PACKAGE_MARKERS.join(' / ')}）：${inDir}`)
  }

  const relFiles = collectFiles(inDir)
  if (relFiles.length === 0) throw new Error(`输入目录为空：${inDir}`)

  let rawBytes = 0
  for (const rel of relFiles) rawBytes += fs.statSync(path.join(inDir, rel)).size

  const warnings = []
  if (rawBytes > BIG_PACKAGE_BYTES) {
    warnings.push(
      `原始文件总大小 ${(rawBytes / 1024 / 1024).toFixed(1)} MB，createZip 会把整包读进内存，请确认构建机内存充足`,
    )
  }

  // 2026-10-09：非 Windows 目标必须把 Unix 权限位写进 zip（否则解压后三端/主程序/更新器
  // 全都没有 +x，chrome-sandbox 也没有 setuid 位 —— 用户机器上"根本拉不起来"）。
  const withModes = needsUnixModes(opts.os)
  const modes = withModes
    ? modesForEntries(relFiles, (rel) => {
        try {
          return fs.statSync(path.join(inDir, rel)).mode
        } catch {
          return undefined
        }
      })
    : {}

  const entries = relFiles.map((rel) => {
    const content = fs.readFileSync(path.join(inDir, rel))
    return withModes ? { name: rel, content, mode: modes[rel] } : { name: rel, content }
  })

  // ② 注入安装形态标记（覆盖构建产物里可能存在的同名文件）
  // ⚠️ updater 必须写**本平台实际的更新器文件名**（2026-11-05 修复）：
  // 此前恒写 Windows 的 `TestSecScanUpdater.exe`，而 Linux 包里的更新器没有 .exe 后缀，
  // 于是 installForm 判定出的 updater 名在根目录找不到 —— 面板显示「缺少更新器」、
  // 点升级报「未找到独立更新器」。
  const updaterName = opts.updaterName
    || (String(opts.os).toLowerCase() === 'windows' ? UPDATER_NAME : UPDATER_NAME.replace(/\.exe$/i, ''))
  const installInfo = {
    form: 'portable',
    version: opts.version,
    os: opts.os,
    arch: opts.arch,
    builtAt: new Date().toISOString(),
    updater: updaterName,
  }
  const kept = entries.filter((e) => e.name !== INSTALL_INFO_REL)
  kept.push({
    name: INSTALL_INFO_REL,
    content: Buffer.from(JSON.stringify(installInfo, null, 2) + '\n'),
    ...(withModes ? { mode: 0o644 } : {}),
  })

  // ③ 独立更新器必须位于 zip 根（更新器运行时会先把自身复制到 %TEMP%）
  //    更新器名可按平台覆盖（--updater-name）：windows=TestSecScanUpdater.exe，linux=TestSecScanUpdater
  //    （updaterName 在 ② 已解析：install.json 与这里必须用同一个名字）
  let updaterBundled = kept.some((e) => e.name === updaterName)
  if (!updaterBundled) {
    const src = opts.updater ? path.resolve(process.cwd(), opts.updater) : path.join(inDir, updaterName)
    if (fs.existsSync(src)) {
      kept.push({
        name: updaterName,
        content: fs.readFileSync(src),
        ...(withModes ? { mode: modeForEntry(updaterName) } : {}),
      })
      updaterBundled = true
    } else {
      warnings.push(
        `未找到独立更新器（${src}）：zip 里将没有 ${updaterName}，` +
        '免安装版自动升级会在用户点「立即升级」时失败。请先编译：' +
        'cd TestSecScanUpdater && go build -o ' + updaterName + ' .',
      )
    }
  }

  // ④ 权限自检（2026-10-09）：把"用户机器上跑不起来"提前到打包期报出来。
  //    这类问题不会让构建失败，只会在用户那里表现为"双击没反应 / 三端缺失 / sandbox FATAL"。
  if (withModes) {
    const rels = kept.map((e) => e.name)
    const modeMap = {}
    for (const e of kept) modeMap[e.name] = typeof e.mode === 'number' ? e.mode : modeForEntry(e.name)
    const bad = missingExecutableEntries(rels, modeMap)
    if (bad.length) {
      warnings.push(`以下文件缺少可执行位，解压后无法运行：${bad.join(', ')}`)
    }
    if (String(opts.os).toLowerCase() === 'linux') {
      if (!rels.includes(LINUX_LAUNCHER_NAME)) {
        warnings.push(
          `输入目录缺少 ${LINUX_LAUNCHER_NAME}（Linux 启动器）：chrome-sandbox 未按 setuid 配置时` +
          '用户会直接 FATAL 退出。请确认 package.json build.linux.extraFiles 已映射 build/linux/',
        )
      }
      if (!rels.includes(LINUX_DESKTOP_NAME)) {
        warnings.push(
          `输入目录缺少 ${LINUX_DESKTOP_NAME}（桌面快捷方式）：用户没有"双击即启动"的入口，` +
          '也就拿不到启动器那套"补 +x / 判沙箱"逻辑。同由 build.linux.extraFiles 映射，请核对 build/linux/',
        )
      }
    }
  }

  return { entries: kept, rawBytes, warnings, updaterBundled, inDir }
}

/**
 * 打包并落盘。
 *
 * @param {{input: string, version: string, os: string, arch: string, out?: string, updater?: string, dropName?: boolean}} opts
 * @returns {{ zipPath: string, shaPath: string, dropZipPath: string, sha256: string, zipBytes: number,
 *             files: number, rawBytes: number, warnings: string[], updaterBundled: boolean }}
 */
export function packPortable(opts) {
  for (const [key, label] of [['input', '--in'], ['version', '--version'], ['os', '--os'], ['arch', '--arch']]) {
    if (!opts || !opts[key]) throw new Error(`缺少必填参数 ${label}`)
  }
  assertValidVersion(opts.version)

  const built = buildEntries(opts)
  const zipBuf = createZip(built.entries)
  const sha256 = crypto.createHash('sha256').update(zipBuf).digest('hex')

  const outDir = path.resolve(process.cwd(), opts.out || 'release')
  fs.mkdirSync(outDir, { recursive: true })

  const baseName = `TestSecScan-${opts.version}-${opts.os}-${opts.arch}-portable`
  const zipPath = path.join(outDir, `${baseName}.zip`)
  const shaPath = path.join(outDir, `${baseName}.sha256.txt`)
  fs.writeFileSync(zipPath, zipBuf)
  fs.writeFileSync(shaPath, sha256FileContent(sha256, `${baseName}.zip`))

  let dropZipPath = ''
  if (opts.dropName) {
    dropZipPath = path.join(outDir, DROP_ZIP_NAME)
    fs.writeFileSync(dropZipPath, zipBuf)
    fs.writeFileSync(path.join(outDir, DROP_SHA_NAME), sha256FileContent(sha256, DROP_ZIP_NAME))
  }

  return {
    zipPath,
    shaPath,
    dropZipPath,
    sha256,
    zipBytes: zipBuf.length,
    files: built.entries.length,
    rawBytes: built.rawBytes,
    warnings: built.warnings,
    updaterBundled: built.updaterBundled,
  }
}

// ───────────────────────── CLI ─────────────────────────

function parseArgs(argv) {
  const out = { out: 'release', dropName: false, updater: '', updaterName: '' }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a === '--in') out.input = argv[++i]
    else if (a === '--version') out.version = argv[++i]
    else if (a === '--os') out.os = argv[++i]
    else if (a === '--arch') out.arch = argv[++i]
    else if (a === '--out') out.out = argv[++i]
    else if (a === '--updater') out.updater = argv[++i]
    else if (a === '--updater-name') out.updaterName = argv[++i]
    else if (a === '--drop-name') out.dropName = true
    else if (a === '-h' || a === '--help') out.help = true
    else throw new Error(`未知参数：${a}（用 --help 看用法）`)
  }
  return out
}

export function usage() {
  return [
    '免安装版打包：把 electron-builder 的 dir 产物打成「根即安装根」的 zip',
    '',
    '  node --experimental-strip-types scripts/pack-portable.mjs \\',
    '    --in dist/win-unpacked --version 1.3.0 --os windows --arch amd64 \\',
    '    [--out release] [--updater <更新器 exe 路径>] [--drop-name]',
    '',
    '  --in         electron-builder --dir 的输出目录（含 resources/app.asar）',
    '  --version    版本号（写进 GuiConfig/install.json 与包名；必须与清单里的版本一致）',
    '  --os/--arch  GOOS/GOARCH 口径（windows|linux|darwin / amd64|arm64|386|arm）',
    '  --out        产物输出目录（默认 release）',
    '  --updater    独立更新器 exe 路径（默认在 --in 目录里找同名文件）',
    '  --drop-name  可选：额外产出一份固定名 TestSecScan-update.zip（手工离线升级用；构建工具默认不产出）',
    '',
    '产物：',
    '  TestSecScan-<version>-<os>-<arch>-portable.zip         ← 上传到升级服务/存储桶',
    '  TestSecScan-<version>-<os>-<arch>-portable.sha256.txt  ← 校验值（sha256sum 兼容）',
  ].join('\n')
}

function cliMain() {
  const args = parseArgs(process.argv.slice(2))
  if (args.help) {
    console.log(usage())
    return
  }
  const r = packPortable(args)
  for (const w of r.warnings) console.warn(`[warn] ${w}`)

  console.log('')
  console.log('免安装版打包完成')
  console.log(`  文件数     ${r.files}（原始 ${(r.rawBytes / 1024 / 1024).toFixed(1)} MB）`)
  console.log(`  平台       gui / ${args.os} / ${args.arch} / portable`)
  console.log(`  版本       ${args.version}`)
  console.log(`  更新器     ${r.updaterBundled ? '已内置' : '缺失（见上面的告警）'}`)
  console.log(`  产物       ${r.zipPath}（${(r.zipBytes / 1024 / 1024).toFixed(1)} MB）`)
  console.log(`  校验值     ${r.shaPath}`)
  if (r.dropZipPath) console.log(`  离线副本   ${r.dropZipPath}（放到安装根目录即可离线升级）`)
  console.log(`  sha256     ${r.sha256}`)
  console.log('')
  console.log('下一步：在升级服务后台「升级管理 → 上传」，组件选 gui、形态选 portable，')
  console.log('        并把上面这行 sha256 填进表单（服务端会再自算一次做校验）。')
}

// 仅在被直接执行时跑 CLI（被 import 时只导出函数）
const isMain = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href
if (isMain) {
  try {
    cliMain()
  } catch (err) {
    console.error(`打包失败：${err && err.message ? err.message : err}`)
    process.exitCode = 1
  }
}
