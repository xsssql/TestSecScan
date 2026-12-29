<!--
  MdRenderPanel.vue
  MD 文档渲染 / 管理面板（多文件 tab 模式）

  功能：
    - 左侧可折叠树形框：分组（文件夹图标）+ 文件（按扩展名图标，未保存显示红点）
    - 顶部自动保存勾选（默认选中），有未保存文件时每 1 分钟自动保存
    - 右侧多文件 tab（类似 Notepad++）：打开多个文件、切换、关闭
    - .md 文件三种视图：预览（渲染）/ 编辑（所见即所得）/ 源码（原始文本）
    - 未保存时保存按钮和 tab/树节点显示红色标记，支持 Ctrl+S 保存
  - 右键「另存为」（2026-12-27）：文件 → 选保存路径另存一份；分组 → 选目录，把整组文件写到该目录

  数据结构由控制器保存为 CtlConfig/md/<uuid>/tree.json。
-->
<template>
  <div class="md-render-panel">
    <!-- 左侧树形框 -->
    <div class="md-tree" :style="treeStyle">
      <div class="md-tree-topbar">
        <label class="md-autosave-toggle" :title="$t('Enc.Hint.AutoSaveInterval')">
          <input v-model="autoSaveEnabled" type="checkbox" />
          <span>{{ $t('Enc.Label.AutoSave') }}</span>
        </label>
        <button class="md-tree-collapse" :title="$t('Enc.Action.CollapseTree')" @click="treeCollapsed = true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M15 18l-6-6 6-6"/>
          </svg>
        </button>
      </div>

      <div class="md-tree-body" @dragover.prevent @drop.prevent="onDrop" @contextmenu.prevent="onTreeRootContextMenu">
        <div
            v-for="group in tree.groups"
            :key="group.id"
            class="md-group"
            :class="{ 'md-group--selected': selectedGroupId === group.id }"
            @click="selectedGroupId = group.id"
            @contextmenu.prevent.stop="onGroupContextMenu($event, group)"
        >
          <div class="md-group-header" @click="toggleGroup(group.id)">
            <span class="md-fold-icon">{{ expandedGroups.has(group.id) ? '▾' : '▸' }}</span>
            <svg class="md-icon md-icon--folder" viewBox="0 0 24 24" fill="currentColor" stroke="none">
              <path d="M10 4H4a2 2 0 00-2 2v12a2 2 0 002 2h16a2 2 0 002-2V8a2 2 0 00-2-2h-8l-2-2z"/>
            </svg>
            <span class="md-group-name" :title="group.name">{{ group.name }}</span>
            <span class="md-group-count">{{ group.files.length }}</span>
          </div>

          <div v-show="expandedGroups.has(group.id)" class="md-group-files">
            <div
                v-for="file in group.files"
                :key="file.id"
                class="md-file"
                :class="{ 'md-file--active': isActive(group, file) }"
                @click.stop="openFile(group, file)"
                @contextmenu.prevent.stop="onFileContextMenu($event, group, file)"
            >
              <svg class="md-icon md-icon--file" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
                <template v-if="fileIconType(file.name) === 'image'">
                  <rect x="3" y="3" width="18" height="18" rx="2"/>
                  <circle cx="8.5" cy="8.5" r="1.5"/>
                  <path d="M21 15l-5-5L5 21"/>
                </template>
                <template v-else-if="fileIconType(file.name) === 'code'">
                  <path d="M16 18l6-6-6-6M8 6l-6 6 6 6"/>
                </template>
                <template v-else>
                  <path d="M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z"/>
                  <path d="M14 2v6h6"/>
                  <path v-if="fileIconType(file.name) === 'md'" d="M8 13h8M8 17h5"/>
                </template>
              </svg>
              <span class="md-file-name" :title="file.name">{{ file.name }}</span>
              <span v-if="isDirty(file.id)" class="md-dirty-dot" :title="$t('common.unsaved')"></span>
            </div>
            <div v-if="!group.files.length" class="md-file-empty">{{ $t('Enc.Empty.EmptyGroup') }}</div>
          </div>
        </div>

        <div v-if="!tree.groups.length" class="md-tree-empty">{{ $t('Enc.Empty.NoGroups') }}</div>
      </div>
    </div>

    <!-- 分隔条 -->
    <div
        class="md-splitter"
        :class="{ 'md-splitter--collapsed': treeCollapsed }"
        @mousedown="startResize"
    >
      <button
          v-if="treeCollapsed"
          class="md-splitter-expand"
          :title="$t('Enc.Action.ExpandTree')"
          @mousedown.stop
          @click="treeCollapsed = false"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M9 18l6-6-6-6"/>
        </svg>
      </button>
    </div>

    <!-- 右侧内容 -->
    <div class="md-content">
      <!-- 多文件 tab 栏 -->
      <div v-if="openFiles.length" class="md-content-tabs">
        <div
            v-for="f in openFiles"
            :key="f.id"
            class="md-tab"
            :class="{ 'md-tab--active': f.id === activeFileId }"
            @click="activeFileId = f.id"
        >
          <span class="md-tab-name">{{ f.file.name }}</span>
          <span v-if="f.dirty" class="md-dirty-dot" :title="$t('common.unsaved')"></span>
          <button class="md-tab-close" :title="$t('common.close')" @click.stop="closeTab(f.id)">✕</button>
        </div>
      </div>

      <div class="md-content-header">
        <span class="md-content-title">{{ activeFile ? activeFile.file.name : $t('Enc.Empty.NoFileOpen') }}</span>
        <template v-if="activeFile">
          <button class="md-mini-btn" :class="{ 'md-mini-btn--active': activeFile.mode === 'preview' }" @click="setMode(activeFile, 'preview')">{{ $t('Enc.Action.Preview') }}</button>
          <button class="md-mini-btn" :class="{ 'md-mini-btn--active': activeFile.mode === 'edit' }" @click="setMode(activeFile, 'edit')">{{ $t('common.edit') }}</button>
          <button class="md-mini-btn" :class="{ 'md-mini-btn--active': activeFile.mode === 'source' }" @click="setMode(activeFile, 'source')">{{ $t('common.source') }}</button>
          <button
              class="md-mini-btn md-mini-btn--primary"
              :class="{ 'md-mini-btn--dirty': activeFile.dirty }"
              @click="saveFile(activeFile)"
          >{{ activeFile.dirty ? $t('Enc.Label.UnsavedMark') : $t('common.save') }}</button>
        </template>
      </div>

      <div class="md-content-body">
        <!-- 预览模式 -->
        <div
            v-if="activeFile && activeFile.mode === 'preview' && activeFileIsMarkdown"
            class="md-preview"
            v-html="renderMarkdown(activeFile.content)"
            @contextmenu.prevent="onViewContextMenu($event, 'preview')"
        ></div>
        <div
            v-else-if="activeFile && activeFile.mode === 'preview'"
            class="md-preview md-preview--plain"
            @contextmenu.prevent="onViewContextMenu($event, 'preview')"
        ><pre>{{ activeFile.content }}</pre></div>

        <!-- 编辑模式：md 所见即所得 -->
        <template v-else-if="activeFile && activeFile.mode === 'edit' && activeFileIsMarkdown">
          <div class="md-toolbar">
            <button class="md-tool-btn" :title="$t('Enc.Md.H1')" @mousedown.prevent @click="execFormatBlock('h1')">H1</button>
            <button class="md-tool-btn" :title="$t('Enc.Md.H2')" @mousedown.prevent @click="execFormatBlock('h2')">H2</button>
            <button class="md-tool-btn" :title="$t('Enc.Md.H3')" @mousedown.prevent @click="execFormatBlock('h3')">H3</button>
            <span class="md-tool-sep"></span>
            <button class="md-tool-btn md-tool-btn--strong" :title="$t('Enc.Md.Bold')" @mousedown.prevent @click="execCommand('bold')">B</button>
            <button class="md-tool-btn md-tool-btn--em" :title="$t('Enc.Md.Italic')" @mousedown.prevent @click="execCommand('italic')">I</button>
            <button class="md-tool-btn" :title="$t('Enc.Md.CodeBlock')" @mousedown.prevent @click="execFormatBlock('pre')">code</button>
            <span class="md-tool-sep"></span>
            <button class="md-tool-btn" :title="$t('Enc.Md.UnorderedList')" @mousedown.prevent @click="execCommand('insertUnorderedList')">{{ $t('Enc.Md.BulletExample') }}</button>
            <button class="md-tool-btn" :title="$t('Enc.Md.OrderedList')" @mousedown.prevent @click="execCommand('insertOrderedList')">{{ $t('Enc.Md.ListExample') }}</button>
            <span class="md-tool-sep"></span>
            <button class="md-tool-btn" :title="$t('Enc.Md.Link')" @mousedown.prevent @click="execLink">{{ $t('Enc.Md.Link') }}</button>
            <button class="md-tool-btn" :title="$t('common.contentImage')" @mousedown.prevent @click="execImage">{{ $t('common.contentImage') }}</button>
          </div>
          <div
              ref="editorRef"
              class="md-editor-content"
              contenteditable="true"
              spellcheck="false"
              @input="onEditorInput"
              @keydown="onEditorKeydown"
              @contextmenu.prevent="onViewContextMenu($event, 'edit')"
          ></div>
        </template>

        <!-- 编辑模式：非 md 纯文本 -->
        <textarea
            v-else-if="activeFile && activeFile.mode === 'edit'"
            ref="mdTextareaRef"
            v-model="activeFile.content"
            class="md-editor"
            spellcheck="false"
            @input="markDirty"
            @contextmenu.prevent="onViewContextMenu($event, 'source')"
        ></textarea>

        <!-- 源码模式：显示原始文本 -->
        <textarea
            v-else-if="activeFile && activeFile.mode === 'source'"
            ref="mdTextareaRef"
            v-model="activeFile.content"
            class="md-editor md-editor--source"
            spellcheck="false"
            @input="markDirty"
            @contextmenu.prevent="onViewContextMenu($event, 'source')"
        ></textarea>

        <!-- 未打开文件 -->
        <div v-else class="md-empty">
          <div class="md-empty-icon">📄</div>
          <div>{{ $t('Enc.Empty.DropToGroup') }}</div>
          <div class="md-empty-tip">当前选中分组：{{ currentGroupName }}</div>
        </div>
      </div>
    </div>

    <!-- 右键菜单 + 二级菜单 + 对话框 -->
    <Teleport to="body">
      <div
          v-if="contextMenu.show"
          ref="menuEl"
          class="md-context-menu"
          :class="{ 'md-context-menu--editor': contextMenu.kind === 'editor' }"
          :style="{ left: contextMenu.x + 'px', top: contextMenu.y + 'px' }"
          v-ctx-fit
          @mousedown.stop
      >
        <template v-if="contextMenu.kind === 'root'">
          <div class="md-menu-item" @click="newGroup">{{ $t('common.newGroup') }}</div>
          <div class="md-menu-divider"></div>
          <div class="md-menu-item" @click="toggleAll">{{ $t('Enc.Action.ToggleAll') }}</div>
          <div class="md-menu-item" @click="loadTree">{{ $t('common.refresh') }}</div>
        </template>
        <template v-else-if="contextMenu.kind === 'group'">
          <div class="md-menu-item" @click="newGroup">{{ $t('common.newGroup') }}</div>
          <div class="md-menu-item" @click="newMarkdown">{{ $t('Enc.Action.NewMarkdown') }}</div>
          <div class="md-menu-item" @click="renameGroup">{{ $t('common.rename') }}</div>
          <div class="md-menu-item" @click="exportGroupToDir">{{ $t('Enc.Action.SaveGroupToDir') }}</div>
          <div class="md-menu-item" @click="deleteGroup">{{ $t('Enc.Action.DeleteGroup') }}</div>
          <div class="md-menu-divider"></div>
          <div class="md-menu-item" @click="toggleAll">{{ $t('Enc.Action.ToggleAll') }}</div>
          <div class="md-menu-item" @click="loadTree">{{ $t('common.refresh') }}</div>
        </template>
        <template v-else-if="contextMenu.kind === 'file'">
          <div class="md-menu-item" @click="renameFile">{{ $t('common.rename') }}</div>
          <div
              class="md-menu-item md-menu-item--has-sub"
              @mouseenter="openMoveSubmenu(contextMenu.group, contextMenu.file)"
          >
            {{ $t('Enc.Action.MoveNode') }}
            <span class="md-menu-arrow">▸</span>
            <div v-if="moveSubmenu" class="md-submenu" @mouseleave="moveSubmenu = null">
              <div
                  v-for="g in tree.groups.filter((x) => x.id !== moveSubmenu.group.id)"
                  :key="g.id"
                  class="md-menu-item"
                  @click="doMoveFile(g.id)"
              >{{ g.name }}</div>
              <div v-if="tree.groups.filter((x) => x.id !== moveSubmenu.group.id).length === 0" class="md-submenu-empty">{{ $t('Enc.Empty.NoOtherGroup') }}</div>
            </div>
          </div>
          <div class="md-menu-item" @click="exportFile">{{ $t('Enc.Action.SaveAs') }}</div>
          <div class="md-menu-divider"></div>
          <div class="md-menu-item md-menu-item--danger" @click="setHosts">{{ $t('Enc.Action.SetAsHosts') }}</div>
          <div class="md-menu-divider"></div>
          <div class="md-menu-item md-menu-item--danger" @click="deleteFile">{{ $t('common.delete') }}</div>
        </template>

        <!-- 文本视图菜单（2026-10-09）：预览 / 编辑 / 源码三种模式下的通用编辑操作。
             快捷键按 **Windows 标准** 显示（Ctrl+Z/X/C/V/A、Delete）。
             ★ 每一项都必须 `@mousedown.prevent`：否则点菜单会先让 contenteditable 失焦，
               选区随之丢失，"剪切/复制/删除"就作用不到用户刚选的内容。
             ★ 预览是只读渲染视图 ⇒ 撤销/剪切/粘贴/删除置灰（`.md-menu-item--disabled`），
               复制与全选照常可用（对应快捷键在预览里本来就能用）。 -->
        <template v-else-if="contextMenu.kind === 'editor'">
          <div v-if="!ctxEditable" class="md-menu-tip">{{ $t('Enc.Md.CtxReadonlyHint') }}</div>

          <div
              class="md-menu-item"
              :class="{ 'md-menu-item--disabled': !ctxEditable }"
              @mousedown.prevent
              @click="ctxUndo"
          >
            <svg class="md-menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 14L4 9l5-5"/><path d="M4 9h11a5 5 0 0 1 0 10h-3"/></svg>
            {{ $t('common.undo') }}
            <span class="md-menu-key">Ctrl+Z</span>
          </div>

          <div class="md-menu-divider"></div>

          <div
              class="md-menu-item"
              :class="{ 'md-menu-item--disabled': !ctxCanCut }"
              @mousedown.prevent
              @click="ctxCut"
          >
            <svg class="md-menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="6" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M20 4L8.12 15.88M14.47 14.48L20 20M8.12 8.12L12 12"/></svg>
            {{ $t('common.cut') }}
            <span class="md-menu-key">Ctrl+X</span>
          </div>
          <div
              class="md-menu-item"
              :class="{ 'md-menu-item--disabled': !ctxHasSelection }"
              @mousedown.prevent
              @click="ctxCopy"
          >
            <svg class="md-menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
            {{ $t('common.copy') }}
            <span class="md-menu-key">Ctrl+C</span>
          </div>
          <div
              class="md-menu-item"
              :class="{ 'md-menu-item--disabled': !ctxEditable }"
              @mousedown.prevent
              @click="ctxPaste"
          >
            <svg class="md-menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1"/></svg>
            {{ $t('common.paste') }}
            <span class="md-menu-key">Ctrl+V</span>
          </div>

          <div class="md-menu-divider"></div>

          <div
              class="md-menu-item"
              :class="{ 'md-menu-item--disabled': !ctxEditable }"
              @mousedown.prevent
              @click="ctxDelete"
          >
            <svg class="md-menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4h8v2M6 6l1 14h10l1-14"/></svg>
            {{ $t('common.delete') }}
            <span class="md-menu-key">Delete</span>
          </div>

          <div class="md-menu-divider"></div>

          <div class="md-menu-item" @mousedown.prevent @click="ctxSelectAll">
            <svg class="md-menu-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 3h16v18H4z"/><path d="M8 7h8M8 11h8M8 15h5"/></svg>
            {{ $t('common.selectAll') }}
            <span class="md-menu-key">Ctrl+A</span>
          </div>
        </template>
      </div>

      <div v-if="dialog.show" class="md-dialog-overlay" @mousedown.self="closeDialog">
        <div class="md-dialog">
          <div class="md-dialog-header">
            <span>{{ dialog.title }}</span>
            <button class="md-dialog-close" @click="closeDialog">✕</button>
          </div>
          <div class="md-dialog-body">
            <input
                v-if="dialog.mode === 'input'"
                v-model="dialog.value"
                class="md-dialog-input"
                :placeholder="dialog.placeholder"
                @keyup.enter="confirmDialog"
            />
            <div v-else-if="dialog.mode === 'confirm'" class="md-dialog-message">{{ dialog.message }}</div>
          </div>
          <div v-if="dialog.mode === 'input' || dialog.mode === 'confirm'" class="md-dialog-footer">
            <button class="md-mini-btn" @click="closeDialog">{{ $t('common.cancel') }}</button>
            <button class="md-mini-btn md-mini-btn--primary" @click="confirmDialog">{{ $t('common.confirm') }}</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import { eventBus } from '@/components/js/utils/eventBus'

