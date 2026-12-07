/**
 * tests/bootSplashWiring.test.ts —— 启动画面窗口控制 + "跳过拉起三端"接线护栏（2026-10-08；2026-10-09 补开发态）
 *
 * 由来（用户需求）：
 *   ① 启动时"正在部署/启动三端"这个画面**只有关闭按钮，没有最小化**；
 *   ② GUI 要有一个**调试模式**（启动参数），此时不执行控制器/扫描节点/AiAgent；
 *   ③ 启动时"可执行文件缺失"这类报错**要写进 GUI 日志**（见 componentSupervisor.test.ts）；
 *   ④ 开发态（`pnpm run dev`）**默认也不拉起三端**，不必每次记得加参数（2026-10-09）。
 *
 * 本文件钉的是**接线**（谁调谁），不是视觉：模板里少一个按钮、少一条调试分支
 * 都不会让构建或既有单测变红，只有源码级断言拦得住（与仓库既有多条"接线护栏"同思路）。
 *
 * 运行：node --experimental-strip-types tests/bootSplashWiring.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

// 源码快照声明在所有用例之前（const 暂时性死区：放到用例后面会在前面就被引用）
const splash = read('../src/components/BootSplash.vue')
const panel = read('../src/subcomponent/../components/subcomponent/Setting/ComponentsPanel.vue')
const mainTs = read('../electron/main.ts')
const compIndex = read('../electron/eleMain/components/index.ts')
const wm = read('../electron/eleMain/windowManager.ts')
const wc = read('../electron/eleMain/windowControls.ts')
const preload = read('../electron/preload.ts')
const appVue = read('../src/App.vue')
const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
const en = JSON.parse(read('../GuiConfig/language/en.json'))

/** 点号路径取值（语言包断言用） */
function at(pack: any, keyPath: string): unknown {
  return keyPath.split('.').reduce<any>((o, k) => (o == null ? o : o[k]), pack)
}

// ───────────────── ① 启动画面：最小化 + 关闭 -----------------

test('BootSplash 必须有最小化按钮，且走 window:minimize 同一条通道', () => {
  assert.ok(splash.includes("$t('TitleBar.Minimize')"), '缺少最小化按钮的文案键（应复用 TitleBar.Minimize）')
  assert.ok(/@click="minimize"/.test(splash), '缺少最小化点击接线')
  assert.ok(
    /function minimize\(\)[\s\S]{0,200}window\.api\?\.windowMinimize\?\.\(\)/.test(splash),
    'minimize() 必须调 window.api.windowMinimize()（自绘标题栏同通道；自己调 win.minimize 会绕过托盘约定）',
  )
  // 关闭能力不得在本次改动中丢失
  assert.ok(/@click="quit"/.test(splash), '关闭按钮被删掉了（加载期间必须留退出出口）')
  assert.ok(/window\.api\?\.appQuit\?\.\(\)/.test(splash), '关闭必须走 appQuit（window:close 会被托盘常驻设计改成隐藏）')
})

// ───────────────── ② 调试模式：主进程侧 -----------------

test('main.ts 解析启动参数与开发态，并把 skipComponents 传给 initComponents', () => {
  assert.ok(/parseBootFlags\(\s*process\.argv/.test(mainTs), 'main.ts 未解析启动参数（--debug 将不生效）')
  assert.ok(/skipComponents:\s*bootFlags\.skipComponents/.test(mainTs), '跳过拉起的最终口径未传给 initComponents')
  assert.ok(mainTs.includes('DEBUG_MODE_HINT'), '未把"调试模式已启用"写进启动日志（排障时看不到）')
  // 开发态（2026-10-09）：运行态事实必须由 main.ts 传入 —— bootArgs.ts 不 import electron，
  // 少传一项就会静默退回"非开发态"，pnpm dev 又变成一片"可执行文件缺失"
  assert.ok(/isPackaged:\s*app\.isPackaged/.test(mainTs), '未把 app.isPackaged 传给 parseBootFlags（开发态判定失效）')
  assert.ok(/devServerUrl:\s*process\.env\.VITE_DEV_SERVER_URL/.test(mainTs), '未把 VITE_DEV_SERVER_URL 传给 parseBootFlags（开发态判定失效）')
  assert.ok(/componentsDir:\s*process\.env\.TSS_COMPONENTS_DIR/.test(mainTs), '未把 TSS_COMPONENTS_DIR 传进去（开发态逃生门失效）')
  assert.ok(mainTs.includes('DEV_MODE_HINT'), '未把"开发模式已启用"写进启动日志（排障时看不到本次为何没跑三端）')
})

test('components/index.ts：调试模式不拉起三端、不做令牌自取/注册表补写、并在 get-status 里暴露标记', () => {
  assert.ok(/skipComponents\s*=\s*!!opts\?\.skipComponents/.test(compIndex), '未记住调试模式标记')
  assert.ok(/skipComponents,\s*\n\s*\}\)\)/.test(compIndex), 'components:get-status 未返回 skipComponents（渲染层无从快速收尾）')
  // 早退必须排在"拉起三端"之前：否则调了个界面，三端照样被拉起来。
  // 2026-11-10 起单机拉起收口到 startLocalComponents（启动期与切换期共用同一路径），
  // 断言跟着改到它身上 —— 本意不变：调试模式绝不能走到"真正拉起"。
  const earlyReturn = compIndex.indexOf('if (skipComponents) {')
  const startCall = compIndex.indexOf('void startLocalComponents()')
  assert.ok(earlyReturn > 0, '缺少调试模式早退分支')
  assert.ok(startCall > earlyReturn, '调试模式早退必须位于拉起三端之前')
  assert.ok(/if \(skipComponents\) return \{ ok: false, message: 'skip-components' \}/.test(compIndex),
    'startLocalComponents 自己也要挡住调试模式（切换运行模式不能绕过 skipComponents）')
  assert.ok(!/if \(skipComponents\) \{\s*pullLocalBootstrapToken/.test(compIndex), '调试模式下不得进入令牌自取轮询')
})

