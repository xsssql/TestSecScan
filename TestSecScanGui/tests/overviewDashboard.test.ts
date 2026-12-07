/**
 * 系统总览（Overview.vue）改版护栏（2026-09-17）
 *
 * 四类需求都是"看着不对但不会报错"的展示层问题，最容易在后续改动里悄悄回退：
 *   1. 全部图标由 emoji 换成现代化线性 SVG（emoji 观感随系统字体漂移、颜色不可控）；
 *   2. 顶部大屏配色去紫（原 #667eea→#764ba2 紫色渐变，用户明确不喜欢紫色）；
 *   3. 最新任务 / 最新发现漏洞 / 风险资产排名 三个列表的行不许被 flex 压缩
 *      （行上 overflow:hidden 会让 flex 项的自动最小高度退化为 0 → 文字只显示一半）；
 *   4. 漏洞等级占比环形图要有悬停动态效果（扇区加粗外移 + 中心切换为该等级数据 + 图例联动）。
 *
 * 故用源码级断言把这些约束钉住（手法同 sfcIntegrity.test.ts 等既有护栏）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const src = readFileSync(p('../src/components/Overview.vue'), 'utf8');
const template = src.slice(0, src.indexOf('<script setup'));
const script = src.slice(src.indexOf('<script setup'), src.indexOf('<style'));
const css = src.slice(src.indexOf('<style'));

// 取某个类名的首条规则体（`.foo { ... }`），取不到返回空串
const ruleOf = (cls: string): string => {
  const m = css.match(new RegExp(`\\.${cls}\\s*\\{([^}]*)\\}`));
  return m ? m[1] : '';
};

test('系统总览模板内不再有 emoji 图标，全部改为 OverviewIcon 渲染的 SVG', () => {
  // 覆盖面：🛡️？📊📈⚙️🔥📋🆕⚠️ + 任务状态 ⏹️⏳🌐⏸️✅🕒❌🚫
  const emoji = /[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{FE0F}\u{1F195}\u{23F3}]/u;
  assert.ok(!emoji.test(template), '模板里仍有 emoji 图标——请改用 <OverviewIcon name="…" />');

  // 头部、两个 tab、七处卡片标题、任务状态图标都要走组件
  const usages = template.match(/<OverviewIcon\b/g) || [];
  assert.ok(usages.length >= 9, `OverviewIcon 使用点偏少（${usages.length} 处），头部/tab/卡片标题/任务状态图标是否漏改？`);

  // 图标集本身：24×24 stroke 风格 + currentColor，且任务状态 0~7 都有对应图标
  assert.ok(/viewBox:\s*'0 0 24 24'/.test(script), '图标组件未使用 24×24 网格');
  assert.ok(/stroke:\s*'currentColor'/.test(script), '图标未使用 currentColor，颜色将无法随容器继承');
  for (const name of ['stop', 'hourglass', 'globe', 'pause', 'check', 'clock', 'x', 'ban']) {
    assert.ok(new RegExp(`\\n\\s*${name}:\\s*\\[`).test(script), `ICONS 缺少任务状态图标：${name}（TaskStatus 0~7 必须全覆盖）`);
  }
  // 任务状态映射必须给的是图标名，而不是 emoji 字符
  assert.ok(/icon:\s*'stop'/.test(script) && !/icon:\s*'⏹️'/.test(script),
    'TASK_STATUS_META.icon 仍指向 emoji，模板拿到的 name 会查不到图标');
});

test('顶部大屏配色已去紫，并保留深蓝→亮蓝→青的层次', () => {
  const header = ruleOf('dashboard-header');
  assert.ok(header.includes('linear-gradient'), '头部缺少渐变背景');
  assert.ok(/#0b3d6b/i.test(header) && /#1478c8/i.test(header) && /#17a2b8/i.test(header),
    `头部渐变未使用新的蓝/青色阶：${header}`);
  // 全文件不许再有紫色系（含趋势线渐变与滚动条）；
  // 注释里会写明"原紫色已替换"，故先剥掉注释再查色值
  const codeOnly = src
      .replace(/\/\*[\s\S]*?\*\//g, '')
      .replace(/<!--[\s\S]*?-->/g, '')
      .replace(/(^|[^:])\/\/[^\n]*/g, '$1');
  assert.ok(!/#667eea/i.test(codeOnly) && !/#764ba2/i.test(codeOnly),
    '仍存在旧的紫色渐变（#667eea / #764ba2）——趋势线或滚动条配色未同步');
});

