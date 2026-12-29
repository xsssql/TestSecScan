/**
 * 文件路径 ./eleMain/Httprequest.ts (带详细调试日志版)
 * 封装 HTTP/HTTPS 请求，支持代理、原始字节发送、Chromium 引擎回退等。
 */
'use strict';

import net from 'net';
import tls from 'tls';
import zlib from 'zlib';
import { URL } from 'url';
import { guiLogInfo } from './guiLog';

// ─────────────────────────────────────────────
// 调试日志辅助
// ─────────────────────────────────────────────
const DEBUG: boolean = true;

/**
 * 这些 tag 属于**网络/重放排障**，除控制台外还要落 GUI 系统日志。
 *
 * 为什么必须落盘：主进程的 `console.log` **不会**进 `log/gui-system-<日期>.log`
 * （那份文件只收渲染进程转发过来的 console 与主进程的 warn/error）。
 * 而"到底发出去了什么报文、服务端回了几个字节"**只存在于主进程这一侧** ——
 * 用户报障时日志里一个字都没有，只能靠猜（2026-09-22 的"本地直发超时"就吃了这个亏）。
 */
const NET_LOG_TAGS: RegExp = /^(RAW-|TCP-|TLS-|PROXY-|HTTP-REPLAY)/;

function log(tag: string, message: string, ...args: any[]): void {
    if (!DEBUG) return;
    const timestamp: string = new Date().toISOString().split('T')[1].split('Z')[0];
    console.log(`[${timestamp}] [${tag}] ${message}`, ...args);
    if (NET_LOG_TAGS.test(tag)) {
        const extra: string = args.length
            ? ' ' + args.map((a: any) => (typeof a === 'string' ? a : JSON.stringify(a))).join(' ')
            : '';
        guiLogInfo(tag, message + extra);
    }
}

// ─────────────────────────────────────────────
// 内部工具
// ─────────────────────────────────────────────

function parseUrl(urlStr: string) {
    const normalized: string = /^https?:\/\//i.test(urlStr) ? urlStr : `http://${urlStr}`;
    const u: URL = new URL(normalized);
    const isHttps: boolean = u.protocol === 'https:';
    const defaultPort: number = isHttps ? 443 : 80;
    return {
        hostname : u.hostname,
        port     : u.port ? parseInt(u.port, 10) : defaultPort,
        path     : u.pathname + u.search,
        isHttps,
        href     : u.href,
    };
}

function parseHeadersText(headersText: string) {
    const headers: Record<string, string> = {};
    if (!headersText) return headers;
    for (const line of headersText.split(/\r?\n/)) {
        const idx: number = line.indexOf(':');
        if (idx < 1) continue;
        const key: string = line.slice(0, idx).trim();
        const val: string = line.slice(idx + 1).trim();
        if (key) headers[key] = val;
    }
    return headers;
}

// ─────────────────────────────────────────────
// HTTP 响应解析
// ─────────────────────────────────────────────

function decodeChunked(buf: Buffer): Buffer {
    log('HTTP-DECODE', `开始处理 Chunked 编码, 原始大小: ${buf.length} bytes`);
    const parts: Buffer[] = [];
    let offset: number = 0;

    while (offset < buf.length) {
        const crlfIdx: number = buf.indexOf('\r\n', offset);
        if (crlfIdx === -1) break;

        const sizeLine: string = buf.slice(offset, crlfIdx).toString('latin1').trim();
        const chunkSize: number = parseInt(sizeLine.split(';')[0], 16);

        if (isNaN(chunkSize)) {
            log('HTTP-DECODE', 'Chunk 大小解析失败', sizeLine);
            break;
        }
        if (chunkSize === 0) break;

        offset = crlfIdx + 2;
        const chunkEnd: number = offset + chunkSize;

        if (chunkEnd > buf.length) {
            log('HTTP-DECODE', '数据截断, 尽量保留已知部分');
            parts.push(buf.slice(offset));
            break;
        }

        parts.push(buf.slice(offset, chunkEnd));
        offset = chunkEnd + 2;
    }

    const result: Buffer = Buffer.concat(parts);
    log('HTTP-DECODE', `Chunked 还原完成, 还原后大小: ${result.length} bytes`);
    return result;
}

function decompressBody(buf: Buffer, encoding: string): Promise<Buffer> {
    if (!encoding || !buf || buf.length === 0) return Promise.resolve(buf);

    const enc: string = encoding.toLowerCase().trim();
    log('HTTP-DECODE', `检测到压缩格式: ${enc}`);

    const decompress = (fn: any) =>
        new Promise<Buffer>((resolve) => {
            fn(buf, (err: Error | null, result: Buffer) => {
                if (err) {
                    log('HTTP-DECODE', `解压失败(${enc}): ${err.message}`);
                    resolve(buf);
                } else {
                    resolve(result);
                }
            });
        });

    if (enc === 'gzip')    return decompress(zlib.gunzip);
    if (enc === 'deflate') return decompress(zlib.inflate);
    if (enc === 'br')      return decompress(zlib.brotliDecompress);

    return Promise.resolve(buf);
}

