/**
 * passiveListenPortAndProxy.test.ts —— 被动监听的「端口不被覆盖」+「系统代理只提示不代填」护栏
 *
 * ① 端口不被覆盖（2026-10-15，用户报障原话）：
 *    「gui项目>新建Web任务>任务设置>被动流量端口监听设置 点击启动，用户设置的启动监听端口是
 *      8899, 但是启动后这个 扫描节点端口显示里面会变为 8891」
 *    ⇒ 根因：控制器对这两个端口**没有默认值**，GUI 注册 / 节点上线时推来的 NewWebTaskConfig
 *      里 `ScanNodeMitmProxyPort` 是空串；`webScanTaskDefConf` 直接 `Object.assign` 用空串
 *      **覆盖用户已填值**，随后兜底写成 `8891`。
 *
 * ② 系统代理只提示、**不代填**（2026-10-15 先做了"探测 + 自动填入 + 提示"；
 *    2026-10-17 用户明确要求**取消自动填入，只保留提示**，例外见下）：
 *    「这个需要取消改为这种提示 …… 但是如果用户设置的系统代理或者环境变量的代理是 mitm 代理的
 *      端口，也就是被动流量端口监听设置里面的端口的时候不提示，因为用户肯定要设置系统的代理为
 *      当前 mitm 的代理端口才能进行抓包」
 *    「否则自动填入代理用户以为是 bug 还会导致用户本来已经设置了系统代理是我的程序 mitm 的
 *      ip 和端口的时候会导致回环的问题」
 *    ⇒ 「被动流量代理设置」是用户意图的唯一表达，节点探测到的系统代理不得代填（回环 + 像 bug）；
 *      命中本 MITM 监听端口时连提示都不给（那是抓包的正常前提）。
 *
 * 为什么必须是源码级断言：这两个都是"改错了**没有任何报错**"的静默缺陷——
 *   ① 端口被空串覆盖后界面只是"悄悄变回默认值"，不报错；
 *   ② 系统代理代填/漏提示都不会报错，只有用户行为异常时才发现。
 * 所以把约定钉死在源码里（与本仓库既有 xxxWiring.test.ts 同一做法）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = () => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => readFileSync(join(root(), rel), 'utf8')
const newWebTask = (): string => read('src/components/NewWebTask.vue')
const lang = (code: string): any => JSON.parse(read(`GuiConfig/language/${code}.json`))

/** 取函数体（从 `signature` 起、到同名缩进层级的 `\n}` 止）。 */
function bodyOf(src: string, signature: string): string {
  const i = src.indexOf(signature)
  assert.ok(i >= 0, `找不到函数：${signature}`)
  const j = src.indexOf('\n}', i)
  assert.ok(j > i, `找不到函数结束：${signature}`)
  return src.slice(i, j + 2)
}

// 按键路径取语言值（点分）
function langGet(code: string, path: string): string | undefined {
  const d = lang(code)
  let cur: any = d
  for (const seg of path.split('.')) {
    if (!cur || typeof cur !== 'object') return undefined
    cur = cur[seg]
  }
  return typeof cur === 'string' ? cur : undefined
}

// ============================================================
// ① 端口字段必须"空值不覆盖"
// ============================================================

test('webScanTaskDefConf：端口字段必须先删空串键、再 assign，禁止直接 Object.assign 后判断非空', () => {
  const fn = bodyOf(newWebTask(), 'function webScanTaskDefConf(')
  // 核心约定 1：先识别"回包为空"的端口键并从回包对象里删除（否则 Object.assign 会覆盖本地值）
  assert.ok(
      /const portFields\s*=\s*\[[^\]]*'ScanNodeMitmProxyPort'[^\]]*'ControllerProxyListenPort'/.test(fn),
      'webScanTaskDefConf 必须显式声明受保护的端口字段清单（ScanNodeMitmProxyPort / ControllerProxyListenPort）')
  assert.ok(
      /delete\s+\(parsed as Record<string, unknown>\)\[f\]/.test(fn),
      'webScanTaskDefConf 必须在 assign 前把"回包为空"的端口键从 parsed 里删除')
  // 核心约定 2：assign 之后，本地有值则保留；只有本地也空才落默认
  assert.ok(
      /'8891'/.test(fn) && /'8899'/.test(fn),
      'webScanTaskDefConf 的默认端口必须是 8891（节点）/ 8899（控制器）')
  // 负向：不允许再出现"assign 后无条件判空即写 8891"的老写法
  assert.ok(
      !/Object\.assign\(webTaskConf, parsed\)\s*if\s*\(\s*!webTaskConf\.ScanNodeMitmProxyPort\s*\)\s*\{/.test(fn),
      'webScanTaskDefConf 不得保留"Object.assign 之后无条件把空端口写成 8891"的老写法')
})

