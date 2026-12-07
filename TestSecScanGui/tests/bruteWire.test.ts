/**
 * 爆破列表「线协议契约」测试（2026-10-05）
 *
 * 由来：`httpBrute` 的线格式在两侧各写一遍（Go `confType.HttpBruteData/HttpBrutePushData` ↔
 * TS `bruteTypes.HttpBruteWire/HttpBrutePushWire`），一旦某侧改名/改类型，**编译和单测都不会报**，
 * 只会在真机上静默出错（本项目已经踩过一次：节点结束帧漏带计数 → GUI 进度条跑完被打回 0，
 * 就是端到端测试才抓到的）。
 *
 * 做法：**样例文件由 Go 侧生成**（`scanFun/HttpBrute_wirefixture_test.go` 每次 go test 都重写
 * `tests/fixtures/brute_wire.json`），本测试读它并断言：
 *   ① TS 侧声明要读的字段都能读到、类型对得上；
 *   ② Go 生成的**补丁文本**能被 GUI 的存储层还原成响应原文（跨语言差异编码）；
 *   ③ 线格式 → 列式存储的映射（`applyWireItems`）把状态/长度/重试/标志/命中/错误都落对了位置。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteWire.test.ts
 * （先跑一次 `cd TestSecScanClient && GOWORK=off go test ./scanFun/ -run TestBruteWireFixtureGenerate`
 *   可刷新样例；样例随 Go 侧结构体自动同步）
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { BruteResultStore, ROW_FLAG_ERROR, ROW_FLAG_REDIRECT, ROW_FLAG_RETRY_MATCHED } from '../src/components/js/utils/bruteForce/bruteStore.ts'
import { applyWireItems, responseTextOf } from '../src/components/js/utils/bruteForce/bruteRowView.ts'
import { applyPatchText } from '../src/components/js/utils/bruteForce/bruteDiff.ts'

const fixture = JSON.parse(readFileSync(new URL('./fixtures/brute_wire.json', import.meta.url), 'utf8'))

test('线协议（请求侧）：TS 声明要读的字段在 Go 生成的样例里都在、类型对得上', () => {
  const req = fixture.request
  // 这些字段名 = TS HttpBruteWire 的声明（改名必红）
  assert.equal(typeof req.ID, 'string')
  assert.equal(typeof req.RequestTemplate, 'string')
  assert.equal(typeof req.IsHttps, 'boolean')
  assert.ok(Array.isArray(req.Vars) && req.Vars.length >= 1)
  assert.equal(typeof req.Vars[0].Name, 'string')
  assert.equal(typeof req.Vars[0].Format, 'string')      // 'lines' | 'json'
  assert.equal(typeof req.Vars[0].Payloads, 'string')
  assert.equal(typeof req.AttackMode, 'string')
  assert.equal(typeof req.Threads, 'number')
  assert.equal(typeof req.RetryCount, 'number')
  assert.equal(typeof req.RetryPauseMs, 'number')
  assert.equal(typeof req.DelayMs, 'number')
  assert.equal(typeof req.FollowRedirect, 'boolean')
  assert.equal(typeof req.UrlEncodePayload, 'boolean')
  assert.equal(typeof req.RetryStatusCodes, 'string')
  assert.equal(typeof req.RetryBodyKeywords, 'string')
  assert.equal(typeof req.Keywords, 'string')
  assert.equal(typeof req.KeywordUseRegex, 'boolean')
  // 每关键字一行独立选项（3.519，与 Go 侧 HttpBruteKeywordData 逐字镜像）
  assert.ok(Array.isArray(req.KeywordItems) && req.KeywordItems.length >= 1)
  assert.equal(typeof req.KeywordItems[0].Text, 'string')
  assert.equal(typeof req.KeywordItems[0].Enabled, 'boolean')
  assert.equal(typeof req.KeywordItems[0].UseRegex, 'boolean')
  assert.equal(typeof req.KeywordItems[0].ExcludeHeaders, 'boolean')
  assert.equal(typeof req.KeywordItems[0].CaseInsensitive, 'boolean')
  assert.equal(typeof req.KeywordExcludeHeaders, 'boolean')
  assert.equal(typeof req.BodyCharset, 'string')            // GBK 等中文站点的报文编码
  assert.equal(typeof req.TimeoutSec, 'number')
  assert.equal(typeof req.MaxPacketChars, 'number')
  assert.equal(typeof req.MaxResults, 'number')
})

test('线协议（二进制侧 · 3.563）：TemplateBinary / TemplateBase64 / RequestTemplateBase64 三个字段两侧同名，且 base64 逐字节无损', () => {
  // 这三个字段带 `omitempty`：只有当报文确实是二进制包时才出现在样例里。
  // 所以样例文件专门多出 requestBinary / stepBinary 两份（由 Go 侧生成器写入），
  // 这里断言的就是 TS `HttpBruteWire.TemplateBinary/RequestTemplateBase64` 与
  // TS `HttpBruteStepWire.TemplateBinary/TemplateBase64` 的**字段名**（改名必红）。
  const reqBin = fixture.requestBinary
  assert.equal(typeof reqBin, 'object', 'fixture 缺 requestBinary：Go 侧生成器未产出二进制样例')
  assert.equal(typeof reqBin.TemplateBinary, 'boolean')
  assert.equal(typeof reqBin.RequestTemplateBase64, 'string')
  // 顶层单包字段：TemplateBinary=true 才走 RequestTemplateBase64（不是 TemplateBase64，别串了）
  assert.equal(reqBin.RequestTemplateBase64, fixture.binaryTemplateBase64,
    '顶层单包二进制模板应放在 RequestTemplateBase64 键下')

  const stepBin = fixture.stepBinary
  assert.equal(typeof stepBin, 'object', 'fixture 缺 stepBinary：Go 侧生成器未产出二进制步骤样例')
  assert.equal(typeof stepBin.TemplateBinary, 'boolean')
  assert.equal(typeof stepBin.TemplateBase64, 'string')
  assert.equal(stepBin.TemplateBase64, fixture.binaryTemplateBase64,
    '链式步骤的二进制模板应放在 TemplateBase64 键下')

  // ── 字节无损：唯一真实的验收点 ───────────────────────────────────────
  // 样例里刻意塞了**非 UTF-8 字节**（PNG 魔数 0x89 + 0xFF 0xFE）。
  // 若把 base64 通道退回 latin1 文本通道，JSON 的 UTF-8 重编码会把 0x89→C2 89、
  // 0xFF→C3 BF，解码后字节数与首字节都对不上 ⇒ 这条立刻变红。
  const bytes = Buffer.from(reqBin.RequestTemplateBase64, 'base64')
  const head = Buffer.from('POST /up HTTP/1.1\r\nHost: h\r\n\r\n--B\r\n', 'latin1')
  assert.ok(bytes.subarray(0, head.length).equals(head), '二进制模板的头部字节应原样保留（CRLF 未被归一化）')
  const pngAt = head.length
  assert.deepEqual(
    [...bytes.subarray(pngAt, pngAt + 10)],
    [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0xff, 0xfe],
    'PNG 魔数（含 0x89 / 0xFF 0xFE 高位字节）必须逐字节无损 —— 这是"上传的文件没被破坏"的充要条件',
  )
  assert.ok(bytes.toString('latin1').endsWith('APPENDED-TEXT'),
    '文件尾部追加的文本必须在，且不能被吞掉换行（0x0D/0x0A 是数据，不是分隔符）')

  // ── 反向断言：文本样例不得被标成二进制 ───────────────────────────────
  // 防止"图省事给所有包都置 TemplateBinary=true"——那样文本包会绕过 CRLF 归一与
  // 字符集编码，中文表单在 GBK 站点直接乱码。
  assert.equal(fixture.request.TemplateBinary, undefined,
    '纯文本样例不得带 TemplateBinary（否则中文表单会绕过字符集编码 → 乱码）')
  assert.equal(fixture.request.RequestTemplateBase64, undefined,
    '纯文本样例不得带 RequestTemplateBase64')
})

test('线协议（结果侧）：一条帧的三个字段（整包/补丁/错误）都能被 GUI 正确解读', () => {
  const push = fixture.push
  assert.equal(typeof push.ID, 'string')
  assert.equal(typeof push.Total, 'number')
  assert.equal(typeof push.Done, 'number')
  assert.equal(typeof push.Success, 'number')
  assert.equal(typeof push.Failed, 'number')
  assert.equal(typeof push.Retried, 'number')
  assert.equal(typeof push.Hits, 'number')
  assert.equal(typeof push.Finished, 'boolean')
  assert.equal(typeof push.Paused, 'boolean')
  assert.ok(Array.isArray(push.Items) && push.Items.length === 3)

  // 逐项字段（TS HttpBruteItemWire 的声明）
  for (const it of push.Items) {
    assert.equal(typeof it.Idx, 'number')
    assert.ok(Array.isArray(it.Vals))
    assert.equal(typeof it.Status, 'number')
    assert.equal(typeof it.Length, 'number')
    assert.equal(typeof it.TimeMs, 'number')
    assert.equal(typeof it.Retries, 'number')
    assert.equal(typeof it.Flags, 'number')
    assert.ok(Array.isArray(it.Hits))
    assert.equal(typeof it.BaseID, 'number')
  }
  assert.equal(push.Items[0].BaseID, 0, '第 1 条：自带基线整包（BaseID=0 且带 Full）')
  assert.ok(push.Items[0].Full && push.Items[0].Full.includes('HTTP/1.1 200 OK'))
  assert.ok(push.Items[1].Patch, '第 2 条：相对基线的补丁')
  assert.equal(push.Items[1].Full ?? '', '', '补丁项不应再带整包')
  assert.equal(push.Items[2].BaseID, -1, '第 3 条：失败行不带响应')
  assert.equal(push.Items[2].Err, 'timeout')
})

test('跨语言差异编码：Go 生成的补丁，GUI 存储层能还原成响应原文', () => {
  const push = fixture.push
  const baseItem = push.Items[0]
  const patchItem = push.Items[1]
  // 直接按 GUI 的还原逻辑走一遍（applyPatchText：基线 + 补丁 → 原文）
  const restored = applyPatchText(baseItem.Full, patchItem.Patch)
  assert.ok(restored.includes('row-X'), `补丁未生效：${restored.slice(0, 80)}`)
  assert.ok(!restored.includes('row-2'), '被替换掉的那一行不应还在')
  assert.ok(restored.startsWith('HTTP/1.1 200 OK'), '状态行应保留（公共前缀）')
})

test('线格式 → 列式存储（applyWireItems）：状态/长度/重试/标志/命中/错误逐项落对', () => {
  const push = fixture.push
  const store = new BruteResultStore({ varCount: 1, maxRows: 100 })
  const accepted = applyWireItems(store, push.Items)
  assert.equal(accepted, 3)
  assert.equal(store.length, 3)

  // 第 0 条：整包行（flags=redirect，命中 0 号关键字）
  assert.equal(store.statusOf(0), 200)
  assert.equal(store.flagsOf(0), ROW_FLAG_REDIRECT)
  assert.deepEqual(store.hitsOf(0), [0])
  assert.equal(store.timeOf(0), 12)
  assert.equal(store.retriesOf(0), 0)
  assert.equal(store.errorOf(0), '')
  assert.equal(store.renderResponse(0), push.Items[0].Full, '整包行直接还原为基线原文')

  // 第 1 条：补丁行（flags=retryMatched，命中两个关键字，重试 1 次）
  assert.equal(store.flagsOf(1), ROW_FLAG_RETRY_MATCHED)
  assert.deepEqual(store.hitsOf(1), [0, 1])
  assert.equal(store.retriesOf(1), 1)
  assert.ok(store.renderResponse(1).includes('row-X'), '补丁行经存储层还原出改动后的文本')

  // 第 2 条：失败行（extra flag=error，错误文案原样带出）
  assert.equal(store.flagsOf(2) & ROW_FLAG_ERROR, ROW_FLAG_ERROR)
  assert.equal(store.errorOf(2), 'timeout')
  assert.equal(responseTextOf(store, 2), 'timeout', '失败行的响应位显示错误文案')
})
