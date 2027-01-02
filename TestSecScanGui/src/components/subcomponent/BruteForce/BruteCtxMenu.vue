<!--
  文件名: BruteForce/BruteCtxMenu.vue
  功能: 爆破模块通用右键菜单（3.516）—— 递归渲染 CtxMenuItem 树，含 children 的项 hover
        /点击时在**右侧弹出子菜单**（支持任意层级，后续二/三级功能都往数据里挂即可）。
        3.561 起补齐：SVG 图标（icon）、右侧快捷键提示（keys）、分组分隔线（divider）。

  设计要点：
    · 纯展示组件：动作通过 item.action 回调，由根组件 onCtxPick 统一关闭菜单后执行；
    · 子菜单 absolute 定位在项右侧（left:100%），子菜单是项的子 DOM —— 鼠标在项与子菜单
      之间移动不会触发 mouseleave，路径不断；
    · label 后可跟 suffix（灰色小字，如提取变量的预览值）、mono（等宽字体，便于照抄）；
    · ★ 图标走 `v-html` 注入**内联形状**（来自 js/utils/bruteForce/bruteCtxIcons.ts 的静态常量，
      无任何用户输入 ⇒ 无注入面），外壳 <svg> 统一给 viewBox / fill / stroke / 尺寸，
      这样"加一个图标"只需往图标表里加一条、无需改本组件；
    · ★ keys 是**按键标识**（Ctrl+Z / Delete）不是自然语言 ⇒ 不进语言包，各语言界面下
      一律 Windows 口径（本产品只面向 Windows）。

  使用注意（调用方）：
    · 菜单容器必须 `@mousedown.prevent` —— 否则点击会先让编辑器失焦、选区消失，
      「剪切 / 复制 / 删除」就作用不到用户刚选的内容（这类故障不报错、只"点了没反应"）。
-->
<script lang="ts">
/** 通用菜单项（BruteCtxMenu 用；children 非空 = 有子菜单，action 与 children 互斥使用） */
export interface CtxMenuItem {
    /** 稳定 key（v-for + 子菜单展开态 + 分隔线的 :key） */
    key: string
    /** 主文本（divider 项不需要） */
    label?: string
    /** 悬停说明 */
    title?: string
    /** 主文本后的灰色后缀（括号预览等） */
    suffix?: string
    /** 等宽字体（变量名/代码类内容） */
    mono?: boolean
    /** 行首图标键（见 js/utils/bruteForce/bruteCtxIcons.ts；缺省 = 不占位） */
    icon?: string
    /** 行尾快捷键提示（Windows 口径，如 Ctrl+Z / Ctrl+A / Delete；**不进语言包**） */
    keys?: string
    /** 分隔线（仅分组用；与 label/children/action 互斥） */
    divider?: boolean
    disabled?: boolean
    /**
     * 勾选态（2026-12-29）：用于「设置 → 自动计算 Content-Length」这类开关项 ——
     * true = 行首显示主题色对勾图标，false = 显示空心圆（与重放模块右键的勾选图标同款）。
     */
    checked?: boolean
    children?: CtxMenuItem[]
    action?: () => void
}
export default { name: 'BruteCtxMenu' }
</script>
<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { ctxIconSvg } from '@/components/js/utils/bruteForce/bruteCtxIcons.ts'
// 子菜单视口收口（2026-10-31）：菜单贴近程序窗口底部时，行内 absolute 的子菜单会探出
// 窗口下边界（编解码子菜单 27 项尤其明显）；按渲染实际尺寸用 transform 平移修正。
import { clampFloatMenuInViewport } from '@/components/js/utils/packetCodecMenu.ts'

defineProps<{ items: CtxMenuItem[] }>()
const emit = defineEmits<{ (e: 'pick', item: CtxMenuItem): void }>()

/** 当前展开子菜单的项（本层级同时只开一个） */
const openKey = ref('')

/*
 * ★ 根元素 .bcm-list **不要**挂 v-ctx-fit（2027-01-02 用户反馈，两次回归后定论）：
 *   本组件是递归组件，根元素上的指令会落到每一层实例 ——
 *   · 子级实例的根是 .bcm-sub 滚动框里的静态内容块，纠偏走"transform 平移"分支会把整块
 *     内容 translate 出滚动框 ⇒ 二级菜单底部大片空白、滚动条错位、滚不动；
 *   · 一级实例的根是宿主容器（.bfp-ctx / .st-ctx）里的静态内容块，且子元素的 mounted
 *     钩子先于宿主执行 ⇒ 它先把自己平移进视口，宿主随后测得"已在内"不再纠偏 ⇒
 *     一级菜单底部同样留白、顶部被截。
 *   视口收口统一交给两层：宿主容器（已挂 v-ctx-fit + 显式 clamp）、.bcm-sub（onEnter 里 clamp）。
 */

function onEnter(e: MouseEvent, it: CtxMenuItem) {
    if (it.children && it.children.length && !it.disabled) {
        openKey.value = it.key
        // currentTarget 只在事件派发期间有效 ⇒ 先存下元素，nextTick 渲染出子菜单后再收口
        const itemEl = e.currentTarget as HTMLElement | null
        void nextTick(() => {
            if (!itemEl || !itemEl.isConnected) return
            clampFloatMenuInViewport(itemEl.querySelector(':scope > .bcm-sub'))
        })
    }
}
function onLeave(it: CtxMenuItem) {
    if (openKey.value === it.key) openKey.value = ''
}
function onClick(it: CtxMenuItem) {
    if (it.disabled) return
    if (it.children && it.children.length) {
        // 有子菜单：点击 = 切换展开（hover 已展开时点击保持）
        openKey.value = openKey.value === it.key ? '' : it.key
        return
    }
    emit('pick', it)
}
function onChildPick(it: CtxMenuItem) {
    emit('pick', it)
}

