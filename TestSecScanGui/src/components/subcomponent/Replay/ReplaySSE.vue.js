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
// 1. 引入高亮插件
const useHttpEditor_1 = require("@/components/js/useHttpEditor");
const tools_1 = require("@/components/js/tools");
// 2. 注册指令 (如果插件返回的是指令配置)
const vHttpEditor = useHttpEditor_1.useHttpEditor;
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
// ── SSE UI 状态 ──
const SSEConfigTab = (0, vue_1.ref)(''); // 当前展开的配置面板
const SSEPaused = (0, vue_1.ref)(false); // 是否暂停接收事件
const SSEMsgSearch = (0, vue_1.ref)(''); // 事件搜索关键字
const SSESelectedEvent = (0, vue_1.ref)(null); // 选中的事件（已废弃，保留兼容）
const sseHeadersMode = (0, vue_1.ref)('kv'); // 请求头输入模式：'kv' | 'bulk'
const sseBulkHeadersText = (0, vue_1.ref)(''); // 批量粘贴的请求头原始文本
const sseSendInput = (0, vue_1.ref)(''); // SSE 主动发送内容
const sseRawDetailMsg = (0, vue_1.ref)(null); // 当前查看原始内容的 SSE 事件
const sseAutoScroll = (0, vue_1.ref)(true); // SSE 自动滚动开关
const sseMsgWrapRef = (0, vue_1.ref)(null); // 事件列表容器引用
const sseHeadersCollapsed = (0, vue_1.ref)(false); // 请求头内容区折叠状态 ← 新增
//sse连接池
const _ssePool = new Map();
// 每个 packet 独立维护连接状态
const _sseStateMap = (0, vue_1.reactive)({}); // { [packetId]: 'disconnected'|'connecting'|'connected' }
// ── 内部实例 ──
let _sseAbortCtrl = null; // fetch AbortController
// 2. 定义详情与发送区的 Tab 状态
const sseBottomTab = (0, vue_1.ref)('send'); // 'send' 为发送区, 'detail' 为详情区
const bottomPanelHeight = (0, vue_1.ref)(200); // 初始高度
const activeBottomTab = (0, vue_1.ref)('send'); // 默认显示发送
const bottomHeight = (0, vue_1.ref)(200); // 默认高度
// 引用 DOM
const detailTextareaRef = (0, vue_1.ref)(null);
// 存储编辑器 API 实例
let detailEditorApi = null;
// ── 计算属性 ──
/** 过滤 SSE 事件列表（按搜索词匹配 data / event 字段） */
const filteredSseEvents = (0, vue_1.computed)(() => {
    const pkt = props.activePacket;
    if (!pkt || pkt.packetType !== 'sse')
        return [];
    if (!SSEMsgSearch.value)
        return pkt.sseEvents;
    const q = SSEMsgSearch.value.toLowerCase();
    return pkt.sseEvents.filter((ev) => (ev.data || '').toLowerCase().includes(q) ||
        (ev.event || '').toLowerCase().includes(q));
});
// ── 保存代理函数 ──
const SSEConnState = (0, vue_1.computed)({
    get() {
        return _sseStateMap[props.activePacketId] ?? 'disconnected';
    },
    set(val) {
        if (props.activePacketId) {
            _sseStateMap[props.activePacketId] = val;
        }
    }
});
// ── 工具：生成连接 id ─────────────────────────────────────────
function _newSseId() {
    return 'sse-' + Date.now() + '-' + Math.random().toString(36).slice(2);
}
/** 获取指定 packet 的连接状态（响应式读不到，用 Map 存原始值） */
function _getPoolItem(packetId) {
    return _ssePool.get(packetId) ?? null;
}
/** 判断指定 packet 当前是否有活跃连接 */
function _isPoolConnected(packetId) {
    return _ssePool.has(packetId);
}
/**
 * 初始化详情编辑器
 */
