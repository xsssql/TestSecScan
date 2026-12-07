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
const HexEditor_vue_1 = __importDefault(require("@/components/js/HexEditor.vue"));
const useHttpEditor_1 = require("@/components/js/useHttpEditor");
const tools_1 = require("@/components/js/tools");
const httpUtils_1 = require("@/components/js/httpUtils");
const htmlProcessor_1 = require("@/components/js/htmlProcessor");
// ── 组件属性（从父组件 ReplayModule 传入） ──
const __VLS_props = defineProps({
    /** 当前活动的数据包对象 */
    activePacket: { type: Object, default: null },
    /** 当前活动的数据包 ID (IdeTraffic) */
    activePacketId: { type: String, default: null },
    /** 当前活动分组对象 */
    activeGroup: { type: Object, default: null },
    /** 所有分组数据（用于 flatMap 查找包） */
    groups: { type: Array, default: () => [] },
    /** 全局必要配置信息 */
    GConfig: { type: Object, default: () => ({}) },
});
const props = __VLS_props;
// ── 组件事件 ──
const __VLS_emit = defineEmits([
    'save-current-packet', // 通知父组件保存当前数据包
    'save-all', // 通知父组件保存所有数据
    'close-all-menus', // 通知父组件关闭所有弹出菜单
]);
const emit = __VLS_emit;
// ── 请求类型选项列表（对应顶部 Type 单选组） ──
const requestTypes = [
    { value: 'raw', label: 'Raw', desc: '不转换，保持原始数据包内容' },
    { value: 'json', label: 'JSON', desc: '请求体转 JSON 对象，Content-Type: application/json' },
    { value: 'form', label: 'Form', desc: '请求体转 URL 编码表单，Content-Type: application/x-www-form-urlencoded' },
    { value: 'multipart', label: 'x-Form', desc: '转为 multipart/form-data 上传格式' },
    { value: 'xml', label: 'XML', desc: '自动设置 Content-Type: application/xml' },
];
// ── UI 与交互状态 ──
const activeTab = (0, vue_1.ref)('request'); // 编辑器当前显示的标签页 (request/response)
const isSplitView = (0, vue_1.ref)(false); // 是否开启左右分屏视图
const reqHexMode = (0, vue_1.ref)(false); // 请求编辑器是否处于 Hex 模式
const resHexMode = (0, vue_1.ref)(false); // 响应编辑器是否处于 Hex 模式
const leftFlex = (0, vue_1.ref)('1 1 50%'); // 分屏时左侧宽度比例
const rightFlex = (0, vue_1.ref)('1 1 50%'); // 分屏时右侧宽度比例
const reqEditors = {};
const resEditors = {};
const reqTextareaEls = (0, vue_1.ref)({}); // 请求 Textarea DOM 引用映射
const resTextareaEls = (0, vue_1.ref)({}); // 响应 Textarea DOM 引用映射
const reqHexEls = (0, vue_1.ref)({}); // 请求 HexEditor 组件引用映射
const resHexEls = (0, vue_1.ref)({}); // 响应 HexEditor 组件引用映射
const editorsRef = (0, vue_1.ref)(null); // 编辑器主区域容器引用（用于分屏拖拽）
const searchInputRef = (0, vue_1.ref)(null); // 搜索栏输入框引用
// ── 编辑器光标/滚动状态缓存（Key: IdeTraffic） ──
const editorStateMap = {};
// ── 弹出菜单与搜索状态 ──
const editorCtx = (0, vue_1.reactive)({ show: false, x: 0, y: 0, type: 'request', isFormatted: false });
const searchBar = (0, vue_1.reactive)({ show: false, query: '', results: [], current: 0, markers: [] });
// 引用固定的两个 textarea
const singleReqTextarea = (0, vue_1.ref)(null);
const singleResTextarea = (0, vue_1.ref)(null);
// 固定的两个编辑器包装对象
let reqEditorApi = null;
let resEditorApi = null;
// 记录每个数据包的快照 (内容、光标、滚动条)
const historyStates = new Map();
// 记录正在发送中的请求：IdeTraffic → { startTime, pkt }
const pendingRequests = new Map();
// 新增：每个请求对应的超时定时器
const pendingTimers = new Map();
// ============================================================
// refs
// ============================================================
const reqRenderFrame = (0, vue_1.ref)(null); // 请求渲染 iframe
const resRenderFrame = (0, vue_1.ref)(null); // 响应渲染 iframe
// ============================================================
// 渲染模式状态
// ============================================================
const reqRenderMode = (0, vue_1.ref)(false);
const resRenderMode = (0, vue_1.ref)(false);
const requestText = (0, vue_1.ref)('');
const requestRenderHtml = (0, vue_1.ref)('');
const responseRenderHtml = (0, vue_1.ref)('');
/** 判断当前是否为 HTTPS 模式 */
const isHttpsActive = (0, vue_1.computed)(() => {
    return props.activePacket?.isHttps === true;
});
/**
 * 判断当前右键菜单所在的编辑器面板是否处于 Hex 模式【BUG-5 辅助计算属性】
 * 用于控制右键菜单中格式化菜单项的显示与隐藏
 */
const isCurrentPaneHexMode = (0, vue_1.computed)(() => {
    if (editorCtx.type === 'request')
        return reqHexMode.value;
    return resHexMode.value;
});
////////////////////////////////////////////////渲染
// 解码后构建渲染 HTML
async function updateRenderHtml() {
    const pkt = props.activePacket;
    if (!pkt) {
        requestRenderHtml.value = '';
        responseRenderHtml.value = '';
        return;
    }
    // 请求端
    if (pkt.requestText) {
        const reqText = await (0, tools_1.b64ToEditorText)(pkt.requestText, props.GConfig?.PageEncoding || 'UTF-8');
        requestRenderHtml.value = (0, htmlProcessor_1.buildReplayRenderHtml)(reqText, reqText, pkt.isHttps || false);
    }
    // 响应端
    if (pkt.responseText) {
        const resText = await (0, tools_1.b64ToEditorText)(pkt.responseText, props.GConfig?.PageEncoding || 'UTF-8');
        const reqText = await (0, tools_1.b64ToEditorText)(pkt.responseText, props.GConfig?.PageEncoding || 'UTF-8');
        responseRenderHtml.value = (0, htmlProcessor_1.buildReplayRenderHtml)(resText, reqText, pkt.isHttps || false);
    }
}
// ============================================================
// 注入 iframe 内部滚动条美化样式（亮白风格）
// ============================================================
function getScrollbarStyle() {
    return `
    <style>
      ::-webkit-scrollbar {
        width: 6px;
        height: 6px;
      }
      ::-webkit-scrollbar-track {
        background: #f1f1f1;
        border-radius: 3px;
      }
      ::-webkit-scrollbar-thumb {
        background: #c1c1c1;
        border-radius: 3px;
        transition: background 0.2s;
      }
      ::-webkit-scrollbar-thumb:hover {
        background: #a0a0a0;
      }
      ::-webkit-scrollbar-corner {
        background: #f1f1f1;
      }
      * {
        scrollbar-width: thin;
        scrollbar-color: #c1c1c1 #f1f1f1;
      }
    </style>
  `;
}
// ============================================================
// 从原始 HTTP 报文中提取 body
// 请求报文：空行之后为 body
// 响应报文：同上，如遇 Transfer-Encoding: chunked 则解析 chunked
// ============================================================
function extractBody(rawText, isResponse = false) {
    if (!rawText)
        return '';
    // 统一换行
    const normalized = rawText.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
    const sepIdx = normalized.indexOf('\n\n');
    if (sepIdx === -1)
        return normalized; // 无空行，整体作为内容
    const headers = normalized.slice(0, sepIdx).toLowerCase();
    let body = normalized.slice(sepIdx + 2);
    // 处理 chunked 编码（响应常见）
    if (isResponse && headers.includes('transfer-encoding: chunked')) {
        body = decodeChunked(body);
    }
    return body;
}
// ============================================================
// chunked 解码（简版，支持常规文本响应）
// ============================================================
function decodeChunked(text) {
    const lines = text.split('\n');
    const result = [];
    let i = 0;
    while (i < lines.length) {
        const sizeLine = lines[i].trim();
        if (!sizeLine) {
            i++;
            continue;
        }
        const size = parseInt(sizeLine, 16);
        if (isNaN(size) || size === 0)
            break;
        i++;
        const chunk = lines.slice(i, i + size).join('\n');
        result.push(chunk);
        i += size + 1;
    }
    return result.join('');
}
// ============================================================
// 将内容写入 iframe
// 对 HTML 直接注入，对非 HTML 包裹为纯文本页面展示
// ============================================================
function writeToFrame(frameEl, rawText, isResponse = false) {
    if (!frameEl)
        return;
    const body = extractBody(rawText, isResponse);
    const scrollStyle = getScrollbarStyle();
    const looksLikeHtml = /<(!DOCTYPE|html|head|body|div|span|p|table|script|style|meta)/i.test(body);
    let srcdoc;
    if (looksLikeHtml) {
        //资源路径替换
        srcdoc = (0, htmlProcessor_1.buildReplayRenderHtml)(rawText || '', props.activePacket?.requestText || '', // 请求体渲染，请求本身就是"报文"
        props.activePacket?.isHttps || false);
    }
    else {
        // 非 HTML（JSON/XML/纯文本）：包裹成带样式的 pre 页面
        const escaped = body
            .replace(/&/g, '&amp;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;');
        srcdoc = `<!DOCTYPE html><html><head><meta charset="utf-8">${scrollStyle}
      <style>
        body {
          margin: 0;
          padding: 10px 14px;
          font-family: 'Consolas','Menlo','Monaco',monospace;
          font-size: 12.5px;
          line-height: 1.6;
          color: #2c2c2c;
          background: #ffffff;
          word-break: break-all;
          white-space: pre-wrap;
        }
      </style>
      </head><body>${escaped}</body></html>`;
    }
    frameEl.srcdoc = srcdoc;
}
// ============================================================
// 单 Tab 模式：切换渲染
// ============================================================
async function toggleRender() {
    const isReq = activeTab.value === 'request';
    if (isReq) {
        // 关闭互斥的 Hex 模式
        if (reqHexMode.value)
            reqHexMode.value = false;
        reqRenderMode.value = !reqRenderMode.value;
        if (reqRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.requestText || '', props.GConfig?.PageEncoding || 'UTF-8');
            (0, vue_1.nextTick)(() => writeToFrame(reqRenderFrame.value, decoded, false));
        }
    }
    else {
        if (resHexMode.value)
            resHexMode.value = false;
        resRenderMode.value = !resRenderMode.value;
        if (resRenderMode.value) {
            //  先解码再写入 iframe
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.responseText || '', props.GConfig?.PageEncoding || 'UTF-8');
            (0, vue_1.nextTick)(() => writeToFrame(resRenderFrame.value, decoded, true));
        }
    }
}
// ============================================================
// 分屏模式：分别切换请求侧/响应侧渲染
// ============================================================
async function toggleBothRender(side) {
    if (side === 'request') {
        if (resHexMode.value)
            resHexMode.value = false;
        reqRenderMode.value = !reqRenderMode.value;
        if (reqRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.requestText || '', props.GConfig?.PageEncoding || 'UTF-8');
            (0, vue_1.nextTick)(() => writeToFrame(reqRenderFrame.value, decoded, false));
        }
    }
    else {
        if (resHexMode.value)
            resHexMode.value = false;
        resRenderMode.value = !resRenderMode.value;
        if (resRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.responseText || '', props.GConfig?.PageEncoding || 'UTF-8');
            (0, vue_1.nextTick)(() => writeToFrame(resRenderFrame.value, decoded, true));
        }
    }
}
// ============================================================
// 切换 Tab 时如果目标侧已开启渲染，刷新一次 iframe
// 建议在你现有的 setTab 函数内末尾调用此方法
// ============================================================
async function refreshRenderOnTabSwitch(tab) {
    (0, vue_1.nextTick)(async () => {
        if (tab === 'request' && reqRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.requestText || '', props.GConfig?.PageEncoding || 'UTF-8');
            writeToFrame(reqRenderFrame.value, decoded, false);
        }
        else if (tab === 'response' && resRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.responseText || '', props.GConfig?.PageEncoding || 'UTF-8');
            writeToFrame(resRenderFrame.value, decoded, true);
        }
    });
}
// ============================================================
// 切换分屏时，若渲染模式已开启，刷新两侧 iframe
// 建议在你现有的 toggleSplitView 函数末尾调用此方法
// ============================================================
async function refreshRenderOnSplitToggle() {
    (0, vue_1.nextTick)(async () => {
        if (reqRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.requestText || '', props.GConfig?.PageEncoding || 'UTF-8');
            writeToFrame(reqRenderFrame.value, decoded, false);
        }
        if (resRenderMode.value) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.responseText || '', props.GConfig?.PageEncoding || 'UTF-8');
            writeToFrame(resRenderFrame.value, decoded, true);
        }
    });
}
// ── 保存相关函数（代理到父组件） ──
/*左右分屏*/
function toggleSplitView() {
    isSplitView.value = !isSplitView.value;
    (0, vue_1.nextTick)(async () => {
        // 重置为各占一半
        const container = editorsRef.value;
        if (container) {
            const panes = container.querySelectorAll('.editor-pane');
            panes.forEach((p) => (p.style.flex = ''));
        }
        if (reqEditorApi) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.requestText || '', props.GConfig?.PageEncoding || 'UTF-8');
            writeToFrame(reqRenderFrame.value, decoded, false);
        }
        if (resEditorApi) {
            const decoded = await (0, tools_1.b64ToEditorText)(props.activePacket?.responseText || '', props.GConfig?.PageEncoding || 'UTF-8');
            (0, vue_1.nextTick)(() => writeToFrame(resRenderFrame.value, decoded, true));
        }
        setTimeout(() => {
            reqEditorApi?.getEditor()?.refresh();
            resEditorApi?.getEditor()?.refresh();
        }, 100);
    });
    refreshRenderOnSplitToggle();
}
/** 保存当前数据包（先同步编辑器内容再通知父组件保存） */
function saveCurrentPacket() {
    syncEditorToPacket(props.activePacketId);
    emit('save-current-packet');
}
// ── 编辑器初始化与同步 ──
/**
 * 初始化指定包的 CodeMirror 编辑器实例
 * BUG-3 修复关键点：
 *   - 无论是否首次创建，都必须强制调用 setValue 写入最新文本。
 *   - 原因：首次渲染时 textarea 处于 v-show=false 隐藏状态，
 *     CodeMirror 初始化时读不到内容，导致切换后编辑器显示空白。
 */
