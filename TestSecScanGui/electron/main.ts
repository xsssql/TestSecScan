/**
 * /electron/main.ts  —— 入口文件
 *
 * 职责：
 *   1. 初始化配置、UUID
 *   2. 创建窗口
 *   3. 注册 IPC 处理器
 *   4. 管理消息队列（在 appReady 之前缓冲发往渲染进程的消息）
 *   5. 在业务就绪后建立 TCP 连接
 */
'use strict';
console.log("🔥 MAIN TS RUNNING:", __filename);
// ⚠️ Electron 主进程必须用 require 方式导入 electron
import {  app, BrowserWindow , ipcMain, session, protocol, nativeTheme } from 'electron';
/*const { app, BrowserWindow, ipcMain, session } = require('electron');*/
import path from 'path'
// crypto 统一用 nodeCrypto 别名，与下方 initUUID 中的调用保持一致
import * as nodeCrypto from 'crypto'
import fs from 'fs'

const { updateConfig, setRootPath, setLanguageConfig, t, getYaml, getYamlRaw, setYaml, loadLanguage } = require('./eleMain/configManager');
const { registerEndPath } = require('./eleMain/pathRegistry');
const { initGuiLog, attachWindowLogging, guiLogInfo, guiLogError } = require('./eleMain/guiLog');
const scanOther = require('./eleMain/Other');
const { TcpClient  } = require('./eleMain/TcpClient');
const { createMainWindow, getMainWindow, buildMenu,RegWindowManagerTcp, registerMenuIpc, enterBootLayout, exitBootLayout, setBootHeight } = require('./eleMain/windowManager');
// 系统托盘 / 开源许可清单窗口（2026-09-17）：退出前需要清理，避免托盘图标与独立窗口残留
const { destroyTray } = require('./eleMain/trayManager');
const { closeLicenseWindow } = require('./eleMain/licenseWindow');
// 语言服务（2026-09-17）：i18n:load / i18n:list / i18n:current
const { registerI18nIpc, listLanguages } = require('./eleMain/i18nMain');
// 首次启动的系统语言识别（2026-09-22，见 CLAUDE.md 3.266）
const { detectSystemLocaleTags, pickFirstLaunchLanguage } = require('./eleMain/systemLocale');
const { registerIpcHandlers } = require('./eleMain/ipcHandlers');
const fileManage = require('./eleMain/fileManage');
const { initColorPicker, disposeColorPicker } = require('./eleMain/colorPicker');
const { initCertGen } = require('./eleMain/certGen');
const { initMdHosts } = require('./eleMain/mdHosts');
const { initHostsDns } = require('./eleMain/hostsDnsIpc');
// 扫描结果报告 PDF：渲染进程把控制器产出的 HTML 交给主进程用 Chromium 打印成 PDF
const { initReportExport } = require('./eleMain/reportExport');
// 自绘标题栏（2026-09-24）：window:minimize / toggle-maximize / close / state
const { registerWindowControls } = require('./eleMain/windowControls');
const { readFile, writeFile, yamlPocRead, yamlPocSave } = require('./eleMain/YamlPoc')
const { EncodingService } = require("./eleMain/encodingService");
import AlertService from './eleMain/alertService'
import { registerPluginProtocol } from './eleMain/plugin/pluginProtocol'
import { registerPluginIpc } from './eleMain/plugin/ipcPlugin'
import { resolveCertDir, certDirRel } from './eleMain/certDir'
import { handleNodeLogCommand } from './eleMain/nodeLog'
// 自动升级（2026-09-24）：IPC 注册 + 启动阶段待应用包处理 + 定时检查
// 注意：这三个函数来自 ESM 模块（用 export 导出），必须走 import 而不是 require
import { registerUpdateIpc, runStartupPendingUpdate, scheduleUpdateChecks, emitUpdateEvent } from './eleMain/update/ipcUpdate'
import { initControllerTransport, handleUpgradeFrame, sendUpgradeGuiSelfPushDone } from './eleMain/update/controllerTransport'
import { resumeGuiUpgradeBatchAfterRestart } from './eleMain/update/updater'
// 安装版「先安装 → 装完核对 → 按需分发」（2026-11-13）：新版本 GUI 启动时按包内 manifest
// 核对三端 hash，不一致再分发给控制器/全部扫描节点/全部 AiAgent
import { initPostInstall, runInstallerPostInstall, readPostInstall } from './eleMain/update/postInstall'
// 三端捆绑：释放/修复 + 守护拉起（2026-10-03，md/打包与分发需求设计.md B2/B3）
import { initComponents, alignLocalControllerNow } from './eleMain/components/index'
// 运行模式 / 控制器连接地址的本端镜像（2026-11-02）：分布式模式重启后要在连上控制器之前
// 就知道连哪台控制器，见 eleMain/components/runMode.ts
import { readLocalRuntimeConfig, resolveControllerTarget } from './eleMain/components/runMode'
import { resolveDeployRoot } from './eleMain/components/localController'
// GUI 手动注册到控制器（2026-11-02，设置页「注册到控制器」）
import { registerGuiToController } from './eleMain/components/registerController'
import { buildAppVersions } from './eleMain/components/appVersions'
import { bundleDir } from './eleMain/components/index'
// 主进程→渲染层的统一安全发送通道（2026-10-14）：发送前判定渲染帧是否还在，
// 杜绝"渲染进程崩一次 ⇒ 之后每次广播都报 Error sending from webFrameMain"的日志风暴
import { sendToAllWindows, sendToWindow, canSendTo, attachRendererRecovery } from './eleMain/windowSend'
// 启动参数（2026-10-08）：--debug / --no-components → 调试模式，不拉起三端
import { parseBootFlags, DEBUG_MODE_HINT, DEV_MODE_HINT } from './eleMain/bootArgs'
// Unix 运行期自愈（2026-10-09）：可执行位 / Linux 沙箱预检 / 桌面项
import { applyUnixRuntimeFixes } from './eleMain/execPermissions'
import { resolveReleaseRoot } from './eleMain/components/release'
// 三端文件一致性核对与推送（2026-09-25）：启动 10 分钟后比对各端自身哈希并按需推送二进制
import {
  initSelfPush, handleSelfPushFrame, noteNodeListFrame, registerSelfPushIpc,
  scheduleSelfPushChecks, runSelfPushCheck, getVulnServiceUrl, warmUpServiceUrls, requestServiceUrls,
} from './eleMain/selfpush/scheduler'
// 命令行帮助（2026-11-02）：GUI 也支持 help / -h / -help / --help
import { currentExecutableName, guiHelpText, isHelpArg } from './eleMain/cliHelp'

