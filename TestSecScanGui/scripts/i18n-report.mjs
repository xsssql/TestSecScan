#!/usr/bin/env node
/**
 * scripts/i18n-report.mjs —— 「还有多少**用户可见文案**没 key 化」精确报告（2026-09-17）
 *
 * 为什么需要它：`i18n-gen.mjs --todo` 的台账按「含中文的非注释行」计数，会把**已经 key 化**
 * 的行（如 `{{ $t('X') }} 保存` 的行尾注释）和开发期 `console` 日志算进去 —— 数字远大于真实缺口
 * （实测：NewWebTask 的 7 个子组件台账显示约 393 处，实际 `--extract` 报 0 模板文本 / 0 属性，
 *   只剩几十处动态串。照台账派活会白干）。本脚本用**与 i18n-apply.mjs 完全相同的提取规则**
 * 统计"还能被自动翻译的位置"，即真实待办。
 *
 * 用法：
 *   node scripts/i18n-report.mjs            # Top 40 文件
 *   node scripts/i18n-report.mjs --all      # 全部文件
 *   node scripts/i18n-report.mjs --json     # 机器可读
 *
 * 三类可翻译位置（与工具一致）：
 *   T 模板文本节点   —— 直接显示在界面上的中文
 *   A 模板属性值     —— title/placeholder 等（`:prop="中文"`）
 *   S 脚本字面量     —— 下拉选项/提示语等（已排除协议值/比较值/console）
 * 另单列 D 动态串（含 ${} 或 + 拼接）：工具按设计不碰，只能人工改。
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');

const args = process.argv.slice(2);
const SHOW_ALL = args.includes('--all');
const AS_JSON = args.includes('--json');

const CN = /[\u4e00-\u9fff]/;

function commentFlags(lines) {
  const flags = new Array(lines.length).fill(false);
  let html = false;
  let block = false;
  lines.forEach((line, i) => {
    const s = line.trim();
    if (html) { flags[i] = true; if (s.includes('-->')) html = false; return; }
    if (block) { flags[i] = true; if (s.includes('*/')) block = false; return; }
    if (s.startsWith('<!--')) { flags[i] = true; if (!s.includes('-->')) html = true; return; }
    if (s.startsWith('/*')) { flags[i] = true; if (!s.includes('*/')) block = true; return; }
    if (s.startsWith('//') || s.startsWith('*')) flags[i] = true;
  });
  return flags;
}

