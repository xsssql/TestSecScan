#!/usr/bin/env node
/**
 * scripts/lib/i18n-extract.mjs —— 文案提取规则（**单一事实来源**）
 *
 * `i18n-apply.mjs`（替换）、`i18n-report.mjs`（体检）、`i18n-plan.mjs`（排期）必须用**同一套规则**，
 * 否则"报告说迁完了、工具却还留一堆"这类自相矛盾会反复出现（3.156 就吃过这个亏：
 * 提取模式与替换模式的模板边界不一致，工具谎报"剩余 0 条"）。
 * 故把规则抽到这里，三处共用；`i18n-apply.mjs` 因历史原因保留了自己的副本（改动需同步）。
 *
 * 与工具一致的四类判定：
 *   text  模板文本节点（`>中文<`，含"单独成行"与"夹插值"形态）
 *   attr  模板属性值（双/单引号，排除取值/标识类属性）
 *   lit   脚本字面量（已排除协议值/比较值/对象键/赋值右侧/数据型字段属性/console）
 *   tech  疑似技术值（**不要**进词表）
 */

import fs from 'node:fs';

export const CN = /[\u4e00-\u9fff]/;

/** 整行注释（含多行块注释与 HTML 注释的中间行） */
export function commentFlags(lines) {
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

const SQ = String.fromCharCode(39);
const DQ = String.fromCharCode(34);

/** 疑似"技术值"：这些位置的中文是协议值/比较值/正则/数据，不能翻译（与 i18n-apply.mjs 同步） */
export const TECH_PATTERNS = [
  /\bvalue\s*[:=]\s*['"`]?[^'"`]*$/,
  /\bCommand[AB]?\s*:\s*['"]?[^'"]*$/,
  new RegExp('case[ ]+[' + SQ + DQ + '][^' + SQ + DQ + ']*[' + SQ + DQ + '][ ]*:[ ]*$'),
  /[=!]==?\s*['"][^'"]*$/,
  /[^=!<>]=\s+['"`]?[^'"`?()+\-*/%,]*$/,  // 赋值右侧（排除三元/表达式干扰）
  /=\s*$/,                               // 紧贴 = 的字面量（单引号属性值）
  /\.includes\(\s*['"][^'"]*$/,
  /\.indexOf\(\s*['"][^'"]*$/,
  /\.split\(\s*['"][^'"]*$/,
  /\bRegExp\b|\bpattern\b|\bregex\b/i,
  /\bkey\s*:\s*['"][^'"]*$/,
  /console\.(log|warn|error|info|debug|table)/,
  /\bName\s*:\s*['"][^'"]*$/,
  // 数据型字段的属性值（前缀容忍：type / scanType / RuleType …）
  /\w*(type|kind|status|state|mode|level|result|role|code|cmds?|commands?|ids?|tags?|actions?|events?|stages?|phases?|keys?)\s*:\s*['"`]?[^'"`]*$/i,
];

/** 属性保护名单：值是"取值/标识"而非展示文案 */
export const NO_TOUCH_ATTR = /^(value|key|id|name|class|style|href|src|type|ref|for)$/i;

/**
 * 判定字面量是否处于"不可翻译"位置。
 * @param at 字面量**内容**起始列号（可选；不传按首个出现位置）。
 *
 * 规则与 `scripts/i18n-apply.mjs` 的 looksTech **逐条对齐**（2026-09-17 统一）：
 * 早期这里的对象键判据是"左侧 `{`/`,`/`(` + 右侧 `:`"，与替换工具的"`?`/`:` 计数"不一致 ——
 * 于是报告把 `'扫描节点POC': 'poc'` 这类**数据键**当成待迁移文案（替换工具其实不会动它们），
 * 数字虚高还会误导人去翻协议值。**改动一边必须同步另一边。**
 */
export function looksTech(line, literal, at = line.indexOf(literal)) {
  const before = line.slice(0, at);
  const after = line.slice(at + literal.length).replace(/^['"`]/, '');
  // 对象键 / 映射表键位置：右侧紧跟 `:` 且 `?` 不多于 `:`（三元真分支的 `?` 会多于 `:`）
  let q = 0, c = 0;
  for (let i = 0; i < before.length; i++) {
    if (before[i] === '?' && before[i + 1] !== '.') q++;
    // 只数**真正的**冒号：Vue 绑定前缀 `:title="` / `v-bind:title="` 里的冒号不算
    // （否则 `:title="cond ? '甲' : '乙'"` 的真分支会被误判成对象键 —— 真实漏翻过）
    else if (before[i] === ':' && !/^\s*[\w-]+\s*=/.test(before.slice(i + 1))) c++;
  }
  if (/^\s*:/.test(after) && q <= c) return true;
  return TECH_PATTERNS.some((re) => re.test(before));
}

/**
 * 提取一个文件的可翻译位置。
 * @returns {{ text: Map<string,number>, attr: Map<string,number>, lit: Map<string,number>, tech: Map<string,number> }}
 */
export function extractFile(fullPath) {
  const raw = fs.readFileSync(fullPath, 'utf8');
  const lines = raw.split(/\r?\n/);
  const flags = commentFlags(lines);
  const isVue = /\.vue$/.test(fullPath);
  const tmplStart = isVue ? lines.findIndex((l) => l.trim().startsWith('<template')) : -1;
  const tmplEnd = isVue ? lines.reduce((last, l, i) => (l.includes('</template>') ? i : last), -1) : -1;

  /**
   * 每行**行首是否处于多行模板字面量内**（如 const SAMPLE_GO = `…`）：模板字面量里内嵌的是
   * **别的语言/格式的整段内容**（示例 Go 源码、内联 HTML…），那些中文是代码不是文案 ——
   * 与替换工具同步跳过（否则报告会一直把它们列为待迁，还会诱导人把它们加进词表、进而写坏代码）。
   */
  const inTmplAt = (() => {
    const res = new Array(lines.length).fill(false);
    let open = false;
    const BTc = String.fromCharCode(96);
    const BSc = String.fromCharCode(92);
    for (let i = 0; i < lines.length; i++) {
      res[i] = open;
      const cur = lines[i];
      for (let j = 0; j < cur.length; j++) {
        if (cur[j] === BTc && cur[j - 1] !== BSc) open = !open;
      }
    }
    return res;
  })();
  const text = new Map(), attr = new Map(), lit = new Map(), tech = new Map();
  const bump = (m, v) => m.set(v, (m.get(v) || 0) + 1);

  lines.forEach((line, idx) => {
    if (flags[idx] || !CN.test(line)) return;
    const inTemplate = tmplStart >= 0 && tmplEnd > 0 && idx > tmplStart && idx < tmplEnd;
    if (inTemplate) {
      for (const m of line.matchAll(/>([^<>{}\n]{1,400})</g)) {
        const v = m[1].trim();
        if (v && CN.test(v)) bump(text, v);
      }
      {
        const v = line.trim();
        const prevL = idx > 0 ? lines[idx - 1] : '';
        const nextL = idx + 1 < lines.length ? lines[idx + 1] : '';
        if (v && CN.test(v) && !/[<>{}]/.test(v) && />\s*$/.test(prevL) && /^\s*</.test(nextL)) bump(text, v);
      }
      // **多行文本节点**（整段提示跨 2~N 行）：浏览器把换行折叠成一个空格，
      // 故按"单空格拼接"作为词表键（与替换步 2.19 一致，见 CLAUDE.md 3.164）。
      {
        const prevRaw = idx > 0 ? lines[idx - 1] : '';
        const textOnly = (l) => !!l && !!l.trim() && !/[<>{}]/.test(l);
        if (idx > 0 && /[^<>]\s*>\s*$/.test(prevRaw) && textOnly(line)) {
          let k2 = idx;
          const seg = [];
          while (k2 < lines.length && textOnly(lines[k2]) && !flags[k2]) { seg.push(lines[k2].trim()); k2 += 1; }
          if (k2 < lines.length && /^\s*</.test(lines[k2]) && seg.length >= 2) bump(text, seg.join(' '));
        }
      }
      // **行首文本节点**：行以文案开头、同行紧随标签（`任务报告<span …>`）——
      // 2.1/2.17/2.18 三条都覆盖不到（见 i18n-apply 的 2.20 步与 scripts/i18n-bol-scan.mjs）。
      {
        const bolM = line.match(/^(\s*)([^<>{}\n]{1,200})(?=<)/);
        if (bolM) {
          const v = bolM[2].trim();
          if (v && CN.test(v)) bump(text, v);
        }
      }
      // **行尾文本节点**（`…</svg>添加请求包`）：2.1 要求文案后还有 `<`、2.17 只认单独成行，
      // 这一形态两边都漏 —— 用户实测的"数据包重放右键菜单仍是中文"就是它（见 CLAUDE.md 3.162）。
      {
        const DQe = String.fromCharCode(34);
        const m2 = line.match(new RegExp('>([^<>{}' + DQe + String.fromCharCode(10) + ']{1,400})$'));
        if (m2) {
          const v = String(m2[1]).trim();
          if (v && CN.test(v)) bump(text, v);
        }
      }
      // 只收**静态**属性值：`:attr="表达式"` 由（替换工具的）表达式步处理，这里报了会误导人
      for (const m of line.matchAll(/(?<![:\w-])([a-zA-Z-]+)=(?:"([^"]{1,400})"|'([^']{1,400})')/g)) {
        const val = m[2] !== undefined ? m[2] : m[3];
        if (!val || !CN.test(val)) continue;
        if (val.includes('{{') || val.includes('`')) continue;
        if (NO_TOUCH_ATTR.test(m[1]) || /^data-/i.test(m[1])) continue;
        bump(attr, val.trim());
      }
    }
    // 多行模板字面量内部 = 嵌入的代码/内容（示例 Go 源码、内联 HTML…），不是界面文案，不扫
    const insideTmpl = inTmplAt[idx];
    for (const m of (insideTmpl ? [] : line.matchAll(/'([^'\n]{1,200})'|"([^"\n]{1,200})"|`([^`\n]{1,200})`/g))) {
      const v = (m[1] || m[2] || m[3] || '').trim();
      if (!v || !CN.test(v)) continue;
      const offset = m.index || 0;
      const prevCh = offset > 0 ? line[offset - 1] : '';
      // 引号错配（注释里的引号与代码里的引号配成假字面量）与嵌套模板字面量配平 —— 与替换工具一致
      if (prevCh === "'" || prevCh === '"') continue;
      if (m[3] !== undefined
          && (m[0].split('${').length - 1) !== (m[0].split('}').length - 1)) continue;
      if (looksTech(line, v, offset + 1)) bump(tech, v);
      else bump(lit, v);
    }
  });
  return { text, attr, lit, tech };
}
