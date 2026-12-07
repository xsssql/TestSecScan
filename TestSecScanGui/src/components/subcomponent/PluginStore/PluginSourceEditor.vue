<!--
  插件源码编辑面板（内嵌于 PluginStorePanel，位于「插件编辑」之后）
  - 2026-09-26 大整合：原「插件编辑」面板（基本信息/插件详情页/插件配置）全部并入本面板。
  - 2026-09-26 调整（用户要求）：四个功能 tab（基本信息/插件详情页/插件配置/源码文件）
    从左侧栏移到面板顶部**一排**（不换行，放不下省略号截断）；
    左侧栏只在源码视图显示（目标切换 + 文件树），表单视图整行让给表单。
  - 2026-09-27 调整（用户要求）：
    1) 目标切换（GUI/控制器/扫描节点/AiAgent）从左侧树移出，放到「源码文件」tab 下方一行（仅源码视图显示）；
    2) 构建控件（源码语言/上传构建并签名/上传WASM签名）移到工具栏「返回」按钮后方，
       仅 源码文件 tab 且非 GUI 目标显示（选中 GUI 时隐藏）；
    3) 「构建历史」从右侧子 tab 提升为顶部功能 tab（源码文件右侧），整页显示；
       右侧 源码/构建历史 子 tab 行移除。
  - 2026-11-07（用户要求）：「构建并签名(公开)」按钮删除——公开构建产物带平台密钥签名，
    存在被伪造"官方签名"插件的攻击面；控制器 isPublic 强制 0，服务端对 plugin: 任务跳过
    平台签名。同日服务端修复：tinygo 构建失败回退原生 go（goroutine 源码编译报错）、
    私有构建读取 //tss:buildmode/目标默认 buildmode（此前 scan 目标产出 command 形态产物）。
  - 2026-09-27 二轮（用户要求）：
    4) 构建说明文字不再单独占位，改为「上传构建并签名(私有/公开)」按钮的 title 气泡提示；
    5) 「点击左侧文件查看源码（懒加载）」占位文案删除（仅在已打开文件时于工具栏右侧显示路径）；
    6) 全屏/保存 移到代码编辑区顶部行右上角常驻（文件 tab 列表可横向滚动，与按钮组并排）。
  - 目标切换：gui / ctl / scan / aiagent（源码全部存在控制器上，pluginTargetDirName 原样支持）；
  - 文件树懒加载：展开目录时才请求该目录第一层条目（GetPluginDetail dir/listRoot）；
  - CodeMirror 按扩展名高亮 + Ctrl+S 保存（GetPluginDetail 读内容 / SavePluginDetail 写回）。
