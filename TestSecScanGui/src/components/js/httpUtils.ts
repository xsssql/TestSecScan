/**
 * httpUtils.js  —— Vue3 HTTP 工具集
 *
 * 包含：
 *   parseRawHttpPacket(rawBase64OrBytes)
 *     解析类似 Burp 的原始 HTTP 请求包（base64 或 Uint8Array），
 *     返回结构化参数，postData 始终为 Uint8Array（二进制安全）
 *
 *   sendRequest(pkt, gConfig, emit?, pendingRequests?, pendingTimers?)
 *     发送 HTTP 请求（本地 Electron 或远程节点），更新 pkt 状态
 *
 * 依赖：window.api（由 preload.js 暴露）
 */

// ─────────────────────────────────────────────────────────────────────────────
// 工具：base64 ↔ Uint8Array
// ─────────────────────────────────────────────────────────────────────────────

/**
 * Uint8Array → base64 字符串
 * @param {Uint8Array} bytes
 * @returns {string}
 */
export function uint8ArrayToBase64(bytes: Uint8Array): string {
    let binary = '';
    const chunk = 8192; // 分批避免栈溢出（超大 body）
    for (let i = 0; i < bytes.length; i += chunk) {
        binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
    }
    return btoa(binary);
}

/**
 * base64 字符串 → Uint8Array
 * @param {string} b64
 * @returns {Uint8Array}
 */
export function base64ToUint8Array(b64: string): Uint8Array {
    const binary = atob(b64);
    const bytes  = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    return bytes;
}

// ─────────────────────────────────────────────────────────────────────────────
// 原始 HTTP 请求包解析
// ─────────────────────────────────────────────────────────────────────────────

/**
 * 解析原始 HTTP 请求包
 *
 * 输入支持：
 *   - base64 字符串（来自 pkt.rawBytes 转换后的 rawBase64）
 *   - Uint8Array（直接传原始字节）
 *
 * 返回结构（与 httpRequest() 参数完全对应）：
 * {
 *   method      : string        // GET / POST / PUT ...
 *   path        : string        // /1.php?a=1
 *   proto       : string        // HTTP/1.1
 *   host        : string        // example.com （从 Host 头解析）
 *   port        : number        // 80 / 443（从 Host 头解析，未指定时根据 isHttps 推断）
 *   isHttps     : boolean       // 由调用方传入（原始包里没有协议信息）
 *   headersText : string        // 多行 header 文本，每行 "Key: Value"
 *   headers     : object        // header 键值对象
 *   cookie      : string        // Cookie 头的值（已从 headers 中提取）
 *   postData    : Uint8Array    // body 原始字节（二进制安全，空时为 Uint8Array(0)）
 *   hasBody     : boolean       // 是否有 body
 *   rawBytes    : Uint8Array    // 完整原始请求包字节（不做任何修改）
 *   rawBase64   : string        // 完整原始包的 base64
 *   error       : string|null   // 解析失败原因
 * }
 *
 * @param {string|Uint8Array} input  base64 字符串 或 Uint8Array
 * @param {boolean} [isHttps=false]  是否 HTTPS（原始包里没有协议信息，由外部指定）
 * @returns {object}
 */
