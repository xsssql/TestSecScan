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
const language_1 = require("./js/language");
const eventBus_1 = __importDefault(require("@/components/js/utils/eventBus"));
const alert_1 = require("@/components/js/utils/alert");
const tcpBus_1 = __importDefault(require("@/components/js/utils/tcpBus"));
const tools_1 = require("@/components/js/tools");
// 子组件
const HTTP_WS_SSE_Tab_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/HTTP_WS_SSE_Tab.vue"));
const TaskSettings1Tab_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/TaskSettings1Tab.vue"));
const TaskSettings2Tab_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/TaskSettings2Tab.vue"));
const TaskSettings3Tab_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/TaskSettings3Tab.vue"));
const TaskSettings4Tab_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/TaskSettings4Tab.vue"));
const FilterModal_vue_1 = __importDefault(require("@/components/subcomponent/NewWebTask/FilterModal.vue"));
// ── 类型定义 ────────────────────────────────────────────────────────────────
// ── 实例变量 ─────────────────────────────────────────────────────────────────
let EditMode = false;
// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp = null;
const isListening = (0, vue_1.ref)(false); // ---- 监听运行状态（true=正在监听，锁定所有输入） ----
// ---- 子组件引用 ----
const scanUrlTabRef = (0, vue_1.ref)(null);
const settings2TabRef = (0, vue_1.ref)(null);
// ---- 语言包 ----
const cn = (0, vue_1.reactive)(language_1.LanguageDefData);
//全局配置
const GConfig = (0, vue_1.reactive)({
    PageEncoding: 'Auto',
    GuiScanNode: [],
});
// ---- 添加初始化完成标志位 ----
const isInitialized = (0, vue_1.ref)(false);
const props = defineProps();
const emit = defineEmits();
// ============================================================
// ===== 统一配置对象（所有输入框 v-model 全部绑定这里）======
// ============================================================
let webTaskConf = (0, vue_1.reactive)({
    // -------- 任务设置1：代理 --------
    TaskIde: '',
    EditMode: false,
    SpecialFlag: 'check', //特殊标记，check=检查 user=用户标记跳过定时任务检查,这个参数用于本身并没有达到定时任务的执行时间,但是用户直接要求马上发起扫描,此时不对定时任务时间进行检查
    CaptureDownProxyAddress: '',
    SecTestProxyAddress: '',
    ScanNodeMitmProxyPort: '8890',
    ControllerProxyListenPort: '8899',
    TaskType: 'normal', //普通扫描任务
    ProxyMode: 'auto',
    MitmProxyAuthUser: '',
    MitmProxyAuthPass: '',
    SelectedEngine: '',
    ScanNodeArr: [],
    AllowSourceIPs: [],
    DefMatchReplacementRules: [
        {
            Selected: false,
            MatchRulesIde: '',
            Type: 0,
            MatchRules: '.*\\.example\\.com',
            ReplaceContent: 'test.local',
            MatchRulesStatus: true,
            IsRegex: true,
            SpecifyUrl: ''
        }
    ],
    DefDomainListBlackWhite: [
        { Selected: false, BlackWhiteDomain: 'example.com', BlackWhiteRemarks: '测试域名', isBlacklist: true, isEnabled: true, BlackWhiteIde: '1' }
    ],
    // -------- 任务设置3 --------
    HostsContent: '127.0.0.1 localhost\n192.168.1.1 example.com\n10.0.0.1 test.local',
    SkipScanDomainIP: 'example.com\n192.168.1.1\n*.google.com',
    ScanningRange: '*.test.com',
    // -------- 高级设置 --------
    GlobalCookies: '',
    DefaultCustomProtocolHeader: '',
    ScanPriority: 'medium',
    ScanConcurrency: 10,
    RetryCount: 3,
    Timeout: 30,
    PageEncoding: 'auto',
    RefreshCookie: false,
    ISMultiNodeScan: true, //启用多节点扫描
    // -------- 任务基本信息 --------
    TaskName: '',
    TaskRemark: '',
    ScheduleTask: {
        Type: 'daily',
        StartDate: '', // 开始日期
        EndDate: '', // 结束日期
        StartTime: '00:00', // 开始执行时间
        EndTime: '23:59', // 结束执行时间
        Weekdays: [], // 周选择 [1,2,3...]
        MonthDays: [], // 月日期选择 [1,5,10,31...]
    },
    // -------- 过滤器设置 --------
    FilterSettings: {
        NotDisplayedFailedAccess: true,
        binary: true,
        blacklistedDomains: true,
        caseSensitive: false,
        clientError: true,
        css: true,
        extensionHide: 'js,gif,jpg,png,css,bpm,jpeg',
        extensionHideEnabled: false,
        extensionShow: 'aspx,jsp,php,txt,html,zip,rar',
        extensionShowEnabled: false,
        html: true,
        images: true,
        js: true,
        json: true,
        notIncludedInSearch: false,
        redirect: true,
        regular: false,
        searchText: '',
        serverError: true,
        success: true,
        text: true,
        whitelistedDomains: '',
        xml: true,
    },
});
//把这个新建任务定时任务对象复制一份,记录定时任务用户设置的时间,方便添加完任务之后继承用户选择的定时任务时间
let scheduleTaskCache = structuredClone((0, vue_1.toRaw)(webTaskConf.ScheduleTask));
// ---- 表格数据（HTTP流量，共享给 ScanUrlTab > ScanUrlHttpTab）----
const HttpTaskListTableData = (0, vue_1.ref)([]);
const WebsocketTaskListTableData = (0, vue_1.ref)([]);
const SSETaskListTableData = (0, vue_1.ref)([]);
// ---- 监听状态 ----
const listenStatus = (0, vue_1.ref)(null);
let listenMsg = (0, vue_1.ref)(null);
let listenStatusTimer = null;
// ---- 主 Tab ----
const activeMainTab = (0, vue_1.ref)('task');
// ---- 过滤器模态框 ----
const isFilterVisible = (0, vue_1.ref)(false);
const toggleModal = () => { isFilterVisible.value = !isFilterVisible.value; };
const showAll = () => {
    Object.keys(webTaskConf.FilterSettings).forEach((key) => {
        if (typeof webTaskConf.FilterSettings[key] === 'boolean') {
            webTaskConf.FilterSettings[key] = true;
        }
    });
};
const hideAll = () => {
    Object.keys(webTaskConf.FilterSettings).forEach((key) => {
        if (typeof webTaskConf.FilterSettings[key] === 'boolean') {
            webTaskConf.FilterSettings[key] = false;
        }
    });
};
const applyFilter = () => {
    console.log('应用过滤器:', JSON.parse(JSON.stringify(webTaskConf.FilterSettings)));
    alert_1.$alert.success('提示', '过滤器设置已应用！');
    toggleModal();
};
// ---- 过滤器模态框拖动 ----
const modalDragging = (0, vue_1.ref)(false);
const modalStartX = (0, vue_1.ref)(0);
const modalStartY = (0, vue_1.ref)(0);
const modalOffsetX = (0, vue_1.ref)(0);
const modalOffsetY = (0, vue_1.ref)(0);
const startModalDrag = (event) => {
    modalDragging.value = true;
    modalStartX.value = event.clientX - modalOffsetX.value;
    modalStartY.value = event.clientY - modalOffsetY.value;
    document.addEventListener('mousemove', onModalDrag);
    document.addEventListener('mouseup', stopModalDrag);
    document.body.style.userSelect = 'none';
    event.preventDefault();
};
const onModalDrag = (event) => {
    if (!modalDragging.value)
        return;
    modalOffsetX.value = event.clientX - modalStartX.value;
    modalOffsetY.value = event.clientY - modalStartY.value;
};
const stopModalDrag = () => {
    modalDragging.value = false;
    document.removeEventListener('mousemove', onModalDrag);
    document.removeEventListener('mouseup', stopModalDrag);
    document.body.style.userSelect = '';
};
//应用过滤器
function onApplyFilter(newSettings) {
    console.log('过滤器参数:', newSettings);
    Object.assign(webTaskConf.FilterSettings, newSettings);
    console.log('[过滤器] 已应用:', JSON.parse(JSON.stringify(webTaskConf.FilterSettings)));
}
// ============================================================
// ===== 收集整个页面所有配置为完整 JSON 对象 =================
// ============================================================
function collectAllPageData(actionType = 'unknown', CommandA = '') {
    const HttpSelectedScanUrlRowIde = HttpTaskListTableData.value
        .filter((item) => item.Selected)
        .map((item) => item.IdeTraffic);
    const WsSelectedScanUrlRowIde = WebsocketTaskListTableData.value
        .filter((item) => item.Selected)
        .map((item) => item.IdeTraffic);
    const SSESelectedScanUrlRowIde = SSETaskListTableData.value
        .filter((item) => item.Selected)
        .map((item) => item.IdeTraffic);
    const SelectedVulnIds = settings2TabRef.value?.vulnTemplates;
    const vulnFiltered = SelectedVulnIds
        ?.filter(v => v.selected)
        .map(v => String(v.id)) ?? [];
    const SelectedVulnIdsAdd = []; //在漏洞模版外添加额外的漏洞
    const SelectedVulnIdsSub = []; //在漏洞模版外减少某些漏洞
    const result = {
        CommandA,
        Data: {
            ...JSON.parse(JSON.stringify(webTaskConf)), //深拷贝 webTaskConf，然后把它的所有字段"拍平"到当前对象里
            _action: actionType,
            CreateTime: new Date().toISOString(), // utc时间
            HttpSelectedScanUrlRowIde,
            WsSelectedScanUrlRowIde,
            SSESelectedScanUrlRowIde,
            SelectedVulnIds: vulnFiltered,
            SelectedVulnIdsAdd,
            SelectedVulnIdsSub,
        },
    };
    return toSafeJson(result);
}
function toSafeJson(obj) {
    try {
        return JSON.stringify(obj);
    }
    catch {
        return '{}';
    }
}
// ---- 打印操作结果 ----
function printActionResult(success, actionLabel) {
    const icon = success ? '✅' : '❌';
    const status = success ? '成功' : '失败';
    console.log(`%c${icon} [${actionLabel}] 操作${status}`, success ? 'color:#28a745;font-weight:bold;' : 'color:#dc3545;font-weight:bold;');
}
// ============================================================
// ===== 行被选中（子组件回调）===============================
// ============================================================
function onRowSelected(row) {
    // 父组件可在此做全局处理（如记录当前选中行）
    console.log('[NewWebTask] 选中行:', row.IdeTraffic);
}
// ============================================================
// ===== 发送到重放模块 =======================================
// ============================================================
function openReplayWithPacket(row) {
    const packetData = {
        name: `${row.Method || 'GET'} ${row.Title || ''} ${row.Domain || ''}${row.Url || row.URL || ''}`,
        Title: row.Title,
        IdeTraffic: row.IdeTraffic,
        requestText: row.RawRequestOriginal || row.RawRequestModified || '',
        responseText: row.RawResponseOriginal || row.RawResponseModified || '',
        targetHost: row.Domain || row.RemoteIp || '',
        isHttps: (row.Proto || '').toLowerCase() === 'https',
        method: row.Method || 'GET',
        Domain: row.Domain,
        Url: row.Url || row.URL,
        Method: row.Method,
        Proto: row.Proto,
        RawRequestOriginal: row.RawRequestOriginal || '',
        RawResponseOriginal: row.RawResponseOriginal || '',
        wsFlag: row.wsFlag || 0,
        packetType: row.packetType || 'http',
        wsUrl: row.wsUrl || '',
        wsHandshakeHeader: row.RawRequestOriginal || '',
        WebSocketSendMessage: row.WebSocketSendMessage || '',
        WebSocketResponseMessage: row.WebSocketResponseMessage || '',
        SSEUrl: row.SSEUrl || '',
        SSEHeader: row.SSEHeader || '',
        SSESendText: row.SSESendText || '',
        SSEResponseMessage: row.SSEResponseMessage || '',
        SSEEventType: row.SSEEventType || '',
    };
    (0, vue_1.nextTick)(() => {
        eventBus_1.default.emit('sendToReplay', JSON.parse(JSON.stringify(packetData)));
    });
}
// ============================================================
// ===== 开始/停止监听 ========================================
// ============================================================
async function startListening() {
    listenMsg.value = null;
    const selectedEngineUUID = webTaskConf.SelectedEngine;
    if (!selectedEngineUUID) {
        alert_1.$alert.warning('请先选择扫描引擎', '请在下拉框中选择一个可用的扫描节点');
        return;
    }
    if (isListening.value) {
        const jsonData = collectAllPageData('停止监听', 'newWebTaskStopListen');
        await window.api?.TcpSend('MainGui', 'newWebTaskStopListen', selectedEngineUUID, '', (0, vue_1.toRaw)(jsonData));
        tcpBus_1.default.emitMsgTips('', '已发送停止指令,请等待是否停止成功', 1);
        return;
    }
    const jsonData = collectAllPageData('开始监听', 'newWebTaskStartListen');
    await window.api?.TcpSend('MainGui', 'newWebTaskStartListen', selectedEngineUUID, '', (0, vue_1.toRaw)(jsonData));
    tcpBus_1.default.emitMsgTips('', '已发送启动指令,请等待是否启动成功', 1);
    if (webTaskConf.MitmProxyAuthUser !== '' || webTaskConf.MitmProxyAuthPass !== '') {
        alert_1.$alert.info('被动代理提示', '代理用户名密码认证尤其是socks4、socks5部分浏览器插件可能不稳定,导致无法访问网站,如果设置后无法上网,推荐使用白名单IP认证!', 6000);
    }
}
//checkPackSelected 检查是否存在选中的数据包,如果未选中任何数据包扫描其实没有任何意义
function checkPackSelected() {
    const http = HttpTaskListTableData.value;
    for (let i = 0; i < http.length; i++) {
        if (http[i].Selected)
            return true;
    }
    const ws = WebsocketTaskListTableData.value;
    for (let i = 0; i < ws.length; i++) {
        if (ws[i].Selected)
            return true;
    }
    const sse = SSETaskListTableData.value;
    for (let i = 0; i < sse.length; i++) {
        if (sse[i].Selected)
            return true;
    }
    return false;
}
//添加扫描任务
//任务状态 0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成  5 = 正在排队  6 = 扫描异常 7 = 已取消
async function AddSaveTask(TaskStatus, actionType) {
    const selectedEngineUUID = webTaskConf.SelectedEngine;
    //检查是否勾选扫描的URL地址
    if (!checkPackSelected()) {
        alert_1.$alert.error('错误', '添加失败,未勾选需要扫描的URL，请在扫描URL列表中勾选需要扫描的URL地址再添加!', 5000);
        return;
    }
    const success = !!(webTaskConf.TaskName && webTaskConf.TaskName.trim() !== '');
    if (!success) {
        alert_1.$alert.error('错误', '任务保存失败！请填写任务名称。');
        return;
    }
    if (webTaskConf.ISMultiNodeScan === false) {
        if (!selectedEngineUUID) {
            alert_1.$alert.warning('请先选择扫描引擎', '请在下拉框中选择一个可用的扫描节点');
            return;
        }
    }
    webTaskConf.EditMode = EditMode;
    webTaskConf.TaskType = 'normal'; //普通扫描任务=normal 定时任务=scheduled
    if (actionType === 'SaveScheduledTask') { //定时任务
        webTaskConf.TaskType = 'scheduled'; //普通扫描任务=normal 定时任务=scheduled
    }
    webTaskConf.TaskStatus = TaskStatus; //任务状态 0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成  5 = 正在排队  6 = 扫描异常 7 = 已取消
    const jsonData = collectAllPageData(actionType, 'SaveTask');
    await window.api?.TcpSend('MainGui', 'SaveTask', selectedEngineUUID, '', (0, vue_1.toRaw)(jsonData));
    printActionResult(success, actionType);
}
// ===== 保存任务 =============================================
//保存任务
async function SaveTask() {
    const confirmed = await alert_1.$alert.confirm('Save Task', '保存任务并不会立即扫描,仅将任务保存到任务列表,需要手动从任务列表点击立即扫描才会正常发起扫描!', {
        type: 'warning',
        confirmText: '确认',
    });
    if (confirmed) {
        await AddSaveTask(0, 'SaveTask'); //TaskStatus =0 已停止
    }
}
//保存并开始扫描
async function saveAndStartScan() {
    const confirmed = await alert_1.$alert.confirm('Save Task', '漏洞扫描过程中可能触发写入操作，导致数据库产生脏数据，甚至在特定条件下引发数据修改或删除风险，请在非生产环境或并做好数据备份后使用!', {
        type: 'error',
        confirmText: '确认',
    });
    if (confirmed) {
        await AddSaveTask(5, 'SaveAndStartScan'); //TaskStatus =5 正在排队
    }
}
//保存定时任务
async function SaveScheduledTask() {
    console.log('保存定时任务啦');
    await AddSaveTask(1, 'SaveScheduledTask'); //TaskStatus=1 等待调度
}
// ============================================================
// ===== TCP 数据业务函数 =====================================
// ============================================================
//新建web扫描任务 默认配置
function webScanTaskDefConf(jsonData) {
    try {
        const parsed = typeof jsonData === 'string' ? JSON.parse(jsonData) : jsonData;
        Object.assign(webTaskConf, parsed);
        if (!webTaskConf.ScanNodeMitmProxyPort) {
            webTaskConf.ScanNodeMitmProxyPort = '8891';
            webTaskConf.ControllerProxyListenPort = '8899';
        }
        console.log('[webScanTaskDefConf] 配置已更新（响应式保持）');
    }
    catch (e) {
        console.error('解析失败:', e, jsonData);
    }
}
//启动被动流量监听是否成功 ok = true成功
function webScanTaskStartListen(jsonData, TaskIde, ok) {
    try {
        const msg = typeof jsonData === 'string'
            ? JSON.parse(jsonData)
            : jsonData;
        // 加这个校验：只处理属于本实例的消息
        console.log('[TaskIde !== webTaskConf.TaskIde]', TaskIde, webTaskConf.TaskIde);
        if (TaskIde && TaskIde !== webTaskConf.TaskIde)
            return;
        if (msg.success === false || ok === false) {
            listenStatus.value = false;
            listenMsg.value = msg.message || '监听失败';
            isListening.value = false;
            alert_1.$alert.error('Error', msg.message + msg.error, 15000);
            printActionResult(false, '开始监听');
        }
        else {
            listenStatus.value = true;
            listenMsg.value = msg.data || '监听成功';
            isListening.value = true;
            printActionResult(true, '开始监听');
        }
    }
    catch (e) {
        console.error('[web扫描任务]解析失败:', e, jsonData);
        listenStatus.value = false;
        listenMsg.value = '监听异常';
    }
}
//HttpAddUrl添加Url
//jsonData  收到的jsondata数据
//sendToReplayMod 是否发送到重放模块,true=发送到重放模块
function HttpAddUrl(jsonData, sendToReplayMod) {
    try {
        const data = typeof jsonData === 'string'
            ? JSON.parse(jsonData)
            : jsonData;
        let count = 0;
        // 安全判断
        if (!data || !Array.isArray(data.UrlData))
            return;
        data.UrlData.forEach((item) => {
            const traffic = {
                TaskIde: item.TaskIde, //任务Ide
                IdeTraffic: item.IdeTraffic,
                Domain: item.Domain,
                URL: item.URL,
                TLS: 'HTTP',
                Selected: false,
                Title: '',
                Method: 'GET',
                ReqMIME: '',
                ResMIME: '',
                ResultCode: '0',
                StatusCode: null,
                RemoteIp: '',
                IsRequestSuccess: true,
                Proto: 'HTTP/1.1',
                RequestLength: 0,
                ResponseLength: 0,
                RequestHeadersRaw: '',
                RequestBody: '',
                ResponseHeadersRaw: '',
                ResponseBody: '',
                IsRequestModified: false,
                IsResponseModified: false,
                ElapsedMs: 0,
                RawRequestOriginal: '',
                RawResponseOriginal: '',
            };
            if (traffic.Domain.toLowerCase().includes('https://')) {
                traffic.TLS = 'HTTPS';
            }
            console.log(traffic.Domain, 'HttpAddUrl准备添加URL:', jsonData, 'webTaskConf.TaskIde', webTaskConf.TaskIde, 'traffic.TaskIde', traffic.TaskIde);
            if (webTaskConf.TaskIde === traffic.TaskIde) { //用户可能打开多个新建任务,必须任务Ide一致才添加进来
                if (traffic.Domain !== '') {
                    count++;
                    traffic._rowIndex = (HttpTaskListTableData.value?.length ?? 0) + 1; // 行号
                    HttpTaskListTableData.value.push(traffic); // 加入表格
                    console.log('HttpAddUrl准备添加URL HttpTaskListTableData:', HttpTaskListTableData);
                }
            }
        });
        (0, tools_1.Log)(`批量导入完成，共导入 ${count} 条`, '', 0);
    }
    catch (e) {
        console.error('[web扫描任务]解析被动代理流量数据错误:', e, jsonData);
    }
}
//HTTP被动代理流量解析
//jsonData  收到的jsondata数据
//sendToReplayMod 是否发送到重放模块,true=发送到重放模块
function HttpForwardTraffic(jsonData, sendToReplayMod) {
    try {
        console.log('HttpForwardTraffic 被动代理流量===jsonData 内容:', jsonData);
        const traffic = typeof jsonData === 'string'
            ? JSON.parse(jsonData)
            : jsonData;
        if (!traffic || !traffic.IdeTraffic)
            return;
        if (traffic.TaskIde === webTaskConf.TaskIde) { //必须是当前任务才添加流量数据包
            traffic._rowIndex = (HttpTaskListTableData.value?.length ?? 0) + 1; // 加这一行
            HttpTaskListTableData.value.push(traffic);
            if (sendToReplayMod === true) { //需要发送数据到重放模块
                eventBus_1.default.emit('newTask:sendToReplayHTTP', traffic);
            }
        }
    }
    catch (e) {
        console.error('[web扫描任务]解析被动代理流量数据错误:', e, jsonData);
    }
}
//websocket被动代理流量解析
function WebsocketForwardTraffic(jsonData) {
    try {
        console.log('WebsocketTaskListTableData ===jsonData 内容:', jsonData);
        const traffic = typeof jsonData === 'string'
            ? JSON.parse(jsonData)
            : jsonData;
        if (!traffic || !traffic.IdeTraffic)
            return;
        if (webTaskConf.TaskIde === traffic.TaskIde) {
            WebsocketTaskListTableData.value.push(traffic);
            console.log('WebsocketTaskListTableData 内容:', WebsocketTaskListTableData.value);
        }
    }
    catch (e) {
        console.error('[WebSocket解析错误]:', e, jsonData);
    }
}
//SSE被动代理流量解析
function SSEForwardTraffic(jsonData) {
    try {
        console.log('SSETaskListTableData ===jsonData 内容:', jsonData);
        const traffic = typeof jsonData === 'string'
            ? JSON.parse(jsonData)
            : jsonData;
        if (!traffic || !traffic.IdeTraffic)
            return;
        if (webTaskConf.TaskIde === traffic.TaskIde) {
            SSETaskListTableData.value.push(traffic);
            console.log('SSETaskListTableData 内容:', SSETaskListTableData.value);
        }
    }
    catch (e) {
        console.error('[SSE解析错误]:', e, jsonData);
    }
}
//启动被动流量停止监听 ok = true成功
function webScanTaskStopListen(jsonData, TaskIde, ok) {
    try {
        const msg = typeof jsonData === 'string'
            ? JSON.parse(jsonData)
            : jsonData;
        //加这个校验
        if (TaskIde && TaskIde !== webTaskConf.TaskIde)
            return;
        if (msg.success === false || ok === false) {
            alert_1.$alert.error('Error', msg.message + msg.error, 15000);
            printActionResult(false, '停止监听失败');
        }
        else {
            isListening.value = false;
            listenStatus.value = null;
            listenMsg.value = msg.data || '停止监听成功';
            printActionResult(true, '停止监听成功');
        }
    }
    catch (e) {
        console.error('[web扫描任务]解析失败:', e, jsonData);
        listenStatus.value = false;
        listenMsg.value = '监听异常';
    }
}
//扫描节点断开Tcp连接处理
function webScanNodeDisTaskStopListen(taskIde) {
    if (taskIde === webTaskConf.TaskIde) {
        isListening.value = false;
        listenStatus.value = null;
        printActionResult(true, '停止监听成功');
    }
}
// ============================================================
// ===== 收到JSON数据时，解析并更新整个 webTaskConf ===========
// ============================================================
function WebTaskSetDataJson(jsonData) {
    // WebTaskSetDataJson 里缺少这一行
    webTaskConf.TaskIde = jsonData.TaskIde ?? '';
    webTaskConf.CaptureDownProxyAddress = jsonData.CaptureDownProxyAddress ?? '';
    webTaskConf.SecTestProxyAddress = jsonData.SecTestProxyAddress ?? '';
    webTaskConf.ScanNodeMitmProxyPort = jsonData.ScanNodeMitmProxyPort ?? '8890';
    webTaskConf.MitmProxyAuthUser = jsonData.MitmProxyAuthUser ?? '';
    webTaskConf.MitmProxyAuthPass = jsonData.MitmProxyAuthPass ?? '';
    webTaskConf.ScanNodeArr = Array.isArray(jsonData.ScanNodeArr) ? jsonData.ScanNodeArr : [];
    webTaskConf.DefMatchReplacementRules = Array.isArray(jsonData.DefMatchReplacementRules) ? jsonData.DefMatchReplacementRules : [];
    webTaskConf.DefDomainListBlackWhite = Array.isArray(jsonData.DefDomainListBlackWhite) ? jsonData.DefDomainListBlackWhite : [];
    webTaskConf.HostsContent = jsonData.HostsContent ?? '';
    webTaskConf.SkipScanDomainIP = jsonData.SkipScanDomainIP ?? '';
    webTaskConf.GlobalCookies = jsonData.GlobalCookies ?? '';
    webTaskConf.DefaultCustomProtocolHeader = jsonData.DefaultCustomProtocolHeader ?? '';
    webTaskConf.ScanPriority = jsonData.ScanPriority ?? 'medium';
    webTaskConf.ScanConcurrency = jsonData.ScanConcurrency ?? 10;
    webTaskConf.RetryCount = jsonData.RetryCount ?? 3;
    webTaskConf.Timeout = jsonData.Timeout ?? 30;
    webTaskConf.PageEncoding = jsonData.PageEncoding ?? 'Auto';
    webTaskConf.EncodingGroups = [];
    webTaskConf.RefreshCookie = jsonData.RefreshCookie ?? false;
    webTaskConf.TaskName = jsonData.TaskName ?? '';
    webTaskConf.TaskRemark = jsonData.TaskRemark ?? '';
    webTaskConf.extensionShowEnabled = false; // ← 新增：是否启用"仅显示"扩展名过滤
    webTaskConf.extensionHideEnabled = false; // ← 新增：是否启用"不显示"扩展名过滤
    webTaskConf.ISMultiNodeScan = true; //默认启用多节点分布扫描
    // 漏洞模版：根据 SelectedVulnIdsAdd 还原勾选状态
    const vulnTemplates = settings2TabRef.value?.vulnTemplates;
    if (Array.isArray(jsonData.SelectedVulnIds) && vulnTemplates) {
        const idSet = new Set(jsonData.SelectedVulnIds);
        vulnTemplates.forEach(v => {
            v.selected = idSet.has(v.id);
        });
    }
    // 过滤器设置
    if (jsonData.FilterSettings && typeof jsonData.FilterSettings === 'object') {
        Object.assign(webTaskConf.FilterSettings, jsonData.FilterSettings);
    }
}
// ---- 代理模式切换提示 ----
(0, vue_1.watch)(() => webTaskConf?.ProxyMode, (val) => {
    if (val !== '') {
        const tipsMap = {
            auto: '自动识别集群控制器、扫描节点部署模式分配代理模式。',
            local: '本地部署:适用于扫描节点、集群控制器均在同一台机器运行...',
            direct: 'DMZ区内网部署:适用于扫描节点、集群控制器在同一内网运行...',
            tunnel: '公网部署:适应于集群控制器部署在公网、扫描节点在内网...',
        };
        alert_1.$alert.info('说明', tipsMap[val], 15000);
    }
});
// ============================================================
// ===== 加载编辑任务数据（编辑模式初始化）====================
// ============================================================
async function loadEditTaskData(taskData) {
    EditMode = true;
    console.log('加载编辑任务数据:', taskData);
    // 先清空三个流量表格，避免残留其他任务的数据
    HttpTaskListTableData.value = [];
    WebsocketTaskListTableData.value = [];
    SSETaskListTableData.value = [];
    // 加载任务配置（传深拷贝，避免引用污染）
    WebTaskSetDataJson(JSON.parse(JSON.stringify(taskData)));
    const result = {
        CommandA: 'GetPackDetails',
        TaskIde: taskData.TaskIde,
        Data: {},
    };
    const jsonStr = JSON.stringify(result);
    //获取数据包详情
    await window.api?.TcpSend('MainGui', 'GetPackDetails', '', '', jsonStr);
}
// ============================================================
// ===== 语言切换 =============================================
// ============================================================
const updateLanguagePack = async () => {
    const result = await (0, language_1.loadTranslations)(window.api);
    Object.assign(cn, result);
};
// ---- 订阅TCP连接状态改变 ----
const unbind = tcpBus_1.default.onStatusChange((status) => {
    if (!status || typeof status !== 'object')
        return;
    const isConnected = status.connected === true;
    if (isConnected === false) {
        isListening.value = false;
        listenStatus.value = null;
        webTaskConf.ScanNodeArr = [];
    }
});
// ---- 订阅TCP数据 ----
function TcpOnReceiveGoData() {
    unsubscribeTcp = tcpBus_1.default.on('NewWebTask', (commStr1, commStr2, commStr3, commStr4, source, data) => {
        try {
            if (!data)
                return;
            let strData;
            const decoder = new TextDecoder('utf-8');
            if (typeof data === 'string') {
                strData = data;
            }
            else if (data instanceof Uint8Array || Array.isArray(data)) {
                strData = decoder.decode(new Uint8Array(data));
            }
            else {
                return;
            }
            console.log('[新建web任务]data>>', strData);
            const msg = (0, tools_1.safeParseMessage)(strData);
            if (!msg)
                return;
            console.log('[新建web任务]msg.CommandA>>', msg.CommandA);
            switch (msg.CommandA) { //公共配置,任何一个任务列表都可以获取
                case 'GetSetConfig': {
                    const confData = msg.Data;
                    const uuidConf = confData?.UUIDConf;
                    const guiConf = uuidConf?.GuiConfig;
                    const nodes = guiConf?.ScanNodeArr;
                    webTaskConf.ScanNodeArr = Array.isArray(nodes) ? nodes : [];
                    GConfig.PageEncoding = uuidConf?.PageEncoding ?? 'Auto'; //页面编码设置
                    const guiNodes = guiConf?.GuiScanNodeArr;
                    GConfig.GuiScanNode = Array.isArray(guiNodes) ? guiNodes : [];
                    console.log('guiNodes>', guiNodes);
                    break;
                }
                case 'NewWebTaskConfig': {
                    // ---- 提到这里，在 TaskIde 过滤之前处理 ----
                    // 只处理：TaskIde 为空（初始推送）OR TaskIde 匹配本任务
                    const incomingTaskIde = msg.Data?.TaskIde ?? (msg.TaskIde ?? '');
                    const myTaskIde = webTaskConf.TaskIde ?? '';
                    if (incomingTaskIde === '' || myTaskIde === '' || incomingTaskIde === myTaskIde) {
                        console.log('[进入webScanTaskDefConf函数]msg.CommandA>>', msg.CommandA);
                        if (msg.Data)
                            webScanTaskDefConf(msg.Data);
                        if (!webTaskConf.ScheduleTask.Type) {
                            webTaskConf.ScheduleTask = structuredClone((0, vue_1.toRaw)(scheduleTaskCache));
                        }
                    }
                    return; // 处理完直接 return，不再走下面的逻辑
                }
                case 'SaveWebTask-err': //新建Web扫描任务错误
                    if (!isInitialized.value)
                        return;
                    alert_1.$alert.error('Error', msg.Data, 5000);
                    break;
                case 'SaveTask-suss': //新建Web扫描任务成功
                    if (!isInitialized.value)
                        return;
                    if (msg.TaskIde === webTaskConf.TaskIde) {
                        alert_1.$alert.info('Save Suss', msg.Data, 3000);
                        if (EditMode === true) { //编辑模式,需要把新建web任务组件关闭
                            setTimeout(() => {
                                emit('closeEditTask', webTaskConf.TaskIde);
                            }, 0);
                            return;
                        }
                        //记录上次用户选择的定时任务
                        scheduleTaskCache = structuredClone((0, vue_1.toRaw)(webTaskConf.ScheduleTask));
                        webTaskConf.TaskIde = '';
                        HttpTaskListTableData.value = [];
                        WebsocketTaskListTableData.value = [];
                        SSETaskListTableData.value = [];
                    }
                    break;
                case 'forwardToGuiNode': //来自其他Gui转发的数据
                    console.log('[新建web任务]来自其他Gui转发的数据>>', msg.Data);
                    if (msg.Data)
                        HttpForwardTraffic(msg.Data, true);
                    break;
            }
            // 未初始化完成前，丢弃所有TCP消息 会修改运行状态的指令，必须等初始化完成才能处理
            const listenStateCommands = [
                'newWebTaskStartListenSuccess',
                'newWebTaskStartListenErr',
                'newWebTaskStopListenSuccess',
                'newWebTaskStopListenErr',
                'newWebTaskStopListenTcpDis',
                'proxyHttpData',
                'proxyWebsocketData',
                'proxySSEData',
                'taskUrls',
                'forwardToGuiNode',
            ];
            if (!isInitialized.value && listenStateCommands.includes(msg.CommandA)) {
                console.log('[NewWebTask] 初始化未完成，丢弃消息:', msg.CommandA);
                return;
            }
            if (msg.TaskIde && msg.TaskIde !== webTaskConf.TaskIde) {
                if (webTaskConf.TaskIde !== '') {
                    console.log(`[NewWebTask] 忽略非本任务消息: ${msg.Data?.TaskIde} != ${webTaskConf.TaskIde}`);
                    return;
                }
            }
            switch (msg.CommandA) {
                case 'newWebTaskStartListenErr':
                    if (msg.Data)
                        webScanTaskStartListen(msg.Data, msg.TaskIde ?? '', false);
                    break;
                case 'newWebTaskStartListenSuccess':
                    if (msg.Data)
                        webScanTaskStartListen(msg.Data, msg.TaskIde ?? '', true);
                    break;
                case 'newWebTaskStopListenErr':
                    if (msg.Data)
                        webScanTaskStopListen(msg.Data, msg.TaskIde ?? '', false);
                    break;
                case 'newWebTaskStopListenTcpDis':
                    webScanNodeDisTaskStopListen(commStr1);
                    break;
                case 'newWebTaskStopListenSuccess':
                    if (msg.Data)
                        webScanTaskStopListen(msg.Data, msg.TaskIde ?? '', true);
                    break;
                case 'proxyHttpData':
                    if (msg.Data)
                        HttpForwardTraffic(msg.Data, false);
                    break;
                case 'taskUrls':
                    if (msg.Data)
                        HttpAddUrl(msg.Data, false);
                    break;
                case 'proxyWebsocketData':
                    if (msg.Data)
                        WebsocketForwardTraffic(msg.Data);
                    break;
                case 'proxySSEData':
                    if (msg.Data)
                        SSEForwardTraffic(msg.Data);
                    break;
            }
        }
        catch (err) {
            console.error('❌ [新建web任务] 消息处理异常:', err);
        }
    });
}
// ============================================================
// ===== 生命周期 =============================================
// ============================================================
(0, vue_1.onMounted)(async () => {
    console.log('[NewWebTask 实例创建] TaskIde:', webTaskConf.TaskIde);
    console.log('[NewWebTask 实例创建] isListening 初始值:', isListening.value);
    console.log('[NewWebTask 实例创建] editTaskData:', props.editTaskData);
    // 先订阅TCP（但此时 isInitialized=false，所有消息会被丢弃）
    TcpOnReceiveGoData();
    // 初始化任务数据
    if (props.editTaskData) {
        loadEditTaskData(props.editTaskData);
    }
    await updateLanguagePack();
    if (window.api && window.api.onLanguageChange) {
        window.api.onLanguageChange(async (_language) => {
            await updateLanguagePack();
        });
    }
    if (props.editTaskData) {
        loadEditTaskData(props.editTaskData);
    }
    // 从主进程获取 [{ group: 'Chinese', types: [...] }, ...]
    const groups = await (0, tools_1.getEncodingType)(['Uint8Array', 'None', 'Hex', 'Latin1']);
    if (groups) {
        webTaskConf.EncodingGroups = groups;
    }
    eventBus_1.default.on('update:encoding-changed', (newEncoding) => {
        GConfig.PageEncoding = newEncoding;
        console.log('[重放模块]收到编码切换通知:', newEncoding);
        // 在这里执行你的逻辑，比如刷新列表或重新解码字符串
    });
    console.log('NewWebTask 页面加载完成');
    //  最后一步：所有初始化完成，打开TCP消息接收开关
    isInitialized.value = true;
    //获取任务详情,如果任务TaskIde 为空则进行分配
    const result = {
        CommandA: 'GetTaskDetails',
        TaskIde: webTaskConf.TaskIde,
        Data: {},
    };
    const jsonStr = JSON.stringify(result);
    await window.api?.TcpSend('MainGui', 'GetTaskDetails', '', '', jsonStr);
});
(0, vue_1.onUnmounted)(() => {
    unbind();
    if (unsubscribeTcp) {
        unsubscribeTcp();
        unsubscribeTcp = null;
    }
});
(0, vue_1.onBeforeUnmount)(() => {
    if (listenStatusTimer)
        clearTimeout(listenStatusTimer);
    document.removeEventListener('mousemove', onModalDrag);
    document.removeEventListener('mouseup', stopModalDrag);
});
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
    ...{ class: "task-container" },
});
/** @type {__VLS_StyleScopedClasses['task-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "banner-text" },
});
/** @type {__VLS_StyleScopedClasses['banner-text']} */ ;
(__VLS_ctx.webTaskConf?.TaskIde);
(__VLS_ctx.editTaskData?.TaskIde);
if (__VLS_ctx.editTaskData) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "edit-mode-banner" },
    });
    /** @type {__VLS_StyleScopedClasses['edit-mode-banner']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "banner-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['banner-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.svg, __VLS_intrinsics.svg)({
        width: "16",
        height: "16",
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
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "banner-text" },
    });
    /** @type {__VLS_StyleScopedClasses['banner-text']} */ ;
    (__VLS_ctx.editTaskData?.taskName);
    (__VLS_ctx.editTaskData?.TaskIde);
}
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
            __VLS_ctx.activeMainTab = 'task';
            // @ts-ignore
            [webTaskConf, editTaskData, editTaskData, editTaskData, editTaskData, activeMainTab,];
        } },
    ...{ class: "nav-tab" },
    ...{ class: ({ active: __VLS_ctx.activeMainTab === 'task' }) },
});
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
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
(__VLS_ctx.cn.NewWebTask_ScanUrl);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeMainTab = 'settings1';
            // @ts-ignore
            [activeMainTab, activeMainTab, cn,];
        } },
    ...{ class: "nav-tab" },
    ...{ class: ({ active: __VLS_ctx.activeMainTab === 'settings1' }) },
});
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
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
(__VLS_ctx.cn.NewWebTask_TaskSet1);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeMainTab = 'settings2';
            // @ts-ignore
            [activeMainTab, activeMainTab, cn,];
        } },
    ...{ class: "nav-tab" },
    ...{ class: ({ active: __VLS_ctx.activeMainTab === 'settings2' }) },
});
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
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
    d: "M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z",
});
(__VLS_ctx.cn.NewWebTask_TaskSet2);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeMainTab = 'settings3';
            // @ts-ignore
            [activeMainTab, activeMainTab, cn,];
        } },
    ...{ class: "nav-tab" },
    ...{ class: ({ active: __VLS_ctx.activeMainTab === 'settings3' }) },
});
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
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
    r: "10",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.line)({
    x1: "2",
    y1: "12",
    x2: "22",
    y2: "12",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z",
});
(__VLS_ctx.cn.NewWebTask_TaskSet3);
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.activeMainTab = 'settings4';
            // @ts-ignore
            [activeMainTab, activeMainTab, cn,];
        } },
    ...{ class: "nav-tab" },
    ...{ class: ({ active: __VLS_ctx.activeMainTab === 'settings4' }) },
});
/** @type {__VLS_StyleScopedClasses['nav-tab']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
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
    x: "3",
    y: "11",
    width: "18",
    height: "11",
    rx: "2",
    ry: "2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.path)({
    d: "M7 11V7a5 5 0 0 1 10 0v4",
});
(__VLS_ctx.cn.NewWebTask_TaskSet4);
__VLS_asFunctionalElement1(__VLS_intrinsics.main, __VLS_intrinsics.main)({
    ...{ onContextmenu: () => { } },
    ...{ class: "main-content" },
});
/** @type {__VLS_StyleScopedClasses['main-content']} */ ;
const __VLS_0 = HTTP_WS_SSE_Tab_vue_1.default;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    ...{ 'onOpenFilter': {} },
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "scanUrlTabRef",
    cn: (__VLS_ctx.cn),
    HttpTaskListTableData: (__VLS_ctx.HttpTaskListTableData),
    WebsocketTaskListTableData: (__VLS_ctx.WebsocketTaskListTableData),
    SSETaskListTableData: (__VLS_ctx.SSETaskListTableData),
    GConfig: (__VLS_ctx.GConfig),
    filterSettings: (__VLS_ctx.webTaskConf.FilterSettings),
    webTaskConf: (__VLS_ctx.webTaskConf),
}));
const __VLS_2 = __VLS_1({
    ...{ 'onOpenFilter': {} },
    ...{ 'onSendToReplay': {} },
    ...{ 'onRowSelected': {} },
    ref: "scanUrlTabRef",
    cn: (__VLS_ctx.cn),
    HttpTaskListTableData: (__VLS_ctx.HttpTaskListTableData),
    WebsocketTaskListTableData: (__VLS_ctx.WebsocketTaskListTableData),
    SSETaskListTableData: (__VLS_ctx.SSETaskListTableData),
    GConfig: (__VLS_ctx.GConfig),
    filterSettings: (__VLS_ctx.webTaskConf.FilterSettings),
    webTaskConf: (__VLS_ctx.webTaskConf),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
let __VLS_5;
const __VLS_6 = ({ openFilter: {} },
    { onOpenFilter: (...[$event]) => {
            __VLS_ctx.isFilterVisible = true;
            // @ts-ignore
            [webTaskConf, webTaskConf, activeMainTab, cn, cn, HttpTaskListTableData, WebsocketTaskListTableData, SSETaskListTableData, GConfig, isFilterVisible,];
        } });
const __VLS_7 = ({ sendToReplay: {} },
    { onSendToReplay: (...[$event]) => {
            __VLS_ctx.openReplayWithPacket($event);
            // @ts-ignore
            [openReplayWithPacket,];
        } });
const __VLS_8 = ({ rowSelected: {} },
    { onRowSelected: (...[$event]) => {
            __VLS_ctx.onRowSelected($event);
            // @ts-ignore
            [onRowSelected,];
        } });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeMainTab === 'task') }, null, null);