// ── 数据模型 ──

const { t } = useI18n()
interface MdFileNode {
  id: string
  name: string
  file: string
}

interface MdGroupNode {
  id: string
  name: string
  files: MdFileNode[]
}

interface MdTree {
  version: number
  groups: MdGroupNode[]
}

type OpenFileMode = 'preview' | 'edit' | 'source'

interface OpenFile {
  id: string
  group: MdGroupNode
  file: MdFileNode
  content: string
  dirty: boolean
  mode: OpenFileMode
}

// ── 状态 ──
const tree = ref<MdTree>({ version: 1, groups: [] })
const selectedGroupId = ref<string>('')
const expandedGroups = ref<Set<string>>(new Set())
const openFiles = ref<OpenFile[]>([])
const activeFileId = ref<string>('')
const autoSaveEnabled = ref<boolean>(true)
/** 右键菜单形态：左侧树（root / group / file）+ 文本视图（editor，2026-10-09 新增） */
type CtxMenuKind = 'root' | 'group' | 'file' | 'editor'

const contextMenu = ref<{
  show: boolean
  x: number
  y: number
  kind: CtxMenuKind
  group?: MdGroupNode
  file?: MdFileNode
  /** kind='editor'：右键落在哪个视图（决定"能否编辑"） */
  view?: OpenFileMode
  /** kind='editor'：右键时是否已有选中文本（决定剪切/复制是否可用） */
  hasSelection?: boolean
}>({
  show: false, x: 0, y: 0, kind: 'group',
})
const dialog = ref<{
  show: boolean
  mode: 'input' | 'confirm'
  title: string
  placeholder: string
  message: string
  value: string
  resolve: ((value: string | null) => void) | null
}>({ show: false, mode: 'input', title: '', placeholder: '', message: '', value: '', resolve: null })

