/**
 * 文件路径 ./eleMain/TcpSecClient.ts
 * v2 传输客户端（TLS 1.3 双向认证 + 内建 CA + 注册令牌 + HTTP/2）—— 2026-09-19 新增
 *
 * ============================================================================
 * 与 v1 的差别
 * ============================================================================
 * v1（TcpClient.ts）：明文 TCP + 应用层 AES-GCM（四端共享 TcpKey，无身份、无吊销）。
 * v2（本文件）：每个节点一张由控制器内建 CA 签发的证书（30 天，可吊销），TLS 1.3 双向认证，
 * 帧不再加密/校验（TLS 已保证），指令走一条常驻 HTTP/2 双向流（控制器可随时主动下发）。
 *
 * ============================================================================
 * 为什么提供"假 socket"
 * ============================================================================
 * 现有 TcpClient 的重连/队列/状态提示逻辑都挂在 `this._client` 这个 net.Socket 上
 * （用到 write / destroy / destroyed / on('data'|'error'|'close')）。这里提供一个只实现这
 * 几个成员的 EventEmitter 外壳，于是**上层逻辑几乎不用改**，只替换传输实现——与 Go 侧
 * "让 h2 流满足 net.Conn" 是同一手法。
 *
 * ============================================================================
 * 信任引导（为什么不是盲 TOFU）
 * ============================================================================
 * 首次注册时 GUI 还没有 CA。若直接跳过服务端证书校验并收下对方给的 CA，首连的中间人就能
 * 冒充控制器并被永久信任。所以注册请求带随机 nonce，要求控制器返回
 * `HMAC(ProofKey, nonce)`，本端用自己手里的令牌复算比对，一致才信任返回的 CA 与证书。
 *
 * Node 的 crypto **不支持生成 PKCS#10 CSR**，因此本端走协议里的另一条等价路径：
 * 提交裸公钥（SPKI DER）+ 用私钥对 nonce 的签名（持有证明），作用等同 CSR 的签名校验。
 */
'use strict';

const nodeCrypto: typeof import('crypto') = require('crypto');
const os: typeof import('os') = require('os');
const netMod: typeof import('net') = require('net');
const fs: typeof import('fs')             = require('fs');
const pathMod: typeof import('path')      = require('path');
const http2: typeof import('http2')       = require('http2');
const https: typeof import('https')       = require('https');
const { EventEmitter } = require('events');
const { parseTcpSecFrames, buildTcpSecFrame } = require('./tcpSecFrame');

const PATH_ENROLL: string  = '/tss/v2/enroll';
const PATH_RENEW: string   = '/tss/v2/renew';
const PATH_CONTROL: string = '/tss/v2/control';
const PATH_BULK: string = '/tss/v2/bulk';
const PATH_DOWNLINK: string = '/tss/v2/downlink';
const PATH_BLOB: string = '/tss/v2/blob';

/**
 * 超过该长度的载荷走独立的大负载流（不再占用控制流）。
 * 取 1MB，与 Go 侧 tcpsec.BulkThreshold 一致。
 *
 * 为什么：控制流上一个大帧（GUI 最大的上行是 200MB 审计包）会把心跳与指令一起堵住
 * 整段传输时间。单独开一条流后，控制面完全不受影响。
 */
const BULK_THRESHOLD: number = 1024 * 1024;

const ROLE_GUI: string = 'gui';

/** 续签阈值：剩余有效期低于该值即自动续签（默认 7 天，与 Go 客户端一致） */
const RENEW_BEFORE_MS: number = 7 * 24 * 60 * 60 * 1000;

/**
 * 控制器因「来源 IP 不在白名单」拒绝时返回的响应体标记（与 Go 侧 tcpsec.AllowlistRejectMarker 一致）。
 *
 * 为什么要这个标记：白名单拒绝与令牌无效**同为 403**，只给用户 `HTTP 403: forbidden`
 * 他完全不知道该改令牌还是改白名单。带上标记就能给出"去白名单里加地址"的可操作提示。
 */
const ALLOWLIST_REJECT_MARKER: string = 'ip_not_allowed';

/**
 * 同 UUID 多机器冲突标记（与 Go 侧 tcpsec.DuplicateIdentityMarker 一致）。
 *
 * 场景：用户把另一台机器的**整个目录**（含 certs）拷到新机器 —— 两台机器共用一把私钥、
 * 同一个 UUID，在密码学上就是同一个身份，控制器无法替它换身份。原来的行为是"后连上的
 * 静默覆盖前一个"（两台机器互顶、任务乱派且无人报错），现在明确拒绝并给出修法。
 */
const DUPLICATE_IDENTITY_MARKER: string = 'duplicate_identity';

/** 构造"同 UUID 冲突"的可操作提示 */

