/**
 * 文件路径 /electron/eleMain/i18nMain.ts
 * 主进程语言服务（2026-09-17 新增，2026-09-19 加"内嵌就绪"）
 *
 * 语言文件位置：`<rootDir>/GuiConfig/language/<code>.json`（一个文件一种语言）。
 * 本模块只做四件事（都限定在语言目录内，不暴露通用文件读写）：
 *   1. `i18n:load`    —— 读某语言的 JSON（渲染层用它做「改文件即生效」，无需重新构建）；
 *   2. `i18n:list`    —— 列出可用语言（渲染层/菜单据此动态生成「软件语言」子菜单，
 *                        **新增语言 = 放一个 json 文件**，代码零改动）；
 *   3. `i18n:current` —— 当前持久化的语言（`config.language`），渲染层启动时对齐用；
 *   4. `i18n:ensure`  —— **语言包就绪**（2026-09-19）：文件缺失写出内嵌包、版本落后合并回写、
 *                        版本一致不动、非内置语言不碰；返回"应当用于渲染的树"。
 *                        规则与三端 Go 侧一致（见 langPack.ts / CLAUDE.md 2.14）。
 *
 * 语言显示名用**各语言自己的写法**（中文 / English / 日本語 / 한국어 / Русский / Deutsch）：
 * 语言选单里这样最自然，也免去"用当前语言翻译语言名"的循环依赖。
 */

'use strict';

import { ipcMain } from 'electron';
// 构建期内嵌的语言包（与渲染层同源：同一份 GuiConfig/language/*.json，vite 会把 JSON 打进 main bundle）。
// 主进程要独立完成"缺失写出/合并回写"，所以必须有自己的一份（不依赖渲染层传进来）。
// 2026-11-07 抽到公共模块 bundledPacks：主进程 configManager.loadLanguage 链路也要用同一份。
import { BUNDLED_PACKS } from './bundledPacks';
import { ensurePackWithIO } from './langPack';

const nodePath: typeof import('path') = require('path');
const fs: typeof import('fs') = require('fs');
const { getYaml } = require('./configManager');

/** 支持的语言代码 → 自身语言显示名（未登记的代码回退为大写代码，便于临时试装语言包） */
const LANGUAGE_LABELS: Record<string, string> = {
    cn: '中文',
    en: 'English',
    ja: '日本語',
    ko: '한국어',
    ru: 'Русский',
    de: 'Deutsch',
    fr: 'Français',
    es: 'Español',
    'pt-BR': 'Português (Brasil)',
    'zh-TW': '繁體中文',
};

/** 语言代码白名单校验：只允许形如 `cn` / `zh-TW` / `pt-BR`，杜绝路径穿越 */
const LANGUAGE_CODE_RE = /^[A-Za-z]{2,3}(-[A-Za-z]{2,4})?$/;

/** 语言目录（与 configManager 的 rootPath 同源） */
function languageDir(): string {
    const root: string = (global as any).getRootPath || process.cwd();
    return nodePath.join(root, 'GuiConfig', 'language');
}

/** 读语言文件（受限：只接受合法语言代码，路径固定在语言目录内） */
function readLanguageFile(code: string): any | null {
  return readLanguageFileChecked(code).tree;
}

/**
 * 读语言文件并区分「文件不存在」与「JSON 坏损」（2026-11-07，见 CLAUDE.md 3.995）。
 *
 * 为什么必须区分：`ensurePackWithIO` 把 null 一律当"文件缺失"处理 → 走 written 分支
 * **整份内嵌包写回磁盘**。用户手工编辑 cn.json 时手滑改出语法错误（少个逗号/多了个引号）
 * 是最常见的场景——那份文件会被静默覆盖，用户的修改全部丢失且无从找回。
 * 现在坏损时**绝不写盘**：界面用内嵌包渲染（可用性不受影响），用户把 JSON 改对后
 * 重启即恢复自己的版本。
 */
function readLanguageFileChecked(code: string): { tree: any | null; broken: boolean } {
  const clean = String(code || '').trim();
  if (!LANGUAGE_CODE_RE.test(clean)) {
    console.warn('[i18n] 非法语言代码，已拒绝:', code);
    return { tree: null, broken: false };
  }
  const p = nodePath.join(languageDir(), `${clean}.json`);
  let raw: string;
  try {
    raw = fs.readFileSync(p, 'utf-8');
  } catch {
    return { tree: null, broken: false }; // 文件不存在（或暂时读不到）：正常走"缺失写出"
  }
  try {
    return { tree: JSON.parse(raw), broken: false };
  } catch (e: any) {
    console.warn(`[i18n] 语言文件 JSON 解析失败（${clean}.json）: ${e?.message || e} —— 不覆盖用户文件，本次用内置包渲染；修复文件后重启即生效`);
    return { tree: null, broken: true };
  }
}