let unsubscribeTcp: (() => void) | null = null
let autoSaveTimer: ReturnType<typeof setInterval> | null = null

// 左侧树形框折叠状态与宽度
const treeCollapsed = ref<boolean>(false)
const treeWidth = ref<number>(260)
let resizing = false

const moveSubmenu = ref<{ group: MdGroupNode; file: MdFileNode } | null>(null)
const editorRef = ref<HTMLElement | null>(null)
/** 右键菜单根元素（用于贴边越界校正） */
const menuEl = ref<HTMLElement | null>(null)
/** 纯文本编辑用的 textarea（「编辑（非 md）」与「源码」两模式共用同一个 ref 名：同一时刻只渲染一个） */
const mdTextareaRef = ref<HTMLTextAreaElement | null>(null)
/** 右键时的目标元素。**刻意用普通变量、不进 ref**：DOM 节点被 Vue 代理后
 *  `tagName`/`isContentEditable` 之类的读取会绕一层代理，得不偿失；这里也不需要响应式。 */
let ctxTarget: HTMLElement | null = null

// ── 计算属性 ──
const currentGroupName = computed(() => {
  const g = tree.value.groups.find((x) => x.id === selectedGroupId.value)
  return g?.name ?? t('Enc.Empty.NoGroupSelected')
})

const treeStyle = computed(() => {
  if (treeCollapsed.value) return { width: '0px', display: 'none' }
  return { width: treeWidth.value + 'px' }
})

const activeFile = computed<OpenFile | null>(() => openFiles.value.find((f) => f.id === activeFileId.value) || null)
const activeFileIsMarkdown = computed(() => !!activeFile.value && /\.md$/i.test(activeFile.value.file.name))

// ── 文件图标类型 ──
function fileIconType(name: string): string {
  const n = name.toLowerCase()
  if (/\.(md|markdown)$/.test(n)) return 'md'
  if (/\.(png|jpe?g|gif|bmp|webp|svg|ico|avif)$/.test(n)) return 'image'
  if (/\.(js|ts|jsx|tsx|vue|py|go|java|c|cpp|cs|php|rb|rs|sh|bat|ps1)$/.test(n)) return 'code'
  return 'file'
}

// ── 未保存标记 ──
function isDirty(fileId: string): boolean {
  return openFiles.value.some((f) => f.id === fileId && f.dirty)
}

function markDirty(): void {
  if (activeFile.value) activeFile.value.dirty = true
}

// ── 左侧树拖动调整宽度 ──
function startResize(e: MouseEvent): void {
  if (treeCollapsed.value) return
  resizing = true
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'col-resize'
  e.preventDefault()
}

function onResizeMove(e: MouseEvent): void {
  if (!resizing) return
  const panel = document.querySelector('.md-render-panel') as HTMLElement | null
  if (!panel) return
  const rect = panel.getBoundingClientRect()
  const w = e.clientX - rect.left
  treeWidth.value = Math.max(140, Math.min(560, w))
}

function stopResize(): void {
  resizing = false
  document.body.style.userSelect = ''
  document.body.style.cursor = ''
}

// ── 工具 ──
function genId(prefix: string): string {
  return prefix + Date.now().toString(36) + Math.random().toString(36).slice(2, 8)
}

/** 把提示信息发送到底部状态栏（StatusBar.vue），避免频繁弹窗打扰用户 */
function statusTip(text: string): void {
  eventBus.emit('updateTipMsg', { TipsInfo1: text, TipsInfo2: '', level: 0 })
}

function decodeData(data: any): { CommandA: string; Data: any } | null {
  if (!data) return null
  let str: string
  if (typeof data === 'string') str = data
  else if (data instanceof Uint8Array || Array.isArray(data)) str = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return null
  try { return JSON.parse(str) } catch { return null }
}

async function sendMd(commandA: string, data: any): Promise<void> {
  await window.api?.TcpSend('MainGui', commandA, '', '', JSON.stringify({ CommandA: commandA, Data: data }))
}

function loadFileContentPromise(file: string): Promise<string> {
  return new Promise((resolve) => {
    let settled = false
    const finish = (v: string): void => { if (settled) return; settled = true; unsub(); resolve(v) }
    const unsub = tcpBus.on('MdRenderLoad', (_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: any) => {
      const msg = decodeData(data)
      if (msg?.CommandA === 'MdFileData' && msg.Data?.file === file) finish(String(msg.Data?.content ?? ''))
    })
    sendMd('MdLoadFile', { file })
    setTimeout(() => finish(''), 5000)
  })
}

/** 严格版读取：后端拒绝（非法文件名 / 非法节点 / 非普通文件）或超时都 **reject**，不会把空串当成内容。
 *  另存为整组时用它 —— 宁可报「某文件读取失败」，也不要落一个空文件冒充导出成功。 */
function loadFileContentStrict(file: string): Promise<string> {
  return new Promise((resolve, reject) => {
    let settled = false
    const finish = (err: string | null, v: string): void => {
      if (settled) return
      settled = true
      unsub()
      if (err) reject(new Error(err))
      else resolve(v)
    }
    const unsub = tcpBus.on('MdRenderLoad', (_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: any) => {
      const msg = decodeData(data)
      if (msg?.CommandA !== 'MdFileData' || msg.Data?.file !== file) return
      finish(msg.Data?.error ? String(msg.Data.error) : null, String(msg.Data?.content ?? ''))
    })
    sendMd('MdLoadFile', { file })
    setTimeout(() => finish(t('VulnWasm.Alert.ReadFileFailed'), ''), 5000)
  })
}

/** 另存为用的文件名：只保留展示名里的安全部分（剥掉路径分隔符 / 盘符 / 控制字符），
 *  保证文件只会落在用户选定的目录里，不会借文件名写到目录之外。 */
function safeExportName(name: string): string {
  const base = String(name || '').split(/[\\/]/).pop() || ''
  const cleaned = base.replace(/[\x00-\x1f\x7f:]/g, '').trim()
  return cleaned && cleaned !== '.' && cleaned !== '..' ? cleaned : 'untitled.md'
}

/** 跨平台的目录拼接（所选目录结尾带不带斜杠都行） */
function joinExportPath(dir: string, name: string): string {
  return String(dir || '').replace(/[\\/]+$/, '') + '/' + name
}

async function exportFile(): Promise<void> {
  const ctx = contextMenu.value
  if (!ctx.file) return
  const name = safeExportName(ctx.file.name)
  const res = await window.api?.selectSaveFile?.(name)
  if (!res || res.canceled || !res.filePath) {
    closeContextMenu()
    return
  }
  // 已打开的文件用编辑器里的最新内容（含未保存修改），没打开的从控制器读
  const open = openFiles.value.find((x) => x.id === ctx.file!.id)
  try {
    const content = open ? open.content : await loadFileContentStrict(ctx.file.file)
    await window.api?.electronAPI?.fs?.writeFilePlain?.(res.filePath, content)
    $alert.info(t('AiAgent.Page.ExportOk'), res.filePath)
  } catch (e: any) {
    $alert.error(t('VulnWasm.Alert.ReadFileFailed'), e?.message || String(e))
  }
  closeContextMenu()
}