async function initEditorForPacket(IdeTraffic) {
    const pkt = props.activePacket;
    if (!pkt || pkt.IdeTraffic !== IdeTraffic)
        return;
    // 请求编辑器初始化
    const reqTa = reqTextareaEls.value[IdeTraffic];
    if (reqTa) {
        if (!reqEditors[IdeTraffic]) {
            // 传入当前的 textarea 引用
            const ed = (0, useHttpEditor_1.useHttpEditor)((0, vue_1.ref)(reqTa), { lineWrapping: true });
            await ed.createEditor();
            reqEditors[IdeTraffic] = ed;
        }
    }
    // 响应编辑器初始化
    const resTa = resTextareaEls.value[IdeTraffic];
    if (resTa) {
        if (!resEditors[IdeTraffic]) {
            const ed = (0, useHttpEditor_1.useHttpEditor)((0, vue_1.ref)(resTa), { lineWrapping: true, readonly: true });
            await ed.createEditor();
            resEditors[IdeTraffic] = ed;
        }
    }
}
// 用户选择文件后，读取为 Uint8Array 插入到光标位置
async function insertFileAtCursor() {
    const input = document.createElement('input');
    input.type = 'file';
    input.onchange = async (e) => {
        const file = e.target.files[0];
        if (!file)
            return;
        const buffer = await file.arrayBuffer();
        const insertBytes = new Uint8Array(buffer);
        insertBytesAtCursor(props.activePacket, insertBytes);
    };
    input.click();
}
// 1. 文本转字节（保留原始二进制，不做 UTF 编码）
function textToBytes(text) {
    const arr = new Uint8Array(text.length);
    for (let i = 0; i < text.length; i++) {
        arr[i] = text.charCodeAt(i) & 0xff; // 只取低8位，保留二进制
    }
    return arr;
}
// 2. 字节转文本（用于编辑器展示）
function bytesToText(bytes) {
    return Array.from(bytes).map((b) => String.fromCharCode(b)).join('');
}
// 3. 在指定光标位置插入字节数组
function insertBytesAtCursor(pkt, insertBytes) {
    const cm = reqEditorApi?.getEditor();
    if (!cm)
        return;
    // 获取当前光标在文本中的绝对索引
    const cursor = cm.getCursor();
    const cursorIndex = cm.indexFromPos(cursor);
    // 获取当前完整字节
    const currentText = cm.getValue();
    const currentBytes = textToBytes(currentText);
    // 在 cursorIndex 处插入新字节
    const newBytes = new Uint8Array(currentBytes.length + insertBytes.length);
    newBytes.set(currentBytes.slice(0, cursorIndex), 0);
    newBytes.set(insertBytes, cursorIndex);
    newBytes.set(currentBytes.slice(cursorIndex), cursorIndex + insertBytes.length);
    // 更新编辑器和数据包
    const newText = bytesToText(newBytes);
    pkt.rawBytes = newBytes;
    pkt.requestText = newText;
    reqEditorApi.setValue(newText);
    // 恢复光标到插入内容之后
    const newPos = cm.posFromIndex(cursorIndex + insertBytes.length);
    cm.setCursor(newPos);
}
/** 将编辑器当前内容同步回内存中的 packet 对象（保存前必须调用） */
function syncEditorToPacket(IdeTraffic) {
    // 关键：优先从映射表里取对应的编辑器，而不是只靠全局变量
    const ed = reqEditors[IdeTraffic] || reqEditorApi;
    const pkt = props.activePacket;
    if (!pkt || !ed)
        return;
    const currentText = ed.getValue();
    console.log("[Debug] 同步文本长度:", currentText?.length); // 检查这里是否为0
    pkt.requestText = currentText || '';
    // 补偿字节
    pkt.rawBytes = new TextEncoder().encode(pkt.requestText);
}
/**
 * 保存编辑器光标位置和滚动偏移到缓存【BUG-4修复】
 * @param {string} id - 数据包 IdeTraffic
 */
function saveEditorState(id) {
    const req = reqEditors[id]?.getEditor?.();
    const res = resEditors[id]?.getEditor?.();
    editorStateMap[id] = {
        req: req ? { cursor: req.getCursor(), scroll: req.getScrollInfo() } : null,
        res: res ? { cursor: res.getCursor(), scroll: res.getScrollInfo() } : null
    };
}
/**
 * 从缓存恢复编辑器光标位置和滚动偏移【BUG-4修复】
 * @param {string} id - 数据包 IdeTraffic
 */
function restoreEditorState(id) {
    const state = editorStateMap[id];
    if (!state)
        return;
    (0, vue_1.nextTick)(() => {
        const req = reqEditors[id]?.getEditor?.();
        if (req && state.req) {
            req.setCursor(state.req.cursor);
            req.scrollTo(state.req.scroll.left, state.req.scroll.top);
        }
        const res = resEditors[id]?.getEditor?.();
        if (res && state.res) {
            res.setCursor(state.res.cursor);
            res.scrollTo(state.res.scroll.left, state.res.scroll.top);
        }
    });
}
// ── 标签页跳转与 Hex 模式切换 ──
/** 切换 request/response 标签页，切换后强制刷入编辑器内容并刷新布局 */
function setTab(tab) {
    activeTab.value = tab;
    if (props.activePacket) {
        (0, vue_1.nextTick)(async () => {
            if (tab === 'request' && !reqHexMode.value) {
                await setReqEditor(props.activePacket.requestText || '');
                reqEditorApi?.getEditor()?.refresh();
            }
            else if (tab === 'response' && !resHexMode.value) {
                await setResEditor(props.activePacket.responseText || '');
                resEditorApi?.getEditor()?.refresh();
                setTimeout(() => resEditorApi?.getEditor()?.refresh(), 50);
            }
        });
    }
    refreshRenderOnTabSwitch(tab);
}
/**
 * 单 Tab 模式下切换 Hex 模式【BUG-1修复】
 * 修复原因：原来切换前未同步编辑器内容，导致 requestText 未更新
 */
function toggleHex() {
    // 关键：切换前先将编辑器最新内容保存到 packet 内存对象
    syncEditorToPacket(props.activePacketId);
    if (activeTab.value === 'request') {
        reqHexMode.value = !reqHexMode.value;
        syncHexOff('request');
    }
    else {
        resHexMode.value = !resHexMode.value;
        syncHexOff('response');
    }
    // 开启 Hex 时关闭同侧渲染
    if (activeTab.value === 'request')
        reqRenderMode.value = false;
    else
        resRenderMode.value = false;
}
/**
 * 分屏模式下同时切换两侧 Hex 模式【BUG-2修复】
 * @param {string} side - 触发方向：'request' 或 'response'
 */
function toggleBothHex(side) {
    syncEditorToPacket(props.activePacketId);
    const newState = side === 'request' ? !reqHexMode.value : !resHexMode.value;
    reqHexMode.value = newState;
    resHexMode.value = newState;
    if (!newState) {
        syncHexOff('request');
        syncHexOff('response');
    }
    if (side === 'request')
        reqRenderMode.value = false;
    else
        resRenderMode.value = false;
}
/** 退出 Hex 模式时，将 HexEditor 的内容同步回对应的 CodeMirror 编辑器 */
function syncHexOff(type) {
    if (type === 'request' && !reqHexMode.value && props.activePacket) {
        (0, vue_1.nextTick)(async () => {
            await setReqEditor(props.activePacket.requestText || '');
            reqEditorApi?.updateHeight?.();
        });
    }
    if (type === 'response' && !resHexMode.value && props.activePacket) {
        (0, vue_1.nextTick)(async () => {
            await setResEditor(props.activePacket.responseText || '');
            resEditorApi?.updateHeight?.();
        });
    }
}
/** HexEditor 请求内容变更回调，同步更新内存对象 */
function onReqHexChange(v) { if (props.activePacket)
    props.activePacket.requestText = v; }
/** HexEditor 响应内容变更回调，同步更新内存对象 */
function onResHexChange(v) { if (props.activePacket)
    props.activePacket.responseText = v; }
// ── 请求类型转换逻辑 ──
/**
 * 递归构建 XML 字符串，支持嵌套对象和数组
 * @param {Object} obj - 源数据对象
 * @param {string} rootName - XML 根标签名
 */
