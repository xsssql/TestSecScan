/**
 * 自绘标题栏接线护栏（2026-09-24）
 *
 * 由来（用户需求）：主窗口此前是系统原生边框（原生标题栏 + 原生菜单栏 + 原生三个按钮），
 * 要求重绘为现代化的精美好看样式。改动涉及"跨进程接线"（主进程把窗口变无边框、渲染层画标题栏、
 * 菜单点击按 id 回流），而这类契约**跑不起来 Electron 就无从验证**，漏掉的后果又都很隐蔽：
 *   · 忘接 window:close  → 自绘的关闭按钮点了没反应（窗口关不掉）；
 *   · 忘接 maximize 事件 → 按钮图标停在"还原"上，与实际状态相反；
 *   · 菜单项缺 id        → 该项在自绘菜单里点了没反应（点了像没点）；
 *   · 菜单文案写进渲染层 → 变成第二份语言表，切语言时原生菜单与自绘菜单不一致；
 *   · 忘减标题栏高度     → 内容面板溢出 40px（底部状态栏被顶出视口）。
 * 手法与仓库既有 `licensesMenuTray.test.ts` / `caPocCountWiring.test.ts` 一致：对源码形态做断言。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { parse } from '@vue/compiler-sfc';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

/**
 * 去注释后再断言。
 *
 * **顺序有讲究：行注释必须排在块注释之前**。Windowmanager 里有这样的行注释
 * `// …扫描 GuiConfig/language/<星号>.json——`，其中那个「斜杠 + 星号」会被块注释正则
 * 当成块注释起点，一路吃掉后面直到下一个「星号 + 斜杠」的真实代码（实测把
 * `id: 'menu.licenses'` 整段吞掉了，表现为"断言说缺 id、其实代码里明明有"）。
 * 先剥行注释，这种假起点就随之消失。
 */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, '')          // HTML 注释
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1')     // 行注释（避开 http:// 之类的 ://）
    .replace(/\/\*[\s\S]*?\*\//g, '');        // 块注释
}

const windowManager = read('../electron/eleMain/Windowmanager.ts');
const windowManagerCode = stripComments(windowManager);
const windowControls = stripComments(read('../electron/eleMain/windowControls.ts'));
const mainTs = stripComments(read('../electron/main.ts'));
const preload = stripComments(read('../electron/preload.ts'));
const globalDts = read('../src/types/global.d.ts');
const titleBar = read('../src/components/TitleBar.vue');
const titleBarCode = stripComments(titleBar);
const appVue = read('../src/App.vue');
const cnLang = read('../GuiConfig/language/cn.json');
const enLang = read('../GuiConfig/language/en.json');

// ───────────────────────── ① 无边框窗口 ─────────────────────────

test('主窗口改为无边框（Win/Linux 自绘），macOS 保留原生红绿灯', () => {
  assert.ok(/frame:\s*false/.test(windowManagerCode),
    '主窗口未设置 frame:false —— 原生标题栏还在，自绘标题栏会与它叠在一起');
  // macOS 平台惯例：hiddenInset（隐藏标题栏、保留原生红绿灯），不能自绘按钮
  assert.ok(/titleBarStyle\s*=\s*'hiddenInset'/.test(windowManagerCode),
    'macOS 分支未使用 hiddenInset（应为"隐藏标题栏 + 保留原生红绿灯"）');
  assert.ok(/trafficLightPosition/.test(windowManagerCode),
    'macOS 未设置 trafficLightPosition：红绿灯会落在自绘标题栏顶部边缘上');
  assert.ok(/IS_MAC[\s\S]{0,80}process\.platform\s*===\s*'darwin'/.test(windowManager),
    '缺少 macOS 判定常量（窗口形态要按平台分支）');
  // 无边框后要有"窗口最小尺寸"，否则自绘标题栏的菜单与按钮会重叠。
  // 2026-10-08：最小尺寸已改为**常量单一来源**（`MAIN_MIN_SIZE`，见 windowManager 顶部），
  // 故这里放宽为"常量引用或字面量"都算数——原来只认 `minWidth:\s*\d+`，
  // 会在"改用常量"后误报"缺少 minWidth/minHeight"（3.550 把 winOptions 改为引用常量时即如此）。
  assert.ok(
    /minWidth:\s*(MAIN_MIN_SIZE\.width|\d+)/.test(windowManagerCode) &&
      /minHeight:\s*(MAIN_MIN_SIZE\.height|\d+)/.test(windowManagerCode),
    '无边框窗口缺少 minWidth/minHeight：拖太小会让自绘标题栏挤坏',
  );
});

