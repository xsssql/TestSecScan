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
const props = defineProps({
    VulnConf: { type: Object, default: () => ({ RequestConfigs: [] }) },
    currentIndex: { type: Number, default: 0 },
    expandedField: { type: String, default: '' }
});
const emit = defineEmits([
    'update:currentIndex',
    'add-request',
    'delete-request',
    'expand-field',
    'collapse-field'
]);
const enableSmartPaste = (0, vue_1.ref)(true);
// 1. 安全获取当前请求对象
// 1. 安全获取当前请求对象
const safeCurrentRequest = (0, vue_1.computed)(() => {
    const configs = props.VulnConf?.RequestConfigs || [];
    return configs[props.currentIndex] || null;
});
// 2. 内部显示状态：用于驱动下拉框的 UI
const displayMethod = (0, vue_1.ref)('GET');
// 监听当前请求包切换，同步下拉框状态
(0, vue_1.watch)(() => props.currentIndex, (newIdx) => {
    if (safeCurrentRequest.value) {
        const m = safeCurrentRequest.value.Method || 'GET';
        const standards = ['GET', 'POST', 'PUT', 'DELETE', 'HEAD', 'OPTIONS'];
        displayMethod.value = standards.includes(m) ? m : 'CUSTOM';
    }
}, { immediate: true });
// 监听下拉框手动切换
(0, vue_1.watch)(displayMethod, (newVal) => {
    if (newVal !== 'CUSTOM' && safeCurrentRequest.value) {
        // 如果选的是标准方法，直接同步给原数据
        safeCurrentRequest.value.Method = newVal;
    }
    else if (newVal === 'CUSTOM' && safeCurrentRequest.value) {
        // 如果切到自定义，若原值是标准方法，清空它让用户输入，或者保留
        // safeCurrentRequest.value.Method = ''
    }
});
// 处理自定义输入框失去焦点
function handleCustomBlur() {
    if (safeCurrentRequest.value && !safeCurrentRequest.value.Method) {
        safeCurrentRequest.value.Method = 'GET';
        displayMethod.value = 'GET';
    }
}
// 3. 删除/清空逻辑
function handleDeleteClick() {
    const configs = props.VulnConf?.RequestConfigs || [];
    if (configs.length <= 1) {
        // 执行清空
        const req = configs[0];
        if (req) {
            req.Method = 'GET';
            req.Url = '';
            req.Remark = '';
            req.Headers = '';
            req.PostData = '';
            req.AdditionalParams = '';
        }
    }
    else {
        emit('delete-request');
    }
}
// 4. 智能多行粘贴填充逻辑
async function onPasteTrigger(event, field) {
    if (!enableSmartPaste.value)
        return;
    const clipboard = event.clipboardData;
    if (!clipboard)
        return;
    const text = clipboard.getData('text');
    const lines = text.split(/\r?\n/).filter((l) => l.trim() !== '');
    // 如果只有一行，按正常粘贴走
    if (lines.length <= 1)
        return;
    // 拦截原生粘贴
    event.preventDefault();
    const configs = props.VulnConf.RequestConfigs;
    const startIdx = props.currentIndex;
    for (let i = 0; i < lines.length; i++) {
        const targetIdx = startIdx + i;
        // 如果位置不够，自动新增（需确保父组件 add-request 是同步往数组 push 的）
        if (targetIdx >= configs.length) {
            emit('add-request');
        }
        // 填充数据 (利用 Vue 的响应式对象)
        const targetReq = configs[targetIdx];
        if (targetReq) {
            targetReq[field] = lines[i];
        }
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
/** @type {__VLS_StyleScopedClasses['method-selector-group']} */ ;
/** @type {__VLS_StyleScopedClasses['custom-method-input']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-smart-paste-label']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-smart-paste-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-config-content vuln-list-config-content-fill" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-content']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-config-content-fill']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-config-group vuln-list-config-group-fill" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-config-group']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-config-group-fill']} */ ;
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
    x1: "22",
    y1: "2",
    x2: "11",
    y2: "13",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
    points: "22 2 15 22 11 13 2 9 22 2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({
    ...{ class: "vuln-list-group-title" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-header-actions" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-header-actions']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "vuln-list-smart-paste-label" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-smart-paste-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.enableSmartPaste);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    ...{ onChange: (...[$event]) => {
            __VLS_ctx.$emit('update:currentIndex', Number($event.target.value));
            // @ts-ignore
            [enableSmartPaste, $emit,];
        } },
    value: (__VLS_ctx.currentIndex),
    ...{ class: "vuln-list-form-select vuln-list-header-select" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-header-select']} */ ;
for (const [req, index] of __VLS_vFor(((props.VulnConf?.RequestConfigs || [])))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        key: (index),
        value: (index),
    });
    (Number(index) + 1);
    // @ts-ignore
    [currentIndex,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('add-request');
            // @ts-ignore
            [$emit,];
        } },
    ...{ class: "vuln-list-btn vuln-list-btn-small vuln-list-btn-primary" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-small']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-primary']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "5",
    y1: "12",
    x2: "19",
    y2: "12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.handleDeleteClick) },
    ...{ class: "vuln-list-btn vuln-list-btn-small vuln-list-btn-danger" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-small']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-danger']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "12",
    height: "12",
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
((props.VulnConf?.RequestConfigs?.length || 0) <= 1 ? '清空' : '删除');
if (__VLS_ctx.safeCurrentRequest) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-group-body" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-group-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-single-col" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-single-col']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "method-selector-group" },
    });
    /** @type {__VLS_StyleScopedClasses['method-selector-group']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.displayMethod),
        ...{ class: "vuln-list-field-input vuln-list-field-input-short" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input-short']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "GET",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "POST",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "PUT",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "DELETE",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "HEAD",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "OPTIONS",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "CUSTOM",
    });
    if (__VLS_ctx.displayMethod === 'CUSTOM') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            ...{ onBlur: (__VLS_ctx.handleCustomBlur) },
            value: (__VLS_ctx.safeCurrentRequest.Method),
            type: "text",
            ...{ class: "vuln-list-field-input custom-method-input" },
            placeholder: "METHOD",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
        /** @type {__VLS_StyleScopedClasses['custom-method-input']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        ...{ onPaste: (e => __VLS_ctx.onPasteTrigger(e, 'Url')) },
        value: (__VLS_ctx.safeCurrentRequest.Url),
        type: "text",
        ...{ class: "vuln-list-field-input" },
        placeholder: "如: /api/test",
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        value: (__VLS_ctx.safeCurrentRequest.Remark),
        type: "text",
        ...{ class: "vuln-list-field-input" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline vuln-list-form-row-inline-top" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline-top']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        ...{ onPaste: (e => __VLS_ctx.onPasteTrigger(e, 'Headers')) },
        ...{ onFocus: (...[$event]) => {
                if (!(__VLS_ctx.safeCurrentRequest))
                    return;
                __VLS_ctx.$emit('expand-field', 'Headers');
                // @ts-ignore
                [$emit, handleDeleteClick, safeCurrentRequest, safeCurrentRequest, safeCurrentRequest, safeCurrentRequest, displayMethod, displayMethod, handleCustomBlur, onPasteTrigger, onPasteTrigger,];
            } },
        ...{ onBlur: (...[$event]) => {
                if (!(__VLS_ctx.safeCurrentRequest))
                    return;
                __VLS_ctx.$emit('collapse-field');
                // @ts-ignore
                [$emit,];
            } },
        value: (__VLS_ctx.safeCurrentRequest.Headers),
        ...{ class: "vuln-list-field-textarea" },
        ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'Headers' }) },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
    if (['POST', 'PUT'].includes(__VLS_ctx.safeCurrentRequest.Method) || __VLS_ctx.displayMethod === 'CUSTOM') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-list-form-row-inline vuln-list-form-row-inline-top" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline-top']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            ...{ class: "vuln-list-form-row-label" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
            ...{ onPaste: (e => __VLS_ctx.onPasteTrigger(e, 'PostData')) },
            ...{ onFocus: (...[$event]) => {
                    if (!(__VLS_ctx.safeCurrentRequest))
                        return;
                    if (!(['POST', 'PUT'].includes(__VLS_ctx.safeCurrentRequest.Method) || __VLS_ctx.displayMethod === 'CUSTOM'))
                        return;
                    __VLS_ctx.$emit('expand-field', 'PostData');
                    // @ts-ignore
                    [$emit, safeCurrentRequest, safeCurrentRequest, displayMethod, onPasteTrigger, expandedField,];
                } },
            ...{ onBlur: (...[$event]) => {
                    if (!(__VLS_ctx.safeCurrentRequest))
                        return;
                    if (!(['POST', 'PUT'].includes(__VLS_ctx.safeCurrentRequest.Method) || __VLS_ctx.displayMethod === 'CUSTOM'))
                        return;
                    __VLS_ctx.$emit('collapse-field');
                    // @ts-ignore
                    [$emit,];
                } },
            value: (__VLS_ctx.safeCurrentRequest.PostData),
            ...{ class: "vuln-list-field-textarea" },
            ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'PostData' }) },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline vuln-list-form-row-inline-top" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline-top']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        ...{ onPaste: (e => __VLS_ctx.onPasteTrigger(e, 'AdditionalParams')) },
        ...{ onFocus: (...[$event]) => {
                if (!(__VLS_ctx.safeCurrentRequest))
                    return;
                __VLS_ctx.$emit('expand-field', 'AdditionalParams');
                // @ts-ignore
                [$emit, safeCurrentRequest, onPasteTrigger, expandedField,];
            } },
        ...{ onBlur: (...[$event]) => {
                if (!(__VLS_ctx.safeCurrentRequest))
                    return;
                __VLS_ctx.$emit('collapse-field');
                // @ts-ignore
                [$emit,];
            } },
        value: (__VLS_ctx.safeCurrentRequest.AdditionalParams),
        ...{ class: "vuln-list-field-textarea" },
        ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'AdditionalParams' }) },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
}
// @ts-ignore
[safeCurrentRequest, expandedField,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    props: {
        VulnConf: { type: Object, default: () => ({ RequestConfigs: [] }) },
        currentIndex: { type: Number, default: 0 },
        expandedField: { type: String, default: '' }
    },
});
exports.default = {};
//# sourceMappingURL=VulnRequestConfig.vue.js.map