// ─────────────────────────────────────────────────────────────────────────
// 命令行帮助：必须排在**所有**初始化之前（配置/语言包/日志/窗口/三端守护）——
// 用户敲 help 往往正是因为"装好了但连不上"，任何初始化失败都不能把帮助挡住。
// 与三端使用同一套参数名；GUI 的分布式注册路径见正文（设置页图形化，不需要命令行）。
// ─────────────────────────────────────────────────────────────────────────
if (isHelpArg(process.argv.slice(1))) {
  process.stdout.write(guiHelpText(currentExecutableName()) + '\n')
  process.exit(0)
}

export const alertService = new AlertService(() => getMainWindow())

const preloadPath = path.join(__dirname, 'preload.js');

console.log("NODE __dirname =", __dirname);
console.log("preloadPath =", preloadPath);
let dirRoot: string = process.cwd();

console.log("dirRoot>", dirRoot);

// 2026-09-19 移除：这里原来无条件设 `NODE_TLS_REJECT_UNAUTHORIZED=0`。
// 那是个**进程级全局开关**，会让本进程所有 HTTPS/wss 请求都跳过证书校验 ——
// 包括重放模块、插件下载、抓取等原本默认 `rejectUnauthorized: true` 的调用
// （见 eleMain/Ipchandlers.ts、Httprequest.ts 的 `ignoreCertErrors` 显式开关）。
// 它当初大概是为绕开 v2 握手失败加的临时手段；现在 v2 的 mTLS 已正常工作，
// 需要"忽略证书错误"的场景请走各调用点已有的显式参数，不要再动这个全局变量。
// 顺带：留着它会让 Node 每次启动打印一条 "makes TLS connections ... insecure" 警告。

// 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
// tss-plugin 自定义协议注册（必须在 app ready 之前执行）
protocol.registerSchemesAsPrivileged([
  {
    scheme: 'tss-plugin',
    privileges: {
      standard: true,        // 标准 URL 解析（host/path 语义）
      secure: true,          // 视为安全来源
      supportFetchAPI: true, // 插件内 fetch 可用
      corsEnabled: true,     // 允许跨源访问宿主资源
    },
  },
]);

// ─────────────────────────────────────────────
// 屏蔽 Chromium 翻译提示
// ─────────────────────────────────────────────
app.commandLine.appendSwitch('lang', 'en-US');
app.commandLine.appendSwitch('disable-features', 'TranslateUI');
app.commandLine.appendSwitch('ignore-certificate-errors');

// 证书错误全局放行（配合 ignoreCertErrors 参数使用）
app.on('certificate-error', (event: Electron.Event, webContents: Electron.WebContents, url: string, error: string, certificate: any, callback: Function) => {
  event.preventDefault();
  callback(true);
});

// ─────────────────────────────────────────────
// 初始化根目录与配置
// ─────────────────────────────────────────────
function getRootDir(): string {
  try {
    let rootDir: string;

    if (app.isPackaged) {
      rootDir = path.dirname(app.getPath('exe'));
    } else {
      rootDir = process.cwd();
    }

    console.log('RootDir:', rootDir);

    const testDir: string = path.join(rootDir, '__perm_test__');
    // 2026-11-15 修复：上次进程在 mkdir 与 rmdir 之间崩溃会留下残留目录，此后每次启动
    // mkdirSync 都抛 EEXIST → **永久**回退 userData，GUI 从此读另一份 config/certs 世界
    // （真机实锤：dev GUI 的 dirRoot 变成 %APPDATA%/TestSecScan，配置与证书全错位）。
    // 先清残留再探测，探测结论只反映"当前目录是否真的可写"。
    try { fs.rmSync(testDir, { recursive: true, force: true }); } catch { /* 残留清不掉时由 mkdir 报出真实原因 */ }
    fs.mkdirSync(testDir);
    fs.rmdirSync(testDir);

    return rootDir;

  } catch (err: any) {
    const userDir: string = app.getPath('userData');
    console.warn('fallback userData:', err.message);
    return userDir;
  }
}

dirRoot = getRootDir();

// 日志文件初始化（2026-09-21）：GUI 此前只往控制台打日志，用户机器上的问题事后无从排查。
// 必须在根目录解析之后、其他初始化之前——启动阶段出的问题也要能落盘。
initGuiLog(dirRoot);
guiLogInfo('GUI', 'dirRoot =', dirRoot);

// 启动参数解析（2026-10-08）：--debug / --no-components → 调试模式（不拉起三端）；
// 运行态判定（2026-10-09）：开发态（vite dev / 未打包）**默认也不拉起三端** —— 开发时
// 三端二进制根本不在 GuiRoot 下，每次启动画面一片"可执行文件缺失"，把真正的界面问题淹掉。
// 要真跑三端请带 --components 或设 TSS_COMPONENTS_DIR（逃生门，见 bootArgs.ts 文件头）。
// 解析得极早：这样"本次为什么没跑三端"在日志第一屏就能看到，排障时不用猜。
const bootFlags = parseBootFlags(process.argv, {
  isPackaged: app.isPackaged,
  devServerUrl: process.env.VITE_DEV_SERVER_URL,
  componentsDir: process.env.TSS_COMPONENTS_DIR,
});
if (bootFlags.skipComponents) {
  guiLogInfo('GUI', `${bootFlags.debug ? DEBUG_MODE_HINT : DEV_MODE_HINT}（argv=${process.argv.slice(1).join(' ')}）`);
}

// Unix 运行期自愈（2026-10-09）：三端/更新器/Linux 启动器补可执行位 → Linux 沙箱预检
// （能修则修，修不了就打印一行 sudo 命令）→ 安装用户级桌面项（双击/应用菜单可启动）。
// 必须排在 initComponents **之前**：三端缺 +x 时守护会报"可执行文件缺失"，
// 用户会当成文件丢了（实机事故），而真相只是权限位。
try {
  applyUnixRuntimeFixes({
    releaseRoot: resolveReleaseRoot(dirRoot),
    guiExePath: process.execPath,
    packaged: app.isPackaged,
    appName: app.getName(),
    log: (level: string, msg: string) =>
      (level === 'error' ? guiLogError('Unix', msg) : guiLogInfo('Unix', msg)),
  });
} catch (e: any) {
  guiLogError('Unix', `运行期权限/沙箱自愈失败（不影响启动）: ${e && e.message}`);
}

setRootPath(dirRoot);

