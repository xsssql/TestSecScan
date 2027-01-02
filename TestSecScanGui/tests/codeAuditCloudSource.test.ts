/**
 * 「代码审计规则 / 误报规则列表」云端能力（2026-10-11）
 *
 * 与 tests/scanFilterCloudSource.test.ts 同构（同一轮需求的同一套交互），钉住这些
 * **坏了也不报错**的形态——功能静默不出现，或体验崩而没人知道：
 *   ① 右键「分享到 TestSecVulnService」已改名「分享到云端」（且不误伤其它模块的三处同名菜单）；
 *   ② 两个列表的右键都新增「一键拉取云端规则」：命令字两端逐字一致（写错＝永远等不到回执），
 *      在途早退 + 兜底复位（连点会重复全量下载；控制器不可达时按钮永久卡在"拉取中"），
 *      控制器侧必须 **force=true**（否则版本哈希没变就直接跳过 ⇒ 用户"点了没反应"）；
 *   ③ 两个列表都有「来源」列：本地恒亮，云端存在时「云端」/「云端(有差异)」，
 *      **仅云端行只亮「云端」**；列表 = 本地 ∪ 云端归档（控制器组装），
 *      标记必须由控制器回填，前端不得自己猜；
 *   ④ 右键新增「仅显示云端规则」：只留"云端有、本地没有"的行
 *      （本地规则不显示、本地与云端都存在的也不显示）；
 *   ⑤ 「仅云端」行是虚拟主键（cloud:<RuleIde>），本地没有实体 ⇒ 编辑/删除/启用/勾选
 *      都必须挡住（**按钮禁用之外还必须在 handler 里早退**：右键菜单与行内按钮是两条路径）。
 *
 * ⚠️ 断言前**必须剥注释**：解释性注释本身就写着这些关键字，不剥会被注释满足 ⇒ 假绿。
 *
 * 跑法（本文件不 import 带相对依赖的 utils，但保持与同族护栏一致的跑法）：
 *   cd TestSecScanGui && node --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/codeAuditCloudSource.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/CodeAuditPanel.vue')
const cssRaw = read('../src/components/css/CodeAuditPanel.css')
const cnRaw = read('../GuiConfig/language/cn.json')
const enRaw = read('../GuiConfig/language/en.json')
const ctlTcpGui = read('../../TestSecController/dispatch/TcpGuiData.go')
const ctlCaRuleSync = read('../../TestSecController/dispatch/CaRuleSync.go')
const ctlCaSuppressSync = read('../../TestSecController/dispatch/CaSuppressSync.go')
const ctlCodeAuditRule = read('../../TestSecController/dispatch/CodeAuditRule.go')

/** 剥掉 JS 块注释与行注释（等长空白替换，避免偏移影响定位） */
function stripJsComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

/** 剥掉 HTML 注释 */
function stripHtmlComments(src: string): string {
  return src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
}

/** 取 anchor 之后的一段源码（够长即可；不做结构推断，避免"花括号窗口"式误判） */
function slice(src: string, anchor: string, len = 1600): string {
  const at = src.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  return src.slice(at, at + len)
}

/** 从 anchor 起按**括号配平**取出一个块（anchor 后的第一个 `{` 必须是块首） */
function blockOf(src: string, anchor: string): string {
  const at = src.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  const open = src.indexOf('{', at)
  assert.ok(open >= 0, `${anchor} 后应有块体`)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}') { if (--depth === 0) return src.slice(at, i + 1) }
  }
  throw new Error(`${anchor} 括号不配平`)
}

/** 取语言包里点分路径的值 */
function langGet(json: string, path: string): unknown {
  return path.split('.').reduce<any>((acc, k) => (acc == null ? acc : acc[k]), JSON.parse(json))
}

const vue = stripJsComments(stripHtmlComments(vueRaw))
const scriptStart = vue.indexOf('<script')
const script = vue.slice(scriptStart < 0 ? 0 : scriptStart)
const tpl = vue.slice(0, scriptStart < 0 ? vue.length : scriptStart)

const ctlCa = stripJsComments(ctlCaRuleSync)
const ctlSupp = stripJsComments(ctlCaSuppressSync)
const ctlCmd = stripJsComments(ctlCodeAuditRule)

// ───────────────────── ① 分享入口改名 ─────────────────────

test('① 语言包：代码审计规则的分享入口已改名「分享到云端」', () => {
  assert.equal(langGet(cnRaw, 'CaAudit.Action.ShareToCloud'), '分享到云端')
  assert.equal(langGet(enRaw, 'CaAudit.Action.ShareToCloud'), 'Share to Cloud')
})

