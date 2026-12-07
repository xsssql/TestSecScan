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
const props = withDefaults(defineProps(), {
    VulnConf: () => ({ MatchRules: [] }),
    currentIndex: 0,
    expandedField: ''
});
const emit = defineEmits(['update:currentIndex', 'add-rule', 'delete-rule', 'expand-field', 'collapse-field']);
const enableSmartPaste = (0, vue_1.ref)(true);
// 安全获取当前规则
const safeCurrentRule = (0, vue_1.computed)(() => {
    const list = props.VulnConf?.MatchRules || [];
    return list[props.currentIndex] || list[0] || null;
});
// 处理删除或清空
function handleRemove() {
    const list = props.VulnConf?.MatchRules || [];
    if (list.length <= 1) {
        const rule = list[0];
        if (rule) {
            rule.MatchType = 'text';
            rule.ResponseIndex = -100;
            rule.Target = 'body';
            rule.Condition = 'contains';
            rule.Content = '';
            rule.Logic = 'and';
        }
    }
    else {
        emit('delete-rule');
    }
}
const rules = (0, vue_1.computed)(() => props.VulnConf?.MatchRules || []);
/**
 * 智能粘贴逻辑：针对 POC 列表快速生成规则
 */
function handleSmartPaste(event, field) {
    if (!enableSmartPaste.value)
        return;
    const text = (event.clipboardData || window.clipboardData).getData('text');
    const lines = text.split(/\r?\n/).filter((l) => l.trim() !== '');
    if (lines.length <= 1)
        return;
    event.preventDefault();
    const startIdx = props.currentIndex;
    for (let i = 0; i < lines.length; i++) {
        const targetIdx = startIdx + i;
        if (targetIdx >= rules.value.length) {
            emit('add-rule');
        }
        const targetRule = rules.value[targetIdx];
        if (targetRule) {
            targetRule[field] = lines[i];
        }
    }
}
const __VLS_defaults = {
    VulnConf: () => ({ MatchRules: [] }),
    currentIndex: 0,
    expandedField: ''
};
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
for (const [rule, index] of __VLS_vFor(((props.VulnConf?.MatchRules || [])))) {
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
            __VLS_ctx.$emit('add-rule');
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
    ...{ onClick: (__VLS_ctx.handleRemove) },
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
((props.VulnConf?.MatchRules || []).length <= 1 ? '清空' : '删除');
if (__VLS_ctx.safeCurrentRule) {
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.safeCurrentRule.ResponseIndex),
        ...{ class: "vuln-list-field-input" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (-100),
    });
    for (const [n] of __VLS_vFor((10))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            key: (n),
            value: (n - 1),
        });
        (n);
        // @ts-ignore
        [handleRemove, safeCurrentRule, safeCurrentRule,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (-1),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.safeCurrentRule.Target),
        ...{ class: "vuln-list-field-input" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.optgroup, __VLS_intrinsics.optgroup)({
        label: "响应数据 (Response)",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "body",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "header",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "status",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "res_line",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "res_all",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.optgroup, __VLS_intrinsics.optgroup)({
        label: "请求数据 (Request)",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "req_body",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "req_header",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "req_url",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "req_line",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.safeCurrentRule.MatchType),
        ...{ class: "vuln-list-field-input" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "text",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "regex",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "hex",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.safeCurrentRule.Condition),
        ...{ class: "vuln-list-field-input" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "contains",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "not_contains",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "equals",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "not_equals",
    });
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
        ...{ onPaste: (e => __VLS_ctx.handleSmartPaste(e, 'Content')) },
        ...{ onFocus: (...[$event]) => {
                if (!(__VLS_ctx.safeCurrentRule))
                    return;
                __VLS_ctx.$emit('expand-field', 'Content');
                // @ts-ignore
                [$emit, safeCurrentRule, safeCurrentRule, safeCurrentRule, handleSmartPaste,];
            } },
        ...{ onBlur: (...[$event]) => {
                if (!(__VLS_ctx.safeCurrentRule))
                    return;
                __VLS_ctx.$emit('collapse-field');
                // @ts-ignore
                [$emit,];
            } },
        value: (__VLS_ctx.safeCurrentRule.Content),
        ...{ class: "vuln-list-field-textarea" },
        ...{ class: ({ 'vuln-list-expanded': __VLS_ctx.expandedField === 'Content' }) },
        placeholder: "根据条件输入对比字符串或正则...",
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-expanded']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-form-row-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-inline']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-form-row-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-form-row-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.safeCurrentRule.Logic),
        ...{ class: "vuln-list-field-input" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-field-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "and",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "or",
    });
}
// @ts-ignore
[safeCurrentRule, safeCurrentRule, expandedField,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    __typeProps: {},
    props: {},
});
exports.default = {};
//# sourceMappingURL=VulnMatchConfig.vue.js.map