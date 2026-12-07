/**
 * tests/noBootstrap.test.ts —— 「不再依赖 bootstrap」与「自绘层覆盖率」护栏（2026-09-20）
 *
 * 背景：`src/main.ts` 原先 `import 'bootstrap/dist/css/bootstrap.min.css'`，而设置页
 * （`ScanSetting.css`）又自行实现了同一批类名，两者**特异性打平 + 打包顺序在后** ⇒
 * bootstrap 胜出，把设置页的单选框推到父容器外、被 `overflow:hidden` 裁掉，
 * 界面表现为"选项没有任何样式、看不出选中哪个"。用户要求**彻底去掉 bootstrap**，
 * 改为自绘（`src/css/ui-base.css`）。
 *
 * 本文件钉住两件事：
 *   A. **不许再引回 bootstrap**（import / npm 依赖 / vendored 文件三处都查）——
 *      引回来就会重新触发上面那类"同特异性被压过"的隐形事故；
 *   B. **自绘层必须覆盖实际用到的类与 CSS 变量**——
 *      这是本方案唯一的风险点：模板里用了某个类但 ui-base.css 没实现，
 *      页面只会"看起来差一点/塌掉"，**不报错、构建也绿**，只能靠人眼发现。
 *      故用"从模板里扫出用到的类 → 断言 ui-base.css 里都有定义"来自动兜住。
 *
 * 若新增页面用到未收录的类：请去 `src/css/ui-base.css` 补实现（而不是把依赖加回来）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join, relative } from 'node:path';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const SRC = p('../src');
const GUI = p('..');

const uiBase = readFileSync(p('../src/css/ui-base.css'), 'utf8');
const pkg = JSON.parse(readFileSync(p('../package.json'), 'utf8'));

function walk(dir: string, out: string[] = []): string[] {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, e.name);
    if (e.isDirectory()) {
      if (e.name !== 'node_modules' && e.name !== 'dist') walk(full, out);
    } else if (/\.(vue|ts|css)$/.test(e.name) && !e.name.includes('.bak')) {
      out.push(full);
    }
  }
  return out;
}

const srcFiles = walk(SRC);

// ───────────────── A. 不许再引回 bootstrap ─────────────────

test('没有任何源码 import bootstrap', () => {
  const bad: string[] = [];
  for (const f of srcFiles) {
    const rel = relative(GUI, f).split('\\').join('/');
    readFileSync(f, 'utf8').split('\n').forEach((line, i) => {
      // 只看真正的 import/require，注释里提到 bootstrap 是允许的（说明历史原因）
      const s = line.trim();
      if (s.startsWith('//') || s.startsWith('*') || s.startsWith('/*')) return;
      if (/^\s*import\s+.*['"]bootstrap/.test(line) || /require\(\s*['"]bootstrap/.test(line)) {
        bad.push(`${rel}:${i + 1}`);
      }
    });
  }
  assert.deepEqual(bad, [],
    '以下位置又 import 了 bootstrap —— 自绘层已覆盖这些类，引回来会重新触发"同特异性被压过"的事故:\n' + bad.join('\n'));
});

test('package.json 不再声明 bootstrap 依赖', () => {
  assert.ok(!pkg.dependencies?.bootstrap, 'dependencies 里仍有 bootstrap');
  assert.ok(!pkg.devDependencies?.bootstrap, 'devDependencies 里仍有 bootstrap');
});

test('仓库里不再有 vendored 的 bootstrap CSS 文件', () => {
  for (const f of ['src/css/bootstrap.min.css', 'src/css/bootstrap.min_v4.css', 'src/css/docs.css']) {
    assert.ok(!existsSync(p(`../${f}`)), `${f} 仍存在（已无引用，属死文件）`);
  }
});

// ───────────────── B. 自绘层必须覆盖实际用到的类 ─────────────────

/** 原 bootstrap 提供、且本仓库实际用到过的类（去掉依赖时逐类搬进 ui-base.css 的那批） */
const REQUIRED_CLASSES = [
  'active', 'alert', 'alert-info', 'align-items-center', 'badge', 'btn', 'btn-close',
  'btn-danger', 'btn-outline-danger', 'btn-outline-info', 'btn-outline-primary',
  'btn-outline-secondary', 'btn-outline-success', 'btn-outline-warning', 'btn-primary',
  'btn-secondary', 'btn-sm', 'btn-success', 'btn-warning', 'card-body', 'card-header',
  'card-title', 'col', 'col-12', 'col-md-10', 'col-md-2', 'col-md-3', 'col-md-4',
  'col-md-5', 'col-md-6', 'container', 'd-block', 'd-flex', 'd-inline-block',
  'dropdown-divider', 'fade', 'flex-column', 'form-check', 'form-check-inline',
  'form-check-input', 'form-check-label', 'form-control', 'form-control-sm', 'form-label',
  'form-select', 'form-select-sm', 'form-switch', 'form-text', 'fw-bold', 'gap-2',
  'input-group', 'input-group-text', 'justify-content-between', 'justify-content-center',
  'justify-content-end', 'm-0', 'mb-0', 'mb-2', 'mb-3', 'me-1', 'me-2', 'modal',
  'modal-backdrop', 'modal-body', 'modal-content', 'modal-dialog', 'modal-dialog-centered',
  'modal-footer', 'modal-header', 'modal-lg', 'modal-title', 'ms-1', 'ms-2', 'ms-3',
  'mt-3', 'nav', 'nav-item', 'nav-tabs', 'progress', 'progress-bar', 'py-2', 'row',
  'shadow-lg', 'show', 'small', 'tab-pane', 'table', 'table-bordered', 'table-responsive',
  'table-sm', 'text-center', 'text-danger', 'text-muted', 'text-success', 'text-truncate',
  'w-100',
];