// ─────────────────────────────────────────────────────────────────────────────
// 证书身份类失败识别 + 本地证书退役自愈（2026-11-15，与 Go 侧 tcpsec/identity_recover.go
// 同一套语义的对等实现 —— 此前 Go 三端都能自动自愈，唯独 GUI 没有闭环）：
//
// 解决什么问题：控制器重装/换 CA（certs/tcpsec 重新生成）、GUI 从别的部署拷过来、
// 换控制器地址后，GUI 本地仍有**旧 CA 签发的有效证书**。ensureCertificate 只在
// "无证书/损坏/过期/身份分叉"时才注册 —— 证书仍有效就跳过注册直接 connect，
// 于是 TLS 握手永远失败（实测报 "unable to verify the first certificate"），
// 配置里的注册令牌根本没被用到，形成死锁：用户唯一的出路是手工删证书目录。
//
// 闭环：连接失败若是"证书身份类"（服务端证书校验不过 / 服务端拒绝本机证书），
// 退役本地 node.crt + ca.crt（保留 node.key），下一轮 ensureCertificate 用配置里的
// 令牌（或控制器的免注册口令窗口）重新注册。调用方限次（见 TcpClient 的恢复计数）。
//
// 边界（与 Go 侧一致）：
//   · 409 duplicate_identity 不触发（那是"另一台同身份机器在线"，换证书只会再造互顶）；
//   · 网络类失败（ECONNREFUSED/ETIMEDOUT/ENOTFOUND）不触发——删证书没用，只会丢身份；
//   · 保留 node.key：同一把公钥重新签发，UUID 不变，控制器台账不涨。
// ─────────────────────────────────────────────────────────────────────────────

/** Node TLS 错误的 code/文本里代表"证书身份类失败"的关键词（与 Go isCertIdentityFailure 同口径） */
const CERT_IDENTITY_CODES: ReadonlySet<string> = new Set([
    'UNABLE_TO_VERIFY_LEAF_SIGNATURE',     // 服务端证书链验不出本机信任的根（换 CA/串部署最典型）
    'SELF_SIGNED_CERT_IN_CHAIN',
    'DEPTH_ZERO_SELF_SIGNED_CERT',
    'UNABLE_TO_GET_ISSUER_CERT_LOCALLY',
    'CERT_HAS_EXPIRED',
    'CERT_NOT_YET_VALID',
    'ERR_TLS_CERT_ALTNAME_INVALID',        // 服务端证书不含本连接地址的 SAN
    'ERR_SSL_SSLV3_ALERT_BAD_CERTIFICATE', // 服务端拒绝本机证书（旧 CA 签发/已吊销/已换密钥）
    'ERR_SSL_SSLV3_ALERT_CERTIFICATE_EXPIRED',
    'ERR_SSL_SSLV3_ALERT_UNKNOWN_CERTIFICATE',
]);

/** 判断连接失败是否属于"本地证书对该控制器已失效"（应退役重注册）。
 *  按 err.code 精确匹配 + 错误文本兜底（http2 会话错误会把底层 TLS 错误压成文本）。 */
function isCertIdentityFailure(err: unknown): boolean {
    const e: any = err;
    if (!e) return false;
    if (typeof e.code === 'string' && CERT_IDENTITY_CODES.has(e.code)) return true;
    const s: string = String(e.message || e.reason || e.code || e || '').toLowerCase();
    if (!s) return false;
    for (const k of [
        'unable to verify the first certificate',
        'unable to verify leaf signature',
        'self signed certificate',
        'unable to get local issuer certificate',
        'certificate has expired',
        'certificate is not yet valid',
        'does not match certificate\'s altname',   // ERR_TLS_CERT_ALTNAME_INVALID 文本
        'tls: bad certificate',                    // Go 服务端 alert 文本（双向TLS）
        'bad certificate',
        'unknown certificate',
        'certificate required',
    ]) {
        if (s.includes(k)) return true;
    }
    return false;
}

/** 构造"同 UUID 冲突"的可操作提示 */
function duplicateIdentityMessage(uuid: string): string {
    return `本机与另一台在线节点使用了同一身份（UUID=${uuid}，来源 IP 不同），连接被拒绝。` +
        `最可能的原因：你把另一台机器的整个目录（含 certs）拷到了本机。` +
        `修法：在本机删除 certs 目录（GUI 为 certs/gui），在控制器 GUI「设置 > 高级设置 > 引擎节点管理」` +
        `打开「开放注册」，把口令填入本机配置的 TcpSec.EnrollToken，重启本机即可拿到独立身份。` +
        `另一种可能：本机 IP 变了而旧连接尚未释放，稍候会自动接管。`;
}

/** 列出本机非回环 IPv4（供"把哪个地址加进白名单"的提示用） */
function localIPv4s(): string[] {
    const out: string[] = [];
    const ifaces: any = os.networkInterfaces();
    for (const name of Object.keys(ifaces || {})) {
        for (const info of ifaces[name] || []) {
            if (info && info.family === 'IPv4' && !info.internal) out.push(info.address);
        }
    }
    return out;
}

