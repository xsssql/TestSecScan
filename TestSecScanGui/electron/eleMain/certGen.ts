// 文件路径 ./eleMain/certGen.ts
// 证书生成 IPC（自签根证书 + 域名证书），供编码/解码工具"生成自签证书"按钮调用

import { ipcMain } from 'electron';
import { generateSelfSignedDomains, normalizeDomains } from './certCore';

/** 注册证书生成 IPC（由主进程入口调用） */
export function initCertGen(): void {
    ipcMain.handle('cert:generate-selfsigned', (_event: any, domains: string[]) => {
        try {
            const cleaned = normalizeDomains(domains || [])
            if (!cleaned.length) {
                return { error: '请至少提供一个域名或 IP' }
            }
            return { ok: true, ...generateSelfSignedDomains(cleaned) }
        } catch (err: any) {
            return { error: err.message || String(err) }
        }
    })
}