function buildXML(obj, rootName = 'root') {
    const xml = '<?xml version="1.0" encoding="UTF-8"?>\n';
    function serialize(data, tagName) {
        if (Array.isArray(data))
            return data.map((item) => serialize(item, tagName)).join('');
        if (typeof data === 'object' && data !== null) {
            let children = '';
            for (let key in data)
                children += serialize(data[key], key);
            return `<${tagName}>${children}</${tagName}>`;
        }
        const safe = String(data).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
        return `<${tagName}>${safe}</${tagName}>`;
    }
    let content = '';
    for (let key in obj)
        content += serialize(obj[key], key);
    return xml + `<${rootName}>\n  ${content}\n</${rootName}>`;
}
/**
 * 智能 Body 解析器：自动识别 XML / JSON / Multipart / URLEncoded 格式并转为 JS 对象
 * 用于请求类型切换时跨格式解析原始 Body 内容
 */
function _smartParseBody(body) {
    const t = body.trim();
    if (!t)
        return {};
    // 1. XML 嗅探（含嵌套 JSON 二次解析）
    if (t.startsWith('<?xml') || t.startsWith('<root')) {
        try {
            const parser = new DOMParser();
            const xmlDoc = parser.parseFromString(t, 'text/xml');
            function xmlToObj(node) {
                if (node.nodeType === 3)
                    return node.nodeValue;
                let obj = {};
                if (node.hasChildNodes()) {
                    for (let i = 0; i < node.childNodes.length; i++) {
                        const child = node.childNodes[i];
                        if (child.nodeType === 3 && child.nodeValue.trim() === '')
                            continue;
                        const res = xmlToObj(child);
                        if (obj[child.nodeName]) {
                            if (!Array.isArray(obj[child.nodeName]))
                                obj[child.nodeName] = [obj[child.nodeName]];
                            obj[child.nodeName].push(res);
                        }
                        else {
                            obj[child.nodeName] = res;
                        }
                    }
                }
                return Object.keys(obj).length === 1 && obj['#text'] !== undefined ? obj['#text'] : obj;
            }
            const root = xmlDoc.getElementsByTagName('root')[0] || xmlDoc.documentElement;
            const result = xmlToObj(root);
            for (let k in result) {
                if (typeof result[k] === 'string' && (result[k].startsWith('{') || result[k].startsWith('['))) {
                    try {
                        result[k] = JSON.parse(result[k]);
                    }
                    catch (e) { }
                }
            }
            return result;
        }
        catch (e) {
            console.error('XML Parse Error', e);
        }
    }
    // 2. JSON 嗅探
    if ((t.startsWith('{') && t.endsWith('}')) || (t.startsWith('[') && t.endsWith(']'))) {
        try {
            return JSON.parse(t);
        }
        catch (e) { }
    }
    // 3. Multipart 解析
    if (t.includes('------WebKitFormBoundary')) {
        const obj = {};
        const firstLine = t.split('\n')[0].trim();
        const boundary = firstLine.startsWith('--') ? firstLine.substring(2) : firstLine;
        if (boundary) {
            t.split('--' + boundary).forEach((part) => {
                const nameMatch = part.match(/name="([^"]+)"/i);
                if (nameMatch) {
                    const name = nameMatch[1];
                    const contentParts = part.split(/\r?\n\r?\n/);
                    if (contentParts.length > 1) {
                        let val = contentParts.slice(1).join('\r\n').trim().replace(/--$/, '').trim();
                        if ((val.startsWith('{') && val.endsWith('}')) || (val.startsWith('[') && val.endsWith(']'))) {
                            try {
                                obj[name] = JSON.parse(val);
                            }
                            catch (e) {
                                obj[name] = val;
                            }
                        }
                        else {
                            obj[name] = val;
                        }
                    }
                }
            });
            if (Object.keys(obj).length > 0)
                return obj;
        }
    }
    // 4. URL 编码表单嗅探（最后兜底）
    if (t.includes('=') && !t.startsWith('<')) {
        const obj = {};
        new URLSearchParams(t).forEach((v, k) => {
            if ((v.startsWith('{') && v.endsWith('}')) || (v.startsWith('[') && v.endsWith(']'))) {
                try {
                    obj[k] = JSON.parse(v);
                }
                catch (e) {
                    obj[k] = v;
                }
            }
            else {
                obj[k] = v;
            }
        });
        return obj;
    }
    // 无法识别格式，原样返回
    return { raw: t };
}
/**
 * 请求类型切换核心转换函数
 * 当用户选择不同的 requestType 时调用，将 Body 转为目标格式，并更新 Content-Type / Content-Length
 */
async function onTypeChange() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    const editorId = props.activePacketId;
    if (reqEditors[editorId])
        pkt.requestText = reqEditors[editorId].getValue();
    const text = pkt.requestText || '';
    let { header, body, sep } = splitRequest(text);
    // Raw 模式不做格式转换，直接返回
    if (pkt.requestType === 'raw') {
        const res = header + sep + body;
        pkt.requestText = res;
        await (0, vue_1.nextTick)();
        reqEditors[editorId]?.setValue(res);
        return;
    }
    const data = _smartParseBody(body);
    const isFallback = Object.keys(data).length === 1 && data.raw !== undefined;
    let newBody = '';
    let newCT = '';
    switch (pkt.requestType) {
        case 'json':
            newCT = 'application/json';
            newBody = isFallback ? data.raw : JSON.stringify(data, null, 2);
            break;
        case 'form':
            newCT = 'application/x-www-form-urlencoded';
            if (isFallback) {
                newBody = data.raw;
            }
            else {
                newBody = Object.entries(data).map(([k, v]) => {
                    const val = (typeof v === 'object' && v !== null) ? JSON.stringify(v) : v;
                    return `${encodeURIComponent(k)}=${encodeURIComponent(val)}`;
                }).join('&');
            }
            break;
        case 'xml':
            newCT = 'application/xml';
            newBody = isFallback ? data.raw : buildXML(data);
            break;
        case 'multipart': {
            const boundary = '----WebKitFormBoundary' + Math.random().toString(36).slice(2, 12);
            newCT = `multipart/form-data; boundary=${boundary}`;
            const parts = isFallback ? [['data', data.raw]] : Object.entries(data);
            newBody = parts.map(([k, v]) => {
                const val = (typeof v === 'object' && v !== null) ? JSON.stringify(v) : v;
                return `--${boundary}\r\nContent-Disposition: form-data; name="${k}"\r\n\r\n${val}`;
            }).join('\r\n') + `\r\n--${boundary}--`;
            break;
        }
    }
    // 更新 Content-Type Header
    header = updateHeader(header, newCT);
    // 更新 Content-Length（按 UTF-8 字节数计算）
    const len = new TextEncoder().encode(newBody).length;
    if (header.match(/Content-Length:\s*\d+/i)) {
        header = header.replace(/Content-Length:\s*\d+/i, `Content-Length: ${len}`);
    }
    else {
        header = header.trim() + `\r\nContent-Length: ${len}\r\n`;
    }
    const finalResult = header + sep + newBody;
    pkt.requestText = finalResult;
    await (0, vue_1.nextTick)();
    //刷新请求页面内容
    const ed = reqEditors[editorId];
    if (ed) {
        ed.setValue(finalResult);
        setTimeout(() => ed.refresh?.(), 50);
    }
    if (!reqHexMode.value)
        reqEditorApi?.setValue(props.activePacket.requestText || '');
    (0, vue_1.nextTick)(() => {
        reqEditorApi?.getEditor()?.refresh();
    });
    //刷新响应内容页面
    if (!resHexMode.value)
        resEditorApi?.setValue(props.activePacket.responseText || '');
    (0, vue_1.nextTick)(() => {
        resEditorApi?.getEditor()?.refresh();
        // 双重保险：部分情况下单次 refresh 不够
        setTimeout(() => {
            resEditorApi?.getEditor()?.refresh();
        }, 50);
    });
}
/** 替换或追加 Header 中的 Content-Type 行 */
function updateHeader(header, contentType) {
    let lines = header.split(/\r?\n/);
    lines = lines.filter((l) => !l.toLowerCase().startsWith('content-type'));
    lines.push(`Content-Type: ${contentType}`);
    return lines.join('\r\n');
}
/** 将 HTTP 原始文本按双空行分割为 header 和 body 两部分 */
function splitRequest(text) {
    const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : null);
    if (!sep)
        return { header: '', body: text, sep: '\r\n\r\n' };
    const idx = text.indexOf(sep);
    return { header: text.slice(0, idx), body: text.slice(idx + sep.length), sep };
}
/**
 * 切换 HTTPS / HTTP 协议【BUG-6修复】
 * 状态由此函数统一翻转管理
 */
function toggleHttps() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    pkt.isHttps = !pkt.isHttps;
    // 1. 处理 targetHost
    let host = pkt.targetHost || '';
    const match = host.match(/^([^:]+)(?::(\d+))?$/);
    if (match) {
        const hostname = match[1];
        const port = match[2];
        if (!port || port === '80' || port === '443') {
            pkt.targetHost = `${hostname}:${pkt.isHttps ? 443 : 80}`;
        }
    }
    // 2. 处理 requestText 中的绝对 URL
    let text = pkt.requestText || '';
    text = text.replace(/^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(https?):\/\//i, (_, method) => `${method} ${pkt.isHttps ? 'https' : 'http'}://`);
    pkt.requestText = text;
    // 同步到编辑器
    (0, vue_1.nextTick)(() => {
        reqEditors[pkt.IdeTraffic]?.setValue(text);
    });
    saveCurrentPacket();
}
// ── 编辑器右键菜单 ──
/**
 * 显示编辑器右键菜单
 * BUG-8 修复：打开时检测当前 Body 是否为已格式化的 JSON
 */
function showEditorCtxMenu(e, type) {
    emit('close-all-menus');
    const ed = type === 'request' ? reqEditorApi : resEditorApi;
    let isFormatted = false;
    if (ed) {
        const { body } = splitRequest(ed.getValue() || '');
        try {
            JSON.parse(body.trim());
            isFormatted = body.trim().includes('\n');
        }
        catch { }
    }
    Object.assign(editorCtx, { show: true, x: e.clientX, y: e.clientY, type, isFormatted });
}
/**
 * 格式化或还原 JSON Body【BUG-8修复】
 */
function formatBodyJSON() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    const isReq = editorCtx.type === 'request';
    const ed = isReq ? reqEditorApi : resEditorApi; // ← 改这里
    if (!ed) {
        console.warn('[Replay] 编辑器实例未找到');
        return;
    }
    const text = ed.getValue() || '';
    if (!text.trim())
        return;
    const sepStr = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : null);
    if (!sepStr) {
        // 无分隔符：尝试对整体进行格式化/压缩
        try {
            const parsed = JSON.parse(text);
            const result = editorCtx.isFormatted ? JSON.stringify(parsed) : JSON.stringify(parsed, null, 2);
            ed.setValue(result);
            if (isReq)
                pkt.requestText = result;
            else
                pkt.responseText = result;
            editorCtx.isFormatted = !editorCtx.isFormatted;
        }
        catch {
            console.warn('[Replay] 不是有效 JSON');
        }
        return;
    }
    // 有分隔符：只处理 Body 部分
    const firstSep = text.indexOf(sepStr);
    const header = text.slice(0, firstSep);
    const body = text.slice(firstSep + sepStr.length).trim();
    if (!body) {
        console.warn('[Replay] Body 为空，无需格式化');
        return;
    }
    try {
        const parsed = JSON.parse(body);
        const formatted = editorCtx.isFormatted ? JSON.stringify(parsed) : JSON.stringify(parsed, null, 2);
        const newText = header + sepStr + formatted;
        ed.setValue(newText);
        if (isReq)
            pkt.requestText = newText;
        else
            pkt.responseText = newText;
        editorCtx.isFormatted = !editorCtx.isFormatted;
    }
    catch (e) {
        console.warn('[Replay] Body 不是有效 JSON:', e.message);
    }
}
/**
 * 格式化 XML Body【BUG-7新增】
 */
