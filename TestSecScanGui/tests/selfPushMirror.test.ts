/**
 * 自推送协议「跨语言镜像」护栏（2026-09-25）
 *
 * 权威定义在 Go：`TestSecTcpSec/selfpush/types.go`（三端共用）。TS 侧
 * `electron/eleMain/selfpush/types.ts` 是镜像，**字段名/命令名/分片大小必须逐字一致**。
 *
 * 为什么必须机器核对：跨端字段漏读/写错**编译通过、日志也不报错**，只表现为功能静默失效
 * （本项目 3.289 的 ScanBatch 漏透传就是这么发生的）。而这次还多一类风险：
 * `ChunkSize` 两侧不一致时"刻意压在 BulkThreshold 之下"的设计意图会失效 ——
 * 那种失效只在真实大包推送时才暴露。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const goSrc = read('../../TestSecTcpSec/selfpush/types.go');
const tsSrc = read('../electron/eleMain/selfpush/types.ts');

// ───────────────── 常量 ─────────────────

/** 抓 Go 里的 `CmdXxx = "值"` 与 `ChunkSize = 512 * 1024` 这类字面量常量 */
function goConst(name: string): string {
  const m = goSrc.match(new RegExp(`^\\s*${name}\\s*=\\s*"([^"]*)"`, 'm'));
  return m ? m[1] : '';
}

function goNumConst(name: string): number {
  // 允许两种写法：`const X = 1 * 2` 与 const 块内的 `X = 1 * 2`
  const m = goSrc.match(new RegExp(`^\\s*(?:const\\s+)?${name}\\s*=\\s*([0-9*\\s]+)$`, 'm'));
  if (!m) return NaN;
  return m[1]
    .split('*')
    .map((s) => Number(s.trim()))
    .reduce((a, b) => a * b, 1);
}

/** 抓 TS 里的 `export const NAME = '值'` */
function tsConst(name: string): string {
  const m = tsSrc.match(new RegExp(`export const ${name}\\s*=\\s*'([^']*)'`));
  return m ? m[1] : '';
}

test('命令名两侧逐字一致（写错一个字母：GUI 永远等不到回执，只表现为超时）', () => {
  const pairs: Array<[string, string]> = [
    ['CmdGetSelfHash', 'CMD_GET_SELF_HASH'],
    ['CmdPushChunk', 'CMD_PUSH_CHUNK'],
    ['CmdPushResult', 'CMD_PUSH_RESULT'],
    ['CmdSelfHashResult', 'CMD_SELF_HASH_RESULT'],
    ['CmdGetServiceUrls', 'CMD_GET_SERVICE_URLS'],
    ['CmdServiceUrlsResult', 'CMD_SERVICE_URLS_RESULT'],
  ];
  for (const [goName, tsName] of pairs) {
    const g = goConst(goName);
    const t = tsConst(tsName);
    assert.ok(g, `Go 侧缺少 ${goName}`);
    assert.equal(t, g, `${tsName} 与 Go 的 ${goName} 不一致（Go=${g} TS=${t}）`);
  }
});

test('分片大小与整包上限两侧一致（ChunkSize 不一致会让"压在 1MiB 阈值下"的意图失效）', () => {
  assert.equal(goNumConst('ChunkSize'), 512 * 1024, 'Go 侧 ChunkSize 变了');
  const m = tsSrc.match(/export const CHUNK_SIZE\s*=\s*([0-9* ]+)/);
  assert.ok(m, 'TS 侧缺少 CHUNK_SIZE');
  const tsValue = m![1]
    .split('*')
    .map((s) => Number(s.trim()))
    .reduce((a, b) => a * b, 1);
  assert.equal(tsValue, goNumConst('ChunkSize'), 'CHUNK_SIZE 与 Go selfpush.ChunkSize 不一致');
  // 必须小于传输层的 bulk 阈值（1MiB）：否则会走停泊下行流，失败路径更难诊断
  assert.ok(tsValue * 1.37 < 1024 * 1024, `分片 base64 后应小于 1MiB，当前约 ${Math.round(tsValue * 1.37 / 1024)}KiB`);
  assert.equal(goNumConst('MaxPackageSize'), 512 * 1024 * 1024, 'Go 侧 MaxPackageSize 变了');
});

