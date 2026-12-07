<!--
  WorkflowMindmap.vue —— AI 会话「工程流程图」（**2026-09-23 重做为横向流程图**）

  ============================================================================
  背景（用户诉求，原文要点）
  ============================================================================
  "先把工作流日志修改为工程流程图，这个里面是需要显示流程图，而不是显示密密麻麻的文字。
   就是我前期已经在关键的地方做了埋点，然后前端根据这些埋点自动构建流程图。"

  用户给出的目标形态（**从左到右**，线条连起来）：

    启动XXXX.com ─┬─ 代码审计 ─┬─ PHP SQL 注入：mysqli_query（污点可达）(comment.php) ─┬─ 调用工具 audit_findings ×3
                 │            │                                                        └─ AI验证误报
                 │            └─ PHP SQL 注入：mysqli_query(csrf.php) ─┬─ 调用工具 list_audit_files ×2
                 │                                                    └─ AI验证POC成功 ── 上报漏洞
                 └─ AI 渗透 ── 爬虫 / 存在漏洞的 URL / 上报漏洞

  ============================================================================
  实现要点
  ============================================================================
  - 树结构由纯函数 `utils/workflowMindmap.ts` 从**既有埋点事件**梳理（可单测），本组件只负责渲染；
  - 布局（每个节点的 x/y）也由该模块的 `layoutFlow` 纯函数算出——**连线要接得上节点**，
    坐标就必须与树形状一起算，放组件里算无法单测，一旦算错连线会糊成蜘蛛网；
  - 连线用 **SVG 正交折线**（父右边缘 → 子左边缘，先横-再竖-再横 + 8px 圆角）：
    工程流程图的可读性来自"线清清楚楚地连到哪个节点"，曲线在多层扇出时会糊在一起；
  - 节点是 **HTML 气泡框**（不是 SVG 文本）：标签是真实文本 → 长 URL/中文自动换行、
    可直接选中复制、可无障碍读取；SVG 文本排版在长标签下很难做好；
  - 缩放：按钮（放大/缩小/重置/适应窗口）+ `Ctrl/⌘ + 滚轮`；平移：空白处拖拽；
  - 详情气泡：悬停或点击节点展示 `tips`（关键节点自动生成），渲染在**视口层**而非画布内，
    因此不会被缩放变形、也不会被视口裁剪。
-->

