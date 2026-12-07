/**
 * AI 渗透代理 › 技能库配置 的云端能力（2026-10-11）
 *
 * 与 tests/codeAuditCloudSource.test.ts 同构（同一套交互在另一个列表上再来一遍），
 * 钉住这些**坏了也不报错**的形态——功能静默不出现，或体验崩而没人知道：
 *   ① 右键「分享到 TestSecVulnService」已改名「分享到云端」（且不误伤「提示词组配置」的同名菜单）；
 *   ② 右键新增「一键拉取云端配置」：命令字两端逐字一致（写错＝永远等不到回执），
 *      在途早退 + 30 秒兜底（连点会重复全量下载；控制器不可达时按钮永久卡在"拉取中"），
 *      控制器侧必须 **force=true**（否则归档版本哈希没变就直接跳过 ⇒ 用户"点了没反应"）；
 *      合并语义 = 按技能名**只增不删**（重复丢弃、不重复保留）；
 *   ③ 「启用」胶囊**前面**新增来源胶囊，三种形态：本地 / 本地+云端 / 云端，
 *      标记必须由控制器回填（前端不得自己猜），未同步过云端时一条都不标；
 *   ④ 右键新增两组视图筛选：来源（仅显示云端配置 / 仅显示本地配置）
 *      与多语言（仅显示未完成 / 不显示未完成）；
 *   ⑤ 「仅云端」行是虚拟主键（cloud:<技能名>），本地没有实体 ⇒ 编辑/勾选/全选都必须挡住
 *      （**按钮禁用之外还必须在 handler 里早退**：右键菜单与点击行是两条路径）；
 *   ⑥ 一键补全多语言配置：只补**内置翻译表覆盖**的技能，不动基准语言正文。
 *
 * ⚠️ 断言前**必须剥注释**：解释性注释本身就写着这些关键字，不剥会被注释满足 ⇒ 假绿。
 *
 * 跑法：
 *   cd TestSecScanGui && node --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/skillLibCloudSource.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/subcomponent/AiAgent/SkillLibTab.vue')
const cnRaw = read('../GuiConfig/language/cn.json')
const enRaw = read('../GuiConfig/language/en.json')
const ctlTcpGui = read('../../TestSecController/dispatch/TcpGuiData.go')
const ctlSkillSync = read('../../TestSecController/dispatch/SkillSync.go')
const ctlAiAgent = read('../../TestSecController/dispatch/AiAgent.go')
const ctlSeed = read('../../TestSecController/service/AiSeedSkills.go')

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

/** 取 anchor 之后的一段源码（够长即可；不做结构推断，避免"字符窗口"式误判） */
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

/**
 * 取两个锚点之间的源码（**结构边界**）。
 * ★ 不能用"字符窗口"（slice 固定长度）：窗口一跨到下一个同形结构，断言就被**下一个结构**满足 ⇒ 假绿
 *   （实测：700 字符窗口会跨到 skill_lang_result 订阅，它的 `}, false))` 让"不回放历史"断言永远绿）。
 */
function between(src: string, a: string, b: string, fallbackLen = 400): string {
  const at = src.indexOf(a)
  assert.ok(at >= 0, `源码中应存在 ${a}`)
  const end = src.indexOf(b, at + a.length)
  return end >= 0 ? src.slice(at, end) : src.slice(at, at + fallbackLen)
}

/** 取语言包里点分路径的值 */
function langGet(json: string, path: string): unknown {
  return path.split('.').reduce<any>((acc, k) => (acc == null ? acc : acc[k]), JSON.parse(json))
}

const script = stripJsComments(vueRaw)
const tpl = stripHtmlComments(vueRaw)

// ══════════════════════════════════════════════════════════════
// ① 右键菜单改名「分享到云端」（且不误伤「提示词组配置」的同名菜单）
// ══════════════════════════════════════════════════════════════

test('① 技能库「分享到 TestSecVulnService」已改名「分享到云端」', () => {
  const v = langGet(cnRaw, 'AiSkill.Action.ShareToCloud')
  assert.equal(v, '分享到云端', `cn 的 AiSkill.Action.ShareToCloud 应为「分享到云端」，实际 ${JSON.stringify(v)}`)
  const e = langGet(enRaw, 'AiSkill.Action.ShareToCloud')
  assert.equal(e, 'Share to Cloud')
})

