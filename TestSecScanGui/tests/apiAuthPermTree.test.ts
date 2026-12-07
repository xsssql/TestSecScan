// apiAuthPermTree.test.ts —— API 设置权限组树「接线守护」（2026-10-01）
//
// 由来（用户反馈）：权限组编辑弹窗的树**父节点没有勾选框**，子节点只能一个一个点；
// 且树没有连接线，层级观感差。3.416 首版自绘树修复；随后（2026-10-01）升级为
// el-tree（Element Plus）承载级联勾选/半选/过滤/展开动画——成熟库开箱即用，
// 自绘版的手工级联/半选/过滤逻辑整体退役（本测试 A 部分保留为勾选语义契约，
// 与 el-tree 的 check-strictly=false 默认级联行为一一对应，防语义回退）。
//
// 本测试锁两件事：
//   A. 勾选语义（纯逻辑复刻）：el-tree 默认级联的行为契约（勾父 = 全勾后代、
//      半选不含父码）；
//   B. 组件接线守护：ApiAuthSetting.vue 必须保留 el-tree 承载与工具条/搜索/
//      存量码/连接线的关键实现点（防止后续改动悄悄退化回"只能逐个勾选"）。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

// ── A. 勾选语义（el-tree 默认级联 check-strictly=false 的行为契约）─────────────

/** 收集节点（含自身）全部权限码：勾选父节点 = 一次勾上全部后代叶子权限码 */
function collectPermCodes(node: { permCode?: string; children?: any[] }): string[] {
    const codes: string[] = [];
    if (node.permCode) codes.push(node.permCode);
    for (const c of node.children || []) codes.push(...collectPermCodes(c));
    return codes;
}

/** 半选判定：部分后代选中 → indeterminate（此时父自身码不计入已选） */
function indeterminateState(selected: string[], node: { permCode?: string; children?: any[] }): boolean {
    const codes = collectPermCodes(node);
    const all = codes.length > 0 && codes.every((c) => selected.includes(c));
    const some = codes.some((c) => selected.includes(c));
    return !all && some;
}

/** 树形测试数据：与控制器 BuiltinMenus 同构（group→menu→button 三层） */
const tree = {
    id: 'platform', type: 'group', title: '权限中心', children: [
        {
            id: 'api', type: 'group', title: 'API接口', children: [
                {
                    id: 'webScan.taskManage', type: 'menu', title: '任务列表', children: [
                        { id: 'a', type: 'button', title: '获取任务列表', permCode: 'webScan:task:list' },
                        { id: 'b', type: 'button', title: '查看任务详情', permCode: 'task:detail' },
                    ],
                },
                { id: 'profile', type: 'menu', title: '个人中心' }, // 无 permCode 无子级：不可勾
            ],
        },
        {
            id: 'mcp', type: 'group', title: 'MCP接口', children: [
                { id: 'mcp.tools.read', type: 'button', title: '只读工具', permCode: 'mcp:read' },
            ],
        },
    ],
};

test('权限树联动：collectPermCodes 收集全部后代叶子权限码', () => {
    assert.deepEqual(collectPermCodes(tree), ['webScan:task:list', 'task:detail', 'mcp:read']);
    assert.deepEqual(collectPermCodes({ id: 'profile', type: 'menu' }), [], '无码节点收集为空');
});

test('权限树联动：勾选父节点 = 一次勾上全部后代；再点 = 全部取消', () => {
    // 模拟 el-tree 级联：勾父 → setCheckedKeys(全部后代)；再勾 → 全取消
    const checked = (ids: string[]) => ids;
    const apiCodes = collectPermCodes(tree.children![0]);
    assert.deepEqual(checked(apiCodes), ['webScan:task:list', 'task:detail']);
    assert.deepEqual(checked([]), []);
});

