/**
 * 插件宿主（渲染进程）
 *
 * 职责：
 * - 初始化 PluginBridge，注入真实依赖（tcpBus / window.api / 发送函数 / 业务 handler）；
 * - 从主进程加载插件清单（window.api?.pluginList，取代旧的 getPluginsDirectories）；
 * - 维护插件 iframe 与全局 message 监听的绑定关系（按 event.source 识别插件）。
 *
 * 说明：本模块只在渲染进程（Vue）中使用；纯逻辑测试请针对 PluginBridge / permissions。
 */
import tcpBus from '@/components/js/utils/tcpBus';
import { PluginBridge, type BridgeHandler } from './PluginBridge.ts';
import { $alert } from '@/components/js/utils/alert';
import { initTcpRequest, sendTcpCommand, requestTcp, waitTcpResponse } from '@/services/tcpRequest';
import { getThemeVars, watchThemeChange, setThemeMode as setThemeModeImpl, registerThemeCapability, activateTheme as activateThemeImpl, registerPluginTheme as registerPluginThemeImpl, listThemes as listThemesImpl, getThemeMode } from './theme';
import { unregisterPluginThemes as unregisterHostThemes } from '@/theme/themeManager';
import { getTheme, setTheme as applyHostTheme, registerPluginTheme, listThemes } from '@/theme/themeManager';
import { checkFsCapability, isFsFailureResolved } from './fsCapability.ts';

/** 一个已扫描插件的展示/加载信息（结构与主进程 plugin:list 返回一致） */
export interface LoadedPlugin {
  pluginId: string;
  manifest?: any;
  valid: boolean;
  error?: string;
}

let bridge: PluginBridge | null = null;
/** 插件 id -> iframe 元素 */
const pluginFrames = new Map<string, HTMLIFrameElement>();
/** 全局 message 监听器（只注册一次） */
let messageListener: ((ev: MessageEvent) => void) | null = null;
/** 最近一次 TCP 连接状态（供 system.getTcpStatus 查询） */
let tcpStatus: { connected: boolean; reason?: string; error?: string } = { connected: false };
/** 当前已加载（扫描）的插件清单，供右键菜单贡献收集使用 */
const loadedPlugins: LoadedPlugin[] = [];
/** 停用插件 id 集合的 localStorage 键（持久化启用/停用状态） */
const DISABLED_PLUGINS_KEY = 'tss.plugin.disabled';

// ── 插件沙箱声明登记的失败可见性（2026-10-12 三修）──────────────────
//
// 背景：现场"插件商店 > 设置 > 插件目录沙箱"列表恒为空，且**整条链路一条错误信息都没有**。
// 两个叠加原因：① 登记上报抢在 TCP 建链之前（见 waitTcpReady）；② 失败被 catch 后只 console.warn。
// 这里把每次上报的结果做成可查询的报告 + 广播事件，设置页据此显式展示"哪一条失败了、为什么"。

/** 单条声明登记失败 */
export interface FsRegisterFailure {
  pluginId: string;
  path: string;
  error: string;
}

/** 一次登记上报的汇总结果 */
export interface FsRegisterReport {
  /** 本轮完成时间（毫秒） */
  at: number;
  /** 登记成功条数 */
  ok: number;
  failed: FsRegisterFailure[];
  /** true = 等 TCP 就绪超时，整轮**未执行**（既不是成功也不是被拒） */
  skipped: boolean;
}

/** 上报结果广播事件名（设置页订阅它刷新失败提示） */
export const FS_REGISTER_REPORT_EVENT = 'tss-fs-register-report';

let fsRegisterReport: FsRegisterReport = { at: 0, ok: 0, failed: [], skipped: false };
/** 最近一次上报结果（设置页挂载时先取一次，避免错过事件） */
export function getFsRegisterReport(): FsRegisterReport {
  return fsRegisterReport;
}

function publishFsRegisterReport(r: FsRegisterReport): void {
  fsRegisterReport = r;
  try {
    window.dispatchEvent(new CustomEvent(FS_REGISTER_REPORT_EVENT, { detail: r }));
  } catch { /* 宿主不支持 CustomEvent 时忽略 */ }
}

/** 最近一次 TCP 连接状态是否已就绪 */
function isTcpReady(): boolean {
  return !!tcpStatus?.connected;
}

/**
 * 等待 TCP 就绪（2026-10-12 三修）——"启动即上报"类流程必须先过这一关。
 *
 * GUI 的启动顺序是 initPluginHost → loadPlugins() → … → checkLegalGate()，
 * 而**主进程是在 checkLegalGate 通过、启动画面结束后才建 TCP**（"先同意、后联网"）。
 * 插件清单加载里触发的沙箱声明登记因此总是抢在 TCP 之前发出：每条请求都跑满 10s 超时后
 * 被 catch 吞掉 ⇒ 现场表现成"注册列表永远是空的，而且一条错误信息都没有"。
 */
function waitTcpReady(timeoutMs = 90000): Promise<boolean> {
  if (isTcpReady()) return Promise.resolve(true);
  return new Promise((resolve) => {
    let timer: ReturnType<typeof setTimeout> | null = null;
    const off = tcpBus.onStatusChange((status: any) => {
      if (!status || !status.connected) return;
      if (timer) clearTimeout(timer);
      try { off?.(); } catch { /* 忽略 */ }
      resolve(true);
    });
    timer = setTimeout(() => {
      try { off?.(); } catch { /* 忽略 */ }
      resolve(false);
    }, timeoutMs);
  });
}

/** 把单个 id 或 id 数组统一成数组 */
function toIds(v: unknown): string[] {
  if (Array.isArray(v)) return v.map((x) => String(x));
  if (typeof v === 'string' && v.length > 0) return [v];
  return [];
}

/**
 * 向所有启用插件推送数据变化通知（payload 只带触发信息，
 * 插件需要具体数据时再通过 tss.task.list() 等 SDK 方法拉取，避免重复下发大体积数据）
 */
function pushChanged(bridge: PluginBridge, name: string, extra?: Record<string, unknown>): void {
  const payload = { at: Date.now(), ...(extra ?? {}) };
  getEnabledPlugins().forEach((p) => bridge.pushEvent(p.pluginId, name, payload));
}

/**
 * 订阅宿主业务通道，把数据变化转换成插件事件：
 * GetTaskList -> task:changed；GetVulnList / AddVuln -> vuln:changed；
 * GetTaskScanResult -> scanResult:changed；overview -> overview:changed。
 */
function watchBusinessEvents(): void {
  if (!bridge) return;
  const watch = (channel: string, name: string) => {
    tcpBus.on(
        channel,
        (commStr1, commStr2) => {
          // tcpBus 会把历史缓存广播给所有订阅者，这里按通道过滤
          if (commStr2 !== channel) return;
          pushChanged(bridge!, name, { channel });
        },
        true
    );
  };
  watch('GetTaskList', 'task:changed');
  watch('GetVulnList', 'vuln:changed');
  watch('AddVuln', 'vuln:changed');
  watch('GetTaskScanResult', 'scanResult:changed');
  watch('overview', 'overview:changed');
}

/**
 * AI 系指令通用请求（2026-09-26 tss.aiagent）：
 * 发送 {CommandA, Data} 后在**指定回包通道**等待——AI 系指令的回包通道 = 请求名 + 'Result'
 * （GetAiTaskList→GetAiTaskListResult 等，与 requestTcp 假定的"同名回包"约定不同），
 * 拿到后解包控制器 ToJson 的 {CommandA, TaskIde, Data} 外壳只回业务数据。
 */
async function aiRequest(command: string, data: unknown, resultChannel: string, timeoutMs = 15000): Promise<any> {
  await sendTcpCommand(command, data);
  const reply = await waitTcpResponse(resultChannel, timeoutMs);
  return reply && typeof reply === 'object' && Object.prototype.hasOwnProperty.call(reply, 'Data')
    ? (reply as any).Data
    : reply;
}

/**
 * HostsDnsOpResult 归一化（2026-09-28）：远端（控制器/节点/AiAgent）回包是 Go 风格
 * {Success, Hosts, Dns, DnsAdapters, Error}，本机 IPC 是驼峰 {ok, hosts, dns, dnsAdapters,
 * error}。这里把两种形状统一成驼峰，插件侧只处理一种。
 */
function normalizeHostsDnsResult(raw: any): any {
  if (!raw || typeof raw !== 'object') return raw;
  const ok = typeof raw.ok === 'boolean' ? raw.ok
    : typeof raw.Success === 'boolean' ? raw.Success : raw.ok;
  const adapters = Array.isArray(raw.dnsAdapters) ? raw.dnsAdapters
    : Array.isArray(raw.DnsAdapters)
      ? (raw.DnsAdapters as any[]).map((a) => ({
          Name: String(a?.Name ?? ''),
          Index: Number(a?.Index) || 0,
          Dns: (Array.isArray(a?.Dns) ? a.Dns : []).map((s: any) => String(s)),
        }))
      : raw.dnsAdapters;
  return {
    ok,
    hosts: raw.hosts ?? raw.Hosts,
    dns: raw.dns ?? raw.Dns,
    dnsAdapters: adapters,
    error: raw.error ?? raw.Error,
  };
}

