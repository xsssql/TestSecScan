/**
 * 文件路径 ./eleMain/tcpClient.ts
 * 负责与 Go 控制器的 TCP 连接管理，包括：
 *   - 连接 / 断线重连
 *   - 数据分包 / 组包（startLimiter / finalDelimiter 协议）
 *   - AES-GCM 加解密
 *   - 发送封装（sendTcpData）
 */
'use strict';

const net: typeof import('net')    = require('net');
const os: typeof import('os')     = require('os');
const { aesEncryptGCM, aesDecryptGCM } = require('./aes_gcm');
const { TcpSecManager, parseTcpSecFrames, isNormalDisconnect, isCertIdentityFailure } = require('./TcpSecClient');
const { buildTcpSecFrame } = require('./tcpSecFrame');


const CONNECT_TEXT: Buffer       = Buffer.from('<!|!>');
const RECONNECT_INTERVAL: number = 10 * 1000;
// 证书身份自愈限次（2026-11-15，与 Go tcpsec.MaxIdentityRecover / MinRecoverInterval 同口径）：
// 同一进程最多自动退役证书 3 次、两次间隔至少 3 分钟——防止"令牌本身就是错的"把每轮重连
// 都变成一次删证书，日志刷爆且让人无从判断。连接成功即清零。
const RECOVER_MAX_TIMES: number = 3;
const RECOVER_MIN_INTERVAL_MS: number = 3 * 60 * 1000;

// ─────────────────────────────────────────────
// 工具函数
// ─────────────────────────────────────────────

function safeBuf(data: any): Buffer {
    if (!data) return Buffer.alloc(0);
    if (Buffer.isBuffer(data)) return data;
    if (typeof data === 'string') return Buffer.from(data, 'utf8');
    return Buffer.from(String(data), 'utf8');
}

// 计算 CRC32，与 Go 端 crc32.ChecksumIEEE 保持一致
function crc32(buf: Buffer): number {
    // CRC32 IEEE 多项式查表实现
    if (!(crc32 as any)._table) {
        (crc32 as any)._table = new Uint32Array(256);
        for (let i = 0; i < 256; i++) {
            let c: number = i;
            for (let j = 0; j < 8; j++) {
                c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
            }
            (crc32 as any)._table[i] = c;
        }
    }
    let crc: number = 0xFFFFFFFF;
    for (let i: number = 0; i < buf.length; i++) {
        crc = (crc >>> 8) ^ (crc32 as any)._table[(crc ^ buf[i]) & 0xFF];
    }
    return (crc ^ 0xFFFFFFFF) >>> 0; // 无符号32位，与 Go 保持一致
}

function getCPUUsage(): Promise<string> {
    const cpus1 = os.cpus();
    return new Promise(resolve => {
        setTimeout(() => {
            const cpus2 = os.cpus();
            let idleDiff: number = 0, totalDiff: number = 0;
            for (let i: number = 0; i < cpus1.length; i++) {
                const t1 = cpus1[i].times, t2 = cpus2[i].times;
                idleDiff  += t2.idle - t1.idle;
                totalDiff += Object.keys(t1).reduce((acc: number, key: string) => acc + (t2 as any)[key] - (t1 as any)[key], 0);
            }
            resolve(((1 - idleDiff / totalDiff) * 100).toFixed(2) + '%');
        }, 1000);
    });
}

function formatGB(bytes: number): string {
    return (bytes / 1024 / 1024 / 1024).toFixed(2) + ' GB';
}

async function getNodeInfo(version: string, uuid: string): Promise<any> {
    const totalMem: number = os.totalmem();
    const freeMem: number  = os.freemem();
    const cpuUsage: string = await getCPUUsage();
    return {
        Version: version,
        GuiNodeInfo: {
            NodeUUID  : uuid,
            NodeMem   : `${formatGB(totalMem - freeMem)} / ${formatGB(totalMem)}`,
            NodeCPU   : os.cpus().length.toString(),
            CpusAge   : cpuUsage,
            Hostname  : os.hostname(),
            NodeStatus: 'online',
            NodeName  : ''
        }
    };
}

// ─────────────────────────────────────────────
// TcpClient 类
// ─────────────────────────────────────────────

class TcpClient {
    uuid: string;
    version: string;
    getTcpKey: () => any;
    sendToMsg: (...args: any[]) => void;
    onData: (...args: any[]) => void;
    getServerAddr: () => { ip: string; port: string };
    onWarning?: () => void;
    ClearAlert?: () => void;
    /** v2 传输配置（2026-09-19）。返回 null / enable=false 时走 v1 原有路径 */
    getTcpSec?: () => any;
    /** 证书身份失败时先对齐本地控制器配置（令牌/地址），见 eleMain/components/localController.ts */
    onCertMismatch?: () => Promise<void> | void;
    _secManager: any;
    _downlink: any;

