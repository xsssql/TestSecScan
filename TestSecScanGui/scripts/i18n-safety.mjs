#!/usr/bin/env node
/**
 * scripts/i18n-safety.mjs —— 入公共词表前的**数据值体检**（2026-09-17）
 *
 * 目的：把"看起来是文案、其实是数据"的词条挡在公共词表外。判据来自三次真实事故
 * （见 CLAUDE.md 3.159.3）：
 *
 *   1. **被 `===` 比较** → 它是判定依据。若**同时**存在产生该值的 `return '…'`，
 *      就是"文案与判定耦合"（译者把它翻掉 → 英文环境判定失真）。**禁止入表**。
 *   2. **被 `return` 直接返回、又被展示** → 展示用，可入表（但要确认比较侧没被翻译）。
 *   3. **出现在数组/对象的值位置**（`'X'` 作为 `['X','Y']` 成员）→ 可能是值域，需人工判断。
 *
 * 用法：
 *   node scripts/i18n-safety.mjs            # 体检公共词表里的全部词条
 *   node scripts/i18n-safety.mjs --terms a b c   # 只体检指定词条
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');

const SKIP_DIRS = [path.join(GUI_ROOT, 'src', 'components1')];
const walk = (dir, out = []) => {
  if (SKIP_DIRS.some((d) => dir === d || dir.startsWith(d + path.sep))) return out;
  for (const n of fs.readdirSync(dir)) {
    const f = path.join(dir, n);
    if (fs.statSync(f).isDirectory()) walk(f, out);
    else if (/\.(vue|ts)$/.test(n) && !n.includes('.bak') && !n.endsWith('.d.ts')) out.push(f);
  }
  return out;
};
const sources = walk(path.join(GUI_ROOT, 'src'))
  .map((f) => [path.relative(GUI_ROOT, f).replace(/\\/g, '/'), fs.readFileSync(f, 'utf8')]);

const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const SQ = String.fromCharCode(39);

const args = process.argv.slice(2);
const iTerms = args.indexOf('--terms');
const iFile = args.indexOf('--file');
let terms;
if (iFile >= 0) {
  // 每行一个词条（词条本身可能含空格，故不能走命令行参数）
  terms = fs.readFileSync(args[iFile + 1], 'utf8').split(/\r?\n/).map((s) => s.trim()).filter(Boolean);
} else if (iTerms >= 0) {
  terms = args.slice(iTerms + 1).filter((a) => !a.startsWith('--'));
} else {
  const d = JSON.parse(fs.readFileSync(path.join(GUI_ROOT, 'scripts/i18n-dict.common.json'), 'utf8'))._common || {};
  terms = Object.keys(d).filter((k) => !k.startsWith('_'));
}

const banned = [];
const warn = [];
for (const t of terms) {
  if (t.includes('${')) continue;                 // 动态串本来就不进词表
  const re = new RegExp(esc(t), 'g');
  let cmp = 0, ret = 0, arrVal = 0;
  const cmpFiles = new Set(), retFiles = new Set();
  for (const [rel, s] of sources) {
    const n = (s.match(re) || []).length;
    if (!n) continue;
    // `=== 'X'` / `!== 'X'` / `.includes('X')` → 判定依据
    // 注意 `=== 'x'` 里 `===` 与引号之间**有空格** —— 早期写成 `[=!]='x'` 会漏掉全部
    // `=== '…'` 判定（真实漏检过 TriggerType 一类协议值），这里放宽空白。
    if (new RegExp('[=!]==?\s*' + SQ + esc(t) + SQ).test(s)) { cmp += 1; cmpFiles.add(rel); }
    // `return 'X'` → 该值由代码产生（可能是给比较用的状态码）
    if (new RegExp('return\\s+' + SQ + esc(t) + SQ).test(s)) { ret += 1; retFiles.add(rel); }
    // 数组/对象值位置：`['X'` / `, 'X'` / `'X',` 且不在属性名位置
    if (new RegExp('[\\[,]\\s*' + SQ + esc(t) + SQ).test(s)) arrVal += 1;
  }
  if (cmp && ret) banned.push({ t, cmp, ret, files: [...cmpFiles, ...retFiles].slice(0, 3) });
  // 数组值位置**一律提示复核**：`keywords: ['rce', '命令执行', …]` 这类是**匹配规则**，
  // 不是界面文案 —— 翻掉会让图标/分类匹配在中文漏洞名上全部失效（vulnIcon.ts 真实踩到）。
  // 早期把阈值设成 >=3 才提示，正好漏掉了这种"每个数组只有一个中文词"的形态。
  else if (cmp || arrVal >= 1) warn.push({ t, cmp, ret, arrVal });
}

console.log(`体检词条: ${terms.length}`);
if (banned.length) {
  console.log(`\n✖ **禁止入公共词表**（既是判定依据又由代码产生 → 翻译后判定必失真）: ${banned.length}`);
  for (const b of banned) console.log(`   ${b.t}   (比较 ${b.cmp} 处 / return ${b.ret} 处)  ${b.files.join(', ')}`);
}
if (warn.length) {
  console.log(`\n! 需人工确认（被比较，或大量出现在数组值位置）: ${warn.length}`);
  for (const w of warn) console.log(`   ${w.t}   (比较 ${w.cmp} / 数组值 ${w.arrVal})`);
}
if (!banned.length && !warn.length) console.log('✓ 未发现数据值嫌疑');
