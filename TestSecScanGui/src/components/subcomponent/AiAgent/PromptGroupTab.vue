<!--
  /src/components/subcomponent/AiAgent/PromptGroupTab.vue
  提示词组配置 tab（2026-09-01 四 tab 重构新增；2026-09-28 提示词组多语言编辑）
  数据源：GetAiAgentConfig → AiConfig.promptGroups（yaml ai.promptGroupsJson，控制器首次读取时
  自动灌入 21 个预置组：默认渗透流程/自动化渗透/代码审计污点跟踪 + 17 个漏洞类型专家组 + 禁止技能）
  + AiConfig.builtinPromptGroups（代码级内置场景库，控制器侧已带中英双语语言块）。
  多语言（2026-09-28）：组名/描述/匹配规则/正文存 languages[语言码] 语言块（defaultLanguage 为
  基准语言），工具栏「保存全部」右侧有语言下拉框（选项复用主进程「关于>软件语言」菜单的动态发现
  列表）与「从上一语言复制」（把已写好的语言内容填进当前语言的空字段，不覆盖已写内容）；
  四个编辑区标签后加胶囊显示当前编辑语言；匹配时控制器用全语言规则并集。
  功能：分词搜索（空格/逗号分隔多关键字 AND 匹配全部语言名称/描述/正文）+ 列表选择 + 编辑
  （组名/启用/排序/描述/匹配规则/正文）+ 保存（按字段增量回写 SaveAiAgentConfigPatch）。
