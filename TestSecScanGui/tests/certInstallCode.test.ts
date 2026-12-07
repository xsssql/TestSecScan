/**
 * tests/certInstallCode.test.ts —— 「自动安装根证书」结果渲染护栏（2026-10-16）
 *
 * 三个真实报障（都在同一条链路上，且都不会报错、只会显示得不对）：
 *  1. 汇总里占位符失灵：语言包写成 Java MessageFormat 风格 `%{total}`，vue-i18n 只认 `{total}`，
 *     于是界面上显示「共 %1 个扫描节点：成功 %1，失败 %0，未响应 %0」——**多出来的 `%` 是字面量**；
 *  2. 明细文案是节点发来的中文，英文界面下露中文（四端语言包约定：界面文案按查看者语言渲染）
 *     ⇒ 节点只回短代码（mitmca.Code*），GUI 按代码取语言包；
 *  3. 权限不足与其它失败混在一起报"安装失败"，用户不知道该干什么 ⇒ 短代码区分 need-root。
 *
 * 本文件把「语言包无非法占位符」「汇总渲染无裸 %」「短代码与 Go 端逐字一致」「明细文案映射与兜底」
 * 全部钉死；Go 端对应护栏见 TestSecTcpSec/mitmca/trust_test.go。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import {
    CERT_INSTALL_CODE_KEYS,
    certInstallDetailKey,
    certInstallDetailMark,
    certInstallDetailText,
} from '../src/components/js/utils/certInstallCode.ts'
import { cnOf } from './helpers/i18nTest.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const REPO_ROOT = join(GUI_ROOT, '..')
/** 读跨工程文件（控制器/扫描节点/共享库），用于跨端契约护栏 */
const readRepo = (rel: string) => readFileSync(join(REPO_ROOT, rel), 'utf8')

const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

const leaf = (pack: any, key: string) => key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)
const flatValues = (o: any, out: string[] = []): string[] => {
    for (const v of Object.values(o || {})) {
        if (v && typeof v === 'object') flatValues(v, out)
        else if (typeof v === 'string') out.push(v)
    }
    return out
}

// ───────────────── ① 语言包不得含 %{…}（用户看到的 %1/%0 根因） ─────────────────

test('语言包不得出现 %{x} 风格占位符（vue-i18n 只认 {x}，% 会原样显示）', () => {
    const hit = (pack: any) => flatValues(pack).filter((v) => v.includes('%{'))
    assert.deepEqual(hit(cnPack), [], 'cn 包含 %{：界面会显示「%1」这种字面量')
    assert.deepEqual(hit(enPack), [], 'en 包含 %{：界面会显示「%1」这种字面量')
})

test('安装汇总渲染后不含裸 %（含数字/占位符残留）', () => {
    const text = cnOf('TaskSettings1Tab.InstallRootCertSummary', { total: 3, ok: 1, failed: 1, pending: 1 })
    assert.ok(!/%\s*\d/.test(text), `汇总里出现了裸 %% 占位符：${text}`)
    assert.equal(text, '共 3 个扫描节点：成功 1，失败 1，未响应 1。')
    const en = cnOf('TaskSettings1Tab.InstallRootCertSummary', { total: 3, ok: 1, failed: 1, pending: 1 })
    assert.ok(!en.includes('{total}') && !en.includes('%'), `英文汇总渲染异常：${en}`)
})

// ───────────────── ② 短代码与 Go 端逐字一致（跨端契约） ─────────────────

test('短代码集合与 TestSecTcpSec/mitmca/trust.go 的 Code* 常量逐字一致', () => {
    const go = readRepo('TestSecTcpSec/mitmca/trust.go')
    const codes = new Set<string>()
    for (const m of go.matchAll(/Code\w+\s*=\s*"([^"]+)"/g)) codes.add(m[1])
    assert.ok(codes.size >= 6, `未能从 trust.go 解析出短代码常量（实际 ${codes.size} 个）`)
    assert.deepEqual([...codes].sort(), Object.keys(CERT_INSTALL_CODE_KEYS).sort(),
        'Go 端与 GUI 的短代码集合不一致：改一端必须同步另一端（含语言包键）')
})

