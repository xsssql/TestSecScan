/**
 * tests/enrollPanelWiring.test.ts —— 「开放注册」面板的接线护栏（2026-11-10 建立）
 *
 * 这一轮加了两件事，都是**静默失效型**的（界面照常渲染、控制台不报错）：
 *   ① 「免注册口令注册」开关：窗口内节点凭 IP+端口注册，默认 10 分钟自动关闭；
 *   ② 状态回显修复：命令行 `TestSecController enroll open --hours 2` 开过窗口后，
 *      GUI 注册上来原本一直显示「已关闭」——挂载时那次查询在未连接时静默失败，
 *      之后再也没有补查；而且口令框当时要求 secret 非空，于是连口令入口都不显示。
 *
 * 每条源码断言都配了负向自检（证明判据真的会红），否则正则一改坏就静默全绿。
 *
 * 运行：node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs \
 *        tests/enrollPanelWiring.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'

const read = (rel: string): string => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vue = read('../src/components/ScanSetting.vue')
const components = read('../electron/eleMain/components/index.ts')
const registerTs = read('../electron/eleMain/components/registerController.ts')
const tcpSecClient = read('../electron/eleMain/TcpSecClient.ts')
const lanCn = JSON.parse(read('../GuiConfig/language/cn.json'))
const lanEn = JSON.parse(read('../GuiConfig/language/en.json'))

/** 取顶层函数体（口径同 singleModeConfigWiring.test.ts：切到下一个顶格 `}` 行） */
function fnBody(src: string, head: string): string {
  const start = src.indexOf(head)
  assert.ok(start >= 0, `找不到 ${head}`)
  const rest = src.slice(start)
  // 收尾可能是 `}` / `})` / `});` / `},`，所以标点要允许一串（`});` 就是两个字符，
  // 只写一个可选符号会匹配不上 —— 这里踩过。
  const end = rest.search(/\n\}[);,]*\s*\n/)
  assert.ok(end > 0, `${head} 的函数体没有找到顶格闭合括号`)
  return rest.slice(0, end + 2)
}

/** 取某个元素的开标签到匹配的结束标签（简易版：按标签名与深度配平） */
function blockOf(src: string, openTag: string): string {
  const start = src.indexOf(openTag)
  assert.ok(start >= 0, `找不到 ${openTag}`)
  const tag = openTag.match(/^<([a-zA-Z0-9-]+)/)![1]
  const re = new RegExp(`<${tag}\\b|</${tag}>`, 'g')
  re.lastIndex = start
  let depth = 0
  for (let m = re.exec(src); m; m = re.exec(src)) {
    depth += m[0].startsWith('</') ? -1 : 1
    if (depth === 0) return src.slice(start, m.index + m[0].length)
  }
  assert.fail(`${openTag} 没有闭合`)
}

test('免注册口令注册开关：位置在「允许新节点注册」之后，且是 10 分钟', () => {
  const switchIdx = vue.indexOf("$t('ScanSetting.Enroll.Switch')")
  const pwdlessIdx = vue.indexOf("$t('ScanSetting.Enroll.PasswordlessSwitch')")
  assert.ok(switchIdx > 0 && pwdlessIdx > 0, '两个开关的标签都要出现在设置页')
  assert.ok(pwdlessIdx > switchIdx, '「免注册口令注册」必须在「允许新节点注册」**后面**（用户指定的位置）')
  assert.ok(/@change="onTogglePasswordless\(\$event\)"/.test(vue), '免口令开关必须绑定 onTogglePasswordless')
  const body = fnBody(vue, 'const onTogglePasswordless = (ev: Event)')
  // 10 分钟是控制器侧的硬上限，界面这里必须是 10（写成 2 小时会被控制器夹回来，
  // 但界面提示与实际不符 = 用户以为能开 2 小时）
  assert.ok(/passwordless:\s*true[\s\S]{0,40}minutes:\s*10/.test(body),
    '开启时必须带 passwordless: true 与 minutes: 10')
  assert.ok(/open:\s*false/.test(body), '关闭免口令开关必须真的关窗口（不能静默切回口令模式）')
  // 负向自检：判据必须能识别"只发 open:true 不带 passwordless"的坏实现
  const bad = 'const data = want ? { open: true, hours: 2 } : { open: false }'
  assert.ok(!/passwordless:\s*true[\s\S]{0,40}minutes:\s*10/.test(bad),
    '护栏自检失败：判据识别不出漏掉 passwordless 的写法')
})

