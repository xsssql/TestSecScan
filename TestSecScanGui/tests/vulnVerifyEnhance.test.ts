/**
 * tests/vulnVerifyEnhance.test.ts —— 漏洞验证增强护栏（2026-11-07，CLAUDE.md 3.1001）
 *
 * 覆盖本轮四项增强的 GUI 侧接线：
 *   ① 验证结果弹窗按结论分色（存在=红 error / 已修复=绿 success）；
 *   ② 请求报文编辑链路（编辑→保存 SaveVulnRequestEdit→回包→重拉明细）；
 *   ③ 扫描结果树域名兜底（DomainName 空→URL 提取）。
 * （节点侧 Go/WASM/特权/DNSLog 的行为由 Go 单测与护栏覆盖，见 wasmApp/pluginVerify_test.go 等）
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

test('验证结果弹窗分色：漏洞仍存在=红色 error，已修复=绿色 success', () => {
    const src = read('../src/components/ScanResult.vue');
    const idx = src.indexOf('// 弹窗颜色按结论分色');
    assert.ok(idx >= 0, '缺少分色注释锚点');
    const block = src.slice(idx, idx + 700);
    assert.ok(block.includes('if (result.Found)'), '分色逻辑找不到 Found 分支');
    assert.ok(/\$alert\.error\(t\('VulnDetail\.Action\.VerifyVuln'\), t\('ScanResult\.Alert\.VerifyHit'/.test(block),
        '漏洞仍存在应用红色 error 弹窗（用户明确要求大红提示）');
    assert.ok(/\$alert\.success\(t\('VulnDetail\.Action\.VerifyVuln'\), t\('ScanResult\.Alert\.VerifyFixed'/.test(block),
        '已修复应用绿色 success 弹窗');
});

test('请求报文编辑链路接线完整（编辑→保存→回包→重拉明细）', () => {
    const panel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue');
    // 编辑入口仅第一个包 + 保存走 SaveVulnRequestEdit
    assert.ok(panel.includes('packIndex === 0 && !packetMissing'), '编辑入口应仅限第一个数据包');
    assert.ok(panel.includes("'SaveVulnRequestEdit'"), '保存未走 SaveVulnRequestEdit 通道');
    assert.ok(panel.includes("tcpBus.on('SaveVulnRequestEditResult'"), '未订阅保存回包');
    assert.ok(panel.includes("emit('reload-detail')"), '保存成功后未通知父组件重拉明细');
    // 语义：验证只用 Requests[0]，编辑报文为空不允许保存
    assert.ok(panel.includes('EmptyBody'), '缺少空报文保存拦截');

    const scan = read('../src/components/ScanResult.vue');
    assert.ok(scan.includes('@reload-detail="reloadVulnDetail"'), '父组件未接线 reload-detail');
    assert.ok(scan.includes('function reloadVulnDetail'), '缺少强制重拉函数（清缓存+重走 ensureVulnDetail）');
});

test('扫描结果树域名兜底（DomainName 空→URL 提取，插件漏洞不再"未知域名"）', () => {
    const src = read('../src/components/ScanResult.vue');
    const idx = src.indexOf('const domain = normDomainNode(');
    assert.ok(src.slice(idx, src.indexOf('\n', idx)).includes('v.DomainName || v.URL'),
        '树构建域名兜底缺失');
});