<template>
  <div class="wfmm" :class="{ 'is-fullscreen': isFullscreen }" ref="rootRef">
    <div class="wfmm-toolbar">
      <span class="wfmm-title">{{ $t('Wfmm.Title') }}</span>
      <!-- 多会话作用域：选中任务/漏洞等上级节点时，此处标明作用域与条数 -->
      <span v-if="isScopeView" class="wfmm-scope" :title="$t('Wfmm.Field.Scope') + '：' + (scopeTitle || '')">
        {{ scopeTitle || $t('common.allWorkflows') }} · {{ (scopeGroups || []).length }} {{ $t('Wfmm.Label.SessionsCount') }}
      </span>
      <span v-if="nodeCount" class="wfmm-count">{{ nodeCount }} {{ $t('Wfmm.Label.NodeCount') }}</span>
      <span v-if="scopeLoading && scopeLoading.total > scopeLoading.done" class="wfmm-loading">
        {{ $t('common.loading') }} {{ scopeLoading.done }}/{{ scopeLoading.total }}
      </span>
      <span v-else class="wfmm-hint">{{ $t('Wfmm.Hint.HoverNode') }}</span>
      <span class="wfmm-flex"></span>
      <button
        v-if="hasCollapsible"
        class="wfmm-btn"
        :title="$t('Wfmm.Hint.ToggleAll')"
        @click="toggleAll"
      >{{ $t('Wfmm.Action.ToggleAll') }}<span class="wfmm-btn-suffix">{{ allCollapsed ? '＋' : '－' }}</span></button>
      <button class="wfmm-btn" :title="$t('common.zoomOut')" @click="zoomBy(-0.15)">－</button>
      <span class="wfmm-zoom">{{ Math.round(zoom * 100) }}%</span>
      <button class="wfmm-btn" :title="$t('common.zoomIn')" @click="zoomBy(0.15)">＋</button>
      <button class="wfmm-btn" :title="$t('Wfmm.Hint.ResetZoom')" @click="resetView">{{ $t('common.reset') }}</button>
      <button class="wfmm-btn" :title="$t('Wfmm.Hint.FitWindow')" @click="fitView">{{ $t('Wfmm.Action.Fit') }}</button>
      <button
        class="wfmm-btn"
        :title="isFullscreen ? $t('Wfmm.Hint.FullscreenEsc') : $t('Wfmm.Hint.Fullscreen')"
        @click="toggleFullscreen"
      >{{ isFullscreen ? $t('Wfmm.Action.ExitFullscreen') : $t('Wfmm.Action.Fullscreen') }}</button>
    </div>

    <div
      ref="viewportRef"
      class="wfmm-viewport"
      :class="{ dragging: dragging }"
      @wheel="onWheel"
      @mousedown="startDrag"
      @click="onViewportClick"
    >
      <div
        class="wfmm-canvas"
        :style="{
          transform: `translate(${pan.x}px, ${pan.y + (layout.anchorPad || 0)}px) scale(${zoom})`,
          width: layout.width + 'px',
          height: layout.height + 'px',
        }"
      >
        <!-- 连线层：垫在节点之下（z-index 0），坐标与节点同属画布坐标系，故缩放时一起缩放 -->
        <svg class="wfmm-edges" :width="layout.width" :height="layout.height">
          <path
            v-for="e in edges"
            :key="e.key"
            :d="e.d"
            class="wfmm-edge"
            :class="'e-' + e.status"
            fill="none"
          />
        </svg>

        <!-- 节点层：绝对定位到布局算出的坐标 -->
        <div
          v-for="n in layout.nodes"
          :key="n.node.id"
          class="wfmm-node"
          :class="['k-' + n.node.kind, 's-' + n.node.status, {
            'is-key': n.node.key,
            'is-collapsed': isFolded(n.node),
            'is-active': activeId === n.node.id,
          }]"
          :style="{ left: n.x + 'px', top: n.y + 'px', width: n.w + 'px' }"
          @mouseenter="onNodeEnter(n.node, $event)"
          @mouseleave="onNodeLeave"
          @click.stop="onNodePick(n.node, $event)"
          @dblclick.stop="onNodeDblClick(n.node)"
          @contextmenu.stop.prevent="onNodeContextMenu(n.node, $event)"
        >
          <div class="wfmm-node-main">
            <span class="wfmm-label" :title="n.node.label">{{ n.node.label }}</span>
            <span v-if="n.node.badge" class="wfmm-badge">{{ n.node.badge }}</span>
          </div>
          <span v-if="n.node.detail" class="wfmm-detail" :title="n.node.detail">{{ n.node.detail }}</span>
          <!--
            折叠态标记（2026-09-23）：
            光靠"虚线边框 + 斜纹底"用户找不到——斜纹太淡、虚线在缩小时消失，
            整图里"折了的"与"本来就是叶子的"几乎分不出来。
            故在折叠节点上**再叠一个高对比度的胶囊标签**（含被藏起来的条目数），
            让"这里被收起来了"在任何缩放下都一眼可见。
          -->
          <span v-if="isFolded(n.node)" class="wfmm-folded-tag">
            <span class="wfmm-folded-icon">＋</span>{{ foldedTagText(n.node) }}
          </span>
        </div>

        <!--
          折叠开关（2026-09-23 重做）：**放到节点外层**、只在选中节点旁出现。
          用户诉求："在用户点击某个节点的时候旁边应该有那种折叠和展开的那种效果的图标"。
          放在节点内部（旧做法）有三个毛病：① 与标签抢横向空间（节点宽度固定）；
          ② `overflow` 会把角标裁掉；③ 每个节点都挂一个，图上一片 ＋/－ 噪声。
          现在只给选中的那一个节点画，且悬在节点右侧边缘、已折叠显示 ＋、未折叠显示 －。

          **显示条件是 `activeVisible && isBranch(activeNode)`，两个都必须基于原树**：
          `activeNode` 取自 `tree`（原树，折叠副本会清空 children）；`isBranch` 因此恒准。
          若误用可见树，折起来的节点会被判成"没有子节点" ⇒ 角标不出现 ⇒ 想展开都找不到按钮。
        -->
        <button
          v-if="activeVisible && activeNode && isBranch(activeNode)"
          class="wfmm-fold"
          :class="{ 'is-folded': isFolded(activeNode) }"
          :style="{ left: (activeLayout.x + activeLayout.w + 2) + 'px', top: (activeLayout.y + activeLayout.h / 2 - 11) + 'px' }"
          :title="isFolded(activeNode) ? $t('Wfmm.Hint.ExpandThis') : $t('Wfmm.Hint.CollapseThis')"
          @mousedown.stop
          @click.stop="toggleCollapse(activeNode)"
        >{{ isFolded(activeNode) ? '+' : '−' }}</button>
      </div>

      <!-- 详情气泡（渲染在**视口层**：canvas 带 scale/translate，气泡放里面会被缩放变形、还会被裁剪） -->
      <div
        v-if="popupNode"
        ref="popRef"
        class="wfmm-pop"
        :class="['k-' + popupNode.kind, { pinned: popupPinned }]"
        :style="{ left: popupPos.x + 'px', top: popupPos.y + 'px' }"
        @mousedown.stop
        @click.stop
        @mouseenter="cancelHide"
        @mouseleave="scheduleHide"
      >
        <div class="wfmm-pop-head">
          <span class="wfmm-pop-kind">{{ popupKindText }}</span>
          <span class="wfmm-pop-label">{{ popupNode.label }}</span>
          <span v-if="popupNode.badge" class="wfmm-badge">{{ popupNode.badge }}</span>
        </div>
        <div class="wfmm-pop-body">
          <div v-for="(line, i) in popupLines" :key="i" class="wfmm-pop-line">{{ line }}</div>
        </div>
        <div class="wfmm-pop-foot">
          <span class="wfmm-pop-hint">{{ copied ? $t('common.copied') : (popupPinned ? $t('Wfmm.Label.Pinned') : $t('Wfmm.Hint.PinBubble')) }}</span>
          <button class="wfmm-btn wfmm-pop-copy" @click="copyPopup">{{ $t('common.copy') }}</button>
        </div>
      </div>

      <!--
        右键菜单（2026-09-23 新增）：用户诉求"折叠展开应该放到鼠标右键"。
        渲染在**视口层**（与气泡同理：canvas 带 scale/translate，放里面会被缩放变形）。
        菜单项按节点能力动态显示：有子节点才给折叠/展开；任何节点都能"展开全部后代 / 复制标签"。
      -->
      <div
        v-if="menuNode"
        ref="menuRef"
        class="wfmm-menu"
        :style="{ left: menuPos.x + 'px', top: menuPos.y + 'px' }"
        v-ctx-fit
        @mousedown.stop
        @click.stop
        @contextmenu.stop.prevent
      >
        <div class="wfmm-menu-head">{{ menuNode.label }}</div>
        <button
          v-if="isBranch(menuNode)"
          class="wfmm-menu-item"
          @click="menuToggleCollapse()"
        >{{ isFolded(menuNode) ? $t('Wfmm.Menu.Expand') : $t('Wfmm.Menu.Collapse') }}
          <span class="wfmm-menu-key">{{ isFolded(menuNode) ? '+' : '−' }}</span>
        </button>
        <button
          v-if="isBranch(menuNode)"
          class="wfmm-menu-item"
          @click="menuExpandSubtree()"
        >{{ $t('Wfmm.Menu.ExpandSubtree') }}</button>
        <button
          v-if="hasCollapsible"
          class="wfmm-menu-item"
          @click="menuToggleAll()"
        >{{ allCollapsed ? $t('Wfmm.Menu.ExpandAll') : $t('Wfmm.Menu.CollapseAll') }}
          <span class="wfmm-menu-key">{{ allCollapsed ? '+' : '−' }}</span>
        </button>
        <div class="wfmm-menu-sep"></div>
        <button class="wfmm-menu-item" @click="menuCopyLabel()">{{ $t('Wfmm.Menu.CopyLabel') }}</button>
      </div>

      <div v-if="!nodeCount" class="wfmm-empty">{{ $t('Wfmm.Status.WaitingEvents') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue'
// 布局也由纯函数模块提供：连线要接得上节点，坐标就必须与树形状一起算（可单测）
import {
  buildWorkflowMindmap,
  buildScopeMindmap,
  layoutFlow,
  layoutFlowAnchored,
  flowEdgePath,
  applyCollapse,
  autoCollapseIds,
  collapseChildCount,
  type MindNode,
  type FlowLayoutNode,
  type ToolSkillMap,
} from '@/components/js/utils/workflowMindmap'
// 技能显示名映射（2026-09-16）：工具名 → 技能库里的中文技能名；缓存非响应式，优先用 props.aiConfig
import { buildToolSkillMap } from '@/components/js/utils/aiSkillMap'
import { getCachedAiConfig } from '@/components/subcomponent/AiAgent/aiConfigBus'

// 2026-09-28 多语言：按当前界面语言取技能库显示名（languages 块回退链，未翻译落回基准语言）
const { t, locale } = useI18n()

const props = defineProps<{
  events: any[]
  task: any
  /**
   * AI 配置（可选）：`AiConfig.skills` 用于把工具节点的详情渲染成**技能库显示名**
   * （2026-09-16 用户要求）。未传时回退模块级缓存 `getCachedAiConfig()`；两者都没有则
   * 按工具名显示（不编造技能名）。
   */
  aiConfig?: any
  /**
   * 多会话作用域（2026-09-17 用户要求）：选中「任务名/漏洞名」等**上级节点**时传入该节点下的
   * 全部会话，流程图将渲染成"一条会话一个分支"的合并视图；为空则维持单会话视图（events/task）。
   */
  scopeGroups?: { title: string; status?: string; meta?: string; events?: any[]; task?: any }[] | null
  /** 作用域标题（任务名/漏洞名），仅多会话视图下用于根节点文案 */
  scopeTitle?: string
  /** 多会话视图的加载进度（由调用方维护；有值时工具条显示"正在加载 x/y"） */
  scopeLoading?: { done: number; total: number } | null
}>()

const viewportRef = ref<HTMLElement | null>(null)
const zoom = ref(1)
const pan = ref({ x: 0, y: 0 })
const dragging = ref(false)

// 工具名 → 技能显示名（技能库编译而来）。优先用外层传入的响应式配置，
// 回退模块级缓存（缓存非响应式，仅在未传 prop 时才用）。
// 2026-09-28 多语言：传当前界面语言码，技能名按 languages 块取（未翻译回退基准语言）
const toolSkillMap = computed<ToolSkillMap>(() =>
  buildToolSkillMap(props.aiConfig?.skills || getCachedAiConfig()?.skills, String(locale.value || '')))
// 多会话视图判定：**有会话列表就走合并视图**（哪怕只有 1 条——那样也符合"选中上级节点"的语义，
// 且根节点会写明是任务/漏洞作用域，避免用户误以为是单会话）
const isScopeView = computed<boolean>(() => Array.isArray(props.scopeGroups) && props.scopeGroups.length > 0)
/**
 * 树（**未折叠的完整树**）。
 *
 * 注意：折叠**不在这里做**——折叠必须在布局之前应用（见 `visibleTree`），
 * 因为 `layoutFlow` 是拿整棵树算坐标的，若渲染层自己跳过子节点，
 * 布局仍按完整树算 → 折起来的节点周围留一大片空白、连线还指向看不见的节点。
 */
const tree = computed<MindNode>(() => isScopeView.value
  ? buildScopeMindmap(props.scopeGroups as any, String(props.scopeTitle || ''), toolSkillMap.value)
  : buildWorkflowMindmap(props.events, props.task, toolSkillMap.value))

// ============================================================================
// 折叠 / 展开（2026-09-23；同日按用户实测反馈重做）
// ============================================================================
//
// 用户诉求（原话）：
//   "现在的折叠展开并不好用，当点击折叠直接就把整个节点全部折叠了，然后再也无法展开。
//    我希望的是那种长节点，或者分支节点非常多的时候自动折叠。另外就是折叠展开效果要支持
//    那种 子节点、或某个节点的折叠和展开，并且折叠展开应该放到鼠标右键，
//    然后在用户点击某个节点的时候旁边应该有那种折叠和展开的那种效果的图标，
//    双击自动折叠或自动展开。"
//
// 由此定下四条规则：
//   ① **自动折叠**：分支非常多 / 链路太长的节点默认折起（`autoCollapseIds` 给建议集合）；
//   ② **可单节点折、也可整支展开**：右键菜单既有"折叠该节点"，也有"展开该节点及其全部后代"；
//   ③ **入口在右键**：右键节点出菜单；
//   ④ **选中即出图标 + 双击切换**：点节点后旁边冒出 ＋/－，双击节点直接切换。
//
// 状态用 id 的 `Set`（不是节点布尔位）：树是 `computed`，事件增长就整棵重建，
// 写在节点上的状态会丢；id 按遍历顺序生成（`m1`/`m2`…），事件只追加时 id 稳定。
const collapsed = ref<Set<string>>(new Set())
/**
 * 用户**显式展开过**的节点（永久豁免自动折叠）。
 *
 * 没有它会出现死循环式的体验缺陷：自动折叠把某节点折起来 → 用户点开 → 树下一次重建
 * → 自动折叠又把它折回去 → 用户以为按钮坏了。故手动操作要"盖过"自动建议。
 */
const expandedByUser = ref<Set<string>>(new Set())

/** 该节点是否有可折叠的分支（渲染层据此决定要不要显示 ＋/－ 角标） */
const isBranch = (n: MindNode): boolean =>
  Array.isArray(n.children) && n.children.filter(Boolean).length > 0

/** 整棵树里所有"有子节点"的节点 id（供"一键折叠/展开"使用） */
const branchIds = computed<string[]>(() => {
  const ids: string[] = []
  const walk = (n: MindNode) => {
    if (isBranch(n)) ids.push(n.id)
    for (const c of n.children || []) if (c) walk(c)
  }
  walk(tree.value)
  return ids
})
const hasCollapsible = computed<boolean>(() => branchIds.value.length > 0)

/**
 * **自动折叠**的建议集合（后代 ≥12 个，或链路 ≥3 层），
 * 扣掉"用户显式展开过"的节点 —— 用户的意图永远优先于自动判据。
 */
const autoCollapsed = computed<string[]>(() =>
  autoCollapseIds(tree.value).filter((id) => !expandedByUser.value.has(id)))

/**
 * 最终生效的折叠集合。
 *
 * 语义：**用户手动折叠的** ∪ **自动建议里用户没展开过的**。
 * 自动建议是"计算属性派生"的，不会污染 `collapsed`（用户手动折的那份），
 * 也就不存在旧版"整集被清空后无法恢复"的问题（那是"折了展不开"的根因）。
 */
const effectiveCollapsed = computed<Set<string>>(() => {
  const s = new Set(collapsed.value)
  for (const id of autoCollapsed.value) s.add(id)
  return s
})

const allCollapsed = computed<boolean>(() =>
  branchIds.value.length > 0 && branchIds.value.every((id) => effectiveCollapsed.value.has(id)))

/** 节点的折叠状态判据（模板多处要用，统一走这一个函数，避免口径分散） */
const isFolded = (n: MindNode | null | undefined): boolean =>
  !!n && effectiveCollapsed.value.has(n.id)

/**
 * 折叠节点上的标记文案："被收起来了 N 项"。
 *
 * 数字取**被折叠遮住的全部后代数**（不是直接子节点数）——用户想知道的是
 * "这里一共藏了多少东西"，直接子节点数会低估（折一个阶段其实收起了几十条）。
 * 取数走 `tree`（原树），不能用可见树（那里 `children` 已被清空）。
 */
function foldedTagText(n: MindNode): string {
  const real = findNode(tree.value, n.id) || n
  return t('Wfmm.Label.FoldedCount', { n: collapseChildCount(real) })
}

/**
 * 切换折叠（角标 / 右键菜单 / 双击**共用这一个入口**）。
 *
 * 每次都换新 Set：`ref<Set>` 只在 `.value` 被赋新对象时才触发响应式，
 * 就地 `set.add/delete` 的话 Vue 看不到变化（这正是旧版"折了展不开"的成因之一）。
 */
function toggleCollapse(n: MindNode): void {
  if (!isBranch(n)) return
  // 先记锚点（用**当前**布局的坐标），再改折叠状态 ⇒ 布局重算后把它拉回原位
  setAnchor(n.id)
  const next = new Set(collapsed.value)
  const nextExpanded = new Set(expandedByUser.value)
  if (isFolded(n)) {
    // 当前是折的 → 展开：从手动集合移除，并登记"用户要它展开"
    next.delete(n.id)
    nextExpanded.add(n.id)
  } else {
    // 当前是开的 → 折叠：进手动集合，同时撤销"用户要它展开"的登记
    next.add(n.id)
    nextExpanded.delete(n.id)
  }
  collapsed.value = next
  expandedByUser.value = nextExpanded
}

/** 展开该节点**及其全部后代**（右键菜单"展开这一支"；把整支的折叠状态一次性清掉） */
function expandSubtree(n: MindNode): void {
  setAnchor(n.id)
  const ids: string[] = []
  const walk = (x: MindNode) => {
    ids.push(x.id)
    for (const c of x.children || []) if (c) walk(c)
  }
  walk(n)
  const next = new Set(collapsed.value)
  const nextExpanded = new Set(expandedByUser.value)
  for (const id of ids) {
    next.delete(id)
    nextExpanded.add(id)
  }
  collapsed.value = next
  expandedByUser.value = nextExpanded
}

/**
 * 一键折叠 / 展开全部。
 *
 * 语义：**只要还有任何一个分支是展开的，就全折**；全折了再点就全展开（单按钮双向，
 * 与工具条上的 `＋/－` 后缀一致）。
 */
function toggleAll(): void {
  // 全折/全展改的是整张图，没有"刚操作的那一个节点"可锚 ⇒ 锚根节点，
  // 让画布左上角保持稳定（否则整图会因行位大改而在视口里跳动）
  setAnchor(tree.value.id)
  if (allCollapsed.value) {
    // 全展开：清空手动集合，并把所有分支登记为"用户要它展开"（压过自动建议）
    collapsed.value = new Set()
    expandedByUser.value = new Set(branchIds.value)
  } else {
    // 折"分支节点"即可：父节点折起来，其后代自然不可见
    collapsed.value = new Set(branchIds.value)
    expandedByUser.value = new Set()
  }
}

/** 折叠后的可见树（未折叠时 `applyCollapse` 直接返回原树，零开销） */
const visibleTree = computed<MindNode>(() =>
  applyCollapse(tree.value, effectiveCollapsed.value, expandedByUser.value))

/** 节点总数（含根），用于工具条展示与"是否为空"判断 —— 统计的是**可见**节点数 */
const nodeCount = computed<number>(() => countNodes(visibleTree.value))
function countNodes(n: MindNode): number {
  if (!n) return 0
  return 1 + (n.children || []).reduce((s, c) => s + countNodes(c), 0)
}

// ============================================================================
// 选中节点（2026-09-23）：点节点 → 旁边出现 ＋/－ 角标；双击 → 直接切换折叠
// ============================================================================
//
// **一个曾经致命的陷阱（2026-09-23 实测打回，务必读）**：
//   判断"这个节点能不能折"时，**绝不能看 `visibleTree` 里的节点**。
//   `applyCollapse` 生成的折叠副本把 `children` 清空了，于是折叠态的节点
//   `isBranch()` 恒为 `false` ⇒ 双击在第一行就 return、角标 `v-if` 不成立、
//   右键菜单里两个折叠项也被 `v-if` 挡掉（菜单只剩"复制节点名称"）——
//   表现就是用户报的"折叠之后右键没有展开功能、双击也无法展开、再也展不开"。
//
//   **正确口径：一切"这个节点有什么能力"的判断都回到 `tree`（未折叠的原树）；
//   只有"它现在可见吗 / 它在哪"才看 `visibleTree`。** 两者职责必须分清。
const activeId = ref<string>('')
/**
 * 选中节点，取自**未折叠的原树**（`tree`）。
 *
 * 用原树而不是可见树的原因见上方陷阱说明：折叠副本会清空 `children`，
 * 拿它判 `isBranch` 必然误判成"不可折"，于是折了就再也展不开。
 */
const activeNode = computed<MindNode | null>(() =>
  activeId.value ? findNode(tree.value, activeId.value) : null)
function findNode(n: MindNode | null, id: string): MindNode | null {
  if (!n) return null
  if (n.id === id) return n
  for (const c of n.children || []) {
    const hit = findNode(c, id)
    if (hit) return hit
  }
  return null
}
/** 该节点当前是否**可见**（被上层折起来的节点不该再出角标，否则角标会飘在空处） */
function isVisible(id: string): boolean {
  return !!findNode(visibleTree.value, id)
}
/** 选中节点是否可见（角标的显示条件：可见 **且** 在原树里有子节点） */
const activeVisible = computed<boolean>(() => !!activeId.value && isVisible(activeId.value))

/** 选中节点的布局坐标（角标要贴着它的右边缘画） */
const EMPTY_LAYOUT: FlowLayoutNode = {
  node: { id: '', label: '', kind: 'result', status: 'info', children: [] },
  x: 0, y: 0, w: 0, h: 0, parentId: null,
}
const activeLayout = computed<FlowLayoutNode>(() =>
  layoutById.value.get(activeId.value) || EMPTY_LAYOUT)

/**
 * 双击节点：有子节点就直接折叠/展开（用户诉求"双击自动折叠或自动展开"）。
 *
 * 判据取自**原树**（见上方陷阱说明）：折叠态的节点在原树里仍有 `children`，
 * 所以"折了以后双击"依然能展开回来。这才是"双击切换"该有的语义。
 */
function onNodeDblClick(n: MindNode): void {
  const real = findNode(tree.value, n.id) || n
  if (!isBranch(real)) return
  toggleCollapse(real)
  // 双击时单击已先触发并选中，角标随之出现，与双击结果保持一致
  activeId.value = real.id
}

// ============================================================================
// 右键菜单（2026-09-23）：用户诉求"折叠展开应该放到鼠标右键"
// ============================================================================
const menuNode = ref<MindNode | null>(null)
const menuPos = ref({ x: 0, y: 0 })
const menuRef = ref<HTMLElement | null>(null)

function onNodeContextMenu(n: MindNode, e: MouseEvent): void {
  const vp = viewportRef.value
  if (!vp) return
  const vr = vp.getBoundingClientRect()
  activeId.value = n.id
  // 菜单上的一切能力判断都要基于**原树**里的那个节点：折叠副本会清空 children，
  // 直接拿副本判 `isBranch` 会让"折叠该节点/展开该节点/展开这一支"三项全部消失
  // （用户实测反馈："折叠状态鼠标右键应该有展开的功能"，当时菜单只剩"复制节点名称"）。
  menuNode.value = findNode(tree.value, n.id) || n
  menuPos.value = { x: e.clientX - vr.left, y: e.clientY - vr.top }
  // 右键时关掉详情气泡，避免两个浮层叠在一起
  popupPinned.value = false
  popupNode.value = null
  void clampMenu()
}

/** 菜单贴近视口边缘时回收到可视区内（否则会被 overflow:hidden 裁掉一半） */
async function clampMenu(): Promise<void> {
  await nextTick()
  const vp = viewportRef.value
  const el = menuRef.value
  if (!vp || !el) return
  const vr = vp.getBoundingClientRect()
  const mr = el.getBoundingClientRect()
  menuPos.value = {
    x: Math.min(Math.max(4, menuPos.value.x), Math.max(4, vr.width - mr.width - 4)),
    y: Math.min(Math.max(4, menuPos.value.y), Math.max(4, vr.height - mr.height - 4)),
  }
}
function closeMenu(): void {
  menuNode.value = null
}
/** 菜单项共用的收尾：先关菜单（避免菜单还浮着），再对**原树节点**执行操作 */
function menuToggleCollapse(): void {
  const n = menuNode.value
  closeMenu()
  if (n) toggleCollapse(n)
}
function menuExpandSubtree(): void {
  const n = menuNode.value
  closeMenu()
  if (n) expandSubtree(n)
}
function menuToggleAll(): void {
  closeMenu()
  toggleAll()
}
async function menuCopyLabel(): Promise<void> {
  const n = menuNode.value
  closeMenu()
  if (n) await copyText(n.label)
}

// ============================================================================
// 布局与连线（2026-09-23）：坐标由纯函数算出，这里只做"取用 + 组装连线"
// ============================================================================

/**
 * **折叠锚点**（2026-09-23 新增，修"折叠后找不到刚折的那个节点"）。
 *
 * 折叠会把整支子树压成 1 行 ⇒ 行位被回收 ⇒ 该节点自己**及其后面的所有兄弟节点整体上移**
 * （实测折叠一个缺陷节点，它自己从 y=70 跳到 y=0）。用户刚点完折叠、视线正盯着它，
 * 结果它连同周围一起跳走。
 *
 * 故折叠/展开前记下"刚操作的那个节点 + 它当前的 y"，布局完成后让画布**刚体平移**，
 * 把它拉回原来的 y（见 `layoutFlowAnchored`）。这样：
 *   - 被操作的节点在屏幕上**原位不动**；
 *   - 其它节点的**相对位置一个都没变**（整体平移，不会互相挤压）。
 *
 * 仅由"用户主动折/展"与"展开整支"写入；切换会话/作用域时清空（那时本来就该重新适应）。
 */
const anchor = ref<{ id: string; y: number } | null>(null)

/** 记下当前布局里某节点的 y，作为折叠锚点（节点不可见时清空锚点） */
function setAnchor(id: string): void {
  const hit = layout.value.nodes.find((n) => n.node.id === id)
  anchor.value = hit ? { id, y: hit.y } : null
}

const layout = computed(() => {
  const a = anchor.value
  return a
    ? layoutFlowAnchored(visibleTree.value, a.id, a.y)
    : layoutFlow(visibleTree.value)
})

/** id → 已布局节点（连线要按 id 找回父节点坐标） */
const layoutById = computed<Map<string, FlowLayoutNode>>(() => {
  const m = new Map<string, FlowLayoutNode>()
  for (const n of layout.value.nodes) m.set(n.node.id, n)
  return m
})

/**
 * 连线（父 → 子）。
 *
 * 颜色按**子节点状态**上色（成功绿/失败红/警告琥珀），而不是按父节点——
 * 用户看流程图时关心的是"这一步的结论如何"，让它自己那条线说话最直观。
 */
const edges = computed(() =>
  layout.value.nodes
    .filter((n) => n.parentId)
    .map((n) => {
      const from = layoutById.value.get(n.parentId)
      if (!from) return null
      return { key: from.node.id + '-' + n.node.id, d: flowEdgePath(from, n), status: n.node.status }
    })
    .filter(Boolean) as { key: string; d: string; status: string }[],
)

// ============================================================================
// 详情气泡（2026-09-16）：悬停或点击节点 → 展示该步骤详情
// ============================================================================
//
// 用户诉求："每个步骤都应该是气泡框，点击或鼠标经过的时候显示详情，而且**只要一些关键的步骤**
// 自动生成气泡"。故：
//   - 每个节点都能悬停/点击出气泡（气泡内容来自树构建时生成的 `tips`，缺失时回退 detail）；
//   - 关键步骤（`node.key`）的 `tips` 是**自动生成**的结构化内容（工具次数 / 验证结论 / 判定依据…）。
//
// 交互约定：
//   - 悬停：延迟 180ms 出现（避免鼠标扫过时气泡乱闪），移开 260ms 后消失（留出移入气泡的时间）；
//   - 点击：**固定**气泡（可滚动/选中文字），点击空白处或按 Esc 关闭；
//   - 拖拽平移（mousedown 拖动）不触发固定：位移超过阈值即视为拖拽，忽略随后的 click。
const popupNode = ref<MindNode | null>(null)
const popupPos = ref({ x: 0, y: 0 })
const popupPinned = ref(false)
const popRef = ref<HTMLElement | null>(null)
const copied = ref(false)
const HOVER_SHOW_MS = 180
const HOVER_HIDE_MS = 260
let showTimer: ReturnType<typeof setTimeout> | null = null
let hideTimer: ReturnType<typeof setTimeout> | null = null
let copiedTimer: ReturnType<typeof setTimeout> | null = null

/** 类别 → 标签（气泡头部的小胶囊；未知类别原样显示，不吞数据） */
const KIND_LABEL = computed<Record<string, string>>(() => ({
  root: t('VulnDetail.Field.Session'),
  session: t('VulnDetail.Field.Session'),
  stage: t('Wfmm.Field.Stage'),
  group: t('Wfmm.Field.Group'),
  finding: t('AiAgent.Tag.VulnVerify'),
  tool: t('Wfmm.Field.ToolCalls'),
  verdict: t('Wfmm.Field.VerifyConclusion'),
  report: t('common.reportVuln'),
  error: t('Overview.Status.Error'),
  result: t('Wfmm.Label.Result'),
}))
const kindLabel = (k: string): string => KIND_LABEL.value[k] || k
// 气泡头部的小胶囊文案：多会话视图的根节点是**作用域**（任务/漏洞），不是"会话"，
// 否则用户会以为是某一条会话的详情。
const popupKindText = computed<string>(() => {
  const n = popupNode.value
  if (!n) return ''
  if (n.kind === 'root' && isScopeView.value && n.id === tree.value.id) return t('Wfmm.Field.Scope')
  return kindLabel(n.kind)
})

/** 气泡正文：优先自动生成的 tips（不截断），否则回退节点内的一行 detail */
const popupLines = computed<string[]>(() => {
  const n = popupNode.value
  if (!n) return []
  const lines = (n.tips && n.tips.length ? n.tips : [n.detail || '']).map((s) => String(s || '').trim())
  const out = lines.filter(Boolean)
  return out.length ? out : [t('Wfmm.Empty.NoMoreDetail')]
})

/** 把节点屏幕坐标换算成视口内坐标（视口不缩放，故气泡不会被放大/裁剪） */
function showPopup(node: MindNode, el: HTMLElement): void {
  const vp = viewportRef.value
  if (!vp || !el) return
  const vr = vp.getBoundingClientRect()
  const nr = el.getBoundingClientRect()
  popupNode.value = node
  popupPos.value = { x: nr.left - vr.left, y: nr.bottom - vr.top + 6 }
  void clampPopup()
}

/** 气泡贴近视口边缘时回收到可视区内（否则会被 overflow:hidden 裁掉一半） */
async function clampPopup(): Promise<void> {
  await nextTick()
  const vp = viewportRef.value
  const el = popRef.value
  if (!vp || !el) return
  const vr = vp.getBoundingClientRect()
  const pr = el.getBoundingClientRect()
  popupPos.value = {
    x: Math.min(Math.max(4, popupPos.value.x), Math.max(4, vr.width - pr.width - 4)),
    y: Math.min(Math.max(4, popupPos.value.y), Math.max(4, vr.height - pr.height - 4)),
  }
}

function cancelHide(): void {
  if (hideTimer) { clearTimeout(hideTimer); hideTimer = null }
}
function scheduleHide(): void {
  if (popupPinned.value) return // 已固定的气泡不因鼠标移开而消失
  cancelHide()
  hideTimer = setTimeout(() => {
    hideTimer = null
    if (!popupPinned.value) popupNode.value = null
  }, HOVER_HIDE_MS)
}

function onNodeEnter(node: MindNode, e: MouseEvent): void {
  if (popupPinned.value || dragging.value) return
  const el = e.currentTarget as HTMLElement
  cancelHide()
  if (showTimer) clearTimeout(showTimer)
  showTimer = setTimeout(() => {
    showTimer = null
    if (!popupPinned.value && !dragging.value) showPopup(node, el)
  }, HOVER_SHOW_MS)
}
function onNodeLeave(): void {
  if (showTimer) { clearTimeout(showTimer); showTimer = null }
  scheduleHide()
}
function onNodePick(node: MindNode, e: MouseEvent): void {
  if (dragMoved) return // 拖拽平移结束时不要顺手固定气泡
  const el = e.currentTarget as HTMLElement
  // 传入的 node 来自可见树（折叠副本），能力判断要用原树那个，故先归一化
  const real = findNode(tree.value, node.id) || node
  // 点节点同时把它置为"选中"：它旁边会冒出 ＋/－ 角标（用户诉求"点击某个节点的时候
  // 旁边应该有那种折叠和展开的那种效果的图标"）
  activeId.value = real.id
  closeMenu()
  cancelHide()
  // 气泡内容用**可见树里的那个**：折叠态要显示统计文案 + 原标签作为副标题
  if (popupPinned.value && popupNode.value?.id === real.id) {
    unpinPopup()
    return
  }
  popupPinned.value = true
  showPopup(node, el)
}
function unpinPopup(): void {
  popupPinned.value = false
  popupNode.value = null
}
/** 点击视口空白处：关掉已固定的气泡、收起右键菜单、取消选中（角标随之消失） */
function onViewportClick(): void {
  closeMenu()
  activeId.value = ''
  if (popupPinned.value) unpinPopup()
}

/**
 * 复制文本到剪贴板（气泡的"复制"与右键菜单的"复制标签"共用）。
 * 无剪贴板权限时降级为临时 textarea + `execCommand`（与 AI 面板的复制气泡同款兜底）。
 */
async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    document.body.removeChild(ta)
  }
}

