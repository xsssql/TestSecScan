/**
 * httpEditorHighlightPerf.test.ts —— 报文高亮不能卡死主线程（2026-10-21）
 *
 * 事故：数据包重放里 87KB JSON 响应（约 5,000 个 key/value 标记）点击「响应内容」后整个 GUI 卡死。
 * 用 Electron + CodeMirror 5 实测：
 *   - 每个标记单独 `editor.markText`：约 70 秒（900 对象/344KB 时约 2.8 秒；
 *     87KB 恰好越过某个渲染阈值后呈爆炸式增长）；
 *   - 全部标记放进一个 `editor.operation`：87KB 约 0.34 秒。
 * 根因是 CodeMirror 每次 markText 都各自触发一次操作/重绘。本测试钉死：
 *   1. 高亮必须包在 `editor.operation` 内批量提交；
 *   2. 必须有报文大小 / 标记数量上限，超限宁可少着色也不冻结；
 *   3. 内容没变时 setValue 不得重复 setValue + 重跑高亮；
 *   4. Content-Type 没写 json（text/html、text/plain）时也要按正文 `{`/`[` 识别 JSON，
 *      否则用户看到的就是"黑色 JSON"。
 *
 * 2026-10-21 第二起事故：600KB 响应点开「响应内容」卡死数秒~数十秒，切 Tab 反复卡。
 * 实测 CodeMirror（600KB / 7,678 行）：
 *   - viewportMargin: Infinity → setValue 1,679ms、refresh 1,472ms；
 *   - viewportMargin: 10       → setValue    44ms、refresh    14ms。
 * 本测试同时钉死：报文编辑器必须保持视口虚拟化；超大内容按档案降级；
 * 重放面板同包同报文不得重复解码。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  EDITOR_LARGE_TEXT_CHARS,
  profileEditorText,
} from '../src/components/js/utils/editorPerf.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const src = readFileSync(p('../src/components/js/useHttpEditor.ts'), 'utf8')
const panel = readFileSync(p('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue'), 'utf8')
const replay = readFileSync(p('../src/components/subcomponent/Replay/ReplayHTTP.vue'), 'utf8')

test('高亮：markText 必须批量包在 editor.operation 里', () => {
  const schedule = src.slice(src.indexOf('function scheduleHighlight'), src.indexOf('function detectContentType'))
  assert.match(schedule, /editor\.operation\(/, 'scheduleHighlight 必须用 editor.operation 包住 applyCustomHighlight')
  assert.match(src, /clearAllMarks[\s\S]*?editor\.operation/, '清除标记也必须批量提交')
})

test('高亮：必须有报文大小与标记数量上限', () => {
  assert.match(src, /MAX_CUSTOM_HIGHLIGHT_BYTES\s*=\s*\d+\s*\*\s*1024/, '缺少报文大小上限')
  assert.match(src, /MAX_CUSTOM_MARKERS\s*=\s*\d+/, '缺少标记数量上限')
  const apply = src.slice(src.indexOf('function applyCustomHighlight'), src.indexOf('async function createEditor'))
  assert.match(apply, /text\.length\s*>\s*MAX_CUSTOM_HIGHLIGHT_BYTES/, 'applyCustomHighlight 必须先判报文大小')
  assert.match(src, /markers\.length\s*>=\s*MAX_CUSTOM_MARKERS/, 'addMarker 必须判标记数量上限')
})

test('setValue：内容不变时不得重复 setValue / 重跑高亮', () => {
  const setValue = src.slice(src.indexOf('function setValue'), src.indexOf('async function setValueProgressive'))
  assert.match(setValue, /editor\.getValue\(\)\s*===\s*next/, 'setValue 必须先比较文本，相同则直接返回')
  assert.equal((setValue.match(/scheduleHighlight\(\)/g) || []).length, 1, '内容变化时才调度一次高亮')
})

test('Content-Type 未标 json 时按正文首字符识别 JSON（修复黑色 JSON）', () => {
  const detect = src.slice(src.indexOf('function detectContentType'), src.indexOf('function applyCustomHighlight'))
  assert.match(detect, /startsWith\('\{'\)/, '正文以 { 开头应按 JSON 高亮')
  assert.match(detect, /startsWith\('\['\)/, '正文以 [ 开头应按 JSON 高亮')
  assert.match(detect, /Content-Type/i, '仍应优先读取 Content-Type')
})

test('扫描结果漏洞详情：同一套批量提交 + 大小/标记上限', () => {
  assert.match(panel, /const batchHighlight\s*=\s*\(cm: any, fn: \(\) => void\)/, '缺少 batchHighlight 辅助函数')
  assert.match(panel, /cm\.operation\(fn\)/, 'batchHighlight 必须调用 cm.operation')
  assert.match(panel, /HIGHLIGHT_MAX_BYTES\s*=\s*\d+\s*\*\s*1024/, '缺少报文大小上限')
  assert.match(panel, /HIGHLIGHT_MAX_MARKERS\s*=\s*\d+/, '缺少标记数量上限')
  assert.match(panel, /markerCount\s*>=\s*HIGHLIGHT_MAX_MARKERS/, 'addHighlight 必须判标记数量上限')
  assert.match(panel, /startsWith\('\['\)/, '正文以 [ 开头也应按 JSON 高亮')
})

test('大报文：报文编辑器必须保持视口虚拟化，禁止 viewportMargin: Infinity', () => {
  const create = src.slice(src.indexOf('async function createEditor'), src.indexOf('function loadSample'))
  assert.match(create, /viewportMargin:\s*EDITOR_VIEWPORT_MARGIN/, 'createEditor 必须使用有限视口')
  // 2026-11-06：useHttpEditorResult.ts / HlightHttpEditorResult.css 已作为无引用死代码删除
  // （全部面板统一走 useHttpEditor.ts），不再纳入检查；其存在时的 Infinity 护栏仍对存活文件生效。
  const go = readFileSync(p('../src/components/subcomponent/VulnList/VulnGoConfig.vue'), 'utf8')
  for (const file of [src, go]) {
    assert.doesNotMatch(file, /^[ \t]*viewportMargin:\s*Infinity/m,
      '选项行不得再写 Infinity：600KB 报文全量渲染实测 1.7s/1.5s，切 Tab 必卡死')
  }
})

test('大内容档案：64KB 才扫描，超长行与二进制分别降级', () => {
  assert.equal(profileEditorText('x'.repeat(EDITOR_LARGE_TEXT_CHARS)).large, false, '64KB 以内不进入大内容模式')
  assert.equal(profileEditorText('x'.repeat(EDITOR_LARGE_TEXT_CHARS + 1)).large, true, '超过 64KB 进入大内容模式')

  const single = profileEditorText('x'.repeat(EDITOR_LARGE_TEXT_CHARS + 1))
  assert.equal(single.longLine, true, '单行超过 8K 应关闭自动换行')

  const manyLines = ('x'.repeat(79) + '\n').repeat(Math.ceil((EDITOR_LARGE_TEXT_CHARS + 1) / 80))
  assert.equal(profileEditorText(manyLines).longLine, false, '普通换行正文仍保留自动换行')

  assert.equal(profileEditorText('\u0000' + 'x'.repeat(EDITOR_LARGE_TEXT_CHARS)).binary, true,
    '含 NUL 的 latin1 二进制正文应识别为 binary')
  assert.equal(profileEditorText('{"ok":true}\n'.repeat(6000)).binary, false, 'JSON 不应误判为二进制')
})

test('setValue / 粘贴：先套档位再渲染，跨阈值时重算档案', () => {
  const setValue = src.slice(src.indexOf('function setValue'), src.indexOf('async function setValueProgressive'))
  assert.match(setValue, /applyProfile\(next\)[\s\S]*?editor\.setValue\(next\)/,
    '必须先套用大内容档位再 setValue，否则 600KB 首帧仍会全量渲染')
  assert.match(src, /updateProfileOnChange\(delta(?:,|\))/, '粘贴/删除跨阈值时应重算档位')
  assert.match(src, /touchedLongLine/, '大报文内再粘入/删除超长单行也要重算换行档位')
  assert.match(src, /lineWrapping', baseLineWrapping && !profile\.longLine/, '超长行必须关闭自动换行')
  assert.match(src, /mode', profile\.binary \? null : 'http'/, '二进制正文不应跑语法解析')
})

test('重放：同包同报文解码结果缓存，切 Tab 不重复解码/编码探测', () => {
  assert.match(replay, /interface DecodedPacketCache/, '缺少解码缓存结构')
  assert.match(replay, /let reqDecodeCache: DecodedPacketCache \| null = null/, '缺少请求侧缓存')
  assert.match(replay, /let resDecodeCache: DecodedPacketCache \| null = null/, '缺少响应侧缓存')
  assert.match(replay, /cache\.pkt === pkt && cache\.src === src/, '缓存必须按包对象 + 报文原文命中')
  const res = replay.slice(replay.indexOf('async function setResEditor'), replay.indexOf('/** vue3里面调用主进程http请求 */'))
  // 2026-11-25 编码缓存 key（resEncKey）入参加入后签名变为 4 参，正则兼容新旧两种
  assert.match(res, /const cached = decodedCacheHit\(resDecodeCache, pkt, b64(,\s*resEncKey)?\)/, 'setResEditor 必须先查缓存')
  assert.match(res, /if \(cached\) \{[\s\S]*?return/, '缓存命中必须直接返回，不再走解码')
  assert.match(res, /decodePacketToText\(b64, \{/, '只有未命中才走解码')
})