-->
<template>
  <div ref="panelRef" class="ps-editor-panel" :class="{ 'ps-source-expanded': expanded }">
    <!-- 工具栏：返回 + 构建控件（仅 源码文件 tab 且非 GUI 目标显示）。
         2026-09-27 二轮（用户要求）：构建说明不再单独占位，改为按钮 title 气泡提示；
         「点击左侧文件查看源码（懒加载）」占位删除（仅在已打开文件时显示路径）；
         全屏/保存 移到下方代码编辑区右上角 -->
    <div class="ps-editor-toolbar">
      <button class="ps-btn" @click="emit('back')">{{ $t('PluginSrc.Action.Back') }}</button>
      <!-- 编辑语言（2026-09-27 用户要求）：切到「基本信息 / 插件详情页」时，在返回按钮后给一个语言下拉框。
           语言清单与「关于 → 软件语言」同源（主进程 i18nList()：语言目录里放了哪个 json 就有哪种语言），
           默认取当前软件语言；选中的语言决定这两个页签**编辑/保存哪一份**文案
           （info.yaml 的 languages.<lang>.name/description 与 details.<lang>）。
           子页面（PluginDetailEditor）用 locale 标注在字段名后面，避免"改了英文却发现没生效"。 -->
      <label v-if="leftView === 'info' || leftView === 'details'" class="ps-edit-lang">
        <span>{{ $t('common.language') }}：</span>
        <select v-model="editLang" class="ps-edit-lang-select">
          <option v-for="l in langOptions" :key="l.code" :value="l.code">{{ l.label }}</option>
        </select>
      </label>
      <template v-if="leftView === 'source' && target !== 'gui'">
        <label class="ps-build-lang"><span>{{ $t('common.sourceLanguage') }}</span>
          <select v-model="buildLanguage" class="ps-build-lang-select">
            <option value="tinygo">TinyGo</option>
            <option value="go">go</option>
            <option value="rust">Rust</option>
            <option value="c">C</option>
            <option value="cpp">C++</option>
          </select>
        </label>
        <!-- 2026-11-07：「构建并签名(公开)」按钮已删除——公开构建产物会带平台密钥签名，
             恶意用户可拿它伪造"官方签名"的插件在其它部署冒充官方产物（控制器 isPublic
             强制 0 + 服务端对 plugin: 任务跳过平台签名）。插件签名只走控制器本地私钥。 -->
        <button class="ps-btn ps-btn-build" :title="$t('PluginBuild.Hint.SourceOnController')" :disabled="pluginBuilding" @click="openPluginBuild()">{{ pluginBuilding ? $t('VulnWasm.Status.Building') : $t('VulnWasm.Action.BuildSignPrivate') }}</button>
        <button class="ps-btn ps-btn-sign" @click="openPluginSign">{{ $t('VulnWasm.Action.UploadWasmSign') }}</button>
      </template>
      <span class="ps-spacer"></span>
      <span v-if="leftView === 'source' && activeFile" style="font-size:12px; color:#64748b;">{{ activeFile }}</span>
    </div>

    <!-- 当前插件 UUID 显示（源码均存储在控制器上） -->
    <div class="ps-uuid-row" style="display:flex;align-items:center;gap:8px;padding:6px 12px;border-bottom:1px solid #eef2f7;background:#fff;font-size:12px;flex-wrap:wrap;">
      <span style="font-weight:600;color:#334155;">{{ $t('PluginSrc.Field.Uuid') }}</span>
      <code style="color:#1d4ed8;background:#eff6ff;padding:2px 8px;border-radius:4px;">{{ props.plugin?.uuid }}</code>
      <span class="ps-spacer"></span>
      <span style="color:#64748b;">{{ $t('PluginSrc.Hint.SourceOnController') }}</span>
    </div>

    <!-- 功能 tab 行（2026-09-27 调整）：基本信息/插件详情页/插件配置/源码文件/构建历史 一排铺开，
         构建历史从右侧子 tab 提升为顶部功能 tab（源码文件右侧）。
         硬约束：不换行（nowrap），宽度不够时各 tab 均匀收窄、文字省略号截断 -->
    <div class="ps-func-tabs">
      <button class="ps-src-tab" :class="{ 'ps-src-tab-on': leftView === 'info' }" @click="switchView('info')">{{ $t('PluginStore.Editor.MetaTab') }}</button>
      <button class="ps-src-tab" :class="{ 'ps-src-tab-on': leftView === 'details' }" @click="switchView('details')">{{ $t('PluginStore.Editor.DetailsTab') }}</button>
      <button class="ps-src-tab" :class="{ 'ps-src-tab-on': leftView === 'config' }" @click="switchView('config')">{{ $t('common.pluginConfig') }}</button>
      <button class="ps-src-tab" :class="{ 'ps-src-tab-on': leftView === 'source' }" @click="switchView('source')">{{ $t('PluginStore.Editor.SourceTab') }}</button>
      <button class="ps-src-tab" :class="{ 'ps-src-tab-on': leftView === 'history' }" @click="switchView('history')">{{ $t('VulnWasm.Section.BuildHistory') }}</button>
    </div>

    <!-- 目标切换行（2026-09-27 从左侧栏移出，2026-09-26 曾在左侧树上方）：gui/ctl/scan/aiagent 一行，
         仅源码文件 tab 显示；上传构建时以当前选中目标为准（GUI 目标隐藏构建控件） -->
    <div v-if="leftView === 'source'" class="ps-target-bar">
      <button
          v-for="t in targets"
          :key="t"
          class="ps-src-tab ps-src-tab--sm"
          :class="{ 'ps-src-tab-on': target === t }"
          @click="switchTarget(t)"
      >{{ targetLabel(t) }}</button>
    </div>

    <div class="ps-editor-layout">
      <!-- 左侧栏（仅源码视图）：文件树（2026-09-27 调整：目标切换已移到源码文件 tab 下方一行）；表单/历史视图整行让给内容 -->
      <template v-if="leftView === 'source'">
        <div class="ps-side-panel" :style="{ width: treeWidth + 'px' }">
          <div class="ps-file-tree" @contextmenu.prevent="onTreeContextMenu">
            <div v-if="!fileTree.length && !treeLoading" class="ps-tree-empty">{{ $t('VulnWasm.Empty.NoSourceFiles') }}<br>{{ $t('PluginSrc.Empty.NoSource') }}</div>
            <PluginFileNode
                v-for="n in fileTree"
                :key="n.path"
                :node="n"
                :active="activeFile === n.path"
                :lazy="true"
                @select="selectFile"
                @expand="expandDir"
                @ctx="openTreeCtx($event, n)"
            />
          </div>
        </div>
        <div class="ps-tree-resizer" :class="{ 'is-dragging': treeResizing }" :title="$t('Replay.Hint.DragResizeWidth')" @mousedown.prevent="startTreeResize"></div>
      </template>
      <!-- 右侧：代码编辑器（仅源码文件 tab；2026-09-27 移除右侧 源码/构建历史 子 tab，构建历史提升为顶部功能 tab）。
           v-show 而非 v-if：切到表单/历史视图时隐藏但保持 CodeMirror 挂载（未保存内容都在内存里） -->
      <div v-show="leftView === 'source'" class="ps-right-host">
        <div ref="editorWrapRef" class="ps-code-editor">
          <!-- 编辑区顶部行（2026-09-27 二轮）：左=多文件打开 Tab（Notepad++ 风格，可横向滚动），
               右=全屏/保存 常驻右上角（用户要求从工具栏移入）；行始终显示，未开文件时仅右侧按钮 -->
          <div class="ps-code-tabs">
            <div class="ps-code-tabs-list">
              <div
                  v-for="tab in openTabs"
                  :key="tab.path"
                  class="ps-code-tab"
                  :class="{ 'ps-code-tab-active': tab.path === activeFile }"
                  :title="tab.path"
                  @click="activateTab(tab.path)"
                  @mousedown.middle.prevent="closeTab(tab.path)"
              >
                <span v-if="tabDirty[tab.path]" class="ps-tab-dirty" :title="$t('common.unsaved')">●</span>
                <span class="ps-tab-name">{{ tab.name }}</span>
                <span class="ps-tab-close" :title="$t('common.close')" @click.stop="closeTab(tab.path)">×</span>
              </div>
            </div>
            <div class="ps-code-tabs-actions">
              <button class="ps-btn" :title="$t('PluginSrc.Hint.FullscreenEdit')" @click="toggleExpanded">{{ expanded ? $t('common.exitFullscreen') : $t('VulnWasm.Action.FullscreenDot') }}</button>
              <button class="ps-btn ps-btn-primary" :class="{ 'ps-dirty': dirty }" :disabled="!activeFile" @click="saveCurrentFile">
                {{ dirty ? $t('VulnWasm.Action.SaveDot') : $t('common.save') }}
              </button>
            </div>
          </div>
          <div class="ps-code-body">
            <textarea ref="editorEl" class="ps-cm-source" spellcheck="false"></textarea>
          </div>
        </div>
      </div>
      <!-- 构建历史（2026-09-27：从右侧子 tab 提升为顶部功能 tab，整页显示；通用组件 WasmBuildHistory，plugin 形态 + 刷新模式） -->
      <div v-if="leftView === 'history'" class="ps-form-host">
        <div class="ps-history-host">
          <WasmBuildHistory
              :history-list="pluginHistoryList"
              variant="plugin"
              mode="refresh"
              :query-result="pluginHistoryResult"
              :query-result-err="pluginHistoryErr"
              :empty-text="$t('PluginBuild.Empty.History')"
              :empty-hint="$t('PluginBuild.Hint.SourceOnController')"
              @query="loadPluginBuildHistory"
              @clear="pluginHistoryList = []"
              @remove="(i: number) => pluginHistoryList.splice(i, 1)"
          />
        </div>
      </div>
      <!-- 功能视图：基本信息 / 插件详情页 / 插件配置（复用 PluginDetailEditor，embedded 模式） -->
      <div v-if="leftView !== 'source' && leftView !== 'history'" class="ps-form-host">
        <PluginDetailEditor embedded :sub-tab="leftView" :plugin="props.plugin" :locale="editLang" @saved="emit('saved')" />
      </div>
    </div>

    <!-- 文件树右键菜单：新建文件 / 新建目录 / 删除文件 / 删除目录 -->
    <Teleport to="body">
      <div
          v-if="treeCtx.visible"
          class="ps-tree-ctx"
          :style="{ top: treeCtx.y + 'px', left: treeCtx.x + 'px' }"
          v-ctx-fit
          @click.stop
      >
        <div class="ps-tree-ctx-head">
          <span class="ps-tree-ctx-path">创建位置：{{ treeCtx.dir || ('（' + targetLabel(target) + $t('PluginSrc.Label.TargetRoot')) }}</span>
          <span v-if="treeCtx.node" class="ps-tree-ctx-node">{{ treeCtx.node.isDir ? '📁' : '📄' }} {{ treeCtx.node.name }}</span>
        </div>
        <div class="ps-tree-ctx-item" @click="createTreeItem(false)">{{ $t('PluginSrc.Action.NewFile') }}</div>
        <div class="ps-tree-ctx-item" @click="createTreeItem(true)">{{ $t('PluginSrc.Action.NewDir') }}</div>
        <div class="ps-tree-ctx-sep"></div>
        <div v-if="treeCtx.node && !treeCtx.node.isDir" class="ps-tree-ctx-item ps-tree-ctx-danger" @click="deleteTreeItem(false)">{{ $t('PluginSrc.Action.DeleteFile') }}</div>
        <div v-if="treeCtx.node && treeCtx.node.isDir" class="ps-tree-ctx-item ps-tree-ctx-danger" @click="deleteTreeItem(true)">{{ $t('PluginSrc.Action.DeleteDir') }}</div>
        <div class="ps-tree-ctx-sep"></div>
        <div class="ps-tree-ctx-item" @click="treeCtx.visible = false">{{ $t('common.close') }}</div>
      </div>
    </Teleport>

    <!-- 新建文件/目录 名称输入弹窗（Electron 不支持 window.prompt，改用应用内弹窗） -->
    <Teleport to="body">
      <div v-if="createDlg.visible" class="ps-modal-mask" style="z-index:100000;" @mousedown.self="createDlg.visible = false">
        <div class="ps-create-dlg" @mousedown.stop>
          <div class="ps-create-dlg-head">{{ createDlg.isDir ? $t('PluginSrc.Action.NewDir') : $t('PluginSrc.Action.NewFile') }}</div>
          <div class="ps-create-dlg-dir">{{ $t('CaResult.Export.MdLocation') }}{{ createDlg.dir || ('（' + targetLabel(target) + $t('PluginSrc.Label.TargetRoot')) }}</div>
          <input
              ref="createNameInput"
              v-model="createDlg.name"
              class="ps-create-input"
              :placeholder="createDlg.isDir ? '请输入目录名（不能含 / 或 \\）' : '请输入文件名（不能含 / 或 \\，如 main.go / App.vue）'"
              @keydown.enter="submitCreate"
              @keydown.esc="createDlg.visible = false"
          />
          <div class="ps-create-dlg-foot">
            <button class="ps-btn" @click="createDlg.visible = false">{{ $t('common.cancel') }}</button>
            <button class="ps-btn ps-btn-primary" :disabled="!createDlg.name.trim()" @click="submitCreate">{{ $t('common.confirm') }}</button>
          </div>
        </div>
      </div>
    </Teleport>

    <!-- 上传 WASM 签名弹窗（2026-09-26）：本地编译好的 .wasm 交控制器本地私钥签名，
         产物与 sig.json 写入插件目标目录（build/ 与 sig.json），一键安装即可分发 -->
    <Teleport to="body">
      <div v-if="pluginSign.visible" class="ps-modal-mask" style="z-index:100000;" @mousedown.self="pluginSign.visible = false">
        <div class="ps-sign-dlg" @mousedown.stop>
          <div class="ps-sign-dlg-head">{{ $t('VulnWasm.Action.UploadSignature') }}</div>
          <div class="ps-sign-dlg-body">
            <div class="ps-sign-field">
              <label>{{ $t('PluginSrc.Field.Uuid') }}</label>
              <div class="ps-sign-uuid-row">
                <code class="mono">{{ props.plugin?.uuid }}</code>
                <span class="ps-sign-target">{{ targetLabel(target) }}</span>
              </div>
            </div>
            <div class="ps-sign-field">
              <label>{{ $t('VulnWasm.Field.WasmFile') }}</label>
              <label class="ps-sign-filepicker" :class="{ has: !!pluginSign.file }">
                <input type="file" accept=".wasm" @change="onPluginSignFile">
                <span>{{ pluginSign.file ? pluginSign.file.name : $t('VulnWasm.Action.SelectWasmFile') }}</span>
              </label>
            </div>
          </div>
          <div class="ps-sign-dlg-foot">
            <span v-if="pluginSign.msg" class="ps-sign-msg" :class="{ err: pluginSign.err }">{{ pluginSign.msg }}</span>
            <button class="ps-btn" @click="pluginSign.visible = false">{{ $t('common.cancel') }}</button>
            <button class="ps-btn ps-btn-primary" :disabled="pluginSigning" @click="doPluginSign">{{ pluginSigning ? $t('VulnWasm.Status.Signing') : $t('VulnWasm.Action.StartSign') }}</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
