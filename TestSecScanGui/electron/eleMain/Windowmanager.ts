/**
 * 文件路径 /electron/eleMain/Windowmanager.ts
 * 负责 BrowserWindow 创建和菜单管理
 *
 * 2026-09-17 菜单调整（用户需求）：
 *   - **删除**「项目管理」菜单及其子项（打开项目 / 保存项目）——项目概念已废弃；
 *   - 「关于」菜单内新增：软件语言 → **开源许可清单** → 退出；
 *   - 新增**最小化到系统托盘**（见 trayManager.ts）。
 *
 * 2026-09-24 菜单调整（用户需求）：
 *   - 「关于」菜单最上方新增**「关于 TestSecScan」**：点开是渲染层弹窗
 *     （`src/components/AboutDialog.vue`，经 `show-about` 事件触发），
 *     展示官方网址 / 各端版本号 / 隐私政策与用户协议链接 / 产品简介。
 *
 * 2026-09-24 自绘标题栏（用户需求）：
 *   - Win/Linux 主窗口改 `frame:false`（原生标题栏/菜单栏/三个按钮全部消失），
 *     由 `src/components/TitleBar.vue` 绘制**无边框标题栏 + 下拉菜单 + 窗口按钮**；
 *   - macOS 仍用 `titleBarStyle:'hiddenInset'`（**保留原生红绿灯**）——平台惯例，
 *     强行自绘会让关闭/最小化的位置与手感偏离系统约定；菜单也仍走系统菜单栏，渲染层不再重复画；
 *   - **菜单只有一份**：本文件 buildMenu() 里的原生菜单模板是唯一事实来源，
 *     序列化（带 id）后下发给渲染层绘制，点击再按 id 回流执行**同一个 click 处理函数**
 *     （见 syncMenuToRenderer / invokeMenuItem），因此不存在"原生菜单与自绘菜单两套逻辑"。
 */

'use strict';

import { BrowserWindow, ipcMain, Menu, globalShortcut, app } from 'electron';
// 主进程->渲染层的统一安全通道（2026-10-14）：这些发送点都在**系统事件/菜单点击**上，
// 渲染帧失效时裸 send 会在 Electron 内部刷满 'Error sending from webFrameMain'（外面拦不住）
import { sendToWindow } from './windowSend';

//import {safeBuf} from "./TcpClient";
const { safeBuf } = require('./TcpClient');
/*const { BrowserWindow, Menu, globalShortcut }: typeof import('electron') = require('electron');*/
const nodePath: typeof import('path') = require('path');
const { t, updateConfig, loadLanguage, setLanguageConfig, getYaml, getYamlRaw, setYaml } = require('./configManager');
// 开源许可清单窗口（2026-09-17）：数据在构建期生成，见 scripts/gen-licenses.mjs
const { openLicenseWindow } = require('./licenseWindow');
// 系统托盘（2026-09-17）：最小化收起窗口、托盘可恢复/退出
const { minimizeToTray, refreshTrayMenu } = require('./trayManager');
// 语言服务（2026-09-17）：语言列表从 GuiConfig/language/*.json 动态发现
const { listLanguages } = require('./i18nMain');
// 自绘标题栏的窗口控制（2026-09-24）：window:minimize / toggle-maximize / close / state
const { attachWindowState } = require('./windowControls');

let mainWindow: any = null;
let activeTcpClient: any = null;

/** macOS 判定：决定窗口形态（原生红绿灯 vs 自绘标题栏） */
const IS_MAC: boolean = process.platform === 'darwin';

/** 最近一次 buildMenu() 构建出的应用菜单（menu:invoke 按 id 回查用） */
let appMenu: any = null;

/**
 * 💡 新增：主进程内部通用的发送函数
 * 供 buildMenu() 或当前文件内的其他菜单点击事件直接调用
 */
async function TcpSendMain(cmd1: string, cmd2: string, cmd3: string, cmd4: string, data: any) {
    if (!activeTcpClient) {
        console.warn('[windowManager] TCP 客户端尚未注册，发送失败。');
        return false;
    }
    const payload = JSON.stringify({
        CommandA: cmd2,
        Data: data // 💡 修正：直接赋值，不要写成 { data }
    });

    return await activeTcpClient.send(cmd1, cmd2, cmd3, cmd4, safeBuf(payload));
}