// ── 插件目录沙箱：能力访问门禁（2026-10-13）────────────────────────────
//
// Hosts/DNS 这类"宿主替插件读写系统文件"的能力，此前**完全不看注册表**（权限位一个没开
// 也能读 hosts）。现在的口径与插件自动登记一致：登记 ≠ 放行。
// 判定逻辑在 fsCapability.ts（纯函数、可单测），这里只做接线：取真实路径 → 取注册表 →
// 未登记则自动登记 → 返回拒绝原因（空串表示放行）。

/**
 * 本机（host='gui'）能力访问的门禁检查（通用版，2026-10-13）。
 *
 * 两条调用形态：
 *   · 能力键（hostsdns 这类"宿主替插件操作某固定目标"）→ 传 targetPath 为空，由宿主给出真实路径；
 *   · 显式路径（插件自己说要读写哪个文件）→ 传 targetPath = {path, goos}。
 *
 * @returns 空串 = 放行；非空 = 拒绝原因（插件侧会看到，含"去哪个界面开权限"的指引）
 */
async function fsCapabilityDeny(
  pluginId: string,
  host: string,
  action: 'get' | 'set',
  targetPath?: { path: string; goos: string },
): Promise<string> {
  const plugin = String(pluginId || '').trim();
  if (!plugin) return '插件标识缺失，已拒绝本次能力访问';
  // 路径与平台：显式给了就用；没给则由主进程给出"真实读写目标"
  // （渲染层自己拼路径会与真正读写的文件漂移 —— 门禁就形同虚设）
  let path = String(targetPath?.path ?? '');
  let goos = String(targetPath?.goos ?? '');
  if (!path) {
    try {
      const info = await window.api?.hostsDnsPath?.();
      path = String((info as any)?.path ?? '');
      goos = String((info as any)?.goos ?? '');
    } catch { /* 取不到路径：下面按空路径处理，checkFsCapability 会拒绝 */ }
  }
  return nonEmptyFsCapabilityDeny(plugin, host, action, path, goos);
}

/** 门禁判定主体（路径已解析好） */
async function nonEmptyFsCapabilityDeny(
  plugin: string, host: string, action: 'get' | 'set', targetPath: string, goos: string,
): Promise<string> {
  // 注册表：控制器连接就绪时**现拉**（撤销授权即时生效）；拉不到退回本地缓存
  let cfg: any = fsSandboxCache;
  if (isTcpReady()) {
    try {
      cfg = await refreshFsSandboxRegistry();
    } catch { cfg = fsSandboxCache; }
  }
  const req = {
    plugin, host,
    path: targetPath,
    op: (action === 'set' ? 'write' : 'read') as 'read' | 'write',
    goos,
  };
  const result = checkFsCapability(cfg, req);
  if (result.allowed) return '';
  if (result.unregistered) {
    // 自动登记（登记 ≠ 放行）：让管理员在界面看到这条申请。
    // 复用声明代报的同一条通道（host 恒为 gui，插件不能冒名），失败不影响拒绝结论。
    if (isTcpReady()) {
      try {
        await aiRequest('RegisterPluginFsEntry', {
          plugin,
          pluginName: String(getLoadedPlugins().find((p) => p.pluginId === plugin)?.manifest?.name || plugin),
          name: '',
          kind: 'file',
          path: targetPath,
          platforms: goos ? [goos] : [],
          host: 'gui',
          needs: ['read', 'write'],
          reason: '插件通过宿主能力访问本机系统文件（运行时自动登记）',
        }, 'RegisterPluginFsEntryResult', 10000);
        void refreshFsSandboxRegistry().catch(() => { /* 缓存刷新失败不影响结论 */ });
      } catch (e) {
        console.warn('[plugin] 能力访问自动登记失败（仍按未登记拒绝）:', plugin, targetPath, e);
      }
    }
    return `插件尚未登记该访问：已自动登记「${targetPath}」，请在「插件商店 > 设置 > 插件目录沙箱」开启对应权限后重试`;
  }
  return result.reason || '插件目录沙箱未放行本次访问';
}

/**
 * 插件目录沙箱注册表缓存（2026-10-12）
 * ------------------------------------------------------------
 * 插件要读/写/创建/执行「自身插件目录以外」的路径，必须先在控制器侧登记条目，
 * 再由管理员在 GUI「插件商店 > 设置 > 插件目录沙箱」逐条开启权限。
 * 这里缓存最近一次从控制器读回的整份注册表，供 tss.fs.getRegistry() 与宿主自查使用；
 * 插件初始化时连续登记多条时也只需在登记成功后刷新一次。
 */
let fsSandboxCache: { master: any; entries: any[] } = { master: {}, entries: [] };

/**
 * 从控制器读回整份沙箱注册表并刷新本地缓存（回包形状：{ success, data: { master, entries } }）。
 *
 * 控制器读取失败时回的是 { success:false, error }（而不是"空表 + success:true"）—— 这里必须
 * 判出来并 warn，否则插件自查 tss.fs.getRegistry() 会静默拿到一份空表，看起来像"控制器里没有条目"。
 */
async function refreshFsSandboxRegistry(): Promise<any> {
  const reply = await aiRequest('GetPluginFsSandbox', {}, 'GetPluginFsSandboxResult', 10000);
  if (reply && typeof reply === 'object' && (reply as any).success === false) {
    console.warn('[plugin] 读取沙箱注册表失败:', (reply as any).error || '控制器返回 success=false');
    return fsSandboxCache;
  }
  const cfg = reply && typeof reply === 'object' && (reply as any).data ? (reply as any).data : reply;
  if (cfg && typeof cfg === 'object') {
    fsSandboxCache = {
      master: (cfg as any).master || {},
      entries: Array.isArray((cfg as any).entries) ? (cfg as any).entries : [],
    };
  }
  return fsSandboxCache;
}

/**
 * SDK 方法 -> 处理器映射表
 * 数据类能力统一走 services/tcpRequest（与 GUI 自身组件同一套取数逻辑）；
 * 编码解码 / 重放 / 哈希直接包装 preload 已暴露能力。
 */