/** 构造"IP 不在白名单"的可操作提示（含本机候选地址与设置项名称） */
function allowlistRejectMessage(): string {
    const ips: string = localIPv4s().join(' / ') || '(未能探测到本机地址)';
    return `来源 IP 不在控制器白名单，注册/连接被拒绝（本机候选地址：${ips}）。` +
        `解决：在控制器 GUI「设置 > 白名单ip设置」里把上面这个地址加进去（每行一个，支持网段如 10.0.0.0/24），` +
        `保存后会自动重连；也可直接改控制器 CtlConfig.yaml 的 ctl.AllowSourceIPs（不配置表示允许任意地址）。` +
        `注意扫描节点、GUI、AiAgent 都要各自加，它们的来源地址可能不同。`;
}

/** 持有证明的域分隔前缀（与 Go 侧 tcpsec.PoPMessagePrefix 一致） */
const POP_PREFIX: string = 'tss-pop-v1';

export interface TcpSecConfig {
    /** 是否启用 v2（config.TcpSec.Enable） */
    enable: boolean;
    /** 控制器地址 host:port（沿用 config.IPAdd / config.Port） */
    addr: string;
    /** 注册令牌（config.TcpSec.EnrollToken） */
    enrollToken: string;
    /** 证书目录（config.TcpSec.CertDir，默认 <运行目录>/certs/gui，见 eleMain/certDir.ts） */
    certDir: string;
    /** 校验证书用的名字（config.TcpSec.ServerName，空则用 addr 的 host） */
    serverName: string;
    /** 本机 UUID（写入证书 SAN） */
    uuid: string;
}

/**
 * 从本地证书解析身份 UUID：URI SAN `spiffe://testsecscan/<role>/<uuid>`。
 *
 * 为什么需要它：控制器以**证书身份**做两件事 ——（a）路由表键（`GetDefConfig` 用
 * `tcpData.UUID` 写入 `conf.GConf.Tcp`）；（b）覆盖帧第 0 段。而帧第 4 段（Command4，
 * 回信目标）是客户端**自述**的 `config.UUID`，控制器按它路由回包。若两者分叉
 * （config.yaml 被重置后重新生成了 UUID、磁盘上仍是旧 UUID 签发的证书），控制器按
 * 自述 UUID 回包时查不到路由表 ⇒ 回包被静默丢弃（界面"点了按钮没反应"）。
 */
function identityFromLeaf(leaf: any): string {
    try {
        const san: string = String(leaf?.subjectAltName || '');
        const m = san.match(/URI:spiffe:\/\/testsecscan\/[^/]+\/([^,\s]+)/);
        return m ? m[1] : '';
    } catch {
        return '';
    }
}

/**
 * TcpSecSocket —— 假 socket：只实现 TcpClient 用到的那几个成员。
 */
class TcpSecSocket extends EventEmitter {
    destroyed: boolean = false;
    /** 标记：让 TcpClient 识别"这条连接是 v2"（分帧/加解密/发送都要分流） */
    readonly isTcpSec: boolean = true;
    private _stream: any = null;
    private _session: any = null;

    attach(stream: any, session: any): void {
        this._stream = stream;
        this._session = session;
        stream.on('data', (chunk: Buffer) => this.emit('data', chunk));
        stream.on('error', (err: Error) => {
            if (this.destroyed) return;
            this.emit('error', err);
        });
        stream.on('close', () => {
            if (this.destroyed) return;
            this.destroyed = true;
            this.emit('close');
        });
        session.on('error', (err: Error) => {
            if (this.destroyed) return;
            this.emit('error', err);
        });
        session.on('close', () => {
            if (this.destroyed) return;
            this.destroyed = true;
            this.emit('close');
        });
    }

    /** 发送已拼好的帧（与 net.Socket.write 同签名，返回是否成功） */
    write(buf: Buffer): boolean {
        if (this.destroyed || !this._stream) return false;
        try {
            this._stream.write(buf);
            return true;
        } catch (e) {
            this.emit('error', e as Error);
            return false;
        }
    }

    destroy(): void {
        if (this.destroyed) return;
        this.destroyed = true;
        try { this._stream?.close(); } catch { /* 已关闭 */ }
        try { this._session?.close(); } catch { /* 已关闭 */ }
    }
}

/**
 * TcpSecManager —— 证书管理 + 连接管理。
 * 一个进程一个实例（main.ts 持有）。
 */
export class TcpSecManager {
    private cfg: TcpSecConfig;
    private log: (msg: string, ...args: any[]) => void;

    constructor(cfg: TcpSecConfig, log: (msg: string, ...args: any[]) => void = console.log) {
        this.cfg = cfg;
        this.log = log;
    }

    private keyPath(): string  { return pathMod.join(this.cfg.certDir, 'node.key'); }
    private certPath(): string { return pathMod.join(this.cfg.certDir, 'node.crt'); }
    private caPath(): string   { return pathMod.join(this.cfg.certDir, 'ca.crt'); }

    hasCertificate(): boolean {
        return fs.existsSync(this.keyPath()) && fs.existsSync(this.certPath()) && fs.existsSync(this.caPath());
    }

