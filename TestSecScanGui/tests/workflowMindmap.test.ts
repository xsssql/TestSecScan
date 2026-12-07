/**
 * 工程流程图 单元测试（2026-09-23 随「横向流程图」重构重做）
 *
 * ============================================================================
 * 用户诉求（本文件是它的可执行规格）
 * ============================================================================
 * "先把工作流日志修改为工程流程图，这个里面是需要显示流程图，而不是显示密密麻麻的文字。
 *  就是我前期已经在关键的地方做了埋点，然后前端根据这些埋点自动构建流程图。
 *  比如说 AI 渗透代理启动后，先让 AI 对哪个代码审计漏洞创建漏洞分析，这个地方就需要自动
 *  使用**漏洞名**生成一个思维导图的节点；然后 AI 再分析这个漏洞的过程中**调用某个工具多少次**
 *  生成一个思维导图的节点，线条连接起来；然后 AI 最后分析结论 —— 这个代码审计的漏洞是否是误报
 *  —— **生成一个节点（误报、POC 验证成功、上报漏洞）**这种；然后 AI 继续分析另外一个代码审计的
 *  漏洞来构建 POC，这个时候又**从「代码审计」分出一个分支**来。**完全重构这块工作流程图的代码**。"
 *
 * 用户给出的目标形态（**从左到右**）：
 *
 *   启动XXXX.com
 *     └─ 代码审计
 *          ├─ PHP SQL 注入：mysqli_query（污点可达）(comment.php) ─┬─ 调用工具 audit_findings ×3
 *          │                                                       └─ AI验证误报
 *          └─ PHP SQL 注入：mysqli_query(csrf.php) ─┬─ 调用工具 list_audit_files ×2
 *                                                  └─ AI验证POC成功 ── 上报漏洞
 *
 * ============================================================================
 * 本文件逐条钉住的**新口径**（与 2026-09-20 版的差别）
 * ============================================================================
 *  ① 根节点 = `启动 <域名>`（不再是会话名）——域名取不到才退化为会话名；
 *  ② **每个工具一个节点**（标签自带次数 `调用工具 audit_findings ×3`），不再聚合成一个
 *     `工具调用` 节点、次数不再藏在 detail 里；
 *  ③ **链路末端必须有结论节点**（`kind='verdict'`）：`AI验证误报` / `AI验证POC成功` /
 *     `AI验证POC失败` / `AI验证POC未发送` / `AI验证未构建POC`；已上报时其下再挂 `上报漏洞`；
 *  ④ 多个缺陷 = 从「代码审计」**分出多条分支**，每条分支独立走"工具 → 结论"；
 *  ⑤ 只画关键节点：thought / observation / info **一个都不进图**；
 *  ⑥ 缺陷分支**只由"结论埋点"或"审计 POC 外发"创建**（带 Ref 的普通工具调用不建分支）；
 *  ⑦ 渗透侧只列**存在漏洞的 URL**，给出扫描次数与是否调用爬虫；
 *  ⑧ 层级：任务（作用域）→ 会话 → 阶段/缺陷/工具/结论/URL/结果。
 *
 * 另有一组**布局护栏**（本文件后半段）：节点坐标由 `layoutFlow` 纯函数算出，
 * "同层不重叠""子树不交叠""连线接得上节点边缘"必须被钉住——算错的话流程图会糊成蜘蛛网，
 * 而渲染层无法自证正确。
 *
 * 末段用**真实会话事件**做回归（上一轮 221 节点 / 66 条含 51 条空壳分支就是在这里暴露的）。
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  buildWorkflowMindmap,
  buildSessionMindmap,
  buildScopeMindmap,
  argOf,
  oneLine,
  hostOfUrl,
  pocVerdictOf,
  isMilestoneEvent,
  parseMilestoneArgs,
  layoutFlow,
  layoutFlowAnchored,
  flowNodeHeight,
  flowEdgePath,
  applyCollapse,
  autoCollapseIds,
  collapsedLabel,
  collapseChildCount,
  FLOW_LAYOUT,
  type MindNode,
  type FlowLayoutNode,
} from '../src/components/js/utils/workflowMindmap.ts';
import { buildToolSkillMap, skillLabelOf } from '../src/components/js/utils/aiSkillMap.ts';

useCnTranslator();

/** 收集树中所有节点 */
function flat(n: MindNode): MindNode[] {
  return [n, ...(n.children || []).flatMap(flat)];
}
/** 按 kind 找节点 */
function byKind(n: MindNode, kind: string): MindNode[] {
  return flat(n).filter((x) => x.kind === kind);
}
/** 标签精确匹配（流程图节点的标签就是它要表达的那一步，故用精确匹配钉住文案口径） */
function byLabel(n: MindNode, label: string): MindNode | undefined {
  return flat(n).find((x) => x.label === label);
}
/** 标签包含匹配 */
function labelHas(n: MindNode, sub: string): MindNode | undefined {
  return flat(n).find((x) => String(x.label).includes(sub));
}
const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')

// 源文件快照（渲染层接线护栏用；必须在使用点之前声明，否则 const 暂时性死区会 ReferenceError）
const componentSrc = readFileSync(p('../src/components/ai/WorkflowMindmap.vue'), 'utf8');
const panelSrc = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8');
const utilSrc = readFileSync(p('../src/components/js/utils/workflowMindmap.ts'), 'utf8');

// ───────────────── 基础解析函数（容错，不得抛错） ─────────────────

test('argOf / oneLine / hostOfUrl：容错（非法 JSON、超长、多行、punycode 域名）', () => {
  assert.equal(argOf('{"url":"http://a/b"}', 'url'), 'http://a/b');
  assert.equal(argOf('不是 json', 'url'), '');
  assert.equal(argOf('', 'url'), '');
  assert.equal(argOf('[1,2]', 'url'), '', '数组不是对象载荷');
  assert.equal(oneLine('a\n\nb   c', 0), 'a b c');
  assert.equal(oneLine('x'.repeat(50), 10), 'xxxxxxxxxx…');
  assert.equal(hostOfUrl('http://10.0.0.1:811/a?b=1'), '10.0.0.1:811');
  assert.equal(hostOfUrl('demo.example.com/a'), 'demo.example.com', '无 scheme 也要能解析');
  assert.equal(hostOfUrl('http://中文文本'), '', 'punycode 中文域名必须挡掉（否则根节点乱码）');
  assert.equal(hostOfUrl(''), '');
});

test('pocVerdictOf：四态映射（成功/失败/未发送/未构建，不编造）', () => {
  assert.equal(pocVerdictOf('poc_ok').st, 'ok');
  assert.equal(pocVerdictOf('poc_fail').st, 'fail');
  assert.equal(pocVerdictOf('poc_dry_run').st, 'warn');
  assert.equal(pocVerdictOf('').st, 'info');
  assert.equal(pocVerdictOf('未知值').st, 'info', '未知值按未构建，不得猜成成功');
});

test('isMilestoneEvent / parseMilestoneArgs：判定与脏载荷容错', () => {
  assert.equal(isMilestoneEvent({ Kind: 'ms.session' }), true);
  assert.equal(isMilestoneEvent({ Kind: 'audit_poc' }), false);
  assert.equal(isMilestoneEvent(null), false);
  assert.deepEqual(parseMilestoneArgs('{"a":1}'), { a: 1 });
  assert.deepEqual(parseMilestoneArgs('{坏 json'), {});
  assert.deepEqual(parseMilestoneArgs(''), {});
  assert.deepEqual(parseMilestoneArgs('[1]'), {}, '数组不是载荷对象');
});

// ───────────────── 核心：只画关键节点 ─────────────────

/**
 * 一次真实代码审计会话的关键事件（照抄 events.jsonl 的字段形状）。
 *
 * 刻意造出用户形态里的那些要素：
 *   · 缺陷① comment.php：调用 audit_findings ×3 → **AI验证误报**（fake 成用户例子里的第 1 条）
 *   · 缺陷② csrf.php   ：调用 list_audit_files ×2 → **AI验证POC成功 → 上报漏洞**
 *   · 缺陷③ vul_api.php：未构建 POC、判定未完成（不该有结论节点）
 * 其中「同一个工具调用 3 次」正是"调用某个工具多少次"这条诉求的验收点。
 */
function auditEvents(): any[] {
  return [
    { Type: 'info', Kind: 'ms.session', Args: '{"title":"PHP靶场","target":"http://10.0.0.1:811","model":"gpt-x"}' },
    { Type: 'info', Kind: 'ms.audit_scan', Args: '{"candidates":50,"total":177}' },
    { Type: 'info', Kind: 'ms.audit_dedup', Args: '{"total":177,"deduped":66}' },
    { Type: 'info', Kind: 'ms.verify_start', Args: '{"total":15}' },

    // 缺陷① comment.php：audit_findings 被调用 3 次，最终判定为误报
    { Type: 'action', Tool: 'audit_findings', Ref: 'f-0001', Args: '{}' },
    { Type: 'action', Tool: 'audit_findings', Ref: 'f-0001', Args: '{}' },
    { Type: 'action', Tool: 'audit_findings', Ref: 'f-0001', Args: '{}' },
    { Type: 'info', Kind: 'ms.finding_done', Ref: 'f-0001', Args: '{"index":1,"total":15,"rule":"PHP SQL 注入：mysqli_query（污点可达）","loc":"comment.php","risk":4,"status":"false_positive","verdict":"no_poc"}' },

    // 缺陷② csrf.php：list_audit_files 被调用 2 次，实测通过并上报
    { Type: 'action', Tool: 'list_audit_files', Ref: 'f-0002', Args: '{}' },
    { Type: 'action', Tool: 'list_audit_files', Ref: 'f-0002', Args: '{}' },
    { Type: 'action', Kind: 'audit_poc', Tool: 'http_request', Ref: 'f-0002', Args: '{"method":"POST","url":"http://10.0.0.1:811/csrf.php"}' },
    { Type: 'info', Kind: 'ms.finding_done', Ref: 'f-0002', Args: '{"index":2,"total":15,"rule":"PHP SQL 注入：mysqli_query","loc":"csrf.php","risk":4,"status":"confirmed","verdict":"poc_ok","http":200,"evidence":"返回数据库内容"}' },
    { Type: 'action', Tool: 'report_vuln', Ref: 'f-0002', Args: '{"name":"SQL注入","url":"http://10.0.0.1:811/csrf.php","rank":"4"}' },

    // 缺陷③ vul_api.php：未构建 POC、判定未完成 → 不该出现结论节点
    { Type: 'info', Kind: 'ms.finding_done', Ref: 'f-0003', Args: '{"index":3,"total":15,"rule":"PHP 代码注入：call_user_func","loc":"vul_api.php:59","risk":3,"status":"pending","verdict":"no_poc"}' },

    { Type: 'info', Kind: 'ms.verify_done', Args: '{"candidates":15,"confirmed":10,"falsePos":3,"unfinished":2,"pocOk":1}' },

    // 大量"回答型"事件：**必须一个都不进图**
    ...Array.from({ length: 40 }, (_, i) => ({ Type: 'thought', Content: `思考 ${i}：${'很长的一段推理'.repeat(20)}` })),
    ...Array.from({ length: 40 }, (_, i) => ({ Type: 'observation', Content: `观察 ${i}：HTTP 200 ...` })),
    ...Array.from({ length: 20 }, (_, i) => ({ Type: 'info', Content: `进度 ${i}` })),
    // 带 Ref 的"读文件"类工具调用：**不得**创建缺陷分支
    ...Array.from({ length: 30 }, (_, i) => ({ Type: 'action', Tool: 'read_audit_file', Ref: 'f-9999', Args: `{"path":"a${i}.php"}` })),
  ];
}

