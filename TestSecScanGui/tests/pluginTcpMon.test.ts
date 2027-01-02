/**
 * pluginTcpMon.test.ts —— TCP 数据监控器插件（plugin-tcpmon-0001）护栏（2026-09-27）
 *
 * 3.370 一轮修复的机器护栏：
 *   1. 三处副本产物一致（控制器包 build / GUI dev / GuiConfig 安装副本）；
 *   2. 四端分页：App.vue 六个页签（GUI/扫描节点/AiAgent/控制器/指令发送/使用说明），
 *      LiveTab 按 source 分流（0=GUI 1=控制器 2=扫描节点 3=AiAgent）；
 *   3. 暂停按钮标题跟随捕获状态（修复：曾引用未定义的 `paused` 导致永远显示「暂停」，
 *      用户误以为默认是停止状态、点了也没反应）；
 *   4. 三级/四级指令气泡 = 控制器 matchTarget 的真实寻址语义（all/gui/scan/aiagent/UUID、
 *      回信留空自动填本机 UUID）；
 *   5. 指令发送联动：SendTab 发送成功 emit('sent') → App 登记待匹配 → 命中帧打 hit 高亮；
 *   6. 三级指令下拉不再用原生 datalist（Electron 里弹出位置错乱、鼠标一靠近就失焦消失）；
 *   7. 表格/详情高度可拖拽（acm-resizer + detailH 持久化）；
 *   8. 「未连接」根因修复：宿主 pluginHost 启动即查询 tcp:status（此前只在状态变化时更新，
 *      插件页打开时连接早已建立、永远显示未连接）。
 *
 * 1.2.0（2026-09-28）一轮修复的机器护栏：
 *   9. 捕获是**显式开关**：默认停止、onMounted 不订阅、停止即退订；宿主侧无订阅者时零开销
 *      （TcpClient 帧构造总开关 + pluginHost 按订阅数同步 + tcp:monitorEnabled IPC）；
 *  10. 指令发送新增「发送来源」（GUI / 控制器 / 扫描节点 / AiAgent），并按控制器真实寻址
 *      自动填一级/三级指令；一级指令去掉控制器**并不存在**的 toScan 通道（改 ProcessedTraffic），
 *      跨端二级指令按 GuiRelay 白名单告警。
 *
 * 1.2.0（2026-09-28）UI 重布局的机器护栏：
 *  11. 尺寸链：插件跑在宿主 iframe（独立文档）里，html/body/#app 默认无高度 ⇒ 必须显式
 *      建 100% 链，根容器铺满整屏；内容区用 flex 填满，**不得再用 100vh − 260px 这类魔数**
 *      （与宿主 .app-content-panel 的高度公式脱节，会溢出或留白）；
 *  12. 工具条单行化：「捕获关键字」输入框 + 按钮同行不折行（flex nowrap），chips 独立成行；
 *  13. 长文字一律进气球：先前的常驻说明（hero subtitle、captureOffTip）改为 TipBubble；
 *  14. 「添加」按钮更名「搜索」（用户反馈：行为本就是过滤式检索）；
 *  15. 指令发送页控件铺满：来源+一~四级指令+常用示例合并单行、JSON 域吃满剩余高度。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { inflateRawSync } from 'node:zlib';

const WS = fileURLToPath(new URL('../..', import.meta.url));
const PKG = join(WS, 'TestSecController', 'CtlConfig', 'plugins', 'plugin-tcpmon-0001');
const SRC = join(PKG, 'Plugin', 'gui', 'plugin-tcpmon-0001', 'source', 'src');
const BUILD = join(PKG, 'Plugin', 'gui', 'plugin-tcpmon-0001', 'build');
const GUI_DEV = join(WS, 'TestSecScanGui', 'plugins', 'plugin-tcpmon-0001');
const GUI_INST = join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins', 'plugin-tcpmon-0001');

function read(p: string): string {
  assert.ok(existsSync(p), `文件不存在: ${p}`);
  return readFileSync(p, 'utf-8');
}
function bundleOf(dir: string): { js: string; html: string } {
  const assets = join(dir, 'assets');
  assert.ok(existsSync(assets), `缺少 assets 目录: ${assets}`);
  const js = readdirSync(assets).filter((f) => f.endsWith('.js'));
  assert.equal(js.length, 1, `assets 下应恰好一个 js bundle: ${dir}`);
  return { js: readFileSync(join(assets, js[0]), 'utf-8'), html: read(join(dir, 'index.html')) };
}

// —— 最小 zip 读取（2026-12-16）：GuiConfig 安装副本自 2026-09 起改为 package.zip 缓存
// （ipcPlugin.ts 读取 GuiConfig/plugins/<uuid>/package.zip 安装），旧的"解包 assets/index.html"
// 断言口径失效。这里直接解析 zip 中央目录，取出 build 产物比对，护栏本意（三处副本产物一致）不变。
function zipReadEntry(zipPath: string, entryName: string): Buffer {
  const buf = readFileSync(zipPath);
  // 从尾部找 EOCD（0x06054b50）
  let eocd = -1;
  for (let i = buf.length - 22; i >= 0; i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) { eocd = i; break; }
  }
  assert.ok(eocd >= 0, `package.zip 结构非法（找不到 EOCD）: ${zipPath}`);
  const total = buf.readUInt16LE(eocd + 10);
  let off = buf.readUInt32LE(eocd + 16);
  for (let n = 0; n < total; n++) {
    assert.equal(buf.readUInt32LE(off), 0x02014b50, `中央目录项损坏: ${zipPath}`);
    const method = buf.readUInt16LE(off + 10);
    const compSize = buf.readUInt32LE(off + 20);
    const nameLen = buf.readUInt16LE(off + 28);
    const extraLen = buf.readUInt16LE(off + 30);
    const cmtLen = buf.readUInt16LE(off + 32);
    const localOff = buf.readUInt32LE(off + 42);
    const name = buf.toString('utf-8', off + 46, off + 46 + nameLen);
    if (name.replace(/\\/g, '/') === entryName) {
      // local header
      assert.equal(buf.readUInt32LE(localOff), 0x04034b50, `本地头损坏: ${zipPath}`);
      const lNameLen = buf.readUInt16LE(localOff + 26);
      const lExtraLen = buf.readUInt16LE(localOff + 28);
      const dataStart = localOff + 30 + lNameLen + lExtraLen;
      const raw = buf.subarray(dataStart, dataStart + compSize);
      return method === 0 ? Buffer.from(raw) : inflateRawSync(raw);
    }
    off += 46 + nameLen + extraLen + cmtLen;
  }
  assert.fail(`package.zip 内缺少 ${entryName}: ${zipPath}`);
  return Buffer.alloc(0);
}

const ZIP_BUILD_PREFIX = 'Plugin/gui/plugin-tcpmon-0001/build';

/** 从 GuiConfig 的 package.zip 缓存里取 build 产物（与 bundleOf 同口径） */
function bundleOfZip(zipPath: string): { js: string; html: string } {
  assert.ok(existsSync(zipPath), `缺少 package.zip 缓存: ${zipPath}`);
  // build/assets 下恰好一个 js
  const buf = readFileSync(zipPath);
  let eocd = -1;
  for (let i = buf.length - 22; i >= 0; i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) { eocd = i; break; }
  }
  const total = buf.readUInt16LE(eocd + 10);
  let off = buf.readUInt32LE(eocd + 16);
  const jsNames: string[] = [];
  for (let n = 0; n < total; n++) {
    const nameLen = buf.readUInt16LE(off + 28);
    const extraLen = buf.readUInt16LE(off + 30);
    const cmtLen = buf.readUInt16LE(off + 32);
    const name = buf.toString('utf-8', off + 46, off + 46 + nameLen);
    const norm = name.replace(/\\/g, '/');
    if (norm.startsWith(ZIP_BUILD_PREFIX + '/assets/') && norm.endsWith('.js')) jsNames.push(norm);
    off += 46 + nameLen + extraLen + cmtLen;
  }
  assert.equal(jsNames.length, 1, `package.zip build/assets 下应恰好一个 js: ${zipPath}`);
  return {
    js: zipReadEntry(zipPath, jsNames[0]).toString('utf-8'),
    html: zipReadEntry(zipPath, ZIP_BUILD_PREFIX + '/index.html').toString('utf-8'),
  };
}