    /**
     * 本地证书的**实际身份 UUID**（URI SAN `spiffe://testsecscan/<role>/<uuid>`）；
     * 证书缺失/解析失败返回空串（调用方回退 config.UUID）。
     *
     * 用途：发送侧用它作为帧内自报 UUID，保证「自述身份 == 证书身份 == 控制器路由键」，
     * 从根上消除"控制器按自述 UUID 回包查不到路由表 ⇒ 回包静默丢弃"（详见 identityFromLeaf）。
     */
    identityUUID(): string {
        if (!this.hasCertificate()) return '';
        const leaf: any = this.loadLeaf();
        if (!leaf) return '';
        return identityFromLeaf(leaf);
    }

    /** 确保本地有可用证书：按需注册或续签（幂等，可在每次重连前调用） */
    async ensureCertificate(): Promise<void> {
        if (!fs.existsSync(this.cfg.certDir)) {
            fs.mkdirSync(this.cfg.certDir, { recursive: true, mode: 0o700 });
        }
        if (!this.hasCertificate()) {
            await this.enroll();
            return;
        }
        const leaf = this.loadLeaf();
        if (!leaf) {
            this.log('[TcpSec] 本地证书无法解析，将重新注册');
            await this.enroll();
            return;
        }
        const remainMs: number = new Date(leaf.validTo).getTime() - Date.now();
        if (remainMs <= 0) {
            this.log('[TcpSec] 本地证书已过期，将重新注册');
            await this.enroll();
            return;
        }
        // 身份分叉自愈：config.UUID 与证书身份不一致（config.yaml 被重置/迁移后重新生成了
        // UUID，而磁盘上仍是旧 UUID 签发的证书）—— 分叉会让控制器按"自述 UUID"回包时查不到
        // 路由表、回包被静默丢弃。以证书为准重新签发一次；
        // **失败不致命**：沿用现有证书继续连接（发送侧已改为用证书身份自报，控制器能正确回包），
        // 只记警告 —— 绝不因为"想修身份"把可用的连接弄断。
        const leafUuid: string = identityFromLeaf(leaf);
        if (leafUuid && this.cfg.uuid && leafUuid !== this.cfg.uuid) {
            this.log('[TcpSec] 证书身份（%s）与 config.UUID（%s）不一致，尝试重新注册以对齐身份', leafUuid, this.cfg.uuid);
            try {
                await this.enroll();
                return;
            } catch (e: any) {
                this.log('[TcpSec] 重新注册失败，沿用现有证书（发送侧按证书身份自报）: %s', e?.message || e);
            }
        }
        if (remainMs <= RENEW_BEFORE_MS) {
            try {
                await this.renew();
            } catch (e: any) {
                // 续签失败不致命：证书仍有效，下次重连再试
                this.log('[TcpSec] 证书续签失败（当前证书仍有效，稍后重试）:', e?.message || e);
            }
        }
    }

    /**
     * 强制重新注册（2026-11-02，GUI「注册到控制器」使用）：
     * 临时移走旧证书/旧 CA，用当前 cfg.enrollToken 向 cfg.addr 换取新证书；
     * 成功保留新证书，失败**回滚旧证书**（不能因为一次令牌输错把原本能用的连接弄断）。
     *
     * 为什么不能直接调 ensureCertificate：它只在"无证书/过期/身份分叉"时才注册，
     * 从一台控制器切到另一台时旧证书仍有效，ensureCertificate 会拿旧 CA 去校验新控制器，
     * 结果是 TLS 握手失败而不是重新注册。手动注册的语义就是"换控制器/换口令重来"。
     *
     * 保留 node.key：同一把公钥重新签发即可，UUID（config.UUID）不变；删私钥反而会在
     * 注册失败时丢掉身份。证书文件只在成功后被替换。
     */
    async reenroll(): Promise<void> {
        if (!fs.existsSync(this.cfg.certDir)) {
            fs.mkdirSync(this.cfg.certDir, { recursive: true, mode: 0o700 });
        }
        const stamp: number = Date.now();
        const certPath: string = this.certPath();
        const caPath: string = this.caPath();
        const backup = (p: string): string => {
            const b: string = `${p}.bak-${stamp}`;
            if (fs.existsSync(p)) fs.renameSync(p, b);
            return b;
        };
        const certBak: string = backup(certPath);
        const caBak: string = backup(caPath);
        const pairs: Array<[string, string]> = [[certPath, certBak], [caPath, caBak]];
        try {
            await this.enroll();
            for (const [, bak] of pairs) {
                if (bak && fs.existsSync(bak)) {
                    try { fs.unlinkSync(bak); } catch { /* 清理失败不影响新证书 */ }
                }
            }
        } catch (e) {
            for (const [src, bak] of pairs) {
                if (bak && fs.existsSync(bak)) {
                    try { fs.renameSync(bak, src); } catch { /* 回滚失败只能保留 bak 文件供人工恢复 */ }
                }
            }
            throw e;
        }
    }

