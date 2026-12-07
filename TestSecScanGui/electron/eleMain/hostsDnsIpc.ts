// 文件路径 ./eleMain/hostsDnsIpc.ts
// Hosts/DNS 管理工具插件的本机（GUI）能力（2026-09-27）：
//   - hostsDns:get  读取本机 hosts 全文 + 各网卡当前 DNS（dnsAdapters 明细 + dns 聚合列表）
//   - hostsDns:set  覆写本机 hosts（整文）+ 设置系统 DNS（全局或按网卡）
//
// 跨平台 DNS 命令（与控制器/节点 linuxMacWin 包同一策略口径，2026-09-28 扩展按网卡）：
//   - 读：Windows Get-NetAdapter 枚举活跃网卡 + Get-DnsClientServerAddress 结构化 JSON
//         （输出经 Base64(UTF-8) 编码回传，绕开系统 ANSI 代码页乱码；netsh 文本本地化
//         不可解析）；Linux resolvectl per-link 优先、兜底 /etc/resolv.conf；
//         macOS networksetup 逐网络服务 -getdnsservers（手动配置值）
//   - 写：Windows PowerShell Set-DnsClientServerAddress（-InterfaceIndex 定位，清空=
//         -ResetServerAddresses 还原 DHCP）；macOS networksetup -setdnsservers（清空=
//         "Empty"）；Linux resolvectl dns <link>（清空=revert）+ 兜底直写 /etc/resolv.conf
//   - 按网卡（set 第三参 dnsAdapters，JSON: [{Name,Index,Dns}]）优先；为空退回全局统一设置
//
// 注意：修改 hosts/DNS 需要管理员权限（Windows 管理员运行 / Linux·macOS root），
// 失败时把系统错误文本原样返回给前端提示。

import { ipcMain } from 'electron';
import { execFile } from 'child_process';
import fs from 'fs';
import os from 'os';
import path from 'path';
import { POWERSHELL_GET_DNS_ADAPTERS, decodeDnsAdapterOutput, type DnsAdapter } from './hostsDnsPowershell';

/** 与控制器 linuxMacWin.DNSAdapterGlobalName 对应的全局兜底条目名（网卡不会重名） */
const DNS_ADAPTER_GLOBAL_NAME = '__global__';

/** 单网卡 DNS 配置形状定义在 hostsDnsPowershell.ts（DnsAdapter，可测试） */

function getHostsPath(): string {
    if (process.platform === 'win32') {
        return 'C:\\Windows\\System32\\drivers\\etc\\hosts';
    }
    return '/etc/hosts';
}

/** 本机平台（与插件目录沙箱注册表同一套词表：windows / linux / darwin） */
function hostGoos(): string {
    return process.platform === 'win32' ? 'windows' : process.platform === 'darwin' ? 'darwin' : 'linux';
}

/**
 * 逻辑位置键 → 本机真实路径（2026-10-13）。
 *
 * 为什么要它：插件读写系统文件时**不该自己拼平台路径**（Windows 的 hosts 在 System32 下、
 * 还要看 SystemRoot 环境变量；插件拼错就等于门禁校验的路径与真正读写的文件不是同一个）。
 * 由主进程解析、插件只写逻辑键 —— 与扫描节点/控制器/AiAgent 端的 `system.hosts` 同一口径。
 *
 * 返回空串 = 未知逻辑键（调用方按"非法参数"处理）。
 */
function resolveLogicalKey(key: string): string {
    switch (String(key || '').trim()) {
        case 'system.hosts':
            return getHostsPath();
        case 'system.resolv':
            return process.platform === 'win32' ? '' : '/etc/resolv.conf';
        case 'system.tmp':
            return os.tmpdir();
        case 'user.home':
            return os.homedir();
    }
    return '';
}

/** 是否宿主已知的逻辑键（按**已知集合**判定，不按形态猜 —— 普通文件名 data.json 也含点） */
function isKnownLogicalKey(key: string): boolean {
    return resolveLogicalKey(key) !== '' || ['system.hosts', 'system.resolv', 'system.tmp', 'user.home']
        .includes(String(key || '').trim());
}

/** 把"逻辑键或绝对路径"解析成可读写的绝对路径；非法返回空串 */
function resolveFsTarget(raw: string): string {
    const k = String(raw || '').trim();
    if (!k) return '';
    if (isKnownLogicalKey(k)) return resolveLogicalKey(k);
    if (path.isAbsolute(k)) return k;
    return ''; // 相对路径：插件自身目录外的相对路径没有意义（门禁语义是"本机绝对目标"）
}