function formatBodyXML() {
    const pkt = props.activePacket;
    if (!pkt)
        return;
    const isReq = editorCtx.type === 'request';
    const ed = isReq ? reqEditorApi : resEditorApi; // ← 改这里
    if (!ed)
        return;
    const text = ed.getValue() || '';
    if (!text.trim())
        return;
    const sepStr = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : null);
    const firstSep = sepStr ? text.indexOf(sepStr) : -1;
    const header = firstSep >= 0 ? text.slice(0, firstSep) : '';
    const body = firstSep >= 0 ? text.slice(firstSep + (sepStr?.length || 0)).trim() : text.trim();
    if (!body)
        return;
    try {
        const parser = new DOMParser();
        const xmlDoc = parser.parseFromString(body, 'text/xml');
        if (xmlDoc.querySelector('parseerror')) {
            console.warn('[Replay] 无效 XML');
            return;
        }
        // 递归按缩进层级序列化 DOM 节点
        function serializeNode(node, indent) {
            const pad = '  '.repeat(indent);
            if (node.nodeType === Node.TEXT_NODE) {
                const t = node.textContent.trim();
                return t ? pad + t : '';
            }
            if (node.nodeType !== Node.ELEMENT_NODE)
                return '';
            const tag = node.tagName;
            const attrs = Array.from(node.attributes).map((a) => ` ${a.name}="${a.value}"`).join('');
            const children = Array.from(node.childNodes).map((c) => serializeNode(c, indent + 1)).filter(Boolean);
            if (children.length === 0)
                return `${pad}<${tag}${attrs}/>`;
            if (children.length === 1 && !children[0].includes('\n'))
                return `${pad}<${tag}${attrs}>${children[0].trim()}</${tag}>`;
            return `${pad}<${tag}${attrs}>\n${children.join('\n')}\n${pad}</${tag}>`;
        }
        const formatted = `<?xml version="1.0" encoding="UTF-8"?>\n` + serializeNode(xmlDoc.documentElement, 0);
        const newText = firstSep >= 0 ? header + sepStr + formatted : formatted;
        ed.setValue(newText);
        if (isReq)
            pkt.requestText = newText;
        else
            pkt.responseText = newText;
    }
    catch (e) {
        console.warn('[Replay] XML 格式化失败:', e.message);
    }
}
// ── Ctrl+F 内容搜索 ──
/** 关闭搜索栏并清除所有高亮标记 */
function closeSearch() {
    searchBar.show = false;
    searchBar.query = '';
    searchBar.results = [];
    searchBar.current = 0;
    clearSearchMarkers();
}
/** 清除 CodeMirror 中所有搜索高亮 TextMarker */
function clearSearchMarkers() {
    searchBar.markers.forEach((m) => { try {
        m.clear();
    }
    catch { } });
    searchBar.markers = [];
}
/** 获取当前激活的 CodeMirror 编辑器实例 */
function getActiveEditor() {
    return activeTab.value === 'request' ? reqEditors[props.activePacketId] : resEditors[props.activePacketId];
}
/** 在编辑器中执行文本搜索，高亮所有匹配项 */
function doSearch() {
    clearSearchMarkers();
    const q = searchBar.query;
    if (!q) {
        searchBar.results = [];
        return;
    }
    const ed = getActiveEditor();
    const cm = ed?.getEditor?.();
    if (!cm)
        return;
    const text = cm.getValue();
    const lq = q.toLowerCase();
    const lt = text.toLowerCase();
    const results = [];
    let pos = 0;
    while (true) {
        const f = lt.indexOf(lq, pos);
        if (f === -1)
            break;
        results.push(f);
        pos = f + 1;
    }
    searchBar.results = results;
    searchBar.current = 0;
    results.forEach((si, i) => {
        const from = cm.posFromIndex(si);
        const to = cm.posFromIndex(si + q.length);
        searchBar.markers.push(cm.markText(from, to, { className: i === 0 ? 'search-match-current' : 'search-match' }));
    });
    if (results.length) {
        const from = cm.posFromIndex(results[0]);
        const to = cm.posFromIndex(results[0] + q.length);
        cm.setSelection(from, to);
        cm.scrollIntoView({ from, to }, 100);
    }
}
/** 跳转到下一个搜索结果（循环） */
function searchNext() {
    if (!searchBar.results.length)
        return;
    searchBar.current = (searchBar.current + 1) % searchBar.results.length;
    jumpTo(searchBar.current);
}
/** 跳转到上一个搜索结果（循环） */
function searchPrev() {
    if (!searchBar.results.length)
        return;
    searchBar.current = (searchBar.current - 1 + searchBar.results.length) % searchBar.results.length;
    jumpTo(searchBar.current);
}
/** 跳转到指定索引的搜索结果，更新高亮并滚动到视图中 */
function jumpTo(idx) {
    const ed = getActiveEditor();
    const cm = ed?.getEditor?.();
    if (!cm)
        return;
    clearSearchMarkers();
    const q = searchBar.query;
    searchBar.results.forEach((si, i) => {
        const from = cm.posFromIndex(si);
        const to = cm.posFromIndex(si + q.length);
        searchBar.markers.push(cm.markText(from, to, { className: i === idx ? 'search-match-current' : 'search-match' }));
    });
    if (searchBar.results[idx] !== undefined) {
        const si = searchBar.results[idx];
        const from = cm.posFromIndex(si);
        const to = cm.posFromIndex(si + q.length);
        cm.setSelection(from, to);
        cm.scrollIntoView({ from, to }, 100);
    }
    const p = cm.posFromIndex(searchBar.results[idx]);
    cm.scrollIntoView(p, 80);
    cm.setCursor(p);
}
/** 打开搜索栏 */
function openSearch() {
    searchBar.show = true;
    (0, vue_1.nextTick)(() => {
        searchInputRef.value?.focus();
    });
}
// ── 发送请求 ──
/**
 * 清理指定请求的 pending 状态
 * 超时、节点下线、手动取消时调用
 */
