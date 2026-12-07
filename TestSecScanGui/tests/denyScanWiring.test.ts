// denyScanWiring.test.ts —— 禁止扫描清单/解封体系 GUI 接线护栏（2026-11-10，见 CLAUDE.md 3.1044）
//
// 防回归目标（控制器/平台侧协议已被 out/joinet harness 在线联调覆盖，这里锁 GUI 侧接线）：
//   1. 新建任务提交前必须走 DenyScanCheck 预检（漏掉 = 命中清单不再弹窗，仅剩控制器兜底报错）；
//   2. 预检目标必须写入 ScanTargetList（控制器落库前硬校验的数据源）；
//   3. 用户中心申请解封面板的发送/回包接线完整；
//   4. 语言包三组键（cn/en 同键）不缺失。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const newWebTask = readFileSync(p('../src/components/NewWebTask.vue'), 'utf8');
const userCenter = readFileSync(p('../src/components/UserCenter.vue'), 'utf8');
const taskType = readFileSync(p('../src/components/type/WebTaskType.ts'), 'utf8');
const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));

test('新建任务：AddSaveTask 必须先调 DenyScanCheck 预检再发 SaveTask', () => {
  // 2026-11-15 修复（见 CLAUDE.md 3.1109）：控制器回包通道是 DenyScanCheckResult（非同名）。
  // 旧 requestTcp('DenyScanCheck') 按请求名订阅永远等不到回包 ⇒ 每次保存白等 25s 超时才放行。
  assert.ok(newWebTask.includes("sendTcpCommand('DenyScanCheck'"), '缺少 DenyScanCheck 预检调用');
  assert.ok(
    newWebTask.includes("waitTcpResponse('DenyScanCheckResult'"),
    '预检必须按回包通道 DenyScanCheckResult 等待（旧同名订阅永远超时）',
  );
  // 预检函数存在且命中即阻断
  assert.ok(newWebTask.includes('function checkDenyScanBeforeSave'), '缺少预检函数');
  assert.ok(
    /async function checkDenyScanBeforeSave[\s\S]*?return false[\s\S]*?\n}/.test(newWebTask),
    '预检命中后必须 return false 阻断保存',
  );
  // 预检发生在组包/发送之前：AddSaveTask 内先 collectScanTargetsForDenyCheck 再 TcpSend SaveTask
  const addIdx = newWebTask.indexOf('async function AddSaveTask');
  const denyIdx = newWebTask.indexOf('collectScanTargetsForDenyCheck()', addIdx);
  const sendIdx = newWebTask.indexOf("'MainGui', 'SaveTask'", addIdx);
  assert.ok(addIdx > -1 && denyIdx > addIdx && sendIdx > denyIdx, '预检必须位于 SaveTask 发送之前');
});

test('新建任务：预检目标写入 ScanTargetList 随载荷提交（控制器硬校验数据源）', () => {
  assert.ok(newWebTask.includes('webTaskConf.ScanTargetList = denyScanTargets'), 'AddSaveTask 未回填 ScanTargetList');
  assert.ok(
    taskType.includes('ScanTargetList?:') && taskType.includes('禁止扫描拦截用，见 CLAUDE.md 3.1044'),
    'WebTaskConf 缺 ScanTargetList 镜像字段注释',
  );
});

test('新建任务：拦截弹窗文案两种分支（命中/需登录）都在', () => {
  assert.ok(newWebTask.includes("t('NewWebTask.DenyScan.Blocked'"), '缺少命中弹窗文案');
  assert.ok(newWebTask.includes("t('NewWebTask.DenyScan.NeedLogin'"), '缺少需登录弹窗文案');
  assert.ok(newWebTask.includes("t('NewWebTask.DenyScan.Title'"), '缺少弹窗标题文案');
});

test('用户中心：申请解封面板发送/回包接线完整', () => {
  assert.ok(userCenter.includes("tab === 'unblock'"), '缺少 unblock 标签页');
  assert.ok(userCenter.includes("'UnblockApply'"), '缺少申请提交指令');
  assert.ok(userCenter.includes("'UnblockMyList'"), '缺少清单查询指令');
  assert.ok(userCenter.includes("m.CommandA === 'UnblockApplyResult'"), '缺少申请回包分支');
  assert.ok(userCenter.includes("m.CommandA === 'UnblockMyListResult'"), '缺少清单回包分支');
  // 证据材料约束与 OTP 式防重复提交
  assert.ok(userCenter.includes('2 * 1024 * 1024'), '证据材料 2MB 上限丢失');
  assert.ok(userCenter.includes('unblockForm.evidence.length >= 5'), '证据材料 5 个上限丢失');
});

test('语言包：DenyScan/Unblock 两组键 cn 与 en 齐备', () => {
  const want = [
    ['NewWebTask', 'DenyScan', 'Title'],
    ['NewWebTask', 'DenyScan', 'Blocked'],
    ['NewWebTask', 'DenyScan', 'NeedLogin'],
    ['UserCenter', 'Section', 'Unblock'],
    ['UserCenter', 'Unblock', 'Hint'],
    ['UserCenter', 'Unblock', 'Submit'],
    ['UserCenter', 'Unblock', 'MyApps'],
  ] as const;
  for (const [a, b, c] of want) {
    assert.ok(cn[a]?.[b]?.[c], `cn.json 缺 ${a}.${b}.${c}`);
    assert.ok(en[a]?.[b]?.[c], `en.json 缺 ${a}.${b}.${c}`);
  }
});
