/**
 * 自推送「接线」护栏（2026-09-25）
 *
 * 这类功能的失败模式不是编译错误，而是**某个环节忘了接**：
 * preload 暴露了方法但主进程没注册通道（点了没反应，只在控制台报 No handler）；
 * 主进程注册了 schedule 却没在退出时取消（定时器挂住事件循环）；
 * 三端里漏了一端没调自替换（那一端永远不生效）；控制器漏了 AiAgent 回执代转
 * （GUI 推送后一直等，两端日志都正常）。
 *
 * 本文件用源码级断言把这些"跨工程接线"钉住 —— 与 tests/updateUiWiring.test.ts 同一思路。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const preload = read('../electron/preload.ts');
const mainTs = read('../electron/main.ts');
const scheduler = read('../electron/eleMain/selfpush/scheduler.ts');
const globalDts = read('../src/types/global.d.ts');
const updateCenter = read('../src/components/UpdateCenter.vue');
const updateSettings = read('../src/components/subcomponent/Update/UpdateSettings.vue');
const configYaml = read('../GuiConfig/config.yaml');

// 三端源码
const ctlMain = read('../../TestSecController/cmd/TestSecController/TestSecController.go');
const ctlGuiFirst = read('../../TestSecController/dispatch/GuiFirstCommands.go');
const ctlSelfPush = read('../../TestSecController/dispatch/SelfPush.go');
const ctlTcpData = read('../../TestSecController/dispatch/TcpData.go');
const nodeMain = read('../../TestSecScanClient/cmd/main.go');
const nodeTcpData = read('../../TestSecScanClient/scanFun/TCPData.go');
const nodeSelfPush = read('../../TestSecScanClient/scanFun/SelfPush.go');
const aiMain = read('../../TestSecScanAiAgent/cmd/main.go');
const aiTcpData = read('../../TestSecScanAiAgent/aiFun/TCPData.go');
const aiSelfPush = read('../../TestSecScanAiAgent/aiFun/SelfPush.go');
// 自推送协议结构体（跨语言镜像核对：Go 权威定义 ↔ TS 镜像）
const goSelfPushTypes = read('../../TestSecTcpSec/selfpush/types.go');
const goSelfPushReceive = read('../../TestSecTcpSec/selfpush/receive.go');
const guiSelfPushTypes = read('../electron/eleMain/selfpush/types.ts');

// ───────────────── ① preload ↔ 主进程通道一一对应 ─────────────────

test('preload 的 selfpush:* invoke 通道与主进程 ipcMain.handle 完全一致', () => {
  const exposed = [...preload.matchAll(/ipcRenderer\.invoke\('(selfpush:[^']+)'/g)].map((m) => m[1]).sort();
  const handled = [...scheduler.matchAll(/ipcMain\.handle\('(selfpush:[^']+)'/g)].map((m) => m[1]).sort();
  assert.ok(exposed.length >= 5, `preload 应暴露至少 5 个一致性通道，实际 ${exposed.length}`);
  assert.deepEqual(exposed, handled, 'preload 暴露的通道与主进程注册的必须一致');
});

test('SELFPUSH 事件走单向广播（主进程 send ↔ preload on）', () => {
  // 2026-10-14 起主进程统一走 windowSend 安全通道（渲染帧失效时裸 webContents.send 会被
  // Electron 内部刷满 'Error sending from webFrameMain'，外面 try/catch 拦不住）。
  // 本断言的本意 = "主进程主动推送 selfpush:event"，两种写法都满足该语义。
  assert.ok(
    /sendToWindow\([^']*'selfpush:event'/.test(scheduler) || /webContents\.send\('selfpush:event'/.test(scheduler),
    '主进程必须广播 selfpush:event',
  );
  assert.ok(/ipcRenderer\.on\('selfpush:event'/.test(preload), 'preload 必须订阅 selfpush:event');
});

test('preload 暴露的每个 selfpushXxx 方法都在 window.api 类型声明里', () => {
  const labels = [...preload.matchAll(/^\s{4}(selfpush[A-Za-z]+):/gm)].map((m) => m[1]);
  assert.ok(labels.length >= 5, `应至少 5 个 selfpushXxx 方法，实际 ${labels.length}`);
  for (const name of labels) {
    assert.ok(globalDts.includes(name + ':'), `src/types/global.d.ts 缺少 ${name} 的声明`);
  }
});

// ───────────────── ② 主进程接线 ─────────────────

test('主进程：初始化 + IPC 注册 + onData 拦截回执 + 配置帧捞节点列表', () => {
  assert.ok(/initSelfPush\(\{/.test(mainTs), 'main.ts 必须初始化 selfpush 模块');
  assert.ok(/registerSelfPushIpc\(\)/.test(mainTs), 'main.ts 必须注册 selfpush IPC');
  assert.ok(/handleSelfPushFrame\(cmd2, data\)/.test(mainTs), 'onData 必须拦截自推送回执（否则渲染层会收到无用帧）');
  assert.ok(/noteNodeListFrame\(data\)/.test(mainTs), 'main.ts 必须缓存节点清单（推送目标来源）');
  // 只在配置类命令上解析：onData 是每帧都走的路径，对每帧都 JSON.parse + 深搜会拖慢主进程
  const guard = mainTs.match(/if \(cmd2 === 'GetSetConfig'[\s\S]{0,200}noteNodeListFrame/);
  assert.ok(guard, '捞节点列表必须限定在配置类命令上（性能护栏）');
});

test('主进程：定时核对必须在退出前取消（否则定时器挂住事件循环）', () => {
  assert.ok(/cancelSelfPushChecks = scheduleSelfPushChecks\(\)/.test(mainTs), '未保存取消函数');
  assert.ok(/cancelSelfPushChecks\?\.\(\)/.test(mainTs), '未在 before-quit 取消定时器');
});

test('升级服务地址：接到控制器下发的 WasmServiceUrl（第二项需求的落点）', () => {
  assert.ok(
    /resolveServerUrl: \(\) => getVulnServiceUrl\(\)/.test(mainTs),
    'registerUpdateIpc 必须把 resolveServerUrl 接到控制器下发的地址',
  );
  assert.ok(/export function getVulnServiceUrl/.test(scheduler), 'scheduler 必须导出 getVulnServiceUrl');
  assert.ok(/CMD_GET_SERVICE_URLS/.test(scheduler), 'scheduler 必须真的发 GetServiceUrls 命令');
});

// ───────────────── ③ 三端接线（漏一端 = 那一端永远不生效） ─────────────────

test('三端都注册了启动自替换（漏一端则该端永远不生效）', () => {
  assert.ok(/dispatch\.TrySelfSwap\(\)/.test(ctlMain), '控制器 main 未调用 TrySelfSwap');
  assert.ok(/scan\.TrySelfSwap\(\)/.test(nodeMain), '扫描节点 main 未调用 TrySelfSwap');
  assert.ok(/aiFun\.TrySelfSwap\(\)/.test(aiMain), 'AiAgent main 未调用 TrySelfSwap');
  // 必须排在初始化之前：替换成功会立刻退出进程
  const ctlIdx = ctlMain.indexOf('dispatch.TrySelfSwap()');
  assert.ok(ctlIdx > 0 && ctlIdx < ctlMain.indexOf('disFun.Init('), '控制器的自替换必须早于 Init');
});

test('三端都处理了两条命令，而且入口挂在各自的分发点上', () => {
  assert.ok(/CmdGetSelfHash, selfpush\.CmdPushChunk|CmdGetSelfHash, selfpush\.CmdPushChunk/.test(ctlGuiFirst) ||
    /handleSelfPushCommand/.test(ctlGuiFirst), '控制器未把自推送挂进 GUI 指令入口');
  assert.ok(/selfpush\.CmdGetSelfHash, selfpush\.CmdPushChunk/.test(nodeTcpData),
    '扫描节点未在 handleCommand2 里挂自推送（节点按 Command2 分发）');
  assert.ok(/selfpush\.CmdGetSelfHash, selfpush\.CmdPushChunk/.test(aiTcpData),
    'AiAgent 未在 CommandA 分发里挂自推送（AiAgent 按 CommandA 分发）');
  for (const [name, src] of [['节点', nodeSelfPush], ['AiAgent', aiSelfPush]] as Array<[string, string]>) {
    assert.ok(/selfpush\.ReceiveChunk/.test(src), `${name}未接收分片`);
    assert.ok(/selfpush\.Inspect/.test(src), `${name}未上报自身哈希`);
  }
});

test('通道选择：控制器对 AiAgent 用 aiagent 通道、对其余用 scan（发错会静默无响应）', () => {
  assert.ok(/conf\.AiChannel/.test(ctlSelfPush), '控制器必须对 AiAgent 使用 aiagent 通道');
  assert.ok(/ComponentAiAgent/.test(ctlSelfPush), '控制器必须按组件区分通道');
  // AiAgent 回执必须由控制器代转给 GUI（AiAgent 只被允许发自己的通道）
  assert.ok(
    /selfpush\.CmdSelfHashResult \|\| tcpData\.Command2Str == selfpush\.CmdPushResult/.test(ctlTcpData),
    '控制器未代转 AiAgent 的自推送回执 —— GUI 会一直等到超时',
  );
});

test('跨平台保护：HashReply 两侧都带 GOOS/GOARCH，且调度器在推送前拦下平台不符', () => {
  // 现场：Windows GUI 把 28MB 的 Windows 版扫描节点推给 Linux 节点 —— 节点换包失败回滚（不会变砖），
  // 但 GUI 报假成功，且下一轮看不到 pending → 每轮重推 28MB。修法：回执带平台 + 推送前比对。
  assert.ok(/GOOS\s+string\s+`json:"GOOS"`/.test(goSelfPushTypes), 'Go HashReply 缺 GOOS 字段');
  assert.ok(/GOARCH\s+string\s+`json:"GOARCH"`/.test(goSelfPushTypes), 'Go HashReply 缺 GOARCH 字段');
  assert.ok(/runtime\.GOOS/.test(goSelfPushReceive), 'Go 侧未用 runtime.GOOS 填充回执');
  assert.ok(/GOOS: string/.test(guiSelfPushTypes), 'TS 镜像 HashReply 缺 GOOS');
  assert.ok(/detectExecPlatform/.test(scheduler), '调度器未做本地包平台识别');
  assert.ok(/os-mismatch/.test(scheduler), '调度器未在平台不符时改用 os-mismatch 状态（会照样推）');
});

test('三端都有"允许接收推送"的开关（加固部署能一键关掉）', () => {
  for (const [name, src] of [['控制器', ctlSelfPush], ['扫描节点', nodeSelfPush], ['AiAgent', aiSelfPush]] as Array<[string, string]>) {
    assert.ok(/selfpush\.enabled/.test(src), `${name}缺少 selfpush.enabled 开关`);
    assert.ok(/Enabled/.test(src), `${name}未把开关状态回报给 GUI`);
  }
});

// ───────────────── ④ 配置与界面 ─────────────────

test('GUI 配置里有 SelfPush 段且默认"启动 10 分钟"（用户明确要求）', () => {
  assert.ok(/^\s{2}SelfPush:/m.test(configYaml), 'GuiConfig/config.yaml 缺少 SelfPush 段');
  assert.ok(/FirstDelayMinutes: 10/.test(configYaml), '首次核对延迟默认应为 10 分钟');
  assert.ok(/AutoPush: true/.test(configYaml), '默认应自动推送（用户要求"不一致就主动推送"）');
  assert.ok(/^\s{2}Update:/m.test(configYaml), 'Update 段被误删了');
  // YAML 同层重复键是最阴的一类配置缺陷：写进去的是第一份、读出来的是最后一份
  const dupUpdate = (configYaml.match(/^  Update:/gm) || []).length;
  const dupSelf = (configYaml.match(/^  SelfPush:/gm) || []).length;
  assert.equal(dupUpdate, 1, `config.yaml 里 Update 段重复出现 ${dupUpdate} 次（读写会取到不同副本）`);
  assert.equal(dupSelf, 1, `config.yaml 里 SelfPush 段重复出现 ${dupSelf} 次`);
});

test('面板与设置页都有入口，且模板里调用到的函数都已定义', () => {
  assert.ok(/Update\.SelfPush\.Title/.test(updateCenter), '升级面板缺少三端一致性卡片');
  assert.ok(/selfpushCheck\(\)/.test(updateCenter), '面板缺少"立即核对"');
  assert.ok(/onSelfPushEvent/.test(updateCenter), '面板未订阅一致性事件');
  assert.ok(/offSelfPush/.test(updateCenter), '事件订阅未在卸载时取消（会叠加监听）');
  assert.ok(/Update\.SelfPush\.SettingsTitle/.test(updateSettings), '设置页缺少一致性核对设置');
  assert.ok(/selfpushSaveConfig/.test(updateSettings), '设置页未保存一致性配置');
});

test('scheduler 的硬约束：分片用常量、同 key 请求串行/共享、进度可观测', () => {
  assert.ok(/CHUNK_SIZE/.test(scheduler), '分片必须用共享常量（不能写字面量，两侧会漂移）');
  // 2026-11-05：原契约是"并发同 key 直接拒绝"；升级检查会在启动预热之外再索取一次地址，
  // 拒绝会让用户偶发看到「未配置升级服务地址」。现改为**复用同一个在途 Promise**，
  // 仍然保证同一 key 只有一个 waiter（回执按"命令+组件"配对，串行是前提）。
  assert.ok(/waiters\.get\(key\)/.test(scheduler), '必须识别并发的同 key 请求');
  assert.ok(/pending\.forward/.test(scheduler), '并发同 key 必须复用同一个在途 Promise');
  assert.ok(/forward: outer/.test(scheduler), '在途 Promise 必须登记到 waiter（供后来者共享）');
  assert.ok(/emit\(\{ type: 'progress'/.test(scheduler), '推送过程必须广播进度（否则用户以为卡死）');
  assert.ok(/PendingSHA256/.test(scheduler), '推送后必须复验（用户明确要求"推完再确认 hash"）');
});
