"use strict";
var __createBinding = (this && this.__createBinding) || (Object.create ? (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() { return m[k]; } };
    }
    Object.defineProperty(o, k2, desc);
}) : (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    o[k2] = m[k];
}));
var __setModuleDefault = (this && this.__setModuleDefault) || (Object.create ? (function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
}) : function(o, v) {
    o["default"] = v;
});
var __importStar = (this && this.__importStar) || (function () {
    var ownKeys = function(o) {
        ownKeys = Object.getOwnPropertyNames || function (o) {
            var ar = [];
            for (var k in o) if (Object.prototype.hasOwnProperty.call(o, k)) ar[ar.length] = k;
            return ar;
        };
        return ownKeys(o);
    };
    return function (mod) {
        if (mod && mod.__esModule) return mod;
        var result = {};
        if (mod != null) for (var k = ownKeys(mod), i = 0; i < k.length; i++) if (k[i] !== "default") __createBinding(result, mod, k[i]);
        __setModuleDefault(result, mod);
        return result;
    };
})();
Object.defineProperty(exports, "__esModule", { value: true });
const vue_1 = require("vue");
const alert_1 = require("@/components/js/utils/alert");
const tools_1 = require("@/components/js/tools");
// ── 组件属性（从父组件 ReplayModule 传入） ──
const props = defineProps({
    /** 当前活动的数据包对象 */
    activePacket: { type: Object, default: null },
    /** 当前活动的数据包 ID */
    activePacketId: { type: String, default: null },
    /** 全局必要配置信息 */
    GConfig: { type: Object, default: () => ({}) },
});
// ── 组件事件 ──
const emit = defineEmits([
    'save-current-packet', // 通知父组件保存当前数据包
    'save-all', // 通知父组件保存所有数据
]);
// ── WebSocket UI 状态 ──
const wsConfigTab = (0, vue_1.ref)(''); // 当前展开的配置面板 Tab
const wsPaused = (0, vue_1.ref)(false); // 是否暂停接收消息
const wsAutoScroll = (0, vue_1.ref)(true); // 是否自动滚动到最新消息
const wsJsonDecode = (0, vue_1.ref)(true); // 是否自动美化 JSON 消息
const wsMsgSearch = (0, vue_1.ref)(''); // 消息搜索关键字
const wsSendSaveHistory = (0, vue_1.ref)(false); // 发送时是否保存到历史
const wsSendInput = (0, vue_1.ref)(''); // 发送框输入内容
const wsSendType = (0, vue_1.ref)('text'); // 发送类型：'text' | 'binary'
const wsMsgWrapRef = (0, vue_1.ref)(null); // 消息列表容器引用
const wsHeadersMode = (0, vue_1.ref)('kv'); // 请求头输入模式：'kv' | 'bulk'
const wsBulkHeadersText = (0, vue_1.ref)(''); // 批量粘贴的请求头原始文本
const wsHeadersCollapsed = (0, vue_1.ref)(false); // 握手头面板内容区是否折叠 ← 新增
// ── 多连接状态池 ──
// key: packetId
// value: { heartbeatTimer, autoSendTimer }
const _wsPool = new Map();
// 每个 packet 独立的连接状态（响应式，驱动模板）
const _wsStateMap = (0, vue_1.reactive)({}); // { [packetId]: 'disconnected'|'connecting'|'connected' }
// ── 内部实例（不暴露给模板） ──
let _wsInstance = null; // 原生 WebSocket / Electron 代理实例
let _wsHeartbeatTimer = null; // 心跳定时器 ID
let _wsAutoSendTimer = null; // 定时发送定时器 ID
// ── 计算属性 ──
// ── 当前 packet 的连接状态（computed，模板直接用 wsConnState） ──
const wsConnState = (0, vue_1.computed)({
    get() { return _wsStateMap[props.activePacketId] ?? 'disconnected'; },
    set(val) { if (props.activePacketId)
        _wsStateMap[props.activePacketId] = val; },
});
/** 过滤 WS 消息列表（按搜索词匹配 data 字段） */
/** 过滤 WS 消息列表 */
// 在 ReplayWebSocket.vue 内部
const filteredWsMessages = (0, vue_1.computed)(() => {
    const pkt = props.activePacket;
    // 必须判断类型，如果当前包不是 WS，直接返回空数组，中断渲染链路
    if (!pkt || pkt.packetType !== 'websocket')
        return [];
    return pkt.wsMessages || [];
});
/** 添加一个新的握手头 */
function addHeader() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    // 核心修复：如果数组不存在，先初始化它
    if (!Array.isArray(pkt.wsHandshakeHeaders)) {
        pkt.wsHandshakeHeaders = [];
    }
    pkt.wsHandshakeHeaders.push({
        key: '',
        value: '',
        enabled: true
    });
    saveCurrentPacket();
}
/** 删除指定索引的握手头 */
function removeHeader(idx) {
    if (props.activePacket?.wsHandshakeHeaders) {
        props.activePacket.wsHandshakeHeaders.splice(idx, 1);
        saveCurrentPacket();
    }
}
// ── 保存代理函数 ──
/** 应用批量粘贴的请求头 */
/** 应用批量粘贴的请求头 (已修正变量名) */
function applyBulkHeaders() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    // 这里之前你写的是 websocketHeaders，会导致逐行编辑列表不刷新
    // 现在统一改为模板里用的 wsHandshakeHeaders
    pkt.wsHandshakeHeaders = (0, tools_1.parseBulkHeaders)(wsBulkHeadersText.value);
    wsHeadersMode.value = 'kv';
    saveCurrentPacket();
}
/** 通知父组件保存当前数据包 */
function saveCurrentPacket() { emit('save-current-packet'); }
/** 如果启用了自动滚动，将消息列表滚动到底部 */
function _scrollWsToBottom() {
    if (!wsAutoScroll.value)
        return;
    (0, vue_1.nextTick)(() => {
        if (wsMsgWrapRef.value)
            wsMsgWrapRef.value.scrollTop = wsMsgWrapRef.value.scrollHeight;
    });
}
// 推送系统消息到指定 packet（不依赖 props.activePacket）
function _pushWsSysMsgTo(pkt, packetId, text) {
    if (!pkt)
        return;
    pkt.wsMessages.push({
        id: Date.now(), dir: 'sys', ts: new Date().toLocaleTimeString(),
        dataType: 'text', data: text, rawBase64: '',
    });
    if (props.activePacketId === packetId)
        _scrollWsToBottom();
}
// ══════════════════════════════════════════
// WebSocket 连接管理
// ══════════════════════════════════════════
/**
 * 建立 WebSocket 连接
 * 通过 Electron preload 暴露的 window.api.createExWebSocket 创建代理连接，
 * 支持自定义握手头和忽略 TLS 证书
 */
