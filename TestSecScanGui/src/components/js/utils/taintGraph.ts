// ============================================================================
// taintGraph —— 代码审计污点路径图：解析 / 降级 / 分层布局 / 路径枚举（2026-09-14）
// ============================================================================
// 纯逻辑模块（无 DOM、无 Vue），供 CodeAuditResultPanel 的「污点路径分析」思维图使用，
// 可用 node --experimental-strip-types 直接单测。
//
// 数据来源：控制器 ca_finding.TaintGraph（JSON）→ AiAgent 代码审计粗筛的确定性数据流分析产出。
// 方向约定：Edge.From → Edge.To 即 source → propagate → sink；绘制时以 source 为根（左），sink 为叶（右）。
// ============================================================================

export interface TaintNode {
  Id: number
  Kind: string // source / propagate / sink
  Label: string
  Desc?: string
  File?: string
  Func?: string
  Line: number
  // Symbol 限定符号（2026-09-14）：如 App/Http/Controllers/Api::run 或 os.system
  Symbol?: string
}

export interface TaintEdge {
  From: number
  To: number
}

export interface TaintGraph {
  Nodes: TaintNode[]
  Edges: TaintEdge[]
}

// 与旧 TaintPath（[]TaintStep）兼容的最小字段集
export interface TaintStepLike {
  Line: number
  Kind: string
  Desc?: string
  File?: string
  Func?: string
}

const KIND_ORDER: Record<string, number> = { source: 0, propagate: 1, sink: 2 }

/** normSlash 路径统一为正斜杠（跨文件比较用） */
export function normSlash(p?: string): string {
  return String(p || '').replace(/\\/g, '/')
}

/** baseName 取路径末段文件名 */
export function baseName(p?: string): string {
  return normSlash(p).split('/').pop() || ''
}

/** parseTaintGraph 解析 TaintGraph JSON；非法/空返回 null。同时校正 Id→下标（容错非连续 Id） */
export function parseTaintGraph(raw?: string): TaintGraph | null {
  if (!raw || !String(raw).trim()) return null
  let obj: any
  try {
    obj = JSON.parse(String(raw))
  } catch {
    return null
  }
  if (!obj || !Array.isArray(obj.Nodes) || obj.Nodes.length === 0) return null
  const nodes: TaintNode[] = []
  const idMap = new Map<number, number>()
  obj.Nodes.forEach((n: any, i: number) => {
    if (!n) return
    const id = Number.isFinite(Number(n.Id)) ? Number(n.Id) : i
    const node: TaintNode = {
      Id: id,
      Kind: String(n.Kind || 'propagate'),
      Label: String(n.Label ?? ''),
      Desc: n.Desc ? String(n.Desc) : undefined,
      File: n.File ? String(n.File) : undefined,
      Func: n.Func ? String(n.Func) : undefined,
      Line: Number.isFinite(Number(n.Line)) ? Number(n.Line) : 0,
      Symbol: n.Symbol ? String(n.Symbol) : undefined,
    }
    idMap.set(id, nodes.length)
    nodes.push(node)
  })
  if (nodes.length === 0) return null
  const edges: TaintEdge[] = []
  const seen = new Set<string>()
  if (Array.isArray(obj.Edges)) {
    for (const e of obj.Edges) {
      if (!e) continue
      const from = idMap.get(Number(e.From))
      const to = idMap.get(Number(e.To))
      if (from === undefined || to === undefined || from === to) continue
      const key = from + '>' + to
      if (seen.has(key)) continue
      seen.add(key)
      edges.push({ From: from, To: to })
    }
  }
  return { Nodes: nodes, Edges: edges }
}

/** graphFromSteps 旧 TaintPath（线性步骤链）降级为单链图 */
export function graphFromSteps(steps: TaintStepLike[]): TaintGraph | null {
  if (!Array.isArray(steps) || steps.length === 0) return null
  const nodes: TaintNode[] = steps.map((s, i) => ({
    Id: i,
    Kind: String(s?.Kind || 'propagate'),
    Label: defaultStepLabel(s),
    Desc: s?.Desc,
    File: s?.File,
    Func: s?.Func,
    Line: Number(s?.Line) || 0,
  }))
  const edges: TaintEdge[] = []
  for (let i = 0; i + 1 < nodes.length; i++) edges.push({ From: i, To: i + 1 })
  return { Nodes: nodes, Edges: edges }
}

function defaultStepLabel(s?: TaintStepLike): string {
  if (!s) return ''
  if (s.Kind === 'sink') return 'sink 命中'
  if (s.Func) return s.Func + '()'
  const d = String(s.Desc || '')
  const idx = d.indexOf(':')
  if (idx >= 0 && idx + 1 < d.length) return d.slice(idx + 1).trim()
  return d || (s.Kind === 'source' ? '污染源' : '传播')
}

/**
 * resolveGraph 取某条发现的污点图：优先 TaintGraph；为空时用旧 TaintPath 降级成单链图。
 * 两者都为空返回 null（该发现无污点数据）。
 */
