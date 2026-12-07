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
const GlobalAlert_vue_1 = __importDefault(require("@/components/GlobalAlert.vue")); //全局弹窗组件
const TreeComponent_vue_1 = __importDefault(require("@/components/TreeComponent.vue"));
const ScanResult_vue_1 = __importDefault(require("@/components/ScanResult.vue"));
const NewWebTask_vue_1 = __importDefault(require("@/components/NewWebTask.vue"));
const TaskList_vue_1 = __importDefault(require("@/components/TaskList.vue"));
const debug_go_TCP_vue_1 = __importDefault(require("@/components/debug_go_TCP.vue"));
const StatusBar_vue_1 = __importDefault(require("@/components/StatusBar.vue"));
const TestDebug_vue_1 = __importDefault(require("@/components/TestDebug.vue"));
const ScanLog_vue_1 = __importDefault(require("@/components/ScanLog.vue"));
const ReplayModule_vue_1 = __importDefault(require("@/components/ReplayModule.vue"));
const ScanSetting_vue_1 = __importDefault(require("@/components/ScanSetting.vue"));
const VulnList_vue_1 = __importDefault(require("@/components/VulnList.vue"));
const encodingDecoding_vue_1 = __importDefault(require("@/components/encodingDecoding.vue"));
const PathScan_vue_1 = __importDefault(require("@/components/PathScan.vue"));
const Overview_vue_1 = __importDefault(require("@/components/Overview.vue"));
const log4jScan_vue_1 = __importDefault(require("@/components/log4jScan.vue"));
const highlight_vue_1 = __importDefault(require("@/components/highlight.vue"));
const tcpBus_1 = __importDefault(require("@/components/js/utils/tcpBus"));
const vue_i18n_1 = require("vue-i18n");
const { locale } = (0, vue_i18n_1.useI18n)();
// 全局字体引用
const globalFont = (0, vue_1.ref)("Segoe UI, Arial, sans-serif, 仿宋, 宋体, 楷体");
// 基础状态
const expandedNodes = (0, vue_1.ref)({ root: true });
const selectedTab = (0, vue_1.ref)(0);
const serverResponse = (0, vue_1.ref)('');
const plugins = (0, vue_1.ref)([]);
// ==================== 侧边栏拖动和折叠 ====================
const sidebarWidth = (0, vue_1.ref)(320); // 当前侧边栏宽度（px）
const sidebarCollapsed = (0, vue_1.ref)(false); // 是否已折叠
const isSidebarDragging = (0, vue_1.ref)(false); // 是否正在拖动
const MIN_SIDEBAR_WIDTH = 160; // 拖动最小宽度
const MAX_SIDEBAR_WIDTH = 520; // 拖动最大宽度
let sidebarDragStartX = 0;
let sidebarDragStartW = 0;
// 折叠/展开切换
function toggleSidebar() {
    sidebarCollapsed.value = !sidebarCollapsed.value;
}
// 开始拖动分隔条
function startSidebarResize(event) {
    // 如果点的是折叠按钮则不触发拖动
    if (event.target.closest('.sidebar-collapse-btn'))
        return;
    isSidebarDragging.value = true;
    sidebarDragStartX = event.clientX;
    sidebarDragStartW = sidebarCollapsed.value ? 0 : sidebarWidth.value;
    document.addEventListener('mousemove', onSidebarResize);
    document.addEventListener('mouseup', onSidebarResizeEnd);
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'col-resize';
}
function onSidebarResize(event) {
    if (!isSidebarDragging.value)
        return;
    const delta = event.clientX - sidebarDragStartX;
    const newWidth = sidebarDragStartW + delta;
    // 拖到很窄时自动折叠
    if (newWidth < MIN_SIDEBAR_WIDTH - 40) {
        sidebarCollapsed.value = true;
        return;
    }
    // 从折叠态向右拖时自动展开
    if (sidebarCollapsed.value && newWidth >= MIN_SIDEBAR_WIDTH - 40) {
        sidebarCollapsed.value = false;
    }
    sidebarWidth.value = Math.min(MAX_SIDEBAR_WIDTH, Math.max(MIN_SIDEBAR_WIDTH, newWidth));
}
function onSidebarResizeEnd() {
    isSidebarDragging.value = false;
    document.removeEventListener('mousemove', onSidebarResize);
    document.removeEventListener('mouseup', onSidebarResizeEnd);
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
}
// 动态任务/结果列表
const editingTasks = (0, vue_1.ref)([]);
const viewingScanResults = (0, vue_1.ref)([]);
function toggleNode(node) {
    expandedNodes.value[node] = !expandedNodes.value[node];
}
function selectTab(index) {
    selectedTab.value = index;
}
function handleEditTask(taskData) {
    const existingIndex = editingTasks.value.findIndex((t) => t.id === taskData.id);
    if (existingIndex !== -1) {
        selectedTab.value = 1000 + existingIndex;
    }
    else {
        editingTasks.value.push({ id: taskData.id, taskName: taskData.taskName, targetIp: taskData.targetIp, ...taskData });
        selectedTab.value = 1000 + (editingTasks.value.length - 1);
    }
}
function handleViewScanResult(taskData) {
    const existingIndex = viewingScanResults.value.findIndex((r) => r.id === taskData.id);
    if (existingIndex !== -1) {
        selectedTab.value = 2000 + existingIndex;
    }
    else {
        viewingScanResults.value.push({ id: taskData.id, taskName: taskData.taskName, targetIp: taskData.targetIp, ...taskData });
        selectedTab.value = 2000 + (viewingScanResults.value.length - 1);
    }
}
function closeEditTask(taskId) {
    const index = editingTasks.value.findIndex((t) => t.TaskIde === taskId);
    if (index !== -1) {
        if (selectedTab.value === 1000 + index) {
            selectedTab.value = 2;
        }
        else if (selectedTab.value > 1000 + index) {
            selectedTab.value -= 1;
        }
        editingTasks.value.splice(index, 1);
    }
}
function closeScanResult(resultId) {
    const index = viewingScanResults.value.findIndex((r) => r.id === resultId);
    if (index !== -1) {
        if (selectedTab.value === 2000 + index) {
            selectedTab.value = 1;
        }
        else if (selectedTab.value > 2000 + index) {
            selectedTab.value -= 1;
        }
        viewingScanResults.value.splice(index, 1);
    }
}
function handleSaveNewTask(taskData) { console.log('保存新建任务:', taskData); }
function handleSaveEditTask(taskData) { closeEditTask(taskData.TaskIde); }
function setGlobalFont(font) { globalFont.value = font; }
function changeLanguageCC(lang) {
    locale.value = lang;
}
// ============================================================
// ===== TCP 统一监听入口
// ============================================================
function initTcpListeners() {
    window.api.onReceiveGoData((commStr1, commStr2, commStr3, commStr4, source, data) => {
        tcpBus_1.default.broadcast(commStr1, commStr2, commStr3, commStr4, source, data);
    });
    window.api.MsgTips((arg1, arg2, level) => {
        tcpBus_1.default.emitMsgTips(arg1, arg2, level);
    });
    // 3. 【新增】监听 TCP 状态改变
    // 这里的 'TcpStatusChange' 对应你在 main.js 和 preload.js 中定义的频道名
    window.api.onTcpStatusChange((status) => {
        tcpBus_1.default.emitStatusChange(status);
        // 可选：如果断开了，自动清空业务数据的历史缓存，防止重连后回放旧数据
        if (!status.connected) {
            tcpBus_1.default.clearHistory();
        }
    });

}
(0, vue_1.onMounted)(async () => {
    initTcpListeners();
    window.api.onLanguageChange((language) => {
        changeLanguageCC(language);
    });
    window.api.onOpenProject((file) => {
        console.log('Opened project:', file);
    });
    window.api.onReceive((data) => {
        serverResponse.value = data;
    });
    plugins.value = await window.api.getPluginsDirectories();
    window.api.vueLoadOk();
    window.api.appReady();
});
(0, vue_1.onUnmounted)(() => {
    // 确保拖动事件在组件销毁时被清理
    document.removeEventListener('mousemove', onSidebarResize);
    document.removeEventListener('mouseup', onSidebarResizeEnd);
});
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['menu-sidebar']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-sidebar']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-sidebar']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-sidebar']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-sidebar']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['is-dragging']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-collapse-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-collapse-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['is-collapsed']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-collapse-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['is-collapsed']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-collapse-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-collapse-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-container']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-content-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-content-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-content-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-content-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-form-control']} */ ;
/** @type {__VLS_StyleScopedClasses['app-form-control']} */ ;
/** @type {__VLS_StyleScopedClasses['app-form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-success']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-warning']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-danger']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-info']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-light']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn-dark']} */ ;
/** @type {__VLS_StyleScopedClasses['app-dynamic-plus']} */ ;
/** @type {__VLS_StyleScopedClasses['app-dynamic-plus']} */ ;
/** @type {__VLS_StyleScopedClasses['app-dynamic-plus']} */ ;
/** @type {__VLS_StyleScopedClasses['app-dynamic-plus']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-container']} */ ;
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['app-main-padding']} */ ;
/** @type {__VLS_StyleScopedClasses['app-form-control']} */ ;
/** @type {__VLS_StyleScopedClasses['app-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['app-margin-end-2']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    id: "app",
    ...{ class: "app-main-container" },
    ...{ style: ({ fontFamily: __VLS_ctx.globalFont }) },
});
/** @type {__VLS_StyleScopedClasses['app-main-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "content-with-menu" },
});
/** @type {__VLS_StyleScopedClasses['content-with-menu']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "menu-sidebar" },
    ...{ style: ({ width: __VLS_ctx.sidebarCollapsed ? '0px' : __VLS_ctx.sidebarWidth + 'px' }) },
    ...{ class: ({ 'sidebar-collapsed': __VLS_ctx.sidebarCollapsed }) },
});
/** @type {__VLS_StyleScopedClasses['menu-sidebar']} */ ;
/** @type {__VLS_StyleScopedClasses['sidebar-collapsed']} */ ;
const __VLS_0 = TreeComponent_vue_1.default;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    ...{ 'onToggleNode': {} },
    ...{ 'onSelectTab': {} },
    ...{ 'onCloseEditTask': {} },
    ...{ 'onCloseScanResult': {} },
    expandedNodes: (__VLS_ctx.expandedNodes),
    selectedTab: (__VLS_ctx.selectedTab),
    editingTasks: (__VLS_ctx.editingTasks),
    viewingScanResults: (__VLS_ctx.viewingScanResults),
}));
const __VLS_2 = __VLS_1({
    ...{ 'onToggleNode': {} },
    ...{ 'onSelectTab': {} },
    ...{ 'onCloseEditTask': {} },
    ...{ 'onCloseScanResult': {} },
    expandedNodes: (__VLS_ctx.expandedNodes),
    selectedTab: (__VLS_ctx.selectedTab),
    editingTasks: (__VLS_ctx.editingTasks),
    viewingScanResults: (__VLS_ctx.viewingScanResults),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
let __VLS_5;
const __VLS_6 = ({ toggleNode: {} },
    { onToggleNode: (__VLS_ctx.toggleNode) });
const __VLS_7 = ({ selectTab: {} },
    { onSelectTab: (__VLS_ctx.selectTab) });
const __VLS_8 = ({ closeEditTask: {} },
    { onCloseEditTask: (__VLS_ctx.closeEditTask) });
const __VLS_9 = ({ closeScanResult: {} },
    { onCloseScanResult: (__VLS_ctx.closeScanResult) });
var __VLS_3;
var __VLS_4;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.startSidebarResize) },
    ...{ class: "sidebar-resizer" },
    ...{ class: ({ 'is-dragging': __VLS_ctx.isSidebarDragging, 'is-collapsed': __VLS_ctx.sidebarCollapsed }) },
});
/** @type {__VLS_StyleScopedClasses['sidebar-resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['is-dragging']} */ ;
/** @type {__VLS_StyleScopedClasses['is-collapsed']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.toggleSidebar) },
    ...{ class: "sidebar-collapse-btn" },
    title: (__VLS_ctx.sidebarCollapsed ? '展开菜单' : '收起菜单'),
});
/** @type {__VLS_StyleScopedClasses['sidebar-collapse-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
    ...{ style: ({
            transform: __VLS_ctx.sidebarCollapsed ? 'rotate(180deg)' : 'rotate(0deg)',
            transition: 'transform 0.25s ease'
        }) },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "15 18 9 12 15 6",
});
const __VLS_10 = GlobalAlert_vue_1.default;
// @ts-ignore
const __VLS_11 = __VLS_asFunctionalComponent1(__VLS_10, new __VLS_10({}));
const __VLS_12 = __VLS_11({}, ...__VLS_functionalComponentArgsRest(__VLS_11));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "function-area" },
});
/** @type {__VLS_StyleScopedClasses['function-area']} */ ;
if (__VLS_ctx.selectedTab === 0) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "app-content-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
    const __VLS_15 = Overview_vue_1.default;
    // @ts-ignore
    const __VLS_16 = __VLS_asFunctionalComponent1(__VLS_15, new __VLS_15({}));
    const __VLS_17 = __VLS_16({}, ...__VLS_functionalComponentArgsRest(__VLS_16));
}
if (__VLS_ctx.selectedTab === 1) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "app-content-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
    const __VLS_20 = ScanResult_vue_1.default;
    // @ts-ignore
    const __VLS_21 = __VLS_asFunctionalComponent1(__VLS_20, new __VLS_20({}));
    const __VLS_22 = __VLS_21({}, ...__VLS_functionalComponentArgsRest(__VLS_21));
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 2) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_25 = NewWebTask_vue_1.default;
// @ts-ignore
const __VLS_26 = __VLS_asFunctionalComponent1(__VLS_25, new __VLS_25({
    ...{ 'onSaveTask': {} },
    editTaskData: (null),
}));
const __VLS_27 = __VLS_26({
    ...{ 'onSaveTask': {} },
    editTaskData: (null),
}, ...__VLS_functionalComponentArgsRest(__VLS_26));
let __VLS_30;
const __VLS_31 = ({ saveTask: {} },
    { onSaveTask: (__VLS_ctx.handleSaveNewTask) });