test('只画关键节点：40 条 thought + 40 条 observation + 20 条 info 一个都不进图', () => {
  const tree = buildSessionMindmap(auditEvents(), { SessionTitle: '审计会话', TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const labels = flat(tree).map((n) => String(n.label || ''));
  assert.ok(!labels.some((l) => l.includes('思考')), 'thought 不得进图（用户："不需要把 AI 每个回答都弄成文字"）');
  assert.ok(!labels.some((l) => l.includes('观察')), 'observation 不得进图');
  assert.ok(!labels.some((l) => l.includes('进度')), 'info 不得进图');
  assert.ok(flat(tree).length < 30, `节点数应很少（关键节点），实际 ${flat(tree).length} 个`);
});

test('缺陷分支只由"结论埋点 / 审计 POC 外发"创建：带 Ref 的读文件调用不建分支', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const findings = byKind(tree, 'finding');
  assert.equal(findings.length, 3, `应只有 3 条真实缺陷分支，实际 ${findings.length} 条（f-9999 空壳分支说明又按 Ref 建了分支）`);
  assert.ok(!findings.some((f) => String(f.label).includes('未命名')), '不得出现"未命名发现"空壳分支');
});

// ───────────────── 用户形态①：根节点 = 启动 <域名> ─────────────────

test('根节点 = 启动 + 域名（用户形态 "启动XXXX.com"）', () => {
  const tree = buildSessionMindmap(auditEvents(), { SessionTitle: '审计会话', TriggerType: '代码审计构建POC', Status: 'done' }, null);
  assert.equal(tree.kind, 'root', '单会话视图的根是目标');
  assert.equal(tree.label, '启动 10.0.0.1:811', `根节点应为"启动 <域名>"，实际：${tree.label}`);
  const noHost = buildSessionMindmap([{ Type: 'thought', Content: 'x' }], { SessionTitle: '无域名会话', Status: 'running' }, null);
  assert.equal(noHost.label, '启动会话 无域名会话', `取不到域名时退化为会话名，实际：${noHost.label}`);
});

// ───────────────── 用户形态②：缺陷 = 从「代码审计」分出的分支 ─────────────────

test('每个缺陷从「代码审计」分出一条分支，缺陷名（含文件）就是该分支节点的标签', () => {
  const tree = buildSessionMindmap(auditEvents(), { SessionTitle: '审计会话', TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const stages = tree.children.filter((c) => c.kind === 'stage');
  // 本会话既做了代码审计，又在缺陷②上 "上报漏洞"（渗透侧动作）→ 两个阶段都成立，与用户画的形态一致
  assert.equal(stages.length, 2, `应有"代码审计"与"AI 渗透"两个阶段，实际 ${stages.length} 个`);
  const audit = stages.find((s) => String(s.label).includes('代码审计'))!;
  assert.ok(audit, '缺少代码审计阶段');
  assert.equal(audit.label, '代码审计（自动构建 POC）');
  assert.equal(audit.children.length, 3, '「代码审计」下分出 3 条缺陷分支');

  const n1 = audit.children[0];
  assert.equal(n1.kind, 'finding');
  assert.equal(n1.label, 'PHP SQL 注入：mysqli_query（污点可达）（comment.php）', '标签 = 漏洞名 + 文件（用户："自动使用漏洞名生成一个节点"）');
  assert.equal(n1.badge, '判定为误报', '徽标回答"是否存在漏洞"');
  assert.equal(n1.status, 'info', '误报用中性色，不得显示为成功/失败');
});

// ───────────────── 用户形态③：每个工具一个节点，次数写在标签上 ─────────────────

test('工具调用：**每个工具一个节点**，次数直接写在标签上（调用工具 X ×N）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const n1 = labelHas(tree, 'comment.php')!;
  const tools = n1.children.filter((c) => c.kind === 'tool');
  assert.equal(tools.length, 1, '缺陷①只调用了 audit_findings 一种工具 → 只有一个工具节点（不再聚合成"工具调用"容器）');
  assert.equal(tools[0].label, '调用工具 audit_findings ×3', `工具节点标签要自带次数，实际：${tools[0].label}`);
  assert.equal(tools[0].badge, '×3', '徽标再强调一次次数');
  assert.ok((tools[0].tips || []).some((t) => t.includes('调用次数：3')), `气泡要给出次数，实际：${JSON.stringify(tools[0].tips)}`);

  const n2 = labelHas(tree, 'csrf.php')!;
  const t2 = n2.children.filter((c) => c.kind === 'tool');
  assert.ok(t2.some((x) => x.label === '调用工具 list_audit_files ×2'), '缺陷②的 list_audit_files ×2');
  assert.ok(t2.some((x) => x.label === '调用工具 http_request ×1'), '审计 POC 外发也算一次工具调用');
});

test('工具节点按调用次数降序（用得多的一眼可见）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const n2 = labelHas(tree, 'csrf.php')!;
  const tools = n2.children.filter((c) => c.kind === 'tool');
  assert.equal(tools[0].label, '调用工具 list_audit_files ×2', '次数多（2）的排前面');
  assert.equal(tools[1].label, '调用工具 http_request ×1');
});
// ───────────────── 用户形态④：链路末端必须是"结论节点" ─────────────────

test('链路末端结论节点：AI验证误报 / AI验证POC成功 / 上报漏洞', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);

  // 缺陷①：误报 → 结论节点就是"AI验证误报"，且**没有**"上报漏洞"
  const n1 = labelHas(tree, 'comment.php')!;
  const v1 = n1.children.filter((c) => c.kind === 'verdict');
  assert.equal(v1.length, 1, '每条链路末端必须恰好一个结论节点');
  assert.equal(v1[0].label, 'AI验证误报', `实际：${v1[0].label}`);
  assert.equal(v1[0].status, 'info');
  assert.equal(v1[0].children.length, 0, '误报没上报，不得出现"上报漏洞"子节点');

  // 缺陷②：POC 成功 → "AI验证POC成功" + 其下"上报漏洞"
  const n2 = labelHas(tree, 'csrf.php')!;
  const v2 = n2.children.filter((c) => c.kind === 'verdict');
  assert.equal(v2.length, 1);
  assert.equal(v2[0].label, 'AI验证POC成功', `实际：${v2[0].label}`);
  assert.equal(v2[0].status, 'ok');
  assert.equal(v2[0].badge, '成功');
  assert.equal(v2[0].children.length, 1, '已上报 → 结论之下再挂一级"上报漏洞"');
  assert.equal(v2[0].children[0].kind, 'report');
  assert.equal(v2[0].children[0].label, '上报漏洞');

  // 缺陷③：未构建 POC + 判定未完成 → **不生成**结论节点（不编造结论）
  const n3 = labelHas(tree, 'vul_api.php')!;
  assert.equal(n3.children.filter((c) => c.kind === 'verdict').length, 0, '未完成不得编造结论节点');
  assert.ok(!labelHas(n3, 'AI验证'), '缺陷③分支里不该出现任何 AI 验证结论');
});

test('结论节点覆盖四种 POC 态（成功/失败/未发送/未构建）', () => {
  const mk = (verdict: string, status: string) => buildSessionMindmap([
    { Type: 'info', Kind: 'ms.finding_done', Ref: 'f-1', Args: JSON.stringify({ rule: 'X', loc: 'a.php', risk: 3, status, verdict }) },
  ], { Status: 'done' }, null);
  assert.equal(byKind(mk('poc_ok', 'confirmed'), 'verdict')[0].label, 'AI验证POC成功');
  assert.equal(byKind(mk('poc_fail', 'confirmed'), 'verdict')[0].label, 'AI验证POC失败');
  assert.equal(byKind(mk('poc_dry_run', 'confirmed'), 'verdict')[0].label, 'AI验证POC未发送');
  assert.equal(byKind(mk('poc_ok', 'false_positive'), 'verdict')[0].label, 'AI验证POC成功',
    '实测通过优先于"判定误报"——POC 真打通了就不该说误报');
  assert.equal(byKind(mk('no_poc', 'false_positive'), 'verdict')[0].label, 'AI验证误报');
  assert.equal(byKind(mk('no_poc', 'pending'), 'verdict').length, 0, '未完成不给结论');
});

// ───────────────── 用户形态⑤：整条链路（用户给的例子逐字复现） ─────────────────

