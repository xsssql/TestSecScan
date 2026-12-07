/**
 * tests/vulnSpecialRulesLayout.test.ts —— 「专项规则」表格布局与列宽接线护栏（2026-09-20 新增）
 *
 * 需求原文：「解析生成表格下方的表格 vsr-table-wrap 宽度应该是铺满剩余高度的
 * （注意底部的分页 分页可以移动到表格的上方），表列的宽度最好做成可以调整的，
 * 然后表格里面的内容有些列的文字很长，但是宽度很窄，这个默认可以自动适应吗，
 * 或者取几行数据算百分比所占的宽度」。
 *
 * 为什么需要源码级护栏：这几条都是**布局/接线**，纯函数单测（specialRuleColumns.test.ts）
 * 只能证明算法对，证明不了"组件真的用了它"。而这类接线的失效是静默的——
 * 例如把 `:style="{ width: tableWidth + 'px' }"` 删掉，表格照样渲染，只是列宽回到浏览器默认，
 * 单测全绿、build 也绿，只有人眼能看出"列宽没自动适应"。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const src = readFileSync(p('../src/components/subcomponent/VulnList/VulnSpecialRules.vue'), 'utf8');
const template = src.slice(src.indexOf('<template>'), src.indexOf('</template>'));
const style = src.slice(src.indexOf('<style scoped>'));

// ───────────────── ① 表格铺满剩余高度 ─────────────────

test('表格容器不再写死高度上限，改为 flex:1 铺满剩余高度', () => {
    const wrap = style.slice(style.indexOf('.vsr-table-wrap'));
    const block = wrap.slice(0, wrap.indexOf('}'));
    assert.ok(/flex\s*:\s*1/.test(block),
        '.vsr-table-wrap 缺少 flex:1 —— 表格不会铺满剩余高度（会退回内容高度）');
    assert.ok(/min-height\s*:\s*0/.test(block) || /min-height\s*:\s*\d+px/.test(block),
        '.vsr-table-wrap 缺少 min-height —— flex 子项默认 min-height:auto，内容多时会把父容器撑破而不是内部滚动');
    assert.ok(!/max-height\s*:\s*280px/.test(block),
        '仍写着 max-height:280px —— 这正是"表格只占上半部分、下面一大片空白"的根因');
});

test('根容器可伸缩，父容器的高度才能传下来', () => {
    const root = style.slice(style.indexOf('.vsr-root'), style.indexOf('.vsr-header'));
    assert.ok(/flex\s*:\s*1/.test(root), '.vsr-root 缺少 flex:1 —— 子元素拿不到剩余高度');
    assert.ok(/min-height\s*:\s*0/.test(root), '.vsr-root 缺少 min-height:0');
});

test('固定高度的区块声明 flex-shrink:0（否则会被表格挤扁）', () => {
    for (const cls of ['.vsr-header', '.vsr-input-panel', '.vsr-toolbar', '.vsr-pagination']) {
        const i = style.indexOf(cls);
        assert.ok(i >= 0, `样式里找不到 ${cls}`);
        const block = style.slice(i, style.indexOf('}', i));
        assert.ok(/flex-shrink\s*:\s*0/.test(block),
            `${cls} 缺少 flex-shrink:0 —— 空间不足时它会被压缩变形，而不是让表格区滚动`);
    }
});

// ───────────────── ② 分页移到表格上方 ─────────────────

test('分页位于表格**之前**（表格才能延伸到容器底部）', () => {
    const paginationAt = template.indexOf('class="vsr-pagination"');
    const tableAt = template.indexOf('class="vsr-table-wrap"');
    assert.ok(paginationAt >= 0, '模板里找不到分页块');
    assert.ok(tableAt >= 0, '模板里找不到表格容器');
    assert.ok(paginationAt < tableAt,
        '分页仍在表格下方 —— 会把表格底边顶离容器，表格无法铺满剩余高度');
});

test('分页只有一块（移动而不是复制）', () => {
    const n = (template.match(/class="vsr-pagination"/g) || []).length;
    assert.equal(n, 1, `分页块应只有 1 处，实际 ${n} 处（移动时留了旧块？）`);
});

// ───────────────── ③ 列宽自动适应 + 可拖动 ─────────────────

test('表格宽度与列宽都绑定到脚本算出的值（否则算法再对也不生效）', () => {
    assert.ok(/:style="\{ width: tableWidth \+ 'px' \}"/.test(template),
        'table 未绑定 tableWidth —— 列宽会退回浏览器默认布局');
    assert.ok(/v-for="col in specialColumns"[^>]*:style="\{ width: \(colWidths\[col\]/.test(template),
        'colgroup 未按 colWidths 绑定每列宽度 —— 自动列宽不会生效');
    // 不再写死 width:100%：它会把 colgroup 的 px 宽度拉伸，拖动结果失真
    const tableBlock = style.slice(style.indexOf('.vsr-table {'));
    assert.ok(!/width\s*:\s*100%/.test(tableBlock.slice(0, tableBlock.indexOf('}'))),
        '.vsr-table 仍写死 width:100% —— 会把 colgroup 的 px 宽度拉伸，自动/拖动结果都失真');
});

test('接入了 rebalanceColumnWidths（自动适应 + 拖动再平衡）', () => {
    assert.ok(/rebalanceColumnWidths\(/.test(src),
        '未调用 rebalanceColumnWidths —— 列宽不会按内容自动适应/拖动后不会重新分配');
    assert.ok(/from '@\/components\/js\/utils\/specialRuleColumns'/.test(src),
        '未从工具模块导入（可能被误改成内联实现，那样就脱离了单测覆盖）');
});

test('拖动写入 colOverrides，自动重算不会把用户拖动结果算回去', () => {
    assert.ok(/colOverrides\.value\s*=\s*\{\s*\.\.\.colOverrides\.value/.test(src),
        '拖动未写入 colOverrides —— 用户拖完一改窗口大小，列宽会自己跳回自动值');
    // colWidths 必须是 computed（由 colOverrides 推导）；若改回可写 ref 并在拖动时直接赋值，
    // 自动重算与拖动值就成了两套来源，必然对不上
    assert.ok(/const colWidths\s*=\s*computed/.test(src),
        'colWidths 应为 computed（单一来源 = colOverrides + 自动分配），否则拖动值与自动值会双写打架');
});

test('容器尺寸变化会重算列宽（面板分栏/窗口缩放）', () => {
    assert.ok(/ResizeObserver/.test(src), '未使用 ResizeObserver —— 容器变宽后列宽不会重算，表格右侧会留白');
    assert.ok(/wrapObs\?\.disconnect\(\)/.test(src) || /wrapObs\.disconnect\(\)/.test(src),
        'ResizeObserver 未在卸载时 disconnect —— 组件销毁后仍持有 DOM 引用（内存泄漏）');
});

test('列宽下限来自工具模块常量（拖动也不得把列拖没）', () => {
    assert.ok(/COL_MIN_WIDTH/.test(src), '拖动逻辑未使用 COL_MIN_WIDTH —— 列可以被拖到 0 宽');
});

// ───────────────── ④ i18n：不得残留硬编码中文 ─────────────────

test('标题栏「列」已 key 化（英文模式下不得显示中文）', () => {
    assert.ok(!/\}\}\s*列\s*</.test(template),
        '标题栏仍硬编码中文「列」—— 英文模式下会显示中文（3.184 同类缺陷）');
    assert.ok(/VulnSpecial\.ColumnCount/.test(template), '未引用 VulnSpecial.ColumnCount');
});

test('新增文案键在 cn/en 两包中都存在（漏一端会回落中文）', () => {
    const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
    const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
    const get = (o: any, k: string) => k.split('.').reduce((a: any, x: string) => (a ? a[x] : undefined), o);
    for (const key of ['VulnSpecial.ColumnCount', 'VulnSpecial.Page.TotalRows']) {
        assert.ok(typeof get(cn, key) === 'string' && get(cn, key).length > 0, `cn 包缺少 ${key}`);
        assert.ok(typeof get(en, key) === 'string' && get(en, key).length > 0, `en 包缺少 ${key}`);
    }
    // 占位符序列一致（漏了 {n} 会显示不出数字）
    for (const key of ['VulnSpecial.ColumnCount', 'VulnSpecial.Page.TotalRows']) {
        assert.ok(/\{n\}/.test(get(cn, key)) && /\{n\}/.test(get(en, key)),
            `${key} 的中英两包都必须带 {n} 占位符`);
    }
    // 英文包里不得残留中文
    for (const key of ['VulnSpecial.ColumnCount', 'VulnSpecial.Page.TotalRows']) {
        assert.ok(!/[\u4e00-\u9fff]/.test(get(en, key)), `en 包的 ${key} 里残留中文: ${get(en, key)}`);
    }
});