// 上报本端路径到机器级注册表（2026-09-19）：控制器据此把引导令牌写进 GuiConfig/config.yaml，
// 新装时 GUI 才能拿到令牌连上控制器（见 eleMain/pathRegistry.ts 与 Go 侧 tcpsec/pathreg.go）。
// 失败不影响启动；GUI 每次连接都会重读配置，所以控制器写入后**无需重启 GUI**。
// root 用部署根（2026-11-22）：开发态 dirRoot 是仓库子目录（如 <repo>/TestSecScanGui），而
// Go 端四端上报的 root 是部署根（向上找 go.work 的那层）——root 口径不一致会让控制器补写
// 循环的 sameDeployRoot 把开发态 GUI 当"别的部署"跳过（Ctl.TcpSec-118），端口/令牌漂移永远
// 追不到 GUI。打包态 exe 就在部署根，resolveDeployRoot 原样返回 dirRoot，行为不变。
registerEndPath('gui', dirRoot, path.join(dirRoot, 'GuiConfig', 'config.yaml'), UUID, resolveDeployRoot(dirRoot));

// GUI 版本号 —— 唯一事实来源是 package.json.version（打包后即 app.getVersion()）。
//
// 2026-09-24 修正：此前这里硬编码 '1.0.1'，而 src/components/js/utils/appVersions.ts 展示 1.0.0、
// package.json 又是 1.0.0 —— 三处互相矛盾，导致「注册上报给控制器的版本」与「关于弹窗展示的版本」
// 不是同一个值。自动升级系统以版本号为判定依据，这种不一致会直接让升级判断失真，故统一到 app.getVersion()。
const GUI_VERSION: string = app.getVersion();

// UUID：每个节点唯一标识，持久化到 config.yaml
function initUUID(): string {
  let uuid: string = getYaml('config.UUID', '');
  if (!uuid || typeof uuid !== 'string' || uuid.length !== 12) {
    // 修复原代码中 nodeCrypto 未定义的问题，现在顶部已正确 import
    const raw: string =
        nodeCrypto.createHash('md5')
            .update(scanOther.randomString(32, 6))
            .digest('hex');
    uuid = 'GUI-' + raw.slice(-8);
    setYaml('config.UUID', uuid);
  }
  return uuid;
}

/**
 * 首次启动按**系统语言**选定界面语言（2026-09-22 新增，见 CLAUDE.md 3.266）。
 *
 * 规则（用户明确）：系统语言不是中文 → 切英文；是中文 → 保持中文。
 * **只在首次**做：识别过一次就写 `config.languageDetected: true`，之后一律以用户选择为准
 * （用户在「关于 → 软件语言」里改过的语言不能被系统语言反复覆盖）。
 *
 * 为什么还要额外判断"当前语言是不是默认 cn"：从旧版本升级上来的用户没有 languageDetected 标记，
 * 若只看标记就会把"在中文系统上特意选了英文"的用户强行改回中文 —— 故保存值非默认时一律不动。
 *
 * 通知各节点不需要在这里做：GUI 与控制器建连时 `syncLanguageToController()` 会把
 * config.language 补发一次（切语言指令由控制器广播给全部扫描节点与 AiAgent）。
 */
function applyFirstLaunchSystemLanguage(): void {
  try {
    const saved: string = String(getYamlRaw('config.language') ?? 'cn');
    const alreadyDetected: boolean = getYamlRaw('config.languageDetected') === true;
    const tags: string[] = detectSystemLocaleTags(app);
    const available: string[] = listLanguages().map((l: { code: string }) => l.code);
    const pick: { code: string; changed: boolean } =
        pickFirstLaunchLanguage(alreadyDetected, saved, tags, available);

    if (alreadyDetected) return; // 非首次：完全以用户保存的语言为准
    setYaml('config.languageDetected', true);
    if (pick.changed) {
      setYaml('config.language', pick.code);
      console.log(`[main] 首次启动：系统语言 [${tags.join(', ')}] → 界面语言 ${saved} → ${pick.code}`);
    } else {
      console.log(`[main] 首次启动：系统语言 [${tags.join(', ')}]，界面语言保持 ${pick.code}`);
    }
  } catch (err: any) {
    // 识别失败绝不能阻断启动：沿用已保存的语言即可
    console.warn('[main] 系统语言识别失败（沿用已保存的语言）:', err?.message || err);
  }
}

// AES 通信密钥：若为默认值则随机生成新密钥并提示用户更新
let tcpKey: string = getYaml('config.TcpKey', '');
let tcpKeyRand: string = '';
const DEFAULT_KEY: string = 'DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4';
if (!tcpKey || tcpKey === DEFAULT_KEY) {
  tcpKey = DEFAULT_KEY;
  tcpKeyRand = scanOther.randomString(64, 5);
  console.warn('[main] TcpKey 使用默认值，建议修改为随机密钥:', tcpKeyRand);
}

const UUID: string = initUUID();

// 语言初始化（2026-09-22 新增）：**首次启动**按系统语言自动选定（非中文 → 英文）并落盘；
// 之后一律以 config.language 为准（用户手动在「关于 → 软件语言」里选过就尊重用户选择）。
applyFirstLaunchSystemLanguage();

let languageCode: string = getYaml('config.language', 'cn');
let languageConfig: any = loadLanguage(languageCode);
setLanguageConfig(languageConfig, languageCode);

// ─────────────────────────────────────────────
// 消息队列（appReady 之前缓冲发往渲染进程的消息）
// ─────────────────────────────────────────────
class Message {
  channel: string;
  args: any[];

  constructor(channel: string, args: any[]) {
    this.channel = channel;
    this.args = args;
  }
}

const refs: {
  vueReady: boolean;
  appReady: boolean;
  tcpConnected: boolean;
  messageQueue: Message[];
} = {
  vueReady: false,
  appReady: false,
  tcpConnected: false,
  messageQueue: [],
};


/**
 * 解析控制器指令的 `{CommandA, Data}` 两层包裹。
 *
 * 为什么需要：`SendTcpDataJson` 发的帧内层是 `{CommandA, Data}`，而主进程收到的 `data`
 * 可能是字符串、Buffer 或已解析对象（取决于传输实现），这里统一成对象；解析失败返回空对象
 * （日志收集指令没有负载时也能正常工作）。
 */
function parseWrappedData(data: any): any {
  try {
    if (data == null) return {};
    if (typeof data === 'object' && !Buffer.isBuffer(data) && !Array.isArray(data)) {
      return (data as any).Data !== undefined ? (data as any).Data : data;
    }
    const text = Buffer.isBuffer(data) ? data.toString('utf8')
      : Array.isArray(data) ? Buffer.from(data).toString('utf8') : String(data);
    const obj = JSON.parse(text);
    return obj && typeof obj === 'object' && 'Data' in obj ? obj.Data : obj;
  } catch {
    return {};
  }
}

