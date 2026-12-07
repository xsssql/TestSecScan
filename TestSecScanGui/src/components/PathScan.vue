<template>
  <div class="directory-scanner" @click="hideContextMenu">
    <!-- 主导航标签页 -->
    <nav class="main-navigation">
      <div class="nav-tabs-wrapper">
        <button
            :class="['nav-tab', { active: activeTab === 'dictionary' }]"
            @click="activeTab = 'dictionary'"
        >
          <svg class="tab-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
          {{ $t('PathScan.Field.DirDictionary') }}
        </button>
        <button
            :class="['nav-tab', { active: activeTab === 'settings' }]"
            @click="activeTab = 'settings'"
        >
          <svg class="tab-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
          {{ $t('PathScan.Title') }}
        </button>
        <button
            :class="['nav-tab', { active: activeTab === 'template' }]"
            @click="activeTab = 'template'"
        >
          <svg class="tab-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
          {{ $t('PathScan.Section.TemplateConfig') }}
        </button>
      </div>
    </nav>

    <!-- 主要内容区域 -->
    <main class="main-content">
      <!-- 目录字典面板 -->
      <section v-if="activeTab === 'dictionary'" class="task-panel">

        <!-- 💡 新增：正在编辑模板的提示状态条 -->
        <div v-if="editingTemplate" class="editing-banner">
          <div class="editing-info">
            <span class="pulse-dot"></span>
            {{ $t('PathScan.Label.EditingTemplate') }}<strong>{{ editingTemplate.Name }}</strong>
            <span class="category-tag">{{ editingTemplate.Category }}</span>
          </div>
          <button class="btn-exit-edit" @click="exitEditingMode">{{ $t('PathScan.Action.ExitEditing') }}</button>
        </div>

        <!-- 搜索区域 -->
        <div class="search-section">
          <div class="search-bar">
            <!-- 💡 确保 v-model 绑定的初始值与 option 的 value 对应 -->
            <select v-model="searchFilter" class="search-select">
              <option value="All">{{ $t('common.all') }}</option>
              <option value="dir">{{ $t('PathScan.Field.Directory') }}</option>
              <option value="file">{{ $t('common.file') }}</option>
            </select>
            <input
                v-model="searchTerm"
                type="text"
                class="search-input"
                :placeholder="$t('PathScan.Ph.SearchContent')"
            />
            <button @click="searchDirectories" class="btn btn-primary">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
              {{ $t('common.search') }}
            </button>
            <button @click="refreshDirectories" class="btn btn-success">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
              {{ $t('common.refresh') }}
            </button>
          </div>
        </div>

        <!-- 数据表格区域 -->
        <div class="table-section">
          <!-- 💡 右键挂在容器上而不是 tbody 上：tbody 的盒高只等于行高之和，
               容器下方的空白不属于 tbody，挂 tbody 会让「导入本地字典」等菜单项
               在空白处右键点不出来 -->
          <!-- 高度改由 CSS `flex: 1` 决定（2026-09-20）：此前内联写死 400px 会覆盖 flex，
               窗口变高时容器不长、每页又只有 10 行 → 列表下半部分一片空白（用户实测反馈）。
               每页条数按这个容器的实测高度算（见 applyAutoDirPageSize）。 -->
          <div class="table-container" ref="dirTableBox"
               @contextmenu.prevent="showContextMenu($event, 'dictionary')">
            <table class="data-table">
              <thead class="table-header">
              <tr>
                <th class="checkbox-column">
                  <div class="checkbox-wrapper">
                    <input type="checkbox" :checked="isAllSelected" @change="toggleSelectAll" />
                    <span class="column-title">ID</span>
                  </div>
                </th>
                <th class="table-column"><span>{{ $t('PathScan.Field.Address') }}</span></th>
                <th class="table-column"><span>{{ $t('common.type') }}</span></th>
                <th class="table-column"><span>{{ $t('common.status') }}</span></th>
                <th class="table-column"><span>{{ $t('PathScan.Field.Source') }}</span></th>
              </tr>
              </thead>
              <tbody class="table-body">
              <tr
                  v-for="item in paginatedDirectories"
                  :key="item.Id"
                  :class="['table-row', { 'row-selected': selectedItems.has(item.Path) }]"
                  @click="toggleItemSelection(item.Path)"
                  style="cursor: pointer;"
              >
                <td class="checkbox-cell">
                  <input
                      type="checkbox"
                      :checked="selectedItems.has(item.Path)"
                      @change="toggleItemSelection(item.Path)"
                      @click.stop
                  />
                  <span class="row-number">{{ item.Id }}</span>
                </td>
                <td class="data-cell">{{ item.Path }}</td>
                <td class="data-cell">{{ item.DictType }}</td>
                <td class="data-cell">
                <span :class="['status-badge', selectedItems.has(item.Path) ? 'enable' : 'disable']">
                  {{ selectedItems.has(item.Path) ? 'Enable' : 'Disable' }}
                </span>
                </td>
                <!-- 来源胶囊：云端=已存在于云端字典商店（分享它属重复提交，会被自动去重）；
                     本地=仅本机有。判定由控制器按云端归档缓存回填（Cloud 字段）。 -->
                <td class="data-cell">
                  <span
                      :class="['source-badge', item.Cloud ? 'cloud' : 'local']"
                      :title="item.Cloud ? $t('PathScan.Dict.CloudTip') : $t('PathScan.Dict.LocalTip')"
                  >
                    {{ item.Cloud ? $t('PathScan.Dict.Cloud') : $t('PathScan.Dict.Local') }}
                  </span>
                </td>
              </tr>
              </tbody>
            </table>
          </div>

          <!-- 分页控件 -->
          <div class="pagination-section">
            <div class="pagination-info">
              <!--  这里的长度改用绑定的后端总记录数 serverTotalCount -->
              {{ $t('common.pageInfoRecords', { n: serverTotalCount, page: currentDirPage, total: totalDirPages }) }}
            </div>
            <div class="pagination-controls">
              <button @click="goToDirPage(1)" :disabled="currentDirPage === 1" class="btn btn-pagination">{{ $t('common.firstPage') }}</button>
              <button @click="prevDirPage" :disabled="currentDirPage === 1" class="btn btn-pagination">{{ $t('common.prevPage') }}</button>
              <span class="page-numbers">
                <button
                    v-for="page in visibleDirPages"
                    :key="page"
                    @click="goToDirPage(page)"
                    :class="['btn', 'btn-pagination', { active: page === currentDirPage }]"
                >
                  {{ page }}
                </button>
              </span>
              <button @click="nextDirPage" :disabled="currentDirPage === totalDirPages" class="btn btn-pagination">{{ $t('common.nextPage') }}</button>
              <button @click="goToDirPage(totalDirPages)" :disabled="currentDirPage === totalDirPages" class="btn btn-pagination">{{ $t('common.lastPage') }}</button>
              <!-- 条数选项 = 既有档位 ∪ 自适应算出的值（2026-09-20）：自适应值常是 23/37 这类
                   不在档位里的数，若没有对应 option，select 会显示成空白（值其实是对的） -->
              <select v-model.number="dirPageSize" @change="changeDirPageSize" class="page-size-select">
                <option v-for="n in dirPageSizeOptions" :key="n" :value="n">{{ pageSizeLabel(n) }}</option>
              </select>
            </div>
          </div>
        </div>
      </section>

      <!-- 目录扫描设置面板 -->
      <section v-if="activeTab === 'settings'" class="settings-panel">
        <div class="settings-card">
          <div class="card-header">
            <svg class="header-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
            <h3 class="card-title">{{ $t('PathScan.Section.Params') }} <span v-if="editingTemplate" style="color:#0056b3; font-size:11px;">{{ $t('PathScan.Label.LinkedEditing') }}</span></h3>
          </div>
          <div class="card-body">
            <div class="form-row">
              <div class="form-group-horizontal">
                <label class="form-label">{{ $t('PathScan.Field.ScanMode') }}</label>
                <select v-model="scanMode" class="form-select">
                  <option value="webRoot">{{ $t('PathScan.Field.WebRoot') }}</option>
                  <option value="recursive">{{ $t('PathScan.Field.Recursive') }}</option>
                </select>
              </div>
              <div class="form-group-horizontal">
                <label class="form-label">{{ $t('common.requestMethod') }}</label>
                <select v-model="requestMethod" class="form-select">
                  <option value="Head">Head</option>
                  <option value="GET">GET</option>
                  <option value="POST">POST</option>
                </select>
              </div>
              <div class="form-group-horizontal">
                <label class="form-label">{{ $t('PathScan.Field.Timeout') }}</label>
                <input v-model="timeout" type="number" class="form-input" min="1" max="60" />
              </div>
            </div>
          </div>
        </div>

        <div class="settings-card">
          <div class="card-header">
            <svg class="header-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>
            <h3 class="card-title">{{ $t('PathScan.Section.StatusCodes') }}</h3>
          </div>
          <div class="card-body">
            <div class="checkbox-grid">
              <label v-for="(checked, code) in statusCodes" :key="code" class="checkbox-item">
                <input type="checkbox" v-model="statusCodes[code]" />
                <span>{{ statusCodeLabels[code] || code }}</span>
              </label>
            </div>

            <div class="form-group-horizontal" style="margin-top: 12px; display: flex; align-items: center; gap: 8px;">
              <label class="form-label" style="white-space: nowrap; font-size: 12px; color: #666;">{{ $t('PathScan.Field.CustomStatusCodes') }}</label>
              <input
                  v-model="customStatusCodes"
                  type="text"
                  class="form-input"
                  :placeholder="$t('PathScan.Ph.StatusCodes')"
                  style="flex: 1; padding: 4px 8px; font-size: 12px;"
              />
            </div>
          </div>


        </div>

        <div class="settings-card">
          <div class="card-header">
            <svg class="header-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/></svg>
            <h3 class="card-title">{{ $t('PathScan.Section.Dictionary') }}</h3>
          </div>
          <div class="card-body">
            <div class="checkbox-grid">
              <label v-for="(checked, dict) in scanDictionary" :key="dict" class="checkbox-item">
                <input type="checkbox" v-model="scanDictionary[dict]" />
                <span>{{ scanDictLabels[dict] || dict }}</span>
              </label>
            </div>
          </div>
        </div>
      </section>

      <!-- 模板配置面板 -->
      <section v-if="activeTab === 'template'" class="task-panel">
        <div class="search-section">
          <div class="search-bar">
            <input v-model="templateSearch" type="text" class="search-input" :placeholder="$t('PathScan.Ph.SearchTemplate')" />
            <button @click="searchTemplates" class="btn btn-primary">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
              {{ $t('common.search') }}
            </button>
          </div>
        </div>

        <!-- 模板表格区域 -->
        <div class="table-section">
          <!-- 💡 同「目录字典」：空白区域右键也要出菜单（编辑/删除模板），故挂在容器上；
               行上的 .stop 保证右键落在行上时优先把该行对象传给菜单 -->
          <!-- 高度同样交给 CSS `flex: 1`（2026-09-20）：此前内联 400px 覆盖 flex，
               与目录字典一样会出现"窗口变高、列表下半部分空白" -->
          <div class="table-container" ref="tplTableBox"
               @contextmenu.prevent="showContextMenu($event, 'template')">
            <table class="data-table">
              <thead class="table-header">
              <tr>
                <th class="checkbox-column">
                  <div class="checkbox-wrapper">
                    <input type="checkbox" :checked="isAllTemplatesSelected" @change="toggleSelectAllTemplates" />
                    <span class="column-title">ID</span>
                  </div>
                </th>
                <th class="table-column"><span>{{ $t('common.templateName') }}</span></th>
                <th class="table-column"><span>{{ $t('PathScan.Field.Category') }}</span></th>
                <th class="table-column"><span>{{ $t('PathScan.Field.TemplateIde') }}</span></th>
                <th class="table-column"><span>{{ $t('PathScan.Field.PathCount') }}</span></th>
                <th class="table-column"><span>{{ $t('common.status') }}</span></th>
              </tr>
              </thead>
              <tbody class="table-body">
              <tr
                  v-for="template in paginatedTemplates"
                  :key="template.PathTplIde"
                  :class="['table-row', { 'row-selected': selectedTemplates.has(template.PathTplIde), 'is-editing': editingTemplate?.PathTplIde === template.PathTplIde }]"
                  @click="toggleTemplateSelection(template.PathTplIde)" @contextmenu.prevent.stop="showContextMenu($event, 'template', template)" style="cursor: pointer;">
              <td class="checkbox-cell">
                  <input
                      type="checkbox"
                      :checked="selectedTemplates.has(template.PathTplIde)"
                      @change="toggleTemplateSelection(template.PathTplIde)"
                      @click.stop
                  />
                  <span class="row-number">{{ template.Id }}</span>
                </td>
                <td class="data-cell">
                  <strong>{{ template.Name }}</strong>
                  <span v-if="editingTemplate?.PathTplIde === template.PathTplIde" class="edit-badge">{{ $t('VulnTpl.Status.Editing') }}</span>
                </td>
                <td class="data-cell">{{ template.Category }}</td>
                <td class="data-cell">{{ template.PathTplIde }}</td>
                <td class="data-cell">{{ template.PathCount }}</td>
                <td class="data-cell">
                    <span :class="['status-badge', template.Status.toLowerCase()]">
                      {{ template.Status }}
                    </span>
                </td>
              </tr>
              </tbody>
            </table>
          </div>

          <!-- 模板分页 -->
          <div class="pagination-section">
            <div class="pagination-info">
              {{ $t('common.pageInfoRecords', { n: filteredTemplates.length, page: currentTemplatePage, total: totalTemplatePages }) }}
            </div>
            <div class="pagination-controls">
              <button @click="goToTemplatePage(1)" :disabled="currentTemplatePage === 1" class="btn btn-pagination">{{ $t('common.firstPage') }}</button>
              <button @click="prevTemplatePage" :disabled="currentTemplatePage === 1" class="btn btn-pagination">{{ $t('common.prevPage') }}</button>
              <span class="page-numbers">
                <button
                    v-for="page in visibleTemplatePages"
                    :key="page"
                    @click="goToTemplatePage(page)"
                    :class="['btn', 'btn-pagination', { active: page === currentTemplatePage }]"
                >
                  {{ page }}
                </button>
              </span>
              <button @click="nextTemplatePage" :disabled="currentTemplatePage === totalTemplatePages" class="btn btn-pagination">{{ $t('common.nextPage') }}</button>
              <button @click="goToTemplatePage(totalTemplatePages)" :disabled="currentTemplatePage === totalTemplatePages" class="btn btn-pagination">{{ $t('common.lastPage') }}</button>
              <!-- 与目录字典同款：选项 = 档位 ∪ 自适应值（否则 select 会显示空白） -->
              <select v-model.number="templatePageSize" @change="changeTemplatePageSize" class="page-size-select">
                <option v-for="n in templatePageSizeOptions" :key="n" :value="n">{{ pageSizeLabel(n) }}</option>
              </select>
            </div>
          </div>
        </div>
      </section>
    </main>

    <!-- 自定义鼠标右键上下文菜单（动态渲染菜单项） -->
    <div
        v-if="contextMenu.visible"
        class="context-menu"
        :style="{ top: contextMenu.y + 'px', left: contextMenu.x + 'px' }"
        @click.stop
        v-ctx-fit
    >
      <!-- 目录字典右键项 -->
      <template v-if="contextMenu.targetType === 'dictionary'">
        <div class="context-menu-item" @click="handleContextMenuAction('toggleSelect')">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M9 11l3 3L22 4"/>
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11"/>
          </svg>

          {{ isAllSelected ? $t('PathScan.Action.DeselectPage') : $t('PathScan.Action.SelectPage') }}
        </div>
        <!--：导入字典菜单项 -->
        <div class="context-menu-item has-submenu">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-8l-4-4m0 0L8 8m4-4v12" />
          </svg>
          <span>{{ $t('PathScan.Action.ImportDictionary') }}</span>
          <!-- 右侧小箭头 -->
          <span class="submenu-arrow">▶</span>

          <!-- 💡 二级子菜单 -->
          <div class="submenu">
            <div class="context-menu-item" @click.stop="triggerImportFile('auto')">
              <svg class="menu-icon" viewBox="0 0 24 24">
                <path d="M12 2l3 7h7l-5.5 4 2 7L12 16l-6.5 4 2-7L2 9h7z"/>
              </svg>
              <span>{{ $t('PathScan.ScanMode.Smart') }}</span>
            </div>

            <div class="dropdown-divider"></div>

            <div class="context-menu-item" @click.stop="triggerImportFile('dir')">
              <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
                <path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"
                      stroke-width="1.8"
                      stroke-linecap="round"
                      stroke-linejoin="round"/>
              </svg>
              <span>{{ $t('PathScan.Label.DirectoryDir') }}</span>
            </div>

            <div class="context-menu-item" @click.stop="triggerImportFile('java')">
              <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
                <path d="M9 3v18M15 3v18M5 7h14M5 12h14M5 17h14"
                      stroke-width="1.6"
                      stroke-linecap="round"/>
              </svg>
              <span>Java (Web)</span>
            </div>

            <div class="context-menu-item" @click.stop="triggerImportFile('php')">
              <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
                <circle cx="12" cy="12" r="9" stroke-width="1.6"/>
                <path d="M9 10h2v4H9zM13 10h2v4h-2z"
                      stroke-width="1.6"/>
              </svg>
              <span>PHP</span>
            </div>

            <div class="context-menu-item" @click.stop="triggerImportFile('jsp')">
              <svg class="menu-icon" viewBox="0 0 24 24">
                <path d="M4 4h16v16H4zM8 8h8v8H8z"/>
              </svg>
              <span>JSP</span>
            </div>

            <div class="context-menu-item" @click.stop="triggerImportFile('aspx')">
              <svg class="menu-icon" viewBox="0 0 24 24">
                <path d="M12 2l10 6v8l-10 6L2 16V8z"/>
              </svg>
              <span>Aspx</span>
            </div>

            <div class="context-menu-item" @click.stop="triggerImportFile('other')">
              <svg class="menu-icon" viewBox="0 0 24 24">
                <path d="M4 4h16v16H4z"/>
              </svg>
              <span>{{ $t('GuiHtml.Tree.Other') }}</span>
            </div>
          </div>
        </div>

        <!-- 隐藏的文件输入框（全局共用这一个即可） -->
        <input
            type="file"
            ref="dictFileInput"
            style="display: none;"
            accept=".txt,.csv,.dict"
            @change="handleFileImport"
        />


        <div class="context-menu-item font-semibold" @click="handleContextMenuAction('addOrSaveTemplate')">
          <svg class="menu-icon"
               viewBox="0 0 24 24"
               fill="none"
               stroke="currentColor"
               stroke-width="2"
               stroke-linecap="round"
               stroke-linejoin="round">

            <circle cx="12" cy="12" r="10"></circle>
            <line x1="12" y1="8" x2="12" y2="16"></line>
            <line x1="8" y1="12" x2="16" y2="12"></line>

          </svg>
          {{ editingTemplate ? $t('PathScan.Action.SaveTemplateChanges') : $t('PathScan.Action.NewDictionaryTemplate') }}
        </div>
        <!--：分享到 TestSecVulnService（目录字典市场）二级菜单 -->
        <div class="context-menu-item has-submenu">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M4 12v7a2 2 0 002 2h12a2 2 0 002-2v-7"/>
            <path stroke-linecap="round" stroke-linejoin="round" d="M16 6l-4-4-4 4M12 2v13"/>
          </svg>
          <span>{{ $t('PathScan.Action.ShareToCloud') }}</span>
          <span class="submenu-arrow">▶</span>

          <div class="submenu">
            <div class="context-menu-item" :class="{ disabled: selectedItems.size === 0 }" @click.stop="shareDirDictToCloud(false)">
              <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M9 11l3 3L22 4"/>
                <path stroke-linecap="round" stroke-linejoin="round" d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11"/>
              </svg>
              <span>{{ $t('PathScan.Action.ShareSelectedN', { n: selectedItems.size }) }}</span>
            </div>

            <div class="dropdown-divider"></div>

            <div class="context-menu-item" @click.stop="shareDirDictToCloud(true)">
              <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M4 19a2 2 0 002 2h12a2 2 0 002-2V7a2 2 0 00-2-2h-6l-2-2H6a2 2 0 00-2 2z"/>
              </svg>
              <span>{{ $t('PathScan.Action.ShareAllDict') }}</span>
            </div>
          </div>
        </div>

        <!-- 一键拉取云端字典（2026-10-11 新增）：强制与云端比对并把云端归档合并进本机字典 -->
        <div class="context-menu-item" :class="{ disabled: cloudPullBusy }" @click="pullCloudDirDict">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1"/>
            <path stroke-linecap="round" stroke-linejoin="round" d="M8 12l4 4 4-4M12 16V4"/>
          </svg>
          <span>{{ $t('PathScan.Action.PullCloudDict') }}</span>
        </div>

        <!-- ：一键清空所有选中项 -->
        <div class="context-menu-item" @click="handleContextMenuAction('clearAllSelected')">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
          </svg>
          {{ $t('common.clearAllSelectedN', { n: selectedItems.size }) }}
        </div>

        <div class="context-menu-item danger" @click="handleContextMenuAction('deleteSelected')">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
            <polyline stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                      points="3 6 5 6 21 6"/>
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M19 6l-1 14H6L5 6m3 0V4a1 1 0 011-1h6a1 1 0 011 1v2"/>
            <line x1="10" y1="11" x2="10" y2="17" stroke-width="2"/>
            <line x1="14" y1="11" x2="14" y2="17" stroke-width="2"/>
          </svg>

          {{ editingTemplate
            ? $t('common.deleteSelectedFromTemplateN', { n: selectedItems.size })
            : $t('common.deleteAllRelatedSelectedN', { n: selectedItems.size })
          }}

        </div>


      </template>

      <!-- 模板配置页面右键项 -->
      <template v-if="contextMenu.targetType === 'template'">
        <div class="context-menu-item primary" @click="handleContextMenuAction('editTemplate')">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 20h9"/>
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4 12.5-12.5z"/>
          </svg>

          {{ $t('common.editSelectedTemplate') }}
        </div>
        <div class="context-menu-item danger" @click="handleContextMenuAction('deleteTemplates')">
          <svg class="menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor">
            <polyline stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                      points="3 6 5 6 21 6"/>
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M19 6l-1 14H6L5 6m3 0V4a1 1 0 011-1h6a1 1 0 011 1v2"/>
            <line x1="10" y1="11" x2="10" y2="17" stroke-width="2"/>
            <line x1="14" y1="11" x2="14" y2="17" stroke-width="2"/>
          </svg>
          {{ $t('common.deleteSelectedTemplatesN', { n: selectedTemplates.size }) }}
        </div>
      </template>
    </div>

    <!-- 新增/编辑模板模态框弹窗 -->
    <div v-if="modal.visible" class="modal-backdrop" @click="closeModal">
      <div class="modal-content" @click.stop>
        <div class="modal-header">
          <h4 class="modal-title">{{ $t('PathScan.Action.NewDictionaryTemplate') }}</h4>
          <button class="modal-close-btn" @click="closeModal">&times;</button>
        </div>
        <div class="modal-body">
          <div class="modal-form-group">
            <label class="modal-label">{{ $t('common.templateName') }}</label>
            <input v-model="modal.Name" type="text" class="form-input modal-input" :placeholder="$t('PathScan.Ph.TemplateName')" />
          </div>
          <div class="modal-form-group">
            <label class="modal-label">{{ $t('PathScan.Field.TemplateCategory') }}</label>
            <select v-model="modal.Category" class="form-select modal-input">
              <option value="Web">Web</option>
              <option value="API">API</option>
              <option value="Admin">Admin</option>
            </select>
          </div>
          <div class="modal-info-box">
            <strong>{{ $t('PathScan.Label.PacketPreview') }}</strong>
            <div>{{ $t('common.checkedPathsN', { n: selectedItems.size || 0 }) }}</div>
            <div>{{ $t('common.keptStatusCodes') }}{{ modal.payload?.statusCodes?.join(', ') || $t('common.none') }}</div>
            <div>{{ $t('common.checkedScanDicts') }}{{ modal.payload?.scanDictionary?.join(', ') || $t('common.none') }}</div>
          </div>
        </div>
        <div class="modal-footer">
          <button class="btn" @click="closeModal">{{ $t('common.cancel') }}</button>
          <button class="btn btn-primary" @click="submitTemplate">{{ $t('PathScan.Action.ConfirmSave') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import tcpBus from "@/components/js/utils/tcpBus";
import { eventBus } from '@/components/js/utils/eventBus'
import { $alert } from '@/components/js/utils/alert';
import {safeParseMessage} from "@/components/js/tools";
// 目录字典「每页条数」按可用高度自适应（2026-09-20）：纯函数 + 与 CSS 镜像的行高常量，
// 见 utils/pathScanPaging.ts 顶部注释（用户诉求：高窗口下只有 10 行、下面全空）。
import {
  DIR_PAGE_SIZE_BASE,
  mergePageSizeOptions,
  rowsPerPageForHeight,
} from '@/components/js/utils/pathScanPaging'

// 1. 规范化配置大对象接口（使用英文标识符，Paths内仅保留指定3个字段）

const { t } = useI18n()
interface BackendPathItem {
  Selected: boolean;
  Path: string;
  DictType: string;
}

interface TemplateConfigData {
  ScanMode: string;       // 存英文标识符，例如 'webRoot' | 'recursive' | 'current' | 'deep'
  RequestMethod: string;  // 'Head' | 'GET' | 'POST'
  Timeout: number;
  StatusCodes: string[];  // 存英文/数字标识符，例如 ['200', '403']
  ScanDictionary: string[]; // 存英文标识符，例如 ['dir', 'php']
  Paths: BackendPathItem[]; // 后端精简格式
}

interface PathScanTemplateItem {
  Id: number;
  PathTplIde: string;
  Selected: boolean;
  Name: string;
  Category: string;
  PathCount: number;
  Status: string;
  ConfigPathData: TemplateConfigData;
}

let unsubscribeTcp: any = null;
// 引用文件输入框 DOM
const dictFileInput = ref<HTMLInputElement | null>(null)
//记录当前用户选择的导入模式 ('auto' | 'dir' | 'java' | 'php' | ...)
const importTargetType = ref<string>('auto')

//标记用户是否在前端进行过勾选、取消或导入等交互操作
const hasUserInteracted = ref<boolean>(false)

/**
 * 触发点击隐藏的文件上传框
 * @param mode 用户在二级菜单中点击的类型
 */
const triggerImportFile = (mode: string) => {
  importTargetType.value = mode // 记录导入模式
  hideContextMenu()             // 关闭右键主菜单
  dictFileInput.value?.click()   // 呼出系统文件选择框
}

// ==========================================
// 多语言前端显示文本映射字典（不影响后端核心值）
// ==========================================
const scanModeLabels = computed<Record<string, string>>(() => ({
  'webRoot': t('PathScan.Field.WebRoot'),
  'recursive': t('PathScan.Field.Recursive'),
  'current': t('PathScan.ScanMode.CurrentDirOnly'),
  'deep': t('PathScan.ScanMode.Deep')
}))
const statusCodeLabels = computed<Record<string, string>>(() => ({
  '200': t('PathScan.Preset.Keep200'), '403': t('PathScan.Preset.Keep403'), '30x': t('PathScan.Preset.Keep301302'), '50x': '500, 501'
}))

const scanDictLabels = computed<Record<string, string>>(() => ({
  'dir': t('PathScan.Label.DirectoryR'),
  'java': 'Java/Web[0]',
  'other': t('PathScan.Label.Other0'),
  'php': 'PHP[0]',
  'jsp': 'JSP[0]',
  'aspx': 'Aspx/asp[0]'
}))
// 核心状态
const activeTab = ref<string>('dictionary')
const searchTerm = ref<string>('')
const searchFilter = ref<string>('All')
const selectedItems = ref<Set<string>>(new Set<string>())

// 多语言改造：内部响应式变量默认值改用英文 key
// 2026-10-20：目录扫描默认模式改为「网站根目录」（用户需求；内置模板同口径）。
// 用户仍可在下拉框切到「递归子目录」，切换后会随模板保存。
const scanMode = ref<string>('webRoot')
const requestMethod = ref<string>('Head')
const timeout = ref<number>(3)

// 💡 正在联动编辑的模板载荷 (若为 null 则代表处于默认基础字典模式)
const editingTemplate = ref<any>(null)

// 基础默认目录数据库备份（用于退出编辑模式时恢复原始数据）
const defaultDirectoriesBackup = [
  { Id: 1, Path: '/%EF', DictType: 'dir', Status: 'Enable' },
  { Id: 2, Path: '/ADMIN', DictType: 'dir', Status: 'Enable' },
  { Id: 3, Path: '/Admin', DictType: 'dir', Status: 'Enable' },
  { Id: 4, Path: '/admin', DictType: 'dir', Status: 'Enable' },
  { Id: 5, Path: '/admin%00/', DictType: 'dir', Status: 'Enable' },
  { Id: 6, Path: '/Admin/', DictType: 'dir', Status: 'Enable' },
  { Id: 7, Path: '/admin/', DictType: 'dir', Status: 'Disable' },
  { Id: 8, Path: '/backup', DictType: 'dir', Status: 'Enable' },
  { Id: 9, Path: '/config', DictType: 'dir', Status: 'Enable' },
  { Id: 10, Path: '/data', DictType: 'dir', Status: 'Enable' }
]

// 基础容器： directories 只用来存放【当前页】后端吐回来的这 10/20 条数据
const directories = ref<Array<any>>([])
const serverTotalCount = ref<number>(0)  // 对应后端的 Total
const serverTotalPages = ref<number>(1)  // 对应后端的 TotalPage

// 分页相关 - 目录
const currentDirPage = ref<number>(1)
// 每页条数初值 10 = 自适应下限（见 utils/pathScanPaging.ts）；挂载后由容器实测高度改写。
// 之所以先给 10 而不是等测量：首帧 clientHeight 可能是 0（组件在隐藏页签里），
// 此时 rowsPerPageForHeight 也回落 10，两处口径一致，不会出现"首屏条数忽大忽小"。
const dirPageSize = ref<number>(10)
// 目录表格容器（测量可用高度用）
const dirTableBox = ref<HTMLElement | null>(null)
// 是否仍处于"自适应"模式：用户一旦手动选过条数就置 false，此后不再被窗口变化覆盖
// （显式选择优先于自动推算——否则用户选了 20 条，拖一下窗口就被改回去，像"设置不生效"）
const dirPageSizeAuto = ref<boolean>(true)
// 自适应重算的防抖时长（ms）：拖拽窗口会连续触发 ResizeObserver，每次都请求后端会刷屏
const DIR_AUTO_DEBOUNCE_MS = 250
// 是否已按**真实高度**算过一次（见 scheduleAutoDirPageSize）：首次立即应用、之后防抖
let dirSizeMeasured = false
let dirBoxObserver: ResizeObserver | null = null
let dirAutoTimer: ReturnType<typeof setTimeout> | null = null

// 模板相关
const templateSearch = ref<string>('')
const selectedTemplates = ref<Set<string>>(new Set())

// 分页相关 - 模板
const currentTemplatePage = ref<number>(1)
// 每页条数初值 10 = 自适应下限（与目录字典同口径，见 utils/pathScanPaging.ts）
const templatePageSize = ref<number>(10)
// 模板表格容器 + 自适应状态（2026-09-20：与目录字典同款"按可用高度自适应"）
const tplTableBox = ref<HTMLElement | null>(null)
const templatePageSizeAuto = ref<boolean>(true)
let tplBoxObserver: ResizeObserver | null = null
let tplAutoTimer: ReturnType<typeof setTimeout> | null = null
let tplSizeMeasured = false

// 多语言改造：多选框状态的 key 统一替换为英文
const statusCodes = ref<Record<string, boolean>>({
  '200': true, '403': true, '30x': false, '50x': false
})
// 存储用户输入的自定义状态码字符串
const customStatusCodes = ref<string>('')

const scanDictionary = ref<Record<string, boolean>>({
  'dir': true,  'java': true,'other': true, 'php': true, 'jsp': false, 'aspx': true
})

/**
 *自动识别路径类型
 */
const autoIdentifyDictType = (path: string): string => {
  const cleanPath = path.trim().toLowerCase()

  // 1. 优先根据明确的文件后缀识别
  if (cleanPath.endsWith('.php')) return 'php'
  if (cleanPath.endsWith('.jsp') || cleanPath.endsWith('.jspx') || cleanPath.endsWith('.do')) return 'jsp'
  if (cleanPath.endsWith('.aspx') || cleanPath.endsWith('.asp') || cleanPath.endsWith('.ashx')) return 'aspx'

  // 2. 识别新加入的 Java 类型特有的特征
  if (
      cleanPath.endsWith('.class') ||
      cleanPath.endsWith('.jar') ||
      cleanPath.includes('web-inf/') ||
      cleanPath.includes('meta-inf/')
  ) {
    return 'java'
  }

  // 3. 如果是以斜杠结尾，或者完全没有文件后缀(不包含.)，识别为目录 dir
  if (cleanPath.endsWith('/') || !cleanPath.includes('.')) {
    return 'dir'
  }

  // 4. 其他情况归为 other
  return 'other'
}


/**
 * 处理文件读取与洗牌导入
 */
const handleFileImport = (event: Event) => {
  const target = event.target as HTMLInputElement
  if (!target.files || target.files.length === 0) return

  const file = target.files[0]
  const reader = new FileReader()

  reader.onload = async (e) => {
    const text = e.target?.result as string
    if (!text) return

    // 按行切分并清洗
    const lines = text.split(/\r?\n/)
        .map(line => line.trim())
        .filter(line => line.length > 0 && !line.startsWith('#') && !line.startsWith('//'))

    if (lines.length === 0) {
      $alert.warning('info', t('PathScan.Alert.NoValidPaths'),5000)
      return
    }

    let currentMaxId = directories.value.length > 0 ? Math.max(...directories.value.map(d => d.Id)) : 0

    const importedItems = lines.map((line) => {
      currentMaxId++
      const formattedPath = line.startsWith('/') ? line : '/' + line

      // 💡 关键改动：如果模式是 'auto' 则走智能识别，否则直接使用用户强制指定的类型
      const finalType = importTargetType.value === 'auto'
          ? autoIdentifyDictType(formattedPath)
          : importTargetType.value

      return {
        Id: currentMaxId,
        Path: formattedPath,
        DictType: finalType,
        Status: 'Enable' // 导入默认联动启用状态
      }
    })

    // 压入表格队列
    directories.value = [...directories.value, ...importedItems]

    // 同步勾选状态
    importedItems.forEach(item => {
      selectedItems.value.add(item.Path) //  存入唯一的路径字符串
    })


    //在这里把刚才导入的数据同步发给 Go 后端持久化
    await SaveImportedDirectoriesToBackend(importedItems)

    // 清空 input 状态
    target.value = ''

    const modeName = importTargetType.value === 'auto' ? t('PathScan.ScanMode.Smart') : `强制指定[${importTargetType.value}]`
    $alert.success('success', `以 [${modeName}] 模式成功导入 ${importedItems.length} 条路径。`,5000)
  }

  reader.readAsText(file, 'utf-8')
}

/**
 * 向后端同步导入的字典路径
 */
async function SaveImportedDirectoriesToBackend(newItems: any[]) {
  // 1. 将数据洗牌成后端需要的大写精简 3 字段格式
  // 因为导入的数据默认都是要启用的，所以 Selected 直接传 true
  const cleanedPaths = newItems.map(p => ({
    "Selected": true,
    "Path": p.Path,
    "DictType": p.DictType
  }))

  const result = {
    CommandA: "SaveImportedDirectoryDict", // 假设你和后端约定的指令名为这个
    Data: {
      Paths: cleanedPaths,
      // 如果当前正处于特定模板的编辑状态，需要把模板标识符也带上，告诉后端追加到哪里
      PathTplIde: editingTemplate.value ? editingTemplate.value.PathTplIde : ""
    }
  }

  console.log("正在向后端发送批量导入的字典数据:", result)

  // 发送给 Go 后端
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 上下文菜单状态
const contextMenu = ref<{ visible: boolean; x: number; y: number; targetType: 'dictionary' | 'template' | null }>({
  visible: false, x: 0, y: 0, targetType: null
})

//专门用来记录鼠标当前右键点击的那一行具体数据对象
const contextMenuTarget = ref<any>(null)

// 模态框状态：增加 isEdit 标识用来区分是新建还是修改
const modal = ref<{ visible: boolean; isEdit: boolean; Name: string; Category: string; payload: any }>({
  visible: false, isEdit: false, Name: '', Category: 'Web', payload: null
})

// 默认初始化的模拟模板数据（结构对齐后端大写规范与英文 Key）
// 严格对齐 Go 结构体命名
const templates = ref<Array<any>>([])

// 彻底重构计算属性（让前端原有的数据表格和分页 UI 丝滑对接后端）
// 因为后端已经分好页、过滤好了，所以“过滤后的列表”和“当前页展示的列表”直接等同于 directories
const filteredDirectories = computed(() => directories.value)
const paginatedDirectories = computed(() => directories.value)

const filteredTemplates = computed(() => {
  let result = templates.value

  if (templateSearch.value) {
    const searchLower = templateSearch.value.toLowerCase()
    result = result.filter(t => (t.Name || '').toLowerCase().includes(searchLower))
  }
  return result
})

// 总页数直接读取后端返回的值
const totalDirPages = computed(() => serverTotalPages.value)

const visibleDirPages = computed<number[]>(() => {
  const total = totalDirPages.value, current = currentDirPage.value, visible: number[] = []
  if (total <= 5) { for (let i = 1; i <= total; i++) visible.push(i) }
  else {
    if (current <= 3) { for (let i = 1; i <= 4; i++) visible.push(i) }
    else if (current >= total - 2) { for (let i = total - 3; i <= total; i++) visible.push(i) }
    else { for (let i = current - 1; i <= current + 1; i++) visible.push(i) }
  }
  return visible
})

const totalTemplatePages = computed(() => Math.ceil(filteredTemplates.value.length / templatePageSize.value) || 1)
const paginatedTemplates = computed(() => {
  const start = (currentTemplatePage.value - 1) * templatePageSize.value
  return filteredTemplates.value.slice(start, start + templatePageSize.value)
})
const visibleTemplatePages = computed<number[]>(() => {
  const total = totalTemplatePages.value, current = currentTemplatePage.value, visible: number[] = []
  if (total <= 5) { for (let i = 1; i <= total; i++) visible.push(i) }
  else {
    if (current <= 3) { for (let i = 1; i <= 4; i++) visible.push(i) }
    else if (current >= total - 2) { for (let i = total - 3; i <= total; i++) visible.push(i) }
    else { for (let i = current - 1; i <= current + 1; i++) visible.push(i) }
  }
  return visible
})

//  修改全选状态（由于前端只有当前页数据，只全选当前页）
const isAllSelected = computed(() =>
    paginatedDirectories.value.length > 0 &&
    paginatedDirectories.value.every(item => selectedItems.value.has(item.Path))
)

const isAllTemplatesSelected = computed(() => paginatedTemplates.value.length > 0 && paginatedTemplates.value.every(t => selectedTemplates.value.has(t.PathTplIde)))

// 修改前端的分页跳转控制函数（全部改为向后端发送请求拉取新数据）
const goToDirPage = (page: number) => {
  if (page >= 1 && page <= serverTotalPages.value) {
    SearchLoadDirectoryList(page) //  每次翻页，直接带上目标页码请求后端
  }
}

const prevDirPage = () => { if (currentDirPage.value > 1) SearchLoadDirectoryList(currentDirPage.value - 1) }
const nextDirPage = () => { if (currentDirPage.value < serverTotalPages.value) SearchLoadDirectoryList(currentDirPage.value + 1) }

// 每页条数改变时，强制切回第 1 页并重新请求后端
const changeDirPageSize = () => {
  // 用户显式选过档位 → 退出自适应（此后窗口变化不再改它），见 dirPageSizeAuto 注释
  dirPageSizeAuto.value = false
  SearchLoadDirectoryList(1)
}

// ── 目录字典「每页条数」按可用高度自适应（2026-09-20，用户诉求） ──────────────
// 用户反馈："默认只显示 10 条，窗口高时列表下半部分全是空的；窗口矮时 10 条差不多。"
// 现按容器实测高度算条数（纯函数 rowsPerPageForHeight，行高常量与 CSS 镜像）。

/** 条数下拉选项 = 既有档位 ∪ 当前值（自适应值常不在档位里，否则 select 显示空白） */
const dirPageSizeOptions = computed(() => mergePageSizeOptions(DIR_PAGE_SIZE_BASE, dirPageSize.value))
/** 模板列表同款选项（2026-09-20：模板页签也改成按高度自适应） */
const templatePageSizeOptions = computed(() => mergePageSizeOptions(DIR_PAGE_SIZE_BASE, templatePageSize.value))

/** 档位 → 语言键：既有档位各有专键（"10条/页"），自适应算出的值用「数字 + 单位」拼 */
const PAGE_SIZE_KEYS: Record<number, string> = {
  2: 'PathScan.Page.2', 10: 'PathScan.Page.10', 20: 'PathScan.Page.20',
  50: 'PathScan.Page.50', 100: 'PathScan.Page.100',
}
function pageSizeLabel(n: number): string {
  const key = PAGE_SIZE_KEYS[n]
  return key ? t(key) : `${n}${t('PathScan.Page.Unit')}`
}

/** 按当前可用高度算出的每页条数 */
function autoDirPageSize(): number {
  return rowsPerPageForHeight(dirTableBox.value?.clientHeight || 0)
}

/**
 * 应用自适应条数。仅在**算出的值真的变了**时才改并重新请求：
 * 容器高度每变 1px 都重算会白刷后端，而 floor 除法保证只有跨过一行才会变。
 * 条数变了 → 回第 1 页（与手动改档位同口径，页码位置在条数变化后本就失效）。
 */
function applyAutoDirPageSize(): void {
  if (!dirPageSizeAuto.value) return
  const h = dirTableBox.value?.clientHeight || 0
  // 容器不可见时 clientHeight 为 0（外层面板是 v-show，切到别的功能页即隐藏）：
  // 此时**不能**按"测不到就回落下限"去改条数——那会让用户切走页签时
  // 悄悄把 23 条改成 10 条，还多发一次请求。高度不可用就什么都不做。
  if (h <= 0) return
  const want = rowsPerPageForHeight(h)
  if (want === dirPageSize.value) return
  dirPageSize.value = want
  SearchLoadDirectoryList(1)
}

/**
 * 触发一次重算：**首次拿到真实高度**（打开本功能页 / 首帧布局完成）时立即执行，
 * 之后才走防抖。理由：外层面板用 v-show 挂载，组件初始化时容器是隐藏的（高度 0），
 * 真正的条数要等用户打开页面才知道；若首次也走 250ms 防抖，用户会先看到 10 行、
 * 随后才跳成按高度算出的条数（观感像"卡了一下"）。
 */
function scheduleAutoDirPageSize(): void {
  if (!dirSizeMeasured && (dirTableBox.value?.clientHeight || 0) > 0) {
    dirSizeMeasured = true
    applyAutoDirPageSize()
    return
  }
  if (dirAutoTimer !== null) clearTimeout(dirAutoTimer)
  dirAutoTimer = setTimeout(() => {
    dirAutoTimer = null
    applyAutoDirPageSize()
  }, DIR_AUTO_DEBOUNCE_MS)
}

// 容器是 v-if 的（切到本组件的其它页签会销毁重建），故跟随 ref 变化重新挂观察器：
// 只挂一次的话，切走再切回就再也收不到尺寸变化（自动适应静默失效）。
watch(dirTableBox, (el) => {
  dirBoxObserver?.disconnect()
  dirBoxObserver = null
  // 新元素 = 重新开始量：让它的首次测量走"立即应用"路径
  dirSizeMeasured = false
  if (!el || typeof ResizeObserver === 'undefined') return
  dirBoxObserver = new ResizeObserver(scheduleAutoDirPageSize)
  dirBoxObserver.observe(el)
  // 新元素的首帧高度可能与上次不同（横幅/搜索栏显隐），先校正一次
  scheduleAutoDirPageSize()
})


const goToTemplatePage = (page: number) => { if (page >= 1 && page <= totalTemplatePages.value) currentTemplatePage.value = page }
const prevTemplatePage = () => { if (currentTemplatePage.value > 1) currentTemplatePage.value-- }
const nextTemplatePage = () => { if (currentTemplatePage.value < totalTemplatePages.value) currentTemplatePage.value++ }
const changeTemplatePageSize = () => {
  // 用户显式选过档位 → 退出自适应（与目录字典同口径：显式选择优先）
  templatePageSizeAuto.value = false
  currentTemplatePage.value = 1
}

// ── 模板列表「每页条数」按可用高度自适应（2026-09-20，与目录字典同款） ──────────
// 与目录字典的差别：模板列表是**客户端分页**（数据一次加载完，`paginatedTemplates` 本地切片），
// 故改条数**不需要重新请求后端**——只要重新切片即可。这也是两者各写一小段而不是强行合并的原因
// （合并会把"要不要重新取数"这个关键差异藏进回调里）。
function applyAutoTemplatePageSize(): void {
  if (!templatePageSizeAuto.value) return
  const h = tplTableBox.value?.clientHeight || 0
  if (h <= 0) return // 容器不可见（外层面板被 v-show 隐藏）：保持当前条数，别改成下限
  const want = rowsPerPageForHeight(h)
  if (want === templatePageSize.value) return
  templatePageSize.value = want
  // 条数变了 → 页码位置失效，回第 1 页（本地切片，无请求）
  currentTemplatePage.value = 1
}

function scheduleAutoTemplatePageSize(): void {
  // 首次拿到真实高度立即生效（打开本功能页时不先显示 10 行再跳变），之后走防抖
  if (!tplSizeMeasured && (tplTableBox.value?.clientHeight || 0) > 0) {
    tplSizeMeasured = true
    applyAutoTemplatePageSize()
    return
  }
  if (tplAutoTimer !== null) clearTimeout(tplAutoTimer)
  tplAutoTimer = setTimeout(() => {
    tplAutoTimer = null
    applyAutoTemplatePageSize()
  }, DIR_AUTO_DEBOUNCE_MS)
}

// 容器是 v-if 的（切页签会销毁重建）→ 跟随 ref 重新挂观察器
watch(tplTableBox, (el) => {
  tplBoxObserver?.disconnect()
  tplBoxObserver = null
  tplSizeMeasured = false
  if (!el || typeof ResizeObserver === 'undefined') return
  tplBoxObserver = new ResizeObserver(scheduleAutoTemplatePageSize)
  tplBoxObserver.observe(el)
  scheduleAutoTemplatePageSize()
})

const toggleItemSelection = (path: string) => {
  hasUserInteracted.value = true // 👈 记录交互
  const newSel = new Set(selectedItems.value)
  if (newSel.has(path)) newSel.delete(path); else newSel.add(path)
  selectedItems.value = newSel
}
const toggleTemplateSelection = (PathTplIde: string) => {
  const newSel = new Set<string>(selectedTemplates.value)
  if (newSel.has(PathTplIde)) {
    newSel.delete(PathTplIde)
  } else {
    newSel.add(PathTplIde)
  }
  selectedTemplates.value = newSel
}

const toggleSelectAll = () => {
  hasUserInteracted.value = true // 👈 记录交互
  const newSel = new Set(selectedItems.value)
  if (isAllSelected.value) { paginatedDirectories.value.forEach(item => newSel.delete(item.Path)) }
  else { paginatedDirectories.value.forEach(item => newSel.add(item.Path)) }
  selectedItems.value = newSel
}
//模板全选/取消全选修改
const toggleSelectAllTemplates = () => {
  // 确保这里的 Set 类型也是 string
  const newSel = new Set<string>(selectedTemplates.value)
  if (isAllTemplatesSelected.value) {
    paginatedTemplates.value.forEach(t => newSel.delete(t.PathTplIde))
  } else {
    paginatedTemplates.value.forEach(t => newSel.add(t.PathTplIde))
  }
  selectedTemplates.value = newSel
}


//搜索路径扫描模版
const searchTemplates = () => {
  currentTemplatePage.value = 1
  LoadPathScanTemplateList(templateSearch.value)
}


const showContextMenu = (event: MouseEvent, targetType: 'dictionary' | 'template', rowItem: any = null) => {
  contextMenu.value = { visible: true, x: event.clientX, y: event.clientY, targetType }
  contextMenuTarget.value = rowItem  //  记录当前右键点击的行数据快照
}

const hideContextMenu = () => {
  contextMenu.value.visible = false
  contextMenuTarget.value = null // 💡 关闭时清空
}

// 右键落在表格空白处时没有行对象，只能靠勾选状态推断用户在说哪个模板；
// 恰好勾选 1 个才认为意图明确（0 个或勾了多个都返回 null，交给调用方提示用户）
const resolveSoleSelectedTemplate = () => {
  if (selectedTemplates.value.size !== 1) return null
  const [ide] = Array.from(selectedTemplates.value)
  return templates.value.find((t: any) => t.PathTplIde === ide) || null
}

// ===== 分享目录字典到 TestSecVulnService（目录字典市场）=====
// 说明：控制器侧会先与云端已归档字典本地去重（重复的自动过滤），云端提交接口再做一次权威去重。
// 登录态由控制器持有（GUI 只发 TCP）；激活码无效/过期时回包 needLogin，登录后自动重试本次分享。
const pendingDirDictShare = ref<{ paths: string[]; all: boolean } | null>(null)

function doShareDirDict(paths: string[], all: boolean): void {
  const payload = { CommandA: 'ShareDirDictToCloud', Data: { Paths: paths, All: all } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

function shareDirDictToCloud(all: boolean): void {
  hideContextMenu()
  const paths = all ? [] : Array.from(selectedItems.value)
  if (!all && paths.length === 0) {
    $alert.warning(t('PathScan.Action.ShareToCloud'), t('PathScan.Alert.SelectDictToShare'))
    return
  }
  pendingDirDictShare.value = { paths, all }
  doShareDirDict(paths, all)
  $alert.info(t('PathScan.Action.ShareToCloud'), t('PathScan.Alert.DictSubmitting'), 3000)
}

// ===== 一键拉取云端字典（2026-10-11 新增）=====
// 用户诉求（原文）："鼠标右键需要增加一个 一键拉取云端字典 的功能"。
// 与控制器后台的定时同步（每 30 分钟比对一次、**版本哈希没变就不下载**）不同，
// 本操作走 `PullCloudDirDict` **强制**重新下载云端归档并合并进「内置全量目录扫描模版」，
// 新增条目会一并下发给全部扫描节点；完成后刷新当前列表（条目与「云端」标记都会变）。
const cloudPullBusy = ref(false)

function pullCloudDirDict(): void {
  hideContextMenu()
  if (cloudPullBusy.value) return // 在途标记：连点会重复触发一次全量下载
  cloudPullBusy.value = true
  const payload = { CommandA: 'PullCloudDirDict', Data: {} }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
  $alert.info(t('PathScan.Action.PullCloudDict'), t('PathScan.Alert.PullDictRunning'), 4000)
}

const exitEditingMode = () => {
  editingTemplate.value = null
  directories.value = [...defaultDirectoriesBackup]
  selectedItems.value.clear()
  hasUserInteracted.value = false // 重置为初始状态，重新信任后端
// 恢复默认基础备份数据的勾选
  defaultDirectoriesBackup.forEach(item => {
    if (item.Status === 'Enable') {
      selectedItems.value.add(item.Path) // 💡 确保这里也是存入 item.Path
    }
  })

  currentDirPage.value = 1
  customStatusCodes.value = ''
  SearchLoadDirectoryList(1)
}

// 统一调度右键指令
const handleContextMenuAction = (action: string) => {
  const type = contextMenu.value.targetType
  // 先把当前的右键目标保存到一个局部变量里，防止被 hideContextMenu 清空
  const currentTarget = contextMenuTarget.value

  if (type === 'dictionary') {
    if (action === 'toggleSelect') toggleSelectAll()
    else if (action === 'addOrSaveTemplate') {
      if (editingTemplate.value) {
        // 处于编辑模式下时，不再静默覆盖，而是呼出模态框让用户修改名称、分类等
        openEditIntegrationModal()
      } else {
        openIntegrationModal()
      }
    } else if (action === 'deleteSelected') {
      if (!selectedItems.value.size) return;
      //  提取所有被勾选、准备删除的字典路径 ID 数组（或者是具体的路径，根据你们 Set 存的内容决定）
      const pathsToDelete = Array.from(selectedItems.value)

      //调用发送指令函数，通知 Go 后端物理删除
      DelDictionaryPaths(pathsToDelete)

      directories.value = directories.value.filter(item => !selectedItems.value.has(item.Id))
      selectedItems.value.clear()

    } else if (action === 'clearAllSelected') {//处理一键清空所有跨页选中的逻辑
      if (selectedItems.value.size === 0) return

      // 1. 直接清空全局 Set 记忆库
      selectedItems.value.clear()

      // 2. 关键：将交互标识设为 true。
      // 这样告诉前端：“用户刚刚主动把所有勾选清空了”。
      // 哪怕此时翻页，表格也会严格遵循本地“全空”的状态，绝对不会再被后端包里的 true 绑架重新亮起。
      hasUserInteracted.value = true

      console.log("已成功清空本地存储的所有跨页选中字典路径。")
    }
  }

  else if (type === 'template') {
    if (action === 'editTemplate') {
      // 右键落在行上时用该行对象；落在表格空白处（容器级右键）时回退到唯一勾选的模板
      const targetTpl = currentTarget || resolveSoleSelectedTemplate()
      if (!targetTpl) {
        $alert.warning("edit Template",t('PathScan.Alert.NoContextTemplate'),3000)
        return
      }
      if (targetTpl) {
        enterTemplateEditingMode(targetTpl)
      }
    } else if (action === 'deleteTemplates') {
      if (!selectedTemplates.value.size) return

      // 在清除本地数据前，拿到所有被选中、准备删除的模板标识符数组
      const idsToDelete = Array.from(selectedTemplates.value)
      // 调用修改后的函数，将这批 ID 数组发给 Go 后端进行持久化删除
      DelPathScanTemplate(idsToDelete)

      // 过滤本地渲染队列，去掉被删除的模板
      templates.value = templates.value.filter(t => !selectedTemplates.value.has(t.PathTplIde))

      //如果当前正在编辑的模板刚好被删了，退出编辑模式
      if (editingTemplate.value && selectedTemplates.value.has(editingTemplate.value.PathTplIde)) {
        exitEditingMode()
      }

      // 最后清空勾选状态
      selectedTemplates.value.clear()
    }

  }

  // 所有业务逻辑处理完后，最后再关闭并清空
  hideContextMenu()
}

/**
 *  发送指令给 Go 后端，批量持久化删除选中的字典/路径
 * @param pathIds 选中的路径 ID 或标识符数组
 */
async function DelDictionaryPaths(pathIds: any[]) {

  if (!pathIds || pathIds.length === 0) return

  //  获取当前正在编辑的模板 ID：如果是编辑模式就传 ID，否则传空字符串 ""
  // 这里的 PathTplIde  需根据你组件中模板对象的实际属性名调整
  const PathTplIde = editingTemplate.value?.PathTplIde || "";
  $alert.confirm("Delete Scan Path",`您将删除扫描路径:${pathIds.length}个`,{
    type:        'warning',
    confirmText: 'OK',
  })

  // 组装符合后端镜像结构体的规范数据包
  const payload = {
    CommandA: "DelDictionaryPaths", // 这里需要严格对齐你 Go 后端定义的命令字名称
    // TaskIde: props.webTaskConf?.TaskIde || "", // 如果删除路径需要关联当前任务，可以在这里带上
    Data: {
      PathTplIde: PathTplIde,      //  传过去当前编辑的模板 ID，不是编辑模式时为 ""
      PathIds: pathIds, // 传递给后端的 ID 数组

    }
  }

  // 2. 完美的 Electron 异步进程时序发射
  if (window.api?.TcpSend) {
    try {
      await window.api?.TcpSend("MainGui", payload.CommandA, "", "", JSON.stringify(payload));
      console.log(`成功向后端发送批量删除字典路径指令，共计 ${pathIds.length} 条。`);
    } catch (error) {
      console.error(" 发送删除字典路径指令失败:", error);
    }
  }
}

// DelPathScanTemplate 删除路径扫描模板
//将类型声明改为合法的 TS 语法 string[]
async function DelPathScanTemplate(pathTplIdes: string[]) {
  const result = {
    CommandA: "DelPathScanTemplate",
    //  只把需要删除的标识符数组打包传过去
    Data: {
      PathTplIdes: pathTplIdes
    }
  }
  // ProcessedTraffic 控制器处理完之后还需要转发给扫描节点处理
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 进入特定模板的编辑联动状态
const enterTemplateEditingMode = (templateObj: any) => {
  // 记录当前正在编辑的模板大对象
  editingTemplate.value = templateObj
  selectedItems.value.clear()
  hasUserInteracted.value = false //  进入新模板编辑，重置标识，先同步后端数据

  // 因为所有的搜索、过滤、分页和数据洗牌都已经交给了后端处理。
  // 在这里直接清空它，或者留空，静静等待第 5 步的 SearchLoadDirectoryList(1) 触发后端 TCP 回包。
  directories.value = []

  //  同步覆盖扫描参数配置项（英文标识符直接对接）
  // 2026-10-20：空值按「网站根目录」展示（内置全量模板历史文件里 ScanMode 为空），
  // 用户显式选过 recursive 的模板不受影响。
  scanMode.value = templateObj.ConfigPathData?.ScanMode || 'webRoot'
  requestMethod.value = templateObj.ConfigPathData?.RequestMethod || 'Head'
  timeout.value = templateObj.ConfigPathData?.Timeout || 3

  // 精准同步状态码保留设置（区分 预设复选框 与 自定义输入框）
  const backendStatusCodes = templateObj.ConfigPathData?.StatusCodes || []
  const presetKeys = ['200', '403', '30x', '50x'] // 明确前端固定的预设 Key
  const leftoverCustomCodes: string[] = []

  // 处理预设勾选框：只对前端预设的这 4 个 key 进行布尔值赋值
  presetKeys.forEach(k => {
    statusCodes.value[k] = backendStatusCodes.includes(k)
  })

  // 处理自定义输入框：把不属于前端预设的其他状态码过滤出来
  backendStatusCodes.forEach((code: string) => {
    if (!presetKeys.includes(code)) {
      leftoverCustomCodes.push(code)
    }
  })
  // 用英文逗号和空格拼接回输入框展示
  customStatusCodes.value = leftoverCustomCodes.join(', ')

  // 同步覆盖扫描字典勾选布尔值状态
  Object.keys(scanDictionary.value).forEach(k => {
    scanDictionary.value[k] = templateObj.ConfigPathData?.ScanDictionary?.includes(k) || false
  })

  //页面状态初始化重置
  selectedItems.value.clear()
  currentDirPage.value = 1
  activeTab.value = 'dictionary'

  //  核心：这里会把请求发给 Go 后端（此时 requestData.PathTplIde 已经有值了）
  // 后端收到请求后，会从这个模板的 Paths 列表里，根据当前的 Filter/Search 条件，
  // 自动帮你切出第 1 页的 10 条数据，并通过 "SearchPathScanListData" 回传给前端，
  // 最终由你的 TCP 接收回调完美、规范地渲染出列表、总页数和总条数！
  SearchLoadDirectoryList(1)
}

// 💡 提取精简函数：过滤提取后端指定的 3 个核心字段
const formatPathsForBackend = (rawPaths: any[]) => {
  return rawPaths.map(p => ({
    "Selected": selectedItems.value.has(p.Path) || false,
    "Path": p.Path,
    "DictType": p.DictType
  }))
}

// 💡 新增一个提取函数：动态收集当前界面上勾选的状态码和扫描字典
const getActiveSettingsForPayload = () => {
  // 1. 收集勾选的预设状态码（如 200, 403）
  const activeCodes = Object.keys(statusCodes.value).filter(k => statusCodes.value[k])

  // 2. 解析并收集自定义输入的状态码（如 404, 502）
  if (customStatusCodes.value.trim()) {
    const customCodes = customStatusCodes.value
        .split(/[,，]/)
        .map(code => code.trim())
        .filter(code => code.length > 0)

    customCodes.forEach(code => {
      if (!activeCodes.includes(code)) {
        activeCodes.push(code)
      }
    })
  }

  // 3. 收集勾选的扫描字典
  const activeDicts = Object.keys(scanDictionary.value).filter(k => scanDictionary.value[k])

  return {
    statusCodes: activeCodes,
    scanDictionary: activeDicts
  }
}

// 呼出【新建模板】模态框
const openIntegrationModal = () => {
  const selectedPaths = directories.value.filter(item => selectedItems.value.has(item.Id))
  const finalPaths = selectedPaths.length > 0 ? selectedPaths : [...directories.value]

  // 获取当前最新的配置数据快照
  const currentSettings = getActiveSettingsForPayload()

  modal.value = {
    visible: true,
    isEdit: false,
    Name: '',
    Category: 'Web',
    payload: {
      Paths: finalPaths,
      statusCodes: currentSettings.statusCodes,          // 💡 注入状态码数组，供模态框预览
      scanDictionary: currentSettings.scanDictionary     // 💡 注入扫描字典数组，供模态框预览
    }
  }
}

// 💡 升级：呼出【编辑模板】模态框，带入当前的名称、类型
const openEditIntegrationModal = () => {
  if (!editingTemplate.value) return

  // 获取当前最新的配置数据快照
  const currentSettings = getActiveSettingsForPayload()

  modal.value = {
    visible: true,
    isEdit: true,
    Name: editingTemplate.value.Name,
    Category: editingTemplate.value.Category || 'Web',
    payload: {
      Paths: [...directories.value],
      statusCodes: currentSettings.statusCodes,          // 💡 注入状态码数组，供模态框预览
      scanDictionary: currentSettings.scanDictionary     // 💡 注入扫描字典数组，供模态框预览
    }
  }
}



const closeModal = () => { modal.value.visible = false }

// 新增/保存模板统一入口
const submitTemplate = () => {
  if (!modal.value.Name.trim()) return $alert.error("Error",t('PathScan.Ph.Name'),3000)

  const activeStatusCodes = Object.keys(statusCodes.value).filter(k => statusCodes.value[k])
  //解析自定义的状态码输入
  if (customStatusCodes.value.trim()) {
    // 按逗号(不管是中文逗号，还是英文逗号)分割，去除空格，并过滤掉空字符
    const customCodes = customStatusCodes.value
        .split(/[,，]/)
        .map(code => code.trim())
        .filter(code => code.length > 0)

    // 合并到状态码数组中，为了防止重复可以用 Set 去重，也可以直接 push
    customCodes.forEach(code => {
      if (!activeStatusCodes.includes(code)) {
        activeStatusCodes.push(code)
      }
    })
  }

  const activeScanDictionaries = Object.keys(scanDictionary.value).filter(k => scanDictionary.value[k])
  const cleanedPaths = formatPathsForBackend(modal.value.payload?.Paths || [])

  const finalConfigData = {
    ScanMode: scanMode.value,
    RequestMethod: requestMethod.value,
    Timeout: timeout.value,
    StatusCodes: activeStatusCodes,
    ScanDictionary: activeScanDictionaries,
    Paths: cleanedPaths
  }

  // 声明一个变量用来记录本次操作的单个目标对象
  let targetTemplate: PathScanTemplateItem;

  if (modal.value.isEdit && editingTemplate.value) {
    // 1. 编辑模式
    editingTemplate.value.Name = modal.value.Name
    editingTemplate.value.Category = modal.value.Category
    editingTemplate.value.PathCount = cleanedPaths.length
    editingTemplate.value.ConfigPathData = finalConfigData

    targetTemplate = editingTemplate.value // 指向当前修改的模板
  } else {
    // 2. 新建模式
    const newId = templates.value.length > 0 ? Math.max(...templates.value.map(t => t.PathTplIde)) + 1 : 1

    targetTemplate = {
      Id: newId,
      PathTplIde: '',
      Selected: false,
      Name: modal.value.Name,
      Category: modal.value.Category,
      PathCount: cleanedPaths.length,
      Status: 'Enable',
      ConfigPathData: finalConfigData
    }

    templates.value.push(targetTemplate) // 压入前端本地渲染队列
  }

  // 只将受影响的【这一个模板】发送给 Go 后端进行持久化
  SavePathScanTemplate(targetTemplate)

  closeModal()
  activeTab.value = 'template'
}

// SavePathScanTemplate 保存路径扫描模板
async function SavePathScanTemplate(templateItem: PathScanTemplateItem) {
  const result = {
    CommandA: "SavePathScanTemplate",
    Data:  templateItem // 解决后端收不到命名对象的问题，这里直接包裹为 templates

  }
  //MainGui=仅控制器处理,启动时会发送所有模板给扫描节点进行同步
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

//加载路径扫描模版列表
async function LoadPathScanTemplateList(keyword = templateSearch.value) {
  const result = { CommandA: "GetPathScanTemplateList", Data: { Search: keyword } }
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 向后端发送搜索、过滤或刷新请求的核心函数
async function SearchLoadDirectoryList(page: number = 1) {
  // 同步更新前端的当前页码状态
  currentDirPage.value = page

  // 1. 组装发送给后端的 Data 载荷
  const requestData: Record<string, any> = {
    Search: searchTerm.value.trim(),      // 搜索输入框内容
    Filter: searchFilter.value,           // 过滤下拉框的值 ('All' | 'dir' | 'file')
    Page: currentDirPage.value,           // 当前页码
    PageSize: dirPageSize.value,          // 每页显示的条数
    PathTplIde: ""                        // 默认为空（普通默认字典模式）
  }

  // 如果当前处于编辑模板联动状态，必须带上该模板的 Ide 标识符
  if (editingTemplate.value && editingTemplate.value.PathTplIde) {
    requestData.PathTplIde = editingTemplate.value.PathTplIde
  }

  // 构建标准 TCP 消息对象
  const result = {
    CommandA: "SearchGetDirectoryDictList",     // 假设后端对应的获取目录字典指令名为这个
    Data: requestData
  }

  console.log("正在向后端发送字典搜索/刷新指令:", result)

  // 4. 发送给 Go 后端 (根据需要确认通道是 "MainGui" 还是其他)
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 搜索按钮点击事件
const searchDirectories = () => {
  SearchLoadDirectoryList(1)
}

// 刷新按钮点击事件
const refreshDirectories = () => {
  // 刷新时可以根据业务决定是否清空搜索框，这里演示保留当前搜索条件进行重新加载
  SearchLoadDirectoryList(currentDirPage.value)
}



// 控制器发送路径扫描模版
// 控制器发送路径扫描模版
function TCPGetPathScanTemplateList(rawArray: any) {
  // 💡 此时传进来的 rawArray 就是 msg.Data 数组，做个标准的数组校验
  const rawList = Array.isArray(rawArray) ? rawArray : [];

  templates.value = rawList.map((tpl: any) => {
    return {
      Id: tpl.Id,
      PathTplIde: tpl.PathTplIde,
      Selected: tpl.Selected || false,
      // 💡 兼容后端可能返回的 web / Web 大小写不一致问题（转为前端统一的大驼峰，如 Web、API、Admin）
      Category: tpl.Category ? (tpl.Category.charAt(0).toUpperCase() + tpl.Category.slice(1)) : 'Web',
      Name: tpl.Name || t('VLP.Default.UnnamedTemplate'),
      PathCount: tpl.PathCount || 0,
      // 💡 兼容后端可能返回的 Enabled / Enable 等状态值
      Status: tpl.Status || 'Enable',
      SearchText: tpl.Search, // 后端字段叫 Search
      // 💡 你的接口里定义的叫 ConfigPathData，这里与后端返回的 ConfigPathData 进行对接
      ConfigPathData: tpl.ConfigPathData || {
        ScanMode: 'webRoot',
        RequestMethod: 'Head',
        Timeout: 3,
        StatusCodes: [],
        ScanDictionary: [],
        Paths: []
      }
    };
  });

  console.log("路径扫描列表模版加载/刷新成功，安全处理后的数量：", templates.value.length);
}


// ===== TCP =====
// ===== TCP 数据接收调度 =====
function path_scan_list_TcpOnReceiveGoData(): void {
  unsubscribeTcp = tcpBus.on('path_scan_list', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      if (!data) return
      const decoder: TextDecoder = new TextDecoder('utf-8')
      let strData: string = typeof data === 'string' ? data : decoder.decode(new Uint8Array(data))

      const msg = safeParseMessage(strData)
      if (!msg) return

      switch (msg.CommandA) {
          //  收到历史的模板配置列表（保持不变）
        case 'PathScanTemplateListData': {
          if (msg.Data && Array.isArray(msg.Data)) {
            TCPGetPathScanTemplateList(msg.Data)
          }
          break
        }

          //  核心新增：收到后端发来的检索分页字典结果
        case 'SearchPathScanListData': {
          if (!msg.Data) return

          const backendData = msg.Data.Data
          const page = msg.Data.Page
          const total = msg.Data.Total
          const totalPage = msg.Data.TotalPage

          currentDirPage.value = page || 1
          serverTotalCount.value = total || 0
          serverTotalPages.value = totalPage || 1

          if (Array.isArray(backendData)) {

            // 💡 核心修复：只要用户没有手动改过数据（hasUserInteracted 为 false）
            // 无论翻到哪一页，后端的初始化勾选状态都要【增量累加】到本地 Set 中，绝对不漏掉任何一页
            if (!hasUserInteracted.value) {
              backendData.forEach((item: any) => {
                if (item.Selected && item.Path) {
                  selectedItems.value.add(item.Path)
                }
              })
            }

            // 渲染当前页表格
            directories.value = backendData.map((item: any, index: number) => {
              const virtualId = (currentDirPage.value - 1) * dirPageSize.value + index + 1
              const realPath = item.Path || ''

              return {
                Id: virtualId,
                Path: realPath,
                DictType: item.DictType || 'dir',
                // 是否已存在于云端字典商店（控制器按云端归档缓存回填）→「本地 / 云端」胶囊
                Cloud: !!item.Cloud
              }
            })
          } else {
            directories.value = []
          }

          console.log(`[TCP] 字典数据第 ${currentDirPage.value} 页加载成功。状态源：${hasUserInteracted.value ? '用户临时操作态' : '后端初始化累加态'}`)
          break
        }

          //  分享目录字典到 TestSecVulnService 的结果
        case 'ShareDirDictToCloudResult': {
          const d = msg.Data || {}
          if (d.needLogin) {
            // 未登录 / 激活码无效或过期：唤起用户中心，登录成功后自动重试
            eventBus.emit('open-user-center')
            $alert.warning(t('PathScan.Action.ShareToCloud'), t('PathScan.Alert.LoginRequired'))
          } else if (d.success) {
            pendingDirDictShare.value = null
            if (d.duplicated || (d.submitted || 0) === 0) {
              $alert.info(t('PathScan.Action.ShareToCloud'), t('PathScan.Alert.DictAllDuplicated', { n: d.skipped || 0 }), 5000)
            } else {
              $alert.success(t('PathScan.Action.ShareToCloud'),
                t('PathScan.Alert.DictSubmitted', { n: d.submitted || 0, skip: d.skipped || 0 }), 5000)
            }
          } else {
            const detail = (d.errors || []).length ? '\n' + (d.errors || []).slice(0, 5).join('\n') : ''
            $alert.error(t('PathScan.Action.ShareToCloud'),
              (d.message || d.error || t('PathScan.Alert.ShareFailed')) + detail, 6000)
          }
          break
        }

          //  一键拉取云端字典的结果
        case 'PullCloudDirDictResult': {
          cloudPullBusy.value = false
          const d = msg.Data || {}
          if (d.success) {
            const added = Number(d.added) || 0
            if (added > 0) {
              $alert.success(t('PathScan.Action.PullCloudDict'),
                t('PathScan.Alert.PullDictDone', { n: added, total: d.total || 0 }), 5000)
            } else {
              $alert.info(t('PathScan.Action.PullCloudDict'),
                t('PathScan.Alert.PullDictUpToDate', { total: d.total || 0 }), 4000)
            }
            // 拉取可能改动了字典，也在途地改了「云端」标记 → 重新拉当前页
            SearchLoadDirectoryList(currentDirPage.value)
          } else {
            $alert.error(t('PathScan.Action.PullCloudDict'),
              d.error || t('PathScan.Alert.PullDictFailed'), 6000)
          }
          break
        }

        default:
          break
      }
    } catch (err: any) {
      console.error(' 处理后端接收数据异常:', err.stack)
    }
  })
}



// 用户中心登录成功 → 此前因未登录被拦下的分享自动重试（与漏洞列表 POC 分享同口径）
function onUserCenterLoggedIn(): void {
  const pending = pendingDirDictShare.value
  if (!pending) return
  doShareDirDict(pending.paths, pending.all)
}

onMounted(async (): Promise<void> => {
  path_scan_list_TcpOnReceiveGoData()
  eventBus.on('user-center-logged-in', onUserCenterLoggedIn)
  // 自适应条数必须在**首次请求之前**算出来（2026-09-20）：否则第一页仍按默认 10 条请求，
  // 用户看到的还是"只有 10 行"，要等下一次尺寸变化才修正。
  // nextTick 保证容器已完成布局，clientHeight 才是真值。
  // 注意：本组件挂在外层的 v-show 面板里，**未打开本功能页时容器高度为 0** —— 此时
  // autoDirPageSize() 回落下限 10（与初值相同，等于不改），真正的自适应由 ResizeObserver
  // 在页面首次可见时立即触发（见 scheduleAutoDirPageSize）。
  await nextTick()
  dirPageSize.value = autoDirPageSize()
  await SearchLoadDirectoryList(1)
  await LoadPathScanTemplateList()
  // 模板列表是本地切片，条数可以晚一步算（不需要赶在请求前）
  await nextTick()
  templatePageSize.value = rowsPerPageForHeight(tplTableBox.value?.clientHeight || 0)

})
onUnmounted(() => {
  eventBus.off('user-center-logged-in', onUserCenterLoggedIn)
  dirBoxObserver?.disconnect()
  dirBoxObserver = null
  if (dirAutoTimer !== null) { clearTimeout(dirAutoTimer); dirAutoTimer = null }
  tplBoxObserver?.disconnect()
  tplBoxObserver = null
  if (tplAutoTimer !== null) { clearTimeout(tplAutoTimer); tplAutoTimer = null }
  if (unsubscribeTcp) unsubscribeTcp()
})
</script>

<style src="@/components/css/PathScan/PathScan.css" scoped></style>
