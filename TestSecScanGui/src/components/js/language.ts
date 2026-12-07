// language 负责 整个vue 界面的翻译功能 language.js

import { reactive } from 'vue';

// 定义语言数据结构类型
type LanguageMap = Record<string, string>;

export const LanguageDefData = reactive<LanguageMap>({
    TestResults: '测试结果',
    SystemOverview: '系统总览',
    ScanResults: '扫描结果',
    webScanData: '主机、Web扫描',
    NewWebScanTask: '新建Web任务',
    TaskList: '任务列表',
    VulnList: '漏洞列表',
    Log: '日志',
    SpecialVulnerabilities: '重放和配置',
    PathScan: '目录扫描',
    Log4jScan: 'Log4j扫描',
    Other: '其他',
    EncodeDecode: '编码解码',
    Settings: '设置',
    DynamicPlugin: '动态插件',

});

type WindowApi = {
    GetLanguageData?: (key: string, defaultValue: string) => Promise<string>;
};

export async function loadTranslations(windowApi: WindowApi): Promise<LanguageMap> {
    if (!windowApi || !windowApi.GetLanguageData) return {};

    const translations: LanguageMap = {};
    //树形框
    translations.TestResults = await windowApi.GetLanguageData("GuiHtml.Tree.TestResults", "测试结果");
    translations.SystemOverview = await windowApi.GetLanguageData("GuiHtml.Tree.SystemOverview", "系统总览");
    translations.ScanResults = await windowApi.GetLanguageData("GuiHtml.Tree.ScanResults", "扫描结果");
    translations.webScanData = await windowApi.GetLanguageData("GuiHtml.Tree.webScanData", "Web扫描");
    translations.NewWebScanTask = await windowApi.GetLanguageData("GuiHtml.Tree.NewWebScanTask", "新建Web任务");
    translations.TaskList = await windowApi.GetLanguageData("GuiHtml.Tree.TaskList", "任务列表");
    translations.VulnList = await windowApi.GetLanguageData("GuiHtml.Tree.VulnList", "漏洞列表");
    translations.Log = await windowApi.GetLanguageData("GuiHtml.Tree.Log", "日志");
    translations.SpecialVulnerabilities = await windowApi.GetLanguageData("GuiHtml.Tree.SpecialVulnerabilities", "专项漏洞");
    translations.PathScan = await windowApi.GetLanguageData("GuiHtml.Tree.PathScan", "目录扫描");
    translations.Log4jScan = await windowApi.GetLanguageData("GuiHtml.Tree.Log4jScan", "Log4j扫描");
    translations.Other = await windowApi.GetLanguageData("GuiHtml.Tree.Other", "其他");
    translations.EncodeDecode = await windowApi.GetLanguageData("GuiHtml.Tree.EncodeDecode", "编码解码");
    translations.Settings = await windowApi.GetLanguageData("GuiHtml.Tree.Settings", "设置");
    translations.DynamicPlugin = await windowApi.GetLanguageData("GuiHtml.Tree.DynamicPlugin", "动态插件");

    //新建任务
    translations.NewWebTask_filter = await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_filter", "过滤器");
    translations.NewWebTask_ScanUrl = await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_ScanUrl", "扫描Url");
    translations.NewWebTask_InterceptTab = await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_InterceptTab", "拦截数据包");
    translations.NewWebTask_TaskSet1= await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_TaskSet1", "任务设置");
    translations.NewWebTask_TaskSet2= await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_TaskSet2", "任务设置2");
    translations.NewWebTask_TaskSet3= await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_TaskSet3", "任务设置3");
    translations.NewWebTask_TaskSet4= await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_TaskSet4", "高级设置");
    translations.NewWebTask_TaskAudit= await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_TaskAudit", "代码审计");
    translations.NewWebTask_AddUrl= await windowApi.GetLanguageData("GuiHtml.NewWebTask.NewWebTask_AddUrl", "添加URL");

    return translations;
}