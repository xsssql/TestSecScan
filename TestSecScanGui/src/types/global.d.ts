// src/types/global.d.ts
// 根据 preload.ts 实际暴露的 window.api 统一声明，所有文件不再局部声明

export {}

declare global {
    interface Window {
        api: {
            // ── TCP ──
            setNativeTheme: (mode: string) => void;
    TcpSend: (c1: string, c2: string, c3: string, c4: string, msg: any) => Promise<boolean>
            // 代码审计包流式上传（按路径直传，不 base64、不进内存；返回 { ok, error? }）
            uploadAuditPackByPath: (taskIde: string, fileName: string, filePath: string, description: string) => Promise<{ ok: boolean, error?: string }>
            // AI 历史任务聊天框：选择文件 / 目录作为提示附件（2026-12-27）
            aiPickAttachments: (title: string, kind?: 'file' | 'folder') => Promise<{
                ok: boolean; cancelled: boolean; skipped: number; error?: string;
                items: Array<{ name: string; size: number; base64: string }>;
            }>
            send: (channel: string, data: any) => void
            receive: (channel: string, func: (...args: any[]) => void) => void
            onReceive: (callback: (data: any) => void) => void
            onReceiveGoData: (callback: (...args: any[]) => void) => void
            onGlobalAlert: (
                cb: (payload: {
                    type: 'success' | 'info' | 'warning' | 'error'
                    title: string
                    message: string
                    duration?: number
                }) => void
            ) => void
            onGlobalAlertClear: (callback: () => void) =>void
            MsgTips: (callback: (...args: any[]) => void) => void
            onTcpStatusChange: (callback: (...args: any[]) => void) => void
            // Hosts/DNS 管理工具插件：本机读写（2026-09-27）。hostsDnsPath 是主进程实际读写的
            // 路径（2026-10-13 加），供插件目录沙箱的能力门禁匹配注册表条目。
            hostsDnsGet: () => Promise<{ ok: boolean; hosts?: string; dns?: string[]; dnsAdapters?: any[]; error?: string }>
            hostsDnsSet: (hosts: string, dns: string, dnsAdapters?: string) => Promise<{ ok: boolean; error?: string }>
            hostsDnsPath: () => Promise<{ path: string; goos: string }>
            /** 逻辑键/绝对路径 → 本机真实路径（插件 SDK 的 fs.* 用；ok=false 表示未知逻辑键） */
            fsResolveKey: (raw: string) => Promise<{ ok: boolean; path: string; goos: string }>
            /** DNS 语义化能力（插件 SDK 用；跨平台差异在主进程处理） */
            fsDnsGet: () => Promise<{ ok: boolean; dnsAdapters?: any[]; error?: string }>
            fsDnsSet: (adaptersJSON: string) => Promise<{ ok: boolean; error?: string }>
            isAppReady: () => Promise<boolean>
            // 四端版本号（2026-10-12）：取产物真实版本（GUI=app.getVersion()，三端=包内清单）
            getAppVersions: () => Promise<{ gui: string; controller: string; scanner: string; aiagent: string; source: 'bundle' | 'app' }>
            vueLoadOk: () => void
            appReady: () => void

            // ── 编码 ──
            decode: (bytes: Uint8Array | Buffer | number[] | string, encoding: string, header?: string) => Promise<{ type: string; data: any }>
            encode: (input: string | Uint8Array | Buffer, encoding: string, header?: string) => Promise<{ type: string; data: any }>
            DetectEncoding: (header: string, bytes: Uint8Array | Buffer) => Promise<string>
            encodeFile: (filePath: string, targetEncoding: string) => Promise<any>
            getEncodingType: (excludes: string[]) => Promise<any[]>
            // 压缩/解压（node:zlib，供编码/解码工具的 zlib/gzip/deflate/brotli 方法使用）
            compress: (data: Uint8Array | Buffer | number[], format: string) => Promise<{ type: string; data: any; error?: string }>
            decompress: (data: Uint8Array | Buffer | number[], format: string) => Promise<{ type: string; data: any; error?: string }>
            // 屏幕取色器（可拾取程序窗口外的颜色），返回 { canceled, hex, rgb }
            startColorPicker: () => Promise<{ canceled: boolean; hex?: string; rgb?: string }>
            // 生成自签根证书 + 域名证书（附加框填域名/IP，逗号分隔），返回 PEM 文本
            generateSelfSignedCert: (domains: string[]) => Promise<{
                ok?: boolean
                error?: string
                caCert?: string
                caKey?: string
                leafCert?: string
                leafKey?: string
            }>

            // ── 文件 ──
            readFile: (filePath: string) => Promise<string>
            // 爆破字典文件读取：主进程自动识别编码并转成 UTF-8 文本（3.504）
            readDictFile: (filePath: string) => Promise<{
                ok: boolean
                text?: string
                charset?: string
                /** false = 解码结果替换符/控制符过多，编码无法识别（GUI 提示推荐 UTF-8） */
                recognizable?: boolean
                error?: string
            }>
            // 选择本地源码目录（WASM 模板页目录上传构建用），返回文件清单
            selectDirectory: () => Promise<{
                canceled: boolean
                path?: string
                name?: string
                entries?: Array<{ rel: string; abs: string; size: number; isDir: boolean }>
            }>
            // 弹出系统"保存文件"对话框（编码/解码工具保存结果、任务日志下载等），
            // 返回 { canceled, filePath? }；defaultFileName 为对话框里的默认文件名
            // （preload 的实际签名就是可选参数，此前这里漏了参数导致调用方类型不符）
            selectSaveFile: (defaultFileName?: string) => Promise<{ canceled: boolean; filePath?: string }>
            // 扫描结果「导出报告 → PDF」：把控制器产出的 HTML 交给主进程用 Chromium 打印成 PDF，
            // 返回 base64 内容（失败时 ok=false 且带 error），见 electron/eleMain/reportExport.ts
            reportHtmlToPdf: (html: string) => Promise<{ ok: boolean; base64?: string; size?: number; error?: string }>
            // 弹出系统"打开文件"对话框（条码/二维码解码选择图片用），返回文件路径或 null
            selectFile: () => Promise<string | null>
            // 懒加载目录下一层条目（点击目录时展开）
            listDirectory: (rootAbs: string, relDir: string) => Promise<{
                entries: Array<{ rel: string; abs: string; size: number; isDir: boolean }>
            }>
            // 上传前递归枚举目录内全部文件
            walkDirectory: (rootAbs: string) => Promise<{
                files: Array<{ rel: string; abs: string; size: number }>
            }>
            // 打包源码目录 + 更新后的 meta.yaml 为 zip（上传构建用），返回 base64
            packSource: (rootAbs: string, metaYaml: string) => Promise<{
                base64?: string
                size?: number
                fileCount?: number
                error?: string
            }>
            saveFileWithBackup: (filePath: string, data: any) => Promise<{ success: boolean; filePath?: string; backupPath?: string; error?: string }>
            fileExists: (filePath: string) => boolean
            createBackup: (filePath: string) => Promise<{ success: boolean; backupPath?: string; error?: string }>
            getFileInfo: (filePath: string) => Promise<any>

            // ── 皮肤 / 路径 ──
            getSkinPath: (name: string) => string
            getAppPath: () => Promise<string>
            // 是否开发态（2026-10-09）：决定「开发者模式」开关的默认值
            isDevMode: () => Promise<boolean>

            // ── HTTP / WS ──
            httpRequest: (options: any) => Promise<any>
            httpRequestStruct: (options: any) => Promise<any>
            sendRawHttpRequest: (options: any) => Promise<any>
            wsConnect: (options: any) => Promise<any>
            wsSend: (id: string, data: any, isBinary?: boolean) => void
            wsClose: (id: string) => void
            onWsMessage: (id: string, cb: (data: any, isBinary: boolean) => void) => void
            onWsError: (id: string, cb: (err: any) => void) => void
            onWsClose: (id: string, cb: (code: number, reason: any) => void) => void
            onWsOpen: (id: string, cb: (res: any) => void) => void
            removeWsListeners: (id: string) => void
            createExWebSocket: (options: any) => Promise<any>

            // ── SSE ──
            sseConnect: (options: any) => Promise<any>
            sseDisconnectMain: (id: string) => void
            onSseData: (id: string, cb: (chunk: any) => void) => void
            onSseEnd: (id: string, cb: () => void) => void
            onSseError: (id: string, cb: (msg: string) => void) => void
            removeSseListeners: (id: string) => void

            // ── 其他 ──
            getPluginsDirectories: () => Promise<any>
            getYaml: (arg1: any, arg2: any) => Promise<any>
            setYaml: (arg1: any, arg2: any) => Promise<any>
            DeveloperMode: (arg1: any) => Promise<any>
            getFonts: () => Promise<string[]>
            GetLanguageData: (arg1: any, arg2: any) => Promise<any>
            loadLanguage: (lang: string) => Promise<any>
            onLanguageChange: (callback: (language: any) => void) => void
            onShowAbout: (callback: () => void) => void
            /** 菜单「关于 → 帮助」：重新打开首次使用指引（2026-10-20） */
            onShowOnboardingGuide: (callback: () => void) => void
            // ── 自绘标题栏（2026-09-24）──
            windowMinimize: () => void
            windowToggleMaximize: () => void
            windowClose: () => void
            /** 请求显示主窗口（2026-10-04：启动画面/同意层就绪后由渲染层决定显示时机） */
            windowShow: () => void
            /** 进入启动画面紧凑布局（2026-10-08：窗口缩到加载画面尺寸；显示窗口前调用） */
            windowBootCompact: () => void
            /** 启动画面高度自适应（2026-10-08：实测卡片高度回传，窗口调成等高，避免纵向滚动条） */
            windowBootHeight: (height: number) => void
            /** 还原主界面布局（2026-10-08：启动画面结束后调用） */
            windowBootFinished: () => void
            /** 真退出 app.quit()（2026-10-04，合规同意层"不同意并退出"用；区别于 windowClose 的隐藏到托盘） */
            appQuit: () => Promise<boolean>
            getWindowState: () => Promise<{ platform: string; isMac: boolean; isMaximized: boolean; isFullScreen: boolean; hasCustomFrame: boolean }>
            onWindowState: (callback: (state: any) => void) => void
            // ── 自绘菜单（2026-09-24）──
            getMenuTree: () => Promise<any[]>
            onMenuTree: (callback: (tree: any[]) => void) => void
            invokeMenuItem: (id: string) => Promise<boolean>
            onOpenProject: (callback: (file: any) => void) => void
            onWindowResize: (callback: (size: { width: number; height: number }) => void) => void
            openExternal: (url: string) => Promise<any>

            // ── 自动升级（2026-09-24）────────────────────────────────────────
            // 渲染层只做展示与触发；验签、sha256 校验、进程退出全在主进程
            // （见 electron/eleMain/update/ipcUpdate.ts 的取舍说明）。
            // 返回结构见 electron/eleMain/update/updater.ts 的 UpdateConfig / CheckResult。
            updateGetConfig: () => Promise<any>
            updateSaveConfig: (patch: Record<string, any>) => Promise<any>
            updateCheck: (opts?: { manual?: boolean }) => Promise<any>
            updateDownload: (pkg: any) => Promise<any>
            /** 取消下载（2026-11-10）：保留 .part，下次续传；返回 {cancelled,fileName?} */
            updateCancelDownload: () => Promise<{ cancelled: boolean; fileName?: string }>
            updateApply: (pkg: any, downloadedPath: string) => Promise<any>
            updateStartupCheck: () => Promise<any>
            /** 手动应用「已放在安装根目录的固定名 zip」；成功后主进程会自行退出 */
            updateApplyPending: () => Promise<any>
            updateSkipVersion: (version: string) => Promise<any>
            updateClearSkip: () => Promise<any>
            updateOpenDir: () => Promise<string>
            updateUpdaterLog: () => Promise<string>
            /** 升级事件单向广播；返回取消订阅函数 */
            onUpdateEvent: (callback: (e: any) => void) => () => void
            /** 菜单「关于 → 检查更新」 */
            onShowUpdateCheck: (callback: () => void) => void

            // ── 三端组件：释放/守护状态（2026-10-03，eleMain/components）────
            componentsGetStatus: () => Promise<any>
            componentsRestart: (name: string) => Promise<boolean>
            /** 状态变化单向广播（全量快照）；返回取消订阅函数 */
            componentsOnStatus: (callback: (statuses: any[]) => void) => () => void
            /**
             * 运行模式切换（2026-11-10）：**本机配置 + 立即生效**。主进程负责落盘 config.yaml、
             * 启停本机三端、换证书与重连，渲染层只负责触发与展示结果。
             * code: ok / mode / address / token / busy / skip / quitting / not-ready /
             * start-failed / no-token / failed；runMode 为已落盘的实际模式（用于校正界面）
             */
            componentsApplyRunMode: (v: {
              mode: string
              ip?: string
              port?: number
              token?: string
            }) => Promise<{ ok: boolean; code: string; message: string; runMode: string } | null>

            /**
             * 运行模式/控制器地址的本端镜像读取（2026-11-02）：设置页挂载时先按它渲染，
             * 控制器配置到达后再用控制器的值覆盖（分布式模式重启仍保留上次选择）
             */
            componentsGetRuntimeConfig: () => Promise<{
              runMode: string
              controllerIP: string
              controllerPort: number
              enrollToken: string
            } | null>

            /**
             * 控制器连接地址落盘（2026-11-02）：把
             * SingleModeConfig.ControllerConnectionIP/Port 镜像到本端 config.yaml，
             * 分布式模式重启时主进程据此连接远程控制器
             */
            componentsSetControllerConn: (v: { ip: string; port: number }) => Promise<boolean>

            /**
             * GUI 手动注册到控制器（2026-11-02）：写入模式/地址/口令，强制换证书并触发重连。
             * code: ok=成功 / address=地址非法 / token=口令格式非法 / not-ready=注册通道未初始化 /
             * failed=注册失败（message 为服务端/网络原因）
             */
            componentsRegisterController: (v: { ip: string; port: number; token: string }) => Promise<{
              ok: boolean
              code: string
              message: string
            }>

            /**
             * 部署模式落盘（2026-10-19）：设置页在配置同步/保存时把 IntranetDeploy
             * （true=内网部署）镜像到本端 config.yaml，供下次 GUI 启动时主进程决定是否
             * 注册升级检查与三端一致性核对（内网部署下不注册，避免反复访问用户中心）
             */
            componentsSetIntranetDeploy: (on: boolean) => Promise<boolean>

            // ── 三端文件一致性核对与推送（2026-09-25）──────────────────────
            // 渲染层只触发与展示；读文件/算哈希/分片推送全在主进程
            // （见 electron/eleMain/selfpush/scheduler.ts 的取舍说明）。
            // 返回结构见 electron/eleMain/selfpush/types.ts 的 CheckReport / SelfPushConfig。
            selfpushState: () => Promise<any>
            selfpushSaveConfig: (patch: Record<string, any>) => Promise<any>
            selfpushCheck: () => Promise<any>
            /** 向控制器索取升级服务地址（WasmServiceUrl） */
            selfpushServiceUrls: () => Promise<any>
            selfpushOpenLocalDir: () => Promise<string>
            /** 核对事件广播；返回取消订阅函数 */
            onSelfPushEvent: (callback: (e: any) => void) => () => void

            // ── replay ──
            replay: {
                list: () => Promise<any>
                read: (filename: string) => Promise<any>
                write: (filename: string, jsonData: any) => Promise<any>
                delete: (filename: string) => Promise<any>
                selectFile: () => Promise<any>
            }

            // ── electronAPI（文件系统 + crypto，供 fileOperations.ts 使用）──
            electronAPI: {
                fs: {
                    readFile: (path: string, options?: any) => Promise<Buffer>
                    writeFile: (path: string, data: any) => Promise<void>
                    stat: (path: string) => Promise<any>
                    exists: (path: string) => boolean
                }
                crypto: {
                    createHash: (algorithm: string) => any
                    getHashes: () => Promise<string[]>
                }
            }
        }
    }
}