function createHandlers(): Record<string, BridgeHandler> {
  return {
    // TCP 发送：参数与 window.api?.TcpSend 完全一致
    'tcp.send': async (_bridge, args) => {
      if (args.length < 5) {
        const err: any = new Error('tcp.send 参数不足：需要 commStr1..4 + msg');
        err.code = 'INVALID_ARGS';
        throw err;
      }
      return window.api?.TcpSend(
        String(args[0]),
        String(args[1]),
        String(args[2]),
        String(args[3]),
        args[4]
      );
    },
    // ---- 挂载点（2026-09-26，代码式挂载：插件运行时调用 mounts.register 决定入口位置）----
    'mounts.register': async (_bridge, args, ctx) => {
      const mount = (args[0] as any) || {};
      const mountPoint = String(mount.mountPoint || '').trim();
      if (!mountPoint) throw Object.assign(new Error('mountPoint 不能为空'), { code: 'INVALID_ARGS' });
      return registerPluginMount({
        pluginId: ctx.pluginId,
        mountPoint,
        title: String(mount.title || ctx.pluginId),
        open: String(mount.open || ''),
      });
    },
    // 通用 TCP 请求（发送 + 等待同名回包）：插件表单读写配置的通用通道
    'tcp.request': async (_bridge, args) => {
      const command = String(args[0] || '');
      if (!command) throw Object.assign(new Error('command 不能为空'), { code: 'INVALID_ARGS' });
      return requestTcp(command, args[1], typeof args[2] === 'number' ? args[2] : undefined);
    },
    // ---- 任务 ----
    // 2026-09-26 修复：控制器对 GetTaskList 的回包通道是 TaskListData（非同名），
    // 原 requestTcp('GetTaskList') 永远等不到回包必超时；GetVulnList→VulnListData 同理。
    'task.list': async (_bridge, args) => {
      const opts = (args[0] as any) || {};
      const reply = await aiRequest('GetTaskList', {
        PageSize: opts.pageSize ?? 50,
        CurrentPage: opts.page ?? 1,
        IsDelete: !!opts.isDelete,
        SearchType: opts.searchType ?? '',
        SearchText: opts.searchText ?? '',
        SelectedStatuses: opts.selectedStatuses ?? [],
      }, 'TaskListData');
      return reply;
    },
    'task.detail': async (_bridge, args) =>
      requestTcp('GetTaskScanResult', { TaskIde: args[0], TestData: false }),
    'task.start': async (_bridge, args) =>
      sendTcpCommand('ChangeTaskStatus', { OperationType: 'start', TaskIdes: toIds(args[0]) }),
    'task.pause': async (_bridge, args) =>
      sendTcpCommand('ChangeTaskStatus', { OperationType: 'pause', TaskIdes: toIds(args[0]) }),
    'task.resume': async (_bridge, args) =>
      sendTcpCommand('ChangeTaskStatus', { OperationType: 'resume', TaskIdes: toIds(args[0]) }),
    'task.delete': async (_bridge, args) =>
      sendTcpCommand('DeleteTasks', { TaskIdes: toIds(args[0]) }),
    'task.create': async (_bridge, args) =>
      sendTcpCommand('NewWebTask', args[0] ?? {}),

    // ---- 新建 Web 任务（2026-09-26：资产收集等插件把 URL 直接送进「新建Web任务」扫描列表）----
    // 通过 window 事件通知宿主：App.vue 负责切到新建Web任务页签，NewWebTask 负责暂存并在
    // 任务保存拿到 TaskIde 后自动走 AddUrl 注入扫描URL列表（任务未保存前控制器无法 AddUrl）。
    'webtask.sendUrls': async (_bridge, args) => {
      const raw = (args[0] as any) ?? [];
      const list = (Array.isArray(raw) ? raw : [raw]).map((u) => String(u || '').trim()).filter(Boolean);
      if (!list.length) {
        const err: any = new Error('urls 不能为空');
        err.code = 'INVALID_ARGS';
        throw err;
      }
      window.dispatchEvent(new CustomEvent('tss-host:webtask-urls', { detail: { urls: list, source: 'plugin' } }));
      return { sent: list.length };
    },

    // ---- AiAgent（2026-09-26 tss.aiagent：AI 渗透代理的会话/确认/漏洞分析）----
    // 受理型指令（AiNewSession/AiStopTask/AiAgentConfirm/AiAnalyzeVuln）控制器无独立回包，
    // 产物体现在 AI 会话列表与 AiAgentProgress/AiAgentResult 推送（插件经 tss.aiagent.on* 订阅）。
    'aiagent.listSessions': async (_bridge, args) =>
      aiRequest('GetAiTaskList', { Page: (args[0] as any)?.page ?? 1, PageSize: (args[0] as any)?.pageSize ?? 50 }, 'GetAiTaskListResult'),
    'aiagent.newSession': async (_bridge, args) => {
      const o = (args[0] as any) || {};
      const ok = await sendTcpCommand('AiNewSession', {
        Mode: o.mode === 'pentest' ? 'pentest' : 'chat',
        Title: String(o.title ?? ''),
        Question: String(o.question ?? ''),
      });
      return { accepted: !!ok };
    },
    'aiagent.stop': async (_bridge, args) => {
      const ok = await sendTcpCommand('AiStopTask', { SessionId: String(args[0] ?? ''), Reason: String(args[1] ?? '') });
      return { accepted: !!ok };
    },
    'aiagent.confirm': async (_bridge, args) => {
      const o = (args[0] as any) || {};
      const ok = await sendTcpCommand('AiAgentConfirm', {
        SessionId: String(o.sessionId ?? ''),
        PendingActionId: String(o.pendingActionId ?? ''),
        Approved: !!o.approved,
      });
      return { accepted: !!ok };
    },
    'aiagent.rename': async (_bridge, args) =>
      aiRequest('RenameAiTask', { SessionId: String(args[0] ?? ''), DisplayName: String(args[1] ?? '') }, 'RenameAiTaskResult'),
    'aiagent.remove': async (_bridge, args) =>
      aiRequest('DeleteAiTask', { SessionId: String(args[0] ?? '') }, 'DeleteAiTaskResult'),
    'aiagent.history': async (_bridge, args) =>
      aiRequest('GetAiHistory', { SessionId: String(args[0] ?? ''), TaskIde: String(args[1] ?? '') }, 'GetAiHistoryResult'),
    'aiagent.analyzeVuln': async (_bridge, args) => {
      const o = (args[0] as any) || {};
      const ok = await sendTcpCommand('AiAnalyzeVuln', {
        TaskIde: String(o.taskIde ?? ''),
        VulnHash: String(o.vulnHash ?? ''),
        AgentUUID: String(o.agentUUID ?? ''),
        Question: String(o.question ?? ''),
      });
      return { accepted: !!ok };
    },
    'aiagent.batchAnalyzeVulns': async (_bridge, args) => {
      const o = (args[0] as any) || {};
      return aiRequest('AiBatchAnalyzeVuln', {
        TaskIde: String(o.taskIde ?? ''),
        VulnHashes: toIds(o.vulnHashes),
        AgentUUID: String(o.agentUUID ?? ''),
        Question: String(o.question ?? ''),
      }, 'AiBatchAnalyzeVulnResult');
    },
    'aiagent.getConfig': async () => aiRequest('GetAiAgentConfig', {}, 'GetAiAgentConfigResult'),
    'aiagent.stream': async (_bridge, args) => {
      const ok = await sendTcpCommand('aiStreamCtrl', { SessionId: String(args[0] ?? ''), Enabled: args[1] !== false });
      return { accepted: !!ok };
    },

    // ---- 漏洞 ----
    'vuln.list': async (_bridge, args) => {
      const f = (args[0] as any) || {};
      // 2026-09-26 修复回包通道：GetVulnList → VulnListData（原同名等待必超时）
      const reply = await aiRequest('GetVulnList', {
        Page: f.page ?? 1,
        PageSize: f.pageSize ?? 50,
        Search: f.search ?? '',
        ...f,
      }, 'VulnListData');
      return reply;
    },
    'vuln.detail': async (_bridge, args) =>
      // 2026-11-15 修复：控制器对 GetGoPocDetail 的回包通道是 GetGoPocDetailResult（非同名），
      // 原 requestTcp('GetGoPocDetail') 按请求名订阅永远等不到回包必超时（同 GetTaskList 坑）。
      aiRequest('GetGoPocDetail', { VulnIde: args[0] }, 'GetGoPocDetailResult'),
    'vuln.share': async (_bridge, args) =>
      sendTcpCommand('SharePocToMarket', { vulnIdes: toIds(args[0]), vip: !!(args[1] as any) }),
    'vuln.export': async (_bridge, args) =>
      sendTcpCommand('ExportVuln', { vulnIdes: toIds(args[0]), format: args[1] ?? 'json' }),

    // ---- 扫描结果 ----
    'scanResult.list': async (_bridge, args) => {
      const f = (args[0] as any) || {};
      // 2026-09-26 修复回包通道：GetTaskList → TaskListData（原同名等待必超时）
      const reply = await aiRequest('GetTaskList', {
        PageSize: f.pageSize ?? 50,
        CurrentPage: f.page ?? 1,
        IsDelete: false,
      }, 'TaskListData');
      return reply;
    },
    'scanResult.detail': async (_bridge, args) =>
      requestTcp('GetTaskScanResult', {
        TaskIde: args[0],
        TestData: !!(args[1] as any)?.testData,
      }),
    'scanResult.export': async (_bridge, args) =>
      sendTcpCommand('ExportTaskScanResult', { TaskIde: args[0], format: args[1] ?? 'json' }),
    'scanResult.compare': async (_bridge, args) =>
      sendTcpCommand('SyncMarketHashes', args[1] ?? {}),

    // ---- 全局设置（控制器推送到 GetSetConfig 通道，回放取最新） ----
    'config.getAll': async () => waitTcpResponse('GetSetConfig', 15000, true),
    'config.get': async (_bridge, args) => {
      const all = await waitTcpResponse('GetSetConfig', 15000, true);
      const cfg = (all && (all.Data ?? all)) || {};
      return args[0] ? cfg[String(args[0])] : cfg;
    },
    'config.set': async (_bridge, args) =>
      sendTcpCommand('SetSetConfig', { [String(args[0])]: args[1] }),

    // ---- 系统总览 ----
    'system.getOverview': async () => waitTcpResponse('overview', 15000, true),
    'system.getTcpStatus': async () => tcpStatus,
    // ---- 本插件自身的启用状态（2026-10-13）----
    // 插件页头部状态芯片的数据源：与「插件商店」卡片的 已启用/已停用 同一份事实
    // （DISABLED_PLUGINS_KEY 停用表），按调用方 pluginId 取，插件无法查别人的状态。
    // 此前插件页头显示的是控制器 TCP 连接状态（已连接/未连接/离线），用户点名要
    // 改成"插件的状态：启用/禁用"——连接状态语义与插件启用状态是两回事，不该混用。
    'system.getPluginState': async (_bridge, _args, ctx) => ({
      pluginId: ctx.pluginId,
      enabled: isPluginEnabled(ctx.pluginId),
    }),
    // ---- 在线节点清单（2026-09-28，插件「目标节点」下拉数据源）----
    // 控制器遍历在线连接表（GConf.Tcp）返回当前在线的扫描节点/AiAgent
    // （HostsDnsOp 的合法目标即在其中），插件不再依赖被动的 GetSetConfig 推送收集。
    'system.getOnlineNodes': async () => {
      const reply = await aiRequest('GetOnlineNodes', {}, 'GetOnlineNodesResult', 10000);
      const raw = (reply && typeof reply === 'object' && Object.prototype.hasOwnProperty.call(reply, 'Data'))
        ? (reply as any).Data
        : reply;
      const mapNode = (n: any) => ({
        uuid: String(n?.NodeUUID ?? ''),
        name: String(n?.NodeName ?? ''),
        hostname: String(n?.Hostname ?? ''),
        ip: String(n?.NodeIP ?? ''),
      });
      return {
        ok: !!(raw && (raw.Success ?? raw.ok)),
        scanNodes: Array.isArray(raw?.ScanNodes) ? raw.ScanNodes.map(mapNode).filter((n: any) => n.uuid) : [],
        aiAgents: Array.isArray(raw?.AiAgents) ? raw.AiAgents.map(mapNode).filter((n: any) => n.uuid) : [],
      };
    },

    // ---- 数据包重放（包装 preload 已暴露能力） ----
    'replay.list': async () => window.api?.replay.list(),
    'replay.read': async (_bridge, args) => window.api?.replay.read(String(args[0])),
    'replay.write': async (bridge, args) => {
      const result = await window.api?.replay.write(String(args[0]), args[1]);
      pushChanged(bridge, 'replay:changed', { action: 'write', filename: String(args[0]) });
      return result;
    },
    'replay.delete': async (bridge, args) => {
      const result = await window.api?.replay.delete(String(args[0]));
      pushChanged(bridge, 'replay:changed', { action: 'delete', filename: String(args[0]) });
      return result;
    },
    'replay.selectFile': async () => window.api?.replay.selectFile(),
    'replay.sendRaw': async (_bridge, args) => window.api?.sendRawHttpRequest(args[0]),
    'replay.sendStruct': async (_bridge, args) => window.api?.httpRequestStruct(args[0]),
    'replay.httpReplay': async (_bridge, args) => sendTcpCommand('httpReplay', args[0] ?? {}),

    // ---- 编码解码与哈希（包装 preload） ----
    'crypto.encode': async (_bridge, args) => window.api?.encode(args[0], String(args[1]), args[2]),
    'crypto.decode': async (_bridge, args) => window.api?.decode(args[0], String(args[1]), args[2]),
    'crypto.detectEncoding': async (_bridge, args) => window.api?.DetectEncoding(args[0], args[1]),
    'crypto.getEncodingTypes': async (_bridge, args) => window.api?.getEncodingType(args[0] ?? []),
    'crypto.encodeFile': async (_bridge, args) => window.api?.encodeFile(String(args[0]), String(args[1])),
    'crypto.hash': async (_bridge, args) => {
      const hasher = window.api?.electronAPI.crypto.createHash(String(args[1] ?? 'sha256'));
      hasher.update(args[0]);
      return hasher.digest('hex');
    },
    'crypto.hashFile': async (_bridge, args) =>
      window.api?.electronAPI.crypto.hashFile(String(args[0]), String(args[1] ?? 'sha256')),
    'crypto.getHashes': async () => window.api?.electronAPI.crypto.getHashes(),

    // ---- 插件自身配置（按 pluginId 持久化） ----
    'pluginConfig.getAll': async (_bridge, _args, ctx) => window.api?.pluginConfigGet(ctx.pluginId),
    'pluginConfig.get': async (_bridge, args, ctx) => {
      const all = (await window.api?.pluginConfigGet(ctx.pluginId)) ?? {};
      return args[0] ? all[String(args[0])] : all;
    },
    'pluginConfig.set': async (_bridge, args, ctx) => {
      const all = (await window.api?.pluginConfigGet(ctx.pluginId)) ?? {};
      all[String(args[0])] = args[1];
      await window.api?.pluginConfigSet(ctx.pluginId, all);
      return { ok: true };
    },

    // ---- UI 提示（复用全局 $alert，视觉与宿主一致） ----
    'ui.notify': async (_bridge, args) => {
      $alert.info('插件消息', String(args[0] ?? ''), 3000);
      return { ok: true };
    },
    'ui.alert': async (_bridge, args) => {
      $alert.warning(String(args[0] ?? '插件提示'), String(args[1] ?? ''), 0);
      return { ok: true };
    },

    // ---- 主题（2026-09-26 主题插件：白天/黑夜切换；2026-09-27 升级：插件注册自定义主题） ----
    // ★ 必须用**别名** `setThemeModeImpl`（第 15 行是 `setThemeMode as setThemeModeImpl`）。
    //   写成本名就是裸标识符 ⇒ 插件调 `theme.setMode` 必然 ReferenceError（静默坏掉）。
    //   同行的 `theme.activate` 用的就是别名，这里是漏改。护栏：tests/importIntegrity.test.ts 的 B。
    'theme.setMode': async (_bridge, args) => setThemeModeImpl(args[0]),
    // getMode 返回**真实明暗模式**（base=dark 的插件主题 → 'dark'）——
    // 历史版本返回主题名，插件判断明暗在「暗夜蓝」等插件主题下全部失效（2026-09-27 修复）；
    // 需要主题名的场景用 theme.getCurrent（主题中心高亮当前主题卡片）。
    'theme.getMode': async () => ({ mode: getThemeMode() }),
    'theme.getCurrent': async () => ({ name: getTheme() }),
    'theme.register': async (_bridge, args, ctx) => {
      const t = (args[0] as any) || {};
      // 主题归属来源插件（卸载/停用时自动移除）
      return registerPluginThemeImpl({ ...t, pluginId: ctx.pluginId });
    },
    'theme.activate': async (_bridge, args) => activateThemeImpl(args[0]),
    'theme.list': async () => listThemesImpl(),

    // ---- TCP 全量帧监控（2026-09-27，TCP 数据监控器插件核心接口）----
    // main 进程在 TcpClient 收/发两个必经点挂钩子，经 IPC 'TcpMonFrame' 推到渲染层；
    // 这里登记开启监控的插件（permissions 匹配 tcp.*），每帧以 tcp:frame 事件推送。
    // 帧 = { dir:'send'|'recv', cmd1..cmd4, source, ts, size, body, json, truncated? }。
    // ★ 2026-09-28：订阅数在 0↔1 之间变化时同步主进程总开关（setTcpMonEnabled）——
    //   没有插件订阅时主进程连帧都不构造，监控链路零开销；插件默认不订阅（用户点
    //   「开始捕获」才订阅），因此装好插件 / 重启 GUI 都处于停止捕获状态。
    'tcp.monitor': async (bridge, _args, ctx) => {
      ensureTcpMonIpc(bridge);
      tcpMonPlugins.add(ctx.pluginId);
      syncTcpMonEnabled();
      return { started: true };
    },
    'tcp.monitorStop': async (_bridge, _args, ctx) => {
      tcpMonPlugins.delete(ctx.pluginId);
      syncTcpMonEnabled();
      return { stopped: true };
    },

    // ---- Hosts/DNS 管理（2026-09-27，Hosts/DNS 管理工具插件核心接口）----
    // target: 'gui'（本机走主进程 IPC）/ 'controller'（控制器本机）/ 'scan:<uuid>' /
    // 'aiagent:<uuid>'（控制器转发对应节点，节点/AiAgent 处理后回包 HostsDnsOpResult）。
    // get → { ok, hosts, dns: string[], dnsAdapters?: {Name,Index?,Dns}[], error? }；
    // set → { ok, error? }（hosts 整文覆盖 + DNS 全局每行一个 / dnsAdapters 按网卡定向）。
    // 2026-09-28：远端回包（Go 风格 {Success,Hosts,Dns,DnsAdapters,Error}）统一归一化成
    // 本机同款驼峰形状——修复远端目标 get/set 永远判成失败的形状错位问题。
    'hostsdns.get': async (_bridge, args, ctx) => {
      const target = String(args[0] || 'controller');
      if (target === 'gui') {
        // ★ 本机目标也要过插件目录沙箱（2026-10-13）：此前的直通等于"权限位一个都不开
        // 也能读 hosts"，注册表对 GUI 本机链路完全无效（用户实测报障的直接来源）。
        const denied = await fsCapabilityDeny(ctx.pluginId, 'gui', 'get');
        if (denied) throw Object.assign(new Error(denied), { code: 'FS_CAPABILITY_DENIED' });
        return window.api?.hostsDnsGet();
      }
      // 远端目标：Plugin 由宿主强制填当前插件 id，交给目标端按**本端**注册表副本判定
      const reply = await aiRequest('HostsDnsOp', { Target: target, Action: 'get', Plugin: ctx.pluginId }, 'HostsDnsOpResult', 30000);
      const raw = (reply && typeof reply === 'object' && Object.prototype.hasOwnProperty.call(reply, 'Data'))
        ? (reply as any).Data
        : reply;
      return normalizeHostsDnsResult(raw);
    },
    'hostsdns.set': async (_bridge, args, ctx) => {
      const target = String(args[0] || 'controller');
      const data = (args[1] as any) || {};
      const hosts = String(data.hosts ?? '');
      const dns = Array.isArray(data.dns) ? data.dns.map((s: any) => String(s)).join('\n') : String(data.dns ?? '');
      // 按网卡 DNS：[{name|Name, index?, dns}] → Go 端 DnsAdapters JSON（Name/Index/Dns 大写键）
      const adapters = Array.isArray(data.dnsAdapters) ? data.dnsAdapters : [];
      const adaptersJson = adapters.length
        ? JSON.stringify(adapters.map((a: any) => ({
            Name: String(a?.Name ?? a?.name ?? ''),
            Index: Number(a?.Index ?? a?.index ?? 0) || 0,
            Dns: (Array.isArray(a?.Dns) ? a.Dns : Array.isArray(a?.dns) ? a.dns : []).map((s: any) => String(s)),
          })))
        : '';
      if (target === 'gui') {
        const denied = await fsCapabilityDeny(ctx.pluginId, 'gui', 'set');
        if (denied) throw Object.assign(new Error(denied), { code: 'FS_CAPABILITY_DENIED' });
        return window.api?.hostsDnsSet(hosts, dns, adaptersJson);
      }
      const reply = await aiRequest('HostsDnsOp', {
        Target: target, Action: 'set', Hosts: hosts, Dns: dns, DnsAdapters: adaptersJson,
        Plugin: ctx.pluginId, // 与 get 同口径：目标端按本端注册表判定
      }, 'HostsDnsOpResult', 30000);
      const raw = (reply && typeof reply === 'object' && Object.prototype.hasOwnProperty.call(reply, 'Data'))
        ? (reply as any).Data
        : reply;
      return normalizeHostsDnsResult(raw);
    },

    // ---- 插件目录沙箱（2026-10-12）：插件访问「自身插件目录以外」路径的唯一登记入口 ----
    // 语义：这里只做「登记申请」，**登记 ≠ 放行** —— 权限位由控制器按总开关初始化，
    // 必须由管理员在「插件商店 > 设置 > 插件目录沙箱」逐条开启后才会真正放行。
    // 幂等：条目 id 由 插件uuid+名称+路径 派生，插件每次启动重复登记都落在同一条记录上，
    // 且**不会覆盖管理员已调整的权限位**（合并逻辑在控制器 mergeFsSandboxEntry）；
    // 因此在插件页 onMounted（随 GUI 启动即执行）里调用是安全的：只登记、不产生持续开销。
    'fs.register': async (_bridge, args, ctx) => {
      const e = (args[0] as any) || {};
      const entryPath = String(e.path ?? '').trim();
      if (!entryPath) {
        throw Object.assign(new Error('fs.register 缺少 path'), { code: 'INVALID_ARGS' });
      }
      const reply = await aiRequest('RegisterPluginFsEntry', {
        plugin: ctx.pluginId, // 宿主强制填当前插件 id，插件不能冒名替别的插件登记
        pluginName: String(e.pluginName ?? ''),
        name: String(e.name ?? ''),
        kind: String(e.kind ?? 'dir'),
        path: entryPath,
        platforms: Array.isArray(e.platforms) ? e.platforms.map((p: any) => String(p)) : [],
        // 来源端由宿主强制为 gui：插件 JS 只跑在 GUI 里，登记的就是 GUI 本机要访问的路径。
        // 不接受插件自报来源端，否则插件可以把条目伪装成"扫描节点登记的"。
        host: 'gui',
        // 字段名必须是 needs —— 控制器读的是 needs，早前发 perms 会被**静默忽略**
        // （表现为"插件的所需权限声明丢了、界面上一个都不置灰"）。控制器两个键都收，此处用正名。
        needs: Array.isArray(e.perms) ? e.perms.map((p: any) => String(p)) : [],
        reason: String(e.reason ?? ''),
      }, 'RegisterPluginFsEntryResult', 10000);
      // 控制器回 success=false（非法平台/权限键、注册表不可读…）**不是异常**，必须自己判位；
      // 早期只 catch 异常 ⇒ 被拒的登记在插件侧看起来是"调成功了"，无从排查。
      if (reply && typeof reply === 'object' && (reply as any).success === false) {
        throw Object.assign(new Error(String((reply as any).error || '沙箱登记被控制器拒绝')), { code: 'FS_REGISTER_FAILED' });
      }
      if (reply && typeof reply === 'object' && (reply as any).success) {
        void refreshFsSandboxRegistry().catch(() => { /* 缓存刷新失败不影响登记结果 */ });
      }
      return reply;
    },
    // 读回整份沙箱注册表（插件自查：我登记了哪些路径、哪些已经被授权）
    'fs.getRegistry': async () => refreshFsSandboxRegistry(),

    // ---- 系统文件读写（2026-10-13 新增，SDK 1.7.0）----
    // 插件读写**自身插件目录以外**的文件（如本机 hosts）。
    //
    // 与 hostsdns 的区别：hostsdns 是"宿主替你操作某个固定目标"（面向具体业务），
    // 本组是**通用文件能力** —— 插件自己说要读写哪个路径，宿主只负责按沙箱放行/拒绝。
    // 这样插件不必依赖任何内置指令，能力不足时也不再需要"把功能做进宿主"。
    //
    // ★ 授权：走「插件商店 > 设置 > 插件目录沙箱」（host=gui），与其它端同一套注册表。
    // **登记 ≠ 放行**：首次访问会自动登记条目（权限位默认全关）并抛错，
    // 管理员按来源端开启后才会真正读写。
    'fs.readFile': async (_bridge, args, ctx) => {
      const resolved = await resolveFsTargetArg(args[0]);
      const denied = await nonEmptyFsCapabilityDeny(ctx.pluginId, 'gui', 'get', resolved.path, resolved.goos);
      if (denied) throw Object.assign(new Error(denied), { code: 'FS_CAPABILITY_DENIED' });
      const text = await window.api?.readFile(resolved.path);
      return { ok: true, data: String(text ?? ''), path: resolved.path };
    },
    'fs.writeFile': async (_bridge, args, ctx) => {
      const resolved = await resolveFsTargetArg(args[0]);
      const denied = await nonEmptyFsCapabilityDeny(ctx.pluginId, 'gui', 'set', resolved.path, resolved.goos);
      if (denied) throw Object.assign(new Error(denied), { code: 'FS_CAPABILITY_DENIED' });
      const content = String(args[1] ?? '');
      // ★ 系统 hosts 空内容护栏（2026-10-14）：插件误把空串写成 hosts = 清空整机域名解析，
      //   此处直接拒绝（真正想清空条目应当写"只含注释/回环行"的内容，而不是空串）。
      if (!content.trim() && await isSystemHostsPath(resolved.path)) {
        throw Object.assign(new Error('拒绝把系统 hosts 写入空内容（会清空 hosts）'), { code: 'INVALID_ARGS' });
      }
      const res = await window.api?.electronAPI?.fs?.writeFile(resolved.path, content);
      return { ok: true, path: resolved.path, result: res };
    },

    // ---- DNS 语义化能力（2026-10-13 新增，SDK 1.8.0）----
    // 为什么文件能力不够：Windows 的 DNS 在**注册表**（netsh/PowerShell 修改）、
    // macOS 走 scutil/networksetup —— 都不是文件 ⇒ `fs.readFile/writeFile` 覆盖不了。
    // 本组把"跨平台差异"留在宿主主进程，插件只表达"读/写本机 DNS"这个语义。
    //
    // ★ 授权：与文件能力**同一套**「插件目录沙箱」——条目路径固定为逻辑键 `system.dns`
    // （能力型条目），按 read/write 权限位分别放行；**登记 ≠ 放行**。
    'fs.dnsGet': async (_bridge, _args, ctx) => {
      const denied = await nonEmptyFsCapabilityDeny(ctx.pluginId, 'gui', 'get', DNS_CAP_KEY, '');
      if (denied) throw Object.assign(new Error(denied), { code: 'FS_CAPABILITY_DENIED' });
      const res = await window.api?.fsDnsGet?.();
      if (!res || res.ok === false) {
        throw Object.assign(new Error(String(res?.error || '读取 DNS 失败')), { code: 'FS_DNS_FAILED' });
      }
      return { ok: true, dnsAdapters: Array.isArray(res.dnsAdapters) ? res.dnsAdapters : [] };
    },
    'fs.dnsSet': async (_bridge, args, ctx) => {
      const denied = await nonEmptyFsCapabilityDeny(ctx.pluginId, 'gui', 'set', DNS_CAP_KEY, '');
      if (denied) throw Object.assign(new Error(denied), { code: 'FS_CAPABILITY_DENIED' });
      const adapters = Array.isArray(args[0]) ? args[0] : [];
      if (!adapters.length) throw Object.assign(new Error('fs.dnsSet 缺少 dnsAdapters'), { code: 'INVALID_ARGS' });
      const res = await window.api?.fsDnsSet?.(JSON.stringify(adapters));
      if (!res || res.ok === false) {
        throw Object.assign(new Error(String(res?.error || '设置 DNS 失败')), { code: 'FS_DNS_FAILED' });
      }
      return { ok: true };
    },
  };
}

