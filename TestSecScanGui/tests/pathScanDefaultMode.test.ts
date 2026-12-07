/**
 * 目录扫描默认模式 = 网站根目录 护栏（2026-10-20）
 *
 * 三处必须同口径，否则会出现"界面显示网站根目录、节点却按递归扫"：
 *   ① GUI 新建/加载模板的默认值；
 *   ② 控制器重建内置全量模板时的默认值（且不得覆盖用户显式设置）；
 *   ③ 节点 dirScanMode 在模板为空时的回退值。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = (rel: string): string =>
  readFileSync(new URL(rel, import.meta.url), 'utf8');

const PATH_SCAN = '../src/components/PathScan.vue';

test('GUI：新建/加载模板默认扫描模式为 webRoot', () => {
  const src = read(PATH_SCAN);
  assert.ok(src.includes("const scanMode = ref<string>('webRoot')"), '扫描模式初始值应为 webRoot');
  assert.ok(src.includes("ConfigPathData?.ScanMode || 'webRoot'"), '加载模板时空值应回退 webRoot');
  assert.ok(src.includes("ScanMode: 'webRoot'"), '无 ConfigPathData 的兜底对象应为 webRoot');
  assert.ok(!/ConfigPathData\?\.ScanMode \|\| 'recursive'/.test(src), '不得再回退 recursive');
  assert.ok(src.includes("'webRoot': t('PathScan.Field.WebRoot')"), '模式显示映射应包含 webRoot');
});

test('控制器：重建内置模板默认 webRoot，且不覆盖用户显式设置', () => {
  const src = read('../../TestSecController/common/PathScanTemplate.go');
  const hits = src.match(/strings\.TrimSpace\([^)]*ScanMode\) == "" \{\s*[^}]*= "webRoot"/g) || [];
  assert.ok(hits.length >= 2,
    `UpdateDefaultPathScanTemplate / MergeCloudDictPaths 都应在空值时补 webRoot，实际 ${hits.length} 处`);
  // 必须带空值判断：UpdateDefaultPathScanTemplate 也会在更新字典时跑，不能把用户选的 recursive 冲掉
  assert.ok(!/jsonData\.ConfigPathData\.ScanMode = "webRoot"\s*\n\s*jsonData\.ConfigPathData\.ScanMode/.test(src),
    '不得无条件覆盖 ScanMode');
});

test('节点：模板模式全空时回退 webRoot；显式 recursive 保留', () => {
  const src = read('../../TestSecScanClient/scanVuln/privilegeVulnDirBrowse.go');
  const fn = src.slice(src.indexOf('func dirScanMode'), src.indexOf('func dirScanMode') + 400);
  assert.ok(/return "webRoot"/.test(fn), 'dirScanMode 应回退 webRoot');
  assert.ok(!/return "recursive"/.test(fn), 'dirScanMode 不应再回退 recursive');
});

test('随包内置模板 default.json：ScanMode=webRoot', () => {
  const raw = read('../../poc/pathScanTemplate/default.json');
  const tpl = JSON.parse(raw) as any;
  assert.equal(tpl.ConfigPathData?.ScanMode, 'webRoot');
  assert.equal(tpl.PathTplIde, 'path-00000000-0000-0000-0000-00000default');
});
