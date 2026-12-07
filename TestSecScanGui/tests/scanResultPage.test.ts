/**
 * tests/scanResultPage.test.ts —— 扫描结果分页合并护栏（2026-09-19 新增）
 *
 * 为什么必须有：分页最容易出的错是**静默丢数据**（去重键用错、乱序页覆盖、越界页把列表清空），
 * 而这类错在界面上表现为"少了几个漏洞"，很难被发现。这里把纯函数钉死。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
    mergeVulnPage,
    hasMorePage,
    nextOffset,
    nextPageOffset,
    vulnKey,
    SCAN_RESULT_PAGE_SIZE,
} from '../src/components/js/utils/scanResultPage.ts';

const v = (hash: string, extra: any = {}) => ({ VulnHash: hash, VulnName: `漏洞-${hash}`, ...extra });

test('合并：新项追加在后，已有项位置不变（避免树在用户眼前跳动）', () => {
    const loaded = [v('a'), v('b')];
    const merged = mergeVulnPage(loaded, [v('c'), v('d')]);
    assert.deepEqual(merged.map(vulnKey), ['a', 'b', 'c', 'd']);
    assert.deepEqual(loaded.map(vulnKey), ['a', 'b'], '不得修改入参');
});

test('合并：同一 VulnHash 重复到达时用新数据覆盖且位置不变（AI 验证标签回写场景）', () => {
    const loaded = [v('a', { aiVerifyTag: '' }), v('b')];
    const merged = mergeVulnPage(loaded, [v('a', { aiVerifyTag: 'AI验证误报' })]);
    assert.deepEqual(merged.map(vulnKey), ['a', 'b'], '位置必须保持不变');
    assert.equal(merged[0].aiVerifyTag, 'AI验证误报', '新数据应覆盖旧值');
    assert.equal(merged[0].VulnName, '漏洞-a', '未提供的字段应保留');
});

test('合并：乱序页/重复页不会丢项也不会重复', () => {
    let acc = mergeVulnPage([], [v('a'), v('b'), v('c')]);
    // 重复拉同一页（例如用户连点"加载更多"）
    acc = mergeVulnPage(acc, [v('a'), v('b'), v('c')]);
    assert.deepEqual(acc.map(vulnKey), ['a', 'b', 'c']);
    // 乱序到达的下一页
    acc = mergeVulnPage(acc, [v('e'), v('d')]);
    assert.deepEqual(acc.map(vulnKey), ['a', 'b', 'c', 'e', 'd']);
    assert.equal(acc.length, 5);
});

test('合并：空页/非法输入不改变已有数据', () => {
    const loaded = [v('a')];
    assert.deepEqual(mergeVulnPage(loaded, []).map(vulnKey), ['a']);
    assert.deepEqual(mergeVulnPage(loaded, null as any).map(vulnKey), ['a']);
    assert.deepEqual(mergeVulnPage(null as any, [v('b')]).map(vulnKey), ['b']);
});

test('合并：无键项不丢弃（宁可多显示也不静默丢数据）', () => {
    const merged = mergeVulnPage([v('a')], [{ VulnName: '没有 hash 的项' }]);
    assert.equal(merged.length, 2);
    assert.equal(merged[1].VulnName, '没有 hash 的项');
});

test('vulnKey 优先用 VulnHash，回退 VulnIde', () => {
    assert.equal(vulnKey({ VulnHash: 'h', VulnIde: 'i' }), 'h');
    assert.equal(vulnKey({ VulnIde: 'i' }), 'i');
    assert.equal(vulnKey({}), '');
    assert.equal(vulnKey(null), '');
});

test('翻页判定：Total 为 0/缺失时不再请求下一页', () => {
    assert.equal(hasMorePage(0, 100), true);
    assert.equal(hasMorePage(100, 100), false, '已加载等于总数即到底');
    assert.equal(hasMorePage(0, 0), false);
    assert.equal(hasMorePage(0, NaN), false);
    // 下一页的 Offset 用**实际已加载条数**（去重后可能小于累加的 Limit）
    assert.equal(nextOffset(0), 0);
    assert.equal(nextOffset(500), 500);
    assert.equal(nextOffset(499), 499, '去重导致少一条时必须按实际长度请求，否则会漏一条');
});

test('页大小常量是正整数（供 ScanResult.vue 与控制器约定一致）', () => {
    assert.ok(Number.isInteger(SCAN_RESULT_PAGE_SIZE) && SCAN_RESULT_PAGE_SIZE > 0);
});

test('nextPageOffset：按 Offset+Limit 推进（不能用本页解析出的条数）', () => {
    assert.equal(nextPageOffset(0, 500, 1200), 500);
    assert.equal(nextPageOffset(500, 500, 1200), 1000);
    assert.equal(nextPageOffset(1000, 500, 1200), 1200, '最后一页不足 Limit 时按 Total 收敛');
    // 关键回归：控制器跳过坏行导致本页只有 498 条，Offset 仍必须推进 500
    assert.equal(nextPageOffset(0, 500, 1200), 500, '不能因为 items.length=498 就只推进 498');
    assert.equal(nextPageOffset(0, 500, 480), 480);
    assert.equal(nextPageOffset(500, 500, 480), 480, 'Offset 超过 Total 时收敛到 Total');
    assert.equal(nextPageOffset(500, 500, 0), 1000, 'Total 缺失时按 Offset+Limit 推进');
    assert.equal(nextPageOffset(0, 0, 100), 0, 'Limit<=0（不分页）不推进');
    assert.equal(nextPageOffset(-5, 10, 100), 10, '非法 Offset 归一为 0');
});
