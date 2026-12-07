/**
 * fingerprintChain.ts —— 指纹识别结果的"技术栈链路"构建（2026-10-23）
 *
 * 纯函数（无 DOM/TCP 依赖），供 FingerprintPanel 与单测共用。
 *
 * 链路口径（与引擎 implies 一致）：
 *   主链 = 应用/CMS（dim=app 直发项） › 语言（dim=lang） › Web服务器（dim=server）
 *   徽章 = os / waf / cdn / device 维度已确认项
 * 术语：Tech 显示名优先用 nameCn/nameEn 映射表，未知 tech 原样展示。
 */

export interface FingerHitLike {
  Tech: string
  Dim: string
  Score: number
  Confirmed: boolean
  ImpliedBy?: string
  /** 版本号（2026-10-28）：调用方从该技术的证据原文提取（如 apache → 2.4.39），
   *  链路显示为 name/version（如 apache/2.4.39）；空则不显示。 */
  Version?: string
}

export interface FingerTechName {
  id: string
  nameCn?: string
  nameEn?: string
}

export interface FingerChain {
  /** 主链段：应用 › 语言 › 服务器（按维度有序；每段内按分数降序、去重） */
  main: FingerChainSeg[]
  /** 主链一行文本，如 "WordPress › PHP › Nginx"；空数组返回 '' */
  mainText: string
  /** 徽章段：os/waf/cdn/device 已确认项 */
  badges: FingerChainSeg[]
}

export interface FingerChainSeg {
  dim: string
  /** 该维度命中的技术显示名（分数降序、去重） */
  names: string[]
}

/** 维度展示顺序（主链）与徽章维度集合 */
const MAIN_DIMS = ['app', 'lang', 'server'] as const
const BADGE_DIMS = ['os', 'waf', 'cdn', 'device'] as const

/** 构建单域名链路。hits 为该域名全部命中（含未确认低分项）。 */
export function buildFingerChain(hits: FingerHitLike[], techNames?: FingerTechName[]): FingerChain {
  const nameOf = techNameLookup(techNames)
  // 优先展示已确认项；无已确认项时回退展示最高分项（避免"识别到但全都不确认"时整条空白）
  const confirmed = hits.filter((h) => h.Confirmed && h.Score > 0)
  const source = confirmed.length > 0 ? confirmed : hits.filter((h) => h.Score > 0)
  // 名称 + 版本（2026-10-28）：同一技术会命中多条证据，版本只取一个；
  // 拼接成 "apache/2.4.39"，未识别到版本时保持纯名称。
  const labelOf = (h: FingerHitLike): string => {
    const name = nameOf(h.Tech)
    const ver = String(h.Version || '').trim()
    return ver ? `${name}/${ver}` : name
  }
  const main: FingerChainSeg[] = []
  for (const dim of MAIN_DIMS) {
    const names = uniqNames(source.filter((h) => h.Dim === dim).map(labelOf))
    if (names.length > 0) {
      main.push({ dim, names })
    }
  }
  const badges: FingerChainSeg[] = []
  for (const dim of BADGE_DIMS) {
    const names = uniqNames(source.filter((h) => h.Dim === dim).map(labelOf))
    if (names.length > 0) {
      badges.push({ dim, names })
    }
  }
  return { main, mainText: main.map((s) => s.names.join(' / ')).join(' › '), badges }
}

/** 域名分组：结果行按 Domain 分组并排序（域名升序）。 */
export function groupFingerResultsByDomain<T extends { Domain: string }>(rows: T[]): Map<string, T[]> {
  const map = new Map<string, T[]>()
  for (const r of rows) {
    const list = map.get(r.Domain) || []
    list.push(r)
    map.set(r.Domain, list)
  }
  return new Map([...map.entries()].sort((a, b) => (a[0] < b[0] ? -1 : 1)))
}

function techNameLookup(techNames?: FingerTechName[]): (id: string) => string {
  const byId = new Map<string, string>()
  if (techNames) {
    for (const t of techNames) {
      const name = (t.nameCn || t.nameEn || '').trim()
      if (name) byId.set(t.id, name)
    }
  }
  return (id: string) => byId.get(id) || id
}

/** 显示名去重（保序，按首次出现）——入参需已按分数降序。 */
function uniqNames(names: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const n of names) {
    const key = n.trim()
    if (!key || seen.has(key)) continue
    seen.add(key)
    out.push(key)
  }
  return out
}

/**
 * 从证据原文提取某技术的版本号（2026-10-28 用户需求：识别结果要显示具体版本）。
 *
 * 口径与控制器/节点 `webFingerprintVersionOf` 一致（证据 = 规则命中的原文片段）：
 *   ① 技术名（大小写不敏感）后紧跟的版本，允许 `/`、`:`、空格等分隔符：
 *      `Server: Apache/2.4.39 (Win64)` → apache → 2.4.39；`PHP/8.0.2` → php → 8.0.2；
 *   ② 紧邻处不是版本时，在技术名后 16 个字符内找**带点的数字版本**——覆盖操作系统
 *      这类中间夹字母的写法：`Windows NT 10.0` → windows → 10.0；
 *   ③ 只在技术名出现位置向后取，不做全文猜测（避免把路径/日期/权重当版本）。
 * 证据里找不到技术名或抠不出版本时返回空串（保守，不显示）。
 */
export function extractTechVersion(
  tech: string,
  evidence: Array<{ Matched?: string } | string> | undefined,
): string {
  const name = String(tech || '').trim().toLowerCase()
  if (!name || !evidence || evidence.length === 0) return ''
  for (const ev of evidence) {
    const raw = typeof ev === 'string' ? ev : String((ev as any)?.Matched || '')
    if (!raw || raw.length > 200) continue
    const idx = raw.toLowerCase().indexOf(name)
    if (idx < 0) continue
    const rest = raw.slice(idx + name.length).replace(/^[/: \t-]+/, '')
    // ① 紧邻版本：数字段 + 可选发行后缀（1.18.0 / 8.2p1 / 1.1.1b——后缀允许无分隔符紧跟）
    const m = rest.match(/^v?(\d+(?:\.\d+){0,3}(?:[._+-]?[0-9A-Za-z]+)*)/)
    if (m && (m[1].includes('.') || m[1].length > 1)) return m[1]
    // ② 中间夹字母的写法（如 " Windows NT 10.0"）：限定窗口内必须有小数点，防误取
    const near = rest.slice(0, 16).match(/\b(\d+(?:\.\d+){1,3})\b/)
    if (near) return near[1]
  }
  return ''
}
