/**
 * tests/tcpFrameSplit.test.ts —— 7 段明文帧切分护栏（2026-09-23 新增，见 CLAUDE.md 3.285）
 *
 * ============================================================================
 * 由来（2026-09-23 真机事故）
 * ============================================================================
 * `TcpClient._dispatchPacket` 的分段逻辑被"改进"坏了：
 *
 *   改成"**只切前 6 个分隔符**、剩余整体作 body"
 *      ⇒ 第 7 段把**末尾分隔符也带上** ⇒ body 变成 `{...}<!|!>`
 *      ⇒ GUI 侧 JSON.parse 全部失败
 *      ⇒ **任务列表 / AI 渗透代理整片无数据**（用户报的两处同时白掉）
 *
 * 为什么"只切 N-1"看起来合理却是错的：本协议**末尾本来就有一个分隔符**。
 *
 *   uuid <SEP> cmd1 <SEP> cmd2 <SEP> cmd3 <SEP> cmd4 <SEP> source <SEP> body <SEP>
 *   └─0─┘     └─1─┘     └─2─┘     └─3─┘     └─4─┘     └──5───┘     └─6─┘     └7┘
 *                                                                          ↑ 空串，忽略
 *
 * Go 侧 `tcpsec.stampIdentity` 用 `bytes.Split(payload, sep)` ⇒ **段数是 8**，
 * 权威取值是 **body = 第 6 段（0 基）**。本端必须与它**逐字节同语义**。
 *
 * 本用例把这条契约定死，并用**真实 Buffer 做行为断言**（不是源码字符串断言）——
 * 这正是它能抓到上面那个 bug 的原因：源码字符串断言当时是全绿的。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const SEP = Buffer.from('<!|!>');

/** 权威参考实现：照抄 Go 侧 `bytes.Split(payload, sep)[0..6]` 的语义 */
function goSemanticsSplit(payload: Buffer): Buffer[] | null {
  const segs = payload.toString('latin1').split('<!|!>');
  if (segs.length < 7) return null;
  return segs.slice(0, 7).map((s) => Buffer.from(s, 'latin1'));
}

/**
 * 与 `TcpClient._dispatchPacket` 内联实现**逐行等价**的切分（从源码抽出来单测）。
 *
 * ⚠️ **这是"镜像实现"，本身不是被测对象** —— 反向验证时已证明：源码被改坏（body 带上
 * 末尾分隔符）时，镜像实现仍全绿。所以行为断言**必须跑真实源码**，见下方
 * `splitFrameFromSource()` + "真实源码行为断言"那组用例；本镜像只用于
 * "与 Go 语义逐字节一致"的对照测试。
 */
function splitFrameMirror(data: Buffer): Buffer[] | null {
  const parts: Buffer[] = [];
  let cursor = 0;
  while (parts.length < 6) {
    const at = data.indexOf(SEP, cursor);
    if (at === -1) break;
    parts.push(data.slice(cursor, at));
    cursor = at + SEP.length;
  }
  if (parts.length === 6) {
    const tail = data.indexOf(SEP, cursor);
    parts.push(tail === -1 ? data.slice(cursor) : data.slice(cursor, tail));
  }
  return parts.length === 7 ? parts : null;
}

/** 读 `TcpClient.ts` 源码（Windows 盘符路径要还原，不能用 URL.pathname 直接当路径） */
function readTcpClientSource(): string {
  const srcPath = new URL('../electron/eleMain/TcpClient.ts', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
  return readFileSync(srcPath, 'utf8');
}

/**
 * 剥掉 TS 类型标注，让抽出来的代码段能在 `new Function` 里当 JS 跑。
 *
 * ⚠️ 护栏第一版在这里踩过一个坑：用 `.replace(/\(tail === -1 \? ...\)/g, '$1')`
 * 去"去掉最外层括号"，但那个正则**没有捕获组**，`$1` 变成字面量，
 * 于是 `parts.push(...)` 被替换成 `parts.push$1` ⇒ 语法错误 ⇒ 用例 1–5 全红
 * （**源码本身是对的**，红的是护栏自己）。
 * 教训：与其用正则去改写表达式，不如**只剥类型标注、其余原样保留**。
 */
function stripTsTypes(seg: string): string {
  const T = '(?:Buffer\\[\\]|Buffer|number|string|boolean|any)';
  return seg
    // 先剥**数组**形态（`: Buffer[]`）—— 必须排在裸类型前面，且非贪婪，
    // 否则 `:\s*Buffer` 会先吃掉 `: Buffer` 而把 `[]` 留在原地，得到 `const parts[] = []`
    // （护栏第二版就踩了这个：`Missing initializer in const declaration`）
    .replace(new RegExp(`:\\s*${T}\\[\\]`, 'g'), '')
    // 再剥裸类型标注：`: number` / `: Buffer` / `: string` …
    .replace(new RegExp(`:\\s*${T}\\b`, 'g'), '')
    // `as Xxx` 断言
    .replace(new RegExp(`\\s+as\\s+${T}\\b`, 'g'), '');
}

/**
 * 从 `TcpClient.ts` **真实源码**里抽出 `_dispatchPacket` 的分段代码并求值执行。
 *
 * 这样测的就是**线上跑的那段代码**，而不是手抄的镜像 —— 反向验证时必须能变红
 * （镜像实现是抓不到 bug 的，这一点已被反向验证证伪过）。
 *
 * 做法：取实现体里 `const parts` 到 `if (parts.length === 7)` 之前的片段，
 * 剥掉类型标注（TS → JS），放进 `new Function` 里跑。
 */
function splitFrameFromSource(data: Buffer): Buffer[] | null {
  const src = readTcpClientSource();

  const implAt = src.indexOf('_dispatchPacket(encrypted: Buffer)');
  assert.ok(implAt > 0, '未找到 _dispatchPacket 的实现体');
  const open = src.indexOf('{', implAt);
  let depth = 0, end = -1;
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}' && --depth === 0) { end = i; break; }
  }
  assert.ok(end > open, '_dispatchPacket 实现体没有闭合');
  const impl = src.slice(open, end + 1);

  // 只取"切分段"：从 `const parts` 到 `if (parts.length === 7)` 之前
  const segStart = impl.indexOf('const parts');
  const segEnd = impl.indexOf('if (parts.length === 7)');
  assert.ok(segStart > 0 && segEnd > segStart, '未能从源码里定位切分段（实现结构变了？）');
  const seg = stripTsTypes(impl.slice(segStart, segEnd));

  const fn = new Function('data', 'CONNECT_TEXT', `${seg}\nreturn parts.length === 7 ? parts : null;`);
  return fn(data, SEP) as Buffer[] | null;
}

