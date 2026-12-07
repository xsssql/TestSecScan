/**
 * 「漏洞列表 > 测试验证」运行链路增强 护栏（2026-11-10，详见 CLAUDE.md 3.1045）
 *
 * 用户原话（要点）：
 *   ① 添加数据包后点运行测试，返回包 tab 一直显示"返回包..."不更新 —— 根因：GUI 从不申请
 *      WantExchanges，且读了协议里不存在的 body.ResponseData 字段；
 *   ② 请求包/返回包要有默认请求数据包，Host 指向 127.0.0.1；
 *   ③ 引擎下拉默认选中第一个；运行测试按钮前加"自动获取请求主机地址"标签（双击可编辑）；
 *   ④ Hex 后方加"渲染"；右键支持重放同款编码/解码；
 *   ⑤ 请求包/返回包底部要状态栏（状态码/请求长度/返回长度/请求用时）；
 *   ⑥ 载入示例后方加上一个包/下一个包（POC 多组包一次全跑，第一个包是原始包）；
 *   ⑦ 运行结果胶囊化：匹配第几组规则是否成功/判断条件/对比值/最终是否成功；运行失败要能看到错误。
 *
 * 为什么值得单测：①⑥⑦ 的数据全部来自节点回传（Exchanges/MatchEvidence/HitKeywords/TotalMs），
 * 漏掉任何一头都**不报错、只静默退化**（返回包永远是占位符、胶囊永远空白），只能靠接线断言钉住。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/vulnTestRunWiring.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  DEFAULT_VULN_TEST_PACKET,
  parseHostFromRaw,
  applyHostToRaw,
  parseRawToRequestConfig,
  extractResponseBody,
} from '../src/components/js/utils/vulnTest/vulnTestPacket.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const PANEL = read('../src/components/subcomponent/VulnList/VulnTestConfig.vue')
const PANEL_CSS = read('../src/components/css/VulnList/VulnTestConfig.css')
const CN = JSON.parse(read('../GuiConfig/language/cn.json'))
const EN = JSON.parse(read('../GuiConfig/language/en.json'))
const get = (tree: any, path: string) => path.split('.').reduce((a: any, k: string) => (a == null ? a : a[k]), tree)

/** 剥 HTML 注释（护栏不被解释性注释误伤；等长空白替换保行号） */
const stripHtmlComments = (src: string): string =>
  src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
const SRC = stripHtmlComments(PANEL)

// ───────────────────────── A. 报文纯函数语义 ─────────────────────────

test('默认请求包指向 Host: 127.0.0.1 且是合法 HTTP 报文形态', () => {
  assert.match(DEFAULT_VULN_TEST_PACKET, /^GET \S+ HTTP\/1\.1\r\n/)
  assert.match(DEFAULT_VULN_TEST_PACKET, /Host: 127\.0\.0\.1\r\n/)
  assert.match(DEFAULT_VULN_TEST_PACKET, /\r\n\r\n$/) // 头体分隔完整
})

test('parseHostFromRaw：识别 Host 头（大小写不敏感），不越头区', () => {
  assert.equal(parseHostFromRaw('GET / HTTP/1.1\r\nHost: example.com\r\n\r\nbody'), 'example.com')
  assert.equal(parseHostFromRaw('POST /x HTTP/1.1\nHOST: 127.0.0.1:8080\n\n{}'), '127.0.0.1:8080')
  // Host 出现在 body 区不算（头区已在空行结束）
  assert.equal(parseHostFromRaw('GET / HTTP/1.1\r\n\r\nHost: fake'), '')
  assert.equal(parseHostFromRaw(''), '')
})

test('applyHostToRaw：原位替换 Host 值；没有 Host 头时插到请求行后', () => {
  const r1 = applyHostToRaw('GET / HTTP/1.1\r\nHost: old.com\r\nA: b\r\n\r\n', 'new.com')
  assert.match(r1, /Host: new\.com/)
  assert.ok(!r1.includes('old.com'))
  const r2 = applyHostToRaw('GET / HTTP/1.1\nX: y\n\n', '127.0.0.1')
  assert.equal(r2.split('\n')[1], 'Host: 127.0.0.1')
  // 空报文不动
  assert.equal(applyHostToRaw('', 'h'), '')
})