/** DNS 能力的沙箱条目键（能力型条目：路径字段固定用这个逻辑键，管理员一眼能认出） */
const DNS_CAP_KEY = 'system.dns';

/**
 * 把插件传入的"逻辑键或绝对路径"解析成 { path, goos }（2026-10-13）。
 *
 * 为什么由主进程解析：插件写 `system.hosts` 即可，跨平台路径（Windows 的 System32\...\hosts、
 * 还要看 SystemRoot）由宿主决定 —— 插件自己拼错会让"门禁校验的路径"与"真正读写的文件"
 * 不是同一个，门禁就形同虚设。
 */
async function resolveFsTargetArg(raw: any): Promise<{ path: string; goos: string }> {
  const k = String(raw ?? '').trim();
  if (!k) throw Object.assign(new Error('缺少 path'), { code: 'INVALID_ARGS' });
  const info = await window.api?.fsResolveKey?.(k);
  if (!info || info.ok === false || !info.path) {
    throw Object.assign(
      new Error(`无法解析路径：${k}（可传绝对路径或逻辑键 system.hosts / system.resolv / system.tmp / user.home）`),
      { code: 'INVALID_ARGS' });
  }
  return { path: String(info.path), goos: String(info.goos ?? '') };
}

/** 本机平台信息（缓存一次；供 fs 桥判定平台适用性） */
let cachedPlatform: { path: string; goos: string } | null = null;
async function platformInfo(): Promise<{ path: string; goos: string } | null> {
  if (cachedPlatform) return cachedPlatform;
  try {
    const info = await window.api?.hostsDnsPath?.();
    if (info) cachedPlatform = { path: String((info as any).path ?? ''), goos: String((info as any).goos ?? '') };
  } catch { /* 取不到也不阻断：上层会按空 goos 处理（平台表为空的条目仍适用） */ }
  return cachedPlatform;
}

