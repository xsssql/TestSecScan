<!-- src/components/TitleBar.vue -->
<!--
  自绘标题栏（2026-09-24 新增，用户需求）

  由来：主窗口此前是**系统原生边框**（原生标题栏 + 原生菜单栏 + 原生三个按钮）。
  用户要求重绘为现代化的精美好看样式，并带鼠标经过的灵动效果。

  组成（左 → 右）：
    ① 品牌区：图标 + 渐变字标；
    ② 菜单栏（Win/Linux 自绘）：悬停切换根菜单、二级飞出、当前语言打勾、分隔线；
    ③ 拖动留白：占据剩余宽度，整条标题栏都是窗口拖动区；
    ④ 窗口按钮：最小化 / 最大化·还原 / 关闭（关闭悬停转红）。

  ── 三条关键设计（改动前务必先读）────────────────────────────────────────────

  1. **菜单只有一份，且不在本文件**。
     菜单文案与点击逻辑仍由主进程 `electron/eleMain/Windowmanager.ts` 的 buildMenu() 定义
     （原生菜单模板）。主进程把它序列化成带 `id` 的纯数据树下发（`menu:tree` / `menu:get-tree`），
     本组件只负责"画出来 + 把 id 回传"（`invokeMenuItem`）。因此**不要**在这里新增菜单项或写菜单文案，
     否则就会出现"原生菜单（macOS 上可见）与自绘菜单两套逻辑"，迟早不一致。
     `label` 是主进程按当前界面语言解析好的字符串，直接显示即可。

  2. **不要用 `t()`，模板里一律 `$t()`**。
     与全项目其它组件一致（见 tests/i18nGuards.test.ts：模板裸 t() 会在压缩后与 v-for 变量撞名炸掉）。
     本组件需要翻译的只有三个按钮的 title（TitleBar.*）。

  3. **窗口状态以主进程为准**。
     最大化/还原的图标不能靠本组件自己记的布尔量：窗口状态也会被系统改（双击标题栏、Win+↑、
     贴靠布局、任务栏右键），只在渲染层记必然出现"图标与实际相反"。故首帧 `getWindowState()` 对齐，
     之后由 `onWindowState` 事件驱动（见 eleMain/windowControls.ts 的 attachWindowState）。

  4. **下拉菜单的开合规则（2026-09-24 三次修正，务必先读）**
     ```
     指针移到根按钮上  → 延时 120ms 展开（防误触：扫过标题栏不会弹菜单）
     指针已在菜单区域  → 在根按钮之间移动即时切换
     点击根按钮        → 固定展开（"钉住"）；已钉住的再点一次 → 收起
     指针离开整个菜单区域（含各级飞出面板）→ 延时 180ms 收起
     指针进入二级分组（如「软件语言」）→ 即时展开飞出面板
     指针离开二级分组  → 延时 160ms 收起飞出面板（留出跨越 4px 间隙的时间）
     指针进入飞出面板**内部**的项 → **只保持展开，绝不收起自己**
     指针移到面板**外**的同级菜单项（如「关于功能」）→ 立即收起该飞出面板
     Esc / 点击标题栏之外 / 窗口失焦 → 立即收起
     ```

     **两条"值相等/自己关自己"的坑（都已踩过，别重犯）**：

     · **"收起态"的哨兵必须是 `null`，绝不能是空串 `''`**：菜单 key 取自主进程下发的 id，
       而 id 曾经漏给过空串（根菜单项没写 id）→ `'' === ''` 恒真 → 下拉**开机即展开、
       怎么点都收不起来**（事故见 CLAUDE.md 3.298）。现在两面都设了防线：
       主进程 `serializeMenu` 给缺失 id 自动补 `auto.*`，本文件再用 `normalizeMenu`
       把空 key 兜成 `path:0-1` 这样的索引路径，并让收起态用 `null`。

     · **飞出面板内部的菜单项只能"保持展开"，不能绑收起动作**：曾经把本该给"面板外同级项"的
       `@mouseenter="closeSub"` 也复制到了面板内部的「中文 / English」上 → 指针刚移进去面板
       就被自己关掉，"根本没机会点"（事故见 CLAUDE.md 3.299）。
       记住方位：`closeSub` 绑在**面板外**的一级叶子项上；面板内部一律 `cancelSubClose`。

     新增菜单项/改开合逻辑时，`tests/titleBar.test.ts`（含模板 AST 断言）与
     `tests/titleBarBehavior.test.ts` 会拦下这两条约束的破坏。

  ── 平台差异 ────────────────────────────────────────────────────────────────
  macOS 保留 `titleBarStyle:'hiddenInset'` 的**原生红绿灯**：菜单栏也仍是系统菜单栏，
  故这里 `isMac` 时既不画菜单栏也不画窗口按钮，只留品牌区（并让出左上角红绿灯的位置）。
  这是 macOS 的平台惯例 —— 自绘按钮会让"关闭/最小化"的位置与手感偏离系统约定。
