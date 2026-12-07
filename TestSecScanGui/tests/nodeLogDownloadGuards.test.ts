// 「日志」页签系统日志下载的写盘入口 + 控制器自身日志收集护栏（2026-09-23）
//
// ============================================================================
// 事故一：写盘入口写错层级（用户报 "Cannot read properties of undefined (reading 'writeFile')"）
// ============================================================================
// preload 暴露的是 `contextBridge.exposeInMainWorld('api', { … electronAPI: { fs: { readFile, writeFile } } })` ——
// `fs` **只在 `api.electronAPI` 下**，顶层 `window.api` 上**没有** `fs`。
// `ScanLog.vue` 的 `saveZipFromController` 原先写的是 `api.fs.writeFile`，
// 于是 `undefined.writeFile` 直接抛 → 日志能打包、回包也收到了，唯独落盘这一步炸掉，
// 用户看到的是「日志下载失败」而不是「无数据」（现象极具误导性）。
//
// ============================================================================
// 事故二：控制器自身日志从未进包（用户报「所选日期没有可下载的日志」）
// ============================================================================
// 控制器是**服务端**，不在 `onlineNodeLogEnds()` 的枚举范围内，所以「下载当天日志」原本只收
// scan / aiagent / gui 三端。若当时除 GUI 外没有别的端在线（很常见：只开控制器 + GUI），
// 条目表全空 → 直接回「所选日期没有可下载的日志」；即使有别的端在线，包里也永远缺 `ctl-*`
// 那份**最关键的**控制器侧证据。
//
// 本文件钉住三点：
//   ① GUI 写盘必须走 `electronAPI.fs`；
//   ② 控制器侧必须有"收自己日志"的实现，且落点用 `nodelog.EndCtl`；
//   ③ 各端收集必须是**并发**的（串行 × 每端 60s 上限，极易点燃 GUI 侧超时）。

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'

const here = dirname(fileURLToPath(import.meta.url))
const guiRoot = resolve(here, '..')
const repoRoot = resolve(guiRoot, '..')

const read = (p: string): string => readFileSync(p, 'utf8')

/** 剥掉 JS/TS 注释，避免注释里的"旧写法示例"造成误伤 */
function stripComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1')
}

/** 剥掉 Vue 的 HTML 注释（<!-- ... -->） */
function stripVueHtmlComments(src: string): string {
  return src.replace(/<!--[\s\S]*?-->/g, '')
}

const scanLogVue = resolve(guiRoot, 'src/components/ScanLog.vue')
const nodeLogCollect = resolve(repoRoot, 'TestSecController/dispatch/NodeLogCollect.go')
const nodelogTypes = resolve(repoRoot, 'TestSecTcpSec/nodelog/types.go')

// ============================================================================
// ① GUI 写盘入口
// ============================================================================

test('回归：ScanLog 写盘必须走 window.api.electronAPI.fs（顶层没有 fs）', () => {
  const src = stripVueHtmlComments(read(scanLogVue))
  const m = src.match(/async function saveZipFromController[\s\S]*?\n\}/)
  assert.ok(m, '未能定位 saveZipFromController')
  const body = stripComments(m![0])

  // 违规形态：api.fs / window.api.fs（中间没有 electronAPI）
  assert.doesNotMatch(body, /\bapi\??\.fs\??\./,
    '不得用 api.fs.writeFile —— fs 只在 api.electronAPI.fs 下，顶层 undefined 会抛 "reading \'writeFile\'"')
  assert.doesNotMatch(body, /window\.api\??\.fs\??\./,
    '不得用 window.api.fs，同上')
  // 正确形态必须显式出现
  assert.match(body, /electronAPI\??\.fs\??\.writeFile/,
    '写盘必须走 window.api.electronAPI.fs.writeFile')
})

test('写盘返回 false 必须当失败处理（否则用户以为保存成功、文件其实没写）', () => {
  const src = stripVueHtmlComments(read(scanLogVue))
  const body = stripComments((src.match(/async function saveZipFromController[\s\S]*?\n\}/) ?? [''])[0])
  assert.match(body, /res2\s*&&\s*res2\.success\s*===\s*false/,
    '必须校验 writeFile 的返回值（success===false 时抛错走失败提示）')
})

