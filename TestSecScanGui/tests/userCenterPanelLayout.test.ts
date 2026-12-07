/**
 * 用户中心 · 面板高度 / 折叠区 / 证据上传（2026-11-11）
 *
 * 钉住三个「坏了也不报错」的形态：
 *   ① 面板必须限高 + 内容区滚动。弹窗是 fixed 锚在左下角用户栏上方、自底向上展开的，
 *      max-height 缺失时内容一多（云端记录几十个 MAC）整个面板就长到屏幕外，
 *      顶部标题与标签页被顶出可视区 —— 现场表现是「申请解封标签根本点不了」；
 *   ② 个人信息页的账户资料 / 最近登录硬件必须默认收起的折叠区，且 MAC 列表自身限高滚动；
 *   ③ 证据材料不得退回原生 <input type="file">（外观与面板设计语言完全不搭），
 *      必须走虚线上传区 + 点击/拖拽两个入口，且 2MB / 5 个约束仍生效。
 *
 * 跑法：
 *   cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/userCenterPanelLayout.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vue = read('../src/components/UserCenter.vue')
const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
const en = JSON.parse(read('../GuiConfig/language/en.json'))

/** 取 <style> 段（只在这个范围里找 CSS 规则，避免命中模板里的同名 class）。 */
function styleBlock(src: string): string {
  const start = src.indexOf('<style')
  const open = src.indexOf('>', start)
  const end = src.lastIndexOf('</style>')
  assert.ok(start >= 0 && open > start && end > open, '未找到 <style> 段')
  return src.slice(open + 1, end)
}

/** 取某条 CSS 规则的声明体（选择器必须精确匹配到 "{ " 之前，防 .uc-body 命中 .uc-body-xxx）。 */
function cssRule(css: string, selector: string): string {
  const re = new RegExp(`(^|\\n)\\s*${selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*\\{`)
  const m = re.exec(css)
  assert.ok(m, `CSS 中应有 ${selector} 规则`)
  const open = css.indexOf('{', m.index + m[0].length - 1)
  const close = css.indexOf('}', open)
  assert.ok(open >= 0 && close > open, `${selector} 规则括号不配平`)
  return css.slice(open + 1, close)
}

/** 括号配平取函数体（从 anchor 起）。 */
function funcBody(src: string, anchor: string): string {
  const at = src.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  const open = src.indexOf('{', at)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}' && --depth === 0) return src.slice(at, i + 1)
  }
  throw new Error(`${anchor} 括号不配平`)
}

const style = styleBlock(vue)