-->
<template>
  <header
      ref="barRef"
      class="ts-bar"
      :class="{ 'is-mac': isMac, 'is-maximized': maximized }"
  >
    <!-- ① 品牌 -->
    <div class="ts-brand">
      <img class="ts-logo" :src="brandIcon" alt="" draggable="false" />
      <span class="ts-name">TestSecScan</span>
    </div>

    <!-- ② 菜单栏（主进程下发的菜单树；macOS 走系统菜单栏，不重复绘制） -->
    <nav
        v-if="!isMac"
        class="ts-menu"
        role="menubar"
        @mouseenter="cancelClose"
        @mouseleave="onMenuLeave"
    >
      <div v-for="root in menuTree" :key="root.key" class="ts-root">
        <button
            class="ts-root-btn"
            :class="{ open: openRootKey === root.key }"
            :disabled="root.enabled === false"
            role="menuitem"
            :aria-expanded="openRootKey === root.key ? 'true' : 'false'"
            @click="pinRoot(root)"
            @mouseenter="hoverRoot(root)"
            @mouseleave="cancelOpen"
        >
          <span class="ts-root-label">{{ root.label }}</span>
        </button>

        <transition name="ts-pop">
          <div v-if="openRootKey === root.key" class="ts-drop" role="menu" @mouseenter="cancelClose">
            <template v-for="(child, idx) in root.children" :key="child.key || ('sep' + idx)">
              <div v-if="child.type === 'separator'" class="ts-sep" role="separator"></div>

              <!-- 二级：悬停即展开飞出面板；离开分组后自动收起 -->
              <div
                  v-else-if="child.type === 'submenu'"
                  class="ts-group"
                  @mouseenter="hoverSub(child)"
                  @mouseleave="scheduleSubClose"
              >
                <button
                    class="ts-item has-sub"
                    :class="{ active: openSubKey === child.key }"
                    :disabled="child.enabled === false"
                    role="menuitem"
                    :aria-expanded="openSubKey === child.key ? 'true' : 'false'"
                    @click="toggleSub(child)"
                >
                  <span class="ts-item-label">{{ child.label }}</span>
                  <svg class="ts-caret" viewBox="0 0 24 24" fill="none" stroke="currentColor"
                       stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                    <polyline points="9 6 15 12 9 18" />
                  </svg>
                </button>

                <transition name="ts-slide">
                  <div v-if="openSubKey === child.key" class="ts-drop ts-sub" role="menu"
                       @mouseenter="cancelSubClose">
                    <!--
                      飞出面板**内部**的菜单项：鼠标移进来只能"保持展开"，**绝不能收起自己**。
                      这里曾经误接 `@mouseenter="closeSub"`（本意是给下面的一级叶子项用的），
                      结果指针刚碰到「中文 / English」就把这个面板关掉，用户根本来不及点
                      （真实事故，见 CLAUDE.md 3.299）。`closeSub` 只属于**面板外**的同级菜单项。
                    -->
                    <template v-for="(leaf, k) in child.children" :key="leaf.key || ('leaf' + k)">
                      <div v-if="leaf.type === 'separator'" class="ts-sep" role="separator"></div>
                      <button
                          v-else
                          class="ts-item"
                          :class="{ 'is-checked': isChecked(leaf.key) }"
                          :disabled="leaf.enabled === false"
                          role="menuitemradio"
                          @click="invoke(leaf)"
                          @mouseenter="cancelSubClose"
                      >
                        <span class="ts-tick" :class="{ on: isChecked(leaf.key) }">
                          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
                               stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round">
                            <polyline points="4 12.5 9.4 18 20 6.5" />
                          </svg>
                        </span>
                        <span class="ts-item-label">{{ leaf.label }}</span>
                      </button>
                    </template>
                  </div>
                </transition>
              </div>

              <!-- 一级叶子项 -->
              <button
                  v-else
                  class="ts-item"
                  :disabled="child.enabled === false"
                  role="menuitem"
                  @click="invoke(child)"
                  @mouseenter="closeSub"
              >
                <span class="ts-item-label">{{ child.label }}</span>
              </button>
            </template>
          </div>
        </transition>
      </div>
    </nav>

    <!-- ③ 拖动留白：整条标题栏可拖动窗口（-webkit-app-region: drag，见 style） -->
    <div class="ts-gap"></div>

    <!-- ④ 窗口按钮（macOS 用原生红绿灯，故隐藏） -->
    <div v-if="!isMac" class="ts-ctls">
      <button class="ts-ctl" :title="$t('TitleBar.Minimize')" :aria-label="$t('TitleBar.Minimize')"
              @click="minimize">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M6 12h12" />
        </svg>
      </button>

      <button class="ts-ctl" :title="maximized ? $t('TitleBar.Restore') : $t('TitleBar.Maximize')"
              :aria-label="maximized ? $t('TitleBar.Restore') : $t('TitleBar.Maximize')"
              @click="toggleMaximize">
        <svg v-if="!maximized" viewBox="0 0 24 24" fill="none" stroke="currentColor"
             stroke-width="1.8" stroke-linejoin="round">
          <rect x="6.6" y="6.6" width="10.8" height="10.8" rx="1.8" />
        </svg>
        <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor"
             stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round">
          <rect x="4.4" y="8.6" width="11" height="11" rx="1.8" />
          <path d="M8.4 8.6V6.6a1.8 1.8 0 0 1 1.8-1.8h7.4a1.8 1.8 0 0 1 1.8 1.8v7.4a1.8 1.8 0 0 1-1.8 1.8h-2" />
        </svg>
      </button>

      <button class="ts-ctl is-close" :title="$t('TitleBar.Close')" :aria-label="$t('TitleBar.Close')"
              @click="closeWindow">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
          <path d="M6.6 6.6l10.8 10.8M17.4 6.6L6.6 17.4" />
        </svg>
      </button>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import brandIcon from '@/img/icon2.png'

