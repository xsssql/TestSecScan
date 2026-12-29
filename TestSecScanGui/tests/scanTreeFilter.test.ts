/**
 * scanTreeFilter.test.ts —— 扫描结果左侧树「状态过滤」护栏（2026-10-21）
 *
 * 用户报障：关闭过滤条件里的「已修复」后，左侧树里仍能看到挂着
 * 「POC扫描 + 已修复」多标签的 URL。
 *
 * 根因：旧实现按**漏洞节点**的 currentRank 过滤（该值取自第一条 URL 明细），
 * 而「已修复」是 **URL 级**状态；同一漏洞下不同 URL 状态可以不同。
 *
 * 本用例钉住：
 *  1. 过滤按每个 URL 自己的 currentRank/rank 生效（多标签 URL 只过滤状态标签）；
 *  2. 漏洞节点只要还有可见 URL 就保留，全部被过滤则整节点隐藏；
 *  3. 计数、空过滤、缺 URL 级状态时的兜底口径。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  buildScanTreeFilterIndex,
  urlStatusRank,
  filterRankSet,
  visibleUrlsOf,
  visibleUrlCount,
  isVulnVisible,
  TAG_FILTER_KEYS,
  urlSourceIconKind,
  vulnSourceIconKind,
} from '../src/components/js/utils/scanTreeFilter.ts'

function makeTree() {
  // 同一漏洞下三条 URL：一条严重、两条已修复（其中一条同时带 POC 扫描来源标签）
  const urlActive: any = { _nodeKey: 'u-critical', url: 'https://a.com/api?id=1', currentRank: '4', sourceTag: 'poc' }
  const urlFixedPoc: any = { _nodeKey: 'u-fixed-poc', url: 'https://a.com/api?id=2', currentRank: 'fixed', sourceTag: 'poc' }
  const urlFixedAi: any = { _nodeKey: 'u-fixed-ai', url: 'https://a.com/api?id=3', currentRank: 'fixed', sourceTag: 'ai-pentest' }
  const vuln: any = {
    _nodeKey: 'a.com|hash1',
    name: 'SQL 注入',
    rank: '4',
    currentRank: '4', // 旧实现只看它 → 关闭「已修复」后整条漏洞仍显示
    urls: [urlActive, urlFixedPoc, urlFixedAi],
  }
  const tree: any[] = [{ domain: 'a.com', vulnerabilities: [vuln] }]
  return { tree, vuln, urlActive, urlFixedPoc, urlFixedAi }
}

test('默认过滤（含已修复）：三条 URL 全部可见', () => {
  const { tree, vuln } = makeTree()
  const idx = buildScanTreeFilterIndex(tree, ['critical', 'high', 'medium', 'low', 'fixed'])
  assert.equal(visibleUrlCount(idx, vuln), 3)
  assert.equal(idx.countByDomain.get('a.com'), 3)
})

test('关闭「已修复」：多标签 URL（POC扫描 + 已修复）必须一起被过滤（本次报障）', () => {
  const { tree, vuln, urlActive, urlFixedPoc, urlFixedAi } = makeTree()
  const idx = buildScanTreeFilterIndex(tree, ['critical', 'high', 'medium', 'low'])

  assert.equal(isVulnVisible(idx, vuln), true, '还有严重 URL，漏洞节点应保留')
  assert.deepEqual(visibleUrlsOf(idx, vuln), [urlActive], '只应剩下严重那条 URL')
  assert.equal(visibleUrlCount(idx, vuln), 1)
  assert.equal(idx.countByDomain.get('a.com'), 1)

  // 关键回归：不能因为 URL 还挂着「POC扫描」来源标签就绕过「已修复」状态过滤
  assert.ok(!visibleUrlsOf(idx, vuln).includes(urlFixedPoc))
  assert.ok(!visibleUrlsOf(idx, vuln).includes(urlFixedAi))
})

test('只保留「已修复」：只剩两条 fixed URL，严重 URL 被隐藏', () => {
  const { tree, vuln, urlFixedPoc, urlFixedAi } = makeTree()
  const idx = buildScanTreeFilterIndex(tree, ['fixed'])
  assert.deepEqual(visibleUrlsOf(idx, vuln), [urlFixedPoc, urlFixedAi])
  assert.equal(idx.countByDomain.get('a.com'), 2)
})

test('漏洞下所有 URL 都被过滤 → 漏洞节点与空域名一起隐藏', () => {
  const fixedOnlyVuln: any = {
    name: '仅已修复',
    currentRank: '4',
    rank: '4',
    urls: [{ currentRank: 'fixed', sourceTag: 'poc' }],
  }
  const tree: any[] = [{ domain: 'b.com', vulnerabilities: [fixedOnlyVuln] }]
  const idx = buildScanTreeFilterIndex(tree, ['critical', 'high', 'medium', 'low'])
  assert.equal(isVulnVisible(idx, fixedOnlyVuln), false)
  assert.equal(visibleUrlCount(idx, fixedOnlyVuln), 0)
  assert.equal(idx.countByDomain.has('b.com'), false, '空域名不应保留计数条目')
})

test('清空全部过滤条件 = 不过滤（误报/忽略/已修复全部显示）', () => {
  const tree: any[] = [{
    domain: 'c.com',
    vulnerabilities: [{
      name: '多状态',
      currentRank: 'false',
      urls: [
        { currentRank: 'false' },
        { currentRank: 'ignore' },
        { currentRank: 'fixed' },
        { currentRank: '3' },
      ],
    }],
  }]
  const idx = buildScanTreeFilterIndex(tree, [])
  assert.equal(idx.countByDomain.get('c.com'), 4)
})

test('URL 缺 currentRank/rank 时退回漏洞状态（历史数据兼容）', () => {
  const tree: any[] = [{
    domain: 'd.com',
    vulnerabilities: [{
      name: '旧数据',
      currentRank: '3',
      urls: [{ sourceTag: 'poc' }, { currentRank: '2' }],
    }],
  }]
  const idx = buildScanTreeFilterIndex(tree, ['high'])
  const vuln = tree[0].vulnerabilities[0]
  assert.equal(urlStatusRank(vuln.urls[0], vuln), '3', '缺 URL 状态应退回漏洞状态')
  assert.deepEqual(visibleUrlsOf(idx, vuln), [vuln.urls[0]])
})

test('数字/字符串等级统一：4 与 "4" 都算严重', () => {
  const tree: any[] = [{
    domain: 'e.com',
    vulnerabilities: [{ name: 'v', currentRank: 4, urls: [{ currentRank: 4 }, { currentRank: '4' }] }],
  }]
  const idx = buildScanTreeFilterIndex(tree, ['critical'])
  assert.equal(idx.countByDomain.get('e.com'), 2)
})

test('历史中文「已修复」按 fixed 处理（与树上的已修复胶囊同口径）', () => {
  const tree: any[] = [{
    domain: 'f.com',
    vulnerabilities: [{ name: 'v', currentRank: '4', urls: [{ currentRank: '已修复' }, { currentRank: '4' }] }],
  }]
  const idx = buildScanTreeFilterIndex(tree, ['critical', 'high', 'medium', 'low'])
  const vuln = tree[0].vulnerabilities[0]
  assert.equal(visibleUrlCount(idx, vuln), 1)
  assert.ok(!visibleUrlsOf(idx, vuln).includes(vuln.urls[0]))
})

test('FilterBar value → rank 集合：等级映射为数字字符串，状态原样保留', () => {
  const set = filterRankSet(['critical', 'high', 'fixed', 'false', 'ignore'])
  assert.deepEqual([...set].sort(), ['3', '4', 'false', 'fixed', 'ignore'].sort())
})

// 信息级（2026-10-28）：FilterBar value=info ↔ 数据 rank='5'（主机扫描端口/指纹派生条目）
test('信息级过滤：value=info 映射 rank 5，URL 级 rank=5 可被正确筛出/筛掉', () => {
  assert.deepEqual([...filterRankSet(['info'])], ['5'])
  const urlInfo: any = { _nodeKey: 'u-info', url: 'tcp://1.2.3.4:80', currentRank: '5' }
  const urlLow: any = { _nodeKey: 'u-low', url: 'https://a.com/x', currentRank: '1' }
  const vuln: any = { _nodeKey: 'h|info', name: '开放端口 80', rank: '5', urls: [urlInfo, urlLow] }
  const tree: any[] = [{ domain: '1.2.3.4', vulnerabilities: [vuln] }]

  const onlyInfo = buildScanTreeFilterIndex(tree, ['info'])
  assert.equal(visibleUrlCount(onlyInfo, vuln), 1)
  assert.ok(visibleUrlsOf(onlyInfo, vuln).includes(urlInfo))
  assert.ok(!visibleUrlsOf(onlyInfo, vuln).includes(urlLow))

  // 默认全选（含 info）时两条都在
  const all = buildScanTreeFilterIndex(tree, ['critical', 'high', 'medium', 'low', 'info', 'fixed'])
  assert.equal(visibleUrlCount(all, vuln), 2)
})

// ============================================================================
// 标签过滤（2026-11-12，用户需求：右键「过滤 → 标签过滤」多选）
// ============================================================================

test('TAG_FILTER_KEYS 全集与顺序锁定（右键菜单显示顺序）', () => {
  assert.deepEqual(TAG_FILTER_KEYS,
      ['ai-pentest', 'ai-confirmed', 'ai-false', 'cvelib', 'web', 'host', 'sca', 'ai-audit']);
});

test('全勾（默认）= 不过滤：与既有行为完全一致', () => {
  const results = [{
    domain: 'a.com',
    vulnerabilities: [{
      name: 'v1', urls: [
        { url: 'http://a.com/1', currentRank: '4', scanKind: 'web' },
        { url: 'http://a.com/2', currentRank: 'false' },
      ],
    }],
  }];
  const idx = buildScanTreeFilterIndex(results, ['critical'], [...TAG_FILTER_KEYS]);
  // 等级只勾 critical：'false' 那条被等级过滤（全勾标签 = 标签不设限，而非“无视等级”）
  assert.equal(visibleUrlsOf(idx, results[0].vulnerabilities[0]).length, 1);
});

test('按标签筛选：只显示带勾选标签的 URL（sourceTag/AiVerifyTag/scanKind/cveLibMatch 四类字段）', () => {
  const vuln = {
    name: 'v1',
    urls: [
      { url: 'u1', currentRank: '4', sourceTag: 'ai-pentest' },               // AI自动渗透
      { url: 'u2', currentRank: '4', aiVerifyTag: 'ai-confirmed' },           // AI实测成功
      { url: 'u3', currentRank: '4', cveLibMatch: true, scanKind: 'host' },   // 版本匹配 + 主机
      { url: 'u4', currentRank: '4', scanKind: 'web' },                       // 普通 Web POC
      { url: 'u5', currentRank: '4', sourceTag: 'AI代码审计POC' },             // 历史中文值归一 → ai-audit
    ],
  };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];

  // 只勾 SCA：无命中
  let idx = buildScanTreeFilterIndex(results, ['4'], ['sca']);
  assert.equal(visibleUrlsOf(idx, vuln).length, 0);
  // 勾 AI自动渗透 + AI验证成功：u1/u2
  idx = buildScanTreeFilterIndex(results, ['4'], ['ai-pentest', 'ai-confirmed']);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u1', 'u2']);
  // 新语义（取消勾选=排除）：u3 同时带 host+cvelib，只勾 host 时 cvelib 未勾选 → 被排除
  idx = buildScanTreeFilterIndex(results, ['4'], ['host']);
  assert.equal(visibleUrlsOf(idx, vuln).length, 0);
  // 同时勾选 主机扫描 + 版本匹配：u3
  idx = buildScanTreeFilterIndex(results, ['4'], ['host', 'cvelib']);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u3']);
  // 勾 代码审计：u5（历史中文 sourceTag 归一为 ai-audit）
  idx = buildScanTreeFilterIndex(results, ['4'], ['ai-audit']);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u5']);
});

test('等级与标签取交集：URL 必须同时满足两个条件', () => {
  const vuln = {
    name: 'v1',
    urls: [
      { url: 'u1', currentRank: '4', scanKind: 'host' },  // 主机 + 严重
      { url: 'u2', currentRank: '2', scanKind: 'host' },  // 主机 + 中危
    ],
  };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];
  // 等级只勾严重 + 标签只勾主机 → u1
  const idx = buildScanTreeFilterIndex(results, ['critical'], ['host']);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u1']);
});

test('标签全不勾 = 没有条目可见（严格语义，与等级的“清空=全显”不同）', () => {
  const vuln = { name: 'v1', urls: [{ url: 'u1', currentRank: '4', scanKind: 'web' }] };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];
  const idx = buildScanTreeFilterIndex(results, ['critical'], []);
  assert.equal(visibleUrlsOf(idx, vuln).length, 0);
});

test('URL 无标签字段时回退漏洞级字段（与等级回退同口径）', () => {
  const vuln = { name: 'v1', scanKind: 'host', urls: [{ url: 'u1', currentRank: '3' }] };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];
  const idx = buildScanTreeFilterIndex(results, ['3'], ['host']);
  assert.equal(visibleUrlsOf(idx, vuln).length, 1);
});

// ============================================================================
// 标签过滤修复（2026-12-22）
// ============================================================================

test('取消勾选「版本匹配」：同时带 web/poc 标签的版本匹配条目必须隐藏（本次报障）', () => {
  const vuln = {
    name: 'v1',
    scanKind: 'web',
    urls: [
      { url: 'u-ver', currentRank: '4', sourceTag: 'poc', scanKind: 'web', cveLibMatch: true },
      { url: 'u-poc', currentRank: '4', sourceTag: 'poc', scanKind: 'web' },
    ],
  };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];
  const withoutCvelib = TAG_FILTER_KEYS.filter(k => k !== 'cvelib');
  const idx = buildScanTreeFilterIndex(results, ['4'], withoutCvelib);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u-poc']);
});

test('AI验证成功 / AI验证误报 标签可过滤（短代码与历史中文值均生效）', () => {
  const vuln = {
    name: 'v1',
    urls: [
      { url: 'u-ok', currentRank: '4', aiVerifyTag: 'ai-confirmed' },
      { url: 'u-false', currentRank: '4', aiVerifyTag: 'AI验证误报' },
      { url: 'u-poc', currentRank: '4', scanKind: 'web' },
    ],
  };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];
  // 取消勾选 AI验证误报 → 隐藏误报条目
  const withoutFalse = TAG_FILTER_KEYS.filter(k => k !== 'ai-false');
  let idx = buildScanTreeFilterIndex(results, ['4'], withoutFalse);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u-ok', 'u-poc']);
  // 只勾 AI验证成功 → 仅 u-ok
  idx = buildScanTreeFilterIndex(results, ['4'], ['ai-confirmed']);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u-ok']);
});

test('AI 来源条目不再叠加 Web扫描 标签：只勾 AI自动渗透 也能显示', () => {
  const vuln = {
    name: 'v1',
    scanKind: 'web',
    urls: [
      { url: 'u-ai', currentRank: '4', sourceTag: 'ai-pentest', scanKind: 'web' },
      { url: 'u-poc', currentRank: '4', scanKind: 'web' },
    ],
  };
  const results = [{ domain: 'a.com', vulnerabilities: [vuln] }];
  const idx = buildScanTreeFilterIndex(results, ['4'], ['ai-pentest']);
  assert.deepEqual(visibleUrlsOf(idx, vuln).map((u: any) => u.url), ['u-ai']);
});

test('树节点来源图标类型：AI / 版本匹配 / 主机扫描 / POC扫描', () => {
  // 漏洞节点
  assert.equal(vulnSourceIconKind({ sourceTag: 'ai-pentest', urls: [] }), 'ai');
  assert.equal(vulnSourceIconKind({ sourceTag: 'AI代码审计POC', urls: [] }), 'ai');
  assert.equal(vulnSourceIconKind({ vulnHash: 'ai-abc', urls: [] }), 'ai');
  assert.equal(vulnSourceIconKind({ cveLibMatch: true, scanKind: 'host', urls: [] }), 'cvelib');
  assert.equal(vulnSourceIconKind({ scanKind: 'host', urls: [] }), 'host');
  assert.equal(vulnSourceIconKind({ isComponent: true, scanKind: 'host', urls: [{ cveLibMatch: true }] }), 'host');
  assert.equal(vulnSourceIconKind({ scanKind: 'web', urls: [] }), 'poc');
  // URL 节点
  assert.equal(urlSourceIconKind({ sourceTag: 'ai-pentest' }, { scanKind: 'web' }), 'ai');
  assert.equal(urlSourceIconKind({ cveLibMatch: true }, { scanKind: 'host' }), 'cvelib');
  assert.equal(urlSourceIconKind({}, { scanKind: 'host' }), 'host');
  assert.equal(urlSourceIconKind({}, { scanKind: 'web' }), 'poc');
});
