#!/usr/bin/env node
/**
 * scripts/i18n-apply.mjs —— 界面文案 key 化「提取 + 替换」工具（2026-09-17）
 *
 * 背景：GUI 有 6758 处中文待 key 化。手改 300+ 处/文件不现实也易错（上一轮误删 `cellTitle`
 * 导致"有数据时面板空白"就是手改的代价），故把机械部分工具化，人只负责**词表**（中文→键/英文）。
 *
 * 用法：
 *   node scripts/i18n-apply.mjs --extract src/components/ScanSetting.vue
 *       列出该文件里的中文候选（分类：模板文本 / 属性值 / 脚本字面量 / 疑似技术值），
 *       供人工编写词表（技术值**不进词表**，避免把发给后端的值/正则翻译掉）。
 *   node scripts/i18n-apply.mjs --apply src/components/ScanSetting.vue --dict scripts/i18n-dict.ScanSetting.json [--dry]
 *       按词表替换：模板文本 → `{{ t('K') }}`；属性 → `:attr="t('K')"`；脚本字面量 → `t('K')`；
 *       并把键写进 GuiConfig/language/{cn,en}.json（**已存在的键绝不覆盖**）。
 *
 * 词表格式（同一份可用于多个文件）：
 *   {
 *     "_common": { "保存": { "key": "common.save" } },            // 已在语言文件里的公共键，只需给键
 *     "常规配置": { "key": "ScanSetting.Page.General", "en": "General" }   // cn 取原文，en 为翻译
 *   }
 *
 * 安全边界（有意为之）：
 *   1. **只替换词表里出现过的原文**（逐条显式确认），不做"见中文就换"的批量操作；
 *   2. 疑似技术值的字面量（`value:` / `CommandA:` / `===` / `includes(` / `case ` / 正则 等）
 *      即使在词表里也**跳过**并报告 —— 这些是协议值/比较值，翻译了会改行为；
 *   3. 注释与 `console.*` 开发日志不动（保留中文便于排障）；
 *   4. 模板里已绑定的表达式（`{{ }}`、`:` 前缀属性）不重复包裹。
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const LANG_DIR = path.join(GUI_ROOT, 'GuiConfig', 'language');

const args = process.argv.slice(2);
const mode = args.find((a) => a === '--extract' || a === '--apply');
// 目标：`.vue` 组件，或 `.ts` 工具模块（2026-09-17 起支持 —— 如 utils/workflowMindmap.ts
// 有上百处展示文案，原先工具只收 .vue 导致这批只能手改）
const target = args.find((a) => !a.startsWith('--') && /\.(vue|ts)$/.test(a));
const IS_TS = !!target && /\.ts$/.test(target);
/** .ts 工具里取文案的调用名：走 i18nText.ts 的全局实例（无组件上下文，useI18n 会抛错） */
const CALL = IS_TS ? 'tt' : 't';
const dictPath = (() => {
  const i = args.indexOf('--dict');
  return i >= 0 ? args[i + 1] : '';
})();
const DRY = args.includes('--dry');
/** 只改组件、不写语言文件（测试/试跑用：避免测试篡改 GuiConfig/language 与并发会话打架） */
const NO_LANG = args.includes('--no-lang');

if (!mode || !target) {
  console.error('用法: node scripts/i18n-apply.mjs --extract <file.vue|file.ts> | --apply <file.vue|file.ts> --dict <dict.json> [--dry]');
  process.exit(1);
}

const CN = /[\u4e00-\u9fff]/;
// 引号常量（脚本字面量步的"引号错配保护"要用；块内同名 const 会正常遮蔽）
const SQ_CH = String.fromCharCode(39);
const DQ_CH = String.fromCharCode(34);
const fullPath = path.join(GUI_ROOT, target);
const raw = fs.readFileSync(fullPath, 'utf8');
const NL = raw.includes('\r\n') ? '\r\n' : '\n';
const lines = raw.split(NL);

/** 整行注释（含多行块注释与 HTML 注释的中间行） */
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