/** 主进程下发的菜单节点（字段与 Windowmanager.serializeMenu 一一对应） */
interface RawMenuNode {
  id?: string
  type?: 'normal' | 'submenu' | 'separator'
  label?: string
  enabled?: boolean
  children?: RawMenuNode[]
}

/** 归一化后的菜单节点（渲染层内部使用，key 保证非空且稳定） */
interface MenuNode {
  key: string
  type: 'normal' | 'submenu' | 'separator'
  label: string
  enabled: boolean
  children: MenuNode[]
}

const { locale } = useI18n()

/** 主进程下发的原始菜单树 */
const rawMenuTree = ref<RawMenuNode[]>([])
/** 当前展开的根菜单 key（**null = 全部收起**；绝不能用空串，见文件头第 4 条） */
const openRootKey = ref<string | null>(null)
/** 当前展开的二级飞出面板 key（null = 无） */
const openSubKey = ref<string | null>(null)
/** 由**点击**固定展开的根菜单 key（悬停展开不算固定：点一下固定、再点一下收起） */
const pinnedKey = ref<string | null>(null)
/** 是否 macOS（原生红绿灯 + 系统菜单栏 → 隐藏自绘菜单与窗口按钮） */
const isMac = ref<boolean>(false)
/** 是否已最大化（决定第三个按钮显示"最大化"还是"还原"图标） */
const maximized = ref<boolean>(false)
const barRef = ref<HTMLElement | null>(null)

