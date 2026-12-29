/**
 * vulnMatchOptions.ts —— 「POC 模版列表 › 漏洞配置 › 匹配结果」下拉框选项与提示口径（2026-10-16）
 *
 * 为什么要抽成纯函数模块：这些规则是**引擎语义的镜像**，出错不会报错、只会静默给出
 * 与界面所见不一致的判定（真实问题：作用范围写死 10 项，POC 只有 2 个包时能选到不存在的包；
 * 判定条件不分匹配方式全列 15 项，选中"文本查找 + 高于基线耗时"这种组合引擎根本不解释）。
 * 抽出来后可以用 node:test 直接钉死：选项随请求包数量生成、条件按匹配方式过滤、
 * 占位提示按条件给出该填什么。
 *
 * 引擎侧对应实现：TestSecScanClient/scanVuln/matcher.go
 *   · 作用范围  → selectResponses / snapshotElapsed（-100=全部，-1=最后一个，越界=最后一个）
 *   · 判定条件  → matchText / matchRegex / matchHex / matchTimeThreshold / matchOob
 *   · 相似度    → matchSimilarityEvidence（目标包 vs 基线包，阈值取对比值百分比）
 *   · 耗时阈值  → 对比值(Content) 优先，为空/非数字回退 DeltaMs
 *
 * 本模块**不碰 i18n**：只产出 key 与参数，取文案由调用方（组件内函数体内的 t()）完成。
 */

/** 下拉框选项：labelKey 为空串时，调用方回落到显示 value 原文（存量/手写 YAML 的兜底项） */
export interface SelectOption {
    value: number | string
    labelKey?: string
    labelParams?: Record<string, any>
    hintKey?: string
}

/** 提示气泡的组成：基础说明 + 当前选中项的含义（由调用方翻译后拼接） */
export interface HintParts {
    baseKey: string
    curKey?: string
    params?: Record<string, any>
}

/** 匹配所有响应包（引擎 respIndexAll） */
export const RESULT_SCOPE_ALL = -100
/** 只匹配最后一个响应包（引擎 respIndexLast） */
export const RESULT_SCOPE_LAST = -1

