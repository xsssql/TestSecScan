/**
 * tests/vulnRuleLayerNullGuard.test.ts —— 规则层数组「null 防御」护栏（2026-10-19）
 *
 * 事故（新部署机器，用户报障两条，同一根因）：
 *   · 「POC模板列表 > 漏洞模版 > 查看」报错；
 *   · 「新建Web任务 > 任务设置2 > 查看内部漏洞规则」白屏，**之后整个任务设置2 也一直空白**。
 *
 * 根因：控制器 `conf.VulnSelectionHistory` 的 AddVulnArr/SubVulnArr 没有 `omitempty`，
 * 内置种子模版（2026-10-14 起）把这两个字段留成 nil 切片 ⇒ 下发到 GUI 是
 * `"AddVulnArr":null`。GUI 在**渲染期**对它取 `.length` 抛
 * `TypeError: Cannot read properties of null (reading 'length')`
 * ⇒ 弹窗/面板整块渲染失败（Vue 渲染异常会让该子树白屏，且每次重渲染继续抛）。
 * 开发环境正常是因为那里的模版都是 GUI 建的（数组落库是 `[]`）。
 *
 * 控制器侧已修（写入侧给空切片 + 读取侧规范 nil，见 CLAUDE.md 3.686）；
 * 本文件守 GUI 侧同一类回归：**渲染期不得对可能为 null 的数组直接取长度/下标**。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const taskSettings2 = read('../src/components/subcomponent/NewWebTask/TaskSettings2Tab.vue');
const vulnListPanel = read('../src/components/subcomponent/VulnList/VulnListPanel.vue');
const vulnList = read('../src/components/VulnList.vue');

const templateOf = (vue: string) => vue.slice(vue.indexOf('<template>'), vue.lastIndexOf('</template>'));

test('模板里不得对规则层数组直接取 .length（null 会在渲染期抛错 → 白屏）', () => {
  for (const [name, vue] of [
    ['TaskSettings2Tab.vue', taskSettings2],
    ['VulnListPanel.vue', vulnListPanel],
  ] as [string, string][]) {
    const tpl = templateOf(vue);
    // 允许 `a?.AddVulnArr?.length`（可选链）与经过层内归一化的写法；只拦"裸取长度"
    const bare = tpl.match(/\b\w+\.(AddVulnArr|SubVulnArr)\.length/g) || [];
    assert.deepEqual(bare, [],
      `${name} 模板里出现未加保护的数组取长度：${bare.join(', ')} —— ` +
      '应改用 layerArrLen(...)（本组件内的安全取值函数）');
  }
});

test('两个面板都提供 layerArrLen 安全取值函数，且模板确实在用', () => {
  for (const [name, vue] of [
    ['TaskSettings2Tab.vue', taskSettings2],
    ['VulnListPanel.vue', vulnListPanel],
  ] as [string, string][]) {
    assert.match(vue, /function layerArrLen\(arr: unknown\): number \{/,
      `${name} 缺少 layerArrLen 实现`);
    assert.match(vue, /return Array\.isArray\(arr\) \? arr\.length : 0;/,
      `${name} 的 layerArrLen 必须用 Array.isArray 判定（null/undefined 一律按 0）`);
    assert.ok(templateOf(vue).includes('layerArrLen('),
      `${name} 模板未使用 layerArrLen（护栏防止"实现了却没用"）`);
    // 模板里调用的函数必须存在于脚本（与 i18nGuards 的同款约束）
    assert.ok(vue.includes('layerArrLen'), `${name} 脚本里找不到 layerArrLen`);
  }
});

test('从控制器载入规则层时必须逐层归一化数组（查看/编辑两条路径一致）', () => {
  // VulnList.viewTemplate：查看路径，原先直接 JSON.parse(JSON.stringify(...)) 原样塞状态
  const i = vulnList.indexOf('function viewTemplate(');
  assert.ok(i >= 0, '缺少 viewTemplate');
  const body = vulnList.slice(i, i + 1800);
  assert.match(body, /AddVulnArr:\s*snap\.AddVulnArr \? \[\.\.\.snap\.AddVulnArr\] : \[\]/,
    'viewTemplate 必须把 AddVulnArr 归一化成数组（null → []）');
  assert.match(body, /SubVulnArr:\s*snap\.SubVulnArr \? \[\.\.\.snap\.SubVulnArr\] : \[\]/,
    'viewTemplate 必须把 SubVulnArr 归一化成数组（null → []）');
  assert.ok(!/vulnSelectionHistory\.value = JSON\.parse\(JSON\.stringify\(template\.VulnTemplateCalc\.SelectionHistory\)\)/.test(body),
    'viewTemplate 不得再原样深拷贝控制器的规则层（会带进 null 数组）');
});

test('任务设置2 读取任务配置时必须用可选链（缺 VulnTemplateCalc 也不能抛）', () => {
  assert.match(taskSettings2, /props\.webTaskConf\?\.VulnTemplateCalc\?\.CalcVulnResult \|\| \[\]/,
    'LoadVulnList 里必须用 `props.webTaskConf?.VulnTemplateCalc?.CalcVulnResult || []` —— ' +
    '裸取 .VulnTemplateCalc 在缺字段时抛 TypeError（「查看内部漏洞规则」白屏的触发点之一）');
});
