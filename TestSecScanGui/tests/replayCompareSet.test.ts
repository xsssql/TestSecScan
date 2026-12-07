/**
 * replayCompareSet.test.ts —— 重放模块「对比包 / 录制包」数组护栏
 * （2026-10-26 引入；2026-10-28 改为按发送实例 uid 绑定）
 *
 * 用户需求（2026-10-28）：
 *   ① 每点一次「发送」就是一个新的发送实例（sendUid）；右键「添加到对比包」绑定的是
 *      **当前这次发送的实例**，不是数据包的 IdeTraffic。重发（内容已改）后是新实例，
 *      右键菜单必须回到「添加到对比包」——只有数组里存在的 uid 才显示「从对比包中移除」。
 *   ② 自动对比前面新增下拉框：「录制包 / 对比包」是两个**完全独立**的全局数组
 *      （跨左侧树全部分组共享），下拉框决定「上一个/下一个」翻哪个数组，× 清空当前数组。
 *   ③ 点「录制」→ 下拉框切到录制包；点「添加到对比包」→ 切到对比包。
 *   ④ 导航切换的是发送实例：装载该实例当时的请求/响应快照（只读）。
 *
 * 本用例锁：
 *   - 纯函数（compareSet.ts）：实例查找 / 序列解析 / 录制数组派生 / 基线配对 / 相邻配对；
 *   - ReplayHTTP.vue 接线：uid 成员判定、实例快照、下拉框与导航、清空、只读预览；
 *   - ReplayModule.vue：非录制实例不落盘；
 *   - 中英文案键齐备且语言包指纹未漂移。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import { packFingerprint } from '../electron/eleMain/langPack.ts'
import {
  collectRecordedEntries, compareTargetEntry, findInstanceByUid, resolveInstanceEntries,
} from '../src/components/js/utils/compareSet.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const httpVue = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')
const replayModule = read('../src/components/ReplayModule.vue')
const hlightCss = read('../src/components/css/HlightHttpEditor.css')
const replayCss = read('../src/components/css/ReplayHTTP.css')
const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
const en = JSON.parse(read('../GuiConfig/language/en.json'))

// ── 纯函数：发送实例数组 ──────────────────────────────────────────────

const groups = [
  {
    packets: [
      {
        IdeTraffic: 'A', name: 'a', recordings: [
          { uid: 'u1', id: 'r1', recorded: true,  time: 1, requestText: 'GET /a', responseText: 'HTTP/1.1 200' },
          { uid: 'u2', id: 'r2', recorded: false, time: 2, requestText: 'GET /b', responseText: '' },
        ],
      },
      {
        IdeTraffic: 'B', name: 'b', recordings: [
          { uid: 'u3', id: 'r3', recorded: true, time: 3, requestText: 'GET /c', responseText: 'HTTP/1.1 404' },
        ],
      },
    ],
  },
  { packets: [{ IdeTraffic: 'C', name: 'c', recordings: [] }] },
]

test('findInstanceByUid：跨分组按发送实例 uid 查找，找不到返回 null', () => {
  const hit = findInstanceByUid(groups, 'u2')
  assert.equal(hit?.pkt.IdeTraffic, 'A', 'u2 属于数据包 A')
  assert.equal(hit?.inst.requestText, 'GET /b')
  assert.equal(findInstanceByUid(groups, 'GONE'), null)
  assert.equal(findInstanceByUid(groups, ''), null)
})

test('resolveInstanceEntries：按加入顺序解析对比序列，已删除的实例剔除', () => {
  const entries = resolveInstanceEntries(['u3', 'GONE', 'u1'], groups)
  assert.deepEqual(entries.map((e) => e.uid), ['u3', 'u1'], '顺序保持加入顺序，GONE 被剔除')
  assert.equal(entries[0].pkt.IdeTraffic, 'B')
})

test('collectRecordedEntries：录制包数组是全局的（跨分组），按时间升序，排除 recorded=false', () => {
  const entries = collectRecordedEntries(groups)
  assert.deepEqual(entries.map((e) => e.uid), ['u1', 'u3'], '只收 recorded=true，按 time 升序')
  assert.ok(!entries.some((e) => e.uid === 'u2'), '仅对比用的实例不属于录制包')
})

test('未设基线：相邻两两对比（第1↔第2、第2↔第3），第一个实例无目标', () => {
  const uids = ['u1', 'u2', 'u3']
  assert.equal(compareTargetEntry(uids, groups, '', 'u1'), null, '第一个实例没有前一个可比')
  assert.equal(compareTargetEntry(uids, groups, '', 'u2')?.uid, 'u1')
  assert.equal(compareTargetEntry(uids, groups, '', 'u3')?.uid, 'u2')
  assert.equal(compareTargetEntry(uids, groups, '', 'X'), null, '不在序列里的实例无目标')
})

test('设基线：序列里所有实例（除基线自己）都与基线对比；基线失效回落相邻', () => {
  const uids = ['u1', 'u2', 'u3']
  assert.equal(compareTargetEntry(uids, groups, 'u2', 'u2'), null, '基线自己不标差异')
  assert.equal(compareTargetEntry(uids, groups, 'u2', 'u1')?.uid, 'u2')
  assert.equal(compareTargetEntry(uids, groups, 'u2', 'u3')?.uid, 'u2')
  assert.equal(compareTargetEntry(uids, groups, 'GONE', 'u3')?.uid, 'u2', '基线已删 → 相邻配对')
})

// ── ReplayHTTP.vue 接线护栏 ──────────────────────────────────────────

test('对比包成员按发送实例 uid 判定（不按 IdeTraffic）', () => {
  assert.match(httpVue, /const compareUids = ref<string\[\]>\(\[\]\)/, '对比序列必须存发送实例 uid')
  const fn = httpVue.match(/const activeInCompareSet = computed<boolean>\(\(\) => \{[\s\S]*?\n\}\)/)
  assert.ok(fn, '找不到 activeInCompareSet')
  assert.match(fn[0], /currentViewedUid/, '成员判定必须基于当前查看的实例')
  assert.match(fn[0], /compareUids\.value\.includes/, '成员判定必须查 uid 数组')
  assert.doesNotMatch(fn[0], /IdeTraffic/, '不得再按 IdeTraffic 判定（重发后是新实例）')
})

test('添加/移除对比包：加入当前查看实例的 uid，移除只移除当前实例', () => {
  const addFn = httpVue.match(/function addToCompareSet\(\): void \{[\s\S]*?\n\}/)
  assert.ok(addFn, '找不到 addToCompareSet')
  assert.match(addFn[0], /currentOperationInstance\(\)/, '必须取当前查看的发送实例（预览中=预览实例）')
  assert.match(addFn[0], /compareUids\.value = \[\.\.\.compareUids\.value, cur\.uid\]/, '按 uid 追加')
  assert.match(addFn[0], /navSource\.value = 'compare'/, '添加后下拉框切到对比包数组')

  const rmFn = httpVue.match(/function removeFromCompareSet\(\): void \{[\s\S]*?\n\}/)
  assert.ok(rmFn, '找不到 removeFromCompareSet')
  assert.match(rmFn[0], /currentViewedUid\.value/, '移除的是当前查看的实例')
  assert.match(rmFn[0], /u !== uid/, '按 uid 过滤')
})

test('每次发送生成新实例并落快照：beginRecording 无条件记录 + sendUid 重新生成', () => {
  const sendFn = httpVue.match(/async function sendRequest\(\): Promise<void> \{[\s\S]*?\n\}/)
  assert.ok(sendFn, '找不到 sendRequest')
  assert.match(sendFn[0], /pkt\.sendUid = newSendUid\(\)/, '发送时必须重新生成 sendUid')
  assert.match(sendFn[0], /pkt\.sendNo = \(Number\(pkt\.sendNo\) \|\| 0\) \+ 1/, '发送时必须递增发送序号')
  assert.match(sendFn[0], /beginRecording\(pkt, compareText, rawBase64\)/, '发送时必须落实例快照')
  assert.doesNotMatch(sendFn[0], /compareBaselineId/, '基线不再在发送时被清空（绑定的是实例快照）')
})

test('实例快照字段：uid / recorded / pktId，修剪时保护被引用实例', () => {
  const beginFn = httpVue.match(/function beginRecording\(pkt: any, requestText: string, requestB64: string\): any \{[\s\S]*?\n\}/)
  assert.ok(beginFn, '找不到 beginRecording')
  for (const field of ['uid', 'pktId', 'pktName', 'sendNo', 'recorded', 'requestText', 'requestB64']) {
    assert.match(beginFn[0], new RegExp(`${field}`), `快照必须包含 ${field}`)
  }
  assert.match(beginFn[0], /recorded: recordEnabled\.value/, '录制开关决定是否进入录制包数组')
  const trimFn = httpVue.match(/function trimRecordings\(pkt: any\): number \{[\s\S]*?\n\}/)
  assert.ok(trimFn, '找不到 trimRecordings')
  assert.match(trimFn[0], /isInstInUse/, '修剪必须跳过对比/预览引用的实例')
})

test('数组下拉框：两个来源 + 计数 + 清空 + 条目列表', () => {
  assert.match(httpVue, /class="replay-array-picker"/, '缺少数组下拉框容器')
  assert.match(httpVue, /class="array-picker-btn"/, '缺少下拉按钮')
  assert.match(httpVue, /\$t\('Replay\.Array\.Title'\)/, '缺少下拉框提示文案')
  assert.match(httpVue, /navSource === 'record'/, '缺少录制包来源')
  assert.match(httpVue, /navSource === 'compare'/, '缺少对比包来源')
  assert.match(httpVue, /@click\.stop="clearNavArray"/, '缺少 × 清空按钮')
  assert.match(httpVue, /\$t\('Replay\.Array\.ClearTip'\)/, '清空按钮缺少提示文案')
  assert.match(httpVue, /class="array-dropdown"/, '缺少下拉菜单')
  assert.match(httpVue, /v-for="\(e, i\) in navEntries"/, '下拉菜单必须列出数组条目')
  assert.match(httpVue, /pickNavEntry\(e\.uid\)/, '点条目必须按 uid 打开实例')
})

test('下拉框与右侧按钮联动：录制 → 录制包；添加对比 → 对比包', () => {
  const recFn = httpVue.match(/function toggleRecord\(\): void \{[\s\S]*?\n\}/)
  assert.ok(recFn, '找不到 toggleRecord')
  assert.match(recFn[0], /navSource\.value = 'record'/, '开启录制后下拉框切到录制包')
  const addFn = httpVue.match(/function addToCompareSet\(\): void \{[\s\S]*?\n\}/)
  assert.match(addFn![0], /navSource\.value = 'compare'/, '添加对比包后下拉框切到对比包')
})

test('导航沿当前数组切换发送实例（跨包时经 select-packet 交回父组件）', () => {
  assert.match(httpVue, /const navEntries = computed<any\[\]>/, '缺少当前数组计算属性')
  assert.match(httpVue, /function navGoto\(dir: 1 \| -1\): void/, '缺少导航函数')
  assert.match(httpVue, /function gotoInstance\(uid: string\): Promise<void>/, '缺少打开实例函数')
  assert.match(httpVue, /pendingPreviewUid = uid/, '跨包预览必须暂存待加载实例')
  assert.match(httpVue, /emit\('select-packet', found\.pkt\.IdeTraffic\)/, '跨包切换必须通过 select-packet')
  assert.match(httpVue, /await applyInstancePreview\(wantedPreview\)/, '切包 watch 装载完实时内容后必须进入预览')
  assert.match(replayModule, /@select-packet="selectPacket"/, '父组件必须接线 select-packet')
})

test('历史预览按实例 uid 装载：只读、横幅、回实时', () => {
  assert.match(httpVue, /const previewUid\s*= ref<string \| null>\(null\)/, '缺少预览实例 uid 状态')
  assert.match(httpVue, /const isViewingHistory = computed<boolean>\(\(\) => previewUid\.value !== null\)/, '预览判定必须基于 uid')
  assert.match(httpVue, /const previewInst = computed<any \| null>/, '缺少预览实例计算属性')
  assert.match(httpVue, /async function applyInstancePreview\(uid: string\): Promise<void>/, '缺少实例预览装载函数')
  assert.match(httpVue, /setReqReadOnly\(true\)/, '预览必须把请求编辑器设为只读')
  assert.match(httpVue, /v-if="isViewingHistory && previewInst"/, '横幅必须基于预览实例')
  assert.match(httpVue, /@click\.stop="gotoLive"/, '缺少回到实时按钮')
  // 预览内容绝不能回写实时包
  const syncFn = httpVue.match(/function syncEditorToPacket\(IdeTraffic: string \| number\): void \{[\s\S]*?\n\}/)
  assert.ok(syncFn, '找不到 syncEditorToPacket')
  assert.match(syncFn![0], /if \(isViewingHistory\.value\) return/, '历史预览不得回写实时包')
})

test('对比差异按实例快照取内容（同一包重发多次各用各的快照）', () => {
  assert.match(httpVue, /async function entrySideText\(entry: any, side: 'request' \| 'response'\)/, '缺少实例快照取文本函数')
  assert.match(httpVue, /const ctx: any = viewedDiffContext\(\)/, 'applyCompareDiff 必须取视图差异上下文')
  assert.match(httpVue, /entrySideText\(entries\[pos\], side\)/, '并排视图左栏必须用实例快照')
  assert.match(httpVue, /entrySideText\(entries\[pos \+ 1\], side\)/, '并排视图右栏必须用实例快照')
  assert.match(hlightCss, /\.replay-cmp-diff-hl/, '蓝色胶囊样式必须存在')
})

test('两套差异规则：录制包相邻/基线，对比包基线/相邻，且高亮颜色不同', () => {
  // 录制包：优先录制基线，否则相邻（第一个与下一个比）
  assert.match(httpVue, /const recordBaselineUid\s*=\s*ref<string>\(''\)/, '缺少录制包基线状态')
  const ctxFn = httpVue.match(/function viewedDiffContext\(\)[\s\S]*?\n\}/)
  assert.ok(ctxFn, '缺少 viewedDiffContext')
  assert.match(ctxFn[0], /recordBaselineUid\.value/, '录制包必须支持自己的基线')
  assert.match(ctxFn[0], /compareBaselineUid\.value/, '对比包必须支持自己的基线')
  assert.match(ctxFn[0], /entries\[idx - 1\]/, '未设基线时与相邻上一个对比')
  assert.match(ctxFn[0], /entries\[idx \+ 1\]/, '第一个实例与下一个对比（保证能看到差异）')
  // 两种颜色：录制=金黄 replay-diff-hl，对比=蓝青 replay-cmp-diff-hl
  const markFn = httpVue.match(/function markCompareSide\([\s\S]*?\n\}/)
  assert.ok(markFn, '缺少 markCompareSide')
  assert.match(markFn[0], /source === 'record' \? 'replay-diff-hl' : 'replay-cmp-diff-hl'/, '两种来源必须用不同高亮颜色')
  assert.match(markFn[0], /const cls: string/, '高亮类名必须按来源计算')
  // 预览中也允许设置基线（操作对象是明确的发送实例）
  const baseFn = httpVue.match(/function setCompareBaseline\(\): void \{[\s\S]*?\n\}/)
  assert.ok(baseFn, '找不到 setCompareBaseline')
  assert.match(baseFn[0], /recordBaselineUid\.value = activeIsBaseline\.value \? '' : cur\.uid/, '录制包基线设置')
  assert.match(httpVue, /const baselineMenuLabel = computed<string>/, '右键基线文案必须按来源切换')
  assert.match(httpVue, /Replay\.Array\.SetRecordBaseline/, '缺少录制包基线文案键')
})

test('数组下拉框样式与清空/空态样式齐备', () => {
  assert.match(replayCss, /\.array-picker-btn\b/, '缺少下拉按钮样式')
  assert.match(replayCss, /\.array-dropdown\b/, '缺少下拉菜单样式')
  assert.match(replayCss, /\.array-item\b/, '缺少条目样式')
  assert.match(replayCss, /\.array-empty\b/, '缺少空态样式')
})

test('清空数组：录制包只清 recorded 快照，对比包清空序列并复位差异', () => {
  const fn = httpVue.match(/function clearNavArray\(\): void \{[\s\S]*?\n\}/)
  assert.ok(fn, '找不到 clearNavArray')
  assert.match(fn[0], /r\.recorded === false/, '录制包清空必须保留仅对比用的快照')
  assert.match(fn[0], /compareUids\.value = \[\]/, '对比包清空序列')
  assert.match(fn[0], /compareBaselineUid\.value = ''/, '清空时复位基线')
  assert.match(fn[0], /compareDiffOn\.value = false/, '清空时关闭差异显示')
})

test('模板不得再出现未定义的 cmpNavEntries（2026-10-28 崩溃回归）', () => {
  assert.doesNotMatch(httpVue, /cmpNavEntries/, '旧导航变量已移除，避免再次 undefined.length 崩溃')
  assert.doesNotMatch(httpVue, /compareIds/, '旧 IdeTraffic 序列已移除')
})

test('非录制实例不落盘：saveAllToStorage 只保存 recorded !== false 的快照', () => {
  assert.match(replayModule, /recordings:\s+\(p\.recordings \|\| \[\]\)\.filter\(\(r: any\) => r && r\.recorded !== false\)/,
    '仅对比用的临时快照不得写入 replay_groups.json')
})

test('录制包快照也能加入对比包：菜单文案只看当前实例 uid 是否在 compareUids', () => {
  // ① 对比包菜单必须在 !isCurrentPaneHexMode 模板之外：
  //    录制包快照 / 历史预览 / Hex 视图右键都要能「添加到对比包」
  const hexOpen = httpVue.indexOf('v-if="!isCurrentPaneHexMode"')
  const hexClose = httpVue.indexOf('</template>', hexOpen)
  const compareMenu = httpVue.indexOf('ctxToggleCompareMember()')
  assert.ok(hexOpen >= 0 && hexClose > hexOpen && compareMenu > hexClose,
    '对比包菜单必须在 Hex-only 模板之外（录制包/历史预览也要能右键添加）')

  // ② 文案判定只按 compareUids 成员关系，不得掺入 recorded / 来源判断
  const memberFn = httpVue.slice(
    httpVue.indexOf('const activeInCompareSet'),
    httpVue.indexOf('const compareMemberMenuLabel'),
  )
  assert.match(memberFn, /compareUids\.value\.includes\(uid\)/)
  assert.doesNotMatch(memberFn, /recorded|viewedSourceKind|previewUid/)
  assert.match(httpVue,
    /activeInCompareSet\.value \? t\('Replay\.CompareSet\.Remove'\) : t\('Replay\.CompareSet\.Add'\)/)

  // ③ 加入动作作用对象是「当前查看的实例」：录制包预览时就是该快照的 uid
  const addFn = httpVue.slice(
    httpVue.indexOf('function addToCompareSet'),
    httpVue.indexOf('function removeFromCompareSet'),
  )
  assert.match(addFn, /currentOperationInstance\(\)/)
  assert.match(addFn, /compareUids\.value = \[\.\.\.compareUids\.value, cur\.uid\]/)
})

// ── 语言包 ───────────────────────────────────────────────────────────

test('语言包：新键中英齐备、en 无中文、指纹与内容一致', () => {
  const need = [
    'Replay.Array.Title', 'Replay.Array.Record', 'Replay.Array.Compare',
    'Replay.Array.ClearTip', 'Replay.Array.Empty', 'Replay.Array.EmptyTip',
    'Replay.Array.NotInList', 'Replay.Array.ViewingTip',
    'Replay.Array.PrevTip', 'Replay.Array.NextTip',
    'Replay.Array.SetRecordBaseline', 'Replay.Array.UnsetRecordBaseline',
    'Replay.CompareSet.Add', 'Replay.CompareSet.Remove',
    'Replay.History.Viewing', 'Replay.History.BackToLive',
  ]
  const flat = (obj: any, prefix = '', out: Record<string, string> = {}) => {
    for (const [k, v] of Object.entries(obj || {})) {
      const key = prefix ? `${prefix}.${k}` : k
      if (v && typeof v === 'object') flat(v, key, out)
      else out[key] = String(v)
    }
    return out
  }
  const cnFlat = flat(cn)
  const enFlat = flat(en)
  for (const key of need) {
    assert.equal(typeof cnFlat[key], 'string', `cn 缺少 ${key}`)
    assert.equal(typeof enFlat[key], 'string', `en 缺少 ${key}`)
    assert.doesNotMatch(enFlat[key], /[\u4e00-\u9fff]/, `en.${key} 不得含中文`)
    const cnVars = [...cnFlat[key].matchAll(/\{(\w+)\}/g)].map((m) => m[1]).join(',')
    const enVars = [...enFlat[key].matchAll(/\{(\w+)\}/g)].map((m) => m[1]).join(',')
    assert.equal(enVars, cnVars, `${key} 中英占位符序列必须一致`)
  }
  assert.equal(cn._packVersion, packFingerprint(cn), 'cn 包指纹必须与内容一致')
  assert.equal(en._packVersion, packFingerprint(en), 'en 包指纹必须与内容一致')
})
