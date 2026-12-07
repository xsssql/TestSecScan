// 文件名: src/components/js/utils/tcpBus.ts
// TCP 事件总线 —— 全局单例
// 解决多个子组件重复注册 onReceiveGoData 导致监听器互相覆盖的问题
// 子组件只需订阅 tcpBus，不直接调用 window.api?.onReceiveGoData
//
// 【历史缓存机制】
// broadcast() 每次发出的数据都会按 commStr2（二级指令）为 key 缓存最新一条
// 新组件调用 on() 注册时，会立即收到所有已缓存的历史消息（回放）
// 这样即使组件比 TCP 数据晚挂载，也不会丢失初始化数据

type TcpArgs = [string, string, string, string, string, any];

type TcpCallback = (...args: TcpArgs) => void;

type TcpStatus = {
    connected: boolean;
    reason?: string;
    error?: string;
};

const listeners: Map<string, Set<TcpCallback>> = new Map();

// 历史消息缓存
const historyCache: Map<string, TcpArgs> = new Map();

// 历史缓存最大条数
const MAX_HISTORY = 50;

/**
 * 内部频道（`__` 前缀）：`__MsgTips__` / `__TcpStatus__`。
 *
 * 它们**不是 TCP 帧**的订阅者，而是本模块自己的旁路广播（`emitMsgTips` / `emitStatusChange`），
 * 参数布局与 TCP 帧（c1..c4/source/data）**完全不同**。因此：
 *   - `broadcast()` 不得扇出到内部频道（否则每一帧都会以 (cmd1, cmd2, ...) 调一次
 *     MsgTips 回调 —— 真机表现是底部状态栏被刷成「ToGuiVueDataGetTaskAiProgress」这类
 *     一级+二级指令拼接串）；
 *   - `on()` 的历史回放同理，内部缓存条目只回放给内部频道。
 * 这两条在 2026-09-22 的 TS 重写里丢失（旧 tcpBus.js 的 broadcast 有 `channel === '__MsgTips__'` 跳过），
 * 见 CLAUDE.md 3.270。
 */
function isInternalChannel(channel: string): boolean {
    return channel.startsWith('__');
}