test('components/index.ts：组件失败（含 missing）必须以 ERROR 落日志', () => {
  assert.ok(compIndex.includes('guiLogError'), 'broadcast 未按严重级别落盘 —— "可执行文件缺失"仍不会进日志')
  assert.ok(/FAILURE_REASONS/.test(compIndex), '缺少失败原因集合（至少 missing/crashed/start-timeout/port-occupied/spawn-error）')
  for (const reason of ['missing', 'crashed', 'start-timeout', 'port-occupied', 'spawn-error']) {
    assert.ok(compIndex.includes(`'${reason}'`), `FAILURE_REASONS 缺少 ${reason}`)
  }
})

// ───────────────── ③ 调试模式：渲染层侧 -----------------

test('BootSplash 有调试模式分支：直接落 Debug 阶段并快速收尾（不等到 12s 超时）', () => {
  assert.ok(/snap\?\.skipComponents/.test(splash), '未读 skipComponents（调试模式下会白等 12s 兜底超时）')
  assert.ok(/stage\.value = 'Debug'/.test(splash), '未切到 Debug 阶段')
  assert.ok(/settle\('Debug'\)/.test(splash), '收尾时应保留 Debug 阶段文案（否则调试提示一闪即逝）')
  assert.ok(/if \(!running \|\| finished\.value \|\| debugSkip\.value\) return/.test(splash), '调试模式下不应再被状态广播推进（三端根本没起）')
  assert.ok(/v-if="debugSkip" class="bs-debug"/.test(splash), '缺少调试模式提示行（不说清楚会被当成"三端全坏了"）')
})

test('ComponentsPanel 有调试模式提示，并优先于 no-bundle 展示', () => {
  assert.ok(/r\.skipComponents === true/.test(panel), '设置页未读 skipComponents')
  assert.ok(/\$t\('Components\.Panel\.DebugMode'\)/.test(panel), '设置页缺少调试模式提示文案')
  assert.ok(/v-if="!noBundle && !debugSkip"/.test(panel), '调试模式下应显示提示而不是三行"未启动"状态')
})

// ───────────────── ④ 启动画面窗口尺寸（与加载画面同尺寸 → 启动完成还原） ─────────────────

