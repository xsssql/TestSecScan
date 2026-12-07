#!/usr/bin/env node
/**
 * scripts/i18n-promote.mjs —— 把「已译过但只写在文件词表里」的词条提升到公共词表
 *
 * 由来（2026-09-17）：批量迁移按文件编词表的做法，会让**同一个中文词在多个文件词表里
 * 各译一遍**（保存失败 / 提示 / 未知原因 …）——语言文件里出现多个 cn 值相同的键，
 * 且下次迁别的文件时又要重译一遍。本工具扫出"语言文件里已有对应键"的词条，
 * 生成可直接并入 `i18n-dict.common.json` 的片段（优先选 `common.*` 键）。
 *
 * 用法：node scripts/i18n-promote.mjs [--top N] [--write]
 *   不带 --write 只打印；带 --write 直接并进 scripts/i18n-dict.common.json（不覆盖已有项）。
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { extractFile } from './lib/i18n-extract.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const args = process.argv.slice(2);
const WRITE = args.includes('--write');
const TOP = (() => { const i = args.indexOf('--top'); return i >= 0 ? Number(args[i + 1]) : 400; })();

const cn = JSON.parse(fs.readFileSync(path.join(GUI_ROOT, 'GuiConfig/language/cn.json'), 'utf8'));
const en = JSON.parse(fs.readFileSync(path.join(GUI_ROOT, 'GuiConfig/language/en.json'), 'utf8'));
const flat = (o, p = '', out = {}) => {
  for (const [k, v] of Object.entries(o || {})) {
    const key = p ? `${p}.${k}` : k;
    if (v && typeof v === 'object' && !Array.isArray(v)) flat(v, key, out);
    else out[key] = v;
  }
  return out;
};
const cnFlat = flat(cn), enFlat = flat(en);
/** 中文值 → 键列表（common.* 优先，便于复用通用键） */
const byValue = new Map();
for (const [k, v] of Object.entries(cnFlat)) {
  if (typeof v !== 'string') continue;
  if (!byValue.has(v)) byValue.set(v, []);
  byValue.get(v).push(k);
}
for (const list of byValue.values()) {
  list.sort((a, b) => (a.startsWith('common.') ? 0 : 1) - (b.startsWith('common.') ? 0 : 1) || a.length - b.length);
}

const SKIP_DIRS = [path.join(GUI_ROOT, 'src', 'components1')];
/**
 * **永不进公共词表的词条**：它们是**存库/比较用的数据值**，只是恰好也有同名语言键。
 * 提升进来会让后续所有批次在"非护栏位置"（如 `v-for` 遍历的硬编码类型数组）把它们翻掉。
 * 与 `i18n-dict.common.json` 的 `_excluded_type_values` 同一份理由；新增条目必须写明原因。
 */
const SKIP_TERMS = new Set([
  // 漏洞模板类型名（VulnList 的 VulnType 下拉：选中即写库，值域必须保持中文）
  'Web应用安全', '互联网边界扫描漏洞', '系统基础漏洞', '数据库专用漏洞', '信创扫描漏洞',
  '内网扫描漏洞', '主机扫描漏洞', '被动流量扫描漏洞', 'POC探测漏洞', '其他漏洞',
]);
const collect = (dir, out = []) => {
  if (SKIP_DIRS.some((d) => dir === d || dir.startsWith(d + path.sep))) return out;
  for (const n of fs.readdirSync(dir)) {
    const f = path.join(dir, n);
    if (fs.statSync(f).isDirectory()) collect(f, out);
    else if (/\.(vue|ts)$/.test(n) && !n.includes('.bak') && !n.endsWith('.d.ts')) out.push(f);
  }
  return out;
};

const commonDict = JSON.parse(fs.readFileSync(path.join(GUI_ROOT, 'scripts/i18n-dict.common.json'), 'utf8'));
const commonEntries = commonDict._common || {};

const stat = new Map();
for (const full of collect(path.join(GUI_ROOT, 'src'))) {
  const { text, attr, lit } = extractFile(full);
  for (const m of [text, attr, lit]) {
    for (const [v, n] of m) stat.set(v, (stat.get(v) || 0) + n);
  }
}

const promote = [];
for (const [v, raw] of [...stat.entries()].sort((a, b) => b[1] - a[1])) {
  if (commonEntries[v]) continue;               // 已在公共词表
  if (SKIP_TERMS.has(v)) continue;              // 数据值（见 SKIP_TERMS 注释）
  const keys = byValue.get(v);
  if (!keys || !keys.length) continue;          // 语言文件里没有对应键 → 需新译，跳过
  const key = keys[0];
  if (key === undefined) continue;
  promote.push({ zh: v, key, en: enFlat[key], raw });
}

console.log(`可提升到公共词表的词条: ${promote.length}（合计出现 ${promote.reduce((a, x) => a + x.raw, 0)} 次）\n`);
console.log('次数  键                                  词条');
for (const p of promote.slice(0, TOP)) {
  console.log(`${String(p.raw).padStart(4)}  ${p.key.padEnd(34)} ${p.zh}`);
}

if (WRITE) {
  let added = 0;
  for (const p of promote) {
    if (commonEntries[p.zh]) continue;
    commonEntries[p.zh] = p.en ? { key: p.key, en: p.en } : { key: p.key };
    added++;
  }
  fs.writeFileSync(path.join(GUI_ROOT, 'scripts/i18n-dict.common.json'),
    JSON.stringify(commonDict, null, 2) + '\n', 'utf8');
  console.log(`\n已并入公共词表: +${added} 条`);
}