async function copyPopup(): Promise<void> {
  const n = popupNode.value
  if (!n) return
  await copyText([n.label, ...popupLines.value].join('\n'))
  copied.value = true
  if (copiedTimer) clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => { copied.value = false; copiedTimer = null }, 1500)
}

/**
 * Esc 的优先级：**右键菜单 → 固定的气泡 → 全屏**。
 *
 * 顺序刻意按"浮层的深浅"排——全屏下用户按 Esc 的**第一意图通常是关掉最上面那层浮层**，
 * 若直接退全屏，用户会觉得"我只是想关个菜单，结果整个图跳回去了"。
 */
function onKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Escape') return
  if (menuNode.value) {
    closeMenu()
    return
  }
  if (popupPinned.value) {
    unpinPopup()
    return
  }
  if (isFullscreen.value) exitFullscreen()
}
onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('fullscreenchange', onFullscreenChange)
})

// ============================================================================
// 全屏（2026-09-23）
// ============================================================================
//
// 用**浏览器 Fullscreen API 优先**（`requestFullscreen()`）：让流程图占满整个屏幕，
// 而不是只占满"AI 面板"那一块——用户要的是"全屏显示的效果"。
// 失败时（Electron 某些配置下会被拒绝 / 非安全上下文 / 权限缺失）**降级为"铺满面板"**：
// 给根元素加 `is-fullscreen` 类，用 `position: fixed` 覆盖视口。
// 两条路都走同一个 `isFullscreen` 状态，故按钮文案与 Esc 行为一致。
const rootRef = ref<HTMLElement | null>(null)
const isFullscreen = ref(false)
/** 是否走的是"降级铺满"（浏览器全屏失败时为 true） */
let fallbackFullscreen = false

