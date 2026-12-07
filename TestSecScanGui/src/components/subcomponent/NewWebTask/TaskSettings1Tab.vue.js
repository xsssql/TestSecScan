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
const alert_1 = require("@/components/js/utils/alert");
const props = defineProps();
const emit = defineEmits();
// ---- 白名单IP双向绑定 ----
const allowIPsText = (0, vue_1.computed)({
    get() {
        return (props.webTaskConf.AllowSourceIPs || []).join('\n');
    },
    set(val) {
        props.webTaskConf.AllowSourceIPs = [...new Set(val.split('\n').map((v) => v.trim()).filter((v) => v !== ''))];
    }
});
// ---- 匹配替换规则模态框 ----
const showRuleModal = (0, vue_1.ref)(false);
const ruleModalMode = (0, vue_1.ref)('add'); // 'add' | 'edit'
const ruleModalIndex = (0, vue_1.ref)(-1);
const ruleModalForm = (0, vue_1.ref)({
    Type: 0,
    SpecifyUrl: '*',
    MatchRules: '',
    ReplaceContent: '',
    MatchRulesStatus: true,
    IsRegex: false
});
// 生成 UUID
function UUID() {
    const chars = 'abcdefghijklmnopqrstuvwxyz0123456789';
    const rand = (n) => Array.from({ length: n }, () => chars[Math.floor(Math.random() * chars.length)]).join('');
    return `${rand(8)}-${rand(4)}-${rand(4)}-${rand(4)}-${rand(12)}`;
}
function openAddRuleModal() {
    ruleModalMode.value = 'add';
    ruleModalIndex.value = -1;
    ruleModalForm.value = {
        MatchRulesIde: UUID(),
        Type: 0,
        SpecifyUrl: '*',
        MatchRules: '',
        ReplaceContent: '',
        MatchRulesStatus: true,
        IsRegex: false
    };
    showRuleModal.value = true;
}
function openEditRuleModal(index) {
    ruleModalMode.value = 'edit';
    ruleModalIndex.value = index;
    const r = props.webTaskConf?.DefMatchReplacementRules[index];
    ruleModalForm.value = {
        MatchRulesIde: r.MatchRulesIde,
        Type: r.Type,
        SpecifyUrl: r.SpecifyUrl ?? '*',
        MatchRules: r.MatchRules ?? '',
        ReplaceContent: r.ReplaceContent ?? '',
        MatchRulesStatus: r.MatchRulesStatus ?? true,
        IsRegex: r.IsRegex ?? false
    };
    showRuleModal.value = true;
}
function confirmRuleModal() {
    if (!ruleModalForm.value.MatchRules) {
        alert_1.$alert.info('请输入匹配规则', '匹配规则不能为空');
        return;
    }
    const entry = {
        selected: false,
        ...ruleModalForm.value
    };
    if (ruleModalMode.value === 'add') {
        props.webTaskConf?.DefMatchReplacementRules.push(entry);
    }
    else {
        Object.assign(props.webTaskConf?.DefMatchReplacementRules[ruleModalIndex.value], entry);
    }
    showRuleModal.value = false;
}
function closeRuleModal() {
    showRuleModal.value = false;
}
// 类型文本转换
function ruleTypeText(type) {
    const map = {
        0: '请求协议头',
        1: '请求体',
        2: '请求参数名',
        3: '请求参数值',
        4: '响应头',
        5: '响应体',
        6: '第一行请求'
    };
    return map[type] ?? String(type);
}
// 计算属性：全选状态
const isAllRulesSelected = (0, vue_1.computed)(() => {
    const rules = props.webTaskConf?.DefMatchReplacementRules || [];
    return rules.length > 0 && rules.every((r) => r.selected);
});
const isAllDomainsSelected = (0, vue_1.computed)(() => props.webTaskConf?.DefDomainListBlackWhite?.length > 0 &&
    props.webTaskConf?.DefDomainListBlackWhite?.every((d) => d.isEnabled));
