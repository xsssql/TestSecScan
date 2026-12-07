/**
 * 扫描结果左侧树选中态护栏（2026-10-21）
 *
 * 用户口径：
 *  - 点击哪个漏洞/URL，只高亮那一个；
 *  - 不要连带高亮上级父节点（点 URL 不点亮漏洞节点，点漏洞不点亮域名）；
 *  - 两条漏洞 URL 文本完全一样时，不能看起来两条都被选中。
 *
 * 旧实现：URL 选中只比 `cur.url === urlData.url`，且点 URL 会把 selectedVulnerability
 * 指到父漏洞 ⇒ 同 URL 多实例同时高亮 + 父节点一起亮。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
    sameVulnNode,
    sameUrlNode,
    isVulnNodeActive,
    isUrlNodeActive,
} from '../src/components/js/utils/vulnTreeSelection.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const scanResult = read('../src/components/ScanResult.vue')
const treePanel = read('../src/components/subcomponent/ScanResult/ScanTreePanel.vue')

test('同 URL 文本、不同 _nodeKey：只有被点的那一条高亮', () => {
    const vuln = { _nodeKey: 'd|h1', name: 'SQL 注入', urls: [] }
    const a = { _nodeKey: 'd|h1|/abc/1|cap-a|poc|0', url: '/abc/1' }
    const b = { _nodeKey: 'd|h1|/abc/1|cap-b|poc|1', url: '/abc/1' }

    assert.equal(sameUrlNode(a, b), false, '不同唯一键的 URL 实例不能视为同一条')
    assert.equal(isUrlNodeActive(a, vuln, a, vuln, 'url'), true, '被点的 URL 应高亮')
    assert.equal(isUrlNodeActive(b, vuln, a, vuln, 'url'), false, '同 URL 文本的另一条不能一起高亮')
})

test('选中 kind 互斥：点 URL 不亮父漏洞，点漏洞不亮 URL', () => {
    const vuln = { _nodeKey: 'd|h1', name: 'SQL 注入' }
    const url = { _nodeKey: 'd|h1|/x|cap|poc|0', url: '/x' }

    assert.equal(isUrlNodeActive(url, vuln, url, vuln, 'url'), true, 'URL 选中态应生效')
    assert.equal(isVulnNodeActive(vuln, vuln, 'url'), false, '点 URL 时父漏洞节点不得高亮')
    assert.equal(isVulnNodeActive(vuln, vuln, 'vuln'), true, '点漏洞节点时该节点高亮')
    assert.equal(isUrlNodeActive(url, vuln, url, vuln, 'vuln'), false, '点漏洞节点时 URL 子节点不得高亮')
})

test('同名漏洞跨域名：_nodeKey 不同不能同时高亮；有 vulnHash 时按 hash 认亲', () => {
    const a = { _nodeKey: 'a.com|h1', name: 'SQL 注入' }
    const b = { _nodeKey: 'b.com|h1', name: 'SQL 注入' }
    assert.equal(sameVulnNode(a, b), false, '同名但不同域名/唯一键的漏洞不能同时高亮')

    // 树重建/分页顺序变化导致键重算：有 vulnHash 时应仍认作同一个漏洞
    const rebuilt = { _nodeKey: 'a.com|h1|v2', name: 'SQL 注入', vulnHash: 'h1' }
    const old = { _nodeKey: 'a.com|h1|v1', name: 'SQL 注入', vulnHash: 'h1' }
    assert.equal(sameVulnNode(old, rebuilt), true, '键变化但 vulnHash 相同应保持选中')
})

test('接线：建树生成唯一键、树组件按唯一键渲染与判定、父组件传 selectionKind', () => {
    // 建树：漏洞节点 + URL 节点都要有 _nodeKey；URL 的 v-for key 用它
    // （2026-10-31 组件归组：vulnNodeKey 改为 let——主机漏洞按组件节点键复用同一变量）
    assert.ok(/(let|const) vulnNodeKey/.test(scanResult), '建树未生成漏洞节点唯一键')
    assert.ok(scanResult.includes('_nodeKey: vulnNodeKey'), '漏洞节点未写入 _nodeKey')
    assert.ok(scanResult.includes('const urlBase ='), '建树未生成 URL 节点唯一键')
    assert.ok(scanResult.includes('_nodeKey: `${urlBase}|${urlSeq}`'), 'URL 节点未写入 _nodeKey')

    assert.ok(treePanel.includes(':key="urlData._nodeKey || urlData.url"'), 'URL 列表 key 必须优先用唯一键')
    assert.ok(treePanel.includes("from '@/components/js/utils/vulnTreeSelection'"), '树组件必须走统一选中态判定')
    assert.ok(treePanel.includes('isUrlNodeActive(') && treePanel.includes('isVulnNodeActive('),
        '树组件必须分别判定 URL / 漏洞节点高亮')
    // 2026-10-21：点击漏洞节点时同时带上「过滤后仍可见的 URL」——父组件选中的 URL
    // 不能是左侧树已被状态过滤隐藏的那一条。
    assert.ok(treePanel.includes("emit('select-vuln', vuln, visibleUrlsFor(vuln))"),
        '点击漏洞节点必须单独上报 select-vuln，并携带过滤后的可见 URL 列表')

    assert.ok(scanResult.includes(':selection-kind="selectionKind"'), '父组件必须把选中层传给树')
    assert.ok(scanResult.includes('@select-vuln="selectVulnerabilityNode"'), '父组件必须处理 select-vuln')
    assert.ok(scanResult.includes('selectionKind.value = \'url\''), '点 URL 时选中层应为 url')
    assert.ok(scanResult.includes('selectionKind.value = \'vuln\''), '点漏洞时选中层应为 vuln')
    assert.ok(scanResult.includes('_nodeKey && x._nodeKey'), '树重建后的选中重绑必须优先按唯一键找回')
})