// —— 开合时序（三个延时的用途各异，调参前先看清注释）——
/** 指针离开整个菜单区域后延时收起：留出跨越"按钮↔面板"6px 间隙的时间 */
const CLOSE_DELAY_MS = 180
/** 指针离开二级分组后延时收起飞出面板：留出跨越 4px 间隙的时间 */
const SUB_CLOSE_DELAY_MS = 160
/** 悬停展开的防误触延时：鼠标横扫标题栏去点窗口按钮时不会弹出菜单 */
const HOVER_OPEN_DELAY_MS = 120

/**
 * 归一化主进程下发的菜单树。**两件事都不能省**：
 *   1. `key` 必须**非空且稳定**（id 优先，缺失兜 `path:0-1` 索引路径）。
 *      空 key 是致命缺陷：收起态与某项的 key 相等 → 该项永远展开、且怎么点都收不起来。
 *   2. `children` 统一成数组、`type` 按 children 补判 → 模板里不再到处 `|| []`。
 */
function normalizeMenu(raw: RawMenuNode[] | undefined, prefix = ''): MenuNode[] {
  if (!Array.isArray(raw)) return []
  return raw.map((it, i) => {
    const path = prefix ? `${prefix}-${i}` : String(i)
    const children = normalizeMenu(it?.children, path)
    const isSep = it?.type === 'separator'
    const id = typeof it?.id === 'string' ? it.id.trim() : ''
    return {
      key: isSep ? `sep:${path}` : (id || `path:${path}`),
      type: isSep ? 'separator' : (it?.type === 'submenu' || children.length > 0 ? 'submenu' : 'normal'),
      label: isSep ? '' : String(it?.label ?? ''),
      enabled: it?.enabled !== false,
      children,
    }
  })
}

/** 菜单树（渲染层只读归一化结果） */
const menuTree = computed<MenuNode[]>(() => normalizeMenu(rawMenuTree.value))

/**
 * 需要打勾的菜单项 key。
 *
 * 「软件语言」子菜单里当前生效的那一项要打勾。这里**不去主进程要选中态**：语言代码在渲染层是
 * 现成的（`locale`），而菜单 id 的约定就是 `menu.language.<代码>`（见 Windowmanager.buildMenu），
 * 两处对不上时 `tests/titleBar.test.ts` 会失败。切语言后 buildMenu() 会重建菜单并重新下发，
 * locale 也已更新，勾会自动跟着走。
 */
const checkedIds = computed<string[]>(() => ['menu.language.' + String(locale.value || '')])

function isChecked(key: string): boolean {
  return !!key && checkedIds.value.includes(key)
}

/** 收起所有面板 */
function closeMenus(): void {
  cancelOpen()
  cancelSubClose()
  openRootKey.value = null
  openSubKey.value = null
  pinnedKey.value = null
}

/**
 * 收起飞出面板。
 * **只用于"指针移到面板之外的同级菜单项"这一种场景**（如从「软件语言」移到「关于功能」）：
 * 那时指针已经不在分组里，面板留着会挡住下面的项。
 * 面板**内部**的菜单项（中文 / English）**绝不能调它** —— 手指刚碰到就把面板关掉，
 * 用户来不及点（真实事故，见文件头第 4 条）。
 */
function closeSub(): void {
  cancelSubClose()
  openSubKey.value = null
}

// 根级：mouseleave 不能立刻收起 —— 根按钮与下拉面板之间有 6px 间隙，指针穿过间隙的瞬间会触发
// mouseleave，若立即收起，面板会在鼠标抵达之前消失（表现为"菜单点不开/闪一下"）。
// 故 mouseleave 只**预约**收起，真正进入菜单区域（nav 内任意位置，含各级面板）时撤销预约。
let closeTimer: ReturnType<typeof setTimeout> | null = null

function cancelClose(): void {
  if (closeTimer !== null) {
    clearTimeout(closeTimer)
    closeTimer = null
  }
}

function scheduleClose(): void {
  cancelClose()
  closeTimer = setTimeout(() => {
    closeTimer = null
    closeMenus()
  }, CLOSE_DELAY_MS)
}

/** 指针离开整个菜单区域（nav 是菜单栏 + 各级面板的公共祖先，故只在真正离开时触发一次） */
function onMenuLeave(): void {
  cancelOpen()
  scheduleClose()
}