test('整条链路与用户给的形态一致：启动 → 代码审计 → 缺陷 → 工具 → 结论', () => {
  const tree = buildSessionMindmap(auditEvents(), { SessionTitle: '审计会话', TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('代码审计'))!;
  const n1 = audit.children.find((c) => String(c.label).includes('comment.php'))!;
  const n2 = audit.children.find((c) => String(c.label).includes('csrf.php'))!;

  // 逐级路径（与用户画的"线条连接起来"一一对应）
  assert.equal(tree.label, '启动 10.0.0.1:811');
  assert.equal(audit.label, '代码审计（自动构建 POC）');
  assert.equal(n1.label, 'PHP SQL 注入：mysqli_query（污点可达）（comment.php）');
  assert.ok(byLabel(n1, '调用工具 audit_findings ×3'), '缺陷①下应有"调用工具 audit_findings ×3"');
  assert.ok(byLabel(n1, 'AI验证误报'), '缺陷①的链路末端是"AI验证误报"');

  assert.equal(n2.label, 'PHP SQL 注入：mysqli_query（csrf.php）');
  assert.ok(byLabel(n2, '调用工具 list_audit_files ×2'), '缺陷②下应有"调用工具 list_audit_files ×2"');
  assert.ok(byLabel(n2, '调用工具 http_request ×1'), '审计 POC 外发也是一次工具调用');
  const v2 = byLabel(n2, 'AI验证POC成功')!;
  assert.ok(v2, '缺陷②的链路末端是"AI验证POC成功"');
  assert.equal(v2.children[0].label, '上报漏洞', '"上报漏洞"挂在结论之下（形成两级链路）');
});

test('层级 + 结果：层级为 目标→阶段→缺陷→工具/结论；有阶段时终态收口', () => {
  const tree = buildSessionMindmap(auditEvents(), { SessionTitle: '审计会话', TriggerType: '代码审计构建POC', Status: 'done' }, null);
  // 有阶段分支时"结果：会话完成"不再单独占位（否则它在根下与阶段并排，会截断"启动→代码审计→…"主线）
  assert.ok(!tree.children.some((c) => c.kind === 'result'), '有阶段时终态节点收口进根的详情气泡');
  assert.ok(tree.children.every((c) => ['stage', 'error'].includes(c.kind)), '有阶段时根下的非阶段节点只有异常汇总');

  // 没有任何阶段（纯对话会话）时，终态节点仍要保留，否则整张图空得只剩一个根
  const bare = buildSessionMindmap([{ Type: 'thought', Content: 'x' }], { Status: 'done' }, null);
  assert.equal(bare.children[bare.children.length - 1].kind, 'result', '无阶段时结果节点排在最后');

  // 深度校验：工具/结论在缺陷之下（即"缺陷"是它们的父）
  const n1 = labelHas(tree, 'comment.php')!;
  assert.ok(n1.children.every((c) => ['tool', 'verdict'].includes(c.kind)), '缺陷的子节点只能是工具或结论');
});

// ───────────────── 渗透侧：漏洞 URL + 扫描次数 + 爬虫 ─────────────────

function pentestEvents(): any[] {
  return [
    { Type: 'info', Kind: 'ms.session', Args: '{"target":"http://10.0.0.1:811"}' },
    { Type: 'action', Tool: 'crawl_site', Args: '{"url":"http://10.0.0.1:811/"}' },
    { Type: 'action', Tool: 'crawl_site', Args: '{"url":"http://10.0.0.1:811/admin"}' },
    // 同一路径不同 payload 扫 3 次 → 算同一个 URL、扫描 3 次
    { Type: 'action', Tool: 'http_request', Args: '{"url":"http://10.0.0.1:811/search.php?q=1"}' },
    { Type: 'action', Tool: 'http_request', Args: '{"url":"http://10.0.0.1:811/search.php?q=2"}' },
    { Type: 'action', Tool: 'http_request', Args: '{"url":"http://10.0.0.1:811/search.php?q=3"}' },
    // 无漏洞的 URL：扫 1 次，**不列成节点**
    { Type: 'action', Tool: 'http_request', Args: '{"url":"http://10.0.0.1:811/about.php"}' },
    // 存在漏洞的 URL
    { Type: 'action', Tool: 'report_vuln', Args: '{"name":"SQL注入","url":"http://10.0.0.1:811/search.php?q=1","rank":"4"}' },
    { Type: 'action', Tool: 'decode_text', Args: '{}' },
    { Type: 'action', Tool: 'finish', Args: '{}' },
    ...Array.from({ length: 30 }, (_, i) => ({ Type: 'observation', Content: `HTTP 200 观察 ${i}` })),
  ];
}

test('渗透侧：只列存在漏洞的 URL，并给出扫描次数', () => {
  const tree = buildSessionMindmap(pentestEvents(), { SessionTitle: '渗透会话', TriggerType: '自动渗透测试', Status: 'done' }, null);
  const stage = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('AI 渗透'));
  assert.ok(stage, '应有 AI 渗透阶段');
  const group = flat(stage!).find((n) => n.kind === 'group' && String(n.label).includes('存在漏洞的 URL'));
  assert.ok(group, '缺少"存在漏洞的 URL"分组');
  const urlNodes = group!.children;
  assert.equal(urlNodes.length, 1, `只列有漏洞的 URL（about.php 无漏洞不得进图），实际 ${urlNodes.length} 个`);
  assert.equal(urlNodes[0].label, 'http://10.0.0.1:811/search.php');
  assert.ok(String(urlNodes[0].detail).includes('扫描 3 次'), `要写扫描次数，实际：${urlNodes[0].detail}`);
  assert.equal(urlNodes[0].badge, '存在漏洞');
  assert.ok((urlNodes[0].tips || []).some((t) => t.includes('SQL注入')), '漏洞名要进气泡');
  assert.ok(String(stage!.detail).includes('扫描 URL 2 个'), `阶段详情应给出扫描总数（search.php + about.php），实际：${stage!.detail}`);
  assert.ok(String(stage!.detail).includes('存在漏洞 1 个'));
});

test('渗透侧：是否调用爬虫（调用给次数，未调用也要明确说）', () => {
  const withCrawl = buildSessionMindmap(pentestEvents(), { Status: 'done' }, null);
  const crawler = byLabel(withCrawl, '爬虫');
  assert.ok(crawler, '缺少爬虫节点');
  assert.ok(String(crawler!.detail).includes('调用 2 次'), `应给出爬虫调用次数，实际：${crawler!.detail}`);

  const noCrawl = buildSessionMindmap(
    [{ Type: 'action', Tool: 'http_request', Args: '{"url":"http://a/x"}' }],
    { Status: 'done' },
    null,
  );
  const crawler2 = byLabel(noCrawl, '爬虫');
  assert.ok(crawler2, '即使没爬虫也要有节点（回答"是否调用爬虫"）');
  assert.equal(crawler2!.detail, '未调用爬虫');
  assert.equal(crawler2!.status, 'info', '未调用不该显示为成功');
});

test('渗透侧：上报漏洞单独成节点（数量 + 明细进气泡）', () => {
  const tree = buildSessionMindmap(pentestEvents(), { Status: 'done' }, null);
  const rep = flat(tree).find((n) => n.kind === 'report');
  assert.ok(rep, '缺少上报漏洞节点');
  assert.equal(rep!.badge, '1');
  assert.ok((rep!.tips || []).some((t) => t.includes('SQL注入')));
});

test('渗透侧工具同样"每个工具一个节点"（口径与缺陷分支一致）', () => {
  const tree = buildSessionMindmap(pentestEvents(), { Status: 'done' }, null);
  const stage = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('AI 渗透'))!;
  const toolLabels = stage.children.filter((c) => c.kind === 'tool').map((c) => c.label);
  assert.ok(toolLabels.includes('调用工具 http_request ×4'), `http_request 扫了 4 次，实际：${JSON.stringify(toolLabels)}`);
  assert.ok(toolLabels.includes('调用工具 decode_text ×1'));
});

// ───────────────── 层级：任务 → 会话 ─────────────────

test('作用域视图：根是任务，每个会话一个分支，分支内容复用同一套梳理规则', () => {
  const tree = buildScopeMindmap(
    [
      { title: '会话A', status: 'done', meta: '任务 t-1', events: auditEvents(), task: { TriggerType: '代码审计构建POC' } },
      { title: '会话B', status: 'failed', events: pentestEvents(), task: { TriggerType: '自动渗透测试' } },
    ],
    '本地任务测试',
    null,
  );
  assert.equal(tree.kind, 'root');
  assert.ok(String(tree.label).includes('本地任务测试'), '作用域根是任务名（用户："会话的上级根节点是任务"）');
  const sessions = tree.children.filter((c) => c.kind === 'session');
  assert.equal(sessions.length, 2, '每个会话一个分支');
  assert.equal(sessions[0].label, '会话A');
  assert.equal(byKind(sessions[0], 'finding').length, 3, '会话分支内复用同一套规则（缺陷分支）');
  assert.equal(byKind(sessions[0], 'verdict').length, 2, '会话分支内同样有结论节点');
  assert.ok(byKind(sessions[1], 'stage').some((s) => String(s.label).includes('AI 渗透')), '会话B 是渗透会话');
});

test('作用域视图：空会话列表给出可用树（不空白、不抛错）', () => {
  const tree = buildScopeMindmap([], '某任务', null);
  assert.ok(tree.children.length > 0, '空列表也要有提示节点（页签永不空白）');
  assert.ok(buildScopeMindmap(null, '', null).children.length > 0);
});

test('空/异常入参不抛错，且仍产出可用树', () => {
  assert.ok(buildWorkflowMindmap(null, null));
  assert.ok(buildWorkflowMindmap([], {}));
  assert.ok(buildWorkflowMindmap([{ Type: 'action' }], null), '缺字段的 action 不得抛错');
  assert.ok(buildWorkflowMindmap([{ Type: 'action', Tool: 'x', Ref: 'f-1', Args: '{坏' }], null), '脏载荷不得抛错');
  assert.ok(buildSessionMindmap(undefined, undefined));
});

test('无任何埋点/工具的会话：只有会话根 + 结果（不再回退文本解析）', () => {
  const tree = buildSessionMindmap(
    [{ Type: 'thought', Content: '一段很长的推理' }, { Type: 'observation', Content: 'HTTP 200' }],
    { SessionTitle: '空会话', Status: 'running' },
    null,
  );
  assert.equal(tree.kind, 'root');
  assert.equal(tree.children.length, 1, '只有结果节点（thought/observation 不进图）');
  assert.equal(tree.children[0].kind, 'result');
});

test('异常事件（error/warn）单独成节点：用户需要看见的失败', () => {
  const tree = buildSessionMindmap(
    [
      { Type: 'warn', Content: '某工具失败' },
      { Type: 'error', Content: 'LLM 调用失败' },
      { Type: 'thought', Content: '无关推理' },
    ],
    { Status: 'failed' },
    null,
  );
  const err = flat(tree).find((n) => n.kind === 'error');
  assert.ok(err, '缺少异常节点');
  assert.equal(err!.badge, '2');
  assert.ok((err!.tips || []).some((t) => t.includes('LLM 调用失败')));
  assert.ok(!flat(tree).some((n) => String(n.label).includes('无关推理')));
});

// ───────────────── 布局护栏（2026-09-23 新增：连线必须接得上节点） ─────────────────

const layoutNodes = (tree: MindNode): FlowLayoutNode[] => layoutFlow(tree).nodes;

test('布局：横向分层（x = 深度 × 步长），同一深度 x 相同', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const byDepth = new Map<number, Set<number>>();
  for (const n of layoutNodes(tree)) {
    const set = byDepth.get(n.depth) || new Set<number>();
    set.add(n.x);
    byDepth.set(n.depth, set);
  }
  for (const [depth, xs] of byDepth) {
    assert.equal(xs.size, 1, `深度 ${depth} 的节点 x 应一致（保证"从左到右"的列对齐）`);
  }
  const step = FLOW_LAYOUT.nodeWidth + FLOW_LAYOUT.gapX;
  assert.equal(layoutNodes(tree).find((n) => n.depth === 1)!.x, step, '第 1 层 x = 节点宽 + 水平间距');
});