test('parseRawToRequestConfig：原始报文 → RequestConfig（无步骤模板合成请求的依据）', () => {
  const cfg = parseRawToRequestConfig('POST /api/login HTTP/1.1\r\nHost: a.com\r\nContent-Type: application/json\r\n\r\n{"u":1}')
  assert.deepEqual(cfg, {
    Method: 'POST',
    Url: '/api/login',
    Headers: 'Host: a.com\nContent-Type: application/json',
    PostData: '{"u":1}',
  })
  assert.equal(parseRawToRequestConfig(''), null)
  assert.equal(parseRawToRequestConfig('不是报文'), null)
})

test('extractResponseBody：剥头部 + chunked 解码', () => {
  const plain = extractResponseBody('HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html>hi</html>')
  assert.equal(plain, '<html>hi</html>')
  const chunked = extractResponseBody('HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n3\r\nabc\r\n0\r\n\r\n')
  assert.equal(chunked, 'helloabc')
})

// ───────────────────────── B. 返回包更新修复的接线 ─────────────────────────

test('runTest 必须申请 WantExchanges 并放大单报文回传上限（不申请则返回包永远不更新）', () => {
  assert.match(SRC, /WantExchanges:\s*true/)
  assert.match(SRC, /MaxExchangeBytes:\s*64 \* 1024/)
})

test('结果处理必须读 Exchanges 且导航到原始包（此前读协议里不存在的 body.ResponseData）', () => {
  assert.match(SRC, /exchanges\.value = Array\.isArray\(body\.Exchanges\)/)
  assert.match(SRC, /void loadNavItem\(0\)/)
  assert.ok(!/\bbody\.ResponseData\b/.test(SRC), '不得再读协议里不存在的 body.ResponseData 字段')
})