async function wsConnect() {
    const pkt = props.activePacket;
    const packetId = props.activePacketId; // 用 packetId 作为 wsId
    if (!pkt || !packetId)
        return;
    if (wsConnState.value !== 'disconnected')
        return;
    wsConnState.value = 'connecting';
    _pushWsSysMsgTo(pkt, packetId, `正在连接到 ${pkt.wsUrl} ...`);
    try {
        const result = await window.api.wsConnect({
            id: packetId,
            url: pkt.wsUrl,
            headers: Object.fromEntries((pkt.wsHandshakeHeaders || [])
                .filter((h) => h.key)
                .map((h) => [h.key, h.value])),
            proxyUrl: props.GConfig?.proxyUrl || '',
            rejectUnauthorized: pkt.wsIgnoreCert !== true,
        });
        if (!result.success)
            throw new Error(result.message || '连接失败');
        _wsStateMap[packetId] = 'connected';
        // 确保 pool 条目存在
        if (!_wsPool.has(packetId))
            _wsPool.set(packetId, { heartbeatTimer: null, autoSendTimer: null });
        _pushWsSysMsgTo(pkt, packetId, '✓ WebSocket 连接已建立');
        // 启动心跳 / 定时发送
        _startWsHeartbeat(pkt, packetId);
        if (pkt.wsAutoSendEnabled)
            _startWsAutoSend(pkt, packetId);
        // ── 注册消息回调 ──
        window.api.onWsMessage(packetId, (data, isBinary) => {
            // 注意：此回调里不要用 props.activePacket，用 pkt 闭包引用
            if (wsPaused.value && props.activePacketId === packetId)
                return;
            let displayData = data;
            if (!isBinary && (data instanceof Uint8Array || ArrayBuffer.isView(data))) {
                displayData = new TextDecoder().decode(new Uint8Array(data));
            }
            pkt.wsMessages.push({
                id: Date.now() + Math.random(),
                dir: 'recv',
                ts: new Date().toLocaleTimeString(),
                dataType: isBinary ? 'binary' : 'text',
                data: displayData,
                rawBase64: isBinary ? uint8ToBase64(new Uint8Array(data)) : '',
            });
            if (props.activePacketId === packetId)
                _scrollWsToBottom();
            saveCurrentPacket();
        });
        window.api.onWsError(packetId, (err) => {
            _pushWsSysMsgTo(pkt, packetId, '⚠ 错误: ' + (err?.message || err || '未知错误'));
        });
        window.api.onWsClose(packetId, (code, reason) => {
            _wsStateMap[packetId] = 'disconnected';
            _stopWsHeartbeat(packetId);
            _stopWsAutoSend(packetId);
            _wsPool.delete(packetId);
            window.api.removeWsListeners?.(packetId);
            _pushWsSysMsgTo(pkt, packetId, `✕ 已断开连接 (代码: ${code}${reason ? ', 原因: ' + reason : ''})`);
        });
    }
    catch (e) {
        _wsStateMap[packetId] = 'disconnected';
        _pushWsSysMsgTo(pkt, packetId, '✕ 连接失败: ' + e?.message);
    }
}
/** 断开 WebSocket 连接 */
function wsDisconnect() {
    const packetId = props.activePacketId;
    if (!packetId)
        return;
    _stopWsHeartbeat(packetId);
    _stopWsAutoSend(packetId);
    window.api.wsClose?.(packetId);
    window.api.removeWsListeners?.(packetId);
    _wsPool.delete(packetId);
    if (_wsStateMap[packetId] !== 'disconnected') {
        _wsStateMap[packetId] = 'disconnected';
        pushWsSysMsg('已主动断开连接');
    }
}
/** 推送系统消息到消息列表（连接/断开/错误提示等） */
// 当前 packet 的快捷版
function pushWsSysMsg(text) {
    _pushWsSysMsgTo(props.activePacket, props.activePacketId, text);
}
// ── 心跳功能 ──
/** 启动自动心跳定时器 */
function _startWsHeartbeat(pkt, packetId) {
    _stopWsHeartbeat(packetId);
    if (!pkt?.wsHeartbeatEnabled || !pkt.wsHeartbeatMsg)
        return;
    const timer = setInterval(() => {
        if (_wsStateMap[packetId] === 'connected') {
            window.api.wsSend(packetId, pkt.wsHeartbeatMsg, false);
            _pushWsSysMsgTo(pkt, packetId, `♡ 心跳已发送: ${pkt.wsHeartbeatMsg}`);
        }
    }, (pkt.wsHeartbeatInterval || 30) * 1000);
    const item = _wsPool.get(packetId);
    if (item)
        item.heartbeatTimer = timer;
    else
        _wsPool.set(packetId, { heartbeatTimer: timer, autoSendTimer: null });
}
/** 停止自动心跳定时器 */
function _stopWsHeartbeat(packetId) {
    const item = _wsPool.get(packetId);
    if (item?.heartbeatTimer) {
        clearInterval(item.heartbeatTimer);
        item.heartbeatTimer = null;
    }
}
// ── 定时发送功能 ──
/** 定时发送开关切换时的回调 */
function onWsAutoSendToggle() {
    const pkt = props.activePacket;
    const packetId = props.activePacketId;
    if (pkt?.wsAutoSendEnabled && _wsStateMap[packetId] === 'connected') {
        _startWsAutoSend(pkt, packetId);
    }
    else {
        _stopWsAutoSend(packetId);
    }
    saveCurrentPacket();
}
/** 启动定时发送定时器 */
function _startWsAutoSend(pkt, packetId) {
    _stopWsAutoSend(packetId);
    if (!pkt?.wsAutoSendEnabled || !pkt.wsAutoSendMsg)
        return;
    const timer = setInterval(() => {
        if (_wsStateMap[packetId] === 'connected') {
            window.api.wsSend(packetId, pkt.wsAutoSendMsg, false);
            pkt.wsMessages.push({
                id: Date.now(), dir: 'send', ts: new Date().toLocaleTimeString(),
                dataType: 'text', data: pkt.wsAutoSendMsg, rawBase64: '',
            });
            if (props.activePacketId === packetId)
                _scrollWsToBottom();
        }
    }, (pkt.wsAutoSendInterval || 5) * 1000);
    const item = _wsPool.get(packetId);
    if (item)
        item.autoSendTimer = timer;
    else
        _wsPool.set(packetId, { heartbeatTimer: null, autoSendTimer: timer });
}
/** 停止定时发送定时器 */
function _stopWsAutoSend(packetId) {
    const item = _wsPool.get(packetId);
    if (item?.autoSendTimer) {
        clearInterval(item.autoSendTimer);
        item.autoSendTimer = null;
    }
}
// ── 消息发送 ──
/** 将 Uint8Array 转换为 Base64 字符串 */
function uint8ToBase64(uint8) {
    let binary = '';
    const len = uint8.byteLength;
    for (let i = 0; i < len; i++) {
        binary += String.fromCharCode(uint8[i]);
    }
    return window.btoa(binary);
}
/** 发送 WebSocket 消息（支持文本和二进制/Hex） */
// ✅ 修改后的 sendWsMessage
async function sendWsMessage() {
    const packetId = props.activePacketId;
    if (_wsStateMap[packetId] !== 'connected')
        return;
    const pkt = props.activePacket;
    if (!wsSendInput.value.trim())
        return;
    let rawBase64 = '';
    const dataType = wsSendType.value;
    try {
        if (dataType === 'binary') {
            const hexParts = wsSendInput.value.trim().split(/\s+/);
            const uint8 = new Uint8Array(hexParts.map(h => parseInt(h, 16)));
            rawBase64 = uint8ToBase64(uint8);
            await window.api.wsSend(packetId, uint8, true);
        }
        else {
            await window.api.wsSend(packetId, wsSendInput.value.trim(), false);
        }
        pkt.wsMessages.push({
            id: Date.now() + Math.random(), dir: 'send',
            ts: new Date().toLocaleTimeString(), dataType,
            data: dataType === 'text' ? wsSendInput.value.trim() : '',
            rawBase64,
        });
        wsSendInput.value = '';
        _scrollWsToBottom();
        saveCurrentPacket();
    }
    catch (e) {
        alert_1.$alert.error('发送失败', e?.message || String(e));
    }
}
/** 清空所有 WebSocket 消息 */
function clearWsMessages() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    pkt.wsMessages = [];
    (0, vue_1.nextTick)(() => {
        console.log('消息已清空');
    });
}
/** 复制 WebSocket 消息内容到剪贴板 */
function copyWsMsg(msg) {
    const text = msg?.dataType === 'binary'
        ? binaryPreview(msg)
        : msg.data;
    navigator.clipboard.writeText(text);
}
// ── 消息渲染与工具函数 ──
/** WS 消息内容渲染（JSON 美化 + 搜索高亮） */
/** WS 消息内容渲染（JSON 美化 + 搜索高亮） */
/** WebSocket 消息内容渲染 */
/** WebSocket 消息内容渲染 */
function renderWsMsgContent(msg) {
    // 1. 极其严格的空值检查
    if (!msg)
        return '';
    // 2. 确保 data 存在且为字符串，哪怕它是 null/undefined/数字/对象，都转为空串或字串
    // 这一步解决了 trim() 报错的问题
    let text = '';
    if (msg.data !== undefined && msg.data !== null) {
        text = String(msg.data);
    }
    // 3. 处理系统消息
    if (msg.dir === 'sys') {
        return `<span style="color:#94a3b8;font-style:italic">${escapeHtml(text)}</span>`;
    }
    // 4. 安全执行 trim
    const trimmedText = text.trim();
    if (!trimmedText)
        return '';
    // 5. JSON 美化逻辑
    if (wsJsonDecode.value && (trimmedText.startsWith('{') || trimmedText.startsWith('['))) {
        try {
            const parsed = JSON.parse(trimmedText);
            text = JSON.stringify(parsed, null, 2);
        }
        catch (e) {
            // 解析失败不处理
        }
    }
    // 6. 转义与搜索高亮
    let escaped = escapeHtml(text);
    if (wsMsgSearch.value) {
        const q = wsMsgSearch.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        const reg = new RegExp(`(${q})`, 'gi');
        escaped = escaped.replace(reg, '<mark class="search-hl">$1</mark>');
    }
    return escaped;
}
/** WS 消息大小计算（支持二进制 Uint8Array 和文本） */
function wsMsgSize(msg) {
    if (msg?.dataType === 'binary' && msg.rawBase64) {
        return base64ByteLen(msg.rawBase64) + ' B';
    }
    return new TextEncoder().encode(msg.data || '').length + ' B';
}
/** Base64 字节长度估算 */
function base64ByteLen(b64) {
    if (!b64)
        return 0;
    const s = b64.replace(/=/g, '');
    return Math.floor(s.length * 3 / 4);
}
/** 二进制消息 Hex 预览（取前 32 字节） */
function binaryPreview(msg) {
    if (!msg.rawBase64)
        return '';
    try {
        const bin = atob(msg.rawBase64);
        const preview = Array.from(bin.slice(0, 32))
            .map(c => c.charCodeAt(0).toString(16).padStart(2, '0').toUpperCase())
            .join(' ');
        return bin.length > 32 ? preview + ' ...' : preview;
    }
    catch {
        return '[invalid binary]';
    }
}
/**
 * 将 Base64 转换为 Hex 预览 + 文本预览
 * 示例输出: E5 B7 A5 ... | 工地施工
 */