/** 按线上格式组一帧（含**末尾分隔符**） */
function buildFrame(fields: {
  uuid?: string; cmd1?: string; cmd2?: string; cmd3?: string; cmd4?: string; source?: string; body?: string;
}): Buffer {
  const { uuid = 'uuid-gui', cmd1 = 'ToGuiVueData', cmd2 = 'Cmd', cmd3 = '', cmd4 = '', source = '0', body = '' } = fields;
  return Buffer.concat([
    Buffer.from(uuid), SEP,
    Buffer.from(cmd1), SEP,
    Buffer.from(cmd2), SEP,
    Buffer.from(cmd3), SEP,
    Buffer.from(cmd4), SEP,
    Buffer.from(source), SEP,
    Buffer.from(body), SEP,
  ]);
}

// ============================================================================
// ① 核心回归：body **不得**带上末尾分隔符 —— **跑真实源码**
// ============================================================================
test('回归护栏：body 不得包含末尾分隔符 `<SEP>`（曾导致任务列表/AI 面板整片无数据）', () => {
  const body = '{"CommandA":"GetTcpRecordsResult","Data":{"data":null,"success":true,"total":0}}';
  const parts = splitFrameFromSource(buildFrame({ body }))!;
  assert.ok(parts, '真实源码未能切出 7 段');
  assert.equal(parts.length, 7);
  assert.equal(parts[6].toString(), body, 'body 被污染（多带了末尾分隔符）');
  assert.ok(!parts[6].toString().includes('<!|!>'), 'body 里出现了分隔符 —— 回包会变成 `{...}<!|!>`，JSON.parse 全失败');

  // 真正决定性的断言：body 必须能被 JSON.parse
  assert.doesNotThrow(() => JSON.parse(parts[6].toString()), 'body 不是合法 JSON —— 前端会拿不到数据');
});

test('回归护栏：body 中间的空字段不得错位（cmd3/cmd4 为空是常态）', () => {
  const parts = splitFrameFromSource(buildFrame({ cmd1: 'ToGuiVueData', cmd2: 'GetAiTaskListResult', cmd3: '', cmd4: '', body: '{"a":1}' }))!;
  assert.equal(parts[1].toString(), 'ToGuiVueData');
  assert.equal(parts[2].toString(), 'GetAiTaskListResult');
  assert.equal(parts[3].toString(), '');
  assert.equal(parts[4].toString(), '');
  assert.equal(parts[5].toString(), '0');
  assert.equal(parts[6].toString(), '{"a":1}');
});

test('回归护栏：空 body 也必须切出第 7 段（空串），而不是退化成段数不足', () => {
  const parts = splitFrameFromSource(buildFrame({ body: '' }))!;
  assert.ok(parts, '空 body 的帧被真实源码误判为损坏');
  assert.equal(parts.length, 7, '空 body 的帧被误判为损坏');
  assert.equal(parts[6].toString(), '');
});