    _sendQueue: any[];
    _MAX_QUEUE: number;
    _client: any;
    _reconnectTimer: any;
    _connected: boolean;
    // 断线弹窗防刷锁（true 代表本次断开已经弹过窗了）
    _hasWarned: boolean;
    _recvBuf: Buffer;
    _recvChunks: Buffer[];
    _HEADER_SIZE: number;
    tcpReg: any;
    // 应用层心跳（2026-11-07，见 CLAUDE.md 3.996）：周期发 HeartBeat 帧 + 入站超时判定。
    // 背景（真机报障）：GUI 与控制器之间此前**没有任何应用层心跳**，连接"半开"
    // （GUI 侧不再读 socket，TCP 层却无 RST）时双方毫无感知——控制器往 GUI 回包
    // short write 失败 9 小时，GUI 任务列表冻结在断连前的快照（显示"扫描中"），
    // 用户以为扫描卡死。心跳超时即主动 destroy → 走既有 close → _scheduleReconnect，
    // 把半开的感知时间从"小时级"缩到秒级；配合渲染层重连刷新让界面自动回到真实状态。
    _heartbeatTimer: any;
    _lastInboundAt: number;
    // 证书身份自愈计数（2026-11-15）：manager 每次连接都会重建，计数必须放 TcpClient 实例上
    _recoverCount: number;
    _lastRecoverAt: number;

    constructor({
                    uuid,
                    version,
                    getTcpKey,
                    sendToMsg,
                    onData,
                    getServerAddr,
                    onWarning,
                    ClearAlert,
                    getTcpSec,
                    onCertMismatch
                }: {
        uuid: string;
        version: string;
        getTcpKey: () => any;
        sendToMsg: (...args: any[]) => void;
        onData: (...args: any[]) => void;
        getServerAddr: () => { ip: string; port: string };
        onWarning?: () => void;
        ClearAlert?: () => void;
        getTcpSec?: () => any;
        /** 证书身份失败时先对齐本地控制器配置（令牌/地址），见 eleMain/components/localController.ts */
        onCertMismatch?: () => Promise<void> | void;
    }) {
        this.uuid          = uuid;
        this.version       = version;
        this.getTcpKey     = getTcpKey;
        this.sendToMsg     = sendToMsg;
        this.onData        = onData;
        this.getServerAddr = getServerAddr;
        this.onWarning     = onWarning || (() => {});
        this.ClearAlert = ClearAlert || (() => {});
        this.getTcpSec = getTcpSec || (() => null);
        this._secManager = null;
        this._downlink = null;
        this._sendQueue    = [];
        this._MAX_QUEUE    = 50;
        this._client       = null;
        this._reconnectTimer = null;
        this._connected    = false;
        this._hasWarned    = false; //  初始化防刷锁为 false
        this._recvBuf      = Buffer.alloc(0);
        this._recvChunks   = [];
        this._HEADER_SIZE  = 12;
        this._heartbeatTimer = null;
        this._lastInboundAt = 0;
        this.onCertMismatch = onCertMismatch;
        this._recoverCount = 0;
        this._lastRecoverAt = 0;
    }

    /**
     * 证书身份自愈入口（2026-11-15，对齐 Go 侧 identity_recover.go 的闭环）：连接失败若属于
     * "本地证书对该控制器已失效"（服务端证书校验不过 / 服务端拒绝本机证书），先经
     * onCertMismatch 对齐本地控制器配置（单机部署下把本 Root 控制器的令牌/地址刷新进自身
     * 配置——控制器重装/换 CA/自动改端口后令牌可能已换新），再退役本地 node.crt + ca.crt
     * （保留 node.key），下一轮重连 ensureCertificate 会用配置里的令牌重新注册。
     *
     * 不触发的情形与 Go 一致：网络类失败（删证书没用）、409 同身份冲突（换证书只会再造互顶）。
     * 限次见 RECOVER_MAX_TIMES / RECOVER_MIN_INTERVAL_MS；连接成功即清零（见 _doConnectSec）。
     */
    async _maybeRecoverIdentity(err: any): Promise<void> {
        if (!isCertIdentityFailure(err)) return;
        const now: number = Date.now();
        if (this._recoverCount >= RECOVER_MAX_TIMES) {
            console.warn('[TcpSec] 证书身份自愈已达上限（%d 次），不再自动退役——请检查注册令牌或控制器部署', this._recoverCount);
            return;
        }
        if (this._recoverCount > 0 && now - this._lastRecoverAt < RECOVER_MIN_INTERVAL_MS) return;
        this._recoverCount += 1;
        this._lastRecoverAt = now;
        try {
            await this.onCertMismatch?.();
        } catch (e: any) {
            console.warn('[TcpSec] 对齐本地控制器配置失败（不影响退役流程）:', e?.message || e);
        }
        const retired: boolean = !!this._secManager?.recoverIdentity?.();
        if (retired) {
            // 文案走语言包（t 的兜底即默认中文）；t 取不到（异常环境）也不影响自愈主流程
            let tip = '';
            try {
                const { t } = require('./configManager');
                tip = t('MainGui.TcpRecover.Retired',
                    '本机证书对该控制器已失效（控制器重装/换 CA/换部署），已退役并准备用注册令牌重新注册（第 {n}/{max} 次）');
            } catch { /* 语言服务不可用：用默认文案 */ }
            tip = (tip || '本机证书对该控制器已失效（控制器重装/换 CA/换部署），已退役并准备用注册令牌重新注册（第 {n}/{max} 次）')
                .replace('{n}', String(this._recoverCount)).replace('{max}', String(RECOVER_MAX_TIMES));
            console.log('[TcpSec]', tip);
            this.sendToMsg('MsgTips', tip, '', 1);
        }
    }

