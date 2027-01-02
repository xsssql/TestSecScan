/**
 * 右键菜单视口内自动纠偏护栏（2026-11-09）
 *
 * 背景：全项目自绘右键菜单普遍用裸 clientX/clientY 定位，鼠标在表格/列表**底部**右键时
 * 菜单下半截被窗口边缘截断（任务列表、扫描URL表格、CVE/SCA 库、数据重放、爆破、
 * 目录扫描、全局扫描过滤规则等全部命中）。修复方案：全局指令 `v-ctx-fit`
 * （src/components/js/utils/ctxMenuFit.ts，main.ts 注册）——菜单渲染后实测尺寸，
 * 溢出视口就整体回移；TS 程序化菜单调 fitCtxMenuToViewport()。
 *
 * 本文件钉两类事实：
 *   A. 纠偏语义 —— 底/右溢出向内拉、顶/左兜底钉缘、已在视口内零改动、
 *      祖先缩放时差量按比例换算（伪 window + 伪元素注入，不需真 DOM）；
 *   B. 接线 —— 用户点名的每一处右键菜单根元素都必须挂着 v-ctx-fit
 *      （这类接线退化不会编译报错，只会让某一页静默回到"底部被截断"）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/ctxMenuFit.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
// 被测实现（模块顶层不碰 window，可在 Node 里安全 import）
import { fitCtxMenuToViewport } from '../src/components/js/utils/ctxMenuFit.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

// ───────────── 伪 window / 伪元素：让 ctxMenuFit.ts 可以在 Node 里跑 ─────────────

interface FakeEl {
  nodeType: number
  offsetWidth: number
  offsetHeight: number
  rect: { left: number; top: number; right: number; bottom: number; width: number; height: number }
  style: Record<string, string>
  computed: { position: string; left: string; top: string }
  getBoundingClientRect: () => { left: number; top: number; right: number; bottom: number; width: number; height: number }
}

function fakeEl(opts: {
  left: number; top: number; width: number; height: number
  offsetScale?: number // rect.width = width * offsetScale 时模拟祖先缩放
  position?: string
  cssLeft?: string; cssTop?: string
}): FakeEl {
  const scale = opts.offsetScale ?? 1
  const rect = {
    left: opts.left,
    top: opts.top,
    width: opts.width * scale,
    height: opts.height * scale,
  }
  return {
    nodeType: 1,
    offsetWidth: opts.width,
    offsetHeight: opts.height,
    rect: { ...rect, right: rect.left + rect.width, bottom: rect.top + rect.height },
    style: {},
    computed: {
      position: opts.position ?? 'fixed',
      left: opts.cssLeft ?? `${opts.left}px`,
      top: opts.cssTop ?? `${opts.top}px`,
    },
    getBoundingClientRect: () => ({ ...rect, right: rect.left + rect.width, bottom: rect.top + rect.height }),
  }
}

/** 注入伪 window（ctxMenuFit 只用 innerWidth/innerHeight/getComputedStyle）后执行断言 */
function withView(view: { w: number; h: number }, fn: () => void): void {
  const prev = (globalThis as any).window
  ;(globalThis as any).window = {
    innerWidth: view.w,
    innerHeight: view.h,
    getComputedStyle: (el: FakeEl) => el.computed,
  }
  try {
    fn()
  } finally {
    if (prev === undefined) delete (globalThis as any).window
    else (globalThis as any).window = prev
  }
}

// ───────────────────────── A. 纠偏语义 ─────────────────────────

test('底部溢出：菜单整体上移，收进视口下缘（用户反馈的核心场景）', () => {
  withView({ w: 1000, h: 800 }, () => {
    // 右键点在 y=750，菜单高 300 ⇒ bottom=1050，探出下缘 258px
    const el = fakeEl({ left: 100, top: 750, width: 200, height: 300 })
    fitCtxMenuToViewport(el as any)
    // computed top 750，需上移到 800-8-300=492 ⇒ top = 750-258
    assert.equal(el.style.top, '492px')
    assert.equal(el.style.left, '100px') // 右侧未溢出，横向不动
  })
})

test('底部+右侧双溢出：两个方向都收回来', () => {
  withView({ w: 1000, h: 800 }, () => {
    const el = fakeEl({ left: 950, top: 700, width: 200, height: 300 })
    fitCtxMenuToViewport(el as any)
    assert.equal(el.style.left, '792px') // 1000-8-200
    assert.equal(el.style.top, '492px') // 800-8-300
  })
})

test('已在视口内：零改动（幂等）', () => {
  withView({ w: 1000, h: 800 }, () => {
    const el = fakeEl({ left: 300, top: 200, width: 200, height: 150 })
    fitCtxMenuToViewport(el as any)
    assert.deepEqual(el.style, {})
  })
})

test('窗口比菜单还矮：钉到上缘（margin 兜底）', () => {
  withView({ w: 1000, h: 200 }, () => {
    const el = fakeEl({ left: 0, top: 150, width: 400, height: 300 })
    fitCtxMenuToViewport(el as any)
    assert.equal(el.style.top, '8px') // 150+dy >= 8 ⇒ dy = -142
  })
})

