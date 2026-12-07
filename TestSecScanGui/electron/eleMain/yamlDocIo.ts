/**
 * eleMain/yamlDocIo.ts —— YAML 配置文档的安全读写（坏文件自愈 + 原子落盘）
 *
 * ## 背景（2026-10-22 实机）
 *
 * `GuiConfig/config.yaml` 被写坏：前 50 行是完整有效的配置，第 51 行起是上一次写入
 * 残留的尾部（`rue` + 另一份 4 空格缩进的内容）。`yaml` 库解析出 5 条 errors 后，
 * `doc.toString()` 抛出 `Document with errors cannot be stringified`，于是
 * configManager 的 setYaml/getYaml **全部永久失败**：切换运行模式、部署模式、
 * 保存同意记录都写不进去，而坏文件不会自愈（日志里每秒刷几十条同样的错误）。
 *
 * ## 修法
 *
 * 1. **坏文件自愈**：解析出 errors 时，按第一条错误所在行把文本截断到"最后一个
 *    可解析的前缀"（实机文件即丢掉第 51 行起的残留尾部，保留全部真实配置），
 *    原文备份为 `config.yaml.corrupt-<时间戳>.bak`，并把修复结果立即原子落盘。
 *    这样一次启动后文件就恢复健康，后续写入不再受 errors 阻断。
 * 2. **原子落盘**：同目录临时文件 + fsync + rename。进程被强杀/断电时不会留下
 *    半截文件（旧实现 `writeFileSync` 先截断再写，中断即损坏）。
 *
 * 已知限制：若坏点出现在文件**中部**，前缀截断会丢弃错误行之后的配置（原文仍在
 * `.corrupt-*.bak` 里，可人工恢复）。配置文件很小、且损坏几乎都发生在尾部，故接受。
 *
 * 本模块刻意不 import electron：纯 Node 可单测（`tests/yamlDocIo.test.ts`）。
 */
import * as fs from 'fs';
import * as path from 'path';
import * as YAML from 'yaml';

/** 坏文件一次修复最多向上尝试的前缀行数（配置文件很小，纯属防御性上限）。 */
const MAX_PREFIX_TRIES = 200;

/** loadYamlDocument 的结果。 */
export interface YamlLoadResult {
    /** 可直接用于 getIn/setIn 的文档；文件损坏时是修复后的文档。 */
    doc: any;
    /** 本次是否检测到损坏并做了修复。 */
    repaired: boolean;
    /** 修复时生成的备份文件路径（备份失败或无需持久化时为空串）。 */
    backupPath: string;
}

/** 进程内已确认"修复结果写不进去"的文件（只读介质等），避免每次读都重复备份/告警。 */
const persistBlocked: Set<string> = new Set<string>();

function hasErrors(doc: any): boolean {
    return !!(doc && Array.isArray(doc.errors) && doc.errors.length > 0);
}

/** 取第一条解析错误所在行（1-based）；取不到返回 0。
 *  注意 yaml v2 的 `linePos` 是 `[{line,col},{line,col}]` 数组（不是 {start,end}）。 */
function firstErrorLine(doc: any): number {
    const err: any = doc?.errors?.[0];
    const lp: any = err?.linePos;
    const line: number = Array.isArray(lp)
        ? lp[0]?.line
        : (lp?.start?.line ?? lp?.line);
    return Number.isFinite(line) && line > 0 ? line : 0;
}

/**
 * 解析 YAML 文本；损坏时返回**最长可解析前缀**对应的文档。
 *
 * `repairedFrom`：修复时被丢弃的起始行（0 表示连前缀都不可解析，已退化为空文档）。
 */
export function parseYamlDocumentSafe(raw: string): { doc: any; repairedFrom: number | null } {
    const doc: any = YAML.parseDocument(raw);
    if (!hasErrors(doc)) return { doc, repairedFrom: null };

    const lines: string[] = String(raw).split(/\r?\n/);
    const errLine: number = firstErrorLine(doc) || lines.length;
    // errLine 是 1-based：cut = errLine - 1 表示"保留错误行之前的全部行"
    const start: number = Math.min(errLine - 1, lines.length);
    const minCut: number = Math.max(1, start - MAX_PREFIX_TRIES);

    for (let cut: number = start; cut >= minCut; cut--) {
        const text: string = lines.slice(0, cut).join('\n');
        if (!text.trim()) continue;
        const prefix: any = YAML.parseDocument(text);
        // 根必须是映射：标量/序列无法承载配置键，写默认值时还会抛错
        if (!hasErrors(prefix) && YAML.isMap(prefix.contents)) {
            return { doc: prefix, repairedFrom: cut };
        }
    }

    return { doc: new YAML.Document({}), repairedFrom: 0 };
}

