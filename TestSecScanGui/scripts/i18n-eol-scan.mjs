#!/usr/bin/env node
/**
 * 一次性排查脚本：统计"**行尾文本节点**"（`</svg>添加请求包` 这类，标签闭合后到行尾的文案）。
 *
 * 由来（2026-09-17，用户实测反馈）：左侧菜单「数据包重放」右键菜单的
 * 「添加请求包 / 重命名分组 / 删除分组」在英文模式下仍是中文 —— 它们是
 * `<svg …></svg>添加请求包` 这种**与图标同行、且到行尾**的文本节点。
 * 既有的文本节点规则要求文案后面还有 `<`，2.17 步又只认"单独成行"的文案，
 * 故这一形态**两边都不覆盖**，从来没被提取、也没被替换过。
 *
 * 用法：node scripts/i18n-eol-scan.mjs [--json]
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { commentFlags, CN } from './lib/i18n-extract.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const AS_JSON = process.argv.includes('--json');

const SKIP = [path.join(GUI_ROOT, 'src', 'components1')];
const walk = (dir, out = []) => {
  if (SKIP.some((d) => dir === d || dir.startsWith(d + path.sep))) return out;
  for (const n of fs.readdirSync(dir)) {
    const f = path.join(dir, n);
    if (fs.statSync(f).isDirectory()) walk(f, out);
    else if (n.endsWith('.vue') && !n.includes('.bak')) out.push(f);
  }
  return out;
};

const rows = [];
for (const full of walk(path.join(GUI_ROOT, 'src'))) {
  const lines = fs.readFileSync(full, 'utf8').split(/\r?\n/);
  const flags = commentFlags(lines);
  const tStart = lines.findIndex((l) => l.trim().startsWith('<template'));
  const tEnd = lines.reduce((last, l, i) => (l.includes('</template>') ? i : last), -1);
  lines.forEach((line, i) => {
    if (flags[i] || i <= tStart || i >= tEnd || !CN.test(line)) return;
    // 行尾文本节点：`>中文` 到行尾。排除 ASCII 双引号，避免命中 `@click="x => y"` 箭头后的表达式。
    const m = line.match(/>([^<>{}"\n]{1,400})$/);
    if (!m) return;
    const v = m[1].trim();
    if (!v || !CN.test(v)) return;
    rows.push({ file: path.relative(GUI_ROOT, full).replace(/\\/g, '/'), line: i + 1, text: v });
  });
}

if (AS_JSON) { console.log(JSON.stringify(rows, null, 2)); process.exit(0); }

const byFile = new Map();
for (const r of rows) byFile.set(r.file, (byFile.get(r.file) || 0) + 1);
console.log('══ 行尾文本节点（当前规则漏掉的形态）══');
console.log(`合计 ${rows.length} 处 / ${byFile.size} 个文件\n`);
for (const [f, n] of [...byFile.entries()].sort((a, b) => b[1] - a[1])) {
  console.log(`${String(n).padStart(4)}  ${f}`);
}
console.log('\n──── 明细（前 40）────');
rows.slice(0, 40).forEach((r) => console.log(`${r.file}:${r.line}  ${JSON.stringify(r.text)}`));
