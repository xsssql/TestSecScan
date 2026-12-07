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
const props = defineProps();
const emit = defineEmits();
// ── 内部副本，编辑期间不直接改父组件，点"应用"才同步 ──────
// 深拷贝，避免在取消时污染父组件
const localSettings = (0, vue_1.reactive)({ ...props.settings });
// 父组件 settings 变化时（比如外部重置）同步进来
(0, vue_1.watch)(() => props.settings, (newVal) => {
    Object.assign(localSettings, newVal);
}, { deep: true });
// ── 扩展名互斥逻辑 ────────────────────────────────────────────
function onShowExtToggle() {
    if (localSettings.extensionShowEnabled) {
        localSettings.extensionHideEnabled = false;
    }
}
function onHideExtToggle() {
    if (localSettings.extensionHideEnabled) {
        localSettings.extensionShowEnabled = false;
    }
}
// ── 全部显示 / 全部隐藏 ───────────────────────────────────────
function showAll() {
    // 全部先设为 false（统一初始化，避免残留状态）
    Object.keys(localSettings).forEach((key) => {
        if (typeof localSettings[key] === 'boolean') {
            localSettings[key] = false;
        }
    });
    // 开启“展示类过滤”（这些是核心过滤条件）
    // 扩展类型
    localSettings.js = true;
    localSettings.xml = true;
    localSettings.css = true;
    localSettings.html = true;
    localSettings.images = true;
    localSettings.json = true;
    localSettings.text = true;
    localSettings.binary = true;
    //  状态码
    localSettings.success = true; // 2XX（成功）
    localSettings.redirect = true; // 3XX（重定向）
    localSettings.clientError = true; // 4XX（客户端错误）
    localSettings.serverError = true; // 5XX（服务端错误）
    // 关闭“行为类过滤”（这些不应该影响“全部显示”）
    localSettings.extensionShowEnabled = false; //  仅显示的扩展名不需要勾选
    localSettings.extensionHideEnabled = false; //  不显示的扩展名不需要勾选
    localSettings.regular = false; //  正则不需要勾选
    localSettings.caseSensitive = false; //  区分大小写不需要勾选
    localSettings.notIncludedInSearch = false; //  搜索不包含的关键字不需要勾选
    localSettings.NotDisplayedFailedAccess = false; //  不显示无法访问 不需要勾选
    localSettings.whitelistedDomains = false; //  仅显示白名单域名 不需要勾选
    localSettings.blacklistedDomains = false; //  不显示黑名单域名 不需要勾选
}
function hideAll() {
    // 全部先设为 false（统一初始化，避免残留状态）
    Object.keys(localSettings).forEach((key) => {
        if (typeof localSettings[key] === 'boolean') {
            localSettings[key] = false;
        }
    });
    // 关闭“行为类过滤”（这些不应该影响“全部显示”）
    localSettings.extensionShowEnabled = false; //  仅显示的扩展名不需要勾选
    localSettings.extensionHideEnabled = false; //  不显示的扩展名不需要勾选
    localSettings.regular = false; //  正则不需要勾选
    localSettings.caseSensitive = false; //  区分大小写不需要勾选
    localSettings.notIncludedInSearch = false; //  搜索不包含的关键字不需要勾选
    localSettings.NotDisplayedFailedAccess = true; //  不显示无法访问 不需要勾选
    localSettings.whitelistedDomains = true; //  仅显示白名单域名 不需要勾选
    localSettings.blacklistedDomains = false; //  不显示黑名单域名 不需要勾选
}
// ── 应用过滤器 ────────────────────────────────────────────────
function applyFilter() {
    // 同步到父组件
    emit('update:settings', { ...localSettings });
    emit('apply', { ...localSettings });
    alert_1.$alert.success('提示', '过滤器设置已应用！', 1000);
    closeModal();
}
// ── 弹窗开关 ─────────────────────────────────────────────────
function closeModal() {
    emit('update:visible', false);
}
function handleOverlayClick() {
    closeModal();
}
// ── 拖拽 ─────────────────────────────────────────────────────
const modalDragging = (0, vue_1.ref)(false);
const modalStartX = (0, vue_1.ref)(0);
const modalStartY = (0, vue_1.ref)(0);
const modalOffsetX = (0, vue_1.ref)(0);
const modalOffsetY = (0, vue_1.ref)(0);
function startModalDrag(event) {
    modalDragging.value = true;
    modalStartX.value = event.clientX - modalOffsetX.value;
    modalStartY.value = event.clientY - modalOffsetY.value;
    document.addEventListener('mousemove', onModalDrag);
    document.addEventListener('mouseup', stopModalDrag);
    document.body.style.userSelect = 'none';
    event.preventDefault();
}
function onModalDrag(event) {
    if (!modalDragging.value)
        return;
    modalOffsetX.value = event.clientX - modalStartX.value;
    modalOffsetY.value = event.clientY - modalStartY.value;
}
function stopModalDrag() {
    modalDragging.value = false;
    document.removeEventListener('mousemove', onModalDrag);
    document.removeEventListener('mouseup', stopModalDrag);
    document.body.style.userSelect = '';
}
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
    ...{ onClick: (__VLS_ctx.handleOverlayClick) },
    ...{ class: "filter-modal-overlay" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.visible) }, null, null);
