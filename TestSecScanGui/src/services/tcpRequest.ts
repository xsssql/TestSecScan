/**
 * TCP 请求-响应服务
 *
 * 把“发送 CommandA + 订阅返回通道 + 解析 JSON”这一通用模式封装成 Promise，
 * 供 GUI 自身组件与外部插件 SDK 共用同一套取数逻辑（保证两边数据一致）。
 *
 * 约定（与控制器一致）：
 * - 发送载荷必须是 { CommandA, Data } 包裹；
 * - 响应数据到达时 commStr2 === CommandA；
 * - 响应 data 通常是 JSON 字符串（也可能是 Uint8Array，统一解码）。
 */
import type { TcpBusLike } from '../plugin/PluginBridge.ts';

/** 依赖注入项（默认由 pluginHost 初始化时注入真实实现） */
export interface TcpRequestDeps {
  TcpSend: (commStr1: string, commStr2: string, commStr3: string, commStr4: string, msg: any) => Promise<any>;
  tcpBus: TcpBusLike;
}

let deps: TcpRequestDeps | null = null;

/** 初始化依赖（幂等） */
export function initTcpRequest(d: TcpRequestDeps): void {
  deps = d;
}

function getDeps(): TcpRequestDeps {
  if (!deps) {
    throw new Error('tcpRequest 未初始化，请先调用 initTcpRequest');
  }
  return deps;
}

/** 发送一条 TCP 指令（fire-and-forget），载荷按 {CommandA, Data} 包裹 */
export async function sendTcpCommand(command: string, data: unknown): Promise<boolean> {
  const { TcpSend } = getDeps();
  const payload = JSON.stringify({ CommandA: command, Data: data ?? {} });
  return TcpSend('MainGui', command, '', '', payload);
}

/** 解码 TCP 响应数据（字符串 / Uint8Array 统一转文本后尝试 JSON.parse） */
function decodeData(data: unknown): unknown {
  let text: string;
  if (typeof data === 'string') {
    text = data;
  } else if (data instanceof Uint8Array) {
    text = new TextDecoder('utf-8').decode(data);
  } else {
    text = JSON.stringify(data);
  }
  try {
    return JSON.parse(text);
  } catch {
    return text; // 非 JSON 内容原样返回
  }
}

/**
 * 等待某个返回通道的下一条响应
 * @param command   通道名（等于 CommandA）
 * @param timeoutMs 超时毫秒数
 * @param replay    是否回放 tcpBus 历史缓存（取最新一条）
 */
export function waitTcpResponse(command: string, timeoutMs: number = 15000, replay: boolean = false): Promise<any> {
  return new Promise((resolve, reject) => {
    const { tcpBus } = getDeps();
    let timer: ReturnType<typeof setTimeout> | null = null;
    const unsub = tcpBus.on(
      command,
      (commStr1, commStr2, commStr3, commStr4, source, data) => {
        // tcpBus 会把历史缓存广播给所有订阅者，这里按通道过滤
        if (commStr2 !== command) return;
        if (timer) clearTimeout(timer);
        unsub();
        resolve(decodeData(data));
      },
      replay
    );
    timer = setTimeout(() => {
      unsub();
      const err: any = new Error(`等待 ${command} 响应超时`);
      err.code = 'TIMEOUT';
      reject(err);
    }, timeoutMs);
  });
}

/** 发送指令并等待其返回通道的响应 */
export async function requestTcp(command: string, data: unknown, timeoutMs?: number): Promise<any> {
  await sendTcpCommand(command, data);
  return waitTcpResponse(command, timeoutMs);
}