// 插件源码编辑：对齐 WASM 模板 VulnWasmConfig 的编辑体验（懒加载树 + CodeMirror + Ctrl+S）
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import CodeMirror from 'codemirror'
import 'codemirror/lib/codemirror.css'
import 'codemirror/mode/go/go.js'
import 'codemirror/mode/javascript/javascript.js'
import 'codemirror/mode/python/python.js'
import 'codemirror/mode/rust/rust.js'
import 'codemirror/mode/clike/clike.js'
import 'codemirror/mode/yaml/yaml.js'
import 'codemirror/addon/mode/overlay.js'
import 'codemirror/mode/xml/xml.js'
import 'codemirror/mode/css/css.js'
import 'codemirror/mode/htmlmixed/htmlmixed.js'
import 'codemirror/mode/vue/vue.js'
import 'codemirror/mode/markdown/markdown.js'
import 'codemirror/theme/idea.css' // IntelliJ IDEA 同款配色
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import PluginFileNode from './PluginFileNode.vue'
import PluginDetailEditor from './PluginDetailEditor.vue'
import WasmBuildHistory from '@/components/common/WasmBuildHistory.vue'
import '@/components/subcomponent/PluginStore/PluginStore.css'


const { t } = useI18n()
const props = defineProps<{ plugin: any }>()
const emit = defineEmits<{ (e: 'back'): void; (e: 'saved'): void }>()

// 目标 key 与控制器 pluginTargetDirName 约定一致；aiagent（2026-09-26）：插件包 Plugin/aiagent/<uuid> 子树，
// 控制器分发链（InstallPlugin 广播 AiAgent → 解压 AiConfig/plugins）与源码读写（pluginTargetDirName 原样透传）均已支持
const targets = ['gui', 'ctl', 'scan', 'aiagent']
const target = ref('gui')
// 功能视图：source=源码文件（默认）；info/details/config = 原插件编辑面板的三个子页（2026-09-26 并入）；
// history=构建历史（2026-09-27 从右侧子 tab 提升为顶部功能 tab）
const leftView = ref<'source' | 'info' | 'details' | 'config' | 'history'>('source')
// ── 编辑语言（基本信息/插件详情页两个 tab 用，2026-09-27）─────────────────────
// 清单来自主进程的「关于 → 软件语言」同源接口（i18n:list / i18n:current，见 electron/eleMain/i18nMain.ts）：
// 往 GuiConfig/language/ 丢一个 <code>.json 就多一种可选语言，代码零改动。
const editLang = ref<string>('cn')
const langOptions = ref<Array<{ code: string; label: string }>>([])
async function loadEditLanguages(): Promise<void> {
  let list: Array<{ code: string; label: string }> = []
  let current = ''
  try {
    list = (await window.api?.i18nList?.()) || []
    current = String((await window.api?.i18nCurrent?.()) || '')
  } catch { /* 主进程不可用时退回当前语言单选项 */ }
  if (!Array.isArray(list) || list.length === 0) {
    // 兜底：至少保证能编辑当前语言（不伪造语言清单，避免显示不存在的语言）
    const code = current || 'cn'
    list = [{ code, label: code.toUpperCase() }]
  }
  langOptions.value = list
  if (!list.some((l) => l.code === editLang.value)) {
    editLang.value = list.some((l) => l.code === current) ? current : list[0].code
  }
}
onMounted(loadEditLanguages)
const fileTree = ref<any[]>([])
const treeLoading = ref(false)
const activeFile = ref('')
const treeWidth = ref(270) // 文件树宽度，可拖动调整并持久化
const treeResizing = ref(false)
const expanded = ref(false) // 全屏：面板铺满整个右侧功能区（保留左侧程序树），文件树与代码框都可用
const panelRef = ref<HTMLElement | null>(null)
const editorWrapRef = ref<HTMLElement | null>(null)
const treeCtx = reactive({ visible: false, x: 0, y: 0, dir: '', node: null as any })
const createDlg = reactive({ visible: false, isDir: false, dir: '', name: '' })
const createNameInput = ref<HTMLInputElement | null>(null)

// 多文件打开 Tab（Notepad++ 风格）：每个目标（gui/ctl/scan）各自保存打开的标签、内容与未保存状态
const openTabs = ref<Array<{ path: string; name: string }>>([])
const tabContents = reactive<Record<string, string>>({})
const tabDirty = reactive<Record<string, boolean>>({})
const targetStates: Record<string, any> = {} // 每个目标一份 树/tab/内容 快照
const dirty = computed(() => (activeFile.value ? !!tabDirty[activeFile.value] : false))

let loadingContent = false // 加载内容期间不把 change 标记为脏
let pendingContent: { content: string; name: string } | null = null
let expandNode: any = null // 正在懒加载子节点的目录
const editorEl = ref<HTMLTextAreaElement | null>(null)
let editor: any = null
let areaObserver: ResizeObserver | null = null
let treeResizeMove: ((e: MouseEvent) => void) | null = null
let treeResizeUp: (() => void) | null = null

// 文件树宽度持久化
try {
  const saved = Number(localStorage.getItem('psSourceTreeWidth'))
  if (saved >= 160 && saved <= 560) treeWidth.value = saved
} catch { /* localStorage 不可用时忽略 */ }

const targetLabel = (targetKey: string): string => ({ gui: 'GUI', ctl: t('common.controller'), scan: t('ScanSetting.Page.ScanNode'), aiagent: 'AiAgent' } as any)[targetKey] || targetKey

