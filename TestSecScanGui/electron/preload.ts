//文件名:preload.ts
const { contextBridge, ipcRenderer, webUtils }: typeof import('electron') = require('electron');
const NodeWebSocket = require('ws');
const nodeFs: typeof import('fs').promises = require('fs').promises;
const fsSync: typeof import('fs') = require('fs');
const nodePrePath: typeof import('path') = require('path');


/*const {t: i18nT, getCurrentLanguageCode, changeLanguage} = require(nodePrePath.resolve(__dirname, '../electron/eleMain/configManager'));*/

const isDev: boolean = process.env.NODE_ENV === 'development';

let wsMap: Map<any, any> = new Map(); // 存储活跃的连接


// preload.js 顶部加入队列管理器
const createEventBuffer = (): {
    push: (...args: any[]) => void,
        register: (callback: (...args: any[]) => void) => void
} => {
    let buffer: any[] = [];        // 缓存未消费的事件
    // 监听器**列表**（2026-10-05 修）：原先只存一个 listener，第二次 register 会把第一次
    // **顶掉** —— 联调时在渲染进程里挂一个"帧监听"排查，直接把应用自己的 onReceiveGoData
    // 顶掉，应用从此收不到任何帧。改为扇出到所有注册者（与 tcpBus 的 fan-out 语义一致）。
    const listeners: Array<(...args: any[]) => void> = [];
    let ready: boolean = false;     // 是否有注册者

    return {
        // 主进程数据到来时调用
        push(...args: any[]): void {
            if (ready && listeners.length > 0) {
                for (const cb of listeners) {
                    cb(...args);   // 已就绪，逐个转发
                }
            } else {
                buffer.push(args);   // 未就绪，入队缓存
                console.log(`[EventBuffer] 入队缓存，当前队列长度: ${buffer.length}`);
            }
        },

        // Vue 调用 onXxx() 注册回调时触发
        register(callback: (...args: any[]) => void): void {
            listeners.push(callback);
            ready = true;
            // 回放所有缓存事件
            if (buffer.length > 0) {
                console.log(`[EventBuffer] 回放缓存事件: ${buffer.length} 条`);
                const pending: any[] = buffer.splice(0); // 取出并清空
                pending.forEach((args: any[]) => {
                    try {
                        for (const cb of listeners) cb(...args);
                    } catch (err: any) {
                        console.error('[EventBuffer] 回放事件异常:', err.stack);
                    }
                });
            }
        }
    };
};



// 为每个需要缓冲的频道创建独立缓冲器
const goDataBuffer: ReturnType<typeof createEventBuffer>  = createEventBuffer();
const msgTipsBuffer: ReturnType<typeof createEventBuffer> = createEventBuffer();

// IPC 监听写在模块顶层（只注册一次，不随 Vue 重复注册）
ipcRenderer.on('ReceiveGoData', (event: any, commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
        goDataBuffer.push(commStr1, commStr2, commStr3, commStr4, source, data);
    } catch (err: any) {
        // 手动把完整堆栈打出来
        console.error('❌ [preload.js]onReceiveGoData 回调异常，完整堆栈:', err.stack);
    }
});

ipcRenderer.on('MsgTips', (event: any, arg1: any, arg2: any, level: any) => {
    try {
        msgTipsBuffer.push(arg1, arg2, level);
    } catch (err: any) {
        // 手动把完整堆栈打出来
        console.error('❌ [preload.js]MsgTips 回调异常，完整堆栈:', err.stack);
    }

});

// 1. 为 TCP 状态创建一个新的缓冲器
const tcpStatusBuffer: ReturnType<typeof createEventBuffer> = createEventBuffer();

// 2. 监听主进程发来的状态改变事件
ipcRenderer.on('TcpStatusChange', (event: any, status: any) => {
    try {
        tcpStatusBuffer.push(status);
    } catch (err: any) {
        console.error('❌ [preload.js] TcpStatusChange 回调异常:', err.stack);
    }
});


process.on("uncaughtException", (err: any) => {
    console.error("🔥 捕获异常:", err.stack)
})