async function initDetailEditor() {
    if (!detailTextareaRef.value)
        return;
    // 参考 HTTP 组件的配置：自动换行、只读
    const ed = (0, useHttpEditor_1.useHttpEditor)(detailTextareaRef, {
        lineWrapping: true,
        readOnly: true, // SSE 详情通常是只读的
        mode: 'application/json' // 默认设为 JSON 模式
    });
    await ed.createEditor();
    detailEditorApi = ed;
}
/** 通知父组件保存当前数据包 */
function saveCurrentPacket() { emit('save-current-packet'); }
//鼠标拖拽逻辑
function startResizing(e) {
    const startY = e.clientY;
    const startHeight = bottomPanelHeight.value;
    const onMouseMove = (moveEvent) => {
        const delta = startY - moveEvent.clientY;
        bottomPanelHeight.value = Math.max(100, Math.min(600, startHeight + delta));
    };
    const onMouseUp = () => {
        document.removeEventListener('mousemove', onMouseMove);
        document.removeEventListener('mouseup', onMouseUp);
    };
    document.addEventListener('mousemove', onMouseMove);
    document.addEventListener('mouseup', onMouseUp);
}
// 提供一个格式化函数，确保传给高亮器的是美化后的文本
function formatSseDetail(ev) {
    if (!ev || !ev.data)
        return '';
    let text = ev.data;
    try {
        // 强制美化 JSON
        const parsed = JSON.parse(text);
        return JSON.stringify(parsed, null, 2);
    }
    catch (e) {
        return text; // 非 JSON 则原样输出
    }
}
// ══════════════════════════════════════════
// SSE 连接（使用 fetch + ReadableStream，支持自定义 Header 和 POST）
// ══════════════════════════════════════════
/** 建立 SSE 连接（通过主进程，支持代理 + 忽略证书） */
async function sseConnect() {
    const pkt = props.activePacket;
    const packetId = props.activePacketId;
    if (!pkt || !packetId)
        return;
    if (SSEConnState.value !== 'disconnected')
        return;
    SSEConnState.value = 'connecting';
    const id = _newSseId();
    // 写入连接池（timer 先占位）
    _ssePool.set(packetId, { connId: id, autoReconnectTimer: null });
    // ── 构造请求头 ────────────────────────────────────────────
    const headers = {};
    (pkt.sseHeaders || []).filter((h) => h.enabled && h.key).forEach((h) => {
        headers[h.key] = h.value;
    });
    let body;
    if ((pkt.sseMethod || 'GET') === 'POST' && pkt.sseSendText) {
        body = pkt.sseSendText;
        if (pkt.sseBodyFormat === 'json') {
            headers['Content-Type'] = 'application/json';
        }
        else if (pkt.sseBodyFormat === 'form') {
            headers['Content-Type'] = 'application/x-www-form-urlencoded';
        }
    }
    let buffer = '';
    // ── data ─────────────────────────────────────────────────
    window.api.onSseData(id, (base64Chunk) => {
        // 确认连接池里这个 packetId 对应的还是当前 connId（防止重连串台）
        if (_ssePool.get(packetId)?.connId !== id)
            return;
        if (SSEPaused.value && props.activePacketId === packetId)
            return;
        const bytes = Uint8Array.from(atob(base64Chunk), (c) => c.charCodeAt(0));
        const isLikelyBinary = !bytes.every((b) => b === 0x09 || b === 0x0A || b === 0x0D || (b >= 0x20 && b <= 0x7E) || b >= 0x80);
        if (isLikelyBinary) {
            pkt.sseEvents.push({
                id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(),
                event: 'binary', data: '', rawBase64: base64Chunk,
            });
            if (props.activePacketId === packetId)
                _scrollSseToBottom();
            return;
        }
        buffer += new TextDecoder().decode(bytes);
        const blocks = buffer.split(/\n\n/);
        buffer = blocks.pop() ?? '';
        for (const block of blocks) {
            if (!block.trim())
                continue;
            const ev = {
                id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(),
                event: 'message', data: '', rawBase64: '',
            };
            for (const line of block.split('\n')) {
                if (line.startsWith('event:'))
                    ev.event = line.slice(6).trim();
                else if (line.startsWith('data:'))
                    ev.data += (ev.data ? '\n' : '') + line.slice(5).trim();
                else if (line.startsWith('id:'))
                    ev.sseId = line.slice(3).trim();
                else if (line.startsWith(':'))
                    ev.comment = line.slice(1).trim();
            }
            if (ev.data || ev.rawBase64) {
                pkt.sseEvents.push(ev);
                if (props.activePacketId === packetId)
                    _scrollSseToBottom();
                saveCurrentPacket();
            }
        }
    });
    // ── end ───────────────────────────────────────────────────
    window.api.onSseEnd(id, () => {
        if (_ssePool.get(packetId)?.connId !== id)
            return;
        _sseStateMap[packetId] = 'disconnected';
        _pushSseSysEventTo(pkt, packetId, '✕ 连接已关闭');
        window.api.removeSseListeners(id);
        _ssePool.delete(packetId);
        if (pkt.sseAutoReconnect) {
            _pushSseSysEventTo(pkt, packetId, '⟳ 3秒后自动重连...');
            const timer = setTimeout(() => {
                // 切回去再重连（activePacket 可能已切走，但 pkt 引用还在）
                _ssePool.delete(packetId); // 清除旧条目，让 sseConnect 可以进入
                _sseStateMap[packetId] = 'disconnected';
                // 只有当前正在查看该 packet 时才自动重连视图；
                // 但无论如何都重建连接
                _sseConnectForPacket(pkt, packetId);
            }, 3000);
            // 暂存 timer（此时 pool 已 delete，重新 set）
            _ssePool.set(packetId, { connId: null, autoReconnectTimer: timer });
        }
    });
    // ── error ─────────────────────────────────────────────────
    window.api.onSseError(id, (msg) => {
        if (_ssePool.get(packetId)?.connId !== id)
            return;
        _pushSseSysEventTo(pkt, packetId, '⚠ 连接错误: ' + msg);
        _sseStateMap[packetId] = 'disconnected';
        window.api.removeSseListeners(id);
        _ssePool.delete(packetId);
    });
    // ── 发起连接 ──────────────────────────────────────────────
    const result = await window.api.sseConnect({
        id,
        url: pkt.SSEUrl,
        method: pkt.sseMethod || 'GET',
        headers,
        body,
        rejectUnauthorized: !pkt.sseIgnoreCert,
        proxyUrl: props.GConfig.proxyUrl || '',
    });
    if (result.success) {
        _sseStateMap[packetId] = 'connected';
        _pushSseSysEventTo(pkt, packetId, '✓ SSE 连接已建立');
    }
    else {
        _sseStateMap[packetId] = 'disconnected';
        _pushSseSysEventTo(pkt, packetId, '⚠ 连接失败: ' + result.message);
        window.api.removeSseListeners(id);
        _ssePool.delete(packetId);
    }
}
// 自动重连时直接传入 pkt / packetId，不依赖当前视图的 props
async function _sseConnectForPacket(pkt, packetId) {
    // 临时把 activePacketId 的状态写好，再调用 sseConnect 逻辑
    // 最简单的做法：把逻辑内联（sseConnect 本身读 props，重连时 props 可能已变）
    // 所以这里直接重复核心逻辑，packetId / pkt 由参数传入
    if (_ssePool.has(packetId) && _ssePool.get(packetId).connId)
        return; // 已有连接
    _sseStateMap[packetId] = 'connecting';
    const id = _newSseId();
    _ssePool.set(packetId, { connId: id, autoReconnectTimer: null });
    const headers = {};
    (pkt.sseHeaders || []).filter((h) => h.enabled && h.key).forEach((h) => {
        headers[h.key] = h.value;
    });
    let body;
    if ((pkt.sseMethod || 'GET') === 'POST' && pkt.sseSendText) {
        body = pkt.sseSendText;
        if (pkt.sseBodyFormat === 'json')
            headers['Content-Type'] = 'application/json';
        else if (pkt.sseBodyFormat === 'form')
            headers['Content-Type'] = 'application/x-www-form-urlencoded';
    }
    let buffer = '';
    window.api.onSseData(id, (base64Chunk) => {
        if (_ssePool.get(packetId)?.connId !== id)
            return;
        const bytes = Uint8Array.from(atob(base64Chunk), (c) => c.charCodeAt(0));
        const isLikelyBinary = !bytes.every((b) => b === 0x09 || b === 0x0A || b === 0x0D || (b >= 0x20 && b <= 0x7E) || b >= 0x80);
        if (isLikelyBinary) {
            pkt.sseEvents.push({ id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(), event: 'binary', data: '', rawBase64: base64Chunk });
            if (props.activePacketId === packetId)
                _scrollSseToBottom();
            return;
        }
        buffer += new TextDecoder().decode(bytes);
        const blocks = buffer.split(/\n\n/);
        buffer = blocks.pop() ?? '';
        for (const block of blocks) {
            if (!block.trim())
                continue;
            const ev = { id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(), event: 'message', data: '', rawBase64: '' };
            for (const line of block.split('\n')) {
                if (line.startsWith('event:'))
                    ev.event = line.slice(6).trim();
                else if (line.startsWith('data:'))
                    ev.data += (ev.data ? '\n' : '') + line.slice(5).trim();
                else if (line.startsWith('id:'))
                    ev.sseId = line.slice(3).trim();
                else if (line.startsWith(':'))
                    ev.comment = line.slice(1).trim();
            }
            if (ev.data || ev.rawBase64) {
                pkt.sseEvents.push(ev);
                if (props.activePacketId === packetId)
                    _scrollSseToBottom();
                saveCurrentPacket();
            }
        }
    });
    window.api.onSseEnd(id, () => {
        if (_ssePool.get(packetId)?.connId !== id)
            return;
        _sseStateMap[packetId] = 'disconnected';
        _pushSseSysEventTo(pkt, packetId, '✕ 连接已关闭');
        window.api.removeSseListeners(id);
        _ssePool.delete(packetId);
        if (pkt.sseAutoReconnect) {
            _pushSseSysEventTo(pkt, packetId, '⟳ 3秒后自动重连...');
            const timer = setTimeout(() => {
                _ssePool.delete(packetId);
                _sseStateMap[packetId] = 'disconnected';
                _sseConnectForPacket(pkt, packetId);
            }, 3000);
            _ssePool.set(packetId, { connId: null, autoReconnectTimer: timer });
        }
    });
    window.api.onSseError(id, (msg) => {
        if (_ssePool.get(packetId)?.connId !== id)
            return;
        _pushSseSysEventTo(pkt, packetId, '⚠ 连接错误: ' + msg);
        _sseStateMap[packetId] = 'disconnected';
        window.api.removeSseListeners(id);
        _ssePool.delete(packetId);
    });
    const result = await window.api.sseConnect({ id, url: pkt.SSEUrl, method: pkt.sseMethod || 'GET', headers, body, rejectUnauthorized: !pkt.sseIgnoreCert, proxyUrl: pkt.sseProxyUrl || '' });
    if (result.success) {
        _sseStateMap[packetId] = 'connected';
        _pushSseSysEventTo(pkt, packetId, '✓ SSE 连接已建立');
    }
    else {
        _sseStateMap[packetId] = 'disconnected';
        _pushSseSysEventTo(pkt, packetId, '⚠ 连接失败: ' + result.message);
        window.api.removeSseListeners(id);
        _ssePool.delete(packetId);
    }
}
/** 断开 SSE 连接 */
/** 断开当前视图对应的 SSE 连接 */
function sseDisconnect() {
    const packetId = props.activePacketId;
    if (!packetId)
        return;
    const item = _ssePool.get(packetId);
    if (item) {
        clearTimeout(item.autoReconnectTimer);
        if (item.connId) {
            window.api.sseDisconnectMain(item.connId);
            window.api.removeSseListeners(item.connId);
        }
        _ssePool.delete(packetId);
    }
    _sseStateMap[packetId] = 'disconnected';
}
/** 推送系统事件到事件列表 */
function _pushSseSysEventTo(pkt, packetId, msg) {
    if (!pkt)
        return;
    pkt.sseEvents.push({
        id: Date.now(), ts: new Date().toLocaleTimeString(),
        event: 'sys', data: msg, rawBase64: '',
    });
    // 只有当前正在看这个 packet 才滚动
    if (props.activePacketId === packetId)
        _scrollSseToBottom();
}
/** 如果启用了自动滚动，将事件列表滚动到底部 */
function _scrollSseToBottom() {
    if (!sseAutoScroll.value)
        return;
    (0, vue_1.nextTick)(() => {
        if (sseMsgWrapRef.value)
            sseMsgWrapRef.value.scrollTop = sseMsgWrapRef.value.scrollHeight;
    });
}
/** 清空所有 SSE 事件 */
function clearSseEvents() {
    const pkt = props.activePacket;
    if (pkt)
        pkt.sseEvents = [];
    SSESelectedEvent.value = null;
}
/** 复制 SSE 事件内容到剪贴板 */
function copySseEvent(ev) {
    navigator.clipboard.writeText(ev.data || '');
}
// ── 请求头批量操作 ──
/** 应用批量粘贴的请求头 */
function applyBulkHeaders() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    pkt.sseHeaders = (0, tools_1.parseBulkHeaders)(sseBulkHeadersText.value);
    sseHeadersMode.value = 'kv';
    saveCurrentPacket();
}
// ── 主动发送调试消息 ──
/**
 * SSE 主动发送消息（通过独立 POST 请求调试）
 * SSE 协议本身是服务器→客户端单向推送，
 * 此功能是向同一 URL 发一个单独的 POST，用于触发服务端事件
 */
