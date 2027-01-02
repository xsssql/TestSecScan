/**
 * 外部工具插件 跨语言契约护栏（2026-09-27 重设计）
 *
 * 这套插件横跨三层，字段名/占位符/接口名任何一层漏改都是**静默失效**（不报错、只是值恒空）：
 *   ① 节点 wasm（CtlConfig/plugins/plugin-exttools/.../wasmsrc/main.go）— 读配置、展开占位符、上报状态
 *   ② GUI 插件页（TestSecScanGui/plugins/plugin-exttools/app.js）— 写配置、渲染状态
 *   ③ 平台宿主（TestSecScanClient/scanVuln/wasmApp/*）— app_free_port、任务环境 secTestProxy
 * 故用本护栏把「配置字段集 / 占位符集 / 接口名 / 状态载荷字段」逐一对齐（人眼核对必漏）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const ROOT = path.resolve(GUI, '..');
const read = (p: string) => fs.readFileSync(path.join(ROOT, p), 'utf-8');

const WASM_SRC = read('TestSecController/CtlConfig/plugins/plugin-exttools/Plugin/scan/plugin-exttools/wasmsrc/main.go');
const GUI_APP = read('TestSecScanGui/plugins/plugin-exttools/app.js');
const GUI_HTML = read('TestSecScanGui/plugins/plugin-exttools/index.html');
// GuiConfig/plugins 是本机安装缓存：GUI 对账清理会整目录删掉（2027-01-02 实测），缺失时相关断言跳过
const readOpt = (p: string): string => (fs.existsSync(path.join(ROOT, p)) ? read(p) : '');
const GUI_APP_INSTALL = readOpt('TestSecScanGui/GuiConfig/plugins/plugin-exttools/app.js');
const GUI_HTML_INSTALL = readOpt('TestSecScanGui/GuiConfig/plugins/plugin-exttools/index.html');
const CONTROLLER_GUI_APP = read('TestSecController/CtlConfig/plugins/plugin-exttools/Plugin/gui/plugin-exttools/build/app.js');
const HOST_GO = read('TestSecScanClient/scanVuln/wasmApp/host.go');
const TASKCTX_GO = read('TestSecScanClient/scanVuln/wasmApp/taskcontext.go');
const ENGINE_JSON = read('TestSecController/CtlConfig/plugins/plugin-exttools/Plugin/scan/plugin-exttools/engine.json');

/** 从 wasm 的 strings.NewReplacer(...) 块里抽出占位符 token 集 */
function wasmPlaceholders(): string[] {
  const m = WASM_SRC.match(/r := strings\.NewReplacer\(([\s\S]*?)\n\t\)/);
  assert.ok(m, 'wasm 里应能找到 strings.NewReplacer 占位符表');
  const out: string[] = [];
  const re = /"(\{[a-z_]+\})"/g;
  let x: RegExpExecArray | null;
  while ((x = re.exec(m![1])) !== null) out.push(x[1]);
  return out;
}

/** 从 GUI 页 PH_KEYS 抽出占位符 token 集 */
function guiPlaceholders(): string[] {
  const m = GUI_APP.match(/var PH_KEYS = \[([\s\S]*?)\];/);
  assert.ok(m, 'GUI 页应能找到 PH_KEYS');
  const out: string[] = [];
  const re = /'([a-z_]+)'/g;
  let x: RegExpExecArray | null;
  while ((x = re.exec(m![1])) !== null) out.push('{' + x[1] + '}');
  return out;
}

test('占位符集：wasm 与 GUI 页逐字一致（数量与顺序）', () => {
  const a = wasmPlaceholders();
  const b = guiPlaceholders();
  assert.deepEqual(a, b, `wasm 与 GUI 占位符集不一致\nwasm=${a.join(',')}\n gui=${b.join(',')}`);
  assert.equal(a.length, 18, '占位符应为 18 个（新增 {port} 与 {sec_proxy}）');
  // 两个新占位符必须在两侧都存在
  for (const k of ['{port}', '{sec_proxy}']) {
    assert.ok(a.includes(k) && b.includes(k), `缺少新占位符 ${k}`);
  }
});