test('① 改名范围：三处已改名，但不得波及其它模块的分享入口', () => {
  // 2026-10-11 同日两轮：代码审计规则 → 技能库配置 → 提示词组配置，三处都改成「分享到云端」。
  assert.equal(langGet(cnRaw, 'CaAudit.Action.ShareToCloud'), '分享到云端')
  assert.equal(langGet(cnRaw, 'AiSkill.Action.ShareToCloud'), '分享到云端')
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.ShareToCloud'), '分享到云端')
  // ★ 反向锚点：路径扫描（目录字典）的分享入口是「分享到云商店」，与本轮改名无关，
  //   一旦有人做全局字符串替换把它也改成「分享到云端」，这条立刻变红。
  assert.equal(langGet(cnRaw, 'PathScan.Action.ShareToCloud'), '分享到云商店')
})

test('① 组件仍用 CaAudit.Action.ShareToCloud 渲染两个列表的分享项', () => {
  const n = (tpl.match(/\$t\('CaAudit\.Action\.ShareToCloud'\)/g) || []).length
  assert.ok(n >= 2, `代码审计规则与误报规则两个菜单都必须用它，实际 ${n} 处`)
})

// ───────────────────── ② 一键拉取云端规则 ─────────────────────

test('② 两个列表的右键都必须有「一键拉取云端规则」菜单项', () => {
  const n = (tpl.match(/\$t\('CaAudit\.Action\.PullCloud'\)/g) || []).length
  assert.ok(n >= 2, `两个列表各一处，实际 ${n} 处`)
  assert.match(tpl, /@click="ctxPullCaRules\(\)"/, '规则列表必须绑 ctxPullCaRules')
  assert.match(tpl, /@click="ctxPullCaSuppress\(\)"/, '误报列表必须绑 ctxPullCaSuppress')
})

test('② 命令字必须与控制器 TcpGuiData.go 逐字一致（写错＝永远等不到回执）', () => {
  for (const cmd of ['PullCloudCaRules', 'PullCloudCaSuppressRules']) {
    assert.ok(script.includes(`'${cmd}'`), `GUI 侧必须发送 ${cmd}`)
    assert.ok(ctlTcpGui.includes(`tcpData.Command2Str == "${cmd}"`), `控制器必须分发 ${cmd}`)
    assert.ok(ctlTcpGui.includes(`fun.${cmd}(conn, tcpData)`), `控制器必须绑定 fun.${cmd}`)
  }
})

test('② 在途必须早退 + 兜底复位（否则连点重复下载、不可达时永久卡"拉取中"）', () => {
  for (const [fn, flag] of [['function ctxPullCaRules(', 'pullingCaRules'], ['function ctxPullCaSuppress(', 'pullingCaSuppress']] as const) {
    const body = slice(script, fn, 1200)
    assert.match(body, new RegExp(`if\\s*\\(\\s*${flag}\\.value\\s*\\)`), `${fn} 在途时必须早退`)
    assert.match(body, new RegExp(`${flag}\\.value\\s*=\\s*true`), `${fn} 必须置在途标记`)
    assert.match(body, /window\.setTimeout\(/, `${fn} 必须有兜底定时器`)
    assert.match(body, /30000/, `${fn} 兜底超时应为 30s`)
  }
})

test('② 回执必须清在途标记并重拉列表（来源列标记依赖云端归档缓存）', () => {
  assert.match(script, /'PullCloudCaRulesResult'/, '必须处理 PullCloudCaRulesResult')
  assert.match(script, /'PullCloudCaSuppressRulesResult'/, '必须处理 PullCloudCaSuppressRulesResult')
  const ruleBody = slice(script, 'function handlePullCaRuleResult(', 700)
  assert.match(ruleBody, /pullingCaRules\.value\s*=\s*false/, '规则列表回执必须清在途')
  assert.match(ruleBody, /loadRules/, '规则列表回执必须重拉规则')
  const suppBody = slice(script, 'function handlePullCaSuppressResult(', 700)
  assert.match(suppBody, /pullingCaSuppress\.value\s*=\s*false/, '误报列表回执必须清在途')
  assert.match(suppBody, /loadSuppress/, '误报列表回执必须重拉误报列表')
})

test('② 拉取结果订阅必须不回放历史（一次性事件，切 tab 不该重复弹旧结果）', () => {
  for (const ch of ['ca_rule_pull_result', 'ca_suppress_pull_result']) {
    const at = script.indexOf(`'${ch}'`)
    assert.ok(at >= 0, `必须订阅 ${ch}`)
    // 订阅写法是多行箭头函数：锚到"闭合 + , false)"，不用字符窗口去猜结构
    const tail = script.slice(at, at + 600)
    assert.match(tail, /\}\s*,\s*false\s*\)/, `${ch} 必须 replayHistory=false`)
  }
})