/** 执行命令（收集 stdout，10s 超时） */
function run(cmd: string, args: string[]): Promise<string> {
    return new Promise((resolve, reject) => {
        execFile(cmd, args, { timeout: 10000, windowsHide: true, maxBuffer: 4 * 1024 * 1024 }, (err, stdout) => {
            if (err) reject(err);
            else resolve(String(stdout || ''));
        });
    });
}

/** 按行去重去空 */
function dedupLines(text: string): string[] {
    const seen = new Set<string>();
    const out: string[] = [];
    for (const line of text.split(/\r?\n/)) {
        const v = line.trim();
        if (!v || seen.has(v)) continue;
        seen.add(v);
        out.push(v);
    }
    return out;
}

// ── DNS 读取（跨平台） ────────────────────────────────────────────────
// Windows 口径（PS 脚本 + Base64 解码）抽在 hostsDnsPowershell.ts（纯逻辑、可 node:test），
// 此处只负责执行命令并解码。

/** 读取各网卡当前 DNS（Windows=实际生效值；Linux=per-link 生效值/全局兜底；macOS=手动配置值） */
async function readDnsAdapters(): Promise<DnsAdapter[]> {
    if (process.platform === 'win32') {
        const raw = await run('powershell', ['-NoProfile', '-NonInteractive', '-Command', POWERSHELL_GET_DNS_ADAPTERS]);
        return decodeDnsAdapterOutput(raw);
    }
    if (process.platform === 'darwin') {
        try {
            const services = (await run('networksetup', ['-listallnetworkservices']))
                .split(/\r?\n/).slice(1)
                .map((s) => s.trim()).filter((s) => s && !s.startsWith('*') && !s.includes('An asterisk'));
            const list: DnsAdapter[] = [];
            for (const svc of services) {
                // 未配置手动 DNS 时 networksetup 非零退出并输出说明文本——视为空列表
                const text = await run('networksetup', ['-getdnsservers', svc]).catch(() => '');
                const dns = text.split(/\r?\n/).map((s) => s.trim())
                    .filter((s) => s && !s.includes("There aren't any DNS Servers set"));
                list.push({ Name: svc, Dns: dns });
            }
            if (list.length) return list;
        } catch { /* 落到全局兜底 */ }
        const text = await fs.promises.readFile('/etc/resolv.conf', 'utf8').catch(() => '');
        const ips: string[] = [];
        for (const line of text.split(/\r?\n/)) {
            const fields = line.trim().split(/\s+/);
            if (fields.length >= 2 && fields[0] === 'nameserver') ips.push(fields[1]);
        }
        return [{ Name: DNS_ADAPTER_GLOBAL_NAME, Dns: dedupLines(ips.join('\n')) }];
    }
    // Linux：resolvectl per-link 优先（"Link 2 (eth0): 8.8.8.8 8.8.4.4"）
    try {
        const text = await run('resolvectl', ['dns']);
        const list: DnsAdapter[] = [];
        for (const line of text.split(/\r?\n/)) {
            const t = line.trim();
            if (!t.startsWith('Link ')) continue;
            const open = t.indexOf('(');
            const close = t.indexOf(')');
            if (open < 0 || close < open) continue;
            const name = t.slice(open + 1, close).trim();
            if (!name) continue;
            const colon = t.indexOf('):');
            const rest = colon >= 0 ? t.slice(colon + 2).trim() : '';
            list.push({ Name: name, Dns: rest ? rest.split(/\s+/) : [] });
        }
        if (list.length) return list;
    } catch { /* 兜底全局 */ }
    const text = await fs.promises.readFile('/etc/resolv.conf', 'utf8');
    const ips: string[] = [];
    for (const line of text.split(/\r?\n/)) {
        const fields = line.trim().split(/\s+/);
        if (fields.length >= 2 && fields[0] === 'nameserver') ips.push(fields[1]);
    }
    return [{ Name: DNS_ADAPTER_GLOBAL_NAME, Dns: dedupLines(ips.join('\n')) }];
}

/** 兼容旧形状：聚合各网卡 DNS 为去重扁平列表 */
function aggregateAdapterDns(list: DnsAdapter[]): string[] {
    const flat: string[] = [];
    for (const a of list) flat.push(...(a.Dns || []));
    return dedupLines(flat.join('\n'));
}

