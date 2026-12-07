/**
 * tests/vulnDeleteWiring.test.ts —— 「POC模板列表：删除漏洞 / 批量删除」接线护栏（2026-10-23 新增）
 *
 * 真实缺陷：`deleteVuln()` 只在前端数组里 filter，`batchDelete()` 发的是控制器**不存在**的
 * `batchDelete` 指令；点删除后重新搜索，POC 原样回来。这类"看起来删了"的问题单测/build/
 * 语言包护栏都不会红，必须做源码级接线断言：
 *   - 两个入口都必须发 `DeleteVuln`（单条/全选口径都走同一指令）；
 *   - 必须处理 `DeleteVulnResult` 并按 `deletedIdes` 真正移除；
 *   - 验证漏洞必须识别 `ErrorCode` 且失败时不改状态；
 *   - 相关文案键中英齐备（漏一端 = 英文模式显示键名）。
 *
 * 断言前先剥注释（工作区约定：注释里的示例会自我误伤）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

const vulnListSrc = readFileSync(p('../src/components/VulnList.vue'), 'utf8');
const scanResultSrc = readFileSync(p('../src/components/ScanResult.vue'), 'utf8');
const cnPack = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
const enPack = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));

const stripJsComments = (s: string): string =>
    s.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
        .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length));

const vulnSrc = stripJsComments(vulnListSrc);
const scanSrc = stripJsComments(scanResultSrc);

/** 取函数体（支持 `function name(...) {}` 与 `const name = (...) => {}`），大括号配平。 */
function fnBody(src: string, name: string): string {
    let start = src.indexOf(`function ${name}`);
    if (start < 0) start = src.indexOf(`const ${name} = `);
    assert.ok(start >= 0, `未找到函数 ${name}`);
    const brace = src.indexOf('{', start);
    let depth = 0;
    for (let i = brace; i < src.length; i++) {
        if (src[i] === '{') depth++;
        else if (src[i] === '}') {
            depth--;
            if (depth === 0) return src.slice(brace, i + 1);
        }
    }
    throw new Error(`函数 ${name} 大括号不配平`);
}

/** 按键路径取语言包叶子值（'VulnList.Confirm.DeleteVuln'） */
function packValue(pack: any, key: string): string {
    return key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack);
}

test('单条删除必须发控制器 DeleteVuln 指令（不得只在前端 filter）', () => {
    const body = fnBody(vulnSrc, 'deleteVuln');
    assert.match(body, /CommandA:\s*'DeleteVuln'/, 'deleteVuln 未发送 DeleteVuln 指令 —— 磁盘/数据库/节点都不会删');
    assert.match(body, /VulnIdes:\s*\[VulnIde\]/, '单条删除应把 VulnIde 放进 VulnIdes 清单');
    assert.match(body, /endEditVuln\(\s*VulnIde\s*\)/, '删除正在编辑的那一条后必须退出编辑态');
});

test('批量删除必须发 DeleteVuln + 全选过滤条件（跨页），不得再发不存在的 batchDelete', () => {
    const body = fnBody(vulnSrc, 'batchDelete');
    assert.match(body, /CommandA:\s*'DeleteVuln'/, 'batchDelete 未发送 DeleteVuln 指令');
    assert.match(body, /SelectAll/, '批量删除必须带 SelectAll（全选口径交给控制器解析）');
    assert.match(body, /SelectionHistory/, '批量删除必须带 SelectionHistory（多维勾选快照）');
    assert.ok(!/CommandA:\s*["']batchDelete["']/.test(vulnSrc), '前端仍在发送控制器不存在的 batchDelete 指令');
});

test('必须处理 DeleteVulnResult 并按 deletedIdes 真正移除行', () => {
    assert.match(vulnSrc, /case\s+'DeleteVulnResult'/, '未处理 DeleteVulnResult —— 删除成功后界面不会移除');
    assert.match(vulnSrc, /deletedIdes/, 'DeleteVulnResult 必须读取 deletedIdes');
    assert.match(vulnSrc, /filter\(\(v:\s*any\)\s*=>\s*!delSet\.has\(v\.VulnIde\)\)/, '未按 deletedIdes 真正过滤列表');
    assert.match(vulnSrc, /refreshChildTemplateList\(\)/, '删除后必须刷新漏洞模版计数');
});

test('验证漏洞：ErrorCode 非空时不得改状态，且必须给出失败提示', () => {
    const body = fnBody(scanSrc, 'handleVerifyVulnResult');
    assert.match(body, /result\.ErrorCode/, '未识别 ErrorCode —— 失败会被当成"已修复"');
    assert.match(body, /VerifyErrorPocMissing/, '缺少"POC 已删除"提示分支');
    assert.match(body, /VerifyErrorNoNode/, '缺少"无在线节点"提示分支');
    // 错误分支必须在更新 rank 之前 return
    const errIdx = body.indexOf('if (result.ErrorCode)');
    const rankIdx = body.indexOf('v.currentRank = result.Rank');
    assert.ok(errIdx >= 0 && rankIdx > errIdx, 'ErrorCode 分支必须先于状态更新并 return');
    assert.match(scanSrc, /VerifyTimeout/, '缺少验证超时保险（异常时按钮会永久置灰）');
});

test('相关文案键中英齐备且占位符一致', () => {
    for (const key of [
        'VulnList.Confirm.DeleteVuln',
        'VulnList.Confirm.DeleteVulnBatch',
        'VulnList.Alert.DeleteVulnDone',
        'VulnList.Alert.DeleteVulnPartial',
        'VulnList.Alert.DeleteVulnTasksResumed',
        'ScanResult.Alert.VerifyErrorPocMissing',
        'ScanResult.Alert.VerifyErrorNoNode',
        'ScanResult.Alert.VerifyTimeout',
        'ScanResult.Alert.VerifyHit',
        'ScanResult.Alert.VerifyFixed'
    ]) {
        const cn = packValue(cnPack, key);
        const en = packValue(enPack, key);
        assert.equal(typeof cn, 'string', `cn 缺少文案键 ${key}`);
        assert.equal(typeof en, 'string', `en 缺少文案键 ${key}`);
        const placeholders = (s: string) => (s.match(/\{[a-zA-Z0-9_]+\}/g) || []).sort().join(',');
        assert.equal(placeholders(cn), placeholders(en), `${key} 中英占位符不一致`);
        assert.ok(!/[\u4e00-\u9fa5]/.test(en), `en 包 ${key} 残留中文`);
    }
});