// ─────────────────────────────────────────────
// 启动画面紧凑布局（2026-10-08 用户需求）
//
// 原话："启动的时候能不能让外面的窗口和启动的那个加载窗口大小一样大，等启动正常再还原"。
// 加载画面（BootSplash）是渲染层盖在主窗口上的一个全屏层，主窗口若一上来就是 1400×900，
// 用户看到的是"一个大窗口中间孤零零一张卡片"。改成：启动阶段把窗口缩到卡片尺寸，
// 启动画面结束再由渲染层请求还原。
//
// 两个必须一起做的坑（只做一半就是"看起来没生效"）：
//   ① winOptions 里 minWidth/minHeight = 1080×660，**必须先降最小尺寸**再 setSize，
//      否则 setSize 被静默钳到 1080×660 —— 缩小完全无效且不报错；
//   ② 还原时要把 resizable / maximizable / minimumSize **一并恢复**，
//      漏了用户就会发现"窗口再也拉不大了"。
//
// ③ 高度自适应（2026-10-08 二次修正，用户反馈"左右两侧仍有空白 + 出现纵向滚动条"）：
//    上一版把尺寸定死 520×560，但卡片实际只有 440 宽（min(440px,86vw)）⇒ 两侧各空约 40px；
//    又因为 560 装不下"三端缺失"时的三行失败提示 ⇒ 出纵向滚动条（滚动条还要再吃掉十几像素宽，
//    把 86vw 压小、让空白更明显）。现在：**宽度 = 卡片宽度**（440），**高度由渲染层实测回传**
//    （window:boot-height），窗口始终与卡片等高——不高出留白，也不裁剪/滚动。
//
// 兜底：进入紧凑布局后挂 30s 定时器，到点仍未还原就强制还原——
// 渲染层任何异常都不该把用户永久关在一个狭小窗口里（启动画面自身 12s 必收尾，
// 正常路径 ~14s 内一定走到还原，30s 有充足余量）。
// ─────────────────────────────────────────────

/** 主界面默认尺寸（createMainWindow 与"启动完成后还原"共用同一来源，避免两处写死漂移） */
const MAIN_SIZE = { width: 1400, height: 900 };
/** 主界面最小尺寸（无边框后自绘标题栏的菜单与按钮要放得下） */
const MAIN_MIN_SIZE = { width: 1080, height: 660 };
/**
 * 启动画面尺寸（2026-10-08 二次修正，用户反馈："左右两侧仍有 36px 空白 + 出现纵向滚动条"）。
 *
 * ★ **宽度必须等于 BootSplash 卡片宽度**：卡片是 `width:100%`、根层横向内边距 0 ⇒ 卡片即窗口宽。
 *   上一版写 520，而卡片实际只有 440（`min(440px,86vw)`）⇒ 两侧各空 ~40px；用户量到 36px，
 *   差额来自"纵向滚动条占宽后 86vw 变小"。现在窗口宽 = 卡片宽，两侧零留白。
 * ★ **高度只是初始值**：控制器/扫描节点/AiAgent 缺失时各多一行失败提示，会把卡片撑高；
 *   上一版定死 560 ⇒ 出纵向滚动条。现在由渲染层用 ResizeObserver 实测卡片高度，
 *   经 `window:boot-height` 回传，本文件据此 setSize ⇒ 窗口始终与卡片等高。
 */
const BOOT_SIZE = { width: 440, height: 620 };
/** 紧凑阶段允许的最小尺寸（比卡片略小，留出误操作余量） */
const BOOT_MIN_SIZE = { width: 360, height: 320 };
/** 紧凑布局最长持续时间（到点强制还原，见上文兜底说明） */
const BOOT_LAYOUT_MAX_MS = 30000;
let bootLayoutTimer: any = null;
/** 是否处于启动画面紧凑布局（`window:boot-height` 只在该阶段生效，防止页面里误调改主窗口尺寸） */
let bootLayoutActive = false;
/** 渲染层实测到的启动画面高度（**进紧凑布局前就收到也先记住**，避免先闪一帧默认高度） */
let bootHeightMeasured = 0;