    // ── 公共方法 ──────────────────────────────

    connect(): void {
        this._doConnect(0);
    }

    disconnect(): void {
        if (this._reconnectTimer) { clearInterval(this._reconnectTimer); this._reconnectTimer = null; }
        this._stopHeartbeat(); // 手动断开：心跳一并停（重连成功后会重新启动）
        if (this._client) { this._client.destroy(); this._client = null; }
        this._hasWarned = false; // 手动断开时重置锁
    }

    // ── TCP 全量帧监听（2026-09-27，tcp.monitor 插件接口数据源）────────────────
    // 收方向挂在 _dispatchPacket（解密+拆帧后的必经点，含主进程自身消费的帧），
    // 发方向挂在 send（唯一写 socket 封装，含注册帧/大负载）——两个方向都是"全部帧"。
    // 二进制帧（文件/图片等）body=null 只报元信息，JSON 帧附带解析结果，供监控器插件展示。

    /** 注册全量帧监听，返回取消函数 */
    onFrame(cb: (frame: any) => void): () => void {
        this._frameListeners.add(cb);
        return () => { this._frameListeners.delete(cb); };
    }

    /**
     * 帧监控总开关（2026-09-28）：由渲染层在「有插件订阅 / 无插件订阅」之间切换。
     * 只有为 true 时收/发两个必经点才构造并广播帧——没有插件在监控时不产生任何
     * 解码/扫描/JSON.parse/IPC 开销（监控器不该白占性能，重启 GUI 后也不会自己打开）。
     */
    setFrameMonitorEnabled(on: boolean): void {
        this._monEnabled = !!on;
    }

    /** 当前是否开启帧监控（供状态查询/自检） */
    isFrameMonitorEnabled(): boolean {
        return this._monEnabled;
    }

    /**
     * 当前 TCP 连接是否可用（2026-09-27，tcp:status 查询用）。
     * 此前连接状态只在「变化时」经 TcpStatusChange 推给渲染层——插件/面板启动时连接早已
     * 建立、没有新事件，拿到的永远是初始 false，表现为「一直显示未连接」。
     */
    isConnected(): boolean {
        return !!this._connected && !!this._client && !this._client.destroyed;
    }

    private _frameListeners = new Set<(frame: any) => void>();
    /** 帧监控总开关（默认关：无插件订阅时零开销，见 setFrameMonitorEnabled） */
    private _monEnabled = false;
    /** 监控 body 截断阈值：超过只给前 64KB 文本（插件 UI 无需整包，防内存/IPC 膨胀） */
    private static MON_BODY_LIMIT = 64 * 1024;

    private _emitFrame(frame: any): void {
        this._frameListeners.forEach((cb) => {
            try { cb(frame); } catch { /* 监听器异常不影响 TCP 链路 */ }
        });
    }

    /** 帧 body 的展示视图：二进制帧 → body=null；JSON 文本帧 → body + 解析结果；超长截断 */
    private _monBodyView(data: Buffer): { body: string | null; json: any; size: number; truncated?: boolean } {
        const text = data.toString('utf8');
        // 二进制判定：抽样统计 U+FFFD 替换符与不可打印控制字符（\t\r\n 除外）占比，>2% 视为二进制
        let bad = 0;
        const scan = Math.min(text.length, 4096);
        for (let i = 0; i < scan; i++) {
            const c = text.charCodeAt(i);
            if (c === 0xFFFD || (c < 0x20 && c !== 0x09 && c !== 0x0A && c !== 0x0D)) bad++;
        }
        if (scan > 0 && bad / scan > 0.02) {
            return { body: null, json: undefined, size: data.length };
        }
        const truncated = data.length > TcpClient.MON_BODY_LIMIT;
        const out = truncated ? text.slice(0, TcpClient.MON_BODY_LIMIT) : text;
        let json: any;
        try { json = JSON.parse(out); } catch { json = undefined; }
        return { body: out, json, size: data.length, truncated: truncated || undefined };
    }

