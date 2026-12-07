/**
 * aiHookGui.test.ts —— 「AI 请求 Hook」GUI 接线护栏（2026-09-20）
 *
 * 用户诉求（原文要点）：Hook 此前只能 Hook 漏洞，要求支持 **AI 请求的技能对应的工具**，
 * 特别是网络请求（http_request / 浏览器请求），"只要是这个任务发起的请求都支持 hook，
 * 将数据包和 hook 漏洞那种方式存到磁盘里面。**主要下拉提示也需要注入**"。
 *
 * 这条链路跨四端，任何一处漏接都**不报错**，只表现为"配了不生效"或"点开是空白"：
 *   GUI 配规则（HookType=ai + 工具名）→ 控制器下发 AiAgent → AiAgent 捕获回传 →
 *   控制器落同一份 log/hook → GUI 列表里点开看报文（内联，不回节点拉）。
 *
 * 本文件用源码级断言把 GUI 侧的四个接点钉住（跨端约定用注释标明对应文件）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const configVue = readFileSync(p('../src/components/subcomponent/Hook/HookConfig.vue'), 'utf8');
const listVue = readFileSync(p('../src/components/subcomponent/Hook/HookTrafficList.vue'), 'utf8');
const cnPack = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));

test('规则配置：HookType 下拉含 ai，且标签走语言键', () => {
  assert.ok(configVue.includes('<option value="ai">'), '缺少「AI请求」类型选项 —— 用户无法配 AI Hook');
  assert.ok(configVue.includes("$t('Hook.Type.AiRequest')"), '类型标签必须走语言键（硬编码中文会漏翻）');
  assert.ok(configVue.includes("ai: t('Hook.Type.AiRequest')"), 'typeLabelMap 未登记 ai —— 规则行会显示原始值 "ai"');
  assert.ok(/\.hook-type-ai\s*\{/.test(configVue), '缺少 ai 类型徽标样式（与其它类型区分不开）');
});

test('下拉提示注入：ai 类型走 GetAiHookToolList，且空输入也列候选', () => {
  // 候选来源必须按类型分流：ai → 工具清单；all/vuln → 漏洞列表
  assert.ok(configVue.includes('CommandA: "GetAiHookToolList"'),
    '未接入 AI 工具候选指令 —— 下拉提示注入不生效（用户诉求的"下拉提示也需要注入"）');
  assert.ok(/function loadHookCandidates[\s\S]{0,300}LoadAiHookToolList/.test(configVue),
    '未按类型分流候选来源（ai 类型会去拉漏洞列表，工具名永远出不来）');
  // 空输入也要列（工具只有几十个，用户第一次进来必须先看见有哪些工具可 Hook）
  const shouldShow = configVue.match(/function shouldShowDropdown[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(shouldShow.includes("hookType.value === 'ai'"), 'ai 类型空输入应列出全部工具候选');
  assert.ok(shouldShow.includes('dropdownList.value.length === 0'), '候选为空时不该弹空面板');
  // 切到 ai 先预取一次 + 聚焦时补取（避免"点开是空的"）
  assert.ok(/onTypeChange[\s\S]{0,400}loadHookCandidates\(''\)/.test(configVue), '切到 AI 请求时应先预取工具清单');
  assert.ok(/onFocus[\s\S]{0,400}loadHookCandidates\(''\)/.test(configVue), '聚焦时若无候选应补取一次');
  // 占位符随类型切换（提示用户这里要填工具名）
  assert.ok(configVue.includes("hookType === 'ai' ? $t('Hook.Ph.AiTool')"), 'ai 类型缺少专用占位提示');
});

test('规则落库：工具名必须写进 VulnIde（AiAgent 侧按它匹配），且必须来自候选', () => {
  // 跨端约定：TestSecScanAiAgent/aiAgent/aiHook.go 的 AiHookEnabled 用 VulnIde 值匹配工具名
  const addHook = configVue.match(/const addHook = \(\) => \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(addHook.includes("hookType.value === 'ai'"), 'addHook 未处理 ai 类型');
  assert.ok(/hookType\.value === 'ai'[\s\S]{0,700}finalVulnIde = match\.VulnIde/.test(addHook),
    'AI 工具名必须落到 VulnIde（写进 Keyword 则 AiAgent 侧永远匹配不到）');
  // 脚本内取文案用 t()（模板里才是 $t()，见 i18nGuards 的"模板必须用 $t"护栏）
  assert.ok(addHook.includes("t('Hook.Alert.PickAiTool')"),
    '必须拒绝"手敲的工具名"——不存在的工具规则永远抓不到请求，界面还毫无提示');
});

test('列表展示：AI 记录用内联报文，不去扫描节点拉取', () => {
  // 跨端约定：控制器 config.HookSourceAi="ai"；AiAgent 侧报文内联在 RawRequest/RawResponse
  assert.ok(listVue.includes('hookSource: item.HookSource'), '行模型未接 HookSource —— 无法区分来源');
  const fetchFn = listVue.match(/async function fetchPacketDetail[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(/if \(item\.hookSource === 'ai' \|\| item\.rawRequest \|\| item\.rawResponse\) return/.test(fetchFn),
    'AI 记录（报文内联）不得再去节点拉取：节点没有该 PackIde，且"先清空"会把内联报文清掉 → 点开空白');
  // 该早退必须排在"清空"之前
  const early = fetchFn.indexOf("item.hookSource === 'ai'");
  const clear = fetchFn.indexOf('target.rawRequest');
  assert.ok(early >= 0 && clear > early, '早退判断必须在清空之前');
});

test('语言键齐备（cn/en 键集一致由 i18nGuards 保证，这里确认用到的键存在）', () => {
  for (const key of ['Hook.Type.AiRequest', 'Hook.Ph.AiTool', 'Hook.Alert.PickAiTool']) {
    const segs = key.split('.');
    let node: any = cnPack;
    for (const s of segs) node = node?.[s];
    assert.equal(typeof node, 'string', `cn.json 缺键 ${key}`);
    assert.ok(node.length > 0, `cn.json 的 ${key} 为空`);
  }
  // 漏洞标识列表头已扩展为"漏洞唯一Id / AI工具名"（同一个字段承载两类值）
  assert.ok(cnPack.Hook.Field.VulnIde.includes('AI'), 'VulnIde 列头未说明它也承载 AI 工具名');
});