/**
 * 目标路径是否就是本机系统 hosts（2026-10-14）。
 *
 * 给"插件把系统 hosts 写空"加最后一道护栏：hosts 变空会让整机域名解析异常，
 * 任何形态的空内容都不允许落盘（真正想清空条目应当编辑 hosts 内容本身）。
 * 平台差异（Windows 大小写不敏感）按 goos 判定，不依赖渲染层的 process。
 */
async function isSystemHostsPath(p: string): Promise<boolean> {
  const info = await platformInfo();
  const hp = String(info?.path || '');
  if (!hp) return false;
  if (String(info?.goos || '').toLowerCase() === 'windows') return p.toLowerCase() === hp.toLowerCase();
  return p === hp;
}

/** 开启了 tcp.monitor 的插件 id 集合（插件卸载/停用时移除） */
const tcpMonPlugins = new Set<string>();
/** 'TcpMonFrame' IPC 只绑定一次（多插件共享同一帧流） */
let tcpMonIpcBound = false;
/** 已通知主进程的帧监控开关状态（只在 0↔1 变化时发 IPC，避免无谓往返） */
let tcpMonEnabledSent = false;

/**
 * 把「是否存在订阅者」同步给主进程（2026-09-28）。
 * 主进程据此决定是否在收/发必经点构造并广播帧——没有订阅者时为零开销。
 */