/**
 * 线程安全的渲染进程消息发送
 * appReady 之前：入队缓冲；之后：直接发送
 *
 * 2026-10-14：判定改用 windowSend.canSendTo（多了"渲染帧是否还活着"这一维）。
 * 窗口/渲染帧不可用时**仍然入队**（语义不变：等窗口好了再补发），而不是像
 * sendToWindow 那样直接丢弃 —— 这条通道承载 TCP 下行数据，丢一条就是数据缺失。
 */
function sendToMsg(channel: string, ...args: any[]) {
  const win = getMainWindow();
  if (refs.appReady && canSendTo(win)) {
    sendToWindow(win, channel, ...args);
  } else {
    refs.messageQueue.push(new Message(channel, args));
    console.log(`[队列] 窗口不可用，消息入队: ${channel}`);
  }
}




// ─────────────────────────────────────────────
// TCP 客户端
// ─────────────────────────────────────────────
const tcpClient: any = new TcpClient({
  uuid      : UUID,
  version : GUI_VERSION,
  getTcpKey : () => tcpKey,
  sendToMsg,
  // 控制器连接目标（2026-11-02）：分布式模式读本端镜像（设置页保存的运行模式配置），
  // 单机模式沿用控制器引导写入的 config.IPAdd / config.Port（本地端口自动改配时以它为准）。
  getServerAddr: () => resolveControllerTarget(
    readLocalRuntimeConfig(getYaml),
    { ip: getYaml('config.IPAdd', '127.0.0.1'), port: getYaml('config.Port', '8812') },
  ),
  // 证书身份自愈（2026-11-15）：连接失败属"证书对控制器失效"时，先把本机控制器的
  // 引导令牌/实际端口对齐进自身配置（控制器重装/换 CA/自动改端口后可能已变），
  // 再由 TcpClient 退役旧证书，下一轮重连用新令牌重新注册。见 localController.ts。
  onCertMismatch: async () => { await alignLocalControllerNow(); },
  // v2 传输（TLS 1.3 双向认证 + 内建 CA + 注册令牌 + HTTP/2，2026-09-19）
  // 默认关闭：等控制器与各节点都完成 v2 迁移后再打开（见 CLAUDE.md 3.189）
  // v1 已删除（2026-09-19）：**v2 是唯一传输**，因此这里恒为 true（不再读 Enable 开关）
  getTcpSec: () => ({
    enable     : true,
    enrollToken: getYaml('config.TcpSec.EnrollToken', ''),
    // 证书目录归拢到 <运行目录>/certs/gui（见 eleMain/certDir.ts）：
    // 历史默认值 GuiConfig/certs 会被识别为"未自定义"并自动迁移旧目录
    certDir    : resolveCertDir(dirRoot,
        getYaml('config.TcpSec.CertDir', certDirRel('gui')), 'gui', ['GuiConfig/certs']),
    serverName : getYaml('config.TcpSec.ServerName', ''),
  }),

  onWarning: () => {
    alertService.persistent(
        'TCP已断开',
        '连接服务器失败或断开，正在尝试重连...'
    )
  },

  //注入到tcpClient
  ClearAlert: () => {
    alertService.clear()
  },

  onData: (cmd1: any, cmd2: any, cmd3: any, cmd4: any, source: any, data: any) => {
    const win = getMainWindow();
    // 发送前判定（含渲染帧存活）；发送时二次判定，杜绝"判定与发送之间窗口没了"
    if (!canSendTo(win)) {
      return;
    }

    // 心跳回包不下发渲染层（2026-11-07）：控制器对 HeartBeat/Ping 原样回显 Data（'{}'），
    // 这是纯链路探针——body 没有 {CommandA,Data} 包裹，扇出后会被各组件的宽容解析当成
    // 异常帧（真实表现：VulnWasmConfig 每 15s 弹一次「构建失败 未知原因」、任务列表
    // 每 15s 记一条「JSON 中没有 CommandA 键」）。心跳的存活判定在 TcpClient._handleData
    // （_lastInboundAt）已完成，这里直接丢弃即可。
    if (cmd1 === 'HeartBeat' || cmd2 === 'HeartBeat') {
      return;
    }

    // 日志收集（2026-09-22）：控制器要"本机日志清单/内容/删除"时，由**主进程**直接应答
    // （日志文件归主进程所有；这样即使没有打开窗口也能被收集到）。
    // 回包走 ProcessedTraffic 通道 + 原样带回 Command4 里的请求 ID（控制器据此关联应答）。
    if (handleNodeLogCommand(dirRoot, cmd2, parseWrappedData(data), cmd4,
          (cmd2Res, reqId, dataObj) => {
            try {
              tcpClient.send('ProcessedTraffic', cmd2Res, '', reqId,
                JSON.stringify({ CommandA: cmd2Res, Data: dataObj }));
            } catch (err: any) {
              console.error('[nodeLog] 回包失败:', err?.message || err);
            }
          })) {
      return; // 日志收集指令由主进程处理，不再下发给渲染层
    }

    // 控制器中介式升级（2026-11-05）：结果帧/通知帧由主进程消费，不下发渲染层。
    if (handleUpgradeFrame(String(cmd2 || ''), String(cmd4 || ''), data)) {
      return;
    }

    // 三端文件一致性（2026-09-25）：
    // ① 回执帧（GetSelfFileHashResult / PushSelfPackageResult / GetServiceUrlsResult）由主进程消费，
    //    不再下发给渲染层 —— 推送是主进程驱动的，渲染层只需要看进度事件（selfpush:event）。
    // ② 配置帧里带节点清单（ScanNodeArr/AiAgentArr），缓存下来当推送目标。
    //    **只在这几个命令上尝试解析**：onData 是每帧都会走的路径（含高频的被动流量上报），
    //    对每一帧都做 JSON.parse + 深搜会明显拖慢主进程。
    if (cmd2 === 'GetSetConfig' || cmd2 === 'GetGuiConfig' || cmd2 === 'MsgUpdateConfig') {
      noteNodeListFrame(data);
    }
    if (handleSelfPushFrame(cmd2, data)) {
      return; // 自推送回执由主进程处理，不再下发给渲染层
    }

    sendToWindow(win, 'ReceiveGoData', cmd1, cmd2, cmd3, cmd4, source, data);
    if (cmd2 === 'GetSetConfig') {
      sendToMsg('MsgTips', t('SoftData.ScanRegInit', '扫描主程序初始化成功，收到配置信息正常'), '', 1);
    } else if (cmd2 === 'AddVuln') { //收到控制器发来的保存漏洞到文件的指令
      /*console.log("electron收到TCP消息", data)
      try {
        // Buffer -> string
        const jsonStr: string = data.toString('utf8');
        // string -> object
        const obj: any = JSON.parse(jsonStr);
        console.log("解析后的对象:", obj);
        const safeName: string = String(obj.CommandA).replace(/[\\/:\*\?"<>\|]/g, '_');

        // base64 -> 原始yaml字节
        const bufPoc: Buffer = Buffer.from(obj.Data, 'base64');
        const filePath: string = path.join(
            dirRoot,
            "poc",
            "yaml",
            safeName + ".yaml"
        );

        writeFile(filePath, bufPoc);
        console.log("保存成功:", filePath);
      } catch (err: any) {
        console.error("保存YAML失败:", err);
      }*/
    }
  },
});