test('每个短代码的语言包键在 cn/en 中都存在', () => {
    for (const [code, key] of Object.entries(CERT_INSTALL_CODE_KEYS)) {
        assert.equal(typeof leaf(cnPack, key), 'string', `短代码 ${code} 的键 ${key} 缺中文文案`)
        assert.equal(typeof leaf(enPack, key), 'string', `短代码 ${code} 的键 ${key} 缺英文文案`)
    }
})

// ───────────────── ③ 明细文案映射与兜底 ─────────────────

test('明细文案：短代码优先取语言包；未知代码回退节点原文', () => {
    const t = (k: string) => cnOf(k)
    assert.equal(
        certInstallDetailText({ Code: 'ok', Message: '节点原始中文' }, t),
        cnOf('TaskSettings1Tab.CertDetailOk'),
    )
    assert.equal(certInstallDetailText({ Code: 'watch-out', Message: '未来新增的说明' }, t), '未来新增的说明')
    assert.equal(certInstallDetailText({ Message: '老节点没有 Code' }, t), '老节点没有 Code')
})

test('明细文案：只有 NeedRoot 布尔（旧节点）也要本地化成"请以管理员/root 运行"', () => {
    const text = certInstallDetailText({ OK: false, NeedRoot: true, Message: '' }, (k) => cnOf(k))
    assert.ok(text.includes('管理员') && text.includes('root'), `权限指引必须同时给出管理员与 root：${text}`)
})

test('明细标记：ok-partial 属"半成功"用 ✅，失败用 ❌', () => {
    assert.equal(certInstallDetailMark({ Code: 'ok' }), '✅')
    assert.equal(certInstallDetailMark({ Code: 'ok-partial' }), '✅')
    assert.equal(certInstallDetailMark({ Code: 'ok-user' }), '✅')
    assert.equal(certInstallDetailMark({ Code: 'need-root' }), '❌')
    assert.equal(certInstallDetailMark({ Code: 'failed' }), '❌')
    assert.equal(certInstallDetailMark({ OK: true }), '✅', '老节点无 Code 时按 OK 判定')
    assert.equal(certInstallDetailMark({ OK: false }), '❌')
})

// ───────────────── ④ 接线（改回旧写法要能被发现） ─────────────────

test('GUI 接线：明细走短代码映射，且控制器兜底说明必须显示', () => {
    const vue = read('../src/components/NewWebTask.vue')
    assert.ok(vue.includes('certInstallDetailText(d, (k) => t(k))'), '明细文案必须走短代码映射')
    assert.ok(vue.includes('certInstallDetailMark(d)'), '明细标记必须按短代码判定')
    assert.ok(/const ctlMsg = String\(res\.Message \|\| ''\)\.trim\(\)/.test(vue) && vue.includes('if (ctlMsg) parts.push(ctlMsg)'),
        '控制器兜底说明（无在线节点/尚未生成证书）必须进入提示正文，否则只剩"共 0 个节点"的空汇总')
})

test('协议结构体三端都带 Code 字段（节点 → 控制器镜像）', () => {
    const node = readRepo('TestSecScanClient/scanFun/MitmRootCert.go')
    const ctl = readRepo('TestSecController/dispatch/MitmRootCert.go')
    assert.ok(/Code\s+string\s+`json:"Code"`/.test(node), '节点 MitmCertInstallResult 必须带 Code')
    assert.ok(/Code\s+string\s+`json:"Code"`/.test(ctl), '控制器镜像结构体必须带 Code（透传给 GUI）')
    assert.ok(node.includes('Code:        out.Code,'), '节点正常路径必须回填 mitmca 给的短代码')
})
