/**
 * trafficFilter.ts
 * 流量包过滤纯函数库
 * 用法：filterTraffic(row, filterSettings) => boolean (true = 显示该行)
 *
 * 过滤顺序（AND逻辑，任一不通过即隐藏）：
 *   1. MIME/扩展类型过滤
 *   2. 返回状态码过滤
 *   3. URL扩展名过滤（仅显示 / 不显示）
 *   4. 关键词搜索（含正则、大小写、反向匹配）
 */

// ─────────────────────────────────────────────
// 类型定义
// ─────────────────────────────────────────────

export interface FilterSettings {
    searchText?: string
    regular?: boolean
    caseSensitive?: boolean
    notIncludedInSearch?: boolean

    js?: boolean
    xml?: boolean
    css?: boolean
    html?: boolean
    images?: boolean
    json?: boolean
    text?: boolean
    binary?: boolean

    success?: boolean
    redirect?: boolean
    clientError?: boolean
    serverError?: boolean

    extensionShow?: string
    extensionHide?: string
    extensionShowEnabled?: boolean
    extensionHideEnabled?: boolean

    NotDisplayedFailedAccess?: boolean

    blacklistedDomains?: boolean
    whitelistedDomains?: boolean
}

export interface TrafficRow {
    Domain?: string
    URL?: string
    Url?: string
    Method?: string
    Title?: string
    MIME?: string
    ReqMIME?: string
    ResMIME?: string
    StatusCode?: string
    Proto?: string
    RemoteIp?: string
    TLS?: string

    IsRequestSuccess?: boolean

    RawRequestOriginal?: string
    RawRequestModified?: string
    RawResponseOriginal?: string
    RawResponseModified?: string

    WebSocketSendMessage?: string
    WebSocketResponseMessage?: string

    SSESendText?: string
    SSEResponseMessage?: string
    SSEEventType?: string
    SSEHeader?: string
}

export interface DomainRule {
    isEnabled?: boolean
    isBlacklist?: boolean
    BlackWhiteDomain?: string
}