/** 从 CSS 文本里抽出所有定义过的类名（先去掉注释，避免把说明文字里的类名当成"已定义"） */
function definedClasses(css: string): Set<string> {
  const out = new Set<string>();
  const clean = css.replace(/\/\*[\s\S]*?\*\//g, '');
  for (const m of clean.matchAll(/\.([a-zA-Z][a-zA-Z0-9_-]*)/g)) out.add(m[1]);
  return out;
}

test('自绘层定义了原 bootstrap 提供的那批类（逐类核对）', () => {
  const defined = definedClasses(uiBase);
  const missing = REQUIRED_CLASSES.filter((c) => !defined.has(c));
  assert.deepEqual(missing, [],
    '以下类原由 bootstrap 提供、本仓库在用，但自绘层没实现 —— 去掉依赖后这些元素会"没样式":\n'
    + missing.join('\n'));
});

test('模板里用到的类，至少在某处有定义（防"元素没样式"的静默缺口）', () => {
  // 口径：**只要该类的样式在本项目里出现过**就算通过 —— 可能来自 ui-base.css，
  // 也可能来自组件自己的 <style> 或它 import 的 css 文件（如 debug_go_TCP.vue 的 .btn-send）。
  // 真正要拦的是"模板用了某个类，而全项目没有任何地方定义它" ⇒ 元素裸奔、不报错、构建也绿。
  const allDefined = new Set<string>();
  for (const f of srcFiles) {
    if (f.endsWith('.css') || f.endsWith('.vue')) {
      for (const c of definedClasses(readFileSync(f, 'utf8'))) allDefined.add(c);
    }
  }

  // 只检查"像 bootstrap 的"类名（避免把业务类名的大量噪声算进来）
  const BOOTSTRAP_LIKE = [
    /^btn(-|$)/, /^form-(control|select|label|text|check|switch)/, /^input-group/,
    /^card(-|$)/, /^modal(-|$)/, /^table(-|$)/, /^alert(-|$)/, /^badge$/,
    /^progress(-|$)/, /^nav(-|$)/, /^tab-pane$/, /^dropdown-divider$/,
    /^col(-\d|$)/, /^row$/, /^container$/, /^d-(block|flex|inline-block|none)$/,
    /^(m|mb|mt|me|ms|p|pb|pt|pe|ps)-[0-5]$/, /^text-(center|muted|danger|success|truncate)$/,
    /^fw-bold$/, /^small$/, /^w-100$/, /^gap-[0-5]$/, /^shadow-lg$/,
    /^align-items-center$/, /^justify-content-(center|between|end)$/, /^flex-column$/,
    /^fade$/, /^show$/, /^active$/, /^btn-close$/,
  ];
  const isBootstrapLike = (c: string) => BOOTSTRAP_LIKE.some((re) => re.test(c));

  const gaps: string[] = [];
  for (const f of srcFiles.filter((x) => x.endsWith('.vue'))) {
    const rel = relative(GUI, f).split('\\').join('/');
    const src = readFileSync(f, 'utf8');
    for (const m of src.matchAll(/(?::)?class="([^"]*)"/g)) {
      const expr = m[1];
      for (const raw of expr.split(/[\s{}'"]+/)) {
        const c = raw.trim();
        if (!c || !isBootstrapLike(c) || allDefined.has(c)) continue;
        // 过滤两类"不是类名"的噪声（本护栏第一版没滤，报出 4 条假阳性）：
        //   · 动态拼接的前缀，如 :class="['card-border-' + level]" 里切出来的 `card-border-`
        //     —— 真正的类名是 card-border-low/medium/…，在组件 CSS 里已有定义；
        //   · 表达式里的字符串比较，如 { 'x': currentView === 'card' } 里切出来的 `card`
        //     —— 它是被比较的**值**，不是类名。
        if (c.endsWith('-') || c.endsWith('+') || c.endsWith('=') || c.endsWith('$')) continue;
        if (new RegExp(`[=!]==?\\s*['"]${c.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}['"]`).test(expr)) continue;
        const item = `${c}  （用于 ${rel}）`;
        if (!gaps.includes(item)) gaps.push(item);
      }
    }
  }
  assert.deepEqual(gaps, [],
    '以下类在模板里被使用，但**全项目没有任何地方定义** —— 去掉 bootstrap 后这些元素会裸奔、' +
    '不报错也不影响构建，只能靠人眼发现。请在 src/css/ui-base.css 补实现（或组件内自行定义）:\n'
    + gaps.join('\n'));
});

test('自绘层包含最小 reboot（否则整页会差几像素）', () => {
  // box-sizing：teleport 到 body 的弹窗在 .app-main-container 之外，只能靠全局规则兜
  assert.ok(/\*\s*,\s*\*::before\s*,\s*\*::after\s*\{[^}]*box-sizing\s*:\s*border-box/.test(uiBase),
    '缺少全局 box-sizing:border-box（bootstrap 的 reboot 提供过；少了它 teleport 出去的弹窗会变 content-box）');
  assert.ok(/body\s*\{[^}]*margin\s*:\s*0/.test(uiBase),
    '缺少 body{margin:0}（少了它浏览器默认 8px 外边距回来，整页位移）');
  assert.ok(/h1[\s\S]{0,60}h6\s*\{[^}]*margin-bottom/.test(uiBase) || /h6[\s\S]{0,80}\{[^}]*margin-bottom/.test(uiBase),
    '缺少标题默认边距（各页面的 h5/h6 卡片标题会用到浏览器默认值，间距会变）');
});

test('组件 CSS 引用的 --bs-* 变量，自绘层都有定义', () => {
  const definedVars = new Set([...uiBase.matchAll(/(--bs-[a-zA-Z0-9-]+)\s*:/g)].map((m) => m[1]));
  const missing: string[] = [];
  for (const f of srcFiles) {
    if (f.endsWith('ui-base.css')) continue;   // 定义处本身不算引用
    const rel = relative(GUI, f).split('\\').join('/');
    const src = readFileSync(f, 'utf8');
    for (const m of src.matchAll(/var\((--bs-[a-zA-Z0-9-]+)/g)) {
      if (!definedVars.has(m[1]) && !missing.includes(m[1])) missing.push(`${m[1]}  （用于 ${rel}）`);
    }
  }
  assert.deepEqual(missing, [],
    '以下 --bs-* 变量被组件 CSS 引用，但自绘层未定义 —— 那些声明会失效（颜色回退 inherit / 边框色非法）:\n'
    + missing.join('\n'));
});