/**
 * 把"窗口高 = 卡片高"应用下去（幂等）。
 *
 * ★ 必须先 `setResizable(true)`：Windows 上对**不可缩放**窗口调 `setSize` 可能被忽略
 * （窗口一旦被锁死，自适应高度就会静默失效）；改完再锁回去，用户依旧拖不大。
 * 顺序仍是"先降最小尺寸、再 setSize"（minHeight 钳制与 minWidth 同理，见本节顶部）。
 */
function applyBootHeight(height: number): void {
    mainWindow.setResizable(true);
    mainWindow.setMinimumSize(BOOT_MIN_SIZE.width, BOOT_MIN_SIZE.height);
    mainWindow.setSize(BOOT_SIZE.width, height);
    mainWindow.center();
    mainWindow.setResizable(false);
}

/**
 * 渲染层实测卡片高度 → 窗口等高（2026-10-08 用户反馈：失败行撑高卡片后出现纵向滚动条）。
 * 只在紧凑布局阶段生效；未进入时先把值记住，`enterBootLayout` 会用它，避免先闪一帧默认高度。
 */
function setBootHeight(height: number): void {
    try {
        if (!mainWindow || mainWindow.isDestroyed()) return;
        if (!Number.isFinite(height)) return;
        const h = Math.max(BOOT_MIN_SIZE.height, Math.round(height));
        bootHeightMeasured = h;
        if (!bootLayoutActive) return; // 还没进紧凑布局：先记住，enterBootLayout 会用
        applyBootHeight(h);
    } catch (e: any) {
        console.warn('[windowManager] 应用启动画面高度失败:', e && e.message);
    }
}

/** 进入启动画面紧凑布局（幂等；窗口不可用时静默跳过） */
function enterBootLayout(): void {
    try {
        if (!mainWindow || mainWindow.isDestroyed()) return;
        bootLayoutActive = true;
        // 顺序要紧：先降最小尺寸 / 先改尺寸，再加"不可缩放"限制
        mainWindow.setMinimumSize(BOOT_MIN_SIZE.width, BOOT_MIN_SIZE.height);
        mainWindow.setSize(BOOT_SIZE.width, bootHeightMeasured || BOOT_SIZE.height);
        mainWindow.center();
        mainWindow.setResizable(false);
        if (typeof mainWindow.setMaximizable === 'function') mainWindow.setMaximizable(false);
        if (bootLayoutTimer) clearTimeout(bootLayoutTimer);
        bootLayoutTimer = setTimeout(() => {
            console.warn('[windowManager] 启动画面布局超时未还原，强制还原主界面布局');
            exitBootLayout();
        }, BOOT_LAYOUT_MAX_MS);
    } catch (e: any) {
        console.warn('[windowManager] 进入启动画面布局失败:', e && e.message);
    }
}

/** 还原主界面布局（启动画面结束后由渲染层请求；幂等） */
function exitBootLayout(): void {
    try {
        // 先退出紧凑态：此后渲染层再报高度也不会动主窗口（启动画面已结束）
        bootLayoutActive = false;
        bootHeightMeasured = 0;
        if (bootLayoutTimer) {
            clearTimeout(bootLayoutTimer);
            bootLayoutTimer = null;
        }
        if (!mainWindow || mainWindow.isDestroyed()) return;
        mainWindow.setResizable(true);
        if (typeof mainWindow.setMaximizable === 'function') mainWindow.setMaximizable(true);
        mainWindow.setMinimumSize(MAIN_MIN_SIZE.width, MAIN_MIN_SIZE.height);
        mainWindow.setSize(MAIN_SIZE.width, MAIN_SIZE.height);
        mainWindow.center();
    } catch (e: any) {
        console.warn('[windowManager] 还原主界面布局失败:', e && e.message);
    }
}

