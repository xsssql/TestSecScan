/**
 * 「批量分享到 POC 商店：全选 = 当前生效过滤规则下的全部 POC」GUI 侧接线护栏（2026-10-11）
 *
 * 由来：POC 模板列表的全选分享原先由**前端自己拼清单**（`currentSelectedVulnIdes()` 只遍历
 * `vulnerabilities.value`，即当前页 20 条），于是"未搜关键字 + 全选"这种最需要整库分享的场景，
 * 实际只分享了当前页那 20 条 —— 提示里还写着"已提交 N 个"，用户无从察觉。
 *
 * 正确口径：全选时前端**不再拼清单**，只把"生效中的过滤规则"（搜索词 / 模板范围 / 仅显示未上架
 * / 多维勾选快照）交回控制器，由控制器用与列表分页**同一份**管线解析全量 POC（跨页）。
 *
 * 控制器侧由 `TestSecController/dispatch/PocMarketShareSelectAll_test.go` 钉；
 * 本文件钉的是 GUI 这一半 —— 前端悄悄退回"只发当前页"不会有任何编译期/运行期报错，
 * 只有源码级断言能拦住。
 *
 * 手法与既有 `caPocCountWiring.test.ts` 一致：读 .vue 源码，切函数体后断言形态。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const panel = readFileSync(
  new URL('../src/components/VulnList.vue', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'),
  'utf8'
);

/** 截取顶层函数体：从签名到行首 "}"（窗口由花括号结构决定，不用字符窗口） */
function cutFn(src: string, signature: string): string {
  const start = src.indexOf(signature);
  assert.ok(start >= 0, `未找到函数签名 ${signature}`);
  const rest = src.slice(start);
  const end = rest.indexOf('\n}\n');
  return end > 0 ? rest.slice(0, end) : rest;
}

const shareFn = cutFn(panel, 'function shareToMarket(');
const loadFn = cutFn(panel, 'async function LoadVulnList(');

test('全选判定必须来自「全局全选」状态，不能用「本页都勾了」代替', () => {
  assert.ok(
    /const\s+selectAll\s*=\s*isGlobalSelectAll\.value/.test(shareFn),
    'shareToMarket 未从 isGlobalSelectAll 取全选态：若改用 isAllSelected（当前页逐行 Checked），' +
      '用户只是把当前页 20 条逐行勾满、并未点全选，也会被当成全选 ⇒ 分享出整库（远超用户所见）'
  );
  assert.ok(
    !/const\s+selectAll\s*=\s*isAllSelected\.value/.test(shareFn),
    'shareToMarket 用了 isAllSelected（页面逐行勾选）当作全选：口径错误，必须用 isGlobalSelectAll'
  );
});

test('全选时清单必须留空，交回控制器解析（不得再拼"当前页 20 条"）', () => {
  assert.ok(
    /const\s+ides\s*=\s*selectAll\s*\?\s*\[\]\s*:\s*currentSelectedVulnIdes\(\)/.test(shareFn),
    '全选分支未留空清单：退回"前端只发当前页"即老缺陷复现（未搜关键字+全选只分享 20 条）'
  );
});

test('全选时不得因清单为空而误报"请先勾选"', () => {
  assert.ok(
    /if\s*\(\s*!selectAll\s*&&\s*!ides\.length\s*\)/.test(shareFn),
    '空清单判定必须与 !selectAll 成对：全选时 ides 本就是空的，漏了 !selectAll 会让全选分享被自己挡下'
  );
});