test('yaml 且模板无请求步骤时，用请求包报文合成 RequestConfigs（HTTP 请求数 0 的根修之一）', () => {
  assert.match(SRC, /parseRawToRequestConfig\(props\.VulnConf\.TestConfig\.RequestData/)
  assert.match(SRC, /props\.VulnConf\.RequestConfigs = \[parsed\]/)
})

// ───────────────────────── C. 界面接线 ─────────────────────────

test('请求主机胶囊：自动识别 + 双击编辑 + 提交改写 Host 头', () => {
  assert.match(SRC, /@dblclick="startHostEdit"/)
  assert.match(SRC, /function commitHostEdit/)
  assert.match(SRC, /applyHostToRaw\(reqTextRef\.value, host\)/)
})

test('引擎下拉默认选中第一个在线节点', () => {
  assert.match(SRC, /watch\(onlineNodes[\s\S]{0,200}EngineNode = nodes\[0\]\.NodeUUID/)
})

test('默认请求包：挂载时无内容才灌入 DEFAULT_VULN_TEST_PACKET', () => {
  assert.match(SRC, /DEFAULT_VULN_TEST_PACKET/)
  assert.match(SRC, /!String\(props\.VulnConf\.TestConfig\.RequestData \|\| ''\)\.trim\(\)/)
})

test('上一个包/下一个包：导航按钮 + 第一个包是原始包（原始包不把实际包同步回 RequestData）', () => {
  assert.match(SRC, /@click="navPrev"/)
  assert.match(SRC, /@click="navNext"/)
  assert.match(SRC, /navItems\.length > 1/)
  assert.match(SRC, /isOriginal: true/)
  // 包导航查看实际包时不得把编辑器内容同步回原始包字段
  assert.match(SRC, /if \(navIndex\.value === 0 && props\.VulnConf\.TestConfig\) props\.VulnConf\.TestConfig\.RequestData = text/)
})

test('Hex 后方的渲染按钮 + 渲染 iframe（sandbox 全关）', () => {
  assert.match(SRC, /@click="toggleResRender"/)
  assert.match(SRC, /buildReplayRenderHtml\(rawResp/)
  assert.match(SRC, /class="vtc-render-frame" :srcdoc="resRenderHtml" sandbox=""/)
})

test('右键编解码（与重放同款）+ 关菜单时清理', () => {
  assert.match(SRC, /attachPacketCodecRows\(pktCtxMenuEl\.value,/)
  assert.match(SRC, /watch\(\(\) => pktCtx\.value\.show/)
  const closeFn = SRC.slice(SRC.indexOf('function closePktCtxMenu'), SRC.indexOf('onUnmounted(closePktCtxMenu)'))
  assert.match(closeFn, /detachPacketCodecRows\(\)/)
})

test('请求/返回包底部状态栏：状态码/请求长度/返回长度/请求用时', () => {
  assert.match(SRC, /VulnTest\.Status\.ReqLen/)
  assert.match(SRC, /VulnTest\.Status\.StatusCode/)
  assert.match(SRC, /VulnTest\.Status\.RespLen/)
  assert.match(SRC, /VulnTest\.Status\.TimeCost/)
})

test('运行结果胶囊化：摘要胶囊/错误横幅/逐条匹配规则(期望 vs 实际)/状态胶囊悬停有错误', () => {
  assert.match(SRC, /VulnTest\.Caps\.Result/)
  assert.match(SRC, /class="vtc-run-error"/)
  assert.match(SRC, /VulnTest\.Field\.MatchRules/)
  assert.match(SRC, /VulnTest\.Status\.Expected/)
  assert.match(SRC, /VulnTest\.Status\.Actual/)
  assert.match(SRC, /:title="lastRun\?\.Error \|\| ''"/) // 状态胶囊悬停显示错误
  assert.match(SRC, /matchEvidence = computed/) // 数据来自节点回传 MatchEvidence
})

test('命中关键字金黄高亮（节点回传 HitKeywords → 返回包 markText）', () => {
  assert.match(SRC, /applyHitKeywordMarks/)
  assert.match(SRC, /lastRun\.value\?\.HitKeywords/)
  assert.match(SRC, /clearHitKeywordMarks\(\)/)
})

test('CSS：状态栏/主机胶囊/渲染 iframe/胶囊样式齐备', () => {
  for (const cls of ['.vtc-pkt-statusbar', '.vtc-st-code', '.vtc-render-frame', '.vtc-host-pill',
                     '.vtc-run-caps', '.vtc-run-cap', '.vtc-run-error', '.vtc-run-rule', '.vtc-run-compare',
                     '.vtc-pkt-editor-area']) {
    assert.ok(PANEL_CSS.includes(cls), `CSS 缺少 ${cls}`)
  }
})

// ───────────────────────── D. 语言包接线 ─────────────────────────

test('新增语言键中英齐备 + 英文无中文 + 占位符序列一致', () => {
  const keys = [
    'VulnTest.Label.HostAuto', 'VulnTest.Tip.HostAuto', 'VulnTest.Host.Unset',
    'VulnTest.Action.PrevPacket', 'VulnTest.Action.NextPacket',
    'VulnTest.Label.OriginalPacket', 'VulnTest.Label.PacketOf',
    'VulnTest.Status.StatusCode', 'VulnTest.Status.ReqLen', 'VulnTest.Status.RespLen',
    'VulnTest.Status.TimeCost', 'VulnTest.Status.TotalTime', 'VulnTest.Status.NoResponse',
    'VulnTest.Status.JudgePacket', 'VulnTest.Status.JudgePacketTip', 'VulnTest.Status.HitPayloadCaps',
    'VulnTest.Field.MatchRules', 'VulnTest.Status.RuleHit', 'VulnTest.Status.RuleMiss',
    'VulnTest.Status.Expected', 'VulnTest.Status.Actual',
    'VulnTest.Caps.Result', 'VulnTest.Caps.Hit', 'VulnTest.Caps.HttpCount',
  ]
  const ph = (s: string) => (s.match(/\{[a-zA-Z]+\}/g) || []).sort().join(',')
  for (const k of keys) {
    const c = get(CN, k), e = get(EN, k)
    assert.ok(typeof c === 'string' && c.trim(), `cn.${k} 缺失`)
    assert.ok(typeof e === 'string' && e.trim(), `en.${k} 缺失`)
    assert.ok(!/[\u4e00-\u9fff]/.test(e), `en.${k} 残留中文`)
    assert.equal(ph(c), ph(e), `占位符序列不一致：${k}`)
  }
})