async function parseHttpResponse(buf: Buffer) {
    const HEADER_SEP: Buffer = Buffer.from('\r\n\r\n');
    const sepIdx: number = buf.indexOf(HEADER_SEP);

    if (sepIdx === -1) {
        log('HTTP-PARSE', '警告: 未找到 HTTP 响应头结束标志(CRLF CRLF)');
        return {
            StatusCode : 0, Proto: '', Status: '', StatusLine: '',
            Headers: {}, HeadersMap: {}, Cookie: '',
            RawHeaders: buf.toString('latin1'),
            Body: buf, BodyRaw: buf,
        };
    }

    const headerPart: string = buf.slice(0, sepIdx).toString('latin1');
    let rawBody: Buffer = buf.slice(sepIdx + HEADER_SEP.length);
    const lines: string[] = headerPart.split('\r\n');
    const statusLine: string = lines[0] || '';

    log('HTTP-PARSE', `收到状态行: ${statusLine}`);

    const statusMatch: RegExpMatchArray | null = statusLine.match(/^(HTTP\/\S+)\s+(\d+)\s*(.*)/i);
    const proto: string = statusMatch ? statusMatch[1] : '';
    const statusCode: number = statusMatch ? parseInt(statusMatch[2], 10) : 0;
    const statusText: string = statusMatch ? statusMatch[2] + ' ' + (statusMatch[3] || '') : '';

    const headersRaw: Record<string, string[]> = {};
    const headersMap: Record<string, string> = {};
    const cookies: string[] = [];

    for (let i: number = 1; i < lines.length; i++) {
        const idx: number = lines[i].indexOf(':');
        if (idx < 1) continue;
        const k: string = lines[i].slice(0, idx).trim();
        const v: string = lines[i].slice(idx + 1).trim();
        if (!k) continue;
        if (!headersRaw[k]) headersRaw[k] = [];
        headersRaw[k].push(v);
        headersMap[k.toLowerCase()] = v;
        if (k.toLowerCase() === 'set-cookie') cookies.push(v);
    }

    const headersMapOrig: Record<string, string> = {};
    for (const [k, arr] of Object.entries(headersRaw)) {
        headersMapOrig[k] = arr[arr.length - 1];
    }
    const allHeadersMap: Record<string, string> = { ...headersMap, ...headersMapOrig };

    const transferEncoding: string = (headersMap['transfer-encoding'] || '').toLowerCase();
    if (transferEncoding.includes('chunked')) {
        rawBody = decodeChunked(rawBody);
    }

    const contentEncoding: string = headersMap['content-encoding'] || '';
    const decompressedBody: Buffer = await decompressBody(rawBody, contentEncoding);

    return {
        StatusCode : statusCode,
        Proto      : proto,
        Status     : statusText.trim(),
        StatusLine : statusLine,
        Headers    : headersRaw,
        HeadersMap : allHeadersMap,
        Cookie     : cookies.join('; '),
        RawHeaders : lines.slice(1).join('\r\n'),
        Body       : decompressedBody,
        BodyRaw    : rawBody,
    };
}

// ─────────────────────────────────────────────
// SOCKS5 & TCP 核心
// ─────────────────────────────────────────────
/** 把 IPv6 字面量展开成 8 组 16 位十六进制（支持 :: 缩写与内嵌 IPv4） */
function expandIPv6(ip: string): string {
    let s: string = String(ip || '').replace(/^\[|\]$/g, '');
    const v4 = s.match(/(\d+\.\d+\.\d+\.\d+)$/);
    if (v4) {
        const p: number[] = v4[1].split('.').map((n: string) => parseInt(n, 10));
        s = s.slice(0, -v4[1].length) + ((p[0] << 8) | p[1]).toString(16) + ':' + ((p[2] << 8) | p[3]).toString(16);
    }
    const parts: string[] = s.split('::');
    if (parts.length === 2) {
        const left: string[] = parts[0] ? parts[0].split(':') : [];
        const right: string[] = parts[1] ? parts[1].split(':') : [];
        const zeros: string[] = new Array(Math.max(0, 8 - left.length - right.length)).fill('0');
        s = left.concat(zeros, right).join(':');
    }
    const groups: string[] = s.split(':');
    while (groups.length < 8) groups.push('0');
    return groups.slice(0, 8).join(':');
}

