/**
 * 漏洞复测闭环 跨层接线护栏（2026-12-20，AI-ARTEX 融合第三轮补缺）
 *
 * 复测复用「验证漏洞」的下发链路（VerifyVuln + Mode=retest），控制器只在有在途复测时改走记录通道。
 * 本护栏盯住：GUI 发出的 Mode 与控制器常量一致、三个出口都接了收尾、验证路径未被误伤、
 * 表在三方言与建表清单里都有、文案键中英齐全。手法同 aiScopeRequestWiring.test.ts。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');
const ctl = (rel: string) => read(`../../TestSecController/${rel}`);
const scan = read('../src/components/ScanResult.vue');
const panel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue');

test('GUI 的复测请求带 Mode=retest，与控制器常量一致；历史查询指令有处理分支', () => {
  assert.ok(ctl('config/VulnRetest.go').includes('VulnVerifyModeRetest = "retest"'), '控制器复测模式常量变了');
  assert.ok(scan.includes("Data: { TaskIde: taskIde, VulnHash: vulnHash, Mode: 'retest' }"), '复测请求未带 Mode=retest');
  assert.ok(scan.includes("CommandA: 'GetVulnRetestHistory', Data: { TaskIde: taskIde, VulnHash: vulnHash }"), '历史查询字段与控制器不一致');
  assert.ok(ctl('config/AiAgent.go').includes('AiCmdGetVulnRetestHistory = "GetVulnRetestHistory"') &&
    ctl('dispatch/TcpGuiData.go').includes('fun.GetVulnRetestHistory('), '控制器缺少 GetVulnRetestHistory 处理分支');
});

test('三个出口都接了复测收尾，且收尾先于验证的写库（否则复测会改漏洞状态）', () => {
  const verify = ctl('dispatch/ScanVulnResult.go');
  // 2027-01-02 更新字面：失败出口（sendVerifyErrorToGui）改为内联构造结果体的多行写法，三处按「调用点」计
  assert.equal((verify.match(/vulnRetestFinish\(/g) || []).length, 3, '收尾钩子应为 3 处：节点回传 / SCA 本地复检 / 失败出口');
  // 节点回传路径：收尾必须在 UpdateVulnVerifyResult 之前
  const finishAt = verify.indexOf('if vulnRetestFinish(result, tcpData.Command4Str)')
  const updateAt = verify.indexOf('DbService.UpdateVulnVerifyResult(result)')
  assert.ok(finishAt > 0 && updateAt > finishAt, '节点回传路径的收尾晚于写库');
  // 失败出口没有 GUI 关联 ID 时也要落记录
  assert.ok(/func sendVerifyErrorToGui\([\s\S]{0,700}?vulnRetestFinish\(conf\.VulnVerifyResult\{/.test(verify), '失败出口未接收尾');
  // 无在途复测时收尾返回 false，验证路径不受影响（见 VulnRetest_test.go）
});

test('复测表在三方言与建表清单里都有（漏登记 = 表从未被创建）', () => {
  for (const d of ['mysql', 'pgsql', 'sqlite']) {
    assert.ok(ctl(`CtlConfig/sql/CreateTables-${d}.xml`).includes('<sql id="vulnRetest" type="ddl">'), `${d} 缺建表`);
    assert.ok(ctl(`CtlConfig/sql/insertData-${d}.xml`).includes('<sql id="vulnRetestIns"'), `${d} 缺插入`);
    assert.ok(ctl(`CtlConfig/sql/updateData-${d}.xml`).includes('<sql id="vulnRetestFinish"'), `${d} 缺收尾更新`);
    assert.ok(ctl(`CtlConfig/sql/selectData-${d}.xml`).includes('<sql id="vulnRetestList"'), `${d} 缺历史查询`);
  }
  const init = ctl('DBSQL/DbService/DBInit.go');
  assert.ok(init.includes('{Table: "vuln_retest", SQLID: "create.vulnRetest"}'), '建表清单未登记 vuln_retest');
  // 重启后遗留的 running 复测要置为 stopped（2026-12-30 起在控制器启动流程 dispatch/InitStart.go 里调用）
  assert.ok(init.includes('StopStaleVulnRetests(') || ctl('dispatch/InitStart.go').includes('StopStaleVulnRetests('), '启动时未清理遗留复测');
  assert.ok(ctl('DBSQL/DbService/VulnRetest.go').includes('"update.vulnRetestStopStale"'), '缺 stop-stale 更新');
});

test('详情面板有复测与复测历史按钮，回包按 c2 过滤', () => {
  assert.ok(panel.includes(`@click="$emit('retest-vuln')"`), '缺复测按钮');
  assert.ok(panel.includes(`@click="$emit('retest-history')"`), '缺复测历史按钮');
  assert.ok(scan.includes('@retest-vuln="handleRetestVuln"') && scan.includes('@retest-history="handleRetestHistory"'), '父组件未挂载复测处理');
  assert.ok(scan.includes("if (c2 !== 'RetestVulnResult' || !data) return"), '复测结果回包未按 c2 过滤');
  assert.ok(scan.includes("if (c2 !== 'GetVulnRetestHistory' || !data) return"), '历史回包未按 c2 过滤');
  assert.ok(scan.includes(':retest-busy="retestBusy"'), '未把复测忙碌状态传给详情面板');
  // 结论只提示、不改树上的漏洞状态（与验证的处理函数分离）
  assert.ok(scan.includes("tcpBus.on('RetestVulnResult', handleRetestResult, false)"), '未订阅复测结果');
});

test('文案键中英齐全', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
  const en = JSON.parse(read('../GuiConfig/language/en.json'));
  const flat = (o: any, pre = ''): string[] => Object.entries(o).flatMap(([k, v]) =>
    k.startsWith('_') ? [] : v && typeof v === 'object' ? flat(v, pre + k + '.') : [pre + k]);
  const cnKeys = flat(cn), enKeys = flat(en);
  for (const k of ['VulnDetail.Action.Retest', 'VulnDetail.Action.RetestTip', 'VulnDetail.Action.RetestHistory', 'VulnDetail.Action.RetestHistoryTip',
    'VulnDetail.Status.Retesting', 'ScanResult.Alert.RetestTimeout', 'VulnDetail.Retest.NoHistory', 'VulnDetail.Retest.Busy',
    'VulnDetail.Retest.Reproduced', 'VulnDetail.Retest.Fixed', 'VulnDetail.Retest.Unknown', 'common.loading']) {
    assert.ok(cnKeys.includes(k), `中文缺键 ${k}`);
    assert.ok(enKeys.includes(k), `英文缺键 ${k}`);
  }
});
