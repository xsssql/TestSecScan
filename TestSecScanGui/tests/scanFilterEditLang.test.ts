/**
 * 「全局扫描过滤规则」编辑器：字段值按**编辑语言**渲染（2026-10-11）
 *
 * ## 为什么要单独钉一套护栏
 * 用户实测报告：软件语言是**中文**时，在编辑器里把"语言"切成 English，「规则名称/分类/
 * 匹配内容/命中动作」**仍然是中文**；而同一份数据在规则列表里（跟随软件语言）却能显示英文
 * —— 两处口径自相矛盾。
 *
 * 根因：这些"字段值"原先**全部**走 `t()`（＝软件语言），编辑器根本不知道"编辑语言"这回事。
 * 修法是引入第二套取值口径 `tl()`（→ `utils/i18nText.ttIn(key, locale)` → vue-i18n
 * `t(key, {}, { locale })`）：**界面文案走 `t()`（软件语言），字段值走 `tl()`（编辑语言）**。
 *
 * 本文件钉住四类**坏了也全绿**的形态：
 *   ① 四个下拉（分类/匹配目标/匹配方式/命中动作）的**选项文案**必须走 `tl()`；走回 `$t()`
 *      就会"切了编辑语言没反应"，而且**构建、类型检查都不会报错**；
 *   ② 规则**列表**那四个映射函数必须仍走 `t()`（列表跟随软件语言是用户认可的行为），
 *      被顺手改成 `tl()` 会让整张表跟着编辑语言漂移；
 *   ③ 名称占位符必须按编辑语言取**内置名**（原先回落中文名 —— 这正是用户看到"还是中文"的地方）；
 *      打开编辑器时的基准名必须显式按**基准语言**取值（否则软件语言是英文时会取到英文名）；
 *   ④ 按语言取词的**注入链路**必须完整：`ttIn` 未注入会静默回落当前语言（＝切了没反应、不报错），
 *      且 vue-i18n 10 有个实测坑：`t(key, { locale })` 会被当成**具名插值**（必须 `t(key, {}, { locale })`）。
 *
 * ⚠️ 断言前**必须剥注释**：上述解释性注释本身就写着这些关键字，不剥会被注释满足 ⇒ 假绿。
 *
 * 跑法：
 *   cd TestSecScanGui && node --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/scanFilterEditLang.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

// 必须 import 本 helper：它在模块求值时注入 cn / 按语言取词两套翻译器（ttIn 未注入会回落 tt）
import { cnOf, enOf, hasCJK, useLocaleTranslator } from './helpers/i18nTest.ts'
import { ttIn } from '../src/components/js/utils/i18nText.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/ScanFilterRules.vue')
const cnRaw = read('../GuiConfig/language/cn.json')
const enRaw = read('../GuiConfig/language/en.json')
const i18nTextTs = read('../src/components/js/utils/i18nText.ts')
const i18nIndexTs = read('../src/i18n/index.ts')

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

/** 从源码里按括号配平取出以 anchor 起始的函数体（禁止用字符窗口表达"在结构里"） */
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

/** 按 DOM 结构边界取出某个下拉的整段模板（不用字符窗口） */
function extractSelect(src: string, vModel: string): string {
  const at = src.indexOf(`v-model="editorForm.${vModel}"`)
  assert.ok(at >= 0, `模板里应有 v-model="editorForm.${vModel}"`)
  const open = src.lastIndexOf('<select', at)
  const close = src.indexOf('</select>', at)
  assert.ok(open >= 0 && close > at, `v-model="editorForm.${vModel}" 必须位于 <select>…</select> 内`)
  return src.slice(open, close)
}

/** 取 anchor 到 end 之间的源码（两端都是唯一的结构性边界，不是任意字符窗口） */
function extractBetween(src: string, start: string, end: string): string {
  const a = src.indexOf(start)
  assert.ok(a >= 0, `源码中应存在 ${start}`)
  const b = src.indexOf(end, a + start.length)
  assert.ok(b > a, `源码中应存在 ${end}`)
  return src.slice(a, b)
}

/** 取语言包里点分路径的值 */
function langGet(json: string, path: string): unknown {
  return path.split('.').reduce<any>((acc, k) => (acc == null ? acc : acc[k]), JSON.parse(json))
}

