/**
 * packetLoadingBar.test.ts —— 所有高亮报文框的统一装载提示护栏（2026-10-21）
 *
 * 用户反馈：请求内容 / 响应内容在 Worker 异步解码或大文本分块插入时会先空白一段时间，
 * 此前只有「数据包重放」有大报文进度条，其它模块没有任何提示，用户无法区分
 * 「正在加载」还是「程序故障 / 读取失败」。
 *
 * 本用例锁三件事：
 *   ① 共享状态 usePacketSideLoading 的竞态语义（旧装载完成不得关掉新一轮进度条）；
 *   ② 共享组件 PacketLoadingBar 的形态（2px 细条、绝对定位、aria-live、统一文案键）；
 *   ③ 各报文框组件都接入了请求/响应两侧的进度条（源码级接线）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { register } from 'node:module'

register('./esmTsResolveHook.mjs', import.meta.url)

const { usePacketSideLoading } = await import('../src/components/js/utils/packetLoading.ts')
const { packFingerprint } = await import('../electron/eleMain/langPack.ts')

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

test('usePacketSideLoading：旧装载的 done 不得关掉新一轮进度条', () => {
  const { loading, begin, reset } = usePacketSideLoading()
  assert.equal(loading.value, false, '初始不显示')

  const done1 = begin()
  assert.equal(loading.value, true, '开始装载后显示')
  const done2 = begin()
  assert.equal(loading.value, true, '第二次装载仍在进行')

  done1()
  assert.equal(loading.value, true, '旧装载结束不得提前关闭进度条（快速切包场景）')

  done2()
  assert.equal(loading.value, false, '最新装载结束才关闭')

  const done3 = begin()
  assert.equal(loading.value, true)
  reset()
  assert.equal(loading.value, false, 'reset 立即关闭')
  done3()
  assert.equal(loading.value, false, 'reset 之后的到期 done 不得再改变状态')
})

test('PacketLoadingBar：2px 细条 + 绝对定位 + aria-live + 统一文案键', () => {
  const vue = read('../src/components/common/PacketLoadingBar.vue')
  assert.match(vue, /position:\s*absolute/, '必须覆盖在报文框顶部，不占布局高度')
  assert.match(vue, /height:\s*2px/, '进度条必须很细（2px）')
  assert.match(vue, /aria-live="polite"/, '加载提示必须是无障碍 live region')
  assert.match(vue, /pkt-loading-indeterminate/, '解码阶段没有真实进度时必须显示不定长动画')
  assert.match(vue, /common\.packetLoading/, '必须使用统一加载文案键')
  assert.match(vue, /pointer-events:\s*none/, '不得遮挡编辑/选择操作')
})

test('语言包：common.packetLoading 中英齐备且指纹已刷新', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  assert.equal(cn.common.packetLoading, '正在加载中…')
  assert.equal(en.common.packetLoading, 'Loading packet…')
  assert.equal(cn._packVersion, packFingerprint(cn), 'cn 包指纹必须与内容一致')
  assert.equal(en._packVersion, packFingerprint(en), 'en 包指纹必须与内容一致')
})

// 组件名 → 期望的 <PacketLoadingBar> 数量（请求 + 响应；分屏版复用同一状态，故按实际渲染点计数）
const WIRED: { file: string; bars: number }[] = [
  { file: '../src/components/subcomponent/Replay/ReplayHTTP.vue', bars: 2 },
  { file: '../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', bars: 2 },
  { file: '../src/components/subcomponent/Hook/HookTrafficList.vue', bars: 2 },
  { file: '../src/components/subcomponent/NewWebTask/InterceptTab.vue', bars: 2 },
  { file: '../src/components/subcomponent/NewWebTask/WS_ScanUrl.vue', bars: 2 },
  { file: '../src/components/subcomponent/NewWebTask/SSE_ScanUrl.vue', bars: 2 },
  { file: '../src/components/subcomponent/ScanResult/VulnDetailPanel.vue', bars: 4 },
  { file: '../src/components/subcomponent/VulnList/VulnTestConfig.vue', bars: 2 },
  { file: '../src/components/subcomponent/BruteForce/BrutePacketView.vue', bars: 2 },
]

for (const { file, bars } of WIRED) {
  test(`报文框接入：${file.split('/').pop()} 请求/响应均有细进度条`, () => {
    const src = read(file)
    assert.match(src, /import PacketLoadingBar from '@\/components\/common\/PacketLoadingBar\.vue'/,
      '必须引入共享进度条组件')
    const count = (src.match(/<PacketLoadingBar\b/g) || []).length
    assert.equal(count, bars, `PacketLoadingBar 渲染点数量应为 ${bars}`)
    // 重放沿用自带的 reqLoadSeq/resLoadSeq（同样具备竞态保护），其余组件用共享状态
    assert.ok(/usePacketSideLoading/.test(src) || (/reqLoadSeq/.test(src) && /resLoadSeq/.test(src)),
      '必须使用竞态安全的装载状态（共享 usePacketSideLoading 或本地序号）')
    // 两侧绑定必须分开，避免一侧加载时另一侧也闪「正在加载中」
    assert.match(src, /:loading="(?:reqLoading|pktReqLoading|wsReqLoading|sseReqLoading|reqLargeLoading)"/,
      '请求侧必须绑定请求装载状态')
    assert.match(src, /:loading="(?:resLoading|pktResLoading|wsResLoading|sseResLoading|resLargeLoading)"/,
      '响应侧必须绑定响应装载状态')
  })
}

test('重放：不再使用旧的全局单条进度条（必须请求/响应各一条）', () => {
  const replay = read('../src/components/subcomponent/Replay/ReplayHTTP.vue')
  assert.doesNotMatch(replay, /class="replay-large-loading"/,
    '旧的全局进度条已由两侧各自的 PacketLoadingBar 取代')
  assert.match(replay, /:loading="reqLargeLoading" :progress="reqLoadingProgress"/)
  assert.match(replay, /:loading="resLargeLoading" :progress="resLoadingProgress"/)
})