export function parseRawHttpPacket(input: string | Uint8Array, isHttps: boolean = false): any {
    // ── 1. 统一转为 Uint8Array ──────────────────────────
    let rawBytes: Uint8Array;

    if (typeof input === 'string') {
        // base64 输入
        try {
            rawBytes = base64ToUint8Array(input);
        } catch (e: any) {
            return _failResult(null, `base64 解码失败: ${e.message}`);
        }
    } else if (input instanceof Uint8Array) {
        rawBytes = input;
    } else if (Array.isArray(input)) {
        rawBytes = new Uint8Array(input);
    } else {
        return _failResult(null, '不支持的输入类型');
    }

    // ── 2. 找到头部与 body 的分隔位置 \r\n\r\n ──────────
    const SEP = [0x0d, 0x0a, 0x0d, 0x0a];
    let sepIdx = -1;

    for (let i = 0; i <= rawBytes.length - 4; i++) {
        if (rawBytes[i]     === SEP[0] &&
            rawBytes[i + 1] === SEP[1] &&
            rawBytes[i + 2] === SEP[2] &&
            rawBytes[i + 3] === SEP[3]) {
            sepIdx = i;
            break;
        }
    }

    const headerBytes: Uint8Array = sepIdx !== -1 ? rawBytes.slice(0, sepIdx) : rawBytes;
    const bodyBytes: Uint8Array   = sepIdx !== -1 ? rawBytes.slice(sepIdx + 4) : new Uint8Array(0);

    // ── 3. 解析头部（latin1 解码，保留所有字节） ─────────
    const headerStr: string = new TextDecoder('latin1').decode(headerBytes);
    const lines: string[] = headerStr.split(/\r?\n/);

    if (lines.length === 0 || !lines[0]) {
        return _failResult(rawBytes, '请求包为空');
    }

    // ── 4. 解析请求行 ────────────────────────────────────
    const requestLine: string = lines[0].trim();
    const reqLineParts: string[] = requestLine.split(' ');

    if (reqLineParts.length < 2) {
        return _failResult(rawBytes, `请求行格式错误: ${requestLine}`);
    }

    const method: string = reqLineParts[0].toUpperCase();
    const path: string = reqLineParts[1] || '/';
    const proto: string = reqLineParts[2] || 'HTTP/1.1';

    // ── 5. 解析请求头 ────────────────────────────────────
    const headers: Record<string, string> = {};
    const headerLines: string[] = [];

    for (let i = 1; i < lines.length; i++) {
        const line: string = lines[i].trim();
        if (!line) continue;

        const colonIdx: number = line.indexOf(':');
        if (colonIdx === -1) continue;

        const key: string = line.slice(0, colonIdx).trim().toLowerCase();
        const val: string = line.slice(colonIdx + 1).trim();

        if (key) {
            headers[key] = val;
            headerLines.push(`${key}: ${val}`);
        }
    }

    const hostHeader: string = headers['host'] || '';

    // ── 6. 提取 Host、Cookie ──────────────────────────────
    const cookie: string = headers['cookie'] || '';

    let host: string = hostHeader;
    let port: number = isHttps ? 443 : 80;

    if (hostHeader) {
        const hostParts: string[] = hostHeader.split(':');
        host = hostParts[0];
        if (hostParts[1]) port = parseInt(hostParts[1], 10);
    }

    // ── 7. 组装 headersText ──────────────────────────────
    const headersText: string = headerLines
        .filter((l: string) => !l.toLowerCase().startsWith('cookie:'))
        .join('\r\n');

    // ── 8. 返回结果 ──────────────────────────────────────
    const rawBase64: string = uint8ArrayToBase64(rawBytes);

    return {
        method,
        path,
        proto,
        host,
        port,
        isHttps,
        headersText,
        headers,
        cookie,
        postData: bodyBytes,
        hasBody: bodyBytes.length > 0,
        rawBytes,
        rawBase64,
        error: null,
    };
}
/** 解析失败时的占位返回 */
function _failResult(rawBytes: Uint8Array | null, errorMsg: string): any {
    return {
        method      : 'GET',
        path        : '/',
        proto       : 'HTTP/1.1',
        host        : '',
        port        : 80,
        isHttps     : false,
        headersText : '',
        headers     : {},
        cookie      : '',
        postData    : new Uint8Array(0),
        hasBody     : false,
        rawBytes    : rawBytes || new Uint8Array(0),
        rawBase64   : rawBytes ? uint8ArrayToBase64(rawBytes) : '',
        error       : errorMsg,
    };
}

// ─────────────────────────────────────────────────────────────────────────────
// 从响应状态行提取状态码
// ─────────────────────────────────────────────────────────────────────────────

/**
 * 从 HTTP 响应文本中提取状态码字符串，如 "200"
 * @param {string} responseText
 * @returns {string}
 */
export function parseStatusFromResponse(responseText: string): string {
    if (!responseText) return 'Error';
    const firstLine = responseText.split('\n')[0] || '';
    const match     = firstLine.match(/HTTP\/[\d.]+\s+(\d+)/);
    return match ? match[1] : 'Error';
}

// ─────────────────────────────────────────────────────────────────────────────
// sendRequest —— 发送 HTTP 请求（本地 Electron 或远程节点）
// ─────────────────────────────────────────────────────────────────────────────

type SendRequestOpts = {
    emit?: (event: string, ...args: any[]) => void;
    pendingRequests?: Map<string, any>;
pendingTimers?: Map<string, any>;
onSuccess?: (result: any) => void;
onError?: (errMsg: string) => void;
editorText?: string | null;
};

/**
 * 发送 HTTP 请求
 *
 * @param {object}  pkt              - 数据包对象（会被直接修改状态）
 * @param {object}  gConfig          - 全局配置
 * @param {object}  [opts]           - 可选参数
 * @param {Function} [opts.emit]     - Vue emit，用于触发 'save-all'
 * @param {Map}     [opts.pendingRequests] - 远程请求等待 Map（key: IdeTraffic）
 * @param {Map}     [opts.pendingTimers]   - 超时定时器 Map
 * @param {Function} [opts.onSuccess]     - 请求成功回调 (result) => void
 * @param {Function} [opts.onError]       - 请求失败回调 (errMsg) => void
 */