    /**
     * 帧内自报 UUID。
     *
     * **必须与证书身份一致**：控制器用 v2 证书身份（SPIFFE URI 里的 UUID）做路由表键，
     * 并用它覆盖帧第 0 段；而帧第 4 段（Command4 = "回信应该给谁"）是客户端**自述**值，
     * 控制器按它路由回包（`SendToMatchedClients` / `matchTarget`）。两者一旦不同
     * （`GuiConfig/config.yaml` 被重置后重新生成了 `config.UUID`，磁盘上仍是旧身份签发的
     * 证书），控制器按自述 UUID 回包时**查不到路由表 → 静默丢弃**，界面表现为
     * "点了按钮没反应、列表永远空白"（反连平台 / POC 市场 / WASM 构建等）。
     *
     * 故一律以**证书身份**自报；尚未拿到证书（首次注册前）时退回 `config.UUID`——
     * 那种情况下证书就是用该 UUID 刚签发的，二者必然一致。
     */
    private frameUUID(): string {
        try {
            const id: any = this._secManager?.identityUUID?.();
            if (typeof id === 'string' && id.trim().length > 0) return id.trim();
        } catch { /* 证书未就绪：回退 config.UUID */ }
        return this.uuid;
    }

    send(cmd1: any, cmd2: any, cmd3: any, cmd4: any, data: any): boolean {
        // 自报身份（证书身份优先，见 frameUUID）：第 0 段与 Command4 都用它，
        // 保证与控制器路由表键一致。
        const selfId: string = this.frameUUID();
        if (!cmd4) cmd4 = selfId;

        // ★ 2026-10-13 修：`_connected === true` 与 `_client` 可用**不是同时成立的**。
        // 建链回调里先置 `_connected = true` 并推 TcpStatusChange，随后才 await 开下行流、
        // 最后才 `_client = sock` —— 渲染层收到"已连接"立刻发帧（插件沙箱声明登记就是这么发的），
        // 正落在这个窗口里：旧代码走下面那条"未连接就入队"的分支**进不去**（_connected 已是 true），
        // 而 `_client` 还是 null ⇒ 直接丢帧 + 弹一句"TCP连接已断开，发送失败"。
        // 现场表现：第一条登记请求永远等不到回包，10s 后超时（用户实测的
        // "等待 RegisterPluginFsEntryResult 响应超时"就是它）。
        // 现在两者都不满足时统一**入队**，等 _doConnect 尾部的 _flushQueue() 补发。
        if (!this._connected || !this._client || this._client.destroyed) {
            if (this._sendQueue.length >= this._MAX_QUEUE) {
                this._sendQueue.shift();
            }
            this._sendQueue.push({ cmd1, cmd2, cmd3, cmd4, data });
            console.log(`[TCP] 连接未就绪，消息已入队（当前队列长度：${this._sendQueue.length}）`);
            return false;
        }

        const payload: Buffer = Buffer.concat([
            safeBuf(selfId), CONNECT_TEXT,
            safeBuf(cmd1), CONNECT_TEXT,
            safeBuf(cmd2), CONNECT_TEXT,
            safeBuf(cmd3), CONNECT_TEXT,
            safeBuf(cmd4), CONNECT_TEXT,
            Buffer.from('0'), CONNECT_TEXT,
            safeBuf(data), CONNECT_TEXT,
        ]);

        // 发方向监控帧（tcp.monitor）：含大负载 bulk 路径；构造失败不影响发送。
        // ★ 2026-09-28：监控总开关关闭时**连帧都不构造**（_monBodyView 要 utf8 解码 + 4KB
        //   字符扫描 + JSON.parse，而收/发两个必经点是全量帧都要过的，是实打实的开销）——
        //   没有插件在监控时这一整块开销为零。
        if (this._monEnabled) {
            try {
                this._emitFrame({
                    dir: 'send', cmd1: String(cmd1 || ''), cmd2: String(cmd2 || ''),
                    cmd3: String(cmd3 || ''), cmd4: String(cmd4 || ''), source: '',
                    ts: Date.now(), ...this._monBodyView(safeBuf(data)),
                });
            } catch { /* 监控不影响主链路 */ }
        }

        // v2：TLS 已提供机密性与完整性 → 只加 8 字节长度前缀，不做 AES/CRC
        if (this._client && typeof this._client.isTcpSec === 'boolean' && this._client.isTcpSec) {
            try {
                // 大负载（如 200MB 审计包）走独立流，避免把心跳与指令堵在控制流上；
                // 其余一次写出完整帧（含压缩），避免 header/body 分两次写被并发交织。
                if (this._secManager && payload.length > 1024 * 1024) {
                    this._secManager.sendBulk(payload).catch((err: any) =>
                        console.error('[TcpSec] 大负载发送失败:', err?.message || err));
                    return true;
                }
                this._client.write(buildTcpSecFrame(payload));
                return true;
            } catch (err: any) {
                console.error('[TcpSec] 发送异常:', err);
                return false;
            }
        }

        try {
            const key = this.getTcpKey();
            const encrypted: Buffer = aesEncryptGCM(payload, key);

            const checksum: number = crc32(encrypted);

            const header: Buffer = Buffer.alloc(12);
            header.writeBigUInt64BE(BigInt(encrypted.length), 0);
            header.writeUInt32BE(checksum, 8);

            this._client.write(header);
            this._client.write(encrypted);

            return true;
        } catch (err: any) {
            this.sendToMsg('MsgTips', `TCP加密异常，请确认TcpKey一致(32字符): ${err}`, '', 1);
            console.error('TCP加密异常:', err);
            return false;
        }
    }

