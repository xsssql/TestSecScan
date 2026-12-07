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
const useHttpEditorResult_1 = require("@/components/js/useHttpEditorResult"); //请求、响应编辑框 代码高亮样式封装
const tcpBus_1 = __importDefault(require("@/components/js/utils/tcpBus")); //tcp事件总线
// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp = null;
const leftWidth = (0, vue_1.ref)('28%');
const rightWidth = (0, vue_1.ref)('72%');
const mainTab = (0, vue_1.ref)('task');
const activeTab = (0, vue_1.ref)('description');
const scanResults = (0, vue_1.ref)([]);
const expandedNodes = (0, vue_1.ref)({ ScanRoot: true });
const vulnerabilityExpanded = (0, vue_1.ref)({});
const selectedUrl = (0, vue_1.ref)(null);
const selectedUrlData = (0, vue_1.ref)({});
const selectedVulnerability = (0, vue_1.ref)(null);
const showTestData = (0, vue_1.ref)(true);
const currentRequestIndex = (0, vue_1.ref)(0);
const isSplitLayout = (0, vue_1.ref)(false);
const showDomainModal = (0, vue_1.ref)(false);
const selectedDomainInfo = (0, vue_1.ref)({ domain: '', headers: '', response: '' });
const showTemplateModal = (0, vue_1.ref)(false);
const selectedTemplate = (0, vue_1.ref)({});
const showHistoryModal = (0, vue_1.ref)(false);
const contextMenu = (0, vue_1.ref)({
    visible: false,
    x: 0,
    y: 0,
    urlData: null,
    vulnerability: null
});
const showSubmenu = (0, vue_1.ref)(false);
const isEditingRank = (0, vue_1.ref)(false);
const rankSelectRef = (0, vue_1.ref)(null);
//---------------------------编辑框高亮开始-----------------------------
const editor1Ref = (0, vue_1.ref)(null);
const editor2Ref = (0, vue_1.ref)(null);
const editorElement1 = (0, vue_1.ref)(null);
const editorElement2 = (0, vue_1.ref)(null);
const editorHeight = (0, vue_1.ref)(400);
const selectedTheme = (0, vue_1.ref)('default');
const isReadonly = (0, vue_1.ref)(false);
const message = (0, vue_1.ref)('');
const messageType = (0, vue_1.ref)('success');
let editor1, editor2;
function scan_Result_TcpOnReceiveGoData() {
    console.log('[scan_Result] 监听TCP任务数据初始化');
    // 改为订阅总线，不再直接调用 window.api.onReceiveGoData
    unsubscribeTcp = tcpBus_1.default.on('scan_Result', (commStr1, commStr2, commStr3, commStr4, source, data) => {
        try {
            const uint8 = new Uint8Array(data);
            const decoder = new TextDecoder('utf-8');
            // console.log('[debug_go_tcp]收到 Go 数据:', strData);
            //serverResponse.value = decoder.decode(uint8);
        }
        catch (err) {
            console.error('❌ [scan_Result]handleReceivedData 异常:', err.stack); // 堆栈完整
        }
    });
}
(0, vue_1.onMounted)(async () => {
    scan_Result_TcpOnReceiveGoData();
    document.addEventListener('click', hideContextMenu);
    await (0, vue_1.nextTick)();
    editor1 = (0, useHttpEditorResult_1.useHttpEditor)(editorElement1, { editorHeight: editorHeight.value, theme: selectedTheme.value });
    editor2 = (0, useHttpEditorResult_1.useHttpEditor)(editorElement2, { editorHeight: editorHeight.value, theme: selectedTheme.value });
    await editor1.createEditor();
    await editor2.createEditor();
    // 首次聚焦
    setTimeout(() => editor1.focus(), 50);
});
//卸载组件
(0, vue_1.onUnmounted)(() => {
    if (unsubscribeTcp) {
        unsubscribeTcp();
        unsubscribeTcp = null;
    }
    document.removeEventListener('click', hideContextMenu);
    editor1.destroyEditor();
    editor2.destroyEditor();
});
(0, vue_1.watch)(editorHeight, () => {
    editor1.updateHeight();
    editor2.updateHeight();
});
(0, vue_1.watch)(selectedTheme, () => {
    editor1.changeTheme();
    editor2.changeTheme();
});
// 监听布局切换
(0, vue_1.watch)(isSplitLayout, async (newValue) => {
    await (0, vue_1.nextTick)();
    // 只需要刷新编辑器显示，不移动DOM
    setTimeout(() => {
        if (editor1 && typeof editor1.refresh === 'function') {
            editor1.refresh();
        }
        if (editor2 && typeof editor2.refresh === 'function') {
            editor2.refresh();
        }
    }, 100);
});
// 操作两个编辑器的按钮方法
function clearEditors() { editor1.clear(); editor2.clear(); }
function formatEditorsJson() { editor1.format(); editor2.format(); }
function copyEditorsContent() { editor1.copyContent(); editor2.copyContent(); }
function toggleReadonly() { isReadonly.value = !isReadonly.value; editor1.toggleReadonly(); editor2.toggleReadonly(); }
function changeEditorsTheme() { editor1.changeTheme(); editor2.changeTheme(); }
function updateEditorsHeight() { editor1.updateHeight(); editor2.updateHeight(); }
//---------------------------编辑框高亮结束-----------------------------
// 漏洞等级修改历史
const rankHistory = (0, vue_1.ref)([
    {
        time: '2024-01-15 14:30:25',
        user: '张三 (zhangsan@company.com)',
        oldRank: 3,
        newRank: 2,
        reason: '经安全团队评估，该漏洞在当前环境下影响范围有限'
    },
    {
        time: '2024-01-10 09:15:10',
        user: '李四 (lisi@company.com)',
        oldRank: 2,
        newRank: 3,
        reason: '发现可被远程利用，提升为高危'
    },
    {
        time: '2024-01-05 16:45:00',
        user: '系统自动 (system)',
        oldRank: 1,
        newRank: 2,
        reason: '初始扫描发现'
    }
]);
// 任务信息
const taskInfo = (0, vue_1.ref)({
    name: 'Web安全扫描-20240101',
    startTime: '2024-01-01 10:30:00',
    endTime: '2024-01-01 12:45:00',
    duration: '2小时15分钟',
    isScheduled: true,
    engineName: 'ScanEngine-Pro',
    engineUUID: 'a1b2c3d4-e5f6-7890-abcd-ef1234567890',
    engineIP: '192.168.1.100',
    priority: '高',
    encoding: 'UTF-8',
    scanHost: 'https://example.com',
    refreshCookie: true,
    domains: ['example.com', 'another.com', 'test.com']
});
// 漏洞模板列表
const vulnTemplates = (0, vue_1.ref)([]);
const vulnTemplateSearch = (0, vue_1.ref)('');
const currentPage = (0, vue_1.ref)(1);
const pageSize = (0, vue_1.ref)(20);
// 初始化漏洞模板数据
for (let i = 1; i <= 5243; i++) {
    vulnTemplates.value.push({
        name: `漏洞模板-${i}`,
        type: ['SQL注入', 'XSS', '文件上传', 'CSRF', '命令注入'][i % 5],
        rank: (i % 3) + 1,
        enabled: i % 3 !== 0,
        cve: `CVE-2024-${1000 + i}`,
        description: '这是一个示例漏洞描述，详细说明了漏洞的原理、影响范围和可能造成的危害。攻击者可以利用此漏洞获取敏感信息或执行恶意代码。',
        fix: '1. 升级到最新版本\n2. 配置安全参数\n3. 启用防护措施\n4. 定期安全审计'
    });
}
const filteredTemplates = (0, vue_1.computed)(() => {
    if (!vulnTemplateSearch.value)
        return vulnTemplates.value;
    return vulnTemplates.value.filter(t => t.name.toLowerCase().includes(vulnTemplateSearch.value.toLowerCase()));
});
const totalPages = (0, vue_1.computed)(() => Math.ceil(filteredTemplates.value.length / pageSize.value));
const paginatedTemplates = (0, vue_1.computed)(() => {
    const start = (currentPage.value - 1) * pageSize.value;
    return filteredTemplates.value.slice(start, start + pageSize.value);
});
const totalVulnCount = (0, vue_1.computed)(() => {
    return scanResults.value.reduce((sum, r) => sum + r.vulnerabilities.reduce((s, v) => s + v.urls.length, 0), 0);
});
const vulnStats = (0, vue_1.computed)(() => {
    const stats = { high: 0, medium: 0, low: 0 };
    scanResults.value.forEach(result => {
        result.vulnerabilities.forEach(vuln => {
            const count = vuln.urls.length;
            const rank = vuln.currentRank || vuln.rank;
            if (rank === 3)
                stats.high += count;
            else if (rank === 2)
                stats.medium += count;
            else if (rank === 1)
                stats.low += count;
        });
    });
    return stats;
});
const isExpanded = (node) => expandedNodes.value[node] || false;
const isVulnerabilityExpanded = (name) => vulnerabilityExpanded.value[name] || false;
const ScanResultTreeFrameOpenShrink = (node) => {
    expandedNodes.value[node] = !expandedNodes.value[node];
};
const toggleExpand = (name) => {
    vulnerabilityExpanded.value[name] = !vulnerabilityExpanded.value[name];
};
const getRankClass = (rank) => {
    if (rank === 'ignore')
        return 'rank-ignore';
    if (rank === 'false')
        return 'rank-false';
    return { 3: 'rank-high', 2: 'rank-medium', 1: 'rank-low' }[rank] || 'rank-low';
};
const getRankLabel = (rank) => {
    if (rank === 'ignore')
        return '永久忽略';
    if (rank === 'false')
        return '误报';
    return { 3: '高危', 2: '中危', 1: '低危' }[rank] || '低危';
};
const getTotalVulnCount = (result) => {
    return result.vulnerabilities.reduce((total, vuln) => total + vuln.urls.length, 0);
};
const selectUrl = (urlData, vulnerability) => {
    selectedUrl.value = urlData;
    selectedUrlData.value = urlData;
    selectedVulnerability.value = vulnerability;
    currentRequestIndex.value = vulnerability.urls.indexOf(urlData);
    mainTab.value = 'vuln';
    activeTab.value = 'description';
};
const toggleLayout = () => {
    isSplitLayout.value = !isSplitLayout.value;
};
const showDomainDetail = (domain) => {
    const headersText = 'GET / HTTP/1.1\nHost: ' + domain + '\nUser-Agent: Mozilla/5.0\nAccept: */*\nConnection: keep-alive';
    const responseText = 'HTTP/1.1 200 OK\nServer: nginx/1.18.0\nContent-Type: text/html; charset=UTF-8\nContent-Length: 12345';
    selectedDomainInfo.value = {
        domain: domain,
        headers: headersText,
        response: responseText
    };
    showDomainModal.value = true;
};
const showTemplateDetail = (template) => {
    selectedTemplate.value = template;
    showTemplateModal.value = true;
};
const handleRankChange = () => {
    // 这里可以添加保存逻辑
    const newRank = selectedVulnerability.value.currentRank;
    const oldRank = selectedVulnerability.value.rank;
    // 添加到历史记录
    const now = new Date();
    const timeStr = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')} ${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}:${String(now.getSeconds()).padStart(2, '0')}`;
    rankHistory.value.unshift({
        time: timeStr,
        user: '当前用户 (current@company.com)',
        oldRank: oldRank,
        newRank: newRank,
        reason: '手动调整漏洞等级'
    });
    console.log('漏洞等级已修改:', { oldRank, newRank });
    isEditingRank.value = false;
};
// 开始编辑等级
const startEditRank = () => {
    isEditingRank.value = true;
    (0, vue_1.nextTick)(() => {
        if (rankSelectRef.value) {
            rankSelectRef.value.focus();
        }
    });
};
// 右键菜单相关方法
const showContextMenu = (event, urlData, vulnerability) => {
    contextMenu.value = {
        visible: true,
        x: event.clientX,
        y: event.clientY,
        urlData: urlData,
        vulnerability: vulnerability
    };
};
const hideContextMenu = () => {
    contextMenu.value.visible = false;
    showSubmenu.value = false;
};
const changeRankFromMenu = (newRank) => {
    if (!contextMenu.value.vulnerability)
        return;
    const vuln = contextMenu.value.vulnerability;
    const oldRank = vuln.currentRank || vuln.rank;
    vuln.currentRank = newRank;
    // 添加到历史记录
    const now = new Date();
    const timeStr = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')} ${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}:${String(now.getSeconds()).padStart(2, '0')}`;
    rankHistory.value.unshift({
        time: timeStr,
        user: '当前用户 (current@company.com)',
        oldRank: oldRank,
        newRank: newRank,
        reason: '通过右键菜单修改'
    });
    hideContextMenu();
    console.log('通过右键菜单修改漏洞等级:', { oldRank, newRank });
};
const jumpToVulnList = () => {
    if (contextMenu.value.vulnerability && contextMenu.value.urlData) {
        selectedUrl.value = contextMenu.value.urlData;
        selectedUrlData.value = contextMenu.value.urlData;
        selectedVulnerability.value = contextMenu.value.vulnerability;
        mainTab.value = 'vuln';
        activeTab.value = 'description';
    }
    hideContextMenu();
};
const startDrag = (event) => {
    const startX = event.clientX;
    const startLeft = parseFloat(leftWidth.value);
    const container = event.target.parentElement;
    const containerWidth = container.offsetWidth;
    const onDrag = (e) => {
        const deltaX = e.clientX - startX;
        const deltaPercent = (deltaX / containerWidth) * 100;
        const newLeft = Math.min(Math.max(startLeft + deltaPercent, 15), 60);
        leftWidth.value = newLeft + '%';
        rightWidth.value = (100 - newLeft) + '%';
    };
    const stopDrag = () => {
        document.removeEventListener('mousemove', onDrag);
        document.removeEventListener('mouseup', stopDrag);
    };
    document.addEventListener('mousemove', onDrag);
    document.addEventListener('mouseup', stopDrag);
};
const canNavigate = (0, vue_1.computed)(() => {
    return selectedVulnerability.value && selectedVulnerability.value.urls.length > 1;
});
const totalRequests = (0, vue_1.computed)(() => {
    return selectedVulnerability.value ? selectedVulnerability.value.urls.length : 0;
});
const previousRequest = () => {
    if (currentRequestIndex.value > 0) {
        currentRequestIndex.value--;
        selectedUrlData.value = selectedVulnerability.value.urls[currentRequestIndex.value];
        selectedUrl.value = selectedUrlData.value;
    }
};
const nextRequest = () => {
    if (currentRequestIndex.value < totalRequests.value - 1) {
        currentRequestIndex.value++;
        selectedUrlData.value = selectedVulnerability.value.urls[currentRequestIndex.value];
        selectedUrl.value = selectedUrlData.value;
    }
};
const prevPage = () => {
    if (currentPage.value > 1)
        currentPage.value--;
};
const nextPage = () => {
    if (currentPage.value < totalPages.value)
        currentPage.value++;
};
const addScanResult = (domain, vulnerabilityName, url, requestData, vulnerabilityRank, affectedProduct, issueDescription, fixRecommendation, responseData, cveId, cvssScore, vulnType = 'web') => {
    const urlWithoutDomain = url.replace(/^https?:\/\/[^/]+/i, '');
    const existingDomain = scanResults.value.find((result) => result.domain === domain);
    if (existingDomain) {
        const vulnerability = existingDomain.vulnerabilities.find((v) => v.name === vulnerabilityName);
        if (vulnerability) {
            if (!vulnerability.urls.find((u) => u.url === urlWithoutDomain)) {
                vulnerability.urls.push({
                    url: urlWithoutDomain,
                    requestData,
                    affectedProduct,
                    issueDescription,
                    fixRecommendation,
                    responseData,
                    cveId,
                    cvssScore
                });
            }
        }
        else {
            existingDomain.vulnerabilities.push({
                name: vulnerabilityName,
                rank: vulnerabilityRank,
                currentRank: vulnerabilityRank,
                vulnType: vulnType,
                vulID: `VUL-${Date.now()}-${Math.random().toString(36).substr(2, 9)}`,
                urls: [{
                        url: urlWithoutDomain,
                        requestData,
                        affectedProduct,
                        issueDescription,
                        fixRecommendation,
                        responseData,
                        cveId,
                        cvssScore
                    }]
            });
            vulnerabilityExpanded.value[vulnerabilityName] = true;
        }
    }
    else {
        scanResults.value.push({
            domain,
            vulnerabilities: [{
                    name: vulnerabilityName,
                    rank: vulnerabilityRank,
                    currentRank: vulnerabilityRank,
                    vulnType: vulnType,
                    vulID: `VUL-${Date.now()}-${Math.random().toString(36).substr(2, 9)}`,
                    urls: [{
                            url: urlWithoutDomain,
                            requestData,
                            affectedProduct,
                            issueDescription,
                            fixRecommendation,
                            responseData,
                            cveId,
                            cvssScore
                        }]
                }]
        });
        expandedNodes.value[domain] = true;
        vulnerabilityExpanded.value[vulnerabilityName] = true;
    }
};
// 示例数据
const reqData1 = 'GET /page1 HTTP/1.1\nHost: example.com\nUser-Agent: Mozilla/5.0\nAccept: */*';
const resData1 = 'HTTP/1.1 200 OK\nContent-Type: text/html';
const desc1 = '在登录表单中发现SQL注入漏洞，攻击者可以绕过身份验证。该漏洞存在于用户名参数中，未对特殊字符进行过滤和转义，允许攻击者通过构造恶意SQL语句来操作数据库。';
const fix1 = '1. 使用参数化查询或预编译语句\n2. 对用户输入进行严格验证和过滤\n3. 限制数据库用户权限，采用最小权限原则\n4. 部署Web应用防火墙(WAF)进行防护';
const reqData2 = 'POST /admin HTTP/1.1\nContent-Type: application/x-www-form-urlencoded\n\nusername=admin&password=123';
const resData2 = 'HTTP/1.1 302 Found\nLocation: /dashboard';
const desc2 = '管理员登录页面存在SQL注入漏洞，可导致身份验证绕过。攻击者可以通过在用户名或密码字段中注入恶意SQL代码，绕过正常的登录验证流程，直接获取管理员权限访问后台系统。';
const fix2 = '1. 立即升级框架版本到最新稳定版\n2. 使用ORM框架进行数据库操作\n3. 实施多因素认证机制\n4. 定期进行安全代码审计';
const reqData3 = 'GET /search?q=' + '<script>alert(1)<' + '/script> HTTP/1.1';
const resData3 = 'HTTP/1.1 200 OK\nContent-Type: text/html\n\n' + '<html><body>搜索结果:' + '<script>alert(1)<' + '/script></body></html>';
const desc3 = '搜索功能存在反射型XSS漏洞，搜索参数未进行HTML编码。攻击者可以构造包含恶意JavaScript代码的URL，当受害者访问该URL时，恶意代码将在受害者浏览器中执行，可能导致会话劫持、钓鱼攻击等安全问题。';
const fix3 = '1. 对所有用户输入进行HTML实体编码\n2. 实施内容安全策略(CSP)\n3. 使用HttpOnly和Secure标志保护Cookie\n4. 对输出内容进行上下文相关的编码';
const reqData4 = 'GET /files/../../etc/passwd HTTP/1.1';
const resData4 = 'HTTP/1.1 200 OK\n\nroot:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin';
const desc4 = '文件下载功能存在目录遍历漏洞，攻击者可以通过路径遍历序列(../)访问服务器上的任意文件。这可能导致敏感系统文件泄露，如配置文件、密码文件等，严重威胁系统安全。';
const fix4 = '1. 验证和规范化文件路径，禁止使用../等特殊字符\n2. 使用文件路径白名单机制\n3. 限制Web服务器进程的文件系统访问权限\n4. 实施严格的输入验证和过滤';
addScanResult('example.com', 'SQL注入', 'http://example.com/page1', reqData1, 3, 'Web应用程序 - 用户登录模块', desc1, fix1, resData1, 'CVE-2024-1234', '9.8', 'web');
addScanResult('example.com', 'SQL注入', 'https://example.com/admin', reqData2, 3, '管理后台 - 身份验证模块', desc2, fix2, resData2, 'CVE-2024-1234', '9.8', 'web');
addScanResult('example.com', '跨站脚本(XSS)', 'http://example.com/search', reqData3, 2, '搜索功能模块', desc3, fix3, resData3, 'CVE-2024-5678', '6.5', 'web');
addScanResult('another.com', '目录遍历', 'https://another.com/files', reqData4, 1, '文件下载功能', desc4, fix4, resData4, 'CVE-2024-9012', '4.3', 'host');
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['tree-node']} */ ;
/** @type {__VLS_StyleScopedClasses['node-content']} */ ;
/** @type {__VLS_StyleScopedClasses['tree-node']} */ ;
/** @type {__VLS_StyleScopedClasses['node-content']} */ ;
/** @type {__VLS_StyleScopedClasses['expand-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['node-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['node-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['node-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['resize-divider']} */ ;
/** @type {__VLS_StyleScopedClasses['resize-divider']} */ ;
/** @type {__VLS_StyleScopedClasses['divider-handle']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
/** @type {__VLS_StyleScopedClasses['main-tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['main-tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['mini-search']} */ ;
/** @type {__VLS_StyleScopedClasses['compact-card-body']} */ ;
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
/** @type {__VLS_StyleScopedClasses['priority-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['priority-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['priority-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['stat-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['stat-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['stat-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['domain-tag']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-solid']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-solid']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-solid']} */ ;
/** @type {__VLS_StyleScopedClasses['status-tag']} */ ;
/** @type {__VLS_StyleScopedClasses['status-tag']} */ ;
/** @type {__VLS_StyleScopedClasses['page-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['page-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['layout-toggle-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-high']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-medium']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-low']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-ignore']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-false']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
/** @type {__VLS_StyleScopedClasses['split-left']} */ ;
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
/** @type {__VLS_StyleScopedClasses['split-right']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-type-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-type-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select']} */ ;
/** @type {__VLS_StyleScopedClasses['history-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
/** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
/** @type {__VLS_StyleScopedClasses['tool-button-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['tool-button-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['modal-header']} */ ;
/** @type {__VLS_StyleScopedClasses['close-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['modal-section']} */ ;
/** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-high']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-medium']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-low']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-ignore']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-false']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
/** @type {__VLS_StyleScopedClasses['history-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['history-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['vulnerability-details']} */ ;
/** @type {__VLS_StyleScopedClasses['history-timeline']} */ ;
/** @type {__VLS_StyleScopedClasses['history-item']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-high']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-medium']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-low']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-ignore']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
/** @type {__VLS_StyleScopedClasses['rank-false']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "scan-result-container" },
});
/** @type {__VLS_StyleScopedClasses['scan-result-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "left-panel" },
    ...{ style: ({ width: __VLS_ctx.leftWidth }) },
});
/** @type {__VLS_StyleScopedClasses['left-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "panel-header" },
});
/** @type {__VLS_StyleScopedClasses['panel-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "header-icon" },
});
/** @type {__VLS_StyleScopedClasses['header-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
    ...{ class: "header-title" },
});
/** @type {__VLS_StyleScopedClasses['header-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tree-container" },
});
/** @type {__VLS_StyleScopedClasses['tree-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tree-root" },
});
/** @type {__VLS_StyleScopedClasses['tree-root']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.ScanResultTreeFrameOpenShrink('ScanRoot');
            // @ts-ignore
            [leftWidth, ScanResultTreeFrameOpenShrink,];
        } },
    ...{ class: "tree-node root-node" },
});
/** @type {__VLS_StyleScopedClasses['tree-node']} */ ;
/** @type {__VLS_StyleScopedClasses['root-node']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "node-content" },
});
/** @type {__VLS_StyleScopedClasses['node-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    ...{ class: "expand-icon" },
    ...{ class: ({ expanded: __VLS_ctx.isExpanded('ScanRoot') }) },
    viewBox: "0 0 20 20",
    fill: "currentColor",
});
/** @type {__VLS_StyleScopedClasses['expand-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['expanded']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    'fill-rule': "evenodd",
    d: "M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z",
    'clip-rule': "evenodd",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "node-icon root" },
});
/** @type {__VLS_StyleScopedClasses['node-icon']} */ ;
/** @type {__VLS_StyleScopedClasses['root']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "node-label" },
});
/** @type {__VLS_StyleScopedClasses['node-label']} */ ;
if (__VLS_ctx.isExpanded('ScanRoot')) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "tree-children" },
    });
    /** @type {__VLS_StyleScopedClasses['tree-children']} */ ;
    for (const [result, index] of __VLS_vFor((__VLS_ctx.scanResults))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            key: (result.domain),
            ...{ class: "domain-section" },
        });
        /** @type {__VLS_StyleScopedClasses['domain-section']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.isExpanded('ScanRoot')))
                        return;
                    __VLS_ctx.ScanResultTreeFrameOpenShrink(result.domain);
                    // @ts-ignore
                    [ScanResultTreeFrameOpenShrink, isExpanded, isExpanded, scanResults,];
                } },
            ...{ class: "tree-node domain-node" },
        });
        /** @type {__VLS_StyleScopedClasses['tree-node']} */ ;
        /** @type {__VLS_StyleScopedClasses['domain-node']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "node-content" },
        });
        /** @type {__VLS_StyleScopedClasses['node-content']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
            ...{ class: "expand-icon" },
            ...{ class: ({ expanded: __VLS_ctx.isExpanded(result.domain) }) },
            viewBox: "0 0 20 20",
            fill: "currentColor",
        });
        /** @type {__VLS_StyleScopedClasses['expand-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['expanded']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
            'fill-rule': "evenodd",
            d: "M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z",
            'clip-rule': "evenodd",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "node-icon domain" },
        });
        /** @type {__VLS_StyleScopedClasses['node-icon']} */ ;
        /** @type {__VLS_StyleScopedClasses['domain']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "node-label" },
        });
        /** @type {__VLS_StyleScopedClasses['node-label']} */ ;
        (result.domain);
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "vuln-count" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-count']} */ ;
        (__VLS_ctx.getTotalVulnCount(result));
        if (__VLS_ctx.isExpanded(result.domain)) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                ...{ class: "tree-children vulnerability-list" },
            });
            /** @type {__VLS_StyleScopedClasses['tree-children']} */ ;
            /** @type {__VLS_StyleScopedClasses['vulnerability-list']} */ ;
            for (const [vulnerability] of __VLS_vFor((result.vulnerabilities))) {
                __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                    key: (vulnerability.name),
                    ...{ class: "vulnerability-section" },
                });
                /** @type {__VLS_StyleScopedClasses['vulnerability-section']} */ ;
                __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                    ...{ onClick: (...[$event]) => {
                            if (!(__VLS_ctx.isExpanded('ScanRoot')))
                                return;
                            if (!(__VLS_ctx.isExpanded(result.domain)))
                                return;
                            __VLS_ctx.toggleExpand(vulnerability.name);
                            // @ts-ignore
                            [isExpanded, isExpanded, getTotalVulnCount, toggleExpand,];
                        } },
                    ...{ class: "tree-node vulnerability-node" },
                });
                /** @type {__VLS_StyleScopedClasses['tree-node']} */ ;
                /** @type {__VLS_StyleScopedClasses['vulnerability-node']} */ ;
                __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                    ...{ class: "node-content" },
                });
                /** @type {__VLS_StyleScopedClasses['node-content']} */ ;
                __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
                    ...{ class: "expand-icon" },
                    ...{ class: ({ expanded: __VLS_ctx.isVulnerabilityExpanded(vulnerability.name) }) },
                    viewBox: "0 0 20 20",
                    fill: "currentColor",
                });
                /** @type {__VLS_StyleScopedClasses['expand-icon']} */ ;
                /** @type {__VLS_StyleScopedClasses['expanded']} */ ;
                __VLS_asFunctionalElement1(__VLS_intrinsics.path)({
                    'fill-rule': "evenodd",
                    d: "M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z",
                    'clip-rule': "evenodd",
                });
                __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                    ...{ class: "vuln-badge" },
                    ...{ class: (__VLS_ctx.getRankClass(vulnerability.currentRank || vulnerability.rank)) },
                });
                /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
                (__VLS_ctx.getRankLabel(vulnerability.currentRank || vulnerability.rank));
                __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                    ...{ class: "node-label" },
                });
                /** @type {__VLS_StyleScopedClasses['node-label']} */ ;
                (vulnerability.name);
                __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                    ...{ class: "url-count" },
                });
                /** @type {__VLS_StyleScopedClasses['url-count']} */ ;
                (vulnerability.urls.length);
                if (__VLS_ctx.isVulnerabilityExpanded(vulnerability.name)) {
                    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                        ...{ class: "tree-children url-list" },
                    });
                    /** @type {__VLS_StyleScopedClasses['tree-children']} */ ;
                    /** @type {__VLS_StyleScopedClasses['url-list']} */ ;
                    for (const [urlData, urlIndex] of __VLS_vFor((vulnerability.urls))) {
                        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                            ...{ onClick: (...[$event]) => {
                                    if (!(__VLS_ctx.isExpanded('ScanRoot')))
                                        return;
                                    if (!(__VLS_ctx.isExpanded(result.domain)))
                                        return;
                                    if (!(__VLS_ctx.isVulnerabilityExpanded(vulnerability.name)))
                                        return;
                                    __VLS_ctx.selectUrl(urlData, vulnerability);
                                    // @ts-ignore
                                    [isVulnerabilityExpanded, isVulnerabilityExpanded, getRankClass, getRankLabel, selectUrl,];
                                } },
                            ...{ onContextmenu: (...[$event]) => {
                                    if (!(__VLS_ctx.isExpanded('ScanRoot')))
                                        return;
                                    if (!(__VLS_ctx.isExpanded(result.domain)))
                                        return;
                                    if (!(__VLS_ctx.isVulnerabilityExpanded(vulnerability.name)))
                                        return;
                                    __VLS_ctx.showContextMenu($event, urlData, vulnerability);
                                    // @ts-ignore
                                    [showContextMenu,];
                                } },
                            key: (urlIndex),
                            ...{ class: "tree-node url-node" },
                            ...{ class: ({ active: __VLS_ctx.selectedUrl === urlData }) },
                        });
                        /** @type {__VLS_StyleScopedClasses['tree-node']} */ ;
                        /** @type {__VLS_StyleScopedClasses['url-node']} */ ;
                        /** @type {__VLS_StyleScopedClasses['active']} */ ;
                        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                            ...{ class: "node-content" },
                        });
                        /** @type {__VLS_StyleScopedClasses['node-content']} */ ;
                        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                            ...{ class: "node-icon url" },
                        });
                        /** @type {__VLS_StyleScopedClasses['node-icon']} */ ;
                        /** @type {__VLS_StyleScopedClasses['url']} */ ;
                        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
                            ...{ class: "node-label url-text" },
                            title: (urlData.url),
                        });
                        /** @type {__VLS_StyleScopedClasses['node-label']} */ ;
                        /** @type {__VLS_StyleScopedClasses['url-text']} */ ;
                        (urlData.url);
                        // @ts-ignore
                        [selectedUrl,];
                    }
                }
                // @ts-ignore
                [];
            }
        }
        // @ts-ignore
        [];
    }
}
if (__VLS_ctx.contextMenu.visible) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "context-menu" },
        ...{ style: ({ left: __VLS_ctx.contextMenu.x + 'px', top: __VLS_ctx.contextMenu.y + 'px' }) },
    });
    /** @type {__VLS_StyleScopedClasses['context-menu']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onMouseenter: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.visible))
                    return;
                __VLS_ctx.showSubmenu = true;
                // @ts-ignore
                [contextMenu, contextMenu, contextMenu, showSubmenu,];
            } },
        ...{ onMouseleave: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.visible))
                    return;
                __VLS_ctx.showSubmenu = false;
                // @ts-ignore
                [showSubmenu,];
            } },
        ...{ class: "context-menu-item context-menu-parent" },
    });
    /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
    /** @type {__VLS_StyleScopedClasses['context-menu-parent']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "submenu-arrow" },
    });
    /** @type {__VLS_StyleScopedClasses['submenu-arrow']} */ ;
    if (__VLS_ctx.showSubmenu) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "context-submenu" },
        });
        /** @type {__VLS_StyleScopedClasses['context-submenu']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.visible))
                        return;
                    if (!(__VLS_ctx.showSubmenu))
                        return;
                    __VLS_ctx.changeRankFromMenu(3);
                    // @ts-ignore
                    [showSubmenu, changeRankFromMenu,];
                } },
            ...{ class: "context-menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-badge rank-high" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['rank-high']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.visible))
                        return;
                    if (!(__VLS_ctx.showSubmenu))
                        return;
                    __VLS_ctx.changeRankFromMenu(2);
                    // @ts-ignore
                    [changeRankFromMenu,];
                } },
            ...{ class: "context-menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-badge rank-medium" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['rank-medium']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.visible))
                        return;
                    if (!(__VLS_ctx.showSubmenu))
                        return;
                    __VLS_ctx.changeRankFromMenu(1);
                    // @ts-ignore
                    [changeRankFromMenu,];
                } },
            ...{ class: "context-menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-badge rank-low" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['rank-low']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.visible))
                        return;
                    if (!(__VLS_ctx.showSubmenu))
                        return;
                    __VLS_ctx.changeRankFromMenu('false');
                    // @ts-ignore
                    [changeRankFromMenu,];
                } },
            ...{ class: "context-menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-badge rank-false" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['rank-false']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.visible))
                        return;
                    if (!(__VLS_ctx.showSubmenu))
                        return;
                    __VLS_ctx.changeRankFromMenu('ignore');
                    // @ts-ignore
                    [changeRankFromMenu,];
                } },
            ...{ class: "context-menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "vuln-badge rank-ignore" },
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge']} */ ;
        /** @type {__VLS_StyleScopedClasses['rank-ignore']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "context-menu-divider" },
    });
    /** @type {__VLS_StyleScopedClasses['context-menu-divider']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (__VLS_ctx.jumpToVulnList) },
        ...{ class: "context-menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['context-menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "context-menu-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['context-menu-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.startDrag) },
    ...{ class: "resize-divider" },
});
/** @type {__VLS_StyleScopedClasses['resize-divider']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "divider-handle" },
});
/** @type {__VLS_StyleScopedClasses['divider-handle']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "right-panel" },
    ...{ style: ({ width: __VLS_ctx.rightWidth }) },
});
/** @type {__VLS_StyleScopedClasses['right-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
    ...{ class: "main-tabs" },
});
/** @type {__VLS_StyleScopedClasses['main-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.mainTab = 'task';
            // @ts-ignore
            [jumpToVulnList, startDrag, rightWidth, mainTab,];
        } },
    ...{ class: "main-tab-button" },
    ...{ class: ({ active: __VLS_ctx.mainTab === 'task' }) },
});
/** @type {__VLS_StyleScopedClasses['main-tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-label" },
});
/** @type {__VLS_StyleScopedClasses['tab-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.mainTab = 'vuln';
            // @ts-ignore
            [mainTab, mainTab,];
        } },
    ...{ class: "main-tab-button" },
    ...{ class: ({ active: __VLS_ctx.mainTab === 'vuln' }) },
});
/** @type {__VLS_StyleScopedClasses['main-tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-label" },
});
/** @type {__VLS_StyleScopedClasses['tab-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "task-detail-container" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.mainTab === 'task') }, null, null);
/** @type {__VLS_StyleScopedClasses['task-detail-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card" },
});
/** @type {__VLS_StyleScopedClasses['compact-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-header" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-body" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-grid-fixed" },
});
/** @type {__VLS_StyleScopedClasses['info-grid-fixed']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.name);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.startTime);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.endTime);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.duration);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.isScheduled ? '是' : '否');
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "priority-badge" },
    ...{ class: ('priority-' + __VLS_ctx.taskInfo.priority) },
});
/** @type {__VLS_StyleScopedClasses['priority-badge']} */ ;
(__VLS_ctx.taskInfo.priority);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.encoding);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.refreshCookie ? '开启' : '关闭');
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.scanHost);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card" },
});
/** @type {__VLS_StyleScopedClasses['compact-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-header" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-body" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-grid-fixed" },
});
/** @type {__VLS_StyleScopedClasses['info-grid-fixed']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.engineName);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.engineUUID);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "value readonly-box text-truncate" },
});
/** @type {__VLS_StyleScopedClasses['value']} */ ;
/** @type {__VLS_StyleScopedClasses['readonly-box']} */ ;
/** @type {__VLS_StyleScopedClasses['text-truncate']} */ ;
(__VLS_ctx.taskInfo.engineIP);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "info-item info-item-full" },
});
/** @type {__VLS_StyleScopedClasses['info-item']} */ ;
/** @type {__VLS_StyleScopedClasses['info-item-full']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "label" },
});
/** @type {__VLS_StyleScopedClasses['label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-stats-inline" },
});
/** @type {__VLS_StyleScopedClasses['vuln-stats-inline']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "total-count" },
});
/** @type {__VLS_StyleScopedClasses['total-count']} */ ;
(__VLS_ctx.totalVulnCount);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "stat-badge high" },
});
/** @type {__VLS_StyleScopedClasses['stat-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['high']} */ ;
(__VLS_ctx.vulnStats.high);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "stat-badge medium" },
});
/** @type {__VLS_StyleScopedClasses['stat-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['medium']} */ ;
(__VLS_ctx.vulnStats.medium);
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "stat-badge low" },
});
/** @type {__VLS_StyleScopedClasses['stat-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['low']} */ ;
(__VLS_ctx.vulnStats.low);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card" },
});
/** @type {__VLS_StyleScopedClasses['compact-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-header" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-body" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-body']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "domain-tags" },
});
/** @type {__VLS_StyleScopedClasses['domain-tags']} */ ;
for (const [domain] of __VLS_vFor((__VLS_ctx.taskInfo.domains))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.showDomainDetail(domain);
                // @ts-ignore
                [mainTab, mainTab, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, taskInfo, totalVulnCount, vulnStats, vulnStats, vulnStats, showDomainDetail,];
            } },
        key: (domain),
        ...{ class: "domain-tag" },
    });
    /** @type {__VLS_StyleScopedClasses['domain-tag']} */ ;
    (domain);
    // @ts-ignore
    [];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card" },
});
/** @type {__VLS_StyleScopedClasses['compact-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-header" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "header-actions" },
});
/** @type {__VLS_StyleScopedClasses['header-actions']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    value: (__VLS_ctx.vulnTemplateSearch),
    type: "text",
    ...{ class: "mini-search" },
    placeholder: "搜索漏洞...",
});
/** @type {__VLS_StyleScopedClasses['mini-search']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "count-info" },
});
/** @type {__VLS_StyleScopedClasses['count-info']} */ ;
(__VLS_ctx.filteredTemplates.length);
(__VLS_ctx.vulnTemplates.length);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "compact-card-body no-padding" },
});
/** @type {__VLS_StyleScopedClasses['compact-card-body']} */ ;
/** @type {__VLS_StyleScopedClasses['no-padding']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "table-container" },
});
/** @type {__VLS_StyleScopedClasses['table-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.table, __VLS_intrinsics.table)({
    ...{ class: "data-table" },
});
/** @type {__VLS_StyleScopedClasses['data-table']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.thead, __VLS_intrinsics.thead)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.th, __VLS_intrinsics.th)({
    ...{ style: {} },
});
__VLS_asFunctionalElement1(__VLS_intrinsics.tbody, __VLS_intrinsics.tbody)({});
for (const [template, index] of __VLS_vFor((__VLS_ctx.paginatedTemplates))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.tr, __VLS_intrinsics.tr)({
        ...{ onDblclick: (...[$event]) => {
                __VLS_ctx.showTemplateDetail(template);
                // @ts-ignore
                [vulnTemplateSearch, filteredTemplates, vulnTemplates, paginatedTemplates, showTemplateDetail,];
            } },
        key: (index),
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    ((__VLS_ctx.currentPage - 1) * __VLS_ctx.pageSize + index + 1);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    (template.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    (template.type);
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "rank-badge-solid" },
        ...{ class: ('rank-' + template.rank) },
    });
    /** @type {__VLS_StyleScopedClasses['rank-badge-solid']} */ ;
    (__VLS_ctx.getRankLabel(template.rank));
    __VLS_asFunctionalElement1(__VLS_intrinsics.td, __VLS_intrinsics.td)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "status-tag" },
        ...{ class: (template.enabled ? 'enabled' : 'disabled') },
    });
    /** @type {__VLS_StyleScopedClasses['status-tag']} */ ;
    (template.enabled ? '已启用' : '已禁用');
    // @ts-ignore
    [getRankLabel, currentPage, pageSize,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "pagination" },
});
/** @type {__VLS_StyleScopedClasses['pagination']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.prevPage) },
    disabled: (__VLS_ctx.currentPage === 1),
    ...{ class: "page-btn" },
});
/** @type {__VLS_StyleScopedClasses['page-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "page-info" },
});
/** @type {__VLS_StyleScopedClasses['page-info']} */ ;
(__VLS_ctx.currentPage);
(__VLS_ctx.totalPages);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.nextPage) },
    disabled: (__VLS_ctx.currentPage === __VLS_ctx.totalPages),
    ...{ class: "page-btn" },
});
/** @type {__VLS_StyleScopedClasses['page-btn']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.pageSize),
    ...{ class: "page-size-select" },
});
/** @type {__VLS_StyleScopedClasses['page-size-select']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (10),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (20),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (50),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: (100),
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "vuln-detail-container" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.mainTab === 'vuln') }, null, null);
/** @type {__VLS_StyleScopedClasses['vuln-detail-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.nav, __VLS_intrinsics.nav)({
    ...{ class: "detail-tabs" },
});
/** @type {__VLS_StyleScopedClasses['detail-tabs']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'description';
            // @ts-ignore
            [mainTab, currentPage, currentPage, currentPage, pageSize, prevPage, totalPages, totalPages, nextPage, activeTab,];
        } },
    ...{ class: "tab-button" },
    ...{ class: ({ active: __VLS_ctx.activeTab === 'description' }) },
});
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-label" },
});
/** @type {__VLS_StyleScopedClasses['tab-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'request';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: "tab-button" },
    ...{ class: ({ active: __VLS_ctx.activeTab === 'request' }) },
});
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-label" },
});
/** @type {__VLS_StyleScopedClasses['tab-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeTab = 'response';
            // @ts-ignore
            [activeTab, activeTab,];
        } },
    ...{ class: "tab-button" },
    ...{ class: ({ active: __VLS_ctx.activeTab === 'response' }) },
});
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "tab-label" },
});
/** @type {__VLS_StyleScopedClasses['tab-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.toggleLayout) },
    ...{ class: "layout-toggle-btn" },
    title: "切换布局",
});
/** @type {__VLS_StyleScopedClasses['layout-toggle-btn']} */ ;
if (__VLS_ctx.isSplitLayout) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "detail-content" },
    ...{ class: ({ 'split-mode': __VLS_ctx.isSplitLayout }) },
});
/** @type {__VLS_StyleScopedClasses['detail-content']} */ ;
/** @type {__VLS_StyleScopedClasses['split-mode']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "content-panel description-panel" },
    ...{ class: ({ 'hidden-in-split': __VLS_ctx.isSplitLayout }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'description') }, null, null);
/** @type {__VLS_StyleScopedClasses['content-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['description-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['hidden-in-split']} */ ;
if (__VLS_ctx.selectedVulnerability) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vulnerability-details" },
    });
    /** @type {__VLS_StyleScopedClasses['vulnerability-details']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-header-compact" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-header-compact']} */ ;
    if (!__VLS_ctx.isEditingRank) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ onDblclick: (__VLS_ctx.startEditRank) },
            ...{ class: "vuln-badge-solid-large" },
            ...{ class: (__VLS_ctx.getRankClass(__VLS_ctx.selectedVulnerability.currentRank || __VLS_ctx.selectedVulnerability.rank)) },
            title: "双击修改等级",
        });
        /** @type {__VLS_StyleScopedClasses['vuln-badge-solid-large']} */ ;
        (__VLS_ctx.getRankLabel(__VLS_ctx.selectedVulnerability.currentRank || __VLS_ctx.selectedVulnerability.rank));
    }
    else {
        __VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
            ...{ onChange: (__VLS_ctx.handleRankChange) },
            ...{ onBlur: (...[$event]) => {
                    if (!(__VLS_ctx.selectedVulnerability))
                        return;
                    if (!!(!__VLS_ctx.isEditingRank))
                        return;
                    __VLS_ctx.isEditingRank = false;
                    // @ts-ignore
                    [getRankClass, getRankLabel, activeTab, activeTab, toggleLayout, isSplitLayout, isSplitLayout, isSplitLayout, selectedVulnerability, selectedVulnerability, selectedVulnerability, selectedVulnerability, selectedVulnerability, isEditingRank, isEditingRank, startEditRank, handleRankChange,];
                } },
            value: (__VLS_ctx.selectedVulnerability.currentRank),
            ...{ class: "rank-select-dropdown" },
            ...{ class: (__VLS_ctx.getRankClass(__VLS_ctx.selectedVulnerability.currentRank || __VLS_ctx.selectedVulnerability.rank)) },
            ref: "rankSelectRef",
        });
        /** @type {__VLS_StyleScopedClasses['rank-select-dropdown']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "3",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "2",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "1",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "false",
        });
        __VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
            value: "ignore",
        });
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.h2, __VLS_intrinsics.h2)({
        ...{ class: "vuln-title" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-title']} */ ;
    (__VLS_ctx.selectedVulnerability.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.selectedVulnerability))
                    return;
                __VLS_ctx.showHistoryModal = true;
                // @ts-ignore
                [getRankClass, selectedVulnerability, selectedVulnerability, selectedVulnerability, selectedVulnerability, showHistoryModal,];
            } },
        ...{ class: "history-btn" },
        title: "查看修改历史",
    });
    /** @type {__VLS_StyleScopedClasses['history-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "vuln-meta-info" },
    });
    /** @type {__VLS_StyleScopedClasses['vuln-meta-info']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "meta-item" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "meta-label" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "meta-value readonly-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-value']} */ ;
    /** @type {__VLS_StyleScopedClasses['readonly-inline']} */ ;
    (__VLS_ctx.selectedVulnerability.vulID || 'N/A');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "meta-item" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "meta-label" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "meta-value readonly-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-value']} */ ;
    /** @type {__VLS_StyleScopedClasses['readonly-inline']} */ ;
    (__VLS_ctx.selectedUrlData.cveId || 'N/A');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "meta-item" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "meta-label" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "meta-value readonly-inline" },
    });
    /** @type {__VLS_StyleScopedClasses['meta-value']} */ ;
    /** @type {__VLS_StyleScopedClasses['readonly-inline']} */ ;
    (__VLS_ctx.selectedUrlData.cvssScore || 'N/A');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "info-section" },
    });
    /** @type {__VLS_StyleScopedClasses['info-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
        ...{ class: "section-title-elegant" },
    });
    /** @type {__VLS_StyleScopedClasses['section-title-elegant']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "title-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['title-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "section-content-elegant" },
    });
    /** @type {__VLS_StyleScopedClasses['section-content-elegant']} */ ;
    (__VLS_ctx.selectedUrlData.affectedProduct || '暂无数据');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "info-section" },
    });
    /** @type {__VLS_StyleScopedClasses['info-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
        ...{ class: "section-title-elegant" },
    });
    /** @type {__VLS_StyleScopedClasses['section-title-elegant']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "title-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['title-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "section-content-elegant" },
    });
    /** @type {__VLS_StyleScopedClasses['section-content-elegant']} */ ;
    (__VLS_ctx.selectedUrlData.issueDescription || '暂无数据');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "info-section" },
    });
    /** @type {__VLS_StyleScopedClasses['info-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({
        ...{ class: "section-title-elegant" },
    });
    /** @type {__VLS_StyleScopedClasses['section-title-elegant']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "title-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['title-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "section-content-elegant" },
    });
    /** @type {__VLS_StyleScopedClasses['section-content-elegant']} */ ;
    (__VLS_ctx.selectedUrlData.fixRecommendation || '暂无数据');
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "empty-state" },
    });
    /** @type {__VLS_StyleScopedClasses['empty-state']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "empty-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['empty-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.p, __VLS_intrinsics.p)({
        ...{ class: "empty-text" },
    });
    /** @type {__VLS_StyleScopedClasses['empty-text']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "content-panel request-panel" },
    ...{ class: ({ 'split-left': __VLS_ctx.isSplitLayout }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: ((__VLS_ctx.activeTab === 'request' && !__VLS_ctx.isSplitLayout) || __VLS_ctx.isSplitLayout) }, null, null);
/** @type {__VLS_StyleScopedClasses['content-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['request-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['split-left']} */ ;
if (__VLS_ctx.isSplitLayout) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "split-header" },
    });
    /** @type {__VLS_StyleScopedClasses['split-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "split-title" },
    });
    /** @type {__VLS_StyleScopedClasses['split-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "request-toolbar-mini" },
    });
    /** @type {__VLS_StyleScopedClasses['request-toolbar-mini']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.previousRequest) },
        ...{ class: "tool-button-mini" },
        disabled: (!__VLS_ctx.canNavigate),
    });
    /** @type {__VLS_StyleScopedClasses['tool-button-mini']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "request-counter-mini" },
    });
    /** @type {__VLS_StyleScopedClasses['request-counter-mini']} */ ;
    (__VLS_ctx.currentRequestIndex + 1);
    (__VLS_ctx.totalRequests);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.nextRequest) },
        ...{ class: "tool-button-mini" },
        disabled: (!__VLS_ctx.canNavigate),
    });
    /** @type {__VLS_StyleScopedClasses['tool-button-mini']} */ ;
}
else {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "request-toolbar" },
    });
    /** @type {__VLS_StyleScopedClasses['request-toolbar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.previousRequest) },
        ...{ class: "tool-button" },
        disabled: (!__VLS_ctx.canNavigate),
    });
    /** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "request-counter" },
    });
    /** @type {__VLS_StyleScopedClasses['request-counter']} */ ;
    (__VLS_ctx.currentRequestIndex + 1);
    (__VLS_ctx.totalRequests);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.nextRequest) },
        ...{ class: "tool-button" },
        disabled: (!__VLS_ctx.canNavigate),
    });
    /** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "toolbar-divider" },
    });
    /** @type {__VLS_StyleScopedClasses['toolbar-divider']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!!(__VLS_ctx.isSplitLayout))
                    return;
                __VLS_ctx.showTestData = true;
                // @ts-ignore
                [activeTab, isSplitLayout, isSplitLayout, isSplitLayout, isSplitLayout, selectedVulnerability, selectedUrlData, selectedUrlData, selectedUrlData, selectedUrlData, selectedUrlData, previousRequest, previousRequest, canNavigate, canNavigate, canNavigate, canNavigate, currentRequestIndex, currentRequestIndex, totalRequests, totalRequests, nextRequest, nextRequest, showTestData,];
            } },
        ...{ class: "tool-button" },
        ...{ class: ({ active: __VLS_ctx.showTestData }) },
    });
    /** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
    /** @type {__VLS_StyleScopedClasses['active']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!!(__VLS_ctx.isSplitLayout))
                    return;
                __VLS_ctx.showTestData = false;
                // @ts-ignore
                [showTestData, showTestData,];
            } },
        ...{ class: "tool-button" },
        ...{ class: ({ active: !__VLS_ctx.showTestData }) },
    });
    /** @type {__VLS_StyleScopedClasses['tool-button']} */ ;
    /** @type {__VLS_StyleScopedClasses['active']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "editorElement1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "content-panel response-panel" },
    ...{ class: ({ 'split-right': __VLS_ctx.isSplitLayout }) },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: ((__VLS_ctx.activeTab === 'response' && !__VLS_ctx.isSplitLayout) || __VLS_ctx.isSplitLayout) }, null, null);
/** @type {__VLS_StyleScopedClasses['content-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['response-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['split-right']} */ ;
if (__VLS_ctx.isSplitLayout) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "split-header" },
    });
    /** @type {__VLS_StyleScopedClasses['split-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "split-title" },
    });
    /** @type {__VLS_StyleScopedClasses['split-title']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "editorElement2",
});
if (__VLS_ctx.showHistoryModal) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showHistoryModal))
                    return;
                __VLS_ctx.showHistoryModal = false;
                // @ts-ignore
                [activeTab, isSplitLayout, isSplitLayout, isSplitLayout, isSplitLayout, showHistoryModal, showHistoryModal, showTestData,];
            } },
        ...{ class: "modal-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "modal-content modal-content-wide" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-content']} */ ;
    /** @type {__VLS_StyleScopedClasses['modal-content-wide']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-header" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showHistoryModal))
                    return;
                __VLS_ctx.showHistoryModal = false;
                // @ts-ignore
                [showHistoryModal,];
            } },
        ...{ class: "close-btn" },
    });
    /** @type {__VLS_StyleScopedClasses['close-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-body" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "history-timeline" },
    });
    /** @type {__VLS_StyleScopedClasses['history-timeline']} */ ;
    for (const [record, index] of __VLS_vFor((__VLS_ctx.rankHistory))) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            key: (index),
            ...{ class: "history-item" },
        });
        /** @type {__VLS_StyleScopedClasses['history-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "history-time" },
        });
        /** @type {__VLS_StyleScopedClasses['history-time']} */ ;
        (record.time);
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "history-dot" },
        });
        /** @type {__VLS_StyleScopedClasses['history-dot']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "history-content" },
        });
        /** @type {__VLS_StyleScopedClasses['history-content']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "history-user" },
        });
        /** @type {__VLS_StyleScopedClasses['history-user']} */ ;
        (record.user);
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "history-change" },
        });
        /** @type {__VLS_StyleScopedClasses['history-change']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "rank-badge-mini" },
            ...{ class: (__VLS_ctx.getRankClass(record.oldRank)) },
        });
        /** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
        (__VLS_ctx.getRankLabel(record.oldRank));
        __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
            ...{ class: "rank-badge-mini" },
            ...{ class: (__VLS_ctx.getRankClass(record.newRank)) },
        });
        /** @type {__VLS_StyleScopedClasses['rank-badge-mini']} */ ;
        (__VLS_ctx.getRankLabel(record.newRank));
        if (record.reason) {
            __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
                ...{ class: "history-reason" },
            });
            /** @type {__VLS_StyleScopedClasses['history-reason']} */ ;
            (record.reason);
        }
        // @ts-ignore
        [getRankClass, getRankClass, getRankLabel, getRankLabel, rankHistory,];
    }
}
if (__VLS_ctx.showDomainModal) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showDomainModal))
                    return;
                __VLS_ctx.showDomainModal = false;
                // @ts-ignore
                [showDomainModal, showDomainModal,];
            } },
        ...{ class: "modal-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "modal-content" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-header" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
    (__VLS_ctx.selectedDomainInfo.domain);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showDomainModal))
                    return;
                __VLS_ctx.showDomainModal = false;
                // @ts-ignore
                [showDomainModal, selectedDomainInfo,];
            } },
        ...{ class: "close-btn" },
    });
    /** @type {__VLS_StyleScopedClasses['close-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-body" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-section" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.pre, __VLS_intrinsics.pre)({
        ...{ class: "code-block" },
    });
    /** @type {__VLS_StyleScopedClasses['code-block']} */ ;
    (__VLS_ctx.selectedDomainInfo.headers);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-section" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.pre, __VLS_intrinsics.pre)({
        ...{ class: "code-block" },
    });
    /** @type {__VLS_StyleScopedClasses['code-block']} */ ;
    (__VLS_ctx.selectedDomainInfo.response);
}
if (__VLS_ctx.showTemplateModal) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showTemplateModal))
                    return;
                __VLS_ctx.showTemplateModal = false;
                // @ts-ignore
                [selectedDomainInfo, selectedDomainInfo, showTemplateModal, showTemplateModal,];
            } },
        ...{ class: "modal-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "modal-content" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-header" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
    (__VLS_ctx.selectedTemplate.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.showTemplateModal))
                    return;
                __VLS_ctx.showTemplateModal = false;
                // @ts-ignore
                [showTemplateModal, selectedTemplate,];
            } },
        ...{ class: "close-btn" },
    });
    /** @type {__VLS_StyleScopedClasses['close-btn']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-body" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-body']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-section" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-info-grid" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-info-grid']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-info-item" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-info-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-value" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-value']} */ ;
    (__VLS_ctx.selectedTemplate.type);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-info-item" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-info-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "rank-badge-solid" },
        ...{ class: ('rank-' + __VLS_ctx.selectedTemplate.rank) },
    });
    /** @type {__VLS_StyleScopedClasses['rank-badge-solid']} */ ;
    (__VLS_ctx.getRankLabel(__VLS_ctx.selectedTemplate.rank));
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-info-item" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-info-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-value" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-value']} */ ;
    (__VLS_ctx.selectedTemplate.enabled ? '已启用' : '已禁用');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-info-item" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-info-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-label" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-label']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "modal-value" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-value']} */ ;
    (__VLS_ctx.selectedTemplate.cve || 'N/A');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-section" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-content-box" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-content-box']} */ ;
    (__VLS_ctx.selectedTemplate.description);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-section" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-section']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.h4, __VLS_intrinsics.h4)({});
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "modal-content-box" },
    });
    /** @type {__VLS_StyleScopedClasses['modal-content-box']} */ ;
    (__VLS_ctx.selectedTemplate.fix);
}
// @ts-ignore
[getRankLabel, selectedTemplate, selectedTemplate, selectedTemplate, selectedTemplate, selectedTemplate, selectedTemplate, selectedTemplate,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=ScanResult.vue.js.map