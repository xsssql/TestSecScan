/**
 * 扫描结果「摘要列表 + 按需明细」接线护栏（2026-10-23，见 CLAUDE.md 3.765）
 *
 * 背景：列表（Lite）不再携带请求/响应原文、判定留痕、AI 报告等详情字段；用户选中某条 URL 时
 * GUI 发 `GetVulnDetail`（TaskIde+VulnHash）懒加载，控制器从 DB 读单条并回
 * `ToGuiVueData/GetVulnDetail`。同时首屏统计/域名分组改走 SQL GROUP BY，不再全量解析 JsonText。
 *
 * 这些不变量失效都是"静默"的：不订阅 → 详情永远空白；不带 vulnHash → 拿不到明细；
 * 首屏又回到全量解析 → CPU 反弹。故用源码接线测试钉住。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const readGui = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');
const readCtl = (rel: string) => readFileSync(join(GUI_ROOT, '..', 'TestSecController', rel), 'utf8');

const PANEL = 'src/components/ScanResult.vue';

test('URL 节点必须携带 vulnHash，选中时触发懒加载', () => {
  const panel = readGui(PANEL);
  assert.match(panel, /vulnHash:\s*v\.VulnHash \|\| ''/,
    'URL 节点必须带 VulnHash（同漏洞名下多个 URL 是不同行，不能只靠漏洞节点的 hash）');
  assert.match(panel, /function ensureVulnDetail\(/,
    '必须有 ensureVulnDetail（缓存命中直接回填，否则发 GetVulnDetail）');
  assert.match(panel, /ensureVulnDetail\(urlData, vulnerability\)/,
    'selectUrl 必须触发懒加载');
  assert.match(panel, /ensureVulnDetail\(target, vulnerability\)/,
    'selectVulnerabilityNode 选中默认 URL 时也必须触发懒加载');
  assert.match(panel, /ensureVulnDetail\(u, v\)/,
    '树重建（resyncSelection）后必须重新绑定/触发懒加载');
});

test('GetVulnDetail 必须订阅、请求且退订', () => {
  const panel = readGui(PANEL);
  assert.match(panel, /tcpBus\.on\('GetVulnDetail',\s*handleVulnDetailTcp,\s*false\)/,
    '必须订阅 GetVulnDetail（replayHistory=false：只处理本次选中触发的实时回包）');
  assert.match(panel, /TcpSend\('MainGui', 'GetVulnDetail'/,
    '必须向控制器发 GetVulnDetail');
  assert.match(panel, /Data:\s*\{\s*TaskIde: taskIde,\s*VulnHash: hash\s*\}/,
    '请求必须带 TaskIde + VulnHash');
  assert.match(panel, /unsubscribeVulnDetailTcp\?\.\(\)/,
    'onUnmounted 必须退订（面板常驻挂载、可被反复打开）');
  assert.match(panel, /_detailLoadedAt/,
    '回填后必须写 _detailLoadedAt（VulnDetailPanel 靠它重建包序列）');
});

test('控制器：首屏统计走 SQL 聚合、列表裁剪详情、存在 GetVulnDetail 指令', () => {
  const dispatch = readCtl('dispatch/ScanVulnResult.go');
  assert.match(dispatch, /DbService\.GetTaskVulnRankStatsFromDB\(search\.TaskIde\)/,
    '首屏等级统计必须走 SQL 聚合（不得再全量解析 JsonText）');
  assert.match(dispatch, /DbService\.GetTaskVulnDomainCounts\(search\.TaskIde\)/,
    '首屏域名分组必须走 SQL 聚合');
  assert.doesNotMatch(dispatch, /GetTaskVulnDetailsPaged\(/,
    'dispatch 不得再调用 GetTaskVulnDetailsPaged（O(N) 全量解析，已由 SQL 聚合替代）');
  assert.match(dispatch, /stripVulnDetailForList\(result\.Vulnerabilities\)/,
    'Lite 列表必须裁剪详情字段');
  assert.match(dispatch, /func \(fun \*ScanFunService\) GetVulnDetail\(/,
    '必须实现 GetVulnDetail 指令');
  assert.match(dispatch, /"ToGuiVueData", "GetVulnDetail"/,
    'GetVulnDetail 必须经 ToGuiVueData 回包');

  const routes = readCtl('dispatch/TcpGuiData.go');
  assert.match(routes, /Command2Str == "GetVulnDetail"/,
    'TcpGuiData 必须分发 GetVulnDetail（否则 GUI 点了没反应）');
});