    // ── 内部方法 ──────────────────────────────

    _flushQueue(): void {
        if (this._sendQueue.length === 0) return;
        console.log(`[TCP] 开始冲队，共 ${this._sendQueue.length} 条消息`);
        const pending = this._sendQueue.splice(0);
        for (const { cmd1, cmd2, cmd3, cmd4, data } of pending) {
            this.send(cmd1, cmd2, cmd3, cmd4, data);
        }
    }

    _doConnect(num: number): void {
        const { ip, port } = this.getServerAddr();
        // v2 传输（TLS 1.3 双向认证 + HTTP/2）：走独立连接实现，见 TcpSecClient.ts
        const sec = this.getTcpSec?.();
        if (sec && sec.enable) {
            this._doConnectSec(sec, ip, port);
            return;
        }
        console.log(`[TCP] 连接 ${ip}:${port}`);
        const client = net.createConnection({ host: ip, port: parseInt(port, 10) }, async () => {
            console.log('[TCP] 连接成功');
            this._connected = true;
            this._hasWarned = false; // 一旦连接成功，立刻重置弹窗锁！允许下次断开时再次弹窗
            // 连接就绪即启动应用层心跳（半开连接探测，v1/v2 语义一致）
            this._startHeartbeat();
            // 清除之前的断线提示
            this.ClearAlert?.();
            console.log('ClearAlert执行完成');
            this._recvBuf = Buffer.alloc(0);
            this._recvChunks.length = 0;

            if (this._reconnectTimer) {
                clearInterval(this._reconnectTimer);
                this._reconnectTimer = null;
            }

            // ★ 顺序修正（2026-10-13，同 _doConnectSec）：注册帧必须**先于**"连接就绪"推送
            // 发出 —— 控制器要先靠 GetDefConfig 建立这条连接的身份/路由，否则渲染层抢在
            // 注册帧之前发的业务帧（插件沙箱声明登记）会被当成"来源未知"静默丢弃。
            // 上报给控制器的 GuiNodeInfo.NodeUUID 也必须用**证书身份**：控制器把它存进
            // ScanNodeArr，并据此向本 GUI 定向推送（GetSetConfig / 内置 DNSLog 特权插件配置）。
            // 用自述 config.UUID 而路由表键是证书身份时，这些推送会被静默丢弃。
            this.tcpReg = await getNodeInfo(this.version, this.frameUUID());
            this.send('MainGui', 'GetDefConfig', '', '', Buffer.from(JSON.stringify(this.tcpReg)));

            this.sendToMsg('TcpStatusChange', { connected: true, reason: 'success', ip }, '', 1);
            this._flushQueue();
        });

        client.on('data', (chunk: Buffer) => this._handleData(chunk));

        client.on('error', (err: any) => {
            // 同 v2：对端断开属预期事件 → WARN（见 isNormalDisconnect 说明）
            if (isNormalDisconnect(err)) console.warn('[TCP] 连接已断开:', err.message);
            else console.error('[TCP] 连接错误:', err.message);
            this.sendToMsg('TcpStatusChange', { connected: false, reason: 'error', message: err.message }, '', 1);
            // 只有当本次断开还没弹过窗时，才触发弹窗，并立刻上锁
            if (!this._hasWarned) {
                this._hasWarned = true;
                this.onWarning();
            }

            client.destroy();
            this._client = null;
            this._scheduleReconnect();
        });

        client.on('close', () => {
            console.log('[TCP] 连接断开');
            this._connected = false;
            this._recvBuf = Buffer.alloc(0);
            this._recvChunks.length = 0;
            this.sendToMsg('TcpStatusChange', { connected: false, reason: 'closed' }, '', 1);
            // 如果直接触发 close 没走 error，也在这里拦截一次弹窗
            if (!this._hasWarned) {
                this.onWarning();
                this._hasWarned = true;
            }
            this._scheduleReconnect();
        });

        this._client = client;
    }

    /**
     * 原始字节上传（代码审计包等大文件）：直接把文件读流挂到 /tss/v2/blob 的请求体上，
     * 不读进内存、不 base64。控制器边收边落盘，解压在后台推进。
     */
    async uploadBlobByPath(kind: string, taskIde: string, fileName: string, description: string, filePath: string): Promise<void> {
        if (!this._secManager) {
            throw new Error('尚未建立 v2 安全连接，请等待连接成功后再上传');
        }
        await this._secManager.sendBlob({ kind, taskIde, fileName, description }, filePath);
    }