// 控制器中介式升级通道（2026-11-05）：GUI 向控制器要清单/批次/包分片，不直连升级服务。
// cmd3=reqID（控制器不改写 Command3），回执 Command4=reqID 由 handleUpgradeFrame 配对。
initControllerTransport({
  send: (cmd2: string, cmd3: string, payload: unknown): boolean => {
    try {
      return tcpClient.send('MainGui', cmd2, cmd3, '', JSON.stringify({ CommandA: cmd2, Data: payload }));
    } catch (e: any) {
      console.warn('[upgrade] 发送控制器升级请求失败:', e?.message || e);
      return false;
    }
  },
  log: (msg: string, ...args: any[]) => guiLogInfo('Update', msg, ...args),
});

// TCP 全量帧广播（2026-09-27，tcp.monitor 插件接口）：钩子挂在 TcpClient 的收/发两个
// 必经点（_dispatchPacket / send），这里把帧推给所有窗口的渲染层，由插件桥分发给
// 开启了 tcp.monitor 的插件（TCP 数据监控器）。监控异常绝不影响 TCP 主链路。
//
// 2026-10-14：改走 windowSend 安全通道。这一路是**每帧都发**的最热路径 —— 渲染帧一旦失效，
// 此前就是"每个 TCP 帧一条 Error sending from webFrameMain"，是日志风暴的最大来源。
tcpClient.onFrame((frame: any) => {
  try {
    sendToAllWindows('TcpMonFrame', frame);
  } catch { /* 监控不影响主链路 */ }
});

// TCP 连接状态查询（2026-09-27）：TcpStatusChange 只在状态**变化**时推送，插件/面板启动时
// 连接早已建立、没有新事件——查询通道补齐「当前状态」，否则插件页永远显示「未连接」。
ipcMain.handle('tcp:status', () => ({ connected: tcpClient.isConnected() }));

// 帧监控总开关（2026-09-28）：渲染层按「有无插件订阅 tcp.monitor」切换。
// 关掉时 TcpClient 在收/发必经点直接跳过帧构造与广播——**默认就是关**，因此没人
// 打开「TCP 数据监控器」的点开始捕获时，监控链路零开销（重启 GUI 也不会自己打开）。
ipcMain.handle('tcp:monitorEnabled', (_event, on: any) => {
  try {
    tcpClient.setFrameMonitorEnabled(!!on);
  } catch (e: any) {
    return { ok: false, error: e?.message || String(e) };
  }
  return { ok: true, enabled: tcpClient.isFrameMonitorEnabled() };
});

// 四端版本号（2026-10-12）：界面展示的版本必须取**产物里的真实版本**，不能读渲染层那份
// 硬编码表（此前 `--version 1.4.0` 出包后「关于」仍显示 1.0.0）。
//   GUI 自身 = app.getVersion()（electron-builder -c.extraMetadata.version 注入，升级链路同此口径）
//   三端     = 包内 components/manifest.json 的 version（TestSecBuild 写入）
// 清单读不到（开发态/老包）⇒ 四端回落 GUI 版本，见 eleMain/components/appVersions.ts。
ipcMain.handle('app-versions:get', () => {
  let dir: string | null = null;
  try { dir = bundleDir(); } catch { dir = null; }
  return buildAppVersions(app.getVersion(), dir);
});



// ─────────────────────────────────────────────
// 自动升级模块初始化（2026-09-24）
//
// 注册得足够早：runStartupPendingUpdate 要在创建窗口之前跑，而它需要 deps。
// ipcMain.handle 在 app ready 之前注册是允许的（Electron 官方支持）。
// ─────────────────────────────────────────────
registerUpdateIpc({
  root: dirRoot,
  // 开发模式（未打包）：默认停用启动/定时检查与启动期待应用包处理（2026-11-05 用户要求）
  isDev: !app.isPackaged,
  getMainWindow: () => getMainWindow(),
  // 版本唯一来源 = package.json.version（由 electron-builder 打进 app.getVersion()），
  // 不再另外维护一份硬编码常量，避免"展示版本与注册版本不一致"
  guiVersion: () => app.getVersion(),
  config: { get: getYaml, set: setYaml },
  log: (msg: string, ...args: any[]) => guiLogInfo('Update', msg, ...args),
  requestQuit: () => app.quit(),
  // 升级服务地址：优先用用户配置（update 模块内部已处理），为空时读控制器下发的
  // WasmServiceUrl（由 selfpush 的 GetServiceUrls 拿到，见 eleMain/selfpush/scheduler.ts）。
  // 这就是"GUI 零配置完成自升级检查"的落点：此前该地址只能手填。
  resolveServerUrl: () => getVulnServiceUrl(),
  // 2026-11-05：启动预热只跑一次，TCP 未连上时缓存恒为空；检查时再主动索取一次，
  // 否则用户会一直看到「未配置升级服务地址」。超时 5s，失败由检查流程按未配置处理。
  resolveServerUrlAsync: async () => {
    const cached = getVulnServiceUrl();
    if (cached) return cached;
    const r = await requestServiceUrls(5000).catch(() => null);
    return String(r?.VulnServiceUrl || '').replace(/\/+$/, '');
  },
});

