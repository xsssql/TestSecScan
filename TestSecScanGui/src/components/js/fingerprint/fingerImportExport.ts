// fingerImportExport.ts —— 指纹库导入/导出纯函数（2026-10-24）
// ============================================================
// 格式选型（与用户约定口径）：
//   - JSON：唯一完整保真格式（规则数组/链路/启停/唯一ID 全字段），导出勾选/导出全部/模版都用它；
//   - CSV ：Excel 友好的轻量格式（模版 + 导入）；Rules 列支持两种写法——
//       1. 简写 `source:match:value`，多条用 | 分隔（如 body:contains:wp-content|header:contains:X-WP）；
//       2. 完整 JSON 数组（复杂规则/AND 组/多值）。
//     XLSX 不做：需引入 SheetJS 依赖，CSV 已覆盖 Excel 编辑场景。
//
// 导入一律先进 GUI 暂缓区（staging，见 FingerprintPanel），用户点「确认导入」才批量落库。

export interface FingerRule {
  source: string
  header?: string
  match: string
  value?: string
  values?: string[]
  all?: any[]
  path?: string
  deep?: boolean
  weight?: number
}

export interface FingerEntry {
  RuleIde: string
  Kind?: string
  NameCN?: string
  NameEN?: string
  Dim?: string
  Cats?: string[]
  Implies?: string[]
  Aliases?: string[]
  Website?: string
  Rules?: FingerRule[]
  Enabled?: boolean
  EntryUuid?: string
}

export interface ParseResult {
  entries: FingerEntry[]
  errors: string[]
}

const VALID_DIMS = ['lang', 'app', 'server', 'os', 'waf', 'cdn', 'device']
const VALID_MATCHES = ['contains', 'contains_any', 'regex', 'prefix', 'suffix', 'equals', 'exists', 'hash', 'md5']

// ── 条目规范化：导入文件的字段兜底（缺省维度/规则字段），坏的条目收集错误但不拖垮整批 ──
export function normalizeImportedEntry(raw: any, idx: number, errors: string[]): FingerEntry | null {
  const ide = String(raw?.RuleIde ?? '').trim().toLowerCase()
  if (!ide) {
    errors.push(`#${idx + 1}: RuleIde 为空，已跳过`)
    return null
  }
  let dim = String(raw?.Dim ?? 'app').trim().toLowerCase()
  if (!VALID_DIMS.includes(dim)) dim = 'app'
  const rules: FingerRule[] = Array.isArray(raw?.Rules) ? raw.Rules.map(normalizeRule).filter(Boolean) : []
  return {
    RuleIde: ide,
    Kind: raw?.Kind === 'builtin' ? 'builtin' : 'custom',
    NameCN: String(raw?.NameCN ?? ''),
    NameEN: String(raw?.NameEN ?? ''),
    Dim: dim,
    Implies: toStrList(raw?.Implies),
    Aliases: toStrList(raw?.Aliases),
    Cats: toStrList(raw?.Cats),
    Website: String(raw?.Website ?? ''),
    Rules: rules,
    Enabled: raw?.Enabled === false ? false : true,
    EntryUuid: String(raw?.EntryUuid ?? ''),
  }
}

function normalizeRule(r: any): FingerRule | null {
  if (!r || typeof r !== 'object') return null
  const source = String(r.source ?? 'body').trim()
  let match = String(r.match ?? 'contains').trim()
  if (!VALID_MATCHES.includes(match)) match = 'contains'
  return {
    source, match,
    header: String(r.header ?? ''),
    value: String(r.value ?? ''),
    values: toStrList(r.values),
    all: Array.isArray(r.all) ? r.all : [],
    path: String(r.path ?? ''),
    deep: !!r.deep,
    weight: Number.isFinite(Number(r.weight)) && Number(r.weight) > 0 ? Number(r.weight) : 80,
  }
}

