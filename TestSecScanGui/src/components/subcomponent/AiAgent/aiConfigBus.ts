/**
 * /src/components/subcomponent/AiAgent/aiConfigBus.ts
 * AI 配置读写与搜索分词的共享工具（2026-09-01 四 tab 重构抽出）
 * 提示词组配置 / 技能库配置 两个 tab 都要读写整份 AiConfig（yaml ai.promptGroupsJson /
 * ai.skillsJson 随 GetAiAgentConfig/SaveAiAgentConfig 整份读写），本文件统一封包/解包，
 * 避免每个组件重复 tcpBus 订阅与 unwrap 样板。
 */
import tcpBus from '@/components/js/utils/tcpBus'

// unwrapAiPayload 解包控制器回包：{CommandA, TaskIde, Data:<业务结果>}
// data 是 tcpBus 回调最后一个参数（TCP body 原始 Buffer/Uint8Array），须先 parseData 再取 .Data
export const unwrapAiPayload = (data: any): any => {
  const body = tcpBus.parseData(data)
  return body?.Data ?? null
}

// lastAiConfig 最近一次从控制器拿到的整份配置缓存（模块级）。
// 2026-09-01 防清空：设置页保存的表单不含提示词组/技能库明细（空数组），
// 保存前用本缓存回填，避免把控制器 yaml 里的提示词组/技能库整段覆盖成 "[]"。
let lastAiConfig: any = null

// getCachedAiConfig 取最近缓存的配置（未拉取过返回 null）
export function getCachedAiConfig(): any {
  return lastAiConfig
}

// cacheAiConfig 更新配置缓存（浅拷贝防外部原地修改污染缓存）
// 导出供 AiAgentPanel.handleConfigResult 直接同步调用，保证 lastAiConfig 与 aiConfig.value 始终一致
export function cacheAiConfig(cfg: any): void {
  if (cfg && typeof cfg === 'object') {
    lastAiConfig = { ...cfg }
  }
}

// cacheAgentTools 更新在线 AiAgent 上报的内置工具目录缓存
// 导出供 AiAgentPanel.handleConfigResult 同步调用
export function cacheAgentTools(tools: any[]): void {
  if (Array.isArray(tools) && tools.length > 0) {
    lastAgentTools = tools
  }
}

// lastAgentTools 最近一次在线 AiAgent 上报的内置工具目录缓存
// （GetAiAgentConfigResult.AgentTools，AiAgent 注册时经 AiAgentInfoReport 上报控制器）
let lastAgentTools: any[] = []

// getCachedAgentTools 取最近缓存的 AiAgent 内置工具目录（未上报过返回空数组）
export function getCachedAgentTools(): any[] {
  return lastAgentTools
}

// ===== 外部工具缓存（2026-09-19 新增）=====
// ExternalToolPanel（「内置工具」tab 右侧的「外部工具调用」区块）的数据来自
// GetAiExternalToolListResult（控制器本地条目 + 各在线 AiAgent 上报条目 + 未签名告警清单）。
// 这里做模块级缓存：切 tab 回来先渲染缓存再拉最新，避免每次切换都闪一下空白。
let lastExtToolData: any = null

// cacheExtToolData 更新外部工具数据缓存（浅拷贝防外部原地修改污染缓存）
export function cacheExtToolData(d: any): void {
  if (d && typeof d === 'object') lastExtToolData = { ...d }
}

// getCachedExtToolData 取最近一次的外部工具数据（未拉取过返回 null）
export function getCachedExtToolData(): any {
  return lastExtToolData
}

// ===== 技能库只读展示标记缓存（2026-10-11 新增）=====
// 控制器 GetAiAgentConfigResult 的 SkillFlags / CloudOnlySkills / SkillLangs 三个字段是
// **只读**数据（只存在于回包结果层，**不进 AiConfig**），所以要单独缓存：
// AiConfig 是**双向**载荷（GUI 保存时整份回传并落盘、再广播 AiAgent），
// 标记一旦混进 AiConfig 就会被写进 yaml —— 与控制器侧"标记只放结果层"是同一条纪律的两端。
export interface SkillFlagView {
  Cloud?: boolean          // 云端归档存在同名技能
  CloudSame?: boolean      // 云端同名技能内容与本地一致
  MissingLangs?: string[]  // 相对 SkillLangs 未完成的语言码
}

let lastSkillFlags: Record<string, SkillFlagView> = {}
let lastCloudOnlySkills: any[] = []
let lastSkillLangs: string[] = []

