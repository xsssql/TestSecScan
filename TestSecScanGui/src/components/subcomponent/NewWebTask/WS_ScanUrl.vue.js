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
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const vue_1 = require("vue");
const useHttpEditor_1 = require("@/components/js/useHttpEditor");
const eventBus_1 = __importDefault(require("@/components/js/utils/eventBus"));
const tools_1 = require("@/components/js/tools");
// ============================================================
// ===== 常量 =================================================
// ============================================================
const WS_ITEM_HEIGHT = 33; // 每行像素高度，需和 CSS tr 高度一致
const WS_BUFFER = 10; // 虚拟滚动上下缓冲行数
const props = defineProps();
// ============================================================
// ===== 表格基础状态 =========================================
// ============================================================
const wsSearchText = (0, vue_1.ref)('');
const wsHoverRow = (0, vue_1.ref)(null);
const wsCurrentRow = (0, vue_1.ref)(null); // 当前选中行
const wsCheckboxColWidth = (0, vue_1.ref)(80);
const wsShowColumnMenu = (0, vue_1.ref)(false);
// 表格列定义（StatusType 列放最前，用图标徽章区分状态）
const wsTableColumns = (0, vue_1.reactive)([
    { key: 'StatusType', label: '类型', width: '90px', visible: true },
    { key: 'Domain', label: 'Domain', width: '150px', visible: true },
    { key: 'URL', label: 'URL', width: '250px', visible: true },
    { key: 'Method', label: 'Method', width: '70px', visible: true },
    { key: 'StatusCode', label: 'Status', width: '70px', visible: true },
    { key: 'MIME', label: 'MIME', width: '80px', visible: true },
    { key: 'RequestLength', label: 'Req(B)', width: '70px', visible: true },
    { key: 'ResponseLength', label: 'Resp(B)', width: '70px', visible: true },
    { key: 'RemoteIp', label: 'RemoteIP', width: '130px', visible: true },
    { key: 'ElapsedMs', label: 'Time(ms)', width: '90px', visible: false },
]);
const wsVisibleColumns = (0, vue_1.computed)(() => wsTableColumns.filter((c) => c.visible));
// ============================================================
// ===== 搜索过滤 =============================================
// ============================================================
/**
 * 搜索过滤数据：覆盖所有可见字段 + 发送/接收消息内容（base64 解码后文本）。
 * base64 解码为同步操作（仅做字符串包含检测），不调用 AutoToDecode。
 * 若要支持多编码搜索可在后续版本中改为异步索引。
 */
const wsFilteredData = (0, vue_1.computed)(() => {
    const kw = wsSearchText.value.trim().toLowerCase();
    if (!kw) {
        return props.WebsocketTaskListTableData;
    }
    return props.WebsocketTaskListTableData.filter((item) => {
        // 检查所有文本字段
        const textFields = [
            item.Domain,
            item.URL,
            item.Method,
            item.RemoteIp,
            item.MIME,
            item.Proto,
            item.Title,
            wsStatusText(item.StatusType),
            String(item.StatusCode ?? ''),
            String(item.RequestLength ?? ''),
            String(item.ResponseLength ?? ''),
        ];
        if (textFields.some((f) => f && String(f).toLowerCase().includes(kw))) {
            return true;
        }
        // 检查发送消息内容（base64 → 字符串）
        if (item.WebSocketSendMessage) {
            try {
                const decoded = atob(item.WebSocketSendMessage);
                if (decoded.toLowerCase().includes(kw)) {
                    return true;
                }
            }
            catch {
                /* 忽略解码错误 */
            }
        }
        // 检查接收消息内容（base64 → 字符串）
        if (item.WebSocketResponseMessage) {
            try {
                const decoded = atob(item.WebSocketResponseMessage);
                if (decoded.toLowerCase().includes(kw)) {
                    return true;
                }
            }
            catch {
                /* 忽略解码错误 */
            }
        }
        return false;
    });
});
function onWsSearch() {
    // wsFilteredData 为响应式计算属性，wsSearchText 变化自动触发更新
    // 搜索时如当前选中行不在过滤结果中则清除选中
    if (wsCurrentRow.value) {
        const stillVisible = wsFilteredData.value.find((item) => item.IdeTraffic === wsCurrentRow.value?.IdeTraffic);
        if (!stillVisible) {
            wsCurrentRow.value = null;
            wsEditor1?.setValue('');
            wsEditor2?.setValue('');
        }
    }
}
// ============================================================
// ===== StatusType 辅助 ======================================
// ============================================================
/** StatusType → 中文文本 */
function wsStatusText(type) {
    const map = {
        0: '建立连接',
        1: '发送数据',
        2: '接收数据',
        3: '关闭连接'
    };
    return map[type] ?? '未知';
}
/** StatusType → 徽章 CSS class（控制颜色） */
function wsStatusClass(type) {
    const map = {
        0: 'ws-status--connect',
        1: 'ws-status--send',
        2: 'ws-status--recv',
        3: 'ws-status--close',
    };
    return map[type] ?? '';
}
// ============================================================
// ===== 编辑器模式（驱动下半部分布局）========================
// ============================================================
// 'empty' | 'handshake' | 'send' | 'recv' | 'close'
const wsEditorMode = (0, vue_1.computed)(() => {
    if (!wsCurrentRow.value) {
        return 'empty';
    }
    switch (wsCurrentRow.value.StatusType) {
        case 0:
            return 'handshake';
        case 1:
            return 'send';
        case 2:
            return 'recv';
        case 3:
            return 'close';
        default:
            return 'empty';
    }
});
// ============================================================
// ===== 虚拟滚动 =============================================
// ============================================================
const wsScrollTop = (0, vue_1.ref)(0);
const wsTableContainerRef = (0, vue_1.ref)(null);
const wsTableHeight = (0, vue_1.ref)(200);
const wsVirtualInfo = (0, vue_1.computed)(() => {
    const total = wsFilteredData.value.length;
    const startIdx = Math.max(0, Math.floor(wsScrollTop.value / WS_ITEM_HEIGHT) - WS_BUFFER);
    const cnt = Math.ceil(wsTableHeight.value / WS_ITEM_HEIGHT) + WS_BUFFER * 2;
    const endIdx = Math.min(total, startIdx + cnt);
    return {
        startIdx,
        endIdx,
        totalHeight: total * WS_ITEM_HEIGHT,
        offsetTop: startIdx * WS_ITEM_HEIGHT,
    };
});
// 虚拟滚动渲染行来自过滤后数据
const wsVirtualRows = (0, vue_1.computed)(() => wsFilteredData.value.slice(wsVirtualInfo.value.startIdx, wsVirtualInfo.value.endIdx));
function onWsTableScroll(e) {
    const target = e.target;
    wsScrollTop.value = target.scrollTop;
}
// ============================================================
// ===== 编辑器实例 ===========================================
// ============================================================
const wsEditorElement1 = (0, vue_1.ref)(null);
const wsEditorElement2 = (0, vue_1.ref)(null);
const wsInputAreaHeight = (0, vue_1.ref)(200);
const wsActiveTab = (0, vue_1.ref)('request'); // 仅 handshake 模式有效
const wsIsSplitView = (0, vue_1.ref)(false);
const wsLeftPaneFlex = (0, vue_1.ref)('1 1 50%');
const wsRightPaneFlex = (0, vue_1.ref)('1 1 50%');
const wsRequestText = (0, vue_1.ref)(''); // editor1 当前内容缓存
const wsResponseText = (0, vue_1.ref)(''); // editor2 当前内容缓存
let wsEditor1 = null;
let wsEditor2 = null;
// ============================================================
// ===== Base64 安全解码 ======================================
// ============================================================
/**
 * 将 Go []byte 字段（JSON 序列化为 Base64 字符串）解码为 Uint8Array。
 * Go encoding/json 对 []byte 字段自动进行 standard Base64 编码。
 * 若字段为 null / 空字符串 / 非字符串，返回空 Uint8Array。
 */