/** 全局 DNS 读取（旧形状兜底路径，与 readDnsAdapters 同源） */
async function readDnsServers(): Promise<string[]> {
    return aggregateAdapterDns(await readDnsAdapters());
}

// ── DNS 设置（跨平台） ────────────────────────────────────────────────
/** 全局统一设置（旧行为：Windows 对当前有 DNS 的网卡统一设置；macOS 逐服务；Linux 直写 resolv.conf） */
async function writeDnsServers(dnsList: string[]): Promise<void> {
    const list = dnsList.map((s) => String(s || '').trim()).filter(Boolean);
    if (!list.length) throw new Error('DNS 服务器列表为空');
    if (process.platform === 'win32') {
        // 对当前已配置 DNS 的 IPv4 接口统一设置（与控制器 linuxMacWin 的策略口径一致）
        const script =
            '$list = @("' + list.join('","') + '"); ' +
            'Get-DnsClientServerAddress -AddressFamily IPv4 | ' +
            'Where-Object { $_.ServerAddresses.Count -gt 0 } | ' +
            'ForEach-Object { Set-DnsClientServerAddress -InterfaceIndex $_.InterfaceIndex -ServerAddresses $list } | Out-Null';
        await run('powershell', ['-NoProfile', '-NonInteractive', '-Command', script]);
        await run('ipconfig', ['/flushdns']).catch(() => '');
        return;
    }
    if (process.platform === 'darwin') {
        // 逐网络服务设置（跳过说明行与禁用项 *）
        const services = (await run('networksetup', ['-listallnetworkservices']))
            .split(/\r?\n/).slice(1)
            .map((s) => s.trim()).filter((s) => s && !s.startsWith('*'));
        for (const svc of services) {
            await run('networksetup', ['-setdnsservers', svc, ...list]).catch(() => '');
        }
        return;
    }
    // Linux：直写 /etc/resolv.conf（覆盖式；需要 root）
    const content = list.map((ip) => 'nameserver ' + ip).join('\n') + '\n';
    await fs.promises.writeFile('/etc/resolv.conf', content, 'utf8');
}

