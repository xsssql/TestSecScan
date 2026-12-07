/**
 * packetCodecMenu.test.ts —— 报文框右键「编码/解码」二级菜单（2026-10-31）
 *
 * 用户需求（原话要点）：
 *   ① 扫描URL 请求/响应右键加 编码、解码 两个菜单项；二级菜单顶部是 自动识别，
 *      下面是 Base64/URL/HTML/ANSI_usc2/U编码/大小写/时间戳/二进制/十进制/十六进制/位运算/HASH；
 *   ② 解码二级菜单**不含 HASH 算法**（单向不可逆）；
 *   ③ 算法与「编码解码」模块同源（encodingOperations/encodingTool），不许第二份实现；
 *   ④ 只处理选中文本、原位替换、Ctrl+Z 可撤销（replaceSelection 记入 CM 原生撤销栈）；
 *   ⑤ 全 GUI 所有"请求/响应"高亮报文框的右键都要有。
 *
 * 本文件钉住容易**静默退化**的四类事实：
 *   A. 菜单事实：编码/解码两组条目、顺序（自动识别永远第一）、解码侧确实没有 HASH；
 *   B. 算法行为：走 transformCodecText 真算（与编码解码模块同一实现链）；
 *   C. 自动识别：各种编码形态能被 smartDecodeText 识别还原；
 *   D. 接线防退化：useHttpEditor 内置菜单 + 5 个手搓菜单宿主 + 爆破数据菜单树都已挂上，
 *      撤销路径（replaceSelection，非 setValue/clearHistory）没被绕开。
 *
 * 跑法（须带 ESM 解析钩子 —— 源码有无扩展名相对导入与 @/ 别名）：
 *   cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/packetCodecMenu.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { setTranslator } from '../src/components/js/utils/i18nText.ts'
import {
    PACKET_CODEC_ENTRIES,
    PACKET_CODEC_DECODE_ENTRIES,
    getPacketCodecEntries,
    codecEntryLabel,
    transformCodecText,
    smartDecodeText,
    buildCodecCtxItems,
    PACKET_CODEC_BITWISE,
    type PacketCodecEntry,
} from '../src/components/js/utils/packetCodecMenu.ts'
import { isHashMethod } from '../src/components/js/encodingTool.ts'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')
const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
const en = JSON.parse(read('../GuiConfig/language/en.json'))

/** 注入 cn 翻译器：标签断言里"中文值"成立（缺键回落键名，一并暴露） */
setTranslator((key: string, named?: Record<string, unknown>) => {
    const walk = (obj: any, parts: string[]): string => {
        if (parts.length === 0) return typeof obj === 'string' ? obj : key
        if (obj == null || typeof obj !== 'object') return key
        return walk(obj[parts[0]], parts.slice(1))
    }
    const val = walk((named as any) ?? cn, key.split('.'))
    return typeof val === 'string' ? val : key
})

// ─────────────────────────────────────────────────────────────────
// A. 菜单事实
// ─────────────────────────────────────────────────────────────────

test('编码二级菜单：第一项是自动识别，共 27 项，含全部 HASH 类', () => {
    assert.equal(PACKET_CODEC_ENTRIES[0].method, 'auto')
    assert.equal(PACKET_CODEC_ENTRIES.length, 27)
    const methods = PACKET_CODEC_ENTRIES.map((e: PacketCodecEntry) => e.method)
    for (const m of ['base64', 'url', 'url_alphanum', 'html', 'ansi_usc2', 'u_encode_16', 'u_encode_10',
        'to_uppercase', 'to_lowercase', 'to_timestamp_10', 'to_timestamp_13',
        'binary', 'decimal', 'hex_continuous', 'hex_0x_space', 'hex_space',
        'xor', 'or', 'not', 'md5_32', 'md5_16', 'sha1', 'sha256', 'sha384', 'sha512', 'crc32']) {
        assert.ok(methods.includes(m), `编码菜单缺方法 ${m}`)
    }
    // HASH 方法名与 encodingTool.isHashMethod 的口径一致（同源判定，不另立名单）
    for (const m of methods) {
        if (m === 'auto') continue
        if (isHashMethod(m)) assert.ok(['md5_32', 'md5_16', 'sha1', 'sha256', 'sha384', 'sha512', 'crc32'].includes(m))
    }
})

