<!-- CodeAuditPanel.vue - 代码审计规则库（全局面板，2026-08-30 企业版）
     挂载于左侧树「代码审计规则」（App.vue tab 6000）。规则全局共享，任务侧只决定是否启用粗筛。
     布局：顶部三页签（代码审计规则 / 误报规则列表 / 审计规则编辑，胶囊按钮风格对齐反连平台）。
     交互：
       · 规则列表首列为勾选框，勾选 ≥2 条后右键「将勾选规则设为关联」直接生效（无二次确认）；
       · 关联规则行点击展开成员面板（查看/跳转编辑其关联的各条规则）；
       · 右键支持：编辑 / 删除 / 新增误报规则（自动预选作用规则）/ 仅显示关联规则 / 显示全部规则；
       · 两个列表均支持分页（可配每页条数）+ 搜索过滤；
       · 误报规则「作用规则」为可搜索下拉（规则量大时按名称/IDE 过滤，右键新增时自动预选）。
     多语言（2026-09-27，CLAUDE.md 3.357）：规则编辑页签带「编辑语言」下拉（清单与「关于 → 软件语言」
       同源 = 主进程 i18nList，默认选中并跟随当前软件语言）。中文=基准语言（存 Name/Description/Solution
       默认列），其它语言编辑/保存进规则 I18n JSON（{name:{en:...},description:{...},solution:{...}}）；
       名称/描述/修复建议的字段标签带当前编辑语言徽标（始终显示，含基准语言「中文」——软件语言为
       其它语言的用户也能看出该字段填的是哪种语言的内容），未翻译字段界面回落显示中文。
     匹配能力：正则 / 多关键字（file|line × all|any）+ 路径过滤 glob + 排除模式多行；
     误报规则 contentHash 绑定文件名+关键字内容 SHA-256（改名/增删代码不影响识别）。
     通信：全部走 tcpBus，回调按 c2 过滤 + tcpBus.parseData 解包（控制器回包 = {CommandA,TaskIde,Data}）。 -->