const vue = stripJsComments(stripHtmlComments(vueRaw))
const scriptStart = vue.indexOf('<script')
const script = vue.slice(scriptStart < 0 ? 0 : scriptStart)
const tpl = vue.slice(0, scriptStart < 0 ? vue.length : scriptStart)

/** 四个下拉 → 它们的语言键（选项值 = 枚举码，展示文案 = 语言包） */
const SELECT_KEYS: Array<{ model: string; prefix: string; keys: string[] }> = [
  {
    model: 'Category', prefix: 'ScanFilter.Category.',
    keys: ['Create', 'Delete', 'Clear', 'Modify', 'Recycle', 'Upload', 'SQL', 'Write', 'Custom'],
  },
  {
    model: 'Target', prefix: 'ScanFilter.Target.',
    keys: ['Url', 'Body', 'Header', 'Method', 'Response', 'ResponseHeader', 'Any'],
  },
  {
    model: 'MatchType', prefix: 'ScanFilter.Match.',
    keys: ['Contains', 'Regex', 'Prefix', 'Suffix', 'Equals', 'Multipart', 'Link'],
  },
  { model: 'Action', prefix: 'ScanFilter.Action.', keys: ['Skip', 'Log'] },
]

// ───────────── ① 编辑器：四个下拉的选项文案走 tl()（编辑语言）─────────────

for (const s of SELECT_KEYS) {
  test(`① 编辑器「${s.model}」下拉的每个选项文案必须按编辑语言渲染（tl，非 $t）`, () => {
    const seg = extractSelect(tpl, s.model)
    for (const k of s.keys) {
      assert.ok(seg.includes(`tl('${s.prefix}${k}')`),
        `${s.prefix}${k} 必须走 tl()（字段值跟随编辑语言）`)
    }
    assert.ok(!seg.includes(`$t('${s.prefix}`),
      `${s.model} 下拉不得再用 $t()（那是软件语言：切了编辑语言会"没反应"，且构建不报错）`)
  })
}

// ───────────── ② 列表：四个映射函数必须仍走 t()（软件语言）─────────────

const LIST_MAPS: Array<{ fn: string; prefix: string }> = [
  { fn: 'categoryText', prefix: 'ScanFilter.Category.' },
  { fn: 'targetText', prefix: 'ScanFilter.Target.' },
  { fn: 'matchTypeText', prefix: 'ScanFilter.Match.' },
  { fn: 'actionText', prefix: 'ScanFilter.Action.' },
]

for (const m of LIST_MAPS) {
  test(`② 规则列表的 ${m.fn}() 必须跟随软件语言（t，不得被改成 tl）`, () => {
    const body = extractFn(script, `function ${m.fn}(v: string)`)
    assert.ok(body.includes(`t('${m.prefix}`), `${m.fn} 必须用 t() 取列表文案`)
    assert.ok(!body.includes('tl('),
      `${m.fn} 属于规则列表（用户认可"跟随软件语言"），不得改成 tl()（会跟着编辑语言漂移）`)
  })
}

// ───────────── ③ tl() 自身的口径 ─────────────

test('③ tl() 必须把"编辑语言"交给 ttIn，且与软件语言一致时回落 t()', () => {
  const body = extractFn(script, 'function tl(key: string, lang?: string)')
  assert.match(body, /ttIn\(key, code\)/, 'tl 必须按"编辑语言"取词（ttIn）')
  assert.match(body, /String\(lang \|\| editLang\.value \|\| SF_BASE_LANG\)/,
    '语言必须按"显式传入 → 当前编辑语言 → 基准语言"取值')
  assert.match(body, /code === String\(locale\.value \|\| ''\)\)\s*return t\(key\)/,
    '与软件语言一致时必须直接走 t()（语义与改动前完全一致）')
})

test('③ 编辑器的字段标签/按钮属于界面文案，必须仍走 $t()（不得跟随编辑语言）', () => {
  for (const k of ['Name', 'Category', 'Target', 'MatchType', 'Pattern', 'Action', 'Enabled', 'Remark']) {
    assert.ok(tpl.includes(`$t('ScanFilter.Editor.Field.${k}')`), `字段标签 ${k} 必须走 $t()（软件语言）`)
  }
  assert.ok(tpl.includes("$t('common.confirm')") && tpl.includes("$t('common.cancel')"),
    '确定/取消按钮必须走 $t()（软件语言）')
})