/** 判定条件的合法组合：键 = 匹配方式，值 = 该方式下引擎真正会解释的条件（顺序即下拉框顺序） */
export const CONDITION_OPTIONS: Record<string, SelectOption[]> = {
    text: [
        { value: 'contains', labelKey: 'VulnMatch.Cond.Contains', hintKey: 'VulnMatch.Hint.Cond.Contains' },
        { value: 'not_contains', labelKey: 'VulnMatch.Cond.NotContains', hintKey: 'VulnMatch.Hint.Cond.NotContains' },
        { value: 'equals', labelKey: 'VulnMatch.Cond.Equals', hintKey: 'VulnMatch.Hint.Cond.Equals' },
        { value: 'not_equals', labelKey: 'VulnMatch.Cond.NotEquals', hintKey: 'VulnMatch.Hint.Cond.NotEquals' },
        { value: 'starts_with', labelKey: 'VulnMatch.Cond.StartsWith', hintKey: 'VulnMatch.Hint.Cond.StartsWith' },
        { value: 'ends_with', labelKey: 'VulnMatch.Cond.EndsWith', hintKey: 'VulnMatch.Hint.Cond.EndsWith' },
        { value: 'contains_all', labelKey: 'VulnMatch.Cond.ContainsAll', hintKey: 'VulnMatch.Hint.Cond.ContainsAll' },
        { value: 'contains_any', labelKey: 'VulnMatch.Cond.ContainsAny', hintKey: 'VulnMatch.Hint.Cond.ContainsAny' },
        { value: 'length_gt', labelKey: 'VulnMatch.Cond.LengthGt', hintKey: 'VulnMatch.Hint.Cond.LengthGt' },
        { value: 'length_lt', labelKey: 'VulnMatch.Cond.LengthLt', hintKey: 'VulnMatch.Hint.Cond.LengthLt' },
    ],
    // 正则：引擎只认"取反"两个值，其余一律按命中处理
    regex: [
        { value: 'match', labelKey: 'VulnMatch.Cond.Match', hintKey: 'VulnMatch.Hint.Cond.Match' },
        { value: 'not_match', labelKey: 'VulnMatch.Cond.NotMatch', hintKey: 'VulnMatch.Hint.Cond.NotMatch' },
    ],
    hex: [
        { value: 'contains', labelKey: 'VulnMatch.Cond.Contains', hintKey: 'VulnMatch.Hint.Cond.HexContains' },
        { value: 'not_contains', labelKey: 'VulnMatch.Cond.NotContains', hintKey: 'VulnMatch.Hint.Cond.HexNotContains' },
    ],
    // 状态码：引擎按数字字符串走文本比对（比大小没有意义，只留等于/不等于）
    status: [
        { value: 'equals', labelKey: 'VulnMatch.Cond.Equals', hintKey: 'VulnMatch.Hint.Cond.StatusEquals' },
        { value: 'not_equals', labelKey: 'VulnMatch.Cond.NotEquals', hintKey: 'VulnMatch.Hint.Cond.StatusNotEquals' },
    ],
    // 表达式：Condition 不参与判定（整条表达式求值为真即命中），只留一个值以免误导
    expr: [
        { value: 'expr', labelKey: 'VulnMatch.Cond.CustomExpr', hintKey: 'VulnMatch.Hint.Cond.ExprOnly' },
    ],
    // 耗时比对：基线比对两条（需要基线包）+ 固定阈值两条（阈值都来自对比值）
    time: [
        { value: 'gt_baseline', labelKey: 'VulnMatch.Cond.GtBaseline', hintKey: 'VulnMatch.Hint.Cond.GtBaseline' },
        { value: 'lt_baseline', labelKey: 'VulnMatch.Cond.LtBaseline', hintKey: 'VulnMatch.Hint.Cond.LtBaseline' },
        { value: 'gt_ms', labelKey: 'VulnMatch.Cond.GtMs', hintKey: 'VulnMatch.Hint.Cond.GtMs' },
        { value: 'lt_ms', labelKey: 'VulnMatch.Cond.LtMs', hintKey: 'VulnMatch.Hint.Cond.LtMs' },
    ],
    // 相似度比对（2026-10-22）：两个响应包互比，阈值来自对比值（百分比），都需要选基线包
    similarity: [
        { value: 'similarity_lt', labelKey: 'VulnMatch.Cond.SimilarityLt', hintKey: 'VulnMatch.Hint.Cond.SimilarityLt' },
        { value: 'similarity_gt', labelKey: 'VulnMatch.Cond.SimilarityGt', hintKey: 'VulnMatch.Hint.Cond.SimilarityGt' },
    ],
    // 反连：收到回连即命中，Condition 不参与判定
    oob: [
        { value: 'gt_baseline', labelKey: 'VulnMatch.Cond.OobHit', hintKey: 'VulnMatch.Hint.Cond.OobHit' },
    ],
    // XSS 判断（2026-12-22）：解析响应 HTML DOM，只有随机标记落在可执行上下文才命中
    xss: [
        { value: 'xss', labelKey: 'VulnMatch.Cond.XSS', hintKey: 'VulnMatch.Hint.Cond.XSS' },
    ],
}

/** 各匹配方式的默认判定条件（切换类型时当前值不合法则回落到它） */
export const CONDITION_DEFAULT: Record<string, string> = {
    text: 'contains', regex: 'match', hex: 'contains', status: 'equals', expr: 'expr', time: 'gt_baseline',
    similarity: 'similarity_lt', oob: 'gt_baseline', xss: 'xss',
}

