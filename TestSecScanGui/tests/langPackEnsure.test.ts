/**
 * 语言包「内嵌 + 本地文件」就绪逻辑护栏（2026-09-19）
 *
 * 与三端 Go 侧同规则（见 CLAUDE.md 2.14）：文件缺失写出内嵌、版本一致不写、版本落后合并回写
 * （用户值优先）、非内置语言完全不碰。本文件测 `electron/eleMain/langPack.ts` 的纯逻辑
 * （指纹 / 决策 / 合并）+ 三条接线护栏（包内有版本键、主进程注册 IPC、渲染层走 ensure）。
 *
 * 为什么必须有"包内 _packVersion 等于当前指纹"这条护栏：若不一致，**每台用户机器每次启动
 * 都会白做一次合并回写**（多余 IO + 用户文件键序被重排）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, writeFileSync, existsSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import {
    PACK_VERSION_KEY,
    LANG_NO_WRITE_ENV,
    packFingerprint,
    packVersionOf,
    mergePack,
    decidePackAction,
    writeDisabled,
    ensurePackWithIO,
    flattenLeafValues,
} from '../electron/eleMain/langPack.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'));
const enPack = JSON.parse(read('../GuiConfig/language/en.json'));

/** 复制一份并改值/加键（模拟用户改译文、用户自加键） */
const clone = (o: any) => JSON.parse(JSON.stringify(o));

// ───────────────── ① 指纹：随内容（键 + 值）变化 ─────────────────

test('指纹随内容变化：改值也变、加/删键也变', () => {
    const fp = packFingerprint(cnPack);
    assert.match(fp, /^k\d+-[0-9a-f]{8}$/, `指纹格式应为 k<键数>-<8位hex>，实际 ${fp}`);

    // 2026-10-04 起指纹含**值**：否则"只改译文 / 只修占位符"的上游修正永远不触发合并，
    // 已装机会一直用旧值（现场实测：Linux 节点升级后崩溃日志仍打 %!s(MISSING)）。
    // "用户改自己的译文"仍不会触发回写 —— 指纹算的是**内嵌包**，与磁盘包无关。
    const valueEdited = clone(cnPack);
    valueEdited.MainGui.About = '改了措辞';
    assert.notEqual(packFingerprint(valueEdited), fp, '改值必须改变指纹');

    const keyAdded = clone(cnPack);
    keyAdded.MainGui.BrandNewKey = 'x';
    assert.notEqual(packFingerprint(keyAdded), fp, '加键必须改变指纹');

    const keyRemoved = clone(cnPack);
    delete keyRemoved.MainGui.About;
    assert.notEqual(packFingerprint(keyRemoved), fp, '删键必须改变指纹');
});

test('指纹排除 _packVersion 自身（否则写入版本号后指纹又变，形成自指）', () => {
    const base = packFingerprint(cnPack);
    const withVersion = clone(cnPack);
    withVersion[PACK_VERSION_KEY] = 'k1-deadbeef';
    assert.equal(packFingerprint(withVersion), base, '_packVersion 不得参与指纹（含键数）');
});

// ───────────────── ② 决策：四条分支 ─────────────────

test('决策：非内置语言 → no-embedded（不碰用户文件）', () => {
    const userPack = { Ctl: { 'Agent-01': '用户自加语言' } };
    const r = decidePackAction(undefined, userPack);
    assert.equal(r.action, 'no-embedded');
    assert.deepEqual(r.tree, userPack, '非内置语言应原样返回磁盘内容');

    // 连文件都没有时也不应"造包"
    assert.equal(decidePackAction(undefined, null).action, 'no-embedded');
});

test('决策：文件缺失 → written（写出内嵌原文）', () => {
    const r = decidePackAction(cnPack, null);
    assert.equal(r.action, 'written');
    assert.equal(r.tree, cnPack, '应返回内嵌包本体（逐字保留格式与键序）');
});

test('决策：版本一致 → skipped（不写文件，用户改动保留）', () => {
    const disk = clone(cnPack);
    disk.MainGui.About = '用户改的关于文案';
    assert.equal(packVersionOf(disk), packFingerprint(cnPack), '前置：磁盘包版本应与内嵌指纹一致');

    const r = decidePackAction(cnPack, disk);
    assert.equal(r.action, 'skipped');
    assert.deepEqual(r.tree, disk, '应原样返回磁盘内容（用户改动保留）');
});