test('② 控制器一键拉取必须**强制**同步（否则版本未变直接跳过，点了"没反应"）', () => {
  const ca = blockOf(ctlCa, 'func (fun *ScanFunService) PullCloudCaRules(')
  assert.match(ca, /SyncCloudCaRules\(true\)/, '代码审计规则必须强制同步')
  assert.ok(!ca.includes('SyncCloudCaRules(false)'), '不得用 (false)')
  const sp = blockOf(ctlSupp, 'func (fun *ScanFunService) PullCloudCaSuppressRules(')
  assert.match(sp, /SyncCloudCaSuppress\(true\)/, '误报规则必须强制同步')
  assert.ok(!sp.includes('SyncCloudCaSuppress(false)'), '不得用 (false)')
})

// ───────────────────── ③ 「来源」胶囊列 ─────────────────────

test('③ 两个列表都必须有「来源」列表头，且表体走 sourceBadges', () => {
  const n = (tpl.match(/\$t\('CaAudit\.Col\.Source'\)/g) || []).length
  assert.ok(n >= 2, `两个列表各一个表头，实际 ${n} 处`)
  assert.match(tpl, /sourceBadges\(r\)/, '规则列表必须用 sourceBadges 渲染胶囊')
  assert.match(tpl, /sourceBadges\(sp\)/, '误报列表必须用 sourceBadges 渲染胶囊')
})

test('③ 「来源」列必须紧跟在「规则名称」之后（位置写错用户找不到）', () => {
  const nameAt = tpl.indexOf("$t('common.name')")
  const srcAt = tpl.indexOf("$t('CaAudit.Col.Source')")
  assert.ok(nameAt >= 0 && srcAt > nameAt, '来源列必须在名称列之后')
})

test('③ 胶囊判定必须走控制器回填的 Cloud/CloudSame/CloudOnly，前端不得自己猜', () => {
  const body = slice(script, 'function sourceBadges(', 900)
  assert.match(body, /item\.CloudOnly\s*===\s*true/, '必须读 CloudOnly（仅云端只亮一个胶囊）')
  assert.match(body, /item\.Cloud\s*===\s*true/, '必须读 Cloud')
  assert.match(body, /item\.CloudSame\s*===\s*true/, '必须读 CloudSame')
  assert.match(body, /CaAudit\.Source\.CloudDiff/, '有差异必须用 CloudDiff 文案（不能与完全一致混为一谈）')
  assert.match(body, /CaAudit\.Source\.CloudOnly/, '仅云端必须用 CloudOnly 文案')
})

test('③ 控制器装饰器必须回填三个只读标记，且列表 = 本地 ∪ 云端独有', () => {
  const body = blockOf(ctlCa, 'func decorateCaRulesForGui(')
  assert.match(body, /it\.Cloud\s*=\s*true/, '必须标 Cloud')
  assert.match(body, /it\.CloudSame\s*=\s*true/, '必须标 CloudSame')
  assert.match(body, /cloudCaRuleToGuiItem\(rules\[ide\]\)/, '云端独有行必须走 cloudCaRuleToGuiItem 组装')
  assert.match(body, /sort\.Strings\(onlyIdes\)/, '云端独有行必须排序（否则每次刷新顺序抖动）')
  // 2027-01-02 更新字面：内容键升级为 CaRuleCanonKey（先规范化再 CaRuleContentKey，与 CaRuleSync.go 分享/归档侧同口径）
  assert.match(body, /common\.CaRuleCanonKey\(caRuleToCloud\(r, ideById\)\)/,
    '一致性判定必须用与分享/归档同一套内容键（口径不一致会永远判不出"一致"）')
  // 仅云端行构造器里必须标 CloudOnly（否则界面会把它当本地行）
  const mk = blockOf(ctlCa, 'func cloudCaRuleToGuiItem(')
  assert.match(mk, /CloudOnly:\s*true/, '仅云端行必须标 CloudOnly')
  assert.match(mk, /Cloud:\s*true/, '仅云端行 Cloud 也必须为真（云端存在）')
})