/**
 * 创建主窗口
 * @param {string} preloadPath  preload.js 绝对路径
 * @param {string} indexPath    index.html 绝对路径
 * @returns {BrowserWindow}
 */
function createMainWindow(preloadPath: string, indexPath: string): any {
    console.log("indexPath =", indexPath);
    console.log("typeof =", typeof indexPath);

    // 无边框窗口（2026-09-24）：Win/Linux 自绘标题栏；macOS 用 hiddenInset 保留原生红绿灯。
    const winOptions: any = {
        width: MAIN_SIZE.width,
        height: MAIN_SIZE.height,
        // 无边框后最小尺寸要自己兜住：太小会让自绘标题栏的菜单与按钮重叠
        minWidth: MAIN_MIN_SIZE.width,
        minHeight: MAIN_MIN_SIZE.height,
        icon: nodePath.join(__dirname, '../src/img/icon2.png'),
        // 首帧未画出前先不显示，避免启动时白屏一闪（无边框窗口尤其明显）
        show: false,
        // 与主界面底色一致，进一步减少视觉跳变
        backgroundColor: '#f8f9fa',
        // frame:false 之后仍可缩放（Electron 保留隐形边框拖拽区，thickFrame 默认 true）
        frame: false,
        webPreferences: {
            preload: preloadPath,
            contextIsolation: true,
            sandbox: false,
            webSecurity: false,
        },
    };
    if (IS_MAC) {
        // macOS：隐藏标题栏但**保留原生红绿灯**；菜单栏仍是系统菜单栏（渲染层不再画一遍菜单）
        winOptions.titleBarStyle = 'hiddenInset';
        // 红绿灯纵坐标与 40px 自绘标题栏（前端 --titlebar-height）垂直居中
        winOptions.trafficLightPosition = { x: 14, y: 13 };
    }

    mainWindow = new BrowserWindow(winOptions);

    // 显示时机改由**渲染层驱动**（2026-10-04 用户需求）：主窗口在启动进度画面/合规同意层
    // 就绪前不显示，渲染层在"同意完成且进度结束"时经 window:show 请求显示。
    // 兜底：若渲染层异常（20 秒都没请求显示），强制显示，宁可看到白屏也不让人以为程序没起来。
    mainWindow.once('ready-to-show', () => {
        // 不再自动显示——显示权交给渲染层（window:show）
    });
    setTimeout(() => {
        if (mainWindow && !mainWindow.isDestroyed() && !mainWindow.isVisible()) {
            console.warn('[windowManager] 渲染层迟迟未请求显示（20s 兜底），强制显示窗口');
            mainWindow.show();
        }
    }, 20000);

    // 窗口被系统改变状态（最大化/还原/全屏）时下推给渲染层，避免按钮图标与实际不符
    attachWindowState(mainWindow);



    // 开发者工具（2026-10-04 只允许开发态；2026-10-09 与「开发者模式」开关对齐）
    //
    // 规则：
    //   · 开发态（pnpm dev / 未打包）：**默认自动打开** —— 用户要求"开发模式才弹 F12 那个窗口"；
    //   · 但用户若已在「设置 > 运行配置 > 开发者模式」里显式关掉过（本机有
    //     `DeveloperModeUserSet` 标记），这里就**不抢先打开** —— 否则会出现
    //     "窗口刚弹出、随即被渲染层按配置关掉"的闪烁；
    //   · 打包态一律不打开：要不要显示完全由那个开关决定（渲染层挂载后按配置应用，
    //     见 ScanSetting.vue 的 applyDeveloperMode）。
    if (!app.isPackaged && !getYamlRaw('DeveloperModeUserSet')) {
        mainWindow.webContents.openDevTools();
    }

   // mainWindow.loadFile(indexPath);
    // 窗口尺寸变化通知渲染进程
    mainWindow.on('resize', () => {
        const [width, height]: number[] = mainWindow!.getSize();
        sendToWindow(mainWindow, 'window-resize', { width, height });
    });



    mainWindow.webContents.on('did-finish-load', () => {
        const { width, height } = mainWindow!.getBounds();
        sendToWindow(mainWindow, 'window-resize', { width, height });
        // 自绘菜单需要菜单树：buildMenu() 早于页面加载完成时先把树缓存住（渲染层挂载时也会主动拉一次），
        // 这里再推一次保证必然到达。
        syncMenuToRenderer();
    });


    // 最小化到系统托盘（2026-09-17）：拦掉原生最小化 → 隐藏窗口 + 托盘图标，
    // 用户可从托盘恢复或退出（托盘不可用时自动退化为普通最小化，见 trayManager）。
    mainWindow.on('minimize', (event: any) => {
        event.preventDefault();
        minimizeToTray(() => mainWindow);
    });


    // 快捷键：Ctrl+Shift+I 切换开发者工具
    globalShortcut.register('Control+Shift+I', () => {
        const win: any = BrowserWindow.getFocusedWindow();
        if (win) win.webContents.toggleDevTools();
    });

    return mainWindow;
}

