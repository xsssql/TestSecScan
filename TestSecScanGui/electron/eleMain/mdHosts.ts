// 文件路径 ./eleMain/mdHosts.ts
// 「设置为 HOSTS」：把 md 文档树中某个文件内容写入当前系统的 hosts 文件。
//
// 跨平台路径：
//   - Windows：C:\Windows\System32\drivers\etc\hosts
//   - Linux / macOS：/etc/hosts
//
// 注意：修改系统 hosts 通常需要管理员权限，写入失败时返回明确错误供前端提示。

import { ipcMain } from 'electron';
import fs from 'fs';

// ── 获取当前系统的 hosts 文件路径 ─────────────────────────────────────
function getHostsPath(): string {
    if (process.platform === 'win32') {
        return 'C:\\Windows\\System32\\drivers\\etc\\hosts'
    }
    return '/etc/hosts'
}

// ── 注册 IPC（由主进程入口调用） ──────────────────────────────────────
export function initMdHosts(): void {
    ipcMain.handle('md:set-hosts', async (_event: any, content: string): Promise<{ ok: boolean; path: string; error?: string }> => {
        const hostsPath = getHostsPath()

        // 内容必须是字符串，避免意外把非文本数据写入 hosts
        if (typeof content !== 'string') {
            return { ok: false, path: hostsPath, error: '内容不是文本，无法写入 hosts' }
        }

        // ★ 空内容护栏（2026-10-14）：把系统 hosts 写空会直接清掉整机的域名解析配置。
        // 本 IPC 是"把当前 md 文档整体覆写进 hosts"，空文档 / 尚未保存的文档最容易误触，
        // 因此空白内容一律拒绝（要清空 hosts 请手动编辑 hosts 本身）。
        if (!content.trim()) {
            return { ok: false, path: hostsPath, error: '内容为空，已拒绝写入（避免清空系统 hosts）' }
        }

        try {
            await fs.promises.writeFile(hostsPath, content, 'utf8')
            return { ok: true, path: hostsPath }
        } catch (err: any) {
            // 常见原因是权限不足（Windows 需要以管理员身份运行，Linux/macOS 需要 root/sudo）
            return { ok: false, path: hostsPath, error: err.message || '写入失败' }
        }
    })
}
