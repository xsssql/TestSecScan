/**
 * 「跳转到POC模板列表」链路护栏（2026-09-24）
 *
 * 由来：扫描结果树右键 → 跳到「POC模板列表」并用该漏洞的 VulnIde 搜索。这条链路跨
 * 三个组件（ScanResult → App.vue → VulnList），**任一处断链都不会报错**，只表现为
 * "点了菜单没反应"或"跳过去了但没搜索"。故把五个要点钉死：
 *
 *   A. 菜单项必须同时存在于**漏洞节点菜单**与 **URL 节点菜单**（用户右键的可能是任一）；
 *   B. 菜单项必须绑定 Click（component 内 $emit，父组件 @click 绑定 handler）；
 *   C. 事件名 emit / on 必须两端一致（本项目没有类型约束，改名不会被编译器发现）；
 *   D. App.vue 必须切到 tab 5（漏洞管理页，其首个子页签即 POC 模板列表）；
 *   E. VulnList 必须切到 `list` 子页签 + 把关键词写进搜索框 + 重置模板范围（否则
 *      "仅看模板"开着时搜索被限制在某模板内，结果常为空 → 用户以为功能没用）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');

const MENU = 'src/components/subcomponent/ScanResult/ContextMenu.vue';
const SCAN_RESULT = 'src/components/ScanResult.vue';
const APP = 'src/App.vue';
const VULN_LIST = 'src/components/VulnList.vue';

const EVENT = 'jump-to-poc-template';

test('菜单项必须同时存在于漏洞节点菜单与 URL 节点菜单', () => {
  const src = read(MENU);
  // 漏洞节点菜单（vuln 模式）与 URL 菜单（默认模式）各出现一次
  const cnt = src.split(`$emit('${EVENT}')`).length - 1;
  assert.equal(
    cnt, 2,
    `「跳转到POC模板列表」必须在漏洞节点菜单与 URL 节点菜单各出现一次（实际 ${cnt} 次）：` +
      '用户右键的可能是漏洞节点也可能是 URL 节点，只做一处会有半数入口没反应',
  );
  assert.ok(
    src.includes('ScanResult.Menu.JumpToPocTemplate'),
    '菜单文案必须走语言键（不得内联中文）',
  );
  assert.ok(
    /defineEmits\(\[[^\]]*'jump-to-poc-template'/.test(src),
    '事件必须登记在 defineEmits 里，否则 Vue 会告警且父组件监听不到',
  );
});

test('ScanResult.vue 必须监听两个菜单实例的跳转事件', () => {
  const src = read(SCAN_RESULT);
  const cnt = src.split('@jump-to-poc-template=').length - 1;
  assert.equal(cnt, 2, `两个 ContextMenu 实例都必须绑定 @jump-to-poc-template（实际 ${cnt} 处）`);
});

test('ScanResult 必须用 vulID（=POC VulnIde）作为关键词', () => {
  const src = read(SCAN_RESULT);
  const start = src.indexOf('const jumpToPocTemplate');
  assert.ok(start > -1, '应存在 jumpToPocTemplate 处理函数');
  const fn = src.slice(start, start + 1800);

  assert.ok(
    /vuln\?\.vulID/.test(fn),
    '必须取 vuln.vulID —— 树节点的 vulID 就是控制器的 VulnIde：' +
      '控制器侧搜索对 VulnIde 单独做 contains（GetGlobalPocPool），同名漏洞可能对应多个 POC，' +
      '按漏洞名搜不精确定位',
  );
  assert.ok(
    fn.includes(`eventBus.emit('${EVENT}'`),
    `必须用 eventBus.emit('${EVENT}') 广播：同一 Tab 上开着多个扫描结果页（2000+ 动态页签），` +
      'props/emit 链会串到别的实例',
  );
  // 漏洞节点菜单的漏洞对象在 vulnContextMenu 上，URL 菜单在 contextMenu 上，两者都要取
  assert.ok(
    /vulnContextMenu\.vulnerability\s*\|\|\s*contextMenu\.vulnerability/.test(fn),
    '必须同时兼容漏洞节点菜单与 URL 节点菜单的选中对象',
  );
});

test('App.vue 必须监听同一事件名并切到 tab 5', () => {
  const src = read(APP);
  assert.ok(
    src.includes(`eventBus.on('${EVENT}'`),
    `App.vue 必须订阅 ${EVENT}（事件名与 ScanResult 的 emit 逐字一致，改名不会被编译器发现）`,
  );
  assert.ok(
    src.includes(`eventBus.off('${EVENT}'`),
    'onUnmounted 必须 off，避免热重载/多实例时 handler 累积',
  );

  const fn = src.slice(src.indexOf('function gotoPocTemplateHandler'));
  assert.ok(fn.length > 0, '应存在 gotoPocTemplateHandler');
  assert.ok(
    /selectTab\(\s*5\s*\)/.test(fn.slice(0, 300)),
    '必须切到 tab 5（漏洞管理页）：POC 模板列表是它的首个子页签',
  );
});

test('VulnList 必须切子页签、写入搜索框、并重置模板范围', () => {
  const src = read(VULN_LIST);
  assert.ok(
    src.includes(`eventBus.on('${EVENT}', applyPocTemplateJump)`),
    'VulnList 必须订阅该事件（带参搜索由它自己接，App.vue 只切页签）',
  );
  assert.ok(
    src.includes(`eventBus.off('${EVENT}', applyPocTemplateJump)`),
    'onUnmounted 必须 off 同一个函数引用（传不同引用等于没解绑）',
  );

  const start = src.indexOf('function applyPocTemplateJump');
  assert.ok(start > -1, '应存在 applyPocTemplateJump');
  const fn = src.slice(start, start + 1600);

  assert.ok(
    /activeMainTab\.value\s*=\s*'list'/.test(fn),
    "必须切到 `list` 子页签（其导航标题 VulnList.Title 即「POC模板列表」）",
  );
  assert.ok(
    /IsScopeTemplateOnly\.value\s*=\s*false/.test(fn),
    '必须关掉「仅看当前模板」：否则 LoadVulnList 会把搜索限制在 currentTemplateId 内，' +
      '用户此前停留在某模板时搜索恒为空',
  );
  assert.ok(
    /currentTemplateId\.value\s*=\s*''/.test(fn),
    '必须清空 currentTemplateId，与 IsScopeTemplateOnly=false 配套（否则范围状态残留）',
  );
  assert.ok(
    /onSearch\(keyword\)/.test(fn),
    '必须调用 onSearch —— 它同时写 searchText（输入框回显）并发 GetVulnList 检索',
  );
  assert.ok(
    /vulnSelectionHistory\.value\s*=\s*\[/.test(fn),
    '必须重置勾选快照：快照按搜索词分组，带旧快照会让控制器重算的勾选态与新搜索词错配',
  );
});

test('关键词必须走载荷回退链，空值不得静默失败', () => {
  const scanSrc = read(SCAN_RESULT);
  const fn = scanSrc.slice(scanSrc.indexOf('const jumpToPocTemplate'), scanSrc.indexOf('const jumpToPocTemplate') + 1800);
  assert.ok(
    fn.includes('MissingVulnIde'),
    '关键词为空时必须提示用户（否则点了菜单毫无反应）',
  );

  const vulnSrc = read(VULN_LIST);
  const jf = vulnSrc.slice(vulnSrc.indexOf('function applyPocTemplateJump'), vulnSrc.indexOf('function applyPocTemplateJump') + 1600);
  assert.ok(
    /payload\?\.keyword\s*\|\|\s*payload\?\.vulnIde\s*\|\|\s*payload\?\.vulnName/.test(jf),
    '应有关键词回退链（keyword → vulnIde → vulnName），单字段缺失时不至于整条链路失效',
  );
});

test('语言包必须补齐新增键（cn/en 同改）', () => {
  for (const lang of ['cn', 'en'] as const) {
    const doc = JSON.parse(read(`GuiConfig/language/${lang}.json`));
    assert.ok(
      doc.ScanResult?.Menu?.JumpToPocTemplate,
      `${lang} 包缺 ScanResult.Menu.JumpToPocTemplate`,
    );
    assert.ok(
      doc.ScanResult?.Alert?.MissingVulnIde,
      `${lang} 包缺 ScanResult.Alert.MissingVulnIde`,
    );
  }
  // 同节既有键不得在合并时被整块覆盖（2026-09-24 实际踩到过）
  for (const lang of ['cn', 'en'] as const) {
    const menu = JSON.parse(read(`GuiConfig/language/${lang}.json`)).ScanResult.Menu;
    for (const k of ['AiBatchAnalyzeAll', 'BatchMark', 'Mark', 'EditTemplate', 'JumpToPocTemplate']) {
      assert.ok(menu[k], `${lang} 包 ScanResult.Menu.${k} 丢失（合并语言包时被整块覆盖过）`);
    }
    const alert = JSON.parse(read(`GuiConfig/language/${lang}.json`)).ScanResult.Alert;
    for (const k of ['MissingTaskOrHashAnalyze', 'MissingTaskOrHashVerify', 'MissingTaskOrVuln']) {
      assert.ok(alert[k], `${lang} 包 ScanResult.Alert.${k} 丢失（合并语言包时被整块覆盖过）`);
    }
  }
});

// ============================================================================
// 编辑模式跳转（2026-10-16）：右键「编辑漏洞模版」（原「跳转到漏洞列表」）
// ============================================================================
//
// 原实现只调 selectUrl（就地选中，页面根本没动）——用户看到的是"点了菜单没反应"。
// 现在：菜单项改名 + 走同一条 eventBus 链路但带 `edit: true`，
// 由 VulnList 在**列表数据到达后**按 VulnIde 找到那一行并进编辑态（editVulnInline 按
// row.PocType 分流到 漏洞配置 / Go 模板 / WASM 模板）。

test('URL 菜单：「编辑漏洞模版」项存在、走语言键、事件名与父组件一致', () => {
  const src = read(MENU);
  assert.ok(src.includes(`$emit('edit-template')`), "URL 菜单必须有「编辑漏洞模版」项（emit edit-template）");
  assert.ok(src.includes('ScanResult.Menu.EditTemplate'), '文案必须走语言键（不得内联中文）');
  assert.ok(!src.includes('ScanResult.Menu.JumpToList'), '旧键 JumpToList 已随菜单项改造移除');
  assert.ok(/defineEmits\(\[[^\]]*'edit-template'/.test(src), 'edit-template 必须登记在 defineEmits');
  const scan = read(SCAN_RESULT);
  assert.ok(scan.includes('@edit-template="editVulnTemplate"'), 'ScanResult 必须绑定 edit-template → editVulnTemplate');
  assert.ok(scan.includes('const editVulnTemplate'), '必须存在 editVulnTemplate 处理函数');
  assert.ok(!scan.includes('jumpToVulnList'), '旧的就地选中实现（jumpToVulnList）不得残留');
});

test('编辑模式跳转必须带 edit:true 与 VulnIde；审计规则来源要明确提示而不是空搜', () => {
  const src = read(SCAN_RESULT);
  const fn = src.slice(src.indexOf('const editVulnTemplate'), src.indexOf('const jumpToPocTemplate'));
  assert.ok(/edit:\s*true/.test(fn), '必须带 edit:true —— VulnList 据此在数据到达后进编辑态');
  assert.ok(/vuln\?\.vulID/.test(fn), '必须用 vulID（=POC VulnIde）定位模版');
  assert.ok(/audit-rule-/.test(fn) && fn.includes('AuditRuleNotPoc'),
    '代码审计规则来源（audit-rule-*）不是 POC 模版：必须提示去「代码审计规则」编辑，而不是让用户对着空列表');
  assert.ok(fn.includes('MissingVulnIde'), '关键词为空时必须提示用户');
});

test('VulnList 必须在数据到达后消费待编辑模版，且按 PocType 分流', () => {
  const src = read(VULN_LIST);
  assert.ok(src.includes('const pendingEditVuln'), '必须有 pendingEditVuln 状态（跳转时列表可能还没有那一行）');
  const jump = src.slice(src.indexOf('function applyPocTemplateJump'), src.indexOf('function applyPocTemplateJump') + 2200);
  assert.ok(/payload\?\.edit\s*===\s*true/.test(jump), 'applyPocTemplateJump 必须识别 edit 模式');
  const data = src.slice(src.indexOf('function GetVulnList'), src.indexOf('function GetVulnList') + 2000);
  assert.ok(/pendingEditVuln\.value/.test(data) && data.includes('editVulnInline(row)'),
    '列表数据到达后必须消费 pendingEditVuln → editVulnInline(row)（它按 row.PocType 分流编辑器）');
  assert.ok(data.includes('VulnList.Jump.EditNotFound'),
    '找不到模版时要明确提示（模版已删除），不得静默');
});