/** 条件值 → 标签键（存量模版里出现白名单外的条件时兜底显示，不改写数据） */
export const CONDITION_LABEL_KEYS: Record<string, string> = {
    contains: 'VulnMatch.Cond.Contains', not_contains: 'VulnMatch.Cond.NotContains',
    equals: 'VulnMatch.Cond.Equals', not_equals: 'VulnMatch.Cond.NotEquals',
    starts_with: 'VulnMatch.Cond.StartsWith', ends_with: 'VulnMatch.Cond.EndsWith',
    contains_all: 'VulnMatch.Cond.ContainsAll', contains_any: 'VulnMatch.Cond.ContainsAny',
    length_gt: 'VulnMatch.Cond.LengthGt', length_lt: 'VulnMatch.Cond.LengthLt',
    length_gte: 'VulnMatch.Cond.LengthGte', length_lte: 'VulnMatch.Cond.LengthLte',
    match: 'VulnMatch.Cond.Match', not_match: 'VulnMatch.Cond.NotMatch',
    expr: 'VulnMatch.Cond.CustomExpr',
    gt_baseline: 'VulnMatch.Cond.GtBaseline', lt_baseline: 'VulnMatch.Cond.LtBaseline',
    gt_ms: 'VulnMatch.Cond.GtMs', lt_ms: 'VulnMatch.Cond.LtMs',
    similarity_lt: 'VulnMatch.Cond.SimilarityLt', similarity_gt: 'VulnMatch.Cond.SimilarityGt',
    xss: 'VulnMatch.Cond.XSS',
}

/** 条件值 → 提示键（兜底用；正常路径由选项自带 hintKey） */
export const CONDITION_HINT_KEYS: Record<string, string> = {
    contains: 'VulnMatch.Hint.Cond.Contains', not_contains: 'VulnMatch.Hint.Cond.NotContains',
    equals: 'VulnMatch.Hint.Cond.Equals', not_equals: 'VulnMatch.Hint.Cond.NotEquals',
    starts_with: 'VulnMatch.Hint.Cond.StartsWith', ends_with: 'VulnMatch.Hint.Cond.EndsWith',
    contains_all: 'VulnMatch.Hint.Cond.ContainsAll', contains_any: 'VulnMatch.Hint.Cond.ContainsAny',
    length_gt: 'VulnMatch.Hint.Cond.LengthGt', length_lt: 'VulnMatch.Hint.Cond.LengthLt',
    match: 'VulnMatch.Hint.Cond.Match', not_match: 'VulnMatch.Hint.Cond.NotMatch',
    expr: 'VulnMatch.Hint.Cond.ExprOnly',
    gt_baseline: 'VulnMatch.Hint.Cond.GtBaseline', lt_baseline: 'VulnMatch.Hint.Cond.LtBaseline',
    gt_ms: 'VulnMatch.Hint.Cond.GtMs', lt_ms: 'VulnMatch.Hint.Cond.LtMs',
    similarity_lt: 'VulnMatch.Hint.Cond.SimilarityLt', similarity_gt: 'VulnMatch.Hint.Cond.SimilarityGt',
    xss: 'VulnMatch.Hint.Cond.XSS',
}

/** 匹配方式提示键（随选中值变化） */
export const MATCH_TYPE_HINT_KEYS: Record<string, string> = {
    text: 'VulnMatch.Hint.MatchType.Text', regex: 'VulnMatch.Hint.MatchType.Regex',
    hex: 'VulnMatch.Hint.MatchType.Hex', status: 'VulnMatch.Hint.MatchType.Status',
    expr: 'VulnMatch.Hint.MatchType.Expr', time: 'VulnMatch.Hint.MatchType.Time',
    similarity: 'VulnMatch.Hint.MatchType.Similarity', oob: 'VulnMatch.Hint.MatchType.Oob',
    xss: 'VulnMatch.Hint.MatchType.XSS',
}

/**
 * 匹配目标：与引擎 `matchTarget` 常量**一一对应**（TestSecScanClient/scanVuln/matcher.go 的 extractTarget）。
 *
 * 为什么要按引擎重排：原先 GUI 列的 `res_all / res_line / req_body / req_header / req_line`
 * 五个取值引擎根本不认识 —— `extractTarget` 落到 default 分支**一律取响应体**，
 * 于是"选完整响应包 / 请求头"实际匹配的是响应体（所见非所判）；反过来引擎支持的
 * `cookie / title / raw_resp` 又选不到（语料里确有 cookie 3 处、raw_resp 1 处，
 * 这些模版打开时目标框是空白）。语料里那 5 个死取值出现 **0 次**，故直接移除。
 */
