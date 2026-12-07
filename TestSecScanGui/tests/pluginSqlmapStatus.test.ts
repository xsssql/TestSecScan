/**
 * sqlmapApi 插件「程序运行状态 + 计数持久化」护栏（2026-10-21）
 *
 * 用户口径：
 *  1. sqlmapapi.py 启动失败（python 缺失/程序错误）时，GUI 插件页顶部要能看到
 *     「正常 / 启动中 / 错误 / 已停止」以及具体错误原因，而不是只进节点日志；
 *  2. 重启程序后「检测中 / 已完成 / 累计提交 / 发现注入」不能全变 0。
 *
 * 这类缺陷不报错、只表现为"页面看起来正常/全 0"，故用源码级护栏钉住三层接线：
 *  ① wasm 上报 procState/procError，并在 spawn/就绪失败时置 error；
 *  ② 控制器把 PluginStatusReport 快照落盘（CtlConfig/pluginStatus.json）并在启动时载回；
 *  ③ 插件页顶部/状态卡渲染程序状态与错误详情。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const ROOT = new URL('../../', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(ROOT, rel), 'utf8');

const WASM_SRC = 'TestSecController/CtlConfig/plugins/plugin-sqlmap/Plugin/scan/plugin-sqlmap/wasmsrc/main.go';
const GUI_JS = 'TestSecController/CtlConfig/plugins/plugin-sqlmap/Plugin/gui/plugin-sqlmap/build/app.js';
const GUI_HTML = 'TestSecController/CtlConfig/plugins/plugin-sqlmap/Plugin/gui/plugin-sqlmap/build/index.html';
const CTL_STATUS = 'TestSecController/dispatch/PluginStatus.go';
const CTL_INIT = 'TestSecController/dispatch/InitStart.go';

test('① wasm：状态字段 + 启动/就绪失败置 error 并上报', () => {
  const src = read(WASM_SRC);
  for (const field of ['ProcState', 'ProcError', 'ProcPid', 'ProcReady']) {
    assert.ok(src.includes(field), `pluginState 缺 ${field} 字段`);
  }
  assert.match(src, /"procState":\s*st\.ProcState/, 'PluginStatusReport 未上报 procState');
  assert.match(src, /"procError":\s*st\.ProcError/, 'PluginStatusReport 未上报 procError');
  // spawn 失败与就绪超时都必须把状态置 error（用户要看到"错误"，不是空白）
  const spawnFail = src.match(/启动 sqlmapapi 失败[\s\S]{0,600}?return/);
  assert.ok(spawnFail && /ProcState\s*=\s*"error"/.test(spawnFail[0]), 'spawn 失败未把 ProcState 置 error');
  const readyFail = src.match(/未在预期时间内就绪[\s\S]{0,600}?return/);
  assert.ok(readyFail && /ProcState\s*=\s*"error"/.test(readyFail[0]), '就绪超时未把 ProcState 置 error');
  assert.match(src, /ProcState:\s*"starting"/, 'OnTaskStart 未先把状态置 starting');
  assert.match(src, /ProcState\s*=\s*"running"/, '成功启动后未把状态置 running');
  assert.match(src, /ProcState\s*=\s*"stopped"/, '任务收口关闭进程后未把状态置 stopped');
});

test('② 控制器：PluginStatusReport 落盘并在启动时载回（重启不归零）', () => {
  const src = read(CTL_STATUS);
  assert.ok(src.includes('pluginStatus.json'), '持久化文件名/路径缺失');
  assert.match(src, /func loadPluginStatusStore\(\)/, '缺 loadPluginStatusStore');
  assert.match(src, /func persistPluginStatus\(\)/, '缺 persistPluginStatus');
  assert.match(src, /func schedulePluginStatusPersist\(\)/, '缺节流落盘');
  assert.match(src, /schedulePluginStatusPersist\(\)/, 'PluginStatusReport 未触发持久化');
  const init = read(CTL_INIT);
  assert.match(init, /loadPluginStatusStore\(\)/, '控制器启动未载入插件状态快照（重启后计数会归零）');
});

test('③ 插件页：顶部状态灯 + 程序状态条 + 错误详情', () => {
  const js = read(GUI_JS);
  const html = read(GUI_HTML);
  for (const k of ['procState', 'procError', 'heroState', 'procStateText', 'procNodeText', 'procChipClass']) {
    assert.ok(js.includes(k), `app.js 缺 ${k}（程序状态渲染链路不完整）`);
  }
  for (const k of ['procRunning', 'procStarting', 'procStopped', 'procError', 'procUnknown']) {
    assert.ok(js.includes(k + ':'), `app.js 缺 i18n 键 ${k}`);
  }
  assert.ok(html.includes('sq-proc-banner'), 'index.html 缺程序状态条');
  assert.ok(html.includes('{{ procStateText }}'), '状态条未绑定 procStateText');
  assert.ok(html.includes('status.procError'), '状态条/顶部未展示 procError');
  assert.ok(html.includes('{{ i18n.thProc }}'), '节点表缺「程序状态」列');
  assert.ok(html.includes(':class="heroState.cls"'), '顶部状态灯未按 heroState 渲染');
});