// 切换功能视图：切走源码视图前保存当前目标快照（未保存内容保留在内存中）；
// 进入构建历史 tab 时从控制器拉取（2026-09-27，历史跟随插件跨会话可查）
function switchView(v: 'source' | 'info' | 'details' | 'config' | 'history') {
  if (v === leftView.value) return
  if (v !== 'source') saveTargetState()
  leftView.value = v
  if (v === 'source') {
    // 回到源码视图：恢复编辑器内容（CodeMirror 一直挂载，只需恢复缓存中的内容）
    nextTick(() => editor?.refresh())
  }
  if (v === 'history') loadPluginBuildHistory()
}

// ===== 全屏：铺满整个右侧功能区（保留 App 左侧程序树），文件树 + 代码框一起放大 =====
function toggleExpanded(): void {
  expanded.value = !expanded.value
  nextTick(() => { applyExpandedBounds(); editor?.refresh() })
}
function applyExpandedBounds(): void {
  const panel = panelRef.value
  if (!panel) return
  const area = document.querySelector('.function-area')
  if (!expanded.value || !area) {
    // 退出全屏：清空内联定位，恢复文档流内布局
    panel.style.top = ''
    panel.style.left = ''
    panel.style.width = ''
    panel.style.height = ''
    return
  }
  const rect = area.getBoundingClientRect()
  panel.style.top = rect.top + 'px'
  panel.style.left = rect.left + 'px'
  panel.style.width = rect.width + 'px'
  panel.style.height = rect.height + 'px'
  nextTick(() => editor?.refresh())
}
function watchFunctionArea(): void {
  const area = document.querySelector('.function-area')
  if (typeof ResizeObserver === 'undefined' || !area) return
  areaObserver?.disconnect()
  areaObserver = new ResizeObserver(() => applyExpandedBounds())
  areaObserver.observe(area)
}
function onWindowResize(): void { applyExpandedBounds() }
function onFullscreenKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && expanded.value) toggleExpanded()
}

// ===== 文件树 / 代码区 宽度拖动 =====
function startTreeResize(e: MouseEvent): void {
  e.preventDefault()
  treeResizing.value = true
  const startX = e.clientX
  const startW = treeWidth.value
  treeResizeMove = (ev: MouseEvent) => {
    treeWidth.value = Math.min(560, Math.max(160, startW + (ev.clientX - startX)))
    editor?.refresh()
  }
  treeResizeUp = () => {
    treeResizing.value = false
    if (treeResizeMove) document.removeEventListener('mousemove', treeResizeMove)
    if (treeResizeUp) document.removeEventListener('mouseup', treeResizeUp)
    treeResizeMove = null
    treeResizeUp = null
    document.body.style.userSelect = ''
    document.body.style.cursor = ''
    try { localStorage.setItem('psSourceTreeWidth', String(treeWidth.value)) } catch { /* ignore */ }
  }
  document.addEventListener('mousemove', treeResizeMove)
  document.addEventListener('mouseup', treeResizeUp)
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'col-resize'
}

