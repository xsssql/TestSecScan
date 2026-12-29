/**
 * AI 历史任务聊天框「附件」护栏（2026-12-27）
 *
 * 两段：
 *   1. 跑真实实现 electron/eleMain/aiAttachments.ts（纯 Node，不 import electron）：
 *      文件 / 目录收集、二进制与依赖目录过滤、显式选中的单文件不过滤、相对路径保留、base64 正确。
 *   2. 源码级接线：preload ↔ 主进程 IPC 名、聊天框发送的字段名 ↔ 控制器 / AiAgent 的 Go 结构体标签
 *      （三端跨机器全靠这几个名字对得上，错一个就是静默丢附件）、中英文案齐全。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { collectAiAttachments, AI_ATTACH_BINARY_EXTS, AI_ATTACH_SKIP_DIRS } from '../electron/eleMain/aiAttachments.ts';

const read = (rel: string) => fs.readFileSync(new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'), 'utf8');
let seq = 0;
const tmp = () => { const d = fs.mkdtempSync(path.join(os.tmpdir(), `tss-att-${++seq}-`)); return d; };
const w = (p: string, s: string) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, s); };

test('目录：递归收集文本 / 文档 / 代码文件并保留相对路径，跳过二进制与依赖目录', () => {
  const d = tmp();
  try {
    w(path.join(d, 'docs', 'a.md'), '# a');
    w(path.join(d, 'src', 'main.go'), 'package main');
    w(path.join(d, 'src', 'app.py'), 'print(1)');
    w(path.join(d, 'docs', 'spec.pdf'), '%PDF-1.4');
    w(path.join(d, 'docs', 'sheet.xlsx'), 'xlsx-bytes');
    w(path.join(d, 'img', 'logo.png'), 'png');
    w(path.join(d, 'node_modules', 'dep', 'index.js'), 'dep');
    w(path.join(d, '.git', 'config'), 'git');
    w(path.join(d, 'a.exe'), 'exe');
    const r = collectAiAttachments([d]);
    // 目录内按文件名排序（localeCompare），子目录结构保留在相对路径里
    assert.deepEqual(r.items.map((i) => i.name), ['docs/a.md', 'docs/sheet.xlsx', 'docs/spec.pdf', 'src/app.py', 'src/main.go']);
    assert.equal(r.skipped, 2, 'img/logo.png 与 a.exe 计入跳过；node_modules / .git 整目录不计');
    const go = r.items.find((i) => i.name === 'src/main.go')!;
    assert.equal(Buffer.from(go.base64, 'base64').toString('utf8'), 'package main');
    assert.equal(go.size, 'package main'.length);
  } finally { fs.rmSync(d, { recursive: true, force: true }); }
});

test('显式选中的单个文件不受类型过滤；文件与目录可混合选择', () => {
  const d = tmp();
  try {
    w(path.join(d, 'notes.txt'), 'hello');
    w(path.join(d, 'tool.exe'), 'MZ');
    w(path.join(d, 'sub', 'b.json'), '{}');
    const r = collectAiAttachments([path.join(d, 'tool.exe'), path.join(d, 'sub')]);
    assert.deepEqual(r.items.map((i) => i.name), ['tool.exe', 'b.json']);
    assert.equal(r.skipped, 0);
  } finally { fs.rmSync(d, { recursive: true, force: true }); }
});

test('空选择返回空；超限文件跳过并计数', () => {
  assert.deepEqual(collectAiAttachments([]), { items: [], skipped: 0 });
  const d = tmp();
  try {
    // 单文件上限 20MB：造一个超限文件（稀疏写：只写首尾，避免真占 20MB 内存）
    const big = path.join(d, 'big.log');
    const fd = fs.openSync(big, 'w');
    fs.writeSync(fd, Buffer.alloc(1), 0, 1, 20 * 1024 * 1024 + 1);
    fs.closeSync(fd);
    w(path.join(d, 'small.txt'), 'ok');
    const r = collectAiAttachments([d]);
    assert.deepEqual(r.items.map((i) => i.name), ['small.txt']);
    assert.equal(r.skipped, 1);
  } finally { fs.rmSync(d, { recursive: true, force: true }); }
});

test('过滤清单本身：pdf / docx / xlsx / txt / 代码不在二进制清单里', () => {
  for (const ext of ['pdf', 'docx', 'xlsx', 'txt', 'md', 'go', 'py', 'java', 'json', 'xml', 'csv', 'log']) {
    assert.ok(!AI_ATTACH_BINARY_EXTS.includes(ext), `${ext} 不应被当作二进制跳过`);
  }
  for (const dir of ['node_modules', '.git', 'dist']) assert.ok(AI_ATTACH_SKIP_DIRS.includes(dir));
});

test('接线：IPC 名 / 发送字段 ↔ Go 结构体标签 / 中英文案', () => {
  const preload = read('../electron/preload.ts');
  const handlers = read('../electron/eleMain/Ipchandlers.ts');
  const box = read('../src/components/subcomponent/AiAgent/InlineChatBox.vue');
  const assertFile = (p: string, ...needles: string[]) => {
    const s = read(p);
    for (const n of needles) assert.ok(s.includes(n), `${p} 缺少 ${n}`);
  };
  // preload ↔ 主进程
  assert.ok(preload.includes("ipcRenderer.invoke('AiPickAttachments'"), 'preload 未接到 AiPickAttachments');
  assert.ok(handlers.includes("ipcMain.handle('AiPickAttachments'"), '主进程缺少 AiPickAttachments 处理器');
  assert.ok(handlers.includes("require('./aiAttachments')"), '主进程未引入附件收集模块');
  // 聊天框发送的字段名 ↔ 两端 Go 结构体（sessionId / hint 小写，attachments 小写；Name / Size / Base64 大写）
  assert.ok(box.includes('{ sessionId: sessionAtSend, hint: text, attachments: files }'), '发送负载字段名变了');
  const itemKeys = box.match(/interface PendingAttachment \{([^}]*)\}/)![1];
  for (const k of ['name', 'size', 'base64']) assert.ok(itemKeys.includes(k), `附件项缺字段 ${k}`);
  for (const go of ['../../TestSecController/config/AiAgent.go', '../../TestSecScanAiAgent/confType/AiTask.go']) {
    assertFile(go, 'json:"attachments,omitempty"', 'json:"Name"`', 'json:"Size"`', 'json:"Base64"`');
  }
  assertFile('../../TestSecController/dispatch/TcpGuiData.go', 'conf.AiCmdSendUserHint');
  assertFile('../../TestSecScanAiAgent/aiFun/TCPData.go', 'aiAgent.SaveHintAttachments(', 'aiAgent.BuildHintAttachmentContext(');
  // 界面：按钮 / 附件条 / 有附件即可发送
  assert.ok(box.includes('class="inline-chat-attach"'), '缺附件按钮');
  assert.ok(box.includes('class="ic-attach-list"'), '缺附件条');
  assert.ok(box.includes('(!inputText.trim() && !attachments.length)'), '带附件时也应可发送');
  // 中英文案
  const cn = JSON.parse(read('../GuiConfig/language/cn.json')).AiChat.Attach;
  const en = JSON.parse(read('../GuiConfig/language/en.json')).AiChat.Attach;
  assert.deepEqual(Object.keys(cn).sort(), Object.keys(en).sort());
  for (const m of box.matchAll(/\$?t\('AiChat\.Attach\.([A-Za-z]+)'/g)) assert.ok(m[1] in cn, `组件用了语言包没有的键 AiChat.Attach.${m[1]}`);
});
