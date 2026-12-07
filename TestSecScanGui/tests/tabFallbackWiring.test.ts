/**
 * 「关闭编辑任务 → 右侧空白」+ 编辑态胶囊 护栏（2026-10-14，见 CLAUDE.md 3.626）
 *
 * 由来（用户报障）：任务列表右键「编辑扫描任务」→ 点左侧树上的 ×（close-edit-btn）关闭编辑后，
 * **右侧整片空白**。根因：`closeEditTask` 把兜底页签置成 `selectedTab = 2`，而 tab 2 是早已
 * 删除的"新建任务"页签 —— 面板清单里根本没有它，`v-show` 全 false ⇒ 空白。
 * 这类缺陷**不报错、不抛异常**，只是页签切到了一个没有面板的号上，所以必须靠护栏拦。
 *
 * 另一件事：编辑中的任务节点原先用 20×20 的字母方块 S，与其它「S/T/V」图标长得一样，
 * 用户看不出它是"正在编辑的任务"⇒ 改为 `编辑` 文字胶囊（与扫描结果/代码审计/AI/爆破同一范式）。
 *
 * 本文件钉两类不变量：
 *   A. **兜底页签必须真有面板**：`selectedTab.value = N`（以及树里的 `selectTab(N)`）里的每个
 *      字面量 N，都必须存在 `v-show="selectedTab === N"` 的面板；否则用户看到的是空白。
 *   B. **编辑态胶囊接线完整**：树节点渲染胶囊 + 类名有样式 + 中英语言包都有键（含深色主题覆盖）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');

const APP = 'src/App.vue';
const TREE = 'src/components/TreeComponent.vue';
// 暗色覆盖分两层：自动层（生成物，勿手改）+ 手工层 theme-dark.css。
// 语义胶囊类（如 .node-badge-edit 编辑中胶囊）按选择器从自动层排除、由手工层负责，
// 故这里把两层拼起来检查 —— 断言的是"暗色下有覆盖"，不限定写在哪个文件。
const DARK = read('src/theme/theme-dark-auto.css') + read('src/theme/theme-dark.css');  // 两层暗色覆盖（内容，非路径）

/** 收集"实际渲染的面板号"：v-show/`active` 里的 `selectedTab === <数字>`（只认字面量）。 */
function renderedPanelTabs(appSrc: string): Set<number> {
  const out = new Set<number>();
  for (const m of appSrc.matchAll(/v-show="selectedTab === (\d+)"/g)) {
    out.add(Number(m[1]));
  }
  return out;
}

/** 收集"会切过去的页签号"：`selectedTab.value = <数字>` 与 `selectTab(<数字>)`（只认字面量）。 */
function tabTargets(src: string): Array<{ tab: number; line: number }> {
  const out: Array<{ tab: number; line: number }> = [];
  src.split('\n').forEach((text, i) => {
    // 字面量赋值必须"到此为止"（后面只允许 `;` 或行尾注释）：
    // `selectedTab.value = 3000 + index` 这类是**基准号**，不是具体页签，不能当字面量校验。
    for (const m of text.matchAll(/selectedTab\.value\s*=\s*(\d+)\s*(?:;|\/\/|$)/g)) {
      out.push({ tab: Number(m[1]), line: i + 1 });
    }
    for (const m of text.matchAll(/\bselectTab\((\d+)\)/g)) {
      out.push({ tab: Number(m[1]), line: i + 1 });
    }
  });
  return out;
}

test('❌A 每个兜底页签号都必须存在对应面板（否则切过去就是一片空白）', () => {
  const appSrc = read(APP);
  const panels = renderedPanelTabs(appSrc);
  assert.ok(panels.size > 10, `App.vue 应有一批 tab 面板，实际只解析到 ${panels.size} 个`);

  const missing: string[] = [];
  for (const rel of [APP, TREE]) {
    for (const t of tabTargets(read(rel))) {
      if (!panels.has(t.tab)) missing.push(`${rel}:${t.line} → tab ${t.tab}`);
    }
  }
  assert.deepEqual(
    missing, [],
    '下列页签号没有对应的 v-show 面板，切过去右侧会空白（正是"关闭编辑后空白"的成因）：\n' +
      missing.join('\n'),
  );
});

test('❌A 关闭编辑任务必须兜底回「任务列表」（tab 4），不得再指向已删除的 tab 2', () => {
  const appSrc = read(APP);
  const start = appSrc.indexOf('function closeEditTask');
  assert.ok(start > -1, '应存在 closeEditTask');
  const fn = appSrc.slice(start, appSrc.indexOf('\n}', start));

  assert.ok(
    !/selectedTab\.value\s*=\s*2\b/.test(fn),
    'closeEditTask 不得切到 tab 2：该页签已删除、没有面板 ⇒ 右侧空白（用户报障）',
  );
  assert.ok(
    /selectedTab\.value\s*=\s*4\b/.test(fn),
    '关闭正在编辑的任务后应兜底到「任务列表」(tab 4)',
  );
  // 与其它关闭动作同一口径：关闭时若正在看被关的那个页签，就退回"列表类"页签
  assert.ok(
    /selectedTab\.value\s*=\s*1\b/.test(appSrc.slice(appSrc.indexOf('function closeScanResult'))),
    '口径参照：关闭扫描结果回 tab 1（扫描结果汇总）',
  );
});

test('❌B 编辑中的任务节点必须渲染「编辑」胶囊（走语言键，不得内联中文）', () => {
  const src = read(TREE);
  const start = src.indexOf('v-for="(task, index) in editingTasks"');
  assert.ok(start > -1, '应存在编辑任务列表节点');
  const node = src.slice(start, start + 900);

  assert.ok(
    node.includes('node-badge-edit'),
    '编辑任务节点必须带 node-badge-edit 胶囊：原先的字母方块 S 与其它图标无法区分',
  );
  assert.ok(
    node.includes("$t('Tree.Badge.Edit')"),
    '胶囊文案必须走语言键 Tree.Badge.Edit（内联中文会让英文界面显示中文）',
  );
  assert.ok(
    node.includes('close-edit-btn'),
    '关闭按钮（close-edit-btn）不得在改版中丢失',
  );
  assert.ok(
    /\.node-badge-edit\s*\{/.test(src),
    '必须在 TreeComponent 的样式里定义 .node-badge-edit',
  );
  assert.ok(
    DARK.includes('.node-badge-edit'),
    '深色主题必须覆盖 .node-badge-edit（与 scan/ca/ai 三个胶囊同一约定）',
  );
});

test('❌B 中英语言包都必须有 Tree.Badge.Edit，且两侧不得相同/不得空缺', () => {
  const cn = JSON.parse(read('GuiConfig/language/cn.json')).Tree.Badge;
  const en = JSON.parse(read('GuiConfig/language/en.json')).Tree.Badge;
  for (const [name, pack] of [['cn', cn], ['en', en]] as const) {
    assert.ok(pack.Edit, `${name}.json 缺 Tree.Badge.Edit`);
    assert.notEqual(pack.Edit, 'Tree.Badge.Edit', `${name}.json 的 Tree.Badge.Edit 是占位值`);
  }
  assert.notEqual(cn.Edit, en.Edit, '中英徽章文案不应相同（英文界面会显示中文）');
});
