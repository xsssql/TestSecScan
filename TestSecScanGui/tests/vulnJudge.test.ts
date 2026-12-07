/**
 * tests/vulnJudge.test.ts —— 漏洞详情「判定规则 / 命中内容高亮」护栏（2026-10-16）
 *
 * 背景：扫描结果 > 漏洞详情 > 纯文本页把「命中内容高亮」提到最顶部，并在其下方新增
 * 「判定规则」区块（扫描器凭什么判定这是漏洞：哪条规则、匹配什么部位、匹配到什么内容），
 * 数据来自扫描节点逐条采集的 MatchEvidence（见 CLAUDE.md 3.671）。
 *
 * 本文件钉死四类"错了不报错、只是显示得不对"的问题：
 *  1. 规则顺序被打乱 ⇒ and/or 逻辑串接标错规则，误导判定理解（必须按序号升序）；
 *  2. 响应包索引三种语义（-100 全部 / 负数 最后一个 / 0..n 指定）混淆；
 *  3. 命中关键字直接进 RegExp（响应原文里的 `(`、`[` 会抛错或误匹配）与 v-html XSS 转义；
 *  4. 枚举映射键只写进代码、漏写进语言包 ⇒ 切英文后显示裸键（i18n 约定要求 cn/en 同时补齐）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
    JUDGE_CONDITION_KEYS,
    JUDGE_DEPTH_LABEL_KEYS,
    JUDGE_MATCH_TYPE_KEYS,
    JUDGE_TARGET_KEYS,
    highlightKeywords,
    normalizeMatchEvidence,
    responseIndexKind,
} from '../src/components/js/utils/vulnJudge.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

const leaf = (pack: any, key: string): unknown =>
    key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)

// ───────────────── ① 规则整形：顺序与字段 ─────────────────

test('normalizeMatchEvidence 按规则序号升序（and/or 串接依赖顺序）', () => {
    const rules = normalizeMatchEvidence([
        { Index: 3, MatchType: 'text', Hit: false },
        { Index: 1, MatchType: 'regex', Hit: true, Evidence: 'abc', ResponseIndex: -100, HitResponseIndex: 2 },
        { Index: 2, MatchType: 'expr', Hit: true },
    ])
    assert.deepEqual(rules.map((r) => r.index), [1, 2, 3])
    assert.equal(rules[0].evidence, 'abc')
    assert.equal(rules[0].hit, true)
    assert.equal(rules[0].hitResponseIndex, 2, '实际命中的包索引必须原样保留（判定包标记用）')
    assert.equal(rules[2].hit, false, 'Hit 必须按严格 true 判定，缺字段不能算命中')
})

test('normalizeMatchEvidence 过滤非法项、缺失序号按出现顺序兜底', () => {
    const rules = normalizeMatchEvidence([
        null,
        'garbage',
        { MatchType: 'text', Hit: true },            // 无序号 → 按出现顺序取 1
        { Index: 0, MatchType: 'regex' },            // 非法序号（从 1 开始）→ 按出现顺序取 2
    ])
    assert.equal(rules.length, 2)
    assert.deepEqual(rules.map((r) => r.index), [1, 2])
    assert.deepEqual(normalizeMatchEvidence(undefined), [])
    assert.deepEqual(normalizeMatchEvidence({}), [])
})

test('normalizeMatchEvidence 枚举字段统一小写（模板里大小写写法不一时也命中映射表）', () => {
    const [r] = normalizeMatchEvidence([{ Index: 1, MatchType: 'RegEx', Target: 'BODY', Condition: 'Contains', Logic: 'AND' }])
    assert.deepEqual([r.matchType, r.target, r.condition, r.logic], ['regex', 'body', 'contains', 'and'])
})

// ───────────────── ② 响应包索引三种语义 ─────────────────

test('responseIndexKind：-100=全部 / 负数=最后一个 / 0..n=指定', () => {
    assert.deepEqual(responseIndexKind(-100), { kind: 'all', value: -100 })
    assert.deepEqual(responseIndexKind(-1), { kind: 'last', value: -1 })
    assert.deepEqual(responseIndexKind(0), { kind: 'index', value: 0 })
    assert.deepEqual(responseIndexKind(2), { kind: 'index', value: 2 })
    assert.deepEqual(responseIndexKind(undefined), { kind: 'last', value: -1 }, '缺字段按"最后一个包"（与扫描节点一致）')
})

// ───────────────── ③ 关键字高亮：转义与正则安全 ─────────────────

test('highlightKeywords：HTML 转义 + 全部出现位置高亮（大小写不敏感）', () => {
    const html = highlightKeywords('<b>Warning</b> at line 3, warning again', ['warning'])
    assert.ok(html.startsWith('&lt;b&gt;'), '尖括号必须转义（防止目标响应注入 HTML）')
    assert.equal((html.match(/<mark class="sensitive-hl">/g) || []).length, 2)
})

test('highlightKeywords：关键字含正则元字符不抛错、按字面量匹配', () => {
    const html = highlightKeywords('a(b[c', ['(b['])
    assert.ok(html.includes('<mark class="sensitive-hl">(b[</mark>'), `实际 ${html}`)
})

test('highlightKeywords：无关键字/空文本返回转义后的原文', () => {
    assert.equal(highlightKeywords('<i>x</i>', []), '&lt;i&gt;x&lt;/i&gt;')
    assert.equal(highlightKeywords('', ['a']), '')
    assert.equal(highlightKeywords('前<后', ['']), '前&lt;后')
})

// ───────────────── ④ 枚举映射键必须双语言齐备（漏键 ⇒ 英文模式显示裸键） ─────────────────

test('判定规则枚举映射键在 cn/en 语言包里都存在', () => {
    const maps: Array<[string, Record<string, string>]> = [
        ['MatchType', JUDGE_MATCH_TYPE_KEYS],
        ['Target', JUDGE_TARGET_KEYS],
        ['Condition', JUDGE_CONDITION_KEYS],
        // 元信息第二行的测试深度：复用「新建漏洞」表单词条，同样要求双语齐备
        ['Depth', JUDGE_DEPTH_LABEL_KEYS],
    ]
    for (const [name, map] of maps) {
        for (const [enumValue, key] of Object.entries(map)) {
            assert.equal(typeof leaf(cnPack, key), 'string', `${name}.${enumValue} 的键 ${key} 缺中文文案`)
            assert.equal(typeof leaf(enPack, key), 'string', `${name}.${enumValue} 的键 ${key} 缺英文文案`)
        }
    }
})

// ───────────────── ⑤ 组件接线（改坏不报错，只是界面不对） ─────────────────

const plainViewer = read('../src/components/subcomponent/ScanResult/PlainTextViewer.vue')
const evidencePanel = read('../src/components/subcomponent/ScanResult/VulnEvidencePanel.vue')
const detailPanel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue')
const scanResult = read('../src/components/ScanResult.vue')

// 顶层模板段：从 <template> 到 <script 之前的最后一个 </template>。
// 不能用非贪婪 `</template>` 匹配——组件里有嵌套的 <template v-if>（会截断在最内层闭合处）。
const topTemplate = (src: string): string => {
    const start = src.indexOf('<template>')
    const end = src.indexOf('<script')
    assert.ok(start >= 0 && end > start, '未找到顶层模板段')
    return src.slice(start, end)
}

/** 模板里不得有内联中文（英文模式会露中文；注释已剥离） */
const assertNoInlineChinese = (src: string, label: string) => {
    const stripped = topTemplate(src).replace(/<!--[\s\S]*?-->/g, '')
    const chinese = stripped.split('\n').filter((l) => /[\u4e00-\u9fff]/.test(l))
    assert.deepEqual(chinese, [], `${label} 模板里存在内联中文: ` + chinese.slice(0, 3).join(' | '))
}