// 请求 GetPluginDetail（列表/目录/内容三态）
function loadDetail(uuid: string, t: string, opts: { listRoot?: boolean; dir?: string; file?: string }) {
  const result = { CommandA: 'GetPluginDetail', Data: { uuid, target: t, ...opts } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// 切换目标：先保存当前目标快照，再恢复目标快照（首次切换才懒加载）
function switchTarget(t: string) {
  if (t === target.value) return
  saveTargetState()
  target.value = t
  restoreTargetState(t)
}
function saveTargetState(): void {
  if (!target.value || !props.plugin?.uuid) return
  if (activeFile.value && editor) tabContents[activeFile.value] = editor.getValue() || ''
  targetStates[target.value] = {
    fileTree: fileTree.value,
    openTabs: openTabs.value.map((tab) => ({ ...tab })),
    tabContents: { ...tabContents },
    tabDirty: { ...tabDirty },
    activeFile: activeFile.value,
    expandNode,
  }
}
function restoreTargetState(t: string): void {
  const st = targetStates[t]
  if (st) {
    fileTree.value = st.fileTree || []
    openTabs.value = st.openTabs || []
    Object.keys(tabContents).forEach((k) => delete tabContents[k])
    Object.assign(tabContents, st.tabContents || {})
    Object.keys(tabDirty).forEach((k) => delete tabDirty[k])
    Object.assign(tabDirty, st.tabDirty || {})
    activeFile.value = st.activeFile || ''
    expandNode = st.expandNode || null
    treeLoading.value = false
    if (activeFile.value && tabContents[activeFile.value] !== undefined) {
      setEditorContent(tabContents[activeFile.value], activeFile.value)
    } else {
      setEditorContent('', '')
    }
    return
  }
  // 首次切换：清空并懒加载目标根第一层
  fileTree.value = []
  openTabs.value = []
  Object.keys(tabContents).forEach((k) => delete tabContents[k])
  Object.keys(tabDirty).forEach((k) => delete tabDirty[k])
  activeFile.value = ''
  expandNode = null
  setEditorContent('', '')
  if (props.plugin?.uuid) {
    treeLoading.value = true
    loadDetail(props.plugin.uuid, t, { listRoot: true })
  }
}

// 懒加载展开目录：请求该目录第一层条目
function expandDir(node: any) {
  if (node.loading || !props.plugin?.uuid) return
  node.loading = true
  expandNode = node
  treeLoading.value = true
  loadDetail(props.plugin.uuid, target.value, { dir: node.path })
}

// 选择文件：作为 Tab 打开（Notepad++ 风格），未保存内容始终保留在内存中
function selectFile(node: any) {
  if (node.isDir) return
  doSelect(node)
}
function doSelect(node: any) {
  if (activeFile.value && editor) tabContents[activeFile.value] = editor.getValue() || ''
  ensureTab(node.path)
  activeFile.value = node.path
  if (tabContents[node.path] !== undefined) {
    setEditorContent(tabContents[node.path], node.path)
  } else {
    setEditorContent('', node.path)
    if (props.plugin?.uuid) loadDetail(props.plugin.uuid, target.value, { file: node.path })
  }
}
function basename(path: string): string {
  const idx = String(path || '').lastIndexOf('/')
  return idx >= 0 ? path.slice(idx + 1) : path
}
function ensureTab(path: string): void {
  if (!openTabs.value.some((tab) => tab.path === path)) {
    openTabs.value.push({ path, name: basename(path) })
  }
}
function activateTab(path: string): void {
  if (path === activeFile.value) return
  if (activeFile.value && editor) tabContents[activeFile.value] = editor.getValue() || ''
  activeFile.value = path
  setEditorContent(tabContents[path] !== undefined ? tabContents[path] : '', path)
}
function closeTab(path: string): void {
  const idx = openTabs.value.findIndex((tab) => tab.path === path)
  if (idx < 0) return
  const doClose = () => {
    openTabs.value.splice(idx, 1)
    delete tabContents[path]
    delete tabDirty[path]
    if (activeFile.value === path) {
      activeFile.value = ''
      const next = openTabs.value[Math.min(idx, openTabs.value.length - 1)]
      if (next) activateTab(next.path)
      else setEditorContent('', '')
    }
  }
  if (tabDirty[path]) {
    $alert.confirm(t('PluginSrc.Action.CloseFile'), `文件「${basename(path)}」有未保存修改，关闭后将丢失，是否关闭？`)
        .then((ok: boolean) => { if (ok) doClose() })
  } else {
    doClose()
  }
}

// CodeMirror 编辑器（按扩展名高亮 + Ctrl+S 保存）
function setupEditor() {
  if (!editorEl.value || editor) return
  editor = CodeMirror.fromTextArea(editorEl.value, {
    mode: 'text/plain',
    theme: 'idea', // IntelliJ IDEA 同款配色
    lineNumbers: true,
    lineWrapping: true,
    tabSize: 2,
  })
  editor.on('change', () => {
    if (loadingContent || !activeFile.value) return
    tabDirty[activeFile.value] = true
  })
  editor.on('keydown', (_cm: any, e: KeyboardEvent) => {
    if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'S')) {
      e.preventDefault()
      saveCurrentFile()
    }
  })
  if (pendingContent) {
    setEditorContent(pendingContent.content, pendingContent.name)
    pendingContent = null
  }
  nextTick(() => editor.refresh())
}
function setEditorContent(content: string, name: string) {
  if (!editor) {
    pendingContent = { content, name }
    return
  }
  const ext = String(name || '').split('.').pop()?.toLowerCase() || ''
  const mode: any = {
    go: 'go', js: 'javascript', ts: 'javascript', py: 'python', rs: 'rust',
    c: 'text/x-csrc', h: 'text/x-csrc', cpp: 'text/x-c++src', hpp: 'text/x-c++src',
    html: 'htmlmixed', htm: 'htmlmixed', vue: 'vue', xml: 'xml', css: 'css',
    json: { name: 'javascript', json: true }, yaml: 'yaml', yml: 'yaml', md: 'markdown',
  }
  editor.setOption('mode', mode[ext] || 'text/plain')
  loadingContent = true
  editor.setValue(content || '')
  nextTick(() => { loadingContent = false; editor.refresh() })
}
function saveCurrentFile() {
  if (!props.plugin?.uuid || !activeFile.value) { $alert.warning(t('common.tip'), t('VulnWasm.Alert.NeedSelectFile')); return }
  const content = editor ? editor.getValue() : ''
  const result = { CommandA: 'SavePluginDetail', Data: { uuid: props.plugin.uuid, target: target.value, file: activeFile.value, content } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// ===== TCP 监听 =====
const subscriptions: Array<{ channel: string; fn: (...a: any[]) => void }> = []
function on(channel: string, fn: (...a: any[]) => void) { tcpBus.on(channel, fn); subscriptions.push({ channel, fn }) }
function decodeData(data: any): string {
  if (data == null) return ''
  if (typeof data === 'string') return data
  if (data instanceof Uint8Array) return new TextDecoder().decode(data)
  if (Array.isArray(data)) return new TextDecoder().decode(new Uint8Array(data))
  return String(data)
}
function parseMsg<T>(data: any): T | null { try { return JSON.parse(decodeData(data)) } catch { return null } }

on('GetPluginDetailResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'GetPluginDetailResult') return
  const d = msg.Data || msg
  if (!d.success) { $alert.error(t('PluginSrc.Alert.ReadFailed'), d.error || t('common.unknownReason')); treeLoading.value = false; return }
  // 切换目标后到达的旧目标响应直接忽略，避免污染当前目标的树/标签
  if (d.target && d.target !== target.value) return

  // 懒加载目录条目：只有真正的列表响应（dir/listRoot 或非空条目）才重建树，
  // 否则读取文件内容时的 dirEntries:[] 会清空树（“点文件后树消失”根因）
  if (Array.isArray(d.dirEntries) && (d.dirEntries.length > 0 || d.dir || d.listRoot)) {
    const mapEntry = (e: any) => ({
      name: e.name, path: e.path, isDir: !!e.isDir,
      open: false, loading: false, children: e.isDir ? [] : undefined,
    })
    if (expandNode) {
      expandNode.children = d.dirEntries.map(mapEntry)
      expandNode.open = true
      expandNode.loading = false
      expandNode = null
    } else {
      fileTree.value = d.dirEntries.map(mapEntry)
    }
    treeLoading.value = false
  }
  // 兼容旧全量列表（注意：控制器返回 files:[] 时不要覆盖已懒加载的 dirEntries 树）
  if (!Array.isArray(d.dirEntries) && Array.isArray(d.files) && d.files.length > 0) {
    fileTree.value = buildFileTree(d.files)
    treeLoading.value = false
  }
  // 文件内容：写入对应 Tab 缓存（即使已切到别的 Tab 也保留）
  if (d.file) {
    ensureTab(d.file)
    tabContents[d.file] = d.content || ''
    tabDirty[d.file] = false
    if (d.file === activeFile.value) setEditorContent(d.content || '', d.file)
  }
})
on('SavePluginDetailResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'SavePluginDetailResult') return
  const d = msg.Data || msg
  if (d.success) {
    if (activeFile.value) {
      tabDirty[activeFile.value] = false
      tabContents[activeFile.value] = editor ? editor.getValue() : ''
    }
    // 构建前的批量自动保存不弹提示（避免连弹多条“已保存”），失败仍会走下方错误分支
    if (silentSaveCount > 0) silentSaveCount--
    else $alert.success(t('common.saveSuccess'), t('PluginSrc.Alert.SourceSaved'))
    emit('saved')
  }
  else $alert.error(t('common.saveFailed'), d.error || t('common.unknownReason'))
})

// ===== 插件源码构建与签名（2026-09-26，仅 控制器/扫描节点/AiAgent 目标） =====
// 与 POC 模板（VulnWasmConfig）的三按钮一致：上传构建并签名(私有/公开) + 上传WASM签名。
// 差异：插件源码存在控制器上（无需本地选目录），控制器自行打包目标源码 → 构建服务编译 →
// 产物写回插件 build/ 目录并用控制器本地私钥签名（sig.json），历史随插件存 build_history.json。
const buildLanguage = ref('tinygo')
const pluginBuilding = ref(false)
const pluginSigning = ref(false)
const pluginSign = reactive({ visible: false, file: null as File | null, msg: '', err: false })
const pluginHistoryList = ref<any[]>([])
const pluginHistoryResult = ref('')
const pluginHistoryErr = ref(false)
let silentSaveCount = 0 // 构建前自动保存的文件数（抑制 SavePluginDetailResult 的成功弹窗）

// 插件显示名（languages → 当前语言 → cn → 第一个可用 → uuid）
// 2026-09-29：语言块值兼容旧控制器的字符串格式（须再 parse 一层，否则本地独有插件英文界面恒回退中文名）
const pluginName = computed(() => {
  const p = props.plugin || {}
  if (p.name) return p.name
  try {
    const langs0 = typeof p.languages === 'string' ? JSON.parse(p.languages) : (p.languages || {})
    const raw = langs0[(window as any).__PS_LOCALE__ || 'cn'] || langs0.cn || Object.values(langs0)[0] || {} as any
    const pick = typeof raw === 'string' ? JSON.parse(raw) : raw
    if (pick?.name) return String(pick.name)
  } catch { /* languages 非法 JSON 时忽略 */ }
  return p.uuid || ''
})

// 生成一条插件构建/签名历史记录（buildOk/signOk 三态约定与 POC 历史一致）
function pluginHistoryEntry(type: '构建' | '签名', ok: boolean, err: string): any {
  return {
    type,
    uuid: props.plugin?.uuid || '',
    name: pluginName.value,
    target: targetLabel(target.value),
    language: type === '构建' ? buildLanguage.value : '',
    result: ok ? t('common.success') : err,
    time: new Date().toLocaleString(),
    detail: ok ? '' : err,
    buildOk: type === '构建' ? ok : null,
    signOk: type === '签名' ? ok : null,
  }
}

// 构建前把当前目标所有未保存的 Tab 内容保存到控制器（同一 TCP 连接内控制器按序处理，
// 保证构建拿到的是编辑器里的最新源码；非活动 Tab 的未保存内容在 tabContents 缓存中）
function saveAllDirtyBeforeBuild(): void {
  if (!props.plugin?.uuid) return
  for (const tab of openTabs.value) {
    if (!tabDirty[tab.path]) continue
    const content = tab.path === activeFile.value ? (editor ? editor.getValue() : '') : (tabContents[tab.path] ?? '')
    const result = { CommandA: 'SavePluginDetail', Data: { uuid: props.plugin.uuid, target: target.value, file: tab.path, content } }
    window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
    silentSaveCount++
    tabDirty[tab.path] = false
  }
}

