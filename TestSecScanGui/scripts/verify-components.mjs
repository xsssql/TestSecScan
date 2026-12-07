/**
 * scripts/verify-components.mjs —— 三端释放/守护实机集成验证（2026-10-03 新增）
 *
 * 对**真实的免安装包**跑一轮完整链路（manual/integration，不进 CI）：
 *   解包 zip → 结构核对 → 释放通道（首装释放）→ 预置隔离端口 → 守护拉起三端
 *   → 外部杀掉控制器 → 验证退避自愈 → stopAll → 验证进程树清干净。
 *
 * 用法（在 TestSecScanGui 目录下）：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs \
 *     scripts/verify-components.mjs --zip <TestSecScan-update.zip 或 portable zip> [--port 19527]
 *
 * 为什么预置端口：验证机可能已有开发实例占用默认 8812（supervisor 会把它判成 external
 * 而跳过拉起）；预置 `ctl.TcpSec.ListenPort` 与三端 `ControllerAddr` 到临时根的配置里，
 * 让整条链路（含引导令牌补写）都隔离在临时根内。
 */
import { execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { ensureComponentsReleased } from '../electron/eleMain/components/release.ts'
import { ComponentSupervisor } from '../electron/eleMain/components/supervisor.ts'

const argv = process.argv.slice(2)
function argOf(name) {
  const i = argv.indexOf(name)
  return i >= 0 ? argv[i + 1] : undefined
}
const zipPath = argOf('--zip')
const isolatePort = argOf('--port') || '19527'
if (!zipPath || !fs.existsSync(zipPath)) {
  console.error('用法: node ... verify-components.mjs --zip <portable.zip> [--port 19527]')
  process.exit(1)
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const failures = []
function check(name, ok, detail = '') {
  console.log(`${ok ? '✅' : '❌'} ${name}${detail ? ' —— ' + detail : ''}`)
  if (!ok) failures.push(name)
}

function run(cmd, args) {
  return execFileSync(cmd, args, { encoding: 'utf-8', windowsHide: true })
}

// ── ① 解包到全新临时安装根 ──────────────────────────────────────────────
const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-verify-'))
console.log('安装根:', root)
spawn('powershell', [
  '-NoProfile', '-Command',
  `Expand-Archive -LiteralPath '${zipPath}' -DestinationPath '${root}' -Force`,
], { stdio: 'ignore' }).on('exit', (code) => {
  if (code !== 0) {
    console.error('解包失败')
    process.exit(1)
  }
  main().catch((e) => {
    console.error('验证脚本异常:', e)
    process.exit(1)
  })
})

async function main() {
  // ── ② 包结构核对（升级链路 + 捆绑契约）───────────────────────────────
  const exeNames = fs.readdirSync(root).filter((f) => f.toLowerCase().endsWith('.exe'))
  check('包内有 GUI 可执行文件', exeNames.some((f) => /TestSec(Scan)?\.exe/i.test(f)), exeNames.join(','))
  check('根目录有独立更新器', fs.existsSync(path.join(root, 'TestSecScanUpdater.exe')))
  check('GuiConfig/install.json 存在', fs.existsSync(path.join(root, 'GuiConfig', 'install.json')))
  const bundleDir = path.join(root, 'resources', 'components')
  for (const d of ['Controller', 'ScanNode', 'AiAgent']) {
    check(`捆绑目录 resources/components/${d}`, fs.existsSync(path.join(bundleDir, d)))
  }
  check('包内 manifest.json', fs.existsSync(path.join(bundleDir, 'manifest.json')))

  // ②.5 根目录布局核对（2026-10-04 新契约）：三端必须已按规划目录铺在安装根
  // （安装根 = zip 根 / $INSTDIR，md/打包与路径方案.md 第四节），安装时即就位、
  // 不依赖 GUI 首启释放；释放通道此时应全部 upToDate。
  const rootExeNames = {
    Controller: 'TestSecController.exe',
    ScanNode: 'TestSecScanClient.exe',
    AiAgent: 'TestSecScanAiAgent.exe',
  }
  for (const [dir, exe] of Object.entries(rootExeNames)) {
    check(`根目录 ${dir}/${exe} 已铺好`, fs.existsSync(path.join(root, dir, exe)))
  }

  // ── ③ 释放通道（预铺布局 → 校验；误删 → 修复重释放）──────────────────
  // 2026-10-04 起三端已按规划目录预铺（②.5），首跑应当**全部 upToDate**（不再有"首装释放"）；
  // 释放/修复通道改用"误删修复"场景验证：删掉一个 exe → 重释放补齐。
  const release = await ensureComponentsReleased(root, bundleDir)
  check('释放 outcome=ok', release.outcome === 'ok', release.message || '')
  check(
    '预铺布局下三端全部 upToDate（无需释放）',
    release.released.length === 0 && release.upToDate.length === 3,
    `released=${JSON.stringify(release.released)} upToDate=${JSON.stringify(release.upToDate)}`,
  )
  const repairTarget = path.join(release.releaseRoot, 'Controller', 'TestSecController.exe')
  fs.rmSync(repairTarget, { force: true })
  const repaired = await ensureComponentsReleased(root, bundleDir)
  check('误删控制器 exe → 修复重释放', repaired.released.includes('controller'), JSON.stringify(repaired.released))
  // 修复后再跑一遍必须全部 upToDate（幂等）
  const again = await ensureComponentsReleased(root, bundleDir)
  check('修复后二次校验全部 upToDate', again.released.length === 0 && again.upToDate.length === 3)

  // ── ④ 预置隔离端口（避开宿主机上可能存在的默认端口实例）──────────────
  const seed = (rel, content) => {
    const p = path.join(release.releaseRoot, rel)
    fs.mkdirSync(path.dirname(p), { recursive: true })
    fs.writeFileSync(p, content)
  }
  seed('Controller/CtlConfig/CtlConfig.yaml', `ctl:\n  TcpSec:\n    ListenPort: 0.0.0.0:${isolatePort}\n`)
  seed('ScanNode/ScanConfig/ScanConfig.yaml', `scan:\n  ControllerAddr: 127.0.0.1:${isolatePort}\n`)
  seed('AiAgent/AiConfig/AiAgent.yaml', `ai:\n  ControllerAddr: 127.0.0.1:${isolatePort}\n`)

  // ── ⑤ 守护拉起 ──────────────────────────────────────────────────────
  const sup = new ComponentSupervisor(release.releaseRoot, {})
  await sup.start()
  await sleep(8000) // 留给另两端完成观察窗与令牌补写
  let st = Object.fromEntries(sup.statuses().map((s) => [s.name, s]))
  for (const n of ['controller', 'scanner', 'aiagent']) {
    check(`守护拉起 ${n} → running`, st[n].state === 'running', `state=${st[n].state} detail=${st[n].detail || ''}`)
  }
  const ctlPid = st.controller.pid
  check('控制器有 PID', !!ctlPid, String(ctlPid))

  // ── ⑥ 外部杀掉控制器 → 退避自愈 ─────────────────────────────────────
  if (!ctlPid) {
    failures.push('控制器无 PID，跳过自愈验证')
  } else {
    run('taskkill', ['/PID', String(ctlPid), '/F'])
    await sleep(10000) // 退避 1s + spawn + 就绪探测
    st = Object.fromEntries(sup.statuses().map((s) => [s.name, s]))
    check(
      '控制器被杀后自愈（attempts+1 且回到 running）',
      st.controller.state === 'running' && st.controller.attempts >= 2 && st.controller.pid !== ctlPid,
      `state=${st.controller.state} attempts=${st.controller.attempts}`,
    )
  }

  // ── ⑦ stopAll → 进程树清干净 ────────────────────────────────────────
  const beforePids = sup.statuses().filter((s) => s.pid).map((s) => s.pid)
  sup.stopAll()
  await sleep(4000)
  let alive = []
  for (const pid of beforePids) {
    try {
      const out = run('tasklist', ['/FI', `PID eq ${pid}`, '/FO', 'CSV', '/NH'])
      if (out.includes(String(pid))) alive.push(pid)
    } catch {
      // tasklist 对不存在 PID 返回非零 → 视为已退出
    }
  }
  check('stopAll 后三端进程全部退出', alive.length === 0, alive.length ? '残留 PID: ' + alive.join(',') : '')

  console.log('─'.repeat(60))
  if (failures.length) {
    console.error(`验证未通过（${failures.length} 项）: ${failures.join('；')}`)
    process.exit(1)
  }
  console.log('✅ 三端释放/守护全链路验证通过')
  process.exit(0)
}
