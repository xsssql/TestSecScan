/**
 * 反连平台「紧凑化 + 长文本气球提示」护栏（2026-10-10）
 *
 * 用户原话：「gui项目>反连平台 这个整个反连平台里面的按钮、输入框、表格、tab 都感觉特别大，
 *   尤其是高度比较高，需要重新优化，布局更紧凑些，然后那种长文本的文字，全部弄成 气球提示框」。
 *
 * 本文件钉住三类**不会编译报错、只会静默退化**的事实：
 *   A. 紧凑度 —— 尺寸是散在四个组件 + 一份公共样式里的字面量，谁都能顺手改回去而没人发现；
 *   B. 单一样式来源 —— `.btn*` / `.temp-domain-box` / `.mono` 四份逐字重复，必须只剩公共那一份
 *      （四份里任何一处被单独改大，就是"只有某个 Tab 变大"这类最难查的观感 bug）；
 *   C. 长文本必须能被读到 —— 被截断（ellipsis）的长文本一律要包气球提示（TipBubble），
 *      长说明段落一律收进 ⓘ 提示；漏包就是"文字被切掉且无从查看"。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/dnslogCompact.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const DIR = '../src/components/subcomponent/Dnslog/'
const PANELS = ['DnslogRecordPanel.vue', 'IcmpRecordPanel.vue', 'TcpPortPanel.vue', 'UdpPortPanel.vue'] as const
/** 组件文件 → 其 scoped 类名前缀（不是简单截断，必须显式列出） */
const PRE: Record<string, string> = {
  'DnslogRecordPanel.vue': 'dnslog',
  'IcmpRecordPanel.vue': 'icmp',
  'TcpPortPanel.vue': 'tcp',
  'UdpPortPanel.vue': 'udp',
}
const SHARED_PATH = '../src/components/css/Dnslog/DnslogCommon.css'
const SHARED = read(SHARED_PATH)
const ROOT = read(DIR + 'ReversePlatformPanel.vue')
const CN = JSON.parse(read('../GuiConfig/language/cn.json'))
const EN = JSON.parse(read('../GuiConfig/language/en.json'))

/** 取组件的 <style scoped> 块（不含 `<style src=…>` 引入） */
function scopedStyle(src: string): string {
  const at = src.indexOf('<style scoped>')
  assert.ok(at > 0, '应存在 <style scoped>')
  return src.slice(at, src.lastIndexOf('</style>'))
}
/** 取 <template> 段 */
function tpl(src: string): string {
  const s = src.indexOf('<template>')
  const e = src.lastIndexOf('</template>')
  return src.slice(s, e)
}
/** 单条规则的声明体（找不到即断言失败） */
function ruleBody(css: string, selector: string): string {
  const at = css.indexOf(selector + ' {')
  assert.ok(at >= 0, `缺少规则 ${selector}`)
  return css.slice(at, css.indexOf('}', at))
}
/** 从声明体里抠出某个属性的第一个数值（px） */
function px(body: string, prop: string): number {
  const m = new RegExp(prop + '\\s*:\\s*([0-9.]+)px').exec(body)
  assert.ok(m, `缺少 ${prop} 的 px 值`)
  return Number((m as RegExpExecArray)[1])
}
/** 取四边 padding 的**纵向**分量（1 值=全部；2 值=a b → a；3/4 值 → 第二值=a） */
function padY(body: string): number {
  const m = /padding\s*:\s*([^;]+);/.exec(body)
  assert.ok(m, '缺少 padding')
  const parts = (m as RegExpExecArray)[1].trim().split(/\s+/)
  const pick = parts.length === 1 ? parts[0] : (parts.length === 3 ? parts[1] : parts[0])
  const v = /^([0-9.]+)px$/.exec(pick)
  assert.ok(v, `padding 纵向分量不是 px: ${parts.join(' ')}`)
  return Number((v as RegExpExecArray)[1])
}

// ───────────────────────── A. 紧凑度（数值写死，改大即红） ─────────────────────────

