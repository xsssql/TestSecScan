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
    templates: { type: Array, required: true }
});
const emit = defineEmits([
    'add-template', 'edit-template', 'save-template', 'cancel-edit-template',
    'delete-template', 'view-template'
]);
const localSearch = (0, vue_1.ref)('');
// 1. 定义更丰富的列信息
const columns = (0, vue_1.reactive)([
    { key: 'name', label: '模板名称', width: '200px' },
    { key: 'type', label: '类型', width: '120px' },
    { key: 'level', label: '等级', width: '100px' },
    { key: 'author', label: '创建人', width: '100px' },
    { key: 'description', label: '描述', width: 'auto' },
    { key: 'updateTime', label: '更新时间', width: '150px' }
]);
// 2. 表头拖动逻辑
const startResize = (event, col) => {
    const startX = event.pageX;
    const startWidth = parseInt(col.width) || event.target.parentElement.offsetWidth;
    const onMouseMove = (e) => {
        const newWidth = startWidth + (e.pageX - startX);
        col.width = `${Math.max(80, newWidth)}px`; // 限制最小宽度
    };
    const onMouseUp = () => {
        document.removeEventListener('mousemove', onMouseMove);
        document.removeEventListener('mouseup', onMouseUp);
        document.body.style.cursor = 'default';
    };
    document.addEventListener('mousemove', onMouseMove);
    document.addEventListener('mouseup', onMouseUp);
    document.body.style.cursor = 'col-resize';
};
const filteredTemplates = (0, vue_1.computed)(() => {
    if (!localSearch.value)
        return props.templates;
    const q = localSearch.value.toLowerCase();
    return props.templates.filter((t) => t.name.toLowerCase().includes(q) ||
        t.description.toLowerCase().includes(q) ||
        (t.author && t.author.toLowerCase().includes(q)));
});
function onSearch() { }
function getTypeLabel(type) {
    return { web: 'Web应用', system: '系统漏洞', network: '网络安全', mobile: '移动应用' }[type] || type;
}
function getLevelLabel(level) {
    return { low: '低危', medium: '中危', high: '高危', critical: '严重' }[level] || level;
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
/** @type {__VLS_StyleScopedClasses['vuln-list-search-input']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-header']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-body']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-edit']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-del']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-save']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-cancel']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-view']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-success']} */ ;
/** @type {__VLS_StyleScopedClasses['resizer']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.section, __VLS_intrinsics.section)({
    ...{ class: "vuln-list-panel-fill" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-panel-fill']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-search-filter-section" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-search-filter-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-search-box" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-search-box']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.localSearch),
    type: "text",
    ...{ class: "vuln-list-search-input" },
    placeholder: "搜索模板名称、描述或创建人...",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-search-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.onSearch) },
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
            __VLS_ctx.$emit('add-template');
            // @ts-ignore
            [localSearch, onSearch, $emit,];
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
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-table-container" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
    ...{ class: "vuln-list-data-table" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-data-table']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({
    ...{ class: "vuln-list-table-header" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-table-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
for (const [col] of __VLS_vFor((__VLS_ctx.columns))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        key: (col.key),
        ...{ style: ({ width: col.width }) },
        ...{ class: "draggable-th" },
    });
    /** @type {__VLS_StyleScopedClasses['draggable-th']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "th-content" },
    });
    /** @type {__VLS_StyleScopedClasses['th-content']} */ ;
    (col.label);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onMousedown: (...[$event]) => {
                __VLS_ctx.startResize($event, col);
                // @ts-ignore
                [columns, startResize,];
            } },
        ...{ class: "resizer" },
    });
    /** @type {__VLS_StyleScopedClasses['resizer']} */ ;
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({
    ...{ class: "vuln-list-table-body" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-table-body']} */ ;
for (const [template] of __VLS_vFor((__VLS_ctx.filteredTemplates))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        key: (template.id),
        ...{ class: "vuln-list-table-row" },
        ...{ class: ({ 'row-editing': template.editing }) },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-table-row']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-editing']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    if (template.editing) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            value: (template.name),
            type: "text",
            ...{ class: "vuln-list-inline-input" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-inline-input']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "text-bold" },
        });
        /** @type {__VLS_StyleScopedClasses['text-bold']} */ ;
        (template.name);
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    if (template.editing) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
            value: (template.type),
            ...{ class: "vuln-list-inline-select" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-inline-select']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "web",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "system",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "network",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "mobile",
        });
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "type-tag" },
        });
        /** @type {__VLS_StyleScopedClasses['type-tag']} */ ;
        (__VLS_ctx.getTypeLabel(template.type));
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    if (template.editing) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
            value: (template.level),
            ...{ class: "vuln-list-inline-select" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-inline-select']} */ ;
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
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "vuln-badge-level" },
            ...{ class: ('vuln-badge-' + template.level) },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge-level']} */ ;
        (__VLS_ctx.getLevelLabel(template.level));
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    if (template.editing) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            value: (template.author),
            type: "text",
            ...{ class: "vuln-list-inline-input" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-inline-input']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
        (template.author || '系统');
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    if (template.editing) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            value: (template.description),
            type: "text",
            ...{ class: "vuln-list-inline-input" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-inline-input']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "text-muted" },
        });
        /** @type {__VLS_StyleScopedClasses['text-muted']} */ ;
        (template.description);
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    (template.updateTime || '2024-03-20');
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ onClick: () => { } },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-action-buttons" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-action-buttons']} */ ;
    if (template.editing) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(template.editing))
                        return;
                    __VLS_ctx.$emit('save-template', template);
                    // @ts-ignore
                    [$emit, filteredTemplates, getTypeLabel, getLevelLabel,];
                } },
            ...{ class: "vuln-list-btn-icon vuln-list-btn-save" },
            title: "保存",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-save']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "20 6 9 17 4 12",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(template.editing))
                        return;
                    __VLS_ctx.$emit('cancel-edit-template', template);
                    // @ts-ignore
                    [$emit,];
                } },
            ...{ class: "vuln-list-btn-icon vuln-list-btn-cancel" },
            title: "取消",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-cancel']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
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
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!!(template.editing))
                        return;
                    __VLS_ctx.$emit('edit-template', template);
                    // @ts-ignore
                    [$emit,];
                } },
            ...{ class: "vuln-list-btn-icon vuln-list-btn-edit" },
            title: "编辑",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-edit']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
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
                    if (!!(template.editing))
                        return;
                    __VLS_ctx.$emit('view-template', template);
                    // @ts-ignore
                    [$emit,];
                } },
            ...{ class: "vuln-list-btn-icon vuln-list-btn-view" },
            title: "查看",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-view']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "12",
            height: "12",
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
            cx: "12",
            cy: "12",
            r: "3",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!!(template.editing))
                        return;
                    __VLS_ctx.$emit('delete-template', template.id);
                    // @ts-ignore
                    [$emit,];
                } },
            ...{ class: "vuln-list-btn-icon vuln-list-btn-del" },
            title: "删除",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['vuln-list-btn-del']} */ ;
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M10 11v6",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M14 11v6",
        });
    }
    // @ts-ignore
    [];
}
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    props: {
        templates: { type: Array, required: true }
    },
});
exports.default = {};
//# sourceMappingURL=VulnTemplatePanel.vue.js.map