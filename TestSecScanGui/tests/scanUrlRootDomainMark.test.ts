/**
 * 扫描URL 表格「标记为根域名」功能护栏（2026-10-21）
 *
 * 用户口径（原话）：
 *   "有些网站部署的根目录是 http://a.com/pass/，它的整个应用是在 pass/ 这个路径下才是网站根目录的情况，
 *    这个时候 POC 模版扫描的时候，测试深度为域名扫描的 POC 那么这些 POC 应该拼接到
 *    http://a.com/pass/ + POC 请求 URL。但是要注意同一个任务可能包含多个 URL，用户可能只标记了
 *    某个或某几个 URL，其他未标记的域名仍然使用根域名的方式拼接。"
 *
 * 这条功能的缺陷都不报错，只表现为"扫错目录 / 漏扫"，故用源码级护栏钉住：
 *  ① 右键有「标记为根域名」入口，可批量作用于勾选行，再点一次可取消；
 *  ② 标记列（AuthzMark 列）会额外渲染绿色「根域名」胶囊，与高/低权限胶囊共存；
 *  ③ 标记随任务配置持久化（HttpRootDomainMarks，键=IdeTraffic，值=根路径）并能在编辑任务时回填；
 *  ④ 控制器/扫描节点三端结构体镜像 + 深拷贝重建 map；
 *  ⑤ 节点只对 single-domain POC 使用 RootPath 拼接，未标记的包仍按主机根。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const scanUrlVue = read('../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue');
const scanUrlCss = read('../src/components/css/NewWebTask/HTTP_ScanUrl.css');
const darkCss = read('../src/theme/theme-dark.css');
const newTaskVue = read('../src/components/NewWebTask.vue');
const webTaskType = read('../src/components/type/WebTaskType.ts');
const ctlTaskWebType = read('../../TestSecController/config/taskWebType.go');
const ctlTaskList = read('../../TestSecController/config/TaskList.go');
const ctlPackHandle = read('../../TestSecController/common/WebTaskPackHandle.go');
const ctlDbTaskList = read('../../TestSecController/DBSQL/DbService/TaskList.go');
const clientTaskScan = read('../../TestSecScanClient/confType/TaskScan.go');
const clientRootDomain = read('../../TestSecScanClient/scanVuln/rootDomain.go');
const clientScanInit = read('../../TestSecScanClient/scanVuln/scanInit.go');
const clientScanner = read('../../TestSecScanClient/scanVuln/scanner.go');
const cn = JSON.parse(read('../GuiConfig/language/cn.json'));
const en = JSON.parse(read('../GuiConfig/language/en.json'));

test('① 右键「标记为根域名」：批量作用于勾选行 + 再点取消', () => {
  assert.match(scanUrlVue, /@click="markRootDomainRows\(\)"/, '右键主菜单缺「标记为根域名」入口');
  assert.match(scanUrlVue, /t\('common\.rootDomainMark'\)/, '菜单文案未走语言包');
  const m = scanUrlVue.match(/function markRootDomainRows\(\): void \{[\s\S]*?\n\}/);
  assert.ok(m, '缺 markRootDomainRows()');
  const body = m[0];
  // 与高/低权限标记同一套目标行口径：勾选优先、未勾选退回右键行
  assert.match(body, /const rows = markTargetRows\(\)/, '根域名标记必须复用 markTargetRows（勾选优先）');
  // 反选：整批已标记时再点一次=取消
  assert.match(body, /rows\.every\(\(r: any\) => !!r\.RootDomainMark\)/, '缺"整批已标记"反选判定');
  assert.match(body, /const next = !allMarked/, '缺反选动作');
  assert.match(body, /r\.RootDomainMark = next/, '未写入行字段 RootDomainMark');
  // 标记时把根路径落到行上（任务配置按 IdeTraffic → 路径采集）
  assert.match(body, /r\.RootPath = next \? rootDomainPathOfRow\(r\) : ''/, '标记时未把根路径写入 RootPath');
});

test('② 标记列渲染「根域名」胶囊（与高/低权限胶囊共存）', () => {
  const cell = scanUrlVue.match(/v-else-if="column\.key === 'AuthzMark'"[\s\S]{0,900}?<\/span>\s*<\/span>/);
  assert.ok(cell, '标记列未同时渲染两个胶囊');
  assert.match(cell[0], /v-if="item\.RootDomainMark"/, '缺根域名胶囊的渲染条件');
  assert.match(cell[0], /authz-mark-root/, '根域名胶囊缺配色 class');
  assert.match(cell[0], /rootDomainMarkText\(\)/, '根域名胶囊文案未走语言包');
  // 行字段类型
  assert.match(webTaskType, /RootDomainMark\?:\s*boolean/, 'HttpTrafficRow 缺 RootDomainMark 字段');
  assert.match(webTaskType, /RootPath\?:\s*string/, 'HttpTrafficRow 缺 RootPath 字段');
  // 浅色/暗色配色
  assert.match(scanUrlCss, /\.authz-mark-cell\.authz-mark-root\s*\{[^}]*#[0-9a-f]{6}/i, '缺根域名胶囊浅色配色');
  assert.match(darkCss, /\[data-tss-base=['\"]?dark['\"]?\][^{]*\.authz-mark-root[^{]*\{[^}]*!important/, '缺根域名胶囊暗色覆盖');
});

test('③ 随任务配置持久化 + 编辑任务回填', () => {
  // 采集：只收已标记行，值=根路径
  assert.match(newTaskVue, /const HttpRootDomainMarks: Record<string, string> = \{\}/, 'collectAllPageData 未采集 HttpRootDomainMarks');
  assert.match(newTaskVue, /if \(item\.RootDomainMark\) HttpRootDomainMarks\[item\.IdeTraffic\] = String\(item\.RootPath \|\| '\/'\)/,
    '未按数据包标识写入根路径');
  assert.match(newTaskVue, /^\s*HttpRootDomainMarks,$/m, '采集结果未并入任务配置 Data');
  // 回填：待应用表 + 行到达后补应用 + 清理
  assert.match(newTaskVue, /let pendingRootDomainMarks: Record<string, string> = \{\}/, '缺根域名标记回填的待应用表');
  assert.match(newTaskVue, /function applyPendingRootDomainMarks\(\): void/, '缺 applyPendingRootDomainMarks');
  assert.match(newTaskVue, /row\.RootDomainMark = true[\s\S]{0,80}row\.RootPath = root/, '回填时未同时恢复标记与根路径');
  assert.ok((newTaskVue.match(/applyPendingRootDomainMarks\(\)/g) || []).length >= 3,
    '行到达/批量导入后都要补应用根域名标记（至少 3 处调用）');
  // 类型定义：CollectResult.Data 镜像
  assert.match(webTaskType, /HttpRootDomainMarks:\s+Record<string, string>/, 'CollectResult.Data 缺 HttpRootDomainMarks');
});

test('④ 三端结构体镜像 + 深拷贝重建 map', () => {
  for (const [name, src] of [
    ['控制器 taskWebType.go', ctlTaskWebType],
    ['控制器 TaskList.go', ctlTaskList],
    ['扫描节点 TaskScan.go', clientTaskScan],
  ] as const) {
    assert.match(src, /HttpRootDomainMarks\s+map\[string\]string\s+`json:"HttpRootDomainMarks"/, `${name} 缺 HttpRootDomainMarks 镜像字段`);
  }
  assert.match(ctlPackHandle, /dst\.HttpRootDomainMarks = make\(map\[string\]string, len\(src\.HttpRootDomainMarks\)\)/,
    'DeepCopyTask 未重建 HttpRootDomainMarks（拷贝任务会与源任务共享根路径表）');
  assert.match(ctlDbTaskList, /t\.HttpRootDomainMarks = newWebTask\.HttpRootDomainMarks/,
    'MapToTaskListData 未回传 HttpRootDomainMarks（打开任务会丢标记）');
  // 流量包结构镜像 RootPath 字段（节点；控制器做结构镜像）
  assert.match(clientTaskScan, /RootPath string `json:"RootPath"`/, '扫描节点 HttpCapturedFlow 缺 RootPath');
});

test('⑤ 节点：只有 single-domain 使用 RootPath，未标记仍走主机根', () => {
  // 规整口径 + 按 IdeTraffic 逐包应用
  assert.match(clientRootDomain, /func NormalizeRootPath\(raw string\) string/, '缺 NormalizeRootPath');
  assert.match(clientRootDomain, /func ApplyRootDomainMarks\(marks map\[string\]string, packs \[\]conf\.HttpCapturedFlow\)/,
    '缺 ApplyRootDomainMarks');
  assert.match(clientRootDomain, /packs\[i\]\.RootPath = /, 'ApplyRootDomainMarks 未把根路径落到包上');
  // single-domain 转换：用 RootPath 而非固定 "/"
  assert.match(clientScanInit, /rootPath := NormalizeRootPath\(origPack\.RootPath\)/, 'ConvertPackByDepth 未读取 RootPath');
  assert.match(clientScanInit, /parsedURL\.Scheme \+ ":\/\/" \+ parsedURL\.Host \+ rootPath/, 'single-domain 仍固定拼主机根');
  // 必须在估算/分发之前应用标记
  const applyIdx = clientScanInit.indexOf('ApplyRootDomainMarks(newTaskWebConf.HttpRootDomainMarks, scanAllPack)');
  const estimateIdx = clientScanInit.indexOf('estimateTaskWorkUnits(');
  assert.ok(applyIdx > 0, 'ForTaskStart 未应用根域名标记');
  assert.ok(applyIdx < estimateIdx, '根域名标记必须在工作量估算之前应用（否则进度失真）');
  // Scanner：single-domain 把 RootPath 当作唯一目录前缀
  assert.match(clientScanner, /case "single-domain":[\s\S]{0,260}NormalizeRootPath\(s\.opt\.Flow\.RootPath\)/,
    'Scanner.dirScanPassLevels 未对 single-domain 使用 RootPath');
  assert.match(clientScanner, /root != "\/"[\s\S]{0,80}return \[\]string\{root\}/, 'RootPath 为 "/" 时应保持空前缀（不改变历史行为）');
});

test('⑥ 中英双语键齐备（占位符序列一致、英文无中文）', () => {
  const keys = ['rootDomainMark', 'rootDomainMarkTip', 'rootDomainMarkShort',
    'rootDomainMarkCellTip', 'rootDomainMarkDone', 'rootDomainMarkCleared'];
  const seq = (s: string) => (s.match(/\{[a-zA-Z0-9_]+\}/g) || []).join(',');
  for (const k of keys) {
    const c = cn.common?.[k];
    const e = en.common?.[k];
    assert.ok(c, `cn.json 缺 common.${k}`);
    assert.ok(e, `en.json 缺 common.${k}`);
    assert.equal(seq(e), seq(c), `common.${k} 的中英占位符序列不一致（会串位）`);
    assert.ok(!/[\u4e00-\u9fa5]/.test(e), `common.${k} 英文包残留中文`);
  }
  assert.equal(cn.common.rootDomainMark, '标记为根域名');
  assert.equal(cn.common.rootDomainMarkShort, '根域名');
  assert.equal(en.common.rootDomainMark, 'Mark as Site Root');
  assert.equal(en.common.rootDomainMarkShort, 'Site Root');
});
