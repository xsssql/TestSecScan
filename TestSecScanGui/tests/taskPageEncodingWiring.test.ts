/**
 * 任务级「页面编码」跨端接线护栏（2026-10-11）
 *
 * 背景：GUI「新建 Web 任务 > 高级设置 > 页面编码」在此前是**彻底的空壳** ——
 * 字段存在、能落库、能随任务下发，但从控制器到扫描节点、AiAgent 的**任何扫描逻辑都没读过它**：
 *   · 节点 POC 请求体一律 `[]byte(renderedBody)` 以 UTF-8 直发；
 *   · 响应匹配一律 `strings.Contains(string(resp.Body), pattern)` 做字节级比较；
 *   · AiAgent 的结构体里**根本没有**这个字段。
 * 结果：GBK 老站上"POC 里的中文 payload 发出去是乱码、响应里的中文匹配不上"，
 * 而且**不报任何错**（只表现为"POC 失效 / 漏报"）。
 *
 * 为什么这条护栏必须放在 GUI 的 tests/ 里（而不是各端自己的 Go 单测）：
 *   ① 这是一组**跨四个工程**的接线（GUI 表单 → 控制器落库/下发 → 节点执行 → AiAgent 执行），
 *      任何一端漏改，**编译全绿、日志也不报错**，只是功能静默失效；
 *   ② GUI 的 tests/ 能 `readFileSync` 到三个兄弟工程的 .go 源码，是唯一能一次核对全链路的位置；
 *   ③ 这正是本项目「跨端协议镜像必须有机器核对护栏」这条硬规矩的适用范围
 *      （见 tests/taskLogCollectFields.test.ts / updateVersionGovernance.test.ts 同源做法）。
 *
 * 覆盖三类断言：
 *   A. 字段在四端都存在且跨端 tag 逐字镜像（漏一端只表现为"某端功能弱化"）；
 *   B. 消费点真的在消费它（出站编码 / 入站解码 / 门禁解码 / 任务级过滤）；
 *   C. ★ 入站解码**不得**用 `Passthrough()` 单独短路（否则 Auto 的探测永远不会发生）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

/**
 * 剥掉 Go 源码里的注释（**等长空白替换**，行号与偏移不变）。
 *
 * 护栏做**反向断言**（"不得出现 X"）时必须先剥注释，否则那条"解释为什么不能这么写"的
 * 注释会被自己判成违规 —— 等于逼人删掉唯一解释原因的文字。
 * （本项目已两次踩到：i18nGuards 的 `key: t(...)` 说明注释、本文件的 `if tc.PageEncoding != ""`。）
 */
const stripGoComments = (src: string): string =>
  src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length));

// ── 四端源码快照（模块顶层读取；`const` 声明必须早于所有用例，否则暂时性死区） ──
const tcpSecCharset = read('../../TestSecTcpSec/taskcharset/taskcharset.go');
const nodeTaskCharset = read('../../TestSecScanClient/scanVuln/TaskCharset.go');
const nodeScanner = read('../../TestSecScanClient/scanVuln/scanner.go');
const nodeMatcher = read('../../TestSecScanClient/scanVuln/matcher.go');
const nodeGate = read('../../TestSecScanClient/scanVuln/ScanFilterGate.go');
const nodeHook = read('../../TestSecScanClient/confType/TaskCharset.go');
const nodeWebTask = read('../../TestSecScanClient/scanFun/webTaskHttp.go');
const nodeScanPack = JSON.parse(read('../../TestSecScanClient/ScanConfig/cn-scan.json'));
const nodeScanPackEn = JSON.parse(read('../../TestSecScanClient/ScanConfig/en-scan.json'));

