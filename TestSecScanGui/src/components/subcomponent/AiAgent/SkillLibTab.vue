<!--
  /src/components/subcomponent/AiAgent/SkillLibTab.vue
  技能库配置 tab（2026-09-01 四 tab 重构新增；2026-09-28 技能多语言编辑）
  数据源：GetAiAgentConfig → AiConfig.skills（yaml ai.skillsJson，控制器首次读取时自动灌入
  12 个预置技能：HTTP请求/浏览器自动化/文件搜索读取/文件写入/代码搜索/正则编解码/OOB反连/
  POC生成/TCP探测/UDP探测/代码审计套件/报告撰写）。
  技能 = 提示词正文 + 工具绑定双属性：启用的技能正文按序注入 SystemMessage，
  其绑定工具并集作为任务工具白名单（SkillToolNames）下发 AiAgent 强制过滤。
  多语言（2026-09-28）：技能名/描述/正文存 languages[语言码] 语言块（defaultLanguage 为基准
  语言），工具栏「保存全部」右侧有语言下拉框（选项复用主进程「关于>软件语言」菜单的动态发现
  列表）与「从上一语言复制」（把已写好的语言内容填进当前语言的空字段，不覆盖已写内容）；
  技能名/描述/正文标签后的胶囊显示当前编辑语言。
  功能：分词搜索（覆盖全部语言）+ 列表选择 + 编辑（名称/启用/描述/绑定工具/正文）+ 保存。