test('祖先缩放（思维导图画布 pan/scale）：差量按比例换算', () => {
  withView({ w: 1000, h: 800 }, () => {
    // 画布 scale=2：rect 尺寸是 offset 的 2 倍，style 里 1px 位移 = 视口 2px
    const el = fakeEl({ left: 100, top: 600, width: 100, height: 200, offsetScale: 2 })
    fitCtxMenuToViewport(el as any)
    // rect.bottom=1000，需上移视口 208px ⇒ style 差量 104px ⇒ computed top 600 → 496
    assert.equal(el.style.top, '496px')
    assert.equal(el.style.left, '100px')
  })
})

test('隐藏中的菜单（offsetWidth=0）：跳过不处理', () => {
  withView({ w: 1000, h: 800 }, () => {
    const el = fakeEl({ left: 100, top: 750, width: 200, height: 300 })
    el.offsetWidth = 0
    fitCtxMenuToViewport(el as any)
    assert.deepEqual(el.style, {})
  })
})

test('absolute 定位同样生效', () => {
  withView({ w: 1000, h: 800 }, () => {
    const el = fakeEl({ left: 100, top: 750, width: 200, height: 300, position: 'absolute' })
    fitCtxMenuToViewport(el as any)
    assert.equal(el.style.top, '492px')
  })
})

// ───────────────────────── B. 接线：v-ctx-fit 全局注册 ─────────────────────────

const MAIN = read('../src/main.ts')
test('main.ts 注册了 v-ctx-fit 全局指令并导入实现', () => {
  assert.match(MAIN, /import \{ ctxFitDirective \} from '@\/components\/js\/utils\/ctxMenuFit'/)
  assert.match(MAIN, /app\.directive\('ctx-fit', ctxFitDirective\)/)
})