test('① 「提示词组配置」的同名菜单随后也改名（两处都改成「分享到云端」）', () => {
  // 2026-10-11 后半轮：提示词组配置做了同款改造 ⇒ 旧串在 cn.json 里已**清零**。
  // ★ 写成"应剩 0 处"而不是"至少 1 处"：后者在"两处都改"和"一处都没改"下都可能成立 ⇒ 假绿。
  const others = (cnRaw.match(/分享到 TestSecVulnService/g) || []).length
  assert.equal(others, 0, `两处菜单都已改名，cn.json 里不应再有「分享到 TestSecVulnService」，实际 ${others} 处`)
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.ShareToCloud'), '分享到云端')
  assert.equal(langGet(enRaw, 'AiPrompt.Action.ShareToCloud'), 'Share to Cloud')
})

test('① 命令字不变（改的只是文案，ShareSkillsToCloud 仍要注册）', () => {
  assert.ok(/ShareSkillsToCloud/.test(script), 'SkillLibTab 仍应发送 ShareSkillsToCloud')
  assert.ok(/Command2Str == "ShareSkillsToCloud"/.test(ctlTcpGui), '控制器仍应注册 ShareSkillsToCloud')
})

// ══════════════════════════════════════════════════════════════
// ② 一键拉取云端配置
// ══════════════════════════════════════════════════════════════

test('② GUI 发送的命令字与控制器注册逐字一致（写错＝永远等不到回执）', () => {
  assert.ok(/sendAction\('PullCloudSkills'\)/.test(script), 'GUI 应发送 PullCloudSkills')
  assert.ok(/Command2Str == "PullCloudSkills"/.test(ctlTcpGui), '控制器应注册 PullCloudSkills')
  // 回执命令字两侧也要一致
  assert.ok(/PullCloudSkillsResult/.test(script), 'GUI 应识别 PullCloudSkillsResult')
  assert.ok(/"PullCloudSkillsResult"/.test(ctlSkillSync), '控制器应回包 PullCloudSkillsResult')
})

test('② 控制器必须 force=true（否则归档哈希没变就跳过 ⇒ 用户"点了没反应"）', () => {
  const fn = blockOf(ctlSkillSync, 'func (fun *ScanFunService) PullCloudSkills(')
  assert.ok(/SyncCloudSkills\(true\)/.test(fn), '一键拉取必须强制同步：SyncCloudSkills(true)')
})

test('② 合并语义 = 按技能名只增不删（重复丢弃、不重复保留）', () => {
  const fn = blockOf(ctlSkillSync, 'func mergeCloudSkills(')
  // 只增不删的落点在 PlanSkillMerge（按名判重、本地已有则跳过）
  assert.ok(/PlanSkillMerge/.test(fn), 'mergeCloudSkills 必须走按名判重的 PlanSkillMerge')
  const commonSk = read('../../TestSecController/common/SkillCloud.go')
  // 语义说明写在 doc 注释里（这里要看注释，不剥）
  const doc = slice(commonSk, '// PlanSkillMerge 纯函数', 400)
  assert.ok(/只增不删/.test(doc), 'PlanSkillMerge 的语义说明必须是"只增不删"（本地已有同名技能不被云端覆盖）')
  // 可度量的正文形态：命中"本地已有/本批已见" ⇒ 只计数并跳过，绝不覆盖本地
  const plan = blockOf(commonSk, 'func PlanSkillMerge(')
  assert.ok(/if exist\[k\] \|\| seen\[k\] \{\s*skipped\+\+\s*continue/.test(plan),
    'PlanSkillMerge 必须在"本地已有同名"时 skipped++ 并 continue（不得覆盖本地）')
  assert.ok(/fresh = append\(fresh, ng\)/.test(plan), '只有"本地没有的"才追加进 fresh')
  assert.ok(!/copy\(|local\[/.test(plan), '不得出现"用云端改写本地"的写回动作')
})

test('② 在途早退 + 30 秒兜底（连点重复下载 / 回包丢失后按钮永久卡住）', () => {
  const fn = blockOf(script, 'function ctxPullCloud(')
  assert.ok(/pulling\.value/.test(fn), 'ctxPullCloud 必须有在途早退（pulling）')
  assert.ok(/armTimeout\('pull'\)/.test(fn), 'ctxPullCloud 必须挂兜底定时器')
  const arm = blockOf(script, 'function armTimeout(')
  assert.ok(/30000/.test(arm), '兜底定时器必须是 30 秒')
  // 回执必须清掉定时器与在途标记，否则下一次拉取会被误判为"在途"
  const h = blockOf(script, 'function handlePullResult(')
  assert.ok(/clearTimeout\(pullTimer\)/.test(h), '回执必须清定时器')
  assert.ok(/pulling\.value = false/.test(h), '回执必须清在途标记')
})

test('② 两条结果订阅都必须不回放历史（否则重连会把旧回包当新结果再弹一次）', () => {
  // ★ 窗口必须是**结构边界**：固定长度窗口会跨到下一个订阅，被它的 `}, false))` 满足 ⇒ 假绿
  const pull = between(script, "tcpBus.on('skill_pull_result'", "tcpBus.on('skill_lang_result'")
  assert.ok(!/skill_lang_result/.test(pull), '窗口不得跨到下一个订阅')
  assert.ok(/\}\s*,\s*false\s*\)\s*\)/.test(pull), 'skill_pull_result 订阅必须传 replayHistory=false')
  const lang = between(script, "tcpBus.on('skill_lang_result'", 'getCachedAiConfig')
  assert.ok(!/skill_pull_result/.test(lang), '窗口不得跨到上一个订阅')
  assert.ok(/\}\s*,\s*false\s*\)\s*\)/.test(lang), 'skill_lang_result 订阅必须传 replayHistory=false')
})