var __VLS_9 = {};
var __VLS_3;
var __VLS_4;
const __VLS_11 = TaskSettings1Tab_vue_1.default;
// @ts-ignore
const __VLS_12 = __VLS_asFunctionalComponent1(__VLS_11, new __VLS_11({
    ...{ 'onStartListening': {} },
    webTaskConf: (__VLS_ctx.webTaskConf),
    isListening: (__VLS_ctx.isListening),
    listenStatus: (__VLS_ctx.listenStatus),
    listenMsg: (__VLS_ctx.listenMsg),
}));
const __VLS_13 = __VLS_12({
    ...{ 'onStartListening': {} },
    webTaskConf: (__VLS_ctx.webTaskConf),
    isListening: (__VLS_ctx.isListening),
    listenStatus: (__VLS_ctx.listenStatus),
    listenMsg: (__VLS_ctx.listenMsg),
}, ...__VLS_functionalComponentArgsRest(__VLS_12));
let __VLS_16;
const __VLS_17 = ({ startListening: {} },
    { onStartListening: (__VLS_ctx.startListening) });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeMainTab === 'settings1') }, null, null);
var __VLS_14;
var __VLS_15;
const __VLS_18 = TaskSettings2Tab_vue_1.default;
// @ts-ignore
const __VLS_19 = __VLS_asFunctionalComponent1(__VLS_18, new __VLS_18({
    ref: "settings2TabRef",
}));
const __VLS_20 = __VLS_19({
    ref: "settings2TabRef",
}, ...__VLS_functionalComponentArgsRest(__VLS_19));
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeMainTab === 'settings2') }, null, null);
var __VLS_23 = {};
var __VLS_21;
const __VLS_25 = TaskSettings3Tab_vue_1.default;
// @ts-ignore
const __VLS_26 = __VLS_asFunctionalComponent1(__VLS_25, new __VLS_25({
    webTaskConf: (__VLS_ctx.webTaskConf),
    isListening: (__VLS_ctx.isListening),
}));
const __VLS_27 = __VLS_26({
    webTaskConf: (__VLS_ctx.webTaskConf),
    isListening: (__VLS_ctx.isListening),
}, ...__VLS_functionalComponentArgsRest(__VLS_26));
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeMainTab === 'settings3') }, null, null);
const __VLS_30 = TaskSettings4Tab_vue_1.default;
// @ts-ignore
const __VLS_31 = __VLS_asFunctionalComponent1(__VLS_30, new __VLS_30({
    ...{ 'onSaveTask': {} },
    ...{ 'onSaveAndStartScan': {} },
    ...{ 'onSaveScheduledTask': {} },
    webTaskConf: (__VLS_ctx.webTaskConf),
}));
const __VLS_32 = __VLS_31({
    ...{ 'onSaveTask': {} },
    ...{ 'onSaveAndStartScan': {} },
    ...{ 'onSaveScheduledTask': {} },
    webTaskConf: (__VLS_ctx.webTaskConf),
}, ...__VLS_functionalComponentArgsRest(__VLS_31));
let __VLS_35;
const __VLS_36 = ({ SaveTask: {} },
    { onSaveTask: (__VLS_ctx.SaveTask) });