test('配置字段集：工具级/结果级字段 wasm 与 GUI 两侧同名', () => {
  const toolFields = ['Name', 'Command', 'Count', 'Python', 'KeepAlive', 'Enabled', 'RunMode',
    'WorkDir', 'TimeoutSec', 'EnvLines', 'ReplayProxy', 'ResultRank', 'VulnName', 'Results'];
  const resultFields = ['Path', 'RenderMode', 'Rank', 'VulnName'];
  const cfgFields = ['Processes', 'FinishWait', 'ProxyReadyWait'];
  for (const f of toolFields) {
    assert.ok(WASM_SRC.includes('json:"' + f + '"'), `wasm 工具级字段缺 ${f}`);
    assert.ok(GUI_APP.includes(f + ':'), `GUI 页工具级字段缺 ${f}`);
  }
  for (const f of resultFields) {
    assert.ok(WASM_SRC.includes('json:"' + f + '"'), `wasm 结果级字段缺 ${f}`);
    assert.ok(new RegExp(f + ":\\s*'").test(GUI_APP) || GUI_APP.includes(f + ':'), `GUI 页结果级字段缺 ${f}`);
  }
  for (const f of cfgFields) {
    assert.ok(WASM_SRC.includes('json:"' + f + '"'), `wasm 配置级字段缺 ${f}`);
    assert.ok(GUI_APP.includes(f), `GUI 页配置级字段缺 ${f}`);
  }
  // 旧版全局字段必须彻底移除（本次重设计不考虑旧配置兼容）
  assert.ok(!/ReplayProxy string\s+`json:"ReplayProxy"`[\s\S]{0,200}type extConfig/.test(WASM_SRC), 'extConfig 不应再有全局 ReplayProxy');
  assert.ok(!/ResultRank string\s+`json:"ResultRank"`[\s\S]{0,200}type extConfig/.test(WASM_SRC), 'extConfig 不应再有全局 ResultRank');
});

test('任务环境：{sec_proxy} 取的是任务「安全测试代理设置」（宿主字段 secTestProxy）', () => {
  assert.ok(/secTestProxy/.test(TASKCTX_GO), '宿主任务环境需提供 secTestProxy');
  assert.ok(/SecTestProxyAddress/.test(TASKCTX_GO), 'secTestProxy 必须取自任务配置的 SecTestProxyAddress');
  assert.ok(/"secTestProxy"/.test(WASM_SRC), 'wasm 任务环境结构需消费 secTestProxy');
  assert.ok(WASM_SRC.includes('"{sec_proxy}", env.SecTestProxy'), '{sec_proxy} 必须绑定 env.SecTestProxy');
});