// 二级分组同样要"延时收起飞出面板"：分组与飞出面板之间有 4px 间隙。
let subCloseTimer: ReturnType<typeof setTimeout> | null = null

function cancelSubClose(): void {
  if (subCloseTimer !== null) {
    clearTimeout(subCloseTimer)
    subCloseTimer = null
  }
}

function scheduleSubClose(): void {
  cancelSubClose()
  subCloseTimer = setTimeout(() => {
    subCloseTimer = null
    openSubKey.value = null
  }, SUB_CLOSE_DELAY_MS)
}

// 悬停展开是"预约"式的：延时期间指针若已离开，展开会被 cancelOpen() 撤销
let openTimer: ReturnType<typeof setTimeout> | null = null

function cancelOpen(): void {
  if (openTimer !== null) {
    clearTimeout(openTimer)
    openTimer = null
  }
}

/**
 * 指针移到根按钮上：
 *   · 已有面板展开 → **即时切换**（与系统菜单栏手感一致，不能等延时）；
 *   · 全部收起 → 延时展开（防误触，扫过标题栏不会弹菜单）。
 */
function hoverRoot(root: MenuNode): void {
  cancelClose()
  if (root.enabled === false) return
  if (openRootKey.value === root.key) return
  if (openRootKey.value !== null) {
    switchRoot(root)
    return
  }
  cancelOpen()
  openTimer = setTimeout(() => {
    openTimer = null
    openRootKey.value = root.key
    openSubKey.value = null
  }, HOVER_OPEN_DELAY_MS)
}

/** 切到另一个根菜单（清掉上一项的固定态与飞出面板） */
function switchRoot(root: MenuNode): void {
  cancelOpen()
  cancelSubClose()
  openRootKey.value = root.key
  openSubKey.value = null
  pinnedKey.value = null
}

/**
 * 点击根按钮：**展开并固定**，而不是"切换"。
 *
 * 为什么不 toggle：悬停已经把它展开了，若点击再 toggle，用户点下去只会看到面板收起
 * （"我点『关于』反而关掉了"）。故首次点击 = 固定展开（视觉不变）；**已固定的再点一次 = 收起**，
 * 这样"想主动关掉"也有明确手势，其余关闭路径是 鼠标移开 / Esc / 点击标题栏之外。
 */
function pinRoot(root: MenuNode): void {
  if (root.enabled === false) return
  cancelOpen()
  cancelClose()
  if (openRootKey.value === root.key && pinnedKey.value === root.key) {
    closeMenus()
    return
  }
  openRootKey.value = root.key
  openSubKey.value = null
  pinnedKey.value = root.key
}

/** 悬停二级分组：即时展开飞出面板 */
function hoverSub(item: MenuNode): void {
  cancelSubClose()
  if (openSubKey.value !== item.key) openSubKey.value = item.key
}

function toggleSub(item: MenuNode): void {
  cancelSubClose()
  openSubKey.value = openSubKey.value === item.key ? null : item.key
}

/** 点击菜单项：收起面板 → 把 id 交回主进程执行（主进程调用该菜单项原本的 click 处理函数） */
async function invoke(node: MenuNode): Promise<void> {
  if (node.enabled === false || !node.key) return
  const id = node.key
  closeMenus()
  try {
    await window.api?.invokeMenuItem?.(id)
  } catch (err: any) {
    console.warn('[TitleBar] 菜单项执行失败:', id, err?.message || err)
  }
}

function minimize(): void {
  window.api?.windowMinimize?.()
}

function toggleMaximize(): void {
  window.api?.windowToggleMaximize?.()
}

function closeWindow(): void {
  window.api?.windowClose?.()
}

/** 拉取菜单树（挂载时主动拉一次：主进程下发可能早于本组件注册监听） */
async function loadMenu(): Promise<void> {
  try {
    const tree = await window.api?.getMenuTree?.()
    if (Array.isArray(tree)) rawMenuTree.value = tree
  } catch (err: any) {
    console.warn('[TitleBar] 读取菜单树失败:', err?.message || err)
  }
}

