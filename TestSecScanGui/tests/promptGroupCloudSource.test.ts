/**
 * AI 渗透代理 › 提示词组配置 的云端能力（2026-10-11）
 *
 * 与 tests/skillLibCloudSource.test.ts 同构（同一套交互在另一个列表上再来一遍）。
 * 钉住这些**坏了也不报错**的形态——功能静默不出现，或体验崩而没人知道：
 *   ① 右键「分享到 TestSecVulnService」已改名「分享到云端」；
 *   ② 右键新增「一键拉取云端配置」：命令字两端逐字一致（写错＝永远等不到回执），
 *      在途早退 + 30 秒兜底（连点会重复全量下载；控制器不可达时按钮永久卡在"拉取中"），
 *      控制器侧必须 **force=true**（否则归档版本哈希没变就直接跳过 ⇒ 用户"点了没反应"）；
 *      合并语义 = 按组名**只增不删**（重复丢弃、不重复保留）；
 *   ③ 列表项徽标**前面**新增来源胶囊，三种形态：本地 / 本地+云端 / 云端，
 *      标记必须由控制器回填（前端不得自己猜），未同步过云端时一条都不标；
 *   ④ 右键新增两组视图筛选：来源（仅显示云端配置 / 仅显示本地配置）
 *      与多语言（仅显示未完成 / 不显示未完成）；
 *   ⑤ 「仅云端」行是虚拟主键（cloud:<组名>），本地没有实体 ⇒ 编辑/勾选/全选都必须挡住
 *      （**按钮禁用之外还必须在 handler 里早退**：右键菜单与点击行是两条路径）；
 *   ⑥ 一次分享 = 云端一条待审核记录（控制器贯穿 UUID + 服务端同 UUID 合并追加），
 *      否则内置库 2000+ 组按 200 分批 ⇒ 云端出现 11 条记录要审 11 次。
 *
 * ⚠️ 断言前**必须剥注释**：解释性注释本身就写着这些关键字，不剥会被注释满足 ⇒ 假绿。
 *
 * 跑法：
 *   cd TestSecScanGui && node --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/promptGroupCloudSource.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/subcomponent/AiAgent/PromptGroupTab.vue')
const cnRaw = read('../GuiConfig/language/cn.json')
const enRaw = read('../GuiConfig/language/en.json')
const ctlTcpGui = read('../../TestSecController/dispatch/TcpGuiData.go')
const ctlPgSync = read('../../TestSecController/dispatch/PromptGroupSync.go')
const ctlAiAgent = read('../../TestSecController/dispatch/AiAgent.go')
const ctlPgConf = read('../../TestSecController/config/PromptGroupCloud.go')
const svcPublic = read('../../TestSecVulnService/internal/promptgroup/public.go')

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

/** 取 anchor 之后的一段源码（够长即可；不做结构推断） */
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
 * ★ 不能用"字符窗口"（slice 固定长度）：窗口一跨到下一个同形结构，断言就被**下一个结构**满足 ⇒ 假绿。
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
const ctlPgSyncNoComment = stripJsComments(ctlPgSync)

// ══════════════════════════════════════════════════════════════
// ① 右键菜单改名「分享到云端」
// ══════════════════════════════════════════════════════════════

test('① 「分享到 TestSecVulnService」已改名「分享到云端」', () => {
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.ShareToCloud'), '分享到云端')
  assert.equal(langGet(enRaw, 'AiPrompt.Action.ShareToCloud'), 'Share to Cloud')
})

test('① 命令字不变（改的只是文案，SharePromptGroupsToCloud 仍要注册）', () => {
  assert.ok(/SharePromptGroupsToCloud/.test(script), 'PromptGroupTab 仍应发送 SharePromptGroupsToCloud')
  assert.ok(/Command2Str == "SharePromptGroupsToCloud"/.test(ctlTcpGui), '控制器仍应注册 SharePromptGroupsToCloud')
})

