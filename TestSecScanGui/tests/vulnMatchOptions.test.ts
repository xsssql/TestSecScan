/**
 * tests/vulnMatchOptions.test.ts —— 「匹配结果」下拉框选项与耗时判据口径护栏（2026-10-16）
 *
 * 需求原文（用户报障）：
 *  1. 「作用范围」下拉框显示有问题：默认只该有 ALL(匹配所有请求包)，然后"仅第 1/2/3 个包"
 *     是**根据请求包配置的数量动态生成**的 —— 有 2 个请求包就只有 ALL、仅第1个包、仅第2个包；
 *     只有 1 个请求包就只有 ALL、仅第1个包。
 *  2. 「判定条件」下拉框要跟着「匹配方式」变：选"耗时对比"时只有 高于基线耗时 / 低于基线耗时 /
 *     大于N毫秒 / 小于N毫秒；且"对比值"决定那个数值（高于基线 = 基线 + 对比值；低于基线 = 基线 − 对比值）。
 *
 * 为什么必须用护栏钉死：这类缺陷**不报错**——下拉框照样渲染，只是选项与引擎语义不符；
 * 用户选到不存在的包，或选了引擎根本不解释的条件组合，最终"扫描判定"与"界面所见"不一致，
 * 只能靠源码级断言拦（构建与既有测试全绿）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
    buildScopeOptions,
    buildBaselineOptions,
    buildTargetOptions,
    targetHintParts,
    KNOWN_TARGETS,
    conditionOptionsFor,
    isConditionAllowed,
    defaultConditionFor,
    normMatchType,
    isBaselineCompareCondition,
    normalizeSimilarityIndexes,
    isAbsoluteMsCondition,
    scopeHintParts,
    matchTypeHintParts,
    conditionHintParts,
    logicHintParts,
    contentPlaceholder,
    CONDITION_OPTIONS,
    RESULT_SCOPE_ALL,
    RESULT_SCOPE_LAST,
} from '../src/components/js/utils/vulnMatchOptions.ts';

// ───────────────── ① 作用范围：选项随请求包数量动态生成 ─────────────────

test('作用范围：只有 1 个请求包时 = ALL + 仅第1个包 + 仅最后一个包', () => {
    const vals = buildScopeOptions(1, RESULT_SCOPE_ALL).map((o) => o.value);
    assert.deepEqual(vals, [RESULT_SCOPE_ALL, 0, RESULT_SCOPE_LAST]);
});

test('作用范围：2 个请求包 = ALL + 仅第1个包 + 仅第2个包 + 仅最后一个包（超出数量的包不得出现）', () => {
    const opts = buildScopeOptions(2, RESULT_SCOPE_ALL);
    assert.deepEqual(opts.map((o) => o.value), [RESULT_SCOPE_ALL, 0, 1, RESULT_SCOPE_LAST]);
    // 不得再出现"仅第 3 个包"这种不存在的包（原先写死 v-for="n in 10" 的回归点）
    assert.ok(!opts.some((o) => o.value === 2), '只有 2 个请求包时不应存在第 3 个包的选项');
    assert.equal(opts.find((o) => o.value === 1)?.labelParams?.n, 2, '第 2 个包的文案参数应为 2');
});

test('作用范围：5 个请求包时共 7 项（ALL + 5 个包 + 最后一个包）,且包序号连续', () => {
    const vals = buildScopeOptions(5, RESULT_SCOPE_ALL).map((o) => o.value);
    assert.deepEqual(vals, [RESULT_SCOPE_ALL, 0, 1, 2, 3, 4, RESULT_SCOPE_LAST]);
});

test('作用范围：请求包数量缺失/非法时至少给出 ALL + 仅第1个包（下拉框不得空）', () => {
    for (const bad of [0, -3, undefined, null, NaN, 'x']) {
        const vals = buildScopeOptions(bad, RESULT_SCOPE_ALL).map((o) => o.value);
        assert.deepEqual(vals, [RESULT_SCOPE_ALL, 0, RESULT_SCOPE_LAST], `请求包数量=${String(bad)} 时选项不对`);
    }
});

test('作用范围：存量 YAML 里的越界值必须仍可见（否则下拉框空白，一保存就改写了判定口径）', () => {
    // 只有 2 个包，但模版里 ResponseIndex=7（引擎按"最后一个包"兜底）
    const opts = buildScopeOptions(2, 7);
    assert.ok(opts.some((o) => o.value === 7), '越界值应作为同语义选项保留在列表里');
    assert.equal(opts.find((o) => o.value === 7)?.labelParams?.n, 8);
    // -5 之类的负值（引擎同样按"最后一个包"处理）也要保留
    assert.ok(buildScopeOptions(2, -5).some((o) => o.value === -5));
});

test('作用范围提示：基础说明 + 随选中值变化的含义（ALL / 第N个包 / 最后一个包 / 越界）', () => {
    assert.equal(scopeHintParts(2, RESULT_SCOPE_ALL).curKey, 'VulnMatch.Hint.Scope.Cur.All');
    assert.equal(scopeHintParts(2, RESULT_SCOPE_ALL, 'similarity').curKey, 'VulnMatch.Hint.Scope.Cur.AllUnsupported',
        '相似度比对不支持 ALL，提示必须说明');
    assert.equal(scopeHintParts(2, RESULT_SCOPE_LAST).curKey, 'VulnMatch.Hint.Scope.Cur.Last');
    const nth = scopeHintParts(2, 1);
    assert.equal(nth.curKey, 'VulnMatch.Hint.Scope.Cur.Nth');
    assert.deepEqual(nth.params, { n: 2 });
    assert.equal(scopeHintParts(2, 9).curKey, 'VulnMatch.Hint.Scope.Cur.OutOfRange');
    // 每种情况都必须带基础说明（气泡不能只剩一句"当前=…"，用户得先知道这项是干嘛的）
    for (const cur of [RESULT_SCOPE_ALL, RESULT_SCOPE_LAST, 0, 9]) {
        assert.equal(scopeHintParts(2, cur).baseKey, 'VulnMatch.Hint.Scope.Base');
    }
});

test('作用范围：相似度比对不提供 ALL（引擎对 -100 直接判缺失）；存量 -100 仍可见但标注不支持', () => {
    const fresh = buildScopeOptions(2, 0, 'similarity');
    assert.deepEqual(fresh.map((o) => o.value), [0, 1, RESULT_SCOPE_LAST]);
    assert.ok(!fresh.some((o) => o.value === RESULT_SCOPE_ALL), '相似度比对不得提供 ALL');
    // 存量规则里已经是 -100：保留在列表里（否则下拉框空白、一保存就改写）
    const legacy = buildScopeOptions(2, RESULT_SCOPE_ALL, 'similarity');
    const all = legacy.find((o) => o.value === RESULT_SCOPE_ALL);
    assert.ok(all, '存量 -100 必须仍然可见');
    assert.equal(all?.labelKey, 'VulnMatch.Scope.AllUnsupported');
});

test('相似度比对：切类型时目标包/基线包自动收敛（不得与基线同包、不得为 ALL）', () => {
    // 新规则默认 0/0 → 目标包改取最后一个包（多步 POC 的绕过请求通常在最后）
    assert.deepEqual(normalizeSimilarityIndexes(0, 0, 2), { responseIndex: RESULT_SCOPE_LAST, baselineIndex: 0 });
    // ALL 不适用
    assert.deepEqual(normalizeSimilarityIndexes(RESULT_SCOPE_ALL, 0, 2), { responseIndex: RESULT_SCOPE_LAST, baselineIndex: 0 });
    // 用户已经选好的合法组合不得被改动
    assert.deepEqual(normalizeSimilarityIndexes(1, 0, 2), { responseIndex: 1, baselineIndex: 0 });
    assert.deepEqual(normalizeSimilarityIndexes(0, 1, 2), { responseIndex: 0, baselineIndex: 1 });
    // 目标包与基线包撞车 → 把基线挪到另一个包
    assert.deepEqual(normalizeSimilarityIndexes(1, 1, 2), { responseIndex: 1, baselineIndex: 0 });
    assert.deepEqual(normalizeSimilarityIndexes(RESULT_SCOPE_LAST, 1, 2), { responseIndex: RESULT_SCOPE_LAST, baselineIndex: 0 });
    // 越界目标包 → 最后一个包
    assert.deepEqual(normalizeSimilarityIndexes(9, 0, 2), { responseIndex: RESULT_SCOPE_LAST, baselineIndex: 0 });
    // 只有 1 个包时无法错开（相似度必然 100%），原样返回由提示说明
    assert.deepEqual(normalizeSimilarityIndexes(0, 0, 1), { responseIndex: 0, baselineIndex: 0 });
});

// ───────────────── ② 基线包：只在"高于/低于基线耗时"下出现 ─────────────────

test('基线包：选项只含第 1..N 个包（不得出现 ALL——-100 对耗时比对无意义）', () => {
    const vals = buildBaselineOptions(3, 0).map((o) => o.value);
    assert.deepEqual(vals, [0, 1, 2]);
    assert.ok(!vals.includes(RESULT_SCOPE_ALL), '基线包不应提供 ALL 选项');
    assert.ok(!vals.includes(RESULT_SCOPE_LAST), '基线包不应提供"最后一个包"选项');
});

test('基线包：仅在 耗时比对 / 相似度比对 时展示', () => {
    assert.equal(isBaselineCompareCondition('time', 'gt_baseline'), true);
    assert.equal(isBaselineCompareCondition('time', 'lt_baseline'), true);
    assert.equal(isBaselineCompareCondition('time', 'gt_ms'), false, '固定阈值不看基线');
    assert.equal(isBaselineCompareCondition('time', 'lt_ms'), false);
    // 相似度比对（2026-10-22）：两条条件都是"目标包 vs 基线包"，都必须选基线包
    assert.equal(isBaselineCompareCondition('similarity', 'similarity_lt'), true);
    assert.equal(isBaselineCompareCondition('similarity', 'similarity_gt'), true);
    assert.equal(isBaselineCompareCondition('text', 'gt_baseline'), false, '文本查找没有基线可言');
    assert.equal(isBaselineCompareCondition('', ''), false);
});

// ───────────────── ③ 判定条件：按匹配方式过滤 ─────────────────

test('判定条件：耗时对比只有 高于基线 / 低于基线 / 大于N毫秒 / 小于N毫秒', () => {
    const vals = conditionOptionsFor('time', 'gt_baseline').map((o) => o.value);
    assert.deepEqual(vals, ['gt_baseline', 'lt_baseline', 'gt_ms', 'lt_ms']);
});

test('判定条件：文本查找不得出现耗时/反连类条件（引擎不解释，选了就是"所见非所判"）', () => {
    const vals = conditionOptionsFor('text', 'contains').map((o) => o.value);
    for (const banned of ['gt_baseline', 'lt_baseline', 'gt_ms', 'lt_ms', 'matches_oob']) {
        assert.ok(!vals.includes(banned), `文本查找不应提供 ${banned}`);
    }
    assert.ok(vals.includes('contains') && vals.includes('contains_all') && vals.includes('length_gt'));
});

test('判定条件：正则只给 匹配/不匹配，Hex 与状态码只给 包含/等于 系列', () => {
    assert.deepEqual(conditionOptionsFor('regex', 'match').map((o) => o.value), ['match', 'not_match']);
    assert.deepEqual(conditionOptionsFor('hex', 'contains').map((o) => o.value), ['contains', 'not_contains']);
    assert.deepEqual(conditionOptionsFor('status', 'equals').map((o) => o.value), ['equals', 'not_equals']);
    assert.deepEqual(conditionOptionsFor('oob', 'gt_baseline').map((o) => o.value), ['gt_baseline']);
});

test('判定条件：相似度比对只有 相似度小于 / 相似度大于（都必须选基线包）', () => {
    const vals = conditionOptionsFor('similarity', 'similarity_lt').map((o) => o.value);
    assert.deepEqual(vals, ['similarity_lt', 'similarity_gt']);
    assert.equal(defaultConditionFor('similarity'), 'similarity_lt', '默认是"相似度小于阈值"（绕过头场景）');
    assert.equal(isConditionAllowed('similarity', 'contains'), false, '相似度比对不接受文本条件');
});

test('判定条件：未知匹配方式按文本查找处理（不得整表空掉）', () => {
    assert.equal(normMatchType(''), 'text');
    assert.equal(normMatchType('SOMETHING'), 'text');
    assert.equal(conditionOptionsFor('SOMETHING', 'contains').length, CONDITION_OPTIONS.text.length);
});

test('判定条件：存量模版里的非法组合仍要看得见（追加在末尾，不改写数据）', () => {
    // oob 规则在存量语料里有 Condition=contains（引擎对 oob 不看 Condition）
    const opts = conditionOptionsFor('oob', 'contains').map((o) => o.value);
    assert.deepEqual(opts, ['gt_baseline', 'contains']);
    // 文本查找 + 长度大于等于（引擎支持 length_gte，GUI 白名单未列）同样保留可见
    const t2 = conditionOptionsFor('text', 'length_gte').map((o) => o.value);
    assert.equal(t2[t2.length - 1], 'length_gte');
});

test('判定条件：切匹配方式时非法条件回落该方式默认值（合法条件不动）', () => {
    assert.equal(isConditionAllowed('time', 'contains'), false, '耗时对比 + 包含 是非法的，必须回落');
    assert.equal(isConditionAllowed('time', 'gt_ms'), true);
    assert.equal(defaultConditionFor('time'), 'gt_baseline');
    assert.equal(defaultConditionFor('oob'), 'gt_baseline');
    assert.equal(defaultConditionFor('expr'), 'expr');
    assert.equal(defaultConditionFor('status'), 'equals');
    // 已经是合法组合时不得被改动
    assert.equal(isConditionAllowed('text', 'contains_all'), true);
    assert.equal(isConditionAllowed('regex', 'not_match'), true);
});

test('判定条件提示：随匹配方式 + 选中条件变化；{n} 等参数正确', () => {
    assert.equal(conditionHintParts('time', 'gt_baseline').curKey, 'VulnMatch.Hint.Cond.GtBaseline');
    assert.equal(conditionHintParts('time', 'gt_ms').curKey, 'VulnMatch.Hint.Cond.GtMs');
    assert.equal(conditionHintParts('oob', 'gt_baseline').curKey, 'VulnMatch.Hint.Cond.OobHit',
        'oob 的 gt_baseline 语义是"收到回连即命中"，不能借用耗时比对的文案');
    assert.equal(conditionHintParts('hex', 'contains').curKey, 'VulnMatch.Hint.Cond.HexContains');
    assert.equal(conditionHintParts('status', 'equals').curKey, 'VulnMatch.Hint.Cond.StatusEquals');
    assert.equal(conditionHintParts('text', 'contains').curKey, 'VulnMatch.Hint.Cond.Contains');
    for (const mt of Object.keys(CONDITION_OPTIONS)) {
        assert.equal(conditionHintParts(mt, '').baseKey, 'VulnMatch.Hint.Condition');
    }
});

test('匹配方式/规则权重提示：基础说明 + 当前值含义', () => {
    assert.equal(matchTypeHintParts('time').curKey, 'VulnMatch.Hint.MatchType.Time');
    assert.equal(matchTypeHintParts('similarity').curKey, 'VulnMatch.Hint.MatchType.Similarity');
    assert.equal(matchTypeHintParts('unknown').curKey, 'VulnMatch.Hint.MatchType.Text');
    assert.equal(matchTypeHintParts('time').baseKey, 'VulnMatch.Hint.MatchType.Base');
    assert.equal(logicHintParts('or').curKey, 'VulnMatch.Hint.Logic.Or');
    assert.equal(logicHintParts('and').curKey, 'VulnMatch.Hint.Logic.And');
    assert.equal(logicHintParts(undefined).curKey, 'VulnMatch.Hint.Logic.And', '缺省逻辑是 AND');
});

// ───────────────── ④ 对比值占位提示：按条件给出该填什么 ─────────────────

test('对比值占位：耗时比对按条件区分（额外耗时 / 提前耗时 / 固定阈值）', () => {
    assert.equal(contentPlaceholder('time', 'gt_baseline', '3000', 0).key, 'VulnMatch.Ph.TimeDeltaGt');
    assert.equal(contentPlaceholder('time', 'lt_baseline', '', 0).key, 'VulnMatch.Ph.TimeDeltaLt');
    assert.equal(contentPlaceholder('time', 'gt_ms', '', 0).key, 'VulnMatch.Ph.TimeAbs');
    assert.equal(contentPlaceholder('time', 'lt_ms', '', 0).key, 'VulnMatch.Ph.TimeAbs');
});

test('对比值占位：存量模版（对比值留空 + DeltaMs=4000）要报出当前生效阈值', () => {
    const ph = contentPlaceholder('time', 'gt_baseline', '', 4000);
    assert.equal(ph.key, 'VulnMatch.Ph.TimeFromDeltaMs');
    assert.deepEqual(ph.params, { n: 4000 });
    // 用户填了对比值后就不该再报 DeltaMs（对比值优先）
    assert.equal(contentPlaceholder('time', 'gt_baseline', '3000', 4000).key, 'VulnMatch.Ph.TimeDeltaGt');
});

test('对比值占位：长度/状态码/Hex/正则/相似度/默认各有对应提示', () => {
    assert.equal(contentPlaceholder('text', 'length_gt', '', 0).key, 'VulnMatch.Ph.Length');
    assert.equal(contentPlaceholder('status', 'equals', '', 0).key, 'VulnMatch.Ph.StatusCode');
    assert.equal(contentPlaceholder('hex', 'contains', '', 0).key, 'VulnMatch.Ph.Hex');
    assert.equal(contentPlaceholder('regex', 'match', '', 0).key, 'VulnMatch.Ph.Regex');
    assert.equal(contentPlaceholder('similarity', 'similarity_lt', '', 0).key, 'VulnMatch.Ph.Similarity');
    assert.equal(contentPlaceholder('similarity', 'similarity_gt', '30', 0).key, 'VulnMatch.Ph.Similarity');
    assert.equal(contentPlaceholder('text', 'contains', '', 0).key, 'VulnMatch.Ph.Condition');
});

test('固定阈值条件判定：gt_ms/lt_ms 才算绝对阈值，基线两条不算', () => {
    assert.equal(isAbsoluteMsCondition('gt_ms'), true);
    assert.equal(isAbsoluteMsCondition('lt_ms'), true);
    assert.equal(isAbsoluteMsCondition('gt_baseline'), false);
    assert.equal(isAbsoluteMsCondition('lt_baseline'), false);
});

// ───────────────── ⑤ 匹配目标：与引擎 matchTarget 常量一一对应 ─────────────────
//
// 真实问题（2026-10-16 与作用范围同批修）：GUI 原先把 `res_all / res_line / req_body /
// req_header / req_line` 列为匹配目标，而这五个取值**引擎根本不认识** —— `extractTarget`
// 落到 default 分支一律取响应体，"选完整响应包/请求头"实际匹配的是响应体；
// 反过来引擎支持的 `cookie / title / raw_resp` 又选不到（语料里真有 cookie/raw_resp 的模版）。
// 这里直接解析引擎源码的常量表比对，避免两侧再次漂移。

test('匹配目标：GUI 选项必须都是引擎 matchTarget 常量（且引擎支持的取值不得漏）', () => {
    const engine = readSrc('../TestSecScanClient/scanVuln/matcher.go');
    const consts = new Set<string>();
    for (const hit of engine.matchAll(/target\w+\s+matchTarget\s*=\s+"([^"]+)"/g)) consts.add(hit[1]);
    assert.ok(consts.size >= 6, `未能从引擎源码解析出 matchTarget 常量（实得 ${consts.size} 个），护栏失效`);
    for (const v of KNOWN_TARGETS) {
        assert.ok(consts.has(v), `GUI 提供的匹配目标 ${v} 不是引擎常量（会被当成响应体，属于"所见非所判"）`);
    }
    for (const v of consts) {
        assert.ok(KNOWN_TARGETS.includes(v), `引擎支持匹配目标 ${v}，但 GUI 选不到（打开这类模版时目标框会空白）`);
    }
});

test('匹配目标：旧 GUI 的死取值（res_all/res_line/req_body/req_header/req_line）不得再作为标准选项', () => {
    const { response, request } = buildTargetOptions('body');
    const stdVals = [...response, ...request].map((o) => String(o.value));
    for (const dead of ['res_all', 'res_line', 'req_body', 'req_header', 'req_line']) {
        assert.ok(!stdVals.includes(dead), `${dead} 引擎不认（按响应体处理），不得再出现在标准选项里`);
    }
    assert.ok(stdVals.includes('all') && stdVals.includes('raw_resp') && stdVals.includes('cookie') && stdVals.includes('title'),
        '引擎支持的 all/raw_resp/cookie/title 必须可选');
});

test('匹配目标：存量模版里的未知取值仍要可见（原样列出 + 提示说明按响应体处理）', () => {
    const { response } = buildTargetOptions('res_line');
    const legacy = response.find((o) => o.value === 'res_line');
    assert.ok(legacy, '存量未知取值必须保留在列表里（否则目标框空白、一保存就被改写）');
    assert.equal(legacy?.labelKey, '', '未知取值原样显示（不能借用标准项的标签，避免误导）');
    const hint = targetHintParts('res_line');
    assert.equal(hint.curKey, 'VulnMatch.Hint.Target.Legacy');
    assert.deepEqual(hint.params, { v: 'res_line' });
    // 标准取值走各自的提示（随选中值变化）
    assert.equal(targetHintParts('cookie').curKey, 'VulnMatch.Hint.Target.Cookie');
    assert.equal(targetHintParts('body').baseKey, 'VulnMatch.Hint.Target.Base');
});

// ───────────────── ⑥ 接线护栏：组件真的用了这些选项与提示（防"改回写死列表"） ─────────────────
//
// 纯函数单测只能证明算法对，证明不了组件真的用了它 —— 把 `v-for="opt in scopeOptions"`
// 改回 `v-for="n in 10"` 时单测照样全绿、build 也绿，只有人眼能看出下拉框又变回 10 项。

const guiRoot = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const readSrc = (rel: string) => readFileSync(guiRoot + rel, 'utf8');

test('VulnMatchConfig.vue：作用范围/判定条件/基线包都来自动态选项，不得再写死', () => {
    const src = readSrc('src/components/subcomponent/VulnList/VulnMatchConfig.vue');
    assert.ok(src.includes('v-for="opt in scopeOptions"'), '作用范围必须由 scopeOptions 生成');
    assert.ok(src.includes('v-for="opt in conditionOptions"'), '判定条件必须由 conditionOptions 生成');
    assert.ok(src.includes('v-for="opt in baselineOptions"'), '基线包必须由 baselineOptions 生成');
    assert.ok(!/v-for="n in \d+"/.test(src),
        '不得再出现写死数量的 v-for（原 v-for="n in 10" 正是"选得到不存在的包"的根因）');
    assert.ok(src.includes('@change="handleMatchTypeChange"'), '切换匹配方式必须触发条件回落，否则会留下引擎不解释的组合');
    assert.ok(src.includes(':placeholder="contentPlaceholder"'), '对比值占位提示应按条件动态给出');
    assert.ok(src.includes("from '@/components/js/utils/vulnMatchOptions.ts'"), '必须复用纯函数模块（单测覆盖的是它）');
});

test('两个面板的每个配置项都挂了 HintIcon 气球提示', () => {
    const match = readSrc('src/components/subcomponent/VulnList/VulnMatchConfig.vue');
    const req = readSrc('src/components/subcomponent/VulnList/VulnRequestConfig.vue');
    // 匹配结果：规则选择/作用范围/匹配目标/匹配方式/判定条件/基线包/对比值/规则权重 + 智能粘贴
    assert.ok((match.match(/<HintIcon/g) || []).length >= 8, '匹配结果面板的提示图标偏少，有配置项漏了提示');
    // 请求包配置：请求包选择/请求方式/URL/备注/请求头/POST数据/二进制载荷/附加参数/执行条件 + 智能粘贴
    assert.ok((req.match(/<HintIcon/g) || []).length >= 8, '请求包配置面板的提示图标偏少，有配置项漏了提示');
    // 下拉框类提示必须随选中值变化（函数返回拼接文案），不能是固定字符串
    assert.ok(match.includes('scopeHint()') && match.includes('matchTypeHint()') && match.includes('conditionHint()'),
        '下拉框提示必须随选中值变化（scopeHint/matchTypeHint/conditionHint）');
    assert.ok(req.includes('methodHint()') && req.includes('reqSelectHint()'),
        '请求方式/请求包下拉的提示必须随选中值变化');
    for (const src of [match, req]) {
        assert.ok(!/:title="/.test(src), '原生 title 已被气球提示取代（title 显示慢、被 overflow 裁切）');
    }
});

test('提示文案的键必须在语言包里存在（GUI 侧不碰 t()，键名是纯数据，易被打字错误漏掉）', () => {
    const cn = JSON.parse(readSrc('GuiConfig/language/cn.json'));
    const en = JSON.parse(readSrc('GuiConfig/language/en.json'));
    const pick = (o: any, k: string) => k.split('.').reduce((n: any, p: string) => (n == null ? n : n[p]), o);
    const keys = [
        'VulnMatch.Hint.Scope.Base', 'VulnMatch.Hint.Scope.Cur.All', 'VulnMatch.Hint.Scope.Cur.Nth',
        'VulnMatch.Hint.Scope.Cur.Last', 'VulnMatch.Hint.Scope.Cur.OutOfRange',
        'VulnMatch.Hint.Scope.Cur.AllUnsupported', 'VulnMatch.Scope.AllUnsupported',
        'VulnMatch.Hint.MatchType.Base', 'VulnMatch.Hint.Condition', 'VulnMatch.Hint.CompareValue',
        'VulnMatch.Hint.BaselineStep', 'VulnMatch.Hint.Logic.Base', 'VulnMatch.Hint.Logic.And', 'VulnMatch.Hint.Logic.Or',
        'VulnMatch.Hint.RuleSelect', 'VulnMatch.Hint.Target.Base',
        'VulnMatch.Hint.Target.Body', 'VulnMatch.Hint.Target.Header', 'VulnMatch.Hint.Target.Status',
        'VulnMatch.Hint.Target.All', 'VulnMatch.Hint.Target.RawResp', 'VulnMatch.Hint.Target.Cookie',
        'VulnMatch.Hint.Target.Title', 'VulnMatch.Hint.Target.ReqUrl', 'VulnMatch.Hint.Target.Legacy',
        'VulnMatch.Target.FullResponse', 'VulnMatch.Target.RawResp', 'VulnMatch.Target.Cookie', 'VulnMatch.Target.Title',
        'VulnMatch.Target.ResponseBody', 'VulnMatch.Target.ResponseHeaders', 'VulnMatch.Target.StatusCode',
        'VulnMatch.Target.RequestUrl',
        'VulnMatch.Ph.TimeDeltaGt', 'VulnMatch.Ph.TimeDeltaLt', 'VulnMatch.Ph.TimeAbs', 'VulnMatch.Ph.TimeFromDeltaMs',
        'VulnMatch.Ph.Length', 'VulnMatch.Ph.StatusCode', 'VulnMatch.Ph.Hex', 'VulnMatch.Ph.Regex',
        'VulnMatch.Ph.Similarity', 'VulnMatch.Field.Similarity',
        'VulnReq.Hint.PacketSelect.Base', 'VulnReq.Hint.PacketSelect.Cur', 'VulnReq.Hint.Method.Base',
        'VulnReq.Hint.Method.GET', 'VulnReq.Hint.Method.Custom', 'VulnReq.Hint.Url', 'VulnReq.Hint.Remark',
        'VulnReq.Hint.Headers', 'VulnReq.Hint.PostData', 'VulnReq.Hint.AdditionalParams',
        'VulnReq.Hint.ExecuteCondition', 'VulnReq.Hint.HexPayload', 'common.smartPasteHint',
        'VulnMatch.Field.BaselineStep', 'VulnMatch.Cond.GtMs', 'VulnMatch.Cond.LtMs', 'VulnMatch.Cond.OobHit',
    ];
    const missing = keys.filter((k) => pick(cn, k) === undefined || pick(en, k) === undefined);
    assert.deepEqual(missing, [], '以下提示键在语言包里缺失（会显示原始 key）: ' + missing.join(', '));
    // 选项自带的条件文案键同样要齐（含 {n} 的行参键）
    const condKeys = new Set<string>();
    for (const list of Object.values(CONDITION_OPTIONS)) {
        for (const o of list) {
            if (o.labelKey) condKeys.add(o.labelKey);
            if (o.hintKey) condKeys.add(o.hintKey);
        }
    }
    const missCond = [...condKeys].filter((k) => pick(cn, k) === undefined || pick(en, k) === undefined);
    assert.deepEqual(missCond, [], '条件选项的文案/提示键缺失: ' + missCond.join(', '));
});
