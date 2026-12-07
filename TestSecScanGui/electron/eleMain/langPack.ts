/**
 * 文件路径 /electron/eleMain/langPack.ts
 * 语言包「内嵌 + 本地文件」就绪逻辑（2026-09-19，与控制器/扫描节点/AiAgent 镜像）
 *
 * ============================================================================
 * 解决什么问题
 * ============================================================================
 * 语言包原来只存在于磁盘（`GuiConfig/language/<code>.json`）。发布后有两类麻烦：
 *   1. 用户机器上如果没有这个文件（或只有一份旧版本），升级后**新增的文案键就取不到值**；
 *   2. 同时又要允许用户/译者**直接改文件**（甚至自己加一种语言），所以不能简单地
 *      "每次启动都用内嵌包覆盖磁盘"——那会把用户的改动冲掉。
 *
 * 现在：**构建期内嵌（cn/en）+ 本地文件就绪**：
 *   - 文件缺失 → 写出内嵌原文（用户拿到一份可编辑的完整包）；
 *   - 文件在、且 `_packVersion` == 当前内嵌包的**内容指纹** → **不写文件**（用户改动原样保留）；
 *   - 版本不一致（通常是程序升级加了键）→ 合并（内嵌打底、**磁盘已有键保留用户值**、只补新键）后回写；
 *   - 非内置语言（用户自己放的 `ja.json` 等）→ **完全不碰**该文件。
 *
 * ============================================================================
 * 用户手改译文（2026-11-07 明确语义，见 CLAUDE.md 3.995）
 * ============================================================================
 * **直接改 `GuiConfig/language/cn.json` 的值 → 保存 → 重启即生效，不需要算任何版本号**：
 *   - 版本号一致（没动 `_packVersion`）→ skipped，渲染的就是磁盘文件原文（含手改值）；
 *   - 版本号不一致/缺失/乱填 → merged，`mergePack(内嵌, 磁盘)` **磁盘值优先**，手改值照样保留
 *     （只是顺带把新键补进文件、`_packVersion` 刷成内嵌指纹）。
 * `_packVersion` 只决定"要不要把程序新增的键合并回写"，**从不决定"渲染用谁的值"**——
 * 渲染永远以磁盘值优先。唯一会吞手改的场景是磁盘 JSON 语法坏损（曾被当"文件缺失"整份
 * 覆盖），已在调用方（i18nMain.readLanguageFileChecked）改为**坏损不写盘**。
 *
 * 版本标识用**内容指纹**（键 + 值）而非手写版本号：程序加/删键、或改任何一条译文/占位符，
 * 指纹都会自动变化 → 触发一次合并回写，**上游修正因此能落到已装机**；
 * 而"用户改自己的译文"不影响内嵌包指纹，磁盘包照样 skipped，用户改动得以保留。
 */

import { createHash } from 'crypto';

/** 语言包版本标识键（顶层）。**不是文案**：界面文案查找按点分路径取值，永远不会取到它 */
export const PACK_VERSION_KEY = '_packVersion';

/** 置 1 时禁止语言包写盘（供测试与只读部署使用） */
export const LANG_NO_WRITE_ENV = 'TSS_LANG_NO_WRITE';

/** 就绪动作（与三端 Go 侧同名，便于对照排障） */
export type PackAction = 'no-embedded' | 'written' | 'skipped' | 'merged';

/**
 * 收集字符串叶子的点分路径（与 `scripts/i18n-gen.mjs` 的 flatten 同口径）。
 * 数组与非字符串标量不计入（语言包里不应出现）。
 */
export function flattenLeafKeys(pack: unknown, prefix = '', out: string[] = []): string[] {
    for (const [k, v] of Object.entries((pack as Record<string, unknown>) || {})) {
        const key = prefix ? `${prefix}.${k}` : k;
        if (v && typeof v === 'object' && !Array.isArray(v)) {
            flattenLeafKeys(v, key, out);
        } else if (typeof v === 'string') {
            out.push(key);
        }
    }
    return out;
}

/** 字符串叶子的点分路径 → 值（确定性：按 key 排序遍历；同一路径只保留首个） */
export function flattenLeafValues(pack: unknown, prefix = '', out: Record<string, string> = {}): Record<string, string> {
    const entries = Object.entries((pack as Record<string, unknown>) || {}).sort(([a, b]) => (a < b ? -1 : a > b ? 1 : 0));
    for (const [k, v] of entries) {
        const key = prefix ? `${prefix}.${k}` : k;
        if (v && typeof v === 'object' && !Array.isArray(v)) {
            flattenLeafValues(v, key, out);
        } else if (typeof v === 'string') {
            if (!(key in out)) out[key] = v;
        }
    }
    return out;
}