test('preload 前提未变：fs 仍然只挂在 electronAPI 下', () => {
  const preload = resolve(guiRoot, 'electron/preload.ts')
  const src = read(preload)
  // 顶层 api 对象里出现 electronAPI: { ... fs: ... } 的形态即为前提成立
  assert.match(src, /electronAPI\s*:\s*\{[\s\S]{0,400}?fs\s*:/,
    'preload 应在 electronAPI 下暴露 fs —— GUI 侧所有写盘都要据此调整')
})

// ============================================================================
// ② 控制器自身日志收集
// ============================================================================

test('前提：nodelog.EndCtl 与文件名契约（控制器日志必须能被识别为 ctl）', () => {
  const src = read(nodelogTypes)
  assert.match(src, /EndCtl\s*=\s*"ctl"/, 'EndCtl 应为 "ctl"')
  // 文件名白名单必须含 ctl，否则控制器自己那份日志连"合规文件名"这一关都过不了
  const inv = read(resolve(repoRoot, 'TestSecTcpSec/nodelog/inventory.go'))
  assert.match(inv, /\(\?:ctl\|scan\|aiagent\|gui\)|ctl\|scan\|aiagent\|gui/,
    '文件名契约白名单必须含 ctl')
})

test('回归：控制器必须自己收集本机日志（不依赖 onlineNodeLogEnds 枚举到自己）', () => {
  const src = stripComments(read(nodeLogCollect))

  // 必须有"收本机控制器日志"的函数
  assert.match(src, /func collectLocalControllerLog\s*\(/,
    '必须有 collectLocalControllerLog —— 控制器不在 onlineNodeLogEnds() 范围内，必须单独收')
  // 必须真的去列本机文件（而不是空实现）
  assert.match(src, /func controllerLogFilesForDate\s*\(/,
    '必须有 controllerLogFilesForDate 定位本机当天日志')
  // 必须在 needToday 分支里被调用
  assert.match(src, /collectLocalControllerLog\(tempRoot,\s*today,\s*entries\)/,
    'DownloadNodeLogs 的当天分支必须调用 collectLocalControllerLog')

  // 落点必须用 nodelog.EndCtl（与各端 FileInfo.End 同一取值来源）
  assert.match(src, /entries\[date\s*\+\s*"\/"\s*\+\s*nodelog\.EndCtl\s*\+\s*"\/"\s*\+\s*name\]/,
    '控制器自身日志的 zip 路径必须用 nodelog.EndCtl 作端目录名')
})

test('回归：nil map 才短路，不能用 len(entries)==0（空 map 是正常入参）', () => {
  const src = stripComments(read(nodeLogCollect))
  const body = (src.match(/func collectLocalControllerLog[\s\S]*?\n\}/) ?? [''])[0]
  // 真实踩坑：写成 len(entries)==0 时，调用方传一个**已 make 但还没写入**的 map 就会被误判为
  // "没有条目可收"直接 return 0 —— 于是控制器日志一条都收不进来，且毫无报错。
  assert.doesNotMatch(body, /len\(entries\)\s*==\s*0/,
    '不得用 len(entries)==0 判断 —— 空 map（待填）是正常入参，会误吞控制器日志')
  assert.match(body, /if\s+entries\s*==\s*nil/,
    '应只对 nil map 短路（写 nil map 会 panic）')
})

test('日志文件名日期必须与请求日期一致（防把别天的日志当"当天"收走）', () => {
  const src = stripComments(read(nodeLogCollect))
  const body = (src.match(/func controllerLogFilesForDate[\s\S]*?\n\}/) ?? [''])[0]
  assert.match(body, /end\s*!=\s*nodelog\.EndCtl/, '必须校验端是 ctl')
  assert.match(body, /d\s*!=\s*date/, '必须校验日期与请求一致')
})

// ============================================================================
// ③ 并发收集（避免串行 × 60s 上限点燃 GUI 侧超时）
// ============================================================================

test('回归：当天各端收集必须并发（串行会被"最慢一端"拖到超时）', () => {
  const src = stripComments(read(nodeLogCollect))
  assert.match(src, /func collectTodayFromEnds\s*\(/,
    '应有 collectTodayFromEnds 做并发收集')
  const body = (src.match(/func collectTodayFromEnds[\s\S]*?\n\}/) ?? [''])[0]
  assert.match(body, /go func\s*\(/, '每端应各起一个 goroutine')
  assert.match(body, /sync\.WaitGroup/, '必须 WaitGroup 收齐后再落盘/打包')
  // needToday 分支要调它，而不是自己写 for 循环串行等
  assert.match(src, /collectTodayFromEnds\(tempRoot,\s*today\)/,
    'DownloadNodeLogs 的当天分支必须调用 collectTodayFromEnds')
})

test('并发收集的失败必须逐端隔离（单端掉线不能让整包失败）', () => {
  const src = stripComments(read(nodeLogCollect))
  const body = (src.match(/func collectTodayFromEnds[\s\S]*?\n\}/) ?? [''])[0]
  assert.match(body, /continue/, '单端 error 后应 continue，其余端的日志照常进包')
})

// ============================================================================
// ④ 任务日志 (ZIP) 的合并口径：按 (端类, 时间窗口) 分组
// ============================================================================
//
// 需求（2026-09-23 用户原话）：扫描节点与 **同一时间窗口** 的日志才合并 ——
// 也就是"勾选多节点分布扫描时同一任务被拆到多个扫描节点并发跑"的情形；
// AiAgent 的任务日志**不与扫描节点合并**（是两件独立的事）；不同批次（先后两次发起）**不合并**。
//
// 这些护栏放在 GUI 侧，是因为它们要跨**三个工程**校验（控制器 / 扫描节点 / AiAgent），
// 而 Go 单测只能覆盖自己那个模块：`ScanBatch` 从端上一路透传到控制器这一步，
// 只有源码级护栏才拦得住 —— 漏了它**编译完全通过**，日志却按错误的口径归组（不易察觉）。

const taskLogPullGo = resolve(repoRoot, 'TestSecController/dispatch/TaskLogPull.go')
const scanClientTaskLogReport = resolve(repoRoot, 'TestSecScanClient/confType/TaskLogReport.go')
const aiAgentTaskLogReport = resolve(repoRoot, 'TestSecScanAiAgent/confType/TaskLogReport.go')

test('协议：TaskLogPullResult 必须带 ScanBatch（否则控制器无从区分"同一时间窗口"）', () => {
  const src = stripComments(read(nodelogTypes))
  assert.match(src, /ScanBatch\s+string\s+`json:"ScanBatch,omitempty"`/,
    'TaskLogPullResult 必须有 ScanBatch 字段（json tag 必须与主动上报路径一致）')
})

test('回归：扫描节点与 AiAgent 的拉取应答都必须回填 ScanBatch（漏了编译也通过）', () => {
  for (const [name, p] of [
    ['扫描节点', scanClientTaskLogReport],
    ['AiAgent', aiAgentTaskLogReport],
  ] as const) {
    const src = stripComments(read(p))
    const body = (src.match(/func .*TaskLogPull[\s\S]*?\n\}/) ?? [''])[0]
    assert.ok(body, `${name} 未能定位 TaskLogPull`)
    assert.match(body, /res\.ScanBatch\s*=\s*st\.ScanBatch/,
      `${name} 的 TaskLogPull 必须把运行态的 ScanBatch 回填进应答（与主动上报同源）`)
  }
})