function syncTcpMonEnabled(): void {
  const want = tcpMonPlugins.size > 0;
  if (want === tcpMonEnabledSent) return;
  tcpMonEnabledSent = want;
  try { window.api?.setTcpMonEnabled?.(want); } catch { /* 宿主不支持时忽略 */ }
}

function ensureTcpMonIpc(bridge: PluginBridge): void {
  if (tcpMonIpcBound) return;
  tcpMonIpcBound = true;
  window.api?.onTcpMonFrame?.((frame: any) => {
    tcpMonPlugins.forEach((pluginId) => {
      try { bridge.pushEvent(pluginId, 'tcp:frame', frame); } catch { /* 单插件异常不影响其它 */ }
    });
  });
}

/** 插件卸载/停用：移除监控登记（loadPlugins 对比循环与 unregisterPlugin 处调用） */
function stopTcpMonitorIfBound(pluginId: string): void {
  tcpMonPlugins.delete(pluginId);
  syncTcpMonEnabled();
}

// 插件主题能力落地到宿主 themeManager（handler 里调用桥接函数）
registerThemeCapability({
  setMode: (mode) => applyHostTheme(mode),
  activate: (name) => applyHostTheme(name),
  register: (t) => registerPluginTheme(t),
  list: () => listThemes(),
});


/** 初始化插件桥（幂等，只创建一次） */
export function initPluginHost(): PluginBridge {
  if (bridge) return bridge;
  // 初始化 TCP 请求-响应服务（GUI 自身组件与插件共用同一套取数逻辑）
  initTcpRequest({ TcpSend: window.api?.TcpSend, tcpBus });
  // 跟踪 TCP 连接状态，供 system.getTcpStatus 查询
  tcpBus.onStatusChange((status) => {
    tcpStatus = status;
    // ★ 2026-10-13：把状态变化**推给插件**（tss.system.onTcpStatusChange）。
    // 此前只更新了宿主内部变量、从不 pushEvent('tcp:status')，订阅通道是**死的**：
    // 插件在 onMounted 查一次拿到当时的值后就再也不更新 —— 表现为"功能明明可用却一直显示未连接"
    // （插件页打开早于 TCP 建链时查到的就是 false，此后永远停在 false）。
    pushChanged(bridge!, 'tcp:status', status ?? {});
    // 控制器连接就绪（含断线重连）后补一次沙箱声明登记（2026-10-12 三修）：
    // GUI 启动早于 TCP 建链（见 waitTcpReady 注释），首次登记必然落空；
    // 登记幂等且不覆盖管理员已调过的权限位，重连后重来一次是安全的。
    if (status && status.connected && loadedPlugins.length > 0) void scheduleFsDeclarations();
  });
  // 启动即查询一次当前状态（2026-09-27 修复）：TcpStatusChange 只在变化时推送，插件页打开时
  // 连接早已建立、没有新事件——不查一次的话 system.getTcpStatus 永远返回初始 false（插件显示"未连接"）
  try {
    window.api?.getTcpStatus?.().then((s: any) => {
      if (s && typeof s.connected === 'boolean') tcpStatus = s;
      // ★ 2026-10-13：查询到状态后也补推一次（同上：插件订阅通道此前是死的；
      // 且此时插件可能已完成握手，需要一条初始事件把芯片从"未连接"纠正为真实值）
      pushChanged(bridge!, 'tcp:status', s ?? {});
      if (isTcpReady() && loadedPlugins.length > 0) void scheduleFsDeclarations();
    }).catch(() => { /* 主进程版本较旧时忽略 */ });
  } catch { /* 忽略 */ }
  // 监听宿主主题变化，主题切换时向所有启用插件推送 theme:changed
  watchThemeChange(() => {
    if (!bridge) return;
    const theme = { cssVars: getThemeVars(), mode: getThemeMode() };
    getEnabledPlugins().forEach((p) => bridge!.pushEvent(p.pluginId, 'theme:changed', theme));
  });
  bridge = new PluginBridge({
    tcpBus,
    getTheme: () => getThemeVars(),
    getThemeMode: () => getThemeMode(),
    postToPlugin: (pluginId, msg) => {
      const frame = pluginFrames.get(pluginId);
      if (frame && frame.contentWindow) {
        frame.contentWindow.postMessage(msg, '*');
      }
    },
    isFrameSource: (pluginId, source) => {
      const frame = pluginFrames.get(pluginId);
      return !!frame && frame.contentWindow === source;
    },
    handlers: createHandlers(),
  });
  // 订阅业务通道，向插件推送数据变化事件
  watchBusinessEvents();
  // 订阅控制器推送的沙箱注册表（2026-10-13）：管理员在「插件商店 > 设置」改授权后
  // 控制器保存即下发（fsSandboxBroadcast），这里收到就重拉一次缓存 —— 撤销授权要即时生效，
  // 不能等下次某个插件发起能力访问才更新（那时旧授权已经放行过一次了）。
  // replayHistory=true：GUI 挂载晚于推送时，回放能补上那次（重拉幂等，多跑一次无害）。
  tcpBus.on('PluginFsSandbox', (commStr1: string, commStr2: string) => {
    if (commStr2 !== 'PluginFsSandbox') return;
    void refreshFsSandboxRegistry().catch(() => { /* 重拉失败：缓存保持上一次的值 */ });
  }, true);
  return bridge;
}

/** 获取插件桥（未初始化时为 null） */
export function getPluginBridge(): PluginBridge | null {
  return bridge;
}

/**
 * 从主进程加载插件清单，并给有效插件注册桥接会话
 * @returns 完整扫描结果（含无效插件，供插件管理面板展示错误）
 */
export async function loadPlugins(): Promise<LoadedPlugin[]> {
  const list: LoadedPlugin[] = await window.api?.pluginList();
  const valid = (list || []).filter((p) => p && p.valid && p.manifest);
  valid.forEach((p) => {
    bridge?.registerPlugin(p.pluginId, p.manifest.permissions || []);
  });
  // 清理已消失插件（卸载 / 删除本地插件 / 从磁盘移除）的残留状态（2026-09-27）：
  // 桥会话（否则重装后 registerPlugin 会认为"已注册"而沿用旧 manifest 的权限表）、
  // iframe 绑定与运行时挂载入口（左侧「动态插件」分区不再残留点不开的入口）。
  const alive = new Set(valid.map((p) => p.pluginId));
  loadedPlugins.forEach((p) => {
    if (alive.has(p.pluginId)) return;
    try { bridge?.unregisterPlugin(p.pluginId); } catch { /* 忽略 */ }
    pluginFrames.delete(p.pluginId);
    unregisterPluginMounts(p.pluginId);
    stopTcpMonitorIfBound(p.pluginId);
  });
  // 记录清单（供菜单贡献 / 插件管理面板使用）
  loadedPlugins.splice(0, loadedPlugins.length, ...(list || []));
  // 插件声明的外部路径 → 控制器沙箱登记（2026-10-12）：不阻塞启动，单条失败也不影响插件加载。
  // 内部会先等 TCP 就绪（启动阶段 TCP 还没建，见 waitTcpReady），并发触发按去重处理。
  scheduleFsDeclarations();
  return list || [];
}