var __VLS_28;
var __VLS_29;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 3) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_32 = TaskList_vue_1.default;
// @ts-ignore
const __VLS_33 = __VLS_asFunctionalComponent1(__VLS_32, new __VLS_32({
    ...{ 'onEditTask': {} },
    ...{ 'onViewScanResult': {} },
}));
const __VLS_34 = __VLS_33({
    ...{ 'onEditTask': {} },
    ...{ 'onViewScanResult': {} },
}, ...__VLS_functionalComponentArgsRest(__VLS_33));
let __VLS_37;
const __VLS_38 = ({ editTask: {} },
    { onEditTask: (__VLS_ctx.handleEditTask) });
const __VLS_39 = ({ viewScanResult: {} },
    { onViewScanResult: (__VLS_ctx.handleViewScanResult) });
var __VLS_35;
var __VLS_36;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 4) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_40 = VulnList_vue_1.default;
// @ts-ignore
const __VLS_41 = __VLS_asFunctionalComponent1(__VLS_40, new __VLS_40({}));
const __VLS_42 = __VLS_41({}, ...__VLS_functionalComponentArgsRest(__VLS_41));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 5) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_45 = ReplayModule_vue_1.default;
// @ts-ignore
const __VLS_46 = __VLS_asFunctionalComponent1(__VLS_45, new __VLS_45({}));
const __VLS_47 = __VLS_46({}, ...__VLS_functionalComponentArgsRest(__VLS_46));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 6) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_50 = PathScan_vue_1.default;
// @ts-ignore
const __VLS_51 = __VLS_asFunctionalComponent1(__VLS_50, new __VLS_50({}));
const __VLS_52 = __VLS_51({}, ...__VLS_functionalComponentArgsRest(__VLS_51));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 7) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_55 = log4jScan_vue_1.default;
// @ts-ignore
const __VLS_56 = __VLS_asFunctionalComponent1(__VLS_55, new __VLS_55({}));
const __VLS_57 = __VLS_56({}, ...__VLS_functionalComponentArgsRest(__VLS_56));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 8) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_60 = encodingDecoding_vue_1.default;
// @ts-ignore
const __VLS_61 = __VLS_asFunctionalComponent1(__VLS_60, new __VLS_60({}));
const __VLS_62 = __VLS_61({}, ...__VLS_functionalComponentArgsRest(__VLS_61));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 9) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_65 = ScanSetting_vue_1.default;
// @ts-ignore
const __VLS_66 = __VLS_asFunctionalComponent1(__VLS_65, new __VLS_65({
    ...{ 'onUpdate:globalFont': {} },
}));
const __VLS_67 = __VLS_66({
    ...{ 'onUpdate:globalFont': {} },
}, ...__VLS_functionalComponentArgsRest(__VLS_66));
let __VLS_70;
const __VLS_71 = ({ 'update:globalFont': {} },
    { 'onUpdate:globalFont': (__VLS_ctx.setGlobalFont) });