function connectViaSocks5(
    { proxyHost, proxyPort, proxyUser, proxyPass, targetHost, targetPort }:
    {
        proxyHost: string,
        proxyPort: number,
        proxyUser: string,
        proxyPass: string,
        targetHost: string,
        targetPort: number
    }
): Promise<any> {
    return new Promise((resolve: any, reject: any) => {
        log('PROXY-SOCKS5', `正在连接代理 ${proxyHost}:${proxyPort}...`);
        const socket: any = net.createConnection({ host: proxyHost, port: proxyPort }, () => {
            const hasAuth: boolean = !!(proxyUser && proxyPass);
            log('PROXY-SOCKS5', `代理已连接, 发送握手(Auth: ${hasAuth})`);
            socket.write(hasAuth
                ? Buffer.from([0x05, 0x02, 0x00, 0x02])
                : Buffer.from([0x05, 0x01, 0x00])
            );

            let step: string = 'auth-method';

            socket.on('data', (chunk: Buffer) => {
                if (step === 'auth-method') {
                    if (chunk[1] === 0xFF) { reject(new Error('SOCKS5: 无可用认证方式')); return; }
                    if (chunk[1] === 0x02 && hasAuth) {
                        step = 'auth-login';
                        log('PROXY-SOCKS5', '发送身份认证信息...');
                        const user: Buffer = Buffer.from(proxyUser);
                        const pass: Buffer = Buffer.from(proxyPass);
                        socket.write(Buffer.concat([
                            Buffer.from([0x01, user.length]), user,
                            Buffer.from([pass.length]), pass,
                        ]));
                    } else {
                        step = 'connect';
                        sendConnect();
                    }
                } else if (step === 'auth-login') {
                    if (chunk[1] !== 0x00) { reject(new Error('SOCKS5: 认证失败')); return; }
                    log('PROXY-SOCKS5', '身份认证成功');
                    step = 'connect';
                    sendConnect();
                } else if (step === 'connect') {
                    if (chunk[1] !== 0x00) {
                        reject(new Error(`SOCKS5 隧道建立失败, 错误码: ${chunk[1]}`));
                        return;
                    }
                    log('PROXY-SOCKS5', `隧道建立成功 -> ${targetHost}:${targetPort}`);
                    socket.removeAllListeners('data');
                    resolve(socket);
                }
            });

            function sendConnect(): void {
                log('PROXY-SOCKS5', `请求连接目标: ${targetHost}:${targetPort}`);
                // 目标为 IP 字面量时用 ATYP=0x01/0x04，域名才用 0x03（部分代理拒绝 IP 以域名形式提交）
                let addrPart: Buffer;
                const ipVer: number = net.isIP(targetHost);
                if (ipVer === 4) {
                    const parts: number[] = targetHost.split('.').map((n: string) => parseInt(n, 10) & 0xFF);
                    addrPart = Buffer.from([0x01, parts[0], parts[1], parts[2], parts[3]]);
                } else if (ipVer === 6) {
                    // IPv6：展开成 16 字节
                    const full: string = expandIPv6(targetHost);
                    const bytes: number[] = [0x04];
                    const groups: string[] = full.split(':');
                    for (const g of groups) {
                        const val: number = parseInt(g || '0', 16);
                        bytes.push((val >> 8) & 0xFF, val & 0xFF);
                    }
                    addrPart = Buffer.from(bytes);
                } else {
                    const host: Buffer = Buffer.from(targetHost);
                    addrPart = Buffer.concat([Buffer.from([0x03, host.length]), host]);
                }
                socket.write(Buffer.concat([
                    Buffer.from([0x05, 0x01, 0x00]),
                    addrPart,
                    Buffer.from([(targetPort >> 8) & 0xFF, targetPort & 0xFF]),
                ]));
            }
        });
        socket.on('error', (e: Error) => {
            log('PROXY-SOCKS5', `Socket 错误: ${e.message}`);
            reject(e);
        });
    });
}

function createBaseConnection(
    { hostname, port, proxyUrl }:
    { hostname: string, port: number, proxyUrl?: string }
): Promise<any> {
    return new Promise((resolve: any, reject: any) => {
        if (!proxyUrl) {
            log('TCP-CONN', `正在直连 ${hostname}:${port}...`);
            const socket: any = net.createConnection({ host: hostname, port }, () => {
                log('TCP-CONN', '连接建立成功');
                resolve(socket);
            });
            socket.on('error', reject);
            return;
        }

        let proxy: any;
        try { proxy = new URL(proxyUrl); } catch(e: any) { return reject(new Error(`代理地址格式错误: ${proxyUrl}`)); }

        if (proxy.protocol === 'http:' || proxy.protocol === 'https:') {
            const proxyPort: number = proxy.port ? parseInt(proxy.port) : 8080;
            log('PROXY-HTTP', `使用 HTTP CONNECT 隧道: ${proxy.hostname}:${proxyPort}`);
            const socket: any = net.createConnection({ host: proxy.hostname, port: proxyPort }, () => {
                const auth: string = proxy.username
                    ? `Proxy-Authorization: Basic ${Buffer.from(`${proxy.username}:${proxy.password}`).toString('base64')}\r\n`
                    : '';
                socket.write(`CONNECT ${hostname}:${port} HTTP/1.1\r\nHost: ${hostname}:${port}\r\n${auth}\r\n`);

                let headerBuf: string = '';
                const onData = (chunk: Buffer) => {
                    headerBuf += chunk.toString('latin1');
                    if (headerBuf.includes('\r\n\r\n')) {
                        socket.removeListener('data', onData);
                        if (headerBuf.includes(' 200 ')) {
                            log('PROXY-HTTP', '隧道连接成功');
                            resolve(socket);
                        } else {
                            reject(new Error(`HTTP 代理拒绝连接: ${headerBuf.split('\r\n')[0]}`));
                        }
                    }
                };
                socket.on('data', onData);
            });
            socket.on('error', reject);

        } else if (proxy.protocol === 'socks5:') {
            connectViaSocks5({
                proxyHost : proxy.hostname,
                proxyPort : parseInt(proxy.port) || 1080,
                proxyUser : proxy.username || '',
                proxyPass : proxy.password || '',
                targetHost: hostname,
                targetPort: port,
            }).then(resolve).catch(reject);

        } else {
            reject(new Error(`不支持的代理协议: ${proxy.protocol}`));
        }
    });
}

// ─────────────────────────────────────────────
// 原始字节发送 (Raw Send)
// ─────────────────────────────────────────────