test('决策：版本落后 → merged（补新键、用户值优先）', () => {
    const disk = clone(cnPack);
    disk[PACK_VERSION_KEY] = 'k1-oldver'; // 旧版本
    delete disk.MainGui.About; // 程序后加的键，用户文件里还没有
    disk.MainGui.UserOwnKey = '用户自加的键';

    const r = decidePackAction(cnPack, disk);
    assert.equal(r.action, 'merged');
    const tree: any = r.tree;
    assert.equal(tree.MainGui.UserOwnKey, '用户自加的键', '必须保留用户自加的键');
    assert.ok(tree.MainGui.About, '必须补上程序新增的键（升级后不显示文案的根治点）');
    assert.equal(tree[PACK_VERSION_KEY], packFingerprint(cnPack), '合并后必须写入新版本指纹');
});

test('合并：递归合并、磁盘值优先（两边都是对象时下钻）', () => {
    const base = { A: { x: '1', y: '2' }, B: 'base' };
    const over = { A: { y: 'over' }, C: 'new' };
    assert.deepEqual(mergePack(base, over), { A: { x: '1', y: 'over' }, B: 'base', C: 'new' });
});

test('TSS_LANG_NO_WRITE=1 识别（测试/只读部署禁止写盘）', () => {
    assert.equal(writeDisabled({} as any), false);
    assert.equal(writeDisabled({ [LANG_NO_WRITE_ENV]: '1' } as any), true);
    assert.equal(writeDisabled({ [LANG_NO_WRITE_ENV]: '0' } as any), false);
});

// ───────────────── ③ 接线与包内版本护栏 ─────────────────

test('仓库语言包必须带 _packVersion，且各自等于本包内容指纹', () => {
    for (const [name, pack] of [['cn', cnPack], ['en', enPack]] as const) {
        const v = packVersionOf(pack);
        assert.ok(v, `${name}.json 缺少 ${PACK_VERSION_KEY}（新增/删除文案键或改文案后必须同步更新）`);
        assert.equal(v, packFingerprint(pack),
            `${name}.json 的 ${PACK_VERSION_KEY}=${v} 与当前内容指纹 ${packFingerprint(pack)} 不一致 —— ` +
            '否则每次启动都会白做一次合并回写');
    }
    // 2026-10-04 起指纹含**值**，所以 cn 与 en 天然不同（同一个键两侧译文不同）——
    // 旧断言"cn/en 指纹必须一致"是"只哈希键集"时代的产物，已不成立（键集仍必须一致，见 i18nGuards）。
    assert.notEqual(packVersionOf(cnPack), packVersionOf(enPack),
        '内容指纹下 cn/en 不应相同（若相同说明指纹退回了只哈希键集）');
});

test('主进程注册 i18n:ensure 且渲染层走它（否则"缺失写出/版本合并"不会发生）', () => {
    const main = read('../electron/eleMain/i18nMain.ts');
    assert.ok(main.includes("ipcMain.handle('i18n:ensure'"), 'i18nMain 未注册 i18n:ensure');
    assert.ok(main.includes('decidePackAction'), 'i18nMain 未使用统一决策函数');
    // 内嵌包抽到公共模块（2026-11-07）：i18nMain（渲染层 ensure 链）与 configManager
    // （主进程 loadLanguage 链）必须共用同一份 BUNDLED_PACKS，两条加载链的合并依据才一致。
    assert.ok(main.includes("import { BUNDLED_PACKS } from './bundledPacks'"),
        'i18nMain 未内嵌语言包（它要独立完成写出/合并，不能依赖渲染层）');
    const bundled = read('../electron/eleMain/bundledPacks.ts');
    assert.ok(bundled.includes("import cnBundled from '../../GuiConfig/language/cn.json'"),
        '主进程未内嵌 cn 包（它要独立完成写出/合并，不能依赖渲染层）');
    assert.ok(bundled.includes("import enBundled from '../../GuiConfig/language/en.json'"),
        '主进程未内嵌 en 包');

    const preload = read('../electron/preload.ts');
    assert.ok(preload.includes("i18nEnsure: (code: string) => ipcRenderer.invoke('i18n:ensure', code)"),
        'preload 未暴露 i18nEnsure');

    const i18n = read('../src/i18n/index.ts');
    assert.ok(i18n.includes('api.i18nEnsure'), '渲染层未调用 i18nEnsure');
    assert.ok(i18n.includes('loadForRender'), '渲染层未走"就绪优先 + 只读回退"的加载路径');
});

