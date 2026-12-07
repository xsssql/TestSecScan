/**
 * scanResultStats.test.ts —— 「扫描结果面板」统计口径护栏（2026-09-22 新增）
 *
 * 用户反馈：同一任务
 *   任务列表徽章：危 1 / 高 538 / 中 10 / 低 7
 *   扫描结果面板：漏洞总数 56 / 高危 54 / 中危 2 / 低危 0
 * 「完全对不上」。
 *
 * 根因：面板只按**已加载的当前页**自算（首屏只拉一页），而任务列表按全表 COUNT(*)。
 * 本用例钉住修复后的契约：**优先用控制器/任务行的全量统计**，本地累计只做兜底。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  rankStatsForDisplay, totalOfStats, excludedOfStats, statsFromLoaded,
} from '../src/components/js/utils/scanResultStats.ts'

/** 控制器 dispatch/ScanVulnResult.go 下发的 VulnRankStats（Go 字段名） */
const CONTROLLER_STATS: any = {
  Critical: 1, High: 538, Medium: 10, Low: 7, False: 12, Ignore: 3, Fixed: 20,
}

/** 任务列表行上同一份统计（ApplyTaskVulnRankCounts 写入） */
const TASK_ROW: any = {
  TaskIde: 't-1', Critical: 1, High: 538, Medium: 10, Low: 7, False: 12, Ignore: 3, Fixed: 20,
}

test('权威统计优先：面板数字必须等于任务列表（538 而不是当前页的 54）', () => {
  const s: any = rankStatsForDisplay(CONTROLLER_STATS, TASK_ROW)
  assert.ok(s, '应当取到权威统计')
  assert.equal(s.high, 538, '高危必须是控制器全量统计的 538，不是已加载页的 54')
  assert.equal(s.critical, 1, '严重 1 必须在面板上可见（旧实现压根不显示这一档）')
  assert.equal(s.medium, 10)
  assert.equal(s.low, 7)
})

test('漏洞总数 = 危+高+中+低+已修复；误报/忽略不计入（与任务列表同式）', () => {
  const s: any = rankStatsForDisplay(CONTROLLER_STATS, null)
  assert.equal(totalOfStats(s), 1 + 538 + 10 + 7 + 20, '总数须含已修复、不含误报/忽略')
  assert.equal(excludedOfStats(s), 15, '误报 12 + 忽略 3 单独统计')
  assert.equal(totalOfStats(s) + excludedOfStats(s), 1 + 538 + 10 + 7 + 20 + 12 + 3,
    '总数 + 排除项 = 该任务在 scan_vuln_result 的全部行')
})

test('明细回包还没到时用任务行上的统计（同一口径，避免闪 0）', () => {
  const s: any = rankStatsForDisplay(undefined, TASK_ROW)
  assert.ok(s, '控制器统计缺失时应退回任务行')
  assert.equal(s.high, 538)
  // 控制器统计存在时优先用它
  const preferController: any = rankStatsForDisplay({ High: 7 }, TASK_ROW)
  assert.equal(preferController.high, 7, '控制器回包比任务行新，应优先')
})

test('两个来源都没有 → 返回 null（调用方显式退回本地兜底，而不是默默用当前页）', () => {
  assert.equal(rankStatsForDisplay(null, null), null)
  assert.equal(rankStatsForDisplay(undefined, undefined), null)
  assert.equal(rankStatsForDisplay({}, {}), null, '空对象不算统计')
  assert.equal(rankStatsForDisplay('x', 1), null, '非对象不算统计')
})

test('本地兜底只统计已加载明细（并明确这是"可能只覆盖当前页"的降级路径）', () => {
  // 模拟 ScanResult.vue 的 scanResults 树：域名 → 漏洞 → urls
  const loaded: any[] = [
    {
      domain: 'a.com',
      vulnerabilities: [
        { currentRank: '3', urls: [{}, {}, {}] },          // 高危 3 个 URL 实例
        { currentRank: 3, urls: [{}] },                     // 数字等级也要认
        { currentRank: '2', urls: [{}] },
        { currentRank: 'false', urls: [{}] },
        { currentRank: 'ignore', urls: [{}] },
        { currentRank: 'fixed', urls: [{}, {}] },
      ],
    },
  ]
  const s: any = statsFromLoaded(loaded)
  assert.equal(s.high, 4, '字符串/数字等级都要归到高危')
  assert.equal(s.medium, 1)
  assert.equal(s.false, 1)
  assert.equal(s.ignore, 1)
  assert.equal(s.fixed, 2)
  assert.equal(totalOfStats(s), 4 + 1 + 2, '兜底路径的总数同样按"含已修复"算')
})

test('无 urls 数组的漏洞按 1 条计（避免把已发现的漏洞统计成 0）', () => {
  const s: any = statsFromLoaded([{ vulnerabilities: [{ currentRank: '3' }] }])
  assert.equal(s.high, 1)
})
