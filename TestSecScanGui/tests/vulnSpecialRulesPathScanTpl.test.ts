/**
 * 专项漏洞规则「目录扫描模版 ID 可编辑」护栏（2026-09-17）
 *
 * 需求原文：「这个ID可以在 专项漏洞规则 里面设置和修改」——特权漏洞「目录扫描探测」
 * （控制器 poc/cn/yaml/vuln-000016.yaml）通过专项规则里的 **PathScanTplId**（目录扫描模版编号，
 * 默认 1 = 内置全量目录扫描模版）决定用哪份目录字典，用户必须能在这个面板里直接改。
 *
 * 面板的表格是"键值对行 → 列"动态渲染的，原先**只有 keyword 一列可内联编辑**（其余列只读 span），
 * 所以 PathScanTplId 若不做处理会变成"看得见、改不了"——不报错但功能缺失，故用断言钉住。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const src = readFileSync(p('../src/components/subcomponent/VulnList/VulnSpecialRules.vue'), 'utf8');
const template = src.slice(0, src.indexOf('<script setup'));

test('PathScanTplId 列可内联编辑（不是只读文本）', () => {
  // 可编辑列的判定函数里必须包含 PathScanTplId（目录扫描绑定）与 exclude（命中排除条件）
  assert.ok(/SPECIAL_EDITABLE_COLS\s*=\s*\[[^\]]*'PathScanTplId'/.test(src),
    '未把 PathScanTplId 纳入可编辑列 —— 该列会渲染成只读 span，用户改不了目录扫描模版绑定');
  assert.ok(/SPECIAL_EDITABLE_COLS\s*=\s*\[[^\]]*'exclude'/.test(src),
    '未把 exclude 纳入可编辑列 —— 命中排除条件只能去顶部文本框改，容易被忽略');

  // 单元格必须走统一的判定函数（否则 keyword 之外仍写死只读）：
  // 单值走 <input>、多值（关键字/正则含换行）走 <textarea>，两条分支都要用该函数
  const editableUses = template.match(/isEditableSpecialCol\(col, row\)/g) || [];
  assert.ok(editableUses.length >= 2,
    `单元格未全部使用 isEditableSpecialCol(col, row) 判定可编辑性（实际 ${editableUses.length} 处）`);
  assert.ok(/function isEditableSpecialCol\s*\(/.test(src), '缺少 isEditableSpecialCol 实现');
  assert.ok(/SPECIAL_EDITABLE_COLS\.includes\(col\)/.test(src),
    'isEditableSpecialCol 未回落到 SPECIAL_EDITABLE_COLS（新增列不生效）');

  // 多值单元格必须用 textarea：<input> 会吞掉换行，导致"多关键字粘连"且编辑即损坏
  assert.ok(/<textarea[^>]*vsr-cell-multiline/.test(template) && /includes\('\\n'\)/.test(template),
    '多值规则单元格未使用 textarea —— 多关键字会被 input 吞掉换行后就地损坏');

  // 原有关键字列行为不能被破坏
  assert.ok(/col === 'keyword'/.test(src) && /row\?\.match \|\| 'keyword'/.test(src),
    'keyword 列的既有可编辑条件被改动');
});

test('面板文案说明该 ID 的含义（目录扫描模版 ID，1=内置全量）', () => {
  assert.ok(/PathScanTplId/.test(template), '面板未向用户暴露 PathScanTplId 这一项');
  // i18n 迁移后（2026-09-18）中文文案移进语言文件：断言改为「引用语言键 + 键的中文值含要点」，
  // 语义要求不变（用户必须能从提示里知道这个 ID 是什么、1 代表内置全量）。
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const cnOf = (k: string) => k.split('.').reduce<any>((a, x) => (a ? a[x] : undefined), cn);
  assert.ok(/VulnSpecial\.Ph\.PathScanTplId/.test(template),
    '面板未引用 PathScanTplId 的说明文案键（VulnSpecial.Ph.PathScanTplId）');
  const hint = String(cnOf('VulnSpecial.Ph.PathScanTplId') || '') + String(cnOf('VulnSpecial.Ph.PathScanTplIdHint') || '');
  assert.ok(/目录扫描/.test(hint) && /内置全量/.test(hint),
    '面板缺少「目录扫描模版 ID / 1=内置全量目录扫描模版」的说明，用户不知道填什么');
  assert.ok(/placeholder="col === 'PathScanTplId'/.test(template),
    'PathScanTplId 输入框缺少占位提示');
});