test('主进程 loadLanguage 链路必须走版本合并（旧装机包缺新键的根治点，2026-11-07）', () => {
    // configManager.ensureLanguagePack 此前只做"文件缺失才释放"，已装机的旧版工作副本
    // 永远缺新键 → 主进程 t() 回落中文兜底 → 切英文后左侧树/新建任务Tab仍是中文。
    const cm = read('../electron/eleMain/configManager.ts');
    assert.ok(cm.includes('ensurePackWithIO'),
        'configManager 未使用 ensurePackWithIO（内置语言必须与渲染层同一套就绪规则）');
    assert.ok(cm.includes('BUNDLED_PACKS'),
        'configManager 未使用公共内嵌包（两条加载链的合并依据必须一致）');
    // broken 短路必须先于 ensurePackWithIO（否则写盘已发生）
    const ensureBody = cm.slice(cm.indexOf('function ensureLanguagePack'), cm.indexOf('function loadLanguage'));
    assert.ok(ensureBody.includes('broken') && ensureBody.indexOf('broken') < ensureBody.indexOf('ensurePackWithIO'),
        'configManager.ensureLanguagePack 缺少 broken 短路分支或其晚于写盘（坏损文件会被覆盖）');
});

test('用户手改保护：磁盘 JSON 坏损时不得覆盖用户文件（3.995）', () => {
    // 用户最常见的翻车：手改 cn.json 少个逗号 → JSON 解析失败曾被当"文件缺失"，
    // written 分支整份内嵌包写回 ⇒ 手改内容全部丢失。护栏钉死两处：
    // ① readLanguageFileChecked 必须区分"文件不存在"（可安全写出）与"JSON 坏损"（绝不写盘）；
    // ② ensureLanguagePack 在 broken 时直接返回内置包渲染、不进入 written/merged 写盘路径。
    const main = read('../electron/eleMain/i18nMain.ts');
    assert.ok(main.includes('function readLanguageFileChecked'),
        'i18nMain 缺少 readLanguageFileChecked（必须区分文件缺失与 JSON 坏损）');
    const checkedBody = main.slice(
        main.indexOf('function readLanguageFileChecked'),
        main.indexOf('/** 列出语言目录里实际存在的语言包'),
    );
    assert.ok(checkedBody.includes('broken: true'),
        'readLanguageFileChecked 未对 JSON 解析失败返回 broken: true');
    const ensureBody = main.slice(
        main.indexOf('function ensureLanguagePack'),
        main.indexOf('module.exports'),
    );
    assert.ok(ensureBody.includes('checked.broken') && ensureBody.includes("action: 'disk-broken'"),
        'ensureLanguagePack 缺少 broken 短路分支（坏损文件会被 written/merged 覆盖）');
    // broken 短路必须发生在 ensurePackWithIO 之前（否则写盘已发生）
    assert.ok(ensureBody.indexOf('checked.broken') < ensureBody.indexOf('ensurePackWithIO'),
        'broken 检查必须先于 ensurePackWithIO（晚了写盘已经发生）');
});

// ───────────────── ④ 就绪逻辑（真实文件系统，驱动主进程同一段代码） ─────────────────

/** 用临时目录构造 PackIO（与主进程注入的 fs 实现同语义） */
function tempIO(dir: string) {
    const p = (code: string) => `${dir}/${code}.json`;
    return {
        dir,
        io: {
            read: (code: string) => {
                try { return JSON.parse(readFileSync(p(code), 'utf8')); } catch { return null; }
            },
            write: (code: string, tree: unknown) => {
                try { writeFileSync(p(code), JSON.stringify(tree, null, 2) + '\n', 'utf8'); return true; } catch { return false; }
            },
        },
        exists: (code: string) => existsSync(p(code)),
        raw: (code: string) => readFileSync(p(code), 'utf8'),
    };
}

test('端到端：全新机器 → 写出内嵌包（各端自足，不依赖预置文件）', () => {
    const t = tempIO(mkdtempSync(join(tmpdir(), 'langpack-')));
    const r = ensurePackWithIO('cn', cnPack, t.io);
    assert.equal(r.action, 'written');
    assert.equal(r.wrote, true, '文件缺失时必须写出内嵌包');
    assert.ok(t.exists('cn'), 'cn.json 应被创建');
    assert.deepEqual(JSON.parse(t.raw('cn')), cnPack, '写出的应是内嵌原文（逐字）');

    // 用户自加语言：不创建文件
    const r2 = ensurePackWithIO('ja', undefined, t.io);
    assert.equal(r2.action, 'no-embedded');
    assert.equal(r2.wrote, false);
    assert.equal(t.exists('ja'), false, '不得为用户自加语言造文件');
});