var __VLS_68;
var __VLS_69;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 10) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_72 = ScanLog_vue_1.default;
// @ts-ignore
const __VLS_73 = __VLS_asFunctionalComponent1(__VLS_72, new __VLS_72({}));
const __VLS_74 = __VLS_73({}, ...__VLS_functionalComponentArgsRest(__VLS_73));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 11) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_77 = highlight_vue_1.default;
// @ts-ignore
const __VLS_78 = __VLS_asFunctionalComponent1(__VLS_77, new __VLS_77({}));
const __VLS_79 = __VLS_78({}, ...__VLS_functionalComponentArgsRest(__VLS_78));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 12) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_82 = TestDebug_vue_1.default;
// @ts-ignore
const __VLS_83 = __VLS_asFunctionalComponent1(__VLS_82, new __VLS_82({}));
const __VLS_84 = __VLS_83({}, ...__VLS_functionalComponentArgsRest(__VLS_83));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "app-content-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 13) }, null, null);
/** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
const __VLS_87 = debug_go_TCP_vue_1.default;
// @ts-ignore
const __VLS_88 = __VLS_asFunctionalComponent1(__VLS_87, new __VLS_87({}));
const __VLS_89 = __VLS_88({}, ...__VLS_functionalComponentArgsRest(__VLS_88));
for (const [task, index] of __VLS_vFor((__VLS_ctx.editingTasks))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: ('edit-' + task.id),
        ...{ class: "app-content-panel" },
    });
    __VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 1000 + index) }, null, null);
    /** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
    const __VLS_92 = NewWebTask_vue_1.default;
    // @ts-ignore
    const __VLS_93 = __VLS_asFunctionalComponent1(__VLS_92, new __VLS_92({
        ...{ 'onSaveTask': {} },
        ...{ 'onCloseEditTask': {} },
        editTaskData: (task),
    }));
    const __VLS_94 = __VLS_93({
        ...{ 'onSaveTask': {} },
        ...{ 'onCloseEditTask': {} },
        editTaskData: (task),
    }, ...__VLS_functionalComponentArgsRest(__VLS_93));
    let __VLS_97;
    const __VLS_98 = ({ saveTask: {} },
        { onSaveTask: (__VLS_ctx.handleSaveEditTask) });
    const __VLS_99 = ({ closeEditTask: {} },
        { onCloseEditTask: (__VLS_ctx.closeEditTask) });
    var __VLS_95;
    var __VLS_96;
    // @ts-ignore
    [globalFont, sidebarCollapsed, sidebarCollapsed, sidebarCollapsed, sidebarCollapsed, sidebarCollapsed, sidebarWidth, expandedNodes, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, selectedTab, editingTasks, editingTasks, viewingScanResults, toggleNode, selectTab, closeEditTask, closeEditTask, closeScanResult, startSidebarResize, isSidebarDragging, toggleSidebar, handleSaveNewTask, handleEditTask, handleViewScanResult, setGlobalFont, handleSaveEditTask,];
}
for (const [result, index] of __VLS_vFor((__VLS_ctx.viewingScanResults))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: ('scan-' + result.id),
        ...{ class: "app-content-panel" },
    });
    __VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === 2000 + index) }, null, null);
    /** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
    const __VLS_100 = ScanResult_vue_1.default;
    // @ts-ignore
    const __VLS_101 = __VLS_asFunctionalComponent1(__VLS_100, new __VLS_100({
        taskData: (result),
    }));
    const __VLS_102 = __VLS_101({
        taskData: (result),
    }, ...__VLS_functionalComponentArgsRest(__VLS_101));
    // @ts-ignore
    [selectedTab, viewingScanResults,];
}
for (const [plugin, index] of __VLS_vFor((__VLS_ctx.plugins))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "app-content-panel" },
    });
    __VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.selectedTab === index + 14) }, null, null);
    /** @type {__VLS_StyleScopedClasses['app-content-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h2, __VLS_intrinsics.h2)({});
    (plugin);
    __VLS_asFunctionalElement1(__VLS_intrinsics.hr)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.p, __VLS_intrinsics.p)({});
    (plugin);
    __VLS_asFunctionalElement1(__VLS_intrinsics.iframe, __VLS_intrinsics.iframe)({
        src: (`file:///./plugins/${plugin}/index.html`),
        frameborder: "0",
        ...{ style: {} },
        sandbox: "allow-same-origin allow-scripts",
    });
    // @ts-ignore
    [selectedTab, plugins,];
}
const __VLS_105 = StatusBar_vue_1.default;
// @ts-ignore
const __VLS_106 = __VLS_asFunctionalComponent1(__VLS_105, new __VLS_105({}));
const __VLS_107 = __VLS_106({}, ...__VLS_functionalComponentArgsRest(__VLS_106));
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=App.vue.js.map