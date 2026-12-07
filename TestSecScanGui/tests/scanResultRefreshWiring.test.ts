/**
 * 「查看扫描结果」面板必须按可见性重新取数 —— 护栏（2026-10-15，见 CLAUDE.md 3.642）
 *
 * 由来（用户报障）：任务列表右键「查看扫描结果」后，扫描结果 → 漏洞详情里的**请求/响应数据包是空的**。
 *
 * 真因：结果面板在 `App.vue` 里是 `v-for + v-show` **常驻挂载**（切页签不重新挂载），
 * 而数据只在"**首次新建该结果页签**"时请求过一次（`handleViewScanResult` 的 else 分支）；
 * `ScanResult.vue` 的 `onMounted` 也不会再拉（只订阅 tcpBus + 拉任务配置/发起记录）。于是：
 *   · 任务还在扫描时就打开过结果页 → 首屏拉到的是一份（可能为空的）快照；
 *   · 之后漏洞陆续入库（控制器对普通 POC 命中**没有**推送刷新），面板不会自己更新；
 *   · 再次右键「查看扫描结果」时结果页签已存在 → 只做"切页签"、**不重新请求**
 *     ⇒ 用户点开漏洞详情永远看到"该发现未包含 HTTP 报文"（即报障现象）。
 *
 * 这类缺陷**不报错、不抛异常**（数据一直都在控制器与磁盘上，只是界面没去取），
 * 所以只能靠接线护栏拦。钉两条不变量：
 *   A. `App.vue` 的动态结果面板必须把 `:active`（本页签是否选中）传下去；
 *   B. `ScanResult.vue` 必须声明 `active` prop 并在**变为可见时**重新拉取结果。
 * （同类既有实现见 `CodeAuditResultPanel.vue`：`watch(() => props.active, v => { if (v) reload() })`。）
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');

const APP = 'src/App.vue';
const PANEL = 'src/components/ScanResult.vue';

test('App.vue 的动态结果面板必须传 :active（否则面板无法感知"被切到前台"）', () => {
  const app = read(APP);
  // 只认动态结果页签那一处（v-for viewingScanResults 里的 <ScanResult :taskData="result" .../>）
  const m = app.match(/<ScanResult\s+:taskData="result"[^>]*\/>/g) || [];
  assert.ok(m.length >= 1, '找不到动态结果面板 <ScanResult :taskData="result"/>');
  for (const tag of m) {
    assert.match(tag, /:active="selectedTab === 2000 \+ index"/,
      `结果面板必须绑定 :active="selectedTab === 2000 + index"，实际：${tag}`);
  }
});

test('ScanResult.vue 必须声明 active prop 并在可见时重新取数（重开结果页不再停留在旧快照）', () => {
  const panel = read(PANEL);
  assert.match(panel, /defineProps<\{[\s\S]*?active\?:\s*boolean[\s\S]*?\}>\(\)/,
    'ScanResult 必须声明可选 prop active（由 App.vue 传入页签选中态）');
  assert.match(panel, /watch\(\s*\(\)\s*=>\s*props\.active[\s\S]{0,80}refreshScanResult\(\)/,
    'ScanResult 必须 watch(props.active)，变为可见时调用 refreshScanResult() 重新拉第一页\n' +
    '（否则：任务扫描中打开过结果页 → 之后再打开只切页签不取数 → 漏洞详情报文为空）');
});

test('首次打开结果页仍由 App.vue 主动请求（本护栏不得被"只留 watch"的改法绕过）', () => {
  const app = read(APP);
  assert.match(app, /requestTaskScanResult\(targetId\)/,
    'handleViewScanResult 新建结果页签分支必须请求一次扫描结果（首屏数据来源）');
});

test('请求/响应数组必须同下标对齐（不得 filter(Boolean) 后错位配对 POC 包）', () => {
  const panel = read(PANEL);
  // 2026-10-21：多组数据包时 buildPacketSlots 用 responses[i] 配对；过滤空响应会把后续响应前移
  assert.match(panel, /const requestDataList: string\[\] = \(v\.Requests \|\| \[\]\)\.map\(/,
    '请求列表必须保留空槽位（与响应/耗时/协议数组同下标）');
  assert.match(panel, /const responseDataList: string\[\] = \(v\.Requests \|\| \[\]\)\.map\(/,
    '响应列表必须保留空槽位（不得 filter(Boolean)）');
  assert.ok(!/const responseDataList[^\n]*\.filter\(Boolean\)/.test(panel),
    'responseDataList 声明不得 filter(Boolean)：某组响应为空会让后续 POC 包显示成上一组的响应');
  assert.match(panel, /requestDataList,\s*\n\s*responseDataList,/,
    '树节点必须直接使用同长度的 requestDataList/responseDataList');
});