test('① 面板限高：maxHeight 由 positionPanel 计算，内容区是唯一滚动容器', () => {
  const fn = funcBody(vue, 'function positionPanel(')
  assert.match(fn, /panelStyle\.maxHeight\s*=/, 'positionPanel 必须写入 maxHeight（否则弹窗会长到屏幕外）')
  assert.match(fn, /getBoundingClientRect\(\)/, 'panelStyle 必须按用户栏实际位置计算')

  // 展开面板的每条路径都要定位：点击用户栏 / 外部事件唤起 / 自动弹续期
  assert.match(funcBody(vue, 'function toggleOpen('), /positionPanel\(\)/, 'toggleOpen 必须调用 positionPanel')
  assert.match(vue, /eventBus\.on\('open-user-center'[\s\S]{0,200}positionPanel\(\)/,
    "open-user-center 唤起面板时必须定位（否则 maxHeight 为空、限高失效）")
  assert.match(funcBody(vue, 'function maybeAutoOpenRenewal('), /positionPanel\(\)/,
    '自动弹出续期窗口时必须定位')

  const body = cssRule(style, '.uc-body')
  assert.match(body, /overflow-y:\s*auto/, '.uc-body 必须纵向滚动')
  assert.match(body, /min-height:\s*0/, '.uc-body 是 flex 子项，缺 min-height:0 时不会滚动')

  const panel = cssRule(style, '.uc-panel')
  assert.match(panel, /display:\s*flex/, '.uc-panel 必须纵向 flex 布局（头/标签页固定、内容区滚动）')
  assert.match(panel, /flex-direction:\s*column/, '.uc-panel 必须是 column 方向')
  assert.match(cssRule(style, '.uc-tabs'), /flex:\s*none/,
    '.uc-tabs 必须 flex:none，否则内容变高时标签页会被压缩/挤走')

  // 窗口尺寸变化要重算（缩小窗口后标签页再次被顶出可视区）
  assert.match(vue, /addEventListener\('resize', onWindowResize\)/, '必须监听窗口 resize')
  assert.match(vue, /removeEventListener\('resize', onWindowResize\)/, 'onUnmounted 必须解绑 resize')
})

test('② 折叠区：账户资料与最近登录硬件默认收起，MAC 列表自身限高', () => {
  assert.match(vue, /const accountOpen = ref\(false\)/, 'accountOpen 必须默认 false（收起）')
  assert.match(vue, /const hardwareOpen = ref\(false\)/, 'hardwareOpen 必须默认 false（收起）')
  assert.match(vue, /v-show="accountOpen"/, '账户资料必须用 v-show="accountOpen" 收起')
  assert.match(vue, /v-show="hardwareOpen"/, '最近登录硬件必须用 v-show="hardwareOpen" 收起')
  assert.match(vue, /@click="accountOpen = !accountOpen"/, '账户资料折叠头必须可展开/收起')
  assert.match(vue, /@click="hardwareOpen = !hardwareOpen"/, '硬件信息折叠头必须可展开/收起')

  const macList = cssRule(style, '.uc-mac-list')
  assert.match(macList, /max-height:\s*\d+px/, 'MAC 列表必须自带 max-height（MAC 再多也不撑高面板）')
  assert.match(macList, /overflow-y:\s*auto/, 'MAC 列表必须可滚动')
})

test('③ 证据材料：虚线上传区（点击 + 拖拽），不得退回原生 file 控件', () => {
  assert.doesNotMatch(vue, /<input[^>]*type="file"[^>]*class="uc-input"/,
    '不得把原生 <input type="file" class="uc-input"> 放回表单（外观丑且与面板风格不搭）')

  assert.match(vue, /<input ref="evidenceInput" type="file" class="uc-upload-input"/,
    '隐藏的原生控件必须存在（点击上传区时程序化触发）')
  assert.match(vue, /class="uc-upload-btn" @click="pickEvidence"/, '上传区必须有美化的按钮并绑定 pickEvidence')
  // 投放判定挂在整块申请表上（拖歪了也不会落到窗口上导致渲染层跳走），上传区只负责高亮
  const formTag = vue.slice(vue.indexOf("v-if=\"tab === 'unblock'\""))
  assert.match(formTag.slice(0, 400), /@drop\.prevent="onEvidenceDrop"/,
    '解封申请表必须接住 drop（否则文件落到面板空白处会让渲染层导航到 file://）')
  assert.match(formTag.slice(0, 400), /@dragleave\.prevent="onDragLeave"/,
    '拖拽离开必须用 onDragLeave 判断（子元素间移动也会触发 dragleave，直接置 false 会闪烁）')
  assert.match(vue, /uc-upload-input\s*\{[^}]*display:\s*none/, '原生控件必须隐藏（display:none）')

  assert.match(funcBody(vue, 'function pickEvidence('), /evidenceInput\.value\?\.click\(\)/,
    'pickEvidence 必须触发隐藏控件')

  // 点击与拖拽共用同一套约束，约束只能有一处实现
  const add = funcBody(vue, 'function addEvidenceFiles(')
  assert.match(add, /2 \* 1024 \* 1024/, '证据材料 2MB 上限丢失')
  assert.match(add, /unblockForm\.evidence\.length >= 5/, '证据材料 5 个上限丢失')
  assert.match(funcBody(vue, 'function onUnblockEvidencePick('), /addEvidenceFiles\(/,
    '点击选择必须走共用的 addEvidenceFiles')
  assert.match(funcBody(vue, 'function onEvidenceDrop('), /addEvidenceFiles\(/,
    '拖拽投放必须走共用的 addEvidenceFiles')
})

test('④ 新增折叠/上传文案在 cn 与 en 齐备', () => {
  const want: ReadonlyArray<readonly [string, string, string]> = [
    ['UserCenter', 'Section', 'AccountInfo'],
    ['UserCenter', 'Label', 'UserId'],
    ['UserCenter', 'Label', 'PointsUnit'],
    ['UserCenter', 'LastLogin', 'MacCount'],
    ['UserCenter', 'Unblock', 'ChooseFile'],
    ['UserCenter', 'Unblock', 'DropHint'],
  ]
  for (const [a, b, c] of want) {
    assert.ok(cn[a]?.[b]?.[c], `cn.json 缺 ${a}.${b}.${c}`)
    assert.ok(en[a]?.[b]?.[c], `en.json 缺 ${a}.${b}.${c}`)
  }
  // 占位符序列必须一致（{n} 是 MAC 数量）
  assert.match(cn.UserCenter.LastLogin.MacCount, /\{n\}/, 'cn MacCount 必须带 {n}')
  assert.match(en.UserCenter.LastLogin.MacCount, /\{n\}/, 'en MacCount 必须带 {n}')
})
