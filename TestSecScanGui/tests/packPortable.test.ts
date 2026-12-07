/**
 * 免安装版打包护栏（2026-09-25）
 *
 * 为什么值得测：打包产物有两条**跨工程契约**，破了都不会在打包时报错，
 * 而是在用户机器上升级到一半才炸：
 *   ① **根即安装根**：zip 里不能多套一层目录名（否则更新器把整棵目录塞进子目录，程序起不来）；
 *      客户端还有 `looksLikeGuiPackage()` 结构校验，标记缺失会直接拒绝应用。
 *   ② **GuiConfig/install.json + 根目录更新器**：缺 install.json 会被判成"安装版"而走 NSIS 静默安装
 *      （免安装场景根本不适用）；缺更新器则用户一点升级就得到「缺少更新器」。
 *
 * 本测试用"打包 → 用客户端自己的流式解压器解开 → 用客户端自己的结构校验判定"的**闭环**验证：
 * 打包侧是 zipPack.createZip，解压侧是 update/zipStream.extractZipFileToDir，互为对照。
 *
 * 为什么**不**spawn 子进程跑 CLI：本机（Windows）实测 `spawnSync(process.execPath)` 抛 EBUSY
 * （托管 Node 无法自我 fork，既有 tests/i18nGuards.test.ts 踩过同一个坑）。
 * 打包脚本已把逻辑导出成 `packPortable()`，进程内直接调用即可，既稳又快。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  mkdtempSync, mkdirSync, writeFileSync, readFileSync, existsSync, rmSync, statSync, readdirSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import {
  extractZipFileToDir, safeRelPath,
} from '../electron/eleMain/update/zipStream.ts';
import { looksLikeGuiPackage, parseSha256File, PORTABLE_PACKAGE_NAME } from '../electron/eleMain/update/portable.ts';
import {
  packPortable, buildEntries, UPDATER_NAME, DROP_SHA_NAME, INSTALL_INFO_REL,
} from '../scripts/pack-portable.mjs';

/** 造一个"看着像 electron-builder dir 产物"的假目录 */
function makeFakeUnpacked(root: string): void {
  writeFileSync(path.join(root, 'TestSecScanGui.exe'), Buffer.from('MZ-fake-exe'));
  mkdirSync(path.join(root, 'resources'), { recursive: true });
  writeFileSync(path.join(root, 'resources', 'app.asar'), Buffer.from('asar-payload'));
  mkdirSync(path.join(root, 'GuiConfig', 'language'), { recursive: true });
  writeFileSync(path.join(root, 'GuiConfig', 'language', 'cn.json'), '{"a":"b"}');
  mkdirSync(path.join(root, 'libs'), { recursive: true });
  writeFileSync(path.join(root, 'libs', 'native.dll'), Buffer.alloc(2048, 7));
}

function tmpDir(tag: string): string {
  return mkdtempSync(path.join(tmpdir(), `tsc-pack-${tag}-`));
}

function fakeInput(work: string, withUpdater = true): string {
  const inDir = path.join(work, 'win-unpacked');
  mkdirSync(inDir, { recursive: true });
  makeFakeUnpacked(inDir);
  if (withUpdater) writeFileSync(path.join(inDir, UPDATER_NAME), Buffer.from('MZ-updater'));
  return inDir;
}

/** 把落盘文件还原成 zip 条目相对路径 */
function relFilesOf(root: string): string[] {
  const rels: string[] = [];
  const walk = (rel: string): void => {
    const abs = rel ? path.join(root, rel) : root;
    for (const ent of readdirSync(abs, { withFileTypes: true })) {
      const child = rel ? `${rel}/${ent.name}` : ent.name;
      if (ent.isDirectory()) walk(child);
      else rels.push(child);
    }
  };
  walk('');
  return rels;
}

// ───────────────── ① 打包 → 解压 → 结构校验（闭环） ─────────────────

