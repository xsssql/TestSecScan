/**
 * 插件桥：渲染进程与 iframe 插件之间的 postMessage 唯一通道
 *
 * 纯逻辑模块：tcpBus、发送函数、来源校验、业务 handler 全部通过依赖注入，
 * 不直接依赖 DOM / Electron / Vue，便于单元测试与复用。
 *
 * 职责：
 * - 握手：校验 SDK 协议版本，回复 tss:ready（附带主题变量）；
 * - RPC：接收 tss:invoke，做权限校验后分发给业务 handler，回 tss:response；
 * - TCP 订阅：把插件订阅的通道挂到宿主 tcpBus 上，按通道过滤后转发 tcp:data 事件；
 * - 事件推送：宿主主动向插件推送 menu:click / task:changed 等事件。
 */
import { hasPermission } from './permissions.ts';

/** 当前 SDK 协议版本（与 plugins-sdk/tss-sdk.js 的 API_VERSION 保持一致） */
export const SDK_API_VERSION = 1;

/** 插件错误码枚举（与设计文档第 6.3 节一致） */
export type PluginErrorCode =
  | 'TIMEOUT'
  | 'PERMISSION_DENIED'
  | 'METHOD_NOT_FOUND'
  | 'INVALID_ARGS'
  | 'TCP_SEND_FAILED'
  | 'PLUGIN_CRASHED'
  | 'NOT_READY'
  | 'API_VERSION_MISMATCH'
  | 'PLUGIN_DISABLED'
  | 'INTERNAL';

/** 统一错误结构 */
export interface PluginError {
  code: PluginErrorCode;
  message: string;
}

/** tcpBus 的最小接口（宿主 tcpBus 已满足） */
export interface TcpBusLike {
  on(
    channel: string,
    callback: (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any) => void,
    replayHistory?: boolean
  ): () => void;
}

/** 业务 handler 上下文：当前发起调用的插件 */
export interface BridgeHandlerContext {
  pluginId: string;
}

/** 业务 handler：处理一个 SDK 方法调用 */
export type BridgeHandler = (
  bridge: PluginBridge,
  args: unknown[],
  ctx: BridgeHandlerContext
) => unknown | Promise<unknown>;

/** 插件桥依赖注入项 */
export interface BridgeDeps {
  /** 宿主 tcpBus（TCP 事件总线） */
  tcpBus: TcpBusLike;
  /** 返回当前主题 CSS 变量（--tss-*） */
  getTheme: () => Record<string, string>;
  /** 返回当前主题模式（'light'|'dark'，SDK 用于 color-scheme/基座样式；缺省 light） */
  getThemeMode?: () => 'light' | 'dark';
  /** 向指定插件 iframe 发送 postMessage */
  postToPlugin: (pluginId: string, msg: unknown) => void;
  /** 校验消息来源是否为该插件的 iframe（防跨源伪造） */
  isFrameSource: (pluginId: string, source: unknown) => boolean;
  /** SDK 方法路径 -> handler 的映射表 */
  handlers?: Record<string, BridgeHandler>;
}

/** 单个插件的桥接会话状态 */
interface PluginSession {
  permissions: string[];
  ready: boolean;
  apiVersion: number;
  /** 已订阅的 TCP 通道 -> 取消订阅函数 */
  subscriptions: Map<string, () => void>;
}

export class PluginBridge {
  private sessions = new Map<string, PluginSession>();
  private deps: BridgeDeps;

  constructor(deps: BridgeDeps) {
    this.deps = deps;
  }

  /**
   * 注册插件会话（加载插件 tab 时调用；**幂等**）
   *
   * 重复注册只刷新权限白名单，绝不动 `ready` 与 TCP 订阅（2026-09-27 修复）：
   * 插件清单会被反复重扫（商店安装/卸载通知触发的 loadPlugins、GUI 开发态 HMR
   * 重挂载 App.vue），旧实现无条件 unregister + 重建会话，把**已在运行的插件页**
   * 打回「未握手」；而 iframe 不会因此重载（src 未变，Vue 就地复用）⇒ 页面不会再发
   * 握手 ⇒ 该页此后所有 SDK 调用恒回 NOT_READY，只有重启整个 GUI 才能恢复
   * （实测事故：主题中心切「暗夜蓝」、AI 渗透作战室每 20s 轮询全部报
   * 「插件尚未完成握手」）。
   *
   * @param pluginId    插件唯一标识
   * @param permissions manifest 声明的权限白名单
   */
  registerPlugin(pluginId: string, permissions: string[]): void {
    const existing = this.sessions.get(pluginId);
    if (existing) {
      // 已注册：保留 ready / apiVersion / subscriptions，仅同步权限（插件重装后权限可能变）
      existing.permissions = permissions ?? [];
      return;
    }
    this.sessions.set(pluginId, {
      permissions: permissions ?? [],
      ready: false,
      apiVersion: 0,
      subscriptions: new Map(),
    });
  }

  /** 注销插件会话（插件 tab 关闭 / 插件停用时调用），释放 TCP 订阅 */
  unregisterPlugin(pluginId: string): void {
    const session = this.sessions.get(pluginId);
    if (!session) return;
    session.subscriptions.forEach((unsub) => {
      try { unsub(); } catch (err) { console.warn(`[PluginBridge] 清理订阅失败 ${pluginId}:`, err); }
    });
    session.subscriptions.clear();
    this.sessions.delete(pluginId);
  }

  /** 插件是否已注册 */
  isRegistered(pluginId: string): boolean {
    return this.sessions.has(pluginId);
  }