test('两个开关互斥展示（同一个窗口的两种凭据模式）', () => {
  assert.ok(/enrollWindow\.open && !enrollWindow\.passwordless/.test(vue),
    '主开关勾选条件必须是 open && !passwordless（免口令模式下主开关应是关的）')
  assert.ok(/enrollWindow\.open && enrollWindow\.passwordless/.test(vue),
    '免口令开关勾选条件必须是 open && passwordless')
  // 负向自检：只看 open 的写法会把两个开关同时点亮 = 用户以为口令和免口令同时生效
  const bad = ':checked="enrollWindow.open"'
  assert.ok(!/enrollWindow\.open && enrollWindow\.passwordless/.test(bad),
    '护栏自检失败：判据识别不出"只看 open"的写法')
})

test('口令行：窗口打开就显示（不要求 secret 非空），并给「重新生成口令」', () => {
  // 命令行开的窗口，明文只在那个终端里（控制器只存哈希）⇒ secret 恒为空。
  // 旧写法 `v-if="enrollWindow.open && enrollWindow.secret"` 会把整个口令行藏掉，
  // 用户看到"开放中"却找不到任何口令入口 —— 这正是本轮要修的两个症状之一。
  assert.ok(/v-if="enrollWindow\.open && !enrollWindow\.passwordless"/.test(vue),
    '口令行必须在 open && !passwordless 时显示')
  assert.ok(!/enrollWindow\.open && enrollWindow\.secret/.test(vue),
    '不得再用"secret 非空"作为口令行的显示条件')
  const row = blockOf(vue, '<template v-if="enrollWindow.open && !enrollWindow.passwordless">')
  assert.ok(row.includes('enroll-token-input'), '口令行必须包含口令输入框')
  assert.ok(row.includes('TokenOnlyInCli'), 'secret 为空时必须给出"明文只在命令行终端"的说明')
  assert.ok(/@click="rotateEnrollToken\(\)"/.test(row), '口令行必须提供「重新生成口令」按钮')
  // 复制按钮在无明文时必须禁用（否则复制空串，用户以为拿到了口令）
  assert.ok(/:disabled="!enrollWindow\.secret"/.test(row), '无明文时复制按钮必须禁用')
  const rot = fnBody(vue, 'const rotateEnrollToken = (): void')
  assert.ok(/rotate:\s*true/.test(rot), '重新生成口令必须发 rotate: true（否则控制器幂等返回旧口令）')
})

