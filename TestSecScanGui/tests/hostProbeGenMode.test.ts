/**
 * hostProbeGenMode.test.ts —— 探针实测「选中生成正则」双模式护栏（2026-10-31）
 *
 * 用户反馈：选中 5.7.26 生成 (5\.7\.26) 不科学——用户意图是"提取这个位置的版本号"，
 * 字面量正则意味着每个版本都要重建一条规则；组件确认正则同理（选中=标记组件名位置）。
 *
 * 修复：分步响应条新增模式下拉（HostVuln.Test.GenMode.*）：
 *   - 字符查找（literal，原行为）：选区字面化，适合确认固定关键字；
 *   - 正则提取（anchor，新增）：以选区前后紧邻的可打印内容为锚（各 ≤16 字节），
 *     选中部分按字符构成泛化为字符类（版本正则包捕获组，只捕获"中间的动态内容"）。
 * 纯函数在 src/components/js/utils/hostProbeGenRegex.ts，本文件直接单测真实行为。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import {
  GEN_ANCHOR_MAX, literalizeHexSeg, inferPrintableClass, buildAnchorRegex,
} from '../src/components/js/utils/hostProbeGenRegex.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const panelVue = read('../src/components/subcomponent/VulnList/HostVulnConfigPanel.vue')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

const hexOf = (s: string): string => Array.from(Buffer.from(s, 'latin1')).map((b) => b.toString(16).padStart(2, '0')).join('')

test('literalizeHexSeg：可打印原样/元字符转义/控制字节 \\xHH', () => {
  assert.equal(literalizeHexSeg('6d7973716c'), 'mysql')
  assert.equal(literalizeHexSeg(hexOf('a.b(c)')), 'a\\.b\\(c\\)')
  assert.equal(literalizeHexSeg('0a'), '\\x0a')
  assert.equal(literalizeHexSeg('00ff'), '\\x00\\xff')
})

test('inferPrintableClass：按字符构成推断 RE2 字符类', () => {
  assert.equal(inferPrintableClass(hexOf('5.7.26')), '[0-9.]+')
  assert.equal(inferPrintableClass(hexOf('12345')), '\\d+')
  assert.equal(inferPrintableClass(hexOf('1.2.3-beta')), '[-0-9A-Za-z._]+')
  assert.equal(inferPrintableClass(hexOf('nginx')), '[A-Za-z]+')
  assert.equal(inferPrintableClass(hexOf('Apache/2.4.62')), '[\\x20-\\x7e]+')
  assert.equal(inferPrintableClass('0001'), null, '控制字节不可泛化')
  assert.equal(inferPrintableClass('e1ad'), null, '高位字节不可泛化')
  assert.equal(inferPrintableClass(''), null)
})

test('锚点提取：MySQL 握手包选版本串（前后是协议分隔符）→ ([0-9.]+)', () => {
  // 4A 00 00 00 0A "5.7.26" 00 + salt（每次会话变化）
  const hex = '4a0000000a352e372e323600' + '102030405060708000' + 'ffff21000200'
  const r = buildAnchorRegex(hex, 5, 10, true)
  assert.ok(r)
  assert.equal(r.pattern, '([0-9.]+)', '前后无稳定可打印锚时退化为纯字符类捕获')
})

test('锚点提取：banner 行内选版本（前文作锚）→ nmap 风格 pattern', () => {
  const hex = hexOf('220 vsftpd 3.0.3')
  const ver = buildAnchorRegex(hex, 11, 15, true)
  assert.ok(ver)
  assert.equal(ver.pattern, '220 vsftpd ([0-9.]+)', '版本正则：捕获组只包泛化段')
  const id = buildAnchorRegex(hex, 4, 9, false)
  assert.ok(id)
  assert.equal(id.pattern, '220 [A-Za-z]+ 3\\.0\\.3', '确认正则：前后字面锚 + 中间泛化，不包捕获组')
})

test('锚点提取：选区含不可打印字节返回 null（调用方提示改用字符查找）', () => {
  assert.equal(buildAnchorRegex('00ff00', 1, 1, true), null)
})

test('锚点上限：前锚最多吞 GEN_ANCHOR_MAX 字节，不会把整行都锁进正则', () => {
  const hex = hexOf('abcdefghijklmnopqrstuvwxyz 3.0.3')
  const r = buildAnchorRegex(hex, 27, 31, true)
  assert.ok(r)
  assert.ok(r.pattern.includes('([0-9.]+)'), '泛化段必须保留')
  const preLen = r.pattern.indexOf('(')
  assert.ok(preLen / 2 <= GEN_ANCHOR_MAX, `前锚 ${preLen / 2} 字节应 ≤ ${GEN_ANCHOR_MAX}`)
})

test('面板接线：模式下拉 + 双模式分支 + 捕获组口径', () => {
  assert.match(panelVue, /const genMode = ref<'literal' \| 'anchor'>\('literal'\)/, 'genMode 默认字面模式（原行为）')
  assert.match(panelVue, /v-model="genMode"/, '模式下拉必须绑定 genMode')
  assert.match(panelVue, /HostVuln.Test.GenModeLiteral/, '下拉必须引用字面模式键')
  assert.match(panelVue, /HostVuln.Test.GenModeAnchor/, '下拉必须引用提取模式键')
  assert.match(panelVue, /buildAnchorRegex\(hex, sel\.s, sel\.e, kind === 'version'\)/,
    'anchor 分支必须按 kind 决定是否包捕获组')
  assert.match(panelVue, /genMode\.value === 'anchor' \? pat : '\(' \+ pat \+ '\)'/,
    '版本正则：literal 外包捕获组、anchor 捕获组已在泛化段上')
  assert.match(panelVue, /HostVuln.Test.GenModeNoPrintable/, '不可泛化选区必须有明确提示')
  assert.match(panelVue, /import \{ buildAnchorRegex, literalizeHexSeg \} from '@\/components\/js\/utils\/hostProbeGenRegex\.ts'/)
})

test('语言包：GenMode 四键 cn/en 齐全且 en 无中文', () => {
  for (const k of ['GenModeHint', 'GenModeLiteral', 'GenModeAnchor', 'GenModeNoPrintable']) {
    assert.ok(cnPack.HostVuln.Test[k] && cnPack.HostVuln.Test[k].length > 0, `cn 缺 ${k}`)
    assert.ok(enPack.HostVuln.Test[k] && enPack.HostVuln.Test[k].length > 0, `en 缺 ${k}`)
    assert.doesNotMatch(enPack.HostVuln.Test[k], /[\u4e00-\u9fff]/, `en ${k} 残留中文`)
  }
})
