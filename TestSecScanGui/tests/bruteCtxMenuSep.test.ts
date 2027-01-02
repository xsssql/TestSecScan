/**
 * 爆破数据包右键「设为载荷源」= ②Payload 设置「载荷源」下拉**逐项一致**（2026-10-08，3.542）
 *
 * ⚠️ 文件名沿用 3.537 的 `bruteCtxMenuSep.test.ts`（为了不产生跨文档的悬空引用），但**内容已反向**：
 * 3.537 的两段式菜单（已有源实例段 + 分隔线 + 「新建载荷源…」孙菜单）已随 3.542 撤回，
 * 本文件从 3.542 起钉住"右键菜单 == 下拉框"，原来那几条断言已失效（保留 = 假红）。
 *
 * 背景（用户两次反馈）：右键「设为载荷源」二级菜单里"还是有一堆重复的 列表（一行一个）"，
 * 且从 P1_ 一直排到 P30_ —— 根因是菜单上一段列的是**已存在的源实例**（每个变量在②里被选中
 * 就会自动建源、每个 `§base.fn(args)§` 由 syncInlineSources 自动建专属源，见 3.531），
 * 同类型源就是一排几乎相同的「列表（一行一个）」；用户明确要求：
 *   "这个鼠标右键的载荷源一定是和这个下拉框里面是完全一致的"（②的 17 种类型下拉），
 *   且"不需要新建载荷源的情况"（不要再套「新建载荷源…」一层）、"用户新建的载荷源扫描节点也识别不了"。
 *
 * 修法（3.542）：二级菜单直接 = `PAYLOAD_KINDS.map(k => t('Brute.Kind.' + k))`，
 * 与 ② 的 `<select class="bfs-select">`（`kinds = PAYLOAD_KINDS` + `$t('Brute.Kind.' + k)`）
 * **同一份常量、同一套文案、同一顺序**；不再列已有源实例、不再有分隔段与孙菜单。
 * 因此护栏的核心不是"数一数有几项"，而是钉住**两个入口共用同一事实源**（否则以后加一种载荷
 * 类型只会改一处，两边又对不上）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteCtxMenuSep.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const packetVue = read('../src/components/subcomponent/BruteForce/BrutePacketTab.vue')
const payloadVue = read('../src/components/subcomponent/BruteForce/BrutePayloadTab.vue')
const ctxVue = read('../src/components/subcomponent/BruteForce/BruteCtxMenu.vue')
const typesTs = read('../src/components/js/utils/bruteForce/bruteTypes.ts')

/** 从 bruteTypes.ts 取 `PAYLOAD_KINDS` 的字面量列表（顺序即界面顺序） */
function payloadKindsFromTypes(): string[] {
  const m = /export const PAYLOAD_KINDS: PayloadKind\[\] = \[([\s\S]*?)\]/.exec(typesTs)
  assert.ok(m, 'bruteTypes.ts 里应有 PAYLOAD_KINDS 常量')
  return [...m[1].matchAll(/'([A-Za-z0-9_]+)'/g)].map((x) => x[1])
}

test('PAYLOAD_KINDS 就是 17 种（与 ②下拉一致；新增类型时两个入口自动同增）', () => {
  const kinds = payloadKindsFromTypes()
  assert.equal(kinds.length, 17, 'PAYLOAD_KINDS 数量:' + kinds.length + ' → ' + kinds.join(','))
  for (const k of ['list', 'file', 'sequence', 'charsetBrute', 'dateRange', 'caseVariants', 'charSub',
    'nullPayload', 'dnslog', 'repeatStr', 'timestamp', 'cidr',
    'randomDigits', 'randomLetters', 'randomAlnum', 'randomHex', 'randomUuid']) {
    assert.ok(kinds.includes(k), `PAYLOAD_KINDS 缺类型 ${k}`)
  }
})

test('②Payload 设置的「载荷源」下拉：选项 = PAYLOAD_KINDS，文案 = Brute.Kind.*（事实源）', () => {
  // 2026-12-27「按分隔符拆分」模式：拆分时载荷类型锁定 file，其余情况仍是完整的 PAYLOAD_KINDS（2027-01-02 更新字面）
  assert.match(payloadVue, /const kinds = computed<PayloadKind\[\]>\(\(\) => \(props\.split \? \['file'\] : PAYLOAD_KINDS\)\)/,
    '下拉的 kinds 必须直接取自 PAYLOAD_KINDS（仅拆分模式锁定 file）')
  assert.match(
    payloadVue,
    /<option v-for="k in kinds" :key="k" :value="k">\{\{ \$t\('Brute\.Kind\.' \+ k\) \}\}<\/option>/,
    '下拉 option 文案必须是 $t(\'Brute.Kind.\' + k)',
  )
})