export const TARGET_RESPONSE_OPTIONS: SelectOption[] = [
    { value: 'body', labelKey: 'VulnMatch.Target.ResponseBody', hintKey: 'VulnMatch.Hint.Target.Body' },
    { value: 'header', labelKey: 'VulnMatch.Target.ResponseHeaders', hintKey: 'VulnMatch.Hint.Target.Header' },
    { value: 'status', labelKey: 'VulnMatch.Target.StatusCode', hintKey: 'VulnMatch.Hint.Target.Status' },
    { value: 'all', labelKey: 'VulnMatch.Target.FullResponse', hintKey: 'VulnMatch.Hint.Target.All' },
    { value: 'raw_resp', labelKey: 'VulnMatch.Target.RawResp', hintKey: 'VulnMatch.Hint.Target.RawResp' },
    { value: 'cookie', labelKey: 'VulnMatch.Target.Cookie', hintKey: 'VulnMatch.Hint.Target.Cookie' },
    { value: 'title', labelKey: 'VulnMatch.Target.Title', hintKey: 'VulnMatch.Hint.Target.Title' },
]

/** 请求侧目标：引擎只声明了 req_url 且 extractTarget 未接分支（实际回落响应体），保留但明确告警 */
export const TARGET_REQUEST_OPTIONS: SelectOption[] = [
    { value: 'req_url', labelKey: 'VulnMatch.Target.RequestUrl', hintKey: 'VulnMatch.Hint.Target.ReqUrl' },
]

/** 引擎认识的全部匹配目标（护栏据此比对两侧，防再次漂移） */
export const KNOWN_TARGETS: string[] = [...TARGET_RESPONSE_OPTIONS, ...TARGET_REQUEST_OPTIONS].map((o) => String(o.value))

/** 当前目标是否被引擎认识（不认识 ⇒ 引擎按响应体处理） */
export function isKnownTarget(v: unknown): boolean {
    return KNOWN_TARGETS.includes(String(v ?? '').trim().toLowerCase())
}

/**
 * 匹配目标选项：标准项 + 存量兜底项。
 *
 * 兜底项：模版里存着引擎不认识的取值（如旧 GUI 写下的 `res_line`）时，
 * 原样列出来（labelKey 空 ⇒ 显示原始值），让用户看得见并能改掉 —— 而不是显示空白、
 * 一保存就被静默改写。
 */
export function buildTargetOptions(currentValue: unknown): { response: SelectOption[]; request: SelectOption[] } {
    const response = [...TARGET_RESPONSE_OPTIONS]
    const cur = String(currentValue ?? '').trim().toLowerCase()
    if (cur && !isKnownTarget(cur)) response.push({ value: cur, labelKey: '' })
    return { response, request: TARGET_REQUEST_OPTIONS }
}

/** 匹配目标提示：基础说明 + 当前选中部位的含义（未知取值额外说明"引擎按响应体处理"） */
export function targetHintParts(currentValue: unknown): HintParts {
    const cur = String(currentValue ?? '').trim().toLowerCase()
    const opt = [...TARGET_RESPONSE_OPTIONS, ...TARGET_REQUEST_OPTIONS].find((o) => o.value === cur)
    if (!opt) {
        return { baseKey: 'VulnMatch.Hint.Target.Base', curKey: 'VulnMatch.Hint.Target.Legacy', params: { v: cur || '—' } }
    }
    return { baseKey: 'VulnMatch.Hint.Target.Base', curKey: opt.hintKey }
}

/** 规范化匹配方式（未知值按文本查找处理） */
export function normMatchType(v: unknown): string {
    const mt = String(v ?? '').trim().toLowerCase()
    return CONDITION_OPTIONS[mt] ? mt : 'text'
}

/** 规范化判定条件（只做 trim + 小写，不改语义） */
export function normCondition(v: unknown): string {
    return String(v ?? '').trim().toLowerCase()
}

