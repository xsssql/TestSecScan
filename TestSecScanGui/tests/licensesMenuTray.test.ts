/**
 * 「关于菜单改版 + 最小化到托盘 + 开源许可清单」接线护栏（2026-09-17）
 *
 * 由来（用户需求）：
 *   1. 删除菜单项「项目管理 / 打开项目 / 保存项目」；
 *   2. 「关于」菜单内新增「退出」，并在「软件语言」下方新增「开源许可清单」
 *      （清单要覆盖前端 / 控制器 / 扫描节点 / AiAgent 用到的全部第三方组件）；
 *   3. GUI 最小化时支持系统托盘图标。
 *
 * 为什么用"对源码形态做断言"：这些是**接线型**契约（菜单挂没挂上、最小化有没有接托盘、
 * 数据文件有没有生成、页面有没有按语言切文案），跑不起来 Electron 就无从验证；而漏掉的后果
 * 很隐蔽——菜单点了没反应、最小化后程序"消失"、许可页空白。手法与仓库既有
 * `caPocCountWiring.test.ts` / `aiEventKindWiring.test.ts` 一致。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';

const p = (rel: string) =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

const read = (rel: string) => readFileSync(p(rel), 'utf8');

/**
 * 去掉注释后再断言。
 *
 * 为什么必须这样：本文件的断言对象是**代码形态**，而这几处改动的说明性注释里必然会写到
 * 被删除的菜单名（"删掉项目管理/打开项目"）与"不用 innerHTML"——直接 contains 会把注释算成代码，
 * 于是断言"删除成功"反而失败。剥离注释让断言只针对真实代码。
 */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, '')     // HTML 注释
    .replace(/\/\*[\s\S]*?\*\//g, '')    // 块注释
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1'); // 行注释（避开 http:// 之类的 ://）
}

const windowManager = read('../electron/eleMain/Windowmanager.ts');
const windowManagerCode = stripComments(windowManager);
const trayManager = read('../electron/eleMain/trayManager.ts');
const licenseWindow = read('../electron/eleMain/licenseWindow.ts');
const mainTs = read('../electron/main.ts');
const licensesHtml = read('../html/licenses.html');
const licensesHtmlCode = stripComments(licensesHtml);
const cnLang = read('../GuiConfig/language/cn.json');
const enLang = read('../GuiConfig/language/en.json');
const pkg = JSON.parse(read('../package.json'));

// ───────────────────────────── 菜单 ─────────────────────────────

test('已删除「项目管理 / 打开项目 / 保存项目」菜单项', () => {
  // 断言只针对**代码**：语言包里的键是否残留不作为契约——GuiConfig/language/*.json 会在运行时
  // 被主进程回写（切语言/保存配置），旧版本的运行中实例会把已删键写回来（本机实测发生过），
  // 而菜单已不再引用它们，属于无害残留。真正的契约是"没有代码再引用这三个键"。
  for (const dead of ['Project_Manage', 'Open_Project', 'Save_Project']) {
    assert.ok(!windowManagerCode.includes(dead), `菜单里仍残留 ${dead}`);
  }
  assert.ok(!windowManagerCode.includes('项目管理') && !windowManagerCode.includes('打开项目'),
    '菜单里仍有硬编码的已删项文案');
  // 已删键也不应留在语言包里（仓库副本保持干净；运行期被旧实例写回属已知情况，见上）
  assert.ok(!cnLang.includes('"Project_Manage"'), '仓库中文语言包仍残留 Project_Manage');
  assert.ok(!enLang.includes('"Project_Manage"'), '仓库英文语言包仍残留 Project_Manage');
});

test('「关于」菜单含 关于TestSecScan / 软件语言 / 开源许可清单 / 退出', () => {
  assert.ok(windowManager.includes("t('MainGui.About'"), '缺少「关于」菜单');
  assert.ok(windowManager.includes("t('MainGui.Software_Language'"), '缺少「软件语言」子菜单');
  // 关于 TestSecScan（2026-09-24）：必须排在「软件语言」**之前**（关于菜单最上方），详细契约见 aboutDialog.test.ts
  const iAboutApp = windowManager.indexOf("t('MainGui.About_TestSecScan'");
  assert.ok(iAboutApp > 0, '「关于」菜单缺少「关于 TestSecScan」');
  const iLang = windowManager.indexOf("t('MainGui.Software_Language'");
  assert.ok(iAboutApp < iLang, '「关于 TestSecScan」应排在「软件语言」上方');
  // 开源许可清单：必须在软件语言**之后**（用户要求"软件语言下方"）
  const iLic = windowManager.indexOf("t('MainGui.Open_Source_Licenses'");
  assert.ok(iLic > 0, '「关于」菜单缺少「开源许可清单」');
  assert.ok(iLic > iLang, '「开源许可清单」必须排在「软件语言」下方');
  // 退出：跳转 app.quit()（原来挂在已删除的「项目管理」下）
  const iExit = windowManager.indexOf("t('MainGui.Exit_App'");
  assert.ok(iExit > 0, '「关于」菜单缺少「退出」');
  assert.ok(/label: t\('MainGui\.Exit_App'[^}]*click: \(\) => app\.quit\(\)/s.test(windowManager),
    '「退出」未接到 app.quit()');
});

