/**
 * 文件路径 ./eleMain/aiAttachments.ts
 * AI 渗透代理「历史任务」聊天框的附件收集（2026-12-27 新增）。
 *
 * 用户在 GUI 上选择文件或目录，随引导提示一起发给 AiAgent。GUI / 控制器 / AiAgent 可能部署在
 * **不同机器**上，所以"选文件"这一步必须在 GUI 本机完成：这里只用 Node 内置模块（fs / path），
 * 不依赖任何外部工具（不调 zip / 7z / PowerShell），Windows / macOS / Linux 行为一致。
 *
 * 目录不打包：递归收集里面的文本类文件，保留相对路径（docs/a.md），每个文件作为一个附件传输；
 * 二进制类（图片、可执行文件、压缩包、字体、音视频…）和常见的依赖 / 构建产物目录直接跳过。
 * 用户**显式选中**的单个文件不受类型过滤（只受大小限制）——用户的意图优先。
 *
 * 纯函数、不碰 electron，便于单测；对话框与 IPC 在 Ipchandlers.ts 里接。
 */

import fs from 'fs';
import path from 'path';

export interface AiAttachmentItem {
    name: string;      // 相对路径（目录选择时保留子目录结构）
    size: number;      // 原始字节数
    base64: string;    // 文件内容
}

export interface AiAttachmentResult {
    items: AiAttachmentItem[];
    skipped: number;   // 因大小 / 数量限制或类型不支持而跳过的文件数
}

export const AI_ATTACH_MAX_FILE_BYTES = 20 * 1024 * 1024;   // 单个文件上限
export const AI_ATTACH_MAX_TOTAL_BYTES = 60 * 1024 * 1024;  // 单次发送总上限
export const AI_ATTACH_MAX_FILES = 200;                     // 单次发送最多文件数

// 目录递归时跳过的目录（依赖 / 构建产物 / 版本库 / IDE 配置）
export const AI_ATTACH_SKIP_DIRS: string[] = [
    'node_modules', '.git', '.svn', '.hg', '__pycache__', '.idea', '.vscode', '.gradle', '.m2',
    'dist', 'build', 'target', 'out', 'bin', 'obj', 'coverage', 'vendor', '.next', '.nuxt', '.cache', '.turbo',
];

// 目录递归时跳过的二进制类型（按扩展名，小写）
export const AI_ATTACH_BINARY_EXTS: string[] = [
    'exe', 'dll', 'so', 'dylib', 'bin', 'class', 'jar', 'war', 'o', 'a', 'lib', 'pyc', 'obj', 'pdb', 'iso', 'img',
    'zip', 'rar', '7z', 'gz', 'tgz', 'bz2', 'xz', 'tar', 'zst',
    'png', 'jpg', 'jpeg', 'gif', 'bmp', 'webp', 'ico', 'tiff', 'psd', 'svgz', 'woff', 'woff2', 'ttf', 'otf', 'eot',
    'mp3', 'mp4', 'avi', 'mov', 'mkv', 'flv', 'wmv', 'wav', 'ogg',
];

const SKIP_DIR_SET = new Set(AI_ATTACH_SKIP_DIRS.map((s) => s.toLowerCase()));
const BINARY_EXT_SET = new Set(AI_ATTACH_BINARY_EXTS);

function isDir(p: string): boolean {
    try { return fs.statSync(p).isDirectory(); } catch { return false; }
}

function extOf(name: string): string {
    const i = name.lastIndexOf('.');
    return i >= 0 ? name.slice(i + 1).toLowerCase() : '';
}

/**
 * 收集用户选中的路径。
 * @param picked 对话框返回的绝对路径列表（文件与目录可混合）
 */
export function collectAiAttachments(picked: string[]): AiAttachmentResult {
    const result: AiAttachmentResult = { items: [], skipped: 0 };
    let total = 0;
    let full = false;

    const addFile = (abs: string, rel: string, typeAllowed: boolean) => {
        if (full) { result.skipped++; return; }
        if (!typeAllowed || result.items.length >= AI_ATTACH_MAX_FILES) { result.skipped++; return; }
        let size = 0;
        try { size = fs.statSync(abs).size; } catch { result.skipped++; return; }
        if (size > AI_ATTACH_MAX_FILE_BYTES || total + size > AI_ATTACH_MAX_TOTAL_BYTES) {
            result.skipped++;
            if (total + size > AI_ATTACH_MAX_TOTAL_BYTES) full = true;
            return;
        }
        try {
            const base64 = fs.readFileSync(abs).toString('base64');
            total += size;
            result.items.push({ name: rel, size, base64 });
        } catch { result.skipped++; }
    };

    // 目录内递归（深度上限 12 层，防符号链接环；符号链接一律不跟随）
    const walk = (dir: string, prefix: string, depth: number) => {
        if (depth > 12 || full) return;
        let entries: any[] = [];
        try {
            entries = fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name));
        } catch { return; }
        for (const ent of entries) {
            if (full) { result.skipped++; continue; }
            if (ent.isSymbolicLink()) continue;
            const abs = path.join(dir, ent.name);
            if (ent.isDirectory()) {
                if (SKIP_DIR_SET.has(ent.name.toLowerCase())) continue;
                walk(abs, `${prefix}${ent.name}/`, depth + 1);
            } else if (ent.isFile()) {
                addFile(abs, `${prefix}${ent.name}`, !BINARY_EXT_SET.has(extOf(ent.name)));
            }
        }
    };

    for (const p of picked) {
        if (full) { result.skipped++; continue; }
        if (!p) continue;
        if (isDir(p)) {
            walk(p, '', 0);
        } else {
            addFile(p, path.basename(p), true);
        }
    }
    return result;
}
