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
const HexEditor_vue_1 = __importDefault(require("@/components/js/HexEditor.vue"));
const eventBus_1 = __importDefault(require("@/components/js/utils/eventBus"));
// ============================================================
// ===== 常量 =================================================
// ============================================================
const SSE_ITEM_HEIGHT = 33; // 每行像素高度，需和 CSS tr 高度一致
const SSE_BUFFER = 10; // 虚拟滚动上下缓冲行数
const props = defineProps();
// ============================================================
// ===== 表格基础状态 =========================================
// ============================================================
const sseSearchText = (0, vue_1.ref)('');
const sseHoverRow = (0, vue_1.ref)(null);
const sseCurrentRow = (0, vue_1.ref)(null);
const sseCheckboxColWidth = (0, vue_1.ref)(80);
const sseShowColumnMenu = (0, vue_1.ref)(false);
// 表格列定义（StatusType 列放最前）
const sseTableColumns = (0, vue_1.reactive)([
    { key: 'StatusType', label: '类型', width: '90px', visible: true },
    { key: 'Domain', label: 'Domain', width: '150px', visible: true },
    { key: 'URL', label: 'URL', width: '250px', visible: true },
    { key: 'Method', label: 'Method', width: '70px', visible: true },
    { key: 'StatusCode', label: 'Status', width: '70px', visible: true },
    { key: 'MIME', label: 'MIME', width: '80px', visible: true },
    { key: 'RequestLength', label: 'Req(B)', width: '70px', visible: true },
    { key: 'ResponseLength', label: 'Resp(B)', width: '70px', visible: true },
    { key: 'TLS', label: 'TLS', width: '60px', visible: true },
    { key: 'RemoteIp', label: 'RemoteIP', width: '130px', visible: true },
    { key: 'ElapsedMs', label: 'Time(ms)', width: '90px', visible: false },
    { key: 'SSEEventType', label: 'EventType', width: '100px', visible: true },
    { key: 'SSEEventID', label: 'EventID', width: '80px', visible: false },
]);
/** 过滤出当前可见列 */
const sseVisibleColumns = (0, vue_1.computed)(() => sseTableColumns.filter(c => c.visible));
// ============================================================
// ===== 搜索过滤 =============================================
// ============================================================
/**
 * 搜索过滤：覆盖所有文本字段 + SSEEventData（纯字符串，直接检索）。
 * 搜索关键字搜索时如选中行不在过滤结果中则清除选中。
 */
const sseFilteredData = (0, vue_1.computed)(() => {
    const kw = sseSearchText.value.trim().toLowerCase();
    if (!kw)
        return props.SSETaskListTableData;
    return props.SSETaskListTableData.filter((item) => {
        const textFields = [
            item.Domain, item.URL, item.Method, item.RemoteIp,
            item.MIME, item.Proto, item.Title, item.TLS,
            item.SSEEventType, item.SSEEventID, item.SSEEventData,
            sseStatusText(item.StatusType),
            String(item.StatusCode ?? ''),
            String(item.RequestLength ?? ''),
            String(item.ResponseLength ?? ''),
            item.RawRequestOriginal,
            item.RawResponseOriginal,
        ];
        return textFields.some(f => f != null && String(f).toLowerCase().includes(kw));
    });
});
/**
 * 搜索触发回调：sseFilteredData 响应式自动更新，
 * 此处额外处理选中行是否还在结果中，若不在则清空编辑器。
 */
function onSseSearch() {
    if (sseCurrentRow.value) {
        const stillVisible = sseFilteredData.value.find((item) => item.IdeTraffic === sseCurrentRow.value.IdeTraffic);
        if (!stillVisible) {
            sseCurrentRow.value = null;
            sseEditor1?.setValue('');
            sseEditor2?.setValue('');
        }
    }
}
// ============================================================
// ===== StatusType 辅助 ======================================
// ============================================================
/**
 * StatusType → 中文文本映射
 * @param type - 状态类型（0/1/3）
 * @returns 对应的中文描述字符串
 */
function sseStatusText(type) {
    const map = { 0: '建立连接', 1: 'SSE事件', 3: '关闭连接' };
    return map[type] ?? '未知';
}
/**
 * StatusType → 徽章 CSS class 映射
 * @param type - 状态类型（0/1/3）
 * @returns 对应的 CSS class 字符串
 */
function sseStatusClass(type) {
    const map = {
        0: 'sse-status--connect',
        1: 'sse-status--event',
        3: 'sse-status--close',
    };
    return map[type] ?? '';
}
// ============================================================
// ===== 编辑器模式 ===========================================
// ============================================================
/**
 * 根据当前选中行的 StatusType 计算编辑器显示模式：
 * - 'empty'     : 未选中任何行
 * - 'handshake' : StatusType=0（建立连接）
 * - 'event'     : StatusType=1（SSE 事件）
 * - 'close'     : StatusType=3（关闭连接）
 */
const sseEditorMode = (0, vue_1.computed)(() => {
    if (!sseCurrentRow.value)
        return 'empty';
    switch (sseCurrentRow.value.StatusType) {
        case 0: return 'handshake';
        case 1: return 'event';
        case 3: return 'close';
        default: return 'empty';
    }
});
// ============================================================
// ===== 虚拟滚动 =============================================
// ============================================================
const sseScrollTop = (0, vue_1.ref)(0);
const sseTableContainerRef = (0, vue_1.ref)(null);
const sseTableHeight = (0, vue_1.ref)(200);
/**
 * 虚拟滚动计算：根据当前滚动位置和可视高度，
 * 计算应渲染的起止行索引、总高度和顶部偏移量。
 */