async function sseSendMessage() {
    const pkt = props.activePacket;
    if (!sseSendInput.value.trim())
        return;
    const headers = {};
    (pkt.sseHeaders || []).filter((h) => h.enabled && h.key).forEach((h) => {
        headers[h.key] = h.value;
    });
    if (!headers['Content-Type'])
        headers['Content-Type'] = 'application/json';
    try {
        await fetch(pkt.SSEUrl, {
            method: 'POST',
            headers,
            body: sseSendInput.value.trim(),
        });
        pkt.sseEvents.push({
            id: Date.now() + Math.random(),
            ts: new Date().toLocaleTimeString(),
            event: 'sent',
            data: sseSendInput.value.trim(),
            rawBase64: '',
        });
        sseSendInput.value = '';
        _scrollSseToBottom();
        saveCurrentPacket();
    }
    catch (e) {
        pushSseSysEvent('⚠ 发送失败: ' + e.message);
    }
}
// 保留一个便捷版供模板里其他地方调用（如 clearSseEvents 附近不需要改）
function pushSseSysEvent(msg) {
    _pushSseSysEventTo(props.activePacket, props.activePacketId, msg);
}
// ── 事件渲染与工具函数 ──
/** 渲染 SSE 事件数据（JSON美化 + 搜索高亮） */
function renderSseData(ev, fullFormat = false) {
    if (ev.event === 'sys')
        return `<span style="color:#94a3b8;font-style:italic">${escapeHtml(ev.data)}</span>`;
    let text = ev.data || '';
    const useJson = props.activePacket?.sseJsonDecode;
    if (useJson || fullFormat) {
        try {
            const parsed = JSON.parse(text);
            text = JSON.stringify(parsed, fullFormat ? null : undefined, fullFormat ? 2 : undefined);
        }
        catch { }
    }
    return highlightSearchInText(text, SSEMsgSearch.value);
}
/** SSE 事件大小计算 */
function ssEventSize(ev) {
    if (ev.rawBase64)
        return base64ByteLen(ev.rawBase64) + ' B';
    return new TextEncoder().encode(ev.data || '').length + ' B';
}
/** Base64 字节长度估算 */
function base64ByteLen(b64) {
    if (!b64)
        return 0;
    const s = b64.replace(/=/g, '');
    return Math.floor(s.length * 3 / 4);
}
/** 打开二进制 Hex 查看弹窗（SSE） */
function openSseBinaryModal(ev) {
    // 直接在弹窗中展示原始内容
    sseRawDetailMsg.value = ev;
}
// ── 通用工具函数 ──
/** HTML 转义 */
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
 * @param {string}  [config.SSEUrl]            - SSE 请求地址
 * @param {string}  [config.sseMethod]         - 请求方法 'GET' | 'POST'
 * @param {string}  [config.headers]           - 多行请求头文本，格式 "Key: Value\nKey2: Value2"
 * @param {string}  [config.sseSendText]       - POST Body 内容
 * @param {string}  [config.sseBodyFormat]     - Body 格式 'none' | 'json' | 'form'
 * @param {string}  [config.sendInput]         - 发送调试区的文本内容
 * @param {boolean} [config.sseAutoScroll]     - 是否自动滚动
 * @param {boolean} [config.sseAutoReconnect]  - 断线自动重连
 * @param {boolean} [config.sseJsonDecode]     - JSON 自动美化
 * @param {boolean} [config.sseShowRaw]        - 显示原始 SSE 帧
 * @param {boolean} [config.sseIgnoreCert]     - 忽略 TLS 证书
 * @param {Object}  [targetPkt]                - 明确指定要写入的 packet，不传则用当前 activePacket
 */