/** 按网卡定向设置（与控制器 linuxMacWin.SetDNSAdapter 同口径；单个网卡失败继续其余网卡） */
async function writeDnsAdapters(adapters: DnsAdapter[]): Promise<void> {
    let firstError = '';
    for (const a of adapters) {
        const name = String(a?.Name || '').trim();
        if (!name) continue;
        const list = (a?.Dns || []).map((s) => String(s || '').trim()).filter(Boolean);
        try {
            if (name === DNS_ADAPTER_GLOBAL_NAME) {
                await writeDnsServers(list);
            } else if (process.platform === 'win32') {
                const locator = a.Index ? '-InterfaceIndex ' + a.Index : '-InterfaceAlias "' + name.replace(/"/g, '') + '"';
                const script = list.length
                    ? `Set-DnsClientServerAddress ${locator} -ServerAddresses @("${list.join('","')}")`
                    : `Set-DnsClientServerAddress ${locator} -ResetServerAddresses`;
                await run('powershell', ['-NoProfile', '-NonInteractive', '-Command', script]);
                await run('ipconfig', ['/flushdns']).catch(() => '');
            } else if (process.platform === 'darwin') {
                const args = list.length ? ['-setdnsservers', name, ...list] : ['-setdnsservers', name, 'Empty'];
                await run('networksetup', args);
            } else {
                // Linux：resolvectl 定向；resolvectl 不可用/失败时兜底全局写（最后一个网卡生效）
                if (list.length) {
                    await run('resolvectl', ['dns', name, ...list]);
                } else {
                    await run('resolvectl', ['revert', name]);
                }
            }
        } catch (err: any) {
            if (!firstError) firstError = err?.message || String(err);
        }
    }
    if (firstError) throw new Error(firstError);
}

// ── IPC 注册（由主进程入口调用） ─────────────────────────────────────
export function initHostsDns(): void {
    // hostsdns:path（2026-10-13）：把**实际读写的那个路径 + 本机平台**告诉渲染层，供插件
    // 目录沙箱的能力门禁做条目匹配。★ 不能让渲染层自己拼路径：拼错（如 SystemRoot 非
    // C:\Windows）会让"门禁校验的路径"与"真正读写的文件"不是同一个 —— 门禁就形同虚设。
    // goos 用与注册表同一套词表（windows/linux/darwin），渲染层不必再猜平台。
    ipcMain.handle('hostsdns:path', (): { path: string; goos: string } => ({
        path: getHostsPath(),
        goos: hostGoos(),
    }));

    // fs:resolve-key（2026-10-13）：把**逻辑键或绝对路径**解析成本机真实路径 + 平台。
    // 供插件 SDK 的 fs.readFile/writeFile 用（插件只写逻辑键，宿主负责跨平台）。
    // 未知逻辑键返回 { ok:false } —— 渲染层据此报"非法参数"而不是拿个空路径去读写。
    ipcMain.handle('fs:resolve-key', (_e: any, raw: string): { ok: boolean; path: string; goos: string } => {
        const p = resolveFsTarget(raw);
        return { ok: p !== '', path: p, goos: hostGoos() };
    });

    // fs:dns-get / fs:dns-set（2026-10-13）：**DNS 语义化能力**（供插件 SDK）。
    // 为什么不是普通文件读写：Windows 的 DNS 在注册表（走 netsh/PowerShell）、macOS 走
    // scutil/networksetup —— 都不是文件，通用文件能力覆盖不了。这里复用本文件既有的
    // 跨平台实现（readDnsAdapters / writeDnsAdapters），把"跨平台差异"留在宿主。
    // 授权由渲染层的插件目录沙箱门禁负责（能力键 system.dns，执行权限位），此处只做执行。
    ipcMain.handle('fs:dns-get', async (): Promise<{ ok: boolean; dnsAdapters?: DnsAdapter[]; error?: string }> => {
        try {
            const list = await readDnsAdapters();
            return { ok: true, dnsAdapters: list };
        } catch (err: any) {
            return { ok: false, error: err?.message || String(err) };
        }
    });
    ipcMain.handle('fs:dns-set', async (_e: any, adaptersJSON: string): Promise<{ ok: boolean; error?: string }> => {
        try {
            const list: DnsAdapter[] = JSON.parse(String(adaptersJSON || '[]'));
            if (!Array.isArray(list) || !list.length) return { ok: false, error: 'DNS 适配器列表为空' };
            await writeDnsAdapters(list);
            return { ok: true };
        } catch (err: any) {
            return { ok: false, error: err?.message || String(err) };
        }
    });

    ipcMain.handle('hostsdns:get', async (): Promise<{ ok: boolean; hosts?: string; dns?: string[]; dnsAdapters?: DnsAdapter[]; error?: string }> => {
        try {
            const hosts = await fs.promises.readFile(getHostsPath(), 'utf8');
            let dnsAdapters: DnsAdapter[] = [];
            let dnsError = '';
            try {
                dnsAdapters = await readDnsAdapters();
            } catch (err: any) {
                dnsError = err.message || String(err);
            }
            return { ok: true, hosts, dns: aggregateAdapterDns(dnsAdapters), dnsAdapters, error: dnsError || undefined };
        } catch (err: any) {
            return { ok: false, error: err.message || '读取失败' };
        }
    });

    ipcMain.handle('hostsdns:set', async (_event: any, hosts: string, dns: string, dnsAdaptersText?: string): Promise<{ ok: boolean; error?: string }> => {
        let firstError = '';
        if (typeof hosts === 'string' && hosts.trim() !== '') {
            try {
                await fs.promises.writeFile(getHostsPath(), hosts, 'utf8');
            } catch (err: any) {
                // 常见原因是权限不足（Windows 需管理员身份运行，Linux/macOS 需要 root）
                firstError = err.message || '写入 hosts 失败';
            }
        }
        if (typeof dnsAdaptersText === 'string' && dnsAdaptersText.trim() !== '') {
            // 按网卡定向设置优先
            try {
                const list: DnsAdapter[] = JSON.parse(dnsAdaptersText);
                if (Array.isArray(list) && list.length) await writeDnsAdapters(list);
            } catch (err: any) {
                if (!firstError) firstError = err.message || '按网卡设置 DNS 失败';
            }
        } else if (typeof dns === 'string' && dns.trim() !== '') {
            try {
                await writeDnsServers(dns.split(/\r?\n/));
            } catch (err: any) {
                if (!firstError) firstError = err.message || '设置 DNS 失败';
            }
        }
        return { ok: !firstError, error: firstError || undefined };
    });
}