/** 分组右键「另存为到目录…」：选一个目录，把整组文件按展示名写进去（不改动控制器上的文档）。 */
async function exportGroupToDir(): Promise<void> {
  const ctx = contextMenu.value
  const group = ctx.group
  if (!group) return
  if (!group.files.length) {
    $alert.info(t('common.tip'), t('Enc.Empty.EmptyGroup'))
    closeContextMenu()
    return
  }
  const res = await window.api?.selectSaveDirectory?.(t('Enc.Ph.SaveGroupDir'), safeExportName(group.name))
  if (!res || res.canceled || !res.path) {
    closeContextMenu()
    return
  }
  const dir = String(res.path)
  const fsApi: any = window.api?.electronAPI?.fs

  // 组内展示名去重（两个文件展示名相同 → 第二个加 (2)），再查目标目录里的同名文件
  const targets = new Map<string, string>()
  const used = new Set<string>()
  for (const f of group.files) {
    let n = safeExportName(f.name)
    for (let i = 2; used.has(n); i++) n = n.replace(/(\.[^./]+)?$/, ` (${i})$1`)
    used.add(n)
    targets.set(f.id, n)
  }
  const conflicts = group.files.filter((f) => fsApi?.exists?.(joinExportPath(dir, targets.get(f.id) || '')))
  if (conflicts.length) {
    const ok = await promptConfirm(
      t('Enc.Action.SaveGroupToDir'),
      t('Enc.Alert.OverwriteExists', { n: conflicts.length, names: conflicts.map((f) => targets.get(f.id)).join(', ') }),
    )
    if (!ok) {
      closeContextMenu()
      return
    }
  }

  let done = 0
  const failed: string[] = []
  for (const f of group.files) {
    try {
      const open = openFiles.value.find((x) => x.id === f.id)
      const content = open ? open.content : await loadFileContentStrict(f.file)
      await fsApi?.writeFilePlain?.(joinExportPath(dir, targets.get(f.id) || ''), content)
      done++
    } catch {
      failed.push(f.name)
    }
  }
  closeContextMenu()
  if (failed.length) {
    $alert.error(t('Enc.Alert.SaveGroupFail', { n: failed.length, total: group.files.length, path: dir }), failed.join(', '))
  } else {
    $alert.info(t('Enc.Alert.SaveGroupOk', { n: done, path: dir }), dir)
  }
}

function readDroppedFile(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result ?? ''))
    reader.onerror = () => reject(new Error(t('VulnWasm.Alert.ReadFileFailed')))
    reader.readAsText(file)
  })
}

// ── 树操作 ──
function loadTree(): void {
  sendMd('MdLoadTree', {})
}

async function saveTree(): Promise<void> {
  await sendMd('MdSaveTree', tree.value)
}

function toggleGroup(id: string): void {
  const next = new Set(expandedGroups.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedGroups.value = next
}

function toggleAll(): void {
  closeContextMenu()
  if (expandedGroups.value.size === tree.value.groups.length) expandedGroups.value = new Set()
  else expandedGroups.value = new Set(tree.value.groups.map((g) => g.id))
}

function isActive(group: MdGroupNode, file: MdFileNode): boolean {
  return activeFileId.value === file.id
}

// ── 多文件打开 / 关闭 ──
async function openFile(group: MdGroupNode, file: MdFileNode): Promise<void> {
  const existing = openFiles.value.find((f) => f.id === file.id)
  if (existing) {
    activeFileId.value = file.id
    return
  }
  const content = await loadFileContentPromise(file.file)
  openFiles.value.push({ id: file.id, group, file, content, dirty: false, mode: 'preview' })
  activeFileId.value = file.id
}

async function closeTab(fileId: string): Promise<void> {
  const idx = openFiles.value.findIndex((f) => f.id === fileId)
  if (idx < 0) return
  const f = openFiles.value[idx]
  if (f.dirty) {
    const ok = await promptConfirm(t('Enc.Action.CloseFile'), `「${f.file.name}」尚未保存，确定关闭吗？`)
    if (!ok) return
  }
  openFiles.value.splice(idx, 1)
  if (activeFileId.value === fileId) {
    const next = openFiles.value[Math.max(0, idx - 1)]
    activeFileId.value = next ? next.id : ''
  }
}

// ── 视图模式切换 ──
function setMode(f: OpenFile, mode: OpenFileMode): void {
  if (f.mode === 'edit' && mode !== 'edit' && editorRef.value) {
    // 退出所见即所得编辑：把 HTML 同步回 markdown
    f.content = htmlToMarkdown(editorRef.value.innerHTML)
  }
  f.mode = mode
  if (mode === 'edit') {
    nextTick(() => {
      if (editorRef.value && activeFileId.value === f.id) {
        editorRef.value.innerHTML = renderMarkdown(f.content)
      }
    })
  }
}

// ── 保存 ──
async function saveFile(f: OpenFile): Promise<void> {
  if (f.mode === 'edit' && editorRef.value && activeFileId.value === f.id) {
    f.content = htmlToMarkdown(editorRef.value.innerHTML)
  }
  await sendMd('MdSaveFile', { file: f.file.file, content: f.content })
  f.dirty = false
  await saveTree()
  statusTip(t('common.savedColon') + f.file.name)
}

async function saveAllDirty(): Promise<void> {
  const dirtyFiles = openFiles.value.filter((f) => f.dirty)
  for (const f of dirtyFiles) {
    await saveFile(f)
  }
}

// ── 所见即所得编辑 ──
function onEditorInput(): void {
  markDirty()
}

/** 代码块（pre）内按回车时插入换行，而不是拆成新的代码块 */
function onEditorKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Enter') return
  const sel = window.getSelection()
  if (!sel || !sel.rangeCount) return
  const range = sel.getRangeAt(0)
  const node = sel.anchorNode
  const el = node && node.nodeType === Node.ELEMENT_NODE ? (node as Element) : node?.parentElement
  if (!el || !el.closest('pre')) return

  // 手动在光标处插入 <br>，并把光标移动到换行符之后，保证仍停留在当前代码块内
  e.preventDefault()
  const br = document.createElement('br')
  range.deleteContents()
  range.insertNode(br)
  range.setStartAfter(br)
  range.collapse(true)
  sel.removeAllRanges()
  sel.addRange(range)
  markDirty()
}

function execCommand(cmd: string, value?: string): void {
  editorRef.value?.focus()
  document.execCommand(cmd, false, value)
}

function execFormatBlock(tag: string): void {
  editorRef.value?.focus()
  document.execCommand('formatBlock', false, tag)
}

async function execLink(): Promise<void> {
  const url = await promptValue(t('Enc.Md.InsertLink'), t('Enc.Ph.LinkUrl'), 'https://')
  if (!url) return
  editorRef.value?.focus()
  document.execCommand('createLink', false, url)
}

async function execImage(): Promise<void> {
  const url = await promptValue(t('Enc.Md.InsertImage'), t('Enc.Ph.ImageUrl'), 'https://')
  if (!url) return
  editorRef.value?.focus()
  document.execCommand('insertImage', false, url)
}

