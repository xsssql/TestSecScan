/**
 * 「发送到 爆破列表」全链路护栏（3.538）
 *
 * 覆盖：
 *   - bruteSend.ts 纯函数：textToBase64 往返、parseMethodFromRequest、sendPacketToBrute 事件+切页签
 *   - 仲裁链路：BruteForceModule 不再自听 eventBus（App 统一仲裁）、acceptBrutePacket 返回布尔、
 *     BRUTE_PERSIST=false（用户要求：爆破数据不落盘，重启清空）
 *   - 动态实例段：App.vue 5000+ 段、closeBrute、静态 ref；TreeComponent「爆破」徽章节点
 *   - 各发送点接线：HTTP/SSE/WS_ScanUrl、HookTrafficList、ReplayHTTP、VulnDetailPanel、CodeAuditResultPanel
 *   - 语言包：新键中英齐备 + _packVersion 与内容指纹一致
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteSendWiring.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { textToBase64, parseMethodFromRequest, sendPacketToBrute } from '../src/components/js/utils/bruteSend.ts'
import { eventBus } from '../src/components/js/utils/eventBus.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')
const GUI = '../'

// ───────────────────────── bruteSend 纯函数 ─────────────────────────

test('textToBase64：UTF-8 字节口径往返（中文不损坏）', () => {
  const s = 'GET /login?u=admin§密码§ HTTP/1.1\r\nHost: x.com\r\n\r\n'
  const bin = Buffer.from(atob(textToBase64(s)), 'latin1').toString('utf8')
  assert.equal(bin, s)
})

test('parseMethodFromRequest：首行解析 method，解析不出返回空串', () => {
  assert.equal(parseMethodFromRequest('POST /a HTTP/1.1\r\nHost: x'), 'POST')
  assert.equal(parseMethodFromRequest('  get /a'), '')
  assert.equal(parseMethodFromRequest(''), '')
})

test('sendPacketToBrute：发 eventBus 载荷 + window ai-goto-brute 切页签事件', () => {
  let got: any = null
  const off = () => eventBus.off('newTask:sendToBrute', onPkt)
  const onPkt = (p: any) => { got = p }
  eventBus.on('newTask:sendToBrute', onPkt)
  const winEvents: string[] = []
  ;(globalThis as any).window = { dispatchEvent: (e: any) => { winEvents.push(e.type) } }
  try {
    sendPacketToBrute({ requestText: 'GET / HTTP/1.1', rawBase64: 'AAA=' })
    sendPacketToBrute(null) // 非法载荷静默忽略
  } finally {
    off()
    delete (globalThis as any).window
  }
  assert.deepEqual(got, { requestText: 'GET / HTTP/1.1', rawBase64: 'AAA=' })
  assert.deepEqual(winEvents, ['ai-goto-brute'])
})

// ───────────────────────── 接收端 / 仲裁 ─────────────────────────

test('BruteForceModule：不再自听 eventBus（3.538 起由 App 统一仲裁），expose acceptBrutePacket', () => {
  const vue = read(GUI + 'src/components/BruteForceModule.vue')
  assert.ok(!vue.includes("eventBus.on('newTask:sendToBrute'"), '模块不得自听广播事件（多实例会重复吸收）')
  assert.ok(!vue.includes("eventBus.off('newTask:sendToBrute'"), '残留 off 也是死代码')
  assert.ok(vue.includes('function acceptBrutePacket(incoming: any): boolean'), '仲裁入口签名')
  assert.ok(vue.includes('defineExpose({ loadPacket, acceptBrutePacket, openStressTab })'), '必须暴露给 App 调用（含压力测试子页签入口）')
  // 步骤①"已有内容"判定必须走 stepHasContent：出厂示例占位（defaultStep 模板）不算内容，
  // 否则新会话里静态实例永远非空 → 每次发送都新建动态实例（3.538 真机测试踩坑）
  assert.ok(vue.includes('if (stepHasContent(steps.value[0])) return false'), '非空必须拒绝吸收')
  assert.ok(vue.includes('const PLACEHOLDER_TEMPLATE = defaultStep'), '出厂占位模板要参与判定')
  assert.ok(vue.includes('t !== PLACEHOLDER_TEMPLATE'), '非占位模板视为真实内容')
  assert.ok(vue.includes('initialPacket'), '动态实例初始载荷 prop')
})

test('BruteForceModule：BRUTE_PERSIST=false（用户要求爆破数据不落盘，重启清空）', () => {
  const vue = read(GUI + 'src/components/BruteForceModule.vue')
  assert.match(vue, /const BRUTE_PERSIST = false/)
  assert.match(vue, /if \(!BRUTE_PERSIST\) \{/, 'saveConfig 必须先过开关')
  assert.match(vue, /if \(!BRUTE_PERSIST\) return\s+\/\/ 3\.538/, 'loadConfig 启动不读旧文件')
})

test('App.vue：5000+ 动态爆破段 + 仲裁/关闭函数 + 静态实例 ref + eventBus 接线', () => {
  const vue = read(GUI + 'src/App.vue')
  assert.match(vue, /const BRUTE_DYNAMIC_BASE = 5000/, '段基址（1000/2000/3000/4000/7000 已占用）')
  assert.ok(vue.includes('function handleSendToBrute(payload: any)'), '仲裁函数')
  assert.ok(vue.includes("eventBus.on('newTask:sendToBrute', handleSendToBrute)"), 'App 是唯一接收方')
  assert.ok(vue.includes("eventBus.off('newTask:sendToBrute', handleSendToBrute)"), '卸载时注销')
  assert.match(vue, /<BruteForceModule ref="staticBruteRef"/, '静态实例仲裁第一优先')
  assert.ok(vue.includes(':initial-packet="b.packet"'), '动态实例挂载吸收初始载荷')
  assert.ok(vue.includes('function closeBrute(ide: string)'), '树上 × 关闭动态实例')
  assert.match(vue, /selectTab\(lastBruteTab\)/, 'ai-goto-brute 切到仲裁落点')
})

test('TreeComponent：viewingBrutes 节点 + 「爆破」徽章 + 关闭转发', () => {
  const vue = read(GUI + 'src/components/TreeComponent.vue')
  assert.ok(vue.includes('node-badge-brute'), '新徽章类')
  assert.ok(vue.includes('$t(\'Tree.Badge.Brute\')'), '徽章文案键')
  assert.ok(vue.includes('viewingBrutes: ScanResult[]'), 'props 声明')
  assert.ok(vue.includes('@click="selectTab(5000 + index)"'), '点击切 5000+ 段')
  assert.ok(vue.includes('emit("closeBrute", ide)'), '关闭转发')
})

// ───────────────────────── 各发送点 ─────────────────────────

test('HTTP_ScanUrl：表格行与编辑器两处右键都有发送到爆破', () => {
  const vue = read(GUI + 'src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue')
  for (const fn of ['function sendRowToBrute()', 'function sendCurrentRowToBrute()']) assert.ok(vue.includes(fn), fn)
  assert.ok((vue.match(/common\.sendToBrute/g) || []).length >= 2, '两处菜单项')
})

test('SSE/WS_ScanUrl：行右键发送到爆破（仅握手行，非握手提示）', () => {
  const sse = read(GUI + 'src/components/subcomponent/NewWebTask/SSE_ScanUrl.vue')
  const ws = read(GUI + 'src/components/subcomponent/NewWebTask/WS_ScanUrl.vue')
  for (const [vue, fn] of [[sse, 'function sseSendToBrute()'], [ws, 'function wsSendToBrute()']] as const) {
    assert.ok(vue.includes(fn), fn)
    assert.ok(vue.includes('NewWebTask.BruteHandshakeOnly'), '非握手行提示键')
    assert.ok(vue.includes('Number(row.StatusType) !== 0'), '握手行判定（StatusType=0）')
  }
})

test('HookTrafficList：请求/响应编辑器右键都补齐「发送到重放」+「发送到爆破列表」', () => {
  const vue = read(GUI + 'src/components/subcomponent/Hook/HookTrafficList.vue')
  assert.ok(vue.includes('const ctxSendToReplay'), '补齐发送到重放')
  assert.ok(vue.includes('const ctxSendToBrute'), '发送到爆破')
  assert.ok(vue.includes("newTask:sendToReplayRaw'"), '重放走 raw 路径')
  // 两处菜单项必须同时覆盖 editor1/editor2（发送的永远是配对请求，见代码注释）
  assert.equal((vue.match(/ctxMenu\.target === 'editor1' \|\| ctxMenu\.target === 'editor2'" class="hook-menu-item" @click="ctxSendTo/g) || []).length, 2, '重放/爆破两项都要覆盖两个编辑器')
})

test('ReplayHTTP：编辑器右键接入既有 sendToBruteForce（请求/响应两侧都可发起）', () => {
  const vue = read(GUI + 'src/components/subcomponent/Replay/ReplayHTTP.vue')
  assert.ok(vue.includes('function sendToBruteForce()'), '既有函数仍在')
  assert.ok(vue.includes('@click="sendToBruteForce(); editorCtx.show=false"'), '右键菜单接入')
  assert.ok(!vue.includes("v-if=\"editorCtx.type === 'request'\" class=\"ctx-item\" @click=\"sendToBruteForce()"), '不得只限请求侧（响应侧右键也应可发起，发送的是配对请求）')
  // $alert 必须导入：函数用了 $alert 但历史上漏了 import（运行时会 ReferenceError），3.538 一并修复
  assert.ok(vue.includes('import { $alert } from'), '$alert 必须显式导入')
})

test('所有改动文件：$alert 使用处必须有对应 import（防再漏）', () => {
  for (const rel of [
    'src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue',
    'src/components/subcomponent/NewWebTask/SSE_ScanUrl.vue',
    'src/components/subcomponent/NewWebTask/WS_ScanUrl.vue',
    'src/components/subcomponent/Hook/HookTrafficList.vue',
    'src/components/subcomponent/ScanResult/VulnDetailPanel.vue',
    'src/components/CodeAuditResultPanel.vue',
    'src/components/subcomponent/VulnList/VulnTestConfig.vue',
    'src/components/subcomponent/Replay/ReplayHTTP.vue',
  ]) {
    const vue = read(GUI + rel)
    if (vue.includes('$alert')) {
      assert.ok(/import \{[^}]*\$alert[^}]*\} from/.test(vue), `${rel} 用了 $alert 但没有 import`)
    }
  }
})

test('VulnDetailPanel：请求+响应共四个编辑器都挂右键（发送的永远是请求包）', () => {
  const vue = read(GUI + 'src/components/subcomponent/ScanResult/VulnDetailPanel.vue')
  // v-show 有 4 个编辑器容器（单屏/分屏 × 请求/响应），逐个挂 contextmenu；
  // 3.567 起每个调用都带**侧别**（标准编辑动作要作用于右键那一侧的编辑器）
  assert.equal((vue.match(/openPktCtxMenu\(\$event, 'req'\)/g) || []).length, 2, '请求侧（单屏/分屏）各挂一处')
  assert.equal((vue.match(/openPktCtxMenu\(\$event, 'resp'\)/g) || []).length, 2, '响应侧（单屏/分屏）各挂一处')
  // 且必须覆盖 respEditorSingle / respEditorSplit 两处响应侧
  const respSingleAt = vue.indexOf('respEditorSingle')
  const ctxBeforeRespSingle = vue.lastIndexOf('openPktCtxMenu($event, ', respSingleAt)
  assert.ok(ctxBeforeRespSingle > 0, '响应单屏编辑器（前一个容器）已挂')
  const respSplitAt = vue.indexOf('respEditorSplit')
  const ctxBeforeRespSplit = vue.lastIndexOf('openPktCtxMenu($event, ', respSplitAt)
  assert.ok(ctxBeforeRespSplit > respSingleAt, '响应分屏编辑器（前一个容器）已挂')
  assert.ok(vue.includes('function pktCtxSendReplay()'), '发送到重放')
  assert.ok(vue.includes('function pktCtxSendBrute()'), '发送到爆破')
  assert.ok(vue.includes("newTask:sendToReplayRaw'"), '重放走 raw 路径')
  // 发送内容取的是**请求**编辑器（响应侧右键也发请求，与拦截页签 3.523 口径一致）
  assert.match(vue, /function pktCtxRequestText\(\): string \{\s*const text = String\(getCurrentReqEditor\(\)\?\.getValue\(\) \|\| ''\)\.trim\(\)/, '取请求编辑器内容')
})

test('CodeAuditResultPanel：POC 报文右键复用标题栏两按钮函数（请求/响应两个子页签都显示）', () => {
  const vue = read(GUI + 'src/components/CodeAuditResultPanel.vue')
  assert.ok(vue.includes('function openPktCtxMenu('), '菜单开关')
  assert.ok(vue.includes('pktCtx.show = false; sendPacketToReplay(curPacket)'), '复用发送到重放')
  assert.ok(vue.includes('pktCtx.show = false; sendPacketToBrute(curPacket)'), '复用发送到爆破')
  assert.ok(!vue.includes('<template v-if="aiSubTab === \'req\'">\n                      <div class="car-ctx-item"'), '两子页签都要显示（不得只限请求页）')
})

test('VulnTestConfig（漏洞列表>测试配置）：请求/响应两个编辑器都挂右键，发的是请求包', () => {
  const vue = read(GUI + 'src/components/subcomponent/VulnList/VulnTestConfig.vue')
  // 3.567 起每个调用都带**侧别**（标准编辑动作要作用于右键那一侧的编辑器）
  assert.equal((vue.match(/openPktCtxMenu\(\$event, 'req'\)/g) || []).length, 1, '请求侧挂一处')
  assert.equal((vue.match(/openPktCtxMenu\(\$event, 'resp'\)/g) || []).length, 1, '响应侧挂一处')
  assert.ok(vue.includes('function pktCtxSendReplay()'), '发送到重放')
  assert.ok(vue.includes('function pktCtxSendBrute()'), '发送到爆破')
  assert.match(vue, /function pktCtxRequestText\(\): string \{\s*const text = String\(editorReq\?\.getValue\(\)/, '取请求编辑器内容')
})

// ───────────────────────── 语言包 ─────────────────────────

test('语言包：新键中英齐备、英文无中文、占位符不缺失', () => {
  const cn = JSON.parse(read(GUI + 'GuiConfig/language/cn.json'))
  const en = JSON.parse(read(GUI + 'GuiConfig/language/en.json'))
  const get = (tree: any, path: string) => path.split('.').reduce((a, k) => (a == null ? a : a[k]), tree)
  for (const k of ['common.sendToBrute', 'Tree.Badge.Brute', 'Tree.Hint.CloseBrute',
                   'NewWebTask.BruteHandshakeOnly', 'Brute.Alert.PersistOff']) {
    const c = get(cn, k), e = get(en, k)
    assert.ok(typeof c === 'string' && c.trim(), `cn.${k} 缺失`)
    assert.ok(typeof e === 'string' && e.trim(), `en.${k} 缺失`)
    assert.ok(!/[\u4e00-\u9fff]/.test(e), `en.${k} 残留中文`)
  }
  const ph = (s: string) => (s.match(/\{[a-zA-Z]+\}/g) || []).sort().join(',')
  for (const k of ['Brute.Alert.PersistOff', 'NewWebTask.BruteHandshakeOnly']) {
    assert.equal(ph(get(cn, k)), ph(get(en, k)), `占位符序列不一致：${k}`)
  }
})

test('语言包：_packVersion 与当前内容指纹一致（避免每台机器启动都白做合并回写）', async () => {
  const { packFingerprint } = await import('../electron/eleMain/langPack.ts')
  const cn = JSON.parse(read(GUI + 'GuiConfig/language/cn.json'))
  const en = JSON.parse(read(GUI + 'GuiConfig/language/en.json'))
  assert.equal(cn._packVersion, packFingerprint(cn), 'cn 包指纹')
  assert.equal(en._packVersion, packFingerprint(en), 'en 包指纹')
})
