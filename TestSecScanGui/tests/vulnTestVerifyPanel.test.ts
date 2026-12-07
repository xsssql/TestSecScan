/**
 * 「POC 模版列表 > 测试验证」面板增强 护栏（2026-10-10）
 *
 * 用户原话（三件事）：
 *   ① 「在 测试验证 这个 tab 的后方应该有一个明显的样式 显示当前正在验证的漏洞名称
 *      [漏洞 vuln 唯一标识]，根据验证类型里面选择的模版实时更新」；
 *   ② 「请求包、返回包 下面的数据包显示应该用高亮数据包显示框，类似数据包重放模块里面的那种高亮效果」；
 *   ③ 「在 Hex 后面增加一个载入示例按钮（每点击一次支持自动显示 POST 类型的表单提交、json、
 *      上传数据包、xml 数据包轮询切换）」。
 *
 * 为什么值得单测：
 *   · ③ 的"每点一次换一种、点满一圈回到第一个"是**行为**，示例文本又是给用户抄格式用的
 *     （`Content-Length` 对不上等于没有示例）—— 与爆破列表同源，抽成纯函数才钉得住；
 *   · ① 的"实时"依赖两个**不同来源**（漏洞名称/标识来自父级 VulnConf，类型来自本地下拉），
 *     少接一头就退化成"写死的标题"，只能靠源码断言；
 *   · ② 曾因 `<style scoped>{@import …}` 的 scoped 转换不生效而**静默失去高亮**
 *     （表现就是"没有重放模块那种高亮"）—— 必须把"用 `<style src>` 引入"这条钉住。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/vulnTestVerifyPanel.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { VULN_TEST_SAMPLES, nextVulnTestSample } from '../src/components/js/utils/vulnTest/vulnTestSamples.ts'
import { BRUTE_SAMPLES, utf8ByteLength } from '../src/components/js/utils/bruteForce/bruteSamples.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const PANEL = read('../src/components/subcomponent/VulnList/VulnTestConfig.vue')
const PANEL_CSS = read('../src/components/css/VulnList/VulnTestConfig.css')
const HLIGHT_CSS = read('../src/components/css/HlightHttpEditor.css')
const PACKET_EDITOR = read('../src/components/common/PacketEditor.vue')
const VULN_LIST = read('../src/components/VulnList.vue')
const CN = JSON.parse(read('../GuiConfig/language/cn.json'))
const EN = JSON.parse(read('../GuiConfig/language/en.json'))

/** 剥 HTML 注释（护栏不应被"解释为什么不能这么写"的注释误伤；等长空白替换保行号） */
const stripHtmlComments = (src: string): string =>
  src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))

/** 取两个**成对/自闭合**锚点之间的片段（不用字符窗口去"够"结构，避免越过目标命中下一个） */
function slice(src: string, fromAnchor: string, toAnchor: string): string {
  const i = src.indexOf(fromAnchor)
  assert.ok(i >= 0, `找不到锚点: ${fromAnchor}`)
  const j = src.indexOf(toAnchor, i + fromAnchor.length)
  assert.ok(j > i, `找不到结束锚点: ${toAnchor}`)
  return src.slice(i, j)
}

/** 报文里声明的 Content-Length（找不到即断言失败 —— 有体的示例必须带） */
function declaredLength(packet: string): number {
  const m = /^Content-Length:[ \t]*([0-9]+)[ \t]*\r?$/m.exec(packet)
  assert.ok(m, '示例应声明 Content-Length：' + JSON.stringify(packet.slice(0, 80)))
  return Number((m as RegExpExecArray)[1])
}

/** **原始（CRLF）**消息体：长度校验必须用原始字节（不能走会 LF 归一化的取体函数） */
function rawBodyOf(packet: string): string {
  const at = packet.indexOf('\r\n\r\n')
  return at < 0 ? '' : packet.slice(at + 4)
}

