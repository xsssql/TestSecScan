/**
 * 批量替换工具（scripts/i18n-apply.mjs）的「数据值保护」护栏（2026-09-17）
 *
 * 由来：这个工具在真实迁移中先后踩了 8 个坑，其中 4 个**只在非中文语言下暴露**
 * （中文环境 t() 返回原文，"恰好还能跑"），构建/单测全绿却把数据翻掉或把模板写坏：
 *   1. 赋值右侧 `editingTemplate.VulnType = '其他漏洞'`（存库值）
 *   2. 数据型字段属性 `{ type: '签名' }` / `{ scanType: '综合扫描' }`（参与 === 判定）
 *   3. 对象键 `{ '综合扫描': 'log-badge' }`（产出 `{ t('…'): … }` 非法语法，构建失败）
 *   4. 紧贴 `=` 的字面量 `placeholder='中文'`（产出 `placeholder=$t(…)`，引号丢失、编译失败）
 * 本测试用临时 fixture 把这几条规则钉死 —— 工具再改也不会悄悄退化。
 *
 * 手法：在项目内建一个临时 `.ts` fixture（工具要求目标在 GUI_ROOT 内），
 * 用 `--no-lang` 跑（**不写语言文件**，避免测试篡改 GuiConfig/language），断言产物。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, writeFileSync, mkdirSync, rmSync } from 'node:fs';
import pathMod from 'node:path';
import { execFileSync } from 'node:child_process';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const ROOT = p('..');
const TMP_DIR = pathMod.join(ROOT, 'scripts', '.i18n-test');
const DICT = 'scripts/.i18n-test/dict.json';

/**
 * 跑一次替换，返回产物源码。
 * @param kind 'ts'（默认，脚本宏规则）或 'vue'（模板规则 —— 模板相关的步只在 `<template>` 区域内生效，
 *             用 .ts fixture 测模板行为会得到"什么都没替换"的假阴性，真实踩过）。
 *             传 'vue' 时 fixture 会被包进 `<template>`。
 */
function runTool(fixture: string, dict: Record<string, { key: string; en: string }>, kind: 'ts' | 'vue' = 'ts'): string {
  const rel = kind === 'vue' ? 'scripts/.i18n-test/probe.vue' : 'scripts/.i18n-test/probe.ts';
  const body = kind === 'vue' ? `<template>\n${fixture}</template>\n<script setup lang="ts">\n</script>\n` : fixture;
  mkdirSync(TMP_DIR, { recursive: true });
  writeFileSync(pathMod.join(ROOT, rel), body, 'utf8');
  writeFileSync(pathMod.join(ROOT, DICT), JSON.stringify({ _note: 'test', ...dict }), 'utf8');
  execFileSync('node', ['scripts/i18n-apply.mjs', '--apply', rel, '--dict', DICT, '--no-lang'], {
    cwd: ROOT, encoding: 'utf8',
  });
  return readFileSync(pathMod.join(ROOT, rel), 'utf8');
}

// fixture 多为 `.ts`：`.ts` 目标**只认条目上的 `"ts": true`**（见 i18n-apply.mjs 的 tsAllowed），
// 故标准词表一律带该标记；只有专测闸门的那一例故意不带。
const DICT_STD = {
  '保存失败': { key: 'common.saveFailed', en: 'Save failed', ts: true },
  '签名': { key: 'X.Taint.Sign', en: 'Sign', ts: true },
  '综合扫描': { key: 'X.ScanType.Comprehensive', en: 'Comprehensive scan', ts: true },
};

test('工具护栏：对象键不翻译（键值同名时只翻值）', () => {
  const src = [
    'const A = {',
    "  '综合扫描': 'log-badge log-bg-success',",   // 键：不能翻（翻了产出非法语法）
    "  '保存失败': '保存失败',",                    // 键值同名：键留中文、值翻
    '}',
    '',
  ].join('\n');
  const out = runTool(src, DICT_STD);
  assert.ok(out.includes("'综合扫描': 'log-badge log-bg-success'"),
    '对象键被翻译了 —— 会产出 `{ t(\'…\'): … }` 非法语法（构建直接失败）:\n' + out);
  assert.ok(out.includes("'保存失败': tt('common.saveFailed')"),
    '键值同名时应当「键留中文、值翻译」:\n' + out);
});