export function cacheSkillMeta(flags: any, cloudOnly: any, langs: any): void {
  lastSkillFlags = flags && typeof flags === 'object' && !Array.isArray(flags) ? { ...flags } : {}
  lastCloudOnlySkills = Array.isArray(cloudOnly) ? cloudOnly : []
  lastSkillLangs = Array.isArray(langs) ? langs.map((x: any) => String(x || '')).filter(Boolean) : []
}
export function getCachedSkillFlags(): Record<string, SkillFlagView> {
  return lastSkillFlags
}
export function getCachedCloudOnlySkills(): any[] {
  return lastCloudOnlySkills
}
export function getCachedSkillLangs(): string[] {
  return lastSkillLangs
}

// ===== 提示词组只读展示标记缓存（2026-10-11 新增，与技能库同构）=====
// 同样只存在于回包结果层（PromptGroupFlags / CloudOnlyPromptGroups / PromptGroupLangs），
// 不进 AiConfig —— AiConfig 保存时整份回传落盘，标记进去就写进 yaml 并广播 AiAgent。
export interface PromptGroupFlagView {
  Cloud?: boolean          // 云端归档存在同名提示词组
  CloudSame?: boolean      // 云端同名提示词组内容与本地一致
  MissingLangs?: string[]  // 相对 PromptGroupLangs 未完成的语言码
}

let lastPromptGroupFlags: Record<string, PromptGroupFlagView> = {}
let lastCloudOnlyPromptGroups: any[] = []
let lastPromptGroupLangs: string[] = []

export function cachePromptGroupMeta(flags: any, cloudOnly: any, langs: any): void {
  lastPromptGroupFlags = flags && typeof flags === 'object' && !Array.isArray(flags) ? { ...flags } : {}
  lastCloudOnlyPromptGroups = Array.isArray(cloudOnly) ? cloudOnly : []
  lastPromptGroupLangs = Array.isArray(langs) ? langs.map((x: any) => String(x || '')).filter(Boolean) : []
}
export function getCachedPromptGroupFlags(): Record<string, PromptGroupFlagView> {
  return lastPromptGroupFlags
}
export function getCachedCloudOnlyPromptGroups(): any[] {
  return lastCloudOnlyPromptGroups
}
export function getCachedPromptGroupLangs(): string[] {
  return lastPromptGroupLangs
}

// fetchAiConfig 拉取整份 AI 配置（GetAiAgentConfig → GetAiAgentConfigResult，一次性订阅）
export function fetchAiConfig(cb: (cfg: any) => void): void {
  const off = tcpBus.on('GetAiAgentConfigResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetAiAgentConfigResult' || !data) return
    const d = unwrapAiPayload(data)
    if (!d) return
    off()
    cacheAiConfig(d.AiConfig)
    // 技能库只读展示标记（来源胶囊 / 多语言缺失 / 「仅云端」行）
    cacheSkillMeta(d.SkillFlags, d.CloudOnlySkills, d.SkillLangs)
    // 提示词组只读展示标记（同技能库口径）
    cachePromptGroupMeta(d.PromptGroupFlags, d.CloudOnlyPromptGroups, d.PromptGroupLangs)
    // 顺带缓存在线 AiAgent 上报的内置工具目录（技能库配置页展示用）
    if (Array.isArray(d.AgentTools) && d.AgentTools.length > 0) {
      lastAgentTools = d.AgentTools
    }
    cb(d.AiConfig || null)
  }, false)
  window.api?.TcpSend('MainGui', 'GetAiAgentConfig', '', '',
    JSON.stringify({ CommandA: 'GetAiAgentConfig', Data: {} }))?.catch(() => off())
}

// saveAiConfig 保存整份 AI 配置（SaveAiAgentConfig → 控制器写 yaml + 广播在线 AiAgent，
// 回执复用 GetAiAgentConfigResult 通道，成功后回传最新配置）
export function saveAiConfig(cfg: any, cb: (ok: boolean, msg: string, latest: any) => void): void {
  // 防清空：表单未携带（或为空数组）的 promptGroups/skills 用缓存回填；
  // 控制器侧 SaveAiConfig 也有同语义兜底（空数组保留 yaml 现值），双保险
  const merged = { ...(cfg || {}) }
  const cached = getCachedAiConfig()
  const isEmptyArr = (v: any) => !Array.isArray(v) || v.length === 0
  if (isEmptyArr(merged.promptGroups) && Array.isArray(cached?.promptGroups) && cached.promptGroups.length > 0) {
    merged.promptGroups = cached.promptGroups
  }
  if (isEmptyArr(merged.skills) && Array.isArray(cached?.skills) && cached.skills.length > 0) {
    merged.skills = cached.skills
  }
  const off = tcpBus.on('GetAiAgentConfigResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetAiAgentConfigResult' || !data) return
    const d = unwrapAiPayload(data)
    if (!d) return
    // 只认保存回执（控制器保存后必回 Success 字段）
    if (typeof d.Success !== 'boolean') return
    off()
    cacheAiConfig(d.AiConfig)
    cb(!!d.Success, String(d.Message || ''), d.AiConfig || null)
  }, false)
  window.api?.TcpSend('MainGui', 'SaveAiAgentConfig', '', '',
    JSON.stringify({ CommandA: 'SaveAiAgentConfig', Data: merged }))?.catch(() => { off(); cb(false, '发送失败', null) })
}

