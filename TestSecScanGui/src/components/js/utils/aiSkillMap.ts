/**
 * aiSkillMap.ts —— 技能库「显示名」映射（2026-09-16）
 *
 * ============================================================================
 * 背景（用户要求）
 * ============================================================================
 * 工作流思维导图的「技能」分支此前直接渲染**工具名**（`http_request` / `crawl_site` /
 * `get_vuln_detail`…）。用户看不出这些是"哪个技能"——技能库里每条技能都有中文名
 * （「HTTP请求」「浏览器自动化」「代码审计套件」…）并**绑定一个或多个工具**
 * （`AiConfig.skills[].tools`）。用户原话："实现这个「技能」另有独立来源（比如 AiAgent
 * 上报的内置工具目录），改成按技能库的显示名来渲染。"
 *
 * 三者关系（容易搞混，写在这里备查）：
 *   - **工具（tool）**：AiAgent 注册时上报的内置工具目录（`AiToolInfo{name,description,perm}`），
 *     也是事件流 `action.Tool` 里出现的名字，例如 `http_request`；
 *   - **技能（skill）**：控制器配置 `AiConfig.skills`（yaml `ai.skillsJson`），有中文**显示名**、
 *     描述、启用开关与**绑定工具列表**；启用技能的绑定工具并集 = 任务工具白名单；
 *   - **关系**：多对多——一个技能绑定多个工具，一个工具也可能被多个技能绑定。
 *
 * 故本模块把 skills 编译成「工具名 → 技能显示名列表」，供渲染层把工具名换成技能名；
 * 纯函数、无 Vue 依赖，便于单测（`node --experimental-strip-types`）。
 *
 * ============================================================================
 * 两条约定
 * ============================================================================
 * 1. **只认启用中的技能**：未启用技能绑定的工具不在任务工具白名单里，AI 根本调用不到，
 *    把它们算进来只会让标签失真。
 * 2. **找不到绑定不编造**：未绑定任何技能的工具有意**不出现在结果表里**，由调用方回退渲染
 *    原工具名（宁可显示 `crawl_site`，也不能瞎编一个技能名）。
 */

/** 技能配置最小字段集（= 控制器 `config.AiSkill` 的 JSON 形态；2026-09-28 加多语言块） */
export interface AiSkillLike {
  name?: string
  enabled?: boolean
  tools?: string[]
  defaultLanguage?: string
  languages?: Record<string, { name?: string }>
}

/**
 * skillNameLocalized 取技能在指定语言下的显示名（字段级回退，与控制器 config.AiSkill.LangText
 * 同语义）：指定语言 → defaultLanguage（缺省 cn）→ 平面 name → 任一非空语言（码序）。
 * 多语言（2026-09-28）：技能名唯一事实源在 languages[语言码]，平面 name 只是基准语言文本。
 */
export function skillNameLocalized(s: AiSkillLike | null | undefined, lang?: string): string {
  if (!s) return ''
  const langs: string[] = []
  if (lang) langs.push(lang)
  const dl = typeof s.defaultLanguage === 'string' && s.defaultLanguage ? s.defaultLanguage : 'cn'
  if (!langs.includes(dl)) langs.push(dl)
  const codes = s.languages && typeof s.languages === 'object' ? Object.keys(s.languages).sort() : []
  for (const c of codes) if (!langs.includes(c)) langs.push(c)
  for (const c of langs) {
    const v = s.languages?.[c]?.name
    if (typeof v === 'string' && v.trim()) return v
  }
  return typeof s.name === 'string' ? s.name : ''
}

/** 工具名 → 绑定它的技能显示名（按配置顺序、去重；未绑定任何技能的工具不在表中） */
export type ToolSkillMap = Record<string, string[]>

/**
 * 编译「工具名 → 技能显示名列表」。
 *
 * 容错：非数组输入、空名、空工具名一律跳过（配置可能被手工编辑坏，不能让界面报错）。
 * lang 缺省时用平面 name（基准语言文本）；传入界面语言码则按该语言显示（回退链见 skillNameLocalized）。
 */
export function buildToolSkillMap(skills: AiSkillLike[] | null | undefined, lang?: string): ToolSkillMap {
  const out: ToolSkillMap = {}
  if (!Array.isArray(skills)) return out
  for (const s of skills) {
    if (!s || s.enabled === false) continue
    const name = String(skillNameLocalized(s, lang) || '').trim()
    if (!name) continue
    const tools = Array.isArray(s.tools) ? s.tools : []
    for (const raw of tools) {
      const tool = String(raw || '').trim()
      if (!tool) continue
      const list = out[tool] || (out[tool] = [])
      if (!list.includes(name)) list.push(name)
    }
  }
  return out
}

/** 取某工具绑定的技能显示名（未绑定/无映射返回空数组，调用方据此回退原工具名） */
export function skillNamesOf(tool: string, map?: ToolSkillMap | null): string[] {
  const key = String(tool || '').trim()
  if (!key || !map) return []
  const v = map[key]
  // 表可能被外部改坏（值不是数组）——宁可回退到工具名，也不能让渲染抛错
  return Array.isArray(v) ? v.filter(Boolean) : []
}

/**
 * 一行显示用的技能名：`HTTP请求`（单绑定）/ `HTTP请求 / 浏览器自动化`（多绑定）/ 空串（未绑定）。
 * 多绑定时全部列出而不是只取第一个——只显示一个会让用户以为另一个技能没被调用。
 */
export function skillLabelOf(tool: string, map?: ToolSkillMap | null): string {
  return skillNamesOf(tool, map).join(' / ')
}