// ─────────────────────────────────────────────
// 三端文件一致性核对（2026-09-25）
//
// 初始化得早（IPC 通道要在渲染层挂载前就绪）；真正的定时核对在窗口就绪后才注册，
// 默认「启动 10 分钟后」首次执行（见 selfpush/scheduler.ts 的 scheduleSelfPushChecks）。
// ─────────────────────────────────────────────
initSelfPush({
  root: dirRoot,
  send: (c1: string, c2: string, c3: string, c4: string, data: string) => tcpClient.send(c1, c2, c3, c4, data),
  config: { get: getYaml, set: setYaml },
  log: (msg: string, ...args: any[]) => guiLogInfo('SelfPush', msg, ...args),
  getMainWindow: () => getMainWindow(),
  // 多 GUI 版本优先级 + 防降级（2026-11-13）：核对时以集群最高版本 GUI 为准，
  // 低版本 GUI 只核对不分发，也不会把比自己新的节点推回旧版本
  selfVersion: () => app.getVersion(),
  // 控制器下发的反连平台根地址 → 自动写入升级配置（2026-09-25，用户需求：
  // 「升级服务地址默认应该是写死的……从控制器获取 DNSLog 反连平台的根地址，然后自动写到
  // GUI 的配置文件里面」）。只在这些情况写：配置为空（首次/被清空）、或当前值本就是
  // 自动写入的（地址迁移后跟随）；用户在设置页手改过（ServerUrlAuto=false）则永不覆盖。
  onServiceUrls: (url: string) => {
    const u = String(url || '').replace(/\/+$/, '');
    if (!u) return;
    const cur = String(getYaml('config.Update.ServerUrl', '') || '').replace(/\/+$/, '');
    const auto = getYaml('config.Update.ServerUrlAuto') === true;
    if (cur && !auto) return;   // 用户手填过：尊重用户
    if (cur === u) return;      // 已一致（可能是上次自动写入的同一个地址）
    setYaml('config.Update.ServerUrlAuto', true);
    setYaml('config.Update.ServerUrl', u);
    guiLogInfo('Update', '已把控制器下发的升级服务地址写入配置:', u);
  },
});
registerSelfPushIpc();

// ─────────────────────────────────────────────
// 安装版：装完核对 + 分发（2026-11-13）
//
// 依赖注入：本模块（update/postInstall.ts）不 import electron，便于纯 Node 单测。
// 核对基准是**安装包里自带的 components/manifest.json**（"打包时预期的 hash"），
// 不一致由 selfpush 分发给控制器 / 所有扫描节点 / 所有 AiAgent，
// 收到新包的节点下发 RestartNode 使其重启生效，最后通知控制器可以重启自己。
// ─────────────────────────────────────────────
initPostInstall({
  root: dirRoot,
  selfVersion: () => app.getVersion(),
  log: (msg: string) => guiLogInfo('Update', msg),
  bundleDir: () => { try { return bundleDir(); } catch { return null; } },
  runSelfPush: () => runSelfPushCheck({ manual: false }),
  // MainGui 通道 + {CommandA,Data} 两层包裹（与项目其它 GUI→控制器指令同一口径）
  send: (cmd2: string, target: string, data: unknown): boolean => {
    try {
      return tcpClient.send('MainGui', cmd2, target, '', JSON.stringify({ CommandA: cmd2, Data: data }));
    } catch {
      return false;
    }
  },
  isConnected: () => tcpClient.isConnected(),
  // 安装版没有控制器批次：BatchID 留空，控制器按「无批次 + 自身有待应用包」自行重启
  notifyController: (version: string) => sendUpgradeGuiSelfPushDone({ BatchID: '', Version: version }),
});

/** 升级定时检查的取消函数（由 scheduleUpdateChecks 返回；退出前调用） */
let cancelUpdateChecks: (() => void) | null = null;
/** 三端一致性核对定时器的取消函数（由 scheduleSelfPushChecks 返回；退出前调用） */
let cancelSelfPushChecks: (() => void) | null = null;


// ─────────────────────────────────────────────
// 应用就绪回调
// ─────────────────────────────────────────────
function onAppReady(): void {
  if (!refs.tcpConnected) {
    refs.tcpConnected = true;
    tcpClient.connect();
  }
}