// ───────────────────────── ③ 载入示例：清单与轮询行为 ─────────────────────────

test('示例清单：只含 POST 类，顺序 = 点击顺序（表单 / JSON / 上传 / XML）', () => {
  assert.deepEqual(
    VULN_TEST_SAMPLES.map((s) => s.id),
    ['form', 'json', 'multipart', 'xml'],
    '顺序即"每点一次"的顺序，变了要同步这条断言',
  )
  for (const s of VULN_TEST_SAMPLES) {
    assert.ok(s.text.startsWith('POST '), `${s.id} 不是 POST 报文（用户明确只要 POST 轮询）`)
  }
  // GET 查询串那条必须被排除（它不是 POST）
  assert.ok(!VULN_TEST_SAMPLES.some((s) => s.id === 'query'), 'GET 查询串不应进入 POST 轮询')
  // 复用而非复制：子集必须是母集的对象引用（同一处定义、不漂移）
  for (const s of VULN_TEST_SAMPLES) {
    assert.ok(BRUTE_SAMPLES.includes(s), `${s.id} 应是 bruteSamples.ts 里的同一对象（复用而非复制）`)
  }
  assert.equal(BRUTE_SAMPLES.length - VULN_TEST_SAMPLES.length, 1, '母集应恰好比 POST 子集多 1 条（GET 查询串）')
})

test('nextVulnTestSample：每点一次换一种，点满一圈回到第一个（无限循环）', () => {
  const n = VULN_TEST_SAMPLES.length
  let idx = 0
  const seen: string[] = []
  for (let i = 0; i < n; i++) {
    const picked = nextVulnTestSample(idx)
    seen.push(picked.id)
    idx = picked.index
  }
  assert.deepEqual(seen, VULN_TEST_SAMPLES.map((s) => s.id), '一圈应恰好按顺序走完所有示例')
  const back = nextVulnTestSample(idx)
  assert.equal(back.id, VULN_TEST_SAMPLES[0].id, '点满一圈应回到第一个')
  assert.equal(back.text, VULN_TEST_SAMPLES[0].text)
})

test('nextVulnTestSample：连续 3 圈内相邻两次都不重复', () => {
  const n = VULN_TEST_SAMPLES.length
  let cur = 0
  let prev = ''
  for (let i = 0; i < n * 3; i++) {
    const picked = nextVulnTestSample(cur)
    assert.notEqual(picked.id, prev, `第 ${i} 次点击换出来的示例与上一次相同`)
    prev = picked.id
    cur = picked.index
  }
})

test('nextVulnTestSample：越界/非法下标自动取模（负数、超界、小数都不会崩）', () => {
  const n = VULN_TEST_SAMPLES.length
  assert.equal(nextVulnTestSample(-1).id, VULN_TEST_SAMPLES[n - 1].id)
  assert.equal(nextVulnTestSample(n).id, VULN_TEST_SAMPLES[0].id)
  assert.equal(nextVulnTestSample(n * 3 + 2).id, VULN_TEST_SAMPLES[2].id)
  assert.equal(nextVulnTestSample(3.9).id, VULN_TEST_SAMPLES[3].id)
})

test('示例的 Content-Length 与体 UTF-8 字节数一致（用户照抄不能直接失败）', () => {
  for (const s of VULN_TEST_SAMPLES) {
    const body = rawBodyOf(s.text)
    assert.ok(body, `${s.id} 应有消息体（本轮四类全是 POST 带体）`)
    assert.equal(declaredLength(s.text), utf8ByteLength(body),
      `${s.id} 的 Content-Length 与正确字节数不一致`)
  }
})

// ───────────────────────── ③ 接线（源码断言） ─────────────────────────

