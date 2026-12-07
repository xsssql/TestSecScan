/**
 * 「内置插件配置 → 全局扫描过滤规则」云端能力 + 多语言名称 + 列宽拖动（2026-10-11）
 *
 * 本护栏钉住六组**坏了也不报错**的形态（功能静默不出现、或体验崩而无人知道）：
 *   ① 右键「分享到 TestSecVulnService」必须已改名「分享到云端」；
 *   ② 右键新增「一键拉取云端规则」：命令字两端必须逐字一致（写错＝永远等不到回执），
 *      且在途必须有早退 + 兜底复位（连点会重复全量下载；控制器不可达时按钮会永久卡住）；
 *   ③ 表格「来源」列必须走控制器回填的 Cloud/CloudSame（前端不得自己猜），
 *      且「本地」胶囊**不得是灰色**（用户明确要求）；
 *   ④ 双击规则的「规则名称」不得为空：内置规则只带 NameKey、Name 是空串，必须算"有效显示名"；
 *   ⑤ 编辑器多语言：清单必须与「关于 → 软件语言」同源（i18nList/i18nCurrent），
 *      中文=基准语言存 Name、其它语言存 I18n JSON；名称没改过时必须还原 NameKey
 *      （否则内置规则会被固化成中文名，切英文界面仍显示中文）；
 *   ⑥ 列宽拖动必须"仅本次会话"：不得落盘（localStorage/主进程配置），且卸载要解绑 window 监听。
 *
 * ⚠️ 断言前**必须剥注释**：解释性注释本身就写着这些关键字，不剥会被注释满足 ⇒ 假绿。
 *
 * 跑法（本文件 import 了带相对依赖的 utils，必须带 esm 钩子）：
 *   cd TestSecScanGui && node --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/scanFilterCloudSource.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import {
  SF_BASE_LANG,
  SF_NAME_FIELD,
  filterRuleNameBlock,
  localizedFilterRuleName,
  parseFilterRuleI18n,
  serializeFilterRuleI18n,
} from '../src/components/js/utils/scanFilterI18n.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/ScanFilterRules.vue')
const cnRaw = read('../GuiConfig/language/cn.json')
const enRaw = read('../GuiConfig/language/en.json')
const ctlTcpGui = read('../../TestSecController/dispatch/TcpGuiData.go')
const ctlSync = read('../../TestSecController/dispatch/ScanFilterSync.go')
const scanfilterGo = read('../../TestSecTcpSec/scanfilter/scanfilter.go')

/** 剥掉 JS 块注释与行注释（等长空白替换，避免偏移影响定位） */
function stripJsComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

/** 剥掉 HTML 注释 */
function stripHtmlComments(src: string): string {
  return src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
}

/** 从源码里按括号配平取出以 anchor 起始的函数体 */
function extractFn(src: string, anchor: string): string {
  const at = src.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  const open = src.indexOf('{', at)
  assert.ok(open >= 0, `${anchor} 后应有函数体`)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}') { if (--depth === 0) return src.slice(at, i + 1) }
  }
  throw new Error(`${anchor} 括号不配平`)
}

/** 取语言包里点分路径的值 */
function langGet(json: string, path: string): unknown {
  return path.split('.').reduce<any>((acc, k) => (acc == null ? acc : acc[k]), JSON.parse(json))
}

const vue = stripJsComments(stripHtmlComments(vueRaw))
const scriptStart = vue.indexOf('<script')
const script = vue.slice(scriptStart < 0 ? 0 : scriptStart)
const tpl = vue.slice(0, scriptStart < 0 ? vue.length : scriptStart)
// <style scoped> 在 script 之后：CSS 也从 script 段里按标签切出来单独看
const styleStart = vue.indexOf('<style')
const css = styleStart < 0 ? '' : vue.slice(styleStart)

// ───────────────────── ① 分享入口改名 ─────────────────────

