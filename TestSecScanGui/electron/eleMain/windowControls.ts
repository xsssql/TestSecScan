/**
 * 文件路径 /electron/eleMain/windowControls.ts
 * 自绘标题栏的窗口控制 IPC（2026-09-24 新增，用户需求）
 *
 * 背景：主窗口由**原生边框**改为**无边框**（见 windowManager.createMainWindow 的 frame:false），
 * 原生标题栏、菜单栏、最小化/最大化/关闭按钮全部消失，改由渲染层 `src/components/TitleBar.vue`
 * 绘制。渲染层的按钮必须把动作交回主进程执行（只有主进程能操作 BrowserWindow），本模块就是这条通道：
 *
 *   window:minimize         渲染层「最小化」→ win.minimize()
 *                           **注意**：仍会走 windowManager 里既有的 `minimize` 事件钩子
 *                           （preventDefault + 最小化到系统托盘），与本改动前的行为完全一致。
 *   window:toggle-maximize  渲染层「最大化 / 还原」→ maximize() / unmaximize()
 *   window:close            渲染层「关闭」→ win.close()
 *   window:state            invoke：取当前状态（是否 mac、是否已最大化），渲染层首帧对齐用
 *   window:state（下行）     最大化/还原/全屏切换时主动推给渲染层，按钮图标随之切换
 *   window:boot-compact     启动画面：窗口缩到加载卡片尺寸（显示窗口前调用）
 *   window:boot-height      启动画面：渲染层实测卡片高度回传 → 窗口等高（不裁剪、不出纵向滚动条）
 *   window:boot-finished    启动画面结束：还原主界面布局
 *                           ★ 三者都只做转调，**尺寸数字只存在于 windowManager**（唯一来源）
 *
 * 为什么不把「最大化」做成渲染层自己记一个布尔量：窗口状态也可能被系统改（双击标题栏、
 * Win+↑、贴靠、任务栏右键），只在渲染层记状态必然出现"图标与实际不符"。故所有状态一律
 * 以主进程 `win.isMaximized()` 为准，事件驱动下推。
 *
 * 平台差异（重要）：
 *   · Win/Linux：`frame:false`，三个按钮由渲染层绘制（本模块全部生效）；
 *   · macOS：保留 `titleBarStyle:'hiddenInset'` 的**原生红绿灯**，渲染层不画这三个按钮
 *     （`hasCustomFrame:false`），但 minimize/toggle/close 通道仍保留可用（接入方无须分支）。
 */

'use strict';

import { app, BrowserWindow, ipcMain } from 'electron';

/** macOS 判定（渲染层据此隐藏自绘菜单与窗口按钮） */
const IS_MAC: boolean = process.platform === 'darwin';

/** 窗口控制状态（渲染层 `TitleBar.vue` 的唯一状态来源） */
interface WindowState {
    /** 'win32' | 'darwin' | 'linux' */
    platform: string;
    /** 是否 macOS（沿用原生红绿灯 + 系统菜单栏） */
    isMac: boolean;
    /** 是否已最大化（按钮图标在「最大化 / 还原」间切换） */
    isMaximized: boolean;
    /** 是否全屏（全屏下自绘标题栏会随内容一起被隐藏，渲染层可据此收窄/隐藏） */
    isFullScreen: boolean;
    /** 标题栏是否由渲染层绘制（false = macOS 原生） */
    hasCustomFrame: boolean;
}

/** 取窗口当前状态；窗口不可用时返回安全默认值（绝不抛，IPC 回调抛异常会让渲染层 invoke 挂住） */
function windowStateOf(win: any): WindowState {
    const alive: boolean = !!(win && !win.isDestroyed && !win.isDestroyed());
    return {
        platform: process.platform,
        isMac: IS_MAC,
        isMaximized: alive && typeof win.isMaximized === 'function' ? !!win.isMaximized() : false,
        isFullScreen: alive && typeof win.isFullScreen === 'function' ? !!win.isFullScreen() : false,
        hasCustomFrame: !IS_MAC,
    };
}

/** 把状态推给渲染层（窗口/内容未就绪时静默跳过） */
function pushWindowState(win: any): void {
    try {
        if (!win || win.isDestroyed()) return;
        const wc = win.webContents;
        if (!wc || wc.isDestroyed()) return;
        wc.send('window:state', windowStateOf(win));
    } catch (err: any) {
        console.warn('[windowControls] 推送窗口状态失败:', err?.message || err);
    }
}

