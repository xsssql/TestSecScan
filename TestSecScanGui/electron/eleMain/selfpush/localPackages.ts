/**
 * eleMain/selfpush/localPackages.ts —— 定位 GUI 目录里的三端二进制（2026-09-25）
 *
 * ============================================================================
 * 为什么需要"定位"而不是写死一个路径
 * ============================================================================
 * 用户需求是"GUI 目录里放着三端的包，比对各端哈希，不一致就推送"。但**GUI 并不自带这三个
 * 二进制**（打包态由 extraFiles 预铺在 `<root>/<组件目录>/`；`go_backend/` 是历史手工位置），
 * 三端也可能被部署在同机的不同目录。所以这里按"候选目录"顺序探测，并在都找不到时
 * 如实报告 `local-missing`（**不能静默跳过** —— 用户会以为"核对过了、没问题"）。
 *
 * 探测顺序（先权威后兜底）：
 *   ① 配置指定的 localPackageDir（用配置就是最终决定，不再探测其它目录）
 *   ② <root>/<组件目录>               打包布局权威位置（Controller / ScanNode / AiAgent）
 *   ③ <root>/go_backend               历史/手工存放处（「打开本地包目录」按钮开的就是它）
 *   ④ <root>/resources/components/<组件目录>  包内捆绑包原始落点
 *   ⑤ <root>/resources/go_backend     旧布局残留
 *   ⑥ <root>                          三端与 GUI 平铺在同一目录（最简单的同机部署）
 *
 * 一律按**文件存在**判定；找到的第一个即作为"权威副本"。同一组件在多个候选目录都存在的
 * 情况刻意不合并比较（那会引出"以哪个为准"的歧义），只在报告里给出实际采用的那一个。
 */

import fs from 'fs'
import path from 'path'
import { sha256File } from '../update/httpClient'
import { EXE_BASE } from './types'

/** 一个本地包的定位结果 */
export interface LocalPackage {
  component: string
  path: string
  /** 命中的候选目录（排障用：用户能看出 GUI 到底读的哪里） */
  dir: string
  /** 目录来源标签（config / components / go_backend / components-res / resources / root） */
  source: string
  size: number
  /** 内容 sha256（流式计算，大文件不进内存） */
  sha256: string
}

/** 本平台的可执行文件名（非 Windows 无扩展名） */
export function exeNameOf(component: string): string {
  const base = EXE_BASE[component]
  if (!base) return ''
  return process.platform === 'win32' ? base + '.exe' : base
}

/**
 * 组件 → 打包后的释放目录名（与多处契约逐字一致，改动必须同步）：
 *   - `TestSecBuild/matrix.go` 的 ComponentDir（构建器按此铺包）；
 *   - `components/supervisor.ts` 的 `dirOf()`（GUI 拉起三端时用）；
 *   - `resources/components/manifest.json` 的 `entry.dir`（包内清单）；
 *   - `md/打包与路径方案.md` 第四节「固定目录布局」。
 */
export const COMPONENT_DIR: Record<string, string> = {
  controller: 'Controller',
  scanner: 'ScanNode',
  aiagent: 'AiAgent',
}

/**
 * 候选目录（含来源标签），第一个是配置目录（若提供）。
 *
 * 顺序即优先级（**先权威后兜底**）：
 *   ① 配置指定的 localPackageDir（用配置就是最终决定，不再探测其它目录）
 *   ② `<root>/<组件目录>`       —— 打包布局**权威位置**：安装器/zip 预铺（win.extraFiles），
 *      GUI 启动时的释放通道还会按包内 manifest 校验 sha256 修复它
 *   ③ `<root>/go_backend`       —— 历史/手工存放位置（「打开本地包目录」按钮就开这里）
 *   ④ `<root>/resources/components/<组件目录>` —— 包内捆绑包原始落点
 *   ⑤ `<root>/resources/go_backend`            —— 旧布局残留
 *   ⑥ `<root>`                  —— 三端与 GUI 平铺（最简单的同机部署）
 *
 * 2026-10-04 补 ②：此前只找 go_backend / resources / 根目录，而打包产物把三端放在
 * `Controller/`、`ScanNode/`、`AiAgent/` 子目录下 → 三端全部误报 `local-missing`
 * （GUI 日志实测 `核对完成（1ms）：local-missing=3`），内网场景下三端因此完全无法升级。
 * 注入 ⑥ 的兜底顺序不变，另有单测钉死。
 */
