// ============================================================
// 代码审计结果右侧 Tab 记忆（2026-09-16）
// ============================================================
// 记录用户在代码审计结果面板中最后选中的右侧页签
// （code=高亮代码块 / detail=漏洞详情 / aiResult=AI审计结果 / taintPath=污点路径分析），
// 切换漏洞/文件/发现时恢复该页签，避免每看一条发现都要重新点一次。
//
// 模块级变量：同一页面的多个结果面板实例（每个任务一个 tab）共享同一份用户偏好。
// 与 `subcomponent/ScanResult/vulnDetailTabState.ts`（漏洞详情页签记忆，2026-09-09）同一思路，
// 但页签键空间不同，故各自独立一份，不混用。

export type CaResultMainTab = 'code' | 'detail' | 'aiResult' | 'taintPath'

const DEFAULT_TAB: CaResultMainTab = 'code'

const VALID_TABS: readonly string[] = ['code', 'detail', 'aiResult', 'taintPath']

let rememberedMainTab: CaResultMainTab = DEFAULT_TAB

// 归一化：只接受已知页签键，其余（含空值/历史遗留键）回退默认页签。
// 目的有二：① 模块级变量跨面板共享，脏值会让所有面板同时选中不存在的页签；
// ② 页签集合将来增删时，旧偏好不会把面板卡在空页签上。
export function normalizeCaResultTab(tab: unknown): CaResultMainTab {
  return VALID_TABS.includes(String(tab)) ? (String(tab) as CaResultMainTab) : DEFAULT_TAB
}

export function getRememberedCaResultTab(): CaResultMainTab {
  return rememberedMainTab
}

export function setRememberedCaResultTab(tab: unknown): void {
  rememberedMainTab = normalizeCaResultTab(tab)
}

// 单测用：恢复初始状态
export function resetCaResultTab(): void {
  rememberedMainTab = DEFAULT_TAB
}

// ── AI 审计结果内的子页签记忆（2026-09-16，用户要求） ────────────────────────
//
// 用户原话："基本信息、请求报文、响应报文，如果用户选中的是响应报文，
// 在切换漏洞的时候也要保留一直选中响应报文，否则用户每选中 1 个漏洞就得来回切换一次非常麻烦"。
//
// 与主 Tab **分开存**：主 Tab 的默认是「高亮代码块」，子页签的默认是「基本信息」，
// 两者语义与默认值都不同（合并成一个变量会让"重置一个"误伤另一个）。
//
// 注意 `pocIdx`（多报文序号）**刻意不记忆**：不同发现有各自的报文条数，
// 沿用上一个发现的序号可能越界；且"看第 N 个报文"不构成跨发现的可复用偏好。
export type CaAiSubTab = 'base' | 'req' | 'resp'

const DEFAULT_AI_SUB_TAB: CaAiSubTab = 'base'
const VALID_AI_SUB_TABS: readonly string[] = ['base', 'req', 'resp']

let rememberedAiSubTab: CaAiSubTab = DEFAULT_AI_SUB_TAB

export function normalizeCaAiSubTab(tab: unknown): CaAiSubTab {
  return VALID_AI_SUB_TABS.includes(String(tab)) ? (String(tab) as CaAiSubTab) : DEFAULT_AI_SUB_TAB
}

export function getRememberedCaAiSubTab(): CaAiSubTab {
  return rememberedAiSubTab
}

export function setRememberedCaAiSubTab(tab: unknown): void {
  rememberedAiSubTab = normalizeCaAiSubTab(tab)
}

// 单测用：恢复初始状态
export function resetCaAiSubTab(): void {
  rememberedAiSubTab = DEFAULT_AI_SUB_TAB
}