test('② 拉取后必须重拉配置（否则列表不变、来源胶囊不刷新）', () => {
  const h = blockOf(script, 'function handlePullResult(')
  assert.ok(/reloadSkills\(\)/.test(h), 'handlePullResult 成功后必须重拉配置')
  const reload = blockOf(script, 'function reloadSkills(')
  assert.ok(/syncSkillMeta\(\)/.test(reload), 'reloadSkills 必须同步只读标记（来源胶囊/多语言/仅云端行）')
})

// ══════════════════════════════════════════════════════════════
// ③ 来源胶囊（在「启用」胶囊**前面**）
// ══════════════════════════════════════════════════════════════

test('③ 来源胶囊必须渲染在「启用/停用」胶囊之前', () => {
  const head = slice(tpl, 'class="sk-item-head"', 700)
  const atSrc = head.indexOf('sk-src-badge')
  const atEnabled = head.indexOf('sk-item-badge')
  assert.ok(atSrc >= 0, '技能行必须有来源胶囊 sk-src-badge')
  assert.ok(atEnabled >= 0, '技能行必须有启用胶囊 sk-item-badge')
  assert.ok(atSrc < atEnabled, `来源胶囊必须在启用胶囊之前（src@${atSrc} < enabled@${atEnabled}）`)
})

test('③ 三态：仅本地=本地 / 两边都有=本地+云端 / 仅云端=云端', () => {
  const fn = blockOf(script, 'function sourceBadge(')
  assert.ok(/isCloudOnly\(s\)/.test(fn), '仅云端分支必须在最前（否则会被"本地"兜底吞掉）')
  // ★ 必须锚在 `text: t('...')` 这一支上：只写 /Source\.Both/ 会被 BothSameTip / BothDiffTip 顺带满足 ⇒ 假绿
  assert.ok(/text: t\('AiSkill\.Source\.CloudOnly'\)/.test(fn), '仅云端应显示 Source.CloudOnly')
  assert.ok(/text: t\('AiSkill\.Source\.Both'\)/.test(fn), '两边都有应显示 Source.Both（一枚「本地+云端」胶囊）')
  assert.ok(/text: t\('AiSkill\.Source\.Local'\)/.test(fn), '仅本地应显示 Source.Local')
})

test('③ 有差异必须换色（否则「本地+云端」看不出云端版本不同）', () => {
  const fn = blockOf(script, 'function sourceBadge(')
  // ★ 必须锚在**三元表达式整体**上：只断言 CloudSame 出现过，会被"两分支同色"蒙混过去
  //   （提示词组侧反向注入实测 GREEN，同款洞）。
  assert.ok(/cls:\s*f\.CloudSame === true \? 'sk-src-both' : 'sk-src-both-diff'/.test(fn),
    '两边都有的行必须按 CloudSame 区分两种底色（一致=蓝 / 有差异=琥珀），否则用户看不出云端版本与本地不同')
})

