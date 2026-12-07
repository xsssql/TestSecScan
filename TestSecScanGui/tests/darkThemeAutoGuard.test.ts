/**
 * tests/darkThemeAutoGuard.test.ts —— 暗色主题自动覆盖层护栏（2026-10-19）
 *
 * 由来：`tools/tools_dark_theme_gen.py`（扫描浅色声明生成 theme-dark-auto.css）此前是**坏的**：
 *   ① `emit()` 里残留 `continue`（目标是外层 for 循环）→ SyntaxError，脚本一次都跑不起来；
 *   ② GUI 目录按"脚本在仓库根"拼路径，而脚本在 `tools/` 下 → 照文档运行会扫不到任何文件，
 *      生成一个只剩表头的空覆盖层（把交付文件**静默清空**）；
 *   ③ 生成物里带着 Vue SFC 的 `:deep(...)`：普通 .css 里它是**无效选择器，整条规则被丢弃**，
 *      实测旧产物有 **93 条**这样的死规则（`.ai-report-md :deep(code)` 等）→
 *      "AI 报告 / v-html 内容"的暗色适配其实一直没生效。
 *
 * 这些失效方式都是**静默**的（不报错、不白屏，只是某些区域在暗色下配色不对），只能靠护栏拦。
 * 本文件钉住三条：不产出无效选择器、排除项必须在手工层有兜底、文件结构完好。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const AUTO = readFileSync(p('../src/theme/theme-dark-auto.css'), 'utf8');
const HAND = readFileSync(p('../src/theme/theme-dark.css'), 'utf8');

// ───────────────── ① 生成物里不得有 Vue 作用域伪类（普通 CSS 里无效） ─────────────────

test('theme-dark-auto.css 不得含 :deep() / ::v-deep / :slotted()（无效选择器 → 规则被丢弃）', () => {
  const hits = AUTO.match(/[^\n]*(:deep\(|::?v-deep|:slotted\()[^\n]*/g) || [];
  assert.equal(hits.length, 0,
    `生成物里有 ${hits.length} 条 Vue 作用域伪类选择器（普通 CSS 里整条规则会被浏览器丢弃）：\n` +
    hits.slice(0, 5).join('\n') +
    '\n请在 tools/tools_dark_theme_gen.py 的 strip_vue_scoped_pseudo 里剥离后重新生成。');
});

// ───────────────── ② 被排除的语义选择器必须在手工层有兜底 ─────────────────

test('排除项成对：自动层不输出语义标记类，手工层必须给出暗色规则', () => {
  // 这些类**不是浅色底**（同色系语义底 / 彩色底上的白点），按值映射必然出错，
  // 因此在生成器里被 EXCLUDE_SELECTOR_RE 排除；排除后必须有手工兜底，否则暗色下彻底没适配。
  const pairs: [string, string][] = [
    ['row-mark-high', '高权限账号行标记底色'],
    ['row-mark-low', '低权限账号行标记底色'],
    ['vuln-list-tab-capsule', '漏洞列表"编辑中"琥珀胶囊'],
    // 2026-10-19 补：源色从浅蓝改成饱和蓝渐变后，自动层不再改写它 ⇒ 四个结果胶囊里它成了异类
    ['node-badge-edit', '"编辑中任务"胶囊（与 scan/ca/ai 三个结果胶囊同款暗色渐变）'],
  ];
  for (const [cls, desc] of pairs) {
    assert.ok(!new RegExp(`data-tss-base=dark\\]\\s+\\.${cls}\\s*[,{]`).test(AUTO),
      `自动层不应输出 .${cls}（${desc}）—— 应由手工层负责，且生成器里已排除`);
    assert.ok(new RegExp(`\\.${cls}\\b`).test(HAND),
      `手工层 theme-dark.css 缺少 .${cls}（${desc}）的暗色规则：被自动层排除又没人兜底 = 暗色下没样式`);
  }
  // 激活页签上的白色圆点：按值映射会被压成面板底色（白点压蓝底 → 看不见），必须手工保持白色
  assert.ok(/\.vuln-list-nav-tab\.vuln-list-active \.vuln-list-tab-capsule-dot\s*\{[^}]*background:\s*#ffffff/.test(HAND),
    '手工层必须保留"激活页签上的白点"为白色');
});

// ───────────────── ③ 本次新增组件（设置页操作栏）在暗色层有覆盖 ─────────────────

test('新增浅色组件在暗色层有覆盖（设置页操作栏）', () => {
  assert.ok(/html\[data-tss-base=dark\] \.settings-action-bar\s*\{/.test(AUTO),
    '自动层缺少 .settings-action-bar 的暗色覆盖（浅色底 #fff 未映射）');
  // 手工层补充"状态点文字色"（灰/琥珀在暗色下需要提亮）
  assert.ok(/html\[data-tss-base='dark'\] \.settings-action-bar-status\.is-dirty/.test(HAND),
    '手工层缺少 .settings-action-bar-status.is-dirty 的暗色文字色');
});

// ───────────────── ④ 文件结构完好（防手工/生成出错） ─────────────────

test('theme-dark-auto.css 结构完好：括号平衡、无空规则、无未替换占位', () => {
  assert.equal((AUTO.match(/\{/g) || []).length, (AUTO.match(/\}/g) || []).length, '花括号不平衡');
  assert.equal((AUTO.match(/\{\s*\}/g) || []).length, 0, '存在空规则块');
  // 生成器只写这两类选择器前缀；出现别的多半是拼接出错
  const badSel = (AUTO.match(/^[^\s{][^{]*\{/gm) || [])
    .map((s) => s.trim())
    .filter((s) => !/^html\[data-tss-base=dark\]/.test(s) && !s.startsWith('/*'));
  assert.deepEqual(badSel, [], `出现了非预期的选择器（生成器只应写 html[data-tss-base=dark] 前缀）：\n${badSel.slice(0, 5).join('\n')}`);
});
