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
const tcpBus_1 = __importDefault(require("@/components/js/utils/tcpBus"));
// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp = null;
// 响应式数据
const activeTab = (0, vue_1.ref)('dictionary');
const searchTerm = (0, vue_1.ref)('');
const searchFilter = (0, vue_1.ref)('搜索');
const selectedItems = (0, vue_1.ref)(new Set([5, 6]));
const scanMode = (0, vue_1.ref)('递归子目录');
const requestMethod = (0, vue_1.ref)('Head');
const timeout = (0, vue_1.ref)(3);
// 分页相关 - 目录
const currentDirPage = (0, vue_1.ref)(1);
const dirPageSize = (0, vue_1.ref)(10);
// 模板相关
const templateSearch = (0, vue_1.ref)('');
const templateFilter = (0, vue_1.ref)('全部');
const selectedTemplates = (0, vue_1.ref)(new Set([1, 3]));
// 分页相关 - 模板
const currentTemplatePage = (0, vue_1.ref)(1);
const templatePageSize = (0, vue_1.ref)(10);
// 状态码保留设置
const statusCodes = (0, vue_1.ref)({
    '保留200': true,
    '保留403': true,
    '保留301, 302': false,
    '500, 501': false
});
// 扫描字典设置
const scanDictionary = (0, vue_1.ref)({
    '目录[r]': true,
    '其他[0]': true,
    'PHP[0]': true,
    'JSP[0]': false,
    'Aspx/asp[0]': true
});
// 模拟的目录数据 - 扩展数据量用于分页测试
const directories = (0, vue_1.ref)([
    { id: 1, path: '/%EF', type: 'dir', status: 'Enable' },
    { id: 2, path: '/ADMIN', type: 'dir', status: 'Enable' },
    { id: 3, path: '/Admin', type: 'dir', status: 'Enable' },
    { id: 4, path: '/admin', type: 'dir', status: 'Enable' },
    { id: 5, path: '/admin%00/', type: 'dir', status: 'Enable' },
    { id: 6, path: '/Admin/', type: 'dir', status: 'Enable' },
    { id: 7, path: '/admin/', type: 'dir', status: 'Disable' },
    { id: 8, path: '/backup', type: 'dir', status: 'Enable' },
    { id: 9, path: '/config', type: 'dir', status: 'Enable' },
    { id: 10, path: '/data', type: 'dir', status: 'Enable' },
    { id: 11, path: '/files', type: 'dir', status: 'Disable' },
    { id: 12, path: '/images', type: 'dir', status: 'Enable' },
    { id: 13, path: '/logs', type: 'dir', status: 'Enable' },
    { id: 14, path: '/tmp', type: 'dir', status: 'Enable' },
    { id: 15, path: '/upload', type: 'dir', status: 'Enable' },
    { id: 16, path: '/www', type: 'dir', status: 'Enable' },
    { id: 17, path: '/api', type: 'dir', status: 'Enable' },
    { id: 18, path: '/assets', type: 'dir', status: 'Enable' },
    { id: 19, path: '/css', type: 'dir', status: 'Enable' },
    { id: 20, path: '/js', type: 'dir', status: 'Enable' },
    { id: 21, path: '/media', type: 'dir', status: 'Enable' },
    { id: 22, path: '/public', type: 'dir', status: 'Enable' },
    { id: 23, path: '/static', type: 'dir', status: 'Enable' },
    { id: 24, path: '/vendor', type: 'dir', status: 'Disable' },
    { id: 25, path: '/cache', type: 'dir', status: 'Enable' }
]);
// 模拟的模板数据 - 扩展数据量用于分页测试
const templates = (0, vue_1.ref)([
    { id: 1, name: 'Web常用目录', category: 'Web', pathCount: 1250, status: 'Enable' },
    { id: 2, name: 'API接口路径', category: 'API', pathCount: 680, status: 'Enable' },
    { id: 3, name: '管理后台路径', category: 'Admin', pathCount: 420, status: 'Enable' },
    { id: 4, name: '备份文件路径', category: 'Web', pathCount: 320, status: 'Disable' },
    { id: 5, name: '配置文件路径', category: 'Web', pathCount: 180, status: 'Enable' },
    { id: 6, name: 'CMS通用路径', category: 'Web', pathCount: 890, status: 'Enable' },
    { id: 7, name: '框架默认路径', category: 'Web', pathCount: 560, status: 'Enable' },
    { id: 8, name: '数据库管理', category: 'Admin', pathCount: 240, status: 'Enable' },
    { id: 9, name: '文件管理器', category: 'Admin', pathCount: 160, status: 'Disable' },
    { id: 10, name: 'REST API', category: 'API', pathCount: 380, status: 'Enable' },
    { id: 11, name: 'GraphQL端点', category: 'API', pathCount: 120, status: 'Enable' },
    { id: 12, name: '系统监控路径', category: 'Admin', pathCount: 95, status: 'Enable' },
    { id: 13, name: '日志文件路径', category: 'Web', pathCount: 200, status: 'Enable' },
    { id: 14, name: '缓存目录', category: 'Web', pathCount: 150, status: 'Enable' },
    { id: 15, name: 'WebAPI路径', category: 'API', pathCount: 450, status: 'Enable' }
]);
// 计算属性 - 过滤后的数据
const filteredDirectories = (0, vue_1.computed)(() => {
    if (!searchTerm.value)
        return directories.value;
    return directories.value.filter(item => item.path.toLowerCase().includes(searchTerm.value.toLowerCase()));
});
const filteredTemplates = (0, vue_1.computed)(() => {
    let result = templates.value;
    if (templateFilter.value !== '全部') {
        result = result.filter((template) => template.category === templateFilter.value);
    }
    if (templateSearch.value) {
        result = result.filter((template) => template.name.toLowerCase().includes(templateSearch.value.toLowerCase()));
    }
    return result;
});
// 分页计算属性 - 目录
const totalDirPages = (0, vue_1.computed)(() => Math.ceil(filteredDirectories.value.length / dirPageSize.value));
const paginatedDirectories = (0, vue_1.computed)(() => {
    const start = (currentDirPage.value - 1) * dirPageSize.value;
    const end = start + dirPageSize.value;
    return filteredDirectories.value.slice(start, end);
});
const visibleDirPages = (0, vue_1.computed)(() => {
    const total = totalDirPages.value;
    const current = currentDirPage.value;
    const visible = [];
    if (total <= 7) {
        for (let i = 1; i <= total; i++) {
            visible.push(i);
        }
    }
    else {
        if (current <= 4) {
            for (let i = 1; i <= 5; i++) {
                visible.push(i);
            }
        }
        else if (current >= total - 3) {
            for (let i = total - 4; i <= total; i++) {
                visible.push(i);
            }
        }
        else {
            for (let i = current - 2; i <= current + 2; i++) {
                visible.push(i);
            }
        }
    }
    return visible;
});
// 分页计算属性 - 模板
const totalTemplatePages = (0, vue_1.computed)(() => Math.ceil(filteredTemplates.value.length / templatePageSize.value));
const paginatedTemplates = (0, vue_1.computed)(() => {
    const start = (currentTemplatePage.value - 1) * templatePageSize.value;
    const end = start + templatePageSize.value;
    return filteredTemplates.value.slice(start, end);
});
const visibleTemplatePages = (0, vue_1.computed)(() => {
    const total = totalTemplatePages.value;
    const current = currentTemplatePage.value;
    const visible = [];
    if (total <= 7) {
        for (let i = 1; i <= total; i++) {
            visible.push(i);
        }
    }
    else {
        if (current <= 4) {
            for (let i = 1; i <= 5; i++) {
                visible.push(i);
            }
        }
        else if (current >= total - 3) {
            for (let i = total - 4; i <= total; i++) {
                visible.push(i);
            }
        }
        else {
            for (let i = current - 2; i <= current + 2; i++) {
                visible.push(i);
            }
        }
    }
    return visible;
});
// 选择状态计算属性
const isAllSelected = (0, vue_1.computed)(() => {
    return paginatedDirectories.value.length > 0 &&
        paginatedDirectories.value.every((item) => selectedItems.value.has(item.id));
});
const isAllTemplatesSelected = (0, vue_1.computed)(() => {
    return paginatedTemplates.value.length > 0 &&
        paginatedTemplates.value.every((template) => selectedTemplates.value.has(template.id));
});
// 分页方法 - 目录
const goToDirPage = (page) => {
    if (page >= 1 && page <= totalDirPages.value) {
        currentDirPage.value = page;
    }
};
const prevDirPage = () => {
    if (currentDirPage.value > 1) {
        currentDirPage.value--;
    }
};
const nextDirPage = () => {
    if (currentDirPage.value < totalDirPages.value) {
        currentDirPage.value++;
    }
};
const changeDirPageSize = () => {
    currentDirPage.value = 1;
};
// 分页方法 - 模板
const goToTemplatePage = (page) => {
    if (page >= 1 && page <= totalTemplatePages.value) {
        currentTemplatePage.value = page;
    }
};
const prevTemplatePage = () => {
    if (currentTemplatePage.value > 1) {
        currentTemplatePage.value--;
    }
};
const nextTemplatePage = () => {
    if (currentTemplatePage.value < totalTemplatePages.value) {
        currentTemplatePage.value++;
    }
};
const changeTemplatePageSize = () => {
    currentTemplatePage.value = 1;
};
// 选择方法
const toggleItemSelection = (id) => {
    const newSelection = new Set(selectedItems.value);
    if (newSelection.has(id)) {
        newSelection.delete(id);
    }
    else {
        newSelection.add(id);
    }
    selectedItems.value = newSelection;
};
const toggleTemplateSelection = (id) => {
    const newSelection = new Set(selectedTemplates.value);
    if (newSelection.has(id)) {
        newSelection.delete(id);
    }
    else {
        newSelection.add(id);
    }
    selectedTemplates.value = newSelection;
};
const toggleSelectAll = () => {
    if (isAllSelected.value) {
        // 取消选择当前页的所有项目
        const newSelection = new Set(selectedItems.value);
        paginatedDirectories.value.forEach((item) => {
            newSelection.delete(item.id);
        });
        selectedItems.value = newSelection;
    }
    else {
        // 选择当前页的所有项目
        const newSelection = new Set(selectedItems.value);
        paginatedDirectories.value.forEach((item) => {
            newSelection.add(item.id);
        });
        selectedItems.value = newSelection;
    }
};
const toggleSelectAllTemplates = () => {
    if (isAllTemplatesSelected.value) {
        // 取消选择当前页的所有模板
        const newSelection = new Set(selectedTemplates.value);
        paginatedTemplates.value.forEach((template) => {
            newSelection.delete(template.id);
        });
        selectedTemplates.value = newSelection;
    }
    else {
        // 选择当前页的所有模板
        const newSelection = new Set(selectedTemplates.value);
        paginatedTemplates.value.forEach((template) => {
            newSelection.add(template.id);
        });
        selectedTemplates.value = newSelection;
    }
};
// 其他方法
const searchDirectories = () => {
    console.log('搜索目录:', searchTerm.value, searchFilter.value);
    currentDirPage.value = 1; // 搜索时重置到第一页
};
const searchTemplates = () => {
    console.log('搜索模板:', templateSearch.value, templateFilter.value);
    currentTemplatePage.value = 1; // 搜索时重置到第一页
};
const refreshDirectories = () => {
    console.log('刷新目录列表');
};
const addTemplate = () => {
    console.log('新增模板');
};
const startScan = () => {
    console.log('开始扫描');
};
const stopScan = () => {
    console.log('停止扫描');
};
function path_scan_TcpOnReceiveGoData() {
    console.log('[path_scan] 监听TCP任务数据初始化');
    // 改为订阅总线，不再直接调用 window.api.onReceiveGoData
    unsubscribeTcp = tcpBus_1.default.on('path_scan', (commStr1, commStr2, commStr3, commStr4, source, data) => {
        try {
            const uint8 = new Uint8Array(data);
            const decoder = new TextDecoder('utf-8');
            // console.log('[debug_go_tcp]收到 Go 数据:', strData);
            //serverResponse.value = decoder.decode(uint8);
        }
        catch (err) {
            console.error('❌ [path_scan]handleReceivedData 异常:', err.stack); // 堆栈完整
        }
    });
}
(0, vue_1.onMounted)(() => {
    path_scan_TcpOnReceiveGoData();
});
(0, vue_1.onUnmounted)(() => {
    if (unsubscribeTcp) {
        unsubscribeTcp();
        unsubscribeTcp = null;
    }
});
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['search-input']} */ ;
/** @type {__VLS_StyleScopedClasses['table-header']} */ ;
/** @type {__VLS_StyleScopedClasses['table-body']} */ ;
/** @type {__VLS_StyleScopedClasses['table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
/** @type {__VLS_StyleScopedClasses['table-body']} */ ;
/** @type {__VLS_StyleScopedClasses['checkbox-cell']} */ ;
/** @type {__VLS_StyleScopedClasses['table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
/** @type {__VLS_StyleScopedClasses['status-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['status-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['settings-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['settings-card']} */ ;
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-success']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-warning']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['checkbox-item']} */ ;
/** @type {__VLS_StyleScopedClasses['checkbox-item']} */ ;
/** @type {__VLS_StyleScopedClasses['main-content']} */ ;
/** @type {__VLS_StyleScopedClasses['table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['table-row']} */ ;
/** @type {__VLS_StyleScopedClasses['pagination-section']} */ ;
/** @type {__VLS_StyleScopedClasses['pagination-controls']} */ ;
/** @type {__VLS_StyleScopedClasses['form-row']} */ ;
/** @type {__VLS_StyleScopedClasses['form-label']} */ ;
/** @type {__VLS_StyleScopedClasses['form-input']} */ ;
/** @type {__VLS_StyleScopedClasses['form-select']} */ ;
/** @type {__VLS_StyleScopedClasses['checkbox-grid']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "directory-scanner" },
});
/** @type {__VLS_StyleScopedClasses['directory-scanner']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
    ...{ class: "main-navigation" },
});
/** @type {__VLS_StyleScopedClasses['main-navigation']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "nav-tabs-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['nav-tabs-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'dictionary';
            // @ts-ignore
            [activeTab,];
        } },
    ...{ class: (['nav-tab', { active: __VLS_ctx.activeTab === 'dictionary' }]) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "tab-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'settings';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: (['nav-tab', { active: __VLS_ctx.activeTab === 'settings' }]) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "tab-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
    cx: "12",
    cy: "12",
    r: "3",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'template';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: (['nav-tab', { active: __VLS_ctx.activeTab === 'template' }]) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "tab-icon" },
    width: "14",
    height: "14",
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    'stroke-width': "2",
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
    x: "9",
    y: "9",
    width: "13",
    height: "13",
    rx: "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.main, __VLS_intrinsics.main)({
    ...{ class: "main-content" },
});
/** @type {__VLS_StyleScopedClasses['main-content']} */ ;
if (__VLS_ctx.activeTab === 'dictionary') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.section, __VLS_intrinsics.section)({
        ...{ class: "task-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['task-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "search-section" },
    });
    /** @type {__VLS_StyleScopedClasses['search-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "search-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['search-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.searchFilter),
        ...{ class: "search-select" },
    });
    /** @type {__VLS_StyleScopedClasses['search-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "搜索",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "目录",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "文件",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        value: (__VLS_ctx.searchTerm),
        type: "text",
        ...{ class: "search-input" },
        placeholder: "输入搜索内容...",
    });
    /** @type {__VLS_StyleScopedClasses['search-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.searchDirectories) },
        ...{ class: "btn btn-primary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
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
        ...{ onClick: (__VLS_ctx.refreshDirectories) },
        ...{ class: "btn btn-success" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-success']} */ ;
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "table-section" },
    });
    /** @type {__VLS_StyleScopedClasses['table-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "table-container" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['table-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
        ...{ class: "data-table" },
    });
    /** @type {__VLS_StyleScopedClasses['data-table']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({
        ...{ class: "table-header" },
    });
    /** @type {__VLS_StyleScopedClasses['table-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "checkbox-column" },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "checkbox-wrapper" },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-wrapper']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.toggleSelectAll) },
        type: "checkbox",
        checked: (__VLS_ctx.isAllSelected),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "column-title" },
    });
    /** @type {__VLS_StyleScopedClasses['column-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({
        ...{ class: "table-body" },
    });
    /** @type {__VLS_StyleScopedClasses['table-body']} */ ;
    for (const [item] of __VLS_vFor((__VLS_ctx.paginatedDirectories))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.activeTab === 'dictionary'))
                        return;
                    __VLS_ctx.toggleItemSelection(item.id);
                    // @ts-ignore
                    [activeTab, activeTab, searchFilter, searchTerm, searchDirectories, refreshDirectories, toggleSelectAll, isAllSelected, paginatedDirectories, toggleItemSelection,];
                } },
            key: (item.id),
            ...{ class: (['table-row', { 'row-selected': __VLS_ctx.selectedItems.has(item.id) }]) },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['table-row']} */ ;
        /** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "checkbox-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['checkbox-cell']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            ...{ onChange: (...[$event]) => {
                    if (!(__VLS_ctx.activeTab === 'dictionary'))
                        return;
                    __VLS_ctx.toggleItemSelection(item.id);
                    // @ts-ignore
                    [toggleItemSelection, selectedItems,];
                } },
            ...{ onClick: () => { } },
            type: "checkbox",
            checked: (__VLS_ctx.selectedItems.has(item.id)),
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "row-number" },
        });
        /** @type {__VLS_StyleScopedClasses['row-number']} */ ;
        (item.id);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        (item.path);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        (item.type);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: (['status-badge', item.status.toLowerCase()]) },
        });
        /** @type {__VLS_StyleScopedClasses['status-badge']} */ ;
        (item.status);
        // @ts-ignore
        [selectedItems,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-section" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-info" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-info']} */ ;
    (__VLS_ctx.filteredDirectories.length);
    (__VLS_ctx.currentDirPage);
    (__VLS_ctx.totalDirPages);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-controls" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-controls']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.activeTab === 'dictionary'))
                    return;
                __VLS_ctx.goToDirPage(1);
                // @ts-ignore
                [filteredDirectories, currentDirPage, totalDirPages, goToDirPage,];
            } },
        disabled: (__VLS_ctx.currentDirPage === 1),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.prevDirPage) },
        disabled: (__VLS_ctx.currentDirPage === 1),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "page-numbers" },
    });
    /** @type {__VLS_StyleScopedClasses['page-numbers']} */ ;
    for (const [page] of __VLS_vFor((__VLS_ctx.visibleDirPages))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.activeTab === 'dictionary'))
                        return;
                    __VLS_ctx.goToDirPage(page);
                    // @ts-ignore
                    [currentDirPage, currentDirPage, goToDirPage, prevDirPage, visibleDirPages,];
                } },
            key: (page),
            ...{ class: (['btn', 'btn-pagination', { active: page === __VLS_ctx.currentDirPage }]) },
        });
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
        (page);
        // @ts-ignore
        [currentDirPage,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.nextDirPage) },
        disabled: (__VLS_ctx.currentDirPage === __VLS_ctx.totalDirPages),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.activeTab === 'dictionary'))
                    return;
                __VLS_ctx.goToDirPage(__VLS_ctx.totalDirPages);
                // @ts-ignore
                [currentDirPage, totalDirPages, totalDirPages, goToDirPage, nextDirPage,];
            } },
        disabled: (__VLS_ctx.currentDirPage === __VLS_ctx.totalDirPages),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        ...{ onChange: (__VLS_ctx.changeDirPageSize) },
        value: (__VLS_ctx.dirPageSize),
        ...{ class: "page-size-select" },
    });
    /** @type {__VLS_StyleScopedClasses['page-size-select']} */ ;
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
}
if (__VLS_ctx.activeTab === 'settings') {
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
        width: "15",
        height: "15",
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
        ...{ class: "form-row" },
    });
    /** @type {__VLS_StyleScopedClasses['form-row']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "form-group-horizontal" },
    });
    /** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "form-label" },
    });
    /** @type {__VLS_StyleScopedClasses['form-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.scanMode),
        ...{ class: "form-select" },
    });
    /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "递归子目录",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "仅当前目录",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "深度扫描",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "form-group-horizontal" },
    });
    /** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "form-label" },
    });
    /** @type {__VLS_StyleScopedClasses['form-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.requestMethod),
        ...{ class: "form-select" },
    });
    /** @type {__VLS_StyleScopedClasses['form-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "Head",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "GET",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "POST",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "form-group-horizontal" },
    });
    /** @type {__VLS_StyleScopedClasses['form-group-horizontal']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
        ...{ class: "form-label" },
    });
    /** @type {__VLS_StyleScopedClasses['form-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        type: "number",
        ...{ class: "form-input" },
        min: "1",
        max: "60",
    });
    (__VLS_ctx.timeout);
    /** @type {__VLS_StyleScopedClasses['form-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "action-buttons" },
    });
    /** @type {__VLS_StyleScopedClasses['action-buttons']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.startScan) },
        ...{ class: "btn btn-primary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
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
        ...{ onClick: (__VLS_ctx.stopScan) },
        ...{ class: "btn btn-secondary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-secondary']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "13",
        height: "13",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
        x: "3",
        y: "3",
        width: "18",
        height: "18",
        rx: "2",
    });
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
        width: "15",
        height: "15",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "18",
        y1: "20",
        x2: "18",
        y2: "10",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "12",
        y1: "20",
        x2: "12",
        y2: "4",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.line)({
        x1: "6",
        y1: "20",
        x2: "6",
        y2: "14",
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
        ...{ class: "checkbox-grid" },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-grid']} */ ;
    for (const [checked, code] of __VLS_vFor((__VLS_ctx.statusCodes))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            key: (code),
            ...{ class: "checkbox-item" },
        });
        /** @type {__VLS_StyleScopedClasses['checkbox-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            type: "checkbox",
        });
        (__VLS_ctx.statusCodes[code]);
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
        (code);
        // @ts-ignore
        [activeTab, currentDirPage, totalDirPages, changeDirPageSize, dirPageSize, scanMode, requestMethod, timeout, startScan, stopScan, statusCodes, statusCodes,];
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
        width: "15",
        height: "15",
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        'stroke-width': "2",
    });
    /** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M4 19.5A2.5 2.5 0 0 1 6.5 17H20",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
        d: "M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z",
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
        ...{ class: "checkbox-grid" },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-grid']} */ ;
    for (const [checked, dict] of __VLS_vFor((__VLS_ctx.scanDictionary))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
            key: (dict),
            ...{ class: "checkbox-item" },
        });
        /** @type {__VLS_StyleScopedClasses['checkbox-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            type: "checkbox",
        });
        (__VLS_ctx.scanDictionary[dict]);
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
        (dict);
        // @ts-ignore
        [scanDictionary, scanDictionary,];
    }
}
if (__VLS_ctx.activeTab === 'template') {
    __VLS_asFunctionalElement1(__VLS_intrinsics.section, __VLS_intrinsics.section)({
        ...{ class: "task-panel" },
    });
    /** @type {__VLS_StyleScopedClasses['task-panel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "search-section" },
    });
    /** @type {__VLS_StyleScopedClasses['search-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "search-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['search-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        value: (__VLS_ctx.templateFilter),
        ...{ class: "search-select" },
    });
    /** @type {__VLS_StyleScopedClasses['search-select']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "全部",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "Web",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "API",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
        value: "Admin",
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        value: (__VLS_ctx.templateSearch),
        type: "text",
        ...{ class: "search-input" },
        placeholder: "搜索模板...",
    });
    /** @type {__VLS_StyleScopedClasses['search-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.searchTemplates) },
        ...{ class: "btn btn-primary" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-primary']} */ ;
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
        ...{ onClick: (__VLS_ctx.addTemplate) },
        ...{ class: "btn btn-warning" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-warning']} */ ;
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
        ...{ class: "table-section" },
    });
    /** @type {__VLS_StyleScopedClasses['table-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "table-container" },
        ...{ style: {} },
    });
    /** @type {__VLS_StyleScopedClasses['table-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
        ...{ class: "data-table" },
    });
    /** @type {__VLS_StyleScopedClasses['data-table']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({
        ...{ class: "table-header" },
    });
    /** @type {__VLS_StyleScopedClasses['table-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "checkbox-column" },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "checkbox-wrapper" },
    });
    /** @type {__VLS_StyleScopedClasses['checkbox-wrapper']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onChange: (__VLS_ctx.toggleSelectAllTemplates) },
        type: "checkbox",
        checked: (__VLS_ctx.isAllTemplatesSelected),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "column-title" },
    });
    /** @type {__VLS_StyleScopedClasses['column-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
        ...{ class: "table-column" },
    });
    /** @type {__VLS_StyleScopedClasses['table-column']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({
        ...{ class: "table-body" },
    });
    /** @type {__VLS_StyleScopedClasses['table-body']} */ ;
    for (const [template] of __VLS_vFor((__VLS_ctx.paginatedTemplates))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.activeTab === 'template'))
                        return;
                    __VLS_ctx.toggleTemplateSelection(template.id);
                    // @ts-ignore
                    [activeTab, templateFilter, templateSearch, searchTemplates, addTemplate, toggleSelectAllTemplates, isAllTemplatesSelected, paginatedTemplates, toggleTemplateSelection,];
                } },
            key: (template.id),
            ...{ class: (['table-row', { 'row-selected': __VLS_ctx.selectedTemplates.has(template.id) }]) },
            ...{ style: {} },
        });
        /** @type {__VLS_StyleScopedClasses['table-row']} */ ;
        /** @type {__VLS_StyleScopedClasses['row-selected']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "checkbox-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['checkbox-cell']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
            ...{ onChange: (...[$event]) => {
                    if (!(__VLS_ctx.activeTab === 'template'))
                        return;
                    __VLS_ctx.toggleTemplateSelection(template.id);
                    // @ts-ignore
                    [toggleTemplateSelection, selectedTemplates,];
                } },
            ...{ onClick: () => { } },
            type: "checkbox",
            checked: (__VLS_ctx.selectedTemplates.has(template.id)),
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "row-number" },
        });
        /** @type {__VLS_StyleScopedClasses['row-number']} */ ;
        (template.id);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        (template.name);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        (template.category);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        (template.pathCount);
        __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({
            ...{ class: "data-cell" },
        });
        /** @type {__VLS_StyleScopedClasses['data-cell']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: (['status-badge', template.status.toLowerCase()]) },
        });
        /** @type {__VLS_StyleScopedClasses['status-badge']} */ ;
        (template.status);
        // @ts-ignore
        [selectedTemplates,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-section" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-info" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-info']} */ ;
    (__VLS_ctx.filteredTemplates.length);
    (__VLS_ctx.currentTemplatePage);
    (__VLS_ctx.totalTemplatePages);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "pagination-controls" },
    });
    /** @type {__VLS_StyleScopedClasses['pagination-controls']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.activeTab === 'template'))
                    return;
                __VLS_ctx.goToTemplatePage(1);
                // @ts-ignore
                [filteredTemplates, currentTemplatePage, totalTemplatePages, goToTemplatePage,];
            } },
        disabled: (__VLS_ctx.currentTemplatePage === 1),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.prevTemplatePage) },
        disabled: (__VLS_ctx.currentTemplatePage === 1),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "page-numbers" },
    });
    /** @type {__VLS_StyleScopedClasses['page-numbers']} */ ;
    for (const [page] of __VLS_vFor((__VLS_ctx.visibleTemplatePages))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.activeTab === 'template'))
                        return;
                    __VLS_ctx.goToTemplatePage(page);
                    // @ts-ignore
                    [currentTemplatePage, currentTemplatePage, goToTemplatePage, prevTemplatePage, visibleTemplatePages,];
                } },
            key: (page),
            ...{ class: (['btn', 'btn-pagination', { active: page === __VLS_ctx.currentTemplatePage }]) },
        });
        /** @type {__VLS_StyleScopedClasses['active']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn']} */ ;
        /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
        (page);
        // @ts-ignore
        [currentTemplatePage,];
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.nextTemplatePage) },
        disabled: (__VLS_ctx.currentTemplatePage === __VLS_ctx.totalTemplatePages),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.activeTab === 'template'))
                    return;
                __VLS_ctx.goToTemplatePage(__VLS_ctx.totalTemplatePages);
                // @ts-ignore
                [currentTemplatePage, totalTemplatePages, totalTemplatePages, goToTemplatePage, nextTemplatePage,];
            } },
        disabled: (__VLS_ctx.currentTemplatePage === __VLS_ctx.totalTemplatePages),
        ...{ class: "btn btn-pagination" },
    });
    /** @type {__VLS_StyleScopedClasses['btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['btn-pagination']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
        ...{ onChange: (__VLS_ctx.changeTemplatePageSize) },
        value: (__VLS_ctx.templatePageSize),
        ...{ class: "page-size-select" },
    });
    /** @type {__VLS_StyleScopedClasses['page-size-select']} */ ;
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
}
// @ts-ignore
[currentTemplatePage, totalTemplatePages, changeTemplatePageSize, templatePageSize,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=PathScan.vue.js.map