export async function sendRequestCC(pkt: any, gConfig: any, opts: SendRequestOpts = {}): Promise<void> {
    const { emit, pendingRequests, pendingTimers, onSuccess, onError } = opts;

    if (!pkt || pkt.sending) return;

    // ── 确保 rawBytes 与编辑器内容同步 ───────────────────
    if (opts.editorText != null) {
        const encoder   = new TextEncoder();
        pkt.rawBytes    = encoder.encode(opts.editorText);
        pkt.requestText = opts.editorText;
    }

    if (!pkt.rawBytes || pkt.rawBytes.length === 0) {
        console.warn('[sendRequest] rawBytes 为空，跳过');
        return;
    }

    pkt.sending = true;
    pkt.status  = 'sending';
    const startTime = Date.now();

    const rawBase64: string = uint8ArrayToBase64(pkt.rawBytes);

    // ── 远程节点模式 ──────────────────────────────────────
    if (gConfig.selectedNode) {
        if (!pendingRequests || !pendingTimers) {
            console.warn('[sendRequest] 远程模式需要传入 pendingRequests 和 pendingTimers');
            pkt.sending = false;
            return;
        }

        pendingRequests.set(pkt.IdeTraffic, { pkt, startTime });

        const timeoutMs: number = gConfig.timeoutMs || 30000;
        const timer = setTimeout(() => {
            _clearPendingRequest(pendingRequests, pendingTimers, pkt.IdeTraffic,
                `请求超时（超过 ${timeoutMs / 1000} 秒未收到响应）`);
        }, timeoutMs);
        pendingTimers.set(pkt.IdeTraffic, timer);

        const payload: any = {
            CommandA : 'httpReplay',
            Data     : {
                ID           : pkt.IdeTraffic,
                Name         : pkt.name,
                IdeTraffic   : pkt.IdeTraffic,
                PacketType   : pkt.packetType,
                ProxyUrl     : gConfig.proxyUrl    || '',
                IsHttps      : pkt.isHttps,
                RequestBytes : rawBase64,
                Status       : '',
                ResponseByte : null,
            },
        };

        await window.api?.TcpSend(
            'MainGui', 'httpReplay',
            gConfig.selectedNode, '',
            JSON.stringify(payload)
        );
        return;
    }

    // ── 本地 Electron 模式 ────────────────────────────────
    try {
        const result: any = await window.api?.httpRequest({
            rawBase64,
            targetHost      : pkt.targetHost,
            isHttps         : pkt.isHttps,
            proxyUrl        : gConfig.proxyUrl        || '',
            timeoutMs       : gConfig.timeoutMs        || 30000,
            ignoreCertErrors: gConfig.ignoreCertErrors !== false,
        });

        if (result.success) {
            pkt.lastStatus       = result.statusCode ? String(result.statusCode) : parseStatusFromResponse(result.responseText);
            pkt.responseText     = result.bodyText    || result.responseText || '';
            pkt.lastResponseSize = pkt.responseText.length;
            pkt.lastElapsed      = Date.now() - startTime;
            pkt.lastSentAt       = new Date().toLocaleString();
            pkt.status           = 'success';

            pkt.responseHeaders  = result.headersMap  || {};
            pkt.responseCookie   = result.cookie      || '';

            onSuccess?.(result);
        } else {
            pkt.lastStatus   = 'Error';
            pkt.responseText = result.error || '请求失败';
            pkt.status       = 'error';
            onError?.(pkt.responseText);
        }
    } catch (err: any) {
        pkt.lastStatus   = 'Error';
        pkt.responseText = err.message || '请求失败';
        pkt.status       = 'error';
        onError?.(pkt.responseText);
    } finally {
        pkt.sending = false;
        emit?.('save-all');
    }
}

/**
 * 清理超时或失败的远程请求
 * @param {Map} pendingRequests
 * @param {Map} pendingTimers
 * @param {string} ideTraffic
 * @param {string} reason
 */
export function clearPendingRequest(pendingRequests: Map<string, any>, pendingTimers: Map<string, any>, ideTraffic: string, reason: string): void {
    _clearPendingRequest(pendingRequests, pendingTimers, ideTraffic, reason);
}

function _clearPendingRequest(pendingRequests: Map<string, any> | undefined, pendingTimers: Map<string, any> | undefined, ideTraffic: string, reason: string): void {
    const pending = pendingRequests?.get(ideTraffic);
    if (pending) {
        pending.pkt.lastStatus   = 'Error';
        pending.pkt.responseText = reason;
        pending.pkt.status       = 'error';
        pending.pkt.sending      = false;
        pendingRequests.delete(ideTraffic);
    }
    const timer = pendingTimers?.get(ideTraffic);
    if (timer) {
        clearTimeout(timer);
        pendingTimers.delete(ideTraffic);
    }
}