test('公共按钮：主按钮纵向内边距 ≤4px、字号 ≤12px；行内小按钮 ≤2px', () => {
  const btn = ruleBody(SHARED, '.btn')
  assert.ok(padY(btn) <= 4, `.btn 纵向内边距应 ≤4px（实际 ${padY(btn)}px）—— 用户要求高度压下来`)
  assert.ok(px(btn, 'font-size') <= 12, `.btn 字号应 ≤12px（实际 ${px(btn, 'font-size')}px）`)
  const sm = ruleBody(SHARED, '.btn-sm')
  assert.ok(padY(sm) <= 2, `.btn-sm 纵向内边距应 ≤2px（实际 ${padY(sm)}px）—— 表格行内按钮不能把行撑高`)
  // 禁用态必须有视觉反馈（此前只有 disabled 属性、没有任何样式）
  assert.match(SHARED, /\.btn:disabled\s*\{[^}]*opacity/, '.btn 需要 :disabled 视觉反馈')
})

test('表格：单元格纵向内边距 ≤4px、字号 ≤12.5px、表头字号 ≤11.5px', () => {
  for (const f of PANELS) {
    const p = PRE[f]
    const css = scopedStyle(read(DIR + f))
    const tables = [`${p}-table`].filter((sel) => css.includes(sel + ' {'))
    assert.ok(tables.length === 1, `${f} 应有 ${p}-table 规则`)
    const body = tables.map((sel) => ruleBody(css, '.' + sel))[0]
    assert.ok(px(body, 'font-size') <= 12.5, `${f} 表格字号应 ≤12.5px`)
    const cell = ruleBody(css, `.${p}-table th, .${p}-table td`)
    assert.ok(padY(cell) <= 4, `${f} 单元格纵向内边距应 ≤4px（实际 ${padY(cell)}px）`)
    const th = ruleBody(css, `.${p}-table th`)
    assert.ok(px(th, 'font-size') <= 11.5, `${f} 表头字号应 ≤11.5px`)
  }
})

/**
 * 抠出「选择器列表里含 `.X-input` 且带 padding 的那条规则」。
 * 不能死找 `.X-input {`：TCP/UDP 的 padding 写在合并规则 `.tcp-input, .tcp-input-num { … }` 里，
 * 单独的 `.tcp-input { flex: 1; min-width: … }` 根本没有 padding。
 */
function inputRule(css: string, p: string): string {
  const re = new RegExp('\\.' + p + '-input[^{,]*,[^{]*\\{[^}]*padding[^}]*\\}|\\.' + p + '-input\\s*\\{[^}]*padding[^}]*\\}')
  const m = re.exec(css)
  assert.ok(m, `找不到 ${p}-input 的带 padding 规则`)
  return (m as RegExpExecArray)[0]
}

test('输入框 / 卡片 / 面板内边距：都按紧凑口径（≤4px 纵向 / ≤12px 卡片内边距）', () => {
  for (const f of PANELS) {
    const p = PRE[f]
    const css = scopedStyle(read(DIR + f))
    const input = inputRule(css, p)
    assert.ok(padY(input) <= 4, `${f} 输入框纵向内边距应 ≤4px（实际 ${padY(input)}px）`)
    assert.ok(px(input, 'font-size') <= 12.5, `${f} 输入框字号应 ≤12.5px`)
    const cardBody = ruleBody(css, `.${p}-card-body`)
    assert.ok(padY(cardBody) <= 10, `${f} 卡片内边距纵向应 ≤10px（实际 ${padY(cardBody)}px）`)
    const panel = ruleBody(css, `.${p}-panel`)
    assert.ok(padY(panel) <= 8, `${f} 面板内边距纵向应 ≤8px（实际 ${padY(panel)}px）`)
    const toolbar = ruleBody(css, `.${p}-table-toolbar`)
    assert.ok(padY(toolbar) <= 4, `${f} 表格工具条纵向内边距应 ≤4px`)
  }
})