/** 剥掉模板注释后再做"不得出现某写法"的断言：注释里解释"为什么禁止这么写"是合法的 */
const stripHtmlComments = (src: string): string => src.replace(/<!--[\s\S]*?-->/g, '')

test('证据面板：区块标题全部走语言键（模板无内联中文）', () => {
    assertNoInlineChinese(evidencePanel, '证据面板')
})

test('证据面板：「命中内容高亮」在「判定规则」之上（顶部优先看证据）', () => {
    const tpl = topTemplate(evidencePanel)
    const iHighlight = tpl.indexOf('VulnDetail.Plain.HitHighlight')
    const iJudge = tpl.indexOf('VulnDetail.Judge.Title')
    assert.ok(iHighlight > 0 && iJudge > 0, '两个区块都必须存在')
    assert.ok(iHighlight < iJudge, '命中内容高亮必须在判定规则之上')
    assert.ok(evidencePanel.includes('highlightKeywords(sensitiveText.value') && evidencePanel.includes('normalizeMatchEvidence('),
        '两块必须走同一套整形（vulnJudge.ts），不得各写一份')
})

test('两个页签共用同一证据面板：纯文本页在其下方只剩漏洞信息', () => {
    assertNoInlineChinese(plainViewer, '纯文本页')
    const tpl = topTemplate(plainViewer)
    const iPanel = tpl.indexOf('<VulnEvidencePanel')
    const iInfo = tpl.indexOf('VulnDetail.Plain.VulnInfo')
    assert.ok(iPanel > 0, '纯文本页必须引用证据面板（否则两处渲染会漂移）')
    assert.ok(iInfo > iPanel, '证据面板必须在漏洞信息之前')
    assert.ok(!plainViewer.includes('requestData') && !plainViewer.includes('responseData'),
        '纯文本页不应再渲染请求/响应数据区块（有独立的「请求」「响应」页签）')
})

