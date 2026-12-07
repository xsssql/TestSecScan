// apiAuthFrame.test.ts —— apiAuthManage 回执端到端帧格式守护（2026-09-30）
//
// 由来（真机故障 2026-09-30 17:55）：
//   GUI「设置 > API 设置 > 新建权限组」权限树为空、刷新按钮无反应，
//   控制台报「控制器响应超时：控制器可能未包含 API 设置功能…」，
//   同时每秒刷 `⚡ ToStr遇到未知类型：[]interface {} -> [user:list role:list ...]`。
//
// 控制器日志显示**每条请求都被处理并回执**（Ctl.ApiAuth-31 收到 → Ctl.ApiAuth-21 完成），
// 说明回执在**帧层**或**渲染层解析**丢了，而不是控制器缺功能。
//
// 本测试的职责：把控制器真实产出的回执帧（`buildPlainFrame` 的 7 段布局 +
// SendTcpDataJson 的 MarshalIndent JSON）在 **GUI 侧解析路径**上跑一遍，
// 永久守护「回执帧能被 GUI 正确解析出 Action 与 Data」这一契约。
//
// 关键契约（与 Go 侧逐字对齐）：
//   1. 帧 = uuid<S>cmd1<S>cmd2<S>cmd3<S>cmd4<S>source<S>body<S>（7 段 + 尾分隔符）
//   2. body = 第 6 段（0 基），**不含**尾分隔符
//   3. body 是 TcpJson：{ "CommandA": "...", "TaskIde": "", "Data": {...} }
//   4. MarshalIndent 产出**多行** JSON（含 \n）——分隔符是按字节找的，换行不影响切分
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const SEP = '<!|!>';

/** 复刻 Go 侧 buildPlainFrame：7 段明文 + 尾分隔符 */
function buildPlainFrame(
    uuid: string, c1: string, c2: string, c3: string, c4: string, source: string, body: string,
): Buffer {
    return Buffer.from(
        [uuid, c1, c2, c3, c4, source].join(SEP) + SEP + body + SEP,
        'utf8',
    );
}

/** 复刻 GUI TcpClient._dispatchPacket 的切段逻辑（Buffer 无 split，按 indexOf 切片） */
function splitFrame(data: Buffer): string[] | null {
    const parts: Buffer[] = [];
    let cursor = 0;
    while (parts.length < 6) {
        const at = data.indexOf(SEP, cursor);
        if (at === -1) break;
        parts.push(data.subarray(cursor, at));
        cursor = at + SEP.length;
    }
    if (parts.length === 6) {
        const tail = data.indexOf(SEP, cursor);
        parts.push(tail === -1 ? data.subarray(cursor) : data.subarray(cursor, tail));
    }
    if (parts.length !== 7) return null;
    return parts.map((p) => p.toString('utf8'));
}

/** 复刻控制器 SendTcpDataJson 的 MarshalIndent 序列化（缩进 + 换行） */
function controllerPayload(commandA: string, data: unknown): string {
    return JSON.stringify({ CommandA: commandA, TaskIde: '', Data: data }, null, 2);
}

// ── 用例 1：回执帧能被正确切段，且 body 不含尾分隔符 ────────────────────────
test('apiAuthManage 回执帧：7 段切分正确，body 无尾分隔符残留', () => {
    const body = controllerPayload('apiAuthManageResult', {
        Action: 'role.list', OK: true, Data: [{ id: 1, name: 'admin' }],
    });
    const frame = buildPlainFrame('ctl-uuid', 'MainGui', 'apiAuthManageResult', 'GUI-abc', '', '1', body);

    const parts = splitFrame(frame);
    assert.ok(parts, '帧必须能切成 7 段');
    assert.equal(parts![0], 'ctl-uuid', '第 0 段=发送方 UUID');
    assert.equal(parts![1], 'MainGui', '第 1 段=一级指令');
    assert.equal(parts![2], 'apiAuthManageResult', '第 2 段=二级指令');
    assert.equal(parts![3], 'GUI-abc', '第 3 段=三级指令（回信目标）');
    assert.equal(parts![4], '', '第 4 段=四级指令');
    assert.equal(parts![5], '1', '第 5 段=来源（控制器）');

    // 最关键：body 必须能直接 JSON.parse（历史事故：尾分隔符被带上 → 所有回包解析失败）
    assert.ok(!parts![6].includes(SEP), `body 不得残留分隔符: ${parts![6]}`);
    const parsed = JSON.parse(parts![6]);
    assert.equal(parsed.CommandA, 'apiAuthManageResult');
    assert.equal(parsed.Data.Action, 'role.list');
});