test('回归：控制器两条路径（已上报 / 主动拉取）都要透传 ScanBatch', () => {
  const src = stripComments(read(taskLogPullGo))

  // ① 已上报路径（读 .json 元信息）
  assert.match(src, /ScanBatch:\s*meta\.ScanBatch/,
    'collectReportedTaskLogSources 必须从 TaskLogMeta 取 ScanBatch')

  // ② 主动拉取路径 —— 这条最容易漏：两条路径都进同一个合并函数，
  //    只补一条会让"任务还在跑时下载"的日志按 runKey 兜底归组，批次信息静默丢失。
  assert.match(src, /ScanBatch:\s*o\.res\.ScanBatch/,
    'pullTaskLogFromEnds 必须把拉取应答里的 ScanBatch 透传进 taskLogSource')
})

test('回归：分组必须按端类隔离（scan 与 aiagent 永不合并）', () => {
  const src = stripComments(read(taskLogPullGo))

  assert.match(src, /func \(s taskLogSource\) IsScanEnd\(\) bool/,
    '必须有 IsScanEnd 判定端类')
  assert.match(src, /func \(s taskLogSource\) groupKey\(\) string/,
    '必须有 groupKey 产出分组键')
  assert.match(src, /func GroupTaskLogSources\(/,
    '必须有 GroupTaskLogSources 做分组')

  const body = (src.match(/func \(s taskLogSource\) groupKey\(\) string[\s\S]*?\n\}/) ?? [''])[0]
  // 分组键必须以**端类前缀**开头：去掉这个前缀，AI 与扫描节点的同批次日志会并到一起
  assert.match(body, /scope\s*:=\s*"scan"/,
    'groupKey 的默认端类作用域应为 scan，非扫描端必须换成 aiagent（否则两类日志被合并）')
  assert.match(body, /!s\.IsScanEnd\(\)/,
    'groupKey 必须用 IsScanEnd 区分端类')
  assert.match(body, /scope\s*\+\s*"\|batch:"/,
    '分组键必须带端类前缀 + 批次（scope+"|batch:"），仅用批次会跨端类撞键')
})

