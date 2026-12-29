/**
 * condFuncs.ts —— 条件/模板编辑器的补全数据与触发逻辑（2026-10-16 从 CondEditor.vue 抽出）
 *
 * ## 为什么抽出来
 * 触发规则有真实回归史：早期只有 `{` 触发函数选择器、`$` 触发变量提示，
 * 用户报障"输入关键字不再弹函数列表（连带函数说明）"。触发判定是**纯字符串逻辑**，
 * 放在 .vue 里没法单测、只能靠人手点 —— 这里做成纯函数，由 tests/condFuncs.test.ts 钉死。
 *
 * ## 三种触发形态（style）
 *   - `single`：输入 `{` / `{{` 之后 → **函数**语法选择器（保留原行为）
 *   - `var`   ：输入 `$` 之后      → **变量**候选（保留原行为）
 *   - `word`  ：直接输入标识符前缀（≥2 字符）→ 也出**函数**列表（本次新增，用户诉求）
 *     两个防噪音约束：① 前缀至少 2 个字符；② 光标后面若已是词字符 / `}` / `(`（说明这个
 *     词已经写完，例如 `{{BaseURL}}` 里把光标停在中间）则不弹。
 *
 * 另有**显式触发**（不参与上面的防噪音判定）：编辑器里按 Ctrl+Space / Alt+/ 调
 * `computeCondCompletionAll()`，无条件列出全部内置函数（2026-10-23 用户诉求：
 * 想浏览全部函数时没有入口，只能靠前缀逐字试探）。
 * 两条**收紧**（2026-10-16，专治"乱弹"，原实现无此判断）：
 *   - `{`/`$` 触发后，光标停在已完成标识符中间（后面还有词字符）不弹；
 *   - `{` 触发但已输入部分名为空、且不是"刚打完花括号"（如 JSON 正文的 `{"`）不弹
 *     —— 旧实现此时会把全部 83 个函数列出来。
 *
 * ## 函数清单的口径
 * 清单 = 扫描节点 `scanVuln/template_funcs.go`（模板函数）与 `execCondition.go`（执行条件函数）
 * 的**展示子集**：只收录用户在 POC 里真正会写的常用项；`descKey` 指向 `CondFn.*` 语言包键
 * （中英双语，鼠标悬浮与列表右侧都显示该说明）。
 *
 * 2026-12-20 补齐：反连（dnslog）一组 oobDomain / oobToken / oobURL 此前漏收 —— 引擎早已支持、
 * 匹配规则也有 MatchType=oob，但用户在编辑器里按 Ctrl+Q 找不到任何 dnslog 函数，以为平台没有
 * 这项能力。同时补上随机串 / 时间 / 编码里 POC 常用而清单缺失的项，并给函数加 `kw` 关键字：
 * 输入 dns / dnslog / xss / 时间 这类"按用途"的词也能筛出候选。
 */

/** 补全候选项：函数或变量 */
export interface CondItem {
  kind: 'fn' | 'var'
  /** 函数名 / 变量名（变量不含 `$` 前缀） */
  name: string
  /** 参数签名，如 `(min,max)`；变量为空串 */
  sig: string
  /** 参数名清单（插入时生成 `func(arg1, arg2)` 并选中第一个参数） */
  args?: string[]
  /** 说明文案的语言包键（`CondFn.*` / `CondFn.Variable`） */
  descKey: string
  /** 返回类型徽标（bool/string/number/...，变量为 `var`） */
  ret: string
  /** 检索关键字（空格分隔）：按用途找函数时（dns / xss / 时间）也能命中，不必记住函数名 */
  kw?: string
}

/** 触发形态：`{`=函数语法选择器 / `$`=变量 / 裸标识符=函数（本次新增） */
export type CondAutoStyle = 'single' | 'var' | 'word'

export interface CondAutoResult {
  style: CondAutoStyle
  /** 已输入的部分名（用以前缀过滤） */
  partial: string
  list: CondItem[]
}