function _clearPendingRequest(ideTraffic, reason = '请求超时') {
    // 清除定时器
    const timer = pendingTimers.get(ideTraffic);
    if (timer) {
        clearTimeout(timer);
        pendingTimers.delete(ideTraffic);
    }
    // 取出 pending 包
    const pending = pendingRequests.get(ideTraffic);
    if (!pending)
        return;
    pendingRequests.delete(ideTraffic);
    const { pkt } = pending;
    pkt.lastStatus = 'Error';
    pkt.responseText = reason;
    pkt.lastResponseSize = reason.length;
    pkt.lastSentAt = new Date().toLocaleString();
    pkt.status = 'error';
    pkt.sending = false;
    // 如果是当前正在看的包，刷新编辑器
    if (props.activePacketId === ideTraffic) {
        _refreshResponseEditor(reason, 0);
    }
    emit('save-all');
}
// 统一的编辑器填值函数
async function setReqEditor(b64) {
    const text = await (0, tools_1.b64ToEditorText)(b64, props.GConfig?.PageEncoding);
    reqEditorApi?.setValue(text);
}
async function setResEditor(b64) {
    const text = await (0, tools_1.b64ToEditorText)(b64, props.GConfig?.PageEncoding);
    resEditorApi?.setValue(text);
}
/** vue3里面调用主进程http请求 */
/** 通过 EventBus 将请求转发到后端处理，并更新响应状态 */
/** vue3里面调用主进程http请求 */
async function sendRequest() {
    const pkt = props.activePacket;
    if (!pkt || pkt.sending)
        return;
    // 1. 强制从编辑器获取最新文本（不依赖内存中的 pkt.requestText）
    const currentText = reqEditorApi?.getValue() || "";
    if (!currentText) {
        console.error("编辑器内容为空");
        return;
    }
    // 2. 解析头部，用于编码转换
    const sepIdx = currentText.indexOf('\r\n\r\n') !== -1
        ? currentText.indexOf('\r\n\r\n')
        : currentText.indexOf('\n\n');
    const headerText = sepIdx !== -1 ? currentText.slice(0, sepIdx) : currentText;
    // 3. 可读文本 → 原始字节（用 AutoToEncode 转回目标编码）
    let finalBytes;
    try {
        const encoding = props.GConfig?.PageEncoding || 'UTF-8';
        if (!encoding || encoding === 'Auto' || encoding === 'UTF-8') {
            finalBytes = new TextEncoder().encode(currentText);
        }
        else {
            finalBytes = await (0, tools_1.AutoToEncode)(currentText, encoding, headerText);
            if (!(finalBytes instanceof Uint8Array)) {
                finalBytes = new Uint8Array(finalBytes);
            }
        }
    }
    catch (e) {
        console.warn('AutoToEncode 失败，回退 UTF-8:', e);
        finalBytes = new TextEncoder().encode(currentText);
    }
    if (!finalBytes || finalBytes.length === 0) {
        finalBytes = new TextEncoder().encode(currentText);
    }
    // 4. 同步回 pkt（字节 → base64 存储）
    let binary = '';
    for (let i = 0; i < finalBytes.length; i++)
        binary += String.fromCharCode(finalBytes[i]);
    pkt.requestText = btoa(binary); // 存回 base64，保持和其他地方一致
    // 5. 生成发送用的 base64
    const rawBase64 = (0, httpUtils_1.uint8ArrayToBase64)(finalBytes);
    const req = (0, httpUtils_1.parseRawHttpPacket)(rawBase64, pkt.isHttps);
    console.log("【发送前终检】", {
        textLen: currentText.length,
        bytesLen: finalBytes.length,
        b64Len: rawBase64.length
    });
    if (!rawBase64) {
        console.error("Base64 生成失败");
        return;
    }
    pkt.responseText = "";
    // 发送之前先更新一遍 UI 编辑器
    // 情况A：收到的包就是用户当前正在看的包
    // → 直接刷新响应编辑器，用户能立即看到结果
    _refreshResponseEditor(pkt.responseText, 0);
    //  设置状态为发送中
    pkt.sending = true;
    pkt.status = 'sending';
    const startTime = Date.now();
    // ── 远程节点模式 ──
    if (props.GConfig.selectedNode) {
        pendingRequests.set(pkt.IdeTraffic, { pkt, startTime });
        const timer = setTimeout(() => {
            _clearPendingRequest(pkt.IdeTraffic, '请求超时');
        }, props.GConfig.timeoutMs || 30000);
        pendingTimers.set(pkt.IdeTraffic, timer);
        const TcpSend = {
            CommandA: 'httpReplay',
            Data: {
                ID: pkt.IdeTraffic,
                Name: pkt.name,
                IdeTraffic: pkt.IdeTraffic,
                PacketType: pkt.packetType,
                ProxyUrl: props.GConfig.proxyUrl || '',
                IsHttps: pkt.isHttps,
                RequestBytes: rawBase64,
                Status: '',
                ResponseByte: null,
            }
        };
        await window.api?.TcpSend('relayData', 'httpReplay', props.GConfig.selectedNode, '', JSON.stringify(TcpSend));
        return; // 远程模式不需要走下方的本地逻辑
    }
    // ── 本地 Electron 请求模式 ──
    try {
        console.log("pkt.rawBytes:", pkt.rawBytes);
        console.log("rawBase64:", rawBase64);
        console.log("主机名:", pkt.targetHost, " req.host", req.host);
        const result = await window.api.httpRequest({
            rawBase64: rawBase64,
            targetHost: req.host,
            isHttps: pkt.isHttps,
            proxyUrl: props.GConfig.proxyUrl || '',
            timeoutMs: 30000,
            ignoreCertErrors: true,
        });
        if (result.success) {
            // 1. 获取原始字节流 (这是 DetectEncoding 的输入)
            // 根据你提供的 JSON，字段名是 bodyBase64
            const b64Body = result.bodyBase64 || result.BodyBase64 || '';
            const rawBytes = (0, httpUtils_1.base64ToUint8Array)(b64Body);
            let finalBodyText = '';
            console.log("请求返回结果数据result.Headers:", result.rawHeaders);
            if (rawBytes && rawBytes.length > 0) {
                try {
                    // --- 触发你的核心逻辑 A: 自动编码识别 ---
                    let encoding = props.GConfig.PageEncoding;
                    if (!encoding || encoding === 'Auto') {
                        // 确保 DetectEncoding 接收的是 Uint8Array
                        encoding = (0, tools_1.DetectEncoding)(result.rawHeaders, rawBytes);
                        // encoding = await DetectEncoding(result.rawHeaders,req.headersText,rawBytes).catch(() => 'UTF-8');
                        console.log(`[编码调试] 自动识别结果: ${encoding}`);
                    }
                    // --- 触发你的核心逻辑 B: 自动编码转换 ---
                    // 只有 text/json/html 等才转换，图片等二进制跳过
                    const contentType = (result.headersMap?.['content-type'] || '').toLowerCase();
                    const isText = !/image|zip|audio|video|octet-stream/.test(contentType) || contentType.includes('text');
                    if (isText) {
                        finalBodyText = await (0, tools_1.AutoToDecode)({ rawBytes, encoding, header: result.rawHeaders });
                    }
                    else {
                        // 二进制里的原始字符
                        finalBodyText = await (0, tools_1.AutoToDecode)({ rawBytes, encoding: 'latin1', header: result.rawHeaders });
                    }
                }
                catch (decodeErr) {
                    console.error('[编码调试] AutoToDecode 出错:', decodeErr);
                    // 出错时保底方案：直接用后端传来的 bodyText (如果有)
                    finalBodyText = result.bodyText || '[Decode Error]';
                }
            }
            // 2. 拼接完整的 HTTP 报文显示在编辑器
            const statusLine = result.statusLine || result.StatusLine || 'HTTP/1.1 200 OK';
            const rawHeaders = result.rawHeaders || result.RawHeaders || '';
            pkt.responseText = `${statusLine}\r\n${rawHeaders}\r\n\r\n${finalBodyText}`;
            // 3. 更新包状态
            pkt.lastStatus = result.status || (result.statusCode ? String(result.statusCode) : '200 OK');
            pkt.status = 'success';
            pkt.lastResponseSize = pkt.responseText.length;
            pkt.lastSentAt = new Date().toLocaleString();
        }
        else {
            console.warn('本地模式Http请求结果 Error:', result.error);
            pkt.lastStatus = 'Error';
            pkt.responseText = result.error || '请求失败';
            pkt.status = 'error';
        }
    }
    catch (err) {
        console.error("sendRequest 异常:", err);
        pkt.lastStatus = 'Error';
        pkt.responseText = err.message || '请求未知异常';
        pkt.status = 'error';
    }
    finally {
        // 关键：无论成功还是报错，都要恢复按钮状态
        pkt.sending = false;
        pkt.lastElapsed = Date.now() - startTime;
        emit('save-all');
    }
    console.warn('本地模式更新响应编辑器');
    // 更新 UI 编辑器
    resEditorApi?.setValue(pkt.responseText);
    (0, vue_1.nextTick)(() => {
        resEditorApi?.getEditor()?.refresh();
    });
}
//收到go语言回复Tcp数据
async function ReplayTcpOnReceive(commStr1, commStr2, commStr3, commStr4, source, msg) {
    // ================= 错误响应 =================
    if (msg.CommandA === 'httpReplay-err') {
        const ideTraffic = msg.Data?.IdeTraffic;
        const pending = pendingRequests.get(ideTraffic);
        if (!pending)
            return;
        pendingRequests.delete(ideTraffic);
        clearTimeout(pendingTimers.get(ideTraffic));
        pendingTimers.delete(ideTraffic);
        const { pkt } = pending;
        const respBytes = (0, httpUtils_1.base64ToUint8Array)(msg.Data?.ResponseBody || '');
        const headerBytes = (0, httpUtils_1.base64ToUint8Array)(msg.Data?.RequestHeaders || '');
        //  错误时也统一 byte
        const fullPacket = (0, tools_1.concatBytes)(headerBytes, (0, tools_1.strToUint8)('\r\n'), respBytes);
        pkt.responseBytes = fullPacket;
        pkt.lastStatus = msg.Data?.Status || 'Error';
        pkt.lastResponseSize = fullPacket.length;
        pkt.lastSentAt = new Date().toLocaleString();
        pkt.status = 'error';
        pkt.sending = false;
        if (props.activePacketId === ideTraffic) {
            _refreshResponseEditor(fullPacket, 0); // ⚠️ 现在传 byte
        }
        emit('save-all');
        return;
    }
    // ================= 成功响应 =================
    if (msg.CommandA === 'httpReplay-suss') {
        const ideTraffic = msg.Data?.IdeTraffic;
        const pending = pendingRequests.get(ideTraffic);
        if (!pending)
            return;
        pendingRequests.delete(ideTraffic);
        const timer = pendingTimers.get(ideTraffic);
        if (timer) {
            clearTimeout(timer);
            pendingTimers.delete(ideTraffic);
        }
        const { pkt, startTime } = pending;
        // 1. 拿到各段字节
        const respBytes = (0, httpUtils_1.base64ToUint8Array)(msg.Data?.ResponseBody || '');
        const statusLine = msg.Data?.StatusLine || 'HTTP/1.1 200 OK';
        const rawHeaders = msg.Data?.ResponseRawHeaders || '';
        // 2. 拼完整报文字节
        const statusBytes = new TextEncoder().encode(statusLine);
        const headerBytes = new TextEncoder().encode(rawHeaders);
        //const sepBytes     = new TextEncoder().encode('\r\n')
        const fullBytes = new Uint8Array(statusBytes.length + headerBytes.length + respBytes.length);
        let off = 0;
        fullBytes.set(statusBytes, off);
        off += statusBytes.length;
        fullBytes.set(headerBytes, off);
        off += headerBytes.length;
        //fullBytes.set(sepBytes,     off); off += sepBytes.length
        fullBytes.set(respBytes, off);
        // 3. 完整报文字节存为 base64（内存统一格式）
        let binary = '';
        for (let i = 0; i < fullBytes.length; i++)
            binary += String.fromCharCode(fullBytes[i]);
        pkt.responseText = btoa(binary);
        pkt.lastStatus = msg.Data?.Status || '200 OK';
        pkt.lastResponseSize = fullBytes.length;
        pkt.lastElapsed = Date.now() - startTime;
        pkt.lastSentAt = new Date().toLocaleString();
        pkt.status = 'success';
        pkt.sending = false;
        // 4. 如果当前正在看这个包，解码后刷新编辑器
        if (props.activePacketId === ideTraffic) {
            // 直接传字节数组，_refreshResponseEditor 里走 AutoToDecode
            await _refreshResponseEditor(fullBytes, 0);
        }
        emit('save-all');
    }
}
async function ReplayTcpOnReceiveA(commStr1, commStr2, commStr3, commStr4, source, msg) {
    // ── 错误响应 ──
    if (msg.CommandA === 'httpReplay-err') {
        const ideTraffic = msg.Data?.IdeTraffic;
        const pending = pendingRequests.get(ideTraffic);
        if (!pending)
            return;
        //清除超时定时器
        pendingRequests.delete(ideTraffic);
        clearTimeout(pendingTimers.get(ideTraffic));
        pendingTimers.delete(ideTraffic);
        // 直接操作那个包的引用，精确更新，不影响其他包
        const { pkt } = pending;
        const respBytes = (0, httpUtils_1.base64ToUint8Array)(msg.Data?.ResponseBody || '');
        const headerBytes = (0, httpUtils_1.base64ToUint8Array)(msg.Data?.RequestHeaders || '');
        const fullBytes = new Uint8Array(headerBytes.length + respBytes.length);
        fullBytes.set(headerBytes, 0);
        fullBytes.set(respBytes, headerBytes.length);
        pkt.lastStatus = msg.Data?.Status || 'Error';
        pkt.lastSentAt = new Date().toLocaleString();
        pkt.status = 'error';
        pkt.sending = false;
        let binary = '';
        for (let i = 0; i < fullBytes.length; i++)
            binary += String.fromCharCode(fullBytes[i]);
        pkt.responseText = btoa(binary); // 存 base64
        if (props.activePacketId === ideTraffic) {
            await _refreshResponseEditor(fullBytes, 0); // 传字节
        }
        emit('save-all');
        return;
    }
    // ── 成功响应 ──
    if (msg.CommandA === 'httpReplay-suss') {
        const ideTraffic = msg.Data?.IdeTraffic;
        const pending = pendingRequests.get(ideTraffic);
        if (!pending)
            return;
        pendingRequests.delete(ideTraffic);
        //清除超时定时器
        const timer = pendingTimers.get(ideTraffic);
        if (timer) {
            clearTimeout(timer);
            pendingTimers.delete(ideTraffic);
        }
        // pkt 是发送时保存的那个包的引用（不是当前活跃包）
        // startTime 是发送时记录的时间戳，用来算耗时
        const { pkt, startTime } = pending;
        console.log(`[远程节点调试] msg.Data>>:`, msg.Data);
        // ── 解码响应字节 ──
        // go 返回的字段名是 ResponseByte
        let responseText = '';
        const respBase64 = msg.Data?.ResponseBody || '';
        const RequestHeaders = msg.Data?.RequestHeaders || '';
        console.log('[<RequestHeaders>]>>:', RequestHeaders);
        if (respBase64) {
            try {
                // 1. base64 → Uint8Array
                const rawBytes = (0, httpUtils_1.base64ToUint8Array)(respBase64);
                // 2. 判断是否二进制
                const headers = msg.Data?.HeadersMap || {};
                const contentType = (headers['content-type'] || headers['Content-Type'] || '').toLowerCase();
                // 放宽文本判定，或者由 DetectEncoding 结果决定
                // 只要不是明显的二进制流，就尝试解码
                const isBinary = /image|zip|gzip|rar|audio|video|octet-stream/.test(contentType);
                const isText = !isBinary || contentType.includes('text') || contentType.includes('json') || contentType.includes('javascript');
                let encoding = props.GConfig.PageEncoding;
                if (!encoding || encoding === 'Auto') {
                    // 编码自动识别
                    encoding = await (0, tools_1.DetectEncoding)(RequestHeaders, rawBytes).catch(() => 'UTF-8');
                    console.log(`[远程节点调试] 自动识别编码: ${encoding}`);
                }
                let bodyText = '';
                if (isText && rawBytes.length > 0) {
                    // 编码自动转换 AutoToDecode
                    bodyText = await await (0, tools_1.AutoToDecode)({ rawBytes, encoding, header: RequestHeaders });
                }
                else if (rawBytes.length > 0) {
                    bodyText = '[Binary Data]';
                }
                // 拼接报文时处理空值
                const statusLine = msg.Data?.StatusLine || msg.Data?.statusLine || 'HTTP/1.1 200 OK';
                responseText = `${statusLine}${RequestHeaders}\r\n${bodyText}`;
            }
            catch (e) {
                console.error('[Replay] 远程响应解码失败:', e);
                responseText = '[Decode Error]';
            }
        }
        else {
            // 兜底：直接用文本字段
            const ResponseHeaderBase64 = msg.Data?.ResponseHeaderByte || '';
            responseText = (0, httpUtils_1.base64ToUint8Array)(ResponseHeaderBase64);
        }
        // ── 更新对应包的数据（精确更新，不影响其他包）──
        pkt.responseText = responseText;
        pkt.lastStatus = parseStatusFromResponse(responseText) || msg.Data?.Status || '200 OK'; // ── 解析状态码（从响应文本第一行提取）──
        pkt.lastResponseSize = responseText.length;
        pkt.lastElapsed = Date.now() - startTime;
        pkt.lastSentAt = new Date().toLocaleString();
        pkt.status = 'success';
        pkt.sending = false;
        // ── 判断是否需要刷新编辑器 ──
        if (props.activePacketId === ideTraffic) {
            // 情况A：收到的包就是用户当前正在看的包
            // → 直接刷新响应编辑器，用户能立即看到结果
            _refreshResponseEditor(responseText, 0);
        }
        // 情况B：用户已切换到其他包
        // → 静默更新 pkt 内存数据即可
        // → 当用户切回这个包时，watch(activePacketId) 会自动把 responseText 填入编辑器
        emit('save-all');
    }
}
/**
 * 从原始 HTTP 响应文本中解析状态行
 * 例如 "HTTP/1.1 200 OK\r\n..." → "200 OK"
 */
