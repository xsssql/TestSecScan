/**
 * 爆破列表「勾选框 → 开关」统一皮肤 护栏（2026-10-08，用户需求）
 *
 * 用户原话："然后 爆破列表里面的所有勾选框都需要美化，能美化为开关的那种样式最好美化为开关的样式"。
 *
 * 这条护栏解决的是**漏改**：爆破列表有四个页签（数据包 / Payload 设置 / 返回包处理 / 列表）
 * 加一个父模块，勾选框散在十几处 —— 靠肉眼点一遍一定会漏（3.542「两个入口对不上」就是同类）。
 * 因此断言的是三件事：
 *   ① **全覆盖**：每个 `<input type="checkbox">` 要么被开关皮肤接管（跟着 `bf-switch-track`），
 *      要么是**显式隐藏的表单管道**（不面向用户，且只有一处，单独钉住）；
 *   ② **皮肤契约**：几何（34×18 / 28×16 与对应位移）、"1px + opacity:0 而不是 display:none"
 *      （键盘焦点与无障碍）—— 这是改尺寸时最容易改坏的地方；
 *   ③ **没有裸的原生勾选框**，且改造后的死样式已清理。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteSwitch.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

/** 爆破列表的全部界面文件（父模块只做逻辑，勾选控件都在四个页签里） */
const VUE_FILES = [
  '../src/components/BruteForceModule.vue',
  '../src/components/subcomponent/BruteForce/BrutePacketTab.vue',
  '../src/components/subcomponent/BruteForce/BrutePayloadTab.vue',
  '../src/components/subcomponent/BruteForce/BruteResponseTab.vue',
  '../src/components/subcomponent/BruteForce/BruteResultTab.vue',
]

const INPUT_RE = /<input\b[^>]*\btype="checkbox"[^>]*>/g
/** 开关标签（`class="bf-switch"` / `class="bf-switch sm is-readonly"`；不含 `.bf-switch-track`） */
const SWITCH_LABEL_RE = /class="bf-switch(?=[" ])/g
const TRACK_RE = /class="bf-switch-track"/g

const SKIN_CSS = '../src/components/css/BruteForce/BruteSwitch.css'

// ───────────────────────── ① 全覆盖 ─────────────────────────

test('爆破列表里每个勾选框都被开关皮肤接管（没有裸的原生勾选框）', () => {
  const bad: string[] = []
  for (const f of VUE_FILES) {
    const src = read(f)
    for (const m of src.matchAll(INPUT_RE)) {
      const tag = m[0]
      if (/display\s*:\s*none/.test(tag)) continue   // 显式隐藏的表单管道（下一条测试单独钉住）
      const at = m.index as number
      const after = src.slice(at + tag.length, at + tag.length + 220)
      if (!after.includes('bf-switch-track')) bad.push(`${f}: ${tag.slice(0, 80)}`)
    }
  }
  assert.deepEqual(bad, [],
    '这些勾选框没有套开关皮肤（用户要求"所有勾选框都美化成开关"）:\n' + bad.join('\n'))
})

test('唯一允许隐藏的原生勾选框 = HTTP/HTTPS 步骤开关里的表单管道（由 label 点击驱动）', () => {
  const hidden: string[] = []
  for (const f of VUE_FILES) {
    for (const m of read(f).matchAll(INPUT_RE)) {
      if (/display\s*:\s*none/.test(m[0])) hidden.push(`${f}: ${m[0]}`)
    }
  }
  assert.equal(hidden.length, 1,
    '隐藏的勾选框只应有 HTTP/HTTPS 那一处；新增的要么换成开关皮肤，要么在这里写明理由:\n' + hidden.join('\n'))
  assert.match(hidden[0], /curStep\?\.isHttps/, '那一处应是 HTTP/HTTPS 步骤开关')
  assert.match(hidden[0], /bfp-https|BrutePacketTab/, '应仍位于 BrutePacketTab 的 .bfp-https 标签内')
})

test('每个开关标签都带轨道节点（track 数 == 开关数；漏画轨道 = 点上去没反应）', () => {
  for (const f of VUE_FILES) {
    const src = read(f)
    const labels = (src.match(SWITCH_LABEL_RE) || []).length
    const tracks = (src.match(TRACK_RE) || []).length
    assert.equal(tracks, labels, `${f}: 开关 ${labels} 个但轨道 ${tracks} 个`)
  }
})

test('四个页签都引了同一份共用皮肤（不在各自 css 里复制粘贴开关样式）', () => {
  for (const f of VUE_FILES) {
    if (f.endsWith('BruteForceModule.vue')) continue   // 父模块只做逻辑，无勾选控件
    assert.ok(
      read(f).includes('<style src="@/components/css/BruteForce/BruteSwitch.css" scoped></style>'),
      `${f} 未引入共用开关皮肤`,
    )
  }
  assert.ok(!/type="checkbox"/.test(read('../src/components/BruteForceModule.vue')),
    'BruteForceModule 不应自己画勾选框（勾选控件都在四个页签里）')
})

