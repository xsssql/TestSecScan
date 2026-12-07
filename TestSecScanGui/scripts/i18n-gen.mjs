#!/usr/bin/env node
/**
 * scripts/i18n-gen.mjs —— 界面文案（i18n）工具链（2026-09-17 新增）
 *
 * 语言文件位置：`TestSecScanGui/GuiConfig/language/<code>.json`（一个文件一种语言）。
 *
 * 三种用法：
 *   node scripts/i18n-gen.mjs            # 体检：键缺失/中英对齐/迁移台账 + 生成待办骨架
 *   node scripts/i18n-gen.mjs --check    # 只做校验，有 ERROR 时 exit 1（供测试/CI）
 *   node scripts/i18n-gen.mjs --todo     # 额外导出 scripts/i18n-todo.json（未迁移文件的待译骨架）
 *
 * 它检查什么（每一条都对应一类真实事故）：
 *   1. **代码里用到、cn.json 里没有的键** → ERROR。渲染时会露出 `TaskList.Page.Xxx` 这种 key，
 *      比文案不翻译更糟；这是硬性拦截（`--check` 下 exit 1）。
 *   2. **动态键**（`t(variable)` / 模板串拼键）→ WARN。静态检查不了，必须人工确认它们在文件里都有。
 *   3. **中英键集不一致** → WARN。英文缺键会回落到中文（可接受），但要有清单，别让"翻译漏了"没人知道。
 *   4. **仍未迁移的中文**（组件里直接写死的中文）→ 台账：按文件统计条数并从多到少排序。
 *      这是分批评审/迁移的工作清单；`--todo` 会导出成可编辑骨架。
 *
 * 迁移一个文件的标准做法（以 TaskList.vue 为样板）：
 *   ① 在 `cn.json` / `en.json` 的对应模块节下加键（`模块.子域.语义`）；
 *   ② 组件里把中文换成 `t('模块.子域.语义')`（模板文本用 `{{ t(...) }}`，属性用 `:title="t(...)"`）；
 *   ③ `npm run i18n:check` 必须 0 ERROR；台账里该文件的中文条数应显著下降。
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const LANG_DIR = path.join(GUI_ROOT, 'GuiConfig', 'language');
const SRC_DIR = path.join(GUI_ROOT, 'src');
const TODO_FILE = path.join(GUI_ROOT, 'scripts', 'i18n-todo.json');

const CHECK_ONLY = process.argv.includes('--check');
const WANT_TODO = process.argv.includes('--todo');

// ───────────────────────────── 工具 ─────────────────────────────
const read = (p) => { try { return fs.readFileSync(p, 'utf8'); } catch { return ''; } };
const readJSON = (p) => { try { return JSON.parse(read(p)); } catch { return null; } };

/** 递归收集源码文件（排除测试与打包产物） */
function walk(dir, out = []) {
    for (const name of fs.readdirSync(dir)) {
        const full = path.join(dir, name);
        const st = fs.statSync(full);
        if (st.isDirectory()) {
            if (['node_modules', 'dist', 'test', 'tests'].includes(name)) continue;
            walk(full, out);
        } else if (/\.(vue|ts)$/.test(name)) {
            out.push(full);
        }
    }
    return out;
}

/** 扁平化语言包为 `a.b.c` → value（只收叶子字符串） */
function flatten(obj, prefix = '', out = new Map()) {
    for (const [k, v] of Object.entries(obj || {})) {
        const key = prefix ? `${prefix}.${k}` : k;
        if (v && typeof v === 'object' && !Array.isArray(v)) flatten(v, key, out);
        else out.set(key, v);
    }
    return out;
}

/** 语言包顶层节 → 该节键数（用于报告） */
function sectionCounts(obj) {
    const out = {};
    for (const [k, v] of Object.entries(obj || {})) {
        out[k] = (v && typeof v === 'object') ? flatten(v, k).size : 1;
    }
    return out;
}

const CN_RE = /[\u4e00-\u9fff]/;

/** 判断某行是否整行注释（注释里的中文不算待迁移文案） */
function isCommentLine(line) {
    const t = line.trim();
    return t.startsWith('//') || t.startsWith('*') || t.startsWith('/*') || t.startsWith('<!--') || t.startsWith('*/');
}

/** 统计一个文件里"疑似界面中文"条数（粗略：含中文且非整行注释的行） */
function countHardcodedChinese(text) {
    let n = 0;
    for (const line of text.split('\n')) {
        if (CN_RE.test(line) && !isCommentLine(line)) n++;
    }
    return n;
}