/**
 * 挂监听：窗口状态被系统改变时主动下推。
 *
 * `restore` 也要挂：Windows 上从最小化恢复、以及部分 WM 下 unmaximize 只发 restore，
 * 漏挂会让按钮图标停在"还原"上（图标与实际相反的经典表现）。
 */
function attachWindowState(win: any): void {
    if (!win) return;
    for (const ev of ['maximize', 'unmaximize', 'restore', 'enter-full-screen', 'leave-full-screen']) {
        win.on(ev, () => pushWindowState(win));
    }
}

/**
 * 注册窗口控制通道。
 * @param getWin 取主窗口的 getter（**不能传窗口实例**：窗口可能被关闭重建，实例会失效）
 * @param hooks  窗口几何钩子（2026-10-08 启动画面紧凑布局）：几何常量与"创建窗口时用的
 *               尺寸"都在 windowManager（窗口几何的唯一负责人），本模块只管把 IPC 转过去，
 *               不重复写一套尺寸数字——两处写死必然会漂移。
 */
function registerWindowControls(
    getWin: () => any,
    hooks?: {
        enterBootLayout?: () => void
        exitBootLayout?: () => void
        /** 启动画面高度自适应（2026-10-08 二次修正）：渲染层实测卡片高度回传，主进程把窗口调成等高 */
        setBootHeight?: (height: number) => void
    },
): void {
    const withWin = (name: string, fn: (win: any) => void) => {
        ipcMain.on(name, () => {
            const win: any = getWin();
            if (!win || win.isDestroyed()) return;
            try {
                fn(win);
            } catch (err: any) {
                console.warn(`[windowControls] ${name} 执行失败:`, err?.message || err);
            }
        });
    };

    // 最小化 → 既有 minimize 事件钩子会把它转成"最小化到系统托盘"（不重复实现）
    withWin('window:minimize', (win) => win.minimize());
    withWin('window:toggle-maximize', (win) => {
        if (win.isMaximized()) win.unmaximize();
        else win.maximize();
    });
    withWin('window:close', (win) => win.close());

    // 渲染层请求显示窗口（2026-10-04）：主窗口在"启动进度/合规同意"就绪前保持隐藏
    // （用户需求：进度条加载完再显示主窗口），由渲染层在合适时机主动请求显示
    withWin('window:show', (win) => {
        win.show();
        win.focus();
    });

    // 启动画面紧凑布局（2026-10-08 用户需求）：加载期间窗口与加载画面同尺寸，结束时还原。
    // 用 on 而不是 handle：渲染层是**通知**（不等结果），且这是纯主进程几何操作。
    ipcMain.on('window:boot-compact', () => {
        try {
            hooks?.enterBootLayout?.();
        } catch (err: any) {
            console.warn('[windowControls] window:boot-compact 执行失败:', err?.message || err);
        }
    });
    ipcMain.on('window:boot-finished', () => {
        try {
            hooks?.exitBootLayout?.();
        } catch (err: any) {
            console.warn('[windowControls] window:boot-finished 执行失败:', err?.message || err);
        }
    });
    // 启动画面高度自适应（2026-10-08 二次修正）：渲染层用 ResizeObserver 实测卡片高度回传。
    // 只转调，本文件**不出现任何尺寸数字**（窗口几何的唯一来源仍是 windowManager）。
    ipcMain.on('window:boot-height', (_evt: any, height: any) => {
        try {
            hooks?.setBootHeight?.(Number(height));
        } catch (err: any) {
            console.warn('[windowControls] window:boot-height 执行失败:', err?.message || err);
        }
    });

    // 真退出（2026-10-04）：首启合规同意层"不同意并退出"用——不能走 window:close，
    // 托盘常驻设计会把 close 变成隐藏到托盘；app.quit() 触发 before-quit → 三端随退
    ipcMain.handle('app:quit', () => {
        app.quit();
        return true;
    });

    ipcMain.handle('window:state', () => windowStateOf(getWin()));
}

module.exports = { registerWindowControls, attachWindowState, windowStateOf };