test('打包产出的 zip：根即安装根，能被客户端解压器解开并通过结构校验', async () => {
  const work = tmpDir('ok');
  try {
    const inDir = fakeInput(work);
    const outDir = path.join(work, 'release');

    const r = packPortable({
      input: inDir, version: '1.3.0', os: 'windows', arch: 'amd64', out: outDir,
    });

    assert.equal(path.basename(r.zipPath), 'TestSecScan-1.3.0-windows-amd64-portable.zip');
    assert.ok(existsSync(r.zipPath), '缺少版本化 zip 产物');
    assert.ok(existsSync(r.shaPath), '缺少 sha256 伴随文件');
    assert.equal(r.updaterBundled, true, '更新器应被内置');
    assert.deepEqual(r.warnings, [], '正常路径不应有告警');

    // 伴随文件必须能被客户端的解析器读出（这是格式契约）
    const sha = parseSha256File(readFileSync(r.shaPath, 'utf-8'));
    assert.equal(sha, r.sha256, '伴随文件里的 sha256 应与实际产物一致');
    assert.match(sha, /^[0-9a-f]{64}$/);

    // 用客户端自己的流式解压器解开
    const dest = path.join(work, 'extracted');
    const res = await extractZipFileToDir(r.zipPath, dest);

    assert.equal(existsSync(path.join(dest, 'TestSecScanGui.exe')), true, 'zip 根应有主程序');
    assert.equal(existsSync(path.join(dest, 'resources', 'app.asar')), true, 'zip 根应有 resources/app.asar');
    assert.equal(existsSync(path.join(dest, 'libs', 'native.dll')), true, '深层文件应保留');
    assert.equal(
      statSync(path.join(dest, 'libs', 'native.dll')).size, 2048,
      '解压出的内容长度应与原文件一致（CRC/偏移正确）',
    );
    assert.equal(
      readFileSync(path.join(dest, 'resources', 'app.asar'), 'utf-8'), 'asar-payload',
      '内容应逐字节一致',
    );

    // 客户端/更新器同一套结构校验
    assert.equal(looksLikeGuiPackage(dest), true, '解压结果必须被 looksLikeGuiPackage 认可');
    assert.deepEqual(res.skipped, [], '不应有条目被安全策略跳过');

    // install.json 必须是内存注入的那份，且状态为 portable
    const info = JSON.parse(readFileSync(path.join(dest, INSTALL_INFO_REL), 'utf-8'));
    assert.equal(info.form, 'portable');
    assert.equal(info.version, '1.3.0');
    assert.equal(info.os, 'windows');
    assert.equal(info.arch, 'amd64');
    assert.equal(info.updater, UPDATER_NAME);
    assert.ok(info.builtAt, '应记录构建时间');

    // 更新器必须在根目录（更新器运行时会先把自身复制到 %TEMP%）
    assert.equal(existsSync(path.join(dest, UPDATER_NAME)), true, 'zip 根应有独立更新器');

    // **关键回归**：不能多套一层目录（最容易犯的打包错误）
    assert.equal(
      existsSync(path.join(dest, 'win-unpacked')), false,
      'zip 里不能包含外层目录名（必须"根即安装根"）',
    );
    assert.equal(res.files, relFilesOf(dest).length, '解压统计口径应与实际落盘一致');
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

// ───────────────── ② 缺标记 / 版本非法必须拒绝 ─────────────────

test('输入目录不像 GUI 包时直接抛错，且不留下半成品产物', () => {
  const work = tmpDir('bad');
  try {
    const inDir = path.join(work, 'not-a-package');
    mkdirSync(inDir, { recursive: true });
    writeFileSync(path.join(inDir, 'readme.txt'), 'hello');
    const outDir = path.join(work, 'release');

    assert.throws(
      () => packPortable({ input: inDir, version: '1.3.0', os: 'windows', arch: 'amd64', out: outDir }),
      /不是 GUI 安装包/,
      '缺少包标记时必须失败',
    );
    assert.equal(existsSync(outDir), false, '失败时不应创建产物目录');
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

test('版本号非法时拒绝（版本是升级判定的输入，不能含糊）', () => {
  const work = tmpDir('ver');
  try {
    const inDir = fakeInput(work);
    // 注意：空串会被"缺必填参数"先拦下（见下一个用例），这里只测"填了但不合法"
    for (const bad of ['latest', '1.3', 'v1.3.0', '1.3.0.1', '  1.3.0  ']) {
      assert.throws(
        () => packPortable({ input: inDir, version: bad, os: 'windows', arch: 'amd64', out: path.join(work, 'release') }),
        /版本号格式不合法/,
        `版本 ${bad} 应被拒绝`,
      );
    }
    assert.equal(existsSync(path.join(work, 'release')), false, '失败时不应创建产物目录');
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

test('缺必填参数时报出参数名（而不是抛一个 undefined 相关的怪错）', () => {
  for (const miss of ['input', 'version', 'os', 'arch']) {
    const opts: any = { input: 'x', version: '1.0.0', os: 'windows', arch: 'amd64' };
    delete opts[miss];
    assert.throws(() => packPortable(opts), /缺少必填参数/);
  }
});

// ───────────────── ③ 缺更新器要告警但**不静默成功** ─────────────────

test('缺独立更新器时给出明确告警（而不是默默产出不可升级的包）', () => {
  const work = tmpDir('noupd');
  try {
    const inDir = fakeInput(work, false);
    const built = buildEntries({
      input: inDir, version: '1.3.0', os: 'windows', arch: 'amd64',
    });
    assert.equal(built.updaterBundled, false);
    assert.equal(built.warnings.length, 1, '应恰好一条告警');
    assert.match(built.warnings[0], /未找到独立更新器/);
    assert.match(built.warnings[0], /TestSecScanUpdater/, '告警里要带上要编译的目标名');
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

// ───────────────── ④ 离线固定名副本 ─────────────────

test('--drop-name 产出固定名 zip + 伴随文件（U 盘离线升级路径）', () => {
  const work = tmpDir('drop');
  try {
    const inDir = fakeInput(work);
    const outDir = path.join(work, 'release');
    const r = packPortable({
      input: inDir, version: '1.3.0', os: 'windows', arch: 'amd64', out: outDir, dropName: true,
    });

    // 固定名与客户端常量一致（客户端按这个名字找包）
    const dropZip = path.join(outDir, PORTABLE_PACKAGE_NAME);
    assert.equal(r.dropZipPath, dropZip);
    assert.ok(existsSync(dropZip), `应产出固定名 ${PORTABLE_PACKAGE_NAME}`);
    assert.ok(existsSync(path.join(outDir, DROP_SHA_NAME)), '应产出固定名 sha256 文件');

    // 两份 zip 必须来自同一次打包（内容与校验值都一致）
    assert.equal(readFileSync(dropZip).length, readFileSync(r.zipPath).length);
    assert.equal(
      parseSha256File(readFileSync(path.join(outDir, DROP_SHA_NAME), 'utf-8')),
      parseSha256File(readFileSync(r.shaPath, 'utf-8')),
      '两份校验值必须一致',
    );
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

// ───────────────── ⑤ 条目清单本身的安全与规范 ─────────────────

test('zip 条目都是安全的 / 分隔相对路径（解压器的穿越防护不会误伤、也不会放过）', async () => {
  const work = tmpDir('safe');
  try {
    const inDir = fakeInput(work);
    const r = packPortable({
      input: inDir, version: '1.3.0', os: 'windows', arch: 'amd64', out: path.join(work, 'release'),
    });

    const dest = path.join(work, 'extracted');
    await extractZipFileToDir(r.zipPath, dest);
    const rels = relFilesOf(dest);
    assert.ok(rels.length >= 5, `应解出至少 5 个文件，实际 ${rels.length}`);
    for (const f of rels) {
      assert.ok(safeRelPath(f) !== null, `产物条目路径应安全：${f}`);
      assert.ok(!f.startsWith('/'), `条目应为相对路径：${f}`);
      assert.ok(!f.includes('\\'), `条目应统一用 / 分隔（跨平台解压器按此拆分）：${f}`);
    }
    // 关键条目必须在
    assert.ok(rels.includes(INSTALL_INFO_REL), '缺少安装形态标记');
    assert.ok(rels.includes(UPDATER_NAME), '缺少独立更新器');
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

// ============================================================================
// Linux 免安装包：启动器 + 桌面快捷方式必须随包且带可执行位（2026-10-13 用户需求）
// ============================================================================
//
// 用户报障口径：Linux 包原先只有 testsecscan.sh；要再带一个 .desktop（双击即启动的快捷方式），
// 并且**必须带执行权限**（GNOME 对没有 +x 的 .desktop 直接拒绝启动 = 用户眼里"点了没反应"）。
// 这里同时钉住"包里有它"与"权限位是 0755"，并断言不会出现"缺少启动器/桌面项"的告警。
function makeFakeLinuxUnpacked(root: string): void {
  writeFileSync(path.join(root, 'testsecscan'), Buffer.from('ELF-fake'));
  writeFileSync(path.join(root, 'testsecscan.sh'), '#!/bin/sh\nexec ./testsecscan\n');
  writeFileSync(path.join(root, 'testsecscan.desktop'), '[Desktop Entry]\nType=Application\n');
  writeFileSync(path.join(root, 'testsecscan.png'), Buffer.from('png-fake'));
  writeFileSync(path.join(root, 'TestSecScanUpdater'), Buffer.from('ELF-updater'));
  writeFileSync(path.join(root, 'chrome-sandbox'), Buffer.from('ELF-sandbox'));
  mkdirSync(path.join(root, 'resources'), { recursive: true });
  writeFileSync(path.join(root, 'resources', 'app.asar'), Buffer.from('asar-payload'));
  mkdirSync(path.join(root, 'GuiConfig', 'language'), { recursive: true });
  writeFileSync(path.join(root, 'GuiConfig', 'language', 'cn.json'), '{"a":"b"}');
  for (const [dir, bin] of [['Controller', 'TestSecController'], ['ScanNode', 'TestSecScanClient'], ['AiAgent', 'TestSecScanAiAgent']] as const) {
    mkdirSync(path.join(root, dir), { recursive: true });
    writeFileSync(path.join(root, dir, bin), Buffer.from('ELF-' + bin));
  }
}

test('Linux 免安装包：启动器与桌面快捷方式随包、权限位 0755、无"缺少"告警', async () => {
  const work = mkdtempSync(path.join(tmpdir(), 'tss-linuxpack-'));
  const inDir = path.join(work, 'linux-unpacked');
  mkdirSync(inDir, { recursive: true });
  makeFakeLinuxUnpacked(inDir);

  const out = path.join(work, 'out');
  const res = packPortable({ input: inDir, version: '1.4.0', os: 'linux', arch: 'amd64', out });
  try {
    assert.deepEqual(
      res.warnings.filter((w) => w.includes('启动器') || w.includes('桌面快捷方式')), [],
      'Linux 包不该报"缺启动器/桌面项"',
    );

    // ① 条目与权限位（直接看打包条目表：Windows 构建机上 fs.statSync 恒 0666，必须按名字硬判）
    const built = buildEntries({ input: inDir, version: '1.4.0', os: 'linux', arch: 'amd64' });
    const byName = new Map(built.entries.map((e: any) => [e.name, e.mode]));
    for (const rel of ['testsecscan.sh', 'testsecscan.desktop']) {
      assert.ok(byName.has(rel), `zip 必须包含 ${rel}`);
      assert.equal(byName.get(rel) & 0o111, 0o111, `${rel} 必须带可执行位（否则用户双击/执行都失败）`);
    }
    assert.equal(byName.get('testsecscan') & 0o111, 0o111, 'GUI 主程序必须可执行')
    assert.equal(byName.get('TestSecScanUpdater') & 0o111, 0o111, 'Linux 更新器必须可执行（否则启动不了）')
    assert.equal(byName.get('chrome-sandbox'), 0o4755, 'chrome-sandbox 必须带 setuid 位')
    for (const rel of ['Controller/TestSecController', 'ScanNode/TestSecScanClient', 'AiAgent/TestSecScanAiAgent']) {
      assert.equal(byName.get(rel) & 0o111, 0o111, `${rel} 必须可执行（GUI 拉三端前也要能用）`)
    }

    // ② zip 里确实有这两个文件（用客户端自己的解压器确认，顺带验证路径安全）
    const unzipTo = path.join(work, 'unzipped');
    mkdirSync(unzipTo, { recursive: true });
    await extractZipFileToDir(res.zipPath, unzipTo);
    for (const rel of ['testsecscan.sh', 'testsecscan.desktop']) {
      assert.ok(existsSync(path.join(unzipTo, rel)), `解压后应存在 ${rel}`);
    }
    // 2026-11-05 回归：Linux 的 install.json 必须写实际更新器名（无 .exe 后缀），
    // 否则 installForm 判定去根目录找 TestSecScanUpdater.exe → 永远「缺少更新器」。
    const linInfo = JSON.parse(readFileSync(path.join(unzipTo, INSTALL_INFO_REL), 'utf-8'));
    assert.equal(linInfo.updater, 'TestSecScanUpdater', 'Linux install.json 的更新器名不能带 .exe');
    assert.ok(existsSync(path.join(unzipTo, 'TestSecScanUpdater')), 'Linux zip 根应有更新器');
  } finally {
    rmSync(work, { recursive: true, force: true, maxRetries: 3 });
  }
});