test('Tab 按钮与容器：高度压到 ≤24px（纵向内边距 ≤2px + 字号 ≤12px）', () => {
  const btn = ruleBody(scopedStyle(ROOT), '.rp-tab-btn')
  assert.ok(padY(btn) <= 2, `.rp-tab-btn 纵向内边距应 ≤2px（实际 ${padY(btn)}px）`)
  assert.ok(px(btn, 'font-size') <= 12, `.rp-tab-btn 字号应 ≤12px（实际 ${px(btn, 'font-size')}px）`)
  const tabs = ruleBody(scopedStyle(ROOT), '.rp-tabs')
  assert.ok(padY(tabs) <= 6, `.rp-tabs 纵向内边距应 ≤6px（实际 ${padY(tabs)}px）`)
  // 不要花哨的位移/大阴影：会额外吃高度（用户明确说"高度比较高"）
  assert.ok(!/transform\s*:\s*translateY/.test(scopedStyle(ROOT)), 'Tab 不应再用 translateY 悬浮位移')
})

// ───────────────────────── B. 单一样式来源 ─────────────────────────

test('`.btn*` / `.temp-domain-box` / `.mono` 只在公共样式里定义（四份重复已收拢）', () => {
  for (const sel of ['.btn', '.btn-sm', '.temp-domain-box', '.mono']) {
    assert.ok(ruleBody(SHARED, sel).length > 0, `公共样式应有 ${sel}`)
  }
  for (const f of PANELS) {
    const css = scopedStyle(read(DIR + f))
    for (const sel of ['.btn', '.btn-sm', '.temp-domain-box', '.mono']) {
      assert.ok(!css.includes('\n' + sel + ' {'),
        `${f} 不应再自带 ${sel}（公共样式已定义；四份重复正是"只有某个 Tab 变大"的根源）`)
    }
  }
})

test('四个面板都以 <style src="…" scoped> 引入公共样式（不得用 @import）', () => {
  for (const f of PANELS) {
    const src = read(DIR + f)
    assert.match(src, /<style src="@\/components\/css\/Dnslog\/DnslogCommon\.css" scoped><\/style>/,
      `${f} 必须引入公共紧凑样式`)
    const noComment = src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
    assert.ok(!/@import[^;]*DnslogCommon\.css/.test(noComment),
      `${f} 不得用 @import 引入（@import 的内容不参与 scoped 转换 ⇒ 规则整体失效）`)
  }
})

// ───────────────────────── C. 长文本 → 气球提示 ─────────────────────────

test('面板里每一处 `<code class="mono">{{…}}</code>`（除极短端口串）都包了 TipBubble', () => {
  for (const f of PANELS) {
    const body = tpl(read(DIR + f))
    for (const line of body.split('\n')) {
      if (!line.includes('<code class="mono">')) continue
      if (line.includes('TipBubble')) continue
      // 例外：端口号串（表达式含花括号，不可能很长）—— 保留为普通文本
      if (line.includes('PortColon')) continue
      assert.fail(`${f} 有未包气球提示的等宽长文本：${line.trim().slice(0, 110)}`)
    }
  }
})

test('被截断的长文本容器 = 气球触发器（.cell-tip + .clamped），公共样式提供可收缩块级', () => {
  assert.match(SHARED, /\.dnslog-panel \.cell-tip[\s\S]{0,200}?display:\s*block/,
    '公共样式要把 .cell-tip 变成可收缩块级（否则 td 里的省略号没有依据）')
  assert.match(SHARED, /\.cell-tip > \.clamped\s*\{[^}]*text-overflow:\s*ellipsis/, '.clamped 必须能出省略号')
  // 命令行：TipBubble 触发器要能被压扁，否则长命令会把「复制」按钮挤出容器
  assert.match(SHARED, /\.tcp-cmd > \.cmd-tip[\s\S]{0,300}?flex-shrink:\s*1/,
    '命令行里的气球触发器必须可收缩')
  // DNSLog 记录表：长列截断需要 fixed 布局（auto 布局下 td 的 max-width 无效）
  assert.match(scopedStyle(read(DIR + 'DnslogRecordPanel.vue')), /\.dnslog-table \{[^}]*table-layout: fixed/,
    '含长文本列的表格必须用 table-layout: fixed，否则截断永不生效')
})

