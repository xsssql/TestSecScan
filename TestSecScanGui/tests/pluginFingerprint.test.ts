/**
 * 插件目录内容指纹护栏（2026-09-28）
 *
 * 为什么必须有黄金值：GUI 侧 pluginFingerprint.ts、控制器 dispatch/PluginHashSync.go、
 * 扫描节点 scanFun/PluginHash.go 三处是**逐字镜像**的同一算法，跨语言对账靠"两侧算出同一个
 * 指纹"成立。任何一侧改了排序/分隔符/排除项/截断长度，黄金值或两侧一致性立刻破坏。
 * 黄金值 94ecc0f097a1a847abb4b42a9091ccae 与 Go 侧 TestPluginDirHashGolden 完全相同（2026-11-12 起排除 sig.json）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  pluginDirFingerprint,
  scanPluginFingerprints,
} from '../electron/eleMain/plugin/pluginFingerprint.ts';

/** 与 Go 侧 writePluginHashFixture 逐字同构的夹具 */
const FIXTURE: Record<string, string> = {
  'build/scan.wasm': 'wasm-payload-v1',
  'build/index.html': '<html>v1</html>',
  'plugin.config.json': '{"Enabled":"true"}', // 排除项（独立下发通道）
  'data/state.json': '{"a":1}',               // 排除项（运行时状态目录）
  'sig.json': 'sig-bytes',                    // 排除项（签名元数据，2026-11-12 重签名不算内容变化）
  'tools/demo/tool.txt': 'TOOL',
  'tools/demo/sub/x.md': 'X-MD',
};

function writeFixture(files: Record<string, string> = FIXTURE): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-pfx-'));
  for (const [rel, content] of Object.entries(files)) {
    const p = path.join(root, ...rel.split('/'));
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, content);
  }
  return root;
}

test('指纹黄金值与 Go 侧一致（算法/排序/分隔符/排除项/截断长度）', () => {
  const got = pluginDirFingerprint(writeFixture());
  assert.equal(got, '94ecc0f097a1a847abb4b42a9091ccae', '黄金值不匹配：改算法必须三侧同改并同步黄金值');
  assert.equal(got.length, 32, '指纹应为 32 位 hex');
});

test('排除项：plugin.json / plugin.config.json / data/ 不参与指纹', () => {
  const base = pluginDirFingerprint(writeFixture());
  const root = writeFixture();
  // 安装器生成的 manifest 与插件自身配置：控制器侧 build/ 里没有对应文件，必须排除
  fs.writeFileSync(path.join(root, 'plugin.json'), '{"id":"x","permissions":["a.*"]}');
  fs.writeFileSync(path.join(root, 'plugin.config.json'), '{"Enabled":"false"}');
  fs.mkdirSync(path.join(root, 'data', 'toollogs'), { recursive: true });
  fs.writeFileSync(path.join(root, 'data', 'toollogs', 'nuclei.log'), 'runtime-log');
  assert.equal(pluginDirFingerprint(root), base, '运行时文件与 manifest 不应影响指纹');
});

test('敏感性：内容变化 / 改名 / 增删文件都必须改变指纹', () => {
  const base = pluginDirFingerprint(writeFixture());
  const diff = (name: string, mutate: (root: string) => void) => {
    const root = writeFixture();
    mutate(root);
    assert.notEqual(pluginDirFingerprint(root), base, `${name}：指纹应当变化`);
  };
  diff('内容变化', (r) => fs.writeFileSync(path.join(r, 'build', 'scan.wasm'), 'wasm-payload-v2'));
  diff('文件改名', (r) =>
    fs.renameSync(path.join(r, 'tools', 'demo', 'tool.txt'), path.join(r, 'tools', 'demo', 'tool2.txt')));
  diff('新增文件', (r) => fs.writeFileSync(path.join(r, 'tools', 'demo', 'new.txt'), 'new'));
  diff('删除文件', (r) => fs.rmSync(path.join(r, 'tools/demo/sub/x.md')));
});

test('同一组文件不同创建顺序指纹一致（排序的初衷）', () => {
  const names = Object.keys(FIXTURE);
  const reversed: Record<string, string> = {};
  for (const n of [...names].reverse()) reversed[n] = FIXTURE[n];
  assert.equal(pluginDirFingerprint(writeFixture(reversed)), pluginDirFingerprint(writeFixture()));
});

test('空目录/不存在目录返回空串，且不算插件', () => {
  const empty = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-pfx-empty-'));
  assert.equal(pluginDirFingerprint(empty), '');
  assert.equal(pluginDirFingerprint(path.join(empty, 'not-exist')), '');
  // 只有被排除文件（plugin.config.json）的目录同样视为无内容
  const cfgOnly = writeFixture({ 'plugin.config.json': '{}' });
  assert.equal(pluginDirFingerprint(cfgOnly), '');
});

test('scanPluginFingerprints：一级子目录为插件，点开头目录与空目录跳过', () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-plugins-'));
  const mk = (uuid: string, files: Record<string, string>) => {
    for (const [rel, content] of Object.entries(files)) {
      const p = path.join(root, uuid, ...rel.split('/'));
      fs.mkdirSync(path.dirname(p), { recursive: true });
      fs.writeFileSync(p, content);
    }
  };
  mk('plugin-a', { 'index.html': '<html>a</html>' });
  mk('plugin-b', { 'index.html': '<html>b</html>' });
  mk('.reconcile-trash', { 'plugin-x/index.html': '<html>x</html>' }); // 宿主回收站，不是插件
  mk('empty-dir', { 'plugin.config.json': '{}' });                    // 无有效文件 = 不是插件

  const map = scanPluginFingerprints(root);
  assert.deepEqual(Object.keys(map).sort(), ['plugin-a', 'plugin-b']);
  assert.equal(map['plugin-a'], pluginDirFingerprint(path.join(root, 'plugin-a')));
  assert.notEqual(map['plugin-a'], map['plugin-b']);
});

test('目录不存在时扫描返回空表（不抛异常）', () => {
  assert.deepEqual(scanPluginFingerprints(path.join(os.tmpdir(), 'tss-not-exist-xyz')), {});
});


test('重签名不改指纹（sig.json 排除，2026-11-12）', () => {
  const base = pluginDirFingerprint(writeFixture());
  const same = (name: string, mutate: (root: string) => void) => {
    const root = writeFixture();
    mutate(root);
    assert.equal(pluginDirFingerprint(root), base, `${name}：重签名不应影响指纹`);
  };
  same('改 sig.json 内容（重签名）', (r) => fs.writeFileSync(path.join(r, 'sig.json'), 'sig-bytes-v2'));
  same('删除 sig.json', (r) => fs.rmSync(path.join(r, 'sig.json')));
  same('新增嵌套 sig.json（Controller/scan 目标布局）', (r) => {
    fs.mkdirSync(path.join(r, 'Plugin', 'scan', 'demo'), { recursive: true });
    fs.writeFileSync(path.join(r, 'Plugin', 'scan', 'demo', 'sig.json'), 'sig-bytes');
  });
});
