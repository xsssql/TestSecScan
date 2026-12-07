/**
 * tests/ghostCommandGuard.test.ts —— GUI→控制器「幽灵命令」护栏（2026-11-06）
 *
 * 由来：3.983 联调发现 GUI 勾选 POC 时发送的 `ToggleSingleVulnStatus` 控制器从未实现
 * （每次勾选都在控制器日志/状态栏刷"命令未找到"噪音），已删除。为防同类缺陷回潮，
 * 本护栏把「GUI 发送命令 vs 控制器路由」的系统性排查固化为测试：
 *
 *   1. 提取 GUI 全部 TCP 发送命令（TcpSend('MainGui','X',...) 字面量 + 发送对象的
 *      CommandA: 'X'（排除 *Result——那是回包监听 case，不是发送））；
 *   2. 断言每个命令在控制器任意 .go 文件中有字符串命中（路由分散在 TcpGuiData.go、
 *      GuiFirstCommands.go、nodelog/upgradeproto 常量 case，逐文件白名单不可维护，
 *      故采用"控制器全局字符串命中"口径）；
 *   3. ToggleSingleVulnStatus 必须已从 GUI 消失（钉死删除不回潮）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'

const GUI_SRC = join(import.meta.dirname, '..', 'src')
const REPO = join(import.meta.dirname, '..', '..')
// 控制器路由分布在 TestSecController（TcpGuiData/GuiFirstCommands）与共享协议包
// TestSecTcpSec（nodelog/upgradeproto 命令常量）——两处都要扫，漏一处会误报幽灵
const CTL_DIRS = [
    join(REPO, 'TestSecController'),
    join(REPO, 'TestSecTcpSec'),
]

/** 递归收集 GUI 源码 .vue/.ts（排除编译产物与废弃副本目录） */
function collectFiles(dir: string, out: string[] = []): string[] {
    for (const name of readdirSync(dir)) {
        if (name === 'node_modules' || name === 'components1' || name.endsWith('.js') || name.endsWith('.js.map')) continue
        const p = join(dir, name)
        const st = statSync(p)
        if (st.isDirectory()) collectFiles(p, out)
        else if (name.endsWith('.vue') || name.endsWith('.ts')) out.push(p)
    }
    return out
}

// ───────────────── GUI 发送命令清单 ─────────────────

const guiFiles = collectFiles(GUI_SRC)
const sendCmds = new Map<string, Set<string>>() // 命令名 → 引用文件

for (const f of guiFiles) {
    const s = readFileSync(f, 'utf8')
    const rel = f.slice(GUI_SRC.length + 1)
    // ① 字面量直发：TcpSend('MainGui', 'X', ...) / TcpSend("MainGui", "X", ...)
    for (const m of s.matchAll(/TcpSend\(\s*['"]MainGui['"]\s*,\s*['"]([A-Za-z0-9_]+)['"]/g)) {
        if (!sendCmds.has(m[1])) sendCmds.set(m[1], new Set())
        sendCmds.get(m[1])!.add(rel)
    }
    // ② 发送对象：CommandA: 'X' —— 排除 *Result（回包监听 case 的命令名）
    for (const m of s.matchAll(/CommandA\s*:\s*['"]([A-Za-z0-9_]+)['"]/g)) {
        if (m[1].endsWith('Result')) continue
        if (!sendCmds.has(m[1])) sendCmds.set(m[1], new Set())
        sendCmds.get(m[1])!.add(rel)
    }
}

// ───────────────── 控制器侧字符串全集 ─────────────────

function collectGoFiles(dir: string, out: string[] = []): string[] {
    for (const name of readdirSync(dir)) {
        const p = join(dir, name)
        const st = statSync(p)
        if (st.isDirectory()) collectGoFiles(p, out)
        else if (name.endsWith('.go')) out.push(p)
    }
    return out
}
const goFiles = CTL_DIRS.flatMap(d => collectGoFiles(d))
const goText = goFiles.map(f => readFileSync(f, 'utf8')).join('\n')

// ───────────────── 护栏断言 ─────────────────

test('幽灵命令护栏：GUI 每条 TCP 发送命令在控制器都有路由/实现', () => {
    const missing: string[] = []
    for (const [cmd, files] of sendCmds) {
        if (!goText.includes(`"${cmd}"`)) {
            missing.push(`${cmd} ← ${[...files][0]}`)
        }
    }
    assert.equal(missing.length, 0,
        `发现 ${missing.length} 条幽灵命令（GUI 发送但控制器无任何实现，运行时只会刷"命令未找到"）：\n  ` +
        missing.join('\n  '))
})

test('钉死：ToggleSingleVulnStatus 已从 GUI 删除且不得回潮', () => {
    for (const f of guiFiles) {
        const s = readFileSync(f, 'utf8')
        assert.doesNotMatch(s, /ToggleSingleVulnStatus/,
            `${f} 不得再发送 ToggleSingleVulnStatus（控制器从未实现；勾选快照由 SelectionHistory 本地维护）`)
    }
})

test('护栏自检：命令清单规模合理（防提取逻辑失效静默通过）', () => {
    assert.ok(sendCmds.size >= 150,
        `GUI TCP 命令提取到 ${sendCmds.size} 条，低于预期（提取逻辑可能失效）`)
    assert.ok(goFiles.length > 100, `控制器 .go 文件 ${goFiles.length} 个，读取可能失效`)
})