/** 返回主窗口引用 */
function getMainWindow(): any { return mainWindow; }

/**
 * 切换语言并重建菜单
 * @param {string} val  语言代码，如 'cn' / 'en'
 */
function languageEdit(val: string): void {
    // 2026-09-22：改走 **MainGui** 通道（原为 ProcessedTraffic）。原因：v2 的通道白名单里
    // **gui 角色只允许 MainGui**，ProcessedTraffic 上的指令会被 `Ctl.TcpSec-21 通道越权已拦截`
    // 静默丢弃 —— 语言根本到不了控制器与各节点（见 CLAUDE.md 未完成第 23 条 / 3.266）。
    // 控制器侧 dispatch/TcpGuiData.go 已加同名分支，并显式广播给全部在线扫描节点与 AiAgent。
    TcpSendMain("MainGui", "ChangeLanguage", "scan", "", val);
    const langConfig = loadLanguage(val);
    setLanguageConfig(langConfig, val);
    // 语言持久化（2026-09-17 修复）：此前只写 GuiConfig/config.json，而**所有读取方都读
    // GuiConfig/config.yaml 的 config.language**（主进程菜单/托盘、许可窗口、渲染层启动对齐）
    // → 切完语言重启就回到中文。现两个文件都写：yaml 为权威来源，json 保留兼容老版本。
    updateConfig('language', val);
    setYaml('config.language', val);
    // 已同步标记（2026-09-25）：指令已实时下发，标记跟着更新 —— 下次启动
    // syncLanguageToController 发现 language === languageSynced 就不再重复补发，
    // 控制器也就不会每次 GUI 启动都打一条「语言包已切换」日志（见该函数注释）。
    setYaml('config.languageSynced', val);
    buildMenu();
    // 托盘菜单/提示也要跟随软件语言（2026-09-17）
    refreshTrayMenu();
}

/**
 * 把**持久化的界面语言**同步给控制器（2026-09-18；2026-09-25 加「已同步」标记，见下）。
 *
 * 为什么需要它：`languageEdit` 只在"用户点菜单切语言"时通知控制器，于是有一种漏网情形——
 * 用户在控制器未运行时切了语言（或先改的 config.yaml），随后只启动控制器：控制器读它自己的
 * `CtlConfig/CtlConfig.yaml` 里那份**陈旧**的 Language，日志语言与界面语言不一致。
 * 启动时补发一次即可让两侧始终一致。
 *
 * 只在语言与已同步标记不一致时才补发（2026-09-25，用户需求）：此前每次启动都无条件补发，
 * 控制器即使语言没变也照切换照打日志（`Ctl.ChangeLanguage-04`），表现为"GUI 每次启动控制器
 * 都打印语言包已切换"。现在补发只剩两类场景：① 首次启动（无标记，恰是系统语言识别后的一次
 * 定版）；② config.language 被绕过 GUI 手工修改。标记存 `config.languageSynced`，
 * 与 `languageDetected` 同理**必须用 getYamlRaw 判读**——getYaml 会把缺失键连默认值一起写回，
 * "是否存在"的语义就没了。用户手动切语言由 languageEdit 实时下发并同步更新标记。
 *
 * 已知取舍：切语言瞬间控制器不在线、且之后控制器一直没上线、GUI 又退出——那条指令丢失而
 * 标记已写，控制器会保持它自己配置里那份语言（只是与 GUI 不一致，GUI 里再切一次即纠正）。
 *
 * 时序安全：`TcpClient.send` 在未连接时**入队**、连接成功后 `_flushQueue()` 补发，
 * 故这里不必等待连接就绪，直接调用即可（与 GetDefConfig 同一机制）。
 */
