/**
 * tests/scanSettingUnsavedGuard.test.ts —— 设置页「未保存修改」保护 + 外部工具环境护栏（2026-10-19）
 *
 * 由来（用户实测三条独立问题，都在设置页）：
 *  ① 正在改设置时控制器又下发一份配置 → 刚填好的内容被整份覆盖（"我填的马上被冲掉"）；
 *  ② 外部工具环境的 java/python 路径：不自带探测值，且**保存后立刻变空**；
 *  ③ 保存/重置按钮只在「高级设置」页最底部，用户在其他 tab 找不到。
 *
 * 为什么用源码级护栏：这三条都是**接线/时序**，纯函数单测证明不了；而它们的失效方式全是静默的
 * （覆盖发生在下一次心跳、路径被空值刷掉、按钮看不见），只有人眼或真机联调才会发现。
 * 本文件把"改坏就出事"的几个点钉死：快照口径、保护顺序、归一化、提交口径、UI 接线。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const vue = readFileSync(p('../src/components/ScanSetting.vue'), 'utf8');

// ───────────────── ① 未保存修改：判定与保护 ─────────────────

test('控制器下发时先判定"本地有未保存修改"，有则捕获-应用-贴回（不能直接覆盖）', () => {
  const i = vue.indexOf('function TcpSetDataJson(jsonData: Record<string, unknown>): void {');
  assert.ok(i >= 0, '找不到 TcpSetDataJson 包装函数');
  const body = vue.slice(i, i + 700);
  // 顺序不能变：先捕获本地 → 再全量应用（节点列表/状态必须继续刷新）→ 最后贴回本地
  const capIdx = body.indexOf('captureLocalEdits()');
  const applyIdx = body.indexOf('applyRemoteConfig(jsonData)');
  const restoreIdx = body.indexOf('restoreLocalEdits(');
  assert.ok(capIdx >= 0 && applyIdx >= 0 && restoreIdx >= 0, '缺少 捕获/应用/贴回 三步');
  assert.ok(capIdx < applyIdx && applyIdx < restoreIdx,
    '顺序必须是 捕获本地 → 应用下发 → 贴回本地（否则用户输入照样被覆盖）');
  // 没有本地修改时必须记基线，否则"是否已保存"会一直飘
  assert.ok(/markSynced\(\)/.test(body), '无本地修改时应调用 markSynced() 记基线');
});

test('未保存修改判定用"内容比对"，且数值字段归一化（否则改回原值仍显示未保存）', () => {
  assert.ok(/const editableSnapshot = computed<string>\(\(\) => JSON\.stringify\(collectEditableConfig\(\)\)\)/.test(vue),
    'editableSnapshot 必须是 collectEditableConfig 的字符串快照');
  assert.ok(/editableSnapshot\.value !== base/.test(vue),
    '未保存判定必须是快照内容比对（不是一次性脏标记：用户改回原值应自动归零）');
  // `<input type="number">` 上的 v-model 会把值转成 number，而控制器下发的是字符串 ——
  // 不归一化就会出现"改成 33 再改回 10，仍显示有未保存修改"（实测踩到）
  const i = vue.indexOf('function collectEditableConfig');
  const body = vue.slice(i, i + 2600);
  assert.ok(/ScanConcurrency:\s*String\(set\.ScanConcurrency/.test(body),
    'ScanConcurrency 必须归一化成字符串');
  assert.ok(/DatabasePort:\s*Number\(/.test(body), 'DBConf.DatabasePort 必须归一化成数字');
  assert.ok(/PassiveSaveMaxDays:\s*Number\(/.test(body), 'PassiveSaveMaxDays 必须归一化成数字');
  // 运行模式/控制器地址**不在快照里**（2026-11-10）：它们是本机设置、改动即落盘立即生效，
  // 没有"未保存"这个概念；若放进来，控制器连不上时页面会永远显示"有未保存修改"。
  assert.ok(!/RunMode|ControllerConnectionIP|ControllerConnectionPort/.test(body),
    'collectEditableConfig 不得采集运行模式/控制器地址（本机设置，不在"未保存修改"口径内）');
});

test('快照只收配置语义字段（勾选/行内编辑等瞬时状态不得进来）', () => {
  const i = vue.indexOf('function collectEditableConfig');
  const body = vue.slice(i, i + 2600);
  // 规则/域名逐字段投影：不能整对象展开（checked/editing/originalData 会因"点一下勾选框"变脏）
  assert.ok(/MatchRulesIde:\s*r\.MatchRulesIde/.test(body), '规则应逐字段投影');
  assert.ok(!/Rules:\s*\[\.\.\.set\.DefMatchReplacementRules\]/.test(body),
    '规则不能整对象展开（会把 checked/editing 等瞬时状态算进"未保存修改"）');
  assert.ok(/Domains:\s*\(set\.DefDomainListBlackWhite \|\| \[\]\)\.map/.test(body), '域名应逐字段投影');
});

test('「撤销修改」必须真的回填（不能只是弹个提示）', () => {
  const i = vue.indexOf('async function resetNodeConfig');
  assert.ok(i >= 0, '缺少 resetNodeConfig');
  const body = vue.slice(i, i + 900);
  assert.ok(/applyEditableConfig\(remoteConfig\.value \?\? initialEditableConfig\)/.test(body),
    '撤销修改必须把基线值写回界面（原实现只有 alert，属于静默失效）');
  assert.ok(!/localRuntimeConfig/.test(body),
    '撤销不得回本端运行模式镜像（2026-11-10 起运行模式不在快照内，回填会把它一起改掉）');
  assert.ok(!/NodeConfigReset/.test(body), '不应再调用旧的"节点配置已重置"提示');
  assert.ok(/applyLocalSideEffects\(\)/.test(body),
    '回填后必须重放本地副作用（字体/编码等）');
});

// ───────────────── ② 外部工具环境（java/python） ─────────────────

test('外部工具环境展示节点上报的探测值，并提供"使用探测值"一键填入', () => {
  assert.ok(/JavaPathDetected \|\| \$t\('ScanSetting\.Page\.JavaPathExample'\)/.test(vue),
    'Java 输入框的占位符应优先显示节点探测值');
  assert.ok(/PythonPathDetected \|\| \$t\('ScanSetting\.Page\.PythonPathExample'\)/.test(vue),
    'Python 输入框的占位符应优先显示节点探测值');
  assert.ok(/ScanSetting\.Hint\.DetectedPath/.test(vue) && /ScanSetting\.Hint\.DetectedPathNone/.test(vue),
    '缺少探测值说明文案（有/无探测结果两种）');
  assert.ok(/function useDetectedPath\(tool: 'java' \| 'python'\)/.test(vue),
    '缺少「使用探测值」的实现 useDetectedPath');
  // 一键填入必须只改值、不改别的
  const i = vue.indexOf('function useDetectedPath');
  const body = vue.slice(i, i + 600);
  assert.ok(/node\.JavaPath = detected/.test(body) && /node\.PythonPath = detected/.test(body),
    'useDetectedPath 应把探测值写入对应的显式配置字段');
});

test('外部工具环境提交不再过滤空值（清空要能落到控制器）', () => {
  const i = vue.indexOf('const envs = (set.GuiConfig.ScanNodeArr');
  assert.ok(i >= 0, '找不到外部工具环境提交段');
  const body = vue.slice(i, i + 900);
  assert.ok(/filter\(\(e: any\) => e\.NodeUUID\)/.test(body),
    '提交时应按"有 UUID"过滤（此前按"路径非空"过滤 ⇒ 清空后提交不到控制器）');
  assert.ok(!/\.filter\(\(e: any\) => \(e\.JavaPath && String\(e\.JavaPath\)\.trim\(\)\)/.test(body),
    '不应再按"路径非空"过滤');
});

test('外部工具环境下发失败时不记"已保存"（顶部继续显示有未保存修改）', () => {
  const i = vue.indexOf('let envSaved = true');
  assert.ok(i >= 0, '缺少 envSaved 失败标记');
  const body = vue.slice(i, i + 1200);
  assert.ok(/if \(envSaved\) \{\s*markSynced\(\);/.test(body),
    '只有外部工具环境也提交成功时才 markSynced（否则用户看不出路径没存上）');
});

// ───────────────── ③ 语言键齐备 ─────────────────

test('新增文案键在 cn/en 两包都存在，英文无中文', () => {
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
  const keys: [string, string][] = [
    ['ScanSetting', 'Page.UnsavedChanges'],
    ['ScanSetting', 'Page.ConfigInSync'],
    ['ScanSetting', 'Page.RevertChanges'],
    ['ScanSetting', 'Page.RevertDone'],
    ['ScanSetting', 'Page.UnsavedProtected'],
    ['ScanSetting', 'Page.UseDetected'],
    ['ScanSetting', 'Hint.DetectedPath'],
    ['ScanSetting', 'Hint.DetectedPathNone'],
    ['ScanSetting', 'Confirm.RevertChanges'],
    // 运行模式改本机配置 + 立即生效（2026-11-10）：这些键在代码里是**查表**用的
    // （runModeFailText 的 code → key 映射），静态扫描看不到，必须在这里逐个点名。
    ['ScanSetting', 'Page.RunModeLocalHint'],
    ['ScanSetting', 'Page.RunModeSwitching'],
    ['ScanSetting', 'Page.RunModeSwitchedSingle'],
    ['ScanSetting', 'Page.RunModeSwitchedDistributed'],
    ['ScanSetting', 'Page.RunModeSwitchFailed'],
    ['ScanSetting', 'Page.RunModeFail'],
    ['ScanSetting', 'Page.RunModeFailMode'],
    ['ScanSetting', 'Page.RunModeFailAddress'],
    ['ScanSetting', 'Page.RunModeFailBusy'],
    ['ScanSetting', 'Page.RunModeFailSkip'],
    ['ScanSetting', 'Page.RunModeFailQuitting'],
    ['ScanSetting', 'Page.RunModeFailStart'],
    ['ScanSetting', 'Page.RunModeFailNoToken'],
    ['ScanSetting', 'Page.RunModeFailNotReady'],
    ['ScanSetting', 'Page.RunModeNeedToken'],
    ['ScanSetting', 'Page.ControllerAddrSaved'],
  ];
  const pick = (pkg: any, section: string, path: string): unknown =>
    path.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pkg?.[section]);
  for (const [section, path] of keys) {
    const c = pick(cn, section, path);
    const e = pick(en, section, path);
    assert.ok(typeof c === 'string' && c.length > 0, `cn 包缺少 ${section}.${path}`);
    assert.ok(typeof e === 'string' && e.length > 0, `en 包缺少 ${section}.${path}`);
    assert.ok(!/[\u4e00-\u9fff]/.test(e as string), `en 包 ${section}.${path} 残留中文: ${e}`);
    // 占位符序列必须一致（否则运行时会打出字面 {path} / 串位）
    const ph = (s: string) => (s.match(/\{\w+\}/g) || []).join(',');
    assert.equal(ph(c as string), ph(e as string),
      `${section}.${path} 的中英占位符不一致: ${ph(c as string)} vs ${ph(e as string)}`);
  }
});