// ─────────────────────────────────────────────
// Electron 就绪：创建窗口 + 注册 IPC
// ─────────────────────────────────────────────
app.whenReady().then(async () => {
  // ─────────────────────────────────────────────────────────────────────────
  // 自动升级：处理「固定名 zip 已经躺在安装根目录」的情况（2026-09-24）
  //
  // 必须排在**创建窗口之前**，两个理由：
  //   1. 窗口一旦建好，resources/app.asar 与 Electron 的 dll/pak 全被映射占用，
  //      虽然由独立更新器负责替换（它会先改名再写），但仍以"越早越干净"为原则；
  //   2. 这一步可能直接退出应用（交给更新器替换后重启），此时不该再开窗、连 TCP。
  // 覆盖两种来源：GUI 自己下载的包，以及用户手工拷进来的包（离线升级）。
  // ─────────────────────────────────────────────────────────────────────────
  try {
    if (await runStartupPendingUpdate()) {
      console.log('[main] 检测到待应用升级包，已交由独立更新器处理，本进程退出');
      app.quit();
      return;
    }
  } catch (e: any) {
    console.warn('[main] 启动阶段升级处理失败:', e && e.message);
  }

  // ─────────────────────────────────────────────────────────────────────────
  // 三端捆绑：释放（首装/误删修复/升级对齐共用一条通道）+ 守护拉起。
  // 必须排在升级处理**之后**（升级可能整包替换后退出，那时不该拉起三端）；
  // 释放/拉起失败不阻断 GUI 自身启动（组件以 failed/missing 状态呈现）。
  // ─────────────────────────────────────────────────────────────────────────
  try {
    // 注入 GUI→控制器指令发送回调：单机部署退出时经它广播 ExitAllNodes（优雅退出）
    void initComponents(dirRoot, {
      sendCommand: (commandA: string, data: string): boolean => {
        try {
          return tcpClient.send('MainGui', commandA, '', '', JSON.stringify({ CommandA: commandA, Data: data }));
        } catch {
          return false;
        }
      },
      // 守护诊断日志（kill/收尾动作）落 gui-system：此前全静默，实机残留无从排查（2026-10-14）
      onLog: (msg: string) => guiLogInfo('Components', msg),
      // 换证书（2026-11-02 注册 / 2026-11-10 运行模式切换）：**只换证书，不碰连接**。
      // 为什么拆开：切换运行模式时"先换证书还是先启停三端"的顺序由 components/index.ts
      // 决定（切分布式先换证书、切单机先落盘拉起），连接动作必须由它按顺序触发；
      // 这里若顺手 disconnect/connect，就会出现"三端还没停，连接已经切走了"的中间态。
      reenrollController: async ({ ip, port, token }) => {
        try {
          const certDir = resolveCertDir(
            dirRoot,
            getYaml('config.TcpSec.CertDir', certDirRel('gui')),
            'gui',
            ['GuiConfig/certs'],
          );
          return await registerGuiToController({
            ip,
            port,
            token,
            certDir,
            serverName: String(getYaml('config.TcpSec.ServerName', '') || ''),
            uuid: UUID,
            log: (msg: string) => guiLogInfo('Register', msg),
          });
        } catch (e: any) {
          guiLogError('Register', '注册异常: ' + (e?.message || String(e)));
          return { ok: false, message: e?.message || String(e) };
        }
      },
      // 断开重连（换证书/换目标地址后调用）：已连接就断开，让 close 处理器排一次重连；
      // 未连接则立即发起。不要"立即 connect + close 再 connect"——两条连接会竞争同一个 _client。
      reconnect: () => {
        if (tcpClient.isConnected()) tcpClient.disconnect();
        else tcpClient.connect();
      },
      // 调试模式（--debug / --no-components）或开发态：不拉起控制器/扫描节点/AiAgent
      // （开发态可用 --components / TSS_COMPONENTS_DIR 要求照常拉起，见 bootArgs.ts）
      skipComponents: bootFlags.skipComponents,
    });
  } catch (e: any) {
    console.warn('[main] 三端组件初始化失败:', e && e.message);
  }

  // ─────────────────────────────────────────────────────────────────────────
  // 安装版升级的第二步：装完 → 核对三端 hash → 按需分发（2026-11-13）
  //
  // 只有「上一次是走安装包升级过来的」才有标记（GUI 在拉起安装器前写，见 updater.ts）；
  // 没有标记时本函数直接返回，零开销。它内部会等 TCP 就绪（控制器可能也在重启），
  // 全异步，不能阻塞开窗 —— 核对分发本来就该在后台跑。
  // 失败时标记保留，10 分钟后再补一次（此后每次启动也会重试，最多 3 次）。
  // ─────────────────────────────────────────────────────────────────────────
  if (readPostInstall(dirRoot)) {
    // 2026-11-14：核对失败（安装未生效/控制器未连上）要上抛到升级面板，
    // 不能只写日志——否则用户又是"窗口消失后什么都不发生"的无反馈状态。
    const reportPostInstall = (r: { ran: boolean; ok: boolean; message?: string }) => {
      if (r.ran && !r.ok && r.message) {
        guiLogError('Update', '安装后核对未完成: ' + r.message);
        emitUpdateEvent({ type: 'error', stage: 'post-install', message: r.message });
      }
    };
    void runInstallerPostInstall().then(reportPostInstall).catch((e: any) => {
      guiLogError('Update', '安装后核对分发异常: ' + (e?.message || String(e)));
    });
    setTimeout(() => {
      if (!readPostInstall(dirRoot)) return;
      guiLogInfo('Update', '安装后核对分发仍未完成，补跑一次');
      void runInstallerPostInstall().then(reportPostInstall).catch(() => { /* 已在上方记过日志 */ });
    }, 10 * 60 * 1000);
  }

  //  必须最早执行
  session.defaultSession.webRequest.onHeadersReceived((details: any, callback: Function) => {
    callback({
      responseHeaders: {
        ...details.responseHeaders,
        'Content-Security-Policy': [
          [
            // tss-plugin: 必须显式列出：CSP 里 `*` 只匹配网络协议（http/https/ws/wss）与 self 的协议，
            // 自定义 scheme 不在其中 —— 否则插件预览 iframe 被拒（真机日志 26 次
            // "Refused to frame 'tss-plugin://demo/' ... ERR_BLOCKED_BY_CSP"）。
            // 插件的脚本/样式/图片同样走该 scheme，故 script/style/img/connect 也要带上。
            "default-src * 'self' data: blob: tss-plugin:",
            "script-src * 'unsafe-inline' 'unsafe-eval' data: blob: tss-plugin:",
            "style-src * 'unsafe-inline' tss-plugin:",
            "img-src * data: blob: tss-plugin:",
            "frame-src * tss-plugin:",
            "connect-src * tss-plugin:"
          ].join('; ')
        ]
      }
    })
  })

  const isDev = !!process.env.VITE_DEV_SERVER_URL;
  const devUrl = process.env.VITE_DEV_SERVER_URL || 'http://localhost:5173/';
  const fileUrl = path.join(__dirname, '../dist/index.html');

  // 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
  // 外部插件系统：注册 tss-plugin 协议 + IPC
  // 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
  const pluginsRoot = isDev
      ? path.join(process.cwd(), 'plugins')
      : path.join(process.resourcesPath, 'plugins');
  const pluginsSdkPath = isDev
      ? path.join(process.cwd(), 'plugins-sdk', 'tss-sdk.js')
      : path.join(process.resourcesPath, 'plugins-sdk', 'tss-sdk.js');

  // 注册 tss-plugin 自定义协议（插件静态资源加载）
  registerPluginProtocol({
    getPluginRoot: () => pluginsRoot,
    getSdkPath: () => pluginsSdkPath,
  });
  // 注册插件系统 IPC（列表 / 受限文件读取 / 插件配置持久化）
  registerPluginIpc({
    getPluginRoot: () => pluginsRoot,
    getGuiConfigRoot: () => dirRoot,
    getMainWindow: () => getMainWindow(),
  });

  const mainWindow = createMainWindow(preloadPath, isDev ? devUrl : fileUrl);
  // 采集渲染进程侧日志：console 的 warning/error（F12 里那类报错）+ 渲染进程崩溃/无响应
  attachWindowLogging(mainWindow);
  // 渲染进程崩溃自愈（2026-10-14）：主窗口渲染进程一旦崩溃，界面就是"白屏但进程还在"，
  // 而主进程的每一次广播都会往已销毁的渲染帧上发消息、Electron 内部各记一条
  // "Render frame was disposed..."（用户报障的日志风暴）。这里登记失效并**有界重载**，
  // 让界面自己回来；崩溃原因（reason/exitCode）与次数一并落日志，便于定位系统级不兼容。
  attachRendererRecovery(mainWindow, {
    label: '主窗口',
    onGiveUp: (info) => {
      guiLogError('windowSend',
        `主窗口渲染进程反复崩溃，已停止自动重载：reason=${info.reason} exitCode=${info.exitCode} count=${info.count}`);
    },
  });
  if (isDev) {
    console.log('[main] 强制 loadURL:', devUrl);
    mainWindow.loadURL(devUrl);          // ← 直接调用，不经过 windowManager 判断
  } else {
    console.log('[main] 强制 loadFile:', fileUrl);
    mainWindow.loadFile(fileUrl);
  }
/*  const mainWindow = createMainWindow(
      preloadPath,
      isDev
          ? process.env.VITE_DEV_SERVER_URL
          : path.join(__dirname, '../dist/index.html')
  );*/



  // 窗口关闭时**不再**立刻断开 TCP（2026-10-14 变更）：
  //   「关闭窗口」路径的事件顺序是 window closed → window-all-closed → app.quit() →
  //   before-quit（单机部署的退出序列在这里广播 ExitAllNodes）。若在 closed 回调里先断开，
  //   退出序列拿到的是一条**已断**的连接 ⇒ 优雅退出广播被跳过（只剩强杀兜底）。
  //   断链统一后移到 will-quit（见下方 app.on('will-quit')）；进程真正退出时连接自然消亡，
  //   关闭窗口但应用未退（如许可窗口还在）的过渡期保留连接也更安全（重开窗口不必等重连）。
  // ★ 必须顺手销毁预创建的隐藏取色窗口（2026-10-14 实机事故）：隐藏的 BrowserWindow
  //   也计入 `window-all-closed` 的窗口数——不销毁它，关闭主窗口后 window-all-closed
  //   永不触发 ⇒ 不 app.quit() ⇒「窗口没了、GUI + 控制器 + 扫描节点 + AiAgent 全留在
  //   进程里」（而托盘退出走 app.quit 却正常，正是本事故的对照现象）。
  mainWindow.on('closed', () => {
    console.log('[main] 窗口已关闭（TCP 保持到 will-quit 统一断开）');
    try { disposeColorPicker(); } catch (e: any) { console.warn('[main] 销毁取色窗口失败:', e && e.message); }
  });

  fileManage.init(dirRoot);//初始化重放模块文件读写函数
  initColorPicker();//注册屏幕取色器 IPC（编码/解码工具取色用）
  initCertGen();//注册自签证书生成 IPC（编码/解码工具生成自签域名证书用）
  initMdHosts();//注册「设置为 HOSTS」IPC（md 文档树用）
  initHostsDns();//注册 Hosts/DNS 管理工具的本机读写 IPC（2026-09-27）
  initReportExport();//注册「报告 HTML→PDF」IPC（扫描结果导出 PDF 用）
  // 自绘标题栏（2026-09-24）：窗口控制通道 + 自绘菜单的「按 id 回流执行」通道。
  // 必须在 buildMenu() 之前注册：registerMenuIpc 的 menu:get-tree 读的是 buildMenu 构建出的
  // 应用菜单，若渲染层抢在 buildMenu 之前拉取会得到空树（虽有 menu:tree 主动下发兜底，
  // 但顺序对了就不会出现"标题栏里菜单先空一下"）。
  registerWindowControls(() => getMainWindow(), { enterBootLayout, exitBootLayout, setBootHeight });
  registerMenuIpc();
  registerI18nIpc();//注册语言包 IPC（渲染层语言切换 + 动态语言列表）
  buildMenu();
  registerIpcHandlers({
    getMainWindow: () => mainWindow,
    tcpClient,
    sendToMsg,
    refs,
    onAppReady,
  });

  RegWindowManagerTcp(tcpClient);

  // 自动升级：启动延迟检查 + 周期检查（默认延迟 30s，避免拖慢开窗；见 ipcUpdate.ts）
  // 返回值是取消函数，退出时必须调（见下面的 before-quit）：定时器会挂住 Node 事件循环，
  // 留着会让"点退出后进程不消失"这种问题在测试环境里间歇复现。
  cancelUpdateChecks = scheduleUpdateChecks();

  // 升级批次收尾（2026-11-05）：GUI 刚升级重启时通知控制器“GUI 已完成”，
  // 控制器据此才进入最后一步（重启控制器自身）。
  resumeGuiUpgradeBatchAfterRestart();

  // 三端文件一致性核对：启动 10 分钟后首次，之后按配置周期（默认只一次；见 selfpush/scheduler.ts）
  cancelSelfPushChecks = scheduleSelfPushChecks();

  // 启动即向控制器索取服务地址（2026-09-25）：反连平台根地址会经 onServiceUrls 自动写入
  // 升级配置（config.Update.ServerUrl）。此前只有定时核对（首次 10 分钟后）才索取，
  // 升级检查在启动初期会因地址为空而报「未配置」；发早了也没关系，TcpClient 未连接时入队。
  warmUpServiceUrls();
}).catch((e: any) => {
  // 2026-09-26：whenReady 回调里任何异常（如曾用 Electron 25 才有的 protocol.handle 导致
  // "t.protocol.handle is not a function"）都会变成静默 unhandledRejection —— 进程活着、
  // 窗口却永远建不出来，表现为"pnpm dev 后整个 GUI 不显示"。在此兜底打日志，至少可见。
  console.error('[main] whenReady 初始化失败，窗口未创建:', e && (e.stack || e.message || e));
});