test('app_free_port：宿主注册且 wasm 导入（{port} 的来源）', () => {
  assert.ok(/"app_free_port"/.test(HOST_GO), '宿主需注册 app_free_port');
  assert.ok(/func allocFreePort\(/.test(HOST_GO), '宿主需实现 allocFreePort');
  assert.ok(/go:wasmimport env app_free_port/.test(WASM_SRC), 'wasm 需导入 app_free_port');
  assert.ok(/\{port\}/.test(WASM_SRC) && /allocPort\(\)/.test(WASM_SRC), 'wasm 需在需要时分配端口');
});

test('运行状况载荷：wasm 上报字段与 GUI 读取字段一致', () => {
  // wasm 侧状态进程结构
  const procFields = ['tool', 'key', 'taskIde', 'port', 'pid', 'running', 'keepAlive', 'resident', 'replayProxy'];
  for (const f of procFields) {
    assert.ok(WASM_SRC.includes('json:"' + f + '"'), `wasm 状态进程字段缺 ${f}`);
    assert.ok(new RegExp('\\b' + f + '\\b').test(GUI_APP), `GUI 未读取状态字段 ${f}`);
  }
  // 顶层载荷：pluginId/nodeUuid 必须有（控制器按这两个字段入库，缺了会被静默丢弃）
  assert.ok(/PluginStatusReport/.test(WASM_SRC), 'wasm 需经 PluginStatusReport 上报');
  assert.ok(/"pluginId": info\.PluginID/.test(WASM_SRC) && /"nodeUuid": info\.UUID/.test(WASM_SRC),
    '状态载荷必须带 pluginId/nodeUuid（app_node_info 取，缺了控制器静默丢弃）');
  assert.ok(/app_node_info/.test(WASM_SRC), 'wasm 需用 app_node_info 取自身身份');
  // GUI 侧轮询接口名与字段
  assert.ok(/GetPluginStatusReport/.test(GUI_APP), 'GUI 需轮询 GetPluginStatusReport');
  assert.ok(/d\.nodes/.test(GUI_APP) && /data\.processes/.test(GUI_APP), 'GUI 需按 nodes[].data.processes 渲染');
});

test('GUI 页三处副本内容一致（dev / GuiConfig 安装副本 / 控制器包 build）', (t) => {
  if (!GUI_APP_INSTALL || !GUI_HTML_INSTALL) {
    t.skip('本机无 GuiConfig 安装缓存（GUI 对账清理过），只比 dev 与控制器包');
  } else {
    assert.equal(GUI_APP_INSTALL, GUI_APP, 'GuiConfig 安装副本 app.js 与 dev 不一致（需跑 repack_official_plugins.py）');
    assert.equal(GUI_HTML_INSTALL, GUI_HTML, 'GuiConfig 安装副本 index.html 与 dev 不一致');
  }
  assert.equal(CONTROLLER_GUI_APP, GUI_APP, '控制器包 build/app.js 与 dev 不一致（分发出去的是旧页面）');
});

test('plugin.json 两条生成路径一致（在线安装 vs 离线 repack）', () => {
  // 两条路径各有自己的生成器：
  //   · 在线「安装到 GUI」→ electron/eleMain/plugin/guiPluginInstaller.ts（TS）
  //   · 离线重打包       → repack_official_plugins.py（Python）
  // 漂移过的真实事故：python 侧 DEFAULT_PERMS 漏了 aiagent.*（插件页 SDK 调用被权限层拒绝）、
  // 名称取到 languages 之前的空 name（插件名变成 uuid）、没写 names（切英文后仍显示中文名）。
  // 这里按**解析后的对象**比对（键顺序无关），把两套生成器的产物钉死在同一份 info.yaml 上。
  for (const uuid of ['plugin-exttools', 'plugin-sqlmap']) {
    const devRaw = read(`TestSecScanGui/plugins/${uuid}/plugin.json`);
    const dev = JSON.parse(devRaw);
    const installRaw = readOpt(`TestSecScanGui/GuiConfig/plugins/${uuid}/plugin.json`);
    if (!installRaw) continue; // 本机无安装缓存：只校验 dev 侧必填字段
    const install = JSON.parse(installRaw);
    assert.deepEqual(install, dev, `${uuid}：GuiConfig 安装副本 plugin.json 与 dev 不一致（需跑 repack_official_plugins.py）`);
    // 多语言名称/简介必须有（否则界面切英文后插件名不会跟着变）
    assert.ok(install.names && install.names.cn && install.names.en, `${uuid}：plugin.json 缺少 names.cn/names.en`);
    assert.ok(install.descriptions && install.descriptions.cn && install.descriptions.en, `${uuid}：plugin.json 缺少 descriptions.cn/en`);
  }
});

test('插件页导航：六个页签齐全且 html/app.js 命名一致', () => {
  const tabs = ['tools', 'edit', 'status', 'deploy', 'ph', 'global'];
  for (const k of tabs) {
    assert.ok(GUI_HTML.includes('data-tab="' + k + '"'), `index.html 缺页签 ${k}`);
    assert.ok(GUI_HTML.includes('id="page-' + k + '"'), `index.html 缺页面容器 page-${k}`);
    assert.ok(new RegExp("'" + k + "'").test(GUI_APP), `app.js 未处理页签 ${k}`);
  }
  // 目录提示：必须把「控制器包路径」与「节点运行时路径」都写给用户（用户反馈：提示里完全没说）
  assert.ok(GUI_APP.includes('Plugin/scan/'), '目录页需给出控制器侧的 tools 路径');
  assert.ok(GUI_APP.includes('scan-poc/plugin/'), '目录页需给出扫描节点侧的 tools 路径');
});

test('插件页 DOM 契约：app.js 里 $(\'id\') 引用的元素 id 都存在于 index.html', () => {
  const ids = new Set(Array.from(GUI_HTML.matchAll(/id="([A-Za-z0-9_-]+)"/g)).map((m) => m[1]));
  const used = Array.from(GUI_APP.matchAll(/\$\('([A-Za-z0-9_-]+)'\)/g)).map((m) => m[1]);
  const missing = used.filter((u) => !ids.has(u));
  assert.deepEqual(missing, [], `app.js 引用了 index.html 里不存在的元素 id（会运行时抛 TypeError）：${missing.join(',')}`);
  assert.ok(used.length > 10, 'app.js 应通过 $() 引用页面元素');
});

test('插件包文档与清单同步（engine.json 说明 18 占位符与新行为）', () => {
  assert.ok(/18 占位符/.test(ENGINE_JSON), 'engine.json 描述需说明 18 占位符');
  assert.ok(/exttools-state-<taskIde>/.test(ENGINE_JSON), 'engine.json 描述需说明按任务隔离的状态文件');
  assert.ok(/app_free_port/.test(ENGINE_JSON), 'engine.json 描述需说明 {port} 来自 app_free_port');
  const info = read('TestSecController/CtlConfig/plugins/plugin-exttools/Plugin/Controller/plugin-exttools/info.yaml');
  assert.ok(/占位符（18 个）/.test(info), 'info.yaml 详情需说明 18 占位符');
  assert.ok(/流量重放代理/.test(info) && /漏洞上报名称/.test(info), 'info.yaml 详情需说明工具级代理与上报名称');
  assert.ok(/scan-poc\/plugin\/plugin-exttools\/tools/.test(info), 'info.yaml 详情需写明工具目录');
});