export function resolveGraph(graphRaw?: string, legacyPathRaw?: string): TaintGraph | null {
  const g = parseTaintGraph(graphRaw)
  if (g) return g
  let steps: TaintStepLike[] = []
  if (legacyPathRaw && String(legacyPathRaw).trim()) {
    try {
      const arr = JSON.parse(String(legacyPathRaw))
      if (Array.isArray(arr)) steps = arr as TaintStepLike[]
    } catch {
      steps = []
    }
  }
  return graphFromSteps(steps)
}

/**
 * graphNodesAsSteps 把图中**属于当前文件**的节点转成胶囊步骤（供代码块内联胶囊）。
 * 跨文件节点（File 不同于当前文件）不落到当前文件行上——它们只在思维图里展示。
 */
export function graphNodesAsSteps(g: TaintGraph | null, currentFile?: string): TaintStepLike[] {
  if (!g) return []
  const cur = normSlash(currentFile)
  const out: TaintStepLike[] = []
  for (const n of g.Nodes) {
    if (!(n.Line > 0)) continue
    const nf = normSlash(n.File)
    if (nf && cur && nf !== cur) continue // 跨文件节点跳过
    out.push({ Line: n.Line, Kind: n.Kind, Desc: n.Desc, File: n.File, Func: n.Func })
  }
  return out
}

/**
 * mergeTaintSteps 合并（图节点 ∪ 旧链路）胶囊步骤，按 (行,种类,函数,文件) 去重后按行排序。
 * 保留旧链路是因为它在"当前文件调用跨文件受污染函数"处提供了跨文件调用点胶囊。
 */
export function mergeTaintSteps(primary: TaintStepLike[], extra: TaintStepLike[]): TaintStepLike[] {
  const seen = new Set<string>()
  const out: TaintStepLike[] = []
  for (const s of [...primary, ...extra]) {
    if (!s || !(s.Line > 0)) continue
    const key = s.Line + '|' + s.Kind + '|' + (s.Func || '') + '|' + normSlash(s.File)
    if (seen.has(key)) continue
    seen.add(key)
    out.push(s)
  }
  out.sort((a, b) => a.Line - b.Line || (KIND_ORDER[a.Kind] ?? 9) - (KIND_ORDER[b.Kind] ?? 9))
  return out
}

// ---- 布局 ----

export interface LayoutNode extends TaintNode {
  x: number
  y: number
  w: number
  h: number
  depth: number
  index: number
}

export interface LayoutEdge {
  d: string
  From: number
  To: number
  toSink: boolean
}

export interface GraphLayout {
  nodes: LayoutNode[]
  edges: LayoutEdge[]
  width: number
  height: number
  maxDepth: number
  truncated: boolean
}

export const NODE_W = 208
export const NODE_H = 52
const GAP_X = 30
const GAP_Y = 66
const MARGIN = 28
const MAX_LAYOUT_NODES = 1200

/**
 * layoutTaintGraph 分层有向图布局（source 在左、sink 在右）。
 * 层号 = 从根节点（入度 0）出发的最长路径长度；同层按 (文件, 行, 标签) 稳定排序；
 * 每层垂直居中。返回的坐标均可直接用于 SVG <g transform="translate(x,y)">。
 */
