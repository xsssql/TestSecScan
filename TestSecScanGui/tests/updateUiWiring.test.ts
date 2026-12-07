/**
 * 自动升级「接线」护栏（2026-09-25）
 *
 * 为什么需要这个文件：
 *   升级功能的失败模式**不是编译错误**，而是"某个环节忘了接"——
 *   preload 暴露了 `updateFoo` 但主进程没注册 `update:foo`（点下去毫无反应，只在控制台报
 *   "No handler registered"）；面板挂上了但树菜单还指着旧 tab（用户根本找不到入口）；
 *   订阅了事件却没在 onUnmounted 取消（热重载后弹两次提醒）。
 *   这些都是"跑起来才发现、且只在特定点击路径下出现"的问题，静态源码检查最划算。
 *
 * 覆盖五条：
 *   ① preload 的 `ipcRenderer.invoke('update:*')` 与 ipcUpdate.ts 的 `ipcMain.handle('update:*')` 一一对应；
 *   ② 事件广播通道 `update:event` 在 preload 侧有 `ipcRenderer.on`；
 *   ③ 菜单项 `menu.check_update` 发 `show-update-check`，且 preload 有对应 `onShowUpdateCheck`；
 *   ④ 升级页签四处齐全（App.vue 面板 + TreeComponent 入口 + ScanSetting 子页 + 弹窗），
 *      且菜单入口 gotoUpdateCenter 切的号必须与面板号一致（2026-11-05 白屏回归）；
 *   ⑤ 新组件的模板里调用的函数/变量必须在脚本里定义（沿用 i18nGuards 的"防删函数"护栏思路）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const preload = read('../electron/preload.ts');
const ipcUpdate = read('../electron/eleMain/update/ipcUpdate.ts');
const updater = read('../electron/eleMain/update/updater.ts');
const windowMgr = read('../electron/eleMain/Windowmanager.ts');
const mainTs = read('../electron/main.ts');
const appVue = read('../src/App.vue');
const treeVue = read('../src/components/TreeComponent.vue');
const scanSettingVue = read('../src/components/ScanSetting.vue');
const updateCenterVue = read('../src/components/UpdateCenter.vue');
const updatePromptVue = read('../src/components/UpdatePrompt.vue');
const globalDts = read('../src/types/global.d.ts');
const zipStreamTs = read('../electron/eleMain/update/zipStream.ts');
const portableTs = read('../electron/eleMain/update/portable.ts');
const safeFsTs = read('../electron/eleMain/update/safeFs.ts');

/** 抓源码里所有形如 xxx('a:b') 的第一个参数 */
function channels(src: string, pattern: RegExp): Set<string> {
  const out = new Set<string>();
  for (const m of src.matchAll(pattern)) out.add(m[1]);
  return out;
}

// ───────────────── ① invoke ↔ handle 一一对应 ─────────────────