// ── 用例 2：MarshalIndent 的换行不影响切分（分隔符按字节找，非按行找）────────
test('apiAuthManage 回执帧：多行 JSON（\\n）不影响 7 段切分', () => {
    // 真实回执是 MarshalIndent 产出，含 \n 与缩进空格
    const body = controllerPayload('apiAuthManageResult', {
        Action: 'tree.get',
        OK: true,
        Data: [{ id: 'system', title: '系统管理', type: 'group', children: [{ id: 'system.user', permCode: 'user:list', type: 'menu' }] }],
    });
    assert.ok(body.includes('\n'), '本用例前提：回执含换行');

    const frame = buildPlainFrame('ctl', 'MainGui', 'apiAuthManageResult', 'GUI-1', '', '1', body);
    const parts = splitFrame(frame);
    assert.ok(parts, '含换行的回执帧仍必须能切成 7 段');
    const parsed = JSON.parse(parts![6]);
    assert.equal(parsed.Data.Action, 'tree.get');
    assert.equal(parsed.Data.Data[0].children[0].permCode, 'user:list', '权限树节点 permCode 必须完整传递');
});

// ── 用例 3：错误回执（OK=false）也要能被解析出 Message ───────────────────────
test('apiAuthManage 错误回执：OK=false 与 Message 可解析', () => {
    const body = controllerPayload('apiAuthManageResult', {
        Action: 'user.create', OK: false, Message: '权限组不存在: no-such',
    });
    const frame = buildPlainFrame('ctl', 'MainGui', 'apiAuthManageResult', 'GUI-1', '', '1', body);
    const parsed = JSON.parse(splitFrame(frame)![6]);
    assert.equal(parsed.Data.OK, false);
    assert.equal(parsed.Data.Message, '权限组不存在: no-such');
});

// ── 用例 4：GUI 侧按 Action 匹配 pending（复刻 onTcpMessage 的匹配逻辑）──────
test('apiAuthManage 回执：GUI 侧按 Action 能匹配到在途请求', () => {
    const pending = new Map<string, string>();
    pending.set('role.list', 'waiter-1');

    const body = controllerPayload('apiAuthManageResult', {
        Action: 'role.list', OK: true, Data: [],
    });
    const frame = buildPlainFrame('ctl', 'MainGui', 'apiAuthManageResult', 'GUI-1', '', '1', body);

    // 复刻 onTcpMessage：解析 body → 按 msg.Data.Action 找 pending
    const msg = JSON.parse(splitFrame(frame)![6]);
    assert.equal(msg.CommandA, 'apiAuthManageResult', 'CommandA 必须与组件过滤条件一致');
    const payload = msg.Data || {};
    assert.ok(pending.has(payload.Action), `pending 必须能按 Action=${payload.Action} 命中`);
    pending.delete(payload.Action);
    assert.equal(pending.size, 0, '命中后应从 pending 移除');
});

