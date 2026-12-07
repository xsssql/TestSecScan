//获取 设置页面Gui 默认配置文件数据
export async function GetSetConfig(windowApi: any): Promise<any> {
    if (!windowApi || !windowApi.getYaml) return {};

    const guiConfig: any = {};
    //树形框
    guiConfig.TestResults = await windowApi.getYaml("config.Set.PageEncoding", "0");
    guiConfig.ScanConcurrency = await windowApi.getYaml("config.Set.ScanConcurrency", "10");//扫描并发量
    guiConfig.GuiFont = await windowApi.getYaml("config.Set.GuiFont", "新宋体");//界面字体
    guiConfig.PacketFont = await windowApi.getYaml("config.Set.PacketFont", "新宋体");//数据包字体
    guiConfig.PacketFont = await windowApi.getYaml("config.Set.PacketFont", "新宋体");//数据包字体
    guiConfig.TcpKey = await windowApi.getYaml("config.Set.TcpKey", "DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4");//TCP通信的Key

    // 可以在这里继续加载更多翻译

    return guiConfig;
}