// 规则表格全选/取消全选
function selectAllReplaceRules(event) {
    const target = event.target;
    props.webTaskConf?.DefMatchReplacementRules?.forEach((r) => {
        r.selected = target.checked;
    });
}
// 编辑选中行
function editSelectedReplaceRule() {
    const idx = props.webTaskConf?.DefMatchReplacementRules?.findIndex((r) => r.selected);
    if (idx !== -1) {
        openEditRuleModal(idx);
    }
    else {
        alert_1.$alert.info('请先勾选要编辑的规则行', '请先勾选要编辑的规则行');
    }
}
// 删除选中行
function deleteReplaceRule() {
    const before = props.webTaskConf?.DefMatchReplacementRules?.length;
    props.webTaskConf?.DefMatchReplacementRules.splice(0, props.webTaskConf?.DefMatchReplacementRules?.length, ...props.webTaskConf?.DefMatchReplacementRules.filter((r) => !r.selected));
    if (props.webTaskConf?.DefMatchReplacementRules?.length === before) {
        alert_1.$alert.info("请先勾选要删除的规则行", '');
    }
}
async function deleteRuleAt(index) {
    const confirmed = await alert_1.$alert.confirm('确认删除', '确认删除该规则？', {
        type: 'error',
        confirmText: '立即删除'
    });
    if (confirmed) {
        props.webTaskConf?.DefMatchReplacementRules.splice(index, 1);
    }
}
async function clearReplaceRules() {
    const confirmed = await alert_1.$alert.confirm('确认清空', '确认清空所有规则？', {
        type: 'error',
        confirmText: '立即清空'
    });
    if (confirmed) {
        props.webTaskConf?.DefMatchReplacementRules?.splice(0, props.webTaskConf?.DefMatchReplacementRules?.length);
    }
}
// ---- 域名管理 ----
const newDomain = (0, vue_1.ref)({
    BlackWhiteDomain: '',
    BlackWhiteRemarks: '',
    isBlacklist: true,
    isEnabled: true,
    selected: false
});
const editingDomainIndex = (0, vue_1.ref)(-1);
let editingDomainBackup = null;
function selectAllDomains(event) {
    const target = event.target;
    props.webTaskConf?.DefDomainListBlackWhite.forEach((d) => {
        d.isEnabled = target.checked;
    });
}
function deleteSelectedDomains() {
    const before = props.webTaskConf?.DefDomainListBlackWhite?.length;
    props.webTaskConf?.DefDomainListBlackWhite.splice(0, props.webTaskConf.DefDomainListBlackWhite?.length, ...props.webTaskConf?.DefDomainListBlackWhite.filter((d) => !d.isEnabled));
    if (props.webTaskConf?.DefDomainListBlackWhite?.length === before) {
        alert_1.$alert.info("请先勾选要删除的域名行", '');
    }
}
function addDomain() {
    if (!newDomain.value.BlackWhiteDomain) {
        alert_1.$alert.info("请输入域名", '');
        return;
    }
    props.webTaskConf?.DefDomainListBlackWhite.push({
        selected: false,
        BlackWhiteDomain: newDomain.value.BlackWhiteDomain,
        BlackWhiteRemarks: newDomain.value.BlackWhiteRemarks,
        isBlacklist: newDomain.value.isBlacklist,
        isEnabled: newDomain.value.isEnabled,
        BlackWhiteIde: String(props.webTaskConf?.DefDomainListBlackWhite?.length + 1)
    });
    newDomain.value = {
        BlackWhiteDomain: '',
        BlackWhiteRemarks: '',
        isBlacklist: true,
        isEnabled: true,
        selected: false
    };
}
function startEditDomain(index) {
    if (editingDomainIndex.value !== -1 && editingDomainIndex.value !== index) {
        cancelEditDomain();
    }
    editingDomainBackup = {
        ...props.webTaskConf?.DefDomainListBlackWhite[index]
    };
    editingDomainIndex.value = index;
}
function confirmEditDomain() {
    editingDomainIndex.value = -1;
    editingDomainBackup = null;
}
function cancelEditDomain() {
    if (editingDomainIndex.value !== -1 && editingDomainBackup) {
        Object.assign(props.webTaskConf?.DefDomainListBlackWhite[editingDomainIndex.value], editingDomainBackup);
    }
    editingDomainIndex.value = -1;
    editingDomainBackup = null;
}
async function deleteDomainAt(index) {
    const confirmed = await alert_1.$alert.confirm('确认删除', '确认删除该域名？', {
        type: 'error',
        confirmText: '立即删除'
    });
    if (confirmed) {
        props.webTaskConf?.DefDomainListBlackWhite?.splice(index, 1);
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
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71",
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
    ...{ class: "form-group-horizontal" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.webTaskConf.CaptureDownProxyAddress),
    type: "text",
    ...{ class: "form-input-proxy" },
    placeholder: "http://127.0.0.1:8080 or socks5://127.0.0.1:8080",
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-input-proxy']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.webTaskConf.SecTestProxyAddress),
    type: "text",
    ...{ class: "form-input-proxy" },
    placeholder: "http://127.0.0.1:8080 or socks5://127.0.0.1:8080",
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-input-proxy']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "form-group-horizontal" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    value: (__VLS_ctx.allowIPsText),
    ...{ class: "form-textarea form-textarea-fill" },
    placeholder: "192.168.0.1/24",
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-textarea']} */ ;
/** @type {__VLS_StyleScopedClasses['form-textarea-fill']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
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
    d: "M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71",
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
    ...{ class: "listen-grid listen-row-gap" },
});
/** @type {__VLS_StyleScopedClasses['listen-grid']} */ ;
/** @type {__VLS_StyleScopedClasses['listen-row-gap']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "listen-cell-label" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-ctrl" },
});
/** @type {__VLS_StyleScopedClasses['listen-ctrl']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "select-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.webTaskConf.SelectedEngine),
    ...{ class: "form-select" },
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "",
});
for (const [ScanNode] of __VLS_vFor((__VLS_ctx.webTaskConf.ScanNodeArr))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        key: (ScanNode.NodeUUID),
        value: (ScanNode.NodeUUID),
    });
    (ScanNode.NodeName);
    (ScanNode.NodeIP);
    // @ts-ignore
    [webTaskConf, webTaskConf, webTaskConf, webTaskConf, isListening, isListening, isListening, isListening, isListening, isListening, isListening, isListening, allowIPsText,];
}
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
    ...{ class: "listen-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "listen-cell-label" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-ctrl" },
});
/** @type {__VLS_StyleScopedClasses['listen-ctrl']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "select-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.webTaskConf.ProxyMode),
    ...{ class: "form-select" },
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "auto",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "local",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "direct",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "tunnel",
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
    ...{ class: "listen-btn-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-btn-cell']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.emit('startListening');
            // @ts-ignore
            [webTaskConf, isListening, isListening, emit,];
        } },
    ...{ class: "btn" },
    ...{ class: (__VLS_ctx.isListening ? 'btn-listening-stop' : 'btn-outline-success') },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
if (__VLS_ctx.isListening) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "14",
        height: "14",
        viewBox: "0 0 24 24",
        fill: "currentColor",
        stroke: "none",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "4",
        y: "4",
        width: "16",
        height: "16",
        rx: "2",
    });
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "14",
        height: "14",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polygon)({
        points: "5 3 19 12 5 21 5 3",
    });
}
(__VLS_ctx.isListening ? '停止监听' : (__VLS_ctx.$t('TaskList.Task_Start_Listen') || '开始监听'));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-grid" },
});
/** @type {__VLS_StyleScopedClasses['listen-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "listen-cell-label" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-ctrl" },
});
/** @type {__VLS_StyleScopedClasses['listen-ctrl']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.webTaskConf.MitmProxyAuthUser),
    type: "text",
    ...{ class: "form-input" },
    placeholder: "",
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "listen-cell-label" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-ctrl" },
});
/** @type {__VLS_StyleScopedClasses['listen-ctrl']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.webTaskConf.MitmProxyAuthPass),
    type: "text",
    ...{ class: "form-input" },
    placeholder: "",
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-status-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-status-cell']} */ ;
let __VLS_0;
/** @ts-ignore @type { | typeof __VLS_components.transition | typeof __VLS_components.Transition | typeof __VLS_components.transition | typeof __VLS_components.Transition} */
transition;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    name: "status-fade",
}));
const __VLS_2 = __VLS_1({
    name: "status-fade",
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
const { default: __VLS_5 } = __VLS_3.slots;
if (__VLS_ctx.listenStatus !== null) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "listen-status-badge" },
        ...{ class: (__VLS_ctx.listenStatus ? 'status-success' : 'status-fail') },
    });
    /** @type {__VLS_StyleScopedClasses['listen-status-badge']} */ ;
    if (__VLS_ctx.listenStatus) {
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
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    (__VLS_ctx.listenMsg);
}
// @ts-ignore
[webTaskConf, webTaskConf, isListening, isListening, isListening, isListening, isListening, isListening, isListening, $t, listenStatus, listenStatus, listenStatus, listenMsg,];
var __VLS_3;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-grid" },
});
/** @type {__VLS_StyleScopedClasses['listen-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "listen-cell-label" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell-label']} */ ;
(__VLS_ctx.$t('TaskList.Task_HTTPS_Listen_Port') || '扫描节点代理端口:');
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-ctrl" },
});
/** @type {__VLS_StyleScopedClasses['listen-ctrl']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.webTaskConf.ScanNodeMitmProxyPort),
    type: "text",
    ...{ class: "form-input" },
    placeholder: "8890",
    disabled: (__VLS_ctx.isListening),
    ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-cell']} */ ;