-->
<template>
  <div class="sk-tab">
    <!-- 工具栏 -->
    <div class="sk-toolbar">
      <div class="sk-search-box">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        <input v-model="search" class="sk-search" :placeholder="$t('AiSkill.Ph.Search')" />
      </div>
      <span class="sk-count">{{ $t('AiSkill.CountInfo', { shown: filteredSkills.length, total: skills.length, tools: enabledToolCount }) }}</span>
      <button class="ai-btn ai-btn-sm" @click="addSkill">{{ $t('CaResult.Compare.New') }}</button>
      <button class="ai-btn ai-btn-primary ai-btn-sm" :disabled="saving" @click="save">{{ saving ? $t('common.saving') : $t('common.saveAll') }}</button>
      <!-- 多语言编辑（2026-09-28）：语言下拉框选项复用主进程「关于>软件语言」菜单的动态发现列表，
           切换后右侧三个输入框读写对应语言的文本块；「从上一语言复制」把已写好的语言内容填进空字段 -->
      <select v-model="editLang" class="sk-lang-select" :title="$t('AiSkill.Field.EditLanguage')">
        <option v-for="l in langOptions" :key="l.code" :value="l.code">{{ l.label }}</option>
      </select>
      <button class="ai-btn ai-btn-sm" :disabled="!current" :title="$t('AiSkill.Hint.CopyFromPrev')" @click="copyFromPrevLang">{{ $t('AiSkill.Action.CopyFromPrev') }}</button>
    </div>

    <div class="sk-body">
      <!-- 左侧列表 -->
      <div class="sk-list">
        <div
          v-for="s in filteredSkills"
          :key="keyOf(s)"
          class="sk-item"
          :class="{ active: current === s, disabled: s.enabled === false, checked: isChecked(s), 'sk-item-cloudonly': isCloudOnly(s) }"
          @click="selectSkill(s)"
          @contextmenu.prevent="openSkillMenu($event, s)"
        >
          <div class="sk-item-head">
            <input class="sk-checkbox" type="checkbox" :checked="isChecked(s)" :disabled="isCloudOnly(s)" @click.stop="toggleChecked(s)" />
            <span class="sk-item-name">{{ skillField(s, 'name') || $t('common.unnamedParen') }}</span>
            <!-- 来源胶囊（2026-10-11）：本地 / 本地+云端 / 云端；位置在「启用」胶囊**前面** -->
            <span class="sk-src-badge" :class="sourceBadge(s).cls" :title="sourceBadge(s).title">{{ sourceBadge(s).text }}</span>
            <span class="sk-item-badge" :class="s.enabled === false ? 'off' : 'on'">{{ s.enabled === false ? $t('common.deactivate') : $t('common.enabled') }}</span>
          </div>
          <div class="sk-item-desc">{{ skillField(s, 'description') || $t('common.noDescriptionShort') }}</div>
          <div class="sk-item-tools" v-if="(s.tools || []).length">
            <span v-for="t in s.tools" :key="t" class="sk-tool-chip">{{ t }}</span>
          </div>
          <div v-else class="sk-item-meta">{{ $t('AiSkill.Label.PromptOnly') }}</div>
        </div>
        <div v-if="!filteredSkills.length" class="sk-empty">{{ $t('AiSkill.Empty.NoMatch') }}</div>
      </div>

      <!-- 右侧编辑器 -->
      <div class="sk-editor">
        <template v-if="current">
          <div class="sk-row">
            <label>{{ $t('AiSkill.Field.Name') }}<span class="sk-lang-pill">{{ editLangLabel }}</span></label>
            <input v-model="currentLangBlock.name" />
            <label class="sk-check"><input v-model="current.enabled" type="checkbox" /> {{ $t('common.enabled') }}</label>
          </div>
          <div class="sk-row">
            <label>{{ $t('common.description') }}<span class="sk-lang-pill">{{ editLangLabel }}</span></label>
            <input v-model="currentLangBlock.description" :placeholder="$t('AiSkill.Ph.Description')" />
          </div>
          <div class="sk-row sk-row-top">
            <label>{{ $t('AiSkill.Field.BoundTools') }}</label>
            <div class="sk-tools-editor">
              <div class="sk-chips">
                <span v-for="t in currentTools" :key="t" class="sk-tool-chip editable" @click="removeTool(t)">
                  {{ t }} ✕
                </span>
                <span v-if="!currentTools.length" class="sk-hint">{{ $t('AiSkill.Label.NoToolsBound') }}</span>
              </div>
              <div class="sk-tool-add">
                <input v-model="toolInput" :placeholder="$t('AiSkill.Ph.AddTool')" @keyup.enter="addTool" />
                <button class="ai-btn ai-btn-sm" @click="addTool">{{ $t('common.add') }}</button>
              </div>
              <div class="sk-tool-pool">
                <button v-for="t in availableToolNames" :key="t" class="sk-pool-chip" :class="{ used: currentTools.includes(t) }" @click="toggleTool(t)">{{ t }}</button>
              </div>
              <div class="sk-hint">{{ $t('AiSkill.Hint.ToolWhitelist') }}</div>
            </div>
          </div>
          <div class="sk-row sk-row-top">
            <label>{{ $t('AiSkill.Field.Body') }}<span class="sk-lang-pill">{{ editLangLabel }}</span></label>
            <textarea v-model="currentLangBlock.content" rows="12"
              :placeholder="$t('AiSkill.Ph.Body')"></textarea>
          </div>
        </template>
        <div v-else class="sk-empty">{{ $t('AiSkill.Empty.PickOne') }}</div>
      </div>
    </div>
  </div>

  <!-- 技能库右键菜单（含「分享到云端」二级菜单 + 一键拉取 / 一键补全 / 来源与多语言筛选） -->
  <div v-if="skillMenu.show" class="sk-ctx-mask" @click="closeSkillMenu()" @contextmenu.prevent="closeSkillMenu()"></div>
  <div v-if="skillMenu.show" class="sk-ctx-menu" :style="{ left: skillMenu.x + 'px', top: skillMenu.y + 'px' }" v-ctx-fit>
    <button class="sk-ctx-item" @click="toggleAllOnPage">{{ $t('AiSkill.Action.SelectAllPage') }}</button>
    <button class="sk-ctx-item" :class="{ disabled: checkedKeys.length === 0 }" @click="clearChecked">{{ $t('AiSkill.Action.ClearChecked') }}</button>
    <div class="sk-ctx-sep"></div>
    <div class="sk-ctx-sub">
      <button class="sk-ctx-item sk-ctx-sub-title">
        {{ $t('AiSkill.Action.ShareToCloud') }} <span class="sk-ctx-arrow">›</span>
      </button>
      <div class="sk-ctx-submenu">
        <button class="sk-ctx-item" :class="{ disabled: checkedKeys.length === 0 }" @click="ctxShareSkills(false)">
          {{ $t('AiSkill.Action.ShareChecked', { n: checkedKeys.length }) }}
        </button>
        <div class="sk-ctx-sep"></div>
        <button class="sk-ctx-item" @click="ctxShareSkills(true)">
          {{ $t('AiSkill.Action.ShareAll') }}
        </button>
      </div>
    </div>
    <div class="sk-ctx-sep"></div>
    <!-- 一键拉取云端配置 / 一键补全多语言配置（2026-10-11） -->
    <button class="sk-ctx-item" :disabled="pulling" @click="ctxPullCloud">
      {{ pulling ? $t('AiSkill.Action.Pulling') : $t('AiSkill.Action.PullCloud') }}
    </button>
    <button class="sk-ctx-item" :disabled="completing" @click="ctxCompleteLangs">
      {{ completing ? $t('AiSkill.Action.Completing') : $t('AiSkill.Action.CompleteLangs') }}
    </button>
    <div class="sk-ctx-sep"></div>
    <!-- 来源筛选（三选一，互斥）：全部 / 仅显示云端配置 / 仅显示本地配置 -->
    <button class="sk-ctx-item" :class="{ 'sk-ctx-on': sourceFilter === 'all' }" @click="setSourceFilter('all')">
      {{ $t('AiSkill.Action.ShowAll') }}
    </button>
    <button class="sk-ctx-item" :class="{ 'sk-ctx-on': sourceFilter === 'cloud' }" @click="setSourceFilter('cloud')">
      {{ $t('AiSkill.Action.OnlyCloud') }}
    </button>
    <button class="sk-ctx-item" :class="{ 'sk-ctx-on': sourceFilter === 'local' }" @click="setSourceFilter('local')">
      {{ $t('AiSkill.Action.OnlyLocal') }}
    </button>
    <div class="sk-ctx-sep"></div>
    <!-- 多语言筛选（三选一，互斥）：全部 / 仅显示未完成 / 不显示未完成 -->
    <button class="sk-ctx-item" :class="{ 'sk-ctx-on': langFilter === 'all' }" @click="setLangFilter('all')">
      {{ $t('AiSkill.Action.ShowAllLangs') }}
    </button>
    <button class="sk-ctx-item" :class="{ 'sk-ctx-on': langFilter === 'incomplete' }" @click="setLangFilter('incomplete')">
      {{ $t('AiSkill.Action.OnlyIncomplete') }}
    </button>
    <button class="sk-ctx-item" :class="{ 'sk-ctx-on': langFilter === 'complete' }" @click="setLangFilter('complete')">
      {{ $t('AiSkill.Action.HideIncomplete') }}
    </button>
  </div>

  <!-- 多语言未完成弹窗 -->
  <div v-if="incomplete.show" class="sk-modal-mask" @click.self="incomplete.show = false">
    <div class="sk-modal">
      <div class="sk-modal-head">
        <h3>{{ $t('AiSkill.Incomplete.Title') }}</h3>
        <button class="ai-btn ai-btn-sm" @click="incomplete.show = false">✕</button>
      </div>
      <div class="sk-modal-body">
        <p class="sk-modal-desc">{{ incomplete.message || $t('AiSkill.Incomplete.Desc') }}</p>
        <p class="sk-modal-langs">
          {{ $t('AiSkill.Incomplete.Langs') }}：
          <span v-for="l in incomplete.langs" :key="l" class="sk-lang-chip">{{ l }}</span>
        </p>
        <div class="sk-modal-table">
          <div class="sk-modal-row sk-modal-row-head">
            <span>{{ $t('AiSkill.Incomplete.ColSkill') }}</span>
            <span>{{ $t('AiSkill.Incomplete.ColMissing') }}</span>
          </div>
          <div v-for="it in incomplete.skills" :key="it.name" class="sk-modal-row">
            <span class="sk-modal-name">{{ it.name }}</span>
            <span>
              <span v-for="l in it.missingLangs" :key="l" class="sk-lang-chip sk-lang-miss">{{ l }}</span>
            </span>
          </div>
        </div>
      </div>
      <div class="sk-modal-foot">
        <button class="ai-btn ai-btn-primary" @click="incomplete.show = false">{{ $t('AiSkill.Incomplete.Close') }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'
import { $alert } from '@/components/js/utils/alert'
import { fetchAiConfig, saveAiConfigPatch, getCachedAiConfig, getCachedAgentTools, tokenizeQuery, matchAllTokens, getCachedSkillFlags, getCachedCloudOnlySkills, getCachedSkillLangs } from './aiConfigBus'

// AiAgent 全量工具名（与 buildToolRegistry 一致，供绑定工具池展示）

const { t, locale } = useI18n()
const availableTools = [
  'http_request',
  'browser_navigate', 'browser_screenshot', 'browser_get_text', 'browser_click', 'browser_input', 'browser_evaluate_js',
  'file_list', 'file_search', 'file_read', 'file_context', 'file_write',
  'tcp_request', 'udp_send',
  'extract_regex', 'decode_text',
  'oob_get_domain', 'oob_generate_payload', 'oob_check_hits',
  'generate_poc',
  'list_audit_files', 'read_audit_file', 'search_audit_code', 'audit_findings'
]

// 配置与技能列表（整份 AiConfig 持有，保存时原样回写其它字段）
const config = ref<any>(null)
const skills = ref<any[]>([])
const current = ref<any>(null)
const search = ref('')
const saving = ref(false)
const toolInput = ref('')

// ══ 多语言编辑（2026-09-28）══════════════════════════════════════════
// 数据约定与控制器 config.AiSkill / POC 的 Languages+DefaultLanguage 同构：
//   languages[语言码] = { name, description, content }，平面 name/description/content
//   是「基准语言（defaultLanguage，缺省 cn）文本」的运行时解析字段（保存时由 GUI 同步）。

// 语言下拉框选项：复用主进程「关于>软件语言」菜单的动态发现列表（Windowmanager.buildMenu
// 扫描 GuiConfig/language/*.json 构建，id 约定 `menu.language.<代码>`、label 为该语言自称）。
// 这样技能库能编辑的语言与软件支持的语言天然一致——想加日文只需放 ja.json，菜单与本下拉框同时出现。
interface LangOption { code: string; label: string }
const MENU_LANG_ID = 'menu.language.'
const langOptions = ref<LangOption[]>([])
// 当前编辑语言：初始跟随软件界面语言；用户在「关于>软件语言」切语言时跟随切换。
// 它只决定右侧三个输入框读写哪个语言块，不改变软件界面语言。
const editLang = ref(String(locale.value || 'cn'))
watch(locale, (v) => { editLang.value = String(v || 'cn') })

// editLangLabel 胶囊显示的文本：该语言的自称（如「中文」「English」），找不到回退语言码
const editLangLabel = computed(() =>
  langOptions.value.find(l => l.code === editLang.value)?.label || editLang.value)

// findMenuNode 在主进程菜单树里按 id 递归找节点
const findMenuNode = (nodes: any, id: string): any => {
  if (!Array.isArray(nodes)) return null
  for (const n of nodes) {
    if (!n || typeof n !== 'object') continue
    if (String(n.id || '') === id) return n
    const hit = findMenuNode(n.children, id)
    if (hit) return hit
  }
  return null
}

// loadLangOptions 从主进程菜单树拉语言列表；拿不到时兜底 cn/en（label 为各语言自称，非界面文案）
const loadLangOptions = async (): Promise<void> => {
  try {
    const tree = await window.api?.getMenuTree?.()
    const node = findMenuNode(tree, 'menu.language')
    const opts: LangOption[] = []
    for (const child of (node?.children || [])) {
      const id = String(child?.id || '')
      if (!id.startsWith(MENU_LANG_ID)) continue
      const code = id.slice(MENU_LANG_ID.length)
      if (code) opts.push({ code, label: String(child?.label || code) })
    }
    if (opts.length) langOptions.value = opts
  } catch { /* 渲染层早于主进程就绪等场景：走兜底 */ }
  if (!langOptions.value.length) {
    langOptions.value = [{ code: 'cn', label: '中文' }, { code: 'en', label: 'English' }]
  }
}

// normalizeSkill 单条技能归一化（加载后调用）：保证 languages/defaultLanguage 存在；
// 旧版单语言数据（平面字符串、无语言块）迁入基准语言块——与控制器 NormalizeMultiLang 同语义
const normalizeSkill = (s: any): void => {
  if (!s || typeof s !== 'object') return
  if (typeof s.defaultLanguage !== 'string' || !s.defaultLanguage.trim()) s.defaultLanguage = 'cn'
  if (!s.languages || typeof s.languages !== 'object' || Array.isArray(s.languages)) s.languages = {}
  const dl = s.defaultLanguage
  const base = s.languages[dl]
  if (!base || typeof base !== 'object') {
    // 基准语言块缺失：平面字段（历史事实源）迁入；全部为空则不造空块
    if (String(s.name || '') || String(s.description || '') || String(s.content || '')) {
      s.languages[dl] = { name: String(s.name || ''), description: String(s.description || ''), content: String(s.content || '') }
    }
  }
}

// finalizeSkill 保存前归一化（原地改，保持语言块对象引用不脱钩 v-model 绑定）：
// 空语言块剔除落盘；平面 name/description/content 同步为基准语言文本（控制器 aiBuildPromptContent
// 等旧消费路径按平面字段取值）
const finalizeSkill = (s: any): void => {
  if (!s || typeof s !== 'object') return
  if (typeof s.defaultLanguage !== 'string' || !s.defaultLanguage.trim()) s.defaultLanguage = 'cn'
  const dl = s.defaultLanguage
  if (!s.languages || typeof s.languages !== 'object' || Array.isArray(s.languages)) s.languages = {}
  for (const code of Object.keys(s.languages)) {
    const blk = s.languages[code]
    if (!blk || typeof blk !== 'object') { delete s.languages[code]; continue }
    blk.name = String(blk.name || '')
    blk.description = String(blk.description || '')
    blk.content = String(blk.content || '')
    if (!blk.name && !blk.description && !blk.content) delete s.languages[code]
  }
  const base = s.languages[dl] || {}
  s.name = String(base.name || '')
  s.description = String(base.description || '')
  s.content = String(base.content || '')
}

// skillField 按当前编辑语言取展示文本（字段级回退：editLang → defaultLanguage → 任一语言 → 平面字段），
// 与控制器 config.AiSkill.LangText 同语义；列表名/描述用
const skillField = (s: any, field: 'name' | 'description' | 'content'): string => {
  if (!s || typeof s !== 'object') return ''
  const langs: string[] = []
  if (editLang.value) langs.push(editLang.value)
  const dl = typeof s.defaultLanguage === 'string' ? s.defaultLanguage : ''
  if (dl && !langs.includes(dl)) langs.push(dl)
  const codes = s.languages && typeof s.languages === 'object' && !Array.isArray(s.languages) ? Object.keys(s.languages).sort() : []
  for (const c of codes) if (!langs.includes(c)) langs.push(c)
  for (const c of langs) {
    const blk = s.languages?.[c]
    const v = blk && typeof blk === 'object' ? blk[field] : ''
    if (typeof v === 'string' && v.trim()) return v
  }
  const flat = s[field]
  return typeof flat === 'string' ? flat : ''
}

// currentLangBlock 当前编辑语言的语言块（切到没写过的语言时建空块，保证 v-model 有绑定目标）。
// computed 内的建块是受控副作用：仅在「current 或 editLang 变化后首次访问且块缺失」时发生。
const currentLangBlock = computed<Record<string, string>>(() => {
  const empty = { name: '', description: '', content: '' }
  const s = current.value
  if (!s || typeof s !== 'object') return empty
  if (!s.languages || typeof s.languages !== 'object' || Array.isArray(s.languages)) s.languages = {}
  if (!s.languages[editLang.value] || typeof s.languages[editLang.value] !== 'object') {
    s.languages[editLang.value] = { name: '', description: '', content: '' }
  }
  return s.languages[editLang.value]
})

// langBlockValue 取**指定语言块**的字段值（不回退）——「从上一语言复制」判断源语言是否有内容用
const langBlockValue = (s: any, code: string, field: string): string => {
  const blk = s?.languages?.[code]
  const v = blk && typeof blk === 'object' ? blk[field] : ''
  return typeof v === 'string' ? v : ''
}

// copyFromPrevLang 从上一语言复制：对技能名/描述/正文三个字段，当前语言为空的字段
// 从语言列表中当前项**之前**的语言（由近及远）找第一个非空值填入——只填空字段，
// 不覆盖已写内容（防止误触丢稿）；没有任何可复制内容时提示。
const copyFromPrevLang = (): void => {
  const s = current.value
  if (!s) return
  const idx = langOptions.value.findIndex(l => l.code === editLang.value)
  if (idx <= 0) {
    $alert.warning(t('AiSkill.Alert.CopyNone'), t('AiSkill.Action.CopyFromPrev'))
    return
  }
  const blk = currentLangBlock.value
  if (!blk) return
  let copied = 0
  for (const f of ['name', 'description', 'content'] as const) {
    if (String(blk[f] || '').trim()) continue
    for (let i = idx - 1; i >= 0; i--) {
      const v = langBlockValue(s, langOptions.value[i].code, f)
      if (v.trim()) { blk[f] = v; copied++; break }
    }
  }
  if (copied > 0) $alert.success(t('AiSkill.Alert.Copied', { count: copied }))
  else $alert.warning(t('AiSkill.Alert.CopyNone'), t('AiSkill.Action.CopyFromPrev'))
}

// AiAgent 内置工具目录（绑定工具池用）：2026-09-01 起 UI 已迁到 AiAgentPanel 的独立 tab，
// 这里只保留数据用于「技能绑定工具」选择池。
interface BuiltinTool { name: string; description: string; perm: number }
const agentTools = ref<BuiltinTool[]>([])

// availableToolNames 绑定工具池：有上报目录用上报的（与 AiAgent 实际注册表一致），
// 否则回退静态清单；两者并集兜底防上报缺项
const availableToolNames = computed<string[]>(() => {
  if (!agentTools.value.length) return availableTools
  const set = new Set<string>(agentTools.value.map(t => t.name))
  for (const t of availableTools) set.add(t)
  return [...set]
})

// skillSearchText 单条技能的搜索文本：全部语言的名称/描述/正文 + 平面字段 + 工具名
// （用户可能用任一语言的关键词搜技能）
const skillSearchText = (s: any): string => {
  const parts: string[] = [s.name, s.description, s.content]
  const langs = s.languages && typeof s.languages === 'object' && !Array.isArray(s.languages) ? s.languages : {}
  for (const blk of Object.values(langs)) {
    if (!blk || typeof blk !== 'object') continue
    parts.push((blk as any).name, (blk as any).description, (blk as any).content)
  }
  if (Array.isArray(s.tools)) parts.push(...s.tools)
  return parts.filter(x => typeof x === 'string').join(' ')
}

// ══ 云端来源 / 多语言完整性（2026-10-11）══════════════════════════════
// 三份数据都由控制器**回包结果层**（GetAiAgentConfigResult）下发，**不属于 AiConfig**：
// AiConfig 是双向载荷（GUI 保存时整份回传并落盘、再广播 AiAgent），
// 只读标记一旦混进去就会被写进 yaml ⇒ 它们走 aiConfigBus 的独立缓存。
const skillFlags = ref<Record<string, { Cloud?: boolean; CloudSame?: boolean; MissingLangs?: string[] }>>({})
const cloudOnlySkills = ref<any[]>([]) // 云端归档有、本地还没有（虚拟主键 Key="cloud:<技能名>"）
const skillLangs = ref<string[]>([])   // 本机要求覆盖的语言码（多语言完整性检测口径）

function syncSkillMeta(): void {
  skillFlags.value = getCachedSkillFlags() || {}
  cloudOnlySkills.value = getCachedCloudOnlySkills() || []
  skillLangs.value = getCachedSkillLangs() || []
}

// flagOf 本地技能的只读标记（按技能名索引）。★ 未同步过云端时控制器不下发任何标记，
// 这里取到空对象 ⇒ 一律显示「本地」（宁可少标，不误报"云端没有"）。
const flagOf = (s: any): { Cloud?: boolean; CloudSame?: boolean; MissingLangs?: string[] } =>
  skillFlags.value[String(s?.name || '')] || {}

// isCloudOnly 云端独有行：本地 ai.skillsJson 里**没有实体**（一键拉取才会并入）
const isCloudOnly = (s: any): boolean => s?.CloudOnly === true

const missingLangsOf = (s: any): string[] => {
  const m = flagOf(s).MissingLangs
  return Array.isArray(m) ? m : []
}

// 来源胶囊（2026-10-11）：本地 / 本地+云端 / 云端
// ★ 用户口径：两边都有时显示**一枚**「本地+云端」胶囊，不是两枚分立胶囊；
//   内容是否一致只用**颜色 + 悬浮提示**区分（不另造第四种文案）。
interface SrcBadge { text: string; cls: string; title: string }
function sourceBadge(s: any): SrcBadge {
  if (isCloudOnly(s)) {
    return { text: t('AiSkill.Source.CloudOnly'), cls: 'sk-src-cloud', title: t('AiSkill.Source.CloudOnlyTip') }
  }
  const f = flagOf(s)
  if (f.Cloud === true) {
    return {
      text: t('AiSkill.Source.Both'),
      cls: f.CloudSame === true ? 'sk-src-both' : 'sk-src-both-diff',
      title: f.CloudSame === true ? t('AiSkill.Source.BothSameTip') : t('AiSkill.Source.BothDiffTip'),
    }
  }
  return { text: t('AiSkill.Source.Local'), cls: 'sk-src-local', title: t('AiSkill.Source.LocalTip') }
}

// 右键里的两组视图筛选（各自三选一、互斥；两组之间**可叠加**）
const sourceFilter = ref<'all' | 'cloud' | 'local'>('all')
const langFilter = ref<'all' | 'incomplete' | 'complete'>('all')
// ★ 切换筛选必须先关菜单：菜单是浮层，不关会盖住列表让用户以为"点了没反应"
function setSourceFilter(v: 'all' | 'cloud' | 'local'): void { sourceFilter.value = v; closeSkillMenu() }
function setLangFilter(v: 'all' | 'incomplete' | 'complete'): void { langFilter.value = v; closeSkillMenu() }

// 分词搜索：全部语言文本命中所有分词才显示
const tokens = computed(() => tokenizeQuery(search.value))

// displaySkills 展示列表 = 本地技能 ∪ 云端归档独有（2026-10-11）
// 云端独有行由控制器造虚拟主键 Key="cloud:<技能名>"，本地技能没有 Key ⇒ 两者同名不同源也能区分。
const displaySkills = computed<any[]>(() => [...skills.value, ...cloudOnlySkills.value])

const filteredSkills = computed(() => {
  const src = sourceFilter.value
  const lf = langFilter.value
  let list = displaySkills.value
  // 「仅显示云端配置」= 只留云端独有行（本地还没有的）；「仅显示本地配置」= 云端没有的
  if (src === 'cloud') list = list.filter(s => isCloudOnly(s))
  else if (src === 'local') list = list.filter(s => !isCloudOnly(s) && flagOf(s).Cloud !== true)
  if (lf === 'incomplete') list = list.filter(s => missingLangsOf(s).length > 0)
  else if (lf === 'complete') list = list.filter(s => missingLangsOf(s).length === 0)
  if (!tokens.value.length) return list
  return list.filter(s => matchAllTokens(skillSearchText(s), tokens.value))
})

// 兼容旧数据：tools 可能缺失/是字符串
const currentTools = computed<string[]>(() => {
  const t = current.value?.tools
  if (Array.isArray(t)) return t.filter((x: any) => typeof x === 'string' && x.trim())
  if (typeof t === 'string' && t.trim()) return t.split(/[,\s]+/).filter(Boolean)
  return []
})

// 当前生效的绑定工具并集（启用技能）
const enabledToolCount = computed(() => {
  const set = new Set<string>()
  for (const s of skills.value) {
    if (s.enabled === false) continue
    for (const t of (Array.isArray(s.tools) ? s.tools : [])) set.add(t)
  }
  return set.size
})

// 列表 key（新增技能无 Id，退化为引用）
// ══ 勾选（分享用；键 = 技能名，与云端去重键一致，见 CLAUDE.md 3.466）════
const checkedKeys = ref<string[]>([])
const isChecked = (s: any): boolean => checkedKeys.value.includes(String(s?.name || ''))
const toggleChecked = (s: any): void => {
  if (isCloudOnly(s)) return // 云端独有行不在本地，勾选它只会给分享/批量删出一堆空名
  const k = String(s?.name || '')
  if (!k) return
  const next = new Set(checkedKeys.value)
  if (next.has(k)) next.delete(k); else next.add(k)
  checkedKeys.value = Array.from(next)
}

// ══ 右键菜单 ══════════════════════════════════════════════════
const skillMenu = ref<{ show: boolean; x: number; y: number }>({ show: false, x: 0, y: 0 })
function openSkillMenu(e: MouseEvent, s: any): void {
  selectSkill(s)
  // mh 随菜单项增多同步放大（2026-10-11：新增拉取/补全/两组筛选共 8 项），
  // 否则菜单底部会被窗口下沿截断，最后几项"看得见点不到"
  const mw = 320
  const mh = 430
  skillMenu.value = {
    show: true,
    x: Math.min(e.clientX, window.innerWidth - mw - 8),
    y: Math.min(e.clientY, window.innerHeight - mh - 8),
  }
}
function closeSkillMenu(): void { skillMenu.value.show = false }
const clearChecked = (): void => { checkedKeys.value = []; closeSkillMenu() }
const toggleAllOnPage = (): void => {
  // ★ 云端独有行不参与勾选（本地没有实体），全选只覆盖本地技能
  const names = filteredSkills.value.filter((s: any) => !isCloudOnly(s)).map((s: any) => String(s?.name || '')).filter(Boolean)
  const allOn = names.length > 0 && names.every(n => checkedKeys.value.includes(n))
  const next = new Set(checkedKeys.value)
  if (allOn) names.forEach(n => next.delete(n))
  else names.forEach(n => next.add(n))
  checkedKeys.value = Array.from(next)
  closeSkillMenu()
}

// ══ 分享到云端（2026-10-11 由「分享到 TestSecVulnService」改名，命令字不变）══
// 控制器侧会先做**多语言完整性检测**（用本机界面语言集合逐一检查所选技能的每个语言块正文），
// 未完成时拒绝分享并回报 (技能名 → 缺失语言) 明细，由下面的弹窗列出。
// 完成后按技能名与云端自动去重；登录态由控制器持有，needLogin 时唤起用户中心并在登录后自动重试。
const pendingSkillShare = ref<{ names: string[]; all: boolean } | null>(null)
const incomplete = ref<{ show: boolean; langs: string[]; skills: Array<{ name: string; missingLangs: string[] }>; message: string }>({
  show: false, langs: [], skills: [], message: '',
})

function doShareSkills(names: string[], all: boolean): void {
  const payload = { CommandA: 'ShareSkillsToCloud', Data: { Names: names, All: all } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}
function ctxShareSkills(all: boolean): void {
  const names = all ? [] : checkedKeys.value.slice()
  closeSkillMenu()
  if (!all && names.length === 0) {
    $alert.warning(t('AiSkill.Action.ShareToCloud'), t('AiSkill.Alert.SelectToShare'))
    return
  }
  pendingSkillShare.value = { names, all }
  doShareSkills(names, all)
  $alert.info(t('AiSkill.Action.ShareToCloud'), t('AiSkill.Alert.Submitting'), 3000)
}
function handleShareSkillResult(d: any): void {
  const title = t('AiSkill.Action.ShareToCloud')
  const res = d || {}
  if (res.incomplete) {
    incomplete.value = {
      show: true,
      langs: Array.isArray(res.langs) ? res.langs : [],
      skills: Array.isArray(res.skills) ? res.skills : [],
      message: String(res.message || ''),
    }
    return
  }
  if (res.needLogin) {
    eventBus.emit('open-user-center')
    $alert.warning(title, t('AiSkill.Alert.LoginRequired'))
    return
  }
  if (res.success) {
    pendingSkillShare.value = null
    if (res.duplicated || (res.submitted || 0) === 0) {
      $alert.info(title, t('AiSkill.Alert.AllDuplicated', { n: res.skipped || 0 }), 5000)
    } else {
      $alert.success(title, t('AiSkill.Alert.Submitted', { n: res.submitted || 0, skip: res.skipped || 0 }), 5000)
    }
    return
  }
  const detail = (res.errors || []).length ? String.fromCharCode(10) + (res.errors || []).slice(0, 5).join(String.fromCharCode(10)) : ''
  $alert.error(title, (res.message || res.error || t('AiSkill.Alert.ShareFailed')) + detail, 6000)
}
// ══ 一键拉取云端配置 / 一键补全多语言配置（2026-10-11）══════════════
//
// 拉取：控制器侧 SyncCloudSkills(**force=true**) —— 必须与后台 30 分钟定时同步
// （先比归档哈希、一致就跳过）区分开：用户在列表上**按了一下**就必须真的去云端取一次，
// 否则版本号一致时直接跳过 ⇒ 用户眼里就是"点了没反应"。
// 合并语义沿用控制器 mergeCloudSkills：**按技能名只增不删**（重复的丢弃、不重复的保留），
// 本地已有同名技能**不会被云端覆盖**。
//
// 补全：把内置翻译表覆盖得到的语言块补进缺失的技能（放宽后的口径，不动基准语言正文）。
const pulling = ref<boolean>(false)
const completing = ref<boolean>(false)
let pullTimer: number | null = null
let completeTimer: number | null = null

function clearActionTimers(): void {
  if (pullTimer !== null) { window.clearTimeout(pullTimer); pullTimer = null }
  if (completeTimer !== null) { window.clearTimeout(completeTimer); completeTimer = null }
}

// sendAction 发一条无参指令；拿不到 TcpSend 绑定时返回 false（由调用方提示）
function sendAction(command: string): boolean {
  if (!window.api?.TcpSend) {
    $alert.error(t('AiSkill.Action.PullCloud'), t('AiSkill.Alert.NoApi'))
    return false
  }
  const payload = { CommandA: command, Data: {} }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
  return true
}

// armTimeout 30 秒兜底：回包丢了也要把按钮解冻（否则标记永久挂着，用户以为还在跑）
function armTimeout(which: 'pull' | 'complete'): void {
  const settle = (): void => {
    if (which === 'pull') {
      pulling.value = false
      pullTimer = null
      $alert.error(t('AiSkill.Action.PullCloud'), t('AiSkill.Alert.PullFailed'))
    } else {
      completing.value = false
      completeTimer = null
      $alert.error(t('AiSkill.Action.CompleteLangs'), t('AiSkill.Alert.CompleteFailed'))
    }
  }
  if (which === 'pull') {
    if (pullTimer !== null) window.clearTimeout(pullTimer)
    pullTimer = window.setTimeout(settle, 30000)
  } else {
    if (completeTimer !== null) window.clearTimeout(completeTimer)
    completeTimer = window.setTimeout(settle, 30000)
  }
}

function ctxPullCloud(): void {
  closeSkillMenu()
  if (pulling.value) { // 在途早退：按钮 :disabled 只挡得住菜单这一条路径
    $alert.warning(t('AiSkill.Action.PullCloud'), t('AiSkill.Alert.PullBusy'))
    return
  }
  if (!sendAction('PullCloudSkills')) return
  pulling.value = true
  armTimeout('pull')
  $alert.info(t('AiSkill.Action.PullCloud'), t('AiSkill.Alert.Pulling'))
}

function ctxCompleteLangs(): void {
  closeSkillMenu()
  if (completing.value) {
    $alert.warning(t('AiSkill.Action.CompleteLangs'), t('AiSkill.Alert.CompleteBusy'))
    return
  }
  if (!sendAction('CompleteSkillLangs')) return
  completing.value = true
  armTimeout('complete')
  $alert.info(t('AiSkill.Action.CompleteLangs'), t('AiSkill.Alert.Completing'))
}

// reloadSkills 拉取/补全后重拉配置并同步只读标记（列表会多出/变色）
function reloadSkills(): void {
  fetchAiConfig((cfg) => {
    config.value = cfg || {}
    skills.value = Array.isArray(config.value.skills) ? config.value.skills : []
    skills.value.forEach(normalizeSkill)
    syncSkillMeta()
    if (!current.value || !skills.value.includes(current.value)) {
      current.value = skills.value[0] || null
    }
  })
}

function handlePullResult(d: any): void {
  if (pullTimer !== null) { window.clearTimeout(pullTimer); pullTimer = null }
  pulling.value = false
  const res = d || {}
  if (!res.success) {
    $alert.error(t('AiSkill.Action.PullCloud'), String(res.error || res.message || t('AiSkill.Alert.PullFailed')))
    return
  }
  const added = Number(res.added || 0)
  const total = Number(res.total || 0)
  if (added > 0) $alert.success(t('AiSkill.Action.PullCloud'), t('AiSkill.Alert.PullDone', { n: added, total }))
  else $alert.info(t('AiSkill.Action.PullCloud'), t('AiSkill.Alert.PullNoChange', { total }))
  reloadSkills()
}

function handleCompleteResult(d: any): void {
  if (completeTimer !== null) { window.clearTimeout(completeTimer); completeTimer = null }
  completing.value = false
  const res = d || {}
  if (!res.success) {
    $alert.error(t('AiSkill.Action.CompleteLangs'), String(res.error || t('AiSkill.Alert.CompleteFailed')))
    return
  }
  const n = Number(res.completed || 0)
  if (n > 0) $alert.success(t('AiSkill.Action.CompleteLangs'), t('AiSkill.Alert.CompleteDone', { n }))
  else $alert.info(t('AiSkill.Action.CompleteLangs'), t('AiSkill.Alert.CompleteNone'))
  reloadSkills()
}

function onSkillShareUserCenterLoggedIn(): void {
  const pending = pendingSkillShare.value
  if (!pending) return
  doShareSkills(pending.names, pending.all)
}

// 列表 key：云端独有行走**虚拟主键**，本地技能没有 Id 退化到技能名（技能名天然唯一）
const keyOf = (s: any): string => s?.Key || s?.Id || s?.name || String(skills.value.indexOf(s))

// selectSkill 选中一条技能进右侧编辑器。
// ★ 云端独有行没有本地实体：编辑器的 v-model 会直接写这个对象，而它并不在 skills 里
//   ⇒ 改了也存不下去。故只允许选中本地技能（与「一键拉取云端配置」互为补充）。
function selectSkill(s: any): void {
  if (isCloudOnly(s)) return
  current.value = s
}

let unsubscribeShare: (() => void) | null = null
// 一次性订阅的注销句柄集合（2026-10-11：新增拉取/补全两条结果订阅）
const offs: Array<() => void> = []

// 勾选键失效清理：列表刷新/搜索后把已不存在的技能名从勾选里剔除
watch(skills, () => {
  const alive = new Set(skills.value.map((s: any) => String(s?.name || '')))
  const next = checkedKeys.value.filter(k => alive.has(k))
  if (next.length !== checkedKeys.value.length) checkedKeys.value = next
})

onUnmounted(() => {
  if (unsubscribeShare) unsubscribeShare()
  for (const off of offs) off()
  clearActionTimers() // 30 秒兜底定时器不解绑会在组件销毁后回调（改已卸载的 ref）
  eventBus.off('user-center-logged-in', onSkillShareUserCenterLoggedIn)
})

onMounted(() => {
  loadLangOptions()
  // 分享结果单独订阅且不回放历史（一次性事件，回放会重复弹旧结果）
  unsubscribeShare = tcpBus.on('skill_share_result', (_c1: any, c2: any, _c3: any, _c4: any, _s: any, data: any) => {
    if (c2 !== 'ShareSkillsToCloudResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'ShareSkillsToCloudResult') return
    handleShareSkillResult(body.Data)
  }, false)
  eventBus.on('user-center-logged-in', onSkillShareUserCenterLoggedIn)
  // 拉取/补全结果同样**不回放历史**（一次性事件；回放会把旧结果当新结果再弹一次）
  offs.push(tcpBus.on('skill_pull_result', (_c1: any, c2: any, _c3: any, _c4: any, _s: any, data: any) => {
    if (c2 !== 'PullCloudSkillsResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'PullCloudSkillsResult') return
    handlePullResult(body.Data)
  }, false))
  offs.push(tcpBus.on('skill_lang_result', (_c1: any, c2: any, _c3: any, _c4: any, _s: any, data: any) => {
    if (c2 !== 'CompleteSkillLangsResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'CompleteSkillLangsResult') return
    handleCompleteResult(body.Data)
  }, false))
  // 优先取本地缓存（AiAgentPanel 已通过 handleConfigResult 同步到缓存），避免首次拉取前的短暂空状态
  const cached = getCachedAiConfig()
  if (cached) {
    config.value = cached
    skills.value = Array.isArray(cached.skills) ? cached.skills : []
    skills.value.forEach(normalizeSkill)
    syncSkillMeta() // 来源胶囊 / 多语言缺失 / 「仅云端」行（只读标记，来自回包结果层）
    if (skills.value.length) current.value = skills.value[0]
    // 在线 AiAgent 上报的内置工具目录（缓存已在 handleConfigResult 时同步）
    const tools = getCachedAgentTools()
    agentTools.value = tools.map(t => ({
      name: String(t?.name || ''),
      description: String(t?.description || ''),
      perm: Number(t?.perm ?? 0)
    })).filter(t => t.name)
    return
  }
  // 缓存为空：走网络拉取
  fetchAiConfig((cfg) => {
    config.value = cfg || {}
    skills.value = Array.isArray(config.value.skills) ? config.value.skills : []
    skills.value.forEach(normalizeSkill)
    syncSkillMeta()
    if (skills.value.length) current.value = skills.value[0]
    // 在线 AiAgent 上报的内置工具目录（缓存已在 fetchAiConfig 内更新）
    const tools = getCachedAgentTools()
    agentTools.value = tools.map(t => ({
      name: String(t?.name || ''),
      description: String(t?.description || ''),
      perm: Number(t?.perm ?? 0)
    })).filter(t => t.name)
  })
})

const addSkill = (): void => {
  // 新技能以当前编辑语言为基准语言建块（语言块的唯一事实源），平面字段同步同值
  const dl = editLang.value || 'cn'
  const blk = { name: t('AiSkill.Action.New'), description: '', content: '' }
  const s: any = {
    name: blk.name, description: '', enabled: true, tools: [], content: '',
    defaultLanguage: dl, languages: { [dl]: { ...blk } }
  }
  skills.value.push(s)
  current.value = s
}

// ── 工具绑定编辑 ────────────────────────────────────────────
const normalizeTool = (raw: string): string => raw.trim().replace(/\s+/g, '_').toLowerCase()

const addTool = (): void => {
  const t = normalizeTool(toolInput.value)
  if (!t || !current.value) return
  if (!Array.isArray(current.value.tools)) current.value.tools = []
  if (!current.value.tools.includes(t)) current.value.tools.push(t)
  toolInput.value = ''
}

const removeTool = (t: string): void => {
  if (!current.value) return
  current.value.tools = currentTools.value.filter(x => x !== t)
}

const toggleTool = (t: string): void => {
  if (!current.value) return
  if (currentTools.value.includes(t)) removeTool(t)
  else {
    if (!Array.isArray(current.value.tools)) current.value.tools = []
    current.value.tools.push(t)
  }
}

const save = (): void => {
  if (!config.value) return
  // 保存前归一化：剔除空语言块 + 平面字段同步基准语言文本（原地改，编辑绑定不脱钩）
  skills.value.forEach(finalizeSkill)
  config.value.skills = skills.value
  saving.value = true
  // 2026-09-23：改用**按字段增量**保存（只写 ai.skillsJson）——理由同 PromptGroupTab：
  // 整份写回会用挂载时的旧快照把「设置」页已保存的改动静默回滚。
  saveAiConfigPatch({ skillsJson: skills.value }, (ok, msg, latest) => {
    saving.value = false
    if (ok) {
      $alert.success(t('common.saved'), msg || t('AiSkill.Alert.Updated'))
      if (latest) config.value = latest
    } else {
      $alert.error(t('common.saveFailed'), msg || t('common.unknownError'))
    }
  })
}
</script>

<style scoped>
.sk-tab { display: flex; flex-direction: column; height: 100%; background: #fff; }
.sk-toolbar {
  display: flex; align-items: center; gap: 8px; padding: 8px 14px;
  border-bottom: 1px solid #e2e8f0; background: #f8fafc;
}
.sk-search-box {
  display: flex; align-items: center; gap: 6px; flex: 1; max-width: 420px;
  background: #fff; border: 1px solid #e2e8f0; border-radius: 4px; padding: 4px 8px; color: #64748b;
}
.sk-search { flex: 1; border: none; outline: none; font-size: 12px; color: #1e293b; background: transparent; }
.sk-count { font-size: 11px; color: #64748b; }
.sk-body { flex: 1; display: grid; grid-template-columns: 320px 1fr; overflow: hidden; min-height: 0; }
.sk-list { border-right: 1px solid #e2e8f0; overflow-y: auto; }
.sk-list::-webkit-scrollbar { width: 5px; }
.sk-list::-webkit-scrollbar-track { background: #f1f5f9; }
.sk-list::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 4px; }
.sk-list::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.sk-item { padding: 8px 12px; border-bottom: 1px solid #f1f5f9; cursor: pointer; }
.sk-item:hover { background: #f8fafc; }
.sk-item.active { background: #4a80f02a; border-left: 3px solid #4a80f0; }
.sk-item.disabled { opacity: 0.55; }
.sk-item-head { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
.sk-item-name { font-size: 12px; font-weight: 600; color: #1e293b; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sk-item-badge { font-size: 10px; padding: 1px 6px; border-radius: 8px; flex-shrink: 0; }
.sk-item-badge.on { background: #dcfce7; color: #15803d; }
.sk-item-badge.off { background: #e2e8f0; color: #64748b; }
.sk-item-desc { font-size: 11px; color: #475569; margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sk-item-tools { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
.sk-item-meta { font-size: 10px; color: #94a3b8; margin-top: 4px; }
.sk-tool-chip {
  font-size: 10px; padding: 1px 6px; border-radius: 3px; background: #e0e7ff; color: #3730a3;
  font-family: ui-monospace, 'JetBrains Mono', monospace;
}
.sk-empty { padding: 40px 20px; text-align: center; color: #64748b; font-size: 12px; }
.sk-editor { display: flex; flex-direction: column; overflow: hidden; padding: 12px 16px; }
.sk-editor > .sk-row { flex-shrink: 0; }
.sk-row { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; font-size: 12px; }
.sk-row label { min-width: 60px; color: #64748b; flex-shrink: 0; }
.sk-row label.sk-check { display: inline-flex; align-items: center; gap: 4px; min-width: 0; color: #1e293b; }
.sk-row input, .sk-row select {
  flex: 1; background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 4px 8px; border-radius: 3px; font-size: 12px; min-width: 0;
}
.sk-row input:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.sk-row-top { align-items: flex-start; }
.sk-row-top > label { margin-top: 4px; }
.sk-row textarea {
  flex: 1; background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 6px 8px; border-radius: 3px; font-size: 12px; font-family: inherit;
  line-height: 1.6; resize: none; min-height: 400px;
  width: 100%; box-sizing: border-box;
}
.sk-row textarea:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
/* 技能正文容器铺满 */
.sk-row-top { align-items: stretch !important; flex: 1; display: flex; flex-direction: column; }
.sk-row-top > label { margin-top: 4px; flex-shrink: 0; }
.sk-tools-editor { flex: 1; display: flex; flex-direction: column; gap: 6px; }
.sk-chips { display: flex; flex-wrap: wrap; gap: 4px; }
.sk-tool-chip.editable { cursor: pointer; background: #fecdd3; color: #9f1239; }
.sk-tool-add { display: flex; gap: 6px; }
.sk-tool-add input {
  flex: 1; background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 4px 8px; border-radius: 3px; font-size: 12px;
}
.sk-tool-pool { display: flex; flex-wrap: wrap; gap: 4px; }
.sk-pool-chip {
  font-size: 10px; padding: 2px 7px; border-radius: 10px; cursor: pointer;
  border: 1px solid #cbd5e1; background: #fff; color: #475569;
  font-family: ui-monospace, 'JetBrains Mono', monospace;
}
.sk-pool-chip:hover { border-color: #4a80f0; color: #4a80f0; }
.sk-pool-chip.used { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.sk-hint { font-size: 11px; color: #64748b; }
/* ── 技能库按钮样式 ─────────────────────────────────────── */
.ai-btn {
  background: #e2e8f0; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 5px 12px; border-radius: 4px; cursor: pointer; font-size: 12px;
}
.ai-btn:hover { background: #cbd5e1; }
.ai-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.ai-btn-primary:disabled { background: #94a3b8; border-color: #94a3b8; cursor: not-allowed; }
.ai-btn-sm { padding: 3px 8px; font-size: 11px; }
/* ── 多语言编辑（2026-09-28）：语言下拉框 + 当前语言胶囊 ── */
.sk-lang-select {
  background: #fff; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 3px 6px; border-radius: 4px; font-size: 11px; cursor: pointer;
}
.sk-lang-select:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.sk-lang-pill {
  display: inline-block; margin-left: 6px; padding: 0 8px;
  font-size: 10px; font-weight: 600; line-height: 16px; white-space: nowrap;
  border-radius: 999px; background: #e0e7ff; color: #3730a3; border: 1px solid #c7d2fe;
}
/* 字段标签里的胶囊不随 label 的 min-width 挤压换行 */
.sk-row > label { display: inline-flex; align-items: center; }

/* ===== 勾选 / 右键菜单 / 多语言未完成弹窗（2026-10-04 新增） ===== */
.sk-item.checked { background: #eef2ff; }
.sk-checkbox { width: 13px; height: 13px; margin-right: 6px; flex-shrink: 0; cursor: pointer; accent-color: #2563eb; }
.sk-ctx-mask { position: fixed; inset: 0; z-index: 9998; }
.sk-ctx-menu {
  position: fixed; z-index: 9999; min-width: 220px; padding: 4px 0;
  background: #fff; border: 1px solid #dee2e6; border-radius: 6px;
  box-shadow: 0 4px 12px rgba(0,0,0,.15);
}
.sk-ctx-item {
  display: block; width: 100%; text-align: left; padding: 7px 14px;
  font-size: 13px; color: #495057; background: none; border: none; cursor: pointer;
}
.sk-ctx-item:hover { background: #f8f9fa; }
.sk-ctx-item.disabled { opacity: .45; cursor: not-allowed; }
/* 右键菜单里"当前生效的视图筛选项"高亮（2026-10-11）*/
.sk-ctx-item.sk-ctx-on { background: #e7f1ff; color: #1a73e8; font-weight: 600; }

/* ===== 来源胶囊（本地 / 本地+云端 / 云端，2026-10-11）=====
   放在「启用/停用」胶囊**前面**。★ 配色刻意**不用灰色**——灰底胶囊在浅色主题里
   与"未启用"的灰几乎分不开，三种来源会退化成"看不出区别"。 */
.sk-src-badge {
  display: inline-block; padding: 1px 6px; margin-right: 6px; border-radius: 10px;
  font-size: 11px; line-height: 16px; border: 1px solid transparent;
  user-select: none; white-space: nowrap;
}
.sk-src-local { background: #f0ebfd; color: #6b46c1; border-color: #ddd0fb; }
.sk-src-both { background: #e7f1ff; color: #1a73e8; border-color: #c6dafc; }
.sk-src-both-diff { background: #fff8e1; color: #a16207; border-color: #f4d98a; }
.sk-src-cloud { background: #e0f2fe; color: #0369a1; border-color: #bae6fd; }
/* 云端独有行：整行降低存在感（本地没有实体，不可编辑/勾选）*/
.sk-item-cloudonly { opacity: .72; }
.sk-item-cloudonly .sk-checkbox { cursor: not-allowed; }
.sk-ctx-sep { height: 1px; background: #e9ecef; margin: 4px 0; }
.sk-ctx-sub { position: relative; }
.sk-ctx-sub-title { display: flex; align-items: center; justify-content: space-between; }
.sk-ctx-arrow { color: #adb5bd; font-size: 15px; line-height: 1; }
.sk-ctx-submenu {
  display: none; position: absolute; left: 100%; top: -4px; min-width: 210px; padding: 4px 0;
  background: #fff; border: 1px solid #dee2e6; border-radius: 6px;
  box-shadow: 0 4px 12px rgba(0,0,0,.15); z-index: 10000;
}
.sk-ctx-sub:hover .sk-ctx-submenu { display: block; }
.sk-modal-mask {
  position: fixed; inset: 0; z-index: 10001; display: flex; align-items: center; justify-content: center;
  background: rgba(0,0,0,.35);
}
.sk-modal {
  width: 640px; max-width: 94vw; max-height: 86vh; display: flex; flex-direction: column;
  background: #fff; border-radius: 8px; box-shadow: 0 8px 28px rgba(0,0,0,.2);
}
.sk-modal-head {
  display: flex; align-items: center; justify-content: space-between;
  padding: 12px 16px; border-bottom: 1px solid #e9ecef;
}
.sk-modal-head h3 { font-size: 15px; color: #dc2626; }
.sk-modal-body { padding: 14px 16px; overflow: auto; }
.sk-modal-desc { font-size: 13px; color: #334155; margin-bottom: 8px; }
.sk-modal-langs { font-size: 12px; color: #64748b; margin-bottom: 10px; }
.sk-lang-chip {
  display: inline-block; margin: 0 4px 4px 0; padding: 1px 8px; border-radius: 9px;
  background: #e0e7ff; color: #3730a3; font-size: 11px; font-weight: 600;
}
.sk-lang-miss { background: #fee2e2; color: #b91c1c; }
.sk-modal-table { border: 1px solid #e2e8f0; border-radius: 6px; overflow: hidden; }
.sk-modal-row {
  display: grid; grid-template-columns: 1fr 1fr; gap: 8px; padding: 6px 10px;
  font-size: 12px; border-bottom: 1px solid #eef2f7;
}
.sk-modal-row:last-child { border-bottom: none; }
.sk-modal-row-head { background: #f1f5f9; color: #64748b; font-weight: 600; }
.sk-modal-name { color: #0f172a; font-weight: 600; word-break: break-all; }
.sk-modal-foot {
  display: flex; justify-content: flex-end; gap: 8px;
  padding: 10px 16px; border-top: 1px solid #e9ecef;
}
</style>

