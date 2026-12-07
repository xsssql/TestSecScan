/**
 * 里程碑埋点 跨层接线护栏（2026-09-17）
 *
 * 由来（用户诉求）："相当于是在关键的地方加上埋点，然后通过埋点自动构建这个思维图"。
 * 思维导图**只认埋点**，因此"埋点链路上任何一环漏字段"的表现都是**静默的**：
 *   - GUI 的事件对象是逐字段枚举构建的（实时通道 + 历史回放**两处**）→ 漏 `Ref` 则
 *     导图所有工具/POC 归不到漏洞分支，但页面不报错；
 *   - Kind 前缀（`ms.`）三端不一致 → GUI 认不出埋点，导图直接少掉整层；
 *   - 载荷字段名对不上 → 分支标签退回文案、成败判定失效。
 * 手法同既有 `aiEventKindWiring.test.ts`（该文件盯 `Kind='audit_poc'`，本文件盯 `ms.*`）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { AI_MS_PREFIX, AI_MS_FINDING_DONE, AI_MS_SESSION, AI_MS_VERIFY_START } from '../src/components/js/utils/aiEventStream.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const panel = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8');
const stream = readFileSync(p('../src/components/js/utils/aiEventStream.ts'), 'utf8');
const mindmap = readFileSync(p('../src/components/js/utils/workflowMindmap.ts'), 'utf8');

test('GUI 两处事件映射都携带 Ref（漏一处会静默丢失）', () => {
  const live = panel.match(/Ref: d\.Ref \|\| ''/g) || [];
  const hist = panel.match(/Ref: x\.Ref \|\| ''/g) || [];
  assert.equal(live.length, 1, '实时通道映射缺 Ref —— 实时看导图时工具/POC 挂不到漏洞分支');
  assert.equal(hist.length, 1, '历史回放映射缺 Ref —— 回看时导图会缺分支（与实时不一致）');
});

test('事件接口声明了 Ref（否则模板/构建器拿不到该字段）', () => {
  const i = panel.indexOf('interface AiProgressEvent');
  const iface = panel.slice(i, i + 800);
  assert.ok(/Ref\??:\s*string/.test(iface), 'AiProgressEvent 未声明 Ref 字段');
});

test('Go 两侧的镜像结构体也声明了 Ref（控制器是结构体往返，漏字段即丢弃）', () => {
  const files = [
    '../../TestSecScanAiAgent/confType/AiType.go',
    '../../TestSecController/config/AiAgent.go',
  ];
  for (const rel of files) {
    let src = '';
    try { src = readFileSync(p(rel), 'utf8'); } catch { continue; } // 非本机布局时跳过
    assert.ok(/Ref\s+string\s+`json:"Ref,omitempty"`/.test(src), `${rel} 的 AiProgressEvent 缺 Ref 字段`);
  }
});

test('里程碑常量在三端一致，且都带 ms. 前缀', () => {
  const consts: Record<string, string> = {
    AiMsPrefix: AI_MS_PREFIX,
    AiMsSession: AI_MS_SESSION,
    AiMsVerifyStart: AI_MS_VERIFY_START,
    AiMsFindingDone: AI_MS_FINDING_DONE,
  };
  assert.equal(AI_MS_PREFIX, 'ms.', 'GUI 前缀常量取值变了（GUI 靠它判定里程碑）');
  for (const rel of ['../../TestSecScanAiAgent/confType/AiType.go', '../../TestSecController/config/AiAgent.go']) {
    let src = '';
    try { src = readFileSync(p(rel), 'utf8'); } catch { continue; }
    for (const [name, val] of Object.entries(consts)) {
      const m = src.match(new RegExp(name + '\\s*=\\s*"([^"]*)"'));
      assert.ok(m, `${rel} 未声明 ${name} —— 三端镜像断裂`);
      assert.equal(m![1], val, `${rel} 的 ${name} 与 GUI 不一致（${m![1]} ≠ ${val}）`);
    }
  }
});

test('导图模块自带的前缀常量与 aiEventStream.ts 一致（两模块互不 import 的代价）', () => {
  const m = mindmap.match(/const MS_PREFIX = '([^']*)'/);
  assert.ok(m, 'workflowMindmap.ts 未声明 MS_PREFIX');
  assert.equal(m![1], AI_MS_PREFIX, '两处前缀口径分叉：导图会认不出面板认得的事件');
  // 各里程碑名也必须在导图侧出现（导图按名分派，漏一个就少一层）
  for (const val of [AI_MS_SESSION, AI_MS_VERIFY_START, AI_MS_FINDING_DONE]) {
    assert.ok(mindmap.includes(val), `workflowMindmap.ts 未处理里程碑 ${val}`);
  }
});

test('导图组件实际消费埋点路径（否则埋点发了也没人用）', () => {
  // 2026-09-20 重做：只有一条路径（文本解析路径已删除，见 workflowMindmap.ts 头注释），
  // 故这里不再断言"按有无埋点分派"，而是断言埋点仍被导图消费 + 旧的文本解析路径确实没了。
  assert.ok(mindmap.includes('export function buildSessionMindmap('), '缺少会话导图构建器');
  assert.ok(mindmap.includes('case MS_FINDING_DONE:'), '导图未消费"单条发现结论"埋点');
  assert.ok(mindmap.includes('case MS_VERIFY_START:'), '导图未消费"开始构建 POC"埋点');
  assert.ok(!/function buildLegacyMindmap\s*\(/.test(mindmap), '文本解析路径应已删除（它是"密密麻麻的文字"的来源）');
  assert.ok(!/parseAuditProgress|pocObservationStatus/.test(mindmap), '不得再靠正则解析中文自由文本');
  // 面板传入的 events 必须原样含 Kind/Ref（两处映射已由上面的用例看住）
  assert.ok(panel.includes(':events="events"'), '面板未把事件流传给导图组件');
});
