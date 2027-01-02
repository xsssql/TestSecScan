// apiAuthAdminBadge.test.ts —— 内置 admin 权限组「全部权限」徽标守护（2026-12-31）
//
// 由来（用户实测反馈）：
//   「设置 > API 设置 > 权限组」列表里内置 admin 行权限码列显示 "-"、数量 0，
//   看起来像"什么权限都没有"。实际控制器侧 admin 走**角色名短路**
//   （Checker.go：HasRole("admin") 全通过，PermCodes 恒为 "[]"，不需要枚举权限码）。
//
// 本测试的职责：守护「凡展示权限码数量/列表的 UI 位置，内置 admin 一律改显
// 『全部权限』徽标」这一接线不被改回数字 0 —— 纯源码级护栏（行为等价但位置分散，
// 共 4 处：角色表格 chips 区、角色表格数量列、API Key 弹窗角色卡、用户弹窗角色卡）。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const COMP_SRC = readFileSync(
    path.resolve(__dirname, '../src/components/subcomponent/Setting/ApiAuthSetting.vue'),
    'utf8',
);

/** 等长空白剥注释（陷阱 20.13：剥噪声不留行号漂移；本组件模板注释里出现过旧文案） */
function stripComments(src: string): string {
    return src
        .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
        .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
        .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '));
}

const SRC = stripComments(COMP_SRC);

test('isSuperAdminRole 判定口径固定为 isBuiltin===1 && name==="admin"', () => {
    // 判定机制本身被钉死（陷阱十七：断言判定机制，不是结果形态）
    assert.match(
        SRC,
        /isSuperAdminRole\s*=\s*\(r[^)]*\)[^=]*=>\s*r\?\.isBuiltin\s*===\s*1\s*&&\s*r\?\.name\s*===\s*'admin'/,
        'isSuperAdminRole 的判定条件被改动 —— admin 短路语义以控制器 Checker.go 为准，勿改 UI 侧口径',
    );
});

test('4 处权限码展示位全部挂了 admin 徽标分支', () => {
    // 角色表格 chips 区、角色表格数量列、API Key 弹窗角色卡、用户弹窗角色卡
    const n = (SRC.match(/v-if="isSuperAdminRole\(r\)"/g) || []).length;
    assert.equal(n, 4, `应恰好 4 处徽标分支（实际 ${n}）：chips 区 + 数量列 + 两个 key-role-card`);
});

test('数量列/角色卡对 admin 走 v-else，绝不会回落显示数字 0', () => {
    // 数量列：徽标 v-if + 数字 v-else（没有第三种落空形态）
    assert.match(
        SRC,
        /<span v-if="isSuperAdminRole\(r\)" class="aa-tag-muted api-auth-builtin-badge">\{\{ \$t\('ScanSetting\.ApiAuth\.AllPerms'\) \}\}<\/span>\s*\n\s*<span v-else class="aa-count-num">/,
        '权限码数列的 admin 分支/v-else 接线被改动',
    );
    // 角色卡：KeyPermCount 被包进 v-else 分支
    assert.match(
        SRC,
        /<template v-if="isSuperAdminRole\(r\)">\{\{ \$t\('ScanSetting\.ApiAuth\.AllPerms'\) \}\}<\/template>\s*\n\s*<template v-else>\{\{ \$t\('ScanSetting\.ApiAuth\.KeyPermCount'/,
        'key-role-card 的 admin 分支被改动',
    );
});

test('AllPerms 文案键中英双语就位，en 不得是中文', () => {
    const cn = JSON.parse(readFileSync(path.resolve(__dirname, '../GuiConfig/language/cn.json'), 'utf8'));
    const en = JSON.parse(readFileSync(path.resolve(__dirname, '../GuiConfig/language/en.json'), 'utf8'));
    const cnVal = cn?.ScanSetting?.ApiAuth?.AllPerms;
    const enVal = en?.ScanSetting?.ApiAuth?.AllPerms;
    assert.ok(typeof cnVal === 'string' && cnVal.length > 0, 'cn.json 缺 ScanSetting.ApiAuth.AllPerms');
    assert.ok(typeof enVal === 'string' && /^[A-Za-z]/.test(enVal), 'en.json 的 AllPerms 不是英文');
    assert.notEqual(cnVal, enVal, 'en 译文不应与中文相同');
    // 无占位符键：两侧都不允许出现插值占位（防占位符序列不一致的老坑）
    assert.ok(!/[%{]/.test(cnVal) && !/[%{]/.test(enVal), 'AllPerms 不应有占位符');
});