/**
 * 计算语言包**内容指纹**，形如 `k3304-1a2b3c4d`（叶子数 + **键值内容** sha256 前 4 字节）。
 * **排除 `_packVersion` 自身**（含计数，否则写入版本号后指纹又变，形成自指）。
 *   - 程序新增/删除文案键 → 指纹变 → 触发合并回写；
 *   - 用户只改译文（键不变）→ 指纹不变 → 不写文件，用户改动保留。
 */
export function packFingerprint(pack: unknown): string {
    if (!pack || typeof pack !== 'object') return '';
    // 同一路径只计一次：嵌套/平铺两种书写形式等价，防重复键导致出现次数漂移（与四端 Go 实现同口径）
    const leaves = flattenLeafValues(pack);
    const keys = Object.keys(leaves)
        .filter((k) => k !== PACK_VERSION_KEY)
        .sort();
    const h = createHash('sha256');
    for (const k of keys) {
        h.update(k);
        h.update('\0');
        h.update(leaves[k]);
        h.update('\0');
    }
    return `k${keys.length}-${h.digest().subarray(0, 4).toString('hex')}`;
}

/** 读语言包里的 `_packVersion`（缺失/非字符串返回空串） */
export function packVersionOf(pack: unknown): string {
    if (!pack || typeof pack !== 'object') return '';
    const v = (pack as Record<string, unknown>)[PACK_VERSION_KEY];
    return typeof v === 'string' ? v : '';
}

/** 递归合并：两边都是对象就继续下钻，否则 **over 覆盖 base**（磁盘值优先） */
export function mergePack(base: unknown, over: unknown): Record<string, unknown> {
    const out: Record<string, unknown> = { ...((base as Record<string, unknown>) || {}) };
    for (const [k, ov] of Object.entries((over as Record<string, unknown>) || {})) {
        const bv = out[k];
        if (bv && ov && typeof bv === 'object' && typeof ov === 'object' && !Array.isArray(bv) && !Array.isArray(ov)) {
            out[k] = mergePack(bv, ov);
        } else {
            out[k] = ov;
        }
    }
    return out;
}

/** 是否禁止写盘（测试/只读部署） */
export function writeDisabled(env: Record<string, string | undefined> = process.env): boolean {
    return String(env[LANG_NO_WRITE_ENV] || '').trim() === '1';
}

/**
 * 决定语言包就绪动作（纯函数，不做 I/O）。
 *
 * @param bundled 构建期内嵌包（非内置语言为 undefined）
 * @param disk    磁盘上现有内容（文件不存在/解析失败为 null）
 * @returns action 与**应当用于渲染的树**
 */
export function decidePackAction(
    bundled: unknown,
    disk: unknown,
): { action: PackAction; tree: Record<string, unknown> | null } {
    // 非内置语言（用户自己放的文件）：程序不碰
    if (!bundled || typeof bundled !== 'object') {
        return { action: 'no-embedded', tree: (disk as Record<string, unknown>) || null };
    }
    // 文件缺失：写出内嵌原文（逐字保留，格式与键序即仓库里的样子）
    if (!disk || typeof disk !== 'object') {
        return { action: 'written', tree: bundled as Record<string, unknown> };
    }
    // 版本一致：不写文件，用户改动原样保留
    if (packVersionOf(disk) === packFingerprint(bundled)) {
        return { action: 'skipped', tree: disk as Record<string, unknown> };
    }
    // 版本落后：合并（内嵌打底、磁盘值优先），并写入新版本指纹
    const merged = mergePack(bundled, disk);
    merged[PACK_VERSION_KEY] = packFingerprint(bundled);
    return { action: 'merged', tree: merged };
}

/** 语言包读写（由调用方注入，便于单测驱动真实文件系统） */
export interface PackIO {
    /** 读磁盘语言包（不存在/解析失败返回 null） */
    read(code: string): unknown | null;
    /** 写磁盘语言包（成功返回 true） */
    write(code: string, tree: unknown): boolean;
}

/**
 * 语言包就绪（含 I/O）：主进程实际执行的那段逻辑。
 *
 * I/O 由调用方注入（主进程传 fs 实现，单测传临时目录实现）—— 这样
 * `tests/langPackEnsure.test.ts` 能驱动**同一段代码**跑真实读写，而不是只测纯函数。
 *
 * `wrote` 表示是否真的写了盘：`written`/`merged` 但 `wrote=false` 说明被
 * `TSS_LANG_NO_WRITE=1` 或写盘失败拦下（此时 `tree` 仍是可用的合并视图，界面不受影响）。
 */
export function ensurePackWithIO(
    code: string,
    bundled: unknown,
    io: PackIO,
): { tree: Record<string, unknown> | null; action: PackAction; wrote: boolean } {
    const { action, tree } = decidePackAction(bundled, io.read(code));
    if (action !== 'written' && action !== 'merged') {
        return { tree, action, wrote: false };
    }
    if (writeDisabled()) {
        return { tree, action, wrote: false };
    }
    return { tree, action, wrote: io.write(code, tree) };
}