test('接线：样例只在 vulnTestSamples.ts 一处定义，面板不内联样例文本', () => {
  assert.match(PANEL, /import \{ nextVulnTestSample \} from '@\/components\/js\/utils\/vulnTest\/vulnTestSamples\.ts'/,
    '面板必须复用 vulnTestSamples.ts（示例的唯一事实源）')
  const script = slice(PANEL, '<script setup', '</script>')
  assert.ok(!/username=/.test(script), '脚本里不得内联样例文本')
  // 注意：不能用 `HTTP/1.1` 做判据 —— 面板里 buildRawRequestFromConfig 会**合法地**拼 "HTTP/1.1"；
  // 样例的特征是 Host 用 example.com（拼报文时用的是模板里的 Host 头）
  assert.ok(!/Host:\s*example\.com/.test(script), '脚本里不得内联样例文本（应全部出自 vulnTestSamples.ts）')
})

test('接线：游标在 setup 作用域、每次点击写回下一个下标（否则永远停在第一种）', () => {
  assert.match(PANEL, /let\s+sampleIdx\s*=\s*0/,
    '游标必须是 setup 作用域的 let（v-show 常驻挂载，不随页签切换重置）')
  assert.ok(PANEL.indexOf('let sampleIdx = 0') < PANEL.indexOf('function loadSample'),
    'sampleIdx 必须先于 loadSample 声明（声明在函数内 = 每次都从 0 开始）')
  const fn = slice(PANEL, 'function loadSample', '\n}')
  assert.match(fn, /nextVulnTestSample\(sampleIdx\)/, 'loadSample 必须从当前游标取样例')
  assert.match(fn, /sampleIdx\s*=\s*picked\.index/, 'loadSample 必须消费并写回下一个下标')
  // ⚠️ 只改编辑器会丢数据：useHttpEditor.setValue 的 change origin 是 'setValue'，会被 onBytesChange 跳过
  assert.match(fn, /TestConfig\.RequestData\s*=\s*picked\.text/, 'loadSample 必须写回 TestConfig.RequestData')
  assert.match(fn, /applyReqText\(picked\.text\)/, 'loadSample 必须写回请求编辑器')
})

test('③ 载入示例按钮：紧邻 Hex 右侧（请求侧），带"每点一次换一种"的 title', () => {
  // 单 Tab 模式：请求分支内，Hex 在前、载入示例在后
  const reqBranch = slice(PANEL, '<template v-if="activeTab === \'request\'">', '</template>')
  const hexAt = reqBranch.indexOf('toggleReqHex')
  const sampleAt = reqBranch.indexOf('@click="loadSample"')
  assert.ok(hexAt >= 0, '单 Tab 请求分支应有 Hex 按钮')
  assert.ok(sampleAt > hexAt, '载入示例必须排在 Hex **之后**（用户要求"在 Hex 后面增加"）')
  // 分屏模式：请求侧 Hex 之后同样要有
  const splitBranch = slice(PANEL, '<template v-else>', '</template>')
  assert.ok(splitBranch.indexOf('@click="loadSample"') > splitBranch.indexOf('toggleReqHex'),
    '分屏模式的请求侧也要有载入示例（且在请求 Hex 之后）')
  // 按钮文案与提示必须走语言键（不得内联中文）
  const btn = PANEL.match(/<button[^>]*@click="loadSample"[\s\S]*?<\/button>/g) || []
  assert.ok(btn.length >= 1, '应存在绑定 loadSample 的按钮')
  for (const b of btn) {
    assert.match(b, /:title="\$t\('VulnTest\.Action\.LoadSampleTip'\)"/, '按钮 title 应说明"每点一次换一种"')
    assert.match(b, /\{\{ \$t\('VulnTest\.Action\.LoadSample'\) \}\}/, '按钮文案必须走语言键')
  }
})

// ───────────────────────── ① 正在验证徽标（实时） ─────────────────────────

