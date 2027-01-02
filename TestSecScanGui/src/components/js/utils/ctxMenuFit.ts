//文件名 /src/components/js/utils/ctxMenuFit.ts
// 2026-11-09：右键菜单视口内自动纠偏（全局修复"菜单底部被主窗口边缘截断"问题）
//
// 背景：全项目几十处自绘右键菜单普遍用 `position: fixed/absolute` + `left/top = clientX/clientY`
// 直接定位。当右键点在表格/列表**底部**时，菜单向下展开会超出窗口可视区，底部菜单项
// 被截断（任务列表、扫描URL表格、CVE/SCA 漏洞库、数据重放、爆破、目录扫描、全局扫描过滤规则等
// 全部命中，详见 CLAUDE.md 对应 3.x 小节）。逐处手写 Math.min 钳制既重复又依赖"猜菜单尺寸"，
// 故统一收敛为本工具：**菜单渲染后实测自身 getBoundingClientRect，溢出视口就整体回移**。
//
// 两种用法：
//  1. 模板里的自绘菜单根元素挂全局指令 `v-ctx-fit`（main.ts 注册）——mounted/updated 钩子
//     自动在菜单显示与内容变化后纠偏，不需要各组件写任何测量逻辑；
//  2. TS 层程序化创建的菜单（httpEditMenu.ts / packetCodecMenu.ts / EncodingMenu.vue 等）
//     在把菜单插入 DOM 后手动调用 `fitCtxMenuToViewport(el)`。
//
// 实现要点：
//  - 用 **视口坐标差量** 修正：先读 rect，算出 (dx,dy)，再把同样的差量加到 style.left/top 上。
//    差量法不关心定位参照系（fixed / absolute / 有无 transform），只要祖先没有缩放变换；
//    若检测到元素被缩放（r.width ≠ offsetWidth），按比例换算差量后再写回。
//  - 修正后强制夹在 margin(默认 8px) 内边距里，窗口比菜单还小则贴边。
//  - 子菜单（.submenu，绝对定位在菜单项右侧）同样会被底部截断，指令会在父菜单纠偏后
//    一并对可见的 .submenu 做同口径纠偏。

export const CTX_MENU_MARGIN = 8

/**
 * 把一个已渲染的菜单元素纠偏回视口内。幂等：已在视口内时不做任何事。
 * @param el 菜单根元素（须已在 DOM 中且可见；隐藏中 offsetWidth=0 会跳过）
 */
export function fitCtxMenuToViewport(el: HTMLElement | null | undefined): void {
  if (!el || el.nodeType !== 1) return
  // 隐藏中的菜单（v-show=false / 尚未插入）没有布局，跳过；等显示后的 updated 钩子再纠偏
  if (!(el.offsetWidth > 0 && el.offsetHeight > 0)) return
  const rect = el.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return

  const vw = window.innerWidth
  const vh = window.innerHeight
  let dx = 0
  let dy = 0
  if (rect.right > vw - CTX_MENU_MARGIN) dx = (vw - CTX_MENU_MARGIN) - rect.right
  if (rect.left + dx < CTX_MENU_MARGIN) dx = CTX_MENU_MARGIN - rect.left
  if (rect.bottom > vh - CTX_MENU_MARGIN) dy = (vh - CTX_MENU_MARGIN) - rect.bottom
  if (rect.top + dy < CTX_MENU_MARGIN) dy = CTX_MENU_MARGIN - rect.top
  if (dx === 0 && dy === 0) return

  // 祖先带缩放变换时（如思维导图画布），style 坐标 1px 的位移在视口里是 scale px，
  // 差量需按比例换算（translate 场景取宽高比近似 scale 即可）
  const scaleX = el.offsetWidth > 0 ? rect.width / el.offsetWidth : 1
  const scaleY = el.offsetHeight > 0 ? rect.height / el.offsetHeight : 1
  const sx = dx / (scaleX || 1)
  const sy = dy / (scaleY || 1)

  const cs = window.getComputedStyle(el)
  if (cs.position === 'fixed' || cs.position === 'absolute') {
    const curLeft = parseFloat(cs.left)
    const curTop = parseFloat(cs.top)
    if (Number.isFinite(curLeft)) {
      el.style.left = `${curLeft + sx}px`
    } else {
      // left/top 用了 auto/right 定位：按视口 rect 直接落值（此时默认无自带 transform）
      el.style.left = `${rect.left + dx}px`
    }
    if (Number.isFinite(curTop)) {
      el.style.top = `${curTop + sy}px`
    } else {
      el.style.top = `${rect.top + dy}px`
    }
  } else {
    // 非 fixed/absolute 且是某个滚动框的内容块（祖先 overflow 为 auto/scroll 且确实可滚）：
    // 平移它只会把内容推出滚动框（底部留白、滚动条错位、顶部内容再也滚不回来），不解决任何截断 ⇒ 跳过。
    // 典型：BruteCtxMenu 的 .bcm-list（一级在宿主容器里、二级在 .bcm-sub 滚动框里）。
    if (isScrollContent(el)) return
    // 非 fixed/absolute（罕见）：退化为 transform 平移
    el.style.transform = `translate(${sx}px, ${sy}px)`
  }
}

/** 元素是否为某个可滚动祖先的"滚动内容"（自身不带定位、无法脱离该滚动框） */
function isScrollContent(el: HTMLElement): boolean {
  let p = el.parentElement
  while (p && p !== document.body && p.nodeType === 1) {
    const ocs = window.getComputedStyle(p)
    if (/(auto|scroll)/.test(ocs.overflowY) && p.scrollHeight > p.clientHeight + 1) return true
    if (/(auto|scroll)/.test(ocs.overflowX) && p.scrollWidth > p.clientWidth + 1) return true
    p = p.parentElement
  }
  return false
}

/** 对元素内部当前可见的 .submenu 逐个做同口径纠偏（父菜单纠偏后调用） */
function fitVisibleSubmenus(root: HTMLElement): void {
  const subs = root.querySelectorAll<HTMLElement>('.submenu')
  for (let i = 0; i < subs.length; i++) {
    const sub = subs[i]
    if (!(sub.offsetWidth > 0 && sub.offsetHeight > 0)) continue
    fitCtxMenuToViewport(sub)
  }
}

/**
 * v-ctx-fit 全局指令实现。挂在自绘右键菜单**根元素**上：
 *   <div v-if="menu.visible" class="context-menu" :style="{ left: x+'px', top: y+'px' }" v-ctx-fit>
 * mounted（v-if 首次显示）与 updated（v-show 切换 / 菜单项增减）都会重新纠偏；
 * 同时夹带可见 .submenu 的纠偏，保证"批量标记"这类带子菜单的场景也不截断。
 */
export const ctxFitDirective = {
  // binding.value === false（`v-ctx-fit="false"`）= 该实例不纠偏：递归菜单组件（BruteCtxMenu）
  // 的子级实例根元素是滚动容器里的静态内容块，纠偏会走"非 fixed/absolute → transform 平移"
  // 分支把整块内容 translate 出滚动框（表现为二级菜单底部大片空白、滚动条错位、无法滚动）。
  mounted(el: HTMLElement, binding?: { value?: unknown }) {
    if (binding && binding.value === false) return
    fitCtxMenuToViewport(el)
    fitVisibleSubmenus(el)
  },
  updated(el: HTMLElement, binding?: { value?: unknown }) {
    if (binding && binding.value === false) return
    fitCtxMenuToViewport(el)
    fitVisibleSubmenus(el)
  }
} as Record<string, unknown>