    /**
     * 退役本地证书（2026-11-15，与 Go 侧 tcpsec.RecoverIdentity 同语义）：把 node.crt /
     * ca.crt 改名为 .bak 后移除，使下一次 ensureCertificate 走重新注册（用配置里的令牌，
     * 或控制器的免注册口令窗口）。**保留 node.key**：同一把公钥重新签发，UUID 不变。
     *
     * 只在"证书身份类连接失败"（见 isCertIdentityFailure）后调用；调用方负责限次与节流
     * （manager 每次连接都会重建，计数必须放在 TcpClient 上）。
     * cert/ca 必须一起退役：只删 node.crt 会退化成"用旧 CA 校验新控制器"，依旧失败。
     */
    recoverIdentity(): boolean {
        const retired: string[] = [];
        for (const p of [this.certPath(), this.caPath()]) {
            if (!fs.existsSync(p)) continue;
            const bak = `${p}.bak`;
            try {
                if (fs.existsSync(bak)) fs.unlinkSync(bak); // 只保留最近一份（同 Go retireFiles）
                fs.renameSync(p, bak);
                retired.push(pathMod.basename(p));
            } catch (e: any) {
                this.log('[TcpSec] 退役 %s 失败: %s', pathMod.basename(p), e?.message || e);
                return false;
            }
        }
        if (retired.length) {
            this.log('[TcpSec] 本地证书已退役（%s），下一轮连接将用注册令牌重新注册', retired.join(' + '));
        }
        return retired.length > 0;
    }

    /** 建立 mTLS 常驻控制流，返回可当 socket 用的对象 */
    connect(): Promise<TcpSecSocket> {
        return new Promise((resolve, reject) => {
            if (!this.hasCertificate()) {
                reject(new Error('本地无可用证书，请先调用 ensureCertificate'));
                return;
            }
            const session = http2.connect(`https://${this.cfg.addr}`, this.tlsOptions());
            session.once('error', (err: Error) => reject(err));
            session.once('connect', () => {
                const stream = session.request({
                    ':method': 'POST',
                    ':path'  : PATH_CONTROL,
                    'content-type': 'application/octet-stream',
                });
                stream.once('response', (headers: any) => {
                    if (headers[':status'] !== 200) {
                        stream.close();
                        session.close();
                        // 403 时控制器返回的 body 带白名单标记；http2 的 headers 阶段读不到 body，
                        // 因此这里按状态码给出"两种可能"的提示（比笼统 403 有用得多）
                        reject(new Error(headers[':status'] === 403
                            ? allowlistRejectMessage()
                            : headers[':status'] === 409
                                ? duplicateIdentityMessage(this.cfg.uuid)
                                : `控制流被拒绝（HTTP ${headers[':status']}）`));
                        return;
                    }
                    const sock = new TcpSecSocket();
                    sock.attach(stream, session);
                    resolve(sock);
                });
                stream.once('error', (err: Error) => reject(err));
                // 请求体保持打开（双向流）：上行数据由 sock.write 持续写入
            });
        });
    }

    /**
     * 为**一次**大负载单独开一条流并写入（写完即关）。
     * 由 sendFrame 按大小自动调用，调用方无感。
     */
    sendBulk(payload: Buffer): Promise<void> {
        return new Promise((resolve, reject) => {
            const session = http2.connect(`https://${this.cfg.addr}`, this.tlsOptions());
            session.once('error', (err: Error) => reject(err));
            session.once('connect', () => {
                const stream = session.request({
                    ':method': 'POST',
                    ':path'  : PATH_BULK,
                    'content-type': 'application/octet-stream',
                });
                stream.once('response', (headers: any) => {
                    if (headers[':status'] !== 200) {
                        stream.close(); session.close();
                        reject(new Error(`大负载流被拒绝（HTTP ${headers[':status']}）`));
                        return;
                    }
                });
                stream.once('error', (err: Error) => { session.close(); reject(err); });
                stream.once('close', () => { session.close(); resolve(); });
                try {
                    stream.end(buildTcpSecFrame(payload)); // 写完即关：控制器据此判定本次传输结束
                } catch (e: any) {
                    stream.close(); session.close();
                    reject(e);
                }
            });
        });
    }

    /**
     * 原始字节上传（/tss/v2/blob）：**请求体就是文件内容本身**，不分帧、不 base64、不进内存。
     *
     * 用于代码审计包这类大文件（企业级源码包常见数 GB）：旧路径要把整包读进内存转 base64
     * 再塞进一个 JSON 字段，两端各驻留数百 MB 且多占 33%。这里直接把文件读流挂到请求体上，
     * 控制器边收边落盘。
     */
    sendBlob(meta: { kind: string, taskIde: string, fileName: string, description?: string }, filePath: string): Promise<void> {
        return new Promise((resolve, reject) => {
            const q = new URLSearchParams({
                kind: meta.kind,
                task: meta.taskIde,
                name: meta.fileName,
                desc: meta.description || '',
            });
            const session = http2.connect(`https://${this.cfg.addr}`, this.tlsOptions());
            session.once('error', (err: Error) => reject(err));
            session.once('connect', () => {
                const stream = session.request({
                    ':method': 'POST',
                    ':path'  : `${PATH_BLOB}?${q.toString()}`,
                    'content-type': 'application/octet-stream',
                });
                let body = '';
                stream.on('data', (chunk: Buffer) => { body += chunk.toString('utf8'); });
                stream.once('response', (headers: any) => {
                    if (headers[':status'] !== 200) {
                        // 控制器把失败原因放在响应体里（如"文件名非法"/"存储路径越界"），原样带给界面
                        stream.once('end', () => {
                            session.close();
                            reject(new Error(body.trim() || `上传被拒绝（HTTP ${headers[':status']}）`));
                        });
                    }
                });
                stream.once('error', (err: Error) => { session.close(); reject(err); });
                stream.once('close', () => { session.close(); resolve(); });

                // 文件读流直接作为请求体：内存占用只有一个缓冲区
                const rs = fs.createReadStream(filePath);
                rs.once('error', (err: Error) => { stream.close(); session.close(); reject(err); });
                rs.pipe(stream);
            });
        });
    }

