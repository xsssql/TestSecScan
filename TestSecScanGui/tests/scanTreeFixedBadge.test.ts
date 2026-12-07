/**
 * 扫描结果树「已修复」胶囊护栏（2026-10-15）
 *
 * 用户口径（原话）：
 *   "扫描结果> 左侧的树形框上 如果是 已修复那种漏洞 需要在 POC扫描 就是这个胶囊样式 … 的后面
 *    添加一个胶囊样式 为已修复"
 *
 * 这条改动**不会报错**，只会"看不出来"，所以必须靠源码级护栏把三件事钉住（GUI 无组件测试框架，
 * 与 tests/i18nGuards.test.ts 同一范式：读源码断言，构建期拦住回归）：
 *  ① 胶囊的**位置**：在 URL 徽标行里必须排在来源标签（POC扫描）之后、AI 验证标签之前
 *    —— 顺序错了用户就看不到"POC扫描 → 已修复"这个连读语义；
 *  ② 判据**口径**：必须只认控制器回写的 `CurrentRank='fixed'`（树里 URL 条目带 currentRank），
 *    不得在 GUI 侧另起一套状态推导（口径分叉就会出现"树里有胶囊、统计里没算"）；
 *  ③ **文案**：中英双语键都必须存在（漏补英文包的后果是英文界面显示中文或原始 key，
 *    见 CLAUDE.md 3.184 / 2.14 的四端语言包约定），且有暗色配色覆盖。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const treeVue = read('../src/components/subcomponent/ScanResult/ScanTreePanel.vue');
const darkCss = read('../src/theme/theme-dark-auto.css');
const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
const en = JSON.parse(read('../GuiConfig/language/en.json'));

/** URL 徽标行（url-src-line）里的 span 顺序索引 */
function badgeOrder(): { src: number; fixed: number; aiVerify: number; aiTest: number } {
  const line = treeVue.slice(treeVue.indexOf('class="url-src-line"'));
  const end = line.indexOf('</div>');
  const seg = line.slice(0, end > 0 ? end : 2000);
  const at = (needle: string) => {
    const i = seg.indexOf(needle);
    assert.notEqual(i, -1, `URL 徽标行里找不到 ${needle}`);
    return i;
  };
  return {
    src: at('urlSourceTagClass('),
    fixed: at('isFixedUrl(urlData)'),
    aiVerify: at('aiVerifyTagClass('),
    aiTest: at('aiTestTagClass('),
  };
}

test('① 已修复胶囊排在「POC扫描」之后、AI 验证标签之前', () => {
  const o = badgeOrder();
  assert.ok(o.src < o.fixed, `来源标签应在已修复胶囊之前（src=${o.src} fixed=${o.fixed}）`);
  assert.ok(o.fixed < o.aiVerify, `已修复胶囊应在 AI 验证标签之前（fixed=${o.fixed} ai=${o.aiVerify}）`);
  assert.ok(o.fixed < o.aiTest, '已修复胶囊应在 AI 测试策略标签之前');
  // 胶囊本体：src-badge + src-fixed 两个 class，文案走 srcTagText('fixed')（i18n 表驱动）
  assert.match(treeVue, /class="src-badge src-fixed"[^>]*>\{\{ srcTagText\('fixed'\) \}\}/,
    '胶囊必须复用 .src-badge 基础样式 + .src-fixed 配色，文案取 srcTagText(\'fixed\')');
});

test('② 判据只认控制器的 fixed 状态（不在 GUI 侧另起口径）', () => {
  // 短代码 → i18n key / class 两张表都要有 fixed
  assert.match(treeVue, /fixed:\s*'WebScanResult\.SrcTagFixed'/, 'SRC_I18N_KEY 缺 fixed 映射');
  assert.match(treeVue, /fixed:\s*'src-fixed'/, 'SRC_CLASS 缺 fixed 映射');
  // isFixedUrl 读 currentRank（树构建时 = CurrentRank || Rank），并做归一
  assert.match(treeVue, /const isFixedUrl = \(urlData: any\): boolean => \{[\s\S]{0,400}?currentRank[\s\S]{0,200}?\}/,
    'isFixedUrl 必须读 urlData.currentRank（控制器回写状态），不得自行推导');
  assert.match(treeVue, /=== 'fixed'/, 'isFixedUrl 必须以固定短代码 fixed 判定');
  // 每份 URL 条目都带 currentRank —— 由 ScanResult.vue 的树构建填充（口径唯一来源）
  const scanResult = read('../src/components/ScanResult.vue');
  assert.match(scanResult, /currentRank:\s*v\.CurrentRank \|\| v\.Rank/, '树构建未填 currentRank：胶囊永远不会出现');
});

test('③ 中英双语键齐备（英文包无中文）+ 暗色配色覆盖', () => {
  for (const [name, pack] of [['cn', cn], ['en', en]] as const) {
    const w = (pack as any).WebScanResult || {};
    assert.ok(w.SrcTagFixed, `${name}.json 缺 WebScanResult.SrcTagFixed`);
    assert.ok(w.SrcTagFixedTip, `${name}.json 缺 WebScanResult.SrcTagFixedTip`);
    assert.ok(!/\{[^}]+\}/.test(w.SrcTagFixed), `${name} 的胶囊文案不应含占位符（宽度受限的短标签）`);
  }
  assert.equal(cn.WebScanResult.SrcTagFixed, '已修复');
  assert.equal(en.WebScanResult.SrcTagFixed, 'Fixed');
  assert.ok(!/[\u4e00-\u9fa5]/.test(en.WebScanResult.SrcTagFixed + en.WebScanResult.SrcTagFixedTip),
    '英文包不得残留中文');
  // 浅色配色在组件内、暗色覆盖在主题文件（缺暗色会让胶囊在暗色下变成浅底刺眼块）
  assert.match(treeVue, /\.src-fixed\s*\{[^}]*#059669/, '组件内缺 .src-fixed 浅色配色');
  assert.match(darkCss, /\[data-tss-base=dark\]\s*\.src-fixed\s*\{[^}]*!important/, 'theme-dark-auto.css 缺 .src-fixed 暗色覆盖');
});
