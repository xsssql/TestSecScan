// AI 渗透代理「设置」页持久化护栏（2026-09-23）
//
// 事故背景（用户原话）：
//   "我已经设置这个值 11 但是重启就恢复为 3 了呢"
//   "为什么这个地方 3=1轮，5=2轮，这个地方直接设置轮数，默认是 2 轮，否则很难理解"
//   "需要检测整个设置里面的这些输入框是否还存在重启就恢复默认值的情况"
//
// 根因有两层，本测试把两层都钉住：
//   1) 载入/保存路径对 auditVerifyMaxCalls 做了 1~15 收敛（把合法值与 0 改写回 3）；
//   2) 三个编辑入口（设置 / 提示词组 / 技能库）都持有同一份**可能过期**的快照，
//      用整份 SaveAiAgentConfig 覆盖写盘 → 任一处的写回都会把别处已保存的改动静默回滚；
//      GUI 每次启动重新拉配置，用户就感知为"重启后恢复默认值"。
//
// 因此本测试断言：
//   A. 三处保存入口一律走**按字段增量**的 saveAiConfigPatch，不再走整份 saveAiConfig；
//   B. 设置页载入路径不得再有 Math.min(15 / (!avc || avc < 1) 这类收敛式兜底；
//   C. 轮数/调用次数缺省判定必须是"三态"（undefined/null/''），而非假值判定；
//   D. 界面只暴露 auditPerFindingTurns 一个轮数入口，auditVerifyMaxCalls 不再渲染输入框；
//   E. 控制器侧确实存在 SaveAiAgentConfigPatch 指令与增量写盘实现；
//   F. AiAgent 侧 0/负数 = 不限制（不会被折算成 3 次或 11 次）。

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'

const here = dirname(fileURLToPath(import.meta.url))
const guiRoot = resolve(here, '..')
const repoRoot = resolve(guiRoot, '..')

const read = (p: string): string => readFileSync(p, 'utf8')

const settingsVue = resolve(guiRoot, 'src/components/subcomponent/AiAgent/AiAgentSettings.vue')
const busTs = resolve(guiRoot, 'src/components/subcomponent/AiAgent/aiConfigBus.ts')
const promptTabVue = resolve(guiRoot, 'src/components/subcomponent/AiAgent/PromptGroupTab.vue')
const skillTabVue = resolve(guiRoot, 'src/components/subcomponent/AiAgent/SkillLibTab.vue')

const ctlServiceGo = resolve(repoRoot, 'TestSecController/service/AiConfig.go')
const ctlDispatchGo = resolve(repoRoot, 'TestSecController/dispatch/AiAgent.go')
const ctlRouteGo = resolve(repoRoot, 'TestSecController/dispatch/TcpGuiData.go')
const caVerifyPocGo = resolve(repoRoot, 'TestSecScanAiAgent/aiAgent/caVerifyPoc.go')

// 去掉注释后再做形态断言：注释里合法地提到旧写法（用于说明为什么改），
// 若直接把注释算进去会误报。
const stripComments = (src: string): string =>
  src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:])\/\/[^\n]*/g, '$1')
const stripVueHtmlComments = (src: string): string => src.replace(/<!--[\s\S]*?-->/g, '')