/** @type {__VLS_StyleScopedClasses['filter-modal-overlay']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onClick: () => { } },
    ...{ class: "filter-modal-container" },
    ...{ style: ({ transform: `translate(${__VLS_ctx.modalOffsetX}px, ${__VLS_ctx.modalOffsetY}px)`, cursor: __VLS_ctx.modalDragging ? 'grabbing' : 'default' }) },
});
/** @type {__VLS_StyleScopedClasses['filter-modal-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.startModalDrag) },
    ...{ class: "filter-modal-header" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['filter-modal-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-modal-title" },
});
/** @type {__VLS_StyleScopedClasses['filter-modal-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "filter-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['filter-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
    points: "22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.closeModal) },
    ...{ class: "filter-modal-close" },
});
/** @type {__VLS_StyleScopedClasses['filter-modal-close']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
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
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-modal-body" },
});
/** @type {__VLS_StyleScopedClasses['filter-modal-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-left-panel" },
});
/** @type {__VLS_StyleScopedClasses['filter-left-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-section" },
});
/** @type {__VLS_StyleScopedClasses['filter-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-box" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-box']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-header" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "filter-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['filter-group-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "filter-group-title" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-options-vertical" },
});
/** @type {__VLS_StyleScopedClasses['filter-options-vertical']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "filter-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['filter-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.NotDisplayedFailedAccess);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "filter-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['filter-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.whitelistedDomains);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "filter-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['filter-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.blacklistedDomains);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-section" },
});
/** @type {__VLS_StyleScopedClasses['filter-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-box" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-box']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-header" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "filter-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['filter-group-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "8",
    y1: "6",
    x2: "21",
    y2: "6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "8",
    y1: "12",
    x2: "21",
    y2: "12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "8",
    y1: "18",
    x2: "21",
    y2: "18",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "3",
    y1: "6",
    x2: "3.01",
    y2: "6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "3",
    y1: "12",
    x2: "3.01",
    y2: "12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "3",
    y1: "18",
    x2: "3.01",
    y2: "18",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "filter-group-title" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-options-horizontal" },
});
/** @type {__VLS_StyleScopedClasses['filter-options-horizontal']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "filter-checkbox-inline" },
});
/** @type {__VLS_StyleScopedClasses['filter-checkbox-inline']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.regular);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "filter-checkbox-inline" },
});
/** @type {__VLS_StyleScopedClasses['filter-checkbox-inline']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.caseSensitive);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "filter-checkbox-inline" },
});
/** @type {__VLS_StyleScopedClasses['filter-checkbox-inline']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.notIncludedInSearch);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "search-input-group" },
});
/** @type {__VLS_StyleScopedClasses['search-input-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "search-icon" },
    width: "16",
    height: "16",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['search-icon']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "text",
    ...{ class: "filter-search-input" },
    placeholder: "输入关键词搜索...",
    value: (__VLS_ctx.localSettings.searchText),
});
/** @type {__VLS_StyleScopedClasses['filter-search-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-right-panel" },
});
/** @type {__VLS_StyleScopedClasses['filter-right-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "top-row-container" },
});
/** @type {__VLS_StyleScopedClasses['top-row-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-section-half" },
});
/** @type {__VLS_StyleScopedClasses['filter-section-half']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-box" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-box']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-header" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "filter-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['filter-group-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "filter-group-title" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "extension-grid-compact" },
});
/** @type {__VLS_StyleScopedClasses['extension-grid-compact']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.js);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.xml);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.css);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.html);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.images);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.json);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.text);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "extension-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['extension-checkbox']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.binary);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-section-half" },
});
/** @type {__VLS_StyleScopedClasses['filter-section-half']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-box" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-box']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-header" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "filter-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['filter-group-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
    x: "3",
    y: "3",
    width: "18",
    height: "18",
    rx: "2",
    ry: "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "3",
    y1: "9",
    x2: "21",
    y2: "9",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "9",
    y1: "21",
    x2: "9",
    y2: "9",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "filter-group-title" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "status-grid-compact" },
});
/** @type {__VLS_StyleScopedClasses['status-grid-compact']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "status-checkbox status-2xx" },
});
/** @type {__VLS_StyleScopedClasses['status-checkbox']} */ ;
/** @type {__VLS_StyleScopedClasses['status-2xx']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.success);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "status-checkbox status-3xx" },
});
/** @type {__VLS_StyleScopedClasses['status-checkbox']} */ ;
/** @type {__VLS_StyleScopedClasses['status-3xx']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.redirect);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "status-checkbox status-4xx" },
});
/** @type {__VLS_StyleScopedClasses['status-checkbox']} */ ;
/** @type {__VLS_StyleScopedClasses['status-4xx']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.clientError);
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "status-checkbox status-5xx" },
});
/** @type {__VLS_StyleScopedClasses['status-checkbox']} */ ;
/** @type {__VLS_StyleScopedClasses['status-5xx']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.localSettings.serverError);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-section" },
});
/** @type {__VLS_StyleScopedClasses['filter-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-box" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-box']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-group-header" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "filter-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['filter-group-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "14 2 14 8 20 8",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "filter-group-title" },
});
/** @type {__VLS_StyleScopedClasses['filter-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "extension-inputs" },
});
/** @type {__VLS_StyleScopedClasses['extension-inputs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ext-input-row" },
});
/** @type {__VLS_StyleScopedClasses['ext-input-row']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.onShowExtToggle) },
    type: "checkbox",
    ...{ class: "ext-prefix" },
});
(__VLS_ctx.localSettings.extensionShowEnabled);
/** @type {__VLS_StyleScopedClasses['ext-prefix']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "text",
    ...{ class: "ext-input" },
    placeholder: "aspx,jsp,php",
    value: (__VLS_ctx.localSettings.extensionShow),
    disabled: (!__VLS_ctx.localSettings.extensionShowEnabled),
});
/** @type {__VLS_StyleScopedClasses['ext-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ext-input-row" },
});
/** @type {__VLS_StyleScopedClasses['ext-input-row']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.onHideExtToggle) },
    type: "checkbox",
    ...{ class: "ext-prefix" },
});
(__VLS_ctx.localSettings.extensionHideEnabled);
/** @type {__VLS_StyleScopedClasses['ext-prefix']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "text",
    ...{ class: "ext-input" },
    placeholder: "js,gif,jpg,png,css",
    value: (__VLS_ctx.localSettings.extensionHide),
    disabled: (!__VLS_ctx.localSettings.extensionHideEnabled),
});
/** @type {__VLS_StyleScopedClasses['ext-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "filter-modal-footer" },
});
/** @type {__VLS_StyleScopedClasses['filter-modal-footer']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "button-row" },
});
/** @type {__VLS_StyleScopedClasses['button-row']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.showAll) },
    ...{ class: "filter-btn filter-btn-show-all" },
});
/** @type {__VLS_StyleScopedClasses['filter-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['filter-btn-show-all']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "btn-icon" },
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['btn-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "12",
    cy: "12",
    r: "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.hideAll) },
    ...{ class: "filter-btn filter-btn-hide-all" },
});
/** @type {__VLS_StyleScopedClasses['filter-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['filter-btn-hide-all']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "btn-icon" },
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['btn-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "1",
    y1: "1",
    x2: "23",
    y2: "23",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.closeModal) },
    ...{ class: "filter-btn filter-btn-cancel" },
});
/** @type {__VLS_StyleScopedClasses['filter-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['filter-btn-cancel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "btn-icon" },
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
/** @type {__VLS_StyleScopedClasses['btn-icon']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.applyFilter) },
    ...{ class: "filter-btn filter-btn-apply" },
});
/** @type {__VLS_StyleScopedClasses['filter-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['filter-btn-apply']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "btn-icon" },
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
/** @type {__VLS_StyleScopedClasses['btn-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "20 6 9 17 4 12",
});
// @ts-ignore
[handleOverlayClick, visible, modalOffsetX, modalOffsetY, modalDragging, startModalDrag, closeModal, closeModal, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, localSettings, onShowExtToggle, onHideExtToggle, showAll, hideAll, applyFilter,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeEmits: {},
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=FilterModal.vue.js.map