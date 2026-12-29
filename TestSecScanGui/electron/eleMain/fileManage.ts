//文件路径 ./eleMain/fileManage.ts
import { app, ipcMain, dialog, BrowserWindow } from 'electron';
import path from 'path';
import fs from 'fs';
import os from 'os';
import { createZip } from './zipPack';

let REPLAY_DIR: string | null = null;
let lastSaveDir: string | null = null;

// 初始化函数（推荐）
function init(rootDir: string) {
    console.log('🔥 fileManage.init start');
    REPLAY_DIR = path.join(rootDir, 'GuiConfig', 'ReplayModule');
    fs.mkdirSync(REPLAY_DIR, { recursive: true });
    registerIPC();
}

function registerIPC() {
    ipcMain.handle('select-file', async () => {
        const result = await dialog.showOpenDialog({
            // 值必须是 Electron 的合法属性名（openFile / openDirectory / multiSelections …）。
            // 原先写的是 'replay:openFile'（**不是合法值，会被 Electron 静默忽略**）——
            // 靠"不给属性时默认就是 openFile"才没出事，但意图不清、将来加 multiSelections 也不会生效
            //（2026-10-05 在线联调发现）。
            properties: ['openFile'],
        });

        if (result.canceled) return null;
        return result.filePaths[0];
    });

    // 编码/解码工具：弹出系统"保存文件"对话框，让用户选择保存位置与文件名
    ipcMain.handle('select-save-file', async (_e: Electron.IpcMainInvokeEvent, defaultFileName?: string) => {
        const defaultName = defaultFileName || 'output.bin';
        // 优先使用上次保存目录，否则使用桌面（desktop 跨 Windows/Linux/macOS 通用）
        const baseDir = lastSaveDir || app.getPath('desktop');
        const result = await dialog.showSaveDialog({
            title: '保存文件',
            defaultPath: path.join(baseDir, defaultName),
            filters: [
                { name: '所有文件', extensions: ['*'] },
            ],
        });
        if (result.canceled || !result.filePath) return { canceled: true };
        lastSaveDir = path.dirname(result.filePath);
        return { canceled: false, filePath: result.filePath };
    });

    // WASM 模板页：选择本地源码目录（上传构建用）
    // 只返回所选目录的「第一层」条目（文件 + 子目录），
    // 子目录内容由 list-directory 按需懒加载（前端树形框点击目录时才展开）。
    // 通用「选择保存目录」对话框（2026-12-27，MD 渲染分组另存为用）：
    // 与 select-directory（WASM 源码目录，带目录清单）不同，这里**只返回目录路径**；
    // 标题由渲染进程传入（语言包在渲染侧），默认路径沿用上次保存目录。
    ipcMain.handle('select-save-directory', async (_e: Electron.IpcMainInvokeEvent, title?: string, defaultName?: string) => {
        const baseDir = lastSaveDir || app.getPath('desktop');
        const result = await dialog.showOpenDialog({
            title: title || '选择保存目录',
            defaultPath: defaultName ? path.join(baseDir, defaultName) : baseDir,
            properties: ['openDirectory', 'createDirectory'],
        });
        if (result.canceled || !result.filePaths.length) return { canceled: true };
        const dir = result.filePaths[0];
        // 用户若在对话框里手敲了一个不存在的子目录名，替他建出来（与「另存为」在资源管理器里的体感一致）
        try {
            if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true });
        } catch {
            // 建不出来就按原样返回，后续写文件时会报错提示
        }
        lastSaveDir = dir;
        return { canceled: false, path: dir, name: path.basename(dir) };
    });

    ipcMain.handle('select-directory', async () => {
        const result = await dialog.showOpenDialog({
            title: '选择 WASM 源码目录',
            properties: ['openDirectory'],
        });
        if (result.canceled || !result.filePaths.length) return { canceled: true };

        const root = result.filePaths[0];
        return { canceled: false, path: root, name: path.basename(root), entries: listDirEntries(root, root) };
    });

    // 懒加载：返回指定子目录的第一层条目（rel 相对所选根目录，便于树形节点路径一致）
    ipcMain.handle('list-directory', async (_e: Electron.IpcMainInvokeEvent, rootAbs: string, relDir: string) => {
        const root = path.resolve(rootAbs || '');
        const dirAbs = path.resolve(root, relDir || '');
        // 越界保护：只允许访问所选根目录内部
        if (dirAbs !== root && !dirAbs.startsWith(root + path.sep)) return { entries: [] };
        return { entries: listDirEntries(root, dirAbs) };
    });

    // 上传构建前一次性递归枚举目录内全部文件：
    // 树形框是懒加载的（未展开目录没有文件），上传时需要完整文件清单。
    ipcMain.handle('walk-directory', async (_e: Electron.IpcMainInvokeEvent, rootAbs: string) => {
        const root = path.resolve(rootAbs || '');
        const files: Array<{ rel: string; abs: string; size: number }> = [];
        const walk = (dir: string, relDir: string) => {
            let entries;
            try {
                entries = fs.readdirSync(dir, { withFileTypes: true });
            } catch {
                // 单个子目录读取失败（权限等）时跳过，不阻断整体上传
                return;
            }
            for (const entry of entries) {
                const abs = path.join(dir, entry.name);
                const rel = relDir ? relDir + '/' + entry.name : entry.name;
                // 跳过编辑器保存时自动生成的 .bak 备份文件（不参与上传构建）
                if (isBackupFile(entry.name)) continue;
                if (entry.isDirectory()) {
                    walk(abs, rel);
                } else if (entry.isFile()) {
                    let size = 0;
                    try {
                        size = fs.statSync(abs).size;
                    } catch {
                        // 统计单个文件大小失败时按 0 处理，不阻断遍历
                    }
                    files.push({ rel, abs, size });
                }
            }
        };
        walk(root, '');
        return { files };
    });

    // WASM 模板页：把本地源码目录 + 更新后的 meta.yaml 打包为 zip（上传构建用）
    // 流程：创建临时目录 → 拷贝全部源码（保留相对路径层级）→ 写入/覆盖 meta.yaml → zip 打包 → 返回 base64
    ipcMain.handle('pack-source', async (_e: Electron.IpcMainInvokeEvent, opts: { rootAbs: string; metaYaml: string }) => {
        const root = path.resolve(opts?.rootAbs || '');
        if (!fs.existsSync(root)) return { error: '源码目录不存在' };
        const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'wasm-pack-'));
        try {
            // 1. 拷贝源码目录全部文件到临时目录（保留相对路径层级）
            walkCopy(root, root, tmpDir);
            // 2. 写入/覆盖 meta.yaml（漏洞元数据最新内容，UTF-8 中文原样输出）
            if (opts.metaYaml) fs.writeFileSync(path.join(tmpDir, 'meta.yaml'), opts.metaYaml, 'utf8');
            // 3. 递归读取临时目录全部文件并打包 zip
            const entries: Array<{ name: string; content: Buffer }> = [];
            const collect = (dir: string, relDir: string) => {
                for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
                    const abs = path.join(dir, entry.name);
                    const rel = relDir ? relDir + '/' + entry.name : entry.name;
                    // 跳过 .bak 备份文件（打包 zip 时同样排除）
                    if (isBackupFile(entry.name)) continue;
                    if (entry.isDirectory()) collect(abs, rel);
                    else if (entry.isFile()) entries.push({ name: rel, content: fs.readFileSync(abs) });
                }
            };
            collect(tmpDir, '');
            const zip = createZip(entries);
            return { base64: zip.toString('base64'), size: zip.length, fileCount: entries.length };
        } finally {
            // 打包完成后清理临时目录
            fs.rmSync(tmpDir, { recursive: true, force: true });
        }
    });


    ipcMain.handle('replay:list', async () => {
        try {
            const entries: string[] = fs.readdirSync(REPLAY_DIR as string)
            return { ok: true, files: entries.filter((f: string) => f.endsWith('.json')) }
        } catch (e: any) {
            return { ok: false, error: e.message }
        }
    });

    ipcMain.handle('replay:read', async (_event: Electron.IpcMainInvokeEvent, filename: string) => {
        const resolved = resolveAndValidate(filename)
        if (!resolved) return { ok: false, error: '无效的文件名' }

        try {
            const text: string = fs.readFileSync(resolved, 'utf8')
            return { ok: true, data: JSON.parse(text) }
        } catch (e: any) {
            return { ok: false, error: e.message }
        }
    });

    ipcMain.handle('replay:write', async (_event: Electron.IpcMainInvokeEvent, filename: string, jsonData: any) => {
        const resolved = resolveAndValidate(filename)
        if (!resolved) return { ok: false, error: '无效的文件名' }

        try {
            const tmp: string = resolved + '.tmp'
            fs.writeFileSync(tmp, JSON.stringify(jsonData, null, 2), 'utf8')
            fs.renameSync(tmp, resolved)
            return { ok: true }
        } catch (e: any) {
            return { ok: false, error: e.message }
        }
    });

    ipcMain.handle('replay:delete', async (_event: Electron.IpcMainInvokeEvent, filename: string) => {
        const resolved = resolveAndValidate(filename)
        if (!resolved) return { ok: false, error: '无效的文件名' }

        try {
            if (fs.existsSync(resolved)) fs.unlinkSync(resolved)
            return { ok: true }
        } catch (e: any) {
            return { ok: false, error: e.message }
        }
    });
}