function base64ToUint8Array(b64) {
    if (!b64 || typeof b64 !== 'string') {
        return new Uint8Array(0);
    }
    try {
        const binaryStr = atob(b64);
        const bytes = new Uint8Array(binaryStr.length);
        for (let i = 0; i < binaryStr.length; i++) {
            bytes[i] = binaryStr.charCodeAt(i);
        }
        return bytes;
    }
    catch (e) {
        console.warn('[WebSocketTab] base64ToUint8Array 解码失败:', e, b64?.slice(0, 40));
        return new Uint8Array(0);
    }
}
/**
 * 将 Uint8Array 按编码解码为可读字符串。
 * 优先调用 Electron AutoToDecode（支持 GB2312 等），失败降级 TextDecoder。
 */
async function decodeBytes(headerHint, bytes, encoding) {
    if (!bytes || bytes.length === 0) {
        return '';
    }
    try {
        const result = await (0, tools_1.AutoToDecode)({
            rawBytes: bytes,
            encoding,
            header: headerHint || ''
        });
        if (result != null) {
            return String(result);
        }
    }
    catch (e) {
        console.warn('[WebSocketTab] AutoToDecode 失败，降级 TextDecoder:', e);
    }
    try {
        return new TextDecoder(encoding || 'utf-8').decode(bytes);
    }
    catch {
        return new TextDecoder('utf-8').decode(bytes);
    }
}
// ============================================================
// ===== 更新编辑器内容 =======================================
// ============================================================
/**
 * 更新 editor1（握手请求头 / 发送数据）
 *   StatusType=0：拼接请求行 + RawRequestOriginal（纯字符串，无需 base64 解码）
 *   StatusType=1：base64 解码 WebSocketSendMessage → 可读文本
 */
async function wsUpdateEditor1() {
    if (!wsCurrentRow.value || !wsEditor1) {
        return;
    }
    const row = wsCurrentRow.value;
    const encoding = props.GConfig?.PageEncoding || 'UTF-8';
    let text = '';
    if (row.StatusType === 0) {
        // 握手请求头：拼接请求行 + 请求协议头（纯字符串）
        const requestLine = `${row.Method ?? 'GET'} ${row.URL ?? ''} ${row.Proto ?? 'HTTP/1.1'}\r\n`;
        text = requestLine + (row.RawRequestOriginal ?? '');
    }
    else if (row.StatusType === 1) {
        // 发送数据：WebSocketSendMessage 是 Go []byte，JSON 后为 Base64
        const bytes = base64ToUint8Array(row.WebSocketSendMessage);
        text = bytes.length > 0
            ? await decodeBytes(row.RawRequestOriginal, bytes, encoding)
            : '（无发送数据）';
    }
    wsRequestText.value = text;
    wsEditor1.setValue(String(text));
}
/**
 * 更新 editor2（握手响应头 / 接收数据）
 *   StatusType=0：拼接响应行 + RawResponseOriginal（纯字符串）
 *   StatusType=2：base64 解码 WebSocketResponseMessage → 可读文本
 */