test('布局：同层节点不重叠（垂直方向留够间距）', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const byDepth = new Map<number, FlowLayoutNode[]>();
  for (const n of layoutNodes(tree)) {
    const arr = byDepth.get(n.depth) || [];
    arr.push(n);
    byDepth.set(n.depth, arr);
  }
  for (const [depth, arr] of byDepth) {
    const sorted = arr.slice().sort((a, b) => a.y - b.y);
    for (let i = 1; i < sorted.length; i++) {
      const prevBottom = sorted[i - 1].y + sorted[i - 1].h;
      assert.ok(sorted[i].y >= prevBottom, `深度 ${depth} 上第 ${i} 个节点与上一个重叠（${prevBottom} > ${sorted[i].y}）`);
    }
  }
});

test('布局：每个节点都在画布内，画布尺寸覆盖全部节点', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const { nodes, width, height } = layoutFlow(tree);
  assert.ok(width > 0 && height > 0, '画布必须有尺寸');
  for (const n of nodes) {
    assert.ok(n.x >= 0 && n.y >= 0, `${n.node.label} 坐标为负（${n.x},${n.y}）`);
    assert.ok(n.x + n.w <= width, `${n.node.label} 超出画布右边界`);
    assert.ok(n.y + n.h <= height, `${n.node.label} 超出画布下边界`);
  }
});

test('布局：父节点垂直居中于其子节点（连线呈扇形、不交叉）', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const { nodes } = layoutFlow(tree);
  const byId = new Map(nodes.map((n) => [n.node.id, n]));
  for (const n of nodes) {
    const kids = nodes.filter((c) => c.parentId === n.node.id);
    if (!kids.length) continue;
    const centers = kids.map((k) => k.y + k.h / 2);
    const nCenter = n.y + n.h / 2;
    const expected = (Math.min(...centers) + Math.max(...centers)) / 2;
    assert.ok(Math.abs(nCenter - expected) < 0.01, `${n.node.label} 未居中于子节点（${nCenter} vs ${expected}）`);
    void byId;
  }
});

test('布局：根为 null / 空树 / 单节点都能算（不抛错）', () => {
  assert.deepEqual(layoutFlow(null), { nodes: [], width: 0, height: 0 });
  const single = buildSessionMindmap([], {}, null);
  const l = layoutFlow(single);
  assert.ok(l.nodes.length >= 1, '单节点也要有坐标');
  assert.ok(l.width > 0 && l.height > 0);
});

test('布局：节点高度随 detail 行数增长（基高 + 16）', () => {
  const base: MindNode = { id: 'a', label: 'L', kind: 'tool', status: 'info', children: [] };
  const withDetail: MindNode = { ...base, id: 'b', detail: '第二行' };
  assert.equal(flowNodeHeight(base), FLOW_LAYOUT.nodeHeight);
  assert.equal(flowNodeHeight(withDetail), FLOW_LAYOUT.nodeHeight + 16);
});

test('连线：正交折线从父右边缘连到子左边缘（先横-再竖-再横）', () => {
  const from: FlowLayoutNode = { node: { id: 'p', label: 'p', kind: 'root', status: 'ok', children: [] }, x: 0, y: 0, w: 230, h: 52, parentId: '', depth: 0 };
  const to: FlowLayoutNode = { node: { id: 'c', label: 'c', kind: 'tool', status: 'ok', children: [] }, x: 286, y: 100, w: 230, h: 52, parentId: 'p', depth: 1 };
  const d = flowEdgePath(from, to);
  assert.ok(d.startsWith(`M ${from.x + from.w} ${from.y + from.h / 2}`), `起点必须是父的右边缘中点，实际：${d}`);
  assert.ok(d.trim().endsWith(`${to.x} ${to.y + to.h / 2}`), `终点必须是子的左边缘中点，实际：${d}`);
  assert.ok(d.includes('Q'), '拐角必须是圆角（Q 二次贝塞尔）');
  assert.ok(!d.includes('NaN'), '任何坐标不得为 NaN');
});

test('连线：父子在同一水平线上时退化为一条直线（不出现退化圆角）', () => {
  const mk = (id: string, x: number, y: number): FlowLayoutNode => ({ node: { id, label: id, kind: 'tool', status: 'info', children: [] }, x, y, w: 230, h: 52, parentId: '', depth: 0 });
  const d = flowEdgePath(mk('a', 0, 10), mk('b', 286, 10));
  assert.equal(d, `M 230 36 L 286 36`, `同一水平线应是一条直线，实际：${d}`);
});

test('连线：真实会话的每条连线都不含 NaN、且端点落在节点边缘上', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const { nodes } = layoutFlow(tree);
  const byId = new Map(nodes.map((n) => [n.node.id, n]));
  let cnt = 0;
  for (const n of nodes) {
    if (!n.parentId) continue;
    const from = byId.get(n.parentId)!;
    assert.ok(from, `找不到父节点 ${n.parentId}（连线会断）`);
    const d = flowEdgePath(from, n);
    assert.ok(!d.includes('NaN'), `连线含 NaN：${d}`);
    assert.ok(d.startsWith(`M ${from.x + from.w} ${from.y + from.h / 2} `), '起点应贴在父右边缘');
    assert.ok(d.endsWith(` ${n.x} ${n.y + n.h / 2}`), '终点应贴在子左边缘');
    cnt++;
  }
  assert.ok(cnt >= 8, `真实会话应有足够多的连线，实际 ${cnt} 条`);
});

// ───────────────── 真实会话回归（上一轮"密密麻麻"就是在这里暴露的） ─────────────────

test('真实会话（177 条发现 / 含 133 次读文件、91 次浏览器导航）不再产出上百节点', () => {
  let evs: any[] = [];
  try {
    evs = readFileSync(p('./fixtures/realSessionEvents.jsonl'), 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));
  } catch {
    return; // 真实数据文件不存在（其它机器/CI）→ 跳过，不影响其它用例
  }
  assert.ok(evs.length > 150, `真实事件样本应足够大，实际 ${evs.length} 条`);
  const tree = buildWorkflowMindmap(evs, { SessionTitle: '真实会话', TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const n = flat(tree).length;
  const findings = byKind(tree, 'finding').length;
  assert.ok(n < 80, `真实会话节点数应很少（原实现 221 个），实际 ${n} 个`);
  assert.ok(findings <= 20, `缺陷分支应与真实结论条数同量级（原实现 66 条含 51 条空壳），实际 ${findings} 条`);
  assert.ok(!flat(tree).some((x) => String(x.label).includes('未命名发现')), '不得出现空壳分支');
  // 真实会话里有 91 次 browser_navigate / 133 次 read_audit_file：它们只能以"每个工具一个节点"出现，
  // 绝不展开成一次调用一个节点
  for (const g of byKind(tree, 'tool')) {
    assert.match(String(g.label), /^调用工具 .+ ×\d+$/, `工具节点标签口径应为"调用工具 X ×N"，实际：${g.label}`);
  }
  // 布局护栏在真实数据上也必须成立
  const { nodes, width, height } = layoutFlow(tree);
  assert.equal(nodes.length, n, '每个节点都要有坐标（漏一个连线就断）');
  for (const ln of nodes) {
    assert.ok(ln.x + ln.w <= width && ln.y + ln.h <= height, '真实数据下有节点超出画布');
  }
});

// ───────────────── 折叠 / 展开（2026-09-23 新增） ─────────────────
//
// 用户诉求："继续完成折叠展开的效果，折叠后主线只显示一共上报了多少个漏洞。"

test('折叠：被折节点的后代全部消失，只剩该节点本身', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('代码审计'))!;
  const before = flat(tree).length;
  const out = applyCollapse(tree, new Set([audit.id]));
  const after = flat(out).length;
  assert.ok(after < before, `折叠后节点应变少（${before} → ${after}）`);
  const folded = flat(out).find((n) => n.id === audit.id)!;
  assert.equal(folded.children.length, 0, '被折节点的子节点必须清空');
  assert.ok(!flat(out).some((n) => n.kind === 'finding'), '被折的缺陷分支不得出现在可见树里');
});

test('折叠：主线只显示"一共上报了多少个漏洞"', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('代码审计'))!;
  assert.equal(audit.collapseSummary, '已上报 1 个漏洞', `缺陷②上报了 1 条 → 折叠统计应为"已上报 1 个漏洞"，实际：${audit.collapseSummary}`);

  const out = applyCollapse(tree, new Set([audit.id]));
  const folded = flat(out).find((n) => n.id === audit.id)!;
  assert.equal(folded.label, '已上报 1 个漏洞', `折叠后节点标签就是主线上的统计数，实际：${folded.label}`);
  // 原标签降级为副标题（信息不丢，悬停/气泡仍能看到自己是"代码审计"）
  assert.ok(String(folded.detail).includes('代码审计'), `原标签应降级为 detail，实际：${folded.detail}`);
});

test('折叠：没有上报时退化为"共 N 条缺陷"（绝不空着）', () => {
  const events = [
    { Type: 'info', Kind: 'ms.session', Args: '{"target":"http://a.com"}' },
    { Type: 'info', Kind: 'ms.finding_done', Ref: 'f-1', Args: '{"index":1,"rule":"X","loc":"a.php","status":"false_positive","verdict":"no_poc"}' },
    { Type: 'info', Kind: 'ms.finding_done', Ref: 'f-2', Args: '{"index":2,"rule":"Y","loc":"b.php","status":"pending","verdict":"no_poc"}' },
  ];
  const tree = buildSessionMindmap(events, { Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  assert.equal(audit.collapseSummary, '共 2 条缺陷', `实际：${audit.collapseSummary}`);
  const out = applyCollapse(tree, new Set([audit.id]));
  assert.equal(flat(out).find((n) => n.id === audit.id)!.label, '共 2 条缺陷');
});

test('折叠：渗透阶段的统计口径是"已上报 N 个漏洞"', () => {
  const tree = buildSessionMindmap(pentestEvents(), { Status: 'done' }, null);
  const pentest = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('AI 渗透'))!;
  assert.equal(pentest.collapseSummary, '已上报 1 个漏洞', `实际：${pentest.collapseSummary}`);
});

test('折叠：可折叠的是"有子节点的节点"（阶段/缺陷/分组），叶子不可折', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  for (const n of flat(tree)) {
    if (n.kind === 'tool' || n.kind === 'verdict' || n.kind === 'result' || n.kind === 'report') {
      assert.notEqual(n.collapsible, true, `${n.kind} 节点不该标 collapsible（它是链路末端）`);
    }
  }
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  assert.equal(audit.collapsible, true, '阶段节点必须可折叠');
  const finding = byKind(tree, 'finding')[0];
  assert.equal(finding.collapsible, true, '有工具/结论的缺陷节点可折叠');
});