test('右键「设为载荷源」子菜单 = 同一个 PAYLOAD_KINDS + 同一个 Brute.Kind.* 文案（逐项一致）', () => {
  const at = packetVue.indexOf("key: 'setsrc'")
  assert.ok(at > 0, 'BrutePacketTab 应有 setsrc 菜单项')
  const block = packetVue.slice(at, packetVue.indexOf("key: 'addproc'"))
  // 类型清单必须**扁平**挂在 children 上（不再有「新建载荷源…」孙菜单、不再有已有源实例段）
  assert.match(
    block,
    /children: PAYLOAD_KINDS\.map\(\(k\) => \(\{\s*key: 'newkind-' \+ k,\s*label: t\('Brute\.Kind\.' \+ k\),/,
    'setsrc.children 必须是 PAYLOAD_KINDS 扁平映射，且 label 用 t(\'Brute.Kind.\' + k)（与②下拉同款）',
  )
  // 菜单项必须真的建源（选型 → 专属载荷源 + 函数式 token），不能只换文案
  assert.ok(block.includes('action: () => createSourceAndBind(k)'), '每项点击应 createSourceAndBind(k)')
})

test('右键菜单不得再列「已有源实例」/分隔线/「新建载荷源…」孙菜单（3.537 两段式已撤回）', () => {
  const at = packetVue.indexOf("key: 'setsrc'")
  const block = packetVue.slice(at, packetVue.indexOf("key: 'addproc'"))
  assert.ok(!block.includes('props.sources.map'), '不得再列出已有源实例（同类型源=一排重复的"列表（一行一个）"）')
  assert.ok(!block.includes('sourceBrief'), '不得再用 sourceBrief 参数摘要（其唯一调用点已随已有源段移除）')
  assert.ok(!block.includes("'src-' + s.id"), '不得再出现 Pn · 类型名 形态的条目')
  assert.ok(!block.includes('sep: true'), '不得再有分隔段（两段式已撤回，分隔线无存在意义）')
  assert.ok(!block.includes("key: 'src-sep'"), '不得再有 src-sep')
  assert.ok(!block.includes("key: 'src-new'"), '不得再套「新建载荷源…」孙菜单')
  assert.ok(!block.includes('NewSource'), '不得再引用已删除的语言键 Brute.Packet.Ctx.NewSource')
  // 已删除的死代码不得复活
  assert.ok(!packetVue.includes('function sourceBrief'), 'sourceBrief 已删除')
  assert.ok(!packetVue.includes('function applySourceToSelection'), 'applySourceToSelection 已删除')
  assert.ok(!packetVue.includes("fromSrc?: PayloadSource"), 'makeOwnSource 不再接受 fromSrc（无"克隆已有源"入口）')
})

test('BruteCtxMenu 已撤回 sep 分隔线能力（组件唯一使用者的分段需求已消失）', () => {
  assert.ok(!ctxVue.includes('sep?: boolean'), 'CtxMenuItem 不应再有 sep 字段')
  assert.ok(!ctxVue.includes('bcm-sep'), '不应再有 bcm-sep 渲染分支与样式')
  assert.ok(!/if \(it\.sep\)/.test(ctxVue), 'onEnter/onClick 不应再有 sep 跳过')
  // 子菜单与 suffix/mono 仍在用，不能被连带删掉
  assert.ok(ctxVue.includes('bcm-sub'), '子菜单渲染保留')
  assert.ok(ctxVue.includes('bcm-suffix'), 'suffix 渲染保留（提取变量预览在用）')
})

test('语言包：NewSource 键已删；SetSourceTip 双语改为"与载荷源下拉一致"新语义', () => {
  const cn = JSON.parse(read('../GuiConfig/language/cn.json'))
  const en = JSON.parse(read('../GuiConfig/language/en.json'))
  assert.equal(cn.Brute.Packet.Ctx.NewSource, undefined, 'cn 不应再有 NewSource 键')
  assert.equal(en.Brute.Packet.Ctx.NewSource, undefined, 'en 不应再有 NewSource 键')
  assert.ok(cn.Brute.Packet.Ctx.SetSourceTip.includes('载荷源下拉完全一致'),
    'cn tip 应说明二级菜单与「Payload 设置」的载荷源下拉一致')
  assert.ok(!cn.Brute.Packet.Ctx.SetSourceTip.includes('选已有源'), 'cn tip 不得残留"选已有源=复制参数"旧语义（该入口已撤）')
  assert.ok(/same payload kinds as the payload source dropdown/.test(en.Brute.Packet.Ctx.SetSourceTip),
    'en tip 应说明与载荷源下拉一致')
  assert.ok(!en.Brute.Packet.Ctx.SetSourceTip.includes('picking an existing source'),
    'en tip 不得残留 picking an existing source 旧语义')
})