/**
 * 从 manifest 的 fsAccess 项里取「该行为需要的权限」声明。
 *
 * 只做"保留字符串项 + 小写"，**合法性交给控制器判定**（非法权限键会让控制器拒绝登记并回错误消息）；
 * 宿主侧不静默过滤 —— 静默过滤会把"插件写错了"变成"看起来没写"。
 */
function fsDeclPerms(d: any): string[] {
  if (!Array.isArray(d?.perms)) return [];
  return d.perms
    .filter((p: any) => typeof p === 'string')
    .map((p: string) => p.trim().toLowerCase())
    .filter((p: string) => p.length > 0);
}

/**
 * 把各插件 manifest 里的 fsAccess 声明代其登记到控制器沙箱注册表（2026-10-12）。
 *
 * 为什么由宿主代报，而不是只靠插件自己调 tss.fs.register：
 *   1. 声明式 —— 插件包作者在 plugin.json 里写清楚要访问哪些外部路径，随包可见、可审核，
 *      与扫描节点 wasm 插件的 fsaccess.json 完全同构；
 *   2. 时机确定 —— 宿主在清单加载完成后统一提交，不依赖插件页 JS 是否按预期执行
 *      （插件页 iframe 用 v-show 常驻、onMounted 随 GUI 启动即跑，但插件自己漏写就永远不登记）。
 * 两种方式并存：插件运行时仍可调用 tss.fs.register 补充登记。
 * 登记 ≠ 放行：权限位由控制器按总开关初始化，必须管理员逐条开启后才生效。
 */
/** 进行中的登记上报（去重：并发触发时只跑一轮，含"等 TCP 就绪"的整个过程） */
let fsDeclInFlight: Promise<void> | null = null;

/**
 * 触发一次声明登记（带去重）。多处会调它：清单加载完成、控制器连接就绪/重连。
 * 等待 TCP 的这段时间也算在"进行中"，避免重复排队。
 */
function scheduleFsDeclarations(): void {
  if (fsDeclInFlight) return;
  fsDeclInFlight = reportPluginFsAccessDeclarations().finally(() => { fsDeclInFlight = null; });
}

/** 一条声明登记的输入（抽出来，便于失败重试时复用同一份参数） */
interface FsDeclTarget {
  pluginId: string;
  pluginName: string;
  name: string;
  kind: string;
  path: string;
  platforms: string[];
  needs: string[];
  reason: string;
}

/** 收集本轮要登记的声明（启用插件 × manifest.fsAccess） */
function collectFsDeclTargets(): FsDeclTarget[] {
  const out: FsDeclTarget[] = [];
  for (const p of getEnabledPlugins()) {
    const decls = (p.manifest as any)?.fsAccess;
    if (!Array.isArray(decls) || decls.length === 0) continue;
    for (const d of decls) {
      const path = String((d as any)?.path ?? '').trim();
      if (!path) continue;
      out.push({
        pluginId: p.pluginId,
        pluginName: p.manifest?.name || p.pluginId,
        name: String((d as any)?.name ?? ''),
        kind: String((d as any)?.kind ?? 'dir'),
        path,
        platforms: Array.isArray((d as any)?.platforms) ? (d as any).platforms.map((x: any) => String(x)) : [],
        needs: fsDeclPerms(d),
        reason: String((d as any)?.reason ?? ''),
      });
    }
  }
  return out;
}

/** 登记一条声明；返回空串 = 成功，非空 = 失败原因 */
async function registerFsDecl(t: FsDeclTarget): Promise<string> {
  try {
    const reply = await aiRequest('RegisterPluginFsEntry', {
      plugin: t.pluginId,
      pluginName: t.pluginName,
      name: t.name,
      kind: t.kind,
      path: t.path,
      platforms: t.platforms,
      // 宿主代报的条目来源端恒为 gui（清单里的 fsAccess 描述的是"本机 GUI"上要访问的路径）
      host: 'gui',
      // 字段名与控制器对齐：控制器读 needs（早前发 perms 被静默忽略）
      needs: t.needs,
      reason: t.reason,
    }, 'RegisterPluginFsEntryResult', 10000);
    // 控制器"回包说失败"不是异常：必须自己判成功位，否则被拒的登记会被记成成功。
    if (reply && typeof reply === 'object' && (reply as any).success === false) {
      return String((reply as any).error || '控制器拒绝登记');
    }
    return '';
  } catch (e) {
    return String((e as any)?.message || e);
  }
}

/**
 * 把"其实已经进表"的失败项从报告里剔除（2026-10-13）。
 *
 * 为什么需要（用户明确要求："同一节点同一权限，重新登记成功这个失败信息应该隐藏，
 * 否则用户会认为一直存在失败"）：首次登记可能因"连接刚建立、注册/路由尚未就绪"而超时，
 * 但**重试、或下一次重启 GUI 时**同一条目已经成功入库。此时界面若还挂着"1 条登记失败"，
 * 用户会以为故障一直存在 —— 而实际上条目已经在注册表里、权限也照常可调。
 *
 * 判定口径 = 注册表里存在「同插件 + 同来源端(gui) + 路径归一后相等」的条目 ⇒ 该条已进表，
 * 不再算失败。路径比较**必须归一**（`C:\a\b` 与 `C:/a/b` 是同一路径，与控制器同口径）。
 */
async function reconcileFsFailures(failed: FsRegisterFailure[]): Promise<FsRegisterFailure[]> {
  if (failed.length === 0) return failed;
  const cfg = await refreshFsSandboxRegistry().catch(() => fsSandboxCache);
  return failed.filter((f) => !isFsFailureResolved(cfg, f.pluginId, 'gui', f.path));
}

async function reportPluginFsAccessDeclarations(): Promise<void> {
  // ★ 必须先等 TCP 就绪：本函数在 loadPlugins() 里被触发，而 TCP 要等 checkLegalGate
  // 通过、启动画面结束才由主进程建立 —— 直接发必然全部超时并被吞掉（见 waitTcpReady 注释）。
  const ready = await waitTcpReady();
  if (!ready) {
    publishFsRegisterReport({ at: Date.now(), ok: 0, failed: [], skipped: true });
    console.warn('[plugin] 沙箱声明登记跳过：等待控制器连接超时（TCP 未就绪）。连接建立后会自动重试。');
    return;
  }
  const targets = collectFsDeclTargets();
  let ok = 0;
  let pending: Array<{ t: FsDeclTarget; error: string }> = [];
  for (const t of targets) {
    const err = await registerFsDecl(t);
    if (err) pending.push({ t, error: err });
    else ok++;
  }
  // ★ 自动重试（2026-10-13）：首次登记失败最常见的成因是"连接刚建立、注册/路由尚未就绪"
  // （现场形态：启动后**第一条**必失败、第二条必成功）—— 这类失败重试即成功，
  // 不该让用户看到一条永久挂着的失败。最多两轮，退避 1.5s / 3s。
  const backoff = [1500, 3000];
  for (let i = 0; i < backoff.length && pending.length > 0; i++) {
    await new Promise((r) => setTimeout(r, backoff[i]));
    if (!isTcpReady()) break;
    const still: Array<{ t: FsDeclTarget; error: string }> = [];
    for (const item of pending) {
      const err = await registerFsDecl(item.t);
      if (err) still.push({ t: item.t, error: err });
      else ok++;
    }
    pending = still;
  }
  let failed: FsRegisterFailure[] = pending.map((x) => ({ pluginId: x.t.pluginId, path: x.t.path, error: x.error }));
  // 兜底对账：重试成功的场景之外（例如本次根本没跑满、但条目本就在表里）也要把已进表的剔掉
  failed = await reconcileFsFailures(failed);
  if (failed.length > 0) {
    for (const f of failed) {
      // 单条失败不影响其它插件，但**不能一声不吭**：控制器会拒绝非法声明
      // （如 platforms 写了未知平台、perms 写了非法权限键），静默吞掉会表现成
      // "插件明明声明了却没登记进来"，且无从排查。失败会汇总到设置页 + F12。
      console.warn('[plugin] 沙箱登记失败（该条已跳过）:', f.pluginId, f.path, f.error);
    }
  }
  publishFsRegisterReport({ at: Date.now(), ok, failed, skipped: false });
  if (ok > 0) {
    await refreshFsSandboxRegistry().catch(() => { /* 缓存刷新失败不影响登记结果 */ });
  }
}

/** 获取已加载的插件清单（含无效插件，供管理面板展示错误） */
export function getLoadedPlugins(): LoadedPlugin[] {
  return loadedPlugins;
}

/** 获取“有效且已启用”的插件（App 插件 tab 与菜单贡献共用） */
// ── 插件挂载点注册表（2026-09-26，代码式挂载）──────────────────
// 插件页面通过 tss.mounts.register(...) 声明自己的入口位置（如动态插件分区），
// 宿主界面（App.vue / TreeComponent）消费该注册表动态渲染入口。
export interface PluginMount {
  pluginId: string
  mountPoint: string
  title: string
  open: string
}
const pluginMountRegistry = new Map<string, PluginMount>()
const mountListeners = new Set<(list: PluginMount[]) => void>()