/** 序列化文档；带 errors 的文档一律拒绝（yaml 库会抛，这里给出可读的原因）。 */
export function stringifyYamlDocument(doc: any): string {
    if (hasErrors(doc)) {
        throw new Error(`YAML 文档存在 ${doc.errors.length} 条解析错误，拒绝序列化`);
    }
    return doc.toString();
}

/**
 * 原子写入 YAML 文档：临时文件 → fsync → rename。
 * rename 在同卷上是原子的，读者要么看到旧文件、要么看到新文件，不会看到半截内容。
 */
export function writeYamlDocumentAtomic(filePath: string, doc: any): void {
    const text: string = stringifyYamlDocument(doc);
    const dir: string = path.dirname(filePath);
    if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true });

    const tmp: string = `${filePath}.${process.pid}.${Date.now()}.tmp`;
    let fd: number | null = null;
    try {
        fd = fs.openSync(tmp, 'w');
        fs.writeFileSync(fd, text, 'utf8');
        fs.fsyncSync(fd);
        fs.closeSync(fd);
        fd = null;
        fs.renameSync(tmp, filePath);
    } catch (err) {
        if (fd !== null) {
            try { fs.closeSync(fd); } catch { /* 忽略 */ }
        }
        try { fs.unlinkSync(tmp); } catch { /* 忽略 */ }
        throw err;
    }
}

function corruptBackupPath(filePath: string): string {
    const stamp: string = new Date().toISOString().replace(/[:.]/g, '-');
    return `${filePath}.corrupt-${stamp}.bak`;
}

/**
 * 读取 YAML 文件；文件不存在/为空返回空文档。
 *
 * 检测到损坏时：备份原文 → 用可解析前缀重建文档 → 立即原子写回。
 * 写回失败（只读介质）不抛错：本次仍返回可用的内存文档，同一进程内不再重复尝试。
 */
export function loadYamlDocument(filePath: string): YamlLoadResult {
    if (!fs.existsSync(filePath)) {
        return { doc: new YAML.Document({}), repaired: false, backupPath: '' };
    }
    const raw: string = fs.readFileSync(filePath, 'utf8');
    if (!raw.trim()) {
        return { doc: new YAML.Document({}), repaired: false, backupPath: '' };
    }

    const parsed: { doc: any; repairedFrom: number | null } = parseYamlDocumentSafe(raw);
    if (parsed.repairedFrom === null) {
        return { doc: parsed.doc, repaired: false, backupPath: '' };
    }

    // 已确认写不进去（只读介质等）：本次及后续读取都直接用内存修复结果，不再备份/刷日志
    if (persistBlocked.has(filePath)) {
        return { doc: parsed.doc, repaired: true, backupPath: '' };
    }

    let backupPath: string = '';
    try {
        backupPath = corruptBackupPath(filePath);
        fs.copyFileSync(filePath, backupPath);
        writeYamlDocumentAtomic(filePath, parsed.doc);
    } catch (err) {
        persistBlocked.add(filePath);
        console.error(
            `[yamlDocIo] 配置损坏且修复结果写回失败（本次仅在内存中使用修复结果）: ${filePath}`,
            err
        );
    }
    console.warn(
        `[yamlDocIo] 配置文件损坏，已按可解析前缀修复` +
        `${parsed.repairedFrom > 0 ? `（保留前 ${parsed.repairedFrom} 行）` : '（无可解析内容，已重置为空文档）'}` +
        `${backupPath ? `，原文备份: ${backupPath}` : ''}`
    );

    // 写回成功后从磁盘重读一次，保证返回值与磁盘一致（rename 已保证内容相同，这里是兜底）
    if (backupPath && fs.existsSync(filePath)) {
        try {
            const reread: any = YAML.parseDocument(fs.readFileSync(filePath, 'utf8'));
            if (!hasErrors(reread)) return { doc: reread, repaired: true, backupPath };
        } catch { /* 保持内存文档 */ }
    }
    return { doc: parsed.doc, repaired: true, backupPath };
}
