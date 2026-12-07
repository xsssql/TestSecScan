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
    selectedVuln: null,
    isAllSelected: false,
    searchText: ''
});
// 在 VulnListPanel.vue 的 <script setup> 内部添加
const getVerifyLabel = (val) => {
    const map = {
        'verified': '已验证',
        'unverified': '未验证',
        'testing': '测试中'
    };
    return map[val] || '未知';
};
// 拖动逻辑
const startResize = (event, field) => {
    const startX = event.pageX;
    const startWidth = parseInt(field.width);
    const onMouseMove = (e) => {
        const newWidth = startWidth + (e.pageX - startX);
        field.width = `${Math.max(50, newWidth)}px`;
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
const emit = defineEmits([
    'search', 'select-vuln', 'toggle-select-all', 'toggle-select-vuln',
    'edit-vuln-inline', 'delete-vuln', 'batch-delete', 'batch-toggle-status',
    'open-filter', 'context-menu', 'prev-page', 'next-page', 'update:pageSize'
]);
const localSearch = (0, vue_1.ref)(props.searchText);
(0, vue_1.watch)(() => props.searchText, (v) => { localSearch.value = v; });
function onSearch() {
    emit('search', localSearch.value);
}
function getLevelLabel(level) {
    return { low: '低危', medium: '中危', high: '高危', critical: '严重' }[level] || level;
}
const __VLS_defaults = {
    selectedVuln: null,
    isAllSelected: false,
    searchText: ''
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
/** @type {__VLS_StyleScopedClasses['vuln-list-search-input']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-header']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-body']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-col-filter-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-edit']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-del']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-danger']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-btn-warning']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['verify-verified']} */ ;
/** @type {__VLS_StyleScopedClasses['verify-dot']} */ ;
/** @type {__VLS_StyleScopedClasses['verify-unverified']} */ ;
/** @type {__VLS_StyleScopedClasses['verify-dot']} */ ;
/** @type {__VLS_StyleScopedClasses['verify-testing']} */ ;
/** @type {__VLS_StyleScopedClasses['verify-dot']} */ ;
/** @type {__VLS_StyleScopedClasses['resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-table-container']} */ ;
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
    ...{ onKeyup: (__VLS_ctx.onSearch) },
    value: (__VLS_ctx.localSearch),
    type: "text",
    ...{ class: "vuln-list-search-input vuln-list-search-input-full" },
    placeholder: "搜索漏洞名称或ID...",
});
/** @type {__VLS_StyleScopedClasses['vuln-list-search-input']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-list-search-input-full']} */ ;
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
if (__VLS_ctx.selectedCount > 0) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-batch-actions" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-batch-actions']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "vuln-list-selected-count" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-selected-count']} */ ;
    (__VLS_ctx.selectedCount);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.selectedCount > 0))
                    return;
                __VLS_ctx.$emit('batch-delete');
                // @ts-ignore
                [onSearch, onSearch, localSearch, selectedCount, selectedCount, $emit,];
            } },
        ...{ class: "vuln-list-btn vuln-list-btn-danger" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-btn-danger']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "13",
        height: "13",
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.selectedCount > 0))
                    return;
                __VLS_ctx.$emit('batch-toggle-status');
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "23 4 23 10 17 10",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M20.49 15a9 9 0 1 1-2.12-9.36L23 10",
    });
}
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
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (...[$event]) => {
            __VLS_ctx.$emit('toggle-select-all');
            // @ts-ignore
            [$emit,];
        } },
    type: "checkbox",
    checked: (__VLS_ctx.isAllSelected),
    ...{ class: "vuln-list-checkbox" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-checkbox']} */ ;
for (const [field] of __VLS_vFor((__VLS_ctx.selectedFields))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        key: (field.key),
        ...{ style: ({ width: field.width }) },
        ...{ class: "draggable-th" },
    });
    /** @type {__VLS_StyleScopedClasses['draggable-th']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "th-content" },
    });
    /** @type {__VLS_StyleScopedClasses['th-content']} */ ;
    (field.label);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onMousedown: (...[$event]) => {
                __VLS_ctx.startResize($event, field);
                // @ts-ignore
                [isAllSelected, selectedFields, startResize,];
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
for (const [vuln] of __VLS_vFor((__VLS_ctx.currentPageVulns))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.$emit('select-vuln', vuln);
                // @ts-ignore
                [$emit, currentPageVulns,];
            } },
        ...{ onContextmenu: (...[$event]) => {
                __VLS_ctx.$emit('context-menu', $event, vuln);
                // @ts-ignore
                [$emit,];
            } },
        key: (vuln.VulnIde),
        ...{ class: "vuln-list-table-row" },
        ...{ class: ({ 'vuln-list-row-selected': __VLS_ctx.selectedVuln?.VulnIde === vuln.VulnIde }) },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-table-row']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-row-selected']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ onClick: () => { } },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (...[$event]) => {
                __VLS_ctx.$emit('toggle-select-vuln', vuln.VulnIde);
                // @ts-ignore
                [$emit, selectedVuln,];
            } },
        type: "checkbox",
        checked: (__VLS_ctx.isVulnSelected(vuln.VulnIde)),
        ...{ class: "vuln-list-checkbox" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-checkbox']} */ ;
    for (const [field] of __VLS_vFor((__VLS_ctx.selectedFields))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            key: (field.key),
        });
        if (field.key === 'Level') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "vuln-badge-level" },
                ...{ class: ('vuln-badge-' + vuln[field.key]) },
            });
            /** @type {__VLS_StyleScopedClasses['vuln-badge-level']} */ ;
            (__VLS_ctx.getLevelLabel(vuln[field.key]));
        }
        else if (field.key === 'Verification') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                ...{ class: "verify-badge" },
                ...{ class: ('verify-' + vuln[field.key]) },
            });
            /** @type {__VLS_StyleScopedClasses['verify-badge']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "verify-dot" },
            });
            /** @type {__VLS_StyleScopedClasses['verify-dot']} */ ;
            (__VLS_ctx.getVerifyLabel(vuln[field.key]));
        }
        else if (field.key === 'Enabled') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: (vuln.Enabled ? 'status-on' : 'status-off') },
            });
            (vuln.Enabled ? '已启用' : '已禁用');
        }
        else if (field.key === 'pocArray') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                ...{ class: "vuln-list-poc-count" },
            });
            /** @type {__VLS_StyleScopedClasses['vuln-list-poc-count']} */ ;
            (vuln[field.key]?.length || 0);
        }
        else {
            (vuln[field.key]);
        }
        // @ts-ignore
        [selectedFields, isVulnSelected, getLevelLabel, getVerifyLabel,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ onClick: () => { } },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-action-buttons" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-action-buttons']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.$emit('edit-vuln-inline', vuln);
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
                __VLS_ctx.$emit('delete-vuln', vuln.id);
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
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-list-pagination" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-pagination']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('prev-page');
            // @ts-ignore
            [$emit,];
        } },
    disabled: (__VLS_ctx.currentPage <= 1),
    ...{ class: "vuln-list-btn" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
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
    ...{ class: "vuln-list-page-info" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-page-info']} */ ;
(__VLS_ctx.currentPage);
(__VLS_ctx.totalPages);
(__VLS_ctx.totalVuln);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.$emit('next-page');
            // @ts-ignore
            [$emit, currentPage, currentPage, totalPages, totalVuln,];
        } },
    disabled: (__VLS_ctx.currentPage >= __VLS_ctx.totalPages),
    ...{ class: "vuln-list-btn" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-btn']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    ...{ onChange: (...[$event]) => {
            __VLS_ctx.$emit('update:pageSize', Number($event.target.value));
            // @ts-ignore
            [$emit, currentPage, totalPages,];
        } },
    value: (__VLS_ctx.pageSize),
    ...{ class: "vuln-list-form-select" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-form-select']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "200",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "500",
});
// @ts-ignore
[pageSize,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    __typeProps: {},
    props: {},
});
exports.default = {};
//# sourceMappingURL=VulnListPanel.vue.js.map