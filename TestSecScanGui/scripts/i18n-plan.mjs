#!/usr/bin/env node
/**
 * scripts/i18n-plan.mjs —— 剩余迁移「排期」视图（2026-09-17）
 *
 * 目的：把剩余待迁移文案**按词条聚合**，回答"先迁哪个词最省事"。
 * 与 `i18n-report.mjs`（按文件看进度）互补：那个回答"还差多少"，这个回答"怎么排最省"。
 *
 * 用法：
 *   node scripts/i18n-plan.mjs             # 高频词（出现在 ≥2 个文件）—— 这些放公共词表，一处覆盖多处
 *   node scripts/i18n-plan.mjs --files     # 按文件列全部待迁移词条（供逐文件编词表）
 *   node scripts/i18n-plan.mjs --file <path>  # 只列某文件的词条（同 --extract，但复用共享规则）
 *
 * 提取规则见 scripts/lib/i18n-extract.mjs（与替换工具同源）。
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { extractFile, CN } from './lib/i18n-extract.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');

const args = process.argv.slice(2);
const BY_FILE = args.includes('--files');
const onlyIdx = args.indexOf('--file');
const ONLY = onlyIdx >= 0 ? args[onlyIdx + 1] : '';

const SKIP_DIRS = [path.join(GUI_ROOT, 'src', 'components1')];
const collect = (dir, out = []) => {
  if (SKIP_DIRS.some((d) => dir === d || dir.startsWith(d + path.sep))) return out;
  for (const name of fs.readdirSync(dir)) {
    const full = path.join(dir, name);
    if (fs.statSync(full).isDirectory()) collect(full, out);
    else if (/\.(vue|ts)$/.test(name) && !name.includes('.bak') && !name.endsWith('.d.ts')) out.push(full);
  }
  return out;
};

const files = ONLY ? [path.join(GUI_ROOT, ONLY)] : collect(path.join(GUI_ROOT, 'src'));

/** 词条 → { 文件数, 词条×文件出现次数(含同文件重复), 类型 } */
const term = new Map();
const perFile = new Map();
const bumpTerm = (v, rel, kind, n = 1) => {
  if (!term.has(v)) term.set(v, { files: new Set(), kinds: new Set(), raw: 0 });
  const e = term.get(v);
  e.files.add(rel);
  e.kinds.add(kind);
  e.raw += n;
};
for (const full of files) {
  const rel = path.relative(GUI_ROOT, full).replace(/\\/g, '/');
  const { text, attr, lit } = extractFile(full);
  const rows = [];
  for (const [kind, m] of [['文本', text], ['属性', attr], ['字面量', lit]]) {
    for (const [v, n] of m) {
      rows.push({ v, kind });
      bumpTerm(v, rel, kind, n);
    }
  }
  rows.sort((a, b) => a.kind.localeCompare(b.kind) || a.v.localeCompare(b.v));
  if (rows.length) perFile.set(rel, rows);
}

if (ONLY) {
  const rel = path.relative(GUI_ROOT, files[0]).replace(/\\/g, '/');
  const rows = perFile.get(rel) || [];
  console.log(`文件 ${rel}：待迁移 ${rows.length} 条`);
  const byKind = { 文本: [], 属性: [], 字面量: [] };
  for (const r of rows) byKind[r.kind].push(r.v);
  for (const [k, list] of Object.entries(byKind)) {
    if (!list.length) continue;
    console.log(`\n──── ${k}（${list.length}）────`);
    list.forEach((v) => console.log(v));
  }
  process.exit(0);
}

if (BY_FILE) {
  console.log(`══ 按文件列词条（${perFile.size} 个文件）══`);
  const sorted = [...perFile.entries()].sort((a, b) => b[1].length - a[1].length);
  for (const [rel, rows] of sorted) {
    console.log(`\n##### ${rel}（${rows.length}）`);
    for (const r of rows) console.log(`${r.kind === '文本' ? 'T' : r.kind === '属性' ? 'A' : 'S'}  ${r.v}`);
  }
  process.exit(0);
}

// 默认：高频词（≥2 文件）—— 优先放公共词表
// 关键区分：**已在公共词表里的**（跑一遍 `--apply` 就会自动替换，零翻译成本）vs **需要人工译的**。
const common = (() => {
  try {
    const p = path.join(GUI_ROOT, 'scripts', 'i18n-dict.common.json');
    const raw = JSON.parse(fs.readFileSync(p, 'utf8'))._common || {};
    return Object.fromEntries(Object.entries(raw).filter(([k]) => !k.startsWith('_')));
  } catch { return {}; }
})();

const multi = [...term.entries()]
  .filter(([, m]) => m.files.size >= 2)
  .sort((a, b) => b[1].files.size - a[1].files.size || a[0].localeCompare(b[0]));

const covered = multi.filter(([v]) => common[v]);
const needWork = multi.filter(([v]) => !common[v]);

const totalTerms = term.size;
const totalOccur = [...term.values()].reduce((a, m) => a + m.raw, 0);
const coveredAll = [...term.entries()].filter(([v]) => common[v]).reduce((a, [, m]) => a + m.raw, 0);
console.log('══ 剩余迁移：词条维度 ══');
console.log(`待迁移词条（去重）: ${totalTerms}    出现次数（含同文件重复）: ${totalOccur}`);
console.log(`  公共词表已覆盖: ${coveredAll} 次（跑 --apply 即自动替换，零翻译成本）`);
console.log(`  需人工译: ${totalOccur - coveredAll} 次 / 词条 ${totalTerms - [...term.keys()].filter((v) => common[v]).length}`);
console.log(`\n出现在 ≥2 个文件的词条: ${multi.length}（公共词表已覆盖 ${covered.length} / 待译 ${needWork.length}）`);

const TOP = (() => { const i = args.indexOf('--top'); return i >= 0 ? Number(args[i + 1]) : 0; })();
if (TOP) {
  // 按**出现次数**排序的待译词条（翻译收益最高的在前）—— 批量编词表就看这份
  const ranked = [...term.entries()]
    .filter(([v]) => !common[v])
    .sort((a, b) => b[1].raw - a[1].raw || b[1].files.size - a[1].files.size || a[0].localeCompare(b[0]))
    .slice(0, TOP);
  console.log(`\n──── 待译词条 Top ${TOP}（按出现次数）────`);
  console.log('次数 文件  类型        词条');
  for (const [v, m] of ranked) {
    console.log(`${String(m.raw).padStart(4)} ${String(m.files.size).padStart(5)}  ${[...m.kinds].join('/').padEnd(10)} ${v}`);
  }
  process.exit(0);
}

console.log('\n──── A. 已覆盖但尚未替换（免费）────');
for (const [v, m] of covered) console.log(`${String(m.files.size).padStart(6)}  ${v}`);

console.log('\n──── B. 高频且需人工译（优先入公共词表）────');
for (const [v, m] of needWork) console.log(`${String(m.files.size).padStart(6)}  [${[...m.kinds].join('/')}]  ${v}`);
