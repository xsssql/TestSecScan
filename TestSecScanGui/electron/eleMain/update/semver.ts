/**
 * eleMain/update/semver.ts —— 语义化版本解析与比较（**Go 侧镜像实现**）
 *
 * 与 TestSecVulnService/internal/upgrade/semver.go 是同一套算法的两份实现：
 * 两者必须对工作区 `shared/semver-vectors.json` 的全部用例给出相同结果
 * （Go 侧 internal/upgrade/semver_test.go 与 GUI 侧 tests/updateSemver.test.ts 读同一份文件）。
 *
 * ## 为什么必须镜像
 * 「是否需要升级」= compare(清单版本, 本地版本) > 0，这是整个升级系统的判定核心。
 * 两端算法哪怕只差一个边界（例如预发布段比较），就会出现「服务端认为要升级、客户端认为不用」这类
 * 极难排查的问题。所以这里不做任何"看起来更合理"的改良，严格照抄 semver 规范。
 *
 * ## 宽松点（有意为之，避免真机版本号被判非法）
 * - 允许前缀 `v` / `V`
 * - 允许省略 MINOR / PATCH（按 0 补齐）
 * - 允许数字标识符带前导零
 *
 * ## 严格点（与 semver 规范一致）
 * - 预发布段与构建段只允许 [0-9A-Za-z-]，且以 `.` 分隔的各段不得为空
 *
 * ## 已知陷阱（已固化为用例）
 * `-p4` / `-p10` 里的 `p4`、`p10` 含字母，属**字母数字标识符**，按 ASCII 字典序比较，
 * 于是 `0.1.0-p4 > 0.1.0-p10`（'4' > '1'）—— 与直觉相反。要给预发布序号做数值比较，
 * 必须写成 `-p.4` / `-p.10`（点分隔后才是纯数字标识符）。
 */

/** 解析后的语义化版本 */
export interface Version {
  major: number
  minor: number
  patch: number
  /** 预发布标识符；空数组 = 正式版（正式版 > 任何预发布版） */
  pre: string[]
  /** 构建元数据；不参与比较 */
  build: string
  /** 解析时的原始字符串（已去首尾空白） */
  raw: string
}

const IDENT_RE = /^[0-9A-Za-z-]+$/

/** 判断是否为预发布版本 */
export function isPrerelease(v: Version): boolean {
  return v.pre.length > 0
}

/**
 * 解析版本号。非法时返回 null（不抛异常，调用方需显式处理）。
 */
export function parseVersion(input: string): Version | null {
  if (typeof input !== 'string') return null
  const trimmed = input.trim()
  if (!trimmed) return null

  let body = trimmed
  if (body[0] === 'v' || body[0] === 'V') body = body.slice(1)
  if (!body) return null

  // 构建元数据（`+` 之后，不参与比较）
  let build = ''
  const plusIdx = body.indexOf('+')
  if (plusIdx >= 0) {
    build = body.slice(plusIdx + 1)
    body = body.slice(0, plusIdx)
    if (!validDotSeparated(build)) return null
  }

  // 预发布标识（第一个 `-` 之后）
  let core = body
  const pre: string[] = []
  const dashIdx = body.indexOf('-')
  if (dashIdx >= 0) {
    core = body.slice(0, dashIdx)
    const preStr = body.slice(dashIdx + 1)
    if (!preStr) return null
    for (const part of preStr.split('.')) {
      if (!part || !IDENT_RE.test(part)) return null
      pre.push(part)
    }
  }

  // 主版本号
  const segments = core.split('.')
  if (segments.length === 0 || segments.length > 3) return null
  const nums: number[] = []
  for (const seg of segments) {
    if (!seg || !/^\d+$/.test(seg)) return null
    const n = Number(seg)
    // 超长数字串（超出安全整数）按非法处理，避免静默截断
    if (!Number.isSafeInteger(n)) return null
    nums.push(n)
  }
  while (nums.length < 3) nums.push(0)

  return { major: nums[0], minor: nums[1], patch: nums[2], pre, build, raw: trimmed }
}

/** 版本号是否可解析 */
export function isValidVersion(input: string): boolean {
  return parseVersion(input) !== null
}

/** 两个版本号是否都可解析（即可以安全比较） */
export function comparableVersions(a: string, b: string): boolean {
  return parseVersion(a) !== null && parseVersion(b) !== null
}

/** 比较两个已解析版本：a<b 返回 -1，a===b 返回 0，a>b 返回 1（构建元数据不参与） */
export function compareParsed(a: Version, b: Version): number {
  if (a.major !== b.major) return a.major < b.major ? -1 : 1
  if (a.minor !== b.minor) return a.minor < b.minor ? -1 : 1
  if (a.patch !== b.patch) return a.patch < b.patch ? -1 : 1
  return comparePre(a.pre, b.pre)
}

/**
 * 解析后比较字符串版本号。
 * 任一侧非法时返回 null —— 调用方**必须**显式处理，不得当作「相等」。
 */
export function compareVersions(a: string, b: string): number | null {
  const va = parseVersion(a)
  const vb = parseVersion(b)
  if (!va || !vb) return null
  return compareParsed(va, vb)
}

/** 返回列表中最高的合法版本号原始字符串；全部非法或列表为空时返回 '' */
export function highestVersion(list: string[]): string {
  let best = ''
  let bestV: Version | null = null
  for (const s of list || []) {
    const v = parseVersion(s)
    if (!v) continue
    if (!bestV || compareParsed(v, bestV) > 0) {
      best = v.raw
      bestV = v
    }
  }
  return best
}

// ============================================================
// 内部工具
// ============================================================

/** 比较预发布标识符列表：均为空=相等；空的一方更大；逐段比较后短者更小 */
function comparePre(a: string[], b: string[]): number {
  if (a.length === 0 && b.length === 0) return 0
  if (a.length === 0) return 1
  if (b.length === 0) return -1
  const n = Math.min(a.length, b.length)
  for (let i = 0; i < n; i++) {
    const c = comparePreIdent(a[i], b[i])
    if (c !== 0) return c
  }
  if (a.length === b.length) return 0
  return a.length < b.length ? -1 : 1
}

/** 比较单个预发布标识符：纯数字按数值（且数值 < 非数值），否则按 ASCII 字典序 */
function comparePreIdent(x: string, y: string): number {
  const xNum = /^\d+$/.test(x)
  const yNum = /^\d+$/.test(y)
  if (xNum && yNum) return compareNumericIdent(x, y)
  if (xNum) return -1
  if (yNum) return 1
  return x < y ? -1 : x > y ? 1 : 0
}

/** 比较两个数字串的数值大小（去前导零后比长度，再比字典序），避免整数溢出 */
function compareNumericIdent(x: string, y: string): number {
  const xs = x.replace(/^0+/, '')
  const ys = y.replace(/^0+/, '')
  if (xs.length !== ys.length) return xs.length < ys.length ? -1 : 1
  return xs < ys ? -1 : xs > ys ? 1 : 0
}

/** 校验以 `.` 分隔且每段均非空、字符合法的字符串（用于构建元数据） */
function validDotSeparated(s: string): boolean {
  if (!s) return false
  for (const part of s.split('.')) {
    if (!part || !IDENT_RE.test(part)) return false
  }
  return true
}
