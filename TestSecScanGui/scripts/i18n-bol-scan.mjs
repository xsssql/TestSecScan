#!/usr/bin/env node
/**
 * 一次性排查：**行首文本节点** —— 行以中文开头、同行紧随一个标签的文案（如 `任务报告<span v-if=…>`）。
 *
 * 为何单列：`>文本<`（2.1）要求同行有前导 `>`、行尾（2.18）要求文案结束整行、单独成行（2.17）要求该行
 * 只有文案 —— 三者都覆盖不到"行首文案 + 同行内联标签"这一形态（2026-09-18 用户实测：AI 面板的
 * 「任务报告」页签名一直没被翻译）。
 *
 * 用法：node scripts/i18n-bol-scan.mjs
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { CN } from './lib/i18n-extract.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const SKIP = [path.join(GUI_ROOT, 'src', 'components1')];
const walk = (d, out = []) => {
  if (SKIP.some((x) => d === x || d.startsWith(x + path.sep))) return out;
  for (const n of fs.readdirSync(d)) {
    const f = path.join(d, n);
    if (fs.statSync(f).isDirectory()) walk(f, out);
    else if (n.endsWith('.vue') && !n.includes('.bak')) out.push(f);
  }
  return out;
};

const rows = [];
for (const full of walk(path.join(GUI_ROOT, 'src'))) {
  const src = fs.readFileSync(full, 'utf8');
  const s = src.indexOf('<template>');
  const e = src.lastIndexOf('</template>');
  if (s < 0 || e < s) continue;
  // 逐行跟踪 HTML 注释状态：注释里的中文是说明文字，不是界面文案（早期漏判会误报）
  let inComment = false;
  src.slice(s, e).split(/\r?\n/).forEach((line, i) => {
    if (inComment) { if (line.includes('-->')) inComment = false; return; }
    if (line.includes('<!--')) { if (!line.includes('-->')) inComment = true; return; }
    const m = line.match(/^(\s*)([^<>{}\n]{1,200})</);
    if (!m) return;
    const v = m[2].trim();
    if (v && CN.test(v)) {
      rows.push({ file: path.relative(GUI_ROOT, full).split(String.fromCharCode(92)).join('/'), text: v });
    }
  });
}

const byFile = new Map();
for (const r of rows) byFile.set(r.file, (byFile.get(r.file) || 0) + 1);
console.log(`══ 行首文本节点（当前规则漏掉的形态）：${rows.length} 处 / ${byFile.size} 个文件 ══\n`);
for (const [f, n] of [...byFile.entries()].sort((a, b) => b[1] - a[1])) console.log(`${String(n).padStart(4)}  ${f}`);
console.log('\n──── 明细 ────');
rows.forEach((r) => console.log(`${r.file}  ${JSON.stringify(r.text.slice(0, 40))}`));