function parseStatusFromResponse(responseText) {
    if (!responseText)
        return 'Error';
    const firstLine = responseText.split(/\r?\n/)[0] || '';
    const match = firstLine.match(/HTTP\/[\d.]+\s+(\d+[^\r\n]*)/);
    return match ? match[1].trim() : firstLine.trim() || 'Unknown';
}
/**
 * 刷新响应编辑器内容并确保渲染正确
 * 抽成独立函数避免重复代码
 */
async function _refreshResponseEditor(responseData, source) {
    if (activeTab.value !== 'response' && !isSplitView.value) {
        activeTab.value = 'response';
    }
    if (source === 1) {
        resEditorApi?.setValue('');
        return;
    }
    let displayText = '';
    if (responseData instanceof Uint8Array && responseData.length > 0) {
        // 找头部分隔符，提取 headerText 用于编码识别
        let sepIdx = -1, sepLen = 4;
        for (let i = 0; i < responseData.length - 3; i++) {
            if (responseData[i] === 0x0d && responseData[i + 1] === 0x0a &&
                responseData[i + 2] === 0x0d && responseData[i + 3] === 0x0a) {
                sepIdx = i;
                sepLen = 4;
                break;
            }
        }
        if (sepIdx === -1) {
            for (let i = 0; i < responseData.length - 1; i++) {
                if (responseData[i] === 0x0a && responseData[i + 1] === 0x0a) {
                    sepIdx = i;
                    sepLen = 2;
                    break;
                }
            }
        }
        if (sepIdx === -1) {
            // 没有分隔符，整体解码
            displayText = await (0, tools_1.AutoToDecode)({
                rawBytes: responseData,
                encoding: props.GConfig?.PageEncoding || '',
                header: ''
            });
        }
        else {
            const headerBytes = responseData.slice(0, sepIdx);
            const headerText = new TextDecoder('latin1').decode(headerBytes);
            const separator = sepLen === 4 ? '\r\n\r\n' : '\n\n';
            const bodyBytes = responseData.slice(sepIdx + sepLen);
            let bodyText = '';
            if (bodyBytes.length > 0) {
                bodyText = await (0, tools_1.AutoToDecode)({
                    rawBytes: bodyBytes,
                    encoding: props.GConfig?.PageEncoding || '',
                    header: headerText
                });
                bodyText = bodyText.replace(/\uFFFD/g, '.');
            }
            displayText = headerText + separator + bodyText;
        }
    }
    else if (typeof responseData === 'string' && responseData) {
        // 兼容：字符串走 b64ToEditorText
        displayText = await (0, tools_1.b64ToEditorText)(responseData, props.GConfig?.PageEncoding || '');
    }
    await (0, vue_1.nextTick)();
    resEditorApi?.setValue(displayText);
    //  如果渲染模式已开启，同步刷新 iframe
    if (resRenderMode.value) {
        writeToFrame(resRenderFrame.value, displayText, true);
    }
    await (0, vue_1.nextTick)();
    resEditorApi?.getEditor()?.refresh();
    setTimeout(() => resEditorApi?.getEditor()?.refresh(), 50);
}
/** 处理来自后端的异步响应回调（EventBus 推送模式） */
function handleResponse(data) {
    const pkt = props.groups.flatMap(g => g.packets).find(p => p.IdeTraffic === data.IdeTraffic);
    if (!pkt)
        return;
    pkt.responseText = data.responseText || '';
    pkt.lastStatus = data.statusCode || null;
    pkt.lastElapsed = data.elapsed || null;
    pkt.lastResponseSize = data.responseText?.length || 0;
    pkt.sending = false;
    if (props.activePacketId === pkt.IdeTraffic)
        resEditors[pkt.IdeTraffic]?.setValue(pkt.responseText);
    emit('save-all');
}
// ── 拖拽逻辑 ──
/**
 * 编辑器内左右分屏宽度拖拽
 * 基于容器宽度计算，不受外部布局影响
 */
function startSplitDrag(e) {
    const container = editorsRef.value;
    if (!container)
        return;
    const panes = container.querySelectorAll('.editor-pane');
    if (panes.length < 2)
        return;
    const leftPane = panes[0];
    const rightPane = panes[1];
    let lastX = e.clientX;
    const onMove = (ev) => {
        const delta = ev.clientX - lastX;
        lastX = ev.clientX;
        const totalWidth = container.getBoundingClientRect().width - 5; // 减去分割条宽度
        const currentLeft = leftPane.getBoundingClientRect().width;
        const newLeft = Math.max(150, Math.min(totalWidth - 150, currentLeft + delta));
        leftPane.style.flex = `0 0 ${newLeft}px`;
        rightPane.style.flex = `0 0 ${totalWidth - newLeft}px`;
        // 拖拽时刷新编辑器布局
        reqEditorApi?.getEditor()?.refresh();
        resEditorApi?.getEditor()?.refresh();
    };
    const onUp = () => {
        document.removeEventListener('mousemove', onMove);
        document.removeEventListener('mouseup', onUp);
        document.body.style.cursor = '';
        document.body.style.userSelect = '';
        // 松手后再刷新一次确保渲染正确
        (0, vue_1.nextTick)(() => {
            reqEditorApi?.getEditor()?.refresh();
            resEditorApi?.getEditor()?.refresh();
        });
    };
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';
    document.addEventListener('mousemove', onMove);
    document.addEventListener('mouseup', onUp);
}
// ── 工具函数 ──
/** 根据 HTTP 状态码数值返回对应 CSS 样式类名 */
function statusClass(s) {
    if (!s)
        return '';
    const code = parseInt(s);
    if (code >= 200 && code < 300)
        return 'status-success';
    if (code >= 400)
        return 'status-error';
    return 'status-warn';
}
//初始化时默认选中第一个节点
// 只需要保留这个极简的 watch 来处理“默认选中”的交互逻辑
(0, vue_1.watch)(() => props.GConfig?.ScanNodeArr, (newList) => {
    // 只有当有数据 且 当前没选节点时，才做自动选中
    if (newList?.length > 0 && !props.GConfig.selectedNode) {
        props.GConfig.selectedNode = newList[0].NodeUUID;
    }
}, { immediate: true } // 无需 deep，因为我们只关心数组引用的整体变化或长度
);
// ── 监听活动包 ID 变化，延迟刷新编辑器布局 ──
// 监听当前激活包的变化
// 2. 监听 activePacketId 的变化
// 4. 核心：监听 activePacketId 切换
(0, vue_1.watch)(() => props.activePacketId, async (newId, oldId) => {
    // 如果编辑器还没创建好，直接返回，交给 onMounted 最后的初始化逻辑
    if (oldId)
        saveEditorState(oldId); // 切换前保存旧包状态
    updateRenderHtml();
    if (newId) {
        await (0, vue_1.nextTick)();
        if (!reqEditorApi) {
            // 如果还没初始化，则初始化
            reqEditorApi = (0, useHttpEditor_1.useHttpEditor)(singleReqTextarea, { theme: 'default' }); //深色主题把 default修改为monokai即可
            resEditorApi = (0, useHttpEditor_1.useHttpEditor)(singleResTextarea, { theme: 'default', readonly: true });
            await Promise.all([reqEditorApi.createEditor(), resEditorApi.createEditor()]);
        }
        // 写入新数据
        await setReqEditor(props.activePacket.requestText || '');
        await setResEditor(props.activePacket.responseText || '');
        restoreEditorState(newId);
    }
    if (!newId || !reqEditorApi || !reqEditorApi.getEditor())
        return;
    const rCm = reqEditorApi.getEditor();
    const sCm = resEditorApi.getEditor();
    // 1. 保存旧包状态 (Map)
    if (oldId) {
        historyStates.set(oldId, {
            reqCursor: rCm.getCursor(),
            reqScroll: rCm.getScrollInfo(),
            resCursor: sCm.getCursor(),
            resScroll: sCm.getScrollInfo()
        });
    }
    // 2. 注入新内容
    const newPkt = props.activePacket;
    if (newPkt) {
        // 停止撤销历史干扰
        await setReqEditor(newPkt.requestText || '');
        await setResEditor(newPkt.responseText || '');
        // 3. 恢复位置
        await (0, vue_1.nextTick)(); // 确保 DOM 更新
        rCm.refresh();
        sCm.refresh();
        const state = historyStates.get(newId);
        if (state) {
            rCm.setCursor(state.reqCursor);
            rCm.scrollTo(state.reqScroll.left, state.reqScroll.top);
            sCm.setCursor(state.resCursor);
            sCm.scrollTo(state.resScroll.left, state.resScroll.top);
        }
        else {
            rCm.setCursor({ line: 0, ch: 0 });
            rCm.scrollTo(0, 0);
        }
    }
}, { immediate: true });
// 标志位：setValue 时跳过 onBytesChange，避免死循环
let _suppressBytesChange = false;
/**
 * 拦截粘贴事件，直接操作底层字节数组
 * @param {CodeMirror} cm     编辑器实例
 * @param {ClipboardEvent} event
 * @param {string} paneType  'request' | 'response'
 */