/**
 * 把原始报文切成「头部文本 + 正文字节」。
 *
 * 关键点：**正文必须用原始 Buffer 按字节切**，不能用字符串长度算偏移 ——
 * 报文若是 `\n` 结尾（很多工具复制出来就是），统一换行成 `\r\n` 后头部会变长，
 * 按"规范化后的头部长度"取正文就会**切歪**（正文整体偏移几个字节）。
 * 这里直接在原始字节里找空行，`\r\n\r\n` 与 `\n\n` 都认。
 */
function splitHeadBody(raw: Buffer): { headText: string, body: Buffer } {
    const s: string = raw.toString('latin1');
    const m: RegExpMatchArray | null = s.match(/\r?\n\r?\n/);
    if (!m || m.index === undefined) return { headText: s, body: Buffer.alloc(0) };
    return { headText: s.slice(0, m.index), body: raw.slice(m.index + m[0].length) };
}


/**
 * 原始字节发送 (Raw Send) - 完整修正版
 *
 * 与走扫描节点（Go）的区别，以及为什么这里更容易出问题：
 *   · Go 侧 `scanFun/HttpReplay.go` 是**解析报文 → net/http 重建请求 → 发送**，
 *     目标 host/port 从报文里现取，net/http 还会保证 Host/Content-Length/行结束符合法；
 *   · 这里是**把字节原样发出去**，连接目标由调用方（渲染进程）给 —— 所以"连到哪"
 *     与"报文里写的 Host 是什么"是**两条独立信息**，一旦不一致就会连错地方
 *     （2026-09-22 实测：报文是 811 端口、连接目标却是 80，表现为"已连接但零响应"）。
 */