function formatToHexDump(b64) {
    if (!b64)
        return '无数据';
    try {
        const binString = atob(b64);
        const bytes = new Uint8Array(binString.length);
        for (let i = 0; i < binString.length; i++) {
            bytes[i] = binString.charCodeAt(i);
        }
        const hexPart = Array.from(bytes)
            .map(b => b.toString(16).padStart(2, '0').toUpperCase())
            .join(' ');
        const decoder = new TextDecoder('utf-8', { fatal: false });
        const textPart = decoder.decode(bytes);
        return `[Text]: ${textPart}\n\n[Hex]: ${hexPart}`;
    }
    catch (e) {
        return '解析失败: ' + (e?.message || String(e));
    }
}
/**
 * 打开二进制 Hex 查看框
 * @param {Object} msg - 消息对象，包含 rawBase64 字段
 */
function openBinaryModal(msg) {
    if (!msg.rawBase64) {
        console.warn('该消息没有二进制数据');
        return;
    }
    const title = `消息详情 — ${msg.dir === 'send' ? '发送' : '接收'} (${wsMsgSize(msg)})`;
    alert_1.$alert.info(title, formatToHexDump(msg.rawBase64), 60000);
}
// ── 通用工具函数 ──
/** HTML 转义（防止 XSS） */
function escapeHtml(str) {
    return (str || '')
        .replace(/&/g, '&amp;').replace(/</g, '&lt;')
        .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}