test('A1 共享读写工具导出 saveAiConfigPatch（按字段增量写盘）', () => {
  const src = read(busTs)
  assert.match(src, /export\s+function\s+saveAiConfigPatch\s*\(/, '必须导出 saveAiConfigPatch')
  assert.match(src, /SaveAiAgentConfigPatchResult/, '必须订阅增量保存的独立回执指令')
  assert.match(src, /export\s+function\s+aiConfigPatchOf\s*\(/, '必须导出扁平表单→载荷的转换助手')
})

test('A2 三处编辑入口全部改走增量通道，不再整份覆盖', () => {
  const targets: Array<[string, string]> = [
    ['设置页', settingsVue],
    ['提示词组', promptTabVue],
    ['技能库', skillTabVue],
  ]
  for (const [name, path] of targets) {
    const src = read(path)
    assert.match(src, /saveAiConfigPatch/, `${name} 必须调用 saveAiConfigPatch`)
    // 整份保存 saveAiConfig(...) 不应再作为保存入口出现。
    // 先剥掉注释：注释里合法地提到旧写法（用于说明为什么改），只有真调用才算违规。
    const code = stripComments(src)
    const calls = code.match(/(?<![\w.])saveAiConfig\s*\(/g) ?? []
    assert.equal(calls.length, 0, `${name} 不得再调用整份 saveAiConfig()`)
    // 也不得再直接发整份保存指令
    assert.doesNotMatch(code, /['"]SaveAiAgentConfig['"]/, `${name} 不得再直接发整份保存指令`)
  }
})

test('B1 设置页载入路径不得再有 15 上限收敛与假值兜底', () => {
  const code = stripComments(stripVueHtmlComments(read(settingsVue)))
  assert.doesNotMatch(code, /Math\.min\(\s*15/, '必须去掉 auditVerifyMaxCalls 的 15 硬上限收敛')
  assert.doesNotMatch(code, /!\s*avc\s*\|\|\s*avc\s*<\s*1/, '必须去掉 (!avc || avc < 1) 假值兜底（它把 0 和合法值都改写回 3）')
  // 轮数也不得再有"过滤后再 min/max"式的假值兜底
  assert.doesNotMatch(code, /Math\.min\(\s*5\s*,\s*Math\.max\(\s*1\s*,/, '轮数下限不得为 1（0 是合法值 = 不限制）')
})

test('C1 轮数/次数缺省判定用三态（undefined/null/空串），不用假值', () => {
  const src = read(settingsVue)
  // auditPerFindingTurns 载入必须显式三态判定
  assert.match(src, /apfRaw\s*===\s*undefined\s*\|\|\s*apfRaw\s*===\s*null\s*\|\|\s*apfRaw\s*===\s*''/,
    'auditPerFindingTurns 载入必须做三态判定，否则显式 0 会被当成"没填"')
  assert.match(src, /auditPerFindingTurns\s*=\s*Number\.isFinite\(apf\)/, '轮数非数值时才回退默认')
})

test('D1 界面只暴露"单缺陷分析轮数"一个轮数入口', () => {
  const tpl = stripVueHtmlComments(read(settingsVue))
  assert.match(tpl, /v-model\.number="form\.agent\.auditPerFindingTurns"/, '必须保留轮数输入框')
  assert.doesNotMatch(tpl, /v-model\.number="form\.agent\.auditVerifyMaxCalls"/, '不得再渲染调用次数输入框（用户要求去掉这个上限旋钮）')
})

test('B2 全字段：数值型字段不得用"假值判定"兜底', () => {
  const code = stripComments(stripVueHtmlComments(read(settingsVue)))
  // 通用陷阱形态：`if (!form.value.agent.X) form.value.agent.X = 默认`
  // 会把用户显式填的 0（很多数值字段 0 = 不限制/不重试）当成"没填"改写掉。
  //
  // 只约束**数值型**字段：字段名以 Sec / Ms / Count / Limit / Max / Size 等结尾者。
  // 字符串枚举（unattendedPolicy / defaultSandbox / minRank）用假值判定是正确的
  // —— 空串确实表示"未设置"，且它们的合法值里没有 0。
  const numericSuffix = /(Sec|Ms|Count|Limit|Max|Min|Steps|Concurrency|Turns|Calls)$/
  const hits = (code.match(/if\s*\(\s*!\s*form\.value\.agent\.([A-Za-z]+)\s*\)/g) ?? [])
    .filter((m) => {
      const name = m.replace(/.*form\.value\.agent\./, '').replace(/\s*\).*/, '')
      return numericSuffix.test(name) || /(Sec|Count|Limit|Max|Min|Steps|Concurrency|Turns|Calls)$/.test(name)
    })
  assert.equal(hits.length, 0,
    `数值型字段不得用假值判定兜底（会吃掉显式 0），发现：${hits.join(' / ')}`)
  // 反向确认：confirmTimeoutSec 必须走三态判定
  assert.match(code, /confirmTimeoutSec\s*===\s*undefined/, 'confirmTimeoutSec 必须三态判定（旧实现是 !x 假值判定）')
})

test('B3 保存路径不得对数值字段做隐式"变默认"（越界收敛必须有明确语义）', () => {
  const code = stripComments(stripVueHtmlComments(read(settingsVue)))
  // auditVerifyMaxCalls：界面已不渲染，保存时只整数化，**不得有 1~15 收敛**
  assert.doesNotMatch(code, /auditVerifyMaxCalls\s*=[\s\S]{0,120}?Math\.min\(\s*15/, '不得对 auditVerifyMaxCalls 做 15 收敛')
})

test('E1 控制器存在 SaveAiAgentConfigPatch 指令、路由与增量写盘实现', () => {
  const dispatch = read(ctlDispatchGo)
  assert.match(dispatch, /func\s+\(\s*fun\s+\*ScanFunService\s*\)\s+SaveAiAgentConfigPatch\s*\(/,
    '控制器必须实现 SaveAiAgentConfigPatch 处理器（ScanFunService 方法）')
  assert.match(dispatch, /"SaveAiAgentConfigPatchResult"/, '必须回独立的增量保存回执')

  const route = read(ctlRouteGo)
  assert.match(route, /"SaveAiAgentConfigPatch"/, 'TcpGuiData 必须路由 SaveAiAgentConfigPatch')

  const svc = read(ctlServiceGo)
  assert.match(svc, /func\s+SaveAiConfigPatch\s*\(\s*patch\s+map\[string\]json\.RawMessage\s*\)/,
    '必须实现按字段增量写盘（map[string]json.RawMessage）')
  // 只写载荷里出现的键：这是免疫"过期快照回滚"的关键
  assert.match(svc, /decodeAiPatchValue\s*\(/, '必须有按键分派的解码助手')
})

test('F1 AiAgent 侧 0/负数 = 不限制，不被折算成固定次数', () => {
  const code = stripComments(read(caVerifyPocGo))
  assert.match(code, /func\s+newCaCallBudget\s*\(/, '必须保留 newCaCallBudget')
  assert.match(code, /func\s+effectiveAuditCallBudget\s*\(/, '必须有轮数→次数的推导函数')
  // 0/负数直接返回不限制，不得回退到 3
  assert.doesNotMatch(code, /newCaCallBudget\(\s*3\s*\)/, '不得再把空配置回退成 3 次')
  assert.match(code, /perFindingTurns\s*<=\s*0\s*\{[\s\S]{0,80}?return\s+0/, '轮数 <=0 必须表达为"不限制"(0)')
  // 显式配置的调用次数必须原样生效（"设了 11 就是 11"）
  assert.match(code, /configuredCalls\s*>\s*0[\s\S]{0,60}?return\s+configuredCalls/,
    '显式配置的调用次数必须优先且原样生效')
})

test('G1 增量保存指令在三处入口共享同一契约（bus 是唯一出口）', () => {
  const targets = [settingsVue, promptTabVue, skillTabVue]
  for (const p of targets) {
    const src = read(p)
    assert.match(src, /from\s+['"]\.\/aiConfigBus['"]/, `${p} 必须从 aiConfigBus 引入保存通道`)
  }
})

test('H1 相关文件存在性（防止路径漂移导致护栏静默失效）', () => {
  for (const p of [settingsVue, busTs, promptTabVue, skillTabVue, ctlServiceGo, ctlDispatchGo, ctlRouteGo, caVerifyPocGo]) {
    assert.ok(existsSync(p), `护栏目标文件不存在：${p}`)
  }
})
