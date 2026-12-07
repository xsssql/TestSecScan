/**
 * bruteForce/bruteTemplate.ts —— 报文模板：变量 token 解析 / 渲染 / 目标解析 / 关键字匹配（2026-10-05 新增）
 *
 * 变量占位符：`§名字§`（U+00A7，与 Burp 的 payload 标记同款字符）。
 * 同一名字出现多次 → 渲染时全部替换为同一个值。
 *
 * 纯逻辑层，单测见 tests/bruteForce.test.ts。
 */

import type { BruteKeywordItem } from './bruteTypes.ts'
import { FN_KINDS } from './bruteTypes.ts'

/**
 * 变量 token 正则：`§name§`；名字不允许含 § 与换行，最长 200 字符
 * （3.531 起 name 可带内联参数函数部分，如 `S1.v1.int(2,100,1,0)`，64 放宽到 200 容纳 file 路径等长参数）。
 */
export const TOKEN_RE = /§([^§\r\n]{1,200})§/g

export interface TemplateToken {
    name: string
    start: number
    end: number
    raw: string
    /** 变量键：`base.fn(args)` 形式的函数式 token 取 base，普通 token 即 name（3.531） */
    base: string
}

/** 提取模板里的全部变量 token（按出现顺序） */
export function parseTokens(text: string): TemplateToken[] {
    const out: TemplateToken[] = []
    const src = String(text || '')
    TOKEN_RE.lastIndex = 0
    let m: RegExpExecArray | null
    while ((m = TOKEN_RE.exec(src)) !== null) {
        const name = m[1]
        out.push({ name, start: m.index, end: m.index + m[0].length, raw: m[0], base: fnTokenBase(name) })
    }
    return out
}

/** 模板里去重后的变量名（保持出现顺序；函数式 token 取 base） */
export function tokenNames(text: string): string[] {
    const seen = new Set<string>()
    const out: string[] = []
    for (const t of parseTokens(text)) {
        if (!seen.has(t.base)) { seen.add(t.base); out.push(t.base) }
    }
    return out
}

/** 把选区文本包成变量 token（名字做去 § / 去空白处理） */
export function wrapAsToken(name: string): string {
    const clean = String(name || '').replace(/[§\r\n]/g, '').trim() || 'v'
    return `§${clean}§`
}

// ───────────────────── 函数式 token（3.531/3.532）：`§base.fn(args)>>处理段…§` ─────────────────────

export interface FnTokenParts {
    /** 变量键（S1.v1） */
    base: string
    /** 函数名（int / list / …，必须在 FN_KINDS 表内） */
    fn: string
    /** 括号内的原始参数串（2,100,1,0） */
    args: string
    /** 多层处理管道段（3.532）：`>>` 后的各段原文（如 `pre(admin)`、`md5()`），顺序 = 处理链序 */
    pipes: string[]
}

/**
 * 把 token 名拆成 `base.fn(args)>>seg>>seg…`：fn 必须在 FN_KINDS 表内才算函数式，否则返回 null
 * （整串当普通变量名 —— 用户手敲的普通名字含点/括号不受影响）。
 * 解析顺序：先按 `>>` 拆管道段（约束：fn 参数与处理段参数内不得出现 `>>`），再对第一段做
 * fn 解析 —— 贪婪取**最后一个**合法 fn 段（base 自身允许含点，args 允许含 `)`，如 file 路径）。
 */
export function parseFnToken(name: string): FnTokenParts | null {
    const s = String(name || '')
    const segs = s.split('>>')
    const head = segs[0]
    const m = /^(.+)\.([a-zA-Z]+)\((.*)\)$/.exec(head)
    if (!m) return null
    if (!(m[2] in FN_KINDS)) return null
    return { base: m[1], fn: m[2], args: m[3], pipes: segs.slice(1) }
}

/** token 名 → 变量键（函数式取 base，普通名原样） */
export function fnTokenBase(name: string): string {
    return parseFnToken(name)?.base ?? name
}

/** 生成一个未被占用的变量名（v1 / v2 …） */
export function nextVarName(existing: string[]): string {
    const used = new Set(existing)
    let i = 1
    while (used.has(`v${i}`)) i++
    return `v${i}`
}

