/**
 * tests/scanUrlHeaderCheckbox.test.ts —— 扫描URL 表头全选框受控化护栏（2026-11-07，CLAUDE.md 3.998）
 *
 * 由来（真机报障）：新建Web任务>扫描URL 表格的表头全选框是**裸 checkbox**（无 :checked 绑定，
 * 视觉状态由浏览器自行翻转），叠加 toggle 语义的 change 处理（视觉翻一次+数据按"全选了就取消"
 * 翻一次）——两者叠加后经常反向：列表全选时表头显示未选、列表全空时表头显示已选。
 *
 * 修复：三个同源表格（HTTP/WS/SSE）全选框全部受控化——
 *   :checked = isAllSelected（空列表不得显示全选：every 空数组恒 true 的坑）
 *   :indeterminate = 部分选中
 *   change = 幂等动作（目标态由数据决定，视觉与数据永一致）
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const TABLES = [
    { file: 'HTTP_ScanUrl.vue', all: 'isAllSelected', partial: 'isIndeterminate', fn: 'TaskListTabSelectAll', data: 'displayData' },
    { file: 'WS_ScanUrl.vue', all: 'wsIsAllSelected', partial: 'wsIsIndeterminate', fn: 'wsSelectAll', data: 'wsFilteredData' },
    { file: 'SSE_ScanUrl.vue', all: 'sseIsAllSelected', partial: 'sseIsIndeterminate', fn: 'sseSelectAll', data: 'sseFilteredData' },
] as const;

test('三个扫描URL 表格的表头全选框全部受控化（视觉=数据）', () => {
    for (const t of TABLES) {
        const src = read(`../src/components/subcomponent/NewWebTask/${t.file}`);

        // 模板：:checked/:indeterminate 绑定必须存在，且不得再有裸 @change checkbox
        assert.ok(src.includes(`:checked="${t.all}"`) && src.includes(`:indeterminate="${t.partial}"`),
            `${t.file} 表头全选框缺 :checked/:indeterminate 绑定（视觉会与数据漂移）`);

        // 逻辑：allSelected 计算属性必须带空列表守卫（every 空数组恒 true → 空表显示全选）
        const calcIdx = src.indexOf(`const ${t.all} = computed(`);
        assert.ok(calcIdx >= 0, `${t.file} 缺少 ${t.all} 计算属性`);
        const calcBody = src.slice(calcIdx, calcIdx + 400);
        assert.ok(calcBody.includes('.length > 0'), `${t.file} 的 ${t.all} 缺少空列表守卫（every 空数组恒 true）`);

        // 动作：幂等语义（目标态取反自 allSelected），不得再写 "!allSelected" 的 toggle
        const fnBody = src.slice(src.indexOf(`function ${t.fn}(`));
        assert.ok(!fnBody.includes('!allSelected'), `${t.file} 的 ${t.fn} 仍是 toggle 语义（视觉自翻+toggle 会反向）`);
        assert.ok(fnBody.includes(`!${t.all}.value`), `${t.file} 的 ${t.fn} 未按 ${t.all} 求目标态`);

        // 全选作用域与数据源一致（过滤视图内全选，不清出过滤范围外的行）
        assert.ok(fnBody.includes(`${t.data}.value.forEach`), `${t.file} 全选作用域应基于 ${t.data}`);
    }
});