test('③ 未同步过云端时必须一条都不标（宁可显示"仅本地"，不误报"云端没有"）', () => {
  const body = blockOf(ctlCa, 'func decorateCaRulesForGui(')
  const nilBranch = blockOf(body, 'if cloud == nil')
  assert.match(nilBranch, /caRuleGuiItem\{CodeAuditRule:\s*r\}/, '未同步分支必须原样返回本地行')
  assert.ok(!nilBranch.includes('Cloud:'), '未同步分支不得标任何来源标记')
})

test('③ 误报规则侧与规则侧同口径（两处少一处＝另一个列表永远只显示「本地」）', () => {
  const body = blockOf(ctlSupp, 'func decorateCaSuppressForGui(')
  assert.match(body, /it\.Cloud\s*=\s*true/, '必须标 Cloud')
  assert.match(body, /it\.CloudSame\s*=\s*true/, '必须标 CloudSame')
  assert.match(body, /cloudCaSuppressToGuiItem\(k, rules\[k\]\)/, '云端独有条目必须走 cloudCaSuppressToGuiItem 组装')
  assert.match(body, /caSuppressCloudCachedKeys\(\)/, '必须查云端命中语义键缓存')
  const mk = blockOf(ctlSupp, 'func cloudCaSuppressToGuiItem(')
  assert.match(mk, /CloudOnly:\s*true/, '仅云端条目必须标 CloudOnly')
})

test('③ 两个回包入口都必须接装饰器（只改一个＝另一个列表没有来源列）', () => {
  assert.match(ctlCmd, /List:\s*decorateCaRulesForGui\(list\)/, 'GetCodeAuditRuleTree 回包必须装饰')
  assert.match(ctlCmd, /List:\s*decorateCaSuppressForGui\(list\)/, 'GetCodeAuditSuppressList 回包必须装饰')
})

test('③ 语言包：四个来源文案中英齐全', () => {
  for (const [k, cn, en] of [
    ['CaAudit.Col.Source', '来源', 'Source'],
    ['CaAudit.Source.Local', '本地', 'Local'],
    ['CaAudit.Source.Cloud', '云端', 'Cloud'],
    ['CaAudit.Source.CloudOnly', '仅云端', 'Cloud only'],
  ] as const) {
    assert.equal(langGet(cnRaw, k), cn, `cn ${k}`)
    assert.equal(langGet(enRaw, k), en, `en ${k}`)
  }
  assert.ok(String(langGet(cnRaw, 'CaAudit.Source.CloudDiff')).includes('差异'), '有差异文案必须写明差异')
})

test('③ 「本地」胶囊不得是灰色（与全局扫描过滤规则同款：通道极差 + 色相正断言）', () => {
  const at = cssRaw.indexOf('.ca-src-local')
  assert.ok(at >= 0, 'CSS 必须定义 .ca-src-local')
  const rule = cssRaw.slice(at, cssRaw.indexOf('}', at) + 1)
  /** 取某属性的首个十六进制色值并解析为 RGB */
  const hexOf = (prop: string): number[] => {
    const m = new RegExp(`${prop}\\s*:\\s*#([0-9a-fA-F]{6})`).exec(rule)
    assert.ok(m, `.ca-src-local 必须为 ${prop} 给出 6 位十六进制色值`)
    const h = m![1]
    return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16))
  }
  for (const prop of ['background', 'color']) {
    const [r, g, b] = hexOf(prop)
    const spread = Math.max(r, g, b) - Math.min(r, g, b)
    assert.ok(spread >= 12, `.ca-src-local 的 ${prop} 不得是中性灰（通道极差 ${spread} < 12）`)
    assert.ok(b > g, `.ca-src-local 的 ${prop} 必须是紫罗兰系（蓝分量应大于绿分量）`)
  }
  assert.ok(!/gray|grey|silver/i.test(rule), '.ca-src-local 不得使用 gray/grey 字面量')
})

test('③ 四个来源胶囊都必须有底色', () => {
  for (const sel of ['.ca-src-local', '.ca-src-cloud', '.ca-src-cloud-diff', '.ca-src-cloud-only']) {
    const at = cssRaw.indexOf(sel)
    assert.ok(at >= 0, `CSS 必须定义 ${sel}`)
    assert.match(cssRaw.slice(at, cssRaw.indexOf('}', at) + 1), /background\s*:/, `${sel} 必须有 background`)
  }
})