test('preload 的 update:* invoke 通道与主进程 ipcMain.handle 完全一致', () => {
  const exposed = [...channels(preload, /ipcRenderer\.invoke\('([^']+)'/g)]
    .filter((c) => c.startsWith('update:')).sort();
  const handled = [...channels(ipcUpdate, /ipcMain\.handle\('([^']+)'/g)]
    .filter((c) => c.startsWith('update:')).sort();

  assert.ok(exposed.length >= 10, `preload 应暴露升级通道，实际 ${exposed.length} 个`);
  assert.deepEqual(
    exposed, handled,
    'preload 暴露的通道与主进程注册的通道必须一致（多了→点了没反应，少了→死代码）',
  );
});

test('preload 暴露的每个 updateXxx 方法都写进了 window.api 类型声明', () => {
  const labels = [...preload.matchAll(/^\s{4}(update[A-Za-z]+):/gm)].map((m) => m[1]);
  assert.ok(labels.length >= 10, `应至少 10 个 updateXxx 方法，实际 ${labels.length}`);
  for (const name of labels) {
    assert.ok(
      globalDts.includes(name + ':'),
      `src/types/global.d.ts 缺少 ${name} 的声明（渲染层调用会报类型错）`,
    );
  }
});

// ───────────────── ② 事件广播 ─────────────────

test('update:event 是单向广播：preload 用 on、主进程用 send 类通道', () => {
  assert.ok(
    /ipcRenderer\.on\('update:event'/.test(preload),
    'preload 必须用 ipcRenderer.on 订阅 update:event（invoke 收不到多次推送）',
  );
  // 2026-10-14 起主进程统一走 windowSend 安全通道（渲染帧失效时裸 send 会被 Electron 内部刷屏：
  // "Error sending from webFrameMain: Render frame was disposed..."，外面 try/catch 拦不住）。
  // 本断言的本意是"主进程**主动推送**（send 语义）而不是 invoke 应答"，故两种写法都接受。
  assert.ok(
    /webContents\.send\('update:event'/.test(ipcUpdate) || /sendToWindow\([^']*'update:event'/.test(ipcUpdate),
    '主进程必须把 update:event 主动推给渲染层（webContents.send / sendToWindow）',
  );
  // manual 标志是"手动检查不弹窗"的唯一依据，缺了会让用户每次手点都吃到一个弹窗
  assert.ok(
    /manual\?: boolean/.test(updater) && /manual: !!opts\.manual/.test(updater),
    'check-result 事件必须带 manual 标志（手动检查的结果已画在面板上，不该再弹提醒）',
  );
});

// ───────────────── ③ 菜单 → 事件 → preload ─────────────────

test('菜单「检查更新」经 show-update-check 事件抵达渲染层', () => {
  assert.ok(/id: 'menu\.check_update'/.test(windowMgr), '菜单项必须带稳定 id（自绘标题栏按 id 回查）');
  // 安全通道写法（2026-10-14 起）：sendToWindow(mainWindow, 'show-update-check')
  // 本断言的本意 = "菜单点击必须发出 show-update-check"，通道换成安全发送不影响该语义
  assert.ok(
    /sendToWindow\(mainWindow,\s*'show-update-check'\)/.test(windowMgr),
    '菜单点击必须经 windowSend 安全通道发 show-update-check',
  );
  assert.ok(
    /ipcRenderer\.on\('show-update-check'/.test(preload),
    'preload 必须暴露 onShowUpdateCheck',
  );
  assert.ok(
    /onShowUpdateCheck\(\(\) => \{[\s\S]*?gotoUpdateCenter\('check'\)/.test(appVue),
    'App.vue 必须把菜单事件接到「切到面板并立即检查」',
  );
});

// ───────────────── ④ 升级页签四处齐全 ─────────────────

test('升级页签：面板/树入口/设置子页/提醒弹窗四处齐全', () => {
  // 2026-10-19：页签号由 8000 调整为 **15**（与其它内置页签 0~17 连号；插件页号段是 index+18，
  // 见下方断言）。本测试原先把 8000 逐字钉在断言里，页签号一改就红 —— 现改为
  // **从源码里取出真实页签号**再校验接线，避免"接线没坏、只是号变了"这类误报。
  // 只匹配「同一个 div 的直接子节点就是 UpdateCenter」，不能用宽松的跨块匹配：
  // 相邻 tab（14 → 15）之间距离很短，宽松正则会把前一个页签的号当成面板号。
  const tabNo = (appVue.match(/v-show="selectedTab === (\d+)"[^>]*>\s*<UpdateCenter/) || [])[1];
  assert.ok(tabNo, 'App.vue 里找不到 UpdateCenter 所在的页签号（v-show="selectedTab === N"）');
  assert.ok(/<UpdateCenter ref="updateCenterRef"\/>/.test(appVue), 'App.vue 缺少 UpdateCenter 引用');
  assert.ok(new RegExp(`selectTab\\(${tabNo}\\)`).test(treeVue), '左侧树缺少「升级」入口（页签号必须与 App.vue 一致）');

  // 2026-11-05 实机报障的直接回归：菜单「关于 → 检查更新」切到 8000（面板早已并入 tab 15），
  // 右侧整块白屏。这里必须断言 **gotoUpdateCenter 自己切的号**与面板号一致，
  // 仅校验树入口是不够的（本次缺陷正是树的号对了、菜单入口的号没跟上）。
  const gotoFn = appVue.match(/async function gotoUpdateCenter[\s\S]*?selectTab\((\d+)\)/);
  assert.ok(gotoFn, 'App.vue 里找不到 gotoUpdateCenter 的 selectTab 调用');
  assert.equal(
    gotoFn[1], tabNo,
    `菜单「检查更新」切到的页签 ${gotoFn[1]} 与更新面板所在页签 ${tabNo} 不一致（会白屏）`,
  );

  // 内置页签绝不能落进插件页号段：插件用 index + 18
  const pluginBase = 18;
  assert.ok(
    Number(tabNo) < pluginBase,
    `内置页签号 ${tabNo} 落进了插件页号段（index + ${pluginBase}），插件一多就会撞号`,
  );

  assert.ok(
    /othSet\.ScanLogActiveTab === 'UpdateSetting'/.test(scanSettingVue),
    '设置页缺少「升级」子页',
  );
  // 引号风格在这个文件里两种都有（既有行是双引号、我新增的是单引号），故匹配时都要认
  assert.ok(
    /import UpdateSettings from ['"]@\/components\/subcomponent\/Update\/UpdateSettings\.vue['"]/.test(scanSettingVue),
    '设置页缺少 UpdateSettings 导入',
  );

  assert.ok(/<UpdatePrompt/.test(appVue), 'App.vue 缺少「发现新版本」提醒弹窗');
  assert.ok(
    /@install="gotoUpdateCenter\('upgrade'\)"/.test(appVue),
    '提醒弹窗的「立即升级」必须把用户带到面板并触发升级（弹窗自己不做下载）',
  );

  // 后台检查才弹窗；手动检查不弹
  assert.ok(
    /if \(e\.manual\) return;/.test(appVue),
    '后台/手动检查必须区分：手动检查的结果已在面板上，不该再弹提醒',
  );
});

test('开发模式默认停用自动更新（不排启动/定时检查、不自动下载）', () => {
  assert.ok(/isDev: !app\.isPackaged/.test(mainTs), 'main.ts 必须把打包态传给升级模块');
  assert.ok(/if \(deps\.isDev\)/.test(ipcUpdate), 'scheduleUpdateChecks 必须先判开发模式并跳过定时器');
  assert.ok(/if \(deps\.isDev\)[\s\S]{0,120}runStartupPendingUpdate|if \(deps\.isDev\)/.test(ipcUpdate), '开发模式应跳过启动期待应用包');
  assert.ok(/if \(dev && !opts\.manual\)/.test(updater), '开发模式的非手动检查必须直接返回 disabled');
  assert.ok(/cfg\.autoDownload = false/.test(updater), '开发模式手动检查也不得自动下载');
});

test('升级事件监听在卸载时被取消（防热重载叠加监听弹两次）', () => {
  assert.ok(/updateEventOff = window\.api\??\.onUpdateEvent/.test(appVue), 'App.vue 未保存取消函数');
  assert.ok(/updateEventOff\(\)/.test(appVue), 'App.vue 未在 onUnmounted 中取消订阅');
  // 主进程侧：定时器也要在退出前清理
  assert.ok(/cancelUpdateChecks = scheduleUpdateChecks\(\)/.test(mainTs), 'main.ts 未保存定时器取消函数');
  assert.ok(/cancelUpdateChecks\?\.\(\)/.test(mainTs), 'main.ts 未在 before-quit 清理升级定时器');
  assert.ok(/root: dirRoot/.test(mainTs), 'registerUpdateIpc 必须传安装根目录（否则找不到 staging）');
});

// ───────────────── ⑤ 模板引用必须存在（沿用"防删函数"护栏） ─────────────────

/** 从 <template> 抓"被调用的名字" */
function templateCalledNames(src: string): Set<string> {
  const m = src.match(/<template>([\s\S]*?)<\/template>/);
  assert.ok(m, '未找到 <template>');
  const names = new Set<string>();
  for (const hit of m[1].matchAll(/(?:^|[\s|{=(,])([A-Za-z_$][\w$]*)\s*\(/g)) {
    names.add(hit[1]);
  }
  return names;
}

/** 从脚本里抓"定义的名字"（只认被 export/import 或作为模板可见的顶层定义） */
function scriptDefinedNames(src: string): Set<string> {
  const m = src.match(/<script setup[^>]*>([\s\S]*?)<\/script>/);
  assert.ok(m, '未找到 <script setup>');
  const s = m[1];
  const names = new Set<string>();
  for (const hit of s.matchAll(/(?:function|const|let|var)\s+([A-Za-z_$][\w$]*)\s*[=(]/g)) names.add(hit[1]);
  for (const hit of s.matchAll(/import\s+([A-Za-z_$][\w$]*)\s+from/g)) names.add(hit[1]);
  for (const hit of s.matchAll(/import\s*\{([^}]*)\}/g)) {
    for (const part of hit[1].split(',')) {
      const name = part.trim().split(/\s+as\s+/).pop()!.trim();
      if (name) names.add(name);
    }
  }
  return names;
}

test('UpdateCenter/UpdatePrompt 模板里调用的函数与变量都在脚本中定义', () => {
  const builtins = new Set(['$t', 't', 'Date', 'String', 'Number', 'Math', 'JSON', 'Object', 'Array', 'parseInt']);
  for (const [file, src] of [['UpdateCenter.vue', updateCenterVue], ['UpdatePrompt.vue', updatePromptVue]]) {
    const defined = scriptDefinedNames(src);
    for (const name of templateCalledNames(src)) {
      if (builtins.has(name)) continue;
      assert.ok(defined.has(name), `${file} 模板调用了未定义的 ${name}()`);
    }
  }
});

test('暂存/解压必须用 safeFs(original-fs) 写 app.asar（Electron 的 fs 会拦截 .asar 路径）', () => {
  // 2026-11-05 实机联调：单测里用 Node fs 解压成功，真实 GUI 里解压到
  // `.update/staging/resources/app.asar` 时 Electron 的 fs 把它当 ASAR 包解析，
  // 抛 `Invalid package ...app.asar`，用户看到「升级失败」。
  assert.ok(/import fs from '\.\/safeFs'/.test(zipStreamTs), 'zipStream.ts 必须使用 safeFs');
  assert.ok(/import fs from '\.\/safeFs'/.test(portableTs), 'portable.ts 必须使用 safeFs');
  assert.ok(/original-fs/.test(safeFsTs), 'safeFs 必须优先加载 Electron 的 original-fs');
  assert.ok(/process\.versions.*electron/.test(safeFsTs), 'safeFs 必须仅 Electron 环境切 original-fs');
});

test('升级 IPC 参数必须去掉 Vue 响应式 Proxy（否则 Electron 报 An object could not be cloned）', () => {
  // 2026-11-05 实机报错：remote 是 computed 从 ref 里取的，Vue 会包成 Proxy；
  // Electron IPC 走结构化克隆，遇 Proxy 直接抛 `An object could not be cloned.`
  assert.ok(
    /function ipcPlain<T>\(value: T\): T/.test(updateCenterVue),
    'UpdateCenter 必须有 ipcPlain() 去响应式工具',
  );
  assert.ok(
    /const pkg = ipcPlain\(remote\.value\)/.test(updateCenterVue),
    'startUpgrade 必须先把 remote 转成普通对象再调 IPC',
  );
  assert.ok(
    /updateDownload\(pkg\)/.test(updateCenterVue) && /updateApply\(pkg,/.test(updateCenterVue),
    '传给 updateDownload/updateApply 的必须是去代理后的 pkg',
  );
});

test('面板把 checkNow/startUpgrade 暴露给 App.vue（弹窗跳转依赖它）', () => {
  assert.ok(
    /defineExpose\(\{[^}]*startUpgrade/.test(updateCenterVue),
    'UpdateCenter 必须 defineExpose({ startUpgrade })',
  );
  assert.ok(
    /defineExpose\(\{[^}]*checkNow/.test(updateCenterVue),
    'UpdateCenter 必须 defineExpose({ checkNow })',
  );
  assert.ok(
    /panel\.startUpgrade\?\.\(\)/.test(appVue) && /panel\.checkNow\?\.\(\)/.test(appVue),
    'App.vue 的 gotoUpdateCenter 必须按 action 调面板方法',
  );
});

test('升级面板不做自己的校验/HTTP：只调 preload（验签与 sha256 必须在主进程）', () => {
  for (const [file, src] of [['UpdateCenter.vue', updateCenterVue], ['UpdatePrompt.vue', updatePromptVue]]) {
    assert.ok(!/require\('https?'\)/.test(src), `${file} 不应自己发 HTTP 请求`);
    assert.ok(!/createHash|sha256\s*\(/.test(src), `${file} 不应自己算哈希（校验必须在主进程）`);
    // 渲染层也不该直接写 YAML：升级配置只能经 updateSaveConfig 的白名单 IPC
    assert.ok(!/setYaml\s*\(/.test(src), `${file} 不应直接写配置（应走 updateSaveConfig 白名单）`);
  }
});

test('下载取消链路齐全：面板按钮 → preload → 主进程 abort → 事件收尾（2026-11-10）', () => {
  // 渲染层：进度条右侧必须有「取消下载」按钮，且只在下载中可点
  assert.ok(
    /@click="cancelDownload"/.test(updateCenterVue),
    'UpdateCenter 缺少「取消下载」按钮',
  );
  assert.ok(
    /canCancelDownload\s*=\s*computed\(\(\)\s*=>\s*downloadActive\.value/.test(updateCenterVue),
    '取消按钮必须由"真实下载中"控制（校验/解压/应用阶段不允许取消）',
  );
  assert.ok(
    /updateCancelDownload\(\)/.test(updateCenterVue),
    'UpdateCenter 必须调用 updateCancelDownload',
  );
  // 取消不是失败：不得写 lastError / 弹错误框
  assert.ok(
    /DownloadCancelled/.test(updateCenterVue) && /CancelledHint/.test(updateCenterVue),
    '取消后必须展示"已取消下载"文案而不是错误',
  );
  assert.ok(
    /download-cancelled/.test(updateCenterVue),
    'UpdateCenter 必须处理 download-cancelled 事件',
  );

  // 主进程：IPC 注册 + abort 广播
  assert.ok(
    /ipcMain\.handle\('update:cancel-download'/.test(ipcUpdate),
    'ipcUpdate 必须注册 update:cancel-download',
  );
  assert.ok(
    /updateCancelDownload:\s*\(\)\s*=>\s*ipcRenderer\.invoke\('update:cancel-download'\)/.test(preload),
    'preload 必须暴露 updateCancelDownload',
  );
  assert.ok(
    /export function cancelDownload\(\)/.test(updater),
    'updater 必须导出 cancelDownload()',
  );
  assert.ok(
    /type:\s*'download-cancelled'/.test(updater),
    'updater 必须广播 download-cancelled 事件',
  );
  assert.ok(
    /downloadCancelEpoch/.test(updater),
    '排队中的下载必须按代次判断取消，不能在取消后重新开始下载',
  );
});