function syncLanguageToController(): void {
    const lang: string = getYaml('config.language', 'cn') || 'cn';
    const synced: string | undefined = getYamlRaw('config.languageSynced');
    if (synced === lang) return; // 语言没变：不打扰控制器（避免每次启动都触发「语言包已切换」）
    // 同 languageEdit：必须走 MainGui 通道，否则被 v2 通道白名单拦掉（2026-09-22）
    TcpSendMain('MainGui', 'ChangeLanguage', 'scan', '', lang);
    setYaml('config.languageSynced', lang);
    console.log('[windowManager] 已向控制器同步界面语言:', lang);
}

/**
 * ：接收 main.ts 传进来的 tcpClient 实例并存下来
 */
function RegWindowManagerTcp(tcpClient: any) {
    // 将传入的实例赋值给当前文件的局部变量，完成“依赖注入”
    activeTcpClient = tcpClient;
    console.log('[windowManager] TCP 客户端实例注册成功');
    // 实例就绪后立即对齐控制器日志语言（见 syncLanguageToController 注释）
    syncLanguageToController();
}

/** 创建/刷新应用菜单 */
function buildMenu(): void {
    if (!mainWindow) return;

    // 2026-09-17：删掉「项目管理」（含 打开项目/保存项目）——项目概念已废弃；
    // 「关于」菜单改为三段：软件语言 → 开源许可清单 → 退出（中间加分隔线）。
    // 2026-09-24：最上方再插入「关于 TestSecScan」（弹窗），见下方注释。
    //
    // 每个**可点击项**都必须带稳定 `id`（2026-09-24 自绘标题栏）：渲染层自绘的菜单项点下后，
    // 只回传这个 id（menu:invoke），由 invokeMenuItem() 回查本模板构建出的 MenuItem 并调用
    // **同一个 click 处理函数** —— 菜单逻辑仍然只有这一份，没有"原生菜单 + 自绘菜单两套实现"。
    // 分隔线不需要 id。
    const template: Electron.MenuItemConstructorOptions[] = [
        {
            // 根菜单「关于」也必须带 id —— 渲染层拿它当"当前展开项"的比较键，
            // 漏掉会导致序列化出 `id: ''`，与"全部收起"的初值相等 →
            // 下拉开机即展开、且 closeMenus() 设成空串反而保持展开（2026-09-24 真实事故，见 CLAUDE.md 3.297）。
            // serializeMenu 现在另有 `auto.item.*` 兜底，但**根菜单的 id 仍必须显式写**：
            // 兜底 id 会随索引变化，且渲染层"当前语言打勾"等约定依赖显式 id。
            id: 'menu.about',
            label: t('MainGui.About', '关于'),
            submenu: [
                {
                    // 关于（2026-09-24 用户需求）：展示官方网址、各端版本号（当前统一 1.0.0）、
                    // 隐私政策/用户协议链接与一段产品简介。
                    //
                    // 为什么只发一个事件、弹窗放在**渲染层**（src/components/AboutDialog.vue）：
                    // 这里全是需要跟随界面语言实时切换的文案。若像「开源许可清单」那样开独立静态窗口，
                    // 就要在 HTML 里再维护一份中英文案（英文模式漏翻即回落中文，见 AGENTS.md 四端语言包约定）。
                    // 走渲染层弹窗则直接用 $t()，语言包一改即生效，`languageEdit` 也不需要额外通知它。
                    id: 'menu.about_app',
                    label: t('MainGui.About_TestSecScan', '关于 TestSecScan'),
                    click: () => {
                        if (!mainWindow) return;
                        sendToWindow(mainWindow, 'show-about');
                    },
                },
                {
                    // 帮助（2026-10-20）：重新打开首次使用指引（渲染层蒙层向导）。
                    // 首次自动弹过后不再自动出现；用户随时可从「关于 → 帮助」重看。
                    // 与「关于」同一权限边界：主进程只发事件，界面由渲染层打开。
                    id: 'menu.help_guide',
                    label: t('MainGui.Help', '帮助'),
                    click: () => {
                        if (!mainWindow) return;
                        sendToWindow(mainWindow, 'show-onboarding-guide');
                    },
                },
                {
                    // 检查更新（2026-09-25）：只负责把用户带到「软件升级」面板（渲染层 tab 15），
                    // **不在主进程里直接发请求**。理由：检查/下载/应用是长流程且要展示进度与失败原因，
                    // 全在渲染层面板里做（与「关于」同样的权限边界：主进程只发事件，界面归渲染层）。
                    id: 'menu.check_update',
                    label: t('Update.Menu.Check', '检查更新'),
                    click: () => {
                        if (!mainWindow) return;
                        sendToWindow(mainWindow, 'show-update-check');
                    },
                },
                {
                    id: 'menu.language',
                    label: t('MainGui.Software_Language', '软件语言'),
                    // 语言列表**动态发现**（2026-09-17）：扫描 GuiConfig/language/*.json——
                    // 想加韩文/日文/俄文/德文只需放入对应语言文件（如 ja.json），菜单自动出现、代码零改动；
                    // 每项显示该语言自己的写法（中文 / English / 日本語 / 한국어 / Русский / Deutsch）。
                    submenu: listLanguages().map((lang: { code: string; label: string }) => ({
                        // id 里带语言代码：渲染层据此给"当前语言"打勾（无需额外下发选中态）
                        id: `menu.language.${lang.code}`,
                        label: lang.label,
                        type: 'normal' as const,
                        click: () => {
                            // 兼容旧配置：优先取用户为该项目配置过的代码，缺省用发现到的代码
                            const configured: string = getYaml(`config.SoftwareLanguage.${lang.code}`, lang.code);
                            const code: string = configured || lang.code;
                            languageEdit(code);
                            sendToWindow(mainWindow, 'change-language', code);
                        },
                    })),
                },
                {
                    // 开源许可清单（2026-09-17）：覆盖前端/控制器/扫描节点/AiAgent/漏洞服务的全部第三方组件，
                    // 数据由构建期脚本生成（scripts/gen-licenses.mjs → html/licenses.data.js）
                    id: 'menu.licenses',
                    label: t('MainGui.Open_Source_Licenses', '开源许可清单'),
                    click: () => {
                        // 按当前软件语言打开（页面内文案随之切换）
                        const lang: string = getYaml('config.language', 'cn') || 'cn';
                        openLicenseWindow(lang);
                    },
                },
                { type: 'separator' },
                {
                    // 退出（2026-09-17）：原来挂在「项目管理」下，随该菜单删除迁到这里
                    id: 'menu.quit',
                    label: t('MainGui.Exit_App', '退出'),
                    click: () => app.quit(),
                },
            ],
        },
    ];

    appMenu = Menu.buildFromTemplate(template);
    Menu.setApplicationMenu(appMenu);
    // 菜单重建（含**切语言**时）要同步给自绘标题栏，否则标题栏里还是旧语言的文案
    syncMenuToRenderer();
}