    /** v2 连接：先确保证书（按需注册/续签），再建立常驻双向控制流 */
    async _doConnectSec(sec: any, ip: string, port: string): Promise<void> {
        console.log(`[TcpSec] 连接 ${ip}:${port}（TLS 1.3 双向认证 + HTTP/2）`);
        try {
            // 2026-10-03 联机调试修复：**每次连接都按当前配置重建 manager**。此前
            // `if (!this._secManager)` 只在首次构造并把 enrollToken/addr 拍成启动快照——
            // 控制器引导补写（令牌+端口写进 config.yaml）后 GUI 永远看不到，死循环报
            // "本地无可用证书且未配置注册令牌"（设计声称"每次连接重读"，实现漏了这层）。
            // manager 无持久状态（密钥在 certDir 磁盘上），重建零成本。
            this._secManager = new TcpSecManager({
                enable: true,
                addr: `${ip}:${port}`,
                enrollToken: sec.enrollToken || '',
                certDir: sec.certDir || 'GuiConfig/certs',
                serverName: sec.serverName || '',
                uuid: this.uuid,
            });
            await this._secManager.ensureCertificate();
            const sock = await this._secManager.connect();

            // ★ 2026-10-13 顺序修正（第二轮）：`_client = sock` 只是"句柄存在"，**不等于
            // "现在写帧能到达对端"**。v2 是 TLS 1.3 + HTTP/2：控制流要等 `openDownlink()`
            // 把停泊下行流建起来（h2 会话/流就绪）之后才可靠可写 —— 在那之前 `_client.write`
            // 的帧可能发不出去（或被 h2 会话重建吞掉），而对端自然不回包 ⇒ 调用方等满超时。
            // 现场形态仍然是"启动后**第一条**必失败、第二条必成功"（第一条=清单里的 Windows
            // hosts，2026-10-13 10:56 重启后仍复现）。
            // 故：句柄先赋值（供 send 判断），但**"连接就绪"信号挪到 openDownlink 之后**推 ——
            // 渲染层收到就绪信号时，传输层已经真的能写了。
            this._client = sock;
            this._hasWarned = false;
            this.ClearAlert?.();
            this._recvBuf = Buffer.alloc(0);
            this._recvChunks.length = 0;
            if (this._reconnectTimer) { clearInterval(this._reconnectTimer); this._reconnectTimer = null; }

            sock.on('data', (chunk: Buffer) => this._handleData(chunk));
            sock.on('error', (err: any) => {
                const msg: string = err?.message || String(err);
                // 对端断开（控制器重启/关停）是预期事件，上层会自动重连 → 降级为 WARN，
                // 避免真机日志里全是 ERROR 把真正的故障淹没（见 isNormalDisconnect 说明）
                if (isNormalDisconnect(err)) console.warn('[TcpSec] 连接已断开:', msg);
                else console.error('[TcpSec] 连接错误:', msg);
                this.sendToMsg('MsgTips', msg, '', 1);
                this.sendToMsg('TcpStatusChange', { connected: false, reason: 'error', message: msg }, '', 1);
                if (!this._hasWarned) { this._hasWarned = true; this.onWarning(); }
                sock.destroy();
                try { this._downlink?.close(); } catch { /* 已关 */ }
                this._downlink = null;
                this._client = null;
                this._scheduleReconnect();
            });
            sock.on('close', () => {
                console.log('[TcpSec] 连接断开');
                try { this._downlink?.close(); } catch { /* 已关 */ }
                this._downlink = null;
                this._connected = false;
                this._recvBuf = Buffer.alloc(0);
                this._recvChunks.length = 0;
                this.sendToMsg('TcpStatusChange', { connected: false, reason: 'closed' }, '', 1);
                if (!this._hasWarned) { this.onWarning(); this._hasWarned = true; }
                this._scheduleReconnect();
            });

            // 预开停泊下行流：控制器推大负载（任务日志 zip / 原始报文 / 扫描结果全量）时走它，
            // 不再占用控制流。开不出来也不致命——控制器会回落到控制流。
            try {
                this._downlink = await this._secManager.openDownlink(
                    (payload: Buffer) => this._dispatchPacket(payload));
            } catch (err: any) {
                console.warn('[TcpSec] 停泊下行流建立失败（大负载将走控制流）:', err?.message || err);
                this._downlink = null;
            }

            // ★ 顺序修正（2026-10-13 第二轮）：**注册帧必须先于"连接就绪"推送发出**。
            // 两个理由，缺一都会让"启动后第一条帧"落空：
            //   ① 控制器靠 GetDefConfig 建立这条连接的身份/路由（`RegScanNode`/`GetDefConfig`
            //      才把 conn 写进连接表）。在它之前到达的业务帧（如插件的 RegisterPluginFsEntry）
            //      控制器不认识这个来源 ⇒ 静默丢弃 ⇒ 调用方等满超时。
            //   ② `await getNodeInfo(...)` 是**异步**的：若把注册帧排在"就绪"推送之后，
            //      渲染层收到就绪立刻发的帧有可能**插在注册帧前面**（IPC 异步 vs 本地 await）。
            // 故顺序固定为：`_client = sock` → `await openDownlink`（链路可写）
            // → `_connected = true` → 直发注册帧（此刻 write 是真写、不入队）→ 推状态 → 冲队。
            // 上报给控制器的 GuiNodeInfo.NodeUUID 也必须用**证书身份**：控制器把它存进
            // ScanNodeArr，并据此向本 GUI 定向推送（GetSetConfig / 内置 DNSLog 特权插件配置）。
            // 用自述 config.UUID 而路由表键是证书身份时，这些推送会被静默丢弃。
            this._connected = true;
            this._recoverCount = 0; // 连接成功：证书身份自愈计数清零（2026-11-15）
            this.tcpReg = await getNodeInfo(this.version, this.frameUUID());
            this.send('MainGui', 'GetDefConfig', '', '', Buffer.from(JSON.stringify(this.tcpReg)));

            // 连接就绪即启动应用层心跳（半开连接探测，见 _startHeartbeat 说明）
            this._startHeartbeat();

            // 注册帧已出 ⇒ 此刻才推"连接就绪"："渲染层看到已连接"从此等价于
            // "现在发帧一定能到达对端并被正确处理"。
            this.sendToMsg('TcpStatusChange', { connected: true, reason: 'success', ip }, '', 1);
            this._flushQueue();
        } catch (err: any) {
            const msg: string = err?.message || String(err);
            console.error('[TcpSec] 连接失败:', msg);
            // 证书身份类失败先走自愈（2026-11-15）：对齐本地控制器配置 → 退役旧证书 →
            // 下一轮重连用令牌重新注册。之后照常发 MsgTips/状态并排期重连。
            await this._maybeRecoverIdentity(err);
            // **非关键错误走底部状态栏**：用户不会去看 F12 控制台。
            // 白名单/同 UUID 冲突这类长指引会在这里显示（完整内容同时留在控制台与日志面板）。
            this.sendToMsg('MsgTips', msg, '', 1);
            this.sendToMsg('TcpStatusChange', { connected: false, reason: 'error', message: msg }, '', 1);
            if (!this._hasWarned) { this._hasWarned = true; this.onWarning(); }
            this._scheduleReconnect();
        }
    }