test('① 语言包：分享入口已改名「分享到云端」，中英一致且不再出现 TestSecVulnService', () => {
  assert.equal(langGet(cnRaw, 'ScanFilter.Menu.ShareToCloud'), '分享到云端')
  assert.equal(langGet(enRaw, 'ScanFilter.Menu.ShareToCloud'), 'Share to Cloud')
  assert.ok(!String(langGet(cnRaw, 'ScanFilter.Menu.ShareToCloud')).includes('TestSecVulnService'),
    'cn 标题不得再出现 TestSecVulnService')
  assert.ok(!String(langGet(enRaw, 'ScanFilter.Menu.ShareToCloud')).includes('TestSecVulnService'),
    'en 标题不得再出现 TestSecVulnService')
})

test('① 组件仍用 ScanFilter.Menu.ShareToCloud 渲染该菜单项', () => {
  assert.match(tpl, /\$t\('ScanFilter\.Menu\.ShareToCloud'\)/, '菜单项必须用该语言键渲染')
})

// ───────────────────── ② 一键拉取云端规则 ─────────────────────

test('② 模板必须有「一键拉取云端规则」菜单项并绑到 ctxPullCloud', () => {
  assert.match(tpl, /\$t\('ScanFilter\.Menu\.PullCloud'\)/, '菜单项文案必须用 ScanFilter.Menu.PullCloud')
  assert.match(tpl, /@click="ctxPullCloud"/, '菜单项必须绑 @click="ctxPullCloud"')
})

test('② ctxPullCloud 必须发 PullCloudScanFilterRules 且在途早退（连点会重复全量下载）', () => {
  const body = extractFn(script, 'function ctxPullCloud(')
  assert.match(body, /'PullCloudScanFilterRules'/, '必须发送 PullCloudScanFilterRules 命令')
  assert.match(body, /if\s*\(\s*pulling\.value\s*\)/, '在途时必须早退')
  assert.match(body, /pulling\.value\s*=\s*true/, '必须置在途标记')
  assert.match(body, /window\.setTimeout\(/, '必须有兜底定时器（控制器不可达时不回包，按钮会永久卡住）')
})

test('② 命令字必须与控制器 TcpGuiData.go 逐字一致', () => {
  assert.ok(script.includes("'PullCloudScanFilterRules'"), 'GUI 侧命令字必须存在')
  assert.ok(ctlTcpGui.includes('tcpData.Command2Str == "PullCloudScanFilterRules"'),
    '控制器必须分发 PullCloudScanFilterRules')
  assert.ok(ctlTcpGui.includes('fun.PullCloudScanFilterRules(conn, tcpData)'),
    '控制器必须绑定 fun.PullCloudScanFilterRules')
})

test('② 必须处理 PullCloudScanFilterRulesResult，清在途并重拉规则刷新来源列', () => {
  assert.match(script, /commStr2\s*!==\s*'PullCloudScanFilterRulesResult'/, '必须按二级指令过滤回执')
  const body = extractFn(script, 'function handlePullCloudScanFilterResult(')
  assert.match(body, /pulling\.value\s*=\s*false/, '收到回执必须清除在途标记')
  assert.match(body, /requestRules\(\)/, '收到回执必须重拉规则（来源列标记依赖云端归档缓存）')
})

test('② 拉取结果订阅必须不回放历史（一次性事件，切 tab 不该重复弹旧结果）', () => {
  const m = script.match(/tcpBus\.on\(\s*'scan_filter_pull_result'\s*,[\s\S]{0,80}?\)/)
  assert.ok(m, '必须订阅 scan_filter_pull_result')
  assert.match(m![0], /,\s*false\s*\)/, '拉取结果必须 replayHistory=false')
})

test('② 控制器一键拉取必须**强制**同步（否则版本未变直接跳过，点了"没反应"）', () => {
  const body = extractFn(ctlSync, 'func (fun *ScanFunService) PullCloudScanFilterRules(')
  assert.match(body, /SyncCloudScanFilterRules\(true\)/, '必须强制同步 SyncCloudScanFilterRules(true)')
  assert.ok(!body.includes('SyncCloudScanFilterRules(false)'), '不得用 (false)')
})

// ───────────────────── ③ 「来源」胶囊列 ─────────────────────

test('③ 表头必须有「来源」列（ScanFilter.Col.Source）', () => {
  assert.match(script, /label:\s*'ScanFilter\.Col\.Source'/, 'COLUMNS 必须包含来源列')
  assert.match(tpl, /sf-col-source/, 'tbody 必须有 sf-col-source 单元格')
})

