/**
 * 插件目录沙箱：能力访问门禁（渲染层，2026-10-13 新增）
 * ------------------------------------------------------------
 * 背景：Hosts/DNS 这类能力由**宿主替插件读写系统文件**（本机走主进程 IPC，远端走
 * 控制器/节点/AiAgent）。此前这条链路**完全不看沙箱注册表** —— 权限位一个都没开，
 * 插件照样能读出 hosts 内容（用户实测报障）。
 *
 * 现在的口径与「插件自动登记」同一模型：**登记 ≠ 放行**。
 *   - 必须同时命中：同插件 + 来源端=gui + kind=file + 平台适用 + 路径归一后相等；
 *   - 命中但权限位没开 ⇒ 拒绝；
 *   - 完全没登记 ⇒ 自动登记（走控制器，权限位按总开关初始化）+ 拒绝本次访问。
 *
 * ★ 纯函数（checkFsCapability / normalizeFsPath）单独放这里：判定逻辑必须可被
 * tests/fsCapability.test.ts 直接断言，不经 TCP。宿主接线见 pluginHost.ts 的
 * fsCapabilityDeny。
 */

/** 一条注册表条目（只声明门禁用得到的字段） */
export interface FsSandboxEntryLike {
  id?: string
  kind?: string
  path?: string
  platforms?: string[]
  host?: string
  plugin?: string
  perm?: { read?: boolean; write?: boolean; create?: boolean; exec?: boolean }
}

export interface FsSandboxConfigLike {
  master?: { read?: boolean; write?: boolean; create?: boolean; exec?: boolean }
  entries?: FsSandboxEntryLike[]
}

/** 一次能力访问的判定输入 */
export interface FsCapabilityReq {
  plugin: string
  host: string
  path: string
  op: 'read' | 'write'
  /** 目标端平台：windows / linux / darwin */
  goos: string
}

export interface FsCapabilityResult {
  /** true = 放行 */
  allowed: boolean
  /** 命中的条目 id（放行时给出，未命中为空） */
  entryId?: string
  /** 拒绝原因（allowed=true 时为空） */
  reason?: string
  /** true = 完全没登记（调用方应自动登记后再拒） */
  unregistered?: boolean
}

/**
 * 路径归一：与控制器 fsSandboxNormalizePath / 节点 fsSandboxNormalizePath **必须一致**。
 * 反斜杠→正斜杠、压缩连续斜杠（UNC 保留前导 //）、去尾斜杠、去掉 `.` / `..` 段。
 * 不依赖 Node 的 path 模块：渲染层要判的可能是**另一平台形态**的路径（跨端注册表）。
 */
export function normalizeFsPath(p: string): string {
  let s = String(p ?? '').trim()
  if (!s) return ''
  s = s.replace(/\\/g, '/')
  const unc = s.startsWith('//')
  // 压缩连续斜杠
  s = s.replace(/\/{2,}/g, '/')
  if (unc) s = '/' + s
  // 逐段清理 `.` 与 `..`（与 path.Clean 同语义，但只在 POSIX 形态上做）
  const segs: string[] = []
  for (const seg of s.split('/')) {
    if (seg === '' || seg === '.') continue
    if (seg === '..') {
      segs.pop()
      continue
    }
    segs.push(seg)
  }
  let out = segs.join('/')
  // 保留前导斜杠（绝对路径）与盘符（C:/…）
  if (s.startsWith('/')) out = '/' + out
  if (unc) out = '/' + out
  if (!out) return ''
  return out
}

/** 条目是否适用于该平台（空平台表 = 全部平台适用） */
function platformsApply(plats: string[] | undefined, goos: string): boolean {
  if (!Array.isArray(plats) || plats.length === 0) return true
  const g = String(goos ?? '').trim().toLowerCase()
  return plats.some((p) => String(p ?? '').trim().toLowerCase() === g)
}

