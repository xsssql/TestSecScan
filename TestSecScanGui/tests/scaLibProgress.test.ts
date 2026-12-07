/**
 * tests/scaLibProgress.test.ts —— SCA 组件库同步进度条护栏（2026-10-29）
 *
 * 用户口径：点「增量更新 / 全量更新」后，必须在**表格上方**看到进度条；
 * 要能判断"是在跑还是卡死"（阶段、已处理量、已用时、最后进度更新）。
 *
 * 覆盖四层：
 *  ① 纯计算：百分比钳位 / 总量未知 → null / 时长与体积格式化；
 *  ② 组件接线：ScaLibPanel.vue 有进度条结构、绑定上述计算、2s 轮询、点下即显示；
 *  ③ 语言包：Prog.* 中英齐备、占位符序列一致、英文包无中文；
 *  ④ 控制器协议：ScaOfflineLibStatus 含结构化进度字段（GUI 的数据源）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  scaLibPercent, nextDisplayPercent, formatElapsed, formatMB, formatBytes, formatCount,
} from '../src/components/js/utils/scaLibProgress.ts'
import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const panelVue = read('../src/components/subcomponent/VulnList/ScaLibPanel.vue')
const panelCss = read('../src/components/css/VulnList/ScaLibPanel.css')
const ctlStatusGo = read('../../TestSecController/config/AiAgent.go')
const ctlLibGo = read('../../TestSecController/dispatch/ScaOfflineLib.go')
const ctlCloudGo = read('../../TestSecController/dispatch/ScaLibCloud.go')

const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

// ───────────────── ① 纯计算 ─────────────────

test('scaLibPercent：确定总量算百分比，未知总量返回 null', () => {
  assert.equal(scaLibPercent(0, 100), 0)
  assert.equal(scaLibPercent(50, 200), 25)
  assert.equal(scaLibPercent(100, 100), 100)
  assert.equal(scaLibPercent(0, 0), null, '总量为 0 → 不确定进度条')
  assert.equal(scaLibPercent(5, -1), null, '负总量按未知处理')
  assert.equal(scaLibPercent(500, 100), 100, 'done 超出钳到 100')
  assert.equal(scaLibPercent(-5, 100), 0, '负 done 钳到 0')
  assert.equal(scaLibPercent(Number.NaN, 100), 0, 'NaN done 按 0')
})

test('formatElapsed：mm:ss 与 h:mm:ss 边界', () => {
  assert.equal(formatElapsed(0), '00:00')
  assert.equal(formatElapsed(9), '00:09')
  assert.equal(formatElapsed(75), '01:15')
  assert.equal(formatElapsed(3599), '59:59')
  assert.equal(formatElapsed(3600), '1:00:00')
  assert.equal(formatElapsed(3725), '1:02:05')
  assert.equal(formatElapsed(-1), '00:00')
  assert.equal(formatElapsed(Number.NaN), '00:00')
})

test('formatMB / formatCount：下载量与条目数展示', () => {
  assert.equal(formatMB(0), '0')
  assert.equal(formatMB((1 << 20) * 12.4), '12')
  assert.equal(formatMB(-3), '0')
  assert.equal(formatCount(0), '0')
  assert.equal(formatCount(1234567), '1,234,567')
  assert.equal(formatCount(-2), '0')
})

test('nextDisplayPercent：进度条平滑推进（只向前、不越过真实值）', () => {
  assert.equal(nextDisplayPercent(null, 50), 50, '首帧直达目标')
  assert.equal(nextDisplayPercent(10, 50), 14, '按差值 1/10 推进（至少 1）')
  assert.equal(nextDisplayPercent(49, 50), 50, '接近目标时收尾到目标')
  assert.equal(nextDisplayPercent(60, 50), 50, '目标回退时跟随真实值（不虚增）')
  assert.equal(nextDisplayPercent(10, null), null, '目标未知 → 流动条')
  assert.equal(nextDisplayPercent(null, 120), 100, '钳到 100')
  assert.equal(nextDisplayPercent(null, -5), 0, '钳到 0')
})

test('formatBytes：K/M/G 自适应（进度条要显示已下载 KB 与总大小）', () => {
  assert.equal(formatBytes(0), '0 B')
  assert.equal(formatBytes(512), '512 B')
  assert.equal(formatBytes(2048), '2.0 KB')
  assert.equal(formatBytes(256 * 1024), '256.0 KB')
  assert.equal(formatBytes(Math.round(1.2 * 1024 * 1024)), '1.2 MB')
  assert.equal(formatBytes(5.8 * 1024 * 1024), '5.8 MB')
  assert.equal(formatBytes(2.5 * 1024 * 1024 * 1024), '2.50 GB')
  assert.equal(formatBytes(-1), '0 B')
  assert.equal(formatBytes(Number.NaN), '0 B')
})

// ───────────────── ② 组件接线 ─────────────────

test('ScaLibPanel：进度条为单行（进度条 + 百分比 + 已下载/总大小），细节收进 title', () => {
  assert.match(panelVue, /class="scalib-progress-pct"/, '显示百分比文本')
  assert.match(panelVue, /class="scalib-progress-size"/, '显示已下载/总大小')
  assert.match(panelVue, /:title="syncHoverTitle"/, '阶段/已用时/心跳收进悬停提示')
  assert.ok(!panelVue.includes('scalib-progress-foot'), '不再渲染底部门槛行（高度过高）')
  assert.ok(!panelVue.includes('scalib-progress-head'), '不再渲染标题/阶段行')
  assert.match(panelCss, /min-height:\s*22px/, '行高约 22px')
})

test('ScaLibPanel：进度条位于表格上方，且总量未知时用流动条', () => {
  const progressIdx = panelVue.indexOf('class="scalib-progress"')
  const tableIdx = panelVue.indexOf('class="scalib-table-wrap"')
  assert.ok(progressIdx > 0, '模板必须渲染进度条区块')
  assert.ok(tableIdx > progressIdx, '进度条必须在列表容器之前（表格上方）')
  assert.match(panelVue, /v-if="status\.syncing"/, '非同步中不显示进度条')
  assert.match(panelVue, /:class="\{ 'is-indeterminate': displayPercent === null \}"/, '总量未知画流动条（平滑显示值）')
  assert.match(panelVue, /scalib-progress-fill/, '存在填充条元素')
  assert.match(panelVue, /syncElapsedText/, '展示已用时')
  assert.match(panelVue, /syncUpdatedText/, '展示最后进度更新（心跳）')
})

test('ScaLibPanel：点击触发立即显示 + 同步中 2s 轮询', () => {
  assert.match(panelVue, /syncing: true, syncMode: mode, syncPhase: 'prepare'/, '点击后乐观置位，不等首次回执')
  assert.match(panelVue, /setTimeout\(\(\) => \{ if \(status\.value\.syncing\) loadStatus\(\) \}, 1500\)/, '同步期间 1.5s 轮询')
  assert.match(panelVue, /syncStartedAt/, '读取控制器下发的开始时间算已用时')
  assert.match(panelVue, /syncUpdatedAt/, '读取控制器下发的更新时间算心跳')
})

test('ScaLibPanel：阶段标识本地化（控制器不下发展示文案）', () => {
  for (const phase of ['prepare', 'delta', 'download', 'import', 'eco', 'query', 'fetch']) {
    assert.ok(panelVue.includes(`case '${phase}'`), `阶段 ${phase} 必须有本地化分支`)
  }
  assert.ok(panelVue.includes("t('VulnList.Sca.Prog.Phase.Eco', { eco })"), 'eco 阶段带生态名占位符')
  assert.ok(panelVue.includes("t('VulnList.Sca.Prog.Phase.DownloadEco', { eco })"), '逐生态下载阶段带生态名')
  // 导入阶段没有中间进度：必须是流动条（null），不能画 0% 假进度
  assert.match(panelVue, /if \(st\.syncPhase === 'import'\) return null/, '导入阶段画不确定进度条')
})

test('CSS：进度条轨道/填充/流动动画/百分比/大小齐全（单行）', () => {
  for (const cls of ['.scalib-progress', '.scalib-progress-track', '.scalib-progress-fill',
    '.is-indeterminate', '@keyframes scalib-indeterminate',
    '.scalib-progress-pct', '.scalib-progress-size']) {
    assert.ok(panelCss.includes(cls), `缺少样式 ${cls}`)
  }
})

// ───────────────── ③ 语言包 ─────────────────

const progKeys = [
  'Prog.TitleIncr', 'Prog.TitleFull', 'Prog.Entries', 'Prog.EntriesDone',
  'Prog.Bytes', 'Prog.BytesDone', 'Prog.Elapsed', 'Prog.UpdatedNow',
  'Prog.Updated', 'Prog.Waiting', 'Prog.Hint',
  'Prog.Phase.Prepare', 'Prog.Phase.Delta', 'Prog.Phase.Download', 'Prog.Phase.DownloadEco',
  'Prog.Phase.Import',
  'Prog.Phase.Eco', 'Prog.Phase.EcoNoName', 'Prog.Phase.Query', 'Prog.Phase.Fetch',
]

const leafOf = (pack: any, key: string): unknown =>
  key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack?.VulnList?.Sca)

test('语言包：SCA 进度条键中英齐备', () => {
  for (const key of progKeys) {
    assert.equal(typeof leafOf(cnPack, key), 'string', `cn 缺少 VulnList.Sca.${key}`)
    assert.equal(typeof leafOf(enPack, key), 'string', `en 缺少 VulnList.Sca.${key}`)
  }
})

test('语言包：中英占位符序列一致，英文包无中文', () => {
  for (const key of progKeys) {
    const cn = String(leafOf(cnPack, key))
    const en = String(leafOf(enPack, key))
    const vars = (s: string) => (s.match(/\{[A-Za-z0-9_]+\}/g) || []).sort().join(',')
    assert.equal(vars(cn), vars(en), `${key} 占位符序列不一致：cn=${cn} en=${en}`)
    assert.ok(!/[\u4e00-\u9fff]/.test(en), `en.${key} 仍含中文：${en}`)
  }
})

test('语言包：_packVersion 与内容指纹一致（新增键后必须重跑指纹）', () => {
  assert.equal(cnPack._packVersion, packFingerprint(cnPack), 'cn 包指纹')
  assert.equal(enPack._packVersion, packFingerprint(enPack), 'en 包指纹')
})

// ───────────────── ④ 控制器协议 ─────────────────

test('控制器：ScaOfflineLibStatus 下发结构化进度字段', () => {
  for (const field of ['syncPhase', 'syncEco', 'syncDone', 'syncTotal', 'syncDetail',
    'syncStartedAt', 'syncUpdatedAt']) {
    assert.ok(ctlStatusGo.includes(`json:"${field}`), `状态结构缺少 ${field}`)
  }
  assert.match(ctlStatusGo, /SyncPhase string/, 'SyncPhase 字段存在')
  assert.match(ctlStatusGo, /SyncStartedAt string/, 'SyncStartedAt 字段存在')
})

test('控制器：进度写入独立锁，且各同步路径覆盖 prepare/delta/download/import', () => {
  assert.match(ctlLibGo, /scaProgMu\s+sync\.Mutex/, '进度使用独立互斥锁（不能占用 scaLibMu）')
  assert.match(ctlLibGo, /func scaProgressBegin\(/, '进度开始入口')
  assert.match(ctlLibGo, /func scaProgressSet\(/, '进度更新入口')
  assert.match(ctlLibGo, /func scaProgressBytes\(/, '下载字节进度入口')
  assert.match(ctlCloudGo, /scaProgressSet\("delta"/, '增量阶段上报进度')
  assert.match(ctlCloudGo, /scaProgressSet\("download"/, '云端全量下载阶段')
  assert.match(ctlCloudGo, /scaProgressSet\("import"/, '云端全量导入阶段')
  assert.match(ctlCloudGo, /scaProgressBytes\("download"/, '下载回调上报字节+总量')
  assert.ok(!ctlLibGo.includes('"下载完整库"') && !ctlLibGo.includes('"导入完整库"'),
    '阶段标识必须是 ASCII（展示文案由 GUI 语言包本地化）')
})