/**
 * saveAiConfigPatch 保存 AI 配置的**指定字段**（2026-09-23，推荐通道）
 *
 * ## 为什么必须用增量而不是整份（真机事故的根因）
 *
 * 「整份保存」的失效方式非常隐蔽：GUI 里能编辑 AI 配置的地方有**三处**
 * （设置页 / 提示词组配置 / 技能库配置），它们各自持有同一份快照（AiAgentPanel 注入的
 * `aiConfig`，或 `aiConfigBus` 的模块级缓存）。只要其中一处的快照比 yaml 旧，
 * 它的整份写回就会把别处已保存的改动**静默回滚**：
 *
 *   ① 设置页把「审计单条 LLM 调用上限」改成 11（还没点保存）；
 *   ② 切到「提示词组配置」编辑提示词并保存 → 该 tab 用的是**更早**的快照，
 *      整份写回时顺手把 auditVerifyMaxCalls 写回旧值 3；
 *   ③ 回设置页点保存 → 设置页的 form 也是从同一份过期快照 watch 出来的，又写回 3；
 *   ④ 重启 GUI（重新拉配置）→ 界面显示 3。
 *
 * 用户看到的就是"我设了 11，重启就变回 3"。**不是某个字段没落盘，而是整份覆盖 + 过期快照。**
 *
 * ## 用法
 *
 * `saveAiConfigPatch({ 'agent.auditPerFindingTurns': 3, 'agent.maxSteps': 25 }, cb)`
 * —— 键是 yaml 里 `ai.` 之后的路径，值是标量。控制器 `SaveAiConfigPatch` 只写这些键，
 * 其余字段保持 yaml 现值不动，因此不可能回滚别人的改动。
 *
 * 回执走独立的 `SaveAiAgentConfigPatchResult` 通道（避免与整份保存的回执混淆）。
 */
export function saveAiConfigPatch(
  patch: Record<string, unknown>,
  cb: (ok: boolean, msg: string, latest: any) => void,
): void {
  const off = tcpBus.on('SaveAiAgentConfigPatchResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'SaveAiAgentConfigPatchResult' || !data) return
    const d = unwrapAiPayload(data)
    if (!d) return
    if (typeof d.Success !== 'boolean') return
    off()
    // 回执携带的是**写盘后重新读回**的整份配置（含服务端归一化），同步进缓存
    if (d.AiConfig) cacheAiConfig(d.AiConfig)
    cb(!!d.Success, String(d.Message || ''), d.AiConfig || null)
  }, false)
  window.api?.TcpSend('MainGui', 'SaveAiAgentConfigPatch', '', '',
    JSON.stringify({ CommandA: 'SaveAiAgentConfigPatch', Data: patch }))
    .catch(() => { off(); cb(false, '发送失败', null) })
}

/**
 * aiConfigPatchOf 由「表单对象」生成增量载荷（浅层字段，值原样透传）
 *
 * 只取一层字段：AI 设置页的 agent/browser/trigger 都是扁平结构，逐字段构造载荷最直白、
 * 也最不容易误带到没打算修改的字段（整份覆盖的坑正是这么来的）。
 */
export function aiConfigPatchOf(section: string, fields: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(fields || {})) {
    if (v === undefined) continue
    out[`${section}.${k}`] = v
  }
  return out
}

// saveAiAuditSpecial 窄口径保存「代码审计专项配置」（2026-09-14；2026-10-24 加第 6 键离线库开关）
// SaveAiAuditSpecialConfig → 控制器**只写这几个** ai.agent.audit* 键（其余 ai.* 键与其它配置段不动），
// 因此无需像 saveAiConfig 那样先拉取整份配置合并，也不存在"拉取→合并→提交"期间覆盖他人改动的窗口。
// 回执 SaveAiAuditSpecialConfigResult 携带整份最新配置（负载结构与 GetAiAgentConfigResult 相同）。
export function saveAiAuditSpecial(payload: any, cb: (ok: boolean, msg: string, latest: any) => void): void {
  const off = tcpBus.on('SaveAiAuditSpecialConfigResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'SaveAiAuditSpecialConfigResult' || !data) return
    const d = unwrapAiPayload(data)
    if (!d) return
    if (typeof d.Success !== 'boolean') return
    off()
    cacheAiConfig(d.AiConfig)
    cb(!!d.Success, String(d.Message || ''), d.AiConfig || null)
  }, false)
  window.api?.TcpSend('MainGui', 'SaveAiAuditSpecialConfig', '', '',
    JSON.stringify({ CommandA: 'SaveAiAuditSpecialConfig', Data: payload }))?.catch(() => { off(); cb(false, '发送失败', null) })
}