test('三处副本产物一致（控制器包 build / GUI dev / GuiConfig 安装副本）', (t) => {
  const a = bundleOf(BUILD);
  const b = bundleOf(GUI_DEV);
  assert.equal(a.js, b.js, 'GUI dev 副本 bundle 与控制器包 build 不一致（需重拷 dist）');
  assert.equal(a.html, b.html);
  // GuiConfig 安装副本现为 package.zip 缓存（ipcPlugin.ts 安装源），比对 zip 内的 build 产物；
  // 缓存是本机状态（GUI 对账清理会删），缺失时只比前两处
  const ZIP = join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins', 'plugin-tcpmon-0001', 'package.zip');
  if (!existsSync(ZIP)) { t.skip('本机无 GuiConfig package.zip 缓存，跳过安装副本比对'); return }
  const c = bundleOfZip(join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins', 'plugin-tcpmon-0001', 'package.zip'));
  assert.equal(a.js, c.js, 'GuiConfig package.zip 内 bundle 与控制器包 build 不一致（需重打包）');
  assert.equal(a.html, c.html);
});

test('四端分页：六个页签 + LiveTab 按 source 分流', () => {
  const app = read(join(SRC, 'App.vue'));
  for (const key of ['gui', 'scan', 'aiagent', 'ctl', 'send', 'about']) {
    assert.ok(app.includes(`key: '${key}'`), `App.vue 缺少页签 ${key}`);
  }
  const live = read(join(SRC, 'components', 'LiveTab.vue'));
  // 分流规则：send → GUI；recv 按 source（0=GUI 1=控制器 2=扫描节点 3=AiAgent）；未知 recv 归控制器
  assert.ok(live.includes("props.scope === 'gui'") && live.includes("f.dir === 'send' || f.source === '0'"), 'GUI 页签需覆盖 send + source=0');
  assert.ok(live.includes("f.source === '2'"), '扫描节点页签需按 source=2 分流');
  assert.ok(live.includes("f.source === '3'"), 'AiAgent 页签需按 source=3 分流');
});

test('暂停按钮标题跟随捕获状态（store.paused，修复未定义变量导致永远显示「暂停」）', () => {
  const live = read(join(SRC, 'components', 'LiveTab.vue'));
  assert.ok(
    live.includes('store.starting ? t.starting : (store.paused ? t.resume : t.pause)'),
    '捕获按钮必须绑定 store.paused（并带订阅中态）'
  );
  assert.ok(!/\{\{\s*paused\s*\?/.test(live), '模板不得引用未定义的裸 paused');
});

test('捕获是显式开关：默认停止 + onMounted 不订阅 + 停止即退订（2026-09-28 修复）', () => {
  const app = read(join(SRC, 'App.vue'));
  // 默认停止：宿主启动时会挂载全部插件 iframe（v-show），默认 false 等于"开机即在后台抓包"
  assert.ok(/paused:\s*true/.test(app), 'store.paused 默认必须是 true（默认停止捕获）');
  assert.ok(!/paused:\s*false/.test(app), '不得再默认开始捕获');
  // onMounted 里不得出现 tcp.monitor 订阅；订阅只能发生在用户点「开始捕获」的 startCapture
  const mounted = app.slice(app.indexOf('onMounted('), app.indexOf('onUnmounted('));
  assert.ok(!mounted.includes('tcp.monitor('), 'onMounted 不得订阅 tcp.monitor（插件 iframe 启动即挂载）');
  assert.ok(app.includes('async function startCapture()') && app.includes('sdk().tcp.monitor(pushFrame)'),
    '捕获订阅必须集中在 startCapture（用户点「开始捕获」触发）');
  assert.ok(app.includes('function stopCapture()') && unmountContainsStop(app),
    '停止捕获必须退订（offMonitor()）且页面销毁时也要退订');
  // 宿主侧：无订阅者时零开销
  const tcpClient = read(join(WS, 'TestSecScanGui', 'electron', 'eleMain', 'TcpClient.ts'));
  assert.ok(tcpClient.includes('_monEnabled') && tcpClient.includes('setFrameMonitorEnabled'),
    '宿主 TcpClient 需有帧构造总开关（无订阅者时连帧都不构造）');
  const host = read(join(WS, 'TestSecScanGui', 'src', 'plugin', 'pluginHost.ts'));
  assert.ok(host.includes('syncTcpMonEnabled') && host.includes('setTcpMonEnabled'),
    'pluginHost 需按订阅数 0↔1 同步主进程总开关');
  const main = read(join(WS, 'TestSecScanGui', 'electron', 'main.ts'));
  assert.ok(main.includes("ipcMain.handle('tcp:monitorEnabled'"), '主进程需提供 tcp:monitorEnabled 通道');
  const preload = read(join(WS, 'TestSecScanGui', 'electron', 'preload.ts'));
  assert.ok(preload.includes("ipcRenderer.invoke('tcp:monitorEnabled'"), 'preload 需暴露 setTcpMonEnabled');
});

function unmountContainsStop(app: string): boolean {
  const i = app.indexOf('onUnmounted(');
  return app.slice(i, i + 400).includes('stopCapture()');
}

test('指令发送可选「发送来源」（GUI / 控制器 / 扫描节点 / AiAgent，2026-09-28 新增）', () => {
  const send = read(join(SRC, 'components', 'SendTab.vue'));
  for (const k of ['gui', 'ctl', 'scan', 'aiagent']) {
    assert.ok(send.includes(`${k}: { c1: 'MainGui'`) || send.includes(`${k}: {`), `缺少发送来源预设 ${k}`);
  }
  assert.ok(send.includes("value=\"scan\"") && send.includes("value=\"aiagent\""), '来源下拉需包含扫描节点 / AiAgent');
  assert.ok(send.includes('RELAY_COMMANDS'), '需带控制器转发白名单（GuiRelay.go 的 guiRelayCommands）校验');
  // 通道必须真实存在：GUI 角色只被放行 MainGui / ProcessedTraffic，控制器没有 toScan 通道
  assert.ok(send.includes('value="ProcessedTraffic"'), '一级指令下拉需提供 ProcessedTraffic');
  assert.ok(!send.includes('>toScan<'), '一级指令下拉不得再有控制器不存在的 toScan 通道');
  assert.ok(!send.includes("c1: 'toScan'"), '示例里不得再出现 toScan');
  const i18nT = read(join(SRC, 'i18n.ts'));
  assert.ok(i18nT.includes('sendSource') && i18nT.includes('srcToScanWarn'), '缺少发送来源文案/告警文案');
});

test('版本与清单同步（info.yaml / GUI dev plugin.json / GuiConfig 包内 info.yaml 均为 1.2.0）', (t) => {
  assert.ok(read(join(PKG, 'Plugin', 'Controller', 'plugin-tcpmon-0001', 'info.yaml')).includes('version: "1.2.0"'));
  assert.ok(read(join(GUI_DEV, 'plugin.json')).includes('"version": "1.2.0"'));
  // GuiConfig 安装副本现为 package.zip 缓存，包内 info.yaml 即安装清单（缓存缺失时跳过——它是本机状态）
  if (!existsSync(join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins', 'plugin-tcpmon-0001', 'package.zip'))) {
    t.skip('本机无 GuiConfig package.zip 缓存，跳过包内 info.yaml 校验')
    return
  }
  const info = zipReadEntry(
    join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins', 'plugin-tcpmon-0001', 'package.zip'),
    'Plugin/Controller/plugin-tcpmon-0001/info.yaml',
  ).toString('utf-8');
  assert.ok(info.includes('version: "1.2.0"'), 'GuiConfig package.zip 内 info.yaml 版本应为 1.2.0');
});

test('三级/四级指令气泡 = 控制器 matchTarget 的真实寻址语义', () => {
  const i18n = read(join(SRC, 'i18n.ts'));
  assert.ok(i18n.includes('sendC3Tip'), '缺少三级指令气泡文案');
  assert.ok(i18n.includes('sendC4Tip'), '缺少四级指令气泡文案');
  assert.ok(!i18n.includes('sendC34Tip'), '旧的三/四级共用气泡键应已移除');
  // 语义锚点（与 SendTcpDataJson 注释逐字对齐）：all=所有节点；回信留空自动填本机 UUID
  assert.ok(/all\s*=\s*所有节点（含\s*GUI\s*与扫描节点）/.test(i18n), '三级指令文案需说明 all 的完整含义');
  assert.ok(/留空\s*=\s*自动添加当前节点（本机）的\s*UUID/.test(i18n), '四级指令文案需说明留空自动填本机 UUID');
  const send = read(join(SRC, 'components', 'SendTab.vue'));
  assert.ok(send.includes(':content="t.sendC3Tip"') && send.includes(':content="t.sendC4Tip"'), 'cmd3/cmd4 需各自绑定独立气泡');
});

test('指令发送联动：emit(sent) → App 登记 pendingHighlight → 命中帧打 hit 高亮', () => {
  const send = read(join(SRC, 'components', 'SendTab.vue'));
  assert.ok(send.includes("emit('sent'"), 'SendTab 发送成功需 emit sent');
  const app = read(join(SRC, 'App.vue'));
  assert.ok(app.includes('pendingHighlight'), 'App.vue 需登记待匹配参数');
  assert.ok(app.includes('f.hit = true'), '命中帧需打 hit 标记');
  const live = read(join(SRC, 'components', 'LiveTab.vue'));
  assert.ok(live.includes("'acm-row-hit'"), '表格需渲染 acm-row-hit 高亮行');
});

test('三级指令下拉不再使用原生 datalist（Electron 里弹出位置错乱且易失焦消失）', () => {
  const send = read(join(SRC, 'components', 'SendTab.vue'));
  assert.ok(!send.includes('<datalist') && !send.includes('list="acm-node-list"'), '不得再使用 datalist 标签/属性');
  assert.ok(send.includes('@mousedown.prevent="pickCombo(n)"'), '自绘下拉项需 mousedown.prevent 防止输入框失焦');
  const app = read(join(SRC, 'App.vue'));
  assert.ok(app.includes('.acm-combo-list'), '缺少自绘下拉面板样式');
});

test('表格/详情高度可拖拽（acm-resizer + detailH 持久化）', () => {
  const live = read(join(SRC, 'components', 'LiveTab.vue'));
  assert.ok(live.includes('acm-resizer') && live.includes('startResize'), '缺少高度拖拽分隔条');
  assert.ok(live.includes("localStorage.getItem('acmDetailH')"), '详情高度需持久化');
});

test('「未连接」根因：宿主启动即查询 tcp:status（不能只等变化事件）', () => {
  const host = read(join(WS, 'TestSecScanGui', 'src', 'plugin', 'pluginHost.ts'));
  assert.ok(host.includes("window.api?.getTcpStatus?.()"), 'pluginHost 初始化需主动查询当前 TCP 状态');
  const main = read(join(WS, 'TestSecScanGui', 'electron', 'main.ts'));
  assert.ok(main.includes("ipcMain.handle('tcp:status'"), '主进程需提供 tcp:status 查询通道');
  const preload = read(join(WS, 'TestSecScanGui', 'electron', 'preload.ts'));
  assert.ok(preload.includes("getTcpStatus: () => ipcRenderer.invoke('tcp:status')"), 'preload 需暴露 getTcpStatus');
});

test('「未连接」二修：宿主必须把 tcp:status **推送**给插件（订阅通道不能是死的）', () => {
  // 背景（2026-10-13 用户实测）：插件在 onMounted 查一次拿到的值此后**永不更新** ——
  // 插件页打开早于 TCP 建链时查到 false，之后功能明明可用却一直显示「未连接」。
  // 根因：宿主只更新内部变量，从不 pushEvent('tcp:status')，SDK 的 onTcpStatusChange 收不到任何东西。
  const host = read(join(WS, 'TestSecScanGui', 'src', 'plugin', 'pluginHost.ts'));
  assert.ok(host.includes("pushChanged(bridge!, 'tcp:status'"),
    'TCP 状态变化/启动查询后必须 pushChanged(tcp:status) 推给插件（否则 onTcpStatusChange 永远不触发）');
  const n = host.split("pushChanged(bridge!, 'tcp:status'").length - 1;
  assert.ok(n >= 2, `tcp:status 应在「变化回调」与「启动查询」两处都推送，实际 ${n} 处`);
  const sdk = read(join(WS, 'TestSecScanGui', 'plugins-sdk', 'tss-sdk.js'));
  assert.ok(sdk.includes("onEvent('tcp:status'"), 'SDK 的 onTcpStatusChange 需订阅 tcp:status（与宿主推送名一致）');
});

// ── 2026-09-28 UI 重布局护栏 ─────────────────────────────────────────────────

test('尺寸链：iframe 内建 100% 高度链，内容区 flex 填满，不得再有 100vh 魔数（2026-09-28 UI 重布局）', () => {
  const app = read(join(SRC, 'App.vue'));
  // 插件在宿主 iframe 内是独立文档，html/body/#app 默认无高度 ⇒ 必须显式建链
  assert.ok(/html,\s*body\s*\{[^}]*height:\s*100%/.test(app), '需为 iframe 内 html/body 建 height:100% 基线');
  assert.ok(/#app\s*\{[^}]*height:\s*100%/.test(app), '需给 #app 建 height:100%');
  assert.ok(/\.acm-root\s*\{[^}]*height:\s*100%/.test(app), '根容器需 height:100% 铺满 iframe 视口');
  assert.ok(app.includes('.acm-panel') && /\.acm-panel\s*\{[^}]*flex:\s*1 1 auto/.test(app),
    '内容区 .acm-panel 需 flex:1 吃掉剩余高度');
  // 高度链关键：必须 min-height:0，否则 flex 子项不会收缩、内部滚动条失效
  assert.ok(/\.acm-panel\s*\{[^}]*min-height:\s*0/.test(app), '.acm-panel 需 min-height:0（否则内部滚动失效）');
  // 曾经的 bug：height: calc(100vh - 260px)，与宿主面板高度公式脱节
  assert.ok(!app.includes('calc(100vh - 260px)'), '不得再用 calc(100vh - 260px) 魔数（应交给 flex 填满）');
  assert.ok(!/\.acm-live-body\s*\{[^}]*height:\s*calc\(100vh/.test(app), '.acm-live-body 不得用 100vh 算式定高');
  assert.ok(/\.acm-live-body\s*\{[^}]*flex:\s*1 1 auto/.test(app), '.acm-live-body 需 flex:1 填满卡片剩余高度');
});

test('工具条：宽时单行、窄时折行降级，关键字行不成多行（2026-09-28 UI 重布局）', () => {
  const app = read(join(SRC, 'App.vue'));
  // 用户要求"输入框、按钮这些尽可能布局到一行" ⇒ 关键字块本身是一整行（flex 横排）
  assert.ok(/\.acm-kw-row\s*\{[^}]*display:\s*flex/.test(app), '关键字输入行需与按钮同行（flex 横排）');
  // chips 从工具条里挪出来单独一行，避免把工具条挤成多行
  assert.ok(/\.acm-chips\s*\{[^}]*flex-wrap:\s*wrap/.test(app), 'chips 独立成行（可折行）');
  // ★ 2026-09-28 二版修「窄窗口重叠」：工具条必须 **可折行**（曾为 nowrap + 子项不可收缩 ⇒ 溢出重叠）
  assert.ok(/\.acm-toolbar\s*\{[^}]*flex-wrap:\s*wrap/.test(app), '工具条必须可折行（nowrap 会在窄窗口重叠）');
  assert.ok(!/\.acm-toolbar\s*\{[^}]*flex-wrap:\s*nowrap/.test(app), '工具条不得用 nowrap（会造成窄窗口重叠）');
  // 主操作按钮永不收缩；输入框可一路收缩
  assert.ok(/\.acm-kw-row\s+\.acm-btn\s*\{[^}]*flex:\s*0 0 auto/.test(app), '关键字行按钮不得被压缩（压扁认不出）');
  assert.ok(/\.acm-kw-input\s*\{[^}]*min-width:\s*0/.test(app), '关键字输入框需可收缩到 0（下限交给容器）');
});

test('窄窗口不重叠：容器查询隐藏次要项 + 文本用 … 省略（2026-09-28 二版）', () => {
  const app = read(join(SRC, 'App.vue'));
  // 用 @container 而不是 @media：要判断的是"工具条自身可用宽度"，不是 iframe 视口
  assert.ok(app.includes('container-type: inline-size'), '工具条/表单需声明 container-type 以启用容器查询');
  assert.ok(app.includes('@container acmtb'), '缺少工具条窄宽度降级（@container acmtb）');
  assert.ok(app.includes('@container acmgrid'), '缺少发送表单窄宽度降级（@container acmgrid）');
  // 档位：先隐藏节点过滤（次要），再隐藏整块过滤，极窄隐藏操作块
  assert.ok(/@container acmtb \(max-width:\s*760px\)[\s\S]{0,200}acm-filter-node\s*\{\s*display:\s*none/.test(app),
    '760px 档需隐藏节点过滤（次要项）');
  assert.ok(/@container acmtb \(max-width:\s*600px\)[\s\S]{0,200}acm-filter-block\s*\{\s*display:\s*none/.test(app),
    '600px 档需隐藏整块方向/节点过滤');
  assert.ok(/@container acmtb \(max-width:\s*440px\)[\s\S]{0,200}acm-actions-block\s*\{\s*display:\s*none/.test(app),
    '440px 档需隐藏操作块（保留关键字检索 + 开始/停止）');
  assert.ok(/@container acmgrid \(max-width:\s*560px\)[\s\S]{0,160}acm-field--preset\s*\{\s*display:\s*none/.test(app),
    '560px 档需隐藏发送页的「常用示例」列（次要字段）');
  // 文本降级：标题/标签/胶囊/统计 一律 … 省略，绝不撑破容器
  for (const [cls, name] of [
    ['.acm-hero-title', '页标题'], ['.acm-label', '字段标签'], ['.acm-state', '状态胶囊'],
    ['.acm-stat', '统计文字'], ['.acm-card-title', '卡片标题'],
  ] as const) {
    const re = new RegExp(`\\${cls}\\s*\\{[^}]*text-overflow:\\s*ellipsis`);
    assert.ok(re.test(app), `${name}（${cls}）需 text-overflow: ellipsis（窄窗口用 … 代替）`);
  }
  // 页签条：窄时横向滚动，不与右侧语言 chip 重叠
  assert.ok(/\.acm-tabs\s*\{[^}]*overflow-x:\s*auto/.test(app), '页签条需可横向滚动（窄窗口不重叠）');
  assert.ok(/\.acm-tabs\s+\.acm-lang-chip\s*\{[^}]*flex:\s*0 0 auto/.test(app), '语言 chip 不得被压缩');
  // 发送页表单需带保底宽度（避免被压成 0 宽）
  assert.ok(/\.acm-field\s*\{[^}]*flex:\s*1 1 130px/.test(app), '表单字段需 flex-basis 保底宽度（130px）');
});

test('指令发送页控件铺满：宽时单行均分 + JSON 域吃满剩余高度（2026-09-28 UI 重布局）', () => {
  const app = read(join(SRC, 'App.vue'));
  // 宽时靠 flex 均分铺满；窄时靠 wrap 折行（不再用 nowrap 硬撑 ⇒ 重叠）
  assert.ok(/\.acm-grid\s*\{[^}]*flex-wrap:\s*wrap/.test(app), '指令发送表单需可折行（nowrap 会重叠）');
  assert.ok(!/\.acm-grid\s*\{[^}]*flex-wrap:\s*nowrap/.test(app), '指令发送表单不得用 nowrap');
  assert.ok(/\.acm-payload\s*\{[^}]*flex:\s*1 1 auto/.test(app), 'JSON 数据域需吃满剩余高度');
  assert.ok(/\.acm-card-body\s*\{[^}]*display:\s*flex/.test(app), '卡片主体需 flex 纵向排列以撑满高度');
  const send = read(join(SRC, 'components', 'SendTab.vue'));
  // 来源 + 一~四级指令 + 常用示例合并为同一个 grid（原先拆成三个 grid，导致三行零散）
  const grids = send.match(/class="acm-grid"/g) || [];
  assert.equal(grids.length, 1, `指令发送页应只有一个 acm-grid（实际 ${grids.length} 个，会散成多行）`);
  assert.ok(send.includes('acm-send-body'), 'JSON 域需挂在可撑高的主体容器上');
  assert.ok(send.includes('acm-field--preset'), '「常用示例」字段需带 acm-field--preset（窄窗口可隐藏）');
});

test('长文字改为气球提示：hero subtitle 与 captureOffTip 不再常驻占版面（2026-09-28 UI 重布局）', () => {
  const app = read(join(SRC, 'App.vue'));
  // 用户点名的长文字：hero 副标题改为 TipBubble
  assert.ok(app.includes('<TipBubble :content="t.subtitle" />'), 'hero 副标题需改为气球提示');
  assert.ok(!app.includes('acm-hero-sub'), '常驻副标题样式应已移除');
  const live = read(join(SRC, 'components', 'LiveTab.vue'));
  // captureOffTip 由常驻 span 改为 TipBubble（只在停止捕获时出现，且不再占一整行）
  assert.ok(live.includes('<TipBubble v-if="store.paused && !store.starting" :content="t.captureOffTip" />'),
    'captureOffTip 需改为气球提示');
  assert.ok(!/class="acm-stat">\{\{\s*t\.captureOffTip\s*\}\}/.test(live), 'captureOffTip 不得再作为常驻文字渲染');
});

test('「添加」按钮更名「搜索」（用户反馈：行为本就是过滤式检索，2026-09-28）', () => {
  const i18n = read(join(SRC, 'i18n.ts'));
  assert.ok(/kwAdd:\s*'搜索'/.test(i18n), 'cn 包 kwAdd 需为「搜索」');
  assert.ok(/kwAdd:\s*'Search'/.test(i18n), 'en 包 kwAdd 需为 Search');
  assert.ok(!/kwAdd:\s*'添加'/.test(i18n), '不得再叫「添加」');
  assert.ok(!/kwAdd:\s*'Add'/.test(i18n), 'en 不得再叫 Add');
  const live = read(join(SRC, 'components', 'LiveTab.vue'));
  assert.ok(live.includes('{{ t.kwAdd }}'), 'LiveTab 需仍绑定 kwAdd 文案');
});