test('三个列表的行不被 flex 压缩（文字不再只显示一半）', () => {
  // 行：必须锁住自然高度；列表：超出部分交给自身滚动
  for (const [itemCls, listCls] of [
    ['recent-item', 'recent-list'],
    ['task-recent-item', 'task-recent-list'],
    ['asset-item', 'asset-list'],
  ]) {
    const item = ruleOf(itemCls);
    assert.ok(/flex-shrink:\s*0/.test(item),
      `.${itemCls} 缺少 flex-shrink:0 —— 行上 overflow:hidden 会让自动最小高度退化为 0，行被压扁后文字只能显示一半`);
    assert.ok(!/flex-shrink:\s*1/.test(item), `.${itemCls} 不应显式允许压缩`);
    const list = ruleOf(listCls);
    assert.ok(/overflow-y:\s*auto/.test(list), `.${listCls} 应为可滚动容器（否则锁住行高后超出的行会被裁掉）`);
    assert.ok(/min-height:\s*0/.test(list), `.${listCls} 需要 min-height:0 才能在固定高度卡片里正常收缩/滚动`);
  }
});

test('漏洞等级占比环形图具备悬停动态效果（扇区 + 图例双向联动）', () => {
  // 扇区本身：进出事件 → 悬停下标
  // 取"绑定 pieSegments 的那个 <circle … />"整段（属性顺序：:style 在 class 之前）
  const segIdx = template.indexOf('v-for="(segment, index) in pieSegments"');
  assert.ok(segIdx > 0, '找不到环形图扇区的 v-for');
  const seg = template.slice(template.lastIndexOf('<circle', segIdx), template.indexOf('/>', segIdx));
  assert.ok(/@mouseenter="hoveredSegment = index"/.test(seg) && /@mouseleave="hoveredSegment = null"/.test(seg),
    '扇区缺少 mouseenter/mouseleave —— 悬停不会有任何反应（用户报障点）');
  assert.ok(/:style="pieSegmentStyle\(index\)"/.test(seg),
    '扇区未使用 pieSegmentStyle —— 加粗/外移/压暗必须走内联 style 才能被 CSS transition 补间');

  // 悬停样式：加粗 + 沿半径外移 + 同色发光 + 其余压暗
  const styleFn = script.slice(script.indexOf('const pieSegmentStyle'), script.indexOf('// 趋势图点坐标计算'));
  for (const key of ['strokeWidth', 'transform', 'opacity', 'filter']) {
    assert.ok(styleFn.includes(key), `pieSegmentStyle 未处理 ${key}，悬停动态效果不完整`);
  }
  assert.ok(/popX/.test(script) && /popY/.test(script), '缺少扇区外移方向计算（popX/popY）');
  assert.ok(/transition:[\s\S]{0,120}transform/.test(ruleOf('pie-segment')),
    '.pie-segment 缺少 transition —— 悬停变化会是硬切换而不是动态过渡');

  // 中心文字：悬停时切换为该等级的数值与占比
  assert.ok(/hoveredStat/.test(template) && /percent/.test(template),
    '环形图中心未随悬停显示等级数量/占比');
  assert.ok(/pointer-events:\s*none/.test(ruleOf('pie-center')),
    '.pie-center 未设 pointer-events:none —— 中心文字会挡住鼠标进出扇区');

  // 图例联动：悬停图例也能激活对应扇区
  assert.ok(/class="legend-item"[\s\S]{0,300}?@mouseenter="hoveredSegment = index"/.test(template),
    '图例未与扇区联动（悬停图例应点亮对应扇区）');
  assert.ok(/legend-item\.is-active/.test(css) && /legend-item\.is-dim/.test(css),
    '缺少图例高亮/压暗样式');
});
