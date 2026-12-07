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
const VulnBasicInfo_vue_1 = __importDefault(require("@/components/subcomponent/VulnList/VulnBasicInfo.vue"));
const VulnRequestConfig_vue_1 = __importDefault(require("@/components/subcomponent/VulnList/VulnRequestConfig.vue"));
const VulnMatchConfig_vue_1 = __importDefault(require("@/components/subcomponent/VulnList/VulnMatchConfig.vue"));
const VulnTestConfig_vue_1 = __importDefault(require("@/components/subcomponent/VulnList/VulnTestConfig.vue"));
const props = defineProps({
    hasSelected: { type: Boolean, default: false },
    VulnConf: { type: Object, default: () => ({}) },
});
const emit = defineEmits([
    'add-vuln', 'edit-vuln', 'clear-config', 'poc-validation',
    'save-default', 'load-default', 'save-vuln',
    'run-test', 'clear-test', 'save-test-config'
]);
const activeTab = (0, vue_1.ref)('basic');
const expandedField = (0, vue_1.ref)('');
const currentRequestIndex = (0, vue_1.ref)(0);
const currentMatchRuleIndex = (0, vue_1.ref)(0);
function expandField(fieldName) {
    expandedField.value = fieldName;
    (0, vue_1.nextTick)(() => {
        document.querySelectorAll('.vuln-list-field-textarea.vuln-list-expanded').forEach((el) => {
            if (!el.closest('.vuln-list-form-single-col'))
                el.style.height = '220px';
        });
        document.querySelectorAll('.vuln-list-field-textarea:not(.vuln-list-expanded)').forEach((el) => {
            if (!el.closest('.vuln-list-form-single-col'))
                el.style.height = '80px';
        });
    });
}
function collapseField() {
    setTimeout(() => {
        expandedField.value = '';
        document.querySelectorAll('.vuln-list-field-textarea').forEach((el) => {
            if (!el.closest('.vuln-list-form-single-col'))
                el.style.height = '80px';
        });
    }, 150);
}
const EMPTY_REQUEST = () => ({
    Method: 'GET', Url: '', Headers: '', PostData: '', AdditionalParams: '', Remark: ''
});
const EMPTY_MATCH_RULE = () => ({
    MatchType: 'text', ResponseIndex: 0, Target: 'body', Condition: 'contains', Content: '', AdditionalParams: ''
});
function addRequest() {
    if (!props.VulnConf.RequestConfigs) {
        props.VulnConf.RequestConfigs = [];
    }
    // 1. 向数组添加新包
    props.VulnConf.RequestConfigs.push(EMPTY_REQUEST());
    // 2. 自动跳转到新添加的那一个包（索引是长度减1）
    currentRequestIndex.value = props.VulnConf.RequestConfigs.length - 1;
    console.log('已新增请求包，当前总数:', props.VulnConf.RequestConfigs.length);
}
function deleteRequest() {
    if (props.VulnConf.RequestConfigs.length <= 1)
        return;
    props.VulnConf.RequestConfigs.splice(currentRequestIndex.value, 1);
    if (currentRequestIndex.value >= props.VulnConf.RequestConfigs.length) {
        currentRequestIndex.value = props.VulnConf.RequestConfigs.length - 1;
    }
}
function addMatchRule() {
    props.VulnConf.MatchRules.push(EMPTY_MATCH_RULE());
    currentMatchRuleIndex.value = props.VulnConf.MatchRules.length - 1;
}
function deleteMatchRule() {
    if (props.VulnConf.MatchRules.length <= 1)
        return;
    props.VulnConf.MatchRules.splice(currentMatchRuleIndex.value, 1);
    if (currentMatchRuleIndex.value >= props.VulnConf.MatchRules.length) {
        currentMatchRuleIndex.value = props.VulnConf.MatchRules.length - 1;
    }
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
__VLS_asFunctionalElement1(__VLS_intrinsics.section, __VLS_intrinsics.section)({
    ...{ class: "vuln-list-panel-fill" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-panel-fill']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-config-actions" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-actions']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('add-vuln');
            // @ts-ignore
            [$emit,];
        } },
    ...{ class: "vuln-list-btn vuln-list-btn-primary" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-primary']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "5",
    y1: "12",
    x2: "19",
    y2: "12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('clear-config');
            // @ts-ignore
            [$emit,];
        } },
    ...{ class: "vuln-list-btn vuln-list-btn-warning" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-warning']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M3 6h18",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M8 6V4h8v2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('poc-validation');
            // @ts-ignore
            [$emit,];
        } },
    disabled: (!__VLS_ctx.hasSelected),
    ...{ class: "vuln-list-btn vuln-list-btn-info" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-info']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('save-default');
            // @ts-ignore
            [$emit, hasSelected,];
        } },
    ...{ class: "vuln-list-btn vuln-list-btn-success" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-success']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "7 3 7 8 15 8",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('load-default');
            // @ts-ignore
            [$emit,];
        } },
    ...{ class: "vuln-list-btn vuln-list-btn-secondary" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-secondary']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('edit-vuln');
            // @ts-ignore
            [$emit,];
        } },
    disabled: (!__VLS_ctx.hasSelected),
    ...{ class: "vuln-list-btn vuln-list-btn-secondary" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-secondary']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('save-vuln');
            // @ts-ignore
            [$emit, hasSelected,];
        } },
    ...{ class: "vuln-list-btn vuln-list-btn-success" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-success']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "13",
    height: "13",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "20 6 9 17 4 12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
    ...{ class: "vuln-list-sub-navigation" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-sub-navigation']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-sub-tabs" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-sub-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'basic';
            // @ts-ignore
            [activeTab,];
        } },
    ...{ class: "vuln-list-sub-tab" },
    ...{ class: ({ 'vuln-list-active': __VLS_ctx.activeTab === 'basic' }) },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-sub-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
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
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'request';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: "vuln-list-sub-tab" },
    ...{ class: ({ 'vuln-list-active': __VLS_ctx.activeTab === 'request' }) },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-sub-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-active']} */ ;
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
            __VLS_ctx.activeTab = 'match';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: "vuln-list-sub-tab" },
    ...{ class: ({ 'vuln-list-active': __VLS_ctx.activeTab === 'match' }) },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-sub-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-active']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "12",
    cy: "12",
    r: "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'test';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: "vuln-list-sub-tab" },
    ...{ class: ({ 'vuln-list-active': __VLS_ctx.activeTab === 'test' }) },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-sub-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14.5 10c-.83 0-1.5-.67-1.5-1.5v-5c0-.83.67-1.5 1.5-1.5s1.5.67 1.5 1.5v5c0 .83-.67 1.5-1.5 1.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M20.5 10H19V8.5c0-.83.67-1.5 1.5-1.5s1.5.67 1.5 1.5-.67 1.5-1.5 1.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M9.5 14c.83 0 1.5.67 1.5 1.5v5c0 .83-.67 1.5-1.5 1.5S8 21.33 8 20.5v-5c0-.83.67-1.5 1.5-1.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M3.5 14H5v1.5c0 .83-.67 1.5-1.5 1.5S2 16.33 2 15.5 2.67 14 3.5 14z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 14.5c0-.83.67-1.5 1.5-1.5h5c.83 0 1.5.67 1.5 1.5s-.67 1.5-1.5 1.5h-5c-.83 0-1.5-.67-1.5-1.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M15.5 19H14v1.5c0 .83.67 1.5 1.5 1.5s1.5-.67 1.5-1.5-.67-1.5-1.5-1.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M10 9.5C10 8.67 9.33 8 8.5 8h-5C2.67 8 2 8.67 2 9.5S2.67 11 3.5 11h5c.83 0 1.5-.67 1.5-1.5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M8.5 5H10V3.5C10 2.67 9.33 2 8.5 2S7 2.67 7 3.5 7.67 5 8.5 5z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-config-content-wrap" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-content-wrap']} */ ;