function onFullscreenChange(): void {
  // 浏览器全屏被用户用 F11 / 系统手势退出时，同步状态（否则按钮文案会卡在"退出全屏"）
  if (!document.fullscreenElement && !fallbackFullscreen) isFullscreen.value = false
}

async function toggleFullscreen(): Promise<void> {
  if (isFullscreen.value) {
    exitFullscreen()
    return
  }
  const el: any = rootRef.value
  try {
    if (el && typeof el.requestFullscreen === 'function') await el.requestFullscreen()
    fallbackFullscreen = false
  } catch {
    // 降级：铺满视口（不影响功能，视觉效果接近）
    fallbackFullscreen = true
  }
  isFullscreen.value = true
  // 尺寸变了（视口远大于原面板）→ 重新适应窗口，否则图表还按旧缩放显示在左上角
  await nextTick()
  fitView()
}

function exitFullscreen(): void {
  const wasFallback = fallbackFullscreen
  fallbackFullscreen = false
  isFullscreen.value = false
  if (!wasFallback && document.fullscreenElement) void document.exitFullscreen().catch(() => {})
  void nextTick().then(() => fitView())
}

const MIN_ZOOM = 0.25
const MAX_ZOOM = 3

function clampZoom(z: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, z))
}

/** 以视口中心为锚点缩放（避免缩放时内容"跑飞"） */
function zoomBy(delta: number): void {
  const el = viewportRef.value
  if (!el) {
    zoom.value = clampZoom(zoom.value + delta)
    return
  }
  const rect = el.getBoundingClientRect()
  const cx = rect.width / 2
  const cy = rect.height / 2
  const next = clampZoom(zoom.value + delta)
  const ratio = next / zoom.value
  // 保持视口中心对应的内容点不动：p' = c - (c - p) * ratio
  pan.value = {
    x: cx - (cx - pan.value.x) * ratio,
    y: cy - (cy - pan.value.y) * ratio,
  }
  zoom.value = next
}

