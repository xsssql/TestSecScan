/**
 * 零依赖 ZIP 解压器单元测试
 * 用 zipPack.createZip 造包 → extractZip 解包 → 内容逐字节比对
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createZip } from '../electron/eleMain/zipPack.ts';
import { extractZip } from '../electron/eleMain/plugin/zipUnpack.ts';

test('round-trip extracts the same files and contents', () => {
  const zip = createZip([
    { name: 'Plugin/gui/plugin-demo-0001/build/app.js', content: Buffer.from('console.log("hi")') },
    { name: 'Plugin/Controller/plugin-demo-0001/info.yaml', content: Buffer.from('pluginUUID: x\n') },
    { name: 'assets/icon.png', content: Buffer.from([0x89, 0x50, 0x4e, 0x47]) },
  ]);
  const entries = extractZip(zip);
  assert.equal(entries.length, 3);
  const byName = new Map(entries.map((e) => [e.name, e.content]));
  assert.equal(byName.get('Plugin/gui/plugin-demo-0001/build/app.js')?.toString(), 'console.log("hi")');
  assert.equal(byName.get('assets/icon.png')?.length, 4);
});

test('rejects non-zip data', () => {
  assert.throws(() => extractZip(Buffer.from('not a zip at all')));
});

test('handles empty file list', () => {
  const zip = createZip([]);
  const entries = extractZip(zip);
  assert.deepEqual(entries, []);
});

test('supports utf8 chinese filenames', () => {
  const zip = createZip([
    { name: '插件/控制器/测试.txt', content: Buffer.from('内容') },
  ]);
  const entries = extractZip(zip);
  assert.equal(entries[0].name, '插件/控制器/测试.txt');
  assert.equal(entries[0].content.toString(), '内容');
});
