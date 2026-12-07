/**
 * 新建Web任务：扫描引擎默认选中 + 黑白名单胶囊可读性 静态护栏（2026-10-20）
 *
 * 这两类缺陷都不会报错：
 *   ① 扫描引擎下拉保留“请选择”空项 → 在线节点已下发时用户仍要手动选一次才能启动监听；
 *   ② TaskSettings1Tab.css 是 scoped，ScanSetting.css 的 .bg-warning 作用不到这里，
 *      而全局 .badge 只有白色文字没有背景 ⇒ 黑名单胶囊白底白字。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (rel: string): string =>
  readFileSync(new URL(rel, import.meta.url), 'utf8');

const TAB_VUE = '../src/components/subcomponent/NewWebTask/TaskSettings1Tab.vue';
const TAB_CSS = '../src/components/css/NewWebTask/TaskSettings1Tab.css';
const NEW_TASK_VUE = '../src/components/NewWebTask.vue';

test('扫描引擎下拉不再有“请选择扫描引擎”占位项', () => {
  const src = read(TAB_VUE);
  assert.ok(!src.includes('common.scanEnginePlaceholder'), '占位 option 应已删除');
  assert.ok(!/<option\s+value=""/.test(src), '下拉框不应再有空值 option');
});

test('节点清单到达/任务载入后都会补默认选中第一个节点', () => {
  const src = read(NEW_TASK_VUE);
  assert.ok(src.includes('function ensureSelectedEngine'), '缺少 ensureSelectedEngine');
  const calls = src.match(/ensureSelectedEngine\(\)/g) || [];
  // GetSetConfig + WebTaskSetDataJson 两处接线（外加函数定义本身不算调用）
  assert.ok(calls.length >= 2, `ensureSelectedEngine 调用点不足：${calls.length}`);
  assert.ok(src.includes('nodes[0].NodeUUID'), '默认值必须取清单第一个节点的 UUID');
  assert.ok(src.includes('if (nodes.length === 0) return'), '清单为空时不得清空用户已有选择');
});

test('黑名单/白名单胶囊有明确的前后景对比（含暗色）', () => {
  const css = read(TAB_CSS);
  const warning = /\.badge\.bg-warning\s*\{[^}]*background-color:\s*#ffc107[^}]*color:\s*#212529/s;
  const success = /\.badge\.bg-success\s*\{[^}]*background-color:\s*#198754[^}]*color:\s*#ffffff/s;
  assert.ok(warning.test(css), '黑名单胶囊缺少琥珀底 + 深色字');
  assert.ok(success.test(css), '白名单胶囊缺少绿底 + 白字');
  assert.ok(/html\[data-tss-base='dark'\]\s+\.badge\.bg-warning/.test(css), '缺少暗色主题覆盖');
  assert.ok(/html\[data-tss-base='dark'\]\s+\.badge\.bg-success/.test(css), '缺少暗色主题覆盖');
});