function toStrList(v: any): string[] {
  if (Array.isArray(v)) return v.map((x) => String(x).trim()).filter(Boolean)
  if (typeof v === 'string') return v.split(',').map((x) => x.trim()).filter(Boolean)
  return []
}

// ── JSON 导入 ──
export function parseImportJson(text: string): ParseResult {
  const errors: string[] = []
  let data: any
  try {
    data = JSON.parse(text.replace(/^\uFEFF/, ''))
  } catch (e: any) {
    return { entries: [], errors: [`JSON 解析失败: ${e?.message || e}`] }
  }
  let arr: any[] = []
  if (Array.isArray(data)) arr = data
  else if (Array.isArray(data?.Entries)) arr = data.Entries
  else if (Array.isArray(data?.entries)) arr = data.entries
  else return { entries: [], errors: ['JSON 结构不识别：需要条目数组（或 { Entries: [...] }）'] }
  const entries = arr.map((raw, i) => normalizeImportedEntry(raw, i, errors)).filter(Boolean) as FingerEntry[]
  return { entries, errors }
}

// ── CSV 解析（RFC4180 引号转义 + BOM/Excel 兼容） ──
export function parseCsv(text: string): string[][] {
  const rows: string[][] = []
  let row: string[] = []
  let cell = ''
  let inQ = false
  const s = text.replace(/^\uFEFF/, '')
  for (let i = 0; i < s.length; i++) {
    const c = s[i]
    if (inQ) {
      if (c === '"') {
        if (s[i + 1] === '"') { cell += '"'; i++ } else inQ = false
      } else cell += c
    } else if (c === '"') {
      inQ = true
    } else if (c === ',') {
      row.push(cell); cell = ''
    } else if (c === '\n' || c === '\r') {
      if (c === '\r' && s[i + 1] === '\n') i++
      row.push(cell); cell = ''
      if (row.length > 1 || row[0] !== '') rows.push(row)
      row = []
    } else cell += c
  }
  if (cell !== '' || row.length) {
    row.push(cell)
    if (row.length > 1 || row[0] !== '') rows.push(row)
  }
  return rows
}

// parseRulesCell Rules 列解析：JSON 数组（完整）或 `source:match:value|...` 简写。
function parseRulesCell(cell: string): FingerRule[] {
  const s = String(cell ?? '').trim()
  if (!s) return []
  if (s.startsWith('[')) {
    try {
      const arr = JSON.parse(s)
      if (!Array.isArray(arr)) return []
      return arr.map(normalizeRule).filter(Boolean) as FingerRule[]
    } catch { return [] }
  }
  return s.split('|').map((part) => {
    const seg = part.split(':')
    if (seg.length < 2) return null
    const rule = normalizeRule({
      source: seg[0], match: seg[1],
      value: seg.slice(2).join(':'), // value 里含冒号原样保留
    })
    return rule
  }).filter(Boolean) as FingerRule[]
}