/** 某匹配方式的默认判定条件 */
export function defaultConditionFor(matchType: unknown): string {
    return CONDITION_DEFAULT[normMatchType(matchType)] || 'contains'
}

/** 请求包数量（至少 1：下拉框永远要有内容可选） */
export function normalizeRequestCount(n: unknown): number {
    const v = Number(n)
    if (!Number.isFinite(v) || v <= 0) return 1
    return Math.floor(v)
}

/**
 * 作用范围选项：ALL + 仅第 1..N 个包（N = 请求包数量）+ 仅最后一个包。
 *
 * 为什么动态生成：原先写死 10 项，无论 POC 有几个请求包都摆出"仅第 1..10 个包"，
 * 用户很容易选到根本不存在的包（引擎会按"最后一个包"兜底，判定与界面所见不符）。
 *
 * matchType='similarity' 时**不提供 ALL**：相似度比对必须是一对明确的包（目标包 + 基线包），
 * 引擎对 -100 直接判为缺失（不命中）。存量规则里已存 -100 时仍原样列出并标注"不支持"，
 * 避免下拉框空白、一保存就被静默改写。
 */
export function buildScopeOptions(requestCount: unknown, currentValue: unknown, matchType?: unknown): SelectOption[] {
    const n = normalizeRequestCount(requestCount)
    const isSimilarity = matchType !== undefined && normMatchType(matchType) === 'similarity'
    const opts: SelectOption[] = []
    if (!isSimilarity) opts.push({ value: RESULT_SCOPE_ALL, labelKey: 'VulnMatch.Scope.All' })
    for (let i = 1; i <= n; i++) {
        opts.push({ value: i - 1, labelKey: 'VulnMatch.OnlyNthPacket', labelParams: { n: i } })
    }
    opts.push({ value: RESULT_SCOPE_LAST, labelKey: 'VulnMatch.Field.LastPacket' })
    // 存量/手写 YAML 可能存着越界或其它负值：补一个同语义选项，
    // 避免下拉框显示空白、保存时把值悄悄改掉（引擎对越界与负值一律按"最后一个包"处理）
    const cur = Number(currentValue)
    if (Number.isFinite(cur) && !opts.some((o) => o.value === cur)) {
        if (cur === RESULT_SCOPE_ALL) opts.unshift({ value: cur, labelKey: 'VulnMatch.Scope.AllUnsupported' })
        else if (cur >= 0) opts.push({ value: cur, labelKey: 'VulnMatch.OnlyNthPacket', labelParams: { n: cur + 1 } })
        else opts.push({ value: cur, labelKey: 'VulnMatch.Field.LastPacket' })
    }
    return opts
}

/** 基线包选项：仅第 1..N 个包（越界/负值同样按"最后一个包"补一个同语义选项） */
export function buildBaselineOptions(requestCount: unknown, currentValue: unknown): SelectOption[] {
    const n = normalizeRequestCount(requestCount)
    const opts: SelectOption[] = []
    for (let i = 1; i <= n; i++) {
        opts.push({ value: i - 1, labelKey: 'VulnMatch.OnlyNthPacket', labelParams: { n: i } })
    }
    const cur = Number(currentValue)
    if (Number.isFinite(cur) && !opts.some((o) => o.value === cur)) {
        if (cur >= 0) opts.push({ value: cur, labelKey: 'VulnMatch.OnlyNthPacket', labelParams: { n: cur + 1 } })
        else opts.push({ value: cur, labelKey: 'VulnMatch.Field.LastPacket' })
    }
    return opts
}

/**
 * 切到相似度比对时收敛目标包 / 基线包（两个包不能是同一包）。
 *
 * 为什么需要：新规则默认 ResponseIndex=0、BaselineIndex 缺省也是 0 —— 直接切到
 * "相似度比对"会变成"第 1 个包和它自己比"，相似度恒为 100%，similarity_lt 永远不命中，
 * 而且界面上看不出哪里错了。这里给出一个可用默认：
 *   · 基线包优先保留用户已选的合法值，否则取第 1 个包（"未注入/未绕过"的常规位置）；
 *   · 目标包无效 / 是 ALL / 与基线包重合时，取"最后一个包"（多步 POC 的绕过请求通常在最后）。
 * 单包 POC 无法错开时原样返回（此时相似度必然 100%，由提示文案说明需要两个包）。
 */
