/**
 * tests/scanResultLoadMore.test.ts —— 「加载更多」不再卡死/能看出是否加载完（2026-10-21）
 *
 * 报障：左侧结果树漏洞多时底部有「加载更多(已加载 %d)」，点击后一直显示"加载中"，
 * 没有错误，也不知道左侧是否完整。
 *
 * 三个真因：
 *  1. 语言包用了 printf 的 `%d`，Vue 按 `{loaded}` 命名参数渲染 ⇒ 直接显示 `%d`；
 *  2. 控制器翻页仍走全量解析版 `GetTaskVulnDetailsPaged`，大结果集单页可能超时/出错后
 *     **直接 return 不回包**，GUI 没有超时兜底 ⇒ 永远 loading；
 *  3. GUI 下一页 Offset 用本页解析条数推进，控制器跳过坏行时会重复取同一段。
 *
 * 本文件把修复钉死：语言占位符、GUI 超时/错误/完成态、控制器 SQL 级翻页、错误回包。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8')
const readRepo = (rel: string) => readFileSync(join(GUI_ROOT, '..', rel), 'utf8')
const leaf = (pack: any, key: string): unknown =>
    key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)

const cnPack = JSON.parse(read('GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('GuiConfig/language/en.json'))
const panel = read('src/components/ScanResult.vue')
const controller = readRepo('TestSecController/dispatch/ScanVulnResult.go')
const controllerStruct = readRepo('TestSecController/config/ScanResult.go')
const clientStruct = readRepo('TestSecScanClient/confType/ScanResult.go')

// ───────────────── ① 语言占位符 ─────────────────

test('加载更多文案使用 {loaded}/{total} 命名参数，不得再出现 %d', () => {
    for (const [lang, pack] of [['cn', cnPack], ['en', enPack]] as const) {
        const btn = String(leaf(pack, 'ScanResult.LoadMore.Button'))
        assert.ok(btn.includes('{loaded}') && btn.includes('{total}'), `${lang} Button 必须带 {loaded}/{total}，实际 ${btn}`)
        assert.ok(!/%[dsv]/.test(btn), `${lang} Button 不得使用 printf 占位符，实际 ${btn}`)
        for (const key of ['Retry', 'Timeout', 'Failed', 'AllLoaded']) {
            assert.equal(typeof leaf(pack, `ScanResult.LoadMore.${key}`), 'string', `${lang} 缺少 LoadMore.${key}`)
        }
    }
})

// ───────────────── ② GUI：超时/错误/完成态 ─────────────────

test('GUI：下一页 Offset 用 nextPageOffset 按原始行推进', () => {
    assert.ok(panel.includes('nextPageOffset'), '必须引入 nextPageOffset')
    assert.match(panel, /nextRawOffset\.value\s*=\s*nextPageOffset\(/, 'nextRawOffset 必须由 nextPageOffset 计算')
    assert.ok(!/nextRawOffset\.value\s*=\s*\(Number\(resultData\.Offset\)\s*\|\|\s*0\)\s*\+\s*items\.length/.test(panel),
        '不得再用 items.length 推进（控制器会跳过坏行）')
})

test('GUI：加载更多有超时兜底、错误提示与重试入口', () => {
    assert.ok(panel.includes('LOAD_MORE_TIMEOUT_MS'), '必须有超时常量')
    assert.ok(panel.includes('resultLoadMoreError'), '必须有错误状态')
    assert.match(panel, /resultLoadingMore\.value\s*=\s*false[\s\S]{0,120}resultLoadMoreError\.value\s*=\s*t\('ScanResult\.LoadMore\.Timeout'\)/,
        '超时后必须解除 loading 并写入 Timeout 提示')
    assert.ok(panel.includes("$t('ScanResult.LoadMore.Retry')"), '出错后按钮必须显示"点击重试"')
    assert.ok(panel.includes("resultData.Error"), '必须处理控制器错误回包（解除 loading）')
    assert.ok(panel.includes('clearLoadMoreTimer'), '收到回包/刷新/卸载时必须清理定时器')
})

test('GUI：全部加载完成后显示明确状态', () => {
    assert.match(panel, /v-else-if="loadedVulns\.length"[\s\S]{0,200}ScanResult\.LoadMore\.AllLoaded/,
        '没有下一页时必须显示"已全部加载"，让用户知道左侧已完整')
    assert.ok(panel.includes("AllLoaded"), '缺少 AllLoaded 文案引用')
})

// ───────────────── ③ 控制器：SQL 级翻页 + 错误回包 ─────────────────

test('控制器：翻页与首屏都只解析页内行，首屏统计走 SQL 聚合', () => {
    assert.ok(controller.includes('GetTaskVulnDetailsPage('), '必须使用 SQL 级分页函数')
    assert.match(controller, /if\s+search\.Offset\s*>\s*0\s*\{[\s\S]{0,400}GetTaskVulnDetailsPage\(/,
        'Offset>0 分支必须走 GetTaskVulnDetailsPage')
    // 2026-10-23：首屏不再用 GetTaskVulnDetailsPaged（会把该任务全量 JsonText 解析一遍，O(N)），
    // 改为分页读取 + SQL GROUP BY 统计。
    assert.match(controller, /GetTaskVulnDetailsPage\(search\.TaskIde,\s*0,\s*search\.Limit/,
        '首屏也必须走 GetTaskVulnDetailsPage（只解析页内行）')
    assert.doesNotMatch(controller, /GetTaskVulnDetailsPaged\(/,
        '不得再调用 GetTaskVulnDetailsPaged（O(N) 全量解析，已由 SQL 聚合替代）')
    assert.match(controller, /GetTaskVulnRankStatsFromDB\(search\.TaskIde\)/, '首屏等级统计必须走 SQL 聚合')
    assert.match(controller, /GetTaskVulnDomainCounts\(search\.TaskIde\)/, '首屏域名分组必须走 SQL 聚合')
})

test('控制器：查询失败也回包，避免 GUI 永远 loading', () => {
    assert.ok(controller.includes('sendTaskScanResultError'), '必须有错误回包函数')
    assert.match(controller, /sendTaskScanResultError\(conn,\s*tcpData,\s*search\.TaskIde,\s*perr\)/,
        '分页查询失败时必须调用错误回包')
    assert.ok(controllerStruct.includes('Error string `json:"Error,omitempty"`'), '控制器 TaskScanResult 必须带 Error')
    assert.ok(clientStruct.includes('Error string `json:"Error,omitempty"`'), '节点镜像 TaskScanResult 必须带 Error')
})