function resetView(): void {
  zoom.value = 1
  pan.value = { x: 0, y: 0 }
}

/** 适应窗口：缩放到内容刚好放下（留 24px 边距），并左上对齐 */
async function fitView(): Promise<void> {
  await nextTick()
  const el = viewportRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const cw = layout.value.width || 1
  const ch = layout.value.height || 1
  const scale = clampZoom(Math.min((rect.width - 24) / cw, (rect.height - 24) / ch))
  zoom.value = Math.min(1, scale) // 内容比窗口小时不放大（否则越点越小）
  pan.value = { x: 12, y: 12 }
}

/**
 * 滚轮缩放：**必须带 Ctrl/⌘** 才拦截（与浏览器惯例一致），
 * 否则用户在页面上滚轮浏览时会被"突然缩放"困住——不按修饰键时让事件冒泡去滚动页面。
 */
function onWheel(e: WheelEvent): void {
  if (!e.ctrlKey && !e.metaKey) return
  e.preventDefault()
  zoomBy(e.deltaY < 0 ? 0.1 : -0.1)
}

let dragStart: { x: number; y: number; px: number; py: number } | null = null
// 拖拽与点击的区分（2026-09-16）：平移是"在节点上按下也能拖"，若不区分，
// 每次拖动松手都会顺带把该节点的详情气泡固定住。
let dragMoved = false
function startDrag(e: MouseEvent): void {
  // 只响应左键；且在节点上按下时也允许拖拽（流程图里点节点无副作用）
  if (e.button !== 0) return
  dragging.value = true
  dragMoved = false
  dragStart = { x: e.clientX, y: e.clientY, px: pan.value.x, py: pan.value.y }
  window.addEventListener('mousemove', onDrag)
  window.addEventListener('mouseup', endDrag)
}
function onDrag(e: MouseEvent): void {
  if (!dragStart) return
  if (Math.abs(e.clientX - dragStart.x) > 3 || Math.abs(e.clientY - dragStart.y) > 3) dragMoved = true
  pan.value = { x: dragStart.px + (e.clientX - dragStart.x), y: dragStart.py + (e.clientY - dragStart.y) }
}
function endDrag(): void {
  dragging.value = false
  dragStart = null
  window.removeEventListener('mousemove', onDrag)
  window.removeEventListener('mouseup', endDrag)
  // dragMoved 不在此处复位：click 事件在 mouseup 之后才派发，需留到 onNodePick 判断
}