-->
<template>
  <div class="pg-tab">
      <!-- 内置场景库说明（2026-09-05 新增） -->
      <div class="pg-lib-banner">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>
        {{ $t('AiPrompt.Hint.Builtin') }}
      </div>
    <!-- 工具栏 -->
    <div class="pg-toolbar">
      <div class="pg-search-box">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        <input v-model="search" class="pg-search" :placeholder="$t('AiPrompt.Ph.Search')" />
      </div>
      <span class="pg-count">{{ filteredGroups.length }} / {{ displayGroups.length }} 组</span>
      <button class="ai-btn ai-btn-sm" @click="addGroup">{{ $t('CaResult.Compare.New') }}</button>
      <button class="ai-btn ai-btn-primary ai-btn-sm" :disabled="saving" @click="save">{{ saving ? $t('common.saving') : $t('common.saveAll') }}</button>
      <!-- 多语言编辑（2026-09-28）：语言下拉框选项复用主进程「关于>软件语言」菜单的动态发现列表，
           切换后右侧四个编辑区读写对应语言的文本块；「从上一语言复制」把已写好的语言内容填进空字段 -->
      <select v-model="editLang" class="pg-lang-select" :title="$t('AiPrompt.Field.EditLanguage')">
        <option v-for="l in langOptions" :key="l.code" :value="l.code">{{ l.label }}</option>
      </select>
      <button class="ai-btn ai-btn-sm" :disabled="!current" :title="$t('AiPrompt.Hint.CopyFromPrev')" @click="copyFromPrevLang">{{ $t('AiPrompt.Action.CopyFromPrev') }}</button>
    </div>

    <!-- 分页（2026-09-05：内置库 600+ 组全量展示，列表分页显示） -->
    <div class="pg-pager">
      <button class="ai-btn ai-btn-sm" :disabled="page <= 1" @click="page = 1">{{ $t('common.firstPageArrow') }}</button>
      <button class="ai-btn ai-btn-sm" :disabled="page <= 1" @click="page -= 1">{{ $t('common.prevPageArrow') }}</button>
      <span class="pg-page-info">{{ $t('AiPrompt.PageInfo', { page, totalPages, pageSize }) }}</span>
      <button class="ai-btn ai-btn-sm" :disabled="page >= totalPages" @click="page += 1">{{ $t('common.nextPageArrow') }}</button>
      <button class="ai-btn ai-btn-sm" :disabled="page >= totalPages" @click="page = totalPages">{{ $t('common.lastPageArrow') }}</button>
    </div>

    <div class="pg-body">
      <!-- 左侧列表：全量展示（用户组 + 未被覆盖的内置组） -->
      <div class="pg-list">
        <div
          v-for="g in pagedGroups"
          :key="keyOf(g)"
          class="pg-item"
          :class="{ active: current === g, disabled: g.enabled === false, checked: isChecked(g), 'pg-item-cloudonly': isCloudOnly(g) }"
          @click="selectGroup(g)"
          @contextmenu.prevent="openGroupMenu($event, g)"
        >
          <div class="pg-item-head">
            <input class="pg-check" type="checkbox" :checked="isChecked(g)" :disabled="isCloudOnly(g)" @click.stop="toggleChecked(g)" />
            <span class="pg-item-name">{{ groupField(g, 'name') || $t('common.unnamedParen') }}</span>
            <!-- 来源胶囊（2026-10-11）：本地 / 本地+云端 / 云端；两边都有时只显示**一枚**「本地+云端」 -->
            <span class="pg-src-badge" :class="sourceBadge(g).cls" :title="sourceBadge(g).title">{{ sourceBadge(g).text }}</span>
            <span v-if="!isCloudOnly(g)" class="pg-item-badge" :class="typeBadgeClass(g)">{{ typeBadgeText(g) }}</span>
          </div>
          <div class="pg-item-desc">{{ groupField(g, 'description') || $t('common.noDescriptionShort') }}</div>
          <div class="pg-item-meta">
            <span>{{ $t('common.sort') }} {{ g.sort ?? 0 }}</span>
            <span>{{ (g.matchRules || []).length }} {{ $t('AiPrompt.Label.RulesCount') }}</span>
            <span v-if="g.enabled === false" class="pg-item-off">{{ $t('common.disabledStateShort') }}</span>
          </div>
        </div>
        <div v-if="!filteredGroups.length" class="pg-empty">{{ $t('AiPrompt.Empty.NoMatch') }}</div>
      </div>

      <!-- 右侧编辑器 -->
      <div class="pg-editor">
        <template v-if="current">
          <div class="pg-row">
            <label>{{ $t('common.groupName') }}<span class="pg-lang-pill">{{ editLangLabel }}</span></label>
            <input v-model="currentLangBlock.name" />
            <label class="pg-check"><input v-model="current.enabled" type="checkbox" /> {{ $t('common.enabled') }}</label>
            <label>{{ $t('common.sort') }}</label>
            <input v-model.number="current.sort" type="number" class="pg-input-xs" />
          </div>
          <div class="pg-row">
            <label>{{ $t('common.description') }}<span class="pg-lang-pill">{{ editLangLabel }}</span></label>
            <input v-model="currentLangBlock.description" :placeholder="$t('AiPrompt.Ph.Description')" />
          </div>
          <div class="pg-rule-box">
            <div class="pg-row">
              <label class="pg-hint">{{ $t('AiPrompt.Hint.MatchRules') }}<span class="pg-lang-pill">{{ editLangLabel }}</span></label>
              <button class="ai-btn ai-btn-sm" @click="addRule">{{ $t('AiPrompt.Action.AddRule') }}</button>
            </div>
            <div class="pg-hint pg-lang-note" v-if="!(currentLangBlock.matchRules || []).length">{{ $t('AiPrompt.Hint.NoRulesInLang') }}</div>
            <div v-for="(r, ri) in currentLangBlock.matchRules" :key="ri" class="pg-rule-row">
              <select v-model="r.type">
                <option value="keyword">{{ $t('AiPrompt.Match.VulnNameContains') }}</option>
                <option value="vulnIde">{{ $t('AiPrompt.Field.VulnTemplateId') }}</option>
                <option value="rank">{{ $t('VulnList.Field.VulnLevel') }}</option>
                <option value="audit">{{ $t('AiPrompt.Match.HasAuditPackage') }}</option>
                <option value="req">{{ $t('AiPrompt.Match.RequestContains') }}</option>
                <option value="resp">{{ $t('AiPrompt.Match.ResponseContains') }}</option>
                <option value="url">{{ $t('AiPrompt.Match.UrlContains') }}</option>
                <option value="any">{{ $t('AiPrompt.Match.Anywhere') }}</option>
                <option value="all">{{ $t('AiPrompt.Label.CondAll') }}</option>
                <option value="always">{{ $t('AiPrompt.Match.Always') }}</option>
              </select>
              <input v-if="r.type !== 'audit' && r.type !== 'always'" v-model="r.value"
                :placeholder="r.type === 'rank' ? '4/3/2/1' : r.type === 'vulnIde' ? 'vuln-…' : (r.type === 'all' ? $t('AiPrompt.Ph.RuleValue') : $t('AiPrompt.Ph.KeywordRule'))" />
              <span v-else class="pg-hint">{{ $t('AiChat.Label.ValueIgnored') }}</span>
              <button class="ai-btn ai-btn-sm" @click="removeRule(ri)">✕</button>
            </div>
          </div>
          <div class="pg-row pg-row-top">
            <label>{{ $t('AiPrompt.Field.Body') }}<span class="pg-lang-pill">{{ editLangLabel }}</span></label>
            <textarea v-model="currentLangBlock.content" rows="14"
              :placeholder="$t('AiPrompt.Ph.Body')"></textarea>
          </div>
        </template>
        <div v-else class="pg-empty">{{ $t('AiPrompt.Empty.PickOne') }}</div>
      </div>
    </div>
    <!-- 提示词组右键菜单（含「分享到云端」二级菜单 + 一键拉取 + 两组视图筛选） -->
    <div v-if="groupMenu.show" class="pg-ctx-mask" @click="closeGroupMenu()" @contextmenu.prevent="closeGroupMenu()"></div>
    <div v-if="groupMenu.show" class="pg-ctx-menu" :style="{ left: groupMenu.x + 'px', top: groupMenu.y + 'px' }" v-ctx-fit>
      <button class="pg-ctx-item" @click="toggleAllOnPage">{{ $t('AiPrompt.Action.SelectAllPage') }}</button>
      <button class="pg-ctx-item" :class="{ disabled: checkedKeys.length === 0 }" @click="clearChecked">{{ $t('AiPrompt.Action.ClearChecked') }}</button>
      <div class="pg-ctx-sep"></div>
      <div class="pg-ctx-sub">
        <button class="pg-ctx-item pg-ctx-sub-title">
          {{ $t('AiPrompt.Action.ShareToCloud') }} <span class="pg-ctx-arrow">›</span>
        </button>
        <div class="pg-ctx-submenu">
          <button class="pg-ctx-item" :class="{ disabled: checkedKeys.length === 0 }" @click="ctxSharePromptGroups(false)">
            {{ $t('AiPrompt.Action.ShareChecked', { n: checkedKeys.length }) }}
          </button>
          <div class="pg-ctx-sep"></div>
          <button class="pg-ctx-item" @click="ctxSharePromptGroups(true)">
            {{ $t('AiPrompt.Action.ShareAll') }}
          </button>
        </div>
      </div>
      <button class="pg-ctx-item" :disabled="pulling" @click="ctxPullPromptGroups">
        {{ pulling ? $t('AiPrompt.Action.Pulling') : $t('AiPrompt.Action.PullCloud') }}
      </button>
      <div class="pg-ctx-sep"></div>
      <!-- 来源筛选：三选一（互斥），与下面的多语言筛选**可叠加** -->
      <button class="pg-ctx-item" :class="{ 'pg-ctx-on': sourceFilter === 'all' }" @click="setSourceFilter('all')">
        {{ $t('AiPrompt.Action.ShowAll') }}
      </button>
      <button class="pg-ctx-item" :class="{ 'pg-ctx-on': sourceFilter === 'cloud' }" @click="setSourceFilter('cloud')">
        {{ $t('AiPrompt.Action.OnlyCloud') }}
      </button>
      <button class="pg-ctx-item" :class="{ 'pg-ctx-on': sourceFilter === 'local' }" @click="setSourceFilter('local')">
        {{ $t('AiPrompt.Action.OnlyLocal') }}
      </button>
      <div class="pg-ctx-sep"></div>
      <!-- 多语言筛选：三选一（互斥） -->
      <button class="pg-ctx-item" :class="{ 'pg-ctx-on': langFilter === 'all' }" @click="setLangFilter('all')">
        {{ $t('AiPrompt.Action.ShowAllLangs') }}
      </button>
      <button class="pg-ctx-item" :class="{ 'pg-ctx-on': langFilter === 'incomplete' }" @click="setLangFilter('incomplete')">
        {{ $t('AiPrompt.Action.OnlyIncomplete') }}
      </button>
      <button class="pg-ctx-item" :class="{ 'pg-ctx-on': langFilter === 'complete' }" @click="setLangFilter('complete')">
        {{ $t('AiPrompt.Action.HideIncomplete') }}
      </button>
    </div>

    <!-- 多语言未完成弹窗（控制器回报缺哪些语言的提示词） -->
    <div v-if="incomplete.show" class="pg-modal-mask" @click.self="incomplete.show = false">
      <div class="pg-modal">
        <div class="pg-modal-head">
          <h3>{{ $t('AiPrompt.Incomplete.Title') }}</h3>
          <button class="ai-btn ai-btn-sm" @click="incomplete.show = false">✕</button>
        </div>
        <div class="pg-modal-body">
          <p class="pg-modal-desc">{{ incomplete.message || $t('AiPrompt.Incomplete.Desc') }}</p>
          <p class="pg-modal-langs">
            {{ $t('AiPrompt.Incomplete.Langs') }}：
            <span v-for="l in incomplete.langs" :key="l" class="pg-lang-chip">{{ l }}</span>
          </p>
          <div class="pg-modal-table">
            <div class="pg-modal-row pg-modal-row-head">
              <span>{{ $t('AiPrompt.Incomplete.ColGroup') }}</span>
              <span>{{ $t('AiPrompt.Incomplete.ColMissing') }}</span>
            </div>
            <div v-for="it in incomplete.groups" :key="it.name" class="pg-modal-row">
              <span class="pg-modal-name">{{ it.name }}</span>
              <span>
                <span v-for="l in it.missingLangs" :key="l" class="pg-lang-chip pg-lang-miss">{{ l }}</span>
              </span>
            </div>
          </div>
        </div>
        <div class="pg-modal-foot">
          <button class="ai-btn ai-btn-primary" @click="incomplete.show = false">{{ $t('AiPrompt.Incomplete.Close') }}</button>
        </div>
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
import { fetchAiConfig, saveAiConfigPatch, getCachedAiConfig, tokenizeQuery, matchAllTokens,
  getCachedPromptGroupFlags, getCachedCloudOnlyPromptGroups, getCachedPromptGroupLangs } from './aiConfigBus'