// ─────────────────────────────────────────────
// MIME 类型映射（MIME 字符串 → 过滤器分类 key）
// ─────────────────────────────────────────────
const MIME_MAP = [
    { key: 'js', patterns: ['javascript', 'x-javascript', 'ecmascript', 'typescript'] },
    { key: 'xml', patterns: ['xml', 'xhtml', 'rss+xml', 'atom+xml'] },
    { key: 'css', patterns: ['css'] },
    { key: 'html', patterns: ['html'] },
    { key: 'images', patterns: ['image/'] },
    { key: 'json', patterns: ['json', 'ld+json'] },
    { key: 'text', patterns: ['text/plain', 'text/csv', 'text/markdown', 'text/yaml', 'text/x-'] },
    { key: 'font', patterns: ['font/', 'x-font-'] },
    {
        key: 'binary',
        patterns: [
            'octet-stream', 'pdf', 'zip', 'gzip', 'tar', 'wasm',
            'application/x-executable', 'application/vnd.android.package-archive',
            'application/x-msdownload',
            'application/x-shockwave-flash',
            'video/', 'audio/', 'application/x-rar', 'application/x-7z'
        ]
    },
    { key: 'office', patterns: ['msword', 'vnd.ms-', 'vnd.openxmlformats-'] }
] as const

    function mapExtToType(ext: string): string {
    if (!ext) return 'text'
    const e = ext.toLowerCase().replace('.', '')

    if (['js', 'mjs', 'cjs', 'ts', 'jsx', 'tsx', 'map'].includes(e)) return 'js'
    if (['css', 'scss', 'sass', 'less'].includes(e)) return 'css'
    if (['html', 'htm', 'xhtml', 'asp', 'aspx', 'php', 'jsp'].includes(e)) return 'html'
    if (['json', 'webmanifest'].includes(e)) return 'json'
    if (['xml', 'svg', 'rss', 'atom'].includes(e)) return 'xml'
    if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'ico', 'bmp', 'tiff', 'avif'].includes(e)) return 'images'
    if (['txt', 'csv', 'md', 'log', 'yaml', 'yml', 'conf', 'ini', 'sh', 'bat'].includes(e)) return 'text'

    if (['doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'pdf'].includes(e)) return 'office'

    if ([
        'zip', 'gz', 'tar', 'rar', '7z', 'iso', 'dmg', 'exe', 'msi', 'apk',
        'mp4', 'm4a', 'mov', 'webm', 'mp3', 'wav', 'ogg',
        'woff', 'woff2', 'ttf', 'otf', 'eot',
        'wasm', 'bin', 'dat'
    ].includes(e)) return 'binary'

    return e
}

// ─────────────────────────────────────────────
// MIME 分类
// ─────────────────────────────────────────────
/**
 * 将 MIME 字符串分类为过滤器 key，未命中返回 null
 * @param {string} mime
 * @param {string} URL
 * @returns {string|null}
 */
function classifyMime(mime?: string, URL?: string): string | null {
    if (mime) {
        const lower = mime.toLowerCase().split(';')[0]

        for (const { key, patterns } of MIME_MAP) {
            for (const p of patterns) {
                if (lower.includes(p)) return key
            }
        }
    }

    if (!URL) return null

    try {
        const cleanUrl = URL.split('?')[0].split('#')[0]
        const lastPart = cleanUrl.substring(cleanUrl.lastIndexOf('/') + 1)
        if (!lastPart || !lastPart.includes('.')) return null

        let ext = lastPart.substring(lastPart.lastIndexOf('.') + 1)
        ext = ext.trim().toLowerCase()
        if (!ext) return null

        return mapExtToType(ext)
    } catch {
        return null
    }
}

// ─────────────────────────────────────────────
// URL 扩展名提取
// ─────────────────────────────────────────────
/**
 * 从 URL 中提取文件扩展名（小写，不含点），无扩展名返回空字符串
 * 例：/api/user.do?t=1 => "do"
 *     /page/about      => ""
 *     /img/logo.PNG    => "png"
 * @param {string} url
 * @returns {string}
 */
export function extractExt(url?: string): string {
    if (!url) return ''
    try {
        const path = url.split('?')[0].split('#')[0]
        const seg = path.split('/').pop() || ''
        const dot = seg.lastIndexOf('.')
        if (dot < 0 || dot === seg.length - 1) return ''
        return seg.slice(dot + 1).toLowerCase()
    } catch {
        return ''
    }
}

/**
 * 解析扩展名列表字符串（支持逗号或 | 分隔），返回小写数组
 * @param {string} str  例："aspx,jsp,php" 或 "js|gif|jpg"
 * @returns {string[]}
 */
function parseExtList(str?: string): string[] {
    if (!str) return []
    return str.split(/[,|]/).map(s => s.trim().toLowerCase()).filter(Boolean)
}

// ─────────────────────────────────────────────
// 搜索字段聚合
// ─────────────────────────────────────────────
/**
 * 收集 row 中所有需要参与关键词搜索的字段拼接为一个字符串
 * 只在 searchText 非空时调用，避免性能浪费
 * @param {object} row
 * @returns {string}
 */
function buildSearchTarget(row: TrafficRow): string {
    return [
        row.Domain,
        row.URL || row.Url,
        row.Method,
        row.Title,
        row.MIME,
        row.StatusCode,
        row.Proto,
        row.RemoteIp,
        row.TLS,
        row.RawRequestOriginal,
        row.RawRequestModified,
        row.RawResponseOriginal,
        row.RawResponseModified,
        row.WebSocketSendMessage,
        row.WebSocketResponseMessage,
        row.SSESendText,
        row.SSEResponseMessage,
        row.SSEEventType,
        row.SSEHeader
    ].filter(Boolean).join('\n')
}

// ─────────────────────────────────────────────
// 关键词匹配
// ─────────────────────────────────────────────
/**
 * 关键词匹配，支持正则、大小写、反向
 * @param {object} row
 * @param {object} cfg  FilterSettings
 * @returns {boolean}  true = 通过（显示）
 */
export function matchKeyword(row: TrafficRow, cfg: FilterSettings): boolean {
    const keyword = cfg.searchText
    if (!keyword || keyword.trim() === '') return true

    const target = buildSearchTarget(row)

    let matched = false

    try {
        if (cfg.regular) {
            const flags = cfg.caseSensitive ? '' : 'i'
            const re = new RegExp(keyword, flags)
            matched = re.test(target)
        } else {
            matched = cfg.caseSensitive
                ? target.includes(keyword)
                : target.toLowerCase().includes(keyword.toLowerCase())
        }
    } catch {
        matched = target.toLowerCase().includes(keyword.toLowerCase())
    }

    return cfg.notIncludedInSearch ? !matched : matched
}

// ─────────────────────────────────────────────
// 主过滤函数
// ─────────────────────────────────────────────

/**
 * 判断该行是否携带真实抓包报文（被动流量必有原始请求；手动导入的 URL 只有地址、
 * 没有任何报文字段）。用于区分"访问过但失败"与"从未访问（手动导入）"。
 */
export function hasCapturedPacket(row: TrafficRow): boolean {
    const req = String(row.RawRequestOriginal || '')
    const res = String(row.RawResponseOriginal || '')
    return req.trim() !== '' || res.trim() !== ''
}

/**
 * 判断一条流量记录是否应该显示
 *
 * @param {object} row              流量数据行，字段参考 HttpTaskListTableData 的结构
 * @param {object} filterSettings   webTaskConf.FilterSettings
 * @param {Array<Object>} DefDomainListBlackWhiteArr    黑白名单域名列表启用的规则数组
 * @returns {boolean}               true = 显示；false = 隐藏
 */
export function filterTraffic(
    row: TrafficRow,
    DefDomainListBlackWhiteArr: DomainRule[],
    filterSettings: FilterSettings
): boolean {

    const s = filterSettings

    if (s.NotDisplayedFailedAccess === true) {
        // 「不显示无法访问」只隐藏**真实访问过且失败**的流量（被动抓包必有原始请求报文）。
        // 手动导入的 URL（「添加URL」批量导入，控制器只存了地址、没有任何原始报文）从未被
        // 访问过，IsRequestSuccess 是零值 false —— 不能按"无法访问"隐藏，否则编辑任务时
        // 纯手动 URL 的任务整个列表被滤空（2026-10-23 用户报障）。
        if (row.IsRequestSuccess === false && hasCapturedPacket(row)) return false
    }

    const allTypeChecked =
        s.js && s.xml && s.css && s.html &&
        s.images && s.json && s.text && s.binary

    // 手动导入的 URL 没有 MIME 元数据（从未抓包，ReqMIME/ResMIME 恒为空），"按类型过滤"
    // 对它没有意义——用户取消勾选任一类型时不应把手动 URL 一并隐藏（与「不显示无法访问」
    // 同一豁免原则：访问状态/类型过滤只对真实抓包流量生效，2026-10-24）。
    if (!allTypeChecked && hasCapturedPacket(row)) {
        const reqKey = classifyMime(row.ReqMIME, row.URL)
        const resKey = classifyMime(row.ResMIME, row.URL)

        const reqMatch = reqKey && (s as any)[reqKey]
        const resMatch = resKey && (s as any)[resKey]

        if (!reqMatch && !resMatch) return false
    }

    const statusFlags = [s.success, s.redirect, s.clientError, s.serverError]
    const allChecked = statusFlags.every(Boolean)

    if (!allChecked) {
        const code = parseInt(row.StatusCode || '', 10)
        if (!isNaN(code)) {
            const pass =
                (code >= 200 && code < 300 && s.success) ||
                (code >= 300 && code < 400 && s.redirect) ||
                (code >= 400 && code < 500 && s.clientError) ||
                (code >= 500 && s.serverError)

            if (!pass) return false
        }
    }

    const url = row.URL || ''
    const ext = extractExt(url)

    const showExts = parseExtList(s.extensionShow)
    if (s.extensionShowEnabled && showExts.length > 0 && ext !== '') {
        if (!showExts.includes(ext)) return false
    }

    const hideExts = parseExtList(s.extensionHide)
    if (s.extensionHideEnabled && hideExts.length > 0 && ext !== '') {
        if (hideExts.includes(ext)) return false
    }

    if (!matchKeyword(row, s)) return false

    if (row.Domain !== '') {
        if (Array.isArray(DefDomainListBlackWhiteArr) && DefDomainListBlackWhiteArr.length > 0) {
            if (filterSettings.blacklistedDomains) {
                if (matchDomain(row.Domain, DefDomainListBlackWhiteArr, true)) return false
            }

            if (filterSettings.whitelistedDomains) {
                return matchDomain(row.Domain, DefDomainListBlackWhiteArr, false)
            }
        }
    }

    return true
}

// ─────────────────────────────────────────────
// 批量过滤
// ─────────────────────────────────────────────
/**
 * 过滤整个数组，返回通过的行（原始引用，不复制）
 * 注意：此函数在 computed 外调用时是同步的，在 computed 内 Vue 会自动缓存结果
 *
 * @param {object[]} rows
 * @param {object}   filterSettings
 * @param {object}   webTaskConf
 * @returns {object[]}
 */
export function filterTrafficList(
    rows: TrafficRow[],
    webTaskConf: any,
    filterSettings: FilterSettings
): TrafficRow[] {

    if (!rows || rows.length === 0) return rows

    const DefDomainListBlackWhiteArr = getEnabledRules(webTaskConf.DefDomainListBlackWhite)

    return rows.filter(row =>
        filterTraffic(row, DefDomainListBlackWhiteArr, filterSettings)
    )
}

// ─────────────────────────────────────────────
// 黑白名单
// ─────────────────────────────────────────────
//匹配黑白名单域名列表启用的规则
function getEnabledRules(list: DomainRule[]): DomainRule[] {
    if (!Array.isArray(list)) return []
    return list.filter(item => item.isEnabled === true)
}

/**
 * 提取纯域名（去协议、端口、路径）
 */
function extractHost(url: string): string {
    if (!url) return ''

    try {
        const u = new URL(url.includes('://') ? url : 'http://' + url)
        return u.hostname.toLowerCase()
    } catch {
        return url
            .replace(/^https?:\/\//i, '')
            .split('/')[0]
            .split(':')[0]
            .toLowerCase()
    }
}

/**
 * 编译规则（只做一次，提高性能）
 */
function compileRules(rules: DomainRule[], targetIsBlacklist: boolean) {
    return rules
        .filter(r => r.isEnabled && r.isBlacklist === targetIsBlacklist)
        .map(r => {
            const raw = (r.BlackWhiteDomain || '').toLowerCase().trim()

            const startsWithStar = raw.startsWith('*')
            const endsWithStar = raw.endsWith('*')

            let core = raw.replace(/^\*/, '').replace(/\*$/, '')

            let type: 'exact' | 'contains' | 'prefix' | 'suffix' = 'exact'
            if (startsWithStar && endsWithStar) type = 'contains'
            else if (startsWithStar) type = 'suffix'
            else if (endsWithStar) type = 'prefix'

            return { type, core }
        })
}
/**
 * 单条规则匹配
 */
function matchRule(host: string, rule: { type: string; core: string }): boolean {
    switch (rule.type) {
        case 'contains': return host.includes(rule.core)
        case 'suffix': return host.endsWith(rule.core)
        case 'prefix': return host.startsWith(rule.core)
        case 'exact': return host === rule.core
        default: return false
    }
}

/**
 * 黑白名单匹配：判断 URL 是否命中规则
 *
 * @param {string} url 需要匹配的 URL
 * @param {Array<Object>} rules 规则数组
 * @param {string} rules[].BlackWhiteDomain 匹配规则（支持 * 通配符）
 * @param {boolean} rules[].isBlacklist 是否黑名单
 * @param {boolean} rules[].isEnabled 是否启用
 * @param {boolean} isBlacklist true=只匹配黑名单，false=只匹配白名单
 *
 * @returns {boolean} 是否命中规则
 */
export function matchDomain(
    url: string,
    rules: DomainRule[],
    isBlacklist: boolean
): boolean {

    const host = extractHost(url)
    if (!host) return false

    const compiled = compileRules(rules, isBlacklist)

    for (let i = 0; i < compiled.length; i++) {
        if (matchRule(host, compiled[i])) return true
    }

    return false
}