const sseVirtualInfo = (0, vue_1.computed)(() => {
    const total = sseFilteredData.value.length;
    const startIdx = Math.max(0, Math.floor(sseScrollTop.value / SSE_ITEM_HEIGHT) - SSE_BUFFER);
    const cnt = Math.ceil(sseTableHeight.value / SSE_ITEM_HEIGHT) + SSE_BUFFER * 2;
    const endIdx = Math.min(total, startIdx + cnt);
    return {
        startIdx,
        endIdx,
        totalHeight: total * SSE_ITEM_HEIGHT,
        offsetTop: startIdx * SSE_ITEM_HEIGHT,
    };
});
/** 当前虚拟滚动窗口内需渲染的行数据 */
const sseVirtualRows = (0, vue_1.computed)(() => sseFilteredData.value.slice(sseVirtualInfo.value.startIdx, sseVirtualInfo.value.endIdx));
/**
 * 表格容器滚动事件处理，更新虚拟滚动位置
 * @param e - 滚动事件对象
 */
function onSseTableScroll(e) {
    sseScrollTop.value = e.target.scrollTop;
}
// ============================================================
// ===== 编辑器实例 ===========================================
// ============================================================
const sseEditorElement1 = (0, vue_1.ref)(null);
const sseEditorElement2 = (0, vue_1.ref)(null);
const sseInputAreaHeight = (0, vue_1.ref)(200);
const sseActiveTab = (0, vue_1.ref)('request');
const sseIsSplitView = (0, vue_1.ref)(false);
const sseLeftPaneFlex = (0, vue_1.ref)('1 1 50%');
const sseRightPaneFlex = (0, vue_1.ref)('1 1 50%');
const sseRequestText = (0, vue_1.ref)('');
const sseResponseText = (0, vue_1.ref)('');
// ---- Hex 模式状态（仅 handshake 模式有效） ----
const sseRequestHexMode = (0, vue_1.ref)(false);
const sseResponseHexMode = (0, vue_1.ref)(false);
const sseHexEditor1Ref = (0, vue_1.ref)(null);
const sseHexEditor2Ref = (0, vue_1.ref)(null);
/** 编辑器1实例（请求/SSE事件内容编辑器） */
let sseEditor1 = null;
/** 编辑器2实例（响应头编辑器，仅 handshake 模式使用） */
let sseEditor2 = null;
// ============================================================
// ===== 更新编辑器内容 =======================================
// ============================================================
/**
 * 更新 editor1（请求头 / SSE 事件数据）
 *   StatusType=0：拼接请求行 + RawRequestOriginal
 *   StatusType=1：显示 SSEEventData（纯字符串）+ 元信息
 */
function sseUpdateEditor1() {
    if (!sseCurrentRow.value || !sseEditor1)
        return;
    const row = sseCurrentRow.value;
    let text = '';
    if (row.StatusType === 0) {
        // 建立连接：拼接请求行 + 请求头
        const requestLine = `${row.Method ?? 'GET'} ${row.URL ?? ''} ${row.Proto ?? 'HTTP/1.1'}\r\n`;
        text = requestLine + (row.RawRequestOriginal ?? '');
    }
    else if (row.StatusType === 1) {
        // SSE 事件数据（纯字符串，Go 端不做 base64 编码）
        // 拼接事件元信息 + 数据
        const parts = [];
        if (row.SSEEventType)
            parts.push(`event: ${row.SSEEventType}`);
        if (row.SSEEventID)
            parts.push(`id: ${row.SSEEventID}`);
        if (row.SSERetry)
            parts.push(`retry: ${row.SSERetry}`);
        if (row.SSEEventData)
            parts.push(`data: ${row.SSEEventData}`);
        text = parts.length > 0 ? parts.join('\r\n') : '（无事件数据）';
    }
    sseRequestText.value = text;
    // 仅在非 Hex 模式下直接写入编辑器
    if (!sseRequestHexMode.value) {
        sseEditor1.setValue(String(text));
    }
}
/**
 * 更新 editor2（响应头，仅 StatusType=0 时使用）
 * 建立连接行：拼接响应状态行 + RawResponseOriginal
 */
function sseUpdateEditor2() {
    if (!sseCurrentRow.value || !sseEditor2)
        return;
    const row = sseCurrentRow.value;
    let text = '';
    if (row.StatusType === 0) {
        // 建立连接：拼接响应行 + 响应头
        const statusLine = `${row.Proto ?? 'HTTP/1.1'} ${row.StatusCode ?? 200} OK\r\n`;
        text = statusLine + (row.RawResponseOriginal ?? '');
    }
    sseResponseText.value = text;
    // 仅在非 Hex 模式下直接写入编辑器
    if (!sseResponseHexMode.value) {
        sseEditor2.setValue(String(text));
    }
}
// ============================================================
// ===== 选中行处理 ===========================================
// ============================================================
/**
 * 选中表格行，更新编辑器内容
 * @param IdeTraffic - 流量唯一标识符
 */