const __VLS_0 = VulnBasicInfo_vue_1.default;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    ...{ 'onExpandField': {} },
    ...{ 'onCollapseField': {} },
    VulnConf: (props.VulnConf),
    expandedField: (__VLS_ctx.expandedField),
}));
const __VLS_2 = __VLS_1({
    ...{ 'onExpandField': {} },
    ...{ 'onCollapseField': {} },
    VulnConf: (props.VulnConf),
    expandedField: (__VLS_ctx.expandedField),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
let __VLS_5;
const __VLS_6 = ({ expandField: {} },
    { onExpandField: (__VLS_ctx.expandField) });
const __VLS_7 = ({ collapseField: {} },
    { onCollapseField: (__VLS_ctx.collapseField) });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'basic') }, null, null);
var __VLS_3;
var __VLS_4;
const __VLS_8 = VulnRequestConfig_vue_1.default;
// @ts-ignore
const __VLS_9 = __VLS_asFunctionalComponent1(__VLS_8, new __VLS_8({
    ...{ 'onUpdate:currentIndex': {} },
    ...{ 'onAddRequest': {} },
    ...{ 'onDeleteRequest': {} },
    ...{ 'onExpandField': {} },
    ...{ 'onCollapseField': {} },
    VulnConf: (props.VulnConf),
    currentIndex: (__VLS_ctx.currentRequestIndex),
    expandedField: (__VLS_ctx.expandedField),
}));
const __VLS_10 = __VLS_9({
    ...{ 'onUpdate:currentIndex': {} },
    ...{ 'onAddRequest': {} },
    ...{ 'onDeleteRequest': {} },
    ...{ 'onExpandField': {} },
    ...{ 'onCollapseField': {} },
    VulnConf: (props.VulnConf),
    currentIndex: (__VLS_ctx.currentRequestIndex),
    expandedField: (__VLS_ctx.expandedField),
}, ...__VLS_functionalComponentArgsRest(__VLS_9));
let __VLS_13;
const __VLS_14 = ({ 'update:currentIndex': {} },
    { 'onUpdate:currentIndex': (...[$event]) => {
            __VLS_ctx.currentRequestIndex = $event;
            // @ts-ignore
            [activeTab, activeTab, expandedField, expandedField, expandField, collapseField, currentRequestIndex, currentRequestIndex,];
        } });