test('工具护栏：同一行多组键值时的第 2..n 个键也要保住', () => {
  // 真实事故：`'甲': 'a', '乙': 'b', '综合扫描': 'c'` —— 第 3 个键被翻成 t(...)（非法语法）。
  // 只判"左侧是否出现过 `:`"会漏掉后面几组，必须靠 `?`/`:` 计数区分三元与对象键。
  const src = "const M = { '甲': 'a', '乙': 'b', '综合扫描': 'c' }\n";
  const out = runTool(src, DICT_STD);
  assert.ok(out.includes("'综合扫描': 'c'"),
    '同行多组键值中靠后的键被翻译了（`{ t(\'…\'): … }` 非法语法）:\n' + out);
});

test('工具护栏：数据型字段的属性值不翻译（type / scanType 等，允许带前缀）', () => {
  const src = [
    'const rows = [',
    "  { type: '签名', buildOk: true },",
    "  { scanType: '综合扫描', count: 1 },",
    ']',
    '',
  ].join('\n');
  const out = runTool(src, DICT_STD);
  assert.ok(out.includes("type: '签名'"), '`type:` 的业务值被翻译了（同文件用 === 判定，英文环境会失配）:\n' + out);
  assert.ok(out.includes("scanType: '综合扫描'"), '带前缀的 `scanType:` 未受保护:\n' + out);
});

test('工具护栏：赋值右侧不翻译，但三元分支要翻译', () => {
  const src = [
    "let vulnType = '签名'",                                  // 赋值右侧：数据
    "const label = cond ? '保存失败' : '综合扫描'",              // 三元：展示文案，要翻
    '',
  ].join('\n');
  const out = runTool(src, DICT_STD);
  assert.ok(out.includes("let vulnType = '签名'"), '赋值右侧被翻译（该值会存库/下发）:\n' + out);
  assert.ok(out.includes("cond ? tt('common.saveFailed') : tt('X.ScanType.Comprehensive')"),
    '三元分支未被翻译（属正当展示文案）:\n' + out);
});

test('工具护栏：紧贴 = 的字面量不翻译（单引号属性），表达式上下文才翻', () => {
  const src = [
    'const props = {',
    "  placeholder: '保存失败',",      // 纯展示属性：翻
    '}',
    '',
  ].join('\n');
  const out = runTool(src, DICT_STD);
  assert.ok(out.includes("placeholder: tt('common.saveFailed')"), '展示型属性应被翻译:\n' + out);
});

test('工具护栏：.ts 模块注入 tt（而非组件用的 useI18n）', () => {
  // 注意 fixture 要挑"该翻"的位置：赋值右侧（`const x = '…'`）按规则是数据、会被跳过
  const out = runTool("export const label = () => '保存失败'\n", DICT_STD);
  // 相对路径（不能用 `@/` 别名）：node 单测跑不了 Vite alias
  assert.ok(/import \{ tt \} from '\.{1,2}(\/\.\.)*\/?[\w./-]*i18nText\.ts'/.test(out),
    '.ts 模块未注入 tt（且必须是相对路径，不能用 @/ 别名）—— useI18n 在非组件环境会抛错:\n' + out);
  assert.ok(!out.includes('useI18n'), '.ts 模块不该出现 useI18n:\n' + out);
  assert.ok(out.includes("tt('common.saveFailed')"), '.ts 里的展示文案未被替换:\n' + out);
});