/**
 * 菜单项序列化：原生 MenuItem 树 → 渲染层可绘制的纯数据树。
 *
 * · `label` 是**已按当前界面语言解析好**的字符串（菜单模板里就是 `t(key, 中文兜底)`），
 *   所以渲染层直接原样显示即可，不需要、也不应该再维护一份菜单文案语言表；
 * · 只透出渲染层真正需要的字段，不透传 MenuItem 实例（跨进程序列化不了，也会把 click 函数泄出去）；
 * · 递归到底，但当前菜单只有两层（关于 → 各子项 → 语言列表），渲染层 UI 也只画两层，
 *   故 `tests/titleBar.test.ts` 里钉住"树深 ≤ 2"——将来有人加深层菜单时会立刻失败，提示同步改 UI。
 * · **id 必须非空**（2026-09-24 事故修正）：
 *   渲染层用 id 当"当前展开项"的比较键，而"全部收起"曾用空串表示 → 漏 id 的项（当时的根菜单
 *   「关于」）序列化出 `id: ''` → `'' === ''` 恒真 → 该菜单**开机即展开、怎么点都收不起来**。
 *   现在两层防线：① 下面给缺失 id 的项自动补稳定 id；② 渲染层收起态改用 `null` 且空 key 兜索引路径。
 */
