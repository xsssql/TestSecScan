/**
 * 文件路径 /electron/eleMain/trayManager.ts
 * 系统托盘（2026-09-17 新增）
 *
 * 需求：「GUI 最小化的时候支持托盘图标」——最小化后窗口收进系统托盘（不在任务栏留条目），
 * 托盘图标可恢复窗口、可直接退出；避免用户最小化后"程序不见了"。
 *
 * 行为约定：
 *   - **懒创建**：首次最小化时才创建托盘图标（不最小化就不占用户托盘区）；
 *   - 最小化 → `hide()` 隐藏窗口 + 创建/显示托盘；
 *   - 托盘**左键单击/双击** → 恢复并聚焦主窗口；
 *   - 托盘右键菜单：显示主界面 / 退出（退出走 `app.quit()`，与「关于 → 退出」同一路径）；
 *   - 语言切换后调用 `refreshTrayMenu()` 让托盘菜单跟随软件语言；
 *   - 退出前调用 `destroyTray()`（main.ts 的 before-quit），避免托盘图标残留。
 *
 * 图标：Windows 用多尺寸 `icon2.ico`（16/24/32/…/256，托盘最清晰）；
 * 其它平台用 `icon2.png` 并缩放到 16px（Electron 托盘在小尺寸下才不会糊）。
 */

'use strict';

import { app, Menu, Tray, nativeImage } from 'electron';

const nodePath: typeof import('path') = require('path');
const { t } = require('./configManager');

/** 托盘单例（懒创建） */
let tray: Tray | null = null;
/** 主窗口取值函数（首次创建托盘时注入；刷新菜单复用它） */
let mainWindowGetter: (() => any) | null = null;
/** 是否已经提示过"已最小化到托盘"（每次运行只提示一次，避免打扰） */
let minimizeHintShown: boolean = false;

/** 取托盘图标：Windows 用 ico 多尺寸，其它平台把 png 缩到 16px */
function trayIcon(): any {
    if (process.platform === 'win32') {
        const img = nativeImage.createFromPath(nodePath.join(__dirname, '../src/img/icon2.ico'));
        if (!img.isEmpty()) return img;
    }
    const img = nativeImage.createFromPath(nodePath.join(__dirname, '../src/img/icon2.png'));
    if (img.isEmpty()) return img;
    return img.resize({ width: 16, height: 16 });
}

/** 托盘菜单/提示文案（跟随软件语言，语言切换后由 refreshTrayMenu 重建） */
function trayLabels() {
    return {
        show: t('MainGui.Tray_Show', '显示主界面'),
        exit: t('MainGui.Exit_App', '退出'),
        tip: t('MainGui.Tray_Tooltip', 'TestSecScan（已最小化到托盘，点击恢复）'),
        hintTitle: t('MainGui.Tray_App_Name', 'TestSecScan'),
        hintBody: t('MainGui.Tray_Minimized_Hint', '已最小化到系统托盘，双击托盘图标可恢复窗口。'),
    };
}

/**
 * 恢复主窗口（托盘点击 / 菜单「显示主界面」）
 * @param getMainWindow 主窗口取值函数（由 main.ts 注入，避免循环依赖）
 */
function restoreMainWindow(getMainWindow: () => any): boolean {
    const win: any = getMainWindow && getMainWindow();
    if (!win || win.isDestroyed()) return false;
    if (win.isMinimized()) win.restore();
    win.show();
    win.focus();
    return true;
}

/** 用当前语言重建托盘菜单（getter 已注入） */
function applyTrayMenu(): void {
    if (!tray || tray.isDestroyed() || !mainWindowGetter) return;
    const labels = trayLabels();
    const getter = mainWindowGetter;
    tray.setToolTip(labels.tip);
    tray.setContextMenu(Menu.buildFromTemplate([
        { label: labels.show, click: () => { restoreMainWindow(getter); } },
        { type: 'separator' },
        { label: labels.exit, click: () => { app.quit(); } },
    ] as Electron.MenuItemConstructorOptions[]));
}

/**
 * 创建（或复用）托盘图标
 * @param getMainWindow 主窗口取值函数
 */
function ensureTray(getMainWindow: () => any): Tray | null {
    if (getMainWindow) mainWindowGetter = getMainWindow;
    if (tray && !tray.isDestroyed()) return tray;

    const icon = trayIcon();
    if (icon.isEmpty()) {
        // 图标缺失不是致命问题：只记日志，最小化退化为普通最小化
        console.warn('[tray] 托盘图标加载失败，跳过托盘创建');
        return null;
    }

    try {
        tray = new Tray(icon);
    } catch (e: any) {
        console.warn('[tray] 托盘创建失败:', e && e.message);
        return null;
    }

    applyTrayMenu();
    // 左键单击（Windows/Linux）与双击都恢复窗口；macOS 单击默认弹菜单，不覆盖该行为
    tray.on('click', () => { restoreMainWindow(mainWindowGetter || (() => null)); });
    tray.on('double-click', () => { restoreMainWindow(mainWindowGetter || (() => null)); });

    return tray;
}

/**
 * 最小化到托盘：隐藏主窗口并确保托盘就位
 * @param getMainWindow 主窗口取值函数
 */
function minimizeToTray(getMainWindow: () => any): void {
    const win: any = getMainWindow && getMainWindow();
    const created = ensureTray(getMainWindow);
    if (!created) {
        // 托盘不可用（图标缺失/环境不支持）时退化为普通最小化，绝不把窗口"藏没"
        if (win && !win.isDestroyed()) win.minimize();
        console.warn('[tray] 托盘不可用，已退化为普通最小化');
        return;
    }
    if (win && !win.isDestroyed()) win.hide();
    console.log('[tray] 主窗口已最小化到系统托盘');

    // 首次提示（仅 Windows 支持 displayBalloon；其它平台跳过）
    if (!minimizeHintShown) {
        minimizeHintShown = true;
        const labels = trayLabels();
        try {
            if (process.platform === 'win32' && typeof (created as any).displayBalloon === 'function') {
                (created as any).displayBalloon({ title: labels.hintTitle, content: labels.hintBody });
            }
        } catch (e: any) {
            console.warn('[tray] 气泡提示失败:', e && e.message);
        }
    }
}

/** 语言切换后刷新托盘菜单/提示文案（托盘未创建时无需处理） */
function refreshTrayMenu(): void {
    applyTrayMenu();
}

/** 销毁托盘（退出前调用，避免残留图标） */
function destroyTray(): void {
    if (tray && !tray.isDestroyed()) {
        tray.destroy();
    }
    tray = null;
}

module.exports = { ensureTray, minimizeToTray, restoreMainWindow, refreshTrayMenu, destroyTray };
