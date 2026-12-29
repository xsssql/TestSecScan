/**
 * tests/vulnPacketNav.test.ts —— 漏洞详情「原始包 + POC 包 + 判定包」序列护栏（2026-10-21）
 *
 * 用户口径：漏洞详情请求/响应页的「上一个/下一个」只在本漏洞自己的数据包之间切换：
 *   1 个原始被动流量包 + N 个 POC 构建请求包；判定包、原始包用胶囊标出。
 * 之前 N<=1 时会回退去切"上一个/下一个 URL/漏洞"，且原始包藏在独立按钮里、判定包无标记。
 *
 * 本文件钉死：
 *  1. 合并序列的索引（原始包占 0 号位、POC 索引偏移）不能差一位；
 *  2. 判定包索引优先取 HitResponseIndex，其次 ResponseIndex（-1=最后，-100 不猜）；
 *  3. 组件接线：不再 emit previous/next-request，改用 jumpToPacket；胶囊文案键中英齐备。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
    buildPacketSlots,
    clampPacketIndex,
    defaultPacketIndex,
    resolveJudgePocIndexes,
} from '../src/components/js/utils/vulnPacketNav.ts'
import { packFingerprint } from '../electron/eleMain/langPack.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))
const leaf = (pack: any, key: string): unknown =>
    key.split('.').reduce((o: any, k: string) => (o == null ? undefined : o[k]), pack)

// ───────────────── ① 合并序列 ─────────────────

test('buildPacketSlots：1 个原始包 + 4 个 POC 包 = 5 个，索引 0..4', () => {
    const slots = buildPacketSlots({
        hasOriginal: true,
        originalRequest: 'orig-req',
        originalResponse: 'orig-resp',
        requests: ['r0', 'r1', 'r2', 'r3'],
        responses: ['s0', 's1', 's2', 's3'],
        protocols: ['', '', 'tcp', ''],
        times: [11, 22, 33, 44],
        judgePocIndexes: [1, 3],
    })
    assert.equal(slots.length, 5)
    assert.deepEqual(slots.map((s) => s.index), [0, 1, 2, 3, 4])
    assert.equal(slots[0].kind, 'original')
    assert.equal(slots[0].pocIndex, -1)
    assert.equal(slots[0].judge, false)
    assert.equal(slots[0].request, 'orig-req')
    assert.equal(slots[1].kind, 'poc')
    assert.equal(slots[1].pocIndex, 0)
    assert.equal(slots[1].judge, false)
    assert.equal(slots[2].judge, true, 'POC index 1（合并 index 2）应是判定包')
    assert.equal(slots[4].judge, true, 'POC index 3（合并 index 4）应是判定包')
    assert.equal(slots[3].protocol, 'tcp', '协议必须跟随 POC 索引')
})

test('buildPacketSlots：没有原始包时 POC 从 0 开始；原始包加载中保留空槽位', () => {
    const noOrig = buildPacketSlots({ hasOriginal: false, requests: ['r0', 'r1'], responses: ['s0', 's1'] })
    assert.deepEqual(noOrig.map((s) => [s.index, s.pocIndex, s.kind]), [[0, 0, 'poc'], [1, 1, 'poc']])

    const loading = buildPacketSlots({ hasOriginal: true, requests: ['r0'], responses: ['s0'] })
    assert.equal(loading.length, 2, '原始包内容为空也要保留 0 号槽位，避免索引跳变')
    assert.equal(loading[0].request, '')
    assert.equal(loading[1].pocIndex, 0)
})

// ───────────────── ② 判定包索引 ─────────────────

test('resolveJudgePocIndexes：HitResponseIndex 优先（-100 也能精确定位）', () => {
    const idx = resolveJudgePocIndexes([
        { Index: 1, MatchType: 'text', ResponseIndex: -100, HitResponseIndex: 2, Hit: true },
    ], 4)
    assert.deepEqual(idx, [2])
})

test('resolveJudgePocIndexes：无 HitResponseIndex 时按 ResponseIndex 回退', () => {
    const idx = resolveJudgePocIndexes([
        { Index: 1, MatchType: 'text', ResponseIndex: 0, Hit: true },
        { Index: 2, MatchType: 'text', ResponseIndex: -1, Hit: true },
        { Index: 3, MatchType: 'text', ResponseIndex: -100, Hit: true },
        { Index: 4, MatchType: 'text', ResponseIndex: 1, Hit: false },
    ], 3)
    assert.deepEqual(idx, [0, 2], '-100 历史数据不猜；未命中规则不参与')
})

test('resolveJudgePocIndexes：多个判定包 + time 规则计时的包 + oob 忽略', () => {
    const idx = resolveJudgePocIndexes([
        { Index: 1, MatchType: 'text', ResponseIndex: 0, HitResponseIndex: 0, Hit: true, Evidence: 'abc' },
        { Index: 2, MatchType: 'regex', ResponseIndex: 1, HitResponseIndex: 2, Hit: true, Evidence: 'xyz' },
        { Index: 3, MatchType: 'time', ResponseIndex: 1, HitResponseIndex: -1, Hit: true, Evidence: '5000ms >= 3000ms' },
        { Index: 4, MatchType: 'oob', ResponseIndex: -100, HitResponseIndex: -1, Hit: true, Evidence: 'dnslog' },
        // status 只是前置条件（例如首页 200），有证据规则时不单独标它
        { Index: 5, MatchType: 'status', ResponseIndex: 3, HitResponseIndex: 3, Hit: true, Evidence: '200' },
    ], 5)
    assert.deepEqual(idx, [0, 1, 2], '三个包都算判定依据；oob 无响应包；status 在有证据规则时不标')
})

test('resolveJudgePocIndexes：只有 status 规则时按配置索引兜底', () => {
    const idx = resolveJudgePocIndexes([
        { Index: 1, MatchType: 'status', ResponseIndex: 2, HitResponseIndex: 2, Hit: true, Evidence: '200' },
    ], 4)
    assert.deepEqual(idx, [2])
})

test('defaultPacketIndex：优先判定包，其次第一个 POC，最后原始包', () => {
    const slots = buildPacketSlots({
        hasOriginal: true, requests: ['r0', 'r1'], responses: ['s0', 's1'], judgePocIndexes: [1],
    })
    assert.equal(defaultPacketIndex(slots), 2, '第一个判定包在合并序列 index=2')
    const noJudge = buildPacketSlots({ hasOriginal: true, requests: ['r0'], responses: ['s0'] })
    assert.equal(defaultPacketIndex(noJudge), 1, '没有判定包时默认第一个 POC 包（保持旧行为）')
    const onlyOrig = buildPacketSlots({ hasOriginal: true, requests: [], responses: [] })
    assert.equal(defaultPacketIndex(onlyOrig), 0)
})

test('clampPacketIndex：越界夹取，空序列回 0', () => {
    assert.equal(clampPacketIndex(-1, 5), 0)
    assert.equal(clampPacketIndex(9, 5), 4)
    assert.equal(clampPacketIndex(3, 5), 3)
    assert.equal(clampPacketIndex(3, 0), 0)
})

// ───────────────── ③ 组件接线与语言包 ─────────────────

const panel = read('../src/components/subcomponent/ScanResult/VulnDetailPanel.vue')

test('组件：使用合并包序列，且导航不再回退到上一个/下一个 URL', () => {
    assert.ok(panel.includes('buildPacketSlots('), '必须用 buildPacketSlots 构造原始包 + POC 包序列')
    assert.ok(panel.includes('resolveJudgePocIndexes('), '必须从 MatchEvidence 解析判定包')
    assert.ok(panel.includes('jumpToPacket('), '包切换必须走 jumpToPacket')
    assert.ok(!/emit\(['"]previous-request['"]\)/.test(panel), '不得再 emit previous-request 去切 URL')
    assert.ok(!/emit\(['"]next-request['"]\)/.test(panel), '不得再 emit next-request 去切 URL')
    assert.ok(!panel.includes('originalMode'), '原始包已并入包序列，不应再有独立的 originalMode 视图')
})

test('组件：原始包请求带上漏洞 URL（DomainID 缺失/原始报文为空时控制器按目录回溯）', () => {
    assert.ok(panel.includes('IdeTraffic: ideTraffic, URL: url'),
        'GetVulnOriginalPack 必须同时下发 IdeTraffic 与 URL')
    assert.ok(panel.includes('d?.domainId || d?.url'),
        '缺少 DomainID 时只要还有 URL 就应保留原始包槽位并发起回溯')
    assert.ok(panel.includes("task + '|' + ide + '|' + url"),
        '原始包缓存键必须包含 URL，避免不同目录的漏洞复用同一个空结果')
})

test('组件：原始包/判定包胶囊只出现在「响应包」后面（2026-10-21 用户口径）', () => {
    // 只保留原始包/判定包两种状态胶囊（普通 POC 包不再显示胶囊）
    assert.ok(panel.includes('VulnDetail.Packet.Original'), '缺少「原始包」文案')
    assert.ok(panel.includes('VulnDetail.Packet.Judge'), '缺少「判定包」文案')

    // 胶囊必须渲染在「响应包」标签之后。
    // 2026-12-26 走私检测在请求/响应编辑器角色行也加了胶囊（packet-role-chip smuggled），
    // 属有意新增且必须条件渲染——由 tests/vulnSmuggledChipGuard.test.ts 单独钉住；
    // 本断言收窄为「非走私」胶囊（原始/判定）仍只允许信息栏两处。
    const iResp = panel.indexOf("$t('VulnDetail.Label.ResponsePacket')")
    assert.ok(iResp > 0, '缺少「响应包」标签')
    const roleChipTags = panel.match(/<span[^>]*class="packet-role-chip[^>]*>/g) || []
    const stateChips = roleChipTags.filter((t) => !t.includes('packet-role-chip smuggled'))
    assert.equal(stateChips.length, 2,
        '原始/判定胶囊只允许响应包信息栏渲染（两个分支）——导航栏/编辑器头不得重复')
    for (const t of stateChips) {
        assert.ok(panel.indexOf(t) > iResp, '原始/判定胶囊必须紧跟在「响应包」标签后面')
    }

    // 数据包跳转条保留，但不再重复显示「原始/判定」文字
    assert.ok(panel.includes('pm-pkt'), '缺少数据包序列跳转条')
    assert.ok(!panel.includes('pm-pkt-role'), '数据包条不得再重复显示原始/判定文字')
})

test('语言包：新增胶囊文案中英齐备，且 _packVersion 与内容指纹一致', async () => {
    for (const key of [
        'VulnDetail.Packet.Original', 'VulnDetail.Packet.Judge', 'VulnDetail.Packet.Poc',
        'VulnDetail.Packet.StripLabel', 'VulnDetail.Packet.StripTip',
        'VulnDetail.Packet.OriginalTip', 'VulnDetail.Packet.JudgeTip',
        'VulnDetail.Packet.LoadingOriginal', 'VulnDetail.Packet.OriginalUnavailable',
    ]) {
        assert.equal(typeof leaf(cnPack, key), 'string', `缺中文文案 ${key}`)
        assert.equal(typeof leaf(enPack, key), 'string', `缺英文文案 ${key}`)
    }
    // 英文包不得残留中文
    const enText = JSON.stringify(leaf(enPack, 'VulnDetail.Packet'))
    assert.ok(!/[\u4e00-\u9fff]/.test(enText), '英文 Packet 文案里不得出现中文')
    // 新键改变了内容指纹：磁盘上的 _packVersion 必须与当前内容一致
    assert.equal(cnPack._packVersion, packFingerprint(cnPack), 'cn 包指纹')
    assert.equal(enPack._packVersion, packFingerprint(enPack), 'en 包指纹')
})