    /**
     * 按大小自动分流的发送入口：大负载走独立流，其余走控制流。
     * 返回 true 表示已走大负载流（调用方无需再写控制流）。
     */
    async sendFrameOnControl(sock: any, payload: Buffer): Promise<boolean> {
        if (payload.length > BULK_THRESHOLD) {
            await this.sendBulk(payload);
            return true;
        }
        sock.write(buildTcpSecFrame(payload));
        return false;
    }

    /**
     * 预开**停泊下行流**：控制器用它向 GUI 推大负载（任务日志 zip、漏洞原始报文、扫描结果全量）。
     *
     * HTTP/2 只允许客户端开流，所以必须由 GUI 先开好停在那里；控制器随时往上写，
     * 帧自带长度前缀因此一条流可承载多次传输。回调收到的是**已解压**的完整帧载荷。
     */
    openDownlink(onFrame: (payload: Buffer) => void): Promise<any> {
        return new Promise((resolve, reject) => {
            const session = http2.connect(`https://${this.cfg.addr}`, this.tlsOptions());
            session.once('error', (err: Error) => reject(err));
            session.once('connect', () => {
                const stream = session.request({
                    ':method': 'POST',
                    ':path'  : PATH_DOWNLINK,
                    'content-type': 'application/octet-stream',
                });
                let buf: Buffer = Buffer.alloc(0);
                stream.once('response', (headers: any) => {
                    if (headers[':status'] !== 200) {
                        stream.close(); session.close();
                        reject(new Error(`下行流被拒绝（HTTP ${headers[':status']}）`));
                        return;
                    }
                    // 请求体保持打开：一旦结束，控制器会判定下行流已关闭
                    stream.on('data', (chunk: Buffer) => {
                        buf = parseTcpSecFrames(Buffer.concat([buf, chunk]), onFrame);
                    });
                    // 下行流中断：对端关闭（控制器重启等）属正常事件 → 降级为 WARN，避免日志刷"报错"
                    stream.on('error', (err: Error) => {
                        if (isNormalDisconnect(err)) console.warn('[TcpSec] 下行流已断开:', err?.message || err);
                        else console.error('[TcpSec] 下行流错误:', err?.message || err);
                    });
                    stream.on('close', () => session.close());
                    resolve({
                        close: () => { try { stream.close(); } catch { /* 已关 */ } try { session.close(); } catch { /* 已关 */ } },
                    });
                });
                stream.once('error', (err: Error) => { session.close(); reject(err); });
            });
        });
    }

    // ── 证书文件 ────────────────────────────────────────────

    private loadLeaf(): any | null {
        try {
            const pem: string = fs.readFileSync(this.certPath(), 'utf8');
            return new nodeCrypto.X509Certificate(pem);
        } catch {
            return null;
        }
    }

    /** 生成或读取本机 Ed25519 密钥对（私钥永不出机器） */
    private loadOrCreateKey(): { privatePem: string; publicDer: Buffer } {
        if (fs.existsSync(this.keyPath())) {
            const privatePem: string = fs.readFileSync(this.keyPath(), 'utf8');
            const pub = nodeCrypto.createPublicKey(privatePem);
            return { privatePem, publicDer: pub.export({ type: 'spki', format: 'der' }) as Buffer };
        }
        const { publicKey, privateKey } = nodeCrypto.generateKeyPairSync('ed25519', {
            publicKeyEncoding : { type: 'spki',  format: 'der' },
            privateKeyEncoding: { type: 'pkcs8', format: 'pem' },
        });
        fs.writeFileSync(this.keyPath(), privateKey as unknown as string, { mode: 0o600 });
        this.log('[TcpSec] 已生成本机节点密钥对:', this.keyPath());
        return { privatePem: privateKey as unknown as string, publicDer: publicKey as Buffer };
    }

    private saveCertAndCA(certPem: string, caPem: string): void {
        fs.writeFileSync(this.certPath(), certPem, { mode: 0o600 });
        if (caPem) fs.writeFileSync(this.caPath(), caPem, { mode: 0o600 });
    }

    private tlsOptions(): any {
        const opts: any = {
            ca  : [fs.readFileSync(this.caPath(), 'utf8')],
            cert: fs.readFileSync(this.certPath(), 'utf8'),
            key : fs.readFileSync(this.keyPath(), 'utf8'),
            minVersion: 'TLSv1.3',
        };
        const sni: string = this.serverNameForTLS();
        if (sni) opts.servername = sni;
        return opts;
    }

