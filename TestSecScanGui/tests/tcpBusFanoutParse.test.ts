/**
 * tests/tcpBusFanoutParse.test.ts —— 扇出订阅者必须走安全解析护栏（2026-09-23 新增，见 CLAUDE.md 3.284）
 *
 * ============================================================================
 * 由来（2026-09-23 真机定位）
 * ============================================================================
 * 用户报告两条"看起来无关"的控制台报错：
 *
 *   ① UserCenter.vue:  [用户中心] 解析 TCP 数据异常: SyntaxError:
 *      Unexpected non-whitespace character after JSON at position 368
 *   ② ReplayModule.vue: [ReplayHttp] 收到无效或无法解析的数据: { "CommandA":
 *      "GetAiTaskListResult", ... }        ← 打印的是**别人**的回包
 *
 * 共同根因：**tcpBus 是扇出广播**（见 tcpBus.broadcast 的设计注释：为了兼容
 * "订阅者内部用 c2 二次过滤"的历史写法，每一帧都会送给**所有**订阅者）。
 * 因此 UserCenter / ReplayModule 收到的是**全系统每一帧**，而不是各自模块的回包。
 *
 * 两者都在回调里做**裸 JSON.parse**：
 *   · UserCenter：`JSON.parse(strData)` 失败 → console.error（红色报错，像故障）
 *   · ReplayModule：safeParseMessage 返回 null → console.warn + **把整个 payload 打印出来**
 * 于是任何一帧非本模块的数据（大负载拆帧异常、body 里含两段 JSON 等）都会刷出
 * 与这两个模块毫无关系的报错 —— 用户看到的"报错"其实是**噪声**。
 *
 * 修法：统一走 `tcpBus.parseData()`（全局共用的安全解析：解码 → JSON.parse → 失败返回 null），
 * 且失败时**静默跳过**（非本模块数据是常态，不是异常）。本用例把这条钉住。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, resolve } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const src = (rel: string): string => readFileSync(resolve(here, '..', rel), 'utf-8');

/** 剥掉注释与字符串字面量，只留可执行代码（护栏自身不能误伤解释性注释） */
function stripNoise(code: string): string {
  return code
    .replace(/\/\/[^\n]*/g, '')
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/`[^`]*`/g, '``')
    .replace(/'[^'\n]*'/g, "''")
    .replace(/"[^"\n]*"/g, '""');
}

/**
 * 取出 `tcpBus.on('<channel>', ...)` 那个回调的函数体。
 *
 * 两种形态都要支持：
 *   ① 内联箭头 ——  `tcpBus.on('ReplayHttp', (a, b, ...) => { ... })`
 *   ② 具名函数 ——  `tcpBus.on('user_center', onTcpData, false)`
 * 形态 ② 要顺着函数名回到它的 `function <name>(...) { ... }` 声明处取体，
 * 否则会误抓到订阅点后面**别的**花括号块（这是本护栏第一版的假红来源）。
 */
function fanoutCallbackBody(componentSrc: string, channel: string): string {
  const anchor = componentSrc.indexOf(`tcpBus.on('${channel}'`);
  assert.ok(anchor >= 0, `未找到 tcpBus.on('${channel}') 订阅点`);

  // 用**括号配平**扫出 tcpBus.on(...) 的实参串。
  // 不能按 ',' 切分也不找第一个 ')'：内联箭头的形参表自带括号与逗号
  // （`(commStr1: any, ...) => {...}`），简单切分会把它误当成第 2 个实参。
  const argsStart = componentSrc.indexOf('(', anchor);
  let depth = 0;
  let argsEnd = -1;
  for (let i = argsStart; i < componentSrc.length; i++) {
    const ch = componentSrc[i];
    if (ch === '(') depth++;
    else if (ch === ')') {
      depth--;
      if (depth === 0) { argsEnd = i; break; }
    }
  }
  assert.ok(argsEnd > argsStart, `未找到 tcpBus.on('${channel}') 的实参串`);
  const argsRaw = componentSrc.slice(argsStart + 1, argsEnd);

  const braceBlock = (from: number): string => {
    const open = componentSrc.indexOf('{', from);
    assert.ok(open >= 0, `未找到 '${channel}' 回调体`);
    let d = 0;
    for (let i = open; i < componentSrc.length; i++) {
      const ch = componentSrc[i];
      if (ch === '{') d++;
      else if (ch === '}') {
        d--;
        if (d === 0) return componentSrc.slice(open, i + 1);
      }
    }
    return assert.fail(`'${channel}' 回调体没有闭合`);
  };

  // 形态 ②：第二个实参是**裸标识符**（无 '=>'）=> 回到它的函数声明取体
  const arrowPos = argsRaw.indexOf('=>');
  const firstComma = argsRaw.indexOf(',');
  if (firstComma >= 0 && (arrowPos < 0 || firstComma < arrowPos)) {
    const secondArg = argsRaw.slice(firstComma + 1).split(',')[0].trim();
    if (secondArg && /^[A-Za-z_$][\w$]*$/.test(secondArg)) {
      const decl = componentSrc.indexOf(`function ${secondArg}(`);
      assert.ok(decl >= 0, `找到订阅点但找不到 function ${secondArg}( 声明`);
      return braceBlock(decl);
    }
  }

  // 形态 ①：内联箭头 —— 从 anchor 之后找第一个 '=>'
  return braceBlock(componentSrc.indexOf('=>', anchor));
}

// ============================================================================
// ① UserCenter.vue：扇出回调不得裸 JSON.parse
// ============================================================================
test('崩溃护栏：UserCenter 扇出回调必须走 tcpBus.parseData，不得裸 JSON.parse', () => {
  const body = stripNoise(fanoutCallbackBody(src('src/components/UserCenter.vue'), 'user_center'));
  assert.ok(
    body.includes('tcpBus.parseData('),
    'UserCenter 的 user_center 回调没有走 tcpBus.parseData —— ' +
      '扇出频道里的非本模块帧会抛 "Unexpected non-whitespace character after JSON"',
  );
  assert.ok(
    !/JSON\.parse\s*\(/.test(body),
    'UserCenter 的 user_center 回调仍在裸 JSON.parse —— 解析失败会在控制台刷红色报错',
  );
});

// ============================================================================
// ② ReplayModule.vue：扇出回调不得裸解析 + 不得把整个 payload 打印出来
// ============================================================================
test('噪声护栏：ReplayModule 扇出回调必须走 tcpBus.parseData，不得裸解析', () => {
  const body = stripNoise(fanoutCallbackBody(src('src/components/ReplayModule.vue'), 'ReplayHttp'));
  assert.ok(
    body.includes('tcpBus.parseData('),
    'ReplayModule 的 ReplayHttp 回调没有走 tcpBus.parseData',
  );
  assert.ok(
    !/JSON\.parse\s*\(/.test(body) && !/safeParseMessage\s*\(/.test(body),
    'ReplayModule 的 ReplayHttp 回调仍在裸解析 —— 非本模块帧会触发 "收到无效或无法解析的数据"',
  );
});

test('噪声护栏：扇出回调解析失败时不得把整个 payload 打印到控制台', () => {
  const body = stripNoise(fanoutCallbackBody(src('src/components/ReplayModule.vue'), 'ReplayHttp'));
  // 旧写法 console.warn("[ReplayHttp] 收到无效或无法解析的数据:", strData) —— 会把
  // 别人的回包（几百字符）整条打到控制台，看起来像本模块出错
  assert.ok(
    !/收到无效或无法解析的数据/.test(body),
    'ReplayModule 仍在打印"收到无效或无法解析的数据" + 整个 payload —— 这是扇出噪声的放大器',
  );
});

// ============================================================================
// ③ parseData 本身的行为契约（安全解析 + 失败返回 null，不抛）
// ============================================================================
test('tcpBus.parseData 对非法 JSON 返回 null 且不抛异常', async () => {
  const { default: tcpBus } = await import('../src/components/js/utils/tcpBus.ts');

  // 两段 JSON 拼接 —— 正是用户报错的那种形态
  const twoDocs = new TextEncoder().encode('{"CommandA":"A","Data":{}}{"CommandA":"B","Data":{}}');
  assert.equal(tcpBus.parseData(twoDocs), null, '两段 JSON 拼接应返回 null（且不抛）');

  // JSON + 尾部残留
  const stray = new TextEncoder().encode('{"CommandA":"A","Data":{"Tasks":[]}}xx');
  assert.equal(tcpBus.parseData(stray), null, 'JSON + 残留应返回 null（且不抛）');

  // 合法 JSON：正常解析
  const good = new TextEncoder().encode('{"CommandA":"VulnLoginResult","Data":{"success":true}}');
  const parsed = tcpBus.parseData(good);
  assert.equal(parsed?.CommandA, 'VulnLoginResult');
  assert.equal(parsed?.Data?.success, true);

  // 已是对象：原样返回（historyCache 里缓存的对象形态）
  const obj = { CommandA: 'X', Data: {} };
  assert.equal(tcpBus.parseData(obj), obj);

  // null / undefined：返回 null，不抛
  assert.equal(tcpBus.parseData(null), null);
  assert.equal(tcpBus.parseData(undefined), null);
});

test('扇出订阅者名单：全部走 tcpBus.parseData 的原样返回契约', async () => {
  const { default: tcpBus } = await import('../src/components/js/utils/tcpBus.ts');
  // 扇出频道里 data 可能是 Uint8Array（TCP body）或已解析对象（historyCache 回放），
  // 两种形态 parseData 都必须能处理 —— 否则回放路径会静默丢数据。
  const asBytes = new TextEncoder().encode('{"CommandA":"R","Data":{"a":1}}');
  assert.equal(tcpBus.parseData(asBytes)?.Data?.a, 1);
  assert.equal(tcpBus.parseData({ CommandA: 'R', Data: { a: 1 } })?.Data?.a, 1);
});

// ============================================================================
// ④ 原始数据打印禁令（2026-09-23 用户明确："控制器通过 TCP 发过来的原始数据要去掉"）
// ============================================================================
//
// 背景：GUI 日志（guiLog.ts 主进程包装）只该捕获**错误与警告**。但在相当长一段时间里，
// 各组件在**正常路径**上也把控制器发来的整个 `msg` / `jsonData` / 原始帧字符串打成
// console.log —— 这些既不是错误也不是警告，却进了日志文件：
//   · 日志文件被巨量 JSON 撑大（GUI 当天 24.8MB 就是这么来的，还撞上 8MB 上限被静默跳过）
//   · 真正的报错被淹没在"正常数据"里，排查时得先翻过几十屏 payload
//
// **保留口径**（不要一并误删，这些是设计如此）：
//   · console.error —— 含负载（错误现场就是诊断依据）
//   · 错误路径的 console.warn —— 数据格式异常时的诊断依据
//   · 纯标量打印（数量 / TaskIde / 指令名之外的短标识）
//   · 专用调试页（如 AiAgent 会话页）里用户主动开的报文查看
// **删除口径**：正常路径上打印**原始 payload / 原始帧 / 整个对象**。
//
// 本节的断言对象就是本轮删掉的那些"正常路径原始数据打印"的**特征字符串**；
// 它们一旦回到代码里就说明有人又把原始数据接进了日志（回归）。

const guiSrc = (rel: string): string => src(rel);

/** 在"可执行代码"里（剥掉注释）断言某个打印特征串**不存在**。
 *
 *  注意：这里**不能**用 stripNoise —— 它会把 ''.replace(/'[^'\n]*'/g, "''") 把单引号
 *  字符串一并清掉，而本节要命的特征串恰恰长在字符串字面量里
 *  （`console.log('...收到数据:', x)`、`case 'EditVulnToTemplateInit':`）。
 *  剥注释 + 剥注释块已经足够：被禁止的旧写法已删除，只在注释里以解释文字出现，
 *  而注释里写的是"不打印…"这类说明，不会命中这些特征串。 */
function stripCommentsOnly(code: string): string {
  return code
    .replace(/\/\/[^\n]*/g, '')
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/<!--[\s\S]*?-->/g, '');
}

function assertNoPrint(fullSrc: string, needle: string, why: string): void {
  assert.ok(
    !stripCommentsOnly(fullSrc).includes(needle),
    `发现被禁止的原始数据打印特征串 "${needle}" —— ${why}（2026-09-23 用户明确要求去掉）`,
  );
}

test('禁令：ReplayModule 不得打印"收到数据"类原始 payload', () => {
  const full = guiSrc('src/components/ReplayModule.vue');
  // 旧写法：console.log("WebsocketReceivePacket 重放模块收到数据:", incoming)
  //         console.log("SSEReceivePacket 重放模块收到数据:", incoming)
  // 这两条在**正常路径**上，会把每一帧控制器数据都写进日志/刷控制台。
  assertNoPrint(full, '重放模块收到数据',
    '扇出/回放回调在正常路径打印整个 payload —— 巨量 JSON 灌进日志文件，且非错误非警告');
});

test('禁令：NewWebTask 不得打印原始帧、指令名、流量对象与节点表', () => {
  const full = guiSrc('src/components/NewWebTask.vue');
  // 注意：needle 必须**精确到打印语句**，不能用 "被动代理流量" 这类同时出现在
  // 函数名/注释/错误文案里的宽泛词 —— 那会误伤保留口径（`console.error('...解析被动代理流量数据错误:', e)` 是设计保留的）。
  const banned: [string, string][] = [
    ['HttpAddUrl准备添加URL', '批量导入 URL 时打印整个 jsonData 与任务列表数据'],
    ['HttpForwardTraffic 被动代理流量===jsonData 内容', '回调用 console.log 打整个 jsonData'],
    ['WebsocketForwardTraffic 被动代理流量===jsonData 内容', '同上：原始 websocket 流量对象整条进日志'],
    ['SSEForwardTraffic 被动代理流量===jsonData 内容', '同上：原始 SSE 流量对象整条进日志'],
    ['HttpTaskListTableData 内容', '把整个 HTTP 任务列表数组打成日志（对象可能很大）'],
    ['WebsocketTaskListTableData 内容', '把整个 websocket 任务列表数组打成日志'],
    ['SSETaskListTableData 内容', '把整个 SSE 任务列表数组打成日志'],
    ['[新建web任务]data>>', 'TcpOnReceiveGoData 回调打印原始 TCP 帧内容'],
    ['[新建web任务]msg.CommandA>>', '打印 TCP 帧里的指令名（高频、无诊断价值）'],
    ["console.log('guiNodes>'", '打印整个 GUI 节点数组'],
    ['进入webScanTaskDefConf函数', '进入处理函数就打一次 msg.CommandA（高频噪声）'],
    ['[新建web任务]来自其他Gui转发的数据', '转发分支打印 msg.Data 原始 payload'],
    ['初始化未完成，丢弃消息', '正常竞态路径打 msg.CommandA —— 丢弃不是异常'],
    ['忽略非本任务消息', '同上：非本任务消息是扇出常态，不该刷日志'],
  ];
  for (const [needle, why] of banned) assertNoPrint(full, needle, why);
});

test('禁令：Hook / 重放 / 任务设置不得打印后端返回的原始对象', () => {
  const banned: [string, string, string][] = [
    ['src/components/subcomponent/Hook/HookConfig.vue',
      '收到后端返回的 Hook 规则数据', '打印整个 Hook 规则 msg.Data'],
    ['src/components/subcomponent/Replay/ReplayHTTP.vue',
      '[远程节点调试] msg.Data>>:', '远程节点调试分支打印整个 msg.Data'],
    ['src/components/subcomponent/Replay/ReplayHTTP.vue',
      "console.log('[<RequestHeaders>]>>:',", '打印整个请求头对象'],
    ['src/components/subcomponent/NewWebTask/TaskSettings2Tab.vue',
      '收到后端计算漏洞结果数量：', '正常回包时把 msg.Data 整条打印出来'],
  ];
  for (const [rel, needle, why] of banned) {
    assertNoPrint(guiSrc(rel), needle, why);
  }
});

test('禁令：漏洞模版回包不得把整个 msg.Data 交给 console', () => {
  // VulnList 的 AddVulnToTemplateInit / EditVulnToTemplateInit 两个分支原本各有一次
  // console.log('...', msg.Data)。`case` 标签本身是**合法路由**不能删，所以这里断言的是
  // "这两个分支的打印调用已消失"——以 console.log 出现在该分支体内为判据。
  const code = stripCommentsOnly(guiSrc('src/components/VulnList.vue'));
  for (const label of ['AddVulnToTemplateInit', 'EditVulnToTemplateInit']) {
    const at = code.indexOf(`case '${label}'`);
    assert.ok(at >= 0, `未定位 case '${label}'（若改名请同步本护栏）`);
    // 取该分支到下一个 case 之间的片段
    const next = code.indexOf('case ', at + 10);
    const seg = code.slice(at, next > at ? next : at + 600);
    assert.ok(!/console\.(log|warn|error)\(/.test(seg),
      `case '${label}' 分支内不得有任何 console 打印 —— 正常回包不该把 msg.Data 写进日志`);
  }
});

test('禁令：StatusBar / HookTrafficList 的 warn 不得带上原始消息对象', () => {
  // 这两处的 warn **保留**（错误/异常路径需要诊断），但负载必须是**短标量**：
  // StatusBar 取 msg.Data.Title（标题字符串），不得打印整个 msg.Data 对象；
  // HookTrafficList 只留一句短文本，不得把 msg 整个带进去。
  // 用 stripCommentsOnly：特征串本身在字符串/属性访问里，stripNoise 会剥掉。
  const statusBar = stripCommentsOnly(guiSrc('src/components/StatusBar.vue'));
  assert.ok(statusBar.includes('msg.Data?.Title'),
    'StatusBar 的消息打印应只带 Title 短标量（保留告警、去掉整个对象）');
  assert.ok(!/console\.warn\([^)]*"消息提示:",\s*msg\.Data\)/.test(statusBar),
    'StatusBar 不得再打印整个 msg.Data 对象');

  const hookList = stripCommentsOnly(guiSrc('src/components/subcomponent/Hook/HookTrafficList.vue'));
  assert.ok(hookList.includes('全局Hook列表 Data 字段缺失'),
    'HookTrafficList 的短文本告警应保留（错误路径需要诊断）');
  assert.ok(!/Data 字段缺失',\s*msg\)/.test(hookList),
    'HookTrafficList 不得把 msg 整个带进这条 warn（原始对象不进日志）');
});

test('口径：正常路径的原始数据打印禁令不得误伤保留项', () => {
  // 反向护栏：确认"保留口径"还在 —— 如果有人为了过本用例把 console.error 也删了，
  // 那才是真的事故（错误现场没了）。
  const newWebTask = stripCommentsOnly(guiSrc('src/components/NewWebTask.vue'));
  assert.ok(/console\.error\(/.test(newWebTask),
    'NewWebTask 的解析错误 console.error 必须保留（含负载，是错误现场的唯一依据）');
  const vulnList = stripCommentsOnly(guiSrc('src/components/VulnList.vue'));
  assert.ok(vulnList.includes('漏洞列表数据格式错误'),
    'VulnList 的"数据格式错误"告警必须保留（错误路径诊断依据）');
});