/** 图标内联内容（空 ⇒ 外层不渲染 <svg>，避免留下一个空占位把文字顶偏） */
function iconOf(it: CtxMenuItem): string {
    return ctxIconSvg(it.icon)
}
</script>

<template>
  <div class="bcm-list" role="menu">
    <template v-for="it in items" :key="it.key">
      <!-- 分组分隔线 -->
      <div v-if="it.divider" class="bcm-div" role="separator"></div>

      <div
          v-else-if="it.children && it.children.length && !it.disabled"
          class="bcm-item has-sub"
          :title="it.title"
          @mouseenter="onEnter($event, it)"
          @mouseleave="onLeave(it)"
          @click="onClick(it)"
      >
        <svg
            v-if="iconOf(it)" class="bcm-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            stroke-width="2" stroke-linecap="round" stroke-linejoin="round"
            v-html="iconOf(it)"
        ></svg>
        <span class="bcm-label">{{ it.label }}</span>
        <span v-if="it.keys" class="bcm-key">{{ it.keys }}</span>
        <svg class="bcm-arrow" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"
             stroke-linecap="round" stroke-linejoin="round"><polyline points="9 5 16 12 9 19"/></svg>
        <div v-if="openKey === it.key" class="bcm-sub">
          <BruteCtxMenu :items="it.children" @pick="onChildPick" />
        </div>
      </div>
      <div
          v-else
          class="bcm-item"
          :class="{ disabled: it.disabled }"
          :title="it.title"
          @mouseenter="onEnter($event, it)"
          @click="onClick(it)"
      >
        <svg
            v-if="it.checked !== undefined" class="bcm-check" :class="{ on: it.checked }"
            viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8"
            stroke-linecap="round" stroke-linejoin="round"
        >
          <circle cx="10" cy="10" r="7.5"/>
          <path v-if="it.checked" d="M6.3 10.2 8.9 12.8 13.7 7.6"/>
        </svg>
        <svg
            v-else-if="iconOf(it)" class="bcm-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            stroke-width="2" stroke-linecap="round" stroke-linejoin="round"
            v-html="iconOf(it)"
        ></svg>
        <span class="bcm-label" :class="{ mono: it.mono }">{{ it.label }}</span>
        <span v-if="it.suffix" class="bcm-suffix" :class="{ mono: it.mono }">{{ it.suffix }}</span>
        <span v-if="it.keys" class="bcm-key">{{ it.keys }}</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.bcm-list {
  min-width: 178px;
  padding: 4px;
  background: var(--tss-panel);
  border: 1px solid var(--tss-border);
  border-radius: 6px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .18);
}
.bcm-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 4px;
  font-size: 12.5px;
  color: var(--tss-fg);
  cursor: pointer;
  white-space: nowrap;
}
.bcm-item:hover { background: var(--tss-hover); color: var(--tss-primary); }
.bcm-item.disabled { opacity: .45; cursor: not-allowed; }
.bcm-item.disabled:hover { background: transparent; color: var(--tss-fg); }
/* 图标：固定方框，让所有项的文字左边缘对齐 */
.bcm-icon { flex: 0 0 auto; width: 14px; height: 14px; opacity: .9; }
.bcm-item:hover .bcm-icon { opacity: 1; }
/* 勾选图标（2026-12-29）：圆环 + 对勾，未选中灰色描边 / 选中主题色 */
.bcm-check { flex: 0 0 auto; width: 18px; height: 18px; color: #b6bcc6; transition: color .12s ease; }
.bcm-check.on { color: var(--tss-primary, #4a80f0); }
.bcm-item:hover .bcm-check { color: #8fb3d9; }
.bcm-item:hover .bcm-check.on { color: var(--tss-primary, #6b9bf5); }
/* label 吃掉剩余宽度（省略号在这里生效），keys/arrow 因此自然被推到右侧 */
.bcm-label { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.bcm-label.mono, .bcm-suffix.mono { font-family: 'Consolas', 'Monaco', monospace; }
.bcm-arrow { flex: 0 0 auto; width: 12px; height: 12px; opacity: .55; }
.bcm-suffix {
  flex: 0 1 auto;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 11px;
  color: var(--tss-fg-dim);
}
/* 快捷键提示：等宽、压暗，右对齐（是按键标识，不参与本地化） */
.bcm-key {
  flex: 0 0 auto;
  margin-left: 6px;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 11px;
  letter-spacing: .3px;
  color: var(--tss-fg-dim);
}
.bcm-item:hover .bcm-key { color: var(--tss-primary); opacity: .8; }
/* 分组分隔线 */
.bcm-div { height: 1px; margin: 4px 6px; background: var(--tss-border); }
.bcm-sub {
  position: absolute;
  left: calc(100% + 2px);
  top: -5px;
  z-index: 1;
  max-height: 60vh;
  overflow-y: auto;
  /* 3.520：用 2px 透明内边距盖住与父项之间的缝隙 —— 指针从父项滑向子菜单时不会
     掉进 gap 触发父项 mouseleave 导致子菜单收起（视觉不变，交互路径不断） */
  padding-left: 2px;
  margin-left: -2px;
}
</style>