  /**
   * 处理来自插件 iframe 的消息（App.vue 的 message 监听器调用）
   * @param pluginId 插件 id
   * @param source   event.source（必须是该插件的 iframe，否则忽略）
   * @param msg      postMessage 载荷
   */
  handleMessage(pluginId: string, source: unknown, msg: unknown): void {
    if (!this.sessions.has(pluginId)) return;
    // 安全校验：只接受对应 iframe 发来的消息
    if (!this.deps.isFrameSource(pluginId, source)) return;
    if (typeof msg !== 'object' || msg === null || Array.isArray(msg)) return;

    const type = (msg as Record<string, unknown>).type;
    switch (type) {
      case 'tss:handshake':
        this.handleHandshake(pluginId, msg as any);
        break;
      case 'tss:invoke':
        this.handleInvoke(pluginId, msg as any);
        break;
      case 'tss:subscribe':
        this.handleSubscribe(pluginId, msg as any);
        break;
      case 'tss:unsubscribe':
        this.handleUnsubscribe(pluginId, msg as any);
        break;
      default:
        // 未知消息类型：忽略（畸形消息不处理，也不报错）
        break;
    }
  }

  /** 宿主向插件推送事件（右键菜单点击、数据变化等） */
  pushEvent(pluginId: string, name: string, payload: unknown): void {
    if (!this.sessions.has(pluginId)) return;
    this.deps.postToPlugin(pluginId, { type: 'tss:event', name, payload });
  }

  /** 处理握手：校验协议版本，成功后回复 ready + 主题变量 */
  private handleHandshake(pluginId: string, msg: { pluginId: string; apiVersion: unknown }): void {
    const session = this.sessions.get(pluginId)!;
    const apiVersion = Number(msg.apiVersion);
    if (apiVersion !== SDK_API_VERSION) {
      this.deps.postToPlugin(pluginId, {
        type: 'tss:error',
        code: 'API_VERSION_MISMATCH',
        message: `SDK 协议版本不兼容：宿主 v${SDK_API_VERSION}，插件 v${apiVersion}`,
      });
      return;
    }
    session.ready = true;
    session.apiVersion = apiVersion;
    this.deps.postToPlugin(pluginId, {
      type: 'tss:ready',
      pluginId,
      apiVersion: SDK_API_VERSION,
      theme: { cssVars: this.deps.getTheme() ?? {}, mode: this.deps.getThemeMode?.() ?? 'light' },
    });
  }

  /** 处理 RPC 请求：权限校验 -> 分发 handler -> 回复结果或错误 */
  private handleInvoke(pluginId: string, msg: { id: string; method: string; args: unknown[] }): void {
    const session = this.sessions.get(pluginId)!;
    const { id, method } = msg;
    const args = Array.isArray(msg.args) ? msg.args : [];

    if (!session.ready) {
      this.replyError(pluginId, id, 'NOT_READY', '插件尚未完成握手');
      return;
    }
    if (!hasPermission(session.permissions, method)) {
      this.replyError(pluginId, id, 'PERMISSION_DENIED', `插件没有权限调用 ${method}`);
      return;
    }
    const handler = this.deps.handlers?.[method];
    if (!handler) {
      this.replyError(pluginId, id, 'METHOD_NOT_FOUND', `未知的 SDK 方法 ${method}`);
      return;
    }

    // 异步安全：handler 可以是同步返回或 Promise
    Promise.resolve()
      .then(() => handler(this, args, { pluginId }))
      .then((result) => {
        this.deps.postToPlugin(pluginId, { type: 'tss:response', id, ok: true, result });
      })
      .catch((err: any) => {
        this.replyError(pluginId, id, err?.code ?? 'INTERNAL', err?.message ?? String(err));
      });
  }

  /** 处理 TCP 通道订阅：挂到宿主 tcpBus，按通道过滤转发 */
  private handleSubscribe(pluginId: string, msg: { channel: string; replay?: boolean }): void {
    const session = this.sessions.get(pluginId)!;
    const channel = msg.channel;
    if (typeof channel !== 'string' || channel.length === 0) return;
    if (session.subscriptions.has(channel)) return; // 重复订阅直接忽略

    const unsub = this.deps.tcpBus.on(
      channel,
      (commStr1, commStr2, commStr3, commStr4, source, data) => {
        // tcpBus 会把历史缓存广播给所有订阅者，这里按通道过滤后再转发
        if (commStr2 !== channel) return;
        this.deps.postToPlugin(pluginId, {
          type: 'tss:event',
          name: 'tcp:data',
          payload: { channel, args: [commStr1, commStr2, commStr3, commStr4, source, data] },
        });
      },
      msg.replay !== false
    );
    session.subscriptions.set(channel, unsub);
    this.deps.postToPlugin(pluginId, { type: 'tss:subscribed', channel });
  }

  /** 处理 TCP 通道取消订阅 */
  private handleUnsubscribe(pluginId: string, msg: { channel: string }): void {
    const session = this.sessions.get(pluginId)!;
    const unsub = session.subscriptions.get(msg.channel);
    if (!unsub) return;
    try { unsub(); } catch (err) { console.warn('[PluginBridge] 取消订阅异常:', err); }
    session.subscriptions.delete(msg.channel);
    this.deps.postToPlugin(pluginId, { type: 'tss:unsubscribed', channel: msg.channel });
  }

  /** 统一回复错误 */
  private replyError(pluginId: string, id: string, code: PluginErrorCode, message: string): void {
    this.deps.postToPlugin(pluginId, {
      type: 'tss:response',
      id,
      ok: false,
      error: { code, message },
    });
  }
}