test('载荷必须带齐"生效中的过滤规则"：搜索词 / 模板范围 / 仅显示未上架 / 勾选快照', () => {
  assert.ok(/SelectAll:\s*selectAll/.test(shareFn), '请求未带 SelectAll：控制器无从区分全选口径');
  assert.ok(/SearchKey:\s*searchText\.value/.test(shareFn), '请求未带 SearchKey：全选无法按当前搜索词收敛');
  assert.ok(
    /MarketOnlyUnlisted:\s*marketOnlyUnlisted\.value/.test(shareFn),
    '请求未带 MarketOnlyUnlisted：开启"仅显示未上架POC"时，分享会包含用户列表里根本看不到的 POC'
  );
  assert.ok(
    /SelectionHistory:\s*calcCondition\.SelectionHistory/.test(shareFn),
    '请求未带 SelectionHistory：全选减手动取消项（跨页排除）会失效'
  );
  // TemplateId 必须锚在"比较左值 + 与列表同口径"上：只查 currentTemplateId 出现过，
  // 改成无条件 `TemplateId: currentTemplateId.value` 照样绿 —— 那是假的同口径证明。
  assert.ok(
    /TemplateId:\s*IsScopeTemplateOnly\.value\s*\?/.test(shareFn),
    'shareToMarket 的 TemplateId 未按 IsScopeTemplateOnly 门控：非"仅看模板"范围时会去查模板内 POC，' +
      '与列表展示的全局库口径分叉'
  );
  assert.ok(
    /const\s+finalTemplateId\s*=\s*IsScopeTemplateOnly\.value\s*\?\s*TemplateId\s*:\s*""/.test(loadFn),
    'LoadVulnList 的模板门控形态变了：分享侧与列表侧必须继续按同一条件决定是否传 TemplateId'
  );
});

test('分享请求只有一份构造点（右键二级菜单与面板事件共用同一入口）', () => {
  const buildSites = panel.split("CommandA: 'SharePocToMarket'").length - 1;
  assert.equal(
    buildSites,
    1,
    `SharePocToMarket 请求有 ${buildSites} 处构造点：两处各写一份必然漂移（一处补了新过滤条件、另一处没补）`
  );
  assert.ok(
    panel.includes('@share-to-market="shareToMarket"'),
    '面板的"分享到市场"事件未接到 shareToMarket（该入口会退回旧行为）'
  );
  const ctxFn = cutFn(panel, 'function ctxShareToMarket(');
  assert.ok(
    ctxFn.includes('shareToMarket(vip)'),
    '右键"批量分享到POC商店"未复用 shareToMarket：右键入口会丢全选口径'
  );
  // 二级菜单（免费 / VIP）必须都指向同一入口
  assert.ok(
    panel.includes('ctxShareToMarket(0)') && panel.includes('ctxShareToMarket(1)'),
    '右键二级菜单（免费 POC / VIP POC）未同时接线到 shareToMarket'
  );
});

test('全选不得再发控制器未注册的 ToggleBatchSelectAll（勾选状态随 SelectionHistory 下发）', () => {
  assert.ok(
    !/CommandA:\s*['"]ToggleBatchSelectAll['"]/.test(panel),
    'VulnList.vue 仍在发送 ToggleBatchSelectAll：控制器没有该指令，日志会出现「命令未找到: MainGui/ToggleBatchSelectAll」；' +
      '勾选状态已经通过 SelectionHistory 随列表/批量请求下发，不需要单独通知'
  );
});

test('分享请求后只提示"正在提交"，成功/失败以后端 SharePocToMarketResult 为准', () => {
  assert.ok(
    /ShareSubmittingCount/.test(shareFn) || /ShareSubmittingAll/.test(shareFn),
    'shareToMarket 点击后未提示"正在提交"（仍可能在请求刚发出时弹成功）'
  );
  assert.ok(
    !/ShareSubmittedCount|ShareSubmittedAll|PocSubmitted/.test(shareFn),
    'shareToMarket 不得在收到后端结果前使用"已提交/成功"文案'
  );
  const resultIdx = panel.indexOf("case 'SharePocToMarketResult'");
  assert.ok(resultIdx >= 0, '未找到 SharePocToMarketResult 处理分支');
  const resultBlock = panel.slice(resultIdx, resultIdx + 900);
  assert.ok(
    /d\.message/.test(resultBlock),
    'SharePocToMarketResult 成功/失败文案必须优先使用后端返回的 d.message（含真实成功/失败数量）'
  );
});