test('端到端：版本一致 → 不写文件（用户改动保留）', () => {
    const t = tempIO(mkdtempSync(join(tmpdir(), 'langpack-')));
    const disk = clone(cnPack);
    disk.MainGui.About = '用户改的关于文案';
    writeFileSync(`${t.dir}/cn.json`, JSON.stringify(disk, null, 2), 'utf8');
    const before = t.raw('cn');

    const r = ensurePackWithIO('cn', cnPack, t.io);
    assert.equal(r.action, 'skipped');
    assert.equal(r.wrote, false);
    assert.equal(t.raw('cn'), before, '版本一致时**不得**改写文件');
    assert.equal((r.tree as any).MainGui.About, '用户改的关于文案', '渲染用的树应是磁盘内容（用户改动生效）');
});

test('端到端：版本落后 → 合并回写（补新键、用户值优先），且再跑一次即稳定', () => {
    const t = tempIO(mkdtempSync(join(tmpdir(), 'langpack-')));
    const disk = clone(cnPack);
    disk[PACK_VERSION_KEY] = 'k1-oldver';
    delete disk.MainGui.About; // 程序后加的键
    disk.MainGui.UserOwnKey = '用户自加的键';
    writeFileSync(`${t.dir}/cn.json`, JSON.stringify(disk, null, 2), 'utf8');

    const r = ensurePackWithIO('cn', cnPack, t.io);
    assert.equal(r.action, 'merged');
    assert.equal(r.wrote, true);
    const after = JSON.parse(t.raw('cn'));
    assert.equal(after.MainGui.UserOwnKey, '用户自加的键', '必须保留用户自加的键');
    assert.ok(after.MainGui.About, '必须补上程序新增的键');
    assert.equal(after[PACK_VERSION_KEY], packFingerprint(cnPack), '必须写入新版本指纹');

    const again = ensurePackWithIO('cn', cnPack, t.io);
    assert.equal(again.action, 'skipped', '合并回写后再跑应 skipped（否则每次启动都重写文件）');
});

test('端到端：TSS_LANG_NO_WRITE=1 → 不写盘但仍返回合并视图', () => {
    const t = tempIO(mkdtempSync(join(tmpdir(), 'langpack-')));
    const disk = clone(cnPack);
    disk[PACK_VERSION_KEY] = 'k1-oldver';
    delete disk.MainGui.About;
    writeFileSync(`${t.dir}/cn.json`, JSON.stringify(disk, null, 2), 'utf8');
    const before = t.raw('cn');

    const old = process.env[LANG_NO_WRITE_ENV];
    process.env[LANG_NO_WRITE_ENV] = '1';
    try {
        const r = ensurePackWithIO('cn', cnPack, t.io);
        assert.equal(r.action, 'merged');
        assert.equal(r.wrote, false, 'TSS_LANG_NO_WRITE=1 时不得写盘（否则 go test 会污染仓库文件）');
        assert.equal(t.raw('cn'), before, '磁盘内容必须保持不变');
        assert.ok((r.tree as any).MainGui.About, '内存合并视图仍须含新键');
    } finally {
        if (old === undefined) delete process.env[LANG_NO_WRITE_ENV];
        else process.env[LANG_NO_WRITE_ENV] = old;
    }
});

test('语言包里的值不得等于它自己的点分路径（占位条目会让界面/日志显示原始键名）', () => {
    // 实机证据（控制器侧）：`scan.GetAllVulnYaml-02` 的包值就是键名本身 → 日志打出
    // `[ERROR] (scan.GetAllVulnYaml-02)scan.GetAllVulnYaml-02 0`。判据用"值与**完整点分路径**相等"，
    // 而不是与叶子名相等：en 包里 `Legal.Close = "Close"` 这类"单词恰好等于叶子名"是正常译文。
    const offenders: string[] = [];
    for (const [name, pack] of [['cn', cnPack], ['en', enPack]] as const) {
        const leaves = flattenLeafValues(pack);
        for (const [k, v] of Object.entries(leaves)) {
            if (String(v).trim() === k) offenders.push(`${name}: ${k}`);
        }
    }
    assert.deepEqual(offenders, [], '以下条目的值等于它自己的键（显示出来就是键名，等于没翻译）: ' + offenders.join(' | '));
});
