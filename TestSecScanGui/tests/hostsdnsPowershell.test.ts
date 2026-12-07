/**
 * hostsDnsPowershell 护栏单测（2026-09-28）：
 * Hosts/DNS 管理工具的 Windows 网卡读取抽出的纯逻辑（PowerShell 口径 + Base64 解码 +
 * 宽松 JSON 解析）。为什么这些点必须钉住（跑不起 Electron，漏掉的后果都很隐蔽）：
 *   · **编码乱码**：ConvertTo-Json 的 stdout 编码跟随系统 ANSI 代码页（中文系统 GBK），
 *     Node 按 UTF-8 解码必乱码（"以太网" → "??̫??"）——脚本必须以
 *     [Convert]::ToBase64String(...UTF8...) 结尾，解码侧必须 Base64→UTF8。
 *   · **网卡名取描述**：InterfaceAlias 是本地化连接名（"以太网"），用户期望显示网卡
 *     描述（InterfaceDescription，一般英文）——脚本必须优先 InterfaceDescription。
 *   · **只显示已配 DNS 的网卡**：旧口径 Where ServerAddresses.Count>0 把自动获取的
 *     网卡全部滤掉（多网卡机器只显示几张）——脚本必须枚举 Status -eq 'Up' 的全部网卡。
 *   · **宽松解析**：ConvertTo-Json 单元素时输出对象而非数组、ServerAddresses 单值时是
 *     标量——解析必须兼容数组/单对象/标量三种形态。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { POWERSHELL_GET_DNS_ADAPTERS, decodeDnsAdapterOutput, parseDnsAdapterJSON } from '../electron/eleMain/hostsDnsPowershell.ts';

test('PS 脚本以 Base64(UTF8) 输出结尾（绕开系统 ANSI 代码页乱码）', () => {
  assert.ok(POWERSHELL_GET_DNS_ADAPTERS.includes('[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($j))'),
    '脚本结尾必须是 Base64(UTF8(JSON)) 输出');
  assert.ok(!POWERSHELL_GET_DNS_ADAPTERS.includes('ConvertTo-Json -InputObject $a'),
    '不允许直出 ConvertTo-Json 结果（会在中文系统 GBK 乱码）');
});

test('PS 脚本枚举全部活跃网卡并优先网卡描述', () => {
  assert.ok(POWERSHELL_GET_DNS_ADAPTERS.includes("Get-NetAdapter | Where-Object { $_.Status -eq 'Up' }"),
    '必须枚举 Status=Up 的全部网卡（含未配 DNS 的）');
  assert.ok(!POWERSHELL_GET_DNS_ADAPTERS.includes('ServerAddresses.Count -gt 0 } | Select'),
    '不允许再用「已配 DNS」过滤网卡数量');
  assert.ok(POWERSHELL_GET_DNS_ADAPTERS.includes('$name="$($n.InterfaceDescription)"'),
    '网卡名必须优先取描述 InterfaceDescription');
  assert.ok(POWERSHELL_GET_DNS_ADAPTERS.includes('if (-not $name) { $name="$($n.Name)" }'),
    '描述为空时回退连接名');
});

test('解码：Base64(UTF8(JSON)) 往返，中文名不乱码', () => {
  const list = [{ Name: '以太网 6', Index: 9, Dns: ['223.5.5.5'] }];
  const b64 = Buffer.from(JSON.stringify(list), 'utf8').toString('base64');
  const got = decodeDnsAdapterOutput(b64 + '\r\n');
  assert.equal(got.length, 1);
  assert.equal(got[0].Name, '以太网 6'); // GBK 时代这里会变成 "??̫?? 6"
  assert.equal(got[0].Index, 9);
  assert.deepEqual(got[0].Dns, ['223.5.5.5']);
});

test('解析宽松形态：数组 / 单对象 / DNS 标量 / 空输出', () => {
  assert.deepEqual(parseDnsAdapterJSON(''), []);
  assert.deepEqual(parseDnsAdapterJSON('[]'), []);
  const one = parseDnsAdapterJSON('{"Name":"Intel(R) I211","Index":12,"Dns":"8.8.8.8"}');
  assert.equal(one.length, 1);
  assert.equal(one[0].Name, 'Intel(R) I211');
  assert.deepEqual(one[0].Dns, ['8.8.8.8']);
  const arr = parseDnsAdapterJSON('[{"Name":"a","Index":1,"Dns":["1.1.1.1","2.2.2.2"]}]');
  assert.equal(arr.length, 1);
  assert.deepEqual(arr[0].Dns, ['1.1.1.1', '2.2.2.2']);
  assert.deepEqual(parseDnsAdapterJSON('not json at all'), []);
});

test('解码：异常输入不抛异常、返回空列表（前端退化为全局模式）', () => {
  assert.deepEqual(decodeDnsAdapterOutput(''), []);
  assert.deepEqual(decodeDnsAdapterOutput('not-base64!!'), []);
});