// 渲染层主题 → 主进程 nativeTheme（2026-09-26 夜间模式：原生「关于」菜单/系统对话框跟随）
ipcMain.on('theme:native-source', (_event, mode: string) => {
  try { nativeTheme.themeSource = mode === 'dark' ? 'dark' : 'light'; } catch { /* 忽略 */ }
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit();
});

// TCP 断链统一时机（2026-10-14 新增，见 mainWindow.on('closed') 处的说明）：
//   will-quit 是「窗口关完、退出序列（before-quit）走完」之后的收尾点——此刻单机部署的
//   ExitAllNodes 广播已经发过，断链不再影响优雅退出；进程异常终止时由系统回收连接。
app.on('will-quit', () => {
  try { tcpClient.disconnect(); } catch { /* 退出路径，忽略 */ }
});

// 退出前清理（2026-09-17）：
//   - 销毁系统托盘图标：不销毁的话图标会残留在托盘区（Windows 上尤其明显）；
//   - 关闭「开源许可清单」独立窗口：它是普通窗口，若用户开着它退出会阻止/拖慢退出。
// 注意：本钩子在 window-all-closed → app.quit() 与「关于 → 退出」两条路径上都会触发。
app.on('before-quit', () => {
  try { destroyTray(); } catch (e: any) { console.warn('[main] 销毁托盘失败:', e && e.message); }
  try { closeLicenseWindow(); } catch (e: any) { console.warn('[main] 关闭许可窗口失败:', e && e.message); }
  // 升级定时检查（2026-09-25）：不清会留 setTimeout/setInterval 挂住事件循环
  try { cancelUpdateChecks?.(); } catch (e: any) { console.warn('[main] 清理升级定时器失败:', e && e.message); }
  try { cancelSelfPushChecks?.(); } catch (e: any) { console.warn('[main] 清理一致性核对定时器失败:', e && e.message); }
});



app.on('activate', () => {
  if (BrowserWindow.getAllWindows().length === 0) {
    createMainWindow(
        preloadPath,
        process.env.VITE_DEV_SERVER_URL ||
        path.join(__dirname, '../dist/index.html')
    );
  }
  // TCP 断链已统一到 will-quit（2026-10-14）：重建窗口不再单独接管 closed 断链
});
