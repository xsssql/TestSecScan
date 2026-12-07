/**
 * tests/vulnMetaLabels.test.ts —— 漏洞详情元信息的枚举文案与置信度口径（2026-10-16）
 *
 * 用户报障三件事，都属于"错了不报错、只是显示得不对"：
 *  1. **置信度恒 N/A**：GUI 侧从未把 `v.Confidence` 映射进 urlData（详情面板读 `selectedUrlData.confidence`）
 *     —— 后端其实一直有值（内置 yaml 模板 100% 填了 Confidence），纯粹是映射缺失；
 *  2. 元信息要加「模版类型」与「来源」，且**与上面那行（漏洞URL/CVE/CVSS）对齐**：
 *     原先两行是独立 flex + 竖分隔线，各 item 宽度按内容走，行与行之间没有共享列轨道；
 *  3. 模版类型还是右键「编辑漏洞模版」的分流依据（yaml→漏洞配置 / go→Go模板 / wasm→WASM模板）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
    POC_TYPE_LABEL_KEYS,
    SOURCE_TAG_LABEL_KEYS,
    confidenceText,
    normPocType,
    normSourceTag,
    pocTypeText,
    sourceTagText,
} from '../src/components/js/utils/vulnMetaLabels.ts'
import { cnOf } from './helpers/i18nTest.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

const leaf = (pack: any, key: string) => key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)
const t = (k: string) => cnOf(k)

// ───────────────── ① 置信度展示口径 ─────────────────

test('置信度：0/缺省显示 N/A（后端语义 0=未知），有值显示百分比', () => {
    assert.equal(confidenceText(0), 'N/A')
    assert.equal(confidenceText(undefined), 'N/A')
    assert.equal(confidenceText(null), 'N/A')
    assert.equal(confidenceText(''), 'N/A')
    assert.equal(confidenceText(80), '80%')
    assert.equal(confidenceText('75'), '75%')
    assert.equal(confidenceText(120), '100%', '超过 100 夹到 100（防御脏数据）')
    assert.equal(confidenceText(66.7), '66%', '取整，不显示小数')
})

test('置信度映射必须存在（此前整条缺失 = 恒 N/A 的根因）', () => {
    const src = read('../src/components/ScanResult.vue')
    assert.ok(/confidence:\s*Number\(v\.Confidence\) > 0 \? Number\(v\.Confidence\) : null/.test(src),
        'ScanResult.vue 必须把 v.Confidence 映射为 confidence（0 归一为 null 以免显示 0%）')
    const panel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue')
    assert.ok(panel.includes('confidenceText(selectedUrlData.confidence)'),
        '详情面板必须走 confidenceText（统一 N/A 口径）')
    assert.ok(!/confidence != null \? selectedUrlData\.confidence \+ '%'/.test(panel),
        '不得再用旧的行内表达式（0 会显示成 0%）')
})

// ───────────────── ② 模版类型 ─────────────────

test('模版类型映射：yaml/go/wasm/插件 各自有词条，未知取值原样显示', () => {
    assert.equal(pocTypeText('go', t), cnOf('VulnDetail.PocType.Go'))
    assert.equal(pocTypeText('wasm', t), cnOf('VulnDetail.PocType.Wasm'))
    assert.equal(pocTypeText('Plugin', t), cnOf('VulnDetail.PocType.Plugin'), '大小写不敏感')
    assert.equal(pocTypeText('', t), cnOf('VulnDetail.PocType.Yaml'), '空值 = yaml（历史模板不写该字段）')
    assert.equal(pocTypeText('something-new', t), 'something-new', '未知类型原样显示（不吞数据）')
    assert.equal(normPocType(null), 'yaml')
})

test('模版类型词条在 cn/en 齐备', () => {
    for (const key of Object.values(POC_TYPE_LABEL_KEYS)) {
        assert.equal(typeof leaf(cnPack, key), 'string', `缺中文 ${key}`)
        assert.equal(typeof leaf(enPack, key), 'string', `缺英文 ${key}`)
    }
})

// ───────────────── ③ 发现来源 ─────────────────

test('来源映射：短代码与历史中文值都归一，文案与树上来源胶囊同一套词条', () => {
    assert.equal(sourceTagText('poc', t), cnOf('WebScanResult.SrcTagPoc'))
    assert.equal(sourceTagText('ai-audit', t), cnOf('WebScanResult.SrcTagAiAudit'))
    assert.equal(sourceTagText('ai-pentest', t), cnOf('WebScanResult.SrcTagAiPentest'))
    assert.equal(sourceTagText('AI代码审计POC', t), cnOf('WebScanResult.SrcTagAiAudit'), '历史中文值兼容')
    assert.equal(sourceTagText('', t), '', '空值返回空串，由调用方显示 N/A')
    assert.equal(normSourceTag('  扫描节点POC '), 'poc')
    // 与 ScanTreePanel 里的来源胶囊共用同一批键（避免同一件事两种叫法）
    const tree = read('../src/components/subcomponent/ScanResult/ScanTreePanel.vue')
    for (const key of Object.values(SOURCE_TAG_LABEL_KEYS)) {
        assert.ok(tree.includes(key), `${key} 必须与树面板的来源胶囊同源（树面板里找不到该键）`)
    }
})

// ───────────────── ④ 元信息网格与接线 ─────────────────

test('元信息改成四列网格（与第一行的 漏洞URL/CVE/CVSS 对齐）', () => {
    const panel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue')
    assert.ok(/\.vuln-meta-bars\s*\{[^}]*display:\s*grid/.test(panel),
        '元信息容器必须是 grid（flex 下两行没有共享列轨道，永远对不齐）')
    assert.ok(/grid-template-columns:\s*repeat\(4,\s*minmax\(0,\s*1fr\)\)/.test(panel),
        '必须是四列等宽轨道（minmax(0,1fr) 防长文本撑破列宽）')
    assert.ok(/\.meta-item-url\s*\{[^}]*grid-column:\s*span 2/.test(panel), '漏洞URL 占两列')
    assert.ok(/\.meta-item-fp\s*\{[^}]*grid-column:\s*1 \/ -1/.test(panel), '匹配指纹整行（值可能很长）')
    assert.ok(!panel.includes('meta-divider'), '竖分隔线随 flex 布局一起移除（网格不需要）')
})

test('元信息接线：新增「模版类型」「来源」两项 + pocType 映射', () => {
    const panel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue')
    for (const key of ['VulnDetail.Field.PocType', 'VulnDetail.Field.Source', 'VulnDetail.Hint.PocType']) {
        assert.ok(panel.includes(key), `详情面板缺少 ${key}`)
    }
    assert.ok(panel.includes('pocTypeLabel') && panel.includes('sourceTagLabel'), '两项必须走映射后的文案')
    const src = read('../src/components/ScanResult.vue')
    assert.ok(/pocType:\s*String\(v\.PocType \|\| ''\)/.test(src), 'ScanResult.vue 必须映射 pocType')
})
