// 「下载任务扫描日志 (ZIP)」跨端字段名护栏（2026-09-23）
//
// 事故背景（用户报："gui项目>任务列表 下载任务扫描日志 还是一直显示在下载中"）：
//   GUI `TaskList.vue` 读回包字段用 `data?.taskIde` / `data?.data` / `data?.fileName`（小写开头），
//   而 Go 侧 `nodelog.TaskLogCollectResult` 的 json tag 是 `TaskIde` / `Data` / `FileName`（大写开头）。
//   `tcpBus.parseData` 只做 JSON.parse、不改键名 → `taskIde` 恒为空串 →
//   守卫 `taskIde !== downloadingTaskLog.value` 恒成立 → 回包被判"错配"丢弃 →
//   `finishDownloadTaskLog` 永不执行 → 菜单项**永久置灰"下载中"**（180s 超时也不触发，
//   因为定时器在回包到达时并未被清理，但守卫提前 return 使它形同虚设）。
//   控制台指纹：`忽略任务日志回包: 回包 task= 当前下载中=t-80aad18f`（`task=` 后为空）。
//
// 本测试钉住"跨端字段名必须对齐 Go 结构体的 json tag"，防止任何一侧单方面改名。

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'

const here = dirname(fileURLToPath(import.meta.url))
const guiRoot = resolve(here, '..')
const repoRoot = resolve(guiRoot, '..')

const read = (p: string): string => readFileSync(p, 'utf8')

const taskListVue = resolve(guiRoot, 'src/components/TaskList.vue')
const goTypes = resolve(repoRoot, 'TestSecTcpSec/nodelog/types.go')

// Go 结构体字段名 → json tag 映射（只取本测试关心的）
function goJsonTags(structName: string): Record<string, string> {
  const src = read(goTypes)
  const m = src.match(new RegExp(`type\\s+${structName}\\s+struct\\s*\\{([\\s\\S]*?)\\n\\}`))
  assert.ok(m, `未能定位 Go 结构体 ${structName}`)
  const out: Record<string, string> = {}
  const re = /([A-Za-z_][A-Za-z0-9_]*)\s+[^\s`]+(?:\s+`json:"([^",]+))/g
  let hit: RegExpExecArray | null
  while ((hit = re.exec(m![1])) !== null) out[hit[1]] = hit[2]
  return out
}

test('前提：Go 侧 TaskLogCollectResult 的 json tag 形态未被改动', () => {
  const tags = goJsonTags('TaskLogCollectResult')
  // 这些是权威契约，GUI 必须照此读取
  assert.equal(tags.TaskIde, 'TaskIde', 'TaskIde 的 json tag 应为 PascalCase')
  assert.equal(tags.Data, 'Data', 'Data 的 json tag 应为 PascalCase')
  assert.equal(tags.FileName, 'FileName', 'FileName 的 json tag 应为 PascalCase')
  assert.equal(tags.Success, 'success', 'Success 的 json tag 为小写 success')
  assert.equal(tags.Error, 'error', 'Error 的 json tag 为小写 error')
})

test('回归：GUI 不得再用"小写开头"读 TaskIde/Data/FileName（正是卡"下载中"的原因）', () => {
  const src = read(taskListVue)
  // 取出 finishCollectTaskLog 函数体（到下一个顶层函数声明为止）
  const m = src.match(/async function finishCollectTaskLog\([\s\S]*?\n\}/)
  assert.ok(m, '未能定位 finishCollectTaskLog')
  const body = m![0]

  // 不允许"只读小写"形态：`data?.taskIde` 单独出现（不带 PascalCase 回退）即为违规
  assert.doesNotMatch(body, /data\?\.taskIde\s*\|\|/,
    'taskIde 必须优先读 PascalCase 的 data?.TaskIde（小写单读会恒为空 → 回包被丢弃）')
  assert.doesNotMatch(body, /data\?\.data\s*\|\|/,
    'Data 必须优先读 PascalCase 的 data?.Data')
  assert.doesNotMatch(body, /data\?\.fileName\s*\|\|/,
    'FileName 必须优先读 PascalCase 的 data?.FileName')
})

test('回归：GUI 必须显式读 PascalCase 字段（与 Go tag 对齐）', () => {
  const src = read(taskListVue)
  const m = src.match(/async function finishCollectTaskLog\([\s\S]*?\n\}/)
  const body = m![0]
  assert.match(body, /data\?\.TaskIde/, '必须读 data?.TaskIde')
  assert.match(body, /data\?\.Data/, '必须读 data?.Data')
})

test('契约：只有 finishDownloadTaskLog 能清置灰状态，且成功/失败路径都必须走到', () => {
  const src = read(taskListVue)
  // 置灰清空只应发生在 finishDownloadTaskLog 内
  const clears = src.match(/downloadingTaskLog\.value\s*=\s*''/g) ?? []
  assert.equal(clears.length, 1, '清空置灰状态应只有一处（finishDownloadTaskLog），否则状态机易分叉')
  // finishCollectTaskLog 的三条出口（错配 return / 失败 / 成功）中，
  // 除"错配"外都必须调用 finishDownloadTaskLog（错配时保留状态等正确回包或超时）
  const body = (src.match(/async function finishCollectTaskLog\([\s\S]*?\n\}/) ?? [''])[0]
  const calls = body.match(/finishDownloadTaskLog\(/g) ?? []
  assert.ok(calls.length >= 3, `finishCollectTaskLog 应在失败/成功/异常三处都收尾，实际 ${calls.length} 处`)
})

test('超时兜底存在：回包丢失时不能让菜单永久卡"下载中"', () => {
  const src = read(taskListVue)
  assert.match(src, /TASK_LOG_DOWNLOAD_TIMEOUT_MS/, '必须有客户端超时兜底常量')
  assert.match(src, /downloadLogTimer\s*=\s*setTimeout/, '必须注册超时定时器')
  // 超时回调里也要收尾（否则只是清定时器，状态还在）
  assert.match(src, /downloadLogTimer\s*=\s*setTimeout\(\(\)\s*=>\s*\{[\s\S]{0,300}?finishDownloadTaskLog\(/,
    '超时回调必须调用 finishDownloadTaskLog 收尾')
})

test('同族可用路径 ScanLog.vue 仍用 PascalCase（作为参照基准）', () => {
  const p = resolve(guiRoot, 'src/components/ScanLog.vue')
  if (!existsSync(p)) return
  const src = read(p)
  assert.match(src, /res\.Data/, 'ScanLog 读 res.Data（PascalCase）——同族路径的既有正确写法')
  assert.match(src, /res\.FileName/, 'ScanLog 读 res.FileName（PascalCase）')
})
