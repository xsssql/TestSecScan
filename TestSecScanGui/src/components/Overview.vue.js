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
const currentTime = (0, vue_1.ref)('');
const trendPeriod = (0, vue_1.ref)('7');
const trendSvg = (0, vue_1.ref)(null);
const trendDimensions = (0, vue_1.reactive)({ width: 800, height: 200 }); // 设置一个合理的初始宽度
const activeTab = (0, vue_1.ref)('charts'); // 默认显示图表分析选项卡
// 统计数据
const stats = (0, vue_1.reactive)({
    totalVulns: 1247,
    criticalVulns: 23,
    highVulns: 156,
    mediumVulns: 432,
    lowVulns: 636,
    pendingFix: 289,
    todayNew: 12,
    weekNew: 67,
    monthNew: 234,
    totalTasks: 45,
    runningTasks: 8,
    completedTasks: 37
});
// 趋势数据
const trendData = (0, vue_1.reactive)([
    { day: '1', date: '09/25', value: 45, change: +5 },
    { day: '2', date: '09/26', value: 52, change: +7 },
    { day: '3', date: '09/27', value: 52, change: -2 },
    { day: '4', date: '09/28', value: 2, change: +13 },
    { day: '5', date: '09/29', value: 55, change: -6 },
    { day: '6', date: '09/30', value: 67, change: +12 },
    { day: '7', date: '10/01', value: 73, change: +6 }
]);
// 漏洞等级统计
const vulnerabilityStats = (0, vue_1.reactive)([
    { label: '严重', value: stats.criticalVulns, color: '#dc3545' },
    { label: '高危', value: stats.highVulns, color: '#fd7e14' },
    { label: '中危', value: stats.mediumVulns, color: '#ffc107' },
    { label: '低危', value: stats.lowVulns, color: '#28a745' }
]);
// 任务统计
const taskStats = (0, vue_1.reactive)([
    { label: '待执行', value: 12, class: 'pending' },
    { label: '执行中', value: 8, class: 'running' },
    { label: '已完成', value: 37, class: 'completed' },
    { label: '已失败', value: 3, class: 'failed' }
]);
// 最新任务数据
const recentTasks = (0, vue_1.reactive)([
    { name: '主站漏洞扫描', target: '192.168.1.100', time: '2分钟前', status: 'running', statusText: '执行中', type: 'Web扫描', icon: '🌐' },
    { name: 'API接口检测', target: 'api.example.com', time: '8分钟前', status: 'completed', statusText: '已完成', type: 'API扫描', icon: '🔗' },
    { name: '端口服务扫描', target: '10.0.0.0/24', time: '15分钟前', status: 'running', statusText: '执行中', type: '端口扫描', icon: '🔍' },
    { name: '弱口令检测', target: '多个目标', time: '23分钟前', status: 'failed', statusText: '失败', type: '密码扫描', icon: '🔐' },
    { name: '配置安全检查', target: 'server-01', time: '35分钟前', status: 'completed', statusText: '已完成', type: '配置扫描', icon: '⚙️' },
    { name: '漏洞验证任务', target: '192.168.1.88', time: '42分钟前', status: 'running', statusText: '执行中', type: '验证扫描', icon: '✅' }
]);
// 风险资产数据
const riskAssets = (0, vue_1.reactive)([
    { ip: '192.168.1.100', type: 'Web服务器', score: 95, riskLevel: 'critical' },
    { ip: '192.168.1.205', type: '数据库服务器', score: 87, riskLevel: 'high' },
    { ip: '192.168.1.88', type: 'API网关', score: 74, riskLevel: 'high' },
    { ip: '192.168.1.156', type: '缓存服务器', score: 58, riskLevel: 'medium' },
    { ip: '192.168.1.77', type: 'FTP服务器', score: 45, riskLevel: 'medium' },
    { ip: '192.168.1.199', type: '邮件服务器', score: 32, riskLevel: 'low' },
    { ip: '192.168.1.233', type: 'DNS服务器', score: 28, riskLevel: 'low' },
    { ip: '192.168.1.166', type: '文件服务器', score: 52, riskLevel: 'medium' }
]);
// 热门漏洞排行
const topVulnerabilities = (0, vue_1.reactive)([
    { name: 'SQL注入漏洞', level: 'critical', levelText: '严重', count: 89 },
    { name: 'XSS跨站脚本', level: 'high', levelText: '高危', count: 67 },
    { name: '文件上传漏洞', level: 'high', levelText: '高危', count: 54 },
    { name: 'CSRF跨站请求', level: 'medium', levelText: '中危', count: 43 },
    { name: '信息泄露', level: 'medium', levelText: '中危', count: 38 },
    { name: '弱口令', level: 'low', levelText: '低危', count: 32 },
    { name: 'XXE外部实体注入', level: 'high', levelText: '高危', count: 29 },
    { name: '目录遍历', level: 'medium', levelText: '中危', count: 25 }
]);
// 最新发现漏洞
const recentVulnerabilities = (0, vue_1.reactive)([
    { name: 'Apache Struts2远程代码执行', level: 'critical', target: '192.168.1.100', time: '5分钟前' },
    { name: 'MySQL SQL注入', level: 'high', target: '192.168.1.205', time: '12分钟前' },
    { name: 'PHP文件包含漏洞', level: 'high', target: '192.168.1.88', time: '18分钟前' },
    { name: 'Redis未授权访问', level: 'medium', target: '192.168.1.156', time: '25分钟前' },
    { name: '目录遍历漏洞', level: 'medium', target: '192.168.1.77', time: '31分钟前' },
    { name: 'XSS反射型漏洞', level: 'high', target: '192.168.1.199', time: '38分钟前' },
    { name: 'CSRF令牌绕过', level: 'medium', target: '192.168.1.233', time: '45分钟前' }
]);
// 饼图分段计算
const pieSegments = (0, vue_1.computed)(() => {
    const total = stats.totalVulns;
    const circumference = 314;
    let offset = 0;
    return vulnerabilityStats.map(stat => {
        const length = (stat.value / total) * circumference;
        const segment = { length, offset, color: stat.color };
        offset += length;
        return segment;
    });
});
// 趋势图点坐标计算
const calculateTrendPoints = (width, height) => {
    const maxValue = Math.max(...trendData.map(d => d.value));
    const minValue = Math.min(...trendData.map(d => d.value));
    const range = maxValue - minValue || 1;
    const padding = 40;
    return trendData.map((d, index) => ({
        x: padding + (index * (width - padding * 2)) / (trendData.length - 1),
        y: padding + ((maxValue - d.value) / range) * (height - padding * 2),
        value: d.value,
        date: d.date,
        change: d.change
    }));
};
const trendPoints = (0, vue_1.computed)(() => calculateTrendPoints(trendDimensions.width, trendDimensions.height));
const trendPath = (0, vue_1.computed)(() => `M ${trendPoints.value.map(p => `${p.x},${p.y}`).join(' L ')}`);
// 更新时间
const updateTime = () => {
    const now = new Date();
    currentTime.value = now.toLocaleString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit'
    });
};
// 更新趋势图尺寸
const updateTrendDimensions = () => {
    (0, vue_1.nextTick)(() => {
        if (trendSvg.value && trendSvg.value.parentElement) {
            const rect = trendSvg.value.parentElement.getBoundingClientRect();
            // 确保宽度不为负值，设置最小宽度
            trendDimensions.width = Math.max(rect.width - 32, 400);
            trendDimensions.height = 200;
        }
    });
};
// 选项卡切换函数
const switchTab = (tabName) => {
    activeTab.value = tabName;
    // 如果切换到趋势图，需要重新计算SVG尺寸
    if (tabName === 'trend') {
        setTimeout(() => {
            updateTrendDimensions();
        }, 100); // 给一个小延迟确保DOM已更新
    }
};
function overview_TcpOnReceiveGoData() {
    console.log('[overview] 监听TCP任务数据初始化');
    // 改为订阅总线，不再直接调用 window.api.onReceiveGoData
    unsubscribeTcp = tcpBus_1.default.on('overview', (commStr1, commStr2, commStr3, commStr4, source, data) => {
        try {
            const uint8 = new Uint8Array(data);
            const decoder = new TextDecoder('utf-8');
            // console.log('[debug_go_tcp]收到 Go 数据:', strData);
            //serverResponse.value = decoder.decode(uint8);
        }
        catch (err) {
            console.error('❌ [overview]handleReceivedData 异常:', err.stack); // 堆栈完整
        }
    });
}
let timeInterval = null;
(0, vue_1.onMounted)(() => {
    overview_TcpOnReceiveGoData();
    updateTime();
    timeInterval = setInterval(updateTime, 1000);
    updateTrendDimensions();
    window.addEventListener('resize', updateTrendDimensions);
});
(0, vue_1.onUnmounted)(() => {
    if (unsubscribeTcp) {
        unsubscribeTcp();
        unsubscribeTcp = null;
    }
    if (timeInterval) {
        clearInterval(timeInterval);
        timeInterval = null;
    }
    window.removeEventListener('resize', updateTrendDimensions);
});
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['change-value']} */ ;
/** @type {__VLS_StyleScopedClasses['change-value']} */ ;
/** @type {__VLS_StyleScopedClasses['change-value']} */ ;
/** @type {__VLS_StyleScopedClasses['trend-svg']} */ ;
/** @type {__VLS_StyleScopedClasses['trend-line']} */ ;
/** @type {__VLS_StyleScopedClasses['trend-point']} */ ;
/** @type {__VLS_StyleScopedClasses['task-progress-column']} */ ;
/** @type {__VLS_StyleScopedClasses['left-column']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
/** @type {__VLS_StyleScopedClasses['task-recent-item']} */ ;
/** @type {__VLS_StyleScopedClasses['ranking-item']} */ ;
/** @type {__VLS_StyleScopedClasses['recent-item']} */ ;
/** @type {__VLS_StyleScopedClasses['asset-item']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
/** @type {__VLS_StyleScopedClasses['pie-chart']} */ ;
/** @type {__VLS_StyleScopedClasses['trend-svg']} */ ;
/** @type {__VLS_StyleScopedClasses['bar-fill']} */ ;
/** @type {__VLS_StyleScopedClasses['asset-score-fill']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "dashboard-container" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "dashboard-header" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "dashboard-icon" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "dashboard-title" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-title']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "dashboard-time" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-time']} */ ;
(__VLS_ctx.currentTime);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "dashboard-main" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-main']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stats-section" },
});
/** @type {__VLS_StyleScopedClasses['stats-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number primary-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['primary-color']} */ ;
(__VLS_ctx.stats.totalVulns);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number critical-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['critical-color']} */ ;
(__VLS_ctx.stats.criticalVulns);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number high-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['high-color']} */ ;
(__VLS_ctx.stats.highVulns);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number medium-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['medium-color']} */ ;
(__VLS_ctx.stats.mediumVulns);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number low-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['low-color']} */ ;
(__VLS_ctx.stats.lowVulns);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number warning-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['warning-color']} */ ;
(__VLS_ctx.stats.pendingFix);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stats-section" },
});
/** @type {__VLS_StyleScopedClasses['stats-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number success-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['success-color']} */ ;
(__VLS_ctx.stats.todayNew);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number info-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['info-color']} */ ;
(__VLS_ctx.stats.weekNew);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number secondary-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary-color']} */ ;
(__VLS_ctx.stats.monthNew);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number primary-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['primary-color']} */ ;
(__VLS_ctx.stats.totalTasks);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number processing-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['processing-color']} */ ;
(__VLS_ctx.stats.runningTasks);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-card" },
});
/** @type {__VLS_StyleScopedClasses['stat-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-content" },
});
/** @type {__VLS_StyleScopedClasses['stat-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-number completed-color" },
});
/** @type {__VLS_StyleScopedClasses['stat-number']} */ ;
/** @type {__VLS_StyleScopedClasses['completed-color']} */ ;
(__VLS_ctx.stats.completedTasks);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "stat-label" },
});
/** @type {__VLS_StyleScopedClasses['stat-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tabs-section" },
});
/** @type {__VLS_StyleScopedClasses['tabs-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tabs-nav" },
});
/** @type {__VLS_StyleScopedClasses['tabs-nav']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.switchTab('charts');
            // @ts-ignore
            [currentTime, stats, stats, stats, stats, stats, stats, stats, stats, stats, stats, stats, stats, switchTab,];
        } },
    ...{ class: (['tab-button', { active: __VLS_ctx.activeTab === 'charts' }]) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.switchTab('trend');
            // @ts-ignore
            [switchTab, activeTab,];
        } },
    ...{ class: (['tab-button', { active: __VLS_ctx.activeTab === 'trend' }]) },
});
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['tab-button']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tab-icon" },
});
/** @type {__VLS_StyleScopedClasses['tab-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tabs-content" },
});
/** @type {__VLS_StyleScopedClasses['tabs-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tab-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'charts') }, null, null);
/** @type {__VLS_StyleScopedClasses['tab-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "charts-row-1" },
});
/** @type {__VLS_StyleScopedClasses['charts-row-1']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "pie-chart" },
});
/** @type {__VLS_StyleScopedClasses['pie-chart']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: "180",
    height: "180",
    viewBox: "0 0 180 180",
});
for (const [segment, index] of __VLS_vFor((__VLS_ctx.pieSegments))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
        key: (index),
        cx: "90",
        cy: "90",
        r: "50",
        fill: "none",
        stroke: (segment.color),
        'stroke-width': "16",
        'stroke-dasharray': (`${segment.length} ${314 - segment.length}`),
        'stroke-dashoffset': (`-${segment.offset}`),
        transform: "rotate(-90 90 90)",
        ...{ class: "pie-segment" },
    });
    /** @type {__VLS_StyleScopedClasses['pie-segment']} */ ;
    // @ts-ignore
    [activeTab, activeTab, pieSegments,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "pie-center" },
});
/** @type {__VLS_StyleScopedClasses['pie-center']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "pie-total" },
});
/** @type {__VLS_StyleScopedClasses['pie-total']} */ ;
(__VLS_ctx.stats.totalVulns);
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "pie-label" },
});
/** @type {__VLS_StyleScopedClasses['pie-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "pie-legend" },
});
/** @type {__VLS_StyleScopedClasses['pie-legend']} */ ;
for (const [item, index] of __VLS_vFor((__VLS_ctx.vulnerabilityStats))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "legend-item" },
    });
    /** @type {__VLS_StyleScopedClasses['legend-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "legend-color" },
        ...{ style: ({ backgroundColor: item.color }) },
    });
    /** @type {__VLS_StyleScopedClasses['legend-color']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "legend-text" },
    });
    /** @type {__VLS_StyleScopedClasses['legend-text']} */ ;
    (item.label);
    (item.value);
    // @ts-ignore
    [stats, vulnerabilityStats,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "task-progress-column" },
});
/** @type {__VLS_StyleScopedClasses['task-progress-column']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "bar-chart" },
});
/** @type {__VLS_StyleScopedClasses['bar-chart']} */ ;
for (const [task, index] of __VLS_vFor((__VLS_ctx.taskStats))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "bar-item" },
    });
    /** @type {__VLS_StyleScopedClasses['bar-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "bar-label" },
    });
    /** @type {__VLS_StyleScopedClasses['bar-label']} */ ;
    (task.label);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "bar-container" },
    });
    /** @type {__VLS_StyleScopedClasses['bar-container']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (`bar-fill bar-${task.class}`) },
        ...{ style: ({ width: `${(task.value / Math.max(...__VLS_ctx.taskStats.map(t => t.value))) * 100}%` }) },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "bar-value" },
    });
    /** @type {__VLS_StyleScopedClasses['bar-value']} */ ;
    (task.value);
    // @ts-ignore
    [taskStats, taskStats,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "left-column" },
});
/** @type {__VLS_StyleScopedClasses['left-column']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card large-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['large-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ranking-list-dual" },
});
/** @type {__VLS_StyleScopedClasses['ranking-list-dual']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ranking-column" },
});
/** @type {__VLS_StyleScopedClasses['ranking-column']} */ ;
for (const [vuln, index] of __VLS_vFor((__VLS_ctx.topVulnerabilities.slice(0, 4)))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "ranking-item" },
        title: (`${vuln.name} - ${vuln.levelText}级别，发现${vuln.count}次`),
    });
    /** @type {__VLS_StyleScopedClasses['ranking-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-number" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-number']} */ ;
    (index + 1);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-content" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-name" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-name']} */ ;
    (vuln.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-info" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-info']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: (`level-tag level-${vuln.level}`) },
    });
    (vuln.levelText);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: (`ranking-count count-${vuln.level}`) },
    });
    (vuln.count);
    // @ts-ignore
    [topVulnerabilities,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "ranking-column" },
});
/** @type {__VLS_StyleScopedClasses['ranking-column']} */ ;
for (const [vuln, index] of __VLS_vFor((__VLS_ctx.topVulnerabilities.slice(4, 8)))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index + 4),
        ...{ class: "ranking-item" },
        title: (`${vuln.name} - ${vuln.levelText}级别，发现${vuln.count}次`),
    });
    /** @type {__VLS_StyleScopedClasses['ranking-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-number" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-number']} */ ;
    (index + 5);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-content" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-name" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-name']} */ ;
    (vuln.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "ranking-info" },
    });
    /** @type {__VLS_StyleScopedClasses['ranking-info']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: (`level-tag level-${vuln.level}`) },
    });
    (vuln.levelText);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: (`ranking-count count-${vuln.level}`) },
    });
    (vuln.count);
    // @ts-ignore
    [topVulnerabilities,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "tab-panel" },
});
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeTab === 'trend') }, null, null);
/** @type {__VLS_StyleScopedClasses['tab-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "trend-section" },
});
/** @type {__VLS_StyleScopedClasses['trend-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card-line-chart trend-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card-line-chart']} */ ;
/** @type {__VLS_StyleScopedClasses['trend-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.trendPeriod),
    ...{ class: "dashboard-select" },
});
/** @type {__VLS_StyleScopedClasses['dashboard-select']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "7",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "30",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "90",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "daily-changes" },
});
/** @type {__VLS_StyleScopedClasses['daily-changes']} */ ;
for (const [item, index] of __VLS_vFor((__VLS_ctx.trendData))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "daily-change-item" },
    });
    /** @type {__VLS_StyleScopedClasses['daily-change-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "change-date" },
    });
    /** @type {__VLS_StyleScopedClasses['change-date']} */ ;
    (item.date);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (['change-value', item.change > 0 ? 'positive' : item.change < 0 ? 'negative' : 'neutral']) },
    });
    /** @type {__VLS_StyleScopedClasses['change-value']} */ ;
    (item.change > 0 ? '+' : '');
    (item.change);
    // @ts-ignore
    [activeTab, trendPeriod, trendData,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
    width: (__VLS_ctx.trendDimensions.width),
    height: (__VLS_ctx.trendDimensions.height),
    ...{ class: "trend-svg" },
    ref: "trendSvg",
});
/** @type {__VLS_StyleScopedClasses['trend-svg']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.defs, __VLS_intrinsics.defs)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.pattern, __VLS_intrinsics.pattern)({
    id: "grid",
    width: "40",
    height: "40",
    patternUnits: "userSpaceOnUse",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M 40 0 L 0 0 0 40",
    fill: "none",
    stroke: "#f0f0f0",
    'stroke-width': "1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.linearGradient, __VLS_intrinsics.linearGradient)({
    id: "trendGradient",
    x1: "0%",
    y1: "0%",
    x2: "100%",
    y2: "0%",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.stop)({
    offset: "0%",
    'stop-color': "#667eea",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.stop)({
    offset: "100%",
    'stop-color': "#764ba2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.rect)({
    width: "100%",
    height: "100%",
    fill: "url(#grid)",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: (__VLS_ctx.trendPath),
    fill: "none",
    stroke: "url(#trendGradient)",
    'stroke-width': "2",
    ...{ class: "trend-line" },
});
/** @type {__VLS_StyleScopedClasses['trend-line']} */ ;
for (const [point, index] of __VLS_vFor((__VLS_ctx.trendPoints))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.circle)({
        key: (index),
        cx: (point.x),
        cy: (point.y),
        r: "4",
        fill: "#007bff",
        stroke: "white",
        'stroke-width': "2",
        ...{ class: "trend-point" },
        title: (`${point.date}: ${point.value}个`),
    });
    /** @type {__VLS_StyleScopedClasses['trend-point']} */ ;
    // @ts-ignore
    [trendDimensions, trendDimensions, trendPath, trendPoints,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "trend-legend" },
});
/** @type {__VLS_StyleScopedClasses['trend-legend']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "trend-item" },
});
/** @type {__VLS_StyleScopedClasses['trend-item']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "trend-dot" },
    ...{ style: {} },
});
/** @type {__VLS_StyleScopedClasses['trend-dot']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "charts-row-2" },
});
/** @type {__VLS_StyleScopedClasses['charts-row-2']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card large-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['large-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "task-recent-list" },
});
/** @type {__VLS_StyleScopedClasses['task-recent-list']} */ ;
for (const [task, index] of __VLS_vFor((__VLS_ctx.recentTasks))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "task-recent-item" },
        title: (`任务类型: ${task.type}`),
    });
    /** @type {__VLS_StyleScopedClasses['task-recent-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (`task-recent-icon task-${task.status}`) },
    });
    (task.icon);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "task-recent-content" },
    });
    /** @type {__VLS_StyleScopedClasses['task-recent-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "task-recent-name" },
    });
    /** @type {__VLS_StyleScopedClasses['task-recent-name']} */ ;
    (task.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "task-recent-info" },
    });
    /** @type {__VLS_StyleScopedClasses['task-recent-info']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "task-recent-target" },
    });
    /** @type {__VLS_StyleScopedClasses['task-recent-target']} */ ;
    (task.target);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "task-recent-time" },
    });
    /** @type {__VLS_StyleScopedClasses['task-recent-time']} */ ;
    (task.time);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (`task-recent-status status-${task.status}`) },
    });
    (task.statusText);
    // @ts-ignore
    [recentTasks,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card large-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['large-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "recent-list" },
});
/** @type {__VLS_StyleScopedClasses['recent-list']} */ ;
for (const [vuln, index] of __VLS_vFor((__VLS_ctx.recentVulnerabilities))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "recent-item" },
        title: (`${vuln.name} - 发现于${vuln.target}`),
    });
    /** @type {__VLS_StyleScopedClasses['recent-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (`recent-dot level-${vuln.level}`) },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "recent-content" },
    });
    /** @type {__VLS_StyleScopedClasses['recent-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "recent-name" },
    });
    /** @type {__VLS_StyleScopedClasses['recent-name']} */ ;
    (vuln.name);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "recent-info" },
    });
    /** @type {__VLS_StyleScopedClasses['recent-info']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "recent-target" },
    });
    /** @type {__VLS_StyleScopedClasses['recent-target']} */ ;
    (vuln.target);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "recent-time" },
    });
    /** @type {__VLS_StyleScopedClasses['recent-time']} */ ;
    (vuln.time);
    // @ts-ignore
    [recentVulnerabilities,];
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-card large-card" },
});
/** @type {__VLS_StyleScopedClasses['chart-card']} */ ;
/** @type {__VLS_StyleScopedClasses['large-card']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-header" },
});
/** @type {__VLS_StyleScopedClasses['chart-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "chart-content" },
});
/** @type {__VLS_StyleScopedClasses['chart-content']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "asset-list" },
});
/** @type {__VLS_StyleScopedClasses['asset-list']} */ ;
for (const [asset, index] of __VLS_vFor((__VLS_ctx.riskAssets))) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        key: (index),
        ...{ class: "asset-item" },
        title: (`${asset.ip} - 风险评分: ${asset.score}/100`),
    });
    /** @type {__VLS_StyleScopedClasses['asset-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "asset-rank" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-rank']} */ ;
    (index + 1);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "asset-content" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-content']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "asset-ip" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-ip']} */ ;
    (asset.ip);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "asset-info" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-info']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "asset-type" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-type']} */ ;
    (asset.type);
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "asset-score-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-score-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (`asset-score-fill risk-${asset.riskLevel}`) },
        ...{ style: ({ width: `${asset.score}%` }) },
    });
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "asset-score-text" },
    });
    /** @type {__VLS_StyleScopedClasses['asset-score-text']} */ ;
    (asset.score);
    // @ts-ignore
    [riskAssets,];
}
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=Overview.vue.js.map