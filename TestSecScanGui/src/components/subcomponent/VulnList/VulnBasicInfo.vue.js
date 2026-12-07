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
const props = withDefaults(defineProps(), {
    VulnConf: () => ({}),
    expandedField: ''
});
const __VLS_emit = defineEmits(['expand-field', 'collapse-field']);
const __VLS_defaults = {
    VulnConf: () => ({}),
    expandedField: ''
};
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
    ...{ class: "vuln-list-config-content" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-config-group" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-group-header" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "vuln-list-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
    points: "12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({
    ...{ class: "vuln-list-group-title" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-group-body" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-form-grid" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-form-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (props.VulnConf.TestDepth),
    ...{ class: "vuln-list-field-input" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "single-dir",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "single-domain",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (props.VulnConf.Enabled),
    ...{ class: "vuln-list-field-input" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (true),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (false),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (props.VulnConf.PrivilegeVuln),
    ...{ class: "vuln-list-field-input" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (1),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (0),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (props.VulnConf.Level),
    ...{ class: "vuln-list-field-input" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "low",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "medium",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "high",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "critical",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.VulnConf.CVEId),
    type: "text",
    ...{ class: "vuln-list-field-input" },
    placeholder: "输入漏洞CVE、CNVD编号",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.VulnConf.Name),
    type: "text",
    ...{ class: "vuln-list-field-input" },
    placeholder: "输入漏洞名称",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (props.VulnConf.Verification),
    ...{ class: "vuln-list-field-input" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "verified",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "unverified",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "testing",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-config-group" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-group-header" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "vuln-list-group-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-icon']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({
    ...{ class: "vuln-list-group-title" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-group-body" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-form-grid" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-form-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.VulnConf.Author),
    type: "text",
    ...{ class: "vuln-list-field-input" },
    placeholder: "输入作者",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.VulnConf.CweId),
    type: "text",
    ...{ class: "vuln-list-field-input" },
    placeholder: "如: CWE-79",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "number",
    ...{ class: "vuln-list-field-input" },
    min: "0",
    max: "10",
    step: "0.1",
    placeholder: "0.0-10.0",
});
(props.VulnConf.CvssScore);
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.VulnConf.Fingerprint),
    type: "text",
    ...{ class: "vuln-list-field-input" },
    placeholder: "输入匹配指纹",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-field-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.VulnConf.CvssVector),
    type: "text",
    ...{ class: "vuln-list-field-input" },
    placeholder: "如: CVSS:3.1/AV:N/AC:L",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-textarea-grid" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-textarea-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-textarea-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-textarea-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ...{ onFocus: (...[$event]) => {
            __VLS_ctx.$emit('expand-field', 'AffectedProducts');
            // @ts-ignore
            [$emit,];
        } },
    ...{ onBlur: (...[$event]) => {
            __VLS_ctx.$emit('collapse-field');
            // @ts-ignore
            [$emit,];
        } },
    value: (props.VulnConf.AffectedProducts),
    ...{ class: "vuln-list-field-textarea" },
    ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'AffectedProducts' }) },
    placeholder: "描述受影响的产品和版本...",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-textarea-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-textarea-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ...{ onFocus: (...[$event]) => {
            __VLS_ctx.$emit('expand-field', 'Description');
            // @ts-ignore
            [$emit, expandedField,];
        } },
    ...{ onBlur: (...[$event]) => {
            __VLS_ctx.$emit('collapse-field');
            // @ts-ignore
            [$emit,];
        } },
    value: (props.VulnConf.Description),
    ...{ class: "vuln-list-field-textarea" },
    ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'Description' }) },
    placeholder: "详细描述漏洞原理和影响...",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-textarea-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-textarea-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ...{ onFocus: (...[$event]) => {
            __VLS_ctx.$emit('expand-field', 'Solution');
            // @ts-ignore
            [$emit, expandedField,];
        } },
    ...{ onBlur: (...[$event]) => {
            __VLS_ctx.$emit('collapse-field');
            // @ts-ignore
            [$emit,];
        } },
    value: (props.VulnConf.Solution),
    ...{ class: "vuln-list-field-textarea" },
    ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'Solution' }) },
    placeholder: "提供修复方案和建议...",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-textarea-item" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-textarea-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-field-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ...{ onFocus: (...[$event]) => {
            __VLS_ctx.$emit('expand-field', 'References');
            // @ts-ignore
            [$emit, expandedField,];
        } },
    ...{ onBlur: (...[$event]) => {
            __VLS_ctx.$emit('collapse-field');
            // @ts-ignore
            [$emit,];
        } },
    value: (props.VulnConf.References),
    ...{ class: "vuln-list-field-textarea" },
    ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'References' }) },
    placeholder: "相关链接，每行一个...",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
// @ts-ignore
[expandedField,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    __typeProps: {},
    props: {},
});
exports.default = {};
//# sourceMappingURL=VulnBasicInfo.vue.js.map