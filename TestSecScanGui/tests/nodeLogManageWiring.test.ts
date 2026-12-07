/**
 * nodeLogManageWiring.test.ts —— 系统日志「按天归档 + 下载前核实 + 右键删除」护栏（2026-10-13）
 *
 * 用户口径（原话要点）：
 *   ① 控制器定期收集各端日志，按天落盘在 `log/NodeLog/system/<日期>/`（目录一律英文）；
 *   ② 各节点在**文件名上打标识**（同一端多台机器文件名相同）；
 *   ③ 下载时**再向各节点核实一次 hash**，不一致/缺失就重新收一份（补上"收集那刻节点离线"的缺口）；
 *   ④ 当天日志不收集（一直在写），点下载时才临时收集再打包；
 *   ⑤ 某天所有节点都没有 ⇒ 不建目录、列表也不显示；
 *   ⑥ 列表右键支持 下载 / 删除：删除要同时删掉控制器收集副本与该天各节点日志（离线端不处理）。
 *
 * 本文件钉住"接线"与"跨端名称镜像"——这类缺陷都不报错，只静默不工作：
 *   · GUI 发的指令名与 Go 侧 nodelog 常量不一致 ⇒ 控制器根本收不到（点了没反应）；
 *   · 控制器侧日志回执的处理必须**先于**"回包目标归一"（2026-10-13 的真实故障：
 *     请求 ID 被覆盖 ⇒ 收集永远 60s 超时 ⇒ 只剩"当天"可下载）；
 *   · 删了不留墓碑 ⇒ 下一次补收把那天收回来（用户会认为删除坏了）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const WS = fileURLToPath(new URL('../..', import.meta.url));
const GUI = join(WS, 'TestSecScanGui');
const CTL = join(WS, 'TestSecController');

function read(p: string): string {
  assert.ok(existsSync(p), `文件不存在: ${p}`);
  return readFileSync(p, 'utf-8');
}

const TYPES_GO = read(join(WS, 'TestSecTcpSec', 'nodelog', 'types.go'));
const MANAGER_GO = read(join(CTL, 'dispatch', 'NodeLogManage.go'));
const COLLECT_GO = read(join(CTL, 'dispatch', 'NodeLogCollect.go'));
const GUI_FIRST_GO = read(join(CTL, 'dispatch', 'GuiFirstCommands.go'));
const TCPDATA_GO = read(join(CTL, 'dispatch', 'TcpData.go'));
const NODELOG_TS = read(join(GUI, 'electron', 'eleMain', 'nodeLog.ts'));
const SCANLOG_VUE = read(join(GUI, 'src', 'components', 'ScanLog.vue'));
const CN = JSON.parse(read(join(GUI, 'GuiConfig', 'language', 'cn.json')));
const EN = JSON.parse(read(join(GUI, 'GuiConfig', 'language', 'en.json')));

test('跨端指令名镜像：GUI 常量 == Go 侧 nodelog 常量', () => {
  const goConst = (name: string): string => {
    const m = TYPES_GO.match(new RegExp(`${name}\\s*=\\s*"([^"]+)"`));
    assert.ok(m, `Go 侧缺少常量 ${name}`);
    return m![1];
  };
  assert.equal(goConst('CmdDeleteNodeLogDay'), 'DeleteNodeLogDay');
  assert.equal(goConst('CmdNodeLogDeleteDayResult'), 'NodeLogDeleteDayResult');
  assert.ok(NODELOG_TS.includes(`CMD_DELETE_DAY = 'DeleteNodeLogDay'`), 'GUI 常量必须与 Go 侧同名');
  assert.ok(NODELOG_TS.includes(`CMD_DELETE_DAY_RESULT = 'NodeLogDeleteDayResult'`), 'GUI 结果通道名必须与 Go 侧同名');
  // 渲染层实际发送/监听的名字（字面量）也必须一致
  assert.ok(SCANLOG_VUE.includes("'DeleteNodeLogDay'"), 'ScanLog 发送的指令名要与控制器一致');
  assert.ok(SCANLOG_VUE.includes("'NodeLogDeleteDayResult'"), 'ScanLog 监听的回包通道名要与控制器一致');
});

test('控制器：GUI 指令已登记 + 删除有实现 + 回包走 GUI 通道', () => {
  assert.ok(GUI_FIRST_GO.includes('nodelog.CmdDeleteNodeLogDay'), '新 GUI 指令必须登记在 handleGuiFirstCommand');
  assert.ok(GUI_FIRST_GO.includes('HandleDeleteNodeLogDay'), '登记处要调用删除处理器');
  assert.ok(MANAGER_GO.includes('func HandleDeleteNodeLogDay'), 'HandleDeleteNodeLogDay 必须存在');
  assert.ok(MANAGER_GO.includes('CmdNodeLogDeleteDayResult'), '删除结果要按约定通道回包');
});

test('控制器：日志回执先于回包目标归一（根因护栏，顺序不能反）', () => {
  const idx = TCPDATA_GO.indexOf('case "MainGui":');
  const body = TCPDATA_GO.slice(idx, TCPDATA_GO.indexOf('case "waitHandle":', idx));
  const handle = body.indexOf('isNodeLogResultCmd(tcpData.Command2Str)');
  const rewrite = body.indexOf('tcpData.Command4Str = u');
  assert.ok(handle >= 0, 'MainGui 分支必须处理日志收集回执（否则请求 ID 永远等不到应答）');
  assert.ok(rewrite < 0 || handle < rewrite, '日志回执必须先于 Command4Str 改写');
  const pt = TCPDATA_GO.indexOf('case "ProcessedTraffic":');
  const ptBody = TCPDATA_GO.slice(pt, TCPDATA_GO.indexOf('case "scan":', pt));
  assert.ok(ptBody.indexOf('isNodeLogResultCmd(tcpData.Command2Str)') < ptBody.indexOf('tcpData.Source == "0"'),
    'ProcessedTraffic 分支（GUI 回包走的通道）同样必须先处理日志回执');
});

test('控制器：删除某天 = 本地目录 + 各端按哈希 + 墓碑 + 当天拒绝', () => {
  assert.ok(MANAGER_GO.includes('nodeLogDayDeleted'), '收集/补收必须先查墓碑');
  assert.ok(COLLECT_GO.includes('nodeLogDayDeleted'), 'CollectNodeLogsForDate 必须查墓碑');
  assert.ok(COLLECT_GO.includes('deleted[f.Date]'), 'SyncMissingNodeLogs 必须跳过墓碑日');
  assert.ok(MANAGER_GO.includes('markNodeLogDayDeleted'), '删除后必须写墓碑');
  assert.ok(MANAGER_GO.includes('当天的日志仍在写入，无法删除'), '当天删除必须被拒绝并说明原因');
  assert.ok(MANAGER_GO.includes('requestNodeLogDelete'), '各端删除走带哈希的 NodeLogDelete');
  assert.ok(MANAGER_GO.includes('offlineNodeLogEndsCount'), '离线端要计数如实回报（用户：离线端不处理）');
});

test('控制器：下载历史天前向各端核实（hash 不一致或缺失才重收）', () => {
  assert.ok(COLLECT_GO.includes('refreshDayFromEnds'), 'DownloadNodeLogs 必须先核实再打包');
  assert.ok(MANAGER_GO.includes('storedNodeLogMatches'), '核实要比对本地副本的哈希');
  assert.ok(MANAGER_GO.includes('func refreshDayFromEnds'), 'refreshDayFromEnds 必须存在');
  // 当天仍然只做临时收集（不进历史目录、不删对端）
  assert.ok(COLLECT_GO.includes('needToday'), '当天走临时收集路径');
});

test('落地目录与文件名：英文目录 + 文件名带节点标识', () => {
  const inv = read(join(WS, 'TestSecTcpSec', 'nodelog', 'inventory.go'));
  assert.ok(inv.includes('func SystemRoot(root string) string { return filepath.Join(root, "system") }'),
    '系统日志目录必须是英文 `system`（用户明确要求英文目录路径）');
  assert.ok(inv.includes('func TaskRoot(root string) string { return filepath.Join(root, "Task") }'), '任务日志目录 `Task`');
  assert.ok(inv.includes('func StoredLogName'), '落地名要带节点标识（StoredLogName）');
  // 2026-11-12（3.1083）：落盘名取**裸名**+节点标识（清单相对名 system/… 的前缀不进落地名），
  // info.Name 保留对端相对名供删除请求回传
  assert.ok(COLLECT_GO.includes('nodelog.StoredLogName(base, end.UUID)'), '落盘必须用裸名+带标识的名字');
  assert.ok(COLLECT_GO.includes('nodelog.ParseLogRelPath(fc.Name)'), '清单相对名必须经 ParseLogRelPath 白名单（system/ 子目录文件此前被静默丢弃）');
});

test('GUI：右键菜单 下载/删除 + 当天置灰 + 结果提示 + 语言包齐全', () => {
  assert.ok(SCANLOG_VUE.includes('@contextmenu.prevent="openSystemLogMenu'), '系统日志行要挂右键菜单');
  assert.ok(SCANLOG_VUE.includes('ScanLog.Menu.DownloadDay') && SCANLOG_VUE.includes('ScanLog.Menu.DeleteDay'),
    '菜单要提供 下载 / 删除 两项');
  assert.ok(SCANLOG_VUE.includes('menuHasToday'), '当天那一行要能识别出来（删除项置灰 + 说明原因）');
  assert.ok(SCANLOG_VUE.includes('$alert.confirm'), '删除前必须二次确认（不可逆操作）');
  assert.ok(SCANLOG_VUE.includes('ScanLog.Alert.DeleteDone'), '删除结果要给用户明细反馈');
  assert.ok(SCANLOG_VUE.includes('requestLogDays()'), '删除后要刷新列表');
  // 语言包：中英都齐 + 英文无中文
  for (const key of ['Delete_selected']) {
    assert.ok(CN.ScanLog[key], `cn 缺少 ScanLog.${key}`);
    assert.ok(EN.ScanLog[key], `en 缺少 ScanLog.${key}`);
  }
  for (const sub of ['Menu', 'Confirm']) {
    assert.deepEqual(Object.keys(CN.ScanLog[sub]).sort(), Object.keys(EN.ScanLog[sub]).sort(),
      `ScanLog.${sub} 中英键集必须一致`);
  }
  assert.ok(CN.ScanLog.Alert.DeleteDone && EN.ScanLog.Alert.DeleteDone, 'ScanLog.Alert.DeleteDone 中英都要有');
  assert.ok(!/[\u4e00-\u9fa5]/.test(EN.ScanLog.Alert.DeleteDone), '英文包里不得残留中文');
  assert.ok(!/[\u4e00-\u9fa5]/.test(EN.ScanLog.Menu.DeleteTodayHint), '英文包里不得残留中文');
  // 占位符序列一致（顺序也一致，否则提示会串位）
  const ph = (s: string) => (s.match(/\{(\w+)\}/g) || []).join(',');
  assert.equal(ph(CN.ScanLog.Alert.DeleteDone), ph(EN.ScanLog.Alert.DeleteDone), 'DeleteDone 占位符序列要一致');
  assert.equal(ph(CN.ScanLog.Confirm.DeleteDays), ph(EN.ScanLog.Confirm.DeleteDays), 'DeleteDays 占位符序列要一致');
});