async function wsUpdateEditor2() {
    if (!wsCurrentRow.value || !wsEditor2) {
        return;
    }
    const row = wsCurrentRow.value;
    const encoding = props.GConfig?.PageEncoding || 'UTF-8';
    let text = '';
    if (row.StatusType === 0) {
        // 握手响应头：拼接响应行 + 响应协议头（纯字符串）
        const statusLine = `${row.Proto ?? 'HTTP/1.1'} ${row.StatusCode ?? 101} Switching Protocols\r\n`;
        text = statusLine + (row.RawResponseOriginal ?? '');
    }
    else if (row.StatusType === 2) {
        // 接收数据：WebSocketResponseMessage 是 Go []byte，JSON 后为 Base64
        const bytes = base64ToUint8Array(row.WebSocketResponseMessage);
        text = bytes.length > 0
            ? await decodeBytes(row.RawResponseOriginal, bytes, encoding)
            : '（无接收数据）';
    }
    wsResponseText.value = text;
    wsEditor2.setValue(String(text));
}
// ============================================================
// ===== 选中行处理 ===========================================
// ============================================================
/**
 * 点击表格行：更新 wsCurrentRow，根据 StatusType 刷新对应编辑器。
 *   StatusType=3 → 无需刷新编辑器，wsEditorMode 自动切到 'close' 显示提示
 */