test('问题描述页：顶部引用证据面板 + 元信息两行 + 图标随等级变色', () => {
    const tpl = topTemplate(detailPanel)
    assert.ok(tpl.includes('<VulnEvidencePanel'), '问题描述页顶部必须引用证据面板')

    // 元信息第二行四项（缺一个就是"少了信息"，不会报错）
    for (const key of ['VulnDetail.Field.TestDepth', 'VulnDetail.Field.PrivilegeVuln', 'VulnDetail.Field.VerifyStatus', 'VulnDetail.Field.Fingerprint']) {
        assert.ok(tpl.includes(key), `元信息第二行缺少 ${key}`)
    }
    // 漏洞编号：模板 ID 用「漏洞编号」，不得再复用 common.vulnId（它的值是「漏洞CVE编号」，误导）
    const tplNoComments = stripHtmlComments(tpl)
    assert.ok(tplNoComments.includes('VulnDetail.Field.VulnNo'), '漏洞编号必须走 VulnDetail.Field.VulnNo')
    assert.ok(!tplNoComments.includes('common.vulnId'), '详情页不得再用 common.vulnId 显示模板 ID')

    // 图标随等级变色：模板绑定 + CSS 覆盖都要在（只加绑定不加样式等于没变）
    assert.ok(/class="vuln-icon-wrapper"[^>]*getRankClass/.test(tpl), '图标容器必须绑定等级类')
    for (const cls of ['rank-critical', 'rank-high', 'rank-medium', 'rank-low']) {
        assert.ok(detailPanel.includes(`.vuln-icon-wrapper.${cls}`), `缺少图标等级配色 ${cls}`)
    }
})

test('扫描结果页：把控制器下发的留痕与模板属性映射给详情面板', () => {
    assert.ok(
        scanResult.includes('matchEvidence: Array.isArray(v.MatchEvidence) ? v.MatchEvidence : []'),
        'ScanResult.vue 必须把 MatchEvidence 映射为 matchEvidence（否则判定规则区块恒空）',
    )
    for (const [field, expr] of [
        ['testDepth', "testDepth: v.TestDepth || ''"],
        ['privilegeVuln', 'privilegeVuln: Number(v.PrivilegeVuln || 0)'],
        ['fingerprint', "fingerprint: v.Fingerprint || ''"],
    ] as Array<[string, string]>) {
        assert.ok(scanResult.includes(expr), `ScanResult.vue 必须映射 ${field}（否则元信息第二行恒 N/A）`)
    }
})