if (!['auto', 'local'].includes(__VLS_ctx.webTaskConf.ProxyMode)) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "listen-cell-label" },
    });
    /** @type {__VLS_StyleScopedClasses['listen-cell-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "listen-ctrl" },
    });
    /** @type {__VLS_StyleScopedClasses['listen-ctrl']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        value: (__VLS_ctx.webTaskConf.ControllerProxyListenPort),
        type: "text",
        ...{ class: "form-input" },
        placeholder: "8899",
        disabled: (__VLS_ctx.isListening),
        ...{ class: ({ 'input-locked': __VLS_ctx.isListening }) },
    });
    /** @type {__VLS_StyleScopedClasses['form-input']} */ ;
    /** @type {__VLS_StyleScopedClasses['input-locked']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "listen-status-cell" },
});
/** @type {__VLS_StyleScopedClasses['listen-status-cell']} */ ;
let __VLS_6;
/** @ts-ignore @type { | typeof __VLS_components.transition | typeof __VLS_components.Transition | typeof __VLS_components.transition | typeof __VLS_components.Transition} */
transition;
// @ts-ignore
const __VLS_7 = __VLS_asFunctionalComponent1(__VLS_6, new __VLS_6({
    name: "status-fade",
}));
const __VLS_8 = __VLS_7({
    name: "status-fade",
}, ...__VLS_functionalComponentArgsRest(__VLS_7));
const { default: __VLS_11 } = __VLS_9.slots;
if (__VLS_ctx.listenStatus !== null) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "listen-status-badge" },
        ...{ class: (__VLS_ctx.listenStatus ? 'status-success' : 'status-fail') },
    });
    /** @type {__VLS_StyleScopedClasses['listen-status-badge']} */ ;
    if (__VLS_ctx.listenStatus) {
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
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    (__VLS_ctx.listenStatus ? '监听成功' : '监听失败');
}
// @ts-ignore
[webTaskConf, webTaskConf, webTaskConf, isListening, isListening, isListening, isListening, $t, listenStatus, listenStatus, listenStatus, listenStatus,];
var __VLS_9;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "16 3 21 3 21 8",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "4",
    y1: "20",
    x2: "21",
    y2: "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
    points: "21 16 21 21 16 21",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "15",
    y1: "15",
    x2: "21",
    y2: "21",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
    ...{ class: "card-title" },
});
/** @type {__VLS_StyleScopedClasses['card-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "action-buttons" },
});
/** @type {__VLS_StyleScopedClasses['action-buttons']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.openAddRuleModal) },
    ...{ class: "btn btn-outline-primary" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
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
    ...{ onClick: (__VLS_ctx.editSelectedReplaceRule) },
    ...{ class: "btn btn-outline-secondary" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-secondary']} */ ;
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
    ...{ onClick: (__VLS_ctx.deleteReplaceRule) },
    ...{ class: "btn btn-outline-danger" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-danger']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.clearReplaceRules) },
    ...{ class: "btn btn-outline-warning" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-warning']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-body" },
});
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "table-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['table-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
    ...{ class: "data-table-small" },
});
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.selectAllReplaceRules) },
    type: "checkbox",
    checked: (__VLS_ctx.isAllRulesSelected),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({});
