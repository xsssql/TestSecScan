/**
 * 「关于」弹窗（「关于」菜单 → 关于 TestSecScan）护栏单测（2026-09-24）
 *
 * 需求原文（用户）：「关于菜单里面需要增加关于功能，点击后显示官方网址 https://www.xsssql.com
 * 以及各节点的版本号，还有隐私政策链接和用户协议链接，各节点版本现在还没定义、全部定义为 1.0.0，
 * 关于里面还应该包含简单的一段话来说明 TestSecScan 漏洞扫描器。」
 *
 * 为什么这些点必须用源码级断言钉住（跑不起 Electron，且漏掉的后果都很隐蔽）：
 *   · **版本号漂移**：版本表写死在界面上，代码里改了 `package.json` / 扫描节点的 `NodeVersion`
 *     而忘了同步 → 关于窗口报出错误版本（对外材料/售后排障会被误导）。这里跨工程比对。
 *   · **文案键漏补**：只补了 cn 没补 en → 英文模式显示中文（AGENTS.md 四端语言包约定里的真实事故）。
 *     这里逐键核对中英两个包。
 *   · **接线断一段**：主进程发了事件但 preload 没转发 / App.vue 没监听 → 点菜单没反应，
 *     且**不报任何错**。这里把「主进程发 → preload 转 → App.vue 开窗」三段都钉住。
 *   · **外链用 window.open**：窗口是 file:// 上下文，直接跳转会**替换掉整个应用界面**，
 *     必须走主进程 `openExternal`（只放行 http/https）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  APP_VERSIONS,
  OFFICIAL_SITE_URL,
  PRIVACY_POLICY_URL,
  PRODUCT_NAME,
  USER_AGREEMENT_URL,
  versionOf,
  versionsAreUniform,
} from '../src/components/js/utils/appVersions.ts';

const p = (rel: string) =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

/** 去掉注释（断言针对真实代码；本套文件的注释里会写版本号/链接，直接 contains 会误判） */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1');
}

const flat = (obj: any, prefix = '', out: Record<string, unknown> = {}): Record<string, unknown> => {
  for (const [k, v] of Object.entries(obj || {})) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === 'object' && !Array.isArray(v)) flat(v, key, out);
    else out[key] = v;
  }
  return out;
};

const cn = flat(JSON.parse(read('../GuiConfig/language/cn.json')));
const en = flat(JSON.parse(read('../GuiConfig/language/en.json')));
const aboutVue = read('../src/components/AboutDialog.vue');
const versionsTs = read('../src/components/js/utils/appVersions.ts');

// ───────────────────── ① 版本表本身 ─────────────────────

test('版本表覆盖四端（GUI/控制器/扫描节点/AiAgent），id 唯一、版本号形如 x.y.z', () => {
  assert.deepEqual(APP_VERSIONS.map((r) => r.id), ['gui', 'controller', 'scanner', 'aiagent'],
    '四端缺一：关于窗口会看不到某端的版本号');
  assert.equal(new Set(APP_VERSIONS.map((r) => r.id)).size, APP_VERSIONS.length, 'id 重复');
  for (const row of APP_VERSIONS) {
    assert.match(row.version, /^\d+\.\d+\.\d+([-+].+)?$/, `${row.id} 版本号格式不对: ${row.version}`);
    assert.ok(row.labelKey.startsWith('About.Node.'), `${row.id} 的 labelKey 应指向 About.Node.*（存键名，不存译文）`);
    assert.ok(String(cn[row.labelKey] || '').length > 0, `cn 缺键 ${row.labelKey}`);
    assert.ok(String(en[row.labelKey] || '').length > 0, `en 缺键 ${row.labelKey}`);
  }
  assert.equal(versionOf('gui'), APP_VERSIONS[0].version);
  assert.equal(versionOf('not-exist'), '', '取不存在的端应返回空串（界面据此隐藏版本胶囊）');
  assert.equal(versionsAreUniform(), true, '当前四端统一版本，应给出统一提示');
});

