/**
 * bruteAutoContentLength.test.ts —— 爆破列表「设置 → 自动计算 Content-Length」护栏（2026-12-29）
 *
 * 需求：爆破列表 > 数据包 右键 = 「设置 → 自动计算 Content-Length」（全局开关，默认开）；
 * 打开后「开始测试」时发送的数据包（节点渲染载荷后）自动按实际 body 长度重算 Content-Length。
 * 设置与「数据包重放」模块的发送设置同理；本文件锁：
 *   - BruteSettings 默认 autoContentLen = true，且 HttpBruteWire / HttpBruteDryRunWire 带 AutoContentLength（与 Go 侧逐字镜像）；
 *   - BrutePacketTab 右键菜单「设置」子菜单 + 勾选项（checked 状态）；
 *   - BruteCtxMenu 支持 `checked` 勾选图标；
 *   - Go 侧 HttpBruteData.AutoContentLength + fixBruteContentLength 已实现并在 sendStep 里调用。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')
const g = {
  types: read('../src/components/js/utils/bruteForce/bruteTypes.ts'),
  tab: read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue'),
  menu: read('../src/components/subcomponent/BruteForce/BruteCtxMenu.vue'),
  icons: read('../src/components/js/utils/bruteForce/bruteCtxIcons.ts'),
  mod: read('../src/components/BruteForceModule.vue'),
  goBrute: read('../../TestSecScanClient/scanFun/HttpBrute.go'),
  goConf: read('../../TestSecScanClient/confType/conf.go'),
}

test('BruteSettings 默认 autoContentLen = true，wire 带 AutoContentLength（与 Go 逐字镜像）', () => {
  assert.ok(g.types.includes('autoContentLen: boolean'), 'BruteSettings 必须有 autoContentLen')
  assert.ok(g.types.includes('autoContentLen: true'), 'defaultSettings 默认开（true）')
  assert.ok(g.types.includes('AutoContentLength?: boolean'), 'HttpBruteWire 必须有 AutoContentLength')
  assert.ok(g.types.includes('AutoContentLength?: boolean'), 'HttpBruteDryRunWire 同口径')
  // GUI 组装 wire 时透传 settings.autoContentLen
  assert.ok(g.mod.includes('AutoContentLength: !!settings.autoContentLen'), 'httpBrute 与 dryrun 都要带 AutoContentLength')
  assert.equal((g.mod.match(/AutoContentLength: !!settings\.autoContentLen/g) || []).length, 2,
    '正式爆破与试跑两处都要带 AutoContentLength')
  assert.ok(g.goConf.includes('AutoContentLength bool `json:"AutoContentLength,omitempty"`'), 'Go HttpBruteData 字段同键')
})

test('BrutePacketTab 右键「设置 → 自动计算 Content-Length」子菜单 + 勾选态', () => {
  assert.ok(g.tab.includes("key: 'settings'"), '右键必须有设置菜单项')
  assert.ok(g.tab.includes("t('Brute.Packet.Ctx.Settings')"), '设置文案键')
  assert.ok(g.tab.includes("t('Brute.Packet.Ctx.AutoContentLength')"), '自动计算 Content-Length 文案键')
  assert.ok(g.tab.includes('checked: !!props.settings.autoContentLen'), '勾选态取 settings.autoContentLen')
  assert.ok(g.tab.includes('function toggleAutoContentLen'), '必须可切换开关')
  // 图标在图标表里真实存在
  assert.ok(g.icons.includes("settings: '"), 'settings 图标必须在 CTX_ICON_SVG 里')
  assert.ok(g.menu.includes('it.checked !== undefined'), 'BruteCtxMenu 必须支持 checked 勾选图标')
})

test('Go 节点：fixBruteContentLength 已实现，sendStep 在渲染后调用（非二进制），AutoContentLength 字段存在', () => {
  assert.ok(g.goBrute.includes('func fixBruteContentLength(text string) string'), '必须有 fixBruteContentLength')
  assert.ok(g.goBrute.includes('fixBruteContentLength(sendText)'), 'sendStep 里必须调用（渲染后重算 CL）')
  assert.ok(g.goBrute.includes('AutoContentLength'), 'Go 侧必须有 AutoContentLength 开关判断')
  // 编译期测试由 `go test ./scanFun -run TestFixBruteContentLength` 覆盖（见 HttpBrute_test.go）
  assert.ok(read('../../TestSecScanClient/scanFun/HttpBrute_test.go').includes('TestFixBruteContentLength'), 'Go 单测已存在')
})
