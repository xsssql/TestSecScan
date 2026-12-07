/**
 * tests/scanResultInitialLoading.test.ts —— 首屏扫描结果必须有可见加载进度（2026-10-21）
 *
 * 报障（用户）：任务漏洞很多（误报多，实测 2000+ 条）时，任务列表右键「查看扫描结果」，
 * 整个结果面板打开后**没有任何结果**。用户无法判断是"正在加载 / 出 bug / 已经加载完"。
 *
 * 真因：控制器首屏要解析该任务**全量行**算等级统计/域名分组，返回前 GUI 左侧树是空的；
 * 而此前只有「加载更多」有 loading，首屏与切页签刷新没有任何状态提示。
 *
 * 本护栏钉住四件事：
 *  1. 首屏/刷新请求发出后必须进入加载态（onMounted 与 refreshScanResult 都要 beginResultLoading）；
 *  2. 首屏回包（Offset=0）必须结束加载态，失败回包/超时必须转成"失败 + 重试"；
 *  3. 没有可显示结果时盖全屏加载卡片；已有结果时只显示顶部细条，不遮挡用户正在看的树；
 *  4. 中英语言包键齐全、占位符序列一致（{seconds}/{total}）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8')
const leaf = (pack: any, key: string): unknown =>
    key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)

const cnPack = JSON.parse(read('GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('GuiConfig/language/en.json'))
const panel = read('src/components/ScanResult.vue')

const placeholders = (s: string): string[] =>
    (String(s).match(/\{[A-Za-z0-9_]+\}/g) || []).slice().sort()

// ───────────────── ① 语言包 ─────────────────

test('首屏加载文案中英齐全，占位符序列一致', () => {
    const keys = ['Title', 'Elapsed', 'Expected', 'Hint', 'SlowHint', 'Refreshing', 'Timeout', 'FailedTitle', 'Retry', 'Empty']
    for (const key of keys) {
        const cn = leaf(cnPack, `ScanResult.Loading.${key}`)
        const en = leaf(enPack, `ScanResult.Loading.${key}`)
        assert.equal(typeof cn, 'string', `cn 缺少 ScanResult.Loading.${key}`)
        assert.equal(typeof en, 'string', `en 缺少 ScanResult.Loading.${key}`)
        assert.ok(String(cn).trim() && String(en).trim(), `ScanResult.Loading.${key} 不得为空`)
        assert.deepEqual(placeholders(String(en)), placeholders(String(cn)),
            `ScanResult.Loading.${key} 中英占位符序列必须一致`)
        // 英文包不得残留中文（护栏会拦，这里只针对本组新增键做定点检查）
        assert.ok(!/[\u4e00-\u9fff]/.test(String(en)), `ScanResult.Loading.${key} 英文包残留中文`)
    }
    // 计时与预计条数必须真的接到文案里，否则用户看到的只是固定文案
    assert.ok(String(leaf(cnPack, 'ScanResult.Loading.Elapsed')).includes('{seconds}'))
    assert.ok(String(leaf(cnPack, 'ScanResult.Loading.Expected')).includes('{total}'))
    assert.ok(String(leaf(cnPack, 'ScanResult.Loading.Timeout')).includes('{seconds}'))
})

// ───────────────── ② 首屏加载态的进入/退出 ─────────────────

test('GUI：首屏与刷新都必须进入加载态', () => {
    assert.ok(panel.includes('beginResultLoading()'), '必须调用 beginResultLoading')
    // onMounted：App.vue 在新建页签时已发出首屏请求，组件挂载后要立刻给出可见反馈
    assert.match(panel, /onMounted\(\(\)\s*=>\s*\{[\s\S]{0,400}beginResultLoading\(\)/,
        'onMounted 必须 beginResultLoading（首屏打开时就要有加载提示）')
    // 切页签刷新：active watcher → refreshScanResult → beginResultLoading
    assert.match(panel, /const refreshScanResult[\s\S]{0,600}beginResultLoading\(\)/,
        'refreshScanResult 必须 beginResultLoading（切页签刷新同样要有提示）')
    assert.ok(panel.includes('resultLoadingElapsed'), '必须有已等待秒数（让用户看到还在动）')
    assert.match(panel, /setInterval\([\s\S]{0,160}resultLoadingElapsed\.value\+\+/, '每秒必须递增已等待秒数')
})

test('GUI：首屏回包结束加载态，失败/超时给出可重试的明确原因', () => {
    assert.ok(panel.includes('FIRST_LOAD_TIMEOUT_MS'), '必须有首屏加载超时常量')
    assert.ok(panel.includes('resultFirstLoadError'), '必须有首屏错误状态')
    assert.match(panel, /if\s*\(pageOffset\s*===\s*0\)\s*finishResultLoading\(\)/,
        'Offset=0 的首屏回包必须结束加载态')
    assert.match(panel, /failResultLoading\(t\('ScanResult\.Loading\.Timeout'/,
        '超时后必须转成 Timeout 文案')
    assert.ok(panel.includes('retryFirstLoad'), '必须有重试入口')
    assert.ok(panel.includes("$t('ScanResult.Loading.Retry')"), '错误卡片必须显示重新加载按钮')
    assert.ok(panel.includes('clearResultLoadingTimers'), '卸载/成功/失败时必须清理计时器')
    assert.match(panel, /onUnmounted\(\(\)\s*=>\s*\{[\s\S]{0,120}clearResultLoadingTimers\(\)/,
        '组件卸载必须清理首屏加载计时器')
})

// ───────────────── ③ 加载 UI 的层级与状态区分 ─────────────────

test('GUI：无结果时盖全屏加载卡片，有结果时只显示顶部细条', () => {
    assert.ok(panel.includes('resultInitialLoading'), '必须区分"首屏还没有结果"')
    assert.match(panel, /v-if="resultLoading && !resultInitialLoading/,
        '已有结果时刷新应走顶部细条，不得遮挡树')
    assert.match(panel, /v-if="resultInitialLoading \|\| resultInitialErrorVisible \|\| resultEmptyLoaded"/,
        '没有可显示结果时必须显示加载/失败/空结果卡片')
    assert.ok(panel.includes('scan-result-loading-overlay'), '缺少加载遮罩样式类')
    assert.ok(panel.includes('scan-result-refreshing'), '缺少刷新状态条样式类')
    // 预计条数：任务列表行上已有等级计数，加载期间就能告诉用户"这任务有多少条"
    assert.match(panel, /loadingExpectedTotal\s*>\s*0[\s\S]{0,200}ScanResult\.Loading\.Expected/,
        '加载卡片应展示预计漏洞条数（大任务让用户有心理预期）')
    assert.match(panel, /totalOfStats\(vulnStats\.value\)\s*\+\s*excludedOfStats\(vulnStats\.value\)/,
        '预计条数必须含误报/已忽略行（用户报障的 2000+ 条大量是误报）')
    // 加载完成后 0 条要明确说"加载完成且没有结果"，不能与"还在加载"混淆
    assert.match(panel, /resultLoadedOnce/, '必须记录是否成功完成过一次首屏加载')
    assert.match(panel, /ScanResult\.Loading\.Empty/, '加载完成且 0 条必须有明确空结果文案')
})
