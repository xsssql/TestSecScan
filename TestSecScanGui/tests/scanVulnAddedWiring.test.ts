/**
 * 「控制器新增漏洞 → GUI 只拉增量」接线护栏（2026-10-15，见 CLAUDE.md 3.643）
 *
 * 由来（用户要求）：控制器新增一条漏洞时推一条**轻量**事件 `ScanVulnAdded`，让正开着该任务
 * 「扫描结果」面板的用户不用切页签就能看到新漏洞（此前普通 POC 命中完全不推事件）。
 *
 * 两条不变量（失效都是静默的：界面不更新 / 白拉一次，都不报错）：
 *   A. 面板必须订阅 `ScanVulnAdded`，且**只处理本任务 + 面板在前台**的事件；
 *      （不在前台时什么都不做 —— 切回来时 active watcher 已会整页刷新，见 3.642）
 *   B. 收到事件后必须拉**增量**（`Offset: nextRawOffset`），不得整页重拉：
 *      控制器漏洞行按 `Id ASC`（插入序）返回，新增一定排在已加载区间之后，
 *      增量拉取不会让用户已展开的分页/滚动位置退回去；而整页重拉（refreshScanResult）
 *      会把已加载的多页丢掉。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');

const PANEL = 'src/components/ScanResult.vue';

/** 取某个 `const <name> = ...` 箭头函数/函数表达式的源码块（到下一个顶层声明为止） */
function fnBlock(src: string, name: string): string {
  const start = src.indexOf(`const ${name} = `);
  if (start < 0) return '';
  const rest = src.slice(start);
  const end = rest.slice(1).search(/\n(const|let|function|onMounted|onUnmounted|watch|\/\/\s*─)/);
  return end < 0 ? rest : rest.slice(0, end + 1);
}

test('面板必须订阅控制器新增漏洞事件（replayHistory=false）', () => {
  const panel = read(PANEL);
  assert.match(panel, /tcpBus\.on\('ScanVulnAdded',\s*handleScanVulnAddedTcp,\s*false\)/,
    'ScanResult 必须订阅 ScanVulnAdded（第三参 false：历史回放会把订阅前的事件当成"刚新增"，白拉一次）');
  assert.match(panel, /unsubscribeVulnAddedTcp\?\.\(\)/,
    '订阅必须在 onUnmounted 退订（面板常驻挂载、可被反复打开）');
});

test('事件只处理「本任务 + 面板在前台」', () => {
  const panel = read(PANEL);
  const handler = fnBlock(panel, 'handleScanVulnAddedTcp');
  assert.ok(handler, '找不到 handleScanVulnAddedTcp');
  assert.match(handler, /commStr2 !== 'ScanVulnAdded'/, '必须按二级指令守卫通道（其它消息不得触发刷新）');
  assert.match(handler, /taskIde !== props\.taskData\?\.TaskIde/, '必须只处理当前面板所显示任务的事件');
  assert.match(handler, /if \(!props\.active\) return/, '面板不在前台时必须直接返回（交回 active watcher 整页刷新，避免后台白拉）');
});

test('收到事件后只拉增量（Offset: nextRawOffset），不得整页重拉', () => {
  const panel = read(PANEL);
  const delta = fnBlock(panel, 'loadScanResultDelta');
  assert.ok(delta, '找不到 loadScanResultDelta');
  assert.match(delta, /Offset:\s*nextRawOffset\.value/,
    '增量拉取必须从"已消费的原始行数"往后取（漏洞行按 Id 升序 = 插入序，新增必在其后）');
  assert.doesNotMatch(delta, /refreshScanResult\(\)/,
    '增量拉取不得调用 refreshScanResult（会清空已加载分页，用户展开的多页会退回去）');
  // 节流：扫描期间漏洞成串上报，必须合并（否则一次命中一批 URL 就拉一堆）
  assert.match(panel, /scheduleScanResultDelta\(\)/,
    '事件必须经 scheduleScanResultDelta 节流后触发增量（成串事件合并成一次）');
});
