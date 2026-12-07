/**
 * 文件路径 ./eleMain/pathRegistry.ts
 * 运行路径注册表（GUI 侧）—— 2026-09-19 新增
 *
 * ============================================================================
 * 与 Go 侧 tcpsec/pathreg.go 同一份约定
 * ============================================================================
 * 各端启动时把自己的**绝对路径**写进同一份注册表，控制器据此把引导令牌直接写进各端配置
 * （不猜目录布局）。GUI 这一端必须也上报，否则控制器找不到 `GuiConfig/config.yaml`、
 * 新装时 GUI 拿不到令牌就连不上控制器。
 *
 * 注册表位置：**机器级用户配置目录**，四端同机天然共享，且跨系统都有确定位置：
 *   Windows `%APPDATA%`、macOS `~/Library/Application Support`、Linux `$XDG_CONFIG_HOME` 或 `~/.config`。
 * 放在这里而不是安装目录，是因为安装目录可能**只读**（macOS 的 .app 包内、Program Files、只读介质）。
 * 多实例可用环境变量 `TSS_REGISTRY` 覆盖（与 Go 侧一致）。
 *
 * 内容是**路径与标识，不含任何秘密**；令牌仍只落在各端自己的配置里。
 */
'use strict';

const fs: typeof import('fs') = require('fs');
const os: typeof import('os') = require('os');
const pathMod: typeof import('path') = require('path');

const REGISTRY_FILE: string = 'paths.json';

/** 取机器级用户配置目录（跨系统；与 Go 的 os.UserConfigDir 同口径）
 *
 * 导出理由：`components/release.ts` 的"安装根不可写 → 释放到用户配置目录"需要同一口径。
 * **不要**改用 Node 的 `os.UserConfigDir`——Node 的 os 模块没有这个 API
 * （2026-10-04 实测 `typeof require('os').UserConfigDir === 'undefined'`），写成
 * `os.UserConfigDir ? os.UserConfigDir() : ''` 会静默恒为空串，不可写 fallback 直接失效。 */
export function userConfigDir(): string {
    if (process.env.TSS_REGISTRY) return ''; // 显式覆盖时不参与
    if (process.platform === 'win32') {
        return process.env.APPDATA || pathMod.join(os.homedir(), 'AppData', 'Roaming');
    }
    if (process.platform === 'darwin') {
        return pathMod.join(os.homedir(), 'Library', 'Application Support');
    }
    return process.env.XDG_CONFIG_HOME || pathMod.join(os.homedir(), '.config');
}

/** 注册表文件路径（与 Go 侧 tcpsec.RegistryPath 一致：TSS_REGISTRY 优先） */
export function registryPath(): string {
    if (process.env.TSS_REGISTRY) return process.env.TSS_REGISTRY;
    return pathMod.join(userConfigDir(), 'TestSecScan', REGISTRY_FILE);
}

interface EndEntry {
    end: string;
    endDir: string;
    configPath: string;
    /** 本端自己解析出的部署根（2026-11-15）：控制器据此做多套部署隔离（只补写同 Root 的端） */
    root?: string;
    uuid?: string;
    updatedAt: string;
}

/**
 * 上报本端路径（按 end+uuid 幂等更新自己的条目）。
 * **任何失败都不得影响 GUI 启动**：注册表只是给控制器用的引导便利设施。
 */
export function registerEndPath(end: string, endDir: string, configPath: string, uuid: string, root: string = ''): void {
    try {
        const file: string = registryPath();
        let doc: { entries?: EndEntry[] } = {};
        try {
            doc = JSON.parse(fs.readFileSync(file, 'utf8'));
        } catch {
            doc = {}; // 文件不存在/损坏：重建（损坏时下次各端上报会补齐）
        }
        const entries: EndEntry[] = Array.isArray(doc.entries) ? doc.entries : [];
        const now: string = new Date().toISOString();
        const idx: number = entries.findIndex((e) => e.end === end && (e.uuid || '') === (uuid || ''));
        const entry: EndEntry = { end, endDir, configPath, root: root || endDir, uuid, updatedAt: now };
        if (idx >= 0) entries[idx] = entry;
        else entries.push(entry);

        const dir: string = pathMod.dirname(file);
        if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true });
        // 先写临时文件再改名：避免控制器恰好读到写了一半的注册表
        const tmp: string = file + '.tmp';
        fs.writeFileSync(tmp, JSON.stringify({ entries }, null, 2), 'utf8');
        fs.renameSync(tmp, file);
    } catch (err: any) {
        console.warn('[pathRegistry] 上报本端路径失败（不影响启动）:', err?.message || err);
    }
}