/** 拉取窗口状态（首帧对齐；之后的变更由 onWindowState 事件驱动） */
async function loadWindowState(): Promise<void> {
  try {
    const st: any = await window.api?.getWindowState?.()
    if (!st) return
    isMac.value = !!st.isMac
    maximized.value = !!st.isMaximized
  } catch (err: any) {
    console.warn('[TitleBar] 读取窗口状态失败:', err?.message || err)
  }
}

function onDocMouseDown(ev: MouseEvent): void {
  const el = barRef.value
  if (openRootKey.value === null || !el) return
  // 点击标题栏之外任意位置即收起（与系统菜单栏一致）
  if (!el.contains(ev.target as Node)) closeMenus()
}

function onKeydown(ev: KeyboardEvent): void {
  if (ev.key === 'Escape' && openRootKey.value !== null) closeMenus()
}

// 切到别的应用时收起菜单（否则回到窗口还能看到一个悬空的面板）
function onWindowBlur(): void {
  closeMenus()
}

onMounted(() => {
  // 启动即收起：显式再钉一次（防止将来有人给了非 null 初值而重现"开机即展开"的事故）
  closeMenus()
  void loadWindowState()
  void loadMenu()
  // 注意：preload 的 on* 系列是 ipcRenderer.on 的一层包装，不返回取消订阅函数，
  // 故这里只注册一次。TitleBar 挂在 App.vue 根部、与主窗口同生命周期（不会卸载重建），不受影响。
  window.api?.onWindowState?.((st: any) => {
    if (!st) return
    isMac.value = !!st.isMac
    maximized.value = !!st.isMaximized
  })
  window.api?.onMenuTree?.((tree: any[]) => {
    if (!Array.isArray(tree)) return
    rawMenuTree.value = tree
    // 语言切换后菜单被重建：此时展开的面板内容已换语言，保持展开即可，不做特殊处理
  })
  document.addEventListener('mousedown', onDocMouseDown)
  document.addEventListener('keydown', onKeydown)
  window.addEventListener('blur', onWindowBlur)
})

onUnmounted(() => {
  cancelClose()
  cancelSubClose()
  cancelOpen()
  document.removeEventListener('mousedown', onDocMouseDown)
  document.removeEventListener('keydown', onKeydown)
  window.removeEventListener('blur', onWindowBlur)
})
</script>