async function sseGetSelectRow(IdeTraffic) {
    const row = sseFilteredData.value.find((item) => item.IdeTraffic === IdeTraffic);
    if (!row)
        return;
    sseCurrentRow.value = row;
    await (0, vue_1.nextTick)();
    if (row.StatusType === 0) {
        // 建立连接：初始显示请求 Tab，非分屏模式，清空并更新两个编辑器
        sseActiveTab.value = 'request';
        sseIsSplitView.value = false;
        sseEditor1?.clear();
        sseEditor2?.clear();
        sseUpdateEditor1();
        sseUpdateEditor2();
    }
    else if (row.StatusType === 1) {
        // SSE 事件：清除 Hex 模式，使用 editor1 显示事件内容
        sseRequestHexMode.value = false;
        sseEditor1?.clear();
        sseUpdateEditor1();
    }
    // StatusType=3（关闭连接）：关闭提示面板，无需操作编辑器
    (0, vue_1.nextTick)(() => {
        sseEditor1?.updateHeight();
        sseEditor2?.updateHeight();
    });
}
// ============================================================
// ===== Tab 切换（仅 handshake 模式有效）=====================
// ============================================================
/**
 * 切换请求/响应 Tab（仅在 handshake 编辑器模式下生效）
 * @param tab - 目标 Tab 名称（'request' | 'response'）
 */
function sseSetActiveTab(tab) {
    if (sseEditorMode.value !== 'handshake')
        return;
    sseActiveTab.value = tab;
    (0, vue_1.nextTick)(() => {
        sseEditor1?.updateHeight();
        sseEditor2?.updateHeight();
    });
}
// ============================================================
// ===== Hex 切换（仅 handshake 模式有效）=====================
// ============================================================
/**
 * 切换请求编辑器的 Hex 模式（仅在 handshake 编辑器模式下生效）
 * 关闭 Hex 模式时将文本内容回写到编辑器
 */
function sseToggleRequestHex() {
    if (sseEditorMode.value !== 'handshake')
        return;
    sseRequestHexMode.value = !sseRequestHexMode.value;
    if (!sseRequestHexMode.value) {
        (0, vue_1.nextTick)(() => { sseEditor1?.setValue(sseRequestText.value || ''); });
    }
}
/**
 * 切换响应编辑器的 Hex 模式（仅在 handshake 编辑器模式下生效）
 * 关闭 Hex 模式时将文本内容回写到编辑器
 */
function sseToggleResponseHex() {
    if (sseEditorMode.value !== 'handshake')
        return;
    sseResponseHexMode.value = !sseResponseHexMode.value;
    if (!sseResponseHexMode.value) {
        (0, vue_1.nextTick)(() => { sseEditor2?.setValue(sseResponseText.value || ''); });
    }
}
/**
 * Hex 编辑器1内容变化回调，同步到 sseRequestText
 * @param newText - 新的文本内容
 */
function onSseHex1Change(newText) {
    sseRequestText.value = newText;
}
/**
 * Hex 编辑器2内容变化回调，同步到 sseResponseText
 * @param newText - 新的文本内容
 */
function onSseHex2Change(newText) {
    sseResponseText.value = newText;
}
// ============================================================
// ===== 分屏（仅 handshake 模式有效）=========================
// ============================================================
/**
 * 切换左右分屏模式（仅在 handshake 编辑器模式下生效）
 * 开启分屏后同步刷新两个编辑器的内容和高度
 */
function sseToggleSplitView() {
    if (sseEditorMode.value !== 'handshake')
        return;
    sseIsSplitView.value = !sseIsSplitView.value;
    (0, vue_1.nextTick)(() => {
        sseEditor1?.updateHeight();
        sseEditor2?.updateHeight();
        if (sseIsSplitView.value) {
            sseEditor1?.setValue(sseRequestText.value);
            sseEditor2?.setValue(sseResponseText.value);
        }
    });
}
/**
 * 水平拖拽分割条，动态调整左右编辑器面板宽度
 * @param event - 鼠标按下事件
 */