// 切换视图 / 作用域 / 有无数据时重新适应窗口（新流程图尺寸不同，沿用旧缩放会显示不全）。
//
// 判据演进：
//   - 2026-09-16：节点数 + 根标签（同一会话内事件增长不触发，避免用户手动缩放被反复重置）；
//   - 2026-09-17：加入「是否多会话视图 + 会话条数」——多工作流视图动辄十条会话、
//     树高上千像素，不自动适应的话用户只能看到最上面一两条，必须手点「适应」才找得到其余会话；
//   - 2026-09-23：改用**画布实际尺寸**（width×height）——横向流程图是"宽"而不是"高"，
//     沿用旧的"节点数"判据在横向布局下几乎不变化，进入视图时右侧一大截落在视口外；
//   - 2026-09-23（折叠）：**把折叠/展开从判据里彻底摘出去**。
//     上一版把 `layout.width/height` 放进判据，等于"只要画布尺寸变了就 resetView + fitView"——
//     而折叠/展开**必然**改变画布尺寸（收起来就小、摊开就大）⇒ 用户每折一次，
//     视图就被重置并重新缩放 ⇒ **刚折的那个节点被缩放/位移推走，找不到了**。
//     折叠是"局部聚焦"操作，必须**保持 zoom / pan 完全不动**
//     （折叠后的节点在屏幕上原位变成折叠样式，用户视线不用离开）。
//     ⇒ 判据只保留"**是什么图**"的语义量：
//       ① 有无数据（`nodeCount > 1`，空态 ↔ 有数据时才需要适应）
//       ② 根标签变了（换会话 / 换作用域）
//       ③ **是否多会话视图 + 会话条数**（视图形态切换，与折叠无关）
//     不再引用 `layout` / `visibleCount` / `nodeCount` 的**数量变化**。
//     首次进入的 "immediate + fitView" 行为不受影响（此时必然需要适应一次）。
watch(
  () => [
    nodeCount.value > 1,
    tree.value.label,
    isScopeView.value,
    props.scopeTitle || '', // 注意：`scopeTitle` 是 **prop**，不是 ref —— 写成 `scopeTitle.value` 会 ReferenceError
    (props.scopeGroups || []).length,
  ].join('|'),
  async () => {
    anchor.value = null // 换图了，旧的折叠锚点失效
    resetView()
    await nextTick()
    fitView()
  },
  { immediate: true },
)