// ============================================================================
// ② 与 Go 侧 `bytes.Split` 同语义（含随机模糊）—— 真实源码 × 参考实现
// ============================================================================
test('与 Go 侧 bytes.Split 语义逐字节一致（含中文/二进制/300 组随机 body）', () => {
  const fixed = [
    buildFrame({ body: '{"a":1}' }),
    buildFrame({ body: '' }),
    buildFrame({ body: '{"CommandA":"GetAiTaskListResult","Data":{"Tasks":[{"Conclusion":"限流 429"}]}}' }),
    buildFrame({ cmd1: 'MainGui', cmd2: 'GetSetConfig', cmd3: 'x', cmd4: 'y', source: '1', body: '{"z":[1,2,3]}' }),
  ];
  for (const f of fixed) {
    assert.deepEqual(
      splitFrameFromSource(f)?.map((b) => b.toString('latin1')) ?? null,
      goSemanticsSplit(f)?.map((b) => b.toString('latin1')) ?? null,
      '与 Go bytes.Split 的取值不一致',
    );
  }

  // 随机 body（含中文与高位字节），确保不是"只对某几个样例凑对"
  let seed = 20260923;
  const rnd = (): number => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff;
  for (let i = 0; i < 300; i++) {
    let s = '';
    const len = Math.floor(rnd() * 300);
    for (let j = 0; j < len; j++) {
      s += rnd() < 0.3
        ? String.fromCharCode(0x4e00 + Math.floor(rnd() * 500))   // 中文
        : String.fromCharCode(32 + Math.floor(rnd() * 90));       // 可见 ASCII
    }
    const f = buildFrame({ body: s });
    assert.deepEqual(
      splitFrameFromSource(f)?.map((b) => b.toString('latin1')) ?? null,
      goSemanticsSplit(f)?.map((b) => b.toString('latin1')) ?? null,
      `随机体第 ${i} 组与 Go 语义不一致`,
    );
  }

  // 镜像实现与真实源码必须一致（镜像只用在这里做交叉校验）
  for (const f of fixed) {
    assert.deepEqual(
      splitFrameMirror(f)?.map((b) => b.toString('latin1')) ?? null,
      splitFrameFromSource(f)?.map((b) => b.toString('latin1')) ?? null,
      '镜像实现与真实源码行为不一致 —— 请同步镜像',
    );
  }
});

// ============================================================================
// ③ 容错：缺尾分隔符 / 头字段不全 —— 真实源码
// ============================================================================
test('容错：缺少末尾分隔符的帧仍应切出 body（取到末尾）', () => {
  const noTail = Buffer.concat([
    Buffer.from('uuid'), SEP, Buffer.from('c1'), SEP, Buffer.from('c2'), SEP,
    Buffer.from('c3'), SEP, Buffer.from('c4'), SEP, Buffer.from('0'), SEP, Buffer.from('{"x":9}'),
  ]);
  const parts = splitFrameFromSource(noTail)!;
  assert.ok(parts, '真实源码未能切出 7 段');
  assert.equal(parts.length, 7);
  assert.equal(parts[6].toString(), '{"x":9}');
});

test('容错：头字段不足 6 段时返回 null（调用方按损坏帧处理，不得静默产出错位 body）', () => {
  const short = Buffer.concat([Buffer.from('uuid'), SEP, Buffer.from('c1'), SEP, Buffer.from('c2')]);
  assert.equal(splitFrameFromSource(short), null, '段数不足却仍产出了"帧"——会派发一条 cmd 全错的伪指令');
});

// ============================================================================
// ④ 镜像一致性：确保上面的 splitFrame 与源码里的写法真的是同一套逻辑
// ============================================================================
test('镜像一致性：源码里不得出现 `data.split(CONNECT_TEXT)`（Buffer 没有 split 方法）', () => {
  const srcPath = new URL('../electron/eleMain/TcpClient.ts', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
  const src = readFileSync(srcPath, 'utf8');
  assert.ok(
    !/\bdata\.split\s*\(/.test(src),
    '源码里出现 data.split(...) —— Buffer **没有** split 方法，运行时会抛 TypeError',
  );
});

test('镜像一致性：源码必须是"切前 6 段 + 第 7 段取到下一个分隔符"，不得"剩余全部作 body"', () => {
  const srcPath = new URL('../electron/eleMain/TcpClient.ts', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
  const src = readFileSync(srcPath, 'utf8');

  // 取**实现体**（`_dispatchPacket(encrypted: Buffer): void {`），
  // 不能用 indexOf('_dispatchPacket(') —— 那会先命中类型声明里的同名签名，
  // 于是对着一行类型断言（护栏第一版就踩了这个，报假红）。
  const implAt = src.indexOf('_dispatchPacket(encrypted: Buffer)');
  assert.ok(implAt > 0, '未找到 _dispatchPacket 的实现体');
  const open = src.indexOf('{', implAt);
  let depth = 0, end = -1;
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}' && --depth === 0) { end = i; break; }
  }
  assert.ok(end > open, '_dispatchPacket 实现体没有闭合');
  const body = src.slice(open, end + 1);

  assert.ok(/while \(parts\.length < 6\)/.test(body), '源码不再"切前 6 段"——切分逻辑被改过，须同步本护栏与文档');
  assert.ok(/tail === -1 \? data\.slice\(cursor\) : data\.slice\(cursor, tail\)/.test(body),
    '源码第 7 段不再是"取到下一个分隔符为止"——这正是 body 被污染成 `{...}<!|!>` 的那个 bug');
  assert.ok(!/parts\.push\(data\.slice\(start\)\)/.test(body),
    '源码里出现 "parts.push(data.slice(start))"（剩余全部作 body）—— 会把末尾分隔符带进 body');
});
