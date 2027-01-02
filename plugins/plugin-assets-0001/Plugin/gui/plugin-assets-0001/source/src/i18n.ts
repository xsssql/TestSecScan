/**
 * 多语言词典（2026-09-27 二版）：宿主经 iframe src 的 ?lang=cn|en 注入。
 * 插件是独立 Vue 应用（不经宿主构建），文案全部内嵌本文件，模板不做硬编码。
 * 二版新增文案：多关键字 / 自定义协议头 / 启用 API Key / 下游代理 / 定时采集 / 分页结果。
 */
import { computed, ref } from 'vue'

const lang = (() => {
  try {
    const m = (globalThis.location.search || '').match(/[?&]lang=(cn|en)/)
    return m ? m[1] : 'cn'
  } catch { return 'cn' }
})()

export const locale = ref(lang === 'en' ? 'en' : 'cn')

const I18N = {
  cn: {
    title: '资产收集',
    subtitle: '对接 FOFA / 钟馗之眼 / Shodan 空间搜索引擎，批量采集资产并一键导入扫描任务',
    refresh: '刷新', save: '保存配置', saved: '已保存',
    // ── Tab ──
    tabCollect: '采集', tabConfig: '引擎配置', tabSchedule: '定时采集', tabResults: '采集结果',
    // ── 引擎配置 ──
    cfgTitle: '引擎配置', cfgDesc: 'API Key 留空 = 保持不变',
    cfgEngine: '引擎', cfgEmail: 'Email', cfgKey: 'API Key', cfgApiBase: 'API 地址',
    cfgKeyEnabled: '启用 API Key', cfgHeaders: '自定义协议头',
    phEmail: 'FOFA 登录邮箱', phKey: '留空 = 保持不变', phHeaders: '每行一条，如 Authorization: Bearer xxx',
    phKeyConfigured: '已配置（留空 = 保持不变）',
    tipKeyEnabled: '勾选=按引擎官方方式携带 API Key（FOFA/Shodan 为地址参数，钟馗之眼为 API-KEY 请求头）。不勾选=中转站模式：不携带官方 Key，鉴权由自定义协议头承担（部分中转站有自己约定的鉴权头）。',
    tipHeaders: '随每次引擎 API 请求发送的自定义 HTTP 头，每行一条「名称: 值」（兼容「名称=值」），可覆盖默认 User-Agent；# 开头的行忽略。中转站鉴权头写在这里。',
    tipApiBase: '引擎 API 入口地址。使用中转站时改为中转站提供的接口地址（请求参数格式仍按原引擎）。',
    tipKeyKeep: 'API Key 只增不改：留空保存不会清掉控制器上已配置的 Key。',
    okConfigSaved: '引擎配置已保存',
    // ── 采集 ──
    qEngines: '采集引擎', qSize: '单引擎单关键字条数', qQuery: '查询关键字',
    phQuery: '如 domain="example.com"（各引擎语法略有差异）',
    addKeyword: '添加', clearKeywords: '清空',
    qUseProxy: '经抓包下游代理访问', tipUseProxy: '勾选后，控制器访问引擎 API 走「设置 > 基础设置 > 抓包下游代理地址」配置的代理（http/https/socks5）。未配置代理地址时将直连并在控制器日志提示。',
    qAutoSend: '采集完成后自动发送到 新建Web任务 扫描URL列表',
    collect: '采集', collecting: '采集中…',
    tipSyntax: '查询语法以各引擎官方文档为准；一次可添加多个关键字（引擎×关键字并发查询，结果合并去重进同一批次）。',
    tipAutoSend: '发送后宿主会切到「新建Web任务」，保存任务后 URL 自动注入扫描URL列表。超过 5 万条的大批次不自动发送，请在结果页分批发送。',
    tipAutoSendLimit: '批次超过 {n} 条，不自动发送；请在结果页分批发送。',
    warnNoEngine: '请至少勾选一个引擎', warnNoQuery: '请至少输入一个查询关键字',
    okCollected: '采集完成，共 {n} 条资产',
    okSent: '已发送 {n} 条 URL 到新建Web任务', errSent: '发送失败',
    errProxyMissing: '已勾选代理访问，但当前 GUI 未配置抓包下游代理地址，控制器将直连',
    // ── 定时采集 ──
    schTitle: '定时采集', schEnabled: '启用定时采集',
    schInterval: '间隔（分钟）', schEngines: '采集引擎', schQueries: '查询关键字（每行一条）',
    schSize: '单引擎单关键字条数', schUseProxy: '经抓包下游代理访问',
    schLastRun: '上次执行', schNever: '从未',
    schSave: '保存定时配置', schSaved: '定时配置已保存',
    tipSchedule: '由控制器按设定间隔自主执行（GUI 无需保持打开）；结果照常写入采集结果批次，来源标记为「定时」。保存后立即生效（控制器每 30s 巡检一次计划）。',
    tipSchProxy: '定时触发时以保存本配置的 GUI 所配「抓包下游代理地址」为准；该 GUI 未配置代理则直连。',
    schWarnQueries: '请至少填写一行查询关键字',
    // ── 结果 ──
    resultTitle: '采集结果', phSelectBatch: '选择批次', deleteBatch: '删除批次',
    srcManual: '手动', srcSchedule: '定时', srcProxy: '代理',
    selectAllPage: '全选（本页）', clearSelect: '清空选择', selectedN: '已选 {n} 条',
    exportN: '导出 CSV（{n}）', exportAllN: '导出全部 CSV（{n} 条）', sendToTaskN: '发送到新建Web任务（{n}）',
    exportAllTip: '由控制器流式生成整批 CSV 文件并分块回传（前端不拼装数据，十万级批次可全量导出），带进度显示。',
    exportProgress: '导出中 {p}%', exportFail: '导出失败：{msg}', exportDone: '已导出 {n} 行',
    colUrl: 'URL', colPort: '端口', colProtocol: '协议', colTitle: '标题', colDomain: '域名', colLocation: '位置', colEngine: '引擎',
    noData: '暂无数据，先去「采集」页执行一次',
    loadingPage: '加载中…', pageOf: '第 {p} / {n} 页 · 共 {t} 条',
    gotoPage: '跳转', gotoPh: '页码',
    tipVirtual: '长列表按虚拟滚动渲染（只绘制可视区行），翻页由控制器分页返回——十万级批次也能流畅浏览。',
    tipSendToTask: '发送所选 URL 到新建Web任务扫描URL列表（宿主自动切页签，保存任务后注入）。',
    okDeleted: '批次已删除', errDelete: '删除批次失败',
    // ── 通用 ──
    engineFofa: 'FOFA', engineZoomeye: '钟馗之眼', engineShodan: 'Shodan',
  },
  en: {
    title: 'Asset Collect',
    subtitle: 'Query FOFA / ZoomEye / Shodan, batch collect assets and push them into a scan task',
    refresh: 'Refresh', save: 'Save', saved: 'Saved',
    tabCollect: 'Collect', tabConfig: 'Engines', tabSchedule: 'Schedule', tabResults: 'Results',
    cfgTitle: 'Engine Config', cfgDesc: 'Empty API Key = keep unchanged',
    cfgEngine: 'Engine', cfgEmail: 'Email', cfgKey: 'API Key', cfgApiBase: 'API Base',
    cfgKeyEnabled: 'Enable API Key', cfgHeaders: 'Custom Headers',
    phEmail: 'FOFA account email', phKey: 'Empty = keep unchanged', phHeaders: 'One per line, e.g. Authorization: Bearer xxx',
    phKeyConfigured: 'Configured (empty = keep unchanged)',
    tipKeyEnabled: "Checked = send the API key the engine's official way (query parameter for FOFA/Shodan, API-KEY header for ZoomEye). Unchecked = relay mode: no official key is sent, authentication relies on your custom headers (some relay stations use their own auth scheme).",
    tipHeaders: 'Custom HTTP headers sent with every engine API request, one per line ("Name: Value", "Name=Value" also accepted). Can override the default User-Agent; lines starting with # are ignored. Put relay-station auth headers here.',
    tipApiBase: "Engine API endpoint. Point it to your relay station's endpoint when using one (request parameters stay in the original engine's format).",
    tipKeyKeep: 'API keys are add-only: saving with an empty key keeps the stored one.',
    okConfigSaved: 'Engine config saved',
    qEngines: 'Engines', qSize: 'Records / engine / keyword', qQuery: 'Query keywords',
    phQuery: 'e.g. domain="example.com" (syntax varies by engine)',
    addKeyword: 'Add', clearKeywords: 'Clear',
    qUseProxy: 'Use capture downstream proxy', tipUseProxy: 'When checked, the controller reaches engine APIs through the proxy configured in Settings > General > Capture downstream proxy (http/https/socks5). If no proxy is configured it falls back to direct connection with a controller log hint.',
    qAutoSend: 'Auto send collected assets to New Web Task URL list',
    collect: 'Collect', collecting: 'Collecting…',
    tipSyntax: "Follow each engine's official syntax. Multiple keywords can be queued (engine × keyword queried concurrently; results merge into one batch with dedup).",
    tipAutoSend: "The host switches to New Web Task; URLs are injected after the task is saved. Batches over 50k rows are not auto-sent — send them manually from the Results page in batches.",
    tipAutoSendLimit: 'Batch exceeds {n} rows — not auto-sent. Send it from the Results page in batches.',
    warnNoEngine: 'Select at least one engine', warnNoQuery: 'Enter at least one keyword',
    okCollected: 'Collected {n} assets',
    okSent: 'Sent {n} URLs to New Web Task', errSent: 'Send failed',
    errProxyMissing: 'Proxy access requested but no capture downstream proxy is configured for this GUI; the controller will connect directly',
    schTitle: 'Scheduled Collect', schEnabled: 'Enable schedule',
    schInterval: 'Interval (minutes)', schEngines: 'Engines', schQueries: 'Keywords (one per line)',
    schSize: 'Records / engine / keyword', schUseProxy: 'Use capture downstream proxy',
    schLastRun: 'Last run', schNever: 'never',
    schSave: 'Save schedule', schSaved: 'Schedule saved',
    tipSchedule: 'The controller runs the collect on its own timer (GUI need not stay open); results are stored as batches marked "Scheduled". Saving takes effect at once (the controller re-reads the plan every 30s).',
    tipSchProxy: 'The proxy snapshot is taken from the GUI that saves this config (capture downstream proxy). If that GUI has none, collection connects directly.',
    schWarnQueries: 'Enter at least one keyword line',
    resultTitle: 'Results', phSelectBatch: 'Select a batch', deleteBatch: 'Delete',
    srcManual: 'Manual', srcSchedule: 'Scheduled', srcProxy: 'Proxy',
    selectAllPage: 'All (page)', clearSelect: 'Clear', selectedN: '{n} selected',
    exportN: 'Export CSV ({n})', exportAllN: 'Export all CSV ({n} rows)', sendToTaskN: 'Send to New Web Task ({n})',
    exportAllTip: 'The controller streams the whole batch into a CSV file and returns it in chunks (nothing is assembled in the frontend; 100k-scale batches export fully), with progress.',
    exportProgress: 'Exporting {p}%', exportFail: 'Export failed: {msg}', exportDone: '{n} rows exported',
    colUrl: 'URL', colPort: 'Port', colProtocol: 'Proto', colTitle: 'Title', colDomain: 'Domain', colLocation: 'Location', colEngine: 'Engine',
    noData: 'No data yet — run a collect first',
    loadingPage: 'Loading…', pageOf: 'Page {p} / {n} · {t} rows',
    gotoPage: 'Go', gotoPh: 'page',
    tipVirtual: 'The long list renders virtually (only visible rows are drawn) and pages come from the controller — 100k-scale batches stay smooth.',
    tipSendToTask: 'Send selected URLs to the New Web Task scan URL list (host switches tab; injected after saving).',
    okDeleted: 'Batch deleted', errDelete: 'Failed to delete batch',
  },
} as const

export type I18nTexts = typeof I18N['cn']
const dict = I18N[locale.value === 'en' ? 'en' : 'cn'] as I18nTexts
export const i18n = computed<I18nTexts>(() => dict)

export function fmt(template: string, ...vals: string[]): string {
  let out = template
  for (const v of vals) out = out.replace('{n}', v).replace('{p}', v).replace('{t}', v)
  return out
}

export function engineLabel(k: string): string {
  const t = i18n.value
  const names: Record<string, string> = { Fofa: t.engineFofa, Zoomeye: t.engineZoomeye, Shodan: t.engineShodan }
  return names[k] || k
}
