/**
 * tests/vulnSmuggledChipGuard.test.ts —— 「被走私的响应」胶囊必须条件渲染（2026-12-29 新增）
 *
 * ── 为什么必须有这条护栏（用户真机报障）─────────────────────────────────────
 * 2026-12-26 给请求走私检测加了「被走私的响应」胶囊（VulnDetail.Packet.SmuggledResponse，
 * 见 CLAUDE.md 3.1147）。当时补丁脚本把胶囊插进请求/响应两个页签的角色行时**漏写 v-if**，
 * 导致每一条扫描结果——不管是不是请求走私漏洞——的漏洞详情请求/响应页签都挂着这颗琥珀色
 * 胶囊。它没有编译错误、没有运行时报错，只有源码级静态断言能钉住：
 *
 *   ★ 所有 `packet-role-chip smuggled` 胶囊与 `packet-smuggled-hint` 提示块的**开标签**
 *     必须挂在 `currentPacketSmuggled` 条件上（v-if / v-else-if 均可）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs tests/vulnSmuggledChipGuard.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'

const ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(path.join(ROOT, rel), 'utf8')

/** 注释剥离（与 tests/windowSendGuard.test.ts 同款）：静态断言只看真代码，注释里的示例不算数 */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/\/\*[\s\S]*?\*\//g, '')
}

test('「被走私的响应」胶囊/提示必须条件渲染（currentPacketSmuggled）', () => {
  const src = stripComments(read('src/components/subcomponent/ScanResult/VulnDetailPanel.vue'))
  // 抓所有开标签，逐个检查走私落点
  const tagRe = /<(?:span|div)\b[^>]*>/g
  let matched = 0
  for (const tag of src.match(tagRe) || []) {
    if (!tag.includes('packet-role-chip smuggled') && !tag.includes('packet-smuggled-hint')) continue
    matched++
    assert.ok(
      /v-(?:if|else-if)="currentPacketSmuggled/.test(tag),
      `「被走私的响应」落点缺少 currentPacketSmuggled 条件渲染（普通漏洞也会被标）：${tag.slice(0, 160)}`,
    )
  }
  // 已知落点：请求/响应两个角色行胶囊 + 信息栏胶囊 + 请求页签两处提示块
  assert.ok(matched >= 5, `应至少找到 5 个走私展示落点（胶囊/提示），实际只找到 ${matched}，疑似结构被改`)
})
