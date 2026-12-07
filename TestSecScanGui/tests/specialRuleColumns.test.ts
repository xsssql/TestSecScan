/**
 * tests/specialRuleColumns.test.ts —— 「专项漏洞规则」表格列宽估算护栏（2026-09-20 新增）
 *
 * 需求原文：「表列的宽度最好做成可以调整的，然后表格里面的内容有些列的文字很长，但是宽度很窄，
 * 这个默认可以自动适应吗，或者取几行数据算百分比所占的宽度」。
 *
 * 为什么单独抽纯函数来测：列宽算法最容易出的错是**静默的**——所有列都变成一样宽、
 * 超长列把别的列挤没、取整误差让表格右侧留缝，这些在界面上只表现为"看着别扭"，
 * 没人会当成 bug 报。这里把口径钉死（CJK 宽度、采样、上下限、按比例分配、取整、拖动覆盖）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
    charDisplayWidth,
    estimateTextWidth,
    measureColumnWidth,
    autoColumnWidths,
    rebalanceColumnWidths,
    totalWidth,
    COL_MIN_WIDTH,
    COL_MAX_WIDTH,
    SAMPLE_ROWS,
    CELL_PADDING,
} from '../src/components/js/utils/specialRuleColumns.ts';

// ───────────────── ① 字符宽度：中文必须按 2 个半角宽算 ─────────────────

test('中文/全角字符按 2 个半角宽，ASCII 按 1', () => {
    assert.equal(charDisplayWidth('a'.charCodeAt(0)), 1);
    assert.equal(charDisplayWidth('中'.charCodeAt(0)), 2);
    assert.equal(charDisplayWidth('，'.charCodeAt(0)), 2, '全角逗号是 2');
    assert.equal(charDisplayWidth('가'.charCodeAt(0)), 2, '谚文音节是 2');
    // 边界：0x1100 之前是半角，0x1100 起是韩文字母（全角）
    assert.equal(charDisplayWidth(0x10ff), 1);
    assert.equal(charDisplayWidth(0x1100), 2);
});

test('中文文本宽度约为同字数英文的两倍（不按 2 算会算出"宽度够"，实际被截断）', () => {
    const cn = estimateTextWidth('身份证号码');   // 5 个汉字
    const en = estimateTextWidth('abcde');        // 5 个 ASCII
    assert.ok(cn >= en * 1.9, `中文 ${cn}px 应约为英文 ${en}px 的 2 倍`);
});

test('多行文本取最宽那一行（列宽由最宽行决定，不是总和）', () => {
    const oneLine = estimateTextWidth('aaaa');
    const multi = estimateTextWidth('a\naaaa\naa');
    assert.equal(multi, oneLine, '多行应按最宽行算，不能把各行宽度相加');
});

test('超长多行只量前几行（textarea 单元格靠滚动，第 10 行不该撑宽列）', () => {
    const many = Array.from({ length: 20 }, (_, i) => 'x'.repeat(i + 1)).join('\n');
    const capped = estimateTextWidth(many, 12, 4);
    const firstFour = estimateTextWidth(['x', 'xx', 'xxx', 'xxxx'].join('\n'));
    assert.equal(capped, firstFour, '只应量前 4 行（最宽的是第 4 行）');
});

test('空值/undefined/null 宽度为 0，不抛异常', () => {
    assert.equal(estimateTextWidth(''), 0);
    assert.equal(estimateTextWidth(null), 0);
    assert.equal(estimateTextWidth(undefined), 0);
});

// ───────────────── ② 单列测量：表头也参与 ─────────────────

test('表头文字参与测量（否则短内容列会被压到比表头还窄、表头被截断）', () => {
    const rows = [{ describe: 'x' }];
    const w = measureColumnWidth(rows, 'describe');
    const headerOnly = estimateTextWidth('describe') + CELL_PADDING;
    assert.ok(w >= headerOnly, `列宽 ${w} 不应小于表头所需 ${headerOnly}`);
});

test('列宽随最长单元格增长（这是"长文本列更宽"的基础）', () => {
    const short = measureColumnWidth([{ keyword: 'abc' }], 'keyword');
    const long = measureColumnWidth([{ keyword: 'a'.repeat(80) }], 'keyword');
    assert.ok(long > short, `长内容应量出更大宽度（${long} vs ${short}）`);
});

test('采样只量前 SAMPLE_ROWS 行（第 100 行更长不改变结果）', () => {
    const rows = Array.from({ length: SAMPLE_ROWS + 5 }, () => ({ keyword: 'ab' }));
    rows[rows.length - 1] = { keyword: 'z'.repeat(200) };  // 超出采样范围
    const w = measureColumnWidth(rows, 'keyword');
    const beyond = estimateTextWidth('z'.repeat(200)) + CELL_PADDING;
    assert.ok(w < beyond, `超出采样范围的行不应影响列宽（${w} 应小于 ${beyond}）`);
});

// ───────────────── ③ 按比例分配：铺满 + 长列更宽 ─────────────────

test('内容比容器窄时按内容占比放大铺满（总和精确等于可用宽度）', () => {
    const rows = [{ a: 'short', b: 'a'.repeat(60) }];
    const avail = 900;
    const w = autoColumnWidths(rows, ['a', 'b'], avail);
    assert.equal(w.a + w.b, avail, '总和必须精确等于可用宽度（不留缝、不溢出）');
    assert.ok(w.b > w.a, `长内容列 b(${w.b}) 应比 a(${w.a}) 宽`);
});

test('内容比容器宽时按比例缩小但不低于下限（宁可横向滚动，也不把列压到不可读）', () => {
    const rows = [{ a: 'a'.repeat(500), b: 'b'.repeat(500) }];
    const w = autoColumnWidths(rows, ['a', 'b'], 200);
    assert.ok(w.a >= COL_MIN_WIDTH && w.b >= COL_MIN_WIDTH,
        `两列都不得低于下限 ${COL_MIN_WIDTH}（实际 ${w.a}/${w.b}）`);
});

test('超长单元格先被夹到上限，避免按原始长度参与比例分配', () => {
    // 关键在**比例分配之前**就把测量值夹住：否则一个 5000 字符的正则按原始长度参与占比
    // （约 3000px vs 普通列 86px，比例 30:1），会把其余列压到接近 0。
    // 夹到上限后两列比例约 4~5:1，普通列仍有可读宽度。
    const rows = [{ keyword: 'x'.repeat(5000), describe: '密码信息' }];
    const avail = 1000;
    const w = autoColumnWidths(rows, ['keyword', 'describe'], avail);
    assert.equal(w.keyword + w.describe, avail, '仍应铺满');
    const ratio = w.keyword / w.describe;
    assert.ok(ratio < 6,
        `超长列与普通列的比例应被上限约束在个位数（实际 ${ratio.toFixed(1)}:1，` +
        `keyword=${w.keyword} describe=${w.describe}）`);
    assert.ok(w.describe >= COL_MIN_WIDTH,
        `普通列不该被挤到下限以下（实际 ${w.describe}）`);
});

test('单列超长时夹到上限后铺满容器（表格不留白）', () => {
    const rows = [{ keyword: 'x'.repeat(5000) }];
    const w = autoColumnWidths(rows, ['keyword'], 1200);
    // 单列场景：夹到上限后按比例放大铺满 —— 这是期望行为（表格要铺满）
    assert.equal(w.keyword, 1200);
    // 容器很窄时，上限不参与（内容本就窄于上限），走缩小分支且不低于下限
    const narrow = autoColumnWidths(rows, ['keyword'], 300);
    assert.equal(narrow.keyword, 300);
});

test('可用宽度为 0（容器未量出，如首帧）时回落测量值，不做除零分配', () => {
    const rows = [{ a: 'abc' }];
    const w = autoColumnWidths(rows, ['a'], 0);
    assert.ok(Number.isFinite(w.a) && w.a >= COL_MIN_WIDTH, `应回落为有限测量值，实际 ${w.a}`);
});

test('无列 / 空列名不产生宽度项（防除零与脏键）', () => {
    assert.deepEqual(autoColumnWidths([{ a: 1 }], [], 500), {});
    assert.deepEqual(autoColumnWidths([{ a: 1 }], ['', null as any], 500), {});
});

test('取整误差被修正：任意列数下总和都精确等于可用宽度', () => {
    // 三列且内容宽度不能整除可用宽度，最容易暴露取整误差
    const rows = [{ a: 'aaa', b: 'bbbb', c: 'cc' }];
    for (const avail of [500, 777, 1001, 333]) {
        const w = autoColumnWidths(rows, ['a', 'b', 'c'], avail);
        assert.equal(w.a + w.b + w.c, avail, `avail=${avail} 时总和应精确相等`);
    }
});

test('totalWidth 只累加有效宽度（脏值不计入，避免表格宽度虚高）', () => {
    assert.equal(totalWidth({ a: 100, b: 200 }, ['a', 'b']), 300);
    assert.equal(totalWidth({ a: 100, b: NaN }, ['a', 'b']), 100);
    assert.equal(totalWidth({ a: 100 }, ['a', 'missing']), 100);
});

// ───────────────── ⑤ 拖动再平衡（拖窄要让出空间，而不是被浏览器摊回来） ─────────────────

test('拖动某列后，其余列用剩余宽度重新分配，总和仍等于可用宽度', () => {
    const rows = [{ a: 'aa', b: 'bbbbbbbb', c: 'ccc' }];
    const avail = 900;
    const w = rebalanceColumnWidths(rows, ['a', 'b', 'c'], avail, { b: 400 });
    assert.equal(w.b, 400, '被拖动的列必须取用户值');
    assert.equal(w.a + w.b + w.c, avail, '其余列应吃满剩余宽度，总和仍等于可用宽度');
});

test('把一列拖窄 → 空间让给邻列（邻列变宽，这是"拖动所见即所得"的关键）', () => {
    const rows = [{ a: 'aaaa', b: 'bbbb' }];
    const avail = 800;
    const before = rebalanceColumnWidths(rows, ['a', 'b'], avail);
    const after = rebalanceColumnWidths(rows, ['a', 'b'], avail, { a: 100 });
    assert.equal(after.a, 100, 'a 应真的变窄（不会被 table-layout:fixed 摊回来）');
    assert.ok(after.b > before.b, `b 应因 a 让出空间而变宽（${before.b} → ${after.b}）`);
    assert.equal(after.a + after.b, avail);
});

test('拖动列吃满可用宽度时，其余列取下限（宁可横向滚动，也不压到不可读）', () => {
    const rows = [{ a: 'aaaa', b: 'bbbb', c: 'cccc' }];
    const avail = 500;
    const w = rebalanceColumnWidths(rows, ['a', 'b', 'c'], avail, { a: 600 });
    assert.equal(w.a, 600, '拖动值保留（超出容器 → 由容器横向滚动）');
    assert.equal(w.b, COL_MIN_WIDTH);
    assert.equal(w.c, COL_MIN_WIDTH);
});

test('拖动值里的脏值被忽略，该列仍走自动分配', () => {
    const rows = [{ a: 'aaaa', b: 'bbbb' }];
    const w = rebalanceColumnWidths(rows, ['a', 'b'], 800, { a: 0 });
    assert.ok(w.a > 0, 'a 应回落到自动分配而不是 0 宽');
    assert.equal(w.a + w.b, 800);
});

test('无列时返回空对象（不抛异常）', () => {
    assert.deepEqual(rebalanceColumnWidths([{ a: 1 }], [], 500), {});
});

test('可用宽度为 0（首帧未量出）时不产生 NaN', () => {
    const rows = [{ a: 'aaaa' }];
    const w = rebalanceColumnWidths(rows, ['a'], 0, {});
    assert.ok(Number.isFinite(w.a) && w.a > 0, `应为有限正值，实际 ${w.a}`);
});

test('rebalanceColumnWidths 不修改入参（避免污染 computed 依赖的响应式对象）', () => {
    const rows = [{ a: 'aaaa', b: 'bb' }];
    const over = { a: 300 };
    const rowsSnapshot = JSON.stringify(rows);
    const overSnapshot = JSON.stringify(over);
    rebalanceColumnWidths(rows, ['a', 'b'], 800, over);
    assert.equal(JSON.stringify(rows), rowsSnapshot, 'rows 不得被修改');
    assert.equal(JSON.stringify(over), overSnapshot, 'overrides 不得被修改');
});