test('① 徽标位于面板头部（紧邻「测试验证」标题），显示名称 + [VulnIde] + 类型', () => {
  const header = slice(PANEL, '<div class="vuln-list-group-header">', '<div class="vuln-list-test-toolbar"')
  assert.match(header, /\$t\('VulnList\.Tab\.TestVerify'\)/, '头部应仍是「测试验证」标题')
  assert.ok(header.includes('vtc-verifying'), '徽标应在头部内（"测试验证"标题后方）')
  assert.match(header, /vtc-verifying-name/, '徽标应显示漏洞名称')
  assert.match(header, /vtc-verifying-ide/, '徽标应显示漏洞唯一标识')
  assert.match(header, /\{\{\s*verifyingVulnIde\b/, '唯一标识须直出到模板（外层 [ ] 由模板给出）')
  assert.match(header, /vtc-verifying-type/, '徽标应显示当前验证模板类型')
  assert.match(header, /\{\{\s*verifyTypeLabel\s*\}\}/, '类型胶囊应绑定 verifyTypeLabel')
})

test('① 徽标全局只有一处（避免复制到所有面板后"看起来也对"）', () => {
  const hits = PANEL.match(/class="vtc-verifying"/g) || []
  assert.equal(hits.length, 1, '徽标应恰好出现一次')
  assert.ok(!VULN_LIST.includes('vtc-verifying'),
    '徽标不属于主导航页签（7 个页签本就窄窗溢出，放长文本会撑破）')
})

test('① 名称/标识取自父级 VulnConf，类型取自本地下拉 ⇒ 两个来源都接上才算"实时"', () => {
  assert.match(PANEL, /const verifyingVulnName = computed[\s\S]{0,200}?props\.VulnConf\?\.Name/,
    '名称必须来自当前选中漏洞（父级 VulnConf.Name）')
  assert.match(PANEL, /const verifyingVulnIde = computed[\s\S]{0,200}?props\.VulnConf\?\.VulnIde/,
    '唯一标识必须来自父级 VulnConf.VulnIde')
  const typeFn = slice(PANEL, 'const verifyTypeLabel = computed', '\n})')
  // ⚠️ 必须断言"比较的**左值**是 vulnType" —— 只断言 /vulnType\.value/ 太松：
  //    把第一处比较改成常量后，第二处（wasm 分支）仍含该标识符 ⇒ 注入后照样全绿（实测踩过）。
  assert.match(typeFn, /vulnType\.value\s*===\s*'go'/, 'go 分支必须比较 vulnType（否则切换下拉不刷新）')
  assert.match(typeFn, /vulnType\.value\s*===\s*'wasm'/, 'wasm 分支必须比较 vulnType')
  // 三种类型 → 三个模板标签键，字面量序列必须与下拉 option 的取值核对
  assert.match(typeFn, /'go'\s*\?\s*'Go'/, 'go → Go 模板标签')
  assert.match(typeFn, /'wasm'\s*\?\s*'Wasm'/, 'wasm → Wasm 模板标签')
  assert.match(typeFn, /:\s*'Yaml'/, '其余（yaml/空）→ Yaml 模板标签')
  assert.match(typeFn, /t\('VulnTest\.Template\.'\s*\+\s*kind\)/, '类型胶囊必须查模板标签键')
})

// ───────────────────────── ② 高亮数据包显示框 ─────────────────────────

test('② 高亮样式必须由通用 PacketEditor 用 <style src="…" scoped> 引入', () => {
  // 2026-10-21：测试验证改用通用 PacketEditor，高亮样式表随组件走；
  // 仍然必须是 <style src> + scoped（@import 不参与 scoped 转换 ⇒ 静默失去高亮）。
  const noComment = stripHtmlComments(PACKET_EDITOR)
  assert.match(noComment, /<style src="@\/components\/css\/HlightHttpEditor\.css" scoped><\/style>/,
    'PacketEditor 必须用 <style src> + scoped 引入高亮样式（与「数据包重放」同款写法）')
  assert.ok(!/@import\s+["'][^"']*HlightHttpEditor\.css/.test(noComment),
    '高亮样式不得用 @import 引入（scoped 转换不生效，高亮会整体失效）')
  assert.match(PANEL, /<PacketEditor/, '测试验证必须复用通用 PacketEditor，而不是自己维护样式')
})

test('② 高亮类名与「数据包重放」同一份样式表（方法红胶囊 / JSON 键值 / 表单参数）', () => {
  for (const cls of ['http-method-highlight', 'json-key-highlight', 'json-value-highlight', 'post-param-highlight']) {
    assert.ok(HLIGHT_CSS.includes(`:deep(.${cls})`), `HlightHttpEditor.css 应提供 .${cls}（重放/爆破共用同一份）`)
  }
  // 报文区必须是 useHttpEditor（CodeMirror 只读/可编辑），而不是手写 v-html 着色
  assert.match(PACKET_EDITOR, /useHttpEditor\(/, 'PacketEditor 必须用 useHttpEditor（与重放同款 CodeMirror 高亮）')
  assert.doesNotMatch(PANEL, /useHttpEditor\(/, '测试验证不得绕过组件自行创建编辑器')
})

// ───────────────────────── 语言包键 ─────────────────────────

/** 取嵌套值（点分路径）；不存在返回 undefined */
function dig(pack: Record<string, any>, key: string): unknown {
  return key.split('.').reduce<any>((o, k) => (o == null ? undefined : o[k]), pack)
}

test('新增语言键在 cn / en 两包齐全，且英文包不残留中文', () => {
  const keys = [
    'VulnTest.Label.Verifying',
    'VulnTest.Label.UnnamedVuln',
    'VulnTest.Label.NoIde',
    'VulnTest.Empty.NoVulnSelected',
    'VulnTest.Action.LoadSample',
    'VulnTest.Action.LoadSampleTip',
  ]
  for (const k of keys) {
    const cn = dig(CN, k)
    const en = dig(EN, k)
    assert.equal(typeof cn, 'string', `cn 缺键 ${k}`)
    assert.equal(typeof en, 'string', `en 缺键 ${k}`)
    assert.ok(String(cn).length > 0, `cn 键 ${k} 为空`)
    assert.ok(String(en).length > 0, `en 键 ${k} 为空`)
    assert.ok(!/[\u4e00-\u9fff]/.test(String(en)), `en 键 ${k} 残留中文: ${en}`)
  }
  // 类型胶囊依赖的模板标签键必须在（动态拼接，i18n-gen 扫不到）
  for (const k of ['VulnTest.Template.Yaml', 'VulnTest.Template.Go', 'VulnTest.Template.Wasm']) {
    assert.equal(typeof dig(CN, k), 'string', `cn 缺键 ${k}`)
    assert.equal(typeof dig(EN, k), 'string', `en 缺键 ${k}`)
  }
})

test('语言包与值不得触发 vue-i18n 编译错误（无未转义的 @ | { }）', () => {
  for (const k of ['VulnTest.Action.LoadSampleTip', 'VulnTest.Label.Verifying', 'VulnTest.Empty.NoVulnSelected']) {
    for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
      const v = String(dig(pack as any, k) ?? '')
      assert.ok(!/[|{}]/.test(v), `${name} 的 ${k} 含 | 或 {} 未转义: ${v}`)
    }
  }
})

test('徽标容器不含无限动画（常驻元素跑帧，见 CLAUDE.md 3.550/3.566）', () => {
  const block = slice(PANEL_CSS, '.vtc-verifying {', '.vtc-verifying.is-empty {')
  assert.ok(!/animation\s*:/.test(block), '徽标不得使用动画（常驻元素 + 无限动画会一直占 CPU）')
  const badgeCss = PANEL_CSS.slice(PANEL_CSS.indexOf('.vtc-verifying'), PANEL_CSS.indexOf('.vtc-verifying') + 1600)
  assert.ok(!/@keyframes/.test(badgeCss), '徽标样式区不应新增 @keyframes')
})