test('③ 来源胶囊判定必须走回填的 Cloud/CloudSame，不能前端自己猜', () => {
  const body = extractFn(script, 'function sourceBadges(')
  assert.match(body, /rule\.Cloud/, '必须读 rule.Cloud')
  assert.match(body, /rule\.CloudSame/, '必须读 rule.CloudSame')
  assert.match(body, /ScanFilter\.Source\.CloudDiff/, '有差异必须用 CloudDiff 文案（不能与完全一致混为一谈）')
})

test('③ 行数据必须透传控制器的 Cloud/CloudSame 标记（漏了＝所有行都只显示「本地」）', () => {
  assert.match(script, /Cloud:\s*r\.Cloud\s*===\s*true/, '映射必须写入 Cloud')
  assert.match(script, /CloudSame:\s*r\.CloudSame\s*===?\s*true/, '映射必须写入 CloudSame')
})

test('③ 共享模块的 Cloud/CloudSame 必须带 omitempty（否则会写进落盘规则文件）', () => {
  assert.ok(scanfilterGo.includes('json:"Cloud,omitempty"'), 'Rule.Cloud 必须 omitempty')
  assert.ok(scanfilterGo.includes('json:"CloudSame,omitempty"'), 'Rule.CloudSame 必须 omitempty')
  assert.ok(scanfilterGo.includes('r.Cloud = false'), 'Normalize 必须清零只读标记（否则污染指纹）')
})

test('③ 「本地」胶囊不得是灰色（用户明确要求，按色相/通道极差正断言）', () => {
  const at = css.indexOf('.sf-src-local')
  assert.ok(at >= 0, 'CSS 必须定义 .sf-src-local')
  const rule = css.slice(at, css.indexOf('}', at) + 1)

  /** 取某属性的首个十六进制色值并解析为 RGB */
  const hexOf = (prop: string): number[] => {
    const m = new RegExp(`${prop}\\s*:\\s*#([0-9a-fA-F]{6})`).exec(rule)
    assert.ok(m, `.sf-src-local 必须为 ${prop} 给出 6 位十六进制色值`)
    const h = m![1]
    return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16))
  }

  // ★ 用"通道极差 + 色相关系"判定，而不是灰色**黑名单**：
  //   黑名单只挡得住列出来的几个色值，任何没列进去的灰（如 #f1f3f4）都能混过去（反向注入实测假绿）。
  //   中性灰的 R/G/B 三通道几乎相等（极差 ≈ 0）；紫罗兰底色必然带明显的蓝/紫偏移。
  for (const prop of ['background', 'color']) {
    const [r, g, b] = hexOf(prop)
    const spread = Math.max(r, g, b) - Math.min(r, g, b)
    assert.ok(spread >= 12, `.sf-src-local 的 ${prop} 不得是中性灰（通道极差 ${spread} < 12）`)
    assert.ok(b > g, `.sf-src-local 的 ${prop} 必须是紫罗兰系（蓝分量应大于绿分量）`)
  }
  assert.ok(!/gray|grey|silver/i.test(rule), '.sf-src-local 不得使用 gray/grey 字面量')
})

test('③ 三个来源胶囊都必须有底色', () => {
  for (const sel of ['.sf-src-local', '.sf-src-cloud', '.sf-src-cloud-diff']) {
    const at = css.indexOf(sel)
    assert.ok(at >= 0, `CSS 必须定义 ${sel}`)
    assert.match(css.slice(at, css.indexOf('}', at) + 1), /background\s*:/, `${sel} 必须有 background`)
  }
})

// ───────────────────── ④ 双击名称为空修复 ─────────────────────

