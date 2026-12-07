/**
 * tests/smartPasteWiring.test.ts —— 「智能粘贴」两个面板的接线与实现对齐护栏（2026-10-17）
 *
 * 由来（真实缺陷）：匹配规则面板的勾选框与气球提示都在（3.672 补的），但模板里**没有任何 @paste
 * 绑定**、处理器也没人调用 —— 勾了之后粘贴走浏览器原生粘贴（整段塞进当前字段），开关形同虚设。
 * 这类"接线缺失"不报错、不写日志，只能靠源码级护栏拦。
 *
 * 本轮口径（用户要求）：匹配规则面板的智能粘贴**实现方式与请求包面板的 onPasteTrigger 对齐** ——
 * 同名、同签名、同守卫、同分发循环；两边只有"往哪个数组分发"不同。故这里做**双向对齐断言**：
 * 任何一侧改了语义（漏掉空行过滤、忘记拦截原生粘贴、换掉函数名），本文件立即失败。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(GUI_ROOT + rel, 'utf8')

const REQ = 'src/components/subcomponent/VulnList/VulnRequestConfig.vue'
const MATCH = 'src/components/subcomponent/VulnList/VulnMatchConfig.vue'
const COND = 'src/components/subcomponent/VulnList/CondEditor.vue'

const reqSrc = read(REQ)
const matchSrc = read(MATCH)

/** 两个面板必须逐字共有的语义片段（对齐断言的核心） */
const SHARED_TOKENS: Array<[string, string]> = [
  ['启用开关守卫', 'if (!enableSmartPaste.value) return'],
  ['剪贴板对象判空', 'const clipboard = event.clipboardData'],
  ['剪贴板缺失即返回', 'if (!clipboard) return'],
  ['取纯文本', "clipboard.getData('text')"],
  ['按行切分（兼容 \\r\\n / \\n）', 'text.split(/\\r?\\n/)'],
  ['丢弃空行', "filter((l: string) => l.trim() !== '')"],
  ['单行走原生粘贴', 'if (lines.length <= 1) return'],
  ['拦截原生粘贴', 'event.preventDefault()'],
  ['从当前项开始', 'const startIdx = props.currentIndex'],
  ['逐行写入目标字段', 'targetIdx = startIdx + i'],
]

test('两个面板都实现 onPasteTrigger 且语义片段逐字一致（对齐口径）', () => {
  for (const [label, token] of SHARED_TOKENS) {
    assert.ok(reqSrc.includes(token), `请求包面板缺少「${label}」：${token}`)
    assert.ok(matchSrc.includes(token), `匹配规则面板缺少「${label}」：${token}`)
  }
  // 函数名/签名对齐（async 也一致：两边都是 ClipboardEvent + field 字符串）
  assert.ok(reqSrc.includes('async function onPasteTrigger(event: ClipboardEvent, field: string): Promise<void>'),
    '请求包面板应保持 onPasteTrigger 的既有签名')
  assert.ok(matchSrc.includes('async function onPasteTrigger(event: ClipboardEvent, field: string): Promise<void>'),
    '匹配规则面板必须用同名的 onPasteTrigger（与请求包面板对齐）')
  // 旧的无接线实现不得残留
  assert.ok(!matchSrc.includes('handleSmartPaste'),
    '旧处理器 handleSmartPaste 已废弃：改名后必须彻底替换，避免留下"两套实现"')
})

test('两侧的"自动新增 + 写入"分支各自指向自己的数组', () => {
  assert.ok(reqSrc.includes("emit('add-request')") && reqSrc.includes('targetReq[field] = lines[i]'),
    '请求包面板应自动新增请求包并写入该字段')
  assert.ok(matchSrc.includes("emit('add-rule')") && matchSrc.includes('targetRule[field] = lines[i]'),
    '匹配规则面板应自动新增规则并写入该字段（与请求包面板同一分发循环）')
})

test('模板必须真的绑定 @paste（勾选框 + 气球提示 ≠ 接线）', () => {
  // 请求包面板：URL / 协议头 / POST 数据三处
  const reqBindings = reqSrc.split('@paste=').length - 1
  assert.ok(reqBindings >= 3, `请求包面板应有三处 @paste 绑定（实际 ${reqBindings}）`)
  for (const field of ['Url', 'Headers', 'PostData']) {
    assert.ok(reqSrc.includes(`onPasteTrigger(e, '${field}')`), `请求包面板缺少 ${field} 的粘贴绑定`)
  }
  // 匹配规则面板：对比值（CondEditor）
  assert.ok(matchSrc.includes("onPasteTrigger(e, 'Content')"),
    '匹配规则面板的「对比值」必须绑定 @paste → onPasteTrigger(e, \'Content\')')
  assert.ok(/<CondEditor[^>]*@paste=[^>]*>/s.test(matchSrc), '@paste 必须绑在 CondEditor 上')
})

test('CondEditor 未关闭 attrs 透传（否则 @paste 落不到根元素 = 永远不触发）', () => {
  const cond = read(COND)
  assert.ok(!/inheritAttrs\s*:\s*false/.test(cond),
    'CondEditor 一旦设置 inheritAttrs:false，父组件的 @paste 监听器就不会落到根元素，' +
    '匹配规则面板的智能粘贴会再次静默失效（那时需要在组件内 emit(\'paste\')）')
})

test('开关文案与真实行为一致（语言包键 + 两处引用）', () => {
  for (const lang of ['cn', 'en']) {
    const doc = JSON.parse(read(`GuiConfig/language/${lang}.json`))
    const hint = doc?.common?.smartPasteHint
    assert.equal(typeof hint, 'string', `${lang} 包缺 common.smartPasteHint`)
    // 文案承诺"按行自动分配给后续的请求包 / 匹配规则" ⇒ 两个面板都必须接线（本文件其余断言保证）
    assert.ok(doc?.common?.smartPaste, `${lang} 包缺 common.smartPaste`)
  }
  assert.ok(reqSrc.includes("$t('common.smartPasteHint')") && matchSrc.includes("$t('common.smartPasteHint')"),
    '两个面板都要显示同一条提示（用户据此判断开关语义）')
})
