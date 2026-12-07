<!-- CodeAuditResultPanel.vue - 代码审计结果查看（2026-08-30 方案二重构，对齐扫描结果风格）
     打开方式：任务列表右键「查看代码审计结果」→ App.vue 生成动态 tab（4000+ 序号），每个任务一个实例，可同时打开多个、可关闭。
     布局对齐 ScanResult：左侧 筛选条（级别/状态/置信度，默认排除误报与已忽略）+ 任务>漏洞>文件 三级树；
           右侧 按钮式页签（高亮代码块 / 漏洞详情），树与右侧之间可拖拽调宽。
     树右键菜单：刷新 / 导出 HTML、Markdown 报告 / 批量标记（确认为漏洞、误报、忽略）。
     通信：全部走 tcpBus，回调按 c2 过滤 + tcpBus.parseData 解包（控制器回包 = {CommandA,TaskIde,Data}）；
           多实例并存，回包按本实例 TaskIde 归属过滤，避免串数据。 -->
<template>
  <div class="car-panel">
    <!-- 顶部工具条：置信度 / 审计轮次 / 对比（级别与状态过滤用左侧 FilterBar，对齐扫描结果） -->
    <div class="car-topbar">
      <select v-model.number="confMin" class="car-select" :title="$t('CaResult.Toolbar.ConfMin')">
        <option :value="0">{{ $t('CaResult.Toolbar.AllConfidence') }}</option>
        <option :value="80">{{ $t('CaResult.Conf.Gte80') }}</option>
        <option :value="60">{{ $t('CaResult.Conf.Gte60') }}</option>
        <option :value="40">{{ $t('CaResult.Conf.Gte40') }}</option>
      </select>
      <template v-if="myScans.length > 1">
        <select class="car-select" :value="currentScanId" :title="$t('CaResult.Toolbar.ScanRound')"
                @change="onScanRoundChange(($event.target as HTMLSelectElement).value)">
          <option v-for="sc in myScans" :key="sc.Id" :value="sc.Id">
            轮次 {{ sc.CreateTime || sc.Id.slice(0, 10) }}（{{ sc.TotalFindings }} 条）
          </option>
        </select>
        <!-- 历史批次对比（2026-09-14 重做）：可任选两个审计批次做增量对比；
             「与上一轮对比」保留为一键快捷方式。关闭按钮在下方结果条上。 -->
        <div class="car-cmp">
          <template v-if="!cmp.active">
            <span class="car-cmp-label">{{ $t('CaResult.Compare.Title') }}</span>
            <select class="car-select car-cmp-sel" v-model="cmp.baseScanId" :title="$t('CaResult.Compare.BaseScan')">
              <option value="">{{ $t('CaResult.Compare.BaseScanPlaceholder') }}</option>
              <option v-for="sc in myScans" :key="'b' + sc.Id" :value="sc.Id">{{ scanLabel(sc) }}</option>
            </select>
            <span class="car-cmp-arrow">→</span>
            <select class="car-select car-cmp-sel" v-model="cmp.targetScanId" :title="$t('CaResult.Compare.TargetScan')">
              <option value="">{{ $t('CaResult.Compare.TargetScanPlaceholder') }}</option>
              <option v-for="sc in myScans" :key="'t' + sc.Id" :value="sc.Id">{{ scanLabel(sc) }}</option>
            </select>
            <button class="car-cmp-btn" :disabled="cmp.loading || !cmp.baseScanId || !cmp.targetScanId || cmp.baseScanId === cmp.targetScanId" @click="startCompare">
              {{ cmp.loading ? $t('CaResult.Compare.InProgress') : $t('CaResult.Compare.Start') }}
            </button>
            <button class="car-cmp-btn ghost" :disabled="cmp.loading || myScans.length < 2" :title="$t('CaResult.Compare.OneClick')" @click="compareWithPrev">{{ $t('CaResult.Compare.WithPrev') }}</button>
          </template>
          <template v-else>
            <!-- 对比结果条：顶部突出"新增数量"，✕ 关闭对比 -->
            <span class="car-cmp-tag new" :title="'对比：' + scanLabelById(cmp.baseScanId) + ' → ' + scanLabelById(cmp.targetScanId) + '；' + cmp.strategy">
              <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
              新增 {{ cmp.newCount }}
            </span>
            <span class="car-cmp-tag fixed" :title="'基准批次独有、对比批次已不存在的缺陷数'">已消失 {{ cmp.fixedCount }}</span>
            <span class="car-cmp-tag keep" :title="'两批次都能匹配上的缺陷（含位置变化）'">未变 {{ cmp.unchanged }}</span>
            <span v-if="cmp.movedCount > 0" class="car-cmp-tag moved" :title="'匹配上但文件/行号发生变化（代码挪动，漏洞点仍在）'">位置变化 {{ cmp.movedCount }}</span>
            <label class="car-cmp-only" :title="$t('CaResult.Compare.OnlyNewDefects')">
              <input type="checkbox" v-model="cmp.onlyNew" /> {{ $t('CaResult.Filter.OnlyNew') }}
            </label>
            <button class="car-cmp-close" :title="$t('CaResult.Compare.Close')" @click="closeCompare">
              <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
            </button>
          </template>
        </div>
      </template>
      <span class="car-spacer"></span>
      <span class="car-total" :title="'原始命中 ' + filteredFindings.length + ' 条，按 规则+文件+行 去重后 ' + displayFindings.length + $t('AiChat.Label.Count')">
        <template v-if="cmp.active">
          <span class="car-cmp-newtop" :title="'本批次新增缺陷数量（' + cmp.strategy + '）'">{{ $t('CaResult.Compare.New') }} {{ cmp.newCount }} {{ $t('AiChat.Label.Count') }}</span>
          · 当前批次共 {{ displayFindings.length }} {{ $t('AiChat.Label.Count') }}<template v-if="cmp.onlyNew">{{ $t('CaResult.Compare.OnlyNewParen') }}</template>
        </template>
        <template v-else>
          共 {{ displayFindings.length }} {{ $t('AiChat.Label.Count') }}<template v-if="filteredFindings.length !== displayFindings.length">（原始 {{ filteredFindings.length }}）</template><template v-if="findingsAll.length < findingsTotal"> · 已加载 {{ findingsAll.length }}/{{ findingsTotal }}</template>
        </template>
      </span>
    </div>

    <div class="car-main">
      <!-- 左侧：任务>漏洞>文件 树 + 当前文件发现列表 -->
      <div class="car-left"
           :style="{ width: leftWidth + 'px', minWidth: leftWidth + 'px', maxWidth: leftWidth + 'px' }">
        <!-- 过滤器（复用扫描结果 FilterBar）：默认选中四个等级，误报/已忽略默认不显示 -->
        <FilterBar
            :active-filters="activeFilters"
            :options="caFilterOptions"
            @update:active-filters="activeFilters = $event"
            @remove-filter="removeFilter"
            @clear-filters="clearFilters"
        />
        <!-- 滚动容器：虚拟滚动（2026-09-14）——只渲染视口内的行，
             累计加载上千条并全部展开时不再因 DOM 行数过万而卡顿。
             根节点固定在容器顶部（sticky），不参与虚拟化。 -->
        <div class="car-filetree" ref="treeScrollEl" @scroll.passive="onTreeScroll" @contextmenu.prevent="openCtxMenu($event, 'root')">
          <!-- 根节点：任务名称 -->
          <div class="car-tree-node task-root" @click="rootOpen = !rootOpen">
            <span class="car-caret">{{ rootOpen ? '▾' : '▸' }}</span>
            <span class="car-taskname">{{ taskDisplayName }}</span>
            <span class="car-count">{{ displayFindings.length }}</span>
          </div>
          <template v-if="rootOpen">
            <!-- 虚拟滚动占位：外层撑出真实滚动高度，内层按窗口偏移平移（行高固定见 virtualList.TREE_ROW_H） -->
            <div class="car-vlist" :style="{ height: treeWindow.totalHeight + 'px' }">
              <div class="car-vlist-inner" :style="{ transform: 'translateY(' + treeWindow.offsetTop + 'px)' }">
                <!-- 二级节点：漏洞（按规则聚合，取最高等级徽标）。
                     2026-09-16：AI 判定**改展示分布**（POC成功 1 / 验证未成功 9），不再取单一代表标签——
                     该节点是「一个漏洞名下多条发现」的聚合体，组内既有构建成功又有失败时，
                     单标签（取优先级最高者）必然覆盖并存事实。每类各多少条才是准确的表达。
                     单条判定的全称标签仍在四级「当前文件发现」项上；右键菜单仍带整体判定提示。 -->
                <template v-for="row in visibleTreeRows" :key="row.key">
                  <div v-if="row.kind === 'vuln'" class="car-tree-node vuln car-vrow"
                       @click="toggleVuln(row.vuln)"
                       @contextmenu.prevent.stop="openCtxMenu($event, 'vuln', row.vuln)">
                    <span class="car-caret">{{ row.vuln.open ? '▾' : '▸' }}</span>
                    <!-- 漏洞层图标：按规则名关键字自动识别（复用 vulnIcon 工具表，中英文均可命中） -->
                    <svg class="car-rule-ico" :class="'icon-vuln-' + vulnIconKind(row.vuln.name)" viewBox="0 0 24 24"
                         fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"
                         v-html="vulnIconSvg(row.vuln.name)"></svg>
                    <span class="car-badge" :class="'lv' + row.vuln.worst">{{ levelText(row.vuln.worst) }}</span>
                    <span class="car-vulnname" :title="row.vuln.name">{{ row.vuln.name }}</span>
                    <span v-if="cmp.active && vulnHasNew(row.vuln)" class="car-newtag" :title="$t('CaResult.Hint.VulnHasNew')">{{ $t('CaResult.Compare.New') }}</span>
                    <!-- 判定分布：每类一个 chip（最多 2 个 + `+N` 折叠），tooltip 始终给全称明细；
                         纯待验证时不渲染（见工具函数注释）。 -->
                    <span v-if="row.vuln.verdictDist.length" class="car-vdist"
                          :title="'AI 判定分布（本漏洞下全部 ' + row.vuln.count + ' 条去重发现，不是当前选中条目）：' + formatVerdictDistribution(row.vuln.verdictDist) + '；点选具体条目看它自身的报文'">
                      <span v-for="d in row.vuln.verdictView.shown" :key="d.cls"
                            class="car-vdist-chip" :class="d.cls">{{ d.short }}<b>{{ d.count }}</b></span>
                      <span v-if="row.vuln.verdictView.moreCats" class="car-vdist-chip more"
                            :title="'另有 ' + row.vuln.verdictView.moreCats + ' 类判定，共 ' + row.vuln.verdictView.moreCount + ' 条（悬停看完整分布）'">+{{ row.vuln.verdictView.moreCats }}</span>
                    </span>
                    <span class="car-count">{{ row.vuln.count }}</span>
                  </div>
                  <!-- 三级节点：文件 -->
                  <div v-else class="car-tree-node file car-vrow"
                       :class="{ active: selectedVulnKey === row.vuln.ruleIde && selectedPath === row.file.path }"
                       @click="selectFile(row.vuln, row.file)"
                       @contextmenu.prevent.stop="openCtxMenu($event, 'file', row.vuln, row.file)">
                    <!-- 文件图标：按扩展名给语言徽标（PHP/JS/PY/GO…），配色见 .ico-* -->
                    <svg class="car-lang-ico" :class="'ico-' + codeLangKind(row.file.name)" viewBox="0 0 24 24" aria-hidden="true">
                      <rect x="2.6" y="3.4" width="18.8" height="17.2" rx="3.6" fill="none" stroke="currentColor" stroke-width="1.5" opacity="0.4"/>
                      <text x="12" :y="codeLangLabel(row.file.name).length > 3 ? 15 : 15.2" text-anchor="middle"
                            :font-size="codeLangLabel(row.file.name).length > 3 ? 7 : 8.5" font-weight="700"
                            font-family="Consolas,Monaco,monospace" fill="currentColor">{{ codeLangLabel(row.file.name) }}</text>
                    </svg>
                    <span class="car-filename" :title="row.file.path">{{ row.file.name }}</span>
                    <span v-if="cmp.active && fileHasNew(row.vuln, row.file)" class="car-newtag" :title="$t('CaResult.Hint.FileHasNew')">{{ $t('CaResult.Compare.New') }}</span>
                    <span v-if="row.file.verdictDist.length" class="car-vdist"
                          :title="'AI 判定分布（本文件下全部 ' + row.file.count + ' 条去重发现，不是当前选中条目）：' + formatVerdictDistribution(row.file.verdictDist) + '；点选具体条目看它自身的报文'">
                      <span v-for="d in row.file.verdictView.shown" :key="d.cls"
                            class="car-vdist-chip" :class="d.cls">{{ d.short }}<b>{{ d.count }}</b></span>
                      <span v-if="row.file.verdictView.moreCats" class="car-vdist-chip more"
                            :title="'另有 ' + row.file.verdictView.moreCats + ' 类判定，共 ' + row.file.verdictView.moreCount + ' 条（悬停看完整分布）'">+{{ row.file.verdictView.moreCats }}</span>
                    </span>
                    <span class="car-count">{{ row.file.count }}</span>
                  </div>
                </template>
              </div>
            </div>
            <!-- 空状态：区分 加载中 / 未启用代码审计 / 无发现 / 被过滤 -->
            <!-- 分页加载（2026-09-14）：单轮审计可能上万条，整批下发会吃满带宽并让本面板卡死，
                 故按页追加；此处显示"已加载 X / 共 Y"与「查看更多」。 -->
            <div v-if="findingsHasMore || findingsTotal > findingsAll.length" class="car-tree-more">
              <button class="car-more-btn" :disabled="findingsLoading" @click="loadMoreFindings">
                <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>
                {{ findingsLoading ? $t('common.loadingDots') : $t('CaResult.Action.ViewMore') }}
              </button>
              <span class="car-more-tip">已加载 {{ findingsAll.length }} / 共 {{ findingsTotal }} {{ $t('AiChat.Label.Count') }}<template v-if="findingsHasMore">（剩余 {{ findingsTotal - findingsAll.length }}）</template></span>
            </div>
            <div v-if="vulnTree.length === 0" class="car-tree-empty">
              <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>
              </svg>
              <div class="car-tree-empty-title">{{ treeEmpty.title }}</div>
              <div v-if="treeEmpty.sub" class="car-tree-empty-sub">{{ treeEmpty.sub }}</div>
            </div>
          </template>
        </div>
        <!-- 当前文件的发现列表（去重后一条；同一文件多条命中时选择具体行） -->
        <div class="car-findinglist" v-if="selectedPath">
          <div class="car-list-title">当前文件发现（{{ fileFindings.length }}）</div>
          <div v-for="g in fileFindings" :key="g.key" class="car-finding-item"
               :class="{ active: selectedFinding && selectedFinding.Id === g.rep.Id, ['lv' + g.worstLevel]: true }"
               @click="selectFinding(g)"
               @contextmenu.prevent.stop="openCtxMenuFinding($event, g)">
            <div class="car-finding-line1">
              <span class="car-badge" :class="'lv' + g.worstLevel">{{ levelText(g.worstLevel) }}</span>
              <span class="car-finding-name" :title="g.variants.join(' / ')">{{ caRuleName(g.rep) }}</span>
              <span class="car-finding-line-no">L{{ g.rep.Line }}</span>
              <span v-if="g.count > 1" class="car-merged" :title="'已合并同一处代码的 ' + g.count + ' 条同类命中'">×{{ g.count }}</span>
            </div>
            <div class="car-finding-line2">
              <span class="car-conf">{{ $t('CaResult.Export.ConfidenceShort') }} {{ g.rep.Confidence || 50 }}</span>
              <span class="car-status" :class="'st-' + g.rep.Status">{{ statusText(g.rep.Status) }}</span>
              <span v-if="groupVerdict(g)" class="car-verdict" :class="groupVerdict(g)!.cls">{{ groupVerdict(g)!.label }}</span>
              <span v-if="isNewFinding(g.rep)" class="car-tag-new">{{ $t('CaResult.Compare.New') }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 拖拽分割条 -->
      <div class="resize-divider" @mousedown.prevent="startDrag">
        <div class="divider-line"></div>
      </div>

      <!-- 右侧：按钮式页签（高亮代码块 / 漏洞详情） -->
      <div class="car-right">
        <nav class="car-main-tabs">
          <button class="car-tab-btn" :class="{ active: mainTab === 'code' }" @click="mainTab = 'code'">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
            <span>{{ $t('CaResult.Tab.CodeHighlight') }}</span>
          </button>
          <button class="car-tab-btn" :class="{ active: mainTab === 'detail' }" @click="mainTab = 'detail'">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
            <span>{{ $t('CaResult.Tab.VulnDetail') }}</span>
          </button>
          <!-- 页签三：AI 审计结果（2026-09-13；放在「漏洞详情」右侧） -->
          <button class="car-tab-btn" :class="{ active: mainTab === 'aiResult' }" @click="mainTab = 'aiResult'">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 3.2l1.55 4.05L17.6 8.8l-4.05 1.55L12 14.4l-1.55-4.05L6.4 8.8l4.05-1.55L12 3.2z"/>
              <path d="M18.4 14.6l.72 1.88 1.88.72-1.88.72-.72 1.88-.72-1.88-1.88-.72 1.88-.72.72-1.88z"/>
            </svg>
            <span>{{ $t('CaResult.Detail.AiAuditResult') }}</span>
            <span v-if="aiVerdictInfo" class="car-tab-dot" :class="aiVerdictInfo.cls"></span>
          </button>
          <!-- 页签四：污点路径分析（2026-09-14；放在「AI审计结果」右侧） -->
          <button class="car-tab-btn" :class="{ active: mainTab === 'taintPath' }" @click="mainTab = 'taintPath'">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="5" cy="6" r="2.2"/>
              <circle cx="19" cy="6" r="2.2"/>
              <circle cx="12" cy="18" r="2.2"/>
              <path d="M6.6 7.3 10.7 16"/><path d="M17.4 7.3 13.3 16"/><path d="M7.2 6h9.6"/>
            </svg>
            <span>{{ $t('CaResult.Tab.TaintAnalysis') }}</span>
          </button>
        </nav>

        <!-- 页签一：高亮代码块 -->
        <div v-show="mainTab === 'code'" class="car-code-wrap">
          <div v-if="!selectedFinding" class="car-empty-state">{{ $t('CaResult.Empty.SelectFile') }}</div>
          <template v-else>
            <div class="car-hitheader" @click="infoCollapsed = !infoCollapsed">
              <span class="car-caret">{{ infoCollapsed ? '▸' : '▾' }}</span>
              <span class="car-badge" :class="'lv' + effLevel(selectedFinding)">{{ levelText(effLevel(selectedFinding)) }}</span>
              <span class="car-hitheader-name">{{ caRuleName(selectedFinding) }}</span>
              <span class="car-hitheader-meta">{{ selectedFinding.File }} : L{{ selectedFinding.Line }}</span>
              <span class="car-hitheader-meta">{{ selectedFinding.Language || $t('CaResult.Lang.General') }}</span>
              <span class="car-hitheader-meta">{{ $t('CaResult.Export.ConfidenceShort') }} {{ selectedFinding.Confidence || 50 }}</span>
              <span class="car-status" :class="'st-' + selectedFinding.Status">{{ statusText(selectedFinding.Status) }}</span>
            </div>
            <div class="car-code car-code-v" ref="codeBox">
              <!-- 只渲染可视行：大文件不再一次性建全部行 DOM（2026-10-21） -->
              <VirtualCodeViewer
                v-if="codeLines.length"
                ref="codeViewerRef"
                :lines="codeLines"
                :tokens="codeTokens"
                :hit-ranges="hitRangesByLine"
                :line-class="lineClasses"
                row-class="car-codeline"
              >
                <template #line-extra="{ lineNo }">
                  <!-- 污点路径胶囊：在该行内联标注「污染源 / 传播 / sink」经过点；
                       跨文件步骤显示「跨文件 文件名 › 函数名」（数据来自后端 TaintStep/TaintGraph）。 -->
                  <span v-if="taintStepsAt(lineNo).length" class="car-taint-lane">
                    <span v-for="(st, si) in taintStepsAt(lineNo)" :key="'t' + si"
                          class="car-taint-chip" :class="'tc-' + st.Kind" :title="taintTip(st)">
                      <i class="car-taint-dot"></i>{{ taintChipText(st) }}
                    </span>
                  </span>
                </template>
              </VirtualCodeViewer>
              <div v-if="codeLines.length === 0" class="car-empty">{{ codeError || $t('CaResult.Empty.CodeUnavailableParen') }}</div>
              <!-- 文件过大截断提示（2026-09-14）：>2MB 时控制器只回关注行附近上下文或文件头 -->
              <div v-if="codeTruncated" class="car-trunc-tip">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 9v4"/><path d="M12 17h.01"/><path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/></svg>
                <span>{{ codeTruncatedTip }}</span>
              </div>
            </div>
          </template>
        </div>

        <!-- 页签二：漏洞详情 -->
        <div v-show="mainTab === 'detail'" class="car-detail-page">
          <div v-if="!selectedFinding" class="car-empty-state">{{ $t('CaResult.Empty.SelectFindingDetail') }}</div>
          <div v-else class="car-detail-body">
            <!-- 头部卡片：等级（双击可改）+ 规则名 + 位置 + 状态/AI 判定 -->
            <div class="car-dhead">
              <div class="car-dhead-top">
                <span v-if="!levelEditing" class="car-level-badge" :class="'lv' + effLevel(selectedFinding)"
                      :title="$t('CaResult.Hint.DoubleClickLevelShort')" @dblclick.stop="startLevelEdit">{{ levelText(effLevel(selectedFinding)) }}</span>
                <select v-else ref="levelSelectEl" class="car-level-select" :value="effLevel(selectedFinding)"
                        @change="pickLevel" @blur="levelEditing = false">
                  <option v-for="lv in [4, 3, 2, 1]" :key="lv" :value="lv">{{ levelText(lv) }}（{{ lv }}）</option>
                </select>
                <span class="car-dhead-title" :title="caRuleName(selectedFinding)">{{ caRuleName(selectedFinding) }}</span>
                <span class="car-status" :class="'st-' + selectedFinding.Status">{{ statusText(selectedFinding.Status) }}</span>
                <span v-if="selectedVerdict" class="car-verdict" :class="selectedVerdict.cls">{{ selectedVerdict.label }}</span>
              </div>
              <div class="car-dhead-sub">
                <span class="car-dhead-file" :title="selectedFinding.File">{{ selectedFinding.File }}</span>
                <span class="car-dhead-ln">:L{{ selectedFinding.Line }}<template v-if="selectedFinding.EndLine > selectedFinding.Line">-{{ selectedFinding.EndLine }}</template></span>
                <span class="car-dhead-hint">{{ $t('CaResult.Hint.DoubleClickLevel') }}</span>
              </div>
            </div>

            <!-- 分区一：基本信息 -->
            <div class="car-dsec">
              <div class="car-dsec-title">{{ $t('CaResult.Detail.BasicInfo') }}</div>
              <div class="car-dgrid">
                <!-- 文件相对路径（2026-09-16 用户要求）：单独一行、占满两列。
                     文件路径较长（项目内相对路径可能很深），挤在半列里必然折行/被截断；
                     顶部 car-dhead 虽也显示路径，但那里是"标题式"展示且与行号混排，
                     信息区给出可完整阅读的一行更便于核对与复制。 -->
                <div class="car-dcell car-dcell-wide">
                  <span class="car-dk">{{ $t('CaResult.Fields.RelativePath') }}</span>
                  <span class="car-dv mono" :title="selectedFinding.File">{{ selectedFinding.File || '-' }}</span>
                </div>
                <div class="car-dcell"><span class="car-dk">{{ $t('CaResult.Fields.RuleId') }}</span><span class="car-dv mono">{{ selectedFinding.RuleIde || '-' }}</span></div>
                <div class="car-dcell"><span class="car-dk">CWE</span><span class="car-dv mono">{{ selectedFinding.CweId || '-' }}</span></div>
                <div class="car-dcell"><span class="car-dk">{{ $t('CaResult.Fields.Language') }}</span><span class="car-dv">{{ selectedFinding.Language || languageLabel || $t('CaResult.Lang.General') }}</span></div>
                <div class="car-dcell"><span class="car-dk">{{ $t('CaResult.Fields.ConfidenceShort') }}</span><span class="car-dv">{{ selectedFinding.Confidence || 50 }}<span v-if="selectedIds.length > 1" class="car-dsub">（合并 {{ selectedIds.length }} 条同类命中）</span></span></div>
              </div>
            </div>

            <!-- 分区二：漏洞描述 -->
            <div class="car-dsec">
              <div class="car-dsec-title">{{ $t('CaResult.Fields.VulnDesc') }}</div>
              <div class="car-dsec-body">{{ ruleTextOf(selectedFinding, 'description') || $t('common.noneYet') }}</div>
            </div>

            <!-- 分区三：命中内容 -->
            <div class="car-dsec">
              <div class="car-dsec-title">
                {{ $t('CaResult.Fields.MatchText') }}
                <button class="car-mini" @click="copyText(selectedFinding.MatchText || selectedFinding.Snippet)">{{ $t('common.copy') }}</button>
              </div>
              <pre class="car-pre car-dsec-pre">{{ selectedFinding.MatchText || selectedFinding.Snippet || $t('common.noneYet') }}</pre>
            </div>
            <!-- 分区四：污点路径（可选） -->
            <div class="car-dsec" v-if="findingTaintSteps.length > 0">
              <div class="car-dsec-title">{{ $t('CaResult.Tab.TaintPath') }}</div>
              <div class="car-taintpath">
                <template v-for="(st, i) in findingTaintSteps" :key="i">
                  <!-- 类名词与 CSS 对齐（.car-step.source/.propagate/.sink）；跨文件步骤补文件名与函数名 -->
                  <span class="car-step" :class="st.Kind" :title="taintTip(st)">
                    L{{ st.Line }} {{ taintKindText(st.Kind) }}
                    <template v-if="st.Func"> · {{ st.Func }}()</template>
                    <template v-if="isCrossFile(st)"> · {{ baseName(st.File) }}</template>
                  </span>
                  <span class="car-step-arrow" v-if="i < findingTaintSteps.length - 1">→</span>
                </template>
              </div>
            </div>
            <!-- 分区五：修复方案 -->
            <div class="car-dsec">
              <div class="car-dsec-title">{{ $t('CaResult.Detail.FixSolution') }}</div>
              <div class="car-dsec-body">{{ ruleTextOf(selectedFinding, 'solution') || $t('common.noneYet') }}</div>
              <div class="car-dfixai">
                <div class="car-dfixai-head">
                  <span>{{ $t('CaResult.Detail.AiFixAdvice') }}</span>
                  <button class="car-mini" @click="generateFixCode()" :disabled="fixGenerating">{{ fixGenerating ? $t('CaResult.Loading.Generating') : (selectedFinding.FixCode ? $t('CaResult.Action.Regenerate') : $t('CaResult.Action.AiGenFixCode')) }}</button>
                  <button v-if="selectedFinding.FixCode" class="car-mini" @click="copyFixCode()">{{ $t('CaResult.Action.CopyFixCode') }}</button>
                </div>
                <div class="car-dsec-body">{{ selectedFinding.FixAdvice || aiFixAdvice || $t('CaResult.Empty.FixCodePending') }}</div>
                <pre v-if="selectedFinding.FixCode" class="car-pre car-fixcode"><code>{{ selectedFinding.FixCode }}</code></pre>
              </div>
            </div>

            <!-- 分区六：AI 处理（判定 / 注记 / POC 结论；报文见「AI审计结果」页签） -->
            <div class="car-dsec">
              <div class="car-dsec-title">
                {{ $t('CaResult.Detail.AiProcess') }}
                <button class="car-mini" @click="mainTab = 'aiResult'">{{ $t('CaResult.Action.ViewAiResult') }}</button>
              </div>
              <div class="car-dgrid">
                <div class="car-dcell"><span class="car-dk">{{ $t('CaResult.Detail.AiVerdict') }}</span>
                  <span class="car-dv"><span v-if="selectedVerdict" class="car-verdict" :class="selectedVerdict.cls">{{ selectedVerdict.label }}</span><span v-else>{{ $t('CaResult.Status.Pending') }}</span></span>
                </div>
                <div class="car-dcell"><span class="car-dk">{{ $t('CaResult.Detail.PocVerify') }}</span>
                  <span class="car-dv"><span class="car-aipoc-tag" :class="pocTagCls">{{ pocTagText }}</span>
                    <span v-if="selectedFinding.PocStatusCode" class="car-dsub">HTTP {{ selectedFinding.PocStatusCode }}</span></span>
                </div>
                <div class="car-dcell"><span class="car-dk">{{ $t('CaResult.Detail.AiNote') }}</span><span class="car-dv">{{ selectedFinding.AiNote || $t('common.noneYet') }}</span></div>
              </div>
              <div v-if="selectedVerdict && selectedVerdict.cls === 'v-fp'" class="car-dsec-note">
                 {{ $t('CaResult.Hint.AiVerifyFalsePositive') }}
              </div>
              <div v-else-if="selectedVerdict && selectedVerdict.cls === 'v-err'" class="car-dsec-note">
                 {{ $t('CaResult.Hint.AiVerifyIncomplete') }}
              </div>
            </div>

            <!-- 标记与联动操作 -->
            <div class="car-actions">
              <span class="car-k">{{ $t('CaResult.Fields.Mark') }}</span>
              <button class="car-btn car-btn-ok" :class="{ on: selectedFinding.Status === 'confirmed' }" @click="markIds(selectedIds, 'confirmed', -1, false)">{{ $t('CaResult.Action.ConfirmVuln') }}</button>
              <button class="car-btn" :class="{ on: selectedFinding.Status === 'false_positive' }" @click="markIds(selectedIds, 'false_positive', -1, true)">{{ $t('CaResult.Action.MarkFalsePositiveSuppress') }}</button>
              <button class="car-btn" :class="{ on: selectedFinding.Status === 'ignored' }" @click="markIds(selectedIds, 'ignored', -1, false)">{{ $t('CaResult.Action.Ignore') }}</button>
              <button class="car-btn" :class="{ on: selectedFinding.Status === 'pending' }" @click="markIds(selectedIds, 'pending', -1, false)">{{ $t('CaResult.Action.RestorePending') }}</button>
              <span class="car-sep"></span>
              <button class="car-btn" @click="verifyFinding()">{{ $t('CaResult.Action.AiVerify') }}</button>
              <button class="car-btn car-btn-ok" @click="pushFinding()">{{ $t('CaResult.Action.PushAsVuln') }}</button>
            </div>
          </div>
        </div>

        <!-- 页签三：AI 审计结果（2026-09-13）：
             AI 结论 / 是否误报 / 置信度 / 描述 / 修复建议 + POC 构建验证结论，
             重点是 AI 构建并真实发送的验证报文（请求/响应，按 HTTP 语法高亮） -->
        <div v-show="mainTab === 'aiResult'" class="car-airesult-page">
          <div v-if="!selectedFinding" class="car-empty-state">{{ $t('CaResult.Empty.SelectFindingAi') }}</div>
          <template v-else>
            <!-- 子页签：基本信息 / 请求 / 响应（2026-09-13） -->
            <nav class="car-subtabs">
              <button class="car-subtab" :class="{ active: aiSubTab === 'base' }" @click="aiSubTab = 'base'">{{ $t('CaResult.Detail.BasicInfo') }}</button>
              <button class="car-subtab" :class="{ active: aiSubTab === 'req' }" @click="aiSubTab = 'req'">
                {{ $t('CaResult.Label.RequestPacket') }}<span v-if="pocPackets.length > 1" class="car-subtab-n">{{ pocPackets.length }}</span>
              </button>
              <button class="car-subtab" :class="{ active: aiSubTab === 'resp' }" @click="aiSubTab = 'resp'">
                {{ $t('CaResult.Label.ResponsePacket') }}<span v-if="pocPackets.length > 1" class="car-subtab-n">{{ pocPackets.length }}</span>
              </button>
              <!-- Hex 视图（与重放同款）：请求/响应共用当前报文序号；HexEditor 行虚拟滚动 -->
              <button v-if="aiSubTab !== 'base'" class="car-subtab car-hex-btn" :class="{ active: pktHexMode }"
                      :title="$t('common.toggleHex')" @click="pktHexMode = !pktHexMode">Hex</button>
              <!-- 多报文切换（<>）：同一发现有多个 POC 报文时逐个查看；请求/响应联动同一序号 -->
              <span v-if="pocPackets.length > 1" class="car-pktswitch">
                <button class="car-pktnav" :title="$t('CaResult.Poc.PrevPacket')" :disabled="pocIdx <= 0" @click="stepPacket(-1)">‹</button>
                <span class="car-pktnav-txt">{{ pocIdx + 1 }}/{{ pocPackets.length }}</span>
                <button class="car-pktnav" :title="$t('CaResult.Poc.NextPacket')" :disabled="pocIdx >= pocPackets.length - 1" @click="stepPacket(1)">›</button>
              </span>
            </nav>

            <!-- 请求/响应报文子页签加 car-airesult-body-pkt：让报文框铺满可用高度（见该类的 CSS 注释）。
                 基本信息是长文，需要整页滚动，故不加。 -->
            <div class="car-airesult-body" :class="{ 'car-airesult-body-pkt': aiSubTab !== 'base' }">
              <!-- 子页签一：基本信息 -->
              <template v-if="aiSubTab === 'base'">
                <div class="car-aihead">
                  <span class="car-verdict big" :class="aiVerdictInfo ? aiVerdictInfo.cls : 'v-pending'">{{ aiVerdictInfo ? aiVerdictInfo.label : $t('CaResult.Status.Pending') }}</span>
                  <span class="car-aiconf" :title="$t('CaResult.Fields.Confidence')">{{ $t('CaResult.Fields.ConfidenceShort') }} {{ selectedFinding.Confidence || 50 }}</span>
                  <span class="car-status" :class="'st-' + selectedFinding.Status">{{ statusText(selectedFinding.Status) }}</span>
                  <span class="car-aisrc" :title="selectedFinding.RuleIde">{{ caRuleName(selectedFinding) }} · {{ selectedFinding.File }}:L{{ selectedFinding.Line }}</span>
                </div>

                <div class="car-aifields">
                  <!-- 漏洞名称 / 文件路径（2026-09-16 用户要求）：放在「是否误报」**上方**。
                       此前这两项只出现在顶部一行 car-aihead 的 car-aisrc 里（一长串拼接文本、
                       会被省略号截断），而基本信息区反而没有——用户在只读基本信息时要靠顶栏辨认。
                       这里给出独立成行的完整值与 tooltip（长路径可悬停看全）。 -->
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Fields.VulnName') }}</div>
                    <div class="car-aifield-v">{{ caRuleName(selectedFinding) || '-' }}</div>
                  </div>
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Fields.FilePath') }}</div>
                    <div class="car-aifield-v mono break" :title="selectedFinding.File">
                      {{ selectedFinding.File || '-' }}<span v-if="selectedFinding.Line" class="car-aifield-ln">:L{{ selectedFinding.Line }}<template v-if="selectedFinding.EndLine > selectedFinding.Line">-{{ selectedFinding.EndLine }}</template></span>
                    </div>
                  </div>
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Fields.IsFalsePositive') }}</div>
                    <div class="car-aifield-v" :class="{ 'fp-yes': selectedFinding.Status === 'false_positive', 'fp-no': selectedFinding.Status === 'confirmed' }">{{ aiFalsePositiveText }}</div>
                  </div>
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Detail.AiConclusion') }}</div>
                    <div class="car-aifield-v">{{ selectedFinding.AiNote || $t('CaResult.Hint.NoConclusion') }}</div>
                  </div>
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Fields.VulnDesc') }}</div>
                    <div class="car-aifield-v">{{ ruleTextOf(selectedFinding, 'description') || selectedFinding.MatchText || $t('common.noneYet') }}</div>
                  </div>
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Detail.FixAdvice') }}</div>
                    <div class="car-aifield-v">{{ selectedFinding.FixAdvice || ruleTextOf(selectedFinding, 'solution') || $t('common.noneYet') }}</div>
                  </div>
                  <div class="car-aifield">
                    <div class="car-aifield-k">{{ $t('CaResult.Detail.PocConclusion') }}</div>
                    <div class="car-aifield-v">
                      <span class="car-aipoc-tag" :class="pocTagCls">{{ pocTagText }}</span>
                      <!-- 结论按**组口径**（同组哪条变体被尝试/被验证），与左侧列表行标签同源，
                           不再出现"列表说未成功、详情说未构建"的自相矛盾（2026-09-17）。 -->
                      <span v-if="pocGroup.attempted && pocGroup.attemptedBy" class="car-aipoc-meta">
                        已尝试变体：{{ pocGroup.attemptedBy }}<template v-if="pocGroup.verifiedBy && pocGroup.verifiedBy !== pocGroup.attemptedBy">（实测成功：{{ pocGroup.verifiedBy }}）</template>
                      </span>
                      <span v-if="pocEvidence.PocMethod" class="car-aipoc-meta">{{ pocEvidence.PocMethod }}</span>
                      <span v-if="pocEvidence.PocUrl" class="car-aipoc-meta car-aipoc-url" :title="pocEvidence.PocUrl">{{ pocEvidence.PocUrl }}</span>
                      <span v-if="pocEvidence.PocStatusCode" class="car-aipoc-meta">HTTP {{ pocEvidence.PocStatusCode }}</span>
                      <span v-if="pocEvidenceFromSibling" class="car-aipoc-meta">{{ $t('CaResult.Poc.FromGroupVariant') }}</span>
                      <!-- 失败原因取**组内**那条被尝试命中的 PocError：此前只看 rep，rep 恰好是
                           未被尝试的变体时原因被整段吞掉，用户无从知道"为什么没有报文"。 -->
                      <div v-if="pocGroup.error" class="car-aipoc-err">{{ pocGroup.error }}</div>
                      <!-- 「没被尝试」的原因（2026-09-20）：`PocError` 非空但 `PocAttempted=0`
                           ——典型是任务无可用目标时 AiAgent 在目标守卫处直接返回（只写原因、
                           不置"已尝试"）。这类原因此前被上面的 error 口径（只看被尝试过的行）
                           整段吞掉，界面上只剩「未构建 POC」，用户无从知道为什么。 -->
                      <div v-else-if="pocGroup.blockedReason" class="car-aipoc-err">{{ $t('CaResult.Poc.BlockedReasonLabel') }}{{ pocGroup.blockedReason }}</div>
                    </div>
                  </div>
                </div>

                <div class="car-actions">
                  <button class="car-btn car-btn-ok" @click="verifyFinding()">{{ $t('CaResult.Action.AiVerify') }}</button>
                  <button class="car-btn" :class="{ on: selectedFinding.Status === 'false_positive' }" @click="markIds(selectedIds, 'false_positive', -1, true)">{{ $t('CaResult.Action.MarkFalsePositive') }}</button>
                  <button class="car-btn" @click="pushFinding()">{{ $t('CaResult.Action.PushAsVuln') }}</button>
                  <button class="car-btn" v-if="pocPackets.length > 0" @click="aiSubTab = 'req'">{{ $t('CaResult.Action.ViewVerifyPacket') }}</button>
                </div>
              </template>

              <!-- 子页签二/三：请求 / 响应 报文（HTTP 语法高亮；多报文用顶部 ‹ › 切换） -->
              <template v-else>
                <div v-if="pocPackets.length === 0" class="car-aipoc-empty">
                  <div>暂无 AI 构建的 POC 报文。{{ pocEmptyMsg }}</div>
                  <!-- 跨代码位置的跳转（2026-09-17）：左侧 chip「POC成功 N」可能来自**另一处代码**
                       （同一棵树/文件下有多个去重组），把用户干瞪眼找条目变成一次点击。
                       刻意**不**把那条报文显示在本条标题下——不同行的报文不是本条的证据。 -->
                  <button v-if="pocElsewhere" class="car-btn car-btn-ok car-poc-jump" @click="jumpToPocGroup()">
                    <template v-if="pocElsewhere.line">查看 L{{ pocElsewhere.line }} 的 POC 报文 →</template>
                    <template v-else>{{ $t('CaResult.Action.ViewPocFinding') }}</template>
                  </button>
                </div>
                <template v-else>
                  <!-- 报文来源标注（2026-09-16）：报文来自**同组另一条命中**时必须说清，
                       否则用户看到的是"我没点过这条，报文却不是它的"。同一去重组 = 同一处代码的
                       同类命中（不同检测变体），AI 实测的是其中变体，报文同属该处代码。 -->
                  <div v-if="pocSource.fromSibling" class="car-pkt-srcnote">
                    {{ $t('CaResult.Label.PacketFromSiblingHit') }}<b>{{ pocSource.label }}</b>{{ $t('CaResult.Hint.SameHitLocation') }}
                  </div>
                  <div class="car-aipoc-head">
                    <span class="car-pkt-dot" :class="aiSubTab === 'req' ? 'req' : 'resp'"></span>
                    <span class="car-pkt-title-txt">{{ aiSubTab === 'req' ? $t('CaResult.Poc.RequestPacket') : $t('CaResult.Poc.ResponsePacket') }}</span>
                    <!-- 协议徽标（2026-09-16）：TCP/UDP 型 POC 的报文是 hex，与 HTTP 报文语义不同 -->
                    <span v-if="curPacketIsRaw" class="car-pkt-proto">{{ curPacketProtocolLabel }}</span>
                    <span v-if="curPacket.method" class="car-aipoc-meta">{{ curPacket.method }}</span>
                    <span v-if="curPacket.url" class="car-aipoc-meta car-aipoc-url" :title="curPacket.url">{{ curPacket.url }}</span>
                    <span v-if="curPacket.statusCode" class="car-aipoc-meta">HTTP {{ curPacket.statusCode }}</span>
                    <span v-if="curPacket.round" class="car-aipoc-meta">第 {{ curPacket.round }} 轮</span>
                    <button class="car-mini car-mini-r" :disabled="!curPacket.request" :title="$t('CaResult.Hint.SendToReplay')" @click="sendPacketToReplay(curPacket)">{{ $t('CaResult.Action.Replay') }}</button>
                    <button class="car-mini car-mini-r" :disabled="!curPacket.request" :title="$t('CaResult.Hint.SendToBrute')" @click="sendPacketToBrute(curPacket)">{{ $t('CaResult.Action.Brute') }}</button>
                    <button class="car-mini" @click="copyText(aiSubTab === 'req' ? curPacket.request : curPacket.response)">{{ $t('common.copy') }}</button>
                  </div>
                  <!-- 危险操作「未发送」提示（2026-09-16，用户诉求）：POC 是 AI 按审计规则构建的
                       具体请求，但为避免目标数据脏写/大量文件写入**没有发出去**，故无响应报文。
                       必须显式说明，否则用户会以为"漏抓了响应"。 -->
                  <div v-if="curPacketDryRun" class="car-pkt-dry-hint">
                    <span class="cpdh-tag">{{ $t('CaResult.Poc.NotSent') }}</span>
                    <span class="cpdh-main">{{ $t('CaResult.Poc.BuiltNotSent') }}</span>
                    <span class="cpdh-sub">{{ $t('CaResult.Hint.PocManualSend') }}</span>
                  </div>
                  <div v-if="aiSubTab === 'req' && curPacket.error" class="car-aipoc-err">{{ curPacket.error }}</div>
                  <div class="car-pkt-body car-pkt-body-lg car-pkt-body-vlist" @contextmenu.prevent.stop="onPktBodyCtxMenu($event)">
                    <!-- Hex 视图：只读；完整字节来自审计报文原文（HTTP 按 UTF-8，TCP/UDP 按 hex 串解析） -->
                    <HexEditor v-if="pktHexMode" class="car-pkt-hex" :rawBytes="curPacketHexBytes"
                               :rawText="curPacketText" readonly />
                    <template v-else>
                      <!-- 虚拟滚动：只渲染视口附近的行；600KB 响应不再一次性建上万行 DOM -->
                      <div v-if="aiSubTab === 'req' && !curPacket.request" class="car-aipoc-empty">{{ $t('CaResult.Poc.NoRequestContent') }}</div>
                      <div v-else-if="aiSubTab === 'resp' && !curPacket.response" class="car-aipoc-empty">{{ $t('CaResult.Poc.NoResponseContent') }}</div>
                      <VirtualPacketViewer v-else :text="curPacketText" language="message/http" />
                    </template>
                  </div>
                  <!-- 报文右键菜单（3.538 发送到重放/爆破；3.567 补标准编辑动作）。
                       本框是**只读渲染视图**（不是编辑器）⇒ 撤销/剪切/粘贴不可用，复制与全选可用
                       （与「编码解码 > MD 渲染」的预览视图同一口径）。
                       ★ 容器必须 `@mousedown.prevent`：否则点菜单会让选区消失，复制就作用不到刚选的内容。 -->
                  <div v-if="pktCtx.show" class="car-ctx" :style="{ top: pktCtx.y + 'px', left: pktCtx.x + 'px' }" @mousedown.prevent @click.stop v-ctx-fit>
                    <template v-for="it in pktEditItems" :key="'ed-' + it.key">
                      <div v-if="it.dividerBefore" class="car-ctx-sep"></div>
                      <div class="car-ctx-item" :class="{ disabled: it.disabled }" @click="pickPktEditItem(it)">
                        {{ it.label }}<span v-if="it.keys" class="car-ctx-key">{{ it.keys }}</span>
                      </div>
                    </template>
                    <div class="car-ctx-sep"></div>
                    <div class="car-ctx-item" @click="pktCtx.show = false; sendPacketToReplay(curPacket)">{{ $t('common.sendToReplay') }}</div>
                    <div class="car-ctx-item" @click="pktCtx.show = false; sendPacketToBrute(curPacket)">{{ $t('common.sendToBrute') }}</div>
                    <div class="car-ctx-sep"></div>
                    <div class="car-ctx-item muted" @click="pktCtx.show = false">{{ $t('common.cancel') }}</div>
                  </div>
                  <!-- TCP/UDP 协议提示（2026-09-16，与扫描结果页签同口径）：置于报文最底部 -->
                  <div v-if="curPacketIsRaw" class="car-pkt-raw-hint">
                    <span class="cprh-tag">{{ curPacketProtocolLabel }}</span>
                    <span class="cprh-main">以上为 {{ curPacketProtocolLabel }} 对应的 POC 数据（Hex）</span>
                    <span class="cprh-sub">该发现由 {{ curPacketProtocolLabel }} 协议 POC 验证，报文以 hex 与文本双视图展示（# 开头为说明行，非实际收发字节）。</span>
                  </div>
                </template>
              </template>
            </div>
          </template>
        </div>

        <!-- 页签四：污点路径分析（2026-09-14）——上方代码查看器 + 下方多路径思维图 -->
        <div v-show="mainTab === 'taintPath'" class="car-tp-page">
          <div v-if="!selectedFinding" class="car-empty-state">{{ $t('CaResult.Empty.SelectFindingTaint') }}</div>
          <template v-else>
            <div class="car-tp-head">
              <span class="car-tp-title">{{ $t('CaResult.Tab.TaintAnalysis') }}</span>
              <span class="car-tp-stat" v-if="findingTaintGraph">
                {{ graphLayout.nodes.length }} 节点 / {{ graphLayout.edges.length }} 边
              </span>
              <span class="car-tp-paths" v-if="taintPathCount.count > 0">
                可达路径 {{ taintPathCount.count }} {{ $t('AiChat.Label.Count') }}<template v-if="taintPathCount.count > 1"> {{ $t('CaResult.Taint.MultiPath') }}</template>
              </span>
              <!-- 图例移到思维图标题栏（2026-09-16）：它解释的是图中节点颜色，与图放在一起更易读 -->

              <!-- 「Ctrl+滚轮缩放 / 重置视图」等操作提示移到思维图标题栏（2026-09-16）：
                   它们描述的是**思维图**的交互，放在页面顶栏会让人以为是整页的操作；
                   且折叠后这些提示本就不适用。 -->
            </div>

            <div v-if="!findingTaintGraph || findingTaintGraph.Nodes.length === 0" class="car-tp-empty">
              <div class="car-tp-empty-title">{{ $t('CaResult.Empty.NoTaintPath') }}</div>
              <div class="car-tp-empty-sub">
                可能原因：规则未配置「污点源(TaintSource)」、命中点是独立危险调用（无数据流可达）、
                或代码文件不在审计包内。重跑代码审计后新数据会自动带出污点图；旧记录无图时按线性链降级展示。
              </div>
            </div>
            <template v-else>
              <!-- 上方：代码查看器（点击下方节点 → 定位到对应文件与行）
                   高度由 tpCodeStyle 控制：正常时按占比，思维图折叠时吃满剩余空间。 -->
              <div class="car-tp-code" :style="tpCodeStyle">
                <div class="car-tp-code-head">
                  <span class="car-tp-code-ico" :class="'ico-' + codeLangKind(taintCodePath)">{{ codeLangLabel(taintCodePath) }}</span>
                  <span class="car-tp-code-path" :title="taintCodePath">{{ taintCodePath || $t('CaResult.Hint.ClickNodeForCode') }}</span>
                  <span v-if="taintCodeLine > 0" class="car-tp-code-ln">L{{ taintCodeLine }}</span>
                  <span v-if="taintCodeLoading" class="car-tp-code-tip">{{ $t('common.loadingDots') }}</span>
                  <span v-else-if="taintCodeError" class="car-tp-code-tip err">{{ taintCodeError }}</span>
                </div>
                <div class="car-tp-code-body car-code-v" ref="taintCodeBox">
                  <div v-if="!taintCodePath" class="car-tp-code-empty">{{ $t('CaResult.Hint.MindmapNodeHint') }}</div>
                  <div v-else-if="taintCodeLines.length === 0 && !taintCodeLoading" class="car-tp-code-empty">{{ $t('CaResult.Empty.CodeUnavailableParen') }}</div>
                  <div v-if="taintCodeTruncTip" class="car-trunc-tip">{{ taintCodeTruncTip }}</div>
                  <!-- 污点代码同样只渲染可视行；focusLine 变化时自动滚到目标行 -->
                  <VirtualCodeViewer
                    v-if="taintCodeLines.length"
                    ref="taintCodeViewerRef"
                    :lines="taintCodeLines"
                    :tokens="taintCodeTokens"
                    :line-class="taintCodeLineClass"
                    :focus-line="taintCodeLine"
                    row-class="car-tp-codeline"
                  />
                </div>
              </div>

              <!-- 水平分隔条（2026-09-16 用户要求）：拖拽调整「代码块 ↔ 思维图」的高度。
                   折叠思维图时隐藏——此时没有可分配的空间，留着会误导用户以为还能拖。
                   @mousedown.prevent 阻止选中文本（拖拽时会一路刷蓝）。 -->
              <div v-show="!tpGraphCollapsed" class="car-tp-divider" :title="$t('CaResult.Hint.DragResize')"
                   @mousedown.prevent="startTpDrag">
                <span class="car-tp-divider-grip"></span>
              </div>

              <!-- 下方：多路径思维图（纯 SVG 手绘：source 为根、sink 为叶；多路径分叉/共享前缀合并）。
                   可折叠（2026-09-16 用户要求）：折叠后只留一条标题栏，把空间让给代码块。
                   折叠态记忆为模块级偏好（切漏洞/切面板都保留，理由见 utils/caTaintLayout.ts）。 -->
              <div class="car-tp-graph-wrap" :class="{ collapsed: tpGraphCollapsed }">
                <div class="car-tp-graph-bar" @click="toggleTpGraph()"
                     :title="tpGraphCollapsed ? '展开多路径思维图' : '折叠多路径思维图'">
                  <span class="car-tp-bar-caret">{{ tpGraphCollapsed ? '▸' : '▾' }}</span>
                  <span class="car-tp-bar-title">{{ $t('CaResult.Taint.MultiPathGraph') }}</span>
                  <span class="car-tp-bar-stat" v-if="findingTaintGraph">
                    {{ graphLayout.nodes.length }} 节点 / {{ graphLayout.edges.length }} 边<template v-if="taintPathCount.count > 0"> · 可达路径 {{ taintPathCount.count }} {{ $t('AiChat.Label.Count') }}</template>
                  </span>
                  <span class="car-tp-legend" v-if="!tpGraphCollapsed">
                    <span class="car-tp-lg k-source"><i></i>{{ $t('CaResult.Taint.Source') }}</span>
                    <span class="car-tp-lg k-propagate"><i></i>{{ $t('CaResult.Taint.Propagate') }}</span>
                    <span class="car-tp-lg k-sink"><i></i>sink</span>
                  </span>
                  <button class="car-mini car-tp-bar-btn" v-if="!tpGraphCollapsed" @click.stop="resetGraphView">{{ $t('CaResult.Taint.ResetView') }}</button>
                  <span class="car-tp-bar-hint" v-if="!tpGraphCollapsed">{{ $t('CaResult.Taint.ZoomHint') }}</span>
                </div>
                <div v-show="!tpGraphCollapsed" class="car-tp-graph" ref="graphBox" @wheel="onGraphWheel" @mousedown="onGraphDown">
                  <svg :width="graphView.w" :height="graphView.h" class="car-tp-svg" :style="{ transform: 'translate(' + graphPan.x + 'px,' + graphPan.y + 'px) scale(' + graphZoom + ')' }">
                    <g>
                      <path v-for="(e, i) in graphEdgePaths" :key="'e' + i" :d="e.d" class="car-tp-edge" :class="{ 'to-sink': e.toSink }"></path>
                      <g v-for="n in graphLayoutNodes" :key="'n' + n.id"
                         class="car-tp-node" :class="['k-' + n.kind, { sel: n.id === graphSelNode, cross: n.cross }]"
                         :transform="'translate(' + n.x + ',' + n.y + ')'" @click.stop="selectGraphNode(n)">
                        <title>{{ n.tip }}</title>
                        <rect :width="n.w" :height="n.h" rx="9" ry="9"></rect>
                        <text v-if="n.badge" class="car-tp-badge" :x="n.w - 10" :y="17" text-anchor="end">{{ n.badge }}</text>
                        <text class="car-tp-nlabel" :x="12" :y="22">{{ n.label }}</text>
                        <text class="car-tp-nsub" :x="12" :y="39">{{ n.sub }}</text>
                      </g>
                    </g>
                  </svg>
                  <div v-if="graphLayout.truncated" class="car-tp-trunc">节点过多，仅展示前 {{ graphLayout.nodes.length }} 个（靠近污染源优先）</div>
                </div>
              </div>
            </template>
          </template>
        </div>

      </div>

      <!-- 树右键菜单：刷新 / 导出报告 / 一键标记（状态 + 等级） -->
      <div v-if="ctx.visible" class="car-ctxmenu" :style="{ left: ctx.x + 'px', top: ctx.y + 'px' }" v-ctx-fit>
        <div class="car-ctx-item" @click="ctxReload()"><span class="car-ctx-icon">⟳</span>{{ $t('common.refresh') }}</div>
        <div class="car-ctx-item" @click="ctxExport('html')"><span class="car-ctx-icon">H</span>{{ $t('CaResult.Export.Html') }}</div>
        <div class="car-ctx-item" @click="ctxExport('md')"><span class="car-ctx-icon">M</span>{{ $t('CaResult.Export.Markdown') }}</div>
        <template v-if="ctxTargetIds().length > 0">
          <div class="car-ctx-divider"></div>
          <div class="car-ctx-title">标记（{{ ctxTargetIds().length }} 条）<span v-if="ctxVerdictLabel()" class="car-ctx-verdict">{{ ctxVerdictLabel() }}</span></div>
          <div class="car-ctx-item" @click="ctxMark('false_positive', true)"><span class="car-ctx-icon">✕</span>{{ $t('CaResult.Ctx.MarkFalsePositive') }}</div>
          <div class="car-ctx-item" @click="ctxMark('ignored', false)"><span class="car-ctx-icon">−</span>{{ $t('CaResult.Ctx.MarkIgnored') }}</div>
          <div class="car-ctx-item" @click="ctxMark('confirmed', false)"><span class="car-ctx-icon ok">✓</span>{{ $t('CaResult.Ctx.MarkConfirmed') }}</div>
          <div class="car-ctx-item" @click="ctxMark('pending', false)"><span class="car-ctx-icon">↺</span>{{ $t('CaResult.Ctx.RestorePending') }}</div>
          <div class="car-ctx-divider"></div>
          <div class="car-ctx-title">{{ $t('CaResult.Ctx.AdjustLevel') }}</div>
          <div class="car-ctx-item" @click="ctxMarkLevel(4)"><span class="car-ctx-icon lv4">{{ $t('CaResult.Level.ShortCritical') }}</span>{{ $t('common.levelCritical') }}</div>
          <div class="car-ctx-item" @click="ctxMarkLevel(3)"><span class="car-ctx-icon lv3">{{ $t('common.levelHigh') }}</span>{{ $t('common.levelHighFull') }}</div>
          <div class="car-ctx-item" @click="ctxMarkLevel(2)"><span class="car-ctx-icon lv2">{{ $t('common.levelMedium') }}</span>{{ $t('common.levelMediumFull') }}</div>
          <div class="car-ctx-item" @click="ctxMarkLevel(1)"><span class="car-ctx-icon lv1">{{ $t('common.levelLow') }}</span>{{ $t('common.levelLowFull') }}</div>
        </template>

        <!-- AI构建POC（2026-09-16）：针对**从未构建过 POC 验证**的发现（树里那些没有判定标签的），
             让 AI 跳过源码级判定、直接构造并真实发送 POC。
             计数用 needsPocBuild 口径（与控制器同判据），无待构建项时置灰并说明原因。 -->
        <div class="car-ctx-divider"></div>
        <div class="car-ctx-title">AI构建POC（{{ ctxPocBuildIds().length }} 条从未构建）</div>
        <div class="car-ctx-item" :class="{ disabled: ctxPocBuildIds().length === 0 }"
             :title="ctxPocBuildIds().length ? '' : '本范围内没有「从未构建过 POC」的发现（已构建过的不会重复构建）'"
             @click="ctxBuildPoc()">
          <span class="car-ctx-icon poc">⚡</span>{{ $t('CaResult.Action.AiBuildPoc') }}<template v-if="ctxPocBuildIds().length">（{{ ctxPocBuildIds().length }}）</template>
        </div>
        <!-- 「一键」条数用**服务端精确值**（整轮次，CountCaPocBuild）；未取到时回落"至少 N"
             （已加载分页的下界）并明确标注，不把下界伪装成精确值。见 resolvePocBuildCount。 -->
        <div class="car-ctx-item" :class="{ disabled: !pocCountResolved().hasAny }"
             :title="pocCountResolved().hasAny ? '对当前筛选下全部从未构建过 POC 的发现批量构建（按整轮次提交，条数多时先二次确认）' : '当前筛选下没有「从未构建过 POC」的发现'"
             @click="ctxBuildPocAll()">
          <span class="car-ctx-icon poc">⚡</span>{{ $t('CaResult.Action.BuildPocUnverified') }}<template v-if="pocCountResolved().hasAny">（{{ pocCountResolved().label }}）</template>
        </div>
        <div class="car-ctx-hint">
          「一键」按整轮次提交当前筛选下的全部未验证发现（不受列表分页限制）；
          {{ $t('CaResult.Label.CountIsExact') }}<template v-if="!pocCountResolved().exact">{{ $t('CaResult.Poc.CountLowerBound') }}</template>。
          超过 {{ POC_BUILD_CONFIRM_THRESHOLD }} 条会先二次确认。单次上限 {{ pocBuildLimit || $t('CaResult.Toolbar.Unlimited') }} 条，
          可在「AI 渗透代理 → 设置」调整；提示词取自「AI构建POC」提示词组。
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive, onMounted, onUnmounted, onBeforeUnmount, nextTick, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import FilterBar from '@/components/subcomponent/ScanResult/FilterBar.vue'
// 只读报文虚拟滚动查看器：600KB 响应只渲染视口附近的行（2026-10-21）
import VirtualPacketViewer from '@/components/common/VirtualPacketViewer.vue'
// 代码文件/污点代码的高亮行虚拟滚动（2026-10-21）
import VirtualCodeViewer from '@/components/common/VirtualCodeViewer.vue'
// 请求/响应 Hex 视图（与重放/测试验证同款；内部已做行虚拟滚动）
import HexEditor from '@/components/js/HexEditor.vue'
import { $alert } from '@/components/js/utils/alert'
// 3.567：报文框标准编辑动作的快捷键口径（与应用内其它报文框同源，不进语言包）
import { EDIT_KEYS } from '@/components/js/utils/httpEditMenu.ts'
import { useI18n } from 'vue-i18n'
import {
  dedupCaFindings,
  aiVerdictOfGroup,
  aiVerdictOfFindings,
  aiVerdictOfFinding,
  aiVerdictDistributionOfGroups,
  capVerdictDistribution,
  formatVerdictDistribution,
  pocBuildIdsOfGroup,
  // 一键构建 POC 的二次确认计划（条数/上限/成本预告，2026-09-16，纯函数带单测）
  planPocBuild,
  POC_BUILD_MAX_DEFAULT,
  POC_BUILD_CONFIRM_THRESHOLD,
  resolvePocBuildCount,
  type ResolvedPocBuildCount,
  normRuleBase,
  type CaDedupGroup,
  type CaVerdictCount,
} from '@/components/js/utils/caFindingDedup'
import { vulnIconKind, vulnIconSvg } from '@/components/js/utils/vulnIcon'
import { CA_LEVEL_FILTER_VALUE, caFilterWireLabels } from '@/components/js/utils/caFilterWire'
import { codeLangKind, codeLangLabel } from '@/components/js/utils/codeLangIcon'
import { parseRuleI18n, localizedRuleText } from '@/components/js/utils/caRuleI18n'
// 右侧页签记忆（2026-09-16）：切换漏洞/文件/发现不再被打回「高亮代码块」
// 子页签（基本信息/请求报文/响应报文）同样记忆——用户要求切换漏洞时保留所选子页签
import {
  getRememberedCaResultTab,
  setRememberedCaResultTab,
  getRememberedCaAiSubTab,
  setRememberedCaAiSubTab,
  type CaResultMainTab,
  type CaAiSubTab,
} from '@/components/js/utils/caResultTabState'
// 结果树虚拟滚动（2026-09-14）：扁平化 + 窗口计算为纯函数，边界有单测（tests/virtualList.test.ts）
import { flattenAuditTree, computeVirtualWindow } from '@/components/js/utils/virtualList'
import {
  resolveGraph,
  graphNodesAsSteps,
  mergeTaintSteps,
  layoutTaintGraph,
  countPaths,
  type TaintGraph,
  type TaintStepLike,
  type LayoutNode,
} from '@/components/js/utils/taintGraph'
import { findHitRanges, languageFromPath, type CodeSeg } from '@/components/js/utils/codeHighlight'
import { tokenizeCodeToLines } from '@/components/js/utils/codeTokenize'
import { eventBus } from '@/components/js/utils/eventBus'
// 一键构建 POC 的二次确认计划（条数/上限/成本预告，2026-09-16，纯函数带单测）
// AI 配置缓存（读 auditPocBuildMax 上限，仅用于确认文案预告）
import { getCachedAiConfig } from '@/components/subcomponent/AiAgent/aiConfigBus'
// POC 多报文解析/切换（2026-09-16，纯函数带单测）
import {
  clampPacketIndex, pickPocPacketSource,
  pocGroupState, findPocPacketsElsewhere, pocEmptyReason, ruleVariantLabel,
  type CaPocPacketView, type CaPocPacketSource, type CaPocElsewhere,
} from '@/components/js/utils/caPocPackets'
// 污点页签布局：代码块高度比例钳制 + 思维图折叠记忆（2026-09-16，纯函数带单测）
import {
  ratioFromDrag,
  getTpGraphCollapsed, setTpGraphCollapsed,
  TP_CODE_DEFAULT_RATIO,
} from '@/components/js/utils/caTaintLayout'
import { parseRawHttpRequest, hostOfUrl, isHttpsUrl } from '@/components/js/utils/httpPacket'

const { t, locale } = useI18n()

// App.vue 传入的本实例任务数据（任务列表右键「查看代码审计结果」打开）
const props = defineProps<{ taskData?: any; active?: boolean }>()
const taskIde = computed(() => props.taskData?.TaskIde || '')
const taskDisplayName = computed(() =>
  props.taskData?.TaskName || props.taskData?.taskName || taskIde.value || t('CaResult.Title'))

// ---- 类型 ----
interface CaScanRow {
  Id: string; TaskIde: string; TaskName: string; SessionId: string; PackVersion: string
  TotalFindings: number; CriticalCnt: number; HighCnt: number; MediumCnt: number; LowCnt: number; CreateTime: string
}
interface CaFindingRow {
  Id: string; ScanId: string; TaskIde: string
  RuleIde: string; RuleName: string; Language: string; CweId: string
  File: string; Line: number; EndLine: number
  RiskLevel: number; Confidence: number; Status: string; LevelOverride: number
  Snippet: string; MatchText: string; AiNote: string; FixAdvice: string; FixCode: string; TaintPath: string
  // TaintGraph 多路径污点图 JSON（2026-09-14，供「污点路径分析」思维图）
  TaintGraph?: string
  RuleDescription: string; RuleSolution: string; RuleI18n: string
  // AI 验证（CaVerifyTask/CaVerifyResult 回填，2026-09-13 补全类型）
  PocAttempted?: number; PocVerified?: number; PocMethod?: string; PocUrl?: string
  PocRequest?: string; PocResponse?: string; PocStatusCode?: number; PocError?: string
  // PocPackets 逐轮 POC 报文 JSON 数组（2026-09-16，控制器序列化后落 ca_finding.PocPackets）。
  // 镜像约束：控制器 config.CaPocPacket ↔ AiAgent confType.CaPocPacket ↔ 本文件的 PocPacket（下方）。
  PocPackets?: string
  // PocProtocol POC 报文协议（2026-09-16）：''/'http' / 'tcp' / 'udp'；tcp/udp 时报文为 hex。
  PocProtocol?: string
  // PocDryRun 危险操作「已构建但未发送」（2026-09-16）：1 = POC 已按审计规则构建但未向目标发送
  // （防目标数据脏写/大量文件写入），故无响应，需人工确认后手动发起。
  PocDryRun?: number
}
// 去重后的一条展示条目（粗筛同一处代码的多变体合并）
type CaGroup = CaDedupGroup<CaFindingRow>
type CaVerdictTag = { label: string; cls: string } | null
// 聚合节点（漏洞名 / 文件）的判定分布（2026-09-16）：见 utils/caFindingDedup.ts 的
// aiVerdictDistributionOfGroups——用"各类各多少条"替代原先"取优先级最高者"的单一标签。
// verdictDist = 完整分布（tooltip 用）；verdictView = 行内展示视图（最多 2 chip + `+N` 折叠），
// 在树构建时算一次，避免模板里对同一节点反复求值。
type CaVerdictDist = CaVerdictCount[]
type CaVerdictDistView = { shown: CaVerdictCount[]; moreCats: number; moreCount: number }
const EMPTY_DIST_VIEW: CaVerdictDistView = { shown: [], moreCats: 0, moreCount: 0 }
interface CaFileNode { path: string; name: string; count: number; findings: CaGroup[]; verdict: CaVerdictTag; verdictDist: CaVerdictDist; verdictView: CaVerdictDistView }
interface CaVulnNode { key: string; ruleIde: string; name: string; worst: number; count: number; open: boolean; files: CaFileNode[]; verdict: CaVerdictTag; verdictDist: CaVerdictDist; verdictView: CaVerdictDistView }

// ---- 状态 ----
const scans = ref<CaScanRow[]>([])
const currentScanId = ref('')                    // 当前查看的审计轮次（缺省=最新）
// 历史批次对比（2026-09-14 重做）：cmp.active=对比结果生效中；
// newIds=对比批次中"判为新增"的发现 Id 集合（打「新增」标签 + 「只看新增」过滤用）。
const cmp = ref<{
  active: boolean
  loading: boolean
  baseScanId: string
  targetScanId: string
  preScanId: string          // 开启对比前选中的轮次（关闭时恢复）
  newIds: Set<string>
  newCount: number
  fixedCount: number
  unchanged: number
  movedCount: number
  strategy: string
  onlyNew: boolean
}>({ active: false, loading: false, baseScanId: '', targetScanId: '', preScanId: '',
     newIds: new Set<string>(), newCount: 0, fixedCount: 0, unchanged: 0, movedCount: 0,
     strategy: '', onlyNew: true })
// 对比结果里的"新增明细"（等对比批次的首页数据回包后再并入，避免被整批替换覆盖）
let cmpPendingNew: CaFindingRow[] = []
const findingsAll = ref<CaFindingRow[]>([])      // 当前轮次发现（整批替换）
const overviewLoaded = ref(false)                // 总览是否已加载（区分 加载中/未启用审计）
// 任务级审计上下文（2026-09-15，随 GetCaResultOverview 回包）：用于给出准确的空状态文案
const hasAuditPackage = ref(false)               // 该任务是否已上传代码审计包
const auditRunning = ref(false)                  // 该任务是否有「代码审计构建POC」会话在跑/排队
const findingsLoading = ref(false)               // 当前轮次发现是否加载中
const activeFilters = ref<string[]>(['critical', 'high', 'medium', 'low']) // 对齐扫描结果：默认排除 误报/已忽略（存 FilterBar 的 value）
const confMin = ref<number>(0)
const rootOpen = ref(true)
const vulnOpenState = ref<Record<string, boolean>>({})    // 漏洞节点展开状态（computed 重建时保留）

// ===== 结果树虚拟滚动（2026-09-14）=====
// 树是"漏洞 → 文件"两级，累计加载上千条并全部展开时 DOM 行数上万 → 面板滚动卡顿。
// 做法：按展开状态把树**扁平化成行数组**，只渲染视口窗口内的行（行高固定，见 virtualList.TREE_ROW_H）。
// 视口高度取滚动容器 clientHeight；未测量到（首帧/隐藏）时 computeVirtualWindow 会**全量渲染**，
// 避免"视口未知 → 渲染空窗口 → 整棵树消失"。
const treeScrollEl = ref<HTMLElement | null>(null)
const treeScrollTop = ref(0)
const treeViewportH = ref(0)
let treeResizeObs: ResizeObserver | null = null

function onTreeScroll(e: Event): void {
  const el = e.target as HTMLElement | null
  if (!el) return
  treeScrollTop.value = el.scrollTop
  if (el.clientHeight > 0 && el.clientHeight !== treeViewportH.value) {
    treeViewportH.value = el.clientHeight
  }
}

// measureTreeViewport 读取滚动容器可视高度（挂载后 / 窗口尺寸变化 / 数据变化后调用）
function measureTreeViewport(): void {
  const el = treeScrollEl.value
  if (el && el.clientHeight > 0) treeViewportH.value = el.clientHeight
}

const selectedVulnKey = ref('')                  // 当前选中漏洞（RuleIde）
const selectedPath = ref('')                     // 当前选中文件
const selectedFinding = ref<CaFindingRow | null>(null)
const selectedIds = ref<string[]>([])   // 当前选中「去重条目」包含的全部发现 Id（标记对整组生效）
const selectedVerdict = ref<{ label: string; cls: string } | null>(null) // 该条目的 AI 判定标签
const codeLines = ref<string[]>([])
const codeError = ref('')  // 代码取数失败原因（来自控制器 Message，直接展示给用户，2026-09-14）
// 代码内容截断信息（2026-09-14）：控制器对 >2MB 文件只回关注行上下文或文件头
const codeTruncated = ref(false)
const codeTruncatedTip = ref('')

// 发现分页（2026-09-14）：单轮上万条时按页追加，避免一次性下发拖垮面板
const CA_PAGE_SIZE = 200
const findingsTotal = ref(0)
const findingsHasMore = ref(false)
const infoCollapsed = ref(false)
const fixGenerating = ref(false)
// 右侧页签：初始值取用户上次选中的页签（模块级记忆，切换漏洞/文件/发现、甚至换任务都保留），
// 见 utils/caResultTabState.ts。写入靠下方 watch，避免每个页签按钮都手写一次 setter。
const mainTab = ref<CaResultMainTab>(getRememberedCaResultTab())
watch(mainTab, (t) => {
  setRememberedCaResultTab(t)
  // 各页签用 v-show 切换：隐藏时元素无布局，scrollIntoView 是空操作。
  // 于是"停在漏洞详情页签时切换发现" → 代码页签虽已载入新文件，却停在文件顶部。
  // 切回代码页签时补一次定位（命中行）。
  if (t === 'code') scrollToHit()
})
const codeBox = ref<HTMLElement | null>(null)
const codeViewerRef = ref<any>(null)
let codeTaskIde = '' // 当前已加载代码的文件所属任务（避免重复拉取）
let codeFilePath = '' // 当前已加载代码的文件路径（2026-09-13：同任务内切文件也要重新拉取）

// ---- 污点路径分析页签（2026-09-14）：上方代码查看器 + 下方多路径思维图 ----
const graphZoom = ref(1)                       // Ctrl+滚轮缩放比例（0.2~4）
const graphPan = reactive({ x: 0, y: 0 })      // 拖拽平移
const graphSelNode = ref(-1)                   // 当前选中的图节点下标
const taintCodePath = ref('')                  // 代码查看器当前文件
const taintCodeLine = ref(0)                   // 需高亮的行（1-based）
const taintCodeLines = ref<string[]>([])
const taintCodeTruncTip = ref('') // 文件过大截断提示（污点代码查看器，2026-09-14）       // 代码查看器内容
const taintCodeLoading = ref(false)
const taintCodeError = ref('')
const graphBox = ref<HTMLElement | null>(null)
const taintCodeBox = ref<HTMLElement | null>(null)
const taintCodeViewerRef = ref<any>(null)
let graphDrag: { x: number; y: number; px: number; py: number } | null = null

// ── 污点页签布局：代码块高度可拖拽 + 思维图可折叠（2026-09-16 用户要求） ──────
// 折叠态取模块级记忆：切漏洞/切面板都保留（与子页签记忆同一诉求，见 utils/caTaintLayout.ts）
const tpGraphCollapsed = ref(getTpGraphCollapsed())
watch(tpGraphCollapsed, (v) => {
  setTpGraphCollapsed(v)
  // 展开时把视图重置一次：折叠/展开之间容器尺寸变化较大，旧平移量会让图"跑偏"看不见
  if (!v) nextTick(() => resetGraphView())
})
// 代码块高度占比（拖拽目标；钳制规则与边界见 clampTpCodeRatio）
const tpCodeRatio = ref(TP_CODE_DEFAULT_RATIO)
// 折叠时代码块吃满剩余空间（用 flex:1），否则按占比固定高度
const tpCodeStyle = computed(() =>
  tpGraphCollapsed.value
    ? { flex: '1 1 auto', height: 'auto' }
    : { flex: '0 0 auto', height: (tpCodeRatio.value * 100).toFixed(4) + '%' })
function toggleTpGraph(): void { tpGraphCollapsed.value = !tpGraphCollapsed.value }

// 分隔条拖拽：与左侧竖分隔条同一手法（document 级监听，避免鼠标移出条子就断）
function startTpDrag(e: MouseEvent): void {
  const container = graphBox.value?.closest('.car-tp-page') as HTMLElement | null
  const startY = e.clientY
  const startRatio = tpCodeRatio.value
  const h = container?.offsetHeight || 0
  document.body.style.cursor = 'row-resize'
  document.body.style.userSelect = 'none'
  const move = (ev: MouseEvent): void => {
    tpCodeRatio.value = ratioFromDrag(startRatio, ev.clientY - startY, h)
  }
  const up = (): void => {
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    document.removeEventListener('mousemove', move)
    document.removeEventListener('mouseup', up)
  }
  document.addEventListener('mousemove', move)
  document.addEventListener('mouseup', up)
}
let taintCodeLoadedPath = ''   // 污点页签代码查看器已加载的路径（缓存命中不重复拉取）
let taintCodePendingPath = ''  // 污点页签代码查看器在途请求路径（丢弃过期回包）

// 分割条拖拽
const leftWidth = ref<number>(380)
let isDraggingSplit = false
let dragStartX = 0
let dragStartWidth = 0
const MIN_LEFT = 260
const MAX_LEFT_RATIO = 0.6

// 树右键菜单
const ctx = reactive({ visible: false, x: 0, y: 0, type: 'root' as 'root' | 'vuln' | 'file' | 'finding', ruleIde: '', path: '', ids: [] as string[], verdict: null as { label: string; cls: string } | null })

// FilterBar 可选项：代码审计无「已修复」概念，传不含该项的子集
// labelKey 而非 label —— 选项按 value 去重/匹配，展示文案交给语言包（切语言不影响筛选）
const caFilterOptions = [
  { labelKey: 'common.levelCritical', value: 'critical', class: 'dot-critical' },
  { labelKey: 'common.levelHighFull', value: 'high', class: 'dot-high' },
  { labelKey: 'common.levelMediumFull', value: 'medium', class: 'dot-medium' },
  { labelKey: 'common.levelLowFull', value: 'low', class: 'dot-low' },
  { labelKey: 'common.statusFalsePositive', value: 'false', class: 'dot-false' },
  { labelKey: 'common.statusIgnored', value: 'ignore', class: 'dot-ignore' },
]

const effLevel = (f: CaFindingRow): number => (f.LevelOverride && f.LevelOverride >= 1 ? f.LevelOverride : f.RiskLevel)
/** 等级 → 显示文案（未知等级回 '-'，与导出报告原有行为一致） */
const levelText = (lv: number): string => {
  const key = ({ 4: 'common.levelCritical', 3: 'common.levelHighFull', 2: 'common.levelMediumFull', 1: 'common.levelLowFull' } as Record<number, string>)[lv]
  return key ? t(key) : '-'
}
/** 验证状态 → 显示文案（未知状态原样返回，避免显示空串） */
const STATUS_KEYS: Record<string, string> = {
  pending: 'CaResult.Status.Pending',
  confirmed: 'CaResult.Status.Confirmed',
  false_positive: 'common.statusFalsePositive',
  ignored: 'common.statusIgnored',
}
const statusText = (st: string): string => (STATUS_KEYS[st] ? t(STATUS_KEYS[st]) : st)
// 对齐 ScanTreePanel：每条发现归入唯一筛选值——误报/已忽略优先，其余按等级
// （筛选值域与协议标签的对应关系见 utils/caFilterWire.ts：下推控制器时翻回中文协议标签）
const filterValueOf = (f: CaFindingRow): string => {
  if (f.Status === 'false_positive') return 'false'
  if (f.Status === 'ignored') return 'ignore'
  return CA_LEVEL_FILTER_VALUE[effLevel(f)] || 'low'
}
function removeFilter(filter: string): void {
  activeFilters.value = activeFilters.value.filter(f => f !== filter)
}
function clearFilters(): void {
  activeFilters.value = []
}

// 本任务的审计轮次（scans 已在回包处按 TaskIde 过滤，按时间降序 → 首个即最新）
const myScans = computed<CaScanRow[]>(() =>
  scans.value.filter(s => !taskIde.value || s.TaskIde === taskIde.value))

// 上一轮（对比基准）：当前轮次在轮次列表中的前一个（供「与上一轮对比」快捷方式使用）
const prevScanId = computed<string>(() => {
  const idx = myScans.value.findIndex(s => s.Id === currentScanId.value)
  if (idx >= 0 && idx + 1 < myScans.value.length) return myScans.value[idx + 1].Id
  return ''
})

// scanLabel 轮次下拉展示文案；scanLabelById 按 Id 查
const scanLabel = (sc: CaScanRow): string =>
  `${sc.CreateTime || sc.Id.slice(0, 10)}（${sc.TotalFindings} 条）`
const scanLabelById = (id: string): string => {
  const sc = myScans.value.find(x => x.Id === id)
  return sc ? scanLabel(sc) : (id || '-')
}

// ===== 历史批次对比（2026-09-14）=====
// 为什么放在服务端算：对比需要两轮的**全量**发现（含片段/污点路径），
// 全量拉到 GUI 既吃带宽又卡界面；控制器直接查库做增量匹配后只回"新增明细"。
// 匹配策略见 dispatch/CaCompare.go（规则+代码块内容为主，逐层降级到污点路径结构/行号）。
function startCompare(): void {
  if (!cmp.value.baseScanId || !cmp.value.targetScanId) return
  if (cmp.value.baseScanId === cmp.value.targetScanId) return
  cmp.value.loading = true
  cmp.value.preScanId = currentScanId.value
  window.api?.TcpSend('MainGui', 'CompareCaScans', '', '',
    JSON.stringify({ CommandA: 'CompareCaScans', Data: {
      TaskIde: taskIde.value, BaseScanId: cmp.value.baseScanId, TargetScanId: cmp.value.targetScanId } }))
}
// compareWithPrev 一键：上一批次 → 当前批次（保留原「与上一轮对比」习惯用法）
function compareWithPrev(): void {
  if (!prevScanId.value || !currentScanId.value) return
  cmp.value.baseScanId = prevScanId.value
  cmp.value.targetScanId = currentScanId.value
  startCompare()
}
// closeCompare 关闭对比：恢复原选中轮次，恢复正常视图
function closeCompare(): void {
  const restore = cmp.value.preScanId
  cmp.value.active = false
  cmp.value.loading = false
  cmp.value.onlyNew = false
  cmp.value.newIds = new Set<string>()
  if (restore && restore !== currentScanId.value) {
    onScanRoundChange(restore)
  }
}
// isNewFinding 某条发现是否为本批次新增（对比模式下才有意义）
const isNewFinding = (f: CaFindingRow): boolean =>
  cmp.value.active && cmp.value.newIds.has(f.Id)
// vulnHasNew / fileHasNew：漏洞层/文件层是否含新增（用于树上打标签）
const vulnHasNew = (vuln: CaVulnNode): boolean => {
  if (!cmp.value.active) return false
  for (const g of displayFindings.value) {
    if (g.rep.RuleIde !== vuln.ruleIde) continue
    for (const id of g.ids) if (cmp.value.newIds.has(id)) return true
  }
  return false
}
const fileHasNew = (vuln: CaVulnNode, file: CaFileNode): boolean => {
  if (!cmp.value.active) return false
  for (const g of displayFindings.value) {
    if (g.rep.RuleIde !== vuln.ruleIde || g.rep.File !== file.path) continue
    for (const id of g.ids) if (cmp.value.newIds.has(id)) return true
  }
  return false
}

const filteredFindings = computed<CaFindingRow[]>(() =>
  findingsAll.value.filter(f => {
    if (!taskIde.value || f.TaskIde !== taskIde.value) return false          // 多实例并存：只看本任务
    if (!currentScanId.value || f.ScanId !== currentScanId.value) return false // 只显示当前轮次
    if (cmp.value.active && cmp.value.onlyNew && !cmp.value.newIds.has(f.Id)) return false // 只看新增
    if (confMin.value > 0 && (f.Confidence || 50) < confMin.value) return false
    // 过滤语义对齐 ScanTreePanel：过滤器为空=全部显示；否则按归入的筛选值匹配
    if (activeFilters.value.length > 0 && !activeFilters.value.includes(filterValueOf(f))) return false
    return true
  }))

// 初筛结果去重展示（2026-09-13）：同一 规则基准名+路径+行 的多个检测变体合并为一条，
// 是否真漏洞交由 AI/人工判定；标记时对整个合并组生效。详见 utils/caFindingDedup.ts
const displayFindings = computed<CaGroup[]>(() => dedupCaFindings(filteredFindings.value))

// 树：任务（根）> 漏洞（按规则聚合）> 文件（按去重后的条目计数）
const vulnTree = computed<CaVulnNode[]>(() => {
  const byRule = new Map<string, CaVulnNode>()
  for (const g of displayFindings.value) {
    const f = g.rep
    let v = byRule.get(f.RuleIde)
    if (!v) {
      v = { key: f.RuleIde, ruleIde: f.RuleIde, name: caRuleName(f) || f.RuleIde, worst: 0, count: 0,
            open: vulnOpenState.value[f.RuleIde] !== false, files: [], verdict: null,
            verdictDist: [], verdictView: EMPTY_DIST_VIEW }
      byRule.set(f.RuleIde, v)
    }
    if (g.worstLevel > v.worst) v.worst = g.worstLevel
    v.count++
    let file = v.files.find(x => x.path === f.File)
    if (!file) {
      const slash = f.File.lastIndexOf('/')
      file = { path: f.File, name: slash >= 0 ? f.File.slice(slash + 1) : f.File, count: 0, findings: [],
               verdict: null, verdictDist: [], verdictView: EMPTY_DIST_VIEW }
      v.files.push(file)
    }
    file.count++
    file.findings.push(g)
  }
  // AI 判定（树节点展示）：文件级 + 漏洞级聚合。
  // 2026-09-16：聚合节点改展示**分布**（各类各多少条），不再取单一代表标签——
  // 组内"部分构建成功、部分失败"时，单标签必然覆盖事实（详见 utils/caFindingDedup.ts 注释）。
  // verdict（单值）仍照常计算并保留：右键菜单用它提示当前范围的整体判定。
  for (const v of byRule.values()) {
    for (const file of v.files) {
      file.verdict = aiVerdictOfFindings(file.findings.flatMap(g => g.rows))
      file.verdictDist = aiVerdictDistributionOfGroups(file.findings)
      file.verdictView = capVerdictDistribution(file.verdictDist)
    }
    v.verdict = aiVerdictOfFindings(v.files.flatMap(f => f.findings.flatMap(g => g.rows)))
    v.verdictDist = aiVerdictDistributionOfGroups(v.files.flatMap(f => f.findings))
    v.verdictView = capVerdictDistribution(v.verdictDist)
  }
  // 等级高的靠前，同级按发现数
  return Array.from(byRule.values()).sort((a, b) => b.worst - a.worst || b.count - a.count)
})

// 虚拟滚动行（2026-09-14）：树数据 → 扁平行 → 可视窗口。
// 必须声明在 vulnTree 之后——treeRows 在 setup 中被 watch 求值时如果 vulnTree 尚未
// 声明会触发 TDZ：Cannot access 'vulnTree' before initialization
const treeRows = computed(() => flattenAuditTree(vulnTree.value, rootOpen.value))
const treeWindow = computed(() => computeVirtualWindow(
  treeRows.value.length, treeScrollTop.value, treeViewportH.value))
const visibleTreeRows = computed(() => treeRows.value.slice(treeWindow.value.start, treeWindow.value.end))

// 数据/展开状态变化后重新量视口：首次加载完成时容器才真正有高度
watch(() => treeRows.value.length, () => { void nextTick(measureTreeViewport) })

const fileFindings = computed<CaGroup[]>(() => {
  if (!selectedVulnKey.value || !selectedPath.value) return []
  return displayFindings.value.filter(g => g.rep.RuleIde === selectedVulnKey.value && g.rep.File === selectedPath.value)
})

// 去重条目的 AI 判定标签（列表上用）
const groupVerdict = (g: CaGroup): CaVerdictTag => aiVerdictOfGroup(g)

// 注（2026-09-17）：此处原有「本文件 POC 成功条数」computed（取文件节点判定分布里 v-poc 的条数），
// 仅用于空态文案那句"本文件另有 N 条发现 POC 成功"。现由 `findPocPacketsElsewhere` 承担——
// 它不仅给出条数，还定位到**具体哪一条**（行号+变体）供一键跳转，故原 computed 删除，
// 避免同一件事两处各算一份（数值可能不一致，界面上就成了第三种说法）。

// 轮次对比：新增/已修复（按 文件|行|规则 键）
// fixedCount 已由服务端对比结果 cmp.fixedCount 取代（2026-09-14）

// 污点路径解析（TaintPath JSON → 步骤数组）
// File/Func（2026-09-13）：步骤所在文件与函数（跨文件摘要步骤为定义文件/函数），
// 供代码块内胶囊标注「跨文件 文件名 › 函数名」；老记录缺这两个字段时降级为仅种类。
interface TaintStep { Line: number; Kind: string; Desc: string; File?: string; Func?: string }
function parseTaintPath(f: CaFindingRow): TaintStep[] {
  try {
    const arr = JSON.parse(f.TaintPath || '[]')
    return Array.isArray(arr) ? arr : []
  } catch { return [] }
}
// 多路径污点图（2026-09-14）：优先 TaintGraph；缺失时用旧 TaintPath 降级为单链图（老数据兼容）
const findingTaintGraph = computed<TaintGraph | null>(() => {
  const f = selectedFinding.value
  if (!f) return null
  return resolveGraph(f.TaintGraph, f.TaintPath)
})
const findingTaintSteps = computed<TaintStep[]>(() => {
  const f = selectedFinding.value
  if (!f) return []
  const legacy = parseTaintPath(f) as TaintStepLike[]
  // 图节点（仅当前文件的行）+ 旧链路（含"当前文件调用跨文件受污染函数"的调用点胶囊）合并去重
  const fromGraph = graphNodesAsSteps(findingTaintGraph.value, f.File)
  return mergeTaintSteps(fromGraph, legacy) as TaintStep[]
})
// 行号 → 该行的污点步骤（代码块内联胶囊 + 行高亮共用一个索引）
const taintByLine = computed<Map<number, TaintStep[]>>(() => {
  const m = new Map<number, TaintStep[]>()
  for (const st of findingTaintSteps.value) {
    if (!st || st.Line <= 0) continue
    const arr = m.get(st.Line)
    if (arr) arr.push(st); else m.set(st.Line, [st])
  }
  return m
})
const taintStepsAt = (lineNo: number): TaintStep[] => taintByLine.value.get(lineNo) || []

// ---- 污点胶囊文案/提示（跨文件带 文件名 + 函数名） ----
const normSlash = (p?: string): string => String(p || '').replace(/\\/g, '/')
const baseName = (p?: string): string => normSlash(p).split('/').pop() || ''
const isCrossFile = (st: TaintStep): boolean =>
  !!st.File && !!selectedFinding.value && normSlash(st.File) !== normSlash(selectedFinding.value.File)
const taintKindText = (k: string): string =>
  k === 'source' ? t('CaResult.Taint.Source') : k === 'sink' ? t('CaResult.Taint.Sink') : k === 'propagate' ? t('CaResult.Taint.Propagate') : k
// 胶囊文本：跨文件步骤前缀「跨文件」+ 文件名 › 函数名；同文件仅显示种类与函数名
function taintChipText(st: TaintStep): string {
  if (isCrossFile(st)) {
    return st.Func ? `跨文件 ${baseName(st.File)} › ${st.Func}()` : `跨文件 ${baseName(st.File)}`
  }
  const kind = taintKindText(st.Kind)
  return st.Func ? `${kind} · ${st.Func}()` : kind
}
// 悬浮提示：完整描述 + 函数/文件/行号（跨文件步骤说明定义位置）
function taintTip(st: TaintStep): string {
  const parts: string[] = []
  if (st.Desc) parts.push(st.Desc)
  if (st.Func) parts.push(t('CaResult.Fields.Func') + st.Func + '()')
  if (st.File) parts.push((isCrossFile(st) ? t('CaResult.Fields.DefineFile') : t('CaResult.Fields.File')) + normSlash(st.File))
  if (st.Line > 0) parts.push(t('CaResult.Fields.Line') + st.Line)
  return parts.join('\n')
}

// ============================================================
// 污点路径分析页签（2026-09-14）：分层思维图 + 上方代码查看器
// 图数据来自代码审计粗筛的确定性分析（非 AI 生成）；方向 source（根）→ sink（叶）。
// ============================================================
function clipText(s: string, max: number): string {
  const t = String(s || '')
  return t.length > max ? t.slice(0, Math.max(0, max - 1)) + '…' : t
}
const graphLayout = computed(() => layoutTaintGraph(findingTaintGraph.value))
const taintPathCount = computed(() => countPaths(findingTaintGraph.value))
// 布局节点 → 视图节点（补副标题 / 跨文件标记 / 语言徽标 / tooltip）
type GraphViewNode = { id: number; kind: string; label: string; sub: string; badge: string; x: number; y: number; w: number; h: number; cross: boolean; tip: string }
const graphLayoutNodes = computed<GraphViewNode[]>(() => {
  const f = selectedFinding.value
  const curFile = normSlash(f?.File)
  return graphLayout.value.nodes.map((n) => {
    const nf = normSlash(n.File)
    const cross = !!nf && !!curFile && nf !== curFile
    const subParts: string[] = []
    if (n.Line > 0) subParts.push('L' + n.Line)
    if (n.File) subParts.push((cross ? t('CaResult.Taint.CrossFile') : '') + baseName(n.File))
    if (n.Func) subParts.push(n.Func + '()')
    const tipParts: string[] = [taintKindText(n.Kind)]
    if (n.Desc) tipParts.push(n.Desc)
    if (n.Func) tipParts.push(t('CaResult.Fields.Func') + n.Func + '()')
    if (n.Symbol) tipParts.push(t('CaResult.Fields.Symbol') + n.Symbol)
    if (n.File) tipParts.push(t('CaResult.Fields.File') + normSlash(n.File))
    if (n.Line > 0) tipParts.push(t('CaResult.Fields.Line') + n.Line)
    return {
      id: n.Id,
      kind: n.Kind,
      label: clipText(n.Label, 26),
      sub: clipText(subParts.join(' · '), 30),
      badge: n.File ? codeLangLabel(n.File) : '',
      x: n.x, y: n.y, w: n.w, h: n.h,
      cross,
      tip: tipParts.join('\n'),
    }
  })
})
const graphEdgePaths = computed(() => graphLayout.value.edges)
const graphView = computed(() => ({
  w: Math.max(graphLayout.value.width, 360),
  h: Math.max(graphLayout.value.height, 180),
}))

// ---- 缩放 / 平移（Ctrl+滚轮缩放，空白拖拽平移） ----
function onGraphWheel(e: WheelEvent): void {
  if (!e.ctrlKey) return
  e.preventDefault()
  graphZoom.value = Math.min(4, Math.max(0.2, +(graphZoom.value + (e.deltaY < 0 ? 0.12 : -0.12)).toFixed(3)))
}
function onGraphDown(e: MouseEvent): void {
  if (e.button !== 0) return
  graphDrag = { x: e.clientX, y: e.clientY, px: graphPan.x, py: graphPan.y }
  window.addEventListener('mousemove', onGraphMove)
  window.addEventListener('mouseup', onGraphUp)
}
function onGraphMove(e: MouseEvent): void {
  if (!graphDrag) return
  graphPan.x = graphDrag.px + (e.clientX - graphDrag.x)
  graphPan.y = graphDrag.py + (e.clientY - graphDrag.y)
}
function onGraphUp(): void {
  graphDrag = null
  window.removeEventListener('mousemove', onGraphMove)
  window.removeEventListener('mouseup', onGraphUp)
}
function resetGraphView(): void {
  graphZoom.value = 1
  graphPan.x = 0
  graphPan.y = 0
}

// ---- 代码查看器（点击图节点 → 加载对应文件并定位行） ----
const taintCodeTokens = computed<CodeSeg[][]>(() => {
  if (taintCodeLines.value.length === 0) return []
  const lang = languageFromPath(taintCodePath.value)
  return tokenizeCodeToLines(taintCodeLines.value.join('\n'), lang)
})
// 污点代码行样式：只标当前定位行（虚拟滚动下由行窗口按需渲染）
function taintCodeLineClass(lineNo: number): Record<string, boolean> {
  return { focus: lineNo === taintCodeLine.value }
}

function selectGraphNode(n: GraphViewNode): void {
  graphSelNode.value = n.id
  const node = findingTaintGraph.value?.Nodes[n.id]
  if (!node) return
  const file = node.File && normSlash(node.File) ? node.File : (selectedFinding.value?.File || '')
  loadTaintCode(file, node.Line)
}
function loadTaintCode(path: string, line: number): void {
  taintCodePath.value = path
  taintCodeLine.value = line > 0 ? line : 0
  if (!path) {
    taintCodeLines.value = []
    return
  }
  if (taintCodeLoadedPath === path && taintCodeLines.value.length > 0) {
    scrollTaintCode()
    return
  }
  taintCodeLoading.value = true
  taintCodeError.value = ''
  taintCodeTruncTip.value = ''
  taintCodeLines.value = []
  taintCodePendingPath = path
  window.api?.TcpSend('MainGui', 'GetCaFileContent', '', '',
    JSON.stringify({ CommandA: 'GetCaFileContent', Data: { TaskIde: selectedFinding.value?.TaskIde || taskIde.value, Path: path, FocusLines: taintCodeLine.value > 0 ? [taintCodeLine.value] : [] } }))
}
function scrollTaintCode(): void {
  nextTick(() => {
    // 虚拟滚动：目标行可能尚未渲染，交给查看器按行号定位
    taintCodeViewerRef.value?.scrollToLine?.(taintCodeLine.value || 1)
  })
}

// 代码块行样式：命中行 / 多行命中区间 / 污点行（source·propagate·sink 三色）
function lineClasses(lineNo: number): Record<string, boolean> {
  const f = selectedFinding.value
  const kinds = new Set(taintStepsAt(lineNo).map(s => s.Kind))
  return {
    hit: !!f && lineNo === f.Line,
    'hit-range': !!f && f.EndLine > f.Line && lineNo > f.Line && lineNo <= f.EndLine,
    't-src': kinds.has('source'),
    't-prop': kinds.has('propagate'),
    't-sink': kinds.has('sink'),
  }
}

// 命中关键字在行内的字符区间（叠加"选中高亮"）。
// MatchText 取自"词法遮蔽后"的匹配文本（字符串内容被替换为空白）→ 区间计算与退化策略
// 见 utils/codeHighlight.ts（纯函数 + 单测）。
const hitRangesByLine = computed<Map<number, Array<[number, number]>>>(() => {
  const m = new Map<number, Array<[number, number]>>()
  const f = selectedFinding.value
  if (!f) return m
  const segs = String(f.MatchText || '').replace(/\r/g, '').split('\n')
  segs.forEach((seg, k) => {
    const lineNo = (f.Line || 1) + k
    const line = codeLines.value[lineNo - 1]
    if (line === undefined) return
    const rs = findHitRanges(line, seg)
    if (rs.length) m.set(lineNo, rs)
  })
  return m
})

// 树空状态文案：区分 加载中 / 审计进行中 / 已上传包未发起 / 未上传包 / 轮次无发现 / 被过滤器过滤
//
// 2026-09-15：此前"无轮次"一律显示「该任务未添加代码审计扫描或未启用代码审计扫描」，
// 但 ca_scan 轮次行**只在审计会话结束时**才落库（PersistCaAuditFindings）——于是
// ①审计正在跑（93 条发现逐条做 POC，耗时数分钟）②已上传包但还没点「代码审计扫描」时，
// 面板都在说"未添加/未启用"，与实际不符，用户会以为审计没生效（实测反馈）。
// 现按控制器回包的 HasPackage / AuditRunning 给出准确文案。
const treeEmpty = computed<{ title: string; sub: string }>(() => {
  if (!overviewLoaded.value) return { title: t('CaResult.Loading.Result'), sub: '' }
  if (myScans.value.length === 0) {
    if (auditRunning.value) {
      return {
        title: t('CaResult.Empty.AuditRunning'),
        sub: t('CaResult.Empty.AuditRoundHint'),
      }
    }
    if (hasAuditPackage.value) {
      return {
        title: t('CaResult.Empty.PackageUploadedNoScan'),
        sub: t('CaResult.Empty.RightClickToAudit'),
      }
    }
    return {
      // 2026-09-17：补上"已发起但看不到"的排查指引。
      // 相关修复：粗筛一完成就落库（AiCaFindingsPush），所以正常情况下"审计跑起来了"就有轮次；
      // 若此处仍是"没有轮次"，多半是审计会话没跑起来或中途失败——直接告诉用户去哪看。
      title: t('CaResult.Empty.NoAuditEnabled'),
      sub: t('CaResult.Empty.HowToAudit') +
        t('CaResult.Empty.AuditFailedHint') +
        t('CaResult.Empty.NoRoundHint'),
    }
  }
  if (findingsLoading.value) return { title: t('CaResult.Loading.Findings'), sub: '' }
  if (findingsAll.value.length === 0) return { title: t('CaResult.Empty.NoFindingsInRound'), sub: '' }
  return { title: t('CaResult.Empty.NoMatchFilter'), sub: t('CaResult.Empty.AdjustFilter') }
})

function toggleVuln(v: CaVulnNode): void {
  vulnOpenState.value[v.ruleIde] = v.open === false
}

// ---- 数据加载 ----
// 2026-09-15：带上 TaskIde，控制器据此在回包附 HasPackage / AuditRunning，
// 使面板能区分"未上传包 / 已上传未发起 / 正在审计"三种无轮次情形。
function loadOverview(): void {
  window.api?.TcpSend('MainGui', 'GetCaResultOverview', '', '',
    JSON.stringify({ CommandA: 'GetCaResultOverview', Data: { TaskIde: taskIde.value } }))
}
function loadFindings(): void {
  if (currentScanId.value) {
    findingsLoading.value = true
    findingsTotal.value = 0
    findingsHasMore.value = false
    // 首页：Offset=0（回包整批替换）；Limit 由控制器兜底
    window.api?.TcpSend('MainGui', 'GetCaFindings', '', '',
      JSON.stringify({ CommandA: 'GetCaFindings', Data: { ScanId: currentScanId.value, Offset: 0, Limit: CA_PAGE_SIZE } }))
  }
}
// loadMoreFindings 追加下一页（左侧树底部「查看更多」）
function loadMoreFindings(): void {
  if (!currentScanId.value || findingsLoading.value || !findingsHasMore.value) return
  findingsLoading.value = true
  window.api?.TcpSend('MainGui', 'GetCaFindings', '', '',
    JSON.stringify({ CommandA: 'GetCaFindings', Data: { ScanId: currentScanId.value, Offset: findingsAll.value.length, Limit: CA_PAGE_SIZE } }))
}
function onScanRoundChange(scanId: string): void {
  if (scanId === currentScanId.value) return
  // 对比生效中手动切轮次：清掉对比状态（newIds 属于旧批次，否则「只看新增」会把列表过滤成空）
  if (cmp.value.active) {
    cmp.value.active = false
    cmp.value.loading = false
    cmp.value.onlyNew = false
    cmp.value.newIds = new Set<string>()
    cmpPendingNew = []
  }
  currentScanId.value = scanId
  findingsAll.value = []
  selectedVulnKey.value = ''
  selectedPath.value = ''
  selectedFinding.value = null
  loadFindings()
}
// onCompareToggle 已在 2026-09-14 重做为 startCompare/compareWithPrev/closeCompare
function reload(): void {
  loadOverview()
  loadFindings()
}

// 切换查看的任务时清空上一任务的轮次/发现快照，避免短暂串显
function resetForTask(): void {
  scans.value = []
  currentScanId.value = ''
  findingsAll.value = []
  overviewLoaded.value = false
  findingsLoading.value = false
  // 任务级审计上下文同步重置（否则切换任务瞬间会显示上一个任务的"正在审计中"文案）
  hasAuditPackage.value = false
  auditRunning.value = false
  // 换任务：清掉对比状态与缓存的新增明细（属于上一个任务）
  cmp.value.active = false
  cmp.value.loading = false
  cmp.value.onlyNew = false
  cmp.value.newIds = new Set<string>()
  cmp.value.newCount = cmp.value.fixedCount = cmp.value.unchanged = cmp.value.movedCount = 0
  cmp.value.baseScanId = ''
  cmp.value.targetScanId = ''
  cmpPendingNew = []
  selectedFinding.value = null
  selectedVulnKey.value = ''
  selectedPath.value = ''
}

// 2026-09-13 修复「审计已完成但面板仍显示『当前审计轮次未发现缺陷』」：
// 面板在 App.vue 里以 v-for + v-show 常驻挂载（onMounted 只拉一次），
// 重新打开该 tab 或换任务都不会重新取数 → 停留在打开时的旧快照。
// 现按「可见性变化」与「任务变化」主动刷新。
watch(() => props.active, (v) => { if (v) reload() })
// 筛选/对比条件变化（2026-09-16）：**立即作废旧精确值**再重新计数。
// 为什么必须立即作废而不是等回包：旧值属于**另一个筛选条件**，
// 继续显示会让人以为"这个筛选下也有这么多条"——比不精确更误导。
// 且二次确认的阈值判断也基于它（旧值偏大/偏小都会让确认框出现得不是时候）。
watch(
  [activeFilters, confMin, () => cmp.value.active, () => cmp.value.onlyNew, () => cmp.value.newIds],
  () => { invalidatePocCount(); refreshPocBuildCount() },
  { deep: true },
)
watch(() => props.taskData?.TaskIde || '', () => { resetForTask(); reload() })

// 审计进行中自动轮询（2026-09-15 新增）。
// 背景：ca_scan 轮次行**只在审计会话结束时**才落库（PersistCaAuditFindings），而一次任务级审计
// 要对几十上百条高等级发现逐条「源码判定 + 构建 POC 真实发送」，耗时可达数分钟到十几分钟
// （真机实测约 5~9 次 LLM 调用/分钟）。此前面板只在"打开/切 tab/换任务"时取数，
// 用户盯着面板等结果时会一直停在"无轮次"状态，误以为审计没生效。
// 仅在「面板可见 + 本任务正在审计中」时轮询，且卸载/失焦/审计结束即停，避免无谓请求。
let ovPollTimer: ReturnType<typeof setInterval> | null = null
const startOverviewPolling = (): void => {
  if (ovPollTimer) return
  ovPollTimer = setInterval(() => {
    if (!props.active) { stopOverviewPolling(); return }
    loadOverview()
  }, 5000)
}
const stopOverviewPolling = (): void => {
  if (ovPollTimer) { clearInterval(ovPollTimer); ovPollTimer = null }
}
// 面板可见性变化：可见且正在审计 → 开始轮询；不可见 → 停
watch([() => props.active, auditRunning], ([act, running]) => {
  if (act && running) startOverviewPolling()
  else stopOverviewPolling()
}, { immediate: true })

function selectFile(vuln: CaVulnNode, file: CaFileNode): void {
  selectedVulnKey.value = vuln.ruleIde
  selectedPath.value = file.path
  const first = file.findings[0]
  if (first) selectFinding(first)
  // 2026-09-16：此处原为 `mainTab.value = 'code'`，导致每切换一个漏洞/文件都被打回
  // 「高亮代码块」，用户须反复点回自己正在看的页签。现改为保留用户上次选中的页签
  // （代码内容由 selectFinding → loadFileContent 无条件拉取，与当前选中页签无关，
  // 故停在「漏洞详情」/「AI审计结果」时切文件，代码页签回来即是新文件的内容）。
}
function selectFinding(g: CaGroup): void {
  const f = g.rep
  selectedFinding.value = f
  selectedIds.value = g.ids
  selectedVerdict.value = aiVerdictOfGroup(g)
  // 切换发现时重置页签内的临时状态。
  // 2026-09-16：**不再重置 aiSubTab**——用户要求切换漏洞时保留"请求报文/响应报文"的选择
  // （原先每次都被打回"基本信息"，看多条发现时要反复来回点）。
  // 子页签的偏好由 setRememberedCaAiSubTab 记忆（模块级，跨面板共享）。
  // pocIdx（多报文序号）仍重置为 0：不同发现的报文条数不同，沿用旧序号可能越界。
  pocIdx.value = 0
  levelEditing.value = false
  // 污点路径分析：重置图选中与视图变换；代码查看器默认定位到本条命中的文件与行
  graphSelNode.value = -1
  graphZoom.value = 1
  graphPan.x = 0
  graphPan.y = 0
  taintCodePath.value = ''
  taintCodeLine.value = 0
  taintCodeLines.value = []
  taintCodeError.value = ''
  taintCodeLoadedPath = ''
  taintCodePendingPath = ''
  // 代码内容：**任务或文件路径任一变化**都重新拉取。
  // 2026-09-13 修复：原先只比较 TaskIde，切到同一任务下的另一个文件时不重新请求，
  // 右侧永远显示第一次打开的那个文件（用户实测"点左侧不同文件名内容都不变"）。
  if (codeTaskIde !== f.TaskIde || codeFilePath !== f.File || codeLines.value.length === 0) {
    loadFileContent(f.TaskIde, f.File)
  } else {
    scrollToHit()
  }
}

// buildTruncTip 生成"文件过大已截断"的提示文案（2026-09-14）
function buildTruncTip(d: { Truncated?: boolean; TruncatedMode?: string; OriginBytes?: number; MaxBytes?: number } | null): string {
  if (!d?.Truncated) return ''
  const mb = (n?: number): string => (n && n > 0 ? (n / 1024 / 1024).toFixed(2) + 'MB' : t('common.unknown'))
  const limit = (d.MaxBytes || 2 * 1024 * 1024) / 1024 / 1024
  if (d.TruncatedMode === 'context') {
    return `文件大小 ${mb(d.OriginBytes)} 超过 ${limit}MB，已只显示命中位置附近的上下文（其余内容未加载）`
  }
  return `文件大小 ${mb(d.OriginBytes)} 超过 ${limit}MB，已截断显示（仅保留文件开头部分）`
}

// loadFileContent 拉取审计包内文件内容（记录当前请求的任务+路径，用于丢弃过期回包）
function loadFileContent(task: string, path: string): void {
  codeTaskIde = task
  codeFilePath = path
  codeLines.value = []
  codeError.value = ''
  codeTruncated.value = false
  codeTruncatedTip.value = ''
  // 带上该文件所有命中行：文件 >2MB 时控制器据此只回这些行附近的上下文（2026-09-14）
  const focus = Array.from(new Set(
    findingsAll.value.filter(f => f.File === path && (!taskIde.value || f.TaskIde === taskIde.value))
      .map(f => f.Line).filter(l => l > 0)
  ))
  window.api?.TcpSend('MainGui', 'GetCaFileContent', '', '',
    JSON.stringify({ CommandA: 'GetCaFileContent', Data: { TaskIde: task, Path: path, FocusLines: focus } }))
}
// scrollToHit 滚动到命中行。2026-09-13 修复：此前用 v-for 里的字符串 ref（hitLineEl），
// Vue 3 下这种写法拿到的是数组/不稳定对象 → 滚动位置不准。改为按 class 查询 DOM 元素。
function scrollToHit(): void {
  nextTick(() => {
    // 虚拟滚动：目标行可能尚未渲染，交给查看器按行号定位
    codeViewerRef.value?.scrollToLine?.(selectedFinding.value?.Line || 1)
  })
}

// ---- 标记（详情按钮 / 树右键共用） ----
function markIds(ids: string[], status: string, level: number, makeSuppress: boolean): void {
  if (!ids.length) return
  window.api?.TcpSend('MainGui', 'MarkCaFindings', '', '',
    JSON.stringify({ CommandA: 'MarkCaFindings', Data: { Ids: ids, Status: status, LevelOverride: level, MakeSuppress: makeSuppress } }))
}

// ---- 树右键菜单 ----
function openCtxMenu(e: MouseEvent, type: 'root' | 'vuln' | 'file', vuln?: CaVulnNode, file?: CaFileNode): void {
  ctx.visible = true
  ctx.x = e.clientX
  ctx.y = e.clientY
  ctx.type = type
  ctx.ruleIde = vuln?.ruleIde || ''
  ctx.path = file?.path || ''
  ctx.ids = []
  ctx.verdict = type === 'vuln' ? (vuln?.verdict || null) : type === 'file' ? (file?.verdict || null) : null
}
// 在「某条发现」上右键：只标记该条（去重组）—— 例如 AI 判定误报的那条，一键标记为误报
function openCtxMenuFinding(e: MouseEvent, g: CaGroup): void {
  ctx.visible = true
  ctx.x = e.clientX
  ctx.y = e.clientY
  ctx.type = 'finding'
  ctx.ruleIde = g.rep.RuleIde
  ctx.path = g.rep.File
  ctx.ids = g.ids.slice()
  ctx.verdict = aiVerdictOfGroup(g)
}
function closeCtxMenu(): void {
  ctx.visible = false
}
// 右键范围的去重组集合（根=当前筛选全部；漏洞=该规则全部；文件=该规则该文件；发现=该去重组）
// 2026-09-16：抽出为**单一来源**——原先 ctxTargetIds 自己按四类各写一遍筛选，
// 新增「AI构建POC」时若再抄一遍，两处筛选口径迟早分叉（菜单条数与实际动作对不上）。
function ctxScopeGroups(): CaGroup[] {
  if (ctx.type === 'finding') return displayFindings.value.filter(g => g.ids.some(id => ctx.ids.includes(id)))
  if (ctx.type === 'vuln') return displayFindings.value.filter(g => g.rep.RuleIde === ctx.ruleIde)
  if (ctx.type === 'file') return displayFindings.value.filter(g => g.rep.RuleIde === ctx.ruleIde && g.rep.File === ctx.path)
  return displayFindings.value
}
// 右键目标范围内的发现 Id 集合
function ctxTargetIds(): string[] {
  return ctxScopeGroups().flatMap(g => g.ids)
}
// 右键范围内「从未构建过 POC」的发现 Id（「AI构建POC」菜单项用；判据见 utils/caFindingDedup.needsPocBuild）
function ctxPocBuildIds(): string[] {
  return ctxScopeGroups().flatMap(g => pocBuildIdsOfGroup(g))
}
// 当前筛选下**全部**「从未构建过 POC」的发现 Id（「未验证一键AI构建POC」菜单项用）
function allPocBuildIds(): string[] {
  return displayFindings.value.flatMap(g => pocBuildIdsOfGroup(g))
}
// 右键范围内整体 AI 判定（根/漏洞/文件在此现算；条目用右键时记录的）
function ctxVerdictLabel(): string {
  const v = ctx.verdict
  return v ? v.label : ''
}
function ctxMark(status: string, makeSuppress: boolean): void {
  const ids = ctxTargetIds()
  closeCtxMenu()
  markIds(ids, status, -1, makeSuppress)
}
// 一键调整等级（不改状态）
function ctxMarkLevel(level: number): void {
  const ids = ctxTargetIds()
  closeCtxMenu()
  markIds(ids, '', level, false)
}
// ── AI构建POC（2026-09-16） ──────────────────────────────────────────────────
// 与「AI 验证」的区别：不先做源码级 LLM 判定，直接让 AI 构造并真实发送 POC。
// 目标群体是**从未构建过 POC**的发现（树里无判定标签的那些）。
//
// 提交前用 needsPocBuild 过滤（与控制器 caFindingNeedsPocBuild 同判据）：
// 用户可能对"整个漏洞/整个文件"右键，其中一部分已构建过——只提交没试过的，
// 已构建过的原样保留结论，避免把已有结论的发现重跑一遍。
function submitBuildPoc(ids: string[], scopeLabel: string): void {
  if (!ids.length) {
    void $alert.info(t('CaResult.Action.AiBuildPoc'), '本范围内没有「从未构建过 POC」的发现（已构建过的不重复构建）', 4000)
    return
  }
  const ide = taskIde.value
  window.api?.TcpSend('MainGui', 'BuildCaPoc', '', '',
    JSON.stringify({ CommandA: 'BuildCaPoc', Data: { TaskIde: ide, Ids: ids } }))
  void $alert.info(t('CaResult.Action.AiBuildPoc'),
    `已提交 ${ids.length} 条${scopeLabel}发现，AI 将直接构建并发送 POC（跳过源码判定）`, 4500)
}

// 一键构建的单次上限（读 AI 配置缓存；未取到则用默认 300）。
// **仅用于二次确认的文案预告与阈值判断**——真正的截断由控制器按同一配置强制执行，
// 即使这里读到过期值也不会让实际提交量超出上限（控制器是权威）。
const pocBuildLimit = computed<number>(() => {
  const cfg = getCachedAiConfig()
  const v = Number(cfg?.agent?.auditPocBuildMax)
  return Number.isFinite(v) && v >= 0 ? Math.floor(v) : POC_BUILD_MAX_DEFAULT
})

// ── 服务端精确计数（CountCaPocBuild，2026-09-16） ────────────────────────────
// 发现列表是分页加载的，GUI 自己只能数出"至少 N"；本计数让菜单与二次确认用上**整轮次精确值**。
//
// 两处关键处理：
//   ① **ReqId 防陈旧回包**：筛选变化很快，而回包是异步的——旧回包后到会覆盖新结果，
//      用户会按一个**已过时**的条数决定是否提交。只接受 ReqId 等于最新一次请求的回包。
//   ② **筛选/轮次变化时立即置 null**：宁可短暂回落"至少 N"，也不要让用户看到
//      另一个筛选条件下的精确数字（那比不精确更误导）。
const pocCountServerTotal = ref<number | null>(null)
let pocCountSeq = 0
let pocCountLatestReqId = ''
let pocCountTimer: ReturnType<typeof setTimeout> | null = null
const POC_COUNT_DEBOUNCE_MS = 220

// 当前生效的筛选条件（提交与计数**共用同一份**，保证两者口径一致）
function pocCountFilterPayload(): Record<string, unknown> {
  return {
    ScanId: currentScanId.value,
    // Filters 是**协议值**：界面内部用英文枚举筛选值，下推前翻回控制器认的中文标签
    // （控制器 caFilterLabelOf 返回中文并与 Filters 逐项比对，见 utils/caFilterWire.ts）
    Filters: caFilterWireLabels(activeFilters.value),
    ConfMin: confMin.value || 0,
    OnlyNew: !!(cmp.value.active && cmp.value.onlyNew),
    OnlyNewIds: (cmp.value.active && cmp.value.onlyNew) ? Array.from(cmp.value.newIds) : [],
  }
}
// 作废当前精确值（筛选/轮次变化时调用）
function invalidatePocCount(): void {
  pocCountServerTotal.value = null
}
// 请求精确计数（防抖：筛选连续变化时只发最后一次；置 null 由调用方先做）
function refreshPocBuildCount(): void {
  if (!currentScanId.value) { invalidatePocCount(); return }
  if (pocCountTimer) clearTimeout(pocCountTimer)
  pocCountTimer = setTimeout(() => {
    pocCountTimer = null
    if (!currentScanId.value) return
    pocCountSeq += 1
    pocCountLatestReqId = 'pocc-' + pocCountSeq
    window.api?.TcpSend('MainGui', 'CountCaPocBuild', '', '',
      JSON.stringify({ CommandA: 'CountCaPocBuild', Data: Object.assign({ ReqId: pocCountLatestReqId }, pocCountFilterPayload()) }))
  }, POC_COUNT_DEBOUNCE_MS)
}
// 服务端精确值不可用时，回落到"已加载分页"的下界（并明确标注"至少"）
function pocCountResolved(): ResolvedPocBuildCount {
  return resolvePocBuildCount(pocCountServerTotal.value, allPocBuildIds().length)
}

// 「未验证一键AI构建POC」（2026-09-16 重做）：
//   ① 范围改为**整轮次**（`Scope: 'round'`）——GUI 的发现列表是分页加载的（每页 200 条），
//      GUI 侧的"全部"其实只是"已加载部分"，交给控制器按轮次取全量才符合按钮字面语义；
//   ② 筛选条件**下推**给控制器（等级标签/置信度/只看新增），使"当前筛选"在服务端同样成立；
//   ③ 超过阈值（300）先弹**二次确认**，并告知将被上限截断的条数与 LLM 调用成本。
async function ctxBuildPocAll(): Promise<void> {
  closeCtxMenu()
  // 条数用**服务端精确值**（整轮次）；未取到时回落"已加载下界"并在文案里标注（见 resolvePocBuildCount）
  const resolved = pocCountResolved()
  if (!resolved.count) {
    void $alert.info(t('CaResult.Action.AiBuildPoc'), t('CaResult.Empty.NoPocCandidates'), 4000)
    return
  }
  if (!resolved.exact) {
    // 精确值尚未来到（首次进入/筛选刚变）→ 补发一次请求，让下次点击就是精确值。
    // 本次仍按已知下界继续，不阻塞用户：下界虽不精确，但"至少这么多"足以支撑决策。
    refreshPocBuildCount()
  }
  const plan = planPocBuild(resolved.count, pocBuildLimit.value, { exact: resolved.exact })
  if (plan.needConfirm) {
    const ok = await $alert.confirm(t('CaResult.Confirm.BatchBuildPoc'), plan.confirmMessage, {
      confirmText: t('CaResult.Confirm.Submit'), cancelText: t('common.cancel'), type: 'warning',
    })
    if (!ok) return
  }
  submitBuildPocAll(resolved.count, resolved.exact)
}
function submitBuildPocAll(estimated: number, exact: boolean): void {
  window.api?.TcpSend('MainGui', 'BuildCaPoc', '', '',
    JSON.stringify({
      CommandA: 'BuildCaPoc',
      Data: Object.assign({
        TaskIde: taskIde.value,
        // 范围=整轮次：控制器按 ScanId 取全量，不再依赖 GUI 传入的 Ids
        Scope: 'round',
      // 筛选条件与**计数**共用同一构造器（Scope 除外）：两处各写一份必然分叉，
      // 表现为"界面显示 12 条、实际提交 9 条"。见 caPocCountWiring 测试。
      }, pocCountFilterPayload()),
    }))
  void $alert.info(t('CaResult.Action.AiBuildPoc'),
    exact
      ? `已按整轮次提交（${estimated} 条未验证发现），AI 将直接构建并发送 POC`
      : `已按整轮次提交（已加载范围内 ${estimated} 条，实际条数以控制器回执为准），AI 将直接构建并发送 POC`, 5000)
}
function ctxBuildPoc(): void {
  const ids = ctxPocBuildIds()
  closeCtxMenu()
  submitBuildPoc(ids, '')
}
function ctxExport(kind: 'html' | 'md'): void {
  closeCtxMenu()
  exportReport(kind)
}
function ctxReload(): void {
  closeCtxMenu()
  reload()
}
function handleGlobalClick(e: MouseEvent): void {
  const menus = document.querySelectorAll('.car-ctxmenu')
  for (const menu of menus) {
    if (menu.contains(e.target as Node)) return
  }
  closeCtxMenu()
}

// ---- AI 修复代码生成：CaFixGenerate → AiAgent LLM 生成 → CaFixResult 回填 ----
function generateFixCode(): void {
  const f = selectedFinding.value
  if (!f || fixGenerating.value) return
  fixGenerating.value = true
  window.api?.TcpSend('MainGui', 'CaFixGenerate', '', '',
    JSON.stringify({ CommandA: 'CaFixGenerate', Data: { FindingId: f.Id } }))
}
function copyFixCode(): void {
  const f = selectedFinding.value
  if (!f?.FixCode) return
  navigator.clipboard?.writeText(f.FixCode).then(() => {
    void $alert.success?.(t('CaResult.Alert.FixCodeCopied'), '', 1200)
  }).catch(() => {
    void $alert.error?.(t('common.copyFailed'), t('CaResult.Alert.ClipboardUnavailable'), 3000)
  })
}

// ---- 导出报告（HTML 自包含 / Markdown），范围=当前筛选条件下的发现 ----
function exportReport(kind: 'html' | 'md'): void {
  // 导出与界面一致：按去重后的条目导出（同一处代码的多变体合并为一条）
  const list = displayFindings.value.map(g => g.rep)
  if (list.length === 0) {
    void $alert(t('CaResult.Alert.NoExportable'))
    return
  }
  const now = new Date().toLocaleString()
  let blob: Blob
  let fname: string
  if (kind === 'html') {
    const rows = list.map(f => {
      const lv = effLevel(f)
      const color = { 4: '#b91c1c', 3: '#c2410c', 2: '#a16207', 1: '#1d4ed8' }[lv] || '#475569'
      return `<tr>
        <td><b style="color:${color}">${levelText(lv)}</b></td>
        <td>${escHtml(taskDisplayName.value)}</td>
        <td>${escHtml(caRuleName(f))}<br><small style="color:#64748b">${escHtml(f.CweId || '')} · ${t('CaResult.Export.ConfidenceShort')}${f.Confidence || 50} · ${escHtml(statusText(f.Status))}</small></td>
        <td><code>${escHtml(f.File)}:${f.Line}</code><br><small>${escHtml(ruleTextOf(f, 'description'))}</small></td>
        <td><pre style="margin:0;white-space:pre-wrap">${escHtml(f.MatchText || f.Snippet)}</pre></td>
      </tr>`
    }).join('\n')
    blob = new Blob([`<!DOCTYPE html><html><head><meta charset="utf-8"><title>${t('CaResult.Export.ReportTitle')}</title>
<style>body{font-family:'Microsoft YaHei',sans-serif;margin:24px;color:#1e293b}h1{font-size:20px}h2{font-size:16px;margin-top:24px}
table{border-collapse:collapse;width:100%;font-size:12px}th,td{border:1px solid #e2e8f0;padding:8px;text-align:left;vertical-align:top}
th{background:#f1f5f9}code{font-family:Consolas,monospace;background:#f8fafc;padding:1px 4px;border-radius:4px}
pre{background:#f8fafc;padding:8px;border-radius:6px}.meta{color:#64748b;font-size:12px}/* 分页「查看更多」（2026-09-14）：左侧树底部 */
.car-tree-more {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 10px 8px;
  border-top: 1px dashed #e2e8f0;
  margin-top: 6px;
}
.car-more-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 14px;
  border: 1px solid #cbd5e1;
  border-radius: 14px;
  background: #ffffff;
  color: #2563eb;
  font-size: 11px;
  cursor: pointer;
}
.car-more-btn:hover:not(:disabled) { border-color: #4a80f0; background: #eef4ff; }
.car-more-btn:disabled { color: #94a3b8; cursor: not-allowed; }
.car-more-tip { font-size: 10px; color: #94a3b8; }
/* 文件过大截断提示气泡（2026-09-14）：代码块底部 */
.car-trunc-tip {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 6px;
  padding: 6px 10px;
  border: 1px solid #fde68a;
  background: #fffbeb;
  color: #b45309;
  border-radius: 6px;
  font-size: 11px;
  line-height: 1.5;
}
.car-trunc-tip svg { flex-shrink: 0; }
/* ===== 历史批次对比条（2026-09-14 重做，取代原丑陋的 checkbox）===== */
.car-cmp {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 2px 8px;
  border: 1px solid #dbeafe;
  background: #f8fbff;
  border-radius: 14px;
}
.car-cmp-label { font-size: 11px; color: #64748b; }
.car-cmp-sel {
  max-width: 170px;
  padding: 2px 6px !important;
  font-size: 11px !important;
  border-radius: 10px !important;
  background: #ffffff !important;
}
.car-cmp-arrow { color: #94a3b8; font-size: 11px; }
.car-cmp-btn {
  border: 1px solid #4a80f0;
  background: #4a80f0;
  color: #fff;
  font-size: 11px;
  padding: 3px 10px;
  border-radius: 12px;
  cursor: pointer;
}
.car-cmp-btn:hover:not(:disabled) { background: #3b6de0; }
.car-cmp-btn:disabled { background: #cbd5e1; border-color: #cbd5e1; cursor: not-allowed; }
.car-cmp-btn.ghost { background: #fff; color: #2563eb; border-color: #bfdbfe; }
.car-cmp-btn.ghost:hover:not(:disabled) { background: #eef4ff; }
/* 结果标签：新增=红（突出）、已消失=绿、未变=灰、位置变化=琥珀 */
.car-cmp-tag {
  display: inline-flex; align-items: center; gap: 3px;
  padding: 2px 8px; border-radius: 10px; font-size: 11px; font-weight: 600;
  border: 1px solid transparent;
}
.car-cmp-tag.new { background: #fee2e2; color: #b91c1c; border-color: #fecaca; }
.car-cmp-tag.fixed { background: #dcfce7; color: #15803d; border-color: #bbf7d0; }
.car-cmp-tag.keep { background: #f1f5f9; color: #64748b; border-color: #e2e8f0; }
.car-cmp-tag.moved { background: #fef3c7; color: #b45309; border-color: #fde68a; }
.car-cmp-only { display: inline-flex; align-items: center; gap: 3px; font-size: 11px; color: #475569; }
.car-cmp-close {
  display: inline-flex; align-items: center; justify-content: center;
  width: 20px; height: 20px; border-radius: 50%;
  border: 1px solid #e2e8f0; background: #fff; color: #64748b; cursor: pointer; padding: 0;
}
.car-cmp-close:hover { border-color: #ef4444; color: #ef4444; background: #fef2f2; }
/* 顶部计数区的新增数量强调 */
.car-cmp-newtop { color: #b91c1c; font-weight: 700; }
/* 树上「新增」标签 */
.car-newtag {
  flex-shrink: 0;
  padding: 0 5px;
  border-radius: 8px;
  font-size: 10px;
  font-weight: 700;
  color: #fff;
  background: #ef4444;
  line-height: 15px;
}
</style></head><body>
<h1>${t('CaResult.Export.ReportTitle')}</h1><p class="meta">${t('CaResult.Export.MetaTask')}${escHtml(taskDisplayName.value)} · ${t('CaResult.Export.MetaTime')}${now} · ${t('CaResult.Export.MetaTotal')}${list.length}</p>
<h2>${t('CaResult.Export.DetailHeading')}</h2><table><thead><tr><th>${t('CaResult.Export.ColLevel')}</th><th>${t('CaResult.Export.ColTask')}</th><th>${t('CaResult.Export.ColRule')}</th><th>${t('CaResult.Export.ColLocation')}</th><th>${t('CaResult.Export.ColMatch')}</th></tr></thead><tbody>${rows}</tbody></table>
</body></html>`], { type: 'text/html;charset=utf-8' })
    fname = `${t('CaResult.Export.FileBase')}-${Date.now()}.html`
  } else {
    const lines = [t('CaResult.Export.MdTitle'), '', `- ${t('CaResult.Export.MetaTask')}${taskDisplayName.value}`, `- ${t('CaResult.Export.MetaTime')}${now}`, `- ${t('CaResult.Export.MetaTotal')}${list.length}`, '']
    for (const f of list) {
      lines.push(`## [${levelText(effLevel(f))}] ${caRuleName(f)}（${f.CweId || t('CaResult.Export.NoCwe')}）`)
      lines.push(`- ${t('CaResult.Export.MetaTask')}${taskDisplayName.value}`)
      lines.push(`- ${t('CaResult.Export.MdLocation')}${f.File}:${f.Line}`)
      lines.push(`- ${t('CaResult.Export.MdConfidence')}${f.Confidence || 50} · ${t('CaResult.Export.MdStatus')}${statusText(f.Status)}`)
      if (f.RuleDescription) lines.push(`- ${t('CaResult.Export.MdDescription')}${ruleTextOf(f, 'description')}`)
      if (f.RuleSolution) lines.push(`- ${t('CaResult.Export.MdSolution')}${ruleTextOf(f, 'solution')}`)
      if (f.FixAdvice) lines.push(`- ${t('CaResult.Export.MdAiFixAdvice')}${f.FixAdvice}`)
      lines.push(t('CaResult.Export.MdMatch'))
      lines.push('```')
      lines.push(f.MatchText || f.Snippet || '')
      lines.push('```')
      lines.push('')
    }
    blob = new Blob([lines.join('\n')], { type: 'text/markdown;charset=utf-8' })
    fname = `${t('CaResult.Export.FileBase')}-${Date.now()}.md`
  }
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = fname
  a.click()
  URL.revokeObjectURL(url)
}
const escHtml = (t: string): string => t.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

// AI 验证：提交本条发现到验证队列（AiAgent 读码核验后回填结论/修复建议）
function verifyFinding(): void {
  const f = selectedFinding.value
  if (!f) return
  const ids = selectedIds.value.length ? selectedIds.value : [f.Id]
  window.api?.TcpSend('MainGui', 'VerifyCaFindings', '', '',
    JSON.stringify({ CommandA: 'VerifyCaFindings', Data: { ScanId: f.ScanId, TaskIde: f.TaskIde, Ids: ids } }))
  void $alert.info(t('CaResult.Action.AiVerify'), '已提交验证队列，AiAgent 完成读码核验后自动回填结论', 4000)
}
// 推送为漏洞：确发现写入任务漏洞库（误报/忽略自动跳过）
function pushFinding(): void {
  const f = selectedFinding.value
  if (!f) return
  if (f.Status === 'false_positive' || f.Status === 'ignored') {
    void $alert(t('CaResult.Hint.NotPushable'))
    return
  }
  const ids = selectedIds.value.length ? selectedIds.value : [f.Id]
  window.api?.TcpSend('MainGui', 'PushCaFindings', '', '',
    JSON.stringify({ CommandA: 'PushCaFindings', Data: { Ids: ids } }))
}

// 规则文本本地化（详情展示：cn 默认列，其它语言取 RuleI18n JSON；与规则编辑器同一工具，见 caRuleI18n.ts）
function ruleTextOf(f: CaFindingRow, field: 'description' | 'solution'): string {
  const def = field === 'description' ? f.RuleDescription : f.RuleSolution
  return localizedRuleText(parseRuleI18n(f.RuleI18n), field, def, locale.value)
}
// 规则名称本地化（2026-09-27）：树/详情/导出统一入口；RuleName 是控制器实时联表的 cn 基准文本，
// 非中文界面优先取 RuleI18n.name 翻译（GetCaFindings 每次请求实时联表，改规则后历史发现同步更新）
function caRuleName(f: CaFindingRow): string {
  return localizedRuleText(parseRuleI18n(f.RuleI18n), 'name', f.RuleName, locale.value)
}
const aiFixAdvice = computed(() => {
  const f = selectedFinding.value
  if (!f) return ''
  return f.Status === 'confirmed' ? t('CaResult.Verdict.ConfirmedGenerating') : ''
})

// 整份文件的语法 token（CodeMirror runMode，支持 html/php/js/java/python/go/sql/css/xml 等）：
// 语言优先按**文件扩展名**判断（同一 php 项目里可能混有 .html/.js），其次用规则库语言字段。
// 无可用语言模式时 tokenizeCodeToLines 返回空 → segmentsToLineHtml 回退到内置通用分词。
const codeTokens = computed<CodeSeg[][]>(() => {
  const f = selectedFinding.value
  if (!f || codeLines.value.length === 0) return []
  const lang = languageFromPath(f.File) || f.Language || ''
  return tokenizeCodeToLines(codeLines.value.join('\n'), lang)
})


// ============================================================
// AI 审计结果页签（2026-09-13）
// ============================================================
// AI 判定标签（复用 3.52 的映射：AI判定误报/构建POC成功/判定为漏洞/判定错误/验证未成功/已忽略）
const aiVerdictInfo = computed(() => {
  const f = selectedFinding.value
  return f ? aiVerdictOfFinding(f) : null
})

// 「是否误报」一句话结论
const aiFalsePositiveText = computed(() => {
  const f = selectedFinding.value
  if (!f) return ''
  switch (String(f.Status || '')) {
    case 'false_positive':
      return '是 —— AI 判定为误报（非真实漏洞）'
    case 'confirmed':
      return f.PocVerified ? t('CaResult.Verdict.NoExploited') : t('CaResult.Verdict.NoSourceOnly')
    case 'ignored':
      return t('CaResult.Verdict.IgnoredManual')
    default:
      return t('CaResult.Verdict.PendingNoConclusion')
  }
})

// POC 构建/验证结论标签（**组口径**，2026-09-17）
// 原先只看 `selectedFinding`（= 去重组的代表条目），而自动审计按代码位置去重后只验证组内
// 一条变体，代表条目常常正是"没被验证的那条"→ 详情写「未构建 POC」而列表标签写「AI验证未成功」。
// 现取组内状态，与列表标签、树 chip 同源；被尝试/被验证的变体名另行标注。
const pocTagText = computed(() => {
  if (!selectedFinding.value) return ''
  const st = pocGroup.value
  if (st.verified) return st.verifiedBy ? `POC 验证成功（组内「${st.verifiedBy}」变体实测）` : t('CaResult.Poc.Verified')
  if (st.attempted) return st.attemptedBy ? `POC 未验证成功（组内「${st.attemptedBy}」变体已尝试）` : t('CaResult.Poc.NotVerified')
  // 源码级判定（confirmed）但从未实测（2026-09-20，用户实测反馈）：标签必须点明"这是源码判定"，
  // 否则「AI判定为漏洞」与「未构建 POC」并排出现，用户只能得出"AI 漏了报文"这个错误结论。
  // 详见 utils/caPocPackets.ts 的 pocGroupState / pocEmptyReason 注释。
  if (st.confirmed) return t('CaResult.Poc.NotBuiltSourceOnly')
  return t('CaResult.Poc.NotBuilt')
})
const pocTagCls = computed(() => {
  if (!selectedFinding.value) return ''
  const st = pocGroup.value
  if (st.verified) return 'ok'
  if (st.attempted) return 'fail'
  return 'none'
})
// 跳到"真有 POC 报文"的那一条发现（同文件内的另一处代码；用户点 chip 后找不到报文时的出口）
function jumpToPocGroup(): void {
  const g = pocElsewhere.value?.group
  if (!g) return
  selectFinding(g)
  void $alert.info?.(t('CaResult.Alert.SwitchedToPocFinding'),
    pocElsewhere.value?.line ? `L${pocElsewhere.value.line}（${pocElsewhere.value.variant} 变体）的报文见「请求报文 / 响应报文」页签` : '', 3000)
}

// ---- 子页签与多报文（2026-09-13）----
// AI 审计结果页签内的三个子页签：基本信息 / 请求报文 / 响应报文
// AI 审计结果内的子页签（基本信息/请求报文/响应报文）：
// 初值取用户上次选中的子页签，切换漏洞时**保留**（2026-09-16 用户要求：
// "选中的是响应报文，切换漏洞时也要保留，否则每选一个漏洞就得来回切换一次"）。
const aiSubTab = ref<CaAiSubTab>(getRememberedCaAiSubTab())
watch(aiSubTab, (t) => setRememberedCaAiSubTab(t))

// POC 验证报文：优先解析后端多报文字段 PocPackets（JSON 数组），
// 否则回退单报文 PocRequest/PocResponse（历史数据只有单报文）。
// 解析算法抽到 utils/caPocPackets.ts（纯函数 + 单测），这里只做取值与钳制。
//
// 2026-09-16 作用域对齐（用户实测反馈："标签写 POC成功1，但没有请求报文，怎么判的成功？"）：
// 列表行/树节点的标签是**整组**最强判定，而选中项是组内**代表条目**（`g.rep`）——
// 组内 A 变体 POC 成功、代表条目 B 未验证时，标签说"成功"、详情说"尚未验证"，而那条真有
// 报文的命中在面板里**点不到**（列表一行 = 一个去重组）。这里把报文来源对齐到与标签相同的作用域：
// 优先选中行自身，其次同组内 PocVerified 的命中（与「POC成功」标签同源），并在界面标注来源。
type PocPacket = CaPocPacketView
const selectedGroup = computed<CaGroup | null>(() => {
  const f = selectedFinding.value
  if (!f) return null
  return fileFindings.value.find((g) => g.rep?.Id === f.Id) || null
})
const pocSource = computed<CaPocPacketSource>(() =>
  pickPocPacketSource(selectedFinding.value, selectedGroup.value?.rows || []))
const pocPackets = computed<PocPacket[]>(() => pocSource.value.packets)

// 组口径的 POC 状态与空态文案（2026-09-17，用户实测反馈）：
// 「基本信息」的 POC 结论与空态文案此前只看**代表条目**（`g.rep`），而列表行标签/树 chip 是
// **组口径**（`aiVerdictOfGroup` 取组内最强）。自动审计按代码位置去重、只验证组内一条变体，
// 于是"被验证的那条"往往不是 rep——同一条目上就出现
// "列表写 AI验证未成功 / 详情写本条自身未做 AI 验证（未构建 POC）"的自相矛盾，
// 且组内那次尝试的失败原因（存在另一行上）在界面上完全不可见。
// 现将详情侧也统一到组口径，并说明是组内**哪一条变体**被尝试/被验证。
const pocGroup = computed(() => pocGroupState(selectedFinding.value, selectedGroup.value?.rows || []))
// 同文件里真正持有报文的**另一处代码**（跨行不复用报文，只给跳转；理由见 caPocPackets.ts）
const pocElsewhere = computed<CaPocElsewhere | null>(() =>
  findPocPacketsElsewhere(fileFindings.value, selectedGroup.value?.key || ''))
const pocEmptyMsg = computed<string>(() => pocEmptyReason({
  rep: selectedFinding.value,
  siblings: selectedGroup.value?.rows || [],
  elsewhere: pocElsewhere.value,
  variantLabel: ruleVariantLabel(selectedFinding.value?.RuleName || ''),
}))
// 「基本信息」展示的 POC 元信息（方法/URL/状态码）取自**实际发出请求的那条命中**：
// rep 自身没有报文而同组变体有时，仍显示真实报文的方法与 URL，而不是一片空白。
const pocEvidence = computed<any>(() => pocSource.value.finding || selectedFinding.value)
// 报文来自同组变体时，方法/URL/状态码要按该变体标注，避免被误读成"本条发出的"
const pocEvidenceFromSibling = computed<boolean>(() => pocSource.value.fromSibling)
const pocIdx = ref(0)
// 报文序号钳制：切到另一条发现时条数不同，越界会显示空报文（详见 clampPacketIndex 注释）
watch(pocPackets, () => { pocIdx.value = clampPacketIndex(pocIdx.value, pocPackets.value.length) })
const emptyPacket: PocPacket = { request: '', response: '', method: '', url: '', statusCode: 0, error: '', round: 0, protocol: '', dryRun: false }
// 取当前报文：索引再钳一次（pocIdx 可能被 watch 之外的路径改动，越界会显示空报文）
const curPacket = computed<PocPacket>(() => pocPackets.value[clampPacketIndex(pocIdx.value, pocPackets.value.length)] || emptyPacket)
// 协议识别（2026-09-16）：TCP/UDP 型 POC 的报文是 hex 原始数据而非 HTTP 报文，
// 界面需在其上提示「TCP/UDP 对应的 POC 数据（Hex）」（用户明确要求）。
// 空值按 http 兼容（历史数据与旧链路没有该字段）。
const curPacketIsRaw = computed<boolean>(() => {
  const p = String(curPacket.value.protocol || '').toLowerCase()
  return p === 'tcp' || p === 'udp'
})
const curPacketProtocolLabel = computed<string>(() => {
  const p = String(curPacket.value.protocol || '').toLowerCase()
  return p === 'tcp' ? 'TCP' : p === 'udp' ? 'UDP' : 'HTTP'
})
// 危险操作「已构建但未发送」（2026-09-16，用户诉求）：这类 POC 是按审计规则构建的**具体请求**，
// 但为避免目标数据脏写/大量文件写入**没有发出去**，所以必然没有响应报文。
// 界面必须显式说明，否则用户会以为"漏抓了响应"。
const curPacketDryRun = computed<boolean>(() => !!curPacket.value.dryRun)
function stepPacket(delta: number): void {
  const n = pocIdx.value + delta
  if (n >= 0 && n < pocPackets.value.length) pocIdx.value = n
}
// 当前子页签对应的报文文本（请求/响应共用同一报文序号）。
// 行切分、分词与 HTML 合成已下沉到 VirtualPacketViewer：只处理可视行，
// 不再在 computed 里 split 全文 / 全量 runMode（600KB 报文会卡死主线程）。
const curPacketText = computed<string>(() =>
  aiSubTab.value === 'req' ? curPacket.value.request : curPacket.value.response)
/** 请求/响应 Hex 视图开关（只读；与重放的 Hex 按钮同口径） */
const pktHexMode = ref(false)
/** HTTP 报文按 UTF-8 还原字节；TCP/UDP 的 hex 串交给 HexEditor 自己解析 */
const curPacketHexBytes = computed<Uint8Array | null>(() => {
  if (curPacketIsRaw.value) return null
  return new TextEncoder().encode(curPacketText.value || '')
})
/** Hex 模式下右键交给 HexEditor 自己的复制/搜索菜单；文本模式才弹报文菜单 */
function onPktBodyCtxMenu(e: MouseEvent): void {
  if (pktHexMode.value) return
  openPktCtxMenu(e)
}

// ---- 等级：双击徽标出现下拉修改（2026-09-13，替换原先常驻的 4 个等级按钮）----
const levelEditing = ref(false)
const levelSelectEl = ref<HTMLSelectElement | null>(null)
function startLevelEdit(): void {
  levelEditing.value = true
  nextTick(() => levelSelectEl.value?.focus())
}
function pickLevel(e: Event): void {
  const lv = Number((e.target as HTMLSelectElement).value)
  levelEditing.value = false
  const f = selectedFinding.value
  if (!f || !lv) return
  markIds(selectedIds.value, f.Status, lv, false)
}

// 语言标签（按扩展名；详情「基本信息」展示）
const languageLabel = computed<string>(() =>
  selectedFinding.value ? (languageFromPath(selectedFinding.value.File) || '') : '')

// 复制到剪贴板（命中内容/报文通用）
function copyText(rawText: string): void {
  const s = String(rawText || '')
  if (!s) return
  navigator.clipboard?.writeText(s)
    .then(() => void $alert.success?.(t('common.copied'), '', 1200))
    .catch(() => void $alert.error?.(t('common.copyFailed'), t('CaResult.Alert.ManualCopy'), 2500))
}

// ── POC 报文右键菜单（3.538 发送到重放/爆破；3.567 补标准编辑动作） ──
const pktCtx = ref({ show: false, x: 0, y: 0 })

/** 当前子页签对应的报文文本 */
function pktCtxText(): string {
  const p = curPacket.value as any
  return String((aiSubTab.value === 'req' ? p?.request : p?.response) || '')
}

/**
 * 标准编辑动作（撤销 剪切·复制·粘贴 全选，3.567）。
 * ★ 本框**不是编辑器**，只是只读的逐行渲染视图 ⇒ 撤销/剪切/粘贴**刻意置灰**，
 *   复制（选中优先、无选中复制整份）与全选（选中整个报文容器）照常可用 ——
 *   与「编码解码 > MD 渲染」预览视图的处置完全一致。
 *   快捷键提示取自 `EDIT_KEYS`（与应用内其它报文框同源，不进语言包）。
 */
const pktEditItems = computed<any[]>(() => [
  { key: 'undo', label: t('common.undo'), keys: EDIT_KEYS.undo, disabled: true, dividerBefore: false, run: () => {} },
  { key: 'cut', label: t('common.cut'), keys: EDIT_KEYS.cut, disabled: true, dividerBefore: true, run: () => {} },
  { key: 'copy', label: t('common.copy'), keys: EDIT_KEYS.copy, disabled: false, dividerBefore: false, run: pktCtxCopy },
  { key: 'paste', label: t('common.paste'), keys: EDIT_KEYS.paste, disabled: true, dividerBefore: false, run: () => {} },
  { key: 'selectAll', label: t('common.selectAll'), keys: EDIT_KEYS.selectAll, disabled: false, dividerBefore: true, run: pktCtxSelectAll },
])

/** 点选标准编辑项：先关菜单再执行 */
function pickPktEditItem(it: any): void {
  if (it.disabled) return
  pktCtx.value.show = false
  it.run()
}

/** 复制：有选中文本就复制选中，否则复制整份报文（与标题栏「复制」按钮同一实现） */
function pktCtxCopy(): void {
  const sel = (typeof window !== 'undefined' && window.getSelection?.()?.toString()) || ''
  copyText(sel || pktCtxText())
}

/**
 * 全选：报文框已改为虚拟滚动，DOM 里只有视口附近的行 ⇒ 直接选容器会**静默漏掉**
 * 未渲染内容。这里用一个离屏 textarea 承载完整报文并选中，用户 Ctrl+C 复制到的
 * 仍是全文（与标题栏「复制」同口径）。
 */
let selectAllTa: HTMLTextAreaElement | null = null
function pktCtxSelectAll(): void {
  const text = pktCtxText()
  if (!text || typeof document === 'undefined') return
  if (!selectAllTa) {
    selectAllTa = document.createElement('textarea')
    selectAllTa.setAttribute('aria-hidden', 'true')
    selectAllTa.style.cssText = 'position:fixed;left:-9999px;top:0;width:1px;height:1px;opacity:0;'
    document.body.appendChild(selectAllTa)
  }
  selectAllTa.value = text
  selectAllTa.focus()
  selectAllTa.select()
}

function openPktCtxMenu(e: MouseEvent): void {
  pktCtx.value = { show: true, x: e.clientX, y: e.clientY }
  window.addEventListener('click', closePktCtxMenu, { once: true })
  window.addEventListener('contextmenu', closePktCtxMenu, { once: true })
}
function closePktCtxMenu(): void {
  pktCtx.value.show = false
  window.removeEventListener('click', closePktCtxMenu)
  window.removeEventListener('contextmenu', closePktCtxMenu)
}
onBeforeUnmount(() => {
  closePktCtxMenu()
  if (selectAllTa) {
    selectAllTa.remove()
    selectAllTa = null
  }
})

// 把 POC 报文送到「数据包重放」模块（2026-09-13）。
// 链路与扫描结果/AI 面板一致：eventBus 发 HttpReceivePacket 协议 → 切到重放 tab（tab 6）。
// 重放模块要求 RequestHeadersRaw 非空（否则判为非法数据包），故缺失时补一行 Host。
// 把 POC 报文送到「爆破列表」（2026-10-05）：与"送到重放"同款链路（eventBus + 切页签），
// 只是目标模块换成 tab 8100；报文按 UTF-8 字节传（爆破模板的既有口径）。
function sendPacketToBrute(pkt: PocPacket): void {
  if (!pkt?.request) {
    void $alert.info?.('无可爆破内容', t('CaResult.Alert.NoRequestToReplay'), 2500)
    return
  }
  let b64 = ''
  try {
    const bytes = new TextEncoder().encode(pkt.request)
    let bin = ''
    for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
    b64 = btoa(bin)
  } catch { /* 编码失败则只传文本 */ }
  // 真实连接地址（2026-12-03）：与 sendPacketToReplay 同源（报文 Host 头优先，兜底漏洞 URL 主机），
  // 爆破侧按它初始化步骤「真实连接地址」（真实地址 ≠ 报文 Host 头时它才是准的）
  const bruteHost = parseRawHttpRequest(pkt.request).host || hostOfUrl(pkt.url)
  eventBus.emit('newTask:sendToBrute', {
    requestText: pkt.request,
    rawBase64: b64,
    isHttps: isHttpsUrl(pkt.url),
    Domain: bruteHost || '',
  })
  window.dispatchEvent(new CustomEvent('ai-goto-brute'))
  void $alert.success?.(t('CaResult.Action.Brute'), t('CaResult.Hint.SendToBrute'), 2500)
}

function sendPacketToReplay(pkt: PocPacket): void {
  if (!pkt?.request) {
    void $alert.info?.('无可重放内容', t('CaResult.Alert.NoRequestToReplay'), 2500)
    return
  }
  const parsed = parseRawHttpRequest(pkt.request)
  const host = parsed.host || hostOfUrl(pkt.url)
  const https = isHttpsUrl(pkt.url)
  let headers = parsed.headersRaw
  if (!headers.trim()) headers = `Host: ${host || 'localhost'}\r\n`
  eventBus.emit('newTask:sendToReplayHTTP', {
    Method: parsed.method || pkt.method || 'GET',
    URL: parsed.path || '/',
    Domain: host,
    Proto: https ? 'https' : 'http',
    TLS: https ? 'https' : 'http',
    Title: `审计·${caRuleName(selectedFinding.value) || ''}`,
    RequestHeadersRaw: headers,
    RequestBody: parsed.bodyB64,
    // 把 AI 抓到的响应一并带过去，重放模块可对照展示
    RawResponseOriginal: pkt.response || '',
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay'))
}

// ---- 分割条拖拽 ----
function startDrag(e: MouseEvent): void {
  isDraggingSplit = true
  dragStartX = e.clientX
  dragStartWidth = leftWidth.value
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onDrag)
  document.addEventListener('mouseup', stopDrag)
}
function onDrag(e: MouseEvent): void {
  if (!isDraggingSplit) return
  let newWidth = dragStartWidth + (e.clientX - dragStartX)
  if (newWidth < MIN_LEFT) newWidth = MIN_LEFT
  const panel = codeBox.value?.closest('.car-panel') as HTMLElement | null
  const maxWidth = panel ? panel.offsetWidth * MAX_LEFT_RATIO : 800
  if (newWidth > maxWidth) newWidth = maxWidth
  leftWidth.value = newWidth
}
function stopDrag(): void {
  isDraggingSplit = false
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
}

// ---- tcpBus 订阅（fan-out 全量广播：回调按 c2 过滤 + parseData 解包；多实例按 TaskIde 归属过滤） ----
let offs: Array<() => void> = []
// 解包控制器回包 {CommandA,TaskIde,Data}：展开 Data 并保留 TaskIde（多实例归属过滤用）
function unwrap<T>(data: unknown): (T & { TaskIde?: string }) | null {
  const body = tcpBus.parseData(data) as { Data?: T; TaskIde?: string } | null
  if (!body) return null
  return Object.assign({}, body.Data ?? {}, { TaskIde: body.TaskIde }) as T & { TaskIde?: string }
}
onMounted(() => {
  // 虚拟滚动：挂载后量一次容器高度；窗口尺寸变化与数据变化后再量（首帧 clientHeight=0 时
  // computeVirtualWindow 走"全量渲染"分支，不会出现空树）。
  measureTreeViewport()
  window.addEventListener('resize', measureTreeViewport)
  if (typeof ResizeObserver !== 'undefined' && treeScrollEl.value) {
    treeResizeObs = new ResizeObserver(() => measureTreeViewport())
    treeResizeObs.observe(treeScrollEl.value)
  }
  offs.push(tcpBus.on('GetCaResultOverviewResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'GetCaResultOverviewResult') return
    const d = unwrap<{ Success?: boolean; Scans?: CaScanRow[]; TaskIde?: string; HasPackage?: boolean; AuditRunning?: boolean }>(data)
    if (d?.Scans) scans.value = d.Scans
    // 任务级上下文（2026-09-15）：只认本任务的回包，避免多面板并存时串状态
    if (!d?.TaskIde || d.TaskIde === taskIde.value) {
      hasAuditPackage.value = !!d?.HasPackage
      auditRunning.value = !!d?.AuditRunning
    }
    overviewLoaded.value = true
    // 首次自动选中本任务最新一轮
    if (!currentScanId.value && myScans.value.length > 0) {
      currentScanId.value = myScans.value[0].Id
      loadFindings()
    }
  }, false))
  // 历史批次对比结果（2026-09-14）：新增/已消失/未变 + 新增明细
  offs.push(tcpBus.on('CompareCaScansResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'CompareCaScansResult') return
    const d = unwrap<{
      Success?: boolean; Message?: string; TaskIde?: string
      BaseScanId?: string; TargetScanId?: string
      BaseTotal?: number; TargetTotal?: number
      NewCount?: number; FixedCount?: number; Unchanged?: number; MovedCount?: number
      Strategy?: string; NewFindings?: CaFindingRow[]
      NewTruncated?: boolean; FixedTruncated?: boolean
    }>(data)
    cmp.value.loading = false
    if (!d) return
    if (taskIde.value && d.TaskIde && d.TaskIde !== taskIde.value) return // 多实例：只认本任务
    if (!d.Success) {
      $alert.error(t('CaResult.Alert.CompareFailed'), d.Message || t('CaResult.UnknownReason'), 3000)
      return
    }
    const rows = (d.NewFindings || []).filter((f: any) => !taskIde.value || f.TaskIde === taskIde.value)
    cmp.value.baseScanId = d.BaseScanId || cmp.value.baseScanId
    cmp.value.targetScanId = d.TargetScanId || cmp.value.targetScanId
    cmp.value.newIds = new Set(rows.map(f => f.Id))
    cmp.value.newCount = d.NewCount || 0
    cmp.value.fixedCount = d.FixedCount || 0
    cmp.value.unchanged = d.Unchanged || 0
    cmp.value.movedCount = d.MovedCount || 0
    cmp.value.strategy = d.Strategy || ''
    cmp.value.active = true
    cmp.value.onlyNew = true
    if (d.NewTruncated) {
      $alert.warning('新增明细已截断', `新增 ${d.NewCount} 条，仅返回前 ${rows.length} 条明细（左侧树中其余新增仍可手动展开批次查看）`, 4000)
    }
    // 切到"对比批次"，并把新增明细暂存到首页回包后并入
    cmpPendingNew = rows
    if (d.TargetScanId && d.TargetScanId !== currentScanId.value) {
      currentScanId.value = d.TargetScanId
      selectedVulnKey.value = ''
      selectedPath.value = ''
      selectedFinding.value = null
      loadFindings() // 首页回包时会并入 cmpPendingNew
    } else {
      const seen = new Set(findingsAll.value.map(f => f.Id))
      for (const f of rows) if (!seen.has(f.Id)) findingsAll.value.push(f)
      cmpPendingNew = []
    }
    $alert.success(t('CaResult.Alert.CompareDone'),
      `新增 ${cmp.value.newCount} 条 · 已消失 ${cmp.value.fixedCount} 条 · 未变 ${cmp.value.unchanged} 条`, 3000)
  }, false))
  offs.push(tcpBus.on('GetCaFindingsResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'GetCaFindingsResult') return
    const d = unwrap<{
      Success?: boolean; ScanId?: string; Findings?: CaFindingRow[]; Mode?: string
      Total?: number; Offset?: number; Limit?: number; HasMore?: boolean
    }>(data)
    if (!d) return
    // 控制器回显 ScanId（CaResultView.go）：只接本实例当前/对比轮次的回包，多实例并存不串数据
    if (!d.ScanId || (d.ScanId !== currentScanId.value && d.ScanId !== prevScanId.value)) return
    const own = (d.Findings || []).filter((f: any) => !taskIde.value || f.TaskIde === taskIde.value)
    if (d.ScanId === currentScanId.value) {
      findingsLoading.value = false
      if (!d.Success) return
      // 分页（2026-09-14）：Offset>0 视为追加页；首页整批替换并记录总数/是否还有更多
      if ((d.Offset || 0) > 0) {
        const seen = new Set(findingsAll.value.map(f => f.Id))
        for (const f of own) if (!seen.has(f.Id)) findingsAll.value.push(f)
      } else {
        findingsAll.value = own // 首页：整批替换
      }
      // 对比模式：把服务端判定为"新增"的明细并入（它们可能不在已加载的分页里，
      // 必须并进来才能保证左侧树"只看新增"时一条不漏）
      if (cmpPendingNew.length) {
        const seen = new Set(findingsAll.value.map(f => f.Id))
        for (const f of cmpPendingNew) if (!seen.has(f.Id)) findingsAll.value.push(f)
        cmpPendingNew = []
        if (findingsTotal.value < findingsAll.value.length) findingsTotal.value = findingsAll.value.length
      }
      findingsTotal.value = d.Total ?? findingsAll.value.length
      findingsHasMore.value = !!d.HasMore
      // 轮次确定后取一次精确计数（菜单/二次确认用；防抖在 refreshPocBuildCount 内）
      refreshPocBuildCount()
      return
    }
  }, false))
  offs.push(tcpBus.on('CaFixGenerateResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'CaFixGenerateResult') return
    const d = unwrap<{ Success?: boolean; Message?: string }>(data)
    if (!d?.Success) {
      fixGenerating.value = false
      void $alert.error?.(t('CaResult.Alert.SubmitFailed'), d?.Message || '', 5000)
    }
  }, false))
  offs.push(tcpBus.on('VerifyCaFindingsResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'VerifyCaFindingsResult') return
    const d = unwrap<{ Success?: boolean; Message?: string }>(data)
    if (d?.Success) void $alert.success?.(t('CaResult.Alert.AiVerifyAccepted'), d.Message || '', 3000)
    else void $alert.error?.(t('CaResult.Alert.SubmitFailed'), d?.Message || '', 5000)
  }, false))
  offs.push(tcpBus.on('BuildCaPocResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'BuildCaPocResult') return
    const d = unwrap<{ Success?: boolean; Message?: string }>(data)
    if (d?.Success) void $alert.success?.(t('CaResult.Alert.BuildPocAccepted'), d.Message || '', 3500)
    else void $alert.error?.(t('CaResult.Alert.BuildPocFailed'), d?.Message || '', 5500)
  }, false))
  // 精确计数回包（CountCaPocBuild，2026-09-16）：只接受**最新一次请求**的回包。
  // 筛选变化快于回包时，"先发后到"的旧回包会覆盖新结果 → 用户按过时条数做决策。
  // ReqId 不匹配即丢弃（这是本指令唯一的时序保护，见 pocCountLatestReqId 的注释）。
  offs.push(tcpBus.on('CountCaPocBuildResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'CountCaPocBuildResult') return
    const d = unwrap<{ Success?: boolean; ReqId?: string; Total?: number; Limit?: number }>(data)
    if (!d) return
    if (String(d.ReqId || '') !== pocCountLatestReqId) return
    if (!d.Success) { invalidatePocCount(); return }
    const n = Number(d.Total)
    pocCountServerTotal.value = Number.isFinite(n) && n >= 0 ? Math.floor(n) : null
  }, false))
  offs.push(tcpBus.on('PushCaFindingsResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'PushCaFindingsResult') return
    const d = unwrap<{ Success?: boolean; Message?: string; NoPacketCnt?: number }>(data)
    // 无 POC 报文的发现不推送（2026-09-16 新增口径）：扫描结果只收录可复现的漏洞，
    // 单独提示用户先跑「AI 验证」构建 POC，避免与"推送失败"混淆
    const noPacket = Number(d?.NoPacketCnt || 0)
    if (noPacket > 0) {
      void $alert.info?.(t('CaResult.Alert.PartiallyPushed'),
        `${noPacket} 条发现因缺少 POC 报文未推送到扫描结果（扫描结果只收录可复现的漏洞）。请先对这些发现执行「AI 验证」，AI 会构造并真实发送 POC 取得报文，之后再推送。`,
        6000)
    }
    if (d?.Success) {
      if (noPacket === 0) void $alert.success?.(t('CaResult.Alert.PushSuccess'), d.Message || '', 3000)
    } else void $alert.error?.(t('CaResult.Alert.PushFailed'), d?.Message || '', 5000)
    reload()
  }, false))
  offs.push(tcpBus.on('CaFixResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'CaFixResult') return
    const d = unwrap<{ Ok?: boolean; FindingId?: string; FixAdvice?: string; FixCode?: string }>(data)
    if (!d?.FindingId) return
    // FindingId 全局唯一：只更新持有该发现的实例生效
    const target = findingsAll.value.find(f => f.Id === d.FindingId)
    if (!target) return
    fixGenerating.value = false
    if (d.Ok) {
      target.FixCode = d.FixCode || ''
      if (d.FixAdvice) target.FixAdvice = d.FixAdvice
      if (selectedFinding.value && selectedFinding.value.Id === d.FindingId) {
        selectedFinding.value = { ...selectedFinding.value, FixCode: d.FixCode || '', FixAdvice: d.FixAdvice || selectedFinding.value.FixAdvice }
      }
      void $alert.success?.(t('CaResult.Alert.FixCodeGenerated'), t('CaResult.Hint.SeeVulnDetail'), 2500)
    } else {
      void $alert.error?.(t('CaResult.Alert.FixCodeFailed'), d?.FixAdvice || '', 5000)
    }
  }, false))
  offs.push(tcpBus.on('CaVerifyResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'CaVerifyResult') return
    const d = unwrap<{ OkCnt?: number; FailCnt?: number }>(data)
    void $alert.info?.(t('CaResult.Alert.AiVerifyDone'), `成功 ${d?.OkCnt ?? 0} 条、失败 ${d?.FailCnt ?? 0} 条，结论已回填`, 5000)
    loadFindings()
    loadOverview()
  }, false))
  offs.push(tcpBus.on('MarkCaFindingsResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'MarkCaFindingsResult') return
    const d = unwrap<{ Success?: boolean; OkCnt?: number; FailCnt?: number }>(data)
    if (d?.Success) void $alert.success?.(t('CaResult.Alert.MarkSuccess'), '', 1200)
    else void $alert.error?.(t('CaResult.Alert.MarkFailed'), `成功 ${d?.OkCnt ?? 0} / 失败 ${d?.FailCnt ?? 0}`, 4000)
    reload()
  }, false))
  offs.push(tcpBus.on('GetCaFileContentResult', (_c1, c2, _c3, _c4, _s, data) => {
    if (c2 !== 'GetCaFileContentResult') return
    const d = unwrap<{
      Success?: boolean; Content?: string; Path?: string; Message?: string
      Truncated?: boolean; TruncatedMode?: string; OriginBytes?: number; MaxBytes?: number
    }>(data)
    // 多实例并存：回包带 TaskIde（CaResultView.go ToJson 第二参），只接本任务的
    if (taskIde.value && d?.TaskIde && d.TaskIde !== taskIde.value) return
    // 污点路径分析页签的代码查看器（独立请求路径）优先处理
    if (taintCodePendingPath && d?.Path === taintCodePendingPath) {
      taintCodeLoading.value = false
      if (d?.Success) {
        taintCodeLines.value = (d.Content || '').split('\n')
        taintCodeError.value = ''
        taintCodeTruncTip.value = buildTruncTip(d)
        taintCodeLoadedPath = d.Path || ''
      } else {
        taintCodeLines.value = []
        taintCodeError.value = d?.Message || t('CaResult.Empty.CodeUnavailable')
      }
      scrollTaintCode()
      return
    }
    // 丢弃过期回包：快速切换文件时只接受"当前请求路径"的内容，避免串显
    if (d?.Path && d.Path !== codeFilePath) return
    if (d?.Success) {
      codeLines.value = (d.Content || '').split('\n')
      codeError.value = ''
      codeTruncated.value = !!d.Truncated
      codeTruncatedTip.value = buildTruncTip(d)
    } else {
      codeLines.value = []
      // 直接展示控制器返回的具体原因（如「文件不在审计包中或不可读」），不再只显示笼统文案
      codeError.value = d?.Message ? `（${d.Message}）` : t('CaResult.Empty.CodeUnavailableParen')
    }
    scrollToHit()
  }, false))
  document.addEventListener('click', handleGlobalClick)
  loadOverview()
})
onUnmounted(() => {
  offs.forEach(f => f()); offs = []
  stopOverviewPolling() // 审计中轮询定时器必须清理（否则面板反复挂载累积定时器）
  document.removeEventListener('click', handleGlobalClick)
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
  // 虚拟滚动的监听与观察器必须清理，否则面板反复挂载会累积监听（内存泄漏）
  window.removeEventListener('resize', measureTreeViewport)
  if (treeResizeObs) { treeResizeObs.disconnect(); treeResizeObs = null }
})
</script>

<style src="@/components/css/CodeAuditResultPanel.css" scoped></style>