test('菜单文案键在两个语言包里都有（否则英文环境显示中文兜底）', () => {
  for (const f of [cnLang, enLang]) {
    for (const key of ['Open_Source_Licenses', 'Exit_App', 'About_TestSecScan', 'Tray_Show', 'Tray_Tooltip', 'Tray_Minimized_Hint']) {
      assert.ok(f.includes(`"${key}"`), `语言包缺少键 ${key}`);
    }
  }
});

// ───────────────────────── 最小化到托盘 ─────────────────────────

test('主窗口最小化事件接到托盘（不是原生最小化）', () => {
  assert.ok(/mainWindow\.on\('minimize'/.test(windowManager), '未监听 minimize 事件');
  const idx = windowManager.indexOf("mainWindow.on('minimize'");
  const block = windowManager.slice(idx, idx + 260);
  assert.ok(block.includes('preventDefault()'), '未阻止原生最小化：窗口会同时进任务栏与托盘');
  assert.ok(block.includes('minimizeToTray('), 'minimize 未调用 minimizeToTray');
});

test('托盘：懒创建 + 隐藏窗口 + 可恢复 + 可退出 + 跟随语言', () => {
  assert.ok(trayManager.includes('new Tray('), '未创建托盘图标');
  assert.ok(/win\.hide\(\)/.test(trayManager), '最小化到托盘未隐藏窗口');
  assert.ok(trayManager.includes('win.show()') && /win\.focus\(\)/.test(trayManager), '托盘恢复窗口不完整（show+focus）');
  assert.ok(trayManager.includes('app.quit()'), '托盘菜单缺少退出');
  assert.ok(trayManager.includes('setContextMenu'), '托盘缺少右键菜单');
  assert.ok(trayManager.includes('displayBalloon'), '缺少首次最小化的托盘提示');
  // 托盘不可用时必须退化为普通最小化，绝不能把窗口"藏没"
  assert.ok(/if \(!created\)[\s\S]{0,160}win\.minimize\(\)/.test(trayManager),
    '托盘创建失败时未退化为普通最小化（窗口会消失且无法找回）');
  // 语言切换后托盘菜单要跟着变
  assert.ok(trayManager.includes('Tray_Show') && trayManager.includes('Exit_App'),
    '托盘菜单文案未走语言键');
  // 按**函数体边界**取片（不要用固定字符窗口：函数里加注释就会把断言挤出窗口 → 假失败）
  const iLangEdit = windowManager.indexOf('function languageEdit');
  const langEditBody = windowManager.slice(iLangEdit, windowManager.indexOf(String.fromCharCode(10) + '}', iLangEdit) + 2);
  assert.ok(langEditBody.includes('refreshTrayMenu()'), '切换语言后未刷新托盘菜单');
});

test('退出前销毁托盘与许可窗口（否则图标/窗口残留）', () => {
  assert.ok(/app\.on\('before-quit'/.test(mainTs), '缺少 before-quit 清理钩子');
  const idx = mainTs.indexOf("app.on('before-quit'");
  const block = mainTs.slice(idx, idx + 420);
  assert.ok(block.includes('destroyTray()'), 'before-quit 未销毁托盘');
  assert.ok(block.includes('closeLicenseWindow()'), 'before-quit 未关闭许可窗口');
});

// ───────────────────────── 开源许可清单 ─────────────────────────

test('许可清单数据已生成且覆盖五个组件域', () => {
  const dataPath = '../html/licenses.data.js';
  assert.ok(existsSync(p(dataPath)), '缺少 html/licenses.data.js —— 请先运行 npm run licenses:gen');
  const src = read(dataPath);
  assert.ok(src.includes('window.__LICENSE_DATA__'), '数据未挂到 window.__LICENSE_DATA__');
  const data = JSON.parse(src.slice(src.indexOf('{'), src.lastIndexOf(';')));
  const ids = data.groups.map((g: any) => g.id);
  for (const g of ['frontend', 'TestSecController', 'TestSecScanClient', 'TestSecScanAiAgent']) {
    assert.ok(ids.includes(g), `许可清单缺少分组 ${g}`);
  }
  assert.ok(data.groups.find((g: any) => g.id === 'aiagent-wasm')?.entries.length > 0,
    '缺少 AiAgent 的 tree-sitter（tsaudit.wasm）许可条目');
  assert.ok(data.totals.entries > 100, `组件条目过少（${data.totals.entries}）：疑似扫描失败`);
  assert.ok(data.licenses.length > 0, '没有收录任何许可正文');
});

test('许可清单每一项都有名称与许可标识，且引用的许可正文存在', () => {
  const src = read('../html/licenses.data.js');
  const data = JSON.parse(src.slice(src.indexOf('{'), src.lastIndexOf(';')));
  const known = new Set(data.licenses.map((l: any) => l.id));
  const bad: string[] = [];
  for (const g of data.groups) {
    for (const e of g.entries) {
      if (!e.name || !e.license) bad.push(`${g.id}/${e.name || '?'} license=${e.license || '(空)'}`);
      // 组件不许出现"未声明"这种既不准确也没法追责的写法（生成脚本会按上游已知许可补齐）
      if (/未声明/.test(e.license || '')) bad.push(`${g.id}/${e.name}=未声明`);
    }
  }
  assert.deepEqual(bad.slice(0, 5), [], `清单存在不合格条目：${bad.slice(0, 5).join('; ')}`);
  assert.ok(known.has('MIT') && known.has('Apache-2.0'), '常见许可正文缺失（MIT/Apache-2.0）');
});

test('许可清单数据必须由构建期脚本生成（不许手工编辑产物）', () => {
  const src = read('../html/licenses.data.js');
  assert.ok(src.startsWith('// 本文件由 TestSecScanGui/scripts/gen-licenses.mjs 生成'),
    '数据文件缺少"自动生成"头注释，容易被误当手写文件维护');
  assert.ok(existsSync(p('../scripts/gen-licenses.mjs')), '缺少生成脚本');
  assert.equal(pkg.scripts['licenses:gen'], 'node scripts/gen-licenses.mjs',
    'package.json 未提供 licenses:gen 脚本');
});

test('许可页：加载数据用 script 标签、渲染用 textContent（file:// 与注入安全）', () => {
  assert.ok(licensesHtmlCode.includes('src="licenses.data.js"'),
    '许可页未通过 <script src> 加载数据（file:// 下 fetch 会被 CORS 拦掉）');
  assert.ok(!/fetch\(/.test(licensesHtmlCode), '许可页不应使用 fetch 读本地数据');
  assert.ok(!/innerHTML/.test(licensesHtmlCode),
    '许可页不得用 innerHTML 渲染数据（许可正文含 < & 等字符会破坏页面）');
  assert.ok(licensesHtml.includes('textContent'), '许可页未用 textContent 写入文本');
  // 双语：按 ?lang= 切换（菜单按当前软件语言拼 URL）
  assert.ok(licensesHtml.includes("get('lang')"), '许可页未读取 lang 参数');
  assert.ok(/lang === 'en'/.test(licenseWindow), '许可窗口未把当前语言传给页面');
  assert.ok(licenseWindow.includes('openLicenseWindow'), '许可窗口未导出打开函数');
});

test('菜单文案硬编码兜底与语言包一致（t(key, 中文) 的第二参）', () => {
  // 语言包缺失时 t() 用第二参兜底，两处不一致会出现"中英文都不对"的情况
  assert.ok(windowManager.includes("t('MainGui.Open_Source_Licenses', '开源许可清单')"),
    '「开源许可清单」的中文兜底文案不一致');
  assert.ok(windowManager.includes("t('MainGui.Exit_App', '退出')"), '「退出」的中文兜底文案不一致');
  assert.ok(windowManager.includes("t('MainGui.About_TestSecScan', '关于 TestSecScan')"),
    '「关于 TestSecScan」的中文兜底文案不一致');
  assert.ok(trayManager.includes("t('MainGui.Tray_Show', '显示主界面')"), '托盘「显示主界面」文案不一致');
});

test('许可页：点许可名跳锚点后自动展开正文（否则只见标题像坏了）', () => {
  assert.ok(/hashchange/.test(licensesHtmlCode), '缺少 hashchange 处理：锚点跳转不会展开折叠的许可正文');
  assert.ok(/openLicenseFromHash/.test(licensesHtmlCode), '缺少锚点展开函数');
  assert.ok(/\.open = true/.test(licensesHtmlCode), '未设置 details.open');
  // 表格里的许可列必须指向 #lic-<标识> 锚点
  assert.ok(/href = '#lic-' \+ encodeURIComponent\(licId\)/.test(licensesHtmlCode),
    '许可列未链接到 #lic-<标识> 锚点');
});