<style scoped>
/* ══════════ 标题栏外壳 ══════════ */
.ts-bar {
  --ts-accent: #2563eb;
  --ts-accent-deep: #1d4ed8;
  --ts-accent-soft: #e8efff;

  position: relative;
  z-index: 900;                 /* 高于功能区内容，低于弹窗/全局提示（10001） */
  flex-shrink: 0;
  display: flex;
  align-items: center;
  height: var(--titlebar-height, 40px);
  padding-left: 10px;
  color: #334155;
  user-select: none;
  background: linear-gradient(180deg, #ffffff 0%, #f4f7fc 100%);
  box-shadow: inset 0 -1px 0 #e3e9f2;
  /* 整条标题栏 = 窗口拖动区；交互元素各自用 no-drag 让出来（见下） */
  -webkit-app-region: drag;
}

/* 底部一条极淡的品牌色渐隐线，让标题栏与内容区有"分层"而不是硬切 */
.ts-bar::after {
  content: '';
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 1px;
  pointer-events: none;
  background: linear-gradient(90deg,
      rgba(37, 99, 235, 0.5) 0%,
      rgba(14, 165, 233, 0.32) 26%,
      rgba(226, 232, 240, 0) 72%);
}

/* macOS：让出左上角原生红绿灯的位置 */
.ts-bar.is-mac {
  padding-left: 0;
}

/* ══════════ 品牌 ══════════ */
.ts-brand {
  display: flex;
  flex-shrink: 0;
  gap: 8px;
  align-items: center;
  padding: 0 8px 0 2px;
}

.ts-bar.is-mac .ts-brand {
  padding-left: 78px;
}

.ts-logo {
  width: 18px;
  height: 18px;
  object-fit: contain;
  border-radius: 4px;
  filter: drop-shadow(0 1px 2px rgba(29, 78, 216, 0.25));
}

/* 渐变字标：纯 CSS 裁切，不额外引资源 */
.ts-name {
  font-size: 12.5px;
  font-weight: 700;
  letter-spacing: 0.5px;
  background: linear-gradient(92deg, #1d4ed8 0%, #2563eb 45%, #0ea5e9 100%);
  -webkit-background-clip: text;
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

/* ══════════ 菜单栏 ══════════ */
.ts-menu {
  display: flex;
  align-items: center;
  height: 100%;
  margin-left: 4px;
  padding: 0 2px;
  -webkit-app-region: no-drag;
}

.ts-root {
  position: relative;
  display: flex;
  align-items: center;
  height: 100%;
}

.ts-root-btn {
  position: relative;
  height: 26px;
  padding: 0 12px;
  overflow: hidden;
  font-size: 12.5px;
  font-weight: 500;
  color: #475569;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 8px;
  transition: color 0.18s ease, background-color 0.18s ease, box-shadow 0.18s ease;
}

/* 悬停时从中心"弹"出一层浅蓝底（弹性曲线 → 灵动感） */
.ts-root-btn::before {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(135deg, #dbeafe, #eff6ff);
  border-radius: inherit;
  opacity: 0;
  transform: scale(0.55);
  transition: opacity 0.2s ease, transform 0.28s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.ts-root-btn:hover {
  color: var(--ts-accent);
}

.ts-root-btn:hover::before {
  opacity: 1;
  transform: scale(1);
}

/* 展开态：实心品牌色 + 投影，与悬停态明确区分 */
.ts-root-btn.open {
  color: #ffffff;
  background: linear-gradient(135deg, #2563eb, #1d4ed8);
  box-shadow: 0 4px 12px rgba(37, 99, 235, 0.3);
}

.ts-root-btn.open::before {
  opacity: 0;
}

.ts-root-btn:disabled {
  color: #94a3b8;
  cursor: default;
}

.ts-root-btn:disabled:hover::before {
  opacity: 0;
}

.ts-root-label {
  position: relative;
  z-index: 1;
}

/* ══════════ 下拉面板 ══════════ */
.ts-drop {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  z-index: 950;
  min-width: 194px;
  padding: 6px;
  background: rgba(255, 255, 255, 0.985);
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  box-shadow: 0 18px 42px rgba(15, 23, 42, 0.16), 0 2px 6px rgba(15, 23, 42, 0.06);
  backdrop-filter: blur(8px);
  transform-origin: top left;
}

/* 二级飞出面板：贴在父项右侧，向上平移让首项与父项对齐 */
.ts-drop.ts-sub {
  top: -7px;
  left: 100%;
  margin-left: 4px;
}

/*
  透明"桥"：把根按钮与下拉面板之间的 6px 间隙填上。
  间隙不属于任何一个元素，指针穿过它的瞬间会从菜单区域"离开"一次（触发 nav 的 mouseleave），
  靠 180ms 延时兜住；这里再补一层桥，让指针**根本不会离开菜单区域**，双保险。
  纯几何元素，无交互（不设置 -webkit-app-region，保持父级 no-drag 语义）。
*/
.ts-drop::before {
  content: '';
  position: absolute;
  top: -8px;
  right: 0;
  left: 0;
  height: 8px;
}

/*
  二级飞出面板的透明桥要**换个方向**：它与分组之间是 **4px 的水平间隙**（margin-left），
  不是上方间隙。桥横向铺过去把 4px 填掉，指针从「软件语言」平移进面板时
  根本不会离开菜单区域 —— 不再依赖 160ms 定时器兜底（定时器只是第二道保险）。
*/
.ts-drop.ts-sub::before {
  top: 0;
  right: auto;
  left: -6px;
  width: 6px;
  height: 100%;
}

.ts-group {
  position: relative;
}

.ts-sep {
  height: 1px;
  margin: 5px 8px;
  background: linear-gradient(90deg, rgba(226, 232, 240, 0) 0%, #e2e8f0 22%, #e2e8f0 78%, rgba(226, 232, 240, 0) 100%);
}

/* ══════════ 菜单项 ══════════ */
.ts-item {
  position: relative;
  display: flex;
  gap: 8px;
  align-items: center;
  width: 100%;
  padding: 7px 10px;
  overflow: hidden;
  font-size: 12.5px;
  color: #334155;
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 8px;
  transition: background-color 0.15s ease, color 0.15s ease, padding-left 0.18s ease;
}

/* 悬停：底色渐显 + 文字右移一点 + 左侧品牌色小竖条长出来（"灵动"的主要来源） */
.ts-item::after {
  content: '';
  position: absolute;
  top: 50%;
  left: 6px;
  width: 3px;
  height: 0;
  background: linear-gradient(180deg, #2563eb, #0ea5e9);
  border-radius: 2px;
  transform: translateY(-50%);
  transition: height 0.2s ease;
}

.ts-item:hover {
  padding-left: 15px;
  color: var(--ts-accent-deep);
  background: var(--ts-accent-soft);
}

.ts-item:hover::after {
  height: 15px;
}

.ts-item.active {
  color: var(--ts-accent-deep);
  background: var(--ts-accent-soft);
}

.ts-item:disabled {
  color: #94a3b8;
  cursor: default;
}

.ts-item:disabled:hover {
  padding-left: 10px;
  background: transparent;
}

.ts-item:disabled:hover::after {
  height: 0;
}

.ts-item-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ts-caret {
  flex-shrink: 0;
  width: 13px;
  height: 13px;
  opacity: 0.5;
  transition: transform 0.2s ease, opacity 0.2s ease;
}

.ts-item:hover .ts-caret {
  opacity: 1;
  transform: translateX(2px);
}

/* 当前语言打勾 */
.ts-tick {
  flex-shrink: 0;
  width: 14px;
  height: 14px;
  color: var(--ts-accent);
  opacity: 0;
  transition: opacity 0.16s ease, transform 0.2s cubic-bezier(0.34, 1.56, 0.64, 1);
  transform: scale(0.7);
}

.ts-tick.on {
  opacity: 1;
  transform: scale(1);
}

.ts-tick svg {
  width: 100%;
  height: 100%;
}

/* ══════════ 拖动留白 + 窗口按钮 ══════════ */
.ts-gap {
  flex: 1;
  height: 100%;
  min-width: 8px;
}

.ts-ctls {
  display: flex;
  gap: 4px;
  align-items: center;
  height: 100%;
  padding: 0 8px 0 4px;
  -webkit-app-region: no-drag;
}

.ts-ctl {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 26px;
  padding: 0;
  color: #475569;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 8px;
  transition: color 0.16s ease, transform 0.12s ease;
}

/* 悬停底色同样是"弹出的圆角块" */
.ts-ctl::before {
  content: '';
  position: absolute;
  inset: 0;
  background: var(--ts-accent-soft);
  border-radius: inherit;
  opacity: 0;
  transform: scale(0.55);
  transition: opacity 0.18s ease, transform 0.26s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.ts-ctl:hover {
  color: var(--ts-accent-deep);
}

.ts-ctl:hover::before {
  opacity: 1;
  transform: scale(1);
}

.ts-ctl svg {
  position: relative;
  z-index: 1;
  width: 15px;
  height: 15px;
  transition: transform 0.18s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.ts-ctl:hover svg {
  transform: scale(1.14);
}

.ts-ctl:active {
  transform: translateY(1px);
}

/* 关闭：悬停转红（现代窗口按钮的通用约定，防止误点） */
.ts-ctl.is-close:hover {
  color: #dc2626;
}

.ts-ctl.is-close:hover::before {
  background: #fee2e2;
}

/* ══════════ 过渡动画 ══════════ */
.ts-pop-enter-active {
  transition: opacity 0.16s ease, transform 0.2s cubic-bezier(0.34, 1.36, 0.64, 1);
}

.ts-pop-leave-active {
  transition: opacity 0.12s ease, transform 0.14s ease;
}

.ts-pop-enter-from,
.ts-pop-leave-to {
  opacity: 0;
  transform: translateY(-6px) scale(0.97);
}

.ts-slide-enter-active {
  transition: opacity 0.16s ease, transform 0.2s cubic-bezier(0.34, 1.36, 0.64, 1);
}

.ts-slide-leave-active {
  transition: opacity 0.1s ease;
}

.ts-slide-enter-from,
.ts-slide-leave-to {
  opacity: 0;
  transform: translateX(-6px) scale(0.98);
}
</style>
