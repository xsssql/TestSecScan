#!/usr/bin/env node
/**
 * 排查：把 `t()` 的结果存进**非响应式**的顶格常量（setup 求值一次）→ 运行期切语言不重译。
 *
 * 由来（2026-09-17 用户实测）：目录扫描面板切英文后 `保留200 / 保留403 / 目录[r] / 其他[0]` 仍是中文，
 * 而语言文件里这些键的英文值都是对的。根因：
 *   const statusCodeLabels = { '200': t('PathScan.Preset.Keep200'), … }   // ← setup 时求值一次
 * 之后切语言，这些值**固定在旧语言**。同 3.154.4「模块级常量数组别存译文」的形态。
 *
 * 判定的关键（两处都踩过）：
 *  1. 只看**顶格**声明 —— 缩进的多在函数体/回调里，每次调用都会重算，是响应式的、不算问题；
 *  2. 必须支持**跨行**字面量 —— `const M = {` 换行后每行才是 `'k': t('…')`，
 *     只扫声明行会把 PathScan 这种真实案例漏掉（正是用户报的那一处）。
 * 函数（`const f = () => ({…})`）不算问题：每次调用重算。
 *
 * 用法：node scripts/i18n-static-t-scan.mjs
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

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
  const m = src.match(/<script setup[^>]*>([\s\S]*?)<\/script>/);
  if (!m) continue;
  const body = m[1];
  const bodyStart = src.slice(0, src.indexOf(body)).split(/\r?\n/).length;
  const lines = body.split(/\r?\n/);

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (/^[ \t]/.test(line)) continue;                       // 只看顶格
    const t = line.trim();
    if (t.startsWith('//') || t.startsWith('*') || t.startsWith('/*')) continue;
    // 顶格 `const NAME = {` / `= [`（对象/数组字面量）且不是响应式包装
    // 注意 `[^=]*?` 是错的：带类型标注的写法形如 `const M: Record<…> = {`，中间**有** `=`，
    // 那样整个声明都匹配不上（PathScan 的真实案例就是这样被漏掉的）。
    // 只认「赋值直接给到字面量」：`const M[: T] = {` / `= [` —— 结尾必须是 `=` + 花/方括号，
    // 这样 `const f = (x) => {`、`= async () => {`（函数，每次调用重算、没问题）自然排除。
    const m2 = t.match(/^(?:export\s+)?const\s+([A-Za-z_$][\w$]*)\s*[:=][\s\S]*?=\s*([{[])\s*$/);
    if (!m2) continue;
    if (/\b(computed|ref|reactive|shallowRef)\s*[<(]/.test(t)) continue;
    const name = m2[1];
    // 花括号/方括号配平，取出整个字面量
    let depth = 0;
    let span = '';
    for (let j = i; j < lines.length && j < i + 200; j++) {
      span += lines[j] + String.fromCharCode(10);
      for (const ch of lines[j]) {
        if (ch === '{' || ch === '[') depth++;
        else if (ch === '}' || ch === ']') depth--;
      }
      if (depth <= 0) break;
    }
    if (!/(?<![\w.$])t{1,2}\s*\(/.test(span.replace(/^\s*const[^\n]*\n/, ''))) continue;
    const uses = (body.match(new RegExp('(?<![\w$.])' + name + '\s*[[.]', 'g')) || []).length;
    rows.push({ file: path.relative(GUI_ROOT, full).split(String.fromCharCode(92)).join('/'), line: bodyStart + i, name, uses });
  }
}

console.log(`══ 顶格常量里存了 t() 结果：${rows.length} 处 ══`);
console.log('（切语言后这些文案不会重译；改法：包成 computed，或改存 labelKey 由模板 $t）\n');
console.log('  使用  位置');
for (const r of rows) console.log(`${String(r.uses).padStart(5)}  ${r.file}:${r.line}  (${r.name})`);