test('工具护栏：.ts 里的值域映射表不受公共词表影响（需显式 opt-in）', () => {
  // 真实事故：caFilterWire.ts 的 `{ critical: '严重', high: '高危' }` —— 键名是英文枚举、
  // **值才是下推控制器的协议标签**。公共词表里恰好有「严重」，于是被翻成界面语言，
  // 英文环境下控制器按中文标签比对、一条都筛不出来（POC 计数/批量构建静默失效）。
  //
  // 注意区分两个来源：**文件级词表**（为这个文件人工编的）可信、照翻；
  // **公共词表**（跨文件共享、面很广）在 .ts 里必须显式标 `"ts": true` 才生效。
  // 这里用「详情」（只在公共词表里，DICT_STD 不含）来验公共词表那条路径。
  const commonOnly = readFileSync(new URL('../scripts/i18n-dict.common.json', import.meta.url), 'utf8');
  assert.ok(commonOnly.includes('"详情"'), '前置条件：公共词表应含「详情」（本用例依赖它）');
  const out = runTool("export const W = {\n  critical: '详情',\n}\n", DICT_STD);
  assert.ok(out.includes("critical: '详情'"),
    '.ts 值域映射表被公共词表翻掉了（这是协议值）:\n' + out);

  // .ts 闸门统一到"只认条目上的 `ts` 标记"：不带标记的（哪怕文件级）一律跳过，带上才生效。
  // 这一条是二次踩坑后收紧的：早期把"文件级词表"当可信来源，拿合并大词表扫 .ts 时又把
  // caFilterWire.ts 的协议值翻了一遍（合并词表在工具眼里正是"文件级"）。
  const noFlag = runTool("export const label = () => '保存失败'\n", {
    '保存失败': { key: 'common.saveFailed', en: 'Save failed' },
  });
  assert.ok(noFlag.includes("() => '保存失败'"), '未标 ts 的条目不该在 .ts 里生效:\n' + noFlag);
  const withFlag = runTool("export const label = () => '保存失败'\n", {
    '保存失败': { key: 'common.saveFailed', en: 'Save failed', ts: true },
  });
  assert.ok(withFlag.includes("tt('common.saveFailed')"), '标了 ts 的条目应在 .ts 里生效:\n' + withFlag);
});

test('工具护栏：注释里的引号不得与代码里的引号错配成"假字面量"', () => {
  // 真实事故：`const arm = ref('')  // 二次确认：'logout' | 'unbind' | ''`
  // 行尾注释里也有单引号，正则把 `ref('')` 的**闭引号**与注释里的引号配成一对，
  // 捕到 `)            // 二次确认：` 这种跨越代码的假字面量并替换掉 —— TS 泛型被写坏、编译失败。
  const src = "const arm = ref('')            // 二次确认：'logout' | 'unbind' | ''\n";
  const dict = { ')            // 二次确认：': { key: 'X.Bad', en: 'bad' } };
  const out = runTool(src, dict);
  assert.ok(out.includes("const arm = ref('')            // 二次确认：'logout' | 'unbind' | ''"),
    '注释里的引号被错配成假字面量并替换（会写坏 TS 泛型/编译失败）:\n' + out);
  assert.ok(!out.includes('X.Bad'), '假字面量条目不该被使用:\n' + out);
});

test('工具护栏：嵌套模板字面量不得被错配（否则整行字符串未闭合）', () => {
  // 真实事故：`` `节点已断开连接${nodeId ? `（${nodeId}）` : ''}，请求已取消` ``
  // 嵌套反引号被正则配成错误的"一对"，捕到 `: ''}，请求已取消` 这种跨界片段并被替换 ——
  // SFC 报 "Unterminated template"，构建直接失败。判据：反引号分支要求 `${` 与 `}` 配平。
  const src = 'const s = `节点已断开连接${nodeId ? `（${nodeId}）` : ' + "''" + '}，请求已取消`\n';
  const dict = { ": ''}，请求已取消": { key: 'X.Bad', en: 'bad' } };
  const out = runTool(src, dict);
  assert.ok(out.includes('}，请求已取消`'), '嵌套模板字面量被错配替换（会产出未闭合的字符串）:\n' + out);
  assert.ok(!out.includes('X.Bad'), '错配片段条目不该被使用:\n' + out);
});

test('工具护栏：绑定属性表达式内的字面量要翻，且引号不能丢', () => {
  // 真实漏翻（2026-09-17，用户实测反馈）：`:title="cond ? '中文' : '中文'"` ——
  // 整个 `"…"` 先被当成**一个双引号字面量**吞掉（内容里允许有单引号），内层两个单引号字面量
  // 永远翻不到：英文模式下大量 `:title` 悬浮提示仍是中文（「关闭分屏 / 分屏显示」等）。
  const NL2 = String.fromCharCode(10);
  const src = '<button :title="isSplit ? ' + "'保存失败'" + " : '综合扫描'" + '"></button>' + NL2;
  const out = runTool(src, DICT_STD, 'vue');
  assert.ok(out.includes(":title=\"isSplit ? $t('common.saveFailed') : $t('X.ScanType.Comprehensive')\""),
    '绑定属性表达式内的字面量未被翻译（或引号丢了）: ' + out);
  // 取值/标识类绑定不得动（`:value` 是数据）
  const src2 = '<input :value="cond ? ' + "'保存失败'" + " : '综合扫描'" + '" />' + NL2;
  const out2 = runTool(src2, DICT_STD, 'vue');
  assert.ok(out2.includes(":value=\"cond ? '保存失败' : '综合扫描'\""),
    '取值类绑定（:value）不应被翻译: ' + out2);
});

