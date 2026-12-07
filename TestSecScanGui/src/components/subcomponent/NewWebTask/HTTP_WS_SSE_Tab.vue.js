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
const HTTP_ScanUrl_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue"));
const WS_ScanUrl_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/WS_ScanUrl.vue"));
const SSE_ScanUrl_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/SSE_ScanUrl.vue"));
const props = defineProps();
const emit = defineEmits();
// ---- 当前子 tab ----
const activeProtocolTab = (0, vue_1.ref)('http');
// ---- 子组件引用（父组件可通过 ref 调用） ----
const httpTabRef = (0, vue_1.ref)(null);
const wsTabRef = (0, vue_1.ref)(null);
const sseTabRef = (0, vue_1.ref)(null);
// 暴露子组件方法给父组件（如追加流量数据）
const __VLS_exposed = { httpTabRef, wsTabRef, sseTabRef, activeProtocolTab };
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
__VLS_asFunctionalElement1(__VLS_intrinsics.section, __VLS_intrinsics.section)({
    ...{ class: "task-panel" },
});
/** @type {__VLS_StyleScopedClasses['task-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
    ...{ class: "protocol-nav" },
});
/** @type {__VLS_StyleScopedClasses['protocol-nav']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "protocol-tabs-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['protocol-tabs-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeProtocolTab = 'http';
            // @ts-ignore
            [activeProtocolTab,];
        } },
    ...{ class: "protocol-tab" },
    ...{ class: ({ active: __VLS_ctx.activeProtocolTab === 'http' }) },
});
/** @type {__VLS_StyleScopedClasses['protocol-tab']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeProtocolTab = 'websocket';
            // @ts-ignore
            [activeProtocolTab, activeProtocolTab,];
        } },
    ...{ class: "protocol-tab" },
    ...{ class: ({ active: __VLS_ctx.activeProtocolTab === 'websocket' }) },
});
/** @type {__VLS_StyleScopedClasses['protocol-tab']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M17 1l4 4-4 4",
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
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeProtocolTab = 'sse';
            // @ts-ignore
            [activeProtocolTab, activeProtocolTab,];
        } },
    ...{ class: "protocol-tab" },
    ...{ class: ({ active: __VLS_ctx.activeProtocolTab === 'sse' }) },
});
/** @type {__VLS_StyleScopedClasses['protocol-tab']} */ ;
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
    points: "22 12 18 12 15 21 9 3 6 12 2 12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "protocol-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeProtocolTab === 'http') }, null, null);
/** @type {__VLS_StyleScopedClasses['protocol-panel']} */ ;
const __VLS_0 = HTTP_ScanUrl_vue_1.default;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    ...{ 'onOpenFilter': {} },
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "httpTabRef",
    cn: (__VLS_ctx.cn),
    HttpTaskListTableData: (__VLS_ctx.HttpTaskListTableData),
    filterSettings: (__VLS_ctx.filterSettings),
    webTaskConf: (__VLS_ctx.webTaskConf),
    GConfig: (__VLS_ctx.GConfig),
}));
const __VLS_2 = __VLS_1({
    ...{ 'onOpenFilter': {} },
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "httpTabRef",
    cn: (__VLS_ctx.cn),
    HttpTaskListTableData: (__VLS_ctx.HttpTaskListTableData),
    filterSettings: (__VLS_ctx.filterSettings),
    webTaskConf: (__VLS_ctx.webTaskConf),
    GConfig: (__VLS_ctx.GConfig),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
let __VLS_5;
const __VLS_6 = ({ openFilter: {} },
    { onOpenFilter: (...[$event]) => {
            __VLS_ctx.emit('openFilter');
            // @ts-ignore
            [activeProtocolTab, activeProtocolTab, cn, HttpTaskListTableData, filterSettings, webTaskConf, GConfig, emit,];
        } });
const __VLS_7 = ({ sendToReplay: {} },
    { onSendToReplay: (...[$event]) => {
            __VLS_ctx.emit('sendToReplayHTTP', $event);
            // @ts-ignore
            [emit,];
        } });
const __VLS_8 = ({ rowSelected: {} },
    { onRowSelected: (...[$event]) => {
            __VLS_ctx.emit('rowSelected', $event);
            // @ts-ignore
            [emit,];
        } });
var __VLS_9 = {};
var __VLS_3;
var __VLS_4;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "protocol-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeProtocolTab === 'websocket') }, null, null);
/** @type {__VLS_StyleScopedClasses['protocol-panel']} */ ;
const __VLS_11 = WS_ScanUrl_vue_1.default;
// @ts-ignore
const __VLS_12 = __VLS_asFunctionalComponent1(__VLS_11, new __VLS_11({
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "wsTabRef",
    cn: (__VLS_ctx.cn),
    GConfig: (__VLS_ctx.GConfig),
    WebsocketTaskListTableData: (__VLS_ctx.WebsocketTaskListTableData),
}));
const __VLS_13 = __VLS_12({
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "wsTabRef",
    cn: (__VLS_ctx.cn),
    GConfig: (__VLS_ctx.GConfig),
    WebsocketTaskListTableData: (__VLS_ctx.WebsocketTaskListTableData),
}, ...__VLS_functionalComponentArgsRest(__VLS_12));
let __VLS_16;
const __VLS_17 = ({ sendToReplay: {} },
    { onSendToReplay: (...[$event]) => {
            __VLS_ctx.emit('sendToReplayWebsocket', $event);
            // @ts-ignore
            [activeProtocolTab, cn, GConfig, emit, WebsocketTaskListTableData,];
        } });
const __VLS_18 = ({ rowSelected: {} },
    { onRowSelected: (...[$event]) => {
            __VLS_ctx.emit('rowSelected', $event);
            // @ts-ignore
            [emit,];
        } });
var __VLS_19 = {};
var __VLS_14;
var __VLS_15;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "protocol-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeProtocolTab === 'sse') }, null, null);
/** @type {__VLS_StyleScopedClasses['protocol-panel']} */ ;
const __VLS_21 = SSE_ScanUrl_vue_1.default;
// @ts-ignore
const __VLS_22 = __VLS_asFunctionalComponent1(__VLS_21, new __VLS_21({
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "sseTabRef",
    cn: (__VLS_ctx.cn),
    SSETaskListTableData: (__VLS_ctx.SSETaskListTableData),
    GConfig: (__VLS_ctx.GConfig),
}));
const __VLS_23 = __VLS_22({
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "sseTabRef",
    cn: (__VLS_ctx.cn),
    SSETaskListTableData: (__VLS_ctx.SSETaskListTableData),
    GConfig: (__VLS_ctx.GConfig),
}, ...__VLS_functionalComponentArgsRest(__VLS_22));
let __VLS_26;
const __VLS_27 = ({ sendToReplay: {} },
    { onSendToReplay: (...[$event]) => {
            __VLS_ctx.emit('sendToReplaySSE', $event);
            // @ts-ignore
            [activeProtocolTab, cn, GConfig, emit, SSETaskListTableData,];
        } });
const __VLS_28 = ({ rowSelected: {} },
    { onRowSelected: (...[$event]) => {
            __VLS_ctx.emit('rowSelected', $event);
            // @ts-ignore
            [emit,];
        } });
var __VLS_29 = {};
var __VLS_24;
var __VLS_25;
// @ts-ignore
var __VLS_10 = __VLS_9, __VLS_20 = __VLS_19, __VLS_30 = __VLS_29;
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    setup: () => __VLS_exposed,
    __typeEmits: {},
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=HTTP_WS_SSE_Tab.vue.js.map