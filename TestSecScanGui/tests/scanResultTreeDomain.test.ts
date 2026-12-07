/**
 * tests/scanResultTreeDomain.test.ts —— 扫描结果树"未知域名"兜底护栏（2026-11-07，CLAUDE.md 3.999）
 *
 * 由来（真机报障）：sqlmap 等插件上报的漏洞 DomainName 为空，扫描结果左侧树落成"未知域名"，
 * 而右侧问题描述面板的漏洞 URL 能显示完整地址（同一记录的两个口径不一致）。
 * 修复：树构建域名归一时 DomainName 为空则用 normDomainNode(URL) 兜底（去协议/路径，
 * 保留 host:端口），与右侧面板口径一致。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const src = readFileSync(p('../src/components/ScanResult.vue'), 'utf8');

test('扫描结果树：DomainName 为空时从漏洞 URL 兜底提取域名（与右侧面板口径一致）', () => {
    const idx = src.indexOf('const domain = normDomainNode(');
    assert.ok(idx >= 0, '树构建未找到域名归一调用');
    const line = src.slice(idx, src.indexOf('\n', idx));
    assert.ok(line.includes('v.DomainName || v.URL'),
        '树构建域名兜底缺失（DomainName 为空的插件漏洞会落成"未知域名"）');
});
