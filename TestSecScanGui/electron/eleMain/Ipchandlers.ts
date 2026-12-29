/**
 * 文件路径 ./eleMain/ipcHandlers.ts
 * 注册所有 ipcMain.handle / ipcMain.on 处理器
 * 依赖：
 *   - tcpClient 实例（通过参数注入）
 *   - mainWindow 引用（通过 getter 注入，避免循环依赖）
 *   - configManager 的 getYaml / setYaml / t
 *   - httpRequest 模块
 */
'use strict';

const { ipcMain, BrowserWindow, globalShortcut,shell,dialog }: any = require('electron');
const crypto: any  = require('crypto');
const fs: any      = require('fs');
const path: any    = require('path');
const http: any  = require('http');
const https: any = require('https');
const { collectAiAttachments }: any = require('./aiAttachments');

const axios: any   = require('axios');
const fontService: any = require('./fontService');
const { getYaml, setYaml, t }: any = require('./configManager');
const { httpRequest, httpRequestChromium, sendRawHttpRequest, parseHttpResponse }: any = require('./Httprequest');
const { safeBuf }: any = require('./Tcpclient');
const { URL }: any = require('url');

const WebSocket: any = require('ws'); // 确保 ws 也已引入
const HttpsProxyAgent: any = require('https-proxy-agent');
const HttpProxyAgent: any = require('http-proxy-agent');
// 主进程→渲染层统一安全通道（2026-10-14）：裸 webContents.send 在渲染帧失效时
// 会被 Electron 内部刷满 'Error sending from webFrameMain'（外面 try/catch 拦不住）
const { sendToWindow, canSendTo }: any = require('./windowSend');

// 存储所有活跃的 WS 实例，方便后续发送消息和关闭
const activeWebSockets: Map<any, any> = new Map();
// 存储活跃的 SSE 连接，key 为 id，value 为 IncomingMessage（可调用 destroy()）
const activeSseConnections: Map<any, any> = new Map();

/**
 * 注册所有 IPC 处理器
 *
 * @param {object} opts
 * @param {()=>BrowserWindow} opts.getMainWindow  - 返回 mainWindow 的函数
 * @param {import('./Tcpclient').TcpClient} opts.tcpClient
 * @param {(channel:string,...args)=>void} opts.sendToMsg
 * @param {object} refs - 可变引用对象
 * @param {boolean} refs.vueReady
 * @param {boolean} refs.appReady
 * @param {boolean} refs.tcpConnected
 * @param {Array}   refs.messageQueue
 * @param {()=>void} opts.onAppReady  - appReadyOk 时的回调（用于连接TCP）
 */