function serializeMenu(items: any[], prefix = ''): any[] {
    const out: any[] = [];
    const list: any[] = Array.isArray(items) ? items : [];
    list.forEach((it: any, i: number) => {
        if (!it) return;
        // 索引路径：既用于自动 id，也用于分隔线（分隔线没有 id 也不可点击）
        const path = prefix ? `${prefix}.${i}` : String(i);
        if (it.type === 'separator') {
            out.push({ id: `auto.sep.${path}`, type: 'separator', label: '' });
            return;
        }
        const node: any = {
            id: it.id || `auto.item.${path}`,
            type: it.submenu ? 'submenu' : 'normal',
            label: it.label,
            enabled: it.enabled !== false,
        };
        if (it.submenu) node.children = serializeMenu(it.submenu.items, path);
        out.push(node);
    });
    return out;
}

/** 当前菜单树（供 menu:get-tree 与主动下发共用） */
function menuTree(): any[] {
    if (!appMenu) return [];
    return serializeMenu(appMenu.items);
}

/** 下发菜单树给渲染层（窗口/内容未就绪时静默跳过，渲染层挂载时会再主动拉一次） */
function syncMenuToRenderer(): void {
    try {
        if (!mainWindow || mainWindow.isDestroyed()) return;
        const wc = mainWindow.webContents;
        if (!wc || wc.isDestroyed()) return;
        wc.send('menu:tree', menuTree());
    } catch (err: any) {
        console.warn('[windowManager] 下发菜单树失败:', err?.message || err);
    }
}

/**
 * 按 id 执行菜单项（自绘菜单的唯一执行入口）。
 *
 * 调用的是**原生菜单构建时注册的同一个 click 函数**，故行为与点原生菜单完全一致
 * （包括切语言、打开许可窗口、退出等既有副作用）。处理函数都不使用入参，故这里传最小占位实参即可。
 */
function invokeMenuItem(id: string): boolean {
    if (!appMenu || !id) return false;
    const find = (items: any[]): any => {
        for (const it of items || []) {
            if (!it) continue;
            if (it.id === id) return it;
            if (it.submenu) {
                const hit = find(it.submenu.items);
                if (hit) return hit;
            }
        }
        return null;
    };
    const item = find(appMenu.items);
    if (!item || typeof item.click !== 'function') {
        console.warn('[windowManager] 菜单项不存在或不可点击:', id);
        return false;
    }
    item.click(item, mainWindow, {});
    return true;
}

/**
 * 注册自绘菜单用到的两个通道：
 *   menu:get-tree  invoke：渲染层挂载时主动拉一次（避免"主进程先下发、渲染层还没监听"的丢消息）
 *   menu:invoke    invoke：点击自绘菜单项 → 按 id 执行原生菜单的同一处理函数
 */
function registerMenuIpc(): void {
    ipcMain.handle('menu:get-tree', () => menuTree());
    ipcMain.handle('menu:invoke', (_evt: any, id: any) => invokeMenuItem(String(id || '')));
}

module.exports = {
    createMainWindow,
    getMainWindow,
    buildMenu,
    RegWindowManagerTcp,
    registerMenuIpc,
    // 启动画面紧凑布局（2026-10-08）：windowControls 的 IPC 通道转调它们
    enterBootLayout,
    exitBootLayout,
    // 启动画面高度自适应（2026-10-08 二次修正）：渲染层实测卡片高度 → 窗口等高
    setBootHeight,
    // 导出给测试/排障：序列化结果与按 id 派发
    menuTree,
    invokeMenuItem,
};