// 上传构建并签名（2026-11-07：「公开」入口已下线，isPublic 由控制器强制 0——
// 公开构建产物带平台密钥签名，存在被伪造"官方签名"插件的攻击面）
async function openPluginBuild(): Promise<void> {
  if (pluginBuilding.value || !props.plugin?.uuid || target.value === 'gui') return
  saveAllDirtyBeforeBuild()
  pluginBuilding.value = true
  const payload = { CommandA: 'UploadPluginBuild', Data: { uuid: props.plugin.uuid, target: target.value, language: buildLanguage.value, isPublic: 0 } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
  $alert.info(t('VulnWasm.Action.UploadBuild'), t('PluginBuild.Alert.BuildSubmitted'))
}

// 构建历史拉取（进入构建历史 tab 或手动刷新时调用；跨会话可查）
function loadPluginBuildHistory(): void {
  if (!props.plugin?.uuid) return
  pluginHistoryResult.value = ''
  pluginHistoryErr.value = false
  const result = { CommandA: 'GetPluginBuildHistory', Data: { uuid: props.plugin.uuid } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// ===== 上传 WASM 签名弹窗 =====
function openPluginSign(): void {
  pluginSign.file = null
  pluginSign.msg = ''
  pluginSign.err = false
  pluginSign.visible = true
}
function onPluginSignFile(e: Event): void {
  pluginSign.file = (e.target as HTMLInputElement).files?.[0] || null
}
async function doPluginSign(): Promise<void> {
  if (!props.plugin?.uuid || target.value === 'gui') return
  if (!pluginSign.file) { pluginSign.msg = t('VulnWasm.Action.SelectWasmFile'); pluginSign.err = true; return }
  pluginSigning.value = true
  pluginSign.msg = ''
  pluginSign.err = false
  const b64 = await fileToBase64(pluginSign.file)
  const payload = { CommandA: 'UploadPluginWasmSign', Data: { uuid: props.plugin.uuid, target: target.value, wasmBase64: b64 } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

// 将 File 对象读取为 base64（不含 data: 前缀）
function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => { const r = reader.result as string; resolve(r.split(',')[1] || '') }
    reader.onerror = reject
    reader.readAsDataURL(file)
  })
}

// 构建结果：成功/失败都写入历史（结果行+详情），成功后 emit saved 刷新父页签名徽标
on('UploadPluginBuildResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'UploadPluginBuildResult') return
  const d = msg.Data || msg
  // 其他插件/其他目标的迟到响应不混入当前视图
  if (d.uuid && props.plugin?.uuid && d.uuid !== props.plugin.uuid) return
  if (d.target && d.target !== target.value) return
  pluginBuilding.value = false
  if (d?.success) {
    const size = d.wasmSize ? `（${(d.wasmSize / 1024).toFixed(1)}KB）` : ''
    $alert.success(t('VulnWasm.Status.BuildSuccess'), (d.message || t('common.success')) + size)
    pluginHistoryList.value.unshift(pluginHistoryEntry('构建', true, ''))
    emit('saved')
  } else {
    const err = (d?.error && String(d.error).trim()) ? String(d.error) : (d?.message || t('common.unknownReason'))
    $alert.error(t('VulnWasm.Status.BuildFailed'), err)
    pluginHistoryList.value.unshift(pluginHistoryEntry('构建', false, err))
  }
})

// 上传 WASM 签名结果
on('UploadPluginWasmSignResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'UploadPluginWasmSignResult') return
  const d = msg.Data || msg
  if (d.uuid && props.plugin?.uuid && d.uuid !== props.plugin.uuid) return
  if (d.target && d.target !== target.value) return
  pluginSigning.value = false
  if (d?.success) {
    pluginSign.msg = d.message || t('VulnWasm.Status.SignSuccess')
    pluginSign.err = false
    pluginHistoryList.value.unshift(pluginHistoryEntry('签名', true, ''))
    emit('saved')
    setTimeout(() => { pluginSign.visible = false }, 1000)
  } else {
    const err = (d?.error && String(d.error).trim()) ? String(d.error) : t('VulnWasm.Status.SignFailed')
    pluginSign.msg = err
    pluginSign.err = true
    pluginHistoryList.value.unshift(pluginHistoryEntry('签名', false, err))
  }
})

// 控制器返回的插件构建/签名历史（跟随插件，跨会话可查）
on('GetPluginBuildHistoryResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'GetPluginBuildHistoryResult') return
  const d = msg.Data || msg
  if (d.uuid && props.plugin?.uuid && d.uuid !== props.plugin.uuid) return
  if (!d?.success) {
    pluginHistoryResult.value = d?.error || t('common.failed')
    pluginHistoryErr.value = true
    return
  }
  pluginHistoryResult.value = ''
  pluginHistoryErr.value = false
  pluginHistoryList.value = (d.history || []).map((h: any) => {
    const isBuild = h.type === '构建'
    return {
      type: h.type || t('VulnWasm.Action.Build'),
      uuid: h.uuid || '',
      name: h.name || '',
      target: h.target ? targetLabel(h.target) : '',
      language: h.language || '',
      result: h.result || (h.success ? t('common.success') : t('common.failed')),
      time: h.time || '',
      detail: h.detail || '',
      buildOk: isBuild ? !!h.success : null,
      signOk: isBuild ? null : !!h.success,
    }
  })
})

// 把扁平路径数组构建为树（兼容旧全量列表返回）
function buildFileTree(paths: string[]): any[] {
  const root: any[] = []
  const dirMap: any = {}
  for (const p of paths || []) {
    const parts = p.split('/')
    let level = root
    let cur = ''
    parts.forEach((part, i) => {
      cur = cur ? cur + '/' + part : part
      if (i === parts.length - 1) level.push({ name: part, path: cur, isDir: false })
      else {
        let dir = dirMap[cur]
        if (!dir) { dir = { name: part, path: cur, isDir: true, open: false, loading: false, children: [] }; dirMap[cur] = dir; level.push(dir) }
        level = dir.children
      }
    })
  }
  return root
}

