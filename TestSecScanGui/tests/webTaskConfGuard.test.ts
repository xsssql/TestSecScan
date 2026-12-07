/**
 * webTaskConfGuard.test.ts —— 控制器「新建任务配置」回包的爬虫字段防覆盖守卫（2026-10-24）
 *
 * 用户报障：新建任务勾选「启用自动化爬虫」、任务跑完也没有任何爬取结果。
 * 根因：扫描节点上线/重连时控制器主动推送新建任务默认配置（TaskIde 为空），
 * GUI webScanTaskDefConf 用 Object.assign 全量覆盖本地——回包里漏设默认值的爬虫字段
 * （零值 EnableAutoCrawl=false / AutoCrawlDepth=0）把用户已勾选的开关抹掉。
 * 库中任务 AutoCrawlDepth=0 即覆盖痕迹（GUI 任何本地路径都产生不了 0）。
 *
 * 本用例钉住守卫的取舍边界。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
    guardIncomingAutoCrawlFields,
    normalizeAutoCrawlDepth,
    AUTO_CRAWL_DEPTH_DEFAULT,
} from '../src/components/js/utils/webTaskConfGuard.ts'

test('零值回包不覆盖用户已勾选的爬虫开关与深度（删键 = 保留本地）', () => {
    const incoming = { EnableAutoCrawl: false, HostPortCrawl: false, AutoCrawlDepth: 0, TaskName: 'x' }
    guardIncomingAutoCrawlFields(incoming)
    assert.equal('EnableAutoCrawl' in incoming, false, '回包 false 是零值噪音，必须删键保留本地勾选')
    assert.equal('HostPortCrawl' in incoming, false, '主机端口爬虫开关同理，必须删键保留本地勾选')
    assert.equal('AutoCrawlDepth' in incoming, false, '回包深度 0 是零值噪音，必须删键保留本地深度')
    assert.equal(incoming.TaskName, 'x', '无关字段不受影响')
})

test('回包 true（模板延续）照常应用；合法深度（1-10）照常应用', () => {
    const incoming = { EnableAutoCrawl: true, HostPortCrawl: true, AutoCrawlDepth: 5 }
    guardIncomingAutoCrawlFields(incoming)
    assert.equal(incoming.EnableAutoCrawl, true)
    assert.equal(incoming.HostPortCrawl, true)
    assert.equal(incoming.AutoCrawlDepth, 5)
})

test('空回包/非对象安全', () => {
    assert.doesNotThrow(() => guardIncomingAutoCrawlFields(null))
    assert.doesNotThrow(() => guardIncomingAutoCrawlFields(undefined))
    assert.doesNotThrow(() => guardIncomingAutoCrawlFields({} as Record<string, unknown>))
})

test('normalizeAutoCrawlDepth：存量非法值回落默认 3，合法值收进 1-10', () => {
    assert.equal(normalizeAutoCrawlDepth(0), AUTO_CRAWL_DEPTH_DEFAULT, '历史被覆盖的存量 0 必须回落 3')
    assert.equal(normalizeAutoCrawlDepth(-2), AUTO_CRAWL_DEPTH_DEFAULT)
    assert.equal(normalizeAutoCrawlDepth(Number.NaN), AUTO_CRAWL_DEPTH_DEFAULT)
    assert.equal(normalizeAutoCrawlDepth(3), 3)
    assert.equal(normalizeAutoCrawlDepth(5.9), 5, '小数向下取整')
    assert.equal(normalizeAutoCrawlDepth(99), 10, '超上限收 10')
})
