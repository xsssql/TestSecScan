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
const EncodingMenu_vue_1 = __importDefault(require("@/components/subcomponent/Setting/EncodingMenu.vue"));
const alert_1 = require("@/components/js/utils/alert");
const props = defineProps();
const emit = defineEmits();
// ---- 定时任务 ----
const showScheduleModal = (0, vue_1.ref)(false);
const scheduleTask = (0, vue_1.ref)({
    Type: 'daily',
    StartDate: '', // 开始日期
    EndDate: '', // 结束日期
    StartTime: '00:00', // 开始执行时间
    EndTime: '23:59', // 结束执行时间
    Weekdays: [], // 周选择 [1,2,3...]
    MonthDays: [], // 月日期选择 [1,5,10,31...]
});
//更新页面编码设置
function onEncodingChange(newEncoding) {
    // 1. 同步本地状态（其实 v-model 已经做过了，这里可以处理额外逻辑）
    console.log('编码已切换为:', newEncoding);
    // 2. 通过你提到的“数据总线”或者 emit 通知父组件/其他组件
    // 假设你之前提到的 tcpBus 或全局 emit
    //eventBus.emit('update:webTaskScan-encoding', newEncoding);
}
// 处理每月日期的多选切换逻辑
function toggleMonthDay(day) {
    const task = props.webTaskConf.ScheduleTask;
    if (!task)
        return;
    if (!task.MonthDays) {
        task.MonthDays = [];
    }
    const index = task.MonthDays.indexOf(day);
    if (index > -1) {
        task.MonthDays.splice(index, 1);
    }
    else {
        task.MonthDays.push(day);
    }
}
//清洗定时任务数据
function normalizeScheduleTask(task) {
    if (!task)
        return;
    switch (task.Type) {
        case 'once':
            task.Weekdays = [];
            task.MonthDays = [];
            break;
        case 'daily':
            task.StartDate = "";
            task.EndDate = "";
            task.Weekdays = [];
            task.MonthDays = [];
            break;
        case 'weekly':
            task.StartDate = "";
            task.EndDate = "";
            task.MonthDays = [];
            break;
        case 'monthly':
            task.Weekdays = [];
            break;
        case 'interval':
            task.Weekdays = [];
            task.MonthDays = [];
            if (!task.IntervalUnit) {
                task.IntervalUnit = 'days';
            }
            if (!task.IntervalValue || task.IntervalValue < 1) {
                task.IntervalValue = 1;
            }
            break;
        default:
            // 防御性处理
            task.Weekdays = [];
            task.MonthDays = [];
    }
}
async function createScheduleTask() {
    normalizeScheduleTask(props.webTaskConf.ScheduleTask);
    props.webTaskConf.SpecialFlag = 'check';
    console.log('创建定时任务:', props.webTaskConf.ScheduleTask);
    const confirmed = await alert_1.$alert.confirm("Save Task", "漏洞扫描过程中可能触发写入操作，导致数据库产生脏数据，甚至在特定条件下引发数据修改或删除风险，请在非生产环境或并做好数据备份后使用!", {
        type: 'error',
        confirmText: '确认'
    });
    if (confirmed) {
        emit('SaveScheduledTask');
        showScheduleModal.value = false;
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
    ...{ class: "settings-panel" },
});
/** @type {__VLS_StyleScopedClasses['settings-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "settings-card" },
});
/** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-header" },
});
/** @type {__VLS_StyleScopedClasses['card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "header-icon" },
    width: "16",
    height: "16",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
    points: "5 3 19 12 5 21 5 3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
    ...{ class: "card-title" },
});
/** @type {__VLS_StyleScopedClasses['card-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-body" },
});
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "action-row" },
});
/** @type {__VLS_StyleScopedClasses['action-row']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.webTaskConf.TaskName),
    type: "text",
    ...{ class: "form-input flex-2" },
    placeholder: "任务名称",
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['flex-2']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (props.webTaskConf.TaskRemark),
    type: "text",
    ...{ class: "form-input flex-3" },
    placeholder: "任务备注",
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['flex-3']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.emit('SaveTask');
            // @ts-ignore
            [emit,];
        } },
    ...{ class: "btn btn-success" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-success']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.emit('saveAndStartScan');
            // @ts-ignore
            [emit,];
        } },
    ...{ class: "btn btn-primary" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.showScheduleModal = true;
            // @ts-ignore
            [showScheduleModal,];
        } },
    ...{ class: "btn btn-warning" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-warning']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "settings-card" },
});
/** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-header" },
});
/** @type {__VLS_StyleScopedClasses['card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "header-icon" },
    width: "16",
    height: "16",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "12",
    cy: "12",
    r: "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
    ...{ class: "card-title" },
});
/** @type {__VLS_StyleScopedClasses['card-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-body" },
});
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-grid" },
});
/** @type {__VLS_StyleScopedClasses['form-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "select-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (props.webTaskConf.ScanPriority),
    ...{ class: "form-select" },
});
/** @type {__VLS_StyleScopedClasses['form-select']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "urgent",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "high",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "medium",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "low",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "select-chevron" },
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
/** @type {__VLS_StyleScopedClasses['select-chevron']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "6 9 12 15 18 9",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "number",
    ...{ class: "form-input" },
});
(props.webTaskConf.ScanConcurrency);
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "number",
    ...{ class: "form-input" },
});
(props.webTaskConf.RetryCount);
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    type: "number",
    ...{ class: "form-input" },
});
(props.webTaskConf.Timeout);
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "select-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
const __VLS_0 = EncodingMenu_vue_1.default;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    ...{ 'onUpdate:modelValue': {} },
    modelValue: (props.webTaskConf.PageEncoding),
    options: (props.webTaskConf.EncodingGroups),
}));
const __VLS_2 = __VLS_1({
    ...{ 'onUpdate:modelValue': {} },
    modelValue: (props.webTaskConf.PageEncoding),
    options: (props.webTaskConf.EncodingGroups),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
let __VLS_5;
const __VLS_6 = ({ 'update:modelValue': {} },
    { 'onUpdate:modelValue': (__VLS_ctx.onEncodingChange) });
var __VLS_3;
var __VLS_4;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "select-chevron" },
    width: "12",
    height: "12",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2.5",
});
/** @type {__VLS_StyleScopedClasses['select-chevron']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "6 9 12 15 18 9",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item switch-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
/** @type {__VLS_StyleScopedClasses['switch-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "modern-switch" },
});
/** @type {__VLS_StyleScopedClasses['modern-switch']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(props.webTaskConf.RefreshCookie);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "switch-slider" },
});
/** @type {__VLS_StyleScopedClasses['switch-slider']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-item switch-item" },
});
/** @type {__VLS_StyleScopedClasses['form-item']} */ ;
/** @type {__VLS_StyleScopedClasses['switch-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "modern-switch" },
});
/** @type {__VLS_StyleScopedClasses['modern-switch']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(props.webTaskConf.ISMultiNodeScan);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "switch-slider" },
});
/** @type {__VLS_StyleScopedClasses['switch-slider']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "settings-card" },
});
/** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-header" },
});
/** @type {__VLS_StyleScopedClasses['card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "header-icon" },
    width: "16",
    height: "16",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 14H9V8h2v8zm4 0h-2V8h2v8z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
    ...{ class: "card-title" },
});
/** @type {__VLS_StyleScopedClasses['card-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-body" },
});
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-grid-single" },
});
/** @type {__VLS_StyleScopedClasses['form-grid-single']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-group" },
});
/** @type {__VLS_StyleScopedClasses['form-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    value: (props.webTaskConf.GlobalCookies),
    ...{ class: "form-textarea" },
    placeholder: "Cookie: sessionid=abc123...",
});
/** @type {__VLS_StyleScopedClasses['form-textarea']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-group" },
});
/** @type {__VLS_StyleScopedClasses['form-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    value: (props.webTaskConf.DefaultCustomProtocolHeader),
    ...{ class: "form-textarea" },
    placeholder: "User-Agent: CustomAgent/1.0...",
});
/** @type {__VLS_StyleScopedClasses['form-textarea']} */ ;
if (__VLS_ctx.showScheduleModal) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showScheduleModal))
                    return;
                __VLS_ctx.showScheduleModal = false;
                // @ts-ignore
                [showScheduleModal, showScheduleModal, onEncodingChange,];
            } },
        ...{ class: "modal-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "modal-container" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-header" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h2, __VLS_intrinsics.h2)({
        ...{ class: "modal-title" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-body compact-theme" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-body']} */ ;
    /** @type {__VLS_StyleScopedClasses['compact-theme']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "settings-section mini" },
    });
    /** @type {__VLS_StyleScopedClasses['settings-section']} */ ;
    /** @type {__VLS_StyleScopedClasses['mini']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modern-radio-group mini" },
    });
    /** @type {__VLS_StyleScopedClasses['modern-radio-group']} */ ;
    /** @type {__VLS_StyleScopedClasses['mini']} */ ;
    for (const [label, key] of __VLS_vFor(({ once: '一次性', daily: '每天', weekly: '每周', monthly: '每月', interval: '间隔' }))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            key: (key),
            ...{ class: (['radio-card', { active: props.webTaskConf.ScheduleTask.Type === key }]) },
        });
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        /** @type {__VLS_StyleScopedClasses['radio-card']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            type: "radio",
            value: (key),
        });
        (props.webTaskConf.ScheduleTask.Type);
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
        (label);
        // @ts-ignore
        [];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "schedule-config-area" },
    });
    /** @type {__VLS_StyleScopedClasses['schedule-config-area']} */ ;
    if (['once', 'monthly'].includes(props.webTaskConf.ScheduleTask.Type)) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "settings-group" },
        });
        /** @type {__VLS_StyleScopedClasses['settings-group']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "group-header" },
        });
        /** @type {__VLS_StyleScopedClasses['group-header']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "compact-row" },
        });
        /** @type {__VLS_StyleScopedClasses['compact-row']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "input-unit" },
        });
        /** @type {__VLS_StyleScopedClasses['input-unit']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "unit-label" },
        });
        /** @type {__VLS_StyleScopedClasses['unit-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            type: "date",
            ...{ class: "tiny-input" },
        });
        (props.webTaskConf.ScheduleTask.StartDate);
        /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "input-unit" },
        });
        /** @type {__VLS_StyleScopedClasses['input-unit']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "unit-label" },
        });
        /** @type {__VLS_StyleScopedClasses['unit-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            type: "date",
            ...{ class: "tiny-input" },
            placeholder: (props.webTaskConf.ScheduleTask.Type === 'once' ? '' : '永久'),
        });
        (props.webTaskConf.ScheduleTask.EndDate);
        /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
    }
    if (props.webTaskConf.ScheduleTask.Type === 'weekly') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "settings-group" },
        });
        /** @type {__VLS_StyleScopedClasses['settings-group']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "group-header" },
        });
        /** @type {__VLS_StyleScopedClasses['group-header']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "week-mini-picker" },
        });
        /** @type {__VLS_StyleScopedClasses['week-mini-picker']} */ ;
        for (const [day, index] of __VLS_vFor((['一', '二', '三', '四', '五', '六', '日']))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
                key: (index),
                ...{ class: (['mini-dot', { active: props.webTaskConf.ScheduleTask.Weekdays.includes(index + 1) }]) },
            });
            /** @type {__VLS_StyleScopedClasses['active']} */ ;
            /** @type {__VLS_StyleScopedClasses['mini-dot']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
                type: "checkbox",
                value: (index + 1),
            });
            (props.webTaskConf.ScheduleTask.Weekdays);
            (day);
            // @ts-ignore
            [];
        }
    }
    if (props.webTaskConf.ScheduleTask.Type === 'monthly') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "settings-group" },
        });
        /** @type {__VLS_StyleScopedClasses['settings-group']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "group-header" },
        });
        /** @type {__VLS_StyleScopedClasses['group-header']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "nano-grid" },
        });
        /** @type {__VLS_StyleScopedClasses['nano-grid']} */ ;
        for (const [d] of __VLS_vFor((31))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.showScheduleModal))
                            return;
                        if (!(props.webTaskConf.ScheduleTask.Type === 'monthly'))
                            return;
                        __VLS_ctx.toggleMonthDay(d);
                        // @ts-ignore
                        [toggleMonthDay,];
                    } },
                key: (d),
                ...{ class: (['nano-item', { active: props.webTaskConf.ScheduleTask.MonthDays.includes(d) }]) },
            });
            /** @type {__VLS_StyleScopedClasses['active']} */ ;
            /** @type {__VLS_StyleScopedClasses['nano-item']} */ ;
            (d);
            // @ts-ignore
            [];
        }
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "settings-group no-border" },
    });
    /** @type {__VLS_StyleScopedClasses['settings-group']} */ ;
    /** @type {__VLS_StyleScopedClasses['no-border']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "group-header" },
    });
    /** @type {__VLS_StyleScopedClasses['group-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "compact-row" },
    });
    /** @type {__VLS_StyleScopedClasses['compact-row']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "input-unit flex-1" },
    });
    /** @type {__VLS_StyleScopedClasses['input-unit']} */ ;
    /** @type {__VLS_StyleScopedClasses['flex-1']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        type: "time",
        ...{ class: "tiny-input time-fix" },
    });
    (props.webTaskConf.ScheduleTask.StartTime);
    /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
    /** @type {__VLS_StyleScopedClasses['time-fix']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "to-text" },
    });
    /** @type {__VLS_StyleScopedClasses['to-text']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "input-unit flex-1" },
    });
    /** @type {__VLS_StyleScopedClasses['input-unit']} */ ;
    /** @type {__VLS_StyleScopedClasses['flex-1']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        type: "time",
        ...{ class: "tiny-input time-fix" },
    });
    (props.webTaskConf.ScheduleTask.EndTime);
    /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
    /** @type {__VLS_StyleScopedClasses['time-fix']} */ ;
    if (props.webTaskConf.ScheduleTask.Type === 'interval') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "settings-group" },
        });
        /** @type {__VLS_StyleScopedClasses['settings-group']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "group-header" },
        });
        /** @type {__VLS_StyleScopedClasses['group-header']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "compact-row" },
        });
        /** @type {__VLS_StyleScopedClasses['compact-row']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "input-unit" },
        });
        /** @type {__VLS_StyleScopedClasses['input-unit']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "unit-label" },
        });
        /** @type {__VLS_StyleScopedClasses['unit-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            type: "date",
            ...{ class: "tiny-input" },
        });
        (props.webTaskConf.ScheduleTask.StartDate);
        /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "input-unit" },
        });
        /** @type {__VLS_StyleScopedClasses['input-unit']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "unit-label" },
        });
        /** @type {__VLS_StyleScopedClasses['unit-label']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            type: "date",
            ...{ class: "tiny-input" },
            placeholder: "永久",
        });
        (props.webTaskConf.ScheduleTask.EndDate);
        /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
    }
    if (props.webTaskConf.ScheduleTask.Type === 'interval') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "settings-group" },
        });
        /** @type {__VLS_StyleScopedClasses['settings-group']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "group-header" },
        });
        /** @type {__VLS_StyleScopedClasses['group-header']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "interval-unit-tabs" },
        });
        /** @type {__VLS_StyleScopedClasses['interval-unit-tabs']} */ ;
        for (const [label, key] of __VLS_vFor(({ days: '按天', weeks: '按周', months: '按月' }))) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
                key: (key),
                ...{ class: (['interval-tab', { active: props.webTaskConf.ScheduleTask.IntervalUnit === key }]) },
            });
            /** @type {__VLS_StyleScopedClasses['active']} */ ;
            /** @type {__VLS_StyleScopedClasses['interval-tab']} */ ;
            __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
                type: "radio",
                value: (key),
            });
            (props.webTaskConf.ScheduleTask.IntervalUnit);
            (label);
            // @ts-ignore
            [];
        }
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "interval-value-row" },
        });
        /** @type {__VLS_StyleScopedClasses['interval-value-row']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "interval-prefix" },
        });
        /** @type {__VLS_StyleScopedClasses['interval-prefix']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            type: "number",
            min: "1",
            ...{ class: "tiny-input interval-num-input" },
        });
        (props.webTaskConf.ScheduleTask.IntervalValue);
        /** @type {__VLS_StyleScopedClasses['tiny-input']} */ ;
        /** @type {__VLS_StyleScopedClasses['interval-num-input']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "interval-suffix" },
        });
        /** @type {__VLS_StyleScopedClasses['interval-suffix']} */ ;
        ({ days: '天', weeks: '周', months: '月' }[props.webTaskConf.ScheduleTask.IntervalUnit]);
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-footer" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-footer']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.createScheduleTask) },
        ...{ class: "btn btn-primary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showScheduleModal))
                    return;
                __VLS_ctx.showScheduleModal = false;
                // @ts-ignore
                [showScheduleModal, createScheduleTask,];
            } },
        ...{ class: "btn btn-secondary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-secondary']} */ ;
}
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeEmits: {},
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=TaskSettings4Tab.vue.js.map