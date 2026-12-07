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
const eventBus_1 = __importDefault(require("@/components/js/utils/eventBus"));
const tcpBus_1 = __importDefault(require("@/components/js/utils/tcpBus")); //tcp事件总线
const alert_1 = require("@/components/js/utils/alert"); //全局弹窗
// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp = null;
const ScanLogActiveTab = (0, vue_1.ref)('importantLog');
const importantLogText1 = (0, vue_1.ref)('');
const importantLogText2 = (0, vue_1.ref)('');
// 行号 DOM 引用
const lineNumbers1 = (0, vue_1.ref)(null);
const lineNumbers2 = (0, vue_1.ref)(null);
// 搜索相关变量
const searchType = (0, vue_1.ref)('date');
const searchText = (0, vue_1.ref)('');
const currentPage = (0, vue_1.ref)(1);
const pageSize = (0, vue_1.ref)(20);
// 系统日志数据
const systemLogs = (0, vue_1.ref)([
    { date: '2024-01-15', fileName: 'system_logs_20240115.zip', fileSize: '15.2 MB', level: 'INFO', createTime: '2024-01-15 23:59:59', description: '系统运行正常，包含登录、操作、监控等日志记录' },
    { date: '2024-01-14', fileName: 'system_logs_20240114.zip', fileSize: '18.7 MB', level: 'WARN', createTime: '2024-01-14 23:59:59', description: '系统出现警告，CPU使用率较高，内存占用异常' },
    { date: '2024-01-13', fileName: 'system_logs_20240113.zip', fileSize: '12.3 MB', level: 'ERROR', createTime: '2024-01-13 23:59:59', description: '系统运行出现错误，数据库连接异常，服务重启记录' },
    { date: '2024-01-12', fileName: 'system_logs_20240112.zip', fileSize: '14.8 MB', level: 'INFO', createTime: '2024-01-12 23:59:59', description: '系统运行正常，用户活跃度较高，API调用频繁' },
    { date: '2024-01-11', fileName: 'system_logs_20240111.zip', fileSize: '16.5 MB', level: 'DEBUG', createTime: '2024-01-11 23:59:59', description: '调试模式运行，包含详细的系统调试信息' }
]);
// 扫描日志数据
const scanLogs = (0, vue_1.ref)([
    { date: '2024-01-15', fileName: 'scan_logs_20240115.zip', fileSize: '25.6 MB', scanType: 'Web扫描', taskCount: 15, vulnCount: { high: 8, medium: 12, low: 25, total: 45 }, createTime: '2024-01-15 23:59:59', description: 'Web应用安全扫描，发现多个高危漏洞需要立即修复' },
    { date: '2024-01-14', fileName: 'scan_logs_20240114.zip', fileSize: '18.2 MB', scanType: '端口扫描', taskCount: 8, vulnCount: { high: 2, medium: 5, low: 10, total: 17 }, createTime: '2024-01-14 23:59:59', description: '网络端口扫描任务，发现部分端口存在安全风险' },
    { date: '2024-01-13', fileName: 'scan_logs_20240113.zip', fileSize: '32.1 MB', scanType: '综合扫描', taskCount: 22, vulnCount: { high: 15, medium: 28, low: 41, total: 84 }, createTime: '2024-01-13 23:59:59', description: '综合安全扫描，涵盖Web、网络、系统等多个维度' },
    { date: '2024-01-12', fileName: 'scan_logs_20240112.zip', fileSize: '12.7 MB', scanType: 'SSL扫描', taskCount: 6, vulnCount: { high: 0, medium: 3, low: 8, total: 11 }, createTime: '2024-01-12 23:59:59', description: 'SSL/TLS证书安全检查，部分证书即将过期' },
    { date: '2024-01-11', fileName: 'scan_logs_20240111.zip', fileSize: '28.9 MB', scanType: '数据库扫描', taskCount: 12, vulnCount: { high: 5, medium: 15, low: 22, total: 42 }, createTime: '2024-01-11 23:59:59', description: '数据库安全扫描，发现权限配置和注入漏洞风险' }
]);
function logSelectionFolderSwitching(tab) {
    ScanLogActiveTab.value = tab;
    currentPage.value = 1;
}
const currentLogs = (0, vue_1.computed)(() => {
    return ScanLogActiveTab.value === 'systemLogDown' ? systemLogs.value : scanLogs.value;
});
const filteredLogs = (0, vue_1.computed)(() => {
    if (!searchText.value.trim())
        return currentLogs.value;
    const searchValue = searchText.value.toLowerCase().trim();
    return currentLogs.value.filter((log) => {
        switch (searchType.value) {
            case 'date': return log.date.includes(searchValue);
            case 'fileName': return log.fileName.toLowerCase().includes(searchValue);
            case 'taskName': return log.description.toLowerCase().includes(searchValue);
            default: return log.fileName.toLowerCase().includes(searchValue) || log.description.toLowerCase().includes(searchValue);
        }
    });
});
const totalPages = (0, vue_1.computed)(() => Math.ceil(filteredLogs.value.length / pageSize.value));
const currentPageLogs = (0, vue_1.computed)(() => {
    const start = (currentPage.value - 1) * pageSize.value;
    const end = start + pageSize.value;
    return filteredLogs.value.slice(start, end);
});
function getSearchPlaceholder() {
    return { 'date': '日期', 'fileName': '文件名称', 'taskName': '任务名称或描述' }[searchType.value] || '搜索';
}
function handleSearch() { currentPage.value = 1; }
function clearSearch() { searchText.value = ''; currentPage.value = 1; }
function previousPage() { if (currentPage.value > 1)
    currentPage.value--; }
