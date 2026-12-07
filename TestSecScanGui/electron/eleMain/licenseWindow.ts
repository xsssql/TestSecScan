/**
 * 文件路径 /electron/eleMain/licenseWindow.ts
 * 开源许可清单窗口（2026-09-17 新增）
 *
 * 由「关于 → 开源许可清单」菜单打开（见 Windowmanager.buildMenu）。
 *
 * 为什么用**独立窗口 + 静态页面**而不是在渲染进程里做弹窗：
 *   1. 清单覆盖前端 / 控制器 / 扫描节点 / AiAgent / 漏洞服务，600+ 组件，独立窗口可长时间停留、
 *      不占用主界面布局，也不需要在 Vue 侧新增路由与状态；
 *   2. 数据在**构建期**生成（GuiConfig 之外的 html/licenses.data.js），静态页零外部依赖、离线可用；
 *   3. 与插件/主界面完全解耦 —— 许可页出问题不会影响主流程。
 */

'use strict';

import { BrowserWindow, nativeTheme } from 'electron';

const nodePath: typeof import('path') = require('path');

/** 单例：许可窗口（重复点击菜单时聚焦已有窗口，避免开一堆） */
let licenseWindow: any = null;

/**
 * 打开（或聚焦）开源许可清单窗口
 * @param lang 当前软件语言（'cn' | 'en'），用于页面内文案
 */
function openLicenseWindow(lang: string): any {
    if (licenseWindow && !licenseWindow.isDestroyed()) {
        licenseWindow.show();
        licenseWindow.focus();
        return licenseWindow;
    }

    // 静态页在项目 html/ 目录（electron-builder 的 files 白名单含 html/**）：
    //   dev：<GUI>/dist-electron/../html/licenses.html
    //   打包：<app.asar>/html/licenses.html
    const pagePath = nodePath.join(__dirname, '../html/licenses.html');

    licenseWindow = new BrowserWindow({
        width: 1040,
        height: 780,
        minWidth: 720,
        minHeight: 480,
        title: lang === 'en' ? 'Open Source License Notices' : '开源许可清单',
        icon: nodePath.join(__dirname, '../src/img/icon2.png'),
        autoHideMenuBar: true, // 许可页不需要应用菜单
        webPreferences: {
            // 纯静态展示页：不需要 preload/Node 能力（最小权限）
            contextIsolation: true,
            nodeIntegration: false,
            sandbox: true,
        },
    });

    // 语言/主题用查询参数传入（2026-09-27 起主题跟随主界面：页面读 ?theme= 初始化，
    // 之后 nativeTheme 变化由下方监听经 window.__setLicenseTheme 实时推送）
    licenseWindow.loadFile(pagePath, {
        query: {
            lang: lang === 'en' ? 'en' : 'cn',
            theme: nativeTheme.themeSource === 'dark' ? 'dark' : 'light',
        },
    });

    licenseWindow.on('closed', () => {
        licenseWindow = null;
    });

    return licenseWindow;
}

// nativeTheme 变化 → 已打开的许可窗口实时跟随（夜间模式切换不再需要重开窗口）。
// 窗口尚未加载完成时 executeJavaScript 可能失败，捕获后静默（下次变化会再推）。
nativeTheme.on('updated', () => {
    const mode = nativeTheme.themeSource === 'dark' ? 'dark' : 'light';
    if (licenseWindow && !licenseWindow.isDestroyed()) {
        licenseWindow.webContents.executeJavaScript(`window.__setLicenseTheme && window.__setLicenseTheme(${JSON.stringify(mode)})`)
            .catch(() => { /* 页面未就绪时忽略 */ });
    }
});

/** 关闭许可窗口（应用退出前调用，避免残留窗口阻止退出） */
function closeLicenseWindow(): void {
    if (licenseWindow && !licenseWindow.isDestroyed()) {
        licenseWindow.destroy();
    }
    licenseWindow = null;
}

module.exports = { openLicenseWindow, closeLicenseWindow };