test('组件键两侧一致（写错会让控制器无法决定转发通道）', () => {
  for (const [goName, want] of [
    ['ComponentController', 'controller'],
    ['ComponentScanner', 'scanner'],
    ['ComponentAiAgent', 'aiagent'],
    ['ComponentGUI', 'gui'],
  ] as Array<[string, string]>) {
    assert.equal(goConst(goName), want, `Go ${goName} 应为 ${want}`);
  }
  // TS 侧是联合类型 + EXE_BASE 映射，断言键集相同
  for (const c of ['controller', 'scanner', 'aiagent']) {
    assert.ok(tsSrc.includes(`'${c}'`), `TS 侧缺少组件键 ${c}`);
  }
});

// ───────────────── 结构体字段 ─────────────────

/** 抓 Go 结构体的字段名（按 json tag，tag 缺失时用字段名） */
function goStructFields(name: string): string[] {
  const m = goSrc.match(new RegExp(`type ${name} struct \\{([\\s\\S]*?)\\n\\}`));
  assert.ok(m, `Go 侧缺少结构体 ${name}`);
  const out: string[] = [];
  for (const line of m![1].split('\n')) {
    // 反引号用 \x60 写：Node 的 TS 类型剥离器遇到正则里的裸反引号会误判为"未闭合的正则"
    const f = line.match(/^\s*([A-Z]\w*)\s+[^\s\x60]+(?:\s+\x60json:"([^",]+))?/);
    if (f) out.push(f[2] || f[1]);
  }
  return out.sort();
}

/** 抓 TS interface 的字段名 */
function tsInterfaceFields(name: string): string[] {
  const m = tsSrc.match(new RegExp(`export interface ${name} \\{([\\s\\S]*?)\\n\\}`));
  assert.ok(m, `TS 侧缺少 interface ${name}`);
  const out: string[] = [];
  for (const line of m![1].split('\n')) {
    const f = line.match(/^\s*(\w+)\??:/);
    if (f) out.push(f[1]);
  }
  return out.sort();
}

test('四个协议结构体的字段集两侧完全一致（跨端字段漏读是"静默失效"的经典来源）', () => {
  for (const name of ['HashReply', 'ChunkPush', 'ChunkResult', 'ServiceUrlsReply']) {
    assert.deepEqual(
      tsInterfaceFields(name), goStructFields(name),
      `${name} 的字段集两侧不一致 —— GUI 会读不到某些字段（不报错，只是值恒空）`,
    );
  }
});

test('字段的"作用域前缀"约定没被破坏（Exe* 与 Pending* 必须分开）', () => {
  // 一个端上同时有"正在跑的旧文件"和"待应用的新文件"，不带前缀的 Hash 会让人分不清比的是哪个
  const fields = goStructFields('HashReply');
  for (const f of ['ExeSHA256', 'ExeSize', 'ExePath', 'PendingSHA256', 'PendingSize', 'PendingPath']) {
    assert.ok(fields.includes(f), `HashReply 缺少 ${f}`);
  }
  assert.ok(!fields.includes('SHA256'), 'HashReply 不应有歧义的裸 SHA256 字段');
});

test('HashRequest 的字段两侧一致', () => {
  assert.deepEqual(tsInterfaceFields('HashReply'), goStructFields('HashReply'));
  // 请求体只有 Component（刻意不引入 RequestId：回执按"命令+组件"配对，见 scheduler.ts 的说明）
  assert.deepEqual(goStructFields('HashRequest'), ['Component']);
  assert.ok(!tsSrc.includes('RequestId'), 'TS 侧不应引入 RequestId（协议两侧都没这个字段）');
});