/** 支持自定义搜索词的高亮函数 */
function highlightSearchInText(text, query) {
    const escaped = escapeHtml(text);
    if (!query)
        return escaped;
    const q = query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    return escaped.replace(new RegExp(q, 'gi'), m => `<mark class="search-hl">${m}</mark>`);
}
/**
 * 从父组件批量设置当前 packet 的配置
 *
 * @param {Object}  config
 * @param {string}  [config.wsUrl]             - WebSocket 地址
 * @param {boolean} [config.ignoreCert]         - 是否忽略 TLS 证书
 * @param {string}  [config.headers]            - 多行握手头文本，格式 "Key: Value\nKey2: Value2"
 * @param {string}  [config.heartbeatMsg]       - 心跳消息内容
 * @param {number}  [config.heartbeatInterval]  - 心跳间隔（秒）
 * @param {boolean} [config.heartbeatEnabled]   - 是否启用心跳
 * @param {string}  [config.sendInput]          - 发送框的文本内容
 */
/**
 * @param {Object} config      - 配置项
 * @param {Object} [targetPkt] - 明确指定要写入的 packet，不传则用当前 activePacket
 */
function applyConfig(config = {}, targetPkt = null) {
    const pkt = targetPkt ?? props.activePacket;
    if (!pkt)
        return;
    if (config.wsUrl !== undefined)
        pkt.wsUrl = config.wsUrl;
    if (config.ignoreCert !== undefined)
        pkt.wsIgnoreCert = config.ignoreCert;
    if (config.headers !== undefined) {
        if (!Array.isArray(pkt.wsHandshakeHeaders)) {
            pkt.wsHandshakeHeaders = [];
        }
        const parsed = (0, tools_1.parseBulkHeaders)(config.headers);
        pkt.wsHandshakeHeaders.splice(0, pkt.wsHandshakeHeaders.length, ...parsed);
        wsHeadersMode.value = 'kv';
        wsBulkHeadersText.value = config.headers;
    }
    if (config.heartbeatMsg !== undefined)
        pkt.wsHeartbeatMsg = config.heartbeatMsg;
    if (config.heartbeatInterval !== undefined)
        pkt.wsHeartbeatInterval = config.heartbeatInterval;
    if (config.heartbeatEnabled !== undefined)
        pkt.wsHeartbeatEnabled = config.heartbeatEnabled;
    if (config.sendInput !== undefined)
        wsSendInput.value = config.sendInput;
    saveCurrentPacket();
}
// ── 生命周期：组件卸载前断开连接并清理定时器 ──
(0, vue_1.onBeforeUnmount)(() => {
    for (const [packetId] of _wsPool) {
        _stopWsHeartbeat(packetId);
        _stopWsAutoSend(packetId);
        window.api.wsClose?.(packetId);
        window.api.removeWsListeners?.(packetId);
    }
    _wsPool.clear();
});
// ── 暴露给父组件调用的方法 ──
const __VLS_exposed = {
    wsDisconnect,
    wsConnState, // 现在是 computed，父组件读到的是当前 packet 的状态
    applyConfig, //父组件设置当前选择页面输入框内容
    disconnectAll: () => {
        for (const [packetId] of _wsPool) {
            _stopWsHeartbeat(packetId);
            _stopWsAutoSend(packetId);
            window.api.wsClose?.(packetId);
            window.api.removeWsListeners?.(packetId);
        }
        _wsPool.clear();
    }
};
defineExpose(__VLS_exposed);
const __VLS_ctx = {
    ...{},
    ...{},
    ...{},
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-panel" },
});
/** @type {__VLS_StyleScopedClasses['ws-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-config-area" },
});
/** @type {__VLS_StyleScopedClasses['ws-config-area']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-conn-bar" },
});
/** @type {__VLS_StyleScopedClasses['ws-conn-bar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "ws-proto-badge" },
    ...{ class: (__VLS_ctx.activePacket.wsUrl.startsWith('wss') ? 'proto-wss' : 'proto-ws') },
});
/** @type {__VLS_StyleScopedClasses['ws-proto-badge']} */ ;
(__VLS_ctx.activePacket.wsUrl.startsWith('wss') ? 'WSS' : 'WS');
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
    ...{ class: "ws-url-input" },
    placeholder: "ws://example.com/ws 或 wss://...",
    disabled: (__VLS_ctx.wsConnState !== 'disconnected'),
});
(__VLS_ctx.activePacket.wsUrl);
/** @type {__VLS_StyleScopedClasses['ws-url-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-option-check" },
    title: "忽略 TLS 证书错误",
});
/** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
    type: "checkbox",
});
(__VLS_ctx.activePacket.wsIgnoreCert);
if (__VLS_ctx.wsConnState === 'disconnected') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.wsConnect) },
        ...{ class: "btn-ws-connect" },
    });
    /** @type {__VLS_StyleScopedClasses['btn-ws-connect']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M5 12h14M12 5l7 7-7 7",
    });
}
else if (__VLS_ctx.wsConnState === 'connecting') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ class: "btn-ws-connecting" },
        disabled: true,
    });
    /** @type {__VLS_StyleScopedClasses['btn-ws-connecting']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "conn-dot-anim" },
    });
    /** @type {__VLS_StyleScopedClasses['conn-dot-anim']} */ ;
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.wsDisconnect) },
        ...{ class: "btn-ws-disconnect" },
    });
    /** @type {__VLS_StyleScopedClasses['btn-ws-disconnect']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "18",
        y1: "6",
        x2: "6",
        y2: "18",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "6",
        y1: "6",
        x2: "18",
        y2: "18",
    });
}
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "ws-status-dot" },
    ...{ class: ({ 'dot-connected': __VLS_ctx.wsConnState === 'connected',
            'dot-connecting': __VLS_ctx.wsConnState === 'connecting',
            'dot-disconnected': __VLS_ctx.wsConnState === 'disconnected' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-status-dot']} */ ;
