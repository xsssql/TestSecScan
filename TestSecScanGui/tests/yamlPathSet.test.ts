/**
 * yamlPathSet.test.ts —— YAML 按路径写值的容错（2026-10-04 新增）
 *
 * 钉的是真机联调抓到的 bug：打包产物里 `config.legal: null`，导致
 * `doc.setIn(['config','legal','agreedVersion'], v)` 抛
 * `Expected YAML collection at legal. Remaining path: agreedVersion`，
 * 同意记录永远写不进去（每次启动重新弹同意层）。
 *
 * 运行：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/yamlPathSet.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as YAML from 'yaml';
import { setYamlPath } from '../electron/eleMain/yamlPathSet.ts';

const parse = (text: string) => YAML.parseDocument(text);
const dump = (doc: any) => doc.toString();

test('中间节点是 null → 能写入（现场那条：config.legal 为 null）', () => {
    const doc = parse('config:\n  legal: null\n  UUID: "GUI-x"\n');
    setYamlPath(doc, 'config.legal.agreedVersion', '1.4.1');
    const back: any = YAML.parse(dump(doc));
    assert.equal(back.config.legal.agreedVersion, '1.4.1', 'null 挡路时必须能重建集合并写入');
    assert.equal(back.config.UUID, 'GUI-x', '同级的其它键必须原样保留');
});

test('中间节点是普通标量（字符串/数字）→ 同样被替换', () => {
    for (const raw of ['config:\n  legal: "被误写成字符串"\n', 'config:\n  legal: 7\n']) {
        const doc = parse(raw);
        setYamlPath(doc, 'config.legal.agreedVersion', 'v1');
        const back: any = YAML.parse(dump(doc));
        assert.equal(back.config.legal.agreedVersion, 'v1', `标量挡路也要能写：${raw}`);
    }
});

test('中间节点是已有 map → 保留其内容（不丢配置）', () => {
    const doc = parse('config:\n  legal:\n    agreedVersion: "1.0.0"\n    other: keep\n');
    setYamlPath(doc, 'config.legal.agreedVersion', '2.0.0');
    const back: any = YAML.parse(dump(doc));
    assert.equal(back.config.legal.agreedVersion, '2.0.0');
    assert.equal(back.config.legal.other, 'keep', '不得因为写值而清掉兄弟键');
});

test('路径完全不存在 → 逐级创建', () => {
    const doc = parse('config:\n  UUID: "GUI-y"\n');
    setYamlPath(doc, 'config.SelfPush.AutoPush', false);
    const back: any = YAML.parse(dump(doc));
    assert.equal(back.config.SelfPush.AutoPush, false);
    assert.equal(back.config.UUID, 'GUI-y');
});

test('多级 null（a.b.c 且 b 为 null）→ 一次修好', () => {
    const doc = parse('config:\n  SingleModeConfig: null\n');
    setYamlPath(doc, 'config.SingleModeConfig.RunMode', 'distributed');
    const back: any = YAML.parse(dump(doc));
    assert.equal(back.config.SingleModeConfig.RunMode, 'distributed');
});

test('写标量本身（非嵌套）不受影响', () => {
    const doc = parse('config:\n  law: old\n');
    setYamlPath(doc, 'config.law', 'new');
    assert.equal((YAML.parse(dump(doc)) as any).config.law, 'new');
});