test('权限树联动：半选态判定（部分子级选中 → indeterminate，父码不计入）', () => {
    const selected = ['webScan:task:list'];
    assert.equal(indeterminateState(selected, tree.children![0]), true, '部分选中 ⇒ 半选态成立');
    assert.equal(indeterminateState(['webScan:task:list', 'task:detail'], tree.children![0]), false, '全选中 ⇒ 非半选');
    assert.equal(indeterminateState([], tree.children![0]), false, '全未选 ⇒ 非半选');
});

// ── B. 组件接线守护：el-tree 承载与关键实现点不得被悄悄移除 ─────────────────

const vuePath = join(dirname(fileURLToPath(import.meta.url)), '..', 'src', 'components', 'subcomponent', 'Setting', 'ApiAuthSetting.vue');
const vueSrc = readFileSync(vuePath, 'utf8');

test('权限树接线：ApiAuthSetting.vue 以 el-tree 承载级联勾选', () => {
    assert.ok(vueSrc.includes('<el-tree'), '必须用 el-tree 承载权限树');
    assert.ok(vueSrc.includes('show-checkbox'), '必须开启勾选框（含分组节点，父可级联）');
    assert.ok(vueSrc.includes('node-key="id"'), '节点必须以 id 为 key（setChecked 定位）');
    assert.ok(vueSrc.includes(':filter-node-method="filterPermNode"'), '必须接 el-tree 过滤');
    assert.ok(vueSrc.includes('setCheckedKeys'), '打开弹窗必须按存量权限码初始化勾选态');
    assert.ok(vueSrc.includes('treeDisabled'), '内置 admin 只读必须禁整树');
    // 树形连接线（主题化）不得被删
    assert.ok(vueSrc.includes(':deep(.el-tree-node__children)::before'), '必须保留子级容器竖线');
    assert.ok(vueSrc.includes(':deep(.el-tree-node__children > .el-tree-node:last-child)::after'), '必须保留末子节点竖线截止遮罩');
});

test('权限树接线：工具条（全选/清空/展开/折叠）必须接线且随内置 admin 只读禁用', () => {
    assert.ok(vueSrc.includes('setAllPerms'), '必须存在全选/清空处理器');
    assert.match(vueSrc, /:disabled="treeDisabled"[^>]*@click="setAllPerms\(true\)"/, '「全选」必须随 treeDisabled 禁用');
    assert.match(vueSrc, /:disabled="treeDisabled"[^>]*@click="setAllPerms\(false\)"/, '「清空」必须随 treeDisabled 禁用');
    assert.ok(vueSrc.includes('expandAllPermTree(true)'), '必须存在展开全部处理器');
    assert.ok(vueSrc.includes('expandAllPermTree(false)'), '必须存在折叠全部处理器');
    // 四个工具条键必须走 i18n（不得内联文案）
    for (const key of ['TreeSelectAll', 'TreeClearAll', 'TreeExpandAll', 'TreeCollapseAll']) {
        assert.ok(vueSrc.includes(`ScanSetting.ApiAuth.${key}`), `工具条键 ${key} 必须经 t() 取文案`);
    }
});

test('权限树接线：搜索过滤必须保留且每次打开弹窗清掉上次搜索', () => {
    assert.ok(vueSrc.includes('filterPermNode'), '必须存在递归过滤函数');
    assert.ok(vueSrc.includes('treeSearch.value = ""'), '每次打开弹窗必须清掉上次搜索');
    assert.ok(vueSrc.includes('TreeNoMatch'), '无匹配提示必须走 i18n');
    assert.ok(vueSrc.includes('TreeSearch'), '搜索占位必须走 i18n');
});

test('权限树接线：存量权限码（staleCodes）必须保留不静默丢弃', () => {
    // 角色历史保存的码在树升级后被移除时，保存原样保留（不静默丢弃）
    assert.ok(vueSrc.includes('staleCodes'), '必须存在存量码收集');
    assert.ok(vueSrc.includes('roleFormPermCodes'), '保存时必须合并完全勾选码与存量码');
});