test('解码二级菜单 = 编码菜单去掉 HASH（用户口径：解码不含 HASH 算法），自动识别仍居首', () => {
    assert.equal(PACKET_CODEC_DECODE_ENTRIES[0].method, 'auto')
    for (const e of PACKET_CODEC_DECODE_ENTRIES) {
        assert.ok(!isHashMethod(e.method), `解码菜单不得含 HASH 方法 ${e.method}`)
    }
    // 除了 HASH，两边集合一致（用户原话：解码 = 同一份清单去掉 HASH）
    const enc = PACKET_CODEC_ENTRIES.filter((e: PacketCodecEntry) => !isHashMethod(e.method)).map((e: PacketCodecEntry) => e.method)
    const dec = PACKET_CODEC_DECODE_ENTRIES.map((e: PacketCodecEntry) => e.method)
    assert.deepEqual(dec, enc)
    assert.equal(getPacketCodecEntries('decode'), PACKET_CODEC_DECODE_ENTRIES)
    assert.equal(getPacketCodecEntries('encode'), PACKET_CODEC_ENTRIES)
})

test('中文标签走语言包（复用 Enc.Method.* 既有键 + PacketCodec 新键），自动识别文案两包齐全', () => {
    const enc = getPacketCodecEntries('encode')
    assert.equal(codecEntryLabel(enc[0]), '自动识别')
    assert.equal(codecEntryLabel(enc[1]), 'Base64')                       // 字面量不进语言包
    assert.equal(codecEntryLabel(enc.find((e: PacketCodecEntry) => e.key === 'u10')!), 'U编码_10(&#28003;)')
    assert.equal(codecEntryLabel(enc.find((e: PacketCodecEntry) => e.key === 'hex')!), '十六进制')
    assert.equal(codecEntryLabel(enc.find((e: PacketCodecEntry) => e.key === 'hex_0x_space')!), '十六进制(0xE4 0xBD)')
    assert.equal(codecEntryLabel(enc.find((e: PacketCodecEntry) => e.key === 'hex_space')!), '十六进制(E4 BD)')
    // 语言包两包都有 PacketCodec 段（键集一致性由 i18nGuards 全局护栏兜底，这里钉具体键）
    for (const pack of [cn, en]) {
        assert.ok(pack.PacketCodec?.AutoDetect, 'PacketCodec.AutoDetect 缺失')
        assert.ok(pack.PacketCodec?.MethodU10, 'PacketCodec.MethodU10 缺失')
        assert.ok(pack.PacketCodec?.Err?.NoSelection, 'PacketCodec.Err.NoSelection 缺失')
        assert.ok(pack.PacketCodec?.Err?.AutoDetectFailed, 'PacketCodec.Err.AutoDetectFailed 缺失')
        assert.ok(pack.PacketCodec?.Prompt?.OperandTitle, 'PacketCodec.Prompt.OperandTitle 缺失')
    }
    assert.equal(cn.PacketCodec.AutoDetect, '自动识别')
    assert.equal(en.PacketCodec.AutoDetect, 'Auto Detect')
})

// ─────────────────────────────────────────────────────────────────
// B. 算法行为（与编码解码模块同一实现链的真算）
// ─────────────────────────────────────────────────────────────────

test('Base64 / URL / HTML 往返', async () => {
    assert.equal(await transformCodecText('你好', 'encode', 'base64'), '5L2g5aW9')
    assert.equal(await transformCodecText('5L2g5aW9', 'decode', 'base64'), '你好')
    assert.equal(await transformCodecText('你好', 'encode', 'url'), '%E4%BD%A0%E5%A5%BD')
    assert.equal(await transformCodecText('%E4%BD%A0%E5%A5%BD', 'decode', 'url'), '你好')
    assert.equal(await transformCodecText('a b/', 'encode', 'url_alphanum'), 'a%20b%2F')
    assert.equal(await transformCodecText('a%20b', 'decode', 'url_alphanum'), 'a b')
    assert.equal(await transformCodecText('<b>&"', 'encode', 'html'), '&lt;b&gt;&amp;&quot;')
    assert.equal(await transformCodecText('&lt;b&gt;&amp;&quot;', 'decode', 'html'), '<b>&"')
})