/**
 * 抽出文件里引用的 i18n 键（静态键 + 动态键告警）。
 *
 * 三个必须的收紧（否则误报一大堆）：
 *   ① **前一个字符不能是标识符/点**：`getContext('2d')`、`format('AB')`、`querySelector('.x')`
 *      这些函数名尾巴也是 `t(`，不加边界判断会把 CSS 类名、getContext 参数当成 i18n 键；
 *   ② **键必须含点且以字母开头**：本项目的键约定是 `模块.子域.语义`（如 `TaskList.Page.Search`），
 *      据此过滤掉 `2d` / `AB` / `.car-panel` 这类噪音；
 *   ③ **`tl(` 也是取文案的调用形态**（2026-10-11 新增）：`tl()` 是"按**指定语言**取词"的
 *      组件内包装（见 ScanFilterRules.vue 的 tl → utils/i18nText.ttIn），语义上完全等同于 t()。
 *      不认它 ⇒ 那些键**既不被检查也不计入引用**，写错键时静态体检全绿、运行期显示裸键。
 */
function extractKeys(text) {
    const keys = new Set();
    let dynamic = 0;
    for (const m of text.matchAll(/(?<![\w.$])\$?(?:t|tl)\(\s*['"]([A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)+)['"]/g)) {
        keys.add(m[1]);
    }
    // 动态：t(变量) / t(`模板串`) / 同形态的 tl(...) —— 静态检查覆盖不到，计数提示人工核对
    for (const m of text.matchAll(/(?<![\w.$])\$?(?:t|tl)\(\s*(?!['"])/g)) dynamic++;
    return { keys, dynamic };
}

// ───────────────────────────── 主流程 ─────────────────────────────
const cn = readJSON(path.join(LANG_DIR, 'cn.json'));
const en = readJSON(path.join(LANG_DIR, 'en.json'));
if (!cn || !en) {
    console.error('✖ 读不到语言文件：GuiConfig/language/cn.json 或 en.json');
    process.exit(1);
}
const cnKeys = flatten(cn);
const enKeys = flatten(en);

const files = walk(SRC_DIR);
const usedKeys = new Map();   // key → 引用它的文件列表
let dynamicHits = 0;
const ledger = [];            // { file, chinese }

for (const f of files) {
    const text = read(f);
    const rel = path.relative(GUI_ROOT, f).split(path.sep).join('/');
    // 先剔除整行注释：文档注释里常写示例键（如 `t('TaskList.Page.Search')`），
    // 不剔除会把示例当成真实引用报缺失。
    // 先剔除整行注释：文档注释里常写示例键（如 t('TaskList.Page.Search')），
    // 不剔除会把示例当成真实引用报缺失。
    const codeText = text.split(String.fromCharCode(10)).filter((l) => !isCommentLine(l)).join(String.fromCharCode(10));
    const { keys, dynamic } = extractKeys(codeText);
    dynamicHits += dynamic;
    for (const k of keys) {
        if (!usedKeys.has(k)) usedKeys.set(k, []);
        usedKeys.get(k).push(rel);
    }
    const chinese = countHardcodedChinese(text);
    if (chinese > 0) ledger.push({ file: rel, chinese });
}

// ① 代码用到但 cn.json 缺失 → ERROR（分两类：键不存在 / 键存在但是"对象分支"被当叶子用）
const branchKeys = new Set();
for (const k of cnKeys.keys()) {
    const parts = k.split('.');
    for (let i = 1; i < parts.length; i++) branchKeys.add(parts.slice(0, i).join('.'));
}
const missing = [...usedKeys.keys()].filter((k) => !cnKeys.has(k) && !branchKeys.has(k)).sort();
// t() 拿到对象会渲染成 [object Object]（真实事故：表单 label 绑定了 preset 对象），必须报错
const usedAsLeaf = [...usedKeys.keys()].filter((k) => !cnKeys.has(k) && branchKeys.has(k)).sort();
// ② 中英键集差异 → WARN
const enMissing = [...cnKeys.keys()].filter((k) => !enKeys.has(k)).sort();
const enExtra = [...enKeys.keys()].filter((k) => !cnKeys.has(k)).sort();
// ③ 台账排序
ledger.sort((a, b) => b.chinese - a.chinese);
const totalChinese = ledger.reduce((n, x) => n + x.chinese, 0);

console.log('══════ 界面文案（i18n）体检 ══════');
console.log(`语言文件目录: ${path.relative(GUI_ROOT, LANG_DIR).split(path.sep).join('/')}`);
console.log(`语言包节: cn=${Object.keys(cn).length} 节 / ${cnKeys.size} 键`
    + `   en=${Object.keys(en).length} 节 / ${enKeys.size} 键`);
console.log(`源码引用静态键: ${usedKeys.size} 个；动态键写法: ${dynamicHits} 处`);

if (missing.length) {
    console.error(`\n✖ ERROR —— ${missing.length} 个键在代码里使用但 cn.json 没有（渲染会露出 key）:`);
    for (const k of missing.slice(0, 40)) console.error(`   ${k}   ← ${usedKeys.get(k).slice(0, 3).join(', ')}`);
    if (missing.length > 40) console.error(`   …还有 ${missing.length - 40} 个`);
} else {
    console.log('\n✓ 代码引用的键在 cn.json 中全部存在');
}

if (usedAsLeaf.length) {
    console.error(`
✖ ERROR —— ${usedAsLeaf.length} 个键在语言文件里是**对象分支**却被 t() 当叶子用（会渲染 [object Object]）:`);
    for (const k of usedAsLeaf.slice(0, 20)) console.error(`   ${k}   ← ${usedKeys.get(k).slice(0, 2).join(', ')}`);
    console.error('   修法：给该文案单独加一个叶子键（如 ai.timeWindow.presetLabel），或改用 tm() 遍历对象。');
}

if (dynamicHits > 0) {
    console.log(`\n! WARN —— 有 ${dynamicHits} 处动态键写法（t(变量)/模板串），静态检查覆盖不到，请人工确认键齐备`);
}

if (enMissing.length || enExtra.length) {
    console.log(`\n! WARN —— 中英键集不一致：英文缺 ${enMissing.length} 键，英文多 ${enExtra.length} 键`
        + `（缺的会回落中文显示）`);
    for (const k of enMissing.slice(0, 15)) console.log(`   缺: ${k}`);
    if (enMissing.length > 15) console.log(`   …还有 ${enMissing.length - 15} 个`);
} else {
    console.log('✓ 中英键集一致');
}

console.log(`\n──── 迁移台账（仍未 key 化的界面中文）: ${totalChinese} 处 / ${ledger.length} 个文件 ────`);
for (const { file, chinese } of ledger.slice(0, 15)) console.log(`  ${String(chinese).padStart(4)}  ${file}`);
if (ledger.length > 15) console.log(`  …还有 ${ledger.length - 15} 个文件`);

// ④ 英文未翻译检测（数据缺口：en 值与 cn 相同且含中文）
// 这是"切英文没生效"的最隐蔽成因：键齐了、机制也通，但**英文包里存的是中文**（历史建键时照抄），
// 界面看起来完全没切换。典型：GuiHtml.NewWebTask.*（新建 Web 任务面板）整节如此。
{
  const CNH = new RegExp('[\u4e00-\u9fff]');
  const untranslated = [];
  for (const [k, cnVal] of cnKeys.entries()) {
    const enVal = enKeys.get(k);
    if (typeof cnVal === 'string' && typeof enVal === 'string' && enVal === cnVal && CNH.test(enVal)) {
      untranslated.push(k);
    }
  }
  if (untranslated.length) {
    const bySection = {};
    for (const k of untranslated) {
      const sec = k.split('.')[0];
      bySection[sec] = (bySection[sec] || 0) + 1;
    }
    console.log(`
! WARN —— en.json 有 ${untranslated.length} 条"英文仍是中文"（切换后界面不会变）:`);
    for (const [sec, n] of Object.entries(bySection).sort((a, b) => b[1] - a[1]).slice(0, 10)) {
      console.log(`   ${sec}: ${n} 条`);
    }
    for (const k of untranslated.slice(0, 8)) console.log(`   例: ${k} = ${cnKeys.get(k)}`);
  } else {
    console.log('✓ en.json 无"英文仍是中文"的条目');
  }
}

if (WANT_TODO && !CHECK_ONLY) {
    const todo = {
        _note: '由 npm run i18n:gen --todo 生成：未迁移文件的待译骨架。'
            + '把 entries 里的键与中文补进 GuiConfig/language/cn.json（en.json 补英文），'
            + '再把组件里的中文替换为 t(key) 即可。key 名可自由改写，slug 只是建议值。',
        generatedFrom: 'scripts/i18n-gen.mjs',
        remaining: ledger.map(({ file, chinese }) => ({ file, chinese, entries: [] })),
    };
    fs.writeFileSync(TODO_FILE, JSON.stringify(todo, null, 2) + '\n', 'utf8');
    console.log(`\n已导出待办骨架: ${path.relative(GUI_ROOT, TODO_FILE).split(path.sep).join('/')}`);
}

if ((missing.length || usedAsLeaf.length) && CHECK_ONLY) process.exit(1);