function sseStartHorizontalDrag(event) {
    const container = event.target.parentElement;
    if (!container)
        return;
    const totalW = container.getBoundingClientRect().width - 5;
    let lastX = event.clientX;
    function onMove(e) {
        const delta = e.clientX - lastX;
        lastX = e.clientX;
        const leftEl = container.querySelector('.editor-pane:first-child');
        const rightEl = container.querySelector('.editor-pane:last-child');
        if (!leftEl || !rightEl)
            return;
        const newL = Math.max(150, Math.min(totalW - 150, leftEl.getBoundingClientRect().width + delta));
        leftEl.style.flex = `0 0 ${newL}px`;
        rightEl.style.flex = `0 0 ${totalW - newL}px`;
        sseEditor1?.updateHeight();
        sseEditor2?.updateHeight();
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
// ===== 上下分割线拖动（表格 ↔ 编辑器高度）==================
// ============================================================
/** 是否正在拖动上下分割线 */
const sseIsDragging = (0, vue_1.ref)(false);
/** 拖动开始时的鼠标 Y 坐标 */
const sseInitialY = (0, vue_1.ref)(0);
/**
 * 开始拖动上下分割线
 * @param event - 鼠标按下事件
 */
function sseStartDrag(event) {
    sseIsDragging.value = true;
    sseInitialY.value = event.clientY;
    document.addEventListener('mousemove', sseOnDrag);
    document.addEventListener('mouseup', sseStopDrag);
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'ns-resize';
}
/**
 * 拖动中：动态调整表格高度和编辑器高度
 * @param event - 鼠标移动事件
 */
function sseOnDrag(event) {
    if (!sseIsDragging.value)
        return;
    const delta = event.clientY - sseInitialY.value;
    sseTableHeight.value = Math.max(80, sseTableHeight.value + delta);
    sseInputAreaHeight.value = Math.max(80, sseInputAreaHeight.value - delta);
    sseInitialY.value = event.clientY;
    // 关闭/空面板通过 :style 绑定自动响应高度；编辑器需手动通知
    sseEditor1?.updateHeight();
    sseEditor2?.updateHeight();
}
/** 停止拖动上下分割线，移除事件监听 */
function sseStopDrag() {
    sseIsDragging.value = false;
    document.removeEventListener('mousemove', sseOnDrag);
    document.removeEventListener('mouseup', sseStopDrag);
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
}
// ============================================================
// ===== 列宽调整 =============================================
// ============================================================
/** 是否正在调整列宽 */
const sseIsResizing = (0, vue_1.ref)(false);
/** 当前正在调整的列索引 */
const sseResizingColumnIndex = (0, vue_1.ref)(-1);
/** 调整列宽时鼠标起始 X 坐标 */
const sseStartX = (0, vue_1.ref)(0);
/** 调整列宽时列的初始宽度（像素数值） */
const sseStartWidth = (0, vue_1.ref)(0);
/**
 * 拖动调整复选框列宽
 * @param event - 鼠标按下事件
 */
function onSseResizeCheckboxCol(event) {
    event.preventDefault();
    event.stopPropagation();
    const initX = event.clientX;
    const initW = sseCheckboxColWidth.value;
    function onMove(e) {
        sseCheckboxColWidth.value = Math.max(40, initW + (e.clientX - initX));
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
/**
 * 开始拖动调整指定列宽
 * @param event       - 鼠标按下事件
 * @param columnIndex - 列在 sseTableColumns 中的索引
 */
function onSseResizeStart(event, columnIndex) {
    event.preventDefault();
    event.stopPropagation();
    if (columnIndex < 0 || columnIndex >= sseTableColumns.length)
        return;
    sseIsResizing.value = true;
    sseResizingColumnIndex.value = columnIndex;
    sseStartX.value = event.clientX;
    sseStartWidth.value = parseInt(sseTableColumns[columnIndex].width) || 120;
    document.addEventListener('mousemove', onSseColumnResize);
    document.addEventListener('mouseup', onSseResizeEnd);
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'col-resize';
}
/**
 * 拖动中：实时更新正在调整的列宽，最小宽度 50px
 * @param event - 鼠标移动事件
 */
function onSseColumnResize(event) {
    if (!sseIsResizing.value || sseResizingColumnIndex.value === -1)
        return;
    sseTableColumns[sseResizingColumnIndex.value].width =
        Math.max(50, sseStartWidth.value + (event.clientX - sseStartX.value)) + 'px';
}
/** 停止列宽调整，重置状态并移除事件监听 */
function onSseResizeEnd() {
    sseIsResizing.value = false;
    sseResizingColumnIndex.value = -1;
    document.removeEventListener('mousemove', onSseColumnResize);
    document.removeEventListener('mouseup', onSseResizeEnd);
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
}
// ============================================================
// ===== 右键菜单 =============================================
// ============================================================
/** 右键上下文菜单是否可见 */
const sseContextMenuVisible = (0, vue_1.ref)(false);
/** 右键菜单 X 坐标（屏幕像素） */
const sseMenuX = (0, vue_1.ref)(0);
/** 右键菜单 Y 坐标（屏幕像素） */
const sseMenuY = (0, vue_1.ref)(0);
/**
 * 显示右键上下文菜单
 * @param event - 鼠标右键事件
 */
function showSseContextMenu(event) {
    sseContextMenuVisible.value = true;
    sseMenuX.value = event.clientX;
    sseMenuY.value = event.clientY;
    event.preventDefault();
}
/**
 * 右键菜单：将当前选中行的 SSE 数据发送到 Replay 模块
 * 构造 packetData 后通过 eventBus 发出 'newTask:sendToReplaySSE' 事件
 */
function sseSendToReplay() {
    sseContextMenuVisible.value = false;
    const row = sseCurrentRow.value;
    if (!row)
        return;
    const packetData = {
        name: `SSE ${row.URL || ''}`,
        wsFlag: 2,
        packetType: 'sse',
        StatusType: row.StatusType, // 0=建立连接 1=SSE事件 3=关闭连接（无发送）
        SSEUrl: row.SSEUrl || row.URL || '',
        SSEHeader: row.SSEHeader || row.RawRequestOriginal || '',
        SSEEventData: row.SSEEventData || '',
        SSEEventType: row.SSEEventType || '',
        SSEEventID: row.SSEEventID || '',
        SSEResponseMessage: row.RawResponseOriginal || '',
        IdeTraffic: row.IdeTraffic,
    };
    (0, vue_1.nextTick)(() => {
        eventBus_1.default.emit('newTask:sendToReplaySSE', JSON.parse(JSON.stringify(packetData)));
    });
}
/**
 * 右键菜单：清除当前选中行及编辑器内容
 */
function sseClearData() {
    sseContextMenuVisible.value = false;
    sseCurrentRow.value = null;
    sseRequestText.value = '';
    sseResponseText.value = '';
    sseEditor1?.setValue('');
    sseEditor2?.setValue('');
}
// ============================================================
// ===== 全选 =================================================
// ============================================================
/**
 * 切换全选/反全选：若当前所有过滤结果行均已选中则反选，否则全选
 */
function sseSelectAll() {
    const allSelected = sseFilteredData.value.every((item) => item.Selected);
    sseFilteredData.value.forEach((item) => { item.Selected = !allSelected; });
}
// ============================================================
// ===== 状态码着色 ===========================================
// ============================================================
/**
 * 根据 HTTP 状态码返回对应的 CSS class
 * @param code - HTTP 状态码
 * @returns CSS class 字符串（'status-2xx' | 'status-3xx' | 'status-4xx' | 'status-5xx' | ''）
 */
function statusCodeClass(code) {
    if (!code)
        return '';
    if (code >= 200 && code < 300)
        return 'status-2xx';
    if (code >= 300 && code < 400)
        return 'status-3xx';
    if (code >= 400 && code < 500)
        return 'status-4xx';
    if (code >= 500)
        return 'status-5xx';
    return '';
}
// ============================================================
// ===== 点击外部关闭菜单 =====================================
// ============================================================
/**
 * 全局点击事件处理：点击右键菜单或列设置菜单外部区域时自动关闭对应菜单
 * @param event - 鼠标点击事件
 */
function handleSseClickOutside(event) {
    if (sseContextMenuVisible.value) {
        const menu = document.querySelector('.context-menu');
        if (menu && !menu.contains(event.target))
            sseContextMenuVisible.value = false;
    }
    if (sseShowColumnMenu.value) {
        const colMenu = document.querySelector('.column-setting-menu');
        if (colMenu && !colMenu.contains(event.target))
            sseShowColumnMenu.value = false;
    }
}
/** 本地缓存数据（备用，当前逻辑使用 props.SSETaskListTableData） */
const localData = (0, vue_1.reactive)([]);
// ============================================================
// ===== 监听数据更新 =========================================
// ============================================================
/**
 * 监听 SSETaskListTableData 变化：若当前选中行数据有更新，
 * 同步刷新 sseCurrentRow 引用以触发编辑器内容更新
 */
(0, vue_1.watch)(() => props.SSETaskListTableData, () => {
    if (!sseCurrentRow.value)
        return;
    const updated = props.SSETaskListTableData.find((item) => item.IdeTraffic === sseCurrentRow.value.IdeTraffic);
    if (updated) {
        sseCurrentRow.value = updated;
    }
}, { deep: true });
// ============================================================
// ===== 生命周期 =============================================
// ============================================================
(0, vue_1.onMounted)(async () => {
    await (0, vue_1.nextTick)();
    // 初始化两个 HTTP 编辑器实例
    sseEditor1 = (0, useHttpEditor_1.useHttpEditor)(sseEditorElement1, { editorHeight: sseInputAreaHeight.value });
    sseEditor2 = (0, useHttpEditor_1.useHttpEditor)(sseEditorElement2, { editorHeight: sseInputAreaHeight.value });
    await sseEditor1.createEditor();
    await sseEditor2.createEditor();
    // 注册全局点击监听，用于关闭右键菜单和列设置菜单
    document.addEventListener('click', handleSseClickOutside);
    // 初始高度：表格占 60%，编辑器占 40%
    const h = window.innerHeight - 90;
    sseTableHeight.value = Math.floor(h * 0.6);
    sseInputAreaHeight.value = Math.floor(h * 0.4);
});
(0, vue_1.onUnmounted)(() => {
    // 销毁编辑器实例，防止内存泄漏
    sseEditor1?.destroyEditor();
    sseEditor2?.destroyEditor();
    document.removeEventListener('click', handleSseClickOutside);
});
(0, vue_1.onBeforeUnmount)(() => {
    // 移除可能残留的鼠标事件监听，防止组件销毁后仍响应事件
    document.removeEventListener('mousemove', sseOnDrag);
    document.removeEventListener('mouseup', sseStopDrag);
    document.removeEventListener('mousemove', onSseColumnResize);
    document.removeEventListener('mouseup', onSseResizeEnd);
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
    ...{ class: "sse-tab-container" },
});
/** @type {__VLS_StyleScopedClasses['sse-tab-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-row" },
});
/** @type {__VLS_StyleScopedClasses['form-row']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-group-horizontal" },
});
/** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    ...{ onInput: (__VLS_ctx.onSseSearch) },
    ...{ onKeydown: (__VLS_ctx.onSseSearch) },
    value: (__VLS_ctx.sseSearchText),
    type: "text",
    ...{ class: "form-input-search" },
    placeholder: "搜索 SSE（域名/URL/事件类型/事件数据...）",
});
/** @type {__VLS_StyleScopedClasses['form-input-search']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.onSseSearch) },
    ...{ class: "sse-search-btn" },
});
/** @type {__VLS_StyleScopedClasses['sse-search-btn']} */ ;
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
if (__VLS_ctx.sseSearchText) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "sse-search-count" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-search-count']} */ ;
    (__VLS_ctx.sseFilteredData.length);
    (props.SSETaskListTableData?.length);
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
    ...{ onScroll: (__VLS_ctx.onSseTableScroll) },
    ...{ onContextmenu: (...[$event]) => {
            __VLS_ctx.showSseContextMenu($event);
            // @ts-ignore
            [onSseSearch, onSseSearch, onSseSearch, sseSearchText, sseSearchText, sseFilteredData, onSseTableScroll, showSseContextMenu,];
        } },
    ...{ class: "table-container" },
    ref: "sseTableContainerRef",
    ...{ style: ({ height: __VLS_ctx.sseTableHeight + 'px', overflow: 'auto' }) },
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
    ...{ style: ({ width: __VLS_ctx.sseCheckboxColWidth + 'px' }) },
});
/** @type {__VLS_StyleScopedClasses['checkbox-column']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "checkbox-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['checkbox-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.sseSelectAll) },
    type: "checkbox",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "column-title" },
});
/** @type {__VLS_StyleScopedClasses['column-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.onSseResizeCheckboxCol) },
    ...{ class: "resize-handle" },
    title: "拖动调整列宽",
});
/** @type {__VLS_StyleScopedClasses['resize-handle']} */ ;
for (const [column] of __VLS_vFor((__VLS_ctx.sseVisibleColumns))) {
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
                __VLS_ctx.onSseResizeStart($event, __VLS_ctx.sseTableColumns.indexOf(column));
                // @ts-ignore
                [sseTableHeight, sseCheckboxColWidth, sseSelectAll, onSseResizeCheckboxCol, sseVisibleColumns, onSseResizeStart, sseTableColumns,];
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
            __VLS_ctx.sseShowColumnMenu = !__VLS_ctx.sseShowColumnMenu;
            // @ts-ignore
            [sseShowColumnMenu, sseShowColumnMenu,];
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
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseShowColumnMenu) }, null, null);
/** @type {__VLS_StyleScopedClasses['column-setting-menu']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "column-setting-title" },
});
/** @type {__VLS_StyleScopedClasses['column-setting-title']} */ ;
for (const [col] of __VLS_vFor((__VLS_ctx.sseTableColumns))) {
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
    [sseTableColumns, sseShowColumnMenu,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({
    ...{ class: "table-body" },
});
/** @type {__VLS_StyleScopedClasses['table-body']} */ ;
if (__VLS_ctx.sseVirtualInfo.offsetTop > 0) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        ...{ style: ({ height: __VLS_ctx.sseVirtualInfo.offsetTop + 'px' }) },
        'aria-hidden': "true",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        colspan: (__VLS_ctx.sseVisibleColumns.length + 2),
        ...{ style: {} },
    });
}
for (const [item] of __VLS_vFor((__VLS_ctx.sseVirtualRows))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        ...{ onMouseover: (...[$event]) => {
                __VLS_ctx.sseHoverRow = item.IdeTraffic;
                // @ts-ignore
                [sseVisibleColumns, sseVirtualInfo, sseVirtualInfo, sseVirtualRows, sseHoverRow,];
            } },
        ...{ onMouseleave: (...[$event]) => {
                __VLS_ctx.sseHoverRow = null;
                // @ts-ignore
                [sseHoverRow,];
            } },
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.sseGetSelectRow(item.IdeTraffic);
                // @ts-ignore
                [sseGetSelectRow,];
            } },
        key: (item.IdeTraffic),
        ...{ class: "table-row" },
        ...{ class: ({
                'row-hover': __VLS_ctx.sseHoverRow === item.IdeTraffic,
                'row-selected': __VLS_ctx.sseCurrentRow && __VLS_ctx.sseCurrentRow.IdeTraffic === item.IdeTraffic,
                'row-status-connect': item.StatusType === 0,
                'row-status-event': item.StatusType === 1,
                'row-status-close': item.StatusType === 3,
            }) },
        ...{ style: {} },
        title: "点击查看详情",
    });
    /** @type {__VLS_StyleScopedClasses['table-row']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-hover']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-connect']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-event']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-status-close']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ class: "checkbox-cell" },
        ...{ style: ({ width: __VLS_ctx.sseCheckboxColWidth + 'px' }) },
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
    (__VLS_ctx.sseFilteredData.indexOf(item) + 1);
    for (const [column] of __VLS_vFor((__VLS_ctx.sseVisibleColumns))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            key: (column.key),
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        if (column.key === 'StatusType') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: (['sse-status-badge', __VLS_ctx.sseStatusClass(item.StatusType)]) },
                title: (__VLS_ctx.sseStatusText(item.StatusType)),
            });
            /** @type {__VLS_StyleScopedClasses['sse-status-badge']} */ ;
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
                __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                    d: "M22 12h-4l-3 9L9 3l-3 9H2",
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
                ...{ class: "sse-status-text" },
            });
            /** @type {__VLS_StyleScopedClasses['sse-status-text']} */ ;
            (__VLS_ctx.sseStatusText(item.StatusType));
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
        [sseFilteredData, sseCheckboxColWidth, sseVisibleColumns, sseHoverRow, sseCurrentRow, sseCurrentRow, sseStatusClass, sseStatusText, sseStatusText, statusCodeClass,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ style: {} },
    });
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
    ...{ style: ({ height: Math.max(0, __VLS_ctx.sseVirtualInfo.totalHeight - __VLS_ctx.sseVirtualInfo.offsetTop - __VLS_ctx.sseVirtualRows.length * __VLS_ctx.SSE_ITEM_HEIGHT) + 'px' }) },
    'aria-hidden': "true",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
    colspan: (__VLS_ctx.sseVisibleColumns.length + 2),
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.sseStartDrag) },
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
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseEditorMode === 'handshake') }, null, null);
/** @type {__VLS_StyleScopedClasses['sub-navigation']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sub-tabs" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['sub-tabs']} */ ;
if (!__VLS_ctx.sseIsSplitView) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(!__VLS_ctx.sseIsSplitView))
                    return;
                __VLS_ctx.sseSetActiveTab('request');
                // @ts-ignore
                [sseVisibleColumns, sseVirtualInfo, sseVirtualInfo, sseVirtualRows, SSE_ITEM_HEIGHT, sseStartDrag, sseEditorMode, sseIsSplitView, sseSetActiveTab,];
            } },
        ...{ class: "sub-tab" },
        ...{ class: ({ active: __VLS_ctx.sseActiveTab === 'request' }) },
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
                if (!(!__VLS_ctx.sseIsSplitView))
                    return;
                __VLS_ctx.sseSetActiveTab('response');
                // @ts-ignore
                [sseSetActiveTab, sseActiveTab,];
            } },
        ...{ class: "sub-tab" },
        ...{ class: ({ active: __VLS_ctx.sseActiveTab === 'response' }) },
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
    if (__VLS_ctx.sseActiveTab === 'request') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.sseToggleRequestHex) },
            ...{ class: "sub-tab" },
            ...{ class: ({ active: __VLS_ctx.sseRequestHexMode }) },
            title: "切换 Hex 模式",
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
            width: "20",
            height: "14",
            rx: "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "8",
            y1: "21",
            x2: "16",
            y2: "21",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "17",
            x2: "12",
            y2: "21",
        });
    }
    if (__VLS_ctx.sseActiveTab === 'response') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.sseToggleResponseHex) },
            ...{ class: "sub-tab" },
            ...{ class: ({ active: __VLS_ctx.sseResponseHexMode }) },
            title: "切换 Hex 模式",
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
            width: "20",
            height: "14",
            rx: "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "8",
            y1: "21",
            x2: "16",
            y2: "21",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "17",
            x2: "12",
            y2: "21",
        });
    }
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "split-label" },
    });
    /** @type {__VLS_StyleScopedClasses['split-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.sseToggleRequestHex) },
        ...{ class: "sub-tab" },
        ...{ class: ({ active: __VLS_ctx.sseRequestHexMode }) },
        ...{ style: {} },
        title: "请求 Hex 模式",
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
        width: "20",
        height: "14",
        rx: "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "8",
        y1: "21",
        x2: "16",
        y2: "21",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "12",
        y1: "17",
        x2: "12",
        y2: "21",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "split-label" },
    });
    /** @type {__VLS_StyleScopedClasses['split-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.sseToggleResponseHex) },
        ...{ class: "sub-tab" },
        ...{ class: ({ active: __VLS_ctx.sseResponseHexMode }) },
        ...{ style: {} },
        title: "响应 Hex 模式",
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
        width: "20",
        height: "14",
        rx: "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "8",
        y1: "21",
        x2: "16",
        y2: "21",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "12",
        y1: "17",
        x2: "12",
        y2: "21",
    });
}
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.sseToggleSplitView) },
    ...{ class: "sub-tab" },
    ...{ class: ({ active: __VLS_ctx.sseIsSplitView }) },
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
    ...{ class: "sse-single-header" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseEditorMode === 'event') }, null, null);
/** @type {__VLS_StyleScopedClasses['sse-single-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M22 12h-4l-3 9L9 3l-3 9H2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
if (__VLS_ctx.sseCurrentRow && __VLS_ctx.sseCurrentRow.SSEEventType) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "sse-event-type-badge" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-event-type-badge']} */ ;
    (__VLS_ctx.sseCurrentRow.SSEEventType);
}
if (__VLS_ctx.sseCurrentRow && __VLS_ctx.sseCurrentRow.SSEEventID) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "sse-event-id-badge" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-event-id-badge']} */ ;
    (__VLS_ctx.sseCurrentRow.SSEEventID);
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-close-tip" },
    ...{ style: ({ height: __VLS_ctx.sseInputAreaHeight + 'px' }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseEditorMode === 'close') }, null, null);