    /**
     * SNI / 证书校验名：**只在实际是域名时才返回**。
     *
     * RFC 6066 不允许把 IP 字面量放进 SNI，Node 会打印
     * `DEP0123: Setting the TLS ServerName to an IP address is not permitted` 并忽略它。
     * 不设 `servername` 时，Node 会用连接目标的 host 做证书身份校验，
     * 因此用 IP 连接仍会正确匹配证书里的 IP SAN（本系统的服务端证书默认含 127.0.0.1 与各网卡 IP）。
     */
    private serverNameForTLS(): string {
        const explicit: string = (this.cfg.serverName || '').trim();
        if (explicit) return explicit;
        const host: string = this.hostOf(this.cfg.addr);
        return netMod.isIP(host) ? '' : host;
    }

    private hostOf(addr: string): string {
        const i: number = addr.lastIndexOf(':');
        return i > 0 ? addr.slice(0, i) : addr;
    }

    // ── 注册 / 续签 ─────────────────────────────────────────

    /**
     * 用注册令牌换证书（唯一的 InsecureSkipVerify 路径，且必须通过令牌证明校验）。
     *
     * 2026-11-10：没有令牌时不再直接报错，而是走"免注册口令"路径——控制器
     * 「设置 > 高级设置 > 开放注册」打开「免注册口令注册」（默认 10 分钟）后，
     * 窗口内只需控制器 IP+端口即可注册。这条路径**没有挑战-应答**（没有令牌就算不出
     * ProofKey），只能盲信任递证书的那一端，所以：
     *   · 证书本身仍要做"公钥/角色/UUID 必须与请求一致"的校验（防证书替换）；
     *   · 控制器返回的 passwordless 必须与请求一致（发过令牌却被告知免口令 = 被降级，拒绝）。
     */
    private async enroll(): Promise<void> {
        const token: string = (this.cfg.enrollToken || '').trim();
        const passwordless: boolean = token === '';
        const { privatePem, publicDer } = this.loadOrCreateKey();
        const nonce: Buffer = nodeCrypto.randomBytes(32);
        // 持有证明：用新私钥对 nonce 签名（等价于 CSR 的签名校验）
        const pop: Buffer = nodeCrypto.sign(null, Buffer.concat([Buffer.from(POP_PREFIX, 'utf8'), nonce]), privatePem);

        const body: string = JSON.stringify({
            token,
            role : ROLE_GUI,
            uuid : this.cfg.uuid,
            pubKey: publicDer.toString('base64'),
            pop   : pop.toString('base64'),
            nonce : nonce.toString('base64'),
        });
        let out: any;
        try {
            out = await this.postJson(PATH_ENROLL, body, /* insecure */ !this.hasCertificate());
        } catch (e: any) {
            // 没有口令时控制器只会回 403 invalid token，直接抛给用户等于"注册失败"三个字，
            // 必须替换成可操作指引（去设置页打开免口令开关，或改用口令注册）。
            if (passwordless) {
                throw new Error('控制器拒绝注册（未提供注册口令，且控制器的「免注册口令注册」窗口未开启或已过期）: ' + (e?.message || e));
            }
            throw e;
        }
        if (!!out.passwordless !== passwordless) {
            throw new Error('注册响应的凭据模式与请求不一致，已拒绝该控制器（可能是中间人）');
        }
        if (passwordless) {
            this.log('[TcpSec] 未配置注册令牌，已按控制器的「免注册口令注册」窗口完成注册（该路径无挑战-应答，仅信任本次返回的证书）: %s', this.cfg.addr);
        } else {
            // ① 令牌挑战-应答：确认对面确实持有该令牌（= 真控制器），否则拒绝信任它给的一切
            const proof: Buffer = Buffer.from(out.proof || '', 'base64');
            if (!this.verifyProof(token, nonce, proof)) {
                throw new Error('注册响应未能证明其持有注册令牌，已拒绝该控制器（可能是中间人）');
            }
        }
        // ② 返回的证书必须是本机公钥、且身份一致（防证书替换）
        this.verifyIssuedCert(out.cert, publicDer, out.role, out.uuid);
        this.saveCertAndCA(out.cert, out.ca);
        this.log('[TcpSec] GUI 节点注册成功: UUID=%s 到期=%s', this.cfg.uuid, out.notAfter);
    }

    /** 用已有证书续签（不需要令牌） */
    private async renew(): Promise<void> {
        const { privatePem, publicDer } = this.loadOrCreateKey();
        // 续签同样提交裸公钥 + 持有证明（服务端续签走证书身份，不需要令牌）
        const nonce: Buffer = nodeCrypto.randomBytes(32);
        const pop: Buffer = nodeCrypto.sign(null, Buffer.concat([Buffer.from(POP_PREFIX, 'utf8'), nonce]), privatePem);
        const renewBody: string = JSON.stringify({
            pubKey: publicDer.toString('base64'),
            pop   : pop.toString('base64'),
            nonce : nonce.toString('base64'),
        });
        const out: any = await this.postJson(PATH_RENEW, renewBody, false);
        this.verifyIssuedCert(out.cert, publicDer, out.role, out.uuid);
        this.saveCertAndCA(out.cert, out.ca);
        this.log('[TcpSec] GUI 节点证书续签成功: 到期=%s', out.notAfter);
    }