// ── 拖入文件 ──
async function onDrop(e: DragEvent): Promise<void> {
  const file = e.dataTransfer?.files?.[0]
  if (!file) return
  let group = tree.value.groups.find((g) => g.id === selectedGroupId.value)
  if (!group) {
    group = tree.value.groups[0]
    if (!group) return
    selectedGroupId.value = group.id
  }
  try {
    const content = await readDroppedFile(file)
    const safeName = file.name.replace(/[\\/:*?"<>|]/g, '_')
    const existing = group.files.find((f) => f.name === safeName)
    const fileNode: MdFileNode = existing ?? { id: genId('f-'), name: safeName, file: safeName }
    if (!existing) group.files.push(fileNode)
    await sendMd('MdSaveFile', { file: fileNode.file, content })
    await saveTree()
    expandedGroups.value = new Set(expandedGroups.value).add(group.id)
    await openFile(group, fileNode)
    $alert.info(t('Enc.Alert.ImportOk'), `已保存到分组「${group.name}」`)
  } catch (err: any) {
    $alert.error(t('Enc.Alert.ImportFailed'), err.message)
  }
}

// ── 右键菜单 ──

/**
 * 贴边校正：菜单是 `position: fixed` 且按鼠标坐标定位，靠右下边缘右键时会超出窗口。
 * 打开后量一次实际尺寸再夹回可视区（对四种形态都生效）。
 */
function clampMenuPosition(): void {
  nextTick(() => {
    const el = menuEl.value
    if (!el || !contextMenu.value.show) return
    const rect = el.getBoundingClientRect()
    const margin = 8
    const maxX = Math.max(margin, window.innerWidth - rect.width - margin)
    const maxY = Math.max(margin, window.innerHeight - rect.height - margin)
    const x = Math.min(contextMenu.value.x, maxX)
    const y = Math.min(contextMenu.value.y, maxY)
    if (x !== contextMenu.value.x || y !== contextMenu.value.y) {
      contextMenu.value = { ...contextMenu.value, x, y }
    }
  })
}

function onTreeRootContextMenu(e: MouseEvent): void {
  contextMenu.value = { show: true, x: e.clientX, y: e.clientY, kind: 'root' }
  clampMenuPosition()
}

function onGroupContextMenu(e: MouseEvent, group: MdGroupNode): void {
  selectedGroupId.value = group.id
  contextMenu.value = { show: true, x: e.clientX, y: e.clientY, kind: 'group', group }
  clampMenuPosition()
}

function onFileContextMenu(e: MouseEvent, group: MdGroupNode, file: MdFileNode): void {
  selectedGroupId.value = group.id
  contextMenu.value = { show: true, x: e.clientX, y: e.clientY, kind: 'file', group, file }
  clampMenuPosition()
}

// ── 文本视图右键菜单（2026-10-09）：预览 / 编辑 / 源码 ──

/** 是否可编辑 —— 预览是只读渲染视图（`v-html`），撤销/剪切/粘贴/删除一律置灰 */
const ctxEditable = computed(() => contextMenu.value.kind === 'editor' && contextMenu.value.view !== 'preview')
/** 右键时是否已有选中文本（剪切 / 复制用） */
const ctxHasSelection = computed(() => !!contextMenu.value.hasSelection)
/** 剪切：既要可编辑、也要有选中 —— 与 Windows 的置灰口径一致 */
const ctxCanCut = computed(() => ctxEditable.value && ctxHasSelection.value)

/** 当前视图里是否有选中文本（textarea 看 selectionStart/End，其余看 DOM 选区） */
function hasTextSelection(view: OpenFileMode): boolean {
  if (view !== 'preview') {
    const ta = mdTextareaRef.value
    if (ta) return ta.selectionStart !== ta.selectionEnd
  }
  const sel = window.getSelection()
  return !!sel && sel.toString().length > 0
}

function onViewContextMenu(e: MouseEvent, view: OpenFileMode): void {
  ctxTarget = (e.currentTarget as HTMLElement) || null
  contextMenu.value = {
    show: true, x: e.clientX, y: e.clientY, kind: 'editor', view,
    hasSelection: hasTextSelection(view),
  }
  clampMenuPosition()
}

/** 当前选中文本（textarea 取自身选区；预览/富文本取 DOM 选区） */
function ctxSelectedText(): string {
  if (contextMenu.value.view !== 'preview') {
    const ta = mdTextareaRef.value
    if (ta) return ta.value.slice(ta.selectionStart ?? 0, ta.selectionEnd ?? 0)
  }
  return window.getSelection()?.toString() || ''
}

/**
 * 把焦点还给刚右键的那个编辑器。
 * **不是可有可无**：contenteditable 一旦失焦，选区就没了 —— 菜单项上的
 * `@mousedown.prevent` 已经避免失焦，这里再兜一次（textarea 重新聚焦会恢复原选区）。
 */
function focusCtxTarget(): void {
  const el = ctxTarget
  if (el && el.isConnected && (el.tagName === 'TEXTAREA' || el.isContentEditable)) {
    el.focus()
    return
  }
  if (editorRef.value) editorRef.value.focus()
  else mdTextareaRef.value?.focus()
}

/** textarea 直接改值后必须补一个 input 事件，否则 v-model / dirty 标记不跟上 */
function syncTextarea(ta: HTMLTextAreaElement, value: string, caret: number): void {
  ta.value = value
  ta.selectionStart = ta.selectionEnd = caret
  ta.dispatchEvent(new Event('input', { bubbles: true }))
}

/** 删除当前选区（原生 delete/cut 不可用时的兜底） */
function removeSelection(): void {
  const ta = mdTextareaRef.value
  if (ta) {
    const s = ta.selectionStart ?? 0
    const e = ta.selectionEnd ?? s
    syncTextarea(ta, ta.value.slice(0, s) + ta.value.slice(e), s)
    return
  }
  window.getSelection()?.deleteFromDocument()
  if (editorRef.value) onEditorInput()
}

/** 光标处插入文本（textarea 走 splice；富文本走 insertText，保留原有撤销栈） */
function insertTextAtCaret(text: string): void {
  const ta = mdTextareaRef.value
  if (ta) {
    const s = ta.selectionStart ?? ta.value.length
    const e = ta.selectionEnd ?? s
    syncTextarea(ta, ta.value.slice(0, s) + text + ta.value.slice(e), s + text.length)
    return
  }
  document.execCommand('insertText', false, text)
  if (editorRef.value) onEditorInput()
}

/** 无选区时按「删除」＝删掉光标右侧一个字符（Windows 语义） */
function deleteForwardOne(): void {
  const ta = mdTextareaRef.value
  if (ta) {
    const s = ta.selectionStart ?? 0
    if (s >= ta.value.length) return
    syncTextarea(ta, ta.value.slice(0, s) + ta.value.slice(s + 1), s)
    return
  }
  // 富文本：forwardDelete 的支持因 Chromium 版本而异，失败就退回一次退格
  if (!document.execCommand('forwardDelete')) document.execCommand('delete')
  if (editorRef.value) onEditorInput()
}

/** 预览（只读）里的「全选」：选中整块渲染结果，方便整段复制 */
function selectAllInPreview(): void {
  const host = document.querySelector('.md-content-body .md-preview') as HTMLElement | null
  if (!host) return
  const range = document.createRange()
  range.selectNodeContents(host)
  const sel = window.getSelection()
  sel?.removeAllRanges()
  sel?.addRange(range)
}

async function ctxUndo(): Promise<void> {
  const editable = ctxEditable.value
  closeContextMenu()
  if (!editable) return
  focusCtxTarget()
  // 原生撤销栈（textarea / contenteditable 都支持），比自己维护 history 可靠
  document.execCommand('undo')
}

async function ctxCopy(): Promise<void> {
  const view = contextMenu.value.view
  const text = ctxSelectedText()
  closeContextMenu()
  if (!text) return
  if (view !== 'preview') {
    focusCtxTarget()
    if (document.execCommand('copy')) return
  }
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    $alert.error(t('common.error'), t('common.copyFailed'))
  }
}

async function ctxCut(): Promise<void> {
  const editable = ctxEditable.value
  const text = ctxSelectedText()
  closeContextMenu()
  if (!editable || !text) return
  focusCtxTarget()
  if (document.execCommand('cut')) return
  try {
    await navigator.clipboard.writeText(text)
    removeSelection()
  } catch {
    $alert.error(t('common.error'), t('common.copyFailed'))
  }
}

async function ctxPaste(): Promise<void> {
  const editable = ctxEditable.value
  closeContextMenu()
  if (!editable) return
  let text = ''
  try {
    text = await navigator.clipboard.readText()
  } catch {
    $alert.error(t('common.error'), t('common.pasteFailed'))
    return
  }
  if (!text) return
  focusCtxTarget()
  insertTextAtCaret(text)
}

async function ctxDelete(): Promise<void> {
  const editable = ctxEditable.value
  const hasSel = ctxHasSelection.value
  closeContextMenu()
  if (!editable) return
  focusCtxTarget()
  if (hasSel && document.execCommand('delete')) return
  deleteForwardOne()
}

function ctxSelectAll(): void {
  const view = contextMenu.value.view
  closeContextMenu()
  if (view === 'preview') {
    selectAllInPreview()
    return
  }
  focusCtxTarget()
  const ta = mdTextareaRef.value
  if (ta) ta.select()
  else document.execCommand('selectAll')
}

function closeContextMenu(): void {
  contextMenu.value.show = false
  moveSubmenu.value = null
}

function onGlobalMouseDown(e: MouseEvent): void {
  if (!contextMenu.value.show) return
  const target = e.target as HTMLElement | null
  if (target && target.closest('.md-context-menu')) return
  closeContextMenu()
}

function openMoveSubmenu(group?: MdGroupNode, file?: MdFileNode): void {
  if (group && file) moveSubmenu.value = { group, file }
}

async function doMoveFile(targetGroupId: string): Promise<void> {
  const mv = moveSubmenu.value
  if (!mv) return
  const target = tree.value.groups.find((g) => g.id === targetGroupId)
  if (!target) return
  const srcIdx = mv.group.files.findIndex((f) => f.id === mv.file.id)
  if (srcIdx >= 0) mv.group.files.splice(srcIdx, 1)
  target.files.push(mv.file)
  closeContextMenu()
  await saveTree()
}

async function newGroup(): Promise<void> {
  closeContextMenu()
  const name = await promptValue(t('common.newGroup'), t('Enc.Ph.GroupName'))
  if (!name) return
  tree.value.groups.push({ id: genId('g-'), name, files: [] })
  await saveTree()
}

async function newMarkdown(): Promise<void> {
  closeContextMenu()
  const group = contextMenu.value.group
  if (!group) return
  const name = await promptValue(t('Enc.Action.NewMarkdown'), t('Enc.Ph.FileName'))
  if (!name) return
  const safeName = name.endsWith('.md') ? name : name + '.md'
  const fileNode: MdFileNode = { id: genId('f-'), name: safeName, file: safeName }
  group.files.push(fileNode)
  await sendMd('MdSaveFile', { file: safeName, content: '# ' + safeName.replace(/\.md$/i, '') + '\n' })
  await saveTree()
  expandedGroups.value = new Set(expandedGroups.value).add(group.id)
  await openFile(group, fileNode)
}

async function renameGroup(): Promise<void> {
  const group = contextMenu.value.group
  if (!group) return
  const name = await promptValue(t('Enc.Action.RenameGroup'), t('Enc.Ph.NewGroupName'), group.name)
  if (!name) return
  group.name = name
  await saveTree()
}

async function deleteGroup(): Promise<void> {
  const group = contextMenu.value.group
  if (!group) return
  const idx = tree.value.groups.findIndex((g) => g.id === group.id)
  if (idx >= 0) tree.value.groups.splice(idx, 1)
  closeContextMenu()
  await saveTree()
}

async function renameFile(): Promise<void> {
  const ctx = contextMenu.value
  if (!ctx.file) return
  const name = await promptValue(t('Enc.Action.RenameFile'), t('Enc.Ph.NewFileName'), ctx.file.name)
  if (!name) return
  const safeName = name.replace(/[\\/:*?"<>|]/g, '_')
  const oldFile = ctx.file.file
  if (oldFile !== safeName) {
    const content = await loadFileContentPromise(oldFile)
    await sendMd('MdSaveFile', { file: safeName, content })
    await sendMd('MdDeleteFile', { file: oldFile })
  }
  ctx.file.name = safeName
  ctx.file.file = safeName
  closeContextMenu()
  await saveTree()
}

async function setHosts(): Promise<void> {
  const ctx = contextMenu.value
  if (!ctx.file) return
  closeContextMenu()
  const ok = await promptConfirm(t('Enc.Action.SetAsHosts'), `确定把「${ctx.file.name}」的内容写入系统 HOSTS 文件吗？\n此操作会覆盖当前系统 hosts。`)
  if (!ok) return
  const content = (openFiles.value.find((f) => f.id === ctx.file!.id)?.content) ?? (await loadFileContentPromise(ctx.file.file))
  const res = await window.api?.setSystemHosts?.(content)
  if (res?.ok) $alert.info(t('Enc.Alert.HostsWritten'), res.path)
  else $alert.error(t('Enc.Alert.HostsWriteFailed'), `${res?.error ?? '未知错误'}\n路径：${res?.path ?? ''}\n可能需要管理员权限。`)
}

async function deleteFile(): Promise<void> {
  const ctx = contextMenu.value
  if (!ctx.group || !ctx.file) return
  const idx = ctx.group.files.findIndex((f) => f.id === ctx.file!.id)
  if (idx >= 0) ctx.group.files.splice(idx, 1)
  await sendMd('MdDeleteFile', { file: ctx.file.file })
  openFiles.value = openFiles.value.filter((f) => f.id !== ctx.file!.id)
  if (activeFileId.value === ctx.file!.id) {
    activeFileId.value = openFiles.value[0]?.id ?? ''
  }
  closeContextMenu()
  await saveTree()
}

// ── 输入对话框 ──
function promptValue(title: string, placeholder: string, initial = ''): Promise<string | null> {
  return new Promise((resolve) => {
    dialog.value = { show: true, mode: 'input', title, placeholder, message: '', value: initial, resolve }
  })
}

function promptConfirm(title: string, message: string): Promise<boolean> {
  return new Promise((resolve) => {
    dialog.value = { show: true, mode: 'confirm', title, placeholder: '', message, value: '', resolve: (v) => resolve(v === 'confirm') }
  })
}

function closeDialog(): void {
  dialog.value.resolve?.(null)
  dialog.value = { show: false, mode: 'input', title: '', placeholder: '', message: '', value: '', resolve: null }
}

function confirmDialog(): void {
  const cb = dialog.value.resolve
  if (dialog.value.mode === 'confirm') cb?.('confirm')
  else {
    const v = dialog.value.value.trim()
    cb?.(v || null)
  }
  dialog.value = { show: false, mode: 'input', title: '', placeholder: '', message: '', value: '', resolve: null }
}

// ── Markdown 轻量渲染 ──
function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function renderInline(s: string): string {
  s = escapeHtml(s)
  s = s.replace(/`([^`]+)`/g, '<code>$1</code>')
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>')
  s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, '<img alt="$1" src="$2">')
  s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, '<a href="$2" target="_blank">$1</a>')
  return s
}

function renderMarkdown(md: string): string {
  const lines = md.replace(/\r\n/g, '\n').split('\n')
  const html: string[] = []
  let inCode = false
  let codeBuf: string[] = []
  const flushCode = (): void => {
    if (codeBuf.length) {
      html.push('<pre><code>' + escapeHtml(codeBuf.join('\n')) + '</code></pre>')
      codeBuf = []
    }
  }

  for (const line of lines) {
    if (line.trim().startsWith('```')) {
      if (inCode) { flushCode(); inCode = false } else inCode = true
      continue
    }
    if (inCode) { codeBuf.push(line); continue }
    const t = line.trim()
    if (!t) { flushCode(); continue }
    const h = t.match(/^(#{1,6})\s+(.*)$/)
    if (h) { html.push(`<h${h[1].length}>${renderInline(h[2])}</h${h[1].length}>`); continue }
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(t)) { html.push('<hr>'); continue }
    if (t.startsWith('>')) { html.push('<blockquote>' + renderInline(t.replace(/^>\s?/, '')) + '</blockquote>'); continue }
    if (/^[-*+]\s+/.test(t)) { html.push('<ul><li>' + renderInline(t.replace(/^[-*+]\s+/, '')) + '</li></ul>'); continue }
    if (/^\d+\.\s+/.test(t)) { html.push('<ol><li>' + renderInline(t.replace(/^\d+\.\s+/, '')) + '</li></ol>'); continue }
    html.push('<p>' + renderInline(line) + '</p>')
  }
  flushCode()
  return html.join('\n')
}

// ── HTML → Markdown ──
function htmlToMarkdown(html: string): string {
  const doc = new DOMParser().parseFromString(html, 'text/html')
  return elementToMarkdown(doc.body).trim()
}

function nodeToMarkdown(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent || ''
  if (node.nodeType === Node.ELEMENT_NODE) return elementToMarkdown(node as Element)
  return ''
}

function elementToMarkdown(el: Element): string {
  const tag = el.tagName.toLowerCase()
  const childText = Array.from(el.childNodes).map(nodeToMarkdown).join('')
  switch (tag) {
    case 'h1': return '# ' + childText.trim() + '\n'
    case 'h2': return '## ' + childText.trim() + '\n'
    case 'h3': return '### ' + childText.trim() + '\n'
    case 'h4': return '#### ' + childText.trim() + '\n'
    case 'h5': return '##### ' + childText.trim() + '\n'
    case 'h6': return '###### ' + childText.trim() + '\n'
    case 'strong': case 'b': return '**' + childText + '**'
    case 'em': case 'i': return '*' + childText + '*'
    case 'code': return '`' + childText + '`'
    case 'pre': {
      // 代码块内容：若内部是 <code>，取其文本并把 <br> 转成换行，避免被当作行内代码加反引号
      const codeEl = el.querySelector('code')
      let inner = childText
      if (codeEl) {
        inner = Array.from(codeEl.childNodes).map((n) => {
          if (n.nodeType === Node.ELEMENT_NODE && (n as Element).tagName.toLowerCase() === 'br') return '\n'
          return nodeToMarkdown(n)
        }).join('')
      }
      return '```\n' + inner.replace(/\n$/, '') + '\n```\n'
    }
    case 'a': return '[' + childText + '](' + (el.getAttribute('href') || '') + ')'
    case 'img': return '![' + (el.getAttribute('alt') || '') + '](' + (el.getAttribute('src') || '') + ')'
    case 'ul': return listItemsToMarkdown(el, false)
    case 'ol': return listItemsToMarkdown(el, true)
    case 'blockquote': return '> ' + childText.replace(/\n/g, '\n> ') + '\n'
    case 'hr': return '---\n'
    case 'br': return '\n'
    case 'p': return childText + '\n\n'
    case 'div': return childText + '\n'
    case 'li': return childText
    default: return childText
  }
}

function listItemsToMarkdown(listEl: Element, ordered: boolean): string {
  const items = Array.from(listEl.children).filter((c) => c.tagName.toLowerCase() === 'li')
  return items.map((li, i) => {
    const content = Array.from(li.childNodes).map(nodeToMarkdown).join('').trim()
    return ordered ? `${i + 1}. ${content}` : `- ${content}`
  }).join('\n') + '\n'
}

// ── TCP 接收 ──
function onTcpReceive(): void {
  unsubscribeTcp = tcpBus.on('MdRender', (_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: any) => {
    const msg = decodeData(data)
    if (!msg) return
    switch (msg.CommandA) {
      case 'MdTreeData': {
        const t = (msg.Data ?? {}) as MdTree
        tree.value = { version: t.version || 1, groups: t.groups || [] }
        if (tree.value.groups.length) {
          if (!selectedGroupId.value || !tree.value.groups.find((g) => g.id === selectedGroupId.value)) {
            selectedGroupId.value = tree.value.groups[0].id
          }
          expandedGroups.value = new Set(tree.value.groups.map((g) => g.id))
        }
        break
      }
      case 'MdFileData': {
        const d = msg.Data ?? {}
        if (typeof d.content === 'string' && typeof d.file === 'string') {
          const f = openFiles.value.find((x) => x.file.file === d.file)
          if (f) f.content = d.content
        }
        break
      }
      case 'MdSaveResult': {
        if (msg.Data?.ok === false) statusTip(t('common.saveFailedColon') + (msg.Data?.error ?? t('common.unknownError')))
        break
      }
    }
  })
}

// ── 快捷键 / 自动保存 ──
function onKeydown(e: KeyboardEvent): void {
  // Esc 收起右键菜单（2026-10-09：此前只能靠点别处关掉）
  if (e.key === 'Escape' && contextMenu.value.show) {
    closeContextMenu()
    return
  }
  if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'S')) {
    e.preventDefault()
    const f = activeFile.value
    if (f) saveFile(f)
  }
}