// 整份 AiConfig 持有；保存时只把用户组列表写回 promptGroups（内置库由控制器代码级维护，yaml:"-" 不持久化）

const { t, locale } = useI18n()
const config = ref<any>(null)
// 用户组（可持久化，保存写盘 yaml ai.promptGroupsJson）
const userGroups = ref<any[]>([])
// 内置场景库（2026-09-05：随 GetAiAgentConfig 下发，只读源；编辑即物化为同名用户覆盖）
const builtinGroups = ref<any[]>([])
const current = ref<any>(null)
const search = ref('')
const saving = ref(false)

// ══ 多语言编辑（2026-09-28）══════════════════════════════════════════
// 数据约定与控制器 config.AiPromptGroup 同构：languages[语言码] = { name, description,
// matchRules, content }，平面 name/description/matchRules/content 是「基准语言
// （defaultLanguage，缺省 cn）文本」的运行时解析字段（保存时由 GUI 同步）。

// 语言下拉框选项：复用主进程「关于>软件语言」菜单的动态发现列表（同 SkillLibTab，见 3.383）
interface LangOption { code: string; label: string }
const MENU_LANG_ID = 'menu.language.'
const langOptions = ref<LangOption[]>([])
// 当前编辑语言：初始/跟随软件语言；只决定编辑视图读写哪个语言块，不改变软件界面语言
const editLang = ref(String(locale.value || 'cn'))
watch(locale, (v) => { editLang.value = String(v || 'cn') })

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

// normalizeGroup 单条组归一化（加载后调用）：保证 languages/defaultLanguage 存在；
// 旧版单语言数据（平面字符串/规则数组）迁入基准语言块——与控制器 NormalizeMultiLang 同语义
const normalizeGroup = (g: any): void => {
  if (!g || typeof g !== 'object') return
  if (typeof g.defaultLanguage !== 'string' || !g.defaultLanguage.trim()) g.defaultLanguage = 'cn'
  if (!g.languages || typeof g.languages !== 'object' || Array.isArray(g.languages)) g.languages = {}
  const dl = g.defaultLanguage
  const base = g.languages[dl]
  if (!base || typeof base !== 'object') {
    if (String(g.name || '') || String(g.description || '') || String(g.content || '') || (Array.isArray(g.matchRules) && g.matchRules.length)) {
      g.languages[dl] = {
        name: String(g.name || ''),
        description: String(g.description || ''),
        matchRules: Array.isArray(g.matchRules) ? g.matchRules.map((r: any) => ({ type: String(r?.type || ''), value: String(r?.value ?? '') })) : [],
        content: String(g.content || '')
      }
    }
  }
}

// finalizeGroup 保存前归一化（原地改，保持语言块对象引用不脱钩 v-model 绑定）：
// 空语言块剔除落盘；平面 name/description/matchRules/content 同步为基准语言文本
// （控制器 aiMatchPromptGroups/aiBuildPromptContent/同名遮蔽等旧消费路径按平面字段取值）
const finalizeGroup = (g: any): void => {
  if (!g || typeof g !== 'object') return
  if (typeof g.defaultLanguage !== 'string' || !g.defaultLanguage.trim()) g.defaultLanguage = 'cn'
  const dl = g.defaultLanguage
  if (!g.languages || typeof g.languages !== 'object' || Array.isArray(g.languages)) g.languages = {}
  for (const code of Object.keys(g.languages)) {
    const blk = g.languages[code]
    if (!blk || typeof blk !== 'object') { delete g.languages[code]; continue }
    blk.name = String(blk.name || '')
    blk.description = String(blk.description || '')
    blk.content = String(blk.content || '')
    if (!Array.isArray(blk.matchRules)) blk.matchRules = []
    blk.matchRules = blk.matchRules
      .filter((r: any) => r && typeof r === 'object' && String(r.type || '').trim())
      .map((r: any) => ({ type: String(r.type || '').trim(), value: String(r.value ?? '') }))
    if (!blk.name && !blk.description && !blk.content && !blk.matchRules.length) delete g.languages[code]
  }
  const base = g.languages[dl] || {}
  g.name = String(base.name || '')
  g.description = String(base.description || '')
  g.content = String(base.content || '')
  g.matchRules = Array.isArray(base.matchRules) ? base.matchRules.map((r: any) => ({ ...r })) : []
}

// groupField 按当前编辑语言取展示文本（字段级回退：editLang → defaultLanguage → 任一语言 → 平面字段），
// 与控制器 config.AiPromptGroup.LangText 同语义；列表名/描述用
const groupField = (g: any, field: 'name' | 'description' | 'content'): string => {
  if (!g || typeof g !== 'object') return ''
  const langs: string[] = []
  if (editLang.value) langs.push(editLang.value)
  const dl = typeof g.defaultLanguage === 'string' ? g.defaultLanguage : ''
  if (dl && !langs.includes(dl)) langs.push(dl)
  const codes = g.languages && typeof g.languages === 'object' && !Array.isArray(g.languages) ? Object.keys(g.languages).sort() : []
  for (const c of langs) {
    const blk = g.languages?.[c]
    const v = blk && typeof blk === 'object' ? blk[field] : ''
    if (typeof v === 'string' && v.trim()) return v
  }
  const flat = g[field]
  return typeof flat === 'string' ? flat : ''
}

// currentLangBlock 当前编辑语言的语言块（切到没写过的语言时建空块，保证 v-model 有绑定目标）。
// computed 内的建块是受控副作用：仅在「current 或 editLang 变化后首次访问且块缺失」时发生。
const currentLangBlock = computed<Record<string, any>>(() => {
  const empty = { name: '', description: '', matchRules: [] as any[], content: '' }
  const g = current.value
  if (!g || typeof g !== 'object') return empty
  if (!g.languages || typeof g.languages !== 'object' || Array.isArray(g.languages)) g.languages = {}
  if (!g.languages[editLang.value] || typeof g.languages[editLang.value] !== 'object') {
    g.languages[editLang.value] = { name: '', description: '', matchRules: [], content: '' }
  }
  return g.languages[editLang.value]
})

// langBlockRulesValue 取指定语言块的规则条数/内容（不回退）——「从上一语言复制」判断源是否有规则
const langBlockRules = (g: any, code: string): any[] => {
  const blk = g?.languages?.[code]
  return blk && typeof blk === 'object' && Array.isArray(blk.matchRules) ? blk.matchRules : []
}