async function wsGetSelectRow(IdeTraffic) {
    const row = wsFilteredData.value.find((item) => item.IdeTraffic === IdeTraffic);
    if (!row) {
        return;
    }
    wsCurrentRow.value = row;
    // 等待 v-show 切换完成后再刷新内容和高度
    await (0, vue_1.nextTick)();
    if (row.StatusType === 0) {
        wsActiveTab.value = 'request';
        wsIsSplitView.value = false;
        wsEditor1?.clear();
        wsEditor2?.clear();
        await wsUpdateEditor1();
        await wsUpdateEditor2();
    }
    else if (row.StatusType === 1) {
        wsEditor1?.clear();
        await wsUpdateEditor1();
    }
    else if (row.StatusType === 2) {
        wsEditor2?.clear();
        await wsUpdateEditor2();
    }
    // StatusType=3：wsEditorMode='close'，面板通过 v-show 自动显示，编辑器容器隐藏
    (0, vue_1.nextTick)(() => {
        wsEditor1?.updateHeight();
        wsEditor2?.updateHeight();
    });
}
// ============================================================
// ===== Tab 切换（仅 handshake 模式有效）=====================
// ============================================================
function wsSetActiveTab(tab) {
    if (wsEditorMode.value !== 'handshake') {
        return;
    }
    wsActiveTab.value = tab;
    (0, vue_1.nextTick)(() => {
        wsEditor1?.updateHeight();
        wsEditor2?.updateHeight();
    });
}
// ============================================================
// ===== 分屏（仅 handshake 模式有效）=========================
// ============================================================
function wsToggleSplitView() {
    if (wsEditorMode.value !== 'handshake') {
        return;
    }
    wsIsSplitView.value = !wsIsSplitView.value;
    (0, vue_1.nextTick)(() => {
        wsEditor1?.updateHeight();
        wsEditor2?.updateHeight();
        if (wsIsSplitView.value) {
            wsEditor1?.setValue(wsRequestText.value);
            wsEditor2?.setValue(wsResponseText.value);
        }
    });
}
// 水平拖拽分割条（调整左右编辑器宽度）
function wsStartHorizontalDrag(event) {
    const target = event.target;
    const container = target.parentElement;
    const totalW = container.getBoundingClientRect().width - 5;
    let lastX = event.clientX;
    function onMove(e) {
        const delta = e.clientX - lastX;
        lastX = e.clientX;
        const leftEl = container.querySelector('.editor-pane:first-child');
        const rightEl = container.querySelector('.editor-pane:last-child');
        if (!leftEl || !rightEl) {
            return;
        }
        const newL = Math.max(150, Math.min(totalW - 150, leftEl.getBoundingClientRect().width + delta));
        leftEl.style.flex = `0 0 ${newL}px`;
        rightEl.style.flex = `0 0 ${totalW - newL}px`;
        wsEditor1?.updateHeight();
        wsEditor2?.updateHeight();
    }
    function onUp() {
        document.removeEventListener('mousemove', onMove);
        document.removeEventListener('mouseup', onUp);
        document.body.style.cursor = '';
        document.body.style.userSelect = '';
    }
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';
    document.addEventListener('mousemove', onMove);
    document.addEventListener('mouseup', onUp);
}
// ============================================================
// ===== 上下分割线拖动（调整表格 ↔ 编辑器区域高度）==========
// ============================================================
const wsIsDragging = (0, vue_1.ref)(false);
const wsInitialY = (0, vue_1.ref)(0);
function wsStartDrag(event) {
    wsIsDragging.value = true;
    wsInitialY.value = event.clientY;
    document.addEventListener('mousemove', wsOnDrag);
    document.addEventListener('mouseup', wsStopDrag);
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'ns-resize';
}
function wsOnDrag(event) {
    if (!wsIsDragging.value) {
        return;
    }
    const delta = event.clientY - wsInitialY.value;
    wsTableHeight.value = Math.max(80, wsTableHeight.value + delta);
    wsInputAreaHeight.value = Math.max(80, wsInputAreaHeight.value - delta);
    wsInitialY.value = event.clientY;
    // 实时通知编辑器更新高度（关闭/空面板通过 :style 绑定自动响应，无需额外通知）
    wsEditor1?.updateHeight();
    wsEditor2?.updateHeight();
}
function wsStopDrag() {
    wsIsDragging.value = false;
    document.removeEventListener('mousemove', wsOnDrag);
    document.removeEventListener('mouseup', wsStopDrag);
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
}
// ============================================================
// ===== 列宽调整 =============================================
// ============================================================
const wsIsResizing = (0, vue_1.ref)(false);
const wsResizingColumnIndex = (0, vue_1.ref)(-1);
const wsStartX = (0, vue_1.ref)(0);
const wsStartWidth = (0, vue_1.ref)(0);
function onWsResizeCheckboxCol(event) {
    event.preventDefault();
    event.stopPropagation();
    const initX = event.clientX;
    const initW = wsCheckboxColWidth.value;
    function onMove(e) {
        wsCheckboxColWidth.value = Math.max(40, initW + (e.clientX - initX));
        document.body.style.cursor = 'col-resize';
    }
    function onUp() {
        document.removeEventListener('mousemove', onMove);
        document.removeEventListener('mouseup', onUp);
        document.body.style.cursor = '';
        document.body.style.userSelect = '';
    }
    document.body.style.userSelect = 'none';
    document.addEventListener('mousemove', onMove);
    document.addEventListener('mouseup', onUp);
}
function onWsResizeStart(event, columnIndex) {
    event.preventDefault();
    event.stopPropagation();
    if (columnIndex < 0 || columnIndex >= wsTableColumns.length) {
        return;
    }
    wsIsResizing.value = true;
    wsResizingColumnIndex.value = columnIndex;
    wsStartX.value = event.clientX;
    wsStartWidth.value =
        parseInt(wsTableColumns[columnIndex].width) || 120;
    document.addEventListener('mousemove', onWsColumnResize);
    document.addEventListener('mouseup', onWsResizeEnd);
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'col-resize';
}
function onWsColumnResize(event) {
    if (!wsIsResizing.value ||
        wsResizingColumnIndex.value === -1) {
        return;
    }
    wsTableColumns[wsResizingColumnIndex.value].width =
        Math.max(50, wsStartWidth.value + (event.clientX - wsStartX.value)) + 'px';
}
function onWsResizeEnd() {
    wsIsResizing.value = false;
    wsResizingColumnIndex.value = -1;
    document.removeEventListener('mousemove', onWsColumnResize);
    document.removeEventListener('mouseup', onWsResizeEnd);
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
}
// ============================================================
// ===== 右键菜单 =============================================
// ============================================================
const wsContextMenuVisible = (0, vue_1.ref)(false);
const wsMenuX = (0, vue_1.ref)(0);
const wsMenuY = (0, vue_1.ref)(0);
function showWsContextMenu(event) {
    wsContextMenuVisible.value = true;
    wsMenuX.value = event.clientX;
    wsMenuY.value = event.clientY;
    event.preventDefault();
}
/** 发送当前行到重放模块 */
function wsSendToReplay() {
    wsContextMenuVisible.value = false;
    const row = wsCurrentRow.value;
    if (!row) {
        return;
    }
    const packetData = {
        name: row.name,
        IdeTraffic: row.IdeTraffic,
        wsUrl: row.URL || '',
        wsHandshakeHeader: row.RawRequestOriginal || '',
        WebSocketSendMessage: row.WebSocketSendMessage || '',
        WebSocketResponseMessage: row.WebSocketResponseMessage || '',
        wsIgnoreCert: row.wsIgnoreCert ?? false,
        wsHeartbeatEnabled: row.wsHeartbeatEnabled ?? false,
        wsHeartbeatInterval: row.wsHeartbeatInterval ?? 30,
        wsHeartbeatMsg: row.wsHeartbeatMsg ?? '{"type":"ping"}',
        wsAutoSendEnabled: row.wsAutoSendEnabled ?? false,
        wsAutoSendInterval: row.wsAutoSendInterval ?? 5,
        wsAutoSendMsg: row.wsAutoSendMsg || '',
        StatusType: row.StatusType, //状态类型 0 = 建立连接（握手，有完整请求/响应协议头）     1 = 发送数据（客户端 → 服务器，只显示消息体）    2 = 接收数据（服务器 → 客户端，只显示消息体）     3 = 关闭连接
        packetType: 'websocket',
    };
    (0, vue_1.nextTick)(() => {
        eventBus_1.default.emit('newTask:sendToReplayWebsocket', JSON.parse(JSON.stringify(packetData)));
    });
}
/**
 * 清空编辑器显示（数据由父组件维护，此处仅清空选中和显示内容）
 */