    _scheduleReconnect(): void {
        this._stopHeartbeat();
        if (!this._reconnectTimer) {
            this._reconnectTimer = setInterval(() => {
                this._doConnect(1);
            }, RECONNECT_INTERVAL);
        }
    }

    // ── 应用层心跳（2026-11-07，见 CLAUDE.md 3.996）──────────────────────────
    //
    // 帧走 Command1=HeartBeat：控制器在 TcpWorker 里**不进任何队列**直接原样回包
    // （tcp/TcpWorker.go 的心跳优先分支）——控制器再忙也秒回，因此本心跳同时是
    // "控制器活着 + 这条连接双向可达"的探针。
    //
    // 超时判定用"最近一次收到**任何**入站帧"而不是"最近一次心跳回包"：业务回包
    // （GetTaskListData 等）与心跳回包同样证明链路双向可达，混着计数不额外发帧。
    // 超时即 destroy 当前连接 → 触发既有 close/error → _scheduleReconnect 重连。
    // 阈值 45s = 3×发送间隔（15s），容忍个别 tick 的调度抖动。

    static readonly HEARTBEAT_INTERVAL_MS = 15000;
    static readonly HEARTBEAT_TIMEOUT_MS = 45000;

    _startHeartbeat(): void {
        this._stopHeartbeat();
        this._lastInboundAt = Date.now();
        this._heartbeatTimer = setInterval(() => {
            if (!this._client) return;
            // 半开判定：超过阈值没收到任何入站帧 → 当前连接已不可用，主动断开重连
            if (Date.now() - this._lastInboundAt > TcpClient.HEARTBEAT_TIMEOUT_MS) {
                console.warn('[HeartBeat] 超时未收到任何入站帧，判定连接半开，主动断开重连');
                this.sendToMsg('MsgTips', '连接心跳超时，正在自动重连…', '', 1);
                const dead = this._client;
                this._client = null;
                try { this._downlink?.close(); } catch { /* 已关 */ }
                this._downlink = null;
                this._connected = false;
                try { dead.destroy(); } catch { /* 忽略 */ }
                this._scheduleReconnect();
                return;
            }
            // 心跳帧：控制器 HeartBeat 分支原样回显 Data，GUI 收到即刷新 _lastInboundAt
            this.send('HeartBeat', 'Ping', '', '', '{}');
        }, TcpClient.HEARTBEAT_INTERVAL_MS);
    }

    _stopHeartbeat(): void {
        if (this._heartbeatTimer) { clearInterval(this._heartbeatTimer); this._heartbeatTimer = null; }
    }

