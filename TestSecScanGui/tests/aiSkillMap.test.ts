/**
 * 技能显示名映射 单元测试（2026-09-16）
 *
 * 用户要求："实现这个「技能」另有独立来源（比如 AiAgent 上报的内置工具目录），
 * 改成按技能库的显示名来渲染。"
 *
 * 技能库（`AiConfig.skills`）里每条技能有中文显示名 + 绑定工具列表，与工具名是**多对多**：
 * 一个技能绑多个工具，一个工具也可能被多个技能绑定。本组用例固定编译规则与回退口径
 * （查不到绑定就回退工具名，绝不编造技能名）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildToolSkillMap,
  skillNamesOf,
  skillLabelOf,
  skillNameLocalized,
} from '../src/components/js/utils/aiSkillMap.ts';

test('编译：启用中的技能按绑定工具反查显示名', () => {
  const map = buildToolSkillMap([
    { name: 'HTTP请求', enabled: true, tools: ['http_request', 'send_oob'] },
    { name: '浏览器自动化', enabled: true, tools: ['browser_navigate', 'browser_screenshot'] },
  ]);
  assert.deepEqual(map['http_request'], ['HTTP请求']);
  assert.deepEqual(map['send_oob'], ['HTTP请求']);
  assert.deepEqual(map['browser_navigate'], ['浏览器自动化']);
  assert.equal(skillLabelOf('browser_navigate', map), '浏览器自动化');
});

test('编译：停用的技能不计入（它的工具不在白名单里，AI 调不到）', () => {
  const map = buildToolSkillMap([
    { name: 'HTTP请求', enabled: true, tools: ['http_request'] },
    { name: '已停用技能', enabled: false, tools: ['legacy_tool'] },
  ]);
  assert.deepEqual(map['http_request'], ['HTTP请求']);
  assert.equal(map['legacy_tool'], undefined, '停用技能绑定的工具不应出现');
  assert.deepEqual(skillNamesOf('legacy_tool', map), [], '查不到绑定 → 空，由调用方回退工具名');
});

test('编译：一个工具被多个技能绑定时全部列出（不能只取第一个）', () => {
  const map = buildToolSkillMap([
    { name: 'HTTP请求', enabled: true, tools: ['http_request'] },
    { name: '代码审计套件', enabled: true, tools: ['http_request'] },
    { name: 'HTTP请求', enabled: true, tools: ['http_request'] }, // 同名重复 → 去重
  ]);
  assert.deepEqual(map['http_request'], ['HTTP请求', '代码审计套件'], '按配置顺序、去重');
  assert.equal(skillLabelOf('http_request', map), 'HTTP请求 / 代码审计套件',
    '多绑定用 " / " 连接（与思维导图内的同约定实现保持一致）');
});

test('编译：脏配置（非数组/空名/空工具/带空白）不抛错也不产出垃圾键', () => {
  assert.deepEqual(buildToolSkillMap(null), {});
  assert.deepEqual(buildToolSkillMap(undefined), {});
  assert.deepEqual(buildToolSkillMap([] as any), {});
  const map = buildToolSkillMap([
    { name: '   ', enabled: true, tools: ['a'] },            // 空技能名 → 跳过
    { name: 'R', enabled: true, tools: ['', '  ', 'a  '] },  // 空工具名跳过；带空白 trim
    { name: 'NoTools', enabled: true },                      // 无 tools 字段（纯提示词技能）→ 不产出
    { name: 'BadTools', enabled: true, tools: 'a' as any },  // 非数组 → 跳过
  ] as any);
  assert.deepEqual(Object.keys(map), ['a']);
  assert.deepEqual(map['a'], ['R']);
});

test('查询：空工具名/空表/缺字段都安全返回空', () => {
  const map = buildToolSkillMap([{ name: 'S', enabled: true, tools: ['t'] }]);
  assert.deepEqual(skillNamesOf('', map), []);
  assert.deepEqual(skillNamesOf('t', null), []);
  assert.deepEqual(skillNamesOf('t', undefined), []);
  assert.deepEqual(skillNamesOf('nope', map), []);
  assert.equal(skillLabelOf('nope', map), '');
  // 值若被外部改成非数组（配置手工编辑坏了）→ 仍不抛错
  assert.equal(skillLabelOf('t', { t: 'S' } as any), '');
});

// ── 多语言（2026-09-28）：技能名唯一事实源在 languages[语言码]，平面 name 是基准语言文本 ──

test('多语言：按语言取技能名（字段级回退：指定语言 → defaultLanguage → 平面 → 任一语言）', () => {
  const s = {
    name: 'HTTP请求', enabled: true, tools: ['http_request'],
    defaultLanguage: 'cn',
    languages: {
      cn: { name: 'HTTP请求' },
      en: { name: 'HTTP Request' },
    },
  };
  assert.equal(skillNameLocalized(s, 'en'), 'HTTP Request');
  assert.equal(skillNameLocalized(s, 'cn'), 'HTTP请求');
  // 无块语言 → 落回基准语言
  assert.equal(skillNameLocalized(s, 'zh-TW'), 'HTTP请求');
  // 不传语言 → 平面 name（基准语言文本）
  assert.equal(skillNameLocalized(s), 'HTTP请求');
  // 只译名的技能：en 取 en 名；cn 无块 → 任一非空语言（en）先于平面兜底
  const partial = {
    name: 'HTTP请求', defaultLanguage: 'cn',
    languages: { en: { name: 'HTTP Request' } },
  };
  assert.equal(skillNameLocalized(partial, 'en'), 'HTTP Request');
  assert.equal(skillNameLocalized(partial, 'cn'), 'HTTP Request');
  // 完全无语言块 → 平面 name 兜底
  assert.equal(skillNameLocalized({ name: '旧技能' }), '旧技能');
});

test('多语言：buildToolSkillMap 传语言码时按该语言取名；未翻译技能回退基准语言', () => {
  const skills = [
    { name: 'HTTP请求', enabled: true, tools: ['http_request'], defaultLanguage: 'cn',
      languages: { cn: { name: 'HTTP请求' }, en: { name: 'HTTP Request' } } },
    { name: 'OOB反连', enabled: true, tools: ['oob_get_domain'], defaultLanguage: 'cn',
      languages: { cn: { name: 'OOB反连' } } }, // 未译英文
  ];
  const en = buildToolSkillMap(skills as any, 'en');
  assert.deepEqual(en['http_request'], ['HTTP Request']);
  assert.deepEqual(en['oob_get_domain'], ['OOB反连'], '未翻译的技能名回退基准语言，不得显示空');
  const cn = buildToolSkillMap(skills as any, 'cn');
  assert.deepEqual(cn['http_request'], ['HTTP请求']);
  // 旧数据（无语言块）行为不变
  const legacy = buildToolSkillMap([{ name: '旧技能', enabled: true, tools: ['t'] }] as any, 'en');
  assert.deepEqual(legacy['t'], ['旧技能']);
});