// ───────────────────── ④ 仅显示云端规则 ─────────────────────

test('④ 规则列表右键必须有「仅显示云端规则」，且筛选口径 = 只留 CloudOnly 行', () => {
  assert.match(tpl, /\$t\('CaAudit\.Action\.OnlyCloudRules'\)/, '必须有该菜单项')
  assert.match(tpl, /setRuleView\('cloud'\)/, '必须绑到 setRuleView(cloud)')
  const body = blockOf(script, 'const filteredRules = computed<CaRuleItem[]>(')
  assert.match(body, /ruleViewFilter\.value\s*===\s*'cloud'\s*&&\s*r\.CloudOnly\s*!==\s*true/,
    '筛选必须是"只留 CloudOnly 行"（本地规则与两边都有的都不显示）')
  assert.match(body, /ruleViewFilter\.value\s*===\s*'combine'/, '不得把既有的"仅显示关联规则"改坏')
})

test('④ 误报列表右键同样有「仅显示云端规则」与「显示全部」', () => {
  assert.match(tpl, /setSuppressView\('cloud'\)/, '必须绑到 setSuppressView(cloud)')
  assert.match(tpl, /setSuppressView\('all'\)/, '必须能切回全部（否则筛选后回不去）')
  const body = blockOf(script, 'const filteredSuppressList = computed<CaSuppressItem[]>(')
  assert.match(body, /suppressViewFilter\.value\s*===\s*'cloud'/, '误报列表必须有 cloud 筛选分支')
  assert.match(body, /sp\.CloudOnly\s*===\s*true/, '筛选必须是"只留 CloudOnly 行"')
})

test('④ 菜单项必须带当前态高亮（ca-ctx-on），否则用户不知道正处在筛选态', () => {
  const n = (tpl.match(/'ca-ctx-on':\s*ruleViewFilter\s*===\s*'cloud'/g) || []).length
  const m = (tpl.match(/'ca-ctx-on':\s*suppressViewFilter\s*===\s*'cloud'/g) || []).length
  assert.ok(n >= 1 && m >= 1, `两个列表都要高亮，实际 rule=${n} suppress=${m}`)
})

test('④ 切换筛选必须关菜单（菜单挂在已切换的列表上会显得"点了没反应"）', () => {
  assert.match(blockOf(script, 'function setRuleView('), /closeRuleMenu\(\)/, 'setRuleView 必须关规则菜单')
  assert.match(blockOf(script, 'function setSuppressView('), /closeSuppressMenu\(\)/, 'setSuppressView 必须关误报菜单')
})

test('④ 语言包：仅显示云端规则中英齐全', () => {
  assert.equal(langGet(cnRaw, 'CaAudit.Action.OnlyCloudRules'), '仅显示云端规则')
  assert.equal(langGet(enRaw, 'CaAudit.Action.OnlyCloudRules'), 'Show cloud-only rules')
})

// ───────────────────── ⑤ 仅云端行不可编辑 ─────────────────────

test('⑤ 控制器必须给云端独有行虚拟主键（否则 Id 全空 ⇒ Vue key 重复、勾选串行）', () => {
  assert.match(ctlCa, /const caRuleCloudOnlyIdPrefix = "cloud:"/, '必须有虚拟主键前缀常量')
  assert.match(ctlCa, /Id:\s*caRuleCloudOnlyIdPrefix \+ cr\.RuleIde/, '云端独有行 Id 必须带前缀')
  assert.match(blockOf(ctlCa, 'func isVirtualCloudRuleId('), /HasPrefix/, '必须有虚拟主键判定函数')
})

test('⑤ 模板必须禁用「仅云端」行的编辑/删除/勾选/启用开关', () => {
  assert.match(tpl, /v-if="!r\.CloudOnly"[^>]*@click\.stop="editRule\(r\)"/, '编辑按钮必须对仅云端行隐藏')
  assert.match(tpl, /!r\.Builtin && !r\.CloudOnly/, '删除按钮必须排除仅云端行')
  assert.match(tpl, /v-if="!sp\.CloudOnly"[^>]*@click="editSuppress\(sp\)"/, '误报编辑按钮必须对仅云端行隐藏')
  assert.ok((tpl.match(/:disabled="r\.CloudOnly === true"/g) || []).length >= 2, '规则行勾选框与启用开关都要禁用')
  assert.ok((tpl.match(/:disabled="sp\.CloudOnly === true"/g) || []).length >= 2, '误报行勾选框与启用开关都要禁用')
})

