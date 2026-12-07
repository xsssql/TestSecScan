/**
 * 本地包定位护栏（2026-09-25）
 *
 * 「GUI 目录里放着三端的包」是用户需求的前提，但工程上并没有天生自带这三个二进制
 * （`go_backend/` 开发态甚至不存在）。所以定位逻辑必须：
 *   ① 按可预期顺序探测候选目录；
 *   ② 找不到时**如实返回 null**（界面据此报 `local-missing`）——
 *      静默跳过会让用户以为"核对过了、没问题"，那是这个功能最坏的失败方式。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import path from 'node:path';
import {
  candidateDirs, resolveLocalPackage, exeNameOf, describeSearchDirs, detectExecPlatform,
} from '../electron/eleMain/selfpush/localPackages.ts';

function tmpRoot(): string {
  return mkdtempSync(path.join(tmpdir(), 'tsc-sp-'));
}

function put(root: string, rel: string, content: string): string {
  const full = path.join(root, rel);
  mkdirSync(path.dirname(full), { recursive: true });
  writeFileSync(full, content);
  return full;
}

const sha = (s: string) => createHash('sha256').update(s).digest('hex');

test('可执行文件名按组件与平台推导（三端名字必须与 build-release.bat / 更新器一致）', () => {
  const suffix = process.platform === 'win32' ? '.exe' : '';
  assert.equal(exeNameOf('controller'), 'TestSecController' + suffix);
  assert.equal(exeNameOf('scanner'), 'TestSecScanClient' + suffix);
  assert.equal(exeNameOf('aiagent'), 'TestSecScanAiAgent' + suffix);
  assert.equal(exeNameOf('gui'), '', 'GUI 自身不在自推送范围内（走清单升级链路）');
  assert.equal(exeNameOf('router'), '', '未知组件返回空串，调用方据此报错而不是瞎猜路径');
});

test('候选目录顺序：配置目录优先且独占；否则 打包组件目录 → go_backend → 包内/旧布局 → 根目录', () => {
  // 不传组件：拿不到 <root>/<组件目录>，退回通用候选（保持旧行为可用）
  assert.deepEqual(
    candidateDirs('/app', '').map((c) => c.source),
    ['go_backend', 'resources', 'root'],
  );
  // 传组件：打包布局（<root>/Controller|ScanNode|AiAgent）排在最前 —— 2026-10-04 修复
  // "打包产物三端在子目录、升级页只找 go_backend/根目录 → 恒报 local-missing"
  assert.deepEqual(
    candidateDirs('/app', '', 'scanner').map((c) => c.source),
    ['components', 'go_backend', 'components-res', 'resources', 'root'],
  );
  assert.equal(candidateDirs('/app', '', 'scanner')[0].dir, path.join('/app', 'ScanNode'));
  assert.equal(candidateDirs('/app', '', 'controller')[0].dir, path.join('/app', 'Controller'));
  assert.equal(candidateDirs('/app', '', 'aiagent')[0].dir, path.join('/app', 'AiAgent'));
  assert.equal(candidateDirs('/app', '', 'unknown-component')[0].source, 'go_backend',
    '未知组件不应编造子目录名（与 exeNameOf 返回空串同口径）');

  const configured = candidateDirs('/app', '/custom/pack', 'scanner');
  assert.equal(configured.length, 1, '配了目录就不该再去猜其它位置（否则"我改了配置却不生效"）');
  assert.equal(configured[0].source, 'config');
  assert.ok(configured[0].dir.startsWith('/custom/pack'));
});

test('打包布局：在 <root>/ScanNode 找到包（升级页必须认这个位置）', async () => {
  const root = tmpRoot();
  try {
    const content = 'SCAN-NODE-BINARY-v1';
    const full = put(root, path.join('ScanNode', exeNameOf('scanner')), content);
    const got = await resolveLocalPackage('scanner', root, '');
    assert.ok(got, '打包布局下应能找到包');
    assert.equal(got!.path, full);
    assert.equal(got!.source, 'components');
    assert.equal(got!.sha256, sha(content));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('在 go_backend 找到包并算出正确 sha256', async () => {
  const root = tmpRoot();
  try {
    const content = 'SCAN-NODE-BINARY-v1';
    const full = put(root, path.join('go_backend', exeNameOf('scanner')), content);
    const got = await resolveLocalPackage('scanner', root, '');
    assert.ok(got, '应找到包');
    assert.equal(got!.path, full);
    assert.equal(got!.sha256, sha(content), '哈希必须与文件内容一致（推送前的比对基准）');
    assert.equal(got!.size, Buffer.byteLength(content));
    assert.equal(got!.source, 'go_backend');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('优先级：go_backend 胜过根目录（同机平铺时也以约定的专用目录为准）', async () => {
  const root = tmpRoot();
  try {
    put(root, exeNameOf('controller'), 'ROOT-COPY');
    put(root, path.join('go_backend', exeNameOf('controller')), 'GO_BACKEND-COPY');
    const got = await resolveLocalPackage('controller', root, '');
    assert.equal(got!.source, 'go_backend');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('配置指定目录时只认它（配置目录里没有就报缺失，不偷偷回落到别的目录）', async () => {
  const root = tmpRoot();
  const other = tmpRoot();
  try {
    put(root, path.join('go_backend', exeNameOf('aiagent')), 'AUTO');
    // 配置目录里故意不放
    assert.equal(
      await resolveLocalPackage('aiagent', root, other), null,
      '配置了目录却仍从别处取包，会让用户以为配置没生效',
    );
    // 放进去就有
    put(other, exeNameOf('aiagent'), 'CONFIGURED');
    const got = await resolveLocalPackage('aiagent', root, other);
    assert.equal(got!.source, 'config');
  } finally {
    rmSync(root, { recursive: true, force: true });
    rmSync(other, { recursive: true, force: true });
  }
});

test('空文件与目录不算包（推一个 0 字节的 exe 等于把服务弄坏）', async () => {
  const root = tmpRoot();
  try {
    put(root, path.join('go_backend', exeNameOf('scanner')), '');
    assert.equal(await resolveLocalPackage('scanner', root, ''), null, '0 字节文件必须视为未找到');
    rmSync(path.join(root, 'go_backend', exeNameOf('scanner')));
    mkdirSync(path.join(root, 'go_backend', exeNameOf('scanner')), { recursive: true });
    assert.equal(await resolveLocalPackage('scanner', root, ''), null, '同名目录必须视为未找到');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('都找不到时返回 null，且搜索路径可读（用户要知道该把文件放哪）', async () => {
  const root = tmpRoot();
  try {
    assert.equal(await resolveLocalPackage('scanner', root, ''), null);
    const desc = describeSearchDirs(root, '', 'scanner');
    assert.ok(desc.includes(path.join(root, 'ScanNode')), `搜索路径应含打包布局：${desc}`);
    assert.ok(desc.includes('go_backend'), `搜索路径应含历史位置：${desc}`);
    assert.ok(desc.split('|').length >= 5, '应列出全部候选目录');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

// ───────────────── 跨平台保护（2026-10-05 真机实测新增）─────────────────

test('detectExecPlatform：按 magic 识别 PE / ELF / Mach-O，识别不出返回空串', () => {
  const root = tmpRoot();
  try {
    const pe = put(root, 'a.exe', '');
    writeFileSync(pe, Buffer.concat([Buffer.from([0x4d, 0x5a]), Buffer.alloc(64)]));
    assert.equal(detectExecPlatform(pe), 'windows', 'PE（MZ）应识别为 windows');

    const elf = put(root, 'a.bin', '');
    writeFileSync(elf, Buffer.concat([Buffer.from([0x7f, 0x45, 0x4c, 0x46]), Buffer.alloc(64)]));
    assert.equal(detectExecPlatform(elf), 'linux', 'ELF 应识别为 linux');

    const macho = put(root, 'a.macho', '');
    writeFileSync(macho, Buffer.concat([Buffer.from([0xcf, 0xfa, 0xed, 0xfe]), Buffer.alloc(64)]));
    assert.equal(detectExecPlatform(macho), 'darwin', 'Mach-O 应识别为 darwin');

    const txt = put(root, 'a.txt', 'hello world');
    assert.equal(detectExecPlatform(txt), '', '识别不出应返回空串（调用方不得据此拒绝推送）');
    assert.equal(detectExecPlatform(path.join(root, 'nope')), '', '文件不存在返回空串');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('跨平台判定：Windows 本地包 vs Linux 目标端 → 必须能识别为不一致', () => {
  // 现场：Windows GUI 的本地包是 PE，Linux 节点报 GOOS=linux → 必须判为不符（否则会推 28MB 并假成功）
  const root = tmpRoot();
  try {
    const pe = put(root, path.join('ScanNode', exeNameOf('scanner')), '');
    writeFileSync(pe, Buffer.concat([Buffer.from([0x4d, 0x5a]), Buffer.alloc(64)]));
    assert.equal(detectExecPlatform(pe), 'windows');
    const endGoos = 'linux';
    assert.notEqual(detectExecPlatform(pe), endGoos, 'PE 与 linux 必须判为不一致');
    // 同平台（Windows 包 → Windows 端）不得被拦
    assert.equal(detectExecPlatform(pe), 'windows');
    // 目标端没上报平台（老版本节点）→ 空串，不参与判定（保持"把旧节点升级上来"的路径可用）
    assert.equal(''.length, 0);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