function notifyMountListeners(): void {
  const list = Array.from(pluginMountRegistry.values())
  mountListeners.forEach((cb) => { try { cb(list) } catch { /* 忽略 */ } })
}

function registerPluginMount(m: PluginMount): void {
  // 代码注册（tss.mounts.register，插件页运行时）覆盖同 pluginId+mountPoint 的静态声明项。
  //
  // 键里**不能带 title**（2026-09-27 修）：插件页在收到 tss:lang-change 后会带着新语言的
  // 名称重新 register，若键含 title 就会与旧语言那一条并存 → 左侧「动态插件」出现两个
  // 同名入口（一个英文名一个中文名，点起来指向同一个插件页），用户看到的就是"多出来一个
  // 插件、原来那个点了没反应"。入口的身份是 (pluginId, mountPoint)，标题只是它的显示属性。
  pluginMountRegistry.delete('static|' + m.pluginId + '|' + m.mountPoint)
  pluginMountRegistry.set(m.pluginId + '|' + m.mountPoint, m)
  notifyMountListeners()
}

/**
 * 移除某插件的全部挂载入口（静态 + 代码注册）——插件卸载/被删除时调用（2026-09-27），
 * 否则左侧「动态插件」分区会残留一个点开报"未安装"的死入口。
 */
export function unregisterPluginMounts(pluginId: string): void {
  if (!pluginId) return
  let changed = false
  Array.from(pluginMountRegistry.keys()).forEach((k) => {
    if (k.startsWith('static|' + pluginId + '|') || k.startsWith(pluginId + '|')) {
      pluginMountRegistry.delete(k)
      changed = true
    }
  })
  if (changed) notifyMountListeners()
}

/**
 * 静态挂载声明批量注册（2026-09-26 恢复 3.323 静态路）：宿主从控制器本地插件列表
 * （GetPluginLocalList 的 items，info.yaml mountPoints）构建入口，**未安装也显示**。
 * open='plugin:<uuid>' 打开插件自身页签（未安装时宿主提示引导安装）。
 * 同 pluginId+mountPoint 的代码注册优先（插件页运行时 register 会覆盖静态项）。
 */
export function registerStaticMounts(items: Array<{ pluginId: string; mountPoint: string; title: string }>): void {
  // 重载列表：先清掉全部旧静态项，避免插件已删除/改名后残留
  Array.from(pluginMountRegistry.keys()).forEach((k) => {
    if (k.startsWith('static|')) pluginMountRegistry.delete(k)
  })
  items.forEach((m) => {
    if (!m.pluginId || m.mountPoint !== 'dynamic_plugins' || !m.title) return
    // 代码注册优先：插件页已运行并注册过同 pluginId+mountPoint 的动态项时，跳过静态项（防重复入口）
    const hasDynamic = pluginMountRegistry.has(m.pluginId + '|' + m.mountPoint)
    if (hasDynamic) return
    pluginMountRegistry.set('static|' + m.pluginId + '|' + m.mountPoint, {
      pluginId: m.pluginId, mountPoint: m.mountPoint, title: m.title, open: 'plugin:' + m.pluginId,
    })
  })
  notifyMountListeners()
}

/** 读取当前全部插件挂载项 */
export function getPluginMounts(): PluginMount[] {
  return Array.from(pluginMountRegistry.values())
}

/** 订阅挂载项变化（宿主界面用） */
export function onPluginMounts(cb: (list: PluginMount[]) => void): () => void {
  mountListeners.add(cb)
  cb(getPluginMounts())
  return () => { mountListeners.delete(cb) }
}

export function unregisterPluginThemes(pluginId: string): void {
  unregisterHostThemes(pluginId);
}

export function getEnabledPlugins(): LoadedPlugin[] {
  return loadedPlugins.filter((p) => p.valid && p.manifest && isPluginEnabled(p.pluginId));
}

/** 插件是否启用（默认启用；停用状态持久化在 localStorage） */
export function isPluginEnabled(pluginId: string): boolean {
  try {
    const raw = localStorage.getItem(DISABLED_PLUGINS_KEY);
    const disabled: string[] = raw ? JSON.parse(raw) : [];
    return !disabled.includes(pluginId);
  } catch {
    return true;
  }
}

/** 设置插件启用/停用状态（插件管理面板调用） */
export function setPluginEnabled(pluginId: string, enabled: boolean): void {
  try {
    const raw = localStorage.getItem(DISABLED_PLUGINS_KEY);
    const disabled: string[] = raw ? JSON.parse(raw) : [];
    const idx = disabled.indexOf(pluginId);
    if (!enabled && idx === -1) disabled.push(pluginId);
    if (enabled && idx !== -1) disabled.splice(idx, 1);
    localStorage.setItem(DISABLED_PLUGINS_KEY, JSON.stringify(disabled));
  } catch (err) {
    console.warn('[pluginHost] 保存插件启用状态失败:', err);
  }
  // ★ 2026-10-13：状态变化**推给插件**（tss.system.onPluginStateChange）。
  // 与 tcp:status 同理（见 3.601）：只改宿主内部状态、不推送，订阅通道就是死的。
  // 现状是停用的插件页签会被立刻卸载（因此这条推送多数时候没有接收方），但通道必须是真的——
  // 一旦将来改成"停用后保留页面只置灰"，插件可以立刻收到并显示「已停用」。
  try {
    bridge?.pushEvent(pluginId, 'plugin:state', { pluginId, enabled });
  } catch (err) {
    console.warn('[pluginHost] 推送插件启用状态失败:', err);
  }
}

/** 绑定插件 iframe（模板 ref 回调），卸载时传 null 自动解绑 */
/**
 * 把当前界面语言广播给所有已挂载的插件 iframe（2026-09-25）。
 *
 * 插件多语言约定（插件包自足，不依赖宿主语言包——四端各自内嵌、不存在跨节点下发）：
 *   ① 初始语言：宿主加载插件页面时在 entry 后追加 `?lang=<code>`；
 *   ② 运行期切换：宿主向每个插件 iframe postMessage `{ type: 'tss:lang-change', lang }`；
 *   ③ 插件页面自备字典（包内 `i18n/<lang>.json` 或页面内联），监听 message 事件实时切换；
 *   ④ 插件名/描述等元数据的双语由 info.yaml 的 `languages` 节点承担（商店上架必填）。
 */
export function notifyPluginsLanguage(lang: string): void {
  pluginFrames.forEach((frame) => {
    try {
      frame.contentWindow?.postMessage({ type: 'tss:lang-change', lang }, '*')
    } catch {
      /* 跨源/未就绪的 iframe 静默跳过 */
    }
  })
}

export function attachPluginFrame(pluginId: string, iframe: HTMLIFrameElement | null): void {
  if (iframe) {
    // 同一个 iframe 元素可能因 Vue 列表重排被复用给不同插件：先清掉其它 id 指向它的旧映射，
    // 保证 event.source → pluginId 唯一。否则握手会被算到另一个插件头上（真实故障：
    // sqlmap 页的 message 被归到已不存在的 plugin-hostsdns-0001，握手永不完成 → 一直“刷新中”）。
    pluginFrames.forEach((frame, id) => {
      if (frame === iframe && id !== pluginId) pluginFrames.delete(id);
    });
    pluginFrames.set(pluginId, iframe);
  }
  // iframe 为 null 时**不删除**映射：Vue 列表重排会先给新元素 set、再给旧元素传 null，
  // 按 null 删除会把刚建立的新映射删掉，结果该插件页后续所有 SDK 调用永久等待握手。
  // 真正消失的插件由 loadPlugins() 的 alive 差集统一清理。
}

/** 注册全局 message 监听：按 event.source 找到对应插件后交给桥处理 */
export function attachMessageListener(): void {
  if (messageListener || !bridge) return;
  messageListener = (ev: MessageEvent) => {
    if (!bridge) return;
    // handshake 自带 pluginId：若多个映射意外指向同一个 contentWindow，以消息声明为准；
    // 没有声明（invoke/subscribe 等）时退回按 event.source 匹配。
    const claimed =
      ev.data && typeof ev.data === 'object' && typeof (ev.data as any).pluginId === 'string'
        ? String((ev.data as any).pluginId)
        : '';
    let pluginId: string | null = null;
    pluginFrames.forEach((frame, id) => {
      if (frame.contentWindow !== ev.source) return;
      if (claimed && id === claimed) {
        pluginId = id;
        return;
      }
      if (!pluginId) pluginId = id;
    });
    if (!pluginId) return;
    bridge.handleMessage(pluginId, ev.source, ev.data);
  };
  window.addEventListener('message', messageListener);
}

/** 移除全局 message 监听 */
export function detachMessageListener(): void {
  if (messageListener) {
    window.removeEventListener('message', messageListener);
    messageListener = null;
  }
}

/** 释放插件宿主（App 卸载时调用） */
export function disposePluginHost(): void {
  detachMessageListener();
  pluginFrames.clear();
  bridge = null;
}