test('④ openEditEditor 必须给出"有效显示名"（内置规则取语言包名），否则输入框空白', () => {
  const body = extractFn(script, 'function openEditEditor(')
  // ★ 2026-10-11 起必须按**基准语言（中文）**取（tl(NameKey, SF_BASE_LANG)）：原先用 t(NameKey)
  //   取的是**软件语言**的值，软件语言为英文时会把英文名当成基准语言名，用户一保存就把英文名
  //   固化成规则 Name（这正是"切英文仍显示中文"那类回归的同源问题，详见 tests/scanFilterEditLang.test.ts ④）
  assert.match(body, /rule\.Name\s*\|\|\s*\(?\s*rule\.NameKey\s*\?\s*tl\(rule\.NameKey,\s*SF_BASE_LANG\)/,
    '必须把"Name 为空的内置规则"按基准语言取内置名填进编辑器')
})

test('④ 基准语言输入框取值为 form.Name || 有效显示名（getter 必须带回落）', () => {
  const body = extractFn(script, 'const nameModel = computed<string>(')
  assert.match(body, /editorForm\.value\.Name\s*\|\|\s*editorNameDefault\.value/,
    '基准语言 getter 必须回落 editorNameDefault')
})

// ───────────────────── ⑤ 编辑器多语言 ─────────────────────

test('⑤ 编辑语言清单必须与「关于 → 软件语言」同源', () => {
  const body = extractFn(script, 'async function loadEditLanguages(')
  assert.match(body, /window\.api\?\.i18nList\?\.\(\)/, '必须用主进程 i18nList 取语言清单')
  assert.match(body, /window\.api\?\.i18nCurrent\?\.\(\)/, '必须用 i18nCurrent 取当前语言')
  assert.match(script, /void loadEditLanguages\(\)/, 'onMounted 必须调用 loadEditLanguages')
})

test('⑤ 基准语言是中文，且切换软件语言时编辑语言跟随', () => {
  assert.equal(SF_BASE_LANG, 'cn')
  assert.match(script, /watch\(locale,/, '必须监听 locale 让编辑语言跟随软件语言')
})

test('⑤ applyEditor 必须序列化 I18n 到规则上（否则翻译不落盘、不下发）', () => {
  const body = extractFn(script, 'function applyEditor(')
  assert.match(body, /form\.I18n\s*=\s*serializeFilterRuleI18n\(editorI18n\.value\)/, '必须回写 form.I18n')
})

test('⑤ 名称没改过必须还原 NameKey（否则内置规则被固化成中文名，切英文仍显示中文）', () => {
  const body = extractFn(script, 'function applyEditor(')
  assert.match(body, /form\.NameKey\s*=\s*editorOriginalNameKey\.value/, '未改动时必须还原原始 NameKey')
  assert.match(body, /editorNameDefault\.value\.trim\(\)/, '未改动判定必须包含"等于有效显示名"这一支')
})

test('⑤ 只读来源标记不得被保存（控制器会按云端归档重算）', () => {
  const body = extractFn(script, 'function applyEditor(')
  assert.match(body, /form\.Cloud\s*=\s*false/, '保存前必须清零 Cloud')
  assert.match(body, /form\.CloudSame\s*=\s*false/, '保存前必须清零 CloudSame')
})

test('⑤ 语言包：编辑器多语言新键中英齐全且英文不含中文', () => {
  const keys = [
    'ScanFilter.Editor.LangHint',
    'ScanFilter.Editor.CopyFromBase',
    'ScanFilter.Editor.CopyFromBaseTip',
    'ScanFilter.Col.Source',
    'ScanFilter.Source.Local',
    'ScanFilter.Source.LocalTip',
    'ScanFilter.Source.Cloud',
    'ScanFilter.Source.CloudSameTip',
    'ScanFilter.Source.CloudDiff',
    'ScanFilter.Source.CloudDiffTip',
    'ScanFilter.Menu.PullCloud',
    'ScanFilter.Hint.ResizeColumn',
    'ScanFilter.Alert.Pulling',
    'ScanFilter.Alert.PullingShort',
    'ScanFilter.Alert.PullBusy',
    'ScanFilter.Alert.PullDone',
    'ScanFilter.Alert.PullNoChange',
    'ScanFilter.Alert.PullFailed',
  ]
  for (const k of keys) {
    const cn = langGet(cnRaw, k)
    const en = langGet(enRaw, k)
    assert.equal(typeof cn, 'string', `cn 缺键 ${k}`)
    assert.equal(typeof en, 'string', `en 缺键 ${k}`)
    assert.ok(String(cn).length > 0, `cn ${k} 不能为空`)
    assert.ok(String(en).length > 0, `en ${k} 不能为空`)
    assert.ok(!/[\u4e00-\u9fff]/.test(String(en)), `en ${k} 不得含中文：${en}`)
  }
})

test('⑤ 语言包：拉取结果文案的占位符序列中英一致', () => {
  const seq = (s: string) => (s.match(/\{[a-zA-Z]+\}/g) || []).join(',')
  for (const k of ['ScanFilter.Alert.PullDone', 'ScanFilter.Alert.PullNoChange']) {
    assert.equal(seq(String(langGet(cnRaw, k))), seq(String(langGet(enRaw, k))), `${k} 占位符序列必须一致`)
  }
})

// ───────────────────── ⑥ 列宽拖动（仅本次会话） ─────────────────────

test('⑥ 表头必须有拖动手柄并绑到 startResize', () => {
  assert.match(tpl, /class="sf-col-resizer"/, '表头必须有拖动手柄')
  assert.match(tpl, /@mousedown\.stop\.prevent="startResize\(\$event,\s*col\.key\)"/,
    '手柄必须 @mousedown.stop.prevent 绑 startResize（否则会顺带触发排序/选中）')
})

test('⑥ startResize 必须按实际像素宽度起算并有最小宽度', () => {
  const body = extractFn(script, 'function startResize(')
  assert.match(body, /getBoundingClientRect\(\)\.width/, '必须取实际渲染宽度为基准（pattern 列没有固定 width，会跳变）')
  assert.match(body, /Math\.max\(MIN_COL_WIDTH/, '必须夹住最小宽度')
  assert.match(body, /removeEventListener\('mousemove'/, '结束必须解绑 mousemove')
})

test('⑥ 卸载必须解绑拖动监听（否则会一直"追着鼠标改宽度"）', () => {
  const at = script.indexOf('onUnmounted(')
  assert.ok(at >= 0, '必须有 onUnmounted')
  assert.match(script.slice(at), /stopResize\?\.\(\)/, 'onUnmounted 必须调用 stopResize')
})

test('⑥ 列宽必须"仅本次会话"：不得持久化到任何地方', () => {
  assert.ok(!/localStorage/.test(script), '列宽不得写 localStorage（用户选择：仅本次会话）')
  assert.ok(!/sessionStorage/.test(script), '列宽不得写 sessionStorage')
  assert.ok(!/TcpSend\([^)]*colWidth/i.test(script), '列宽不得同步到控制器')
})

// ───────────────────── 工具函数行为（scanFilterI18n） ─────────────────────

test('工具：基准语言取默认列，其它语言优先取翻译，缺失回落', () => {
  const i18n = parseFilterRuleI18n('{"name":{"en":"Delete user"}}')
  assert.equal(localizedFilterRuleName(i18n, '删除用户', 'pattern', 'cn'), '删除用户', '基准语言读 Name')
  assert.equal(localizedFilterRuleName(i18n, '删除用户', 'pattern', 'en'), 'Delete user', '英文读翻译')
  assert.equal(localizedFilterRuleName(i18n, '删除用户', 'pattern', 'ja'), '删除用户', '未翻译回落 Name')
  assert.equal(localizedFilterRuleName(i18n, '', 'url-delete', 'cn'), 'url-delete', '无 Name 时回落 builtinName')
})

test('工具：序列化丢空白值、全空返回空串；解析坏 JSON 回落空对象', () => {
  assert.equal(serializeFilterRuleI18n({ name: { en: '  ' } }), '')
  assert.equal(serializeFilterRuleI18n({}), '')
  assert.equal(serializeFilterRuleI18n({ name: { en: 'x' } }), '{"name":{"en":"x"}}')
  assert.deepEqual(parseFilterRuleI18n('{oops'), {})
  assert.deepEqual(parseFilterRuleI18n(''), {})
})

test('工具：名称块懒创建后可原地改（编辑器直接改 map）', () => {
  const m = parseFilterRuleI18n('')
  const block = filterRuleNameBlock(m, SF_NAME_FIELD)
  block.en = 'Delete user'
  assert.equal(m[SF_NAME_FIELD]?.en, 'Delete user')
  assert.equal(serializeFilterRuleI18n(m), '{"name":{"en":"Delete user"}}')
})