test('① 控制器侧注释同步去掉了 TestSecVulnService 字样', () => {
  const line = (ctlTcpGui.split('\n').find((l) => /SharePromptGroupsToCloud/.test(l)) || '')
  assert.ok(!/TestSecVulnService/.test(line), `命令注册注释不应再写 TestSecVulnService，实际：${line.trim()}`)
})

// ══════════════════════════════════════════════════════════════
// ② 一键拉取云端配置
// ══════════════════════════════════════════════════════════════

test('② GUI 发送的命令字与控制器注册逐字一致（写错＝永远等不到回执）', () => {
  assert.ok(/sendAction\('PullCloudPromptGroups'\)/.test(script), 'GUI 应发送 PullCloudPromptGroups')
  assert.ok(/Command2Str == "PullCloudPromptGroups"/.test(ctlTcpGui), '控制器应注册 PullCloudPromptGroups')
  assert.ok(/PullCloudPromptGroupsResult/.test(script), 'GUI 应识别 PullCloudPromptGroupsResult')
  assert.ok(/"PullCloudPromptGroupsResult"/.test(ctlPgSync), '控制器应回包 PullCloudPromptGroupsResult')
})

test('② 控制器必须 force=true（否则归档哈希没变就跳过 ⇒ 用户"点了没反应"）', () => {
  const fn = blockOf(ctlPgSync, 'func (fun *ScanFunService) PullCloudPromptGroups(')
  assert.ok(/SyncCloudPromptGroups\(true\)/.test(fn), '一键拉取必须强制同步：SyncCloudPromptGroups(true)')
})

test('② 合并语义 = 按组名只增不删（重复丢弃、不重复保留）', () => {
  const fn = blockOf(ctlPgSync, 'func mergeCloudPromptGroups(')
  assert.ok(/PlanPromptGroupMerge/.test(fn), 'mergeCloudPromptGroups 必须走按名判重的 PlanPromptGroupMerge')
  const commonPg = read('../../TestSecController/common/PromptGroupCloud.go')
  const doc = slice(commonPg, '// PlanPromptGroupMerge 纯函数', 400)
  assert.ok(/只增不删/.test(doc), 'PlanPromptGroupMerge 的语义说明必须是"只增不删"（本地已有同名组不被云端覆盖）')
  const plan = blockOf(commonPg, 'func PlanPromptGroupMerge(')
  assert.ok(/if exist\[k\] \|\| seen\[k\] \{\s*skipped\+\+\s*continue/.test(plan),
    'PlanPromptGroupMerge 必须在"本地已有同名"时 skipped++ 并 continue（不得覆盖本地）')
  assert.ok(/fresh = append\(fresh, ng\)/.test(plan), '只有"本地没有的"才追加进 fresh')
})

test('② 在途早退 + 30 秒兜底（连点重复下载 / 回包丢失后按钮永久卡住）', () => {
  const fn = blockOf(script, 'function ctxPullPromptGroups(')
  assert.ok(/pulling\.value/.test(fn), 'ctxPullPromptGroups 必须有在途早退（pulling）')
  assert.ok(/armTimeout\(\)/.test(fn), 'ctxPullPromptGroups 必须挂兜底定时器')
  const arm = blockOf(script, 'function armTimeout(')
  assert.ok(/30000/.test(arm), '兜底定时器必须是 30 秒')
  const h = blockOf(script, 'function handlePullResult(')
  assert.ok(/clearTimeout\(pullTimer\)/.test(h), '回执必须清定时器')
  assert.ok(/pulling\.value = false/.test(h), '回执必须清在途标记')
})

test('② 拉取结果订阅必须不回放历史（否则重连会把旧回包当新结果再弹一次）', () => {
  // ★ 窗口必须是**结构边界**：固定长度窗口会跨到下一个订阅，被它的 `}, false))` 满足 ⇒ 假绿
  const pull = between(script, "tcpBus.on('prompt_group_pull_result'", 'eventBus.on')
  assert.ok(!/prompt_group_share_result/.test(pull), '窗口不得跨到上一个订阅')
  assert.ok(/\}\s*,\s*false\s*\)\s*\)/.test(pull), 'prompt_group_pull_result 订阅必须传 replayHistory=false')
})