const __VLS_37 = ({ saveAndStartScan: {} },
    { onSaveAndStartScan: (__VLS_ctx.saveAndStartScan) });
const __VLS_38 = ({ SaveScheduledTask: {} },
    { onSaveScheduledTask: (__VLS_ctx.SaveScheduledTask) });
__VLS_asFunctionalDirective(__VLS_directives.vShow, {})(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.activeMainTab === 'settings4') }, null, null);
var __VLS_33;
var __VLS_34;
const __VLS_39 = FilterModal_vue_1.default;
// @ts-ignore
const __VLS_40 = __VLS_asFunctionalComponent1(__VLS_39, new __VLS_39({
    ...{ 'onUpdate:settings': {} },
    ...{ 'onApply': {} },
    visible: (__VLS_ctx.isFilterVisible),
    settings: (__VLS_ctx.webTaskConf.FilterSettings),
}));
const __VLS_41 = __VLS_40({
    ...{ 'onUpdate:settings': {} },
    ...{ 'onApply': {} },
    visible: (__VLS_ctx.isFilterVisible),
    settings: (__VLS_ctx.webTaskConf.FilterSettings),
}, ...__VLS_functionalComponentArgsRest(__VLS_40));
let __VLS_44;
const __VLS_45 = ({ 'update:settings': {} },
    { 'onUpdate:settings': (...[$event]) => {
            Object.assign(__VLS_ctx.webTaskConf.FilterSettings, $event);
            // @ts-ignore
            [webTaskConf, webTaskConf, webTaskConf, webTaskConf, webTaskConf, activeMainTab, activeMainTab, activeMainTab, activeMainTab, activeMainTab, isFilterVisible, isListening, isListening, listenStatus, listenMsg, startListening, SaveTask, saveAndStartScan, SaveScheduledTask,];
        } });
const __VLS_46 = ({ apply: {} },
    { onApply: (__VLS_ctx.onApplyFilter) });
var __VLS_42;
var __VLS_43;
// @ts-ignore
var __VLS_10 = __VLS_9, __VLS_24 = __VLS_23;
// @ts-ignore
[onApplyFilter,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    __typeEmits: {},
    __typeProps: {},
});
exports.default = {};
//# sourceMappingURL=NewWebTask.vue.js.map