/** 3.518 步号前缀（`S1.名字`，S1 = 步骤 1）只是「设为变量」的**内部作用域名**，不是原始数据
 *  本身 —— 还原/回填时必须剥掉，否则取消变量后报文里残留 `S1.`/`S2.` 破坏原文（3.520 修复） */
export function stripScopePrefix(name: string): string {
    const m = /^S\d+\.(.+)$/.exec(String(name || ''))
    return m ? m[1] : name
}

/**
 * 把模板里**所有** `§名字§` 还原成名字本身（"清空变量"用，3.505）。
 *
 * 为什么要回填名字而不是抹成空串：3.498 起「设为变量」把选中的文本原地变成 `§原文§`，
 * token 名就是原始数据本身 —— 回填名字即还原原文（`user=§admin§` → `user=admin`）；
 * 抹成空串会把用户原本的数据无痕清掉（3.505 修复的用户反馈）。
 * 手动插入的 token（§§ 里现起的名字）回填的则是变量名 —— 至少让被移除的内容可见可改。
 * 3.518 起带步号前缀的 token（`§S1.admin§`）回填剥前缀的 `admin`（3.520）。
 */
export function unwrapTokens(text: string): string {
    return String(text || '').replace(TOKEN_RE, (_all, name: string) => stripScopePrefix(fnTokenBase(name)))
}

/**
 * 把模板里指定变量键（base）的 `§名字§` 还原成名字本身（删除单个变量用，3.505）。
 * 3.531：函数式 token 带 `.fn(args)` 部分，必须按正则整体匹配（含函数部分）后还原 base，
 * 否则 `§S1.v1.int(2,100,1,0)§` 会因 split(`§S1.v1§`) 找不到而删不掉。
 */
export function unwrapToken(text: string, name: string): string {
    const base = String(name || '')
    if (!base) return String(text || '')
    const re = new RegExp('§' + escapeRe(base) + '(?:\\.[a-zA-Z]+\\([^§]{0,240}\\))?§', 'g')
    return String(text || '').replace(re, stripScopePrefix(base))
}