export function normalizeSimilarityIndexes(
    responseIndex: unknown,
    baselineIndex: unknown,
    requestCount: unknown,
): { responseIndex: number; baselineIndex: number } {
    const n = normalizeRequestCount(requestCount)
    let t = Number(responseIndex)
    if (!Number.isFinite(t) || t === RESULT_SCOPE_ALL || t >= n) {
        t = n > 1 ? RESULT_SCOPE_LAST : 0
    }
    let b = Number(baselineIndex)
    if (!Number.isFinite(b) || b < 0 || b >= n) b = 0
    const targetResolved = t < 0 ? n - 1 : t
    if (targetResolved === b && n > 1) {
        if (t === 0) {
            // 典型默认组合（目标=第1包、基线=第1包）：把**目标**挪到最后一个包，
            // 保持"第 1 包是正常请求基线"的直觉
            t = RESULT_SCOPE_LAST
        } else {
            // 用户明确选了目标包且与基线撞车：保留目标，把基线挪开（优先第 1 包）
            b = targetResolved === 0 ? 1 : 0
        }
    }
    return { responseIndex: t, baselineIndex: b }
}

/**
 * 判定条件选项：白名单 + 存量值兜底。
 *
 * 兜底那条为什么必要：存量模版里的组合（如 oob + contains）不在白名单里，
 * 直接过滤会让下拉框显示空白，用户一保存就把条件改成了别的值 —— 判定口径被静默改写。
 */
export function conditionOptionsFor(matchType: unknown, currentCondition: unknown): SelectOption[] {
    const allowed = CONDITION_OPTIONS[normMatchType(matchType)] || CONDITION_OPTIONS.text
    const cur = normCondition(currentCondition)
    if (cur && !allowed.some((o) => o.value === cur)) {
        return [...allowed, { value: cur, labelKey: CONDITION_LABEL_KEYS[cur] || '' }]
    }
    return allowed
}

/** 判定条件是否属于该匹配方式（切换匹配方式时用它决定要不要回落默认值） */
export function isConditionAllowed(matchType: unknown, condition: unknown): boolean {
    const allowed = CONDITION_OPTIONS[normMatchType(matchType)] || []
    const cur = normCondition(condition)
    return allowed.some((o) => o.value === cur)
}

/** 耗时比对里的"基线比对"（需要选基线包；固定阈值那两条不需要） */
export function isBaselineCompareCondition(matchType: unknown, condition: unknown): boolean {
    const mt = normMatchType(matchType)
    // 相似度比对（2026-10-22）两条条件都是"目标包 vs 基线包"，都需要选基线包
    if (mt === 'similarity') return true
    if (mt !== 'time') return false
    const cur = normCondition(condition)
    return cur === 'gt_baseline' || cur === 'lt_baseline'
}

/** 耗时比对里的固定阈值条件（gt_ms / lt_ms，不看基线） */
export function isAbsoluteMsCondition(condition: unknown): boolean {
    const cur = normCondition(condition)
    return cur === 'gt_ms' || cur === 'lt_ms'
}

