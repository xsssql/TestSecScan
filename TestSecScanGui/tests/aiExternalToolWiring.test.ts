/**
 * tests/aiExternalToolWiring.test.ts
 *
 * AI 渗透代理「外部工具调用」跨层接线守卫（2026-09-19 新增）
 *
 * 为什么用源码级断言：这条链路的每一环都"改错了不会报错，只会静默失效"——
 *   1. GUI 指令名与控制器 dispatch 分支字面量不一致 → 命令无人处理，界面永远空；
 *   2. 控制器/AiAgent 的协议常量名不一致 → 下发到节点的载荷解析失败；
 *   3. 下发走错 TCP 包裹层 → 载荷被编成 base64 字符串，节点收到无法解析；
 *   4. 未签名告警的通道名写错 → 用户永远不会被提示"可能是恶意工具"（安全功能静默失效）；
 *   5. 自动签名不带口令 → 签名机制被静默绕过。
 * 这些都无法靠类型系统或构建发现，故在此逐条钉死。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')

const panel = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8')
const extPanel = readFileSync(p('../src/components/subcomponent/AiAgent/ExternalToolPanel.vue'), 'utf8')
const bus = readFileSync(p('../src/components/subcomponent/AiAgent/aiConfigBus.ts'), 'utf8')
const ctlDispatch = readFileSync(p('../../TestSecController/dispatch/AiExternalTool.go'), 'utf8')
const ctlGuiCases = readFileSync(p('../../TestSecController/dispatch/TcpGuiData.go'), 'utf8')
const ctlTcpCases = readFileSync(p('../../TestSecController/dispatch/TcpData.go'), 'utf8')
const ctlConf = readFileSync(p('../../TestSecController/config/AiAgent.go'), 'utf8')
const agentConf = readFileSync(p('../../TestSecScanAiAgent/confType/AiType.go'), 'utf8')
const agentTcp = readFileSync(p('../../TestSecScanAiAgent/aiFun/TCPData.go'), 'utf8')
const agentSync = readFileSync(p('../../TestSecScanAiAgent/aiFun/AiSync.go'), 'utf8')
const agentTools = readFileSync(p('../../TestSecScanAiAgent/aiAgent/Tools.go'), 'utf8')
const agentSession = readFileSync(p('../../TestSecScanAiAgent/aiAgent/Session.go'), 'utf8')

// ===== 1. GUI → 控制器：指令名必须在控制器 dispatch 里有对应分支 =====
// 从面板源码里**提取**实际发出的指令（而非硬编码清单），这样新增指令忘了加控制器分支时
// 本测试会自动覆盖到，不会因为清单没同步而漏检。
const guiSentCommands = (() => {
  const found = new Set<string>()
  for (const src of [panel, extPanel]) {
    for (const m of src.matchAll(/TcpSend\('MainGui',\s*'([A-Za-z0-9_]+)'/g)) found.add(m[1])
  }
  return [...found].filter(c => c.startsWith('AiExternalTool') || c.startsWith('GetAiExternalTool') || c.startsWith('ExtTool') || c.startsWith('SetExtTool') || c.startsWith('AutoSign') || c.startsWith('Distribute') || c.startsWith('DeleteAiExternal'))
})()

test('GUI 实际发出的外部工具指令都能在控制器 dispatch 里找到分支', () => {
  assert.ok(guiSentCommands.length >= 5, `应至少提取到 5 条外部工具指令，实际 ${guiSentCommands.length}`)
  for (const cmd of guiSentCommands) {
    assert.ok(
      ctlGuiCases.includes(`"${cmd}"`),
      `控制器 TcpGuiData.go 缺少 ${cmd} 的 dispatch 分支（命令会静默丢失，界面永远为空）`
    )
  }
})

test('控制器为外部工具提供了完整的签名口令查询/设置入口', () => {
  for (const cmd of ['GetExtToolSignPassState', 'SetExtToolSignPass', 'AutoSignAiExternalTool']) {
    assert.ok(ctlGuiCases.includes(`"${cmd}"`), `控制器缺少 ${cmd} 分支`)
  }
  assert.ok(ctlDispatch.includes('func (fun *ScanFunService) GetExtToolSignPassState('), '缺少签名口令状态查询实现')
  assert.ok(ctlDispatch.includes('func (fun *ScanFunService) SetExtToolSignPass('), '缺少签名口令设置实现')
})

// ===== 2. 下发必须走 {CommandA, Data} 两层包裹（AGENTS.md 硬约束）=====
test('外部工具指令一律走 {CommandA, Data} 两层包裹', () => {
  const sends = extPanel.match(/TcpSend\('MainGui',\s*'[A-Za-z]+'/g) || []
  assert.ok(sends.length >= 5, `外部工具面板应至少发出 5 条指令，实际 ${sends.length}`)
  for (const cmd of ['DistributeAiExternalTool', 'AutoSignAiExternalTool', 'DeleteAiExternalTool', 'SetExtToolSignPass']) {
    const re = new RegExp(`TcpSend\\('MainGui',\\s*'${cmd}'`)
    assert.ok(re.test(extPanel), `${cmd} 未通过 TcpSend('MainGui', ...) 发送`)
  }
  // 每条指令的 Data 里都必须有 CommandA（否则控制器解析不到 JsonCommandAndData.CommandA）
  const commandA = extPanel.match(/CommandA:/g) || []
  assert.ok(commandA.length >= 5, '外部工具面板指令缺少 CommandA 包裹字段')
})

// ===== 3. 控制器与 AiAgent 的协议常量必须逐字一致 =====
const protocolConsts = [
  ['AiCmdExtToolInstall', 'AiExternalToolInstall'],
  ['AiCmdExtToolDelete', 'AiExternalToolDelete'],
  ['AiCmdExtToolSetKey', 'AiExternalToolSetKey'],
  ['AiCmdExtToolSignGrant', 'AiExternalToolSignGrant'],
  ['AiCmdExtToolQuery', 'AiExternalToolQuery'],
  ['AiCmdExtToolInventory', 'AiExternalToolInventory'],
  ['AiCmdExtToolInstallAck', 'AiExternalToolInstallAck']
]

test('控制器与 AiAgent 的外部工具指令常量逐字一致（三端镜像）', () => {
  for (const [name, value] of protocolConsts) {
    const ctlRe = new RegExp(`${name}\\s*=\\s*"${value}"`)
    const agentRe = new RegExp(`${name}\\s*=\\s*"${value}"`)
    assert.ok(ctlRe.test(ctlConf), `控制器 config/AiAgent.go 的 ${name} 应为 "${value}"`)
    assert.ok(agentRe.test(agentConf), `AiAgent confType/AiType.go 的 ${name} 应为 "${value}"`)
  }
})

test('AiAgent 侧外部工具指令都接进了 TCP 分发', () => {
  // AiAgent 侧用常量（conf.AiCmdExtToolXxx）而非字面量，故按常量名断言；
  // 常量名与取值的一致性由上一个测试（三端镜像）保证。
  const agentCases = protocolConsts.slice(0, 5).map(([name]) => name)
  for (const name of agentCases) {
    assert.ok(
      agentTcp.includes(`case conf.${name}:`),
      `AiAgent aiFun/TCPData.go 缺少 case conf.${name}（节点收到指令会静默丢弃）`
    )
  }
  const agentHandlers = readFileSync(p('../../TestSecScanAiAgent/aiFun/ExternalTool.go'), 'utf8')
  for (const fn of ['handleExtToolInstall', 'handleExtToolDelete', 'handleExtToolSetKey', 'handleExtToolSignGrant', 'handleExtToolQuery']) {
    assert.ok(agentHandlers.includes(`func ${fn}(`), `缺少处理器 ${fn}`)
  }
})

// ===== 4. 协议结构体字段名镜像（json 标签必须一致）=====
test('外部工具协议结构体字段标签两侧一致', () => {
  // 抽查最容易漂移的几个标签：一旦一侧改名，另一侧就静默解不出字段
  const tags = ['"toolDir"', '"packageHash"', '"zipBase64"', '"signStatus"', '"expire"', '"auth"']
  for (const tag of tags) {
    assert.ok(ctlConf.includes(tag), `控制器协议缺少字段标签 ${tag}`)
    assert.ok(agentConf.includes(tag), `AiAgent 协议缺少字段标签 ${tag}`)
  }
})

// ===== 5. 签名公钥与口令闸门：安全不变量 =====
test('控制器对远端授权同时下发摘要签名与授权令牌', () => {
  // 只发签名不发令牌 → 授权可被挪用到任意内容；只发令牌不发签名 → 节点无法补签名
  assert.ok(ctlDispatch.includes('SignExtToolDigest'), '控制器应签发包摘要')
  assert.ok(ctlDispatch.includes('BuildExtToolAuthToken'), '控制器应签发绑定 toolDir+摘要的授权令牌')
  assert.ok(ctlDispatch.includes('VerifyExtToolSignPass'), '自动签名必须先验签名口令')
  assert.ok(ctlDispatch.includes('ExtToolSignPassSet'), '自动签名应支持首次设置口令')
})

test('未设置口令时自动签名直接拒绝（口令是唯一授权闸门）', () => {
  // 顺序必须是"先验口令再动签"：口令校验失败要早于任何签名调用
  const passIdx = ctlDispatch.indexOf('if !conf.VerifyExtToolSignPass(req.Pass)')
  const signIdx = ctlDispatch.indexOf('conf.SignExtToolDir(dir,')
  assert.ok(passIdx > 0, '缺少口令校验')
  assert.ok(signIdx > passIdx, '口令校验必须早于本地签名调用')
})

test('AiAgent 验签用控制器公钥，绝不使用 sig.json 自带的 userPubkey', () => {
  const agentExt = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  assert.ok(
    agentExt.includes('extToolVerifyDir(dir string, expectedPub ed25519.PublicKey)'),
    '验签函数必须显式接收期望公钥'
  )
  // 不得出现"从 sig 里取公钥去验签"的写法（历史坑：自造密钥对自签即可通过）
  assert.ok(
    !/ed25519\.Verify\([^)]*sig\.UserPubkey/.test(agentExt),
    '验签不得使用 sig.UserPubkey（自签即可绕过）'
  )
})

test('外部工具调用时复验签名（防加载后被替换 DLL 的 TOCTOU）', () => {
  const agentExt = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  const execIdx = agentExt.indexOf('func executeExternalTool(')
  assert.ok(execIdx > 0, '缺少 executeExternalTool')
  const body = agentExt.slice(execIdx, execIdx + 1400)
  assert.ok(body.includes('extToolVerifyDir('), '执行前必须复验签名')
  assert.ok(body.includes('ExtToolSignVerified'), '复验未通过必须拒绝执行')
})

test('AiAgent 安装前在暂存目录验签，且不改写已签名内容', () => {
  const agentExt = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  const idx = agentExt.indexOf('func InstallExternalTool(')
  const body = agentExt.slice(idx, idx + 4200)
  const verifyIdx = body.indexOf('extToolVerifyDir(staging,')
  const renameIdx = body.indexOf('os.Rename(staging, finalDir)')
  assert.ok(verifyIdx > 0, '安装必须在暂存目录内验签')
  assert.ok(renameIdx > verifyIdx, '必须先验签再改名进正式目录')
  assert.ok(
    !body.includes('extToolWriteManifest(staging'),
    '验签后不得改写包内 tool.json（会改变摘要导致摘要失配）'
  )
})

// ===== 6. 未签名工具不进入 AI 工具注册表，但必须出现在上报清单里 =====
test('只有验签通过的工具进入 AI 工具注册表', () => {
  assert.ok(agentTools.includes('externalToolRegistry()'), 'buildToolRegistry 应注入外部工具')
  const agentExt = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  const reloadIdx = agentExt.indexOf('func ReloadExternalTools(')
  const body = agentExt.slice(reloadIdx, reloadIdx + 5200)
  assert.ok(
    body.includes('if status != conf.ExtToolSignVerified || man == nil {'),
    '未验签通过的工具必须跳过注册'
  )
})

test('未签名工具仍会出现在上报清单（GUI 告警依赖）', () => {
  const agentExt = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  assert.ok(agentExt.includes('extToolLastReport = report'), '应保留含未签名项的磁盘实况清单')
  assert.ok(agentExt.includes('func ExternalToolCatalog()'), '应导出磁盘实况目录供上报')
  const catalog = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ToolCatalog.go'), 'utf8')
  assert.ok(catalog.includes('ExternalToolCatalog()'), 'ToolCatalog 应并入外部工具磁盘实况')
})

test('外部工具不受技能白名单裁剪（否则用户下发后 AI 看不到）', () => {
  assert.ok(
    agentSession.includes('if t.External {') && agentSession.includes('allowed[t.Name] = struct{}{}'),
    'filterToolsByWhitelist 必须强制保留外部工具'
  )
})

test('AiAgent 注册后上报外部工具清单', () => {
  assert.ok(agentSync.includes('reportExtToolInventory(conn)'), '注册后同步应上报外部工具清单')
})

// ===== 7. 密钥轮换：必须重扫，否则旧签名继续被放行 =====
test('控制器换钥后 AiAgent 重扫（旧签名工具立刻失效）', () => {
  const agentExt = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  const idx = agentExt.indexOf('func ApplyExtToolKey(')
  const body = agentExt.slice(idx, idx + 600)
  assert.ok(body.includes('ReloadExternalTools()'), '应用新公钥后必须重扫')
  const ctlAgent = readFileSync(p('../../TestSecController/dispatch/AiAgent.go'), 'utf8')
  assert.ok(ctlAgent.includes('SendExtToolKeyToAgent(tcpData.UUID)'), 'AiAgent 注册时应下发签名公钥')
})

// ===== 8. GUI 启动告警 + 口令输入框（用户明确要求）=====
test('GUI 启动后检查未签名工具并弹告警', () => {
  assert.ok(panel.includes('checkExtToolUnsigned()'), 'onMounted 应触发未签名检查')
  assert.ok(panel.includes('handleExtToolListResult'), '应订阅外部工具清单结果')
  assert.ok(panel.includes('openExtWarnDialog'), '应能打开启动告警弹窗')
  assert.ok(
    panel.includes("...(d.unsigned || [])") && panel.includes("...(d.verifyFailed || [])"),
    '未签名与验签失败两类都要纳入告警'
  )
})

test('启动告警弹窗必须有签名口令输入框（type=password）', () => {
  const idx = panel.indexOf('ai-extwarn-box')
  assert.ok(idx > 0, '缺少启动告警弹窗')
  const block = panel.slice(idx, idx + 2600)
  assert.ok(block.includes('type="password"'), '告警弹窗必须有口令输入框')
  assert.ok(block.includes('extWarnDialog.pass'), '口令必须双向绑定')
  assert.ok(block.includes('confirmExtWarnSign'), '必须有确认签名动作')
  assert.ok(block.includes('StartupWarnSkip'), '必须允许用户暂不处理')
  // 口令在回执处理里必须立刻清空（不留在内存）
  const signIdx = panel.indexOf('const handleExtToolSignResult')
  const signBody = panel.slice(signIdx, signIdx + 900)
  assert.ok(signBody.includes("extWarnDialog.value.pass = ''"), '签名回执后必须清空口令')
})

test('面板侧自动签名同样要求口令', () => {
  // 从函数定义处切片（模板里的 @click 也含同名文本，必须跳过）
  const idx = extPanel.indexOf('const confirmAuthorizeSign')
  assert.ok(idx > 0, '缺少 confirmAuthorizeSign 实现')
  const body = extPanel.slice(idx, idx + 2200)
  assert.ok(body.includes('SignPassRequired'), '未输入口令必须拒绝提交')
  assert.ok(body.includes('SignPassTooShort'), '首次设置口令需校验最短长度')
  assert.ok(body.includes('SignPassMismatch'), '两次口令需一致')
  assert.ok(body.includes('setPass: d.needSetPass'), '首次需带 setPass 让控制器建立口令')
  assert.ok(body.includes('toolDirs') && body.includes('agentTools'), '本地与远端两类目标都要提交')
})

// ===== 9. 工具包为 zip，多文件工具解压到独立目录 =====
test('下发工具包支持 zip 并做体积/类型校验', () => {
  assert.ok(extPanel.includes("accept=\".zip\""), '文件选择应限定 zip')
  assert.ok(extPanel.includes('MAX_PKG_BYTES'), '应有包体积上限校验')
  assert.ok(extPanel.includes('isZip: true'), '下发应声明 isZip')
  assert.ok(ctlDispatch.includes('UnpackExtToolZip'), '控制器应安全解压 zip')
  assert.ok(ctlDispatch.includes('ExtToolMaxPackageBytes'), '控制器应有包体积上限')
})

test('工具名规则在 GUI 与控制器两侧一致', () => {
  assert.ok(extPanel.includes('NAME_RE'), 'GUI 应有工具名校验')
  assert.ok(/NAME_RE = \/\^\[a-z\]\[a-z0-9_\]\{2,63\}\$\//.test(extPanel), 'GUI 工具名规则应为小写字母开头 3~64')
  assert.ok(ctlDispatch.includes('SanitizeExtToolName'), '控制器应再次校验工具名（不信任前端）')
  assert.ok(ctlDispatch.includes('ExtToolNameReserved'), '控制器应拒绝与内置工具冲突的名字')
})

test('删除指令显式携带 alsoAgents（控制器省略该字段时默认 true）', () => {
  // 控制器用 *bool 接收，省略即 true（避免"前端漏传 → 只删控制器本地、节点上还在"）。
  // GUI 仍显式传，让"是否同步删除节点"在请求里可见、可审计。
  assert.ok(extPanel.includes('alsoAgents'), '删除请求应显式带 alsoAgents')
  const ctl = readFileSync(p('../../TestSecController/dispatch/AiExternalTool.go'), 'utf8')
  assert.ok(ctl.includes('AlsoAgents *bool'), '控制器应用指针接收 alsoAgents（省略默认 true）')
  assert.ok(ctl.includes('req.AlsoAgents == nil || *req.AlsoAgents'), '省略时应按 true 处理')
  // 本地没有该工具时也必须广播删除：工具可能只存在于节点上（用户直接拷到节点后授权签名）
  assert.ok(ctl.includes('!localExists && !alsoAgents'), '本地不存在且不通知节点时才应报错')
})

// ===== 11. 签名密钥对完整性台账（2026-09-19）=====
test('控制器密钥对完整性台账：生成时记录、篡改时禁止签名', () => {
  const ki = readFileSync(p('../../TestSecController/config/WasmKeyIntegrity.go'), 'utf8')
  // 生成/重新生成时记录 hash
  assert.ok(ki.includes('func RecordWasmKeyIntegrity('), '缺少台账写入函数')
  assert.ok(ki.includes('sha256FileHex(keyPath)') && ki.includes('sha256FileHex(pubPath)'),
    '台账必须同时记录私钥与公钥文件的 hash')
  // 启动时校验（走带完整性的入口，而非裸 EnsureWasmKeypair）
  const init = readFileSync(p('../../TestSecController/dispatch/InitStart.go'), 'utf8')
  assert.ok(init.includes('EnsureWasmKeypairWithIntegrity()'), '启动必须走带完整性校验的入口')
  assert.ok(!/conf\.EnsureWasmKeypair\(\)/.test(init), '启动不应再直接调用裸 EnsureWasmKeypair')
  // 篡改 → 禁止签名（检测而不拦 = 没检测）
  assert.ok(ki.includes('BlocksSigning = true'), '判定篡改时必须置 BlocksSigning')
  assert.ok(ki.includes('func WasmKeyIntegrityBlocksSigning('), '必须导出签名前置校验')
})

test('所有签名路径都前置了密钥完整性闸门', () => {
  const ext = readFileSync(p('../../TestSecController/config/ExternalTool.go'), 'utf8')
  // 两个签名入口都必须先查闸门，再动私钥
  for (const fn of ['func SignExtToolDigest(', 'func SignExtToolDir(']) {
    const idx = ext.indexOf(fn)
    assert.ok(idx > 0, '缺少 ' + fn)
    const body = ext.slice(idx, idx + 700)
    assert.ok(body.includes('WasmKeyIntegrityBlocksSigning()'), fn + ' 缺少完整性闸门')
    const guardIdx = body.indexOf('WasmKeyIntegrityBlocksSigning()')
    const privIdx = body.indexOf('ParseEd25519Priv(')
    assert.ok(privIdx < 0 || guardIdx < privIdx, fn + ' 的闸门必须早于私钥解析')
  }
  // WASM POC 签名同样共用这套密钥，也必须过闸门
  const wasm = readFileSync(p('../../TestSecController/dispatch/WasmPoc.go'), 'utf8')
  const wi = wasm.indexOf('func wasmLocalSign(')
  assert.ok(wasm.slice(wi, wi + 600).includes('WasmKeyIntegrityBlocksSigning()'),
    'wasmLocalSign 也必须过密钥完整性闸门')
})

test('密钥文件被删除后重新生成必须同步更新台账（否则下次启动误报篡改）', () => {
  const ki = readFileSync(p('../../TestSecController/config/WasmKeyIntegrity.go'), 'utf8')
  assert.ok(ki.includes('keyExisted'), '必须在 EnsureWasmKeypair 之前探测文件是否存在（否则分不清"本来没有"和"被换了"）')
  assert.ok(ki.includes('regenerated_missing'), '密钥缺失重新生成后应以 regenerated_missing 更新台账')
  assert.ok(ki.includes('pub_rederived'), '公钥由私钥重新推导属无害情形，应刷新台账而非判篡改')
  assert.ok(ki.includes('reset_by_user'), 'GUI 显式重置应更新台账')
  assert.ok(ki.includes('case !keyExisted:'), '缺失分支必须与篡改分支分开处理')
})

test('重新生成密钥对必须由签名口令授权', () => {
  const d = readFileSync(p('../../TestSecController/dispatch/AiExternalTool.go'), 'utf8')
  const idx = d.indexOf('func (fun *ScanFunService) ResetWasmKeypair(')
  assert.ok(idx > 0, '缺少 ResetWasmKeypair 实现')
  const body = d.slice(idx, idx + 2600)
  const passIdx = body.indexOf('VerifyExtToolSignPass(req.Pass)')
  const resetIdx = body.indexOf('conf.ResetWasmKeypair(')
  assert.ok(passIdx > 0, '重新生成密钥对必须校验签名口令')
  assert.ok(resetIdx > passIdx, '口令校验必须早于密钥重置')
  assert.ok(body.includes('BroadcastExtToolKey()'), '换钥后必须广播新公钥（否则节点继续放行旧签名）')
  // GUI 侧弹窗同样要求口令
  assert.ok(extPanel.includes('ResetWasmKeypair'), '面板应能发起重新生成')
  const gidx = extPanel.indexOf('const confirmResetKeypair')
  assert.ok(gidx > 0, '缺少 confirmResetKeypair')
  const gbody = extPanel.slice(gidx, gidx + 1600)
  assert.ok(gbody.includes('SignPassRequired'), '未输入口令必须拒绝提交')
  assert.ok(gbody.includes('type="password"') || extPanel.includes('resetPassInput'), '必须有口令输入框')
})

test('GUI 展示密钥指纹与篡改告警，并给出删文件重启的处置步骤', () => {
  assert.ok(extPanel.includes('keyIntegrity'), '面板应展示密钥对完整性状态')
  assert.ok(extPanel.includes('keyTampered'), '面板应识别篡改状态')
  assert.ok(extPanel.includes('KeyTamperedSteps'), '篡改时必须给出处置步骤文案')
  assert.ok(extPanel.includes('keyIntegrity.keyDir') || extPanel.includes('{ dir: keyIntegrity.keyDir'),
    '处置步骤必须带上控制器密钥目录路径（用户要求"到控制器相对目录删除签名文件"）')
  // 控制器侧返回该视图
  const d = readFileSync(p('../../TestSecController/dispatch/AiExternalTool.go'), 'utf8')
  assert.ok(d.includes('"keyIntegrity": extToolKeyIntegrityView()'), '清单结果应内联密钥完整性视图')
  assert.ok(d.includes('func extToolKeyIntegrityView()'), '缺少密钥完整性视图组装')
  assert.ok(ctlGuiCases.includes('"GetWasmKeyIntegrity"'), '缺少密钥完整性查询分支')
  assert.ok(ctlGuiCases.includes('"ResetWasmKeypair"'), '缺少密钥重置分支')
})

// ===== 12. 多文件取 hash 必须全局排序 =====
test('包摘要对多文件必须全局排序（否则两侧摘要不一致、工具全装不上）', () => {
  const ctl = readFileSync(p('../../TestSecController/config/ExternalTool.go'), 'utf8')
  const agent = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  // 两侧都必须显式 sort 相对路径
  const sortRe = /sort\.Slice\(entries, func\(i, j int\) bool \{ return entries\[i\]\.rel < entries\[j\]\.rel \}\)/
  assert.ok(sortRe.test(ctl), '控制器摘要必须对相对路径全局排序')
  assert.ok(sortRe.test(agent), 'AiAgent 摘要必须对相对路径全局排序')
  // 且两侧排序比较口径一致（都是 rel 字符串字节序）
  assert.ok(ctl.includes('filepath.ToSlash(rel)') && agent.includes('filepath.ToSlash(rel)'),
    '两侧都必须把路径归一为斜杠分隔后再排序（Windows 反斜杠会让字节序不同）')
  // 排序不得被"看似等价"的重写替换掉
  assert.ok(!/sort\.Slice\(entries, func\(i, j int\) bool \{ return entries\[i\]\.path/.test(ctl),
    '不得按绝对路径排序（不同机器的绝对路径顺序不同）')
})

test('多文件 hash 的排序不变量有专门的测试夹具守住', () => {
  const ctlTest = readFileSync(p('../../TestSecController/config/ExternalTool_test.go'), 'utf8')
  const agentTest = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool_test.go'), 'utf8')
  for (const [name, src] of [['控制器', ctlTest], ['AiAgent', agentTest]] as const) {
    assert.ok(src.includes('TestExtToolPackageDigestSortIsLoadBearing'),
      name + ' 缺少"排序是承重结构"的用例')
    assert.ok(src.includes('extToolOrderFixtureDigest') || src.includes('extToolOrderFixtureDigest'),
      name + ' 缺少顺序敏感夹具的摘要常量')
    // 夹具必须验证"未排序摘要 != 正确摘要"，否则用例只是摆设
    assert.ok(src.includes('夹具失去意义') || src.includes('无法检出漏排序'),
      name + ' 的用例必须自证能检出漏排序')
  }
  // 两侧夹具摘要常量必须同值（跨模块镜像）
  const grab = (src: string) => (src.match(/extToolOrderFixtureDigest = "([0-9a-f]{64})"/) || [])[1]
  assert.equal(grab(ctlTest), grab(agentTest), '两侧顺序夹具摘要常量必须一致')
  assert.ok(grab(ctlTest), '未取到顺序夹具摘要常量')
})

test('包内仅大小写不同的路径必须拒绝（Windows 解压互相覆盖 → 验签必失败）', () => {
  const ctl = readFileSync(p('../../TestSecController/config/ExternalTool.go'), 'utf8')
  const agent = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  assert.ok(ctl.includes('func ExtToolFindCaseCollision('), '控制器缺少大小写冲突判定')
  assert.ok(agent.includes('func extToolFindCaseCollision('), 'AiAgent 缺少大小写冲突判定')
  // 判定必须是不碰文件系统的纯函数（Windows 大小写不敏感，磁盘上造不出冲突，否则无法测）
  const ctlFn = ctl.slice(ctl.indexOf('func ExtToolFindCaseCollision('), ctl.indexOf('func ExtToolFindCaseCollision(') + 700)
  assert.ok(!ctlFn.includes('os.Stat') && !ctlFn.includes('filepath.Walk'),
    '大小写冲突判定必须是纯函数（不碰文件系统）')
  // 两条链路都要在签名/安装前调用
  assert.ok(readFileSync(p('../../TestSecController/dispatch/AiExternalTool.go'), 'utf8')
    .includes('CheckExtToolPathCaseCollisions(staging)'), '控制器下发前必须检查大小写冲突')
  const installIdx = agent.indexOf('func InstallExternalTool(')
  assert.ok(agent.slice(installIdx, installIdx + 2000).includes('extToolCheckPathCaseCollisions(staging)'),
    'AiAgent 安装前必须检查大小写冲突')
})

// ===== 13. 控制器公钥只在内存（消除节点磁盘公钥被替换的攻击面）=====
test('AiAgent 控制器公钥仅存内存，不落盘', () => {
  const agent = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool.go'), 'utf8')
  assert.ok(!agent.includes('extToolPubFileName'), '不应再有"公钥落盘文件名"常量')
  assert.ok(!agent.includes('func extToolPubPath('), '不应再有公钥落盘路径函数')
  assert.ok(!agent.includes('extToolLoadPublicKeyFromDisk'), '不应再从磁盘加载公钥')
  const setIdx = agent.indexOf('func extToolSetPublicKey(')
  const body = agent.slice(setIdx, setIdx + 1400)
  assert.ok(!body.includes('os.WriteFile'), '设置公钥不得写盘（磁盘副本可被本地攻击者替换）')
  assert.ok(body.includes('extToolPub = ed25519.PublicKey(b)'), '公钥只写内存变量')
  const initIdx = agent.indexOf('func InitExternalTools(')
  assert.ok(agent.slice(initIdx, initIdx + 600).includes('ReloadExternalTools()'),
    '启动仍须重扫（此时无公钥 → 工具不可用，fail-closed）')
  // 有测试守住这条不变量
  const agentTest = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool_test.go'), 'utf8')
  assert.ok(agentTest.includes('TestExtToolPublicKeyIsMemoryOnly'), '缺少"公钥只在内存"的用例')
})

// ===== 15. 重启不换钥（用户核心验收条件）=====
test('控制器重启不得重新生成密钥对（否则所有外部工具都要重新签名）', () => {
  const wasm = readFileSync(p('../../TestSecController/config/WasmPoc.go'), 'utf8')
  const fn = wasm.slice(wasm.indexOf('func EnsureWasmKeypair()'), wasm.indexOf('func EnsureWasmKeypair()') + 1500)
  // 必须先尝试读现有私钥，读到合法密钥就直接复用（生成是兜底分支，不是默认行为）
  assert.ok(fn.includes('os.ReadFile(keyPath)'), 'EnsureWasmKeypair 必须先读取现有私钥')
  assert.ok(fn.includes('len(b) == ed25519.PrivateKeySize'), '读取到合法密钥时必须复用')
  const readIdx = fn.indexOf('os.ReadFile(keyPath)')
  const genIdx = fn.indexOf('ed25519.GenerateKey(rand.Reader)')
  assert.ok(genIdx > readIdx, '生成新密钥必须是"读取失败/格式非法"之后的兜底分支')
  // 完整性入口在正常路径下不得删除密钥文件
  const ki = readFileSync(p('../../TestSecController/config/WasmKeyIntegrity.go'), 'utf8')
  const ensureFn = ki.slice(ki.indexOf('func EnsureWasmKeypairWithIntegrity('),
    ki.indexOf('// checkWasmKeyIntegrity'))
  assert.ok(!ensureFn.includes('os.Remove(keyPath)'), '常规启动路径不得删除密钥文件')
  // 删除密钥只允许出现在显式重置里
  const resetFn = ki.slice(ki.indexOf('func ResetWasmKeypair('), ki.indexOf('func wasmKeyIntegrityGen('))
  assert.ok(resetFn.includes('os.Remove(keyPath)'), '只有 ResetWasmKeypair 才能删除密钥文件')
})

test('重启不换钥有专门的回归用例守住', () => {
  const kiTest = readFileSync(p('../../TestSecController/config/WasmKeyIntegrity_test.go'), 'utf8')
  assert.ok(kiTest.includes('TestWasmKeypairStableAcrossRestarts'), '缺少"重启密钥对稳定"用例')
  assert.ok(kiTest.includes('TestWasmKeypairStableWhenOnlyLedgerDeleted'), '缺少"只删台账不换钥"用例')
  assert.ok(kiTest.includes('TestWasmKeypairRegenerationIsTheOnlyCaseRequiringResign'),
    '缺少"唯一需要重新签名的情形"边界用例')
  assert.ok(kiTest.includes('TestWasmKeyIntegrityTamperDoesNotAutoRegenerate'),
    '缺少"篡改时不自动换钥"用例（自动换钥会让用户被迫重新签名全部工具）')
  // 断言"重启后旧签名继续有效"，而不只是"公钥没变"
  assert.ok(kiTest.includes('重启不应使已有签名失效'), '必须断言重启后旧签名仍然有效')
  // 节点侧同样要有"重启不需重新签名"的断言
  const agentTest = readFileSync(p('../../TestSecScanAiAgent/aiAgent/ExternalTool_test.go'), 'utf8')
  assert.ok(agentTest.includes('重启不应触发重新签名'), 'AiAgent 侧必须断言重启不触发重新签名')
  assert.ok(agentTest.includes('TestExtToolResignOnlyNeededOnRealKeyRotation'),
    'AiAgent 侧缺少"只有真换钥才需重新签名"的边界用例')
})

// ===== 16. 缓存与布局 =====
test('外部工具调用是「内置工具」右侧的独立 tab（不是内置工具页内的分栏）', () => {
  // 1) 子导航里必须有 extTools tab，且**紧跟在 tools tab 之后**（用户要求：单独放到内置工具右侧）
  const toolsBtn = panel.indexOf("activeTab = 'tools'")
  const extBtn = panel.indexOf("activeTab = 'extTools'")
  assert.ok(toolsBtn > 0, '缺少内置工具 tab 按钮')
  assert.ok(extBtn > 0, '缺少外部工具调用 tab 按钮')
  assert.ok(extBtn > toolsBtn, '外部工具调用 tab 必须排在内置工具 tab 之后（即右侧）')
  // 两个 tab 按钮之间不得再插入其它 tab（否则"右侧"就不成立了）。
  // 区间从内置工具按钮的 @click 之后开始（否则会把自己的 handler 算进来），
  // 到外部工具按钮的 @click 之前结束；这段里应恰好只有 extTools 按钮自己的标签。
  const toolsHandler = "activeTab = 'tools'"
  const between = panel.slice(toolsBtn + toolsHandler.length, extBtn)
  assert.equal((between.match(/activeTab = '/g) || []).length, 0,
    '内置工具与外部工具调用之间不得插入其它 tab')
  assert.equal((between.match(/<button/g) || []).length, 1,
    '内置工具与外部工具调用之间应恰好是下一个 tab 按钮')
  // 标签文案走 i18n
  assert.ok(panel.slice(extBtn, extBtn + 400).includes("$t('AiAgent.ExtTool.Title')"),
    '外部工具 tab 标题应使用 AiAgent.ExtTool.Title')

  // 2) 内容区按 activeTab 渲染：内置工具 tab 只放内置工具，外部工具走独立 tab。
  //    用 v-else-if 定位**内容分支**（tab 按钮里的 :class 绑定也是同样的字符串，
  //    用 indexOf 会先命中按钮，测不到内容区）。
  const toolsContent = panel.indexOf('v-else-if="activeTab === \'tools\'"')
  const extContent = panel.indexOf('v-else-if="activeTab === \'extTools\'"')
  assert.ok(toolsContent > 0, '缺少内置工具 tab 内容分支')
  assert.ok(extContent > 0, '缺少外部工具调用 tab 内容分支')
  assert.ok(extContent > toolsContent, '外部工具内容分支应排在内置工具之后')
  // 组件名与 v-else-if 分两行书写，故取 extContent 前后的窗口（不是只往后看）
  const extWindow = panel.slice(Math.max(0, extContent - 300), extContent + 400)
  assert.ok(extWindow.includes('<ExternalToolPanel'),
    '外部工具 tab 内容应为 ExternalToolPanel 组件')
  // 不得再有左右分栏容器（用户明确不要页内分栏）
  assert.ok(!panel.includes('ai-tools-wrap'), '不应再使用页内左右分栏容器 ai-tools-wrap')
  assert.ok(!/v-else-if="activeTab === 'tools'"[\s\S]{0,600}<ExternalToolPanel/.test(panel),
    '内置工具 tab 内不得再嵌外部工具面板')
})

test('内置工具 tab 仍只展示内置工具（外部工具由独立 tab 承载）', () => {
  assert.ok(panel.includes('builtinAgentTools'), '内置工具列表应过滤掉外部工具')
  const fn = panel.indexOf('const builtinAgentTools')
  assert.ok(fn > 0, '缺少 builtinAgentTools 定义')
  assert.ok(panel.slice(fn, fn + 300).includes('!'), 'builtinAgentTools 应为过滤结果')
})

test('外部工具面板样式与同级 tab 一致（.ai-btn 按钮族 + 同一套配色）', () => {
  // 按钮必须用与 SkillLibTab / PromptGroupTab 相同的 .ai-btn 族，而不是自定义小按钮
  assert.ok(extPanel.includes('class="ai-btn'), '面板应使用 .ai-btn 按钮族')
  assert.ok(extPanel.includes('.ai-btn-primary'), '应复用 .ai-btn-primary 主按钮样式')
  assert.ok(extPanel.includes('.ai-btn-sm'), '应复用 .ai-btn-sm 尺寸')
  assert.ok(!extPanel.includes('ext-tool-mini'), '不应再保留自定义的 ext-tool-mini 小按钮样式')
  assert.ok(!extPanel.includes('ext-tool-link'), '不应再保留自定义的文字链接按钮样式')
  // 与同级 tab 对齐的关键样式值
  assert.ok(extPanel.includes('padding: 8px 14px'), '工具栏内边距应与 sk-toolbar 一致')
  assert.ok(extPanel.includes('#4a80f0'), '主色应为 #4a80f0（与全 GUI 一致）')
  assert.ok(extPanel.includes('border-bottom: 1px solid #e2e8f0'), '描边应与同级 tab 一致')
  assert.ok(extPanel.includes("ui-monospace, 'JetBrains Mono', monospace"), '等宽字体应与同级 tab 一致')
  assert.ok(extPanel.includes('.et-body::-webkit-scrollbar'), '滚动条应自定义（与同级 tab 一致）')
  // 弹窗遮罩沿用 AiAgentPanel 的 ai-rename-mask 观感（rgba(15,23,42,.35)）
  assert.ok(extPanel.includes('rgba(15, 23, 42, .35)'), '弹窗遮罩应与面板内其它弹窗一致')
})

test('外部工具数据走 aiConfigBus 模块级缓存（切 tab 不闪空白）', () => {
  assert.ok(bus.includes('cacheExtToolData'), 'aiConfigBus 应导出缓存写入')
  assert.ok(bus.includes('getCachedExtToolData'), 'aiConfigBus 应导出缓存读取')
  assert.ok(extPanel.includes('getCachedExtToolData()'), '面板挂载应先用缓存渲染')
})