// scaOfflineStatus SCA 离线库状态快照（GetScaOfflineStatusResult 载荷，2026-10-24）
// syncMode/syncProgress 为 2026-10-25 全量同步新增（旧控制器不下发时为空，展示自动退化）
export interface ScaOfflineStatus {
  enabled: boolean
  syncing: boolean
  syncMode?: string   // incr / full（空=旧版控制器=incr）
  syncProgress?: string // 进度数据串（"PyPI: 12345"），非同步中为空
  compCount: number
  vulnCount: number
  lastSyncAt: string
  lastError: string
  dir: string
}

// getScaOfflineStatus 读取 SCA 离线库状态（专项设置 SCA 卡片状态行数据源）。
// ⚠️ 回执字段是控制器 json 标签的小写驼峰（compCount/…），勿用大写开头取值。
// 带 10s 自动退订兜底：控制器无响应时不留死监听器，回调以 null 收尾。
export function getScaOfflineStatus(cb: (st: ScaOfflineStatus | null) => void): void {
  let off: (() => void) | null = null
  const timer = setTimeout(() => { off?.(); cb(null) }, 10000)
  off = tcpBus.on('GetScaOfflineStatusResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetScaOfflineStatusResult' || !data) return
    const d = unwrapAiPayload(data)
    if (!d || typeof d !== 'object' || typeof d.compCount === 'undefined') return
    clearTimeout(timer)
    off?.()
    cb(d as ScaOfflineStatus)
  }, false)
  window.api?.TcpSend('MainGui', 'GetScaOfflineStatus', '', '',
    JSON.stringify({ CommandA: 'GetScaOfflineStatus', Data: {} }))?.catch(() => { clearTimeout(timer); off?.(); cb(null) })
}

// triggerScaOfflineSync 手动触发一次 SCA 离线库同步（控制器后台执行，立即回执；
// 进度经 getScaOfflineStatus 的 syncing/syncMode/syncProgress 轮询反映）。
// mode（2026-10-25）：'full' = OSV 官方全量导出重建（GB 级下载）；'incr'/缺省 = 每日增量。
// ⚠️ 2026-10-25 修复：控制器 ScaOfflineSyncResult 的 json 标签是 `success`（小写），
// 原先判 `d.Success` 恒 undefined → 回调永不触发 → 专项设置「刷新/立即同步」按钮永久禁用。
export function triggerScaOfflineSync(cb: (ok: boolean, msg: string) => void, mode: 'incr' | 'full' = 'incr'): void {
  let off: (() => void) | null = null
  const timer = setTimeout(() => { off?.(); cb(false, '') }, 10000)
  off = tcpBus.on('TriggerScaOfflineSyncResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'TriggerScaOfflineSyncResult' || !data) return
    const d = unwrapAiPayload(data)
    const ok = d?.success ?? d?.Success
    if (typeof ok !== 'boolean') return
    clearTimeout(timer)
    off?.()
    cb(ok, String((d?.message ?? d?.Message) || ''))
  }, false)
  window.api?.TcpSend('MainGui', 'TriggerScaOfflineSync', '', '',
    JSON.stringify({ CommandA: 'TriggerScaOfflineSync', Data: { mode } }))?.catch(() => { clearTimeout(timer); off?.(); cb(false, '发送失败') })
}

// tokenizeQuery 搜索分词：按空格/逗号（中英文）切分、转小写、去重（与 AiAgent 侧 tokenizeQuery 同规则）
export function tokenizeQuery(q: string): string[] {
  const fields = String(q || '').toLowerCase().split(/[ \t,，\n\r]+/)
  const seen = new Set<string>()
  const out: string[] = []
  for (let f of fields) {
    f = f.trim()
    if (!f || seen.has(f)) continue
    seen.add(f)
    out.push(f)
  }
  return out
}

// matchAllTokens 判断文本是否命中全部分词（AND 语义，不区分大小写）
export function matchAllTokens(text: string, tokens: string[]): boolean {
  if (!tokens.length) return true
  const lower = String(text || '').toLowerCase()
  return tokens.every(t => lower.includes(t))
}
