/**
 * Kind（动作来源）跨层接线护栏（2026-09-16）
 *
 * 由来：审计自动构建 POC 的 action 事件此前 `tool` 传空，界面「调用工具」后是**空胶囊**
 * （用户实测反馈：只显示"调用工具"加一个横线）。修法是让这两个概念分开：
 *   - `Tool` 填**真实动词**（http_request，它确实发了一次真实 HTTP 请求）；
 *   - `Kind='audit_poc'` 标出**动作来源**，GUI 据此渲染「构建 POC」。
 *
 * 本护栏盯住最易出错的一环：**GUI 的事件对象是逐字段枚举构建的**——
 * 漏一个字段不会报错，只会静默丢失（表现为"实时流能看到、回看又变回旧标签"这类不一致）。
 * 手法同既有 `caPocCountWiring.test.ts` / 控制器 `aiChannelWrap_test.go`。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const panel = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8');

test('GUI 两处事件映射都携带 Kind（漏一处会静默丢失）', () => {
  const live = panel.match(/Kind: d\.Kind \|\| ''/g) || [];
  const hist = panel.match(/Kind: x\.Kind \|\| ''/g) || [];
  assert.equal(live.length, 1, '实时通道映射缺 Kind —— "构建 POC"标签在实时流里不会出现');
  assert.equal(hist.length, 1, '历史回放映射缺 Kind —— 回看时标签会变回「调用工具」（与实时不一致）');
});

test('模板按来源区分标签（不再写死"调用工具"）', () => {
  assert.ok(panel.includes('{{ actionLabelOf(item.ev) }}'),
    '模板未使用 actionLabelOf，审计 POC 动作仍会显示成普通工具调用');
  assert.ok(!panel.includes('>调用工具</span>'),
    '模板里仍有写死的「调用工具」文案，来源区分会失效');
});

test('模板为审计 POC 动作加了来源类名（样式区分的前提）', () => {
  assert.ok(panel.includes("'from-audit-poc': isAuditPocAction(item.ev)"),
    '未按来源加类名，审计 POC 与普通工具调用视觉上无法区分');
  assert.ok(panel.includes('.ai-tool-bubble.from-audit-poc'),
    '缺少 from-audit-poc 样式定义（类名加了但不生效）');
});

test('事件接口声明了 Kind（否则模板拿不到该字段）', () => {
  const iface = panel.slice(panel.indexOf('interface AiProgressEvent'), panel.indexOf('interface AiProgressEvent') + 500);
  assert.ok(/Kind\??:\s*string/.test(iface), 'AiProgressEvent 未声明 Kind 字段');
});

test('Kind 常量在三端一致（镜像约束）', () => {
  const guiConst = 'AI_EVENT_KIND_AUDIT_POC = \'audit_poc\'';
  assert.ok(readFileSync(p('../src/components/js/utils/aiEventStream.ts'), 'utf8').includes(guiConst),
    'GUI 常量取值变了');
  // Go 两侧（跨模块读源码，读不到就跳过——非本机布局时不应误报）
  for (const rel of ['../../TestSecScanAiAgent/confType/AiType.go', '../../TestSecController/config/AiAgent.go']) {
    let src = '';
    try { src = readFileSync(p(rel), 'utf8'); } catch { continue; }
    assert.ok(/AiEventKindAuditPoc\s*=\s*"audit_poc"/.test(src),
      `${rel} 的 AiEventKindAuditPoc 取值与 GUI 不一致 —— 标签会失效`);
  }
});