/** 列出语言目录里实际存在的语言包（按代码排序，保证菜单顺序稳定） */
function listLanguages(): Array<{ code: string; label: string }> {
    const seen = new Set<string>();
    const out: Array<{ code: string; label: string }> = [];
    // ① 磁盘动态发现（用户自装语言包：放入 GuiConfig/language/<代码>.json 即出现在菜单）
    try {
        const dir = languageDir();
        if (fs.existsSync(dir)) {
            for (const name of fs.readdirSync(dir)) {
                if (!name.toLowerCase().endsWith('.json')) continue;
                const code = name.slice(0, -5);
                if (!LANGUAGE_CODE_RE.test(code)) continue;
                if (seen.has(code)) continue;
                seen.add(code);
                out.push({ code, label: LANGUAGE_LABELS[code] || code.toUpperCase() });
            }
        }
    } catch (e: any) {
        console.warn('[i18n] 扫描语言目录失败:', e?.message || e);
    }
    // ② 内嵌语言包兜底（2026-11-07 修复，用户报障：软件语言菜单只有中文）：
    // cn/en 构建期内嵌进主进程（BUNDLED_PACKS），磁盘目录缺文件（旧安装包/资源未随包/被误删）
    // 时菜单也应出现——切换时 ensurePack 会把内嵌包写出/合并到磁盘，功能完整可用。
    for (const code of Object.keys(BUNDLED_PACKS)) {
        if (!seen.has(code)) {
            seen.add(code);
            out.push({ code, label: LANGUAGE_LABELS[code] || code.toUpperCase() });
        }
    }
    // 中文永远排最前（默认语言），其余按代码序
    const cn = out.filter((x) => x.code === 'cn');
    const rest = out.filter((x) => x.code !== 'cn').sort((a, b) => a.code.localeCompare(b.code));
    return [...cn, ...rest];
}

/**
 * 当前语言。权威来源是 `GuiConfig/config.yaml` 的 `config.language`（与主进程菜单/托盘同源）。
 *
 * 兼容老版本：语言曾只写进 `GuiConfig/config.json`（`updateConfig('language', …)`）而没人读它，
 * 故 yaml 里没有该键时回读 json 并补写 yaml —— 老用户的语言选择不会因为重构而丢失。
 */
function currentLanguage(): string {
    const fromYaml = String(getYaml('config.language', '') || '');
    if (LANGUAGE_CODE_RE.test(fromYaml)) return fromYaml;
    const fromJson = readLegacyJsonLanguage();
    if (LANGUAGE_CODE_RE.test(fromJson)) {
        const { setYaml } = require('./configManager');
        try { setYaml('config.language', fromJson); } catch { /* 写失败不影响本次返回 */ }
        return fromJson;
    }
    return 'cn';
}

/** 读老配置文件 GuiConfig/config.json 里的 language（仅作兼容回退） */
function readLegacyJsonLanguage(): string {
    try {
        const root: string = (global as any).getRootPath || process.cwd();
        const raw = fs.readFileSync(nodePath.join(root, 'GuiConfig', 'config.json'), 'utf-8');
        return String(JSON.parse(raw)?.language || '');
    } catch {
        return '';
    }
}

/** 注册语言相关 IPC（在 app ready 后调用一次） */
function registerI18nIpc(): void {
    ipcMain.handle('i18n:load', (_e: Electron.IpcMainInvokeEvent, code: string) => readLanguageFile(code));
    ipcMain.handle('i18n:list', () => listLanguages());
    ipcMain.handle('i18n:current', () => currentLanguage());
    ipcMain.handle('i18n:ensure', (_e: Electron.IpcMainInvokeEvent, code: string) => ensureLanguagePack(code));
}

/** 写语言文件（受限：只接受合法语言代码，路径固定在语言目录内） */
function writeLanguageFile(code: string, tree: unknown): boolean {
    const clean = String(code || '').trim();
    if (!LANGUAGE_CODE_RE.test(clean)) return false;
    try {
        const dir = languageDir();
        if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true });
        fs.writeFileSync(nodePath.join(dir, `${clean}.json`), JSON.stringify(tree, null, 2) + '\n', 'utf-8');
        return true;
    } catch (e: any) {
        console.warn(`[i18n] 写语言文件失败（${clean}）:`, e?.message || e);
        return false;
    }
}

/**
 * 语言包就绪（2026-09-19）：把"内嵌包"与"磁盘文件"对齐，返回**应当用于渲染的树**。
 *
 * 决策见 langPack.decidePackAction（与三端 Go 侧同规则）：
 *   no-embedded（用户自加语言，不碰文件）/ written（缺失→写出内嵌）/ skipped（版本一致→不写）
 *   / merged（版本落后→合并回写，用户值优先）。
 *
 * 写盘失败不抛错：渲染层仍拿到可用的合并视图（只读目录部署也要能用）。
 */
function ensureLanguagePack(code: string): { tree: unknown | null; action: string } {
    const clean = String(code || '').trim();
    if (!LANGUAGE_CODE_RE.test(clean)) {
        console.warn('[i18n] 非法语言代码，已拒绝:', code);
        return { tree: null, action: 'invalid' };
    }
    const bundled = BUNDLED_PACKS[clean];
    // 磁盘文件 JSON 坏损（用户手改最常见）：绝不能走 written/merged 把用户文件覆盖掉，
    // 直接用内置包渲染并告警——用户修好 JSON 保存后重启即恢复自己的修改（见 readLanguageFileChecked）。
    const checked = readLanguageFileChecked(clean);
    if (checked.broken) {
        return { tree: bundled, action: 'disk-broken' };
    }
    const { tree, action, wrote } = ensurePackWithIO(clean, bundled, {
        read: () => checked.tree,
        write: (c, t) => writeLanguageFile(c, t),
    });

    if (wrote) {
        console.log(`[i18n] 语言包已就绪：${clean}.json（动作=${action}）`);
    } else if (action === 'written' || action === 'merged') {
        // 需要写但没写：TSS_LANG_NO_WRITE=1（测试/只读部署）或写盘失败；界面用内存合并视图，不受影响
        console.warn(`[i18n] 语言包未写盘（动作=${action}，已改用内存合并视图）: ${clean}.json`);
    }
    return { tree, action };
}

module.exports = { registerI18nIpc, listLanguages, readLanguageFile, currentLanguage, ensureLanguagePack, LANGUAGE_LABELS };