test('② 拉取后必须重拉配置（否则列表不变、来源胶囊不刷新）', () => {
  const h = blockOf(script, 'function handlePullResult(')
  assert.ok(/reloadGroups\(\)/.test(h), 'handlePullResult 成功后必须重拉配置')
  const reload = blockOf(script, 'function reloadGroups(')
  assert.ok(/syncPromptMeta\(\)/.test(reload), 'reloadGroups 必须同步只读标记（来源胶囊/多语言/仅云端行）')
})

// ══════════════════════════════════════════════════════════════
// ③ 来源胶囊（在类型徽标**前面**）
// ══════════════════════════════════════════════════════════════

test('③ 来源胶囊必须渲染在类型徽标之前', () => {
  const head = slice(tpl, 'class="pg-item-head"', 700)
  const atSrc = head.indexOf('pg-src-badge')
  const atBadge = head.indexOf('pg-item-badge')
  assert.ok(atSrc >= 0, '提示词组行必须有来源胶囊 pg-src-badge')
  assert.ok(atBadge >= 0, '提示词组行必须有类型徽标 pg-item-badge')
  assert.ok(atSrc < atBadge, `来源胶囊必须在类型徽标之前（src@${atSrc} < badge@${atBadge}）`)
})

test('③ 三态：仅本地=本地 / 两边都有=本地+云端 / 仅云端=云端', () => {
  const fn = blockOf(script, 'function sourceBadge(')
  assert.ok(/isCloudOnly\(g\)/.test(fn), '仅云端分支必须在最前（否则会被"本地"兜底吞掉）')
  // ★ 必须锚在 `text: t('...')` 这一支上：只写 /Source\.Both/ 会被 BothSameTip / BothDiffTip 顺带满足 ⇒ 假绿
  assert.ok(/text: t\('AiPrompt\.Source\.CloudOnly'\)/.test(fn), '仅云端应显示 Source.CloudOnly')
  assert.ok(/text: t\('AiPrompt\.Source\.Both'\)/.test(fn), '两边都有应显示 Source.Both（一枚「本地+云端」胶囊）')
  assert.ok(/text: t\('AiPrompt\.Source\.Local'\)/.test(fn), '仅本地应显示 Source.Local')
})

test('③ 有差异必须换色（否则「本地+云端」看不出云端版本不同）', () => {
  const fn = blockOf(script, 'function sourceBadge(')
  // ★ 必须锚在**三元表达式整体**上：只断言 CloudSame 出现过，会被"两分支同色"蒙混过去
  //   （反向注入实测 GREEN：把三元改成常量 'pg-src-both'，所有旧断言照样全绿）。
  assert.ok(/cls:\s*f\.CloudSame === true \? 'pg-src-both' : 'pg-src-both-diff'/.test(fn),
    '两边都有的行必须按 CloudSame 区分两种底色（一致=蓝 / 有差异=琥珀），否则用户看不出云端版本与本地不同')
})

test('③ 标记只能由控制器回填（前端不得自己猜来源）', () => {
  const fn = blockOf(script, 'function sourceBadge(')
  // ★ 锚在**比较的左值**：f 必须来自 flagOf(g)，且判据是 f.Cloud === true
  assert.ok(/const f = flagOf\(g\)/.test(fn), '来源必须取自控制器下发的 PromptGroupFlags（flagOf）')
  assert.ok(/f\.Cloud === true/.test(fn), '「两边都有」必须按 PromptGroupFlags.Cloud 判定')
  assert.ok(!/promptGroupLangs\.value\.includes/.test(fn), '来源胶囊不得用语言清单推断')
})