const tcpBus = {

    /**
     * 订阅频道
     */
    on(
        channel: string,
        callback: TcpCallback,
        replayHistory: boolean = true
    ): () => void {

        if (!listeners.has(channel)) {
            listeners.set(channel, new Set());
        }

        listeners.get(channel)!.add(callback);

        // 回放历史缓存
        // 内部缓存条目（`__INTERNAL_TCP_STATUS__`）只回放给内部频道：业务组件订阅的是
        // TCP 帧，拿到状态条目只会触发一次无意义的回调（见 isInternalChannel 说明）。
        if (replayHistory && historyCache.size > 0) {
            const wantInternal = isInternalChannel(channel);
            setTimeout(() => {
                historyCache.forEach((args, key) => {
                    if (isInternalChannel(key) !== wantInternal) return;
                    try {
                        callback(...args);
                    } catch (err) {
                        console.error(`[tcpBus] 回放异常:`, err);
                    }
                });
            }, 0);
        }

        // ✔ 明确返回类型：() => void（解决你报错点）
        return (): void => tcpBus.off(channel, callback);
    },

    /**
     * 取消订阅
     */
    off(channel: string, callback: TcpCallback): void {
        if (listeners.has(channel)) {
            const set = listeners.get(channel)!;
            set.delete(callback);

            if (set.size === 0) {
                listeners.delete(channel);
            }
        }
    },

    /**
     * 广播数据（保留 fan-out 设计，2026-08-30 修复 GUI 刷屏）
     * 历史原因：大量模块用 tcpBus.on(模块名, (c1, c2, c3, c4, src, data) => { if (c2 !== 'X') return; ... })
     * 这种写法依赖「每条 TCP 帧都触发所有订阅者、由回调内部用 c2 二次过滤」。
     * 一旦改成严格路由，这些模块全部失效 → 看似刷屏消失，实际是数据流死了。
     * 真正的根因不是 broadcast 触发太多，而是某些订阅者（写操作回调）默认 replayHistory=true，
     * 在组件 onMounted 里会回放历史响应并触发 saveRule → loadRules 循环。
     * 修复：保留 fan-out；写操作回调必须传 replayHistory=false。
     */
    broadcast(
        commStr1: string,
        commStr2: string,
        commStr3: string,
        commStr4: string,
        source: string,
        data: any
    ): void {

        const cacheKey = String(commStr2 || commStr1 || 'unknown');
        historyCache.set(cacheKey, [commStr1, commStr2, commStr3, commStr4, source, data]);

        if (historyCache.size > MAX_HISTORY) {
            const oldestKey = historyCache.keys().next().value;
            historyCache.delete(oldestKey);
        }

        // fan-out：所有订阅者都会收到，模块内用 c2 二次过滤
        // **但内部频道必须跳过**：MsgTips/TCP 状态的参数布局与 TCP 帧不同，
        // 扇过来会让状态栏把「一级指令+二级指令」当成提示文案（见 isInternalChannel）。
        listeners.forEach((cbs, channel) => {
            if (isInternalChannel(channel)) return;
            cbs.forEach(cb => {
                try {
                    cb(commStr1, commStr2, commStr3, commStr4, source, data);
                } catch (err) {
                    console.error(`[tcpBus] 订阅回调异常:`, err);
                }
            });
        });
    },

    /**
     * TCP状态广播
     */
    emitStatusChange(status: TcpStatus): void {

        const safeStatus: TcpStatus = {
            connected: !!status.connected,
            reason: status.reason || '',
            error: status.error || ''
        };

        // 缓存与回调都只传**状态对象本身**（订阅方签名是 (status) => void）：
        // 曾经误按 TCP 帧布局传 ('1'/'0', '', '', '', '', status)，订阅方拿到的第 1 个参数
        // 变成字符串、`typeof status !== 'object'` 直接 return —— 断开事件实际上从未送达
        // NewWebTask / ScanSetting / ReplayModule / 插件宿主（2026-09-22 修复，见 CLAUDE.md 3.270）。
        historyCache.set('__INTERNAL_TCP_STATUS__', [safeStatus]);

        if (listeners.has('__TcpStatus__')) {
            listeners.get('__TcpStatus__')!.forEach(cb => {
                try {
                    cb(safeStatus);
                } catch (err) {
                    console.error('[tcpBus] TcpStatus异常:', err);
                }
            });
        }
    },

    /**
     * 订阅 TCP 状态
     */
    onStatusChange(callback: (status: TcpStatus) => void): () => void {
        return this.on('__TcpStatus__', callback as any, true);
    },

    /**
     * MsgTips
     * 回调签名与 onMsgTips 声明一致：`(arg1, arg2, level)`。
     * 曾经误传 6 个参数（('', '', '', '', '', level)）—— 订阅方拿到的第 3 个参数是空串，
     * `level === 1/2` 永远不成立，于是 MsgTips 一条都进不了「日志信息」页签
     * （与「状态栏显示过什么，日志信息里就必须有什么」的约定冲突，2026-09-22 修复）。
     */
    emitMsgTips(arg1: string, arg2: string, level: number): void {
        if (listeners.has('__MsgTips__')) {
            listeners.get('__MsgTips__')!.forEach(cb => {
                try {
                    cb(arg1, arg2, level);
                } catch (err) {
                    console.error('[tcpBus] MsgTips异常:', err);
                }
            });
        }
    },

    onMsgTips(callback: (arg1: string, arg2: string, level: number) => void): () => void {
        return tcpBus.on('__MsgTips__', callback as any, false);
    },

    /**
     * 解析 broadcast 回调最后一个参数（data）
     * Electron 主进程 TcpClient._dispatchPacket 直接透传 TCP body 的 Buffer，
     * 经 IPC/contextBridge 到达渲染进程时是 Uint8Array（或字符串），需要解码 + JSON.parse。
     * 已是普通对象则原样返回，兼容 historyCache 中缓存的各类历史形态。
     */
    parseData(raw: unknown): any {
        if (raw == null) return null;
        if (typeof raw === 'object' && !(raw instanceof Uint8Array) && !Array.isArray(raw)) {
            return raw;
        }
        try {
            let text: string;
            if (typeof raw === 'string') {
                text = raw;
            } else if (raw instanceof Uint8Array || Array.isArray(raw)) {
                text = new TextDecoder('utf-8').decode(raw as ArrayBuffer);
            } else {
                return null;
            }
            return JSON.parse(text);
        } catch {
            return null;
        }
    },

    /**
     * 清空缓存
     */
    clearHistory(): void {
        historyCache.clear();
    },

    /**
     * 调试
     */
    debug(): void {
        listeners.forEach((cbs, channel) => {
            console.log(channel, cbs.size);
        });

        console.log('history size:', historyCache.size);
    }
};

export default tcpBus;