test('回归：组内合并仍要保留每一个来源（多节点分布扫描一份都不能丢）', () => {
  const src = stripComments(read(taskLogPullGo))
  const body = (src.match(/func MergeTaskLogSources[\s\S]*?\n\}/) ?? [''])[0]
  assert.ok(body, '未能定位 MergeTaskLogSources')
  // 表头取 sorted[0].End 写组说明 —— 空切片会越界 panic（已修，见 TestMergeTaskLogSourcesEmpty）
  assert.match(body, /if\s+len\(sorted\)\s*>\s*0\s*\{/,
    '写组说明前必须判 len(sorted)>0，否则空来源会 panic（index out of range）')
})

test('回归：zip 必须按组产出多文件，不能"全部合成一个文件"', () => {
  const src = stripComments(read(taskLogPullGo))
  const body = (src.match(/func buildTaskLogCollect[\s\S]*?\n\}/) ?? [''])[0]
  assert.ok(body, '未能定位 buildTaskLogCollect')

  assert.match(body, /GroupTaskLogSources\(sources\)/,
    '必须先分组再合并')
  assert.match(body, /files\[taskLogGroupFileName\(/,
    '每个分组必须各自产出 zip 内一个文件')
  // 反例：曾经直接把单份 merged 塞进 files（"合并为一个日志文件"）
  assert.doesNotMatch(body, /files\s*=\s*map\[string\]\[\]byte\{[^}]*:\s*merged\}/,
    '不得再写回"全部合并成一个文件"的旧行为')
})

test('回归：AI 与扫描节点的文件必须能一眼分清（文件名含端类）', () => {
  const src = stripComments(read(taskLogPullGo))
  const body = (src.match(/func taskLogGroupFileName[\s\S]*?\n\}/) ?? [''])[0]
  assert.ok(body, '未能定位 taskLogGroupFileName')
  // 命名 `<taskIde>-<端类>[-<窗口>].log`
  assert.match(body, /base\s*:=\s*fmt\.Sprintf\("%s-%s",\s*safeTaskLogFileName\(taskIde\),\s*scope\)/,
    '文件名应形如 <taskIde>-<端类>-<窗口>.log')
  // 撞名必须加序号（否则 zip 里会**少一个文件**，最难发现的丢失）
  assert.match(body, /used\[name\]\+\+/, '同名必须计数去重，不能直接覆盖')
})

// ============================================================================
// ⑤ 任务日志落点（2026-09-23 改）：按任务建目录 + 按批次分文件
// ============================================================================
//
// 需求（用户原话）：
//   · 落点必须是 `log/task/<任务UUID>/<端>-task-<任务id>-<批次>.log`
//     —— "不要把所有任务的日志堆在一个目录里，排查时根本分不清"；
//   · 同一任务**先后两次执行**的日志必须分文件（批次号后缀），而不是追加进同一个文件。
//
// 为什么放 GUI 侧：这两条要**跨两个工程**同时成立（扫描节点 + AiAgent），
// 而 Go 单测只能覆盖自己那一个模块。任何一端漏改**都能编译通过**，症状只是
// "日志落到旧位置"（下载包里路径不对、或新旧批次混在一个文件里），很难当场发现。
//
// 还有一条**顺序**约束必须在两端都钉住：`registerTaskBatch` 必须在投递清空哨兵
// **之前**调用 —— ownerLoop 处理哨兵时按"当前登记的批次"解析文件路径，
// 顺序反了会**清错文件**（清掉上一批次的、把本轮要写的留下）。

const scanClientLog = resolve(repoRoot, 'TestSecScanClient/confType/Log.go')
const aiAgentLogFile = resolve(repoRoot, 'TestSecScanAiAgent/confType/ailogfile.go')
// 注：scanClientTaskLogReport / aiAgentTaskLogReport 已在第 ④ 节声明（同为跨工程校验目标）

