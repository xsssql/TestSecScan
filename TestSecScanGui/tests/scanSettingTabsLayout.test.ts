/**
 * tests/scanSettingTabsLayout.test.ts —— 设置页「顶部常驻操作栏」结构护栏（2026-10-20）
 *
 * 由来（用户实测）：专项设置、API 设置、高级设置三个 tab 的**顶部没有**「撤销修改 / 保存配置」。
 * 真因不是按钮没写，而是**模板嵌套错了**：`.settings-content` 的 `</div>` 提前闭合在
 * 「运行配置」面板之后，专项设置 / API 设置 / 升级 / 高级设置四个面板成了它的**兄弟节点**
 * （`.settings-main-container` 的 flex 项）。
 *
 * 为什么一直没被发现、又为什么突然可见：
 *   - 2026-10-19 之前 `.settings-content` 里没有任何常驻元素 → 它宽度塌成 0、后面那个面板正好顶上，
 *     视觉上完全正常（Chromium 实测：content 0px，面板 982px 并排）；
 *   - 2026-10-19 把操作栏放进 content 后，content 的 min-content 变成"操作栏的最小宽度"，
 *     于是它只分到 **22px**（= 内边距），操作栏被压成一条竖线 → 用户看到的就是"按钮不见了"。
 *
 * 为什么用源码级护栏而不是纯函数单测：这是**DOM 结构**问题，visually silent ——
 * 布局塌了不报错、不抛异常，只有人眼看界面才发现（本轮就是这么漏出去的）。
 * 本文件把"操作栏必须在 .settings-content 里、且每个 tab 面板也必须在里面、两个按钮都必须还在"
 * 钉死，结构再被挪出去就会红。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { parse } from '@vue/compiler-sfc';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const SRC = readFileSync(p('../src/components/ScanSetting.vue'), 'utf8');
const { descriptor, errors } = parse(SRC, { filename: 'ScanSetting.vue' });
const CSS = readFileSync(p('../src/components/css/ScanSetting.css'), 'utf8');

const attr = (node: any, name: string) => (node.props || []).find((x: any) => x.name === name);
const classOf = (node: any) => {
  const a = attr(node, 'class');
  return a && a.value ? a.value.content.trim() : '';
};
const hasClass = (node: any, cls: string) => classOf(node).split(/\s+/).includes(cls);

/** 收集模板里所有满足条件的元素，附带其祖先链（用于判定"是不是后代"） */
function collect(node: any, pred: (n: any) => boolean, ancestors: any[] = [], out: any[] = []) {
  for (const c of node.children || []) {
    if (c.type !== 1) continue;
    const hit = pred(c);
    if (hit) out.push({ node: c, ancestors });
    collect(c, pred, [...ancestors, c], out);
  }
  return out;
}

const ast = descriptor.template!.ast;
const contents = collect(ast, (n) => hasClass(n, 'settings-content'));
const bars = collect(ast, (n) => hasClass(n, 'settings-action-bar'));
const panes = collect(ast, (n) => hasClass(n, 'settings-tab-pane'));

test('SFC 模板能解析（结构护栏自证）', () => {
  assert.deepEqual(errors, []);
  assert.ok(contents.length === 1, `.settings-content 应恰好一个，实际 ${contents.length}`);
  assert.ok(bars.length === 1, `.settings-action-bar 应恰好一个，实际 ${bars.length}`);
  assert.ok(panes.length >= 6, `tab 面板应至少 6 个，实际 ${panes.length}`);
});

test('操作栏是 .settings-content 的第一个子节点（顶部常驻，吸附滚动容器）', () => {
  const content = contents[0].node;
  const first = (content.children || []).find((c: any) => c.type === 1);
  assert.ok(first, '.settings-content 里没有任何元素');
  assert.ok(hasClass(first, 'settings-action-bar'),
    `.settings-content 的第一个元素必须是操作栏，实际是 <${first.tag} class="${classOf(first)}">`);
  // sticky 的参照物是滚动容器 —— 必须由 .settings-content 承担滚动，否则"吸附顶部"落不到实处
  assert.ok(/\.settings-content\s*\{[^}]*overflow-y:\s*auto/.test(CSS),
    '.settings-content 必须保持 overflow-y: auto（操作栏 sticky 的参照容器）');
  assert.ok(/\.settings-action-bar\s*\{[^}]*position:\s*sticky/.test(CSS),
    '.settings-action-bar 必须保持 position: sticky');
});

test('所有 tab 面板都必须在 .settings-content 之内（否则操作栏会被挤成 22px 而"看不见"）', () => {
  const content = contents[0].node;
  const outside = panes
    .filter(({ ancestors }) => !ancestors.includes(content))
    .map(({ node }) => `@${node.loc.start.line} ${classOf(node)}${attr(node, 'v-if') ? ' v-if=' + attr(node, 'v-if').value.content : ''}${attr(node, 'v-show') ? ' v-show=' + attr(node, 'v-show').value.content : ''}`);
  assert.deepEqual(outside, [],
    '以下 tab 面板成了 .settings-content 的兄弟节点（.settings-content 的 </div> 提前闭合了）：\n' +
    outside.join('\n') +
    '\n后果：自身的宽度会塌成 0、操作栏被压成 22px 宽，顶部按钮在界面上消失。');
});

test('每个 tab 都能看到那两个按钮：操作栏自带「撤销修改」+「保存配置」，且是整份配置的保存入口', () => {
  const bar = bars[0].node;
  const texts = JSON.stringify(bar.children ?? []);
  assert.ok(texts.includes('ScanSetting.Page.RevertChanges'), '操作栏里缺少「撤销修改」按钮');
  assert.ok(texts.includes('common.saveConfig'), '操作栏里缺少「保存配置」按钮');
  // 撤销必须真的回填基线（原实现只弹了个提示），且无改动时禁用
  assert.ok(/resetNodeConfig/.test(SRC) && /:disabled="!hasUnsavedChanges"/.test(SRC),
    '「撤销修改」必须绑定 hasUnsavedChanges 且调用 resetNodeConfig（真回填，不是弹提示）');
  // 保存必须带上 includeSpecial —— 专项设置的改动靠它一起提交（专项页自己没有保存按钮）
  assert.ok(/saveNodeConfig\(\{\s*includeSpecial:\s*true\s*\}\)/.test(SRC),
    '「保存配置」必须以 saveNodeConfig({ includeSpecial: true }) 提交，否则专项设置改不动');
});

test('两个按钮的文案键四端齐全（英语环境不得回落到中文/键名）', () => {
  const lang = p('../GuiConfig/language');
  const cn = JSON.parse(readFileSync(`${lang}/cn.json`, 'utf8'));
  const en = JSON.parse(readFileSync(`${lang}/en.json`, 'utf8'));
  const pick = (obj: any, path: string) => path.split('.').reduce((o, k) => (o ? o[k] : undefined), obj);
  for (const key of ['ScanSetting.Page.RevertChanges', 'common.saveConfig']) {
    assert.equal(typeof pick(cn, key), 'string', `cn.json 缺少 ${key}`);
    assert.equal(typeof pick(en, key), 'string', `en.json 缺少 ${key}`);
    assert.ok(!/[\u4e00-\u9fff]/.test(String(pick(en, key))), `en.json 的 ${key} 里不得有中文`);
  }
  assert.ok(/[\u4e00-\u9fff]/.test(String(pick(cn, 'ScanSetting.Page.RevertChanges'))),
    'cn.json 的 RevertChanges 应是中文「撤销修改」');
});