test('长说明段落已收进 ⓘ 提示：模板里不再有 *-desc 长段落', () => {
  for (const f of PANELS) {
    const p = PRE[f]
    assert.ok(!tpl(read(DIR + f)).includes(`class="${p}-desc"`),
      `${f} 的长说明段落应改为 HintIcon 气球提示（正文只留控件行）`)
  }
  // 四个面板都要有 ⓘ（DNSLog/ICMP 在控件行内，TCP/UDP 在动作行内）
  for (const f of PANELS) {
    const src = read(DIR + f)
    assert.ok(src.includes("import HintIcon from '@/components/other/HintIcon.vue'"), `${f} 应引入 HintIcon`)
    assert.match(src, /<HintIcon :text="[^"]+" :size="13"\/>/, `${f} 应渲染 ⓘ 提示图标`)
  }
})

test('气球提示用的文案键都取自既有语言包（本特性不新增 key）', () => {
  const src = DIR + 'IcmpRecordPanel.vue'
  // ICMP 的两条 ping 命令 + 说明都走计算属性：模板与复制按钮共用同一份文本
  const icmp = read(src)
  assert.match(icmp, /const winCmd = computed\(\(\) => `ping -l \$\{icmpSize\.value\} \$\{icmpDomain\.value\}`\)/)
  assert.match(icmp, /const nixCmd = computed\(\(\) => `ping -c 4 -s \$\{icmpSize\.value\} \$\{icmpDomain\.value\}`\)/)
  assert.match(icmp, /@click="copy\(winCmd\)"/, '复制按钮必须复用同一个计算属性（不得再内联一份模板串）')
  assert.match(icmp, /@click="copy\(nixCmd\)"/)
  // 说明文案由既有键拼成，两端都要有
  for (const k of [['Dnslog', 'Hint', 'TcpListen'], ['Dnslog', 'Hint', 'UdpListen'], ['Dnslog', 'Label', 'IcmpHowTo']]) {
    assert.equal(typeof (CN as any)[k[0]][k[1]][k[2]], 'string', `cn 缺 ${k.join('.')}`)
    assert.equal(typeof (EN as any)[k[0]][k[1]][k[2]], 'string', `en 缺 ${k.join('.')}`)
  }
  // 监听地址（主机:端口）也走计算属性：显示与气球同一份文本
  for (const [f, port] of [['TcpPortPanel.vue', 'tcpPort'], ['UdpPortPanel.vue', 'udpPort']] as const) {
    const src2 = read(DIR + f)
    assert.ok(src2.includes('const listenAddr = computed('), `${f} 应有 listenAddr 计算属性`)
    assert.ok(src2.includes('host.value}:${' + port + '.value'),
      `${f} 的 listenAddr 应把「主机:端口」拼成一份文本（显示与气球共用）`)
  }
})

test('常驻元素仍不加无限动画（本次只压缩尺寸，不动既有的"新命中"动效契约）', () => {
  // 命中胶囊是**条件渲染**（2 分钟内才出现）+ 既有产品行为，本次保留；
  // 这里只钉"卡片/表格等常驻元素不得新增 animation"。
  for (const f of PANELS) {
    const css = scopedStyle(read(DIR + f))
    const resident = css.replace(/@keyframes[\s\S]*?\}\n/g, '')
    for (const sel of ['.btn', '.cell-tip', '.table', '-toolbar']) {
      const at = resident.indexOf(sel + ' {')
      if (at < 0) continue
      const body = resident.slice(at, resident.indexOf('}', at))
      assert.ok(!/animation\s*:/.test(body), `${f} 的 ${sel} 不应加动画（常驻元素跑帧）`)
    }
  }
})