function registerIpcHandlers({ getMainWindow, tcpClient, sendToMsg, refs, onAppReady }: any) {

    // ── 生命周期 ─────────────────────────────

    // 当前 GUI 节点 UUID（initUUID 生成，持久化 config.yaml）
    ipcMain.handle('GetGuiUuid', () => tcpClient?.uuid || '');

    // 代码审计包流式上传：renderer 只传文件路径，主进程直接把读流挂到 /tss/v2/blob，
    // 不读进内存、不 base64（企业级源码包常见数 GB）。
    ipcMain.handle('UploadAuditPackByPath', async (event: Electron.IpcMainInvokeEvent,
        taskIde: string, fileName: string, filePath: string, description: string) => {
        try {
            await tcpClient.uploadBlobByPath('codeaudit', taskIde, fileName, description || '', filePath);
            return { ok: true };
        } catch (err: any) {
            return { ok: false, error: err?.message || String(err) };
        }
    });

    // AI 渗透代理「历史任务」聊天框的附件选择（2026-12-27）：系统自带的文件 / 目录对话框，
    // 选中后在主进程读取并 base64 返回给渲染层，由渲染层随 sendUserHint 一起发。
    // 只用 Electron 自带 dialog 与 Node 内置 fs，三平台一致，用户无需安装任何工具。
    // kind：'file' 只能选文件 / 'folder' 只能选文件夹 / 其它 = 文件与文件夹混选。
    // 分开的原因：混选模式下 Windows 双击只会进入目录，用户很难表达"我要的就是这个文件夹"。
    ipcMain.handle('AiPickAttachments', async (_event: Electron.IpcMainInvokeEvent, title: string, kind?: string) => {
        try {
            const win: any = getMainWindow();
            const props: string[] = ['multiSelections', 'dontAddToRecent'];
            if (kind === 'file') props.push('openFile');
            else if (kind === 'folder') props.push('openDirectory');
            else props.push('openFile', 'openDirectory');
            const res = await dialog.showOpenDialog(win, {
                title: title || '选择文件或目录',
                properties: props,
            });
            if (res.canceled || !res.filePaths || res.filePaths.length === 0) {
                return { ok: true, cancelled: true, items: [], skipped: 0 };
            }
            const collected = collectAiAttachments(res.filePaths);
            return { ok: true, cancelled: false, items: collected.items, skipped: collected.skipped };
        } catch (err: any) {
            return { ok: false, cancelled: false, items: [], skipped: 0, error: err?.message || String(err) };
        }
    });
    
    ipcMain.on('vueLoadOkOn', (event: Electron.IpcMainEvent) => {
        console.log('[阶段一] Vue DOM 渲染完成');
        refs.vueReady = true;
    });

    ipcMain.on('appReadyOk', (event: Electron.IpcMainEvent) => {
        console.log('[阶段二] 业务初始化完成');
        refs.appReady = true;

        // 回放消息队列
        // 2026-10-14 修正两处：① 判定改用 canSendTo（含"渲染帧是否还活着"）；
        // ② 渲染帧不可用时**停止回放而不再 shift** —— 此前是无条件出队再判断，
        //    窗口那一刻不可用 ⇒ 这批消息被**静默丢弃**（队列语义本应是"等窗口好了再补发"）。
        //    渲染进程崩溃后由 windowSend 的有界重载拉起窗口，重载完成会再走一次 appReadyOk，
        //    届时这批消息得以补发。
        const win: any = getMainWindow();
        while (refs.messageQueue.length > 0) {
            if (!canSendTo(win)) break;
            const msg: any = refs.messageQueue.shift();
            sendToWindow(win, msg.channel, ...msg.args);
        }

        onAppReady();
    });

    ipcMain.handle('TcpSendData', async (event: Electron.IpcMainInvokeEvent, cmd1: string, cmd2: string, cmd3: string, cmd4: string, data: any) => {
        return tcpClient.send(cmd1, cmd2, cmd3, cmd4, safeBuf(data));
    });




    // ── HTTP 请求（高层封装）──────────────────

    /**
     * 供 Vue 调用的 HTTP 请求接口（结构化参数）
     * 默认 engine='auto'：优先走 Chromium 系统代理栈，失败自动 fallback 到原始栈
     * engine='raw'：强制原始 TCP/TLS（SOCKS5 代理时自动选此）
     * engine='chromium'：强制 Chromium 栈
     */
    ipcMain.handle('http-request-struct', async (event: Electron.IpcMainInvokeEvent, options: any) => {
        const {
            urlStr, method, postData, cookie,
            headersText, headers, allowRedirects,
            proxyUrl, timeout, maxResponseSize, ignoreCertErrors,
            engine,
        } = options;

        const { error, response, engine: usedEngine } = await httpRequest({
            urlStr, method, postData, cookie,
            headersText, headers, allowRedirects,
            proxyUrl, timeout, maxResponseSize, ignoreCertErrors,
            engine: engine || 'auto',
        });

        if (error) return { success: false, error: error.message, engine: usedEngine };

        return {
            success    : true,
            engine     : usedEngine,   // 告知 Vue 实际用了哪个引擎
            statusCode : response.StatusCode,
            status     : response.Status,
            statusLine : response.StatusLine,
            headers    : response.Headers,
            headersMap : response.HeadersMap,
            cookie     : response.Cookie,
            rawHeaders : response.RawHeaders,
            bodyBase64 : response.Body.toString('base64'),
            bodyText   : response.Body.toString('utf8'),
        };
    });

    /**
     * 原始字节重放接口（HTTP Replay 功能专用）
     * 返回完整解析结果，自动处理 chunked + gzip
     * 与原来的 http-request 保持兼容（同时新增解析字段）
     */

    /**
     * 原始字节重放接口（HTTP Replay 功能专用）
     * 修复了 Host 解析逻辑，防止出现 NaN:443 或空 Host 导致的连接失败
     */
    ipcMain.handle('http-request', async (event: Electron.IpcMainInvokeEvent, options: any) => {
        let {
            rawBase64,
            targetHost,
            isHttps,
            proxyUrl,
            timeoutMs = 30000,
            ignoreCertErrors = true
        } = options;

        // ── 1. 健壮的 Host 和 Port 提取逻辑 ──────────────────────
        let hostname: string = '';
        let port: number = isHttps ? 443 : 80;

        try {
            if (targetHost) {
                // 去掉协议头 (http:// 或 https://) 并截取路径前的部分
                let cleanHost: string = targetHost.replace(/^https?:\/\//i, '').split('/')[0];

                // 检查是否包含端口号 (例如 poc.xsssql.com:443 或 127.0.0.1:8080)
                if (cleanHost.includes(':')) {
                    const parts: string[] = cleanHost.split(':');
                    hostname = parts[0];
                    const p: number = parseInt(parts[1], 10);
                    // 只有解析出有效数字才赋值，否则保持默认
                    if (!isNaN(p)) {
                        port = p;
                    }
                } else {
                    hostname = cleanHost;
                }
            }
        } catch (err: any) {
            console.error('[解析错误] targetHost 解析失败:', err);
        }

        // 最终兜底检查
        if (!hostname) {
            return {
                success: false,
                error: `目标地址解析失败: 无法从 "${targetHost}" 提取主机名`
            };
        }

        console.log(`[RAW-SEND] 准备连接 -> ${hostname}:${port} (SSL: ${isHttps})`);

        // ── 2. 执行发送与响应解析 ──────────────────────────────
        try {
            // 将前端传来的 base64 转回原始二进制 Buffer
            const rawBytes: Buffer = Buffer.from(rawBase64, 'base64');

            // 调用底层 Socket 发送原始包
            const responseBytes: Buffer = await sendRawHttpRequest({
                rawBytes,
                hostname,
                port,
                isHttps,
                proxyUrl,
                ignoreCertErrors,
                timeoutMs,
            });

            // 解析响应（处理 chunked 传输、gzip/deflate/br 压缩解压）
            const response: any = await parseHttpResponse(responseBytes);

            return {
                success       : true,
                // 原始数据供十六进制查看器使用
                responseBase64: responseBytes.toString('base64'),
                responseText  : responseBytes.toString('latin1'),
                // 结构化数据供 UI 渲染使用
                statusCode    : response.StatusCode,
                statusLine    : response.StatusLine,
                status        : response.Status,
                headers       : response.Headers,
                headersMap    : response.HeadersMap,
                cookie        : response.Cookie,
                rawHeaders    : response.RawHeaders,
                bodyBase64    : response.Body.toString('base64'),
                bodyText      : response.Body.toString('utf8'), // 这是你需要的解压后的纯文本
            };
        } catch (err: any) {
            console.error('[HTTP-REPLAY-ERROR]', err);
            return {
                success: false,
                error: err.message || '发送原始请求时发生未知错误'
            };
        }
    });

    // ── 哈希计算 ─────────────────────────────
    ipcMain.handle('compute-hash', async (event: Electron.IpcMainInvokeEvent, { algorithm, data, encoding }: { algorithm: string, data: any, encoding?: BufferEncoding }) => {
        try {
            const hash = crypto.createHash(algorithm);
            hash.update(data);
            return { success: true, hash: hash.digest(encoding || 'hex') };
        } catch (err: any) {
            return { success: false, error: err.message };
        }
    });

    // 文件哈希：主进程流式读取文件计算，避免把整个文件读入内存
    ipcMain.handle('hash-file', async (event: Electron.IpcMainInvokeEvent, { path: filePath, algorithm, encoding, requestId }: { path: string, algorithm: string, encoding?: BufferEncoding, requestId?: string }) => {
        return new Promise((resolve) => {
            try {
                const hash = crypto.createHash(algorithm);
                const total = fs.statSync(filePath).size;
                let processed = 0;
                const stream = fs.createReadStream(filePath, { highWaterMark: 10 * 1024 * 1024 });
                stream.on('data', (chunk: any) => {
                    hash.update(chunk);
                    processed += chunk.length;
                    const percent = total > 0 ? Math.floor((processed / total) * 100) : 100;
                    if (requestId !== undefined) {
                        event.sender.send('hash-progress', { requestId, percent, processed, total });
                    }
                });
                stream.on('end', () => resolve({ success: true, hash: hash.digest(encoding || 'hex') }));
                stream.on('error', (err: any) => resolve({ success: false, error: err.message }));
            } catch (err: any) {
                resolve({ success: false, error: err.message });
            }
        });
    });

    ipcMain.handle('get-supported-hashes', async (): Promise<any> => crypto.getHashes());

    // ── 配置文件 ─────────────────────────────

    ipcMain.handle('getYaml',  (event: Electron.IpcMainInvokeEvent, key: string, defaultValue: any) => getYaml(key, defaultValue));
    ipcMain.handle('setYaml',  (event: Electron.IpcMainInvokeEvent, key: string, value: any)        => setYaml(key, value));
    ipcMain.handle('getConfig',(event: Electron.IpcMainInvokeEvent, key: string)               => getYaml(key, ''));

    // ── 语言包 ────────────────────────────────

    ipcMain.handle('GetLanguageData', async (event: Electron.IpcMainInvokeEvent, key: string, fallback: any) => t(key, fallback));

    // ── 文件系统 ─────────────────────────────

    ipcMain.handle('fs-read-file', async (event: Electron.IpcMainInvokeEvent, filePath: string, options: any) => {
        const cleanPath = filePath.replace(/^file:\/\/\/?/, '');
        if (options && options.start !== undefined) {
            const fd  = await fs.promises.open(cleanPath, 'r');
            const buf = Buffer.alloc(options.end - options.start);
            await fd.read(buf, 0, buf.length, options.start);
            await fd.close();
            return buf;
        }
        return fs.promises.readFile(cleanPath);
    });

    ipcMain.handle('fs-write-file', async (event: Electron.IpcMainInvokeEvent, filePath: string, data: any) => {
        const cleanPath = filePath.replace(/^file:\/\/\/?/, '');
        const buf = Buffer.isBuffer(data) ? data : Buffer.from(data);
        await fs.promises.writeFile(cleanPath, buf);
        return { success: true };
    });

    // 追加写（2026-10-05）：爆破列表结果导出用 —— 百万行 CSV/JSONL 分块追加，
    // 避免"先把上亿字符拼成一个字符串再落盘"的峰值内存。
    ipcMain.handle('fs-append-file', async (event: Electron.IpcMainInvokeEvent, filePath: string, data: any) => {
        const cleanPath = filePath.replace(/^file:\/\/\/?/, '');
        const buf = Buffer.isBuffer(data) ? data : Buffer.from(data);
        await fs.promises.appendFile(cleanPath, buf);
        return { success: true };
    });

    ipcMain.handle('fs-stat', async (event: Electron.IpcMainInvokeEvent, filePath: string) => {
        const cleanPath = filePath.replace(/^file:\/\/\/?/, '');
        const s = await fs.promises.stat(cleanPath);
        return { size: s.size, isFile: s.isFile(), isDirectory: s.isDirectory(), mtime: s.mtime, ctime: s.ctime };
    });

    ipcMain.handle('read-file', async (event: Electron.IpcMainInvokeEvent, filePath: string) => fs.promises.readFile(filePath, 'utf-8'));

    // ── 插件目录 ─────────────────────────────

    ipcMain.handle('get-plugins-directories', (event: Electron.IpcMainInvokeEvent, appPath: string) => {
        const pluginsPath = path.join(appPath || __dirname, '..', 'plugins');
        try {
            if (!fs.existsSync(pluginsPath)) return [];
            return fs.readdirSync(pluginsPath).filter((item: string) =>
                fs.statSync(path.join(pluginsPath, item)).isDirectory()
            );
        } catch (err: any) {
            console.error('读取 plugins 目录失败:', err);
            return [];
        }
    });

    // ── 字体 ─────────────────────────────────

    ipcMain.handle('getFonts', async () => {
        return await fontService.getSystemFonts();
    });

 /*   ipcMain.handle('getFonts', async (): Promise<any> => {
        const fonts = await fontService.getSystemFonts();
        return { fonts, count: fonts.length };
    });
*/
    // ── 开发者工具 ───────────────────────────

    ipcMain.handle('DeveloperMode', (event: Electron.IpcMainInvokeEvent, openClose: boolean) => {
        const win = getMainWindow();
        if (!win) return;
        openClose ? win.webContents.openDevTools() : win.webContents.closeDevTools();
    });

    // ── App 路径 ─────────────────────────────

    ipcMain.handle('getAppPath', (): string => {
        const { app } = require('electron');
        return app.isPackaged ? path.dirname(process.execPath) : app.getAppPath();
    });

    // 开发态判定（2026-10-09）：渲染层据此决定「设置 > 运行配置 > 开发者模式」开关的**默认值**
    //（开发态默认打开、打包态首次运行默认关闭）。
    // 与 eleMain/bootArgs.isDevRuntime 保持同一口径：app.isPackaged === false 即开发态。
    ipcMain.handle('isDevMode', (): boolean => {
        const { app } = require('electron');
        return !app.isPackaged;
    });

    // ── 语言切换 ─────────────────────────────

    ipcMain.on('change-language', (event: Electron.IpcMainEvent, language: string) => {
        console.log('语言切换:', language);
    });




    ipcMain.handle('sse-connect', (event: Electron.IpcMainInvokeEvent, options: any) => {
        const {
            id,
            url,
            method = 'GET',
            headers = {},
            body,
            rejectUnauthorized = true,
            proxyUrl,
        } = options;

        return new Promise((resolve: (value: any) => void) => {
            try {
                const parsedUrl = new URL(url);
                const isHttps   = parsedUrl.protocol === 'https:';

                // ── 构造 Agent（代理 / 普通） ──────────────────────────────
                let agent: any;
                if (proxyUrl && proxyUrl.trim()) {
                    const agentOpts = { rejectUnauthorized };
                    agent = isHttps
                        ? new HttpsProxyAgent(proxyUrl, agentOpts)
                        : new HttpProxyAgent(proxyUrl, agentOpts);
                } else {
                    agent = isHttps
                        ? new https.Agent({ rejectUnauthorized })
                        : new http.Agent();
                }

                // ── 构造请求选项 ───────────────────────────────────────────
                const reqOptions: any = {
                    hostname : parsedUrl.hostname,
                    port     : parsedUrl.port || (isHttps ? 443 : 80),
                    path     : parsedUrl.pathname + parsedUrl.search,
                    method,
                    headers  : {
                        'Accept'       : 'text/event-stream',
                        'Cache-Control': 'no-cache',
                        'Connection'   : 'keep-alive',
                        ...headers,
                    },
                    agent,
                };

                // ── 发起请求 ───────────────────────────────────────────────
                const transport = isHttps ? https : http;
                const req = transport.request(reqOptions, (res: any) => {
                    if (res.statusCode < 200 || res.statusCode >= 300) {
                        event.sender.send(`sse-error-${id}`, {
                            message: `HTTP ${res.statusCode} ${res.statusMessage}`,
                        });
                        resolve({ success: false, message: `HTTP ${res.statusCode}` });
                        return;
                    }

                    // 连接建立成功
                    activeSseConnections.set(id, res);
                    resolve({ success: true });

                    // ── 流式推送数据块 ──────────────────────────────────────
                    res.on('data', (chunk: Buffer) => {
                        // chunk 是 Buffer，转成 base64 传给渲染进程（避免结构体序列化问题）
                        event.sender.send(`sse-data-${id}`, {
                            chunk: chunk.toString('base64'),
                        });
                    });

                    res.on('end', () => {
                        event.sender.send(`sse-end-${id}`, {});
                        activeSseConnections.delete(id);
                    });

                    res.on('error', (err: any) => {
                        event.sender.send(`sse-error-${id}`, { message: err.message });
                        activeSseConnections.delete(id);
                    });
                });

                req.on('error', (err: any) => {
                    event.sender.send(`sse-error-${id}`, { message: err.message });
                    activeSseConnections.delete(id);
                    resolve({ success: false, message: err.message });
                });

                // POST body
                if (body) req.write(body);
                req.end();

            } catch (e: any) {
                resolve({ success: false, message: e.message });
            }
        });
    });

// 主动断开 SSE
    ipcMain.on('sse-disconnect', (event: Electron.IpcMainEvent, id: string) => {
        const res = activeSseConnections.get(id);
        if (res) {
            res.destroy();
            activeSseConnections.delete(id);
        }
    });


//websocket
    ipcMain.handle('ws-connect', async (event: Electron.IpcMainInvokeEvent, options: any) => {
        const { id, url, headers, rejectUnauthorized = true, proxyUrl } = options;
        try {
// ── 替换整个 agent 构建块 ──
            let agent: any = null;
            agent = new https.Agent({ rejectUnauthorized: rejectUnauthorized !== false });


            // ⭐ 核心修改：如果提供了代理地址，则创建代理 Agent
            if (proxyUrl && proxyUrl.trim() !== '') {
                console.log(`[WS] 使用代理连接: ${proxyUrl}`);
                const agentOpts = { rejectUnauthorized: rejectUnauthorized !== false };
                agent = url.startsWith('wss')
                    ? new HttpsProxyAgent(proxyUrl, agentOpts)
                    : new HttpProxyAgent(proxyUrl, agentOpts);

                // 根据目标 WS 地址的协议选择代理 Agent
                /*  if (url.startsWith('wss')) {
                    agent = new HttpsProxyAgent(proxyUrl, agentOptions);
                  } else {
                    agent = new HttpProxyAgent(proxyUrl, agentOptions);
                  }*/
            } else {
                // ws:// 不需要 agent，wss:// 才需要配置 rejectUnauthorized
                if (url.startsWith('wss')) {
                    agent = new https.Agent({ rejectUnauthorized: rejectUnauthorized !== false });
                }

                // 无代理时的普通 https agent
                /*    agent = new https.Agent({
                      rejectUnauthorized: rejectUnauthorized !== false
                    });*/
            }

            const ws = new WebSocket(url, {
                headers: headers || {},
                ...(agent ? { agent } : {}),   // ws:// 时不传 agent，避免协议冲突
            });
            /*   const ws = new WebSocket(url, {
                 headers: headers || {},
                 agent: agent // 将代理 Agent 注入
               });*/

            activeWebSockets.set(id, ws);

            ws.on('open', () => {
                event.sender.send(`ws-open-${id}`, { success: true });
            });


            ws.on('message', (data: any, isBinary: boolean) => {
                event.sender.send(`ws-message-${id}`, {
                    data,
                    isBinary
                });
            });

            ws.on('error', (err: Error) => {
                event.sender.send(`ws-error-${id}`, {
                    message: err.message
                });
            });

            ws.on('close', (code: number, reason: Buffer) => {
                event.sender.send(`ws-close-${id}`, {
                    code,
                    reason: reason?.toString()
                });
                activeWebSockets.delete(id);
            });

            return { success: true };
        } catch (e: any) {
            return { success: false, message: e.message };
        }
    });

    // 处理从 Vue 发来的发送消息请求
    ipcMain.on('ws-send', (event, { id, data, isBinary }) => {
        const ws = activeWebSockets.get(id)

        if (ws && ws.readyState === WebSocket.OPEN) {
            if (isBinary) {
                ws.send(Buffer.from(data), { binary: true })
            } else {
                ws.send(data)
            }
        }
    });

 /*   ipcMain.on('ws-send', (event: Electron.IpcMainEvent, { id, data }: { id: string, data: any }) => {
        const ws = activeWebSockets.get(id);
        if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(data);
        }
    });*/

    // 处理手动关闭
    ipcMain.on('ws-close-request', (event: Electron.IpcMainEvent, id: string) => {
        const ws = activeWebSockets.get(id);
        if (ws) ws.close();
    });

    //调用系统浏览器打开Url地址
    ipcMain.handle('open-external', async (_: Electron.IpcMainInvokeEvent, urlString: string) => {
        if (!urlString) return
        try {
            const parsedUrl = new URL(urlString)

            // 1. 限制协议：只允许 http: 和 https:
            const allowedProtocols = ['http:', 'https:']
            if (!allowedProtocols.includes(parsedUrl.protocol)) {
                console.warn(`Blocked suspicious protocol: ${parsedUrl.protocol}`)
                return
            }

            await shell.openExternal(urlString)
        } catch (e: any) {
            console.error('Invalid URL received', e)
        }
    })

    console.log('✅ IPC 处理器全部注册完成');
}




export { registerIpcHandlers };
