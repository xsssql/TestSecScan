/**
 * 主进程语言包落点决策测试（2026-10-04 新增）
 *
 * 门的是 `eleMain/langPackLocate.ts` 的决策表 —— 它修的是这个真实 bug：
 * electron-builder 的 extraResources 把 GuiConfig 打到 `<安装根>/resources/GuiConfig/`，
 * 而主进程读 `<安装根>/GuiConfig/language/*.json`，两处不是同一目录、也没有"释放到安装根"
 * 的步骤，于是首启必然 ENOENT、en 包永远不存在（切英文静默回退中文）。
 *
 * 运行：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/langPackLocate.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  languagePackRel,
  bundledLanguagePackPaths,
  rootLanguagePackPath,
  decideLanguagePack,
} from '../electron/eleMain/langPackLocate.ts';

test('语言包相对路径与安装根工作副本路径', () => {
  assert.equal(languagePackRel('cn'), 'GuiConfig/language/cn.json');
  assert.equal(rootLanguagePackPath('/app', 'en'), '/app/GuiConfig/language/en.json');
});

test('包内候选：优先 resourcesPath，其次 <根>/resources；同址去重', () => {
  assert.deepEqual(
    bundledLanguagePackPaths('/app', '/app/resources', 'cn'),
    ['/app/resources/GuiConfig/language/cn.json'],
    'resourcesPath 与 <根>/resources 指向同一处时只留一个',
  );
  assert.deepEqual(
    bundledLanguagePackPaths('/app', '/electron/dist/resources', 'en'),
    [
      '/electron/dist/resources/GuiConfig/language/en.json',
      '/app/resources/GuiConfig/language/en.json',
    ],
  );
  assert.deepEqual(
    bundledLanguagePackPaths('/app', undefined, 'cn'),
    ['/app/resources/GuiConfig/language/cn.json'],
    '未打包态拿不到 resourcesPath 时退回 <根>/resources',
  );
});

test('决策表：安装根已有非空工作副本 → 直接用，不释放', () => {
  const d = decideLanguagePack('/app', 'cn', true, '/app/resources/GuiConfig/language/cn.json');
  assert.equal(d.path, '/app/GuiConfig/language/cn.json');
  assert.equal(d.releaseFrom, undefined, '已有副本就不该再覆盖（用户改过的译本不能被回滚）');
});

test('决策表：安装根缺副本 + 包内有 → 从包内释放到安装根（工作副本口径）', () => {
  const d = decideLanguagePack('/app', 'en', false, '/app/resources/GuiConfig/language/en.json');
  assert.equal(d.path, '/app/GuiConfig/language/en.json', '加载路径必须是安装根工作副本');
  assert.equal(d.releaseFrom, '/app/resources/GuiConfig/language/en.json');
});

test('决策表：两处都没有 → 保持安装根路径（让上层报出可诊断的 ENOENT）', () => {
  const d = decideLanguagePack('/app', 'cn', false, undefined);
  assert.equal(d.path, '/app/GuiConfig/language/cn.json');
  assert.equal(d.releaseFrom, undefined);
});

test('英文包缺失不再被"静默退回中文"掩盖：en 走 en 的候选', () => {
  // 旧行为：en 读不到 → 直接 loadLanguage('cn') 兜底，主进程永远显示中文。
  // 新行为：先按 en 自己的候选（含包内）找出可用文件再释放，只有彻底没有才退 cn。
  const enBundle = bundledLanguagePackPaths('/app', '/app/resources', 'en');
  assert.ok(enBundle.every((p) => p.endsWith('en.json')), '不应用 cn 的路径去找 en 包');
  const d = decideLanguagePack('/app', 'en', false, enBundle[0]);
  assert.equal(d.releaseFrom, enBundle[0]);
});