// copyFromPrevLang 从上一语言复制：对组名/描述/规则/正文四项，当前语言为空的项
// 从语言列表中当前项**之前**的语言（由近及远）找第一个非空值填入——只填空字段，
// 不覆盖已写内容（防止误触丢稿）；规则按整块复制（块内任一条即视为"已写"）。
const copyFromPrevLang = (): void => {
  const g = current.value
  if (!g) return
  const idx = langOptions.value.findIndex(l => l.code === editLang.value)
  if (idx <= 0) {
    $alert.warning(t('AiPrompt.Alert.CopyNone'), t('AiPrompt.Action.CopyFromPrev'))
    return
  }
  const blk = currentLangBlock.value
  if (!blk) return
  let copied = 0
  // 标量字段：name/description/content
  for (const f of ['name', 'description', 'content'] as const) {
    if (String(blk[f] || '').trim()) continue
    for (let i = idx - 1; i >= 0; i--) {
      const code = langOptions.value[i].code
      const srcBlk = g.languages?.[code]
      const v = srcBlk && typeof srcBlk === 'object' ? srcBlk[f] : ''
      if (typeof v === 'string' && v.trim()) { blk[f] = v; copied++; break }
    }
  }
  // 规则块：当前语言无规则时整块复制上一语言的规则（deep copy，防两语言块共享数组）
  if (!Array.isArray(blk.matchRules) || !blk.matchRules.length) {
    for (let i = idx - 1; i >= 0; i--) {
      const rules = langBlockRules(g, langOptions.value[i].code)
      if (rules.length) { blk.matchRules = rules.map((r: any) => ({ ...r })); copied++; break }
    }
  }
  if (copied > 0) $alert.success(t('AiPrompt.Alert.Copied', { count: copied }))
  else $alert.warning(t('AiPrompt.Alert.CopyNone'), t('AiPrompt.Action.CopyFromPrev'))
}

const builtinNames = computed(() => new Set(builtinGroups.value.map((g: any) => g.name)))

// 全量展示列表：用户组（含覆盖内置的同名组）+ 未被覆盖的内置组（标记 __builtin）。
// 覆盖判断沿用**基准语言组名**（平面 name，归一化后=defaultLanguage 名）——与控制器
// aiMatchPromptGroups 的同名遮蔽口径一致；内置组基准语言为 cn。
const allGroups = computed(() => {
  const merged = [...userGroups.value]
  const userNames = new Set(userGroups.value.map((g: any) => g.name))
  for (const b of builtinGroups.value) {
    if (!userNames.has(b.name)) merged.push({ ...b, __builtin: true })
  }
  return merged
})

// ══ 云端来源 / 多语言完整性（2026-10-11，与技能库同构）══════════════════
// 三份数据都由控制器**回包结果层**（GetAiAgentConfigResult）下发，**不属于 AiConfig**：
// AiConfig 是双向载荷（GUI 保存时整份回传并落盘、再广播 AiAgent），
// 只读标记一旦混进去就会被写进 yaml ⇒ 它们走 aiConfigBus 的独立缓存。
//
// ★★ 这一段（含下面的 flagOf/isCloudOnly/missingLangsOf 与两组筛选 ref）**必须声明在
//    displayGroups / filteredGroups 之前**：`watch(totalPages, …)` 在 setup 期会**立即跑一遍
//    getter**（watch 要先取 oldValue），链路 totalPages → filteredGroups → sourceFilter 一旦撞上
//    "声明在后面"的 const ⇒ TDZ 崩溃：
//    `Uncaught ReferenceError: Cannot access 'sourceFilter' before initialization`
//    （2026-10-12 实测；同类写法在 SkillLibTab.vue 里顺序是对的，可直接对照）
const promptGroupFlags = ref<Record<string, { Cloud?: boolean; CloudSame?: boolean; MissingLangs?: string[] }>>({})
const cloudOnlyGroups = ref<any[]>([]) // 云端归档有、本地（用户组 ∪ 内置库）还没有（虚拟主键 Key="cloud:<组名>"）
const promptGroupLangs = ref<string[]>([]) // 本机要求覆盖的语言码（多语言完整性检测口径）

function syncPromptMeta(): void {
  promptGroupFlags.value = getCachedPromptGroupFlags() || {}
  cloudOnlyGroups.value = getCachedCloudOnlyPromptGroups() || []
  promptGroupLangs.value = getCachedPromptGroupLangs() || []
}

// flagOf 本地提示词组的只读标记（按组名索引）。★ 未同步过云端时控制器不下发任何标记，
// 这里取到空对象 ⇒ 一律显示「本地」（宁可少标，不误报"云端没有"）。
const flagOf = (g: any): { Cloud?: boolean; CloudSame?: boolean; MissingLangs?: string[] } =>
  promptGroupFlags.value[String(g?.name || '')] || {}

// isCloudOnly 云端独有行：本地 ai.promptGroupsJson 里**没有实体**（一键拉取才会并入）
const isCloudOnly = (g: any): boolean => g?.CloudOnly === true

const missingLangsOf = (g: any): string[] => {
  const m = flagOf(g).MissingLangs
  return Array.isArray(m) ? m : []
}

// 右键里的两组视图筛选（各自三选一、互斥；两组之间**可叠加**）
const sourceFilter = ref<'all' | 'cloud' | 'local'>('all')
const langFilter = ref<'all' | 'incomplete' | 'complete'>('all')
// ★ 切换筛选必须先关菜单：菜单是浮层，不关会盖住列表让用户以为"点了没反应"
function setSourceFilter(v: 'all' | 'cloud' | 'local'): void { sourceFilter.value = v; closeGroupMenu() }
function setLangFilter(v: 'all' | 'incomplete' | 'complete'): void { langFilter.value = v; closeGroupMenu() }

// displayGroups 展示列表 = 本地（用户组 ∪ 内置库）∪ 云端归档独有（2026-10-11）
// 云端独有行由控制器造虚拟主键 Key="cloud:<组名>"，本地组没有 Key ⇒ 两者同名不同源也能区分。
const displayGroups = computed<any[]>(() => [...allGroups.value, ...cloudOnlyGroups.value])

// 分词搜索：全部语言的名称/描述/正文 + 平面字段命中所有分词才显示
// （用户可能用任一语言的关键词搜提示词组）
const groupSearchText = (g: any): string => {
  const parts: string[] = [g.name, g.description, g.content]
  const langs = g.languages && typeof g.languages === 'object' && !Array.isArray(g.languages) ? g.languages : {}
  for (const blk of Object.values(langs)) {
    if (!blk || typeof blk !== 'object') continue
    parts.push((blk as any).name, (blk as any).description, (blk as any).content)
  }
  return parts.filter(x => typeof x === 'string').join(' ')
}
const tokens = computed(() => tokenizeQuery(search.value))
const filteredGroups = computed(() => {
  const src = sourceFilter.value
  const lf = langFilter.value
  let list = displayGroups.value
  // 「仅显示云端配置」= 只留云端独有行（本地还没有的）；「仅显示本地配置」= 云端没有的
  if (src === 'cloud') list = list.filter(g => isCloudOnly(g))
  else if (src === 'local') list = list.filter(g => !isCloudOnly(g) && flagOf(g).Cloud !== true)
  // 「仅显示多语言配置未完成」/「不显示多语言配置未完成」
  if (lf === 'incomplete') list = list.filter(g => missingLangsOf(g).length > 0)
  else if (lf === 'complete') list = list.filter(g => missingLangsOf(g).length === 0)
  if (!tokens.value.length) return list
  return list.filter(g => matchAllTokens(groupSearchText(g), tokens.value))
})