test('状态回显：连上控制器后与切到高级设置时都要补查一次', () => {
  // 根因：组件只在 onMounted 查一次；设置页常"先打开、后连上控制器"，
  // 那次查询落空后开关永远停在默认的"已关闭"（命令行开窗 + GUI 注册的现场就是这么来的）。
  const mounted = fnBody(vue, 'onMounted(() =>')
  assert.ok(mounted.includes('queryEnrollWindow'), '挂载时仍要查一次')
  const status = vue.slice(vue.indexOf('tcpBus.onStatusChange('))
  const connected = status.slice(status.indexOf('if (isConnected)'), status.indexOf('} else {'))
  assert.ok(connected.includes('queryEnrollWindow'),
    'TCP 连上（含注册后的重连）必须补查开放注册窗口')
  // 切 tab 的补查：watch(ScanLogActiveTab) → AdvancedSetting
  assert.ok(/watch\(\s*\(\)\s*=>\s*othSet\.ScanLogActiveTab[\s\S]{0,160}AdvancedSetting[\s\S]{0,80}queryEnrollWindow/.test(vue),
    '切到「高级设置」时必须补查一次窗口状态')
  // 负向自检：判据必须能识别"只在挂载时查一次"的旧实现
  const badMounted = 'onMounted(() => { setTcpOnReceiveGoData() })'
  assert.ok(!badMounted.includes('queryEnrollWindow'), '护栏自检失败：判据识别不出缺失补查的写法')
})

test('回包要读 passwordless 字段（否则免口令窗口显示成"开放注册中"）', () => {
  assert.ok(/enrollWindow\.passwordless = !!w\.passwordless/.test(vue),
    'GetEnrollWindowResult/SetEnrollWindowResult 必须回填 passwordless')
  assert.ok(vue.includes("t('ScanSetting.Enroll.PasswordlessOn')"), '免口令窗口的状态文案必须区分')
  // 负向自检
  const bad = 'enrollWindow.open = !!w.open;'
  assert.ok(!/enrollWindow\.passwordless = !!w\.passwordless/.test(bad), '护栏自检失败：判据失效')
})

test('空口令 = 免口令注册路径（渲染层与主进程都不许提前拒绝）', () => {
  const reg = fnBody(vue, 'async function registerToController')
  assert.ok(/token !== ''/.test(reg),
    'registerToController 只能在"非空但不合格式"时拒绝（空口令要交给控制器判定）')
  assert.ok(!/^\s*if \(!token\.startsWith\('tss1_'\)/m.test(reg),
    '不得在口令为空时直接拒绝（那会让免口令注册永远走不到）')
  const now = fnBody(vue, 'async function applyRunModeNow')
  assert.ok(/token !== ''/.test(now), 'applyRunModeNow 同样要放行空口令')
  // 主进程：applyRuntimeMode 的 token 校验必须是"非空才校验"
  const apply = fnBody(components, 'async function applyRuntimeMode')
  assert.ok(/token !== '' && !isValidEnrollToken\(token\)/.test(apply),
    '主进程必须放行空口令（交给控制器判定），只拦"填了但格式不对"')
  assert.ok(/if \(token !== '' && !isValidEnrollToken\(token\)\)/.test(registerTs),
    'registerGuiToController 必须放行空口令')
  // 客户端：没有令牌时走免口令分支，并且拒绝"发过令牌却被告知免口令"的降级响应
  assert.ok(/const passwordless: boolean = token === ''/.test(tcpSecClient),
    'TcpSecClient.enroll 必须把空令牌识别为免口令模式')
  assert.ok(/!!out\.passwordless !== passwordless/.test(tcpSecClient),
    '必须比对响应与请求的凭据模式（防降级）')
})

test('文案齐备（中英各一份，避免英文模式显示中文）', () => {
  const need = [
    ['ScanSetting', 'Enroll', 'PasswordlessSwitch'],
    ['ScanSetting', 'Enroll', 'PasswordlessHint'],
    ['ScanSetting', 'Enroll', 'PasswordlessOn'],
    ['ScanSetting', 'Enroll', 'PasswordlessOnTip'],
    ['ScanSetting', 'Enroll', 'PasswordlessStatusHint'],
    ['ScanSetting', 'Enroll', 'PasswordlessFailedTip'],
    ['ScanSetting', 'Enroll', 'TokenOnlyInCli'],
    ['ScanSetting', 'Enroll', 'Rotate'],
    ['ScanSetting', 'Enroll', 'RotateOkTip'],
    ['ScanSetting', 'Enroll', 'RotateFailedTip'],
    ['ScanSetting', 'Register', 'PasswordlessTip'],
  ]
  for (const path of need) {
    for (const [name, lan] of [['cn', lanCn], ['en', lanEn]] as Array<[string, any]>) {
      const v = path.reduce((o: any, k: string) => (o == null ? o : o[k]), lan)
      assert.ok(typeof v === 'string' && v.length > 0, `${name} 缺 ${path.join('.')}`)
    }
  }
})

// ─────────────────────────────────────────────────────────────────────────────
// 同身份冲突待确认（2026-11-10）：换机器后旧机器还在线，新机器被 409 拒。
// 控制器的 409 记录必须能在面板上被看到并**由人**点「允许切换」——不能自动接管。
// ─────────────────────────────────────────────────────────────────────────────
test('同身份冲突：面板展示待确认项，且只由人点按钮才发接管指令', () => {
  assert.ok(/v-if="enrollWindow\.conflicts\.length"/.test(vue),
    '冲突列表必须有空判（无冲突时不占位）')
  assert.ok(/@click="resolveConflict\(c\.uuid, true\)"/.test(vue),
    '「允许切换」必须走 resolveConflict(uuid, true)')
  assert.ok(/@click="resolveConflict\(c\.uuid, false\)"/.test(vue),
    '「忽略」必须走 resolveConflict(uuid, false)')

  const body = fnBody(vue, 'const resolveConflict')
  assert.ok(body.includes("'ResolveIdentityConflict'"), '必须发 ResolveIdentityConflict 指令')
  assert.ok(/nodeUUID:[ ]*uuid/.test(body) && /\ballow\b/.test(body), '载荷必须带 nodeUUID 与 allow')
  // 回包必须刷新列表，否则点了「允许」界面还留着那条
  assert.ok(/msg\.CommandA === "ResolveIdentityConflictResult"/.test(vue),
    '必须处理 ResolveIdentityConflictResult')
  assert.ok(/enrollWindow\.conflicts = Array\.isArray\(w\.conflicts\)/.test(vue),
    '必须从回包读取 conflicts（否则列表永远为空）')

  // 等值不变量：`resolveConflict(` 只应出现在两个按钮上（定义处是 `= (`，不算）。
  // 多一处通常就是"自动接管"——那会让两台同身份机器互顶，正是 409 要防的。
  const calls = (vue.match(/resolveConflict\(/g) || []).length
  assert.equal(calls, 2, `resolveConflict 必须恰好 2 处调用（两个按钮），实际 ${calls} 处`)

  // 负向自检：判据必须能识别"自动接管"的坏实现
  const bad = 'watch(() => enrollWindow.conflicts, () => { resolveConflict("x", true) })\n' +
              'const resolveConflict = (uuid: string, allow: boolean): void => {\n}\n' +
              '<button @click="resolveConflict(c.uuid, true)"></button>\n' +
              '<button @click="resolveConflict(c.uuid, false)"></button>\n'
  assert.notEqual((bad.match(/resolveConflict\(/g) || []).length, 2,
    '护栏自检失败：判据识别不出自动调用')
})

test('同身份冲突：文案齐备且占位符与模板传参一致', () => {
  const need = ['ConflictDesc', 'ConflictAllow', 'ConflictIgnore',
                'ConflictKickedTip', 'ConflictClearedTip', 'ConflictFailedTip']
  for (const key of need) {
    for (const [name, lan] of [['cn', lanCn], ['en', lanEn]] as Array<[string, any]>) {
      const v = lan?.ScanSetting?.Enroll?.[key]
      assert.ok(typeof v === 'string' && v.length > 0, `${name} 缺 ScanSetting.Enroll.${key}`)
    }
  }
  // 模板传的是 { uuid, old, new }，文案里少一个占位符就会显示成字面量
  for (const [name, lan] of [['cn', lanCn], ['en', lanEn]] as Array<[string, any]>) {
    const desc: string = lan.ScanSetting.Enroll.ConflictDesc
    for (const ph of ['{uuid}', '{old}', '{new}']) {
      assert.ok(desc.includes(ph), `${name} 的 ConflictDesc 缺占位符 ${ph}`)
    }
  }
  // 负向自检：少一个占位符必须能被判据抓出来
  const bad = '节点 {uuid} 从 {new} 接入'
  assert.ok(!['{uuid}', '{old}', '{new}'].every((ph) => bad.includes(ph)),
    '护栏自检失败：判据识别不出缺失的占位符')
})