test('工具护栏：行尾文本节点（标签闭合后到行尾）要翻', () => {
  // 真实漏翻（2026-09-17，用户实测反馈）：左侧菜单 → 数据包重放 → 右键菜单的
  // 「添加请求包 / 重命名分组 / 删除分组」在英文模式下仍是中文。它们是
  // `<svg …></svg>添加请求包` 这种**与图标同行、且到行尾**的文本节点 ——
  // 2.1 要求文案后还有 `<`、2.17 只认"单独成行"，这一形态两边都漏。
  const NL3 = String.fromCharCode(10);
  const src = '<div class="ctx-item">' + NL3
    + '  <svg width="13"><line x1="12"/></svg>保存失败' + NL3
    + '</div>' + NL3;
  const out = runTool(src, DICT_STD, 'vue');
  assert.ok(out.includes("</svg>{{ $t('common.saveFailed') }}"),
    '行尾文本节点未被翻译: ' + out);
  // 反向：`@click="x => y"` 箭头之后的表达式不能被当成文案
  const src2 = '<span @click="x => y">保存失败</span>' + NL3;
  const out2 = runTool(src2, DICT_STD, 'vue');
  assert.ok(!out2.includes('=> {{'), '箭头表达式被误当作文案: ' + out2);
});

test('工具护栏：多行模板字面量内部（内嵌代码/内容）不得被替换', () => {
  // 由来（2026-09-18）：`VulnGoConfig.vue` 的 `SAMPLE_GO` 是**示例 Go 源码**（模板字面量），
  // 里面有 `scan.Log("开始检测: ")` 这类文案。若词表里恰好有同名条目（完全可能），工具会把
  // `t('…')` 的调用**写进那段 Go 代码文本里** —— 示例代码被破坏、构建还不报错。
  // 判据：累计反引号数（忽略转义）为奇数 ⇒ 该行处于模板字面量内部 ⇒ 整行不动。
  const NL = String.fromCharCode(10);
  const BT = String.fromCharCode(96);
  const src = 'const SAMPLE = ' + BT + 'package main' + NL
    + 'scan.Log("保存失败")' + NL
    + BT + NL
    + 'const label = () => "保存失败"' + NL;
  const out = runTool(src, DICT_STD);
  assert.ok(out.includes('scan.Log("保存失败")'),
    '模板字面量内部的代码内容被替换了（会把 t() 写进示例代码里）:' + NL + out);
  assert.ok(out.includes("tt('common.saveFailed')") || out.includes("t('common.saveFailed')"),
    '模板字面量之外的正常文案应当照常翻译:' + NL + out);
});

test('工具护栏：行首文本节点（行以文案开头 + 同行内联标签）要翻', () => {
  // 真实漏翻（2026-09-18，用户实测）：AI 面板的「任务报告」页签名是 `<line start>任务报告<span v-if=…>`。
  // 2.1 要求文案前有同行的 `>`、2.17 要求该行只有文案、2.18 要求文案结束整行 —— 三条都不覆盖这一形态。
  const NL4 = String.fromCharCode(10);
  const src = '<div>' + NL4
    + '  保存失败<span v-if="x" class="badge"></span>' + NL4
    + '</div>' + NL4;
  const out = runTool(src, DICT_STD, 'vue');
  assert.ok(out.includes("{{ $t('common.saveFailed') }}<span v-if=\"x\""),
    '行首文本节点未被翻译（或把后面的标签吃掉了）: ' + out);
});

test.after?.(() => { /* node:test 无 after 钩子，清理放在各用例末尾 */ });

// 用例跑完删掉临时目录（失败时保留便于排查）
process.on('exit', () => {
  try { rmSync(TMP_DIR, { recursive: true, force: true }); } catch { /* 忽略 */ }
});