const TECH_PATTERNS = [
  /\bvalue\s*[:=]\s*['"`]?[^'"`]*$/,
  /\bCommand[AB]?\s*:\s*['"]?[^'"]*$/,
  new RegExp('case[ ]+[' + String.fromCharCode(39, 34) + '][^' + String.fromCharCode(39, 34) + ']*[' + String.fromCharCode(39, 34) + '][ ]*:[ ]*$'),
  /[=!]==?\s*['"][^'"]*$/,
  /\.includes\(\s*['"][^'"]*$/,
  /\.indexOf\(\s*['"][^'"]*$/,
  /\.split\(\s*['"][^'"]*$/,
  /\bRegExp\b|\bpattern\b|\bregex\b/i,
  /\bkey\s*:\s*['"][^'"]*$/,
  /console\.(log|warn|error|info|debug|table)/,
  /\bName\s*:\s*['"][^'"]*$/,
];

function looksTech(line, literal) {
  const before = line.slice(0, line.indexOf(literal));
  return TECH_PATTERNS.some((re) => re.test(before));
}

/** 提取一个文件的三类可翻译位置（与 i18n-apply.mjs --extract 同规则） */
function extractFile(full) {
  const raw = fs.readFileSync(full, 'utf8');
  const lines = raw.split(/\r?\n/);
  const flags = commentFlags(lines);
  const isVue = /\.vue$/.test(full);
  const tmplStart = isVue ? lines.findIndex((l) => l.trim().startsWith('<template')) : -1;
  const tmplEnd = isVue ? lines.reduce((last, l, i) => (l.includes('</template>') ? i : last), -1) : -1;

  const text = new Map(), attrs = new Map(), lits = new Map(), dyn = new Map();
  lines.forEach((line, idx) => {
    if (flags[idx] || !CN.test(line)) return;
    const inTemplate = tmplStart >= 0 && tmplEnd > 0 && idx > tmplStart && idx < tmplEnd;
    if (inTemplate) {
      for (const m of line.matchAll(/>([^<>{}\n]{1,400})</g)) {
        const v = m[1].trim();
        if (v && CN.test(v)) text.set(v, 1);
      }
      {
        const v = line.trim();
        const prevL = idx > 0 ? lines[idx - 1] : '';
        const nextL = idx + 1 < lines.length ? lines[idx + 1] : '';
        if (v && CN.test(v) && !/[<>{}]/.test(v) && />\s*$/.test(prevL) && /^\s*</.test(nextL)) text.set(v, 1);
      }
      for (const m of line.matchAll(/:?([a-zA-Z-]+)="([^"]{1,120})"/g)) {
        const v = m[2];
        if (!CN.test(v)) continue;
        if (v.includes('{{') || v.includes("'") || v.includes('`')) continue;
        attrs.set(v.trim(), 1);
      }
    }
    for (const m of line.matchAll(/'([^'\n]{1,200})'|"([^"\n]{1,200})"|`([^`\n]{1,200})`/g)) {
      const v = (m[1] || m[2] || m[3] || '').trim();
      if (!v || !CN.test(v)) continue;
      if (/^[\s\d]*$/.test(v)) continue;
      if (looksTech(line, v)) continue;
      // 动态串：模板字面量里有插值，或与变量拼接 —— 工具不碰，单独计数
      if (raw.includes('`' + v + '`') && (v.includes('${') || line.includes('${' + v))) { dyn.set(v, 1); continue; }
      lits.set(v, 1);
    }
  });
  return { text: text.size, attrs: attrs.size, lits: lits.size, dyn: dyn.size,
           samples: [...text.keys(), ...lits.keys()].slice(0, 3) };
}

// ── 统计（跳过 components1/：它是历史副本，src 内无任何引用；见 CLAUDE.md 已知限制）──
const SKIP_DIRS = [path.join(GUI_ROOT, 'src', 'components1')];
const targets = [];
const walk = (dir) => {
  if (SKIP_DIRS.some((d) => dir === d || dir.startsWith(d + path.sep))) return;
  for (const name of fs.readdirSync(dir)) {
    const full = path.join(dir, name);
    if (fs.statSync(full).isDirectory()) { walk(full); continue; }
    if (/\.(vue|ts)$/.test(name) && !name.includes('.bak')) targets.push(full);
  }
};
walk(path.join(GUI_ROOT, 'src'));

const rows = [];
for (const full of targets) {
  const r = extractFile(full);
  const total = r.text + r.attrs + r.lits;
  if (total > 0 || r.dyn > 0) {
    rows.push({ file: path.relative(GUI_ROOT, full).replace(/\\/g, '/'), ...r, total, dynamic: r.dyn });
  }
}
rows.sort((a, b) => b.total - a.total || b.dynamic - a.dynamic);

if (AS_JSON) {
  console.log(JSON.stringify(rows, null, 2));
  process.exit(0);
}

const sum = rows.reduce((a, r) => ({ text: a.text + r.text, attrs: a.attrs + r.attrs, lits: a.lits + r.lits, dyn: a.dyn + r.dyn }), { text: 0, attrs: 0, lits: 0, dyn: 0 });
console.log('══════ 真实待办（可被自动替换的位置）══════');
console.log(`仍有可翻译文案的文件: ${rows.length} / ${targets.length}`);
console.log(`模板文本 ${sum.text} | 模板属性 ${sum.attrs} | 脚本字面量 ${sum.lits} | 合计 ${sum.text + sum.attrs + sum.lits}`);
console.log(`另有动态串（人工处理）: ${sum.dyn}`);
console.log('\n──── 按「可自动替换」条数排序 ────');
console.log('  合计  文本  属性  字面量  动态串  文件');
for (const r of (SHOW_ALL ? rows : rows.slice(0, 40))) {
  console.log(`${String(r.total).padStart(5)} ${String(r.text).padStart(5)} ${String(r.attrs).padStart(5)} ${String(r.lits).padStart(7)} ${String(r.dynamic).padStart(6)}  ${r.file}`);
}
if (!SHOW_ALL && rows.length > 40) console.log(`…还有 ${rows.length - 40} 个文件（--all 查看）`);