    _handleData(chunk: Buffer): void {
        // 心跳存活证据：收到任何入站帧都刷新（业务回包与心跳回包等效，见上方说明）
        this._lastInboundAt = Date.now();
        // v2：9 字节头分帧（含可选 zlib/deflate 解压），无 CRC、无 AES
        //
        // 累积策略：先推进 `_recvChunks` 列表，仅在需要解析时才合并一次——
        // 若像 v1 那样每收到一块就 `Buffer.concat([整块旧缓冲, 新块])`，
        // 一个 200MB 的帧会退化成 O(n²) 拷贝（这是提案里记录的 GUI 侧瓶颈之一）。
        if (this._client && this._client.isTcpSec === true) {
            this._recvChunks.push(chunk);
            if (this._recvChunks.length > 1 || this._recvBuf.length > 0) {
                this._recvBuf = this._recvBuf.length
                    ? Buffer.concat([this._recvBuf, ...this._recvChunks])
                    : Buffer.concat(this._recvChunks);
                this._recvChunks.length = 0;
            } else {
                this._recvBuf = chunk;
                this._recvChunks.length = 0;
            }
            this._recvBuf = parseTcpSecFrames(this._recvBuf, (payload: Buffer) => this._dispatchPacket(payload));
            return;
        }
        this._recvBuf = Buffer.concat([this._recvBuf, chunk]);

        while (true) {
            if (this._recvBuf.length < this._HEADER_SIZE) break;

            const dataLen: number = Number(this._recvBuf.readBigUInt64BE(0));
            const checksum: number = this._recvBuf.readUInt32BE(8);

            const totalNeeded: number = this._HEADER_SIZE + dataLen;
            if (this._recvBuf.length < totalNeeded) break;

            const body: Buffer = this._recvBuf.slice(this._HEADER_SIZE, totalNeeded);
            this._recvBuf = this._recvBuf.slice(totalNeeded);

            if (crc32(body) !== checksum) continue;

            setImmediate(() => this._dispatchPacket(body));
        }
    }

    _dispatchPacket(encrypted: Buffer): void {
        try {
            // v2 传进来的已是明文（TLS 解密完成），不再做应用层解密
            const isSec: boolean = !!(this._client && this._client.isTcpSec === true);
            const key = isSec ? null : this.getTcpKey();
            const data: Buffer = isSec ? encrypted : aesDecryptGCM(encrypted, key);

            // 帧格式（7 段明文，**末尾还跟一个分隔符**）：
            //   uuid <SEP> cmd1 <SEP> cmd2 <SEP> cmd3 <SEP> cmd4 <SEP> source <SEP> body <SEP>
            //
            // 与 Go 侧 `tcpsec.stampIdentity` 逐字一致 —— 那边是
            // `bytes.Split(payload, sep)`，因此段数是 **8**：第 0..6 段是 7 个字段，
            // 第 7 段是**末尾分隔符**产生的空串（被忽略）。
            // 权威取值：**body = 第 6 段**（0 基）。
            //
            // ⚠️ 历史教训（2026-09-23，本函数被改坏过一次）：
            // 曾改成"只切前 6 个分隔符、剩余整体作 body"——那样第 7 段会把**尾部分隔符也带上**，
            // 于是所有回包的 body 都变成 `{...}<!|!>`，GUI 侧 JSON.parse 全部失败 ⇒
            // 任务列表 / AI 渗透代理**整片无数据**。**这里不能"只切 N-1 个"。**
            //
            // 实现：沿分隔符切出前 7 段（含 body），**最后一个分隔符不再参与切分**
            // （它后面只剩空串，按 Go 侧语义本来就是被忽略的第 7 段）。
            // 注意 Buffer **没有** split 方法，必须自己用 indexOf 切片。
            const parts: Buffer[] = [];
            let cursor: number = 0;
            while (parts.length < 6) {
                const at: number = data.indexOf(CONNECT_TEXT, cursor);
                if (at === -1) break; // 头字段不全，下面按段数不足处理
                parts.push(data.slice(cursor, at));
                cursor = at + CONNECT_TEXT.length;
            }
            if (parts.length === 6) {
                // 第 7 段 = body：从当前位置到**下一个**分隔符（即尾部分隔符）为止；
                // 若帧没有尾部分隔符（容错），则取到末尾。
                const tail: number = data.indexOf(CONNECT_TEXT, cursor);
                parts.push(tail === -1 ? data.slice(cursor) : data.slice(cursor, tail));
            }

            if (parts.length === 7) {
                const [uuid, cmd1, cmd2, cmd3, cmd4, source, body] = parts;
                // 收方向监控帧（tcp.monitor）：挂在 onData 之前——主进程自身消费的帧
                // （节点日志/自推送）监控器同样可见，才是真正的"全部帧"。
                // ★ 2026-09-28：监控总开关关闭时跳过构造（见 send 处说明），不在监控时零开销。
                if (this._monEnabled) {
                    try {
                        this._emitFrame({
                            dir: 'recv', cmd1: cmd1.toString(), cmd2: cmd2.toString(),
                            cmd3: cmd3.toString(), cmd4: cmd4.toString(), source: source.toString(),
                            ts: Date.now(), ...this._monBodyView(body),
                        });
                    } catch { /* 监控不影响主链路 */ }
                }
                this.onData(
                    cmd1.toString(), cmd2.toString(),
                    cmd3.toString(), cmd4.toString(),
                    source.toString(), body
                );
            } else {
                // 段数不足 = 帧本身损坏（缺头字段），明确记一条，不再静默丢弃
                console.error(`[TCP] 帧格式异常：分隔符段数=${parts.length}（期望 7），已丢弃。cmd 无法识别`);
            }
        } catch (err: any) {
            console.error('[TCP] 解密失败:', err);
        }
    }
}

module.exports = { TcpClient, safeBuf };