function wsClearData() {
    wsContextMenuVisible.value = false;
    wsCurrentRow.value = null;
    wsRequestText.value = '';
    wsResponseText.value = '';
    wsEditor1?.setValue('');
    wsEditor2?.setValue('');
}
// ============================================================
// ===== 全选 =================================================
// ============================================================
function wsSelectAll() {
    const allSelected = wsFilteredData.value.every((item) => item.Selected);
    wsFilteredData.value.forEach((item) => {
        item.Selected = !allSelected;
    });
}
// ============================================================
// ===== 状态码着色 ===========================================
// ============================================================
function statusCodeClass(code) {
    if (!code) {
        return '';
    }
    const numCode = Number(code);
    if (numCode >= 200 && numCode < 300) {
        return 'status-2xx';
    }
    if (numCode >= 300 && numCode < 400) {
        return 'status-3xx';
    }
    if (numCode >= 400 && numCode < 500) {
        return 'status-4xx';
    }
    if (numCode >= 500) {
        return 'status-5xx';
    }
    return '';
}
// ============================================================
// ===== 点击外部关闭菜单 =====================================
// ============================================================
function handleWsClickOutside(event) {
    if (wsContextMenuVisible.value) {
        const menu = document.querySelector('.context-menu');
        if (menu &&
            !menu.contains(event.target)) {
            wsContextMenuVisible.value = false;
        }
    }
    if (wsShowColumnMenu.value) {
        const colMenu = document.querySelector('.column-setting-menu');
        if (colMenu &&
            !colMenu.contains(event.target)) {
            wsShowColumnMenu.value = false;
        }
    }
}
// ============================================================
// ===== 监听数据更新（选中行有新数据时自动刷新编辑器）========
// ============================================================
(0, vue_1.watch)(() => props.WebsocketTaskListTableData.length, () => {
    if (!wsCurrentRow.value) {
        return;
    }
    const updated = props.WebsocketTaskListTableData.find((item) => item.IdeTraffic === wsCurrentRow.value?.IdeTraffic);
    if (updated &&
        updated !== wsCurrentRow.value) {
        wsCurrentRow.value = updated;
    }
});
// ============================================================
// ===== 生命周期 =============================================
// ============================================================
(0, vue_1.onMounted)(async () => {
    await (0, vue_1.nextTick)();
    // 初始化两个 CodeMirror 编辑器实例
    wsEditor1 = (0, useHttpEditor_1.useHttpEditor)(wsEditorElement1, {
        editorHeight: wsInputAreaHeight.value
    });
    wsEditor2 = (0, useHttpEditor_1.useHttpEditor)(wsEditorElement2, {
        editorHeight: wsInputAreaHeight.value
    });
    await wsEditor1.createEditor();
    await wsEditor2.createEditor();
    document.addEventListener('click', handleWsClickOutside);
    // 初始高度：表格 60%，编辑器 40%
    const h = window.innerHeight - 90;
    wsTableHeight.value = Math.floor(h * 0.6);
    wsInputAreaHeight.value = Math.floor(h * 0.4);
});
(0, vue_1.onUnmounted)(() => {
    wsEditor1?.destroyEditor();
    wsEditor2?.destroyEditor();
    document.removeEventListener('click', handleWsClickOutside);
});
(0, vue_1.onBeforeUnmount)(() => {
    document.removeEventListener('mousemove', wsOnDrag);
    document.removeEventListener('mouseup', wsStopDrag);
    document.removeEventListener('mousemove', onWsColumnResize);
    document.removeEventListener('mouseup', onWsResizeEnd);
});
const __VLS_ctx = {
    ...{},
    ...{},
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-tab-container" },
});
/** @type {__VLS_StyleScopedClasses['ws-tab-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-row" },
});
/** @type {__VLS_StyleScopedClasses['form-row']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-group-horizontal" },
});
/** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    ...{ onInput: (__VLS_ctx.onWsSearch) },
    ...{ onKeydown: (__VLS_ctx.onWsSearch) },
    value: (__VLS_ctx.wsSearchText),
    type: "text",
    ...{ class: "form-input-search" },
    placeholder: "搜索 WebSocket（域名/URL/消息内容...）",
});
/** @type {__VLS_StyleScopedClasses['form-input-search']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.onWsSearch) },
    ...{ class: "ws-search-btn" },
});
/** @type {__VLS_StyleScopedClasses['ws-search-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "14",
    height: "14",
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
if (__VLS_ctx.wsSearchText) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-search-count" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-search-count']} */ ;
    (__VLS_ctx.wsFilteredData.length);
    (props.WebsocketTaskListTableData.length);
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "progress-container" },
});
/** @type {__VLS_StyleScopedClasses['progress-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "progress-bar progress-high" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['progress-bar']} */ ;
/** @type {__VLS_StyleScopedClasses['progress-high']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "table-section" },
});
/** @type {__VLS_StyleScopedClasses['table-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onScroll: (__VLS_ctx.onWsTableScroll) },
    ...{ onContextmenu: (...[$event]) => {
            __VLS_ctx.showWsContextMenu($event);
            // @ts-ignore
            [onWsSearch, onWsSearch, onWsSearch, wsSearchText, wsSearchText, wsFilteredData, onWsTableScroll, showWsContextMenu,];
        } },
    ...{ class: "table-container" },
    ref: "wsTableContainerRef",
    ...{ style: ({ height: __VLS_ctx.wsTableHeight + 'px', overflow: 'auto' }) },
});
/** @type {__VLS_StyleScopedClasses['table-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
    ...{ class: "data-table" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({
    ...{ class: "table-header" },
});
/** @type {__VLS_StyleScopedClasses['table-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ class: "checkbox-column" },
    ...{ style: ({ width: __VLS_ctx.wsCheckboxColWidth + 'px' }) },
});
/** @type {__VLS_StyleScopedClasses['checkbox-column']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "checkbox-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['checkbox-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.wsSelectAll) },
    type: "checkbox",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "column-title" },
});
/** @type {__VLS_StyleScopedClasses['column-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.onWsResizeCheckboxCol) },
    ...{ class: "resize-handle" },
    title: "拖动调整列宽",
});
/** @type {__VLS_StyleScopedClasses['resize-handle']} */ ;
for (const [column] of __VLS_vFor((__VLS_ctx.wsVisibleColumns))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        key: (column.key),
        ...{ style: ({ width: column.width }) },
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ style: {} },
    });
    (column.label);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onMousedown: (...[$event]) => {
                __VLS_ctx.onWsResizeStart($event, __VLS_ctx.wsTableColumns.indexOf(column));
                // @ts-ignore
                [wsTableHeight, wsCheckboxColWidth, wsSelectAll, onWsResizeCheckboxCol, wsVisibleColumns, onWsResizeStart, wsTableColumns,];
            } },
        ...{ class: "resize-handle" },
        title: "拖动调整列宽",
    });
    /** @type {__VLS_StyleScopedClasses['resize-handle']} */ ;
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ class: "column-setting-th" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['column-setting-th']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.wsShowColumnMenu = !__VLS_ctx.wsShowColumnMenu;
            // @ts-ignore
            [wsShowColumnMenu, wsShowColumnMenu,];
        } },
    ...{ class: "column-setting-btn" },
    title: "列设置",
});
/** @type {__VLS_StyleScopedClasses['column-setting-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "12",
    cy: "12",
    r: "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onClick: () => { } },
    ...{ class: "column-setting-menu" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsShowColumnMenu) }, null, null);
/** @type {__VLS_StyleScopedClasses['column-setting-menu']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "column-setting-title" },
});
/** @type {__VLS_StyleScopedClasses['column-setting-title']} */ ;
for (const [col] of __VLS_vFor((__VLS_ctx.wsTableColumns))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        key: (col.key),
        ...{ class: "column-setting-item" },
    });
    /** @type {__VLS_StyleScopedClasses['column-setting-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        type: "checkbox",
    });
    (col.visible);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    (col.label);
    // @ts-ignore
    [wsTableColumns, wsShowColumnMenu,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({
    ...{ class: "table-body" },
});
/** @type {__VLS_StyleScopedClasses['table-body']} */ ;
if (__VLS_ctx.wsVirtualInfo.offsetTop > 0) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        ...{ style: ({ height: __VLS_ctx.wsVirtualInfo.offsetTop + 'px' }) },
        'aria-hidden': "true",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        colspan: (__VLS_ctx.wsVisibleColumns.length + 2),
        ...{ style: {} },
    });
}
for (const [item] of __VLS_vFor((__VLS_ctx.wsVirtualRows))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        ...{ onMouseover: (...[$event]) => {
                __VLS_ctx.wsHoverRow = item.IdeTraffic;
                // @ts-ignore
                [wsVisibleColumns, wsVirtualInfo, wsVirtualInfo, wsVirtualRows, wsHoverRow,];
            } },
        ...{ onMouseleave: (...[$event]) => {
                __VLS_ctx.wsHoverRow = null;
                // @ts-ignore
                [wsHoverRow,];
            } },
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.wsGetSelectRow(item.IdeTraffic);
                // @ts-ignore
                [wsGetSelectRow,];
            } },
        key: (item.IdeTraffic),
        ...{ class: "table-row" },
        ...{ class: ({
                'row-hover': __VLS_ctx.wsHoverRow === item.IdeTraffic,
                'row-selected': __VLS_ctx.wsCurrentRow && __VLS_ctx.wsCurrentRow.IdeTraffic === item.IdeTraffic,
                'row-status-connect': item.StatusType === 0,
                'row-status-send': item.StatusType === 1,
                'row-status-recv': item.StatusType === 2,
                'row-status-close': item.StatusType === 3,
            }) },
        ...{ style: {} },
        title: "点击查看详情",
    });
    /** @type {__VLS_StyleScopedClasses['table-row']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-hover']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-connect']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-send']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-recv']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-close']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ class: "checkbox-cell" },
        ...{ style: ({ width: __VLS_ctx.wsCheckboxColWidth + 'px' }) },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-cell']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onClick: () => { } },
        type: "checkbox",
    });
    (item.Selected);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "row-number" },
    });
    /** @type {__VLS_StyleScopedClasses['row-number']} */ ;
    (__VLS_ctx.wsFilteredData.indexOf(item) + 1);
    for (const [column] of __VLS_vFor((__VLS_ctx.wsVisibleColumns))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            key: (column.key),
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        if (column.key === 'StatusType') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: (['ws-status-badge', __VLS_ctx.wsStatusClass(item.StatusType)]) },
                title: (__VLS_ctx.wsStatusText(item.StatusType)),
            });
            /** @type {__VLS_StyleScopedClasses['ws-status-badge']} */ ;
            if (item.StatusType === 0) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                    width: "12",
                    height: "12",
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    'stroke-width': "2.5",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                    d: "M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                    d: "M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71",
                });
            }
            else if (item.StatusType === 1) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                    width: "12",
                    height: "12",
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    'stroke-width': "2.5",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
                    x1: "12",
                    y1: "19",
                    x2: "12",
                    y2: "5",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
                    points: "5 12 12 5 19 12",
                });
            }
            else if (item.StatusType === 2) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                    width: "12",
                    height: "12",
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    'stroke-width': "2.5",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
                    x1: "12",
                    y1: "5",
                    x2: "12",
                    y2: "19",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
                    points: "19 12 12 19 5 12",
                });
            }
            else if (item.StatusType === 3) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                    width: "12",
                    height: "12",
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    'stroke-width': "2.5",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
                    cx: "12",
                    cy: "12",
                    r: "10",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
                    x1: "15",
                    y1: "9",
                    x2: "9",
                    y2: "15",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
                    x1: "9",
                    y1: "9",
                    x2: "15",
                    y2: "15",
                });
            }
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "ws-status-text" },
            });
            /** @type {__VLS_StyleScopedClasses['ws-status-text']} */ ;
            (__VLS_ctx.wsStatusText(item.StatusType));
        }
        else if (column.key === 'StatusCode') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: (__VLS_ctx.statusCodeClass(item.StatusCode)) },
            });
            (item[column.key]);
        }
        else {
            (item[column.key]);
        }
        // @ts-ignore
        [wsFilteredData, wsCheckboxColWidth, wsVisibleColumns, wsHoverRow, wsCurrentRow, wsCurrentRow, wsStatusClass, wsStatusText, wsStatusText, statusCodeClass,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ style: {} },
    });
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
    ...{ style: ({ height: Math.max(0, __VLS_ctx.wsVirtualInfo.totalHeight - __VLS_ctx.wsVirtualInfo.offsetTop - __VLS_ctx.wsVirtualRows.length * __VLS_ctx.WS_ITEM_HEIGHT) + 'px' }) },
    'aria-hidden': "true",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
    colspan: (__VLS_ctx.wsVisibleColumns.length + 2),
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.wsStartDrag) },
    ...{ class: "resize-divider" },
});
/** @type {__VLS_StyleScopedClasses['resize-divider']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "divider-handle" },
});
/** @type {__VLS_StyleScopedClasses['divider-handle']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
    ...{ class: "sub-navigation" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsEditorMode === 'handshake') }, null, null);
/** @type {__VLS_StyleScopedClasses['sub-navigation']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sub-tabs" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['sub-tabs']} */ ;
if (!__VLS_ctx.wsIsSplitView) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(!__VLS_ctx.wsIsSplitView))
                    return;
                __VLS_ctx.wsSetActiveTab('request');
                // @ts-ignore
                [wsVisibleColumns, wsVirtualInfo, wsVirtualInfo, wsVirtualRows, WS_ITEM_HEIGHT, wsStartDrag, wsEditorMode, wsIsSplitView, wsSetActiveTab,];
            } },
        ...{ class: "sub-tab" },
        ...{ class: ({ active: __VLS_ctx.wsActiveTab === 'request' }) },
    });
    /** @type {__VLS_StyleScopedClasses['sub-tab']} */ ;
    /** @type {__VLS_StyleScopedClasses['active']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "tab-icon" },
        width: "13",
        height: "13",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "22",
        y1: "2",
        x2: "11",
        y2: "13",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
        points: "22 2 15 22 11 13 2 9 22 2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(!__VLS_ctx.wsIsSplitView))
                    return;
                __VLS_ctx.wsSetActiveTab('response');
                // @ts-ignore
                [wsSetActiveTab, wsActiveTab,];
            } },
        ...{ class: "sub-tab" },
        ...{ class: ({ active: __VLS_ctx.wsActiveTab === 'response' }) },
    });
    /** @type {__VLS_StyleScopedClasses['sub-tab']} */ ;
    /** @type {__VLS_StyleScopedClasses['active']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "tab-icon" },
        width: "13",
        height: "13",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "16 16 12 20 8 16",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "12",
        y1: "4",
        x2: "12",
        y2: "20",
    });
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "split-label" },
    });
    /** @type {__VLS_StyleScopedClasses['split-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "split-label" },
    });
    /** @type {__VLS_StyleScopedClasses['split-label']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.wsToggleSplitView) },
    ...{ class: "sub-tab" },
    ...{ class: ({ active: __VLS_ctx.wsIsSplitView }) },
    title: "左右分屏对比",
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['sub-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
    x: "2",
    y: "3",
    width: "9",
    height: "18",
    rx: "1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
    x: "13",
    y: "3",
    width: "9",
    height: "18",
    rx: "1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-single-header ws-single-header--send" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsEditorMode === 'send') }, null, null);
/** @type {__VLS_StyleScopedClasses['ws-single-header']} */ ;
/** @type {__VLS_StyleScopedClasses['ws-single-header--send']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "12",
    y1: "19",
    x2: "12",
    y2: "5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "5 12 12 5 19 12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-single-header ws-single-header--recv" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsEditorMode === 'recv') }, null, null);
/** @type {__VLS_StyleScopedClasses['ws-single-header']} */ ;
/** @type {__VLS_StyleScopedClasses['ws-single-header--recv']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "12",
    y1: "5",
    x2: "12",
    y2: "19",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "19 12 12 19 5 12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-close-tip" },
    ...{ style: ({ height: __VLS_ctx.wsInputAreaHeight + 'px' }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsEditorMode === 'close') }, null, null);
/** @type {__VLS_StyleScopedClasses['ws-close-tip']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "22",
    height: "22",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "#dc3545",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "12",
    cy: "12",
    r: "10",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "15",
    y1: "9",
    x2: "9",
    y2: "15",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "9",
    y1: "9",
    x2: "15",
    y2: "15",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
if (__VLS_ctx.wsCurrentRow) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "ws-close-tip-sub" },
    });
    /** @type {__VLS_StyleScopedClasses['ws-close-tip-sub']} */ ;
    (__VLS_ctx.wsCurrentRow.Domain);
    (__VLS_ctx.wsCurrentRow.URL);
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ws-empty-editor" },
    ...{ style: ({ height: __VLS_ctx.wsInputAreaHeight + 'px' }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsEditorMode === 'empty') }, null, null);