function handlePaste(cm, event, paneType) {
    if (paneType !== 'request')
        return;
    const pkt = props.activePacket;
    if (!pkt)
        return;
    event.preventDefault();
    const pasteText = event.clipboardData?.getData('text') || '';
    if (!pasteText)
        return;
    // 粘贴内容用 UTF-8 编码为字节
    const pasteBytes = new TextEncoder().encode(pasteText);
    // 获取选区字符索引
    const fromCharIdx = cm.indexFromPos(cm.getCursor('from'));
    const toCharIdx = cm.indexFromPos(cm.getCursor('to'));
    // 确保 rawBytes 存在
    if (!pkt.rawBytes || pkt.rawBytes.length === 0) {
        pkt.rawBytes = new TextEncoder().encode(cm.getValue());
    }
    // 字符索引 → 字节偏移
    const fromByteOffset = (0, tools_1.charIndexToByteOffset)(pkt.rawBytes, fromCharIdx);
    const toByteOffset = (0, tools_1.charIndexToByteOffset)(pkt.rawBytes, toCharIdx);
    // 直接操作字节数组
    const newBytes = fromByteOffset === toByteOffset
        ? (0, useHttpEditor_1.insertBytesAt)(pkt.rawBytes, fromByteOffset, pasteBytes)
        : (0, useHttpEditor_1.replaceBytesRange)(pkt.rawBytes, fromByteOffset, toByteOffset, pasteBytes);
    // 更新 rawBytes 和 requestText
    pkt.rawBytes = newBytes;
    pkt.requestText = new TextDecoder('utf-8', { fatal: false }).decode(newBytes);
    // 渲染到编辑器，跳过 onBytesChange 避免重复处理
    const newCursorCharIdx = (0, tools_1.byteOffsetToCharIndex)(newBytes, fromByteOffset + pasteBytes.length);
    _suppressBytesChange = true;
    reqEditorApi.setValue(pkt.requestText);
    //setReqEditor(pkt.requestText);
    _suppressBytesChange = false;
    (0, vue_1.nextTick)(() => {
        const newPos = cm.posFromIndex(newCursorCharIdx);
        cm.setCursor(newPos);
        cm.focus();
    });
}
// 初始化：只在挂载时运行一次
(0, vue_1.onMounted)(async () => {
    // 1. 检查 DOM 是否存在，且 API 是否尚未初始化
    if (singleReqTextarea.value && !reqEditorApi) {
        // 2. 创建 Hook 实例（把所有配置项合并在这里）
        reqEditorApi = (0, useHttpEditor_1.useHttpEditor)(singleReqTextarea, {
            theme: 'default',
            lineWrapping: true
        }); //深色主题把 default 修改为monokai即可
        resEditorApi = (0, useHttpEditor_1.useHttpEditor)(singleResTextarea, {
            theme: 'default',
            lineWrapping: true,
            readonly: true
        }); //深色主题把 default 修改为monokai即可
        await Promise.all([
            reqEditorApi.createEditor(),
            resEditorApi.createEditor()
        ]);
        // 新增：注册字节变化回调
        // 无论用户键盘输入、粘贴、删除、撤销，都会触发这里
        reqEditorApi.onBytesChange((newBytes, newText) => {
            if (_suppressBytesChange)
                return; // setValue 时跳过
            const pkt = props.activePacket;
            if (!pkt)
                return;
            pkt.rawBytes = newBytes; // UTF-8 字节，中文不会截断
            pkt.requestText = newText;
        });
        // 拦截请求编辑器的粘贴事件
        reqEditorApi.getEditor()?.on('paste', (cm, event) => {
            handlePaste(cm, event, 'request');
        });
        // 4.  关键：如果已经有活动数据包，立即填入数据
        if (props.activePacket) {
            await setReqEditor(props.activePacket.requestText || '');
            await setResEditor(props.activePacket.responseText || '');
            // 这里的 refresh 很重要，解决分屏或初始化时的白屏
            (0, vue_1.nextTick)(() => {
                reqEditorApi.getEditor()?.refresh();
                resEditorApi.getEditor()?.refresh();
            });
        }
        reqEditorApi.getEditor()?.on('beforeChange', (cm, changeObj) => {
            if (_suppressBytesChange)
                return;
            if (changeObj.origin === 'paste')
                return; // paste 单独处理
            if (changeObj.origin === 'setValue')
                return;
            const pkt = props.activePacket;
            if (!pkt)
                return;
            // 如果此时 rawBytes 为空，先从当前编辑器文本初始化它
            if (!pkt.rawBytes) {
                pkt.rawBytes = new TextEncoder().encode(cm.getValue());
            }
            // 计算变更范围的字符索引
            const fromCharIdx = cm.indexFromPos(changeObj.from);
            const toCharIdx = cm.indexFromPos(changeObj.to);
            // 字符索引 → 字节偏移
            const fromByteOffset = (0, tools_1.charIndexToByteOffset)(pkt.rawBytes, fromCharIdx);
            const toByteOffset = (0, tools_1.charIndexToByteOffset)(pkt.rawBytes, toCharIdx);
            // 插入内容（可能是多行，join 后转 UTF-8 字节）
            const insertText = changeObj.text.join('\n');
            const insertBytes = new TextEncoder().encode(insertText);
            // 直接操作字节
            const newBytes = (0, useHttpEditor_1.replaceBytesRange)(pkt.rawBytes, fromByteOffset, toByteOffset, insertBytes);
            pkt.rawBytes = newBytes;
            pkt.requestText = new TextDecoder('utf-8', { fatal: false }).decode(newBytes);
            // 不阻止 CodeMirror 的默认行为（让编辑器自己渲染字符），
            // rawBytes 已经同步好了
        });
        // 5. 额外的延迟刷新，确保 CSS 布局完全计算完成
        setTimeout(() => {
            reqEditorApi.getEditor()?.refresh();
            resEditorApi.getEditor()?.refresh();
        }, 200);
    }
});
/**
 * 节点下线时调用，清理该节点所有 pending 请求
 * 父组件在检测到扫描节点断开连接时调用此方法
 * @param {string} nodeId  下线的节点 UUID，为空则清理所有
 */