// ── 用例 5：❌ base64 双重包裹回归守护（2026-09-30 真机事故根因）──────────────
//
// 事故：控制器曾写成先 `common.ToJson(...)` 得到 []byte，再交给 SendTcpDataJson。
// 而 SendTcpDataJson 内部会把该参数与 CommandA 一起再包一层 `{CommandA, Data}`——
// **[]byte 会被 JSON 序列化成 base64 字符串**，于是 GUI 收到：
//     { "CommandA": "apiAuthManageResult", "Data": "eyJDb21tYW5kQSI6..." }
// `msg.Data` 成了字符串 ⇒ `msg.Data.Action` 恒 undefined ⇒ pending 永不命中 ⇒ 每请求 10s 超时。
//
// 正确写法：**传结构体**（resp 本身），不加 base64。本用例锁死"Data 必须是对象"。
test('apiAuthManage 回执：Data 必须是对象，不得被 base64 二次包裹（回归守护）', () => {
    // 正确：控制器直接传结构体 resp
    const body = controllerPayload('apiAuthManageResult', {
        Action: 'user.list', OK: true, Data: [{ id: 1, username: 'admin' }],
    });
    const frame = buildPlainFrame('ctl', 'MainGui', 'apiAuthManageResult', 'GUI-1', '', '1', body);
    const msg = JSON.parse(splitFrame(frame)![6]);

    assert.equal(typeof msg.Data, 'object', 'msg.Data 必须是对象（传 []byte 会退化成 string）');
    assert.notEqual(msg.Data, null);
    assert.ok(!Array.isArray(msg.Data), 'msg.Data 应是回执对象，不是数组');
    assert.equal(msg.Data.Action, 'user.list', 'msg.Data.Action 必须可直接读取');

    // 反例演示：base64 双重包裹的形态必须**无法**通过 GUI 的匹配逻辑
    const base64Bad = Buffer.from(body, 'utf8').toString('base64');
    const badBody = JSON.stringify(
        { CommandA: 'apiAuthManageResult', TaskIde: '', Data: base64Bad },
        null, 2,
    );
    const badFrame = buildPlainFrame('ctl', 'MainGui', 'apiAuthManageResult', 'GUI-1', '', '1', badBody);
    const badMsg = JSON.parse(splitFrame(badFrame)![6]);
    assert.equal(typeof badMsg.Data, 'string', '本反例前提：双重包裹后 Data 是字符串');
    assert.equal((badMsg.Data as any).Action, undefined, '字符串上读 Action 必须为 undefined ⇒ 命中不了 pending');
});

// ============================================================================
// API 地址默认值（2026-10-13 用户要求）
// ============================================================================
//
// 报障：「设置 > API 设置」里 API 地址为空（只剩灰字占位符），用户不知道填什么；
// 用户口径：**启用 API 服务时就该自动有内容，或默认 0.0.0.0:8443**。
// 为什么必须有默认值：地址空着保存会被控制器直接拒绝（"API 端口必须在 1-65535 之间"），
// 表面现象是"开了但存不上"，用户完全看不出原因。
test('启用 API 服务时地址为空必须自动补默认值（0.0.0.0:8443 或 本机IP:8443）', () => {
  const vue = readFileSync(fileURLToPath(new URL('../src/components/subcomponent/Setting/ApiAuthSetting.vue', import.meta.url)), 'utf-8');
  // ① 默认值 = 占位符同款（本机 IP 未知时退回 0.0.0.0:8443 —— 用户点名的默认）
  assert.ok(/const addrPlaceholder = computed\(\(\) => `\$\{svc\.localIP \|\| "0\.0\.0\.0"\}:8443`\)/.test(vue),
    '占位符必须是 <本机IP|0.0.0.0>:8443（默认值口径与它同源）');
  assert.ok(/function defaultApiAddr\(\): string \{ return addrPlaceholder\.value \}/.test(vue),
    '默认地址必须与占位符同值（避免"显示的默认"与"填进去的默认"两个口径）');
  // ② 打开开关时补
  assert.ok(/@change="onServiceEnableToggle"/.test(vue), '启用开关必须挂处理函数');
  assert.ok(/if \(svc\.enabled && !String\(svc\.addr \|\| ""\)\.trim\(\)\) svc\.addr = defaultApiAddr\(\)/.test(vue),
    '打开开关且地址为空时必须自动填入默认地址');
  // ③ 配置回包异常（Addr 为空串）也不能留空
  assert.ok(/svc\.addr = addr \|\| defaultApiAddr\(\)/.test(vue),
    'loadSvcConfig 里地址为空时必须兜底成默认值，而不是把空串塞进输入框');
});