test('WebTaskSetDataJson：三个代理/端口字段必须走"非空才写"，禁止 `?? 默认值` 吃空串', () => {
  const fn = bodyOf(newWebTask(), 'function WebTaskSetDataJson(')
  assert.ok(
      /assignNonEmptyStr\(/.test(fn),
      'WebTaskSetDataJson 必须用 assignNonEmptyStr 统一"非空才写"口径')
  for (const f of ['CaptureDownProxyAddress', 'SecTestProxyAddress', 'ScanNodeMitmProxyPort']) {
    assert.ok(
        new RegExp(`assignNonEmptyStr\\('${f}'`).test(fn),
        `WebTaskSetDataJson 里 ${f} 必须走 assignNonEmptyStr（空串不得覆盖本地值）`)
  }
  // 负向：这三个字段不得再有 `= (jsonData.X as string) ?? '...'` 直赋
  assert.ok(
      !/webTaskConf\.ScanNodeMitmProxyPort\s*=\s*\(jsonData\.ScanNodeMitmProxyPort/.test(fn),
      'ScanNodeMitmProxyPort 不得再直赋（`?? 默认值` 挡不住空串）')
})

// ============================================================
// ② 系统代理：回包携带 → GUI **只提示**（不得代填），命中本 MITM 端口时不提示
// ============================================================

test('GUI：start-listening 成功分支必须消费 SystemProxy 并走 applySystemProxyNotice', () => {
  const fn = bodyOf(newWebTask(), 'function webScanTaskStartListen(')
  assert.ok(/applySystemProxyNotice\(msg\)/.test(fn),
      '成功分支必须调用 applySystemProxyNotice(msg) 处理系统代理回包')
})

test('GUI：applySystemProxyNotice 只提示，禁止把探测到的系统代理写进「被动流量代理设置」', () => {
  const notice = bodyOf(newWebTask(), 'function applySystemProxyNotice(')
  // ★ 核心负向约定（2026-10-17）：不得再代填 —— 代填 = 替用户做决定，且系统代理本就是本 MITM
  //   ip:端口时会把下游代理指向自己（回环）。
  assert.ok(
      !/webTaskConf\.CaptureDownProxyAddress\s*=/.test(notice),
      'applySystemProxyNotice 不得写 webTaskConf.CaptureDownProxyAddress（用户 2026-10-17 要求取消自动填入）')
  assert.ok(!/AutoFilled/.test(notice),
      'applySystemProxyNotice 不得再依赖已删除的 AutoFilled 字段（节点侧不再代填）')
  // 命中本 MITM 监听端口 ⇒ 连提示都不给（抓包的正常前提）
  assert.ok(/sp\.IsSelfMitm\s*===\s*true/.test(notice),
      'applySystemProxyNotice 必须在 IsSelfMitm===true 时直接返回、不提示')
  // 提示用语言键，且同时走 $alert 与状态栏 Log 通道
  assert.ok(/NewWebTask\.SystemProxyTipTitle/.test(notice) && /NewWebTask\.SystemProxyTip/.test(notice),
      'applySystemProxyNotice 必须使用 NewWebTask.SystemProxyTipTitle / SystemProxyTip 两个文案键')
  // 弹窗级别：原先钉死 $alert.info；实现已改为 $alert.warning（带 30s 停留，"警告用户下游可能
  // 走系统代理出口"语义更贴切）。这条护栏守的是"有没有提示"，不限定级别。
  assert.ok(/\$alert\.(info|warning)\(/.test(notice), 'applySystemProxyNotice 必须弹出提示（$alert.info/warning）')
  assert.ok(/Log\(t\('NewWebTask\.SystemProxyTipTitle'\)/.test(notice),
      'applySystemProxyNotice 必须同时写入状态栏日志通道（Log）')
  // 只认 Detected===true，不得对未探测到的情况误报
  assert.ok(/sp\.Detected\s*!==\s*true/.test(notice),
      'applySystemProxyNotice 必须在 SystemProxy 缺失或 Detected!==true 时直接返回')
  // 来源标签不得内联中文字面量（GuiConfig 语言包才是唯一文案来源，见 AGENTS.md 四端语言包）
  assert.ok(!/[\u4e00-\u9fff]/.test(notice.replace(/\/\/[^\n]*/g, '').replace(/\/\*[\s\S]*?\*\//g, '')),
      'applySystemProxyNotice 代码里不得内联中文展示文案（须走语言键）')
})

test('GUI 语言包：系统代理提示四键在中英两包齐备且 en 无中文', () => {
  const keys = [
    'NewWebTask.SystemProxyTipTitle',
    'NewWebTask.SystemProxyTip',
    'NewWebTask.SystemProxySrcWinReg',
    'NewWebTask.SystemProxySrcSystem',
  ]
  for (const code of ['cn', 'en']) {
    for (const key of keys) {
      const v = langGet(code, key)
      assert.ok(typeof v === 'string' && v.trim() !== '', `${code}.json 缺少 ${key}`)
    }
  }
  const enTip = langGet('en', 'NewWebTask.SystemProxyTip') as string
  assert.ok(!/[\u4e00-\u9fff]/.test(enTip), 'en 的 SystemProxyTip 不得含中文')
  // 占位符必须在（GUI 侧是 {env} / {addr} 形态）
  for (const ph of ['{env}', '{addr}']) {
    assert.ok(enTip.includes(ph), `en 的 SystemProxyTip 缺少占位符 ${ph}`)
    assert.ok((langGet('cn', 'NewWebTask.SystemProxyTip') as string).includes(ph),
        `cn 的 SystemProxyTip 缺少占位符 ${ph}`)
  }
  // 文案要点：必须点到"下游可能走这个代理出口"（用户的原始诉求）
  assert.ok(/出口/.test(langGet('cn', 'NewWebTask.SystemProxyTip') as string),
      'cn 的 SystemProxyTip 必须说明"下游代理可能会走这个代理出口"')
  assert.ok(/proxy/i.test(enTip) && /exit|out/i.test(enTip),
      'en 的 SystemProxyTip 必须说明 downstream may exit through this proxy')
})
