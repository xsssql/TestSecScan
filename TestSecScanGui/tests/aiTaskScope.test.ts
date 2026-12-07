/**
 * 工作流作用域 → 会话列表 单元测试（2026-09-17）
 *
 * 用户诉求："点上级节点（任务名/漏洞名）时，工作流日志应显示该节点下的**全部工作流**。"
 *
 * 本组用例盯住"取错层级"这类**静默出错**：树上三层是 任务(TaskIde) → 漏洞(VulnName) → 会话，
 * 若点任务只取了任务级伪漏洞那一组，就会漏掉漏洞级会话——界面看起来正常，内容却是残缺的。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  pickScopeSessions,
  countScopeSessions,
} from '../src/components/js/utils/aiTaskScope.ts';

// 树的真实形态：一个任务下既有任务级伪漏洞组（代码审计构建POC），也有具体漏洞组
const groups = [
  {
    key: 'task-1', taskName: '生产环境扫描',
    vulns: [
      { key: 'task-1|代码审计构建POC', vulnName: '代码审计构建POC', tasks: [{ SessionId: 's-audit-1' }, { SessionId: 's-audit-2' }] },
      { key: 'task-1|SQL注入', vulnName: 'SQL注入', tasks: [{ SessionId: 's-sql-1' }] },
      { key: 'task-1|命令注入', vulnName: '命令注入', tasks: [{ SessionId: 's-rce-1' }] },
    ],
  },
  {
    key: 'task-2', taskName: '另一任务',
    vulns: [{ key: 'task-2|SQL注入', vulnName: 'SQL注入', tasks: [{ SessionId: 's-other' }] }],
  },
];

test('任务作用域：拉平该任务下**所有**漏洞分组的会话（含任务级伪漏洞组）', () => {
  const picked = pickScopeSessions(groups, { kind: 'task', key: 'task-1', title: '生产环境扫描' }, 20);
  assert.deepEqual(picked.map((t: any) => t.SessionId), ['s-audit-1', 's-audit-2', 's-sql-1', 's-rce-1'],
    '必须包含伪漏洞组与各漏洞组的全部会话，且保持树上顺序');
  assert.equal(countScopeSessions(groups, { kind: 'task', key: 'task-1', title: '' }), 4);
});

test('漏洞作用域：只取该漏洞分组（同名漏洞跨任务不串台）', () => {
  const picked = pickScopeSessions(groups, { kind: 'vuln', key: 'task-2|SQL注入', title: 'SQL注入' }, 20);
  assert.deepEqual(picked.map((t: any) => t.SessionId), ['s-other'],
    'key 含 TaskIde，必须精确匹配，不能按漏洞名把所有任务的同名漏洞都拉进来');
  const picked1 = pickScopeSessions(groups, { kind: 'vuln', key: 'task-1|SQL注入', title: 'SQL注入' }, 20);
  assert.deepEqual(picked1.map((t: any) => t.SessionId), ['s-sql-1']);
});

test('会话作用域：不返回列表（单会话视图另有数据源）', () => {
  assert.deepEqual(pickScopeSessions(groups, { kind: 'session', key: 's-sql-1', title: 'SQL注入验证' }, 20), []);
  assert.equal(countScopeSessions(groups, { kind: 'session', key: 's-sql-1', title: '' }), 0);
});

test('上限截断：条数截断但总数如实（界面据此说"仅显示前 N 条"）', () => {
  const many = [{
    key: 'task-3', taskName: '大任务',
    vulns: [{ key: 'task-3|X', vulnName: 'X', tasks: Array.from({ length: 30 }, (_, i) => ({ SessionId: `s-${i}` })) }],
  }];
  const scope = { kind: 'task' as const, key: 'task-3', title: '大任务' };
  assert.equal(pickScopeSessions(many, scope, 20).length, 20, '最多取 20 条');
  assert.equal(countScopeSessions(many, scope), 30, '总数必须是截断前的真实条数');
  assert.equal(pickScopeSessions(many, scope, 0).length, 0, 'limit=0 → 空（调用方按无会话渲染）');
});

test('容错：空入参 / key 不存在 / 结构缺字段都不抛错', () => {
  for (const bad of [null, undefined]) {
    assert.deepEqual(pickScopeSessions(bad, null, 20), []);
    assert.equal(countScopeSessions(bad, undefined), 0);
  }
  assert.deepEqual(pickScopeSessions(groups, { kind: 'task', key: 'nope', title: '' }, 20), [],
    '任务被删除/列表刷新后 key 找不到 → 空列表（不抛错、不误取别的任务）');
  assert.deepEqual(pickScopeSessions(groups, { kind: 'vuln', key: 'nope', title: '' }, 20), []);
  // 结构缺字段
  const broken = [{ key: 'task-4' }, { key: 'task-5', vulns: [{} as any] }];
  assert.deepEqual(pickScopeSessions(broken as any, { kind: 'task', key: 'task-4', title: '' }, 20), []);
  assert.deepEqual(pickScopeSessions(broken as any, { kind: 'task', key: 'task-5', title: '' }, 20), []);
});

test('会话顺序稳定：与树上显示顺序一致（并发拉取后按此还原）', () => {
  const big = [{
    key: 'task-6', taskName: 'T',
    vulns: [
      { key: 'task-6|A', vulnName: 'A', tasks: [{ SessionId: 'a1' }, { SessionId: 'a2' }] },
      { key: 'task-6|B', vulnName: 'B', tasks: [{ SessionId: 'b1' }] },
    ],
  }];
  assert.deepEqual(
    pickScopeSessions(big, { kind: 'task', key: 'task-6', title: 'T' }, 20).map((t: any) => t.SessionId),
    ['a1', 'a2', 'b1'],
  );
});
