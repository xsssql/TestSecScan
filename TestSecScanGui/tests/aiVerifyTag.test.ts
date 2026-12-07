/**
 * 漏洞级 AI 验证结论标签护栏（2026-09-16）
 *
 * 由来（用户实测反馈）：扫描结果 → 漏洞详情 → AI验证详情，很多**确实存在**的漏洞被打上红色
 * 「AI验证失败」。根因是标签语义被偷换：标签本应表达"**选中的这个漏洞**的 AI 验证结论"，
 * 旧实现在漏洞没有自身结论时改用 **AI 会话的 Status** 兜底 —— 于是"任务级会话失败/被停止"
 * 被渲染成"这批漏洞验证失败"。而 AI 自动渗透/代码审计**新发现**的漏洞的 VulnHash 不在会话的
 * VulnHash/VulnHashList 里（那是被验证的目标漏洞），控制器从不回写标签，正好全部落到兜底上。
 *
 * 三层都要固定住：
 *   1. 归一化只有一处实现（`aiVerifyTag.ts`），树面板与详情面板共用；
 *   2. 详情面板**不得**用会话状态顶替漏洞结论，无结论时显示中性「未单独验证」；
 *   3. 控制器两条上报链路必须写入漏洞自身的结论（否则真实且已实测的漏洞永远没有结论）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  normAiVerifyTag,
  pickAiVerifyTag,
  AI_VERIFY_TAG_CLASS,
  AI_VERIFY_TAG_I18N_KEY,
  AI_VERIFY_TAG_TIP_KEY,
  AI_VERIFY_TAG_NONE_TEXT_KEY,
} from '../src/components/js/utils/aiVerifyTag.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const panelSrc = readFileSync(p('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue'), 'utf8');
const treeSrc = readFileSync(p('../src/components/subcomponent/ScanResult/ScanTreePanel.vue'), 'utf8');
const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));

// ===== 1. 归一化 =====

test('归一化：控制器落库的短代码是权威值', () => {
  assert.equal(normAiVerifyTag('ai-confirmed'), 'ai-confirmed');
  assert.equal(normAiVerifyTag('ai-false'), 'ai-false');
  assert.equal(normAiVerifyTag('ai-failed'), 'ai-failed');
  // 前后空白（历史落库带空格）不应影响判定
  assert.equal(normAiVerifyTag('  ai-confirmed  '), 'ai-confirmed');
});

test('归一化：兼容历史中文值（2026-09-11 多语言化之前的落库值）', () => {
  assert.equal(normAiVerifyTag('AI验证成功'), 'ai-confirmed');
  assert.equal(normAiVerifyTag('AI验证误报'), 'ai-false');
  assert.equal(normAiVerifyTag('AI验证失败'), 'ai-failed');
  // 文案精化后的新写法也要认（否则改文案当天旧值就会掉进"无结论"）
  assert.equal(normAiVerifyTag('AI实测POC成功'), 'ai-confirmed');
  assert.equal(normAiVerifyTag('AI验证未完成'), 'ai-failed');
});

test('归一化：无值/未识别的值一律返回空串（不得凭空造结论）', () => {
  for (const v of ['', '   ', null, undefined, 'poc', 'ai-pentest', '未验证', '随便什么']) {
    assert.equal(normAiVerifyTag(v as any), '', `值 ${JSON.stringify(v)} 不应被当成验证结论`);
  }
});

test('取结论：URL 级实例优先于漏洞名级聚合，两者都空才返回空', () => {
  assert.equal(pickAiVerifyTag('ai-false', 'ai-confirmed'), 'ai-false', 'URL 级（更具体）应优先');
  assert.equal(pickAiVerifyTag('', 'ai-confirmed'), 'ai-confirmed', 'URL 级为空时用漏洞级');
  assert.equal(pickAiVerifyTag(undefined, undefined), '', '两处都无值 → 空串（GUI 显示未单独验证）');
});

// ===== 2. 详情面板：不得用会话状态顶替漏洞结论 =====

test('详情面板：标签取值只来自漏洞/URL 两级，且 URL 级优先', () => {
  const start = panelSrc.indexOf('const aiVerifyVerdict = computed');
  assert.ok(start > 0, '找不到 aiVerifyVerdict —— 标签取值逻辑被改写，护栏需同步');
  const block = panelSrc.slice(start, panelSrc.indexOf('const aiVerifyTagText', start));
  assert.ok(block.includes('pickAiVerifyTag'), 'aiVerifyVerdict 必须走共享的 pickAiVerifyTag');
  const urlIdx = block.indexOf('selectedUrlData');
  const vulnIdx = block.indexOf('selectedVulnerability');
  assert.ok(urlIdx > 0 && vulnIdx > urlIdx, 'URL 级实例（用户实际点选的那条）必须排在漏洞名级之前');
});

test('详情面板：标签文本/样式**不得**再引用 aiVerifyDetail.Status（本次修复的核心）', () => {
  // 标签文本、标签样式、以及两者用到的 verdict — 这三段里出现会话状态即回退
  const tagStart = panelSrc.indexOf('const aiVerifyVerdict = computed');
  const afterTag = panelSrc.slice(tagStart, panelSrc.indexOf('const aiVerifyStatusText', tagStart));
  for (const fn of ['aiVerifyVerdict', 'aiVerifyTagText', 'aiVerifyTagClass', 'aiVerifyTagTitle']) {
    const s = afterTag.indexOf(`const ${fn} = computed`);
    assert.ok(s >= 0, `找不到 ${fn}`);
    const body = afterTag.slice(s, afterTag.indexOf('const ', s + 10));
    assert.ok(!body.includes('aiVerifyDetail'),
      `${fn} 引用了 aiVerifyDetail（会话数据）—— 会话失败会再次被渲染成"该漏洞验证失败"`);
  }
  // 无结论时的中性标签必须存在（而不是留空或复用红色）
  assert.ok(/return code \? AI_VERIFY_TAG_CLASS\[code\] : 'is-none'/.test(panelSrc),
    "无漏洞级结论时应回退到 'is-none'（中性灰）");
  assert.ok(panelSrc.includes('AI_VERIFY_TAG_NONE_TEXT_KEY'), '无结论时缺少「未单独验证」文案');
});

test('详情面板：会话状态仍在，但被明确标注为"会话状态"（与会话混淆是原 bug 的根因）', () => {
  // i18n 迁移后（2026-09-17）文案不再内联，改断言**键 + 语言文件里的中文值**：
  // 语义要求不变 —— 标签必须写清是"会话状态"，悬停必须说明"不代表此漏洞的真伪结论"。
  const cn = JSON.parse(readFileSync(new URL('../GuiConfig/language/cn.json', import.meta.url), 'utf8'));
  const cnOf = (key: string) => key.split('.').reduce<any>((a, p) => (a ? a[p] : undefined), cn);
  assert.ok(panelSrc.includes("$t('VulnDetail.Label.SessionStatus')"),
    '工具栏应保留会话状态标签（且必须写清是"会话状态"而非漏洞结论）');
  assert.ok(String(cnOf('VulnDetail.Label.SessionStatus') || '').includes('会话状态'),
    'VulnDetail.Label.SessionStatus 的中文值必须含「会话状态」');
  assert.ok(panelSrc.includes(":title=\"$t('VulnDetail.Hint.SessionStatus')\""),
    '会话状态行缺少语义说明（悬停提示）');
  assert.ok(String(cnOf('VulnDetail.Hint.SessionStatus') || '').includes('不代表此漏洞的真伪结论'),
    'VulnDetail.Hint.SessionStatus 的中文值必须说明「不代表此漏洞的真伪结论」');
  // 面板内的漏洞结论标签要带悬停说明
  const tagSpans = panelSrc.match(/class="aiv-tag" :class="aiVerifyTagClass" :title="aiVerifyTagTitle"/g) || [];
  assert.equal(tagSpans.length, 2, '两个分支（每漏洞报告 / 会话详情）的标签都应带 title 语义说明');
});

test('详情面板：tab 圆点与会话状态解耦（不再用漏洞标签的类冒充会话状态）', () => {
  assert.ok(panelSrc.includes(':class="aiVerifyDotClass"'), 'tab 圆点应使用独立的 aiVerifyDotClass');
  assert.ok(panelSrc.includes(':title="aiVerifyDotTitle"'), 'tab 圆点应有独立提示');
  const start = panelSrc.indexOf('const aiVerifyDotClass');
  const body = panelSrc.slice(start, panelSrc.indexOf('const aiVerifyDotTitle', start));
  assert.ok(body.includes("'is-running'"), '会话在跑时应给蓝色圆点（圆点仍可表达会话在跑）');
});

// ===== 3. 归一化只有一处实现（两面板共用，防漂移） =====

test('树面板与详情面板共用同一归一化实现', () => {
  for (const [name, src] of [['ScanTreePanel', treeSrc], ['VulnDetailPanel', panelSrc]] as const) {
    assert.ok(src.includes("from '@/components/js/utils/aiVerifyTag'"),
      `${name} 未引用共享的 aiVerifyTag 工具`);
  }
  // 树面板的 AI 验证标签判定必须走共享归一化（历史中文值 + 短代码都要认）
  assert.ok(/const aiVerifyTagClass = \(tag: string\): string => \{\s*\n\s*const code = normAiVerifyTag\(tag\)/.test(treeSrc),
    '树面板的 aiVerifyTagClass 未走 normAiVerifyTag');
  assert.ok(/const aiVerifyTagTitle = \(vuln: any\): string => \{\s*\n\s*const code = normAiVerifyTag\(vuln\?\.aiVerifyTag\)/.test(treeSrc),
    '树面板的 aiVerifyTagTitle 未走 normAiVerifyTag');
});

test('样式类与文案词条齐备（中英双语，且与面板 CSS 对齐）', () => {
  for (const code of Object.keys(AI_VERIFY_TAG_CLASS)) {
    assert.ok(panelSrc.includes(`.aiv-tag.${AI_VERIFY_TAG_CLASS[code]}`),
      `面板 CSS 缺少 .aiv-tag.${AI_VERIFY_TAG_CLASS[code]}（${code}）`);
    for (const [lang, pack] of [['cn', cn], ['en', en]] as const) {
      const textKey = AI_VERIFY_TAG_I18N_KEY[code as keyof typeof AI_VERIFY_TAG_I18N_KEY];
      const tipKey = AI_VERIFY_TAG_TIP_KEY[code as keyof typeof AI_VERIFY_TAG_TIP_KEY];
      assert.ok(pack.WebScanResult[textKey.slice('WebScanResult.'.length)],
        `${lang}.json 缺词条 ${textKey}`);
      assert.ok(pack.WebScanResult[tipKey.slice('WebScanResult.'.length)],
        `${lang}.json 缺词条 ${tipKey}`);
    }
  }
  assert.ok(panelSrc.includes('.aiv-tag.is-none'), '面板 CSS 缺少 .aiv-tag.is-none');
  for (const [lang, pack] of [['cn', cn], ['en', en]] as const) {
    assert.ok(pack.WebScanResult[AI_VERIFY_TAG_NONE_TEXT_KEY.slice('WebScanResult.'.length)],
      `${lang}.json 缺词条 ${AI_VERIFY_TAG_NONE_TEXT_KEY}`);
    // 词条中英必须成对存在（漏一个语言就出现回退文案）
    assert.deepEqual(Object.keys(pack.WebScanResult).sort(), Object.keys(cn.WebScanResult).sort(),
      `${lang}.json 的 WebScanResult 词条与 cn 不成对`);
  }
  // 文案措辞：不得再把"未完成"写成仿佛漏洞有问题的"失败"（用户误读的源头）
  assert.equal(cn.WebScanResult.SrcTagAiFailed, 'AI验证未完成');
  assert.equal(cn.WebScanResult.SrcTagAiConfirmed, 'AI实测POC成功');
});

// ===== 4. 控制器：两条上报链路必须写入漏洞自身的结论 =====

test('控制器：AI 上报的发现（report_vuln）写入 ai-confirmed', () => {
  const go = readFileSync(p('../../TestSecController/dispatch/AiFinding.go'), 'utf8');
  assert.ok(go.includes('detail.AiVerifyTag = "ai-confirmed"'),
    'AIFinding.go 未写入漏洞级结论 —— 真实且已实测的漏洞在详情里仍会落到兜底显示');
  assert.ok(/if !req\.NotTested && detail\.AiVerifyTag == ""/.test(go),
    '未实测（NotTested，旧版 AiAgent）的发现不得标成实测成功');
});

test('控制器：代码审计发现的 POC 实测成功写入 ai-confirmed（仅 PocVerified=1）', () => {
  const go = readFileSync(p('../../TestSecController/dispatch/CaResultView.go'), 'utf8');
  assert.ok(/if f\.PocVerified == 1 \{[\s\S]{0,600}detail\.AiVerifyTag = "ai-confirmed"/.test(go),
    'CaResultView.go 未在 PocVerified==1 时写入漏洞级结论');
  // 只发送未验证（PocVerified=0）不得写成结论，避免"没验出来"被当成"漏洞是假的"
  const verifiedBlock = go.slice(go.indexOf('if f.PocVerified == 1 {'));
  const beforeNext = verifiedBlock.slice(0, verifiedBlock.indexOf('if f.PocDryRun == 1 {'));
  assert.ok(!/PocVerified == 0[\s\S]{0,200}AiVerifyTag/.test(beforeNext),
    'PocVerified=0 不应写任何 AI 结论标签');
});

test('控制器：回写值与 GUI 归一化表一致（镜像约束）', () => {
  const go = readFileSync(p('../../TestSecController/dispatch/AiAgent.go'), 'utf8');
  for (const code of ['ai-confirmed', 'ai-false', 'ai-failed']) {
    assert.ok(go.includes(`"${code}"`), `AiAgent.go 的 applyAiVerifyTagToVuln 未使用短代码 ${code}`);
  }
});
