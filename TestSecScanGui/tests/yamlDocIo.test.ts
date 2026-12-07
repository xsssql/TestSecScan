/**
 * yamlDocIo.test.ts —— YAML 配置文档的安全读写（2026-10-22 新增）
 *
 * 钉的是实机事故（同日日志）：`GuiConfig/config.yaml` 被写坏成"50 行有效配置 +
 * 上一次写入残留的尾部"，yaml 报 5 条解析错误后 `doc.toString()` 抛
 * `Document with errors cannot be stringified`，导致**所有**写配置动作永久失败
 * （切换运行模式 / 部署模式 / 同意记录全部写不进去，且坏文件不会自愈）。
 *
 * 运行：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/yamlDocIo.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs';
import * as os from 'node:os';
import * as path from 'node:path';
import * as YAML from 'yaml';
import {
    parseYamlDocumentSafe,
    stringifyYamlDocument,
    writeYamlDocumentAtomic,
    loadYamlDocument,
} from '../electron/eleMain/yamlDocIo.ts';

/** 实机损坏文件的最小复刻：有效头 + 另一份内容的残留尾部。 */
const CORRUPT = [
    'config:',
    '  UUID: "GUI-a6e7a5aa"',
    '  TcpKey: 0aXzC5Ku0HZM0phElH1X3GlRK2Dc0Bv3',
    '  IntranetDeploy: true',
    'DeveloperModeUserSet: false',
    'rue',
    '    languageSynced: cn',
    '    Gui:',
    '        Theme: light',
    '    IntranetDeploy: true',
    '',
].join('\n');

function withTempDir(fn: (dir: string) => void): void {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-yaml-'));
    try {
        fn(dir);
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
}

test('合法文件：不触发修复，原样返回', () => {
    const raw = 'config:\n  UUID: "GUI-1"\n';
    const { doc, repairedFrom } = parseYamlDocumentSafe(raw);
    assert.equal(repairedFrom, null);
    assert.equal(doc.getIn(['config', 'UUID']), 'GUI-1');
});

test('损坏文件：按第一条错误行截断，保留全部真实配置、丢弃残留尾部', () => {
    const { doc, repairedFrom } = parseYamlDocumentSafe(CORRUPT);
    assert.equal(repairedFrom, 5, '第一条错误在第 6 行 → 保留前 5 行');
    const js: any = doc.toJS();
    assert.equal(js.config.UUID, 'GUI-a6e7a5aa');
    assert.equal(js.config.TcpKey, '0aXzC5Ku0HZM0phElH1X3GlRK2Dc0Bv3');
    assert.equal(js.config.IntranetDeploy, true);
    assert.equal(js.DeveloperModeUserSet, false);
    assert.equal('rue' in js, false, '残留尾部不得进入修复结果');
});

test('顶部键重复（如两个 config: 块）：截断到第二块之前，第一块保留', () => {
    const raw = 'config:\n  UUID: "GUI-2"\nconfig:\n  UUID: "GUI-3"\n';
    const { doc, repairedFrom } = parseYamlDocumentSafe(raw);
    assert.equal(repairedFrom, 2);
    assert.equal(doc.getIn(['config', 'UUID']), 'GUI-2');
});

test('连第一行都不可解析：退化为空文档（原文由调用方备份）', () => {
    const { doc, repairedFrom } = parseYamlDocumentSafe('config: [未闭合\n  - x\n');
    assert.equal(repairedFrom, 0);
    assert.equal(YAML.isMap(doc.contents), true);
});

test('带 errors 的文档拒绝序列化（不再走到 yaml 库的原始异常）', () => {
    const doc: any = YAML.parseDocument(CORRUPT);
    assert.ok(doc.errors.length > 0);
    assert.throws(() => stringifyYamlDocument(doc), /存在 \d+ 条解析错误/);
});

test('原子写入：内容落盘且不残留临时文件', () => {
    withTempDir((dir) => {
        const file = path.join(dir, 'GuiConfig', 'config.yaml');
        const doc = new YAML.Document({ config: { UUID: 'GUI-4' } });
        writeYamlDocumentAtomic(file, doc);

        const back: any = YAML.parse(fs.readFileSync(file, 'utf8'));
        assert.equal(back.config.UUID, 'GUI-4');
        const leftovers = fs.readdirSync(path.dirname(file)).filter((n) => n.includes('.tmp'));
        assert.deepEqual(leftovers, []);
    });
});

test('loadYamlDocument：坏文件自愈、原文留备份、磁盘文件恢复可解析', () => {
    withTempDir((dir) => {
        const file = path.join(dir, 'config.yaml');
        fs.writeFileSync(file, CORRUPT, 'utf8');

        const first: any = loadYamlDocument(file);
        assert.equal(first.repaired, true);
        assert.equal(first.doc.getIn(['config', 'UUID']), 'GUI-a6e7a5aa');
        assert.ok(first.backupPath && fs.existsSync(first.backupPath), '必须留下原文备份');
        assert.equal(fs.readFileSync(first.backupPath, 'utf8'), CORRUPT, '备份必须是未修改的原文');

        const onDisk: any = YAML.parseDocument(fs.readFileSync(file, 'utf8'));
        assert.equal(onDisk.errors.length, 0, '修复结果必须写回磁盘');
        assert.equal(onDisk.getIn(['config', 'TcpKey']), '0aXzC5Ku0HZM0phElH1X3GlRK2Dc0Bv3');

        const second: any = loadYamlDocument(file);
        assert.equal(second.repaired, false, '修好后再读不应重复修复/重复备份');
    });
});

test('loadYamlDocument：文件不存在返回空文档，不创建文件', () => {
    withTempDir((dir) => {
        const file = path.join(dir, 'nope.yaml');
        const { doc, repaired } = loadYamlDocument(file);
        assert.equal(repaired, false);
        assert.equal(YAML.isMap(doc.contents), true);
        assert.equal(fs.existsSync(file), false);
    });
});
