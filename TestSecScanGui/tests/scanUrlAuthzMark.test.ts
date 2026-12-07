/**
 * 扫描URL 表格「标记」功能护栏（2026-10-15）
 *
 * 用户口径（原话）：
 *   "新建Web任务>扫描URL 在这个URL的表格中 添加一个鼠标右键 标记>标记为高权限账号、标记为低权限账户(二级菜单)，
 *    这个标记功能是需要直接将勾选的数据包直接进行标记的，后期用于自动越权测试，然后再表格中增加一个字段 标记，
 *    然后在鼠标右键再增加一个 筛选>仅显示未被标记数据包、仅显示高权限账号包、仅显示低权限包、显示全部包(默认选中这种…)"
 *
 * 这条功能的缺陷都是"不报错、只表现为行为不对"，故用源码级护栏钉住 6 件事：
 *  ① 表格有「标记」列（走语言包 labelKey，其余列是字段名/缩写不进包）；
 *  ② 右键主菜单挂了两组二级菜单（标记 / 筛选），且二级浮层用独立 fixed 层（不撑高一级菜单）；
 *  ③ 标记**作用于勾选的数据包**（一条都没勾选时退回鼠标右键所在行）——用户明确要求的口径；
 *  ④ 筛选四项齐全 + **默认「显示全部包」**，并且真的参与表格数据过滤（displayData 计算链）；
 *  ⑤ 标记随任务配置持久化：GUI 采集 HttpAuthzMarks → 控制器结构体同名镜像 + 深拷贝重建 map
 *    （map 是引用类型，漏了深拷贝会让拷贝出来的任务与源任务共享同一张标记表）；
 *  ⑥ 中英双语键齐备（含占位符序列一致）+ 暗色配色覆盖。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const scanUrlVue = read('../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue');
const scanUrlCss = read('../src/components/css/NewWebTask/HTTP_ScanUrl.css');
// 暗色覆盖分两层：自动层（生成物）+ 手工层 theme-dark.css（语义标记类由它负责）
const darkCss = read('../src/theme/theme-dark-auto.css') + read('../src/theme/theme-dark.css');
const newTaskVue = read('../src/components/NewWebTask.vue');
const webTaskType = read('../src/components/type/WebTaskType.ts');
const ctlTaskWebType = read('../../TestSecController/config/taskWebType.go');
const ctlTaskList = read('../../TestSecController/config/TaskList.go');
const ctlPackHandle = read('../../TestSecController/common/WebTaskPackHandle.go');
const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
const en = JSON.parse(read('../GuiConfig/language/en.json'));

test('① 表格新增「标记」列（语言包标签 + 单元格胶囊渲染）', () => {
  assert.match(scanUrlVue, /key:\s*'AuthzMark',\s*labelKey:\s*'common\.authzMarkCol'/,
    'tableColumns 缺 AuthzMark 列（key/labelKey）');
  // 列标题必须走 colLabel（本表其余列是 Domain/URL 这类字段名，不进语言包）
  assert.match(scanUrlVue, /colLabel\(column\)/, '表头未用 colLabel 解析列标题');
  assert.match(scanUrlVue, /colLabel\(col\)/, '列设置菜单未用 colLabel 解析列标题');
  // 单元格：高/低权限胶囊按 AuthzMark 条件渲染（2026-10-21 起同列还可能有根域名胶囊，故外层是分组容器）
  assert.match(scanUrlVue, /v-else-if="column\.key === 'AuthzMark'"/, '标记列未按 AuthzMark 列渲染');
  assert.match(scanUrlVue, /v-if="item\.AuthzMark"[\s\S]{0,240}authzMarkClass\(item\.AuthzMark\)/, '标记列未按 AuthzMark 条件渲染高/低权限胶囊');
  assert.match(scanUrlVue, /class="authz-mark-cell"[\s\S]{0,200}authzMarkClass\(item\.AuthzMark\)/, '标记列未挂胶囊配色 class');
  // 行上带 data-ide（右键兜底定位行）—— 与右键菜单里的 data-ide 读取必须成对存在
  assert.match(scanUrlVue, /:data-ide="item\.IdeTraffic"/, '行上缺 data-ide，右键无法定位所在行');
  assert.match(scanUrlVue, /getAttribute\('data-ide'\)/, 'showContextMenu 未记录右键所在行');
});

test('①.1 标记行底色（高/低各自一色，且不压过 hover 与当前行高亮）', () => {
  // 行 class 由 AuthzMark 驱动
  assert.match(scanUrlVue, /'row-mark-high': item\.AuthzMark === 'high'/, '高权限标记行未挂 row-mark-high');
  assert.match(scanUrlVue, /'row-mark-low': item\.AuthzMark === 'low'/, '低权限标记行未挂 row-mark-low');
  // 浅色两条 + 暗色两条
  assert.match(scanUrlCss, /\.row-mark-high\s*\{\s*background-color:\s*#[0-9a-f]{6}/i, '缺 .row-mark-high 浅色底色');
  assert.match(scanUrlCss, /\.row-mark-low\s*\{\s*background-color:\s*#[0-9a-f]{6}/i, '缺 .row-mark-low 浅色底色');
  assert.match(darkCss, /\[data-tss-base=['\"]?dark['\"]?\]\s*\.row-mark-high\s*\{[^}]*!important/, '缺 .row-mark-high 暗色覆盖');
  assert.match(darkCss, /\[data-tss-base=['\"]?dark['\"]?\]\s*\.row-mark-low\s*\{[^}]*!important/, '缺 .row-mark-low 暗色覆盖');
  // 关键约束：标记底色只能是**单类**选择器 —— 一旦写成 .table-row.row-mark-high（0,2,0）就会
  // 与既有 `.table-row:hover` / `.table-row.row-selected` 打平甚至压过，鼠标划过时看不出悬停、
  // 当前查看的行也丢了蓝色高亮。
  assert.ok(!/\.table-row\.row-mark-/.test(scanUrlCss),
    '标记底色不得用 `.table-row.row-mark-*`（会与 hover/row-selected 抢优先级）；保持单类，让交互态优先');
});

test('①.2 标记反选：整批已是该角色时再点一次 = 取消', () => {
  const m = scanUrlVue.match(/function markCheckedRows\(role: AuthzMarkRole\): void \{[\s\S]*?\n\}/);
  assert.ok(m, '缺 markCheckedRows');
  const body = m[0];
  assert.match(body, /rows\.every\(\(r: any\) => String\(r\.AuthzMark \|\| ''\) === role\)/,
    '反选判定缺失：必须判断"目标行是否全部已是该角色"');
  assert.match(body, /const next: AuthzMarkRole = role && allAlreadyRole \? '' : role/,
    '反选动作缺失：全部已标记时应置空（取消），否则统一置为该角色');
  assert.match(body, /r\.AuthzMark = next/, '未按反选结果写入 AuthzMark');
  // 取消时要给"已取消 N 条：角色"的提示（否则用户不知道刚才那一点是标记还是取消）
  assert.match(body, /t\('common\.authzMarkUnmarked', \{ n: rows\.length, role: authzMarkText\(role\) \}\)/,
    '反选取消时缺提示文案');
});

test('①.3 取消全部标记（整表清理 + 筛选复位）', () => {
  assert.match(scanUrlVue, /@click="clearAllMarks\(\)"/, '标记二级菜单缺「取消全部标记」入口');
  const m = scanUrlVue.match(/function clearAllMarks\(\): void \{[\s\S]*?\n\}/);
  assert.ok(m, '缺 clearAllMarks');
  const body = m[0];
  // 范围是整表（不是 displayData）：用户在"仅显示高权限"筛选下点它，期望整表都没标记
  assert.match(body, /props\.HttpTaskListTableData/, '取消全部标记必须覆盖整表（不能用 displayData 只清可见行）');
  assert.ok(!/displayData\.value/.test(body), '取消全部标记不得按可见行清理（筛选下会漏清）');
  // 清完必须复位筛选，否则表格瞬间变空像"数据被删了"
  assert.match(body, /setMarkFilter\('all'\)/, '取消全部标记后必须把筛选复位为「显示全部包」');
  assert.match(body, /t\('common\.authzMarkClearAllDone', \{ n \}\)/, '缺"已取消全部标记"提示');
});

test('② 右键菜单两组二级菜单（标记 / 筛选）', () => {
  for (const which of ['mark', 'filter']) {
    assert.match(scanUrlVue, new RegExp(`openCtxSub\\('${which}', \\$event\\)`), `主菜单缺「${which}」二级菜单入口`);
    assert.match(scanUrlVue, new RegExp(`ctxSub\\.which === '${which}'`), `缺「${which}」二级浮层`);
  }
  // 二级浮层必须是独立 fixed 层（class 与既有两个二级菜单一致），否则会撑高一级菜单
  assert.match(scanUrlVue, /v-show="ctxSub\.which === 'mark'"[\s\S]{0,200}class="submenu-fixed"/, '标记二级菜单未用 submenu-fixed 浮层');
  assert.match(scanUrlVue, /v-show="ctxSub\.which === 'filter'"[\s\S]{0,200}class="submenu-fixed"/, '筛选二级菜单未用 submenu-fixed 浮层');
});

test('③ 标记直接作用于「勾选的数据包」（用户口径）', () => {
  const m = scanUrlVue.match(/function markTargetRows\(\): any\[\] \{[\s\S]*?\n\}/);
  assert.ok(m, '缺 markTargetRows()');
  assert.match(m[0], /filter\(\(r: any\) => r\.Selected\)/, '标记目标必须先取勾选行（用户明确："直接将勾选的数据包进行标记"）');
  assert.match(m[0], /ctxRowIde\.value/, '一条都没勾选时应退回鼠标右键所在行');
  // 三个动作（高/低/清除）都要接线到 markCheckedRows
  for (const role of ["'high'", "'low'", "''"]) {
    assert.match(scanUrlVue, new RegExp(`markCheckedRows\\(${role.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\)`), `缺标记动作 ${role}`);
  }
  // 标记写入行字段（与类型定义一致）；写入的是**反选后的结果** next（见 ①.2）
  assert.match(scanUrlVue, /r\.AuthzMark = next/, '标记未写入 AuthzMark 字段');
  assert.match(webTaskType, /AuthzMark\?:\s*'' \| 'high' \| 'low'/, 'HttpTrafficRow 缺 AuthzMark 字段定义');
});

test('④ 筛选四项齐全 + 默认「显示全部包」+ 真正参与过滤', () => {
  assert.match(scanUrlVue, /const markFilter = ref<'all' \| 'unmarked' \| 'high' \| 'low'>\('all'\)/,
    '标记筛选状态缺省值必须是 all（默认显示全部包）');
  for (const which of ['unmarked', 'high', 'low', 'all']) {
    assert.match(scanUrlVue, new RegExp(`setMarkFilter\\('${which}'\\)`), `筛选菜单缺 ${which} 项`);
  }
  // 四项文案都用 $t（不硬编码）
  assert.match(scanUrlVue, /\$t\('common\.authzFilterUnmarked'\)/);
  assert.match(scanUrlVue, /\$t\('common\.authzFilterHigh'\)/);
  assert.match(scanUrlVue, /\$t\('common\.authzFilterLow'\)/);
  assert.match(scanUrlVue, /\$t\('common\.authzFilterAll'\)/);
  // 过滤真的生效：displayData 是 computed，按 markFilter 过滤 filteredData
  assert.match(scanUrlVue, /const displayData = computed<any\[\]>\(\(\) => \{[\s\S]*?markFilter\.value[\s\S]*?\n\}\)/,
    'displayData 未按 markFilter 过滤（筛选菜单会点了没反应）');
  // 当前生效项要打勾（否则用户看不出"现在筛的是哪一档"）
  assert.match(scanUrlVue, /'menu-item-checked': markFilter === 'all'/, '筛选菜单未标出当前生效项');
  assert.match(scanUrlCss, /\.menu-item-checked/, '缺当前生效项样式');
});

test('⑤ 标记随任务配置持久化（GUI 采集 + 控制器镜像 + 深拷贝）', () => {
  // GUI 采集：只收已标记的行，键=数据包标识
  assert.match(newTaskVue, /const HttpAuthzMarks: Record<string, string> = \{\}/, 'collectAllPageData 未采集 HttpAuthzMarks');
  assert.match(newTaskVue, /HttpAuthzMarks\[item\.IdeTraffic\] = role/, '未按数据包标识写入标记');
  assert.match(newTaskVue, /^\s*HttpAuthzMarks,$/m, '采集结果未并入任务配置 Data');
  // 回填（编辑任务）：配置 → 待应用表 → 行到达后补应用
  assert.match(newTaskVue, /let pendingAuthzMarks: Record<string, string> = \{\}/, '缺标记回填的待应用表');
  assert.match(newTaskVue, /applyPendingAuthzMarks\(\)/, '缺消息回填时的标记应用调用');
  // 控制器镜像：两个结构体同名字段（json tag 必须一致，否则落库 JSON 里读不回来）
  for (const [name, src] of [['taskWebType.go', ctlTaskWebType], ['TaskList.go', ctlTaskList]] as const) {
    assert.match(src, /HttpAuthzMarks\s+map\[string\]string\s+`json:"HttpAuthzMarks"/, `${name} 缺 HttpAuthzMarks 镜像字段`);
  }
  // 深拷贝必须重建 map（值拷贝只复制引用 → 两任务共享同一张标记表）
  assert.match(ctlPackHandle, /dst\.HttpAuthzMarks = make\(map\[string\]string, len\(src\.HttpAuthzMarks\)\)/,
    'DeepCopyTask 未重建 HttpAuthzMarks（拷贝出的任务会与源任务共享标记表）');
});

test('⑥ 中英双语键齐备（占位符序列一致）+ 暗色配色', () => {
  const keys = ['authzMarkSub', 'authzMarkHigh', 'authzMarkLow', 'authzMarkClear', 'authzMarkCol',
    'authzMarkHighShort', 'authzMarkLowShort', 'authzMarkCellTip', 'authzMarkNoSelection',
    'authzMarkDone', 'authzMarkCleared', 'authzFilterSub', 'authzFilterUnmarked',
    'authzFilterHigh', 'authzFilterLow', 'authzFilterAll',
    // 2026-10-16 追加：反选提示 + 取消全部标记（含提示与"无标记"分支）
    'authzMarkHighTip', 'authzMarkLowTip', 'authzMarkUnmarked',
    'authzMarkClearAll', 'authzMarkClearAllTip', 'authzMarkClearAllDone', 'authzMarkClearAllNone',
    // 2026-10-16 追加：低权限标记的"同 URL 去重"提示
    'authzMarkDupSkipped', 'authzMarkDupAllSkipped'];
  const seq = (s: string) => (s.match(/\{[a-zA-Z0-9_]+\}/g) || []).join(',');
  for (const k of keys) {
    const c = cn.common?.[k];
    const e = en.common?.[k];
    assert.ok(c, `cn.json 缺 common.${k}`);
    assert.ok(e, `en.json 缺 common.${k}`);
    assert.equal(seq(e), seq(c), `common.${k} 的中英占位符序列不一致（会串位）`);
  }
  assert.equal(cn.common.authzMarkHigh, '标记为高权限账号');
  assert.equal(cn.common.authzMarkClearAll, '取消全部标记');
  assert.equal(en.common.authzMarkClearAll, 'Clear all marks');
  assert.equal(cn.common.authzMarkLow, '标记为低权限账户');
  assert.equal(cn.common.authzFilterAll, '显示全部包');
  assert.ok(!/[\u4e00-\u9fa5]/.test(en.common.authzMarkCellTip + en.common.authzFilterAll), '英文包不得残留中文');
  // 胶囊与菜单当前项都要有暗色覆盖（缺了在暗色主题下是浅底刺眼块）
  assert.match(scanUrlCss, /\.authz-mark-high\s*\{[^}]*#b45309/, '缺 .authz-mark-high 浅色配色');
  assert.match(scanUrlCss, /\.authz-mark-low\s*\{[^}]*#2563eb/, '缺 .authz-mark-low 浅色配色');
  assert.match(darkCss, /\[data-tss-base=['\"]?dark['\"]?\][^{]*\.authz-mark-high[^{]*\{[^}]*!important/, '缺 .authz-mark-high 暗色覆盖');
  assert.match(darkCss, /\[data-tss-base=['\"]?dark['\"]?\][^{]*\.authz-mark-low[^{]*\{[^}]*!important/, '缺 .authz-mark-low 暗色覆盖');
});

test('①.4 低权限标记按「高权限 URL」去重（同 URL 不做越权对比）', () => {
  // 归一化：主机忽略 scheme/大小写、目标保留 query 去 fragment；两者皆空 ⇒ 空键（不可比较）
  assert.match(scanUrlVue, /const authzURLKey = \(row: any\): string =>/, '缺 authzURLKey 归一化函数');
  assert.match(scanUrlVue, /const hash = s\.indexOf\('#'\)/, 'authzURLKey 未去 fragment');
  assert.match(scanUrlVue, /function highMarkedURLKeys\(\): Set<string>/, '缺"整表已标记高权限 URL 集合"');
  // 去重基准必须是整表（筛选只影响显示，不影响"该 URL 已有高权限包"这一事实）
  const hk = scanUrlVue.match(/function highMarkedURLKeys\(\): Set<string> \{[\s\S]*?\n\}/);
  assert.ok(hk, '缺 highMarkedURLKeys 实现');
  assert.match(hk[0], /props\.HttpTaskListTableData/, 'highMarkedURLKeys 必须基于整表（不能用可见行）');
  // 只有"标记为 low"才去重：取消（next==''）与标记 high 不去重
  const m = scanUrlVue.match(/function markCheckedRows\(role: AuthzMarkRole\): void \{[\s\S]*?\n\}/);
  assert.ok(m, '缺 markCheckedRows');
  const body = m[0];
  assert.match(body, /if \(next === 'low'\) \{/, '去重必须只作用于"标记为低权限"');
  assert.match(body, /const highs = highMarkedURLKeys\(\)/, '未取高权限 URL 集合');
  assert.match(body, /targets = rows\.filter\(/, '未按去重结果筛出真正要标记的行');
  assert.match(body, /skippedDup = rows\.length - targets\.length/, '未统计被跳过的条数');
  assert.match(body, /t\('common\.authzMarkDupAllSkipped', \{ n: skippedDup \}\)/, '全部被跳过时缺提示');
  assert.match(body, /t\('common\.authzMarkDone', \{ n: targets\.length, role: authzMarkText\(role\) \}\)/,
    '完成提示的条数必须是"实际标记数"（targets），不是原始勾选数');
  assert.match(body, /t\('common\.authzMarkDupSkipped', \{ n: skippedDup \}\)/, '缺"已跳过 N 条"的提示拼接');
  // 双侧口径一致性：节点检测器也必须有同规则的 URL 去重（否则出现"GUI 没让标、节点照样测"）
  const authzGo = read('../../TestSecScanClient/scanVuln/privilegeVulnAuthz.go');
  assert.match(authzGo, /func authzURLKeyOf\(domain, rawURL string\) string/, '节点侧缺 authzURLKeyOf（两侧口径必须同一份规则）');
  assert.match(authzGo, /if highKey != "" && authzFlowURLKey\(&low\) == highKey \{/, '节点侧未按同 URL 剔除低权限包');
});
