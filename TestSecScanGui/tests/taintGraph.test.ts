/**
 * 污点路径图工具 单元测试（2026-09-14）
 * 覆盖：TaintGraph 解析与容错、旧 TaintPath 降级、胶囊步骤合并、分层布局确定性、多路径计数。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parseTaintGraph,
  graphFromSteps,
  resolveGraph,
  graphNodesAsSteps,
  mergeTaintSteps,
  layoutTaintGraph,
  countPaths,
  kindText,
  normSlash,
  baseName,
  NODE_H,
} from '../src/components/js/utils/taintGraph.ts';

test('parseTaintGraph: 合法图解析 + 校正非连续 Id', () => {
  const raw = JSON.stringify({
    Nodes: [
      { Id: 10, Kind: 'source', Label: '$_GET', File: 'a.php', Line: 3 },
      { Id: 20, Kind: 'sink', Label: 'system()', File: 'a.php', Line: 5 },
    ],
    Edges: [{ From: 10, To: 20 }],
  });
  const g = parseTaintGraph(raw);
  assert.ok(g);
  assert.equal(g!.Nodes.length, 2);
  assert.equal(g!.Edges.length, 1);
  // Edge 已按数组下标重映射
  assert.equal(g!.Edges[0].From, 0);
  assert.equal(g!.Edges[0].To, 1);
});

test('parseTaintGraph: 空/非法/无节点 → null；丢弃悬空边与自环', () => {
  assert.equal(parseTaintGraph(''), null);
  assert.equal(parseTaintGraph('   '), null);
  assert.equal(parseTaintGraph('not-json'), null);
  assert.equal(parseTaintGraph('{}'), null);
  assert.equal(parseTaintGraph('{"Nodes":[]}'), null);
  const g = parseTaintGraph(JSON.stringify({
    Nodes: [{ Id: 0, Kind: 'source', Label: 's', Line: 1 }],
    Edges: [{ From: 0, To: 99 }, { From: 0, To: 0 }],
  }));
  assert.ok(g);
  assert.equal(g!.Edges.length, 0);
});

test('graphFromSteps: 旧 TaintPath 线性链降级为单链图', () => {
  const g = graphFromSteps([
    { Line: 3, Kind: 'source', Desc: '污染源赋值: $_GET' },
    { Line: 4, Kind: 'propagate', Desc: '经赋值传播: $sql', Func: 'index' },
    { Line: 5, Kind: 'sink', Desc: 'sink 命中' },
  ]);
  assert.ok(g);
  assert.equal(g!.Nodes.length, 3);
  assert.equal(g!.Edges.length, 2);
  assert.equal(g!.Nodes[1].Label, 'index()');
  assert.equal(g!.Nodes[2].Label, 'sink 命中');
  assert.equal(graphFromSteps([]), null);
});

test('resolveGraph: 优先图，图缺失时降级旧链路，都无 → null', () => {
  const graph = JSON.stringify({ Nodes: [{ Id: 0, Kind: 'sink', Label: 's', Line: 1 }], Edges: [] });
  const legacy = JSON.stringify([{ Line: 2, Kind: 'source', Desc: '污染源赋值: a' }]);
  assert.equal(resolveGraph(graph, legacy)!.Nodes[0].Label, 's');
  assert.equal(resolveGraph('', legacy)!.Nodes.length, 1);
  assert.equal(resolveGraph('', ''), null);
  assert.equal(resolveGraph(undefined, undefined), null);
});

test('graphNodesAsSteps: 只取当前文件节点（跨文件节点不进当前文件胶囊）', () => {
  const g = parseTaintGraph(JSON.stringify({
    Nodes: [
      { Id: 0, Kind: 'source', Label: 'a', File: 'web/use.php', Line: 2 },
      { Id: 1, Kind: 'propagate', Label: 'b', File: 'lib/source.php', Line: 3 },
      { Id: 2, Kind: 'sink', Label: 'c', File: 'web\\use.php', Line: 4 },
    ],
    Edges: [],
  }));
  const steps = graphNodesAsSteps(g, 'web/use.php');
  assert.equal(steps.length, 2);
  assert.deepEqual(steps.map((s) => s.Line), [2, 4]);
});

test('mergeTaintSteps: 去重 + 按行排序', () => {
  const a = [{ Line: 5, Kind: 'sink', Desc: 'x' }, { Line: 2, Kind: 'source', Desc: 's' }];
  const b = [{ Line: 5, Kind: 'sink', Desc: 'x' }];
  const out = mergeTaintSteps(a, b);
  assert.equal(out.length, 2);
  assert.deepEqual(out.map((s) => s.Line), [2, 5]);
});

test('layoutTaintGraph: 分层布局（source 左、sink 右），坐标确定且可复现', () => {
  const g = parseTaintGraph(JSON.stringify({
    Nodes: [
      { Id: 0, Kind: 'source', Label: 'src', File: 'a.php', Line: 1 },
      { Id: 1, Kind: 'propagate', Label: 'p', File: 'a.php', Line: 2 },
      { Id: 2, Kind: 'sink', Label: 'sink', File: 'a.php', Line: 3 },
    ],
    Edges: [{ From: 0, To: 1 }, { From: 1, To: 2 }],
  }))!;
  const l1 = layoutTaintGraph(g);
  const l2 = layoutTaintGraph(g);
  assert.equal(l1.nodes.length, 3);
  assert.equal(l1.edges.length, 2);
  const byDepth = [...l1.nodes].sort((x, y) => x.depth - y.depth);
  assert.deepEqual(byDepth.map((n) => n.Kind), ['source', 'propagate', 'sink']);
  assert.ok(byDepth[0].x < byDepth[1].x && byDepth[1].x < byDepth[2].x);
  assert.deepEqual(l1.nodes.map((n) => [n.x, n.y]), l2.nodes.map((n) => [n.x, n.y]));
  assert.ok(l1.width > 0 && l1.height > 0);
  assert.equal(l1.truncated, false);
  assert.ok(l1.edges[1].d.startsWith('M '));
});

test('layoutTaintGraph: 多分支同层并排 + 空图安全', () => {
  const g = parseTaintGraph(JSON.stringify({
    Nodes: [
      { Id: 0, Kind: 'source', Label: 's1', File: 'a.php', Line: 1 },
      { Id: 1, Kind: 'source', Label: 's2', File: 'a.php', Line: 2 },
      { Id: 2, Kind: 'sink', Label: 'k', File: 'a.php', Line: 9 },
    ],
    Edges: [{ From: 0, To: 2 }, { From: 1, To: 2 }],
  }))!;
  const l = layoutTaintGraph(g);
  // 空图安全
  assert.equal(layoutTaintGraph(null).nodes.length, 0);
  // 两个 source 同层（depth=0），位于最左侧列，垂直展开不重叠
  const roots = l.nodes.filter((n) => n.depth === 0).sort((a, b) => a.y - b.y);
  assert.equal(roots.length, 2);
  assert.ok(roots[1].y - roots[0].y >= NODE_H);
  // 所有 source 的 x 坐标相同（同一列）
  assert.equal(roots[0].x, roots[1].x);
  // sink 在最右侧列
  const sink = l.nodes.find((n) => n.Kind === 'sink')!;
  assert.ok(sink.x > roots[0].x);
  assert.equal(sink.depth, 1);
});

test('layoutTaintGraph: 超过上限节点时截断并标记', () => {
  // 渲染护栏为 1200（2026-09-14 由 200 提高，引擎侧护栏为 5000）
  const nodes = Array.from({ length: 1300 }, (_, i) => ({ Id: i, Kind: 'propagate', Label: 'n' + i, Line: i + 1 }));
  const l = layoutTaintGraph({ Nodes: nodes as any, Edges: [] });
  assert.equal(l.truncated, true);
  assert.equal(l.nodes.length, 1200);
  // 未超上限时不截断
  const small = Array.from({ length: 300 }, (_, i) => ({ Id: i, Kind: 'propagate', Label: 's' + i, Line: i + 1 }));
  const l2 = layoutTaintGraph({ Nodes: small as any, Edges: [] });
  assert.equal(l2.truncated, false);
  assert.equal(l2.nodes.length, 300);
});

test('countPaths: 单路径 / 多路径 / 上限封顶 / 环保护', () => {
  const single = parseTaintGraph(JSON.stringify({
    Nodes: [{ Id: 0, Kind: 'source', Label: 's', Line: 1 }, { Id: 1, Kind: 'sink', Label: 'k', Line: 2 }],
    Edges: [{ From: 0, To: 1 }],
  }))!;
  assert.equal(countPaths(single).count, 1);

  const multi = parseTaintGraph(JSON.stringify({
    Nodes: [
      { Id: 0, Kind: 'source', Label: 's1', Line: 1 },
      { Id: 1, Kind: 'source', Label: 's2', Line: 2 },
      { Id: 2, Kind: 'sink', Label: 'k', Line: 3 },
    ],
    Edges: [{ From: 0, To: 2 }, { From: 1, To: 2 }],
  }))!;
  assert.equal(countPaths(multi).count, 2);

  const cyc = parseTaintGraph(JSON.stringify({
    Nodes: [
      { Id: 0, Kind: 'source', Label: 's', Line: 1 },
      { Id: 1, Kind: 'propagate', Label: 'p', Line: 2 },
      { Id: 2, Kind: 'sink', Label: 'k', Line: 3 },
    ],
    Edges: [{ From: 0, To: 1 }, { From: 1, To: 0 }, { From: 1, To: 2 }],
  }))!;
  assert.equal(countPaths(cyc).count, 1); // 环不重复计数
  assert.equal(countPaths(null).count, 0);
});

test('辅助函数: normSlash / baseName / kindText', () => {
  assert.equal(normSlash('a\\b\\c.php'), 'a/b/c.php');
  assert.equal(baseName('a/b/c.php'), 'c.php');
  assert.equal(kindText('source'), '污染源');
  assert.equal(kindText('propagate'), '传播');
  assert.equal(kindText('sink'), 'sink 命中');
});