/** 疑似"技术值"：这些位置的中文是协议值/比较值/正则，不能翻译 */
const TECH_PATTERNS = [
  /\bvalue\s*[:=]\s*['"`]?[^'"`]*$/,
  /\bCommand[AB]?\s*:\s*['"]?[^'"]*$/,
  new RegExp('case[ ]+[' + String.fromCharCode(39, 34) + '][^' + String.fromCharCode(39, 34) + ']*[' + String.fromCharCode(39, 34) + '][ ]*:[ ]*$'),
  /[=!]==?\s*['"][^'"]*$/,
  // **赋值右侧一律不翻译**（2026-09-17 新增，真实风险）：
  // `editingTemplate.VulnType = '其他漏洞'` 这类是**会被保存进数据库/下发给控制器的数据**，
  // 译文会让"下拉里显示英文、存进去中文"乃至筛选失配。界面文案应写在模板里或走 labelKey 查表
  // （与 3.154.4「模块级常量存 labelKey」同一条约定），故赋值位置保守跳过。
  // 用 `\s+` 限定是**真赋值**（`= ` 后有空白）：属性绑定 `:title="cond ? '中文' : '中文'"` 的 `="`
  // 后面紧跟引号、没有空白，不能被误判 —— 否则模板表达式这一大类正当翻译会被整体拦掉。
  /[^=!<>]=\s+['"`]?[^'"`?()+\-*/%,]*$/,
  /\.includes\(\s*['"][^'"]*$/,
  /\.indexOf\(\s*['"][^'"]*$/,
  /\.split\(\s*['"][^'"]*$/,
  /\bRegExp\b|\bpattern\b|\bregex\b/i,
  /\bkey\s*:\s*['"][^'"]*$/,
  /console\.(log|warn|error|info|debug|table)/,
  /\bName\s*:\s*['"][^'"]*$/,
  // **数据型字段的属性值不翻译**（2026-09-17 新增，真实事故）：
  // `historyList.unshift({ type: '签名', … })` 里的 `type` 是**存下来并参与比较的数据**
  // （同文件用 `h.type === '签名'` 判分支），被替换成 `t('…')` 后中文环境"恰好还能跑"，
  // 英文环境判定全部失配（样式类丢失、分支走错）。
  // 名字**允许带前缀**（`scanType:` / `RuleType:` / `vulnType:` 同样中招 —— 只按整词匹配会漏）。
  // `label`/`desc`/`title`/`placeholder` 等**纯展示**属性名刻意不在此列，仍可正常翻译。
  /\w*(type|kind|status|state|mode|level|result|role|code|cmds?|commands?|ids?|tags?|actions?|events?|stages?|phases?|keys?)\s*:\s*['"`]?[^'"`]*$/i,
  // **紧贴 `=` 的字面量不翻译**（2026-09-17 新增，真实事故）：`placeholder='如：…'` 这类
  // **单引号属性**不被属性步接手（原实现只认双引号），却会被表达式步当成 JS 字面量替换，
  // 产出 `placeholder=$t('…')` —— 引号被吃掉，构建能过、Vue 编译直接报
  // "Unquoted attribute value cannot contain …"。属性步已扩展为支持两种引号，这里兜底。
  /=\s*$/,
];

/**
 * 判定该字面量是否处于"不可翻译"位置。
 * @param line 整行原文
 * @param literal 命中的字面量内容
 * @param at 该字面量**内容**的起始列号（不含引号）。必须传实际列号：同一行里同一中文可能
 *           出现多次（如 `'X': 'X'` 这种键值同名的映射表）——用 indexOf 取首个会把"键"的
 *           上下文套到"值"上，导致该翻的没翻、该保护的被翻掉。
 *           （注意 `String.replace` 回调给的 offset 指向**开引号**，调用方需 `offset + 1`。）
 */
function looksTech(line, literal, at = line.indexOf(literal)) {
  const before = line.slice(0, at);
  // `at` 指向字面量**内容**起点（不含开引号）；`at + literal.length` 正好落在**闭引号**上，
  // 故右侧需先剥掉一个引号再判形态 —— 否则 `'X': 1` 的键会被看成"后面不是冒号"而放行。
  const after = line.slice(at + literal.length).replace(/^['"`]/, '');
  // **对象键 / 映射表键位置不翻译**（2026-09-17 新增，两次真实事故）：
  //   `{ '综合扫描': 'log-badge…' }`、`const ALIAS = { 'AI验证成功': 'ai-confirmed' }`
  // 这些字面量是**键**（往往是落库的历史值），替换后会产出 `{ t('…'): … }` 非法语法，
  // 或把"历史值→短代码"的别名表整张翻掉。
  //
  // 判定：右侧紧跟 `:` ⇒ 要么是对象键（跳过），要么是三元的真分支（要翻）。
  // 区分办法是**数 `?` 与 `:` 的平衡**（排除 `?.` 可选链）：
  //   三元 `cond ? '甲' : '乙'` 的 `'甲'` 处 `?` 比 `:` 多 → 真分支，翻译；
  //   对象 `a: 1, b: 2`（**同一行多组键值**）处 `?` 不比 `:` 多 → 键，跳过。
  //   ⚠️ 不能只判"左侧是否出现过 `:`" —— 一行多组键值时后面几组的键也会被误翻（真实踩过）。
  {
    let q = 0, c = 0;
    for (let i = 0; i < before.length; i++) {
      if (before[i] === '?' && before[i + 1] !== '.') q++;
      // 只数**真正的**冒号：Vue 的绑定前缀 `:title="` / `v-bind:title="` 里的冒号不算
      // （否则 `:title="cond ? '甲' : '乙'"` 的真分支会被误判成对象键 —— 真实漏翻过）
      else if (before[i] === ':' && !/^\s*[\w-]+\s*=/.test(before.slice(i + 1))) c++;
    }
    if (/^\s*:/.test(after) && q <= c) return true;
  }
  return TECH_PATTERNS.some((re) => re.test(before));
}

// ─────────────────────────── 提取 ───────────────────────────
if (mode === '--extract') {
  const flags = commentFlags(lines);
  const tmplStart = lines.findIndex((l) => l.trim().startsWith('<template'));
  const tmplEnd = lines.reduce((last, l, i) => (l.includes('</template>') ? i : last), -1);   // 取最外层
  const textNodes = new Map();
  const attrs = new Map();
  const literals = new Map();
  const tech = new Map();

  lines.forEach((line, idx) => {
    if (flags[idx] || !CN.test(line)) return;
    const inTemplate = tmplStart >= 0 && tmplEnd > 0 && idx > tmplStart && idx < tmplEnd;
    if (inTemplate) {
      for (const m of line.matchAll(/>([^<>{}\n]{1,400})</g)) {
        const v = m[1].trim();
        if (v && CN.test(v)) textNodes.set(v, (textNodes.get(v) || 0) + 1);
      }
      // 单独成行的文本节点（标签与文案分行写，如 button 下一行写 HTTP协议）
      {
        const v = line.trim();
        const prevL = idx > 0 ? lines[idx - 1] : '';
        const nextL = idx + 1 < lines.length ? lines[idx + 1] : '';
        if (v && CN.test(v) && !/[<>{}]/.test(v) && />\s*$/.test(prevL) && /^\s*</.test(nextL)) {
          textNodes.set(v, (textNodes.get(v) || 0) + 1);
        }
      }
      for (const m of line.matchAll(/:?([a-zA-Z-]+)="([^"]{1,120})"/g)) {
        const v = m[2];
        if (!CN.test(v)) continue;
        if (v.includes('{{') || v.includes("'") || v.includes('`')) continue;
        attrs.set(v.trim(), (attrs.get(v.trim()) || 0) + 1);
      }
    }
    for (const m of line.matchAll(/'([^'\n]{1,200})'|"([^"\n]{1,200})"|`([^`\n]{1,200})`/g)) {
      const v = (m[1] || m[2] || m[3] || '').trim();
      if (!v || !CN.test(v)) continue;
      if (looksTech(line, v)) tech.set(v, (tech.get(v) || 0) + 1);
      else literals.set(v, (literals.get(v) || 0) + 1);
    }
  });

  const dump = (title, map) => {
    console.log(`\n──── ${title}（${map.size}）────`);
    [...map.entries()].sort().forEach(([k, n]) => console.log(`${String(n).padStart(2)}x  ${k}`));
  };
  console.log(`文件: ${target}（${lines.length} 行）`);
  dump('模板文本节点', textNodes);
  dump('模板属性值', attrs);
  dump('脚本字面量（可翻译）', literals);
  dump('疑似技术值（**不要**进词表）', tech);
  process.exit(0);
}

// ─────────────────────────── 替换 ───────────────────────────
if (!dictPath) {
  console.error('--apply 需要 --dict <词表 json>');
  process.exit(1);
}
const COMMON_DICT = 'scripts/i18n-dict.common.json';
const commonPath = path.join(GUI_ROOT, COMMON_DICT);
const commonDict = fs.existsSync(commonPath)
  ? (JSON.parse(fs.readFileSync(commonPath, 'utf8'))._common || {})
  : {};
const dict = JSON.parse(fs.readFileSync(path.join(GUI_ROOT, dictPath), 'utf8'));
const common = { ...commonDict, ...(dict._common || {}) };   // 文件级可覆盖公共词表
const entries = {};
for (const [k, v] of Object.entries(dict)) {
  if (k.startsWith('_')) continue;   // _note / _common 等说明字段不是词条
  entries[k] = v;
}
// 公共词表里的 `_xxx` 说明字段同样要剔除：它们没有 .key，留着会让下面的校验直接报错退出
for (const k of Object.keys(common)) {
  if (k.startsWith('_')) delete common[k];
}

// 1) 写语言文件（cn 用原文；en 用词表翻译；已存在的键一律不覆盖）
const cnPath = path.join(LANG_DIR, 'cn.json');
const enPath = path.join(LANG_DIR, 'en.json');
const cnJson = JSON.parse(fs.readFileSync(cnPath, 'utf8'));
const enJson = JSON.parse(fs.readFileSync(enPath, 'utf8'));
const setPath = (obj, keyPath, value) => {
  const parts = keyPath.split('.');
  let cur = obj;
  for (let i = 0; i < parts.length - 1; i++) {
    // **父级已是叶子**（字符串）时不能在其中建子键：早期会静默把那个叶子替换成对象，
    // 于是代码里 `t('X')` 变成 [object Object]（渲染出垃圾）。直接失败，让人换键名。
    if (cur[parts[i]] !== undefined && (typeof cur[parts[i]] !== 'object' || cur[parts[i]] === null)) {
      console.error(`✖ 键冲突：${keyPath} 的父级 "${parts.slice(0, i + 1).join('.')}" 在语言文件里是叶子（字符串），`
        + `不能在其中建子键 —— 请改用别的键名（如把叶子挪到 ${parts.slice(0, i + 1).join('.')}Label）`);
      process.exit(3);
    }
    if (typeof cur[parts[i]] !== 'object' || cur[parts[i]] === null) cur[parts[i]] = {};
    cur = cur[parts[i]];
  }
  const leaf = parts[parts.length - 1];
  if (cur[leaf] === undefined) { cur[leaf] = value; return 'added'; }
  if (typeof cur[leaf] === 'object' && cur[leaf] !== null && typeof value === 'string') {
    // **叶子位置已被对象分支占用**：写进去会把整个分支替换掉（丢键 + 反向的 [object Object]）。
    // 这是真实踩过两次的坑（`CaAudit.Title` / `ScanLog.Title` / `Replay.Title`）。
    console.error(`✖ 键冲突：${keyPath} 在语言文件里已是**对象分支**（子键 ${Object.keys(cur[leaf]).slice(0, 4).join(', ')}…）；`
      + `写叶子会覆盖整支 —— 请改用别的键名（如 ${keyPath}Label）`);
    process.exit(3);
  }
  return cur[leaf] === value ? 'same' : 'exists';
};
let added = 0, skipped = 0;
const allEntries = [...Object.entries(entries).map(([k, v]) => [k, v]), ...Object.entries(common).map(([k, v]) => [k, v])];
// 动态串硬保护：含插值或**真字符串拼接**的原文绝不能进词表 ——
// 模板字面量会被整段替换成 t('K')，插值内容直接丢失（且构建不报错）。
//
// ⚠️ 判据要从"含 ` + `"收紧为"**引号紧邻的** `+`"（2026-09-17 修）：中文正文里本来就有
// `默认组 + 默认模型`、`构造 POC + 判定` 这类**加号当顿号用**的写法，按 ` + ` 一刀切会把
// 这些正常文案误判成动态串、整个词表被拒（真实踩到，一次挡住 200+ 条）。真正的拼接必然是
// `'…' + x` / `"…" + '…'` 这种"引号夹着加号"的形态。
const DYNAMIC_HINT = ['${', '}${'];
const DYNAMIC_RE = /['"`]\s*\+\s*/;
const dynamicHits = allEntries.filter(([zh]) => DYNAMIC_HINT.some((d) => zh.includes(d)) || DYNAMIC_RE.test(zh));
if (dynamicHits.length) {
  for (const [zh] of dynamicHits.slice(0, 10)) console.error('✖ 动态串不能进词表（请人工处理）: ' + zh.slice(0, 70));
  console.error('✖ 共 ' + dynamicHits.length + ' 条动态串，工具只处理静态串。');
  process.exit(2);
}
for (const [zh, meta] of allEntries) {
  if (!meta?.key) { console.error(`词表缺 key: ${zh}`); process.exit(1); }
  // cn 缺省取词表原文；需要"换成真换行/去掉 HTML 实体"的条目用 meta.cn 显式覆盖
  // （属性里的 `&#10;` 是 HTML 实体：直接写进语言文件会被当字面量渲染出来）
  const cnValue = meta.cn !== undefined ? meta.cn : zh;
  const r1 = setPath(cnJson, meta.key, cnValue);
  const r2 = meta.en ? setPath(enJson, meta.key, meta.en) : 'exists';
  if (r1 === 'added') added++;
  if (r1 === 'exists' && r2 === 'exists') skipped++;
  else if (r1 === 'exists' || r2 === 'exists') skipped++;
}
if (!DRY && !NO_LANG) {
  fs.writeFileSync(cnPath, JSON.stringify(cnJson, null, 2) + '\n', 'utf8');
  fs.writeFileSync(enPath, JSON.stringify(enJson, null, 2) + '\n', 'utf8');
} else if (NO_LANG) {
  console.log('（--no-lang：未写语言文件）');
}

// 2) 按词表替换（仅限"可翻译"位置；技术值位置即使命中词表也跳过并报告）
const flags = commentFlags(lines);
/**
 * 每行**行首是否处于多行模板字面量内部**（如 const SAMPLE_GO = `…`）。
 *
 * 为什么需要（2026-09-18）：模板字面量里常内嵌**别的语言/格式的整段内容** ——
 * 示例 Go 源码、内联 HTML、导出报告模板…。那些中文是**代码/内容**，不是界面文案；
 * 若词表里恰好有同名字符串（完全可能，如「开始检测: 」），工具会把 t('…') 调用
 * **写进那段代码文本里**，产物被破坏且**构建不报错**。
 * 判据：累计反引号数（忽略转义）为奇数 ⇒ 该行处于模板字面量内部。
 */
const inTmplAt = (() => {
  const res = new Array(lines.length).fill(false);
  let open = false;
  const BT = String.fromCharCode(96);
  const BS = String.fromCharCode(92);
  for (let i = 0; i < lines.length; i++) {
    res[i] = open;
    const cur = lines[i];
    for (let j = 0; j < cur.length; j++) {
      if (cur[j] === BT && cur[j - 1] !== BS) open = !open;
    }
  }
  return res;
})();
const tmplStart = lines.findIndex((l) => l.includes('<template>'));
const tmplEnd = lines.reduce((last, l, i) => (l.includes('</template>') ? i : last), -1);   // 取最外层（嵌套 <template #slot> 会让第一个 </template> 过早截断）
const stats = { text: 0, bol: 0, attr: 0, literal: 0, expr: 0, eol: 0, multi: 0, techSkipped: 0, tsGated: 0 };
const techHits = [];

// 多行文本节点（2.19）会把"首行替换成插值、其余行清空"，用 skipUntil 标记被吃掉的行区间
let skipUntil = -1;
const out = lines.map((line, idx) => {
  if (idx <= skipUntil) return '';
  if (flags[idx] || !CN.test(line)) return line;
  let s = line;
  const inTemplate = tmplStart >= 0 && tmplEnd > 0 && idx > tmplStart && idx < tmplEnd;

  // 2.1 模板文本节点 >中文<
  if (inTemplate) {
    s = s.replace(/>([^<>{}\n]{1,400})</g, (full, text) => {
      const v = text.trim();
      const meta = entries[v] || common[v];
      if (!meta) return full;
      stats.text++;
      const pad = text.slice(0, text.indexOf(v));
      const padEnd = text.slice(text.indexOf(v) + v.length);
      return `>${pad}{{ $t('${meta.key}') }}${padEnd}<`;
    });
    // 2.18 **行尾文本节点**：标签闭合后到**行尾**的文案（`…</svg>添加请求包`）。
    //
    // 这一形态此前**两边都漏**：2.1 要求文案后面还有 `<`；2.17 只认"单独成行"的文案。
    // 真实表现（用户实测）：左侧菜单 → 数据包重放 → 右键菜单的
    // 「添加请求包 / 重命名分组 / 删除分组」在英文模式下仍是中文。
    // 排除 ASCII 双引号：避免把 `@click="x => y"` 箭头之后的表达式当文案。
    {
      // 用 fromCharCode 写字面量，避免转义在多层字符串里被吃掉（本文件其它步骤同做法）
      const NEOL = String.fromCharCode(10);
      const DQ3 = String.fromCharCode(34);
      const eolRe = new RegExp('>([^<>{}' + DQ3 + NEOL + ']{1,400})$');
      s = s.replace(eolRe, (full, text) => {
        const v = String(text).trim();
        const meta = entries[v] || common[v];
        if (!meta) return full;
        stats.eol = (stats.eol || 0) + 1;
        const pad = text.slice(0, text.indexOf(v));
        return `>${pad}{{ $t('${meta.key}') }}`;
      });
    }

    // 2.19 **多行文本节点**（整段提示）：标签闭合后，文案**跨行**写了 2~N 行，直到某行以 `<` 开头。
    //
    // 真实漏翻（2026-09-18 用户实测）：设置页那些长提示都是这种写法 ——
    //   <small class="form-text">
    //     AST 引擎解析多语言源码并跟踪污点跨函数/跨文件传播路径；正则引擎按行近似匹配，仅作兼容回退
    //     （AST 运行时未就绪或分析报错时也会自动回退，审计始终出结果）。修改后对新建的审计会话生效。
    //   </small>
    // 单行文本（2.1）、单独成行（2.17）、行尾（2.18）三条都覆盖不到"跨行整段"，这些段落因此从未被提取。
    // 浏览器渲染时换行折叠成一个空格，故词表键取**按单个空格拼接**后的文本（与界面所见一致）。
    // 替换方式：首行写成 `{{ $t('K') }}`，其余行置空（行号不变，靠 skipUntil 跳过）。
    if (inTemplate && idx > 0 && idx < lines.length - 1) {
      const prevRaw = lines[idx - 1];
      const curTrim = line.trim();
      const textOnly = (l) => l.trim() && !/[<>{}]/.test(l);
      if (/[^<>]\s*>\s*$/.test(prevRaw) && textOnly(line)) {
        let k = idx;
        const seg = [];
        while (k < lines.length && textOnly(lines[k]) && !flags[k]) { seg.push(lines[k].trim()); k += 1; }
        const closedByTag = k < lines.length && /^\s*</.test(lines[k]);
        if (closedByTag && seg.length >= 2) {
          const meta = entries[seg.join(' ')] || common[seg.join(' ')];
          if (meta) {
            stats.multi = (stats.multi || 0) + 1;
            skipUntil = k - 1;
            const indent = line.slice(0, line.indexOf(curTrim));
            return indent + "{{ $t('" + meta.key + "') }}";
          }
        }
      }
    }

    // 2.20 **行首文本节点**：行以文案开头、同行紧随一个标签（如 `任务报告<span v-if=…>`）。
    //
    // 为何单列（2026-09-18 用户实测：AI 面板「任务报告」页签名一直是中文）：
    //   2.1 要求文案前有同行的 `>`；2.17 要求该行**只有**文案；2.18 要求文案结束整行 —— 三条都不覆盖
    //   "行首文案 + 同行内联标签"。（全项目 18 处 / 11 个文件，见 scripts/i18n-bol-scan.mjs。）
    {
      const bolM = s.match(/^(\s*)([^<>{}\n]{1,200})(?=<)/);
      if (bolM) {
        const v = bolM[2].trim();
        const meta = v ? (entries[v] || common[v]) : null;
        if (meta) {
          stats.bol = (stats.bol || 0) + 1;
          s = bolM[1] + "{{ $t('" + meta.key + "') }}" + s.slice(bolM[1].length + bolM[2].length);
        }
      }
    }

    // 2.2 模板属性 attr="中文" → :attr="t('K')"
    // 保护名单：这些属性的值是"取值/标识"，不是展示文案 —— 翻译会让筛选/绑定失配
    const NO_TOUCH_ATTR = /^(value|key|id|name|class|style|href|src|type|ref|for)$/i;
    // 双引号与**单引号**属性都要认（2026-09-17 修）：原先只认双引号，导致
    // `placeholder='中文'` 落到表达式步、被替换成 `placeholder=$t('…')`（引号丢失、模板编译报错）。
    // 统一产出 `:attr="$t('K')"`（双引号），故单/双引号两种写法都归一。
    s = s.replace(/(\s)(:?)([a-zA-Z-]+)=(?:"([^"]{1,400})"|'([^']{1,400})')/g, (full, sp, colon, name, dq, sq) => {
      const val = dq !== undefined ? dq : sq;
      const v = String(val).trim();
      const meta = entries[v] || common[v];
      if (!meta || colon === ':' || v.includes('{{')) return full;
      if (NO_TOUCH_ATTR.test(name) || /^data-/i.test(name)) return full;
      stats.attr++;
      return `${sp}:${name}="$t('${meta.key}')"`;
    });

    // 2.17 **单独成行**的文本节点：标签与文案分行写（如 button 标签下一行写 HTTP协议）。
    // Vue 模板里很常见，而逐行正则要求 `>` 与 `<` 同行 → 这类文案此前全漏。
    {
      const v = s.trim();
      const prev = idx > 0 ? lines[idx - 1] : '';
      const next = idx + 1 < lines.length ? lines[idx + 1] : '';
      const meta = v ? (entries[v] || common[v]) : null;
      if (meta && !/[<>{}]/.test(v) && />\s*$/.test(prev) && /^\s*</.test(next)) {
        const indent = s.slice(0, s.indexOf(s.trim()));
        stats.multiline = (stats.multiline || 0) + 1;
        s = indent + "{{ $t('" + meta.key + "') }}";
      }
    }

    // 2.16 正文**夹插值**的文案：`>任务唯一标识: {{ id }} 编辑标识:{{ x }}<`
    // （2.1 的文本节点正则遇到 {{ }} 会整段跳过，这类标签此前全部漏翻；全项目约 105 行/34 文件）
    {
      const LFX2 = String.fromCharCode(10);
      const SQ2 = String.fromCharCode(39);
      const runRe = new RegExp('(>[^<>{' + LFX2 + ']*?)(?=\{\{)|(\}\})([^<>{' + LFX2 + ']*?)(?=\{\{)', 'g');
      const tailRe = new RegExp('(\}\})([^<>{' + LFX2 + ']*?)(?=<)', 'g');
      const swap = (prefix, run) => {
        const v = run.trim();
        const meta = entries[v] || common[v];
        if (!meta || !v) return prefix + run;
        const pad = run.slice(0, run.indexOf(v));
        const padEnd = run.slice(run.indexOf(v) + v.length);
        stats.interp = (stats.interp || 0) + 1;
        return prefix + pad + '{{ $t(' + SQ2 + meta.key + SQ2 + ') }}' + padEnd;
      };
      s = s.replace(runRe, (full, before, close, after) => {
        if (before !== undefined) {
          // 组 1 形如 `>文本`：前导 '>' 是标签闭合，查表与替换都要剥掉它（曾因补/留 '>' 产出 '>>' 坏行）
          const lead = before.startsWith('>') ? '>' : '';
          return lead + swap('', lead ? before.slice(1) : before);
        }
        return swap(close, after);
      });
      s = s.replace(tailRe, (full, close, run) => swap(close, run));
    }

    // 2.14 **绑定属性表达式内**的字面量：`:title="cond ? '中文' : '中文'"`（2026-09-17 新增）
    //
    // 为什么必须单独一步、且排在通用字面量步之前：整个 `"…"` 会先被当成**一个双引号字面量**吞掉
    // （内容 `cond ? '甲' : '乙'` 里允许有单引号），于是内层两个单引号字面量**永远翻不到**。
    // 真实表现：英文模式下大量 `:title` 悬浮提示仍是中文（如「关闭分屏 / 分屏显示」「退出原始视图…」）。
    // 这里只处理**绑定属性**（`:` / `@` / `v-` 前缀）的表达式体，并把保护名单里的属性名照旧跳过。
    {
      const SQl = String.fromCharCode(39);
      const DQl = String.fromCharCode(34);
      s = s.replace(/(\s)([:@][\w.-]+|v-[\w:.[\]-]+)=("([^"]*)")/g, (full, sp, name, quoted, expr) => {
        const bare = name.replace(/^[:@]/, '');
        if (NO_TOUCH_ATTR.test(bare) || /^data-/i.test(bare)) return full;
        let changed = false;
        const next = String(expr).replace(
          new RegExp(SQl + '([^' + SQl + '\\n]{1,200})' + SQl, 'g'),
          (m2, lit, off2) => {
            const v = String(lit).trim();
            const meta = entries[v] || common[v];
            if (!meta) return m2;
            const prev2 = off2 > 0 ? expr[off2 - 1] : '';
            if (prev2 === SQl || prev2 === DQl) return m2;   // 引号错配保护
            if (looksTech(expr, v, off2 + 1)) return m2;
            changed = true;
            stats.expr += 1;
            return '$t(' + SQl + meta.key + SQl + ')';
          });
        return changed ? sp + name + '=' + DQl + next + DQl : full;
      });
    }

    // 2.15 模板**表达式内的字面量**：`{{ x ? '启用' : '禁用' }}`、绑定属性里的拼接串
    // 关键约束：**只在真正的表达式上下文里替换**。模板正文里的引号（如 `右键"AI 分析"即可创建任务`）
    // 若被当成 JS 字面量替换，会产出字面量 `t('K')` **直接显示在界面上**（真实事故）。
    // 判断方式：看字面量前一个非空白字符是不是表达式分隔符（? : = + , ( [ { | & !）。
    {
      const LFX = String.fromCharCode(10);
      const SQ = String.fromCharCode(39);
      const DQ = String.fromCharCode(34);
      const EXPR_PREV = '(,:?=+[{|&!';
      const litRe = new RegExp(SQ + '([^' + SQ + LFX + ']{1,200})' + SQ + '|' + DQ + '([^' + DQ + LFX + ']{1,200})' + DQ, 'g');
      s = s.replace(litRe, (full, a, b, offset) => {
        const v = (a || b || '').trim();
        const before = s.slice(0, offset).replace(/[ 	]+$/, '');
        const prev = before.slice(-1);
        if (!EXPR_PREV.includes(prev)) return full;   // 非表达式上下文（正文引号等）→ 交给文本节点步或保持原样
        const meta = entries[v] || common[v];
        if (!meta) return full;
        if (looksTech(s, v, offset + 1)) { stats.techSkipped++; techHits.push((idx + 1) + '(模板表达式): ' + v); return full; }
        stats.expr += 1;
        return '$t(' + SQ + meta.key + SQ + ')';
      });
    }

  }

  // 2.3 脚本字面量 '中文' / "中文" / `中文`
  // `.ts` 工具模块没有组件上下文，用 i18nText.ts 的 `tt(...)`（内部走全局 i18n 实例 + 读 locale 建立依赖）
  //
  // ⚠️ `.ts` **只认文件级词表**（公共词表命中需显式标 `"ts": true`）：工具模块里大量存在
  //    "值域映射表"（`{ critical: '严重', high: '高危' }`、`{ 'AI验证成功': 'ai-confirmed' }`），
  //    键名是英文枚举、**值才是协议值** —— 按名称的护栏认不出来（`critical:` 不像数据字段）。
  //    真实事故：公共词表里 `严重` 命中 caFilterWire.ts 的值，把下推控制器的协议标签翻成了
  //    界面语言（英文环境下控制器一条都筛不出来）。组件(.vue)里这类映射极少，故只对 .ts 收紧。
  // ⚠️ **即便来自"文件级词表"也必须显式 opt-in**（2026-09-17 二次踩坑）：
  // 早期实现把"文件级词表"当可信来源，于是拿**合并大词表**（`i18n-dict.all.json`，用于跨文件补漏）
  // 去扫 `.ts` 时，`caFilterWire.ts` 的协议值又被翻了一遍 —— 合并词表在工具眼里正是"文件级"。
  // 现在规则统一为：`.ts` 目标只认条目上的 `"ts": true`，任何批量扫都动不了 `.ts`，
  // 要迁 `.ts` 就是"为该文件人工编词表并逐条标 ts" —— 摩擦换来的是协议值翻不掉。
  const tsAllowed = (v) => {
    if (!IS_TS) return true;
    const meta = entries[v] || common[v];
    return !!(meta && meta.ts === true);
  };
  if (!inTemplate) {
    // 多行模板字面量内部 = 嵌入的代码/内容，整行不动（见 inTmplAt 说明）
    if (inTmplAt[idx]) return line;
    s = s.replace(/'([^'\n]{1,200})'|"([^"\n]{1,200})"|`([^`\n]{1,200})`/g, (full, a, b, c, offset) => {
      const v = (a || b || c || '').trim();
      const meta = entries[v] || common[v];
      if (!meta) return full;
      // **引号错配保护**（2026-09-17，真实事故）：`const arm = ref('')  // 二次确认：'logout' | 'unbind' | ''`
      // —— 行尾注释里也有单引号，正则会把 `ref('')` 的**闭引号**与注释里的引号配成一对，
      // 产出一个跨越代码的"假字面量"（本例捕到 `)            // 二次确认：`）。
      // 判据：开引号的前一个字符若是同类引号，说明我们落在 `''` 的第二个引号上 → 错配，跳过。
      const prevCh = offset > 0 ? s[offset - 1] : '';
      if (prevCh === SQ_CH || prevCh === DQ_CH) return full;
      // **模板字面量错配保护**（2026-09-17，真实事故）：嵌套反引号（`` `a${x ? `b` : ''}c` ``）会被
      // 正则配成错误的"一对" —— 捕到 `: ''}，请求已取消` 这种跨界片段，替换后整行字符串未闭合
      // （SFC 报 Unterminated template，构建失败）。判据：反引号分支要求 `${` 与 `}` **配平**，
      // 合法的动态模板因此被排除（本来也不该进词表），错配片段则因有 `}` 无 `${` 被挡下。
      if (c !== undefined && (full.split('${').length - 1) !== (full.split('}').length - 1)) return full;
      if (!tsAllowed(v)) { stats.tsGated++; return full; }   // .ts：公共词表未 opt-in，保守跳过
      // 传实际列号：同行同词多次出现（`'X': 'X'`）时，键要跳过、值要翻译
      // offset 指向开引号，字面量内容从 offset+1 开始
      if (looksTech(s, v, offset + 1)) { stats.techSkipped++; techHits.push(`${idx + 1}: ${v}`); return full; }
      stats.literal++;
      return `${CALL}('${meta.key}')`;
    });
  }
  return s;
});

console.log(`文件: ${target}`);
console.log(`语言文件: 新增 ${added} 键，已存在跳过 ${skipped}`);
console.log(`替换: 模板文本 ${stats.text} | 行首文本 ${stats.bol || 0} | 行尾文本 ${stats.eol || 0} | 跨行段落 ${stats.multi || 0} | 模板属性 ${stats.attr} | 模板表达式 ${stats.expr} | 脚本字面量 ${stats.literal}`);
if (stats.tsGated) {
  console.log(`（.ts 收紧：${stats.tsGated} 处命中公共词表但未 opt-in，已跳过 —— 要翻就在词表条目里加 "ts": true）`);
}
if (stats.techSkipped) {
  console.log(`跳过（技术值位置，词表命中但不翻译）: ${stats.techSkipped}`);
  techHits.slice(0, 15).forEach((h) => console.log('   ' + h));
}
// 3) 若替换产生了调用，确保文件里已把取文案的函数准备好（否则 t / tt 未定义）
let text = out.join(NL);
const usedT = stats.text + stats.attr + stats.literal + (stats.expr || 0) + (stats.interp || 0) + (stats.multiline || 0) + (stats.eol || 0) + (stats.multi || 0) + (stats.bol || 0) > 0;

if (IS_TS) {
  // `.ts` 工具模块：注入 i18nText 的 tt（useI18n 需要组件上下文，这里用不了）。
  // **必须用相对路径**（不能用 `@/` 别名）：`@` 是 Vite 的 alias，`node --experimental-strip-types`
  // 跑单测时不认它 —— 用别名会让 `tests/*.test.ts` 直接 ERR_MODULE_NOT_FOUND（真实踩过）。
  // **且必须带 `.ts` 扩展名**：Node 的 ESM 解析器不做扩展名补全，`./i18nText` 会 ERR_MODULE_NOT_FOUND，
  // 而 Vite 对显式 `.ts` 同样能解析 —— 两边都过。
  let rel = path.relative(path.dirname(fullPath), path.join(GUI_ROOT, 'src/components/js/utils/i18nText.ts'))
    .replace(/\\/g, '/');
  if (!rel.startsWith('.')) rel = './' + rel;
  const imp = `import { tt } from '${rel}'`;
  if (usedT && !/from\s+'(\.{1,2}\/)*[\w./-]*i18nText'/.test(text) && !text.includes(imp)) {
    const ls = text.split(NL);
    // 插到最后一个顶层 import 之后（多行 import 以 `} from '…'` 收尾）
    let ins = 0;
    for (let i = 0; i < ls.length; i++) {
      const l = ls[i].trim();
      if (l.startsWith('import ') || l.startsWith('} from') || l.startsWith('//') || l.startsWith('/*') || l.startsWith('*') || l === '') { ins = i + 1; continue; }
      break;
    }
    ls.splice(ins, 0, imp);
    text = ls.join(NL);
    console.log(`已注入 ${imp}（.ts 模块走全局 i18n 实例，相对路径以兼容 node 单测）`);
  }
} else {
  // 已从 useI18n() 解构出 t 即算就绪 —— 必须是 `{ t }` **或** `{ t, locale }` 这类组合形式。
  // （原先只认 `{ t }` 单键，遇到 `const { t, locale } = useI18n()` 会再注入一行 `const { t } = ...`，
  //   同一作用域重复声明 t —— 真实会炸的坏代码。）
  const hasT = /const\s*\{[^}]*\bt\b[^}]*\}\s*=\s*useI18n\(\)/.test(text);
  if (usedT && !hasT) {
    const ls = text.split(NL);
    // 脚本块起始行
    let si = ls.findIndex((l) => l.trim().startsWith('<script setup'));
    if (si < 0) si = ls.findIndex((l) => l.trim().startsWith('<script'));
    if (si >= 0) {
      // ① import 紧跟脚本标签之后插入（多行 import 也无所谓）
      if (text.indexOf("from 'vue-i18n'") < 0) {
        ls.splice(si + 1, 0, "import { useI18n } from 'vue-i18n'");
        si += 1;
        console.log('已注入 import { useI18n }');
      }
      // ② const 注入到**完整 import 区之后**：跟踪 {} () 深度，跳过所有 import 行与续行
      let depth = 0;
      let ins = si + 1;
      for (let i = si + 1; i < ls.length; i++) {
        const l = ls[i];
        const t2 = l.trim();
        if (t2.startsWith('</script')) break;
        if (depth === 0 && t2 && !t2.startsWith('import ') && !t2.startsWith('} from') && !t2.startsWith('//')) break;
        for (const ch of l) { if (ch === '{' || ch === '(') depth++; else if (ch === '}' || ch === ')') depth--; }
        ins = i + 1;
      }
      ls.splice(ins, 0, '', 'const { t } = useI18n()');
      console.log('已注入 const { t } = useI18n()');
      text = ls.join(NL);
    }
  }
}
if (DRY) { console.log('（--dry：未写入）'); process.exit(0); }
fs.writeFileSync(fullPath, text, 'utf8');
console.log('已写入。下一步: npm run i18n:check && npx vite build && 全量测试');