// 分页（2026-09-05：内置库 600+ 组全量展示，列表分页显示，避免一次性渲染数千 DOM）
const page = ref(1)
const pageSize = 50
const totalPages = computed(() => Math.max(1, Math.ceil(filteredGroups.value.length / pageSize)))
const pagedGroups = computed(() => {
  const start = (page.value - 1) * pageSize
  return filteredGroups.value.slice(start, start + pageSize)
})
// 搜索词变化时回到第一页；页码越界时收敛
watch(tokens, () => { page.value = 1 })
watch(totalPages, (n) => { if (page.value > n) page.value = n })

// 类型徽标：内置（纯内置源）/ 覆盖内置（用户组遮蔽了内置同名组）/ 用户（自建）
const typeBadgeText = (g: any): string => {
  if (g.__builtin) return t('CaAudit.Label.Builtin')
  if (builtinNames.value.has(g.name)) return t('AiPrompt.Label.Override')
  return t('AiSkill.Label.User')
}
const typeBadgeClass = (g: any): string => {
  if (g.__builtin) return 'lib'
  if (builtinNames.value.has(g.name)) return 'ovr'
  return 'usr'
}

// 列表 key：云端独有行走**虚拟主键**，本地组没有 Id 退化到组名（组名天然唯一，是云端去重键）
const keyOf = (g: any): string => g?.Key || g.Id || g.name || String(displayGroups.value.indexOf(g))

// 选中组；内置组被选中即物化为同名用户覆盖（之后编辑/保存都落在用户列表，匹配时优先生效）。
// 多语言：物化必须**深拷贝** languages 与 matchRules——浅拷贝会让用户编辑直接写进内置只读源
// 的对象（污染缓存，且"覆盖组"与"内置组"共享语言块产生幽灵联动）。
// ══ 勾选（分享用；键 = 组名，与云端去重键一致，见 CLAUDE.md 3.465）════
const checkedKeys = ref<string[]>([])
const isChecked = (g: any): boolean => checkedKeys.value.includes(String(g?.name || ''))
const toggleChecked = (g: any): void => {
  if (isCloudOnly(g)) return // 云端独有行不在本地，勾上只会给分享送一个云端组名（分享源是本地集合）
  const k = String(g?.name || '')
  if (!k) return
  const next = new Set(checkedKeys.value)
  if (next.has(k)) next.delete(k); else next.add(k)
  checkedKeys.value = Array.from(next)
}

// 云端来源 / 多语言完整性 + flagOf/isCloudOnly/missingLangsOf + 两组筛选 ref
// ⇒ 已上移到 displayGroups/filteredGroups **之前**（TDZ 见上方 ★★ 说明），此处不再重复定义。

// 来源胶囊（2026-10-11）：本地 / 本地+云端 / 云端
// ★ 用户口径：两边都有时显示**一枚**「本地+云端」胶囊，不是两枚分立胶囊；
//   内容是否一致只用**颜色 + 悬浮提示**区分（不另造第四种文案）。
interface SrcBadge { text: string; cls: string; title: string }
function sourceBadge(g: any): SrcBadge {
  if (isCloudOnly(g)) {
    return { text: t('AiPrompt.Source.CloudOnly'), cls: 'pg-src-cloud', title: t('AiPrompt.Source.CloudOnlyTip') }
  }
  const f = flagOf(g)
  if (f.Cloud === true) {
    return {
      text: t('AiPrompt.Source.Both'),
      cls: f.CloudSame === true ? 'pg-src-both' : 'pg-src-both-diff',
      title: f.CloudSame === true ? t('AiPrompt.Source.BothSameTip') : t('AiPrompt.Source.BothDiffTip'),
    }
  }
  return { text: t('AiPrompt.Source.Local'), cls: 'pg-src-local', title: t('AiPrompt.Source.LocalTip') }
}

// 两组视图筛选 ref（sourceFilter / langFilter）与 setter 已上移到 filteredGroups **之前**
// （TDZ 见上方 ★★ 说明），此处不再重复定义。

// ══ 一键拉取云端配置（2026-10-11）══════════════════════════════════════
// 控制器侧必须 force 同步（定时同步是"哈希一致就跳过"，沿用会让"点了没反应"且不报错）。
const pulling = ref<boolean>(false)
let pullTimer: number | null = null

function clearActionTimers(): void {
  if (pullTimer !== null) { window.clearTimeout(pullTimer); pullTimer = null }
}

// sendAction 发一条无参指令；拿不到 TcpSend 绑定时返回 false（由调用方提示）
function sendAction(command: string): boolean {
  if (!window.api?.TcpSend) {
    $alert.error(t('AiPrompt.Action.PullCloud'), t('AiPrompt.Alert.NoApi'))
    return false
  }
  const payload = { CommandA: command, Data: {} }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
  return true
}

// armTimeout 30 秒兜底：回包丢了也要把按钮解冻（否则标记永久挂着，用户以为还在跑）
function armTimeout(): void {
  if (pullTimer !== null) window.clearTimeout(pullTimer)
  pullTimer = window.setTimeout(() => {
    pulling.value = false
    pullTimer = null
    $alert.error(t('AiPrompt.Action.PullCloud'), t('AiPrompt.Alert.PullFailed'))
  }, 30000)
}

function ctxPullPromptGroups(): void {
  closeGroupMenu()
  if (pulling.value) { // 在途早退：按钮 :disabled 只挡得住菜单这一条路径
    $alert.warning(t('AiPrompt.Action.PullCloud'), t('AiPrompt.Alert.PullBusy'))
    return
  }
  if (!sendAction('PullCloudPromptGroups')) return
  pulling.value = true
  armTimeout()
  $alert.info(t('AiPrompt.Action.PullCloud'), t('AiPrompt.Alert.Pulling'))
}

// reloadGroups 拉取后重拉配置并同步只读标记（列表会多出/变色）
function reloadGroups(): void {
  fetchAiConfig((cfg) => {
    applyConfig(cfg || {})
    syncPromptMeta()
  })
}

function handlePullResult(d: any): void {
  if (pullTimer !== null) { window.clearTimeout(pullTimer); pullTimer = null }
  pulling.value = false
  const res = d || {}
  if (!res.success) {
    $alert.error(t('AiPrompt.Action.PullCloud'), String(res.error || res.message || t('AiPrompt.Alert.PullFailed')))
    return
  }
  const added = Number(res.added || 0)
  const total = Number(res.total || 0)
  if (added > 0) $alert.success(t('AiPrompt.Action.PullCloud'), t('AiPrompt.Alert.PullDone', { n: added, total }))
  else $alert.info(t('AiPrompt.Action.PullCloud'), t('AiPrompt.Alert.PullNoChange', { total }))
  reloadGroups()
}

