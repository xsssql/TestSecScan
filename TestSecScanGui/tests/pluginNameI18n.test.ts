/**
 * 插件名称多语言 + 挂载入口去重护栏（2026-09-27 新增）
 *
 * 用户报的 bug：软件语言从中文切成英文后，「动态插件」里同一个插件出现两个入口
 * （一个英文名、一个中文名，中文那个点了没反应）。两条独立成因，这里各钉一条：
 *
 *  ① **挂载入口注册表键里带了 title** → 插件页收到 tss:lang-change 后用新语言名重新
 *     register，旧语言那一条没被覆盖而是并存（pluginHost.registerPluginMount）。
 *     入口身份 = (pluginId, mountPoint)，title 只是显示属性。
 *  ② **插件页签名称读的是 manifest.name** → 那是安装时写死的中文名（安装器只取
 *     info.yaml 的 cn 名），页面切英文也不会变（App.vue / PluginManagerPanel.vue）。
 *     现在 manifest 带 names/descriptions 全语言表，渲染层按 locale 取。
 *
 * 断言方式：能直接跑逻辑的就跑逻辑（pluginMeta 取名、安装器语言解析）；
 * 依赖 Vue/Electron 运行时的部分（pluginHost 的面板注册）用**源码契约**钉住关键写法
 * ——这类"少写一个条件就静默出错"的地方，纯靠人眼 review 必然漏。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  localizedPluginName,
  localizedPluginDescription,
  toLocalizedPluginList,
} from '../src/plugin/pluginMeta.ts'
import { extractPluginLanguages, extractPluginName } from '../electron/eleMain/plugin/guiPluginInstaller.ts'

const GUI = fileURLToPath(new URL('..', import.meta.url))
const ROOT = path.resolve(GUI, '..') // 仓库根（与 pluginExttoolsSchema.test.ts 同约定）
const read = (rel: string) => fs.readFileSync(path.join(ROOT, rel), 'utf-8')

// ── ① 按界面语言取名：回退链必须完整（任何一步缺失都会显示空白或中文） ─────────────
test('localizedPluginName：按语言取，回退顺序 names[locale] → names.cn → name → pluginId', () => {
  const manifest = { id: 'p1', name: '外部工具', names: { cn: '外部工具', en: 'External tools' } }
  assert.equal(localizedPluginName(manifest, 'en'), 'External tools')
  assert.equal(localizedPluginName(manifest, 'cn'), '外部工具')
  // 插件包没提供该语言 → 回退 cn（不能显示空）
  assert.equal(localizedPluginName(manifest, 'ja'), '外部工具')
  // 老插件包没有 names → 回退平面 name
  assert.equal(localizedPluginName({ id: 'p1', name: '旧插件' }, 'en'), '旧插件')
  // 什么都没有 → 用 pluginId 兜底（绝不返回空串，否则页签渲染成空白按钮）
  assert.equal(localizedPluginName({ id: 'p1' }, 'en', 'p1'), 'p1')
  assert.equal(localizedPluginName(undefined, 'en', 'p1'), 'p1')
  // 非法语言代码不得崩、不得取错（回退 cn）
  assert.equal(localizedPluginName(manifest, '../etc'), '外部工具')
  assert.equal(localizedPluginName(manifest, ''), '外部工具')
  // 语言表里空值要被跳过（安装器可能写入半成品）
  assert.equal(localizedPluginName({ id: 'p', name: 'n', names: { en: '', cn: '' } }, 'en'), 'n')
})

test('localizedPluginDescription：同款回退链', () => {
  const m = { descriptions: { cn: '中文简介', en: 'English intro' } }
  assert.equal(localizedPluginDescription(m, 'en'), 'English intro')
  assert.equal(localizedPluginDescription(m, 'ja'), '中文简介')
  assert.equal(localizedPluginDescription({ description: '平面简介' }, 'en'), '平面简介')
  assert.equal(localizedPluginDescription({}, 'en'), '')
})

test('toLocalizedPluginList：顺序与输入一致（页签号=下标+18 依赖该顺序）', () => {
  const list = [
    { pluginId: 'a', manifest: { names: { cn: '甲', en: 'A' } } },
    { pluginId: 'b', manifest: { names: { cn: '乙', en: 'B' } } },
  ]
  assert.deepEqual(toLocalizedPluginList(list, 'en').map((p) => p.pluginId), ['a', 'b'])
  assert.deepEqual(toLocalizedPluginList(list, 'en').map((p) => p.name), ['A', 'B'])
  assert.deepEqual(toLocalizedPluginList(list, 'cn').map((p) => p.name), ['甲', '乙'])
})

// ── ② 挂载入口注册表：键必须只由 (pluginId, mountPoint) 决定 ──────────────────────
test('挂载入口注册表的键不得包含 title（否则切语言会多出一个入口）', () => {
  const src = read('TestSecScanGui/src/plugin/pluginHost.ts')
  // 反例写法：pluginMountRegistry.set(m.pluginId + '|' + m.mountPoint + '|' + m.title, m)
  assert.ok(
      !/pluginMountRegistry\.set\(\s*m\.pluginId\s*\+\s*'\|'\s*\+\s*m\.mountPoint\s*\+\s*'\|'/.test(src),
      'registerPluginMount 的键里带了 title —— 插件页切语言后重新注册会产生重复入口'
  )
  assert.ok(
      /pluginMountRegistry\.set\(m\.pluginId \+ '\|' \+ m\.mountPoint, m\)/.test(src),
      'registerPluginMount 必须以 pluginId|mountPoint 为键（与静态项共用同一身份）'
  )
  // 静态声明去重也按同一身份判重
  assert.ok(
      /pluginMountRegistry\.has\(m\.pluginId \+ '\|' \+ m\.mountPoint\)/.test(src),
      'registerStaticMounts 的 hasDynamic 判断需与新的键格式保持一致'
  )
})

// ── ③ 安装器语言解析：拿真实 info.yaml 跑（跨语言契约，缩进/写法不一也得出同一结果）──
test('extractPluginLanguages 能解析真实 info.yaml（2 空格与 4 空格缩进都要支持）', () => {
  const cases: Array<[string, string, string]> = [
    ['plugin-exttools', '外部工具', 'External tools'],
    ['plugin-sqlmap', 'SqlmapApi检测插件', 'Sqlmap detection'], // 4 空格缩进
    ['plugin-theme-0001', '主题中心', 'Theme Center'],
    ['plugin-assets-0001', '资产收集', 'Asset Collect'],
  ]
  for (const [uuid, cn, en] of cases) {
    const yaml = read(`TestSecController/CtlConfig/plugins/${uuid}/Plugin/Controller/${uuid}/info.yaml`)
    const langs = extractPluginLanguages(yaml)
    assert.equal(langs.names.cn, cn, `${uuid}：cn 名解析不一致`)
    assert.equal(langs.names.en, en, `${uuid}：en 名解析不一致`)
    assert.ok((langs.descriptions.cn || '').length > 0, `${uuid}：cn 简介缺失`)
    assert.ok((langs.descriptions.en || '').length > 0, `${uuid}：en 简介缺失`)
    // 主名称必须取 languages.cn（不能取到 info.yaml 里其它 name 字段，如 sqlmap 的空 name）
    assert.equal(extractPluginName(yaml, uuid), cn, `${uuid}：extractPluginName 口径不对`)
  }
})

test('extractPluginLanguages：容错（无 languages 块 / 内联写法 / 行尾注释）', () => {
  assert.deepEqual(extractPluginLanguages(undefined), { names: {}, descriptions: {} })
  assert.deepEqual(extractPluginLanguages('pluginUUID: x\nauthor: y\n'), { names: {}, descriptions: {} })
  const inline = extractPluginLanguages('languages:\n  cn: { name: 甲, description: 说明 }\n')
  assert.equal(inline.names.cn, '甲')
  const sloppy = extractPluginLanguages('languages:\n    cn:\n        name: 乙 # 注释\n        description: "带引号"\n')
  assert.equal(sloppy.names.cn, '乙')
  assert.equal(sloppy.descriptions.cn, '带引号')
})
