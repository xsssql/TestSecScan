<template>
  <div class="finger-panel">
    <!-- ── Tab 头 ─────────────────────────────────────── -->
    <div class="finger-tabs">
      <button class="finger-tab" :class="{ active: activeTab === 'task' }" @click="switchTab('task')">
        <svg class="tab-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        {{ $t('Fingerprint.Tab.Task') }}
      </button>
      <button class="finger-tab" :class="{ active: activeTab === 'lib' }" @click="switchTab('lib')">
        <svg class="tab-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/></svg>
        {{ $t('Fingerprint.Tab.Lib') }}
      </button>
      <button class="finger-tab" :class="{ active: activeTab === 'edit', editing: editMode === 'edit' }"
        :title="editMode === 'edit' ? $t('Fingerprint.Edit.EditingTip', { id: editForm.RuleIde }) : ''"
        @click="switchTab('edit')">
        <span v-if="editMode === 'edit'" class="editing-dot"></span>
        <svg class="tab-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        {{ $t('Fingerprint.Tab.Edit') }}
      </button>
    </div>

    <!-- ── Tab 1：指纹识别 ─────────────────────────────── -->
    <div v-show="activeTab === 'task'" class="finger-body task-body">
      <!-- 气球提示（2026-10-24 用户需求）：面板内全部功能用 TipBubble 自解释；
           宽度 100% 的输入框（textarea）把气泡挂到标签文字上，其余直接包住控件本体 -->
      <!-- 发起识别（2026-10-28 紧凑化）：标题 + 目标 URL + 开始识别同一行，其余控件一行；
           此前标题/label/textarea(4 行)/控件/按钮各占多行，卡片占掉任务历史的高度 -->
      <div class="panel-card launch-card">
        <div class="launch-top">
          <span class="launch-title">{{ $t('Fingerprint.Task.LaunchTitle') }}</span>
          <TipBubble class="launch-target-wrap" :content="$t('Fingerprint.Tip.Targets')">
            <textarea v-model="targetsInput" class="finger-textarea launch-targets" rows="2"
              :placeholder="$t('Fingerprint.Task.TargetsTip')"></textarea>
          </TipBubble>
          <TipBubble class="launch-start-wrap" :content="$t('Fingerprint.Tip.Start')" :max-width="420">
            <button class="finger-btn primary launch-start" :disabled="starting" @click="startTask">
              {{ starting ? $t('Fingerprint.Task.Starting') : $t('Fingerprint.Task.Start') }}
            </button>
          </TipBubble>
        </div>
        <div class="launch-controls">
          <label class="launch-label">{{ $t('Fingerprint.Task.Node') }}</label>
          <TipBubble :content="$t('Fingerprint.Tip.Node')">
            <select v-model="nodeInput" class="finger-input node-input compact">
              <option value="">{{ $t('Fingerprint.Task.NodeAuto') }}</option>
              <option v-for="n in nodeOptions" :key="n.NodeUUID" :value="n.NodeUUID">{{ nodeOptionText(n) }}</option>
            </select>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.NodeRefresh')">
            <button class="finger-btn tiny ghost node-refresh" @click="loadOnlineNodes">{{ $t('Fingerprint.Task.NodeRefresh') }}</button>
          </TipBubble>
          <span class="launch-sep"></span>
          <label class="launch-label">{{ $t('Fingerprint.Task.Concurrency') }}</label>
          <TipBubble :content="$t('Fingerprint.Tip.Concurrency')">
            <input v-model.number="concurrency" type="number" min="1" max="64" class="finger-input num-input compact" />
          </TipBubble>
          <label class="launch-label">{{ $t('Fingerprint.Task.Timeout') }}</label>
          <TipBubble :content="$t('Fingerprint.Tip.Timeout')">
            <input v-model.number="timeoutSec" type="number" min="1" max="30" class="finger-input num-input compact" />
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.DeepProbe')">
            <label class="checkbox-label compact">
              <input v-model="deepProbe" type="checkbox" />{{ $t('Fingerprint.Task.DeepProbe') }}
            </label>
          </TipBubble>
        </div>
        <div v-if="startErr" class="finger-error">{{ startErr }}</div>
      </div>

      <!-- 任务历史（2026-10-24 美化+分页）：对齐指纹库表格质感（粘性表头/斑马纹/悬浮高亮/选中描边），
           补 handlePush 缺失的 FingerTaskList 回包分支（此前历史表永远空白），新增 上一页/下一页/页码 分页
           高度占比 taskHistoryPct% 可拖拽（2026-10-27 用户需求：识别结果与任务历史之间高度可调节） -->
      <div class="panel-card task-history-card" :style="{ flexBasis: taskHistoryPct + '%' }">
        <div class="card-title">
          {{ $t('Fingerprint.Task.History') }}
          <TipBubble :content="$t('Fingerprint.Tip.Refresh')">
            <button class="finger-btn tiny ghost" @click="loadTaskList()">{{ $t('Fingerprint.Common.Refresh') }}</button>
          </TipBubble>
        </div>
        <div class="scroll-area">
          <table class="finger-table task-table">
            <colgroup>
              <col />
              <col style="width: 104px" />
              <col style="width: 168px" />
              <col style="width: 96px" />
              <col style="width: 148px" />
              <col style="width: 58px" />
            </colgroup>
            <thead>
              <tr>
                <th>{{ $t('Fingerprint.Task.Name') }}</th>
                <th>{{ $t('Fingerprint.Task.Status') }}</th>
                <th>{{ $t('Fingerprint.Task.Progress') }}</th>
                <th>{{ $t('Fingerprint.Task.Node') }}</th>
                <th>{{ $t('Fingerprint.Task.CreateTime') }}</th>
                <th class="th-actions">{{ $t('Fingerprint.Common.Actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="task in taskList" :key="task.TaskIde" :class="{ selected: task.TaskIde === selectedTaskIde }"
                @click="openTaskDetail(task)" @contextmenu.prevent="openTaskCtxMenu($event, task)">
                <td class="name-cell">
                  <TipBubble :content="$t('Fingerprint.Tip.RowOpen')">
                    <span class="name-main">{{ task.TaskName }}</span>
                  </TipBubble>
                  <TipBubble :content="taskTargetsText(task)" :disabled="!taskTargetsText(task)">
                    <span class="name-site mono">{{ taskTarget(task) }}</span>
                  </TipBubble>
                </td>
                <td><span class="status-badge" :class="statusClass(task.Status)"><i class="status-dot"></i>{{ statusText(task.Status) }}</span></td>
                <td>
                  <div class="progress-cell">
                    <!-- 2026-10-28：百分比钳制在 0-100（异常数据 Done>Total 不得撑破进度条） -->
                    <div class="progress-bar"><div class="progress-fill"
                      :style="{ width: taskProgressPct(task) + '%' }"></div></div>
                    <span class="progress-num">{{ task.DoneDomains }}/{{ task.TotalDomains }}</span>
                  </div>
                </td>
                <td class="dim-id">
                  <TipBubble :content="task.NodeUUID" :disabled="!task.NodeUUID">{{ shortNode(task.NodeUUID) }}</TipBubble>
                </td>
                <td class="time-cell">{{ task.CreateTime }}</td>
                <td class="cell-actions">
                  <TipBubble :content="$t('Fingerprint.Tip.DeleteTask')">
                    <button class="icon-btn danger" @click.stop="deleteTask(task)">
                      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
                    </button>
                  </TipBubble>
                </td>
              </tr>
              <tr v-if="taskList.length === 0">
                <td colspan="6" class="empty-row">{{ $t('Fingerprint.Task.Empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="lib-pager task-pager">
          <span class="pager-info">{{ $t('Fingerprint.Page.RangeInfo', { from: taskRange.from, to: taskRange.to, total: taskTotal }) }}</span>
          <div class="pager-right">
            <TipBubble :content="$t('Fingerprint.Tip.PageSize')">
              <label class="page-size-wrap">
                {{ $t('Fingerprint.Page.PageSize') }}
                <select v-model.number="taskPageSize" class="page-size-select" @change="loadTaskList(1)">
                  <option v-for="s in TASK_PAGE_SIZES" :key="s" :value="s">{{ s }}</option>
                </select>
              </label>
            </TipBubble>
            <div class="pager-btns">
              <TipBubble :content="$t('Fingerprint.Tip.First')">
                <button class="pg-btn" :disabled="taskPage <= 1" @click="loadTaskList(1)">«</button>
              </TipBubble>
              <button class="pg-btn" :disabled="taskPage <= 1" @click="loadTaskList(taskPage - 1)">‹ {{ $t('Fingerprint.Common.Prev') }}</button>
              <template v-for="(n, ni) in taskPageNums" :key="ni">
                <span v-if="n === 0" class="pg-ellipsis">…</span>
                <button v-else class="pg-btn" :class="{ active: n === taskPage }" @click="loadTaskList(n)">{{ n }}</button>
              </template>
              <button class="pg-btn" :disabled="taskPage >= taskTotalPages" @click="loadTaskList(taskPage + 1)">{{ $t('Fingerprint.Common.Next') }} ›</button>
              <TipBubble :content="$t('Fingerprint.Tip.Last')">
                <button class="pg-btn" :disabled="taskPage >= taskTotalPages" @click="loadTaskList(taskTotalPages)">»</button>
              </TipBubble>
            </div>
          </div>
        </div>
      </div>

      <!-- 识别结果与任务历史之间的高度拖拽条（2026-10-27） -->
      <div v-if="selectedTaskIde" class="panel-drag-bar" :title="$t('Fingerprint.Tip.DragHeight')"
        @mousedown.prevent="startPanelDrag"></div>

      <div v-if="selectedTaskIde" class="panel-card result-card">
        <div class="card-title">
          {{ $t('Fingerprint.Result.Title', { name: selectedTaskName }) }}
          <TipBubble :content="$t('Fingerprint.Tip.ResultRefresh')">
            <button class="finger-btn tiny ghost" @click="loadTaskDetail">{{ $t('Fingerprint.Common.Refresh') }}</button>
          </TipBubble>
        </div>
        <div class="scroll-area">
          <!-- 2026-10-28 渲染根因修复：v-for 不能直接遍历 Map——Vue 3 的 renderList 对
               Map 走 Symbol.iterator 分支，`(group, domain)` 实际拿到的是 [key,value]
               整个 entry 数组和数字下标（结果区显示域名 "0"、链路永远"暂无结果"）。
               统一在 computed 里拍平成数组（domain 显式携带），模板按数组遍历。 -->
          <div v-for="group in resultGroups" :key="group.domain" class="result-domain">
            <div class="domain-line">
              <span class="domain-dot"></span>{{ group.domain }}
            </div>
            <!-- group.chain 理论上恒存在，但渲染崩溃会中断整个组件更新（曾导致结果区白屏
                 与任务历史"选中多行"的 DOM 错乱）——?. 全防御（2026-10-27） -->
            <FingerChainView :main="group.chain?.main ?? []" :badges="group.chain?.badges ?? []"
              :empty-text="$t('Fingerprint.Result.Empty')" />
            <details v-if="(group.evidence?.length ?? 0) > 0" class="evidence-box">
              <summary>{{ $t('Fingerprint.Result.Evidence', { n: group.evidence.length }) }}</summary>
              <div v-for="(ev, ei) in group.evidence ?? []" :key="ei" class="evidence-line">
                <span class="ev-tech">{{ ev.techName }}</span>
                <span class="ev-src">[{{ ev.Source }}]</span>
                <span class="ev-text">{{ ev.Matched }}</span>
              </div>
            </details>
          </div>
          <div v-if="resultRows.length === 0" class="empty-row">{{ $t('Fingerprint.Result.Empty') }}</div>
        </div>
      </div>
    </div>

    <!-- ── Tab 2：指纹库列表 ────────────────────────────── -->
    <div v-show="activeTab === 'lib'" class="finger-body lib-body">
      <div class="panel-card lib-toolbar-card">
        <div class="lib-toolbar">
          <TipBubble :content="$t('Fingerprint.Tip.LibSearch')">
            <input v-model="libKeyword" class="finger-input search-input"
              :placeholder="$t('Fingerprint.Lib.SearchTip')" @keyup.enter="loadLib(1)" />
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.LibDim')">
            <select v-model="libDim" class="finger-input dim-select" @change="loadLib(1)">
              <option value="">{{ $t('Fingerprint.Lib.AllDims') }}</option>
              <option v-for="d in DIMS" :key="d" :value="d">{{ dimText(d) }}</option>
            </select>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.LibSearchBtn')">
            <button class="finger-btn small" @click="loadLib(1)">{{ $t('Fingerprint.Lib.Search') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.LibNew')">
            <button class="finger-btn small primary" @click="newEntry">{{ $t('Fingerprint.Lib.New') }}</button>
          </TipBubble>
          <span class="toolbar-gap"></span>
          <TipBubble :content="$t('Fingerprint.Tip.SelCount')">
            <span v-if="shareSel.size > 0" class="sel-count-chip">
              {{ $t('Fingerprint.Lib.SelectedCount', { n: shareSel.size }) }}
            </span>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.Share')">
            <button class="finger-btn small" :disabled="cloudBusy" @click="shareCloud">{{ $t('Fingerprint.Cloud.Share') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.Pull')">
            <button class="finger-btn small" :disabled="cloudBusy" @click="pullCloud">{{ $t('Fingerprint.Cloud.Pull') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.PushNodes')">
            <button class="finger-btn small" @click="pushNodes">{{ $t('Fingerprint.Cloud.PushNodes') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.Reseed')">
            <button class="finger-btn small ghost" :disabled="reseeding" @click="reseedLib">{{ $t('Fingerprint.Lib.Reseed') }}</button>
          </TipBubble>
        </div>
        <!-- 暂缓区提示（2026-10-24）：导入先入暂缓区，确认后才永久写入 -->
        <div v-if="importStaging" class="staging-banner">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" class="staging-ico"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
          <span class="staging-text">{{ $t('Fingerprint.Staging.Banner', { file: importStaging.fileName, n: importStaging.entries.length }) }}</span>
          <span class="toolbar-gap"></span>
          <TipBubble :content="$t('Fingerprint.Tip.StagingConfirm')">
            <button class="finger-btn small primary" :disabled="importing" @click="confirmImport">
              {{ importing ? $t('Fingerprint.Common.Saving') : $t('Fingerprint.Ctx.ConfirmImport') }}
            </button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.StagingUndo')">
            <button class="finger-btn small ghost" :disabled="importing" @click="undoImport">{{ $t('Fingerprint.Ctx.UndoImport') }}</button>
          </TipBubble>
        </div>
        <div v-if="libTotal === 0" class="cloud-msg">
          {{ $t('Fingerprint.Lib.EmptyHint') }}
          <TipBubble :content="$t('Fingerprint.Tip.Reseed')">
            <button class="finger-btn tiny primary" :disabled="reseeding" @click="reseedLib">{{ $t('Fingerprint.Lib.Reseed') }}</button>
          </TipBubble>
        </div>
        <div v-if="cloudMsg" class="cloud-msg" :class="{ ok: cloudOk }">{{ cloudMsg }}</div>
      </div>
      <div class="panel-card lib-table-card">
        <div class="scroll-area">
          <table class="finger-table lib-table">
            <colgroup>
              <col v-for="(c, ci) in libColDefs" :key="c.key" :style="{ width: libColWidths[ci] + 'px' }" />
            </colgroup>
            <thead>
              <tr>
                <th class="th-check">
                  <TipBubble :content="$t('Fingerprint.Tip.SelAll')">
                    <input type="checkbox" :checked="pageAllChecked" :indeterminate="pageSomeChecked"
                      @change="togglePageAll" />
                  </TipBubble>
                </th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Name') }}</span><span class="col-resizer" @mousedown="startColResize($event, 1)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Id') }}</span><span class="col-resizer" @mousedown="startColResize($event, 2)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Dim') }}</span><span class="col-resizer" @mousedown="startColResize($event, 3)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Chain') }}</span><span class="col-resizer" @mousedown="startColResize($event, 4)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.MatchContent') }}</span><span class="col-resizer" @mousedown="startColResize($event, 5)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Rules') }}</span><span class="col-resizer" @mousedown="startColResize($event, 6)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Kind') }}</span><span class="col-resizer" @mousedown="startColResize($event, 7)"></span></th>
                <th><span class="th-inner">{{ $t('Fingerprint.Lib.Enabled') }}</span><span class="col-resizer" @mousedown="startColResize($event, 8)"></span></th>
                <th class="th-actions">{{ $t('Fingerprint.Common.Actions') }}</th>
              </tr>
            </thead>
            <!-- 暂缓区预览（2026-10-24）：导入条目未落库，琥珀色标识；只显示前 20 条 -->
            <tbody v-if="importStaging" class="staging-body">
              <tr v-for="entry in importStaging.entries.slice(0, 20)" :key="'staging-' + entry.RuleIde" class="staging-row">
                <td class="cell-check"></td>
                <td class="name-cell">
                  <span class="staging-badge">{{ $t('Fingerprint.Staging.Badge') }}</span>
                  <span class="name-main">{{ entry.NameCN || entry.NameEN || entry.RuleIde }}</span>
                </td>
                <td class="mono dim-id">{{ entry.RuleIde }}</td>
                <td><span class="dim-chip" :class="'dimchip-' + (entry.Dim || 'app')">{{ dimText(entry.Dim || 'app') }}</span></td>
                <td class="chain-cell">
                  <div v-if="(entry.Implies || []).length" class="chain-briefs">
                    <span v-for="(imp, ii) in entry.Implies.slice(0, 2)" :key="ii" class="chain-chip">{{ imp }}</span>
                    <span v-if="entry.Implies.length > 2" class="match-more">+{{ entry.Implies.length - 2 }}</span>
                  </div>
                  <span v-else class="none-mark">—</span>
                </td>
                <td class="match-cell">
                  <div class="match-briefs">
                    <span v-for="(b, bi) in ruleBriefs(entry)" :key="bi" class="match-brief"
                      :title="b.title ? (b.src + ' · ' + b.match + ' · ' + b.title) : (b.src + ' · ' + b.match)">
                      <span class="mb-mode">{{ srcText(b.src) }}·{{ matchText(b.match) }}</span>
                      <span v-if="b.value" class="mb-val">{{ b.value }}</span>
                    </span>
                    <span v-if="(entry.Rules || []).length > 2" class="match-more">+{{ entry.Rules.length - 2 }}</span>
                  </div>
                </td>
                <td class="num-cell"><span v-if="entry.Rules.length > 0">{{ entry.Rules.length }}</span><span v-else class="none-mark warn">0</span></td>
                <td><span class="kind-chip kind-custom">{{ $t('Fingerprint.Lib.KindCustom') }}</span></td>
                <td>
                  <label class="modern-switch small-switch">
                    <input type="checkbox" :checked="entry.Enabled" disabled />
                    <span class="switch-slider"></span>
                  </label>
                </td>
                <td class="cell-actions none-mark">—</td>
              </tr>
              <tr v-if="importStaging.entries.length > 20" class="staging-row">
                <td :colspan="libColDefs.length" class="staging-more-cell">
                  {{ $t('Fingerprint.Staging.MoreNote', { shown: 20, total: importStaging.entries.length }) }}
                </td>
              </tr>
            </tbody>
            <tbody>
              <tr v-for="entry in libList" :key="entry.RuleIde"
                :class="{ checked: shareSel.has(entry.RuleIde) }"
                @contextmenu.prevent="openLibCtxMenu($event, entry)">
                <td class="cell-check">
                  <TipBubble :content="$t('Fingerprint.Tip.RowCheck')">
                    <input type="checkbox" :checked="shareSel.has(entry.RuleIde)" @change="toggleShareSel(entry.RuleIde)" />
                  </TipBubble>
                </td>
                <td class="name-cell">
                  <span class="name-main">{{ entry.NameCN || entry.NameEN || entry.RuleIde }}</span>
                  <span v-if="entry.Website" class="name-site">{{ entry.Website }}</span>
                </td>
                <td class="mono dim-id">{{ entry.RuleIde }}</td>
                <td><span class="dim-chip" :class="'dimchip-' + entry.Dim">{{ dimText(entry.Dim) }}</span></td>
                <td class="chain-cell">
                  <div v-if="(entry.Implies || []).length" class="chain-briefs" :title="chainTitle(entry)">
                    <span v-for="(imp, ii) in (entry.Implies || []).slice(0, 2)" :key="ii" class="chain-chip">{{ imp }}</span>
                    <span v-if="entry.Implies.length > 2" class="match-more">+{{ entry.Implies.length - 2 }}</span>
                  </div>
                  <span v-else class="none-mark">—</span>
                </td>
                <td class="match-cell">
                  <div class="match-briefs">
                    <span v-for="(b, bi) in ruleBriefs(entry)" :key="bi" class="match-brief"
                      :title="b.title ? (b.src + ' · ' + b.match + ' · ' + b.title) : (b.src + ' · ' + b.match)">
                      <span class="mb-mode">{{ srcText(b.src) }}·{{ matchText(b.match) }}</span>
                      <span v-if="b.value" class="mb-val">{{ b.value }}</span>
                    </span>
                    <span v-if="(entry.Rules || []).length > 2" class="match-more">+{{ entry.Rules.length - 2 }}</span>
                  </div>
                </td>
                <td class="num-cell">
                  <TipBubble v-if="entry.Rules.length === 0" :content="$t('Fingerprint.Tip.NoRules')">
                    <span class="none-mark warn">0</span>
                  </TipBubble>
                  <span v-else>{{ entry.Rules.length }}</span>
                </td>
                <td>
                  <span class="kind-chip" :class="entry.Kind === 'builtin' ? 'kind-builtin' : 'kind-custom'">
                    {{ entry.Kind === 'builtin' ? $t('Fingerprint.Lib.KindBuiltin') : $t('Fingerprint.Lib.KindCustom') }}
                  </span>
                </td>
                <td>
                  <TipBubble :content="$t('Fingerprint.Tip.Enable')">
                    <label class="modern-switch small-switch">
                      <input type="checkbox" :checked="entry.Enabled" @change="toggleEntry(entry)" />
                      <span class="switch-slider"></span>
                    </label>
                  </TipBubble>
                </td>
                <td class="cell-actions">
                  <TipBubble :content="$t('Fingerprint.Tip.Edit')">
                    <button class="icon-btn" @click.stop="editEntry(entry)">
                      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
                    </button>
                  </TipBubble>
                  <TipBubble :content="$t('Fingerprint.Tip.DeleteEntry')">
                    <button class="icon-btn danger" @click.stop="deleteEntry(entry)">
                      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
                    </button>
                  </TipBubble>
                </td>
              </tr>
              <tr v-if="libList.length === 0">
                <td :colspan="libColDefs.length" class="empty-row">{{ $t('Fingerprint.Lib.Empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="lib-pager">
          <span class="pager-info">{{ $t('Fingerprint.Page.RangeInfo', { from: libRange.from, to: libRange.to, total: libTotal }) }}</span>
          <div class="pager-right">
            <TipBubble :content="$t('Fingerprint.Tip.PageSize')">
              <label class="page-size-wrap">
                {{ $t('Fingerprint.Page.PageSize') }}
                <select v-model.number="libPageSize" class="page-size-select" @change="loadLib(1)">
                  <option v-for="s in PAGE_SIZES" :key="s" :value="s">{{ s }}</option>
                </select>
              </label>
            </TipBubble>
            <div class="pager-btns">
              <TipBubble :content="$t('Fingerprint.Tip.First')">
                <button class="pg-btn" :disabled="libPage <= 1" @click="loadLib(1)">«</button>
              </TipBubble>
              <button class="pg-btn" :disabled="libPage <= 1" @click="loadLib(libPage - 1)">‹ {{ $t('Fingerprint.Common.Prev') }}</button>
              <template v-for="(n, ni) in libPageNums" :key="ni">
                <span v-if="n === 0" class="pg-ellipsis">…</span>
                <button v-else class="pg-btn" :class="{ active: n === libPage }" @click="loadLib(n)">{{ n }}</button>
              </template>
              <button class="pg-btn" :disabled="libPage >= libTotalPages" @click="loadLib(libPage + 1)">{{ $t('Fingerprint.Common.Next') }} ›</button>
              <TipBubble :content="$t('Fingerprint.Tip.Last')">
                <button class="pg-btn" :disabled="libPage >= libTotalPages" @click="loadLib(libTotalPages)">»</button>
              </TipBubble>
            </div>
            <TipBubble :content="$t('Fingerprint.Tip.Jump')">
              <span class="pager-jump">
                {{ $t('Fingerprint.Page.JumpTo') }}
                <input v-model="jumpPage" class="jump-input" @keyup.enter="doJump" />
                {{ $t('Fingerprint.Page.PageUnit') }}
                <button class="pg-btn" @click="doJump">GO</button>
              </span>
            </TipBubble>
          </div>
        </div>
      </div>
    </div>

    <!-- ── Tab 3：指纹编辑 ─────────────────────────────── -->
    <div v-show="activeTab === 'edit'" class="finger-body edit-body">
      <div class="panel-card">
        <div class="section-title">{{ $t('Fingerprint.Edit.SectionBasic') }}</div>
        <div class="form-grid">
          <label class="grid-field">
            <span><TipBubble :content="$t('Fingerprint.Tip.EditId')">{{ $t('Fingerprint.Edit.Id') }}</TipBubble></span>
            <input v-model="editForm.RuleIde" class="finger-input" :disabled="editMode === 'edit'"
              :placeholder="$t('Fingerprint.Edit.IdTip')" />
          </label>
          <label class="grid-field">
            <span><TipBubble :content="$t('Fingerprint.Tip.NameCN')">{{ $t('Fingerprint.Edit.NameCN') }}</TipBubble></span>
            <input v-model="editForm.NameCN" class="finger-input" />
          </label>
          <label class="grid-field">
            <span><TipBubble :content="$t('Fingerprint.Tip.NameEN')">{{ $t('Fingerprint.Edit.NameEN') }}</TipBubble></span>
            <input v-model="editForm.NameEN" class="finger-input" />
          </label>
          <label class="grid-field">
            <span><TipBubble :content="$t('Fingerprint.Tip.EditDim')">{{ $t('Fingerprint.Edit.Dim') }}</TipBubble></span>
            <select v-model="editForm.Dim" class="finger-input">
              <option v-for="d in DIMS" :key="d" :value="d">{{ dimText(d) }}</option>
            </select>
          </label>
          <label class="grid-field">
            <span><TipBubble :content="$t('Fingerprint.Tip.Website')">{{ $t('Fingerprint.Edit.Website') }}</TipBubble></span>
            <input v-model="editForm.Website" class="finger-input" />
          </label>
          <label v-if="editMode === 'edit' && editEntryUuid" class="grid-field">
            <span><TipBubble :content="$t('Fingerprint.Tip.EntryUuid')">{{ $t('Fingerprint.Edit.EntryUuid') }}</TipBubble></span>
            <input :value="editEntryUuid" class="finger-input mono" readonly />
          </label>
        </div>
      </div>

      <div class="panel-card">
        <div class="section-title">{{ $t('Fingerprint.Edit.SectionChain') }}</div>
        <div class="chain-hint">{{ $t('Fingerprint.Edit.ChainTip') }}</div>
        <div class="chain-preview" v-if="chainPreview">{{ $t('Fingerprint.Edit.ChainPreview') }}: {{ chainPreview }}</div>
        <div class="chain-editor">
          <div v-for="(imp, ii) in editImpliesList" :key="ii" class="chain-row">
            <span class="chain-arrow">›</span>
            <TipBubble :content="$t('Fingerprint.Tip.ChainRow')">
              <input v-model="editImpliesList[ii]" class="finger-input chain-input" list="fingerTechCandidates"
                :placeholder="$t('Fingerprint.Edit.ChainIdTip')" />
            </TipBubble>
            <span class="chain-name">{{ techDisplayName(editImpliesList[ii]) }}</span>
            <button class="finger-btn tiny danger ghost" @click="editImpliesList.splice(ii, 1)">×</button>
          </div>
          <div v-if="editImpliesList.length === 0" class="chain-empty">{{ $t('Fingerprint.Edit.ChainEmpty') }}</div>
          <TipBubble :content="$t('Fingerprint.Tip.ChainAdd')">
            <button class="finger-btn small" @click="editImpliesList.push('')">{{ $t('Fingerprint.Edit.ChainAdd') }}</button>
          </TipBubble>
          <datalist id="fingerTechCandidates">
            <option v-for="tc in knownTechs" :key="tc.id" :value="tc.id">{{ tc.label }}</option>
          </datalist>
        </div>
      </div>

      <div class="panel-card">
        <div class="section-title">{{ $t('Fingerprint.Edit.SectionRules') }}</div>
        <div class="scroll-area rules-scroll">
          <table class="finger-table rules-table">
            <thead>
              <tr>
                <th><TipBubble :content="$t('Fingerprint.Tip.RuleSource')">{{ $t('Fingerprint.Rule.Source') }}</TipBubble></th>
                <th><TipBubble :content="$t('Fingerprint.Tip.RuleHeader')">{{ $t('Fingerprint.Rule.Header') }}</TipBubble></th>
                <th><TipBubble :content="$t('Fingerprint.Tip.RuleMatch')">{{ $t('Fingerprint.Rule.Match') }}</TipBubble></th>
                <th><TipBubble :content="$t('Fingerprint.Tip.RuleValue')">{{ $t('Fingerprint.Rule.Value') }}</TipBubble></th>
                <th><TipBubble :content="$t('Fingerprint.Tip.RulePath')">{{ $t('Fingerprint.Rule.Path') }}</TipBubble></th>
                <th><TipBubble :content="$t('Fingerprint.Tip.RuleWeight')">{{ $t('Fingerprint.Rule.Weight') }}</TipBubble></th>
                <th><TipBubble :content="$t('Fingerprint.Tip.RuleDeep')">{{ $t('Fingerprint.Rule.Deep') }}</TipBubble></th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(rule, ri) in editRules" :key="ri">
                <td>
                  <select v-model="rule.source" class="finger-input cell-input">
                    <option v-for="s in SOURCES" :key="s" :value="s">{{ srcText(s) }}</option>
                  </select>
                </td>
                <td><input v-model="rule.header" class="finger-input cell-input narrow" /></td>
                <td>
                  <select v-model="rule.match" class="finger-input cell-input">
                    <option v-for="m in MATCHES" :key="m" :value="m">{{ matchText(m) }}</option>
                  </select>
                </td>
                <td><input v-model="rule.value" class="finger-input cell-input wide" /></td>
                <td><input v-model="rule.path" class="finger-input cell-input narrow" /></td>
                <td><input v-model.number="rule.weight" type="number" min="1" class="finger-input cell-input tiny-num" /></td>
                <td class="center-cell"><input type="checkbox" v-model="rule.deep" /></td>
                <td>
                  <button class="finger-btn tiny danger ghost" @click="editRules.splice(ri, 1)">×</button>
                </td>
              </tr>
              <tr v-if="editRules.length === 0">
                <td colspan="8" class="empty-row">{{ $t('Fingerprint.Edit.ChainEmpty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <TipBubble :content="$t('Fingerprint.Tip.RuleAdd')">
          <button class="finger-btn small" @click="addRuleRow">{{ $t('Fingerprint.Rule.Add') }}</button>
        </TipBubble>
      </div>

      <div class="panel-card">
        <div class="section-title">{{ $t('Fingerprint.Edit.SectionAdvanced') }}</div>
        <TipBubble :content="$t('Fingerprint.Tip.Advanced')">
          <label class="adv-toggle">
            <input type="checkbox" v-model="advancedJson" />{{ $t('Fingerprint.Edit.Advanced') }}
          </label>
        </TipBubble>
        <textarea v-if="advancedJson" v-model="advancedText" class="finger-textarea mono" rows="10"
          spellcheck="false"></textarea>
        <div class="form-row-inline">
          <TipBubble :content="$t('Fingerprint.Tip.Save')">
            <button class="finger-btn primary" :disabled="saving" @click="saveEntry">
              {{ saving ? $t('Fingerprint.Common.Saving') : $t('Fingerprint.Common.Save') }}
            </button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.LibNew')">
            <button class="finger-btn" @click="newEntry">{{ $t('Fingerprint.Lib.New') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.CancelEdit')">
            <button class="finger-btn ghost" @click="cancelEdit">{{ $t('Fingerprint.Edit.CancelEdit') }}</button>
          </TipBubble>
          <TipBubble :content="$t('Fingerprint.Tip.Back')">
            <button class="finger-btn" @click="switchTab('lib')">{{ $t('Fingerprint.Common.Back') }}</button>
          </TipBubble>
          <span v-if="saveErr" class="finger-error">{{ saveErr }}</span>
        </div>
      </div>
    </div>

    <!-- ── 任务历史右键菜单（2026-10-28）：删除当前 / 清空任务历史 ── -->
    <div v-if="taskCtx.show" ref="taskCtxMenuRef" class="finger-ctx-menu" v-ctx-fit
      :style="{ top: taskCtx.y + 'px', left: taskCtx.x + 'px' }">
      <div class="finger-ctx-item" @click="ctxDeleteTask">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
        {{ $t('Fingerprint.Ctx.DeleteTask') }}
      </div>
      <div class="finger-ctx-divider"></div>
      <div class="finger-ctx-item finger-ctx-danger" @click="ctxClearTasks">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><line x1="9" y1="10" x2="17" y2="18"/><line x1="17" y1="10" x2="9" y2="18"/></svg>
        {{ $t('Fingerprint.Ctx.ClearTasks') }}
      </div>
    </div>

    <!-- ── 指纹库右键菜单 ─────────────────────────────── -->
    <div v-if="libCtx.show" ref="libCtxMenuRef" class="finger-ctx-menu" v-ctx-fit
      :style="{ top: libCtx.y + 'px', left: libCtx.x + 'px' }">
      <div class="finger-ctx-item" @click="ctxSelectAll">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 11 12 14 22 4"/><path d="M21 14v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>
        {{ pageAllChecked ? $t('Fingerprint.Ctx.ClearAll') : $t('Fingerprint.Ctx.SelectAll') }}
      </div>
      <div class="finger-ctx-divider"></div>
      <div class="finger-ctx-item" @click="ctxEditEntry">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        {{ $t('Fingerprint.Ctx.Edit') }}
      </div>
      <div class="finger-ctx-divider"></div>
      <div class="finger-ctx-item finger-ctx-submenu">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 16l-4-4-4 4"/><path d="M12 12v9"/><path d="M20.39 18.39A5 5 0 0 0 18 9h-1.26A8 8 0 1 0 3 16.3"/></svg>
        {{ $t('Fingerprint.Ctx.AnalyzeCloud') }}
        <span class="finger-ctx-arrow">›</span>
        <div class="finger-ctx-submenu-panel" :class="{ flip: ctxFlipX }">
          <div class="finger-ctx-item" @click="ctxAnalyzeSel">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 11 12 14 22 4"/><path d="M21 14v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>
            {{ $t('Fingerprint.Ctx.AnalyzeSel') }}
            <span v-if="shareSel.size > 0" class="ctx-count">{{ shareSel.size }}</span>
          </div>
          <div class="finger-ctx-item" @click="ctxAnalyzeAll">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
            {{ $t('Fingerprint.Ctx.AnalyzeAll') }}
          </div>
        </div>
      </div>
      <div class="finger-ctx-item" @click="ctxPullCloud">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="8 17 12 21 16 17"/><line x1="12" y1="12" x2="12" y2="21"/><path d="M20.88 18.09A5 5 0 0 0 18 9h-1.26A8 8 0 1 0 3 16.29"/></svg>
        {{ $t('Fingerprint.Cloud.Pull') }}
      </div>
      <div class="finger-ctx-item" @click="ctxPushNodes">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>
        {{ $t('Fingerprint.Cloud.PushNodes') }}
      </div>
      <div class="finger-ctx-divider"></div>
      <!-- 导出（2026-10-24）：JSON 为完整格式（勾选可跨页）；CSV 仅模版（Excel 友好） -->
      <div class="finger-ctx-item finger-ctx-submenu">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
        {{ $t('Fingerprint.Ctx.Export') }}
        <span class="finger-ctx-arrow">›</span>
        <div class="finger-ctx-submenu-panel" :class="{ flip: ctxFlipX }">
          <div class="finger-ctx-item" @click="ctxExportSel">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 11 12 14 22 4"/><path d="M21 14v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>
            {{ $t('Fingerprint.Ctx.ExportSel') }}
            <span v-if="shareSel.size > 0" class="ctx-count">{{ shareSel.size }}</span>
          </div>
          <div class="finger-ctx-item" @click="ctxExportAll">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
            {{ $t('Fingerprint.Ctx.ExportAll') }}
          </div>
          <div class="finger-ctx-divider"></div>
          <div class="finger-ctx-item" @click="ctxExportTplJson">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
            {{ $t('Fingerprint.Ctx.ExportTplJson') }}
          </div>
          <div class="finger-ctx-item" @click="ctxExportTplCsv">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
            {{ $t('Fingerprint.Ctx.ExportTplCsv') }}
          </div>
        </div>
      </div>
      <!-- 导入（2026-10-24）：先入暂缓区（列表可见、可撤销），确认后才批量落库 -->
      <div class="finger-ctx-item finger-ctx-submenu">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>
        {{ $t('Fingerprint.Ctx.Import') }}
        <span class="finger-ctx-arrow">›</span>
        <div class="finger-ctx-submenu-panel" :class="{ flip: ctxFlipX }">
          <div class="finger-ctx-item" @click="ctxImportJson">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
            {{ $t('Fingerprint.Ctx.ImportJson') }}
          </div>
          <div class="finger-ctx-item" @click="ctxImportCsv">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
            {{ $t('Fingerprint.Ctx.ImportCsv') }}
          </div>
          <div class="finger-ctx-divider"></div>
          <div class="finger-ctx-item" :class="{ 'finger-ctx-disabled': !importStaging }" @click="ctxUndoImport">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="1 4 1 10 7 10"/><path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"/></svg>
            {{ $t('Fingerprint.Ctx.UndoImport') }}
          </div>
          <div class="finger-ctx-item" :class="{ 'finger-ctx-disabled': !importStaging }" @click="ctxConfirmImport">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>
            {{ $t('Fingerprint.Ctx.ConfirmImport') }}
            <span v-if="importStaging" class="ctx-count">{{ importStaging.entries.length }}</span>
          </div>
        </div>
      </div>
      <div class="finger-ctx-divider"></div>
      <div class="finger-ctx-item finger-ctx-danger" @click="ctxDeleteEntries">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
        <template v-if="shareSel.size > 0">{{ $t('Fingerprint.Ctx.DeleteSel', { n: shareSel.size }) }}</template>
        <template v-else>{{ $t('Fingerprint.Ctx.DeleteOne') }}</template>
      </div>
    </div>
  </div>
</template>


<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { buildFingerChain, groupFingerResultsByDomain, extractTechVersion, FingerTechName } from '@/components/js/fingerprint/fingerprintChain'
import {
  parseImportJson, parseImportCsv, toExportJson, toExportCsv,
  TEMPLATE_JSON, TEMPLATE_CSV, type FingerEntry,
} from '@/components/js/fingerprint/fingerImportExport'
import FingerChainView from '@/components/Fingerprint/FingerChainView.vue'
import TipBubble from '@/components/other/TipBubble.vue' // 气球提示（2026-10-24 用户需求：面板内每个功能悬浮自解释）
import { $alert } from '@/components/js/utils/alert' // 全局确认框（替代原生 window.confirm）
import { eventBus } from '@/components/js/utils/eventBus'

const { t, locale } = useI18n()

// ── 组件属性 ──
// 本面板与其它页签同为 v-show 常驻挂载（App 启动即 onMounted）——当时 TCP 往往尚未连接，
// loadTaskList/loadLib 的请求发不出去，任务历史/指纹库永远空白（2026-10-27 用户反馈）。
// active 变 true（用户切到本页）时重拉一次；TCP 状态恢复时也重拉（onStatusChange 双保险）。
const props = defineProps({
  active: { type: Boolean, default: true },
})

const DIMS = ['lang', 'app', 'server', 'os', 'waf', 'cdn', 'device']
const SOURCES = ['body', 'title', 'header', 'cookie', 'url', 'response', 'favicon']
const MATCHES = ['contains', 'contains_any', 'regex', 'prefix', 'suffix', 'equals', 'exists', 'hash', 'md5']

// ── Tab 状态 ──
const activeTab = ref<'task' | 'lib' | 'edit'>('task')

// ── Tab1 识别任务 ──
const targetsInput = ref('')
const nodeInput = ref('')
// 在线扫描节点下拉（2026-10-27 用户需求）：执行节点由控制器实时在线清单提供，
// 不再手填 UUID——手填易拼错/填到离线节点，表现为"发起成功但永远识别中"。
// GetOnlineNodes 是 GUI 既有指令（插件目标下拉同源），回包 GetOnlineNodesResult.ScanNodes。
const nodeOptions = ref<any[]>([])
const concurrency = ref(8)
const timeoutSec = ref(5)
const deepProbe = ref(false)
const starting = ref(false)
const startErr = ref('')
const taskList = ref<any[]>([])
// ── 任务历史分页（2026-10-24）：控制器 FingerTaskList 本就支持 Page/PageSize/Total ──
const taskPage = ref(1)
const TASK_PAGE_SIZES = [10, 20, 30, 50]
const taskPageSize = ref(10)
const taskTotal = ref(0)
const taskTotalPages = computed(() => Math.max(1, Math.ceil(taskTotal.value / taskPageSize.value)))
const taskPageNums = computed<number[]>(() => {
  const total = taskTotalPages.value
  const cur = taskPage.value
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1)
  const nums = Array.from(new Set([1, total, cur - 1, cur, cur + 1].filter((n) => n >= 1 && n <= total))).sort((a, b) => a - b)
  const out: number[] = []
  let prev = 0
  for (const n of nums) {
    if (prev && n - prev > 1) out.push(0)
    out.push(n)
    prev = n
  }
  return out
})
const taskRange = computed(() => ({
  from: taskTotal.value === 0 ? 0 : (taskPage.value - 1) * taskPageSize.value + 1,
  to: Math.min(taskPage.value * taskPageSize.value, taskTotal.value),
}))
const selectedTaskIde = ref('')
const selectedTaskName = ref('')
const resultRows = ref<any[]>([])
const techNames = ref<FingerTechName[]>([])

// ── 任务历史 / 识别结果 高度可调（2026-10-27 用户需求）──
// 拖动两块卡片之间的横条调整任务历史占比（%），localStorage 持久化。
const PANEL_HEIGHT_KEY = 'fingerprintTask.historyPct.v1'
const taskHistoryPct = ref<number>(38) // 2026-10-28：发起识别卡紧凑化后默认多给历史表一点高度（可拖拽/持久化）

function restorePanelHeights(): void {
  try {
    const v = Number(localStorage.getItem(PANEL_HEIGHT_KEY))
    if (Number.isFinite(v) && v >= 15 && v <= 80) taskHistoryPct.value = v
  } catch { /* 坏数据用默认值 */ }
}
function savePanelHeights(): void {
  try { localStorage.setItem(PANEL_HEIGHT_KEY, String(taskHistoryPct.value)) } catch { /* 忽略写失败 */ }
}

let panelDragState: { startY: number; startPct: number; total: number } | null = null

function startPanelDrag(e: MouseEvent): void {
  const body: HTMLElement | null = (e.currentTarget as HTMLElement).parentElement
  if (!body) return
  panelDragState = { startY: e.clientY, startPct: taskHistoryPct.value, total: body.clientHeight }
  document.addEventListener('mousemove', onPanelDrag)
  document.addEventListener('mouseup', endPanelDrag)
  document.body.style.cursor = 'row-resize'
  document.body.style.userSelect = 'none'
}

function onPanelDrag(e: MouseEvent): void {
  if (!panelDragState) return
  const dy: number = e.clientY - panelDragState.startY
  const deltaPct: number = (dy / Math.max(1, panelDragState.total)) * 100
  taskHistoryPct.value = Math.max(15, Math.min(80, panelDragState.startPct + deltaPct))
}

function endPanelDrag(): void {
  panelDragState = null
  document.removeEventListener('mousemove', onPanelDrag)
  document.removeEventListener('mouseup', endPanelDrag)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  savePanelHeights()
}

// 结果分组 → **数组**（2026-10-28 渲染根因修复）：此前返回 Map 并在模板里
// `v-for="(group, domain) in resultGroups"` 遍历——Vue 3 的 renderList 对 Map 走
// Symbol.iterator 分支，item 是整个 [key,value] entry、第二参是数字下标，导致：
// 域名渲染成 "0"、group.chain 为 undefined → 结果区永远"暂无结果"（真机复现）。
// 模板按数组遍历后语义明确；domain 作为显式字段随 group 携带。
const resultGroups = computed(() => {
  const groups = groupFingerResultsByDomain(resultRows.value)
  const out: { domain: string; chain: ReturnType<typeof buildFingerChain>; evidence: any[] }[] = []
  for (const [domain, rows] of groups) {
    // 每个技术从它的证据原文里提取版本（2026-10-28 用户需求）：apache → 2.4.39、
    // php → 8.0.2、nginx → 1.18.0、tomcat → 7.0.109、microsoft-iis → 10.0 等；
    // OS 维度同样适用（证据里带 "Windows NT 10.0" 之类时显示）。
    const hits = rows.map((r) => {
      let evs: any[] = []
      try { evs = typeof r.Evidence === 'string' ? JSON.parse(r.Evidence) : (r.Evidence || []) } catch { evs = [] }
      return {
        Tech: r.Tech, Dim: r.Dim, Score: r.Score, Confirmed: !!r.Confirmed,
        Version: extractTechVersion(r.Tech, evs),
      }
    })
    const chain = buildFingerChain(hits, techNames.value)
    const evidence = rows
      .filter((r) => r.ImpliedBy === '' && r.Confirmed)
      .flatMap((r) => {
        let evs: any[] = []
        try { evs = typeof r.Evidence === 'string' ? JSON.parse(r.Evidence) : (r.Evidence || []) } catch { evs = [] }
        return evs.slice(0, 3).map((ev: any) => ({ ...ev, techName: r.Tech }))
      })
    out.push({ domain, chain, evidence })
  }
  return out
})

// ── Tab2 指纹库 ──
const libKeyword = ref('')
const libDim = ref('')
const libPage = ref(1)
const PAGE_SIZES = [20, 50, 100, 200]
const libPageSize = ref(50)
const libTotal = ref(0)
const libList = ref<any[]>([])
const shareSel = ref<Set<string>>(new Set())
const cloudBusy = ref(false)
const cloudMsg = ref('')
const cloudOk = ref(false)
// ── Tab2 导入暂缓区（2026-10-24）：文件先解析进内存，确认后才批量落库（可撤销） ──
const importStaging = ref<{ entries: FingerEntry[]; fileName: string } | null>(null)
const importing = ref(false)

// ── Tab2 库表格：列定义与列宽拖拽（localStorage 持久化） ──
const libColDefs = [
  { key: 'check', w: 40, fixed: true },
  { key: 'name', w: 180, min: 105 },
  { key: 'ide', w: 112, min: 78 },
  { key: 'dim', w: 88, min: 68 },
  { key: 'chain', w: 132, min: 88 },
  { key: 'content', w: 290, min: 130 },
  { key: 'rules', w: 62, min: 46 },
  { key: 'kind', w: 74, min: 60 },
  { key: 'enabled', w: 64, min: 54 },
  { key: 'actions', w: 78, fixed: true },
]
const LIB_COL_STORE_KEY = 'fingerprintLib.colWidths.v1'
const libColWidths = ref<number[]>(libColDefs.map((c) => c.w))

function restoreLibColWidths(): void {
  try {
    const saved = JSON.parse(localStorage.getItem(LIB_COL_STORE_KEY) || 'null')
    if (Array.isArray(saved) && saved.length === libColDefs.length
      && saved.every((w: any) => typeof w === 'number' && w >= 30)) {
      libColWidths.value = saved
    }
  } catch { /* 坏数据用默认值 */ }
}
function saveLibColWidths(): void {
  try { localStorage.setItem(LIB_COL_STORE_KEY, JSON.stringify(libColWidths.value)) } catch { /* 忽略写失败 */ }
}

let colResizeState: { index: number; startX: number; startW: number } | null = null
function startColResize(e: MouseEvent, index: number): void {
  if (e.button !== 0) return
  e.preventDefault()
  e.stopPropagation()
  colResizeState = { index, startX: e.clientX, startW: libColWidths.value[index] }
  document.addEventListener('mousemove', onColResize)
  document.addEventListener('mouseup', endColResize)
  document.body.classList.add('col-resizing')
}
function onColResize(e: MouseEvent): void {
  if (!colResizeState) return
  const min = libColDefs[colResizeState.index].min || 48
  libColWidths.value[colResizeState.index] =
    Math.max(min, colResizeState.startW + (e.clientX - colResizeState.startX))
}
function endColResize(): void {
  if (!colResizeState && !document.body.classList.contains('col-resizing')) return
  colResizeState = null
  document.removeEventListener('mousemove', onColResize)
  document.removeEventListener('mouseup', endColResize)
  document.body.classList.remove('col-resizing')
  saveLibColWidths()
}

// ── Tab2 勾选（第一列；跨页保留） ──
const pageCheckedCount = computed(() => libList.value.filter((e) => shareSel.value.has(e.RuleIde)).length)
const pageAllChecked = computed(() => libList.value.length > 0 && pageCheckedCount.value === libList.value.length)
const pageSomeChecked = computed(() => pageCheckedCount.value > 0 && !pageAllChecked.value)
function togglePageAll(): void {
  const next = new Set(shareSel.value)
  if (pageAllChecked.value) {
    for (const e of libList.value) next.delete(e.RuleIde)
  } else {
    for (const e of libList.value) next.add(e.RuleIde)
  }
  shareSel.value = next
}

// ── Tab2 匹配内容摘要（每条规则取 位置·方式·值，最多 2 条 + 计数） ──
function ruleBriefs(entry: any): { src: string; match: string; value: string; title: string }[] {
  const rules: any[] = entry?.Rules || []
  const out: { src: string; match: string; value: string; title: string }[] = []
  for (const r of rules.slice(0, 2)) {
    let v = String(r.value || '')
    if (!v && Array.isArray(r.values) && r.values.length) v = r.values.slice(0, 3).join(' / ')
    if (!v && Array.isArray(r.all) && r.all.length) {
      v = String(r.all[0]?.value || '') + (r.all.length > 1 ? ` (+${r.all.length - 1})` : '')
    }
    out.push({
      src: String(r.source || 'body'), match: String(r.match || 'contains'),
      value: v.length > 46 ? v.slice(0, 46) + '…' : v, title: v,
    })
  }
  return out
}

// ── Tab2 链路列：悬停看全量隐含链（含可读名） ──
function chainTitle(entry: any): string {
  const imps: string[] = entry?.Implies || []
  if (!imps.length) return ''
  const names = imps.map((imp) => {
    const name = techDisplayName(imp)
    return name ? `${imp} (${name})` : imp
  })
  return t('Fingerprint.Lib.ChainTip') + ': ' + names.join(' › ')
}

// ── Tab2 分页（页码窗口 + 跳转；0 表示省略号） ──
const libTotalPages = computed(() => Math.max(1, Math.ceil(libTotal.value / libPageSize.value)))
const libPageNums = computed<number[]>(() => {
  const total = libTotalPages.value
  const cur = libPage.value
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1)
  const nums = Array.from(new Set([1, total, cur - 1, cur, cur + 1].filter((n) => n >= 1 && n <= total))).sort((a, b) => a - b)
  const out: number[] = []
  let prev = 0
  for (const n of nums) {
    if (prev && n - prev > 1) out.push(0)
    out.push(n)
    prev = n
  }
  return out
})
const libRange = computed(() => ({
  from: libTotal.value === 0 ? 0 : (libPage.value - 1) * libPageSize.value + 1,
  to: Math.min(libPage.value * libPageSize.value, libTotal.value),
}))
const jumpPage = ref('')
function doJump(): void {
  const n = parseInt(jumpPage.value, 10)
  if (!Number.isNaN(n) && n >= 1 && n <= libTotalPages.value) {
    loadLib(n)
    jumpPage.value = ''
  }
}

// ── Tab2 右键菜单 ──
const libCtx = ref<{ show: boolean; x: number; y: number; entry: any }>({ show: false, x: 0, y: 0, entry: null })
const libCtxMenuRef = ref<HTMLElement | null>(null)
const ctxFlipX = computed(() => libCtx.value.x > window.innerWidth / 2)

function openLibCtxMenu(e: MouseEvent, entry: any): void {
  // 右键目标口径与其他列表一致：右键行已在勾选集中且多选 ⇒ 保留整组；
  // 否则把勾选收敛到当前行，保证「分享勾选」不会因未勾选而空操作。
  if (!shareSel.value.has(entry.RuleIde) || shareSel.value.size === 0) {
    shareSel.value = new Set([entry.RuleIde])
  }
  libCtx.value = { show: true, x: e.clientX, y: e.clientY, entry }
  nextTick(adjustLibCtxMenuPos)
}
// 边界翻转：菜单贴屏幕右/下缘时收回可见区
function adjustLibCtxMenuPos(): void {
  const el = libCtxMenuRef.value
  if (!el) return
  const w = el.offsetWidth, h = el.offsetHeight
  let { x, y } = libCtx.value
  if (x + w > window.innerWidth - 6) x = Math.max(6, window.innerWidth - w - 6)
  if (y + h > window.innerHeight - 6) y = Math.max(6, window.innerHeight - h - 6)
  libCtx.value.x = x
  libCtx.value.y = y
}
function closeLibCtxMenu(): void { libCtx.value.show = false }

// ── Tab1 任务历史右键菜单（2026-10-28）：删除当前 / 清空任务历史 ──
const taskCtx = ref<{ show: boolean; x: number; y: number; task: any }>({ show: false, x: 0, y: 0, task: null })
const taskCtxMenuRef = ref<HTMLElement | null>(null)

function openTaskCtxMenu(e: MouseEvent, task: any): void {
  taskCtx.value = { show: true, x: e.clientX, y: e.clientY, task }
  nextTick(adjustTaskCtxMenuPos)
}
function adjustTaskCtxMenuPos(): void {
  const el = taskCtxMenuRef.value
  if (!el) return
  const w = el.offsetWidth, h = el.offsetHeight
  let { x, y } = taskCtx.value
  if (x + w > window.innerWidth - 6) x = Math.max(6, window.innerWidth - w - 6)
  if (y + h > window.innerHeight - 6) y = Math.max(6, window.innerHeight - h - 6)
  taskCtx.value.x = x
  taskCtx.value.y = y
}
function closeTaskCtxMenu(): void { taskCtx.value.show = false }
function ctxDeleteTask(): void {
  const task = taskCtx.value.task
  closeTaskCtxMenu()
  if (task) void deleteTask(task)
}
async function ctxClearTasks(): Promise<void> {
  closeTaskCtxMenu()
  const ok = await $alert.confirm(
    t('common.confirmDelete'),
    t('Fingerprint.Task.ClearConfirm'),
    { type: 'error', confirmText: t('common.deleteNow'), cancelText: t('common.cancel') }
  )
  if (!ok) return
  // All=true：控制器删除全量 finger_task/finger_result（不止当前页）
  sendCmd('FingerTaskDelete', { All: true })
  taskList.value = []
  taskTotal.value = 0
  selectedTaskIde.value = ''
  selectedTaskName.value = ''
  resultRows.value = []
  setTimeout(() => loadTaskList(1), 300)
}

function onDocMouseDownForCtx(e: MouseEvent): void {
  if ((e.target as HTMLElement)?.closest?.('.finger-ctx-menu')) return
  if (libCtx.value.show) closeLibCtxMenu()
  if (taskCtx.value.show) closeTaskCtxMenu()
}
function onScrollCloseCtx(): void {
  if (libCtx.value.show) closeLibCtxMenu()
  if (taskCtx.value.show) closeTaskCtxMenu()
}

function ctxSelectAll(): void { togglePageAll(); closeLibCtxMenu() }
function ctxEditEntry(): void {
  if (libCtx.value.entry) editEntry(libCtx.value.entry)
  closeLibCtxMenu()
}
function ctxAnalyzeSel(): void {
  closeLibCtxMenu()
  shareCloud()
}
function ctxAnalyzeAll(): void {
  closeLibCtxMenu()
  analyzeAllCloud()
}
function ctxPullCloud(): void { closeLibCtxMenu(); pullCloud() }
function ctxPushNodes(): void { closeLibCtxMenu(); pushNodes() }

// ── Tab2 导出（2026-10-24）：模版本地生成；勾选/全部走控制器（GUI 分页只有当前页数据） ──
function ctxExportSel(): void {
  closeLibCtxMenu()
  if (shareSel.value.size === 0) {
    cloudMsg.value = t('Fingerprint.Staging.ExportNone')
    cloudOk.value = false
    return
  }
  sendCmd('FingerLibExport', { RuleIdes: Array.from(shareSel.value) })
}
function ctxExportAll(): void {
  closeLibCtxMenu()
  sendCmd('FingerLibExport', { All: true, Keyword: libKeyword.value.trim(), Dim: libDim.value })
}
function ctxExportTplJson(): void { closeLibCtxMenu(); saveTextFile('fingerprint-template.json', TEMPLATE_JSON) }
function ctxExportTplCsv(): void { closeLibCtxMenu(); saveTextFile('fingerprint-template.csv', TEMPLATE_CSV) }

// 回包数据落盘：弹保存框 → 写文件（electronAPI.fs.writeFile 自动备份）
async function saveTextFile(defaultName: string, text: string, doneMsg?: string): Promise<void> {
  const picked: any = await window.api?.selectSaveFile?.(defaultName)
  if (!picked || picked.canceled || !picked.filePath) return
  try {
    await (window.api as any)?.electronAPI?.fs?.writeFile(picked.filePath, text)
    cloudOk.value = true
    const shortName = String(picked.filePath).split(/[\\/]/).pop() || String(picked.filePath)
    cloudMsg.value = doneMsg || t('Fingerprint.Staging.Saved', { file: shortName })
  } catch (e: any) {
    cloudOk.value = false
    cloudMsg.value = t('Fingerprint.Staging.SaveFail') + ' ' + (e?.message || e)
  }
}

// ── Tab2 导入（2026-10-24）：先入暂缓区（列表预览可撤销），确认才批量落库 ──
function ctxImportJson(): void { closeLibCtxMenu(); importFromFile('json') }
function ctxImportCsv(): void { closeLibCtxMenu(); importFromFile('csv') }
function ctxUndoImport(): void {
  closeLibCtxMenu()
  undoImport()
}
function ctxConfirmImport(): void {
  closeLibCtxMenu()
  confirmImport()
}

async function importFromFile(fmt: 'json' | 'csv'): Promise<void> {
  const path = await window.api?.selectFile?.()
  if (!path) return
  let text = ''
  try {
    text = await (window.api as any)?.readFile?.(path)
  } catch (e: any) {
    cloudOk.value = false
    cloudMsg.value = t('Fingerprint.Staging.ReadFail') + ' ' + (e?.message || e)
    return
  }
  const res = fmt === 'json' ? parseImportJson(text) : parseImportCsv(text)
  if (res.entries.length === 0) {
    cloudOk.value = false
    cloudMsg.value = res.errors[0] || t('Fingerprint.Staging.EmptyFile')
    return
  }
  importStaging.value = { entries: res.entries, fileName: String(path).split(/[\\/]/).pop() || String(path) }
  cloudOk.value = true
  cloudMsg.value = res.errors.length
    ? t('Fingerprint.Staging.PartialImport', { n: res.entries.length, skipped: res.errors.length })
    : ''
}

function undoImport(): void {
  importStaging.value = null
  cloudOk.value = true
  cloudMsg.value = t('Fingerprint.Staging.Undone')
}

function confirmImport(): void {
  if (!importStaging.value || importStaging.value.entries.length === 0) return
  importing.value = true
  cloudMsg.value = ''
  sendCmd('FingerLibImport', { Entries: importStaging.value.entries })
}
function ctxDeleteEntries(): void {
  const entry = libCtx.value.entry
  closeLibCtxMenu()
  deleteEntries(entry)
}

// ── Tab3 编辑 ──
const editMode = ref<'new' | 'edit'>('new')
const editForm = ref({ RuleIde: '', NameCN: '', NameEN: '', Dim: 'app', Website: '' })
const editEntryUuid = ref('') // 条目唯一 ID（只读展示/保存透传；控制器侧更新时保留库中原值）
const editImpliesList = ref<string[]>([])
const editRules = ref<any[]>([])
const reseeding = ref(false)
const advancedJson = ref(false)
const advancedText = ref('')
const saving = ref(false)
const saveErr = ref('')

// ── TCP 收发 ──
let unsubscribeTcp: (() => void) | null = null
let unsubStatus: (() => void) | null = null // TCP 状态订阅（恢复连接时重拉任务历史/指纹库）

function sendCmd(cmd: string, data: any): void {
  window.api?.TcpSend('MainGui', cmd, '', '', JSON.stringify({ CommandA: cmd, Data: data ?? {} }))
}

onMounted(() => {
  restoreLibColWidths()
  restorePanelHeights()
  loadTaskList()
  loadLib(1)
  loadOnlineNodes()
  document.addEventListener('mousedown', onDocMouseDownForCtx)
  document.addEventListener('scroll', onScrollCloseCtx, true)
  window.addEventListener('blur', closeLibCtxMenu)
  window.addEventListener('blur', closeTaskCtxMenu)
  unsubscribeTcp = tcpBus.on('*', (_a: any, _b: any, _c: any, _d: any, _s: any, data: any) => {
    try {
      if (!data) return
      const decoder = new TextDecoder('utf-8')
      const str = typeof data === 'string' ? data
        : (data instanceof Uint8Array || Array.isArray(data)) ? decoder.decode(new Uint8Array(data)) : ''
      if (!str) return
      const msg = JSON.parse(str)
      handlePush(msg.CommandA, msg.Data)
    } catch { /* 非 JSON 帧忽略 */ }
  })
  // TCP 恢复连接时重拉（2026-10-27）：面板常驻挂载，onMounted 发请求时 TCP 往往还没连上，
  // 任务历史/指纹库从此空白——连接建立瞬间补一次。
  unsubStatus = tcpBus.onStatusChange((st: any) => {
    if (st?.connected) {
      loadTaskList()
      loadLib(libPage.value)
      loadOnlineNodes()
      if (selectedTaskIde.value) loadTaskDetail()
    }
  })
})

// 面板变为可见时重拉一次（v-show 常驻挂载，离开期间的数据变化在切回瞬间可见）
watch(() => props.active, (v: boolean) => {
  if (!v) return
  loadTaskList()
  loadLib(libPage.value)
  loadOnlineNodes()
  if (selectedTaskIde.value) loadTaskDetail()
})

onUnmounted(() => {
  unsubscribeTcp?.()
  unsubscribeTcp = null
  unsubStatus?.()
  unsubStatus = null
  document.removeEventListener('mousedown', onDocMouseDownForCtx)
  document.removeEventListener('scroll', onScrollCloseCtx, true)
  window.removeEventListener('blur', closeLibCtxMenu)
  window.removeEventListener('blur', closeTaskCtxMenu)
  endColResize() // 拖拽中途卸载时清掉全局监听
  endPanelDrag() // 高度拖拽同理
})

function handlePush(cmd: string, data: any): void {
  if (!cmd) return
  switch (cmd) {
    case 'FingerTaskPush':
      if (data?.TaskIde && data.Domain && data.Hits?.length) mergePushRows(data)
      // 任务行按 TaskIde 更新（2026-10-28）：此前只在"该任务恰为当前选中任务"时刷新，
      // 用户切到别的任务后，后台任务的进度/终态在列表里永远停在创建时的 0/N。
      if (data?.TaskIde) refreshTaskRow(data)
      if (data?.TaskIde === selectedTaskIde.value && data?.Finished) loadTaskDetail()
      // 结束帧无条件与库对账（2026-10-28）：状态/进度以控制器落库为准，
      // 乱序帧、停止/失败的终态区分、丢帧都在这里一次纠正。
      if (data?.Finished) loadTaskList()
      break
    case 'FingerTaskStartOK': {
      starting.value = false
      // 自动选中新任务（2026-10-27）：结果推送按 selectedTaskIde 合并（mergePushRows），
      // 不选中 = 实时识别结果与结果卡片永远空白（用户"点了识别什么也看不到"的 GUI 主因）。
      if (data?.TaskIde) {
        selectedTaskIde.value = data.TaskIde
        selectedTaskName.value = data.TaskName || data.TaskIde
        loadTaskDetail() // 新任务可能还没有推送帧：先拉一次详情占位（结果卡片立即出现）
      }
      loadTaskList(1) // 新任务在最前（控制器按 id 倒序），回到第一页立刻可见
      break
    }
    case 'FingerTaskStartErr':
      starting.value = false
      startErr.value = data?.Msg || data?.Code || t('Fingerprint.Task.StartFail')
      break
    case 'GetOnlineNodesResult': {
      // 在线扫描节点清单（Source=2 已在控制器侧过滤，AiAgents 不参与指纹任务）
      const arr = Array.isArray(data?.ScanNodes) ? data.ScanNodes : []
      nodeOptions.value = arr.filter((n: any) => n && n.NodeUUID)
      // 已选节点已离线/被移除：回落到"自动选择"，避免下拉空白或把任务发给离线 UUID
      if (nodeInput.value && !nodeOptions.value.some((n) => n.NodeUUID === nodeInput.value)) {
        nodeInput.value = ''
      }
      break
    }
    case 'FingerTaskList': {
      // 2026-10-24 根因修复：此前缺本 case，控制器任务列表回包被整体丢弃（任务历史永远空白）
      const arr = Array.isArray(data?.List) ? data.List : []
      taskList.value = arr
      taskTotal.value = Number(data?.Total) || arr.length
      // 删除后当前页可能超界：回退到最后一个有效页
      const maxTaskPage = Math.max(1, Math.ceil(taskTotal.value / taskPageSize.value))
      if (taskPage.value > maxTaskPage) loadTaskList(maxTaskPage)
      break
    }
    case 'FingerTaskDetail':
      // 2026-10-24 根因修复：此前缺本 case，任务结果回包被丢弃（结果卡片永远空白）
      if (data?.Task?.TaskName) selectedTaskName.value = data.Task.TaskName
      resultRows.value = Array.isArray(data?.Results) ? data.Results : []
      break
    case 'FingerLibList': {
      // 2026-10-24 根因修复：此前缺本 case，控制器回包被丢弃导致指纹库列表永远空白
      const arr = Array.isArray(data?.List) ? data.List : []
      libList.value = arr
      libTotal.value = Number(data?.Total) || arr.length
      // 批量删除/云端合并后当前页可能超界：回退到最后一个有效页（回包 Page 为空时不处理）
      const maxPage = Math.max(1, Math.ceil(libTotal.value / libPageSize.value))
      if (libPage.value > maxPage) loadLib(maxPage)
      break
    }
    case 'FingerLibResult':
      if (data?.Action === 'save') saveErr.value = data?.Ok ? '' : (data?.Msg || '')
      else {
        // reseed / push / toggle / delete / import 的结果都给用户可见反馈（成功含库规模信息）
        cloudOk.value = !!data?.Ok
        cloudMsg.value = String(data?.Msg || (data?.Ok ? $tResultText(data) : ''))
      }
      if (data?.Action === 'import') {
        importing.value = false
        if (data?.Ok) importStaging.value = null // 确认导入完成：清暂缓区
      }
      if (!data?.Ok && data?.Msg) cloudMsg.value = data?.Msg
      loadLib(libPage.value)
      break
    case 'FingerLibExportData': {
      // 导出回包（2026-10-24）：控制器全量/勾选条目 → 弹保存框落盘
      const entries = Array.isArray(data?.Entries) ? data.Entries : []
      if (entries.length === 0) {
        cloudOk.value = false
        cloudMsg.value = t('Fingerprint.Staging.ExportNone')
        break
      }
      const stamp = new Date().toISOString().slice(0, 10)
      void saveTextFile(`fingerprint-lib-${stamp}.json`, toExportJson(entries),
        t('Fingerprint.Staging.SavedN', { n: entries.length }))
      break
    }
    case 'FingerCloudResult':
      cloudBusy.value = false
      cloudOk.value = !!data?.Ok
      cloudMsg.value = cloudResultText(data)
      // 分享需要登录（未登录/激活码无效/token 过期）→ 直接唤起用户中心，避免只看到一条错误。
      if (data?.needLogin) eventBus.emit('open-user-center')
      if (data?.Action === 'pull' && data?.Ok) loadLib(1)
      break
  }
}

// 非 save 动作的成功兜底文案（控制器 Msg 缺失时）
function $tResultText(data: any): string {
  if (data?.Action === 'reseed') return t('Fingerprint.Lib.ReseedDone')
  if (data?.Action === 'push') return t('Fingerprint.Cloud.PushSent')
  if (data?.Action === 'delete') return t('Fingerprint.Lib.Deleted', { n: data?.Deleted ?? 1 })
  if (data?.Action === 'import') {
    return t('Fingerprint.Staging.Imported', {
      inserted: data?.Inserted ?? 0, updated: data?.Updated ?? 0, failed: data?.Failed ?? 0,
    })
  }
  return ''
}

function cloudResultText(data: any): string {
  if (!data?.Ok) return data?.Msg || ''
  if (data.Action === 'share') {
    return t('Fingerprint.Cloud.ShareDone', { accepted: data.Accepted ?? 0, skipped: data.Skipped ?? 0 })
  }
  if (data.Action === 'pull') {
    return t('Fingerprint.Cloud.PullDone', { added: data.Added ?? 0, updated: data.Updated ?? 0, skipped: data.Skipped ?? 0 })
  }
  return ''
}

function mergePushRows(batch: any): void {
  // 2026-10-24 串扰修复：只合并当前选中任务的结果（此前任意任务的推送都会追加进当前视图）
  if (batch.TaskIde !== selectedTaskIde.value) return
  for (const h of batch.Hits) {
    resultRows.value.push({
      Domain: batch.Domain, Tech: h.Tech, Dim: h.Dim, Score: h.Score,
      Confirmed: h.Confirmed, ImpliedBy: h.ImpliedBy || '', Evidence: JSON.stringify(h.Evidence || []),
    })
  }
  if (!techNames.value.length) loadTechNames(batch.Hits)
}

// 任务名下方的目标摘要：Targets 是 JSON 数组字符串，取第一个做副标题，气泡给全量
function taskTarget(task: any): string {
  const arr = taskTargetsArr(task)
  return arr.length ? arr[0] : ''
}
function taskTargetsText(task: any): string {
  return taskTargetsArr(task).join('，')
}
function taskTargetsArr(task: any): string[] {
  try {
    const arr = typeof task?.Targets === 'string' ? JSON.parse(task.Targets) : (Array.isArray(task?.Targets) ? task.Targets : [])
    return Array.isArray(arr) ? arr.map((s: any) => String(s)) : []
  } catch { return [] }
}

// 首批推送时顺带补一份技术显示名（避免额外拉词表）
function loadTechNames(hits: any[]): void {
  techNames.value = (hits || []).map((h: any) => ({ id: h.Tech, nameCn: h.Tech, nameEn: h.Tech }))
}

function refreshTaskRow(batch: any): void {
  const task = taskList.value.find((x) => x.TaskIde === batch.TaskIde)
  if (!task) return
  // 2026-10-28 进度准确性修复（同控制器 UpdateFingerTaskProgress 口径）：
  //   ① 进度只增不减——节点的多目标完成帧由不同协程并发回传，控制器转发**不保证顺序**，
  //      乱序帧（结束帧 Done=N 之后又到中间帧 Done=N-1）会把行进度改回去，
  //      真机表现即"状态已完成、进度条不满"；
  //   ② 结束帧不在这里猜终态（停止/失败/完成的区分交给控制器 DB），
  //      由 handlePush 结束帧统一 loadTaskList 用权威数据覆盖。
  task.DoneDomains = Math.max(Number(task.DoneDomains) || 0, Number(batch.Done) || 0)
  task.TotalDomains = Math.max(Number(task.TotalDomains) || 0, Number(batch.Total) || 0)
}

// taskProgressPct 进度条宽度（0-100 钳制；无总数视为 0%）。
function taskProgressPct(task: any): number {
  const total = Number(task?.TotalDomains) || 0
  const done = Number(task?.DoneDomains) || 0
  if (total <= 0) return 0
  return Math.max(0, Math.min(100, Math.round((done / total) * 1000) / 10))
}

// ── Tab1 执行节点：在线扫描节点下拉（2026-10-27） ──
function loadOnlineNodes(): void {
  sendCmd('GetOnlineNodes', {})
}

// 下拉项展示：节点名（IP:端口），无名称时回退 UUID——控制器回包的 ScanNodes 条目。
function nodeOptionText(n: any): string {
  const uuid = String(n?.NodeUUID || '')
  const name = String(n?.NodeName || n?.Hostname || uuid).trim()
  const ip = String(n?.NodeIP || '').trim()
  return ip ? `${name}（${ip}）` : name
}

// ── Tab1 动作 ──
function startTask(): void {
  const targets = targetsInput.value.split('\n').map((s) => s.trim()).filter(Boolean)
  if (targets.length === 0) {
    startErr.value = t('Fingerprint.Task.EmptyTargets')
    return
  }
  starting.value = true
  startErr.value = ''
  resultRows.value = []
  selectedTaskIde.value = ''
  sendCmd('FingerTaskStart', {
    TaskName: '', Targets: targets, NodeUUID: nodeInput.value.trim(),
    Concurrency: concurrency.value, Timeout: timeoutSec.value, DeepProbe: deepProbe.value,
  })
}

// 任务历史列表：page 省略=刷新当前页（删除后/推送驱动刷新都保持页位）
function loadTaskList(page?: number): void {
  if (page !== undefined) taskPage.value = Math.max(1, page)
  sendCmd('FingerTaskList', { Page: taskPage.value, PageSize: taskPageSize.value })
}

function openTaskDetail(task: any): void {
  selectedTaskIde.value = task.TaskIde
  selectedTaskName.value = task.TaskName
  loadTaskDetail()
}

function loadTaskDetail(): void {
  if (selectedTaskIde.value) sendCmd('FingerTaskDetail', { TaskIde: selectedTaskIde.value })
}

async function deleteTask(task: any): Promise<void> {
  const ok = await $alert.confirm(
    t('common.confirmDelete'),
    t('Fingerprint.Task.DeleteConfirm', { name: task.TaskName || task.TaskIde }),
    { type: 'error', confirmText: t('common.deleteNow'), cancelText: t('common.cancel') }
  )
  if (!ok) return
  sendCmd('FingerTaskDelete', { TaskIde: task.TaskIde })
  if (selectedTaskIde.value === task.TaskIde) {
    selectedTaskIde.value = ''
    resultRows.value = []
  }
  setTimeout(loadTaskList, 300)
}

function statusText(s: number): string {
  const keys = ['Fingerprint.Task.StatusPending', 'Fingerprint.Task.StatusRunning', 'Fingerprint.Task.StatusDone',
    'Fingerprint.Task.StatusStopped', 'Fingerprint.Task.StatusFailed']
  return t(keys[s] || keys[0])
}
function statusClass(s: number): string {
  return ['st-pending', 'st-running', 'st-done', 'st-stopped', 'st-failed'][s] || 'st-pending'
}
function shortNode(uuid: string): string {
  return uuid ? uuid.slice(0, 8) + '…' : '-'
}

// ── Tab2 动作 ──
function loadLib(page: number): void {
  if (page < 1) page = 1
  libPage.value = page
  sendCmd('FingerLibList', { Keyword: libKeyword.value.trim(), Dim: libDim.value, Page: page, PageSize: libPageSize.value })
}

function newEntry(): void {
  editMode.value = 'new'
  editForm.value = { RuleIde: '', NameCN: '', NameEN: '', Dim: 'app', Website: '' }
  editEntryUuid.value = ''
  editImpliesList.value = []
  editRules.value = [defaultRuleRow()]
  advancedJson.value = false
  saveErr.value = ''
  switchTab('edit')
}

function editEntry(entry: any): void {
  editMode.value = 'edit'
  editForm.value = {
    RuleIde: entry.RuleIde, NameCN: entry.NameCN, NameEN: entry.NameEN,
    Dim: entry.Dim, Website: entry.Website,
  }
  editEntryUuid.value = String(entry.EntryUuid || '')
  editImpliesList.value = [...(entry.Implies || [])]
  editRules.value = (entry.Rules || []).map(normalizeRuleRow)
  advancedText.value = JSON.stringify(editRules.value, null, 2)
  advancedJson.value = false
  saveErr.value = ''
  switchTab('edit')
}

async function toggleEntry(entry: any): Promise<void> {
  sendCmd('FingerLibToggle', { RuleIde: entry.RuleIde, Enabled: !entry.Enabled })
  setTimeout(() => loadLib(libPage.value), 300)
}

async function deleteEntry(entry: any): Promise<void> {
  if (!window.confirm(t('Fingerprint.Lib.DeleteConfirm', { id: entry.RuleIde }))) return
  sendCmd('FingerLibDelete', { RuleIdes: [entry.RuleIde] })
  const next = new Set(shareSel.value)
  next.delete(entry.RuleIde)
  shareSel.value = next
  setTimeout(() => loadLib(libPage.value), 300)
}

// 批量删除：优先删勾选条目（跨页累计），无勾选时删右键所在行
function deleteEntries(ctxEntry?: any): void {
  const ides: string[] = []
  if (shareSel.value.size > 0) {
    if (!window.confirm(t('Fingerprint.Lib.DeleteSelConfirm', { n: shareSel.value.size }))) return
    ides.push(...Array.from(shareSel.value))
  } else if (ctxEntry?.RuleIde) {
    if (!window.confirm(t('Fingerprint.Lib.DeleteConfirm', { id: ctxEntry.RuleIde }))) return
    ides.push(ctxEntry.RuleIde)
  } else {
    return
  }
  sendCmd('FingerLibDelete', { RuleIdes: ides })
  const next = new Set(shareSel.value)
  for (const id of ides) next.delete(id)
  shareSel.value = next
  setTimeout(() => loadLib(libPage.value), 300)
}

function toggleShareSel(ruleIde: string): void {
  const next = new Set(shareSel.value)
  if (next.has(ruleIde)) next.delete(ruleIde)
  else next.add(ruleIde)
  shareSel.value = next
}

function shareCloud(): void {
  if (shareSel.value.size === 0) {
    cloudMsg.value = t('Fingerprint.Cloud.ShareNone')
    cloudOk.value = false
    return
  }
  cloudBusy.value = true
  cloudMsg.value = ''
  sendCmd('FingerCloudShare', { RuleIdes: Array.from(shareSel.value) })
}

// 分享全部：GUI 分页只有当前页 ID，全量口径由控制器拉库（FingerCloudShare All=true）
function analyzeAllCloud(): void {
  cloudBusy.value = true
  cloudMsg.value = ''
  sendCmd('FingerCloudShare', { All: true })
}

function pullCloud(): void {
  cloudBusy.value = true
  cloudMsg.value = ''
  sendCmd('FingerCloudPull', {})
}

function pushNodes(): void {
  sendCmd('FingerLibPushAll', {})
  cloudMsg.value = t('Fingerprint.Cloud.PushSent')
  cloudOk.value = true
}

// ── Tab3 动作 ──
function defaultRuleRow(): any {
  return { source: 'body', header: '', match: 'contains', value: '', values: [], all: [], path: '', deep: false, weight: 80 }
}

// 取消编辑：放弃当前编辑态回列表（未保存的改动不落库）
function cancelEdit(): void {
  editMode.value = 'new'
  editEntryUuid.value = ''
  switchTab('lib')
}

function normalizeRuleRow(r: any): any {
  return {
    source: r.source || 'body', header: r.header || '', match: r.match || 'contains',
    value: r.value || '', values: r.values || [], all: r.all || [],
    path: r.path || '', deep: !!r.deep, weight: r.weight || 80,
  }
}

function addRuleRow(): void {
  editRules.value.push(defaultRuleRow())
}

function saveEntry(): void {
  let rules = editRules.value.map(normalizeRuleRow)
  if (advancedJson.value) {
    try {
      rules = JSON.parse(advancedText.value)
    } catch (e: any) {
      saveErr.value = t('Fingerprint.Edit.BadJson') + ' ' + (e?.message || '')
      return
    }
  }
  const entry = {
    ...editForm.value,
    EntryUuid: editEntryUuid.value, // 条目身份透传（更新路径控制器保留库中原值；防删库重建后身份漂移）
    Implies: editImpliesList.value.map((s) => s.trim()).filter(Boolean),
    Rules: rules.filter((r: any) => (r.match === 'exists' || String(r.value || '').trim() !== '') || (r.all?.length > 0)),
    Enabled: true,
  }
  if (!String(entry.RuleIde || '').trim()) {
    saveErr.value = t('Fingerprint.Edit.NeedId')
    return
  }
  saving.value = true
  saveErr.value = ''
  sendCmd('FingerLibSave', entry)
  setTimeout(() => { saving.value = false }, 500)
}

function switchTab(tab: 'task' | 'lib' | 'edit'): void {
  activeTab.value = tab
  if (tab === 'lib') loadLib(libPage.value)
}

// ── 内置库重导 ──
function reseedLib(): void {
  if (reseeding.value) return
  reseeding.value = true
  sendCmd('FingerLibReseed', {})
  setTimeout(() => { reseeding.value = false; loadLib(1) }, 1500)
}

// ── 文案辅助：来源/方式中文显示（value 保持协议英文） ──
function srcText(s: string): string {
  const map: Record<string, string> = {
    body: 'Fingerprint.Src.Body', title: 'Fingerprint.Src.Title', header: 'Fingerprint.Src.Header',
    cookie: 'Fingerprint.Src.Cookie', url: 'Fingerprint.Src.Url', response: 'Fingerprint.Src.Response',
    favicon: 'Fingerprint.Src.Favicon',
  }
  return t(map[s] || s)
}
function matchText(m: string): string {
  const map: Record<string, string> = {
    contains: 'Fingerprint.Match.Contains', contains_any: 'Fingerprint.Match.ContainsAny',
    regex: 'Fingerprint.Match.Regex', prefix: 'Fingerprint.Match.Prefix', suffix: 'Fingerprint.Match.Suffix',
    equals: 'Fingerprint.Match.Equals', exists: 'Fingerprint.Match.Exists',
    hash: 'Fingerprint.Match.Hash', md5: 'Fingerprint.Match.Md5',
  }
  return t(map[m] || m)
}

// ── 链路编辑器：候选与显示名（取自当前已加载的库列表；未加载到的技术原样显示 ID） ──
const knownTechs = computed(() => {
  const out: { id: string; label: string }[] = []
  for (const e of libList.value) {
    out.push({ id: e.RuleIde, label: e.NameCN || e.NameEN || e.RuleIde })
  }
  return out
})
function techDisplayName(id: string): string {
  const key = String(id || '').trim().toLowerCase()
  if (!key) return ''
  const hit = libList.value.find((e) => String(e.RuleIde).toLowerCase() === key)
  return hit ? (hit.NameCN || hit.NameEN || hit.RuleIde) : ''
}
const chainPreview = computed(() => {
  const segs = [editForm.value.NameCN || editForm.value.NameEN || editForm.value.RuleIde]
  for (const imp of editImpliesList.value) {
    const name = techDisplayName(imp)
    segs.push(name || imp.trim())
  }
  return segs.filter((s) => s).join(' › ')
})

// ── 文案辅助 ──
function dimText(d: string): string {
  const map: Record<string, string> = {
    lang: 'Fingerprint.Dim.Lang', app: 'Fingerprint.Dim.App', server: 'Fingerprint.Dim.Server',
    os: 'Fingerprint.Dim.Os', waf: 'Fingerprint.Dim.Waf', cdn: 'Fingerprint.Dim.Cdn', device: 'Fingerprint.Dim.Device',
  }
  return t(map[d] || 'Fingerprint.Dim.App')
}
function badgeDimText(d: string): string { return dimText(d) }
// locale 引用保留（避免未使用告警；切语言时 t() 自动重译）
void locale
</script>

<style scoped>
/* ==================== 指纹识别面板（2026-10-24 美化：铺满窗口 + 卡片化） ==================== */
.finger-panel {
  display: flex; flex-direction: column; height: 100%; box-sizing: border-box;
  padding: 10px 12px; gap: 10px; overflow: hidden; background: var(--tss-bg);
}
/* ── Tab 头（2026-10-24 对齐插件商店顶部分段控件样式） ── */
.finger-tabs {
  display: inline-flex; align-items: center; gap: 2px; padding: 3px;
  border-radius: 10px; background: #eef2f7; border: 1px solid #e4eaf3;
  flex: none; align-self: flex-start;
}
.finger-tab {
  display: flex; align-items: center; gap: 6px;
  border: 0; background: transparent; color: #4b5563; cursor: pointer;
  padding: 7px 16px; border-radius: 8px; font-size: 13px; font-weight: 500;
  line-height: 1.25; white-space: nowrap;
  transition: background-color .15s, color .15s, box-shadow .15s;
}
.finger-tab:hover { color: #2563eb; background: rgba(255, 255, 255, .75); }
.finger-tab.active,
.finger-tab.active:hover {
  background: #fff; color: #2563eb; font-weight: 600;
  box-shadow: 0 1px 3px rgba(15, 23, 42, .14);
}
html[data-tss-base='dark'] .finger-tabs { background: #0d1424; border-color: #1b2436; }
html[data-tss-base='dark'] .finger-tab { color: #8fa0b8; }
html[data-tss-base='dark'] .finger-tab:hover { color: #60a5fa; background: rgba(96, 165, 250, .08); }
html[data-tss-base='dark'] .finger-tab.active,
html[data-tss-base='dark'] .finger-tab.active:hover {
  background: #16203a; color: #60a5fa; box-shadow: inset 0 0 0 1px #24304a;
}
/* 编辑中标记（2026-10-24）：编辑指纹期间「指纹编辑」Tab 常显琥珀色脉冲圆点（跨 Tab 提醒未完成的编辑） */
.finger-tab.editing { color: #b45309; }
.finger-tab.editing.active { color: #b45309; }
html[data-tss-base='dark'] .finger-tab.editing,
html[data-tss-base='dark'] .finger-tab.editing.active { color: #f59e0b; }
.editing-dot {
  width: 7px; height: 7px; border-radius: 50%; background: #f59e0b; flex: none;
  box-shadow: 0 0 0 3px rgba(245, 158, 11, .18);
  animation: editingPulse 1.6s ease-in-out infinite;
}
@keyframes editingPulse {
  0%, 100% { box-shadow: 0 0 0 2px rgba(245, 158, 11, .22); }
  50% { box-shadow: 0 0 0 5px rgba(245, 158, 11, .05); }
}
html[data-tss-base='tss-software-rendering'] .editing-dot { animation: none; }
.tab-ico { flex: none; }
/* ── 主体 ── */
.finger-body { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; overflow: hidden; }
.panel-card {
  background: var(--tss-card); border: 1px solid var(--tss-border);
  border-radius: 10px; padding: 12px 14px; box-sizing: border-box;
  display: flex; flex-direction: column; gap: 8px; min-height: 0;
}
.card-title { display: flex; align-items: center; justify-content: space-between; font-weight: 700; font-size: 14px; }
.section-title {
  font-weight: 700; font-size: 13.5px; border-left: 3px solid var(--tss-primary);
  padding-left: 8px;
}
.task-body .panel-card { flex: none; }
/* 发起识别卡紧凑化（2026-10-28）：标题/目标/开始识别一行 + 控件一行；
   目标 URL 从 4 行 textarea 缩到 2 行（可手动拉伸），把高度让给任务历史 */
.launch-card { padding: 10px 14px; gap: 6px; }
.launch-top { display: flex; align-items: flex-start; gap: 10px; }
.launch-title { font-weight: 700; font-size: 14px; white-space: nowrap; line-height: 32px; }
.launch-target-wrap { flex: 1; min-width: 0; display: flex; }
.launch-target-wrap :deep(.tip-bubble-trigger) { flex: 1; display: flex; }
.launch-targets { flex: 1; min-height: 44px; max-height: 84px; resize: vertical; padding: 6px 9px; }
.launch-start-wrap { display: flex; align-items: center; height: 44px; flex: none; }
.launch-start-wrap :deep(.tip-bubble-trigger) { display: flex; }
.launch-start { white-space: nowrap; }
.launch-controls { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.launch-label { font-size: 12px; font-weight: 600; color: var(--tss-fg-dim); white-space: nowrap; }
.launch-sep { width: 1px; height: 16px; background: var(--tss-border); margin: 0 2px; }
.finger-input.compact { padding: 3px 7px; font-size: 12px; height: 26px; }
.node-input.compact { width: 210px; }
.num-input.compact { width: 58px; }
.checkbox-label.compact { font-size: 12px; }
/* 高度可调（2026-10-27）：历史卡 flex-basis 由内联 taskHistoryPct 控制（不 grow），
   结果卡吃掉剩余全部空间——拖动中间横条即调整两块占比 */
.task-body .task-history-card { flex: 0 1 30%; min-height: 140px; }
.task-body .result-card { flex: 1 1 0; min-height: 120px; }
/* 历史卡与结果卡之间的高度拖拽条 */
.panel-drag-bar {
  flex: none; height: 7px; margin: -1px 2px; border-radius: 4px;
  cursor: row-resize; background: rgba(127, 137, 158, .14);
  transition: background .15s;
}
.panel-drag-bar:hover { background: rgba(59, 130, 246, .4); }
.scroll-area { flex: 1; min-height: 0; overflow: auto; }
.lib-body .lib-table-card { flex: 1; }
.rules-scroll { max-height: 320px; }
/* ── 表单 ── */
.form-row { display: flex; flex-direction: column; gap: 4px; }
.field-label { font-size: 12.5px; font-weight: 600; color: var(--tss-fg-dim); }
.form-row-inline { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.form-row-inline > .field-label { white-space: nowrap; }
.form-grid { display: grid; grid-template-columns: repeat(4, minmax(160px, 1fr)); gap: 10px; }
.grid-field { display: flex; flex-direction: column; gap: 4px; font-size: 12.5px; color: var(--tss-fg-dim); }
.grid-field.span2 { grid-column: span 2; }
.finger-input {
  padding: 5px 9px; border: 1px solid var(--tss-border); border-radius: 6px;
  background: var(--tss-code-bg); color: var(--tss-fg); font-size: 13px; box-sizing: border-box;
}
.finger-input:focus { outline: none; border-color: var(--tss-primary); }
.finger-textarea {
  width: 100%; box-sizing: border-box; padding: 7px 9px; border: 1px solid var(--tss-border);
  border-radius: 6px; font-family: Consolas, monospace; font-size: 12.5px; line-height: 1.5;
  background: var(--tss-code-bg); color: var(--tss-fg);
}
.finger-textarea:focus { outline: none; border-color: var(--tss-primary); }
.node-input { width: 260px; cursor: pointer; }
.node-refresh { padding: 4px 9px; }
.num-input { width: 74px; }
.search-input { width: 260px; }
.dim-select { width: 130px; }
.checkbox-label { display: flex; align-items: center; gap: 4px; font-size: 13px; }
.toolbar-gap { flex: 1; }
/* ── 按钮 ── */
.finger-btn {
  padding: 6px 16px; border: 1px solid var(--tss-border); border-radius: 6px;
  background: var(--tss-hover); color: var(--tss-fg); cursor: pointer; font-size: 13px;
  transition: filter .12s;
}
.finger-btn:hover { filter: brightness(.97); }
.finger-btn.primary { background: var(--tss-primary); color: #fff; border-color: transparent; }
.finger-btn.small { padding: 4px 12px; font-size: 12.5px; }
.finger-btn.tiny { padding: 2px 9px; font-size: 12px; }
.finger-btn.danger { color: #c0392b; }
.finger-btn.ghost { background: transparent; }
.finger-btn:disabled { opacity: .5; cursor: not-allowed; }
/* ── 表格 ── */
.finger-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.finger-table th, .finger-table td { border-bottom: 1px solid var(--tss-border); padding: 7px 10px; text-align: left; }
.finger-table thead th {
  background: var(--tss-hover); font-weight: 600; position: sticky; top: 0; z-index: 1;
}
.finger-table tbody tr:hover { background: var(--tss-hover); }
.finger-table tbody tr { cursor: pointer; }
.rules-table tbody tr { cursor: default; }
tr.selected { background: var(--tss-hover); }
.center-cell { text-align: center; }
.cell-input { padding: 3px 7px; font-size: 12px; width: 100%; box-sizing: border-box; }
.cell-input.narrow { width: 110px; }
.cell-input.wide { min-width: 220px; }
.cell-input.tiny-num { width: 66px; }
.name-cell { display: flex; flex-direction: column; gap: 1px; }
.name-main { font-weight: 600; }
.name-site { font-size: 11.5px; color: var(--tss-fg-dim); }
.dim-id { color: var(--tss-fg-dim); font-size: 12px; }
.time-cell { color: var(--tss-fg-dim); font-size: 12px; white-space: nowrap; }
.dim-chip { padding: 2px 10px; border-radius: 10px; font-size: 12px; }
.dimchip-lang { background: #e8f7ee; color: #1c7c33; }
.dimchip-app { background: #e8f0fe; color: #1a55b0; }
.dimchip-server { background: #fdeee0; color: #a05a1a; }
.dimchip-os { background: #eaf7ee; color: #1c7c33; }
.dimchip-waf { background: #fdeaea; color: #a93226; }
.dimchip-cdn { background: #e8f4fd; color: #1a5276; }
.dimchip-device { background: #f3ecfb; color: #6c3483; }
.kind-chip { font-size: 12px; padding: 2px 10px; border-radius: 10px; }
.kind-builtin { background: #eef1f5; color: #555; }
.kind-custom { background: #e8f0fe; color: #1a55b0; }
.empty-row { text-align: center; color: var(--tss-fg-dim); padding: 22px 0 !important; }
/* ── 状态/进度 ── */
.status-badge { padding: 2px 10px; border-radius: 10px; font-size: 12px; }
.st-pending { background: #e8e8e8; }
.st-running { background: #d6e9ff; color: #1a55b0; }
.st-done { background: #d9f2dd; color: #1c7c33; }
.st-stopped { background: #f1e5c8; color: #8a6d1a; }
.st-failed { background: #fadbd8; color: #a93226; }
.progress-cell { display: flex; align-items: center; gap: 8px; min-width: 110px; }
.progress-bar { flex: 1; height: 6px; border-radius: 3px; background: #eceef2; overflow: hidden; }
.progress-fill { height: 100%; border-radius: 3px; background: var(--tss-primary); transition: width .3s; }
/* ── 任务历史表（2026-10-24 美化：对齐指纹库表格质感 + 分页条） ── */
.task-history-card { padding: 0; overflow: hidden; }
.task-history-card .card-title { padding: 10px 14px 6px; flex: none; }
.task-table {
  table-layout: fixed; width: 100%; border-collapse: separate; border-spacing: 0; font-size: 12.8px;
}
.task-table thead th {
  position: sticky; top: 0; z-index: 2;
  background: var(--tss-hover); color: var(--tss-fg-dim);
  font-weight: 600; font-size: 12px; letter-spacing: .3px;
  padding: 9px 10px; text-align: left; border-bottom: 1px solid var(--tss-border);
  user-select: none; white-space: nowrap;
}
.task-table thead th.th-actions { text-align: center; }
.task-table td {
  padding: 8px 10px; border-bottom: 1px solid var(--tss-border);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.task-table tbody tr { transition: background .12s; }
.task-table tbody tr:nth-child(even) { background: rgba(127, 127, 127, .035); }
.task-table tbody tr:hover { background: var(--tss-hover); }
.task-table tbody tr.selected { background: var(--tss-hover); box-shadow: inset 3px 0 0 var(--tss-primary); }
.task-table tbody tr:last-child td { border-bottom: none; }
.task-table .name-cell { padding-left: 12px; }
.task-table .name-main { max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
/* 状态徽章加状态圆点：识别中带呼吸动画 */
.task-table .status-badge { display: inline-flex; align-items: center; gap: 6px; }
.status-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; flex: none; opacity: .9; }
.st-running .status-dot { animation: statusPulse 1.4s ease-in-out infinite; }
@keyframes statusPulse {
  0%, 100% { opacity: 1; }
  50% { opacity: .45; }
}
html[data-tss-base='tss-software-rendering'] .st-running .status-dot { animation: none; }
.progress-num { font-variant-numeric: tabular-nums; color: var(--tss-fg-dim); font-size: 12px; }
/* ── 识别结果 ── */
.result-domain {
  border: 1px solid var(--tss-border); border-radius: 8px; padding: 10px 12px;
  display: flex; flex-direction: column; gap: 6px; margin-bottom: 8px;
}
.domain-line { display: flex; align-items: center; gap: 7px; font-weight: 700; font-size: 13.5px; }
.domain-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--tss-primary); flex: none; }
.evidence-box { font-size: 12px; }
.evidence-box summary { cursor: pointer; color: var(--tss-fg-dim); }
.evidence-line { display: flex; gap: 8px; padding: 2px 0 2px 14px; }
.ev-tech { color: var(--tss-primary); min-width: 90px; font-weight: 600; }
.ev-src { color: var(--tss-fg-dim); min-width: 70px; flex: none; }
.ev-text { word-break: break-all; color: var(--tss-fg-dim); }
/* ── 库工具栏/消息 ── */
.lib-toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.sel-count-chip {
  font-size: 12px; padding: 2px 11px; border-radius: 11px;
  background: var(--tss-hover); color: var(--tss-primary); font-weight: 600; white-space: nowrap;
}
.cloud-msg {
  padding: 7px 12px; border-radius: 6px; background: #fdeaea; color: #a93226; font-size: 13px;
  display: flex; align-items: center; gap: 10px;
}
.cloud-msg.ok { background: #d9f2dd; color: #1c7c33; }

/* ── 库表格（2026-10-24 重构：列宽拖拽 + 勾选第一列 + 匹配内容摘要 + 质感优化） ── */
.lib-table-card { padding: 0; overflow: hidden; }
.lib-table-card .scroll-area { overflow: auto; }
.lib-table {
  table-layout: fixed; width: 100%; border-collapse: separate; border-spacing: 0; font-size: 12.8px;
}
.lib-table thead th {
  position: sticky; top: 0; z-index: 2;
  background: var(--tss-hover); color: var(--tss-fg-dim);
  font-weight: 600; font-size: 12px; letter-spacing: .3px;
  padding: 9px 0; text-align: left; border-bottom: 1px solid var(--tss-border);
  user-select: none; white-space: nowrap;
}
.lib-table thead th .th-inner { display: inline-flex; align-items: center; max-width: calc(100% - 8px); overflow: hidden; }
.lib-table thead th.th-check, .lib-table thead th.th-actions { padding: 9px 8px; }
.col-resizer {
  position: absolute; right: -3px; top: 0; width: 7px; height: 100%;
  cursor: col-resize; z-index: 3; touch-action: none;
}
.col-resizer:hover { background: var(--tss-primary); opacity: .45; border-radius: 2px; }
body.col-resizing, body.col-resizing * { cursor: col-resize !important; user-select: none !important; }
.lib-table td {
  padding: 8px 10px; border-bottom: 1px solid var(--tss-border);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.lib-table tbody tr { transition: background .12s; }
.lib-table tbody tr:nth-child(even) { background: rgba(127, 127, 127, .035); }
.lib-table tbody tr:hover { background: var(--tss-hover); }
.lib-table tbody tr.checked { background: var(--tss-hover); box-shadow: inset 3px 0 0 var(--tss-primary); }
.lib-table tbody tr:last-child td { border-bottom: none; }
.cell-check, .th-check { text-align: center; vertical-align: middle; }
.cell-check input[type='checkbox'], .th-check input[type='checkbox'] {
  width: 14px; height: 14px; margin: 0; cursor: pointer;
  accent-color: var(--tss-primary); vertical-align: middle;
}
.num-cell { text-align: right; color: var(--tss-fg-dim); font-variant-numeric: tabular-nums; }
.lib-table thead th:nth-child(7) { text-align: right; }
/* 链路列：隐含技术小 chip（悬停 title 看全链） */
.chain-cell { overflow: hidden; }
.chain-briefs { display: flex; align-items: center; gap: 4px; overflow: hidden; }
.chain-chip {
  padding: 1px 7px; border-radius: 4px; font-size: 11.5px; flex: none; max-width: 92px;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  background: var(--tss-code-bg); color: var(--tss-primary); border: 1px solid var(--tss-border);
}
/* 空值占位（无链路/无规则的"—"） */
.none-mark { color: var(--tss-fg-dim); opacity: .45; }
.none-mark.warn { color: #c07a2a; opacity: 1; font-weight: 600; }
/* 匹配内容摘要 chip */
.match-briefs { display: flex; align-items: center; gap: 5px; overflow: hidden; }
.match-brief {
  display: inline-flex; align-items: center; gap: 5px; max-width: 158px; flex: none;
  padding: 1.5px 7px; border-radius: 4px; background: var(--tss-code-bg);
  border: 1px solid var(--tss-border); font-size: 11.5px; overflow: hidden;
}
.mb-mode { color: var(--tss-fg-dim); flex: none; }
.mb-val {
  font-family: Consolas, monospace; color: var(--tss-fg);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.match-more { font-size: 11.5px; color: var(--tss-fg-dim); flex: none; font-weight: 600; }
/* 行内图标按钮 */
.cell-actions { text-align: center; white-space: nowrap; }
.icon-btn {
  display: inline-flex; align-items: center; justify-content: center;
  width: 24px; height: 24px; margin: 0 1px; padding: 0;
  border: 1px solid transparent; border-radius: 5px;
  background: transparent; color: var(--tss-fg-dim); cursor: pointer; transition: all .12s;
}
.icon-btn:hover { background: var(--tss-hover); color: var(--tss-primary); border-color: var(--tss-border); }
.icon-btn.danger:hover { background: #fdeaea; color: #c0392b; border-color: #f5c6cb; }
/* ── 库分页 ── */
.lib-pager {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  flex-wrap: wrap; padding: 9px 12px; flex: none; font-size: 12.5px;
  border-top: 1px solid var(--tss-border); background: var(--tss-card);
}
.pager-info { color: var(--tss-fg-dim); font-size: 12px; white-space: nowrap; }
.pager-right { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
.page-size-wrap { display: flex; align-items: center; gap: 5px; color: var(--tss-fg-dim); font-size: 12px; white-space: nowrap; }
.page-size-select, .jump-input {
  padding: 2px 6px; border: 1px solid var(--tss-border); border-radius: 5px;
  background: var(--tss-code-bg); color: var(--tss-fg); font-size: 12px; box-sizing: border-box;
}
.page-size-select { cursor: pointer; }
.page-size-select:focus, .jump-input:focus { outline: none; border-color: var(--tss-primary); }
.jump-input { width: 46px; text-align: center; }
.pager-btns { display: flex; align-items: center; gap: 3px; }
.pg-btn {
  min-width: 25px; height: 25px; padding: 0 7px; border: 1px solid var(--tss-border);
  border-radius: 5px; background: var(--tss-card); color: var(--tss-fg);
  font-size: 12px; cursor: pointer; transition: all .12s; white-space: nowrap;
}
.pg-btn:hover:not(:disabled) { border-color: var(--tss-primary); color: var(--tss-primary); }
.pg-btn.active { background: var(--tss-primary); border-color: var(--tss-primary); color: #fff; font-weight: 600; }
.pg-btn:disabled { opacity: .38; cursor: not-allowed; }
.pg-ellipsis { color: var(--tss-fg-dim); padding: 0 3px; font-size: 12px; }
.pager-jump { display: flex; align-items: center; gap: 5px; color: var(--tss-fg-dim); font-size: 12px; white-space: nowrap; }

/* ── 指纹库右键菜单（2026-10-24；样式口径同 VulnList 右键菜单） ── */
.finger-ctx-menu {
  position: fixed; z-index: 9999; min-width: 178px; padding: 4px 0;
  background: var(--tss-card); border: 1px solid var(--tss-border);
  border-radius: 8px; box-shadow: 0 8px 28px rgba(0, 0, 0, .16);
  animation: ctxFadeIn .12s ease;
}
@keyframes ctxFadeIn { from { opacity: 0; transform: translateY(-3px); } to { opacity: 1; transform: none; } }
.finger-ctx-item {
  display: flex; align-items: center; gap: 8px; padding: 7px 14px;
  font-size: 12.8px; color: var(--tss-fg); cursor: pointer; transition: background .12s, color .12s;
}
.finger-ctx-item:hover { background: var(--tss-hover); color: var(--tss-primary); }
.finger-ctx-danger { color: #c0392b; }
.finger-ctx-danger:hover { background: #fdeaea; color: #c0392b; }
.finger-ctx-divider { height: 1px; background: var(--tss-border); margin: 4px 0; }
.finger-ctx-submenu { position: relative; }
.finger-ctx-arrow { margin-left: auto; color: var(--tss-fg-dim); padding-left: 12px; }
.finger-ctx-submenu-panel {
  display: none; position: absolute; left: 100%; top: -5px; min-width: 152px;
  background: var(--tss-card); border: 1px solid var(--tss-border); border-radius: 8px;
  box-shadow: 0 8px 28px rgba(0, 0, 0, .16); padding: 4px 0;
}
.finger-ctx-submenu-panel.flip { left: auto; right: 100%; }
.finger-ctx-submenu:hover .finger-ctx-submenu-panel { display: block; }
.ctx-count {
  margin-left: auto; font-size: 11px; padding: 0 7px; border-radius: 9px;
  background: var(--tss-hover); color: var(--tss-fg-dim); font-weight: 600;
}
/* 菜单项禁用态（暂缓区为空时的撤销/确认导入） */
.finger-ctx-item.finger-ctx-disabled,
.finger-ctx-item.finger-ctx-disabled:hover {
  opacity: .4; cursor: not-allowed; background: transparent; color: var(--tss-fg-dim);
}
/* ── 导入暂缓区（2026-10-24） ── */
.staging-banner {
  display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
  padding: 9px 13px; border-radius: 7px; font-size: 13px;
  background: #fff7e6; border: 1px solid #f5d9a8; color: #8a5a10;
}
html[data-tss-base='dark'] .staging-banner {
  background: #2b2008; border-color: #5c440f; color: #f2c26b;
}
.staging-ico { flex: none; }
.staging-text { min-width: 0; }
.staging-body .staging-row {
  background: #fffaf0 !important; box-shadow: inset 3px 0 0 #f59e0b;
}
html[data-tss-base='dark'] .staging-body .staging-row {
  background: #241b06 !important;
}
.staging-badge {
  font-size: 11px; padding: 1px 8px; border-radius: 4px; margin-right: 7px;
  background: #f59e0b; color: #fff; font-weight: 600; flex: none;
}
.staging-more-cell { text-align: center; color: #8a5a10; font-size: 12.5px; padding: 6px !important; }
html[data-tss-base='dark'] .staging-more-cell { color: #f2c26b; }
/* ── 编辑页链路 ── */
.chain-hint { font-size: 12px; color: var(--tss-fg-dim); }
.chain-preview {
  font-size: 13px; color: var(--tss-primary); background: var(--tss-hover);
  padding: 7px 12px; border-radius: 6px; font-weight: 600;
}
.chain-editor { display: flex; flex-direction: column; gap: 6px; align-items: flex-start; }
.chain-row { display: flex; align-items: center; gap: 6px; }
.chain-arrow { color: var(--tss-fg-dim); }
.chain-input { width: 250px; }
.chain-name { font-size: 12px; color: var(--tss-fg-dim); min-width: 80px; }
.chain-empty { font-size: 12px; color: #b6bcc6; }
.adv-toggle { display: flex; align-items: center; gap: 6px; font-size: 13px; font-weight: 600; cursor: pointer; }
.finger-error { color: #a93226; font-size: 13px; }
.mono { font-family: Consolas, monospace; }
/* ── 开关（与任务设置同款） ── */
.modern-switch { position: relative; display: inline-block; width: 34px; height: 18px; }
.modern-switch input { opacity: 0; width: 0; height: 0; }
.modern-switch .switch-slider {
  position: absolute; cursor: pointer; inset: 0; border-radius: 18px; background: #c9ced8; transition: .2s;
}
.modern-switch .switch-slider::before {
  content: ''; position: absolute; height: 14px; width: 14px; left: 2px; top: 2px;
  border-radius: 50%; background: #fff; transition: .2s;
}
.modern-switch input:checked + .switch-slider { background: var(--tss-primary); }
.modern-switch input:checked + .switch-slider::before { transform: translateX(16px); }
</style>