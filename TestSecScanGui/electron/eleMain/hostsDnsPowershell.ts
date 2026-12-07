// 文件路径 ./eleMain/hostsDnsPowershell.ts
// Hosts/DNS 管理工具：Windows 按网卡读取 DNS 的 PowerShell 口径（2026-09-28 抽出为
// 纯逻辑模块——hostsDnsIpc.ts 挂着 electron 依赖跑不了 node:test，这里零依赖可测）。
//
// 口径（与控制器/节点/AiAgent 的 linuxMacWin.GetDNSAdapters 同策略）：
//   - Get-NetAdapter 枚举**所有活跃(Up)网卡**（旧口径 Where ServerAddresses.Count>0 会
//     把未配 DNS 的网卡全部滤掉，多网卡机器只显示几张）；
//   - Name 取网卡**描述** InterfaceDescription（一般为英文，如 "Intel(R) Wi-Fi 6E AX211
//     160MHz"；为空回退连接名）——连接名 InterfaceAlias 在中文系统是"以太网"这类
//     本地化名称；
//   - JSON 输出先转 UTF-8 再 Base64：ConvertTo-Json 的 stdout 编码跟随系统 ANSI 代码页
//     （中文系统 GBK），Node 按 UTF-8 解码必乱码（"以太网" → "??̫??"）；
//     Base64 输出纯 ASCII 彻底绕开代码页。@(...)+-InputObject 保证单/零元素仍是数组。
// 老系统无 Get-NetAdapter 模块时退回 Get-DnsClientServerAddress 旧口径（连接名/仅已配 DNS）。

/** 单网卡 DNS 配置（与 Go 端 linuxMacWin.DNSAdapter 同一 JSON 形状） */
export interface DnsAdapter {
    Name: string;
    Index?: number;
    Dns: string[];
}

export const POWERSHELL_GET_DNS_ADAPTERS =
    "$ErrorActionPreference='SilentlyContinue'; " +
    '$out=@(); ' +
    'if (Get-Command Get-NetAdapter -ErrorAction SilentlyContinue) { ' +
    "  foreach ($n in @(Get-NetAdapter | Where-Object { $_.Status -eq 'Up' })) { " +
    "    $dns=@((Get-DnsClientServerAddress -InterfaceIndex $n.ifIndex -AddressFamily IPv4).ServerAddresses | ForEach-Object { \"$_\" }); " +
    '    $name="$($n.InterfaceDescription)"; ' +
    '    if (-not $name) { $name="$($n.Name)" } ' +
    '    $out += [pscustomobject]@{ Name=$name; Index=[int]$n.ifIndex; Dns=$dns } ' +
    '  } ' +
    '} else { ' +
    '  $out=@(Get-DnsClientServerAddress -AddressFamily IPv4 | ' +
    "    Where-Object { $_.ServerAddresses.Count -gt 0 } | " +
    "    Select-Object @{n='Name';e={$_.InterfaceAlias}}, @{n='Index';e={$_.InterfaceIndex}}, @{n='Dns';e={$_.ServerAddresses}}) " +
    '} ' +
    '$j=ConvertTo-Json -InputObject $out -Compress -Depth 3; ' +
    '[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($j))';

/** 解码 PowerShell 输出（Base64(UTF-8(JSON))）后交给宽松 JSON 解析 */
export function decodeDnsAdapterOutput(raw: string): DnsAdapter[] {
    let json = String(raw || '').trim();
    if (json) {
        try {
            json = Buffer.from(json, 'base64').toString('utf8');
        } catch {
            // 非 Base64（异常输出）：按原样尝试解析
        }
    }
    return parseDnsAdapterJSON(json);
}

/** PowerShell ConvertTo-Json 的宽松解析：数组/单对象/标量数组兜底 */
export function parseDnsAdapterJSON(text: string): DnsAdapter[] {
    text = String(text || '').trim();
    if (!text || text === '[]') return [];
    let parsed: any;
    try {
        parsed = JSON.parse(text);
    } catch {
        return [];
    }
    const list: any[] = Array.isArray(parsed) ? parsed : [parsed];
    const out: DnsAdapter[] = [];
    for (const o of list) {
        const name = String(o?.Name ?? '').trim();
        if (!name) continue;
        const dns = Array.isArray(o?.Dns) ? o.Dns.map((s: any) => String(s)) : o?.Dns ? [String(o.Dns)] : [];
        out.push({ Name: name, Index: Number(o?.Index) || 0, Dns: dns });
    }
    return out;
}