test('⑤ handler 层必须早退（按钮禁用之外的第二道防线：右键菜单是另一条路径）', () => {
  // isCloudOnly 的参数是**内联对象类型**（`{ CloudOnly?: boolean }`），花括号配平会取到类型字面量 ⇒ 用切片断言
  assert.match(slice(script, 'function isCloudOnly(', 200), /item\?\.CloudOnly\s*===\s*true/,
    'isCloudOnly 必须按 CloudOnly === true 判定')
  for (const [anchor, need] of [
    ['function editRule(', /isCloudOnly\(r\)/],
    ['function delRule(', /isCloudOnly\(r\)/],
    ['function toggleRuleEnabled(', /isCloudOnly\(r\)/],
    ['function editSuppress(', /isCloudOnly\(sp\)/],
    ['function delSuppress(', /isCloudOnly\(sp\)/],
    ['function ctxEditRule(', /isCloudOnly\(r\)/],
    ['function ctxDelRule(', /isCloudOnly\(r\)/],
    ['function ctxNewSuppressForRule(', /isCloudOnly\(r\)/],
    ['function ctxEditSuppress(', /isCloudOnly\(sp\)/],
    ['function ctxDelSuppress(', /isCloudOnly\(sp\)/],
  ] as const) {
    assert.match(blockOf(script, anchor), need, `${anchor} 必须对仅云端行早退`)
  }
})

test('⑤ 仅云端行必须不参与勾选/批量操作（否则会把虚拟主键当本地 Id 用）', () => {
  assert.match(script, /const checkablePageRules = computed<CaRuleItem\[\]>\(\(\) => pagedRules\.value\.filter\(r => !isCloudOnly\(r\)\)\)/,
    '规则表全选必须只看可勾选行')
  assert.match(blockOf(script, 'const checkablePageSuppress = computed<CaSuppressItem[]>('), /!isCloudOnly\(sp\)/,
    '误报表全选必须只看可勾选行')
  assert.match(blockOf(script, 'function batchDeleteChecked('), /!isCloudOnly\(r\)/, '批量删除必须排除仅云端行')
  assert.match(blockOf(script, 'function ctxShareCaRulesToCloud('), /!isCloudOnly\(r\)/, '分享勾选必须排除仅云端行')
})

test('⑤ 仅云端行必须给一个「拉取到本地」出口（否则用户看到行却无从下手）', () => {
  assert.match(tpl, /CaAudit\.Action\.PullThis/, '必须渲染拉取到本地的按钮/文案')
  assert.match(tpl, /v-if="r\.CloudOnly"[^>]*@click\.stop="ctxPullCaRules\(\)"/, '规则行内必须能一键拉取')
  assert.match(tpl, /v-if="sp\.CloudOnly"[^>]*@click="ctxPullCaSuppress\(\)"/, '误报行内必须能一键拉取')
  assert.equal(langGet(cnRaw, 'CaAudit.Action.PullThis'), '拉取到本地')
  assert.equal(langGet(enRaw, 'CaAudit.Action.PullThis'), 'Pull to local')
})

// ───────────────────── ⑥ 卸载清理 / 拉取文案 ─────────────────────

test('⑥ 卸载必须清兜底定时器（否则组件销毁后仍写已失效的 ref）', () => {
  assert.match(blockOf(script, 'onUnmounted('), /clearPullTimeouts\(\)/, 'onUnmounted 必须清定时器')
})

test('⑥ 拉取失败/进行中的文案中英齐全（否则英文界面显示裸键）', () => {
  for (const k of ['Pulling', 'PullingShort', 'PullBusy', 'PullDone', 'PullNoChange', 'PullFailed', 'NoApi']) {
    assert.equal(typeof langGet(cnRaw, `CaAudit.Alert.${k}`), 'string', `cn CaAudit.Alert.${k}`)
    assert.equal(typeof langGet(enRaw, `CaAudit.Alert.${k}`), 'string', `en CaAudit.Alert.${k}`)
  }
})

test('⑥ 占位符序列中英一致（{n}/{total} 写错会渲染出字面量）', () => {
  const ph = (s: string) => (s.match(/\{\w+\}/g) || []).sort().join(',')
  for (const k of ['PullDone', 'PullNoChange']) {
    assert.equal(ph(String(langGet(enRaw, `CaAudit.Alert.${k}`))), ph(String(langGet(cnRaw, `CaAudit.Alert.${k}`))),
      `CaAudit.Alert.${k} 的中英占位符必须一致`)
  }
})