function nextPage() { if (currentPage.value < totalPages.value)
    currentPage.value++; }
function downloadLogZip(log) {
    console.log(`下载系统日志: ${log.fileName}`);
}
function downloadScanZip(scan) {
    console.log(`下载扫描日志: ${scan.fileName}`);
}
function downloadAllLogs() {
    const logType = ScanLogActiveTab.value === 'systemLogDown' ? '系统日志' : '扫描日志';
    alert_1.$alert.warning('批量下载日志', `开始批量下载${logType}，共 ${filteredLogs.value.length} 个文件`);
}
function getLevelBadgeClass(level) {
    return { 'INFO': 'log-badge log-bg-info', 'WARN': 'log-badge log-bg-warning', 'ERROR': 'log-badge log-bg-danger', 'DEBUG': 'log-badge log-bg-secondary' }[level] || 'log-badge log-bg-secondary';
}
function getScanTypeBadgeClass(scanType) {
    return { 'Web扫描': 'log-badge log-bg-primary', '端口扫描': 'log-badge log-bg-info', '综合扫描': 'log-badge log-bg-success', 'SSL扫描': 'log-badge log-bg-warning', '数据库扫描': 'log-badge log-bg-danger' }[scanType] || 'log-badge log-bg-secondary';
}
function getLogRowClass(level) {
    return level === 'ERROR' ? 'log-table-danger' : level === 'WARN' ? 'log-table-warning' : '';
}
function getScanRowClass(scanType) {
    return scanType === '综合扫描' ? 'log-table-info' : '';
}
// ===== 行号：返回总行数（用 v-for 渲染 div，像素精准对齐） =====
function getLineCount(text) {
    if (!text)
        return 1;
    return text.split('\n').length;
}
// ===== 滚动同步：textarea 滚动时同步行号区域 =====
function syncScroll(event, lineNumbersEl) {
    if (lineNumbersEl) {
        lineNumbersEl.scrollTop = event.target.scrollTop;
    }
}
// ===== 日志写入函数 =====
function LogText(msg) {
    const currentTime = new Date().toISOString().slice(0, 19).replace('T', ' ');
    importantLogText2.value = `[${currentTime}] ${msg}\n` + importantLogText2.value;
}
function LogText2(msg) {
    const currentTime = new Date().toISOString().slice(0, 19).replace('T', ' ');
    importantLogText1.value = `[${currentTime}] [SPECIAL] ${msg}\n` + importantLogText1.value;
    console.log('LogText2 被调用:', msg);
}
function changeTip() {
    eventBus_1.default.emit('updateTipMsg', {
        msg: '',
        title: '打印扫描日志',
        type: 0
    });
    eventBus_1.default.emit('updateTipMsg', {
        msg: '',
        title: '打印重要日志',
        type: 1
    });
}
function scan_log_TcpOnReceiveGoData() {
    console.log('[path_scan] 监听TCP任务数据初始化');
    // 改为订阅总线，不再直接调用 window.api.onReceiveGoData
    unsubscribeTcp = tcpBus_1.default.on('path_scan', (commStr1, commStr2, commStr3, commStr4, source, data) => {
        try {
            const uint8 = new Uint8Array(data);
            const decoder = new TextDecoder('utf-8');
            /*  if (commStr2 === "Msg2"){
                LogText2(uint8);
              }*/
            // console.log('[debug_go_tcp]收到 Go 数据:', strData);
            //serverResponse.value = decoder.decode(uint8);
        }
        catch (err) {
            console.error('❌ [path_scan]handleReceivedData 异常:', err.stack); // 堆栈完整
        }
    });
}
(0, vue_1.onMounted)(() => {
    scan_log_TcpOnReceiveGoData();
    eventBus_1.default.on('addLogText', LogText);
    eventBus_1.default.on('addLogText2', LogText2);
});
(0, vue_1.onUnmounted)(() => {
    eventBus_1.default.off('addLogText', LogText);
    eventBus_1.default.off('addLogText2', LogText2);
    if (unsubscribeTcp) {
        unsubscribeTcp();
        unsubscribeTcp = null;
    }
});
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['log-textarea']} */ ;
/** @type {__VLS_StyleScopedClasses['search-type-select']} */ ;
/** @type {__VLS_StyleScopedClasses['search-input']} */ ;
/** @type {__VLS_StyleScopedClasses['search-type-select']} */ ;
/** @type {__VLS_StyleScopedClasses['search-input']} */ ;
/** @type {__VLS_StyleScopedClasses['search-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['clear-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['table-card']} */ ;
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['pagination-card']} */ ;
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
/** @type {__VLS_StyleScopedClasses['page-size-selector']} */ ;
/** @type {__VLS_StyleScopedClasses['page-size-selector']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "log-container" },
});
/** @type {__VLS_StyleScopedClasses['log-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.ul, __VLS_intrinsics.ul)({
    ...{ class: "nav nav-tabs" },
});
/** @type {__VLS_StyleScopedClasses['nav']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ class: "nav-item" },
});
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.logSelectionFolderSwitching('ScanLog');
            // @ts-ignore
            [logSelectionFolderSwitching,];
        } },
    ...{ class: "btn" },
    ...{ class: ({ 'btn-primary': __VLS_ctx.ScanLogActiveTab === 'ScanLog', 'btn-outline-primary': __VLS_ctx.ScanLogActiveTab !== 'ScanLog' }) },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "14 2 14 8 20 8",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "16",
    y1: "13",
    x2: "8",
    y2: "13",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "16",
    y1: "17",
    x2: "8",
    y2: "17",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ class: "nav-item" },
});
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.logSelectionFolderSwitching('importantLog');
            // @ts-ignore
            [logSelectionFolderSwitching, ScanLogActiveTab, ScanLogActiveTab,];
        } },
    ...{ class: "btn" },
    ...{ class: ({ 'btn-primary': __VLS_ctx.ScanLogActiveTab === 'importantLog', 'btn-outline-primary': __VLS_ctx.ScanLogActiveTab !== 'importantLog' }) },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
    points: "12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2",
});
(__VLS_ctx.$t('ScanLog.Important_logs'));
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ class: "nav-item" },
});
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.logSelectionFolderSwitching('systemLogDown');
            // @ts-ignore
            [logSelectionFolderSwitching, ScanLogActiveTab, ScanLogActiveTab, $t,];
        } },
    ...{ class: "btn" },
    ...{ class: ({ 'btn-primary': __VLS_ctx.ScanLogActiveTab === 'systemLogDown', 'btn-outline-primary': __VLS_ctx.ScanLogActiveTab !== 'systemLogDown' }) },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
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
(__VLS_ctx.$t('ScanLog.System_logs'));
__VLS_asFunctionalElement1(__VLS_intrinsics.li, __VLS_intrinsics.li)({
    ...{ class: "nav-item" },
});
/** @type {__VLS_StyleScopedClasses['nav-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.logSelectionFolderSwitching('scanLogDown');
            // @ts-ignore
            [logSelectionFolderSwitching, ScanLogActiveTab, ScanLogActiveTab, $t,];
        } },
    ...{ class: "btn" },
    ...{ class: ({ 'btn-primary': __VLS_ctx.ScanLogActiveTab === 'scanLogDown', 'btn-outline-primary': __VLS_ctx.ScanLogActiveTab !== 'scanLogDown' }) },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.main, __VLS_intrinsics.main)({
    ...{ class: "main-content" },
});
/** @type {__VLS_StyleScopedClasses['main-content']} */ ;
if (__VLS_ctx.ScanLogActiveTab === 'ScanLog') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "tab-pane" },
    });
    /** @type {__VLS_StyleScopedClasses['tab-pane']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "settings-card settings-card-fill" },
    });
    /** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
    /** @type {__VLS_StyleScopedClasses['settings-card-fill']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-header" },
    });
    /** @type {__VLS_StyleScopedClasses['card-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "header-icon" },
        width: "14",
        height: "14",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "14 2 14 8 20 8",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "16",
        y1: "13",
        x2: "8",
        y2: "13",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "16",
        y1: "17",
        x2: "8",
        y2: "17",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
        ...{ class: "card-title" },
    });
    /** @type {__VLS_StyleScopedClasses['card-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-body card-body-fill" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['card-body']} */ ;
    /** @type {__VLS_StyleScopedClasses['card-body-fill']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "textarea-container" },
    });
    /** @type {__VLS_StyleScopedClasses['textarea-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "line-numbers" },
        ref: "lineNumbers1",
    });
    /** @type {__VLS_StyleScopedClasses['line-numbers']} */ ;
    for (const [n] of __VLS_vFor((__VLS_ctx.getLineCount(__VLS_ctx.importantLogText1)))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            key: (n),
            ...{ class: "line-num" },
        });
        /** @type {__VLS_StyleScopedClasses['line-num']} */ ;
        (n);
        // @ts-ignore
        [ScanLogActiveTab, ScanLogActiveTab, ScanLogActiveTab, getLineCount, importantLogText1,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        ...{ onScroll: (...[$event]) => {
                if (!(__VLS_ctx.ScanLogActiveTab === 'ScanLog'))
                    return;
                __VLS_ctx.syncScroll($event, __VLS_ctx.lineNumbers1);
                // @ts-ignore
                [syncScroll, lineNumbers1,];
            } },
        ...{ class: "log-textarea" },
        value: (__VLS_ctx.importantLogText1),
        placeholder: "扫描日志内容...",
    });
    /** @type {__VLS_StyleScopedClasses['log-textarea']} */ ;
}
if (__VLS_ctx.ScanLogActiveTab === 'importantLog') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "tab-pane" },
    });
    /** @type {__VLS_StyleScopedClasses['tab-pane']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "settings-card settings-card-fill" },
    });
    /** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
    /** @type {__VLS_StyleScopedClasses['settings-card-fill']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-header" },
    });
    /** @type {__VLS_StyleScopedClasses['card-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "header-icon" },
        width: "14",
        height: "14",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
        points: "12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
        ...{ class: "card-title" },
    });
    /** @type {__VLS_StyleScopedClasses['card-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-body card-body-fill" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['card-body']} */ ;
    /** @type {__VLS_StyleScopedClasses['card-body-fill']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "textarea-container" },
    });
    /** @type {__VLS_StyleScopedClasses['textarea-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "line-numbers" },
        ref: "lineNumbers2",
    });
    /** @type {__VLS_StyleScopedClasses['line-numbers']} */ ;
    for (const [n] of __VLS_vFor((__VLS_ctx.getLineCount(__VLS_ctx.importantLogText2)))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            key: (n),
            ...{ class: "line-num" },
        });
        /** @type {__VLS_StyleScopedClasses['line-num']} */ ;
        (n);
        // @ts-ignore
        [ScanLogActiveTab, getLineCount, importantLogText1, importantLogText2,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        ...{ onScroll: (...[$event]) => {
                if (!(__VLS_ctx.ScanLogActiveTab === 'importantLog'))
                    return;
                __VLS_ctx.syncScroll($event, __VLS_ctx.lineNumbers2);
                // @ts-ignore
                [syncScroll, lineNumbers2,];
            } },
        ...{ class: "log-textarea" },
        value: (__VLS_ctx.importantLogText2),
        placeholder: "重要日志内容...",
    });
    /** @type {__VLS_StyleScopedClasses['log-textarea']} */ ;
}
if (__VLS_ctx.ScanLogActiveTab === 'systemLogDown' || __VLS_ctx.ScanLogActiveTab === 'scanLogDown') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "tab-pane" },
    });
    /** @type {__VLS_StyleScopedClasses['tab-pane']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "search-section" },
    });
    /** @type {__VLS_StyleScopedClasses['search-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "search-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['search-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.searchType),
        ...{ class: "search-type-select" },
    });
    /** @type {__VLS_StyleScopedClasses['search-type-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "date",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "fileName",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "taskName",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onKeyup: (__VLS_ctx.handleSearch) },
        value: (__VLS_ctx.searchText),
        type: "text",
        ...{ class: "search-input" },
        placeholder: (`搜索${__VLS_ctx.getSearchPlaceholder()}...`),
    });
    /** @type {__VLS_StyleScopedClasses['search-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.handleSearch) },
        ...{ class: "search-btn" },
        title: "搜索",
    });
    /** @type {__VLS_StyleScopedClasses['search-btn']} */ ;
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
    if (__VLS_ctx.searchText.trim()) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (__VLS_ctx.clearSearch) },
            ...{ class: "clear-btn" },
            title: "清空",
        });
        /** @type {__VLS_StyleScopedClasses['clear-btn']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "settings-card table-card" },
    });
    /** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
    /** @type {__VLS_StyleScopedClasses['table-card']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-header" },
    });
    /** @type {__VLS_StyleScopedClasses['card-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        ...{ class: "header-icon" },
        width: "14",
        height: "14",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
    if (__VLS_ctx.ScanLogActiveTab === 'systemLogDown') {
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
    else {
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
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
        ...{ class: "card-title" },
    });
    /** @type {__VLS_StyleScopedClasses['card-title']} */ ;
    (__VLS_ctx.ScanLogActiveTab === 'systemLogDown' ? '系统日志列表' : '扫描日志列表');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "result-count" },
    });
    /** @type {__VLS_StyleScopedClasses['result-count']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.strong, __VLS_intrinsics.strong)({});
    (__VLS_ctx.filteredLogs.length);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "header-actions" },
    });
    /** @type {__VLS_StyleScopedClasses['header-actions']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.downloadAllLogs) },
        ...{ class: "btn btn-outline-primary btn-sm" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-sm']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "7 10 12 15 17 10",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "12",
        y1: "15",
        x2: "12",
        y2: "3",
    });
    (__VLS_ctx.$t('ScanLog.Download_all'));
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-body" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['card-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "table-wrapper" },
    });
    /** @type {__VLS_StyleScopedClasses['table-wrapper']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
        ...{ class: "data-table-small" },
    });
    /** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({});
    if (__VLS_ctx.ScanLogActiveTab === 'systemLogDown') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "100px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "180px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "80px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "80px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "130px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "80px",
        });
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "100px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "180px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "80px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "80px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "60px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "140px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "130px",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
            width: "80px",
        });
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({});
    if (__VLS_ctx.ScanLogActiveTab === 'systemLogDown') {
        for (const [log, index] of __VLS_vFor((__VLS_ctx.currentPageLogs))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
                key: (index),
                ...{ class: (__VLS_ctx.getLogRowClass(log.level)) },
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (log.date);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "file-name cell-ellipsis" },
            });
            /** @type {__VLS_StyleScopedClasses['file-name']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-ellipsis']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                ...{ class: "file-icon" },
                width: "12",
                height: "12",
                viewBox: "0 0 24 24",
                fill: "none",
                stroke: "currentColor",
                'stroke-width': "2",
            });
            /** @type {__VLS_StyleScopedClasses['file-icon']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                d: "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v7z",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "file-text" },
            });
            /** @type {__VLS_StyleScopedClasses['file-text']} */ ;
            (log.fileName);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "file-size cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['file-size']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (log.fileSize);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: (__VLS_ctx.getLevelBadgeClass(log.level)) },
            });
            (log.level);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "create-time cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['create-time']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (log.createTime);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "description cell-ellipsis" },
                title: (log.description),
            });
            /** @type {__VLS_StyleScopedClasses['description']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-ellipsis']} */ ;
            (log.description);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.ScanLogActiveTab === 'systemLogDown' || __VLS_ctx.ScanLogActiveTab === 'scanLogDown'))
                            return;
                        if (!(__VLS_ctx.ScanLogActiveTab === 'systemLogDown'))
                            return;
                        __VLS_ctx.downloadLogZip(log);
                        // @ts-ignore
                        [ScanLogActiveTab, ScanLogActiveTab, ScanLogActiveTab, ScanLogActiveTab, ScanLogActiveTab, ScanLogActiveTab, $t, importantLogText2, searchType, handleSearch, handleSearch, searchText, searchText, getSearchPlaceholder, clearSearch, filteredLogs, downloadAllLogs, currentPageLogs, getLogRowClass, getLevelBadgeClass, downloadLogZip,];
                    } },
                ...{ class: "btn btn-outline-primary btn-xs" },
                title: "下载",
            });
            /** @type {__VLS_StyleScopedClasses['btn']} */ ;
            /** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
            /** @type {__VLS_StyleScopedClasses['btn-xs']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                width: "11",
                height: "11",
                viewBox: "0 0 24 24",
                fill: "none",
                stroke: "currentColor",
                'stroke-width': "2",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                d: "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
                points: "7 10 12 15 17 10",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
                x1: "12",
                y1: "15",
                x2: "12",
                y2: "3",
            });
            // @ts-ignore
            [];
        }
    }
    if (__VLS_ctx.ScanLogActiveTab === 'scanLogDown') {
        for (const [scan, index] of __VLS_vFor((__VLS_ctx.currentPageLogs))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
                key: (index),
                ...{ class: (__VLS_ctx.getScanRowClass(scan.scanType)) },
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (scan.date);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "file-name cell-ellipsis" },
            });
            /** @type {__VLS_StyleScopedClasses['file-name']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-ellipsis']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                ...{ class: "file-icon" },
                width: "12",
                height: "12",
                viewBox: "0 0 24 24",
                fill: "none",
                stroke: "currentColor",
                'stroke-width': "2",
            });
            /** @type {__VLS_StyleScopedClasses['file-icon']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                d: "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v7z",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "file-text" },
            });
            /** @type {__VLS_StyleScopedClasses['file-text']} */ ;
            (scan.fileName);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "file-size cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['file-size']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (scan.fileSize);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: (__VLS_ctx.getScanTypeBadgeClass(scan.scanType)) },
            });
            (scan.scanType);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "task-count cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['task-count']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (scan.taskCount);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                ...{ class: "vuln-summary" },
            });
            /** @type {__VLS_StyleScopedClasses['vuln-summary']} */ ;
            if (scan.vulnCount.high > 0) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                    ...{ class: "vuln-badge vuln-high" },
                });
                /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
                /** @type {__VLS_StyleScopedClasses['vuln-high']} */ ;
                (scan.vulnCount.high);
            }
            if (scan.vulnCount.medium > 0) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                    ...{ class: "vuln-badge vuln-medium" },
                });
                /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
                /** @type {__VLS_StyleScopedClasses['vuln-medium']} */ ;
                (scan.vulnCount.medium);
            }
            if (scan.vulnCount.low > 0) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                    ...{ class: "vuln-badge vuln-low" },
                });
                /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
                /** @type {__VLS_StyleScopedClasses['vuln-low']} */ ;
                (scan.vulnCount.low);
            }
            if (scan.vulnCount.total === 0) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                    ...{ class: "no-vulns" },
                });
                /** @type {__VLS_StyleScopedClasses['no-vulns']} */ ;
            }
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "create-time cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['create-time']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            (scan.createTime);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "description cell-ellipsis" },
                title: (scan.description),
            });
            /** @type {__VLS_StyleScopedClasses['description']} */ ;
            /** @type {__VLS_StyleScopedClasses['cell-ellipsis']} */ ;
            (scan.description);
            __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
                ...{ class: "cell-fixed" },
            });
            /** @type {__VLS_StyleScopedClasses['cell-fixed']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.ScanLogActiveTab === 'systemLogDown' || __VLS_ctx.ScanLogActiveTab === 'scanLogDown'))
                            return;
                        if (!(__VLS_ctx.ScanLogActiveTab === 'scanLogDown'))
                            return;
                        __VLS_ctx.downloadScanZip(scan);
                        // @ts-ignore
                        [ScanLogActiveTab, currentPageLogs, getScanRowClass, getScanTypeBadgeClass, downloadScanZip,];
                    } },
                ...{ class: "btn btn-outline-primary btn-xs" },
                title: "下载",
            });
            /** @type {__VLS_StyleScopedClasses['btn']} */ ;
            /** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
            /** @type {__VLS_StyleScopedClasses['btn-xs']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                width: "11",
                height: "11",
                viewBox: "0 0 24 24",
                fill: "none",
                stroke: "currentColor",
                'stroke-width': "2",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                d: "M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
                points: "7 10 12 15 17 10",
            });
            __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
                x1: "12",
                y1: "15",
                x2: "12",
                y2: "3",
            });
            // @ts-ignore
            [];
        }
    }
    if (__VLS_ctx.filteredLogs.length === 0) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "text-center text-muted py-2" },
        });
        /** @type {__VLS_StyleScopedClasses['text-center']} */ ;
        /** @type {__VLS_StyleScopedClasses['text-muted']} */ ;
        /** @type {__VLS_StyleScopedClasses['py-2']} */ ;
        (__VLS_ctx.$t('ScanLog.No_logs_found'));
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "settings-card pagination-card" },
    });
    /** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
    /** @type {__VLS_StyleScopedClasses['pagination-card']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "card-body" },
    });
    /** @type {__VLS_StyleScopedClasses['card-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-container" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-info" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-info']} */ ;
    (((__VLS_ctx.currentPage - 1) * __VLS_ctx.pageSize) + 1);
    (Math.min(__VLS_ctx.currentPage * __VLS_ctx.pageSize, __VLS_ctx.filteredLogs.length));
    (__VLS_ctx.filteredLogs.length);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-controls" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-controls']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "page-size-selector" },
    });
    /** @type {__VLS_StyleScopedClasses['page-size-selector']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        ...{ onChange: (...[$event]) => {
                if (!(__VLS_ctx.ScanLogActiveTab === 'systemLogDown' || __VLS_ctx.ScanLogActiveTab === 'scanLogDown'))
                    return;
                __VLS_ctx.currentPage = 1;
                // @ts-ignore
                [$t, filteredLogs, filteredLogs, filteredLogs, currentPage, currentPage, currentPage, pageSize, pageSize,];
            } },
        value: (__VLS_ctx.pageSize),
        ...{ class: "form-select" },
    });
    /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "10",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "20",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "50",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "100",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "page-navigation" },
    });
    /** @type {__VLS_StyleScopedClasses['page-navigation']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.previousPage) },
        disabled: (__VLS_ctx.currentPage <= 1),
        ...{ class: "btn btn-sm" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-sm']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "15 18 9 12 15 6",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "page-info" },
    });
    /** @type {__VLS_StyleScopedClasses['page-info']} */ ;
    (__VLS_ctx.currentPage);
    (__VLS_ctx.totalPages);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.nextPage) },
        disabled: (__VLS_ctx.currentPage >= __VLS_ctx.totalPages),
        ...{ class: "btn btn-sm" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-sm']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "12",
        height: "12",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "9 18 15 12 9 6",
    });
}
// @ts-ignore
[currentPage, currentPage, currentPage, pageSize, previousPage, totalPages, totalPages, nextPage,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=ScanLog.vue.js.map