/** @type {__VLS_StyleScopedClasses['dot-connected']} */ ;
/** @type {__VLS_StyleScopedClasses['dot-connecting']} */ ;
/** @type {__VLS_StyleScopedClasses['dot-disconnected']} */ ;
(__VLS_ctx.wsConnState === 'connected' ? '已连接'
    : __VLS_ctx.wsConnState === 'connecting' ? '连接中'
        : '未连接');
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-collapse-tabs" },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.wsConfigTab = __VLS_ctx.wsConfigTab === 'headers' ? '' : 'headers';
            // @ts-ignore
            [activePacket, activePacket, activePacket, activePacket, saveCurrentPacket, saveCurrentPacket, wsConnState, wsConnState, wsConnState, wsConnState, wsConnState, wsConnState, wsConnState, wsConnState, wsConnect, wsDisconnect, wsConfigTab, wsConfigTab,];
        } },
    ...{ class: "ws-collapse-tab" },
    ...{ class: ({ active: __VLS_ctx.wsConfigTab === 'headers' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
(__VLS_ctx.activePacket.wsHandshakeHeaders?.length || 0);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.wsConfigTab = __VLS_ctx.wsConfigTab === 'heartbeat' ? '' : 'heartbeat';
            // @ts-ignore
            [activePacket, wsConfigTab, wsConfigTab, wsConfigTab,];
        } },
    ...{ class: "ws-collapse-tab" },
    ...{ class: ({ active: __VLS_ctx.wsConfigTab === 'heartbeat' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.wsConfigTab = __VLS_ctx.wsConfigTab === 'auto' ? '' : 'auto';
            // @ts-ignore
            [wsConfigTab, wsConfigTab, wsConfigTab,];
        } },
    ...{ class: "ws-collapse-tab" },
    ...{ class: ({ active: __VLS_ctx.wsConfigTab === 'auto' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
if (__VLS_ctx.wsConfigTab === 'headers') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-headers-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.wsConfigTab === 'headers'))
                    return;
                __VLS_ctx.wsHeadersCollapsed = !__VLS_ctx.wsHeadersCollapsed;
                // @ts-ignore
                [wsConfigTab, wsConfigTab, wsHeadersCollapsed, wsHeadersCollapsed,];
            } },
        ...{ class: "ws-headers-collapse-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-collapse-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "ws-headers-collapse-arrow" },
        ...{ class: ({ 'arrow-collapsed': __VLS_ctx.wsHeadersCollapsed }) },
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2.5",
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-collapse-arrow']} */ ;
    /** @type {__VLS_StyleScopedClasses['arrow-collapsed']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "6 9 12 15 18 9",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-headers-collapse-label" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-collapse-label']} */ ;
    (__VLS_ctx.wsHeadersCollapsed ? '展开请求头编辑器' : '收起请求头编辑器');
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-headers-collapse-count" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-collapse-count']} */ ;
    ((__VLS_ctx.activePacket.wsHandshakeHeaders || []).length);
    let __VLS_0;
    /** @ts-ignore @type { | typeof __VLS_components.transition | typeof __VLS_components.Transition | typeof __VLS_components.transition | typeof __VLS_components.Transition} */
    transition;
    // @ts-ignore
    const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
        name: "ws-headers-slide",
    }));
    const __VLS_2 = __VLS_1({
        name: "ws-headers-slide",
    }, ...__VLS_functionalComponentArgsRest(__VLS_1));
    const { default: __VLS_5 } = __VLS_3.slots;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-headers-scrollable" },
    });
    __VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (!__VLS_ctx.wsHeadersCollapsed) }, null, null);
    /** @type {__VLS_StyleScopedClasses['ws-headers-scrollable']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.wsConfigTab === 'headers'))
                    return;
                __VLS_ctx.wsHeadersMode = 'kv';
                // @ts-ignore
                [activePacket, wsHeadersCollapsed, wsHeadersCollapsed, wsHeadersCollapsed, wsHeadersMode,];
            } },
        ...{ class: (['kv-mode-btn', __VLS_ctx.wsHeadersMode === 'kv' ? 'active' : '']) },
    });
    /** @type {__VLS_StyleScopedClasses['kv-mode-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.wsConfigTab === 'headers'))
                    return;
                __VLS_ctx.wsHeadersMode = 'bulk';
                __VLS_ctx.wsBulkHeadersText = (__VLS_ctx.activePacket.wsHandshakeHeaders || []).map(h => h.key + ': ' + h.value).join('\n');
                // @ts-ignore
                [activePacket, wsHeadersMode, wsHeadersMode, wsBulkHeadersText,];
            } },
        ...{ class: (['kv-mode-btn', __VLS_ctx.wsHeadersMode === 'bulk' ? 'active' : '']) },
    });
    /** @type {__VLS_StyleScopedClasses['kv-mode-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ style: {} },
    });
    (__VLS_ctx.wsHeadersMode === 'bulk' ? '每行格式：Key: Value，点击「解析应用」生效' : '');
    if (__VLS_ctx.wsHeadersMode === 'kv') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "kv-table" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-table']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "kv-header-row" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-header-row']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "kv-th" },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['kv-th']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "kv-th" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-th']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "kv-th" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-th']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "kv-th kv-th-action" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-th']} */ ;
        /** @type {__VLS_StyleScopedClasses['kv-th-action']} */ ;
        for (const [h, idx] of __VLS_vFor((__VLS_ctx.activePacket.wsHandshakeHeaders))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                key: (idx),
                ...{ class: "kv-row" },
            });
            /** @type {__VLS_StyleScopedClasses['kv-row']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
                ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
                ...{ class: "kv-input" },
                placeholder: "Header 名",
            });
            (h.key);
            /** @type {__VLS_StyleScopedClasses['kv-input']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
                ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
                ...{ class: "kv-input" },
                placeholder: "值",
            });
            (h.value);
            /** @type {__VLS_StyleScopedClasses['kv-input']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.wsConfigTab === 'headers'))
                            return;
                        if (!(__VLS_ctx.wsHeadersMode === 'kv'))
                            return;
                        __VLS_ctx.removeHeader(Number(idx));
                        // @ts-ignore
                        [activePacket, saveCurrentPacket, saveCurrentPacket, wsHeadersMode, wsHeadersMode, wsHeadersMode, removeHeader,];
                    } },
                ...{ class: "kv-del-btn" },
            });
            /** @type {__VLS_StyleScopedClasses['kv-del-btn']} */ ;
            // @ts-ignore
            [];
        }
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.addHeader) },
            ...{ class: "kv-add-btn" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-add-btn']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
            value: (__VLS_ctx.wsBulkHeadersText),
            ...{ class: "ws-body-textarea" },
            ...{ style: {} },
            placeholder: "\u76f4\u63a5\u7c98\u8d34\u591a\u884c\u8bf7\u6c42\u5934\uff0c\u4f8b\u5982\uff1a\u000a\u0041\u0075\u0074\u0068\u006f\u0072\u0069\u007a\u0061\u0074\u0069\u006f\u006e\u003a\u0020\u0042\u0065\u0061\u0072\u0065\u0072\u0020\u0065\u0079\u004a\u0068\u0062\u0047\u0063\u0069\u002e\u002e\u002e\u000a\u0043\u006f\u006e\u0074\u0065\u006e\u0074\u002d\u0054\u0079\u0070\u0065\u003a\u0020\u0061\u0070\u0070\u006c\u0069\u0063\u0061\u0074\u0069\u006f\u006e\u002f\u006a\u0073\u006f\u006e\u000a\u0058\u002d\u0043\u0075\u0073\u0074\u006f\u006d\u002d\u0048\u0065\u0061\u0064\u0065\u0072\u003a\u0020\u0076\u0061\u006c\u0075\u0065",
        });
        /** @type {__VLS_StyleScopedClasses['ws-body-textarea']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.applyBulkHeaders) },
            ...{ class: "kv-add-btn" },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['kv-add-btn']} */ ;
    }
    // @ts-ignore
    [wsBulkHeadersText, addHeader, applyBulkHeaders,];
    var __VLS_3;
}
if (__VLS_ctx.wsConfigTab === 'heartbeat') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-heartbeat-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-heartbeat-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "ws-option-check" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
        type: "checkbox",
    });
    (__VLS_ctx.activePacket.wsHeartbeatEnabled);
    if (__VLS_ctx.activePacket.wsHeartbeatEnabled) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "heartbeat-config" },
        });
        /** @type {__VLS_StyleScopedClasses['heartbeat-config']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            ...{ class: "heartbeat-label" },
        });
        /** @type {__VLS_StyleScopedClasses['heartbeat-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
            type: "number",
            ...{ class: "heartbeat-num-input" },
            min: "1",
            max: "3600",
        });
        (__VLS_ctx.activePacket.wsHeartbeatInterval);
        /** @type {__VLS_StyleScopedClasses['heartbeat-num-input']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            ...{ class: "heartbeat-label" },
        });
        /** @type {__VLS_StyleScopedClasses['heartbeat-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
            ...{ class: "heartbeat-msg-input" },
            placeholder: '{"type":"ping"}',
        });
        (__VLS_ctx.activePacket.wsHeartbeatMsg);
        /** @type {__VLS_StyleScopedClasses['heartbeat-msg-input']} */ ;
    }
}
if (__VLS_ctx.wsConfigTab === 'auto') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-auto-send-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-auto-send-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "ws-option-check" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.onWsAutoSendToggle) },
        type: "checkbox",
    });
    (__VLS_ctx.activePacket.wsAutoSendEnabled);
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        type: "number",
        ...{ class: "heartbeat-num-input" },
        min: "1",
        max: "3600",
        ...{ style: {} },
    });
    (__VLS_ctx.activePacket.wsAutoSendInterval);
    /** @type {__VLS_StyleScopedClasses['heartbeat-num-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
        ...{ class: "heartbeat-msg-input" },
        placeholder: "定时发送的内容...",
        ...{ style: {} },
    });
    (__VLS_ctx.activePacket.wsAutoSendMsg);
    /** @type {__VLS_StyleScopedClasses['heartbeat-msg-input']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-messages-wrap" },
    ref: "wsMsgWrapRef",
});
/** @type {__VLS_StyleScopedClasses['ws-messages-wrap']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-msg-toolbar" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['ws-msg-toolbar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.wsPaused = !__VLS_ctx.wsPaused;
            // @ts-ignore
            [activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, saveCurrentPacket, saveCurrentPacket, saveCurrentPacket, saveCurrentPacket, wsConfigTab, wsConfigTab, onWsAutoSendToggle, wsPaused, wsPaused,];
        } },
    ...{ class: "ws-toolbar-btn" },
    ...{ class: ({ active: __VLS_ctx.wsPaused }) },
    title: (__VLS_ctx.wsPaused ? '继续接收消息' : '暂停接收消息'),
});
/** @type {__VLS_StyleScopedClasses['ws-toolbar-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
if (!__VLS_ctx.wsPaused) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "11",
        height: "11",
        viewBox: "0 0 24 24",
        fill: "currentColor",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "6",
        y: "4",
        width: "4",
        height: "16",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "14",
        y: "4",
        width: "4",
        height: "16",
    });
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "11",
        height: "11",
        viewBox: "0 0 24 24",
        fill: "currentColor",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
        points: "5 3 19 12 5 21 5 3",
    });
}
(__VLS_ctx.wsPaused ? '继续' : '暂停');
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.clearWsMessages) },
    ...{ class: "ws-toolbar-btn" },
    title: "清空消息",
});
/** @type {__VLS_StyleScopedClasses['ws-toolbar-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "11",
    height: "11",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "3 6 5 6 21 6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-option-check" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.wsJsonDecode);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-option-check" },
});
/** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.wsAutoScroll);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "ws-msg-count" },
});
/** @type {__VLS_StyleScopedClasses['ws-msg-count']} */ ;
(__VLS_ctx.activePacket.wsMessages.length);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-inline-search" },
});
/** @type {__VLS_StyleScopedClasses['ws-inline-search']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "11",
    cy: "11",
    r: "8",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "21",
    y1: "21",
    x2: "16.65",
    y2: "16.65",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    placeholder: "搜索消息...",
    ...{ class: "ws-search-input" },
});
(__VLS_ctx.wsMsgSearch);
/** @type {__VLS_StyleScopedClasses['ws-search-input']} */ ;
if (__VLS_ctx.wsMsgSearch) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.wsMsgSearch))
                    return;
                __VLS_ctx.wsMsgSearch = '';
                // @ts-ignore
                [activePacket, wsPaused, wsPaused, wsPaused, wsPaused, clearWsMessages, wsJsonDecode, wsAutoScroll, wsMsgSearch, wsMsgSearch, wsMsgSearch,];
            } },
        ...{ class: "ws-search-clear" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-search-clear']} */ ;
}
for (const [msg] of __VLS_vFor((__VLS_ctx.filteredWsMessages))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (msg.id),
        ...{ class: "ws-msg-row" },
        ...{ class: (msg.dir === 'send' ? 'ws-msg-send' : 'ws-msg-recv') },
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-row']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-msg-meta" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-meta']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-msg-dir-badge" },
        ...{ class: (msg.dir === 'send' ? 'badge-send' : 'badge-recv') },
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-dir-badge']} */ ;
    (msg.dir === 'send' ? '↑ 发送' : '↓ 接收');
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-msg-type" },
        ...{ class: (msg?.dataType === 'binary' ? 'type-binary' : 'type-text') },
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-type']} */ ;
    (msg?.dataType === 'binary' ? 'Binary' : 'Text');
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-msg-ts" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-ts']} */ ;
    (msg.ts);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-msg-size" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-size']} */ ;
    (__VLS_ctx.wsMsgSize(msg));
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.copyWsMsg(msg);
                // @ts-ignore
                [filteredWsMessages, wsMsgSize, copyWsMsg,];
            } },
        ...{ class: "ws-msg-copy" },
        title: "复制内容",
    });
    /** @type {__VLS_StyleScopedClasses['ws-msg-copy']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "11",
        height: "11",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "9",
        y: "9",
        width: "13",
        height: "13",
        rx: "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1",
    });
    if (msg?.dataType !== 'binary' && msg?.data != null) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.pre, __VLS_intrinsics.pre)({
            ...{ class: "ws-msg-content" },
        });
        __VLS_asFunctionalDirective(__VLS_directives.vHtml, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.renderWsMsgContent(msg)) }, null, null);
        /** @type {__VLS_StyleScopedClasses['ws-msg-content']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "ws-msg-binary" },
        });
        /** @type {__VLS_StyleScopedClasses['ws-msg-binary']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.code, __VLS_intrinsics.code)({
            ...{ class: "ws-msg-hex-preview" },
        });
        /** @type {__VLS_StyleScopedClasses['ws-msg-hex-preview']} */ ;
        (__VLS_ctx.binaryPreview(msg));
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!!(msg?.dataType !== 'binary' && msg?.data != null))
                        return;
                    __VLS_ctx.openBinaryModal(msg);
                    // @ts-ignore
                    [renderWsMsgContent, binaryPreview, openBinaryModal,];
                } },
            ...{ class: "ws-hex-expand-btn" },
        });
        /** @type {__VLS_StyleScopedClasses['ws-hex-expand-btn']} */ ;
    }
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-send-area" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-area']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-send-toolbar" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-toolbar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-send-type-label" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-type-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "radio",
    value: "text",
});
(__VLS_ctx.wsSendType);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-send-type-label" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-type-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "radio",
    value: "binary",
});
(__VLS_ctx.wsSendType);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-send-type-label" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['ws-send-type-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.wsSendSaveHistory);
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea)({
    ...{ onKeydown: (__VLS_ctx.sendWsMessage) },
    value: (__VLS_ctx.wsSendInput),
    ...{ class: "ws-send-input" },
    ...{ class: ({ 'ws-send-disabled': __VLS_ctx.wsConnState !== 'connected' }) },
    placeholder: (__VLS_ctx.wsSendType === 'text'
        ? '输入消息... Ctrl+Enter 发送'
        : '输入 Hex 字节，如: 48 65 6C 6C 6F  (Ctrl+Enter 发送)'),
    spellcheck: "false",
});
/** @type {__VLS_StyleScopedClasses['ws-send-input']} */ ;
/** @type {__VLS_StyleScopedClasses['ws-send-disabled']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-send-footer" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-footer']} */ ;
if (__VLS_ctx.wsConnState !== 'connected') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-send-offline-hint" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-send-offline-hint']} */ ;
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-send-hint-small" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-send-hint-small']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.sendWsMessage) },
    ...{ class: "btn-send ws-send-btn" },
    disabled: (__VLS_ctx.wsConnState !== 'connected'),
});
/** @type {__VLS_StyleScopedClasses['btn-send']} */ ;
/** @type {__VLS_StyleScopedClasses['ws-send-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "22",
    y1: "2",
    x2: "11",
    y2: "13",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
    points: "22 2 15 22 11 13 2 9 22 2",
});
// @ts-ignore
[wsConnState, wsConnState, wsConnState, wsSendType, wsSendType, wsSendType, wsSendSaveHistory, sendWsMessage, sendWsMessage, wsSendInput,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    setup: () => __VLS_exposed,
    emits: {},
    props: {
        /** 当前活动的数据包对象 */
        activePacket: { type: Object, default: null },
        /** 当前活动的数据包 ID */
        activePacketId: { type: String, default: null },
        /** 全局必要配置信息 */
        GConfig: { type: Object, default: () => ({}) },
    },
});
exports.default = {};
//# sourceMappingURL=ReplayWebSocket.vue.js.map