const aiTaskCharset = read('../../TestSecScanAiAgent/aiAgent/AiTaskCharset.go');
const aiSession = read('../../TestSecScanAiAgent/aiAgent/Session.go');
const aiToolHttp = read('../../TestSecScanAiAgent/aiAgent/tool_http.go');
const aiToolBatch = read('../../TestSecScanAiAgent/aiAgent/tool_batch.go');
const aiToolCrawl = read('../../TestSecScanAiAgent/aiAgent/tool_crawl.go');
const aiCaVerifyPoc = read('../../TestSecScanAiAgent/aiAgent/caVerifyPoc.go');
const aiCaVerify = read('../../TestSecScanAiAgent/aiAgent/caVerify.go');
const aiTypeGo = read('../../TestSecScanAiAgent/confType/AiType.go');

const ctlAiAgentGo = read('../../TestSecController/config/AiAgent.go');
const ctlDispatchAi = read('../../TestSecController/dispatch/AiAgent.go');
const ctlCaResultView = read('../../TestSecController/dispatch/CaResultView.go');

/** 从 Go 源码里取某个结构体的字段声明块（配平花括号；锚点用结构体名） */
function goStructBody(src: string, name: string): string {
  const at = src.indexOf(`type ${name} struct {`);
  assert.ok(at >= 0, `未找到 type ${name} struct`);
  let depth = 0, i = src.indexOf('{', at);
  for (let j = i; j < src.length; j++) {
    if (src[j] === '{') depth++;
    else if (src[j] === '}') { depth--; if (depth === 0) return src.slice(i + 1, j); }
  }
  throw new Error(`type ${name} 结构体未闭合`);
}

/** 从 Go 源码里取某函数体（配平花括号；锚点用完整签名片段） */
function goFuncBody(src: string, sig: string): string {
  const at = src.indexOf(sig);
  assert.ok(at >= 0, `未找到函数签名片段：${sig}`);
  let depth = 0, i = src.indexOf('{', at);
  for (let j = i; j < src.length; j++) {
    if (src[j] === '{') depth++;
    else if (src[j] === '}') { depth--; if (depth === 0) return src.slice(i + 1, j); }
  }
  throw new Error(`函数未闭合：${sig}`);
}

// ═══════════════ A. 字段在四端存在，且跨端 tag 逐字镜像 ═══════════════

test('A1 共享层暴露 Encode/Decode/DecodeDetect/RegisterSpec/RegisterSpecIfAbsent/NeedsDetect', () => {
  for (const sig of [
    'func (s *Set) Encode(str string) []byte',
    'func (s *Set) Decode(b []byte) string',
    'func (s *Set) DecodeDetect(contentType string, b []byte) string',
    'func (s *Set) Passthrough() bool',
    'func (s *Set) NeedsDetect() bool',
    'func RegisterSpec(taskIde, spec string) *Set',
    'func RegisterSpecIfAbsent(taskIde, spec string) *Set',
    'func Unregister(taskIde string)',
    'func Get(taskIde string) *Set',
    'func Sniff(contentType string, body []byte) (name string, ok bool)',
  ]) {
    assert.ok(tcpSecCharset.includes(sig), `taskcharset 缺少导出：${sig}`);
  }
});