async function sendRawHttpRequest({
                                      rawBytes,
                                      hostname,
                                      port,
                                      isHttps,
                                      proxyUrl        = '',
                                      ignoreCertErrors= true,
                                      timeoutMs       = 30000,
                                  }: {
    rawBytes: Buffer,
    hostname: string,
    port: number,
    isHttps: boolean,
    proxyUrl?: string,
    ignoreCertErrors?: boolean,
    timeoutMs?: number,
}): Promise<Buffer> {

    // ─── 核心修复：全能报文预处理 ───
    try {
        // 1. 统一换行符（\n → \r\n）；`\r\n\r\n` 与 `\n\n` 都算头部终止符
        const separator: string = '\r\n\r\n';
        const hasTerminator: boolean = /\r?\n\r?\n/.test(rawBytes.toString('latin1'));

        {
            // 注意：这里**不再**只在"找到了分界点"时才处理（见下面 else 分支的说明）。
            //
            // 正文一律用 `splitHeadBody` **按原始字节**切：此前是
            // `rawBytes.slice(Buffer.from(规范化后的 head).length + 4)`，
            // 报文若是 `\n` 结尾，规范化成 `\r\n` 后 head 变长，正文就被**切歪**了
            // （整体偏移若干字节，二进制正文尤其致命）。切分逻辑见 splitHeadBody 的注释。
            const split: { headText: string, body: Buffer } = splitHeadBody(rawBytes);
            let head: string;
            let bodyPart: Buffer;
            if (hasTerminator) {
                head = split.headText.replace(/\r\n/g, '\n').replace(/\n/g, '\r\n');
                bodyPart = split.body;
            } else {
                // 报文里**没有**头部终止符（`\r\n\r\n`）——两种来源：
                //   ① 编辑器里的请求末尾空行被吃掉（手工编辑/复制粘贴时很常见）；
                //   ② 报文本来就是"裸头 + 无正文"。
                // 此时必须**补上**终止符：HTTP 里头部块必须以空行结束，缺了它服务端会认为
                // "请求头还没发完"而**一直等**，客户端只能干等到超时
                // （用户 2026-09-22 反馈的"本地直发超时"就是这条；走扫描节点时不经过本函数，
                //   所以节点侧重放正常）。
                head = rawBytes.toString('latin1').replace(/\r\n/g, '\n').replace(/\n/g, '\r\n')
                    .replace(/(\r\n)+$/, '');
                bodyPart = Buffer.alloc(0);
                log('RAW-FIX', '报文缺少头部终止符，已自动补上（否则服务端会一直等请求头）');
            }

            // 3. 连接目标 vs 报文 Host 一致性告警
            //
            // 这两者是**独立信息**：目标来自渲染进程（`targetHost`），Host 来自报文本身。
            // 不一致时不会报错，只会"连到另一个地方" —— 表现为**连上了但对方零响应**，
            // 极难排查（2026-09-22 实测：报文 Host 是 `10.10.10.192:811`，目标却是
            // `10.10.10.192:80`，白等 30 秒超时）。这里显式告警，把"连错地方"变成一眼可见。
            const hostMatch: RegExpMatchArray | null = head.match(/^Host:\s*(.+)$/im);
            if (hostMatch) {
                const hostVal: string = hostMatch[1].trim();
                const hParts: string[] = hostVal.split(':');
                const pktHost: string = hParts[0];
                const pktPort: number = hParts[1] ? parseInt(hParts[1], 10) : (isHttps ? 443 : 80);
                if (pktHost.toLowerCase() !== hostname.toLowerCase() || pktPort !== port) {
                    log('RAW-WARN',
                        `连接目标与报文 Host 不一致：目标是 ${hostname}:${port}，` +
                        `报文 Host 是 ${hostVal}（${pktHost}:${pktPort}）——` +
                        `若服务端零响应，先确认这里是不是连错了地方`);
                }
            }

            // 4. 强制 `Connection: close`（2026-09-20 改为**总是**加，不再只在原来是 keep-alive 时替换）
            //
            // 为什么必须总是加：响应是否"读完了"只有三种判定方式 ——
            //   Content-Length / chunked 终止块 / **服务端关闭连接**。
            // 前两者缺失时（如 204/304、HTTP/1.0 风格响应、或服务端选择不发送长度）就只剩"等它关"。
            // 若请求没带 Connection 头，HTTP/1.1 默认 keep-alive，服务端**不会主动关** ⇒
            // 我们要一直等到 timeoutMs 才失败（用户看到的就是"请求超时 (30000ms)"）。
            // 显式声明 close 后服务端会在响应结束后关闭，`end` 事件随即触发、正常收尾。
            if (/^Connection:/im.test(head)) {
                head = head.replace(/^Connection:.*$/im, 'Connection: close');
            } else {
                head += '\r\nConnection: close';
            }

            // 5. 重新计算 Content-Length
            // 扫描 Head 看看有没有这个字段，有则强制更新
            if (/Content-Length:/i.test(head)) {
                head = head.replace(/Content-Length:\s*\d+/gi, `Content-Length: ${bodyPart.length}`);
            } else if (bodyPart.length > 0) {
                // 如果没有这个字段但有 Body，自动补上
                head += `\r\nContent-Length: ${bodyPart.length}`;
            }

            // 6. 重新封包为原始二进制
            rawBytes = Buffer.concat([
                Buffer.from(head + separator, 'latin1'),
                bodyPart
            ]);

            log('RAW-FIX', `报文已强制格式化。新 Body 长度: ${bodyPart.length}, Connection: close`);
            log('RAW-SEND', `实际发出 -> ${hostname}:${port}，头部首行: ${head.split('\r\n')[0]}`);
        }
    } catch (e: any) {
        log('RAW-FIX-ERR', '报文自动修复失败:', e.message);
    }

    // ─── 修正结束 ───

    // 建立基础 TCP 连接
    //
    // ⚠️ 2026-09-20 修复：**超时定时器必须覆盖"建立连接"这一段**。
    // 原实现是 `const baseSocket = await createBaseConnection(...)` 之后才在 Promise 里起表，
    // 于是"TCP 连不上但也不报错"（对端被防火墙静默丢包、SYN 无响应）时：
    //   · 没有定时器 ⇒ 永远不超时、永不 reject；
    //   · 上层（GUI 的 `await window.api.httpRequest(...)`）一直挂着 ⇒ `pkt.sending` 恒为 true
    //     ⇒ 发送按钮一直是禁用态 —— 这正是用户反馈的"点击发送没有任何反应"。
    // 现在把连接放进同一个 Promise，先起表再连接：连不上/连太久都会在 timeoutMs 内失败并给出原因。
    return new Promise((resolve: (v: Buffer) => void, reject: (e: Error) => void) => {
        const chunks: Buffer[] = [];
        let finalSocket: any = null;
        let baseSocket: any = null;
        let isDone: boolean = false;
        let receivedBytes: number = 0;   // 服务端回过来的总字节数（0 = 一个字都没回）

        // 统一销毁函数，防止泄漏
        const destroyAll = (): void => {
            if (baseSocket) baseSocket.destroy();
            if (finalSocket) finalSocket.destroy();
        };

        // 超时处理（覆盖"连接 + 收发"全程；文案带上目标，便于区分"连不上"与"对端不回"）
        let connected: boolean = false;   // TCP/TLS 是否已建连（用于把超时原因说清楚）
        const timer: NodeJS.Timeout = setTimeout(() => {
            if (isDone) return;
            isDone = true;
            destroyAll();
            // **分三态**说清超时原因 —— 否则用户只看到"超时"，不知道该查哪一头。
            // 中间那一态（连上了但**一个字节都没回**）尤其重要：它不是"响应读不完"，
            // 而是"服务端根本没理会这条请求"，排查方向完全不同（报文不合规/连错地方/被代理吞）。
            let reason: string;
            if (!connected) {
                reason = `请求超时 (${timeoutMs}ms)：未能连接 ${hostname}:${port}` +
                    `（目标不可达、被防火墙丢包，或代理地址不正确）`;
            } else if (receivedBytes === 0) {
                reason = `请求超时 (${timeoutMs}ms)：已连接 ${hostname}:${port}，但服务端**没有任何响应**` +
                    `（0 字节）——多半是这条请求没被受理：连错了目标/端口、报文头部不合规` +
                    `（如声明了正文却没发正文、缺 Host），或被代理吞掉了`;
            } else {
                reason = `请求超时 (${timeoutMs}ms)：已连接 ${hostname}:${port}，收到 ${receivedBytes} 字节` +
                    `但响应未在限定时间内结束（该响应可能既无 Content-Length 也不是 chunked，` +
                    `需服务端关闭连接才能判定读完）`;
            }
            reject(new Error(reason));
        }, timeoutMs);

        const collect = (socket: any): void => {
            finalSocket = socket;
            let headersParsed: boolean = false;
            let contentLength: number = -1;       // -1 = 未知
            let isChunked: boolean = false;
            let headerBuf: Buffer = Buffer.alloc(0);
            let bodyReceived: number = 0;

            socket.on('data', (chunk: Buffer) => {
                log('RAW-SEND', `收到响应分片: ${chunk.length} bytes`);
                chunks.push(chunk);
                receivedBytes += chunk.length;

                // ── 尝试解析响应头（只做一次）──────────────────────────────
                if (!headersParsed) {
                    headerBuf = Buffer.concat([headerBuf, chunk]);
                    const sep: number = headerBuf.indexOf('\r\n\r\n');
                    if (sep === -1) return;   // 头部还没收完，继续等

                    headersParsed = true;
                    const headerText: string = headerBuf.slice(0, sep).toString('latin1');
                    const bodyAlready: number = headerBuf.length - sep - 4;  // \r\n\r\n = 4 字节

                    // 判断 Transfer-Encoding
                    if (/transfer-encoding:\s*chunked/i.test(headerText)) {
                        isChunked = true;
                        log('RAW-SEND', '响应使用 chunked 编码，等待终止块');
                    } else {
                        // 取 Content-Length
                        const clMatch: RegExpMatchArray | null = headerText.match(/content-length:\s*(\d+)/i);
                        if (clMatch) {
                            contentLength = parseInt(clMatch[1], 10);
                            log('RAW-SEND', `响应 Content-Length: ${contentLength}, 已收到 body: ${bodyAlready}`);
                        } else {
                            log('RAW-SEND', '无 Content-Length 且非 chunked，依赖连接关闭');
                        }
                    }

                    bodyReceived = bodyAlready;
                } else {
                    // 头部已解析，累加 body 字节数
                    bodyReceived += chunk.length;
                }

                // ── 判断是否已接收完整 ────────────────────────────────────
                if (isChunked) {
                    // chunked 结束标志："\r\n0\r\n\r\n"
                    const all: Buffer = Buffer.concat(chunks);
                    if (all.indexOf('0\r\n\r\n') !== -1) {
                        log('RAW-SEND', 'chunked 终止块已到达，主动结束');
                        finish();
                    }
                } else if (contentLength >= 0 && bodyReceived >= contentLength) {
                    log('RAW-SEND', `Content-Length 已满足 (${bodyReceived}/${contentLength})，主动结束`);
                    finish();
                }
                // 无 Content-Length 且非 chunked：继续依赖 end 事件（服务端会关闭）
            });


            socket.on('end', (): void => {
                log('RAW-SEND', '服务端关闭连接');
                finish();
            });

            socket.on('error', (err: Error) => {
                if (isDone) return;
                isDone = true;
                clearTimeout(timer);
                log('RAW-SEND', `传输过程中出错: ${err.message}`);
                destroyAll();
                reject(err);
            });

        };

        function finish(): void {
            if (isDone) return;
            isDone = true;
            clearTimeout(timer);
            destroyAll();
            resolve(Buffer.concat(chunks));
        }

        // 连接放在 Promise 内部（定时器已启动，见上）：连不上/连太久都会在 timeoutMs 内失败
        createBaseConnection({ hostname, port, proxyUrl })
            .then((sock: any) => {
                baseSocket = sock;
                connected = true;   // 建连成功（后续 TLS 握手失败会走 error 分支，超时文案不受影响）
                if (isDone) { sock.destroy(); return; }   // 已超时/已结束：别再用这条连接
                if (isHttps) {
                    log('TLS-CONN', `开始 TLS 握手 (SNI: ${hostname})...`);
                    // SNI（servername）不允许是 IP 字面量（RFC 6066）：显式传 IP 会让 Node 打印
                    // `DEP0123: Setting the TLS ServerName to an IP address is not permitted`
                    // （真机日志 26 次刷屏）。这里交给 Node 自行推导：
                    //   host 是 IP → servername 留空（不发 SNI），证书身份校验仍用 host 里的 IP；
                    //   host 是域名 → servername = 域名，行为与改动前一致。
                    const tlsOpts: any = {
                        socket             : sock,
                        host               : hostname,
                        rejectUnauthorized : !ignoreCertErrors,
                    };
                    if (net.isIP(hostname) === 0) tlsOpts.servername = hostname;
                    const tlsSocket: any = tls.connect(tlsOpts, () => {
                        log('TLS-CONN', `TLS 连接建立成功. 协议: ${tlsSocket.getProtocol()}`);
                        tlsSocket.write(rawBytes);
                    });
                    collect(tlsSocket);
                } else {
                    sock.write(rawBytes);
                    collect(sock);
                }
            })
            .catch((e: any) => {
                if (isDone) return;
                isDone = true;
                clearTimeout(timer);
                destroyAll();
                reject(e);
            });
    });
}