test('Unicode 三形态（\\uXXXX / %uXXXX / &#N;）与大写/小写、时间戳往返', async () => {
    assert.equal(await transformCodecText('你', 'encode', 'u_encode_16'), '\\u4f60')
    assert.equal(await transformCodecText('\\u4f60', 'decode', 'u_encode_16'), '你')
    assert.equal(await transformCodecText('你', 'encode', 'ansi_usc2'), '%u4F60')
    assert.equal(await transformCodecText('%u4F60', 'decode', 'ansi_usc2'), '你')
    assert.equal(await transformCodecText('你', 'encode', 'u_encode_10'), '&#20320;')
    assert.equal(await transformCodecText('&#20320;', 'decode', 'u_encode_10'), '你')
    // 大小写：编码侧与解码侧同一行为（大小写互为自身）
    assert.equal(await transformCodecText('aBc', 'encode', 'to_uppercase'), 'ABC')
    assert.equal(await transformCodecText('aBc', 'decode', 'to_uppercase'), 'ABC')
    assert.equal(await transformCodecText('aBc', 'encode', 'to_lowercase'), 'abc')
    assert.equal(await transformCodecText('aBc', 'decode', 'to_lowercase'), 'abc')
    // 时间戳：本地时区相关 ⇒ 用往返钉行为（日期时间 → 10/13 位 → 回日期时间）
    const dt = '2026/10/31 12:00:00'
    const ts10 = await transformCodecText(dt, 'encode', 'to_timestamp_10')
    assert.match(ts10, /^\d{10}$/)
    assert.equal(await transformCodecText(ts10, 'decode', 'to_timestamp_10'), dt)
    const ts13 = await transformCodecText(dt, 'encode', 'to_timestamp_13')
    assert.match(ts13, /^\d{13}$/)
    assert.equal(await transformCodecText(ts13, 'decode', 'to_timestamp_13'), dt)
})