// 组件卸载时清理全局拖拽监听与键盘监听（否则切走后仍在监听 mousemove/keydown），
// 并清掉三个定时器（悬停延迟/隐藏延迟/复制提示），避免卸载后仍修改状态。
onBeforeUnmount(() => {
  window.removeEventListener('mousemove', onDrag)
  window.removeEventListener('mouseup', endDrag)
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  // 组件被卸载（切走页签）时若仍处于全屏，必须退出：否则全屏元素被卸载后
  // 浏览器会留在"全屏但内容空白"的状态，用户只能按 Esc 自救。
  if (document.fullscreenElement) void document.exitFullscreen().catch(() => {})
  for (const t of [showTimer, hideTimer, copiedTimer]) if (t) clearTimeout(t)
  showTimer = null; hideTimer = null; copiedTimer = null
})
</script>

<style scoped>
.wfmm {
  display: flex; flex-direction: column; flex: 1; min-height: 0;
  background: #fff; border: 1px solid #e5e9f0; border-radius: 8px; overflow: hidden;
}
/* ===== 全屏（2026-09-23）=====
   浏览器全屏 API 成功时，元素本身已是全屏（这里只把圆角/边框去掉，占满整个屏幕）；
   失败降级时靠 `position: fixed` 铺满视口。两条路共用同一套样式。 */