// ─────────────────────────────────────────────
// Chromium 栈 (net.request)
// ─────────────────────────────────────────────

async function httpRequestChromium(options: any): Promise<any> {
    let netModule: any;
    try {
        const electron = require('electron');
        netModule = electron.net;
    } catch (e: any) {
        log('CHROMIUM', '环境错误: 无法加载 electron.net');
        return { error: new Error('net.request 只能在 Electron 主进程中使用'), response: emptyResponse() };
    }

    const {
        urlStr, method = 'GET', postData = null, cookie = '',
        headersText = '', headers = {}, allowRedirects = true,
        proxyUrl = '', timeout = 30, maxResponseSize = 0
    }: any = options;

    const MAX_BODY_SIZE: number = maxResponseSize > 0 ? maxResponseSize : 200 * 1024 * 1024;
    const timeoutMs: number = timeout * 1000;

    log('CHROMIUM', `发起请求 [${method}] ${urlStr}`);

    const parsedHeadersText: any = parseHeadersText(headersText);
    const mergedHeaders: any = { ...headers, ...parsedHeadersText };
    if (cookie) mergedHeaders['Cookie'] = cookie;

    const bodyBuf: Buffer = postData ? (Buffer.isBuffer(postData) ? postData : Buffer.from(postData, 'utf8')) : Buffer.alloc(0);

    return new Promise((resolve: any) => {
        const reqOptions: any = {
            method: method.toUpperCase(),
            url: urlStr,
            redirect: 'manual',
        };

        if (proxyUrl && (proxyUrl.startsWith('http://') || proxyUrl.startsWith('https://'))) {
            reqOptions.proxy = proxyUrl;
        }

        let req: any;
        try {
            req = netModule.request(reqOptions);
        } catch (e: any) {
            return resolve({ error: e, response: emptyResponse() });
        }

        const finalHeaders: any = {
            'User-Agent': 'Mozilla/5.0 (compatible; ElectronApp/1.0)',
            'Accept': '*/*',
            'Accept-Encoding': 'gzip, deflate, br',
            ...mergedHeaders
        };

        for (const [k, v] of Object.entries(finalHeaders)) {
            try { req.setHeader(k, v as any); } catch (_) {}
        }

        const timer: NodeJS.Timeout = setTimeout(() => {
            req.abort();
            log('CHROMIUM', '请求超时');
            resolve({ error: new Error(`Chromium 超时 (${timeoutMs}ms)`), response: emptyResponse() });
        }, timeoutMs);

        req.on('response', (resp: any) => {
            log('CHROMIUM', `收到响应: ${resp.statusCode}`);
            const chunks: Buffer[] = [];
            let totalSize: number = 0;

            resp.on('data', (chunk: Buffer) => {
                totalSize += chunk.length;
                if (totalSize <= MAX_BODY_SIZE) chunks.push(chunk);
            });

            resp.on('end', async () => {
                clearTimeout(timer);
                const rawBody: Buffer = Buffer.concat(chunks);
                const contentEncoding: string = (resp.headers['content-encoding'] || '').toLowerCase();
                const body: Buffer = await decompressBody(rawBody, contentEncoding);

                const headersMap: any = {};
                const headersRaw: any = {};
                const cookies: string[] = [];

                for (const [k, v] of Object.entries(resp.headers)) {
                    const val: string = Array.isArray(v) ? v.join(', ') : (v as string);
                    headersMap[k.toLowerCase()] = val;
                    headersMap[k] = val;
                    headersRaw[k] = Array.isArray(v) ? v : [v];
                    if (k.toLowerCase() === 'set-cookie') (Array.isArray(v) ? v : [v]).forEach((c: string) => cookies.push(c));
                }

                const statusLine: string = `HTTP/${resp.httpVersion || '1.1'} ${resp.statusCode} ${resp.statusMessage || ''}`;

                resolve({
                    error: null,
                    response: {
                        // --- 统一字段格式 ---
                        StatusCode: resp.statusCode,
                        StatusLine: statusLine,
                        Headers:    headersRaw,
                        HeadersMap: headersMap,
                        RawHeaders: JSON.stringify(resp.headers), // Chromium 引擎只能拿到 JSON 化的头
                        Cookie: cookies.join('; '),
                        Proto: `HTTP/${resp.httpVersion || '1.1'}`,
                        Status: `${resp.statusCode} ${resp.statusMessage || ''}`,
                        // --- 数据字段 ---
                        BodyBase64: body.toString('base64')
                    }
                });
            });
        });

        req.on('error', (err: any) => {
            clearTimeout(timer);
            log('CHROMIUM', `请求发生错误: ${err.message}`);
            resolve({ error: err, response: emptyResponse() });
        });

        if (bodyBuf.length > 0) req.write(bodyBuf);
        req.end();
    });
}