function onNodeOffline(nodeId) {
    const ideTrafficList = [...pendingRequests.keys()];
    for (const ideTraffic of ideTrafficList) {
        _clearPendingRequest(ideTraffic, `节点已断开连接${nodeId ? `（${nodeId}）` : ''}，请求已取消`);
    }
}
// ── 生命周期：组件卸载前销毁所有编辑器实例 ──
(0, vue_1.onBeforeUnmount)(() => {
    pendingTimers.forEach(timer => clearTimeout(timer));
    pendingTimers.clear();
    pendingRequests.forEach(({ pkt }) => {
        pkt.sending = false;
        pkt.status = 'error';
    });
    pendingRequests.clear();
    Object.values(reqEditors).forEach(ed => ed?.destroyEditor?.());
    Object.values(resEditors).forEach(ed => ed?.destroyEditor?.());
    /*  (Object.values(resEditors) as any[]).forEach(ed => ed?.destroyEditor?.())*/
    reqEditorApi?.destroyEditor?.();
    resEditorApi?.destroyEditor?.();
    reqHexEls.value = {};
    resHexEls.value = {};
});
// ── 暴露给父组件调用的方法 ──
const __VLS_exposed = {
    handleResponse,
    syncEditorToPacket,
    openSearch,
    reqHexMode,
    resHexMode,
    editorCtx,
    ReplayTcpOnReceive,
    onNodeOffline,
    _refreshResponseEditor,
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
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.editorCtx.show = false;
            // @ts-ignore
            [editorCtx,];
        } },
    ...{ class: "replay-http-root" },
});
/** @type {__VLS_StyleScopedClasses['replay-http-root']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "replay-toolbar" },
});
/** @type {__VLS_StyleScopedClasses['replay-toolbar']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "select-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.props.GConfig.selectedNode),
    ...{ class: "custom-select" },
});
/** @type {__VLS_StyleScopedClasses['custom-select']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "",
});
for (const [engine] of __VLS_vFor(((__VLS_ctx.props.GConfig.ScanNodeArr ?? [])))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        key: (engine?.NodeUUID),
        value: (engine?.NodeUUID),
    });
    (engine.NodeName);
    (engine.NodeIP);
    // @ts-ignore
    [props, props,];
}
if (!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "toolbar-type-group" },
    });
    /** @type {__VLS_StyleScopedClasses['toolbar-type-group']} */ ;
    for (const [t] of __VLS_vFor((__VLS_ctx.requestTypes))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            key: (t.value),
            ...{ class: "type-radio" },
            ...{ class: ({ 'type-radio-active': __VLS_ctx.activePacket.requestType === t.value }) },
            title: (t.desc),
        });
        /** @type {__VLS_StyleScopedClasses['type-radio']} */ ;
        /** @type {__VLS_StyleScopedClasses['type-radio-active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            ...{ onChange: (__VLS_ctx.onTypeChange) },
            type: "radio",
            value: (t.value),
        });
        (__VLS_ctx.activePacket.requestType);
        (t.label);
        // @ts-ignore
        [activePacket, activePacket, activePacket, activePacket, requestTypes, onTypeChange,];
    }
}
if (!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ onClick: (__VLS_ctx.toggleHttps) },
        ...{ class: "https-toggle" },
        ...{ class: ({ 'https-on': __VLS_ctx.isHttpsActive }) },
    });
    /** @type {__VLS_StyleScopedClasses['https-toggle']} */ ;
    /** @type {__VLS_StyleScopedClasses['https-on']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "3",
        y: "11",
        width: "18",
        height: "11",
        rx: "2",
        ry: "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M7 11V7a5 5 0 0 1 10 0v4",
    });
    (__VLS_ctx.isHttpsActive ? 'HTTPS' : 'HTTP');
}
if (!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "toolbar-target" },
    });
    /** @type {__VLS_StyleScopedClasses['toolbar-target']} */ ;
}
if (!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.sendRequest) },
        ...{ class: "btn-send" },
        ...{ class: ({ 'btn-sending': __VLS_ctx.activePacket.sending }) },
        disabled: (__VLS_ctx.activePacket.sending),
    });
    /** @type {__VLS_StyleScopedClasses['btn-send']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-sending']} */ ;
    if (!__VLS_ctx.activePacket.sending) {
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
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "sending-dot" },
        });
        /** @type {__VLS_StyleScopedClasses['sending-dot']} */ ;
    }
    (__VLS_ctx.activePacket.sending ? '发送中...' : '发送');
}
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.saveCurrentPacket) },
    ...{ class: "btn-icon-sm" },
    title: "保存数据包",
});
/** @type {__VLS_StyleScopedClasses['btn-icon-sm']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "17 21 17 13 7 13 7 21",
});
if (!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
        ...{ class: "replay-subnav" },
    });
    /** @type {__VLS_StyleScopedClasses['replay-subnav']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "subnav-tabs" },
    });
    /** @type {__VLS_StyleScopedClasses['subnav-tabs']} */ ;
    if (!__VLS_ctx.isSplitView) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http'))
                        return;
                    if (!(!__VLS_ctx.isSplitView))
                        return;
                    __VLS_ctx.setTab('request');
                    // @ts-ignore
                    [activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, activePacket, toggleHttps, isHttpsActive, isHttpsActive, sendRequest, saveCurrentPacket, isSplitView, setTab,];
                } },
            ...{ class: "subnav-tab" },
            ...{ class: ({ active: __VLS_ctx.activeTab === 'request' }) },
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http'))
                        return;
                    if (!(!__VLS_ctx.isSplitView))
                        return;
                    __VLS_ctx.setTab('response');
                    // @ts-ignore
                    [setTab, activeTab,];
                } },
            ...{ class: "subnav-tab" },
            ...{ class: ({ active: __VLS_ctx.activeTab === 'response' }) },
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "16 16 12 20 8 16",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "4",
            x2: "12",
            y2: "20",
        });
        if (__VLS_ctx.activePacket.lastStatus) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "status-badge" },
                ...{ class: (__VLS_ctx.statusClass(__VLS_ctx.activePacket.lastStatus)) },
            });
            /** @type {__VLS_StyleScopedClasses['status-badge']} */ ;
            (__VLS_ctx.activePacket.lastStatus);
        }
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.toggleHex) },
            ...{ class: "subnav-tab subnav-hex-btn" },
            ...{ class: ({ active: __VLS_ctx.activeTab === 'request' ? __VLS_ctx.reqHexMode : __VLS_ctx.resHexMode }) },
            title: "切换 Hex 模式",
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['subnav-hex-btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.toggleRender) },
            ...{ class: "subnav-tab subnav-render-btn" },
            ...{ class: ({ active: __VLS_ctx.activeTab === 'request' ? __VLS_ctx.reqRenderMode : __VLS_ctx.resRenderMode }) },
            title: "渲染预览",
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['subnav-render-btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
            cx: "12",
            cy: "12",
            r: "10",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "2",
            y1: "12",
            x2: "22",
            y2: "12",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z",
        });
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "subnav-split-label" },
        });
        /** @type {__VLS_StyleScopedClasses['subnav-split-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http'))
                        return;
                    if (!!(!__VLS_ctx.isSplitView))
                        return;
                    __VLS_ctx.toggleBothHex('request');
                    // @ts-ignore
                    [activePacket, activePacket, activePacket, activeTab, activeTab, activeTab, statusClass, toggleHex, reqHexMode, resHexMode, toggleRender, reqRenderMode, resRenderMode, toggleBothHex,];
                } },
            ...{ class: "subnav-tab subnav-hex-btn" },
            ...{ class: ({ active: __VLS_ctx.reqHexMode }) },
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['subnav-hex-btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http'))
                        return;
                    if (!!(!__VLS_ctx.isSplitView))
                        return;
                    __VLS_ctx.toggleBothRender('request');
                    // @ts-ignore
                    [reqHexMode, toggleBothRender,];
                } },
            ...{ class: "subnav-tab subnav-render-btn" },
            ...{ class: ({ active: __VLS_ctx.reqRenderMode }) },
            title: "渲染请求体",
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['subnav-render-btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ style: {} },
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "subnav-split-label" },
        });
        /** @type {__VLS_StyleScopedClasses['subnav-split-label']} */ ;
        if (__VLS_ctx.activePacket.lastStatus) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "status-badge" },
                ...{ class: (__VLS_ctx.statusClass(__VLS_ctx.activePacket.lastStatus)) },
            });
            /** @type {__VLS_StyleScopedClasses['status-badge']} */ ;
            (__VLS_ctx.activePacket.lastStatus);
        }
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http'))
                        return;
                    if (!!(!__VLS_ctx.isSplitView))
                        return;
                    __VLS_ctx.toggleBothHex('response');
                    // @ts-ignore
                    [activePacket, activePacket, activePacket, statusClass, reqRenderMode, toggleBothHex,];
                } },
            ...{ class: "subnav-tab subnav-hex-btn" },
            ...{ class: ({ active: __VLS_ctx.resHexMode }) },
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['subnav-hex-btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(!__VLS_ctx.activePacket || __VLS_ctx.activePacket.packetType === 'http'))
                        return;
                    if (!!(!__VLS_ctx.isSplitView))
                        return;
                    __VLS_ctx.toggleBothRender('response');
                    // @ts-ignore
                    [resHexMode, toggleBothRender,];
                } },
            ...{ class: "subnav-tab subnav-render-btn" },
            ...{ class: ({ active: __VLS_ctx.resRenderMode }) },
            title: "渲染响应体",
        });
        /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
        /** @type {__VLS_StyleScopedClasses['subnav-render-btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.toggleSplitView) },
        ...{ class: "subnav-tab" },
        ...{ class: ({ active: __VLS_ctx.isSplitView }) },
        title: "左右分屏",
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['subnav-tab']} */ ;
    /** @type {__VLS_StyleScopedClasses['active']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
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
}
if (__VLS_ctx.searchBar.show) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ onMousedown: () => { } },
        ...{ class: "editor-search-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['editor-search-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "13",
        height: "13",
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
        ...{ onInput: (__VLS_ctx.doSearch) },
        ...{ onKeyup: (__VLS_ctx.searchNext) },
        ...{ onKeyup: (__VLS_ctx.closeSearch) },
        ...{ onClick: () => { } },
        ...{ onMousedown: () => { } },
        ref: "searchInputRef",
        ...{ class: "search-bar-input" },
        placeholder: "搜索...",
    });
    (__VLS_ctx.searchBar.query);
    /** @type {__VLS_StyleScopedClasses['search-bar-input']} */ ;
    if (__VLS_ctx.searchBar.query) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "search-bar-count" },
        });
        /** @type {__VLS_StyleScopedClasses['search-bar-count']} */ ;
        (__VLS_ctx.searchBar.results.length ? __VLS_ctx.searchBar.current + 1 : 0);
        (__VLS_ctx.searchBar.results.length);
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.searchPrev) },
        ...{ class: "search-bar-btn" },
        title: "上一个",
    });
    /** @type {__VLS_StyleScopedClasses['search-bar-btn']} */ ;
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.searchNext) },
        ...{ class: "search-bar-btn" },
        title: "下一个",
    });
    /** @type {__VLS_StyleScopedClasses['search-bar-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "11",
        height: "11",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2.5",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "6 9 12 15 18 9",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.closeSearch) },
        ...{ class: "search-bar-btn search-bar-close" },
    });
    /** @type {__VLS_StyleScopedClasses['search-bar-btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['search-bar-close']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "11",
        height: "11",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2.5",
    });
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "replay-editors" },
    ...{ class: (__VLS_ctx.isSplitView ? 'editors-split' : 'editors-single') },
    ref: "editorsRef",
});
/** @type {__VLS_StyleScopedClasses['replay-editors']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onContextmenu: (...[$event]) => {
            __VLS_ctx.showEditorCtxMenu($event, 'request');
            // @ts-ignore
            [isSplitView, isSplitView, resRenderMode, toggleSplitView, searchBar, searchBar, searchBar, searchBar, searchBar, searchBar, doSearch, searchNext, searchNext, closeSearch, closeSearch, searchPrev, showEditorCtxMenu,];
        } },
    ...{ class: "editor-pane" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.isSplitView || __VLS_ctx.activeTab === 'request') }, null, null);
/** @type {__VLS_StyleScopedClasses['editor-pane']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-inner" },
});
/** @type {__VLS_StyleScopedClasses['editor-inner']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "singleReqTextarea",
});
if (__VLS_ctx.reqHexMode) {
    const __VLS_0 = HexEditor_vue_1.default;
    // @ts-ignore
    const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
        ...{ 'onChange': {} },
        rawText: (__VLS_ctx.activePacket?.requestText || ''),
        ...{ style: {} },
    }));
    const __VLS_2 = __VLS_1({
        ...{ 'onChange': {} },
        rawText: (__VLS_ctx.activePacket?.requestText || ''),
        ...{ style: {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_1));
    let __VLS_5;
    const __VLS_6 = ({ change: {} },
        { onChange: (__VLS_ctx.onReqHexChange) });
    var __VLS_3;
    var __VLS_4;
}
if (__VLS_ctx.reqRenderMode) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "render-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['render-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.iframe, __VLS_intrinsics.iframe)({
        ref: "reqRenderFrame",
        ...{ class: "render-iframe" },
        srcdoc: (__VLS_ctx.requestRenderHtml),
        sandbox: "allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation",
        title: "请求体渲染预览",
    });
    /** @type {__VLS_StyleScopedClasses['render-iframe']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.startSplitDrag) },
    ...{ class: "split-bar-v" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.isSplitView) }, null, null);
/** @type {__VLS_StyleScopedClasses['split-bar-v']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onContextmenu: (...[$event]) => {
            __VLS_ctx.showEditorCtxMenu($event, 'response');
            // @ts-ignore
            [activePacket, isSplitView, isSplitView, activeTab, reqHexMode, reqRenderMode, showEditorCtxMenu, onReqHexChange, requestRenderHtml, startSplitDrag,];
        } },
    ...{ class: "editor-pane" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.isSplitView || __VLS_ctx.activeTab === 'response') }, null, null);
/** @type {__VLS_StyleScopedClasses['editor-pane']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-inner" },
});
/** @type {__VLS_StyleScopedClasses['editor-inner']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "singleResTextarea",
});
if (__VLS_ctx.resHexMode) {
    const __VLS_7 = HexEditor_vue_1.default;
    // @ts-ignore
    const __VLS_8 = __VLS_asFunctionalComponent1(__VLS_7, new __VLS_7({
        ...{ 'onChange': {} },
        rawText: (__VLS_ctx.activePacket?.responseText || ''),
        ...{ style: {} },
    }));
    const __VLS_9 = __VLS_8({
        ...{ 'onChange': {} },
        rawText: (__VLS_ctx.activePacket?.responseText || ''),
        ...{ style: {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_8));
    let __VLS_12;
    const __VLS_13 = ({ change: {} },
        { onChange: (__VLS_ctx.onResHexChange) });
    var __VLS_10;
    var __VLS_11;
}
if (__VLS_ctx.resRenderMode) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "render-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['render-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.iframe, __VLS_intrinsics.iframe)({
        ref: "resRenderFrame",
        ...{ class: "render-iframe" },
        srcdoc: (__VLS_ctx.responseRenderHtml),
        sandbox: "allow-scripts allow-same-origin allow-forms allow-popups",
        title: "响应体渲染预览",
    });
    /** @type {__VLS_StyleScopedClasses['render-iframe']} */ ;
}
if (__VLS_ctx.editorCtx.show) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "ctx-menu" },
        ...{ style: ({ top: __VLS_ctx.editorCtx.y + 'px', left: __VLS_ctx.editorCtx.x + 'px' }) },
    });
    /** @type {__VLS_StyleScopedClasses['ctx-menu']} */ ;
    if (!__VLS_ctx.isCurrentPaneHexMode) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.editorCtx.show))
                        return;
                    if (!(!__VLS_ctx.isCurrentPaneHexMode))
                        return;
                    __VLS_ctx.formatBodyJSON();
                    __VLS_ctx.editorCtx.show = false;
                    // @ts-ignore
                    [editorCtx, editorCtx, editorCtx, editorCtx, activePacket, isSplitView, activeTab, resHexMode, resRenderMode, onResHexChange, responseRenderHtml, isCurrentPaneHexMode, formatBodyJSON,];
                } },
            ...{ class: "ctx-item" },
        });
        /** @type {__VLS_StyleScopedClasses['ctx-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
            x: "8",
            y: "2",
            width: "8",
            height: "4",
            rx: "1",
        });
        (__VLS_ctx.editorCtx.isFormatted ? '还原 JSON' : '格式化 JSON');
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.editorCtx.show))
                        return;
                    if (!(!__VLS_ctx.isCurrentPaneHexMode))
                        return;
                    __VLS_ctx.formatBodyXML();
                    __VLS_ctx.editorCtx.show = false;
                    // @ts-ignore
                    [editorCtx, editorCtx, formatBodyXML,];
                } },
            ...{ class: "ctx-item" },
        });
        /** @type {__VLS_StyleScopedClasses['ctx-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "16 18 22 12 16 6",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "8 6 2 12 8 18",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "ctx-sep" },
        });
        /** @type {__VLS_StyleScopedClasses['ctx-sep']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.editorCtx.show))
                        return;
                    if (!(!__VLS_ctx.isCurrentPaneHexMode))
                        return;
                    __VLS_ctx.insertFileAtCursor();
                    __VLS_ctx.editorCtx.show = false;
                    // @ts-ignore
                    [editorCtx, insertFileAtCursor,];
                } },
            ...{ class: "ctx-item" },
        });
        /** @type {__VLS_StyleScopedClasses['ctx-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "17 8 12 3 7 8",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "3",
            x2: "12",
            y2: "15",
        });
    }
}
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    setup: () => __VLS_exposed,
    emits: {},
    props: {
        /** 当前活动的数据包对象 */
        activePacket: { type: Object, default: null },
        /** 当前活动的数据包 ID (IdeTraffic) */
        activePacketId: { type: String, default: null },
        /** 当前活动分组对象 */
        activeGroup: { type: Object, default: null },
        /** 所有分组数据（用于 flatMap 查找包） */
        groups: { type: Array, default: () => [] },
        /** 全局必要配置信息 */
        GConfig: { type: Object, default: () => ({}) },
    },
});
exports.default = {};
//# sourceMappingURL=ReplayHTTP.vue.js.map