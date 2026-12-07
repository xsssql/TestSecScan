/**
 * tests/cveLibProgress.test.ts —— CVE 漏洞库：进度条 + 库语言跟随软件语言（2026-10-29）
 *
 * 用户口径：
 *  ① 右键点「增量更新 / 全量重建」后，表格上方必须看到进度（阶段/数量/已用时/心跳），
 *     能判断是在跑还是卡死；
 *  ② 删除「中文库 / 英文库」概念：库语言恒等于「关于 → 软件语言」，切换语言后列表
 *     变成新语言库（未同步过就是空）；
 *  ③ 顶部「中文增量补全 / 中文全量补全」按钮不再显示，增量/全量只走右键菜单；
 *  ④ 主机扫描匹配也用当前语言库；云端 TestSecVulnService 双库逻辑保持不变。
 *
 * 覆盖四层：组件接线 / 语言包 / 控制器协议 / 控制器语言选择。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { scaLibPercent, nextDisplayPercent, formatElapsed, formatMB, formatBytes, formatCount } from '../src/components/js/utils/scaLibProgress.ts'
import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const panelVue = read('../src/components/subcomponent/VulnList/CveLibPanel.vue')
const panelCss = read('../src/components/css/VulnList/CveLibPanel.css')
const ctlTypeGo = read('../../TestSecController/config/CveLibType.go')
const ctlSyncGo = read('../../TestSecController/dispatch/CveLibSync.go')
const ctlManageGo = read('../../TestSecController/dispatch/CveLibManage.go')
const ctlHostGo = read('../../TestSecController/dispatch/CveLibHostMatch.go')

const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))
const cveLeaf = (pack: any, key: string): unknown =>
  key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack?.VulnList?.Cve)

// ───────────────── ① 组件接线 ─────────────────

test('CveLibPanel：进度条为单行（进度条 + 百分比 + 已下载/总大小），细节收进 title', () => {
  assert.match(panelVue, /class="cvelib-progress-pct"/, '显示百分比文本')
  assert.match(panelVue, /class="cvelib-progress-size"/, '显示已下载/总大小')
  assert.match(panelVue, /:title="syncHoverTitle"/, '阶段/已用时/心跳收进悬停提示')
  assert.ok(!panelVue.includes('cvelib-progress-foot'), '不再渲染底部门槛行（高度过高）')
  assert.ok(!panelVue.includes('cvelib-progress-head'), '不再渲染标题/阶段行')
  assert.match(panelCss, /min-height:\s*22px/, '行高约 22px')
})

test('CveLibPanel：表格上方有进度条，且只在同步中显示', () => {
  const barIdx = panelVue.indexOf('class="cvelib-progress"')
  const tableIdx = panelVue.indexOf('class="cvelib-table-wrap"')
  assert.ok(barIdx > 0, '模板必须渲染进度条区块')
  assert.ok(tableIdx > barIdx, '进度条必须在列表容器之前（表格上方）')
  assert.match(panelVue, /v-if="status\.syncing"/, '非同步中不显示进度条')
  assert.match(panelVue, /displayPercent === null \? undefined : \{ width: displayPercent \+ '%' \}/, '确定总量画百分比（平滑显示值）')
  assert.match(panelVue, /is-indeterminate/, '总量未知画流动条')
  assert.match(panelVue, /syncElapsedText/, '展示已用时')
  assert.match(panelVue, /syncUpdatedText/, '展示最后进度更新（心跳）')
  assert.match(panelCss, /\.cvelib-progress-fill/, '进度条样式存在')
})

test('CveLibPanel：删除中文库/英文库切换与顶部同步按钮，更新只走右键菜单', () => {
  assert.ok(!panelVue.includes('cvelib-lang-tabs'), '不得再渲染语言库切换')
  assert.ok(!panelVue.includes("VulnList.Cve.LibCN"), '不得再引用中文库按钮')
  assert.ok(!panelVue.includes("VulnList.Cve.LibEN"), '不得再引用英文库按钮')
  assert.ok(!panelVue.includes("VulnList.Cve.SyncIncrCN"), '不得再引用「中文增量补全」')
  assert.ok(!panelVue.includes("VulnList.Cve.SyncFullCN"), '不得再引用「中文全量补全」')
  assert.ok(!/class="cvelib-stat-actions"/.test(panelVue), '顶部同步按钮容器应删除')
  // 右键菜单两项仍在（用户明确要求增量/全量由右键操作）
  assert.match(panelVue, /ctxUpdateLib\(\)/, '右键「增量更新」入口保留')
  assert.match(panelVue, /ctxUpdateLibFull\(\)/, '右键「全量重建」入口保留')
})

test('CveLibPanel：库语言跟随软件语言，切换后清空列表再重拉', () => {
  assert.match(panelVue, /const libLang = computed<'cn' \| 'en'>/, '库语言由 locale 派生（无手动切换）')
  assert.match(panelVue, /watch\(locale, \(\) => \{/, '软件语言变化时重新加载对应库')
  assert.match(panelVue, /rows\.value = \[\]/, '切语言先清空旧语言列表（新库未同步时为空）')
  assert.match(panelVue, /closeDetail\(\)/, '切语言收起旧语言详情')
  assert.ok(!panelVue.includes('switchLang'), '手动切换函数已删除')
})

test('CveLibPanel：点击后立即显示进度 + 同步中 2s 轮询', () => {
  assert.match(panelVue, /syncing: true, syncMode: mode, syncStage: 'prepare'/, '点击后乐观置位')
  assert.match(panelVue, /setTimeout\(\(\) => \{ if \(status\.value\.syncing\) loadStatus\(\) \}, 1500\)/, '同步期间 1.5s 轮询')
  assert.match(panelVue, /syncStartedAt/, '读取控制器开始时间算已用时')
  assert.match(panelVue, /syncUpdatedAt/, '读取控制器更新时间算心跳')
})

test('纯计算：平滑推进/百分比/时长/体积/计数（与 SCA 共用实现）', () => {
  assert.equal(nextDisplayPercent(10, 50), 14)
  assert.equal(nextDisplayPercent(49, 50), 50)
  assert.equal(scaLibPercent(50, 200), 25)
  assert.equal(scaLibPercent(0, 0), null)
  assert.equal(formatElapsed(75), '01:15')
  assert.equal(formatMB((1 << 20) * 3), '3')
  assert.equal(formatBytes(2048), '2.0 KB')
  assert.equal(formatBytes(1.2 * 1024 * 1024), '1.2 MB')
  assert.equal(formatCount(12345), '12,345')
})

// ───────────────── ② 语言包 ─────────────────

const progKeys = [
  'Prog.TitleIncr', 'Prog.TitleFull', 'Prog.Entries', 'Prog.EntriesDone',
  'Prog.Bytes', 'Prog.BytesDone', 'Prog.Elapsed', 'Prog.UpdatedNow',
  'Prog.Updated', 'Prog.Waiting', 'Prog.Hint',
  'Prog.Phase.Prepare', 'Prog.Phase.Download', 'Prog.Phase.Import', 'Prog.Phase.Delta',
]

test('语言包：CVE 进度条键中英齐备', () => {
  for (const key of progKeys) {
    assert.equal(typeof cveLeaf(cnPack, key), 'string', `cn 缺少 VulnList.Cve.${key}`)
    assert.equal(typeof cveLeaf(enPack, key), 'string', `en 缺少 VulnList.Cve.${key}`)
  }
})

test('语言包：中英占位符序列一致，英文包无中文', () => {
  for (const key of progKeys) {
    const cn = String(cveLeaf(cnPack, key))
    const en = String(cveLeaf(enPack, key))
    const vars = (s: string) => (s.match(/\{[A-Za-z0-9_]+\}/g) || []).sort().join(',')
    assert.equal(vars(cn), vars(en), `${key} 占位符序列不一致：cn=${cn} en=${en}`)
    assert.ok(!/[\u4e00-\u9fff]/.test(en), `en.${key} 仍含中文：${en}`)
  }
})

test('语言包：中文库/英文库概念键已删除（含 CN 补全按钮）', () => {
  for (const key of ['LibCN', 'LibEN', 'LibCNTip', 'LibENTip',
    'SyncIncrCN', 'SyncFullCN', 'SyncingFullCN', 'FullConfirmMsgCN']) {
    assert.equal(cveLeaf(cnPack, key), undefined, `cn 仍残留 VulnList.Cve.${key}`)
    assert.equal(cveLeaf(enPack, key), undefined, `en 仍残留 VulnList.Cve.${key}`)
  }
  // SCA 段同名键不得被误删（曾因按键名全局删除而踩坑）
  for (const key of ['SyncIncr', 'SyncIncrTip', 'SyncFull', 'SyncFullTip']) {
    assert.equal(typeof cnPack?.VulnList?.Sca?.[key], 'string', `SCA 段 ${key} 不得缺失`)
    assert.equal(typeof enPack?.VulnList?.Sca?.[key], 'string', `SCA 段 ${key} 不得缺失`)
  }
})

test('语言包：_packVersion 与内容指纹一致', () => {
  assert.equal(cnPack._packVersion, packFingerprint(cnPack), 'cn 包指纹')
  assert.equal(enPack._packVersion, packFingerprint(enPack), 'en 包指纹')
})

// ───────────────── ③ 控制器协议 ─────────────────

test('控制器：CveLibStatus 下发结构化进度字段', () => {
  for (const field of ['syncPhase', 'syncDetail', 'syncStartedAt', 'syncUpdatedAt']) {
    assert.ok(ctlTypeGo.includes(`json:"${field}`), `状态结构缺少 ${field}`)
  }
  assert.match(ctlTypeGo, /SyncDone\s+int64/, 'SyncDone 用 int64（下载阶段是字节数）')
  assert.match(ctlTypeGo, /SyncTotal\s+int64/, 'SyncTotal 用 int64')
})

test('控制器：各同步阶段上报进度，阶段标识为 ASCII', () => {
  assert.match(ctlSyncGo, /cveLibProgressBegin\(/, '同步开始重置进度')
  assert.match(ctlSyncGo, /cveLibStageBytes\(/, '下载阶段字节进度')
  assert.match(ctlSyncGo, /cveLibStage\(lang, "full", "import"/, '全量导入按条目数上报')
  assert.match(ctlSyncGo, /cveLibStage\(lang, mode, "delta"/, '增量拉取按条目数上报（mode 由 pullCveLibDelta 归一为 incr）')
  assert.ok(!ctlSyncGo.includes('"下载全量归档"') && !ctlSyncGo.includes('"全量导入"'),
    '阶段标识不得是中文（展示文案由 GUI 语言包本地化）')
})

// ───────────────── ④ 控制器语言选择 ─────────────────

test('控制器：用户端 CVE 库语言跟随软件语言', () => {
  assert.match(ctlSyncGo, /func CveLibUserLang\(\) string/, 'CveLibUserLang 入口')
  assert.match(ctlSyncGo, /normalizeCveLibLang\(CurrentLangCode\(\)\)/, '取自控制器当前语言')
  // GUI 指令一律按用户语言选库（请求里的 lang 不再生效）
  assert.match(ctlManageGo, /func \(fun \*ScanFunService\) GetCveLibStatus[\s\S]{0,400}lang := CveLibUserLang\(\)/, '状态查询按用户语言')
  assert.match(ctlManageGo, /func \(fun \*ScanFunService\) TriggerCveLibSync[\s\S]{0,600}lang := CveLibUserLang\(\)/, '手动同步按用户语言')
  assert.match(ctlManageGo, /buildCveLibListLang\(req, CveLibUserLang\(\)\)/, '列表按用户语言')
  // 主机扫描匹配同一份库
  assert.match(ctlSyncGo, /func MatchHostCve\([\s\S]{0,600}cveLibStoreGet\(CveLibUserLang\(\)\)/, '主机匹配按用户语言')
  // 每日自动同步只同步当前语言（不再 en/cn 双拉）
  assert.match(ctlSyncGo, /func SyncCveLib\(mode string\) \(int64, error\) \{\s*return SyncCveLibLang\(CveLibUserLang\(\), mode\)/, '自动同步只同步用户语言库')
  assert.ok(!ctlSyncGo.includes('cveLibCNEnabled'), '双库自动同步开关已移除')
})

test('控制器：本地覆盖仍对两库同改（切语言后人工判断不丢）', () => {
  assert.match(ctlManageGo, /for _, l := range \[\]string\{"en", "cn"\}/, '启停覆盖两库同改')
  assert.match(ctlManageGo, /\[\]string\{normalizeCveLibLang\(req.Lang\), "en", "cn"\}/, '编辑覆盖两库同改')
})
