/**
 * GUI 主进程日志文件护栏（2026-09-21）
 *
 * 为什么必须有：GUI 此前只往控制台打日志，打包给用户后，用户机器上的问题（尤其 F12 控制台里的
 * 报错、主进程异常）事后无从排查。本文件测 `electron/eleMain/guiLog.ts`：
 *   - 日志落盘位置与内容（含 ERROR/WARN 级别与堆栈）；
 *   - `console.error/warn` 包装后一并落盘（既有调用点不用改）；
 *   - 接线护栏：主进程确实调用了 initGuiLog，且窗口创建后挂了渲染进程日志采集。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, mkdtempSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import {
    initGuiLog,
    guiLogInfo,
    guiLogWarn,
    guiLogError,
    guiLogPath,
} from '../electron/eleMain/guiLog.ts';

const root = () => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

async function waitFor(predicate: () => boolean, timeoutMs = 2000): Promise<boolean> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
        if (predicate()) return true;
        await new Promise(r => setTimeout(r, 20));
    }
    return predicate();
}

test('主进程日志写入 <root>/log/gui-system-<日期>.log，且含级别与堆栈', async () => {
    const dir = mkdtempSync(join(tmpdir(), 'guilog-'));
    initGuiLog(dir);

    guiLogInfo('test', 'hello-info');
    guiLogWarn('test', 'hello-warn');
    guiLogError('test', new Error('boom-error'));
    console.error('via-console-wrapper');   // 包装后的 console.error 也要落盘

    const logPath = guiLogPath();
    assert.ok(logPath.startsWith(join(dir, 'log')), '日志应落在 <root>/log 下，实际: ' + logPath);
    // 文件名契约：`<端>-<种类>-<日期>.log`（日志收集按此枚举，改名会让 GUI 日志永远收不到）
    assert.match(logPath, /gui-system-\d{4}-\d{2}-\d{2}\.log$/, '日志文件名应为 gui-system-<日期>.log');

    const ok = await waitFor(() => existsSync(logPath) && readFileSync(logPath, 'utf8').includes('via-console-wrapper'));
    assert.ok(ok, '日志内容未及时落盘: ' + logPath);

    const text = readFileSync(logPath, 'utf8');
    assert.ok(text.includes('[INFO] [test] hello-info'), '缺少 INFO 行');
    assert.ok(text.includes('[WARN] [test] hello-warn'), '缺少 WARN 行');
    assert.ok(text.includes('[ERROR] [test] boom-error'), '缺少 ERROR 行');
    assert.ok(text.includes('[ERROR] [console] via-console-wrapper'), 'console.error 未被包装落盘');
    assert.ok(text.includes('guiLog.test.ts') || text.includes('Error: boom-error'), 'ERROR 行应带堆栈信息');
    assert.ok(text.includes('启动：pid='), '缺少启动横幅（版本/路径信息）');
});

test('接线：main.ts 调用 initGuiLog，窗口创建后挂 attachWindowLogging', () => {
    const mainSrc = readFileSync(join(root(), 'electron/main.ts'), 'utf8');
    assert.ok(mainSrc.includes('initGuiLog(dirRoot)'), 'main.ts 必须调用 initGuiLog(dirRoot)');
    assert.ok(mainSrc.includes('attachWindowLogging(mainWindow)'), '窗口创建后必须挂 attachWindowLogging');

    const logSrc = readFileSync(join(root(), 'electron/eleMain/guiLog.ts'), 'utf8');
    // F12 控制台报错（渲染进程）必须采集
    assert.ok(logSrc.includes("'console-message'"), '必须监听渲染进程 console-message');
    // 崩溃类事件
    for (const ev of ["'render-process-gone'", "'unresponsive'", "'child-process-gone'", "'uncaughtException'", "'unhandledRejection'"]) {
        assert.ok(logSrc.includes(ev), `必须监听 ${ev}`);
    }
});

test('审计日志：独立文件 gui-audit-<日期>.log，一行一个 JSON 事件（与收集契约一致）', async () => {
    const dir = mkdtempSync(join(tmpdir(), 'guiaudit-'));
    // initGuiLog 是幂等的（installed 标志），这里直接调用 guiAudit 验证写入路径与格式
    const { guiAudit, guiAuditPath } = await import('../electron/eleMain/guiLog.ts');
    initGuiLog(dir);
    guiAudit({ Actor: 'local', Action: 'log_download', Target: '2026-09-21', Result: 'ok', Detail: 'a\nb' });

    const p = guiAuditPath();
    assert.match(p, /gui-audit-\d{4}-\d{2}-\d{2}\.log$/, '审计文件名应为 gui-audit-<日期>.log');
    // initGuiLog 是幂等的（同进程内第二次调用是 no-op），故这里只校验"落在 log 目录下"，
    // 不绑定到本用例的临时目录（否则用例顺序会互相影响）。
    assert.ok(p.split('\\').join('/').includes('/log/gui-audit-'), '审计日志应与系统日志同目录（<root>/log 下）');
    const lines = readFileSync(p, 'utf8').trim().split('\n');
    const ev = JSON.parse(lines[lines.length - 1]);
    assert.equal(ev.End, 'gui');
    assert.equal(ev.Action, 'log_download');
    assert.equal(ev.Result, 'ok');
    assert.ok(!/[\r\n]/.test(ev.Detail), '详情里的换行必须被压掉（一行一事件）');
});