test('A2 扫描节点任务结构体与 AiAgent 任务结构体的 PageEncoding tag 镜像一致', () => {
  const nodeTask = goStructBody(read('../../TestSecScanClient/confType/TaskScan.go'), 'NewWebScanTaskConfig');
  assert.match(nodeTask, /PageEncoding\s+string\s+`json:"PageEncoding"/, '节点侧任务结构体必须有 PageEncoding');

  const aiTask = goStructBody(aiTypeGo, 'AiPentestTask');
  assert.match(aiTask, /PageEncoding\s+string\s+`json:"PageEncoding,omitempty"\s+yaml:"PageEncoding,omitempty"`/,
    'AiAgent 任务结构体必须有 PageEncoding，且 tag 与控制器镜像');
  const ctlTask = goStructBody(ctlAiAgentGo, 'AiPentestTask');
  assert.match(ctlTask, /PageEncoding\s+string\s+`json:"PageEncoding,omitempty"\s+yaml:"PageEncoding,omitempty"`/,
    '控制器侧 AiPentestTask 必须有 PageEncoding，且 tag 与 AiAgent 逐字一致');
});

test('A3 「AI 构建 POC」独立派发链路的 CaVerifyTask 两端都有 PageEncoding（tag 镜像）', () => {
  const ctlVt = goStructBody(ctlAiAgentGo, 'CaVerifyTask');
  const aiVt = goStructBody(aiTypeGo, 'CaVerifyTask');
  for (const [label, body] of [['控制器', ctlVt], ['AiAgent', aiVt]] as Array<[string, string]>) {
    assert.match(body, /PageEncoding\s+string\s+`json:"PageEncoding,omitempty"`/,
      `${label}的 CaVerifyTask 必须有 PageEncoding（本链路独立派发，没有会话注册表可用）`);
  }
});

// ═══════════════ B. 消费点真的在消费它 ═══════════════

test('B1 节点：注册 → 注销 → 打日志（生命周期必须成对，否则下个任务继承上次编码）', () => {
  assert.match(nodeWebTask, /taskcharset\.RegisterSpec\(\s*newTaskWebConf\.TaskIde,\s*newTaskWebConf\.PageEncoding\s*\)/,
    '节点任务入口必须按任务的 PageEncoding 登记');
  assert.match(nodeWebTask, /taskcharset\.Unregister\(newTaskWebConf\.TaskIde\)/,
    '节点任务结束必须注销：残留条目会让同名 taskIde 的下一次任务继承上次探测到的编码');
  assert.match(nodeWebTask, /LangKey:\s*"scan\.TaskCharset-01"/, '登记后要打一条入口日志（至少能看出本次生效编码）');
  // 注销必须在 defer 里（正常完成 / panic / 被停止 都要覆盖）
  const deferRegion = nodeWebTask.slice(nodeWebTask.indexOf('defer func() {'), nodeWebTask.indexOf('taskcharset.Unregister'));
  assert.ok(deferRegion.length > 0, 'Unregister 必须在 defer 覆盖的退出路径里');
});

test('B2 节点：出站按站点编码（URL / 协议头 / 请求体三处都要转）', () => {
  const body = goFuncBody(nodeScanner, 'func (s *Scanner) executeRequest(');
  assert.match(body, /encodeURLForCharset\(renderedURL,\s*cs\)/, 'URL 必须按站点编码做百分号编码');
  assert.match(body, /cs\.Encode\(renderedBody\)/, '请求体必须按站点编码转换');
  assert.match(body, /cs\.Encode\(headersMapToText\(mergedHeaders\)\)/, '协议头必须按站点编码转换');
  assert.match(body, /T\.ToHttpRequest\(encURL,\s*cfg\.Method,\s*encBody,/,
    'ToHttpRequest 必须拿到编码后的 URL/Body —— 传原始的 renderedBody 等于没接');
  // 反向断言：不得再出现"直接把渲染结果塞进请求"
  assert.ok(!/T\.ToHttpRequest\([^)]*\[\]byte\(renderedBody\)/.test(stripGoComments(body)),
    'executeRequest 里不得再把 UTF-8 的 renderedBody 直接发出去');
});

test('B3 节点：入站解码（匹配侧）与 hex 走原始字节', () => {
  const extractTarget = goFuncBody(nodeMatcher, 'func (s *Scanner) extractTarget(');
  assert.ok(extractTarget.includes('s.respBodyText(resp)'), '所有 body 相关匹配部位必须走 respBodyText');
  assert.match(nodeMatcher, /func \(s \*Scanner\) extractTargetBytes\(/, 'hex 匹配需要原始字节视图');
  // 断言只要求"hex 判据吃的是 extractTargetBytes（原始字节）"，不锁死 return 形状：
  // 2026-10-16 匹配器为了给 hex 出"实际命中原文"把调用改成了两返回值赋值（`res, err := s.matchHex(...)`），
  // 锁 `return ` 前缀会让"判据来源"这个真正要守的点被无关的形状变化搞红。
  assert.match(nodeMatcher, /s\.matchHex\(s\.extractTargetBytes\(rule\.Target, resp\),/,
    'hex 匹配必须走原始字节（"编回来"对非法字节序列必然有损）');
  assert.match(nodeMatcher, /strings\.TrimSpace\(s\.charset\(\)\.Decode\(m\[1\]\)\)/,
    '从原始头里抓出来的 target 也要解码');
  // 上下文里一律存 UTF-8 视图，否则"取出→拼进下个请求→再编码"是二次编码
  const store = goFuncBody(nodeScanner, 'func (s *Scanner) storeResponseInContext(');
  assert.ok(store.includes('s.respBodyText(resp)'), '响应上下文必须存解码后的 UTF-8 文本');
});

test('B4 节点：全局扫描过滤规则的两条链路都按站点编码比对', () => {
  // ① 逐请求门禁：req 里的字节已经按站点编码编过，必须先解码回来再比规则
  assert.match(nodeGate, /cs\s*:=\s*charsetOf\(taskIde\)/, '门禁要取任务的字符集');
  assert.match(nodeGate, /cs\.Decode\(req\.PostData\)/, '门禁必须解码请求体后再比规则，否则写操作请求会被放出去');
  assert.match(nodeGate, /cs\.Decode\(\[\]byte\(req\.URL\)\)/, '门禁必须解码 URL');
  // ② 任务级过滤：必须在**开扫前**驱动 Auto 探测（被动流量里有大量真实响应头）
  const filter = goFuncBody(nodeWebTask, 'func filterTaskFlowsByScanFilter(');
  assert.match(filter, /cs\.DecodeDetect\(charsetHintOfHeaderBlock\(headerBlock\), body\)/,
    '任务级过滤必须用 DecodeDetect（用 Decode 时 Auto 永不探测，含中文规则永远匹配不上）');
  assert.ok(!/cs\.Decode\(/.test(stripGoComments(filter)), '任务级过滤不得退回不探测的 Decode');
  // ③ charset 提示必须拼成 Content-Type 形态（裸 charset 名会被 mime.ParseMediaType 丢掉）
  const hint = goFuncBody(nodeWebTask, 'func charsetHintOfHeaderBlock(');
  assert.match(hint, /"text\/html; charset=" \+ name/, 'charset 必须拼成 Content-Type 形态，裸名字会被解析器丢弃');
});

test('B5 节点：语言包两处都有 TaskCharset-01/02 且占位符序列一致', () => {
  for (const [label, pack] of [['cn', nodeScanPack], ['en', nodeScanPackEn]] as Array<[string, any]>) {
    for (const key of ['TaskCharset-01', 'TaskCharset-02']) {
      const v = pack?.scan?.[key];
      assert.ok(typeof v === 'string' && v.length > 0, `${label} 包缺 scan.${key}`);
    }
  }
  const holders = (s: string) => (s.match(/%[sdv]/g) || []).join(',');
  assert.equal(holders(nodeScanPack.scan['TaskCharset-01']), holders(nodeScanPackEn.scan['TaskCharset-01']),
    'TaskCharset-01 的中英占位符序列必须一致（顺序不同会串位）');
  assert.equal(holders(nodeScanPack.scan['TaskCharset-02']), holders(nodeScanPackEn.scan['TaskCharset-02']),
    'TaskCharset-02 的中英占位符序列必须一致');
  // 不可识别编码的降级必须留下痕迹（静默降级是红线）
  assert.match(nodeHook, /taskcharset\.OnUnsupported\s*=/, '宿主必须接 OnUnsupported 回调，否则"选了编码却没生效"无人知晓');
  assert.match(nodeHook, /LangKey:\s*"scan\.TaskCharset-02"/, 'OnUnsupported 回调必须打日志');
});

test('B6 控制器：把任务的 PageEncoding 原样透传给 AiAgent（含空值，不做加工）', () => {
  assert.match(ctlDispatchAi, /task\.PageEncoding\s*=\s*tc\.PageEncoding/,
    'AI 任务组装必须透传 PageEncoding（漏了不报错，只是该功能对 AI 侧静默失效）');
  // 不得出现"非空才赋值"的加工 —— 那会让两端口径分叉。
  // ★ 注意锚点不能用 `if\s+tc\.PageEncoding`：真实写法常是 `if tc != nil && tc.PageEncoding != "" {}`，
  //   前缀是 `tc != nil`，只锚 `if` 会漏判（本轮反向注入验证就是这么发现的）。
  // ★ 必须先剥注释：上面那段说明里就写着被禁止的写法，不剥注释会自我误伤（假红）。
  assert.ok(!/tc\.PageEncoding\s*!=/.test(stripGoComments(ctlDispatchAi)),
    '透传必须无条件（空值等价 Auto），不要写 `if tc.PageEncoding != ""` 这类加工');
  assert.match(ctlCaResultView, /vt\.PageEncoding\s*=\s*tc\.PageEncoding/,
    '「AI 构建 POC」独立派发链路必须带上 PageEncoding');
});

test('B7 AiAgent：会话注册 + 出站编码 + 入站解码 + POC 链路 + 独立派发登记', () => {
  assert.match(aiTaskCharset, /func \(s \*Session\) registerTaskCharset\(\)/, '会话侧要有登记入口');
  assert.match(aiTaskCharset, /func \(s \*Session\) encodeRequestBody\(/, '会话侧要有出站编码入口');
  assert.match(aiTaskCharset, /taskcharset\.RegisterSpec\(s\.Task\.TaskIde,\s*s\.Task\.PageEncoding\)/,
    '登记必须取自任务的 PageEncoding');
  // 会话建立即登记 —— 必须早于任何一次工具调用
  assert.match(aiSession, /sess\.registerTaskCharset\(\)/, 'Session 构造必须登记本任务的编码');

  // 出站：两个真正发包的工具都要编码
  assert.match(aiToolHttp, /s\.encodeRequestBody\(body\)/, 'http_request 出站必须按站点编码');
  assert.match(aiToolBatch, /s\.encodeRequestBody\(req\.Body\)/, 'batch_request 出站必须按站点编码');

  // 入站：观察文本必须是 UTF-8（否则模型读不懂页面、也匹配不上规则）
  assert.match(aiToolHttp, /bodyText\s*:=\s*s\.decodedBody\(resp\)/, 'http_request 回传给模型的响应体必须解码');
  assert.match(aiToolBatch, /batchRawResponseTextWith\(resp,\s*s\.taskCharset\(\)\)/, 'batch_request 匹配前必须解码');
  assert.match(aiToolCrawl, /return s\.decodedBody\(resp\),\s*ct,\s*true/, 'crawl_site 抓到的页面必须解码');

  // POC 链路（用户点名的场景：POC 里的非英文字符）
  assert.match(aiCaVerifyPoc, /cs\s*:=\s*taskcharset\.Get\(vt\.TaskIde\)/, 'POC 链路要取本任务字符集');
  // 2027-01-02 更新字面：URL 先过 httpToolEncodeSemicolons（%3B 还原），请求体仍按站点编码出站
  assert.match(aiCaVerifyPoc, /T\.HttpUrl\((?:httpToolEncodeSemicolons\(pocURL\)|pocURL),\s*method,\s*cs\.Encode\(body\)/,
    'POC 出站必须按站点编码（含中文的 POC 对 GBK 站点按 UTF-8 发就是乱码）');
  assert.match(aiCaVerifyPoc, /buildPocResponseTextWith\(hr,\s*cs\)/,
    '喂给判定 LLM 的响应报文必须解码（否则证据里的中文是乱码，判成"未验证成功"）');
  // 独立派发链路（无会话）必须显式登记
  assert.match(aiCaVerify, /taskcharset\.RegisterSpecIfAbsent\(vt\.TaskIde,\s*vt\.PageEncoding\)/,
    '「AI 构建 POC」独立派发链路没有会话，必须用下发的 PageEncoding 登记');
});

// ═══════════════ C. ★ 入站解码不得用 Passthrough() 单独短路 ═══════════════

/**
 * 这是本功能最容易复发的一处（首次接线时四处全踩）：
 *
 *     if cs.Passthrough() { return string(resp.Body) }   // ← 想短路恒等站点
 *     return cs.DecodeDetect(ct, resp.Body)
 *
 * `Passthrough()` 在 **Auto 尚未探明时也是 true**（Auto 的语义正是"先不做转换、边看边定"），
 * 于是 `DecodeDetect` 被整个短路 ⇒ **探测永远不会发生**，自动识别静默退化成 UTF-8。
 * 症状只有一句"GBK 站点上含中文的 POC 该命中却没命中"，界面与日志全都正常。
 *
 * 判据：凡"入站解码"的函数体里出现 `Passthrough()`，就必须同时出现 `NeedsDetect()`。
 */
test('C1 入站解码点：Passthrough() 必须与 NeedsDetect() 配对出现（否则 Auto 永不探测）', () => {
  const inbound: Array<[string, string, string]> = [
    ['节点 respBodyText', nodeTaskCharset, 'func (s *Scanner) respBodyText('],
    ['AiAgent decodedBody', aiTaskCharset, 'func (s *Session) decodedBody('],
    ['AiAgent batchRawResponseTextWith', aiToolBatch, 'func batchRawResponseTextWith('],
    ['AiAgent buildPocResponseTextWith', aiCaVerifyPoc, 'func buildPocResponseTextWith('],
  ];
  for (const [label, src, sig] of inbound) {
    if (label === 'AiAgent batchRawResponseTextWith') {
      // 该函数是"组装整份报文"，没有独立函数体可切（下面单独断言体内部片段）
      const seg = src.slice(src.indexOf(sig), src.indexOf('func batchHeaderText('));
      if (seg.includes('Passthrough()')) {
        assert.ok(seg.includes('NeedsDetect()'),
          `${label}：出现 Passthrough() 就必须同时问 NeedsDetect()，否则 Auto 的探测会被短路掉`);
      }
      continue;
    }
    const body = goFuncBody(src, sig);
    if (body.includes('Passthrough()')) {
      assert.ok(body.includes('NeedsDetect()'),
        `${label}：出现 Passthrough() 就必须同时问 NeedsDetect() —— ` +
        `Auto 未探明时 Passthrough() 也是 true，单独用它会把 DecodeDetect 整个短路掉`);
    }
  }
});

test('C2 出站与 URL 编码仍只用 Passthrough()（不该被误改成 NeedsDetect）', () => {
  // 出站语义不同：还没探明站点编码时只能按 UTF-8 发，不存在"先探一次"的可能。
  assert.match(nodeTaskCharset, /if cs\.Passthrough\(\) \|\| isASCIIOnly\(u\) \{/,
    'encodeURLForCharset 的短路条件应保持 Passthrough() —— 出站没有"边发边探"这回事');
  assert.match(tcpSecCharset, /if passthrough \{\s*\n\s*return \[\]byte\(str\)/,
    'Encode 的恒等短路必须保留（绝大多数站点是 UTF-8，任何"顺手也走一遍 transform"都会平白多一个失败点）');
});

test('C3 共享层的两条"看不懂就别动"安全判据仍在（载荷保真）', () => {
  // ① Encode：非法 UTF-8 的字符串是**已被还原成原始字节的载荷**（hexDecode/unquote/body_hex），
  //    再按站点编码"转"一次就是二次编码，会把载荷打坏且不报错。
  assert.match(tcpSecCharset, /if !utf8\.ValidString\(str\) \{\s*\n\s*return \[\]byte\(str\)/,
    'Encode 必须对非法 UTF-8 载荷原样放行');
  // ② Decode：只接受**可逆**的解码结果（GBK 解码器对二进制体既不报错也不产生 U+FFFD，
  //    只能靠"编回去还是原字节"来判定，见 taskcharset 包注释与 TestDecodeIsReversibleOrLeavesBytesAlone）。
  assert.match(tcpSecCharset, /bytes\.Equal\(back, b\)/,
    'Decode 必须有可逆性判据，否则二进制响应会被静默改写成一段"看着很正常"的中文');
});