test('折叠：未折叠时返回原树（引用相等，零开销）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  assert.equal(applyCollapse(tree, new Set()), tree, '空集合应原样返回');
  assert.equal(applyCollapse(tree, null), tree, 'null 应原样返回');
  // 折一个**不存在**的 id：整棵树没变，也应尽量返回原引用
  const out = applyCollapse(tree, new Set(['not-exist-id']));
  assert.deepEqual(flat(out).map((n) => n.label), flat(tree).map((n) => n.label), '折不存在的 id 不应改变树');
});

test('折叠：嵌套折叠（先折根再折阶段）逐层生效', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  // 本夹具既有代码审计（含缺陷）又有渗透（上报 1 个漏洞）→ 根下两个阶段
  const audit = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('代码审计'))!;
  const pentest = tree.children.find((c) => c.kind === 'stage' && String(c.label).includes('渗透'))!;
  assert.ok(audit && pentest, '根下应有代码审计与 AI 渗透两个阶段');
  const before = flat(tree).length;

  const onlyAudit = applyCollapse(tree, new Set([audit.id]));
  assert.equal(onlyAudit.children.length, 2, '折审计阶段不影响其他阶段');
  const folded = onlyAudit.children.find((c) => c.id === audit.id)!;
  assert.equal(folded.children.length, 0, '被折阶段的子节点清空');
  assert.equal(folded.collapsible, false, '折叠后自身不再是可折点（否则会显示"＋"自相矛盾）');
  assert.equal(folded.label, '已上报 1 个漏洞', '折叠后主线只显示上报总数');
  assert.ok(String(folded.detail || '').includes('代码审计'), '原标签移入详情气泡，不丢信息');

  // 折缺陷：缺陷子节点消失，但阶段本身仍展开
  const finding = byKind(tree, 'finding')[0];
  const onlyFinding = applyCollapse(tree, new Set([finding.id]));
  const audit2 = onlyFinding.children.find((c) => c.id === audit.id)!;
  assert.equal(audit2.children.length, audit.children.length, '只折缺陷 → 阶段仍展开（分支数不变）');
  assert.equal(audit2.children.find((c) => c.id === finding.id)!.children.length, 0, '被折缺陷的子节点清空');

  // 折根：可见节点数应大幅下降，且根自己成为唯一可见节点
  const onlyRoot = applyCollapse(tree, new Set([tree.id]));
  assert.equal(flat(onlyRoot).length, 1, '折根后只剩根一个节点');
  assert.ok(before > flat(onlyAudit).length, '折叠必须真的减少可见节点');
});

test('折叠：集合里"已不在树里"的 id 会被剔除（防集合无限增长）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const set = new Set([audit.id, 'stale-1', 'stale-2']);
  applyCollapse(tree, set);
  assert.ok(!set.has('stale-1') && !set.has('stale-2'), '不存在的 id 应被清掉');
  assert.ok(set.has(audit.id), '真实存在的 id 必须保留（否则折叠状态会自己弹开）');
});

// ───────────────── 折叠展开重做（2026-09-23 用户实测反馈：折了再也展不开） ─────────────────
//
// 用户原话："当点击折叠直接就把整个节点全部折叠了，然后再也无法展开。"
// 根因：旧 `applyCollapse` 末尾是 `if (seen.size !== set.size) { set.clear(); ... }`，
// 而 `seen` 只在"节点命中折叠"时才 add ⇒ **集合里只要有一个 id 在当前树里找不到，
// 整个集合就被就地清空**；又因为它是 `ref` 内部那个 Set，Vue 看不到 `set` 本身被替换，
// 组件不重渲染 ⇒ 现象就是"折下去之后再也展不开，再点也没反应"。

test('折叠回归：集合里混入陈旧 id 时，真实折叠项绝不能被连带清空（"折了展不开"根因）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const set = new Set(['stale-1', audit.id, 'stale-2']);
  const out = applyCollapse(tree, set);
  assert.equal(flat(out).length < flat(tree).length, true, '真实折叠项必须生效（旧实现会整集清空 ⇒ 什么也没折）');
  assert.ok(set.has(audit.id), '真实折叠项绝不能被连带清空');
  assert.ok(!set.has('stale-1') && !set.has('stale-2'), '只清真正陈旧的 id');
});

test('折叠回归：反复折叠/展开同一个节点，每次都能正确往返（不粘死）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const set = new Set<string>();
  for (let i = 0; i < 3; i++) {
    set.add(audit.id);
    const folded = applyCollapse(tree, set);
    assert.ok(set.has(audit.id), `第 ${i + 1} 轮折叠后集合里必须还有该 id`);
    assert.equal(folded.children.find((c) => c.id === audit.id)!.children.length, 0, '折叠生效');
    set.delete(audit.id);
    const opened = applyCollapse(tree, set);
    assert.ok(opened.children.find((c) => c.id === audit.id)!.children.length > 0, `第 ${i + 1} 轮展开必须恢复子节点`);
  }
});

test('折叠：`expanded` 集合中的 id 即使出现在 collapsed 里也保持展开（用户意图压过自动折叠）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const collapsed = new Set([audit.id]);
  const out = applyCollapse(tree, collapsed, new Set([audit.id]));
  const kept = out.children.find((c) => c.id === audit.id)!;
  assert.ok(kept.children.length > 0, 'expanded 里的节点必须保持展开');
  assert.equal(kept.label, audit.label, '展开态节点标签不该被替换成统计数');
});

// ───────────────── 自动折叠（分支多 / 链路长） ─────────────────
//
// **一次失败设计的回归（2026-09-23 实测打回）**：第一版判据是"后代总数 ≥12 或层数 ≥3"，
// 于是 `代码审计` 阶段节点（下面挂全部缺陷）**必然**命中 ⇒ 整张图被折成
// "启动 → 共 N 条缺陷" **两个节点**。用户原话："现在怎么只有一个流程节点了，
// 我上面重构后的这个效果怎么没有了呢"。故现行判据把**骨架节点排除在外**。

test('自动折叠：骨架节点（root/stage/session/result）**永不**自动折叠（"整张图被折成一行"的回归）', () => {
  // 阶段节点挂 30 个缺陷 —— 旧判据（后代 ≥12）必然命中，新判据必须放过
  const t: MindNode = {
    id: 'r', label: '启动 x.com', kind: 'root', status: 'info', children: [
      {
        id: 'st', label: '代码审计', kind: 'stage', status: 'info', children: Array.from({ length: 30 }, (_, i) => ({
          id: 'f' + i, label: '缺陷' + i, kind: 'finding' as const, status: 'info' as const, children: [],
        })),
      },
    ],
  };
  const ids = autoCollapseIds(t);
  assert.ok(!ids.includes('st'), '代码审计阶段不得被自动折叠（否则整张图只剩两行）');
  assert.ok(!ids.includes('r'), '根节点不得被自动折叠');
  assert.equal(ids.length, 0, `骨架节点不该产生任何自动折叠建议，实际：${ids.join(',')}`);
});

