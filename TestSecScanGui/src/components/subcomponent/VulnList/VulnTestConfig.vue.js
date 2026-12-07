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
// 接收父组件传递的 VulnConf
const props = defineProps({
    VulnConf: {
        type: Object,
        default: () => ({ TestConfig: {} })
    }
});
const __VLS_emit = defineEmits(['run-test', 'clear-test', 'save-test-config']);
const displayMode = (0, vue_1.ref)('tabs'); // 默认标签模式
const activeTab = (0, vue_1.ref)('request');
function toggleDisplayMode() {
    displayMode.value = displayMode.value === 'horizontal' ? 'tabs' : 'horizontal';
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
    ...{ class: "vuln-list-test-content" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-test-content']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({
    ...{ class: "vuln-list-group-title" },
});
/** @type {__VLS_StyleScopedClasses['vuln-list-group-title']} */ ;
if (props.VulnConf.TestConfig) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-test-toolbar" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-toolbar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-test-controls" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-controls']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-test-ctrl-item" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-ctrl-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-test-ctrl-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-ctrl-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (props.VulnConf.TestConfig.RequestSource),
        ...{ class: "vuln-list-test-select" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "original",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "custom",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-test-ctrl-item" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-ctrl-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "vuln-list-test-ctrl-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-ctrl-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (props.VulnConf.TestConfig.EngineNode),
        ...{ class: "vuln-list-test-select" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "local",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "remote",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-test-ctrl-item vuln-list-test-https" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-ctrl-item']} */ ;
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-https']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "vuln-list-test-ctrl-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-ctrl-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-toggle-container" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-toggle-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        type: "checkbox",
        id: "forceHttps",
        ...{ class: "vuln-list-toggle-input" },
    });
    (props.VulnConf.TestConfig.ForceHttps);
    /** @type {__VLS_StyleScopedClasses['vuln-list-toggle-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        for: "forceHttps",
        ...{ class: "vuln-list-toggle-label" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-toggle-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "vuln-list-toggle-slider" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-toggle-slider']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "vuln-list-toggle-text" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-toggle-text']} */ ;
    (props.VulnConf.TestConfig.ForceHttps ? '开' : '关');
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(props.VulnConf.TestConfig))
                    return;
                __VLS_ctx.$emit('run-test');
                // @ts-ignore
                [$emit,];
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
        points: "5 3 19 12 5 21 5 3",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(props.VulnConf.TestConfig))
                    return;
                __VLS_ctx.$emit('clear-test');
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
                if (!(props.VulnConf.TestConfig))
                    return;
                __VLS_ctx.$emit('save-test-config');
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-layout-toggle" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-layout-toggle']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.toggleDisplayMode) },
        ...{ class: (['vuln-list-layout-btn', __VLS_ctx.displayMode === 'horizontal' ? 'vuln-list-layout-active' : '']) },
        title: "切换横向分屏/标签模式",
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-layout-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "16",
        height: "16",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "2",
        y: "3",
        width: "9",
        height: "18",
        rx: "1",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "13",
        y: "3",
        width: "9",
        height: "18",
        rx: "1",
    });
}
if (props.VulnConf.TestConfig) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-list-test-editors" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-list-test-editors']} */ ;
    if (__VLS_ctx.displayMode === 'horizontal') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-list-editor-col" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-editor-col']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            ...{ class: "vuln-list-editor-label" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-editor-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
            value: (props.VulnConf.TestConfig.RequestData),
            ...{ class: "vuln-list-test-textarea" },
            placeholder: "请求内容...",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-test-textarea']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-list-editor-col" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-editor-col']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            ...{ class: "vuln-list-editor-label" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-editor-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
            value: (props.VulnConf.TestConfig.ResponseData),
            ...{ class: "vuln-list-test-textarea" },
            placeholder: "返回内容...",
            readonly: true,
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-test-textarea']} */ ;
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-list-tab-mode-wrap" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-tab-mode-wrap']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-list-tab-controls" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-tab-controls']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(props.VulnConf.TestConfig))
                        return;
                    if (!!(__VLS_ctx.displayMode === 'horizontal'))
                        return;
                    __VLS_ctx.activeTab = 'request';
                    // @ts-ignore
                    [toggleDisplayMode, displayMode, displayMode, activeTab,];
                } },
            ...{ class: (['vuln-list-sub-tab', __VLS_ctx.activeTab === 'request' ? 'vuln-list-active' : '']) },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-sub-tab']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(props.VulnConf.TestConfig))
                        return;
                    if (!!(__VLS_ctx.displayMode === 'horizontal'))
                        return;
                    __VLS_ctx.activeTab = 'response';
                    // @ts-ignore
                    [activeTab, activeTab,];
                } },
            ...{ class: (['vuln-list-sub-tab', __VLS_ctx.activeTab === 'response' ? 'vuln-list-active' : '']) },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-sub-tab']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-list-tab-panel-full" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-list-tab-panel-full']} */ ;
        if (__VLS_ctx.activeTab === 'request') {
            __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
                value: (props.VulnConf.TestConfig.RequestData),
                ...{ class: "vuln-list-test-textarea" },
                placeholder: "请求内容...",
            });
            /** @type {__VLS_StyleScopedClasses['vuln-list-test-textarea']} */ ;
        }
        else {
            __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
                value: (props.VulnConf.TestConfig.ResponseData),
                ...{ class: "vuln-list-test-textarea" },
                placeholder: "返回内容...",
                readonly: true,
            });
            /** @type {__VLS_StyleScopedClasses['vuln-list-test-textarea']} */ ;
        }
    }
}
// @ts-ignore
[activeTab, activeTab,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    emits: {},
    props: {
        VulnConf: {
            type: Object,
            default: () => ({ TestConfig: {} })
        }
    },
});
exports.default = {};
//# sourceMappingURL=VulnTestConfig.vue.js.map