const CTX_FIT_SRC = read('../src/components/js/utils/ctxMenuFit.ts')
test('ctxFitDirective 必须同时覆盖 mounted 与 updated（v-if 首开 + v-show 切换/内容变化）', () => {
  assert.match(CTX_FIT_SRC, /mounted\(\s*el[\s\S]*?fitCtxMenuToViewport\(el\)/)
  assert.match(CTX_FIT_SRC, /updated\(\s*el[\s\S]*?fitCtxMenuToViewport\(el\)/)
})

// ───────────────────────── C. 接线：用户点名页面 + 全量排查清单 ─────────────────────────
// 每一项都是"菜单根元素必须挂 v-ctx-fit"。路径相对 TestSecScanGui/。

const MUST_HAVE_CTX_FIT: Array<{ file: string; why: string }> = [
  // 任务列表
  { file: 'src/components/TaskList.vue', why: '任务列表右键菜单' },
  // 新建Web任务：扫描URL 表格（用户直接反馈场景）及其余页签
  { file: 'src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', why: '新建Web任务>扫描URL 表格右键' },
  { file: 'src/components/subcomponent/NewWebTask/WS_ScanUrl.vue', why: 'WS 页签右键' },
  { file: 'src/components/subcomponent/NewWebTask/SSE_ScanUrl.vue', why: 'SSE 页签右键' },
  { file: 'src/components/subcomponent/NewWebTask/TaskSettings2Tab.vue', why: '任务设置右键' },
  { file: 'src/components/subcomponent/NewWebTask/InterceptTab.vue', why: '拦截页签编辑器右键' },
  // 扫描结果（树形框/漏洞/任务/插件菜单：三个菜单走 ContextMenu.vue 子组件）
  { file: 'src/components/subcomponent/ScanResult/ContextMenu.vue', why: '扫描结果树形框/漏洞/任务右键菜单子组件' },
  { file: 'src/components/subcomponent/ScanResult/VulnDetailPanel.vue', why: '漏洞详情报文右键' },
  // 漏洞列表
  { file: 'src/components/VulnList.vue', why: '漏洞列表右键菜单' },
  { file: 'src/components/subcomponent/VulnList/VulnTestConfig.vue', why: '漏洞列表>测试验证 报文右键' },
  { file: 'src/components/subcomponent/VulnList/CveLibPanel.vue', why: 'CVE 漏洞库表格右键' },
  { file: 'src/components/subcomponent/VulnList/ScaLibPanel.vue', why: 'SCA 组件库表格右键' },
  { file: 'src/components/subcomponent/VulnList/VulnSpecialRules.vue', why: '漏洞特殊规则表格右键' },
  { file: 'src/components/subcomponent/VulnList/PocStorePanel.vue', why: 'POC 商店列表右键' },
  // 数据重放
  { file: 'src/components/ReplayModule.vue', why: '数据重放 分组树/数据包右键' },
  { file: 'src/components/subcomponent/Replay/ReplayHTTP.vue', why: '数据重放 编辑器右键' },
  // 爆破列表（BruteCtxMenu 本身**不挂** v-ctx-fit：它是递归组件，根是宿主容器 / .bcm-sub 滚动框里的
  // 静态内容块，见下方专项用例；视口收口由下面两个宿主负责）
  { file: 'src/components/subcomponent/BruteForce/BrutePacketTab.vue', why: '爆破>数据包右键' },
  { file: 'src/components/subcomponent/BruteForce/BruteStressTab.vue', why: '压测行右键' },
  { file: 'src/components/subcomponent/BruteForce/BrutePayloadTab.vue', why: '载荷处理器右键' },
  // 目录扫描
  { file: 'src/components/PathScan.vue', why: '目录扫描 字典/模板右键' },
  // 内置插件配置>全局扫描过滤规则
  { file: 'src/components/ScanFilterRules.vue', why: '全局扫描过滤规则右键' },
  // 设置 / 日志
  { file: 'src/components/ScanSetting.vue', why: '扫描设置节点列表右键' },
  { file: 'src/components/ScanLog.vue', why: '扫描日志右键（系统日志+日志信息）' },
  // 其余全量排查命中
  { file: 'src/components/CodeAuditPanel.vue', why: '代码审计 规则/豁免右键' },
  { file: 'src/components/CodeAuditResultPanel.vue', why: '审计结果 文件树/报文右键' },
  { file: 'src/components/AiAgentPanel.vue', why: 'AI 渗透 会话/分组/报告右键' },
  { file: 'src/components/subcomponent/AiAgent/PromptGroupTab.vue', why: '提示词分组右键' },
  { file: 'src/components/subcomponent/AiAgent/SkillLibTab.vue', why: '技能库右键' },
  { file: 'src/components/Fingerprint/FingerprintPanel.vue', why: '指纹任务历史/指纹库右键' },
  { file: 'src/components/PluginStorePanel.vue', why: '插件商店 卡片/签名右键' },
  { file: 'src/components/subcomponent/PluginStore/PluginFsSandbox.vue', why: '插件沙箱文件右键' },
  { file: 'src/components/subcomponent/PluginStore/PluginSourceEditor.vue', why: '插件源码树右键' },
  { file: 'src/components/js/HexEditor.vue', why: '十六进制编辑器右键' },
  { file: 'src/components/subcomponent/Hook/HookTrafficList.vue', why: 'Hook 流量编辑器右键' },
  { file: 'src/components/subcomponent/Encoding/EncodingContextMenu.vue', why: '编码编辑器右键菜单组件' },
  { file: 'src/components/subcomponent/Setting/EncodingMenu.vue', why: '编码下拉菜单组件' },
  { file: 'src/components/subcomponent/Encoding/ImageRenderPanel.vue', why: '图片渲染右键' },
  { file: 'src/components/subcomponent/Encoding/MdRenderPanel.vue', why: 'Markdown 树/预览右键' },
  { file: 'src/components/ai/WorkflowMindmap.vue', why: 'AI 工作流思维导图节点右键' },
  { file: 'src/plugin/PluginContextMenu.vue', why: '通用插件右键菜单子组件（Overview/ScanResult/ReplayModule/NewWebTask 复用）' },
]

test('所有自绘右键菜单根元素都挂了 v-ctx-fit（漏挂 = 该页底部截断回归）', () => {
  const missing = MUST_HAVE_CTX_FIT.filter(({ file }) => !read(`../${file}`).includes('v-ctx-fit'))
  assert.deepEqual(
    missing.map(m => `${m.file}（${m.why}）`),
    [],
    '以下文件的右键菜单没有挂 v-ctx-fit，请在菜单根元素开始标签补上'
  )
})

test('BruteCtxMenu 根元素不得挂 v-ctx-fit（递归组件：静态内容块被 translate 出滚动框 ⇒ 二级菜单留白/滚动条错位）', () => {
  const src = read('../src/components/subcomponent/BruteForce/BruteCtxMenu.vue')
  assert.match(src, /<div class="bcm-list" role="menu">/, '.bcm-list 根元素必须是不带指令的纯内容块')
  assert.ok(!/<div[^>]*class="bcm-(list|sub)"[^>]*v-ctx-fit/.test(src), 'bcm-list / bcm-sub 上不得挂 v-ctx-fit')
  // 视口收口改由宿主容器 + .bcm-sub 的 clamp 负责
  for (const host of ['BrutePacketTab.vue', 'BruteStressTab.vue']) {
    assert.ok(read(`../src/components/subcomponent/BruteForce/${host}`).includes('v-ctx-fit'), `${host} 宿主容器必须挂 v-ctx-fit`)
  }
  assert.ok(src.includes('clampFloatMenuInViewport('), '.bcm-sub 必须仍走 clampFloatMenuInViewport 收口')
})

test('fitCtxMenuToViewport 源码：滚动框内的静态内容块不做 transform 纠偏（兜底）', () => {
  const src = read('../src/components/js/utils/ctxMenuFit.ts')
  assert.match(src, /if \(isScrollContent\(el\)\) return/, 'transform 平移分支前必须有滚动内容块判定')
})