test('windowManager：尺寸常量是唯一来源，且"缩小前先降最小尺寸"（否则 setSize 被静默钳住）', () => {
  assert.ok(/const MAIN_SIZE = \{ width: 1400, height: 900 \}/.test(wm), '缺主界面尺寸常量')
  assert.ok(/const BOOT_SIZE = \{ width: \d+, height: \d+ \}/.test(wm), '缺启动画面尺寸常量')
  // ★ 宽度必须 = BootSplash 卡片宽度（卡片 width:100% + 根层横向内边距 0）：
  //   用户 2026-10-08 反馈"左右两侧仍有 36px 空白"，根因就是窗口 520 比卡片 440 宽。
  //   这条把"窗口宽"与"卡片宽"钉成同一个数，改一边不改另一边立刻变红。
  assert.ok(/const BOOT_SIZE = \{ width: 440,/.test(wm), '启动窗口宽度必须 = 卡片宽度（440）')
  // winOptions 必须引用常量，不能再写死 1400/900（两处写死必然漂移）
  assert.ok(/width: MAIN_SIZE\.width,/.test(wm), 'winOptions 未引用 MAIN_SIZE')
  assert.ok(!/width: 1400,\s*\n\s*height: 900,/.test(wm), 'winOptions 里仍写死 1400/900')
  // ★ 顺序：最小尺寸必须排在 setSize 之前
  const enter = wm.slice(wm.indexOf('function enterBootLayout'), wm.indexOf('function exitBootLayout'))
  const minAt = enter.indexOf('setMinimumSize')
  const sizeAt = enter.indexOf('setSize')
  assert.ok(minAt > 0 && sizeAt > 0, 'enterBootLayout 应同时设置最小尺寸与窗口尺寸')
  assert.ok(minAt < sizeAt, '必须先降 setMinimumSize 再 setSize —— 反了会被 minWidth(1080) 钳住，缩小静默无效')
  assert.ok(/setResizable\(false\)/.test(enter), '紧凑阶段应禁止缩放（否则小窗口被拉大后卡片周围一片空白）')
})

test('windowManager：还原布局会一并恢复可缩放/最大化与最小尺寸，并有超时兜底', () => {
  const exitAt = wm.indexOf('function exitBootLayout')
  const exit = wm.slice(exitAt, exitAt + 900)
  assert.ok(/setResizable\(true\)/.test(exit), '还原时未恢复可缩放 —— 用户会发现"窗口再也拉不大了"')
  assert.ok(/setMaximizable\(true\)/.test(exit), '还原时未恢复可最大化')
  assert.ok(/setMinimumSize\(MAIN_MIN_SIZE\.width, MAIN_MIN_SIZE\.height\)/.test(exit), '还原时未恢复主界面最小尺寸')
  assert.ok(/setSize\(MAIN_SIZE\.width, MAIN_SIZE\.height\)/.test(exit), '还原时未回到主界面尺寸')
  // 兜底：渲染层异常时不能把用户永久关在小窗口里
  assert.ok(/BOOT_LAYOUT_MAX_MS/.test(wm) && /clearTimeout\(bootLayoutTimer\)/.test(wm), '缺少紧凑布局超时兜底/清理')
  assert.ok(/module\.exports = \{[\s\S]*enterBootLayout,[\s\S]*exitBootLayout,/.test(wm), '两个函数未导出（windowControls 无法转调）')
})

test('windowControls 只做 IPC 转调，不自己写死尺寸', () => {
  assert.ok(/'window:boot-compact'/.test(wc) && /'window:boot-finished'/.test(wc), '缺少两个新通道')
  assert.ok(/hooks\?\.enterBootLayout\?\.\(\)/.test(wc), '未转调 enterBootLayout')
  assert.ok(/hooks\?\.exitBootLayout\?\.\(\)/.test(wc), '未转调 exitBootLayout')
  // 尺寸只能有一处定义（windowManager）；这里出现数字就是"第二份真相"
  assert.ok(!/setSize\(\s*\d/.test(wc), 'windowControls 里出现了写死的窗口尺寸')
  assert.ok(/registerWindowControls\(\s*\(\) => getMainWindow\(\), \{ enterBootLayout, exitBootLayout, setBootHeight \}\)/.test(mainTs),
    'main.ts 未把三个钩子注入 registerWindowControls')
})

// ───────────────── ⑥ 高度自适应：卡片量高 → 窗口等高（2026-10-08 二次修正） ─────────────────

test('BootSplash：卡片撑满窗口宽 + 实测高度回传（消除左右空白与纵向滚动条）', () => {
  // 横向：卡片即窗口（根层横向内边距 0、卡片 width:100%）——两侧不留白
  const rootCss = splash.slice(splash.indexOf('.bs-root {'), splash.indexOf('.bs-card {'))
  const cardCss = splash.slice(splash.indexOf('.bs-card {'), splash.indexOf('.bs-logo {'))
  assert.ok(/padding:\s*0\s*;/.test(rootCss), '.bs-root 横向内边距必须为 0（否则卡片两侧留白）')
  assert.ok(/width:\s*100%\s*;/.test(cardCss), '.bs-card 必须 width:100% 撑满窗口')
  // ★ 不得再用 min(440px,86vw) 定宽：纵向滚动条会压小 vw ⇒ 卡片忽宽忽窄（用户看到的"36px"就是这么来的）
  assert.ok(!/width:\s*min\(440px/.test(cardCss), '.bs-card 不得再用 min(440px,86vw) 定宽（会被滚动条压小，留白忽大忽小）')

  // 纵向：ResizeObserver 盯着卡片，实测高度回传主进程
  assert.ok(/ref="cardEl"/.test(splash), '卡片缺少 cardEl 引用（量不到高度）')
  assert.ok(/new ResizeObserver\(/.test(splash), '缺少 ResizeObserver —— 失败行撑高卡片后窗口不会跟着长，仍会出滚动条')
  assert.ok(/sizeObserver\.observe\(cardEl\.value\)/.test(splash), 'ResizeObserver 未观察到卡片')
  assert.ok(/window\.api\?\.windowBootHeight\?\.\(h\)/.test(splash), '实测高度未回传主进程')
  // 只回传高度：回传宽度会在"滚动条占宽"时形成"窗口收窄→卡片更窄→再收窄"的反馈环
  assert.ok(!/windowBootWidth/.test(splash) && !/windowBootWidth/.test(preload), '不得回传宽度（会形成收窄反馈环）')
})

test('主进程：window:boot-height 通道贯通（preload → windowControls → windowManager.setBootHeight）', () => {
  assert.ok(/windowBootHeight: \(height: number\) => ipcRenderer\.send\('window:boot-height', height\)/.test(preload),
    'preload 未暴露 windowBootHeight')
  assert.ok(/'window:boot-height'/.test(wc), 'windowControls 缺少 window:boot-height 通道')
  assert.ok(/hooks\?\.setBootHeight\?\.\(Number\(height\)\)/.test(wc), 'windowControls 未转调 setBootHeight')
  assert.ok(/setBootHeight,/.test(wm) && /function setBootHeight\(/.test(wm), 'windowManager 未实现/导出 setBootHeight')
  // ★ Windows 上对"不可缩放"窗口调 setSize 可能被忽略 ⇒ 应用高度前必须先放开可缩放
  const apply = wm.slice(wm.indexOf('function applyBootHeight'), wm.indexOf('function setBootHeight'))
  assert.ok(/setResizable\(true\)/.test(apply), 'applyBootHeight 必须先 setResizable(true)（否则锁死后 setSize 静默失效）')
  assert.ok(/setResizable\(false\)/.test(apply), 'applyBootHeight 改完要锁回去（用户仍拖不大）')
  const minAt = apply.indexOf('setMinimumSize')
  const sizeAt = apply.indexOf('setSize')
  assert.ok(minAt > 0 && sizeAt > 0 && minAt < sizeAt, 'applyBootHeight 仍是"先降最小尺寸再 setSize"')
  // 未进紧凑布局时先记住实测值，enterBootLayout 用它（避免先闪一帧默认高度）
  assert.ok(/bootHeightMeasured \|\| BOOT_SIZE\.height/.test(wm), 'enterBootLayout 未使用实测高度（会先闪默认高度）')
  assert.ok(/bootLayoutActive = false;/.test(wm), 'exitBootLayout 未复位紧凑标记（启动画面结束后仍会改主窗口尺寸）')
})

test('preload/渲染层接线：显示窗口前先缩、启动完成后还原', () => {
  assert.ok(/windowBootCompact: \(\) => ipcRenderer\.send\('window:boot-compact'\)/.test(preload), 'preload 未暴露 windowBootCompact')
  assert.ok(/windowBootFinished: \(\) => ipcRenderer\.send\('window:boot-finished'\)/.test(preload), 'preload 未暴露 windowBootFinished')
  // 首次启动（已同意）路径：先 compact 再 show
  const agreedAt = appVue.indexOf('if (agreed && agreed === LEGAL_CONSENT_VERSION)')
  const seg = appVue.slice(agreedAt, agreedAt + 900)
  assert.ok(seg.indexOf('windowBootCompact') > 0 && seg.indexOf('windowBootCompact') < seg.indexOf('windowShow'),
    'App.vue：应"先缩窗口、后显示"，否则用户会先看到大窗口再跳成小窗口')
  assert.ok(/function onLegalAgreed[\s\S]{0,600}windowBootCompact/.test(appVue), '首启同意后未补一次紧凑布局')
  const doneAt = appVue.indexOf('function onBootSplashDone')
  const doneSeg = appVue.slice(doneAt, doneAt + 600)
  assert.ok(doneSeg.indexOf('windowBootFinished') > 0 && doneSeg.indexOf('windowBootFinished') < doneSeg.indexOf('windowShow'),
    'App.vue：收尾应先还原尺寸再确保可见（反过来会看到"先变大再出内容"的两段跳变）')
})

// ───────────────── ⑤ 语言包（中英同补） ─────────────────

test('新增文案键在中英两包都存在且非空', () => {
  for (const key of ['Boot.StageDebug', 'Boot.DebugNotice', 'Components.Panel.DebugMode']) {
    const vCn = at(cn, key)
    const vEn = at(en, key)
    assert.equal(typeof vCn, 'string', `cn.json 缺键 ${key}`)
    assert.equal(typeof vEn, 'string', `en.json 缺键 ${key}`)
    assert.ok(String(vCn).length > 0 && String(vEn).length > 0, `${key} 不能为空`)
  }
  // 调试模式是"用户显式要求"，英文包不得写成中文（四端约定）
  assert.ok(!/[\u4e00-\u9fff]/.test(String(at(en, 'Boot.StageDebug'))), 'en 包的 StageDebug 里混入了中文')
})
