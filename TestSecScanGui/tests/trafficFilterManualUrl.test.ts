/**
 * trafficFilterManualUrl.test.ts —— 「不显示无法访问」过滤器不得隐藏手动导入 URL（2026-10-23）
 *
 * 用户报障：新建 Web 任务用「添加URL」批量导入地址 → 保存 → 任务列表右键「编辑扫描任务」，
 * 「扫描URL」列表是空的。
 *
 * 根因：手动导入的 URL 在控制器侧没有真实抓包报文，IsRequestSuccess 是零值 false；
 * 编辑任务拉包后行的 IsRequestSuccess=false，被 GUI 默认勾选的「不显示无法访问」
 * （NotDisplayedFailedAccess）整批隐藏——纯手动 URL 的任务列表被滤空。
 *
 * 本用例钉住三条口径：
 *  1. 真实访问失败的被动流量行（有原始报文 + IsRequestSuccess=false）仍被隐藏；
 *  2. 手动导入行（无任何原始报文、IsRequestSuccess=false）**不**按"无法访问"隐藏；
 *  3. 手动导入行在显式标记 IsRequestSuccess=true 时（控制器新口径）照常显示。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { filterTraffic, hasCapturedPacket } from '../src/components/js/trafficFilter.ts'

// 与 NewWebTask.vue 的默认 FilterSettings 同口径：类型与状态全勾、
// 「不显示无法访问」默认开启（用户报障场景的实际配置）
const baseFilter = {
    NotDisplayedFailedAccess: true,
    js: true, xml: true, css: true, html: true,
    images: true, json: true, text: true, binary: true,
    success: true, redirect: true, clientError: true, serverError: true,
}

const manualRow = {
    Domain: 'http://a.com',
    URL: 'http://a.com/path',
    IdeTraffic: 'capHttp-xxxx',
    IsRequestSuccess: false, // 控制器零值（存量任务）
    RawRequestOriginal: '',
    RawResponseOriginal: '',
} as any

const failedTrafficRow = {
    Domain: 'http://a.com',
    URL: 'http://a.com/dead',
    IdeTraffic: 'capHttp-yyyy',
    IsRequestSuccess: false,
    RawRequestOriginal: 'GET /dead HTTP/1.1\r\nHost: a.com\r\n\r\n', // 真实抓包必有请求报文
    RawResponseOriginal: '',
} as any

test('手动导入的 URL（无报文）不得按「无法访问」隐藏', () => {
    assert.equal(hasCapturedPacket(manualRow), false, '无原始报文的行应判为"未访问"而非"访问失败"')
    assert.equal(filterTraffic(manualRow, [], baseFilter as any), true,
        '手动导入 URL 即使 IsRequestSuccess=false 也必须显示（编辑任务列表不能被滤空）')
})

test('真实访问失败的被动流量行仍被「不显示无法访问」隐藏', () => {
    assert.equal(hasCapturedPacket(failedTrafficRow), true, '有原始请求报文的行是真实流量')
    assert.equal(filterTraffic(failedTrafficRow, [], baseFilter as any), false,
        '访问失败的被动流量行应被隐藏（既有行为不变）')
})

test('手动导入行控制器新口径 IsRequestSuccess=true 照常显示；关闭过滤器时全部显示', () => {
    const okRow = { ...manualRow, IsRequestSuccess: true } as any
    assert.equal(filterTraffic(okRow, [], baseFilter as any), true)
    assert.equal(filterTraffic(failedTrafficRow, [], { ...baseFilter, NotDisplayedFailedAccess: false } as any), true,
        '过滤器关闭时不隐藏任何行')
})

// ───────────── 2026-10-24 遗留项：类型过滤不全勾时手动导入行不得被 MIME 分支隐藏 ─────────────

test('取消勾选任一类型时，手动导入行（无报文）仍显示', () => {
    // 真实场景：用户在过滤器里取消勾选「html」，手动 URL（ReqMIME/ResMIME 恒空）
    // 不能因此被 MIME 分类分支一并隐藏——类型过滤只对真实抓包流量有意义
    const partial = { ...baseFilter, html: false }
    assert.equal(filterTraffic(manualRow, [], partial as any), true,
        '手动导入行没有 MIME 元数据，类型过滤对它不生效')
})

test('取消勾选任一类型时，真实流量行（有报文）仍按 MIME 分类隐藏', () => {
    const partial = { ...baseFilter, html: false }
    // 有原始报文但 MIME 未分类的被动流量行：既有行为不变（未分类 → 隐藏）
    const unclassified = { ...failedTrafficRow, ReqMIME: '', ResMIME: '' } as any
    assert.equal(filterTraffic(unclassified, [], partial as any), false,
        '有报文的行照常走 MIME 分类（豁免只针对无报文的手动导入行）')
    // 有 MIME 且命中**仍勾选**类型的真实行照常显示（json 未被取消勾选）
    const jsonRow = { ...failedTrafficRow, IsRequestSuccess: true, ResMIME: 'application/json' } as any
    assert.equal(filterTraffic(jsonRow, [], partial as any), true)
    // MIME 命中被取消勾选类型的真实行照常隐藏（既有语义：text/html vs html=false）
    const htmlRow = { ...failedTrafficRow, IsRequestSuccess: true, ResMIME: 'text/html; charset=utf-8' } as any
    assert.equal(filterTraffic(htmlRow, [], partial as any), false)
})