// ══ 右键菜单 ══════════════════════════════════════════════════
const groupMenu = ref<{ show: boolean; x: number; y: number }>({ show: false, x: 0, y: 0 })
function openGroupMenu(e: MouseEvent, g: any): void {
  selectGroup(g)
  const mw = 320
  // 菜单项从 4 项扩到 10 项（拉取 + 两组筛选各三选一），高度不跟着涨会被窗口下沿截断
  const mh = 430
  groupMenu.value = {
    show: true,
    x: Math.min(e.clientX, window.innerWidth - mw - 8),
    y: Math.min(e.clientY, window.innerHeight - mh - 8),
  }
}
function closeGroupMenu(): void { groupMenu.value.show = false }
const clearChecked = (): void => { checkedKeys.value = []; closeGroupMenu() }
const toggleAllOnPage = (): void => {
  // ★ 剔除云端独有行：它们不在本地，勾上只会在分享时送出一个云端组名
  const names = pagedGroups.value.filter((g: any) => !isCloudOnly(g)).map((g: any) => String(g?.name || '')).filter(Boolean)
  const allOn = names.length > 0 && names.every(n => checkedKeys.value.includes(n))
  const next = new Set(checkedKeys.value)
  if (allOn) names.forEach(n => next.delete(n))
  else names.forEach(n => next.add(n))
  checkedKeys.value = Array.from(next)
  closeGroupMenu()
}

// ══ 分享到云端 ═══════════════════════════════════════════════
// 控制器侧会先做**多语言完整性检测**（用本机界面语言集合逐一检查所选提示词组的每个语言块正文），
// 未完成时拒绝分享并回报 (组名 → 缺失语言) 明细，由下面的弹窗列出。
// 完成后按组名与云端自动去重；登录态由控制器持有，needLogin 时唤起用户中心并在登录后自动重试。
const pendingPromptShare = ref<{ names: string[]; all: boolean } | null>(null)
const incomplete = ref<{ show: boolean; langs: string[]; groups: Array<{ name: string; missingLangs: string[] }>; message: string }>({
  show: false, langs: [], groups: [], message: '',
})