/** @type {__VLS_StyleScopedClasses['sse-close-tip']} */ ;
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
if (__VLS_ctx.sseCurrentRow) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "sse-close-tip-sub" },
    });
    /** @type {__VLS_StyleScopedClasses['sse-close-tip-sub']} */ ;
    (__VLS_ctx.sseCurrentRow.Domain);
    (__VLS_ctx.sseCurrentRow.URL);
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "sse-empty-editor" },
    ...{ style: ({ height: __VLS_ctx.sseInputAreaHeight + 'px' }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseEditorMode === 'empty') }, null, null);
/** @type {__VLS_StyleScopedClasses['sse-empty-editor']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "32",
    height: "32",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "#ced4da",
    'stroke-width': "1.5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M22 12h-4l-3 9L9 3l-3 9H2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "content-editor" },
    ...{ class: (__VLS_ctx.sseIsSplitView ? 'content-editor-split' : 'content-editor-single') },
    ...{ style: ({ height: __VLS_ctx.sseInputAreaHeight + 'px' }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseEditorMode === 'handshake' || __VLS_ctx.sseEditorMode === 'event') }, null, null);
/** @type {__VLS_StyleScopedClasses['content-editor']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-pane" },
    ...{ class: ({
            'pane-hidden': (__VLS_ctx.sseEditorMode === 'handshake' && !__VLS_ctx.sseIsSplitView && __VLS_ctx.sseActiveTab !== 'request')
        }) },
    ...{ style: (__VLS_ctx.sseIsSplitView ? { flex: __VLS_ctx.sseLeftPaneFlex } : {}) },
});
/** @type {__VLS_StyleScopedClasses['editor-pane']} */ ;
/** @type {__VLS_StyleScopedClasses['pane-hidden']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "sseEditorElement1",
    ...{ style: ({ display: (__VLS_ctx.sseEditorMode === 'handshake' && __VLS_ctx.sseRequestHexMode) ? 'none' : 'block' }) },
});
if (__VLS_ctx.sseEditorMode === 'handshake' && __VLS_ctx.sseRequestHexMode) {
    const __VLS_0 = HexEditor_vue_1.default;
    // @ts-ignore
    const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
        ...{ 'onChange': {} },
        ref: "sseHexEditor1Ref",
        rawText: (__VLS_ctx.sseRequestText),
        ...{ style: {} },
    }));
    const __VLS_2 = __VLS_1({
        ...{ 'onChange': {} },
        ref: "sseHexEditor1Ref",
        rawText: (__VLS_ctx.sseRequestText),
        ...{ style: {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_1));
    let __VLS_5;
    const __VLS_6 = ({ change: {} },
        { onChange: (__VLS_ctx.onSseHex1Change) });
    var __VLS_7 = {};
    var __VLS_3;
    var __VLS_4;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.sseStartHorizontalDrag) },
    ...{ class: "split-divider-vertical" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseIsSplitView && __VLS_ctx.sseEditorMode === 'handshake') }, null, null);
/** @type {__VLS_StyleScopedClasses['split-divider-vertical']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-pane" },
    ...{ class: ({
            'pane-hidden': __VLS_ctx.sseEditorMode === 'event' ||
                (__VLS_ctx.sseEditorMode === 'handshake' && !__VLS_ctx.sseIsSplitView && __VLS_ctx.sseActiveTab !== 'response')
        }) },
    ...{ style: (__VLS_ctx.sseIsSplitView ? { flex: __VLS_ctx.sseRightPaneFlex } : {}) },
});
/** @type {__VLS_StyleScopedClasses['editor-pane']} */ ;
/** @type {__VLS_StyleScopedClasses['pane-hidden']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "sseEditorElement2",
    ...{ style: ({ display: (__VLS_ctx.sseEditorMode === 'handshake' && __VLS_ctx.sseResponseHexMode) ? 'none' : 'block' }) },
});
if (__VLS_ctx.sseEditorMode === 'handshake' && __VLS_ctx.sseResponseHexMode) {
    const __VLS_9 = HexEditor_vue_1.default;
    // @ts-ignore
    const __VLS_10 = __VLS_asFunctionalComponent1(__VLS_9, new __VLS_9({
        ...{ 'onChange': {} },
        ref: "sseHexEditor2Ref",
        rawText: (__VLS_ctx.sseResponseText),
        ...{ style: {} },
    }));
    const __VLS_11 = __VLS_10({
        ...{ 'onChange': {} },
        ref: "sseHexEditor2Ref",
        rawText: (__VLS_ctx.sseResponseText),
        ...{ style: {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_10));
    let __VLS_14;
    const __VLS_15 = ({ change: {} },
        { onChange: (__VLS_ctx.onSseHex2Change) });
    var __VLS_16 = {};
    var __VLS_12;
    var __VLS_13;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "context-menu" },
    ...{ style: ({ top: `${__VLS_ctx.sseMenuY}px`, left: `${__VLS_ctx.sseMenuX}px` }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.sseContextMenuVisible) }, null, null);
/** @type {__VLS_StyleScopedClasses['context-menu']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.ul, __VLS_intrinsics.ul)({
    ...{ class: "menu-list" },
});
/** @type {__VLS_StyleScopedClasses['menu-list']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ onClick: (__VLS_ctx.sseSendToReplay) },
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
    ...{ onClick: (__VLS_ctx.sseClearData) },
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
var __VLS_8 = __VLS_7, __VLS_17 = __VLS_16;
// @ts-ignore
[sseCurrentRow, sseCurrentRow, sseCurrentRow, sseCurrentRow, sseCurrentRow, sseCurrentRow, sseCurrentRow, sseCurrentRow, sseCurrentRow, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseEditorMode, sseIsSplitView, sseIsSplitView, sseIsSplitView, sseIsSplitView, sseIsSplitView, sseIsSplitView, sseIsSplitView, sseActiveTab, sseActiveTab, sseActiveTab, sseActiveTab, sseActiveTab, sseToggleRequestHex, sseToggleRequestHex, sseRequestHexMode, sseRequestHexMode, sseRequestHexMode, sseRequestHexMode, sseToggleResponseHex, sseToggleResponseHex, sseResponseHexMode, sseResponseHexMode, sseResponseHexMode, sseResponseHexMode, sseToggleSplitView, sseInputAreaHeight, sseInputAreaHeight, sseInputAreaHeight, sseLeftPaneFlex, sseRequestText, onSseHex1Change, sseStartHorizontalDrag, sseRightPaneFlex, sseResponseText, onSseHex2Change, sseMenuY, sseMenuX, sseContextMenuVisible, sseSendToReplay, sseClearData,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=SSE_ScanUrl.vue.js.map