/** 正则元字符转义（动态拼 token 正则用） */
function escapeRe(s: string): string {
    return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/**
 * 变量改名：把模板里 base 的 token（含函数式变体）换成新 base，**保留函数部分** ——
 * `§S1.old.int(2,100,1,0)§` → `§S1.new.int(2,100,1,0)§`（3.531）。
 */
export function renameTokenInTemplate(text: string, oldBase: string, newBase: string): string {
    const re = new RegExp('§' + escapeRe(oldBase) + '(\\.[a-zA-Z]+\\([^§]{0,240}\\))?§', 'g')
    return String(text || '').replace(re, `§${newBase}$1§`)
}

/**
 * 把报文模板的请求目标改写为新的 host[:port]（3.523，数据包页签 Host 标签双击编辑用）。
 * 请求行是绝对 URL 时更新其 authority（保留 scheme/path 与 HTTP 版本）；
 * 无论哪种形式都同步更新 Host 头（无则插入到请求行之后）。
 * 端口为该协议默认端口（HTTP 80 / HTTPS 443）时按浏览器惯例不写入 Host。
 * 返回 LF 文本（编辑器 getValue 同口径，避免 CRLF 触发同步循环）。
 */
export function applyHostToTemplate(template: string, host: string, port: number, isHttps: boolean): string {
    const clean = String(host || '').replace(/\s/g, '')
    if (!clean) return template
    const defaultPort = isHttps ? 443 : 80
    const authority = port && port !== defaultPort ? `${clean}:${port}` : clean
    const src = toLf(String(template || ''))
    const lines = src.split('\n')

    // ① 请求行：绝对 URL 形式（GET http://host:port/path HTTP/1.1）→ 替换 authority
    const req = lines[0] || ''
    const m = req.match(/^([A-Za-z]+)[ \t]+(\S+)([ \t]+HTTP\/[\d.]+)?[ \t]*$/)
    if (m) {
        const abs = m[2].match(/^([a-zA-Z][\w+.-]*):\/\/([^/?#]*)(.*)$/)
        if (abs) lines[0] = `${m[1]} ${abs[1].toLowerCase()}://${authority}${abs[3]}${m[3] || ' HTTP/1.1'}`
    }

    // ② Host 头：替换（大小写不敏感找第一个头区里的 Host 行）或插入到请求行后
    let hostIdx = -1
    for (let i = 1; i < lines.length; i++) {
        if (lines[i].trim() === '') break
        if (/^host[ \t]*:/i.test(lines[i])) { hostIdx = i; break }
    }
    if (hostIdx >= 0) lines[hostIdx] = `Host: ${authority}`
    else lines.splice(1, 0, `Host: ${authority}`)

    return lines.join('\n')
}

/**
 * 归一「真实连接地址」（2026-12-03，Host 标签改为连接地址语义用）。
 *
 * 来源字段（载荷 Domain / pkt.targetHost / 步骤 targetHost）可能带着 scheme、路径、userinfo
 * （如 `http://admin@x.com:8080/a`）——直接当连接目标会把整串塞给 socket。
 * 这里统一剥成 `host[:port]`（端口必须纯数字，否则整体判非法返回空串）。
 */
export function normalizeConnectHost(input: string): string {
    let s = String(input || '').trim()
    if (!s) return ''
    s = s.replace(/^[a-zA-Z][\w+.-]*:\/\//, '')
    s = s.split(/[/?#]/)[0]
    s = s.replace(/^.*@/, '')
    if (!s) return ''
    const idx = s.lastIndexOf(':')
    if (idx > 0 && !/^\d{1,5}$/.test(s.slice(idx + 1))) return ''
    return s
}

/**
 * 解析"域名[:端口]"编辑串（3.523，Host 标签双击编辑的输入）：剥 http:// https:// 前缀，
 * 按最后一个冒号拆端口（仅纯数字才算端口，域名里的冒号安全起见整体当主机名处理）。
 * @returns 非法（空主机名）返回 null
 */
export function parseHostPort(input: string): { host: string; port: number } | null {
    let s = String(input || '').trim().replace(/^[a-zA-Z][\w+.-]*:\/\//, '').replace(/\/.*$/, '')
    if (!s) return null
    let port = 0
    const at = s.lastIndexOf(':')
    if (at > 0 && /^\d{1,5}$/.test(s.slice(at + 1))) {
        port = Number(s.slice(at + 1))
        if (port < 1 || port > 65535) return null
        s = s.slice(0, at)
    }
    if (!s) return null
    return { host: s, port }
}

/**
 * 渲染模板：把 `§name§` 换成对应值。
 * @param values 变量名 → 值
 * @param urlEncode 是否对值做 URL 编码（"请求Payload自动URL编码"）
 * @returns text 渲染结果；missing 模板里存在但没给值的变量名
 */
export function renderTemplate(
    template: string,
    values: Record<string, string>,
    urlEncode = false,
): { text: string; missing: string[] } {
    const src = String(template || '')
    const missing: string[] = []
    const seen = new Set<string>()
    const text = src.replace(TOKEN_RE, (_all, name: string) => {
        // 3.531：函数式 token（base.fn(args)）按 base 查值 —— 参数只决定载荷源，替换行为与普通 token 一致
        const base = fnTokenBase(name)
        if (!(base in values)) {
            if (!seen.has(base)) { seen.add(base); missing.push(base) }
            return _all
        }
        const raw = String(values[base] ?? '')
        return urlEncode ? encodeURIComponent(raw) : raw
    })
    return { text, missing }
}

/** 报文文本换行统一成 CRLF（HTTP 线格式；发送前调用） */
export function toCrlf(text: string): string {
    return String(text || '').replace(/\r\n/g, '\n').replace(/\r/g, '\n').replace(/\n/g, '\r\n')
}

/** 报文换行统一成 LF（编辑器/展示用） */
export function toLf(text: string): string {
    return String(text || '').replace(/\r\n/g, '\n').replace(/\r/g, '\n')
}

export interface RequestTarget {
    method: string
    /** 请求行里的目标（path 或绝对 URL） */
    target: string
    /** Host 头里的主机名（不含端口） */
    host: string
    /** 端口 = 显式端口 || 协议默认端口（443/80）；是否显式看 explicitPort */
    port: number
    /** 报文里是否写了显式端口（Host 头或绝对 URL 上带 :端口） */
    explicitPort: boolean
    isHttps: boolean
    /** 拼好的连接串 host:port */
    connectHost: string
}

/**
 * 从原始报文中解析连接目标（Host 头 + 端口；无端口按协议补 80/443）。
 * 请求行写绝对 URL 时以它为准（效果同真实客户端）。
 */
export function parseRequestTarget(requestText: string, defaultHttps = false): RequestTarget {
    const text = toLf(requestText)
    const lines = text.split('\n')
    const reqLine = (lines[0] || '').trim()
    const m = reqLine.match(/^([A-Za-z]+)\s+(\S+)/)
    const method = (m?.[1] || 'GET').toUpperCase()
    const target = m?.[2] || '/'

    let isHttps = defaultHttps
    let host = ''
    let explicitPort = 0

    // ① 绝对 URL 形式：GET https://host:port/path HTTP/1.1
    const abs = target.match(/^([a-zA-Z][\w+.-]*):\/\/([^/?#]+)/)
    if (abs) {
        isHttps = /^https$/i.test(abs[1])
        const hp = abs[2].replace(/^.*@/, '')
        const idx = hp.lastIndexOf(':')
        if (idx > 0 && /^\d+$/.test(hp.slice(idx + 1))) {
            host = hp.slice(0, idx)
            explicitPort = Number(hp.slice(idx + 1))
        } else {
            host = hp
        }
    }

    // ② Host 头
    if (!host) {
        for (let i = 1; i < lines.length; i++) {
            const l = lines[i]
            if (l.trim() === '') break
            const hm = l.match(/^host\s*:\s*(.+)$/i)
            if (hm) {
                let hv = hm[1].trim()
                if (/^https:\/\//i.test(hv)) { isHttps = true; hv = hv.replace(/^https:\/\//i, '') }
                else if (/^http:\/\//i.test(hv)) { isHttps = false; hv = hv.replace(/^http:\/\//i, '') }
                hv = hv.replace(/\/.*$/, '')
                const hi = hv.lastIndexOf(':')
                if (hi > 0 && /^\d+$/.test(hv.slice(hi + 1))) {
                    host = hv.slice(0, hi)
                    explicitPort = Number(hv.slice(hi + 1))
                } else {
                    host = hv
                }
                break
            }
        }
    }

    const port = explicitPort || (isHttps ? 443 : 80)
    return { method, target, host, port, explicitPort: explicitPort > 0, isHttps, connectHost: host ? `${host}:${port}` : '' }
}

/** 取响应头里的某个字段（大小写不敏感；找不到返回空串） */
export function headerValue(rawHeaders: string, name: string): string {
    const re = new RegExp('^' + name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*:\\s*(.+)$', 'im')
    const m = String(rawHeaders || '').match(re)
    return m ? m[1].trim() : ''
}

/**
 * 构造"跟随重定向"的报文：把请求行目标换成新 URL 的 path，Host 头换成新主机。
 * 303（以及 301/302 上的非 GET/HEAD）按浏览器语义降级为 GET 并丢弃 body —— 否则
 * 会把登录 POST 原样重放到新地址上（既不符合浏览器行为，也可能造成重复提交）。
 */
export function buildRedirectRequest(originalRequest: string, redirectUrl: string, statusCode = 302): string {
    const text = toCrlf(originalRequest)
    const abs = String(redirectUrl || '').match(/^([a-zA-Z][\w+.-]*):\/\/([^/?#]*)([^#]*)/)
    if (!abs) return text
    const scheme = abs[1].toLowerCase()
    const isHttps = scheme === 'https'
    const hostPort = abs[2]
    const pathQuery = abs[3] || '/'

    const lines = text.split('\r\n')
    const reqLine = lines[0] || ''
    const m = reqLine.match(/^([A-Za-z]+)\s+(\S+)/)
    const method = (m?.[1] || 'GET').toUpperCase()
    const httpVersion = (reqLine.match(/\s(HTTP\/[\d.]+)\s*$/) || [])[1] || 'HTTP/1.1'

    const downgrade = statusCode === 303 || ((statusCode === 301 || statusCode === 302) && method !== 'GET' && method !== 'HEAD')
    const newMethod = downgrade ? 'GET' : method

    // 头与体分离
    let sep = text.indexOf('\r\n\r\n')
    const headPart = sep === -1 ? text : text.slice(0, sep)
    const bodyPart = sep === -1 ? '' : text.slice(sep + 4)
    const headLines = headPart.split('\r\n')

    // 端口按协议补全（默认端口不写进 Host，与浏览器一致）
    let hostHeader = hostPort
    const hp = hostPort.match(/^(.*?):(\d+)$/)
    if (hp && ((isHttps && hp[2] === '443') || (!isHttps && hp[2] === '80'))) hostHeader = hp[1]

    const out: string[] = [`${newMethod} ${pathQuery} ${httpVersion}`]
    let hasHost = false
    for (let i = 1; i < headLines.length; i++) {
        const line = headLines[i]
        if (/^host\s*:/i.test(line)) { out.push(`Host: ${hostHeader}`); hasHost = true; continue }
        if (downgrade && /^(content-length|content-type|transfer-encoding)\s*:/i.test(line)) continue
        out.push(line)
    }
    if (!hasHost) out.splice(1, 0, `Host: ${hostHeader}`)

    return out.join('\r\n') + '\r\n\r\n' + (downgrade ? '' : bodyPart)
}

/** 取响应报文的 body 部分（首个空行之后；无空行则返回原文） */
export function responseBodyOf(responseText: string): string {
    const text = String(responseText || '')
    let idx = text.indexOf('\r\n\r\n')
    if (idx === -1) idx = text.indexOf('\n\n')
    if (idx !== -1) {
        return text.slice(idx + (text.startsWith('\r\n\r\n', idx) ? 4 : 2))
    }
    // 只有协议头：跳过第一行后按行判断
    const lines = text.replace(/\r\n/g, '\n').split('\n')
    let i = 1
    for (; i < lines.length; i++) if (lines[i].trim() === '') break
    return lines.slice(i + 1).join('\n')
}

/** 关键字列表解析（每行一个；忽略空行与 `#` 开头的注释行） */
export function splitKeywordLines(text: string): string[] {
    return String(text || '')
        .replace(/\r\n/g, '\n')
        .replace(/\r/g, '\n')
        .split('\n')
        .map((s) => s.trim())
        .filter((s) => s.length > 0 && !s.startsWith('#'))
}

// ───────────────────── 逐关键字独立选项（3.519，用户需求：表格逐行显示/勾选状态） ─────────────────────

/**
 * items → keywords 派生文本：所有行的 text 各占一行（**含未勾选/disabled 行**），
 * 保证 splitKeywordLines(文本) 的下标与 items 下标一一对齐（节点 Hits 下标、结果列表列头同口径）。
 * `#` 开头的行会被 splitKeywordLines 当注释滤掉导致下标错位 —— text 统一去掉行首 `#` 规避。
 */
export function itemsToKeywordText(items: BruteKeywordItem[]): string {
    return (items || []).map((it) => String(it.text || '').replace(/^#+/, '').trim()).join('\n')
}

/**
 * 旧 keywords 文本 → items（旧配置迁移 / 导入 jsonl 重建用）。
 * @param base 每行共用的默认选项（旧配置迁移时传旧全局三布尔；导入时传中性默认）
 */
export function keywordTextToItems(
    text: string,
    base?: Partial<Pick<BruteKeywordItem, 'enabled' | 'useRegex' | 'excludeHeaders' | 'caseInsensitive'>>,
): BruteKeywordItem[] {
    const b = { enabled: true, useRegex: false, excludeHeaders: true, caseInsensitive: false, ...base }
    return splitKeywordLines(text).map((kw) => ({
        text: kw,
        enabled: b.enabled,
        useRegex: b.useRegex,
        excludeHeaders: b.excludeHeaders,
        caseInsensitive: b.caseInsensitive,
        // 新增字段（2026-10-30）走中性默认：导入/迁移出来的行不默认标成功、按响应体匹配
        markSuccess: false,
        target: '' as BruteKeywordItem['target'],
    }))
}

/** 响应的三个匹配域（2026-10-30 关键字匹配域 target 用）：状态行 / 协议头区（含状态行）/ 响应体 */
function keywordHaystackOf(target: string, whole: string, excludeHeaders: boolean): string {
    if (target === 'status') return (whole.split(/\r?\n/, 1)[0] || '').trim()
    if (target === 'headers') {
        // 协议头区 = 空行分隔符之前的全部内容（含状态行，可匹配 "200"/"403" 等）；找不到分隔符退整包。
        // 与节点侧 bruteMatchKeywordItems 的 headerPart 同口径（都用分隔符定位，不做长度算术）。
        let idx = whole.indexOf('\r\n\r\n')
        if (idx === -1) idx = whole.indexOf('\n\n')
        return idx === -1 ? whole : whole.slice(0, idx)
    }
    // 'full' = 完整包（状态行+协议头+响应体整体匹配，2026-10-31）；'' = 响应包口径（excludeHeaders 生效）
    if (target === 'full') return whole
    return excludeHeaders ? responseBodyOf(whole) : whole
}

/**
 * 在响应报文里按**每行独立选项**匹配关键字（3.519）。
 * 2026-10-30：支持按 target 选匹配域（''=响应体（含旧"排除协议头"语义）/'status'=仅状态行/
 * 'headers'=协议头区），与节点侧 bruteMatchKeywordItems 同口径。
 * 2026-10-31：新增 'full'=完整包（与节点侧 case "full" 同口径）。
 * @returns 命中的关键字原文列表（disabled 行跳过；与 matchKeywords 同为原文口径）
 */
export function matchKeywordItems(responseText: string, items: BruteKeywordItem[]): string[] {
    const whole = String(responseText || '')
    const hits: string[] = []
    for (const it of items || []) {
        if (!it || !it.enabled) continue
        const kw = String(it.text || '').trim()
        if (!kw) continue
        const haystack = keywordHaystackOf(String(it.target || ''), whole, !!it.excludeHeaders)
        const hayLower = it.caseInsensitive ? haystack.toLowerCase() : ''
        if (it.useRegex) {
            let ok = false
            try {
                // JS 不支持 (?i) 内联标志（Go 侧才是那种写法），忽略大小写走 RegExp 第二参
                ok = new RegExp(kw, it.caseInsensitive ? 'i' : '').test(haystack)
            } catch {
                ok = it.caseInsensitive ? hayLower.includes(kw.toLowerCase()) : haystack.includes(kw)
            }
            if (ok) hits.push(kw)
        } else if (it.caseInsensitive ? hayLower.includes(kw.toLowerCase()) : haystack.includes(kw)) {
            hits.push(kw)
        }
    }
    return hits
}

/** `|` 分隔的列表解析（状态码重试 / 响应字符重试） */
export function splitPipeList(text: string): string[] {
    return String(text || '')
        .split('|')
        .map((s) => s.trim())
        .filter((s) => s.length > 0)
}

/**
 * 在响应报文里匹配关键字列表。
 * @param responseText 响应完整报文
 * @param keywords 关键字（每行一个）
 * @param useRegex 按正则匹配（非法正则回退为字面量）
 * @param excludeHeaders 只匹配 body（"排除协议头"）
 * @param caseInsensitive 忽略大小写（3.503：文本双降级比对；正则加 (?i) 前缀，编译失败回落文本比对）
 * @returns 命中的关键字原文列表
 */
export function matchKeywords(
    responseText: string,
    keywords: string,
    useRegex: boolean,
    excludeHeaders: boolean,
    caseInsensitive = false,
): string[] {
    const list = splitKeywordLines(keywords)
    if (list.length === 0) return []
    const whole = String(responseText || '')
    const haystack = excludeHeaders ? responseBodyOf(whole) : whole
    const hayLower = caseInsensitive ? haystack.toLowerCase() : ''
    const hits: string[] = []
    for (const kw of list) {
        if (useRegex) {
            let ok = false
            try {
                // JS 不支持 (?i) 内联标志（Go 侧才是那种写法），忽略大小写走 RegExp 第二参
                ok = new RegExp(kw, caseInsensitive ? 'i' : '').test(haystack)
            } catch {
                ok = caseInsensitive ? hayLower.includes(kw.toLowerCase()) : haystack.includes(kw)
            }
            if (ok) hits.push(kw)
        } else if (caseInsensitive ? hayLower.includes(kw.toLowerCase()) : haystack.includes(kw)) {
            hits.push(kw)
        }
    }
    return hits
}

/** 状态码是否命中"重新请求"列表 */
export function statusNeedsRetry(statusCode: number, retryStatusCodes: string): boolean {
    const list = splitPipeList(retryStatusCodes)
    if (list.length === 0) return false
    return list.some((s) => {
        if (/^\d+$/.test(s)) return Number(s) === statusCode
        // 支持 4xx / 5xx 这种区间写法
        const m = s.match(/^(\d)[xX]{2}$/)
        if (m) return Math.floor(statusCode / 100) === Number(m[1])
        return false
    })
}

/** 响应是否命中"存在下面字符重新请求"列表（在 body 中找，`|` 分隔） */
export function bodyNeedsRetry(responseText: string, retryBodyKeywords: string): boolean {
    const list = splitPipeList(retryBodyKeywords)
    if (list.length === 0) return false
    const body = responseBodyOf(responseText)
    return list.some((kw) => body.includes(kw))
}

/**
 * 「使用同一字典」模式的拆行：把一行按分隔符拆成 parts 段，一一对应各变量。
 *   · 段数不足 → 缺的补空串（宁可发出空值，也不要静默丢掉这一行）；
 *   · 段数超出 → **最后一段吃掉剩余部分**（口令里本身含分隔符时不会被截断）；
 *   · delimiter 为空 / parts<=1 → 整行作为唯一变量的值。
 */
export function splitSharedLine(line: string, parts: number, delimiter: string): string[] {
    const n = Math.max(1, Math.trunc(parts) || 1)
    const src = String(line ?? '')
    if (n === 1) return [src]
    if (!delimiter) return new Array(n).fill(src)
    const pieces = src.split(delimiter)
    const out: string[] = []
    for (let i = 0; i < n; i++) {
        if (i === n - 1) out.push(pieces.slice(i).join(delimiter))
        else out.push(pieces[i] ?? '')
    }
    return out
}

// ───────────────────────── 二进制步骤的字节编码（2026-10-09） ─────────────────────────

/** latin1 文本 → 字节（1 字符 = 1 字节，逐字符取低 8 位） */
export function latin1Bytes(text: string): Uint8Array {
    const src = String(text || '')
    const out = new Uint8Array(src.length)
    for (let i = 0; i < src.length; i++) out[i] = src.charCodeAt(i) & 0xFF
    return out
}

/** 字节 → latin1 文本（`latin1Bytes` 的逆；1 字节 = 1 字符，任意字节无损） */
export function latin1Text(bytes: Uint8Array): string {
    if (!bytes || bytes.length === 0) return ''
    let s = ''
    for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i])
    return s
}

/**
 * 二进制步骤模板 → 下发字节（节点按字节渲染）。
 *
 * 规则：默认逐字符取低 8 位（latin1，1 字符 = 1 字节，原始文件字节原样还原）；
 * **只有 `§名字§` 变量 token 的两个 `§` 界符**写成 UTF-8 双字节 `C2 A7`
 * —— 节点用的是 Go 字符串 `"§"+name+"§"`（§ 的 UTF-8 就是 C2 A7）做字节替换，
 * 若把 § 写成单字节 A7 就永远匹配不上，变量不会被替换（静默失效）。
 *
 * ★ 绝不能"把所有 0xA7 字节都转成 C2 A7"：上传的图片/压缩包里平均每 256 字节就有
 *   一个 0xA7，全转 = 文件体积与内容双双被改写（图片必然损坏）。只有被 token 正则
 *   `/§[^§\r\n]{1,200}§/` 命中的界符才算标记，其余 0xA7 字节原样保留。
 *
 * 为什么必须走字节：模板经 JSON 传输会被按 UTF-8 重新编码，0x80-0xFF 的字节全变 ——
 * 只有 base64 能无损承载（与「拦截数据包 → 发送到重放」同款口径）。
 */
export function binaryTemplateBytes(text: string): Uint8Array {
    const src = String(text || '')
    const out: number[] = []
    const tokenRe = /§[^§\r\n]{1,200}§/g
    let last = 0
    let m: RegExpExecArray | null
    while ((m = tokenRe.exec(src)) !== null) {
        for (let i = last; i < m.index; i++) out.push(src.charCodeAt(i) & 0xFF)
        out.push(0xC2, 0xA7)   // token 左界符
        for (let i = m.index + 1; i < m.index + m[0].length - 1; i++) out.push(src.charCodeAt(i) & 0xFF)
        out.push(0xC2, 0xA7)   // token 右界符
        last = m.index + m[0].length
    }
    for (let i = last; i < src.length; i++) out.push(src.charCodeAt(i) & 0xFF)
    return new Uint8Array(out)
}

/** 字节 → base64（跨端传输二进制模板用） */
export function bytesToBase64(bytes: Uint8Array): string {
    let binary = ''
    for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i])
    try { return btoa(binary) } catch { return '' }
}

/**
 * 二进制报文「字节保真」重建。
 *
 * 背景：报文编辑器是 CodeMirror，它按 `/\r\n?|\n/` 切行、再按 `\n` 拼回
 * ⇒ **整包 CRLF 归一化**。文本包无所谓（发送前 `toCrlf` 还原），但二进制报文体里的
 * `0x0D`/`0x0A` 是**数据**：归一化 = 上传的图片/压缩包损坏、multipart 边界失效。
 *
 * 做法（与「拦截数据包」同思路 —— 原始字节是唯一事实来源，编辑只落在行序列上）：
 *   ① `origLf` = 原始字节按 latin1 解码后把 CR/LF 全归一到 `\n`（与编辑器口径一致）；
 *   ② 取 `origLf` 与编辑文本的**公共前缀行数 p**、**公共后缀行数 s**（无需 LCS）；
 *   ③ 未改动的头/尾直接从**原始字节**切片（CRLF 逐字节原样保留），
 *      只把中间那段用编辑文本重编码，行间用报文自己的换行符；
 *   ④ 用户没动过 ⇒ `origLf === editText` ⇒ 直接返回原始字节（完全无损、零拷贝）。
 *
 * 于是「尾部追加文字」「光标处插入」「局部改写」都只影响中间那一小段，
 * 文件其余字节逐字节不变 —— 这正是"在文件尾部加一句话后图片仍能正常显示"的前提。
 */
export function reconstructPacketBytes(origBytes: Uint8Array, editText: string): Uint8Array {
    if (!origBytes || origBytes.length === 0) return latin1Bytes(editText)
    const origText = latin1Text(origBytes)
    const origLf = toLf(origText)
    const edit = toLf(String(editText ?? ''))
    if (origLf === edit) return origBytes          // 未编辑：原始字节原样返回
    // 原始文本按「行文本 + 分隔符」交替切分（分隔符保留在奇数位，便于原样切片）
    const parts = origText.split(/(\r\n|\n|\r)/)
    const aLines: string[] = []
    const seps: string[] = []
    for (let i = 0; i < parts.length; i += 2) {
        aLines.push(parts[i])
        seps.push(parts[i + 1] ?? '')
    }
    const bLines = edit.split('\n')
    let p = 0
    while (p < aLines.length && p < bLines.length && aLines[p] === bLines[p]) p++
    let s = 0
    while (s < aLines.length - p && s < bLines.length - p &&
           aLines[aLines.length - 1 - s] === bLines[bLines.length - 1 - s]) s++
    // 报文自己的换行符（有 CRLF 就用 CRLF，纯 LF 报文保持 LF）
    const nl = seps.indexOf('\r\n') >= 0 ? '\r\n' : '\n'
    // 前 n 行（行间带**原始**分隔符，末尾不带）
    let head = ''
    for (let i = 0; i < p; i++) head += aLines[i] + (i < p - 1 ? seps[i] : '')
    // 第 i 行起到末尾（行间带**原始**分隔符）
    let tail = ''
    for (let k = aLines.length - s; k < aLines.length; k++) tail += aLines[k] + (k < aLines.length - 1 ? seps[k] : '')
    const mid = bLines.slice(p, bLines.length - s)
    let text: string
    if (mid.length === 0) {
        // 纯删除：头尾相接，分隔符沿用被删段前一个原始分隔符
        text = s > 0 && p > 0 ? head + (seps[p - 1] || nl) + tail : head + tail
    } else {
        const beforeMid = p > 0 ? (seps[p - 1] || nl) : ''
        const afterMid = s > 0 ? (seps[aLines.length - s - 1] || nl) : ''
        text = head + beforeMid + mid.join(nl) + afterMid + tail
    }
    return latin1Bytes(text)
}
