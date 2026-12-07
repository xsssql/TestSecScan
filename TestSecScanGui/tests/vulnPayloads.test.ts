/**
 * tests/vulnPayloads.test.ts —— Payload 枚举编辑口径护栏（2026-10-23）
 *
 * 背景：用户报障"很多 YAML 模板 URL 里带 `$payload`，却找不到变量定义"。
 * 实际是 `Payloads` 枚举变量，旧 GUI 没有该字段的编辑/展示入口。现在补上后，
 * 这里同时钉住三件事：
 *   1. 文本 <-> 数组的转换不能吞/多出 payload（否则扫描请求数会变）；
 *   2. 请求包面板必须真的绑定 Payloads / PayloadVar / PayloadNoStop；
 *   3. 匹配规则面板必须能编辑 AdditionalParams 与 DeltaMs（YAML 的其余执行字段）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { payloadsToText, textToPayloads, findUnboundPayloadRef } from '../src/components/js/utils/vulnPayloads.ts';

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8');

// ───────────────── ① 文本/数组转换 ─────────────────

test('payloadsToText：空值 / 非数组 => 空文本，元素按行拼接', () => {
  assert.equal(payloadsToText(undefined), '');
  assert.equal(payloadsToText(null), '');
  assert.equal(payloadsToText('not-an-array'), '');
  assert.equal(payloadsToText([]), '');
  assert.equal(payloadsToText(['a']), 'a');
  assert.equal(payloadsToText(['a', 'b']), 'a\nb');
});

test('textToPayloads：空文本 => 无 payload；一行一条', () => {
  assert.deepEqual(textToPayloads(''), []);
  assert.deepEqual(textToPayloads(undefined), []);
  assert.deepEqual(textToPayloads('a'), ['a']);
  assert.deepEqual(textToPayloads('a\nb'), ['a', 'b']);
});

test('textToPayloads：只吃掉末尾一个换行，保留中间空 payload', () => {
  assert.deepEqual(textToPayloads('a\nb\n'), ['a', 'b']);
  assert.deepEqual(textToPayloads('a\n\nb'), ['a', '', 'b']);
  assert.deepEqual(textToPayloads('a\r\nb\r\n'), ['a', 'b']);
  assert.deepEqual(textToPayloads('\n'), ['']);
});

test('往返不丢 payload（含 $payload / 花括号 / SQL 引号）', () => {
  const payloads = ["1' AND 1=1-- -", '${jndi:ldap://x}', '{{7*7}}', 'root|'];
  assert.deepEqual(textToPayloads(payloadsToText(payloads)), payloads);
});

// ───────────────── ①.5 引用但未绑定告警（与节点引擎同口径） ─────────────────

test('引用了 $payload 但没有 Payloads / AdditionalParams => 报出变量名', () => {
  const steps = [{ Url: '/api?jwt=$payload', PostData: 'user=$payload' }];
  assert.equal(findUnboundPayloadRef(steps, 0), 'payload');
});

test('1705 型：Url 用 $payload 且同一步声明 Payloads => 不告警', () => {
  const steps = [{ Url: '/api/user?jwt=$payload', Payloads: ['eyJhbGciOiJub25l'] }];
  assert.equal(findUnboundPayloadRef(steps, 0), '');
});

test('AdditionalParams 里 $payload=... => 视为已定义', () => {
  const steps = [{ Url: '/x?p=$payload', AdditionalParams: '$payload=base64Decode($raw)' }, { Url: '/y?p=$payload' }];
  assert.equal(findUnboundPayloadRef(steps, 1), '');
});

test('自定义 PayloadVar => 用 $path 引用合法，写回 $payload 则告警', () => {
  const ok = [{ Url: '/$path', Payloads: ['/admin'], PayloadVar: 'path' }];
  assert.equal(findUnboundPayloadRef(ok, 0), '');
  const bad = [{ Url: '/$payload', Payloads: ['/admin'], PayloadVar: 'path' }];
  assert.equal(findUnboundPayloadRef(bad, 0), 'payload');
});

test('后一步定义的变量不能救前一步（按引擎执行顺序判定）', () => {
  const steps = [
    { Url: '/a?p=$payload' },
    { Url: '/b', AdditionalParams: '$payload=abc' },
  ];
  assert.equal(findUnboundPayloadRef(steps, 0), 'payload');
  assert.equal(findUnboundPayloadRef(steps, 1), '');
});

test('PHP/JS 载荷里的 $data / $filter 不会误报', () => {
  const steps = [{ PostData: 'code=$data; filter=$filter; payload=$payload', Payloads: ['x'] }];
  assert.equal(findUnboundPayloadRef(steps, 0), '');
});

// ───────────────── ② 请求包面板必须绑定 payload 枚举 ─────────────────

test('请求包面板：Payloads / PayloadVar / PayloadNoStop 均有编辑入口', () => {
  const vue = read('../src/components/subcomponent/VulnList/VulnRequestConfig.vue');
  assert.match(vue, /req\.Payloads\s*=\s*textToPayloads\(/, 'Payloads 必须从文本写回数组');
  assert.match(vue, /v-model="safeCurrentRequest\.PayloadVar"/, 'PayloadVar 必须可编辑');
  assert.match(vue, /v-model="safeCurrentRequest\.PayloadNoStop"/, 'PayloadNoStop 必须可编辑');
  assert.match(vue, /payloadsText/, 'Payloads 多行文本必须绑定');
  assert.match(vue, /findUnboundPayloadRef/, '引用但未绑定时必须调用判定函数');
  assert.match(vue, /VulnReq\.Payloads\.UnboundWarn/, '引用但未绑定必须显示可见告警');
});

test('请求包面板：清空请求时不能把 payload 字段留在旧值', () => {
  const vue = read('../src/components/subcomponent/VulnList/VulnRequestConfig.vue');
  const block = vue.slice(vue.indexOf('function handleDeleteClick'), vue.indexOf('// 4. 智能多行粘贴填充逻辑'));
  for (const field of ['Payloads', 'PayloadVar', 'PayloadNoStop', 'ExecuteCondition']) {
    assert.ok(block.includes(field), `清空逻辑必须重置 ${field}`);
  }
});

// ───────────────── ③ 匹配规则面板必须覆盖 YAML 的其余执行字段 ─────────────────

test('匹配规则面板：AdditionalParams / DeltaMs / OobWaitMs 均有编辑入口', () => {
  const vue = read('../src/components/subcomponent/VulnList/VulnMatchConfig.vue');
  assert.match(vue, /v-model="safeCurrentRule\.AdditionalParams"/, 'MatchRule.AdditionalParams 必须可编辑');
  assert.match(vue, /v-model\.number="safeCurrentRule\.DeltaMs"/, 'MatchRule.DeltaMs 必须可编辑');
  assert.ok(vue.includes("currentMatchType === 'time'"), 'DeltaMs 应只在耗时比对时展示');
  assert.match(vue, /v-model\.number="safeCurrentRule\.OobWaitMs"/, 'MatchRule.OobWaitMs 必须可编辑');
  assert.ok(vue.includes("currentMatchType === 'oob'"), 'OobWaitMs 应只在反连判定时展示');
});