test('无边框窗口的显示时序有兜底（避免"进程在跑但看不到窗口"）', () => {
  assert.ok(/show:\s*false/.test(windowManagerCode), '未关掉默认显示：首帧未画出前会白闪一下');
  assert.ok(/once\('ready-to-show'/.test(windowManagerCode), '未在 ready-to-show 时显示窗口');
  // 无边框窗口没有原生标题栏，一旦 ready-to-show 因页面加载失败而不触发，用户会完全找不到窗口
  const idx = windowManagerCode.indexOf("once('ready-to-show'");
  const block = windowManagerCode.slice(idx, idx + 420);
  assert.ok(/isVisible\(\)/.test(block) && /\.show\(\)/.test(block),
    '缺少"ready-to-show 不触发时的强制显示"兜底');
});

// ───────────────────────── ② 窗口控制通道 ─────────────────────────

test('三个窗口按钮的 IPC 通道齐备且接回主进程', () => {
  for (const ch of ['window:minimize', 'window:toggle-maximize', 'window:close']) {
    assert.ok(windowControls.includes(`'${ch}'`), `windowControls 未注册通道 ${ch}`);
  }
  // 状态以主进程为准：切换要用 isMaximized() 判，不能在渲染层自己记布尔量
  assert.ok(/isMaximized\(\)[\s\S]{0,120}unmaximize\(\)/.test(windowControls),
    '「最大化/还原」未按 win.isMaximized() 切换（渲染层自己记状态必然出现图标与实际相反）');
  // 最小化必须走 win.minimize()：这样才会命中 windowManager 里既有的"最小化到托盘"钩子
  assert.ok(/window:minimize'[\s\S]{0,160}minimize\(\)/.test(windowControls),
    '「最小化」未调用 win.minimize()：会绕过既有的最小化到托盘行为');
  assert.ok(/ipcMain\.handle\('window:state'/.test(windowControls), '未提供 window:state 查询通道');
  for (const ev of ['maximize', 'unmaximize', 'restore', 'enter-full-screen', 'leave-full-screen']) {
    assert.ok(windowControls.includes(`'${ev}'`), `windowControls 未监听 ${ev}（按钮图标不会随系统改变同步）`);
  }
  // 主进程必须注册（且必须传 getter：窗口可能被关闭重建，传实例会失效）。
  // 2026-10-08：注册时还会带窗口几何钩子（`{ enterBootLayout, exitBootLayout, setBootHeight }`，见 3.550/3.552），
  // 故这里只钉"第一个参数是 getter"，不再要求整条调用没有其它参数（原来要求 `)` 紧跟，加了钩子就误报）。
  assert.ok(/registerWindowControls\(\s*\(\)\s*=>\s*getMainWindow\(\)\s*[,)]/.test(mainTs),
    'main.ts 未以 getter 方式注册窗口控制通道');
});

// ───────────────────────── ③ 菜单：一份定义，按 id 回流 ─────────────────────────

test('每个可点击菜单项都有稳定 id（否则自绘菜单里点了没反应）', () => {
  // 根菜单「关于」的 id 是 2026-09-24 事故的直接教训：漏了它会让整个下拉**开机即展开、永不收起**
  // （渲染层曾用空串表示"全部收起"，而漏 id 的项序列化出来正好是空串 → '' === '' 恒真）。
  for (const id of ['menu.about', 'menu.about_app', 'menu.language', 'menu.licenses', 'menu.quit']) {
    assert.ok(windowManagerCode.includes(`id: '${id}'`), `菜单项缺少 id: ${id}`);
  }
  // 语言子项是动态生成的，id 必须带语言代码（渲染层据此给当前语言打勾）
  assert.ok(/id:\s*`menu\.language\.\$\{lang\.code\}`/.test(windowManagerCode),
    '语言子项 id 未带语言代码（渲染层无法标记当前语言）');
  // 分隔线不需要 id（它是纯视觉元素）
  assert.ok(/type:\s*'separator'/.test(windowManagerCode), '缺少分隔线');
});

/**
 * 结构不变量：**菜单模板里每个菜单项都必须带 id**。
 *
 * 上一条测试只钉住了"当前这几个 id 存在"，将来新增菜单项时漏写 id 是抓不到的 —— 而漏写 id
 * 正是 2026-09-24 那次事故的成因（症状极隐蔽：不报错、不告警，只是下拉开机即展开、点不掉）。
 * 这里按源码顺序验证：每个 `label:` 之前（且在上一个 `label:` 之后）必须出现过 `id:`。
 */
test('菜单模板里每个菜单项都必须带 id（漏写会导致下拉永久展开）', () => {
  const start = windowManagerCode.indexOf('function buildMenu(');
  const tpl = windowManagerCode.slice(start, windowManagerCode.indexOf('Menu.buildFromTemplate', start));

  const hits = [...tpl.matchAll(/(\bid|\blabel):\s*/g)];
  let idSince = 0;
  let checked = 0;
  const missing: string[] = [];
  for (const h of hits) {
    const rest = tpl.slice(h.index, h.index + 44);
    if (h[1] === 'id') { idSince++; continue; }
    if (/^label:\s*string\b/.test(rest)) continue;  // TS 类型标注 `{ code: string; label: string }`
    checked++;
    if (idSince === 0) missing.push(rest.split('\n')[0]);
    idSince = 0;
  }
  assert.ok(checked >= 6, `只解析出 ${checked} 个菜单项，解析逻辑可能已失效（断言会失去意义）`);
  assert.deepEqual(missing, [],
    `这些菜单项没有 id：${missing.join(' | ')}。\n` +
    '每个可点击项都必须有稳定 id：渲染层用 id 当"当前展开项"的比较键，' +
    '漏写会序列化成空串 → 该菜单开机即展开、且怎么点都收不起来（见 CLAUDE.md 3.297）。');
});

test('序列化对缺失 id 兜底、渲染层收起态用 null（空串会与"收起"混淆）', () => {
  // 主进程侧兜底：即使将来有人忘了写 id，也不会再下发空 id
  const ser = windowManagerCode.slice(windowManagerCode.indexOf('function serializeMenu('));
  const serBody = ser.slice(0, ser.indexOf('\n}') + 2);
  assert.ok(/auto\.item\./.test(serBody), 'serializeMenu 未给缺失 id 的可点击项兜底生成 id');
  assert.ok(/auto\.sep\./.test(serBody), 'serializeMenu 未给分隔线生成 id（渲染层的 :key 不能为空）');
  assert.ok(!/id:\s*it\.id\s*\|\|\s*''/.test(serBody), 'serializeMenu 仍会下发空 id（事故成因）');

  // 渲染层侧兜底：key 归一化 + 收起态用 null，两处缺一不可
  assert.ok(/function normalizeMenu\(/.test(titleBarCode), '缺少菜单归一化（空 key 无法兜底）');
  assert.ok(/path:\$\{path\}/.test(titleBarCode), '归一化未用索引路径兜底空 id');
  const keyInit = /const openRootKey = ref<string \| null>\(([^)]*)\)/.exec(titleBarCode);
  assert.ok(keyInit, '未找到 openRootKey 的声明');
  assert.equal(keyInit![1].trim(), 'null', `展开态初值必须是 null（当前 ${keyInit![1].trim()}）：开机必须收起`);
  assert.ok(/const openSubKey = ref<string \| null>\(null\)/.test(titleBarCode), 'openSubKey 初值必须是 null');
  // 历史写法必须彻底消失：用空串表示"收起"就是事故本身
  assert.ok(!/openRootId|openSubId/.test(titleBarCode), '仍存在用空串表示收起态的旧写法（openRootId/openSubId）');
  assert.ok(!/open(Root|Sub)Key\.value = ''/.test(titleBarCode),
    '出现了把空串赋给开合状态的写法（空串会与"漏 id 的项"相等 → 该菜单永久展开）');
});

test('菜单只有一份定义：序列化下发 + 按 id 调用同一个 click 处理函数', () => {
  // 序列化必须递归（含 children），且不能把 click 函数/实例透出去
  assert.ok(/function serializeMenu\(/.test(windowManagerCode), '缺少菜单序列化函数');
  const ser = windowManagerCode.slice(windowManagerCode.indexOf('function serializeMenu('));
  const serBody = ser.slice(0, ser.indexOf('\n}') + 2);
  assert.ok(/children\s*=\s*serializeMenu\(/.test(serBody), '序列化未递归子菜单');
  assert.ok(!/click/.test(serBody), '序列化把 click 函数透给了渲染层（跨进程传不了函数，应只传 id）');
  // 下发 + 回流
  assert.ok(/'menu:tree'/.test(windowManagerCode), '未向渲染层下发菜单树（menu:tree）');
  assert.ok(/ipcMain\.handle\('menu:get-tree'/.test(windowManagerCode), '未提供 menu:get-tree（渲染层挂载时会漏消息）');
  assert.ok(/ipcMain\.handle\('menu:invoke'/.test(windowManagerCode), '未提供 menu:invoke');
  assert.ok(/item\.click\(/.test(windowManagerCode),
    'menu:invoke 未调用原生菜单项原本的 click 处理函数（会在主进程里长出第二套菜单逻辑）');
  // buildMenu 之后必须同步一次（切语言时 buildMenu 会被重调，标题栏文案才会跟着变）
  const build = windowManagerCode.slice(windowManagerCode.indexOf('function buildMenu('));
  assert.ok(/syncMenuToRenderer\(\)/.test(build.slice(0, build.indexOf('\n}') + 2)),
    'buildMenu 未在下发菜单树（切语言后自绘菜单仍是旧语言）');
  assert.ok(/registerMenuIpc\(\)/.test(mainTs), 'main.ts 未注册菜单通道');
  assert.ok(/registerMenuIpc\(\)[\s\S]{0,200}buildMenu\(\)/.test(mainTs),
    'registerMenuIpc 必须在 buildMenu 之前调用（否则渲染层拉取到空菜单树）');
});

test('菜单嵌套深度被钉在两级（渲染层 UI 只画两级）', () => {
  // TitleBar.vue 只实现"根菜单 → 下拉 → 二级飞出"两级，第三级没有对应 UI（会静默看不见）。
  // 若将来要加第三级菜单，必须同步改 TitleBar 并把这里的期望值一起改掉。
  // 只在**菜单模板**范围内计数（serializeMenu 里也有 submenu 字样，但那不是菜单结构）。
  const start = windowManagerCode.indexOf('function buildMenu(');
  const templateSrc = windowManagerCode.slice(start, windowManagerCode.indexOf('Menu.buildFromTemplate', start));
  const submenuCount = (templateSrc.match(/\bsubmenu:/g) || []).length;
  assert.equal(submenuCount, 2,
    `菜单模板里 submenu 出现 ${submenuCount} 次（期望 2：关于 → 子项，软件语言 → 语言列表）。` +
    '若新增了菜单层级，请同步在 TitleBar.vue 里画出对应层级');
});

// ───────────────────────── ④ 渲染层桥接与类型 ─────────────────────────

test('preload 暴露窗口控制与菜单 API，且类型声明齐备', () => {
  const apis = [
    'windowMinimize', 'windowToggleMaximize', 'windowClose',
    'getWindowState', 'onWindowState',
    'getMenuTree', 'onMenuTree', 'invokeMenuItem',
  ];
  for (const api of apis) {
    assert.ok(preload.includes(`${api}:`), `preload 未暴露 ${api}`);
    assert.ok(globalDts.includes(`${api}:`), `global.d.ts 缺少 ${api} 的类型声明`);
  }
  for (const ch of ['window:minimize', 'window:toggle-maximize', 'window:close', 'window:state', 'menu:get-tree', 'menu:invoke']) {
    assert.ok(preload.includes(`'${ch}'`), `preload 未接通道 ${ch}`);
  }
});

// ───────────────────────── ⑤ TitleBar.vue ─────────────────────────

test('TitleBar 用动态菜单树 + $t，不写菜单文案', () => {
  assert.ok(/v-for="root in menuTree"/.test(titleBarCode), '菜单未按主进程下发的树渲染');
  assert.ok(/window\.api\?\.getMenuTree\?\.\(\)/.test(titleBarCode), '未主动拉取菜单树');
  assert.ok(/onMenuTree\?\./.test(titleBarCode), '未订阅菜单树更新（切语言后不会重绘）');
  assert.ok(/window\.api\?\.invokeMenuItem\?\.\(/.test(titleBarCode),
    '菜单点击未回传 id 给主进程执行');
  // 回传的必须是**归一化后的 key**（即主进程下发的 id）：漏 id 时它是 `path:0-1`，
  // 主进程查不到会打日志，但至少不会出现"点了没反应且无从排查"
  assert.ok(/const id = node\.key[\s\S]{0,200}invokeMenuItem\?\.\(id\)/.test(titleBarCode),
    'invoke 未把归一化 key（= 菜单项 id）作为 id 回传');
  // 菜单文案必须来自主进程：这里不得出现中文菜单名（出现即等于长出第二份语言表）
  const tpl = titleBar.slice(titleBar.indexOf('<template>'), titleBar.lastIndexOf('</template>'));
  assert.ok(!/关于|软件语言|开源许可|退出/.test(tpl),
    'TitleBar 模板里出现了硬编码的菜单文案：菜单文案只能由主进程下发');
  // 需要翻译的只有三个按钮 title，必须走 $t（模板裸 t() 压缩后会被 v-for 变量遮蔽而炸）
  assert.ok(titleBarCode.includes("$t('TitleBar.Minimize')"), '最小化按钮未走语言键');
  assert.ok(titleBarCode.includes("$t('TitleBar.Maximize')"), '最大化按钮未走语言键');
  assert.ok(titleBarCode.includes("$t('TitleBar.Restore')"), '还原态未走语言键（图标在最大化后要换成"还原"）');
  assert.ok(titleBarCode.includes("$t('TitleBar.Close')"), '关闭按钮未走语言键');
  assert.ok(!/(?<![\w.$])t\('TitleBar\./.test(titleBarCode), '模板里用了裸 t()，应改为 $t()');
});

test('TitleBar 的平台分支与拖动区正确', () => {
  // macOS：原生红绿灯 + 系统菜单栏 → 不画菜单栏、不画窗口按钮，只留品牌
  const notMacCount = (titleBarCode.match(/v-if="!isMac"/g) || []).length;
  assert.equal(notMacCount, 2, '菜单栏与窗口按钮都要在 macOS 下隐藏（v-if="!isMac"）');
  assert.ok(/\.ts-bar\.is-mac/.test(titleBarCode), 'macOS 未给标题栏留出红绿灯的位置');
  // 拖动区：整条标题栏可拖动，交互元素必须让出来，否则点不动
  assert.ok(/-webkit-app-region:\s*drag/.test(titleBarCode), '标题栏未设置窗口拖动区');
  assert.ok(/-webkit-app-region:\s*no-drag/.test(titleBarCode), '交互元素未从拖动区里排除（按钮会点不动）');
  const menuBlock = titleBarCode.slice(titleBarCode.indexOf('.ts-menu {'));
  assert.ok(/no-drag/.test(menuBlock.slice(0, 260)), '菜单栏未设置 no-drag（点不到菜单）');
  const ctlsBlock = titleBarCode.slice(titleBarCode.indexOf('.ts-ctls {'));
  assert.ok(/no-drag/.test(ctlsBlock.slice(0, 260)), '窗口按钮未设置 no-drag（点不到按钮）');
});

test('TitleBar 的悬停动效与关闭态可辨识', () => {
  // 用户明确要求"鼠标经过要有灵动效果"：至少要有过渡 + 弹性曲线 + 悬停态差异
  assert.ok(/transition:[^;]*cubic-bezier\(0\.34,\s*1\.56,\s*0\.64,\s*1\)/.test(titleBarCode),
    '缺少弹性过渡曲线（悬停"弹一下"的观感来源）');
  assert.ok(/\.ts-root-btn:hover/.test(titleBarCode), '根菜单按钮没有悬停态');
  assert.ok(/\.ts-item:hover/.test(titleBarCode), '菜单项没有悬停态');
  assert.ok(/\.ts-ctl:hover/.test(titleBarCode), '窗口按钮没有悬停态');
  // 关闭按钮悬停转红：防止在"最大化"旁边误点关闭
  assert.ok(/\.ts-ctl\.is-close:hover[\s\S]{0,120}#dc2626/.test(titleBarCode),
    '关闭按钮悬停未转红（误点风险）');
});

test('TitleBar 的菜单交互细节（间隙不误关、外部点击收起）', () => {
  // 根按钮与下拉之间有 6px 间隙，指针穿过时会触发 mouseleave：必须"延迟收起 + 进入即撤销"
  assert.ok(/scheduleClose/.test(titleBarCode) && /cancelClose/.test(titleBarCode),
    '缺少 mouseleave 延迟收起：鼠标从按钮移向下拉面板的途中菜单会闪一下关掉');
  assert.ok(/setTimeout\([\s\S]{0,80}closeMenus\(\)/.test(titleBarCode),
    '延迟收起未真正调用 closeMenus');
  assert.ok(/addEventListener\('mousedown'/.test(titleBarCode) && /contains\(ev\.target/.test(titleBarCode),
    '未实现"点击标题栏之外收起菜单"');
  assert.ok(/Escape/.test(titleBarCode), '缺少 Esc 收起菜单');
});

/**
 * 下拉菜单的开合行为（2026-09-24 二次修正，用户需求）。
 *
 * 用户原始反馈：「关于」的下拉**开机即展开、鼠标移开也不收」，要求"鼠标靠近或点击『关于』
 * 才显示，鼠标离开（含二级三级菜单）必须自动隐藏"。
 * 根因是"根菜单项漏 id + 用空串表示收起态"，见上方 id 相关两条测试；
 * 这里钉住**交互接线本身**：开合的每个入口/出口都必须存在，且下拉必须由 `v-if` 控制渲染。
 */
test('下拉菜单：悬停/点击才展开，鼠标离开自动收起', () => {
  const tpl = titleBar.slice(titleBar.indexOf('<template>'), titleBar.lastIndexOf('</template>'));

  // ① 下拉必须是 v-if 控制的（曾经因为空 key 恒等于收起态而"永久渲染"）
  assert.ok(/v-if="openRootKey === root\.key"/.test(titleBarCode),
    '根下拉未由 v-if 控制渲染（会出现"永久展开"）');
  assert.ok(/v-if="openSubKey === child\.key"/.test(titleBarCode),
    '二级飞出面板未由 v-if 控制渲染');
  assert.ok(/:key="root\.key"/.test(titleBarCode), '根菜单 v-for 的 key 必须用归一化 key');

  // ② 悬停展开：指针进入根按钮 → 延时展开（防误触：横穿标题栏不会弹菜单）
  assert.ok(/@mouseenter="hoverRoot\(root\)"/.test(tpl), '根按钮未接悬停展开');
  assert.ok(/@mouseleave="cancelOpen"/.test(tpl), '根按钮未在指针离开时撤销"待展开"');
  assert.ok(/HOVER_OPEN_DELAY_MS/.test(titleBarCode), '缺少悬停展开的防误触延时');
  const hoverFn = titleBarCode.slice(titleBarCode.indexOf('function hoverRoot('));
  assert.ok(/openRootKey\.value = root\.key/.test(hoverFn.slice(0, 700)),
    'hoverRoot 未真正展开菜单（用户要求"鼠标靠近『关于』就显示"）');
  // 已经展开时切换到别的根菜单必须**即时**（等延时会让手感发涩）
  assert.ok(/if \(openRootKey\.value !== null\)[\s\S]{0,120}switchRoot\(root\)/.test(hoverFn.slice(0, 700)),
    '已有菜单展开时未即时切换（不应再走防误触延时）');

  // ③ 点击展开：不做 toggle（悬停已展开时 toggle 会表现为"点一下就关掉"）
  assert.ok(/@click="pinRoot\(root\)"/.test(tpl), '根按钮未接点击展开');
  const pinFn = titleBarCode.slice(titleBarCode.indexOf('function pinRoot('));
  assert.ok(/pinnedKey\.value === root\.key[\s\S]{0,80}closeMenus\(\)/.test(pinFn.slice(0, 600)),
    '已固定的根菜单再点击应收起（给出明确的手动关闭手势）');
  assert.ok(/pinnedKey\.value = root\.key/.test(pinFn.slice(0, 600)), '点击未把根菜单置为固定态');

  // ④ 鼠标离开自动收起：nav 是菜单栏 + 各级面板的公共祖先，只有真正离开才触发
  assert.ok(/@mouseleave="onMenuLeave"/.test(tpl), '菜单栏未接 mouseleave（鼠标离开不会自动隐藏）');
  const leaveFn = titleBarCode.slice(titleBarCode.indexOf('function onMenuLeave('));
  assert.ok(/cancelOpen\(\)/.test(leaveFn.slice(0, 120)) && /scheduleClose\(\)/.test(leaveFn.slice(0, 160)),
    'onMenuLeave 必须"撤销待展开 + 预约收起"');
  // 进入菜单区域（含各级面板）必须撤销收起：面板虽是绝对定位的"飞出"元素，
  // 但在 DOM 上仍是 nav 的后代，故 mouseenter 会在 nav 上重新触发
  assert.ok(/@mouseenter="cancelClose"/.test(tpl), '缺少"进入菜单区域即撤销收起"');
  assert.ok((tpl.match(/@mouseenter="cancelClose"/g) || []).length >= 2,
    '下拉面板自身也要撤销收起（不能只依赖 nav 的 mouseenter 冒泡）');

  // ⑤ 二级（含其子级）离开也要收起
  assert.ok(/@mouseleave="scheduleSubClose"/.test(tpl), '二级分组未接 mouseleave（飞出面板不会自动收起）');
  assert.ok(/@mouseenter="hoverSub\(child\)"/.test(tpl), '二级分组未接悬停展开');
  assert.ok(/@mouseenter="cancelSubClose"/.test(tpl), '飞出面板未撤销收起（穿过 4px 间隙会被误收）');
  assert.ok(/@mouseenter="closeSub"/.test(tpl), '鼠标移到同级菜单项时未收起飞出面板');
  assert.ok(/SUB_CLOSE_DELAY_MS/.test(titleBarCode), '缺少二级面板的延时收起常量');

  // ⑥ 透明桥：填掉按钮与面板之间的 6px 间隙，让指针"根本不会离开菜单区域"
  assert.ok(/\.ts-drop::before \{/.test(titleBarCode)
    && /top:\s*-8px/.test(titleBarCode.slice(titleBarCode.indexOf('.ts-drop::before {'))),
    '缺少跨越"按钮↔面板"间隙的透明桥（指针穿过间隙会闪一下收起）');
});

/**
 * 飞出面板的"方位"约束（2026-09-24 用户实测事故）。
 *
 * 事故：鼠标从「软件语言」平移到右侧飞出面板的「中文 / English」上时，面板**立刻消失**，
 * 用户"根本没机会选择"。根因是 `@mouseenter="closeSub"` 被**多复制了一份**到飞出面板内部的
 * 菜单项上 —— 本意只想给"面板外的同级菜单项"（如「关于功能」）用，结果变成"指针一进面板就把面板关掉"。
 *
 * 上面那条 `assert.ok(/@mouseenter="closeSub"/)` 抓不住它：模板里有**两处** `closeSub`，
 * 删掉错的那一处、字符串断言照样通过（这正是它当年没拦住事故的原因）。
 * 故这里改成**按模板 AST 判定方位**：`closeSub` 只能出现在 `.ts-sub` 面板**之外**。
 */
test('飞出面板内部的菜单项不得绑收起动作（否则指针一进面板就把自己关掉）', () => {
  const { descriptor, errors } = parse(titleBar, { filename: 'TitleBar.vue' });
  assert.equal(errors.length, 0, 'TitleBar.vue 解析失败，AST 断言无法进行');

  /** 元素节点上的 class（静态 class 属性；本文件用的是 class="xxx" 写法） */
  const classOf = (n: any): string =>
    (n.props || [])
      .filter((pr: any) => pr.type === 6 && pr.name === 'class')
      .map((pr: any) => pr.value?.content || '')
      .join(' ');

  /** 元素节点上 `@mouseenter="xxx"` 绑定的表达式 */
  const mouseEnterOf = (n: any): string[] =>
    (n.props || [])
      .filter((pr: any) => pr.type === 7 && pr.name === 'on' && pr.arg?.content === 'mouseenter')
      .map((pr: any) => String(pr.exp?.content || '').trim());

  const found: { tag: string; cls: string; exp: string; insideSub: boolean }[] = [];
  let subPanel: any = null;

  (function walk(n: any, insideSub: boolean): void {
    if (!n || typeof n !== 'object') return;
    let nextInside = insideSub;
    if (n.type === 1) {
      const cls = classOf(n);
      // 飞出面板：`class="ts-drop ts-sub"`
      const isSubPanel = /(^|\s)ts-sub(\s|$)/.test(cls);
      for (const exp of mouseEnterOf(n)) {
        found.push({ tag: n.tag, cls, exp, insideSub: insideSub || isSubPanel });
      }
      if (isSubPanel) subPanel = n;
      nextInside = insideSub || isSubPanel;
    }
    for (const child of n.children || []) walk(child, nextInside);
  })(descriptor.template?.ast, false);

  // ① 事故形态：飞出面板内部的项把 mouseenter 接到了 closeSub
  const badInside = found.filter((f) => f.insideSub && /\bcloseSub\b/.test(f.exp));
  assert.deepEqual(badInside.map((f) => `${f.tag}.${f.cls} → ${f.exp}`), [],
    '飞出面板（.ts-sub）内部的菜单项把 mouseenter 接到了 closeSub —— '
    + '指针刚移到「中文 / English」上，面板就会被自己关掉，用户来不及点（真实事故）');

  // ② 面板"进得来、留得住"：面板自身及其内部项都要撤销二级收起
  assert.ok(subPanel, '模板里找不到 class 含 ts-sub 的飞出面板节点');
  assert.ok(mouseEnterOf(subPanel).some((e) => e.includes('cancelSubClose')),
    '飞出面板自身未接 mouseenter=cancelSubClose（从分组平移进来会被 160ms 定时器收起）');
  const insideCancel = found.filter((f) => f.insideSub && /cancelSubClose/.test(f.exp));
  assert.ok(insideCancel.length >= 1, '飞出面板内部没有任何"保持展开"的兜底（应至少有一处 cancelSubClose）');

  // ③ 面板外的同级菜单项仍然要能收起它（否则面板会挡住下面的菜单项）
  const outsideClose = found.filter((f) => !f.insideSub && /\bcloseSub\b/.test(f.exp));
  assert.ok(outsideClose.length >= 1,
    '面板之外的同级菜单项丢了 mouseenter=closeSub（鼠标移到「关于功能」时飞出面板不会收起）');

  // ④ 二级飞出面板的透明桥是**水平方向**的（4px 间隙在左右，不在上下）
  const subBridge = /\.ts-drop\.ts-sub::before\s*\{([\s\S]*?)\}/.exec(titleBarCode)?.[1] || '';
  assert.ok(/left:\s*-\d+px/.test(subBridge) && /width:\s*\d+px/.test(subBridge),
    '二级飞出面板缺少横向透明桥：穿越"分组↔面板"的 4px 间隙会触发离开，面板闪一下收起');
});

// ───────────────────────── ⑥ App.vue 挂载与高度 ─────────────────────────

test('App.vue 挂载 TitleBar 且内容面板高度减去了标题栏', () => {
  assert.ok(appVue.includes('import TitleBar from'), 'App.vue 未引入 TitleBar');
  const iBar = appVue.indexOf('<TitleBar />');
  const iContent = appVue.indexOf('class="content-with-menu"');
  assert.ok(iBar > 0, 'App.vue 未挂载 <TitleBar />');
  assert.ok(iBar < iContent, '<TitleBar /> 必须在内容区之前（它是窗口最上面一行）');
  assert.ok(/--titlebar-height:\s*\d+px/.test(appVue), 'App.vue 未定义 --titlebar-height 变量');
  // 无边框窗口把标题栏变成了应用内部的一行：面板高度不减它就会溢出（底部状态栏被顶出视口）
  assert.ok(/height:\s*calc\(100vh - var\(--titlebar-height\) - var\(--statusbar-height\)/.test(appVue),
    '.app-content-panel 的高度没有减掉标题栏高度（会溢出 40px）');
  // 标题栏样式要用同一个变量（两处写死数字迟早漂移）
  assert.ok(/height:\s*var\(--titlebar-height,\s*\d+px\)/.test(titleBarCode),
    'TitleBar 未使用 --titlebar-height 变量');
  const declared = Number(/--titlebar-height:\s*(\d+)px/.exec(appVue)?.[1]);
  const fallback = Number(/var\(--titlebar-height,\s*(\d+)px\)/.exec(titleBarCode)?.[1]);
  assert.equal(fallback, declared, `标题栏高度两处不一致：App.vue=${declared}px / TitleBar=${fallback}px`);
  // 状态栏高度变量要与 StatusBar.vue 的实际高度一致
  const statusBar = read('../src/components/StatusBar.vue');
  const barHeight = Number(/\.status-bar-container\s*\{[\s\S]{0,200}?height:\s*(\d+)px/.exec(statusBar)?.[1]);
  const declaredStatus = Number(/--statusbar-height:\s*(\d+)px/.exec(appVue)?.[1]);
  assert.equal(declaredStatus, barHeight, `状态栏高度两处不一致：App.vue=${declaredStatus}px / StatusBar=${barHeight}px`);
});

// ───────────────────────── ⑦ 语言包 ─────────────────────────

test('TitleBar 文案键中英齐备（缺了英文环境会显示中文）', () => {
  for (const key of ['Minimize', 'Maximize', 'Restore', 'Close']) {
    assert.ok(cnLang.includes(`"${key}"`), `中文包缺少 TitleBar.${key}`);
    assert.ok(enLang.includes(`"${key}"`), `英文包缺少 TitleBar.${key}`);
  }
  const cn = JSON.parse(cnLang);
  const en = JSON.parse(enLang);
  assert.deepEqual(Object.keys(cn.TitleBar).sort(), ['Close', 'Maximize', 'Minimize', 'Restore'],
    '中文包 TitleBar 键集异常');
  assert.deepEqual(Object.keys(en.TitleBar).sort(), Object.keys(cn.TitleBar).sort(),
    'TitleBar 中英键集不一致');
});
