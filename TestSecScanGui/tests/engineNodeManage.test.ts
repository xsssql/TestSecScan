/**
 * tests/engineNodeManage.test.ts —— 引擎节点管理：右键「刷新」+ 编辑名称按键/失焦守卫（2026-12-22）
 *
 * 用户反馈两件事：
 *  ① 引擎节点列表右键菜单没有刷新；列表为空时不知道是控制器还没推过来还是真的没有节点在线；
 *  ② 编辑节点名称时按回车/空格/点别处会把编辑保存掉——中文输入法下回车/空格用于选词上屏，
 *     体验极差，必须只有「保存」按钮才能提交，且正在编辑的状态不能被 GetSetConfig 下发冲掉。
 *
 * 这些全是接线/时序类行为，纯函数测不到，按项目惯例用源码级护栏钉死（每条都配负向自检）。
 *
 * 运行：node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs \
 *        tests/engineNodeManage.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const vue = read('../src/components/ScanSetting.vue')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

function fnBody(src: string, head: string): string {
  const start = src.indexOf(head)
  assert.ok(start >= 0, `找不到 ${head}`)
  const rest = src.slice(start)
  const end = rest.search(/\n\}[);,]*\s*\n/)
  assert.ok(end > 0, `${head} 的函数体没有找到顶格闭合括号`)
  return rest.slice(0, end + 2)
}

test('右键菜单最上面是「刷新」，且不依赖具体节点（空白区域也能刷新）', () => {
  const menuStart = vue.indexOf('<ul class="menu-list">')
  assert.ok(menuStart >= 0, '找不到右键菜单列表')
  const menu = vue.slice(menuStart, vue.indexOf('</ul>', menuStart) + 5)
  const refreshIdx = menu.indexOf("handleAction('refreshNodes')")
  const detailIdx = menu.indexOf("handleAction('viewNodeDetail')")
  assert.ok(refreshIdx >= 0, '右键菜单缺少「刷新」项')
  assert.ok(detailIdx > refreshIdx, '「刷新」必须在右键菜单最上面（在查看节点详情之前）')
  assert.ok(/\$t\('common\.refresh'\)/.test(menu.slice(refreshIdx, refreshIdx + 120)),
    '刷新菜单项应复用 common.refresh 文案')
  // 节点专属菜单项包在 activeNode 的 v-if 里；空列表右键只显示刷新
  assert.ok(/<template v-if="contextMenu\.activeNode">/.test(menu),
    '节点专属菜单项必须按 activeNode 条件渲染（空白区域右键时隐藏）')
  // 负向自检：旧菜单没有刷新项
  const bad = '<li class="menu-item" @click="handleAction(\'viewNodeDetail\')">'
  assert.ok(!bad.includes("handleAction('refreshNodes')"), '护栏自检失败：判据识别不出缺少刷新项的旧菜单')
})

test('卡片区域（含空列表）右键可弹出刷新；行内右键用 .stop 覆盖为节点菜单', () => {
  assert.ok(/<div class="settings-card-body" @contextmenu\.prevent="onContextMenu\(\$event, null, 'scan'\)">/.test(vue),
    '引擎节点卡片 body 必须绑定空节点右键（列表为空时也能弹出刷新）')
  assert.ok(/@contextmenu\.prevent\.stop="onContextMenu\(\$event, engine, 'scan'\)"/.test(vue),
    '扫描节点行右键必须 .stop（否则冒泡到卡片 body 会被 null 覆盖）')
  assert.ok(/@contextmenu\.prevent\.stop="onContextMenu\(\$event, agent, 'ai'\)"/.test(vue),
    'AI 节点行右键必须 .stop（同上）')
  // 负向自检：没有 .stop 的行右键会覆盖节点上下文
  const bad = '@contextmenu.prevent="onContextMenu($event, engine, \'scan\')"'
  assert.ok(!/@contextmenu\.prevent\.stop="onContextMenu\(\$event, engine, 'scan'\)"/.test(bad),
    '护栏自检失败：判据识别不出未 .stop 的行右键')
})

test('刷新动作：发 GetGuiConfig 请求控制器重推 GetSetConfig，并给出状态栏反馈', () => {
  const body = fnBody(vue, 'function refreshNodeList(): void')
  assert.ok(body.includes("CommandA: 'GetGuiConfig'"), '刷新必须发 GetGuiConfig（控制器会回推 GetSetConfig）')
  assert.ok(body.includes("TcpSend('MainGui'"), '刷新必须经 MainGui 通道发往控制器')
  assert.ok(body.includes("tip(t('common.refreshing'))"), '刷新后应在状态栏提示正在刷新')
  // handleAction 必须在 node 判空之前处理 refreshNodes
  const act = fnBody(vue, 'const handleAction = async (type: string)')
  const refreshIdx = act.indexOf("type === 'refreshNodes'")
  const nodeGuardIdx = act.indexOf('if (!node) return;')
  assert.ok(refreshIdx >= 0, 'handleAction 缺少 refreshNodes 分支')
  assert.ok(nodeGuardIdx > refreshIdx, 'refreshNodes 必须在 if (!node) return 之前处理（空列表右键也能刷新）')
  // 负向自检：把刷新放在 node 判空之后就会空列表无法刷新
  const bad = 'closeContextMenu(); if (!node) return; if (type === \'refreshNodes\') refreshNodeList();'
  assert.ok(!(bad.indexOf("type === 'refreshNodes'") < bad.indexOf('if (!node) return;')),
    '护栏自检失败：判据识别不出顺序写反的实现')
})

test('扫描节点空列表有明确空态提示（区分"没推过来"与"真没节点"）', () => {
  assert.ok(vue.includes("ScanSetting.Empty.NoOnlineScanNode"), '扫描节点表为空时必须显示空态文案')
  assert.ok(vue.includes("$t('ScanSetting.Empty.NoOnlineScanNode')"), '空态文案应走 i18n 键')
})

test('编辑节点名称：回车/空格/失焦都不保存，只有「保存」按钮提交', () => {
  const inputLine = vue.slice(vue.indexOf('v-if="engine.editing" type="text"'), vue.indexOf('v-if="engine.editing" type="text"') + 400)
  assert.ok(inputLine.includes('@keydown="guardEngineEditKey"'), '编辑输入框必须绑定 keydown 守卫')
  assert.ok(inputLine.includes('@keyup="guardEngineEditKey"'), '编辑输入框必须绑定 keyup 守卫')
  assert.ok(!/@blur=/.test(inputLine), '编辑输入框不得绑定 @blur 保存（点击其他地方不能提交）')
  assert.ok(!/@key(up|down)\.enter=/.test(inputLine), '编辑输入框不得绑定回车保存')
  // 保存/取消只由按钮 click 触发
  assert.ok(/@click="saveEngine\(engine\)"/.test(vue), '保存必须走「保存」按钮')
  const guard = fnBody(vue, 'function guardEngineEditKey(event: KeyboardEvent): void')
  assert.ok(/event\.isComposing/.test(guard) && /keyCode === 229/.test(guard),
    '守卫必须放过输入法组词中的按键（isComposing / keyCode 229）')
  assert.ok(/event\.stopPropagation\(\)/.test(guard), '回车/空格必须 stopPropagation，避免触发全局快捷键/保存')
  assert.ok(!/event\.preventDefault\(\)/.test(guard.replace(/if \(event\.key === 'Enter'\) event\.preventDefault\(\);/, '')),
    '除回车外不得 preventDefault（空格要能正常输入，输入法选词不能被破坏）')
  // 负向自检：旧式回车保存写法必须被识别
  const bad = '<input @keyup.enter="saveEngine(engine)">'
  assert.ok(/@key(up|down)\.enter=/.test(bad), '护栏自检失败：判据识别不出回车保存的旧写法')
})

test('GetSetConfig 下发时保留正在编辑节点的 editing/输入值（防止编辑框突然消失）', () => {
  const body = fnBody(vue, 'function applyRemoteConfig(jsonData: Record<string, unknown>): void')
  assert.ok(/const editingNodes = new Map/.test(body), '应用下发前必须捕获正在编辑的节点')
  assert.ok(/if \(n\.editing\) editingNodes\.set\(n\.NodeUUID/.test(body), '按 NodeUUID 捕获 editing 节点')
  assert.ok(/const edit = editingNodes\.get\(n\.NodeUUID\)/.test(body), '替换数组后要按 NodeUUID 贴回编辑态')
  assert.ok(/n\.editing = true/.test(body) && /n\.NodeName = edit\.NodeName/.test(body),
    '贴回时必须恢复 editing 与用户已输入的名称')
})

test('语言包：NoOnlineScanNode 中英齐备、英文无中文，_packVersion 与指纹一致', () => {
  const cn = cnPack?.ScanSetting?.Empty?.NoOnlineScanNode
  const en = enPack?.ScanSetting?.Empty?.NoOnlineScanNode
  assert.equal(typeof cn, 'string', 'cn 包缺少 ScanSetting.Empty.NoOnlineScanNode')
  assert.equal(typeof en, 'string', 'en 包缺少 ScanSetting.Empty.NoOnlineScanNode')
  assert.ok(String(cn).length > 0 && String(en).length > 0, '空态文案不能为空')
  assert.ok(!/[\u4e00-\u9fff]/.test(String(en)), `en 包 NoOnlineScanNode 仍含中文：${en}`)
  assert.equal(cnPack._packVersion, packFingerprint(cnPack), 'cn 包指纹')
  assert.equal(enPack._packVersion, packFingerprint(enPack), 'en 包指纹')
})
