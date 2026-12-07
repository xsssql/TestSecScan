/**
 * hostScanDefaultTpl.test.ts —— 主机扫描「默认模板」全链路护栏（2026-10-28）
 *
 * 用户报障：在「主机扫描 → 模板列表」里设了默认模板，新建 Web 任务 → 高级设置里的
 * 「主机扫描」开关依然点不开（提示先设默认模板）。根因两条：
 *   ① 回包解析取错层级：控制器回包是 `{ CommandA, Data: { List, Total } }`，
 *      TaskSettings4Tab 走 parseHostTemplateList 却读顶层 `List` → 模板列表恒为空，
 *      默认模板永远找不到；
 *   ② 默认偏好只在组件挂载时读一次：两个面板都是 v-show 常驻挂载，设默认后不会重挂，
 *      且 refresh() 只刷审计包（与注释不符），切回页签也读不到新偏好。
 * 另按用户需求：首次安装应自带 TOP1000 端口模板并自动设为默认（显式取消除外）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import type { HostScanTemplate } from '../src/components/type/WebTaskType.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

// localStorage 桩（模块函数在调用期访问全局，先装桩再调用即可）
const store = new Map<string, string>()
;(globalThis as any).localStorage = {
  getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
  setItem: (k: string, v: string) => { store.set(k, String(v)) },
  removeItem: (k: string) => { store.delete(k) },
  clear: () => { store.clear() },
  key: (i: number) => [...store.keys()][i] ?? null,
  get length() { return store.size },
}

const {
  HOST_SCAN_DEFAULT_TPL_STORE_KEY,
  HOST_SCAN_DEFAULT_TPL_NONE,
  parseHostTemplateList,
  readDefaultHostTplId,
  writeDefaultHostTplId,
  hasDefaultHostTplPref,
  resolveDefaultHostTplId,
} = await import('../src/components/js/utils/hostScanTemplate.ts')

const tpl = (id: number, name: string, preset: string, builtin = true): HostScanTemplate => ({
  Id: id,
  Name: name,
  Remark: '',
  PortPreset: preset,
  Ports: '',
  ScanMode: 'tcp',
  PingBeforeScan: true,
  ServiceDetect: true,
  WebFingerprint: false,
  WeakBrute: false,
  WeakServices: '[]',
  WeakUserDict: '',
  WeakPassDict: '',
  WeakConcurrency: 20,
  WeakTimeout: 3,
  PortWorkers: 500,
  PortTimeout: 2,
  IsBuiltin: builtin,
  CreateTime: '',
  UpdateTime: '',
})

const LIST = [
  tpl(1, 'TOP100 快速扫描', 'top100'),
  tpl(2, 'TOP1000 标准扫描', 'top1000'),
  tpl(3, '全端口深度扫描', 'all'),
]

function resetPref(): void {
  store.clear()
}

test('回包解析：必须解包控制器两层包裹，取 Data.List', () => {
  const envelope = { CommandA: 'HostScanTemplateList', Data: { List: LIST, Total: LIST.length } }
  assert.deepEqual(parseHostTemplateList(envelope), LIST, '必须取 Data.List（此前取顶层 List 恒为空）')
  assert.deepEqual(parseHostTemplateList({ List: LIST }), LIST, '兼容直接传 { List }')
  assert.deepEqual(parseHostTemplateList(null), [])
  assert.deepEqual(parseHostTemplateList({ Data: {} }), [])
})

test('首装兜底：从未设置偏好 → 自动选内置 TOP1000 模板并落盘', () => {
  resetPref()
  assert.equal(hasDefaultHostTplPref(), false)
  assert.equal(readDefaultHostTplId(), '')
  const id = resolveDefaultHostTplId(LIST)
  assert.equal(id, '2', '首装默认应为 TOP1000 预设的内置模板')
  assert.equal(readDefaultHostTplId(), '2', '解析结果必须落盘，主机面板列表页才能显示默认徽章')
})

test('已设默认：按存储值返回，不被首装兜底覆盖', () => {
  resetPref()
  writeDefaultHostTplId('3')
  assert.equal(resolveDefaultHostTplId(LIST), '3')
})

test('显式取消默认：写哨兵，不得再自动兜底', () => {
  resetPref()
  writeDefaultHostTplId('2')
  writeDefaultHostTplId('')
  assert.equal(hasDefaultHostTplPref(), true, '显式取消必须留下偏好记录（与从未设置区分）')
  assert.equal(readDefaultHostTplId(), '')
  assert.equal(store.get(HOST_SCAN_DEFAULT_TPL_STORE_KEY), HOST_SCAN_DEFAULT_TPL_NONE)
  assert.equal(resolveDefaultHostTplId(LIST), '', '用户主动取消后不得自动再选默认')
})

test('默认模板被删：存储 ID 不在列表中 → 兜底到 TOP1000', () => {
  resetPref()
  writeDefaultHostTplId('99') // 已删除的模板
  assert.equal(resolveDefaultHostTplId(LIST), '2')
  assert.equal(readDefaultHostTplId(), '2')
})

test('列表未到达：先返回本地偏好，不做兜底写盘', () => {
  resetPref()
  writeDefaultHostTplId('3')
  assert.equal(resolveDefaultHostTplId([]), '3')
})

// ── 接线护栏（静态断言，防止 ① ② 两条根因回归） ──
const settingsTab = read('../src/components/subcomponent/NewWebTask/TaskSettings4Tab.vue')
const hostPanel = read('../src/components/HostScan/NewHostScanPanel.vue')
const shared = read('../src/components/js/utils/hostScanTemplate.ts')

test('接线：Web 任务开关用共享解析 + 列表到达后解析默认模板', () => {
  assert.match(settingsTab, /parseHostTemplateList\(tcpBus\.parseData\(data\)\)/,
      '必须用共享解析函数（内部解包 Data.List）')
  assert.match(settingsTab, /defaultHostTplId\.value = resolveDefaultHostTplId\(hostTplList\.value\)/,
      '列表到达后必须解析生效默认模板')
})

test('接线：切回高级设置页签 / 收到默认变更事件都要重读默认偏好', () => {
  assert.match(settingsTab, /refresh: \(\): void => \{ loadAuditPackages\(\); refreshHostTemplates\(\) \}/,
      'refresh 必须同时刷新主机模板列表与默认偏好（此前只有审计包）')
  assert.match(settingsTab, /eventBus\.on\(HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT, onDefaultHostTplChanged\)/,
      '必须订阅默认模板变更事件（两面板 v-show 常驻，设默认不会重挂）')
  assert.match(settingsTab, /eventBus\.off\(HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT, onDefaultHostTplChanged\)/,
      '卸载时必须退订')
  assert.match(settingsTab, /tcpBus\.onStatusChange\(/,
      'TCP 恢复连接后必须补拉模板列表（常驻挂载首屏请求可能早于连接建立）')
})

test('接线：主机面板设/取消默认后广播变更事件，列表到达后解析默认', () => {
  assert.match(hostPanel, /eventBus\.emit\(HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT\)/,
      '设/取消默认后必须广播（否则 Web 任务开关要重启 GUI 才生效）')
  assert.match(hostPanel, /defaultTplId\.value = resolveDefaultHostTplId\(templates\.value\)/,
      '模板列表到达后必须解析默认模板（含首装兜底/已删兜底）')
  assert.doesNotMatch(hostPanel, /HostScanTemplateDelOK[\s\S]{0,400}writeDefaultHostTplId\(''\)/,
      '删除默认模板不得写"显式取消"哨兵（会让开关永久置灰）')
})

test('共享模块：解析函数包含 Data.List 解包（顶层 List 仅为兼容分支）', () => {
  assert.match(shared, /d\?\.Data\?\.List \?\? d\?\.List/)
})