// ===== 文件树右键：新建文件 / 新建目录 / 删除文件 / 删除目录 =====
function dirOf(path: string): string {
  if (!path) return ''
  const idx = path.lastIndexOf('/')
  return idx > 0 ? path.slice(0, idx) : ''
}
// 事件委托：在容器上统一处理节点/空白区域的右键，避免依赖子组件 emit 链
function onTreeContextMenu(e: MouseEvent): void {
  const row = (e.target as HTMLElement).closest<HTMLElement>('.wfn-row')
  const path = row?.getAttribute('data-path') || ''
  const node = path ? findNode(fileTree.value, path) : null
  console.log('[PluginSourceEditor] 文件树右键:', node ? `节点 ${path}` : '（空白/根目录）')
  openTreeCtx(e, node)
}
function openTreeCtx(e: MouseEvent, node: any): void {
  treeCtx.dir = node && node.isDir ? node.path : dirOf(node?.path || '')
  treeCtx.node = node || null
  treeCtx.x = e.clientX
  treeCtx.y = e.clientY
  treeCtx.visible = true
}
// 点击菜单外部 / 打开新菜单时关闭
function onTreeCtxOutside(e: MouseEvent): void {
  const el = document.querySelector('.ps-tree-ctx')
  if (el && el.contains(e.target as Node)) return
  if (treeCtx.visible) treeCtx.visible = false
}
watch(() => treeCtx.visible, (v) => {
  if (v) document.addEventListener('mousedown', onTreeCtxOutside)
  else document.removeEventListener('mousedown', onTreeCtxOutside)
})
// 在树中按 path 查找节点（用于删除/新建后刷新其父目录）
function findNode(nodes: any[], path: string): any {
  for (const n of nodes || []) {
    if (n.path === path) return n
    if (n.isDir && n.children) {
      const hit = findNode(n.children, path)
      if (hit) return hit
    }
  }
  return null
}
// 刷新指定路径的父目录（保留展开状态）；根目录则整体重载
function refreshTreeAround(path?: string): void {
  if (!props.plugin?.uuid) return
  const parentPath = path ? dirOf(path) : ''
  if (!parentPath) { reloadRoot(); return }
  const parent = findNode(fileTree.value, parentPath)
  if (parent && parent.isDir) {
    parent.children = []
    parent.open = false
    parent.loading = false
    expandDir(parent)
  } else {
    reloadRoot()
  }
}
// 重新加载当前目标根目录第一层（保留已打开的 Tab 与编辑器内容）
function reloadRoot(): void {
  if (!props.plugin?.uuid) return
  fileTree.value = []
  expandNode = null
  treeLoading.value = true
  loadDetail(props.plugin.uuid, target.value, { listRoot: true })
}
function createTreeItem(isDir: boolean): void {
  treeCtx.visible = false
  createDlg.isDir = isDir
  createDlg.dir = treeCtx.dir
  createDlg.name = ''
  createDlg.visible = true
  nextTick(() => createNameInput.value?.focus())
}
function submitCreate(): void {
  const name = (createDlg.name || '').trim()
  if (!name || !props.plugin?.uuid) return
  if (name === '.' || name === '..' || /[/\\]/.test(name)) {
    $alert.error(t('PluginSrc.Alert.CreateFailed'), '名称不能为空，不能为 . 或 ..，也不能包含 / 或 \\')
    return
  }
  const dir = createDlg.dir
  const isDir = createDlg.isDir
  createDlg.visible = false
  const result = {
    CommandA: 'CreatePluginFile',
    Data: { uuid: props.plugin.uuid, target: target.value, dir, name, isDir },
  }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
on('CreatePluginFileResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'CreatePluginFileResult') return
  const d = msg.Data || msg
  if (d.success) {
    $alert.success(t('PluginSrc.Alert.CreateOk'), `${d.isDir ? '目录' : '文件'} ${d.name} 已创建`)
    // 刷新新建项所在目录（保留展开状态），显示新建项
    refreshTreeAround(d.dir ? `${d.dir}/${d.name}` : d.name)
  } else {
    $alert.error(t('PluginSrc.Alert.CreateFailed'), d.error || t('common.unknownReason'))
  }
})
function deleteTreeItem(isDir: boolean): void {
  const node = treeCtx.node
  treeCtx.visible = false
  if (!node || !props.plugin?.uuid) return
  const label = isDir ? t('common.directory') : t('common.file')
  $alert.confirm(t('PluginSrc.Title.DeleteConfirm'), `确定要删除${label}「${node.name}」吗？${isDir ? '目录内全部内容将一并删除，' : ''}该操作不可恢复。`)
      .then((ok: boolean) => {
        if (!ok) return
        const result = {
          CommandA: 'DeletePluginFile',
          Data: { uuid: props.plugin.uuid, target: target.value, path: node.path, isDir },
        }
        window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
      })
}
on('DeletePluginFileResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'DeletePluginFileResult') return
  const d = msg.Data || msg
  if (!d.success) { $alert.error(t('CaAudit.Alert.DeleteFailed'), d.error || t('common.unknownReason')); return }
  $alert.success(t('CaAudit.Alert.DeleteSuccess'), `${d.isDir ? '目录' : '文件'} ${d.path} 已删除`)
  // 从打开 Tab 中移除被删文件（或目录内文件）
  if (d.path) removeTabsByPath(d.path, !!d.isDir)
  refreshTreeAround(d.path)
})
// 删除文件/目录后，清理对应的打开 Tab（含未保存内容）
function removeTabsByPath(path: string, isDir: boolean): void {
  const affected = openTabs.value.filter(
      (tab) => tab.path === path || (isDir && tab.path.startsWith(path + '/'))
  )
  if (!affected.length) return
  const activeRemoved = affected.some((tab) => tab.path === activeFile.value)
  for (const tab of affected) {
    const idx = openTabs.value.findIndex((x) => x.path === tab.path)
    if (idx >= 0) openTabs.value.splice(idx, 1)
    delete tabContents[tab.path]
    delete tabDirty[tab.path]
  }
  if (activeRemoved) {
    activeFile.value = ''
    const next = openTabs.value[0]
    if (next) activateTab(next.path)
    else setEditorContent('', '')
  }
}

// 插件切换：重置并懒加载 GUI 目标根
watch(() => props.plugin?.uuid, (uuid: string) => {
  Object.keys(targetStates).forEach((k) => delete targetStates[k])
  target.value = 'gui'
  pluginHistoryList.value = []
  pluginHistoryResult.value = ''
  fileTree.value = []
  openTabs.value = []
  Object.keys(tabContents).forEach((k) => delete tabContents[k])
  Object.keys(tabDirty).forEach((k) => delete tabDirty[k])
  activeFile.value = ''
  expandNode = null
  setEditorContent('', '')
  if (uuid) {
    if (leftView.value === 'history') loadPluginBuildHistory()
    else {
      treeLoading.value = true
      loadDetail(uuid, 'gui', { listRoot: true })
    }
  }
}, { immediate: true })

onMounted(() => {
  nextTick(() => setTimeout(() => setupEditor(), 50))
  watchFunctionArea()
  window.addEventListener('resize', onWindowResize)
  document.addEventListener('keydown', onFullscreenKeydown)
})
onUnmounted(() => {
  subscriptions.forEach(s => tcpBus.off(s.channel, s.fn))
  areaObserver?.disconnect()
  if (treeResizeMove) document.removeEventListener('mousemove', treeResizeMove)
  if (treeResizeUp) document.removeEventListener('mouseup', treeResizeUp)
  treeResizeMove = null
  treeResizeUp = null
  document.removeEventListener('mousedown', onTreeCtxOutside)
  window.removeEventListener('resize', onWindowResize)
  document.removeEventListener('keydown', onFullscreenKeydown)
})
</script>

<style scoped>
/* 全屏：面板固定铺满右侧功能区（保留 App 左侧程序树），文件树与代码框一起放大 */
.ps-editor-panel { height: 100%; min-height: 0; }
/* 功能 tab 行（2026-09-26 调整）：四个功能 tab 从左侧栏移到面板顶部一排。
   nowrap + 各 tab flex-shrink + min-width:0 + ellipsis：空间不够时所有 tab 均匀收窄、
   文字省略号截断，绝不断行（用户硬性要求）。tab 本体复用全局 .ps-src-tab（暗色主题
   已有配色覆盖，见 theme-dark.css），此处不设背景，跟随 .ps-editor-panel 明暗底色 */