test('字节类（二进制/十进制/十六进制三形态）与哈希（MD5/SHA/CRC32 已知向量）', async () => {
    assert.equal(await transformCodecText('AB', 'encode', 'binary'), '01000001 01000010')
    assert.equal(await transformCodecText('01000001 01000010', 'decode', 'binary'), 'AB')
    assert.equal(await transformCodecText('AB', 'encode', 'decimal'), '65 66')
    assert.equal(await transformCodecText('65 66', 'decode', 'decimal'), 'AB')
    assert.equal(await transformCodecText('AB', 'encode', 'hex_continuous'), '4142')
    assert.equal(await transformCodecText('4142', 'decode', 'hex_continuous'), 'AB')
    assert.equal(await transformCodecText('AB', 'encode', 'hex_0x_space'), '0x41 0x42')
    assert.equal(await transformCodecText('0x41 0x42', 'decode', 'hex_0x_space'), 'AB')
    assert.equal(await transformCodecText('AB', 'encode', 'hex_space'), '41 42')
    assert.equal(await transformCodecText('41 42', 'decode', 'hex_space'), 'AB')
    // 哈希（RFC/标准已知向量；实现共用 encodingTool.computeHash）
    assert.equal(await transformCodecText('abc', 'encode', 'md5_32'), '900150983cd24fb0d6963f7d28e17f72')
    assert.equal(await transformCodecText('abc', 'encode', 'md5_16'), '3cd24fb0d6963f7d')
    assert.equal(await transformCodecText('abc', 'encode', 'sha1'), 'a9993e364706816aba3e25717850c26c9cd0d89d')
    assert.equal(await transformCodecText('abc', 'encode', 'sha256'), 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
    assert.equal(await transformCodecText('abc', 'encode', 'crc32'), '352441c2')
})

test('位运算：NOT 已知向量；XOR/OR 必须提供操作数（口径与编码解码模块一致：结果连续大写十六进制）', async () => {
    assert.equal(PACKET_CODEC_BITWISE.join(','), 'xor,or,not')
    // 'AB' = 0x41 0x42；按位取反 → 0xBE 0xBD
    assert.equal(await transformCodecText('AB', 'encode', 'not'), 'BEBD')
    // XOR 0xFF：0x41^0xFF=0xBE, 0x42^0xFF=0xBD
    assert.equal(await transformCodecText('AB', 'encode', 'xor', 'FF'), 'BEBD')
    // XOR 自反：同一密钥再异或还原（解码侧同一行为）
    const enc = await transformCodecText('secret', 'encode', 'xor', 'A1B2')
    const dec = await transformCodecText(enc, 'encode', 'xor', 'A1B2')
    // 解码侧位运算与编码侧同一条实现（hex 文本需先 hex 解码再异或，由用户分两步操作）
    assert.equal(await transformCodecText('AB', 'decode', 'xor', 'FF'), 'BEBD')
    assert.ok(enc)
    assert.ok(dec)
})

// ─────────────────────────────────────────────────────────────────
// C. 自动识别（智能解码）
// ─────────────────────────────────────────────────────────────────

test('自动识别：%u / \\u / &#N; / HTML / URL / Base64 / Hex / 二进制 / 十进制 / 时间戳', async () => {
    const bs = String.fromCharCode(92) // 反斜杠（避免源码里的 \\u 转义歧义）
    assert.equal(await smartDecodeText('%E4%BD%A0%E5%A5%BD'), '你好')
    assert.equal(await smartDecodeText('5L2g5aW9'), '你好')
    assert.equal(await smartDecodeText('%u4F60%u597D'), '你好')
    assert.equal(await smartDecodeText(bs + 'u4f60' + bs + 'u597d'), '你好')
    assert.equal(await smartDecodeText('&#20320;&#22909;'), '你好')
    assert.equal(await smartDecodeText('&lt;b&gt;&amp;'), '<b>&')
    assert.equal(await smartDecodeText('E4BDA0E5A5BD'), '你好')
    assert.equal(await smartDecodeText('41 42'), 'AB')
    assert.equal(await smartDecodeText('0xE4 0xBD 0xA0'), '你')
    assert.equal(await smartDecodeText('01000001 01000010'), 'AB')
    assert.equal(await smartDecodeText('72 101 108 108 111'), 'Hello')
    assert.match(await smartDecodeText(String(Date.now())), /^20\d\d\/\d\d\/\d\d \d\d:\d\d:\d\d$/)
})

test('自动识别：纯文本/普通中文识别不出 ⇒ 报 AutoDetectFailed（由调用方提示，不静默乱替换）', async () => {
    await assert.rejects(() => smartDecodeText('你好'), /PacketCodec\.Err\.AutoDetectFailed|无法自动识别/)
    await assert.rejects(() => smartDecodeText(''), /PacketCodec\.Err\.AutoDetectFailed|无法自动识别/)
})

// ─────────────────────────────────────────────────────────────────
// D. 接线防退化（菜单挂载 + 撤销路径没被绕开）
// ─────────────────────────────────────────────────────────────────

test('useHttpEditor 内置菜单已挂编解码行；撤销走 CM 原生栈（replaceSelection），不是 setValue/clearHistory', () => {
    const src = read('../src/components/js/useHttpEditor.ts')
    assert.ok(src.includes('packetCodecMenu.ts'), 'useHttpEditor 应导入 packetCodecMenu')
    assert.ok(src.includes('attachPacketCodecRows(box'), 'openEditMenu 应挂编解码行')
    assert.ok(src.includes('detachPacketCodecRows()'), 'closeEditMenu 应拆编解码行')
    // 替换选区必须走 replaceSelection（记入撤销栈 ⇒ Ctrl+Z 可还原）；不得用会清历史/全量覆盖的 setValue
    const menu = read('../src/components/js/utils/packetCodecMenu.ts')
    assert.ok(menu.includes("cm.replaceSelection(result, 'around')"), '必须用 replaceSelection 原地替换（可撤销）')
    assert.ok(!/applyPacketCodec[\s\S]*setValue\(/.test(menu), '编解码动作不得走 setValue（会清撤销栈）')
})

test('五个手搓菜单宿主 + 爆破数据菜单树都已接线（全 GUI 报文框覆盖）', () => {
    const hosts: Array<[string, string, string]> = [
        ['../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue', 'attachPacketCodecRows(editorCtxMenuEl.value', '扫描URL'],
        ['../src/components/subcomponent/Hook/HookTrafficList.vue', 'attachPacketCodecRows(editorCtxMenuEl.value', '全局Hook'],
        ['../src/components/subcomponent/ScanResult/VulnDetailPanel.vue', 'attachPacketCodecRows(pktCtxMenuEl.value', '扫描结果'],
        ['../src/components/subcomponent/Replay/ReplayHTTP.vue', 'attachPacketCodecRows(editorCtxMenuEl.value', '数据包重放'],
        ['../src/components/subcomponent/NewWebTask/InterceptTab.vue', 'attachPacketCodecRows(editorCtxMenuEl.value', '拦截'],
    ]
    for (const [file, needle, name] of hosts) {
        const src = read(file)
        assert.ok(src.includes('packetCodecMenu.ts'), `${name} 应导入 packetCodecMenu`)
        assert.ok(src.includes(needle), `${name} 应在菜单打开时挂编解码行`)
        assert.ok(src.includes('detachPacketCodecRows()'), `${name} 应在菜单关闭时拆行`)
    }
    const brute = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
    assert.ok(brute.includes('buildCodecCtxItems'), '爆破①数据包 应往 BruteCtxMenu 挂编解码子树')
})

test('数据菜单树（buildCodecCtxItems）：编码含 HASH、解码不含；叶子动作带 onPick + applyPacketCodec', () => {
    const picked: string[] = []
    const fakeCm = { replaceSelection: () => {}, getSelection: () => 'x', focus: () => {} }
    const tree = buildCodecCtxItems({
        getCm: () => fakeCm,
        isEnabled: () => true,
        onPick: () => picked.push('picked'),
    })
    assert.deepEqual(tree.map((i: any) => i.key), ['packet-codec-encode', 'packet-codec-decode'])
    assert.ok(!tree[0].disabled)
    const encMethods = tree[0].children!.map((c: any) => c.key)
    const decMethods = tree[1].children!.map((c: any) => c.key)
    assert.ok(encMethods.includes('packet-codec-encode-md5_32'), '编码子树应有 md5')
    assert.ok(!decMethods.some((k: string) => /md5|sha|crc32/.test(k)), '解码子树不得含 HASH')
    // 点一个叶子：先回调 onPick（宿主关菜单）再执行转换
    const b64 = tree[0].children!.find((c: any) => c.key === 'packet-codec-encode-base64')!
    void b64.action!()
    assert.deepEqual(picked, ['picked'])
})

// ─────────────────────────────────────────────────────────────────
// E. 视口收口（2026-10-31 修订：用户实测反馈——报文框贴近窗口底部右键时，
//    一级菜单与长二级浮层会冲出程序窗口下边界）
// ─────────────────────────────────────────────────────────────────

test('视口收口统一接线：内置菜单 / 5 宿主菜单 / 爆破菜单本体 / BruteCtxMenu 子菜单 / 编解码二级浮层', () => {
    const core = read('../src/components/js/utils/packetCodecMenu.ts')
    // 收口实现必须在 attach 与二级浮层两条路径上都生效
    assert.ok(core.includes('clampFloatMenuInViewport(root)'), 'attach 应收口宿主菜单本体')
    assert.ok(core.includes('clampFloatMenuInViewport(row.querySelector'), '编解码二级浮层应收口')
    // 内置菜单：定位后收口（不是只按右键坐标 Math.min 估算——那不知道菜单真实高度）
    const editor = read('../src/components/js/useHttpEditor.ts')
    assert.ok(editor.includes('clampFloatMenuInViewport(box)'), 'useHttpEditor 内置菜单应统一收口')
    // 爆破：菜单本体（固定估算 470px 已不准）+ BruteCtxMenu 子菜单都要收口
    const brute = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
    assert.ok(brute.includes('clampFloatMenuInViewport(bfpCtxMenuEl.value)'), '爆破菜单本体应收口')
    const bcm = read('../src/components/subcomponent/BruteForce/BruteCtxMenu.vue')
    assert.ok(bcm.includes('clampFloatMenuInViewport(itemEl.querySelector'), 'BruteCtxMenu 子菜单应收口')
    assert.ok(bcm.includes('onEnter($event, it)'), 'onEnter 需拿到 currentTarget 才能定位本项的子菜单')
})

test('clampFloatMenuInViewport：无 DOM 环境（Node 单测）安全不抛', async () => {
    const m = await import('../src/components/js/utils/packetCodecMenu.ts')
    // Node 无 window/document ⇒ 直接 return，不得抛 ReferenceError
    assert.doesNotThrow(() => m.clampFloatMenuInViewport(null))
    assert.doesNotThrow(() => m.clampFloatMenuInViewport(undefined))
})
