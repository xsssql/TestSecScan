/**
 * tests/guiFrameIdentity.test.ts —— v2 帧内自报身份必须 = 证书身份（2026-10-08 新增）
 *
 * ============================================================================
 * 由来（真机故障 2026-10-08：GUI「反连平台」整页空白、点了按钮没反应）
 * ============================================================================
 * 控制器**按命令三查路由表**来回包，路由表的键是 **v2 证书身份**（`tcpsec.stampIdentity`
 * 用证书 SPIFFE UUID 覆盖帧第 0 段；`GetDefConfig` 以 `tcpData.UUID` 注册）；而帧第 4 段
 * （命令四 = "回信应该给谁"）是客户端**自述**值。
 *
 * 真机实证二者不一致：`GuiConfig/config.yaml` 被重置后重新生成了 `config.UUID`
 * （GUI-a6e7a5aa），而 `certs/gui/node.crt` 仍是旧身份（URI SAN
 * `spiffe://testsecscan/gui/GUI-a0ddcef4`，见 `ctl-system-2026-10-08.log` 里
 * `v2 控制流已建立 ... UUID=GUI-a0ddcef4` 与 `节点 GUI-a6e7a5aa 请求获取漏洞模版` 同时出现）。
 * 后果：控制器按自述 UUID 回包 → 路由表查不到 → **静默丢弃**，反连平台 / POC 市场登录 /
 * WASM 构建等所有经 `wasmGuiSend(tcpData.Command4Str, …)` 的回包全丢，界面永远空白。
 *
 * 本测试钉住 GUI 侧的修法（控制器侧另有 Go 护栏 `dispatch/guiReplyTarget_test.go`）：
 *   1. 存在解析证书身份 URI SAN 的实现；
 *   2. `TcpClient.send` 的第 0 段与命令四都用该身份（不是 config.UUID）；
 *   3. 上报给控制器的 `GuiNodeInfo.NodeUUID` 也用它；
 *   4. 证书身份与 config.UUID 不一致时会尝试重新注册对齐（失败不致命）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const tcpClient = readFileSync(p('../electron/eleMain/TcpClient.ts'), 'utf8');
const tcpSec = readFileSync(p('../electron/eleMain/TcpSecClient.ts'), 'utf8');

test('TcpSecClient 必须能从证书 URI SAN 解析身份 UUID', () => {
    assert.ok(/function\s+identityFromLeaf\s*\(/.test(tcpSec),
        'TcpSecClient.ts 必须有 identityFromLeaf（从 URI SAN 解析证书身份）');
    assert.ok(tcpSec.includes('spiffe://testsecscan/'),
        'identityFromLeaf 必须按 spiffe://testsecscan/<role>/<uuid> 解析（与 Go 侧 tcpsec.BuildURI 同格式）');
    assert.ok(/identityUUID\s*\(\s*\)\s*:\s*string/.test(tcpSec),
        'TcpSecManager 必须对外暴露 identityUUID() 供发送侧使用');
});

test('TcpClient.send 的自报身份必须取证书身份（不是裸 config.UUID）', () => {
    assert.ok(/private\s+frameUUID\s*\(\s*\)\s*:\s*string/.test(tcpClient),
        'TcpClient.ts 必须有 frameUUID()：证书身份优先、无证书时才回退 config.UUID');
    assert.ok(tcpClient.includes('this._secManager?.identityUUID?.()'),
        'frameUUID 必须调用 TcpSecManager.identityUUID()');

    // 第 0 段（自报 UUID）必须是 frameUUID 的结果
    assert.ok(/safeBuf\(\s*selfId\s*\)\s*,\s*CONNECT_TEXT/.test(tcpClient),
        '帧第 0 段必须用 selfId（= frameUUID()），否则控制器覆盖后仍与自述值分叉');

    // 命令四默认值也必须是 frameUUID 的结果（历史上这里是 this.uuid）
    assert.ok(/if\s*\(\s*!\s*cmd4\s*\)\s*cmd4\s*=\s*selfId/.test(tcpClient),
        '命令四（回信目标）默认值必须用 selfId，不得再用 this.uuid（自述值会让回包被静默丢弃）');
    assert.ok(!/if\s*\(\s*!\s*cmd4\s*\)\s*cmd4\s*=\s*this\.uuid/.test(tcpClient),
        '不得回退到 `cmd4 = this.uuid` —— 这正是 2026-10-08 故障的写法');
});

test('上报给控制器的 NodeUUID 也必须用证书身份', () => {
    assert.ok(tcpClient.includes('getNodeInfo(this.version, this.frameUUID())'),
        'GuiNodeInfo.NodeUUID 必须是证书身份：控制器据此向本 GUI 定向推送 GetSetConfig / DNSLog 配置');
    assert.ok(!tcpClient.includes('getNodeInfo(this.version, this.uuid)'),
        '不得再用 config.UUID 上报 NodeUUID');
});

test('证书身份与 config.UUID 分叉时必须尝试对齐（且失败不致命）', () => {
    assert.ok(/identityFromLeaf\(leaf\)/.test(tcpSec),
        'ensureCertificate 必须读取当前证书身份用于比对');
    assert.ok(/leafUuid\s*!==\s*this\.cfg\.uuid/.test(tcpSec),
        '必须在"证书身份 ≠ config.UUID"时触发重新注册');
    assert.ok(/重新注册失败，沿用现有证书/.test(tcpSec),
        '重新注册失败必须**不致命**（沿用现有证书继续连接），否则会把可用的连接弄断');
});