    private verifyProof(token: string, nonce: Buffer, proof: Buffer): boolean {
        if (!proof || proof.length === 0) return false;
        // ProofKey = sha256("tss-enroll-proof\0" + token)，与 Go 侧 proofKeyBytes 同口径
        const key: Buffer = nodeCrypto.createHash('sha256')
            .update(Buffer.concat([Buffer.from('tss-enroll-proof\u0000', 'utf8'), Buffer.from(token, 'utf8')]))
            .digest();
        const want: Buffer = nodeCrypto.createHmac('sha256', key).update(nonce).digest();
        return proof.length === want.length && nodeCrypto.timingSafeEqual(want, proof);
    }

    private verifyIssuedCert(certPem: string, myPublicDer: Buffer, role: string, uuid: string): void {
        let leaf: any;
        try {
            leaf = new nodeCrypto.X509Certificate(certPem);
        } catch (e: any) {
            throw new Error('签发返回的证书无法解析: ' + (e?.message || e));
        }
        const gotDer: Buffer = leaf.publicKey.export({ type: 'spki', format: 'der' });
        if (!gotDer.equals(myPublicDer)) {
            throw new Error('签发证书的公钥与本机私钥不匹配（证书被替换）');
        }
        // SAN URI 必须与请求的角色/UUID 一致
        const want: string = `URI:spiffe://testsecscan/${role}/${uuid}`;
        if (!String(leaf.subjectAltName || '').split(/,\s*/).includes(want)) {
            throw new Error(`签发证书的身份 URI 与请求不一致（期望 ${want}，实际 ${leaf.subjectAltName}）`);
        }
    }

    /** POST JSON；insecure=true 仅用于"首次注册（还没有 CA）"这一次请求 */
    private postJson(path: string, body: string, insecure: boolean): Promise<any> {
        return new Promise((resolve, reject) => {
            const opts: any = {
                method : 'POST',
                host   : this.hostOf(this.cfg.addr),
                port   : Number(this.cfg.addr.slice(this.cfg.addr.lastIndexOf(':') + 1)) || 443,
                path,
                headers: { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(body) },
            };
            if (insecure) {
                opts.rejectUnauthorized = false;
            } else {
                opts.ca = [fs.readFileSync(this.caPath(), 'utf8')];
                opts.cert = fs.readFileSync(this.certPath(), 'utf8');
                opts.key = fs.readFileSync(this.keyPath(), 'utf8');
                const sni: string = this.serverNameForTLS();
                if (sni) opts.servername = sni; // IP 连接不设 SNI（见 serverNameForTLS）
                opts.minVersion = 'TLSv1.3';
            }
            const req = https.request(opts, (res: any) => {
                const chunks: Buffer[] = [];
                res.on('data', (c: Buffer) => chunks.push(c));
                res.on('end', () => {
                    const text: string = Buffer.concat(chunks).toString('utf8');
                    if (res.statusCode !== 200) {
                        if (res.statusCode === 403 && text.includes(ALLOWLIST_REJECT_MARKER)) {
                            reject(new Error(allowlistRejectMessage()));
                            return;
                        }
                        if (text.includes(DUPLICATE_IDENTITY_MARKER)) {
                            reject(new Error(duplicateIdentityMessage(this.cfg.uuid)));
                            return;
                        }
                        reject(new Error(`HTTP ${res.statusCode}: ${text.slice(0, 200)}`));
                        return;
                    }
                    try { resolve(JSON.parse(text)); }
                    catch (e: any) { reject(new Error('响应不是合法 JSON: ' + (e?.message || e))); }
                });
            });
            req.on('error', (err: Error) => reject(err));
            req.write(body);
            req.end();
        });
    }
}

/**
 * isNormalDisconnect 判断"连接被对端断开"这类**正常**的传输中断。
 *
 * 为什么需要：控制器重启/关停、下行流被服务端关闭时，socket 会以 ECONNRESET / EPIPE /
 * ERR_STREAM_PREMATURE_CLOSE 结束。这是预期内的事件（上层会自动重连），但按 ERROR 级别
 * 记录会让真机日志里全是"报错"，真正的故障被淹没。这类中断降级为 WARN，其余保持 ERROR。
 */
function isNormalDisconnect(err: any): boolean {
    const code: string = String(err?.code || '');
    const msg: string = String(err?.message || err || '');
    return code === 'ECONNRESET' || code === 'EPIPE' || code === 'ERR_STREAM_PREMATURE_CLOSE'
        || /ECONNRESET|EPIPE|premature close/i.test(msg);
}

export { parseTcpSecFrames, buildTcpSecFrame };

export { TcpSecSocket, isNormalDisconnect };

export { isCertIdentityFailure };