test('版本表是**兜底值**：默认值必须与 package.json 的 version 同口径（真实产物版本由运行期覆盖）', () => {
  const pkg = JSON.parse(read('../package.json'));
  assert.equal(versionOf('gui'), pkg.version,
    '兜底值应与 package.json 一致：开发态（无包内清单）界面显示的就是它');
});

test('界面版本必须**运行期取产物版本**（打包三端+GUI 注入），不得再读源码里的硬编码表', () => {
  // 老口径（2026-09-24）：把 appVersions 的硬编码值钉到 scanFun/Init.go 的 NodeVersion。
  // 2026-10-12 改口径（真实事故）：`TestSecBuild --version 1.4.0` 构建时，版本只注入**产物**——
  //   三端 -ldflags -X（common.ProductVersion / scanFun.NodeVersion / confType.Version）、
  //   GUI 的 app.getVersion()（electron-builder -c.extraMetadata.version）、
  //   包内 components/manifest.json 的 version；**源码里的 1.0.0 不会被改**。
  // 于是"界面读硬编码表"就等于永远显示 1.0.0。取值链路必须完整，缺一段都是静默失效
  // （不报错、只是显示错版本），故四段全部钉住：
  //   ① 主进程：GUI 版本取 app.getVersion()，三端取包内清单 → buildAppVersions
  //   ② preload：暴露 getAppVersions（通道名必须与主进程一致）
  //   ③ 渲染层启动：调用 refreshAppVersions()
  //   ④ 展示组件：用 computed 取（版本表是异步覆盖的，取快照会停在兜底值）
  const mainTs = read('../electron/main.ts');
  assert.ok(/app\.getVersion\(\)/.test(mainTs), '主进程必须用 app.getVersion() 作为 GUI 版本（升级链路同口径）');
  assert.ok(/from '\.\/eleMain\/components\/appVersions'/.test(mainTs),
    '主进程必须复用 eleMain/components/appVersions.ts 的 buildAppVersions（否则三端版本无处可来）');
  assert.ok(/ipcMain\.handle\(\s*'app-versions:get'/.test(mainTs), '主进程必须注册 app-versions:get 通道');

  const preload = read('../electron/preload.ts');
  assert.ok(/getAppVersions:\s*\(\)\s*=>\s*ipcRenderer\.invoke\('app-versions:get'\)/.test(preload),
    'preload 必须暴露 getAppVersions 且通道名与主进程一致（不一致 = 渲染层永远拿不到版本）');

  const rendererMain = read('../src/main.ts');
  assert.ok(/void refreshAppVersions\(\)/.test(rendererMain),
    '渲染层启动必须调用 refreshAppVersions()，否则版本表永远停在兜底值');

  const payload = read('../electron/eleMain/components/appVersions.ts');
  assert.ok(/readBundleManifest\(/.test(payload), '三端版本必须来自包内 components/manifest.json');
  assert.ok(/source:\s*'app'/.test(payload), '清单缺失时必须回落 GUI 版本（开发态/老包）');

  for (const [file, expr] of [
    ['../src/components/AboutDialog.vue', /const guiVersion = computed\(\(\) => versionOf\('gui'\)\)/],
    ['../src/components/BootSplash.vue', /const appVersion = computed\(\(\) => versionOf\('gui'\)\)/],
    ['../src/components/LegalConsent.vue', /const appVersion = computed\(\(\) => versionOf\('gui'\)\)/],
  ] as const) {
    assert.ok(expr.test(read(file)),
      `${file} 的版本号必须用 computed 取（版本表由启动期 IPC 异步覆盖，setup 期取快照会永远显示兜底值）`);
  }
});

test('版本/链接模块不得内联中文（否则英文模式显示中文，且这类数据没人会想到要翻译）', () => {
  assert.ok(!/[\u4e00-\u9fff]/.test(stripComments(versionsTs)),
    'appVersions.ts 去注释后仍含中文：文案应放语言包，这里只允许存键名与链接');
});

// ───────────────────── ② 官方网址与协议链接 ─────────────────────

test('官方网址 / 隐私政策 / 用户协议链接：同一官网域名、均走 https', () => {
  assert.equal(PRODUCT_NAME, 'TestSecScan');
  assert.equal(OFFICIAL_SITE_URL, 'https://www.xsssql.com');
  for (const url of [OFFICIAL_SITE_URL, PRIVACY_POLICY_URL, USER_AGREEMENT_URL]) {
    assert.ok(/^https:\/\/www\.xsssql\.com(\/|$)/.test(url), `链接必须挂在官网域名下且为 https: ${url}`);
  }
  assert.equal(PRIVACY_POLICY_URL, 'https://www.xsssql.com/privacy');
  assert.equal(USER_AGREEMENT_URL, 'https://www.xsssql.com/agreement');
});

test('弹窗里不得出现硬编码的其它域名（一律引用常量）', () => {
  const code = stripComments(aboutVue);
  const urls = code.match(/https?:\/\/[^\s"'`<>)]+/g) || [];
  for (const url of urls) {
    assert.ok(url.startsWith('https://www.xsssql.com'), `弹窗里出现硬编码外链：${url}（请改用 appVersions.ts 的常量）`);
  }
});

// ───────────────────── ③ 文案键（中英双语） ─────────────────────

test('关于弹窗用到的所有文案键在中英语言包里都存在（漏补 en 会显示中文兜底）', () => {
  // ① 模板里写死的键：$t('About.Xxx')
  const literalKeys = [...aboutVue.matchAll(/\$t\('([^']+)'\)/g)].map((m) => m[1]);
  // ② 动态键：版本表逐行 $t(row.labelKey)
  const dynamicKeys = APP_VERSIONS.map((r) => r.labelKey);
  const keys = [...new Set([...literalKeys, ...dynamicKeys])];
  assert.ok(keys.length >= 12, `关于弹窗引用的键过少（${keys.length}），解析可能出错`);
  const missing: string[] = [];
  for (const k of keys) {
    for (const [pack, tree] of [['cn', cn], ['en', en]] as const) {
      if (!String(tree[k] || '').length) missing.push(`${pack}:${k}`);
    }
  }
  assert.deepEqual(missing, [], `语言包缺键（英文模式会回落中文或露出原始 key）：${missing.join(', ')}`);
  // 菜单项键单独钉住（不在弹窗模板里，但同属本次改动）
  for (const pack of [cn, en]) {
    assert.ok(String(pack['MainGui.About_TestSecScan'] || '').length > 0, '菜单键 MainGui.About_TestSecScan 缺失');
  }
});

test('About.Copyright 的中英占位符序列一致（否则年份会丢或串位）', () => {
  const ph = (s: unknown) => (String(s).match(/\{[a-zA-Z0-9_]+\}/g) || []).join(',');
  assert.equal(ph(cn['About.Copyright']), '{year}');
  assert.equal(ph(en['About.Copyright']), ph(cn['About.Copyright']));
});

test('英文包里关于弹窗相关文案不得残留中文', () => {
  const keys = [...new Set([...aboutVue.matchAll(/\$t\('([^']+)'\)/g)].map((m) => m[1]))];
  const bad = keys.filter((k) => /[\u4e00-\u9fff]/.test(String(en[k] || '')));
  assert.deepEqual(bad, [], `英文值里仍有中文：${bad.join(', ')}`);
});

// ───────────────────── ④ 菜单 / IPC / 渲染层三段接线 ─────────────────────

test('「关于」菜单新增「关于 TestSecScan」并排在菜单最上方', () => {
  const wmRaw = read('../electron/eleMain/Windowmanager.ts');
  const wm = stripComments(wmRaw);
  const iAbout = wm.indexOf("t('MainGui.About_TestSecScan'");
  const iLang = wm.indexOf("t('MainGui.Software_Language'");
  assert.ok(iAbout > 0, '「关于」菜单缺少「关于 TestSecScan」项');
  assert.ok(iLang > 0, '「软件语言」项不见了（既有功能被误删？）');
  assert.ok(iAbout < iLang, '「关于 TestSecScan」应排在「软件语言」之前（关于菜单最上方）');
  // 硬编码兜底文案必须与语言包的 cn 值一致（两处不一致会出现"中英文都不对"）
  assert.ok(wmRaw.includes("t('MainGui.About_TestSecScan', '关于 TestSecScan')"),
    '菜单项的 t(key, 兜底中文) 与语言包不一致');
});

test('点菜单发 show-about 事件（主进程 → preload → App.vue 打开弹窗，缺一段就"点了没反应"）', () => {
  const wm = stripComments(read('../electron/eleMain/Windowmanager.ts'));
  // 2026-10-14 起发送统一走 windowSend 安全通道（渲染帧失效时裸 send 会被 Electron 内部刷屏），
  // 断言的本意不变：主进程**必须真的发出 show-about**。两种写法都接受。
  assert.ok(
    wm.includes("webContents.send('show-about')") || /sendToWindow\(mainWindow,\s*'show-about'\)/.test(wm),
    '主进程没有发出 show-about 事件',
  );

  const preload = stripComments(read('../electron/preload.ts'));
  const iExpose = preload.indexOf('onShowAbout');
  assert.ok(iExpose > 0, 'preload 未暴露 onShowAbout');
  assert.ok(preload.indexOf("ipcRenderer.on('show-about'") > iExpose,
    'preload 的 onShowAbout 未订阅 show-about 通道');

  const dts = read('../src/types/global.d.ts');
  assert.ok(dts.includes('onShowAbout'), 'global.d.ts 未声明 onShowAbout（TS 侧拿不到类型）');

  const app = stripComments(read('../src/App.vue'));
  assert.ok(app.includes("import AboutDialog from '@/components/AboutDialog.vue'"), 'App.vue 未引入弹窗组件');
  assert.ok(app.includes('<AboutDialog'), 'App.vue 未挂载弹窗组件');
  assert.ok(/window\.api\??\.onShowAbout\(/.test(app), 'App.vue 未监听 show-about 事件');
  assert.match(app, /aboutVisible\s*=\s*ref/, 'App.vue 缺少 aboutVisible 状态');
  assert.ok(app.includes(':visible="aboutVisible"'), '弹窗未与 aboutVisible 绑定');
});

test('关于弹窗：版本表驱动渲染、外链走主进程 openExternal、支持 Esc 与遮罩关闭', () => {
  const code = stripComments(aboutVue);
  const tpl = code.slice(code.indexOf('<template>'), code.lastIndexOf('</template>'));
  // 版本表逐行渲染，文案取键名（$t(row.labelKey)）——不允许把译文写进表里
  assert.ok(tpl.includes('v-for="row in APP_VERSIONS"'), '版本表未用 APP_VERSIONS 渲染');
  assert.ok(tpl.includes('$t(row.labelKey)'), '版本名应走 $t(row.labelKey)（存键名）');
  assert.ok(tpl.includes("$t('About.OfficialSite')"), '缺少官方网址小节');
  assert.ok(tpl.includes("$t('About.VersionTitle')"), '缺少各端版本小节');
  assert.ok(tpl.includes("$t('About.PrivacyPolicy')"), '缺少隐私政策链接');
  assert.ok(tpl.includes("$t('About.UserAgreement')"), '缺少用户协议链接');
  assert.ok(tpl.includes("$t('About.Desc')"), '缺少产品简介段落');
  // 外链必须走主进程：file:// 上下文里 window.open 会把整个应用界面顶掉
  assert.ok(code.includes('window.api?.openExternal('), '外链未走主进程 openExternal');
  assert.ok(!/window\.open\(/.test(code), '不得用 window.open 打开外链（会替换整个应用界面）');
  // 关闭方式：Esc + 遮罩点击 + 按钮
  assert.ok(code.includes("ev.key === 'Escape'"), '缺少 Esc 关闭');
  assert.ok(code.includes('@click.self="close"'), '缺少点击遮罩关闭');
});