test('自动折叠：真实审计会话（15 条缺陷）不会被折成一行', () => {
  const events: any[] = [
    { Type: 'info', Kind: 'ms.session', Args: '{"title":"靶场","target":"http://10.0.0.1:811"}' },
    { Type: 'info', Kind: 'ms.audit_scan', Args: '{"candidates":50,"total":177}' },
  ];
  for (let i = 1; i <= 15; i++) {
    const ref = 'f-' + i;
    events.push({ Type: 'action', Tool: 'audit_findings', Ref: ref, Args: '{}' });
    events.push({
      Type: 'info', Kind: 'ms.finding_done', Ref: ref,
      Args: JSON.stringify({ index: i, total: 15, rule: 'PHP SQL 注入', loc: 'f' + i + '.php', status: 'false_positive', verdict: 'no_poc' }),
    });
  }
  const tree = buildSessionMindmap(events, { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  assert.ok(flat(tree).length > 20, `夹具本身要足够大（实际 ${flat(tree).length} 个节点），否则这条回归没意义`);
  const out = applyCollapse(tree, new Set(autoCollapseIds(tree)));
  assert.ok(flat(out).length > 20, `自动折叠后必须仍能看到完整流程，实际只剩 ${flat(out).length} 个节点`);
  // 且"每个缺陷一条分支、分支带工具与结论"这个形态必须还在
  assert.equal(byKind(out, 'finding').length, 15, '15 条缺陷分支都应可见');
  assert.ok(byKind(out, 'verdict').length > 0, '验证结论节点应可见');
});

test('自动折叠：真正"分支非常多"的枝（直接子节点 ≥8）才折，且不碰骨架', () => {
  const mk = (n: number, ...rest: MindNode[]): MindNode => ({
    id: 'g', label: '分组', kind: 'group', status: 'info', children: Array.from({ length: n }, (_, i) => ({
      id: 'c' + i, label: 'c' + i, kind: 'result' as const, status: 'info' as const, children: [],
    })).concat(rest),
  });
  assert.ok(autoCollapseIds({ id: 'r', label: 'R', kind: 'root', status: 'info', children: [mk(8)] } as MindNode).includes('g'),
    '直接子节点 8 个应命中"分支非常多"');
  assert.ok(!autoCollapseIds({ id: 'r', label: 'R', kind: 'root', status: 'info', children: [mk(7)] } as MindNode).includes('g'),
    '直接子节点 7 个不该命中（阈值是 8）');
});

test('自动折叠：链路太长的枝（子树 ≥4 层）被建议折叠', () => {
  // 每层只有一个子节点 → 直接子节点数恒为 1（够不到"分支多"）⇒ 只能靠"链路长"命中。
  // 层级口径：`subtreeDepth` 里叶子 = 0，故"≥4 层"意味着顶层子节点往下还有 4 级。
  const chain: MindNode = {
    id: 'r2', label: 'R', kind: 'root', status: 'info', children: [
      {
        id: 'c1', label: 'L1', kind: 'group', status: 'info', children: [
          {
            id: 'c2', label: 'L2', kind: 'group', status: 'info', children: [
              {
                id: 'c3', label: 'L3', kind: 'group', status: 'info', children: [
                  {
                    id: 'c4', label: 'L4', kind: 'group', status: 'info', children: [
                      { id: 'c5', label: 'L5', kind: 'result', status: 'info', children: [] },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      },
    ],
  };
  assert.ok(autoCollapseIds(chain).includes('c1'), '链路 ≥4 层的枝应在自动折叠建议里');
  // 反向验证：少一级就不该命中（否则阈值写错了也看不出）
  const shallower: MindNode = { ...chain.children[0], children: [chain.children[0].children[0].children[0]] };
  assert.ok(!autoCollapseIds({ ...chain, children: [shallower] }).includes('c1'), '不足 4 层不应触发链路长判据');
});

test('折叠回归：折叠态的节点在**原树**里仍判定为"有子节点"（双击/角标/右键靠它才能展开）', () => {
  const tree = buildSessionMindmap(auditEvents(), { Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const out = applyCollapse(tree, new Set([audit.id]));
  const foldedCopy = out.children.find((c) => c.id === audit.id)!;
  // 折叠副本里 children 被清空 —— 这正是"拿可见树判 isBranch 会导致展不开"的原因
  assert.equal(foldedCopy.children.length, 0, '折叠副本的子节点被清空（预期）');
  // 但**原树**里它依然有子节点 ⇒ 渲染层只要回原树判能力，就一定能展开回来
  const original = tree.children.find((c) => c.id === audit.id)!;
  assert.ok(original.children.length > 0, '原树里折叠过的节点必须仍保留子节点（否则再也展不开）');
});

test('交互接线：能力判断全部基于原树，不得用可见树（"折了展不开"的第二次回归）', () => {
  // activeNode / 双击 / 右键都必须查 tree，不能查 visibleTree
  assert.ok(componentSrc.includes('findNode(tree.value, activeId.value)'), 'activeNode 必须查原树');
  assert.ok(/function onNodeDblClick[\s\S]*?findNode\(tree\.value, n\.id\)/.test(componentSrc),
    '双击必须在原树里取节点（否则折叠态 isBranch 为 false ⇒ 直接 return）');
  assert.ok(/menuNode\.value = findNode\(tree\.value, n\.id\)/.test(componentSrc),
    '右键菜单节点必须在原树里取（否则"展开该节点"菜单项会被 v-if 挡掉）');
  assert.ok(componentSrc.includes('activeVisible'), '角标显示条件需要"可见性"与"可折性"分开判断');
});

// ───────────────── 右键菜单 + 选中角标 + 双击 的渲染层接线 ─────────────────

test('交互接线：右键菜单 / 选中角标 / 双击 三条入口都在，且共用同一个折叠函数', () => {
  assert.ok(componentSrc.includes('@contextmenu.stop.prevent="onNodeContextMenu('), '节点未接右键菜单');
  assert.ok(componentSrc.includes('@dblclick.stop="onNodeDblClick('), '节点未接双击折叠');
  assert.ok(componentSrc.includes('class="wfmm-menu"'), '缺少右键菜单浮层');
  assert.ok(componentSrc.includes('@click="menuToggleCollapse()"'), '菜单缺少"折叠/展开该节点"');
  assert.ok(componentSrc.includes('@click="menuExpandSubtree()"'), '菜单缺少"展开该节点及其全部后代"');
  assert.ok(componentSrc.includes('@click="menuToggleAll()"'), '菜单缺少"折叠/展开全部"');
  // 角标必须只给**选中的那个**节点画（旧实现给每个有子节点的节点都挂，图上一片 ＋/－ 噪声）
  assert.ok(componentSrc.includes('v-if="activeVisible && activeNode && isBranch(activeNode)"'), '角标应只对选中节点渲染');
  assert.ok(componentSrc.includes("left: (activeLayout.x + activeLayout.w + 2) + 'px'"), '角标应贴在选中节点右边缘');
  // 三条入口必须共用同一个 toggleCollapse（否则行为会分叉）
  assert.ok(componentSrc.includes('@click.stop="toggleCollapse(activeNode)"'), '角标未接 toggleCollapse');
  assert.ok(/function onNodeDblClick[\s\S]*?toggleCollapse\(n\)/.test(componentSrc), '双击未复用 toggleCollapse');
  assert.ok(/function menuToggleCollapse[\s\S]*?toggleCollapse\(n\)/.test(componentSrc), '菜单未复用 toggleCollapse');
});

test('交互接线：自动折叠在组件里派生（不污染手动集合），且用户展开能压过自动建议', () => {
  assert.ok(componentSrc.includes('autoCollapseIds(tree.value)'), '组件未调用 autoCollapseIds');
  assert.ok(componentSrc.includes('expandedByUser'), '缺少"用户显式展开"集合（没有它会出现"展开又被自动折回去"）');
  assert.ok(componentSrc.includes('effectiveCollapsed'), '缺少"手动 ∪ 自动"的生效集合');
  // 生效集合必须是**新建**的 Set（不能就地把自动建议塞进 collapsed，否则自动项会被写进用户手动集合、无法撤销）
  assert.ok(/const s = new Set\(collapsed\.value\)[\s\S]*?for \(const id of autoCollapsed\.value\) s\.add\(id\)/.test(componentSrc),
    '生效集合应新建 Set 后并入自动建议');
  // 每次切换都要换新 Set：ref<Set> 只有 .value 被赋新对象时才会触发响应式
  assert.ok(/function toggleCollapse[\s\S]*?collapsed\.value = next/.test(componentSrc), 'toggleCollapse 必须整体替换 Set');
});

test('交互接线：选中态与 Esc 层级（菜单 → 气泡 → 全屏）', () => {
  assert.ok(componentSrc.includes('is-active'), '缺少选中态类名');
  assert.ok(componentSrc.includes('isFolded(n.node)'), '节点折叠态必须走 isFolded（统一口径）');
  assert.ok(/if \(menuNode\.value\)[\s\S]*?closeMenu\(\)[\s\S]*?if \(popupPinned\.value\)/.test(componentSrc),
    'Esc 顺序应为 菜单 → 气泡 → 全屏');
});

test('折叠：collapsedLabel 兜底为"共 N 项"（无 collapseSummary 时）', () => {
  const n: MindNode = {
    id: 'x', label: 'X', kind: 'group', status: 'info', children: [
      { id: 'x1', label: 'a', kind: 'tool', status: 'info', children: [] },
      { id: 'x2', label: 'b', kind: 'tool', status: 'info', children: [
        { id: 'x21', label: 'c', kind: 'tool', status: 'info', children: [] },
      ] },
    ],
  };
  assert.equal(collapseChildCount(n), 3, '后代总数=2 个直接子 + 1 个孙');
  assert.equal(collapsedLabel(n), '共 3 项', `实际：${collapsedLabel(n)}`);
  assert.ok(collapsedLabel({ ...n, collapseSummary: '已上报 2 个漏洞' }).includes('2 个漏洞'), '自带 summary 优先');
});

test('折叠：折叠后布局重算，画布明显变小且无越界', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const full = layoutFlow(tree);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const folded = layoutFlow(applyCollapse(tree, new Set([audit.id])));
  assert.ok(folded.nodes.length < full.nodes.length, '折叠后布局节点数应变少');
  assert.ok(folded.height < full.height, '折叠后画布应更矮');
  for (const n of folded.nodes) {
    assert.ok(n.x + n.w <= folded.width && n.y + n.h <= folded.height, '折叠后有节点越界');
    assert.ok(n.x >= 0 && n.y >= 0, '折叠后有节点坐标为负');
  }
});

test('折叠：折叠后的可见树仍满足全部布局不变量（不重叠 / 父居中于子）', () => {
  const tree = buildSessionMindmap(auditEvents(), { TriggerType: '代码审计构建POC', Status: 'done' }, null);
  const audit = tree.children.find((c) => c.kind === 'stage')!;
  const finding = byKind(tree, 'finding')[1];
  const { nodes } = layoutFlow(applyCollapse(tree, new Set([finding.id])));
  const byDepth = new Map<number, FlowLayoutNode[]>();
  for (const n of nodes) {
    const arr = byDepth.get(n.depth) || [];
    arr.push(n);
    byDepth.set(n.depth, arr);
  }
  for (const [depth, arr] of byDepth) {
    const sorted = arr.slice().sort((a, b) => a.y - b.y);
    for (let i = 1; i < sorted.length; i++) {
      assert.ok(sorted[i].y >= sorted[i - 1].y + sorted[i - 1].h, `折叠后深度 ${depth} 出现重叠`);
    }
  }
  for (const n of nodes) {
    const kids = nodes.filter((c) => c.parentId === n.node.id);
    if (!kids.length) continue;
    const centers = kids.map((k) => k.y + k.h / 2);
    const expect = (Math.min(...centers) + Math.max(...centers)) / 2;
    assert.ok(Math.abs(n.y + n.h / 2 - expect) < 0.01, `折叠后 ${n.node.label} 未居中于子节点`);
  }
  void audit;
});

test('折叠：作用域视图根也带统计（共 N 条会话）', () => {
  const tree = buildScopeMindmap(
    [{ title: 'A', status: 'done', events: auditEvents() }],
    '任务X',
    null,
  );
  assert.equal(tree.collapseSummary, '共 1 条会话', `实际：${tree.collapseSummary}`);
  const out = applyCollapse(tree, new Set([tree.id]));
  assert.equal(flat(out).length, 1, '折根后只剩根自己');
});

// ───────────────── 全屏（2026-09-23 新增，渲染层接线） ─────────────────

test('全屏：接线完整（按钮 / 状态 / 类名 / 降级 / Esc / 卸载清理）', () => {
  assert.ok(componentSrc.includes('Wfmm.Action.Fullscreen'), '缺少「全屏」按钮文案');
  assert.ok(componentSrc.includes('Wfmm.Action.ExitFullscreen'), '缺少「退出全屏」按钮文案');
  assert.ok(componentSrc.includes("@click=\"toggleFullscreen\""), '按钮未接全屏切换');
  assert.ok(componentSrc.includes("is-fullscreen"), '缺少全屏态类名（降级铺满要用）');
  assert.ok(componentSrc.includes('requestFullscreen'), '未使用浏览器全屏 API');
  assert.ok(componentSrc.includes('fullscreenchange'), '未监听 fullscreenchange（F11 退出后按钮文案会卡住）');
  assert.ok(/isFullscreen\.value\)\s*exitFullscreen\(\)/.test(componentSrc), 'Esc 应先关气泡再退全屏');
  assert.ok(componentSrc.includes("removeEventListener('fullscreenchange'"), '卸载时未移除监听');
  assert.ok(componentSrc.includes('document.exitFullscreen()'), '卸载/退出时未真正退出全屏');
});

// ───────────────── 渲染层接线（组件已改为模板 + SVG 连线，护栏随实现更新） ─────────────────

test('渲染层：节点是绝对定位的 HTML 气泡框（不是 SVG 文本）', () => {
  assert.ok(componentSrc.includes('v-for="n in layout.nodes"'), '节点必须遍历布局算出的坐标表');
  assert.ok(componentSrc.includes("left: n.x + 'px'"), '节点用布局 x 绝对定位');
  assert.ok(componentSrc.includes("top: n.y + 'px'"), '节点用布局 y 绝对定位');
  assert.ok(componentSrc.includes("width: n.w + 'px'"), '节点用布局宽度（连线才接得上）');
});

test('渲染层：连线用 SVG 正交折线，且颜色按子节点状态', () => {
  assert.ok(componentSrc.includes('<svg class="wfmm-edges"'), '缺少 SVG 连线层');
  assert.ok(componentSrc.includes('flowEdgePath(from, n)'), '连线必须用纯函数的折线路径');
  assert.ok(componentSrc.includes("'e-' + e.status"), '连线按子节点状态上色');
  assert.ok(componentSrc.includes('class="wfmm-edge"'), '缺少连线样式类');
});

test('渲染层：标签单行省略（固定宽度是连线能对齐的前提）', () => {
  const css = utilSrc;
  void css;
  assert.ok(componentSrc.includes('text-overflow: ellipsis'), '标签必须单行省略，否则节点宽度会撑开、连线错位');
  assert.ok(componentSrc.includes('white-space: nowrap'), '单行省略需要 nowrap');
  assert.ok(componentSrc.includes('.wfmm-canvas'), '缺少画布容器样式');
});

test('渲染层：每个节点悬停/点击都能出详情气泡', () => {
  assert.ok(componentSrc.includes('@mouseenter="onNodeEnter('), '缺少悬停出气泡');
  assert.ok(componentSrc.includes('@click.stop="onNodePick('), '点击出气泡且必须阻断冒泡（否则刚打开就被"点空白关闭"关掉）');
  assert.ok(componentSrc.includes('@click="onViewportClick"'), '缺少"点击空白关闭"');
});

test('渲染层：技能显示名接线（组件自建表 / 面板传配置，缺一处就退化成工具名）', () => {
  assert.ok(componentSrc.includes('buildToolSkillMap('), '组件未从技能库配置编译技能表');
  assert.ok(componentSrc.includes('props.aiConfig?.skills'), '组件未取面板传入的技能配置');
  assert.ok(componentSrc.includes('scopeGroups'), '作用域视图接线缺失');
  assert.ok(panelSrc.includes(':ai-config='), '面板未把 AI 配置传给导图组件');
});

test('技能名拼接口径：导图侧实现与 aiSkillMap.skillLabelOf 一致', () => {
  const map = buildToolSkillMap([{ name: '文件读取', tools: ['read_audit_file', 'file_read'] }]);
  assert.equal(skillLabelOf('read_audit_file', map), skillLabelOf('file_read', map), '同一技能的多个工具应给出同一技能名');
  const map2 = buildToolSkillMap([{ name: 'A', tools: ['t'] }, { name: 'B', tools: ['t'] }]);
  assert.ok(skillLabelOf('t', map2).includes(' / '), '多绑定应以 " / " 连接');
  assert.equal(skillLabelOf('未绑定工具', map), '', '未绑定不得编造技能名');
});

test('技能名只进气泡不进节点标签（节点保持一行可读）', () => {
  const tips = utilSrc.match(/function toolTips[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(tips.includes('skillLabelOf('), '工具气泡未用技能名');
  const label = utilSrc.match(/function toolNodeLabel[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(!label.includes('skillLabelOf('), '工具节点标签不得塞技能名，否则标签过长、宽度失控');
});

// ───────────────── 文案护栏：新增节点文案必须走语言包（不得硬编码） ─────────────────

test('节点文案全部走语言包（四端语言包约定的导图侧落点）', () => {
  // 用户形态里的五个节点文案必须通过 tt('Wfmm.Node.*') 取，不得在代码里写字面量
  for (const key of ['Wfmm.Node.StartTarget', 'Wfmm.Node.StartSession', 'Wfmm.Node.CallTool',
    'Wfmm.Node.AiVerifyFalsePositive', 'Wfmm.Node.AiVerifyPocOk', 'Wfmm.Node.ReportVuln']) {
    assert.ok(utilSrc.includes(`tt('${key}')`), `缺少语言包取文案：${key}`);
  }
  assert.ok(!/label:\s*'AI验证/.test(utilSrc), '不得硬编码"AI验证…"字样（必须走语言包）');
});

test('语言包：中英键集一致，且新节点文案已就位', () => {
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
  const leaves = (o: any, prefix = ''): string[] => {
    const out: string[] = [];
    for (const k of Object.keys(o)) {
      const v = o[k];
      const np = prefix ? `${prefix}.${k}` : k;
      if (v && typeof v === 'object') out.push(...leaves(v, np));
      else out.push(np);
    }
    return out;
  };
  const s1 = new Set(leaves(cn));
  const s2 = new Set(leaves(en));
  const onlyCn = [...s1].filter((k) => !s2.has(k));
  const onlyEn = [...s2].filter((k) => !s1.has(k));
  assert.deepEqual(onlyCn, [], `英文包缺键：${onlyCn.slice(0, 10).join(', ')}`);
  assert.deepEqual(onlyEn, [], `中文包缺键：${onlyEn.slice(0, 10).join(', ')}`);

  // 用户形态里出现的节点文案逐字校验（中文侧）
  assert.equal(cn.Wfmm.Node.StartTarget, '启动');
  assert.equal(cn.Wfmm.Node.CallTool, '调用工具');
  assert.equal(cn.Wfmm.Node.AiVerifyFalsePositive, 'AI验证误报');
  assert.equal(cn.Wfmm.Node.AiVerifyPocOk, 'AI验证POC成功');
  assert.equal(cn.Wfmm.Node.ReportVuln, '上报漏洞');
  assert.equal(cn.Wfmm.Title, '工程流程图', '页签/标题已更名为「工程流程图」');
  assert.ok(cn.Wfmm.Label.NodeCount, '缺少节点数字段 Wfmm.Label.NodeCount');
  assert.ok(en.Wfmm.Label.NodeCount, '英文包同样要有 Wfmm.Label.NodeCount');
  // 英文包里不得残留中文（护栏会拦下）
  assert.ok(!/[\u4e00-\u9fa5]/.test(en.Wfmm.Node.AiVerifyFalsePositive || ''), '英文包不得残留中文');
});

test('页签文案：AI 渗透代理页签已改名「工程流程图」', () => {
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
  assert.equal(cn.ai.tabs.workflowLog, '工程流程图');
  assert.equal(en.ai.tabs.workflowLog, 'Workflow Diagram');
});

// ============================================================================
// 折叠时**视图不动**（2026-09-23 实测打回第二轮）
// ============================================================================
//
// 用户原话："折叠之后这个图感觉会自动缩放，然后就找不到刚刚折叠的那个节点了…
//           这个折叠和展开应该要保证在这个过程中不要缩放和移动这个思维图"。
//
// 两个位移来源，各修一处，两个都要有护栏：
//   A. **自动适应触发**：判据里含 `layout.width/height` ⇒ 折一次必重置缩放并 fitView。
//   B. **布局行位回收**：折叠压掉子树 ⇒ 行位回收 ⇒ 该节点自己及其后兄弟整体上移。
//     （实测折叠一个缺陷节点：它自己 y 70 → 0，同层后面两个兄弟各上移 100~130px。）

test('折叠不动视图：自动适应判据里**不得**含画布尺寸/节点数（否则一折就缩放）', () => {
  // 定位 fitView 的那个 watch 的判据块
  const m = componentSrc.match(/watch\(\s*\(\)\s*=>\s*\[([\s\S]*?)\]\s*\.join/);
  assert.ok(m, '找不到"重新适应窗口"的 watch 判据');
  const deps = m![1];
  assert.ok(!/layout\.value\.(width|height)/.test(deps),
    '判据里不得出现 layout.width/height —— 折叠必然改变画布尺寸，放进去等于"每折一次就缩放一次"');
  assert.ok(!/visibleTree|nodeCount\.value,/.test(deps),
    '判据里不得含"可见节点数"这类随折叠变化的数量（同样会导致一折就重新适应）');
  // 必须保留的"换图"语义量（否则切会话/切作用域不重新适应）
  assert.ok(/nodeCount\.value > 1/.test(deps), '判据应保留"有无数据"（空态 ↔ 有数据才需适应）');
  assert.ok(/tree\.value\.label/.test(deps), '判据应保留"根标签变了"（换会话要重新适应）');
  assert.ok(/isScopeView\.value/.test(deps), '判据应保留"是否多会话视图"（视图形态切换要重新适应）');
});

test('折叠不动视图：切换图时清空折叠锚点（换会话不该沿用上一张图的锚）', () => {
  assert.ok(/anchor\.value = null/.test(componentSrc), '重新适应前必须清空 anchor');
});

test('折叠锚定布局：被折叠的节点 y **原位不动**，其它节点整体刚体平移', () => {
  // 阶段A 挂 3 个缺陷、每个缺陷 3 个叶子；后面还有阶段B/C
  const leaf = (id: string): MindNode => ({ id, label: id, kind: 'tool' } as MindNode);
  const br = (id: string, kids: MindNode[], kind = 'stage'): MindNode =>
    ({ id, label: id, kind, children: kids } as MindNode);
  const root = br('root', [
    br('s1', [
      br('d1', [leaf('t1'), leaf('t2'), leaf('t3')]),
      br('d2', [leaf('t4'), leaf('t5'), leaf('t6')]),
      br('d3', [leaf('t7'), leaf('t8'), leaf('t9')]),
    ]),
    br('s2', [leaf('u1'), leaf('u2'), leaf('u3')]),
    br('s3', [leaf('v1'), leaf('v2'), leaf('v3')]),
  ], 'root');

  const before = layoutFlow(root);
  const yOf = (L: { nodes: FlowLayoutNode[] }, id: string) =>
    L.nodes.find((n) => n.node.id === id)!.y;

  // 折叠 d1，锚定 d1 原位
  const vis = applyCollapse(root, new Set(['d1']), new Set());
  const anchored = layoutFlowAnchored(vis, 'd1', yOf(before, 'd1'));

  assert.equal(yOf(anchored, 'd1'), yOf(before, 'd1'),
    '被折叠的节点必须留在原来的 y —— 这就是"折叠后还找得到那个节点"的前提');

  // 没有锚定时确实会跳（反向验证：证明这个护栏测的是真东西）
  const plain = layoutFlow(vis);
  assert.notEqual(yOf(plain, 'd1'), yOf(before, 'd1'),
    '反向验证：不加锚点时 d1 会位移（否则这条用例测不出任何东西）');

  // 刚体平移：其它节点也一起平移**同一个 delta**，相对关系不变
  const delta = yOf(anchored, 'd1') - yOf(plain, 'd1');
  for (const id of ['s2', 's3', 'root', 's1']) {
    assert.equal(yOf(anchored, id) - yOf(plain, id), delta,
      `${id} 应与锚点同步平移同一个 delta（刚体平移，不改变相对位置）`);
  }
});

test('折叠锚定布局：折叠整支与来回折展，锚点每次都能守住', () => {
  const leaf = (id: string): MindNode => ({ id, label: id, kind: 'tool' } as MindNode);
  const br = (id: string, kids: MindNode[], kind = 'stage'): MindNode =>
    ({ id, label: id, kind, children: kids } as MindNode);
  const root = br('root', [
    br('s1', [br('d1', [leaf('t1'), leaf('t2')]), br('d2', [leaf('t3'), leaf('t4')])]),
    br('s2', [leaf('u1'), leaf('u2')]),
  ], 'root');
  const yOf = (L: { nodes: FlowLayoutNode[] }, id: string) =>
    L.nodes.find((n) => n.node.id === id)!.y;

  // 折叠整支 s1
  const a1 = layoutFlow(root);
  const v1 = applyCollapse(root, new Set(['s1']), new Set());
  const r1 = layoutFlowAnchored(v1, 's1', yOf(a1, 's1'));
  assert.equal(yOf(r1, 's1'), yOf(a1, 's1'), '折整支：s1 原位不动');

  // 再展开（锚点用上一步的坐标）
  const v2 = applyCollapse(root, new Set(), new Set());
  const r2 = layoutFlowAnchored(v2, 's1', yOf(r1, 's1'));
  assert.equal(yOf(r2, 's1'), yOf(r1, 's1'), '展开：s1 仍原位不动（来回折展都不漂）');
});

test('折叠锚定布局：无锚点 / 锚点不存在时**等价** layoutFlow（零副作用）', () => {
  const leaf = (id: string): MindNode => ({ id, label: id, kind: 'tool' } as MindNode);
  const root = { id: 'root', label: 'root', kind: 'root', children: [leaf('a'), leaf('b')] } as MindNode;
  const plain = layoutFlow(root);

  const noAnchor = layoutFlowAnchored(root, null, 0);
  assert.deepEqual(noAnchor.nodes.map((n) => [n.node.id, n.y]), plain.nodes.map((n) => [n.node.id, n.y]),
    'anchorId 为 null 时必须与 layoutFlow 完全一致');
  assert.equal(noAnchor.anchorPad, undefined, '无锚定时不产生 anchorPad');

  const ghost = layoutFlowAnchored(root, '不存在', 999);
  assert.deepEqual(ghost.nodes.map((n) => [n.node.id, n.y]), plain.nodes.map((n) => [n.node.id, n.y]),
    '锚点 id 不在树里时也必须退化成 layoutFlow');
});

test('折叠锚定布局：锚点把内容推出画布顶部时给出 anchorPad（渲染层据此补偿）', () => {
  // **展开**才会产生 anchorPad（折叠是回收行位、内容变矮，锚定只会把内容往下拉；
  // 展开是新增行位、内容变高，锚定要把内容往上拉 ⇒ 顶部会被推出画布）。
  const leaf = (id: string): MindNode => ({ id, label: id, kind: 'tool' } as MindNode);
  const br = (id: string, kids: MindNode[], kind = 'stage'): MindNode =>
    ({ id, label: id, kind, children: kids } as MindNode);
  const root = br('root', [
    br('s1', [leaf('a1'), leaf('a2'), leaf('a3'), leaf('a4'), leaf('a5')]),
    br('s2', [leaf('b1'), leaf('b2')]),
  ], 'root');

  // 折叠态的布局（s1 收成 1 行）
  const folded = applyCollapse(root, new Set(['s1']), new Set());
  const L0 = layoutFlow(folded);
  const s2y = L0.nodes.find((n) => n.node.id === 's2')!.y;

  // 展开并锚定 s2（靠下那支）⇒ 要为上方新长出的 5 行腾地方，顶部被推出画布
  const L = layoutFlowAnchored(root, 's2', s2y);
  assert.ok((L.anchorPad || 0) > 0, '展开时锚定靠下的节点应产生正的 anchorPad（顶部被推出画布）');
  assert.ok(L.nodes.every((n) => n.y >= 0), '补偿后所有节点 y 必须非负（负坐标会被视口裁掉）');
  // 画布高度要随之增大，否则底部内容超出画布被裁
  const maxBottom = Math.max(...L.nodes.map((n) => n.y + n.h));
  assert.ok(L.height >= maxBottom, `画布高度(${L.height})必须容下最底部节点(${maxBottom})`);

  // 渲染层必须把这个 pad 叠加到 pan.y（否则锚点在屏幕上会偏）
  assert.ok(/pan\.y \+ \(layout\.anchorPad \|\| 0\)/.test(componentSrc),
    '画布 transform 必须叠加 layout.anchorPad —— 否则锚点补偿只做了一半，屏幕上仍会偏');
});

test('折叠标记：折叠态节点带醒目的计数胶囊（不靠"看不出的虚线/斜纹"）', () => {
  // 模板里必须有标记元素，且只在折叠态渲染
  assert.ok(/v-if="isFolded\(n\.node\)"[\s\S]{0,200}class="wfmm-folded-tag"/.test(componentSrc),
    '折叠态节点必须渲染 .wfmm-folded-tag（醒目胶囊）');
  assert.ok(/foldedTagText\(/.test(componentSrc), '标记文案要走 foldedTagText（含被折起的项数）');
  // 计数必须取原树（可见树里 children 已被清空，数出来恒为 0）
  assert.ok(/const real = findNode\(tree\.value, n\.id\) \|\| n[\s\S]{0,80}collapseChildCount\(real\)/.test(componentSrc),
    '折叠计数必须基于原树 —— 可见树里 children 已清空，会数出 0');
  // 用整句语言键（而不是拼接数字+单位）
  assert.ok(/t\('Wfmm\.Label\.FoldedCount', \{ n:/.test(componentSrc),
    '应使用 Wfmm.Label.FoldedCount（带 {n} 占位符）');

  // 样式：实心高对比 + 不与角标/标签打架
  const css = componentSrc.slice(componentSrc.indexOf('<style'));
  assert.ok(/\.wfmm-folded-tag\s*\{[\s\S]*?background:\s*#f59e0b/.test(css),
    '折叠胶囊必须是实心高对比底色（斜纹/虚线在小缩放下看不出）');
  assert.ok(/\.wfmm-node\.is-collapsed\s*\.wfmm-label\s*\{[^}]*padding-right/.test(css),
    '折叠态标签要让出右侧空间，否则被胶囊压住');
  assert.ok(/\.wfmm-node\.is-collapsed\s*\{[\s\S]*?border-color:\s*#f59e0b/.test(css),
    '折叠态节点边框要换成醒目色（原来的灰虚线在小图里分不出来）');
});

test('折叠标记：语言包 FoldedCount 中英就位且带 {n} 占位符', () => {
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
  assert.ok(/\{n\}/.test(cn.Wfmm.Label.FoldedCount), '中文 FoldedCount 必须含 {n} 占位符');
  assert.ok(/\{n\}/.test(en.Wfmm.Label.FoldedCount), '英文 FoldedCount 必须含 {n} 占位符');
  assert.ok(!/[\u4e00-\u9fa5]/.test(en.Wfmm.Label.FoldedCount || ''), '英文包不得残留中文');
});

// ============================================================================
// 崩溃护栏：**prop 不能当 ref 用**（2026-09-23 实测事故）
// ============================================================================
//
// 事故现场：折叠修正那轮把 `layout.width` 换成 `scopeTitle.value` 写进 watch 判据，
// 但 `scopeTitle` 是 **prop**、不是 ref ⇒ 组件一挂载就
// `ReferenceError: scopeTitle is not defined`（模板/`<script setup>` 里 prop 只在
// `props.xxx` 上存在，裸名在运行时并不存在，**构建期也不报错**）⇒ 整个「工程流程图」白屏。
//
// 这类错误 `vite build` 抓不到（未定义标识符在模板编译期被当作"可能要注入的全局"），
// 只有运行时才炸 ⇒ 必须有源码级护栏。

test('崩溃护栏：props 一律以 `props.` 访问，不得写成裸名 `.value`', () => {
  // 从 defineProps 的泛型块里取出 prop 名
  const block = componentSrc.match(/defineProps<\s*\{([\s\S]*?)\}\s*>\s*\(\)/);
  assert.ok(block, '找不到 defineProps 的类型块');
  const names = [...block![1].matchAll(/^\s{2}([A-Za-z_$][\w$]*)\??\s*:/gm)].map((m) => m[1]);
  assert.ok(names.length >= 5, `应解析出全部 prop（实际 ${names.length} 个：${names.join(',')}）`);

  // 只扫**可执行代码**：剥掉注释与字符串字面量（否则"讲这条规则的注释"会被自己误伤）
  const code = componentSrc
    .replace(/\/\/[^\n]*/g, '')          // 行注释
    .replace(/\/\*[\s\S]*?\*\//g, '')    // 块注释
    .replace(/`[^`]*`/g, '``')           // 模板字符串
    .replace(/'[^'\n]*'/g, "''")
    .replace(/"[^"\n]*"/g, '""');

  for (const name of names) {
    // ① 不得写 `xxx.value`（prop 上没有 .value）—— 这条是本次事故的直接形态
    const asRef = new RegExp(`(?<![\\w.$])${name}\\.value\\b`);
    assert.ok(!asRef.test(code),
      `prop \`${name}\` 被当成 ref 用了（出现 \`${name}.value\`）—— prop 只在 props 上，裸名在运行时不存在，会 ReferenceError`);

    // ② 不得把 prop 裸名放进 watch 的 getter / 依赖数组（同样是运行时才炸）
    const bareInWatch = new RegExp(`=>\\s*${name}\\b|\\[\\s*${name}\\s*[,]|,\\s*${name}\\s*,`);
    assert.ok(!bareInWatch.test(code),
      `prop \`${name}\` 在 getter/数组里裸用（应写 \`props.${name}\`）—— 运行时会 ReferenceError`);
  }
});

test('崩溃护栏：watch 判据里的每个标识符都已定义（防"用了不存在的引用"）', () => {
  // 重新适应窗口的 watch 判据：逐个标识符确认在 `<script setup>` 里有定义或是 prop
  const m = componentSrc.match(/watch\(\s*\(\)\s*=>\s*\[([\s\S]*?)\]\s*\.join/);
  assert.ok(m, '找不到"重新适应窗口"的 watch 判据');
  const body = m![1];
  const block = componentSrc.match(/defineProps<\s*\{([\s\S]*?)\}\s*>\s*\(\)/);
  const propNames = [...block![1].matchAll(/^\s{2}([A-Za-z_$][\w$]*)\??\s*:/gm)].map((x) => x[1]);

  const idents = [...body.matchAll(/(?<![\w.$])([A-Za-z_$][\w$]*)(?=\s*\.)/g)].map((x) => x[1]);
  const defined = new Set([
    ...propNames,
    ...[...componentSrc.matchAll(/(?:const|let|function)\s+([A-Za-z_$][\w$]*)/g)].map((x) => x[1]),
  ]);
  for (const id of idents) {
    if (/^(Math|Number|String|Object|Array|JSON|Date|Boolean|props)$/.test(id)) continue;
    // 只检查"看起来像本组件状态/计算属性"的 id（排除链式调用里的方法名）
    assert.ok(defined.has(id), `watch 判据里引用了未定义的标识符 \`${id}\`（会 ReferenceError）`);
  }
});
