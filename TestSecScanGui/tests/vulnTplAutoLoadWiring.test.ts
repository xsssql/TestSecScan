/**
 * 「首屏数据自动补拉」链路护栏（2026-10-14，见 CLAUDE.md 3.624）
 *
 * 由来（用户报障）：打包/新编译版里，「POC模版列表」与其下的「漏洞模版」首次打开**都是空的**，
 * 必须用户手点一次「搜索」才出数据。
 *
 * 根因：App 用 `v-show` **常驻挂载**这些页签，它们的 `onMounted` 在**父组件 App 的 onMounted
 * 之前**执行（子先挂载、父后挂载），而 IPC 接收器（`onReceiveGoData`）是在 App 的 onMounted
 * 里才注册的。控制器已在运行时（开发环境常态），首屏请求的回包会在注册完成前几毫秒到达渲染层
 * 并被直接丢弃；首屏请求又只有那一次 ⇒ 列表恒为空。手点「搜索」之所以有效，只是因为它
 * **重新发了一次请求**（此时接收器早就注册好了）。
 *
 * 这条链路的断点**全都不报错**（没异常、没日志、只是空列表），所以把要点钉成护栏：
 *   A. App.vue 必须在注册完 IPC 接收器**之后**广播 `tcp-listeners-ready`（早于注册=补拉也丢）；
 *   B. VulnList 必须在四个时机补拉：ready 广播 / TCP 连上 / 控制器回报数据库就绪 / 切子页签；
 *   C. 补拉只在**列表为空**时进行（否则会把用户翻页、筛选、正在编辑的模版状态冲掉）；
 *   D. 新建任务的模版下拉必须**挂载即请求**（原来只在"任务切换"时请求，新建任务 TaskIde 为空
 *      ⇒ 从不请求 ⇒ 下拉恒空，新用户连内置模版都选不到）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');

const APP = 'src/App.vue';
const VULN_LIST = 'src/components/VulnList.vue';
const TASK_SETTINGS2 = 'src/components/subcomponent/NewWebTask/TaskSettings2Tab.vue';
const POC_STORE = 'src/components/subcomponent/VulnList/PocStorePanel.vue';

const EVENT = 'tcp-listeners-ready';

test('App.vue 必须在注册完 IPC 接收器之后才广播 tcp-listeners-ready', () => {
  const src = read(APP);
  const recvIdx = src.indexOf('window.api?.onReceiveGoData(');
  const emitIdx = src.indexOf(`eventBus.emit('${EVENT}')`);

  assert.ok(recvIdx > -1, 'App.vue 必须注册 onReceiveGoData（全局 TCP 接收入口）');
  assert.ok(emitIdx > -1, `App.vue 必须在 initTcpListeners 末尾广播 ${EVENT}`);
  assert.ok(
    emitIdx > recvIdx,
    `${EVENT} 必须排在 onReceiveGoData 注册**之后**：早于它广播等于没有接收器，` +
      '补拉发出的回包会同样被丢弃（这正是要修的那个 bug）',
  );
  // 必须在 initTcpListeners 内部（而不是别处）：这是"接收通道已就绪"的语义
  const fnStart = src.indexOf('function initTcpListeners');
  const fnEnd = src.indexOf('\n}', fnStart);
  assert.ok(
    emitIdx > fnStart && emitIdx < fnEnd,
    `广播必须写在 initTcpListeners 内（所有监听注册之后）`,
  );
});

test('VulnList 必须订阅补拉入口并成对解绑', () => {
  const src = read(VULN_LIST);
  assert.ok(
    src.includes(`eventBus.on('${EVENT}', ensureFirstScreenData)`),
    `VulnList 必须订阅 ${EVENT}（事件名两端逐字一致，改名不会被编译器发现）`,
  );
  assert.ok(
    src.includes(`eventBus.off('${EVENT}', ensureFirstScreenData)`),
    'onUnmounted 必须 off 同一个函数引用（传不同引用等于没解绑，热重载会累积）',
  );
  assert.ok(
    src.includes('tcpBus.onStatusChange('),
    '必须订阅 TCP 连接状态：GUI 先起、控制器后起时，连接建立就是唯一的补拉时机',
  );
  assert.ok(
    /unsubTcpStatus\s*\(\)/.test(src),
    'TCP 状态订阅必须保存取消函数并在 onUnmounted 调用',
  );
});

test('VulnList 必须处理控制器「数据库就绪」回包', () => {
  const src = read(VULN_LIST);
  const start = src.indexOf("case 'sqlConnSuccess'");
  assert.ok(
    start > -1,
    "必须处理 sqlConnSuccess：启动时数据库没就绪的话，首屏请求只会被回一条错误提示，" +
      '之后再没有任何重发时机（控制器自动重连成功时会补发这条）',
  );
  const body = src.slice(start, start + 400);
  assert.ok(
    body.includes('ensureFirstScreenData()'),
    'sqlConnSuccess 分支必须触发补拉',
  );
});

test('VulnList 必须在切到「漏洞模版」子页签时补拉', () => {
  const src = read(VULN_LIST);
  const start = src.indexOf('watch(activeMainTab');
  assert.ok(start > -1, '必须 watch activeMainTab：用户点开页签本身即最自然的补拉信号');
  const body = src.slice(start, start + 500);
  assert.ok(body.includes("'template'"), '切到 template 子页签必须补拉漏洞模版列表');
  assert.ok(body.includes('refreshChildTemplateList()'), '补拉必须走子组件暴露的加载函数');
  assert.ok(body.includes("'list'"), '切回漏洞列表子页签同样要补（它也会被首屏丢包坑到）');
});

test('补拉必须只在列表为空时进行（不得打断用户当前视图）', () => {
  const src = read(VULN_LIST);
  const start = src.indexOf('function ensureFirstScreenData');
  assert.ok(start > -1, '应存在 ensureFirstScreenData');
  const body = src.slice(start, start + 500);
  assert.ok(
    /vulnerabilities\.value\.length\s*===\s*0/.test(body),
    '漏洞列表必须判空后再拉：否则会把用户翻到的页/筛选结果顶回第一页',
  );
  assert.ok(
    /templates\.value\.length\s*===\s*0/.test(body),
    '模版列表必须判空后再拉：否则会把「编辑中」的模版状态冲掉',
  );
  assert.ok(
    /!\s*searchText\.value/.test(body),
    '带搜索词时不得自动补拉（用户搜不到东西是正常结果，不是丢包）',
  );
});

test('新建任务面板必须挂载即请求模版列表', () => {
  const src = read(TASK_SETTINGS2);
  const fnStart = src.indexOf('onMounted(() => {');
  assert.ok(fnStart > -1, '应存在 onMounted');
  const fnBody = src.slice(fnStart, src.indexOf('onUnmounted(', fnStart));
  assert.ok(
    fnBody.includes('void requestVulnTemplateList()'),
    '挂载即请求：新建任务的 TaskIde 为空，原来只在「任务切换」时请求 ⇒ 下拉恒空，' +
      '新用户连内置「全量漏洞模版」都选不到',
  );
  assert.ok(
    fnBody.includes(`eventBus.on('${EVENT}'`),
    `必须订阅 ${EVENT}：挂载那一次请求同样可能早于 IPC 接收器注册而丢包`,
  );
  assert.ok(
    src.includes(`eventBus.off('${EVENT}', ensureTemplateListLoaded)`),
    'onUnmounted 必须 off 同一个函数引用',
  );
});

test('补拉不得引入内联文案（四端语言包口径）', () => {
  // 本链路只发请求、只调既有加载函数，不应产生任何新的界面文案；
  // 出现中文字符串字面量即视为破坏语言包口径（注释除外）。
  for (const rel of [VULN_LIST, TASK_SETTINGS2, POC_STORE]) {
    const src = read(rel);
    const start = src.indexOf('function ensureFirstScreenData') > -1
      ? src.indexOf('function ensureFirstScreenData')
      : src.indexOf('function ensureTemplateListLoaded');
    const body = src.slice(start, start + 600);
    const code = body.split('\n').filter((l) => !l.trim().startsWith('//')).join('\n');
    assert.ok(
      !/['"`][^'"`]*[\u4e00-\u9fa5][^'"`]*['"`]/.test(code),
      `${rel} 的补拉逻辑不得内联中文文案`,
    );
  }
});

test('同页的「POC商店」面板必须同样补拉（同一根因、同一页面）', () => {
  const src = read(POC_STORE);
  assert.ok(
    src.includes(`eventBus.on('${EVENT}', ensureStoreLoaded)`),
    `POC商店与「漏洞模版」在同一条子页签栏、同样 v-show 常驻，必须同样订阅 ${EVENT}`,
  );
  assert.ok(
    src.includes(`eventBus.off('${EVENT}', ensureStoreLoaded)`),
    'onUnmounted 必须 off 同一个函数引用',
  );
  const start = src.indexOf('function ensureStoreLoaded');
  assert.ok(start > -1, '应存在 ensureStoreLoaded');
  const body = src.slice(start, start + 300);
  assert.ok(
    /storeItems\.value\.length\s*===\s*0/.test(body),
    '必须判空后再补拉：否则会把用户翻到的页/筛选结果顶回第一页',
  );
});