function applyConfig(config = {}, targetPkt = null) {
    const pkt = targetPkt ?? props.activePacket;
    if (!pkt)
        return;
    if (config.SSEUrl !== undefined)
        pkt.SSEUrl = config.SSEUrl;
    if (config.sseMethod !== undefined)
        pkt.sseMethod = config.sseMethod;
    if (config.sseIgnoreCert !== undefined)
        pkt.sseIgnoreCert = config.sseIgnoreCert;
    if (config.headers !== undefined) {
        if (!Array.isArray(pkt.sseHeaders))
            pkt.sseHeaders = [];
        const parsed = (0, tools_1.parseBulkHeaders)(config.headers);
        pkt.sseHeaders.splice(0, pkt.sseHeaders.length, ...parsed);
        sseBulkHeadersText.value = config.headers; // 同步批量文本框
        sseHeadersMode.value = 'kv';
    }
    if (config.sseSendText !== undefined)
        pkt.sseSendText = config.sseSendText;
    if (config.sseBodyFormat !== undefined)
        pkt.sseBodyFormat = config.sseBodyFormat;
    if (config.sendInput !== undefined)
        sseSendInput.value = config.sendInput;
    if (config.sseAutoScroll !== undefined)
        sseAutoScroll.value = config.sseAutoScroll;
    if (config.sseAutoReconnect !== undefined)
        pkt.sseAutoReconnect = config.sseAutoReconnect;
    if (config.sseJsonDecode !== undefined)
        pkt.sseJsonDecode = config.sseJsonDecode;
    if (config.sseShowRaw !== undefined)
        pkt.sseShowRaw = config.sseShowRaw;
    saveCurrentPacket();
}
// 4. 获取高亮组件内容 (假设 _useHttpEditor 是一个返回组件或指令的工具)
// 如果它是指令，在模板中使用 v-highlight；如果是组件，确保已注册。
// 这里我们处理渲染逻辑：
function getHighlitContent(ev) {
    if (!ev)
        return '';
    let text = ev.data || '';
    try {
        // 尝试格式化 JSON
        const parsed = JSON.parse(text);
        text = JSON.stringify(parsed, null, 2);
    }
    catch (e) { }
    return text;
}
// 高度拉伸逻辑
function initResize(e) {
    const startY = e.clientY;
    const startHeight = bottomHeight.value;
    const onMouseMove = (moveEvent) => {
        // 向上拖拽增加高度
        const delta = startY - moveEvent.clientY;
        const newHeight = startHeight + delta;
        // 限制高度范围 100px - 600px
        if (newHeight > 100 && newHeight < 600) {
            bottomHeight.value = newHeight;
        }
    };
    const onMouseUp = () => {
        document.removeEventListener('mousemove', onMouseMove);
        document.removeEventListener('mouseup', onMouseUp);
    };
    document.addEventListener('mousemove', onMouseMove);
    document.addEventListener('mouseup', onMouseUp);
}
// 监听消息选中：点击列表消息时，自动切换到“详情”Tab
/**
 * 监听选中消息的变化
 */