const __VLS_15 = ({ addRequest: {} },
    { onAddRequest: (__VLS_ctx.addRequest) });
const __VLS_16 = ({ deleteRequest: {} },
    { onDeleteRequest: (__VLS_ctx.deleteRequest) });
const __VLS_17 = ({ expandField: {} },
    { onExpandField: (__VLS_ctx.expandField) });
const __VLS_18 = ({ collapseField: {} },
    { onCollapseField: (__VLS_ctx.collapseField) });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'request') }, null, null);
var __VLS_11;
var __VLS_12;
const __VLS_19 = VulnMatchConfig_vue_1.default;
// @ts-ignore
const __VLS_20 = __VLS_asFunctionalComponent1(__VLS_19, new __VLS_19({
    ...{ 'onUpdate:currentIndex': {} },
    ...{ 'onAddRule': {} },
    ...{ 'onDeleteRule': {} },
    ...{ 'onExpandField': {} },
    ...{ 'onCollapseField': {} },
    VulnConf: (props.VulnConf),
    currentIndex: (__VLS_ctx.currentMatchRuleIndex),
    expandedField: (__VLS_ctx.expandedField),
}));
const __VLS_21 = __VLS_20({
    ...{ 'onUpdate:currentIndex': {} },
    ...{ 'onAddRule': {} },
    ...{ 'onDeleteRule': {} },
    ...{ 'onExpandField': {} },
    ...{ 'onCollapseField': {} },
    VulnConf: (props.VulnConf),
    currentIndex: (__VLS_ctx.currentMatchRuleIndex),
    expandedField: (__VLS_ctx.expandedField),
}, ...__VLS_functionalComponentArgsRest(__VLS_20));
let __VLS_24;
const __VLS_25 = ({ 'update:currentIndex': {} },
    { 'onUpdate:currentIndex': (...[$event]) => {
            __VLS_ctx.currentMatchRuleIndex = $event;
            // @ts-ignore
            [activeTab, expandedField, expandField, collapseField, addRequest, deleteRequest, currentMatchRuleIndex, currentMatchRuleIndex,];
        } });
const __VLS_26 = ({ addRule: {} },
    { onAddRule: (__VLS_ctx.addMatchRule) });
const __VLS_27 = ({ deleteRule: {} },
    { onDeleteRule: (__VLS_ctx.deleteMatchRule) });
const __VLS_28 = ({ expandField: {} },
    { onExpandField: (__VLS_ctx.expandField) });
const __VLS_29 = ({ collapseField: {} },
    { onCollapseField: (__VLS_ctx.collapseField) });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'match') }, null, null);
var __VLS_22;
var __VLS_23;
const __VLS_30 = VulnTestConfig_vue_1.default;
// @ts-ignore
const __VLS_31 = __VLS_asFunctionalComponent1(__VLS_30, new __VLS_30({
    ...{ 'onRunTest': {} },
    ...{ 'onClearTest': {} },
    ...{ 'onSaveTestConfig': {} },
    VulnConf: (props.VulnConf),
}));
const __VLS_32 = __VLS_31({
    ...{ 'onRunTest': {} },
    ...{ 'onClearTest': {} },
    ...{ 'onSaveTestConfig': {} },
    VulnConf: (props.VulnConf),
}, ...__VLS_functionalComponentArgsRest(__VLS_31));
let __VLS_35;
const __VLS_36 = ({ runTest: {} },
    { onRunTest: (...[$event]) => {
            __VLS_ctx.$emit('run-test');
            // @ts-ignore
            [$emit, activeTab, expandField, collapseField, addMatchRule, deleteMatchRule,];
        } });
const __VLS_37 = ({ clearTest: {} },
    { onClearTest: (...[$event]) => {
            __VLS_ctx.$emit('clear-test');
            // @ts-ignore
            [$emit,];
        } });
const __VLS_38 = ({ saveTestConfig: {} },
    { onSaveTestConfig: (...[$event]) => {
            __VLS_ctx.$emit('save-test-config');
            // @ts-ignore
            [$emit,];
        } });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'test') }, null, null);
var __VLS_33;
var __VLS_34;
// @ts-ignore
[activeTab,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    props: {
        hasSelected: { type: Boolean, default: false },
        VulnConf: { type: Object, default: () => ({}) },
    },
});
exports.default = {};
//# sourceMappingURL=Vuln_Config_Panel.vue.js.map