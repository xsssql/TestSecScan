/**
 * tests/tipBubblePin.test.ts —— 气球提示框「右键固定」护栏（2026-11-02）
 *
 * 用户需求：在提示图标上按鼠标右键，气泡一直显示，方便选中/复制里面的命令；
 * 只有鼠标左键点击气泡与触发元素之外的区域才关闭。整个 GUI 的气球都走 TipBubble，
 * 因此这里钉住公共组件的行为，所有 HintIcon/TipBubble 用法自动受益。
 *
 * 为什么用源码级护栏：这是鼠标事件时序（mouseleave 不能关、document mousedown 要判
 * 左右键与命中区域），纯 Node 没有 DOM，Vue 组件测试也不覆盖真实事件链。
 *
 * 运行：node --experimental-strip-types tests/tipBubblePin.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'

const read = (rel: string): string => readFileSync(new URL(rel, import.meta.url), 'utf8')
const tip = read('../src/components/other/TipBubble.vue')
const scanSetting = read('../src/components/ScanSetting.vue')

test('TipBubble: 右键触发元素固定气泡', () => {
  assert.ok(tip.includes('@contextmenu.prevent="pin"'), '触发元素必须绑定右键固定（并抑制原生菜单）')
  const i = tip.indexOf('async function pin()')
  assert.ok(i >= 0, '缺少 pin()')
  const body = tip.slice(i, i + 300)
  assert.ok(body.includes('pinned.value = true'), 'pin 必须置固定标记')
  assert.ok(body.includes('await show()'), 'pin 必须确保气泡已显示')
  const s = tip.indexOf('async function show()')
  const showBody = tip.slice(s, s + 1200)
  assert.ok(showBody.includes("if (pinned.value) document.addEventListener('mousedown', onDocMouseDown, true)"),
    'show 在固定态必须挂上文档左键监听（用于"点击外部关闭"）')
})

test('TipBubble: 固定后 mouseleave/blur 不关闭', () => {
  assert.ok(tip.includes('@mouseleave="onHoverEnd"') && tip.includes('@blur="onHoverEnd"'),
    'mouseleave/blur 必须走带固定判断的包装函数')
  const i = tip.indexOf('function onHoverEnd()')
  assert.ok(i >= 0, '缺少 onHoverEnd')
  const body = tip.slice(i, i + 160)
  assert.ok(/if \(!pinned\.value\) hide\(\)/.test(body), '固定状态下不能因鼠标移出/失焦关闭')
})

test('TipBubble: 只有左键点击气泡与触发元素之外才关闭', () => {
  const i = tip.indexOf('function onDocMouseDown')
  assert.ok(i >= 0, '缺少 onDocMouseDown')
  const body = tip.slice(i, i + 500)
  assert.ok(body.includes('e.button !== 0'), '只响应鼠标左键（右键用于固定，不能关闭）')
  assert.ok(body.includes('tipEl.value?.contains(target)'), '气泡内部的左键（选中/复制文字）不能关闭')
  assert.ok(body.includes('hostEl.value?.contains(target)'), '触发元素自身不算外部（避免失焦重新弹出的闪烁）')
  assert.ok(body.includes('hide()'), '命中外部时必须关闭')
})

test('TipBubble: 固定状态气泡可交互（可选中复制）', () => {
  const i = tip.indexOf('.tip-bubble--pinned')
  assert.ok(i >= 0, '缺少固定态样式')
  const body = tip.slice(i, i + 260)
  assert.ok(body.includes('pointer-events: auto'), '固定后气泡必须能接收鼠标（否则无法选中文字）')
  assert.ok(body.includes('user-select: text'), '固定后气泡文字必须可选中')
  assert.ok(tip.includes(':class="{ \'tip-bubble--pinned\': pinned }"'), '气泡元素必须按固定状态切换样式')
})

test('注册口令提示已放进气球（不再常驻小字）', () => {
  assert.ok(/<HintIcon\s+:text="\$t\('ScanSetting\.Register\.TokenHint'\)"/.test(scanSetting),
    '注册口令的获取方式必须用 HintIcon/TipBubble 展示')
  assert.ok(!/<small[^>]*>\s*\{\{\s*\$t\('ScanSetting\.Register\.TokenHint'\)\s*\}\}/.test(scanSetting),
    '不应再常驻显示口令提示小字（应放进气泡）')
})