<template>
  <div class="ca-panel">
    <!-- 顶部页签 -->
    <div class="ca-tabs">
      <button class="ca-tab" :class="{ active: activeTab === 'rules' }" @click="switchTab('rules')">
        {{ $t('CaAudit.Title') }}
      </button>
      <button class="ca-tab" :class="{ active: activeTab === 'suppress' }" @click="switchTab('suppress')">
        {{ $t('CaAudit.RuleType.FalsePositiveList') }}
      </button>
      <button class="ca-tab" :class="{ active: activeTab === 'editor' }" @click="openEditorFromTab()">
        {{ $t('CaAudit.EditTitle') }}
      </button>
    </div>

    <!-- ===== 页签一：规则列表 ===== -->
    <div v-show="activeTab === 'rules'" class="ca-body">
      <div class="ca-controls-row">
        <input v-model="filterText" class="ca-input ca-input-search" :placeholder="$t('CaAudit.Ph.SearchRules')" />
        <select v-model="filterLang" class="ca-select">
          <option value="">{{ $t('common.allLanguages') }}</option>
          <option v-for="l in langs" :key="l" :value="l">{{ langLabel(l) }}</option>
        </select>
        <select v-model.number="filterRisk" class="ca-select">
          <option :value="0">{{ $t('CaAudit.Filter.AllLevels') }}</option>
          <option :value="4">{{ $t('common.levelCritical') }}</option><option :value="3">{{ $t('common.levelHighFull') }}</option>
          <option :value="2">{{ $t('common.levelMediumFull') }}</option><option :value="1">{{ $t('common.levelLowFull') }}</option>
        </select>
        <span v-if="checkedIds.length > 0" class="ca-checked-hint">{{ $t('CaAudit.Label.CheckedCount', { n: checkedIds.length }) }}</span>
        <span class="ca-controls-spacer"></span>
        <button class="ca-btn ca-btn-primary" @click="openNew('pattern')">{{ $t('CaAudit.Action.NewPatternRule') }}</button>
        <button class="ca-btn" @click="loadRules()">{{ $t('common.refresh') }}</button>
      </div>
      <div class="ca-table-wrapper">
        <table class="ca-table">
          <thead>
            <tr>
              <th class="ca-th-checkbox"><input type="checkbox" :checked="isAllPageChecked" @change="toggleAllPage($event)" :title="$t('CaAudit.Action.SelectPage')" /></th>
              <th>{{ $t('common.name') }}</th><th>{{ $t('CaAudit.Col.Source') }}</th><th>{{ $t('common.type') }}</th><th>{{ $t('common.language') }}</th><th>{{ $t('common.level') }}</th><th>{{ $t('common.confidence') }}</th>
              <th>{{ $t('CaAudit.Field.MatchContent') }}</th><th>{{ $t('CaAudit.Filter.PathFilter') }}</th><th>{{ $t('CaAudit.Label.Builtin') }}</th><th>{{ $t('common.enabled') }}</th><th class="ca-th-actions">{{ $t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="r in pagedRules" :key="r.Id">
              <tr :class="{ 'ca-row-editing': editing && editing.Id === r.Id, 'ca-row-combine': r.RuleType === 'combine', 'ca-row-expanded': expandedCombineId === r.Id }"
                  :title="r.RuleType === 'combine' ? $t('CaAudit.Hint.ToggleMembers') : ''"
                  @click="onRowClick(r)"
                  @contextmenu.prevent="openRuleMenu($event, r)">
                <td class="ca-td-checkbox"><input type="checkbox" :value="r.Id" v-model="checkedIds" :disabled="r.CloudOnly === true" @click.stop /></td>
                <td class="ca-td-name" :title="r.RuleIde">
                  <span v-if="r.RuleType === 'combine'" class="ca-caret">{{ expandedCombineId === r.Id ? '▾' : '▸' }}</span>
                  {{ ruleDisplayName(r) }}
                </td>
                <!-- 来源：本地恒亮；云端存在时追加「云端」/「云端(有差异)」；仅云端行只亮「云端」 -->
                <td class="ca-td-source">
                  <span v-for="b in sourceBadges(r)" :key="b.cls" class="ca-src-badge" :class="b.cls" :title="b.title">{{ b.text }}</span>
                </td>
                <td>
                  <span v-if="r.RuleType === 'combine'" class="ca-badge ca-badge-combine">{{ $t('CaAudit.Label.Link') }}</span>
                  <span v-else class="ca-badge">{{ matchModeLabel(r.MatchMode) }}</span>
                  <span v-if="r.RuleType === 'combine' && combineMembers(r).length === 0" class="ca-badge ca-badge-warn" :title="$t('CaAudit.Hint.MembersMissing')">{{ $t('CaAudit.Label.MembersMissing') }}</span>
                </td>
                <td>{{ r.Language ? langLabel(r.Language) : $t('CaResult.Lang.General') }}</td>
                <td><span class="ca-badge" :class="'ca-lv-' + r.RiskLevel">{{ levelText(r.RiskLevel) }}</span></td>
                <td><span class="ca-badge" :class="r.Confidence >= 80 ? 'ca-badge-conf-hi' : (r.Confidence >= 60 ? 'ca-badge-conf-mid' : 'ca-badge-conf-low')">{{ r.Confidence || 50 }}</span></td>
                <td class="ca-td-pattern" :title="ruleMatchDetail(r)">{{ ruleMatchDetail(r) }}</td>
                <td class="ca-td-path">{{ r.PathInclude || r.PathExclude ? (r.PathInclude || '∅') + (r.PathExclude ? ' ↯' : '') : '-' }}</td>
                <td>{{ r.Builtin ? '✓' : '' }}</td>
                <td><input type="checkbox" :checked="r.Enabled" :disabled="r.CloudOnly === true" @change="toggleRuleEnabled(r)" @click.stop /></td>
                <td class="ca-td-actions">
                  <button class="ca-btn-link" v-if="!r.CloudOnly" @click.stop="editRule(r)">{{ $t('common.edit') }}</button>
                  <button class="ca-btn-link" v-if="r.Builtin" @click.stop="copyBuiltin(r)">{{ $t('common.copy') }}</button>
                  <button class="ca-btn-link ca-btn-danger" v-if="!r.Builtin && !r.CloudOnly" @click.stop="delRule(r)">{{ $t('common.delete') }}</button>
                  <!-- 仅云端行：本地没有可编辑的实体，只能一键拉取到本地 -->
                  <button class="ca-btn-link" v-if="r.CloudOnly" :title="$t('CaAudit.Hint.CloudOnlyTip')" @click.stop="ctxPullCaRules()">{{ $t('CaAudit.Action.PullThis') }}</button>
                </td>
              </tr>
              <!-- 关联规则展开面板：查看其关联的各条规则 -->
              <tr v-if="r.RuleType === 'combine' && expandedCombineId === r.Id" class="ca-expand-row">
                <td></td>
                <td colspan="10" class="ca-expand-cell">
                  <div class="ca-expand-panel">
                    <div class="ca-expand-title">{{ $t('CaAudit.Label.LinkedMembers', { n: parseRelated(r.RelatedRules).length }) }}</div>
                    <table class="ca-table ca-expand-table">
                      <thead><tr><th>{{ $t('common.name') }}</th><th>{{ $t('common.language') }}</th><th>{{ $t('common.level') }}</th><th>{{ $t('CaAudit.Field.MatchContent') }}</th><th>{{ $t('common.actions') }}</th></tr></thead>
                      <tbody>
                        <tr v-for="m in combineMembers(r)" :key="m.Id">
                          <td class="ca-td-name">{{ ruleDisplayName(m) }}</td>
                          <td>{{ m.Language ? langLabel(m.Language) : $t('CaResult.Lang.General') }}</td>
                          <td><span class="ca-badge" :class="'ca-lv-' + m.RiskLevel">{{ levelText(m.RiskLevel) }}</span></td>
                          <td class="ca-td-pattern">{{ ruleMatchDetail(m) }}</td>
                          <td class="ca-td-actions">
                            <button class="ca-btn-link" @click.stop="editRule(m)">{{ $t('common.edit') }}</button>
                            <button class="ca-btn-link ca-btn-danger" @click.stop="unlinkMember(r, m)">{{ $t('CaAudit.Action.RemoveLink') }}</button>
                          </td>
                        </tr>
                        <tr v-if="combineMembers(r).length === 0">
                          <td colspan="5" class="ca-empty-cell">
                            {{ $t('CaAudit.Empty.MembersGone', { ids: parseRelated(r.RelatedRules).join(', ') || $t('CaAudit.Label.EmptyParen') }) }}
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="pagedRules.length === 0">
              <td colspan="12" class="ca-empty-cell">{{ $t('CaAudit.Empty.NoRules') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <!-- 分页 -->
      <div class="ca-pager">
        <span class="ca-pager-info">{{ $t('CaAudit.Page.TotalItems', { n: filteredRules.length }) }}</span>
        <select v-model.number="rulePageSize" class="ca-select ca-pager-size" :title="$t('CaAudit.Page.PageSize')">
          <option :value="20">{{ $t('CaAudit.Page.PerPage', { n: 20 }) }}</option>
          <option :value="50">{{ $t('CaAudit.Page.PerPage', { n: 50 }) }}</option>
          <option :value="100">{{ $t('CaAudit.Page.PerPage', { n: 100 }) }}</option>
          <option :value="500">{{ $t('CaAudit.Page.PerPage', { n: 500 }) }}</option>
        </select>
        <button class="ca-btn ca-pager-btn" :disabled="rulePage <= 1" @click="rulePage--">‹</button>
        <span class="ca-pager-info">{{ rulePage }} / {{ rulePages }}</span>
        <button class="ca-btn ca-pager-btn" :disabled="rulePage >= rulePages" @click="rulePage++">›</button>
      </div>

      <!-- 规则右键菜单 -->
      <div v-if="ruleMenu.show" class="ca-ctx-mask" @click="closeRuleMenu()" @contextmenu.prevent="closeRuleMenu()"></div>
      <div v-if="ruleMenu.show" class="ca-ctx-menu" :style="{ left: ruleMenu.x + 'px', top: ruleMenu.y + 'px' }" v-ctx-fit>
        <button class="ca-ctx-item ca-ctx-primary" :class="{ 'ca-ctx-disabled': checkedIds.length < 2 }"
                @click="createCombineFromChecked()">
          ⛓ {{ $t('CaAudit.Action.LinkChecked', { n: checkedIds.length }) }}
        </button>
        <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': ruleMenu.rule?.CloudOnly === true }"
                @click="ctxEditRule()">{{ $t('CaAudit.Action.EditRule') }}</button>
        <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': ruleMenu.rule?.CloudOnly === true }"
                @click="ctxNewSuppressForRule()">{{ $t('CaAudit.Action.NewFpRuleForRule') }}</button>
        <button class="ca-ctx-item ca-ctx-danger" :class="{ 'ca-ctx-disabled': checkedIds.length === 0 }"
                @click="batchDeleteChecked()">{{ $t('CaAudit.Action.BatchDeleteChecked', { n: checkedIds.length }) }}</button>
        <button class="ca-ctx-item ca-ctx-danger" v-if="ruleMenu.rule && !ruleMenu.rule.Builtin"
                :class="{ 'ca-ctx-disabled': ruleMenu.rule.CloudOnly === true }"
                @click="ctxDelRule()">{{ $t('CaAudit.Action.DeleteRule') }}</button>
        <div class="ca-ctx-sep"></div>
        <button class="ca-ctx-item" :class="{ 'ca-ctx-on': ruleViewFilter === 'combine' }" @click="setRuleView('combine')">
          {{ $t('CaAudit.Action.OnlyCombined') }}
        </button>
        <button class="ca-ctx-item" :class="{ 'ca-ctx-on': ruleViewFilter === 'all' }" @click="setRuleView('all')">
          {{ $t('CaAudit.Action.ShowAllRules') }}
        </button>
        <!-- 仅显示云端规则：本地规则不显示，本地与云端都存在的也不显示（只留"云端有、本地没有"的） -->
        <button class="ca-ctx-item" :class="{ 'ca-ctx-on': ruleViewFilter === 'cloud' }" @click="setRuleView('cloud')">
          {{ $t('CaAudit.Action.OnlyCloudRules') }}
        </button>
        <div class="ca-ctx-sep"></div>
        <!-- 分享到云端（代码审计规则市场）二级菜单 -->
        <div class="ca-ctx-sub">
          <button class="ca-ctx-item ca-ctx-sub-title">
            {{ $t('CaAudit.Action.ShareToCloud') }} <span class="ca-ctx-arrow">›</span>
          </button>
          <div class="ca-ctx-submenu">
            <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': checkedIds.length === 0 }"
                    @click="ctxShareCaRulesToCloud(false)">
              {{ $t('CaAudit.Action.ShareChecked', { n: checkedIds.length }) }}
            </button>
            <div class="ca-ctx-sep"></div>
            <button class="ca-ctx-item" @click="ctxShareCaRulesToCloud(true)">
              {{ $t('CaAudit.Action.ShareAllRules') }}
            </button>
          </div>
        </div>
        <div class="ca-ctx-sep"></div>
        <!-- 一键拉取云端规则：强制同步云端归档并与本地合并（在途时禁用并显示"拉取中"） -->
        <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': pullingCaRules }" @click="ctxPullCaRules()">
          {{ $t('CaAudit.Action.PullCloud') }}
          <span v-if="pullingCaRules" class="ca-ctx-badge">{{ $t('CaAudit.Alert.PullingShort') }}</span>
        </button>
      </div>
    </div>

    <!-- ===== 页签二：误报（抑制）规则列表 ===== -->
    <div v-show="activeTab === 'suppress'" class="ca-body">
      <div class="ca-controls-row">
        <input v-model="suppressFilterText" class="ca-input ca-input-search" :placeholder="$t('CaAudit.Ph.SearchFpRules')" />
        <span class="ca-controls-spacer"></span>
        <button class="ca-btn ca-btn-primary" @click="openNewSuppress()">{{ $t('CaAudit.Action.NewFpRule') }}</button>
        <button class="ca-btn" @click="loadSuppress()">{{ $t('common.refresh') }}</button>
      </div>
      <!-- 新建/编辑表单（编辑语言与规则编辑器共用：cn=默认列，其它语言存误报规则 I18n JSON） -->
      <div class="ca-suppress-form" v-if="editingSuppress">
        <div class="ca-form-head">
          <div class="ca-form-title">{{ $t('CaAudit.Form.FpTitle', { mode: editingSuppress.Id ? $t('common.edit') : $t('common.create') }) }}</div>
          <label class="ca-edit-lang">
            <span class="ca-field-label">{{ $t('common.language') }}</span>
            <select v-model="editLang" class="ca-select ca-edit-lang-select">
              <option v-for="l in editLangOptions" :key="l.code" :value="l.code">{{ l.label }}</option>
            </select>
          </label>
        </div>
        <div class="ca-form-grid">
          <!-- 作用规则：可搜索下拉（规则量大时按名称/IDE 过滤） -->
          <label class="ca-field ca-searchselect">
            <span class="ca-field-label">{{ $t('CaAudit.Ph.SearchTargetRule') }}</span>
            <input class="ca-input" v-model="suppressRuleQuery" :placeholder="$t('CaAudit.Ph.SearchRulesShort')"
                   @focus="suppressRuleDrop = true" @blur="onSuppressRuleBlur" />
            <ul v-if="suppressRuleDrop && suppressRuleOptions.length > 0" class="ca-dropdown">
              <li v-for="opt in suppressRuleOptions" :key="opt.RuleIde" @mousedown.prevent="pickSuppressRule(opt)">
                {{ ruleDisplayName(opt) }}<span class="ca-dropdown-sub">{{ opt.Language ? langLabel(opt.Language) : $t('CaResult.Lang.General') }}</span>
              </li>
              <li class="ca-dropdown-more" v-if="suppressRuleQuery.trim() === '' && leafRules.length > 30">{{ $t('CaAudit.Ph.FilterRules') }}</li>
            </ul>
            <div class="ca-field-hint" v-if="editingSuppress.RuleIde">
              {{ $t('CaAudit.Label.SelectedColon') }}<span class="mono">{{ ruleNameOf(editingSuppress.RuleIde) }}</span>
              <button class="ca-btn-link" @click="editingSuppress.RuleIde = ''; suppressRuleQuery = ''">{{ $t('CaAudit.Action.ClearToGlobal') }}</button>
            </div>
          </label>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('common.matchMode') }}</span>
            <select v-model="editingSuppress.MatchType" class="ca-select ca-select-full">
              <option value="contentHash">{{ $t('CaAudit.MatchMode.ContentHash') }}</option>
              <option value="path">{{ $t('CaAudit.Label.PathRegex') }}</option>
              <option value="fileGlob">{{ $t('CaAudit.Label.FileGlob') }}</option>
              <option value="function">{{ $t('CaAudit.Field.FunctionName') }}</option>
              <option value="lineContent">{{ $t('CaAudit.Label.LineRegex') }}</option>
            </select>
          </label>
        </div>
        <template v-if="editingSuppress.MatchType === 'contentHash'">
          <div class="ca-form-grid">
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('CaAudit.Hint.CodeFileName') }}</span>
              <input v-model="editingSuppress.FileName" class="ca-input" :placeholder="$t('CaAudit.Ph.ExampleFile')" />
            </label>
          </div>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Hint.MatchKeywords') }}</span>
            <textarea v-model="suppressKeyword" class="ca-textarea" rows="3" :placeholder="$t('CaAudit.Ph.Example1')"></textarea>
          </label>
          <div class="ca-hash-preview" v-if="hashPreview">SHA-256：<span class="mono">{{ hashPreview }}</span></div>
        </template>
        <label class="ca-field" v-else>
          <span class="ca-field-label">{{ suppressPatternLabel }}</span>
          <input v-model="editingSuppress.Pattern" class="ca-input" :placeholder="suppressPatternPlaceholder" />
        </label>
        <div class="ca-form-grid">
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Field.FpReason') }}<span class="ca-lang-tag">{{ editLangLabel }}</span></span>
            <input v-model="reasonModel" class="ca-input" :placeholder="reasonPlaceholder" />
          </label>
          <label class="ca-field ca-field-check">
            <span class="ca-field-label">{{ $t('common.enabled') }}</span>
            <input type="checkbox" v-model="editingSuppress.Enabled" />
          </label>
        </div>
        <div class="ca-form-actions">
          <button class="ca-btn ca-btn-primary" @click="saveSuppress()">{{ $t('common.save') }}</button>
          <button class="ca-btn" @click="editingSuppress = null">{{ $t('common.cancel') }}</button>
        </div>
      </div>
      <div class="ca-table-wrapper">
        <table class="ca-table">
          <thead>
            <tr>
              <th class="ca-th-check"><input type="checkbox" :checked="isAllSuppressChecked" @change="toggleAllSuppress" /></th>
              <th>{{ $t('CaAudit.Field.TargetRule') }}</th><th>{{ $t('CaAudit.Col.Source') }}</th><th>{{ $t('common.type') }}</th><th>{{ $t('CaAudit.Field.MatchValue') }}</th><th>{{ $t('CaAudit.Field.FileName') }}</th><th>{{ $t('CaAudit.Field.Reason') }}</th><th>{{ $t('common.enabled') }}</th><th class="ca-th-actions">{{ $t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="sp in pagedSuppressList" :key="sp.Id"
                :class="{ 'ca-row-checked': suppressChecked.includes(sp.Id) }"
                @contextmenu.prevent="openSuppressMenu($event, sp)">
              <td class="ca-td-check"><input type="checkbox" :checked="suppressChecked.includes(sp.Id)" :disabled="sp.CloudOnly === true" @change="toggleSuppressRow(sp.Id)" @click.stop /></td>
              <td>{{ sp.RuleIde ? ruleNameOf(sp.RuleIde) : $t('CaAudit.Scope.GlobalWord') }}</td>
              <td class="ca-td-source">
                <span v-for="b in sourceBadges(sp)" :key="b.cls" class="ca-src-badge" :class="b.cls" :title="b.title">{{ b.text }}</span>
              </td>
              <td>{{ matchTypeLabel(sp.MatchType) }}</td>
              <td class="ca-td-pattern">{{ sp.MatchType === 'contentHash' ? (sp.Pattern || '').slice(0, 16) + '…' : sp.Pattern }}</td>
              <td>{{ sp.FileName || '-' }}</td>
              <td>{{ suppressReasonOf(sp) || '-' }}</td>
              <td><input type="checkbox" :checked="sp.Enabled" :disabled="sp.CloudOnly === true" @change="sp.Enabled = !sp.Enabled; saveSuppressQuick(sp)" /></td>
              <td class="ca-td-actions">
                <button class="ca-btn-link" v-if="!sp.CloudOnly" @click="editSuppress(sp)">{{ $t('common.edit') }}</button>
                <button class="ca-btn-link ca-btn-danger" v-if="!sp.CloudOnly" @click="delSuppress(sp)">{{ $t('common.delete') }}</button>
                <button class="ca-btn-link" v-if="sp.CloudOnly" :title="$t('CaAudit.Hint.CloudOnlyTip')" @click="ctxPullCaSuppress()">{{ $t('CaAudit.Action.PullThis') }}</button>
              </td>
            </tr>
            <tr v-if="pagedSuppressList.length === 0">
              <td colspan="9" class="ca-empty-cell">{{ $t('CaAudit.Empty.NoFpRules') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="ca-pager">
        <span class="ca-pager-info">{{ $t('CaAudit.Page.TotalItems', { n: filteredSuppressList.length }) }}</span>
        <select v-model.number="suppressPageSize" class="ca-select ca-pager-size" :title="$t('CaAudit.Page.PageSize')">
          <option :value="20">{{ $t('CaAudit.Page.PerPage', { n: 20 }) }}</option>
          <option :value="50">{{ $t('CaAudit.Page.PerPage', { n: 50 }) }}</option>
          <option :value="100">{{ $t('CaAudit.Page.PerPage', { n: 100 }) }}</option>
        </select>
        <button class="ca-btn ca-pager-btn" :disabled="suppressPage <= 1" @click="suppressPage--">‹</button>
        <span class="ca-pager-info">{{ suppressPage }} / {{ suppressPages }}</span>
        <button class="ca-btn ca-pager-btn" :disabled="suppressPage >= suppressPages" @click="suppressPage++">›</button>
      </div>

      <!-- 误报规则右键菜单（含「分享到云端」二级菜单） -->
      <div v-if="suppressMenu.show" class="ca-ctx-mask" @click="closeSuppressMenu()" @contextmenu.prevent="closeSuppressMenu()"></div>
      <div v-if="suppressMenu.show" class="ca-ctx-menu" :style="{ left: suppressMenu.x + 'px', top: suppressMenu.y + 'px' }" v-ctx-fit>
        <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': suppressMenu.item?.CloudOnly === true }"
                @click="ctxEditSuppress()">{{ $t('common.edit') }}</button>
        <button class="ca-ctx-item ca-ctx-danger" :class="{ 'ca-ctx-disabled': suppressMenu.item?.CloudOnly === true }"
                @click="ctxDelSuppress()">{{ $t('common.delete') }}</button>
        <button class="ca-ctx-item" @click="toggleAllSuppressOnPage()">{{ $t('common.selectAll') }}</button>
        <div class="ca-ctx-sep"></div>
        <button class="ca-ctx-item" :class="{ 'ca-ctx-on': suppressViewFilter === 'all' }" @click="setSuppressView('all')">
          {{ $t('CaAudit.Action.ShowAllRules') }}
        </button>
        <!-- 仅显示云端规则：本地规则不显示，本地与云端都存在的也不显示 -->
        <button class="ca-ctx-item" :class="{ 'ca-ctx-on': suppressViewFilter === 'cloud' }" @click="setSuppressView('cloud')">
          {{ $t('CaAudit.Action.OnlyCloudRules') }}
        </button>
        <div class="ca-ctx-sep"></div>
        <div class="ca-ctx-sub">
          <button class="ca-ctx-item ca-ctx-sub-title">
            {{ $t('CaAudit.Action.ShareToCloud') }} <span class="ca-ctx-arrow">›</span>
          </button>
          <div class="ca-ctx-submenu">
            <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': suppressChecked.length === 0 }"
                    @click="ctxShareCaSuppress(false)">
              {{ $t('CaAudit.Action.ShareChecked', { n: suppressChecked.length }) }}
            </button>
            <div class="ca-ctx-sep"></div>
            <button class="ca-ctx-item" @click="ctxShareCaSuppress(true)">
              {{ $t('CaAudit.Action.ShareAllRules') }}
            </button>
          </div>
        </div>
        <div class="ca-ctx-sep"></div>
        <!-- 一键拉取云端规则（误报规则列表） -->
        <button class="ca-ctx-item" :class="{ 'ca-ctx-disabled': pullingCaSuppress }" @click="ctxPullCaSuppress()">
          {{ $t('CaAudit.Action.PullCloud') }}
          <span v-if="pullingCaSuppress" class="ca-ctx-badge">{{ $t('CaAudit.Alert.PullingShort') }}</span>
        </button>
      </div>
    </div>

    <!-- ===== 页签三：审计规则编辑 ===== -->
    <div v-show="activeTab === 'editor'" class="ca-body">
      <div v-if="!editing" class="ca-empty-state">
        <p>{{ $t('CaAudit.Empty.NoSelection') }}</p>
        <button class="ca-btn ca-btn-primary" @click="openNew('pattern')">{{ $t('CaAudit.Action.NewPatternRule') }}</button>
      </div>
      <div v-else class="ca-editor">
        <div class="ca-form-head">
          <div class="ca-form-title">
            {{ editing.Id ? $t('common.edit') : $t('common.create') }}
            {{ editing.RuleType === 'combine' ? $t('CaAudit.RuleType.Combine') : $t('CaAudit.RuleType.Pattern') }}
            <span class="ca-badge ca-badge-builtin" v-if="editing.Builtin">{{ $t('CaAudit.Hint.Builtin') }}</span>
          </div>
          <!-- 编辑语言（2026-09-27）：清单与「关于 → 软件语言」同源（主进程 i18nList/i18nCurrent），
               默认选中当前软件语言且随其切换联动。中文=基准语言（存规则默认列）；
               其它语言编辑/保存进规则 I18n JSON（见 utils/caRuleI18n.ts 与 CLAUDE.md 3.357）。
               字段标签旁的语言徽标始终显示（含基准语言），语言自名（如「中文」/English）是数据不进语言包 -->
          <label class="ca-edit-lang">
            <span class="ca-field-label">{{ $t('common.language') }}</span>
            <select v-model="editLang" class="ca-select ca-edit-lang-select">
              <option v-for="l in editLangOptions" :key="l.code" :value="l.code">{{ l.label }}</option>
            </select>
          </label>
        </div>
        <div class="ca-edit-lang-hint">
          <span>{{ $t('CaAudit.EditLang.BaseHint') }}</span>
          <button v-if="!isBaseLang" class="ca-btn-link" :title="$t('CaAudit.EditLang.CopyFromBaseTip')"
                  @click="copyFromBaseLang()">{{ $t('CaAudit.EditLang.CopyFromBase') }}</button>
        </div>
        <div class="ca-form-grid">
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Field.RuleNameRequired') }}<span class="ca-lang-tag">{{ editLangLabel }}</span></span>
            <input v-model="nameModel" class="ca-input" :placeholder="namePlaceholder" />
          </label>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('common.language') }}</span>
            <select v-model="editing.Language" class="ca-select ca-select-full">
              <option value="">{{ $t('CaAudit.Scope.Global') }}</option>
              <option v-for="l in langs" :key="l" :value="l">{{ langLabel(l) }}</option>
            </select>
          </label>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Field.RiskLevel') }}</span>
            <select v-model.number="editing.RiskLevel" class="ca-select ca-select-full">
              <option :value="4">{{ $t('common.levelCritical') }}</option><option :value="3">{{ $t('common.levelHighFull') }}</option>
              <option :value="2">{{ $t('common.levelMediumFull') }}</option><option :value="1">{{ $t('common.levelLowFull') }}</option>
            </select>
          </label>
          <label class="ca-field" v-if="editing.RuleType !== 'combine'">
            <span class="ca-field-label">{{ $t('CaAudit.Field.Cwe') }}</span>
            <input v-model="editing.CweId" class="ca-input" placeholder="CWE-89" />
          </label>
          <label class="ca-field ca-field-check">
            <span class="ca-field-label">{{ $t('common.enabled') }}</span>
            <input type="checkbox" v-model="editing.Enabled" />
          </label>
        </div>

        <!-- 模式规则：匹配方式 -->
        <template v-if="editing.RuleType !== 'combine'">
          <div class="ca-form-grid">
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('common.matchMode') }}</span>
              <select v-model="editing.MatchMode" class="ca-select ca-select-full">
                <option value="regex">{{ $t('CaAudit.MatchMode.Regex') }}</option>
                <option value="keywords">{{ $t('CaAudit.MatchMode.MultiKeyword') }}</option>
              </select>
            </label>
          </div>
          <!-- 多关键字 -->
          <template v-if="editing.MatchMode === 'keywords'">
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('CaAudit.Field.Keywords') }}</span>
              <div class="ca-chip-box">
                <span v-for="(k, i) in keywordChips" :key="i" class="ca-chip">
                  {{ k }}
                  <button class="ca-chip-x" @click="keywordChips.splice(i, 1)">✕</button>
                </span>
                <input v-model="keywordInput" class="ca-input ca-chip-input"
                       :placeholder="$t('CaAudit.Ph.KeywordEnter')" @keydown.enter.prevent="addKeyword" />
                <button class="ca-btn" @click="addKeyword">{{ $t('common.add') }}</button>
              </div>
            </label>
            <div class="ca-form-grid">
              <label class="ca-field">
                <span class="ca-field-label">{{ $t('CaAudit.Field.MatchScope') }}</span>
                <select v-model="editing.KeywordScope" class="ca-select ca-select-full">
                  <option value="file">{{ $t('CaAudit.Scope.SameFile') }}</option>
                  <option value="line">{{ $t('CaAudit.Scope.SameLine') }}</option>
                </select>
              </label>
              <label class="ca-field">
                <span class="ca-field-label">{{ $t('CaAudit.Field.MatchLogic') }}</span>
                <select v-model="editing.KeywordLogic" class="ca-select ca-select-full">
                  <option value="all">{{ $t('CaAudit.MatchLogic.All') }}</option>
                  <option value="any">{{ $t('CaAudit.MatchLogic.Any') }}</option>
                </select>
              </label>
            </div>
          </template>
          <!-- 正则 -->
          <template v-else>
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('CaAudit.Hint.MatchPattern') }}</span>
              <textarea v-model="editing.Pattern" class="ca-textarea" rows="4"
                        :placeholder="$t('CaAudit.Ph.ExampleStatement')"></textarea>
            </label>
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('CaAudit.Field.Precondition') }}</span>
              <textarea v-model="editing.PatternContext" class="ca-textarea" rows="2"
                        :placeholder="$t('CaAudit.Ph.ExampleImport')"></textarea>
            </label>
          </template>
          <!-- 路径过滤（两种模式共用） -->
          <div class="ca-form-grid">
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('CaAudit.Hint.FilePathFilter') }}</span>
              <input v-model="editing.PathInclude" class="ca-input" :placeholder="$t('CaAudit.Ph.ExamplePathGlob')" />
            </label>
          </div>
          <div class="ca-form-grid">
            <label class="ca-field">
              <span class="ca-field-label">{{ $t('CaAudit.Hint.Confidence') }}</span>
              <select v-model.number="editing.Confidence" class="ca-select ca-select-full" :disabled="isBuiltinProtected">
                <option :value="90">{{ $t('CaAudit.Conf.High') }}</option>
                <option :value="70">{{ $t('CaAudit.Conf.MediumHigh') }}</option>
                <option :value="50">{{ $t('CaAudit.Conf.Medium') }}</option>
                <option :value="30">{{ $t('CaAudit.Conf.Low') }}</option>
              </select>
            </label>
          </div>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Hint.TaintSources') }}</span>
            <textarea v-model="editing.TaintSource" class="ca-textarea" rows="2" :disabled="isBuiltinProtected"
                      :placeholder="$t('CaAudit.Ph.Example2')"></textarea>
          </label>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Hint.Sanitizers') }}</span>
            <textarea v-model="editing.TaintSanitizer" class="ca-textarea" rows="2" :disabled="isBuiltinProtected"
                      :placeholder="$t('CaAudit.Ph.ExampleSanitizer')"></textarea>
          </label>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Field.ExcludePaths') }}</span>
            <textarea v-model="editing.PathExclude" class="ca-textarea" rows="2"
                      :placeholder="$t('CaAudit.Ph.ExampleExclude')"></textarea>
          </label>
          <label class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Field.ExcludePatterns') }}</span>
            <textarea v-model="editing.PatternNot" class="ca-textarea" rows="2"
                      :placeholder="$t('CaAudit.Ph.ExampleComment')"></textarea>
          </label>
        </template>

        <!-- 关联规则 -->
        <template v-if="editing.RuleType === 'combine'">
          <div class="ca-field">
            <span class="ca-field-label">{{ $t('CaAudit.Hint.LinkMembers') }}</span>
            <div class="ca-combine-list">
              <label v-for="r in combineCandidates" :key="r.RuleIde" class="ca-combine-item">
                <input type="checkbox" :value="r.RuleIde" v-model="relatedSelected" />
                <span class="ca-combine-name">{{ ruleDisplayName(r) }}</span>
                <span class="ca-badge" :class="'ca-lv-' + r.RiskLevel">{{ levelText(r.RiskLevel) }}</span>
                <span class="ca-badge">{{ r.Language ? langLabel(r.Language) : $t('CaResult.Lang.General') }}</span>
              </label>
              <div v-if="combineCandidates.length === 0" class="ca-empty-cell">{{ $t('CaAudit.Empty.NoPatternRuleToLink') }}</div>
            </div>
          </div>
        </template>

        <label class="ca-field">
          <span class="ca-field-label">{{ $t('common.vulnDesc') }}<span class="ca-lang-tag">{{ editLangLabel }}</span></span>
          <textarea v-model="descModel" class="ca-textarea" rows="4" :placeholder="editing.Description"></textarea>
        </label>
        <label class="ca-field">
          <span class="ca-field-label">{{ $t('common.fixAdvice') }}<span class="ca-lang-tag">{{ editLangLabel }}</span></span>
          <textarea v-model="solutionModel" class="ca-textarea" rows="4" :placeholder="editing.Solution"></textarea>
        </label>
        <div class="ca-form-actions">
          <button class="ca-btn ca-btn-primary" @click="saveRule()">{{ $t('common.save') }}</button>
          <button class="ca-btn" v-if="editing.Builtin" @click="copyBuiltin(editing)">{{ $t('CaAudit.Action.CopyAsCustom') }}</button>
          <button class="ca-btn ca-btn-danger" v-if="editing.Id && !editing.Builtin" @click="delRule(editing)">{{ $t('common.delete') }}</button>
          <button class="ca-btn" @click="closeEditor()">{{ $t('CaAudit.Action.BackToList') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { useI18n } from 'vue-i18n'
import { $alert } from '@/components/js/utils/alert'
import { eventBus } from '@/components/js/utils/eventBus'
import { parseRuleI18n, serializeRuleI18n, localizedRuleText, CA_BASE_LANG, type CaRuleI18nMap } from '@/components/js/utils/caRuleI18n'
import { POC_LANG_LABELS } from '@/utils/vulnLang.ts'

// ---- 类型（与控制器 DbService.CodeAuditRule / CodeAuditSuppress 对应，主键 UUID 字符串） ----

const { t } = useI18n()
interface CaRuleItem {
  Id: string; RuleIde: string; ParentId: string; Name: string; Language: string
  RiskLevel: number; CweId: string; IsCategory: boolean; RuleType: string
  RelatedRules: string; MatchMode: string; Keywords: string
  KeywordScope: string; KeywordLogic: string
  PathInclude: string; PathExclude: string
  Confidence: number; TaintSource: string; TaintSanitizer: string; I18n: string
  Enabled: boolean; Sort: number; Builtin: boolean
  Pattern: string; PatternNot: string; PatternContext: string
  Description: string; Solution: string; CreateTime: string; UpdateTime: string
  // 只读来源标记（控制器回显时填充，不属于规则实体本身）：
  //   CloudOnly = 云端归档有、本地表没有 → 只亮「云端」胶囊，Id 是虚拟主键（cloud:<RuleIde>），不可编辑/删除；
  //   Cloud     = 云端归档有同一 RuleIde；CloudSame = 且内容与云端逐字一致。
  // 【纪律】保存/分享路径只回传实体字段，这三个标记一律不回传（控制器侧也不认）。
  Cloud?: boolean; CloudSame?: boolean; CloudOnly?: boolean
}
interface CaSuppressItem {
  Id: string; RuleIde: string; MatchType: string; Pattern: string
  FileName: string; Reason: string; I18n: string; Enabled: boolean; Sort: number; CreateTime: string
  Cloud?: boolean; CloudSame?: boolean; CloudOnly?: boolean
}

const { locale } = useI18n()
const langs = ['go', 'java', 'php', 'python', 'js-ts', 'c', 'cpp', 'csharp', 'other']

// 规则本地化显示：当前语言非基准语言（cn）时优先取 I18n JSON（cn 为默认列，见 utils/caRuleI18n.ts）
function ruleDisplayName(r: CaRuleItem): string {
  return localizedRuleText(parseRuleI18n(r.I18n), 'name', r.Name, locale.value)
}
const langLabel = (l: string): string =>
  ({ go: 'Go', java: 'Java', php: 'PHP', python: 'Python', 'js-ts': 'JS/TS', c: 'C', cpp: 'C++', csharp: 'C#', other: t('CaResult.Lang.General') } as Record<string, string>)[l] || l
const levelText = (lv: number): string =>
  ({ 4: t('common.levelCritical'), 3: t('common.levelHighFull'), 2: t('common.levelMediumFull'), 1: t('common.levelLowFull') } as Record<number, string>)[lv] || '-'
const matchModeLabel = (m: string): string => (m === 'keywords' ? t('CaAudit.Label.MultiKeyword') : t('common.regex'))
const matchTypeLabel = (mt: string): string =>
  ({ contentHash: t('CaAudit.Label.ContentHash'), path: t('CaAudit.Field.Path'), fileGlob: t('CaAudit.Field.FileName'), function: t('CaAudit.Field.FunctionName'), lineContent: t('CaAudit.Field.LineContent') } as Record<string, string>)[mt] || mt

// ── 来源胶囊（2026-10-11）──────────────────────────────────
// 列表 = 本地规则 ∪ 云端归档独有规则（控制器 decorateCa*ForGui 组装）：
//   仅本地     → 「本地」
//   两边都有   → 「本地」+「云端」（内容逐字一致）或「本地」+「云端(有差异)」
//   仅云端     → 「云端」（虚拟主键，不可编辑，右键/行内可一键拉取到本地）
// 口径与「全局扫描过滤规则」完全一致（三色同款）。
interface CaSourceBadge { text: string; cls: string; title: string }
function sourceBadges(item: { Cloud?: boolean; CloudSame?: boolean; CloudOnly?: boolean }): CaSourceBadge[] {
  if (item.CloudOnly === true) {
    return [{ text: t('CaAudit.Source.CloudOnly'), cls: 'ca-src-cloud-only', title: t('CaAudit.Source.CloudOnlyTip') }]
  }
  const out: CaSourceBadge[] = [
    { text: t('CaAudit.Source.Local'), cls: 'ca-src-local', title: t('CaAudit.Source.LocalTip') },
  ]
  if (item.Cloud === true) {
    out.push(item.CloudSame === true
      ? { text: t('CaAudit.Source.Cloud'), cls: 'ca-src-cloud', title: t('CaAudit.Source.CloudSameTip') }
      : { text: t('CaAudit.Source.CloudDiff'), cls: 'ca-src-cloud-diff', title: t('CaAudit.Source.CloudDiffTip') })
  }
  return out
}

// ---- 页签状态 ----
type CaTab = 'rules' | 'suppress' | 'editor'
const activeTab = ref<CaTab>('rules')
function switchTab(t: CaTab): void {
  activeTab.value = t
}
function openEditorFromTab(): void {
  // 直接点「审计规则编辑」页签 = 新增模式（保存即新建）；编辑已有规则走列表右键「编辑规则」
  if (!editing.value) beginEdit(blankRule('pattern'))
  activeTab.value = 'editor'
}

// ---- 数据 ----
const ruleList = ref<CaRuleItem[]>([])
const suppressList = ref<CaSuppressItem[]>([])

// ---- 规则列表页签 ----
const filterText = ref('')
const filterLang = ref('')
const filterRisk = ref<number>(0)
const ruleViewFilter = ref<'all' | 'combine' | 'cloud'>('all') // 右键菜单切换：仅显示关联规则 / 显示全部规则 / 仅显示云端规则
const checkedIds = ref<string[]>([])                 // 首列勾选（建立关联的选中集）
const expandedCombineId = ref<string>('')            // 关联规则展开面板

/** 视图筛选统一入口（右键菜单调用后必须关菜单，否则菜单会挂在已切换的列表上） */
function setRuleView(v: 'all' | 'combine' | 'cloud'): void {
  ruleViewFilter.value = v
  closeRuleMenu()
}

const filteredRules = computed<CaRuleItem[]>(() => {
  const kw = filterText.value.trim().toLowerCase()
  return ruleList.value.filter(r => {
    if (r.IsCategory) return false // 类别节点仅在引擎内部用于分组语义，UI 列表不展示
    if (ruleViewFilter.value === 'combine' && r.RuleType !== 'combine') return false
    // 仅显示云端规则 = 只留"云端有、本地没有"的行（本地规则与"两边都有"的一律不显示）
    if (ruleViewFilter.value === 'cloud' && r.CloudOnly !== true) return false
    if (kw && !(`${r.Name}`.toLowerCase().includes(kw) || r.RuleIde.toLowerCase().includes(kw) ||
        (r.Pattern || '').toLowerCase().includes(kw) || (r.Keywords || '').toLowerCase().includes(kw))) return false
    if (filterLang.value && r.Language !== filterLang.value) return false
    if (filterRisk.value && r.RiskLevel !== filterRisk.value) return false
    return true
  })
})

// ---- 分页（规则列表） ----
const rulePage = ref(1)
const rulePageSize = ref(50)
const rulePages = computed(() => Math.max(1, Math.ceil(filteredRules.value.length / rulePageSize.value)))
const pagedRules = computed<CaRuleItem[]>(() => {
  const start = (rulePage.value - 1) * rulePageSize.value
  return filteredRules.value.slice(start, start + rulePageSize.value)
})
watch([filterText, filterLang, filterRisk, ruleViewFilter, rulePageSize], () => { rulePage.value = 1 })

// 本页可勾选行（「仅云端」行无本地实体，不参与勾选/批量操作）
const checkablePageRules = computed<CaRuleItem[]>(() => pagedRules.value.filter(r => !isCloudOnly(r)))
const isAllPageChecked = computed(() =>
  checkablePageRules.value.length > 0 && checkablePageRules.value.every(r => checkedIds.value.includes(r.Id)))
function toggleAllPage(e: Event): void {
  const on = (e.target as HTMLInputElement).checked
  const pageIds = checkablePageRules.value.map(r => r.Id)
  if (on) {
    checkedIds.value = Array.from(new Set([...checkedIds.value, ...pageIds]))
  } else {
    checkedIds.value = checkedIds.value.filter(id => !pageIds.includes(id))
  }
}

const leafRules = computed<CaRuleItem[]>(() =>
  ruleList.value.filter(r => !r.IsCategory && (r.RuleType || 'pattern') === 'pattern'))
const combineCandidates = computed<CaRuleItem[]>(() =>
  leafRules.value.filter(r => r.RuleIde !== editing.value?.RuleIde))

function loadRules(): void {
  window.api?.TcpSend('MainGui', 'GetCodeAuditRuleTree', '', '',
    JSON.stringify({ CommandA: 'GetCodeAuditRuleTree', Data: {} }))
}
function ruleMatchDetail(r: CaRuleItem): string {
  if (r.RuleType === 'combine') {
    const ids = parseRelated(r.RelatedRules)
    return t('CaAudit.Label.LinkSummary', { n: ids.length }) + ids.map(ruleNameOf).join(' + ')
  }
  if (r.MatchMode === 'keywords') {
    const kws = parseRelated(r.Keywords)
    return t('CaAudit.Label.KeywordTag') + ' ' + kws.join(' ∧ ')
  }
  return r.Pattern || '-'
}
function combineMembers(r: CaRuleItem): CaRuleItem[] {
  const ids = parseRelated(r.RelatedRules)
  return ruleList.value.filter(x => ids.includes(x.RuleIde))
}
// 取消关联：把成员 RuleIde 从关联规则的 RelatedRules 中移除（至少保留 2 条）
function unlinkMember(combine: CaRuleItem, member: CaRuleItem): void {
  const next = parseRelated(combine.RelatedRules).filter(ide => ide !== member.RuleIde)
  if (next.length < 2) {
    void $alert(t('CaAudit.Alert.KeepTwoMembers'))
    return
  }
  const item = { ...combine, RelatedRules: JSON.stringify(next) }
  window.api?.TcpSend('MainGui', 'SaveCodeAuditRule', '', '',
    JSON.stringify({ CommandA: 'SaveCodeAuditRule', Data: item }))
  void $alert.success?.(t('CaAudit.Alert.LinkRemoved'), member.Name, 1500)
}
function onRowClick(r: CaRuleItem): void {
  // 关联规则行点击 = 展开/收起成员面板
  if (r.RuleType === 'combine') {
    expandedCombineId.value = expandedCombineId.value === r.Id ? '' : r.Id
    console.log('[CodeAuditPanel] 关联规则展开:', r.Name, '| 相关成员', combineMembers(r).length, '条 | RelatedRules =', r.RelatedRules)
  }
}
function toggleRuleEnabled(r: CaRuleItem): void {
  if (isCloudOnly(r)) return // 仅云端行：本地无实体，启用状态只能拉取到本地后再改
  const item = { ...r, Enabled: !r.Enabled }
  window.api?.TcpSend('MainGui', 'SaveCodeAuditRule', '', '',
    JSON.stringify({ CommandA: 'SaveCodeAuditRule', Data: item }))
}

// ---- 规则右键菜单 ----
const ruleMenu = ref<{ show: boolean; x: number; y: number; rule: CaRuleItem | null }>({ show: false, x: 0, y: 0, rule: null })
function openRuleMenu(e: MouseEvent, r: CaRuleItem): void {
  const mw = 320
  const mh = 400
  ruleMenu.value = {
    show: true,
    x: Math.min(e.clientX, window.innerWidth - mw - 8),
    y: Math.min(e.clientY, window.innerHeight - mh - 8),
    rule: r,
  }
}
function closeRuleMenu(): void {
  ruleMenu.value.show = false
}

// ── 右键菜单各项入口（统一"先关菜单再动作"，并对「仅云端」行早退）──
// 「仅云端」行的 Id 是虚拟主键（cloud:<RuleIde>），本地表里没有实体：
// 编辑/删除/新建误报规则这类"按 Id 写库"的动作必须挡在入口，不能只靠按钮禁用
// （右键菜单与行内按钮是两条路径，漏一条就会出现"点了没反应/报规则不存在"）。

/** 是否「仅云端」行（本地不存在实体，只能一键拉取到本地后再操作） */
function isCloudOnly(item: { CloudOnly?: boolean } | null | undefined): boolean {
  return item?.CloudOnly === true
}

function ctxEditRule(): void {
  const r = ruleMenu.value.rule
  closeRuleMenu()
  if (!r || isCloudOnly(r)) return
  editRule(r)
}
function ctxNewSuppressForRule(): void {
  const r = ruleMenu.value.rule
  closeRuleMenu()
  if (!r || isCloudOnly(r)) return
  openNewSuppressFor(r)
}
function ctxDelRule(): void {
  const r = ruleMenu.value.rule
  if (!r || isCloudOnly(r)) { closeRuleMenu(); return }
  delRule(r)
}

// ---- 分享到云端（代码审计规则市场）----
// 说明：控制器侧会先与云端已归档规则按 RuleIde 本地去重（重复的自动过滤），
// 云端提交接口再做一次权威去重。登录态由控制器持有（GUI 只发 TCP）；
// 激活码无效/过期时回包 needLogin，登录后自动重试本次分享。
// 「分享勾选」会自动补齐所选规则的祖先类别链（否则云端归档里的规则挂不到类别上）。
const pendingCaRuleShare = ref<{ ides: string[]; all: boolean } | null>(null)

function doShareCaRulesToCloud(ides: string[], all: boolean): void {
  const payload = { CommandA: 'ShareCodeAuditRulesToCloud', Data: { RuleIdes: ides, All: all } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

function ctxShareCaRulesToCloud(all: boolean): void {
  // checkedIds 存的是本地主键 Id，分享要用平台全局唯一的 RuleIde
  // 「仅云端」行不参与（本地无实体，分享上去会被云端按 RuleIde 去重，属于无意义提交）
  const ides = all
    ? []
    : ruleList.value.filter(r => checkedIds.value.includes(r.Id) && !isCloudOnly(r)).map(r => r.RuleIde).filter(Boolean)
  closeRuleMenu()
  if (!all && ides.length === 0) {
    $alert.warning(t('CaAudit.Action.ShareToCloud'), t('CaAudit.Alert.SelectRuleToShare'))
    return
  }
  pendingCaRuleShare.value = { ides, all }
  doShareCaRulesToCloud(ides, all)
  $alert.info(t('CaAudit.Action.ShareToCloud'), t('CaAudit.Alert.RuleSubmitting'), 3000)
}

/** 分享结果回包处理（单独订阅且不回放历史：一次性事件，回放会重复弹旧结果） */
function handleShareCaRuleResult(payload: any): void {
  const d = payload || {}
  const title = t('CaAudit.Action.ShareToCloud')
  if (d.needLogin) {
    eventBus.emit('open-user-center')
    $alert.warning(title, t('CaAudit.Alert.LoginRequired'))
    return
  }
  if (d.success) {
    pendingCaRuleShare.value = null
    if (d.duplicated || (d.submitted || 0) === 0) {
      $alert.info(title, t('CaAudit.Alert.RuleAllDuplicated', { n: d.skipped || 0 }), 5000)
    } else {
      $alert.success(title, t('CaAudit.Alert.RuleSubmitted', { n: d.submitted || 0, skip: d.skipped || 0 }), 5000)
    }
    return
  }
  const detail = (d.errors || []).length ? String.fromCharCode(10) + (d.errors || []).slice(0, 5).join(String.fromCharCode(10)) : ''
  $alert.error(title, (d.message || d.error || t('CaAudit.Alert.ShareFailed')) + detail, 6000)
}

/** 用户中心登录成功 → 此前因未登录被拦下的分享自动重试 */
function onCaRuleUserCenterLoggedIn(): void {
  const pending = pendingCaRuleShare.value
  if (!pending) return
  doShareCaRulesToCloud(pending.ides, pending.all)
}

// 批量删除勾选的规则（内置规则与「仅云端」行自动跳过）
function batchDeleteChecked(): void {
  if (checkedIds.value.length === 0) return
  const targets = ruleList.value.filter(r => checkedIds.value.includes(r.Id) && !r.Builtin && !isCloudOnly(r))
  for (const r of targets) {
    window.api?.TcpSend('MainGui', 'DelCodeAuditRule', '', '',
      JSON.stringify({ CommandA: 'DelCodeAuditRule', Data: { Id: r.Id } }))
  }
  checkedIds.value = []
  closeRuleMenu()
  // 每条删除回包都会触发 loadRules，无需额外刷新
}

// 勾选的规则直接建立关联（无二次确认；不足 2 条提示）
function createCombineFromChecked(): void {
  const ids = checkedIds.value
  if (ids.length < 2) {
    void $alert(t('CaAudit.Alert.SelectTwoRules', { n: ids.length }))
    return
  }
  const members = ruleList.value.filter(r => ids.includes(r.Id) && !r.IsCategory && (r.RuleType || 'pattern') === 'pattern' && !isCloudOnly(r))
  if (members.length < 2) {
    void $alert(t('CaAudit.Alert.NotEnoughMembers'))
    return
  }
  const risk = members.reduce((m, r) => Math.max(m, r.RiskLevel), 0)
  const langSet = new Set(members.map(r => r.Language))
  const lang = langSet.size === 1 ? (members[0].Language || '') : ''
  const combine: CaRuleItem = {
    ...blankRule('pattern'),
    RuleType: 'combine',
    Name: t('CaAudit.Label.CombineName', { names: members.map(r => ruleDisplayName(r)).join(' + ') }),
    Language: lang,
    RiskLevel: risk || 3,
    RelatedRules: JSON.stringify(members.map(r => r.RuleIde)),
  }
  window.api?.TcpSend('MainGui', 'SaveCodeAuditRule', '', '',
    JSON.stringify({ CommandA: 'SaveCodeAuditRule', Data: combine }))
  checkedIds.value = []
  closeRuleMenu()
}

// ---- 编辑器页签 ----
const editing = ref<CaRuleItem | null>(null)
const relatedSelected = ref<string[]>([])
const keywordChips = ref<string[]>([])
const keywordInput = ref('')

// ── 编辑语言（2026-09-27）：清单与「关于 → 软件语言」同源（主进程 i18nList/i18nCurrent，见 electron/eleMain/i18nMain.ts）──
// 中文=基准语言 → 直读写规则默认列 Name/Description/Solution（控制器"zh 用默认列"约定）；
// 其它语言 → 编辑/保存进规则 I18n JSON（{name:{en:...},description:{...},solution:{...}}，utils/caRuleI18n.ts）。
// 默认选中当前软件语言，软件语言切换时跟随（与 VulnBasicInfo 的 POC 多语言编辑同一交互）。
const editLang = ref<string>(CA_BASE_LANG)
const editLangOptions = ref<Array<{ code: string; label: string }>>([])
async function loadEditLanguages(): Promise<void> {
  let list: Array<{ code: string; label: string }> = []
  let current = ''
  try {
    list = (await window.api?.i18nList?.()) || []
    current = String((await window.api?.i18nCurrent?.()) || '')
  } catch { /* 主进程不可用时用兜底清单 */ }
  if (!Array.isArray(list) || list.length === 0) {
    // 兜底：基准语言 + 当前软件语言（语言自名表取显示名，不伪造不存在的语言）
    const ui = current || locale.value
    list = [{ code: CA_BASE_LANG, label: POC_LANG_LABELS[CA_BASE_LANG] || CA_BASE_LANG }]
    if (ui && ui !== CA_BASE_LANG) list.push({ code: ui, label: POC_LANG_LABELS[ui] || ui.toUpperCase() })
  }
  editLangOptions.value = list
  // 默认选中当前软件语言；清单里没有时回落基准语言
  const ui = current || locale.value
  if (ui && list.some(l => l.code === ui)) editLang.value = ui
  else if (!list.some(l => l.code === editLang.value)) editLang.value = CA_BASE_LANG
}
// 软件语言切换时编辑语言跟随主程序（「关于 > 软件语言」）；新语言不在清单时保持当前选择
watch(locale, (ui) => {
  const code = String(ui || '')
  if (code && editLangOptions.value.some(l => l.code === code)) editLang.value = code
})

const isBaseLang = computed(() => editLang.value === CA_BASE_LANG)
const editLangLabel = computed(() => editLangOptions.value.find(l => l.code === editLang.value)?.label || editLang.value)

// 规则 I18n JSON 的内存形态：编辑期间直接改这里，保存时 serializeRuleI18n 回写 editing.I18n
const i18nObj = ref<CaRuleI18nMap>({})

type CaI18nField = 'name' | 'description' | 'solution'
const I18N_FIELD_COLUMN: Record<CaI18nField, 'Name' | 'Description' | 'Solution'> = {
  name: 'Name', description: 'Description', solution: 'Solution',
}
function i18nBlock(field: CaI18nField): Record<string, string> {
  if (!i18nObj.value[field] || typeof i18nObj.value[field] !== 'object') i18nObj.value[field] = {}
  return i18nObj.value[field]
}
// 分语言绑定：基准语言直读写默认列，其它语言读写 I18n JSON 块（空块懒创建）
function langFieldModel(field: CaI18nField) {
  return computed<string>({
    get: () => {
      if (isBaseLang.value) return String(editing.value?.[I18N_FIELD_COLUMN[field]] || '')
      return i18nBlock(field)[editLang.value] || ''
    },
    set: (v: string) => {
      if (isBaseLang.value) {
        if (editing.value) editing.value[I18N_FIELD_COLUMN[field]] = v
      } else {
        i18nBlock(field)[editLang.value] = v
      }
    },
  })
}
const nameModel = langFieldModel('name')
const descModel = langFieldModel('description')
const solutionModel = langFieldModel('solution')
// 非基准语言的名称占位符：显示基准语言（中文）内容，提示翻译来源
const namePlaceholder = computed(() =>
  isBaseLang.value || !editing.value?.Name ? t('CaAudit.Ph.ExampleJavaSql') : editing.value.Name)

// 从基准语言复制：只补当前语言为空的字段（不覆盖已翻译内容）
function copyFromBaseLang(): void {
  const r = editing.value
  if (!r || isBaseLang.value) return
  for (const f of ['name', 'description', 'solution'] as CaI18nField[]) {
    const base = String(r[I18N_FIELD_COLUMN[f]] || '')
    if (base.trim() !== '' && String(i18nBlock(f)[editLang.value] || '').trim() === '') {
      i18nBlock(f)[editLang.value] = base
    }
  }
}

// 统一的编辑会话开启：填充规则与所有编辑器临时状态（含 I18n JSON 内存形态）
function beginEdit(rule: CaRuleItem): void {
  editing.value = rule
  i18nObj.value = parseRuleI18n(rule.I18n)
  relatedSelected.value = parseRelated(rule.RelatedRules)
  keywordChips.value = parseRelated(rule.Keywords)
  keywordInput.value = ''
}

function blankRule(kind: 'pattern' | 'combine'): CaRuleItem {
  return { Id: '', RuleIde: '', ParentId: '', Name: '', Language: '', RiskLevel: 3,
    CweId: '', IsCategory: false, RuleType: kind === 'combine' ? 'combine' : 'pattern',
    RelatedRules: '', MatchMode: 'regex', Keywords: '', KeywordScope: 'file', KeywordLogic: 'all',
    PathInclude: '', PathExclude: '', Confidence: 50, TaintSource: '', TaintSanitizer: '', I18n: '',
    Enabled: true, Sort: 0, Builtin: false,
    Pattern: '', PatternNot: '', PatternContext: '', Description: '', Solution: '', CreateTime: '', UpdateTime: '' }
}
function openNew(kind: 'pattern'): void {
  beginEdit(blankRule(kind))
  activeTab.value = 'editor'
}
function editRule(r: CaRuleItem): void {
  if (isCloudOnly(r)) return // 仅云端行：本地无实体，先一键拉取
  beginEdit({ ...r })
  activeTab.value = 'editor'
  closeRuleMenu()
}
function closeEditor(): void {
  editing.value = null
  i18nObj.value = {}
  activeTab.value = 'rules'
}
function parseRelated(json: string): string[] {
  try {
    const arr = JSON.parse(json || '[]')
    return Array.isArray(arr) ? arr.map(String) : []
  } catch { return [] }
}
function addKeyword(): void {
  const k = keywordInput.value.trim()
  if (!k) return
  if (keywordChips.value.includes(k)) { keywordInput.value = ''; return }
  keywordChips.value.push(k)
  keywordInput.value = ''
}
watch(keywordChips, (chips) => {
  if (editing.value) editing.value.Keywords = JSON.stringify(chips)
}, { deep: true })

function saveRule(): void {
  const r = editing.value
  if (!r) return
  if (!r.Name || !r.Name.trim()) { void $alert(t('CaAudit.Alert.RuleNameRequired')); return }
  if (r.RuleType === 'combine') {
    if (relatedSelected.value.length < 2) { void $alert(t('CaAudit.Alert.NeedTwoMembers')); return }
    r.RelatedRules = JSON.stringify(relatedSelected.value)
  }
  if (r.RuleType !== 'combine' && r.MatchMode === 'keywords') {
    r.Keywords = JSON.stringify(keywordChips.value)
    if (keywordChips.value.length < 2) { void $alert(t('CaAudit.Alert.NeedTwoKeywords')); return }
  }
  // 多语言文本回写：基准语言（cn）在默认列，其它语言在 I18n JSON（全空则清空该 JSON）
  r.I18n = serializeRuleI18n(i18nObj.value)
  window.api?.TcpSend('MainGui', 'SaveCodeAuditRule', '', '',
    JSON.stringify({ CommandA: 'SaveCodeAuditRule', Data: r }))
}
function delRule(r: CaRuleItem): void {
  closeRuleMenu()
  if (isCloudOnly(r)) return // 仅云端行：本地无实体，删除无意义（先一键拉取再删）
  window.api?.TcpSend('MainGui', 'DelCodeAuditRule', '', '',
    JSON.stringify({ CommandA: 'DelCodeAuditRule', Data: { Id: r.Id } }))
}
function copyBuiltin(r: CaRuleItem): void {
  window.api?.TcpSend('MainGui', 'CopyBuiltinCodeAuditRule', '', '',
    JSON.stringify({ CommandA: 'CopyBuiltinCodeAuditRule', Data: { Id: r.Id } }))
}
function ruleNameOf(ide: string): string {
  const r = ruleList.value.find(x => x.RuleIde === ide)
  return r ? ruleDisplayName(r) : ide
}

// ---- 误报（抑制）规则页签 ----
const suppressFilterText = ref('')
// 视图筛选（右键菜单）：显示全部 / 仅显示云端规则（本地条目不显示、"本地和云端都有"的也不显示）
const suppressViewFilter = ref<'all' | 'cloud'>('all')
/** 视图筛选统一入口（右键菜单调用后必须关菜单，否则菜单会挂在已切换的列表上） */
function setSuppressView(v: 'all' | 'cloud'): void {
  suppressViewFilter.value = v
  closeSuppressMenu()
}
const editingSuppress = ref<CaSuppressItem | null>(null)

// ── 误报原因多语言（2026-09-27）：与规则编辑器共用 editLang/editLangOptions ──
// cn=基准语言存 Reason 默认列；其它语言存误报规则 I18n JSON（{reason:{en:...}}，同规则 I18n 形状）。
// 控制器「审计结果标记误报（自动生成）」的规则也带 en 翻译，展示侧按界面语言取。
const suppressI18nObj = ref<CaRuleI18nMap>({})
const reasonModel = computed<string>({
  get: () => {
    if (!editingSuppress.value) return ''
    if (isBaseLang.value) return editingSuppress.value.Reason || ''
    return suppressI18nObj.value['reason']?.[editLang.value] || ''
  },
  set: (v: string) => {
    if (!editingSuppress.value) return
    if (isBaseLang.value) {
      editingSuppress.value.Reason = v
      return
    }
    if (!suppressI18nObj.value['reason'] || typeof suppressI18nObj.value['reason'] !== 'object') {
      suppressI18nObj.value['reason'] = {}
    }
    suppressI18nObj.value['reason'][editLang.value] = v
  },
})
// 非基准语言的占位符：显示中文原因内容
const reasonPlaceholder = computed(() => {
  if (isBaseLang.value) return t('CaAudit.Field.ShowInReport')
  return editingSuppress.value?.Reason || t('CaAudit.Field.ShowInReport')
})
// 列表/搜索用的原因本地化显示
function suppressReasonOf(sp: CaSuppressItem): string {
  return localizedRuleText(parseRuleI18n(sp.I18n), 'reason', sp.Reason, locale.value)
}
const suppressKeyword = ref('')
const hashPreview = ref('')
const suppressPage = ref(1)
const suppressPageSize = ref(20)

const filteredSuppressList = computed<CaSuppressItem[]>(() => {
  const kw = suppressFilterText.value.trim().toLowerCase()
  // 仅显示云端规则 = 只留"云端有、本地没有"的行（本地条目与"两边都有"的一律不显示）
  const base = suppressViewFilter.value === 'cloud'
    ? suppressList.value.filter(sp => sp.CloudOnly === true)
    : suppressList.value
  if (!kw) return base
  return base.filter(sp =>
    (sp.Pattern || '').toLowerCase().includes(kw) || (sp.FileName || '').toLowerCase().includes(kw) ||
    (sp.Reason || '').toLowerCase().includes(kw) || suppressReasonOf(sp).toLowerCase().includes(kw) || ruleNameOf(sp.RuleIde).toLowerCase().includes(kw))
})
const suppressPages = computed(() => Math.max(1, Math.ceil(filteredSuppressList.value.length / suppressPageSize.value)))
const pagedSuppressList = computed<CaSuppressItem[]>(() => {
  const start = (suppressPage.value - 1) * suppressPageSize.value
  return filteredSuppressList.value.slice(start, start + suppressPageSize.value)
})
watch([suppressFilterText, suppressViewFilter, suppressPageSize], () => { suppressPage.value = 1 })

// ---- 误报列表勾选（分享用；按本地主键 Id 记录）----
const suppressChecked = ref<string[]>([])

/** 本页可勾选行（「仅云端」行无本地实体，不参与勾选/批量操作） */
const checkablePageSuppress = computed<CaSuppressItem[]>(() => pagedSuppressList.value.filter(sp => !isCloudOnly(sp)))

/** 本页是否已全选（与规则表同口径：只覆盖当前页） */
const isAllSuppressChecked = computed(() => {
  const page = checkablePageSuppress.value
  return page.length > 0 && page.every(sp => suppressChecked.value.includes(sp.Id))
})

function toggleSuppressRow(id: string): void {
  const next = new Set(suppressChecked.value)
  next.has(id) ? next.delete(id) : next.add(id)
  suppressChecked.value = Array.from(next)
}

function toggleAllSuppress(e: Event): void {
  const on = (e.target as HTMLInputElement).checked
  const pageIds = checkablePageSuppress.value.map(sp => sp.Id)
  const next = new Set(suppressChecked.value)
  if (on) pageIds.forEach(id => next.add(id))
  else pageIds.forEach(id => next.delete(id))
  suppressChecked.value = Array.from(next)
}

/** 右键菜单里的「全选本页」（复用同一开关：已全选则取消） */
function toggleAllSuppressOnPage(): void {
  const page = checkablePageSuppress.value
  const allOn = page.length > 0 && page.every(sp => suppressChecked.value.includes(sp.Id))
  const pageIds = page.map(sp => sp.Id)
  const next = new Set(suppressChecked.value)
  if (allOn) pageIds.forEach(id => next.delete(id))
  else pageIds.forEach(id => next.add(id))
  suppressChecked.value = Array.from(next)
  closeSuppressMenu()
}

// ---- 误报规则右键菜单 ----
const suppressMenu = ref<{ show: boolean; x: number; y: number; item: CaSuppressItem | null }>({ show: false, x: 0, y: 0, item: null })
function openSuppressMenu(e: MouseEvent, sp: CaSuppressItem): void {
  const mw = 320
  const mh = 340
  suppressMenu.value = {
    show: true,
    x: Math.min(e.clientX, window.innerWidth - mw - 8),
    y: Math.min(e.clientY, window.innerHeight - mh - 8),
    item: sp,
  }
}
function closeSuppressMenu(): void {
  suppressMenu.value.show = false
}

// ── 误报右键菜单各项入口（统一"先关菜单再动作"，并对「仅云端」行早退，同规则列表）──
function ctxEditSuppress(): void {
  const sp = suppressMenu.value.item
  closeSuppressMenu()
  if (!sp || isCloudOnly(sp)) return
  editSuppress(sp)
}
function ctxDelSuppress(): void {
  const sp = suppressMenu.value.item
  closeSuppressMenu()
  if (!sp || isCloudOnly(sp)) return
  delSuppress(sp)
}

// ---- 分享误报规则到 TestSecVulnService ----
// 说明：控制器侧会先与云端已归档条目按「命中语义键」(RuleIde+MatchType+Pattern) 本地去重
// （重复的自动过滤），云端提交接口再做一次权威去重。GUI 只传本地主键 Id，键由控制器算。
// 登录态由控制器持有；激活码无效/过期时回包 needLogin，登录后自动重试本次分享。
const pendingCaSuppressShare = ref<{ ids: string[]; all: boolean } | null>(null)

function doShareCaSuppress(ids: string[], all: boolean): void {
  const payload = { CommandA: 'ShareCaSuppressRulesToCloud', Data: { Ids: ids, All: all } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

function ctxShareCaSuppress(all: boolean): void {
  const ids = all ? [] : suppressChecked.value.slice()
  closeSuppressMenu()
  if (!all && ids.length === 0) {
    $alert.warning(t('CaAudit.Action.ShareToCloud'), t('CaAudit.Alert.SelectSuppressToShare'))
    return
  }
  pendingCaSuppressShare.value = { ids, all }
  doShareCaSuppress(ids, all)
  $alert.info(t('CaAudit.Action.ShareToCloud'), t('CaAudit.Alert.RuleSubmitting'), 3000)
}

function handleShareCaSuppressResult(payload: any): void {
  const d = payload || {}
  const title = t('CaAudit.Action.ShareToCloud')
  if (d.needLogin) {
    eventBus.emit('open-user-center')
    $alert.warning(title, t('CaAudit.Alert.LoginRequired'))
    return
  }
  if (d.success) {
    pendingCaSuppressShare.value = null
    if (d.duplicated || (d.submitted || 0) === 0) {
      $alert.info(title, t('CaAudit.Alert.SuppressAllDuplicated', { n: d.skipped || 0 }), 5000)
    } else {
      $alert.success(title, t('CaAudit.Alert.SuppressSubmitted', { n: d.submitted || 0, skip: d.skipped || 0 }), 5000)
    }
    return
  }
  const detail = (d.errors || []).length ? String.fromCharCode(10) + (d.errors || []).slice(0, 5).join(String.fromCharCode(10)) : ''
  $alert.error(title, (d.message || d.error || t('CaAudit.Alert.ShareFailed')) + detail, 6000)
}

function onCaSuppressUserCenterLoggedIn(): void {
  const pending = pendingCaSuppressShare.value
  if (!pending) return
  doShareCaSuppress(pending.ids, pending.all)
}

// 作用规则：可搜索下拉（规则量大时按名称/IDE 过滤）。名称匹配含本地化名：
// 规则名唯一事实源是默认列（cn），I18n JSON 存其它语言翻译——英文界面下输入英文规则名
// 也要能搜到（本地化名经 ruleDisplayName/localizedRuleText 现算，跟随当前软件语言）
const suppressRuleQuery = ref('')
const suppressRuleDrop = ref(false)
const suppressRuleOptions = computed<CaRuleItem[]>(() => {
  const kw = suppressRuleQuery.value.trim().toLowerCase()
  const base = kw
    ? leafRules.value.filter(r => r.Name.toLowerCase().includes(kw) || r.RuleIde.toLowerCase().includes(kw) ||
        ruleDisplayName(r).toLowerCase().includes(kw))
    : leafRules.value
  return base.slice(0, 30)
})
function onSuppressRuleBlur(): void {
  // 延迟关闭以允许 mousedown 选中
  setTimeout(() => { suppressRuleDrop.value = false }, 150)
}
function pickSuppressRule(opt: CaRuleItem): void {
  if (editingSuppress.value) editingSuppress.value.RuleIde = opt.RuleIde
  suppressRuleQuery.value = ruleDisplayName(opt)
  suppressRuleDrop.value = false
}

const suppressPatternLabel = computed(() => {
  switch (editingSuppress.value?.MatchType) {
    case 'path': return t('CaAudit.Label.PathRegex')
    case 'fileGlob': return t('CaAudit.Label.FileGlob')
    case 'function': return t('CaAudit.Label.FunctionRegex')
    case 'lineContent': return t('CaAudit.Label.LineRegex')
    default: return t('CaAudit.Field.MatchValue')
  }
})
const suppressPatternPlaceholder = computed(() => {
  switch (editingSuppress.value?.MatchType) {
    case 'path': return t('CaAudit.Ph.ExamplePathRegex')
    case 'fileGlob': return t('CaAudit.Ph.ExampleFileGlob')
    case 'function': return t('CaAudit.Ph.ExampleFuncRegex')
    case 'lineContent': return t('CaAudit.Ph.ExampleLineRegex')
    default: return ''
  }
})

function loadSuppress(): void {
  window.api?.TcpSend('MainGui', 'GetCodeAuditSuppressList', '', '',
    JSON.stringify({ CommandA: 'GetCodeAuditSuppressList', Data: {} }))
}
function openNewSuppress(): void {
  editingSuppress.value = { Id: '', RuleIde: '', MatchType: 'contentHash', Pattern: '', FileName: '', Reason: '', I18n: '', Enabled: true, Sort: 0, CreateTime: '' }
  suppressI18nObj.value = {}
  suppressKeyword.value = ''
  hashPreview.value = ''
  suppressRuleQuery.value = ''
}
// 右键规则 → 新增误报规则（作用规则自动预选该规则）
function openNewSuppressFor(rule: CaRuleItem): void {
  editingSuppress.value = { Id: '', RuleIde: rule.RuleIde, MatchType: 'contentHash', Pattern: '', FileName: '', Reason: '', I18n: '', Enabled: true, Sort: 0, CreateTime: '' }
  suppressI18nObj.value = {}
  suppressKeyword.value = ''
  hashPreview.value = ''
  suppressRuleQuery.value = rule.Name
  closeRuleMenu()
  activeTab.value = 'suppress'
}
function editSuppress(sp: CaSuppressItem): void {
  if (isCloudOnly(sp)) return // 仅云端行：本地无实体，先一键拉取
  editingSuppress.value = { ...sp }
  suppressI18nObj.value = parseRuleI18n(sp.I18n)
  suppressKeyword.value = ''
  hashPreview.value = sp.MatchType === 'contentHash' ? (sp.Pattern || '').slice(0, 16) + '…' : ''
  suppressRuleQuery.value = sp.RuleIde ? ruleNameOf(sp.RuleIde) : t('CaAudit.Scope.GlobalWord')
}
watch(suppressKeyword, async (kw) => {
  if (!editingSuppress.value || editingSuppress.value.MatchType !== 'contentHash' || !kw.trim()) {
    hashPreview.value = ''
    return
  }
  hashPreview.value = await computeContentHash(kw)
})
// contentHash：规范化（trim + 连续空白折叠）后 SHA-256，与 AiAgent 引擎 auditContentHash 约定一致
async function computeContentHash(kw: string): Promise<string> {
  const norm = kw.trim().replace(/\s+/g, ' ')
  const buf = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(norm))
  return Array.from(new Uint8Array(buf)).map(b => b.toString(16).padStart(2, '0')).join('')
}
async function saveSuppress(): Promise<void> {
  const sp = editingSuppress.value
  if (!sp) return
  if (sp.MatchType === 'contentHash') {
    if (!suppressKeyword.value.trim()) { void $alert(t('CaAudit.Alert.NeedKeywords')); return }
    sp.Pattern = await computeContentHash(suppressKeyword.value)
  }
  if (!sp.Pattern) { void $alert(t('CaAudit.Alert.MatchValueRequired')); return }
  sp.I18n = serializeRuleI18n(suppressI18nObj.value) // 多语言原因回写（全空则清空该 JSON）
  window.api?.TcpSend('MainGui', 'SaveCodeAuditSuppress', '', '',
    JSON.stringify({ CommandA: 'SaveCodeAuditSuppress', Data: sp }))
}
function saveSuppressQuick(sp: CaSuppressItem): void {
  window.api?.TcpSend('MainGui', 'SaveCodeAuditSuppress', '', '',
    JSON.stringify({ CommandA: 'SaveCodeAuditSuppress', Data: sp }))
}
function delSuppress(sp: CaSuppressItem): void {
  if (isCloudOnly(sp)) return // 仅云端行：本地无实体，删除无意义（先一键拉取再删）
  window.api?.TcpSend('MainGui', 'DelCodeAuditSuppress', '', '',
    JSON.stringify({ CommandA: 'DelCodeAuditSuppress', Data: { Id: sp.Id } }))
  suppressList.value = suppressList.value.filter(x => x.Id !== sp.Id)
}

// ─── 一键拉取云端规则（2026-10-11）──────────────────────────
// 控制器侧 PullCloudCaRules / PullCloudCaSuppressRules = 强制同步（忽略版本哈希比对）
// → 与本地按 RuleIde / 命中语义键合并（只增不删）→ 有新增时广播全部 AiAgent。
// GUI 无论有无新增都重拉一次列表：「来源」列标记依赖云端归档缓存，
// 缓存可能正好在这轮拉取里被刷新（拉完才能看到"云端"胶囊）。
const pullingCaRules = ref<boolean>(false)
const pullingCaSuppress = ref<boolean>(false)
/** 兜底定时器：控制器不可达/未登录时不会回包，避免按钮永久卡在"拉取中" */
let pullRuleTimeout: number | null = null
let pullSuppressTimeout: number | null = null

function clearPullTimeouts(): void {
  if (pullRuleTimeout !== null) { window.clearTimeout(pullRuleTimeout); pullRuleTimeout = null }
  if (pullSuppressTimeout !== null) { window.clearTimeout(pullSuppressTimeout); pullSuppressTimeout = null }
}

/** 发一条拉取指令；无 TcpSend 绑定时提示并返回 false */
function doPullCloud(command: string): boolean {
  if (!window.api?.TcpSend) {
    $alert.error(t('CaAudit.Action.PullCloud'), t('CaAudit.Alert.NoApi'))
    return false
  }
  const payload = { CommandA: command, Data: {} }
  // Command3 传空串：与保存/分享一致，控制器自己负责广播，不让 TCP 层把原始载荷中继给节点
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
  return true
}

function ctxPullCaRules(): void {
  closeRuleMenu()
  const title = t('CaAudit.Action.PullCloud')
  if (pullingCaRules.value) { $alert.info(title, t('CaAudit.Alert.PullBusy'), 2000); return }
  if (!doPullCloud('PullCloudCaRules')) return
  pullingCaRules.value = true
  $alert.info(title, t('CaAudit.Alert.Pulling'), 3000)
  if (pullRuleTimeout !== null) window.clearTimeout(pullRuleTimeout)
  pullRuleTimeout = window.setTimeout(() => { pullingCaRules.value = false; pullRuleTimeout = null }, 30000)
}

function ctxPullCaSuppress(): void {
  closeSuppressMenu()
  const title = t('CaAudit.Action.PullCloud')
  if (pullingCaSuppress.value) { $alert.info(title, t('CaAudit.Alert.PullBusy'), 2000); return }
  if (!doPullCloud('PullCloudCaSuppressRules')) return
  pullingCaSuppress.value = true
  $alert.info(title, t('CaAudit.Alert.Pulling'), 3000)
  if (pullSuppressTimeout !== null) window.clearTimeout(pullSuppressTimeout)
  pullSuppressTimeout = window.setTimeout(() => { pullingCaSuppress.value = false; pullSuppressTimeout = null }, 30000)
}

/** 拉取结果回包（两个列表共用文案）；done = 拉完列表刷新（来源标记依赖归档缓存） */
function handlePullCloudResult(payload: any, done: () => void): void {
  const d = payload || {}
  const title = t('CaAudit.Action.PullCloud')
  if (d.success) {
    if ((d.added || 0) > 0) {
      $alert.success(title, t('CaAudit.Alert.PullDone', { n: d.added || 0, total: d.total || 0 }), 5000)
    } else {
      $alert.info(title, t('CaAudit.Alert.PullNoChange', { total: d.total || 0 }), 5000)
    }
  } else {
    $alert.error(title, d.error || t('CaAudit.Alert.PullFailed'), 6000)
  }
  done()
}

function handlePullCaRuleResult(payload: any): void {
  if (pullRuleTimeout !== null) { window.clearTimeout(pullRuleTimeout); pullRuleTimeout = null }
  pullingCaRules.value = false
  handlePullCloudResult(payload, loadRules)
}
function handlePullCaSuppressResult(payload: any): void {
  if (pullSuppressTimeout !== null) { window.clearTimeout(pullSuppressTimeout); pullSuppressTimeout = null }
  pullingCaSuppress.value = false
  handlePullCloudResult(payload, loadSuppress)
}

// ---- tcpBus 订阅（fan-out 全量广播：每个回调必须按 c2 过滤；data 用 parseData 解包 .Data） ----
let offs: Array<() => void> = []
function unwrap<T>(data: unknown): T | null {
  const body = tcpBus.parseData(data) as { Data?: T } | null
  return (body?.Data ?? null) as T | null
}
onMounted(() => {
  offs.push(tcpBus.on('GetCodeAuditRuleTreeResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'GetCodeAuditRuleTreeResult') return
    const d = unwrap<{ Success?: boolean; Message?: string; List?: CaRuleItem[] }>(data)
    if (d && d.Success === false) {
      // 列表查询失败要可见（如表结构缺列），不能静默显示为空
      void $alert.error?.(t('CaAudit.Alert.LoadFailed'), d.Message || '', 6000)
    }
    ruleList.value = d?.List ?? []
    console.log('[CodeAuditPanel] 规则列表已刷新:', ruleList.value.length, '条')
  }, false))
  offs.push(tcpBus.on('SaveCodeAuditRuleResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'SaveCodeAuditRuleResult') return
    const d = unwrap<{ Success?: boolean; Message?: string }>(data)
    if (d?.Success) {
      void $alert.success?.(t('common.saveSuccess'), t('CaAudit.Alert.ShownInList'), 2000)
      closeEditor() // 保存成功自动回到列表，立刻可见
    } else {
      void $alert.error?.(t('common.saveFailed'), d?.Message || '', 5000)
    }
    loadRules()
  }, false))
  offs.push(tcpBus.on('DelCodeAuditRuleResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'DelCodeAuditRuleResult') return
    const d = unwrap<{ Success?: boolean; Message?: string }>(data)
    if (!d?.Success) void $alert.error?.(t('CaAudit.Alert.DeleteFailed'), d?.Message || '', 5000)
    else void $alert.success?.(t('CaAudit.Alert.DeleteSuccess'), '', 1500)
    if (editing.value) closeEditor()
    loadRules()
  }, false))
  offs.push(tcpBus.on('CopyBuiltinCodeAuditRuleResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'CopyBuiltinCodeAuditRuleResult') return
    const d = unwrap<{ Success?: boolean; Rule?: CaRuleItem }>(data)
    if (d?.Success && d.Rule) {
      beginEdit(d.Rule)
      activeTab.value = 'editor'
      void $alert.success?.(t('CaAudit.Alert.CopiedAsCustom'), '', 2000)
    }
    loadRules()
  }, false))
  offs.push(tcpBus.on('GetCodeAuditSuppressListResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'GetCodeAuditSuppressListResult') return
    const d = unwrap<{ Success?: boolean; Message?: string; List?: CaSuppressItem[] }>(data)
    if (d && d.Success === false) {
      // 列表查询失败要可见（如老库缺 I18n 列），不能静默显示为空列表误导"没有误报规则"
      void $alert.error?.(t('CaAudit.Alert.LoadFailed'), d.Message || '', 6000)
    }
    if (d?.List) {
      suppressList.value = d.List
      // 列表刷新会替换整张表：清理已不存在行的勾选，避免勾选指向幽灵行
      const alive = new Set(suppressList.value.map(x => x.Id))
      suppressChecked.value = suppressChecked.value.filter(id => alive.has(id))
    }
  }, false))
  // 分享结果单独订阅且不回放历史（一次性事件，回放会重复弹旧结果）
  offs.push(tcpBus.on('ca_suppress_share_result', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'ShareCaSuppressRulesToCloudResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'ShareCaSuppressRulesToCloudResult') return
    handleShareCaSuppressResult(body.Data)
  }, false))
  offs.push(tcpBus.on('SaveCodeAuditSuppressResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'SaveCodeAuditSuppressResult') return
    const d = unwrap<{ Success?: boolean; Message?: string }>(data)
    if (d?.Success) {
      editingSuppress.value = null
      void $alert.success?.(t('common.saveSuccess'), '', 1500)
    } else {
      void $alert.error?.(t('common.saveFailed'), d?.Message || '', 5000)
    }
    loadSuppress()
  }, false))
  offs.push(tcpBus.on('DelCodeAuditSuppressResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'DelCodeAuditSuppressResult') return
    loadSuppress()
  }, false))
  void loadEditLanguages() // 编辑语言清单（与「关于 → 软件语言」同源）
  loadRules()
  loadSuppress()
  // 分享结果单独订阅且不回放历史（见 handleShareCaRuleResult 注释）
  offs.push(tcpBus.on('ca_rule_share_result', (c1: any, c2: any, c3: any, c4: any, src: any, data: any) => {
    if (c2 !== 'ShareCodeAuditRulesToCloudResult') return
    // 该指令的回包是 {CommandA, Data} 两层包裹（控制器 wasmGuiSend 统一封装）
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'ShareCodeAuditRulesToCloudResult') return
    handleShareCaRuleResult(body.Data)
  }, false))
  // 一键拉取结果单独订阅且不回放历史（一次性事件，切 tab 时不该重复弹旧结果）
  offs.push(tcpBus.on('ca_rule_pull_result', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'PullCloudCaRulesResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'PullCloudCaRulesResult') return
    handlePullCaRuleResult(body.Data)
  }, false))
  offs.push(tcpBus.on('ca_suppress_pull_result', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'PullCloudCaSuppressRulesResult') return
    const body = tcpBus.parseData(data) as { CommandA?: string; Data?: any } | null
    if (!body || body.CommandA !== 'PullCloudCaSuppressRulesResult') return
    handlePullCaSuppressResult(body.Data)
  }, false))
  eventBus.on('user-center-logged-in', onCaRuleUserCenterLoggedIn)
  eventBus.on('user-center-logged-in', onCaSuppressUserCenterLoggedIn)
})
onUnmounted(() => {
  offs.forEach(f => f()); offs = []
  eventBus.off('user-center-logged-in', onCaRuleUserCenterLoggedIn)
  eventBus.off('user-center-logged-in', onCaSuppressUserCenterLoggedIn)
  // 卸载时必须清兜底定时器（否则组件销毁后仍可能写已失效的 ref）
  clearPullTimeouts()
})
</script>

<style src="@/components/css/CodeAuditPanel.css" scoped></style>