// ───────────────────────── ② 皮肤契约 ─────────────────────────

test('原生框用 1px + opacity:0 藏，**不是** display:none —— 键盘焦点与无障碍必须保留', () => {
  const css = read(SKIN_CSS)
  const rule = /\.bf-switch > input\[type='checkbox'\] \{([\s\S]*?)\}/.exec(css)
  assert.ok(rule, '应有 `.bf-switch > input[type=checkbox]` 基础规则')
  const body = rule![1]
  assert.ok(!/display:\s*none/.test(body), '不得用 display:none（连键盘焦点一起丢掉）')
  assert.match(body, /position: absolute/)
  assert.match(body, /opacity: 0/)
  assert.match(body, /width: 1px/)
  assert.match(body, /pointer-events: none/)
  assert.match(css, /:focus-visible \+ \.bf-switch-track/, '必须保留 :focus-visible 的可见焦点环')
})

test('几何契约：改轨道尺寸必须同步改滑块位移（否则滑块飞出轨道 / 停不到头）', () => {
  const css = read(SKIN_CSS)
  // 常规：34×18，滑块 14 ⇒ 位移 34-2(边框)-2(左右 1px)-14 = 16
  assert.match(css, /\.bf-switch-track \{[\s\S]{0,200}?width: 34px;[\s\S]{0,80}?height: 18px;/,
    '常规轨道应是 34×18')
  assert.match(css, /\.bf-switch-track::after \{[\s\S]{0,200}?width: 14px;[\s\S]{0,80}?height: 14px;/,
    '常规滑块应是 14×14')
  assert.match(css, /:checked \+ \.bf-switch-track::after \{\s*transform: translateX\(16px\);/,
    '常规位移应 = 16（34-2-2-14）')
  // 紧凑（密集表格单元格）：28×16，滑块 12 ⇒ 位移 28-2-2-12 = 12
  assert.match(css, /\.bf-switch\.sm \.bf-switch-track \{ width: 28px; height: 16px; border-radius: 8px; \}/,
    '紧凑轨道应是 28×16')
  assert.match(css, /\.bf-switch\.sm \.bf-switch-track::after \{ width: 12px; height: 12px; \}/,
    '紧凑滑块应是 12×12')
  assert.match(css, /\.bf-switch\.sm > input\[type='checkbox'\]:checked \+ \.bf-switch-track::after \{ transform: translateX\(12px\); \}/,
    '紧凑位移应 = 12（28-2-2-12）')
})

test('开关本身禁止被压扁（窄容器里省略文字，而不是让开关变形）', () => {
  const css = read(SKIN_CSS)
  const base = /\.bf-switch \{([\s\S]*?)\}/.exec(css)![1]
  assert.match(base, /flex-shrink: 0/, '.bf-switch 必须 flex-shrink:0')
  assert.match(css, /\.bf-switch-label \{[\s\S]{0,200}?text-overflow: ellipsis/,
    '文字要能省略（窄容器下的正确让位方式）')
  assert.match(css, /html\[data-tss-base='dark'\] \.bf-switch-track/, '暗色基底要单独压深轨道（浅灰在深底上过亮）')
})

test('结果表命中列用只读开关（.sm.is-readonly）：看得到但点不动，与工具条开关区分', () => {
  const result = read('../src/components/subcomponent/BruteForce/BruteResultTab.vue')
  const cells = [...result.matchAll(/<div[^>]*class="bfr-kwcell"[^>]*>([\s\S]*?)<\/div>/g)]
  assert.equal(cells.length, 2, '应有 DNSLog 列 + 逐关键字列两处 kwcell')
  for (const c of cells) {
    assert.ok(c[1].includes('class="bf-switch sm is-readonly"'), 'kwcell 里的标记必须是 .bf-switch.sm.is-readonly')
    assert.ok(/<input type="checkbox" disabled/.test(c[1]), '只读标记的 input 必须 disabled')
    assert.ok(c[1].includes('class="bf-switch-track"'), '只读标记也要画轨道')
  }
  const css = read(SKIN_CSS)
  assert.match(css, /\.bf-switch\.is-readonly \{ cursor: default; \}/)
  assert.match(css, /\.bf-switch\.is-readonly > input\[type='checkbox'\]:disabled \+ \.bf-switch-track \{ opacity: \.7; \}/,
    '只读标记要比"功能禁用"的 .45 亮一点，否则密集表格里的命中态看不清')
})

// ───────────────────────── ③ 死样式清理 ─────────────────────────

test('改造后没有留下旧勾选控件样式（免得后人以为还有旧控件）', () => {
  const resultCss = read('../src/components/css/BruteForce/BruteResultTab.css')
  assert.ok(!/\.bfr-check[^\n{}]*\{/.test(resultCss), '.bfr-check 已无使用者，规则应删除')
  assert.ok(!/\.bfr-kwcell input\[type='checkbox'\]/.test(resultCss),
    'kwcell 的裸 checkbox 样式已由开关皮肤接管')
  assert.ok(!/class="bfr-check"/.test(read('../src/components/subcomponent/BruteForce/BruteResultTab.vue')),
    '结果页签的标签应已全部换成 .bf-switch')

  const payloadCss = read('../src/components/css/BruteForce/BrutePayloadTab.css')
  assert.ok(!/\.brk-scope-chip[^\n{}]*\{/.test(payloadCss),
    '.brk-scope-chip（3.522 胶囊）已改为开关，规则应删除')
  assert.ok(!payloadCss.includes('border-radius: 11px'), '胶囊的签名样式应随规则一起消失')

  const response = read('../src/components/subcomponent/BruteForce/BruteResponseTab.vue')
  assert.ok(!/class="brk-scope-chip"/.test(response), '匹配范围的步骤勾选应已换成开关')
  assert.match(response, /class="brk-scope-row"/, '但外层排布容器 .brk-scope-row 保留')
})

test('结果页签工具条的 4 个勾选项已是开关，说明并入 HintIcon 气泡（2026-10-31 用户需求）', () => {
  const result = read('../src/components/subcomponent/BruteForce/BruteResultTab.vue')
  const pairs: [string, string | null][] = [
    ['Brute.Result.OnlyHits', 'Brute.Result.OnlyHitsTip'],
    ['Brute.Result.OnlyErrors', 'Brute.Result.OnlyErrorsTip'],
    ['Brute.Result.Follow', 'Brute.Result.Tip.Follow'],
    ['Brute.Result.Dedupe', 'Brute.Result.DedupeTip'],
  ]
  for (const [key, tip] of pairs) {
    assert.ok(result.includes(`$t('${key}')`), `结果页签缺开关文案 ${key}`)
    if (tip) assert.ok(result.includes(`$t('${tip}')`), `开关的气泡说明丢了：${tip}`)
  }
  // 2026-10-31 起说明从开关的原生 :title 改为旁边的 HintIcon 气泡；开关形态本身不变
  assert.match(result, /<label class="bf-switch">[\s\S]{0,200}?v-model="onlyHits"/,
    '勾选项必须仍是 <label class="bf-switch"> 形态（点文字也能切换）')
})

// ───────────────────────── ④ 文案键 ─────────────────────────

test('新增文案键：cn/en 两包都在、非空，且 en 不得含中文', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  const get = (o: unknown, p: string): unknown =>
    p.split('.').reduce<unknown>((c, k) => (c == null ? c : (c as Record<string, unknown>)[k]), o)
  for (const p of [
    'Brute.Payload.JsonEscape', 'Brute.Payload.JsonEscapeTip',
    'Brute.Payload.JsonAuto', 'Brute.Payload.JsonAutoTip',
    'Brute.Packet.Action.SampleTip',
  ]) {
    const cv = get(cn, p)
    const ev = get(en, p)
    assert.equal(typeof cv, 'string', `cn 缺 ${p}`)
    assert.ok((cv as string).length > 0, `cn 的 ${p} 为空`)
    assert.equal(typeof ev, 'string', `en 缺 ${p}`)
    assert.ok((ev as string).length > 0, `en 的 ${p} 为空`)
    assert.ok(!/[\u4e00-\u9fff]/.test(ev as string), `en 的 ${p} 含中文：${ev as string}`)
  }
  // 键加了就必须真的挂在界面上（不是"加了没人用"）
  const payload = read('../src/components/subcomponent/BruteForce/BrutePayloadTab.vue')
  for (const k of ['Brute.Payload.JsonEscape', 'Brute.Payload.JsonEscapeTip',
    'Brute.Payload.JsonAuto', 'Brute.Payload.JsonAutoTip']) {
    assert.ok(payload.includes(`$t('${k}')`), `界面未使用新增键 ${k}`)
  }
})

test('爆破列表用到的字面量语言键在 cn/en 两包齐全（动态前缀如 Brute.Kind. 除外）', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  const get = (o: unknown, p: string): unknown =>
    p.split('.').reduce<unknown>((c, k) => (c == null ? c : (c as Record<string, unknown>)[k]), o)
  const RE = /(?<![\w$.])\$?t\('(Brute\.[^']+)'/g
  let checked = 0
  const missing: string[] = []
  for (const f of VUE_FILES) {
    for (const m of read(f).matchAll(RE)) {
      const key = m[1]
      if (key.endsWith('.')) continue   // 动态拼接的前缀：$t('Brute.Kind.' + k)
      checked++
      if (typeof get(cn, key) !== 'string') missing.push(`cn ${key} (${f})`)
      if (typeof get(en, key) !== 'string') missing.push(`en ${key} (${f})`)
    }
  }
  assert.ok(checked > 300, `应扫到 300+ 个字面量键，实际 ${checked}（扫描规则失效会静默漏检）`)
  assert.deepEqual(missing, [], '语言键缺失:\n' + missing.join('\n'))
})
