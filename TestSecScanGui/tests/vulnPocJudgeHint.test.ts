/**
 * tests/vulnPocJudgeHint.test.ts —— POC 判定提示（PayloadJudge 三字段）全链路护栏（2026-12-16）
 *
 * 用户口径：POC模版编辑>请求包配置 声明"判定原理 + 判定关键片段"（custom 可自定义原理名、
 * 支持变量绑定），扫描结果>漏洞详情>命中内容高亮 处展示「POC判定提示」；渲染值必须与
 * 实际发出的请求一致（引擎侧同一渲染上下文，Go 护栏见 scanVuln/payloadJudgeHint_test.go）；
 * 模板未声明时提示要自动兜底生成。
 *
 * 本文件钉死四类"错了不报错、只是看不见/显示不对"的问题：
 *  1. 编辑器入口被删/枚举选项缺失 ⇒ 用户配不了判定提示；
 *  2. ScanResult.vue 透传断链 ⇒ 明细有值、面板拿不到（"注册表+消费方"双向闭合）；
 *  3. 证据面板句式覆盖不全/兜底缺失 ⇒ 新增 kind 句式漏写、未声明模板没有提示；
 *  4. 语言包 cn/en 键不同步 ⇒ 切语言后显示裸键（i18n 约定要求双语同时补齐）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

const leaf = (pack: any, key: string): unknown =>
    key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)

// 引擎/控制器侧 RequestConfig.PayloadJudgeKind 的合法枚举（与 VulnListType.go 注释口径一致）
const JUDGE_KINDS = [
    'rce', 'traversal', 'xss', 'ssrf', 'sqli', 'file-read',
    'upload', 'dnslog', 'oob', 'deserialize', 'redirect', 'custom',
] as const

// ───────────────── ① 编辑器入口：下拉 + custom 输入 + 关键片段 ─────────────────

test('VulnRequestConfig.vue 请求包配置必须提供判定原理下拉（PayloadVar 行下方）', () => {
    const src = read('../src/components/subcomponent/VulnList/VulnRequestConfig.vue')
    // 下拉绑定到 PayloadJudgeKind（模型字段即协议字段）
    assert.match(src, /v-model="safeCurrentRequest\.PayloadJudgeKind"/,
        '判定原理下拉必须绑定 safeCurrentRequest.PayloadJudgeKind')
    // 12 个合法枚举必须全部有 option（少一个 ⇒ 用户选不到该原理）
    for (const kind of JUDGE_KINDS) {
        assert.match(src, new RegExp(`option value="${kind}"`),
            `判定原理下拉缺少枚举选项: ${kind}`)
    }
    // 「不声明」选项：空值代表未声明（引擎走自动兜底）
    assert.match(src, /option value=""/, '必须保留「不声明」空值选项')
})

test('VulnRequestConfig.vue 选自定义时必须露出原理名输入框；关键片段编辑框恒在', () => {
    const src = read('../src/components/subcomponent/VulnList/VulnRequestConfig.vue')
    // custom 分支：PayloadJudgeHint 只在 Kind=custom 时显示
    assert.match(src, /PayloadJudgeKind === 'custom'[\s\S]{0,600}v-model="safeCurrentRequest\.PayloadJudgeHint"/,
        '选「自定义」时必须露出 PayloadJudgeHint 输入框（支持变量绑定）')
    // 判定关键片段：CondEditor 模板模式（$var/{{fn}} 变量绑定提示）
    assert.match(src, /CondEditor[^>]*v-model="safeCurrentRequest\.PayloadJudgeItem"/,
        '判定关键片段必须用 CondEditor（变量绑定提示）')
})

// ───────────────── ② 透传链路：明细 → 面板（双向闭合） ─────────────────

test('ScanResult.vue 明细与树节点两处映射都必须透传判定字段 + hitPayload', () => {
    const src = read('../src/components/ScanResult.vue')
    const need = ['payloadJudgeKind', 'payloadJudgeItem', 'payloadJudgeHint', 'hitPayload']
    // 明细回填（applyVulnDetailFields）：读 detail.PayloadJudge*
    assert.match(src, /applyVulnDetailFields[\s\S]{0,3000}payloadJudgeKind: String\(detail\.PayloadJudgeKind \|\| ''\)/,
        'applyVulnDetailFields 必须透传 payloadJudgeKind（缺了面板永远拿不到值）')
    // 树节点初建：读 v.PayloadJudge*（详情加载前面板也能兜底展示）
    assert.match(src, /payloadJudgeKind: String\(v\.PayloadJudgeKind \|\| ''\)/,
        '树节点初建映射必须透传 payloadJudgeKind')
    for (const f of need) {
        assert.ok(src.includes(f + ':'), `ScanResult.vue 缺少透传字段: ${f}`)
    }
})

// ───────────────── ③ 证据面板：句式覆盖 + 兜底 ─────────────────

test('VulnEvidencePanel.vue 判定提示句式必须覆盖全部枚举且带兜底', () => {
    const src = read('../src/components/subcomponent/ScanResult/VulnEvidencePanel.vue')
    // 每个非 custom 枚举都要有句式键映射（新增 kind 漏写 ⇒ 落到兜底句式，提示不准）
    for (const kind of JUDGE_KINDS) {
        if (kind === 'custom') continue
        assert.match(src, new RegExp(`['"]?${kind}['"]?\\s*:\\s*['"]VulnDetail\\.PocJudge\\.Sentence`),
            `句式映射缺少 kind: ${kind}`)
    }
    // custom 双分支（带/不带关键片段）
    assert.match(src, /kind === 'custom'[\s\S]{0,400}CustomWithItem[\s\S]{0,200}CustomOnly/,
        'custom 必须区分「带关键片段/只写原理名」两种句式')
    // 兜底：引擎字段全空时按 hitPayload / 命中留痕自动生成（用户口径"未填写时需要自动处理"）
    assert.match(src, /Fallback/, '必须使用 VulnDetail.PocJudge.Fallback 兜底句式')
    assert.match(src, /hitPayload/, '兜底必须取 hitPayload（其次命中留痕）')
    // 句子为空时区块隐藏（而不是渲染出空标题）
    assert.match(src, /v-if="pocJudgeSentence"/, '判定提示区块必须 v-if 有句子才渲染')
})

// ───────────────── ④ 语言包：cn/en 同步齐全 ─────────────────

test('语言包 VulnReq.PayloadJudge 枚举 + VulnDetail.PocJudge 句式 cn/en 同时补齐', () => {
    const reqKeys = ['KindNone', ...JUDGE_KINDS.map((k) => 'Kind' + ({
        rce: 'Rce', traversal: 'Traversal', xss: 'Xss', ssrf: 'Ssrf', sqli: 'Sqli',
        'file-read': 'FileRead', upload: 'Upload', dnslog: 'Dnslog', oob: 'Oob',
        deserialize: 'Deserialize', redirect: 'Redirect', custom: 'Custom',
    } as Record<string, string>)[k])]
    const detailKeys = ['Title', 'CustomWithItem', 'CustomOnly', 'Fallback',
        ...JUDGE_KINDS.filter((k) => k !== 'custom').map((k) => 'Sentence' + ({
            rce: 'Rce', traversal: 'Traversal', xss: 'Xss', ssrf: 'Ssrf', sqli: 'Sqli',
            'file-read': 'FileRead', upload: 'Upload', dnslog: 'Dnslog', oob: 'Oob',
            deserialize: 'Deserialize', redirect: 'Redirect',
        } as Record<string, string>)[k])]
    const req = ['Field.PayloadJudgeKind', 'Field.PayloadJudgeHint', 'Field.PayloadJudgeItem',
        'Ph.PayloadJudgeHint', 'Ph.PayloadJudgeItem',
        'Hint.PayloadJudgeKind', 'Hint.PayloadJudgeHint', 'Hint.PayloadJudgeItem']
    for (const [name, pack] of [['cn', cnPack], ['en', enPack]] as const) {
        for (const k of reqKeys) {
            const v = leaf(pack, 'VulnReq.PayloadJudge.' + k)
            assert.ok(typeof v === 'string' && v.length > 0, `${name} 缺 VulnReq.PayloadJudge.${k}`)
        }
        for (const k of detailKeys) {
            const v = leaf(pack, 'VulnDetail.PocJudge.' + k)
            assert.ok(typeof v === 'string' && v.length > 0, `${name} 缺 VulnDetail.PocJudge.${k}`)
        }
        for (const k of req) {
            const v = leaf(pack, 'VulnReq.' + k)
            assert.ok(typeof v === 'string' && v.length > 0, `${name} 缺 VulnReq.${k}`)
        }
    }
    // 句式键必须带 {item} 占位（没有占位 ⇒ 关键片段展示不出来，提示只剩一句空话）
    for (const pack of [cnPack, enPack]) {
        for (const k of ['SentenceRce', 'SentenceXss', 'SentenceTraversal']) {
            const v = String(leaf(pack, 'VulnDetail.PocJudge.' + k))
            assert.ok(v.includes('{item}'), `VulnDetail.PocJudge.${k} 必须包含 {item} 占位`)
        }
        assert.ok(String(leaf(pack, 'VulnDetail.PocJudge.Fallback')).includes('{payload}'),
            'Fallback 句式必须包含 {payload} 占位')
    }
})