// ───────────── ④ 名称：占位符按编辑语言、基准名按基准语言 ─────────────

test('④ 非基准语言的名称占位符必须按编辑语言取内置名（不得再"中文优先"回落）', () => {
  const body = extractFn(script, 'const namePlaceholder = computed<string>(')
  assert.ok(body.includes('builtinNameIn(editLang.value)'),
    '占位符必须按编辑语言取内置名（用户切 English 就该看到英文名）')
  assert.ok(!/editorForm\.value\.Name \|\|\s*editorNameDefault\.value \|\|/.test(body),
    '不得再回落 editorForm.Name/editorNameDefault（那正是用户反馈的"还是中文"）')
  assert.ok(body.includes("t('ScanFilter.Editor.Ph.Name')"), '真无内置名时仍需回落输入提示占位符')
})

test('④ 打开编辑器时的基准名必须显式按基准语言取值', () => {
  const body = extractFn(script, 'function openEditEditor(')
  assert.match(body, /tl\(rule\.NameKey, SF_BASE_LANG\)/, '必须按基准语言取内置名')
  assert.ok(!/rule\.NameKey \? t\(rule\.NameKey\)/.test(body),
    '不得用 t()（软件语言）取基准语言名：软件语言是英文时会把英文名当成基准名')
})

test('④ builtinNameIn 必须用编辑器当前表单的 NameKey（换了规则不能取到上一条的内置名）', () => {
  const body = extractFn(script, 'function builtinNameIn(lang: string)')
  assert.match(body, /editorForm\.value\.NameKey/, '必须读当前表单的 NameKey')
  assert.match(body, /return k \? tl\(k, lang\) : ''/, '自定义规则无内置名必须返回空串（不得瞎编）')
})

// ───────────── ⑤ 按语言取词的注入链路 ─────────────

