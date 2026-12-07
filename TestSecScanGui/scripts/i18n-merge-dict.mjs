#!/usr/bin/env node
/**
 * scripts/i18n-merge-dict.mjs —— 把一个词表片段并入 `i18n-dict.common.json`（2026-09-17）
 *
 * 用途：多条词表分文件维护（如 `i18n-dict.common-additions.json`），最后合并成一份
 * 公共词表 —— 避免直接手改 30KB+ 的公共词表（易错且容易与并发会话冲突）。
 *
 * 规则：**已存在的词条绝不覆盖**（后并入的只补空缺）；`_` 开头的说明字段原样保留。
 * 用法：node scripts/i18n-merge-dict.mjs scripts/i18n-dict.common-additions.json
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const src = process.argv[2];
if (!src) {
  console.error('用法: node scripts/i18n-merge-dict.mjs <片段.json>');
  process.exit(1);
}

const target = path.join(GUI_ROOT, 'scripts', 'i18n-dict.common.json');
const base = JSON.parse(fs.readFileSync(target, 'utf8'));
const add = JSON.parse(fs.readFileSync(path.join(GUI_ROOT, src), 'utf8'));

base._common = base._common || {};
let added = 0, kept = 0;
const conflict = [];
for (const [k, v] of Object.entries(add)) {
  if (k.startsWith('_')) continue;
  if (!v || typeof v !== 'object' || !v.key) { console.error('词表缺 key:', k); process.exit(1); }
  if (base._common[k]) {
    // 同词不同键 → 记下来人工确认（键集漂移是重复翻译的源头）
    if (base._common[k].key !== v.key) conflict.push(`${k}: 已有 ${base._common[k].key} / 新 ${v.key}`);
    kept++;
    continue;
  }
  base._common[k] = v;
  added++;
}
// 片段里的说明字段也带上（便于后人查为什么某些词不进表）
for (const [k, v] of Object.entries(add)) {
  if (k.startsWith('_') && !base[k]) base[k] = v;
}

fs.writeFileSync(target, JSON.stringify(base, null, 2) + '\n', 'utf8');
const total = Object.keys(base._common).filter((k) => !k.startsWith('_')).length;
console.log(`并入 ${src}: 新增 ${added}，已存在跳过 ${kept}；公共词表现有 ${total} 条`);
if (conflict.length) {
  console.log('\n! 同词不同键（请人工选定其一，避免重复键）:');
  conflict.forEach((c) => console.log('   ' + c));
}
