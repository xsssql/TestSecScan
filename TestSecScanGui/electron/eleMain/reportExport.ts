// 文件路径 ./eleMain/reportExport.ts
// ============================================================================
// 扫描结果报告：HTML → PDF（Electron 主进程，2026-09-24 新增）
// ============================================================================
// 为什么 PDF 放在这里而不是控制器：
//   控制器要求 **CGO_ENABLED=0 + 三端交叉编译**，无 CGO 的 Go 没有排版/字体引擎，
//   中文 PDF 需自行嵌入并子集化 TTF（体积、字体授权、三端字体路径都不成立）。
//   本进程是 Electron，自带 Chromium：把控制器生成的 **同一份 HTML**（控制器已含
//   完整样式、内联 SVG 环形图、代码块）交给 `webContents.printToPDF()`，
//   得到与 HTML 版式 100% 一致的 PDF，中英文/环形图/分页全部保真，**零新增依赖**。
//
// 实现要点：
//   1. 用**临时文件**承载 HTML 而不是 `data:` URL —— 报告可达几 MB，data URL 有长度上限；
//   2. 隐藏窗口（show:false）加载完成后再等 `document.fonts.ready`，
//      否则首个 PDF 可能在字体就绪前打印，出现回退字体（Win 上很常见）；
//   3. `printBackground: true` + `preferCSSPageSize: true`：保留深色代码块/表头底色，
//      并按报告 CSS 的 `@page`（A4 + 12mm 边距）分页；
//   4. 无论成功失败都销毁窗口并删除临时文件（不留垃圾）。

import { BrowserWindow, ipcMain } from 'electron';
import fs from 'fs';
import os from 'os';
import path from 'path';

/** 打印 PDF 的超时（大报告 + 弱机器；超时按失败返回，避免窗口永远挂着） */
const PDF_TIMEOUT_MS = 120_000;

/** 生成临时 HTML 文件的路径（放在系统临时目录，避免污染安装目录/工作区） */
function tempHtmlPath(): string {
    const name = `tss-report-${process.pid}-${Date.now()}-${Math.random().toString(36).slice(2)}.html`;
    return path.join(os.tmpdir(), name);
}

/**
 * 把 HTML 字符串渲染为 PDF 字节。
 * 导出为独立函数，便于将来在其它入口（如批量导出）复用；不做任何 IPC 之外的副作用。
 */
export async function htmlToPdf(html: string): Promise<Buffer> {
    const file = tempHtmlPath();
    let win: BrowserWindow | null = null;
    try {
        fs.writeFileSync(file, html, 'utf8');

        win = new BrowserWindow({
            show: false,
            width: 1200,
            height: 1600,
            webPreferences: {
                // 报告是自包含静态 HTML：不开 node 集成、不开远程内容，最保守配置
                nodeIntegration: false,
                contextIsolation: true,
                sandbox: true,
                // 隐藏窗口默认会被节流，字体/布局可能迟迟不就绪 → 关掉节流
                backgroundThrottling: false,
            },
        });

        await win.loadFile(file);

        // 等字体就绪 + 一帧渲染，确保环形图与中文都已排版完成
        try {
            await win.webContents.executeJavaScript(
                'document.fonts && document.fonts.ready ? document.fonts.ready.then(() => true) : true',
                true,
            );
        } catch {
            // executeJavaScript 失败不影响主流程（字体通常已经就绪）
        }

        const pdf = await Promise.race([
            win.webContents.printToPDF({
                printBackground: true,      // 保留深色代码块/彩色表头（否则打印成白底）
                preferCSSPageSize: true,    // 采用报告 CSS 的 @page（A4 + 12mm 边距）
                landscape: false,
                scale: 1,
            }),
            new Promise<never>((_, reject) =>
                setTimeout(() => reject(new Error('printToPDF timeout')), PDF_TIMEOUT_MS)),
        ]);
        return pdf as Buffer;
    } finally {
        try { win?.destroy(); } catch { /* 窗口可能已销毁 */ }
        try { fs.unlinkSync(file); } catch { /* 临时文件可能已被清理 */ }
    }
}

/** 注册 IPC（由主进程入口 main.ts 调用） */
export function initReportExport(): void {
    ipcMain.handle('report:html-to-pdf', async (_e: any, html: string) => {
        if (typeof html !== 'string' || html.length === 0) {
            return { ok: false, error: 'empty html' };
        }
        try {
            const pdf = await htmlToPdf(html);
            return { ok: true, base64: pdf.toString('base64'), size: pdf.length };
        } catch (err: any) {
            return { ok: false, error: err?.message || String(err) };
        }
    });
}