export function candidateDirs(
  root: string,
  configuredDir: string,
  component?: string,
): Array<{ dir: string; source: string }> {
  if (configuredDir) {
    return [{ dir: configuredDir, source: 'config' }]
  }
  const out: Array<{ dir: string; source: string }> = []
  const sub = component ? COMPONENT_DIR[component] : ''
  if (sub) {
    out.push({ dir: path.join(root, sub), source: 'components' })
  }
  out.push({ dir: path.join(root, 'go_backend'), source: 'go_backend' })
  if (sub) {
    out.push({ dir: path.join(root, 'resources', 'components', sub), source: 'components-res' })
  }
  out.push({ dir: path.join(root, 'resources', 'go_backend'), source: 'resources' })
  out.push({ dir: root, source: 'root' })
  return out
}

/**
 * 找某个组件的本地包。
 *
 * @returns 找到则返回定位结果；找不到返回 null（调用方据此报告 local-missing）
 */
export async function resolveLocalPackage(
  component: string,
  root: string,
  configuredDir: string,
): Promise<LocalPackage | null> {
  const name = exeNameOf(component)
  if (!name) return null

  for (const cand of candidateDirs(root, configuredDir, component)) {
    const full = path.join(cand.dir, name)
    let st: fs.Stats
    try {
      st = fs.statSync(full)
    } catch {
      continue
    }
    if (!st.isFile() || st.size <= 0) continue
    const sha256 = await sha256File(full)
    return {
      component,
      path: full,
      dir: cand.dir,
      source: cand.source,
      size: st.size,
      sha256,
    }
  }
  return null
}

/**
 * 报告用：GUI 当前"会从哪里读包"。
 *
 * 即使一个包都没找到也要给出路径 —— 报告里显示"未找到"，同时显示"我找过这些目录"，
 * 用户才知道该把文件放哪（只显示"未找到"会让人无从下手）。
 */
export function describeSearchDirs(root: string, configuredDir: string, component?: string): string {
  return candidateDirs(root, configuredDir, component).map((c) => c.dir).join(' | ')
}

/**
 * 按 magic 字节判断可执行文件的平台（与 Go `selfpush.HashReply.GOOS` 同口径的最小集合）。
 *
 * 为什么需要（2026-10-05 真机实测）：自推送按组件名匹配，本地包是**本机平台**的二进制，
 * 目标端可能在别的系统上。Windows GUI 会把 28MB 的 Windows 版扫描节点推给 Linux 节点：
 * 推送"成功"（只校验 size+sha256），节点下次启动换包 spawn 失败 → 隔离成 `.new.bad` 回滚旧文件
 * （不会变砖），但 GUI 报了假成功，且下一轮看不到 pending → **每轮重推 28MB**。
 *
 * 识别不出返回 ''（脚本类包等），调用方**不应**据此拒绝推送，避免误伤。
 */
export function detectExecPlatform(file: string): string {
  let fd: number | undefined
  try {
    fd = fs.openSync(file, 'r')
    const buf = Buffer.alloc(4)
    const n = fs.readSync(fd, buf, 0, 4, 0)
    if (n < 4) return ''
    if (buf[0] === 0x4d && buf[1] === 0x5a) return 'windows' // "MZ"（PE）
    if (buf[0] === 0x7f && buf[1] === 0x45 && buf[2] === 0x4c && buf[3] === 0x46) return 'linux' // "ELF"
    const be = buf.readUInt32BE(0)
    const le = buf.readUInt32LE(0)
    if (be === 0xfeedface || be === 0xfeedfacf || be === 0xcafebabe ||
        le === 0xfeedface || le === 0xfeedfacf) return 'darwin'
    return ''
  } catch {
    return ''
  } finally {
    if (fd !== undefined) {
      try { fs.closeSync(fd) } catch { /* ignore */ }
    }
  }
}
