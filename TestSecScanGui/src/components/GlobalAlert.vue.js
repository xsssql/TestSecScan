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
const eventBus_1 = __importDefault(require("@/components/js/utils/eventBus"));
const alerts = (0, vue_1.ref)([]);
let idCounter = 0;
// Confirm 相关逻辑
const confirmDialog = (0, vue_1.ref)(null);
function add({ type = 'info', title = '', message = '', duration = 3000 }) {
    const id = ++idCounter;
    alerts.value.push({ id, type: type, title: title, message: message, duration: duration });
    setTimeout(() => remove(id), duration);
}
function remove(id) {
    const idx = alerts.value.findIndex(a => a.id === id);
    if (idx !== -1)
        alerts.value.splice(idx, 1);
}
function showConfirm(payload) {
    confirmDialog.value = {
        type: 'info',
        confirmText: 'ok',
        cancelText: 'close',
        ...payload
    };
}
function handleConfirmAction(result) {
    if (confirmDialog.value) {
        confirmDialog.value.resolve(result); // 返回结果给 Promise
        confirmDialog.value = null;
    }
}
//  监听全局事件
(0, vue_1.onMounted)(() => {
    eventBus_1.default.on('globalAlert', add);
    eventBus_1.default.on('globalConfirm', showConfirm); // 监听确认框事件
});
(0, vue_1.onUnmounted)(() => {
    eventBus_1.default.off('globalAlert', add);
    eventBus_1.default.off('globalConfirm', showConfirm);
});
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['alert-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-close']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-close']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-success']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-progress']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-error']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-progress']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-warning']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-progress']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-info']} */ ;
/** @type {__VLS_StyleScopedClasses['alert-progress']} */ ;
/** @type {__VLS_StyleScopedClasses['confirm-actions']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-cancel']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-warning']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-error']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-success']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-info']} */ ;
let __VLS_0;
/** @ts-ignore @type { | typeof __VLS_components.teleport | typeof __VLS_components.Teleport | typeof __VLS_components.teleport | typeof __VLS_components.Teleport} */
teleport;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    to: "body",
}));
const __VLS_2 = __VLS_1({
    to: "body",
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
const { default: __VLS_5 } = __VLS_3.slots;
let __VLS_6;
/** @ts-ignore @type { | typeof __VLS_components.transitionGroup | typeof __VLS_components.TransitionGroup | typeof __VLS_components['transition-group'] | typeof __VLS_components.transitionGroup | typeof __VLS_components.TransitionGroup | typeof __VLS_components['transition-group']} */
transitionGroup;
// @ts-ignore
const __VLS_7 = __VLS_asFunctionalComponent1(__VLS_6, new __VLS_6({
    name: "alert-slide",
    tag: "div",
    ...{ class: "alert-container" },
}));
const __VLS_8 = __VLS_7({
    name: "alert-slide",
    tag: "div",
    ...{ class: "alert-container" },
}, ...__VLS_functionalComponentArgsRest(__VLS_7));
/** @type {__VLS_StyleScopedClasses['alert-container']} */ ;
const { default: __VLS_11 } = __VLS_9.slots;
for (const [item] of __VLS_vFor((__VLS_ctx.alerts))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (item.id),
        ...{ class: "alert-item" },
        ...{ class: (`alert-${item.type}`) },
    });
    /** @type {__VLS_StyleScopedClasses['alert-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "alert-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['alert-icon']} */ ;
    if (item.type === 'success') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "20 6 9 17 4 12",
        });
    }
    else if (item.type === 'error') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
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
    else if (item.type === 'warning') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "9",
            x2: "12",
            y2: "13",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "17",
            x2: "12.01",
            y2: "17",
        });
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
            cx: "12",
            cy: "12",
            r: "10",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "8",
            x2: "12",
            y2: "12",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "16",
            x2: "12.01",
            y2: "16",
        });
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "alert-body" },
    });
    /** @type {__VLS_StyleScopedClasses['alert-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "alert-title" },
    });
    /** @type {__VLS_StyleScopedClasses['alert-title']} */ ;
    (item.title);
    if (item.message) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "alert-message" },
        });
        /** @type {__VLS_StyleScopedClasses['alert-message']} */ ;
        (item.message);
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.remove(item.id);
                // @ts-ignore
                [alerts, remove,];
            } },
        ...{ class: "alert-close" },
    });
    /** @type {__VLS_StyleScopedClasses['alert-close']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.div)({
        ...{ class: "alert-progress" },
        ...{ style: ({ animationDuration: item.duration + 'ms' }) },
    });
    /** @type {__VLS_StyleScopedClasses['alert-progress']} */ ;
    // @ts-ignore
    [];
}
// @ts-ignore
[];
var __VLS_9;
let __VLS_12;
/** @ts-ignore @type { | typeof __VLS_components.transition | typeof __VLS_components.Transition | typeof __VLS_components.transition | typeof __VLS_components.Transition} */
transition;
// @ts-ignore
const __VLS_13 = __VLS_asFunctionalComponent1(__VLS_12, new __VLS_12({
    name: "fade",
}));
const __VLS_14 = __VLS_13({
    name: "fade",
}, ...__VLS_functionalComponentArgsRest(__VLS_13));
const { default: __VLS_17 } = __VLS_15.slots;
if (__VLS_ctx.confirmDialog) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.confirmDialog))
                    return;
                __VLS_ctx.handleConfirmAction(false);
                // @ts-ignore
                [confirmDialog, handleConfirmAction,];
            } },
        ...{ class: "confirm-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "confirm-box shadow-lg" },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-box']} */ ;
    /** @type {__VLS_StyleScopedClasses['shadow-lg']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "confirm-header" },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "confirm-icon" },
        ...{ class: (`icon-${__VLS_ctx.confirmDialog.type}`) },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-icon']} */ ;
    if (__VLS_ctx.confirmDialog.type === 'success') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
            points: "20 6 9 17 4 12",
        });
    }
    else if (__VLS_ctx.confirmDialog.type === 'error') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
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
    else if (__VLS_ctx.confirmDialog.type === 'warning') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "9",
            x2: "12",
            y2: "13",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "17",
            x2: "12.01",
            y2: "17",
        });
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            'stroke-width': "2.5",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
            cx: "12",
            cy: "12",
            r: "10",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "8",
            x2: "12",
            y2: "12",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
            x1: "12",
            y1: "16",
            x2: "12.01",
            y2: "16",
        });
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "confirm-title" },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-title']} */ ;
    (__VLS_ctx.confirmDialog.title);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "confirm-content" },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-content']} */ ;
    (__VLS_ctx.confirmDialog.message);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "confirm-actions" },
    });
    /** @type {__VLS_StyleScopedClasses['confirm-actions']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.confirmDialog))
                    return;
                __VLS_ctx.handleConfirmAction(false);
                // @ts-ignore
                [confirmDialog, confirmDialog, confirmDialog, confirmDialog, confirmDialog, confirmDialog, handleConfirmAction,];
            } },
        ...{ class: "btn-cancel" },
    });
    /** @type {__VLS_StyleScopedClasses['btn-cancel']} */ ;
    (__VLS_ctx.confirmDialog.cancelText);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.confirmDialog))
                    return;
                __VLS_ctx.handleConfirmAction(true);
                // @ts-ignore
                [confirmDialog, handleConfirmAction,];
            } },
        ...{ class: "btn-confirm" },
        ...{ class: (`btn-${__VLS_ctx.confirmDialog.type}`) },
    });
    /** @type {__VLS_StyleScopedClasses['btn-confirm']} */ ;
    (__VLS_ctx.confirmDialog.confirmText);
}
// @ts-ignore
[confirmDialog, confirmDialog,];
var __VLS_15;
// @ts-ignore
[];
var __VLS_3;
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=GlobalAlert.vue.js.map