// 递归拷贝目录（保留相对路径层级），供 pack-source 打包源码目录使用
function walkCopy(srcRoot: string, dir: string, dstRoot: string) {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        const srcAbs = path.join(dir, entry.name);
        // 跳过编辑器保存时自动生成的 .bak 备份文件（不拷入打包目录）
        if (isBackupFile(entry.name)) continue;
        const rel = path.relative(srcRoot, srcAbs);
        const dstAbs = path.join(dstRoot, rel);
        if (entry.isDirectory()) {
            fs.mkdirSync(dstAbs, { recursive: true });
            walkCopy(srcRoot, srcAbs, dstRoot);
        } else if (entry.isFile()) {
            fs.copyFileSync(srcAbs, dstAbs);
        }
    }
}

// 读取目录的第一层条目（文件 + 子目录），rel 统一用 / 分隔且相对 rootAbs。
// 供 select-directory / list-directory 复用：前端树形框默认只展示根层，点击目录再懒加载。
function listDirEntries(rootAbs: string, dirAbs: string): Array<{ rel: string; abs: string; size: number; isDir: boolean }> {
    const entries: Array<{ rel: string; abs: string; size: number; isDir: boolean }> = [];
    let list;
    try {
        list = fs.readdirSync(dirAbs, { withFileTypes: true });
    } catch {
        // 目录读取失败（权限等）时返回空列表，不阻断流程
        return entries;
    }
    for (const entry of list) {
        // 跳过 .bak 备份文件（树形框不显示，避免误打包/误上传）
        if (isBackupFile(entry.name)) continue;
        const abs = path.join(dirAbs, entry.name);
        let rel = entry.name;
        try {
            rel = path.relative(rootAbs, abs).split(path.sep).join('/');
        } catch {
            // 相对路径计算失败时退化为仅使用文件名
        }
        if (entry.isDirectory()) {
            entries.push({ rel, abs, size: 0, isDir: true });
        } else if (entry.isFile()) {
            let size = 0;
            try {
                size = fs.statSync(abs).size;
            } catch {
                // 统计单个文件大小失败时按 0 处理
            }
            entries.push({ rel, abs, size, isDir: false });
        }
    }
    return entries;
}

// isBackupFile 判断是否为编辑器保存时自动生成的备份文件（.bak / .bak1 / .bak2 ...）
function isBackupFile(name: string): boolean {
    return /\.bak\d*$/i.test(name || '')
}

/**
 * 路径校验
 */
function resolveAndValidate(filename: string): string | null {
    if (!REPLAY_DIR) return null   // ✅ 防御未初始化

    const base: string = path.basename(filename)
    if (!base || base === '.' || base === '..') return null

    if (!/^[\w\-\.]+$/.test(base)) return null

    const resolved: string = path.resolve(REPLAY_DIR, base)
    const jail: string = path.resolve(REPLAY_DIR)

    if (!resolved.startsWith(jail + path.sep) && resolved !== jail) return null
    return resolved
}

export {
    init,
    resolveAndValidate
};