// ── CSV 导入：表头列名映射（大小写/空白宽容） ──
export function parseImportCsv(text: string): ParseResult {
  const rows = parseCsv(text)
  const errors: string[] = []
  if (rows.length < 2) return { entries: [], errors: ['CSV 没有数据行（至少需要表头 + 1 行数据）'] }
  const head = rows[0].map((h) => h.trim().toLowerCase())
  const col = (name: string) => head.indexOf(name)
  const iIde = col('ruleide'), iCN = col('namecn'), iEN = col('nameen')
  const iDim = col('dim'), iImp = col('implies'), iWeb = col('website')
  const iEn = col('enabled'), iRules = col('rules')
  if (iIde < 0) return { entries: [], errors: ['CSV 表头缺少 RuleIde 列（表头需含: RuleIde,NameCN,NameEN,Dim,Implies,Website,Enabled,Rules）'] }
  const entries: FingerEntry[] = []
  for (let r = 1; r < rows.length; r++) {
    const cells = rows[r]
    const ide = (cells[iIde] ?? '').trim().toLowerCase()
    if (!ide) { errors.push(`第 ${r + 1} 行: RuleIde 为空，已跳过`); continue }
    const en = iEn >= 0 ? String(cells[iEn] ?? '').trim().toLowerCase() : 'true'
    entries.push({
      RuleIde: ide,
      Kind: 'custom',
      NameCN: iCN >= 0 ? (cells[iCN] ?? '') : '',
      NameEN: iEN >= 0 ? (cells[iEN] ?? '') : '',
      Dim: iDim >= 0 && VALID_DIMS.includes(String(cells[iDim] ?? '').trim().toLowerCase())
        ? String(cells[iDim]).trim().toLowerCase() : 'app',
      Implies: iImp >= 0 ? toStrList(cells[iImp]) : [],
      Website: iWeb >= 0 ? (cells[iWeb] ?? '') : '',
      Rules: iRules >= 0 ? parseRulesCell(cells[iRules] ?? '') : [],
      Enabled: !(en === 'false' || en === '0' || en === '否'),
    })
  }
  return { entries, errors }
}

// ── 导出生成 ──
export function toExportJson(entries: FingerEntry[]): string {
  return JSON.stringify({
    _format: 'TestSecScan-fingerprint-library',
    _version: 1,
    _exportedAt: new Date().toISOString().slice(0, 19),
    Entries: entries,
  }, null, 2)
}

function csvCell(v: any): string {
  const s = String(v ?? '')
  return /[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
}

// rulesToShorthand 规则 → CSV 简写（body:contains:wp-content|...）。
// 带 AND 组/多值的复杂规则该列退化为 JSON（保证 round-trip 不丢信息）。
function rulesCellOf(rules: FingerRule[] | undefined): string {
  if (!rules || !rules.length) return ''
  const simple = rules.every((r) =>
    !r.all?.length && !r.values?.length && !r.path && !r.header && !r.deep &&
    (r.weight ?? 80) === 80)
  if (!simple) return JSON.stringify(rules)
  return rules.map((r) => `${r.source}:${r.match}:${r.value ?? ''}`).join('|')
}

export function toExportCsv(entries: FingerEntry[]): string {
  const head = 'RuleIde,NameCN,NameEN,Dim,Implies,Website,Enabled,Rules'
  const lines = entries.map((e) => [
    e.RuleIde, e.NameCN ?? '', e.NameEN ?? '', e.Dim ?? 'app',
    (e.Implies ?? []).join(','), e.Website ?? '',
    e.Enabled === false ? 'false' : 'true', rulesCellOf(e.Rules),
  ].map(csvCell).join(','))
  return '\uFEFF' + [head, ...lines].join('\r\n')
}

// ── 模版（右键菜单「导出模版」用） ──
export const TEMPLATE_JSON = toExportJson([
  {
    RuleIde: 'my-cms', NameCN: '我的CMS', NameEN: 'MyCMS', Dim: 'app',
    Implies: ['php'], Website: 'https://example.com', Enabled: true,
    Rules: [
      { source: 'body', match: 'contains', value: 'my-cms-content', weight: 80 },
      { source: 'header', match: 'contains', value: 'X-MyCMS', weight: 60 },
    ],
  },
])

export const TEMPLATE_CSV = toExportCsv([
  {
    RuleIde: 'my-cms', NameCN: '我的CMS', NameEN: 'MyCMS', Dim: 'app',
    Implies: ['php'], Website: 'https://example.com', Enabled: true,
    Rules: [{ source: 'body', match: 'contains', value: 'my-cms-content', weight: 80 }],
  },
  {
    RuleIde: 'my-oa', NameCN: '我的OA', NameEN: 'MyOA', Dim: 'app',
    Implies: ['java'], Website: '', Enabled: true,
    Rules: [{ source: 'title', match: 'contains', value: 'MyOA 登录' }],
  },
])