(0, vue_1.watch)(() => sseRawDetailMsg.value, async (newMsg) => {
    if (!newMsg)
        return;
    // 1. 切换到详情 Tab
    sseBottomTab.value = 'detail';
    // 2. 等待 DOM 渲染（如果是第一次点击，v-if 刚转为 true）
    await (0, vue_1.nextTick)();
    // 3. 如果实例不存在则初始化
    if (!detailEditorApi) {
        await initDetailEditor();
    }
    // 4. 格式化并填充内容
    if (detailEditorApi) {
        const content = formatSseDetail(newMsg);
        detailEditorApi.setValue(content);
        // 5. 自动识别并设置高亮模式 (如果是 JSON 则高亮)
        const cm = detailEditorApi.getEditor?.();
        if (cm) {
            try {
                JSON.parse(newMsg.data);
                cm.setOption('mode', 'application/json');
            }
            catch (e) {
                cm.setOption('mode', 'text/plain');
            }
            // 强制刷新布局，防止样式错位
            setTimeout(() => cm.refresh(), 10);
        }
    }
});
// ── 生命周期：组件卸载前断开连接并清理定时器 ──
(0, vue_1.onBeforeUnmount)(() => {
    // 断开连接池里所有活跃连接
    for (const [, item] of _ssePool) {
        clearTimeout(item.autoReconnectTimer);
        if (item.connId) {
            window.api.sseDisconnectMain(item.connId);
            window.api.removeSseListeners(item.connId);
        }
    }
    _ssePool.clear();
    if (detailEditorApi?.destroy)
        detailEditorApi.destroy();
});
// ── 暴露给父组件调用的方法 ──
const __VLS_exposed = {
    sseDisconnect,
    SSEConnState, // 现在是 computed，父组件读到的是当前 packet 的状态
    applyConfig,
    disconnectAll: () => {
        for (const [, item] of _ssePool) {
            clearTimeout(item.autoReconnectTimer);
            if (item.connId) {
                window.api.sseDisconnectMain(item.connId);
                window.api.removeSseListeners(item.connId);
            }
        }
        _ssePool.clear();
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
    ...{ class: "sse-panel" },
});
/** @type {__VLS_StyleScopedClasses['sse-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-config-area" },
});
/** @type {__VLS_StyleScopedClasses['sse-config-area']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-conn-bar" },
});
/** @type {__VLS_StyleScopedClasses['sse-conn-bar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "sse-method-select-wrap" },
});
/** @type {__VLS_StyleScopedClasses['sse-method-select-wrap']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
    value: (__VLS_ctx.activePacket.sseMethod),
    ...{ class: "sse-method-select" },
    disabled: (__VLS_ctx.SSEConnState !== 'disconnected'),
});
/** @type {__VLS_StyleScopedClasses['sse-method-select']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
    ...{ class: "sse-url-input" },
    placeholder: "http://example.com/events",
    disabled: (__VLS_ctx.SSEConnState !== 'disconnected'),
});
(__VLS_ctx.activePacket.SSEUrl);
/** @type {__VLS_StyleScopedClasses['sse-url-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ws-option-check" },
    title: "忽略 TLS 证书（仅 Electron）",
});
/** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
    type: "checkbox",
});
(__VLS_ctx.activePacket.sseIgnoreCert);
if (__VLS_ctx.SSEConnState === 'disconnected') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.sseConnect) },
        ...{ class: "btn-ws-connect btn-sse-connect" },
    });
    /** @type {__VLS_StyleScopedClasses['btn-ws-connect']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-sse-connect']} */ ;
}
else if (__VLS_ctx.SSEConnState === 'connecting') {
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
        ...{ onClick: (__VLS_ctx.sseDisconnect) },
        ...{ class: "btn-ws-disconnect" },
    });
    /** @type {__VLS_StyleScopedClasses['btn-ws-disconnect']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "ws-status-dot" },
    ...{ class: ({ 'dot-connected': __VLS_ctx.SSEConnState === 'connected',
            'dot-connecting': __VLS_ctx.SSEConnState === 'connecting',
            'dot-disconnected': __VLS_ctx.SSEConnState === 'disconnected' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-status-dot']} */ ;