function onAutoSave(): void {
  if (!autoSaveEnabled.value) return
  const dirtyFiles = openFiles.value.filter((f) => f.dirty)
  if (dirtyFiles.length) saveAllDirty()
}

// 切换文件时：旧文件编辑模式内容先同步回 content，再初始化新文件编辑模式
watch(activeFileId, (_newId, oldId) => {
  const oldFile = openFiles.value.find((f) => f.id === oldId)
  if (oldFile && oldFile.mode === 'edit' && editorRef.value) {
    oldFile.content = htmlToMarkdown(editorRef.value.innerHTML)
  }
  const f = activeFile.value
  if (f && f.mode === 'edit') {
    nextTick(() => {
      if (editorRef.value) editorRef.value.innerHTML = renderMarkdown(f.content)
    })
  }
})

onMounted(() => {
  onTcpReceive()
  loadTree()
  window.addEventListener('mousemove', onResizeMove)
  window.addEventListener('mouseup', stopResize)
  window.addEventListener('mousedown', onGlobalMouseDown)
  window.addEventListener('keydown', onKeydown)
  autoSaveTimer = setInterval(onAutoSave, 60 * 1000)
})

onBeforeUnmount(() => {
  unsubscribeTcp?.()
  if (autoSaveTimer) clearInterval(autoSaveTimer)
  window.removeEventListener('mousemove', onResizeMove)
  window.removeEventListener('mouseup', stopResize)
  window.removeEventListener('mousedown', onGlobalMouseDown)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<style scoped>
.md-render-panel {
  flex: 1;
  min-height: 0;
  display: flex;
  margin: 8px;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  overflow: hidden;
  background: #ffffff;
}

/* ── 左侧树形框 ── */
.md-tree {
  position: relative;
  min-width: 0;
  display: flex;
  flex-direction: column;
  border-right: 1px solid #e5e7eb;
  background: #fafafa;
  transition: width .15s ease;
}

.md-tree-topbar {
  height: 32px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 6px 0 10px;
  border-bottom: 1px solid #e5e7eb;
  background: #fafafa;
  flex-shrink: 0;
}

.md-autosave-toggle {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #6b7280;
  cursor: pointer;
  user-select: none;
}

.md-autosave-toggle input {
  margin: 0;
}

.md-tree-collapse {
  width: 22px;
  height: 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid transparent;
  border-radius: 6px;
  background: transparent;
  color: #9ca3af;
  cursor: pointer;
}

.md-tree-collapse:hover {
  background: #eef2f7;
  color: #4b5563;
}

.md-tree-collapse svg {
  width: 16px;
  height: 16px;
}

.md-tree-body {
  flex: 1;
  overflow: auto;
  padding: 8px 6px 12px;
}

.md-tree-body::-webkit-scrollbar { width: 8px; }
.md-tree-body::-webkit-scrollbar-thumb { background: #d1d5db; border-radius: 6px; }
.md-tree-body::-webkit-scrollbar-thumb:hover { background: #9ca3af; }
.md-tree-body::-webkit-scrollbar-track { background: transparent; }

.md-group { margin-bottom: 2px; border-radius: 6px; }
.md-group--selected { background: #eff6ff; }

.md-group-header {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 5px 6px;
  cursor: pointer;
  border-radius: 6px;
  user-select: none;
}

.md-group-header:hover { background: #eef2f7; }
.md-fold-icon { width: 12px; color: #9ca3af; flex-shrink: 0; }
.md-icon { width: 16px; height: 16px; flex-shrink: 0; }
.md-icon--folder { color: #f59e0b; }
.md-icon--file { color: #6b7280; }

.md-group-name {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: #374151;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.md-group-count {
  flex-shrink: 0;
  font-size: 11px;
  color: #9ca3af;
  background: #e5e7eb;
  border-radius: 999px;
  padding: 0 6px;
}

.md-group-files { padding-left: 20px; }

.md-file {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 6px;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  color: #4b5563;
  user-select: none;
}

.md-file:hover { background: #eef2f7; }
.md-file--active { background: #dbeafe; color: #1d4ed8; }

.md-file-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 未保存红点 */
.md-dirty-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #ef4444;
  flex-shrink: 0;
}

.md-file-empty,
.md-tree-empty {
  padding: 8px;
  font-size: 12px;
  color: #9ca3af;
  text-align: center;
}

/* ── 分隔条 ── */
.md-splitter {
  width: 4px;
  cursor: col-resize;
  background: #e5e7eb;
  transition: background .15s ease, width .15s ease;
  position: relative;
  flex-shrink: 0;
}

.md-splitter:hover { background: #3b82f6; }

.md-splitter--collapsed {
  width: 18px;
  cursor: pointer;
  background: #f3f4f6;
  display: flex;
  align-items: center;
  justify-content: center;
}

.md-splitter-expand {
  border: none;
  background: transparent;
  color: #6b7280;
  cursor: pointer;
  width: 18px;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.md-splitter-expand:hover { background: #e5e7eb; color: #1d4ed8; }
.md-splitter-expand svg { width: 14px; height: 14px; }

/* ── 右侧内容 ── */
.md-content {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

/* 多文件 tab 栏 */
.md-content-tabs {
  display: flex;
  align-items: flex-end;
  gap: 2px;
  padding: 4px 8px 0;
  background: #f3f4f6;
  border-bottom: 1px solid #e5e7eb;
  overflow-x: auto;
  flex-shrink: 0;
}

.md-content-tabs::-webkit-scrollbar { height: 6px; }
.md-content-tabs::-webkit-scrollbar-thumb { background: #d1d5db; border-radius: 6px; }

.md-tab {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 8px 5px 12px;
  border: 1px solid #e5e7eb;
  border-bottom: none;
  border-radius: 7px 7px 0 0;
  background: #ffffff;
  color: #6b7280;
  cursor: pointer;
  font-size: 12px;
  max-width: 180px;
  user-select: none;
}

.md-tab--active {
  background: #ffffff;
  color: #1d4ed8;
  border-bottom: 1px solid #ffffff;
  font-weight: 600;
}

.md-tab-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.md-tab-close {
  border: none;
  background: transparent;
  color: #9ca3af;
  cursor: pointer;
  font-size: 12px;
  padding: 0 2px;
}

.md-tab-close:hover { color: #ef4444; }

.md-content-header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid #e5e7eb;
}

.md-content-title {
  font-size: 13px;
  font-weight: 600;
  color: #374151;
  margin-right: auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.md-content-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* ── Markdown 工具栏 ── */
.md-toolbar {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 6px 10px;
  border-bottom: 1px solid #e5e7eb;
  background: #fafafa;
  flex-wrap: wrap;
}

.md-tool-btn {
  height: 26px;
  padding: 0 8px;
  border: 1px solid transparent;
  border-radius: 5px;
  background: transparent;
  color: #4b5563;
  cursor: pointer;
  font-size: 12px;
}

.md-tool-btn:hover { background: #eef2f7; }
.md-tool-btn--strong { font-weight: 700; }
.md-tool-btn--em { font-style: italic; }

.md-tool-sep {
  width: 1px;
  height: 18px;
  background: #e5e7eb;
  margin: 0 4px;
}

/* ── 编辑器与预览 ── */
.md-editor {
  flex: 1;
  width: 100%;
  border: none;
  outline: none;
  resize: none;
  padding: 12px 14px;
  font-family: Consolas, Menlo, monospace;
  font-size: 13px;
  line-height: 1.6;
  box-sizing: border-box;
}

.md-editor--source {
  color: #111827;
  background: #fafafa;
}

.md-editor::-webkit-scrollbar { width: 10px; }
.md-editor::-webkit-scrollbar-thumb { background: #d1d5db; border-radius: 8px; border: 2px solid transparent; background-clip: content-box; }
.md-editor::-webkit-scrollbar-thumb:hover { background: #9ca3af; background-clip: content-box; }
.md-editor::-webkit-scrollbar-track { background: transparent; }

.md-editor-content {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 18px;
  line-height: 1.7;
  color: #111827;
  font-size: 14px;
  outline: none;
  box-sizing: border-box;
}

.md-editor-content:focus { box-shadow: inset 0 0 0 2px rgba(59, 130, 246, .12); }

.md-editor-content::-webkit-scrollbar { width: 10px; }
.md-editor-content::-webkit-scrollbar-thumb { background: #d1d5db; border-radius: 8px; border: 2px solid transparent; background-clip: content-box; }
.md-editor-content::-webkit-scrollbar-thumb:hover { background: #9ca3af; background-clip: content-box; }
.md-editor-content::-webkit-scrollbar-track { background: transparent; }

.md-editor-content :deep(h1), .md-editor-content :deep(h2), .md-editor-content :deep(h3),
.md-editor-content :deep(h4), .md-editor-content :deep(h5), .md-editor-content :deep(h6) {
  margin: 16px 0 8px;
  line-height: 1.3;
}

.md-editor-content :deep(h1) { font-size: 24px; }
.md-editor-content :deep(h2) { font-size: 20px; }
.md-editor-content :deep(h3) { font-size: 17px; }
.md-editor-content :deep(pre) { background: #f3f4f6; border-radius: 6px; padding: 12px; overflow: auto; }
.md-editor-content :deep(code) { background: #f3f4f6; border-radius: 4px; padding: 2px 4px; font-family: Consolas, Menlo, monospace; font-size: 13px; }
.md-editor-content :deep(blockquote) { border-left: 3px solid #d1d5db; padding-left: 12px; color: #6b7280; margin: 8px 0; }
.md-editor-content :deep(img) { max-width: 100%; }
.md-editor-content :deep(hr) { border: none; border-top: 1px solid #e5e7eb; margin: 16px 0; }

.md-preview {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 18px;
  line-height: 1.7;
  color: #111827;
  font-size: 14px;
}

.md-preview::-webkit-scrollbar { width: 10px; }
.md-preview::-webkit-scrollbar-thumb { background: #d1d5db; border-radius: 8px; border: 2px solid transparent; background-clip: content-box; }
.md-preview::-webkit-scrollbar-thumb:hover { background: #9ca3af; background-clip: content-box; }
.md-preview::-webkit-scrollbar-track { background: transparent; }

.md-preview :deep(h1), .md-preview :deep(h2), .md-preview :deep(h3),
.md-preview :deep(h4), .md-preview :deep(h5), .md-preview :deep(h6) {
  margin: 16px 0 8px;
  line-height: 1.3;
}

.md-preview :deep(h1) { font-size: 24px; }
.md-preview :deep(h2) { font-size: 20px; }
.md-preview :deep(h3) { font-size: 17px; }
.md-preview :deep(pre) { background: #f3f4f6; border-radius: 6px; padding: 12px; overflow: auto; }
.md-preview :deep(code) { background: #f3f4f6; border-radius: 4px; padding: 2px 4px; font-family: Consolas, Menlo, monospace; font-size: 13px; }
.md-preview :deep(blockquote) { border-left: 3px solid #d1d5db; padding-left: 12px; color: #6b7280; margin: 8px 0; }
.md-preview :deep(img) { max-width: 100%; }
.md-preview :deep(hr) { border: none; border-top: 1px solid #e5e7eb; margin: 16px 0; }

.md-preview--plain pre {
  white-space: pre-wrap;
  font-family: Consolas, Menlo, monospace;
  font-size: 13px;
}

.md-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  color: #9ca3af;
  gap: 8px;
}

.md-empty-icon { font-size: 40px; }
.md-empty-tip { font-size: 12px; }

/* ── 按钮 ── */
.md-mini-btn {
  padding: 4px 10px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  background: #ffffff;
  color: #374151;
  cursor: pointer;
  font-size: 12px;
}

.md-mini-btn:hover { background: #f3f4f6; }
.md-mini-btn--primary { border-color: #3b82f6; color: #3b82f6; }
.md-mini-btn--active { border-color: #3b82f6; color: #3b82f6; background: #eff6ff; }

/* 未保存：保存按钮变红 */
.md-mini-btn--dirty {
  border-color: #ef4444;
  background: #ef4444;
  color: #ffffff;
}

.md-mini-btn--dirty:hover { background: #dc2626; }

/* ── 右键菜单 ── */
.md-context-menu {
  position: fixed;
  z-index: 99999;
  min-width: 150px;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.12);
  padding: 4px;
}

.md-menu-item {
  position: relative;
  display: flex;
  align-items: center;
  padding: 7px 12px;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  color: #374151;
  white-space: nowrap;
}

.md-menu-item:hover { background: #f3f4f6; }
.md-menu-item--danger { color: #dc2626; }
.md-menu-item--danger:hover { background: #fef2f2; }

.md-menu-arrow { margin-left: auto; color: #9ca3af; font-size: 12px; }
.md-menu-divider { height: 1px; background: #e5e7eb; margin: 4px 0; }

/* ── 文本视图菜单（2026-10-09）：图标 + 快捷键右对齐列 + 置灰态 ── */
.md-context-menu--editor { min-width: 208px; padding: 5px; }

.md-menu-tip {
  padding: 5px 10px 6px;
  font-size: 11.5px;
  line-height: 1.5;
  color: #9ca3af;
  white-space: nowrap;
}

.md-menu-icon {
  width: 14px;
  height: 14px;
  flex: 0 0 auto;
  margin-right: 9px;
  color: #6b7280;
}

.md-menu-item:hover .md-menu-icon { color: #1d4ed8; }

.md-menu-key {
  margin-left: auto;
  padding-left: 26px;
  color: #9ca3af;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  letter-spacing: .2px;
}

.md-menu-item--disabled { color: #c2c8d0; cursor: default; }
.md-menu-item--disabled:hover { background: transparent; }
.md-menu-item--disabled .md-menu-icon { color: #d5dae1; }
.md-menu-item--disabled .md-menu-key { color: #d5dae1; }

.md-submenu {
  position: absolute;
  left: 100%;
  top: -5px;
  min-width: 140px;
  max-height: 280px;
  overflow: auto;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.12);
  padding: 4px;
}

.md-submenu::-webkit-scrollbar { width: 8px; }
.md-submenu::-webkit-scrollbar-thumb { background: #d1d5db; border-radius: 6px; }
.md-submenu-empty { padding: 8px 12px; font-size: 12px; color: #9ca3af; }

/* ── 对话框 ── */
.md-dialog-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.25);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100000;
}

.md-dialog {
  width: 320px;
  background: #ffffff;
  border-radius: 10px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.18);
}

.md-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  border-bottom: 1px solid #e5e7eb;
  font-size: 14px;
  color: #111827;
}

.md-dialog-close { border: none; background: none; cursor: pointer; color: #6b7280; font-size: 16px; }
.md-dialog-body { padding: 14px; }

.md-dialog-input {
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  outline: none;
  box-sizing: border-box;
}

.md-dialog-input:focus { border-color: #3b82f6; }

.md-dialog-message {
  font-size: 13px;
  color: #374151;
  line-height: 1.6;
  white-space: pre-wrap;
}

.md-dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px 14px;
  border-top: 1px solid #e5e7eb;
}
</style>
