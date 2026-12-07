/**
 * 「精确计数」接线护栏（2026-09-16）
 *
 * 由来：`CountCaPocBuild` 的**时序保护**（只接受最新一次请求的回包）无法用纯函数单测覆盖
 * ——它是组件里的订阅逻辑。而漏掉它的后果很隐蔽：筛选变化快于回包时，
 * "先发后到"的旧回包会覆盖新结果，用户按一个**已过时**的条数决定是否提交。
 *
 * 手法与控制器既有 `aiChannelWrap_test.go` 一致：对源码形态做断言，
 * 把"这类错误不报错、只是行为不对"的契约固化下来。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const panel = readFileSync(
  new URL('../src/components/CodeAuditResultPanel.vue', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'),
  'utf8'
);

test('计数回包必须校验 ReqId（防陈旧回包覆盖新结果）', () => {
  assert.ok(panel.includes("tcpBus.on('CountCaPocBuildResult'"),
    '未订阅 CountCaPocBuildResult（精确计数无法生效，界面会一直显示"至少 N"）');
  assert.ok(panel.includes('pocCountLatestReqId'),
    '缺少 pocCountLatestReqId —— 无法区分回包属于哪次请求');
  // 关键：回包必须与最新 ReqId 比对后才被采纳
  assert.ok(/String\(d\.ReqId \|\| ''\) !== pocCountLatestReqId\) return/.test(panel),
    '回包未按 ReqId 过滤：旧回包会覆盖新结果（用户按过时条数做决策）');
});

test('请求侧必须携带 ReqId（否则回包无从比对）', () => {
  assert.ok(panel.includes("ReqId: pocCountLatestReqId"),
    'CountCaPocBuild 请求未带 ReqId —— 控制器无从回显，防陈旧逻辑失效');
});

test('筛选变化时必须先作废旧精确值（不能继续显示另一筛选条件的条数）', () => {
  assert.ok(/invalidatePocCount\(\);\s*refreshPocBuildCount\(\)/.test(panel),
    '筛选 watch 未作废旧值：用户会看到"上一个筛选下"的精确数字，比不精确更误导');
});

test('提交与计数使用**同一份**筛选条件（口径分叉会让显示数与提交数不一致）', () => {
  assert.ok(panel.includes('pocCountFilterPayload()'),
    '缺少共用的筛选载荷构造器 —— 两处各写一份必然分叉');
  // 提交侧必须复用它，而不是另写一遍筛选字段
  const submitFn = panel.slice(panel.indexOf('function submitBuildPocAll'))
  assert.ok(submitFn.includes('pocCountFilterPayload()'),
    'submitBuildPocAll 未复用 pocCountFilterPayload：提交与计数的筛选口径会分叉');
});

test('菜单条数用服务端精确值（不再直接写"至少"硬文案）', () => {
  assert.ok(panel.includes('pocCountResolved()'),
    '菜单/判定未使用 resolvePocBuildCount 的结果');
  // "至少" 只应出现在纯函数（数据层）里，模板里不该再手写
  const tpl = panel.slice(0, panel.indexOf('<script setup'))
  assert.ok(!tpl.includes('至少 {{'),
    '模板里仍手写"至少 N"：精确值来到时无法自动切换措辞');
});