/** 权限位是否允许该操作 */
function permAllows(perm: FsSandboxEntryLike['perm'], op: string): boolean {
  if (!perm) return false
  if (op === 'read') return !!perm.read
  if (op === 'write') return !!perm.write
  if (op === 'create') return !!perm.create
  if (op === 'exec') return !!perm.exec
  return false
}

/**
 * 该条「登记失败」是否其实**已经进表**（2026-10-13，用户要求：重新登记成功后失败信息应隐藏）。
 *
 * 由来：首次登记可能因"连接刚建立、注册/路由尚未就绪"而超时，但重试或下次启动时同一条目
 * 已成功入库。此时界面若还挂着"N 条登记失败"，用户会以为故障一直存在 —— 实际条目已在注册表里、
 * 权限也照常可调。判定 = 注册表里存在「同插件 + 同来源端 + 路径归一后相等」的条目。
 *
 * 纯函数，可单测（tests/fsCapability.test.ts 用例 N/R）。
 */
export function isFsFailureResolved(
  cfg: FsSandboxConfigLike | null | undefined,
  pluginId: string,
  host: string,
  path: string,
): boolean {
  const entries = Array.isArray(cfg?.entries) ? cfg!.entries! : []
  const want = normalizeFsPath(path)
  const h = String(host ?? '').trim().toLowerCase()
  return entries.some((e) =>
    String(e?.plugin ?? '') === String(pluginId ?? '')
    && String(e?.host ?? '').trim().toLowerCase() === h
    && normalizeFsPath(String(e?.path ?? '')) === want)
}

/**
 * 判定一次能力访问是否被注册表放行（纯函数，可单测）。
 *
 * 结果语义：
 *   - allowed=true                  → 放行，entryId 为命中条目；
 *   - allowed=false, entryId 非空   → 条目已登记但权限位没开；
 *   - allowed=false, unregistered   → 完全没登记（调用方自动登记后再拒）。
 */
export function checkFsCapability(cfg: FsSandboxConfigLike | null | undefined, req: FsCapabilityReq): FsCapabilityResult {
  const plugin = String(req?.plugin ?? '').trim()
  if (!plugin) return { allowed: false, reason: '请求未携带插件标识，无法按注册表放行' }
  const host = String(req?.host ?? '').trim().toLowerCase()
  if (!host) return { allowed: false, reason: '目标端为空，无法按注册表放行' }
  const op = String(req?.op ?? '').trim().toLowerCase()
  if (op !== 'read' && op !== 'write' && op !== 'create' && op !== 'exec') {
    return { allowed: false, reason: `操作非法：${req?.op}` }
  }
  const want = normalizeFsPath(String(req?.path ?? ''))
  if (!want) return { allowed: false, reason: '目标路径为空' }

  const entries = Array.isArray(cfg?.entries) ? cfg!.entries! : []
  let matchedId = ''
  for (const e of entries) {
    if (String(e?.plugin ?? '').trim().toLowerCase() !== plugin.toLowerCase()) continue
    // ★ 必须按来源端过滤：别的端登记的条目不是给本端批的
    if (String(e?.host ?? '').trim().toLowerCase() !== host) continue
    if (String(e?.kind ?? '').trim().toLowerCase() !== 'file') continue
    if (!platformsApply(e?.platforms, req.goos)) continue
    if (normalizeFsPath(String(e?.path ?? '')) !== want) continue
    if (!matchedId) matchedId = String(e?.id ?? '') || want
    if (permAllows(e?.perm, op)) return { allowed: true, entryId: matchedId }
  }
  if (matchedId) {
    const opLabel = op === 'read' ? '读' : op === 'write' ? '写' : op === 'create' ? '创建' : '执行'
    return {
      allowed: false,
      entryId: matchedId,
      reason: `条目「${matchedId}」已登记但未开启「${opLabel}」权限`
        + `（请在「插件商店 > 设置 > 插件目录沙箱」按来源端 ${host === 'gui' ? 'GUI' : host} 找到该条目并开启「${opLabel}」权限后重试）`,
    }
  }
  return { allowed: false, unregistered: true, reason: '未登记' }
}