test('⑤ i18nText 必须导出按语言取词的能力，且未注入时回落 tt()（不得显示裸键）', () => {
  assert.match(i18nTextTs, /export function setLocaleTranslator\(/, '必须导出 setLocaleTranslator')
  assert.match(i18nTextTs, /export function ttIn\(key: string, locale: string/, '必须导出 ttIn')
  const body = extractFn(i18nTextTs, 'export function ttIn(key: string, locale: string')
  assert.match(body, /return tt\(key, named\)/, '未注入/取空时必须回落 tt()')
})

test('⑤ 渲染层入口必须注入按语言取词的翻译器，且避开 vue-i18n 具名插值坑', () => {
  assert.match(i18nIndexTs, /setLocaleTranslator\(/, '不注入 ⇒ ttIn 静默回落当前语言（切了编辑语言没反应）')
  assert.match(i18nIndexTs, /setTranslator, setLocaleTranslator|setLocaleTranslator, setTranslator/,
    '注入函数必须从 utils/i18nText 导入')
  // ★ 实测：vue-i18n 10 里 t(key, { locale }) 会被当成具名插值（取到当前语言的文案）
  assert.match(i18nIndexTs, /\.t\(key, named \|\| \{\}, \{ locale:/,
    '必须 t(key, {}, { locale })：第二参显式空具名对象，否则按语言取词不生效')
})

test('⑤ 静态体检脚本必须认得 tl() 形态（不认 ⇒ tl 的键写错也不会被拦住，运行期显示裸键）', () => {
  const gen = read('../scripts/i18n-gen.mjs')
  // ★ 必须锚在**静态键**那一支（`(?:t|tl)\(\s*['"]` —— 后接引号才是字面量键）。
  //   只断言 `(?:t|tl)` 会被**动态**计数那一支满足 ⇒ 静态抽取支被改回去也照样绿（反向注入实测）。
  assert.ok(gen.includes("(?:t|tl)\\(\\s*['\"]"),
    'scripts/i18n-gen.mjs 的**静态键**抽取正则必须覆盖 tl( 形态（否则 tl 的键既不被检查也不计入引用）')
})

test('⑤ 必须预载各编辑语言词表（第 3 种语言不预载会静默回落中文）', () => {
  const body = extractFn(script, 'async function loadEditLanguages(')
  assert.match(body, /preloadEditLanguagePacks\(list\)/, '加载清单后必须预载词表')
  // 注意：不能用 extractFn 取它 —— 参数里的 `Array<{ code: string }>` 会让"第一个 { 即函数体"失效
  const pre = extractBetween(script, 'async function preloadEditLanguagePacks(', 'watch(locale,')
  assert.match(pre, /window\.api\?\.i18nLoad\?\.\(code\)/, '预载必须经主进程读语言文件')
  assert.match(pre, /mergeLocaleMessage\(code,/, '预载必须并入运行时 i18n')
  assert.match(pre, /catch/, '读不到必须吞掉（挂载期抛错会让整个面板不渲染）')
})

// ───────────── ⑥ 语言包：四个枚举 + 内置名中英齐全 ─────────────

test('⑥ 语言包：四个枚举的每个键中英都有，且英文值不含中文', () => {
  for (const s of SELECT_KEYS) {
    for (const k of s.keys) {
      const path = `${s.prefix}${k}`
      const cn = langGet(cnRaw, path)
      const en = langGet(enRaw, path)
      assert.equal(typeof cn, 'string', `cn 缺 ${path}`)
      assert.equal(typeof en, 'string', `en 缺 ${path}`)
      assert.ok(String(cn).trim() !== '', `cn 的 ${path} 不得为空`)
      assert.ok(String(en).trim() !== '', `en 的 ${path} 不得为空`)
      // 唯一硬不变量：英文模式不得显示中文（`ScanFilter.Target.Url` 中英同为 "URL" 是正常特例，
      // 故**不**断言 en 与 cn 必须不同，也不断言 cn 一定含中文）
      assert.ok(!hasCJK(String(en)), `${path} 的英文值不得含中文：${String(en)}`)
    }
  }
})

test('⑥ 语言包：内置规则名（Builtin 30 条）中英齐全且英文不含中文', () => {
  const cnB = langGet(cnRaw, 'ScanFilter.Builtin')
  const enB = langGet(enRaw, 'ScanFilter.Builtin')
  assert.equal(typeof cnB, 'object')
  const keys = Object.keys(cnB as Record<string, string>)
  assert.ok(keys.length >= 30, `内置名应有 30 条，实为 ${keys.length}`)
  for (const k of keys) {
    const en = (enB as Record<string, string>)[k]
    assert.equal(typeof en, 'string', `en 缺 ScanFilter.Builtin.${k}`)
    assert.ok(!hasCJK(en), `ScanFilter.Builtin.${k} 英文值不得含中文：${en}`)
  }
})

// ───────────── ⑦ 行为级：ttIn 真的按语言取词 ─────────────

test('⑦ 行为：ttIn 按指定语言取词，未知语言回落基准语言（绝不显示裸键）', () => {
  useLocaleTranslator() // 幂等；显式再注一次，防止本文件被单独跑时助手模块未生效
  assert.equal(ttIn('ScanFilter.Category.Delete', 'cn'), cnOf('ScanFilter.Category.Delete'))
  assert.equal(ttIn('ScanFilter.Category.Delete', 'en'), enOf('ScanFilter.Category.Delete'))
  assert.equal(ttIn('ScanFilter.Category.Delete', 'en'), 'Delete data')
  assert.notEqual(ttIn('ScanFilter.Category.Delete', 'en'), ttIn('ScanFilter.Category.Delete', 'cn'),
    '中英必须是两套文案（否则"切了编辑语言"等于没切）')
  assert.ok(!hasCJK(ttIn('ScanFilter.Builtin.CreateUrlCn', 'en')), '英文下内置规则名不得含中文')
  assert.equal(ttIn('ScanFilter.Category.Delete', 'ja'), cnOf('ScanFilter.Category.Delete'),
    '未支持的语言必须回落基准语言（cn）')
  assert.equal(ttIn('ScanFilter.Category.Delete', ''), cnOf('ScanFilter.Category.Delete'),
    '空语言按当前语言处理')
})