.wfmm.is-fullscreen {
  position: fixed; inset: 0; z-index: 9999;
  border-radius: 0; border: none;
}
.wfmm.is-fullscreen .wfmm-viewport { background-size: 22px 22px; }
.wfmm-toolbar {
  display: flex; align-items: center; gap: 8px; flex-shrink: 0;
  padding: 8px 12px; border-bottom: 1px solid #eef2f7; background: #f8fafc;
}
.wfmm-title { font-size: 13px; font-weight: 600; color: #1e293b; }
.wfmm-count { font-size: 12px; color: #94a3b8; }
.wfmm-flex { flex: 1; }
/* 作用域徽标（多会话视图）：明确告诉用户"这是节点下的全部工作流"，不是某一条会话 */
.wfmm-scope {
  font-size: 11.5px; font-weight: 600; color: #1d4ed8;
  background: #eff6ff; border: 1px solid #bfdbfe; border-radius: 999px; padding: 1px 9px;
  max-width: 320px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.wfmm-loading { font-size: 11px; color: #b45309; }
.wfmm-btn {
  padding: 3px 9px; font-size: 12px; color: #475569; background: #fff;
  border: 1px solid #d8dee9; border-radius: 6px; cursor: pointer; line-height: 1.6;
}
.wfmm-btn:hover { background: #f1f5f9; border-color: #c3ccd9; }
/* 按钮上的 ＋/－ 后缀（折叠/展开全部）：与文字同色但更淡，表明当前将执行的动作 */
.wfmm-btn-suffix { margin-left: 3px; font-weight: 700; color: #94a3b8; }
.wfmm-zoom {
  min-width: 44px; text-align: center; font-size: 12px; color: #475569;
  font-family: Consolas, Monaco, monospace;
}
.wfmm-viewport {
  position: relative; flex: 1; min-height: 0; overflow: hidden;
  background: #fbfcfe; cursor: grab;
  /* 细网格背景：让"平移/缩放"有参照物，否则拖动时看不出在动 */
  background-image: radial-gradient(circle, #dfe6ef 1px, transparent 1px);
  background-size: 18px 18px;
}
.wfmm-viewport.dragging { cursor: grabbing; }
/* 画布：尺寸由布局决定（组件内联 width/height），节点与连线都绝对定位在其中 */
.wfmm-canvas { position: relative; transform-origin: 0 0; }
.wfmm-edges { position: absolute; left: 0; top: 0; overflow: visible; pointer-events: none; }
.wfmm-edge { stroke: #c9d3e0; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
/* 线按**子节点状态**上色：看流程图时关心"这一步结论如何" */
.wfmm-edge.e-ok { stroke: #86c99c; }
.wfmm-edge.e-fail { stroke: #e8a0a0; }
.wfmm-edge.e-warn { stroke: #e8c46a; }
.wfmm-edge.e-running { stroke: #a9c7f5; }

.wfmm-node {
  position: absolute;
  display: flex; flex-direction: column; gap: 2px;
  box-sizing: border-box;
  padding: 6px 10px; border-radius: 8px; background: #fff;
  border: 1px solid #dbe3ec; box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
  cursor: pointer; overflow: hidden;
}
/* 悬停高亮：气泡框可点（详情气泡），需要可点击的视觉反馈 */
.wfmm-node:hover { border-color: #93b4f6; box-shadow: 0 2px 8px rgba(37, 99, 235, .14); }
.wfmm-node-main { display: flex; align-items: center; gap: 6px; min-width: 0; }
.wfmm-label {
  font-size: 12.5px; color: #1e293b; line-height: 1.5;
  /* 流程图节点必须**保持固定宽度**，否则连线接不上：因此标签单行省略（完整内容进气泡/title） */
  flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.wfmm-detail {
  font-size: 11.5px; color: #94a3b8; line-height: 1.5;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
/* 徽标：数量/结论短文本（如 3、成功、×2），渲染在标题右侧的胶囊里 */
.wfmm-badge {
  font-size: 10.5px; font-weight: 600; padding: 1px 7px; border-radius: 999px;
  background: #eef2f7; color: #475569; white-space: nowrap; flex: 0 0 auto;
}
/* ===== 选中态（2026-09-23）=====
   点节点后它变成"选中"：边框加粗 + 外发光，表示"这个节点旁边的 ＋/－ 是属于它的"。 */
.wfmm-node.is-active {
  border-color: #2563eb;
  box-shadow: 0 0 0 2px rgba(37, 99, 235, .18), 0 2px 8px rgba(37, 99, 235, .16);
}
/* ===== 折叠开关（2026-09-23 重做：移到节点**外层**，只给选中节点画）=====
   用户诉求："在用户点击某个节点的时候旁边应该有那种折叠和展开的那种效果的图标"。
   旧做法把它放在节点内部并给每个节点都挂一个 —— 既与标签抢横向空间（节点宽度固定，
   角标会被 overflow 裁掉），又让图上一片 ＋/－ 噪声。现在只在选中节点右侧浮出**一个**。
   未折叠显示 −（点它收起来），已折叠显示 +（点它展开）。 */
.wfmm-fold {
  position: absolute;
  width: 20px; height: 20px; padding: 0; border-radius: 50%;
  display: flex; align-items: center; justify-content: center;
  font-size: 13px; font-weight: 700; line-height: 1;
  color: #475569; background: #fff; border: 1px solid #cbd5e1;
  box-shadow: 0 1px 4px rgba(15, 23, 42, .12);
  cursor: pointer; z-index: 3; transition: color .12s, border-color .12s, background .12s, transform .12s;
}
.wfmm-fold:hover { color: #2563eb; border-color: #93b4f6; background: #eff6ff; transform: scale(1.12); }
/* 已折叠态：蓝色实心，与"可以展开"形成明确的视觉引导 */
.wfmm-fold.is-folded { color: #fff; background: #2563eb; border-color: #2563eb; }
.wfmm-fold.is-folded:hover { background: #1d4ed8; border-color: #1d4ed8; }
/* 折叠态节点：虚线边框 + 斜纹底，一眼看出"这里还有东西被收起来了" */
.wfmm-node.is-collapsed {
  border-style: dashed;
  border-color: #f59e0b;
  background-image: repeating-linear-gradient(
    45deg, rgba(245, 158, 11, .14) 0 6px, transparent 6px 12px);
  box-shadow: 0 0 0 2px rgba(245, 158, 11, .22), 0 1px 3px rgba(15, 23, 42, .10);
}
.wfmm-node.is-collapsed .wfmm-label { color: #92400e; font-weight: 600; }
/*
  折叠标记胶囊：叠在节点**右下角内侧**。
  位置约束：`.wfmm-node` 是 `overflow: hidden`（否则标签会溢出节点、把连线遮住），
  所以标记**不能越出节点边界**，只能放在节点内部右下角。
  为不挡住标签，折叠态节点的标签会自动让出右侧空间（见下方 `.is-collapsed .wfmm-label`）。
  为什么必须做成"实心高对比胶囊"而不是只靠边框/底色：
    - 斜纹底在小缩放下糊成一片灰；
    - 虚线边框在 50% 缩放下已经看不出虚实；
    - 而折叠节点与"本来就是叶子的节点"必须**一眼可分**，否则用户只能一个个点开试。
  用琥珀实心 + 白字 + 投影，在任何缩放下都是一个明确的色点。
*/
.wfmm-folded-tag {
  position: absolute;
  right: 4px; bottom: 3px;
  display: inline-flex; align-items: center; gap: 3px;
  height: 15px; padding: 0 6px 0 4px;
  border-radius: 8px;
  font-size: 10px; font-weight: 700; line-height: 1;
  color: #fff; background: #f59e0b;
  box-shadow: 0 1px 3px rgba(120, 53, 15, .38);
  white-space: nowrap;
  pointer-events: none;
  z-index: 2;
}
.wfmm-folded-icon { font-size: 11px; font-weight: 800; opacity: .95; }
/* 折叠态节点：标签给右下角的胶囊让出空间，避免文字被胶囊压住 */
.wfmm-node.is-collapsed .wfmm-label { padding-right: 62px; }
/* 选中态的折叠节点：把胶囊换成蓝色，与角标 ＋/－ 呼应 */
.wfmm-node.is-collapsed.is-active .wfmm-folded-tag {
  background: #2563eb;
  box-shadow: 0 1px 3px rgba(30, 64, 175, .45);
}
.wfmm-node.s-ok .wfmm-badge { background: #dcfce7; color: #15803d; }
.wfmm-node.s-fail .wfmm-badge { background: #fee2e2; color: #b91c1c; }
.wfmm-node.s-warn .wfmm-badge { background: #fef3c7; color: #b45309; }
/* 类别配色（左边框 + 浅底）：一眼区分"目标 / 阶段 / 缺陷 / 工具 / 结论" */
.wfmm-node.k-root { border-left: 3px solid #2563eb; background: #eff6ff; }
.wfmm-node.k-root .wfmm-label { font-weight: 600; }
/* 会话节点（多会话作用域下每条会话一个分支） */
.wfmm-node.k-session { border-left: 3px solid #0f766e; background: #f0fdfa; }
.wfmm-node.k-session .wfmm-label { font-weight: 600; color: #0f172a; }
.wfmm-node.k-stage { border-left: 3px solid #7c3aed; background: #f5f3ff; }
.wfmm-node.k-stage .wfmm-label { font-weight: 600; }
/* 聚合分组：比叶子更醒目（加粗 + 浅灰底），让"分支容器"与"条目"一眼可分 */
.wfmm-node.k-group { border-left: 3px solid #334155; background: #f1f5f9; }
.wfmm-node.k-group .wfmm-label { font-weight: 600; color: #0f172a; }
/* 缺陷分支（从「代码审计」分出的那条线） */
.wfmm-node.k-finding { border-left: 3px solid #d97706; background: #fffbeb; }
.wfmm-node.k-finding .wfmm-label { font-weight: 600; }
/* 工具调用（每个工具一个节点，标签含次数） */
.wfmm-node.k-tool { border-left: 3px solid #0ea5e9; background: #f0f9ff; }
/* AI 验证结论（误报 / POC 成功 / 上报漏洞）——链路末端，靠状态描边表达成败 */
.wfmm-node.k-verdict { border-left: 3px solid #16a34a; background: #f0fdf4; }
.wfmm-node.k-verdict .wfmm-label { font-weight: 600; }
.wfmm-node.k-report { border-left: 3px solid #15803d; background: #f0fdf4; }
.wfmm-node.k-error { border-left: 3px solid #dc2626; background: #fef2f2; }
.wfmm-node.k-result { border-left: 3px solid #16a34a; background: #f0fdf4; }
/* 状态描边（成功/失败/警告/进行中） */
.wfmm-node.s-ok { box-shadow: 0 0 0 1px #86efac inset; }
.wfmm-node.s-fail { box-shadow: 0 0 0 1px #fca5a5 inset; }
.wfmm-node.s-warn { box-shadow: 0 0 0 1px #fcd34d inset; }
.wfmm-node.s-running { box-shadow: 0 0 0 1px #93c5fd inset; }
.wfmm-node.is-key { box-shadow: 0 1px 3px rgba(15, 23, 42, .09); }
.wfmm-empty {
  position: absolute; inset: 0; display: flex; align-items: center; justify-content: center;
  font-size: 12.5px; color: #94a3b8;
}

/* ===== 右键菜单（2026-09-23）=====
   用户诉求："折叠展开应该放到鼠标右键"。与气泡同理渲染在视口层（不受缩放影响）。
   菜单项顺序按"操作粒度"排：本节点 → 本支 → 全部 → 复制。 */
.wfmm-menu {
  position: absolute; z-index: 8;
  min-width: 176px; padding: 4px;
  display: flex; flex-direction: column;
  background: #fff; border: 1px solid #cbd5e1; border-radius: 8px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, .18);
  cursor: default;
}
/* 菜单头部：显示是哪个节点的菜单（长标签单行省略，完整内容看气泡） */
.wfmm-menu-head {
  padding: 5px 9px 6px; font-size: 11.5px; font-weight: 600; color: #334155;
  border-bottom: 1px solid #eef2f7; margin-bottom: 3px;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 260px;
}
.wfmm-menu-item {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  padding: 6px 9px; border: none; border-radius: 6px; background: transparent;
  font-size: 12.5px; color: #1e293b; text-align: left; cursor: pointer;
}
.wfmm-menu-item:hover { background: #eff6ff; color: #2563eb; }
/* 快捷键提示（＋/－），靠右灰显 */
.wfmm-menu-key {
  font-size: 12px; font-weight: 700; color: #94a3b8; flex: 0 0 auto;
}
.wfmm-menu-item:hover .wfmm-menu-key { color: #2563eb; }
.wfmm-menu-sep { height: 1px; background: #eef2f7; margin: 3px 0; }

/* ===== 详情气泡（2026-09-16）=====
   渲染在视口层（非 canvas），所以不受缩放影响；坐标由节点屏幕矩形换算而来。 */
.wfmm-pop {
  position: absolute; z-index: 5;
  min-width: 220px; max-width: 420px; max-height: 320px;
  display: flex; flex-direction: column; gap: 6px;
  padding: 10px 12px; background: #fff;
  border: 1px solid #cbd5e1; border-radius: 10px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, .16);
  cursor: default;
}
.wfmm-pop.pinned { border-color: #4a80f0; box-shadow: 0 8px 24px rgba(37, 99, 235, .22); }
.wfmm-pop-head { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.wfmm-pop-kind {
  font-size: 10.5px; font-weight: 600; color: #4a80f0;
  background: #eff6ff; border-radius: 999px; padding: 1px 7px; flex: 0 0 auto;
}
.wfmm-pop-label { font-size: 12.5px; font-weight: 600; color: #0f172a; word-break: break-all; }
.wfmm-pop-body { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; gap: 4px; }
.wfmm-pop-line {
  font-size: 11.5px; color: #334155; line-height: 1.65;
  word-break: break-all; white-space: pre-wrap;
}
.wfmm-pop-foot { display: flex; align-items: center; gap: 8px; border-top: 1px solid #f1f5f9; padding-top: 6px; }
.wfmm-pop-hint { flex: 1; font-size: 10.5px; color: #94a3b8; }
.wfmm-pop-copy { padding: 1px 8px; font-size: 11px; }
/* 工具条上的发现性提示 */
.wfmm-hint { font-size: 11px; color: #b6c1cf; }
</style>