/** @type {__VLS_StyleScopedClasses['ws-empty-editor']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "32",
    height: "32",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "#ced4da",
    'stroke-width': "1.5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "17 1 21 5 17 9",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M3 11V9a4 4 0 0 1 4-4h14",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "7 23 3 19 7 15",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M21 13v2a4 4 0 0 1-4 4H3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "content-editor" },
    ...{ class: (__VLS_ctx.wsIsSplitView ? 'content-editor-split' : 'content-editor-single') },
    ...{ style: ({ height: __VLS_ctx.wsInputAreaHeight + 'px' }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsEditorMode === 'handshake' || __VLS_ctx.wsEditorMode === 'send' || __VLS_ctx.wsEditorMode === 'recv') }, null, null);
/** @type {__VLS_StyleScopedClasses['content-editor']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-pane" },
    ...{ class: ({
            'pane-hidden': __VLS_ctx.wsEditorMode === 'recv' ||
                (__VLS_ctx.wsEditorMode === 'handshake' && !__VLS_ctx.wsIsSplitView && __VLS_ctx.wsActiveTab !== 'request')
        }) },
    ...{ style: (__VLS_ctx.wsIsSplitView ? { flex: __VLS_ctx.wsLeftPaneFlex } : {}) },
});
/** @type {__VLS_StyleScopedClasses['editor-pane']} */ ;
/** @type {__VLS_StyleScopedClasses['pane-hidden']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "wsEditorElement1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.wsStartHorizontalDrag) },
    ...{ class: "split-divider-vertical" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsIsSplitView && __VLS_ctx.wsEditorMode === 'handshake') }, null, null);
/** @type {__VLS_StyleScopedClasses['split-divider-vertical']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-pane" },
    ...{ class: ({
            'pane-hidden': __VLS_ctx.wsEditorMode === 'send' ||
                (__VLS_ctx.wsEditorMode === 'handshake' && !__VLS_ctx.wsIsSplitView && __VLS_ctx.wsActiveTab !== 'response')
        }) },
    ...{ style: (__VLS_ctx.wsIsSplitView ? { flex: __VLS_ctx.wsRightPaneFlex } : {}) },
});
/** @type {__VLS_StyleScopedClasses['editor-pane']} */ ;
/** @type {__VLS_StyleScopedClasses['pane-hidden']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "wsEditorElement2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "context-menu" },
    ...{ style: ({ top: `${__VLS_ctx.wsMenuY}px`, left: `${__VLS_ctx.wsMenuX}px` }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.wsContextMenuVisible) }, null, null);
/** @type {__VLS_StyleScopedClasses['context-menu']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.ul, __VLS_intrinsics.ul)({
    ...{ class: "menu-list" },
});
/** @type {__VLS_StyleScopedClasses['menu-list']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ onClick: (__VLS_ctx.wsSendToReplay) },
    ...{ class: "menu-item" },
});
/** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "menu-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['menu-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "17 1 21 5 17 9",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M3 11V9a4 4 0 0 1 4-4h14",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "7 23 3 19 7 15",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M21 13v2a4 4 0 0 1-4 4H3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ onClick: (__VLS_ctx.wsClearData) },
    ...{ class: "menu-item danger" },
});
/** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "menu-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['menu-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "3 6 5 6 21 6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M10 11v6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 11v6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M9 6V4h6v2",
});
// @ts-ignore
[wsCurrentRow, wsCurrentRow, wsCurrentRow, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsEditorMode, wsIsSplitView, wsIsSplitView, wsIsSplitView, wsIsSplitView, wsIsSplitView, wsIsSplitView, wsIsSplitView, wsActiveTab, wsActiveTab, wsActiveTab, wsToggleSplitView, wsInputAreaHeight, wsInputAreaHeight, wsInputAreaHeight, wsLeftPaneFlex, wsStartHorizontalDrag, wsRightPaneFlex, wsMenuY, wsMenuX, wsContextMenuVisible, wsSendToReplay, wsClearData,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=WS_ScanUrl.vue.js.map