test('③ 控制器：未同步过云端时一条都不标**来源**（宁可全显「本地」，不误报"云端没有"）', () => {
  const fn = blockOf(ctlPgSync, 'func decoratePromptGroupsForGui(')
  assert.ok(/promptGroupCloudCachedNames\(\)/.test(fn), '必须先取云端缓存')
  assert.ok(/if cloud == nil \{/.test(fn), '缓存为 nil（从未同步 / 陈旧）时必须走早退分支')
  assert.ok(/return flags, nil, langs/.test(fn), '早退分支不得下发云端独有行（cloudOnly 必须为 nil）')

  // ★ 界线：多语言完整性是**纯本地事实**，必须在拿到云端口径**之前**就算完。
  const atGuard = fn.indexOf('if cloud == nil {')
  const atMiss = fn.indexOf('PromptGroupIncompleteLangs(')
  assert.ok(atGuard >= 0 && atMiss >= 0, '守卫与多语言计算都要存在')
  assert.ok(atMiss < atGuard, `MissingLangs 必须在云端守卫之前计算（miss@${atMiss} < guard@${atGuard}）`)
  const atCloud = fn.indexOf('f.Cloud = true')
  assert.ok(atCloud > atGuard, `Cloud 标记必须在守卫之后（cloud@${atCloud} > guard@${atGuard}）`)
})

test('③ 控制器：一致性判定必须复用「上传口径」的内容键', () => {
  const fn = blockOf(ctlPgSync, 'func decoratePromptGroupsForGui(')
  assert.ok(/g\s*:=\s*promptGroupToCloud\(s\)/.test(fn), '必须先把本地组转成云端结构 g（上传口径）')
  assert.ok(/f\.CloudSame\s*=\s*common\.PromptGroupContentKey\(g\)\s*==\s*content\[k\]/.test(fn),
    '一致性必须复用上传口径的内容键 PromptGroupContentKey(g)，另写一套比较逻辑会把"其实一致"的行误判成有差异')
})

test('③ 控制器：本地集合口径必须与合并判重口径一致（ShareablePromptGroups）', () => {
  // ★ 提示词组的"本地"= 用户组 ∪ 内置场景库（2000+ 组）。若这里只传用户组，
  //   内置库会被误判成"本地没有" ⇒ 凭空多出几千条「仅云端」行（不报错，只是列表被冲垮）。
  const fn = blockOf(ctlAiAgent, 'func (fun *ScanFunService) GetAiAgentConfig(')
  assert.ok(/decoratePromptGroupsForGui\(service\.ShareablePromptGroups\(\)\)/.test(fn),
    'GetAiAgentConfig 必须用 ShareablePromptGroups（与 PlanPromptGroupMerge 判重口径一致）')
})

test('③ 控制器：GetAiAgentConfig 必须下发三份只读数据', () => {
  const fn = blockOf(ctlAiAgent, 'func (fun *ScanFunService) GetAiAgentConfig(')
  assert.ok(/decoratePromptGroupsForGui\(/.test(fn), 'GetAiAgentConfig 必须调装饰器')
  assert.ok(/PromptGroupFlags:/.test(fn) && /CloudOnlyPromptGroups:/.test(fn) && /PromptGroupLangs:/.test(fn),
    '三份只读数据都要进回包')
})

test('③ 只读标记不得进 AiConfig（AiConfig 是双向载荷，会被保存回传落盘）', () => {
  const fn = blockOf(ctlAiAgent, 'func (fun *ScanFunService) GetAiAgentConfig(')
  assert.ok(!/AiConfig\.PromptGroupFlags|cfg\.PromptGroupFlags/.test(fn), '标记不得写进 AiConfig')
  const pg = blockOf(read('../../TestSecController/config/AiAgent.go'), 'type AiPromptGroup struct')
  assert.ok(!/CloudOnly|PromptGroupFlags/.test(pg),
    'conf.AiPromptGroup 不得带只读标记字段（否则随保存落盘并广播 AiAgent）')
})

test('③ 四种胶囊都要有底色，且「本地」不能是中性灰（三态要能一眼分开）', () => {
  for (const cls of ['pg-src-local', 'pg-src-both', 'pg-src-both-diff', 'pg-src-cloud']) {
    assert.ok(vueRaw.includes(`.${cls} {`), `应定义 .${cls}`)
  }
  // 正断言：本地胶囊的通道极差 ≥12（灰底会退化成"看不出区别"）
  const m = vueRaw.match(/\.pg-src-local\s*\{[^}]*background:\s*#([0-9a-fA-F]{6})/)
  assert.ok(m, '.pg-src-local 必须显式写 background')
  const hex = m[1]
  const r = parseInt(hex.slice(0, 2), 16), g = parseInt(hex.slice(2, 4), 16), b = parseInt(hex.slice(4, 6), 16)
  assert.ok(Math.max(r, g, b) - Math.min(r, g, b) >= 12,
    `「本地」胶囊不得用中性灰（通道极差 ${Math.max(r, g, b) - Math.min(r, g, b)} < 12）`)
})

test('③ 语言包：来源三态文案中英齐全', () => {
  for (const k of ['Local', 'LocalTip', 'Both', 'BothSameTip', 'BothDiffTip', 'CloudOnly', 'CloudOnlyTip']) {
    assert.ok(langGet(cnRaw, `AiPrompt.Source.${k}`), `cn 缺 AiPrompt.Source.${k}`)
    assert.ok(langGet(enRaw, `AiPrompt.Source.${k}`), `en 缺 AiPrompt.Source.${k}`)
  }
  assert.equal(langGet(cnRaw, 'AiPrompt.Source.Both'), '本地+云端')
})

// ══════════════════════════════════════════════════════════════
// ④ 两组视图筛选
// ══════════════════════════════════════════════════════════════

test('④ 来源筛选：仅显示云端配置 = 只留云端独有行', () => {
  const fn = blockOf(script, 'const filteredGroups = computed(')
  assert.ok(/src === 'cloud'/.test(fn), '必须有 sourceFilter === cloud 分支')
  const line = fn.split('\n').find((l) => /src === 'cloud'/.test(l)) || ''
  assert.ok(/isCloudOnly\(g\)/.test(line), `「仅显示云端配置」口径必须是"只留 CloudOnly"，实际：${line.trim()}`)
})

test('④ 来源筛选：仅显示本地配置 = 云端没有的（云端独有行也必须排除）', () => {
  const fn = blockOf(script, 'const filteredGroups = computed(')
  const line = fn.split('\n').find((l) => /src === 'local'/.test(l)) || ''
  assert.ok(/!isCloudOnly\(g\)/.test(line),
    `「仅显示本地配置」必须显式排除云端独有行（否则 CloudOnly 会被当成"本地"混进来），实际：${line.trim()}`)
  assert.ok(/flagOf\(g\)\.Cloud !== true/.test(line))
})

test('④ 多语言筛选：仅显示未完成 / 不显示未完成', () => {
  const fn = blockOf(script, 'const filteredGroups = computed(')
  assert.ok(/lf === 'incomplete'/.test(fn) && /missingLangsOf\(g\)\.length > 0/.test(fn),
    '「仅显示多语言配置未完成」必须按 missingLangs 非空过滤')
  assert.ok(/lf === 'complete'/.test(fn) && /missingLangsOf\(g\)\.length === 0/.test(fn),
    '「不显示多语言配置未完成」必须按 missingLangs 为空过滤')
})

test('④ 切换筛选必须先关菜单（菜单是浮层，不关会盖住列表）', () => {
  const a = blockOf(script, 'function setSourceFilter(')
  const b = blockOf(script, 'function setLangFilter(')
  assert.ok(/closeGroupMenu\(\)/.test(a), 'setSourceFilter 必须关菜单')
  assert.ok(/closeGroupMenu\(\)/.test(b), 'setLangFilter 必须关菜单')
})

test('④ 菜单高亮当前筛选项（否则看不出生效的是哪一项）', () => {
  assert.ok(/'pg-ctx-on': sourceFilter === 'cloud'/.test(tpl), '「仅显示云端配置」要有选中高亮')
  assert.ok(/'pg-ctx-on': langFilter === 'incomplete'/.test(tpl), '「仅显示多语言未完成」要有选中高亮')
  assert.ok(/\.pg-ctx-item\.pg-ctx-on\s*\{/.test(vueRaw), '必须定义 .pg-ctx-on 样式')
})

test('④ 菜单项变多后必须抬高高度上限（否则底部被窗口下沿截断）', () => {
  const fn = blockOf(script, 'function openGroupMenu(')
  const m = fn.match(/const mh = (\d+)/)
  assert.ok(m, 'openGroupMenu 必须定义菜单高度上限 mh')
  assert.ok(Number(m[1]) >= 400, `菜单从 4 项扩到 10 项，mh 必须 ≥400，实际 ${m[1]}`)
})

test('④ 语言包：四个筛选文案中英齐全', () => {
  for (const k of ['OnlyCloud', 'OnlyLocal', 'OnlyIncomplete', 'HideIncomplete']) {
    assert.ok(langGet(cnRaw, `AiPrompt.Action.${k}`), `cn 缺 AiPrompt.Action.${k}`)
    assert.ok(langGet(enRaw, `AiPrompt.Action.${k}`), `en 缺 AiPrompt.Action.${k}`)
  }
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.OnlyCloud'), '仅显示云端配置')
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.OnlyLocal'), '仅显示本地配置')
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.OnlyIncomplete'), '仅显示多语言配置未完成')
  assert.equal(langGet(cnRaw, 'AiPrompt.Action.HideIncomplete'), '不显示多语言配置未完成')
})

// ══════════════════════════════════════════════════════════════
// ⑤ 「仅云端」行不可编辑 / 不可勾选
// ══════════════════════════════════════════════════════════════

test('⑤ 控制器：云端独有行必须用虚拟主键（与本地同名条目区分）', () => {
  const fn = blockOf(ctlPgSync, 'func decoratePromptGroupsForGui(')
  assert.ok(/Key:\s*promptGroupCloudOnlyKeyPrefix \+ k/.test(fn), '云端独有行必须带 cloud: 虚拟主键')
  const ctor = slice(ctlPgSync, 'cloudOnly = append(cloudOnly, conf.PromptGroupGuiItem{', 400)
  assert.ok(/CloudOnly:\s*true/.test(ctor), '云端独有行必须标 CloudOnly')
})

test('⑤ 模板层：勾选框对云端独有行禁用', () => {
  const head = slice(tpl, 'class="pg-item-head"', 400)
  assert.ok(/:disabled="isCloudOnly\(g\)"/.test(head), '勾选框必须 :disabled="isCloudOnly(g)"')
})

test('⑤ handler 层必须早退（点击行 / 勾选 / 全选三条路径）', () => {
  const sel = slice(script, 'const selectGroup = (', 320)
  assert.ok(/if \(isCloudOnly\(g\)\) return/.test(sel), 'selectGroup 必须早退（内置组物化那条路径之前）')
  const tg = slice(script, 'const toggleChecked = (', 260)
  assert.ok(/if \(isCloudOnly\(g\)\) return/.test(tg), 'toggleChecked 必须早退')
  const all = blockOf(script, 'const toggleAllOnPage = (')
  assert.ok(/!isCloudOnly\(g\)/.test(all), 'toggleAllOnPage 必须剔除云端独有行')
})

test('⑤ 保存只提交本地组（云端独有行不得混进 promptGroups）', () => {
  const save = blockOf(script, 'const save = (')
  assert.ok(/userGroups\.value/.test(save), 'save 应基于本地用户组')
  assert.ok(!/cloudOnlyGroups\.value/.test(save), 'save 不得提交云端独有行')
  // 展示列表才是 本地 ∪ 云端
  const disp = slice(script, 'const displayGroups = computed', 200)
  assert.ok(/cloudOnlyGroups\.value/.test(disp), 'displayGroups 必须并上云端独有行')
})

test('⑤ keyOf 必须优先用虚拟主键', () => {
  const fn = slice(script, 'const keyOf = (', 200)
  assert.ok(/g\?\.Key/.test(fn), 'keyOf 必须优先取虚拟主键 Key（否则两条同名不同源的条目会撞 key）')
})

test('⑤ 卸载必须清掉兜底定时器（否则回调改已卸载的 ref）', () => {
  const fn = blockOf(script, 'onUnmounted(')
  assert.ok(/clearActionTimers\(\)/.test(fn), 'onUnmounted 必须调 clearActionTimers')
  assert.ok(/for \(const off of offs\)/.test(fn), 'onUnmounted 必须注销一次性订阅')
})

// ══════════════════════════════════════════════════════════════
// ⑥ 一次分享 = 云端一条待审核记录
// ══════════════════════════════════════════════════════════════

test('⑥ 请求体必须带批标识字段', () => {
  const st = blockOf(ctlPgConf, 'type CloudPromptGroupSubmit struct')
  assert.ok(/UUID\s+string\s+`json:"uuid,omitempty"`/.test(st), 'CloudPromptGroupSubmit 必须带 uuid 字段')
})

test('⑥ 控制器：一次分享只生成一个 UUID 并贯穿所有批次', () => {
  const fn = blockOf(ctlPgSyncNoComment, 'func (fun *ScanFunService) SharePromptGroupsToCloud(')
  // ★ 必须"先生成一次、循环里复用"：写进循环里 ⇒ 每批一个 ⇒ 又是 11 条记录
  // ★ 三条一起才钉得住：只断"循环前有一处"挡不住"循环内再生成一处"（后者会 shadow 掉前者），
  //   反向注入实测 GREEN。
  const decls = fn.match(/batchUUID\s*:=\s*newShareBatchUUID\(/g) || []
  assert.equal(decls.length, 1, `整次分享只能生成一次批标识，实际 ${decls.length} 处`)
  const atNew = fn.indexOf('batchUUID := newShareBatchUUID(')
  const atLoop = fn.indexOf('for start := 0;')
  assert.ok(atNew >= 0 && atLoop > atNew, `批标识必须在提交循环之前生成（new@${atNew} < loop@${atLoop}）`)
  assert.ok(!/newShareBatchUUID\(/.test(fn.slice(atLoop)),
    '循环体内不得再生成批标识（否则每批一个 ⇒ 云端又变回多条记录）')
  // 每一处提交调用都必须带上它（断言"每一处"而不是"至少一处"）
  const calls = fn.match(/cloudPromptGroupSubmitOnce\(/g) || []
  assert.equal(calls.length, 2, `提交调用应有 2 处（登录态/激活码两条分支），实际 ${calls.length} 处`)
  const withUUID = fn.match(/cloudPromptGroupSubmitOnce\(chunk, batchUUID/g) || []
  assert.equal(withUUID.length, 2, `两处提交都必须传 batchUUID，实际只有 ${withUUID.length} 处`)
})

test('⑥ 服务端：同 UUID 的待审核记录必须合并追加，而不是再建一条', () => {
  const fn = blockOf(svcPublic, 'func (s *Service) handlePromptGroupSubmit(')
  assert.ok(/GetPromptGroupShareByUUID\(uuid\)/.test(fn), '必须先按批标识查已有记录')
  assert.ok(/old\.ReviewStatus == "pending"/.test(fn), '只有**待审核**记录可合并（已发布/已拒绝的不能改）')
  assert.ok(/UpdatePromptGroupShare\(old\)/.test(fn), '命中必须走更新（合并）而不是新建')
  // 合并口径：旧组 + 本批，按组名去重后重新序列化，组数取并集后的长度
  assert.ok(/append\(model\.ParsePromptGroups\(old\.Groups\), normalized\.\.\.\)/.test(fn),
    '必须把本批追加进已有记录再统一去重（否则同名组会重复占用两条）')
  assert.ok(/old\.GroupCount = countMerged/.test(fn), '合并后必须回写累计组数')
  // ★ 必须锚在**赋值右值**：只断"出现过 MergeEntryDiffs"会被"算了 mergedDiffs 却回写 diffs"蒙混
  //   （反向注入实测 GREEN：管理员最终只看得到最后一批的覆盖差异）。
  assert.ok(/old\.DiffJSON\s*=\s*model\.MarshalEntryDiffs\(mergedDiffs\)/.test(fn),
    '合并后的差异必须回写（只算 mergedDiffs 却回写 diffs ⇒ 前几批的覆盖详情全丢）')
  assert.ok(/old\.OverwriteCount\s*=\s*len\(mergedDiffs\)/.test(fn),
    '覆盖件计数也必须取合并后的差异数')
})

test('⑥ 服务端：批标识已被非待审核记录占用时必须换新（否则撞唯一约束把整批打回）', () => {
  const fn = blockOf(svcPublic, 'func (s *Service) handlePromptGroupSubmit(')
  const atMerge = fn.indexOf('old.ReviewStatus == "pending"')
  const atReuse = fn.indexOf('uuid = newPromptGroupUUID()', atMerge)
  assert.ok(atMerge >= 0, '必须有合并分支')
  assert.ok(atReuse > atMerge, `合并分支之后必须有"占用则换新"的兜底（merge@${atMerge} < reuse@${atReuse}）`)
})

test('⑥ 分批大小必须小于服务端单批上限（否则被 400 打回）', () => {
  const m = ctlPgSync.match(/cloudPromptGroupSubmitBatchSize\s*=\s*(\d+)/)
  assert.ok(m, '控制器必须定义分批大小')
  const svcMax = svcPublic.match(/maxSubmitGroups\s*=\s*(\d+)/)
  assert.ok(svcMax, '服务端必须定义单批上限')
  assert.ok(Number(m[1]) <= Number(svcMax[1]),
    `分批大小 ${m[1]} 不得超过服务端上限 ${svcMax[1]}`)
})

test('⑥ 语言包：拉取相关文案中英齐全', () => {
  for (const k of ['PullCloud', 'Pulling', 'ShowAll', 'OnlyCloud', 'OnlyLocal', 'ShowAllLangs']) {
    assert.ok(langGet(cnRaw, `AiPrompt.Action.${k}`), `cn 缺 AiPrompt.Action.${k}`)
    assert.ok(langGet(enRaw, `AiPrompt.Action.${k}`), `en 缺 AiPrompt.Action.${k}`)
  }
  for (const k of ['Pulling', 'PullBusy', 'PullDone', 'PullNoChange', 'PullFailed', 'NoApi']) {
    assert.ok(langGet(cnRaw, `AiPrompt.Alert.${k}`), `cn 缺 AiPrompt.Alert.${k}`)
    assert.ok(langGet(enRaw, `AiPrompt.Alert.${k}`), `en 缺 AiPrompt.Alert.${k}`)
  }
})

test('⑥ 占位符序列中英一致（{n}/{total} 写错会渲染出字面量）', () => {
  const ph = (s: string) => (s.match(/\{[a-zA-Z]+\}/g) || []).sort().join(',')
  for (const k of ['PullDone', 'PullNoChange']) {
    assert.equal(ph(String(langGet(cnRaw, `AiPrompt.Alert.${k}`))), ph(String(langGet(enRaw, `AiPrompt.Alert.${k}`))),
      `AiPrompt.Alert.${k} 的占位符序列中英不一致`)
  }
})