/** @type {__VLS_StyleScopedClasses['dot-connected']} */ ;
/** @type {__VLS_StyleScopedClasses['dot-connecting']} */ ;
/** @type {__VLS_StyleScopedClasses['dot-disconnected']} */ ;
(__VLS_ctx.SSEConnState === 'connected' ? '已连接'
    : __VLS_ctx.SSEConnState === 'connecting' ? '连接中' : '未连接');
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-collapse-tabs" },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.SSEConfigTab = __VLS_ctx.SSEConfigTab === 'headers' ? '' : 'headers';
            // @ts-ignore
            [saveCurrentPacket, saveCurrentPacket, saveCurrentPacket, activePacket, activePacket, activePacket, SSEConnState, SSEConnState, SSEConnState, SSEConnState, SSEConnState, SSEConnState, SSEConnState, SSEConnState, SSEConnState, sseConnect, sseDisconnect, SSEConfigTab, SSEConfigTab,];
        } },
    ...{ class: "ws-collapse-tab" },
    ...{ class: ({ active: __VLS_ctx.SSEConfigTab === 'headers' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
(__VLS_ctx.activePacket.sseHeaders?.length || 0);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.SSEConfigTab = __VLS_ctx.SSEConfigTab === 'body' ? '' : 'body';
            // @ts-ignore
            [activePacket, SSEConfigTab, SSEConfigTab, SSEConfigTab,];
        } },
    ...{ class: "ws-collapse-tab" },
    ...{ class: ({ active: __VLS_ctx.SSEConfigTab === 'body' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
(__VLS_ctx.activePacket.sseSendText ? ' ●' : '');
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.SSEConfigTab = __VLS_ctx.SSEConfigTab === 'options' ? '' : 'options';
            // @ts-ignore
            [activePacket, SSEConfigTab, SSEConfigTab, SSEConfigTab,];
        } },
    ...{ class: "ws-collapse-tab" },
    ...{ class: ({ active: __VLS_ctx.SSEConfigTab === 'options' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-collapse-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
if (__VLS_ctx.SSEConfigTab === 'headers') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-headers-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.SSEConfigTab === 'headers'))
                    return;
                __VLS_ctx.sseHeadersCollapsed = !__VLS_ctx.sseHeadersCollapsed;
                // @ts-ignore
                [SSEConfigTab, SSEConfigTab, sseHeadersCollapsed, sseHeadersCollapsed,];
            } },
        ...{ class: "ws-headers-collapse-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-collapse-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "ws-headers-collapse-arrow" },
        ...{ class: ({ 'arrow-collapsed': __VLS_ctx.sseHeadersCollapsed }) },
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
    (__VLS_ctx.sseHeadersCollapsed ? '展开请求头编辑器' : '收起请求头编辑器');
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-headers-collapse-count" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-headers-collapse-count']} */ ;
    ((__VLS_ctx.activePacket.sseHeaders || []).length);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.SSEConfigTab === 'headers'))
                    return;
                __VLS_ctx.SSEConfigTab = '';
                // @ts-ignore
                [activePacket, SSEConfigTab, sseHeadersCollapsed, sseHeadersCollapsed,];
            } },
        ...{ class: "kv-mode-btn" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['kv-mode-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "11",
        height: "11",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2.5",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "18 15 12 9 6 15",
    });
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
        ...{ class: "ws-headers-scroll-body" },
    });
    __VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (!__VLS_ctx.sseHeadersCollapsed) }, null, null);
    /** @type {__VLS_StyleScopedClasses['ws-headers-scroll-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.SSEConfigTab === 'headers'))
                    return;
                __VLS_ctx.sseHeadersMode = 'kv';
                // @ts-ignore
                [sseHeadersCollapsed, sseHeadersMode,];
            } },
        ...{ class: (['kv-mode-btn', __VLS_ctx.sseHeadersMode === 'kv' ? 'active' : '']) },
    });
    /** @type {__VLS_StyleScopedClasses['kv-mode-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.SSEConfigTab === 'headers'))
                    return;
                __VLS_ctx.sseHeadersMode = 'bulk';
                __VLS_ctx.sseBulkHeadersText = (__VLS_ctx.activePacket.sseHeaders || []).map(h => h.key + ': ' + h.value).join('\n');
                // @ts-ignore
                [activePacket, sseHeadersMode, sseHeadersMode, sseBulkHeadersText,];
            } },
        ...{ class: (['kv-mode-btn', __VLS_ctx.sseHeadersMode === 'bulk' ? 'active' : '']) },
    });
    /** @type {__VLS_StyleScopedClasses['kv-mode-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ style: {} },
    });
    (__VLS_ctx.sseHeadersMode === 'bulk' ? '每行格式：Key: Value，点击「解析应用」生效' : '');
    if (__VLS_ctx.sseHeadersMode === 'kv') {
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
        for (const [h, idx] of __VLS_vFor((__VLS_ctx.activePacket.sseHeaders))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                key: (idx),
                ...{ class: "kv-row" },
            });
            /** @type {__VLS_StyleScopedClasses['kv-row']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
                type: "checkbox",
                ...{ style: {} },
            });
            (h.enabled);
            __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
                ...{ class: "kv-input" },
                placeholder: "如 Authorization",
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
                        if (!(__VLS_ctx.SSEConfigTab === 'headers'))
                            return;
                        if (!(__VLS_ctx.sseHeadersMode === 'kv'))
                            return;
                        __VLS_ctx.activePacket.sseHeaders.splice(idx, 1);
                        // @ts-ignore
                        [saveCurrentPacket, activePacket, activePacket, sseHeadersMode, sseHeadersMode, sseHeadersMode,];
                    } },
                ...{ class: "kv-del-btn" },
            });
            /** @type {__VLS_StyleScopedClasses['kv-del-btn']} */ ;
            // @ts-ignore
            [];
        }
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.SSEConfigTab === 'headers'))
                        return;
                    if (!(__VLS_ctx.sseHeadersMode === 'kv'))
                        return;
                    __VLS_ctx.activePacket.sseHeaders.push({ key: '', value: '', enabled: true });
                    // @ts-ignore
                    [activePacket,];
                } },
            ...{ class: "kv-add-btn" },
        });
        /** @type {__VLS_StyleScopedClasses['kv-add-btn']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
            value: (__VLS_ctx.sseBulkHeadersText),
            ...{ class: "sse-body-textarea" },
            ...{ style: {} },
            placeholder: "\u76f4\u63a5\u7c98\u8d34\u591a\u884c\u8bf7\u6c42\u5934\uff0c\u4f8b\u5982\uff1a\u000a\u0041\u0075\u0074\u0068\u006f\u0072\u0069\u007a\u0061\u0074\u0069\u006f\u006e\u003a\u0020\u0042\u0065\u0061\u0072\u0065\u0072\u0020\u0065\u0079\u004a\u0068\u0062\u0047\u0063\u0069\u002e\u002e\u002e\u000a\u0043\u006f\u006e\u0074\u0065\u006e\u0074\u002d\u0054\u0079\u0070\u0065\u003a\u0020\u0061\u0070\u0070\u006c\u0069\u0063\u0061\u0074\u0069\u006f\u006e\u002f\u006a\u0073\u006f\u006e\u000a\u0058\u002d\u0043\u0075\u0073\u0074\u006f\u006d\u002d\u0048\u0065\u0061\u0064\u0065\u0072\u003a\u0020\u0076\u0061\u006c\u0075\u0065",
        });
        /** @type {__VLS_StyleScopedClasses['sse-body-textarea']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.applyBulkHeaders) },
            ...{ class: "kv-add-btn" },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['kv-add-btn']} */ ;
    }
    // @ts-ignore
    [sseBulkHeadersText, applyBulkHeaders,];
    var __VLS_3;
}
if (__VLS_ctx.SSEConfigTab === 'body') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "sse-body-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-body-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "sse-body-format-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-body-format-bar']} */ ;
    for (const [f] of __VLS_vFor((['none', 'json', 'form']))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            key: (f),
            ...{ class: "ws-send-type-label" },
        });
        /** @type {__VLS_StyleScopedClasses['ws-send-type-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
            type: "radio",
            value: (f),
        });
        (__VLS_ctx.activePacket.sseBodyFormat);
        (f === 'none' ? 'Raw' : f.toUpperCase());
        // @ts-ignore
        [saveCurrentPacket, activePacket, SSEConfigTab,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea)({
        ...{ onBlur: (__VLS_ctx.saveCurrentPacket) },
        value: (__VLS_ctx.activePacket.sseSendText),
        ...{ class: "sse-body-textarea" },
        placeholder: (__VLS_ctx.activePacket.sseBodyFormat === 'json'
            ? '{\n  &quot;key&quot;: &quot;value&quot;\n}'
            : __VLS_ctx.activePacket.sseBodyFormat === 'form'
                ? 'key=value&key2=value2'
                : '请求 Body...'),
        spellcheck: "false",
    });
    /** @type {__VLS_StyleScopedClasses['sse-body-textarea']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "sse-body-footer" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-body-footer']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-send-hint-small" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-send-hint-small']} */ ;
}
if (__VLS_ctx.SSEConfigTab === 'options') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "sse-options-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-options-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "ws-option-check" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
        type: "checkbox",
    });
    (__VLS_ctx.activePacket.sseAutoReconnect);
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "ws-option-check" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
        type: "checkbox",
    });
    (__VLS_ctx.activePacket.sseJsonDecode);
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "ws-option-check" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-option-check']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.saveCurrentPacket) },
        type: "checkbox",
    });
    (__VLS_ctx.activePacket.sseShowRaw);
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-events-container" },
});
/** @type {__VLS_StyleScopedClasses['sse-events-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-msg-toolbar sse-fixed-toolbar" },
});
/** @type {__VLS_StyleScopedClasses['ws-msg-toolbar']} */ ;
/** @type {__VLS_StyleScopedClasses['sse-fixed-toolbar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.SSEPaused = !__VLS_ctx.SSEPaused;
            // @ts-ignore
            [saveCurrentPacket, saveCurrentPacket, saveCurrentPacket, saveCurrentPacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, SSEConfigTab, SSEPaused, SSEPaused,];
        } },
    ...{ class: "ws-toolbar-btn" },
    ...{ class: ({ active: __VLS_ctx.SSEPaused }) },
});
/** @type {__VLS_StyleScopedClasses['ws-toolbar-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
if (!__VLS_ctx.SSEPaused) {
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
(__VLS_ctx.SSEPaused ? '继续' : '暂停');
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.clearSseEvents) },
    ...{ class: "ws-toolbar-btn" },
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
(__VLS_ctx.sseAutoScroll);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "ws-msg-count" },
});
/** @type {__VLS_StyleScopedClasses['ws-msg-count']} */ ;
(__VLS_ctx.activePacket.sseEvents.length);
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
    placeholder: "搜索事件...",
    ...{ class: "ws-search-input" },
});
(__VLS_ctx.SSEMsgSearch);
/** @type {__VLS_StyleScopedClasses['ws-search-input']} */ ;
if (__VLS_ctx.SSEMsgSearch) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.SSEMsgSearch))
                    return;
                __VLS_ctx.SSEMsgSearch = '';
                // @ts-ignore
                [activePacket, SSEPaused, SSEPaused, SSEPaused, clearSseEvents, sseAutoScroll, SSEMsgSearch, SSEMsgSearch, SSEMsgSearch,];
            } },
        ...{ class: "ws-search-clear" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-search-clear']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-events-wrap" },
    ref: "sseMsgWrapRef",
});
/** @type {__VLS_StyleScopedClasses['sse-events-wrap']} */ ;
if (__VLS_ctx.activePacket.sseEvents.length === 0) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ws-demo-hint" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-demo-hint']} */ ;
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
        ...{ class: "sse-table" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-table']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "sse-th sse-col-idx" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-th']} */ ;
    /** @type {__VLS_StyleScopedClasses['sse-col-idx']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "sse-th sse-col-ts" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-th']} */ ;
    /** @type {__VLS_StyleScopedClasses['sse-col-ts']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "sse-th sse-col-event" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-th']} */ ;
    /** @type {__VLS_StyleScopedClasses['sse-col-event']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "sse-th sse-col-data" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-th']} */ ;
    /** @type {__VLS_StyleScopedClasses['sse-col-data']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "sse-th sse-col-size" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-th']} */ ;
    /** @type {__VLS_StyleScopedClasses['sse-col-size']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({});
    for (const [ev, idx] of __VLS_vFor((__VLS_ctx.filteredSseEvents))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
            ...{ onClick: (...[$event]) => {
                    if (!!(__VLS_ctx.activePacket.sseEvents.length === 0))
                        return;
                    __VLS_ctx.sseRawDetailMsg = __VLS_ctx.sseRawDetailMsg?.id === ev.id ? null : ev;
                    // @ts-ignore
                    [activePacket, filteredSseEvents, sseRawDetailMsg, sseRawDetailMsg,];
                } },
            key: (ev.id),
            ...{ class: "sse-tr" },
            ...{ class: ({
                    'sse-tr-binary': !!ev.rawBase64,
                    'sse-tr-selected': __VLS_ctx.sseRawDetailMsg?.id === ev.id,
                    'sse-tr-sent': ev.event === 'sent'
                }) },
        });
        /** @type {__VLS_StyleScopedClasses['sse-tr']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-tr-binary']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-tr-selected']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-tr-sent']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "sse-td sse-col-idx" },
        });
        /** @type {__VLS_StyleScopedClasses['sse-td']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-col-idx']} */ ;
        (Number(idx) + 1);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "sse-td sse-col-ts" },
        });
        /** @type {__VLS_StyleScopedClasses['sse-td']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-col-ts']} */ ;
        (ev.ts);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "sse-td sse-col-event" },
        });
        /** @type {__VLS_StyleScopedClasses['sse-td']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-col-event']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "sse-event-badge" },
            ...{ style: (ev.event === 'message' ? {}
                    : ev.event === 'error' ? { background: '#fee2e2', color: '#dc2626' }
                        : ev.event === 'sent' ? { background: '#dbeafe', color: '#1d4ed8' }
                            : ev.event === 'sys' ? { background: '#f1f5f9', color: '#64748b' }
                                : { background: '#dbeafe', color: '#1d4ed8' }) },
        });
        /** @type {__VLS_StyleScopedClasses['sse-event-badge']} */ ;
        (ev.event || 'message');
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "sse-td sse-col-data" },
        });
        /** @type {__VLS_StyleScopedClasses['sse-td']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-col-data']} */ ;
        if (ev.rawBase64) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "sse-binary-hint" },
            });
            /** @type {__VLS_StyleScopedClasses['sse-binary-hint']} */ ;
            (__VLS_ctx.base64ByteLen(ev.rawBase64));
            __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
                ...{ onClick: (...[$event]) => {
                        if (!!(__VLS_ctx.activePacket.sseEvents.length === 0))
                            return;
                        if (!(ev.rawBase64))
                            return;
                        __VLS_ctx.openSseBinaryModal(ev);
                        // @ts-ignore
                        [sseRawDetailMsg, base64ByteLen, openSseBinaryModal,];
                    } },
                ...{ class: "ws-hex-expand-btn" },
            });
            /** @type {__VLS_StyleScopedClasses['ws-hex-expand-btn']} */ ;
        }
        else {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "sse-data-text" },
            });
            __VLS_asFunctionalDirective(__VLS_directives.vHtml, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.renderSseData(ev)) }, null, null);
            /** @type {__VLS_StyleScopedClasses['sse-data-text']} */ ;
        }
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "sse-td sse-col-size" },
        });
        /** @type {__VLS_StyleScopedClasses['sse-td']} */ ;
        /** @type {__VLS_StyleScopedClasses['sse-col-size']} */ ;
        (__VLS_ctx.ssEventSize(ev));
        // @ts-ignore
        [renderSseData, ssEventSize,];
    }
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-bottom-combined-panel" },
    ...{ style: ({ height: __VLS_ctx.bottomPanelHeight + 'px' }) },
});
/** @type {__VLS_StyleScopedClasses['ws-bottom-combined-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.startResizing) },
    ...{ class: "panel-resizer" },
});
/** @type {__VLS_StyleScopedClasses['panel-resizer']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-bottom-tabs" },
});
/** @type {__VLS_StyleScopedClasses['ws-bottom-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.sseBottomTab = 'send';
            // @ts-ignore
            [bottomPanelHeight, startResizing, sseBottomTab,];
        } },
    ...{ class: ({ active: __VLS_ctx.sseBottomTab === 'send' }) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.sseBottomTab = 'detail';
            // @ts-ignore
            [sseBottomTab, sseBottomTab,];
        } },
    ...{ class: ({ active: __VLS_ctx.sseBottomTab === 'detail' }) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
if (__VLS_ctx.sseRawDetailMsg) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "tab-dot" },
    });
    /** @type {__VLS_StyleScopedClasses['tab-dot']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-bottom-content" },
});
/** @type {__VLS_StyleScopedClasses['ws-bottom-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-send-area sse-send-area" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseBottomTab === 'send') }, null, null);
/** @type {__VLS_StyleScopedClasses['ws-send-area']} */ ;
/** @type {__VLS_StyleScopedClasses['sse-send-area']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-send-toolbar" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-toolbar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "hint" },
});
/** @type {__VLS_StyleScopedClasses['hint']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea)({
    value: (__VLS_ctx.sseSendInput),
    ...{ class: "ws-send-input" },
    placeholder: "Ctrl+Enter 发送...",
});
/** @type {__VLS_StyleScopedClasses['ws-send-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "ws-send-hint-small" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-hint-small']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-send-footer" },
});
/** @type {__VLS_StyleScopedClasses['ws-send-footer']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.sseSendMessage) },
    ...{ class: "btn-send" },
});
/** @type {__VLS_StyleScopedClasses['btn-send']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-detail-view" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseBottomTab === 'detail') }, null, null);
/** @type {__VLS_StyleScopedClasses['sse-detail-view']} */ ;
if (__VLS_ctx.sseRawDetailMsg) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "sse-detail-container" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-detail-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "detail-toolbar" },
    });
    /** @type {__VLS_StyleScopedClasses['detail-toolbar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "detail-info" },
    });
    /** @type {__VLS_StyleScopedClasses['detail-info']} */ ;
    (__VLS_ctx.sseRawDetailMsg.event || 'message');
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.sseRawDetailMsg))
                    return;
                __VLS_ctx.copySseEvent(__VLS_ctx.sseRawDetailMsg);
                // @ts-ignore
                [sseRawDetailMsg, sseRawDetailMsg, sseRawDetailMsg, sseRawDetailMsg, sseBottomTab, sseBottomTab, sseBottomTab, sseSendInput, sseSendMessage, copySseEvent,];
            } },
        ...{ class: "btn-icon-sm" },
        title: "复制内容",
    });
    /** @type {__VLS_StyleScopedClasses['btn-icon-sm']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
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
        ry: "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "editor-inner" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['editor-inner']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        ref: "detailTextareaRef",
    });
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "sse-empty-state" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-empty-state']} */ ;
}
// @ts-ignore
[];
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
//# sourceMappingURL=ReplaySSE.vue.js.map