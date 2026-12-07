/**
 * tests/guiTcpChannel.test.ts —— GUI 的 TCP 一级通道护栏（2026-09-20）
 *
 * 由来（真实事故）：v2 传输层按「角色 × 通道」做**最小授权**
 * （`TestSecTcpSec/tcpsec/identity.go` 的 `channelAllow`）：证书只回答"你是谁"，
 * 通道白名单回答"你能发什么"。GUI 角色**只被允许发 `MainGui`**。
 *
 * 而 GUI 里原先有 7 处"把指令转给某个节点"的调用直接走了 `relayData` ——
 * 那是**扫描节点角色**的通道，于是被 v2 拦下并告警：
 *
 *     Ctl.TcpSec-21  v2 通道越权已拦截: 角色=gui UUID=GUI-xxxx 通道=relayData
 *
 * 界面表现是"点了按钮没反应"（帧在传输层被丢弃，业务层根本收不到）。
 * 受影响：数据包重放、常用功能、修改节点配置、被动流量转发/重放、Hook 取包详情。
 *
 * 修法：GUI 一律走 `MainGui`，由控制器 `dispatch/GuiRelay.go` 的白名单校验后转发。
 *
 * 本护栏钉住两件事：
 *   A. **GUI 任何地方都不许再发 `relayData`**（发出去必被 v2 拦掉，且只在控制器日志里留痕，
 *      GUI 侧完全无感 —— 这类"静默失效"必须靠护栏兜住）；
 *   B. **两侧白名单必须对齐**：GUI 转发给节点的指令，控制器白名单里必须有；
 *      控制器白名单里的条目，GUI 也必须真的在用（防留下已废弃的死条目）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join, relative } from 'node:path';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const GUI = p('..');

function walk(dir: string, out: string[] = []): string[] {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, e.name);
    if (e.isDirectory()) {
      if (e.name !== 'node_modules' && e.name !== 'dist') walk(full, out);
    } else if (/\.(vue|ts)$/.test(e.name) && !e.name.includes('.bak')) {
      out.push(full);
    }
  }
  return out;
}

const srcFiles = walk(p('../src')).filter((f) => !f.endsWith('.d.ts'));

// ───────────────── A. 不许再发 relayData ─────────────────

test('GUI 任何地方都不得在 relayData 通道发送（v2 会按角色拦掉）', () => {
  const bad: string[] = [];
  for (const f of srcFiles) {
    const rel = relative(GUI, f).split('\\').join('/');
    readFileSync(f, 'utf8').split('\n').forEach((line, i) => {
      const s = line.trim();
      if (s.startsWith('//') || s.startsWith('*') || s.startsWith('/*')) return;  // 注释里说明历史原因允许
      // 匹配 TcpSend('relayData', ...) / TcpSend("relayData", ...)
      if (/TcpSend\(\s*['"]relayData['"]/.test(line)) bad.push(`${rel}:${i + 1}  ${s.slice(0, 90)}`);
    });
  }
  assert.deepEqual(bad, [],
    '以下位置仍在 relayData 通道发送 —— v2 里 GUI 角色不允许该通道，帧会被静默丢弃' +
    '（只在控制器日志留下 Ctl.TcpSec-21），界面表现为"点了没反应"。\n' +
    '请改走 MainGui 通道，并把指令登记到 TestSecController/dispatch/GuiRelay.go 的白名单:\n' + bad.join('\n'));
});

// ───────────────── B. 两侧白名单对齐 ─────────────────

/** 从控制器 dispatch/GuiRelay.go 里解析出白名单条目 */
function controllerAllowlist(): string[] {
  const go = readFileSync(p('../../TestSecController/dispatch/GuiRelay.go'), 'utf8');
  const start = go.indexOf('var guiRelayCommands = map[string]bool{');
  assert.ok(start >= 0, '找不到控制器侧白名单 guiRelayCommands');
  const block = go.slice(start, go.indexOf('}', start));
  return [...block.matchAll(/"([A-Za-z0-9_-]+)"\s*:\s*true/g)].map((m) => m[1]);
}

/** 收集 GUI 里"发往某个节点/scan/all"的 MainGui 指令（Command3Str 非空） */
function guiRelayedCommands(): Map<string, string> {
  const out = new Map<string, string>();
  for (const f of srcFiles) {
    const rel = relative(GUI, f).split('\\').join('/');
    const src = readFileSync(f, 'utf8');
    // TcpSend('MainGui', 'cmd', <dest>, ...) —— dest 非空即"转发给节点/广播"
    for (const m of src.matchAll(/TcpSend\(\s*['"]MainGui['"]\s*,\s*['"]([A-Za-z0-9_-]+)['"]\s*,\s*([^,]+),/g)) {
      const cmd = m[1];
      const dest = m[2].trim();
      if (dest === "''" || dest === '""') continue;   // 目标是控制器自己
      if (!out.has(cmd)) out.set(cmd, rel);
    }
    // HookTrafficList 这类把指令名放在变量里的写法：TcpSend("MainGui", result.CommandA, "scan", ...)
    for (const m of src.matchAll(/TcpSend\(\s*['"]MainGui['"]\s*,\s*result\.CommandA\s*,\s*(['"])([^'"]+)\1/g)) {
      // 该处 CommandA 固定为 GetHookPacketDetail（见上方 result 字面量）
      if (m[2] === 'scan' && !out.has('GetHookPacketDetail')) out.set('GetHookPacketDetail', rel);
    }
  }
  return out;
}

test('GUI 转发给节点的指令，控制器白名单里都有（漏登记 = 被 v2 静默拦下）', () => {
  const allow = new Set(controllerAllowlist());
  // 已知由控制器自己处理（不转发给节点）的指令：它们虽然带非空 Command3Str，
  // 但在 MainGui 分支里就地处理/内部自行转发，不经过 GuiRelay 白名单。
  const HANDLED_BY_CONTROLLER = new Set(['SaveTask', 'newWebTaskStartListen', 'newWebTaskStopListen', 'ToolAuthConfirm']);

  const missing: string[] = [];
  for (const [cmd, file] of guiRelayedCommands()) {
    if (allow.has(cmd) || HANDLED_BY_CONTROLLER.has(cmd)) continue;
    missing.push(`${cmd}  （用于 ${file}）`);
  }
  assert.deepEqual(missing, [],
    '以下指令 GUI 发给了节点，但控制器 GuiRelay 白名单里没有 —— 会被 v2 静默拦下。' +
    '请在 TestSecController/dispatch/GuiRelay.go 登记:\n' + missing.join('\n'));
});

test('控制器白名单里的条目 GUI 都在用（防留下废弃死条目）', () => {
  const used = guiRelayedCommands();
  const unused = controllerAllowlist().filter((c) => !used.has(c));
  assert.deepEqual(unused, [],
    '以下白名单条目在 GUI 侧已无人使用 —— 属于放开了却没人用的口子，应删掉（白名单越小越安全）:\n'
    + unused.join('\n'));
});

test('两侧文件都存在（护栏自证没走错路径）', () => {
  assert.ok(existsSync(p('../../TestSecController/dispatch/GuiRelay.go')), '找不到控制器侧 GuiRelay.go');
  assert.ok(controllerAllowlist().length >= 5, '白名单解析结果异常（过少，可能解析逻辑失效）');
  assert.ok(guiRelayedCommands().size >= 5, 'GUI 转发指令解析结果异常（过少，可能解析逻辑失效）');
});