// 通过 contextBridge 安全暴露 API
contextBridge.exposeInMainWorld('api', {
    //TcpSend 为vue中发送TCP消息数据函数，用法  window.api.TcpSend('toScan',"excCommand",engine.NodeUUID,"", data);
    // 夜间模式：渲染层主题 → 主进程 nativeTheme（原生菜单/系统对话框跟随）
    setNativeTheme: (mode: string) => ipcRenderer.send('theme:native-source', mode),
    TcpSend: (command1Str: string, command2Str: string, command3Str: string, command4Str: string, msg: any) => ipcRenderer.invoke('TcpSendData',command1Str,command2Str,command3Str,command4Str, msg),//带返回值,发送成功返回true
    // 主动查询当前 TCP 连接状态（2026-09-27）：TcpStatusChange 只在变化时推送，插件页/面板
    // 启动时连接早已建立、没有新事件——没有这条查询就永远显示「未连接」
    getTcpStatus: () => ipcRenderer.invoke('tcp:status'),
    // 获取当前 GUI 节点 UUID（工具授权确认等需要绑定 GUI 用户）
    getGuiUuid: () => ipcRenderer.invoke('GetGuiUuid'),
    // 代码审计包流式上传（按路径，主进程读流直传，不 base64、不进内存）
    uploadAuditPackByPath: (taskIde: string, fileName: string, filePath: string, description: string) =>
        ipcRenderer.invoke('UploadAuditPackByPath', taskIde, fileName, filePath, description),
    // AI 历史任务聊天框：选择文件 / 目录作为提示附件（系统对话框在主进程弹出；返回 { ok, cancelled, items, skipped }）
    aiPickAttachments: (title: string, kind?: 'file' | 'folder') => ipcRenderer.invoke('AiPickAttachments', title, kind),

    // TcpSend: (command1Str,command2Str, command3Str,command4Str, message) => ipcRenderer.send('TcpSendData',command1Str,command2Str,command3Str,command4Str, message),
    send: (channel: string, data: any) => ipcRenderer.send(channel, data),

    receive: (channel: string, func: (...args: any[]) => void) => ipcRenderer.on(channel, (event, ...args) => func(...args)),

    // 监听从服务器返回的数据
    onReceive: (callback: (data: any) => void) => ipcRenderer.on('server-data', (event, data) => callback(data)),

    // 监听语言切换事件
    onLanguageChange: (callback: (language: any) => void) => ipcRenderer.on('change-language', (event, language) => callback(language)),

    // 监听「关于」菜单点击事件（2026-09-24）：主进程只发事件，弹窗由渲染层打开
    // （文案跟随界面语言实时切换，故不做成独立静态窗口，见 Windowmanager.buildMenu 注释）
    onShowAbout: (callback: () => void) => ipcRenderer.on('show-about', () => callback()),
    // 菜单「关于 → 帮助」（2026-10-20）：重新打开首次使用指引（渲染层蒙层向导）
    onShowOnboardingGuide: (callback: () => void) => ipcRenderer.on('show-onboarding-guide', () => callback()),
    // 四端版本号（2026-10-12）：界面展示用。GUI = app.getVersion()（electron-builder
    // -c.extraMetadata.version 注入）、三端 = 包内 components/manifest.json 的 version
    // —— 即构建 `--version X.Y.Z` 的真实产物版本，不再读源码里那份硬编码表。
    getAppVersions: () => ipcRenderer.invoke('app-versions:get'),
    // 菜单「关于 → 检查更新」：主进程只发事件，面板（tab 15）由渲染层打开
    onShowUpdateCheck: (callback: () => void) => ipcRenderer.on('show-update-check', () => callback()),

    // ── 自绘标题栏（2026-09-24）──────────────────────────────────────────────
    // 主窗口改为无边框（frame:false），原生标题栏与三个按钮消失，改由 TitleBar.vue 绘制。
    // 渲染层只能请求、不能直接操作窗口，故这三个动作一律交回主进程（见 eleMain/windowControls.ts）。
    windowMinimize: () => ipcRenderer.send('window:minimize'),
    windowToggleMaximize: () => ipcRenderer.send('window:toggle-maximize'),
    windowClose: () => ipcRenderer.send('window:close'),
    // 渲染层请求显示主窗口（2026-10-04）：启动画面/合规同意层就绪后由渲染层决定显示时机
    windowShow: () => ipcRenderer.send('window:show'),
    // 启动画面紧凑布局（2026-10-08 用户需求）：加载期间窗口与加载画面同尺寸，
    // 结束时还原主界面尺寸。由渲染层在显示窗口前 / 启动画面收尾时各调一次。
    windowBootCompact: () => ipcRenderer.send('window:boot-compact'),
    windowBootFinished: () => ipcRenderer.send('window:boot-finished'),
    // 启动画面高度自适应（2026-10-08 二次修正，用户反馈出现纵向滚动条）：渲染层实测卡片高度回传，
    // 主进程把窗口调成等高。只传高度——宽度是常量（= 卡片宽），传宽度会在"滚动条占宽"时形成反馈环。
    windowBootHeight: (height: number) => ipcRenderer.send('window:boot-height', height),
    // 真退出（2026-10-04）：app.quit()（触发 before-quit → 三端随退），供合规同意层"不同意并退出"用
    appQuit: () => ipcRenderer.invoke('app:quit'),
    // 窗口状态：isMac（macOS 用原生红绿灯，隐藏自绘菜单与按钮）/ isMaximized（按钮图标切换）
    getWindowState: () => ipcRenderer.invoke('window:state'),
    onWindowState: (callback: (state: any) => void) => ipcRenderer.on('window:state', (_e, state) => callback(state)),

    // ── 自绘菜单（2026-09-24）────────────────────────────────────────────────
    // 菜单**只有一份**：主进程 buildMenu() 的模板序列化成树下发，渲染层照着画；
    // 点击时只回传 id，由主进程调用该菜单项原本的 click 处理函数（见 Windowmanager.invokeMenuItem）。
    getMenuTree: () => ipcRenderer.invoke('menu:get-tree'),
    onMenuTree: (callback: (tree: any) => void) => ipcRenderer.on('menu:tree', (_e, tree) => callback(tree)),
    invokeMenuItem: (id: string) => ipcRenderer.invoke('menu:invoke', id),

    //调用vue弹窗消息
    onGlobalAlert: (cb) => {

        ipcRenderer.on(
            'globalAlert',
            (_, title, message, duration) => {
                cb(
                    title,
                    message,
                    duration
                )
            }
        )
    },

    onGlobalAlertClear: (callback: () => void) => {
        console.log('preload收到 clearGlobalAlert')
        ipcRenderer.on('clearGlobalAlert', () => {
            callback()
        })
   },



    // ── 语言包（2026-09-17）：渲染层据此切换语言并支持"改语言文件即生效" ──
    // i18nLoad(code)   读 GuiConfig/language/<code>.json（主进程受限读取，只允许合法语言代码）
    // i18nList()       列出可用语言（新增语言 = 放一个 json 文件，菜单自动出现）
    // i18nCurrent()    当前持久化语言（config.language），启动时对齐用
    // i18nEnsure(code) 语言包就绪（2026-09-19）：缺失写出内嵌包 / 版本落后合并回写 / 版本一致不动，
    //                  返回 { tree, action }（tree = 应当用于渲染的树）
    i18nLoad: (code: string) => ipcRenderer.invoke('i18n:load', code),
    i18nList: () => ipcRenderer.invoke('i18n:list'),
    i18nCurrent: () => ipcRenderer.invoke('i18n:current'),
    i18nEnsure: (code: string) => ipcRenderer.invoke('i18n:ensure', code),

    // 监听打开项目事件
    onOpenProject: (callback: (file: any) => void) => ipcRenderer.on('OpenProject', (event, file) => callback(file)),

    // 监听窗口尺寸变化
    onWindowResize: (callback: (size: { width: number, height: number }) => void) => {
        ipcRenderer.on('window-resize', (event, { width, height }) => {
            console.log('Received window-resize in preload:', width, height);
            callback({ width, height });
        });
    },


    // 建立连接
    wsConnect: (options: any) => ipcRenderer.invoke('ws-connect', options),

    // 发送数据
    wsSend: (id: string, data: any, isBinary: boolean = false) => ipcRenderer.send('ws-send', { id, data, isBinary }),

    // 断开连接
    wsClose: (id: string) => ipcRenderer.send('ws-close-request', id),

    // 监听各类事件
    onWsMessage: (id: string, cb: (data: any, isBinary: boolean) => void) => ipcRenderer.on(`ws-message-${id}`, (event, res) => cb(res.data, res.isBinary)),
    onWsError:   (id: string, cb: (err: any) => void) => ipcRenderer.on(`ws-error-${id}`,   (event, err) => cb(err)),
    onWsClose:   (id: string, cb: (code: number, reason: any) => void) => ipcRenderer.on(`ws-close-${id}`,   (event, res) => cb(res.code, res.reason)),
    onWsOpen: (id: string, cb: (res: any) => void) =>
        ipcRenderer.on(`ws-open-${id}`, (event, res) => cb(res)),

    // 清理监听器（防止切换数据包时内存泄漏）
    removeWsListeners: (id: string) => {
        ipcRenderer.removeAllListeners(`ws-message-${id}`);
        ipcRenderer.removeAllListeners(`ws-error-${id}`);
        ipcRenderer.removeAllListeners(`ws-close-${id}`);
    },

    createExWebSocket: async (options: any): Promise<any> => {
    const { url, headers, rejectUnauthorized } = options;

        const ws: any = new NodeWebSocket(url, {
        headers: headers || {},
        rejectUnauthorized: rejectUnauthorized !== false,
    });

    return new Promise((resolve, reject) => {
        ws.on('open', () => {
            resolve({
                send: (data: any) => ws.send(data),
                close: () => ws.close(),

                onMessage: (cb: (data: any, isBinary: boolean) => void) => {
                    ws.on('message', (data) => {
                        const isBinary = Buffer.isBuffer(data);

                        if (isBinary) {
                            cb(new Uint8Array(data as any), true);
                        } else {
                            cb(data.toString(), false);
                        }
                    });
                },

                onError: (cb: (msg: string) => void) => ws.on('error', (err) => cb(err.message)),

                onClose: (cb: (code: number, reason: any) => void) =>
                    ws.on('close', (code, reason) => cb(code, reason?.toString()))
            });
        });

        ws.on('error', reject);
    });
},

// ① 原始字节重放（HTTP Replay 专用）
//    对应 main.js 里的 ipcMain.handle('http-request', ...)
//    rawBase64 + targetHost 方式，服务器响应自动解析（chunked + gzip）
httpRequest: (options: any) => ipcRenderer.invoke('http-request', options),



    // ② 结构化 HTTP 请求（高层封装，无需手动拼 HTTP 报文）
    //    对应 main.js 里的 ipcMain.handle('http-request-struct', ...)
    //    直接传 urlStr / method / postData / headersText 等参数
    httpRequestStruct: (options: any) => ipcRenderer.invoke('http-request-struct', options),
    sendRawHttpRequest: (options: any) => ipcRenderer.invoke('http-request', options),
    // go 语言发来的数据
    // preload.js - 回调方式但解决堆栈问题
    onReceiveGoData: (callback: (...args: any[]) => void) => {
    goDataBuffer.register(callback);
},

    MsgTips: (callback: (...args: any[]) => void) => {
    msgTipsBuffer.register(callback);
},

    // vue渲染完成通知
    vueLoadOk: () => ipcRenderer.send('vueLoadOkOn'),

    // 业务初始化完成通知（阶段二：组件全部挂载完毕）→ 触发TCP连接
    appReady: () => ipcRenderer.send('appReadyOk'),

    // 允许 Vue 组件注册监听 TCP 状态
    onTcpStatusChange: (callback: (...args: any[]) => void) => {
    tcpStatusBuffer.register(callback);
},
    // TCP 全量帧监控（2026-09-27，tcp.monitor 插件接口数据源）：
    // main 进程在 TcpClient 收/发两个必经点挂钩子后经 'TcpMonFrame' 推来，
    // 帧 = { dir, cmd1..cmd4, source, ts, size, body, json, truncated? }（二进制帧 body=null）
    onTcpMonFrame: (callback: (frame: any) => void) => {
        ipcRenderer.on('TcpMonFrame', (_event: any, frame: any) => {
            try { callback(frame); } catch (err: any) {
                console.error('❌ [preload.js] onTcpMonFrame 回调异常:', err.stack);
            }
        });
    },
    // 帧监控总开关（2026-09-28）：渲染层在「有插件订阅 / 无插件订阅」之间切换。
    // 关闭时主进程 TcpClient 不做帧构造与广播（默认关，故不监控时零开销）。
    setTcpMonEnabled: (on: boolean) => ipcRenderer.invoke('tcp:monitorEnabled', !!on),
    // 如果你想让 Vue 主动查询当前是否就绪
    isAppReady: () => ipcRenderer.invoke('check-app-ready'),
    // 暴露读取本地json文件给vue调用
    getPluginsDirectories: () => ipcRenderer.invoke('get-plugins-directories'),
    // ============ 外部插件系统 API ============
    // 扫描插件目录并返回 manifest 校验结果列表（取代 getPluginsDirectories）
    pluginList: () => ipcRenderer.invoke('plugin:list'),
    // 插件目录一级子目录的内容指纹表 { uuid: hash }（2026-09-28）：对账基准与"是否加载成功"
    // 解耦——插件页白屏/加载失败时它依然上报，控制器才能算出缺失/陈旧/多余三类差异。
    pluginFingerprints: () => ipcRenderer.invoke('plugin:fingerprints'),
    // 受限读取插件目录内文件（只允许插件自身目录，防路径穿越）
    pluginReadFile: (pluginId: string, relPath: string) => ipcRenderer.invoke('plugin:read-file', pluginId, relPath),
    // 插件自身配置读写（持久化到 userData/pluginConfigs/<pluginId>.json）
    pluginConfigGet: (pluginId: string) => ipcRenderer.invoke('plugin-config:get', pluginId),
    pluginConfigSet: (pluginId: string, config: any) => ipcRenderer.invoke('plugin-config:set', pluginId, config),
    // 商店 GUI 插件安装到外部 SDK 插件列表（读取 GuiConfig/plugins/<uuid>/package.zip 并转换）。
    // zipBase64（2026-11-07）：控制器推送链路直接把包交给主进程落盘，路径与安装同源，
    // 避免渲染层 getAppPath() 与主进程根目录不一致导致「未找到插件包」。
    pluginInstallGui: (uuid: string, zipBase64?: string) => ipcRenderer.invoke('plugin:install-gui', uuid, zipBase64),
    // 卸载 GUI 已安装插件（删除安装副本与 package.zip，2026-09-26）
    pluginUninstallGui: (uuid: string) => ipcRenderer.invoke('plugin:uninstall-gui', uuid),
    // 插件对账清理（2026-09-27 起，2026-09-28 改指纹差集）：unknown=控制器已无包的幽灵插件、
    // stale=同名但内容指纹不一致的陈旧副本；以控制器插件目录为基准清本地
    // （打包版连运行副本一起删，dev 模式把运行副本移进 plugins/.reconcile-trash/ 回收站）
    pluginReconcileGhosts: (unknownList: string[], staleList: string[]) =>
      ipcRenderer.invoke('plugin:reconcile-ghosts', unknownList, staleList),
    // 插件安装完成通知（刷新插件 tab）。注意：主进程发送的事件名是 'plugin:installed'（冒号），
    // 此前误写成 'plugin-installed' 导致回调永远不触发（2026-09-26 修复）
    onPluginInstalled: (cb: (payload: any) => void) => ipcRenderer.on('plugin:installed', (_e, payload) => cb(payload)),
    // 插件卸载完成通知（刷新插件 tab）
    onPluginUninstalled: (cb: (payload: any) => void) => ipcRenderer.on('plugin:uninstalled', (_e, payload) => cb(payload)),
    // WASM 模板页：选择本地源码目录（返回文件清单，供树形展示与上传构建）
    selectDirectory: () => ipcRenderer.invoke('select-directory'),
    // MD 渲染「分组另存为」：只选目录（返回 { canceled, path }），标题由渲染侧按语言传入
    selectSaveDirectory: (title?: string, defaultName?: string) =>
        ipcRenderer.invoke('select-save-directory', title, defaultName),
    // 编码/解码工具：弹出系统"保存文件"对话框（返回用户选择的保存路径）
    selectSaveFile: (defaultFileName?: string) => ipcRenderer.invoke('select-save-file', defaultFileName),
    // 扫描结果「导出报告 → PDF」：把控制器产出的 HTML 交给主进程用 Chromium 打印成 PDF。
    // 返回 { ok, base64, size } 或 { ok:false, error }（HTML 是自包含静态页，不开 node 集成）。
    reportHtmlToPdf: (html: string) => ipcRenderer.invoke('report:html-to-pdf', html),
    // 编码/解码工具：弹出系统"打开文件"对话框（条码/二维码解码选择图片用）
    selectFile: () => ipcRenderer.invoke('select-file'),
            // 编码/解码工具：压缩/解压（node:zlib，供 zlib/gzip/deflate/brotli 方法使用）
            compress: (data: any, format: string) => ipcRenderer.invoke('encoding:compress', data, format),
            decompress: (data: any, format: string) => ipcRenderer.invoke('encoding:decompress', data, format),
            // 编码/解码工具：屏幕取色器（可拾取程序窗口外的颜色），返回 { canceled, hex, rgb }
            startColorPicker: () => ipcRenderer.invoke('color-picker:start'),
            // 编码/解码工具：生成自签根证书 + 域名证书（附加框填域名/IP，逗号分隔）
            generateSelfSignedCert: (domains: string[]) => ipcRenderer.invoke('cert:generate-selfsigned', domains),
            // md 文档树：把文件内容写入系统 hosts（Windows/Linux/macOS 路径不同，需管理员权限）
            setSystemHosts: (content: string) => ipcRenderer.invoke('md:set-hosts', content),
            // Hosts/DNS 管理工具插件的本机读写（2026-09-27）：读 hosts+DNS（含按网卡 dnsAdapters）/
            // 整文覆写 hosts + 设置 DNS（2026-09-28：第三参 dnsAdapters=按网卡 JSON，非空优先于全局 dns）
            hostsDnsGet: () => ipcRenderer.invoke('hostsdns:get'),
            hostsDnsSet: (hosts: string, dns: string, dnsAdapters?: string) => ipcRenderer.invoke('hostsdns:set', hosts, dns, dnsAdapters ?? ''),
            // 本机 hosts 的**实际路径**（2026-10-13）：插件目录沙箱的能力门禁要用它匹配注册表条目 ——
            // 由主进程给出，保证"门禁校验的路径"与"真正读写的文件"永远同一个（渲染层自己拼会漂移）。
            hostsDnsPath: () => ipcRenderer.invoke('hostsdns:path'),
            // 逻辑键/绝对路径 → 本机真实路径（2026-10-13，插件 SDK 的 fs.* 用：
            // 插件只写 system.hosts 这类逻辑键，跨平台由主进程解析）
            fsResolveKey: (raw: string) => ipcRenderer.invoke('fs:resolve-key', raw),
            // DNS 语义化能力（2026-10-13，插件 SDK 用；Windows 走注册表/PowerShell、macOS 走
            // scutil/networksetup —— 不是文件，故单独开一对 IPC，跨平台差异留在主进程）
            fsDnsGet: () => ipcRenderer.invoke('fs:dns-get'),
            fsDnsSet: (adaptersJSON: string) => ipcRenderer.invoke('fs:dns-set', adaptersJSON),
            // WASM 模板页：懒加载目录下一层条目（点击目录时展开）/ 上传前递归枚举全部文件
    listDirectory: (rootAbs: string, relDir: string) => ipcRenderer.invoke('list-directory', rootAbs, relDir),
    walkDirectory: (rootAbs: string) => ipcRenderer.invoke('walk-directory', rootAbs),
    // WASM 模板页：打包源码目录 + meta.yaml 为 zip（上传构建用）
    packSource: (rootAbs: string, metaYaml: string) => ipcRenderer.invoke('pack-source', { rootAbs, metaYaml }),
    readFile: (filePath: string) => ipcRenderer.invoke('read-file', filePath),
    // 爆破字典文件读取：主进程自动识别编码并转成 UTF-8 文本（3.504），recognizable=false 提示推荐 UTF-8
    readDictFile: (filePath: string) => ipcRenderer.invoke('brute:readDictFile', filePath),
    getYaml: (arg1: any, arg2: any) => ipcRenderer.invoke('getYaml', arg1, arg2),//vue3中调用例子  window.api.getYaml('config.yaml', 'someKey')
    DeveloperMode: (arg1: any) => ipcRenderer.invoke('DeveloperMode', arg1),//打开 开发者模式
    setYaml: (arg1: any, arg2: any) => ipcRenderer.invoke('setYaml', arg1, arg2),
    getFonts: () => ipcRenderer.invoke("getFonts"),//公开系统字体函数列表，给vue调用
    getAppPath: () => ipcRenderer.invoke('getAppPath'),
    // 是否开发态（2026-10-09）：渲染层用它决定「开发者模式」开关的默认值
    isDevMode: () => ipcRenderer.invoke('isDevMode'),


    // ── SSE via 主进程（支持代理 + 忽略证书） ──────────────────────
    sseConnect: (options: any) => ipcRenderer.invoke('sse-connect', options),

    sseDisconnectMain: (id: string) => ipcRenderer.send('sse-disconnect', id),

    onSseData:  (id: string, cb: (chunk: any) => void) => ipcRenderer.on(`sse-data-${id}`,  (_e, d) => cb(d.chunk)),
    onSseEnd:   (id: string, cb: () => void) => ipcRenderer.on(`sse-end-${id}`,   (_e)    => cb()),
    onSseError: (id: string, cb: (msg: string) => void) => ipcRenderer.on(`sse-error-${id}`, (_e, e) => cb(e.message)),

    removeSseListeners: (id: string) => {
    ipcRenderer.removeAllListeners(`sse-data-${id}`);
    ipcRenderer.removeAllListeners(`sse-end-${id}`);
    ipcRenderer.removeAllListeners(`sse-error-${id}`);
},

    //编码转换函数
    decode: (rawBytes: any, encoding: string, header: any) => ipcRenderer.invoke('encoding:decode', rawBytes, encoding, header),

    // 大报文 base64 后台兜底（渲染 Worker 不可用时；解码发生在主进程）
    decodePacketBase64: (b64: string, encoding: string, header: any) => ipcRenderer.invoke('packet:decodeBase64', b64, encoding, header),

    encode: (input: any, encoding: string, header: any) => ipcRenderer.invoke('encoding:encode', input, encoding, header),

// 自动检测编码
    DetectEncoding: (header: any, rawBytes: any) => ipcRenderer.invoke('encoding:detectEncoding', header, rawBytes),//自动识别编码类型，识别完成后返回编码对应的类型如 GB2312

    // 文件编码转换
    encodeFile: (filePath: string, targetEncoding: string) => ipcRenderer.invoke('encoding:encodeFile', filePath, targetEncoding),

    // 编码类型列表（支持 excludes 过滤）
    getEncodingType: (excludes: any[] = []) => ipcRenderer.invoke('encoding:getEncodingType', excludes),


    // ============ WebSocket 增强 API (支持二进制) ============
    //读写删除文件操作，用户保存重放模块数据


    replay: {
    list:   ()                     => ipcRenderer.invoke('replay:list'),
        read:   (filename: string)             => ipcRenderer.invoke('replay:read',   filename),
        write:  (filename: string, jsonData: any)   => ipcRenderer.invoke('replay:write',  filename, jsonData),
        delete: (filename: string)             => ipcRenderer.invoke('replay:delete', filename),
        selectFile: () => ipcRenderer.invoke('select-file'),
},

openExternal: (url: string) => ipcRenderer.invoke('open-external', url),//调用系统浏览器打开Url地址

    // 拖拽导入（2026-12-14）：Electron 32+ 的 File 对象不再有 .path，必须经 webUtils 取真实路径；
    // 拿到路径后由渲染层读文件（扫描URL 列表拖文件 = 右键「批量导入URL」）
    getPathForFile: (file: File) => {
        try {
            return webUtils.getPathForFile(file);
        } catch {
            return '';
        }
    },
    // xlsx 导入解压兜底：渲染层没有 DecompressionStream('deflate-raw') 时走 node:zlib
    inflateRawSync: (bytes: number[] | Uint8Array) => {
        // eslint-disable-next-line @typescript-eslint/no-var-requires
        const zlib = require('zlib');
        return new Uint8Array(zlib.inflateRawSync(Buffer.from(bytes as any)));
    },

    // 暴露css样式
    getSkinPath: (name: string) => {
    const skinDir = isDev
        ? path.join(process.cwd(), 'public', 'skins')
        : path.join(process.resourcesPath, 'skins1');
    const fullPath = path.join(skinDir, name);
    console.log('getSkinPath ->', fullPath, 'NODE_ENV=', process.env.NODE_ENV, 'isDev=', isDev);
    return fullPath;
},

    // 暴露语言包功能到 Vue
    GetLanguageData: (arg1: any, arg2: any) => ipcRenderer.invoke('GetLanguageData', arg1, arg2),
   /* loadLanguage: async (lang: string) => await loadLanguage(lang),*/

    // ============ 文件备份功能 ============
    // 创建备份文件
    createBackup: async (filePath: string) => {
    try {
        if (!fsSync.existsSync(filePath)) {
            throw new Error('原文件不存在');
        }

        let backupPath: string = `${filePath}.bak`;
        let counter: number = 1;

        // 如果 .bak 已存在，尝试 .bak1, .bak2 等
        while (fsSync.existsSync(backupPath)) {
            backupPath = `${filePath}.bak${counter}`;
            counter++;
        }

        // 复制原文件到备份文件
        await nodeFs.copyFile(filePath, backupPath);
        console.log(`✅ 备份已创建: ${backupPath}`);

        return { success: true, backupPath };
    } catch (error: any) {
        console.error('❌ 创建备份失败:', error);
        return { success: false, error: error.message };
    }
},

    // 保存文件并自动备份
    saveFileWithBackup: async (filePath: string, data: any) => {
    try {
        // 修复：写入前递归创建父目录，避免 GuiConfig/plugins/<uuid>/ 首次保存时 ENOENT
        fsSync.mkdirSync(nodePrePath.dirname(filePath), { recursive: true });

        // 如果文件已存在，先创建备份
        if (fsSync.existsSync(filePath)) {
            let backupPath: string = `${filePath}.bak`;
            let counter: number = 1;

            while (fsSync.existsSync(backupPath)) {
                backupPath = `${filePath}.bak${counter}`;
                counter++;
            }

            // 创建备份
            await nodeFs.copyFile(filePath, backupPath);
            console.log(`✅ 备份已创建: ${backupPath}`);
        }

        // 保存新文件
        await nodeFs.writeFile(filePath, data);
        console.log(`✅ 文件已保存: ${filePath}`);

        return { success: true, filePath };
    } catch (error: any) {
        console.error('❌ 保存文件失败:', error);
        return { success: false, error: error.message };
    }
},

    // 检查文件是否存在
    fileExists: (filePath: string) => {
    return fsSync.existsSync(filePath);
},

    // 获取文件信息
    getFileInfo: async (filePath: string) => {
    try {
        const stats = await nodeFs.stat(filePath);
        return {
            success: true,
            size: stats.size,
            modified: stats.mtime,
            created: stats.birthtime
        };
    } catch (error: any) {
        return { success: false, error: error.message };
    }
},


    // ============ 编码解码文件系统 API ============
    electronAPI: {
    fs: {
        readFile: async (path: string, options?: any) => {
            if (options && options.start !== undefined) {
                // 分块读取 - 修复版本
                const handle = await nodeFs.open(path, 'r');
                try {
                    const buffer = Buffer.allocUnsafe(options.end - options.start);
                    await handle.read(buffer, 0, buffer.length, options.start);
                    return buffer;
                } finally {
                    await handle.close();
                }
            }
            return await nodeFs.readFile(path);
        },
        // 追加写（2026-10-05，爆破列表流式导出用）
        appendFile: async (path: string, data: any) => {
            const clean = String(path || '').replace(/^file:\/\/\/?/, '');
            return await ipcRenderer.invoke('fs-append-file', clean, data);
        },
        // 「导出/另存为」专用落盘（2026-12-27）：与 writeFile 的区别是**不做 .bak 自动备份** ——
        // 导出到用户目录时在旁边留一堆 .bak 只会是垃圾；覆盖与否由调用方（另存为对话框 / 冲突确认）把关。
        writeFilePlain: async (path: string, data: any) => {
            const clean = String(path || '').replace(/^file:\/\/\/?/, '');
            return await ipcRenderer.invoke('fs-write-file', clean, data);
        },
        writeFile: async (path: string, data: any) => {
            // 修复：写入前递归创建父目录，避免目标目录不存在时报 ENOENT
            fsSync.mkdirSync(nodePrePath.dirname(path), { recursive: true });

            // 自动创建备份
            if (fsSync.existsSync(path)) {
                try {
                    let backupPath: string = `${path}.bak`;
                    let counter: number = 1;

                    while (fsSync.existsSync(backupPath)) {
                        backupPath = `${path}.bak${counter}`;
                        counter++;
                    }

                    await nodeFs.copyFile(path, backupPath);
                    console.log(`✅ 自动备份已创建: ${backupPath}`);
                } catch (backupError: any) {
                    console.warn('⚠️ 创建备份时出错:', backupError);
                }
            }

            return await nodeFs.writeFile(path, data);
        },
            stat: async (path: string) => {
            return await nodeFs.stat(path);
        },
            exists: (path: string) => {
            return fsSync.existsSync(path);
        }
    },
    crypto: {
        // 修复：通过主进程计算哈希，支持所有算法包括BLAKE2
        createHash: (algorithm: string) => {
            // 创建一个包装对象，收集数据后统一发送到主进程计算
            const chunks: any[] = [];
            const wrapper = {
                update: function(data: any) {
                    // 收集数据
                    if (Buffer.isBuffer(data)) {
                        chunks.push(data);
                    } else if (typeof data === 'string') {
                        chunks.push(Buffer.from(data, 'utf8'));
                    } else if (data instanceof Uint8Array) {
                        chunks.push(Buffer.from(data));
                    } else {
                        chunks.push(Buffer.from(data));
                    }
                    return wrapper; // 返回 wrapper 对象本身支持链式调用
                },

                digest: async function(encoding: string = 'hex') {
                    try {
                        // 合并所有数据
                        const combinedData = Buffer.concat(chunks);

                        // 通过IPC调用主进程计算哈希
                        const result = await ipcRenderer.invoke('compute-hash', {
                            algorithm: algorithm,
                            data: combinedData,
                            encoding: encoding
                        });

                        if (result.error) {
                            throw new Error(result.error);
                        }

                        return result.hash;
                    } catch (error: any) {
                        console.error(`❌ 哈希计算失败 (${algorithm}):`, error);
                        throw error;
                    }
                }
            };

            return wrapper;
        },

            // 获取所有支持的哈希算法（从主进程获取）
            getHashes: async () => {
            try {
                const hashes = await ipcRenderer.invoke('get-supported-hashes');
                console.log('✅ 支持的HASH算法（从主进程）:', hashes);
                return hashes;
            } catch (error: any) {
                console.error('❌ 获取支持的哈希算法失败:', error);
                // 返回一个默认列表
                return ['md5', 'sha1', 'sha256', 'sha384', 'sha512'];
            }
        },
            // 文件哈希：主进程流式读取计算，避免整个文件读入内存
            hashFile: async (path: string, algorithm: string, encoding?: string, requestId?: string) => {
            return await ipcRenderer.invoke('hash-file', { path, algorithm, encoding, requestId });
        },
            // 监听文件哈希进度（返回取消订阅函数）
            onHashProgress: (callback: (data: any) => void) => {
            const listener = (_event: any, data: any) => callback(data);
            ipcRenderer.on('hash-progress', listener);
            return () => ipcRenderer.removeListener('hash-progress', listener);
        }
    }
    },

    // ── 自动升级（2026-09-24）────────────────────────────────────────────────
    // 渲染层只做展示与触发；验签、sha256 校验、进程退出全部留在主进程
    // （见 eleMain/update/ipcUpdate.ts 的取舍说明）。
    updateGetConfig: () => ipcRenderer.invoke('update:config'),
    updateSaveConfig: (patch: any) => ipcRenderer.invoke('update:config-save', patch),
    updateCheck: (opts?: { manual?: boolean }) => ipcRenderer.invoke('update:check', opts),
    updateDownload: (pkg: any) => ipcRenderer.invoke('update:download', pkg),
    /** 取消下载（2026-11-10）：只中断传输并保留 .part，下次续传 */
    updateCancelDownload: () => ipcRenderer.invoke('update:cancel-download'),
    updateApply: (pkg: any, downloadedPath: string) => ipcRenderer.invoke('update:apply', pkg, downloadedPath),
    updateStartupCheck: () => ipcRenderer.invoke('update:startup-check'),
    // 手动应用「已在安装根目录的固定名 zip」：成功后主进程会自行退出（由更新器接管）
    updateApplyPending: () => ipcRenderer.invoke('update:apply-pending'),
    updateSkipVersion: (version: string) => ipcRenderer.invoke('update:skip', version),
    updateClearSkip: () => ipcRenderer.invoke('update:clear-skip'),
    updateOpenDir: () => ipcRenderer.invoke('update:open-dir'),
    updateUpdaterLog: () => ipcRenderer.invoke('update:updater-log'),
    // 升级事件单向广播：check-start / check-result / download-progress / download-done /
    // download-cancelled / download-ready / stage-progress / applying / error / startup-cleanup
    onUpdateEvent: (callback: (e: any) => void) => {
        const listener = (_event: any, payload: any): void => callback(payload);
        ipcRenderer.on('update:event', listener);
        return () => ipcRenderer.removeListener('update:event', listener);
    },

    // ── 三端组件：释放/守护状态（2026-10-03，eleMain/components）──────────
    // 主进程守护三端生命周期；渲染层只读状态与触发手动重启。
    componentsGetStatus: () => ipcRenderer.invoke('components:get-status'),
    componentsRestart: (name: string) => ipcRenderer.invoke('components:restart', name),
    // 运行模式切换（2026-11-10）：**本机配置 + 立即生效**。设置页改单选 / 点「注册到控制器」
    // 都走它：主进程落盘 config.yaml → 启停本机三端 → 换证书 → 重连，并按 code 回报结果。
    // 取代旧的 set-run-mode 接口（只写盘、下次启动才生效）。
    // 返回 { ok, code, message, runMode }；code: ok/mode/address/token/busy/skip/quitting/
    // not-ready/start-failed/no-token/failed
    componentsApplyRunMode: (v: { mode: string; ip?: string; port?: number; token?: string }) =>
        ipcRenderer.invoke('components:apply-run-mode', v),
    // 运行模式/控制器地址的本端镜像读取（2026-11-02）：设置页挂载时先按它渲染，
    // 控制器配置到达后再用控制器的值覆盖（分布式模式下重启仍保留上次的选择）
    componentsGetRuntimeConfig: () => ipcRenderer.invoke('components:get-runtime-config'),
    // 控制器连接地址落盘（2026-11-02）：SingleModeConfig.ControllerConnectionIP/Port 镜像到
    // 本端 config.yaml，分布式模式重启时主进程据此连接远程控制器
    componentsSetControllerConn: (v: { ip: string; port: number }) =>
        ipcRenderer.invoke('components:set-controller-conn', v),
    // GUI 手动注册到控制器（2026-11-02）：写入模式/地址/口令 → 强制换证书 → 触发重连。
    // 返回 { ok, code, message }；code: ok/address/token/not-ready/failed
    componentsRegisterController: (v: { ip: string; port: number; token: string }) =>
        ipcRenderer.invoke('components:register-controller', v),
    // 部署模式落盘（2026-10-19）：设置页在配置同步/保存时调用，把 IntranetDeploy（true=内网部署）
    // 镜像到本端 config.yaml，供下次 GUI 启动时主进程决定是否注册升级检查与三端一致性核对
    componentsSetIntranetDeploy: (on: boolean) => ipcRenderer.invoke('components:set-intranet-deploy', on),
    // 状态变化单向广播（每次状态迁移推一份全量快照）；返回取消订阅函数
    componentsOnStatus: (callback: (statuses: any[]) => void) => {
        const listener = (_event: any, statuses: any[]): void => callback(statuses);
        ipcRenderer.on('components:status', listener);
        return () => ipcRenderer.removeListener('components:status', listener);
    },

    // ── 三端文件一致性核对与推送（2026-09-25）────────────────────────────
    // 与升级模块同一边界：渲染层只**触发与展示**，读文件/算哈希/分片推送全在主进程
    // （一个 40MB 的包 ≈ 80 帧，让渲染层逐帧 invoke 会有 80 次 IPC 往返，且窗口一关就中断）。
    selfpushState: () => ipcRenderer.invoke('selfpush:state'),
    selfpushSaveConfig: (patch: any) => ipcRenderer.invoke('selfpush:config-save', patch),
    selfpushCheck: () => ipcRenderer.invoke('selfpush:check'),
    /** 向控制器索取升级服务地址（WasmServiceUrl） */
    selfpushServiceUrls: () => ipcRenderer.invoke('selfpush:service-urls'),
    /** 打开本地包目录（放包/排障） */
    selfpushOpenLocalDir: () => ipcRenderer.invoke('selfpush:open-local-dir'),
    /** 核对事件广播：start / component / progress / done / error */
    onSelfPushEvent: (callback: (e: any) => void) => {
        const listener = (_event: any, payload: any): void => callback(payload);
        ipcRenderer.on('selfpush:event', listener);
        return () => ipcRenderer.removeListener('selfpush:event', listener);
    }
});

console.log('🔍 [PRELOAD] 版本: v1.1 闭包修复版 - ' + new Date().toISOString());


// 初始化时获取并打印支持的HASH算法（异步）
(async (): Promise<void> => {
    try {
        const hashes: string[] = await ipcRenderer.invoke('get-supported-hashes');
        console.log('✅ 支持的HASH算法列表:', hashes);
        console.log('✅ 检查BLAKE2支持:');
        console.log('  - blake2b512:', hashes.includes('blake2b512'));
        console.log('  - blake2s256:', hashes.includes('blake2s256'));
    } catch (error: any) {
        console.error('❌ 获取哈希算法列表失败:', error);
    }
})();

window.addEventListener("DOMContentLoaded", (): void => {
    console.log("✅ DOMContentLoaded，api 已可用");
});