.ps-func-tabs {
  display: flex;
  flex-wrap: nowrap;
  align-items: stretch;
  gap: 4px;
  padding: 0 10px;
  border-bottom: 1px solid #e2e8f0;
  overflow: hidden;
  min-width: 0;
  flex-shrink: 0;
}
.ps-func-tabs .ps-src-tab {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* 左侧栏容器：功能项 + 目标切换 + 文件树（2026-09-26 大整合） */
.ps-side-panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: #fff;
  border-right: 1px solid #eef2f7;
  overflow: hidden;
  flex-shrink: 0;
}
.ps-side-panel .ps-file-tree { width: 100%; border-right: none; flex: 1 1 auto; min-height: 0; }
/* 功能视图宿主：基本信息/插件详情页/插件配置 表单区（源码视图外的整行内容区，右侧宿主已隐藏） */
.ps-form-host { flex: 1 1 auto; min-width: 0; min-height: 0; display: flex; flex-direction: column; background: #fff; }
.ps-source-expanded {
  position: fixed;
  z-index: 300;
  margin: 0 !important;
  border-radius: 0;
  background: #fff;
  box-shadow: -6px 0 24px rgba(15,23,42,.14);
}
/* 编辑器高度铺满 + 滚动条美化 */
.ps-code-body { position: relative; min-height: 0; }
.ps-code-body :deep(.CodeMirror) { height: 100%; }
.ps-code-body :deep(.CodeMirror-scroll) {
  height: 100%;
  scrollbar-width: thin;
  scrollbar-color: #94a3b8 #f1f5f9;
}
.ps-code-body :deep(.CodeMirror-scroll::-webkit-scrollbar) { width: 10px; height: 10px; }
.ps-code-body :deep(.CodeMirror-scroll::-webkit-scrollbar-track) { background: #f1f5f9; border-radius: 5px; }
.ps-code-body :deep(.CodeMirror-scroll::-webkit-scrollbar-thumb) { background: #cbd5e1; border-radius: 5px; border: 2px solid #f1f5f9; }
.ps-code-body :deep(.CodeMirror-scroll::-webkit-scrollbar-thumb:hover) { background: #94a3b8; }
.ps-code-body :deep(.CodeMirror-scroll::-webkit-scrollbar-corner) { background: #f1f5f9; }
/* 文件树滚动条美化 */
.ps-file-tree { scrollbar-width: thin; scrollbar-color: #cbd5e1 #f1f5f9; }
.ps-file-tree::-webkit-scrollbar { width: 8px; height: 8px; }
.ps-file-tree::-webkit-scrollbar-track { background: #f1f5f9; border-radius: 4px; }
.ps-file-tree::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 4px; }
.ps-file-tree::-webkit-scrollbar-thumb:hover { background: #94a3b8; }

/* 文件树 / 代码区 宽度拖动条 */
.ps-tree-resizer {
  width: 5px;
  flex-shrink: 0;
  cursor: col-resize;
  background: #e2e8f0;
  transition: background-color .15s;
}
.ps-tree-resizer:hover, .ps-tree-resizer.is-dragging { background: #2563eb; }

/* 编辑区顶部行（2026-09-27 二轮）：外层行保留 .ps-code-tabs 类名（暗色主题背景/边框规则继续命中），
   内层 .ps-code-tabs-list 负责文件 tab 的横向滚动，右侧 .ps-code-tabs-actions 常驻全屏/保存 */
.ps-code-tabs {
  display: flex;
  align-items: stretch;
  gap: 6px;
  padding: 5px 6px 0;
  background: #f1f5f9;
  border-bottom: 1px solid #e2e8f0;
  min-height: 30px;
  flex-shrink: 0;
}
.ps-code-tabs-list {
  display: flex;
  align-items: flex-end;
  gap: 2px;
  flex: 1 1 auto;
  min-width: 0;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: thin;
  scrollbar-color: #cbd5e1 #f1f5f9;
}
.ps-code-tabs-list::-webkit-scrollbar { height: 6px; }
.ps-code-tabs-list::-webkit-scrollbar-track { background: #f1f5f9; }
.ps-code-tabs-list::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 3px; }
.ps-code-tabs-list::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.ps-code-tabs-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  padding: 0 2px 5px;
}
.ps-code-tabs-actions .ps-btn { padding: 3px 12px; }
.ps-code-tab {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px;
  border: 1px solid #d0d7de;
  border-bottom: none;
  border-radius: 6px 6px 0 0;
  background: #e2e8f0;
  color: #475569;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  max-width: 200px;
  flex-shrink: 0;
  user-select: none;
}
.ps-code-tab:hover { background: #eef2ff; color: #1d4ed8; }
.ps-code-tab-active, .ps-code-tab-active:hover {
  background: #fff;
  color: #1d4ed8;
  font-weight: 600;
  border-color: #cbd5e1;
}
.ps-tab-dirty { color: #f59e0b; font-size: 10px; line-height: 1; }
.ps-tab-name { overflow: hidden; text-overflow: ellipsis; }
.ps-tab-close {
  color: #94a3b8;
  border-radius: 3px;
  padding: 0 4px;
  font-size: 14px;
  line-height: 1;
}
.ps-tab-close:hover { background: #fecaca; color: #dc2626; }

/* 目标切换行（2026-09-27 从左侧栏移到「源码文件」tab 下方一行，仅源码视图显示）：
   gui/ctl/scan/aiagent 四个小号下划线 tab（复用全局 .ps-src-tab--sm） */
.ps-target-bar {
  display: flex;
  align-items: stretch;
  gap: 4px;
  padding: 0 10px;
  border-bottom: 1px solid #e2e8f0;
  background: #fff;
  flex-shrink: 0;
  overflow: hidden;
}

/* ===== 构建控件（2026-09-27 移入工具栏「返回」按钮后方，仅 源码文件 tab + 非 GUI 目标显示） ===== */
.ps-build-lang { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: #475569; }
.ps-build-lang-select { padding: 5px 8px; border: 1px solid #e2e8f0; border-radius: 6px; font-size: 12px; background: #fff; }
.ps-btn-build { background: #2563eb; color: #fff; border-color: #2563eb; }
.ps-btn-build:hover:not(:disabled) { background: #1d4ed8; color: #fff; }
.ps-btn-public { background: #16a34a; color: #fff; border-color: #16a34a; }
.ps-btn-public:hover:not(:disabled) { background: #15803d; color: #fff; }
.ps-btn-sign { background: #7c3aed; color: #fff; border-color: #7c3aed; }
.ps-btn-sign:hover:not(:disabled) { background: #6d28d9; color: #fff; }

/* ===== 右侧代码编辑器宿主（2026-09-27 移除右侧 源码/构建历史 子 tab 行） ===== */
.ps-right-host { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.ps-right-host .ps-code-editor { flex: 1; min-height: 0; }
.ps-history-host { flex: 1; min-width: 0; min-height: 0; overflow-y: auto; padding: 4px 12px 12px; background: #fff; }

/* ===== 上传 WASM 签名弹窗（2026-09-26） ===== */
.ps-sign-dlg { width: 480px; background: #fff; border-radius: 10px; overflow: hidden; }
.ps-sign-dlg-head { padding: 12px 16px; font-size: 14px; font-weight: 600; color: #1f2937; border-bottom: 1px solid #e2e8f0; }
.ps-sign-dlg-body { padding: 14px 16px; }
.ps-sign-field { margin-bottom: 12px; }
.ps-sign-field > label { display: block; font-size: 12px; color: #475569; margin-bottom: 5px; }
.ps-sign-uuid-row { display: flex; align-items: center; gap: 8px; }
.ps-sign-uuid-row code { color: #1d4ed8; background: #eff6ff; padding: 3px 8px; border-radius: 4px; font-size: 12px; }
.ps-sign-target { padding: 2px 8px; border-radius: 4px; background: #f1f5f9; color: #475569; font-size: 11px; font-weight: 600; }
.ps-sign-filepicker { display: flex; align-items: center; gap: 8px; padding: 10px 12px; border: 1.5px dashed #cbd5e1; border-radius: 6px; background: #f8fafc; cursor: pointer; transition: all .15s; color: #64748b; font-size: 12px; }
.ps-sign-filepicker:hover { border-color: #2563eb; color: #2563eb; background: #eff6ff; }
.ps-sign-filepicker.has { border-style: solid; border-color: #2563eb; color: #1d4ed8; background: #eff6ff; }
.ps-sign-filepicker input { display: none; }
.ps-sign-dlg-foot { padding: 12px 16px; border-top: 1px solid #e2e8f0; display: flex; align-items: center; gap: 8px; justify-content: flex-end; }
.ps-sign-msg { font-size: 12px; color: #16a34a; margin-right: auto; word-break: break-all; }
.ps-sign-msg.err { color: #dc2626; }
.mono { font-family: Consolas, monospace; }
</style>