/** 执行条件函数（execCondition.go）+ 常用模板函数（template_funcs.go） */
export const COND_FUNCS: Array<Pick<CondItem, 'name' | 'sig' | 'args' | 'descKey' | 'ret' | 'kw'>> = [
  // —— 反连 / dnslog（无回显漏洞验证）——
  // 域名形如 {token}.{root}，每次模版执行唯一；请求里带上它，匹配规则选 MatchType=oob 即按 token 反查回连。
  // 未配置反连平台（纯内网）时渲染为空串。
  { name: 'oobDomain', sig: '()', descKey: 'CondFn.oobDomain', ret: 'string', kw: 'dns dnslog oob reverse callback' },
  { name: 'oobToken', sig: '()', descKey: 'CondFn.oobToken', ret: 'string', kw: 'dns dnslog oob reverse token' },
  { name: 'oobURL', sig: '()', descKey: 'CondFn.oobURL', ret: 'string', kw: 'dns dnslog oob reverse ssrf' },
  { name: 'interactsh', sig: '()', descKey: 'CondFn.interactsh', ret: 'string', kw: 'dns dnslog oob reverse nuclei' },
  { name: 'oast', sig: '()', descKey: 'CondFn.oast', ret: 'string', kw: 'dns dnslog oob reverse' },
  // —— 执行条件 / 请求内容检测 ——
  { name: 'isJson', sig: '()', descKey: 'CondFn.isJson', ret: 'bool' },
  { name: 'isXml', sig: '()', descKey: 'CondFn.isXml', ret: 'bool' },
  { name: 'isForm', sig: '()', descKey: 'CondFn.isForm', ret: 'bool' },
  { name: 'isUpload', sig: '()', descKey: 'CondFn.isUpload', ret: 'bool' },
  { name: 'hasParams', sig: '()', descKey: 'CondFn.hasParams', ret: 'bool' },
  { name: 'isPost', sig: '()', descKey: 'CondFn.isPost', ret: 'bool' },
  { name: 'isGet', sig: '()', descKey: 'CondFn.isGet', ret: 'bool' },
  { name: 'isPut', sig: '()', descKey: 'CondFn.isPut', ret: 'bool' },
  { name: 'isDelete', sig: '()', descKey: 'CondFn.isDelete', ret: 'bool' },
  { name: 'isPhp', sig: '()', descKey: 'CondFn.isPhp', ret: 'bool' },
  { name: 'isJsp', sig: '()', descKey: 'CondFn.isJsp', ret: 'bool' },
  { name: 'isAsp', sig: '()', descKey: 'CondFn.isAsp', ret: 'bool' },
  { name: 'isAspx', sig: '()', descKey: 'CondFn.isAspx', ret: 'bool' },
  { name: 'isHtml', sig: '()', descKey: 'CondFn.isHtml', ret: 'bool' },
  // —— 取值（响应/请求/头部）——
  { name: 'GetJson', sig: '(key)', args: ['key'], descKey: 'CondFn.GetJson', ret: 'string' },
  { name: 'GetHeader', sig: '(name)', args: ['name'], descKey: 'CondFn.GetHeader', ret: 'string' },
  { name: 'GetCookie', sig: '(name)', args: ['name'], descKey: 'CondFn.GetCookie', ret: 'string' },
  { name: 'GetMethod', sig: '()', descKey: 'CondFn.GetMethod', ret: 'string' },
  { name: 'GetUrl', sig: '()', descKey: 'CondFn.GetUrl', ret: 'string' },
  { name: 'GetHost', sig: '()', descKey: 'CondFn.GetHost', ret: 'string' },
  { name: 'GetScheme', sig: '()', descKey: 'CondFn.GetScheme', ret: 'string' },
  { name: 'GetBody', sig: '()', descKey: 'CondFn.GetBody', ret: 'string' },
  { name: 'GetRespStatus', sig: '(idx)', args: ['idx'], descKey: 'CondFn.GetRespStatus', ret: 'number' },
  { name: 'GetRespBody', sig: '(idx)', args: ['idx'], descKey: 'CondFn.GetRespBody', ret: 'string' },
  // 按"第几个响应"取数据：多请求模版的跨步骤判据与提取都用它（如 {{resp:1:status}}）
  { name: 'resp', sig: '(i,field)', args: ['i', 'field'], descKey: 'CondFn.resp', ret: 'string' },
  { name: 'req', sig: '(i,field)', args: ['i', 'field'], descKey: 'CondFn.req', ret: 'string' },
  { name: 'GetRespHeader', sig: '(idx,name)', args: ['idx', 'name'], descKey: 'CondFn.GetRespHeader', ret: 'string' },
  // —— 字符串 / 校验 ——
  { name: 'matchRegex', sig: '(str,pattern)', args: ['str', 'pattern'], descKey: 'CondFn.matchRegex', ret: 'bool' },
  { name: 'isIP', sig: '(str)', args: ['str'], descKey: 'CondFn.isIP', ret: 'bool' },
  { name: 'isDomain', sig: '(str)', args: ['str'], descKey: 'CondFn.isDomain', ret: 'bool' },
  { name: 'isEmail', sig: '(str)', args: ['str'], descKey: 'CondFn.isEmail', ret: 'bool' },
  { name: 'isURL', sig: '(str)', args: ['str'], descKey: 'CondFn.isURL', ret: 'bool' },
  { name: 'isNumeric', sig: '(str)', args: ['str'], descKey: 'CondFn.isNumeric', ret: 'bool' },
  { name: 'isJSON', sig: '(str)', args: ['str'], descKey: 'CondFn.isJSON', ret: 'bool' },
  { name: 'contains', sig: '(str,sub)', args: ['str', 'sub'], descKey: 'CondFn.contains', ret: 'bool' },
  { name: 'hasSubstr', sig: '(str,sub)', args: ['str', 'sub'], descKey: 'CondFn.hasSubstr', ret: 'bool' },
  { name: 'len', sig: '(str)', args: ['str'], descKey: 'CondFn.len', ret: 'number' },
  { name: 'runeLen', sig: '(str)', args: ['str'], descKey: 'CondFn.runeLen', ret: 'number' },
  { name: 'isNotEmpty', sig: '(str)', args: ['str'], descKey: 'CondFn.isNotEmpty', ret: 'bool' },
  { name: 'isEmpty', sig: '(str)', args: ['str'], descKey: 'CondFn.isEmpty', ret: 'bool' },
  { name: 'startsWith', sig: '(str,prefix)', args: ['str', 'prefix'], descKey: 'CondFn.startsWith', ret: 'bool' },
  { name: 'endsWith', sig: '(str,suffix)', args: ['str', 'suffix'], descKey: 'CondFn.endsWith', ret: 'bool' },
  { name: 'indexOf', sig: '(str,sub)', args: ['str', 'sub'], descKey: 'CondFn.indexOf', ret: 'number' },
  { name: 'toUpper', sig: '(str)', args: ['str'], descKey: 'CondFn.toUpper', ret: 'string' },
  { name: 'toLower', sig: '(str)', args: ['str'], descKey: 'CondFn.toLower', ret: 'string' },
  { name: 'trim', sig: '(str)', args: ['str'], descKey: 'CondFn.trim', ret: 'string' },
  // —— 数字运算 / 比较 ——
  { name: 'eq', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.eq', ret: 'bool' },
  { name: 'neq', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.neq', ret: 'bool' },
  { name: 'gt', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.gt', ret: 'bool' },
  { name: 'gte', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.gte', ret: 'bool' },
  { name: 'lt', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.lt', ret: 'bool' },
  { name: 'lte', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.lte', ret: 'bool' },
  { name: 'add', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.add', ret: 'number' },
  { name: 'sub', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.sub', ret: 'number' },
  { name: 'mul', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.mul', ret: 'number' },
  { name: 'div', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.div', ret: 'number' },
  { name: 'mod', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.mod', ret: 'number' },
  { name: 'abs', sig: '(n)', args: ['n'], descKey: 'CondFn.abs', ret: 'number' },
  { name: 'toInt', sig: '(v)', args: ['v'], descKey: 'CondFn.toInt', ret: 'number' },
  { name: 'toFloat', sig: '(v)', args: ['v'], descKey: 'CondFn.toFloat', ret: 'number' },
  // —— 编码 / 哈希 ——
  { name: 'urlEncode', sig: '(str)', args: ['str'], descKey: 'CondFn.urlEncode', ret: 'string' },
  { name: 'urlDecode', sig: '(str)', args: ['str'], descKey: 'CondFn.urlDecode', ret: 'string' },
  { name: 'base64', sig: '(str)', args: ['str'], descKey: 'CondFn.base64', ret: 'string' },
  { name: 'base64Decode', sig: '(str)', args: ['str'], descKey: 'CondFn.base64Decode', ret: 'string' },
  { name: 'hexEncode', sig: '(str)', args: ['str'], descKey: 'CondFn.hexEncode', ret: 'string' },
  { name: 'hexDecode', sig: '(str)', args: ['str'], descKey: 'CondFn.hexDecode', ret: 'string' },
  { name: 'unquote', sig: '(str)', args: ['str'], descKey: 'CondFn.unquote', ret: 'string' },
  { name: 'md5', sig: '(str)', args: ['str'], descKey: 'CondFn.md5', ret: 'string' },
  { name: 'sha1', sig: '(str)', args: ['str'], descKey: 'CondFn.sha1', ret: 'string' },
  { name: 'sha256', sig: '(str)', args: ['str'], descKey: 'CondFn.sha256', ret: 'string' },
  { name: 'crc32', sig: '(str)', args: ['str'], descKey: 'CondFn.crc32', ret: 'string' },
  // —— 随机数 ——
  { name: 'randInt', sig: '(min,max)', args: ['min', 'max'], descKey: 'CondFn.randInt', ret: 'number' },
  { name: 'randNum', sig: '(min,max)', args: ['min', 'max'], descKey: 'CondFn.randNum', ret: 'number' },
  { name: 'randAlpha', sig: '(n)', args: ['n'], descKey: 'CondFn.randAlpha', ret: 'string', kw: 'xss random marker echo' },
  { name: 'randAlphaNum', sig: '(n)', args: ['n'], descKey: 'CondFn.randAlphaNum', ret: 'string', kw: 'xss random marker echo' },
  { name: 'randUserAgent', sig: '()', descKey: 'CondFn.randUserAgent', ret: 'string' },
  // —— 字符串替换/提取 ——
  { name: 'replace', sig: '(str,old,new)', args: ['str', 'old', 'new'], descKey: 'CondFn.replace', ret: 'string' },
  { name: 'regexExtract', sig: '(str,pattern)', args: ['str', 'pattern'], descKey: 'CondFn.regexExtract', ret: 'string' },
  { name: 'substr', sig: '(str,start,len)', args: ['str', 'start', 'len'], descKey: 'CondFn.substr', ret: 'string' },
  // —— URL 解析 ——
  { name: 'urlHost', sig: '(url)', args: ['url'], descKey: 'CondFn.urlHost', ret: 'string' },
  { name: 'urlPath', sig: '(url)', args: ['url'], descKey: 'CondFn.urlPath', ret: 'string' },
  { name: 'urlScheme', sig: '(url)', args: ['url'], descKey: 'CondFn.urlScheme', ret: 'string' },
  { name: 'urlQuery', sig: '(url)', args: ['url'], descKey: 'CondFn.urlQuery', ret: 'string' },
  // —— XSS payload 生成（2026-12-22）——
  // xss(type) 生成带唯一随机标记的 XSS payload，并把标记写入上下文 xssMarker；
  // 匹配规则选「XSS判断」、对比值写 {{xssMarker}}（留空则自动使用该标记）。
  { name: 'xss', sig: '(type)', args: ['type'], descKey: 'CondFn.xss', ret: 'string', kw: 'xss payload html script img svg alert' },
  { name: 'xssMarker', sig: '()', descKey: 'CondFn.xssMarker', ret: 'string', kw: 'xss marker echo' },
  { name: 'xssScript', sig: '()', descKey: 'CondFn.xssScript', ret: 'string', kw: 'xss payload script' },
  { name: 'xssImg', sig: '()', descKey: 'CondFn.xssImg', ret: 'string', kw: 'xss payload img onerror' },
  { name: 'xssSvg', sig: '()', descKey: 'CondFn.xssSvg', ret: 'string', kw: 'xss payload svg onload' },
  { name: 'xssAttr', sig: '()', descKey: 'CondFn.xssAttr', ret: 'string', kw: 'xss payload attr quote break' },
  { name: 'xssScriptBreak', sig: '()', descKey: 'CondFn.xssScriptBreak', ret: 'string', kw: 'xss payload script break' },
  { name: 'xssJsUrl', sig: '()', descKey: 'CondFn.xssJsUrl', ret: 'string', kw: 'xss payload javascript url' },
  // —— 常用补充（2026-12-20：引擎一直支持，清单此前漏收）——
  { name: 'randstr', sig: '(n)', args: ['n'], descKey: 'CondFn.randstr', ret: 'string', kw: 'xss random marker echo nuclei' },
  { name: 'uuid', sig: '()', descKey: 'CondFn.uuid', ret: 'string', kw: 'xss marker unique echo' },
  { name: 'randChoice', sig: '(a,b,...)', descKey: 'CondFn.randChoice', ret: 'string' },
  { name: 'timestamp', sig: '()', descKey: 'CondFn.timestamp', ret: 'string', kw: 'time unix' },
  { name: 'timestampMs', sig: '()', descKey: 'CondFn.timestampMs', ret: 'string', kw: 'time unix millis' },
  { name: 'date', sig: '(layout)', args: ['layout'], descKey: 'CondFn.date', ret: 'string', kw: 'time datetime' },
  { name: 'htmlEncode', sig: '(str)', args: ['str'], descKey: 'CondFn.htmlEncode', ret: 'string', kw: 'xss escape entity' },
  { name: 'htmlDecode', sig: '(str)', args: ['str'], descKey: 'CondFn.htmlDecode', ret: 'string', kw: 'xss escape entity' },
  { name: 'jsonEscape', sig: '(str)', args: ['str'], descKey: 'CondFn.jsonEscape', ret: 'string' },
  { name: 'unicodeEncode', sig: '(str)', args: ['str'], descKey: 'CondFn.unicodeEncode', ret: 'string' },
  { name: 'doubleUrlEncode', sig: '(str)', args: ['str'], descKey: 'CondFn.doubleUrlEncode', ret: 'string' },
  { name: 'urlPathEncode', sig: '(str)', args: ['str'], descKey: 'CondFn.urlPathEncode', ret: 'string' },
  { name: 'base32', sig: '(str)', args: ['str'], descKey: 'CondFn.base32', ret: 'string' },
  { name: 'base32Decode', sig: '(str)', args: ['str'], descKey: 'CondFn.base32Decode', ret: 'string' },
  { name: 'sha512', sig: '(str)', args: ['str'], descKey: 'CondFn.sha512', ret: 'string' },
  { name: 'hmacSHA256', sig: '(str,key)', args: ['str', 'key'], descKey: 'CondFn.hmacSHA256', ret: 'string' },
  { name: 'repeat', sig: '(str,n)', args: ['str', 'n'], descKey: 'CondFn.repeat', ret: 'string' },
  { name: 'reverse', sig: '(str)', args: ['str'], descKey: 'CondFn.reverse', ret: 'string' },
  { name: 'regexReplace', sig: '(str,pattern,new)', args: ['str', 'pattern', 'new'], descKey: 'CondFn.regexReplace', ret: 'string' },
  { name: 'regexExtractAll', sig: '(str,pattern)', args: ['str', 'pattern'], descKey: 'CondFn.regexExtractAll', ret: 'string' },
  { name: 'lastIndexOf', sig: '(str,sub)', args: ['str', 'sub'], descKey: 'CondFn.lastIndexOf', ret: 'number' },
  { name: 'extractDomain', sig: '(str)', args: ['str'], descKey: 'CondFn.extractDomain', ret: 'string' },
  { name: 'extractURL', sig: '(str)', args: ['str'], descKey: 'CondFn.extractURL', ret: 'string' },
  { name: 'jsonGet', sig: '(json,key)', args: ['json', 'key'], descKey: 'CondFn.jsonGet', ret: 'string' },
  { name: 'urlPort', sig: '(url)', args: ['url'], descKey: 'CondFn.urlPort', ret: 'string' },
  { name: 'minNum', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.minNum', ret: 'number' },
  { name: 'maxNum', sig: '(a,b)', args: ['a', 'b'], descKey: 'CondFn.maxNum', ret: 'number' },
  { name: 'versionCompare', sig: '(v1,v2)', args: ['v1', 'v2'], descKey: 'CondFn.versionCompare', ret: 'number' },
]

/** 常见模板变量（resp:N:xxx / req:N:xxx / $var） */
export const COND_VARS: string[] = [
  'BaseURL', 'Host', 'Scheme',
  // 反连变量：与 oobDomain()/oobToken()/oobURL() 取同一个值，请求与匹配阶段都能引用
  'oobDomain', 'oobToken', 'oobURL',
  // payload 枚举默认绑定的变量名（步骤声明了 Payloads 且未改 PayloadVar 时）
  'payload',
  'resp:0:body', 'resp:last:body', 'resp:0:status', 'resp:0:headers', 'req:0:url',
]

/**
 * XSS 回显验证的随机标记写法（兼容旧写法）。推荐直接使用 XSS 专用函数：
 * `$xssPayload = xss("script")`（或 {{xss:script}}），请求里引用 $xssPayload，匹配规则选
 * 「XSS判断」、对比值写 {{xssMarker}}（留空自动取标记）。XSS 函数会生成带唯一随机标记的
 * payload 并把标记写入上下文，匹配阶段按 HTML DOM 可执行上下文判定，能过滤「转义回显」误报。
 */
export const XSS_MARK_SNIPPET = '$xssMark = randAlphaNum(8)'
export const XSS_PAYLOAD_SNIPPET = '$xssPayload = xss("script")'

/**
 * 从「附加参数」文本里收集用户定义的变量名（`$name = ...`，不含 `$`）。
 * 这些名字对同一步骤的其它编辑框、以及匹配规则的「对比值」都是已知变量：
 * 补全候选里要出现，高亮也不能标红（否则用户会以为变量写错了）。
 */
export function collectTplVars(...texts: Array<string | undefined | null>): string[] {
  const out: string[] = []
  for (const t of texts) {
    const re = /\$([A-Za-z_]\w*)\s*=(?!=)/g
    let m: RegExpExecArray | null
    while ((m = re.exec(String(t ?? '')))) if (!out.includes(m[1])) out.push(m[1])
  }
  return out
}

/** 变量候选的说明键（与函数说明同在 `CondFn` 段） */
export const COND_VAR_DESC_KEY = 'CondFn.Variable'

/** 前缀过滤：函数名前缀命中，或 `kw` 的某个关键字以该前缀开头（按用途找函数：dns → oobDomain）。
 *  按关键字"整词前缀"而不是子串：子串会让 rand 命中 random 以外的词、x 命中大半个清单。 */
function matchFnPrefix(it: Pick<CondItem, 'name' | 'kw'>, lower: string): boolean {
  if (it.name.toLowerCase().startsWith(lower)) return true
  if (lower.length < 2 || !it.kw) return false
  return it.kw.toLowerCase().split(/\s+/).some((w) => w.startsWith(lower))
}

/** 词字符判定（与引擎标识符口径一致：字母/数字/下划线） */
const isWordChar = (ch: string): boolean => !!ch && /[A-Za-z0-9_]/.test(ch)

/**
 * 计算当前光标处应弹出的补全候选；返回 null 表示不弹（无触发符 / 无匹配项 / 已闭合）。
 *
 * 防噪音规则（三条，都会造成"界面乱弹"）：
 *   ① 闭合语境不弹：触发符之后已经出现空格或 `}`（`{a b`、`{{BaseURL}}` 的尾巴）。
 *   ② 光标停在**已写完的词**里不弹：后面还有词字符（`{{Base|URL}}`、`{GetB|ody}`）——
 *      此时用户是在改代码，不是在选择函数；`(` 之后同理（已写完的调用 `isJson(|)`）。
 *   ③ `{` 触发但已输入部分名为空、且不是"刚打完花括号"⇒ 不弹：这条专治 JSON/表达式正文
 *      —— 在对比值里写 `{"user":"admin"}` 时，`{"` 之后部分名为空，旧实现会把 **83 个函数**
 *      全弹出来（每敲一个引号都弹一次）。
 *
 * @param value     编辑器全文
 * @param caret     光标位置（selectionStart）
 * @param extraVars 额外变量（如「附加参数」里用户已定义的变量名，不含 `$`）
 */
export function computeCondCompletion(value: string, caret: number, extraVars: string[] = []): CondAutoResult | null {
  const text = String(value ?? '')
  const pos = Math.max(0, Math.min(Number(caret) || 0, text.length))
  const before = text.slice(0, pos)
  const after = text.slice(pos)
  const nextChar = after.slice(0, 1)
  const insideWord = isWordChar(nextChar)

  // 1) 最近的触发符：`$` 变量 / `{` 函数语法选择器（两者可能同时出现，取更靠近光标的一个）
  const braceIdx = before.lastIndexOf('{')
  const dollarIdx = before.lastIndexOf('$')

  let style: CondAutoStyle | null = null
  let partial = ''
  if (dollarIdx >= 0 && dollarIdx > braceIdx) {
    const tail = before.slice(dollarIdx + 1)
    if (!tail.includes('}') && !tail.includes(' ') && !insideWord) {
      style = 'var'
      partial = (tail.match(/([A-Za-z_0-9:]*)$/) || ['', ''])[1]
    }
  } else if (braceIdx >= 0) {
    const tail = before.slice(braceIdx + 1)
    const tailPartial = (tail.match(/([A-Za-z_0-9:]*)$/) || ['', ''])[1]
    if (!tail.includes('}') && !tail.includes(' ') && !insideWord && (tailPartial !== '' || tail === '')) {
      style = 'single'
      partial = tailPartial
    }
  }

  // 2) 裸标识符（本次新增）：直接输入关键字也出函数列表。
  //    只对"正在输入"的标识符生效：前缀 ≥2 字符，且光标后面不是词字符/`}`/`(`
  //    （否则 `{{BaseURL}}` 里把光标停在词中间、或已写完 `match(isJson(` 都会误弹）。
  if (!style) {
    const m = before.match(/[A-Za-z_]\w*$/)
    if (m && m[0].length >= 2 && !insideWord && nextChar !== '}' && nextChar !== '(') {
      style = 'word'
      partial = m[0]
    }
  }
  if (!style) return null

  // 3) 按前缀过滤候选（大小写不敏感）
  const lower = partial.toLowerCase()
  let list: CondItem[]
  if (style === 'var') {
    list = [...COND_VARS, ...extraVars].map((v) => ({ kind: 'var' as const, name: v, sig: '', descKey: COND_VAR_DESC_KEY, ret: 'var' }))
  } else {
    list = COND_FUNCS.map((f) => ({ kind: 'fn' as const, ...f }))
  }
  list = style === 'var'
    ? list.filter((it) => it.name.toLowerCase().startsWith(lower))
    : list.filter((it) => matchFnPrefix(it, lower))
  if (list.length === 0) return null
  return { style, partial, list }
}

/**
 * 强制列出补全候选（快捷键 Ctrl+Space / Alt+/ 的纯逻辑）。
 *
 * 与 computeCondCompletion 的差别：**不看触发符、不看前缀长度**。即使光标停在 JSON 正文
 * `{"user":...}`、已写完的调用 `isJson()` 或闭合的 `{{BaseURL}}` 里，也返回全部函数 ——
 * 用户是显式按了快捷键，就是要看全量清单，不该被"防噪音"规则挡回去。
 *
 * style/partial 仍按光标前的真实语境推导，保证 `applyCondCompletion` 插入时吃掉正确的前缀：
 *   - `$var` / `{` / 裸标识符之后 → 各自对应的 var / single / word 形态。
 *
 * @param value           编辑器全文
 * @param caret           光标位置（selectionStart）
 * @param filterByPartial true = 按光标前的标识符前缀过滤（快捷键打开后继续输入走这里）；
 *                        false = 无条件返回全部函数（刚按下快捷键的那一刻）
 */
export function computeCondCompletionAll(value: string, caret: number, filterByPartial = false): CondAutoResult {
  const text = String(value ?? '')
  const pos = Math.max(0, Math.min(Number(caret) || 0, text.length))
  const before = text.slice(0, pos)

  let style: CondAutoStyle = 'word'
  let partial = ''
  const varTail = before.match(/\$([A-Za-z_0-9:]*)$/)
  const braceTail = before.match(/\{\{?([A-Za-z_0-9:]*)$/)
  if (varTail) {
    style = 'var'
    partial = varTail[1]
  } else if (braceTail) {
    style = 'single'
    partial = braceTail[1]
  } else {
    partial = (before.match(/[A-Za-z_][A-Za-z0-9_]*$/) || [''])[0]
  }

  let list: CondItem[] = COND_FUNCS.map((f) => ({ kind: 'fn' as const, ...f }))
  if (filterByPartial && partial) {
    const lower = partial.toLowerCase()
    list = list.filter((it) => matchFnPrefix(it, lower))
  }
  return { style, partial, list }
}

/**
 * 去掉"触发符 + 已输入部分名"，返回插入前的正文前缀。
 * 三种形态各自的前缀规则集中在这里，供插入与光标定位共用（分开写就会两处漂移）。
 */
export function stripCompletionPrefix(before: string, style: CondAutoStyle): string {
  if (style === 'var') return before.replace(/\$[A-Za-z_0-9:]*$/, '')
  if (style === 'single') return before.replace(/\{\{?[A-Za-z_0-9:]*$/, '')
  return before.replace(/[A-Za-z_0-9:]*$/, '')
}

/**
 * 应用一个候选项，返回新文本与插入后的选区（用于组件里回写并定位光标）。
 *
 * 插入口径（与改动前一致）：函数插入**裸调用** `funcName(arg1, arg2)`，并把第一个参数选中
 * 便于直接覆盖；无参函数只插 `funcName()` 且光标落在括号内。变量插 `$name`。
 */
export function applyCondCompletion(opts: {
  value: string
  caret: number
  item: CondItem
  style: CondAutoStyle
}): { value: string; selStart: number; selEnd: number } {
  const text = String(opts.value ?? '')
  const pos = Math.max(0, Math.min(Number(opts.caret) || 0, text.length))
  const before = text.slice(0, pos)
  const prefix = stripCompletionPrefix(before, opts.style)

  if (opts.item.kind === 'var') {
    const ins = '$' + opts.item.name
    return { value: prefix + ins + text.slice(pos), selStart: prefix.length + ins.length, selEnd: prefix.length + ins.length }
  }

  const args = opts.item.args && opts.item.args.length ? opts.item.args.join(', ') : ''
  const ins = opts.item.name + (args ? '(' + args + ')' : '()')
  const argStart = prefix.length + opts.item.name.length + 1
  const selEnd = opts.item.args && opts.item.args.length > 0 ? argStart + opts.item.args[0].length : argStart
  return { value: prefix + ins + text.slice(pos), selStart: argStart, selEnd }
}