/** 取某个函数的函数体（按大括号配平；Go 代码里字符串不含裸 `}`，够用） */
function goFuncBody(src: string, sig: string): string {
  const at = src.indexOf(sig)
  assert.ok(at >= 0, `未能定位 ${sig}`)
  const open = src.indexOf('{', at)
  assert.ok(open >= 0, `${sig} 未找到函数体`)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    const ch = src[i]
    if (ch === '{') depth++
    else if (ch === '}') {
      depth--
      if (depth === 0) return src.slice(open, i + 1)
    }
  }
  return assert.fail(`${sig} 函数体没有闭合`)
}

test('落点：两端任务日志目录必须带任务号（log/task/<任务号>/，不得平铺）', () => {
  for (const [name, p, dirFn] of [
    ['扫描节点', scanClientLog, 'func taskLogDir(taskID string) string'],
    ['AiAgent', aiAgentLogFile, 'func taskLogDir(taskIde string) string'],
  ] as const) {
    const body = goFuncBody(stripComments(read(p)), dirFn)
    // 必须出现 "task" 这一段目录 + 任务号那一段；两者缺一就退回平铺
    assert.match(body, /"task"/,
      `${name} 的 taskLogDir 必须含 "task" 目录段（log/task/<任务号>/）`)
    assert.match(body, /sanitizeTaskI[dD]e?\(/,
      `${name} 的 taskLogDir 必须把任务号安全化后作为**目录**（防路径穿越）`)
  }
})

test('落点：任务日志目录必须先安全化再做 filepath.Join（防路径穿越）', () => {
  for (const [name, p, dirFn] of [
    ['扫描节点', scanClientLog, 'func taskLogDir(taskID string) string'],
    ['AiAgent', aiAgentLogFile, 'func taskLogDir(taskIde string) string'],
  ] as const) {
    const raw = stripComments(read(p))
    const body = goFuncBody(raw, dirFn)
    // 反例：filepath.Join(..., "task", taskID) —— 任务号来自控制器下发，未安全化时
    // 传 "../../etc" 就能把日志写到日志根目录之外
    assert.doesNotMatch(body, /Join\([^)]*,\s*taskIde?\s*\)/,
      `${name} 不得把原始任务号直接 Join 进路径 —— 必须经 sanitizeTaskIde/sanitizeTaskID`)
    assert.match(body, /sanitizeTaskI[dD]e?\(/,
      `${name} 的目录名必须来自安全化函数`)
  }
})

test('落点：文件名必须带批次后缀（同一任务两轮执行的日志不得混进一个文件）', () => {
  // 两端的路径构造函数都要：base 名 = <端tag>-task-<任务号>，且**批次非空时**追加 `-<批次>`
  for (const [name, p, pathFn] of [
    ['扫描节点', scanClientLog, 'func TaskLogPath(taskID string) string'],
    ['AiAgent', aiAgentLogFile, 'func taskLogFilePath(taskIde string) string'],
  ] as const) {
    const raw = stripComments(read(p))
    const body = goFuncBody(raw, pathFn)
    assert.match(body, /fmt\.Sprintf\("%s-task-%s"/,
      `${name} 文件名骨架应为 <端tag>-task-<任务号>`)
    // 批次分支：`if b := TaskBatchOf(x); b != "" { name += "-" + sanitize(b) }`
    assert.match(body, /TaskBatchOf\(/,
      `${name} 必须查表取当前批次（写入调用点只传任务号，批次只能在日志模块内部查）`)
    assert.match(body, /name\s*\+=\s*"-"\s*\+/,
      `${name} 批次非空时必须给文件名追加批次段（否则两轮执行混写同一个文件）`)
    // 批次段同样要安全化
    assert.match(body, /sanitizeTaskI[dD]e?\(b\)/,
      `${name} 批次号也必须安全化后再进文件名`)
  }
})

test('顺序：registerTaskBatch 必须在投递清空哨兵**之前**（顺序反了会清错文件）', () => {
  for (const [name, p, fnSig] of [
    ['扫描节点', scanClientLog, 'func ResetTaskLog(taskID, scanBatch string)'],
    ['AiAgent', aiAgentLogFile, 'func ResetTaskLog(taskIde, scanBatch string)'],
  ] as const) {
    const body = goFuncBody(stripComments(read(p)), fnSig)
    const regAt = body.indexOf('registerTaskBatch(')
    assert.ok(regAt >= 0, `${name} 的 ResetTaskLog 必须调用 registerTaskBatch 登记本轮批次`)

    // 清空动作的投递点：扫描节点投 resetSentinel，AiAgent 投 logEvent{resetTask: …}
    const sentinelAt = Math.max(
      body.indexOf('resetSentinel'),
      body.indexOf('resetTask:'),
    )
    assert.ok(sentinelAt >= 0, `${name} 的 ResetTaskLog 未能定位清空投递点`)
    assert.ok(regAt < sentinelAt,
      `${name}：registerTaskBatch 必须出现在投递清空哨兵之前 —— ` +
      'ownerLoop 处理哨兵时按"当前登记的批次"解析路径，晚登记会清错文件（清掉上一批次）')
  }
})

test('签名：两端 ResetTaskLog / TaskRunBegin 都必须收 scanBatch（否则批次传不到日志模块）', () => {
  // ResetTaskLog 双参签名
  assert.match(read(scanClientLog), /func ResetTaskLog\(taskID,\s*scanBatch string\)/,
    '扫描节点 ResetTaskLog 必须是 (taskID, scanBatch string)')
  assert.match(read(aiAgentLogFile), /func ResetTaskLog\(taskIde,\s*scanBatch string\)/,
    'AiAgent ResetTaskLog 必须是 (taskIde, scanBatch string)')

  // TaskRunBegin 必须带着 scanBatch 转调 ResetTaskLog —— 它是控制器下发批次的**唯一入口**
  for (const [name, p, runSig] of [
    ['扫描节点', scanClientTaskLogReport, 'func TaskRunBegin('],
    ['AiAgent', aiAgentTaskLogReport, 'func TaskRunBegin('],
  ] as const) {
    const raw = stripComments(read(p))
    const runBody = goFuncBody(raw, runSig)
    assert.match(runSig === '' ? '' : raw.slice(raw.indexOf(runSig), raw.indexOf(runSig) + 120),
      /scanBatch\s+string/,
      `${name} TaskRunBegin 形参表必须含 scanBatch string`)
    assert.match(runBody, /ResetTaskLog\(taskIde,\s*scanBatch\)/,
      `${name} TaskRunBegin 必须以 scanBatch 调 ResetTaskLog（漏了批次就永远不落进文件名）`)
  }
})

test('清理：新一轮开始必须清掉非当前批次文件 + 旧布局残留', () => {
  // 扫描节点：cleanupTaskLogFiles；AiAgent：cleanupAiTaskLogFiles
  for (const [name, p, fnSig] of [
    ['扫描节点', scanClientLog, 'func cleanupTaskLogFiles(taskID string)'],
    ['AiAgent', aiAgentLogFile, 'func cleanupAiTaskLogFiles(taskIde string)'],
  ] as const) {
    const body = goFuncBody(stripComments(read(p)), fnSig)
    // 只保留当前批次那个文件名（按 Basename 比对，不能按目录整体删除 —— 同目录下可能
    // 还有其它端的文件，见"四端可能同目录部署"）
    assert.match(body, /keep\s*:=\s*filepath\.Base\(/,
      `${name} 必须算出"当前批次的文件名"作为保留项`)
    assert.match(body, /e\.Name\(\)\s*==\s*keep/,
      `${name} 必须按文件名比对保留项（不能整目录清空）`)
    // 旧布局残留：2026-09-23 之前平铺在 log/<端>/ 或 log/ 下的那一批，必须顺手删掉，
    // 否则用户会同时看到新旧两份日志、分不清哪份是本轮的
    assert.match(body, /os\.Remove\(filepath\.Join\(/,
      `${name} 必须删除旧布局残留文件`)
    assert.match(body, /-task-%s\.log/,
      `${name} 删除旧布局残留时文件名骨架须为 <端tag>-task-<任务号>.log`)
  }
})

// ============================================================================
// ⑥ 日志页下载的实时补拉（2026-09-23 补：包里不得缺"仍在跑"的那一端）
// ============================================================================
//
// 事故：用户从「日志」页下载任务日志包，包里只有扫描节点那份、**缺 AiAgent**。
// 窗口期：扫描节点先扫完先上报，AiAgent 还在跑（尚未上报）——此时"控制器本地已上报副本"
// 里天然没有 AiAgent，而下载又只打包本地副本，于是缺失。
// 修法：DownloadTaskLogs 在打包本地副本之后，对"选中批次行缺某端类型"的在线端**主动拉取**
// 实时日志一并进包（pullLiveTaskLogsForDownload）。

test('回归：DownloadTaskLogs 必须调用实时补拉（且在任何"无数据"短路**之前**）', () => {
  const src = stripComments(read(nodeLogCollect))
  const body = goFuncBody(src, 'func DownloadTaskLogs(keys []string) nodelog.ZipResult')
  assert.ok(body.includes('pullLiveTaskLogsForDownload('),
    'DownloadTaskLogs 必须调用 pullLiveTaskLogsForDownload —— 否则"先上报端 + 后跑端"窗口期里包必缺后跑端')

  // 调用点必须在"没有条目就直接返回"的短路之前：写在后面等于永不执行
  const callAt = body.indexOf('pullLiveTaskLogsForDownload(')
  const emptyAt = body.indexOf('len(entries) == 0')
  assert.ok(emptyAt >= 0, '未定位 entries 空判（如果实现改为其它短路口，请同步更新本护栏）')
  assert.ok(callAt < emptyAt,
    '实时补拉必须在 len(entries)==0 短路**之前**调用 —— 否则"本地零条目"时（正是最需要补拉的场景）直接返回了')
})

test('去重：reportedNodes 键必须含批次段（task|batch|End@Node）', () => {
  const src = stripComments(read(nodeLogCollect))
  const body = goFuncBody(src, 'func DownloadTaskLogs(keys []string) nodelog.ZipResult')
  // 批次限定是双向的：
  //   · 少批次段 → 同一端上一轮已上报，现在跑新一轮时会被旧记录**误伤**（该补的不补）
  //   · 无批次限定 → 同批次已上报的端被重复打包（AiAgent 拉取接口任务结束后仍返回日志）
  assert.match(body, /reportedNodes\[\s*taskIde\s*\+\s*"\|"\s*\+\s*batch\s*\+\s*"\|"\s*\+\s*meta\.End\s*\+\s*"@"\s*\+\s*meta\.Node\s*\]\s*=\s*true/,
    'reportedNodes 的键必须是 <任务>|<批次>|<端>@<节点> —— 缺批次段会误伤新一轮的实时补拉')
})

test('匹配：实时拉取的批次必须与选中键**精确相等**（否则会把别的批次打进本行）', () => {
  const src = stripComments(read(taskLogPullGo))

  // ① 键结构体必须保留**原始键串**：rowEnds 以原始键为索引，重拼会因斜杠方向/空白差异对不上
  const keyBody = goFuncBody(src, 'type taskLogKeyInfo struct')
  assert.match(keyBody, /key\s+string/,
    'taskLogKeyInfo 必须保留原始 key 串（rowEnds 查表要用它，重拼会对不上）')
  assert.match(keyBody, /batch\s+string/,
    'taskLogKeyInfo 必须解析出 batch 段')

  // ② 精确匹配：拉回来的 ScanBatch 非空时必须与之相等才算命中
  const matchBody = goFuncBody(src, 'func matchLivePullKey(scanBatch string, keys []taskLogKeyInfo) *taskLogKeyInfo')
  assert.match(matchBody, /if\s+k\.batch\s*==\s*scanBatch\s*\{\s*return\s+k\s*\}/,
    'matchLivePullKey 必须精确匹配 k.batch == scanBatch 才命中 —— 否则对端在跑用户没勾的更新一轮时，' +
    '会把那一轮的日志塞进所勾批次的行里（内容与标签不符）')

  // ③ 未命中必须返回 nil（对端在跑用户未勾选的更新一轮），不得"兜底随便挑一个"。
  //    实现形态：`var best *taskLogKeyInfo` + 末尾 `return best` —— 精确匹配分支 `continue` 掉
  //    之后 best 始终为 nil，返回的就是 nil。断言要钉的是"没有兜底分支"。
  const hasFallbackPick = /(?:^|\n)\s*(?:best|k)\s*=\s*&?keys\[/m.test(matchBody)
  assert.ok(!hasFallbackPick,
    'matchLivePullKey 不得有"匹配不上就随便挑一个键"的兜底赋值 —— ' +
    '对端在跑用户未勾选的更新一轮时必须返回 nil，否则会把那一轮的日志塞进所勾批次的行里')
  assert.match(matchBody, /(?:return\s+best|return\s+nil)/,
    'matchLivePullKey 的出口必须是 best（无批次时可能为 nil）或显式 nil')
})

test('命名：实时补拉条目必须是 <端>-live-<节点>.log，且写进所匹配的选中键目录', () => {
  const src = stripComments(read(taskLogPullGo))
  const body = goFuncBody(src, 'func pullLiveTaskLogsForDownload(entries map[string][]byte, picked []string,')
  // "live" 一眼可辨这是"下载时刻的实时快照"，与端上上报的原件（按 runKey 命名）同目录并存不冲突
  assert.match(body, /"-live-"/,
    '实时补拉的文件名必须含 -live-（与上报原件区分，排查时能看出是下载时刻的快照）')
  assert.match(body, /entryKey\s*:=\s*ki\.date\s*\+\s*"\/"\s*\+\s*ki\.taskIde\s*\+\s*"\/"/,
    '实时补拉条目必须写进**所匹配选中键**的 <日期>/<任务号>/ 目录（不能写进对端上报的批次目录）')
  // 文件名同样要安全化（节点 UUID/端名来自网络应答，按不可信处理）
  assert.match(body, /safeTaskLogFileName\(/,
    '实时补拉的文件名必须经 safeTaskLogFileName 安全化')
})

// ============================================================================
// ⑦ 传输上限跨语言镜像：8MB → 200MB（2026-09-23 用户明确"至少 200mb"）
// ============================================================================
//
// 事故：GUI 当天日志 24.8MB，超 8MB 被**静默跳过**（记录在 Skipped 里，界面上不显眼），
// 用户下载的包里就是缺 GUI 日志 —— 而且"下载成功"了，极具误导性。
//
// 上限定义在 Go 侧（TestSecTcpSec/nodelog/types.go，四端共用），GUI 侧另有一份 TS 镜像常量。
// 两侧**跨语言**，编译器不管；改了 Go 忘改 TS（或反之）不会有任何报错，
// 只会表现为"某端又被静默跳过"。本护栏把两者钉在一起。

test('镜像：GUI 侧上限必须与 Go 侧同为 200MB（改一侧忘另一侧不会报错）', () => {
  const go = read(nodelogTypes)
  const ts = read(resolve(guiRoot, 'electron/eleMain/nodeLog.ts'))

  // Go 侧：200 << 20 == 209715200
  const EXPECTED = 200 * 1024 * 1024
  assert.match(go, /MaxFileBytes\s*=\s*200\s*<<\s*20/,
    `Go 侧 nodelog.MaxFileBytes 应为 200 << 20（= ${EXPECTED}）`)
  assert.match(go, /MaxBatchBytes\s*=\s*200\s*<<\s*20/,
    `Go 侧 nodelog.MaxBatchBytes 应为 200 << 20（= ${EXPECTED}）`)

  // TS 侧：200 * 1024 * 1024 —— 与 Go 的 200 << 20 数值等价
  assert.match(ts, /MAX_FILE_BYTES\s*=\s*200\s*\*\s*1024\s*\*\s*1024/,
    `GUI 侧 MAX_FILE_BYTES 应为 200 * 1024 * 1024（= ${EXPECTED}，与 Go 的 200 << 20 等价）`)
  assert.match(ts, /MAX_BATCH_BYTES\s*=\s*200\s*\*\s*1024\s*\*\s*1024/,
    `GUI 侧 MAX_BATCH_BYTES 应为 200 * 1024 * 1024（= ${EXPECTED}）`)
})

test('镜像：四端的体积保护都在用 Go 侧常量（不得各写各的魔数）', () => {
  const consumers = [
    resolve(repoRoot, 'TestSecScanClient/scanFun/NodeLog.go'),
    resolve(repoRoot, 'TestSecScanAiAgent/aiFun/NodeLog.go'),
  ]
  for (const p of consumers) {
    const src = stripComments(read(p))
    assert.match(src, /nodelog\.MaxFileBytes/,
      `${p} 必须用 nodelog.MaxFileBytes 判定单文件上限（写死 8388608 这类魔数会与 Go 侧脱钩）`)
    assert.match(src, /nodelog\.MaxBatchBytes/,
      `${p} 必须用 nodelog.MaxBatchBytes 判定单次总量上限`)
    // 超限只记录+跳过（不阻断整批），但必须能被上层看到，不能完全静默
    assert.match(src, /Skipped/,
      `${p} 超限文件必须记进 Skipped（GUI 侧据此提示"有文件未收齐"）`)
  }
})
