// 一次性工具：按 langPack.ts 的指纹算法刷新 cn/en 包的 _packVersion（新增/改键后运行）
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { packFingerprint, PACK_VERSION_KEY } from '../electron/eleMain/langPack.ts';

const LANG_DIR = join(process.cwd(), 'GuiConfig', 'language');
for (const f of ['cn.json', 'en.json']) {
  const p = join(LANG_DIR, f);
  const pack = JSON.parse(readFileSync(p, 'utf8'));
  pack[PACK_VERSION_KEY] = packFingerprint(pack);
  writeFileSync(p, JSON.stringify(pack, null, 2) + '\n');
  console.log(f, pack[PACK_VERSION_KEY]);
}