export function layoutTaintGraph(g: TaintGraph | null): GraphLayout {
  const empty: GraphLayout = { nodes: [], edges: [], width: 0, height: 0, maxDepth: 0, truncated: false }
  if (!g || g.Nodes.length === 0) return empty

  const n = g.Nodes.length
  const adj: number[][] = Array.from({ length: n }, () => [])
  const parents: number[][] = Array.from({ length: n }, () => [])
  const indeg = new Array<number>(n).fill(0)
  for (const e of g.Edges) {
    if (e.From < 0 || e.From >= n || e.To < 0 || e.To >= n) continue
    adj[e.From].push(e.To)
    parents[e.To].push(e.From)
    indeg[e.To]++
  }

  // 深度 = 从根（无父节点）出发到本节点的最长路径；根 depth=0（source 在左、sink 在右）
  const depth = new Array<number>(n).fill(-1)
  const inStack = new Array<boolean>(n).fill(false)
  const calc = (v: number): number => {
    if (depth[v] >= 0) return depth[v]
    if (inStack[v]) return 0 // 环保护
    inStack[v] = true
    let best = 0
    for (const p of parents[v]) best = Math.max(best, calc(p) + 1)
    inStack[v] = false
    depth[v] = best
    return best
  }
  for (let i = 0; i < n; i++) calc(i)

  // 截断保护：节点过多时只保留前 MAX_LAYOUT_NODES（按层号升序，靠近 source 优先）
  let order = Array.from({ length: n }, (_, i) => i)
  let truncated = false
  if (n > MAX_LAYOUT_NODES) {
    order = order
      .slice()
      .sort((a, b) => depth[a] - depth[b] || a - b)
      .slice(0, MAX_LAYOUT_NODES)
    truncated = true
  }
  const keep = new Set(order)

  // 分层
  const layers = new Map<number, number[]>()
  for (const i of order) {
    const d = Math.max(0, depth[i])
    const arr = layers.get(d)
    if (arr) arr.push(i)
    else layers.set(d, [i])
  }
  let maxDepth = 0
  for (const d of layers.keys()) maxDepth = Math.max(maxDepth, d)
  for (const [d, arr] of layers) {
    arr.sort((a, b) => {
      const na = g.Nodes[a]
      const nb = g.Nodes[b]
      return (
        normSlash(na.File).localeCompare(normSlash(nb.File)) ||
        na.Line - nb.Line ||
        (KIND_ORDER[na.Kind] ?? 9) - (KIND_ORDER[nb.Kind] ?? 9) ||
        a - b
      )
    })
    layers.set(d, arr)
  }

  // 水平布局：每层在垂直方向居中
  const layerHeight = (count: number): number => count * NODE_H + Math.max(0, count - 1) * GAP_Y
  // 找到最大的层节点数，用于计算总高度
  let maxLayerNodes = 0
  for (const [, arr] of layers) maxLayerNodes = Math.max(maxLayerNodes, arr.length)
  const totalHeight = layerHeight(maxLayerNodes)

  const nodes: LayoutNode[] = []
  const posOf = new Map<number, LayoutNode>()
  
  // 先计算各层的宽度，用于确定总图宽
  let maxWidth = 0
  const layerWidths = new Map<number, number>()
  for (const [d, arr] of layers) {
    const lw = arr.length * NODE_W + Math.max(0, arr.length - 1) * GAP_X
    layerWidths.set(d, lw)
    maxWidth = Math.max(maxWidth, lw)
  }

  for (const [d, arr] of layers) {
    const lh = layerHeight(arr.length)
    const startY = MARGIN + (totalHeight - lh) / 2
    arr.forEach((i, k) => {
      const node: LayoutNode = {
        ...g.Nodes[i],
        Id: i,
        x: MARGIN + d * (NODE_W + GAP_X),
        y: startY + k * (NODE_H + GAP_Y),
        w: NODE_W,
        h: NODE_H,
        depth: d,
        index: i,
      }
      nodes.push(node)
      posOf.set(i, node)
    })
  }

  const edges: LayoutEdge[] = []
  for (const e of g.Edges) {
    if (!keep.has(e.From) || !keep.has(e.To)) continue
    const a = posOf.get(e.From)
    const b = posOf.get(e.To)
    if (!a || !b) continue
    // 从 a 右侧中心到 b 左侧中心绘制水平贝塞尔曲线
    const x1 = a.x + a.w
    const y1 = a.y + a.h / 2
    const x2 = b.x
    const y2 = b.y + b.h / 2
    const dx = Math.max(18, (x2 - x1) / 2)
    edges.push({
      d: `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`,
      From: e.From,
      To: e.To,
      toSink: b.Kind === 'sink',
    })
  }

  return {
    nodes,
    edges,
    width: (maxDepth + 1) * (NODE_W + GAP_X) - GAP_X + MARGIN * 2,
    height: totalHeight + MARGIN * 2,
    maxDepth,
    truncated,
  }
}

/**
 * countPaths 统计图中 根（入度 0）→ sink 的路径条数（带上限，防指数爆炸）。
 * 返回 { count, capped }。
 */
export function countPaths(g: TaintGraph | null, cap = 64): { count: number; capped: boolean } {
  if (!g || g.Nodes.length === 0) return { count: 0, capped: false }
  const n = g.Nodes.length
  const adj: number[][] = Array.from({ length: n }, () => [])
  const indeg = new Array<number>(n).fill(0)
  for (const e of g.Edges) {
    if (e.From < 0 || e.From >= n || e.To < 0 || e.To >= n) continue
    adj[e.From].push(e.To)
    indeg[e.To]++
  }
  let count = 0
  let capped = false
  const dfs = (v: number, stack: Set<number>): void => {
    if (capped) return
    if (stack.has(v)) return // 环保护
    if (g.Nodes[v].Kind === 'sink') {
      count++
      if (count >= cap) capped = true
      return
    }
    stack.add(v)
    for (const to of adj[v]) {
      dfs(to, stack)
      if (capped) break
    }
    stack.delete(v)
  }
  for (let i = 0; i < n; i++) {
    if (indeg[i] === 0) {
      dfs(i, new Set<number>())
      if (capped) break
    }
  }
  // 无入度 0 节点（异常环图）时兜底：从所有 source 出发
  if (count === 0) {
    for (let i = 0; i < n; i++) {
      if (g.Nodes[i].Kind === 'source') {
        dfs(i, new Set<number>())
        if (capped) break
      }
    }
  }
  return { count, capped }
}

/** kindText 节点类型中文名 */
export function kindText(kind: string): string {
  return kind === 'source' ? '污染源' : kind === 'sink' ? 'sink 命中' : kind === 'propagate' ? '传播' : kind || '节点'
}