// ─────────────────────────────────────────────
// 智能路由
// ─────────────────────────────────────────────

async function httpRequest(options: any = {}): Promise<any> {
    const { proxyUrl = '', engine = 'auto' } = options;

    log('ROUTE', `入口请求: engine=${engine}, proxy=${proxyUrl || 'none'}`);

    const forcedRaw: boolean = engine === 'raw' || (proxyUrl && proxyUrl.startsWith('socks5://'));
    if (forcedRaw) {
        log('ROUTE', '强制选择 [RAW TCP] 引擎 (由于 engine=raw 或使用 SOCKS5)');
        const result: any = await _httpRequestRaw(options);
        return { ...result, engine: 'raw' };
    }

    if (engine === 'chromium') {
        log('ROUTE', '强制选择 [Chromium] 引擎');
        const result: any = await httpRequestChromium(options);
        return { ...result, engine: 'chromium' };
    }

    // Auto
    log('ROUTE', 'Auto模式: 尝试首选 [Chromium] 引擎...');
    const result: any = await httpRequestChromium(options);
    if (!result.error) return { ...result, engine: 'chromium' };

    log('ROUTE', `Chromium 失败: ${result.error.message}, 自动回退到 [RAW-Fallback]...`);
    const rawResult: any = await _httpRequestRaw(options);
    return { ...rawResult, engine: rawResult.error ? 'failed' : 'raw-fallback' };
}
async function _httpRequestRaw(options: any): Promise<any> {
    const {
        urlStr, method = 'GET', postData = null, cookie = '',
        headersText = '', headers = {}, allowRedirects = true,
        proxyUrl = '', timeout = 30, maxResponseSize = 0, ignoreCertErrors = true
    }: any = options;

    const MAX_REDIRECTS: number = 10;
    const MAX_BODY_SIZE: number = maxResponseSize > 0 ? maxResponseSize : 200 * 1024 * 1024;
    const timeoutMs: number = timeout * 1000;

    let currentUrl: string = urlStr;
    let redirectCount: number = 0;
    let currentMethod: string = method.toUpperCase();

    const parsedHeadersText: any = parseHeadersText(headersText);
    const mergedHeaders: any = { ...headers, ...parsedHeadersText };
    if (cookie) mergedHeaders['Cookie'] = cookie;

    const bodyBuf: Buffer = postData ? (Buffer.isBuffer(postData) ? postData : Buffer.from(postData, 'utf8')) : Buffer.alloc(0);

    while (true) {
        log('RAW-CORE', `[第 ${redirectCount + 1} 次尝试] ${currentMethod} ${currentUrl}`);
        let parsed: any;
        try {
            parsed = parseUrl(currentUrl);
        } catch (e: any) {
            return { error: new Error(`URL 解析失败: ${e.message}`), response: emptyResponse() };
        }

        const { hostname, port, path, isHttps }: any = parsed;

        const requestHeaders: any = {
            'Host'            : hostname + ((isHttps && port !== 443) || (!isHttps && port !== 80) ? `:${port}` : ''),
            'User-Agent'      : 'Mozilla/5.0 (compatible; ElectronApp/1.0)',
            'Accept'          : '*/*',
            'Accept-Encoding' : 'gzip, deflate, br',
            'Connection'      : 'close',
            ...mergedHeaders,
        };



        if (bodyBuf.length > 0 && !requestHeaders['Content-Length']) requestHeaders['Content-Length'] = String(bodyBuf.length);
        // 重要修复：确保 Content-Length 正确计算
        if (bodyBuf.length > 0) {
            requestHeaders['Content-Length'] = String(bodyBuf.length);
        }

        // 构建原始报文
        // 核心修复：按标准 HTTP 格式拼装
        // 1. 请求行
        let headString: string = `${currentMethod} ${path || '/'} HTTP/1.1\r\n`;

        // 2. 循环添加 Headers，确保每一个 Header 后面都有 \r\n
        for (const [k, v] of Object.entries(requestHeaders)) {
            headString += `${k}: ${v}\r\n`;
        }

        // 3. 关键：Header 和 Body 之间必须有一个且仅有一个【空行】(\r\n)
        headString += '\r\n';

        log('HTTP-RAW', '修正后的报文头预览:\n' + headString);

        // 4. 将 Header(latin1) 和 Body(Buffer) 合并发送
        const rawRequest: Buffer = Buffer.concat([
            Buffer.from(headString, 'latin1'),
            bodyBuf
        ]);

        log('HTTP-RAW', '准备发送报文头:\n' + headString.trim());

        let rawResponse: Buffer;
        try {
            rawResponse = await sendRawHttpRequest({ rawBytes: rawRequest, hostname, port, isHttps, proxyUrl, ignoreCertErrors, timeoutMs });
        } catch (err: any) {
            return { error: err, response: emptyResponse() };
        }

        const response: any = await parseHttpResponse(rawResponse);
        log('RAW-CORE', `响应解析完成: ${response.StatusCode} (Body: ${response.Body.length} bytes)`);
        const bodyBase64: string = response.Body.toString('base64');
        const isRedirect: boolean = [301, 302, 303, 307, 308].includes(response.StatusCode);
        if (allowRedirects && isRedirect && redirectCount < MAX_REDIRECTS) {
            const location: any = response.HeadersMap['Location'] || response.HeadersMap['location'];
            if (location) {
                const nextUrl: string = new URL(location, currentUrl).href;
                log('RAW-CORE', `正在重定向 -> ${nextUrl}`);
                currentUrl = nextUrl;
                redirectCount++;
                if (response.StatusCode === 303) currentMethod = 'GET';
                continue;
            }
        }

        const base64Body: string = response.Body.toString('base64')


        return {
            error: null,
            response: {
                // --- 核心协议字段 ---
                StatusCode: response.StatusCode,
                StatusLine: response.StatusLine,
                Headers:    response.Headers,
                HeadersMap: response.HeadersMap,
                RawHeaders: response.RawHeaders,
                // --- 数据字段 ---
                BodyBase64: base64Body,  //  你的代码要求的关键字段// 其他元数据
                Proto:  response.Proto,
                Cookie: response.Cookie

            }
        };

    }
}

function emptyResponse(): any {
    return {
        StatusCode: 0, Proto: '', Status: '', StatusLine: '',
        Headers: {}, HeadersMap: {}, Cookie: '', RawHeaders: '',
        Body: Buffer.alloc(0), BodyRaw: Buffer.alloc(0),
    };
}

module.exports = { httpRequest, httpRequestChromium, sendRawHttpRequest, parseHttpResponse };