test('③ 标记只能由控制器回填（前端不得自己猜来源）', () => {
  const fn = blockOf(script, 'function sourceBadge(')
  // 三态判定必须全部基于 flagOf(s)（控制器回填）/ isCloudOnly，不得出现"按名字猜"之类的本地推断
  // ★ 锚在**比较的左值**：f 必须来自 flagOf(s)，且判据是 f.Cloud === true（只匹配标识符 ⇒ 改了取值来源照样全绿）
  assert.ok(/const f = flagOf\(s\)/.test(fn), '来源必须取自控制器下发的 SkillFlags（flagOf）')
  assert.ok(/f\.Cloud === true/.test(fn), '「两边都有」必须按 SkillFlags.Cloud 判定')
  assert.ok(!/skillLangs\.value\.includes/.test(fn), '来源胶囊不得用语言清单推断')
})

test('③ 控制器：未同步过云端时一条都不标**来源**（宁可全显「本地」，不误报"云端没有"）', () => {
  const fn = blockOf(ctlSkillSync, 'func decorateSkillsForGui(')
  assert.ok(/skillCloudCachedNames\(\)/.test(fn), '必须先取云端缓存')
  assert.ok(/if cloud == nil \{/.test(fn), '缓存为 nil（从未同步 / 陈旧）时必须走早退分支')
  assert.ok(/return flags, nil, langs/.test(fn), '早退分支不得下发云端独有行（cloudOnly 必须为 nil）')

  // ★ 界线：多语言完整性是**纯本地事实**，必须在拿到云端口径**之前**就算完。
  // 挂在守卫之后 ⇒ 从没同步过云端的机器点「仅显示多语言配置未完成」筛出空列表（不报错，用户以为都补完了）。
  const atGuard = fn.indexOf('if cloud == nil {')
  const atMiss = fn.indexOf('SkillIncompleteLangs(')
  assert.ok(atGuard >= 0 && atMiss >= 0, '守卫与多语言计算都要存在')
  assert.ok(atMiss < atGuard, `MissingLangs 必须在云端守卫之前计算（miss@${atMiss} < guard@${atGuard}）`)
  // Cloud / CloudSame 只允许出现在守卫之后
  const atCloud = fn.indexOf('f.Cloud = true')
  assert.ok(atCloud > atGuard, `Cloud 标记必须在守卫之后（cloud@${atCloud} > guard@${atGuard}）`)
})

test('③ 控制器：一致性判定必须复用「上传口径」的内容键', () => {
  const fn = blockOf(ctlSkillSync, 'func decorateSkillsForGui(')
  // 源码是两步：本地 → 云端结构（skillToCloud），再按**上传口径**算 SkillContentKey。
  // ★ 断言锚在赋值右值：f.CloudSame = common.SkillContentKey(g) == content[k]，另写一套比较逻辑 ⇒ 立刻红
  assert.ok(/g\s*:=\s*skillToCloud\(s\)/.test(fn), '必须先把本地技能转成云端结构 g（上传口径）')
  assert.ok(/f\.CloudSame\s*=\s*common\.SkillContentKey\(g\)\s*==\s*content\[k\]/.test(fn),
    '一致性必须复用上传口径的内容键 SkillContentKey(g)，另写一套比较逻辑会把"其实一致"的行误判成有差异')
})

test('③ 控制器：GetAiAgentConfig 必须下发三份只读数据', () => {
  const fn = blockOf(ctlAiAgent, 'func (fun *ScanFunService) GetAiAgentConfig(')
  assert.ok(/decorateSkillsForGui\(/.test(fn), 'GetAiAgentConfig 必须调装饰器')
  assert.ok(/SkillFlags:/.test(fn) && /CloudOnlySkills:/.test(fn) && /SkillLangs:/.test(fn),
    '三份只读数据都要进回包')
})

test('③ 只读标记不得进 AiConfig（AiConfig 是双向载荷，会被保存回传落盘）', () => {
  // 三份数据挂在结果层；AiConfig 里不能出现 SkillFlags/CloudOnlySkills
  const fn = blockOf(ctlAiAgent, 'func (fun *ScanFunService) GetAiAgentConfig(')
  assert.ok(!/AiConfig\.SkillFlags|cfg\.SkillFlags/.test(fn), '标记不得写进 AiConfig')
  const skill = blockOf(read('../../TestSecController/config/AiAgent.go'), 'type AiSkill struct')
  assert.ok(!/CloudOnly|SkillFlags/.test(skill), 'conf.AiSkill 不得带只读标记字段（否则随保存落盘并广播 AiAgent）')
})

test('③ 四种胶囊都要有底色，且「本地」不能是中性灰（三态要能一眼分开）', () => {
  const css = slice(vueRaw, '.sk-src-local {', 400)
  for (const cls of ['sk-src-local', 'sk-src-both', 'sk-src-both-diff', 'sk-src-cloud']) {
    assert.ok(css.includes(cls) || vueRaw.includes(`.${cls} {`), `应定义 .${cls}`)
  }
  // 正断言：本地胶囊的通道极差 ≥12（灰底会退化成"看不出区别"）
  const m = vueRaw.match(/\.sk-src-local\s*\{[^}]*background:\s*#([0-9a-fA-F]{6})/)
  assert.ok(m, '.sk-src-local 必须显式写 background')
  const hex = m[1]
  const r = parseInt(hex.slice(0, 2), 16), g = parseInt(hex.slice(2, 4), 16), b = parseInt(hex.slice(4, 6), 16)
  assert.ok(Math.max(r, g, b) - Math.min(r, g, b) >= 12,
    `「本地」胶囊不得用中性灰（通道极差 ${Math.max(r, g, b) - Math.min(r, g, b)} < 12）`)
})

test('③ 语言包：来源三态文案中英齐全', () => {
  for (const k of ['Local', 'LocalTip', 'Both', 'BothSameTip', 'BothDiffTip', 'CloudOnly', 'CloudOnlyTip']) {
    assert.ok(langGet(cnRaw, `AiSkill.Source.${k}`), `cn 缺 AiSkill.Source.${k}`)
    assert.ok(langGet(enRaw, `AiSkill.Source.${k}`), `en 缺 AiSkill.Source.${k}`)
  }
  assert.equal(langGet(cnRaw, 'AiSkill.Source.Both'), '本地+云端')
})

// ══════════════════════════════════════════════════════════════
// ④ 两组视图筛选
// ══════════════════════════════════════════════════════════════

test('④ 来源筛选：仅显示云端配置 = 只留云端独有行', () => {
  const fn = blockOf(script, 'const filteredSkills = computed(')
  assert.ok(/src === 'cloud'/.test(fn), '必须有 sourceFilter === cloud 分支')
  const line = fn.split('\n').find((l) => /src === 'cloud'/.test(l)) || ''
  assert.ok(/isCloudOnly\(s\)/.test(line), `「仅显示云端配置」口径必须是"只留 CloudOnly"，实际：${line.trim()}`)
})

test('④ 来源筛选：仅显示本地配置 = 云端没有的（云端独有行也必须排除）', () => {
  const fn = blockOf(script, 'const filteredSkills = computed(')
  const line = fn.split('\n').find((l) => /src === 'local'/.test(l)) || ''
  assert.ok(/!isCloudOnly\(s\)/.test(line),
    `「仅显示本地配置」必须显式排除云端独有行（否则 CloudOnly 会被当成"本地"混进来），实际：${line.trim()}`)
  assert.ok(/flagOf\(s\)\.Cloud !== true/.test(line))
})

test('④ 多语言筛选：仅显示未完成 / 不显示未完成', () => {
  const fn = blockOf(script, 'const filteredSkills = computed(')
  assert.ok(/lf === 'incomplete'/.test(fn) && /missingLangsOf\(s\)\.length > 0/.test(fn),
    '「仅显示多语言配置未完成」必须按 missingLangs 非空过滤')
  assert.ok(/lf === 'complete'/.test(fn) && /missingLangsOf\(s\)\.length === 0/.test(fn),
    '「不显示多语言配置未完成」必须按 missingLangs 为空过滤')
})

test('④ 切换筛选必须先关菜单（菜单是浮层，不关会盖住列表）', () => {
  const a = blockOf(script, 'function setSourceFilter(')
  const b = blockOf(script, 'function setLangFilter(')
  assert.ok(/closeSkillMenu\(\)/.test(a), 'setSourceFilter 必须关菜单')
  assert.ok(/closeSkillMenu\(\)/.test(b), 'setLangFilter 必须关菜单')
})

test('④ 菜单高亮当前筛选项（否则看不出生效的是哪一项）', () => {
  assert.ok(/'sk-ctx-on': sourceFilter === 'cloud'/.test(tpl), '「仅显示云端配置」要有选中高亮')
  assert.ok(/'sk-ctx-on': langFilter === 'incomplete'/.test(tpl), '「仅显示多语言未完成」要有选中高亮')
  assert.ok(/\.sk-ctx-item\.sk-ctx-on\s*\{/.test(vueRaw), '必须定义 .sk-ctx-on 样式')
})

test('④ 语言包：四个筛选文案中英齐全', () => {
  for (const k of ['OnlyCloud', 'OnlyLocal', 'OnlyIncomplete', 'HideIncomplete']) {
    assert.ok(langGet(cnRaw, `AiSkill.Action.${k}`), `cn 缺 AiSkill.Action.${k}`)
    assert.ok(langGet(enRaw, `AiSkill.Action.${k}`), `en 缺 AiSkill.Action.${k}`)
  }
  assert.equal(langGet(cnRaw, 'AiSkill.Action.OnlyCloud'), '仅显示云端配置')
  assert.equal(langGet(cnRaw, 'AiSkill.Action.OnlyLocal'), '仅显示本地配置')
  assert.equal(langGet(cnRaw, 'AiSkill.Action.OnlyIncomplete'), '仅显示多语言配置未完成')
  assert.equal(langGet(cnRaw, 'AiSkill.Action.HideIncomplete'), '不显示多语言配置未完成')
})

// ══════════════════════════════════════════════════════════════
// ⑤ 「仅云端」行不可编辑 / 不可勾选
// ══════════════════════════════════════════════════════════════

test('⑤ 控制器：云端独有行必须用虚拟主键（与本地同名条目区分）', () => {
  const fn = blockOf(ctlSkillSync, 'func decorateSkillsForGui(')
  assert.ok(/Key:\s*skillCloudOnlyKeyPrefix \+ k/.test(fn), '云端独有行必须带 cloud: 虚拟主键')
  const ctor = slice(ctlSkillSync, 'cloudOnly = append(cloudOnly, conf.SkillGuiItem{', 400)
  assert.ok(/CloudOnly:\s*true/.test(ctor), '云端独有行必须标 CloudOnly')
})

test('⑤ 模板层：勾选框对云端独有行禁用', () => {
  const head = slice(tpl, 'class="sk-item-head"', 400)
  assert.ok(/:disabled="isCloudOnly\(s\)"/.test(head), '勾选框必须 :disabled="isCloudOnly(s)"')
})

test('⑤ handler 层必须早退（点击行 / 勾选 / 全选三条路径）', () => {
  // 点击行：云端独有行没有本地实体，进编辑器也存不下去
  const sel = slice(script, 'function selectSkill(', 220)
  assert.ok(/if \(isCloudOnly\(s\)\) return/.test(sel), 'selectSkill 必须早退')
  // 勾选
  const tg = slice(script, 'const toggleChecked = (', 260)
  assert.ok(/if \(isCloudOnly\(s\)\) return/.test(tg), 'toggleChecked 必须早退')
  // 全选本页：云端独有行不得进入勾选集合
  const all = blockOf(script, 'const toggleAllOnPage = (')
  assert.ok(/!isCloudOnly\(s\)/.test(all), 'toggleAllOnPage 必须剔除云端独有行')
})

test('⑤ 保存只提交本地技能（云端独有行不得混进 skills）', () => {
  const save = blockOf(script, 'const save = (')
  assert.ok(/skills\.value/.test(save), 'save 应基于本地 skills')
  assert.ok(!/cloudOnlySkills\.value/.test(save), 'save 不得提交云端独有行')
  // 展示列表才是 本地 ∪ 云端（★ 锚点不能写 computed(：源码带泛型 computed<any[]>( 会找不到）
  const disp = slice(script, 'const displaySkills = computed', 200)
  assert.ok(/cloudOnlySkills\.value/.test(disp), 'displaySkills 必须并上云端独有行')
})

test('⑤ keyOf 必须优先用虚拟主键', () => {
  const fn = slice(script, 'const keyOf = (', 200)
  assert.ok(/s\?\.Key/.test(fn), 'keyOf 必须优先取虚拟主键 Key（否则两条同名不同源的条目会撞 key）')
})

// ══════════════════════════════════════════════════════════════
// ⑥ 一键补全多语言配置
// ══════════════════════════════════════════════════════════════

test('⑥ 命令字两端逐字一致', () => {
  assert.ok(/sendAction\('CompleteSkillLangs'\)/.test(script), 'GUI 应发送 CompleteSkillLangs')
  assert.ok(/Command2Str == "CompleteSkillLangs"/.test(ctlTcpGui), '控制器应注册 CompleteSkillLangs')
  assert.ok(/CompleteSkillLangsResult/.test(script), 'GUI 应识别 CompleteSkillLangsResult')
  assert.ok(/"CompleteSkillLangsResult"/.test(ctlSkillSync), '控制器应回包 CompleteSkillLangsResult')
})

test('⑥ 只补内置翻译表覆盖的技能（用户自建技能没有译文 ⇒ 保持未完成）', () => {
  const fn = blockOf(ctlSeed, 'func completeSkillLangs(')
  assert.ok(/seedSkillLangLookup\(/.test(fn), '必须查内置翻译表')
  assert.ok(/if !ok \{/.test(fn) || /if !ok \{\s*continue/.test(fn), '查不到译文的技能必须跳过（不做基准语言兜底填充）')
})

test('⑥ 不得改写基准语言正文（放宽后的唯一底线）', () => {
  const fn = blockOf(ctlSeed, 'func completeSkillLangs(')
  assert.ok(/code == base/.test(fn) || /code === base/.test(fn) || /code == base/.test(fn),
    '必须跳过基准语言块（base），只补其它语言')
  const attach = blockOf(ctlSeed, 'func attachSkillLang(')
  assert.ok(/Languages\[code\] =/.test(attach), 'attachSkillLang 只应写目标语言块')
  assert.ok(!/s\.Content =/.test(attach), 'attachSkillLang 不得改平面正文（基准语言）')
})

test('⑥ 已放宽：不再要求"正文与预置逐字一致"', () => {
  const fn = blockOf(ctlSeed, 'func migrateSkillsEnV18(')
  assert.ok(/completeSkillLangs\(existing, \[\]string\{"en"\}\)/.test(fn), '迁移应复用放宽后的补全逻辑')
  assert.ok(!/preset\[/.test(fn), '迁移里不应再出现"与预置正文逐字比对"的门控')
})

test('⑥ 在途早退 + 兜底 + 回执清理', () => {
  const fn = blockOf(script, 'function ctxCompleteLangs(')
  assert.ok(/completing\.value/.test(fn), 'ctxCompleteLangs 必须有在途早退')
  assert.ok(/armTimeout\('complete'\)/.test(fn), 'ctxCompleteLangs 必须挂兜底定时器')
  const h = blockOf(script, 'function handleCompleteResult(')
  assert.ok(/clearTimeout\(completeTimer\)/.test(h) && /completing\.value = false/.test(h),
    '回执必须清定时器与在途标记')
})

test('⑥ 卸载必须清掉所有兜底定时器（否则回调改已卸载的 ref）', () => {
  const fn = blockOf(script, 'onUnmounted(')
  assert.ok(/clearActionTimers\(\)/.test(fn), 'onUnmounted 必须调 clearActionTimers')
})

test('⑥ 语言包：补全相关文案中英齐全', () => {
  for (const k of ['CompleteLangs', 'Completing', 'PullCloud', 'Pulling']) {
    assert.ok(langGet(cnRaw, `AiSkill.Action.${k}`), `cn 缺 AiSkill.Action.${k}`)
    assert.ok(langGet(enRaw, `AiSkill.Action.${k}`), `en 缺 AiSkill.Action.${k}`)
  }
  for (const k of ['Pulling', 'PullDone', 'PullNoChange', 'PullFailed', 'CompleteDone', 'CompleteNone', 'CompleteFailed', 'NoApi']) {
    assert.ok(langGet(cnRaw, `AiSkill.Alert.${k}`), `cn 缺 AiSkill.Alert.${k}`)
    assert.ok(langGet(enRaw, `AiSkill.Alert.${k}`), `en 缺 AiSkill.Alert.${k}`)
  }
})

test('⑥ 占位符序列中英一致（{n}/{total} 写错会渲染出字面量）', () => {
  const ph = (s: string) => (s.match(/\{[a-zA-Z]+\}/g) || []).sort().join(',')
  for (const k of ['PullDone', 'PullNoChange', 'CompleteDone']) {
    assert.equal(ph(String(langGet(cnRaw, `AiSkill.Alert.${k}`))), ph(String(langGet(enRaw, `AiSkill.Alert.${k}`))),
      `AiSkill.Alert.${k} 的占位符序列中英不一致`)
  }
})