/** 作用范围提示：基础说明 + 当前选中项的含义 */
export function scopeHintParts(requestCount: unknown, currentValue: unknown, matchType?: unknown): HintParts {
    const n = normalizeRequestCount(requestCount)
    const cur = Number(currentValue)
    if (cur === RESULT_SCOPE_ALL) {
        // 相似度比对必须是一对明确的包：ALL 在引擎侧按"缺失"处理（不命中）
        if (matchType !== undefined && normMatchType(matchType) === 'similarity') {
            return { baseKey: 'VulnMatch.Hint.Scope.Base', curKey: 'VulnMatch.Hint.Scope.Cur.AllUnsupported' }
        }
        return { baseKey: 'VulnMatch.Hint.Scope.Base', curKey: 'VulnMatch.Hint.Scope.Cur.All' }
    }
    if (cur === RESULT_SCOPE_LAST) return { baseKey: 'VulnMatch.Hint.Scope.Base', curKey: 'VulnMatch.Hint.Scope.Cur.Last' }
    if (Number.isFinite(cur) && cur >= 0 && cur < n) {
        return { baseKey: 'VulnMatch.Hint.Scope.Base', curKey: 'VulnMatch.Hint.Scope.Cur.Nth', params: { n: cur + 1 } }
    }
    return { baseKey: 'VulnMatch.Hint.Scope.Base', curKey: 'VulnMatch.Hint.Scope.Cur.OutOfRange', params: { n: cur } }
}

/** 匹配方式提示：基础说明 + 当前选中方式的含义 */
export function matchTypeHintParts(matchType: unknown): HintParts {
    const mt = normMatchType(matchType)
    return { baseKey: 'VulnMatch.Hint.MatchType.Base', curKey: MATCH_TYPE_HINT_KEYS[mt] || MATCH_TYPE_HINT_KEYS.text }
}

/** 判定条件提示：基础说明 + 当前选中条件的判定口径 */
export function conditionHintParts(matchType: unknown, condition: unknown): HintParts {
    const cur = normCondition(condition)
    const opt = conditionOptionsFor(matchType, cur).find((o) => o.value === cur)
    const curKey = opt?.hintKey || CONDITION_HINT_KEYS[cur]
    return { baseKey: 'VulnMatch.Hint.Condition', curKey }
}

/** 规则权重提示：基础说明 + 当前 AND/OR 的含义 */
export function logicHintParts(logic: unknown): HintParts {
    const cur = String(logic ?? 'and').trim().toLowerCase()
    return { baseKey: 'VulnMatch.Hint.Logic.Base', curKey: cur === 'or' ? 'VulnMatch.Hint.Logic.Or' : 'VulnMatch.Hint.Logic.And' }
}

/**
 * 对比值输入框的占位提示：按匹配方式/条件给出该填什么（毫秒数 / 长度 / 状态码 / 正则…）。
 *
 * 耗时比对有个兼容点：存量模版把阈值写在 DeltaMs 字段里、对比值留空，
 * 此时占位符直接报出"当前生效阈值"，用户一眼能看到真正在用的数值。
 */
export function contentPlaceholder(matchType: unknown, condition: unknown, content: unknown, deltaMs: unknown): { key: string; params?: Record<string, any> } {
    const mt = normMatchType(matchType)
    const cur = normCondition(condition)
    if (mt === 'time') {
        // 对比值与 DeltaMs 都解析不出数值时才提示"带单位的 DeltaMs"——只要 DeltaMs 有值就是生效阈值
        const dm = Number(deltaMs)
        const blank = String(content ?? '').trim() === ''
        if (blank && Number.isFinite(dm) && dm > 0) return { key: 'VulnMatch.Ph.TimeFromDeltaMs', params: { n: dm } }
        if (isAbsoluteMsCondition(cur)) return { key: 'VulnMatch.Ph.TimeAbs' }
        if (cur === 'lt_baseline') return { key: 'VulnMatch.Ph.TimeDeltaLt' }
        return { key: 'VulnMatch.Ph.TimeDeltaGt' }
    }
    // 相似度比对（2026-10-22）：对比值是百分比阈值（"30" / "30%" / "0.3"）
    if (mt === 'similarity') return { key: 'VulnMatch.Ph.Similarity' }
    if (mt === 'xss') return { key: 'VulnMatch.Ph.XSS' }
    if (cur === 'length_gt' || cur === 'length_lt') return { key: 'VulnMatch.Ph.Length' }
    if (mt === 'status') return { key: 'VulnMatch.Ph.StatusCode' }
    if (mt === 'hex') return { key: 'VulnMatch.Ph.Hex' }
    if (mt === 'regex') return { key: 'VulnMatch.Ph.Regex' }
    return { key: 'VulnMatch.Ph.Condition' }
}
