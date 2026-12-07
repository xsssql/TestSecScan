/**
 * tests/vulnListNav.test.ts —— 「上一个/下一个漏洞」与左侧树选中态护栏（2026-10-21）
 *
 * 用户口径：
 *  1. 漏洞详情工具栏（Hex 后方）要有上一个/下一个漏洞按钮，与"上一个/下一个包"分开；
 *  2. 切换漏洞只刷新内容，**不自动切换**顶部「任务详情/漏洞详情」或内部页签；
 *  3. 左侧结果树必须始终能看出当前正在查看哪条漏洞（选中高亮）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
    flattenVulnNodes, findVulnNodeIndex,
    flattenUrlNodes, findUrlNodeIndex,
    stepVulnIndex,
} from '../src/components/js/utils/vulnListNav.ts'
import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))
const leaf = (pack: any, key: string): unknown =>
    key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)

// ───────────────── ① 漏洞序列 ─────────────────

const tree = [
    { domain: 'a.com', vulnerabilities: [{ name: 'v1', vulnHash: 'h1', urls: [] }, { name: 'v2', vulnHash: 'h2', urls: [] }] },
    { domain: 'b.com', vulnerabilities: [{ name: 'v3', vulnHash: 'h3', urls: [] }] },
]

test('flattenVulnNodes：按树顺序（域名 → 漏洞）扁平化', () => {
    const list = flattenVulnNodes(tree)
    assert.deepEqual(list.map((x) => x.vuln.name), ['v1', 'v2', 'v3'])
    assert.deepEqual(list.map((x) => x.domain), ['a.com', 'a.com', 'b.com'])
    assert.deepEqual(flattenVulnNodes([]), [])
})

test('flattenVulnNodes 支持可见性判定：导航只取过滤后可见的漏洞（2026-10-21）', () => {
    const list = flattenVulnNodes(tree, (v: any) => v.name !== 'v2')
    assert.deepEqual(list.map((x) => x.vuln.name), ['v1', 'v3'], '被过滤的漏洞不能进入导航序列')
    assert.deepEqual(flattenVulnNodes(tree, () => false), [], '全部不可见时序列为空')
})

test('findVulnNodeIndex：对象身份优先，树重建后用 vulnHash / name 兜底', () => {
    const list = flattenVulnNodes(tree)
    assert.equal(findVulnNodeIndex(list, tree[0].vulnerabilities[1]), 1)
    // 模拟树重建：对象变了，vulnHash 不变
    assert.equal(findVulnNodeIndex(list, { name: 'v2', vulnHash: 'h2' }), 1)
    // 老数据没有 vulnHash：按 name
    assert.equal(findVulnNodeIndex(list, { name: 'v3' }), 2)
    assert.equal(findVulnNodeIndex(list, null), -1)
    assert.equal(findVulnNodeIndex([], { name: 'x' }), -1)
})

test('stepVulnIndex：边界与"尚未选中时向后一步落到第一条"', () => {
    assert.equal(stepVulnIndex(-1, 1, 3), 0)
    assert.equal(stepVulnIndex(-1, -1, 3), -1)
    assert.equal(stepVulnIndex(0, -1, 3), -1)
    assert.equal(stepVulnIndex(0, 1, 3), 1)
    assert.equal(stepVulnIndex(2, 1, 3), -1)
    assert.equal(stepVulnIndex(0, 1, 0), -1)
})

// ───────────────── ①b URL 级导航（2026-10-21 用户口径）─────────────────
// "一个漏洞名称里面包含两个漏洞URL地址，这个是两个漏洞" ⇒ 切换粒度是 URL。

const urlTree = [
    {
        domain: 'a.com',
        vulnerabilities: [
            {
                name: 'v1', vulnHash: 'h1',
                urls: [
                    { _nodeKey: 'a|v1|u1', url: 'https://a.com/1' },
                    { _nodeKey: 'a|v1|u2', url: 'https://a.com/2' },
                ],
            },
            { name: 'v2', vulnHash: 'h2', urls: [{ _nodeKey: 'a|v2|u1', url: 'https://a.com/3' }] },
        ],
    },
    { domain: 'b.com', vulnerabilities: [{ name: 'v3', vulnHash: 'h3', urls: [{ _nodeKey: 'b|v3|u1', url: 'https://b.com/1' }] }] },
]

test('flattenUrlNodes：按 URL 扁平化，同一漏洞名称下的两个 URL 算两个切换项', () => {
    const list = flattenUrlNodes(urlTree)
    assert.deepEqual(list.map((x) => x.vuln.name), ['v1', 'v1', 'v2', 'v3'])
    assert.deepEqual(list.map((x) => x.url._nodeKey), ['a|v1|u1', 'a|v1|u2', 'a|v2|u1', 'b|v3|u1'])
    assert.deepEqual(list.map((x) => x.domain), ['a.com', 'a.com', 'a.com', 'b.com'])
    assert.deepEqual(flattenUrlNodes([]), [])
})

test('flattenUrlNodes：只纳入过滤后可见的 URL（与左侧树共用索引）', () => {
    // 模拟过滤：v1 只剩第 2 条，v2 全部被过滤，v3 保留
    const visible: Record<string, any[]> = {
        v1: [urlTree[0].vulnerabilities[0].urls[1]],
        v2: [],
        v3: [urlTree[1].vulnerabilities[0].urls[0]],
    }
    const list = flattenUrlNodes(urlTree, (v: any) => visible[v.name] || [])
    assert.deepEqual(list.map((x) => x.url._nodeKey), ['a|v1|u2', 'b|v3|u1'])
})

test('findUrlNodeIndex：URL 身份/唯一键优先，只有漏洞时落到其第一条 URL', () => {
    const list = flattenUrlNodes(urlTree)
    const v1 = urlTree[0].vulnerabilities[0]
    const v2 = urlTree[0].vulnerabilities[1]

    assert.equal(findUrlNodeIndex(list, v1.urls[1], v1), 1, '同一漏洞第二条 URL 必须是第 2 项')
    // 树重建：对象变了，_nodeKey 不变
    assert.equal(findUrlNodeIndex(list, { _nodeKey: 'a|v1|u2', url: 'https://a.com/2' }, v1), 1)
    // 只选中漏洞：落到该漏洞第一条 URL
    assert.equal(findUrlNodeIndex(list, null, v2), 2)
    assert.equal(findUrlNodeIndex(list, null, null), -1, '没有选中项时返回 -1')
})

test('findUrlNodeIndex：旧数据无唯一键时按 父漏洞 + URL 文本 定位，避免串到别的漏洞', () => {
    const shared = 'https://same.example/path'
    const tree = [
        { domain: 'x.com', vulnerabilities: [{ name: 'a', vulnHash: 'ha', urls: [{ url: shared }] }] },
        { domain: 'x.com', vulnerabilities: [{ name: 'b', vulnHash: 'hb', urls: [{ url: shared }] }] },
    ]
    const list = flattenUrlNodes(tree)
    const b = tree[1].vulnerabilities[0]
    assert.equal(findUrlNodeIndex(list, b.urls[0], b), 1, '同 URL 文本必须按父漏洞区分')
})

// ───────────────── ② 切换漏洞不切 tab ─────────────────

const scanResult = read('../src/components/ScanResult.vue')
const treePanel = read('../src/components/subcomponent/ScanResult/ScanTreePanel.vue')
const detailPanel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue')

test('selectUrl 只更新选中数据，不强制切 mainTab / activeTab', () => {
    const m = scanResult.match(/const selectUrl = \([\s\S]*?\n\}/)
    assert.ok(m, '未找到 selectUrl 定义')
    const body = m![0]
    assert.ok(!/mainTab\.value\s*=/.test(body), 'selectUrl 不得强制 mainTab（否则从任务详情会被拽回漏洞详情）')
    assert.ok(!/activeTab\.value\s*=/.test(body), 'selectUrl 不得重置 activeTab（否则用户选的请求/响应页签会被换掉）')
    assert.ok(body.includes('selectedVulnerability.value = vulnerability'), 'selectUrl 仍必须更新选中漏洞')
})

test('切换漏洞入口与序列纯函数已接线（URL 级）', () => {
    assert.ok(scanResult.includes('flattenUrlNodes(scanResults.value,'),
        '必须用 flattenUrlNodes 构造 URL 级切换序列')
    assert.ok(scanResult.includes('visibleUrlsOf(filterIndex.value, v)'),
        '导航序列必须与左侧树共用过滤索引（只纳入可见 URL）')
    assert.ok(scanResult.includes('findUrlNodeIndex(flatUrlNodes.value, selectedUrl.value, selectedVulnerability.value)'),
        '当前索引必须按选中 URL 定位（同一漏洞下第二个 URL 要能对上）')
    assert.ok(scanResult.includes('selectUrl(item.url, item.vuln)'),
        '切换时必须直接选中对应的 URL（而不是漏洞名称下的第一条）')
    assert.ok(scanResult.includes('prevVulnerability') && scanResult.includes('nextVulnerability'),
        '父组件必须提供上一个/下一个漏洞处理函数')
    assert.ok(scanResult.includes(':can-prev-vuln="canPrevVuln"') && scanResult.includes(':can-next-vuln="canNextVuln"'),
        '漏洞导航可用性必须传给详情面板')
    assert.ok(scanResult.includes(':vuln-total="flatUrlNodes.length"'),
        '计数器必须按 URL 总数（不是漏洞名称数）')
    assert.ok(scanResult.includes(':selected-vulnerability="selectedVulnerability"'),
        '左侧树必须拿到当前选中漏洞（高亮用）')
    // 过滤条件已上移到父组件：树渲染与导航必须吃同一份状态
    assert.ok(scanResult.includes(':active-filters="activeFilters"'),
        '父组件必须把过滤条件传给左侧树')
    assert.ok(scanResult.includes('@update:active-filters="activeFilters = $event"'),
        '左侧树的过滤变更必须回写父组件（导航序列随之更新）')
})

// ───────────────── ③ 左侧树高亮 ─────────────────

test('结果树：漏洞/URL 选中态与展开逻辑', () => {
    assert.ok(treePanel.includes('selectedVulnerability: any'), '树组件必须接收当前选中漏洞')
    assert.ok(treePanel.includes('vuln-node-active'), '漏洞节点必须有选中态 class')
    assert.ok(treePanel.includes('.vuln-node.vuln-node-active'), '漏洞节点选中态必须有可见样式')
    assert.ok(treePanel.includes('isUrlSelected'), 'URL 选中态不能只比对象身份（树重建后会丢高亮）')
    assert.ok(treePanel.includes('.url-node.active'), 'URL 节点必须有选中态样式')
    assert.ok(treePanel.includes('onVulnNodeClick'), '点击漏洞节点应能选中其 URL（否则右侧在看什么左侧看不出来）')
    assert.ok(scanResult.includes('resyncSelection'), '树重建后必须把选中项重绑到新对象')
})

// ───────────────── ④ 工具栏按钮与语言包 ─────────────────

test('漏洞详情工具栏：Hex 后方的上一个/下一个漏洞按钮', () => {
    for (const s of ['prev-vuln', 'next-vuln', 'VulnDetail.Packet.PrevVuln', 'VulnDetail.Packet.NextVuln']) {
        assert.ok(detailPanel.includes(s), `详情面板缺少 ${s}`)
    }
    const iHex = detailPanel.indexOf("toggleHex")
    const iVulnNav = detailPanel.indexOf('vuln-nav-btns')
    const iPackNav = detailPanel.indexOf('class="nav-btns"')
    assert.ok(iHex > 0 && iVulnNav > iHex && iPackNav > iVulnNav,
        '顺序必须是 Hex → 漏洞导航 → 包导航')
})

test('语言包：漏洞导航文案中英齐备且指纹一致', () => {
    for (const key of [
        'VulnDetail.Packet.VulnNavLabel', 'VulnDetail.Packet.PrevVuln',
        'VulnDetail.Packet.NextVuln', 'VulnDetail.Packet.PackLabel',
    ]) {
        assert.equal(typeof leaf(cnPack, key), 'string', `缺中文文案 ${key}`)
        assert.equal(typeof leaf(enPack, key), 'string', `缺英文文案 ${key}`)
    }
    assert.equal(cnPack._packVersion, packFingerprint(cnPack), 'cn 包指纹')
    assert.equal(enPack._packVersion, packFingerprint(enPack), 'en 包指纹')
})
