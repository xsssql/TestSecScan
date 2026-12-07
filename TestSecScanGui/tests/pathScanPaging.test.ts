/**
 * pathScanPaging.test.ts —— 「目录字典」每页条数自适应（2026-09-20）
 *
 * 用户诉求："默认只显示 10 条，窗口高时列表下半部分全是空的；窗口矮时 10 条差不多；
 * 条数能不能在初始化时自动适应？行高再稍微高一点。"
 *
 * 这里钉住三件事：
 *  1. 条数 = (容器高 - 表头高) / 行高，向下取整并钳制到 [10, 100]；
 *  2. 测不到高度（clientHeight=0：隐藏页签/首帧未布局）必须回落到下限，**不能返回 0**
 *     —— 返回 0 会让表格空白，比原来的 10 条更糟；
 *  3. 行高/表头高常量与 CSS **逐字镜像**：它们决定"一屏放几行"，CSS 改了常量不改
 *     就会静默少显示一行（或留出空白），故用源码级护栏钉住。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  DIR_TABLE_ROW_H,
  DIR_TABLE_HEAD_H,
  DIR_PAGE_SIZE_BASE,
  DIR_PAGE_SIZE_MIN,
  DIR_PAGE_SIZE_MAX,
  rowsPerPageForHeight,
  mergePageSizeOptions,
} from '../src/components/js/utils/pathScanPaging.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const css = readFileSync(p('../src/components/css/PathScan/PathScan.css'), 'utf8');
const vue = readFileSync(p('../src/components/PathScan.vue'), 'utf8');

// ───────────────── ① 条数计算 ─────────────────

test('条数 = (容器高 - 表头) / 行高，向下取整', () => {
  // 表头 35 + 10 行 × 33 = 365 → 正好 10 行
  assert.equal(rowsPerPageForHeight(DIR_TABLE_HEAD_H + DIR_TABLE_ROW_H * 10), 10);
  // 再多 32px（不足一行）仍是 10 行：宁可少一行，也不让最后一行被裁一半
  assert.equal(rowsPerPageForHeight(DIR_TABLE_HEAD_H + DIR_TABLE_ROW_H * 10 + 32), 10);
  // 多 33px → 11 行
  assert.equal(rowsPerPageForHeight(DIR_TABLE_HEAD_H + DIR_TABLE_ROW_H * 11), 11);
});

test('窗口变矮 → 停在下限 10（用户明确："变矮的时候 10 条就差不多"）', () => {
  // 只放得下 3 行也不给 3：那会变成"半屏列表"，不如给 10 行 + 滚动条
  assert.equal(rowsPerPageForHeight(DIR_TABLE_HEAD_H + DIR_TABLE_ROW_H * 3), DIR_PAGE_SIZE_MIN);
  assert.equal(rowsPerPageForHeight(200), DIR_PAGE_SIZE_MIN);
});

test('测不到高度必须回落到下限，不能返回 0（否则表格整块空白）', () => {
  for (const bad of [0, -1, NaN, Infinity, undefined as unknown as number, null as unknown as number]) {
    assert.equal(rowsPerPageForHeight(bad as number), DIR_PAGE_SIZE_MIN, `高度=${String(bad)} 应回落下限`);
  }
  // 行高异常（0/负数）同理
  assert.equal(rowsPerPageForHeight(800, { rowH: 0 }), DIR_PAGE_SIZE_MIN);
});

test('超高窗口封顶 100 行（与下拉档位上限一致，避免一次拉几百行）', () => {
  assert.equal(rowsPerPageForHeight(DIR_TABLE_HEAD_H + DIR_TABLE_ROW_H * 500), DIR_PAGE_SIZE_MAX);
});

test('下限/上限可覆盖（参数化，便于以后按场景调）', () => {
  assert.equal(rowsPerPageForHeight(200, { min: 5 }), 5);
  assert.equal(rowsPerPageForHeight(2000, { max: 20 }), 20);
});

// ───────────────── ② 下拉选项 ─────────────────

test('选项 = 既有档位 ∪ 当前值（自适应值不在档位里也要能显示，否则 select 空白）', () => {
  assert.deepEqual(mergePageSizeOptions(DIR_PAGE_SIZE_BASE, 10), [2, 10, 20, 50, 100]);
  assert.deepEqual(mergePageSizeOptions(DIR_PAGE_SIZE_BASE, 23), [2, 10, 20, 23, 50, 100], '23 应插进正确位置');
  assert.deepEqual(mergePageSizeOptions(DIR_PAGE_SIZE_BASE, 150), [2, 10, 20, 50, 100, 150]);
  // 脏输入不得产生 0/NaN/重复项
  assert.deepEqual(mergePageSizeOptions([2, 2, 0, NaN as unknown as number, 10], 10), [2, 10]);
  assert.deepEqual(mergePageSizeOptions(null, 15), [15]);
  assert.deepEqual(mergePageSizeOptions(DIR_PAGE_SIZE_BASE, 0), [2, 10, 20, 50, 100], '0/NaN 当前值不并入');
  assert.deepEqual(mergePageSizeOptions(DIR_PAGE_SIZE_BASE, NaN), [2, 10, 20, 50, 100]);
});

// ───────────────── ③ 与 CSS 的镜像（改了 CSS 必须同步常量） ─────────────────

test('行高/表头高常量与 CSS 逐字镜像（决定"一屏放几行"）', () => {
  // .table-body td：padding 7+7 + line-height 18 + border-bottom 1 = 33
  const td = css.match(/\.table-body td\s*\{([^}]*)\}/)?.[1] || '';
  const tdPad = td.match(/padding:\s*(\d+)px/);
  const tdLh = td.match(/line-height:\s*(\d+)px/);
  assert.ok(tdPad && tdLh, '未能在 CSS 中解析 .table-body td 的 padding/line-height');
  const rowH = Number(tdPad![1]) * 2 + Number(tdLh![1]) + 1;
  assert.equal(rowH, DIR_TABLE_ROW_H,
    `.table-body td 算出 ${rowH}px，而 DIR_TABLE_ROW_H=${DIR_TABLE_ROW_H} —— 改了 CSS 行高必须同步常量`);

  // .table-header th：padding 8+8 + line-height 18 + border-bottom 1 = 35
  const th = css.match(/\.table-header th\s*\{([^}]*)\}/)?.[1] || '';
  const thPad = th.match(/padding:\s*(\d+)px/);
  const thLh = th.match(/line-height:\s*(\d+)px/);
  assert.ok(thPad && thLh, '未能在 CSS 中解析 .table-header th 的 padding/line-height');
  const headH = Number(thPad![1]) * 2 + Number(thLh![1]) + 1;
  assert.equal(headH, DIR_TABLE_HEAD_H,
    `.table-header th 算出 ${headH}px，而 DIR_TABLE_HEAD_H=${DIR_TABLE_HEAD_H} —— 改了 CSS 必须同步常量`);

  // line-height 必须是显式的：由字体默认行距决定时会浮动，常量就不成立
  assert.ok(/\.table-body td[^{]*\{[^}]*line-height:/.test(css), '行高必须显式设 line-height');
});

test('模板页签同款自适应：容器无内联高度 + 客户端分页只重切不重取', () => {
  // 2026-09-20 补齐（此前只改了目录字典，模板页签仍是内联 400px）
  const tplBoxTag = vue.match(/<div class="table-container" ref="tplTableBox"[^>]*>/)?.[0] || '';
  assert.ok(tplBoxTag, '未找到模板容器（应为 class="table-container" ref="tplTableBox"）');
  assert.ok(!/style="[^"]*height/.test(tplBoxTag), '模板容器仍有内联高度 —— 窗口变高时同样会留白');
  assert.ok(vue.includes('const templatePageSizeOptions'), '模板条数下拉缺"档位 ∪ 自适应值"选项（会显示空白）');
  assert.ok(/v-for="n in templatePageSizeOptions"/.test(vue), '模板条数下拉未改为动态选项');
  // 客户端分页：改条数只需重切（不得像目录字典那样重新请求后端）
  const applyFn = vue.match(/function applyAutoTemplatePageSize\(\): void \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(applyFn.includes('if (h <= 0) return'), '模板侧同样要"容器不可见时不动条数"');
  assert.ok(!applyFn.includes('SearchLoadDirectoryList'), '模板列表是客户端分页，改条数不该重新请求后端');
  assert.ok(vue.includes('tplBoxObserver?.disconnect()'), '卸载时未断开模板观察器');
});

test('容器必须由 flex 吃满高度，且不得再有内联写死高度', () => {
  assert.ok(/\.table-container\s*\{[^}]*flex:\s*1/.test(css), '.table-container 应 flex:1 吃满剩余空间');
  assert.ok(/\.table-container\s*\{[^}]*overflow:\s*auto/.test(css), 'overflow:auto 须在容器上（sticky 表头依赖它）');
  // 只针对**目录字典**容器（本轮改动范围）：内联 height 会覆盖 flex，窗口变高时又会留空
  const dirBoxTag = vue.match(/<div class="table-container" ref="dirTableBox"[^>]*>/)?.[0] || '';
  assert.ok(dirBoxTag, '未找到目录字典容器（应为 class="table-container" ref="dirTableBox"）');
  assert.ok(!/style="[^"]*height/.test(dirBoxTag),
    '目录字典容器又出现了内联写死高度 —— 会覆盖 flex，窗口变高时列表下半部分又会空');
});

test('面板接线：首次请求前先按容器高度定条数 + 手动选档位后退出自适应', () => {
  // 顺序：nextTick（等布局）→ 取实测高度 → 才发第一次请求
  const mount = vue.match(/onMounted\(async[\s\S]*?\n\}\)/)?.[0] || '';
  const nextTickAt = mount.indexOf('await nextTick()');
  // 用"赋值给 dirPageSize"来定位，而不是函数名：注释里也会提到 autoDirPageSize()
  const autoAt = mount.indexOf('dirPageSize.value = autoDirPageSize()');
  const firstReqAt = mount.indexOf('SearchLoadDirectoryList(1)');
  assert.ok(nextTickAt >= 0 && autoAt > nextTickAt && firstReqAt > autoAt,
    '必须"等布局 → 算条数 → 再请求"，否则第一页仍按 10 条请求（用户看到的还是 10 行）');
  // 手动选档位 → 退出自适应（显式选择优先，不被窗口变化覆盖）
  const changeFn = vue.match(/const changeDirPageSize = \(\) => \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(changeFn.includes('dirPageSizeAuto.value = false'), '手动改档位后必须退出自适应');
  // 容器是 v-if 的，观察器要跟随 ref 重新挂（否则切页签回来自动适应静默失效）
  assert.ok(/watch\(dirTableBox/.test(vue), 'ResizeObserver 必须跟随 dirTableBox 重新挂载');
  assert.ok(vue.includes('dirBoxObserver?.disconnect()'), '卸载时未断开观察器');
  // 条数变了才重新请求（防抖 + 值比较），避免拖窗口刷爆后端
  assert.ok(/if \(want === dirPageSize\.value\) return/.test(vue), '条数没变时不应重新请求');
});

test('面板不可见时不得按"测不到高度"把条数改成下限（切走页签不能悄悄改条数）', () => {
  // 外层面板是 v-show：切到别的功能页时容器 clientHeight=0。若此时仍走
  // "回落下限" 分支，用户切走一次就会把 23 条改成 10 条，并多发一次请求。
  const applyFn = vue.match(/function applyAutoDirPageSize\(\): void \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(applyFn.includes('if (h <= 0) return'),
    'applyAutoDirPageSize 必须先判 h <= 0 直接返回（隐藏时不改条数）');
  // 首次拿到真实高度要立即应用，不能等防抖（否则打开页面先看到 10 行再跳变）
  const schedFn = vue.match(/function scheduleAutoDirPageSize\(\): void \{[\s\S]*?\n\}/)?.[0] || '';
  assert.ok(schedFn.includes('!dirSizeMeasured') && schedFn.indexOf('applyAutoDirPageSize()') < schedFn.indexOf('setTimeout'),
    '首次真实测量应立即应用，防抖只用于后续窗口变化');
});