function doSharePromptGroups(names: string[], all: boolean): void {
  const payload = { CommandA: 'SharePromptGroupsToCloud', Data: { Names: names, All: all } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}
function ctxSharePromptGroups(all: boolean): void {
  const names = all ? [] : checkedKeys.value.slice()
  closeGroupMenu()
  if (!all && names.length === 0) {
    $alert.warning(t('AiPrompt.Action.ShareToCloud'), t('AiPrompt.Alert.SelectToShare'))
    return
  }
  pendingPromptShare.value = { names, all }
  doSharePromptGroups(names, all)
  $alert.info(t('AiPrompt.Action.ShareToCloud'), t('AiPrompt.Alert.Submitting'), 3000)
}
function handleSharePromptGroupResult(d: any): void {
  const title = t('AiPrompt.Action.ShareToCloud')
  const res = d || {}
  if (res.incomplete) {
    // 多语言未完成：列出「哪些提示词组的哪些语言未配置」（补齐后再分享）
    incomplete.value = {
      show: true,
      langs: Array.isArray(res.langs) ? res.langs : [],
      groups: Array.isArray(res.groups) ? res.groups : [],
      message: String(res.message || ''),
    }
    return
  }
  if (res.needLogin) {
    eventBus.emit('open-user-center')
    $alert.warning(title, t('AiPrompt.Alert.LoginRequired'))
    return
  }
  if (res.success) {
    pendingPromptShare.value = null
    if (res.duplicated || (res.submitted || 0) === 0) {
      $alert.info(title, t('AiPrompt.Alert.AllDuplicated', { n: res.skipped || 0 }), 5000)
    } else {
      $alert.success(title, t('AiPrompt.Alert.Submitted', { n: res.submitted || 0, skip: res.skipped || 0 }), 5000)
    }
    return
  }
  const detail = (res.errors || []).length ? String.fromCharCode(10) + (res.errors || []).slice(0, 5).join(String.fromCharCode(10)) : ''
  $alert.error(title, (res.message || res.error || t('AiPrompt.Alert.ShareFailed')) + detail, 6000)
}
function onPromptShareUserCenterLoggedIn(): void {
  const pending = pendingPromptShare.value
  if (!pending) return
  doSharePromptGroups(pending.names, pending.all)
}

const selectGroup = (g: any): void => {
  // ★ 云端独有行没有本地实体：编辑器的 v-model 会直接写这个对象，而它并不在落盘集合里
  //   ⇒ 改了也存不下去。故只允许选中本地组（与「一键拉取云端配置」互为补充）。
  if (isCloudOnly(g)) return
  if (g.__builtin) {
    const override = { ...g }
    delete override.__builtin
    if (g.languages && typeof g.languages === 'object') {
      const langs: Record<string, any> = {}
      for (const [code, blk] of Object.entries(g.languages)) {
        const b = blk as any
        langs[code] = {
          name: String(b.name || ''),
          description: String(b.description || ''),
          matchRules: Array.isArray(b.matchRules) ? b.matchRules.map((r: any) => ({ ...r })) : [],
          content: String(b.content || '')
        }
      }
      override.languages = langs
    }
    if (Array.isArray(g.matchRules)) {
      override.matchRules = g.matchRules.map((r: any) => ({ ...r }))
    }
    userGroups.value.push(override)
    current.value = override
    return
  }
  current.value = g
}

let unsubscribeShare: (() => void) | null = null
// 一次性订阅的注销句柄集合（2026-10-11：新增拉取结果订阅）
const offs: Array<() => void> = []

// 勾选键失效清理：列表刷新/搜索换页后，把已不存在的组名从勾选里剔除
watch(allGroups, () => {
  const alive = new Set(allGroups.value.map((g: any) => String(g?.name || '')))
  const next = checkedKeys.value.filter(k => alive.has(k))
  if (next.length !== checkedKeys.value.length) checkedKeys.value = next
})

onUnmounted(() => {
  if (unsubscribeShare) unsubscribeShare()
  for (const off of offs) off()
  clearActionTimers() // 30 秒兜底定时器不解绑会在组件销毁后回调（改已卸载的 ref）
  eventBus.off('user-center-logged-in', onPromptShareUserCenterLoggedIn)
})

onMounted(() => {
  loadLangOptions()
  // 分享结果单独订阅且不回放历史（一次性事件，回放会重复弹旧结果）
  unsubscribeShare = tcpBus.on('prompt_group_share_result', (_c1: any, c2: any, _c3: any, _c4: any, _s: any, data: any) => {
    if (c2 !== 'SharePromptGroupsToCloudResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'SharePromptGroupsToCloudResult') return
    handleSharePromptGroupResult(body.Data)
  }, false)
  // 拉取结果同样**不回放历史**（一次性事件；回放会把旧结果当新结果再弹一次）
  offs.push(tcpBus.on('prompt_group_pull_result', (_c1: any, c2: any, _c3: any, _c4: any, _s: any, data: any) => {
    if (c2 !== 'PullCloudPromptGroupsResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'PullCloudPromptGroupsResult') return
    handlePullResult(body.Data)
  }, false))
  eventBus.on('user-center-logged-in', onPromptShareUserCenterLoggedIn)
  // 优先取本地缓存（AiAgentPanel 已通过 handleConfigResult 同步到缓存），避免首次拉取前的短暂空状态
  const cached = getCachedAiConfig()
  if (cached) {
    applyConfig(cached)
    syncPromptMeta() // 来源胶囊 / 多语言缺失 / 「仅云端」行（只读标记，来自回包结果层）
    return
  }
  // 缓存为空：走网络拉取
  fetchAiConfig((cfg) => {
    applyConfig(cfg || {})
    syncPromptMeta()
  })
})

const applyConfig = (cfg: any): void => {
  config.value = cfg
  userGroups.value = Array.isArray(cfg.promptGroups) ? cfg.promptGroups : []
  builtinGroups.value = Array.isArray(cfg.builtinPromptGroups) ? cfg.builtinPromptGroups : []
  // 多语言归一化（内置库控制器已归一化，这里对用户组兜底：旧数据迁入基准语言块）
  userGroups.value.forEach(normalizeGroup)
  if (allGroups.value.length) current.value = allGroups.value[0]
}

const addGroup = (): void => {
  // 新组以当前编辑语言为基准语言建块（语言块的唯一事实源），平面字段同步同值
  const dl = editLang.value || 'cn'
  const blk = { name: t('AiPrompt.Action.New'), description: '', matchRules: [] as any[], content: '' }
  const g: any = {
    name: blk.name, description: '', enabled: true, sort: 10,
    matchRules: [], content: '',
    defaultLanguage: dl, languages: { [dl]: { ...blk, matchRules: [] } }
  }
  userGroups.value.push(g)
  current.value = g
}

const addRule = (): void => {
  if (!current.value) return
  // 规则加进**当前编辑语言**的规则副本（匹配时全语言并集生效）
  if (!Array.isArray(currentLangBlock.value.matchRules)) currentLangBlock.value.matchRules = []
  currentLangBlock.value.matchRules.push({ type: 'keyword', value: '' })
}

// idx 为 v-for 索引（vue-tsc 推断 string | number，splice 运行时只接受数值索引）
const removeRule = (idx: number | string): void => {
  if (!current.value) return
  currentLangBlock.value.matchRules?.splice(Number(idx), 1)
}

const save = (): void => {
  if (!config.value) return
  // 保存前归一化：剔除空语言块 + 平面字段同步基准语言文本（原地改，编辑绑定不脱钩）
  userGroups.value.forEach(finalizeGroup)
  config.value.promptGroups = userGroups.value
  saving.value = true
  // 2026-09-23：改用**按字段增量**保存（只写 ai.promptGroupsJson）。
  // 此前走整份 saveAiConfig(config.value)：config.value 是挂载时（或上次保存回执里）拿到的快照，
  // 一旦用户先在「设置」页改了别的字段，这次整份写回就会把那些改动**静默回滚**
  // ——这正是"设置里改的值重启后又变回去"的根因之一（详见 aiConfigBus.saveAiConfigPatch）。
  saveAiConfigPatch({ promptGroupsJson: userGroups.value }, (ok, msg, latest) => {
    saving.value = false
    if (ok) {
      $alert.success(t('common.saved'), msg || t('AiPrompt.Alert.Updated'))
      if (latest) applyConfig(latest)
    } else {
      $alert.error(t('common.saveFailed'), msg || t('common.unknownError'))
    }
  })
}
</script>

<style scoped>
.pg-tab { display: flex; flex-direction: column; height: 100%; background: #fff; }
.pg-lib-banner {
  display: flex; align-items: flex-start; gap: 6px;
  padding: 6px 14px; font-size: 11px; line-height: 1.6;
  color: #475569; background: #eef4ff; border-bottom: 1px solid #dbe7ff;
}
.pg-lib-banner svg { flex-shrink: 0; margin-top: 2px; color: #4a80f0; }
/* 分页条（2026-09-05：内置库 600+ 组，列表分页显示） */
.pg-pager {
  display: flex; align-items: center; gap: 6px;
  padding: 6px 14px; border-bottom: 1px solid #e2e8f0; background: #f8fafc;
}
.pg-page-info { flex: 1; text-align: center; font-size: 11px; color: #64748b; }
.pg-toolbar {
  display: flex; align-items: center; gap: 8px; padding: 8px 14px;
  border-bottom: 1px solid #e2e8f0; background: #f8fafc;
}
.pg-search-box {
  display: flex; align-items: center; gap: 6px; flex: 1; max-width: 420px;
  background: #fff; border: 1px solid #e2e8f0; border-radius: 4px; padding: 4px 8px; color: #64748b;
}
.pg-search { flex: 1; border: none; outline: none; font-size: 12px; color: #1e293b; background: transparent; }
.pg-count { font-size: 11px; color: #64748b; }
.pg-body { flex: 1; display: grid; grid-template-columns: 300px 1fr; overflow: hidden; }
.pg-list { border-right: 1px solid #e2e8f0; overflow-y: auto; }
/* 自定义滚动条：细长深色，hover 变亮 */
.pg-list::-webkit-scrollbar { width: 5px; }
.pg-list::-webkit-scrollbar-track { background: #f1f5f9; }
.pg-list::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 4px; }
.pg-list::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.pg-item { padding: 8px 12px; border-bottom: 1px solid #f1f5f9; cursor: pointer; }
.pg-item:hover { background: #f8fafc; }
.pg-item.active { background: #4a80f02a; border-left: 3px solid #4a80f0; }
.pg-item.disabled { opacity: 0.55; }
.pg-item-head { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
.pg-item-name { font-size: 12px; font-weight: 600; color: #1e293b; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pg-item-badge { font-size: 10px; padding: 1px 6px; border-radius: 8px; flex-shrink: 0; }
.pg-item-badge.on { background: #dcfce7; color: #15803d; }
.pg-item-badge.off { background: #e2e8f0; color: #64748b; }
/* 2026-09-05：组类型徽标——内置（代码级只读源）/ 覆盖内置（用户编辑落盘生效）/ 用户（自建） */
.pg-item-badge.lib { background: #e0e7ff; color: #4338ca; }
.pg-item-badge.ovr { background: #fef3c7; color: #b45309; }
.pg-item-badge.usr { background: #dcfce7; color: #15803d; }
.pg-item-off { color: #dc2626; font-size: 10px; }
.pg-item-desc { font-size: 11px; color: #475569; margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pg-item-meta { display: flex; gap: 10px; font-size: 10px; color: #94a3b8; margin-top: 2px; }
.pg-empty { padding: 40px 20px; text-align: center; color: #64748b; font-size: 12px; }
.pg-editor { display: flex; flex-direction: column; overflow: hidden; padding: 12px 16px; }
.pg-editor > .pg-row { flex-shrink: 0; }
.pg-row { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; font-size: 12px; }
.pg-row label { min-width: 80px; color: #64748b; flex-shrink: 0; }
.pg-row label.pg-check { display: inline-flex; align-items: center; gap: 4px; min-width: 0; color: #1e293b; }
.pg-row input, .pg-row select {
  flex: 1; background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 4px 8px; border-radius: 3px; font-size: 12px; min-width: 0;
}
.pg-row input:focus, .pg-row select:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.pg-input-xs { flex: 0 0 70px !important; width: 70px; }
.pg-row-top { align-items: flex-start; }
.pg-row-top label { margin-top: 4px; }
.pg-row textarea {
  flex: 1; background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0;
  padding: 6px 8px; border-radius: 3px; font-size: 12px; font-family: inherit;
  line-height: 1.6; resize: none; min-height: 400px;
  width: 100%; box-sizing: border-box;
}
/* 提示词正文容器铺满：占满 editor 剩余空间 */
.pg-row-top { align-items: stretch !important; flex: 1; display: flex; flex-direction: column; }
.pg-row-top > label { margin-top: 4px; flex-shrink: 0; }
.pg-row textarea:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.pg-rule-box { border: 1px dashed #e2e8f0; border-radius: 4px; padding: 6px 8px; margin-bottom: 8px; }
.pg-rule-row { display: flex; align-items: center; gap: 6px; margin-bottom: 4px; font-size: 12px; }
.pg-rule-row select { background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0; padding: 3px 6px; border-radius: 3px; font-size: 12px; }
.pg-rule-row input { flex: 1; background: #f8fafc; color: #1e293b; border: 1px solid #e2e8f0; padding: 3px 6px; border-radius: 3px; font-size: 12px; }
/* ── 多语言编辑（2026-09-28）：语言下拉框 + 当前语言胶囊 ── */
.pg-lang-select {
  background: #fff; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 3px 6px; border-radius: 4px; font-size: 11px; cursor: pointer;
}
.pg-lang-select:focus { outline: 1px solid #4a80f0; border-color: #4a80f0; }
.pg-lang-pill {
  display: inline-block; margin-left: 6px; padding: 0 8px;
  font-size: 10px; font-weight: 600; line-height: 16px; white-space: nowrap;
  border-radius: 999px; background: #e0e7ff; color: #3730a3; border: 1px solid #c7d2fe;
}
.pg-lang-note { margin-bottom: 6px; }
.pg-hint { font-size: 11px; color: #64748b; }
.ai-btn {
  background: #e2e8f0; color: #1e293b; border: 1px solid #cbd5e1;
  padding: 5px 12px; border-radius: 4px; cursor: pointer; font-size: 12px;
}
.ai-btn:hover { background: #cbd5e1; }
.ai-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.ai-btn-primary:disabled { background: #94a3b8; border-color: #94a3b8; cursor: not-allowed; }
.ai-btn-sm { padding: 3px 8px; font-size: 11px; }

/* ===== 勾选 / 右键菜单 / 多语言未完成弹窗（2026-10-04 新增） ===== */
.pg-item.checked { background: #eef2ff; }
.pg-check { width: 13px; height: 13px; margin-right: 6px; flex-shrink: 0; cursor: pointer; accent-color: #2563eb; }
.pg-ctx-mask { position: fixed; inset: 0; z-index: 9998; }
.pg-ctx-menu {
  position: fixed; z-index: 9999; min-width: 220px; padding: 4px 0;
  background: #fff; border: 1px solid #dee2e6; border-radius: 6px;
  box-shadow: 0 4px 12px rgba(0,0,0,.15);
}
.pg-ctx-item {
  display: block; width: 100%; text-align: left; padding: 7px 14px;
  font-size: 13px; color: #495057; background: none; border: none; cursor: pointer;
}
.pg-ctx-item:hover { background: #f8f9fa; }
.pg-ctx-item.disabled { opacity: .45; cursor: not-allowed; }
.pg-ctx-item:disabled { opacity: .45; cursor: not-allowed; }
/* 当前生效的筛选项（2026-10-11） */
.pg-ctx-item.pg-ctx-on { background: #e7f1ff; color: #1a73e8; font-weight: 600; }
.pg-ctx-sep { height: 1px; background: #e9ecef; margin: 4px 0; }
/* ── 来源胶囊（2026-10-11）：本地 / 本地+云端 / 云端 ── */
.pg-src-badge {
  font-size: 10px; padding: 1px 6px; border-radius: 8px; flex-shrink: 0;
  white-space: nowrap; border: 1px solid transparent;
}
/* 配色与技能库来源胶囊（SkillLibTab）逐字一致：同一个语义在两个列表上必须同色 */
.pg-src-local { background: #f0ebfd; color: #6b46c1; border-color: #ddd0fb; }
.pg-src-both { background: #e7f1ff; color: #1a73e8; border-color: #c6dafc; }
/* 两边都有但内容有差异：琥珀色提示"云端版本与本地不同" */
.pg-src-both-diff { background: #fff8e1; color: #a16207; border-color: #f4d98a; }
.pg-src-cloud { background: #e0f2fe; color: #0369a1; border-color: #bae6fd; }
/* 云端独有行：整行淡化 + 禁用态光标（不落本地，只能看/拉取） */
.pg-item.pg-item-cloudonly { opacity: .82; }
.pg-item.pg-item-cloudonly .pg-item-name { cursor: default; }
.pg-ctx-sub { position: relative; }
.pg-ctx-sub-title { display: flex; align-items: center; justify-content: space-between; }
.pg-ctx-arrow { color: #adb5bd; font-size: 15px; line-height: 1; }
.pg-ctx-submenu {
  display: none; position: absolute; left: 100%; top: -4px; min-width: 210px; padding: 4px 0;
  background: #fff; border: 1px solid #dee2e6; border-radius: 6px;
  box-shadow: 0 4px 12px rgba(0,0,0,.15); z-index: 10000;
}
.pg-ctx-sub:hover .pg-ctx-submenu { display: block; }
.pg-modal-mask {
  position: fixed; inset: 0; z-index: 10001; display: flex; align-items: center; justify-content: center;
  background: rgba(0,0,0,.35);
}
.pg-modal {
  width: 640px; max-width: 94vw; max-height: 86vh; display: flex; flex-direction: column;
  background: #fff; border-radius: 8px; box-shadow: 0 8px 28px rgba(0,0,0,.2);
}
.pg-modal-head {
  display: flex; align-items: center; justify-content: space-between;
  padding: 12px 16px; border-bottom: 1px solid #e9ecef;
}
.pg-modal-head h3 { font-size: 15px; color: #dc2626; }
.pg-modal-body { padding: 14px 16px; overflow: auto; }
.pg-modal-desc { font-size: 13px; color: #334155; margin-bottom: 8px; }
.pg-modal-langs { font-size: 12px; color: #64748b; margin-bottom: 10px; }
.pg-lang-chip {
  display: inline-block; margin: 0 4px 4px 0; padding: 1px 8px; border-radius: 9px;
  background: #e0e7ff; color: #3730a3; font-size: 11px; font-weight: 600;
}
.pg-lang-miss { background: #fee2e2; color: #b91c1c; }
.pg-modal-table { border: 1px solid #e2e8f0; border-radius: 6px; overflow: hidden; }
.pg-modal-row {
  display: grid; grid-template-columns: 1fr 1fr; gap: 8px; padding: 6px 10px;
  font-size: 12px; border-bottom: 1px solid #eef2f7;
}
.pg-modal-row:last-child { border-bottom: none; }
.pg-modal-row-head { background: #f1f5f9; color: #64748b; font-weight: 600; }
.pg-modal-name { color: #0f172a; font-weight: 600; word-break: break-all; }
.pg-modal-foot {
  display: flex; justify-content: flex-end; gap: 8px;
  padding: 10px 16px; border-top: 1px solid #e9ecef;
}
</style>
