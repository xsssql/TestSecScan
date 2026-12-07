/**
 * 全局扫描过滤规则面板的**回显链路**护栏（2026-09-21）
 *
 * 由来（真实缺陷）：面板里"一条规则也没有"。根因是**挂载时机**——
 * `<ScanFilterRules v-if="activeTab === 'scanFilter'" />` 是懒挂载（用户点开 tab 才创建），
 * 而控制器只在 GUI **注册握手**时推一次规则（那一刻组件还没订阅）；tcpBus 的历史回放又只保留
 * 最近 50 条二级指令，长时间会话里早被挤掉。于是表格恒为空，用户以为规则丢了。
 *
 * 本护栏把这条链路的四个要点钉死（都是"删掉某一行不会报错、只会静默失去数据"的形态）：
 *   A. 组件订阅时**必须接收历史回放**（第三个参数不能是 false）；
 *   B. 组件挂载时**必须主动拉取**（GetScanFilterRules），不再依赖推送时机；
 *   C. 控制器**必须处理** GetScanFilterRules；
 *   D. 控制器必须存在"只回显给 GUI"的发送函数（不能顺手把节点/AiAgent 也惊动一遍）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const REPO_ROOT = join(GUI_ROOT, '..');

const readGui = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');
const readRepo = (rel: string) => readFileSync(join(REPO_ROOT, rel), 'utf8');

/**
 * 取出 `case "X":` 到下一个**同级** `case ` 之间的分支体。
 *
 * 为什么不用"`case "X"[\s\S]{0,300}调用点`"这种字符窗口：分支里的注释会随文档增长，
 * 窗口一旦被注释撑破，断言就会在"只是补了几行说明"之后**凭空变红**（2026-10-09 实测：
 * MainGui 分支从调用点到 case 的距离已达 543 字符 > 阈值 300）。
 * 按分支体判定既稳定、又比窗口更严格（真正钉的是"调用点在这个分支里"）。
 */
function branchBody(src: string, caseName: string): string {
  const start = src.indexOf(`case "${caseName}"`);
  if (start < 0) return '';
  const rest = src.slice(start + 1);
  const next = rest.search(/\n\tcase "/);
  return next < 0 ? rest : rest.slice(0, next);
}

test('面板订阅必须接收历史回放（replayHistory 不能是 false）', () => {
  const src = readGui('src/components/ScanFilterRules.vue');
  const m = src.match(/tcpBus\.on\(\s*'scan_filter_rules'\s*,[\s\S]{0,120}?\)/);
  assert.ok(m, '组件应订阅 scan_filter_rules');
  assert.ok(
    !/,\s*false\s*\)/.test(m![0]),
    'scan_filter_rules 订阅不能传 replayHistory=false：本面板只改状态不回写，没有"回放→保存→再回放"的环，' +
      '关掉回放会导致切走 tab 再回来时表格变空',
  );
});

test('面板挂载时必须主动拉取规则', () => {
  const src = readGui('src/components/ScanFilterRules.vue');
  assert.ok(
    src.includes("'GetScanFilterRules'"),
    '面板应发送 GetScanFilterRules：懒挂载 + 控制器仅在注册时推送 ⇒ 不主动拉就是空表',
  );
  const mounted = src.slice(src.indexOf('onMounted('), src.indexOf('onUnmounted('));
  assert.ok(
    /requestRules\(\)/.test(mounted),
    'GetScanFilterRules 的请求必须在 onMounted 里发出（否则挂载时仍然空表）',
  );
});

test('控制器必须处理 GetScanFilterRules 且只回显给 GUI', () => {
  // 2026-09-22：GUI 指令的处理逻辑抽到了 dispatch/GuiFirstCommands.go ——
  // `MainGui` 与 `ProcessedTraffic`（通用转发通道）两个入口共用同一份实现，
  // 所以这里两个文件都看：指令名与调用点必须都在（在哪一个文件里都可以）。
  const dispatch = readRepo('TestSecController/dispatch/TcpData.go')
      + readRepo('TestSecController/dispatch/GuiFirstCommands.go');
  assert.ok(
    dispatch.includes('"GetScanFilterRules"'),
    '控制器必须分发 GetScanFilterRules（TcpData.go 或 GuiFirstCommands.go）',
  );
  assert.ok(
    dispatch.includes('common.SendScanFilterConfigToAllGui()'),
    'GetScanFilterRules 应调用 common.SendScanFilterConfigToAllGui()',
  );
  // 两个入口都要接（MainGui 是 GUI 专用通道，ProcessedTraffic 是通用转发通道）
  const tcpData = readRepo('TestSecController/dispatch/TcpData.go');
  assert.ok(
    branchBody(tcpData, 'MainGui').includes('handleGuiFirstCommand'),
    'MainGui 分支必须调用共用入口（否则 GUI 走 MainGui 时这些指令会静默失效）',
  );
  assert.ok(
    branchBody(tcpData, 'ProcessedTraffic').includes('handleGuiFirstCommand'),
    'ProcessedTraffic 分支必须调用共用入口（通用转发通道，任何角色都能用）',
  );

  const common = readRepo('TestSecController/common/ScanFilter.go');
  const fn = common.match(/func SendScanFilterConfigToAllGui\(\)[\s\S]*?\n}/);
  assert.ok(fn, 'common/ScanFilter.go 应有 SendScanFilterConfigToAllGui');
  assert.ok(
    fn![0].includes('"ToGuiVueData"') && fn![0].includes('"gui"'),
    'SendScanFilterConfigToAllGui 必须走 ToGuiVueData 通道、目标 "gui"',
  );
  assert.ok(
    !fn![0].includes('"scan"') && !fn![0].includes('AiChannel'),
    'SendScanFilterConfigToAllGui 不得顺手下发扫描节点/AiAgent（那会白白多一轮重传）',
  );
});