for (const [rule, index] of __VLS_vFor((__VLS_ctx.webTaskConf.DefMatchReplacementRules))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        key: (rule.MatchRulesIde),
        ...{ class: ({ 'row-selected': rule.selected }) },
    });
    /** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onClick: () => { } },
        type: "checkbox",
    });
    (rule.selected);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    (__VLS_ctx.ruleTypeText(rule.Type));
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    (rule.SpecifyUrl || '*');
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ style: {} },
        title: (rule.MatchRules),
    });
    (rule.MatchRules);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ style: {} },
        title: (rule.ReplaceContent),
    });
    (rule.ReplaceContent);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ onClick: (...[$event]) => {
                rule.MatchRulesStatus = !rule.MatchRulesStatus;
                // @ts-ignore
                [webTaskConf, openAddRuleModal, editSelectedReplaceRule, deleteReplaceRule, clearReplaceRules, selectAllReplaceRules, isAllRulesSelected, ruleTypeText,];
            } },
        ...{ class: "badge badge-clickable" },
        ...{ class: (rule.MatchRulesStatus ? 'badge-enabled' : 'badge-disabled') },
        title: "点击切换启用/禁用",
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['badge']} */ ;
    /** @type {__VLS_StyleScopedClasses['badge-clickable']} */ ;
    (rule.MatchRulesStatus ? '启用' : '禁用');
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    (rule.IsRegex ? '正则' : '文本替换');
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
        ...{ class: "action-cell" },
    });
    /** @type {__VLS_StyleScopedClasses['action-cell']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.openEditRuleModal(index);
                // @ts-ignore
                [openEditRuleModal,];
            } },
        ...{ class: "btn-icon-action btn-edit" },
        title: "编辑",
    });
    /** @type {__VLS_StyleScopedClasses['btn-icon-action']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-edit']} */ ;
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
                __VLS_ctx.deleteRuleAt(index);
                // @ts-ignore
                [deleteRuleAt,];
            } },
        ...{ class: "btn-icon-action btn-delete" },
        title: "删除",
    });
    /** @type {__VLS_StyleScopedClasses['btn-icon-action']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-delete']} */ ;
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M9 6V4h6v2",
    });
    // @ts-ignore
    [];
}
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
    r: "10",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "4.93",
    y1: "4.93",
    x2: "19.07",
    y2: "19.07",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
    ...{ class: "card-title" },
});
/** @type {__VLS_StyleScopedClasses['card-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "rule-add-form" },
});
/** @type {__VLS_StyleScopedClasses['rule-add-form']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.newDomain.BlackWhiteDomain),
    type: "text",
    ...{ class: "form-input" },
    placeholder: "example.com",
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "form-label" },
});
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
    value: (__VLS_ctx.newDomain.BlackWhiteRemarks),
    type: "text",
    ...{ class: "form-input" },
    placeholder: "备注信息",
});
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "toggle-switch toggle-blacklist" },
});
/** @type {__VLS_StyleScopedClasses['toggle-switch']} */ ;
/** @type {__VLS_StyleScopedClasses['toggle-blacklist']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.newDomain.isBlacklist);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "toggle-track" },
});
/** @type {__VLS_StyleScopedClasses['toggle-track']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "toggle-label" },
});
/** @type {__VLS_StyleScopedClasses['toggle-label']} */ ;
(__VLS_ctx.newDomain.isBlacklist ? '黑名单' : '白名单');
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "toggle-switch toggle-status" },
});
/** @type {__VLS_StyleScopedClasses['toggle-switch']} */ ;
/** @type {__VLS_StyleScopedClasses['toggle-status']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    type: "checkbox",
});
(__VLS_ctx.newDomain.isEnabled);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "toggle-track" },
});
/** @type {__VLS_StyleScopedClasses['toggle-track']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "toggle-label" },
});
/** @type {__VLS_StyleScopedClasses['toggle-label']} */ ;
(__VLS_ctx.newDomain.isEnabled ? '启用' : '禁用');
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.addDomain) },
    ...{ class: "btn btn-outline-primary" },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-primary']} */ ;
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
    ...{ onClick: (__VLS_ctx.deleteSelectedDomains) },
    ...{ class: "btn btn-outline-danger" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-outline-danger']} */ ;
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
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "card-body" },
});
/** @type {__VLS_StyleScopedClasses['card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "table-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['table-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
    ...{ class: "data-table-small" },
});
/** @type {__VLS_StyleScopedClasses['data-table-small']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    ...{ onChange: (__VLS_ctx.selectAllDomains) },
    type: "checkbox",
    checked: (__VLS_ctx.isAllDomainsSelected),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({});
for (const [domain, index] of __VLS_vFor((__VLS_ctx.webTaskConf.DefDomainListBlackWhite))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        key: (index),
        ...{ class: ({ 'row-editing': __VLS_ctx.editingDomainIndex === index, 'row-selected': domain.isEnabled }) },
    });
    /** @type {__VLS_StyleScopedClasses['row-editing']} */ ;
    /** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onClick: () => { } },
        type: "checkbox",
    });
    (domain.isEnabled);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    (index + 1);
    if (__VLS_ctx.editingDomainIndex === index) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            value: (domain.BlackWhiteDomain),
            type: "text",
            ...{ class: "form-input form-input-sm" },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['form-input']} */ ;
        /** @type {__VLS_StyleScopedClasses['form-input-sm']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "select-wrapper select-sm" },
        });
        /** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
        /** @type {__VLS_StyleScopedClasses['select-sm']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
            value: (domain.isBlacklist),
            ...{ class: "form-select form-select-sm" },
        });
        /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
        /** @type {__VLS_StyleScopedClasses['form-select-sm']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: (true),
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: (false),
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "select-wrapper select-sm" },
        });
        /** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
        /** @type {__VLS_StyleScopedClasses['select-sm']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
            value: (domain.isEnabled),
            ...{ class: "form-select form-select-sm" },
        });
        /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
        /** @type {__VLS_StyleScopedClasses['form-select-sm']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: (true),
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: (false),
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
            value: (domain.BlackWhiteRemarks),
            type: "text",
            ...{ class: "form-input form-input-sm" },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['form-input']} */ ;
        /** @type {__VLS_StyleScopedClasses['form-input-sm']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "action-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['action-cell']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.editingDomainIndex === index))
                        return;
                    __VLS_ctx.confirmEditDomain();
                    // @ts-ignore
                    [webTaskConf, newDomain, newDomain, newDomain, newDomain, newDomain, newDomain, addDomain, deleteSelectedDomains, selectAllDomains, isAllDomainsSelected, editingDomainIndex, editingDomainIndex, confirmEditDomain,];
                } },
            ...{ class: "btn-icon-action btn-save" },
            title: "保存",
        });
        /** @type {__VLS_StyleScopedClasses['btn-icon-action']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn-save']} */ ;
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.editingDomainIndex === index))
                        return;
                    __VLS_ctx.cancelEditDomain();
                    // @ts-ignore
                    [cancelEditDomain,];
                } },
            ...{ class: "btn-icon-action btn-cancel-edit" },
            title: "取消",
        });
        /** @type {__VLS_StyleScopedClasses['btn-icon-action']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn-cancel-edit']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            width: "13",
            height: "13",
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        (domain.BlackWhiteDomain);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ onClick: (...[$event]) => {
                    if (!!(__VLS_ctx.editingDomainIndex === index))
                        return;
                    domain.isBlacklist = !domain.isBlacklist;
                    // @ts-ignore
                    [];
                } },
            ...{ class: "badge badge-clickable" },
            ...{ class: (domain.isBlacklist ? 'bg-warning' : 'bg-success') },
            title: "点击切换黑名单/白名单",
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['badge-clickable']} */ ;
        (domain.isBlacklist ? '黑名单' : '白名单');
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ onClick: (...[$event]) => {
                    if (!!(__VLS_ctx.editingDomainIndex === index))
                        return;
                    domain.isEnabled = !(domain.isEnabled !== false);
                    // @ts-ignore
                    [];
                } },
            ...{ class: "badge badge-clickable" },
            ...{ class: (domain.isEnabled !== false ? 'badge-enabled' : 'badge-disabled') },
            title: "点击切换启用/禁用",
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['badge-clickable']} */ ;
        (domain.isEnabled ? '启用' : '禁用');
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
        (domain.BlackWhiteRemarks);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "action-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['action-cell']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!!(__VLS_ctx.editingDomainIndex === index))
                        return;
                    __VLS_ctx.startEditDomain(index);
                    // @ts-ignore
                    [startEditDomain,];
                } },
            ...{ class: "btn-icon-action btn-edit" },
            title: "编辑",
        });
        /** @type {__VLS_StyleScopedClasses['btn-icon-action']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn-edit']} */ ;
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
                    if (!!(__VLS_ctx.editingDomainIndex === index))
                        return;
                    __VLS_ctx.deleteDomainAt(index);
                    // @ts-ignore
                    [deleteDomainAt,];
                } },
            ...{ class: "btn-icon-action btn-delete" },
            title: "删除",
        });
        /** @type {__VLS_StyleScopedClasses['btn-icon-action']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn-delete']} */ ;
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
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            d: "M9 6V4h6v2",
        });
    }
    // @ts-ignore
    [];
}
if (__VLS_ctx.showRuleModal) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (__VLS_ctx.closeRuleModal) },
        ...{ class: "modal-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "modal-container" },
        ...{ style: {} },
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "16",
        height: "16",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "16 3 21 3 21 8",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "4",
        y1: "20",
        x2: "21",
        y2: "3",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "21 16 21 21 16 21",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "15",
        y1: "15",
        x2: "21",
        y2: "21",
    });
    (__VLS_ctx.ruleModalMode === 'add' ? '添加匹配替换规则' : '编辑匹配替换规则');
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.closeRuleModal) },
        ...{ class: "modal-close" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-close']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "16",
        height: "16",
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-body rule-modal-body" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-body']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "rule-modal-field" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-field']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "select-wrapper rule-modal-input-full" },
    });
    /** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.ruleModalForm.Type),
        ...{ class: "form-select rule-modal-input-full" },
    });
    /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (0),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (1),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (2),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (3),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (4),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (5),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (6),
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
        ...{ class: "rule-modal-field" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-field']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "rule-modal-label-hint" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label-hint']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input, __VLS_intrinsics.input)({
        value: (__VLS_ctx.ruleModalForm.SpecifyUrl),
        type: "text",
        ...{ class: "form-input rule-modal-input-full" },
        placeholder: "* 或 https://example.com/api/*",
    });
    /** @type {__VLS_StyleScopedClasses['form-input']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "rule-modal-field" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-field']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "rule-modal-label-hint" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label-hint']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        value: (__VLS_ctx.ruleModalForm.MatchRules),
        ...{ class: "form-textarea rule-modal-textarea rule-modal-input-full" },
        placeholder: "输入匹配规则，支持正则表达式&#10;输入 * 代表匹配全部内容",
        rows: "4",
    });
    /** @type {__VLS_StyleScopedClasses['form-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "rule-modal-field" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-field']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
        value: (__VLS_ctx.ruleModalForm.ReplaceContent),
        ...{ class: "form-textarea rule-modal-textarea rule-modal-input-full" },
        placeholder: "输入替换后的内容",
        rows: "4",
    });
    /** @type {__VLS_StyleScopedClasses['form-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-textarea']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "rule-modal-bottom-row" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-bottom-row']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "rule-modal-bottom-field" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-bottom-field']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "select-wrapper rule-modal-input-full" },
    });
    /** @type {__VLS_StyleScopedClasses['select-wrapper']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.ruleModalForm.MatchRulesStatus),
        ...{ class: "form-select rule-modal-input-full" },
    });
    /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
    /** @type {__VLS_StyleScopedClasses['rule-modal-input-full']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (true),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: (false),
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
        ...{ class: "rule-modal-bottom-field" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-bottom-field']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "rule-modal-checkbox-wrap" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-checkbox-wrap']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        type: "checkbox",
    });
    (__VLS_ctx.ruleModalForm.IsRegex);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "rule-modal-checkbox-box" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-checkbox-box']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "10",
        height: "10",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "3",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "20 6 9 17 4 12",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "rule-modal-checkbox-text" },
    });
    /** @type {__VLS_StyleScopedClasses['rule-modal-checkbox-text']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-footer" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-footer']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.confirmRuleModal) },
        ...{ class: "btn btn-outline-success" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-outline-success']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "13",
        height: "13",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.polyline)({
        points: "20 6 9 17 4 12",
    });
    (__VLS_ctx.ruleModalMode === 'add' ? '添加' : '保存');
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.closeRuleModal) },
        ...{ class: "btn btn-outline-secondary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-outline-secondary']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "13",
        height: "13",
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
// @ts-ignore
[showRuleModal, closeRuleModal, closeRuleModal, closeRuleModal, ruleModalMode, ruleModalMode, ruleModalForm, ruleModalForm, ruleModalForm, ruleModalForm, ruleModalForm, ruleModalForm, confirmRuleModal,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeEmits: {},
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=TaskSettings1Tab.vue.js.map