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
    modelValue: {
        type: null,
        required: false
    },
    options: {
        type: Array,
        default: () => []
    }
});
const emit = defineEmits();
const isOpen = (0, vue_1.ref)(false);
const activeGroup = (0, vue_1.ref)(null);
const menuStyle = (0, vue_1.reactive)({ top: '0px', left: '0px', width: 'auto' });
const toggleMenu = (e) => {
    if (!isOpen.value) {
        const rect = e.currentTarget.getBoundingClientRect();
        menuStyle.top = `${rect.bottom + window.scrollY + 2}px`;
        menuStyle.left = `${rect.left + window.scrollX}px`;
        menuStyle.minWidth = `${rect.width}px`;
        activeGroup.value =
            props.options?.find(g => g.types?.includes(props.modelValue)) ||
                props.options?.[0] ||
                null;
    }
    isOpen.value = !isOpen.value;
};
const selectItem = (val) => {
    emit('update:modelValue', val);
    isOpen.value = false;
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
/** @type {__VLS_StyleScopedClasses['group-item-custom']} */ ;
/** @type {__VLS_StyleScopedClasses['type-item-custom']} */ ;
/** @type {__VLS_StyleScopedClasses['type-item-custom']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-sidebar-custom']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-content-custom']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-sidebar-custom']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-content-custom']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "encoding-custom-container" },
});
/** @type {__VLS_StyleScopedClasses['encoding-custom-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onClick: (__VLS_ctx.toggleMenu) },
    ...{ class: "menu-trigger" },
});
/** @type {__VLS_StyleScopedClasses['menu-trigger']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "selected-text" },
});
/** @type {__VLS_StyleScopedClasses['selected-text']} */ ;
(__VLS_ctx.modelValue);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "arrow-icon" },
});
/** @type {__VLS_StyleScopedClasses['arrow-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "10",
    height: "10",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "6 9 12 15 18 9",
});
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
if (__VLS_ctx.isOpen) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.isOpen))
                    return;
                __VLS_ctx.isOpen = false;
                // @ts-ignore
                [toggleMenu, modelValue, isOpen, isOpen,];
            } },
        ...{ class: "encoding-menu-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['encoding-menu-overlay']} */ ;
}
if (__VLS_ctx.isOpen) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ style: (__VLS_ctx.menuStyle) },
        ...{ class: "encoding-dropdown-box" },
    });
    /** @type {__VLS_StyleScopedClasses['encoding-dropdown-box']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-sidebar-custom" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-sidebar-custom']} */ ;
    for (const [group] of __VLS_vFor((__VLS_ctx.options))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onMouseenter: (...[$event]) => {
                    if (!(__VLS_ctx.isOpen))
                        return;
                    __VLS_ctx.activeGroup = group;
                    // @ts-ignore
                    [isOpen, menuStyle, options, activeGroup,];
                } },
            key: (group.group),
            ...{ class: "group-item-custom" },
            ...{ class: ({ active: __VLS_ctx.activeGroup?.group === group.group }) },
        });
        /** @type {__VLS_StyleScopedClasses['group-item-custom']} */ ;
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        (group.group);
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "chevron" },
        });
        /** @type {__VLS_StyleScopedClasses['chevron']} */ ;
        // @ts-ignore
        [activeGroup,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-content-custom" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-content-custom']} */ ;
    for (const [item] of __VLS_vFor((__VLS_ctx.activeGroup?.types))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.isOpen))
                        return;
                    __VLS_ctx.selectItem(item);
                    // @ts-ignore
                    [activeGroup, selectItem,];
                } },
            key: (item),
            ...{ class: "type-item-custom" },
            ...{ class: ({ selected: __VLS_ctx.modelValue === item }) },
        });
        /** @type {__VLS_StyleScopedClasses['type-item-custom']} */ ;
        /** @type {__VLS_StyleScopedClasses['selected']} */ ;
        (item);
        // @ts-ignore
        [modelValue,];
    }
}
// @ts-ignore
[];
var __VLS_3;
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeEmits: {},
    props: {
        modelValue: {
            type: null,
            required: false
        },
        options: {
            type: Array,
            default: () => []
        }
    },
});
exports.default = {};
//# sourceMappingURL=EncodingMenu.vue.js.map